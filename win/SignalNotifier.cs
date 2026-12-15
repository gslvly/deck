using System;
using System.Collections.Generic;
using System.Linq;
using System.Runtime.InteropServices;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Interop;
using System.Windows.Media;
using System.Windows.Media.Effects;
using System.Windows.Shapes;
using System.Windows.Threading;

namespace Deck
{
    internal sealed class SignalAlert
    {
        public static readonly TimeSpan DoneAutoDismissDuration = TimeSpan.FromSeconds(8);

        public int Id { get; set; }
        public TerminalSession Session { get; set; }
        public WorkspaceItem Workspace { get; set; }
        public SignalKind Kind { get; set; }
        public string Source { get; set; }
        public string Title { get; set; }
        public string Message { get; set; }
        public string LocationLabel { get; set; }
        public string AgentLabel { get; set; }
        public DateTime CreatedAt { get; set; }
        public DateTime? ExpiresAt { get; set; }

        public string StatusText => Kind == SignalKind.Approval ? "待审批" : "已完成";

        public string DisplayDetail
        {
            get
            {
                var title = (Title ?? "").Trim();
                var msg = (Message ?? "").Trim();

                if (!string.IsNullOrEmpty(msg))
                {
                    if (!string.IsNullOrEmpty(title) &&
                        !IsGenericTitle(title) &&
                        !msg.StartsWith(title, StringComparison.OrdinalIgnoreCase))
                    {
                        return title + " — " + msg;
                    }
                    return msg;
                }

                if (!string.IsNullOrEmpty(title))
                {
                    return title;
                }

                return Kind == SignalKind.Approval
                    ? "智能体等待你的确认"
                    : "智能体已完成当前任务";
            }
        }

        private static bool IsGenericTitle(string title)
        {
            return string.Equals(title, "Claude Code", StringComparison.OrdinalIgnoreCase) ||
                   string.Equals(title, "Deck", StringComparison.OrdinalIgnoreCase) ||
                   string.Equals(title, "待审批", StringComparison.Ordinal) ||
                   string.Equals(title, "已完成", StringComparison.Ordinal);
        }

        public static SignalAlert Create(int id, TerminalSession session, BridgeSignalEvent ev, SignalKind kind)
        {
            var ws = session.Workspace;
            var wsName = ws?.Name ?? "";
            var tabName = session.TabTitle ?? "";
            string location;
            if (!string.IsNullOrEmpty(wsName) &&
                !string.IsNullOrEmpty(tabName) &&
                !string.Equals(wsName, tabName, StringComparison.Ordinal))
            {
                location = wsName + " / " + tabName;
            }
            else if (!string.IsNullOrEmpty(wsName))
            {
                location = wsName;
            }
            else
            {
                location = tabName;
            }

            var now = DateTime.Now;
            return new SignalAlert
            {
                Id = id,
                Session = session,
                Workspace = ws,
                Kind = kind,
                Source = ev?.Source ?? "",
                Title = ev?.Title ?? "",
                Message = ev?.Message ?? "",
                LocationLabel = location,
                AgentLabel = session.Busy && !string.IsNullOrWhiteSpace(session.Fg) ? session.Fg : "",
                CreatedAt = now,
                ExpiresAt = kind == SignalKind.Done ? now.Add(DoneAutoDismissDuration) : (DateTime?)null
            };
        }
    }

    internal static class TaskbarFlasher
    {
        private const uint FlashwStop = 0;
        private const uint FlashwCaption = 0x00000001;
        private const uint FlashwTray = 0x00000002;
        private const uint FlashwAll = FlashwCaption | FlashwTray;
        private const uint FlashwTimerNoFg = 0x0000000C;
        private const uint GaRootOwner = 3;

        [StructLayout(LayoutKind.Sequential)]
        private struct FLASHWINFO
        {
            public uint cbSize;
            public IntPtr hwnd;
            public uint dwFlags;
            public uint uCount;
            public uint dwTimeout;
        }

