using System;
using System.Collections.Generic;
using System.Windows;
using System.Windows.Interop;
using System.Windows.Media;
using Microsoft.Terminal.Wpf;

namespace Deck
{
    internal static class TerminalThemes
    {
        public const short DefaultFontSize = 11;
        public const short MinFontSize = 8;
        public const short MaxFontSize = 28;

        public static readonly Color BackgroundColor = Color.FromRgb(0x0C, 0x0C, 0x0C);

        private static readonly string[] PreferredFonts =
        {
            "MesloLGS Nerd Font Mono",
            "Cascadia Mono",
            "Consolas"
        };

        // Win32 COLORREF is 0x00BBGGRR
        private static uint ColorRef(byte r, byte g, byte b)
        {
            return (uint)(r | (g << 8) | (b << 16));
        }

        public static string PickFontFamily()
        {
            var available = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
            foreach (var ff in Fonts.SystemFontFamilies)
            {
                available.Add(ff.Source);
            }

            foreach (var font in PreferredFonts)
            {
                if (available.Contains(font))
                {
                    return font;
                }
            }

            return "Consolas";
        }

        public static TerminalTheme CreateCampbell()
        {
            return new TerminalTheme
            {
                DefaultBackground = ColorRef(0x0C, 0x0C, 0x0C),
                DefaultForeground = ColorRef(0xCC, 0xCC, 0xCC),
                DefaultSelectionBackground = ColorRef(0x26, 0x4F, 0x78),
                CursorStyle = CursorStyle.BlinkingBar,
                ColorTable = new[]
                {
                    ColorRef(0x0C, 0x0C, 0x0C), // 0 Black
                    ColorRef(0xC5, 0x0F, 0x1F), // 1 Red
                    ColorRef(0x13, 0xA1, 0x0E), // 2 Green
                    ColorRef(0xC1, 0x9C, 0x00), // 3 Yellow
                    ColorRef(0x00, 0x37, 0xDA), // 4 Blue
                    ColorRef(0x88, 0x17, 0x98), // 5 Purple
                    ColorRef(0x3A, 0x96, 0xDD), // 6 Cyan
                    ColorRef(0xCC, 0xCC, 0xCC), // 7 White
                    ColorRef(0x76, 0x76, 0x76), // 8 Bright Black
                    ColorRef(0xE7, 0x48, 0x56), // 9 Bright Red
                    ColorRef(0x16, 0xC6, 0x0C), // 10 Bright Green
                    ColorRef(0xF9, 0xF1, 0xA5), // 11 Bright Yellow
                    ColorRef(0x3B, 0x78, 0xFF), // 12 Bright Blue
                    ColorRef(0xB4, 0x00, 0x9E), // 13 Bright Purple
                    ColorRef(0x61, 0xD6, 0xD6), // 14 Bright Cyan
                    ColorRef(0xF2, 0xF2, 0xF2)  // 15 Bright White
                }
            };
        }

        public static void ApplyCampbell(TerminalControl terminal, short fontSize = DefaultFontSize)
        {
            var font = PickFontFamily();
            Log.Info(string.Format("Applying Campbell theme with font '{0}' size {1}", font, fontSize));
            terminal.SetTheme(CreateCampbell(), font, fontSize, BackgroundColor);
        }

        public static HwndHost GetHwndHost(TerminalControl terminal)
        {
            return FindHwndHost(terminal);
        }

        public static bool IsReady(TerminalControl terminal)
        {
            var host = FindHwndHost(terminal);
            return host != null && host.Handle != IntPtr.Zero;
        }

        /// <summary>
        /// Applies Campbell theme and Nerd Font only after the underlying HwndHost
        /// (TerminalContainer.BuildWindowCore) has created its native terminal handle.
        /// Calling SetTheme before the HWND exists is a silent no-op in Microsoft.Terminal.Wpf.
        /// </summary>
        public static Action ApplyCampbellWhenReady(
            TerminalControl terminal,
            Func<short> getFontSize,
            Action<HwndHost, short> onApplied = null)
        {
            if (terminal == null) return () => { };

            var done = false;
            RoutedEventHandler onLoaded = null;
            DependencyPropertyChangedEventHandler onVisible = null;
            SizeChangedEventHandler onSize = null;
            EventHandler onLayout = null;

            void Detach()
            {
                if (onLoaded != null) terminal.Loaded -= onLoaded;
                if (onVisible != null) terminal.IsVisibleChanged -= onVisible;
                if (onSize != null) terminal.SizeChanged -= onSize;
                if (onLayout != null) terminal.LayoutUpdated -= onLayout;
            }

            bool TryApply()
            {
                if (done) return true;
                var host = FindHwndHost(terminal);
                if (host == null || host.Handle == IntPtr.Zero) return false;

                done = true;
                Detach();
                var fontSize = getFontSize != null ? getFontSize() : DefaultFontSize;
                ApplyCampbell(terminal, fontSize);
                onApplied?.Invoke(host, fontSize);
                return true;
            }

            if (TryApply())
            {
                return () => { };
            }

            onLoaded = (_, __) => TryApply();
            onVisible = (_, __) => TryApply();
            onSize = (_, __) => TryApply();
            onLayout = (_, __) => TryApply();

            terminal.Loaded += onLoaded;
            terminal.IsVisibleChanged += onVisible;
            terminal.SizeChanged += onSize;
            terminal.LayoutUpdated += onLayout;

            return () =>
            {
                done = true;
                Detach();
            };
        }

        private static HwndHost FindHwndHost(DependencyObject parent)
        {
            if (parent == null) return null;
            if (parent is HwndHost host) return host;

            var count = VisualTreeHelper.GetChildrenCount(parent);
            for (var i = 0; i < count; i++)
            {
                var found = FindHwndHost(VisualTreeHelper.GetChild(parent, i));
                if (found != null) return found;
            }
            return null;
        }
    }
}
