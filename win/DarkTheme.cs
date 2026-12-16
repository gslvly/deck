using System;
using System.Runtime.InteropServices;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Interop;
using System.Windows.Markup;
using System.Windows.Media;
using System.Windows.Shapes;

namespace Deck
{
    internal static partial class DarkTheme
    {
        private const int DwmwaUseImmersiveDarkMode = 20;
        private const int DwmwaUseImmersiveDarkModeBefore20H1 = 19;

        [DllImport("dwmapi.dll")]
        private static extern int DwmSetWindowAttribute(IntPtr hwnd, int attr, ref int attrValue, int attrSize);

        public static readonly FontFamily UiFont = new FontFamily("Segoe UI, Microsoft YaHei UI, Microsoft YaHei");
        public static readonly FontFamily MonoFont = new FontFamily("Cascadia Mono, Consolas, Microsoft YaHei UI");

        // Core dark palette (Windows Terminal inspired, DESIGN.md compliant)
        public static readonly Color TermBgColor = Color.FromRgb(0x0C, 0x0C, 0x0C);
        public static readonly Color ChromeBgColor = Color.FromRgb(0x14, 0x14, 0x16);
        public static readonly Color SidebarBgColor = Color.FromRgb(0x18, 0x18, 0x1B);
        public static readonly Color ElevatedBgColor = Color.FromRgb(0x22, 0x22, 0x26);
        public static readonly Color InputBgColor = Color.FromRgb(0x1D, 0x1D, 0x21);
        public static readonly Color BorderColor = Color.FromRgb(0x27, 0x27, 0x2B);
        public static readonly Color BorderStrongColor = Color.FromRgb(0x38, 0x38, 0x3E);
        public static readonly Color HoverColor = Color.FromRgb(0x25, 0x25, 0x2A);
        public static readonly Color SelectedColor = Color.FromRgb(0x2B, 0x30, 0x3A);
        public static readonly Color ActiveWorkspaceBgColor = Color.FromRgb(0x1E, 0x22, 0x2B);

        public static readonly Color TextPrimaryColor = Color.FromRgb(0xE4, 0xE4, 0xE7);
        public static readonly Color TextSecondaryColor = Color.FromRgb(0x94, 0x94, 0x9B);
        public static readonly Color TextMutedColor = Color.FromRgb(0x68, 0x68, 0x70);

        public static readonly Color FolderIconColor = Color.FromRgb(0xC9, 0xA9, 0x6E);
        public static readonly Color FileIconColor = Color.FromRgb(0x7E, 0x8A, 0x9A);

        // Exact DESIGN.md accent & status colors
        public static readonly Color AccentColor = Color.FromRgb(0x4C, 0x8D, 0xFF);      // #4C8DFF
        public static readonly Color ApprovalColor = Color.FromRgb(0xE5, 0xA5, 0x0A);    // #E5A50A
        public static readonly Color DoneColor = Color.FromRgb(0x3F, 0xB9, 0x50);        // #3FB950
        public static readonly Color DangerColor = Color.FromRgb(0xE5, 0x53, 0x4B);

        public static readonly SolidColorBrush TermBgBrush = Freeze(TermBgColor);
        public static readonly SolidColorBrush ChromeBgBrush = Freeze(ChromeBgColor);
        public static readonly SolidColorBrush SidebarBgBrush = Freeze(SidebarBgColor);
        public static readonly SolidColorBrush ElevatedBgBrush = Freeze(ElevatedBgColor);
        public static readonly SolidColorBrush InputBgBrush = Freeze(InputBgColor);
        public static readonly SolidColorBrush BorderBrush = Freeze(BorderColor);
        public static readonly SolidColorBrush BorderStrongBrush = Freeze(BorderStrongColor);
        public static readonly SolidColorBrush HoverBrush = Freeze(HoverColor);
        public static readonly SolidColorBrush SelectedBrush = Freeze(SelectedColor);
        // 侧栏有键盘焦点时的选中行：偏强调色，提示 Ctrl+C 会复制这一项
        public static readonly SolidColorBrush SelectedFocusedBrush = Freeze(Color.FromRgb(0x24, 0x36, 0x55));
        public static readonly SolidColorBrush ActiveWorkspaceBgBrush = Freeze(ActiveWorkspaceBgColor);

