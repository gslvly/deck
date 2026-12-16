package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type hookSpec struct {
	Event   string
	Matcher string // omitted when empty
	Timeout int
}

var deckHookSpecs = []hookSpec{
	{
		Event:   "Notification",
		Matcher: "permission_prompt|elicitation_dialog",
		Timeout: 5,
	},
	{
		// Fires the moment a permission dialog opens and carries tool_name / tool_input,
		// so Deck can show the actual command on the alert card. Deck never returns a decision.
		Event:   "PermissionRequest",
		Matcher: "",
		Timeout: 5,
	},
	{
		Event:   "Stop",
		Matcher: "",
		Timeout: 5,
	},
}

type setupOptions struct {
	SettingsPath string
	DeckBin      string
	Uninstall    bool
	Status       bool
}

type setupResult struct {
	SettingsPath string
	Changed      bool
	Installed    bool
	Events       map[string]bool
}

func runSetup(args []string, stdout io.Writer, getenv func(string) string) error {
	if stdout == nil {
		stdout = os.Stdout
	}
	if getenv == nil {
		getenv = os.Getenv
	}

	var opts setupOptions
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			setupUsage(stdout)
			return nil
		case arg == "--uninstall" || arg == "uninstall" || arg == "--remove":
			opts.Uninstall = true
		case arg == "--status" || arg == "--check" || arg == "status":
			opts.Status = true
		case arg == "--settings" && i+1 < len(args):
			opts.SettingsPath = args[i+1]
			i++
		case strings.HasPrefix(arg, "--settings="):
			opts.SettingsPath = strings.TrimPrefix(arg, "--settings=")
		case arg == "--bin" && i+1 < len(args):
			opts.DeckBin = args[i+1]
			i++
		case strings.HasPrefix(arg, "--bin="):
			opts.DeckBin = strings.TrimPrefix(arg, "--bin=")
		default:
			return fmt.Errorf("未知参数：%s（使用 deck setup --help 查看用法）", arg)
		}
	}

	if opts.Uninstall && opts.Status {
		return errors.New("--uninstall 与 --status 不能同时使用")
	}

	home := resolveSetupHome(getenv)
	if opts.SettingsPath == "" {
		if home == "" {
			return errors.New("无法确定 HOME 目录，请通过 --settings 指定 settings.json 路径")
		}
		opts.SettingsPath = filepath.Join(home, ".claude", "settings.json")
	} else if home != "" {
		opts.SettingsPath = expandSetupPath(home, opts.SettingsPath)
	}

	if opts.DeckBin == "" {
		if home != "" {
			opts.DeckBin = filepath.Join(home, ".local", "bin", "deck")
		} else {
			opts.DeckBin = "deck"
		}
	} else if home != "" {
		opts.DeckBin = expandSetupPath(home, opts.DeckBin)
	}

	res, err := applyClaudeHooksSetup(opts)
	if err != nil {
		return err
	}

	switch {
	case opts.Status:
		if res.Installed {
			fmt.Fprintf(stdout, "已安装 Deck Claude Code hooks：%s\n", res.SettingsPath)
			return nil
		}
		missing := make([]string, 0, len(deckHookSpecs))
		for _, sp := range deckHookSpecs {
			if !res.Events[sp.Event] {
				missing = append(missing, sp.Event)
			}
		}
		fmt.Fprintf(stdout, "未完全安装 Deck Claude Code hooks（缺少 %s）：%s\n", strings.Join(missing, ", "), res.SettingsPath)
		return errors.New("hooks 未安装")

	case opts.Uninstall:
		if res.Changed {
			fmt.Fprintf(stdout, "已卸载 Deck Claude Code hooks：%s\n", res.SettingsPath)
		} else {
			fmt.Fprintf(stdout, "未找到 Deck Claude Code hooks，无需修改：%s\n", res.SettingsPath)
		}
		return nil

	default:
		if res.Changed {
			fmt.Fprintf(stdout, "已合并 Deck Claude Code hooks：%s\n", res.SettingsPath)
		} else {
			fmt.Fprintf(stdout, "Deck Claude Code hooks 已是最新，无需修改：%s\n", res.SettingsPath)
		}
		return nil
	}
}

