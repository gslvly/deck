using System;
using System.Diagnostics;
using System.IO;
using Microsoft.Win32;

namespace Deck
{
    /// <summary>
    /// 资源管理器右键「使用 Deck 打开」：文件夹上右键、文件夹空白处右键都有。
    /// 写在 HKCU\Software\Classes 下，不需要管理员。命令是 "Deck.exe" "%V"，
    /// 再次启动会经命名管道把目录转给已在运行的 Deck（已是工作台就切过去，不是就新建）。
    /// Windows 11 新菜单里在「显示更多选项」下面；切回经典菜单的直接在第一层。
    /// </summary>
    internal static class ExplorerContextMenu
    {
        public const string VerbKeyName = "Deck";
        public const string MenuText = "使用 Deck 打开";

        private static readonly string[] ParentKeys =
        {
            @"Directory\shell",
            @"Directory\Background\shell"
        };

        /// <summary>每次启动调用：值不对（首次、Deck.exe 换了位置）才写注册表。</summary>
        public static void Ensure()
        {
            try
            {
                var exePath = GetExePath();
                if (string.IsNullOrWhiteSpace(exePath) || !File.Exists(exePath)) return;

                using (var classes = Registry.CurrentUser.CreateSubKey(@"Software\Classes"))
                {
                    if (classes == null) return;
                    if (Ensure(classes, exePath))
                    {
                        Log.Info("Explorer context menu registered: " + exePath);
                    }
                }
            }
            catch (Exception ex)
            {
                Log.Error("Failed to register Explorer context menu", ex);
            }
        }

        /// <summary>在给定的 Classes 根下写菜单项，有改动返回 true。单独拆出来方便测试时写到别的键下。</summary>
        public static bool Ensure(RegistryKey classesRoot, string exePath)
        {
            var command = "\"" + exePath + "\" \"%V\"";
            var icon = "\"" + exePath + "\"";
            var changed = false;

            foreach (var parent in ParentKeys)
            {
                using (var verb = classesRoot.CreateSubKey(parent + @"\" + VerbKeyName))
                {
                    changed |= SetIfDifferent(verb, "", MenuText);
                    changed |= SetIfDifferent(verb, "Icon", icon);
                    using (var cmd = verb.CreateSubKey("command"))
                    {
                        changed |= SetIfDifferent(cmd, "", command);
                    }
                }
            }

            return changed;
        }

        private static bool SetIfDifferent(RegistryKey key, string name, string value)
        {
            if (string.Equals(key.GetValue(name) as string, value, StringComparison.Ordinal)) return false;
            key.SetValue(name, value, RegistryValueKind.String);
            return true;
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
    }
}
