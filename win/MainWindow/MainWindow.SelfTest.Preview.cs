using System;
using System.IO;
using System.Linq;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Input;
using System.Windows.Interop;

namespace Deck
{
    internal sealed partial class MainWindow
    {
        [DllImport("user32.dll")]
        private static extern bool GetKeyboardState(byte[] lpKeyState);

        [DllImport("user32.dll")]
        private static extern bool SetKeyboardState(byte[] lpKeyState);

        // =====================================================================
        // Stage 7: 文件预览抽屉 + 资源树 Ctrl+C（scripts/verify-preview.sh）
        // 不用 SendInput：点击直接调行点击处理，Ctrl+C 用 SetKeyboardState 按住 Ctrl 后把 WM_KEYDOWN 交给消息过滤
        // =====================================================================

        private async Task RunSelfTestStage7Async(string outDir)
        {
            var wsPath = _config.CliWorkspaces.Count > 0 ? _config.CliWorkspaces[0] : "";
            if (string.IsNullOrEmpty(wsPath)) throw new InvalidOperationException("Stage 7 needs --open=<test dir>");
            Log.Info("SelfTest Stage 7 (Preview): opening workspace " + wsPath);

            var err = await AddWorkspaceAsync(wsPath, activate: true, recordRecent: false);
            if (err != null) throw new InvalidOperationException("Failed to open workspace: " + err);
            _startupReadyTcs.TrySetResult(true);

            var ws = _workspaces[0];
            var session = ws.ActiveSession;
            for (var i = 0; i < 60 && (session.Sid <= 0 || !ws.RootNode.IsLoaded); i++) await Task.Delay(100);
            if (session.Sid <= 0 || !ws.RootNode.IsLoaded) throw new InvalidOperationException("Session/tree not ready");
            await Task.Delay(1200);
            BringToForeground();
            await Task.Delay(300);
            if (!IsActive) throw new InvalidOperationException("Stage 7 window is not active");

            ExplorerNode Child(ExplorerNode parent, string name) =>
                parent.Children.FirstOrDefault(c => c.Name == name)
                ?? throw new InvalidOperationException("missing tree node " + name);
            var aTxt = Child(ws.RootNode, "a.txt");
            var hwnd = new WindowInteropHelper(this).Handle;

            // 1. 焦点先在终端，点文件：抽屉打开、内容和行号对、焦点挪到资源树
            FocusActiveTerminal();
            await Task.Delay(300);
            if (!IsTerminalWin32Focused(session)) throw new InvalidOperationException("terminal should have focus first");

            await ClickAndWaitPreviewAsync(aTxt);
            var expected = new StringBuilder();
            for (var i = 1; i <= 300; i++) expected.Append("line " + i + " 中文\n");
            if (!IsPreviewOpen || _previewColumn.ActualWidth < 200)
                throw new InvalidOperationException("preview drawer not open, width=" + _previewColumn.ActualWidth);
            if (_previewPane.TextView.Text != expected.ToString())
                throw new InvalidOperationException("preview text mismatch, len=" + _previewPane.TextView.Text.Length);
            if (!_previewPane.GutterText.StartsWith("1\n2\n3", StringComparison.Ordinal))
                throw new InvalidOperationException("gutter should start at 1: " + _previewPane.GutterText.Replace("\n", ","));
            if (!IsSidebarKeyTarget || GetFocus() != hwnd || IsTerminalWin32Focused(session))
                throw new InvalidOperationException("focus should move to the tree: tree=" + IsSidebarKeyTarget +
                    " win32Main=" + (GetFocus() == hwnd) + " term=" + IsTerminalWin32Focused(session));
            if (!_nodeRows.TryGetValue(aTxt, out var aRow) || aRow.Background != DarkTheme.SelectedFocusedBrush)
                throw new InvalidOperationException("selected row should use the focused selection color");
            Log.Info("Stage 7 preview text + gutter + tree focus OK, width=" + _previewColumn.ActualWidth);
            WindowCapture.CaptureWindowAreaFromScreenPng(this, Path.Combine(outDir, "verify-preview-text.png"));

            // 2. 资源树有焦点：Ctrl+C 复制文件，被拦下不进终端
            CopyToClipboard("BEFORE_TREE_COPY");
            if (!SendCtrlKeyThroughFilter(VkC))
                throw new InvalidOperationException("Ctrl+C on tree was not handled (would reach the terminal)");
            var expectWin = WslPath.ToWindowsPath(aTxt.Path, _bridge.Distro);
            var drop = Clipboard.ContainsFileDropList() ? Clipboard.GetFileDropList() : null;
            if (drop == null || drop.Count != 1 || drop[0] != expectWin)
                throw new InvalidOperationException("clipboard should hold " + expectWin);
            if (!_statusLabel.Text.StartsWith("已复制", StringComparison.Ordinal))
                throw new InvalidOperationException("status flash missing: " + _statusLabel.Text);
            Log.Info("Stage 7 tree Ctrl+C copied file OK: " + expectWin);

            // 3. 焦点回终端后 Ctrl+C（无选中）照旧放行给终端
            FocusActiveTerminal();
            await Task.Delay(300);
            if (!IsTerminalWin32Focused(session)) throw new InvalidOperationException("terminal should have focus again");
            if (SendCtrlKeyThroughFilter(VkC))
                throw new InvalidOperationException("Ctrl+C with terminal focus must pass through as SIGINT");
            if (!_nodeRows.TryGetValue(aTxt, out var aRowNow) || aRowNow.Background != DarkTheme.SelectedBrush)
                throw new InvalidOperationException("selection should dim when the tree loses focus");
            Log.Info("Stage 7 terminal Ctrl+C passthrough OK");

            // 4. 预览里选中文字复制：消息过滤不拦，TextBox 自己复制
            _previewPane.TextView.Focus();
            await Task.Delay(100);
            _previewPane.TextView.Select(0, 9);
            if (SendCtrlKeyThroughFilter(VkC))
                throw new InvalidOperationException("Ctrl+C inside preview must be left to the TextBox");
            _previewPane.TextView.Copy();
            if (Clipboard.GetText() != "line 1 中文")
                throw new InvalidOperationException("preview copy got: " + Clipboard.GetText());
            Log.Info("Stage 7 preview selection copy OK");

            // 5. 文件变了自动刷新，滚动位置保留
            _previewPane.TextView.ScrollToVerticalOffset(400);
            await Task.Delay(200);
            var offBefore = _previewPane.TextView.VerticalOffset;
            var loads = _previewPane.LoadedCount;
            File.AppendAllText(WslPath.ToWindowsPath(aTxt.Path, _bridge.Distro), "appended line\n", new UTF8Encoding(false));
            for (var i = 0; i < 60 && !_previewPane.TextView.Text.EndsWith("appended line\n", StringComparison.Ordinal); i++)
                await Task.Delay(100);
            if (!_previewPane.TextView.Text.EndsWith("appended line\n", StringComparison.Ordinal))
                throw new InvalidOperationException("preview did not reload after file change (loads " + loads + "->" + _previewPane.LoadedCount + ")");
            await Task.Delay(300);
            if (Math.Abs(_previewPane.TextView.VerticalOffset - offBefore) > 2)
                throw new InvalidOperationException("scroll not kept: " + offBefore + " -> " + _previewPane.TextView.VerticalOffset);
            Log.Info("Stage 7 auto reload OK, offset kept at " + offBefore);

            // 6. 大文件截断、二进制、图片、空文件
            await ClickAndWaitPreviewAsync(Child(ws.RootNode, "big.log"));
            var bigBytes = Encoding.UTF8.GetByteCount(_previewPane.TextView.Text);
            if (!_previewPane.IsNoticeVisible || bigBytes > FilePreviewPane.TextMaxBytes || bigBytes < FilePreviewPane.TextMaxBytes - 4)
                throw new InvalidOperationException("big file should be cut at 1 MiB with a notice, bytes=" + bigBytes);
            await ClickAndWaitPreviewAsync(Child(ws.RootNode, "bin.dat"));
            if (_previewPane.MessageText != "二进制文件，不预览") throw new InvalidOperationException("binary message: " + _previewPane.MessageText);
            await ClickAndWaitPreviewAsync(Child(ws.RootNode, "empty.txt"));
            if (_previewPane.MessageText != "空文件") throw new InvalidOperationException("empty message: " + _previewPane.MessageText);
            await ClickAndWaitPreviewAsync(Child(ws.RootNode, "pic.png"));
            if (!_previewPane.IsShowingImage) throw new InvalidOperationException("image not shown: " + _previewPane.MessageText);
            await Task.Delay(200);
            WindowCapture.CaptureWindowAreaFromScreenPng(this, Path.Combine(outDir, "verify-preview-image.png"));
            Log.Info("Stage 7 truncated/binary/empty/image OK");

            // 7. 点文件夹：展开，抽屉不动，焦点仍在资源树
            await OnExplorerRowClickAsync(Child(ws.RootNode, "sub"), 1);
            await Task.Delay(300);
            if (!IsPreviewOpen || !_previewPane.IsShowingImage || !IsSidebarKeyTarget)
                throw new InvalidOperationException("clicking a folder should keep the drawer and tree focus");

            // 8. Esc：关抽屉，回终端
            _treeScroll.RaiseEvent(new KeyEventArgs(Keyboard.PrimaryDevice, PresentationSource.FromVisual(_treeScroll), 0, Key.Escape)
            {
                RoutedEvent = Keyboard.PreviewKeyDownEvent
            });
            await Task.Delay(400);
            if (IsPreviewOpen || _previewColumn.ActualWidth > 0)
                throw new InvalidOperationException("Esc should close the drawer");
            if (!IsTerminalWin32Focused(session))
                throw new InvalidOperationException("Esc should return focus to the terminal");
            Log.Info("Stage 7 Esc close + terminal focus OK");

            // 9. 资源树有焦点时用鼠标点回终端，再按 Tab / Shift+Tab：必须进终端（shell 补全），不能被 WPF 当焦点切换吃掉
            await ClickAndWaitPreviewAsync(aTxt);
            if (!IsSidebarKeyTarget) throw new InvalidOperationException("tree should have focus before clicking the terminal");
            var off = GetSessionOutputSnapshot(session).Length;
            session.Connection.WriteInput(
                "python3 -c 'import sys,tty,termios; fd=sys.stdin.fileno(); old=termios.tcgetattr(fd); tty.setraw(fd); b=sys.stdin.buffer.read(4); termios.tcsetattr(fd,termios.TCSADRAIN,old); print(\"TAB_HEX=\"+b.hex())'\r");
            await Task.Delay(600);
            var termHost = TerminalThemes.GetHwndHost(session.Control);
            if (termHost == null || !GetWindowRect(termHost.Handle, out var tr))
                throw new InvalidOperationException("terminal hwnd rect unavailable");
            int cx = (tr.Left + tr.Right) / 2, cy = (tr.Top + tr.Bottom) / 2;
            MouseDragScreen(cx, cy, cx, cy);
            await Task.Delay(400);
            if (!IsTerminalWin32Focused(session)) throw new InvalidOperationException("mouse click should focus the terminal");
            Log.Info("Stage 7 clicked terminal after tree focus: wpfTreeFocus=" + IsSidebarKeyTarget +
                " wpfFocused=" + (Keyboard.FocusedElement?.GetType().Name ?? "null"));
            SendKeyChord((ushort)VkTab);
            await Task.Delay(150);
            SendKeyChord((ushort)VkTab, shift: true);
            if (!await WaitForSessionOutputAsync(session, "TAB_HEX=091b5b5a", off, 5000))
            {
                session.Connection.WriteInput("\x03\x03\x03\x03");
                throw new InvalidOperationException("Tab/Shift+Tab after clicking back into the terminal did not reach PTY. Tail: " +
                    Tail(GetSessionOutputSnapshot(session), off) + " wpfFocused=" + (Keyboard.FocusedElement?.GetType().Name ?? "null") +
                    " termWin32Focus=" + IsTerminalWin32Focused(session));
            }
            if (!IsTerminalWin32Focused(session)) throw new InvalidOperationException("Tab moved focus out of the terminal");
            Log.Info("Stage 7 Tab after clicking back into terminal OK (received 091b5b5a)");
        }

