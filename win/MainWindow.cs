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
    internal sealed class MainWindow : Window
    {
        private const int WmKeyDown = 0x0100;
        private const int WmSysKeyDown = 0x0104;
        private const int WmMouseWheel = 0x020A;
        private const int VkTab = 0x09;
        private const int VkReturn = 0x0D;
        private const int VkShift = 0x10;
        private const int VkControl = 0x11;
        private const int VkMenu = 0x12;
        private const int VkPrior = 0x21;
        private const int VkNext = 0x22;
        private const int Vk0 = 0x30;
        private const int Vk1 = 0x31;
        private const int Vk9 = 0x39;
        private const int VkB = 0x42;
        private const int VkC = 0x43;
        private const int VkO = 0x4F;
        private const int VkT = 0x54;
        private const int VkV = 0x56;
        private const int VkW = 0x57;
        private const int VkNumpad0 = 0x60;
        private const int VkAdd = 0x6B;
        private const int VkSubtract = 0x6D;
        private const int VkOemPlus = 0xBB;
        private const int VkOemMinus = 0xBD;
        private const int SwRestore = 9;

        [StructLayout(LayoutKind.Sequential)]
        private struct WINRECT
        {
            public int Left, Top, Right, Bottom;
        }

        [DllImport("user32.dll")]
        private static extern short GetKeyState(int nVirtKey);

        [DllImport("user32.dll")]
        [return: MarshalAs(UnmanagedType.Bool)]
        private static extern bool IsChild(IntPtr hWndParent, IntPtr hWnd);

        [DllImport("user32.dll")]
        [return: MarshalAs(UnmanagedType.Bool)]
        private static extern bool GetWindowRect(IntPtr hWnd, out WINRECT lpRect);

        [DllImport("user32.dll")]
        private static extern bool ShowWindow(IntPtr hWnd, int nCmdShow);

        [DllImport("user32.dll")]
        private static extern bool SetForegroundWindow(IntPtr hWnd);

        [DllImport("user32.dll")]
        private static extern bool BringWindowToTop(IntPtr hWnd);

        [DllImport("user32.dll")]
        private static extern IntPtr GetForegroundWindow();

        [DllImport("user32.dll")]
        private static extern uint GetWindowThreadProcessId(IntPtr hWnd, out uint processId);

        [DllImport("kernel32.dll")]
        private static extern uint GetCurrentThreadId();

        [DllImport("user32.dll")]
        private static extern bool AttachThreadInput(uint idAttach, uint idAttachTo, bool fAttach);

        [DllImport("user32.dll", SetLastError = true)]
        private static extern void SwitchToThisWindow(IntPtr hWnd, bool fAltTab);

        private readonly DeckConfig _config;
        private readonly StateStore _stateStore;
        private readonly SingleInstance _singleInstance;
        private readonly BridgeClient _bridge;
        private readonly List<WorkspaceItem> _workspaces = new List<WorkspaceItem>();
        private readonly Dictionary<int, TerminalSession> _sessionsBySid = new Dictionary<int, TerminalSession>();
        private readonly Dictionary<string, int> _watchRefCounts = new Dictionary<string, int>(StringComparer.Ordinal);
        private readonly Dictionary<WorkspaceItem, HashSet<string>> _workspaceWatches = new Dictionary<WorkspaceItem, HashSet<string>>();
        private readonly Dictionary<ExplorerNode, Border> _nodeRows = new Dictionary<ExplorerNode, Border>();
        private readonly TaskCompletionSource<bool> _startupReadyTcs =
            new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);

        private readonly DispatcherTimer _infoTimer;
        private bool _infoPollInFlight;
        private bool _showHidden;
        private int _nextWorkspaceId;
        private int _nextSessionId;
        private bool _closing;
        private bool _suppressPersist;

        private WorkspaceItem _activeWorkspace;
        private ExplorerNode _selectedNode;

        // Drag-and-drop state (workspace reorder & path drop into terminal)
        private ExplorerNode _dragSourceNode;
        private Point _dragStartPoint;

        // Window bounds, sidebar, and terminal font size state
        private short _terminalFontSize = TerminalThemes.DefaultFontSize;
        private double _sidebarWidth = 264;
        private bool _sidebarVisible = true;
        private bool _restoreMaximized;
        private bool _wasMaximizedBeforeMinimize;
        private Rect _lastNormalBounds = Rect.Empty;
        private DispatcherTimer _fontBadgeTimer;

        // UI controls
        private ColumnDefinition _sidebarColumn;
        private ColumnDefinition _splitterColumn;
        private UIElement _sidebarElement;
        private GridSplitter _splitterElement;
        private StackPanel _sidebarStack;
        private Border _addWorkspaceBar;
        private TextBox _addWorkspaceInput;
        private TextBlock _addWorkspacePlaceholder;
        private TextBlock _addWorkspaceError;
        private TextBlock _addWorkspaceSectionTitle;
        private TextBlock _addWorkspaceSectionHint;
        private ScrollViewer _addWorkspaceListScroll;
        private StackPanel _addWorkspaceListPanel;
        private Button _btnToggleHidden;
        private Ellipse _statusDot;
        private TextBlock _statusLabel;
        private TextBlock _statusSessions;

        // Add-workspace recents & completion state
        private List<RecentWorkspace> _filteredRecents = new List<RecentWorkspace>();
        private int _recentSelectedIndex = -1;
        private List<string> _completionItems = new List<string>();
        private int _completionSelectedIndex = -1;
        private int _completionSeq;
        private bool _updatingAddInput;

        private ScrollViewer _tabScrollViewer;
        private StackPanel _tabsPanel;
        private Border _fontSizeBadge;
        private TextBlock _fontSizeBadgeText;
        private Border _terminalHostBorder;
        private Grid _terminalHost;
        private Grid _emptyOverlay;
        private TextBlock _emptyTitle;
        private TextBlock _emptyHint;
        private Button _emptyActionBtn;
        private StackPanel _bannerHost;
        private NotificationManager _notifications;

        // Self-test state
        private readonly Dictionary<int, StringBuilder> _selfTestOutputs = new Dictionary<int, StringBuilder>();
        private TaskCompletionSource<SingleInstanceMessage> _selfTestPipeTcs;
        private TaskCompletionSource<BridgeSignalEvent> _selfTestSignalTcs;
        private bool _lastJumpListOk;
        private int _lastDropTargetHr = -1;

        public MainWindow(DeckConfig config, StateStore stateStore, SingleInstance singleInstance)
        {
            _config = config;
            _stateStore = stateStore;
            _singleInstance = singleInstance;
            Title = "Deck";
            MinWidth = 640;
            MinHeight = 400;
            Background = DarkTheme.TermBgBrush;
            Foreground = DarkTheme.TextPrimaryBrush;
            FontFamily = DarkTheme.UiFont;
            FontSize = 13;

            if (_stateStore?.State != null)
            {
                _terminalFontSize = _stateStore.State.FontSize;
                _sidebarWidth = _stateStore.State.SidebarWidth;
                _sidebarVisible = _stateStore.State.SidebarVisible;
            }

            TryApplyWindowIcon();
            RestoreWindowPlacement();

            _bridge = new BridgeClient(config);
            _bridge.FsChanged += OnBridgeFsChanged;
            _bridge.SignalReceived += OnBridgeSignalReceived;
            _bridge.BridgeExited += OnBridgeExited;

            _infoTimer = new DispatcherTimer { Interval = TimeSpan.FromMilliseconds(1500) };
            _infoTimer.Tick += async (_, __) => await PollSessionInfoAsync();

            _fontBadgeTimer = new DispatcherTimer { Interval = TimeSpan.FromMilliseconds(1600) };
            _fontBadgeTimer.Tick += (_, __) =>
            {
                _fontBadgeTimer.Stop();
                if (_fontSizeBadge != null) _fontSizeBadge.Visibility = Visibility.Collapsed;
            };

            BuildLayout();
            ApplySidebarVisibility(persist: false);
            _notifications = new NotificationManager(this, _bannerHost, OnNotificationClicked);

            SourceInitialized += (_, __) =>
            {
                DarkTheme.EnableDarkTitleBar(this);
                if (_restoreMaximized)
                {
                    _restoreMaximized = false;
                    WindowState = WindowState.Maximized;
                }
            };
            LocationChanged += (_, __) => TrackNormalWindowBounds();
            SizeChanged += (_, __) => TrackNormalWindowBounds();
            StateChanged += (_, __) =>
            {
                if (WindowState != WindowState.Minimized)
                {
                    _wasMaximizedBeforeMinimize = WindowState == WindowState.Maximized;
                }
                TrackNormalWindowBounds();
            };
            PreviewMouseLeftButtonUp += (_, __) => _dragSourceNode = null;
            Closing += (_, __) => PersistWindowState();
            Loaded += OnLoaded;
            Activated += OnWindowActivated;
            Closed += OnClosed;
        }

        private void BuildLayout()
        {
            var outer = new Grid { Background = DarkTheme.TermBgBrush };
            outer.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
            outer.RowDefinitions.Add(new RowDefinition { Height = new GridLength(1, GridUnitType.Star) });

            _bannerHost = new StackPanel
            {
                Orientation = Orientation.Vertical,
                Visibility = Visibility.Collapsed
            };
            Grid.SetRow(_bannerHost, 0);
            outer.Children.Add(_bannerHost);

            var root = new Grid { Background = DarkTheme.TermBgBrush };
            _sidebarColumn = new ColumnDefinition
            {
                Width = new GridLength(_sidebarWidth),
                MinWidth = 180,
                MaxWidth = 540
            };
            _splitterColumn = new ColumnDefinition { Width = new GridLength(3) };
            root.ColumnDefinitions.Add(_sidebarColumn);
            root.ColumnDefinitions.Add(_splitterColumn);
            root.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });

            _sidebarElement = BuildSidebar();
            Grid.SetColumn(_sidebarElement, 0);
            root.Children.Add(_sidebarElement);

            _splitterElement = BuildSplitter();
            Grid.SetColumn(_splitterElement, 1);
            root.Children.Add(_splitterElement);

            var mainPane = BuildSessionArea();
            Grid.SetColumn(mainPane, 2);
            root.Children.Add(mainPane);

            Grid.SetRow(root, 1);
            outer.Children.Add(root);

            Content = outer;
        }

        private void TryApplyWindowIcon()
        {
            try
            {
                var uri = new Uri("pack://application:,,,/assets/icon.ico", UriKind.Absolute);
                var frame = BitmapFrame.Create(uri);
                frame.Freeze();
                Icon = frame;
                return;
            }
            catch (Exception ex)
            {
                Log.Error("Failed to load packed window icon", ex);
            }

            try
            {
                var file = System.IO.Path.Combine(AppDomain.CurrentDomain.BaseDirectory, "assets", "icon.ico");
                if (File.Exists(file))
                {
                    var frame = BitmapFrame.Create(new Uri(file, UriKind.Absolute));
                    frame.Freeze();
                    Icon = frame;
                }
            }
            catch (Exception ex)
            {
                Log.Error("Failed to load fallback file icon", ex);
            }
        }

        private void RestoreWindowPlacement()
        {
            const double defaultWidth = 1220;
            const double defaultHeight = 760;

            Width = defaultWidth;
            Height = defaultHeight;
            WindowStartupLocation = WindowStartupLocation.CenterScreen;

            var saved = _stateStore?.State?.Window;
            if (saved == null || !saved.HasBounds) return;

            var w = Math.Max(MinWidth, saved.Width);
            var h = Math.Max(MinHeight, saved.Height);

            if (IsBoundsVisibleOnScreen(saved.Left, saved.Top, w, h))
            {
                WindowStartupLocation = WindowStartupLocation.Manual;
                Left = saved.Left;
                Top = saved.Top;
                Width = w;
                Height = h;
                _lastNormalBounds = new Rect(Left, Top, Width, Height);
                _restoreMaximized = saved.Maximized;
                Log.Info(string.Format("Restored window placement: left={0} top={1} width={2} height={3} maximized={4}",
                    Left, Top, Width, Height, _restoreMaximized));
            }
            else
            {
                var work = SystemParameters.WorkArea;
                Width = Math.Min(w, Math.Max(MinWidth, work.Width));
                Height = Math.Min(h, Math.Max(MinHeight, work.Height));
                _restoreMaximized = saved.Maximized;
                Log.Info(string.Format("Saved window placement off-screen ({0},{1},{2}x{3}), centered with size {4}x{5}",
                    saved.Left, saved.Top, w, h, Width, Height));
            }
        }

        private static bool IsBoundsVisibleOnScreen(double left, double top, double width, double height)
        {
            if (double.IsNaN(left) || double.IsInfinity(left) ||
                double.IsNaN(top) || double.IsInfinity(top) ||
                double.IsNaN(width) || double.IsInfinity(width) ||
                double.IsNaN(height) || double.IsInfinity(height))
            {
                return false;
            }

            var vLeft = SystemParameters.VirtualScreenLeft;
            var vTop = SystemParameters.VirtualScreenTop;
            var vRight = vLeft + SystemParameters.VirtualScreenWidth;
            var vBottom = vTop + SystemParameters.VirtualScreenHeight;

            if (vRight <= vLeft || vBottom <= vTop) return false;

            var interW = Math.Min(left + width, vRight) - Math.Max(left, vLeft);
            var interH = Math.Min(top + height, vBottom) - Math.Max(top, vTop);

            // Title bar must remain reachable and at least a meaningful chunk of the window visible
            return interW >= 120 && interH >= 60 && top >= vTop - 16 && top <= vBottom - 40;
        }

        private void TrackNormalWindowBounds()
        {
            if (!IsLoaded || WindowState != WindowState.Normal) return;
            if (double.IsNaN(Left) || double.IsNaN(Top)) return;
            var w = ActualWidth > 0 ? ActualWidth : Width;
            var h = ActualHeight > 0 ? ActualHeight : Height;
            if (w >= MinWidth && h >= MinHeight)
            {
                _lastNormalBounds = new Rect(Left, Top, w, h);
            }
        }

        private void PersistWindowState()
        {
            if (_stateStore == null) return;

            Rect bounds;
            if (WindowState == WindowState.Normal)
            {
                var w = ActualWidth >= MinWidth ? ActualWidth : Width;
                var h = ActualHeight >= MinHeight ? ActualHeight : Height;
                bounds = (!double.IsNaN(Left) && !double.IsNaN(Top) && w >= MinWidth && h >= MinHeight)
                    ? new Rect(Left, Top, w, h)
                    : _lastNormalBounds;
            }
            else if (RestoreBounds != Rect.Empty && RestoreBounds.Width >= MinWidth && RestoreBounds.Height >= MinHeight)
            {
                bounds = RestoreBounds;
            }
            else
            {
                bounds = _lastNormalBounds;
            }

            var isMaximized = WindowState == WindowState.Maximized ||
                              (WindowState == WindowState.Minimized && _wasMaximizedBeforeMinimize);

            if (bounds != Rect.Empty && bounds.Width >= MinWidth && bounds.Height >= MinHeight)
            {
                _stateStore.SetWindowBounds(bounds.Left, bounds.Top, bounds.Width, bounds.Height, isMaximized);
            }

            if (_sidebarVisible && _sidebarColumn != null && _sidebarColumn.ActualWidth >= 180)
            {
                _sidebarWidth = _sidebarColumn.ActualWidth;
            }
            _stateStore.SetSidebarState(_sidebarWidth, _sidebarVisible);
        }

        private void ToggleSidebar(bool? forceVisible = null)
        {
            var next = forceVisible.HasValue ? forceVisible.Value : !_sidebarVisible;
            if (next == _sidebarVisible) return;
            if (!next && _sidebarColumn != null && _sidebarColumn.ActualWidth >= 180)
            {
                _sidebarWidth = _sidebarColumn.ActualWidth;
            }
            _sidebarVisible = next;
            ApplySidebarVisibility(persist: true);
        }

        private void ApplySidebarVisibility(bool persist)
        {
            if (_sidebarColumn == null || _splitterColumn == null || _sidebarElement == null || _splitterElement == null)
            {
                return;
            }

            if (_sidebarVisible)
            {
                _sidebarColumn.MinWidth = 180;
                _sidebarColumn.MaxWidth = 540;
                _sidebarColumn.Width = new GridLength(Math.Max(180, Math.Min(540, _sidebarWidth)));
                _splitterColumn.Width = new GridLength(3);
                _sidebarElement.Visibility = Visibility.Visible;
                _splitterElement.Visibility = Visibility.Visible;
            }
            else
            {
                _sidebarColumn.MinWidth = 0;
                _sidebarColumn.MaxWidth = double.PositiveInfinity;
                _sidebarColumn.Width = new GridLength(0);
                _splitterColumn.Width = new GridLength(0);
                _sidebarElement.Visibility = Visibility.Collapsed;
                _splitterElement.Visibility = Visibility.Collapsed;
            }

            if (persist)
            {
                _stateStore?.SetSidebarState(_sidebarWidth, _sidebarVisible);
            }
        }

        private UIElement BuildSidebar()
        {
            var sidebar = new Grid { Background = DarkTheme.SidebarBgBrush };
            sidebar.RowDefinitions.Add(new RowDefinition { Height = new GridLength(36) });
            sidebar.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
            sidebar.RowDefinitions.Add(new RowDefinition { Height = new GridLength(1, GridUnitType.Star) });
            sidebar.RowDefinitions.Add(new RowDefinition { Height = new GridLength(24) });

            // Top bar: "+ 添加工作台" + small tool icons
            var header = new Border
            {
                Background = DarkTheme.ChromeBgBrush,
                BorderBrush = DarkTheme.BorderBrush,
                BorderThickness = new Thickness(0, 0, 0, 1),
                Padding = new Thickness(8, 0, 6, 0)
            };
            var headerGrid = new Grid();
            headerGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            headerGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

            var addBtn = CreateAddWorkspaceButton();
            Grid.SetColumn(addBtn, 0);
            headerGrid.Children.Add(addBtn);

            var tools = new StackPanel
            {
                Orientation = Orientation.Horizontal,
                VerticalAlignment = VerticalAlignment.Center
            };
            _btnToggleHidden = DarkTheme.CreateIconButton("eye", "显示/隐藏点文件");
            _btnToggleHidden.Click += async (_, __) =>
            {
                _showHidden = !_showHidden;
                UpdateHiddenToggleVisual();
                await RefreshAllExpandedNodesAsync();
            };
            var btnRefresh = DarkTheme.CreateIconButton("refresh", "刷新工作台目录");
            btnRefresh.Margin = new Thickness(2, 0, 0, 0);
            btnRefresh.Click += async (_, __) => await RefreshAllExpandedNodesAsync();

            tools.Children.Add(_btnToggleHidden);
            tools.Children.Add(btnRefresh);
            Grid.SetColumn(tools, 1);
            headerGrid.Children.Add(tools);
            header.Child = headerGrid;
            Grid.SetRow(header, 0);
            sidebar.Children.Add(header);

            // Inline add-workspace bar (collapsible)
            _addWorkspaceBar = BuildAddWorkspaceBar();
            Grid.SetRow(_addWorkspaceBar, 1);
            sidebar.Children.Add(_addWorkspaceBar);

            // Scrollable multi-workspace tree
            _sidebarStack = new StackPanel
            {
                Margin = new Thickness(0, 4, 0, 12)
            };
            var treeScroll = new ScrollViewer
            {
                Content = _sidebarStack,
                VerticalScrollBarVisibility = ScrollBarVisibility.Auto,
                HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled,
                Background = DarkTheme.SidebarBgBrush,
                Focusable = false
            };
            Grid.SetRow(treeScroll, 2);
            sidebar.Children.Add(treeScroll);

            // Bottom subtle status bar
            var statusBorder = new Border
            {
                Background = DarkTheme.ChromeBgBrush,
                BorderBrush = DarkTheme.BorderBrush,
                BorderThickness = new Thickness(0, 1, 0, 0),
                Padding = new Thickness(10, 0, 10, 0)
            };
            var statusGrid = new Grid();
            statusGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            statusGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

            var leftStatus = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center };
            _statusDot = new Ellipse
            {
                Width = 7,
                Height = 7,
                Fill = DarkTheme.ApprovalBrush,
                Margin = new Thickness(0, 0, 6, 0),
                VerticalAlignment = VerticalAlignment.Center
            };
            _statusLabel = new TextBlock
            {
                Text = "正在连接 WSL…",
                Foreground = DarkTheme.TextSecondaryBrush,
                FontSize = 11.5,
                VerticalAlignment = VerticalAlignment.Center,
                TextTrimming = TextTrimming.CharacterEllipsis
            };
            leftStatus.Children.Add(_statusDot);
            leftStatus.Children.Add(_statusLabel);
            Grid.SetColumn(leftStatus, 0);
            statusGrid.Children.Add(leftStatus);

            _statusSessions = new TextBlock
            {
                Text = "",
                Foreground = DarkTheme.TextMutedBrush,
                FontSize = 11.5,
                VerticalAlignment = VerticalAlignment.Center
            };
            Grid.SetColumn(_statusSessions, 1);
            statusGrid.Children.Add(_statusSessions);

            statusBorder.Child = statusGrid;
            Grid.SetRow(statusBorder, 3);
            sidebar.Children.Add(statusBorder);

            return sidebar;
        }

        private Button CreateAddWorkspaceButton()
        {
            var btn = new Button
            {
                Height = 26,
                HorizontalAlignment = HorizontalAlignment.Left,
                VerticalAlignment = VerticalAlignment.Center,
                Cursor = Cursors.Hand,
                Focusable = false,
                ToolTip = "添加一个新的 WSL 工作台文件夹"
            };

            var content = new StackPanel
            {
                Orientation = Orientation.Horizontal,
                VerticalAlignment = VerticalAlignment.Center
            };
            var icon = DarkTheme.CreateIcon("plus", 12, DarkTheme.TextPrimaryBrush);
            icon.Margin = new Thickness(0, 0, 6, 0);
            content.Children.Add(icon);
            content.Children.Add(new TextBlock
            {
                Text = "添加工作台",
                Foreground = DarkTheme.TextPrimaryBrush,
                FontSize = 12.5,
                FontWeight = FontWeights.Medium,
                VerticalAlignment = VerticalAlignment.Center
            });

            var template = new ControlTemplate(typeof(Button));
            var bd = new FrameworkElementFactory(typeof(Border), "Bd");
            bd.SetValue(Border.BackgroundProperty, Brushes.Transparent);
            bd.SetValue(Border.CornerRadiusProperty, new CornerRadius(4));
            bd.SetValue(Border.PaddingProperty, new Thickness(6, 0, 8, 0));
            var cp = new FrameworkElementFactory(typeof(ContentPresenter));
            cp.SetValue(ContentPresenter.VerticalAlignmentProperty, VerticalAlignment.Center);
            bd.AppendChild(cp);
            template.VisualTree = bd;

            var hover = new Trigger { Property = UIElement.IsMouseOverProperty, Value = true };
            hover.Setters.Add(new Setter(Border.BackgroundProperty, DarkTheme.HoverBrush, "Bd"));
            template.Triggers.Add(hover);

            btn.Template = template;
            btn.Content = content;
            btn.Click += (_, __) => ToggleAddWorkspaceBar();
            return btn;
        }

        private Border BuildAddWorkspaceBar()
        {
            var border = new Border
            {
                Background = DarkTheme.ElevatedBgBrush,
                BorderBrush = DarkTheme.BorderStrongBrush,
                BorderThickness = new Thickness(0, 0, 0, 1),
                Padding = new Thickness(8, 8, 8, 8),
                Visibility = Visibility.Collapsed
            };

            var stack = new StackPanel();

            // Search / path input row
            var inputRow = new Grid();
            inputRow.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            inputRow.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

            var inputBoxGrid = new Grid();
            _addWorkspaceInput = new TextBox
            {
                Background = DarkTheme.InputBgBrush,
                Foreground = DarkTheme.TextPrimaryBrush,
                CaretBrush = DarkTheme.TextPrimaryBrush,
                SelectionBrush = DarkTheme.AccentBrush,
                BorderBrush = DarkTheme.BorderStrongBrush,
                BorderThickness = new Thickness(1),
                Padding = new Thickness(7, 5, 7, 5),
                FontFamily = new FontFamily("Consolas, Segoe UI, Microsoft YaHei UI"),
                FontSize = 12.5
            };
            _addWorkspaceInput.GotFocus += (_, __) => _addWorkspaceInput.BorderBrush = DarkTheme.AccentBrush;
            _addWorkspaceInput.LostFocus += (_, __) => _addWorkspaceInput.BorderBrush = DarkTheme.BorderStrongBrush;
            _addWorkspaceInput.TextChanged += OnAddWorkspaceInputTextChanged;
            _addWorkspaceInput.PreviewKeyDown += OnAddWorkspaceInputPreviewKeyDown;

            _addWorkspacePlaceholder = new TextBlock
            {
                Text = "搜索最近工作台，或输入 ~/ / 路径…",
                Foreground = DarkTheme.TextMutedBrush,
                FontSize = 12,
                Margin = new Thickness(9, 0, 6, 0),
                VerticalAlignment = VerticalAlignment.Center,
                IsHitTestVisible = false,
                TextTrimming = TextTrimming.CharacterEllipsis
            };

            inputBoxGrid.Children.Add(_addWorkspaceInput);
            inputBoxGrid.Children.Add(_addWorkspacePlaceholder);
            Grid.SetColumn(inputBoxGrid, 0);
            inputRow.Children.Add(inputBoxGrid);

            var closeBarBtn = DarkTheme.CreateIconButton("close", "关闭 (Esc)", 24, 11);
            closeBarBtn.Margin = new Thickness(4, 0, 0, 0);
            closeBarBtn.Click += (_, __) => HideAddWorkspaceBar();
            Grid.SetColumn(closeBarBtn, 1);
            inputRow.Children.Add(closeBarBtn);

            stack.Children.Add(inputRow);

            _addWorkspaceError = new TextBlock
            {
                Foreground = DarkTheme.DangerBrush,
                FontSize = 11.5,
                Margin = new Thickness(2, 5, 0, 0),
                TextWrapping = TextWrapping.Wrap,
                Visibility = Visibility.Collapsed
            };
            stack.Children.Add(_addWorkspaceError);

            // Section header (Recent workspaces / Path completion)
            var secHeader = new Grid { Margin = new Thickness(2, 8, 2, 4) };
            secHeader.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            secHeader.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

            _addWorkspaceSectionTitle = new TextBlock
            {
                Text = "最近工作台",
                Foreground = DarkTheme.TextSecondaryBrush,
                FontSize = 11,
                FontWeight = FontWeights.Medium,
                VerticalAlignment = VerticalAlignment.Center
            };
            Grid.SetColumn(_addWorkspaceSectionTitle, 0);
            secHeader.Children.Add(_addWorkspaceSectionTitle);

            _addWorkspaceSectionHint = new TextBlock
            {
                Text = "↑↓ 选择 · Enter 打开",
                Foreground = DarkTheme.TextMutedBrush,
                FontSize = 10.5,
                VerticalAlignment = VerticalAlignment.Center
            };
            Grid.SetColumn(_addWorkspaceSectionHint, 1);
            secHeader.Children.Add(_addWorkspaceSectionHint);
            stack.Children.Add(secHeader);

            _addWorkspaceListPanel = new StackPanel();
            _addWorkspaceListScroll = new ScrollViewer
            {
                Content = _addWorkspaceListPanel,
                MaxHeight = 230,
                VerticalScrollBarVisibility = ScrollBarVisibility.Auto,
                HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled,
                Background = Brushes.Transparent,
                Focusable = false
            };
            stack.Children.Add(_addWorkspaceListScroll);

            border.Child = stack;
            return border;
        }

        private GridSplitter BuildSplitter()
        {
            var splitter = new GridSplitter
            {
                Width = 3,
                HorizontalAlignment = HorizontalAlignment.Stretch,
                VerticalAlignment = VerticalAlignment.Stretch,
                ResizeBehavior = GridResizeBehavior.PreviousAndNext,
                ResizeDirection = GridResizeDirection.Columns,
                Background = DarkTheme.BorderBrush,
                Focusable = false,
                Cursor = Cursors.SizeWE
            };
            splitter.MouseEnter += (_, __) => splitter.Background = DarkTheme.AccentBrush;
            splitter.MouseLeave += (_, __) => splitter.Background = DarkTheme.BorderBrush;
            splitter.DragCompleted += (_, __) =>
            {
                if (_sidebarVisible && _sidebarColumn != null && _sidebarColumn.ActualWidth >= 180)
                {
                    _sidebarWidth = _sidebarColumn.ActualWidth;
                    _stateStore?.SetSidebarState(_sidebarWidth, _sidebarVisible);
                }
            };
            return splitter;
        }

        private UIElement BuildSessionArea()
        {
            var panel = new Grid { Background = DarkTheme.TermBgBrush };
            panel.RowDefinitions.Add(new RowDefinition { Height = new GridLength(36) });
            panel.RowDefinitions.Add(new RowDefinition { Height = new GridLength(1, GridUnitType.Star) });

            // Top tab bar
            var tabBarBorder = new Border
            {
                Background = DarkTheme.ChromeBgBrush,
                BorderBrush = DarkTheme.BorderBrush,
                BorderThickness = new Thickness(0, 0, 0, 1)
            };

            var tabBarGrid = new Grid();
            tabBarGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            tabBarGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            tabBarGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

            _tabsPanel = new StackPanel
            {
                Orientation = Orientation.Horizontal,
                VerticalAlignment = VerticalAlignment.Stretch
            };

            _tabScrollViewer = new ScrollViewer
            {
                Content = _tabsPanel,
                HorizontalScrollBarVisibility = ScrollBarVisibility.Hidden,
                VerticalScrollBarVisibility = ScrollBarVisibility.Disabled,
                Background = Brushes.Transparent,
                Margin = new Thickness(0, 0, 0, -1),
                Focusable = false
            };
            _tabScrollViewer.PreviewMouseWheel += (_, e) =>
            {
                if (e.Delta != 0)
                {
                    _tabScrollViewer.ScrollToHorizontalOffset(_tabScrollViewer.HorizontalOffset - e.Delta * 0.5);
                    e.Handled = true;
                }
            };
            Grid.SetColumn(_tabScrollViewer, 0);
            tabBarGrid.Children.Add(_tabScrollViewer);

            _fontSizeBadgeText = new TextBlock
            {
                Text = "",
                Foreground = DarkTheme.TextSecondaryBrush,
                FontSize = 11.5,
                VerticalAlignment = VerticalAlignment.Center
            };
            _fontSizeBadge = new Border
            {
                Background = DarkTheme.ElevatedBgBrush,
                BorderBrush = DarkTheme.BorderStrongBrush,
                BorderThickness = new Thickness(1),
                CornerRadius = new CornerRadius(4),
                Padding = new Thickness(7, 2, 7, 2),
                Margin = new Thickness(4, 0, 2, 0),
                VerticalAlignment = VerticalAlignment.Center,
                Cursor = Cursors.Hand,
                ToolTip = "点击恢复默认字号 (Ctrl+0)",
                Visibility = Visibility.Collapsed,
                Child = _fontSizeBadgeText
            };
            _fontSizeBadge.MouseLeftButtonDown += (_, ev) =>
            {
                ev.Handled = true;
                SetTerminalFontSize(TerminalThemes.DefaultFontSize);
                FocusActiveTerminal();
            };
            Grid.SetColumn(_fontSizeBadge, 1);
            tabBarGrid.Children.Add(_fontSizeBadge);

            var newTabBtn = DarkTheme.CreateIconButton("plus", "在当前工作台新建 bash (Ctrl+Shift+T)", 26, 13);
            newTabBtn.Margin = new Thickness(4, 0, 6, 0);
            newTabBtn.Click += (_, __) =>
            {
                if (_activeWorkspace != null)
                {
                    CreateSession(_activeWorkspace, _activeWorkspace.RootPath, activate: true);
                }
                else
                {
                    ToggleAddWorkspaceBar(forceShow: true);
                }
            };
            Grid.SetColumn(newTabBtn, 2);
            tabBarGrid.Children.Add(newTabBtn);

            tabBarBorder.Child = tabBarGrid;
            Grid.SetRow(tabBarBorder, 0);
            panel.Children.Add(tabBarBorder);

            // Terminal host + empty state overlay + drop highlight border
            _terminalHost = new Grid
            {
                Background = DarkTheme.TermBgBrush,
                AllowDrop = true
            };
            _terminalHost.DragEnter += OnTerminalHostDragOver;
            _terminalHost.DragOver += OnTerminalHostDragOver;
            _terminalHost.DragLeave += (_, __) => SetTerminalDropHighlight(false);
            _terminalHost.Drop += OnTerminalHostDrop;

            _emptyOverlay = BuildEmptyOverlay();
            _terminalHost.Children.Add(_emptyOverlay);

            _terminalHostBorder = new Border
            {
                Background = DarkTheme.TermBgBrush,
                BorderBrush = Brushes.Transparent,
                BorderThickness = new Thickness(2),
                Child = _terminalHost
            };

            Grid.SetRow(_terminalHostBorder, 1);
            panel.Children.Add(_terminalHostBorder);

            return panel;
        }

        private Grid BuildEmptyOverlay()
        {
            var grid = new Grid
            {
                Background = DarkTheme.TermBgBrush,
                Visibility = Visibility.Collapsed
            };
            var stack = new StackPanel
            {
                HorizontalAlignment = HorizontalAlignment.Center,
                VerticalAlignment = VerticalAlignment.Center
            };

            _emptyTitle = new TextBlock
            {
                Text = "没有打开的会话",
                Foreground = DarkTheme.TextSecondaryBrush,
                FontSize = 15,
                HorizontalAlignment = HorizontalAlignment.Center,
                Margin = new Thickness(0, 0, 0, 8)
            };
            _emptyHint = new TextBlock
            {
                Text = "点击下方按钮，或在左侧右键任意文件夹打开 bash",
                Foreground = DarkTheme.TextMutedBrush,
                FontSize = 12.5,
                HorizontalAlignment = HorizontalAlignment.Center,
                Margin = new Thickness(0, 0, 0, 16)
            };

            _emptyActionBtn = new Button
            {
                Content = "新建 bash",
                Height = 32,
                Padding = new Thickness(18, 0, 18, 0),
                HorizontalAlignment = HorizontalAlignment.Center,
                Foreground = Brushes.White,
                Cursor = Cursors.Hand,
                Focusable = false
            };
            var template = new ControlTemplate(typeof(Button));
            var bd = new FrameworkElementFactory(typeof(Border), "Bd");
            bd.SetValue(Border.BackgroundProperty, DarkTheme.AccentBrush);
            bd.SetValue(Border.CornerRadiusProperty, new CornerRadius(5));
            bd.SetValue(Border.PaddingProperty, new Thickness(16, 0, 16, 0));
            var cp = new FrameworkElementFactory(typeof(ContentPresenter));
            cp.SetValue(ContentPresenter.HorizontalAlignmentProperty, HorizontalAlignment.Center);
            cp.SetValue(ContentPresenter.VerticalAlignmentProperty, VerticalAlignment.Center);
            bd.AppendChild(cp);
            template.VisualTree = bd;
            var hover = new Trigger { Property = UIElement.IsMouseOverProperty, Value = true };
            hover.Setters.Add(new Setter(UIElement.OpacityProperty, 0.88, "Bd"));
            template.Triggers.Add(hover);
            _emptyActionBtn.Template = template;
            _emptyActionBtn.Click += (_, __) =>
            {
                if (_activeWorkspace != null)
                {
                    CreateSession(_activeWorkspace, _activeWorkspace.RootPath, activate: true);
                }
                else
                {
                    ToggleAddWorkspaceBar(forceShow: true);
                }
            };

            stack.Children.Add(_emptyTitle);
            stack.Children.Add(_emptyHint);
            stack.Children.Add(_emptyActionBtn);
            grid.Children.Add(stack);
            return grid;
        }

        private async void OnLoaded(object sender, RoutedEventArgs e)
        {
            ComponentDispatcher.ThreadFilterMessage += OnThreadFilterMessage;
            _singleInstance?.SetMessageHandler(OnSingleInstanceMessage);

            try
            {
                _bridge.Start();
                var ready = await _bridge.ReadyTask;
                _statusDot.Fill = DarkTheme.DoneBrush;
                _statusLabel.Text = "WSL · " + _bridge.Distro;
                _infoTimer.Start();

                JumpListManager.EnsureStartMenuShortcut();

                if (_config.IsSelfTest)
                {
                    _ = RunSelfTestAsync();
                    return;
                }

                await RestoreAndOpenInitialWorkspacesAsync(ready);
                _startupReadyTcs.TrySetResult(true);
            }
            catch (Exception ex)
            {
                Log.Error("Bridge initialization failed", ex);
                _statusDot.Fill = DarkTheme.DangerBrush;
                _statusLabel.Text = "WSL 连接失败";
                _startupReadyTcs.TrySetException(ex);
                UpdateEmptyOverlay();
            }
        }

        private async Task RestoreAndOpenInitialWorkspacesAsync(ReadyInfo ready)
        {
            _suppressPersist = true;
            try
            {
                var savedActive = _stateStore.State.ActiveWorkspace;
                WorkspaceItem savedActiveWs = null;

                // 1. Restore previously open workspaces from state.json (if any)
                if (_stateStore.HasSavedState && _stateStore.State.OpenWorkspaces.Count > 0)
                {
                    foreach (var savedPath in _stateStore.State.OpenWorkspaces.ToList())
                    {
                        var err = await AddWorkspaceAsync(savedPath, activate: false, recordRecent: false);
                        if (err != null)
                        {
                            Log.Info("Skipped missing saved workspace " + savedPath + ": " + err);
                        }
                        else if (!string.IsNullOrEmpty(savedActive))
                        {
                            var ws = _workspaces.LastOrDefault();
                            if (ws != null && string.Equals(ws.RootPath, savedActive, StringComparison.Ordinal))
                            {
                                savedActiveWs = ws;
                            }
                        }
                    }
                }

                // 2. Add and activate any workspaces explicitly requested via CLI (--open=, positional, --cwd=)
                if (_config.CliWorkspaces.Count > 0)
                {
                    foreach (var cliPath in _config.CliWorkspaces)
                    {
                        var err = await AddWorkspaceAsync(cliPath, activate: true, recordRecent: true);
                        if (err != null)
                        {
                            Log.Error("Failed to open CLI workspace " + cliPath + ": " + err);
                        }
                    }
                }
                else if (_workspaces.Count > 0)
                {
                    SelectWorkspace(savedActiveWs ?? _workspaces[0]);
                }
                else if (!_stateStore.HasSavedState)
                {
                    // First-ever launch: open defaults from config.json
                    var openedAny = false;
                    foreach (var defPath in _config.DefaultWorkspaces)
                    {
                        var err = await AddWorkspaceAsync(defPath, activate: !openedAny, recordRecent: true);
                        if (err == null)
                        {
                            openedAny = true;
                        }
                        else
                        {
                            Log.Error("Failed to open default workspace " + defPath + ": " + err);
                        }
                    }

                    if (!openedAny)
                    {
                        await AddWorkspaceAsync(ready.Home, activate: true, recordRecent: true);
                    }
                }
                else if (_stateStore.State.OpenWorkspaces.Count > 0)
                {
                    // All previously saved workspaces vanished on disk; fall back to home
                    await AddWorkspaceAsync(ready.Home, activate: true, recordRecent: true);
                }
                else
                {
                    // User closed all workspaces before quitting
                    UpdateEmptyOverlay();
                }
            }
            finally
            {
                _suppressPersist = false;
            }

            PersistOpenWorkspaces();
            SyncJumpList();
        }

        private void OnSingleInstanceMessage(SingleInstanceMessage msg)
        {
            if (msg == null) return;
            Dispatcher.BeginInvoke(new Action(async () =>
            {
                if (_closing) return;
                Log.Info(string.Format("SingleInstance received message: workspaces=[{0}] activate={1}",
                    string.Join(", ", msg.Workspaces), msg.Activate));

                if (msg.Activate)
                {
                    BringToForeground();
                }

                try
                {
                    await _startupReadyTcs.Task;
                }
                catch
                {
                    return;
                }

                if (_closing) return;

                foreach (var wsPath in msg.Workspaces)
                {
                    var err = await AddWorkspaceAsync(wsPath, activate: true, recordRecent: true);
                    if (err != null)
                    {
                        Log.Error("SingleInstance failed to add workspace " + wsPath + ": " + err);
                    }
                }

                _selfTestPipeTcs?.TrySetResult(msg);
            }));
        }

        private void BringToForeground()
        {
            try
            {
                if (WindowState == WindowState.Minimized)
                {
                    WindowState = WindowState.Normal;
                }
                var hwnd = new WindowInteropHelper(this).Handle;
                if (hwnd != IntPtr.Zero)
                {
                    ShowWindow(hwnd, SwRestore);
                }
                Show();

                var fg = GetForegroundWindow();
                var curTid = GetCurrentThreadId();
                uint fgTid = 0;
                var attached = false;
                if (fg != IntPtr.Zero && fg != hwnd)
                {
                    fgTid = GetWindowThreadProcessId(fg, out _);
                    if (fgTid != 0 && fgTid != curTid)
                    {
                        attached = AttachThreadInput(curTid, fgTid, true);
                    }
                }

                try
                {
                    Activate();
                    var prevTopmost = Topmost;
                    Topmost = true;
                    Topmost = prevTopmost;
                    if (hwnd != IntPtr.Zero)
                    {
                        BringWindowToTop(hwnd);
                        if (!SetForegroundWindow(hwnd))
                        {
                            SwitchToThisWindow(hwnd, true);
                        }
                    }
                }
                finally
                {
                    if (attached)
                    {
                        AttachThreadInput(curTid, fgTid, false);
                    }
                }

                FocusActiveTerminal();
            }
            catch (Exception ex)
            {
                Log.Error("BringToForeground failed", ex);
            }
        }

        private void PersistOpenWorkspaces()
        {
            if (_suppressPersist || _stateStore == null) return;
            _stateStore.SetOpenWorkspaces(
                _workspaces.Select(w => w.RootPath),
                _activeWorkspace?.RootPath ?? "");
        }

        private void RecordRecentAndSyncJumpList(string normPath)
        {
            if (_stateStore == null || string.IsNullOrWhiteSpace(normPath)) return;
            _stateStore.RecordRecent(normPath);
            SyncJumpList();
            if (_addWorkspaceBar != null && _addWorkspaceBar.Visibility == Visibility.Visible)
            {
                RefreshAddWorkspaceList();
            }
        }

        private void RemoveRecentAndSyncJumpList(string path)
        {
            if (_stateStore == null || string.IsNullOrWhiteSpace(path)) return;
            if (_stateStore.RemoveRecent(path))
            {
                SyncJumpList();
                if (_addWorkspaceBar != null && _addWorkspaceBar.Visibility == Visibility.Visible)
                {
                    RefreshAddWorkspaceList();
                }
            }
        }

        private void SyncJumpList()
        {
            if (_stateStore == null) return;
            _lastJumpListOk = JumpListManager.Update(
                _stateStore.GetRecentsSnapshot(),
                _bridge.Home,
                removedPath => Dispatcher.BeginInvoke(new Action(() => RemoveRecentAndSyncJumpList(removedPath))));
        }

        private void OnWindowActivated(object sender, EventArgs e)
        {
            if (!IsLoaded || _closing) return;
            var activeSession = _activeWorkspace?.ActiveSession;
            _notifications?.OnMainWindowActivated(activeSession);
            if (activeSession != null)
            {
                ClearSessionUnreadSignal(activeSession);
                if (_addWorkspaceBar.Visibility != Visibility.Visible)
                {
                    FocusActiveTerminal();
                }
            }
        }

        private void OnNotificationClicked(SignalAlert alert)
        {
            if (_closing || alert == null) return;

            // Switch target session BEFORE BringToForeground so OnWindowActivated
            // does not accidentally mark the previously active session as read.
            var session = alert.Session;
            if (session != null &&
                !session.Exited &&
                session.Workspace != null &&
                _workspaces.Contains(session.Workspace) &&
                session.Workspace.Sessions.Contains(session))
            {
                ActivateSession(session);
            }
            else if (alert.Workspace != null && _workspaces.Contains(alert.Workspace))
            {
                SelectWorkspace(alert.Workspace);
            }

            BringToForeground();
        }

        private void OnThreadFilterMessage(ref MSG msg, ref bool handled)
        {
            if (handled || _closing) return;

            var ctrl = (GetKeyState(VkControl) & 0x8000) != 0;
            var shift = (GetKeyState(VkShift) & 0x8000) != 0;
            var alt = (GetKeyState(VkMenu) & 0x8000) != 0;

            if (msg.message == WmMouseWheel)
            {
                if (ctrl && !alt && IsPointOverActiveTerminal(msg.lParam))
                {
                    var delta = (short)((msg.wParam.ToInt64() >> 16) & 0xFFFF);
                    if (delta != 0)
                    {
                        handled = true;
                        SetTerminalFontSize(_terminalFontSize + (delta > 0 ? 1 : -1));
                    }
                }
                return;
            }

            if (!IsActive || (msg.message != WmKeyDown && msg.message != WmSysKeyDown)) return;

            var vk = msg.wParam.ToInt32();

            // Alt+1..9: switch to session 1..9 in active workspace
            if (alt && !ctrl && !shift && vk >= Vk1 && vk <= Vk9)
            {
                var idx = vk - Vk1;
                if (_activeWorkspace != null && idx < _activeWorkspace.Sessions.Count)
                {
                    handled = true;
                    ActivateSession(_activeWorkspace.Sessions[idx]);
                }
                return;
            }

            if (msg.message != WmKeyDown) return;

            // Session switching: Ctrl+Tab / Ctrl+Shift+Tab / Ctrl+PgUp / Ctrl+PgDn
            if (vk == VkTab && ctrl && !alt)
            {
                handled = true;
                CycleActiveWorkspaceSession(shift ? -1 : 1);
                return;
            }

            if ((vk == VkNext || vk == VkPrior) && ctrl && !shift && !alt)
            {
                handled = true;
                CycleActiveWorkspaceSession(vk == VkNext ? 1 : -1);
                return;
            }

            // Font size shortcuts: Ctrl+= / Ctrl+- / Ctrl+0 (and numpad)
            if (ctrl && !alt)
            {
                if (vk == VkOemPlus || vk == VkAdd)
                {
                    handled = true;
                    SetTerminalFontSize(_terminalFontSize + 1);
                    return;
                }
                if (vk == VkOemMinus || vk == VkSubtract)
                {
                    handled = true;
                    SetTerminalFontSize(_terminalFontSize - 1);
                    return;
                }
                if (!shift && (vk == Vk0 || vk == VkNumpad0))
                {
                    handled = true;
                    SetTerminalFontSize(TerminalThemes.DefaultFontSize);
                    return;
                }
            }

            // Global Ctrl+Shift shortcuts
            if (ctrl && shift && !alt)
            {
                if (vk == VkT)
                {
                    handled = true;
                    if (_activeWorkspace != null)
                    {
                        var cwd = _activeWorkspace.ActiveSession?.EffectiveCwd ?? _activeWorkspace.RootPath;
                        CreateSession(_activeWorkspace, cwd, activate: true);
                    }
                    return;
                }

                if (vk == VkO)
                {
                    handled = true;
                    ToggleAddWorkspaceBar();
                    return;
                }

                if (vk == VkW)
                {
                    handled = true;
                    if (_activeWorkspace?.ActiveSession != null)
                    {
                        TryCloseSession(_activeWorkspace.ActiveSession);
                    }
                    return;
                }

                if (vk == VkB)
                {
                    handled = true;
                    ToggleSidebar();
                    return;
                }
            }

            // Terminal-scoped keys (do NOT hijack when typing inside Add-Workspace TextBox)
            var activeSession = _activeWorkspace?.ActiveSession;
            if (activeSession == null || activeSession.Exited || !IsActiveTerminalKeyTarget(msg.hwnd, activeSession))
            {
                return;
            }

            // Ctrl+C / Ctrl+Shift+C: copy if text selected, otherwise send interrupt (Ctrl+C only)
            if (vk == VkC && ctrl && !alt)
            {
                if (HandleTerminalCopy(activeSession, forceCopyOnly: shift))
                {
                    handled = true;
                }
                return;
            }

            // Ctrl+V / Ctrl+Shift+V: paste text; if clipboard only has image, forward Ctrl+V (0x16) to Claude Code
            if (vk == VkV && ctrl && !alt)
            {
                handled = true;
                HandleTerminalPaste(activeSession, allowImageFallback: !shift);
                return;
            }

            // Shift+Enter: send ESC+CR (newline in Claude Code / readline)
            if (vk == VkReturn && shift && !ctrl && !alt)
            {
                handled = true;
                activeSession.Connection?.WriteInput("\x1b\r");
            }
        }

        private bool IsActiveTerminalKeyTarget(IntPtr msgHwnd, TerminalSession session)
        {
            if (session == null || session.Control == null) return false;
            if (_addWorkspaceInput != null && _addWorkspaceInput.IsKeyboardFocusWithin) return false;

            var host = TerminalThemes.GetHwndHost(session.Control);
            var termHwnd = host != null ? host.Handle : IntPtr.Zero;
            if (termHwnd != IntPtr.Zero && msgHwnd != IntPtr.Zero)
            {
                if (msgHwnd == termHwnd || IsChild(termHwnd, msgHwnd))
                {
                    return true;
                }
            }

            return session.Control.IsKeyboardFocusWithin;
        }

        private bool IsPointOverActiveTerminal(IntPtr lParam)
        {
            var session = _activeWorkspace?.ActiveSession;
            if (session == null || session.Control == null || session.Control.Visibility != Visibility.Visible)
            {
                return false;
            }

            var sx = (short)(lParam.ToInt64() & 0xFFFF);
            var sy = (short)((lParam.ToInt64() >> 16) & 0xFFFF);

            var host = TerminalThemes.GetHwndHost(session.Control);
            if (host != null && host.Handle != IntPtr.Zero && GetWindowRect(host.Handle, out var rect))
            {
                return sx >= rect.Left && sx <= rect.Right && sy >= rect.Top && sy <= rect.Bottom;
            }

            return false;
        }

        private bool HandleTerminalCopy(TerminalSession session, bool forceCopyOnly)
        {
            if (session?.Control == null) return forceCopyOnly;

            string selected = null;
            try
            {
                selected = session.Control.GetSelectedText();
            }
            catch (Exception ex)
            {
                Log.Error("GetSelectedText failed", ex);
            }

            if (!string.IsNullOrEmpty(selected))
            {
                CopyToClipboard(selected);
                Log.Info("Terminal copied selection: chars=" + selected.Length);
                return true;
            }

            // No selection: Ctrl+Shift+C stays a no-op (handled), plain Ctrl+C passes through as SIGINT
            return forceCopyOnly;
        }

        private void HandleTerminalPaste(TerminalSession session, bool allowImageFallback)
        {
            if (session == null || session.Exited || session.Connection == null) return;

            TryReadClipboard(out var text, out var hasImage);
            if (!string.IsNullOrEmpty(text))
            {
                var normalized = text.Replace("\r\n", "\r").Replace("\n", "\r");
                session.Connection.WriteInput(normalized);
                Log.Info("Terminal pasted text: chars=" + normalized.Length);
            }
            else if (hasImage && allowImageFallback)
            {
                session.Connection.WriteInput("\x16");
                Log.Info("Terminal clipboard image-only: forwarded Ctrl+V (0x16) to PTY");
            }
        }

        private void SetTerminalFontSize(int targetSize, bool showBadge = true, bool persist = true)
        {
            var clamped = (short)Math.Max(TerminalThemes.MinFontSize, Math.Min(TerminalThemes.MaxFontSize, targetSize));
            var changed = clamped != _terminalFontSize;
            _terminalFontSize = clamped;

            if (persist)
            {
                _stateStore?.SetFontSize(_terminalFontSize);
            }

            if (changed)
            {
                foreach (var ws in _workspaces)
                {
                    foreach (var s in ws.Sessions)
                    {
                        if (s.Exited || s.Control == null) continue;
                        if (TerminalThemes.IsReady(s.Control))
                        {
                            TerminalThemes.ApplyCampbell(s.Control, _terminalFontSize);
                            s.AppliedFontSize = _terminalFontSize;
                            if (s.Control.Columns > 0 && s.Control.Rows > 0)
                            {
                                s.Connection?.Resize((uint)s.Control.Rows, (uint)s.Control.Columns);
                            }
                        }
                    }
                }
                Log.Info("Terminal font size updated to " + _terminalFontSize + "pt");
            }

            if (showBadge)
            {
                ShowFontSizeBadge();
            }
        }

        private void ShowFontSizeBadge()
        {
            if (_fontSizeBadge == null || _fontSizeBadgeText == null) return;
            _fontSizeBadgeText.Text = _terminalFontSize == TerminalThemes.DefaultFontSize
                ? string.Format("字号 {0}pt · 默认", _terminalFontSize)
                : string.Format("字号 {0}pt", _terminalFontSize);
            _fontSizeBadge.Visibility = Visibility.Visible;
            _fontBadgeTimer.Stop();
            _fontBadgeTimer.Start();
        }

        private void SetTerminalDropHighlight(bool hovering)
        {
            if (_terminalHostBorder == null) return;
            if (!Dispatcher.CheckAccess())
            {
                Dispatcher.BeginInvoke(new Action(() => SetTerminalDropHighlight(hovering)));
                return;
            }
            _terminalHostBorder.BorderBrush = hovering ? DarkTheme.AccentBrush : Brushes.Transparent;
        }

        private void OnTerminalHostDragOver(object sender, DragEventArgs e)
        {
            if (_activeWorkspace?.ActiveSession != null &&
                !_activeWorkspace.ActiveSession.Exited &&
                TerminalDropTarget.CanAcceptWpfData(e.Data))
            {
                e.Effects = DragDropEffects.Copy;
                SetTerminalDropHighlight(true);
            }
            else
            {
                e.Effects = DragDropEffects.None;
                SetTerminalDropHighlight(false);
            }
            e.Handled = true;
        }

        private void OnTerminalHostDrop(object sender, DragEventArgs e)
        {
            SetTerminalDropHighlight(false);
            var paths = TerminalDropTarget.ExtractPathsFromWpfData(e.Data);
            if (paths.Count > 0 && _activeWorkspace?.ActiveSession != null)
            {
                InsertPathsIntoSession(_activeWorkspace.ActiveSession, paths);
            }
            e.Handled = true;
        }

        private string InsertPathsIntoSession(TerminalSession session, IReadOnlyList<string> wslPaths)
        {
            if (session == null || session.Exited || session.Connection == null || wslPaths == null || wslPaths.Count == 0)
            {
                return "";
            }

            var cwd = session.EffectiveCwd;
            var formatted = new List<string>(wslPaths.Count);
            foreach (var raw in wslPaths)
            {
                if (string.IsNullOrWhiteSpace(raw)) continue;
                var relOrFull = WslPath.InsertForm(raw, cwd);
                formatted.Add(WslPath.ShellQuote(relOrFull));
            }
            if (formatted.Count == 0) return "";

            var payload = string.Join(" ", formatted) + " ";
            if (_activeWorkspace != session.Workspace || _activeWorkspace.ActiveSession != session)
            {
                ActivateSession(session);
            }
            session.Connection.WriteInput(payload);
            FocusActiveTerminal();
            Log.Info(string.Format("Inserted {0} path(s) into sid={1}: {2}", formatted.Count, session.Sid, payload.TrimEnd()));
            return payload;
        }

        private void ToggleAddWorkspaceBar(bool forceShow = false)
        {
            if (!forceShow && _addWorkspaceBar.Visibility == Visibility.Visible)
            {
                HideAddWorkspaceBar();
                return;
            }
            _addWorkspaceError.Visibility = Visibility.Collapsed;
            _updatingAddInput = true;
            _addWorkspaceInput.Text = "";
            _updatingAddInput = false;
            _addWorkspacePlaceholder.Visibility = Visibility.Visible;
            _completionItems.Clear();
            _completionSelectedIndex = -1;
            _addWorkspaceBar.Visibility = Visibility.Visible;
            RefreshAddWorkspaceList();
            Dispatcher.BeginInvoke(DispatcherPriority.Input, new Action(() =>
            {
                _addWorkspaceInput.Focus();
            }));
        }

        private void HideAddWorkspaceBar()
        {
            _completionSeq++;
            _completionItems.Clear();
            _completionSelectedIndex = -1;
            _addWorkspaceBar.Visibility = Visibility.Collapsed;
            _addWorkspaceError.Visibility = Visibility.Collapsed;
            FocusActiveTerminal();
        }

        private static bool IsPathInput(string text)
        {
            if (string.IsNullOrEmpty(text)) return false;
            return text.StartsWith("~", StringComparison.Ordinal) || text.StartsWith("/", StringComparison.Ordinal);
        }

        private void OnAddWorkspaceInputTextChanged(object sender, TextChangedEventArgs e)
        {
            if (_updatingAddInput) return;
            _addWorkspacePlaceholder.Visibility = string.IsNullOrEmpty(_addWorkspaceInput.Text)
                ? Visibility.Visible
                : Visibility.Collapsed;
            _addWorkspaceError.Visibility = Visibility.Collapsed;
            RefreshAddWorkspaceList();
        }

        private async void OnAddWorkspaceInputPreviewKeyDown(object sender, KeyEventArgs e)
        {
            var raw = _addWorkspaceInput.Text.Trim();
            var pathMode = IsPathInput(raw);

            if (e.Key == Key.Escape)
            {
                e.Handled = true;
                HideAddWorkspaceBar();
                return;
            }

            if (e.Key == Key.Down || e.Key == Key.Up)
            {
                e.Handled = true;
                var delta = e.Key == Key.Down ? 1 : -1;
                if (pathMode && _completionItems.Count > 0)
                {
                    if (_completionSelectedIndex < 0)
                    {
                        _completionSelectedIndex = delta > 0 ? 0 : _completionItems.Count - 1;
                    }
                    else
                    {
                        _completionSelectedIndex = (_completionSelectedIndex + delta + _completionItems.Count) % _completionItems.Count;
                    }
                    RenderCompletionList();
                    ScrollSelectedAddItemIntoView(_completionSelectedIndex);
                }
                else if (!pathMode && _filteredRecents.Count > 0)
                {
                    if (_recentSelectedIndex < 0)
                    {
                        _recentSelectedIndex = delta > 0 ? 0 : _filteredRecents.Count - 1;
                    }
                    else
                    {
                        _recentSelectedIndex = (_recentSelectedIndex + delta + _filteredRecents.Count) % _filteredRecents.Count;
                    }
                    RenderRecentList();
                    ScrollSelectedAddItemIntoView(_recentSelectedIndex);
                }
                return;
            }

            if (e.Key == Key.Tab)
            {
                e.Handled = true;
                if (pathMode && _completionItems.Count > 0)
                {
                    var idx = _completionSelectedIndex >= 0 && _completionSelectedIndex < _completionItems.Count
                        ? _completionSelectedIndex
                        : 0;
                    var chosen = _completionItems[idx].TrimEnd('/') + "/";
                    SetAddWorkspaceInputText(chosen);
                }
                else if (!pathMode && _filteredRecents.Count > 0)
                {
                    var idx = _recentSelectedIndex >= 0 && _recentSelectedIndex < _filteredRecents.Count
                        ? _recentSelectedIndex
                        : 0;
                    var chosen = WslPath.Shorten(_filteredRecents[idx].Path, _bridge.Home).TrimEnd('/') + "/";
                    SetAddWorkspaceInputText(chosen);
                }
                return;
            }

            if (e.Key == Key.Enter)
            {
                e.Handled = true;
                await SubmitAddWorkspaceInputAsync();
            }
        }

        private void SetAddWorkspaceInputText(string text)
        {
            _updatingAddInput = true;
            _addWorkspaceInput.Text = text ?? "";
            _addWorkspaceInput.CaretIndex = _addWorkspaceInput.Text.Length;
            _updatingAddInput = false;
            _addWorkspacePlaceholder.Visibility = string.IsNullOrEmpty(_addWorkspaceInput.Text)
                ? Visibility.Visible
                : Visibility.Collapsed;
            _addWorkspaceError.Visibility = Visibility.Collapsed;
            RefreshAddWorkspaceList();
        }

        private async Task SubmitAddWorkspaceInputAsync()
        {
            var raw = _addWorkspaceInput.Text.Trim();
            string target = null;

            if (IsPathInput(raw))
            {
                if (_completionSelectedIndex >= 0 && _completionSelectedIndex < _completionItems.Count)
                {
                    target = _completionItems[_completionSelectedIndex];
                }
                else
                {
                    target = raw;
                }
            }
            else if (_recentSelectedIndex >= 0 && _recentSelectedIndex < _filteredRecents.Count)
            {
                target = _filteredRecents[_recentSelectedIndex].Path;
            }
            else if (!string.IsNullOrEmpty(raw))
            {
                target = raw;
            }

            if (string.IsNullOrWhiteSpace(target)) return;

            var err = await AddWorkspaceAsync(target, activate: true, recordRecent: true);
            if (err != null)
            {
                _addWorkspaceError.Text = err;
                _addWorkspaceError.Visibility = Visibility.Visible;
            }
            else
            {
                HideAddWorkspaceBar();
            }
        }

        private void RefreshAddWorkspaceList()
        {
            var raw = _addWorkspaceInput.Text.Trim();
            if (IsPathInput(raw))
            {
                _ = FetchPathCompletionsAsync(raw);
            }
            else
            {
                _completionSeq++;
                _completionItems.Clear();
                _completionSelectedIndex = -1;
                UpdateFilteredRecents(raw);
                RenderRecentList();
            }
        }

        private async Task FetchPathCompletionsAsync(string rawInput)
        {
            var seq = ++_completionSeq;
            var query = rawInput == "~" ? "~/" : rawInput;

            List<string> results;
            try
            {
                results = await _bridge.CompleteAsync(query);
            }
            catch (Exception ex)
            {
                Log.Error("Path completion failed for " + query, ex);
                results = new List<string>();
            }

            if (seq != _completionSeq || _closing || _addWorkspaceBar.Visibility != Visibility.Visible) return;

            _completionItems = results ?? new List<string>();
            _completionSelectedIndex = -1;
            RenderCompletionList();
        }

        private void UpdateFilteredRecents(string query)
        {
            var all = _stateStore != null ? _stateStore.GetRecentsSnapshot() : new List<RecentWorkspace>();
            var q = (query ?? "").Trim().ToLowerInvariant();
            if (string.IsNullOrEmpty(q))
            {
                _filteredRecents = all;
            }
            else
            {
                _filteredRecents = all.Where(r =>
                {
                    var name = WslPath.BaseName(r.Path).ToLowerInvariant();
                    var shortened = WslPath.Shorten(r.Path, _bridge.Home).ToLowerInvariant();
                    return name.Contains(q) || shortened.Contains(q) || r.Path.ToLowerInvariant().Contains(q);
                }).ToList();
            }

            if (_filteredRecents.Count == 0)
            {
                _recentSelectedIndex = -1;
            }
            else if (_recentSelectedIndex < 0 || _recentSelectedIndex >= _filteredRecents.Count)
            {
                _recentSelectedIndex = 0;
            }
        }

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

        // =====================================================================
        // Workspace & Explorer Tree Management
        // =====================================================================

        private async Task<string> AddWorkspaceAsync(string rawPath, bool activate = true, bool recordRecent = true)
        {
            if (string.IsNullOrWhiteSpace(rawPath)) return "请输入路径";

            StatResult stat;
            try
            {
                stat = await _bridge.StatAsync(rawPath.Trim());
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

        private void SelectWorkspace(WorkspaceItem ws)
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
                ClearSessionUnreadSignal(ws.ActiveSession);
            }

            SyncVisibleTerminal();
            RenderSidebar();
            RenderTabs();
            UpdateWindowTitle();
            PersistOpenWorkspaces();
            FocusActiveTerminal();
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
                foreach (var ws in _workspaces.ToList())
                {
                    if (ws.NodesByPath.TryGetValue(norm, out var node) && node.IsDir && node.IsExpanded && !node.IsLoading)
                    {
                        await LoadNodeChildrenAsync(node, preserveExpanded: true);
                    }
                }
            }));
        }

        private void OnBridgeSignalReceived(BridgeSignalEvent ev)
        {
            Dispatcher.BeginInvoke(new Action(() =>
            {
                if (_closing) return;
                if (!_sessionsBySid.TryGetValue(ev.Sid, out var session)) return;

                var kind = string.Equals(ev.Kind, "approval", StringComparison.OrdinalIgnoreCase)
                    ? SignalKind.Approval
                    : SignalKind.Done;

                var shouldUpdateStatus = kind == SignalKind.Approval ||
                                         session.UnreadSignal != SignalKind.Approval ||
                                         string.Equals(ev.Source, "hook", StringComparison.OrdinalIgnoreCase);

                if (shouldUpdateStatus)
                {
                    session.UnreadSignal = kind;
                    session.LastSignalTitle = ev.Title;
                    session.LastSignalMessage = ev.Message;
                    session.LastSignalSource = ev.Source;
                    session.LastSignalAt = DateTime.Now;
                }

                var inForeground = TaskbarFlasher.IsWindowInForeground(this);
                var isActiveSession = _activeWorkspace == session.Workspace &&
                                      _activeWorkspace.ActiveSession == session;

                Log.Info(string.Format(
                    "Signal received: sid={0} kind={1} source={2} inForeground={3} isActiveSession={4} windowState={5} title='{6}' msg='{7}'",
                    ev.Sid, kind, ev.Source ?? "", inForeground, isActiveSession, WindowState,
                    ev.Title ?? "", ev.Message ?? ""));

                if (inForeground && isActiveSession)
                {
                    // Case 1: 窗口在前台且正在看这个会话 -> 只更新状态点，不打扰
                    _notifications?.DismissForSession(session);
                }
                else if (inForeground)
                {
                    // Case 2: 窗口在前台但在看别的会话或别的工作台 -> 窗口顶部横幅
                    var alert = _notifications.CreateAlert(session, ev, kind);
                    _notifications.ShowBanner(alert);
                }
                else
                {
                    // Case 3: 窗口最小化或不在前台 -> 右下角提醒 + 任务栏图标闪烁
                    var alert = _notifications.CreateAlert(session, ev, kind);
                    _notifications.ShowToast(alert);
                }

                RecomputeAllBadges();
                RenderSidebar();
                RenderTabs();

                _selfTestSignalTcs?.TrySetResult(ev);
            }));
        }

        private void OnBridgeExited(int code)
        {
            Dispatcher.BeginInvoke(new Action(() =>
            {
                if (_closing) return;
                _statusDot.Fill = DarkTheme.DangerBrush;
                _statusLabel.Text = "WSL 服务已断开 (code " + code + ")";
            }));
        }

        // =====================================================================
        // Session Management
        // =====================================================================

        private TerminalSession CreateSession(WorkspaceItem ws, string cwd, bool activate = true)
        {
            var normCwd = WslPath.Normalize(string.IsNullOrWhiteSpace(cwd) ? ws.RootPath : cwd);
            var conn = new BridgeTerminalConnection(_bridge, normCwd);
            var term = new TerminalControl
            {
                AutoResize = true,
                Focusable = true,
                Margin = new Thickness(6, 4, 0, 0),
                Visibility = Visibility.Collapsed
            };

            var session = new TerminalSession
            {
                Id = ++_nextSessionId,
                Workspace = ws,
                StartCwd = normCwd,
                CurrentCwd = null,
                Connection = conn,
                Control = term
            };

            if (_config.IsSelfTest)
            {
                var sb = new StringBuilder();
                lock (_selfTestOutputs) _selfTestOutputs[session.Id] = sb;
                conn.TerminalOutput += (_, e) =>
                {
                    lock (sb) sb.Append(e.Data);
                };
            }

            conn.SessionStarted += res => OnSessionStarted(session, res);
            conn.SessionExited += (code, signal) => OnSessionExited(session, code, signal);
            conn.InputWritten += data => OnSessionUserInput(session, data);

            ws.Sessions.Add(session);
            _terminalHost.Children.Add(term);

            session.ThemeCleanup = TerminalThemes.ApplyCampbellWhenReady(term, () => _terminalFontSize, (host, appliedSize) =>
            {
                session.AppliedFontSize = appliedSize;
                if (!session.Exited && host != null && host.Handle != IntPtr.Zero)
                {
                    session.DropTargetCleanup?.Invoke();
                    session.DropTargetCleanup = TerminalDropTarget.Attach(
                        host.Handle,
                        SetTerminalDropHighlight,
                        paths => Dispatcher.BeginInvoke(new Action(() => InsertPathsIntoSession(session, paths))),
                        out var dropHr);
                    _lastDropTargetHr = dropHr;
                }
                if (!session.Exited && term.Columns > 0 && term.Rows > 0)
                {
                    conn.Resize((uint)term.Rows, (uint)term.Columns);
                }
            });
            term.Connection = conn;

            if (activate || ws.ActiveSession == null)
            {
                ws.ActiveSession = session;
            }

            if (activate && _activeWorkspace != ws)
            {
                _activeWorkspace = ws;
            }

            RecomputeAllBadges();
            SyncVisibleTerminal();
            RenderSidebar();
            RenderTabs();
            UpdateWindowTitle();
            UpdateStatusCounts();

            if (activate && _activeWorkspace == ws)
            {
                Dispatcher.BeginInvoke(DispatcherPriority.Input, new Action(FocusActiveTerminal));
            }

            return session;
        }

        private void OnSessionStarted(TerminalSession session, SpawnResult info)
        {
            Dispatcher.BeginInvoke(new Action(() =>
            {
                if (_closing || session.Exited) return;
                session.Sid = info.Sid;
                if (!string.IsNullOrWhiteSpace(info.Cwd))
                {
                    session.StartCwd = WslPath.Normalize(info.Cwd);
                }
                if (!string.IsNullOrWhiteSpace(info.Shell))
                {
                    session.Shell = info.Shell;
                }
                _sessionsBySid[info.Sid] = session;

                RecomputeAllBadges();
                RenderSidebar();
                RenderTabs();
                UpdateWindowTitle();
                if (_activeWorkspace == session.Workspace && _activeWorkspace.ActiveSession == session)
                {
                    FocusActiveTerminal();
                }
            }));
        }

        private void OnSessionExited(TerminalSession session, int code, string signal)
        {
            Dispatcher.BeginInvoke(new Action(() =>
            {
                if (_closing) return;
                if (session.Sid > 0)
                {
                    _sessionsBySid.Remove(session.Sid);
                }
                session.Exited = true;
                session.Busy = false;
                session.Fg = null;
                session.ExitCode = code;
                session.ExitSignal = signal;

                var cleanExit = code == 0 && (string.IsNullOrEmpty(signal) || signal == "0");
                if (cleanExit && session.Workspace.Sessions.Contains(session))
                {
                    CloseSessionInternal(session);
                    SyncVisibleTerminal();
                    RecomputeAllBadges();
                    RenderSidebar();
                    RenderTabs();
                    UpdateWindowTitle();
                    UpdateStatusCounts();
                    FocusActiveTerminal();
                    return;
                }

                RecomputeAllBadges();
                RenderSidebar();
                RenderTabs();
            }));
        }

        private void ActivateSession(TerminalSession session)
        {
            if (session == null) return;
            var ws = session.Workspace;
            if (!_workspaces.Contains(ws) || !ws.Sessions.Contains(session)) return;

            _activeWorkspace = ws;
            ws.ActiveSession = session;
            ClearSessionUnreadSignal(session);

            SyncVisibleTerminal();
            RecomputeAllBadges();
            RenderSidebar();
            RenderTabs();
            UpdateWindowTitle();
            FocusActiveTerminal();
        }

        private void OnSessionUserInput(TerminalSession session, string data)
        {
            if (session == null || string.IsNullOrEmpty(data)) return;
            if (IsTerminalProtocolResponse(data)) return;
            if (session.UnreadSignal == SignalKind.None) return;

            Dispatcher.BeginInvoke(new Action(() =>
            {
                if (_closing) return;
                if (session.UnreadSignal == SignalKind.None) return;
                if (_activeWorkspace == session.Workspace &&
                    _activeWorkspace.ActiveSession == session &&
                    TaskbarFlasher.IsWindowInForeground(this))
                {
                    ClearSessionUnreadSignal(session);
                }
            }));
        }

        private static bool IsTerminalProtocolResponse(string data)
        {
            if (string.IsNullOrEmpty(data) || data[0] != '\x1b') return false;
            if (data.StartsWith("\x1b[", StringComparison.Ordinal))
            {
                var last = data[data.Length - 1];
                if (last == 'R' || last == 'c' || last == 'n') return true;
            }
            if (data.StartsWith("\x1b]", StringComparison.Ordinal)) return true;
            return false;
        }

        private void ClearSessionUnreadSignal(TerminalSession session)
        {
            if (session == null) return;
            _notifications?.DismissForSession(session);
            if (session.UnreadSignal == SignalKind.None) return;
            session.UnreadSignal = SignalKind.None;
            session.LastSignalTitle = null;
            session.LastSignalMessage = null;
            session.LastSignalSource = null;
            session.LastSignalAt = null;
            RecomputeAllBadges();
            RenderSidebar();
            RenderTabs();
        }

        private void CycleActiveWorkspaceSession(int delta)
        {
            var ws = _activeWorkspace;
            if (ws == null || ws.Sessions.Count <= 1) return;
            var idx = ws.Sessions.IndexOf(ws.ActiveSession);
            if (idx < 0) idx = 0;
            var nextIdx = (idx + delta + ws.Sessions.Count) % ws.Sessions.Count;
            ActivateSession(ws.Sessions[nextIdx]);
        }

        private void TryCloseSession(TerminalSession session, bool force = false)
        {
            if (session == null) return;
            var ws = session.Workspace;
            if (!ws.Sessions.Contains(session)) return;

            if (!force && session.Busy && !session.Exited)
            {
                var proc = string.IsNullOrWhiteSpace(session.Fg) ? "程序" : session.Fg;
                var msg = string.Format("会话 \"{0}\" 中正在运行 {1}，确定关闭吗？", session.TabTitle, proc);
                if (!DarkTheme.ShowConfirm(this, "关闭会话", msg, "关闭", isDanger: true))
                {
                    return;
                }
            }

            CloseSessionInternal(session);
            SyncVisibleTerminal();
            RecomputeAllBadges();
            RenderSidebar();
            RenderTabs();
            UpdateWindowTitle();
            UpdateStatusCounts();
            FocusActiveTerminal();
        }

        private void CloseSessionInternal(TerminalSession session)
        {
            var ws = session.Workspace;
            var idx = ws.Sessions.IndexOf(session);
            if (idx >= 0) ws.Sessions.RemoveAt(idx);

            if (session.Sid > 0)
            {
                _sessionsBySid.Remove(session.Sid);
            }

            _notifications?.DismissForSession(session);
            session.Exited = true;
            try { session.ThemeCleanup?.Invoke(); } catch { }
            session.ThemeCleanup = null;
            try { session.DropTargetCleanup?.Invoke(); } catch { }
            session.DropTargetCleanup = null;
            try { session.Connection?.Close(); } catch { }

            if (session.Control != null)
            {
                _terminalHost.Children.Remove(session.Control);
                DisposeTerminalControl(session.Control);
                session.Control = null;
            }

            if (ws.ActiveSession == session)
            {
                if (ws.Sessions.Count > 0)
                {
                    ws.ActiveSession = ws.Sessions[Math.Min(idx, ws.Sessions.Count - 1)];
                }
                else
                {
                    ws.ActiveSession = null;
                }
            }
        }

        private static void DisposeTerminalControl(TerminalControl control)
        {
            try
            {
                control.Connection = null;
                DisposeChildHwndHosts(control);
            }
            catch { }
        }

        private static void DisposeChildHwndHosts(DependencyObject parent)
        {
            if (parent == null) return;
            var count = VisualTreeHelper.GetChildrenCount(parent);
            for (var i = 0; i < count; i++)
            {
                var child = VisualTreeHelper.GetChild(parent, i);
                if (child is HwndHost host)
                {
                    try { host.Dispose(); } catch { }
                }
                else
                {
                    DisposeChildHwndHosts(child);
                }
            }
        }

        private void SyncVisibleTerminal()
        {
            var active = _activeWorkspace?.ActiveSession;
            foreach (var ws in _workspaces)
            {
                foreach (var s in ws.Sessions)
                {
                    if (s.Control == null) continue;
                    var shouldShow = s == active;
                    var target = shouldShow ? Visibility.Visible : Visibility.Collapsed;
                    if (s.Control.Visibility != target)
                    {
                        s.Control.Visibility = target;
                    }
                    if (shouldShow && !s.Exited && s.AppliedFontSize > 0 && s.AppliedFontSize != _terminalFontSize && TerminalThemes.IsReady(s.Control))
                    {
                        TerminalThemes.ApplyCampbell(s.Control, _terminalFontSize);
                        s.AppliedFontSize = _terminalFontSize;
                    }
                }
            }

            UpdateEmptyOverlay();
        }

        private void UpdateEmptyOverlay()
        {
            if (_workspaces.Count == 0)
            {
                _emptyTitle.Text = "没有打开的工作台";
                _emptyHint.Text = "点击左上角“+ 添加工作台”打开一个 WSL 文件夹";
                _emptyActionBtn.Content = "添加工作台";
                _emptyOverlay.Visibility = Visibility.Visible;
            }
            else if (_activeWorkspace == null || _activeWorkspace.ActiveSession == null)
            {
                _emptyTitle.Text = "当前工作台没有打开的会话";
                _emptyHint.Text = "点击下方按钮，或在左侧右键任意文件夹打开 bash";
                _emptyActionBtn.Content = "新建 bash";
                _emptyOverlay.Visibility = Visibility.Visible;
            }
            else
            {
                _emptyOverlay.Visibility = Visibility.Collapsed;
            }
        }

        private void FocusActiveTerminal()
        {
            var term = _activeWorkspace?.ActiveSession?.Control;
            if (term != null && term.Visibility == Visibility.Visible)
            {
                Dispatcher.BeginInvoke(DispatcherPriority.Input, new Action(() =>
                {
                    if (term.Visibility == Visibility.Visible)
                    {
                        term.Focus();
                    }
                }));
            }
        }

        private void UpdateWindowTitle()
        {
            if (_activeWorkspace == null)
            {
                Title = "Deck";
                return;
            }

            var session = _activeWorkspace.ActiveSession;
            if (session != null)
            {
                var sub = session.TabSubTitle;
                Title = string.IsNullOrEmpty(sub)
                    ? string.Format("Deck — {0} ({1})", _activeWorkspace.Name, session.TabTitle)
                    : string.Format("Deck — {0} ({1} · {2})", _activeWorkspace.Name, session.TabTitle, sub);
            }
            else
            {
                Title = "Deck — " + _activeWorkspace.Name;
            }
        }

        private void UpdateStatusCounts()
        {
            var totalSessions = _workspaces.Sum(w => w.Sessions.Count(s => !s.Exited));
            var totalAgents = _workspaces.Sum(w => w.Sessions.Count(s => s.IsAgentRunning));
            if (totalAgents > 0)
            {
                _statusSessions.Text = string.Format("{0} 智能体 / {1} 会话", totalAgents, totalSessions);
            }
            else if (totalSessions > 0)
            {
                _statusSessions.Text = string.Format("{0} 会话", totalSessions);
            }
            else
            {
                _statusSessions.Text = "";
            }
        }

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
            var isSelected = node == _selectedNode;

            Brush baseBg = Brushes.Transparent;
            if (isSelected) baseBg = DarkTheme.SelectedBrush;
            else if (node.IsRoot && isActiveWs) baseBg = DarkTheme.ActiveWorkspaceBgBrush;

            var row = new Border
            {
                Background = baseBg,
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
            row.MouseLeave += (_, __) =>
            {
                row.Background = _selectedNode == node
                    ? DarkTheme.SelectedBrush
                    : (node.IsRoot && node.Workspace == _activeWorkspace
                        ? DarkTheme.ActiveWorkspaceBgBrush
                        : Brushes.Transparent);
            };

            // Click & double-click
            row.MouseLeftButtonDown += async (_, e) =>
            {
                if (e.Handled) return;

                _dragSourceNode = node;
                _dragStartPoint = e.GetPosition(this);

                _selectedNode = node;
                if (_activeWorkspace != node.Workspace)
                {
                    SelectWorkspace(node.Workspace);
                }
                else
                {
                    RenderSidebar();
                }

                if (e.ClickCount >= 2 && node.IsDir)
                {
                    e.Handled = true;
                    CreateSession(node.Workspace, node.Path, activate: true);
                    return;
                }

                if (node.IsDir)
                {
                    await ToggleNodeAsync(node);
                }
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

        private ContextMenu OpenExplorerContextMenu(ExplorerNode node, UIElement target, PlacementMode placement = PlacementMode.Bottom)
        {
            var menu = new ContextMenu();

            if (node.IsDir)
            {
                var openBash = new MenuItem { Header = "在此打开 bash" };
                openBash.Click += (_, __) => CreateSession(node.Workspace, node.Path, activate: true);
                menu.Items.Add(openBash);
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

        // =====================================================================
        // OS Helpers
        // =====================================================================

        private static void CopyToClipboard(string text)
        {
            for (var attempt = 0; attempt < 4; attempt++)
            {
                try
                {
                    Clipboard.SetText(text ?? "");
                    return;
                }
                catch (COMException) when (attempt < 3)
                {
                    Thread.Sleep(15);
                }
                catch (Exception ex)
                {
                    Log.Error("Clipboard copy failed", ex);
                    return;
                }
            }
        }

        private static void TryReadClipboard(out string text, out bool hasImage)
        {
            text = "";
            hasImage = false;

            for (var attempt = 0; attempt < 4; attempt++)
            {
                try
                {
                    if (Clipboard.ContainsText())
                    {
                        text = Clipboard.GetText() ?? "";
                    }
                    if (Clipboard.ContainsImage())
                    {
                        hasImage = true;
                    }
                    else
                    {
                        var dataObj = Clipboard.GetDataObject();
                        if (dataObj != null)
                        {
                            foreach (var fmt in dataObj.GetFormats())
                            {
                                if (string.Equals(fmt, "PNG", StringComparison.OrdinalIgnoreCase) ||
                                    string.Equals(fmt, "Bitmap", StringComparison.OrdinalIgnoreCase) ||
                                    string.Equals(fmt, "DeviceIndependentBitmap", StringComparison.OrdinalIgnoreCase) ||
                                    fmt.StartsWith("image/", StringComparison.OrdinalIgnoreCase))
                                {
                                    hasImage = true;
                                    break;
                                }
                            }
                        }
                    }
                    return;
                }
                catch (COMException) when (attempt < 3)
                {
                    Thread.Sleep(15);
                }
                catch (Exception ex)
                {
                    Log.Error("Clipboard read failed", ex);
                    return;
                }
            }
        }

        private void OpenInWindowsExplorer(string wslPath, bool isDir)
        {
            try
            {
                var unc = WslPath.ToUncPath(wslPath, _bridge.Distro);
                var args = isDir ? "\"" + unc + "\"" : "/select,\"" + unc + "\"";
                Log.Info("Opening Explorer: explorer.exe " + args);
                Process.Start(new ProcessStartInfo
                {
                    FileName = "explorer.exe",
                    Arguments = args,
                    UseShellExecute = true
                });
            }
            catch (Exception ex)
            {
                Log.Error("Failed to open Windows Explorer for " + wslPath, ex);
            }
        }

        // =====================================================================
        // Automated Windows Self-Test (scripts/verify.sh)
        // =====================================================================

        private async Task RunSelfTestAsync()
        {
            try
            {
                var outPath = _config.SelfTestOut;
                var outDir = outPath.EndsWith(".png", StringComparison.OrdinalIgnoreCase)
                    ? (System.IO.Path.GetDirectoryName(outPath) ?? ".")
                    : outPath;
                Directory.CreateDirectory(outDir);

                if (_config.SelfTestStage == 1)
                {
                    await RunSelfTestStage1Async(outDir);
                }
                else if (_config.SelfTestStage == 2)
                {
                    await RunSelfTestStage2Async(outDir);
                }
                else if (_config.SelfTestStage == 3)
                {
                    await RunSelfTestStage3Async(outDir);
                }
                else if (_config.SelfTestStage == 4)
                {
                    await RunSelfTestStage4Async(outDir);
                }
                else if (_config.SelfTestStage == 5)
                {
                    await RunSelfTestStage5Async(outDir);
                }
                else
                {
                    await RunSelfTestLegacyAsync(outDir, outPath);
                }

                Close();
            }
            catch (Exception ex)
            {
                Log.Error("SelfTest failed", ex);
                Application.Current?.Shutdown(1);
            }
        }

        private async Task RunSelfTestStage1Async(string outDir)
        {
            var ws1Path = _config.CliWorkspaces.Count > 0 ? _config.CliWorkspaces[0] : "/home/edy/deck";
            Log.Info("SelfTest Stage 1: opening initial workspace " + ws1Path);

            var err1 = await AddWorkspaceAsync(ws1Path, activate: true, recordRecent: true);
            if (err1 != null)
            {
                throw new InvalidOperationException("Failed to open ws1: " + err1);
            }
            _startupReadyTcs.TrySetResult(true);

            var ws1 = _workspaces[0];
            var s1 = ws1.ActiveSession;
            await Task.Delay(2200);

            s1.Connection.WriteInput("pwd && ls -1 | head -n 6\r");
            await Task.Delay(1200);
            await PollSessionInfoAsync();

            // 1. Open "+ 添加工作台" panel and trigger ~/ path completion
            ToggleAddWorkspaceBar(forceShow: true);
            await Task.Delay(250);
            SetAddWorkspaceInputText("~/");
            await Task.Delay(700);

            var completionCount = _completionItems.Count;
            var hasDeckCompletion = _completionItems.Any(c => c.EndsWith("/deck", StringComparison.Ordinal));
            var hasTermhubCompletion = _completionItems.Any(c => c.EndsWith("/termhub", StringComparison.Ordinal));
            Log.Info(string.Format("SelfTest Stage 1 path completion '~/': count={0} hasDeck={1} hasTermhub={2}",
                completionCount, hasDeckCompletion, hasTermhubCompletion));
            if (completionCount == 0 || !hasDeckCompletion)
            {
                throw new InvalidOperationException("Path completion for '~/' returned insufficient results: " + completionCount);
            }

            // Highlight first completion item so keyboard selection visual is visible too
            _completionSelectedIndex = 0;
            RenderCompletionList();
            await Task.Delay(250);

            var png1 = System.IO.Path.Combine(outDir, "verify-1-add-path-complete.png");
            WindowCapture.CaptureWindowPng(this, png1);
            Log.Info("SelfTest Stage 1 saved " + png1);

            HideAddWorkspaceBar();
            await Task.Delay(250);

            // 2. Signal verify.sh that Stage 1 is ready for a second Deck.exe launch (single-instance pipe test)
            _selfTestPipeTcs = new TaskCompletionSource<SingleInstanceMessage>(TaskCreationOptions.RunContinuationsAsynchronously);
            var readyFlag = System.IO.Path.Combine(_stateStore.DataDir, "stage1-ready.txt");
            Directory.CreateDirectory(_stateStore.DataDir);
            File.WriteAllText(readyFlag, "ready\n", new UTF8Encoding(false));
            Log.Info("SelfTest Stage 1 waiting for secondary instance message (flag=" + readyFlag + ")");

            var completed = await Task.WhenAny(_selfTestPipeTcs.Task, Task.Delay(TimeSpan.FromSeconds(15)));
            if (completed != _selfTestPipeTcs.Task)
            {
                throw new TimeoutException("Timed out waiting for secondary instance message via named pipe");
            }

            var pipeMsg = await _selfTestPipeTcs.Task;
            Log.Info("SelfTest Stage 1 processed secondary instance workspaces: " + string.Join(", ", pipeMsg.Workspaces));

            await Task.Delay(2400);
            if (_workspaces.Count < 2 || _activeWorkspace == null || _activeWorkspace.ActiveSession == null)
            {
                throw new InvalidOperationException("Expected >= 2 workspaces after secondary launch, got " + _workspaces.Count);
            }

            // Run ls -1 in the newly added workspace to also verify Nerd Font icons on background/added terminal
            _activeWorkspace.ActiveSession.Connection.WriteInput("pwd && ls -1\r");
            await Task.Delay(1200);
            await PollSessionInfoAsync();
            await Task.Delay(300);

            var png2 = System.IO.Path.Combine(outDir, "verify-2-single-instance.png");
            WindowCapture.CaptureWindowPng(this, png2);
            Log.Info("SelfTest Stage 1 saved " + png2);

            // Verify Jump List write succeeded
            SyncJumpList();
            if (!_lastJumpListOk)
            {
                throw new InvalidOperationException("JumpListManager.Update reported failure or rejected items");
            }

            PersistOpenWorkspaces();
            Log.Info(string.Format(
                "SelfTest Stage 1 summary: workspaces={0} active={1} recents={2} completionCount={3} jumpListOk={4}",
                _workspaces.Count,
                _activeWorkspace.RootPath,
                _stateStore.GetRecentsSnapshot().Count,
                completionCount,
                _lastJumpListOk));
        }

        private async Task RunSelfTestStage2Async(string outDir)
        {
            Log.Info("SelfTest Stage 2: restoring workspaces from " + _stateStore.StatePath);
            await RestoreAndOpenInitialWorkspacesAsync(_bridge.ReadyInfo);
            _startupReadyTcs.TrySetResult(true);

            if (_workspaces.Count < 2)
            {
                throw new InvalidOperationException("Expected >= 2 restored workspaces in Stage 2, got " + _workspaces.Count);
            }

            var wsNames = string.Join(", ", _workspaces.Select(w => w.RootPath));
            var allHaveRootSession = _workspaces.All(w => w.Sessions.Count == 1);
            Log.Info(string.Format("SelfTest Stage 2 restored: count={0} active={1} allHaveRootSession={2} paths=[{3}]",
                _workspaces.Count, _activeWorkspace?.RootPath ?? "", allHaveRootSession, wsNames));

            if (!allHaveRootSession)
            {
                throw new InvalidOperationException("Not all restored workspaces opened a root session");
            }

            await Task.Delay(2400);
            if (_activeWorkspace?.ActiveSession != null)
            {
                _activeWorkspace.ActiveSession.Connection.WriteInput("echo '重启恢复验证 OK' && pwd\r");
                await Task.Delay(1000);
            }
            await PollSessionInfoAsync();
            await Task.Delay(300);

            var png3 = System.IO.Path.Combine(outDir, "verify-3-restored.png");
            WindowCapture.CaptureWindowPng(this, png3);
            Log.Info("SelfTest Stage 2 saved " + png3);

            // Switch to first workspace (deck) so git prompt icon (U+E0A0) is visible behind the recents panel
            SelectWorkspace(_workspaces[0]);
            await Task.Delay(1200);

            // Open "+ 添加工作台" to show persisted recent workspaces list
            ToggleAddWorkspaceBar(forceShow: true);
            await Task.Delay(400);
            var recentsCount = _filteredRecents.Count;
            if (recentsCount < 2)
            {
                throw new InvalidOperationException("Expected >= 2 recents in add-workspace panel, got " + recentsCount);
            }

            var png4 = System.IO.Path.Combine(outDir, "verify-4-recents.png");
            WindowCapture.CaptureWindowPng(this, png4);
            Log.Info("SelfTest Stage 2 saved " + png4);

            // Test recent workspaces search filtering
            SetAddWorkspaceInputText("dec");
            await Task.Delay(350);
            var filteredCount = _filteredRecents.Count;
            var matchedDeck = _filteredRecents.Any(r => r.Path.EndsWith("/deck", StringComparison.Ordinal));
            if (filteredCount != 1 || !matchedDeck)
            {
                throw new InvalidOperationException(string.Format("Search filter 'dec' failed: count={0} matchedDeck={1}",
                    filteredCount, matchedDeck));
            }

            var png5 = System.IO.Path.Combine(outDir, "verify-5-recents-search.png");
            WindowCapture.CaptureWindowPng(this, png5);
            Log.Info("SelfTest Stage 2 saved " + png5);

            Log.Info(string.Format(
                "SelfTest Stage 2 summary: restored={0} activeBeforeSwitch={1} recentsCount={2} filteredCount={3} jumpListOk={4}",
                _workspaces.Count,
                _stateStore.State.ActiveWorkspace,
                recentsCount,
                filteredCount,
                _lastJumpListOk));
        }

        private async Task<BridgeSignalEvent> TriggerSignalCommandAsync(TerminalSession session, string bashCmd, int timeoutMs = 8000)
        {
            var tcs = new TaskCompletionSource<BridgeSignalEvent>(TaskCreationOptions.RunContinuationsAsynchronously);
            _selfTestSignalTcs = tcs;
            session.Connection.WriteInput(bashCmd + "\r");

            var done = await Task.WhenAny(tcs.Task, Task.Delay(timeoutMs));
            _selfTestSignalTcs = null;
            if (done != tcs.Task)
            {
                throw new TimeoutException("Timed out waiting for signal from command: " + bashCmd);
            }
            return await tcs.Task;
        }

        private async Task RunSelfTestStage3Async(string outDir)
        {
            var ws1Path = _config.CliWorkspaces.Count > 0 ? _config.CliWorkspaces[0] : "/home/edy/deck";
            var ws2Path = _config.CliWorkspaces.Count > 1 ? _config.CliWorkspaces[1] : "/home/edy/termhub";

            Log.Info("SelfTest Stage 3 (Signals & Notifications): ws1=" + ws1Path + " ws2=" + ws2Path);
            var err1 = await AddWorkspaceAsync(ws1Path, activate: true, recordRecent: false);
            var err2 = await AddWorkspaceAsync(ws2Path, activate: false, recordRecent: false);
            if (err1 != null || err2 != null)
            {
                throw new InvalidOperationException("Failed to open workspaces: " + err1 + " / " + err2);
            }
            _startupReadyTcs.TrySetResult(true);

            var ws1 = _workspaces[0];
            var ws2 = _workspaces[1];
            var s1 = ws1.ActiveSession;
            var s2 = ws2.ActiveSession;

            // Wait for both login shells & SIDs to be ready
            for (var i = 0; i < 60 && (s1.Sid <= 0 || s2.Sid <= 0); i++)
            {
                await Task.Delay(100);
            }
            if (s1.Sid <= 0 || s2.Sid <= 0)
            {
                throw new InvalidOperationException("Sessions did not start in time: s1=" + s1.Sid + " s2=" + s2.Sid);
            }

            await Task.Delay(1800);
            BringToForeground();
            await Task.Delay(400);

            if (!TaskbarFlasher.IsWindowInForeground(this))
            {
                throw new InvalidOperationException("MainWindow is not in foreground at start of Stage 3");
            }

            // =================================================================
            // Case 1: 窗口在前台且正在看该会话 -> 只更新状态点，不打扰
            // =================================================================
            Log.Info("Stage 3 Case 1: currently viewing session s1 (ws1)");
            var ev1a = await TriggerSignalCommandAsync(s1,
                "printf '%s' '{\"hook_event_name\":\"Notification\",\"notification_type\":\"permission_prompt\",\"title\":\"Claude Code\",\"message\":\"Claude needs your permission to run git status\"}' | deck hook Notification");
            await Task.Delay(350);

            if (ev1a.Sid != s1.Sid || s1.UnreadSignal != SignalKind.Approval)
            {
                throw new InvalidOperationException("Case 1 Approval failed: unread=" + s1.UnreadSignal);
            }
            if (_notifications.ActiveBannerCount != 0 || _notifications.ActiveToastCount != 0 || _notifications.IsTaskbarFlashing)
            {
                throw new InvalidOperationException(string.Format(
                    "Case 1 should not disturb: banners={0} toasts={1} flashing={2}",
                    _notifications.ActiveBannerCount, _notifications.ActiveToastCount, _notifications.IsTaskbarFlashing));
            }
            var png1a = System.IO.Path.Combine(outDir, "verify-signal-1-current-approval.png");
            WindowCapture.CaptureWindowPng(this, png1a);
            Log.Info("Stage 3 saved " + png1a);

            // Also test Stop (Done) in currently viewed session
            var ev1b = await TriggerSignalCommandAsync(s1,
                "printf '%s' '{\"hook_event_name\":\"Stop\",\"last_assistant_message\":\"已完成模块重构与单元测试\"}' | deck hook Stop");
            await Task.Delay(350);

            if (ev1b.Sid != s1.Sid || s1.UnreadSignal != SignalKind.Done)
            {
                throw new InvalidOperationException("Case 1 Done failed: unread=" + s1.UnreadSignal);
            }
            if (_notifications.ActiveBannerCount != 0 || _notifications.ActiveToastCount != 0 || _notifications.IsTaskbarFlashing)
            {
                throw new InvalidOperationException("Case 1 Done should not disturb");
            }
            var png1b = System.IO.Path.Combine(outDir, "verify-signal-1-current-done.png");
            WindowCapture.CaptureWindowPng(this, png1b);
            Log.Info("Stage 3 saved " + png1b);

            // Typing in the active terminal clears its status dot
            s1.Connection.WriteInput("true\r");
            await Task.Delay(300);
            if (s1.UnreadSignal != SignalKind.None)
            {
                throw new InvalidOperationException("Case 1 typing did not clear unread status dot: " + s1.UnreadSignal);
            }

            // =================================================================
            // Case 2: 窗口在前台但在看别的工作台 -> 窗口顶部横幅 + 侧栏徽标变色
            // =================================================================
            Log.Info("Stage 3 Case 2: viewing ws2 while signal arrives from ws1");
            SelectWorkspace(ws2);
            await Task.Delay(400);
            s2.Connection.WriteInput("pwd && ls -1 | head -n 5\r");
            await Task.Delay(600);

            var ev2a = await TriggerSignalCommandAsync(s1,
                "printf '%s' '{\"hook_event_name\":\"Notification\",\"notification_type\":\"permission_prompt\",\"title\":\"Claude Code\",\"message\":\"Claude needs your permission to edit win/MainWindow.cs\"}' | deck hook Notification");
            await Task.Delay(400);

            if (ev2a.Sid != s1.Sid || s1.UnreadSignal != SignalKind.Approval)
            {
                throw new InvalidOperationException("Case 2 Approval failed: unread=" + s1.UnreadSignal);
            }
            if (_notifications.ActiveBannerCount != 1 || _notifications.ActiveToastCount != 0 || _notifications.IsTaskbarFlashing)
            {
                throw new InvalidOperationException(string.Format(
                    "Case 2 expected 1 banner, 0 toast, no flash; got banners={0} toasts={1} flashing={2}",
                    _notifications.ActiveBannerCount, _notifications.ActiveToastCount, _notifications.IsTaskbarFlashing));
            }
            if (ws1.RootNode.BadgeSignal != SignalKind.Approval)
            {
                throw new InvalidOperationException("Case 2 sidebar workspace badge should be Approval");
            }

            var png2a = System.IO.Path.Combine(outDir, "verify-signal-2-other-workspace-banner.png");
            WindowCapture.CaptureWindowPng(this, png2a);
            Log.Info("Stage 3 saved " + png2a);

            // Verify clicking banner jumps back to ws1 / s1 and clears unread
            if (!_notifications.ClickTopBanner())
            {
                throw new InvalidOperationException("Case 2 ClickTopBanner returned false");
            }
            await Task.Delay(350);
            if (_activeWorkspace != ws1 || ws1.ActiveSession != s1 || s1.UnreadSignal != SignalKind.None || _notifications.ActiveBannerCount != 0)
            {
                throw new InvalidOperationException("Case 2 banner click did not jump/clear cleanly");
            }

            // Also verify OSC 9 Done signal from ws2 while viewing ws1
            var ev2b = await TriggerSignalCommandAsync(s2,
                "printf '\\033]9;Build and tests finished cleanly\\007'");
            await Task.Delay(400);

            if (ev2b.Sid != s2.Sid || s2.UnreadSignal != SignalKind.Done || _notifications.ActiveBannerCount != 1)
            {
                throw new InvalidOperationException(string.Format(
                    "Case 2b OSC 9 Done failed: unread={0} banners={1} source={2}",
                    s2.UnreadSignal, _notifications.ActiveBannerCount, ev2b.Source));
            }
            var png2b = System.IO.Path.Combine(outDir, "verify-signal-2b-osc-done-banner.png");
            WindowCapture.CaptureWindowPng(this, png2b);
            Log.Info("Stage 3 saved " + png2b);

            // Clear Case 2b banner & unread before Case 3
            ClearSessionUnreadSignal(s2);
            await Task.Delay(200);

            // =================================================================
            // Case 3: 窗口最小化 -> 右下角提醒 + 任务栏图标闪烁
            //         待审批不自动消失；已完成 8 秒后自动消失；点击提醒恢复并跳转
            // =================================================================
            Log.Info("Stage 3 Case 3: minimizing window and triggering Approval + Done toasts");
            SelectWorkspace(ws2);
            await Task.Delay(250);

            WindowState = WindowState.Minimized;
            await Task.Delay(600);

            if (TaskbarFlasher.IsWindowInForeground(this))
            {
                throw new InvalidOperationException("Case 3 window should not be in foreground after minimize");
            }

            // Trigger Approval in ws1 (s1) via deck hook Notification
            var ev3a = await TriggerSignalCommandAsync(s1,
                "printf '%s' '{\"hook_event_name\":\"Notification\",\"notification_type\":\"permission_prompt\",\"title\":\"Claude Code\",\"message\":\"Claude needs your permission to run scripts/install.sh\"}' | deck hook Notification");
            await Task.Delay(400);

            // Trigger Done in ws2 (s2) via deck hook Stop
            var ev3b = await TriggerSignalCommandAsync(s2,
                "printf '%s' '{\"hook_event_name\":\"Stop\",\"last_assistant_message\":\"已完成全部接口回归验证，无报错\"}' | deck hook Stop");
            await Task.Delay(600);

            if (ev3a.Sid != s1.Sid || ev3b.Sid != s2.Sid)
            {
                throw new InvalidOperationException("Case 3 signal SID mismatch");
            }
            if (_notifications.ActiveToastCount != 2 || _notifications.ActiveBannerCount != 0 || !_notifications.IsTaskbarFlashing)
            {
                throw new InvalidOperationException(string.Format(
                    "Case 3 expected 2 toasts, 0 banners, flashing=true; got toasts={0} banners={1} flashing={2}",
                    _notifications.ActiveToastCount, _notifications.ActiveBannerCount, _notifications.IsTaskbarFlashing));
            }

            // Capture bottom-right corner of desktop (includes both stacked toasts & taskbar!)
            var png3Corner = System.IO.Path.Combine(outDir, "verify-signal-3-minimized-toast.png");
            WindowCapture.CaptureDesktopPng(png3Corner, bottomRightWidth: 960, bottomRightHeight: 540);
            Log.Info("Stage 3 saved " + png3Corner);

            // Wait 8.6s to verify Done auto-dismisses after 8s while Approval stays persistent
            Log.Info("Stage 3 waiting 8.6s to verify Done auto-dismiss vs persistent Approval...");
            await Task.Delay(8600);

            if (_notifications.ActiveToastCount != 1)
            {
                throw new InvalidOperationException("Expected exactly 1 toast (Approval) after 8.6s, got " + _notifications.ActiveToastCount);
            }
            if (_notifications.ActiveToasts[0].Alert.Kind != SignalKind.Approval)
            {
                throw new InvalidOperationException("Remaining toast after 8.6s should be Approval, got " + _notifications.ActiveToasts[0].Alert.Kind);
            }
            Log.Info("Stage 3 auto-dismiss check passed: Done dismissed after 8s, Approval still persistent");

            // Click remaining Approval toast -> should restore window, stop taskbar flash, jump to ws1 / s1
            if (!_notifications.ClickTopToast())
            {
                throw new InvalidOperationException("Case 3 ClickTopToast returned false");
            }
            await Task.Delay(600);

            if (WindowState == WindowState.Minimized)
            {
                throw new InvalidOperationException("Window stayed minimized after clicking toast");
            }
            if (_activeWorkspace != ws1 || ws1.ActiveSession != s1)
            {
                throw new InvalidOperationException("Clicking toast did not jump to ws1 / s1");
            }
            if (_notifications.ActiveToastCount != 0 || _notifications.IsTaskbarFlashing || s1.UnreadSignal != SignalKind.None)
            {
                throw new InvalidOperationException(string.Format(
                    "Post-toast-click cleanup incomplete: toasts={0} flashing={1} s1Unread={2}",
                    _notifications.ActiveToastCount, _notifications.IsTaskbarFlashing, s1.UnreadSignal));
            }
            if (s2.UnreadSignal != SignalKind.Done)
            {
                throw new InvalidOperationException("Clicking s1 toast should preserve s2 unread Done status, got " + s2.UnreadSignal);
            }

            var png4 = System.IO.Path.Combine(outDir, "verify-signal-4-after-toast-click.png");
            WindowCapture.CaptureWindowPng(this, png4);
            Log.Info("Stage 3 saved " + png4);

            Log.Info(string.Format(
                "SelfTest Stage 3 ALL PASSED: flashTriggers={0} finalActive={1}",
                _notifications.TaskbarFlashTriggers,
                _activeWorkspace.RootPath));
        }

        // =====================================================================
        // Stage 4 & 5: Polish verification (TODO 6)
        // Copy/Paste (selection vs interrupt, text vs image-only), Shift+Enter,
        // Font size (Ctrl+=/Ctrl+-/Ctrl+0/Ctrl+Wheel + persist), Icon,
        // Drag-and-drop path insertion, Window position/size persistence
        // =====================================================================

        private const uint InputMouse = 0;
        private const uint InputKeyboard = 1;
        private const uint KeyEventFKeyUp = 0x0002;
        private const uint MouseEventFMove = 0x0001;
        private const uint MouseEventFLeftDown = 0x0002;
        private const uint MouseEventFLeftUp = 0x0004;
        private const uint MouseEventFWheel = 0x0800;
        private const uint MouseEventFAbsolute = 0x8000;
        private const uint MouseEventFVirtualDesk = 0x4000;
        private const int SmXVirtualScreen = 76;
        private const int SmYVirtualScreen = 77;
        private const int SmCxVirtualScreen = 78;
        private const int SmCyVirtualScreen = 79;

        [StructLayout(LayoutKind.Sequential)]
        private struct INPUT
        {
            public uint type;
            public INPUTUNION U;
        }

        [StructLayout(LayoutKind.Explicit)]
        private struct INPUTUNION
        {
            [FieldOffset(0)] public MOUSEINPUT mi;
            [FieldOffset(0)] public KEYBDINPUT ki;
            [FieldOffset(0)] public HARDWAREINPUT hi;
        }

        [StructLayout(LayoutKind.Sequential)]
        private struct MOUSEINPUT
        {
            public int dx;
            public int dy;
            public uint mouseData;
            public uint dwFlags;
            public uint time;
            public IntPtr dwExtraInfo;
        }

        [StructLayout(LayoutKind.Sequential)]
        private struct KEYBDINPUT
        {
            public ushort wVk;
            public ushort wScan;
            public uint dwFlags;
            public uint time;
            public IntPtr dwExtraInfo;
        }

        [StructLayout(LayoutKind.Sequential)]
        private struct HARDWAREINPUT
        {
            public uint uMsg;
            public ushort wParamL;
            public ushort wParamH;
        }

        [DllImport("user32.dll", SetLastError = true)]
        private static extern uint SendInput(uint nInputs, INPUT[] pInputs, int cbSize);

        [DllImport("user32.dll")]
        private static extern int GetSystemMetrics(int nIndex);

        [DllImport("user32.dll")]
        [return: MarshalAs(UnmanagedType.Bool)]
        private static extern bool SetCursorPos(int x, int y);

        private static INPUT KeyInput(ushort vk, bool keyUp)
        {
            return new INPUT
            {
                type = InputKeyboard,
                U = new INPUTUNION
                {
                    ki = new KEYBDINPUT
                    {
                        wVk = vk,
                        wScan = 0,
                        dwFlags = keyUp ? KeyEventFKeyUp : 0,
                        time = 0,
                        dwExtraInfo = IntPtr.Zero
                    }
                }
            };
        }

        private static void SendKeyChord(ushort vk, bool ctrl = false, bool shift = false, bool alt = false)
        {
            var inputs = new List<INPUT>();
            if (ctrl) inputs.Add(KeyInput((ushort)VkControl, false));
            if (shift) inputs.Add(KeyInput((ushort)VkShift, false));
            if (alt) inputs.Add(KeyInput((ushort)VkMenu, false));
            inputs.Add(KeyInput(vk, false));
            inputs.Add(KeyInput(vk, true));
            if (alt) inputs.Add(KeyInput((ushort)VkMenu, true));
            if (shift) inputs.Add(KeyInput((ushort)VkShift, true));
            if (ctrl) inputs.Add(KeyInput((ushort)VkControl, true));

            var arr = inputs.ToArray();
            var sent = SendInput((uint)arr.Length, arr, Marshal.SizeOf(typeof(INPUT)));
            if (sent != arr.Length)
            {
                throw new InvalidOperationException("SendInput sent " + sent + "/" + arr.Length + " err=" + Marshal.GetLastWin32Error());
            }
        }

        private static void SendCtrlWheelAt(int screenX, int screenY, int wheelDelta)
        {
            SetCursorPos(screenX, screenY);
            var inputs = new[]
            {
                KeyInput((ushort)VkControl, false),
                new INPUT
                {
                    type = InputMouse,
                    U = new INPUTUNION
                    {
                        mi = new MOUSEINPUT
                        {
                            dx = 0,
                            dy = 0,
                            mouseData = unchecked((uint)wheelDelta),
                            dwFlags = MouseEventFWheel,
                            time = 0,
                            dwExtraInfo = IntPtr.Zero
                        }
                    }
                },
                KeyInput((ushort)VkControl, true)
            };
            SendInput((uint)inputs.Length, inputs, Marshal.SizeOf(typeof(INPUT)));
        }

        private static void MouseDragScreen(int x1, int y1, int x2, int y2)
        {
            var vx = GetSystemMetrics(SmXVirtualScreen);
            var vy = GetSystemMetrics(SmYVirtualScreen);
            var vw = Math.Max(1, GetSystemMetrics(SmCxVirtualScreen));
            var vh = Math.Max(1, GetSystemMetrics(SmCyVirtualScreen));

            int NormX(int x) => (int)Math.Round((x - vx) * 65535.0 / Math.Max(1, vw - 1));
            int NormY(int y) => (int)Math.Round((y - vy) * 65535.0 / Math.Max(1, vh - 1));

            INPUT MouseAbs(int x, int y, uint flags) => new INPUT
            {
                type = InputMouse,
                U = new INPUTUNION
                {
                    mi = new MOUSEINPUT
                    {
                        dx = NormX(x),
                        dy = NormY(y),
                        mouseData = 0,
                        dwFlags = MouseEventFAbsolute | MouseEventFVirtualDesk | flags,
                        time = 0,
                        dwExtraInfo = IntPtr.Zero
                    }
                }
            };

            var start = new[]
            {
                MouseAbs(x1, y1, MouseEventFMove),
                MouseAbs(x1, y1, MouseEventFLeftDown)
            };
            SendInput((uint)start.Length, start, Marshal.SizeOf(typeof(INPUT)));
            Thread.Sleep(60);

            // Step smoothly so HwndTerminal registers selection drag
            for (var step = 1; step <= 6; step++)
            {
                var mx = x1 + (x2 - x1) * step / 6;
                var my = y1 + (y2 - y1) * step / 6;
                var mv = new[] { MouseAbs(mx, my, MouseEventFMove) };
                SendInput(1, mv, Marshal.SizeOf(typeof(INPUT)));
                Thread.Sleep(25);
            }

            var end = new[] { MouseAbs(x2, y2, MouseEventFLeftUp) };
            SendInput(1, end, Marshal.SizeOf(typeof(INPUT)));
        }

        private string GetSessionOutputSnapshot(TerminalSession session)
        {
            lock (_selfTestOutputs)
            {
                if (_selfTestOutputs.TryGetValue(session.Id, out var sb))
                {
                    lock (sb) return sb.ToString();
                }
            }
            return "";
        }

        private async Task<bool> WaitForSessionOutputAsync(TerminalSession session, string needle, int startOffset, int timeoutMs = 6000)
        {
            var deadline = Environment.TickCount + timeoutMs;
            while (Environment.TickCount < deadline)
            {
                var text = GetSessionOutputSnapshot(session);
                if (text.Length > startOffset && text.IndexOf(needle, startOffset, StringComparison.Ordinal) >= 0)
                {
                    return true;
                }
                await Task.Delay(80);
            }
            return false;
        }

        private async Task RunSelfTestStage4Async(string outDir)
        {
            var ws1Path = _config.CliWorkspaces.Count > 0 ? _config.CliWorkspaces[0] : "/home/edy/deck";
            Log.Info("SelfTest Stage 4 (Polish): opening workspace " + ws1Path);

            // 1. Verify Window Icon loaded
            if (Icon == null)
            {
                throw new InvalidOperationException("MainWindow.Icon is null (Deck icon not loaded)");
            }
            Log.Info(string.Format("Stage 4 icon check OK: {0}x{1}", Icon.Width, Icon.Height));

            var err = await AddWorkspaceAsync(ws1Path, activate: true, recordRecent: true);
            if (err != null) throw new InvalidOperationException("Failed to open workspace: " + err);
            _startupReadyTcs.TrySetResult(true);

            var session = _workspaces[0].ActiveSession;
            for (var i = 0; i < 60 && session.Sid <= 0; i++) await Task.Delay(100);
            if (session.Sid <= 0) throw new InvalidOperationException("Session did not start in time");

            await Task.Delay(2000);
            BringToForeground();
            FocusActiveTerminal();
            await Task.Delay(400);

            if (!TaskbarFlasher.IsWindowInForeground(this))
            {
                throw new InvalidOperationException("Stage 4 MainWindow is not in foreground");
            }

            // Verify OLE RegisterDragDrop attached to terminal HwndHost
            if (_lastDropTargetHr != 0)
            {
                throw new InvalidOperationException("OLE RegisterDragDrop failed: hr=0x" + _lastDropTargetHr.ToString("X8"));
            }
            Log.Info("Stage 4 OLE RegisterDragDrop check OK (S_OK)");

            // 2. Test Shift+Enter -> ESC+CR (0x1b 0x0d) via REAL SendInput
            Log.Info("Stage 4 testing Shift+Enter via SendInput...");
            var off = GetSessionOutputSnapshot(session).Length;
            session.Connection.WriteInput(
                "python3 -c 'import sys,tty,termios; fd=sys.stdin.fileno(); old=termios.tcgetattr(fd); tty.setraw(fd); b=sys.stdin.buffer.read(2); termios.tcsetattr(fd,termios.TCSADRAIN,old); print(\"SHIFT_ENTER_HEX=\"+b.hex())'\r");
            await Task.Delay(450);
            SendKeyChord((ushort)VkReturn, shift: true);
            if (!await WaitForSessionOutputAsync(session, "SHIFT_ENTER_HEX=1b0d", off, 5000))
            {
                throw new InvalidOperationException("Shift+Enter did not emit 1b0d! Tail: " + Tail(GetSessionOutputSnapshot(session), off));
            }
            Log.Info("Stage 4 Shift+Enter check OK (received 1b0d)");

            // 3. Test Ctrl+C with NO selection -> interrupts running process
            Log.Info("Stage 4 testing Ctrl+C (no selection -> SIGINT)...");
            off = GetSessionOutputSnapshot(session).Length;
            session.Connection.WriteInput("sleep 20; echo SHOULD_NOT_FINISH\r");
            await Task.Delay(500);
            SendKeyChord((ushort)VkC, ctrl: true);
            await Task.Delay(350);
            session.Connection.WriteInput("echo DECK_SIGINT_OK\r");
            if (!await WaitForSessionOutputAsync(session, "DECK_SIGINT_OK", off, 4000))
            {
                throw new InvalidOperationException("Ctrl+C without selection did not interrupt sleep!");
            }
            Log.Info("Stage 4 Ctrl+C interrupt (no selection) check OK");

            // 4. Test Ctrl+C WITH selection -> copies to clipboard without sending ^C
            Log.Info("Stage 4 testing Ctrl+C (with mouse selection -> copy)...");
            off = GetSessionOutputSnapshot(session).Length;
            session.Connection.WriteInput("clear && printf 'DECK_COPY_LINE_ALPHA_9988\\nDECK_COPY_LINE_BETA_7766\\nDECK_COPY_LINE_GAMMA_5544\\n'\r");
            if (!await WaitForSessionOutputAsync(session, "DECK_COPY_LINE_GAMMA_5544", off, 4000))
            {
                throw new InvalidOperationException("Failed to print copy marker lines");
            }
            await Task.Delay(350);

            var termHost = TerminalThemes.GetHwndHost(session.Control);
            if (termHost == null || termHost.Handle == IntPtr.Zero || !GetWindowRect(termHost.Handle, out var tr))
            {
                throw new InvalidOperationException("Could not get terminal HWND rect for selection test");
            }
            CopyToClipboard("CLEARED_BEFORE_COPY_TEST");
            // Drag across top lines of terminal to select the printed text
            MouseDragScreen(tr.Left + 16, tr.Top + 14, tr.Left + 460, tr.Top + 90);
            await Task.Delay(250);
            SendKeyChord((ushort)VkC, ctrl: true);
            await Task.Delay(250);

            TryReadClipboard(out var copiedText, out _);
            if (string.IsNullOrWhiteSpace(copiedText) || copiedText == "CLEARED_BEFORE_COPY_TEST")
            {
                throw new InvalidOperationException("Ctrl+C with selection did not copy text to clipboard! got='" + copiedText + "'");
            }
            Log.Info("Stage 4 Ctrl+C copy check OK: copied=" + copiedText.Replace("\r", "\\r").Replace("\n", "\\n"));

            // 5. Test Ctrl+V with text on clipboard (Windows CRLF normalized cleanly)
            Log.Info("Stage 4 testing Ctrl+V (text paste)...");
            off = GetSessionOutputSnapshot(session).Length;
            CopyToClipboard("echo DECK_PASTE_TEXT_OK\r\n");
            await Task.Delay(100);
            SendKeyChord((ushort)VkV, ctrl: true);
            if (!await WaitForSessionOutputAsync(session, "DECK_PASTE_TEXT_OK", off, 4000))
            {
                throw new InvalidOperationException("Ctrl+V text paste did not reach PTY!");
            }
            Log.Info("Stage 4 Ctrl+V text paste check OK");

            // 6. Test Ctrl+V with IMAGE-ONLY clipboard -> forwards 0x16 to Claude Code
            Log.Info("Stage 4 testing Ctrl+V (image-only -> 0x16 for Claude Code)...");
            var imgBytes = new byte[16 * 16 * 4];
            for (var i = 0; i < imgBytes.Length; i += 4)
            {
                imgBytes[i] = 0xFF;     // B
                imgBytes[i + 1] = 0x8D; // G
                imgBytes[i + 2] = 0x4C; // R
                imgBytes[i + 3] = 0xFF; // A
            }
            var bmp = BitmapSource.Create(16, 16, 96, 96, PixelFormats.Bgra32, null, imgBytes, 16 * 4);
            Clipboard.Clear();
            Clipboard.SetImage(bmp);
            await Task.Delay(120);

            TryReadClipboard(out var imgCheckText, out var imgCheckHasImage);
            if (!string.IsNullOrEmpty(imgCheckText) || !imgCheckHasImage)
            {
                throw new InvalidOperationException(string.Format(
                    "Expected image-only clipboard, got text='{0}' hasImage={1}", imgCheckText, imgCheckHasImage));
            }

            off = GetSessionOutputSnapshot(session).Length;
            session.Connection.WriteInput(
                "python3 -c 'import sys,tty,termios; fd=sys.stdin.fileno(); old=termios.tcgetattr(fd); tty.setraw(fd); b=sys.stdin.buffer.read(1); termios.tcsetattr(fd,termios.TCSADRAIN,old); print(\"IMG_CTRLV_HEX=\"+b.hex())'\r");
            await Task.Delay(450);
            SendKeyChord((ushort)VkV, ctrl: true);
            if (!await WaitForSessionOutputAsync(session, "IMG_CTRLV_HEX=16", off, 5000))
            {
                throw new InvalidOperationException("Ctrl+V with image-only clipboard did not send 0x16! Tail: " + Tail(GetSessionOutputSnapshot(session), off));
            }
            Clipboard.Clear();
            Log.Info("Stage 4 Ctrl+V image-only fallback check OK (received 0x16)");

            // 7. Test Drag-and-Drop path insertion (Explorer tree + Windows Explorer FileDrop)
            Log.Info("Stage 4 testing drag-and-drop path insertion...");
            off = GetSessionOutputSnapshot(session).Length;
            session.Connection.WriteInput("echo ");
            await Task.Delay(120);

            var treeDropData = new DataObject();
            treeDropData.SetData(TerminalDropTarget.ExplorerPathFormat, "/home/edy/deck/docs/DESIGN.md");
            var treePaths = TerminalDropTarget.ExtractPathsFromWpfData(treeDropData);
            var inserted1 = InsertPathsIntoSession(session, treePaths);
            if (inserted1 != "docs/DESIGN.md ")
            {
                throw new InvalidOperationException("Expected relative path 'docs/DESIGN.md ', got '" + inserted1 + "'");
            }

            var winDropData = new DataObject();
            winDropData.SetData(DataFormats.FileDrop, new[]
            {
                @"C:\Users\EDY\My Docs\shot 1.png",
                @"\\wsl.localhost\Ubuntu\home\edy\deck\win\MainWindow.cs"
            });
            var winPaths = TerminalDropTarget.ExtractPathsFromWpfData(winDropData);
            var inserted2 = InsertPathsIntoSession(session, winPaths);
            if (inserted2 != "'/mnt/c/Users/EDY/My Docs/shot 1.png' win/MainWindow.cs ")
            {
                throw new InvalidOperationException("Unexpected Windows FileDrop conversion: '" + inserted2 + "'");
            }
            session.Connection.WriteInput("\r");
            if (!await WaitForSessionOutputAsync(session, "/mnt/c/Users/EDY/My Docs/shot 1.png win/MainWindow.cs", off, 4000))
            {
                throw new InvalidOperationException("Dropped paths were not echoed by bash!");
            }
            Log.Info("Stage 4 drag-and-drop path insertion check OK");

            // Capture screenshot 1: terminal with verified copy/paste/Shift+Enter/drag-drop output + Deck titlebar icon
            await Task.Delay(300);
            var png1 = System.IO.Path.Combine(outDir, "verify-polish-1-keys-and-drop.png");
            WindowCapture.CaptureWindowPng(this, png1);
            Log.Info("Stage 4 saved " + png1);

            // 8. Test Font Size shortcuts (Ctrl+=, Ctrl+MouseWheel, Ctrl+-, Ctrl+0)
            Log.Info("Stage 4 testing font size zoom (Ctrl+=, Ctrl+Wheel, Ctrl+-, Ctrl+0)...");
            SendKeyChord((ushort)VkOemPlus, ctrl: true);
            await Task.Delay(180);
            SendKeyChord((ushort)VkOemPlus, ctrl: true);
            await Task.Delay(180);
            if (_terminalFontSize != 13)
            {
                throw new InvalidOperationException("Expected fontSize=13 after 2x Ctrl+=, got " + _terminalFontSize);
            }

            // Ctrl+MouseWheel up (+120 -> 14)
            GetWindowRect(termHost.Handle, out tr);
            SendCtrlWheelAt((tr.Left + tr.Right) / 2, (tr.Top + tr.Bottom) / 2, 120);
            await Task.Delay(250);
            if (_terminalFontSize != 14)
            {
                throw new InvalidOperationException("Expected fontSize=14 after Ctrl+Wheel up, got " + _terminalFontSize);
            }

            // Capture screenshot 2: enlarged 14pt font + visible "字号 14pt" badge in tab bar!
            var png2 = System.IO.Path.Combine(outDir, "verify-polish-2-font-14pt.png");
            WindowCapture.CaptureWindowPng(this, png2);
            Log.Info("Stage 4 saved " + png2);

            // Ctrl+- -> 13, Ctrl+0 -> 11, then set to 14 to test persistence into Stage 5
            SendKeyChord((ushort)VkOemMinus, ctrl: true);
            await Task.Delay(180);
            if (_terminalFontSize != 13)
            {
                throw new InvalidOperationException("Expected fontSize=13 after Ctrl+-, got " + _terminalFontSize);
            }
            SendKeyChord((ushort)Vk0, ctrl: true);
            await Task.Delay(180);
            if (_terminalFontSize != TerminalThemes.DefaultFontSize)
            {
                throw new InvalidOperationException("Expected default fontSize=11 after Ctrl+0, got " + _terminalFontSize);
            }
            // Zoom to 14pt so Stage 5 verifies font size persistence
            SetTerminalFontSize(14, showBadge: true, persist: true);
            await Task.Delay(200);
            Log.Info("Stage 4 font size checks OK (left at 14pt for restart test)");

            // 9. Move and resize window to specific non-default position/size for Stage 5 restore test
            Left = 140;
            Top = 80;
            Width = 1060;
            Height = 650;
            await Task.Delay(350);
            TrackNormalWindowBounds();
            PersistWindowState();
            PersistOpenWorkspaces();
            Log.Info(string.Format("Stage 4 saved window bounds for restart check: left={0} top={1} width={2} height={3} fontSize={4}",
                Left, Top, Width, Height, _terminalFontSize));
        }

        private async Task RunSelfTestStage5Async(string outDir)
        {
            Log.Info("SelfTest Stage 5 (Restore window position & font size): state=" + _stateStore.StatePath);
            await RestoreAndOpenInitialWorkspacesAsync(_bridge.ReadyInfo);
            _startupReadyTcs.TrySetResult(true);

            await Task.Delay(1800);
            BringToForeground();
            await Task.Delay(350);

            Log.Info(string.Format("Stage 5 restored bounds: left={0} top={1} width={2} height={3} fontSize={4}",
                Left, Top, Width, Height, _terminalFontSize));

            if (Math.Abs(Left - 140) > 6 || Math.Abs(Top - 80) > 6 ||
                Math.Abs(Width - 1060) > 6 || Math.Abs(Height - 650) > 6)
            {
                throw new InvalidOperationException(string.Format(
                    "Window bounds not restored accurately: expected (140,80,1060x650), got ({0},{1},{2}x{3})",
                    Left, Top, Width, Height));
            }

            if (_terminalFontSize != 14)
            {
                throw new InvalidOperationException("Font size not restored: expected 14, got " + _terminalFontSize);
            }

            var session = _activeWorkspace?.ActiveSession;
            if (session != null)
            {
                session.Connection.WriteInput("echo '窗口位置 (140,80,1060x650) 与字号 14pt 恢复验证 OK' && pwd\r");
                await Task.Delay(800);
            }

            var png3 = System.IO.Path.Combine(outDir, "verify-polish-3-restored-window.png");
            WindowCapture.CaptureWindowPng(this, png3);
            Log.Info("Stage 5 saved " + png3);
            Log.Info("SelfTest Stage 5 ALL PASSED");
        }

        private static string Tail(string s, int startOffset)
        {
            if (string.IsNullOrEmpty(s)) return "";
            var sub = startOffset >= 0 && startOffset < s.Length ? s.Substring(startOffset) : s;
            return sub.Length > 240 ? sub.Substring(sub.Length - 240) : sub;
        }

        private async Task RunSelfTestLegacyAsync(string outDir, string outPath)
        {
            var ws1Path = _config.CliWorkspaces.Count > 0 ? _config.CliWorkspaces[0] : "/home/edy/deck";
            var ws2Path = _config.CliWorkspaces.Count > 1 ? _config.CliWorkspaces[1] : "/home/edy/termhub";

            Log.Info("SelfTest Legacy: opening two workspaces: " + ws1Path + " & " + ws2Path);
            var err1 = await AddWorkspaceAsync(ws1Path, activate: true, recordRecent: true);
            var err2 = await AddWorkspaceAsync(ws2Path, activate: false, recordRecent: true);
            if (err1 != null || err2 != null)
            {
                throw new InvalidOperationException("Failed to open workspaces: " + err1 + " / " + err2);
            }
            _startupReadyTcs.TrySetResult(true);

            var ws1 = _workspaces[0];
            var s1Root = ws1.ActiveSession;
            await Task.Delay(2200);
            s1Root.Connection.WriteInput("echo 'Deck OK' && pwd && ls -1 | head -n 6\r");
            await Task.Delay(1000);
            await PollSessionInfoAsync();

            var png = System.IO.Path.Combine(outDir, "verify-1-terminal.png");
            WindowCapture.CaptureWindowPng(this, png);
            if (outPath.EndsWith(".png", StringComparison.OrdinalIgnoreCase))
            {
                File.Copy(png, outPath, overwrite: true);
            }
            Log.Info("SelfTest Legacy saved " + png);
        }

        private void OnClosed(object sender, EventArgs e)
        {
            _closing = true;
            _infoTimer.Stop();
            _fontBadgeTimer?.Stop();
            _notifications?.Dispose();
            ComponentDispatcher.ThreadFilterMessage -= OnThreadFilterMessage;
            _singleInstance?.SetMessageHandler(null);

            PersistWindowState();
            PersistOpenWorkspaces();

            foreach (var ws in _workspaces.ToList())
            {
                foreach (var session in ws.Sessions.ToList())
                {
                    try { session.ThemeCleanup?.Invoke(); } catch { }
                    session.ThemeCleanup = null;
                    try { session.DropTargetCleanup?.Invoke(); } catch { }
                    session.DropTargetCleanup = null;
                    try { session.Connection?.Close(); } catch { }
                    if (session.Control != null)
                    {
                        DisposeTerminalControl(session.Control);
                    }
                }
            }

            _bridge.Dispose();
        }
    }
}
