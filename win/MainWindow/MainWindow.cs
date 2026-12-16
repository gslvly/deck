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
    internal sealed partial class MainWindow : Window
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
        private static extern bool TranslateMessage(ref MSG lpMsg);

        [DllImport("user32.dll")]
        private static extern IntPtr DispatchMessage(ref MSG lpMsg);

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
        private ScrollViewer _treeScroll;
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
        private NotificationManager _notifications;
        private Border _pendingPill;
        private Ellipse _pendingPillDot;
        private TextBlock _pendingPillText;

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
            _notifications = new NotificationManager(this, GetInAppAlertAnchor, OnNotificationAction);

            SourceInitialized += (_, __) =>
            {
                DarkTheme.EnableDarkTitleBar(this);
                if (_restoreMaximized)
                {
                    _restoreMaximized = false;
                    WindowState = WindowState.Maximized;
                }
            };
            LocationChanged += (_, __) =>
            {
                TrackNormalWindowBounds();
                _notifications?.Reposition();
            };
            SizeChanged += (_, __) =>
            {
                TrackNormalWindowBounds();
                _notifications?.Reposition();
            };
            StateChanged += (_, __) =>
            {
                if (WindowState != WindowState.Minimized)
                {
                    _wasMaximizedBeforeMinimize = WindowState == WindowState.Maximized;
                }
                TrackNormalWindowBounds();
                _notifications?.Reposition();
                ScheduleAlertPlacementSync();
            };
            Deactivated += OnWindowDeactivated;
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

            // 信号提醒不再占用顶部通栏：窗口在前台时显示在终端区右上角（见 NotificationManager）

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
            root.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star), MinWidth = 320 });

            _sidebarElement = BuildSidebar();
            Grid.SetColumn(_sidebarElement, 0);
            root.Children.Add(_sidebarElement);

            _splitterElement = BuildSplitter();
            Grid.SetColumn(_splitterElement, 1);
            root.Children.Add(_splitterElement);

            var mainPane = BuildSessionArea();
            Grid.SetColumn(mainPane, 2);
            root.Children.Add(mainPane);

            BuildPreviewColumns(root);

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
    }
}
