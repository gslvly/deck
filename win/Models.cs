using System;
using System.Collections.Generic;
using System.Text.RegularExpressions;
using Microsoft.Terminal.Wpf;

namespace Deck
{
    internal enum SignalKind
    {
        None = 0,
        Done = 1,
        Approval = 2
    }

    internal static class WslPath
    {
        public static string Normalize(string path)
        {
            if (string.IsNullOrWhiteSpace(path)) return "/";
            var p = path.Trim().Replace('\\', '/');
            while (p.Contains("//"))
            {
                p = p.Replace("//", "/");
            }
            if (p.Length > 1 && p.EndsWith("/", StringComparison.Ordinal))
            {
                p = p.TrimEnd('/');
            }
            return p.Length == 0 ? "/" : p;
        }

        public static string BaseName(string path)
        {
            var p = Normalize(path);
            if (p == "/") return "/";
            var idx = p.LastIndexOf('/');
            return idx < 0 ? p : p.Substring(idx + 1);
        }

        public static string DirName(string path)
        {
            var p = Normalize(path);
            if (p == "/") return "/";
            var idx = p.LastIndexOf('/');
            if (idx <= 0) return "/";
            return p.Substring(0, idx);
        }

        public static string Join(string parent, string name)
        {
            var p = Normalize(parent);
            var n = (name ?? "").TrimStart('/');
            if (p == "/") return "/" + n;
            return p + "/" + n;
        }

        public static string Shorten(string path, string home)
        {
            if (string.IsNullOrEmpty(path)) return "";
            var p = Normalize(path);
            if (string.IsNullOrEmpty(home) || home == "/") return p;
            var h = Normalize(home);
            if (string.Equals(p, h, StringComparison.Ordinal)) return "~";
            if (p.StartsWith(h + "/", StringComparison.Ordinal))
            {
                return "~" + p.Substring(h.Length);
            }
            return p;
        }

        public static bool IsUnder(string candidate, string folder)
        {
            if (string.IsNullOrEmpty(candidate) || string.IsNullOrEmpty(folder)) return false;
            var c = Normalize(candidate);
            var f = Normalize(folder);
            if (f == "/") return c.StartsWith("/", StringComparison.Ordinal);
            return string.Equals(c, f, StringComparison.Ordinal) ||
                   c.StartsWith(f + "/", StringComparison.Ordinal);
        }

        public static string ToUncPath(string wslPath, string distro)
        {
            var p = Normalize(wslPath);
            var d = string.IsNullOrWhiteSpace(distro) ? "Ubuntu" : distro.Trim();
            var winRel = p.TrimStart('/').Replace('/', '\\');
            if (string.IsNullOrEmpty(winRel))
            {
                return @"\\wsl.localhost\" + d;
            }
            return @"\\wsl.localhost\" + d + @"\" + winRel;
        }

        private static readonly Regex SafeShellTokenRegex = new Regex(@"^[A-Za-z0-9_@%+=:,./-]+$", RegexOptions.Compiled);
        private static readonly Regex DrivePathRegex = new Regex(@"^([A-Za-z]):[\\/]?(.*)$", RegexOptions.Compiled);
        private static readonly Regex WslUncRegex = new Regex(@"^\\\\wsl(?:\.localhost|\$)\\([^\\]+)(\\.*)?$", RegexOptions.Compiled | RegexOptions.IgnoreCase);

        public static string RelativeTo(string path, string baseDir)
        {
            if (string.IsNullOrWhiteSpace(path)) return "";
            var p = Normalize(path);
            if (string.IsNullOrWhiteSpace(baseDir)) return p;
            var b = Normalize(baseDir);
            if (string.Equals(p, b, StringComparison.Ordinal)) return ".";
            if (IsUnder(p, b))
            {
                return b == "/" ? p.Substring(1) : p.Substring(b.Length + 1);
            }
            return p;
        }

        public static string InsertForm(string path, string cwd)
        {
            if (string.IsNullOrWhiteSpace(path)) return "";
            var p = Normalize(path);
            if (string.IsNullOrWhiteSpace(cwd)) return p;
            var b = Normalize(cwd);
            if (IsUnder(p, b) && !string.Equals(p, b, StringComparison.Ordinal))
            {
                return RelativeTo(p, b);
            }
            return p;
        }

        public static string ShellQuote(string text)
        {
            if (string.IsNullOrEmpty(text)) return "''";
            if (SafeShellTokenRegex.IsMatch(text)) return text;
            return "'" + text.Replace("'", "'\\''") + "'";
        }

