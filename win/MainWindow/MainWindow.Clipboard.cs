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
    internal sealed partial class MainWindow
    {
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

        /// <summary>把文件（不是路径文字）放进剪贴板，别的程序粘贴得到的是文件。返回放进去的 Windows 路径。</summary>
        private string[] CopyFilesToClipboard(IEnumerable<string> wslPaths)
        {
            var winPaths = wslPaths
                .Where(p => !string.IsNullOrWhiteSpace(p))
                .Select(p => WslPath.ToWindowsPath(p, _bridge.Distro))
                .ToArray();
            if (winPaths.Length == 0) return winPaths;

            var list = new System.Collections.Specialized.StringCollection();
            list.AddRange(winPaths);
            var data = new DataObject();
            data.SetFileDropList(list);
            // DROPEFFECT_COPY：资源管理器粘贴时按复制处理，不是剪切
            data.SetData("Preferred DropEffect", new MemoryStream(BitConverter.GetBytes(1)));

            for (var attempt = 0; attempt < 4; attempt++)
            {
                try
                {
                    Clipboard.SetDataObject(data, true);
                    Log.Info("Copied files to clipboard: " + string.Join(" | ", winPaths));
                    return winPaths;
                }
                catch (COMException) when (attempt < 3)
                {
                    Thread.Sleep(15);
                }
                catch (Exception ex)
                {
                    Log.Error("Clipboard file copy failed", ex);
                    return new string[0];
                }
            }
            return new string[0];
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

        // 一个或多个短的方括号词，如 "[图片]"、"[图片][图片]"、"[Image]"、"[动画表情]"
        private static readonly System.Text.RegularExpressions.Regex ImagePlaceholderRegex =
            new System.Text.RegularExpressions.Regex(@"^(\s*\[[^\[\]\r\n]{1,12}\])+\s*$");

        /// <summary>聊天软件复制图片时随图片一起放进剪贴板的占位文字。</summary>
        internal static bool IsImagePlaceholderText(string text)
        {
            return !string.IsNullOrEmpty(text) && text.Length <= 200 && ImagePlaceholderRegex.IsMatch(text);
        }

        private static string DescribeClipboardFormats()
        {
            try
            {
                var formats = Clipboard.GetDataObject()?.GetFormats();
                return formats == null ? "(none)" : string.Join(" | ", formats);
            }
            catch (Exception ex)
            {
                return "(error: " + ex.Message + ")";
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
    }
}
