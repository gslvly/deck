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
        // Info Polling & Folder Badge Computation
        // =====================================================================

        private async Task PollSessionInfoAsync()
        {
            if (_infoPollInFlight || _closing) return;
            var sids = _sessionsBySid.Keys.ToList();
            if (sids.Count == 0) return;

            _infoPollInFlight = true;
            try
            {
                var infos = await _bridge.InfoAsync(sids);
                if (_closing) return;

                var changed = false;
                foreach (var info in infos)
                {
                    if (!_sessionsBySid.TryGetValue(info.Sid, out var session)) continue;
                    if (!info.Alive) continue;

                    // cwd may not exist yet before 5a; fall back to StartCwd when absent/empty
                    var nextCwd = !string.IsNullOrWhiteSpace(info.Cwd) ? WslPath.Normalize(info.Cwd) : null;
                    if (!string.Equals(session.CurrentCwd, nextCwd, StringComparison.Ordinal))
                    {
                        session.CurrentCwd = nextCwd;
                        changed = true;
                    }

                    if (session.Busy != info.Busy)
                    {
                        session.Busy = info.Busy;
                        changed = true;
                    }

                    var nextFg = info.Busy ? info.Fg : null;
                    if (!string.Equals(session.Fg, nextFg, StringComparison.Ordinal))
                    {
                        session.Fg = nextFg;
                        changed = true;
                    }

                    if (!string.IsNullOrWhiteSpace(info.Shell) && session.Shell != info.Shell)
                    {
                        session.Shell = info.Shell;
                    }
                }

                if (changed)
                {
                    RecomputeAllBadges();
                    RenderSidebar();
                    RenderTabs();
                    UpdateWindowTitle();
                    UpdateStatusCounts();
                }
            }
            catch (Exception ex)
            {
                Log.Error("info poll error", ex);
            }
            finally
            {
                _infoPollInFlight = false;
            }
        }

        private void RecomputeAllBadges()
        {
            foreach (var ws in _workspaces)
            {
                var aliveSessions = ws.Sessions.Where(s => !s.Exited).ToList();
                RecomputeNodeBadge(ws.RootNode, aliveSessions);
            }
            UpdatePendingPill();
        }

        private static void RecomputeNodeBadge(ExplorerNode node, List<TerminalSession> aliveSessions)
        {
            if (node == null) return;
            if (node.IsDir)
            {
                var total = 0;
                var agents = 0;
                var sig = SignalKind.None;

                foreach (var s in aliveSessions)
                {
                    if (!WslPath.IsUnder(s.EffectiveCwd, node.Path)) continue;
                    total++;
                    if (s.IsAgentRunning) agents++;
                    if (s.UnreadSignal == SignalKind.Approval)
                    {
                        sig = SignalKind.Approval;
                    }
                    else if (s.UnreadSignal == SignalKind.Done && sig != SignalKind.Approval)
                    {
                        sig = SignalKind.Done;
                    }
                }

                node.BadgeTotalSessions = total;
                node.BadgeAgentCount = agents;
                node.BadgeCount = agents > 0 ? agents : total;
                node.BadgeSignal = sig;
            }
            else
            {
                node.BadgeTotalSessions = 0;
                node.BadgeAgentCount = 0;
                node.BadgeCount = 0;
                node.BadgeSignal = SignalKind.None;
            }

            foreach (var child in node.Children)
            {
                if (child.IsDir)
                {
                    RecomputeNodeBadge(child, aliveSessions);
                }
            }
        }

        private void JumpToFolderSession(ExplorerNode node)
        {
            if (node == null || !node.IsDir) return;
            var ws = node.Workspace;
            var matches = ws.Sessions
                .Where(s => !s.Exited && WslPath.IsUnder(s.EffectiveCwd, node.Path))
                .ToList();

            if (matches.Count == 0)
            {
                SelectWorkspace(ws);
                return;
            }

            TerminalSession target;
            if (_activeWorkspace == ws && matches.Contains(ws.ActiveSession) && matches.Count > 1)
            {
                var idx = matches.IndexOf(ws.ActiveSession);
                target = matches[(idx + 1) % matches.Count];
            }
            else
            {
                target = matches.FirstOrDefault(s => s.UnreadSignal == SignalKind.Approval)
                         ?? matches.FirstOrDefault(s => s.UnreadSignal == SignalKind.Done)
                         ?? matches.FirstOrDefault(s => s.IsAgentRunning)
                         ?? matches[0];
            }

            ActivateSession(target);
        }
    }
}
