using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Controls.Primitives;
using System.Windows.Input;
using System.Windows.Interop;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using System.Windows.Shapes;
using System.Windows.Threading;
using Microsoft.Terminal.Wpf;

namespace Deck
{
    internal sealed partial class MainWindow
    {
        /// <summary>终端区在屏幕上的矩形（DIP），窗口内提醒卡片贴在它的右上角。</summary>
        private Rect? GetInAppAlertAnchor()
        {
            if (!IsLoaded || !IsVisible || WindowState == WindowState.Minimized || _terminalHostBorder == null) return null;
            var w = _terminalHostBorder.ActualWidth;
            var h = _terminalHostBorder.ActualHeight;
            if (w <= 0 || h <= 0) return null;
            var source = PresentationSource.FromVisual(_terminalHostBorder);
            if (source?.CompositionTarget == null) return null;
            try
            {
                var toDip = source.CompositionTarget.TransformFromDevice;
                var tl = toDip.Transform(_terminalHostBorder.PointToScreen(new Point(0, 0)));
                var br = toDip.Transform(_terminalHostBorder.PointToScreen(new Point(w, h)));
                return new Rect(tl, br);
            }
            catch (InvalidOperationException)
            {
                return null;
            }
        }

        private bool IsSessionAlive(TerminalSession session)
        {
            return session != null &&
                   !session.Exited &&
                   session.Connection != null &&
                   session.Workspace != null &&
                   _workspaces.Contains(session.Workspace) &&
                   session.Workspace.Sessions.Contains(session);
        }

        private void OnNotificationAction(SignalAlert alert, AlertAction action, string text)
        {
            if (_closing || alert == null) return;
            var session = alert.Session;

            if (action == AlertAction.Jump)
            {
                OnNotificationClicked(alert);
                return;
            }

            if (!IsSessionAlive(session))
            {
                Log.Info("Alert action ignored, session gone: action=" + action);
                return;
            }

            switch (action)
            {
                case AlertAction.Approve:
                    // Claude Code 权限对话框：数字键直接选中对应选项，1 = Yes
                    session.Connection.WriteInput("1");
                    break;
                case AlertAction.Deny:
                    session.Connection.WriteInput("\x1b");
                    break;
                case AlertAction.Reply:
                    _ = SendAlertReplyAsync(session, alert.CanApprove, text);
                    break;
            }

            Log.Info(string.Format("Alert action sent to PTY: sid={0} action={1} kind={2}", session.Sid, action, alert.Kind));
            ClearSessionUnreadSignal(session);
        }

        /// <summary>
        /// 在提醒卡片里回复：审批中先 Esc 拒绝当前这一步（Claude 回到输入框），再输入文字并回车。
        /// 文字和回车分两次写，避免被当成粘贴里的换行。
        /// </summary>
        private async Task SendAlertReplyAsync(TerminalSession session, bool rejectFirst, string text)
        {
            var oneLine = (text ?? "").Replace("\r\n", " ").Replace('\n', ' ').Replace('\r', ' ').Trim();
            if (oneLine.Length == 0) return;
            try
            {
                if (rejectFirst)
                {
                    session.Connection?.WriteInput("\x1b");
                    await Task.Delay(700);
                }
                if (!IsSessionAlive(session)) return;
                session.Connection.WriteInput(oneLine);
                await Task.Delay(150);
                if (!IsSessionAlive(session)) return;
                session.Connection.WriteInput("\r");
                Log.Info(string.Format("Alert reply sent: sid={0} rejectFirst={1} chars={2}", session.Sid, rejectFirst, oneLine.Length));
            }
            catch (Exception ex)
            {
                Log.Error("Failed to send alert reply", ex);
            }
        }

        /// <summary>
        /// 看到了某个会话：「已完成」算已读；「待审批」要等真正处理（终端里按键或卡片按钮）才清除。
        /// </summary>
        private void MarkSessionViewed(TerminalSession session)
        {
            if (session == null) return;
            if (session.UnreadSignal == SignalKind.Approval) return;
            ClearSessionUnreadSignal(session);
        }

        private List<TerminalSession> GetPendingSessions()
        {
            return _workspaces
                .SelectMany(w => w.Sessions)
                .Where(s => !s.Exited && s.UnreadSignal != SignalKind.None)
                .OrderBy(s => s.UnreadSignal == SignalKind.Approval ? 0 : 1)
                .ThenBy(s => s.LastSignalAt ?? DateTime.MaxValue)
                .ToList();
        }

