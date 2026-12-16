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
        // =====================================================================
        // Session Management
        // =====================================================================

        private TerminalSession CreateSession(WorkspaceItem ws, string cwd, bool activate = true)
        {
            var normCwd = WslPath.Normalize(string.IsNullOrWhiteSpace(cwd) ? ws.RootPath : cwd);
            var conn = new BridgeTerminalConnection(_bridge, normCwd);
            var term = new TerminalControl
            {
                AutoResize = true,
                Focusable = true,
                Margin = new Thickness(6, 4, 0, 0),
                Visibility = Visibility.Collapsed
            };

            var session = new TerminalSession
            {
                Id = ++_nextSessionId,
                Workspace = ws,
                StartCwd = normCwd,
                CurrentCwd = null,
                Connection = conn,
                Control = term
            };

            if (_config.IsSelfTest)
            {
                var sb = new StringBuilder();
                lock (_selfTestOutputs) _selfTestOutputs[session.Id] = sb;
                conn.TerminalOutput += (_, e) =>
                {
                    lock (sb) sb.Append(e.Data);
                };
            }

            conn.SessionStarted += res => OnSessionStarted(session, res);
            conn.SessionExited += (code, signal) => OnSessionExited(session, code, signal);
            conn.InputWritten += data => OnSessionUserInput(session, data);

            ws.Sessions.Add(session);
            _terminalHost.Children.Add(term);

            session.ThemeCleanup = TerminalThemes.ApplyCampbellWhenReady(term, () => _terminalFontSize, (host, appliedSize) =>
            {
                session.AppliedFontSize = appliedSize;
                if (!session.Exited && host != null && host.Handle != IntPtr.Zero)
                {
                    session.DropTargetCleanup?.Invoke();
                    session.DropTargetCleanup = TerminalDropTarget.Attach(
                        host.Handle,
                        SetTerminalDropHighlight,
                        paths => Dispatcher.BeginInvoke(new Action(() => InsertPathsIntoSession(session, paths))),
                        out var dropHr);
                    _lastDropTargetHr = dropHr;
                }
                if (!session.Exited && term.Columns > 0 && term.Rows > 0)
                {
                    conn.Resize((uint)term.Rows, (uint)term.Columns);
                }
            });
            term.Connection = conn;

            if (activate || ws.ActiveSession == null)
            {
                ws.ActiveSession = session;
            }

            if (activate && _activeWorkspace != ws)
            {
                _activeWorkspace = ws;
            }

            RecomputeAllBadges();
            SyncVisibleTerminal();
            RenderSidebar();
            RenderTabs();
            UpdateWindowTitle();
            UpdateStatusCounts();

            if (activate && _activeWorkspace == ws)
            {
                Dispatcher.BeginInvoke(DispatcherPriority.Input, new Action(FocusActiveTerminal));
            }

            return session;
        }

        private void OnSessionStarted(TerminalSession session, SpawnResult info)
        {
            Dispatcher.BeginInvoke(new Action(() =>
            {
                if (_closing || session.Exited) return;
                session.Sid = info.Sid;
                if (!string.IsNullOrWhiteSpace(info.Cwd))
                {
                    session.StartCwd = WslPath.Normalize(info.Cwd);
                }
                if (!string.IsNullOrWhiteSpace(info.Shell))
                {
                    session.Shell = info.Shell;
                }
                _sessionsBySid[info.Sid] = session;

                RecomputeAllBadges();
                RenderSidebar();
                RenderTabs();
                UpdateWindowTitle();
                if (_activeWorkspace == session.Workspace && _activeWorkspace.ActiveSession == session)
                {
                    FocusActiveTerminal();
                }
            }));
        }

        private void OnSessionExited(TerminalSession session, int code, string signal)
        {
            Dispatcher.BeginInvoke(new Action(() =>
            {
                if (_closing) return;
                if (session.Sid > 0)
                {
                    _sessionsBySid.Remove(session.Sid);
                }
                session.Exited = true;
                session.Busy = false;
                session.Fg = null;
                session.ExitCode = code;
                session.ExitSignal = signal;

                var cleanExit = code == 0 && (string.IsNullOrEmpty(signal) || signal == "0");
                if (cleanExit && session.Workspace.Sessions.Contains(session))
                {
                    CloseSessionInternal(session);
                    SyncVisibleTerminal();
                    RecomputeAllBadges();
                    RenderSidebar();
                    RenderTabs();
                    UpdateWindowTitle();
                    UpdateStatusCounts();
                    FocusActiveTerminal();
                    return;
                }

                RecomputeAllBadges();
                RenderSidebar();
                RenderTabs();
            }));
        }

        private void ActivateSession(TerminalSession session)
        {
            if (session == null) return;
            var ws = session.Workspace;
            if (!_workspaces.Contains(ws) || !ws.Sessions.Contains(session)) return;

            _activeWorkspace = ws;
            ws.ActiveSession = session;
            MarkSessionViewed(session);

            SyncVisibleTerminal();
            RecomputeAllBadges();
            RenderSidebar();
            RenderTabs();
            UpdateWindowTitle();
            FocusActiveTerminal();
        }

        private void CycleActiveWorkspaceSession(int delta)
        {
            var ws = _activeWorkspace;
            if (ws == null || ws.Sessions.Count <= 1) return;
            var idx = ws.Sessions.IndexOf(ws.ActiveSession);
            if (idx < 0) idx = 0;
            var nextIdx = (idx + delta + ws.Sessions.Count) % ws.Sessions.Count;
            ActivateSession(ws.Sessions[nextIdx]);
        }

        private void TryCloseSession(TerminalSession session, bool force = false)
        {
            if (session == null) return;
            var ws = session.Workspace;
            if (!ws.Sessions.Contains(session)) return;

            if (!force && session.Busy && !session.Exited)
            {
                var proc = string.IsNullOrWhiteSpace(session.Fg) ? "程序" : session.Fg;
                var msg = string.Format("会话 \"{0}\" 中正在运行 {1}，确定关闭吗？", session.TabTitle, proc);
                if (!DarkTheme.ShowConfirm(this, "关闭会话", msg, "关闭", isDanger: true))
                {
                    return;
                }
            }

            CloseSessionInternal(session);
            SyncVisibleTerminal();
            RecomputeAllBadges();
            RenderSidebar();
            RenderTabs();
            UpdateWindowTitle();
            UpdateStatusCounts();
            FocusActiveTerminal();
        }

        private void CloseSessionInternal(TerminalSession session)
        {
            var ws = session.Workspace;
            var idx = ws.Sessions.IndexOf(session);
            if (idx >= 0) ws.Sessions.RemoveAt(idx);

            if (session.Sid > 0)
            {
                _sessionsBySid.Remove(session.Sid);
            }

            _notifications?.DismissForSession(session);
            session.Exited = true;
            try { session.ThemeCleanup?.Invoke(); } catch { }
            session.ThemeCleanup = null;
            try { session.DropTargetCleanup?.Invoke(); } catch { }
            session.DropTargetCleanup = null;
            try { session.Connection?.Close(); } catch { }

            if (session.Control != null)
            {
                _terminalHost.Children.Remove(session.Control);
                DisposeTerminalControl(session.Control);
                session.Control = null;
            }

            if (ws.ActiveSession == session)
            {
                if (ws.Sessions.Count > 0)
                {
                    ws.ActiveSession = ws.Sessions[Math.Min(idx, ws.Sessions.Count - 1)];
                }
                else
                {
                    ws.ActiveSession = null;
                }
            }
        }

        private static void DisposeTerminalControl(TerminalControl control)
        {
            try
            {
                control.Connection = null;
                DisposeChildHwndHosts(control);
            }
            catch { }
        }

        private static void DisposeChildHwndHosts(DependencyObject parent)
        {
            if (parent == null) return;
            var count = VisualTreeHelper.GetChildrenCount(parent);
            for (var i = 0; i < count; i++)
            {
                var child = VisualTreeHelper.GetChild(parent, i);
                if (child is HwndHost host)
                {
                    try { host.Dispose(); } catch { }
                }
                else
                {
                    DisposeChildHwndHosts(child);
                }
            }
        }

        private void SyncVisibleTerminal()
        {
            var active = _activeWorkspace?.ActiveSession;
            foreach (var ws in _workspaces)
            {
                foreach (var s in ws.Sessions)
                {
                    if (s.Control == null) continue;
                    var shouldShow = s == active;
                    var target = shouldShow ? Visibility.Visible : Visibility.Collapsed;
                    if (s.Control.Visibility != target)
                    {
                        s.Control.Visibility = target;
                    }
                    if (shouldShow && !s.Exited && s.AppliedFontSize > 0 && s.AppliedFontSize != _terminalFontSize && TerminalThemes.IsReady(s.Control))
                    {
                        TerminalThemes.ApplyCampbell(s.Control, _terminalFontSize);
                        s.AppliedFontSize = _terminalFontSize;
                    }
                }
            }

            UpdateEmptyOverlay();
        }

        private void UpdateEmptyOverlay()
        {
            if (_workspaces.Count == 0)
            {
                _emptyTitle.Text = "没有打开的工作台";
                _emptyHint.Text = "点击左上角“+ 添加工作台”打开一个 WSL 文件夹";
                _emptyActionBtn.Content = "添加工作台";
                _emptyOverlay.Visibility = Visibility.Visible;
            }
            else if (_activeWorkspace == null || _activeWorkspace.ActiveSession == null)
            {
                _emptyTitle.Text = "当前工作台没有打开的会话";
                _emptyHint.Text = "点击下方按钮，或在左侧右键任意文件夹打开 bash";
                _emptyActionBtn.Content = "新建 bash";
                _emptyOverlay.Visibility = Visibility.Visible;
            }
            else
            {
                _emptyOverlay.Visibility = Visibility.Collapsed;
            }
        }

        private void FocusActiveTerminal()
        {
            var term = _activeWorkspace?.ActiveSession?.Control;
            if (term != null && term.Visibility == Visibility.Visible)
            {
                Dispatcher.BeginInvoke(DispatcherPriority.Input, new Action(() =>
                {
                    if (term.Visibility == Visibility.Visible)
                    {
                        term.Focus();
                    }
                }));
            }
        }

        private void UpdateWindowTitle()
        {
            if (_activeWorkspace == null)
            {
                Title = "Deck";
                return;
            }

            var session = _activeWorkspace.ActiveSession;
            if (session != null)
            {
                var sub = session.TabSubTitle;
                Title = string.IsNullOrEmpty(sub)
                    ? string.Format("Deck — {0} ({1})", _activeWorkspace.Name, session.TabTitle)
                    : string.Format("Deck — {0} ({1} · {2})", _activeWorkspace.Name, session.TabTitle, sub);
            }
            else
            {
                Title = "Deck — " + _activeWorkspace.Name;
            }
        }

        private void UpdateStatusCounts()
        {
            var totalSessions = _workspaces.Sum(w => w.Sessions.Count(s => !s.Exited));
            var totalAgents = _workspaces.Sum(w => w.Sessions.Count(s => s.IsAgentRunning));
            if (totalAgents > 0)
            {
                _statusSessions.Text = string.Format("{0} 智能体 / {1} 会话", totalAgents, totalSessions);
            }
            else if (totalSessions > 0)
            {
                _statusSessions.Text = string.Format("{0} 会话", totalSessions);
            }
            else
            {
                _statusSessions.Text = "";
            }
        }
    }
}