        public static readonly SolidColorBrush TextPrimaryBrush = Freeze(TextPrimaryColor);
        public static readonly SolidColorBrush TextSecondaryBrush = Freeze(TextSecondaryColor);
        public static readonly SolidColorBrush TextMutedBrush = Freeze(TextMutedColor);

        public static readonly SolidColorBrush FolderIconBrush = Freeze(FolderIconColor);
        public static readonly SolidColorBrush FileIconBrush = Freeze(FileIconColor);

        public static readonly SolidColorBrush AccentBrush = Freeze(AccentColor);
        public static readonly SolidColorBrush AccentSubtleBrush = Freeze(Color.FromArgb(0x2E, 0x4C, 0x8D, 0xFF));
        public static readonly SolidColorBrush ApprovalBrush = Freeze(ApprovalColor);
        public static readonly SolidColorBrush ApprovalTextBrush = Freeze(Color.FromRgb(0x14, 0x10, 0x04));
        public static readonly SolidColorBrush DoneBrush = Freeze(DoneColor);
        public static readonly SolidColorBrush DoneTextBrush = Freeze(Color.FromRgb(0x06, 0x17, 0x0B));
        public static readonly SolidColorBrush DangerBrush = Freeze(DangerColor);
        public static readonly SolidColorBrush BadgeGrayBgBrush = Freeze(Color.FromRgb(0x30, 0x30, 0x36));
        public static readonly SolidColorBrush BadgeGrayFgBrush = Freeze(Color.FromRgb(0xB4, 0xB4, 0xBC));

        // Signal banner & toast surfaces
        public static readonly SolidColorBrush ApprovalBannerBgBrush = Freeze(Color.FromRgb(0x23, 0x1D, 0x0F));
        public static readonly SolidColorBrush ApprovalBannerHoverBrush = Freeze(Color.FromRgb(0x2D, 0x25, 0x13));
        public static readonly SolidColorBrush ApprovalBannerBorderBrush = Freeze(Color.FromRgb(0x47, 0x38, 0x16));
        public static readonly SolidColorBrush ApprovalHintBrush = Freeze(Color.FromRgb(0xD6, 0xA8, 0x3A));

        public static readonly SolidColorBrush DoneBannerBgBrush = Freeze(Color.FromRgb(0x10, 0x22, 0x16));
        public static readonly SolidColorBrush DoneBannerHoverBrush = Freeze(Color.FromRgb(0x16, 0x2C, 0x1D));
        public static readonly SolidColorBrush DoneBannerBorderBrush = Freeze(Color.FromRgb(0x22, 0x45, 0x2C));
        public static readonly SolidColorBrush DoneHintBrush = Freeze(Color.FromRgb(0x63, 0xC9, 0x72));

        public static readonly SolidColorBrush ToastBgBrush = Freeze(Color.FromRgb(0x1C, 0x1C, 0x21));
        public static readonly SolidColorBrush ToastHoverBgBrush = Freeze(Color.FromRgb(0x24, 0x24, 0x2B));
        public static readonly SolidColorBrush ToastBorderBrush = Freeze(Color.FromRgb(0x38, 0x38, 0x42));
        public static readonly SolidColorBrush ToastHoverBorderBrush = Freeze(Color.FromRgb(0x4C, 0x4C, 0x58));

        private static SolidColorBrush Freeze(Color c)
        {
            var b = new SolidColorBrush(c);
            b.Freeze();
            return b;
        }

        public static void EnableDarkTitleBar(Window window)
        {
            var hwnd = new WindowInteropHelper(window).Handle;
            if (hwnd == IntPtr.Zero) return;
            var useDark = 1;
            if (DwmSetWindowAttribute(hwnd, DwmwaUseImmersiveDarkMode, ref useDark, sizeof(int)) != 0)
            {
                DwmSetWindowAttribute(hwnd, DwmwaUseImmersiveDarkModeBefore20H1, ref useDark, sizeof(int));
            }
        }

