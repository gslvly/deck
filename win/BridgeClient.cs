using System;
using System.Collections.Concurrent;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using System.Web.Script.Serialization;

namespace Deck
{
    internal sealed class SpawnResult
    {
        public int Sid { get; set; }
        public int Pid { get; set; }
        public string Cwd { get; set; }
        public string Shell { get; set; }
    }

    internal sealed class BridgeClient : IDisposable
    {
        private const char Mark = '\x02';

        private readonly DeckConfig _config;
        private readonly object _stateLock = new object();
        private readonly ConcurrentDictionary<int, TaskCompletionSource<object>> _pending =
            new ConcurrentDictionary<int, TaskCompletionSource<object>>();
        private readonly Dictionary<int, SessionHandler> _sessions = new Dictionary<int, SessionHandler>();
        private readonly Dictionary<int, List<string>> _orphanData = new Dictionary<int, List<string>>();
        private readonly BlockingCollection<string> _sendQueue = new BlockingCollection<string>(new ConcurrentQueue<string>());
        private readonly TaskCompletionSource<Dictionary<string, object>> _readyTcs =
            new TaskCompletionSource<Dictionary<string, object>>(TaskCreationOptions.RunContinuationsAsynchronously);

        private Process _process;
        private int _nextId;
        private int _exitHandled;
        private bool _disposed;

        private sealed class SessionHandler
        {
            public Action<string> OnData;
            public Action<int, string> OnExit;
        }

        public BridgeClient(DeckConfig config)
        {
            _config = config ?? throw new ArgumentNullException(nameof(config));
        }

        public Task<Dictionary<string, object>> ReadyTask => _readyTcs.Task;

        public void Start()
        {
            if (string.IsNullOrWhiteSpace(_config.Server))
            {
                var err = new InvalidOperationException("config.json 中缺少 server 路径");
                _readyTcs.TrySetException(err);
                throw err;
            }

            var args = string.Format("-d {0} --cd ~ --exec {1} {2}",
                QuoteArg(_config.Distro),
                QuoteArg(_config.Node),
                QuoteArg(_config.Server));

            Log.Info("Starting bridge: wsl.exe " + args);

            var psi = new ProcessStartInfo
            {
                FileName = "wsl.exe",
                Arguments = args,
                UseShellExecute = false,
                CreateNoWindow = true,
                RedirectStandardInput = true,
                RedirectStandardOutput = true,
                RedirectStandardError = true,
                StandardOutputEncoding = Encoding.UTF8,
                StandardErrorEncoding = Encoding.UTF8
            };

            var proc = new Process
            {
                StartInfo = psi,
                EnableRaisingEvents = true
            };
            proc.Exited += OnProcessExited;

            try
            {
                proc.Start();
            }
            catch (Exception ex)
            {
                Log.Error("Failed to start wsl.exe", ex);
                _readyTcs.TrySetException(ex);
                throw;
            }

            _process = proc;

            var utf8NoBom = new UTF8Encoding(false);
            var stdinWriter = new StreamWriter(proc.StandardInput.BaseStream, utf8NoBom)
            {
                AutoFlush = true,
                NewLine = "\n"
            };

            StartThread("BridgeWriter", () => WriterLoop(stdinWriter));
            StartThread("BridgeStdout", () => ReadStdoutLoop(proc.StandardOutput));
            StartThread("BridgeStderr", () => ReadStderrLoop(proc.StandardError));

            // Guard timeout for initial ready handshake
            Task.Delay(TimeSpan.FromSeconds(20)).ContinueWith(_ =>
            {
                if (!_readyTcs.Task.IsCompleted)
                {
                    Log.Error("Bridge did not become ready within 20 seconds");
                    _readyTcs.TrySetException(new TimeoutException("WSL 服务 20 秒内没有启动"));
                }
            });
        }

        public async Task<SpawnResult> SpawnAsync(string cwd, int cols, int rows)
        {
            await _readyTcs.Task.ConfigureAwait(false);
            var resObj = await CallAsync("spawn", new Dictionary<string, object>
            {
                ["cwd"] = cwd ?? "~",
                ["cols"] = Math.Max(2, cols),
                ["rows"] = Math.Max(2, rows)
            }).ConfigureAwait(false);

            var map = resObj as Dictionary<string, object>;
            if (map == null)
            {
                throw new InvalidOperationException("spawn 返回格式无效");
            }

            return new SpawnResult
            {
                Sid = Convert.ToInt32(map["sid"]),
                Pid = map.ContainsKey("pid") && map["pid"] != null ? Convert.ToInt32(map["pid"]) : 0,
                Cwd = map.ContainsKey("cwd") && map["cwd"] != null ? map["cwd"].ToString() : cwd,
                Shell = map.ContainsKey("shell") && map["shell"] != null ? map["shell"].ToString() : "bash"
            };
        }