        [DllImport("user32.dll")]
        [return: MarshalAs(UnmanagedType.Bool)]
        private static extern bool FlashWindowEx(ref FLASHWINFO pwfi);

        [DllImport("user32.dll")]
        private static extern IntPtr GetForegroundWindow();

        [DllImport("user32.dll")]
        [return: MarshalAs(UnmanagedType.Bool)]
        private static extern bool IsIconic(IntPtr hWnd);

        [DllImport("user32.dll")]
        private static extern IntPtr GetAncestor(IntPtr hwnd, uint gaFlags);

        public static bool IsWindowInForeground(Window window)
        {
            if (window == null || !window.IsVisible || window.WindowState == WindowState.Minimized)
            {
                return false;
            }

            var hwnd = new WindowInteropHelper(window).Handle;
            if (hwnd == IntPtr.Zero || IsIconic(hwnd))
            {
                return false;
            }

            var fg = GetForegroundWindow();
            if (fg == IntPtr.Zero) return false;
            if (fg == hwnd) return true;
            return GetAncestor(fg, GaRootOwner) == hwnd;
        }

        public static bool StartFlash(Window window, SignalKind kind)
        {
            if (window == null) return false;
            var hwnd = new WindowInteropHelper(window).Handle;
            if (hwnd == IntPtr.Zero) return false;

            var info = new FLASHWINFO
            {
                cbSize = (uint)Marshal.SizeOf(typeof(FLASHWINFO)),
                hwnd = hwnd,
                dwFlags = FlashwAll | FlashwTimerNoFg,
                // Approval flashes continuously until foregrounded; Done flashes 5 times and stays highlighted until foregrounded
                uCount = kind == SignalKind.Approval ? 0u : 5u,
                dwTimeout = 0
            };

            return FlashWindowEx(ref info);
        }

        public static void StopFlash(Window window)
        {
            if (window == null) return;
            var hwnd = new WindowInteropHelper(window).Handle;
            if (hwnd == IntPtr.Zero) return;

            var info = new FLASHWINFO
            {
                cbSize = (uint)Marshal.SizeOf(typeof(FLASHWINFO)),
                hwnd = hwnd,
                dwFlags = FlashwStop,
                uCount = 0,
                dwTimeout = 0
            };

            FlashWindowEx(ref info);
        }
    }

    internal sealed class ToastWindow : Window
    {
        private const int GwlExStyle = -20;
        private const int WsExToolWindow = 0x00000080;
        private const int WsExNoActivate = 0x08000000;

        [DllImport("user32.dll", EntryPoint = "GetWindowLongPtr")]
        private static extern IntPtr GetWindowLongPtr(IntPtr hWnd, int nIndex);

        [DllImport("user32.dll", EntryPoint = "SetWindowLongPtr")]
        private static extern IntPtr SetWindowLongPtr(IntPtr hWnd, int nIndex, IntPtr dwNewLong);

        private readonly Border _card;
        private readonly Border _accentStripe;
        private readonly Ellipse _statusDot;
        private readonly TextBlock _statusText;
        private readonly TextBlock _locationText;
        private readonly TextBlock _detailText;
        private readonly TextBlock _hintText;
        private readonly TextBlock _metaText;
        private DispatcherTimer _autoCloseTimer;
        private bool _isHovered;
        private bool _closed;

        public SignalAlert Alert { get; private set; }
        public event Action<ToastWindow, SignalAlert> Clicked;
        public event Action<ToastWindow, SignalAlert> Dismissed;