func setupUsage(w io.Writer) {
	fmt.Fprintln(w, `用法: deck setup [选项]

将 Deck 的 Claude Code hooks（Notification / PermissionRequest / Stop）合并进 ~/.claude/settings.json。
幂等执行，不覆盖已有 hooks 与其他配置。

选项:
  --uninstall, uninstall     从 settings.json 中仅移除 Deck 的 hooks
  --status, --check          检查 Deck hooks 是否已安装
  --settings <path>          指定 settings.json 路径（默认 ~/.claude/settings.json）
  --bin <path>               指定 hook 调用的 deck 路径（默认 ~/.local/bin/deck）`)
}

func resolveSetupHome(getenv func(string) string) string {
	if h := strings.TrimSpace(getenv("HOME")); h != "" {
		return filepath.Clean(h)
	}
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return filepath.Clean(h)
	}
	return ""
}

func expandSetupPath(home, p string) string {
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Clean(filepath.Join(home, p[2:]))
	}
	return p
}

func applyClaudeHooksSetup(opts setupOptions) (setupResult, error) {
	res := setupResult{
		SettingsPath: opts.SettingsPath,
		Events:       make(map[string]bool, len(deckHookSpecs)),
	}

	data, perm, exists, err := readSettingsFile(opts.SettingsPath)
	if err != nil {
		return res, err
	}

	if !exists || len(bytes.TrimSpace(data)) == 0 {
		if opts.Status || opts.Uninstall {
			return res, nil
		}
		doc := newEmptyJSONDoc()
		changed, err := mergeAllDeckHooks(doc.root, opts.DeckBin)
		if err != nil {
			return res, err
		}
		if changed {
			if err := writeSettingsFileAtomic(opts.SettingsPath, doc.encode(), perm); err != nil {
				return res, err
			}
		}
		res.Changed = changed
		res.Installed = true
		for _, sp := range deckHookSpecs {
			res.Events[sp.Event] = true
		}
		return res, nil
	}

	doc, err := parseJSONObjectDoc(data)
	if err != nil {
		return res, fmt.Errorf("解析 %s 失败: %w", opts.SettingsPath, err)
	}

	switch {
	case opts.Status:
		installed, events, err := inspectDeckHooksStatus(doc.root)
		if err != nil {
			return res, err
		}
		res.Installed = installed
		res.Events = events
		return res, nil

	case opts.Uninstall:
		changed, err := uninstallAllDeckHooks(doc.root)
		if err != nil {
			return res, err
		}
		if changed {
			if err := writeSettingsFileAtomic(opts.SettingsPath, doc.encode(), perm); err != nil {
				return res, err
			}
		}
		res.Changed = changed
		res.Installed = false
		return res, nil

	default:
		changed, err := mergeAllDeckHooks(doc.root, opts.DeckBin)
		if err != nil {
			return res, err
		}
		if changed {
			if err := writeSettingsFileAtomic(opts.SettingsPath, doc.encode(), perm); err != nil {
				return res, err
			}
		}
		res.Changed = changed
		res.Installed = true
		for _, sp := range deckHookSpecs {
			res.Events[sp.Event] = true
		}
		return res, nil
	}
}

func readSettingsFile(path string) (data []byte, perm os.FileMode, exists bool, err error) {
	perm = 0o644
	st, statErr := os.Stat(path)
	if statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return nil, perm, false, nil
		}
		return nil, perm, false, statErr
	}
	if st.IsDir() {
		return nil, perm, true, fmt.Errorf("%s 是目录而非文件", path)
	}
	perm = st.Mode().Perm()
	b, readErr := os.ReadFile(path)
	if readErr != nil {
		return nil, perm, true, readErr
	}
	return b, perm, true, nil
}

func writeSettingsFileAtomic(path string, content []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".settings.json.tmp.*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
