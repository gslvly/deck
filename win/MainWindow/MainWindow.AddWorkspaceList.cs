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
        private void RenderRecentList()
        {
            var hasQuery = !string.IsNullOrWhiteSpace(_addWorkspaceInput.Text);
            _addWorkspaceSectionTitle.Text = hasQuery ? "匹配的工作台" : "最近工作台";
            _addWorkspaceSectionHint.Text = "↑↓ 选择 · Enter 打开";
            _addWorkspaceListPanel.Children.Clear();

            if (_filteredRecents.Count == 0)
            {
                _addWorkspaceListPanel.Children.Add(new TextBlock
                {
                    Text = hasQuery
                        ? "没有匹配的最近工作台（输入 ~/ 或 / 可直接补全路径）"
                        : "暂无最近工作台，输入 ~/ 或 / 路径添加",
                    Foreground = DarkTheme.TextMutedBrush,
                    FontSize = 11.5,
                    Margin = new Thickness(4, 6, 4, 6),
                    TextWrapping = TextWrapping.Wrap
                });
                return;
            }

            var openSet = new HashSet<string>(_workspaces.Select(w => w.RootPath), StringComparer.Ordinal);

            for (var i = 0; i < _filteredRecents.Count; i++)
            {
                var idx = i;
                var rec = _filteredRecents[i];
                var isSelected = i == _recentSelectedIndex;
                var isOpen = openSet.Contains(rec.Path);
                var shortPath = WslPath.Shorten(rec.Path, _bridge.Home);

                var row = new Border
                {
                    Background = isSelected ? DarkTheme.SelectedBrush : Brushes.Transparent,
                    CornerRadius = new CornerRadius(4),
                    Padding = new Thickness(6, 4, 4, 4),
                    Margin = new Thickness(0, 1, 0, 1),
                    Cursor = Cursors.Hand,
                    ToolTip = shortPath
                };

                var grid = new Grid();
                grid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(18) });
                grid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
                grid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

                var folderIcon = DarkTheme.CreateIcon("folder", 13, DarkTheme.FolderIconBrush);
                folderIcon.HorizontalAlignment = HorizontalAlignment.Left;
                folderIcon.VerticalAlignment = VerticalAlignment.Center;
                Grid.SetColumn(folderIcon, 0);
                grid.Children.Add(folderIcon);

                var textStack = new StackPanel { VerticalAlignment = VerticalAlignment.Center };
                var titleLine = new StackPanel { Orientation = Orientation.Horizontal };
                titleLine.Children.Add(new TextBlock
                {
                    Text = WslPath.BaseName(rec.Path),
                    Foreground = DarkTheme.TextPrimaryBrush,
                    FontSize = 12.5,
                    FontWeight = FontWeights.Medium,
                    TextTrimming = TextTrimming.CharacterEllipsis
                });
                if (isOpen)
                {
                    titleLine.Children.Add(new Border
                    {
                        Background = DarkTheme.BadgeGrayBgBrush,
                        CornerRadius = new CornerRadius(3),
                        Padding = new Thickness(4, 0, 4, 0),
                        Margin = new Thickness(6, 1, 0, 1),
                        VerticalAlignment = VerticalAlignment.Center,
                        Child = new TextBlock
                        {
                            Text = "已打开",
                            Foreground = DarkTheme.TextSecondaryBrush,
                            FontSize = 10
                        }
                    });
                }
                textStack.Children.Add(titleLine);

                textStack.Children.Add(new TextBlock
                {
                    Text = shortPath,
                    Foreground = DarkTheme.TextMutedBrush,
                    FontSize = 11,
                    TextTrimming = TextTrimming.CharacterEllipsis,
                    Margin = new Thickness(0, 1, 0, 0)
                });
                Grid.SetColumn(textStack, 1);
                grid.Children.Add(textStack);

                var removeBtn = DarkTheme.CreateIconButton("close", "从最近列表移除", 20, 10);
                removeBtn.Opacity = isSelected ? 0.85 : 0.0;
                removeBtn.Margin = new Thickness(4, 0, 0, 0);
                removeBtn.Click += (_, ev) =>
                {
                    ev.Handled = true;
                    RemoveRecentAndSyncJumpList(rec.Path);
                };
                Grid.SetColumn(removeBtn, 2);
                grid.Children.Add(removeBtn);

                row.Child = grid;

                row.MouseEnter += (_, __) =>
                {
                    if (_recentSelectedIndex != idx) row.Background = DarkTheme.HoverBrush;
                    removeBtn.Opacity = 1.0;
                };
                row.MouseLeave += (_, __) =>
                {
                    row.Background = _recentSelectedIndex == idx ? DarkTheme.SelectedBrush : Brushes.Transparent;
                    removeBtn.Opacity = _recentSelectedIndex == idx ? 0.85 : 0.0;
                };
                row.MouseLeftButtonDown += async (_, ev) =>
                {
                    if (ev.Handled) return;
                    ev.Handled = true;
                    var err = await AddWorkspaceAsync(rec.Path, activate: true, recordRecent: true);
                    if (err != null)
                    {
                        _addWorkspaceError.Text = err;
                        _addWorkspaceError.Visibility = Visibility.Visible;
                    }
                    else
                    {
                        HideAddWorkspaceBar();
                    }
                };

                _addWorkspaceListPanel.Children.Add(row);
            }
        }

        private void RenderCompletionList()
        {
            _addWorkspaceSectionTitle.Text = "路径补全";
            _addWorkspaceSectionHint.Text = "Tab 补全 · Enter 打开";
            _addWorkspaceListPanel.Children.Clear();

            if (_completionItems.Count == 0)
            {
                _addWorkspaceListPanel.Children.Add(new TextBlock
                {
                    Text = "没有匹配的目录（按 Enter 尝试直接打开）",
                    Foreground = DarkTheme.TextMutedBrush,
                    FontSize = 11.5,
                    Margin = new Thickness(4, 6, 4, 6),
                    TextWrapping = TextWrapping.Wrap
                });
                return;
            }

            var openSet = new HashSet<string>(_workspaces.Select(w => w.RootPath), StringComparer.Ordinal);

            for (var i = 0; i < _completionItems.Count; i++)
            {
                var idx = i;
                var candidate = _completionItems[i];
                var isSelected = i == _completionSelectedIndex;
                var expanded = ExpandForDisplayCheck(candidate);
                var isOpen = openSet.Contains(expanded);

                var row = new Border
                {
                    Background = isSelected ? DarkTheme.SelectedBrush : Brushes.Transparent,
                    CornerRadius = new CornerRadius(4),
                    Padding = new Thickness(6, 4, 6, 4),
                    Margin = new Thickness(0, 1, 0, 1),
                    Cursor = Cursors.Hand,
                    ToolTip = candidate
                };

                var grid = new Grid();
                grid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(18) });
                grid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
                grid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

                var folderIcon = DarkTheme.CreateIcon("folder", 12, DarkTheme.FolderIconBrush);
                folderIcon.HorizontalAlignment = HorizontalAlignment.Left;
                folderIcon.VerticalAlignment = VerticalAlignment.Center;
                Grid.SetColumn(folderIcon, 0);
                grid.Children.Add(folderIcon);

                var pathBlock = new TextBlock
                {
                    Text = candidate,
                    Foreground = DarkTheme.TextPrimaryBrush,
                    FontFamily = new FontFamily("Consolas, Segoe UI, Microsoft YaHei UI"),
                    FontSize = 12,
                    VerticalAlignment = VerticalAlignment.Center,
                    TextTrimming = TextTrimming.CharacterEllipsis
                };
                Grid.SetColumn(pathBlock, 1);
                grid.Children.Add(pathBlock);

                if (isOpen)
                {
                    var tag = new TextBlock
                    {
                        Text = "已打开",
                        Foreground = DarkTheme.TextMutedBrush,
                        FontSize = 10.5,
                        Margin = new Thickness(6, 0, 0, 0),
                        VerticalAlignment = VerticalAlignment.Center
                    };
                    Grid.SetColumn(tag, 2);
                    grid.Children.Add(tag);
                }

                row.Child = grid;

                row.MouseEnter += (_, __) =>
                {
                    if (_completionSelectedIndex != idx) row.Background = DarkTheme.HoverBrush;
                };
                row.MouseLeave += (_, __) =>
                {
                    row.Background = _completionSelectedIndex == idx ? DarkTheme.SelectedBrush : Brushes.Transparent;
                };
                row.MouseLeftButtonDown += async (_, ev) =>
                {
                    if (ev.Handled) return;
                    ev.Handled = true;
                    var err = await AddWorkspaceAsync(candidate, activate: true, recordRecent: true);
                    if (err != null)
                    {
                        _addWorkspaceError.Text = err;
                        _addWorkspaceError.Visibility = Visibility.Visible;
                    }
                    else
                    {
                        HideAddWorkspaceBar();
                    }
                };

                _addWorkspaceListPanel.Children.Add(row);
            }
        }

        private string ExpandForDisplayCheck(string p)
        {
            if (string.IsNullOrWhiteSpace(p)) return "/";
            if (p == "~") return WslPath.Normalize(_bridge.Home);
            if (p.StartsWith("~/", StringComparison.Ordinal))
            {
                return WslPath.Normalize(_bridge.Home + p.Substring(1));
            }
            return WslPath.Normalize(p);
        }

        private void ScrollSelectedAddItemIntoView(int idx)
        {
            if (idx < 0 || idx >= _addWorkspaceListPanel.Children.Count) return;
            if (_addWorkspaceListPanel.Children[idx] is FrameworkElement el)
            {
                el.BringIntoView();
            }
        }

        private void UpdateHiddenToggleVisual()
        {
            _btnToggleHidden.Content = DarkTheme.CreateIcon("eye", 13,
                _showHidden ? DarkTheme.AccentBrush : DarkTheme.TextSecondaryBrush);
        }
    }
}
