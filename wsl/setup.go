package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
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

将 Deck 的 Claude Code hooks（Notification / Stop）合并进 ~/.claude/settings.json。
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
		root := map[string]any{}
		changed, err := mergeAllDeckHooks(root, opts.DeckBin)
		if err != nil {
			return res, err
		}
		if changed {
			if err := writeSettingsFileAtomic(opts.SettingsPath, root, perm); err != nil {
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

	root, err := decodeJSONObject(data)
	if err != nil {
		return res, fmt.Errorf("解析 %s 失败: %w", opts.SettingsPath, err)
	}

	switch {
	case opts.Status:
		installed, events, err := inspectDeckHooksStatus(root)
		if err != nil {
			return res, err
		}
		res.Installed = installed
		res.Events = events
		return res, nil

	case opts.Uninstall:
		changed, err := uninstallAllDeckHooks(root)
		if err != nil {
			return res, err
		}
		if changed {
			if err := writeSettingsFileAtomic(opts.SettingsPath, root, perm); err != nil {
				return res, err
			}
		}
		res.Changed = changed
		res.Installed = false
		return res, nil

	default:
		changed, err := mergeAllDeckHooks(root, opts.DeckBin)
		if err != nil {
			return res, err
		}
		if changed {
			if err := writeSettingsFileAtomic(opts.SettingsPath, root, perm); err != nil {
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

func decodeJSONObject(data []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()

	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	// Reject trailing non-whitespace tokens after the root object.
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, errors.New("JSON 末尾存在多余内容")
		}
		return nil, err
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("根节点必须是 JSON 对象")
	}
	return obj, nil
}

func writeSettingsFileAtomic(path string, root map[string]any, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(root); err != nil {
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

	if _, err := tmp.Write(buf.Bytes()); err != nil {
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

func getHooksMap(root map[string]any, create bool) (map[string]any, bool, error) {
	raw, exists := root["hooks"]
	if !exists || raw == nil {
		if !create {
			return nil, false, nil
		}
		m := map[string]any{}
		root["hooks"] = m
		return m, true, nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, false, errors.New("settings.json 中 hooks 字段不是 JSON 对象")
	}
	return m, false, nil
}

func inspectDeckHooksStatus(root map[string]any) (bool, map[string]bool, error) {
	events := make(map[string]bool, len(deckHookSpecs))
	hooksMap, _, err := getHooksMap(root, false)
	if err != nil {
		return false, events, err
	}
	if hooksMap == nil {
		return false, events, nil
	}
	allInstalled := true
	for _, sp := range deckHookSpecs {
		found := false
		if groups, ok := hooksMap[sp.Event].([]any); ok {
			for _, g := range groups {
				gm, ok := g.(map[string]any)
				if !ok {
					continue
				}
				handlers, ok := gm["hooks"].([]any)
				if !ok {
					continue
				}
				for _, h := range handlers {
					hm, ok := h.(map[string]any)
					if ok && isDeckHookHandler(hm) {
						found = true
						break
					}
				}
				if found {
					break
				}
			}
		}
		events[sp.Event] = found
		if !found {
			allInstalled = false
		}
	}
	return allInstalled, events, nil
}

func mergeAllDeckHooks(root map[string]any, deckBin string) (bool, error) {
	hooksMap, createdHooks, err := getHooksMap(root, true)
	if err != nil {
		return false, err
	}
	changed := createdHooks

	for _, sp := range deckHookSpecs {
		evChanged, err := mergeEventHook(hooksMap, sp, deckBin)
		if err != nil {
			return false, err
		}
		if evChanged {
			changed = true
		}
	}
	return changed, nil
}

func mergeEventHook(hooksMap map[string]any, sp hookSpec, deckBin string) (bool, error) {
	var groups []any
	if raw, exists := hooksMap[sp.Event]; exists && raw != nil {
		arr, ok := raw.([]any)
		if !ok {
			return false, fmt.Errorf("settings.json 中 hooks.%s 字段不是数组", sp.Event)
		}
		groups = arr
	}

	desiredCmd := formatDeckHookCommand(deckBin, sp.Event)
	desiredHandler := newDeckHandler(desiredCmd, sp.Timeout)
	desiredGroup := newDeckGroup(sp, desiredHandler)

	changed := false
	placed := false
	outGroups := make([]any, 0, len(groups)+1)

	for _, g := range groups {
		gm, ok := g.(map[string]any)
		if !ok {
			outGroups = append(outGroups, g)
			continue
		}
		handlers, ok := gm["hooks"].([]any)
		if !ok {
			outGroups = append(outGroups, g)
			continue
		}

		deckCount := 0
		otherCount := 0
		for _, h := range handlers {
			if hm, ok := h.(map[string]any); ok && isDeckHookHandler(hm) {
				deckCount++
			} else {
				otherCount++
			}
		}

		if deckCount == 0 {
			outGroups = append(outGroups, g)
			continue
		}

		if otherCount == 0 {
			// Group belongs exclusively to Deck.
			if !placed {
				placed = true
				if isExactDeckGroup(gm, sp, desiredCmd) {
					outGroups = append(outGroups, g)
				} else {
					outGroups = append(outGroups, desiredGroup)
					changed = true
				}
			} else {
				// Deduplicate extra Deck-only group.
				changed = true
			}
			continue
		}

		// Mixed group (contains both user hooks and Deck hook(s)): never alter user hooks.
		matcherStr, _ := gm["matcher"].(string)
		canReuseInPlace := !placed && matcherStr == sp.Matcher
		newHandlers := make([]any, 0, len(handlers))
		keptOneInGroup := false
		for _, h := range handlers {
			hm, ok := h.(map[string]any)
			if !ok || !isDeckHookHandler(hm) {
				newHandlers = append(newHandlers, h)
				continue
			}
			if canReuseInPlace && !keptOneInGroup {
				keptOneInGroup = true
				placed = true
				if isExactDeckHandler(hm, desiredCmd, sp.Timeout) {
					newHandlers = append(newHandlers, h)
				} else {
					newHandlers = append(newHandlers, desiredHandler)
					changed = true
				}
			} else {
				changed = true
			}
		}
		gm["hooks"] = newHandlers
		outGroups = append(outGroups, gm)
	}

	if !placed {
		outGroups = append(outGroups, desiredGroup)
		changed = true
	}

	if changed {
		hooksMap[sp.Event] = outGroups
	}
	return changed, nil
}

func uninstallAllDeckHooks(root map[string]any) (bool, error) {
	hooksMap, _, err := getHooksMap(root, false)
	if err != nil {
		return false, err
	}
	if hooksMap == nil {
		return false, nil
	}

	// Deterministic iteration over event keys.
	eventKeys := make([]string, 0, len(hooksMap))
	for k := range hooksMap {
		eventKeys = append(eventKeys, k)
	}
	sort.Strings(eventKeys)

	changed := false
	for _, ev := range eventKeys {
		groups, ok := hooksMap[ev].([]any)
		if !ok {
			continue
		}
		evChanged := false
		outGroups := make([]any, 0, len(groups))
		for _, g := range groups {
			gm, ok := g.(map[string]any)
			if !ok {
				outGroups = append(outGroups, g)
				continue
			}
			handlers, ok := gm["hooks"].([]any)
			if !ok {
				outGroups = append(outGroups, g)
				continue
			}
			kept := make([]any, 0, len(handlers))
			removedHere := false
			for _, h := range handlers {
				if hm, ok := h.(map[string]any); ok && isDeckHookHandler(hm) {
					removedHere = true
					continue
				}
				kept = append(kept, h)
			}
			if !removedHere {
				outGroups = append(outGroups, g)
				continue
			}
			evChanged = true
			if len(kept) > 0 {
				gm["hooks"] = kept
				outGroups = append(outGroups, gm)
			}
			// If len(kept) == 0, drop the now-empty Deck group.
		}
		if evChanged {
			changed = true
			if len(outGroups) == 0 {
				delete(hooksMap, ev)
			} else {
				hooksMap[ev] = outGroups
			}
		}
	}

	if changed && len(hooksMap) == 0 {
		delete(root, "hooks")
	}
	return changed, nil
}

func newDeckHandler(cmd string, timeout int) map[string]any {
	return map[string]any{
		"type":    "command",
		"command": cmd,
		"timeout": timeout,
	}
}

func newDeckGroup(sp hookSpec, handler map[string]any) map[string]any {
	g := map[string]any{
		"hooks": []any{handler},
	}
	if sp.Matcher != "" {
		g["matcher"] = sp.Matcher
	}
	return g
}

func isExactDeckGroup(gm map[string]any, sp hookSpec, desiredCmd string) bool {
	expectedKeys := 1
	if sp.Matcher != "" {
		expectedKeys = 2
		m, ok := gm["matcher"].(string)
		if !ok || m != sp.Matcher {
			return false
		}
	} else if _, hasMatcher := gm["matcher"]; hasMatcher {
		return false
	}
	if len(gm) != expectedKeys {
		return false
	}
	handlers, ok := gm["hooks"].([]any)
	if !ok || len(handlers) != 1 {
		return false
	}
	hm, ok := handlers[0].(map[string]any)
	if !ok {
		return false
	}
	return isExactDeckHandler(hm, desiredCmd, sp.Timeout)
}

func isExactDeckHandler(hm map[string]any, desiredCmd string, desiredTimeout int) bool {
	if len(hm) != 3 {
		return false
	}
	if t, _ := hm["type"].(string); t != "command" {
		return false
	}
	if c, _ := hm["command"].(string); c != desiredCmd {
		return false
	}
	to, ok := jsonInt(hm["timeout"])
	return ok && to == desiredTimeout
}

func jsonInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		if float64(int(n)) == n {
			return int(n), true
		}
		return 0, false
	case json.Number:
		i, err := strconv.Atoi(n.String())
		if err != nil {
			return 0, false
		}
		return i, true
	default:
		return 0, false
	}
}

func formatDeckHookCommand(deckBin, event string) string {
	return quoteShellArg(deckBin) + " hook " + event
}

func quoteShellArg(s string) string {
	if s == "" {
		return "''"
	}
	safe := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '/' || c == '.' || c == '_' || c == '-' || c == ':' || c == '~') {
			safe = false
			break
		}
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func isDeckHookHandler(hm map[string]any) bool {
	if t, ok := hm["type"].(string); ok && t != "" && t != "command" {
		return false
	}
	cmd, ok := hm["command"].(string)
	if !ok {
		return false
	}
	return isDeckHookCommand(cmd)
}

// isDeckHookCommand reports whether a Claude Code hook command invokes `deck hook ...`.
func isDeckHookCommand(cmd string) bool {
	words := splitShellWords(cmd)
	if len(words) < 2 {
		return false
	}
	bin := filepath.Base(words[0])
	return bin == "deck" && words[1] == "hook"
}

// splitShellWords tokenizes a simple POSIX shell command string (supporting single/double quotes and backslash escapes).
func splitShellWords(s string) []string {
	var words []string
	var cur strings.Builder
	inToken := false
	inSingle := false
	inDouble := false

	for i := 0; i < len(s); i++ {
		c := s[i]
		if inSingle {
			if c == '\'' {
				inSingle = false
			} else {
				cur.WriteByte(c)
			}
			continue
		}
		if inDouble {
			if c == '"' {
				inDouble = false
			} else if c == '\\' && i+1 < len(s) {
				next := s[i+1]
				if next == '"' || next == '\\' || next == '$' || next == '`' {
					cur.WriteByte(next)
					i++
				} else {
					cur.WriteByte(c)
				}
			} else {
				cur.WriteByte(c)
			}
			continue
		}

		switch c {
		case ' ', '\t', '\r', '\n':
			if inToken {
				words = append(words, cur.String())
				cur.Reset()
				inToken = false
			}
		case '\'':
			inSingle = true
			inToken = true
		case '"':
			inDouble = true
			inToken = true
		case '\\':
			inToken = true
			if i+1 < len(s) {
				i++
				cur.WriteByte(s[i])
			}
		default:
			inToken = true
			cur.WriteByte(c)
		}
	}
	if inToken {
		words = append(words, cur.String())
	}
	return words
}
