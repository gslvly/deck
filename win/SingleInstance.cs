using System;
using System.Collections;
using System.Collections.Generic;
using System.IO;
using System.IO.Pipes;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using System.Web.Script.Serialization;

namespace Deck
{
    internal sealed class SingleInstanceMessage
    {
        public List<string> Workspaces { get; set; } = new List<string>();
        public bool Activate { get; set; } = true;
    }

    internal sealed class SingleInstance : IDisposable
    {
        private readonly string _mutexName;
        private readonly string _pipeName;
        private readonly Mutex _mutex;
        private readonly CancellationTokenSource _cts = new CancellationTokenSource();
        private readonly object _queueLock = new object();
        private readonly List<SingleInstanceMessage> _bufferedMessages = new List<SingleInstanceMessage>();

        private Action<SingleInstanceMessage> _handler;
        private bool _serverStarted;
        private bool _disposed;

        public bool IsPrimary { get; }
        public string PipeName => _pipeName;

        private SingleInstance(string mutexName, string pipeName, Mutex mutex, bool isPrimary)
        {
            _mutexName = mutexName;
            _pipeName = pipeName;
            _mutex = mutex;
            IsPrimary = isPrimary;
        }

        public static SingleInstance Acquire(string instanceKey)
        {
            var userPart = SanitizeName(Environment.UserName);
            var keyPart = SanitizeName(string.IsNullOrWhiteSpace(instanceKey) ? "default" : instanceKey);
            var mutexName = "Local\\Deck_SingleInstance_" + userPart + "_" + keyPart;
            var pipeName = "Deck_SingleInstancePipe_" + userPart + "_" + keyPart;

            var mutex = new Mutex(true, mutexName, out var createdNew);
            if (!createdNew)
            {
                mutex.Dispose();
                return new SingleInstance(mutexName, pipeName, null, isPrimary: false);
            }

            return new SingleInstance(mutexName, pipeName, mutex, isPrimary: true);
        }

        public void SetMessageHandler(Action<SingleInstanceMessage> handler)
        {
            List<SingleInstanceMessage> pending = null;
            lock (_queueLock)
            {
                _handler = handler;
                if (handler != null && _bufferedMessages.Count > 0)
                {
                    pending = new List<SingleInstanceMessage>(_bufferedMessages);
                    _bufferedMessages.Clear();
                }
            }

            if (pending != null)
            {
                foreach (var msg in pending)
                {
                    handler(msg);
                }
            }
        }

        public void StartServer()
        {
            if (!IsPrimary || _serverStarted || _disposed) return;
            _serverStarted = true;
            Log.Info("SingleInstance pipe server starting: " + _pipeName);
            Task.Run(() => AcceptLoopAsync(_cts.Token));
        }

        public bool ForwardToPrimary(IReadOnlyList<string> workspaces, int timeoutMs = 4500)
        {
            var payload = new Dictionary<string, object>
            {
                ["workspaces"] = workspaces != null ? new List<string>(workspaces).ToArray() : new string[0],
                ["activate"] = true
            };
            var ser = new JavaScriptSerializer { MaxJsonLength = int.MaxValue };
            var json = ser.Serialize(payload);

            var deadline = Environment.TickCount + timeoutMs;
            Exception lastError = null;

            while (Environment.TickCount < deadline)
            {
                var remaining = Math.Max(150, deadline - Environment.TickCount);
                try
                {
                    using (var client = new NamedPipeClientStream(".", _pipeName, PipeDirection.InOut, PipeOptions.None))
                    {
                        client.Connect(Math.Min(remaining, 1000));
                        AllowPrimaryToTakeForeground(client);
                        var utf8 = new UTF8Encoding(false);
                        using (var writer = new StreamWriter(client, utf8, 1024, leaveOpen: true) { AutoFlush = true, NewLine = "\n" })
                        using (var reader = new StreamReader(client, utf8, false, 1024, leaveOpen: true))
                        {
                            writer.WriteLine(json);
                            var ack = reader.ReadLine();
                            Log.Info("SingleInstance forward ack=" + (ack ?? "(null)"));
                            return true;
                        }
                    }
                }
                catch (Exception ex)
                {
                    lastError = ex;
                    Thread.Sleep(100);
                }
            }

            Log.Error("SingleInstance failed to forward to primary via pipe " + _pipeName, lastError);
            return false;
        }

        [DllImport("kernel32.dll", SetLastError = true)]
        private static extern bool GetNamedPipeServerProcessId(Microsoft.Win32.SafeHandles.SafePipeHandle pipe, out uint serverProcessId);

