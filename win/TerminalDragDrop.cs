using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Runtime.InteropServices.ComTypes;
using System.Text;
using System.Windows;

namespace Deck
{
    /// <summary>
    /// Registers a Win32 OLE IDropTarget directly on Microsoft.Terminal.Wpf's native HwndHost HWND
    /// so files/folders dragged from either Deck's Explorer sidebar or Windows Explorer drop cleanly
    /// onto the terminal without being blocked by WPF HwndHost airspace.
    /// </summary>
    internal sealed class TerminalDropTarget : TerminalDropTarget.IOleDropTarget
    {
        public const string ExplorerPathFormat = "Deck.ExplorerPath";

        private const int SOk = 0;
        private const uint DropEffectNone = 0;
        private const uint DropEffectCopy = 1;
        private const short CfHDrop = 15;

        [ComImport]
        [InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
        [Guid("00000122-0000-0000-C000-000000000046")]
        internal interface IOleDropTarget
        {
            [PreserveSig]
            int DragEnter(
                [In, MarshalAs(UnmanagedType.Interface)] System.Runtime.InteropServices.ComTypes.IDataObject pDataObj,
                [In, MarshalAs(UnmanagedType.U4)] uint grfKeyState,
                [In] long pt,
                [In, Out, MarshalAs(UnmanagedType.U4)] ref uint pdwEffect);

            [PreserveSig]
            int DragOver(
                [In, MarshalAs(UnmanagedType.U4)] uint grfKeyState,
                [In] long pt,
                [In, Out, MarshalAs(UnmanagedType.U4)] ref uint pdwEffect);

            [PreserveSig]
            int DragLeave();

            [PreserveSig]
            int Drop(
                [In, MarshalAs(UnmanagedType.Interface)] System.Runtime.InteropServices.ComTypes.IDataObject pDataObj,
                [In, MarshalAs(UnmanagedType.U4)] uint grfKeyState,
                [In] long pt,
                [In, Out, MarshalAs(UnmanagedType.U4)] ref uint pdwEffect);
        }

        [DllImport("ole32.dll")]
        private static extern int RegisterDragDrop(IntPtr hwnd, IOleDropTarget pDropTarget);

        [DllImport("ole32.dll")]
        private static extern int RevokeDragDrop(IntPtr hwnd);

        [DllImport("ole32.dll")]
        private static extern void ReleaseStgMedium(ref STGMEDIUM pmedium);

        [DllImport("shell32.dll", CharSet = CharSet.Unicode)]
        private static extern uint DragQueryFileW(IntPtr hDrop, uint iFile, StringBuilder lpszFile, uint cch);

        private readonly Action<bool> _onHoverChanged;
        private readonly Action<IReadOnlyList<string>> _onPathsDropped;
        private bool _canAccept;

        private TerminalDropTarget(Action<bool> onHoverChanged, Action<IReadOnlyList<string>> onPathsDropped)
        {
            _onHoverChanged = onHoverChanged;
            _onPathsDropped = onPathsDropped;
        }

        public static Action Attach(
            IntPtr hwnd,
            Action<bool> onHoverChanged,
            Action<IReadOnlyList<string>> onPathsDropped,
            out int hresult)
        {
            hresult = -1;
            if (hwnd == IntPtr.Zero) return () => { };

            var target = new TerminalDropTarget(onHoverChanged, onPathsDropped);
            try
            {
                hresult = RegisterDragDrop(hwnd, target);
                if (hresult != SOk)
                {
                    Log.Error(string.Format("RegisterDragDrop failed on hwnd=0x{0:X}: hr=0x{1:X8}",
                        hwnd.ToInt64(), hresult));
                    return () => { };
                }

                Log.Info(string.Format("OLE RegisterDragDrop attached to terminal hwnd=0x{0:X}", hwnd.ToInt64()));
            }
            catch (Exception ex)
            {
                Log.Error("RegisterDragDrop threw exception", ex);
                return () => { };
            }

            var revoked = false;
            return () =>
            {
                if (revoked) return;
                revoked = true;
                try { _onHoverChangedSafe(onHoverChanged, false); } catch { }
                try { RevokeDragDrop(hwnd); } catch { }
            };
        }

        public static bool CanAcceptWpfData(System.Windows.IDataObject data)
        {
            if (data == null) return false;
            try
            {
                return data.GetDataPresent(ExplorerPathFormat) || data.GetDataPresent(DataFormats.FileDrop);
            }
            catch
            {
                return false;
            }
        }

        public static List<string> ExtractPathsFromWpfData(System.Windows.IDataObject data)
        {
            var result = new List<string>();
            if (data == null) return result;

            try
            {
                if (data.GetDataPresent(ExplorerPathFormat))
                {
                    var raw = data.GetData(ExplorerPathFormat);
                    if (raw is string s && !string.IsNullOrWhiteSpace(s))
                    {
                        result.Add(WslPath.Normalize(s));
                        return result;
                    }
                    if (raw is string[] arr)
                    {
                        foreach (var item in arr)
                        {
                            if (!string.IsNullOrWhiteSpace(item))
                            {
                                result.Add(WslPath.Normalize(item));
                            }
                        }
                        if (result.Count > 0) return result;
                    }
                }

                if (data.GetDataPresent(DataFormats.FileDrop))
                {
                    if (data.GetData(DataFormats.FileDrop) is string[] files)
                    {
                        foreach (var winPath in files)
                        {
                            var wsl = WslPath.FromWindowsPath(winPath);
                            if (!string.IsNullOrEmpty(wsl))
                            {
                                result.Add(wsl);
                            }
                        }
                    }
                }
            }
            catch (Exception ex)
            {
                Log.Error("Failed to extract paths from WPF drag data", ex);
            }

            return result;
        }

        public int DragEnter(
            System.Runtime.InteropServices.ComTypes.IDataObject pDataObj,
            uint grfKeyState,
            long pt,
            ref uint pdwEffect)
        {
            _canAccept = CanAcceptComData(pDataObj);
            if (_canAccept)
            {
                pdwEffect = (pdwEffect & DropEffectCopy) != 0 ? DropEffectCopy : DropEffectCopy;
                _onHoverChangedSafe(_onHoverChanged, true);
            }
            else
            {
                pdwEffect = DropEffectNone;
                _onHoverChangedSafe(_onHoverChanged, false);
            }
            return SOk;
        }

        public int DragOver(uint grfKeyState, long pt, ref uint pdwEffect)
        {
            pdwEffect = _canAccept ? DropEffectCopy : DropEffectNone;
            return SOk;
        }

        public int DragLeave()
        {
            _canAccept = false;
            _onHoverChangedSafe(_onHoverChanged, false);
            return SOk;
        }

        public int Drop(
            System.Runtime.InteropServices.ComTypes.IDataObject pDataObj,
            uint grfKeyState,
            long pt,
            ref uint pdwEffect)
        {
            _canAccept = false;
            _onHoverChangedSafe(_onHoverChanged, false);

            var paths = ExtractPathsFromComData(pDataObj);
            if (paths.Count > 0)
            {
                pdwEffect = DropEffectCopy;
                try
                {
                    _onPathsDropped?.Invoke(paths);
                }
                catch (Exception ex)
                {
                    Log.Error("TerminalDropTarget drop handler failed", ex);
                }
            }
            else
            {
                pdwEffect = DropEffectNone;
            }
            return SOk;
        }

        private static bool CanAcceptComData(System.Runtime.InteropServices.ComTypes.IDataObject comData)
        {
            if (comData == null) return false;
            try
            {
                var wpfData = new System.Windows.DataObject(comData);
                if (CanAcceptWpfData(wpfData)) return true;
            }
            catch { }

            try
            {
                var fmt = new FORMATETC
                {
                    cfFormat = CfHDrop,
                    ptd = IntPtr.Zero,
                    dwAspect = DVASPECT.DVASPECT_CONTENT,
                    lindex = -1,
                    tymed = TYMED.TYMED_HGLOBAL
                };
                return comData.QueryGetData(ref fmt) == SOk;
            }
            catch
            {
                return false;
            }
        }

        private static List<string> ExtractPathsFromComData(System.Runtime.InteropServices.ComTypes.IDataObject comData)
        {
            if (comData == null) return new List<string>();

            try
            {
                var wpfData = new System.Windows.DataObject(comData);
                var fromWpf = ExtractPathsFromWpfData(wpfData);
                if (fromWpf.Count > 0) return fromWpf;
            }
            catch (Exception ex)
            {
                Log.Error("ExtractPaths via WPF DataObject wrapper failed, trying CF_HDROP fallback", ex);
            }

            var fallback = new List<string>();
            try
            {
                var fmt = new FORMATETC
                {
                    cfFormat = CfHDrop,
                    ptd = IntPtr.Zero,
                    dwAspect = DVASPECT.DVASPECT_CONTENT,
                    lindex = -1,
                    tymed = TYMED.TYMED_HGLOBAL
                };
                if (comData.QueryGetData(ref fmt) == SOk)
                {
                    comData.GetData(ref fmt, out var medium);
                    try
                    {
                        if (medium.unionmember != IntPtr.Zero)
                        {
                            var count = DragQueryFileW(medium.unionmember, 0xFFFFFFFFu, null, 0);
                            for (uint i = 0; i < count; i++)
                            {
                                var len = DragQueryFileW(medium.unionmember, i, null, 0);
                                if (len == 0) continue;
                                var sb = new StringBuilder((int)len + 2);
                                DragQueryFileW(medium.unionmember, i, sb, (uint)sb.Capacity);
                                var wsl = WslPath.FromWindowsPath(sb.ToString());
                                if (!string.IsNullOrEmpty(wsl))
                                {
                                    fallback.Add(wsl);
                                }
                            }
                        }
                    }
                    finally
                    {
                        ReleaseStgMedium(ref medium);
                    }
                }
            }
            catch (Exception ex)
            {
                Log.Error("CF_HDROP fallback failed", ex);
            }

            return fallback;
        }

        private static void _onHoverChangedSafe(Action<bool> cb, bool hovering)
        {
            try { cb?.Invoke(hovering); } catch { }
        }
    }
}
