using System;
using System.Collections.Generic;
using System.Linq;
using System.Runtime.InteropServices;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Controls.Primitives;
using System.Windows.Input;
using System.Windows.Interop;
using System.Windows.Media;
using System.Windows.Media.Effects;
using System.Windows.Shapes;
using System.Windows.Threading;

namespace Deck
{
    internal sealed class NotificationManager : IDisposable
    {
        private readonly Window _ownerWindow;
        private readonly Func<Rect?> _getInAppAnchor;
        private readonly Action<SignalAlert, AlertAction, string> _onAction;
        private readonly List<AlertCard> _cards = new List<AlertCard>();

        private int _nextAlertId;
        private SignalKind _flashKind = SignalKind.None;
        private bool _disposed;

        public bool IsTaskbarFlashing { get; private set; }
        public int TaskbarFlashTriggers { get; private set; }
        public int ActiveInAppCount => _cards.Count(c => c.Placement == AlertPlacement.InApp);
        public int ActiveDesktopCount => _cards.Count(c => c.Placement == AlertPlacement.Desktop);
        public IReadOnlyList<AlertCard> ActiveCards => _cards;

        /// <param name="getInAppAnchor">终端区域在屏幕上的矩形（DIP），窗口内卡片贴着它的右上角排列；窗口不可见时返回 null。</param>
        /// <param name="onAction">卡片上的操作（跳转 / 允许 / 拒绝 / 回复），卡片在调用前已关闭。</param>
        public NotificationManager(Window ownerWindow, Func<Rect?> getInAppAnchor, Action<SignalAlert, AlertAction, string> onAction)
        {
            _ownerWindow = ownerWindow ?? throw new ArgumentNullException(nameof(ownerWindow));
            _getInAppAnchor = getInAppAnchor ?? throw new ArgumentNullException(nameof(getInAppAnchor));
            _onAction = onAction ?? throw new ArgumentNullException(nameof(onAction));
        }

        public SignalAlert CreateAlert(TerminalSession session, BridgeSignalEvent ev, SignalKind kind)
        {
            return SignalAlert.Create(++_nextAlertId, session, ev, kind);
        }

        public AlertCard FindCard(TerminalSession session)
        {
            return session == null ? null : _cards.FirstOrDefault(c => c.Alert.Session == session);
        }

        /// <summary>显示（或替换）某个会话的提醒卡片。Desktop 位置同时让任务栏图标闪烁。</summary>
        public void Show(SignalAlert alert, AlertPlacement placement)
        {
            if (_disposed || alert == null) return;

            var existing = FindCard(alert.Session);
            if (existing != null && existing.Placement == placement)
            {
                existing.UpdateAlert(alert);
                Reposition();
            }
            else
            {
                if (existing != null)
                {
                    CloseCardInternal(existing);
                }
                CreateCard(alert, placement);
            }

            if (placement == AlertPlacement.Desktop)
            {
                StartTaskbarFlash(alert.Kind);
            }

            Log.Info(string.Format("Alert shown: id={0} sid={1} kind={2} subtype={3} placement={4} location='{5}' detail='{6}' code='{7}' cards={8}",
                alert.Id, alert.Session?.Sid ?? 0, alert.Kind, alert.Subtype, placement, alert.LocationLabel,
                alert.DisplayDetail, alert.Detail, _cards.Count));
        }

        /// <summary>同一个审批对话框的第二个通知（PermissionRequest + Notification）只补充内容，不重复弹。</summary>
        public void RefreshContent(TerminalSession session, BridgeSignalEvent ev)
        {
            var card = FindCard(session);
            if (card == null || ev == null) return;
            var alert = card.Alert;
            alert.Title = ev.Title ?? alert.Title;
            alert.Message = ev.Message ?? alert.Message;
            alert.Subtype = string.IsNullOrEmpty(ev.Subtype) ? alert.Subtype : ev.Subtype;
            alert.Tool = ev.Tool ?? "";
            alert.Detail = ev.Detail ?? "";
            card.UpdateAlert(alert);
            Reposition();
        }

