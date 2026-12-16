using System;
using System.Globalization;
using System.IO;
using System.Linq;
using System.Text;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using System.Windows.Threading;

namespace Deck
{
    /// <summary>
    /// 右侧文件预览抽屉。只读、能选中复制：文本用只读 TextBox（行号单独画在左边，复制时不带），
    /// 常见图片直接显示，其他二进制只显示大小。内容经 bridge 的 read 读取；Reload 时保留滚动位置。
    /// </summary>
    internal sealed class FilePreviewPane : Border
    {
        public const int TextMaxBytes = 1 << 20;
        private const int ImageMaxBytes = 20 << 20;
        private const double ContentFontSize = 12.5;
        private static readonly string[] ImageExts = { ".png", ".jpg", ".jpeg", ".gif", ".bmp", ".ico", ".tif", ".tiff" };

        private readonly Func<string, int, bool, Task<FileReadResult>> _read;
        private readonly TextBlock _nameText;
        private readonly TextBlock _metaText;
        private readonly Button _wrapBtn;
        private readonly Border _notice;
        private readonly TextBlock _noticeText;
        private readonly Grid _textView;
        private readonly Border _gutter;
        private readonly TextBlock _gutterText;
        private readonly TranslateTransform _gutterShift = new TranslateTransform();
        private readonly TextBox _text;
        private readonly Grid _imageView;
        private readonly Image _image;
        private readonly TextBlock _message;

        private int _seq;
        private bool _wrap;
        private int _lineCount;

        public event Action CloseRequested;

        /// <summary>当前预览的 WSL 路径；没有打开时为 null。</summary>
        public string CurrentPath { get; private set; }
        public TextBox TextView => _text;
        public bool IsShowingText => _textView.Visibility == Visibility.Visible;
        public string MessageText => _message.Visibility == Visibility.Visible ? _message.Text : "";
        public bool IsShowingImage => _imageView.Visibility == Visibility.Visible && _image.Source != null;
        public string GutterText => _gutterText.Text;
        public bool IsNoticeVisible => _notice.Visibility == Visibility.Visible;
        /// <summary>最近一次加载完成（成功或失败）时递增，自测用来等待。</summary>
        public int LoadedCount { get; private set; }

        public FilePreviewPane(Func<string, int, bool, Task<FileReadResult>> read)
        {
            _read = read;
            Background = DarkTheme.TermBgBrush;

            var root = new Grid();
            root.RowDefinitions.Add(new RowDefinition { Height = new GridLength(36) });
            root.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
            root.RowDefinitions.Add(new RowDefinition { Height = new GridLength(1, GridUnitType.Star) });

            // 顶栏：图标 · 文件名 …… 行数/大小 · 换行 · 关闭
            var header = new Border
            {
                Background = DarkTheme.ChromeBgBrush,
                BorderBrush = DarkTheme.BorderBrush,
                BorderThickness = new Thickness(0, 0, 0, 1),
                Padding = new Thickness(10, 0, 4, 0)
            };
            var hg = new Grid();
            hg.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            hg.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            hg.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            hg.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            hg.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });

            var icon = DarkTheme.CreateIcon("file", 13, DarkTheme.FileIconBrush);
            icon.VerticalAlignment = VerticalAlignment.Center;
            icon.Margin = new Thickness(0, 0, 7, 0);
            hg.Children.Add(icon);

            _nameText = new TextBlock
            {
                FontSize = 12.5,
                FontWeight = FontWeights.SemiBold,
                Foreground = DarkTheme.TextPrimaryBrush,
                TextTrimming = TextTrimming.CharacterEllipsis,
                VerticalAlignment = VerticalAlignment.Center
            };
            Grid.SetColumn(_nameText, 1);
            hg.Children.Add(_nameText);

            _metaText = new TextBlock
            {
                FontSize = 11.5,
                Foreground = DarkTheme.TextMutedBrush,
                Margin = new Thickness(8, 0, 6, 0),
                VerticalAlignment = VerticalAlignment.Center
            };
            Grid.SetColumn(_metaText, 2);
            hg.Children.Add(_metaText);

            _wrapBtn = DarkTheme.CreateIconButton("wrap", "自动换行");
            _wrapBtn.Click += (_, __) => SetWrap(!_wrap);
            Grid.SetColumn(_wrapBtn, 3);
            hg.Children.Add(_wrapBtn);

            var closeBtn = DarkTheme.CreateIconButton("close", "关闭预览 (Esc)");
            closeBtn.Margin = new Thickness(2, 0, 0, 0);
            closeBtn.Click += (_, __) => CloseRequested?.Invoke();
            Grid.SetColumn(closeBtn, 4);
            hg.Children.Add(closeBtn);

