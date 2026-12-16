using System;
using System.Collections.Generic;
using System.Linq;
using System.Runtime.InteropServices;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Controls.Primitives;
using System.Windows.Input;
using System.Windows.Interop;
using System.Windows.Media;
using System.Windows.Media.Effects;
using System.Windows.Shapes;
using System.Windows.Threading;

namespace Deck
{
    /// <summary>提醒卡片上的操作。</summary>
    internal enum AlertAction
    {
        Jump,
        Approve,
        Deny,
        Reply
    }

    /// <summary>提醒卡片的位置：Deck 窗口右上角（前台时）或屏幕右下角（最小化 / 后台时）。</summary>
    internal enum AlertPlacement
    {
        InApp,
        Desktop
    }

    internal sealed class SignalAlert
    {
        public static readonly TimeSpan DoneAutoDismissDuration = TimeSpan.FromSeconds(8);

        public int Id { get; set; }
        public TerminalSession Session { get; set; }
        public WorkspaceItem Workspace { get; set; }
        public SignalKind Kind { get; set; }
        public string Source { get; set; }
        public string Title { get; set; }
        public string Message { get; set; }
        /// <summary>"permission"（工具权限，可用 1 / Esc 应答）、"elicitation"（提问，需要在终端里回答）或空。</summary>
        public string Subtype { get; set; }
        public string Tool { get; set; }
        public string Detail { get; set; }
        public string LocationLabel { get; set; }
        public string AgentLabel { get; set; }
        public DateTime CreatedAt { get; set; }
        public DateTime? ExpiresAt { get; set; }

        public bool IsPermission => Kind == SignalKind.Approval &&
                                    string.Equals(Subtype, "permission", StringComparison.OrdinalIgnoreCase);

        public bool IsElicitation => Kind == SignalKind.Approval &&
                                     string.Equals(Subtype, "elicitation", StringComparison.OrdinalIgnoreCase);

        /// <summary>允许 / 拒绝只对 Claude Code 的工具权限对话框可靠（1 = Yes，Esc = No）。</summary>
        public bool CanApprove => IsPermission;

        public bool CanReply => Kind == SignalKind.Done || IsPermission;

        public string StatusText
        {
            get
            {
                if (Kind != SignalKind.Approval) return "已完成";
                return IsElicitation ? "等待回答" : "待审批";
            }
        }

        public string DisplayDetail
        {
            get
            {
                var title = (Title ?? "").Trim();
                var msg = (Message ?? "").Trim();
                var tool = (Tool ?? "").Trim();

                if (!string.IsNullOrEmpty(tool))
                {
                    if (string.IsNullOrEmpty(msg) ||
                        msg.StartsWith("Permission requested", StringComparison.OrdinalIgnoreCase))
                    {
                        return "请求使用 " + tool;
                    }
                    return tool + " · " + msg;
                }

                if (!string.IsNullOrEmpty(msg))
                {
                    if (!string.IsNullOrEmpty(title) &&
                        !IsGenericTitle(title) &&
                        !msg.StartsWith(title, StringComparison.OrdinalIgnoreCase))
                    {
                        return title + " — " + msg;
                    }
                    return msg;
                }

                if (!string.IsNullOrEmpty(title))
                {
                    return title;
                }

                return Kind == SignalKind.Approval
                    ? "智能体等待你的确认"
                    : "智能体已完成当前任务";
            }
        }

        private static bool IsGenericTitle(string title)
        {
            return string.Equals(title, "Claude Code", StringComparison.OrdinalIgnoreCase) ||
                   string.Equals(title, "Deck", StringComparison.OrdinalIgnoreCase) ||
                   string.Equals(title, "待审批", StringComparison.Ordinal) ||
                   string.Equals(title, "已完成", StringComparison.Ordinal);
        }

