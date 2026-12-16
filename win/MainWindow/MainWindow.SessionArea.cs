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
        private UIElement BuildSessionArea()
        {
            var panel = new Grid { Background = DarkTheme.TermBgBrush };
            panel.RowDefinitions.Add(new RowDefinition { Height = new GridLength(36) });
            panel.RowDefinitions.Add(new RowDefinition { Height = new GridLength(1, GridUnitType.Star) });

            // Top tab bar
            var tabBarBorder = new Border
            {
                Background = DarkTheme.ChromeBgBrush,
                BorderBrush = DarkTheme.BorderBrush,
                BorderThickness = new Thickness(0, 0, 0, 1)
            };

            var tabBarGrid = new Grid();
            tabBarGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            tabBarGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            tabBarGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            tabBarGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

            // 右上角：所有工作台里待处理（待审批 / 已完成未看）的会话数，点击依次跳转
            _pendingPillDot = new Ellipse
            {
                Width = 7,
                Height = 7,
                Margin = new Thickness(0, 0, 6, 0),
                VerticalAlignment = VerticalAlignment.Center
            };
            _pendingPillText = new TextBlock
            {
                FontSize = 12,
                FontWeight = FontWeights.SemiBold,
                VerticalAlignment = VerticalAlignment.Center
            };
            var pillContent = new StackPanel { Orientation = Orientation.Horizontal };
            pillContent.Children.Add(_pendingPillDot);
            pillContent.Children.Add(_pendingPillText);
            _pendingPill = new Border
            {
                CornerRadius = new CornerRadius(11),
                BorderThickness = new Thickness(1),
                Padding = new Thickness(9, 2, 10, 3),
                Margin = new Thickness(6, 0, 2, 0),
                VerticalAlignment = VerticalAlignment.Center,
                Cursor = Cursors.Hand,
                Visibility = Visibility.Collapsed,
                Child = pillContent
            };
            _pendingPill.MouseLeftButtonUp += (_, ev) =>
            {
                ev.Handled = true;
                JumpToNextPendingSession();
            };
            Grid.SetColumn(_pendingPill, 1);
            tabBarGrid.Children.Add(_pendingPill);

            _tabsPanel = new StackPanel
            {
                Orientation = Orientation.Horizontal,
                VerticalAlignment = VerticalAlignment.Stretch
            };

            _tabScrollViewer = new ScrollViewer
            {
                Content = _tabsPanel,
                HorizontalScrollBarVisibility = ScrollBarVisibility.Hidden,
                VerticalScrollBarVisibility = ScrollBarVisibility.Disabled,
                Background = Brushes.Transparent,
                Margin = new Thickness(0, 0, 0, -1),
                Focusable = false
            };
            _tabScrollViewer.PreviewMouseWheel += (_, e) =>
            {
                if (e.Delta != 0)
                {
                    _tabScrollViewer.ScrollToHorizontalOffset(_tabScrollViewer.HorizontalOffset - e.Delta * 0.5);
                    e.Handled = true;
                }
            };
            Grid.SetColumn(_tabScrollViewer, 0);
            tabBarGrid.Children.Add(_tabScrollViewer);

            _fontSizeBadgeText = new TextBlock
            {
                Text = "",
                Foreground = DarkTheme.TextSecondaryBrush,
                FontSize = 11.5,
                VerticalAlignment = VerticalAlignment.Center
            };
            _fontSizeBadge = new Border
            {
                Background = DarkTheme.ElevatedBgBrush,
                BorderBrush = DarkTheme.BorderStrongBrush,
                BorderThickness = new Thickness(1),
                CornerRadius = new CornerRadius(4),
                Padding = new Thickness(7, 2, 7, 2),
                Margin = new Thickness(4, 0, 2, 0),
                VerticalAlignment = VerticalAlignment.Center,
                Cursor = Cursors.Hand,
                ToolTip = "点击恢复默认字号 (Ctrl+0)",
                Visibility = Visibility.Collapsed,
                Child = _fontSizeBadgeText
            };
            _fontSizeBadge.MouseLeftButtonDown += (_, ev) =>
            {
                ev.Handled = true;
                SetTerminalFontSize(TerminalThemes.DefaultFontSize);
                FocusActiveTerminal();
            };
            Grid.SetColumn(_fontSizeBadge, 2);
            tabBarGrid.Children.Add(_fontSizeBadge);

            var newTabBtn = DarkTheme.CreateIconButton("plus", "在当前工作台新建 bash (Ctrl+Shift+T)", 26, 13);
            newTabBtn.Margin = new Thickness(4, 0, 6, 0);
            newTabBtn.Click += (_, __) =>
            {
                if (_activeWorkspace != null)
                {
                    CreateSession(_activeWorkspace, _activeWorkspace.RootPath, activate: true);
                }
                else
                {
                    ToggleAddWorkspaceBar(forceShow: true);
                }
            };
            Grid.SetColumn(newTabBtn, 3);
            tabBarGrid.Children.Add(newTabBtn);

            tabBarBorder.Child = tabBarGrid;
            Grid.SetRow(tabBarBorder, 0);
            panel.Children.Add(tabBarBorder);

            // Terminal host + empty state overlay + drop highlight border
            _terminalHost = new Grid
            {
                Background = DarkTheme.TermBgBrush,
                AllowDrop = true
            };
            _terminalHost.DragEnter += OnTerminalHostDragOver;
            _terminalHost.DragOver += OnTerminalHostDragOver;
            _terminalHost.DragLeave += (_, __) => SetTerminalDropHighlight(false);
            _terminalHost.Drop += OnTerminalHostDrop;

            _emptyOverlay = BuildEmptyOverlay();
            _terminalHost.Children.Add(_emptyOverlay);

            _terminalHostBorder = new Border
            {
                Background = DarkTheme.TermBgBrush,
                BorderBrush = Brushes.Transparent,
                BorderThickness = new Thickness(2),
                Child = _terminalHost
            };
            _terminalHostBorder.SizeChanged += (_, __) => _notifications?.Reposition();

            Grid.SetRow(_terminalHostBorder, 1);
            panel.Children.Add(_terminalHostBorder);

            return panel;
        }

        private Grid BuildEmptyOverlay()
        {
            var grid = new Grid
            {
                Background = DarkTheme.TermBgBrush,
                Visibility = Visibility.Collapsed
            };
            var stack = new StackPanel
            {
                HorizontalAlignment = HorizontalAlignment.Center,
                VerticalAlignment = VerticalAlignment.Center
            };

            _emptyTitle = new TextBlock
            {
                Text = "没有打开的会话",
                Foreground = DarkTheme.TextSecondaryBrush,
                FontSize = 15,
                HorizontalAlignment = HorizontalAlignment.Center,
                Margin = new Thickness(0, 0, 0, 8)
            };
            _emptyHint = new TextBlock
            {
                Text = "点击下方按钮，或在左侧右键任意文件夹打开 bash",
                Foreground = DarkTheme.TextMutedBrush,
                FontSize = 12.5,
                HorizontalAlignment = HorizontalAlignment.Center,
                Margin = new Thickness(0, 0, 0, 16)
            };

            _emptyActionBtn = new Button
            {
                Content = "新建 bash",
                Height = 32,
                Padding = new Thickness(18, 0, 18, 0),
                HorizontalAlignment = HorizontalAlignment.Center,
                Foreground = Brushes.White,
                Cursor = Cursors.Hand,
                Focusable = false
            };
            var template = new ControlTemplate(typeof(Button));
            var bd = new FrameworkElementFactory(typeof(Border), "Bd");
            bd.SetValue(Border.BackgroundProperty, DarkTheme.AccentBrush);
            bd.SetValue(Border.CornerRadiusProperty, new CornerRadius(5));
            bd.SetValue(Border.PaddingProperty, new Thickness(16, 0, 16, 0));
            var cp = new FrameworkElementFactory(typeof(ContentPresenter));
            cp.SetValue(ContentPresenter.HorizontalAlignmentProperty, HorizontalAlignment.Center);
            cp.SetValue(ContentPresenter.VerticalAlignmentProperty, VerticalAlignment.Center);
            bd.AppendChild(cp);
            template.VisualTree = bd;
            var hover = new Trigger { Property = UIElement.IsMouseOverProperty, Value = true };
            hover.Setters.Add(new Setter(UIElement.OpacityProperty, 0.88, "Bd"));
            template.Triggers.Add(hover);
            _emptyActionBtn.Template = template;
            _emptyActionBtn.Click += (_, __) =>
            {
                if (_activeWorkspace != null)
                {
                    CreateSession(_activeWorkspace, _activeWorkspace.RootPath, activate: true);
                }
                else
                {
                    ToggleAddWorkspaceBar(forceShow: true);
                }
            };

            stack.Children.Add(_emptyTitle);
            stack.Children.Add(_emptyHint);
            stack.Children.Add(_emptyActionBtn);
            grid.Children.Add(stack);
            return grid;
        }
    }
}
