using System;
using System.Collections;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Text;
using System.Web.Script.Serialization;

namespace Deck
{
    internal sealed class RecentWorkspace
    {
        public string Path { get; set; }
        public long LastOpened { get; set; }
    }

    internal sealed class WindowBoundsState
    {
        public bool HasBounds { get; set; }
        public double Left { get; set; }
        public double Top { get; set; }
        public double Width { get; set; }
        public double Height { get; set; }
        public bool Maximized { get; set; }
    }

    internal sealed class DeckState
    {
        public List<string> OpenWorkspaces { get; set; } = new List<string>();
        public string ActiveWorkspace { get; set; } = "";
        public List<RecentWorkspace> Recents { get; set; } = new List<RecentWorkspace>();
        public short FontSize { get; set; } = TerminalThemes.DefaultFontSize;
        public double SidebarWidth { get; set; } = 264;
        public bool SidebarVisible { get; set; } = true;
        public double PreviewWidth { get; set; } // 0 = 还没拖过，按窗口宽度算
        public WindowBoundsState Window { get; set; } = new WindowBoundsState();
    }

    internal sealed class StateStore
    {
        private const int MaxRecents = 40;

        private readonly string _dataDir;
        private readonly object _lock = new object();

        public string DataDir => _dataDir;
        public string StatePath => Path.Combine(_dataDir, "state.json");
        public bool HasSavedState { get; private set; }
        public DeckState State { get; private set; } = new DeckState();

        public StateStore(string dataDir)
        {
            _dataDir = string.IsNullOrWhiteSpace(dataDir)
                ? Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "Deck")
                : dataDir.Trim();
        }

        public void Load()
        {
            lock (_lock)
            {
                State = new DeckState();
                HasSavedState = false;

                if (!File.Exists(StatePath))
                {
                    return;
                }

                try
                {
                    var text = File.ReadAllText(StatePath, Encoding.UTF8);
                    var ser = new JavaScriptSerializer { MaxJsonLength = int.MaxValue };
                    var map = ser.Deserialize<Dictionary<string, object>>(text);
                    if (map == null) return;

                    var seenOpen = new HashSet<string>(StringComparer.Ordinal);
                    if (map.TryGetValue("openWorkspaces", out var openObj) && openObj is IEnumerable openEnum && !(openObj is string))
                    {
                        foreach (var item in openEnum)
                        {
                            var s = item?.ToString()?.Trim();
                            if (string.IsNullOrWhiteSpace(s)) continue;
                            var norm = WslPath.Normalize(s);
                            if (seenOpen.Add(norm))
                            {
                                State.OpenWorkspaces.Add(norm);
                            }
                        }
                    }

                    if (map.TryGetValue("activeWorkspace", out var activeObj) && activeObj != null)
                    {
                        var activeStr = activeObj.ToString().Trim();
                        State.ActiveWorkspace = string.IsNullOrWhiteSpace(activeStr) ? "" : WslPath.Normalize(activeStr);
                    }

                    var seenRecent = new HashSet<string>(StringComparer.Ordinal);
                    if (map.TryGetValue("recents", out var recObj) && recObj is IEnumerable recEnum && !(recObj is string))
                    {
                        foreach (var item in recEnum)
                        {
                            string p = null;
                            long ts = 0;
                            if (item is Dictionary<string, object> rm)
                            {
                                if (rm.TryGetValue("path", out var pv) && pv != null) p = pv.ToString().Trim();
                                if (rm.TryGetValue("lastOpened", out var tv) && tv != null)
                                {
                                    try { ts = Convert.ToInt64(tv); } catch { }
                                }
                                else if (rm.TryGetValue("t", out var tv2) && tv2 != null)
                                {
                                    try { ts = Convert.ToInt64(tv2); } catch { }
                                }
                            }
                            else if (item is string ps)
                            {
                                p = ps.Trim();
                            }

                            if (string.IsNullOrWhiteSpace(p)) continue;
                            var norm = WslPath.Normalize(p);
                            if (seenRecent.Add(norm))
                            {
                                State.Recents.Add(new RecentWorkspace { Path = norm, LastOpened = ts });
                            }
                        }
                    }

                    if (State.Recents.Count > MaxRecents)
                    {
                        State.Recents = State.Recents.Take(MaxRecents).ToList();
                    }

                    if (map.TryGetValue("fontSize", out var fsObj) && TryReadDouble(fsObj, out var fsVal))
                    {
                        State.FontSize = ClampFontSize((int)Math.Round(fsVal));
                    }

                    if (map.TryGetValue("sidebarWidth", out var swObj) && TryReadDouble(swObj, out var swVal))
                    {
                        State.SidebarWidth = ClampSidebarWidth(swVal);
                    }

                    if (map.TryGetValue("previewWidth", out var pwObj) && TryReadDouble(pwObj, out var pwVal))
                    {
                        State.PreviewWidth = ClampPreviewWidth(pwVal);
                    }

                    if (map.TryGetValue("sidebarVisible", out var svObj) && svObj is bool svBool)
                    {
                        State.SidebarVisible = svBool;
                    }

                    if (map.TryGetValue("window", out var winObj) && winObj is Dictionary<string, object> wm)
                    {
                        double left = 0, top = 0, width = 0, height = 0;
                        var okL = wm.TryGetValue("left", out var lv) && TryReadDouble(lv, out left);
                        var okT = wm.TryGetValue("top", out var tv) && TryReadDouble(tv, out top);
                        var okW = wm.TryGetValue("width", out var wv) && TryReadDouble(wv, out width);
                        var okH = wm.TryGetValue("height", out var hv) && TryReadDouble(hv, out height);
                        var maximized = wm.TryGetValue("maximized", out var mv) && mv is bool mb && mb;
                        if (okL && okT && okW && okH && width >= 300 && height >= 200)
                        {
                            State.Window = new WindowBoundsState
                            {
                                HasBounds = true,
                                Left = left,
                                Top = top,
                                Width = width,
                                Height = height,
                                Maximized = maximized
                            };
                        }
                    }

                    HasSavedState = true;
                    Log.Info(string.Format("Loaded state from {0}: open={1} active={2} recents={3} fontSize={4} hasWindow={5}",
                        StatePath, State.OpenWorkspaces.Count, State.ActiveWorkspace, State.Recents.Count,
                        State.FontSize, State.Window.HasBounds));
                }
                catch (Exception ex)
                {
                    Log.Error("Failed to load state.json from " + StatePath, ex);
                }
            }
        }

