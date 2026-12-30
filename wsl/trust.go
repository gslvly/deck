package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// 信任过哪些文件夹，记在 Claude 自己的 .claude.json 里：projects["仓库根目录"].hasTrustDialogAccepted。
// 规则是拿真的 Claude Code 2.1.358 试出来的，见 docs/DESIGN-secretary.md。

const (
	trustKey   = "hasTrustDialogAccepted"
	lockStale  = 10 * time.Second // 锁这么久没人碰，就是上一个没收拾，和 Claude 用的一样
	lockWait   = 3 * time.Second
	trustTries = 3
)

// claudeFile 是 Claude 记信任的文件。
func claudeFile(getenv func(string) string) string {
	home, dir := getenv("HOME"), getenv("CLAUDE_CONFIG_DIR")
	old := filepath.Join(dir, ".config.json") // 很早的版本用的，还在就先用它
	if dir == "" {
		dir, old = home, filepath.Join(home, ".claude/.config.json")
	}
	if _, err := os.Stat(old); err == nil {
		return old
	}
	return filepath.Join(dir, ".claude.json")
}

// trustPlace 是一个文件夹的信任该怎么查、怎么记。
type trustPlace struct {
	key  string   // 记在哪个文件夹名下
	any  []string // 这些里有一个信任过就不用问
	dirs []string // 会从哪几个文件夹读仓库自己的设置
}

// placeOf 找出 dir 归哪个文件夹管。在仓库里的归仓库，上层的信任不算；不在仓库里的，上层信任过就行。
func placeOf(dir string) (trustPlace, error) {
	repo, err := repoOf(dir)
	if err != nil {
		return trustPlace{}, err
	}
	p := trustPlace{key: repo.Real}
	for d := repo.Real; ; d = filepath.Dir(d) {
		p.any = append(p.any, d)
		if repo.Git && d == repo.Root || d == filepath.Dir(d) {
			break
		}
	}
	p.dirs = []string{repo.Real}
	if repo.Git {
		p.dirs, p.key = p.any, mainRepo(repo.Root)
		p.any = append(slices.Clone(p.any), p.key)
	}
	return p, nil
}

// mainRepo 是 worktree 所属的那个仓库，本来就不是 worktree 的返回自己。
func mainRepo(root string) string {
	text, err := readStart(filepath.Join(root, ".git"))
	dir, ok := strings.CutPrefix(strings.TrimSpace(text), "gitdir: ")
	if err != nil || !ok {
		return root
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}
	common, err := readStart(filepath.Join(dir, "commondir"))
	if err != nil { // 子模块没有这个，它自己算一个仓库
		return root
	}
	if common = strings.TrimSpace(common); !filepath.IsAbs(common) {
		common = filepath.Join(dir, common)
	}
	back, err := readStart(filepath.Join(dir, "gitdir")) // 那头也认它才算，不然随便写一个就能冒充别的仓库
	if err != nil || filepath.Clean(strings.TrimSpace(back)) != filepath.Join(root, ".git") || filepath.Base(common) != ".git" {
		return root
	}
	real, err := filepath.EvalSymlinks(filepath.Dir(common))
	if err != nil {
		return root
	}
	return real
}

func (p trustPlace) trusted(doc *jsonDoc) bool {
	projects, _ := doc.root.getMember("projects")
	return slices.ContainsFunc(p.any, func(dir string) bool { return accepted(projects, dir) })
}

func accepted(projects *jsonValue, dir string) bool {
	if projects == nil || projects.kind != jsonObject {
		return false
	}
	one, _ := projects.getMember(dir)
	if one == nil || one.kind != jsonObject {
		return false
	}
	yes, _ := one.getMember(trustKey)
	return yes != nil && yes.kind == jsonBool && yes.boolean
}

// readClaude 读出记录。文件还没有的，给一份空的。
func readClaude(file string) (doc *jsonDoc, raw []byte, perm fs.FileMode, err error) {
	raw, perm, had, err := readSettingsFile(file)
	switch {
	case err != nil:
		return nil, nil, 0, err
	case !had:
		return newEmptyJSONDoc(), nil, 0o600, nil
	}
	doc, err = parseJSONObjectDoc(raw)
	return doc, raw, perm, err
}

// isTrusted 看 Claude 在这里还会不会问。
func isTrusted(file string, p trustPlace) (bool, error) {
	doc, _, _, err := readClaude(file)
	return err == nil && p.trusted(doc), err
}