        public void DismissForSession(TerminalSession session)
        {
            if (_disposed || session == null) return;
            var card = FindCard(session);
            if (card == null) return;
            CloseCardInternal(card);
            Reposition();
            StopFlashIfNoDesktopApproval();
        }

        public void DismissDoneForSession(TerminalSession session)
        {
            var card = FindCard(session);
            if (card != null && card.Alert.Kind == SignalKind.Done)
            {
                DismissForSession(session);
            }
        }

        /// <summary>主窗口回到前台：停止闪烁，正在看的会话的「已完成」直接收起。</summary>
        public void OnMainWindowActivated(TerminalSession activeSession)
        {
            if (_disposed) return;
            StopTaskbarFlash();
            if (activeSession != null)
            {
                DismissDoneForSession(activeSession);
            }
        }

        /// <summary>
        /// 按主窗口当前是否真的在前台摆放卡片：在前台 -> 窗口右上角；最小化 / 切到别的程序 -> 屏幕右下角，免得被挡住。
        /// （不依赖 Activated / Deactivated 事件的先后，最小化和恢复时这些事件会乱序或缺失）
        /// </summary>
        public void SyncPlacement(bool hostInForeground)
        {
            if (_disposed) return;
            MoveAllTo(hostInForeground ? AlertPlacement.InApp : AlertPlacement.Desktop);
        }

        public void Reposition()
        {
            if (_disposed || _cards.Count == 0) return;

            // Approvals first (oldest first: waiting longest), then Done
            var ordered = _cards
                .OrderBy(c => c.Alert.Kind == SignalKind.Approval ? 0 : 1)
                .ThenBy(c => c.Alert.CreatedAt)
                .ToList();

            // Desktop: stack upwards from the bottom-right corner of the work area
            var wa = SystemParameters.WorkArea;
            var cursorBottom = wa.Bottom - 6; // card has 10px bottom shadow padding -> 16px visual gap
            foreach (var card in ordered.Where(c => c.Placement == AlertPlacement.Desktop))
            {
                var w = card.ActualWidth > 0 ? card.ActualWidth : card.Width;
                var h = card.ActualHeight > 0 ? card.ActualHeight : 140;
                card.Left = wa.Right - w - 8;
                card.Top = Math.Max(wa.Top + 8, cursorBottom - h);
                cursorBottom = card.Top - 2;
            }

            // InApp: stack downwards from the top-right corner of the terminal area
            var anchor = _getInAppAnchor();
            if (anchor.HasValue)
            {
                var a = anchor.Value;
                var cursorTop = a.Top + 2; // card has 6px top shadow padding -> 8px visual gap
                foreach (var card in ordered.Where(c => c.Placement == AlertPlacement.InApp))
                {
                    var w = card.ActualWidth > 0 ? card.ActualWidth : card.Width;
                    var h = card.ActualHeight > 0 ? card.ActualHeight : 140;
                    card.Left = a.Right - w - 6;
                    card.Top = cursorTop;
                    cursorTop += h - 8;
                }
            }
        }

        public bool ClickTop(AlertPlacement placement)
        {
            var card = _cards
                .Where(c => c.Placement == placement)
                .OrderBy(c => c.Alert.Kind == SignalKind.Approval ? 0 : 1)
                .ThenBy(c => c.Alert.CreatedAt)
                .FirstOrDefault();
            if (card == null) return false;
            card.TriggerAction(AlertAction.Jump);
            return true;
        }

        /// <summary>自测用：模拟点击某会话卡片上的按钮。</summary>
        public bool InvokeAction(TerminalSession session, AlertAction action, string text = null)
        {
            var card = FindCard(session);
            if (card == null) return false;
            card.TriggerAction(action, text);
            return true;
        }

