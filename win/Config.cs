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

        // Workspaces explicitly passed on CLI (--open=, --cwd=, positional args)
        public List<string> CliWorkspaces { get; set; } = new List<string>();

        // Fallback workspaces from config.json when no saved state and no CLI workspaces exist
        public List<string> DefaultWorkspaces { get; set; } = new List<string>();

        public string DataDir { get; set; } = "";
        public string InstanceName { get; set; } = "default";
        public string SelfTestOut { get; set; } = "";
        public int SelfTestStage { get; set; } = 0;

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
                                    cfg.DefaultWorkspaces.Add(s);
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

            if (args != null)
            {
                foreach (var arg in args)
                {
                    if (string.IsNullOrWhiteSpace(arg)) continue;
                    if (arg.StartsWith("--open=", StringComparison.OrdinalIgnoreCase))
                    {
                        var raw = arg.Substring("--open=".Length).Trim();
                        var decoded = UnescapeArg(raw);
                        if (!string.IsNullOrWhiteSpace(decoded)) cfg.CliWorkspaces.Add(decoded);
                    }
                    else if (arg.StartsWith("--cwd=", StringComparison.OrdinalIgnoreCase))
                    {
                        var v = arg.Substring("--cwd=".Length).Trim();
                        if (!string.IsNullOrWhiteSpace(v)) cfg.CliWorkspaces.Add(v);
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
                    else if (arg.StartsWith("--data-dir=", StringComparison.OrdinalIgnoreCase))
                    {
                        var v = arg.Substring("--data-dir=".Length).Trim();
                        if (!string.IsNullOrWhiteSpace(v)) cfg.DataDir = v;
                    }
                    else if (arg.StartsWith("--instance=", StringComparison.OrdinalIgnoreCase))
                    {
                        var v = arg.Substring("--instance=".Length).Trim();
                        if (!string.IsNullOrWhiteSpace(v)) cfg.InstanceName = v;
                    }
                    else if (arg.StartsWith("--selftest=", StringComparison.OrdinalIgnoreCase))
                    {
                        cfg.SelfTestOut = arg.Substring("--selftest=".Length).Trim();
                    }
                    else if (arg.StartsWith("--selftest-stage=", StringComparison.OrdinalIgnoreCase))
                    {
                        if (int.TryParse(arg.Substring("--selftest-stage=".Length).Trim(), out var stage))
                        {
                            cfg.SelfTestStage = stage;
                        }
                    }
                    else if (!arg.StartsWith("--", StringComparison.Ordinal))
                    {
                        // 资源管理器右键传 "%V"；盘符根目录 "C:\" 里的 \" 会被当成转义引号，收到的是 C:"
                        var v = arg.Trim();
                        if (v.EndsWith("\"", StringComparison.Ordinal))
                        {
                            v = v.Substring(0, v.Length - 1) + "\\";
                        }
                        cfg.CliWorkspaces.Add(v);
                    }
                }
            }

            if (cfg.DefaultWorkspaces.Count == 0)
            {
                if (string.IsNullOrWhiteSpace(cfg.Cwd)) cfg.Cwd = "~";
                cfg.DefaultWorkspaces.Add(cfg.Cwd);
            }

            if (string.IsNullOrWhiteSpace(cfg.DataDir))
            {
                cfg.DataDir = Path.Combine(
                    Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
                    "Deck");
            }

            if (string.IsNullOrWhiteSpace(cfg.Bridge))
            {
                cfg.Bridge = "~/.local/bin/deck";
            }

            return cfg;
        }

        private static string UnescapeArg(string raw)
        {
            if (string.IsNullOrWhiteSpace(raw)) return "";
            try
            {
                return Uri.UnescapeDataString(raw).Trim();
            }
            catch
            {
                return raw.Trim();
            }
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
