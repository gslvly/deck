using System;
using System.Runtime.InteropServices;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Interop;
using System.Windows.Media;
using System.Windows.Threading;

namespace Deck
{
    /// <summary>
    /// 右侧文件预览抽屉 + 资源树键盘焦点。
    /// 终端是 HwndHost，WPF 元素盖不住它，所以抽屉是根 Grid 右边的一列（打开时终端变窄），宽度可拖、会记住。
    /// 点资源树里的文件/文件夹后键盘焦点留在资源树：Ctrl+C 复制选中项，Esc 关抽屉回终端。
    /// </summary>
    internal sealed partial class MainWindow
    {
        private FilePreviewPane _previewPane;
        private ColumnDefinition _previewColumn;
        private ColumnDefinition _previewSplitterColumn;
        private GridSplitter _previewSplitter;
        private double _previewWidth;
        private DispatcherTimer _statusFlashTimer;
        private string _statusFlashText;
        private string _statusBeforeFlash;

        [DllImport("user32.dll")]
        private static extern IntPtr GetFocus();

        [DllImport("user32.dll")]
        private static extern IntPtr SetFocus(IntPtr hWnd);

        private bool IsPreviewOpen => _previewPane != null && _previewPane.Visibility == Visibility.Visible;

        private bool IsSidebarKeyTarget => _treeScroll != null && _treeScroll.IsKeyboardFocusWithin;

        /// <summary>在根 Grid 右侧加两列：分隔条 + 预览抽屉，关着时宽度都是 0。</summary>
        private void BuildPreviewColumns(Grid root)
        {
            _previewWidth = _stateStore?.State?.PreviewWidth ?? 0;
            _previewSplitterColumn = new ColumnDefinition { Width = new GridLength(0) };
            _previewColumn = new ColumnDefinition { Width = new GridLength(0) };
            root.ColumnDefinitions.Add(_previewSplitterColumn);
            root.ColumnDefinitions.Add(_previewColumn);
            var col = root.ColumnDefinitions.Count - 2;

            _previewSplitter = new GridSplitter
            {
                Width = 3,
                HorizontalAlignment = HorizontalAlignment.Stretch,
                VerticalAlignment = VerticalAlignment.Stretch,
                ResizeBehavior = GridResizeBehavior.PreviousAndNext,
                ResizeDirection = GridResizeDirection.Columns,
                Background = DarkTheme.BorderBrush,
                Focusable = false,
                Cursor = Cursors.SizeWE,
                Visibility = Visibility.Collapsed
            };
            _previewSplitter.MouseEnter += (_, __) => _previewSplitter.Background = DarkTheme.AccentBrush;
            _previewSplitter.MouseLeave += (_, __) => _previewSplitter.Background = DarkTheme.BorderBrush;
            _previewSplitter.DragCompleted += (_, __) =>
            {
                if (_previewColumn.ActualWidth >= 240)
                {
                    _previewWidth = Math.Round(_previewColumn.ActualWidth);
                    _stateStore?.SetPreviewWidth(_previewWidth);
                }
            };
            Grid.SetColumn(_previewSplitter, col);
            root.Children.Add(_previewSplitter);

            _previewPane = new FilePreviewPane((path, max, raw) => _bridge.ReadFileAsync(path, max, raw))
            {
                Visibility = Visibility.Collapsed
            };
            _previewPane.CloseRequested += () => ClosePreview(focusTerminal: true);
            Grid.SetColumn(_previewPane, col + 1);
            root.Children.Add(_previewPane);
        }

        private void OpenPreview(ExplorerNode node)
        {
            if (node == null || node.IsDir || _previewPane == null) return;
            if (!IsPreviewOpen)
            {
                var w = _previewWidth > 0
                    ? _previewWidth
                    : Math.Round(Math.Max(360, Math.Min(720, ActualWidth * 0.36)));
                _previewSplitterColumn.Width = new GridLength(3);
                _previewColumn.MinWidth = 240;
                _previewColumn.Width = new GridLength(w);
                _previewSplitter.Visibility = Visibility.Visible;
                _previewPane.Visibility = Visibility.Visible;
            }
            _previewPane.Open(node.Path, WslPath.Shorten(node.Path, _bridge.Home));
        }

        private void ClosePreview(bool focusTerminal)
        {
            if (!IsPreviewOpen) return;
            _previewPane.Clear();
            _previewPane.Visibility = Visibility.Collapsed;
            _previewSplitter.Visibility = Visibility.Collapsed;
            _previewColumn.MinWidth = 0;
            _previewColumn.Width = new GridLength(0);
            _previewSplitterColumn.Width = new GridLength(0);
            if (focusTerminal) FocusActiveTerminal();
        }

