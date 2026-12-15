using System;
using System.Collections;
using System.Collections.Generic;
using System.IO;
using System.Text;
using System.Web.Script.Serialization;

namespace Deck
{
    internal sealed class DeckConfig
    {
        public string Distro { get; set; } = "Ubuntu";
        public string Bridge { get; set; } = "~/.local/bin/deck";
        public string Cwd { get; set; } = "~";
        public List<string> Workspaces { get; set; } = new List<string>();
        public string SelfTestOut { get; set; } = "";

        public bool IsSelfTest => !string.IsNullOrWhiteSpace(SelfTestOut);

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
                        cfg.Bridge = GetString(map, "bridge", cfg.Bridge);
                        cfg.Cwd = GetString(map, "cwd", cfg.Cwd);

                        if (map.TryGetValue("workspaces", out var wsObj) && wsObj is IEnumerable wsEnum && !(wsObj is string))
                        {
                            foreach (var item in wsEnum)
                            {
                                var s = item?.ToString()?.Trim();
                                if (!string.IsNullOrWhiteSpace(s))
                                {
                                    cfg.Workspaces.Add(s);
                                }
                            }
                        }
                    }
                }
                catch (Exception ex)
                {
                    Log.Error("Failed to read config.json", ex);
                }
            }

            var cliWorkspaces = new List<string>();
            if (args != null)
            {
                foreach (var arg in args)
                {
                    if (string.IsNullOrWhiteSpace(arg)) continue;
                    if (arg.StartsWith("--cwd=", StringComparison.OrdinalIgnoreCase))
                    {
                        var v = arg.Substring("--cwd=".Length).Trim();
                        if (!string.IsNullOrWhiteSpace(v)) cliWorkspaces.Add(v);
                    }
                    else if (arg.StartsWith("--distro=", StringComparison.OrdinalIgnoreCase))
                    {
                        var v = arg.Substring("--distro=".Length).Trim();
                        if (!string.IsNullOrWhiteSpace(v)) cfg.Distro = v;
                    }
                    else if (arg.StartsWith("--bridge=", StringComparison.OrdinalIgnoreCase))
                    {
                        var v = arg.Substring("--bridge=".Length).Trim();
                        if (!string.IsNullOrWhiteSpace(v)) cfg.Bridge = v;
                    }
                    else if (arg.StartsWith("--selftest=", StringComparison.OrdinalIgnoreCase))
                    {
                        cfg.SelfTestOut = arg.Substring("--selftest=".Length).Trim();
                    }
                    else if (!arg.StartsWith("--", StringComparison.Ordinal))
                    {
                        cliWorkspaces.Add(arg.Trim());
                    }
                }
            }

            if (cliWorkspaces.Count > 0)
            {
                cfg.Workspaces = cliWorkspaces;
                cfg.Cwd = cliWorkspaces[0];
            }
            else if (cfg.Workspaces.Count == 0)
            {
                if (string.IsNullOrWhiteSpace(cfg.Cwd)) cfg.Cwd = "~";
                cfg.Workspaces.Add(cfg.Cwd);
            }

            if (string.IsNullOrWhiteSpace(cfg.Bridge))
            {
                cfg.Bridge = "~/.local/bin/deck";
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
