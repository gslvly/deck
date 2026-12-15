using System;
using System.Collections.Generic;
using System.IO;
using System.Text;
using System.Web.Script.Serialization;

namespace Deck
{
    internal sealed class DeckConfig
    {
        public string Distro { get; set; } = "Ubuntu";
        public string Node { get; set; } = "/usr/local/bin/node";
        public string Server { get; set; } = "";
        public string Cwd { get; set; } = "~";
        public string SelfTestPng { get; set; } = "";

        public static DeckConfig Load(string[] args)
        {
            var cfg = new DeckConfig();
            var path = Path.Combine(AppDomain.CurrentDomain.BaseDirectory, "config.json");
            if (File.Exists(path))
            {
                try
                {
                    var text = File.ReadAllText(path, Encoding.UTF8);
                    var ser = new JavaScriptSerializer();
                    var map = ser.Deserialize<Dictionary<string, object>>(text);
                    if (map != null)
                    {
                        cfg.Distro = GetString(map, "distro", cfg.Distro);
                        cfg.Node = GetString(map, "node", cfg.Node);
                        cfg.Server = GetString(map, "server", cfg.Server);
                        cfg.Cwd = GetString(map, "cwd", cfg.Cwd);
                    }
                }
                catch (Exception ex)
                {
                    Log.Error("Failed to read config.json", ex);
                }
            }

            if (args != null)
            {
                foreach (var arg in args)
                {
                    if (string.IsNullOrWhiteSpace(arg)) continue;
                    if (arg.StartsWith("--cwd=", StringComparison.OrdinalIgnoreCase))
                    {
                        cfg.Cwd = arg.Substring("--cwd=".Length);
                    }
                    else if (arg.StartsWith("--selftest=", StringComparison.OrdinalIgnoreCase))
                    {
                        cfg.SelfTestPng = arg.Substring("--selftest=".Length);
                    }
                    else if (!arg.StartsWith("--", StringComparison.Ordinal))
                    {
                        cfg.Cwd = arg;
                    }
                }
            }

            if (string.IsNullOrWhiteSpace(cfg.Cwd))
            {
                cfg.Cwd = "~";
            }

            return cfg;
        }

        private static string GetString(Dictionary<string, object> map, string key, string fallback)
        {
            if (map.TryGetValue(key, out var val) && val != null)
            {
                var s = val.ToString();
                if (!string.IsNullOrWhiteSpace(s)) return s;
            }
            return fallback;
        }
    }
}
