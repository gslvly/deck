using System;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Interop;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using System.Windows.Threading;
using Microsoft.Terminal.Wpf;

namespace Deck
{
    internal sealed class MainWindow : Window
    {
        private readonly DeckConfig _config;
        private readonly BridgeClient _bridge;
        private readonly BridgeTerminalConnection _connection;
        private readonly TerminalControl _terminal;
        private readonly StringBuilder _selfTestLog = new StringBuilder();

        private const int DwmwaExtendedFrameBounds = 9;
        private const int DwmwaUseImmersiveDarkMode = 20;
        private const int DwmwaUseImmersiveDarkModeBefore20H1 = 19;
        private const uint PwRenderFullContent = 2;

        [StructLayout(LayoutKind.Sequential)]
        private struct RECT
        {
            public int Left, Top, Right, Bottom;
        }

        [DllImport("dwmapi.dll")]
        private static extern int DwmSetWindowAttribute(IntPtr hwnd, int attr, ref int attrValue, int attrSize);

        [DllImport("dwmapi.dll")]
        private static extern int DwmGetWindowAttribute(IntPtr hwnd, int attr, out RECT pvAttribute, int cbAttribute);

        [DllImport("user32.dll")]
        private static extern bool GetWindowRect(IntPtr hWnd, out RECT lpRect);

        [DllImport("user32.dll")]
        private static extern IntPtr GetWindowDC(IntPtr hWnd);

        [DllImport("user32.dll")]
        private static extern int ReleaseDC(IntPtr hWnd, IntPtr hDC);

        [DllImport("user32.dll")]
        private static extern bool PrintWindow(IntPtr hWnd, IntPtr hdcBlt, uint nFlags);

        [DllImport("gdi32.dll")]
        private static extern IntPtr CreateCompatibleDC(IntPtr hdc);

        [DllImport("gdi32.dll")]
        private static extern IntPtr CreateCompatibleBitmap(IntPtr hdc, int nWidth, int nHeight);

        [DllImport("gdi32.dll")]
        private static extern IntPtr SelectObject(IntPtr hdc, IntPtr hgdiobj);

        [DllImport("gdi32.dll")]
        private static extern bool DeleteObject(IntPtr hObject);

        [DllImport("gdi32.dll")]
        private static extern bool DeleteDC(IntPtr hdc);

        public MainWindow(DeckConfig config)
        {
            _config = config;
            Title = "Deck";
            Width = 1120;
            Height = 720;
            MinWidth = 480;
            MinHeight = 320;
            WindowStartupLocation = WindowStartupLocation.CenterScreen;
            Background = new SolidColorBrush(TerminalThemes.BackgroundColor);

            _bridge = new BridgeClient(config);
            _connection = new BridgeTerminalConnection(_bridge, config.Cwd);
            _connection.SessionStarted += OnSessionStarted;
            _connection.SessionExited += OnSessionExited;
            if (!string.IsNullOrWhiteSpace(config.SelfTestPng))
            {
                _connection.TerminalOutput += (_, e) =>
                {
                    lock (_selfTestLog) { _selfTestLog.Append(e.Data); }
                };
            }

            _terminal = new TerminalControl
            {
                AutoResize = true,
                Focusable = true,
                Margin = new Thickness(4, 2, 0, 0)
            };

            var root = new Grid
            {
                Background = new SolidColorBrush(TerminalThemes.BackgroundColor)
            };
            root.Children.Add(_terminal);
            Content = root;

            SourceInitialized += OnSourceInitialized;
            Loaded += OnLoaded;
            Activated += (_, __) => { if (IsLoaded) FocusTerminal(); };
            Closed += OnClosed;
        }

        private void OnSourceInitialized(object sender, EventArgs e)
        {
            var hwnd = new WindowInteropHelper(this).Handle;
            if (hwnd == IntPtr.Zero) return;
            var useDark = 1;
            if (DwmSetWindowAttribute(hwnd, DwmwaUseImmersiveDarkMode, ref useDark, sizeof(int)) != 0)
            {
                DwmSetWindowAttribute(hwnd, DwmwaUseImmersiveDarkModeBefore20H1, ref useDark, sizeof(int));
            }
        }

        private void OnLoaded(object sender, RoutedEventArgs e)
        {
            try
            {
                _bridge.Start();
            }
            catch (Exception ex)
            {
                Log.Error("Bridge start failed", ex);
            }

            TerminalThemes.ApplyCampbell(_terminal, 11);
            if (_terminal.Columns > 0 && _terminal.Rows > 0)
            {
                _connection.Resize((uint)_terminal.Rows, (uint)_terminal.Columns);
            }
            _terminal.Connection = _connection;

            Dispatcher.BeginInvoke(DispatcherPriority.Input, new Action(FocusTerminal));
        }

        private void OnSessionStarted(SpawnResult info)
        {
            Dispatcher.BeginInvoke(new Action(() =>
            {
                Title = string.Format("Deck — {0} ({1})", info.Cwd, info.Shell);
                FocusTerminal();
            }));

            if (!string.IsNullOrWhiteSpace(_config.SelfTestPng))
            {
                Task.Run(RunSelfTestAsync);
            }
        }