        /// <summary>终端是 HwndHost，WPF 的 IsKeyboardFocusWithin 不可靠，按 Win32 焦点判断。</summary>
        private static bool IsTerminalWin32Focused(TerminalSession session)
        {
            var host = TerminalThemes.GetHwndHost(session.Control);
            var term = host != null ? host.Handle : IntPtr.Zero;
            var focus = GetFocus();
            return term != IntPtr.Zero && focus != IntPtr.Zero && (focus == term || IsChild(term, focus));
        }

        private async Task ClickAndWaitPreviewAsync(ExplorerNode node)
        {
            var before = _previewPane.LoadedCount;
            await OnExplorerRowClickAsync(node, 1);
            for (var i = 0; i < 80 && _previewPane.LoadedCount == before; i++) await Task.Delay(50);
            if (_previewPane.LoadedCount == before) throw new InvalidOperationException("preview did not load " + node.Path);
            await Task.Delay(250); // 等布局和行号
        }

        /// <summary>按住 Ctrl（只改本线程键盘状态）把 WM_KEYDOWN 交给消息过滤，返回是否被拦下。</summary>
        private bool SendCtrlKeyThroughFilter(int vk)
        {
            var saved = new byte[256];
            GetKeyboardState(saved);
            var state = (byte[])saved.Clone();
            state[VkControl] = 0x80;
            SetKeyboardState(state);
            try
            {
                var msg = new MSG { hwnd = GetFocus(), message = WmKeyDown, wParam = new IntPtr(vk), lParam = IntPtr.Zero };
                var handled = false;
                OnThreadFilterMessage(ref msg, ref handled);
                return handled;
            }
            finally
            {
                SetKeyboardState(saved);
            }
        }
    }
}
