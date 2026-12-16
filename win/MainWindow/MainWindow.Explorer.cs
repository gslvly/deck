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
        // Sidebar Rendering
        // =====================================================================

        private void RenderSidebar()
        {
            _sidebarStack.Children.Clear();
            _nodeRows.Clear();

            if (_workspaces.Count == 0)
            {
                _sidebarStack.Children.Add(new TextBlock
                {
                    Text = "点击上方“+ 添加工作台”打开目录",
                    Foreground = DarkTheme.TextMutedBrush,
                    FontSize = 12,
                    Margin = new Thickness(14, 14, 14, 0),
                    TextWrapping = TextWrapping.Wrap
                });
                return;
            }

            for (var i = 0; i < _workspaces.Count; i++)
            {
                var ws = _workspaces[i];
                if (i > 0)
                {
                    _sidebarStack.Children.Add(new Border
                    {
                        Height = 1,
                        Background = DarkTheme.BorderBrush,
                        Margin = new Thickness(10, 5, 10, 5)
                    });
                }
                RenderNodeRecursive(ws.RootNode);
            }
        }

        private void RenderNodeRecursive(ExplorerNode node)
        {
            var row = BuildExplorerRow(node);
            _nodeRows[node] = row;
            _sidebarStack.Children.Add(row);

            if (!node.IsDir || !node.IsExpanded) return;

            if (node.IsLoading && !node.IsLoaded)
            {
                _sidebarStack.Children.Add(BuildTreePlaceholder(node.Depth + 1, "加载中…", isError: false));
                return;
            }

            if (!string.IsNullOrEmpty(node.Error))
            {
                _sidebarStack.Children.Add(BuildTreePlaceholder(node.Depth + 1, "读取失败: " + node.Error, isError: true));
                return;
            }

            if (node.IsLoaded && node.Children.Count == 0)
            {
                _sidebarStack.Children.Add(BuildTreePlaceholder(node.Depth + 1, "空文件夹", isError: false));
                return;
            }

            foreach (var child in node.Children)
            {
                RenderNodeRecursive(child);
            }
        }

        private static TextBlock BuildTreePlaceholder(int depth, string text, bool isError)
        {
            return new TextBlock
            {
                Text = text,
                Foreground = isError ? DarkTheme.DangerBrush : DarkTheme.TextMutedBrush,
                FontSize = 11.5,
                FontStyle = isError ? FontStyles.Normal : FontStyles.Italic,
                Margin = new Thickness(12 + depth * 14 + 18, 3, 10, 3),
                TextTrimming = TextTrimming.CharacterEllipsis
            };
        }

        private Border BuildExplorerRow(ExplorerNode node)
        {
            var isActiveWs = node.Workspace == _activeWorkspace;

            var row = new Border
            {
                Background = GetRowBackground(node),
                Height = node.IsRoot ? 28 : 24,
                Padding = new Thickness(0, 0, 8, 0),
                Cursor = Cursors.Hand,
                AllowDrop = node.IsRoot,
                BorderThickness = new Thickness(0),
                BorderBrush = Brushes.Transparent,
                Tag = node,
                ToolTip = WslPath.Shorten(node.Path, _bridge.Home)
            };

            var grid = new Grid();
            grid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(3) }); // Active workspace bar
            grid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(node.IsRoot ? 7 : 7 + node.Depth * 14) }); // Indent
            grid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(16) }); // Chevron
            grid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(18) }); // Icon
            grid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) }); // Label
            grid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto }); // Badge

            if (node.IsRoot && isActiveWs)
            {
                var bar = new Border
                {
                    Background = DarkTheme.AccentBrush,
                    Width = 2.5,
                    Margin = new Thickness(0, 3, 0, 3),
                    CornerRadius = new CornerRadius(1),
                    HorizontalAlignment = HorizontalAlignment.Left
                };
                Grid.SetColumn(bar, 0);
                grid.Children.Add(bar);
            }

            if (node.IsDir)
            {
                var chevron = DarkTheme.CreateIcon(
                    node.IsExpanded ? "chevron-down" : "chevron-right",
                    11,
                    DarkTheme.TextSecondaryBrush);
                chevron.HorizontalAlignment = HorizontalAlignment.Center;
                chevron.VerticalAlignment = VerticalAlignment.Center;
                Grid.SetColumn(chevron, 2);
                grid.Children.Add(chevron);
            }

            var iconName = node.IsDir
                ? (node.IsExpanded ? "folder-open" : "folder")
                : "file";
            var iconBrush = node.IsDir ? DarkTheme.FolderIconBrush : DarkTheme.FileIconBrush;
            var iconEl = DarkTheme.CreateIcon(iconName, node.IsRoot ? 14 : 13, iconBrush);
            iconEl.HorizontalAlignment = HorizontalAlignment.Center;
            iconEl.VerticalAlignment = VerticalAlignment.Center;
            iconEl.Margin = new Thickness(0, 0, 3, 0);
            Grid.SetColumn(iconEl, 3);
            grid.Children.Add(iconEl);

            var nameBlock = new TextBlock
            {
                Text = node.Name,
                VerticalAlignment = VerticalAlignment.Center,
                TextTrimming = TextTrimming.CharacterEllipsis,
                FontSize = node.IsRoot ? 13 : 12.5,
                FontWeight = node.IsRoot ? FontWeights.SemiBold : FontWeights.Normal,
                FontStyle = node.IsLink ? FontStyles.Italic : FontStyles.Normal,
                Foreground = node.IsRoot
                    ? (isActiveWs ? DarkTheme.TextPrimaryBrush : DarkTheme.TextSecondaryBrush)
                    : DarkTheme.TextPrimaryBrush,
                Opacity = node.IsHidden ? 0.58 : 1.0,
                Margin = new Thickness(2, 0, 4, 0)
            };
            Grid.SetColumn(nameBlock, 4);
            grid.Children.Add(nameBlock);

            if (node.IsDir && node.BadgeTotalSessions > 0)
            {
                var badge = BuildFolderBadge(node);
                Grid.SetColumn(badge, 5);
                grid.Children.Add(badge);
            }

            row.Child = grid;

            // Hover feedback
            row.MouseEnter += (_, __) =>
            {
                if (_selectedNode != node) row.Background = DarkTheme.HoverBrush;
            };
            row.MouseLeave += (_, __) => row.Background = GetRowBackground(node);

            // Click & double-click
            row.MouseLeftButtonDown += async (_, e) =>
            {
                if (e.Handled) return;

                _dragSourceNode = node;
                _dragStartPoint = e.GetPosition(this);

                // 双击只算一次单击（第一下已经展开/折叠过），不开 bash；开 bash 走右键菜单
                if (e.ClickCount >= 2) e.Handled = true;
                await OnExplorerRowClickAsync(node, e.ClickCount);
            };

            // Right-click menu
            row.MouseRightButtonUp += (_, e) =>
            {
                e.Handled = true;
                _selectedNode = node;
                if (_activeWorkspace != node.Workspace)
                {
                    SelectWorkspace(node.Workspace);
                }
                else
                {
                    RenderSidebar();
                }
                var targetRow = _nodeRows.TryGetValue(node, out var rebuilt) ? rebuilt : (UIElement)_sidebarStack;
                OpenExplorerContextMenu(node, targetRow, PlacementMode.MousePoint);
            };

            // Drag source for ALL explorer rows:
            // - Any file/folder can be dragged into the terminal to insert its path
            // - Root workspace rows also carry WorkspaceItem for sidebar reordering
            row.MouseMove += (_, e) =>
            {
                if (e.LeftButton != MouseButtonState.Pressed || _dragSourceNode != node) return;
                var pos = e.GetPosition(this);
                if (Math.Abs(pos.X - _dragStartPoint.X) > SystemParameters.MinimumHorizontalDragDistance ||
                    Math.Abs(pos.Y - _dragStartPoint.Y) > SystemParameters.MinimumVerticalDragDistance)
                {
                    _dragSourceNode = null;
                    var data = new DataObject();
                    data.SetData(TerminalDropTarget.ExplorerPathFormat, node.Path);
                    if (node.IsRoot)
                    {
                        data.SetData(typeof(WorkspaceItem), node.Workspace);
                        DragDrop.DoDragDrop(row, data, DragDropEffects.Move | DragDropEffects.Copy);
                    }
                    else
                    {
                        DragDrop.DoDragDrop(row, data, DragDropEffects.Copy);
                    }
                }
            };

            // Workspace drag-and-drop reordering drop target (root rows only)
            if (node.IsRoot)
            {
                row.DragOver += (_, e) =>
                {
                    if (!e.Data.GetDataPresent(typeof(WorkspaceItem)))
                    {
                        e.Effects = DragDropEffects.None;
                        e.Handled = true;
                        return;
                    }
                    var dragged = (WorkspaceItem)e.Data.GetData(typeof(WorkspaceItem));
                    if (dragged == node.Workspace)
                    {
                        e.Effects = DragDropEffects.None;
                        e.Handled = true;
                        return;
                    }
                    e.Effects = DragDropEffects.Move;
                    var pos = e.GetPosition(row);
                    row.BorderBrush = DarkTheme.AccentBrush;
                    row.BorderThickness = pos.Y < row.ActualHeight / 2
                        ? new Thickness(0, 2, 0, 0)
                        : new Thickness(0, 0, 0, 2);
                    e.Handled = true;
                };

                row.DragLeave += (_, __) =>
                {
                    row.BorderThickness = new Thickness(0);
                    row.BorderBrush = Brushes.Transparent;
                };

                row.Drop += (_, e) =>
                {
                    row.BorderThickness = new Thickness(0);
                    row.BorderBrush = Brushes.Transparent;
                    if (!e.Data.GetDataPresent(typeof(WorkspaceItem))) return;
                    var dragged = (WorkspaceItem)e.Data.GetData(typeof(WorkspaceItem));
                    if (dragged == null || dragged == node.Workspace) return;

                    var oldIdx = _workspaces.IndexOf(dragged);
                    var targetIdx = _workspaces.IndexOf(node.Workspace);
                    if (oldIdx < 0 || targetIdx < 0) return;

                    var pos = e.GetPosition(row);
                    var insertAfter = pos.Y >= row.ActualHeight / 2;

                    _workspaces.RemoveAt(oldIdx);
                    targetIdx = _workspaces.IndexOf(node.Workspace);
                    var insertIdx = insertAfter ? targetIdx + 1 : targetIdx;
                    _workspaces.Insert(Math.Max(0, Math.Min(_workspaces.Count, insertIdx)), dragged);
                    RenderSidebar();
                    PersistOpenWorkspaces();
                    e.Handled = true;
                };
            }

            return row;
        }

        private Border BuildFolderBadge(ExplorerNode node)
        {
            Brush bg;
            Brush fg;

            if (node.BadgeSignal == SignalKind.Approval)
            {
                bg = DarkTheme.ApprovalBrush;
                fg = DarkTheme.ApprovalTextBrush;
            }
            else if (node.BadgeSignal == SignalKind.Done)
            {
                bg = DarkTheme.DoneBrush;
                fg = DarkTheme.DoneTextBrush;
            }
            else if (node.BadgeHasAgents)
            {
                bg = DarkTheme.AccentBrush;
                fg = Brushes.White;
            }
            else
            {
                bg = DarkTheme.BadgeGrayBgBrush;
                fg = DarkTheme.BadgeGrayFgBrush;
            }

            string tip;
            if (node.BadgeHasAgents)
            {
                tip = string.Format("{0} 个智能体运行中 / 共 {1} 个会话（点击跳转）",
                    node.BadgeAgentCount, node.BadgeTotalSessions);
            }
            else
            {
                tip = string.Format("{0} 个会话（点击跳转）", node.BadgeTotalSessions);
            }
            if (node.BadgeSignal == SignalKind.Approval) tip += "\n有待审批的智能体";
            else if (node.BadgeSignal == SignalKind.Done) tip += "\n有已完成的智能体";

            var badge = new Border
            {
                Background = bg,
                CornerRadius = new CornerRadius(9),
                MinWidth = 18,
                Height = 17,
                Padding = new Thickness(5, 0, 5, 0),
                Margin = new Thickness(4, 0, 0, 0),
                VerticalAlignment = VerticalAlignment.Center,
                Cursor = Cursors.Hand,
                ToolTip = tip
            };

            badge.Child = new TextBlock
            {
                Text = node.BadgeCount.ToString(),
                Foreground = fg,
                FontSize = 11,
                FontWeight = FontWeights.SemiBold,
                HorizontalAlignment = HorizontalAlignment.Center,
                VerticalAlignment = VerticalAlignment.Center
            };

            badge.MouseLeftButtonDown += (_, e) =>
            {
                e.Handled = true;
                JumpToFolderSession(node);
            };

            return badge;
        }
    }
}