        public List<RecentWorkspace> GetRecentsSnapshot()
        {
            lock (_lock)
            {
                return State.Recents
                    .Select(r => new RecentWorkspace { Path = r.Path, LastOpened = r.LastOpened })
                    .ToList();
            }
        }

        public void RecordRecent(string path)
        {
            if (string.IsNullOrWhiteSpace(path)) return;
            var norm = WslPath.Normalize(path);
            var now = DateTimeOffset.UtcNow.ToUnixTimeMilliseconds();

            lock (_lock)
            {
                State.Recents.RemoveAll(r => string.Equals(r.Path, norm, StringComparison.Ordinal));
                State.Recents.Insert(0, new RecentWorkspace { Path = norm, LastOpened = now });
                if (State.Recents.Count > MaxRecents)
                {
                    State.Recents.RemoveRange(MaxRecents, State.Recents.Count - MaxRecents);
                }
                SaveLocked();
            }
        }

        public bool RemoveRecent(string path)
        {
            if (string.IsNullOrWhiteSpace(path)) return false;
            var norm = WslPath.Normalize(path);

            lock (_lock)
            {
                var removed = State.Recents.RemoveAll(r => string.Equals(r.Path, norm, StringComparison.Ordinal)) > 0;
                if (removed)
                {
                    SaveLocked();
                }
                return removed;
            }
        }

        public void SetOpenWorkspaces(IEnumerable<string> paths, string activePath)
        {
            lock (_lock)
            {
                var next = new List<string>();
                var seen = new HashSet<string>(StringComparer.Ordinal);
                if (paths != null)
                {
                    foreach (var p in paths)
                    {
                        if (string.IsNullOrWhiteSpace(p)) continue;
                        var norm = WslPath.Normalize(p);
                        if (seen.Add(norm)) next.Add(norm);
                    }
                }

                State.OpenWorkspaces = next;
                State.ActiveWorkspace = !string.IsNullOrWhiteSpace(activePath)
                    ? WslPath.Normalize(activePath)
                    : (next.Count > 0 ? next[0] : "");
                HasSavedState = true;
                SaveLocked();
            }
        }

        public void SetFontSize(short fontSize)
        {
            var clamped = ClampFontSize(fontSize);
            lock (_lock)
            {
                if (State.FontSize == clamped && HasSavedState) return;
                State.FontSize = clamped;
                HasSavedState = true;
                SaveLocked();
            }
        }

        public void SetSidebarState(double width, bool visible)
        {
            var clampedW = ClampSidebarWidth(width);
            lock (_lock)
            {
                State.SidebarWidth = clampedW;
                State.SidebarVisible = visible;
                HasSavedState = true;
                SaveLocked();
            }
        }

        public void SetPreviewWidth(double width)
        {
            var clamped = ClampPreviewWidth(width);
            lock (_lock)
            {
                if (State.PreviewWidth == clamped) return;
                State.PreviewWidth = clamped;
                HasSavedState = true;
                SaveLocked();
            }
        }