        public void StartTaskbarFlash(SignalKind kind)
        {
            if (_disposed) return;
            // Don't downgrade an active continuous Approval flash to a finite Done flash
            if (IsTaskbarFlashing && _flashKind == SignalKind.Approval && kind != SignalKind.Approval)
            {
                return;
            }
            var ok = TaskbarFlasher.StartFlash(_ownerWindow, kind);
            IsTaskbarFlashing = true;
            _flashKind = kind;
            TaskbarFlashTriggers++;
            Log.Info(string.Format("Taskbar flash started: kind={0} apiReturned={1} triggers={2}",
                kind, ok, TaskbarFlashTriggers));
        }

        public void StopTaskbarFlash()
        {
            if (!IsTaskbarFlashing) return;
            TaskbarFlasher.StopFlash(_ownerWindow);
            IsTaskbarFlashing = false;
            _flashKind = SignalKind.None;
            Log.Info("Taskbar flash stopped");
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;

            StopTaskbarFlash();
            foreach (var card in _cards.ToList())
            {
                card.ActionInvoked -= OnCardAction;
                card.Dismissed -= OnCardDismissed;
                card.ForceClose();
            }
            _cards.Clear();
        }

        private AlertCard CreateCard(SignalAlert alert, AlertPlacement placement)
        {
            var card = new AlertCard(alert, placement, placement == AlertPlacement.InApp ? _ownerWindow : null);
            card.ActionInvoked += OnCardAction;
            card.Dismissed += OnCardDismissed;
            card.SizeChanged += (_, __) => Reposition();

            _cards.Add(card);
            // Pre-position near the target so the first frame doesn't flash at (0,0)
            card.Left = SystemParameters.WorkArea.Right - card.Width - 8;
            card.Top = placement == AlertPlacement.Desktop
                ? SystemParameters.WorkArea.Bottom - 150
                : (_getInAppAnchor()?.Top ?? SystemParameters.WorkArea.Top);
            Reposition();
            card.Show();
            card.UpdateLayout();
            Reposition();
            return card;
        }

        private void MoveAllTo(AlertPlacement placement)
        {
            var toMove = _cards.Where(c => c.Placement != placement && !c.IsReplying).ToList();
            if (toMove.Count == 0) return;
            foreach (var card in toMove)
            {
                var alert = card.Alert;
                CloseCardInternal(card);
                if (alert.Session == null || alert.Session.Exited) continue;
                if (alert.Kind == SignalKind.Done &&
                    (!alert.ExpiresAt.HasValue || alert.ExpiresAt.Value <= DateTime.Now.AddMilliseconds(200)))
                {
                    continue;
                }
                CreateCard(alert, placement);
            }
            Reposition();
            Log.Info(string.Format("Alerts moved to {0}: count={1}", placement, toMove.Count));
        }

        private void OnCardAction(AlertCard card, SignalAlert alert, AlertAction action, string text)
        {
            Log.Info(string.Format("Alert action: id={0} sid={1} kind={2} action={3} placement={4} textChars={5}",
                alert.Id, alert.Session?.Sid ?? 0, alert.Kind, action, card.Placement, text?.Length ?? 0));
            CloseCardInternal(card);
            Reposition();
            if (action == AlertAction.Jump)
            {
                StopTaskbarFlash();
            }
            else
            {
                StopFlashIfNoDesktopApproval();
            }
            _onAction(alert, action, text);
        }

        private void OnCardDismissed(AlertCard card, SignalAlert alert)
        {
            Log.Info(string.Format("Alert dismissed: id={0} sid={1} kind={2} placement={3}",
                alert.Id, alert.Session?.Sid ?? 0, alert.Kind, card.Placement));
            CloseCardInternal(card);
            Reposition();
            StopFlashIfNoDesktopApproval();
        }

        private void StopFlashIfNoDesktopApproval()
        {
            if (!IsTaskbarFlashing) return;
            if (!_cards.Any(c => c.Placement == AlertPlacement.Desktop && c.Alert.Kind == SignalKind.Approval))
            {
                StopTaskbarFlash();
            }
        }

        private void CloseCardInternal(AlertCard card)
        {
            _cards.Remove(card);
            card.ActionInvoked -= OnCardAction;
            card.Dismissed -= OnCardDismissed;
            card.ForceClose();
        }
    }
}