        public ToastWindow(SignalAlert alert)
        {
            Alert = alert ?? throw new ArgumentNullException(nameof(alert));

            WindowStyle = WindowStyle.None;
            AllowsTransparency = true;
            Background = Brushes.Transparent;
            ResizeMode = ResizeMode.NoResize;
            ShowInTaskbar = false;
            Topmost = true;
            ShowActivated = false;
            Width = 376;
            SizeToContent = SizeToContent.Height;
            FontFamily = DarkTheme.UiFont;

            SourceInitialized += (_, __) => ApplyNoActivateStyle();

            var shadowHost = new Border
            {
                Background = Brushes.Transparent,
                Padding = new Thickness(8, 6, 8, 10)
            };

            _card = new Border
            {
                Background = DarkTheme.ToastBgBrush,
                BorderBrush = DarkTheme.ToastBorderBrush,
                BorderThickness = new Thickness(1),
                CornerRadius = new CornerRadius(8),
                Cursor = Cursors.Hand,
                SnapsToDevicePixels = true,
                Effect = new DropShadowEffect
                {
                    Color = Colors.Black,
                    BlurRadius = 16,
                    ShadowDepth = 4,
                    Direction = 270,
                    Opacity = 0.5
                }
            };

            var cardGrid = new Grid();
            cardGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(4) });
            cardGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });

            _accentStripe = new Border
            {
                CornerRadius = new CornerRadius(7, 0, 0, 7)
            };
            Grid.SetColumn(_accentStripe, 0);
            cardGrid.Children.Add(_accentStripe);

            var body = new Grid
            {
                Margin = new Thickness(12, 10, 10, 10)
            };
            body.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
            body.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
            body.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });

            // Header row: [dot] [status] · [location]      Deck [x]
            var header = new Grid();
            header.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            header.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

            var headerLeft = new Grid();
            headerLeft.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            headerLeft.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            headerLeft.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            headerLeft.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });

            _statusDot = new Ellipse
            {
                Width = 8,
                Height = 8,
                Margin = new Thickness(0, 0, 7, 0),
                VerticalAlignment = VerticalAlignment.Center
            };
            Grid.SetColumn(_statusDot, 0);
            headerLeft.Children.Add(_statusDot);

            _statusText = new TextBlock
            {
                FontSize = 12.5,
                FontWeight = FontWeights.SemiBold,
                VerticalAlignment = VerticalAlignment.Center
            };
            Grid.SetColumn(_statusText, 1);
            headerLeft.Children.Add(_statusText);

            var sepDot = new TextBlock
            {
                Text = " · ",
                Foreground = DarkTheme.TextMutedBrush,
                FontSize = 12,
                VerticalAlignment = VerticalAlignment.Center
            };
            Grid.SetColumn(sepDot, 2);
            headerLeft.Children.Add(sepDot);

            _locationText = new TextBlock
            {
                Foreground = DarkTheme.TextPrimaryBrush,
                FontSize = 12.5,
                FontWeight = FontWeights.SemiBold,
                VerticalAlignment = VerticalAlignment.Center,
                TextTrimming = TextTrimming.CharacterEllipsis
            };
            Grid.SetColumn(_locationText, 3);
            headerLeft.Children.Add(_locationText);

            Grid.SetColumn(headerLeft, 0);
            header.Children.Add(headerLeft);

            var headerRight = new StackPanel
            {
                Orientation = Orientation.Horizontal,
                VerticalAlignment = VerticalAlignment.Center,
                Margin = new Thickness(8, 0, 0, 0)
            };
            headerRight.Children.Add(new TextBlock
            {
                Text = "Deck",
                Foreground = DarkTheme.TextMutedBrush,
                FontSize = 10.5,
                VerticalAlignment = VerticalAlignment.Center,
                Margin = new Thickness(0, 0, 4, 0)
            });

            var closeBtn = DarkTheme.CreateIconButton("close", "关闭提醒", 20, 10);
            closeBtn.Click += (_, ev) =>
            {
                ev.Handled = true;
                RaiseDismissed();
            };
            headerRight.Children.Add(closeBtn);
            Grid.SetColumn(headerRight, 1);
            header.Children.Add(headerRight);

            Grid.SetRow(header, 0);
            body.Children.Add(header);

            // Body detail message
            _detailText = new TextBlock
            {
                Foreground = new SolidColorBrush(Color.FromRgb(0xCC, 0xCC, 0xD4)),
                FontSize = 12.5,
                LineHeight = 18,
                TextWrapping = TextWrapping.Wrap,
                MaxHeight = 40,
                TextTrimming = TextTrimming.CharacterEllipsis,
                Margin = new Thickness(0, 6, 0, 0)
            };
            Grid.SetRow(_detailText, 1);
            body.Children.Add(_detailText);

            // Footer: hint on left, agent/time on right
            var footer = new Grid { Margin = new Thickness(0, 8, 0, 0) };
            footer.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            footer.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

            _hintText = new TextBlock
            {
                FontSize = 11,
                VerticalAlignment = VerticalAlignment.Center,
                TextTrimming = TextTrimming.CharacterEllipsis
            };
            Grid.SetColumn(_hintText, 0);
            footer.Children.Add(_hintText);

            _metaText = new TextBlock
            {
                Foreground = DarkTheme.TextMutedBrush,
                FontSize = 10.5,
                VerticalAlignment = VerticalAlignment.Center,
                Margin = new Thickness(8, 0, 0, 0)
            };
            Grid.SetColumn(_metaText, 1);
            footer.Children.Add(_metaText);

            Grid.SetRow(footer, 2);
            body.Children.Add(footer);

            Grid.SetColumn(body, 1);
            cardGrid.Children.Add(body);
            _card.Child = cardGrid;
            shadowHost.Child = _card;
            Content = shadowHost;

            _card.MouseEnter += (_, __) =>
            {
                _isHovered = true;
                _card.Background = DarkTheme.ToastHoverBgBrush;
                _card.BorderBrush = DarkTheme.ToastHoverBorderBrush;
                _autoCloseTimer?.Stop();
            };
            _card.MouseLeave += (_, __) =>
            {
                _isHovered = false;
                _card.Background = DarkTheme.ToastBgBrush;
                _card.BorderBrush = DarkTheme.ToastBorderBrush;
                ScheduleAutoCloseIfNeeded();
            };
            _card.MouseLeftButtonUp += (_, ev) =>
            {
                if (ev.Handled) return;
                ev.Handled = true;
                RaiseClicked();
            };

            ApplyAlertVisuals(alert);
            ScheduleAutoCloseIfNeeded();
        }

        public void UpdateAlert(SignalAlert alert)
        {
            if (alert == null || _closed) return;
            Alert = alert;
            ApplyAlertVisuals(alert);
            ScheduleAutoCloseIfNeeded();
        }

        public void TriggerClick()
        {
            RaiseClicked();
        }

        public void ForceClose()
        {
            if (_closed) return;
            _closed = true;
            StopTimer();
            try { Close(); } catch { }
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

            _hintText.Text = isApproval ? "需要确认 · 点击跳转到会话" : "点击跳转到会话";
            _hintText.Foreground = isApproval ? DarkTheme.ApprovalHintBrush : DarkTheme.TextSecondaryBrush;

            var timeText = alert.CreatedAt.ToString("HH:mm");
            _metaText.Text = string.IsNullOrEmpty(alert.AgentLabel)
                ? timeText
                : alert.AgentLabel + " · " + timeText;
        }

        private void ScheduleAutoCloseIfNeeded()
        {
            StopTimer();
            if (_closed || _isHovered) return;
            if (Alert.Kind != SignalKind.Done || !Alert.ExpiresAt.HasValue) return;

            var remaining = Alert.ExpiresAt.Value - DateTime.Now;
            if (remaining <= TimeSpan.FromMilliseconds(50))
            {
                RaiseDismissed();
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

        private void RaiseClicked()
        {
            if (_closed) return;
            Clicked?.Invoke(this, Alert);
        }

        private void RaiseDismissed()
        {
            if (_closed) return;
            Dismissed?.Invoke(this, Alert);
        }

        private void ApplyNoActivateStyle()
        {
            try
            {
                var hwnd = new WindowInteropHelper(this).Handle;
                if (hwnd == IntPtr.Zero) return;
                var exStyle = GetWindowLongPtr(hwnd, GwlExStyle).ToInt64();
                exStyle |= WsExToolWindow | WsExNoActivate;
                SetWindowLongPtr(hwnd, GwlExStyle, new IntPtr(exStyle));
            }
            catch (Exception ex)
            {
                Log.Error("Failed to apply WS_EX_NOACTIVATE to ToastWindow", ex);
            }
        }
    }

    internal sealed class NotificationManager : IDisposable
    {
        private sealed class BannerEntry
        {
            public SignalAlert Alert;
            public DispatcherTimer Timer;
        }

        private readonly Window _ownerWindow;
        private readonly StackPanel _bannerHost;
        private readonly Action<SignalAlert> _onAlertClicked;
        private readonly List<BannerEntry> _banners = new List<BannerEntry>();
        private readonly List<ToastWindow> _toasts = new List<ToastWindow>();

        private int _nextAlertId;
        private SignalKind _flashKind = SignalKind.None;
        private bool _disposed;

        public bool IsTaskbarFlashing { get; private set; }
        public int TaskbarFlashTriggers { get; private set; }
        public int ActiveBannerCount => _banners.Count;
        public int ActiveToastCount => _toasts.Count;
        public IReadOnlyList<ToastWindow> ActiveToasts => _toasts;

        public NotificationManager(Window ownerWindow, StackPanel bannerHost, Action<SignalAlert> onAlertClicked)
        {
            _ownerWindow = ownerWindow ?? throw new ArgumentNullException(nameof(ownerWindow));
            _bannerHost = bannerHost ?? throw new ArgumentNullException(nameof(bannerHost));
            _onAlertClicked = onAlertClicked ?? throw new ArgumentNullException(nameof(onAlertClicked));
        }

        public SignalAlert CreateAlert(TerminalSession session, BridgeSignalEvent ev, SignalKind kind)
        {
            return SignalAlert.Create(++_nextAlertId, session, ev, kind);
        }

        public void ShowBanner(SignalAlert alert)
        {
            if (_disposed || alert == null) return;

            RemoveBannerForSessionInternal(alert.Session);

            var entry = new BannerEntry { Alert = alert };
            if (alert.Kind == SignalKind.Done && alert.ExpiresAt.HasValue)
            {
                var remaining = alert.ExpiresAt.Value - DateTime.Now;
                if (remaining <= TimeSpan.FromMilliseconds(50))
                {
                    RenderBanners();
                    return;
                }

                var timer = new DispatcherTimer { Interval = remaining };
                timer.Tick += (_, __) =>
                {
                    timer.Stop();
                    if (_banners.Remove(entry))
                    {
                        Log.Info(string.Format("Banner auto-dismissed: id={0} sid={1} kind={2}",
                            entry.Alert.Id, entry.Alert.Session?.Sid ?? 0, entry.Alert.Kind));
                        RenderBanners();
                    }
                };
                entry.Timer = timer;
                timer.Start();
            }

            // Keep Approval banners ahead of Done banners, newest first within each group
            if (alert.Kind == SignalKind.Approval)
            {
                _banners.Insert(0, entry);
            }
            else
            {
                var firstDoneIdx = _banners.FindIndex(b => b.Alert.Kind != SignalKind.Approval);
                if (firstDoneIdx < 0) _banners.Add(entry);
                else _banners.Insert(firstDoneIdx, entry);
            }

            Log.Info(string.Format("Banner shown: id={0} sid={1} kind={2} location='{3}' detail='{4}' autoDismiss={5}",
                alert.Id, alert.Session?.Sid ?? 0, alert.Kind, alert.LocationLabel, alert.DisplayDetail,
                alert.ExpiresAt.HasValue ? "8s" : "never"));

            RenderBanners();
        }

        public void ShowToast(SignalAlert alert)
        {
            if (_disposed || alert == null) return;

            var existing = _toasts.FirstOrDefault(t => t.Alert.Session == alert.Session);
            if (existing != null)
            {
                existing.UpdateAlert(alert);
                RepositionToasts();
            }
            else
            {
                var toast = new ToastWindow(alert);
                toast.Clicked += OnToastClicked;
                toast.Dismissed += OnToastDismissed;
                toast.SizeChanged += (_, __) => RepositionToasts();

                _toasts.Add(toast);
                PositionOffscreen(toast);
                toast.Show();
                toast.UpdateLayout();
                RepositionToasts();
            }

            StartTaskbarFlash(alert.Kind);

            Log.Info(string.Format("Toast shown: id={0} sid={1} kind={2} location='{3}' detail='{4}' autoDismiss={5} activeToasts={6}",
                alert.Id, alert.Session?.Sid ?? 0, alert.Kind, alert.LocationLabel, alert.DisplayDetail,
                alert.ExpiresAt.HasValue ? "8s" : "never", _toasts.Count));
        }

        public void DismissForSession(TerminalSession session)
        {
            if (_disposed || session == null) return;

            var bannerRemoved = RemoveBannerForSessionInternal(session);
            if (bannerRemoved)
            {
                RenderBanners();
            }

            var toast = _toasts.FirstOrDefault(t => t.Alert.Session == session);
            if (toast != null)
            {
                CloseToastInternal(toast);
                RepositionToasts();
            }
        }

        public void OnMainWindowActivated(TerminalSession activeSession)
        {
            if (_disposed) return;

            StopTaskbarFlash();

            if (activeSession != null)
            {
                DismissForSession(activeSession);
            }

            // Promote any remaining background toasts for OTHER sessions into top banners
            if (_toasts.Count > 0)
            {
                var remaining = _toasts.ToList();
                foreach (var toast in remaining)
                {
                    var alert = toast.Alert;
                    CloseToastInternal(toast);

                    if (alert.Session != null && alert.Session != activeSession && !alert.Session.Exited)
                    {
                        if (alert.Kind == SignalKind.Approval ||
                            (alert.ExpiresAt.HasValue && alert.ExpiresAt.Value > DateTime.Now.AddMilliseconds(200)))
                        {
                            ShowBanner(alert);
                        }
                    }
                }
            }
        }

        public bool ClickTopBanner()
        {
            if (_banners.Count == 0) return false;
            var alert = _banners[0].Alert;
            DismissForSession(alert.Session);
            _onAlertClicked(alert);
            return true;
        }

        public bool ClickTopToast()
        {
            if (_toasts.Count == 0) return false;
            var toast = _toasts[_toasts.Count - 1];
            toast.TriggerClick();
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

            foreach (var entry in _banners)
            {
                entry.Timer?.Stop();
            }
            _banners.Clear();
            _bannerHost.Children.Clear();
            _bannerHost.Visibility = Visibility.Collapsed;

            foreach (var toast in _toasts.ToList())
            {
                toast.Clicked -= OnToastClicked;
                toast.Dismissed -= OnToastDismissed;
                toast.ForceClose();
            }
            _toasts.Clear();
        }

        private void OnToastClicked(ToastWindow toast, SignalAlert alert)
        {
            Log.Info(string.Format("Toast clicked: id={0} sid={1} kind={2}", alert.Id, alert.Session?.Sid ?? 0, alert.Kind));
            CloseToastInternal(toast);
            RepositionToasts();
            StopTaskbarFlash();
            _onAlertClicked(alert);
        }

        private void OnToastDismissed(ToastWindow toast, SignalAlert alert)
        {
            Log.Info(string.Format("Toast dismissed: id={0} sid={1} kind={2}", alert.Id, alert.Session?.Sid ?? 0, alert.Kind));
            CloseToastInternal(toast);
            RepositionToasts();
            if (_toasts.Count == 0)
            {
                StopTaskbarFlash();
            }
        }

        private void CloseToastInternal(ToastWindow toast)
        {
            _toasts.Remove(toast);
            toast.Clicked -= OnToastClicked;
            toast.Dismissed -= OnToastDismissed;
            toast.ForceClose();
        }

        private bool RemoveBannerForSessionInternal(TerminalSession session)
        {
            var removed = false;
            for (var i = _banners.Count - 1; i >= 0; i--)
            {
                if (_banners[i].Alert.Session == session)
                {
                    _banners[i].Timer?.Stop();
                    _banners.RemoveAt(i);
                    removed = true;
                }
            }
            return removed;
        }

        private void RenderBanners()
        {
            _bannerHost.Children.Clear();
            if (_banners.Count == 0)
            {
                _bannerHost.Visibility = Visibility.Collapsed;
                return;
            }

            _bannerHost.Visibility = Visibility.Visible;
            var maxVisible = Math.Min(_banners.Count, 3);
            for (var i = 0; i < maxVisible; i++)
            {
                _bannerHost.Children.Add(BuildBannerElement(_banners[i]));
            }
        }

        private Border BuildBannerElement(BannerEntry entry)
        {
            var alert = entry.Alert;
            var isApproval = alert.Kind == SignalKind.Approval;
            var accentBrush = isApproval ? DarkTheme.ApprovalBrush : DarkTheme.DoneBrush;
            var bgBrush = isApproval ? DarkTheme.ApprovalBannerBgBrush : DarkTheme.DoneBannerBgBrush;
            var hoverBrush = isApproval ? DarkTheme.ApprovalBannerHoverBrush : DarkTheme.DoneBannerHoverBrush;
            var borderBrush = isApproval ? DarkTheme.ApprovalBannerBorderBrush : DarkTheme.DoneBannerBorderBrush;
            var hintBrush = isApproval ? DarkTheme.ApprovalHintBrush : DarkTheme.DoneHintBrush;

            var outer = new Border
            {
                Background = bgBrush,
                BorderBrush = borderBrush,
                BorderThickness = new Thickness(0, 0, 0, 1),
                MinHeight = 36,
                Cursor = Cursors.Hand,
                SnapsToDevicePixels = true
            };

            var rootGrid = new Grid();
            rootGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(3.5) });
            rootGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });

            var leftAccent = new Border { Background = accentBrush };
            Grid.SetColumn(leftAccent, 0);
            rootGrid.Children.Add(leftAccent);

            var content = new Grid { Margin = new Thickness(12, 6, 8, 6) };
            content.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto }); // Dot + status pill
            content.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto }); // Workspace / session
            content.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) }); // Detail
            content.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto }); // Action hint + close

            var statusGroup = new StackPanel
            {
                Orientation = Orientation.Horizontal,
                VerticalAlignment = VerticalAlignment.Center
            };
            statusGroup.Children.Add(new Ellipse
            {
                Width = 8,
                Height = 8,
                Fill = accentBrush,
                Margin = new Thickness(0, 0, 7, 0),
                VerticalAlignment = VerticalAlignment.Center
            });
            statusGroup.Children.Add(new TextBlock
            {
                Text = alert.StatusText,
                Foreground = accentBrush,
                FontSize = 12.5,
                FontWeight = FontWeights.SemiBold,
                VerticalAlignment = VerticalAlignment.Center
            });
            Grid.SetColumn(statusGroup, 0);
            content.Children.Add(statusGroup);

            var locPill = new Border
            {
                Background = new SolidColorBrush(Color.FromArgb(0x28, 0xFF, 0xFF, 0xFF)),
                CornerRadius = new CornerRadius(3),
                Padding = new Thickness(6, 1, 6, 2),
                Margin = new Thickness(10, 0, 10, 0),
                VerticalAlignment = VerticalAlignment.Center,
                Child = new TextBlock
                {
                    Text = string.IsNullOrEmpty(alert.AgentLabel)
                        ? alert.LocationLabel
                        : alert.LocationLabel + " · " + alert.AgentLabel,
                    Foreground = DarkTheme.TextPrimaryBrush,
                    FontSize = 12,
                    FontWeight = FontWeights.Medium,
                    VerticalAlignment = VerticalAlignment.Center
                }
            };
            Grid.SetColumn(locPill, 1);
            content.Children.Add(locPill);

            var detailBlock = new TextBlock
            {
                Text = alert.DisplayDetail,
                Foreground = new SolidColorBrush(Color.FromRgb(0xCC, 0xCC, 0xD4)),
                FontSize = 12.5,
                VerticalAlignment = VerticalAlignment.Center,
                TextTrimming = TextTrimming.CharacterEllipsis
            };
            Grid.SetColumn(detailBlock, 2);
            content.Children.Add(detailBlock);

            var rightGroup = new StackPanel
            {
                Orientation = Orientation.Horizontal,
                VerticalAlignment = VerticalAlignment.Center,
                Margin = new Thickness(12, 0, 0, 0)
            };
            rightGroup.Children.Add(new TextBlock
            {
                Text = "跳转查看 →",
                Foreground = hintBrush,
                FontSize = 12,
                FontWeight = FontWeights.Medium,
                VerticalAlignment = VerticalAlignment.Center,
                Margin = new Thickness(0, 0, 8, 0)
            });

            var closeBtn = DarkTheme.CreateIconButton("close", "关闭横幅", 22, 10);
            closeBtn.Click += (_, ev) =>
            {
                ev.Handled = true;
                entry.Timer?.Stop();
                if (_banners.Remove(entry))
                {
                    Log.Info(string.Format("Banner closed manually: id={0} sid={1}", alert.Id, alert.Session?.Sid ?? 0));
                    RenderBanners();
                }
            };
            rightGroup.Children.Add(closeBtn);
            Grid.SetColumn(rightGroup, 3);
            content.Children.Add(rightGroup);

            Grid.SetColumn(content, 1);
            rootGrid.Children.Add(content);
            outer.Child = rootGrid;

            outer.MouseEnter += (_, __) => outer.Background = hoverBrush;
            outer.MouseLeave += (_, __) => outer.Background = bgBrush;
            outer.MouseLeftButtonUp += (_, ev) =>
            {
                if (ev.Handled) return;
                ev.Handled = true;
                Log.Info(string.Format("Banner clicked: id={0} sid={1} kind={2}", alert.Id, alert.Session?.Sid ?? 0, alert.Kind));
                entry.Timer?.Stop();
                _banners.Remove(entry);
                RenderBanners();
                _onAlertClicked(alert);
            };

            return outer;
        }

        private static void PositionOffscreen(ToastWindow toast)
        {
            var wa = SystemParameters.WorkArea;
            toast.Left = wa.Right - toast.Width - 10;
            toast.Top = wa.Bottom - 120;
        }

        private void RepositionToasts()
        {
            if (_toasts.Count == 0) return;
            var wa = SystemParameters.WorkArea;
            const double rightMargin = 8; // Card already has 8px outer shadow padding -> 16px visual gap
            const double bottomMargin = 6; // Card has 10px bottom shadow padding -> 16px visual gap
            const double stackGap = 2;

            var cursorBottom = wa.Bottom - bottomMargin;
            for (var i = 0; i < _toasts.Count; i++)
            {
                var toast = _toasts[i];
                var w = toast.ActualWidth > 0 ? toast.ActualWidth : toast.Width;
                var h = toast.ActualHeight > 0 ? toast.ActualHeight : 108;

                toast.Left = wa.Right - w - rightMargin;
                toast.Top = Math.Max(wa.Top + 8, cursorBottom - h);
                cursorBottom = toast.Top - stackGap;
            }
        }
    }
}
