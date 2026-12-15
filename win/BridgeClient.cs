using System;
using System.Collections;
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
    internal sealed class ReadyInfo
    {
        public string Home { get; set; } = "/";
        public string Shell { get; set; } = "bash";
        public string User { get; set; } = "";
        public string Distro { get; set; } = "";
        public int Pid { get; set; }
        public string GoVersion { get; set; } = "";
        public string Socket { get; set; } = "";
    }

    internal sealed class SpawnResult
    {
        public int Sid { get; set; }
        public int Pid { get; set; }
        public string Cwd { get; set; }
        public string Shell { get; set; }
    }

    internal sealed class DirEntry
    {
        public string Name { get; set; }
        public bool IsDir { get; set; }
        public bool IsLink { get; set; }
        public bool IsHidden { get; set; }
    }

    internal sealed class DirListResult
    {
        public string Path { get; set; }
        public List<DirEntry> Entries { get; set; } = new List<DirEntry>();
    }

    internal sealed class StatResult
    {
        public string Path { get; set; }
        public bool Exists { get; set; }
        public bool IsDir { get; set; }
    }

    internal sealed class SessionProcInfo
    {
        public int Sid { get; set; }
        public bool Alive { get; set; }
        public string Cwd { get; set; }
        public string Fg { get; set; }
        public bool Busy { get; set; }
        public string Shell { get; set; }
    }

    internal sealed class BridgeSignalEvent
    {
        public int Sid { get; set; }
        public string Kind { get; set; }
        public string Source { get; set; }
        public string Title { get; set; }
        public string Message { get; set; }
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
        private readonly TaskCompletionSource<ReadyInfo> _readyTcs =
            new TaskCompletionSource<ReadyInfo>(TaskCreationOptions.RunContinuationsAsynchronously);

        private Process _process;
        private int _nextId;
        private int _exitHandled;
        private bool _disposed;

        private sealed class SessionHandler
        {
            public Action<string> OnData;
            public Action<int, string> OnExit;
        }

        public event Action<string> FsChanged;
        public event Action<BridgeSignalEvent> SignalReceived;
        public event Action<int> BridgeExited;

        public ReadyInfo ReadyInfo { get; private set; }
        public string Home => ReadyInfo?.Home ?? "/";
        public string Distro => !string.IsNullOrWhiteSpace(ReadyInfo?.Distro) ? ReadyInfo.Distro : _config.Distro;

        public BridgeClient(DeckConfig config)
        {
            _config = config ?? throw new ArgumentNullException(nameof(config));
        }

        public Task<ReadyInfo> ReadyTask => _readyTcs.Task;

        public void Start()
        {
            var bridgeBin = string.IsNullOrWhiteSpace(_config.Bridge) ? "~/.local/bin/deck" : _config.Bridge.Trim();
            string args;
            if (bridgeBin.StartsWith("~/", StringComparison.Ordinal))
            {
                var rel = bridgeBin.Substring(2);
                var shCmd = "exec \"$HOME/" + EscapeDoubleQuotes(rel) + "\" bridge";
                args = string.Format("-d {0} --cd ~ --exec /bin/sh -c {1}",
                    QuoteArg(_config.Distro),
                    QuoteArg(shCmd));
            }
            else if (bridgeBin == "~")
            {
                var err = new InvalidOperationException("bridge 路径无效: " + bridgeBin);
                _readyTcs.TrySetException(err);
                throw err;
            }
            else
            {
                args = string.Format("-d {0} --cd ~ --exec {1} bridge",
                    QuoteArg(_config.Distro),
                    QuoteArg(bridgeBin));
            }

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

            Task.Delay(TimeSpan.FromSeconds(20)).ContinueWith(_ =>
            {
                if (!_readyTcs.Task.IsCompleted)
                {
                    Log.Error("Bridge did not become ready within 20 seconds");
                    _readyTcs.TrySetException(new TimeoutException("WSL deck bridge 20 秒内没有启动"));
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
                Sid = GetInt(map, "sid", 0),
                Pid = GetInt(map, "pid", 0),
                Cwd = GetString(map, "cwd", cwd),
                Shell = GetString(map, "shell", "bash")
            };
        }

        public async Task<DirListResult> ListDirAsync(string path, bool hidden)
        {
            await _readyTcs.Task.ConfigureAwait(false);
            var resObj = await CallAsync("list", new Dictionary<string, object>
            {
                ["path"] = path ?? "~",
                ["hidden"] = hidden
            }).ConfigureAwait(false);

            var map = resObj as Dictionary<string, object>;
            if (map == null)
            {
                throw new InvalidOperationException("list 返回格式无效");
            }

            var result = new DirListResult
            {
                Path = GetString(map, "path", path)
            };

            if (map.TryGetValue("entries", out var entriesObj) && entriesObj is IEnumerable entriesEnum && !(entriesObj is string))
            {
                foreach (var item in entriesEnum)
                {
                    if (item is Dictionary<string, object> em)
                    {
                        var name = GetString(em, "n", "");
                        if (string.IsNullOrEmpty(name)) continue;
                        result.Entries.Add(new DirEntry
                        {
                            Name = name,
                            IsDir = GetBool(em, "d", false),
                            IsLink = GetBool(em, "l", false),
                            IsHidden = GetBool(em, "h", false)
                        });
                    }
                }
            }

            return result;
        }

        public async Task<StatResult> StatAsync(string path)
        {
            await _readyTcs.Task.ConfigureAwait(false);
            var resObj = await CallAsync("stat", new Dictionary<string, object>
            {
                ["path"] = path ?? ""
            }).ConfigureAwait(false);

            var map = resObj as Dictionary<string, object>;
            if (map == null)
            {
                return new StatResult { Path = path, Exists = false, IsDir = false };
            }

            return new StatResult
            {
                Path = GetString(map, "path", path),
                Exists = GetBool(map, "exists", false),
                IsDir = GetBool(map, "dir", false)
            };
        }

        public async Task<List<string>> CompleteAsync(string prefix)
        {
            await _readyTcs.Task.ConfigureAwait(false);
            var resObj = await CallAsync("complete", new Dictionary<string, object>
            {
                ["prefix"] = prefix ?? ""
            }).ConfigureAwait(false);

            var list = new List<string>();
            if (resObj is IEnumerable items && !(resObj is string))
            {
                foreach (var item in items)
                {
                    var s = item?.ToString();
                    if (!string.IsNullOrEmpty(s)) list.Add(s);
                }
            }
            return list;
        }

        public async Task<bool> WatchAsync(string path)
        {
            if (string.IsNullOrWhiteSpace(path)) return false;
            await _readyTcs.Task.ConfigureAwait(false);
            var res = await CallAsync("watch", new Dictionary<string, object>
            {
                ["path"] = path
            }).ConfigureAwait(false);
            return res is bool b && b;
        }

        public async Task<bool> UnwatchAsync(string path)
        {
            if (string.IsNullOrWhiteSpace(path)) return false;
            await _readyTcs.Task.ConfigureAwait(false);
            var res = await CallAsync("unwatch", new Dictionary<string, object>
            {
                ["path"] = path
            }).ConfigureAwait(false);
            return res is bool b && b;
        }

        public async Task<List<SessionProcInfo>> InfoAsync(IEnumerable<int> sids)
        {
            var sidList = new List<int>(sids);
            var result = new List<SessionProcInfo>();
            if (sidList.Count == 0) return result;

            await _readyTcs.Task.ConfigureAwait(false);
            var resObj = await CallAsync("info", new Dictionary<string, object>
            {
                ["sids"] = sidList.ToArray()
            }).ConfigureAwait(false);

            if (resObj is IEnumerable items && !(resObj is string))
            {
                foreach (var item in items)
                {
                    if (item is Dictionary<string, object> im)
                    {
                        result.Add(new SessionProcInfo
                        {
                            Sid = GetInt(im, "sid", 0),
                            Alive = GetBool(im, "alive", false),
                            Cwd = GetNullableString(im, "cwd"),
                            Fg = GetNullableString(im, "fg"),
                            Busy = GetBool(im, "busy", false),
                            Shell = GetNullableString(im, "shell")
                        });
                    }
                }
            }

            return result;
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
                    var info = new ReadyInfo
                    {
                        Home = GetString(msg, "home", "/"),
                        Shell = GetString(msg, "shell", "bash"),
                        User = GetString(msg, "user", ""),
                        Distro = GetString(msg, "distro", _config.Distro),
                        Pid = GetInt(msg, "pid", 0),
                        GoVersion = GetString(msg, "go", ""),
                        Socket = GetString(msg, "socket", "")
                    };
                    ReadyInfo = info;
                    Log.Info(string.Format("Bridge ready: home={0} shell={1} distro={2} pid={3} go={4}",
                        info.Home, info.Shell, Distro, info.Pid, info.GoVersion));
                    _readyTcs.TrySetResult(info);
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
                    var code = GetInt(msg, "code", 0);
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

                if (t == "fs")
                {
                    var path = GetString(msg, "path", "");
                    if (!string.IsNullOrEmpty(path))
                    {
                        FsChanged?.Invoke(path);
                    }
                    return;
                }

                if (t == "signal")
                {
                    var ev = new BridgeSignalEvent
                    {
                        Sid = GetInt(msg, "sid", 0),
                        Kind = GetString(msg, "kind", ""),
                        Source = GetString(msg, "source", ""),
                        Title = GetString(msg, "title", ""),
                        Message = GetString(msg, "message", "")
                    };
                    if (ev.Sid > 0 && !string.IsNullOrEmpty(ev.Kind))
                    {
                        SignalReceived?.Invoke(ev);
                    }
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

            BridgeExited?.Invoke(code);
        }

        private static string GetString(Dictionary<string, object> map, string key, string fallback)
        {
            if (map.TryGetValue(key, out var val) && val != null)
            {
                return val.ToString();
            }
            return fallback;
        }

        private static string GetNullableString(Dictionary<string, object> map, string key)
        {
            if (map.TryGetValue(key, out var val) && val != null)
            {
                var s = val.ToString();
                return string.IsNullOrEmpty(s) ? null : s;
            }
            return null;
        }

        private static int GetInt(Dictionary<string, object> map, string key, int fallback)
        {
            if (map.TryGetValue(key, out var val) && val != null)
            {
                try { return Convert.ToInt32(val); } catch { }
            }
            return fallback;
        }

        private static bool GetBool(Dictionary<string, object> map, string key, bool fallback)
        {
            if (map.TryGetValue(key, out var val) && val != null)
            {
                try { return Convert.ToBoolean(val); } catch { }
            }
            return fallback;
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

        private static string EscapeDoubleQuotes(string s)
        {
            return s.Replace("\\", "\\\\").Replace("\"", "\\\"").Replace("$", "\\$").Replace("`", "\\`");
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