        public static FrameworkElement CreateIcon(string name, double size, Brush brush)
        {
            var canvas = new Viewbox
            {
                Width = size,
                Height = size,
                Stretch = Stretch.Uniform,
                IsHitTestVisible = false
            };

            var root = new Canvas { Width = 16, Height = 16 };
            switch (name)
            {
                case "chevron-right":
                    root.Children.Add(StrokePath("M6,4 L10,8 L6,12", brush, 1.5));
                    break;
                case "chevron-down":
                    root.Children.Add(StrokePath("M4,6 L8,10 L12,6", brush, 1.5));
                    break;
                case "folder":
                    root.Children.Add(FillPath("M1.5,3.5 H6.2 L7.7,5 H14.5 V13 H1.5 Z", brush));
                    break;
                case "folder-open":
                    root.Children.Add(StrokePath("M1.5,3.5 H6 L7.5,5 H14.5 V6.8 H3.3 L1.5,13 Z", brush, 1.2));
                    root.Children.Add(FillPath("M3.3,6.8 H14.5 L13.1,13 H1.5 Z", brush));
                    break;
                case "file":
                    root.Children.Add(StrokePath("M3.5,1.8 H9.5 L12.5,4.8 V14.2 H3.5 Z", brush, 1.2));
                    root.Children.Add(StrokePath("M9.5,1.8 V4.8 H12.5", brush, 1.2));
                    break;
                case "terminal":
                    root.Children.Add(StrokePath("M1.5,2.5 H14.5 V13.5 H1.5 Z", brush, 1.2));
                    root.Children.Add(StrokePath("M4,6 L6.3,8 L4,10 M7.6,10.5 H11.5", brush, 1.3));
                    break;
                case "plus":
                    root.Children.Add(StrokePath("M8,3 V13 M3,8 H13", brush, 1.5));
                    break;
                case "close":
                    root.Children.Add(StrokePath("M4.5,4.5 L11.5,11.5 M11.5,4.5 L4.5,11.5", brush, 1.4));
                    break;
                case "refresh":
                    root.Children.Add(StrokePath("M13,8 A5,5 0 1 1 11.4,4.3", brush, 1.3));
                    root.Children.Add(StrokePath("M12,2 V5 H9", brush, 1.3));
                    break;
                case "eye":
                    root.Children.Add(StrokePath("M1.5,8 C3.5,4.5 12.5,4.5 14.5,8 C12.5,11.5 3.5,11.5 1.5,8 Z", brush, 1.2));
                    root.Children.Add(new Ellipse
                    {
                        Width = 4,
                        Height = 4,
                        Fill = brush,
                        Margin = new Thickness(6, 6, 0, 0)
                    });
                    break;
                case "wrap":
                    root.Children.Add(StrokePath("M2,4 H14 M2,8 H11.5 A2.25,2.25 0 0 1 11.5,12.5 H8.5 M2,12.5 H5", brush, 1.3));
                    root.Children.Add(StrokePath("M10,11 L8.5,12.5 L10,14", brush, 1.3));
                    break;
                case "workspace":
                    root.Children.Add(StrokePath("M2,3 H6.5 L8,4.8 H14 V13 H2 Z", brush, 1.3));
                    break;
            }

            canvas.Child = root;
            return canvas;
        }

        private static Path StrokePath(string data, Brush stroke, double thickness)
        {
            return new Path
            {
                Data = Geometry.Parse(data),
                Stroke = stroke,
                StrokeThickness = thickness,
                StrokeStartLineCap = PenLineCap.Round,
                StrokeEndLineCap = PenLineCap.Round,
                StrokeLineJoin = PenLineJoin.Round
            };
        }

        private static Path FillPath(string data, Brush fill)
        {
            return new Path
            {
                Data = Geometry.Parse(data),
                Fill = fill
            };
        }

        public static Button CreateIconButton(string iconName, string tooltip, double boxSize = 24, double iconSize = 13)
        {
            var btn = new Button
            {
                Width = boxSize,
                Height = boxSize,
                ToolTip = tooltip,
                Cursor = Cursors.Hand,
                Focusable = false,
                Background = Brushes.Transparent,
                BorderThickness = new Thickness(0),
                Padding = new Thickness(0)
            };

            var content = CreateIcon(iconName, iconSize, TextSecondaryBrush);
            var template = new ControlTemplate(typeof(Button));
            var borderFactory = new FrameworkElementFactory(typeof(Border), "Bd");
            borderFactory.SetValue(Border.BackgroundProperty, Brushes.Transparent);
            borderFactory.SetValue(Border.CornerRadiusProperty, new CornerRadius(4));
            var cpFactory = new FrameworkElementFactory(typeof(ContentPresenter));
            cpFactory.SetValue(ContentPresenter.HorizontalAlignmentProperty, HorizontalAlignment.Center);
            cpFactory.SetValue(ContentPresenter.VerticalAlignmentProperty, VerticalAlignment.Center);
            borderFactory.AppendChild(cpFactory);
            template.VisualTree = borderFactory;

            var hoverTrigger = new Trigger { Property = UIElement.IsMouseOverProperty, Value = true };
            hoverTrigger.Setters.Add(new Setter(Border.BackgroundProperty, HoverBrush, "Bd"));
            template.Triggers.Add(hoverTrigger);

            btn.Template = template;
            btn.Content = content;
            return btn;
        }

