using System;
using System.Collections.Generic;
using System.IO;
using System.Runtime.InteropServices;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Controls.Primitives;
using System.Windows.Interop;
using System.Windows.Media;
using System.Windows.Media.Imaging;

namespace Deck
{
    internal static class WindowCapture
    {
        private const int DwmwaExtendedFrameBounds = 9;
        private const uint PwRenderFullContent = 2;
        private const int SmCxScreen = 0;
        private const int SmCyScreen = 1;
        private const uint SrcCopy = 0x00CC0020;
        private const uint CaptureBlt = 0x40000000;

        [StructLayout(LayoutKind.Sequential)]
        private struct RECT
        {
            public int Left, Top, Right, Bottom;
        }

        [DllImport("dwmapi.dll")]
        private static extern int DwmGetWindowAttribute(IntPtr hwnd, int attr, out RECT pvAttribute, int cbAttribute);

        [DllImport("user32.dll")]
        private static extern bool GetWindowRect(IntPtr hWnd, out RECT lpRect);

        [DllImport("user32.dll")]
        private static extern IntPtr GetWindowDC(IntPtr hWnd);

        [DllImport("user32.dll")]
        private static extern IntPtr GetDC(IntPtr hWnd);

        [DllImport("user32.dll")]
        private static extern int GetSystemMetrics(int nIndex);

        [DllImport("user32.dll")]
        private static extern int ReleaseDC(IntPtr hWnd, IntPtr hDC);

        [DllImport("user32.dll")]
        private static extern bool PrintWindow(IntPtr hWnd, IntPtr hdcBlt, uint nFlags);

        [DllImport("gdi32.dll")]
        private static extern bool BitBlt(
            IntPtr hdcDest, int nXDest, int nYDest, int nWidth, int nHeight,
            IntPtr hdcSrc, int nXSrc, int nYSrc, uint dwRop);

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

