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
// 自带的那几份，用户没改过的随 Deck 更新，改过的不动，删掉就恢复。.deck 里是 Deck 自己用的，每次打开都重写。

//go:embed secretary
var deskFiles embed.FS

const (
	deskSystem   = "SYSTEM.md"
	deskNotes    = "AGENTS.md"
	deskSkills   = "skills"
	deskSettings = "settings.json"
	deskPrompt   = ".deck/prompt.md"     // 前两份合起来的
	deskMerged   = ".deck/settings.json" // 加上了 Deck 必须有的，见 settleDesk
	deskOriginal = ".deck/original"      // 上次放进去的原样，用来看用户改没改过
	deskPlugin   = ".claude-plugin/plugin.json"

	oldNotesHint = "# 给秘书的补充说明\n\n写给秘书看的，Deck 升级不会动这个文件，下次打开秘书生效。skill 放在旁边的 .claude/skills/<名字>/SKILL.md。比如：\n\n<!-- shop 的代码都在 ~/work/shop。改完要跑一遍测试再算完。 -->\n"
)

// secretaryHome 备好秘书待的文件夹。
func (b *Bridge) secretaryHome() (string, error) {
	dir := b.cfg.SecretaryDir
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	for _, step := range []func(string) error{moveOldDesk, layOut, joinPrompt} {
		if err := step(dir); err != nil {
			return "", err
		}
	}
	// 整个文件夹当成一个叫 deck 的插件交给 claude，里面的 skill 就是 deck:<名字>
	return dir, putFile(filepath.Join(dir, deskPlugin), []byte(`{"name":"deck","description":"秘书的 skill"}`))
}

// moveOldDesk 把旧版的摆法换成现在的。
func moveOldDesk(dir string) error {
	at := func(p string) string { return filepath.Join(dir, p) }
	missing := func(p string) bool { _, err := os.Lstat(at(p)); return errors.Is(err, os.ErrNotExist) }
	for _, p := range []string{".deck/skills", ".deck/.claude-plugin"} {
		if err := os.RemoveAll(at(p)); err != nil {
			return err
		}
	}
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
func layOut(dir string) error {
	own, err := fs.Sub(deskFiles, "secretary")
	if err != nil {
		return err
	}
	return fs.WalkDir(own, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		fresh, err := fs.ReadFile(own, p)
		if err != nil {
			return err
		}
		mine, original := filepath.Join(dir, p), filepath.Join(dir, deskOriginal, p)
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
func joinPrompt(dir string) error {
	system, err := os.ReadFile(filepath.Join(dir, deskSystem))
	if err != nil {
		return err
	}
	notes, err := os.ReadFile(filepath.Join(dir, deskNotes))
	if err != nil {
		return err
	}
	text := strings.TrimSpace(string(system))
	if extra := strings.TrimSpace(htmlComments.ReplaceAllString(string(notes), "")); extra != "" {
		text += "\n\n# 用户写的补充说明\n\n" + extra
	}
	return putFile(filepath.Join(dir, deskPrompt), []byte(text+"\n"))
}

func putFile(path string, raw []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

// secretaryArgs 是秘书的启动参数，要给它加东西就加在这里。
func secretaryArgs(home string) []string {
	return []string{
		"--setting-sources", "", // 用户平时的设置、skill、CLAUDE.md 都不要，上层文件夹里的也不要
		"--settings", filepath.Join(home, deskMerged),
		"--permission-mode", "default", // 设置里可能写了什么都不问
		"--tools", "Bash,Read,Skill",
		"--strict-mcp-config",
		"--plugin-dir", home,
		"--append-system-prompt-file", filepath.Join(home, deskPrompt),
		"--system-prompt-snapshot", "off", // 不然接着聊时用的还是改之前的
	}
}

// ownSkill 看是不是秘书自己的 skill 里的文件，home 是它待的文件夹。
func ownSkill(path, home string) bool {
	return home != "" && filepath.Clean(path) == path && strings.HasPrefix(path, filepath.Join(home, deskSkills)+"/")
}
