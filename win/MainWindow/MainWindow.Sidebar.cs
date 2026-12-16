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
        private UIElement BuildSidebar()
        {
            var sidebar = new Grid { Background = DarkTheme.SidebarBgBrush };
            sidebar.RowDefinitions.Add(new RowDefinition { Height = new GridLength(36) });
            sidebar.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
            sidebar.RowDefinitions.Add(new RowDefinition { Height = new GridLength(1, GridUnitType.Star) });
            sidebar.RowDefinitions.Add(new RowDefinition { Height = new GridLength(24) });

            // Top bar: "+ 添加工作台" + small tool icons
            var header = new Border
            {
                Background = DarkTheme.ChromeBgBrush,
                BorderBrush = DarkTheme.BorderBrush,
                BorderThickness = new Thickness(0, 0, 0, 1),
                Padding = new Thickness(8, 0, 6, 0)
            };
            var headerGrid = new Grid();
            headerGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            headerGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

            var addBtn = CreateAddWorkspaceButton();
            Grid.SetColumn(addBtn, 0);
            headerGrid.Children.Add(addBtn);

            var tools = new StackPanel
            {
                Orientation = Orientation.Horizontal,
                VerticalAlignment = VerticalAlignment.Center
            };
            _btnToggleHidden = DarkTheme.CreateIconButton("eye", "显示/隐藏点文件");
            _btnToggleHidden.Click += async (_, __) =>
            {
                _showHidden = !_showHidden;
                UpdateHiddenToggleVisual();
                await RefreshAllExpandedNodesAsync();
            };
            var btnRefresh = DarkTheme.CreateIconButton("refresh", "刷新工作台目录");
            btnRefresh.Margin = new Thickness(2, 0, 0, 0);
            btnRefresh.Click += async (_, __) => await RefreshAllExpandedNodesAsync();

            tools.Children.Add(_btnToggleHidden);
            tools.Children.Add(btnRefresh);
            Grid.SetColumn(tools, 1);
            headerGrid.Children.Add(tools);
            header.Child = headerGrid;
            Grid.SetRow(header, 0);
            sidebar.Children.Add(header);

            // Inline add-workspace bar (collapsible)
            _addWorkspaceBar = BuildAddWorkspaceBar();
            Grid.SetRow(_addWorkspaceBar, 1);
            sidebar.Children.Add(_addWorkspaceBar);

            // Scrollable multi-workspace tree
            _sidebarStack = new StackPanel
            {
                Margin = new Thickness(0, 4, 0, 12)
            };
            // 可获得键盘焦点：点了资源树里的文件后，Ctrl+C 复制文件而不是发给终端
            var treeScroll = new ScrollViewer
            {
                Content = _sidebarStack,
                VerticalScrollBarVisibility = ScrollBarVisibility.Auto,
                HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled,
                Background = DarkTheme.SidebarBgBrush,
                Focusable = true,
                FocusVisualStyle = null
            };
            _treeScroll = treeScroll;
            treeScroll.IsKeyboardFocusWithinChanged += (_, __) => RefreshSelectedRowBackground();
            treeScroll.PreviewKeyDown += OnTreePreviewKeyDown;
            Grid.SetRow(treeScroll, 2);
            sidebar.Children.Add(treeScroll);

            // Bottom subtle status bar
            var statusBorder = new Border
            {
                Background = DarkTheme.ChromeBgBrush,
                BorderBrush = DarkTheme.BorderBrush,
                BorderThickness = new Thickness(0, 1, 0, 0),
                Padding = new Thickness(10, 0, 10, 0)
            };
            var statusGrid = new Grid();
            statusGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            statusGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

            var leftStatus = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center };
            _statusDot = new Ellipse
            {
                Width = 7,
                Height = 7,
                Fill = DarkTheme.ApprovalBrush,
                Margin = new Thickness(0, 0, 6, 0),
                VerticalAlignment = VerticalAlignment.Center
            };
            _statusLabel = new TextBlock
            {
                Text = "正在连接 WSL…",
                Foreground = DarkTheme.TextSecondaryBrush,
                FontSize = 11.5,
                VerticalAlignment = VerticalAlignment.Center,
                TextTrimming = TextTrimming.CharacterEllipsis
            };
            leftStatus.Children.Add(_statusDot);
            leftStatus.Children.Add(_statusLabel);
            Grid.SetColumn(leftStatus, 0);
            statusGrid.Children.Add(leftStatus);

            _statusSessions = new TextBlock
            {
                Text = "",
                Foreground = DarkTheme.TextMutedBrush,
                FontSize = 11.5,
                VerticalAlignment = VerticalAlignment.Center
            };
            Grid.SetColumn(_statusSessions, 1);
            statusGrid.Children.Add(_statusSessions);

            statusBorder.Child = statusGrid;
            Grid.SetRow(statusBorder, 3);
            sidebar.Children.Add(statusBorder);

            return sidebar;
        }

        private Button CreateAddWorkspaceButton()
        {
            var btn = new Button
            {
                Height = 26,
                HorizontalAlignment = HorizontalAlignment.Left,
                VerticalAlignment = VerticalAlignment.Center,
                Cursor = Cursors.Hand,
                Focusable = false,
                ToolTip = "添加一个新的 WSL 工作台文件夹"
            };

            var content = new StackPanel
            {
                Orientation = Orientation.Horizontal,
                VerticalAlignment = VerticalAlignment.Center
            };
            var icon = DarkTheme.CreateIcon("plus", 12, DarkTheme.TextPrimaryBrush);
            icon.Margin = new Thickness(0, 0, 6, 0);
            content.Children.Add(icon);
            content.Children.Add(new TextBlock
            {
                Text = "添加工作台",
                Foreground = DarkTheme.TextPrimaryBrush,
                FontSize = 12.5,
                FontWeight = FontWeights.Medium,
                VerticalAlignment = VerticalAlignment.Center
            });

            var template = new ControlTemplate(typeof(Button));
            var bd = new FrameworkElementFactory(typeof(Border), "Bd");
            bd.SetValue(Border.BackgroundProperty, Brushes.Transparent);
            bd.SetValue(Border.CornerRadiusProperty, new CornerRadius(4));
            bd.SetValue(Border.PaddingProperty, new Thickness(6, 0, 8, 0));
            var cp = new FrameworkElementFactory(typeof(ContentPresenter));
            cp.SetValue(ContentPresenter.VerticalAlignmentProperty, VerticalAlignment.Center);
            bd.AppendChild(cp);
            template.VisualTree = bd;

            var hover = new Trigger { Property = UIElement.IsMouseOverProperty, Value = true };
            hover.Setters.Add(new Setter(Border.BackgroundProperty, DarkTheme.HoverBrush, "Bd"));
            template.Triggers.Add(hover);

            btn.Template = template;
            btn.Content = content;
            btn.Click += (_, __) => ToggleAddWorkspaceBar();
            return btn;
        }

        private Border BuildAddWorkspaceBar()
        {
            var border = new Border
            {
                Background = DarkTheme.ElevatedBgBrush,
                BorderBrush = DarkTheme.BorderStrongBrush,
                BorderThickness = new Thickness(0, 0, 0, 1),
                Padding = new Thickness(8, 8, 8, 8),
                Visibility = Visibility.Collapsed
            };

            var stack = new StackPanel();

            // Search / path input row
            var inputRow = new Grid();
            inputRow.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            inputRow.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

            var inputBoxGrid = new Grid();
            _addWorkspaceInput = new TextBox
            {
                Background = DarkTheme.InputBgBrush,
                Foreground = DarkTheme.TextPrimaryBrush,
                CaretBrush = DarkTheme.TextPrimaryBrush,
                SelectionBrush = DarkTheme.AccentBrush,
                BorderBrush = DarkTheme.BorderStrongBrush,
                BorderThickness = new Thickness(1),
                Padding = new Thickness(7, 5, 7, 5),
                FontFamily = new FontFamily("Consolas, Segoe UI, Microsoft YaHei UI"),
                FontSize = 12.5
            };
            _addWorkspaceInput.GotFocus += (_, __) => _addWorkspaceInput.BorderBrush = DarkTheme.AccentBrush;
            _addWorkspaceInput.LostFocus += (_, __) => _addWorkspaceInput.BorderBrush = DarkTheme.BorderStrongBrush;
            _addWorkspaceInput.TextChanged += OnAddWorkspaceInputTextChanged;
            _addWorkspaceInput.PreviewKeyDown += OnAddWorkspaceInputPreviewKeyDown;

            _addWorkspacePlaceholder = new TextBlock
            {
                Text = "搜索最近工作台，或输入 ~/ / 路径…",
                Foreground = DarkTheme.TextMutedBrush,
                FontSize = 12,
                Margin = new Thickness(9, 0, 6, 0),
                VerticalAlignment = VerticalAlignment.Center,
                IsHitTestVisible = false,
                TextTrimming = TextTrimming.CharacterEllipsis
            };

            inputBoxGrid.Children.Add(_addWorkspaceInput);
            inputBoxGrid.Children.Add(_addWorkspacePlaceholder);
            Grid.SetColumn(inputBoxGrid, 0);
            inputRow.Children.Add(inputBoxGrid);

            var closeBarBtn = DarkTheme.CreateIconButton("close", "关闭 (Esc)", 24, 11);
            closeBarBtn.Margin = new Thickness(4, 0, 0, 0);
            closeBarBtn.Click += (_, __) => HideAddWorkspaceBar();
            Grid.SetColumn(closeBarBtn, 1);
            inputRow.Children.Add(closeBarBtn);

            stack.Children.Add(inputRow);

            _addWorkspaceError = new TextBlock
            {
                Foreground = DarkTheme.DangerBrush,
                FontSize = 11.5,
                Margin = new Thickness(2, 5, 0, 0),
                TextWrapping = TextWrapping.Wrap,
                Visibility = Visibility.Collapsed
            };
            stack.Children.Add(_addWorkspaceError);

            // Section header (Recent workspaces / Path completion)
            var secHeader = new Grid { Margin = new Thickness(2, 8, 2, 4) };
            secHeader.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            secHeader.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

            _addWorkspaceSectionTitle = new TextBlock
            {
                Text = "最近工作台",
                Foreground = DarkTheme.TextSecondaryBrush,
                FontSize = 11,
                FontWeight = FontWeights.Medium,
                VerticalAlignment = VerticalAlignment.Center
            };
            Grid.SetColumn(_addWorkspaceSectionTitle, 0);
            secHeader.Children.Add(_addWorkspaceSectionTitle);

            _addWorkspaceSectionHint = new TextBlock
            {
                Text = "↑↓ 选择 · Enter 打开",
                Foreground = DarkTheme.TextMutedBrush,
                FontSize = 10.5,
                VerticalAlignment = VerticalAlignment.Center
            };
            Grid.SetColumn(_addWorkspaceSectionHint, 1);
            secHeader.Children.Add(_addWorkspaceSectionHint);
            stack.Children.Add(secHeader);

            _addWorkspaceListPanel = new StackPanel();
            _addWorkspaceListScroll = new ScrollViewer
            {
                Content = _addWorkspaceListPanel,
                MaxHeight = 230,
                VerticalScrollBarVisibility = ScrollBarVisibility.Auto,
                HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled,
                Background = Brushes.Transparent,
                Focusable = false
            };
            stack.Children.Add(_addWorkspaceListScroll);

            border.Child = stack;
            return border;
        }

        private GridSplitter BuildSplitter()
        {
            var splitter = new GridSplitter
            {
                Width = 3,
                HorizontalAlignment = HorizontalAlignment.Stretch,
                VerticalAlignment = VerticalAlignment.Stretch,
                ResizeBehavior = GridResizeBehavior.PreviousAndNext,
                ResizeDirection = GridResizeDirection.Columns,
                Background = DarkTheme.BorderBrush,
                Focusable = false,
                Cursor = Cursors.SizeWE
            };
            splitter.MouseEnter += (_, __) => splitter.Background = DarkTheme.AccentBrush;
            splitter.MouseLeave += (_, __) => splitter.Background = DarkTheme.BorderBrush;
            splitter.DragCompleted += (_, __) =>
            {
                if (_sidebarVisible && _sidebarColumn != null && _sidebarColumn.ActualWidth >= 180)
                {
                    _sidebarWidth = _sidebarColumn.ActualWidth;
                    _stateStore?.SetSidebarState(_sidebarWidth, _sidebarVisible);
                }
            };
            return splitter;
        }
    }
}
