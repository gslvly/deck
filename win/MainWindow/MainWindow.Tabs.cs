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
        // Tab Bar Rendering
        // =====================================================================

        private void RenderTabs()
        {
            _tabsPanel.Children.Clear();
            var ws = _activeWorkspace;
            if (ws == null) return;

            foreach (var session in ws.Sessions)
            {
                var tab = BuildSessionTab(session, session == ws.ActiveSession);
                _tabsPanel.Children.Add(tab);
            }
        }

        private Border BuildSessionTab(TerminalSession session, bool isActive)
        {
            var tab = new Border
            {
                Background = isActive ? DarkTheme.TermBgBrush : DarkTheme.ChromeBgBrush,
                BorderBrush = DarkTheme.BorderBrush,
                BorderThickness = new Thickness(0, 0, 1, isActive ? 0 : 1),
                MinWidth = 108,
                MaxWidth = 240,
                Height = 36,
                Cursor = Cursors.Hand,
                Tag = session,
                ToolTip = BuildSessionTooltip(session)
            };

            var outer = new Grid();
            outer.RowDefinitions.Add(new RowDefinition { Height = new GridLength(2) });
            outer.RowDefinitions.Add(new RowDefinition { Height = new GridLength(1, GridUnitType.Star) });

            // Top active accent bar
            var accentBar = new Border
            {
                Background = isActive ? DarkTheme.AccentBrush : Brushes.Transparent
            };
            Grid.SetRow(accentBar, 0);
            outer.Children.Add(accentBar);

            var content = new Grid { Margin = new Thickness(10, 0, 6, 0) };
            content.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto }); // Status dot
            content.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) }); // Dir + sub
            content.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto }); // Close btn

            if (session.UnreadSignal != SignalKind.None)
            {
                var dot = new Ellipse
                {
                    Width = 8,
                    Height = 8,
                    Fill = session.UnreadSignal == SignalKind.Approval
                        ? DarkTheme.ApprovalBrush
                        : DarkTheme.DoneBrush,
                    Margin = new Thickness(0, 0, 7, 0),
                    VerticalAlignment = VerticalAlignment.Center
                };
                Grid.SetColumn(dot, 0);
                content.Children.Add(dot);
            }

            var labelPanel = new StackPanel
            {
                Orientation = Orientation.Horizontal,
                VerticalAlignment = VerticalAlignment.Center
            };

            var titleBlock = new TextBlock
            {
                Text = session.TabTitle,
                Foreground = isActive ? DarkTheme.TextPrimaryBrush : DarkTheme.TextSecondaryBrush,
                FontSize = 12.5,
                FontWeight = isActive ? FontWeights.Medium : FontWeights.Normal,
                TextTrimming = TextTrimming.CharacterEllipsis,
                MaxWidth = 130,
                VerticalAlignment = VerticalAlignment.Center
            };
            if (session.Exited)
            {
                titleBlock.TextDecorations = TextDecorations.Strikethrough;
            }
            labelPanel.Children.Add(titleBlock);

            var sub = session.TabSubTitle;
            if (!string.IsNullOrEmpty(sub))
            {
                labelPanel.Children.Add(new TextBlock
                {
                    Text = sub,
                    Foreground = session.IsAgentRunning
                        ? DarkTheme.AccentBrush
                        : (session.Exited ? DarkTheme.DangerBrush : DarkTheme.TextMutedBrush),
                    FontSize = 11.5,
                    Margin = new Thickness(7, 0, 0, 0),
                    TextTrimming = TextTrimming.CharacterEllipsis,
                    MaxWidth = 85,
                    VerticalAlignment = VerticalAlignment.Center
                });
            }

            Grid.SetColumn(labelPanel, 1);
            content.Children.Add(labelPanel);

            var closeBtn = DarkTheme.CreateIconButton("close", "关闭会话 (Ctrl+Shift+W)", 20, 10);
            closeBtn.Margin = new Thickness(6, 0, 0, 0);
            closeBtn.Opacity = isActive ? 0.8 : 0.0;
            closeBtn.Click += (_, e) =>
            {
                e.Handled = true;
                TryCloseSession(session);
            };
            Grid.SetColumn(closeBtn, 2);
            content.Children.Add(closeBtn);

            Grid.SetRow(content, 1);
            outer.Children.Add(content);
            tab.Child = outer;

            tab.MouseEnter += (_, __) =>
            {
                if (!isActive) tab.Background = DarkTheme.HoverBrush;
                closeBtn.Opacity = 1.0;
            };
            tab.MouseLeave += (_, __) =>
            {
                if (!isActive) tab.Background = DarkTheme.ChromeBgBrush;
                closeBtn.Opacity = isActive ? 0.8 : 0.0;
            };

            tab.MouseLeftButtonDown += (_, e) =>
            {
                if (e.Handled) return;
                ActivateSession(session);
            };

            tab.MouseDown += (_, e) =>
            {
                if (e.ChangedButton == MouseButton.Middle)
                {
                    e.Handled = true;
                    TryCloseSession(session);
                }
            };

            tab.MouseRightButtonUp += (_, e) =>
            {
                e.Handled = true;
                OpenTabContextMenu(session, tab);
            };

            return tab;
        }

        private string BuildSessionTooltip(TerminalSession session)
        {
            var sb = new StringBuilder();
            sb.Append(WslPath.Shorten(session.EffectiveCwd, _bridge.Home));
            if (session.Exited)
            {
                sb.Append("\n状态：已退出 (code ").Append(session.ExitCode).Append(")");
            }
            else if (session.Busy && !string.IsNullOrEmpty(session.Fg))
            {
                sb.Append("\n运行中：").Append(session.Fg);
            }
            if (session.UnreadSignal == SignalKind.Approval)
            {
                sb.Append("\n待审批");
                if (!string.IsNullOrWhiteSpace(session.LastSignalMessage))
                {
                    sb.Append("：").Append(session.LastSignalMessage);
                }
            }
            else if (session.UnreadSignal == SignalKind.Done)
            {
                sb.Append("\n已完成");
                if (!string.IsNullOrWhiteSpace(session.LastSignalMessage))
                {
                    sb.Append("：").Append(session.LastSignalMessage);
                }
            }
            return sb.ToString();
        }

        private void OpenTabContextMenu(TerminalSession session, UIElement target)
        {
            var menu = new ContextMenu();
            var ws = session.Workspace;

            var newHere = new MenuItem { Header = "在同目录新建 bash", InputGestureText = "Ctrl+Shift+T" };
            newHere.Click += (_, __) => CreateSession(ws, session.EffectiveCwd, activate: true);
            menu.Items.Add(newHere);

            var copyDir = new MenuItem { Header = "复制当前目录" };
            copyDir.Click += (_, __) => CopyToClipboard(session.EffectiveCwd);
            menu.Items.Add(copyDir);

            var openExp = new MenuItem { Header = "在资源管理器中打开" };
            openExp.Click += (_, __) => OpenInWindowsExplorer(session.EffectiveCwd, isDir: true);
            menu.Items.Add(openExp);

            menu.Items.Add(new Separator());

            var close = new MenuItem { Header = "关闭会话", InputGestureText = "Ctrl+Shift+W" };
            close.Click += (_, __) => TryCloseSession(session);
            menu.Items.Add(close);

            var closeOthers = new MenuItem
            {
                Header = "关闭其他会话",
                IsEnabled = ws.Sessions.Count > 1
            };
            closeOthers.Click += (_, __) =>
            {
                foreach (var other in ws.Sessions.Where(s => s != session).ToList())
                {
                    TryCloseSession(other);
                }
            };
            menu.Items.Add(closeOthers);

            menu.PlacementTarget = target;
            menu.Placement = PlacementMode.MousePoint;
            menu.IsOpen = true;
        }
    }
}