        private void JumpToNextPendingSession()
        {
            var pending = GetPendingSessions();
            if (pending.Count == 0) return;
            var current = _activeWorkspace?.ActiveSession;
            var idx = current == null ? -1 : pending.IndexOf(current);
            var next = pending[(idx + 1) % pending.Count];
            Log.Info(string.Format("Pending pill: jump to sid={0} kind={1} ({2} pending)", next.Sid, next.UnreadSignal, pending.Count));
            ActivateSession(next);
        }

        private void UpdatePendingPill()
        {
            if (_pendingPill == null) return;
            var pending = GetPendingSessions();
            var approvals = pending.Count(s => s.UnreadSignal == SignalKind.Approval);
            var dones = pending.Count - approvals;
            if (pending.Count == 0)
            {
                _pendingPill.Visibility = Visibility.Collapsed;
                _pendingPill.ToolTip = null;
                return;
            }

            var accent = approvals > 0 ? DarkTheme.ApprovalBrush : DarkTheme.DoneBrush;
            _pendingPillDot.Fill = accent;
            _pendingPillText.Foreground = accent;
            _pendingPill.Background = approvals > 0 ? DarkTheme.ApprovalBannerBgBrush : DarkTheme.DoneBannerBgBrush;
            _pendingPill.BorderBrush = approvals > 0 ? DarkTheme.ApprovalBannerBorderBrush : DarkTheme.DoneBannerBorderBrush;

            var parts = new List<string>();
            if (approvals > 0) parts.Add(approvals + " 待审批");
            if (dones > 0) parts.Add(dones + " 已完成");
            _pendingPillText.Text = string.Join(" · ", parts);

            var sb = new StringBuilder();
            foreach (var s in pending)
            {
                if (sb.Length > 0) sb.AppendLine();
                sb.Append(s.UnreadSignal == SignalKind.Approval ? "● 待审批  " : "● 已完成  ");
                var ws = s.Workspace?.Name ?? "";
                var tab = s.TabTitle ?? "";
                sb.Append(string.IsNullOrEmpty(ws) || ws == tab ? tab : ws + " / " + tab);
            }
            sb.AppendLine().Append("点击依次跳转");
            _pendingPill.ToolTip = sb.ToString();
            _pendingPill.Visibility = Visibility.Visible;
        }

        private void OnNotificationClicked(SignalAlert alert)
        {
            if (_closing || alert == null) return;

            // Switch target session BEFORE BringToForeground so OnWindowActivated
            // does not accidentally mark the previously active session as read.
            var session = alert.Session;
            if (session != null &&
                !session.Exited &&
                session.Workspace != null &&
                _workspaces.Contains(session.Workspace) &&
                session.Workspace.Sessions.Contains(session))
            {
                ActivateSession(session);
            }
            else if (alert.Workspace != null && _workspaces.Contains(alert.Workspace))
            {
                SelectWorkspace(alert.Workspace);
            }

            BringToForeground();
        }

