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
    internal sealed partial class AlertCard
    {
        public void UpdateAlert(SignalAlert alert)
        {
            if (alert == null || _closed) return;
            var kindChanged = alert.Kind != Alert.Kind || alert.CanReply != Alert.CanReply;
            Alert = alert;
            if (kindChanged && _replyMode)
            {
                ExitReplyMode();
            }
            ApplyAlertVisuals(alert);
            ScheduleAutoCloseIfNeeded();
        }

        /// <summary>供自测与键盘快捷方式调用。</summary>
        public void TriggerAction(AlertAction action, string text = null)
        {
            RaiseAction(action, text);
        }

        public void ForceClose()
        {
            if (_closed) return;
            _closed = true;
            StopTimer();
            try { Close(); } catch { }
        }

        private enum ButtonStyle
        {
            Approve,
            Neutral,
            Accent,
            Link
        }

        private static Brush Frozen(Color c)
        {
            var b = new SolidColorBrush(c);
            b.Freeze();
            return b;
        }

        private static Button CreateCardButton(string text, string tooltip, ButtonStyle style)
        {
            Brush bg, hoverBg, fg, border;
            switch (style)
            {
                case ButtonStyle.Approve:
                    bg = DarkTheme.ApprovalBrush;
                    hoverBg = Frozen(Color.FromRgb(0xF0, 0xB4, 0x2A));
                    fg = DarkTheme.ApprovalTextBrush;
                    border = DarkTheme.ApprovalBrush;
                    break;
                case ButtonStyle.Accent:
                    bg = DarkTheme.AccentBrush;
                    hoverBg = Frozen(Color.FromRgb(0x63, 0x9C, 0xFF));
                    fg = Brushes.White;
                    border = DarkTheme.AccentBrush;
                    break;
                case ButtonStyle.Link:
                    bg = Brushes.Transparent;
                    hoverBg = DarkTheme.HoverBrush;
                    fg = DarkTheme.TextSecondaryBrush;
                    border = Brushes.Transparent;
                    break;
                default:
                    bg = ButtonBgBrush;
                    hoverBg = ButtonHoverBgBrush;
                    fg = DarkTheme.TextPrimaryBrush;
                    border = DarkTheme.BorderStrongBrush;
                    break;
            }

            var btn = new Button
            {
                Content = text,
                ToolTip = tooltip,
                Height = 26,
                MinWidth = style == ButtonStyle.Link ? 0 : 52,
                Cursor = Cursors.Hand,
                Focusable = false,
                Foreground = fg,
                FontFamily = DarkTheme.UiFont,
                FontSize = 12,
                FontWeight = style == ButtonStyle.Approve ? FontWeights.SemiBold : FontWeights.Normal,
                Margin = new Thickness(0, 0, 6, 0)
            };

            var template = new ControlTemplate(typeof(Button));
            var bd = new FrameworkElementFactory(typeof(Border), "Bd");
            bd.SetValue(Border.BackgroundProperty, bg);
            bd.SetValue(Border.BorderBrushProperty, border);
            bd.SetValue(Border.BorderThicknessProperty, new Thickness(1));
            bd.SetValue(Border.CornerRadiusProperty, new CornerRadius(4));
            var cp = new FrameworkElementFactory(typeof(ContentPresenter));
            cp.SetValue(ContentPresenter.HorizontalAlignmentProperty, HorizontalAlignment.Center);
            cp.SetValue(ContentPresenter.VerticalAlignmentProperty, VerticalAlignment.Center);
            cp.SetValue(ContentPresenter.MarginProperty, new Thickness(10, 0, 10, 1));
            bd.AppendChild(cp);
            template.VisualTree = bd;

            var hover = new Trigger { Property = UIElement.IsMouseOverProperty, Value = true };
            hover.Setters.Add(new Setter(Border.BackgroundProperty, hoverBg, "Bd"));
            template.Triggers.Add(hover);

            btn.Template = template;
            return btn;
        }

        private bool IsInsideInteractive(DependencyObject source)
        {
            var d = source;
            while (d != null && d != _card)
            {
                if (d is ButtonBase || d is TextBoxBase || d == _replyRow) return true;
                d = d is Visual || d is System.Windows.Media.Media3D.Visual3D
                    ? VisualTreeHelper.GetParent(d)
                    : LogicalTreeHelper.GetParent(d);
            }
            return false;
        }

        private void ApplyAlertVisuals(SignalAlert alert)
        {
            var isApproval = alert.Kind == SignalKind.Approval;
            var statusBrush = isApproval ? DarkTheme.ApprovalBrush : DarkTheme.DoneBrush;

            _accentStripe.Background = statusBrush;
            _statusDot.Fill = statusBrush;
            _statusText.Text = alert.StatusText;
            _statusText.Foreground = statusBrush;
            _locationText.Text = alert.LocationLabel;
            _detailText.Text = alert.DisplayDetail;

            var detail = (alert.Detail ?? "").Trim();
            _codeText.Text = detail;
            _codeBorder.Visibility = string.IsNullOrEmpty(detail) ? Visibility.Collapsed : Visibility.Visible;

            var timeText = alert.CreatedAt.ToString("HH:mm");
            _metaText.Text = string.IsNullOrEmpty(alert.AgentLabel)
                ? timeText
                : alert.AgentLabel + " · " + timeText;

            _actionsLeft.Children.Clear();
            if (alert.CanApprove)
            {
                var approve = CreateCardButton("允许", "相当于在终端里选 1. Yes", ButtonStyle.Approve);
                approve.Click += (_, ev) => { ev.Handled = true; RaiseAction(AlertAction.Approve, null); };
                _actionsLeft.Children.Add(approve);

                var deny = CreateCardButton("拒绝", "相当于在终端里按 Esc", ButtonStyle.Neutral);
                deny.Click += (_, ev) => { ev.Handled = true; RaiseAction(AlertAction.Deny, null); };
                _actionsLeft.Children.Add(deny);
            }
            if (alert.CanReply)
            {
                var reply = CreateCardButton("回复…",
                    alert.CanApprove ? "拒绝这一步，并告诉 Claude 应该怎么做" : "在该会话里继续输入一条消息",
                    ButtonStyle.Neutral);
                reply.Click += (_, ev) => { ev.Handled = true; EnterReplyMode(); };
                _actionsLeft.Children.Add(reply);
            }
            if (!alert.CanApprove && isApproval)
            {
                _actionsLeft.Children.Add(new TextBlock
                {
                    Text = alert.IsElicitation ? "需要在终端里选择" : "需要在终端里确认",
                    Foreground = DarkTheme.ApprovalHintBrush,
                    FontSize = 11.5,
                    VerticalAlignment = VerticalAlignment.Center
                });
            }

            _replyPlaceholder.Text = alert.CanApprove ? "告诉 Claude 应该怎么做…" : "继续对话…";
            _replyHint.Text = alert.CanApprove
                ? "Enter 发送（会先拒绝当前这一步）· Esc 取消"
                : "Enter 发送 · Esc 取消";
        }

        private void EnterReplyMode()
        {
            if (_closed || !Alert.CanReply) return;
            _replyMode = true;
            StopTimer();
            _replyRow.Visibility = Visibility.Visible;
            SetNoActivate(false);
            try { Activate(); } catch { }
            Dispatcher.BeginInvoke(DispatcherPriority.Input, new Action(() =>
            {
                if (_closed) return;
                _replyBox.Focus();
                Keyboard.Focus(_replyBox);
            }));
        }

        private void ExitReplyMode()
        {
            _replyMode = false;
            _replyBox.Text = "";
            _replyRow.Visibility = Visibility.Collapsed;
            SetNoActivate(true);
            ScheduleAutoCloseIfNeeded();
        }

        private void OnReplyKeyDown(object sender, KeyEventArgs e)
        {
            if (e.Key == Key.Enter && (Keyboard.Modifiers & ModifierKeys.Shift) == 0)
            {
                e.Handled = true;
                SubmitReply();
            }
            else if (e.Key == Key.Escape)
            {
                e.Handled = true;
                ExitReplyMode();
            }
        }

        private void SubmitReply()
        {
            var text = (_replyBox.Text ?? "").Trim();
            if (text.Length == 0)
            {
                _replyBox.Focus();
                return;
            }
            RaiseAction(AlertAction.Reply, text);
        }

        private void ScheduleAutoCloseIfNeeded()
        {
            StopTimer();
            if (_closed || _isHovered || _replyMode) return;
            if (Alert.Kind != SignalKind.Done || !Alert.ExpiresAt.HasValue) return;

            var remaining = Alert.ExpiresAt.Value - DateTime.Now;
            if (remaining <= TimeSpan.FromMilliseconds(50))
            {
                // Let the constructor / caller finish before raising
                Dispatcher.BeginInvoke(new Action(RaiseDismissed));
                return;
            }

            _autoCloseTimer = new DispatcherTimer { Interval = remaining };
            _autoCloseTimer.Tick += (_, __) =>
            {
                StopTimer();
                RaiseDismissed();
            };
            _autoCloseTimer.Start();
        }

        private void StopTimer()
        {
            if (_autoCloseTimer != null)
            {
                _autoCloseTimer.Stop();
                _autoCloseTimer = null;
            }
        }

        private void RaiseAction(AlertAction action, string text)
        {
            if (_closed) return;
            ActionInvoked?.Invoke(this, Alert, action, text);
        }

        private void RaiseDismissed()
        {
            if (_closed) return;
            Dismissed?.Invoke(this, Alert);
        }

        private void SetNoActivate(bool noActivate)
        {
            try
            {
                var hwnd = new WindowInteropHelper(this).Handle;
                if (hwnd == IntPtr.Zero) return;
                var exStyle = GetWindowLongPtr(hwnd, GwlExStyle).ToInt64();
                exStyle |= WsExToolWindow;
                if (noActivate) exStyle |= WsExNoActivate;
                else exStyle &= ~(long)WsExNoActivate;
                SetWindowLongPtr(hwnd, GwlExStyle, new IntPtr(exStyle));
            }
            catch (Exception ex)
            {
                Log.Error("Failed to update WS_EX_NOACTIVATE on AlertCard", ex);
            }
        }
    }
}