            header.Child = hg;
            root.Children.Add(header);

            // 截断提示
            _noticeText = new TextBlock
            {
                FontSize = 11.5,
                Foreground = DarkTheme.ApprovalHintBrush,
                TextWrapping = TextWrapping.Wrap
            };
            _notice = new Border
            {
                Background = DarkTheme.ChromeBgBrush,
                BorderBrush = DarkTheme.BorderBrush,
                BorderThickness = new Thickness(0, 0, 0, 1),
                Padding = new Thickness(10, 4, 10, 5),
                Visibility = Visibility.Collapsed,
                Child = _noticeText
            };
            Grid.SetRow(_notice, 1);
            root.Children.Add(_notice);

            var content = new Grid();
            Grid.SetRow(content, 2);
            root.Children.Add(content);

            // 文本：左边行号（只画可见的几行，跟着 TextBox 滚动），右边只读 TextBox
            _gutterText = new TextBlock
            {
                FontFamily = DarkTheme.MonoFont,
                FontSize = ContentFontSize,
                Foreground = DarkTheme.TextMutedBrush,
                TextAlignment = TextAlignment.Right,
                LineStackingStrategy = LineStackingStrategy.BlockLineHeight,
                RenderTransform = _gutterShift,
                IsHitTestVisible = false
            };
            var gutterCanvas = new Canvas();
            gutterCanvas.Children.Add(_gutterText);
            _gutter = new Border
            {
                ClipToBounds = true,
                Background = DarkTheme.TermBgBrush,
                Child = gutterCanvas
            };

            _text = new TextBox
            {
                IsReadOnly = true,
                IsReadOnlyCaretVisible = false,
                IsUndoEnabled = false,
                AcceptsReturn = true,
                AcceptsTab = true,
                TextWrapping = TextWrapping.NoWrap,
                HorizontalScrollBarVisibility = ScrollBarVisibility.Auto,
                VerticalScrollBarVisibility = ScrollBarVisibility.Auto,
                FontFamily = DarkTheme.MonoFont,
                FontSize = ContentFontSize,
                Background = DarkTheme.TermBgBrush,
                Foreground = DarkTheme.TextPrimaryBrush,
                CaretBrush = DarkTheme.TextPrimaryBrush,
                SelectionBrush = DarkTheme.AccentBrush,
                SelectionOpacity = 0.38,
                BorderThickness = new Thickness(0),
                Padding = new Thickness(4, 6, 6, 6),
                FocusVisualStyle = null
            };
            _text.AddHandler(ScrollViewer.ScrollChangedEvent, new ScrollChangedEventHandler((_, __) => UpdateGutter()));
            _text.SizeChanged += (_, __) => UpdateGutter();

            _textView = new Grid { Visibility = Visibility.Collapsed };
            _textView.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            _textView.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            _textView.Children.Add(_gutter);
            Grid.SetColumn(_text, 1);
            _textView.Children.Add(_text);
            content.Children.Add(_textView);

            // 图片：缩到能放下为止，不放大
            _image = new Image
            {
                Stretch = Stretch.Uniform,
                StretchDirection = StretchDirection.DownOnly,
                Margin = new Thickness(12),
                HorizontalAlignment = HorizontalAlignment.Center,
                VerticalAlignment = VerticalAlignment.Center
            };
            RenderOptions.SetBitmapScalingMode(_image, BitmapScalingMode.HighQuality);
            _imageView = new Grid { Visibility = Visibility.Collapsed, Background = DarkTheme.TermBgBrush };
            _imageView.Children.Add(_image);
            content.Children.Add(_imageView);

            // 提示：二进制、空文件、读取失败
            _message = new TextBlock
            {
                FontSize = 12.5,
                Foreground = DarkTheme.TextMutedBrush,
                TextWrapping = TextWrapping.Wrap,
                TextAlignment = TextAlignment.Center,
                HorizontalAlignment = HorizontalAlignment.Center,
                VerticalAlignment = VerticalAlignment.Center,
                Margin = new Thickness(24),
                Visibility = Visibility.Collapsed
            };
            content.Children.Add(_message);

            Child = root;

