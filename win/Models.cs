using System;
using System.Collections.Generic;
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
