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
    /// <summary>
    /// 一张提醒卡片（独立的顶层窗口，因为终端是 HwndHost，WPF 元素盖不住它）。
    /// InApp：由主窗口拥有，贴在终端区右上角，随主窗口一起最小化；
    /// Desktop：置顶，贴在屏幕右下角。
    /// 平时不抢焦点（WS_EX_NOACTIVATE），点「回复」时才激活以便输入。
    /// </summary>
    internal sealed partial class AlertCard : Window
    {
        private const int GwlExStyle = -20;
        private const int WsExToolWindow = 0x00000080;
        private const int WsExNoActivate = 0x08000000;

        [DllImport("user32.dll", EntryPoint = "GetWindowLongPtr")]
        private static extern IntPtr GetWindowLongPtr(IntPtr hWnd, int nIndex);

        [DllImport("user32.dll", EntryPoint = "SetWindowLongPtr")]
        private static extern IntPtr SetWindowLongPtr(IntPtr hWnd, int nIndex, IntPtr dwNewLong);

        private static readonly FontFamily MonoFont = new FontFamily("Cascadia Mono, Consolas, Microsoft YaHei UI");
        private static readonly Brush DetailBrush = Frozen(Color.FromRgb(0xCC, 0xCC, 0xD4));
        private static readonly Brush CodeBgBrush = Frozen(Color.FromRgb(0x12, 0x12, 0x16));
        private static readonly Brush CodeFgBrush = Frozen(Color.FromRgb(0xD8, 0xD8, 0xDE));
        private static readonly Brush ButtonBgBrush = Frozen(Color.FromRgb(0x2A, 0x2A, 0x31));
        private static readonly Brush ButtonHoverBgBrush = Frozen(Color.FromRgb(0x34, 0x34, 0x3C));

        private readonly Border _card;
        private readonly Border _accentStripe;
        private readonly Ellipse _statusDot;
        private readonly TextBlock _statusText;
        private readonly TextBlock _locationText;
        private readonly TextBlock _metaText;
        private readonly TextBlock _detailText;
        private readonly Border _codeBorder;
        private readonly TextBlock _codeText;
        private readonly Grid _actionsRow;
        private readonly StackPanel _actionsLeft;
        private readonly Button _jumpButton;
        private readonly Grid _replyRow;
        private readonly TextBox _replyBox;
        private readonly TextBlock _replyPlaceholder;
        private readonly TextBlock _replyHint;

        private DispatcherTimer _autoCloseTimer;
        private bool _isHovered;
        private bool _replyMode;
        private bool _closed;

        public SignalAlert Alert { get; private set; }
        public AlertPlacement Placement { get; }
        public bool IsReplying => _replyMode;

        public event Action<AlertCard, SignalAlert, AlertAction, string> ActionInvoked;
        public event Action<AlertCard, SignalAlert> Dismissed;

        public AlertCard(SignalAlert alert, AlertPlacement placement, Window owner)
        {
            Alert = alert ?? throw new ArgumentNullException(nameof(alert));
            Placement = placement;

            WindowStyle = WindowStyle.None;
            AllowsTransparency = true;
            Background = Brushes.Transparent;
            ResizeMode = ResizeMode.NoResize;
            ShowInTaskbar = false;
            ShowActivated = false;
            Topmost = placement == AlertPlacement.Desktop;
            if (placement == AlertPlacement.InApp && owner != null)
            {
                Owner = owner;
            }
            Width = 392;
            SizeToContent = SizeToContent.Height;
            FontFamily = DarkTheme.UiFont;

            SourceInitialized += (_, __) => SetNoActivate(true);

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

            _accentStripe = new Border { CornerRadius = new CornerRadius(7, 0, 0, 7) };
            Grid.SetColumn(_accentStripe, 0);
            cardGrid.Children.Add(_accentStripe);

            var body = new StackPanel { Margin = new Thickness(12, 9, 10, 10) };

            // Header: [dot] 待审批 · 工作台 / 标签          agent · 09:32 [x]
            var header = new Grid();
            header.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            header.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            header.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            header.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            header.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

            _statusDot = new Ellipse
            {
                Width = 8,
                Height = 8,
                Margin = new Thickness(0, 0, 7, 0),
                VerticalAlignment = VerticalAlignment.Center
            };
            Grid.SetColumn(_statusDot, 0);
            header.Children.Add(_statusDot);

            _statusText = new TextBlock
            {
                FontSize = 12.5,
                FontWeight = FontWeights.SemiBold,
                VerticalAlignment = VerticalAlignment.Center
            };
            Grid.SetColumn(_statusText, 1);
            header.Children.Add(_statusText);

            var sepDot = new TextBlock
            {
                Text = " · ",
                Foreground = DarkTheme.TextMutedBrush,
                FontSize = 12,
                VerticalAlignment = VerticalAlignment.Center
            };
            Grid.SetColumn(sepDot, 2);
            header.Children.Add(sepDot);

            _locationText = new TextBlock
            {
                Foreground = DarkTheme.TextPrimaryBrush,
                FontSize = 12.5,
                FontWeight = FontWeights.SemiBold,
                VerticalAlignment = VerticalAlignment.Center,
                TextTrimming = TextTrimming.CharacterEllipsis
            };
            Grid.SetColumn(_locationText, 3);
            header.Children.Add(_locationText);

            var headerRight = new StackPanel
            {
                Orientation = Orientation.Horizontal,
                VerticalAlignment = VerticalAlignment.Center,
                Margin = new Thickness(8, 0, 0, 0)
            };
            _metaText = new TextBlock
            {
                Foreground = DarkTheme.TextMutedBrush,
                FontSize = 10.5,
                VerticalAlignment = VerticalAlignment.Center,
                Margin = new Thickness(0, 0, 4, 0)
            };
            headerRight.Children.Add(_metaText);

            var closeBtn = DarkTheme.CreateIconButton("close", "关闭提醒（不影响会话）", 20, 10);
            closeBtn.Click += (_, ev) =>
            {
                ev.Handled = true;
                RaiseDismissed();
            };
            headerRight.Children.Add(closeBtn);
            Grid.SetColumn(headerRight, 4);
            header.Children.Add(headerRight);
            body.Children.Add(header);

            _detailText = new TextBlock
            {
                Foreground = DetailBrush,
                FontSize = 12.5,
                LineHeight = 18,
                TextWrapping = TextWrapping.Wrap,
                MaxHeight = 40,
                TextTrimming = TextTrimming.CharacterEllipsis,
                Margin = new Thickness(0, 6, 0, 0)
            };
            body.Children.Add(_detailText);

            _codeText = new TextBlock
            {
                Foreground = CodeFgBrush,
                FontFamily = MonoFont,
                FontSize = 12,
                LineHeight = 17,
                TextWrapping = TextWrapping.Wrap,
                MaxHeight = 52,
                TextTrimming = TextTrimming.CharacterEllipsis
            };
            _codeBorder = new Border
            {
                Background = CodeBgBrush,
                BorderBrush = DarkTheme.BorderBrush,
                BorderThickness = new Thickness(1),
                CornerRadius = new CornerRadius(4),
                Padding = new Thickness(8, 5, 8, 6),
                Margin = new Thickness(0, 6, 0, 0),
                Child = _codeText,
                Visibility = Visibility.Collapsed
            };
            body.Children.Add(_codeBorder);

            // Actions: [允许] [拒绝] [回复]                       [跳转 →]
            _actionsRow = new Grid { Margin = new Thickness(0, 9, 0, 0) };
            _actionsRow.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            _actionsRow.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            _actionsLeft = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center };
            Grid.SetColumn(_actionsLeft, 0);
            _actionsRow.Children.Add(_actionsLeft);
            _jumpButton = CreateCardButton("跳转 →", "切换到该会话", ButtonStyle.Link);
            _jumpButton.Click += (_, ev) => { ev.Handled = true; RaiseAction(AlertAction.Jump, null); };
            Grid.SetColumn(_jumpButton, 1);
            _actionsRow.Children.Add(_jumpButton);
            body.Children.Add(_actionsRow);

            // Reply: [输入框................] [发送]
            _replyRow = new Grid { Margin = new Thickness(0, 8, 0, 0), Visibility = Visibility.Collapsed };
            _replyRow.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            _replyRow.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            _replyRow.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
            _replyRow.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });

            var replyHost = new Grid();
            _replyBox = new TextBox
            {
                Background = DarkTheme.InputBgBrush,
                Foreground = DarkTheme.TextPrimaryBrush,
                CaretBrush = DarkTheme.TextPrimaryBrush,
                SelectionBrush = DarkTheme.AccentBrush,
                BorderBrush = DarkTheme.AccentBrush,
                BorderThickness = new Thickness(1),
                Padding = new Thickness(6, 4, 6, 4),
                FontSize = 12.5,
                AcceptsReturn = false,
                TextWrapping = TextWrapping.Wrap,
                MaxHeight = 80,
                VerticalScrollBarVisibility = ScrollBarVisibility.Auto,
                Cursor = Cursors.IBeam
            };
            _replyPlaceholder = new TextBlock
            {
                Foreground = DarkTheme.TextMutedBrush,
                FontSize = 12.5,
                Margin = new Thickness(9, 5, 6, 4),
                IsHitTestVisible = false
            };
            _replyBox.TextChanged += (_, __) =>
                _replyPlaceholder.Visibility = string.IsNullOrEmpty(_replyBox.Text) ? Visibility.Visible : Visibility.Collapsed;
            _replyBox.PreviewKeyDown += OnReplyKeyDown;
            replyHost.Children.Add(_replyBox);
            replyHost.Children.Add(_replyPlaceholder);
            Grid.SetColumn(replyHost, 0);
            _replyRow.Children.Add(replyHost);

            var sendBtn = CreateCardButton("发送", "发送到终端（Enter）", ButtonStyle.Accent);
            sendBtn.Margin = new Thickness(6, 0, 0, 0);
            sendBtn.VerticalAlignment = VerticalAlignment.Top;
            sendBtn.Click += (_, ev) => { ev.Handled = true; SubmitReply(); };
            Grid.SetColumn(sendBtn, 1);
            _replyRow.Children.Add(sendBtn);

            _replyHint = new TextBlock
            {
                Foreground = DarkTheme.TextMutedBrush,
                FontSize = 10.5,
                Margin = new Thickness(1, 4, 0, 0),
                TextTrimming = TextTrimming.CharacterEllipsis
            };
            Grid.SetRow(_replyHint, 1);
            Grid.SetColumnSpan(_replyHint, 2);
            _replyRow.Children.Add(_replyHint);
            body.Children.Add(_replyRow);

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
                StopTimer();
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
                if (ev.Handled || _replyMode) return;
                if (IsInsideInteractive(ev.OriginalSource as DependencyObject)) return;
                ev.Handled = true;
                RaiseAction(AlertAction.Jump, null);
            };

            ApplyAlertVisuals(alert);
            ScheduleAutoCloseIfNeeded();
        }
    }
}