        public void SetWindowBounds(double left, double top, double width, double height, bool maximized)
        {
            if (double.IsNaN(left) || double.IsInfinity(left) ||
                double.IsNaN(top) || double.IsInfinity(top) ||
                double.IsNaN(width) || double.IsInfinity(width) ||
                double.IsNaN(height) || double.IsInfinity(height) ||
                width < 300 || height < 200)
            {
                return;
            }

            lock (_lock)
            {
                State.Window = new WindowBoundsState
                {
                    HasBounds = true,
                    Left = Math.Round(left),
                    Top = Math.Round(top),
                    Width = Math.Round(width),
                    Height = Math.Round(height),
                    Maximized = maximized
                };
                HasSavedState = true;
                SaveLocked();
            }
        }

        private static short ClampFontSize(int size)
        {
            if (size < TerminalThemes.MinFontSize) return TerminalThemes.MinFontSize;
            if (size > TerminalThemes.MaxFontSize) return TerminalThemes.MaxFontSize;
            return (short)size;
        }

        private static double ClampSidebarWidth(double w)
        {
            if (double.IsNaN(w) || double.IsInfinity(w)) return 264;
            if (w < 180) return 180;
            if (w > 540) return 540;
            return Math.Round(w);
        }

        private static double ClampPreviewWidth(double w)
        {
            if (double.IsNaN(w) || double.IsInfinity(w) || w <= 0) return 0;
            return Math.Round(Math.Max(240, Math.Min(1600, w)));
        }

        private static bool TryReadDouble(object val, out double result)
        {
            result = 0;
            if (val == null) return false;
            try
            {
                result = Convert.ToDouble(val);
                return !double.IsNaN(result) && !double.IsInfinity(result);
            }
            catch
            {
                return false;
            }
        }

        private void SaveLocked()
        {
            try
            {
                Directory.CreateDirectory(_dataDir);
                var payload = new Dictionary<string, object>
                {
                    ["openWorkspaces"] = State.OpenWorkspaces.ToArray(),
                    ["activeWorkspace"] = State.ActiveWorkspace ?? "",
                    ["recents"] = State.Recents.Select(r => new Dictionary<string, object>
                    {
                        ["path"] = r.Path,
                        ["lastOpened"] = r.LastOpened
                    }).ToArray(),
                    ["fontSize"] = State.FontSize,
                    ["sidebarWidth"] = Math.Round(State.SidebarWidth),
                    ["sidebarVisible"] = State.SidebarVisible
                };
                if (State.PreviewWidth > 0)
                {
                    payload["previewWidth"] = Math.Round(State.PreviewWidth);
                }

                if (State.Window != null && State.Window.HasBounds)
                {
                    payload["window"] = new Dictionary<string, object>
                    {
                        ["left"] = Math.Round(State.Window.Left),
                        ["top"] = Math.Round(State.Window.Top),
                        ["width"] = Math.Round(State.Window.Width),
                        ["height"] = Math.Round(State.Window.Height),
                        ["maximized"] = State.Window.Maximized
                    };
                }

                var ser = new JavaScriptSerializer { MaxJsonLength = int.MaxValue };
                var json = FormatJson(ser.Serialize(payload));
                var tmpPath = StatePath + ".tmp";
                File.WriteAllText(tmpPath, json, new UTF8Encoding(false));
                File.Copy(tmpPath, StatePath, overwrite: true);
                try { File.Delete(tmpPath); } catch { }
            }
            catch (Exception ex)
            {
                Log.Error("Failed to save state.json to " + StatePath, ex);
            }
        }

        private static string FormatJson(string json)
        {
            if (string.IsNullOrEmpty(json)) return "{}";
            var sb = new StringBuilder(json.Length + 64);
            var indent = 0;
            var inString = false;
            var escaped = false;

            for (var i = 0; i < json.Length; i++)
            {
                var c = json[i];
                if (inString)
                {
                    sb.Append(c);
                    if (escaped) escaped = false;
                    else if (c == '\\') escaped = true;
                    else if (c == '"') inString = false;
                    continue;
                }

                switch (c)
                {
                    case '"':
                        inString = true;
                        sb.Append(c);
                        break;
                    case '{':
                    case '[':
                        sb.Append(c);
                        if (i + 1 < json.Length && (json[i + 1] == '}' || json[i + 1] == ']'))
                        {
                            sb.Append(json[++i]);
                        }
                        else
                        {
                            indent++;
                            sb.Append('\n').Append(' ', indent * 2);
                        }
                        break;
                    case '}':
                    case ']':
                        indent = Math.Max(0, indent - 1);
                        sb.Append('\n').Append(' ', indent * 2).Append(c);
                        break;
                    case ',':
                        sb.Append(",\n").Append(' ', indent * 2);
                        break;
                    case ':':
                        sb.Append(": ");
                        break;
                    default:
                        if (!char.IsWhiteSpace(c)) sb.Append(c);
                        break;
                }
            }

            sb.Append('\n');
            return sb.ToString();
        }
    }
}