        public void Write(int sid, string data)
        {
            if (_disposed || string.IsNullOrEmpty(data)) return;
            SendFireAndForget("write", new Dictionary<string, object>
            {
                ["sid"] = sid,
                ["d"] = data
            });
        }

        public void Resize(int sid, int cols, int rows)
        {
            if (_disposed) return;
            SendFireAndForget("resize", new Dictionary<string, object>
            {
                ["sid"] = sid,
                ["cols"] = Math.Max(2, cols),
                ["rows"] = Math.Max(2, rows)
            });
        }

        public void Kill(int sid)
        {
            if (_disposed) return;
            SendFireAndForget("kill", new Dictionary<string, object>
            {
                ["sid"] = sid
            });
        }

        public void AttachSession(int sid, Action<string> onData, Action<int, string> onExit)
        {
            List<string> buffered = null;
            lock (_stateLock)
            {
                _sessions[sid] = new SessionHandler { OnData = onData, OnExit = onExit };
                if (_orphanData.TryGetValue(sid, out buffered))
                {
                    _orphanData.Remove(sid);
                }
            }

            if (buffered != null && onData != null)
            {
                foreach (var chunk in buffered)
                {
                    onData(chunk);
                }
            }
        }

        public void DetachSession(int sid)
        {
            lock (_stateLock)
            {
                _sessions.Remove(sid);
                _orphanData.Remove(sid);
            }
        }

        public Task<object> CallAsync(string method, Dictionary<string, object> args)
        {
            if (_disposed)
            {
                return Task.FromException<object>(new ObjectDisposedException(nameof(BridgeClient)));
            }

            var id = Interlocked.Increment(ref _nextId);
            var tcs = new TaskCompletionSource<object>(TaskCreationOptions.RunContinuationsAsynchronously);
            _pending[id] = tcs;

            var payload = args != null
                ? new Dictionary<string, object>(args)
                : new Dictionary<string, object>();
            payload["id"] = id;
            payload["m"] = method;

            try
            {
                EnqueueJson(payload);
            }
            catch (Exception ex)
            {
                _pending.TryRemove(id, out _);
                tcs.TrySetException(ex);
            }

            return tcs.Task;
        }

        private void SendFireAndForget(string method, Dictionary<string, object> args)
        {
            var payload = args != null
                ? new Dictionary<string, object>(args)
                : new Dictionary<string, object>();
            payload["m"] = method;
            try
            {
                EnqueueJson(payload);
            }
            catch (Exception ex)
            {
                Log.Error("Failed to enqueue " + method, ex);
            }
        }

        private void EnqueueJson(Dictionary<string, object> payload)
        {
            var ser = new JavaScriptSerializer { MaxJsonLength = int.MaxValue };
            var json = ser.Serialize(payload);
            _sendQueue.Add(json);
        }

        private void WriterLoop(StreamWriter writer)
        {
            try
            {
                foreach (var line in _sendQueue.GetConsumingEnumerable())
                {
                    writer.WriteLine(line);
                }
            }
            catch (Exception ex)
            {
                if (!_disposed)
                {
                    Log.Error("Bridge writer error", ex);
                }
            }
            finally
            {
                try { writer.Dispose(); } catch { }
            }
        }

        private void ReadStdoutLoop(StreamReader reader)
        {
            var ser = new JavaScriptSerializer { MaxJsonLength = int.MaxValue };
            try
            {
                string line;
                while ((line = reader.ReadLine()) != null)
                {
                    var markIdx = line.LastIndexOf(Mark);
                    if (markIdx < 0)
                    {
                        var clean = line.Replace("\0", "").Trim();
                        if (clean.Length > 0) Log.Info("bridge stdout: " + clean);
                        continue;
                    }

                    var json = line.Substring(markIdx + 1);
                    Dictionary<string, object> msg;
                    try
                    {
                        msg = ser.Deserialize<Dictionary<string, object>>(json);
                    }
                    catch (Exception ex)
                    {
                        Log.Error("Failed to parse bridge JSON: " + json.Substring(0, Math.Min(200, json.Length)), ex);
                        continue;
                    }

                    if (msg != null)
                    {
                        HandleMessage(msg);
                    }
                }
            }
            catch (Exception ex)
            {
                if (!_disposed)
                {
                    Log.Error("Bridge stdout reader error", ex);
                }
            }
        }