        /// <summary>bridge 报某个目录有变化：正在预览的文件在这个目录里就重读（内容没变什么都不动）。</summary>
        private void ReloadPreviewIfInDir(string dir)
        {
            var current = IsPreviewOpen ? _previewPane.CurrentPath : null;
            if (current == null) return;
            if (string.Equals(WslPath.DirName(current), dir, StringComparison.Ordinal) ||
                string.Equals(current, dir, StringComparison.Ordinal))
            {
                _previewPane.Reload();
            }
        }

        /// <summary>资源树行的单击（双击只算单击）。</summary>
        private async Task OnExplorerRowClickAsync(ExplorerNode node, int clickCount)
        {
            _selectedNode = node;
            if (_activeWorkspace != node.Workspace)
            {
                // 点工作台根行 = 切到它的终端；点里面的文件/文件夹 = 焦点留在资源树
                SelectWorkspace(node.Workspace, focusTerminal: node.IsRoot);
            }
            else
            {
                RenderSidebar();
            }
            if (!node.IsRoot) FocusSidebarTree();
            if (clickCount >= 2) return;

            if (node.IsDir)
            {
                await ToggleNodeAsync(node);
            }
            else
            {
                OpenPreview(node);
            }
        }

        /// <summary>把键盘焦点从终端挪到资源树：之后 Ctrl+C 复制选中项，不会变成 SIGINT。</summary>
        private void FocusSidebarTree()
        {
            if (_treeScroll == null) return;
            _treeScroll.Focus();
            // 终端是子 HWND；WPF 的 Focus 正常会把 Win32 焦点要回主窗口，没要回来就手动给
            var hwnd = new WindowInteropHelper(this).Handle;
            if (hwnd != IntPtr.Zero && GetFocus() != hwnd)
            {
                SetFocus(hwnd);
                _treeScroll.Focus();
            }
        }

        private void OnTreePreviewKeyDown(object sender, KeyEventArgs e)
        {
            if (e.Key != Key.Escape) return;
            e.Handled = true;
            if (IsPreviewOpen)
            {
                ClosePreview(focusTerminal: true);
            }
            else
            {
                FocusActiveTerminal();
            }
        }

        /// <summary>行背景：选中行在资源树有焦点时更亮（提示 Ctrl+C 作用在它上面）。</summary>
        private Brush GetRowBackground(ExplorerNode node)
        {
            if (node == _selectedNode)
            {
                return IsSidebarKeyTarget ? DarkTheme.SelectedFocusedBrush : DarkTheme.SelectedBrush;
            }
            if (node.IsRoot && node.Workspace == _activeWorkspace) return DarkTheme.ActiveWorkspaceBgBrush;
            return Brushes.Transparent;
        }

        private void RefreshSelectedRowBackground()
        {
            if (_selectedNode != null && _nodeRows.TryGetValue(_selectedNode, out var row))
            {
                row.Background = GetRowBackground(_selectedNode);
            }
        }

        /// <summary>资源树有焦点时的 Ctrl+C：和资源管理器一样把选中的文件/文件夹放进剪贴板。</summary>
        private void CopySelectedNodeToClipboard()
        {
            var node = _selectedNode;
            if (node == null) return;
            var copied = CopyFilesToClipboard(new[] { node.Path });
            FlashSidebarStatus(copied.Length > 0 ? "已复制 " + node.Name : "复制失败");
        }

        /// <summary>侧栏底部状态栏临时显示一句话，过一会儿恢复原来的文字。</summary>
        private void FlashSidebarStatus(string text)
        {
            if (_statusLabel == null) return;
            if (_statusFlashTimer == null)
            {
                _statusFlashTimer = new DispatcherTimer { Interval = TimeSpan.FromMilliseconds(1800) };
                _statusFlashTimer.Tick += (_, __) =>
                {
                    _statusFlashTimer.Stop();
                    // 期间状态被别处改过（比如 WSL 断开）就不覆盖
                    if (_statusLabel.Text == _statusFlashText) _statusLabel.Text = _statusBeforeFlash;
                    _statusFlashText = null;
                };
            }
            if (_statusFlashText == null || _statusLabel.Text != _statusFlashText)
            {
                _statusBeforeFlash = _statusLabel.Text;
            }
            _statusFlashText = text;
            _statusLabel.Text = text;
            _statusFlashTimer.Stop();
            _statusFlashTimer.Start();
        }
    }
}
