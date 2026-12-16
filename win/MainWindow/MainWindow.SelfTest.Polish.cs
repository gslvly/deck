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
        private async Task RunSelfTestStage4Async(string outDir)
        {
            var ws1Path = _config.CliWorkspaces.Count > 0 ? _config.CliWorkspaces[0] : "/home/edy/deck";
            Log.Info("SelfTest Stage 4 (Polish): opening workspace " + ws1Path);

            // 1. Verify Window Icon loaded
            if (Icon == null)
            {
                throw new InvalidOperationException("MainWindow.Icon is null (Deck icon not loaded)");
            }
            Log.Info(string.Format("Stage 4 icon check OK: {0}x{1}", Icon.Width, Icon.Height));

            var err = await AddWorkspaceAsync(ws1Path, activate: true, recordRecent: true);
            if (err != null) throw new InvalidOperationException("Failed to open workspace: " + err);
            _startupReadyTcs.TrySetResult(true);

            var session = _workspaces[0].ActiveSession;
            for (var i = 0; i < 60 && session.Sid <= 0; i++) await Task.Delay(100);
            if (session.Sid <= 0) throw new InvalidOperationException("Session did not start in time");

            await Task.Delay(2000);
            BringToForeground();
            FocusActiveTerminal();
            await Task.Delay(400);

            if (!TaskbarFlasher.IsWindowInForeground(this))
            {
                throw new InvalidOperationException("Stage 4 MainWindow is not in foreground");
            }

            // Verify OLE RegisterDragDrop attached to terminal HwndHost
            if (_lastDropTargetHr != 0)
            {
                throw new InvalidOperationException("OLE RegisterDragDrop failed: hr=0x" + _lastDropTargetHr.ToString("X8"));
            }
            Log.Info("Stage 4 OLE RegisterDragDrop check OK (S_OK)");

            // 2. Test Shift+Enter -> ESC+CR (0x1b 0x0d) via REAL SendInput
            Log.Info("Stage 4 testing Shift+Enter via SendInput...");
            var off = GetSessionOutputSnapshot(session).Length;
            session.Connection.WriteInput(
                "python3 -c 'import sys,tty,termios; fd=sys.stdin.fileno(); old=termios.tcgetattr(fd); tty.setraw(fd); b=sys.stdin.buffer.read(2); termios.tcsetattr(fd,termios.TCSADRAIN,old); print(\"SHIFT_ENTER_HEX=\"+b.hex())'\r");
            await Task.Delay(450);
            SendKeyChord((ushort)VkReturn, shift: true);
            if (!await WaitForSessionOutputAsync(session, "SHIFT_ENTER_HEX=1b0d", off, 5000))
            {
                throw new InvalidOperationException("Shift+Enter did not emit 1b0d! Tail: " + Tail(GetSessionOutputSnapshot(session), off));
            }
            Log.Info("Stage 4 Shift+Enter check OK (received 1b0d)");

            // 2b. Tab / Shift+Tab 必须进终端（资源树可聚焦后 WPF 曾把 Tab 当焦点切换吃掉）
            Log.Info("Stage 4 testing Tab / Shift+Tab via SendInput...");
            off = GetSessionOutputSnapshot(session).Length;
            session.Connection.WriteInput(
                "python3 -c 'import sys,tty,termios; fd=sys.stdin.fileno(); old=termios.tcgetattr(fd); tty.setraw(fd); b=sys.stdin.buffer.read(4); termios.tcsetattr(fd,termios.TCSADRAIN,old); print(\"TAB_HEX=\"+b.hex())'\r");
            await Task.Delay(450);
            SendKeyChord((ushort)VkTab);
            await Task.Delay(150);
            SendKeyChord((ushort)VkTab, shift: true);
            if (!await WaitForSessionOutputAsync(session, "TAB_HEX=091b5b5a", off, 5000))
            {
                throw new InvalidOperationException("Tab/Shift+Tab did not reach PTY as 09 1b5b5a! Tail: " + Tail(GetSessionOutputSnapshot(session), off));
            }
            if (!IsTerminalWin32Focused(session))
            {
                throw new InvalidOperationException("Tab moved keyboard focus out of the terminal");
            }
            Log.Info("Stage 4 Tab check OK (received 091b5b5a, focus stayed in terminal)");

            // 3. Test Ctrl+C with NO selection -> interrupts running process
            Log.Info("Stage 4 testing Ctrl+C (no selection -> SIGINT)...");
            off = GetSessionOutputSnapshot(session).Length;
            session.Connection.WriteInput("sleep 20; echo SHOULD_NOT_FINISH\r");
            await Task.Delay(500);
            SendKeyChord((ushort)VkC, ctrl: true);
            await Task.Delay(350);
            session.Connection.WriteInput("echo DECK_SIGINT_OK\r");
            if (!await WaitForSessionOutputAsync(session, "DECK_SIGINT_OK", off, 4000))
            {
                throw new InvalidOperationException("Ctrl+C without selection did not interrupt sleep!");
            }
            Log.Info("Stage 4 Ctrl+C interrupt (no selection) check OK");

            // 4. Test Ctrl+C WITH selection -> copies to clipboard without sending ^C
            Log.Info("Stage 4 testing Ctrl+C (with mouse selection -> copy)...");
            off = GetSessionOutputSnapshot(session).Length;
            session.Connection.WriteInput("clear && printf 'DECK_COPY_LINE_ALPHA_9988\\nDECK_COPY_LINE_BETA_7766\\nDECK_COPY_LINE_GAMMA_5544\\n'\r");
            if (!await WaitForSessionOutputAsync(session, "DECK_COPY_LINE_GAMMA_5544", off, 4000))
            {
                throw new InvalidOperationException("Failed to print copy marker lines");
            }
            await Task.Delay(350);

            var termHost = TerminalThemes.GetHwndHost(session.Control);
            if (termHost == null || termHost.Handle == IntPtr.Zero || !GetWindowRect(termHost.Handle, out var tr))
            {
                throw new InvalidOperationException("Could not get terminal HWND rect for selection test");
            }
            CopyToClipboard("CLEARED_BEFORE_COPY_TEST");
            // Drag across top lines of terminal to select the printed text
            MouseDragScreen(tr.Left + 16, tr.Top + 14, tr.Left + 460, tr.Top + 90);
            await Task.Delay(250);
            SendKeyChord((ushort)VkC, ctrl: true);
            await Task.Delay(250);

            TryReadClipboard(out var copiedText, out _);
            if (string.IsNullOrWhiteSpace(copiedText) || copiedText == "CLEARED_BEFORE_COPY_TEST")
            {
                throw new InvalidOperationException("Ctrl+C with selection did not copy text to clipboard! got='" + copiedText + "'");
            }
            Log.Info("Stage 4 Ctrl+C copy check OK: copied=" + copiedText.Replace("\r", "\\r").Replace("\n", "\\n"));

            // 5. Test Ctrl+V with text on clipboard (Windows CRLF normalized cleanly)
            Log.Info("Stage 4 testing Ctrl+V (text paste)...");
            off = GetSessionOutputSnapshot(session).Length;
            CopyToClipboard("echo DECK_PASTE_TEXT_OK\r\n");
            await Task.Delay(100);
            SendKeyChord((ushort)VkV, ctrl: true);
            if (!await WaitForSessionOutputAsync(session, "DECK_PASTE_TEXT_OK", off, 4000))
            {
                throw new InvalidOperationException("Ctrl+V text paste did not reach PTY!");
            }
            Log.Info("Stage 4 Ctrl+V text paste check OK");

            // 6. Test Ctrl+V with IMAGE-ONLY clipboard -> forwards 0x16 to Claude Code
            Log.Info("Stage 4 testing Ctrl+V (image-only -> 0x16 for Claude Code)...");
            var imgBytes = new byte[16 * 16 * 4];
            for (var i = 0; i < imgBytes.Length; i += 4)
            {
                imgBytes[i] = 0xFF;     // B
                imgBytes[i + 1] = 0x8D; // G
                imgBytes[i + 2] = 0x4C; // R
                imgBytes[i + 3] = 0xFF; // A
            }
            var bmp = BitmapSource.Create(16, 16, 96, 96, PixelFormats.Bgra32, null, imgBytes, 16 * 4);
            Clipboard.Clear();
            Clipboard.SetImage(bmp);
            await Task.Delay(120);

            TryReadClipboard(out var imgCheckText, out var imgCheckHasImage);
            if (!string.IsNullOrEmpty(imgCheckText) || !imgCheckHasImage)
            {
                throw new InvalidOperationException(string.Format(
                    "Expected image-only clipboard, got text='{0}' hasImage={1}", imgCheckText, imgCheckHasImage));
            }

            off = GetSessionOutputSnapshot(session).Length;
            session.Connection.WriteInput(
                "python3 -c 'import sys,tty,termios; fd=sys.stdin.fileno(); old=termios.tcgetattr(fd); tty.setraw(fd); b=sys.stdin.buffer.read(1); termios.tcsetattr(fd,termios.TCSADRAIN,old); print(\"IMG_CTRLV_HEX=\"+b.hex())'\r");
            await Task.Delay(450);
            SendKeyChord((ushort)VkV, ctrl: true);
            if (!await WaitForSessionOutputAsync(session, "IMG_CTRLV_HEX=16", off, 5000))
            {
                throw new InvalidOperationException("Ctrl+V with image-only clipboard did not send 0x16! Tail: " + Tail(GetSessionOutputSnapshot(session), off));
            }
            Clipboard.Clear();
            Log.Info("Stage 4 Ctrl+V image-only fallback check OK (received 0x16)");

            // 6b. 图片 + "[图片]" 占位文字（微信 / QQ 复制图片的样子）-> 也按图片发 0x16
            Log.Info("Stage 4 testing Ctrl+V (image + '[图片]' placeholder -> 0x16)...");
            foreach (var sample in new[] { "[图片]", "[Image]", "[图片][图片]" })
            {
                if (!IsImagePlaceholderText(sample)) throw new InvalidOperationException("placeholder not recognized: " + sample);
            }
            foreach (var sample in new[] { "hello [图片]", "[a] b", "", "[]", "[" + new string('x', 20) + "]" })
            {
                if (IsImagePlaceholderText(sample)) throw new InvalidOperationException("normal text treated as placeholder: " + sample);
            }
            var mixed = new DataObject();
            mixed.SetImage(bmp);
            mixed.SetText("[图片]");
            Clipboard.SetDataObject(mixed, true);
            await Task.Delay(120);

            off = GetSessionOutputSnapshot(session).Length;
            session.Connection.WriteInput(
                "python3 -c 'import sys,tty,termios; fd=sys.stdin.fileno(); old=termios.tcgetattr(fd); tty.setraw(fd); b=sys.stdin.buffer.read(1); termios.tcsetattr(fd,termios.TCSADRAIN,old); print(\"IMG_CTRLV_HEX=\"+b.hex())'\r");
            await Task.Delay(450);
            SendKeyChord((ushort)VkV, ctrl: true);
            if (!await WaitForSessionOutputAsync(session, "IMG_CTRLV_HEX=16", off, 5000))
            {
                throw new InvalidOperationException("Ctrl+V with image + placeholder text did not send 0x16! Tail: " + Tail(GetSessionOutputSnapshot(session), off));
            }
            Clipboard.Clear();
            Log.Info("Stage 4 Ctrl+V image + placeholder check OK (received 0x16)");

            // 7. Test Drag-and-Drop path insertion (Explorer tree + Windows Explorer FileDrop)
            Log.Info("Stage 4 testing drag-and-drop path insertion...");
            off = GetSessionOutputSnapshot(session).Length;
            session.Connection.WriteInput("echo ");
            await Task.Delay(120);

            var treeDropData = new DataObject();
            treeDropData.SetData(TerminalDropTarget.ExplorerPathFormat, "/home/edy/deck/docs/DESIGN.md");
            var treePaths = TerminalDropTarget.ExtractPathsFromWpfData(treeDropData);
            var inserted1 = InsertPathsIntoSession(session, treePaths);
            if (inserted1 != "docs/DESIGN.md ")
            {
                throw new InvalidOperationException("Expected relative path 'docs/DESIGN.md ', got '" + inserted1 + "'");
            }

            var winDropData = new DataObject();
            winDropData.SetData(DataFormats.FileDrop, new[]
            {
                @"C:\Users\EDY\My Docs\shot 1.png",
                @"\\wsl.localhost\Ubuntu\home\edy\deck\win\MainWindow.cs"
            });
            var winPaths = TerminalDropTarget.ExtractPathsFromWpfData(winDropData);
            var inserted2 = InsertPathsIntoSession(session, winPaths);
            if (inserted2 != "'/mnt/c/Users/EDY/My Docs/shot 1.png' win/MainWindow.cs ")
            {
                throw new InvalidOperationException("Unexpected Windows FileDrop conversion: '" + inserted2 + "'");
            }
            session.Connection.WriteInput("\r");
            if (!await WaitForSessionOutputAsync(session, "/mnt/c/Users/EDY/My Docs/shot 1.png win/MainWindow.cs", off, 4000))
            {
                throw new InvalidOperationException("Dropped paths were not echoed by bash!");
            }
            Log.Info("Stage 4 drag-and-drop path insertion check OK");

            SelfTestCopyFiles();

            // Capture screenshot 1: terminal with verified copy/paste/Shift+Enter/drag-drop output + Deck titlebar icon
            await Task.Delay(300);
            var png1 = System.IO.Path.Combine(outDir, "verify-polish-1-keys-and-drop.png");
            WindowCapture.CaptureWindowPng(this, png1);
            Log.Info("Stage 4 saved " + png1);

            // 8. Test Font Size shortcuts (Ctrl+=, Ctrl+MouseWheel, Ctrl+-, Ctrl+0)
            Log.Info("Stage 4 testing font size zoom (Ctrl+=, Ctrl+Wheel, Ctrl+-, Ctrl+0)...");
            SendKeyChord((ushort)VkOemPlus, ctrl: true);
            await Task.Delay(180);
            SendKeyChord((ushort)VkOemPlus, ctrl: true);
            await Task.Delay(180);
            if (_terminalFontSize != 13)
            {
                throw new InvalidOperationException("Expected fontSize=13 after 2x Ctrl+=, got " + _terminalFontSize);
            }

            // Ctrl+MouseWheel up (+120 -> 14)
            GetWindowRect(termHost.Handle, out tr);
            SendCtrlWheelAt((tr.Left + tr.Right) / 2, (tr.Top + tr.Bottom) / 2, 120);
            await Task.Delay(250);
            if (_terminalFontSize != 14)
            {
                throw new InvalidOperationException("Expected fontSize=14 after Ctrl+Wheel up, got " + _terminalFontSize);
            }

            // Capture screenshot 2: enlarged 14pt font + visible "字号 14pt" badge in tab bar!
            var png2 = System.IO.Path.Combine(outDir, "verify-polish-2-font-14pt.png");
            WindowCapture.CaptureWindowPng(this, png2);
            Log.Info("Stage 4 saved " + png2);

            // Ctrl+- -> 13, Ctrl+0 -> 11, then set to 14 to test persistence into Stage 5
            SendKeyChord((ushort)VkOemMinus, ctrl: true);
            await Task.Delay(180);
            if (_terminalFontSize != 13)
            {
                throw new InvalidOperationException("Expected fontSize=13 after Ctrl+-, got " + _terminalFontSize);
            }
            SendKeyChord((ushort)Vk0, ctrl: true);
            await Task.Delay(180);
            if (_terminalFontSize != TerminalThemes.DefaultFontSize)
            {
                throw new InvalidOperationException("Expected default fontSize=11 after Ctrl+0, got " + _terminalFontSize);
            }
            // Zoom to 14pt so Stage 5 verifies font size persistence
            SetTerminalFontSize(14, showBadge: true, persist: true);
            await Task.Delay(200);
            Log.Info("Stage 4 font size checks OK (left at 14pt for restart test)");

            // 9. Move and resize window to specific non-default position/size for Stage 5 restore test
            Left = 140;
            Top = 80;
            Width = 1060;
            Height = 650;
            await Task.Delay(350);
            TrackNormalWindowBounds();
            PersistWindowState();
            PersistOpenWorkspaces();
            Log.Info(string.Format("Stage 4 saved window bounds for restart check: left={0} top={1} width={2} height={3} fontSize={4}",
                Left, Top, Width, Height, _terminalFontSize));
        }

        private async Task RunSelfTestStage5Async(string outDir)
        {
            Log.Info("SelfTest Stage 5 (Restore window position & font size): state=" + _stateStore.StatePath);
            await RestoreAndOpenInitialWorkspacesAsync(_bridge.ReadyInfo);
            _startupReadyTcs.TrySetResult(true);

            await Task.Delay(1800);
            BringToForeground();
            await Task.Delay(350);

            Log.Info(string.Format("Stage 5 restored bounds: left={0} top={1} width={2} height={3} fontSize={4}",
                Left, Top, Width, Height, _terminalFontSize));

            if (Math.Abs(Left - 140) > 6 || Math.Abs(Top - 80) > 6 ||
                Math.Abs(Width - 1060) > 6 || Math.Abs(Height - 650) > 6)
            {
                throw new InvalidOperationException(string.Format(
                    "Window bounds not restored accurately: expected (140,80,1060x650), got ({0},{1},{2}x{3})",
                    Left, Top, Width, Height));
            }

            if (_terminalFontSize != 14)
            {
                throw new InvalidOperationException("Font size not restored: expected 14, got " + _terminalFontSize);
            }

            var session = _activeWorkspace?.ActiveSession;
            if (session != null)
            {
                session.Connection.WriteInput("echo '窗口位置 (140,80,1060x650) 与字号 14pt 恢复验证 OK' && pwd\r");
                await Task.Delay(800);
            }

            var png3 = System.IO.Path.Combine(outDir, "verify-polish-3-restored-window.png");
            WindowCapture.CaptureWindowPng(this, png3);
            Log.Info("Stage 5 saved " + png3);
            Log.Info("SelfTest Stage 5 ALL PASSED");
        }

        private static string Tail(string s, int startOffset)
        {
            if (string.IsNullOrEmpty(s)) return "";
            var sub = startOffset >= 0 && startOffset < s.Length ? s.Substring(startOffset) : s;
            return sub.Length > 240 ? sub.Substring(sub.Length - 240) : sub;
        }

        private async Task RunSelfTestLegacyAsync(string outDir, string outPath)
        {
            var ws1Path = _config.CliWorkspaces.Count > 0 ? _config.CliWorkspaces[0] : "/home/edy/deck";
            var ws2Path = _config.CliWorkspaces.Count > 1 ? _config.CliWorkspaces[1] : "/home/edy/termhub";

            Log.Info("SelfTest Legacy: opening two workspaces: " + ws1Path + " & " + ws2Path);
            var err1 = await AddWorkspaceAsync(ws1Path, activate: true, recordRecent: true);
            var err2 = await AddWorkspaceAsync(ws2Path, activate: false, recordRecent: true);
            if (err1 != null || err2 != null)
            {
                throw new InvalidOperationException("Failed to open workspaces: " + err1 + " / " + err2);
            }
            _startupReadyTcs.TrySetResult(true);

            var ws1 = _workspaces[0];
            var s1Root = ws1.ActiveSession;
            await Task.Delay(2200);
            s1Root.Connection.WriteInput("echo 'Deck OK' && pwd && ls -1 | head -n 6\r");
            await Task.Delay(1000);
            await PollSessionInfoAsync();

            var png = System.IO.Path.Combine(outDir, "verify-1-terminal.png");
            WindowCapture.CaptureWindowPng(this, png);
            if (outPath.EndsWith(".png", StringComparison.OrdinalIgnoreCase))
            {
                File.Copy(png, outPath, overwrite: true);
            }
            Log.Info("SelfTest Legacy saved " + png);
        }
    }
}