        private async Task RunSelfTestAsync()
        {
            try
            {
                // Wait for shell prompt to initialize
                await Task.Delay(2000).ConfigureAwait(false);

                _connection.WriteInput("echo 'Deck 终端验证：中文显示正常' $((6*7))\r");
                await Task.Delay(700).ConfigureAwait(false);

                _connection.WriteInput("pwd && uname -sr && ls -la win scripts\r");
                await Task.Delay(700).ConfigureAwait(false);

                _connection.WriteInput("printf '\\033[32m● 已完成\\033[0m  \\033[33m● 待审批\\033[0m  \\033[34m● 强调色\\033[0m  中文与英文混排 OK\\n'\r");
                await Task.Delay(900).ConfigureAwait(false);

                string capturedText;
                lock (_selfTestLog) { capturedText = _selfTestLog.ToString(); }

                var hasChinese = capturedText.Contains("中文显示正常 42") && capturedText.Contains("已完成");
                var hasCmd = capturedText.Contains("Deck.csproj") && capturedText.Contains("install.sh");
                Log.Info(string.Format("SelfTest output check: hasChinese={0} hasCmd={1} bytes={2}",
                    hasChinese, hasCmd, capturedText.Length));

                await Dispatcher.InvokeAsync(() =>
                {
                    CaptureWindowPng(_config.SelfTestPng);
                });

                Log.Info("SelfTest screenshot saved to " + _config.SelfTestPng);

                // Verify clean exit via shell exit command
                _connection.WriteInput("exit\r");
                await Task.Delay(2500).ConfigureAwait(false);

                await Dispatcher.InvokeAsync(() =>
                {
                    if (IsLoaded)
                    {
                        Log.Info("SelfTest fallback close");
                        Close();
                    }
                });
            }
            catch (Exception ex)
            {
                Log.Error("SelfTest failed", ex);
                await Dispatcher.InvokeAsync(Close);
            }
        }

        private void CaptureWindowPng(string path)
        {
            var hwnd = new WindowInteropHelper(this).Handle;
            if (hwnd == IntPtr.Zero) throw new InvalidOperationException("Window handle is zero");

            GetWindowRect(hwnd, out var winRect);
            var w = winRect.Right - winRect.Left;
            var h = winRect.Bottom - winRect.Top;

            var cropX = 0;
            var cropY = 0;
            var cropW = w;
            var cropH = h;
            if (DwmGetWindowAttribute(hwnd, DwmwaExtendedFrameBounds, out var dwmRect, Marshal.SizeOf(typeof(RECT))) == 0
                && dwmRect.Right > dwmRect.Left && dwmRect.Bottom > dwmRect.Top)
            {
                cropX = Math.Max(0, dwmRect.Left - winRect.Left);
                cropY = Math.Max(0, dwmRect.Top - winRect.Top);
                cropW = Math.Min(w - cropX, dwmRect.Right - dwmRect.Left);
                cropH = Math.Min(h - cropY, dwmRect.Bottom - dwmRect.Top);
            }

            var windowDc = GetWindowDC(hwnd);
            var memDc = CreateCompatibleDC(windowDc);
            var hBitmap = CreateCompatibleBitmap(windowDc, w, h);
            var oldObj = SelectObject(memDc, hBitmap);
            try
            {
                PrintWindow(hwnd, memDc, PwRenderFullContent);
                var full = Imaging.CreateBitmapSourceFromHBitmap(
                    hBitmap, IntPtr.Zero, Int32Rect.Empty, BitmapSizeOptions.FromEmptyOptions());
                BitmapSource finalBmp = (cropX > 0 || cropY > 0 || cropW != w || cropH != h)
                    ? new CroppedBitmap(full, new Int32Rect(cropX, cropY, cropW, cropH))
                    : full;

                var dir = Path.GetDirectoryName(path);
                if (!string.IsNullOrEmpty(dir)) Directory.CreateDirectory(dir);

                var encoder = new PngBitmapEncoder();
                encoder.Frames.Add(BitmapFrame.Create(finalBmp));
                using (var fs = File.Create(path))
                {
                    encoder.Save(fs);
                }
            }
            finally
            {
                SelectObject(memDc, oldObj);
                DeleteObject(hBitmap);
                DeleteDC(memDc);
                ReleaseDC(hwnd, windowDc);
            }
        }

        private void OnSessionExited(int code, string signal)
        {
            Log.Info(string.Format("Session exited code={0} signal={1}", code, signal));
            Dispatcher.BeginInvoke(new Action(() =>
            {
                var normalExit = code == 0 && (string.IsNullOrEmpty(signal) || signal == "0");
                if (normalExit)
                {
                    Close();
                }
                else
                {
                    Title = string.Format("Deck — 已退出 (code {0})", code);
                }
            }));
        }

        private void FocusTerminal()
        {
            _terminal.Focus();
        }

        private void OnClosed(object sender, EventArgs e)
        {
            _connection.Close();
            _bridge.Dispose();
        }
    }
}