// grantTrust 替用户记下信任，别的一个字都不动。只能在用户点了卡片以后调用。
// Claude 自己也在写这个文件，所以用它的锁，写之前再看一眼变没变，写完核对。
func grantTrust(file string, p trustPlace) error {
	if real, err := filepath.EvalSymlinks(file); err == nil { // 换掉的是真的那个，不是链接
		file = real
	}
	unlock, err := lockLikeClaude(file + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	for range trustTries {
		doc, raw, perm, err := readClaude(file)
		if err != nil {
			return err
		}
		if !accepted(member(doc.root, "projects"), p.key) {
			if err := markTrusted(doc.root, p.key); err != nil {
				return err
			}
			if now, _, _, err := readSettingsFile(file); err != nil || !bytes.Equal(now, raw) {
				continue // 有人没管锁就写了，用新的重来
			}
			if err := writeSettingsFileAtomic(file, doc.encode(), perm); err != nil {
				return err
			}
		}
		if ok, err := isTrusted(file, p); err == nil && ok {
			return nil
		}
	}
	return errors.New("记了几次都没记上：" + file)
}

func member(v *jsonValue, key string) *jsonValue { m, _ := v.getMember(key); return m }

func markTrusted(root *jsonValue, dir string) error {
	at := root
	for _, key := range []string{"projects", dir} {
		next := member(at, key)
		if next == nil || next.kind == jsonNull {
			next = newJSONObject()
			at.setMember(key, next)
		}
		if next.kind != jsonObject {
			return fmt.Errorf("里面的 %s 不是对象", key)
		}
		at = next
	}
	at.setMember(trustKey, &jsonValue{kind: jsonBool, boolean: true, dirty: true})
	return nil
}

// lockLikeClaude 用建文件夹当锁，和 Claude 的写法一样，两边才互相认。
func lockLikeClaude(path string) (unlock func(), err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	for end := time.Now().Add(lockWait); ; time.Sleep(20 * time.Millisecond) {
		err := os.Mkdir(path, 0o700)
		if err == nil {
			return func() { _ = os.Remove(path) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		if st, err := os.Stat(path); err == nil && time.Since(st.ModTime()) > lockStale {
			_ = os.Remove(path)
			continue
		}
		if time.Now().After(end) {
			return nil, errors.New("Claude 一直占着它的设置文件")
		}
	}
}

// 信任以后会直接运行的，除了 hook 和 MCP 还有这些
var runsToo = []string{"apiKeyHelper", "statusLine", "awsAuthRefresh", "awsCredentialExport", "gcpAuthRefresh", "otelHeadersHelper"}

// carries 说清仓库自己带了什么会运行的，一样一行。
func (p trustPlace) carries() (lines []string) {
	var hooks, servers, others []string
	for _, dir := range p.dirs {
		for _, name := range []string{".claude/settings.json", ".claude/settings.local.json", ".mcp.json"} {
			raw, _, had, err := readSettingsFile(filepath.Join(dir, name))
			if !had {
				continue
			}
			var top map[string]json.RawMessage
			if err != nil || json.Unmarshal(raw, &top) != nil {
				lines = append(lines, "有 "+name+"，但读不懂")
				continue
			}
			if name == ".mcp.json" {
				servers = append(servers, commandsIn(top["mcpServers"])...)
				continue
			}
			hooks = append(hooks, commandsIn(top["hooks"])...)
			for _, key := range runsToo {
				if top[key] != nil {
					others = append(others, key)
				}
			}
		}
	}
	add := func(what string, list []string) {
		if len(list) > 0 {
			lines = append(lines, fmt.Sprintf("带了 %d 个%s：%s", len(list), what, visible(strings.Join(list, "；"))))
		}
	}
	add(" hook", hooks)
	add(" MCP", servers)
	add("别的会运行命令的设置", others)
	if lines == nil {
		return []string{"没有带 hook 和 MCP"}
	}
	return lines
}

// commandsIn 列出 hooks 或 mcpServers 里各是什么：名字，和要运行的命令或网址。
func commandsIn(raw json.RawMessage) (list []string) {
	var top map[string]any
	_ = json.Unmarshal(raw, &top)
	names := make([]string, 0, len(top))
	for name := range top {
		names = append(names, name)
	}
	slices.Sort(names)
	var walk func(name string, v any)
	walk = func(name string, v any) {
		switch v := v.(type) {
		case []any:
			for _, x := range v {
				walk(name, x)
			}
		case map[string]any:
			if inner, ok := v["hooks"].([]any); ok {
				walk(name, inner)
				return
			}
			what := ""
			for _, key := range []string{"command", "args", "url", "prompt"} {
				if x, ok := v[key]; ok {
					what += " " + strings.Trim(fmt.Sprint(x), "[]")
				}
			}
			list = append(list, name+what)
		}
	}
	for _, name := range names {
		walk(name, top[name])
	}
	return list
}

// visible 把仓库里来的字压成一行，去掉会打乱显示的：不能让它在卡片上冒充别的话。
func visible(s string) string {
	s = strings.Map(func(r rune) rune {
		if r >= 0x200b && r <= 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x2060 && r <= 0x2069 || r == 0xfeff {
			return -1
		}
		return r
	}, s)
	return summarizeText(plainText(s), askWidth)
}
