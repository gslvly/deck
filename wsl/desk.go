package main

import (
	"bytes"
	"embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// 秘书待的文件夹：提示词、补充说明、skill、设置全在里面，都归用户改；用户别处的 CLAUDE.md、skill 和设置不加载。
// 自带的那几份，用户没改过的随 Deck 更新，改过的不动，删掉就恢复。
// Deck 自己用的放在另一个文件夹里，每次打开都重写，不和用户的混在一起。

//go:embed secretary
var deskFiles embed.FS

const (
	deskSystem   = "SYSTEM.md"
	deskNotes    = "AGENTS.md"
	deskSkills   = "skills"
	deskSettings = "settings.json"
	deskPlugin   = ".claude-plugin/plugin.json" // claude 只在这里找，挪不走
	deskOld      = ".deck"                      // Deck 自己用的以前放在这里

	statePrompt   = "prompt.md"     // 提示词和补充说明合起来的
	stateMerged   = "settings.json" // 设置加上了 Deck 必须有的，见 settle
	stateOriginal = "original"      // 上次放进去的原样，用来看用户改没改过

	oldNotesHint = "# 给秘书的补充说明\n\n写给秘书看的，Deck 升级不会动这个文件，下次打开秘书生效。skill 放在旁边的 .claude/skills/<名字>/SKILL.md。比如：\n\n<!-- shop 的代码都在 ~/work/shop。改完要跑一遍测试再算完。 -->\n"
)

// desk 是秘书用的两个文件夹。
type desk struct {
	Home  string `json:"home"`  // 它待的，归用户改
	State string `json:"state"` // Deck 自己用的
}

// secretaryDesk 看秘书的文件夹在哪。dir 是另外指定的（自测用），Deck 自己用的就放在它旁边。
func secretaryDesk(home, dir string) desk {
	if dir == "" {
		return desk{filepath.Join(home, ".config/deck/secretary"), filepath.Join(home, ".local/state/deck/secretary")}
	}
	dir = filepath.Clean(dir)
	return desk{dir, dir + ".state"}
}

// prepare 备好秘书的文件夹。
func (d desk) prepare() error {
	if err := os.MkdirAll(d.Home, 0o700); err != nil {
		return err
	}
	for _, step := range []func() error{d.moveOldState, d.moveOldHome, d.layOut, d.joinPrompt} {
		if err := step(); err != nil {
			return err
		}
	}
	// 整个文件夹当成一个叫 deck 的插件交给 claude，里面的 skill 就是 deck:<名字>
	return putFile(filepath.Join(d.Home, deskPlugin), []byte(`{"name":"deck","description":"秘书的 skill"}`))
}

// moveOldState 把以前放在用户那边的搬走。原样要留着，不然没改过的会被当成改过的，再也不更新。
func (d desk) moveOldState() error {
	old := filepath.Join(d.Home, deskOld)
	if _, err := os.Lstat(old); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	from := filepath.Join(old, stateOriginal)
	err := filepath.WalkDir(from, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return putFile(filepath.Join(d.State, stateOriginal, rel), raw) // 两个文件夹可能不在一块盘上，不能直接改名
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, p := range []string{stateOriginal, statePrompt, stateMerged, "skills", ".claude-plugin"} {
		if err := os.RemoveAll(filepath.Join(old, p)); err != nil {
			return err
		}
	}
	_ = os.Remove(old) // 还有别的就留着
	return nil
}

// moveOldHome 把用户那几份从旧版的位置搬到现在的。
func (d desk) moveOldHome() error {
	at := func(p string) string { return filepath.Join(d.Home, p) }
	missing := func(p string) bool { _, err := os.Lstat(at(p)); return errors.Is(err, os.ErrNotExist) }
	if !missing(".claude/skills") && missing(deskSkills) {
		if err := os.Rename(at(".claude/skills"), at(deskSkills)); err != nil {
			return err
		}
		_ = os.Remove(at(".claude")) // 还有别的就留着
	}
	raw, err := os.ReadFile(at("CLAUDE.md"))
	switch {
	case err != nil:
		return nil
	case string(raw) == oldNotesHint:
		return os.Remove(at("CLAUDE.md"))
	case missing(deskNotes):
		return os.Rename(at("CLAUDE.md"), at(deskNotes))
	}
	return nil
}

// layOut 放好自带的那几份。
func (d desk) layOut() error {
	own, err := fs.Sub(deskFiles, "secretary")
	if err != nil {
		return err
	}
	return fs.WalkDir(own, ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		fresh, err := fs.ReadFile(own, p)
		if err != nil {
			return err
		}
		mine, original := filepath.Join(d.Home, p), filepath.Join(d.State, stateOriginal, p)
		now, err := os.ReadFile(mine)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		last, lastErr := os.ReadFile(original)
		if err != nil || lastErr == nil && bytes.Equal(now, last) {
			if err := putFile(mine, fresh); err != nil {
				return err
			}
		}
		return putFile(original, fresh)
	})
}

var htmlComments = regexp.MustCompile(`(?s)<!--.*?-->`)

// joinPrompt 把提示词和补充说明合成一份。补充说明由 Deck 来读：claude 自己找的话，会连上层文件夹和全局的一起加载。
func (d desk) joinPrompt() error {
	system, err := os.ReadFile(filepath.Join(d.Home, deskSystem))
	if err != nil {
		return err
	}
	notes, err := os.ReadFile(filepath.Join(d.Home, deskNotes))
	if err != nil {
		return err
	}
	text := strings.TrimSpace(string(system))
	if extra := strings.TrimSpace(htmlComments.ReplaceAllString(string(notes), "")); extra != "" {
		text += "\n\n# 用户写的补充说明\n\n" + extra
	}
	return putFile(filepath.Join(d.State, statePrompt), []byte(text+"\n"))
}

func putFile(path string, raw []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

// args 是秘书的启动参数，要给它加东西就加在这里。
func (d desk) args() []string {
	return []string{
		"--setting-sources", "", // 用户平时的设置、skill、CLAUDE.md 都不要，上层文件夹里的也不要
		"--settings", filepath.Join(d.State, stateMerged),
		"--permission-mode", "default", // 设置里可能写了什么都不问
		"--tools", "Bash,Read,Skill",
		"--strict-mcp-config",
		"--plugin-dir", d.Home,
		"--append-system-prompt-file", filepath.Join(d.State, statePrompt),
		"--system-prompt-snapshot", "off", // 不然接着聊时用的还是改之前的
	}
}

// ownSkill 看是不是秘书自己的 skill 里的文件，home 是它待的文件夹。
func ownSkill(path, home string) bool {
	return home != "" && filepath.Clean(path) == path && strings.HasPrefix(path, filepath.Join(home, deskSkills)+"/")
}
