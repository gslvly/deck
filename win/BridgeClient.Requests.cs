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
    internal sealed partial class BridgeClient
    {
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

        /// <summary>读文件前 max 字节；raw 时返回原始字节（图片），否则文本或只标记二进制。</summary>
        public async Task<FileReadResult> ReadFileAsync(string path, int max, bool raw)
        {
            await _readyTcs.Task.ConfigureAwait(false);
            var resObj = await CallAsync("read", new Dictionary<string, object>
            {
                ["path"] = path ?? "",
                ["max"] = max,
                ["raw"] = raw
            }).ConfigureAwait(false);

            var map = resObj as Dictionary<string, object>;
            if (map == null)
            {
                throw new InvalidOperationException("read 返回格式无效");
            }

            var data = GetNullableString(map, "data");
            return new FileReadResult
            {
                Path = GetString(map, "path", path),
                Size = GetLong(map, "size", 0),
                Mtime = GetLong(map, "mtime", 0),
                Truncated = GetBool(map, "truncated", false),
                Binary = GetBool(map, "binary", false),
                Text = GetNullableString(map, "text") ?? "",
                Data = string.IsNullOrEmpty(data) ? null : Convert.FromBase64String(data)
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

        private static long GetLong(Dictionary<string, object> map, string key, long fallback)
        {
            if (map.TryGetValue(key, out var val) && val != null)
            {
                try { return Convert.ToInt64(val); } catch { }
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
    }
}
