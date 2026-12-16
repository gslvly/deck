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
        private ContextMenu OpenExplorerContextMenu(ExplorerNode node, UIElement target, PlacementMode placement = PlacementMode.Bottom)
        {
            var menu = new ContextMenu();

            if (node.IsDir)
            {
                var openBash = new MenuItem { Header = "在此打开 bash" };
                openBash.Click += (_, __) => CreateSession(node.Workspace, node.Path, activate: true);
                menu.Items.Add(openBash);

                // 根节点本身就是工作台，不需要
                if (!node.IsRoot)
                {
                    var openWs = new MenuItem { Header = "在此打开工作台" };
                    openWs.Click += async (_, __) => await OpenFolderAsWorkspaceAsync(node.Path);
                    menu.Items.Add(openWs);
                }
            }
            else
            {
                // 和资源管理器里 Ctrl+C 一样把文件本身放进剪贴板，微信 / QQ / 资源管理器里直接粘贴
                var copyFile = new MenuItem { Header = "复制文件", InputGestureText = "Ctrl+C" };
                copyFile.Click += (_, __) => CopyFilesToClipboard(new[] { node.Path });
                menu.Items.Add(copyFile);
            }

            var activeLive = _activeWorkspace?.ActiveSession;
            var hasLiveTerm = activeLive != null && !activeLive.Exited;
            var insertPath = new MenuItem
            {
                Header = "插入路径到当前终端",
                IsEnabled = hasLiveTerm
            };
            insertPath.Click += (_, __) =>
            {
                if (_activeWorkspace?.ActiveSession != null)
                {
                    InsertPathsIntoSession(_activeWorkspace.ActiveSession, new[] { node.Path });
                }
            };
            menu.Items.Add(insertPath);

            var copyPath = new MenuItem { Header = "复制路径" };
            copyPath.Click += (_, __) => CopyToClipboard(node.Path);
            menu.Items.Add(copyPath);

            var openExplorer = new MenuItem { Header = "在资源管理器中打开" };
            openExplorer.Click += (_, __) => OpenInWindowsExplorer(node.Path, node.IsDir);
            menu.Items.Add(openExplorer);

            if (node.IsDir)
            {
                menu.Items.Add(new Separator());
                var refresh = new MenuItem { Header = "刷新" };
                refresh.Click += async (_, __) =>
                {
                    node.IsExpanded = true;
                    await LoadNodeChildrenAsync(node, preserveExpanded: true);
                };
                menu.Items.Add(refresh);
            }

            if (node.IsRoot)
            {
                menu.Items.Add(new Separator());
                var closeWs = new MenuItem
                {
                    Header = "关闭工作台",
                    Foreground = DarkTheme.DangerBrush
                };
                closeWs.Click += (_, __) => TryCloseWorkspace(node.Workspace);
                menu.Items.Add(closeWs);
            }

            menu.PlacementTarget = target;
            menu.Placement = placement;
            menu.IsOpen = true;
            return menu;
        }
    }
}
