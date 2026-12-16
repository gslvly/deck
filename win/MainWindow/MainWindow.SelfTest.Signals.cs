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
        private async Task<BridgeSignalEvent> TriggerSignalCommandAsync(TerminalSession session, string bashCmd, int timeoutMs = 8000)
        {
            var tcs = new TaskCompletionSource<BridgeSignalEvent>(TaskCreationOptions.RunContinuationsAsynchronously);
            _selfTestSignalTcs = tcs;
            session.Connection.WriteInput(bashCmd + "\r");

            var done = await Task.WhenAny(tcs.Task, Task.Delay(timeoutMs));
            _selfTestSignalTcs = null;
            if (done != tcs.Task)
            {
                throw new TimeoutException("Timed out waiting for signal from command: " + bashCmd);
            }
            return await tcs.Task;
        }

        private async Task RunSelfTestStage3Async(string outDir)
        {
            var ws1Path = _config.CliWorkspaces.Count > 0 ? _config.CliWorkspaces[0] : "/home/edy/deck";
            var ws2Path = _config.CliWorkspaces.Count > 1 ? _config.CliWorkspaces[1] : "/home/edy/termhub";

            Log.Info("SelfTest Stage 3 (Signals & Notifications): ws1=" + ws1Path + " ws2=" + ws2Path);
            var err1 = await AddWorkspaceAsync(ws1Path, activate: true, recordRecent: false);
            var err2 = await AddWorkspaceAsync(ws2Path, activate: false, recordRecent: false);
            if (err1 != null || err2 != null)
            {
                throw new InvalidOperationException("Failed to open workspaces: " + err1 + " / " + err2);
            }
            _startupReadyTcs.TrySetResult(true);

            var ws1 = _workspaces[0];
            var ws2 = _workspaces[1];
            var s1 = ws1.ActiveSession;
            var s2 = ws2.ActiveSession;

            // Wait for both login shells & SIDs to be ready
            for (var i = 0; i < 60 && (s1.Sid <= 0 || s2.Sid <= 0); i++)
            {
                await Task.Delay(100);
            }
            if (s1.Sid <= 0 || s2.Sid <= 0)
            {
                throw new InvalidOperationException("Sessions did not start in time: s1=" + s1.Sid + " s2=" + s2.Sid);
            }

            await Task.Delay(1800);
            BringToForeground();
            await Task.Delay(400);

            if (!TaskbarFlasher.IsWindowInForeground(this))
            {
                throw new InvalidOperationException("MainWindow is not in foreground at start of Stage 3");
            }

            // =================================================================
            // Case 1: 窗口在前台且正在看该会话
            //   待审批 -> 终端区右上角卡片（带命令，可允许 / 拒绝 / 回复），不闪任务栏
            //   同一对话框随后到的 Notification(permission_prompt) 合并进同一张卡片
            //   卡片上点「允许」-> 向终端写 1 并清除；已完成只亮状态点
            // （触发命令都敲在另一个会话里并指定 DECK_SESSION，免得「在正看的会话里按键」把待审批清掉）
            // =================================================================
            Log.Info("Stage 3 Case 1: currently viewing session s1 (ws1)");
            var ev1a = await TriggerSignalViaAsync(s2, s1,
                "{\"hook_event_name\":\"PermissionRequest\",\"tool_name\":\"Bash\",\"tool_input\":{\"command\":\"cd /home/edy/deck && git clean -n\",\"description\":\"预演清理未跟踪文件（只列出，不删除）\"}}",
                "PermissionRequest");
            await Task.Delay(400);

            if (ev1a.Sid != s1.Sid || s1.UnreadSignal != SignalKind.Approval)
            {
                throw new InvalidOperationException("Case 1 Approval failed: unread=" + s1.UnreadSignal);
            }
            if (_notifications.ActiveInAppCount != 1 || _notifications.ActiveDesktopCount != 0 || _notifications.IsTaskbarFlashing)
            {
                throw new InvalidOperationException(string.Format(
                    "Case 1 expected 1 in-app card, 0 desktop, no flash; got inApp={0} desktop={1} flashing={2}",
                    _notifications.ActiveInAppCount, _notifications.ActiveDesktopCount, _notifications.IsTaskbarFlashing));
            }
            var card1 = _notifications.FindCard(s1);
            if (card1 == null || card1.Alert.Tool != "Bash" || card1.Alert.Detail != "cd /home/edy/deck && git clean -n" || !card1.Alert.CanApprove)
            {
                throw new InvalidOperationException(string.Format("Case 1 card content wrong: tool={0} detail={1} subtype={2}",
                    card1?.Alert.Tool, card1?.Alert.Detail, card1?.Alert.Subtype));
            }
            if (_pendingPill.Visibility != Visibility.Visible || _pendingPillText.Text != "1 待审批")
            {
                throw new InvalidOperationException("Case 1 pending pill wrong: " + _pendingPill.Visibility + " '" + _pendingPillText.Text + "'");
            }
            var png1a = System.IO.Path.Combine(outDir, "verify-signal-1-current-approval.png");
            WindowCapture.CaptureWindowAreaFromScreenPng(this, png1a);
            Log.Info("Stage 3 saved " + png1a);

            await TriggerSignalViaAsync(s2, s1,
                "{\"hook_event_name\":\"Notification\",\"notification_type\":\"permission_prompt\",\"title\":\"Claude Code\",\"message\":\"Claude needs your permission\"}",
                "Notification");
            await Task.Delay(300);
            card1 = _notifications.FindCard(s1);
            if (_notifications.ActiveInAppCount != 1 || card1 == null || card1.Alert.Tool != "Bash" || s1.LastSignalTool != "Bash")
            {
                throw new InvalidOperationException("Case 1 duplicate Notification should merge into the existing card, inApp=" +
                    _notifications.ActiveInAppCount + " tool=" + card1?.Alert.Tool);
            }

            if (!_notifications.InvokeAction(s1, AlertAction.Approve))
            {
                throw new InvalidOperationException("Case 1 approve action: card not found");
            }
            await Task.Delay(300);
            if (s1.UnreadSignal != SignalKind.None || _notifications.ActiveCards.Count != 0 || _pendingPill.Visibility == Visibility.Visible)
            {
                throw new InvalidOperationException("Case 1 approve did not clear: unread=" + s1.UnreadSignal + " cards=" + _notifications.ActiveCards.Count);
            }
            s1.Connection.WriteInput("\x15"); // 清掉被当成 bash 输入的 "1"

            var ev1b = await TriggerSignalViaAsync(s2, s1,
                "{\"hook_event_name\":\"Stop\",\"last_assistant_message\":\"已完成模块重构与单元测试\"}", "Stop");
            await Task.Delay(350);
            if (ev1b.Sid != s1.Sid || s1.UnreadSignal != SignalKind.Done)
            {
                throw new InvalidOperationException("Case 1 Done failed: unread=" + s1.UnreadSignal);
            }
            if (_notifications.ActiveCards.Count != 0 || _notifications.IsTaskbarFlashing)
            {
                throw new InvalidOperationException("Case 1 Done in viewed session should not pop a card");
            }

            // Typing in the active terminal clears its status dot
            s1.Connection.WriteInput("true\r");
            await Task.Delay(300);
            if (s1.UnreadSignal != SignalKind.None)
            {
                throw new InvalidOperationException("Case 1 typing did not clear unread status dot: " + s1.UnreadSignal);
            }

            // =================================================================
            // Case 2: 窗口在前台但在看别的工作台 -> 右上角卡片 + 侧栏徽标 + 标签栏「待处理」计数
            //   点卡片跳转后待审批仍保留（只是看到了，还没处理），在终端里按键才清除
            //   已完成卡片上「回复」-> 文字 + 回车写进该会话
            // =================================================================
            Log.Info("Stage 3 Case 2: viewing ws2 while signal arrives from ws1");
            SelectWorkspace(ws2);
            await Task.Delay(400);
            s2.Connection.WriteInput("pwd && ls -1 | head -n 5\r");
            await Task.Delay(600);

            var ev2a = await TriggerSignalViaAsync(s1, s1,
                "{\"hook_event_name\":\"PermissionRequest\",\"tool_name\":\"Edit\",\"tool_input\":{\"file_path\":\"/home/edy/deck/win/MainWindow.cs\",\"old_string\":\"a\",\"new_string\":\"b\"}}",
                "PermissionRequest");
            await Task.Delay(400);

            if (ev2a.Sid != s1.Sid || s1.UnreadSignal != SignalKind.Approval)
            {
                throw new InvalidOperationException("Case 2 Approval failed: unread=" + s1.UnreadSignal);
            }
            if (_notifications.ActiveInAppCount != 1 || _notifications.ActiveDesktopCount != 0 || _notifications.IsTaskbarFlashing)
            {
                throw new InvalidOperationException(string.Format(
                    "Case 2 expected 1 in-app card, 0 desktop, no flash; got inApp={0} desktop={1} flashing={2}",
                    _notifications.ActiveInAppCount, _notifications.ActiveDesktopCount, _notifications.IsTaskbarFlashing));
            }
            if (ws1.RootNode.BadgeSignal != SignalKind.Approval)
            {
                throw new InvalidOperationException("Case 2 sidebar workspace badge should be Approval");
            }

            var png2a = System.IO.Path.Combine(outDir, "verify-signal-2-other-workspace-card.png");
            WindowCapture.CaptureWindowAreaFromScreenPng(this, png2a);
            Log.Info("Stage 3 saved " + png2a);

            if (!_notifications.ClickTop(AlertPlacement.InApp))
            {
                throw new InvalidOperationException("Case 2 ClickTop(InApp) returned false");
            }
            await Task.Delay(350);
            if (_activeWorkspace != ws1 || ws1.ActiveSession != s1 || _notifications.ActiveCards.Count != 0)
            {
                throw new InvalidOperationException("Case 2 card click did not jump cleanly");
            }
            if (s1.UnreadSignal != SignalKind.Approval)
            {
                throw new InvalidOperationException("Case 2 jumping to a pending approval should keep it pending, got " + s1.UnreadSignal);
            }
            s1.Connection.WriteInput("\x15");
            await Task.Delay(300);
            if (s1.UnreadSignal != SignalKind.None)
            {
                throw new InvalidOperationException("Case 2 typing in the approval session did not clear it: " + s1.UnreadSignal);
            }

            // OSC 9 Done signal from ws2 while viewing ws1, then quick reply from the card
            var ev2b = await TriggerSignalCommandAsync(s2,
                "printf '\\033]9;Build and tests finished cleanly\\007'");
            await Task.Delay(400);

            if (ev2b.Sid != s2.Sid || s2.UnreadSignal != SignalKind.Done || _notifications.ActiveInAppCount != 1)
            {
                throw new InvalidOperationException(string.Format(
                    "Case 2b OSC 9 Done failed: unread={0} inApp={1} source={2}",
                    s2.UnreadSignal, _notifications.ActiveInAppCount, ev2b.Source));
            }
            var png2b = System.IO.Path.Combine(outDir, "verify-signal-2b-osc-done-card.png");
            WindowCapture.CaptureWindowAreaFromScreenPng(this, png2b);
            Log.Info("Stage 3 saved " + png2b);

            var replyOffset = GetSessionOutputSnapshot(s2).Length;
            if (!_notifications.InvokeAction(s2, AlertAction.Reply, "echo DECK_REPLY_$((40+2))"))
            {
                throw new InvalidOperationException("Case 2b reply action: card not found");
            }
            if (!await WaitForSessionOutputAsync(s2, "DECK_REPLY_42", replyOffset))
            {
                throw new InvalidOperationException("Case 2b reply text + Enter did not reach the session");
            }
            if (s2.UnreadSignal != SignalKind.None || _notifications.ActiveCards.Count != 0)
            {
                throw new InvalidOperationException("Case 2b reply did not clear: unread=" + s2.UnreadSignal);
            }

            // =================================================================
            // Case 3: 窗口最小化 -> 右下角卡片 + 任务栏图标闪烁
            //   待审批不自动消失；已完成 8 秒后自动消失；
            //   不恢复窗口直接在卡片上「允许」；点卡片恢复窗口并跳转
            // =================================================================
            Log.Info("Stage 3 Case 3: minimizing window and triggering Approval + Done cards");
            SelectWorkspace(ws2);
            await Task.Delay(250);

            WindowState = WindowState.Minimized;
            await Task.Delay(600);

            if (TaskbarFlasher.IsWindowInForeground(this))
            {
                throw new InvalidOperationException("Case 3 window should not be in foreground after minimize");
            }

            var ev3a = await TriggerSignalViaAsync(s1, s1,
                "{\"hook_event_name\":\"PermissionRequest\",\"tool_name\":\"Bash\",\"tool_input\":{\"command\":\"scripts/install.sh --kill\",\"description\":\"重新安装 Deck\"}}",
                "PermissionRequest");
            await Task.Delay(400);

            var ev3b = await TriggerSignalViaAsync(s2, s2,
                "{\"hook_event_name\":\"Stop\",\"last_assistant_message\":\"已完成全部接口回归验证，无报错\"}", "Stop");
            await Task.Delay(600);

            if (ev3a.Sid != s1.Sid || ev3b.Sid != s2.Sid)
            {
                throw new InvalidOperationException("Case 3 signal SID mismatch");
            }
            if (_notifications.ActiveDesktopCount != 2 || _notifications.ActiveInAppCount != 0 || !_notifications.IsTaskbarFlashing)
            {
                throw new InvalidOperationException(string.Format(
                    "Case 3 expected 2 desktop cards, 0 in-app, flashing=true; got desktop={0} inApp={1} flashing={2}",
                    _notifications.ActiveDesktopCount, _notifications.ActiveInAppCount, _notifications.IsTaskbarFlashing));
            }

            var png3Corner = System.IO.Path.Combine(outDir, "verify-signal-3-minimized-toast.png");
            WindowCapture.CaptureDesktopPng(png3Corner, bottomRightWidth: 960, bottomRightHeight: 540);
            Log.Info("Stage 3 saved " + png3Corner);

            Log.Info("Stage 3 waiting 8.6s to verify Done auto-dismiss vs persistent Approval...");
            await Task.Delay(8600);

            if (_notifications.ActiveDesktopCount != 1 || _notifications.ActiveCards[0].Alert.Kind != SignalKind.Approval)
            {
                throw new InvalidOperationException("Expected exactly 1 Approval card after 8.6s, got " + _notifications.ActiveDesktopCount);
            }
            Log.Info("Stage 3 auto-dismiss check passed: Done dismissed after 8s, Approval still persistent");

            // Approve straight from the desktop card: window stays minimized, flash stops
            if (!_notifications.InvokeAction(s1, AlertAction.Approve))
            {
                throw new InvalidOperationException("Case 3 approve action: card not found");
            }
            await Task.Delay(400);
            if (WindowState != WindowState.Minimized || s1.UnreadSignal != SignalKind.None ||
                _notifications.ActiveCards.Count != 0 || _notifications.IsTaskbarFlashing)
            {
                throw new InvalidOperationException(string.Format(
                    "Case 3 approve from desktop card: state={0} s1Unread={1} cards={2} flashing={3}",
                    WindowState, s1.UnreadSignal, _notifications.ActiveCards.Count, _notifications.IsTaskbarFlashing));
            }
            s1.Connection.WriteInput("\x15");

            // Another approval (generic Notification, no tool -> no command shown) and click it
            await TriggerSignalViaAsync(s2, s1,
                "{\"hook_event_name\":\"Notification\",\"notification_type\":\"permission_prompt\",\"title\":\"Claude Code\",\"message\":\"Claude needs your permission to use Bash\"}",
                "Notification");
            await Task.Delay(400);
            if (_notifications.ActiveDesktopCount != 1 || !_notifications.IsTaskbarFlashing)
            {
                throw new InvalidOperationException("Case 3 second approval should show a desktop card and flash");
            }

            if (!_notifications.ClickTop(AlertPlacement.Desktop))
            {
                throw new InvalidOperationException("Case 3 ClickTop(Desktop) returned false");
            }
            await Task.Delay(600);

            if (WindowState == WindowState.Minimized)
            {
                throw new InvalidOperationException("Window stayed minimized after clicking card");
            }
            if (_activeWorkspace != ws1 || ws1.ActiveSession != s1)
            {
                throw new InvalidOperationException("Clicking card did not jump to ws1 / s1");
            }
            if (_notifications.ActiveCards.Count != 0 || _notifications.IsTaskbarFlashing || s1.UnreadSignal != SignalKind.Approval)
            {
                throw new InvalidOperationException(string.Format(
                    "Post-card-click state wrong: cards={0} flashing={1} s1Unread={2}",
                    _notifications.ActiveCards.Count, _notifications.IsTaskbarFlashing, s1.UnreadSignal));
            }
            if (s2.UnreadSignal != SignalKind.Done)
            {
                throw new InvalidOperationException("Clicking s1 card should preserve s2 unread Done status, got " + s2.UnreadSignal);
            }
            if (_pendingPillText.Text != "1 待审批 · 1 已完成")
            {
                throw new InvalidOperationException("Pending pill after Case 3: '" + _pendingPillText.Text + "'");
            }

            var png4 = System.IO.Path.Combine(outDir, "verify-signal-4-after-toast-click.png");
            WindowCapture.CaptureWindowAreaFromScreenPng(this, png4);
            Log.Info("Stage 3 saved " + png4);

            // Pill jumps to the next pending session (s1 approval is current -> s2 done)
            JumpToNextPendingSession();
            await Task.Delay(300);
            if (_activeWorkspace != ws2 || ws2.ActiveSession != s2 || s2.UnreadSignal != SignalKind.None)
            {
                throw new InvalidOperationException("Pending pill did not jump to s2 / mark it viewed");
            }

            // =================================================================
            // Case 4: 卡片跟着窗口走：最小化 -> 移到屏幕右下角；恢复 -> 回到窗口右上角；「拒绝」写 Esc
            // =================================================================
            Log.Info("Stage 3 Case 4: card migration on minimize / restore");
            SelectWorkspace(ws1);
            await Task.Delay(300);
            s1.Connection.WriteInput("\x15"); // handle the pending approval from Case 3
            await Task.Delay(300);
            if (s1.UnreadSignal != SignalKind.None)
            {
                throw new InvalidOperationException("Case 4 setup: s1 still pending");
            }

            await TriggerSignalViaAsync(s2, s2,
                "{\"hook_event_name\":\"PermissionRequest\",\"tool_name\":\"WebFetch\",\"tool_input\":{\"url\":\"https://example.com\",\"prompt\":\"summarize\"}}",
                "PermissionRequest");
            await Task.Delay(400);
            if (_notifications.ActiveInAppCount != 1)
            {
                throw new InvalidOperationException("Case 4 expected 1 in-app card, got " + _notifications.ActiveInAppCount);
            }

            WindowState = WindowState.Minimized;
            await Task.Delay(600);
            if (_notifications.ActiveDesktopCount != 1 || _notifications.ActiveInAppCount != 0)
            {
                throw new InvalidOperationException("Case 4 minimize should move the card to the desktop, desktop=" +
                    _notifications.ActiveDesktopCount + " inApp=" + _notifications.ActiveInAppCount);
            }

            BringToForeground();
            await Task.Delay(600);
            if (_notifications.ActiveInAppCount != 1 || _notifications.ActiveDesktopCount != 0)
            {
                throw new InvalidOperationException("Case 4 restore should move the card back into the window, desktop=" +
                    _notifications.ActiveDesktopCount + " inApp=" + _notifications.ActiveInAppCount);
            }

            if (!_notifications.InvokeAction(s2, AlertAction.Deny))
            {
                throw new InvalidOperationException("Case 4 deny action: card not found");
            }
            await Task.Delay(300);
            if (s2.UnreadSignal != SignalKind.None || _notifications.ActiveCards.Count != 0 || _pendingPill.Visibility == Visibility.Visible)
            {
                throw new InvalidOperationException("Case 4 deny did not clear: unread=" + s2.UnreadSignal);
            }

            Log.Info(string.Format(
                "SelfTest Stage 3 ALL PASSED: flashTriggers={0} finalActive={1}",
                _notifications.TaskbarFlashTriggers,
                _activeWorkspace.RootPath));
        }

        /// <summary>在 typer 会话里执行 deck hook，但把信号记到 target 会话上（DECK_SESSION 覆盖）。</summary>
        private Task<BridgeSignalEvent> TriggerSignalViaAsync(TerminalSession typer, TerminalSession target, string hookJson, string hookEvent)
        {
            var cmd = string.Format("printf '%s' '{0}' | DECK_SESSION={1} deck hook {2}", hookJson, target.Sid, hookEvent);
            return TriggerSignalCommandAsync(typer, cmd);
        }
    }
}