        public static void CaptureWindowPng(Window window, string path, ContextMenu openPopup = null)
        {
            var hwnd = new WindowInteropHelper(window).Handle;
            if (hwnd == IntPtr.Zero) throw new InvalidOperationException("Window handle is zero");

            GetWindowRect(hwnd, out var winRect);
            var w = Math.Max(1, winRect.Right - winRect.Left);
            var h = Math.Max(1, winRect.Bottom - winRect.Top);

            var cropX = 0;
            var cropY = 0;
            var cropW = w;
            var cropH = h;
            var frameRect = winRect;
            if (DwmGetWindowAttribute(hwnd, DwmwaExtendedFrameBounds, out var dwmRect, Marshal.SizeOf(typeof(RECT))) == 0
                && dwmRect.Right > dwmRect.Left && dwmRect.Bottom > dwmRect.Top)
            {
                frameRect = dwmRect;
                cropX = Math.Max(0, dwmRect.Left - winRect.Left);
                cropY = Math.Max(0, dwmRect.Top - winRect.Top);
                cropW = Math.Min(w - cropX, dwmRect.Right - dwmRect.Left);
                cropH = Math.Min(h - cropY, dwmRect.Bottom - dwmRect.Top);
            }

            // 1. Capture DWM non-client frame + DXGI HwndHost child windows via PrintWindow
            var printBmp = CaptureHwndBitmap(hwnd, w, h, cropX, cropY, cropW, cropH);

            // 2. Render WPF visual tree via RenderTargetBitmap (PrintWindow leaves WPF D3D9 surface white)
            var source = PresentationSource.FromVisual(window);
            var dpiX = 96.0 * (source?.CompositionTarget?.TransformToDevice.M11 ?? 1.0);
            var dpiY = 96.0 * (source?.CompositionTarget?.TransformToDevice.M22 ?? 1.0);
            var scaleX = dpiX / 96.0;
            var scaleY = dpiY / 96.0;

            var visual = new DrawingVisual();
            using (var dc = visual.RenderOpen())
            {
                // Base: PrintWindow (provides real DWM dark title bar & border)
                dc.DrawImage(printBmp, new Rect(0, 0, cropW, cropH));

                // Draw WPF client area content on top of client region
                if (window.Content is FrameworkElement contentEl && contentEl.ActualWidth > 0 && contentEl.ActualHeight > 0)
                {
                    var cw = Math.Max(1, (int)Math.Round(contentEl.ActualWidth * scaleX));
                    var ch = Math.Max(1, (int)Math.Round(contentEl.ActualHeight * scaleY));
                    var wpfBmp = new RenderTargetBitmap(cw, ch, dpiX, dpiY, PixelFormats.Pbgra32);
                    wpfBmp.Render(contentEl);

                    var clientScreen = contentEl.PointToScreen(new Point(0, 0));
                    var clientX = clientScreen.X - frameRect.Left;
                    var clientY = clientScreen.Y - frameRect.Top;
                    dc.DrawImage(wpfBmp, new Rect(clientX, clientY, cw, ch));

                    // Composite visible HwndHost (DXGI TerminalContainer) regions back from PrintWindow
                    var hosts = new List<HwndHost>();
                    FindVisibleHwndHosts(contentEl, hosts);
                    foreach (var host in hosts)
                    {
                        if (host.Handle == IntPtr.Zero) continue;
                        if (!GetWindowRect(host.Handle, out var hr)) continue;
                        var rx = Math.Max(0, hr.Left - frameRect.Left);
                        var ry = Math.Max(0, hr.Top - frameRect.Top);
                        var rw = Math.Min(cropW - rx, hr.Right - hr.Left);
                        var rh = Math.Min(cropH - ry, hr.Bottom - hr.Top);
                        if (rw > 0 && rh > 0)
                        {
                            var slice = new CroppedBitmap(printBmp, new Int32Rect(rx, ry, rw, rh));
                            dc.DrawImage(slice, new Rect(rx, ry, rw, rh));
                        }
                    }
                }

                // Draw open ContextMenu popup if present
                if (openPopup != null && openPopup.IsOpen && openPopup.ActualWidth > 0 && openPopup.ActualHeight > 0)
                {
                    var pw = Math.Max(1, (int)Math.Round(openPopup.ActualWidth * scaleX));
                    var ph = Math.Max(1, (int)Math.Round(openPopup.ActualHeight * scaleY));
                    var popBmp = new RenderTargetBitmap(pw, ph, dpiX, dpiY, PixelFormats.Pbgra32);
                    popBmp.Render(openPopup);
                    var popScreen = openPopup.PointToScreen(new Point(0, 0));
                    var px = popScreen.X - frameRect.Left;
                    var py = popScreen.Y - frameRect.Top;
                    dc.DrawImage(popBmp, new Rect(px, py, pw, ph));
                }
            }

            var composed = new RenderTargetBitmap(cropW, cropH, 96, 96, PixelFormats.Pbgra32);
            composed.Render(visual);
            SavePng(composed, path);
        }

        /// <summary>按屏幕上实际看到的样子截取窗口区域（包含盖在窗口上的提醒卡片等其他顶层窗口）。</summary>
        public static void CaptureWindowAreaFromScreenPng(Window window, string path)
        {
            var hwnd = new WindowInteropHelper(window).Handle;
            if (hwnd == IntPtr.Zero) throw new InvalidOperationException("Window handle is zero");
            if (DwmGetWindowAttribute(hwnd, DwmwaExtendedFrameBounds, out var r, Marshal.SizeOf(typeof(RECT))) != 0 ||
                r.Right <= r.Left || r.Bottom <= r.Top)
            {
                GetWindowRect(hwnd, out r);
            }
            var w = Math.Max(1, r.Right - r.Left);
            var h = Math.Max(1, r.Bottom - r.Top);

            var screenDc = GetDC(IntPtr.Zero);
            var memDc = CreateCompatibleDC(screenDc);
            var hBitmap = CreateCompatibleBitmap(screenDc, w, h);
            var oldObj = SelectObject(memDc, hBitmap);
            try
            {
                BitBlt(memDc, 0, 0, w, h, screenDc, r.Left, r.Top, SrcCopy | CaptureBlt);
                var bmp = Imaging.CreateBitmapSourceFromHBitmap(
                    hBitmap, IntPtr.Zero, Int32Rect.Empty, BitmapSizeOptions.FromEmptyOptions());
                SavePng(bmp, path);
            }
            finally
            {
                SelectObject(memDc, oldObj);
                DeleteObject(hBitmap);
                DeleteDC(memDc);
                ReleaseDC(IntPtr.Zero, screenDc);
            }
        }