        private void ReadStderrLoop(StreamReader reader)
        {
            try
            {
                string line;
                while ((line = reader.ReadLine()) != null)
                {
                    var clean = line.Replace("\0", "").Trim();
                    if (clean.Length > 0) Log.Info("bridge stderr: " + clean);
                }
            }
            catch
            {
                // Ignore stream close on exit
            }
        }

        private void HandleMessage(Dictionary<string, object> msg)
        {
            if (msg.TryGetValue("t", out var typeObj) && typeObj != null)
            {
                var t = typeObj.ToString();
                if (t == "ready")
                {
                    Log.Info("Bridge ready");
                    _readyTcs.TrySetResult(msg);
                    return;
                }

                if (t == "data" && msg.TryGetValue("sid", out var sidObj) && msg.TryGetValue("d", out var dataObj))
                {
                    var sid = Convert.ToInt32(sidObj);
                    var data = dataObj?.ToString() ?? string.Empty;
                    SessionHandler handler = null;
                    lock (_stateLock)
                    {
                        if (!_sessions.TryGetValue(sid, out handler))
                        {
                            if (!_orphanData.TryGetValue(sid, out var list))
                            {
                                list = new List<string>();
                                _orphanData[sid] = list;
                            }
                            if (list.Count < 200) list.Add(data);
                        }
                    }
                    handler?.OnData?.Invoke(data);
                    return;
                }

                if (t == "exit" && msg.TryGetValue("sid", out var exitSidObj))
                {
                    var sid = Convert.ToInt32(exitSidObj);
                    var code = msg.ContainsKey("code") && msg["code"] != null ? Convert.ToInt32(msg["code"]) : 0;
                    var signal = msg.ContainsKey("signal") && msg["signal"] != null ? msg["signal"].ToString() : null;
                    SessionHandler handler = null;
                    lock (_stateLock)
                    {
                        if (_sessions.TryGetValue(sid, out handler))
                        {
                            _sessions.Remove(sid);
                        }
                        _orphanData.Remove(sid);
                    }
                    handler?.OnExit?.Invoke(code, signal);
                    return;
                }
            }

            if (msg.TryGetValue("id", out var idObj) && idObj != null)
            {
                var id = Convert.ToInt32(idObj);
                if (_pending.TryRemove(id, out var tcs))
                {
                    if (msg.TryGetValue("e", out var errObj) && errObj != null)
                    {
                        tcs.TrySetException(new Exception(errObj.ToString()));
                    }
                    else
                    {
                        msg.TryGetValue("r", out var resultObj);
                        tcs.TrySetResult(resultObj);
                    }
                }
            }
        }

        private void OnProcessExited(object sender, EventArgs e)
        {
            if (Interlocked.Exchange(ref _exitHandled, 1) != 0) return;

            var code = -1;
            try
            {
                if (_process != null) code = _process.ExitCode;
            }
            catch { }

            Log.Info("Bridge process exited with code " + code);
            var err = new Exception("WSL 服务已退出（code=" + code + "）");
            _readyTcs.TrySetException(err);

            foreach (var kv in _pending)
            {
                if (_pending.TryRemove(kv.Key, out var tcs))
                {
                    tcs.TrySetException(err);
                }
            }

            List<SessionHandler> handlers;
            lock (_stateLock)
            {
                handlers = new List<SessionHandler>(_sessions.Values);
                _sessions.Clear();
                _orphanData.Clear();
            }

            foreach (var h in handlers)
            {
                h.OnExit?.Invoke(code, "bridge");
            }
        }

        private static void StartThread(string name, ThreadStart start)
        {
            var t = new Thread(start)
            {
                Name = name,
                IsBackground = true
            };
            t.Start();
        }

        private static string QuoteArg(string arg)
        {
            if (string.IsNullOrEmpty(arg)) return "\"\"";
            if (arg.IndexOfAny(new[] { ' ', '\t', '"' }) < 0) return arg;
            return "\"" + arg.Replace("\"", "\\\"") + "\"";
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;

            try { _sendQueue.CompleteAdding(); } catch { }

            var proc = _process;
            if (proc != null)
            {
                try
                {
                    if (!proc.HasExited)
                    {
                        if (!proc.WaitForExit(800))
                        {
                            proc.Kill();
                        }
                    }
                }
                catch { }
                finally
                {
                    try { proc.Dispose(); } catch { }
                }
            }
        }
    }
}
