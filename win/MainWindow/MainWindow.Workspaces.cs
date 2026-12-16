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
        // Workspace & Explorer Tree Management
        // =====================================================================

        private async Task<string> AddWorkspaceAsync(string rawPath, bool activate = true, bool recordRecent = true)
        {
            if (string.IsNullOrWhiteSpace(rawPath)) return "请输入路径";

            // 资源管理器右键传来的是 \\wsl.localhost\发行版\... 或 C:\...
            var wslInput = WslPath.FromExternalPath(rawPath, _bridge.Distro, out var pathErr);
            if (wslInput == null) return pathErr;

            StatResult stat;
            try
            {
                stat = await _bridge.StatAsync(wslInput);
            }
            catch (Exception ex)
            {
                return "检查路径失败：" + ex.Message;
            }

            if (!stat.Exists) return "目录不存在：" + rawPath;
            if (!stat.IsDir) return "不是文件夹：" + rawPath;

            var normPath = WslPath.Normalize(stat.Path);
            var existing = _workspaces.FirstOrDefault(w => string.Equals(w.RootPath, normPath, StringComparison.Ordinal));
            if (existing != null)
            {
                existing.RootNode.IsExpanded = true;
                if (activate) SelectWorkspace(existing);
                RenderSidebar();
                if (!existing.RootNode.IsLoaded)
                {
                    await LoadNodeChildrenAsync(existing.RootNode);
                }
                if (recordRecent) RecordRecentAndSyncJumpList(normPath);
                PersistOpenWorkspaces();
                return null;
            }

            var ws = new WorkspaceItem
            {
                Id = ++_nextWorkspaceId,
                RootPath = normPath,
                Name = WslPath.BaseName(normPath)
            };

            var rootNode = new ExplorerNode
            {
                Workspace = ws,
                Path = normPath,
                Name = ws.Name,
                IsRoot = true,
                IsDir = true,
                Depth = 0,
                IsExpanded = true
            };
            ws.RootNode = rootNode;
            ws.NodesByPath[normPath] = rootNode;
            _workspaceWatches[ws] = new HashSet<string>(StringComparer.Ordinal);
            _workspaces.Add(ws);

            if (activate || _activeWorkspace == null)
            {
                _activeWorkspace = ws;
                _selectedNode = rootNode;
            }

            // New workspace automatically opens one root session (DESIGN.md)
            CreateSession(ws, ws.RootPath, activate: _activeWorkspace == ws);

            RenderSidebar();
            RenderTabs();
            UpdateWindowTitle();
            UpdateStatusCounts();

            if (recordRecent) RecordRecentAndSyncJumpList(normPath);
            PersistOpenWorkspaces();

            await LoadNodeChildrenAsync(rootNode);
            return null;
        }

        /// <summary>资源树里文件夹右键「在此打开工作台」：已有同路径工作台就切过去，没有就新建。</summary>
        private async Task OpenFolderAsWorkspaceAsync(string path)
        {
            var err = await AddWorkspaceAsync(path, activate: true, recordRecent: true);
            if (err != null)
            {
                Log.Error("Open folder as workspace failed " + path + ": " + err);
                ShowAddWorkspaceError(err);
            }
        }

        private void SelectWorkspace(WorkspaceItem ws, bool focusTerminal = true)
        {
            if (ws == null)
            {
                _activeWorkspace = null;
                SyncVisibleTerminal();
                RenderSidebar();
                RenderTabs();
                UpdateWindowTitle();
                PersistOpenWorkspaces();
                return;
            }

            if (_activeWorkspace == ws)
            {
                SyncVisibleTerminal();
                return;
            }

            _activeWorkspace = ws;
            if (_selectedNode == null || _selectedNode.Workspace != ws)
            {
                _selectedNode = ws.RootNode;
            }
            if (ws.ActiveSession == null && ws.Sessions.Count > 0)
            {
                ws.ActiveSession = ws.Sessions[0];
            }

            if (ws.ActiveSession != null)
            {
                MarkSessionViewed(ws.ActiveSession);
            }

            SyncVisibleTerminal();
            RenderSidebar();
            RenderTabs();
            UpdateWindowTitle();
            PersistOpenWorkspaces();
            if (focusTerminal) FocusActiveTerminal();
        }

        private void TryCloseWorkspace(WorkspaceItem ws, bool force = false)
        {
            if (ws == null || !_workspaces.Contains(ws)) return;

            var busySessions = ws.Sessions.Where(s => s.Busy && !s.Exited).ToList();
            if (!force && busySessions.Count > 0)
            {
                var names = string.Join("、", busySessions.Select(s => string.IsNullOrEmpty(s.Fg) ? "程序" : s.Fg).Distinct());
                var msg = string.Format("工作台 \"{0}\" 中有 {1} 个会话正在运行（{2}），关闭将终止所有会话，确定继续吗？",
                    ws.Name, busySessions.Count, names);
                if (!DarkTheme.ShowConfirm(this, "关闭工作台", msg, "关闭工作台", isDanger: true))
                {
                    return;
                }
            }

            // Close all sessions in workspace
            foreach (var session in ws.Sessions.ToList())
            {
                CloseSessionInternal(session);
            }

            // Unwatch all watched directories for this workspace
            if (_workspaceWatches.TryGetValue(ws, out var watchedDirs))
            {
                foreach (var dir in watchedDirs.ToList())
                {
                    UnwatchForWorkspace(ws, dir);
                }
                _workspaceWatches.Remove(ws);
            }

            var idx = _workspaces.IndexOf(ws);
            _workspaces.RemoveAt(idx);

            if (_selectedNode?.Workspace == ws)
            {
                _selectedNode = null;
            }

            if (_activeWorkspace == ws)
            {
                WorkspaceItem next = null;
                if (_workspaces.Count > 0)
                {
                    next = _workspaces[Math.Min(idx, _workspaces.Count - 1)];
                }
                _activeWorkspace = next;
                if (next != null && _selectedNode == null)
                {
                    _selectedNode = next.RootNode;
                }
            }

            SyncVisibleTerminal();
            RenderSidebar();
            RenderTabs();
            UpdateWindowTitle();
            UpdateStatusCounts();
            PersistOpenWorkspaces();
            if (_addWorkspaceBar.Visibility == Visibility.Visible)
            {
                RefreshAddWorkspaceList();
            }
            FocusActiveTerminal();
        }

        private async Task ToggleNodeAsync(ExplorerNode node)
        {
            if (node == null || !node.IsDir) return;

            node.IsExpanded = !node.IsExpanded;
            if (node.IsExpanded)
            {
                RenderSidebar();
                if (!node.IsLoaded && !node.IsLoading)
                {
                    await LoadNodeChildrenAsync(node);
                }
                else
                {
                    WatchForWorkspace(node.Workspace, node.Path);
                }
            }
            else
            {
                UnwatchSubtree(node.Workspace, node);
                RenderSidebar();
            }
        }

        private async Task LoadNodeChildrenAsync(ExplorerNode node, bool preserveExpanded = true)
        {
            if (node == null || !node.IsDir) return;
            if (!_workspaces.Contains(node.Workspace)) return;

            node.IsLoading = true;
            node.Error = null;
            RenderSidebar();

            try
            {
                var res = await _bridge.ListDirAsync(node.Path, _showHidden);
                if (!_workspaces.Contains(node.Workspace)) return;

                var oldByPath = new Dictionary<string, ExplorerNode>(StringComparer.Ordinal);
                foreach (var existing in node.Children)
                {
                    oldByPath[existing.Path] = existing;
                }

                var newChildren = new List<ExplorerNode>(res.Entries.Count);
                var newPaths = new HashSet<string>(StringComparer.Ordinal);

                foreach (var entry in res.Entries)
                {
                    var childPath = WslPath.Join(node.Path, entry.Name);
                    newPaths.Add(childPath);

                    if (preserveExpanded && oldByPath.TryGetValue(childPath, out var reuse) && reuse.IsDir == entry.IsDir)
                    {
                        reuse.Name = entry.Name;
                        reuse.IsLink = entry.IsLink;
                        reuse.IsHidden = entry.IsHidden;
                        reuse.Depth = node.Depth + 1;
                        newChildren.Add(reuse);
                    }
                    else
                    {
                        var child = new ExplorerNode
                        {
                            Workspace = node.Workspace,
                            Path = childPath,
                            Name = entry.Name,
                            IsRoot = false,
                            IsDir = entry.IsDir,
                            IsLink = entry.IsLink,
                            IsHidden = entry.IsHidden,
                            Depth = node.Depth + 1
                        };
                        node.Workspace.NodesByPath[childPath] = child;
                        newChildren.Add(child);
                    }
                }

                // Clean up removed nodes and their watches
                foreach (var kv in oldByPath)
                {
                    if (!newPaths.Contains(kv.Key))
                    {
                        DropNodeSubtree(node.Workspace, kv.Value);
                    }
                }

                node.Children.Clear();
                node.Children.AddRange(newChildren);
                node.IsLoaded = true;
                node.IsLoading = false;
                node.Error = null;

                if (node.IsExpanded)
                {
                    WatchForWorkspace(node.Workspace, node.Path);
                }

                RecomputeAllBadges();
                RenderSidebar();
            }
            catch (Exception ex)
            {
                if (!_workspaces.Contains(node.Workspace)) return;
                node.IsLoading = false;
                node.Error = ex.Message;
                RenderSidebar();
            }
        }

        private async Task RefreshAllExpandedNodesAsync()
        {
            var targets = new List<ExplorerNode>();
            foreach (var ws in _workspaces)
            {
                CollectExpandedDirs(ws.RootNode, targets);
            }
            foreach (var dir in targets)
            {
                await LoadNodeChildrenAsync(dir, preserveExpanded: true);
            }
        }

        private static void CollectExpandedDirs(ExplorerNode node, List<ExplorerNode> outList)
        {
            if (node == null || !node.IsDir || !node.IsExpanded) return;
            outList.Add(node);
            foreach (var child in node.Children)
            {
                if (child.IsDir && child.IsExpanded)
                {
                    CollectExpandedDirs(child, outList);
                }
            }
        }

        private void DropNodeSubtree(WorkspaceItem ws, ExplorerNode node)
        {
            foreach (var child in node.Children)
            {
                DropNodeSubtree(ws, child);
            }
            if (node.IsDir)
            {
                UnwatchForWorkspace(ws, node.Path);
            }
            ws.NodesByPath.Remove(node.Path);
            if (_selectedNode == node) _selectedNode = null;
        }

        private void UnwatchSubtree(WorkspaceItem ws, ExplorerNode node)
        {
            if (node.IsDir)
            {
                UnwatchForWorkspace(ws, node.Path);
            }
            foreach (var child in node.Children)
            {
                if (child.IsDir)
                {
                    UnwatchSubtree(ws, child);
                }
            }
        }

        private void WatchForWorkspace(WorkspaceItem ws, string dir)
        {
            var norm = WslPath.Normalize(dir);
            if (!_workspaceWatches.TryGetValue(ws, out var set))
            {
                set = new HashSet<string>(StringComparer.Ordinal);
                _workspaceWatches[ws] = set;
            }
            if (!set.Add(norm)) return;

            _watchRefCounts.TryGetValue(norm, out var count);
            _watchRefCounts[norm] = count + 1;
            if (count == 0)
            {
                _ = _bridge.WatchAsync(norm).ContinueWith(t =>
                {
                    if (t.IsFaulted) Log.Error("watch failed for " + norm, t.Exception);
                });
            }
        }

        private void UnwatchForWorkspace(WorkspaceItem ws, string dir)
        {
            var norm = WslPath.Normalize(dir);
            if (!_workspaceWatches.TryGetValue(ws, out var set) || !set.Remove(norm)) return;

            if (_watchRefCounts.TryGetValue(norm, out var count))
            {
                if (count <= 1)
                {
                    _watchRefCounts.Remove(norm);
                    _ = _bridge.UnwatchAsync(norm).ContinueWith(_ => { });
                }
                else
                {
                    _watchRefCounts[norm] = count - 1;
                }
            }
        }

        private void OnBridgeFsChanged(string path)
        {
            var norm = WslPath.Normalize(path);
            Dispatcher.BeginInvoke(new Action(async () =>
            {
                if (_closing) return;
                ReloadPreviewIfInDir(norm);
                foreach (var ws in _workspaces.ToList())
                {
                    if (ws.NodesByPath.TryGetValue(norm, out var node) && node.IsDir && node.IsExpanded && !node.IsLoading)
                    {
                        await LoadNodeChildrenAsync(node, preserveExpanded: true);
                    }
                }
            }));
        }
    }
}
