using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Runtime.InteropServices;
using System.Runtime.InteropServices.ComTypes;
using System.Text;
using System.Windows;
using System.Windows.Shell;

namespace Deck
{
    internal static class JumpListManager
    {
        public const string AppUserModelId = "Deck.Desktop";
        private const int MaxJumpItems = 12;

        [DllImport("shell32.dll", SetLastError = true)]
        private static extern int SetCurrentProcessExplicitAppUserModelID([MarshalAs(UnmanagedType.LPWStr)] string appId);

        public static void InitializeAppUserModelId()
        {
            try
            {
                var hr = SetCurrentProcessExplicitAppUserModelID(AppUserModelId);
                if (hr != 0)
                {
                    Log.Error("SetCurrentProcessExplicitAppUserModelID returned HRESULT 0x" + hr.ToString("X8"));
                }
                else
                {
                    Log.Info("AppUserModelID set to " + AppUserModelId);
                }
            }
            catch (Exception ex)
            {
                Log.Error("Failed to set AppUserModelID", ex);
            }
        }

        public static bool Update(IReadOnlyList<RecentWorkspace> recents, string wslHome, Action<string> onRemovedByUser)
        {
            var app = Application.Current;
            if (app == null) return false;

            try
            {
                var exePath = GetExePath();
                if (string.IsNullOrWhiteSpace(exePath))
                {
                    Log.Error("JumpList update skipped: cannot resolve Deck.exe path");
                    return false;
                }

                var shell32 = Environment.ExpandEnvironmentVariables(@"%SystemRoot%\System32\shell32.dll");
                var jumpList = new JumpList
                {
                    ShowFrequentCategory = false,
                    ShowRecentCategory = false
                };

                var count = 0;
                if (recents != null)
                {
                    foreach (var rec in recents)
                    {
                        if (rec == null || string.IsNullOrWhiteSpace(rec.Path)) continue;
                        if (count >= MaxJumpItems) break;

                        var norm = WslPath.Normalize(rec.Path);
                        var shortPath = WslPath.Shorten(norm, wslHome);
                        var baseName = WslPath.BaseName(norm);
                        var parentShort = WslPath.Shorten(WslPath.DirName(norm), wslHome);
                        var title = norm == "/" ? "/" : string.Format("{0}  ({1})", baseName, parentShort);

                        jumpList.JumpItems.Add(new JumpTask
                        {
                            CustomCategory = "最近工作台",
                            Title = title,
                            Description = shortPath,
                            ApplicationPath = exePath,
                            Arguments = "--open=" + Uri.EscapeDataString(norm),
                            IconResourcePath = shell32,
                            IconResourceIndex = 3
                        });
                        count++;
                    }
                }

                var rejectedCount = 0;
                jumpList.JumpItemsRejected += (_, e) =>
                {
                    for (var i = 0; i < e.RejectedItems.Count; i++)
                    {
                        rejectedCount++;
                        var item = e.RejectedItems[i] as JumpTask;
                        var reason = i < e.RejectionReasons.Count ? e.RejectionReasons[i].ToString() : "Unknown";
                        Log.Error(string.Format("JumpList item rejected: title='{0}' reason={1}", item?.Title ?? "(null)", reason));
                    }
                };

                jumpList.JumpItemsRemovedByUser += (_, e) =>
                {
                    if (onRemovedByUser == null) return;
                    foreach (var item in e.RemovedItems)
                    {
                        if (item is JumpTask task)
                        {
                            var path = ParseOpenArgument(task.Arguments);
                            if (!string.IsNullOrEmpty(path))
                            {
                                Log.Info("JumpList item removed by user: " + path);
                                onRemovedByUser(path);
                            }
                        }
                    }
                };

                JumpList.SetJumpList(app, jumpList);
                jumpList.Apply();

                Log.Info(string.Format("JumpList applied: items={0} rejected={1}", count, rejectedCount));
                return rejectedCount == 0;
            }
            catch (Exception ex)
            {
                Log.Error("Failed to update JumpList", ex);
                return false;
            }
        }

        /// <summary>
        /// Ensures a Start Menu shortcut (%APPDATA%\Microsoft\Windows\Start Menu\Programs\Deck.lnk)
        /// exists with System.AppUserModel.ID = Deck.Desktop so taskbar pinning &amp; Jump List work reliably.
        /// </summary>
        public static void EnsureStartMenuShortcut()
        {
            try
            {
                var exePath = GetExePath();
                if (string.IsNullOrWhiteSpace(exePath) || !File.Exists(exePath)) return;

                var startMenu = Path.Combine(
                    Environment.GetFolderPath(Environment.SpecialFolder.ApplicationData),
                    @"Microsoft\Windows\Start Menu\Programs");
                Directory.CreateDirectory(startMenu);
                var lnkPath = Path.Combine(startMenu, "Deck.lnk");

                var link = (IShellLinkW)new ShellLinkCoClass();
                try
                {
                    link.SetPath(exePath);
                    link.SetWorkingDirectory(Path.GetDirectoryName(exePath) ?? "");
                    link.SetDescription("Deck — WSL AI 编程工作台");
                    link.SetIconLocation(exePath, 0);

                    var propStore = (IPropertyStore)link;
                    var pkey = PKEY_AppUserModel_ID;
                    var pv = PropVariant.FromString(AppUserModelId);
                    try
                    {
                        propStore.SetValue(ref pkey, ref pv);
                        propStore.Commit();
                    }
                    finally
                    {
                        pv.Clear();
                    }

                    var persistFile = (IPersistFile)link;
                    persistFile.Save(lnkPath, true);
                    Log.Info("Start Menu shortcut ensured: " + lnkPath);
                }
                finally
                {
                    Marshal.FinalReleaseComObject(link);
                }
            }
            catch (Exception ex)
            {
                Log.Error("Failed to ensure Start Menu shortcut", ex);
            }
        }