        public static void CaptureDesktopPng(string path, int bottomRightWidth = 0, int bottomRightHeight = 0)
        {
            var screenW = Math.Max(1, GetSystemMetrics(SmCxScreen));
            var screenH = Math.Max(1, GetSystemMetrics(SmCyScreen));

            var w = bottomRightWidth > 0 ? Math.Min(screenW, bottomRightWidth) : screenW;
            var h = bottomRightHeight > 0 ? Math.Min(screenH, bottomRightHeight) : screenH;
            var x = screenW - w;
            var y = screenH - h;

            var screenDc = GetDC(IntPtr.Zero);
            var memDc = CreateCompatibleDC(screenDc);
            var hBitmap = CreateCompatibleBitmap(screenDc, w, h);
            var oldObj = SelectObject(memDc, hBitmap);
            try
            {
                BitBlt(memDc, 0, 0, w, h, screenDc, x, y, SrcCopy | CaptureBlt);
                var bmp = Imaging.CreateBitmapSourceFromHBitmap(
                    hBitmap, IntPtr.Zero, Int32Rect.Empty, BitmapSizeOptions.FromEmptyOptions());
                SavePng(bmp, path);
            }
            finally
            {
                SelectObject(memDc, oldObj);
                DeleteObject(hBitmap);
                DeleteDC(memDc);
                ReleaseDC(IntPtr.Zero, screenDc);
            }
        }

        private static BitmapSource CaptureHwndBitmap(IntPtr hwnd, int w, int h, int cropX, int cropY, int cropW, int cropH)
        {
            var windowDc = GetWindowDC(hwnd);
            var memDc = CreateCompatibleDC(windowDc);
            var hBitmap = CreateCompatibleBitmap(windowDc, w, h);
            var oldObj = SelectObject(memDc, hBitmap);
            try
            {
                PrintWindow(hwnd, memDc, PwRenderFullContent);
                var full = Imaging.CreateBitmapSourceFromHBitmap(
                    hBitmap, IntPtr.Zero, Int32Rect.Empty, BitmapSizeOptions.FromEmptyOptions());
                return (cropX > 0 || cropY > 0 || cropW != w || cropH != h)
                    ? (BitmapSource)new CroppedBitmap(full, new Int32Rect(cropX, cropY, cropW, cropH))
                    : full;
            }
            finally
            {
                SelectObject(memDc, oldObj);
                DeleteObject(hBitmap);
                DeleteDC(memDc);
                ReleaseDC(hwnd, windowDc);
            }
        }

        private static void FindVisibleHwndHosts(DependencyObject parent, List<HwndHost> results)
        {
            if (parent == null) return;
            if (parent is UIElement ui && ui.Visibility != Visibility.Visible) return;

            if (parent is HwndHost host)
            {
                results.Add(host);
                return;
            }

            var count = VisualTreeHelper.GetChildrenCount(parent);
            for (var i = 0; i < count; i++)
            {
                FindVisibleHwndHosts(VisualTreeHelper.GetChild(parent, i), results);
            }
        }

        private static void SavePng(BitmapSource bmp, string path)
        {
            var dir = Path.GetDirectoryName(path);
            if (!string.IsNullOrEmpty(dir)) Directory.CreateDirectory(dir);

            var encoder = new PngBitmapEncoder();
            encoder.Frames.Add(BitmapFrame.Create(bmp));
            using (var fs = File.Create(path))
            {
                encoder.Save(fs);
            }
        }
    }
}
