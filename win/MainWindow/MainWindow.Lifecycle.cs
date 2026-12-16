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
        private async void OnLoaded(object sender, RoutedEventArgs e)
        {
            ComponentDispatcher.ThreadFilterMessage += OnThreadFilterMessage;
            _singleInstance?.SetMessageHandler(OnSingleInstanceMessage);

            try
            {
                _bridge.Start();
                var ready = await _bridge.ReadyTask;
                _statusDot.Fill = DarkTheme.DoneBrush;
                _statusLabel.Text = "WSL · " + _bridge.Distro;
                _infoTimer.Start();

                // 测试实例（--instance= / --selftest=）不碰开始菜单快捷方式和资源管理器右键菜单：
                // 它们都写"当前 exe 路径"，验证脚本从临时目录跑一次就会把入口全指到临时副本上
                if (!_config.IsSelfTest && string.Equals(_config.InstanceName, "default", StringComparison.OrdinalIgnoreCase))
                {
                    JumpListManager.EnsureStartMenuShortcut();
                    ExplorerContextMenu.Ensure();
                }

                if (_config.IsSelfTest)
                {
                    _ = RunSelfTestAsync();
                    return;
                }

                await RestoreAndOpenInitialWorkspacesAsync(ready);
                _startupReadyTcs.TrySetResult(true);
            }
            catch (Exception ex)
            {
                Log.Error("Bridge initialization failed", ex);
                _statusDot.Fill = DarkTheme.DangerBrush;
                _statusLabel.Text = "WSL 连接失败";
                _startupReadyTcs.TrySetException(ex);
                UpdateEmptyOverlay();
            }
        }

        private async Task RestoreAndOpenInitialWorkspacesAsync(ReadyInfo ready)
        {
            _suppressPersist = true;
            try
            {
                var savedActive = _stateStore.State.ActiveWorkspace;
                WorkspaceItem savedActiveWs = null;

                // 1. Restore previously open workspaces from state.json (if any)
                if (_stateStore.HasSavedState && _stateStore.State.OpenWorkspaces.Count > 0)
                {
                    foreach (var savedPath in _stateStore.State.OpenWorkspaces.ToList())
                    {
                        var err = await AddWorkspaceAsync(savedPath, activate: false, recordRecent: false);
                        if (err != null)
                        {
                            Log.Info("Skipped missing saved workspace " + savedPath + ": " + err);
                        }
                        else if (!string.IsNullOrEmpty(savedActive))
                        {
                            var ws = _workspaces.LastOrDefault();
                            if (ws != null && string.Equals(ws.RootPath, savedActive, StringComparison.Ordinal))
                            {
                                savedActiveWs = ws;
                            }
                        }
                    }
                }

                // 2. Add and activate any workspaces explicitly requested via CLI (--open=, positional, --cwd=)
                if (_config.CliWorkspaces.Count > 0)
                {
                    string lastErr = null;
                    var openedAny = false;
                    foreach (var cliPath in _config.CliWorkspaces)
                    {
                        var err = await AddWorkspaceAsync(cliPath, activate: true, recordRecent: true);
                        if (err != null)
                        {
                            Log.Error("Failed to open CLI workspace " + cliPath + ": " + err);
                            lastErr = err;
                        }
                        else
                        {
                            openedAny = true;
                        }
                    }

                    if (!openedAny && _workspaces.Count > 0)
                    {
                        SelectWorkspace(savedActiveWs ?? _workspaces[0]);
                    }
                    if (lastErr != null)
                    {
                        ShowAddWorkspaceError(lastErr);
                    }
                }
                else if (_workspaces.Count > 0)
                {
                    SelectWorkspace(savedActiveWs ?? _workspaces[0]);
                }
                else if (!_stateStore.HasSavedState)
                {
                    // First-ever launch: open defaults from config.json
                    var openedAny = false;
                    foreach (var defPath in _config.DefaultWorkspaces)
                    {
                        var err = await AddWorkspaceAsync(defPath, activate: !openedAny, recordRecent: true);
                        if (err == null)
                        {
                            openedAny = true;
                        }
                        else
                        {
                            Log.Error("Failed to open default workspace " + defPath + ": " + err);
                        }
                    }

                    if (!openedAny)
                    {
                        await AddWorkspaceAsync(ready.Home, activate: true, recordRecent: true);
                    }
                }
                else if (_stateStore.State.OpenWorkspaces.Count > 0)
                {
                    // All previously saved workspaces vanished on disk; fall back to home
                    await AddWorkspaceAsync(ready.Home, activate: true, recordRecent: true);
                }
                else
                {
                    // User closed all workspaces before quitting
                    UpdateEmptyOverlay();
                }
            }
            finally
            {
                _suppressPersist = false;
            }

            PersistOpenWorkspaces();
            SyncJumpList();
        }

        private void OnSingleInstanceMessage(SingleInstanceMessage msg)
        {
            if (msg == null) return;
            Dispatcher.BeginInvoke(new Action(async () =>
            {
                if (_closing) return;
                Log.Info(string.Format("SingleInstance received message: workspaces=[{0}] activate={1}",
                    string.Join(", ", msg.Workspaces), msg.Activate));

                if (msg.Activate)
                {
                    BringToForeground();
                }

                try
                {
                    await _startupReadyTcs.Task;
                }
                catch
                {
                    return;
                }

                if (_closing) return;

                foreach (var wsPath in msg.Workspaces)
                {
                    var err = await AddWorkspaceAsync(wsPath, activate: true, recordRecent: true);
                    if (err != null)
                    {
                        Log.Error("SingleInstance failed to add workspace " + wsPath + ": " + err);
                        ShowAddWorkspaceError(err);
                    }
                }

                _selfTestPipeTcs?.TrySetResult(msg);
            }));
        }

        private void BringToForeground()
        {
            try
            {
                if (WindowState == WindowState.Minimized)
                {
                    WindowState = WindowState.Normal;
                }
                var hwnd = new WindowInteropHelper(this).Handle;
                if (hwnd != IntPtr.Zero)
                {
                    ShowWindow(hwnd, SwRestore);
                }
                Show();

                var fg = GetForegroundWindow();
                var curTid = GetCurrentThreadId();
                uint fgTid = 0;
                var attached = false;
                if (fg != IntPtr.Zero && fg != hwnd)
                {
                    fgTid = GetWindowThreadProcessId(fg, out _);
                    if (fgTid != 0 && fgTid != curTid)
                    {
                        attached = AttachThreadInput(curTid, fgTid, true);
                    }
                }

                try
                {
                    Activate();
                    var prevTopmost = Topmost;
                    Topmost = true;
                    Topmost = prevTopmost;
                    if (hwnd != IntPtr.Zero)
                    {
                        BringWindowToTop(hwnd);
                        if (!SetForegroundWindow(hwnd))
                        {
                            SwitchToThisWindow(hwnd, true);
                        }
                    }
                }
                finally
                {
                    if (attached)
                    {
                        AttachThreadInput(curTid, fgTid, false);
                    }
                }

                FocusActiveTerminal();
            }
            catch (Exception ex)
            {
                Log.Error("BringToForeground failed", ex);
            }
        }

        private void PersistOpenWorkspaces()
        {
            if (_suppressPersist || _stateStore == null) return;
            _stateStore.SetOpenWorkspaces(
                _workspaces.Select(w => w.RootPath),
                _activeWorkspace?.RootPath ?? "");
        }

        private void RecordRecentAndSyncJumpList(string normPath)
        {
            if (_stateStore == null || string.IsNullOrWhiteSpace(normPath)) return;
            _stateStore.RecordRecent(normPath);
            SyncJumpList();
            if (_addWorkspaceBar != null && _addWorkspaceBar.Visibility == Visibility.Visible)
            {
                RefreshAddWorkspaceList();
            }
        }

        private void RemoveRecentAndSyncJumpList(string path)
        {
            if (_stateStore == null || string.IsNullOrWhiteSpace(path)) return;
            if (_stateStore.RemoveRecent(path))
            {
                SyncJumpList();
                if (_addWorkspaceBar != null && _addWorkspaceBar.Visibility == Visibility.Visible)
                {
                    RefreshAddWorkspaceList();
                }
            }
        }

        private void SyncJumpList()
        {
            if (_stateStore == null) return;
            _lastJumpListOk = JumpListManager.Update(
                _stateStore.GetRecentsSnapshot(),
                _bridge.Home,
                removedPath => Dispatcher.BeginInvoke(new Action(() => RemoveRecentAndSyncJumpList(removedPath))));
        }

        private void OnWindowActivated(object sender, EventArgs e)
        {
            if (!IsLoaded || _closing) return;
            ScheduleAlertPlacementSync();
            // 最小化的一瞬间 WPF 偶尔会补发一次 Activated，这时用户并没有在看
            if (WindowState == WindowState.Minimized) return;
            var activeSession = _activeWorkspace?.ActiveSession;
            _notifications?.OnMainWindowActivated(activeSession);
            if (activeSession != null)
            {
                MarkSessionViewed(activeSession);
                if (_addWorkspaceBar.Visibility != Visibility.Visible)
                {
                    FocusActiveTerminal();
                }
            }
        }

        private void OnWindowDeactivated(object sender, EventArgs e)
        {
            if (!IsLoaded || _closing) return;
            ScheduleAlertPlacementSync();
        }

        /// <summary>
        /// 等前台切换尘埃落定后，按主窗口实际是否在前台摆放提醒卡片。
        /// 前台切到自己拥有的窗口（右上角卡片里打字、确认对话框）也算在前台。
        /// </summary>
        private void ScheduleAlertPlacementSync()
        {
            Dispatcher.BeginInvoke(DispatcherPriority.Background, new Action(() =>
            {
                if (_closing || !IsLoaded) return;
                _notifications?.SyncPlacement(TaskbarFlasher.IsWindowInForeground(this));
            }));
        }

        private void OnClosed(object sender, EventArgs e)
        {
            _closing = true;
            _infoTimer.Stop();
            _fontBadgeTimer?.Stop();
            _notifications?.Dispose();
            ComponentDispatcher.ThreadFilterMessage -= OnThreadFilterMessage;
            _singleInstance?.SetMessageHandler(null);

            PersistWindowState();
            PersistOpenWorkspaces();

            foreach (var ws in _workspaces.ToList())
            {
                foreach (var session in ws.Sessions.ToList())
                {
                    try { session.ThemeCleanup?.Invoke(); } catch { }
                    session.ThemeCleanup = null;
                    try { session.DropTargetCleanup?.Invoke(); } catch { }
                    session.DropTargetCleanup = null;
                    try { session.Connection?.Close(); } catch { }
                    if (session.Control != null)
                    {
                        DisposeTerminalControl(session.Control);
                    }
                }
            }

            _bridge.Dispose();
        }
    }
}
