using System;
using System.IO;
using System.Text;

namespace Deck
{
    internal static class Log
    {
        private static readonly object Sync = new object();
        private static readonly string LogPath = Path.Combine(
            Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
            "Deck",
            "deck.log");

        public static void Info(string message)
        {
            Write("INFO", message);
        }

        public static void Error(string message, Exception ex = null)
        {
            var full = ex == null ? message : message + ": " + ex;
            Write("ERROR", full);
        }

        private static void Write(string level, string message)
        {
            var line = string.Format("[{0:yyyy-MM-dd HH:mm:ss.fff}] [{1}] {2}{3}",
                DateTime.Now, level, message, Environment.NewLine);
            lock (Sync)
            {
                try
                {
                    var dir = Path.GetDirectoryName(LogPath);
                    if (!string.IsNullOrEmpty(dir))
                    {
                        Directory.CreateDirectory(dir);
                    }
                    if (File.Exists(LogPath) && new FileInfo(LogPath).Length > 2 * 1024 * 1024)
                    {
                        var backup = LogPath + ".1";
                        if (File.Exists(backup)) File.Delete(backup);
                        File.Move(LogPath, backup);
                    }
                    File.AppendAllText(LogPath, line, Encoding.UTF8);
                }
                catch
                {
                    // Ignore logging failures
                }
            }
        }
    }
}