        [DllImport("user32.dll", SetLastError = true)]
        private static extern bool AllowSetForegroundWindow(uint processId);

        /// <summary>
        /// 资源管理器右键、任务栏跳转列表启动的这个进程有前台权限，主实例没有；
        /// 转发前把权限让给主实例，它的窗口才能可靠地跳到最前面。
        /// </summary>
        private static void AllowPrimaryToTakeForeground(NamedPipeClientStream client)
        {
            try
            {
                if (GetNamedPipeServerProcessId(client.SafePipeHandle, out var pid) && pid != 0)
                {
                    AllowSetForegroundWindow(pid);
                }
            }
            catch (Exception ex)
            {
                Log.Error("AllowSetForegroundWindow for primary failed", ex);
            }
        }

        private async Task AcceptLoopAsync(CancellationToken ct)
        {
            var ser = new JavaScriptSerializer { MaxJsonLength = int.MaxValue };
            var utf8 = new UTF8Encoding(false);

            while (!ct.IsCancellationRequested)
            {
                NamedPipeServerStream server = null;
                try
                {
                    server = new NamedPipeServerStream(
                        _pipeName,
                        PipeDirection.InOut,
                        NamedPipeServerStream.MaxAllowedServerInstances,
                        PipeTransmissionMode.Byte,
                        PipeOptions.Asynchronous);

                    await server.WaitForConnectionAsync(ct).ConfigureAwait(false);

                    string line;
                    using (var reader = new StreamReader(server, utf8, false, 1024, leaveOpen: true))
                    using (var writer = new StreamWriter(server, utf8, 1024, leaveOpen: true) { AutoFlush = true, NewLine = "\n" })
                    {
                        line = await reader.ReadLineAsync().ConfigureAwait(false);
                        await writer.WriteLineAsync("OK").ConfigureAwait(false);
                    }

                    if (!string.IsNullOrWhiteSpace(line))
                    {
                        var msg = ParseMessage(ser, line);
                        if (msg != null)
                        {
                            DispatchMessage(msg);
                        }
                    }
                }
                catch (OperationCanceledException)
                {
                    break;
                }
                catch (ObjectDisposedException)
                {
                    break;
                }
                catch (Exception ex)
                {
                    if (!ct.IsCancellationRequested)
                    {
                        Log.Error("SingleInstance pipe accept error", ex);
                        try { await Task.Delay(150, ct).ConfigureAwait(false); } catch { break; }
                    }
                }
                finally
                {
                    if (server != null)
                    {
                        try { server.Dispose(); } catch { }
                    }
                }
            }
        }

        private void DispatchMessage(SingleInstanceMessage msg)
        {
            Action<SingleInstanceMessage> handler;
            lock (_queueLock)
            {
                handler = _handler;
                if (handler == null)
                {
                    _bufferedMessages.Add(msg);
                    return;
                }
            }

            try
            {
                handler(msg);
            }
            catch (Exception ex)
            {
                Log.Error("SingleInstance message handler error", ex);
            }
        }

        private static SingleInstanceMessage ParseMessage(JavaScriptSerializer ser, string json)
        {
            try
            {
                var map = ser.Deserialize<Dictionary<string, object>>(json);
                if (map == null) return null;

                var msg = new SingleInstanceMessage();
                if (map.TryGetValue("activate", out var actObj) && actObj != null)
                {
                    try { msg.Activate = Convert.ToBoolean(actObj); } catch { }
                }

                if (map.TryGetValue("workspaces", out var wsObj) && wsObj is IEnumerable wsEnum && !(wsObj is string))
                {
                    foreach (var item in wsEnum)
                    {
                        var s = item?.ToString()?.Trim();
                        if (!string.IsNullOrWhiteSpace(s))
                        {
                            msg.Workspaces.Add(s);
                        }
                    }
                }

                return msg;
            }
            catch (Exception ex)
            {
                Log.Error("Failed to parse SingleInstance message: " + json, ex);
                return null;
            }
        }

        private static string SanitizeName(string raw)
        {
            if (string.IsNullOrWhiteSpace(raw)) return "default";
            var sb = new StringBuilder(raw.Length);
            foreach (var c in raw)
            {
                if (char.IsLetterOrDigit(c) || c == '_' || c == '-')
                {
                    sb.Append(c);
                }
                else
                {
                    sb.Append('_');
                }
            }
            return sb.Length == 0 ? "default" : sb.ToString();
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;

            try { _cts.Cancel(); } catch { }
            try { _cts.Dispose(); } catch { }

            if (_mutex != null)
            {
                try { _mutex.ReleaseMutex(); } catch { }
                try { _mutex.Dispose(); } catch { }
            }
        }
    }
}