        public static bool ShowConfirm(Window owner, string title, string message, string confirmText = "确定", bool isDanger = false)
        {
            var dlg = new Window
            {
                Title = title,
                Owner = owner,
                WindowStartupLocation = owner != null ? WindowStartupLocation.CenterOwner : WindowStartupLocation.CenterScreen,
                ResizeMode = ResizeMode.NoResize,
                SizeToContent = SizeToContent.WidthAndHeight,
                MinWidth = 360,
                MaxWidth = 480,
                Background = ElevatedBgBrush,
                Foreground = TextPrimaryBrush,
                FontFamily = UiFont,
                FontSize = 13,
                ShowInTaskbar = false
            };

            dlg.SourceInitialized += (_, __) => EnableDarkTitleBar(dlg);

            var confirmed = false;

            var root = new StackPanel { Margin = new Thickness(20, 16, 20, 16) };
            root.Children.Add(new TextBlock
            {
                Text = message,
                Foreground = TextPrimaryBrush,
                TextWrapping = TextWrapping.Wrap,
                LineHeight = 20,
                Margin = new Thickness(0, 0, 0, 18)
            });

            var buttons = new StackPanel
            {
                Orientation = Orientation.Horizontal,
                HorizontalAlignment = HorizontalAlignment.Right
            };

            var cancelBtn = CreateDialogButton("取消", false, false);
            cancelBtn.Click += (_, __) => { confirmed = false; dlg.DialogResult = false; };

            var okBtn = CreateDialogButton(confirmText, true, isDanger);
            okBtn.Margin = new Thickness(8, 0, 0, 0);
            okBtn.Click += (_, __) => { confirmed = true; dlg.DialogResult = true; };

            buttons.Children.Add(cancelBtn);
            buttons.Children.Add(okBtn);
            root.Children.Add(buttons);

            dlg.KeyDown += (_, e) =>
            {
                if (e.Key == Key.Escape) { confirmed = false; dlg.DialogResult = false; }
                else if (e.Key == Key.Enter) { confirmed = true; dlg.DialogResult = true; }
            };

            dlg.Content = root;
            dlg.ShowDialog();
            return confirmed;
        }

        private static Button CreateDialogButton(string text, bool primary, bool danger)
        {
            var bg = primary ? (danger ? DangerBrush : AccentBrush) : HoverBrush;
            var fg = primary ? Brushes.White : TextPrimaryBrush;

            var btn = new Button
            {
                Content = text,
                MinWidth = 76,
                Height = 30,
                Padding = new Thickness(14, 0, 14, 0),
                Cursor = Cursors.Hand,
                Foreground = fg,
                FontFamily = UiFont,
                FontSize = 12.5
            };

            var template = new ControlTemplate(typeof(Button));
            var bd = new FrameworkElementFactory(typeof(Border), "Bd");
            bd.SetValue(Border.BackgroundProperty, bg);
            bd.SetValue(Border.BorderBrushProperty, primary ? bg : BorderStrongBrush);
            bd.SetValue(Border.BorderThicknessProperty, new Thickness(1));
            bd.SetValue(Border.CornerRadiusProperty, new CornerRadius(4));
            var cp = new FrameworkElementFactory(typeof(ContentPresenter));
            cp.SetValue(ContentPresenter.HorizontalAlignmentProperty, HorizontalAlignment.Center);
            cp.SetValue(ContentPresenter.VerticalAlignmentProperty, VerticalAlignment.Center);
            cp.SetValue(ContentPresenter.MarginProperty, new Thickness(12, 0, 12, 0));
            bd.AppendChild(cp);
            template.VisualTree = bd;

            var hover = new Trigger { Property = UIElement.IsMouseOverProperty, Value = true };
            hover.Setters.Add(new Setter(UIElement.OpacityProperty, 0.88, "Bd"));
            template.Triggers.Add(hover);

            btn.Template = template;
            return btn;
        }
    }
}