        private void OnBridgeSignalReceived(BridgeSignalEvent ev)
        {
            Dispatcher.BeginInvoke(new Action(() =>
            {
                if (_closing) return;
                if (!_sessionsBySid.TryGetValue(ev.Sid, out var session)) return;

                var kind = string.Equals(ev.Kind, "approval", StringComparison.OrdinalIgnoreCase)
                    ? SignalKind.Approval
                    : SignalKind.Done;
                var now = DateTime.Now;
                var inForeground = TaskbarFlasher.IsWindowInForeground(this);
                var isActiveSession = _activeWorkspace == session.Workspace &&
                                      _activeWorkspace.ActiveSession == session;

                Log.Info(string.Format(
                    "Signal received: sid={0} kind={1} subtype={2} source={3} inForeground={4} isActiveSession={5} windowState={6} title='{7}' msg='{8}' tool='{9}' detail='{10}'",
                    ev.Sid, kind, ev.Subtype ?? "", ev.Source ?? "", inForeground, isActiveSession, WindowState,
                    ev.Title ?? "", ev.Message ?? "", ev.Tool ?? "", ev.Detail ?? ""));

                // 同一个权限对话框会先收到 PermissionRequest（带命令），约 6 秒无操作后再收到
                // Notification(permission_prompt)（只有一句通用提示）：合并成一条，不重复弹
                if (kind == SignalKind.Approval &&
                    session.UnreadSignal == SignalKind.Approval &&
                    session.LastSignalAt.HasValue &&
                    now - session.LastSignalAt.Value < TimeSpan.FromMinutes(2) &&
                    (string.IsNullOrEmpty(ev.Tool) || string.IsNullOrEmpty(session.LastSignalTool)))
                {
                    if (!string.IsNullOrEmpty(ev.Tool))
                    {
                        ApplySignalToSession(session, kind, ev, now);
                        _notifications?.RefreshContent(session, ev);
                        RenderTabs();
                    }
                    Log.Info("Signal merged into pending approval: sid=" + ev.Sid);
                    _selfTestSignalTcs?.TrySetResult(ev);
                    return;
                }

                // 终端输出里的「完成」通知不覆盖尚未处理的审批
                var shouldUpdateStatus = kind == SignalKind.Approval ||
                                         session.UnreadSignal != SignalKind.Approval ||
                                         string.Equals(ev.Source, "hook", StringComparison.OrdinalIgnoreCase);
                if (!shouldUpdateStatus)
                {
                    Log.Info("Signal ignored, approval still pending: sid=" + ev.Sid);
                    _selfTestSignalTcs?.TrySetResult(ev);
                    return;
                }

                ApplySignalToSession(session, kind, ev, now);

                if (inForeground && isActiveSession && kind == SignalKind.Done)
                {
                    // 正在看这个会话且只是「已完成」：只更新状态点，不打扰
                    _notifications?.DismissForSession(session);
                }
                else
                {
                    // 待审批总是弹卡片（哪怕正看着这个会话，卡片上可以直接允许 / 拒绝 / 回复）；
                    // 窗口在前台 -> 终端区右上角；最小化或在后台 -> 屏幕右下角 + 任务栏闪烁
                    var alert = _notifications.CreateAlert(session, ev, kind);
                    _notifications.Show(alert, inForeground ? AlertPlacement.InApp : AlertPlacement.Desktop);
                }

                RecomputeAllBadges();
                RenderSidebar();
                RenderTabs();

                _selfTestSignalTcs?.TrySetResult(ev);
            }));
        }

        private void OnBridgeExited(int code)
        {
            Dispatcher.BeginInvoke(new Action(() =>
            {
                if (_closing) return;
                _statusDot.Fill = DarkTheme.DangerBrush;
                _statusLabel.Text = "WSL 服务已断开 (code " + code + ")";
            }));
        }

        private void OnSessionUserInput(TerminalSession session, string data)
        {
            if (session == null || string.IsNullOrEmpty(data)) return;
            if (IsTerminalProtocolResponse(data)) return;
            if (session.UnreadSignal == SignalKind.None) return;

            Dispatcher.BeginInvoke(new Action(() =>
            {
                if (_closing) return;
                if (session.UnreadSignal == SignalKind.None) return;
                if (_activeWorkspace == session.Workspace &&
                    _activeWorkspace.ActiveSession == session &&
                    TaskbarFlasher.IsWindowInForeground(this))
                {
                    ClearSessionUnreadSignal(session);
                }
            }));
        }

        private static bool IsTerminalProtocolResponse(string data)
        {
            if (string.IsNullOrEmpty(data) || data[0] != '\x1b') return false;
            // 焦点进出报告（程序开了 ?1004h 时，点一下窗口就会发），不算用户在处理这个会话
            if (data == "\x1b[I" || data == "\x1b[O") return true;
            if (data.StartsWith("\x1b[", StringComparison.Ordinal))
            {
                var last = data[data.Length - 1];
                if (last == 'R' || last == 'c' || last == 'n') return true;
            }
            if (data.StartsWith("\x1b]", StringComparison.Ordinal)) return true;
            return false;
        }

        private static void ApplySignalToSession(TerminalSession session, SignalKind kind, BridgeSignalEvent ev, DateTime at)
        {
            session.UnreadSignal = kind;
            session.LastSignalTitle = ev.Title;
            session.LastSignalMessage = ev.Message;
            session.LastSignalSource = ev.Source;
            session.LastSignalSubtype = ev.Subtype;
            session.LastSignalTool = ev.Tool;
            session.LastSignalDetail = ev.Detail;
            session.LastSignalAt = at;
        }

        private void ClearSessionUnreadSignal(TerminalSession session)
        {
            if (session == null) return;
            _notifications?.DismissForSession(session);
            if (session.UnreadSignal == SignalKind.None) return;
            session.UnreadSignal = SignalKind.None;
            session.LastSignalTitle = null;
            session.LastSignalMessage = null;
            session.LastSignalSource = null;
            session.LastSignalSubtype = null;
            session.LastSignalTool = null;
            session.LastSignalDetail = null;
            session.LastSignalAt = null;
            RecomputeAllBadges();
            RenderSidebar();
            RenderTabs();
        }
    }
}