            PreviewKeyDown += (_, e) =>
            {
                if (e.Key == Key.Escape)
                {
                    e.Handled = true;
                    CloseRequested?.Invoke();
                }
            };
        }

        public void Open(string path, string displayPath)
        {
            if (string.IsNullOrEmpty(path)) return;
            var same = string.Equals(path, CurrentPath, StringComparison.Ordinal);
            CurrentPath = path;
            _nameText.Text = WslPath.BaseName(path);
            _nameText.ToolTip = displayPath;
            if (!same)
            {
                _metaText.Text = "";
                _notice.Visibility = Visibility.Collapsed;
                ShowOnly(null);
            }
            _ = LoadAsync(keepScroll: same);
        }

        /// <summary>文件可能变了：重读，内容没变就什么都不动（不打断正在做的选择）。</summary>
        public void Reload()
        {
            if (CurrentPath != null) _ = LoadAsync(keepScroll: true);
        }

        /// <summary>关闭时释放内容。</summary>
        public void Clear()
        {
            _seq++;
            CurrentPath = null;
            _text.Text = "";
            _image.Source = null;
            _lineCount = 0;
            ShowOnly(null);
        }

        public void FocusContent()
        {
            if (IsShowingText) _text.Focus();
        }

        private async Task LoadAsync(bool keepScroll)
        {
            var seq = ++_seq;
            var path = CurrentPath;
            var isImage = IsImagePath(path);
            FileReadResult r;
            try
            {
                r = await _read(path, isImage ? ImageMaxBytes : TextMaxBytes, isImage);
            }
            catch (Exception ex)
            {
                if (seq != _seq) return;
                var msg = ex.Message ?? "";
                _metaText.Text = "";
                _notice.Visibility = Visibility.Collapsed;
                ShowMessage(msg.IndexOf("no such file", StringComparison.OrdinalIgnoreCase) >= 0
                    ? "文件已不存在"
                    : "读取失败：" + msg);
                LoadedCount++;
                return;
            }
            if (seq != _seq) return;

            _notice.Visibility = Visibility.Collapsed;
            if (isImage)
            {
                ShowImage(r);
            }
            else if (r.Binary)
            {
                _metaText.Text = FormatSize(r.Size);
                ShowMessage("二进制文件，不预览");
            }
            else if (r.Size == 0 && string.IsNullOrEmpty(r.Text))
            {
                _metaText.Text = "0 B";
                ShowMessage("空文件");
            }
            else
            {
                ShowText(r, keepScroll);
                if (r.Truncated)
                {
                    _noticeText.Text = string.Format("文件较大（{0}），只显示前 {1}", FormatSize(r.Size), FormatSize(TextMaxBytes));
                    _notice.Visibility = Visibility.Visible;
                }
            }
            LoadedCount++;
        }

        private void ShowText(FileReadResult r, bool keepScroll)
        {
            var text = r.Text ?? "";
            _lineCount = CountLines(text);
            _metaText.Text = string.Format("{0} 行 · {1}", _lineCount, FormatSize(r.Size));
            if (keepScroll && IsShowingText && string.Equals(text, _text.Text, StringComparison.Ordinal))
            {
                return;
            }

            var v = keepScroll ? _text.VerticalOffset : 0;
            var h = keepScroll ? _text.HorizontalOffset : 0;
            ShowOnly(_textView);
            _text.Text = text;
            UpdateGutterWidth();
            if (keepScroll)
            {
                // 换 Text 后光标回到开头，TextBox 会把它滚进视野；先同步布局再恢复，布局完再补一次
                _text.UpdateLayout();
                _text.ScrollToVerticalOffset(v);
                _text.ScrollToHorizontalOffset(h);
                Dispatcher.BeginInvoke(DispatcherPriority.Loaded, new Action(() =>
                {
                    if (Math.Abs(_text.VerticalOffset - v) > 0.5) _text.ScrollToVerticalOffset(v);
                    if (Math.Abs(_text.HorizontalOffset - h) > 0.5) _text.ScrollToHorizontalOffset(h);
                }));
            }
            else
            {
                _text.Select(0, 0);
                _text.ScrollToHome();
            }
            Dispatcher.BeginInvoke(DispatcherPriority.Loaded, new Action(UpdateGutter));
        }

        private void ShowImage(FileReadResult r)
        {
            if (r.Truncated || r.Data == null)
            {
                _metaText.Text = FormatSize(r.Size);
                ShowMessage(r.Truncated ? "图片太大，不预览" : "无法显示图片");
                return;
            }
            try
            {
                var bmp = new BitmapImage();
                using (var ms = new MemoryStream(r.Data))
                {
                    bmp.BeginInit();
                    bmp.CacheOption = BitmapCacheOption.OnLoad;
                    bmp.StreamSource = ms;
                    bmp.EndInit();
                }
                bmp.Freeze();
                _image.Source = bmp;
                _metaText.Text = string.Format("{0}×{1} · {2}", bmp.PixelWidth, bmp.PixelHeight, FormatSize(r.Size));
                ShowOnly(_imageView);
            }
            catch (Exception ex)
            {
                _metaText.Text = FormatSize(r.Size);
                ShowMessage("无法显示图片：" + ex.Message);
            }
        }

        private void ShowMessage(string text)
        {
            _message.Text = text;
            ShowOnly(_message);
        }

        private void ShowOnly(UIElement view)
        {
            _textView.Visibility = view == _textView ? Visibility.Visible : Visibility.Collapsed;
            _imageView.Visibility = view == _imageView ? Visibility.Visible : Visibility.Collapsed;
            _message.Visibility = view == _message ? Visibility.Visible : Visibility.Collapsed;
            if (view != _textView && _text.Text.Length > 0) _text.Text = "";
            if (view != _imageView) _image.Source = null;
        }

        private void SetWrap(bool wrap)
        {
            _wrap = wrap;
            _text.TextWrapping = wrap ? TextWrapping.Wrap : TextWrapping.NoWrap;
            _text.HorizontalScrollBarVisibility = wrap ? ScrollBarVisibility.Disabled : ScrollBarVisibility.Auto;
            // 换行后一行文本占多行，行号对不上，干脆不显示
            _gutter.Visibility = wrap ? Visibility.Collapsed : Visibility.Visible;
            _wrapBtn.Content = DarkTheme.CreateIcon("wrap", 13, wrap ? DarkTheme.AccentBrush : DarkTheme.TextSecondaryBrush);
            _wrapBtn.ToolTip = wrap ? "取消自动换行" : "自动换行";
            Dispatcher.BeginInvoke(DispatcherPriority.Loaded, new Action(UpdateGutter));
        }

        private void UpdateGutterWidth()
        {
            var digits = Math.Max(2, _lineCount.ToString(CultureInfo.InvariantCulture).Length);
            var ft = new FormattedText(new string('8', digits), CultureInfo.InvariantCulture, FlowDirection.LeftToRight,
                new Typeface(DarkTheme.MonoFont, FontStyles.Normal, FontWeights.Normal, FontStretches.Normal),
                ContentFontSize, Brushes.White, VisualTreeHelper.GetDpi(this).PixelsPerDip);
            var w = Math.Ceiling(ft.Width);
            _gutterText.Width = w + 10;
            _gutter.Width = w + 14;
        }

        /// <summary>只画当前可见的几行行号，位置对齐 TextBox 里第一条可见行。</summary>
        private void UpdateGutter()
        {
            if (_wrap || !IsShowingText || _lineCount <= 0)
            {
                _gutterText.Text = "";
                return;
            }
            var first = _text.GetFirstVisibleLineIndex();
            var last = _text.GetLastVisibleLineIndex();
            if (first < 0 || last < first)
            {
                _gutterText.Text = "";
                return;
            }
            var firstRect = _text.GetRectFromCharacterIndex(_text.GetCharacterIndexFromLineIndex(first));
            if (firstRect.IsEmpty) return;
            var lineHeight = firstRect.Height;
            if (last > first)
            {
                var nextRect = _text.GetRectFromCharacterIndex(_text.GetCharacterIndexFromLineIndex(first + 1));
                if (!nextRect.IsEmpty && nextRect.Top > firstRect.Top) lineHeight = nextRect.Top - firstRect.Top;
            }
            if (lineHeight <= 0) return;

            var sb = new StringBuilder();
            for (var i = first; i <= last; i++)
            {
                if (i > first) sb.Append('\n');
                sb.Append(i + 1);
            }
            _gutterText.LineHeight = lineHeight;
            _gutterText.Text = sb.ToString();
            _gutterShift.Y = firstRect.Top;
        }

        private static bool IsImagePath(string path)
        {
            var ext = System.IO.Path.GetExtension(path ?? "").ToLowerInvariant();
            return ImageExts.Contains(ext);
        }

        private static int CountLines(string text)
        {
            if (string.IsNullOrEmpty(text)) return 0;
            var n = 0;
            foreach (var c in text)
            {
                if (c == '\n') n++;
            }
            return text[text.Length - 1] == '\n' ? n : n + 1;
        }

        public static string FormatSize(long bytes)
        {
            if (bytes < 1024) return bytes + " B";
            if (bytes < 1024 * 1024) return (bytes / 1024.0).ToString("0.#", CultureInfo.InvariantCulture) + " KB";
            return (bytes / (1024.0 * 1024.0)).ToString("0.#", CultureInfo.InvariantCulture) + " MB";
        }
    }
}