        public static string FromWindowsPath(string winPath)
        {
            if (string.IsNullOrWhiteSpace(winPath)) return null;
            var w = winPath.Trim();

            var m = DrivePathRegex.Match(w);
            if (m.Success)
            {
                var drive = m.Groups[1].Value.ToLowerInvariant();
                var rest = m.Groups[2].Value.Replace('\\', '/').TrimStart('/');
                var combined = string.IsNullOrEmpty(rest) ? "/mnt/" + drive : "/mnt/" + drive + "/" + rest;
                return Normalize(combined);
            }

            m = WslUncRegex.Match(w);
            if (m.Success)
            {
                var rest = m.Groups[2].Value;
                if (string.IsNullOrEmpty(rest)) return "/";
                return Normalize(rest.Replace('\\', '/'));
            }

            if (w.StartsWith("/", StringComparison.Ordinal))
            {
                return Normalize(w);
            }

            return null;
        }
    }

    internal sealed class TerminalSession
    {
        private static readonly string[] KnownAgents =
        {
            "claude",
            "codex",
            "aider",
            "goose",
            "opencode",
            "gemini",
            "amp",
            "copilot",
            "cursor-agent"
        };

        public int Id { get; set; }
        public int Sid { get; set; }
        public WorkspaceItem Workspace { get; set; }
        public string StartCwd { get; set; }
        public string CurrentCwd { get; set; }
        public string Fg { get; set; }
        public bool Busy { get; set; }
        public string Shell { get; set; } = "bash";
        public bool Exited { get; set; }
        public int ExitCode { get; set; }
        public string ExitSignal { get; set; }
        public SignalKind UnreadSignal { get; set; } = SignalKind.None;
        public string LastSignalTitle { get; set; }
        public string LastSignalMessage { get; set; }
        public string LastSignalSource { get; set; }
        public DateTime? LastSignalAt { get; set; }

        public BridgeTerminalConnection Connection { get; set; }
        public TerminalControl Control { get; set; }
        public Action ThemeCleanup { get; set; }
        public Action DropTargetCleanup { get; set; }
        public short AppliedFontSize { get; set; }

        public string EffectiveCwd => !string.IsNullOrWhiteSpace(CurrentCwd) ? CurrentCwd : StartCwd;

        public bool IsAgentRunning => !Exited && Busy && IsKnownAgent(Fg);

        public string TabTitle => WslPath.BaseName(EffectiveCwd);

        public string TabSubTitle
        {
            get
            {
                if (Exited) return "已退出";
                if (Busy && !string.IsNullOrWhiteSpace(Fg)) return Fg;
                return "";
            }
        }

        public static bool IsKnownAgent(string fg)
        {
            if (string.IsNullOrWhiteSpace(fg)) return false;
            var lower = fg.Trim().ToLowerInvariant();
            foreach (var agent in KnownAgents)
            {
                if (lower == agent ||
                    lower.StartsWith(agent + "-", StringComparison.Ordinal) ||
                    lower.StartsWith(agent + "_", StringComparison.Ordinal))
                {
                    return true;
                }
            }
            return false;
        }
    }

    internal sealed class ExplorerNode
    {
        public WorkspaceItem Workspace { get; set; }
        public string Path { get; set; }
        public string Name { get; set; }
        public bool IsRoot { get; set; }
        public bool IsDir { get; set; }
        public bool IsLink { get; set; }
        public bool IsHidden { get; set; }
        public int Depth { get; set; }

        public bool IsExpanded { get; set; }
        public bool IsLoaded { get; set; }
        public bool IsLoading { get; set; }
        public string Error { get; set; }
        public List<ExplorerNode> Children { get; } = new List<ExplorerNode>();

        // Badge state computed from Workspace.Sessions
        public int BadgeCount { get; set; }
        public int BadgeTotalSessions { get; set; }
        public int BadgeAgentCount { get; set; }
        public bool BadgeHasAgents => BadgeAgentCount > 0;
        public SignalKind BadgeSignal { get; set; } = SignalKind.None;
    }

    internal sealed class WorkspaceItem
    {
        public int Id { get; set; }
        public string RootPath { get; set; }
        public string Name { get; set; }
        public ExplorerNode RootNode { get; set; }
        public List<TerminalSession> Sessions { get; } = new List<TerminalSession>();
        public TerminalSession ActiveSession { get; set; }
        public Dictionary<string, ExplorerNode> NodesByPath { get; } = new Dictionary<string, ExplorerNode>(StringComparer.Ordinal);
    }
}
