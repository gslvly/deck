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
        // Automated Windows Self-Test (scripts/verify.sh)
        // =====================================================================

        private async Task RunSelfTestAsync()
        {
            try
            {
                var outPath = _config.SelfTestOut;
                var outDir = outPath.EndsWith(".png", StringComparison.OrdinalIgnoreCase)
                    ? (System.IO.Path.GetDirectoryName(outPath) ?? ".")
                    : outPath;
                Directory.CreateDirectory(outDir);

                if (_config.SelfTestStage == 1)
                {
                    await RunSelfTestStage1Async(outDir);
                }
                else if (_config.SelfTestStage == 2)
                {
                    await RunSelfTestStage2Async(outDir);
                }
                else if (_config.SelfTestStage == 3)
                {
                    await RunSelfTestStage3Async(outDir);
                }
                else if (_config.SelfTestStage == 4)
                {
                    await RunSelfTestStage4Async(outDir);
                }
                else if (_config.SelfTestStage == 5)
                {
                    await RunSelfTestStage5Async(outDir);
                }
                else if (_config.SelfTestStage == 7)
                {
                    await RunSelfTestStage7Async(outDir);
                }
                else if (_config.SelfTestStage == 6)
                {
                    // 只测「复制文件」，不模拟鼠标键盘，可以在用户正在用电脑时跑
                    SelfTestCopyFiles();
                }
                else
                {
                    await RunSelfTestLegacyAsync(outDir, outPath);
                }

                Close();
            }
            catch (Exception ex)
            {
                Log.Error("SelfTest failed", ex);
                Application.Current?.Shutdown(1);
            }
        }

        /// <summary>资源树文件右键「复制文件」：剪贴板里是文件列表（不是文字）、路径转对了、Windows 能读到这个文件。</summary>
        private void SelfTestCopyFiles()
        {
            Log.Info("SelfTest copy files: checking clipboard FileDrop...");
            var d = _bridge.Distro;
            var expectUnc = @"\\wsl.localhost\" + d + @"\home\edy\deck\docs\DESIGN.md";
            if (WslPath.ToWindowsPath("/home/edy/deck/docs/DESIGN.md", d) != expectUnc ||
                WslPath.ToWindowsPath("/mnt/c/Users/EDY/My Docs/a b.txt", d) != @"C:\Users\EDY\My Docs\a b.txt" ||
                WslPath.ToWindowsPath("/mnt/d", d) != @"D:\")
            {
                throw new InvalidOperationException("WslPath.ToWindowsPath conversion is wrong");
            }

            CopyToClipboard("CLEARED_BEFORE_FILE_COPY_TEST");
            var copied = CopyFilesToClipboard(new[] { "/home/edy/deck/docs/DESIGN.md" });
            if (copied.Length != 1 || copied[0] != expectUnc)
            {
                throw new InvalidOperationException("CopyFilesToClipboard returned " + string.Join(" | ", copied));
            }

            if (!Clipboard.ContainsFileDropList() || Clipboard.ContainsText())
            {
                throw new InvalidOperationException("Clipboard should hold a file list only, ContainsFileDropList=" +
                    Clipboard.ContainsFileDropList() + " ContainsText=" + Clipboard.ContainsText());
            }
            var list = Clipboard.GetFileDropList();
            if (list.Count != 1 || list[0] != expectUnc)
            {
                throw new InvalidOperationException("Clipboard FileDropList mismatch: " + string.Join(" | ", list.Cast<string>()));
            }
            var effect = Clipboard.GetData("Preferred DropEffect") as MemoryStream;
            var effectBytes = effect?.ToArray();
            if (effectBytes == null || effectBytes.Length < 4 || BitConverter.ToInt32(effectBytes, 0) != 1)
            {
                throw new InvalidOperationException("Preferred DropEffect should be COPY (1)");
            }
            var info = new FileInfo(list[0]);
            if (!info.Exists || info.Length == 0)
            {
                throw new InvalidOperationException("Windows cannot read the copied file: " + list[0]);
            }
            Log.Info("SelfTest copy files check OK: " + list[0] + " (" + info.Length + " bytes)");
        }

        private async Task RunSelfTestStage1Async(string outDir)
        {
            var ws1Path = _config.CliWorkspaces.Count > 0 ? _config.CliWorkspaces[0] : "/home/edy/deck";
            Log.Info("SelfTest Stage 1: opening initial workspace " + ws1Path);

            var err1 = await AddWorkspaceAsync(ws1Path, activate: true, recordRecent: true);
            if (err1 != null)
            {
                throw new InvalidOperationException("Failed to open ws1: " + err1);
            }
            _startupReadyTcs.TrySetResult(true);

            var ws1 = _workspaces[0];
            var s1 = ws1.ActiveSession;
            await Task.Delay(2200);

            s1.Connection.WriteInput("pwd && ls -1 | head -n 6\r");
            await Task.Delay(1200);
            await PollSessionInfoAsync();

            // 1. Open "+ 添加工作台" panel and trigger ~/ path completion
            ToggleAddWorkspaceBar(forceShow: true);
            await Task.Delay(250);
            SetAddWorkspaceInputText("~/");
            await Task.Delay(700);

            var completionCount = _completionItems.Count;
            var hasDeckCompletion = _completionItems.Any(c => c.EndsWith("/deck", StringComparison.Ordinal));
            var hasTermhubCompletion = _completionItems.Any(c => c.EndsWith("/termhub", StringComparison.Ordinal));
            Log.Info(string.Format("SelfTest Stage 1 path completion '~/': count={0} hasDeck={1} hasTermhub={2}",
                completionCount, hasDeckCompletion, hasTermhubCompletion));
            if (completionCount == 0 || !hasDeckCompletion)
            {
                throw new InvalidOperationException("Path completion for '~/' returned insufficient results: " + completionCount);
            }

            // Highlight first completion item so keyboard selection visual is visible too
            _completionSelectedIndex = 0;
            RenderCompletionList();
            await Task.Delay(250);

            var png1 = System.IO.Path.Combine(outDir, "verify-1-add-path-complete.png");
            WindowCapture.CaptureWindowPng(this, png1);
            Log.Info("SelfTest Stage 1 saved " + png1);

            HideAddWorkspaceBar();
            await Task.Delay(250);

            // 2. Signal verify.sh that Stage 1 is ready for a second Deck.exe launch (single-instance pipe test)
            _selfTestPipeTcs = new TaskCompletionSource<SingleInstanceMessage>(TaskCreationOptions.RunContinuationsAsynchronously);
            var readyFlag = System.IO.Path.Combine(_stateStore.DataDir, "stage1-ready.txt");
            Directory.CreateDirectory(_stateStore.DataDir);
            File.WriteAllText(readyFlag, "ready\n", new UTF8Encoding(false));
            Log.Info("SelfTest Stage 1 waiting for secondary instance message (flag=" + readyFlag + ")");

            var completed = await Task.WhenAny(_selfTestPipeTcs.Task, Task.Delay(TimeSpan.FromSeconds(15)));
            if (completed != _selfTestPipeTcs.Task)
            {
                throw new TimeoutException("Timed out waiting for secondary instance message via named pipe");
            }

            var pipeMsg = await _selfTestPipeTcs.Task;
            Log.Info("SelfTest Stage 1 processed secondary instance workspaces: " + string.Join(", ", pipeMsg.Workspaces));

            await Task.Delay(2400);
            if (_workspaces.Count < 2 || _activeWorkspace == null || _activeWorkspace.ActiveSession == null)
            {
                throw new InvalidOperationException("Expected >= 2 workspaces after secondary launch, got " + _workspaces.Count);
            }

            // Run ls -1 in the newly added workspace to also verify Nerd Font icons on background/added terminal
            _activeWorkspace.ActiveSession.Connection.WriteInput("pwd && ls -1\r");
            await Task.Delay(1200);
            await PollSessionInfoAsync();
            await Task.Delay(300);

            var png2 = System.IO.Path.Combine(outDir, "verify-2-single-instance.png");
            WindowCapture.CaptureWindowPng(this, png2);
            Log.Info("SelfTest Stage 1 saved " + png2);

            // Verify Jump List write succeeded
            SyncJumpList();
            if (!_lastJumpListOk)
            {
                throw new InvalidOperationException("JumpListManager.Update reported failure or rejected items");
            }

            PersistOpenWorkspaces();
            Log.Info(string.Format(
                "SelfTest Stage 1 summary: workspaces={0} active={1} recents={2} completionCount={3} jumpListOk={4}",
                _workspaces.Count,
                _activeWorkspace.RootPath,
                _stateStore.GetRecentsSnapshot().Count,
                completionCount,
                _lastJumpListOk));
        }

        private async Task RunSelfTestStage2Async(string outDir)
        {
            Log.Info("SelfTest Stage 2: restoring workspaces from " + _stateStore.StatePath);
            await RestoreAndOpenInitialWorkspacesAsync(_bridge.ReadyInfo);
            _startupReadyTcs.TrySetResult(true);

            if (_workspaces.Count < 2)
            {
                throw new InvalidOperationException("Expected >= 2 restored workspaces in Stage 2, got " + _workspaces.Count);
            }

            var wsNames = string.Join(", ", _workspaces.Select(w => w.RootPath));
            var allHaveRootSession = _workspaces.All(w => w.Sessions.Count == 1);
            Log.Info(string.Format("SelfTest Stage 2 restored: count={0} active={1} allHaveRootSession={2} paths=[{3}]",
                _workspaces.Count, _activeWorkspace?.RootPath ?? "", allHaveRootSession, wsNames));

            if (!allHaveRootSession)
            {
                throw new InvalidOperationException("Not all restored workspaces opened a root session");
            }

            await Task.Delay(2400);
            if (_activeWorkspace?.ActiveSession != null)
            {
                _activeWorkspace.ActiveSession.Connection.WriteInput("echo '重启恢复验证 OK' && pwd\r");
                await Task.Delay(1000);
            }
            await PollSessionInfoAsync();
            await Task.Delay(300);

            var png3 = System.IO.Path.Combine(outDir, "verify-3-restored.png");
            WindowCapture.CaptureWindowPng(this, png3);
            Log.Info("SelfTest Stage 2 saved " + png3);

            // Switch to first workspace (deck) so git prompt icon (U+E0A0) is visible behind the recents panel
            SelectWorkspace(_workspaces[0]);
            await Task.Delay(1200);

            // Open "+ 添加工作台" to show persisted recent workspaces list
            ToggleAddWorkspaceBar(forceShow: true);
            await Task.Delay(400);
            var recentsCount = _filteredRecents.Count;
            if (recentsCount < 2)
            {
                throw new InvalidOperationException("Expected >= 2 recents in add-workspace panel, got " + recentsCount);
            }

            var png4 = System.IO.Path.Combine(outDir, "verify-4-recents.png");
            WindowCapture.CaptureWindowPng(this, png4);
            Log.Info("SelfTest Stage 2 saved " + png4);

            // Test recent workspaces search filtering
            SetAddWorkspaceInputText("dec");
            await Task.Delay(350);
            var filteredCount = _filteredRecents.Count;
            var matchedDeck = _filteredRecents.Any(r => r.Path.EndsWith("/deck", StringComparison.Ordinal));
            if (filteredCount != 1 || !matchedDeck)
            {
                throw new InvalidOperationException(string.Format("Search filter 'dec' failed: count={0} matchedDeck={1}",
                    filteredCount, matchedDeck));
            }

            var png5 = System.IO.Path.Combine(outDir, "verify-5-recents-search.png");
            WindowCapture.CaptureWindowPng(this, png5);
            Log.Info("SelfTest Stage 2 saved " + png5);

            Log.Info(string.Format(
                "SelfTest Stage 2 summary: restored={0} activeBeforeSwitch={1} recentsCount={2} filteredCount={3} jumpListOk={4}",
                _workspaces.Count,
                _stateStore.State.ActiveWorkspace,
                recentsCount,
                filteredCount,
                _lastJumpListOk));
        }
    }
}