        public static SignalAlert Create(int id, TerminalSession session, BridgeSignalEvent ev, SignalKind kind)
        {
            var ws = session.Workspace;
            var wsName = ws?.Name ?? "";
            var tabName = session.TabTitle ?? "";
            string location;
            if (!string.IsNullOrEmpty(wsName) &&
                !string.IsNullOrEmpty(tabName) &&
                !string.Equals(wsName, tabName, StringComparison.Ordinal))
            {
                location = wsName + " / " + tabName;
            }
            else if (!string.IsNullOrEmpty(wsName))
            {
                location = wsName;
            }
            else
            {
                location = tabName;
            }

            var now = DateTime.Now;
            return new SignalAlert
            {
                Id = id,
                Session = session,
                Workspace = ws,
                Kind = kind,
                Source = ev?.Source ?? "",
                Title = ev?.Title ?? "",
                Message = ev?.Message ?? "",
                Subtype = ev?.Subtype ?? "",
                Tool = ev?.Tool ?? "",
                Detail = ev?.Detail ?? "",
                LocationLabel = location,
                AgentLabel = session.Busy && !string.IsNullOrWhiteSpace(session.Fg) ? session.Fg : "",
                CreatedAt = now,
                ExpiresAt = kind == SignalKind.Done ? now.Add(DoneAutoDismissDuration) : (DateTime?)null
            };
        }
    }

    internal static class TaskbarFlasher
    {
        private const uint FlashwStop = 0;
        private const uint FlashwCaption = 0x00000001;
        private const uint FlashwTray = 0x00000002;
        private const uint FlashwAll = FlashwCaption | FlashwTray;
        private const uint FlashwTimerNoFg = 0x0000000C;
        private const uint GaRootOwner = 3;

        [StructLayout(LayoutKind.Sequential)]
        private struct FLASHWINFO
        {
            public uint cbSize;
            public IntPtr hwnd;
            public uint dwFlags;
            public uint uCount;
            public uint dwTimeout;
        }

        [DllImport("user32.dll")]
        [return: MarshalAs(UnmanagedType.Bool)]
        private static extern bool FlashWindowEx(ref FLASHWINFO pwfi);

        [DllImport("user32.dll")]
        private static extern IntPtr GetForegroundWindow();

        [DllImport("user32.dll")]
        [return: MarshalAs(UnmanagedType.Bool)]
        private static extern bool IsIconic(IntPtr hWnd);

        [DllImport("user32.dll")]
        private static extern IntPtr GetAncestor(IntPtr hwnd, uint gaFlags);

        /// <summary>主窗口或它拥有的窗口（对话框、右上角提醒卡片）在前台。</summary>
        public static bool IsWindowInForeground(Window window)
        {
            if (window == null || !window.IsVisible || window.WindowState == WindowState.Minimized)
            {
                return false;
            }

            var hwnd = new WindowInteropHelper(window).Handle;
            if (hwnd == IntPtr.Zero || IsIconic(hwnd))
            {
                return false;
            }

            var fg = GetForegroundWindow();
            if (fg == IntPtr.Zero) return false;
            if (fg == hwnd) return true;
            return GetAncestor(fg, GaRootOwner) == hwnd;
        }

        public static bool StartFlash(Window window, SignalKind kind)
        {
            if (window == null) return false;
            var hwnd = new WindowInteropHelper(window).Handle;
            if (hwnd == IntPtr.Zero) return false;

            var info = new FLASHWINFO
            {
                cbSize = (uint)Marshal.SizeOf(typeof(FLASHWINFO)),
                hwnd = hwnd,
                dwFlags = FlashwAll | FlashwTimerNoFg,
                // Approval flashes continuously until foregrounded; Done flashes 5 times and stays highlighted until foregrounded
                uCount = kind == SignalKind.Approval ? 0u : 5u,
                dwTimeout = 0
            };

            return FlashWindowEx(ref info);
        }

        public static void StopFlash(Window window)
        {
            if (window == null) return;
            var hwnd = new WindowInteropHelper(window).Handle;
            if (hwnd == IntPtr.Zero) return;

            var info = new FLASHWINFO
            {
                cbSize = (uint)Marshal.SizeOf(typeof(FLASHWINFO)),
                hwnd = hwnd,
                dwFlags = FlashwStop,
                uCount = 0,
                dwTimeout = 0
            };

            FlashWindowEx(ref info);
        }
    }
}