        private static string ParseOpenArgument(string args)
        {
            if (string.IsNullOrWhiteSpace(args)) return null;
            var trimmed = args.Trim();
            const string prefix = "--open=";
            if (!trimmed.StartsWith(prefix, StringComparison.OrdinalIgnoreCase)) return null;
            var raw = trimmed.Substring(prefix.Length).Trim('"');
            try
            {
                return Uri.UnescapeDataString(raw);
            }
            catch
            {
                return raw;
            }
        }

        private static string GetExePath()
        {
            try
            {
                using (var proc = Process.GetCurrentProcess())
                {
                    return proc.MainModule?.FileName;
                }
            }
            catch
            {
                return Path.Combine(AppDomain.CurrentDomain.BaseDirectory, "Deck.exe");
            }
        }

        // =====================================================================
        // COM Interop for Start Menu Shortcut with AppUserModelID
        // =====================================================================

        private static readonly PROPERTYKEY PKEY_AppUserModel_ID = new PROPERTYKEY
        {
            fmtid = new Guid("9F4C2855-9F79-4B39-A8D0-E1D42DE1D5F3"),
            pid = 5
        };

        [ComImport]
        [Guid("00021401-0000-0000-C000-000000000046")]
        private class ShellLinkCoClass
        {
        }

        [ComImport]
        [InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
        [Guid("000214F9-0000-0000-C000-000000000046")]
        private interface IShellLinkW
        {
            void GetPath([Out, MarshalAs(UnmanagedType.LPWStr)] StringBuilder pszFile, int cchMaxPath, IntPtr pfd, uint fFlags);
            void GetIDList(out IntPtr ppidl);
            void SetIDList(IntPtr pidl);
            void GetDescription([Out, MarshalAs(UnmanagedType.LPWStr)] StringBuilder pszFile, int cchMaxName);
            void SetDescription([MarshalAs(UnmanagedType.LPWStr)] string pszName);
            void GetWorkingDirectory([Out, MarshalAs(UnmanagedType.LPWStr)] StringBuilder pszDir, int cchMaxPath);
            void SetWorkingDirectory([MarshalAs(UnmanagedType.LPWStr)] string pszDir);
            void GetArguments([Out, MarshalAs(UnmanagedType.LPWStr)] StringBuilder pszArgs, int cchMaxPath);
            void SetArguments([MarshalAs(UnmanagedType.LPWStr)] string pszArgs);
            void GetHotKey(out short wHotKey);
            void SetHotKey(short wHotKey);
            void GetShowCmd(out uint iShowCmd);
            void SetShowCmd(uint iShowCmd);
            void GetIconLocation([Out, MarshalAs(UnmanagedType.LPWStr)] StringBuilder pszIconPath, int cchIconPath, out int iIcon);
            void SetIconLocation([MarshalAs(UnmanagedType.LPWStr)] string pszIconPath, int iIcon);
            void SetRelativePath([MarshalAs(UnmanagedType.LPWStr)] string pszPathRel, uint dwReserved);
            void Resolve(IntPtr hwnd, uint fFlags);
            void SetPath([MarshalAs(UnmanagedType.LPWStr)] string pszFile);
        }

        [StructLayout(LayoutKind.Sequential, Pack = 4)]
        private struct PROPERTYKEY
        {
            public Guid fmtid;
            public uint pid;
        }

        [StructLayout(LayoutKind.Explicit)]
        private struct PropVariant
        {
            [FieldOffset(0)] public ushort vt;
            [FieldOffset(8)] public IntPtr ptrVal;

            private const ushort VT_LPWSTR = 31;

            public static PropVariant FromString(string value)
            {
                return new PropVariant
                {
                    vt = VT_LPWSTR,
                    ptrVal = Marshal.StringToCoTaskMemUni(value ?? "")
                };
            }

            public void Clear()
            {
                PropVariantClear(ref this);
            }

            [DllImport("ole32.dll")]
            private static extern int PropVariantClear(ref PropVariant pvar);
        }

        [ComImport]
        [InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
        [Guid("886D8EEB-8CF2-4446-8D02-CDBA1DBDCF99")]
        private interface IPropertyStore
        {
            uint GetCount(out uint cProps);
            uint GetAt(uint iProp, out PROPERTYKEY pkey);
            uint GetValue(ref PROPERTYKEY key, out PropVariant pv);
            uint SetValue(ref PROPERTYKEY key, ref PropVariant pv);
            uint Commit();
        }
    }
}
