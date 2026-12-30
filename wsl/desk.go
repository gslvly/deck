package main

import (
	"embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// 秘书待的文件夹：CLAUDE.md 和 .claude/skills 是用户的，不去动；.deck 是 Deck 自带的 skill，每次打开都重写。

//go:embed secretary/duty.md
var secretaryDuty string

//go:embed secretary/skills
var ownSkills embed.FS

const (
	userSkills = ".claude/skills"
	deckPlugin = ".deck" // claude 用文件夹名给 skill 加前缀，里面写明叫 deck
	notesHint  = "# 给秘书的补充说明\n\n写给秘书看的，Deck 升级不会动这个文件，下次打开秘书生效。skill 放在旁边的 .claude/skills/<名字>/SKILL.md。比如：\n\n<!-- shop 的代码都在 ~/work/shop。改完要跑一遍测试再算完。 -->\n"
)

// secretaryHome 备好秘书待的文件夹。
func (b *Bridge) secretaryHome() (string, error) {
	dir := b.cfg.SecretaryDir
	if err := os.MkdirAll(filepath.Join(dir, userSkills), 0o700); err != nil {
		return "", err
	}
	if err := layOutSkills(filepath.Join(dir, deckPlugin)); err != nil {
		return "", err
	}
	f, err := os.OpenFile(filepath.Join(dir, "CLAUDE.md"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		return dir, nil
	}
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(notesHint)
	return dir, errors.Join(err, f.Close())
}

// layOutSkills 把自带的 skill 写成 claude 的插件。旧版留下的先去掉。
func layOutSkills(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, ".claude-plugin"), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude-plugin/plugin.json"), []byte(`{"name":"deck","description":"Deck 自带的，每次打开秘书都会重写"}`), 0o600); err != nil {
		return err
	}
	own, err := fs.Sub(ownSkills, "secretary")
	if err != nil {
		return err
	}
	return os.CopyFS(dir, own)
}

// secretaryArgs 是秘书的启动参数，职责和权限都在这里，要给它加东西就加在这里。
func secretaryArgs(deck, home string) []string {
	return []string{
		"--settings", crewSettings(deck, roleSecretary, home), // 哪些放行、哪些问用户，见 secretaryGate
		"--permission-mode", "default", // 用户可能把默认改成了什么都不问
		"--tools", "Bash,Read,Skill",
		"--strict-mcp-config",
		"--plugin-dir", filepath.Join(home, deckPlugin),
		"--append-system-prompt", secretaryDuty + "\n用户写的补充说明在 " + filepath.Join(home, "CLAUDE.md") + "，已经读进来了。",
		"--system-prompt-snapshot", "off", // 不然接着聊时用的还是旧版的职责
	}
}

// ownSkill 看是不是秘书自己那两处 skill 里的文件，home 是它待的文件夹。
func ownSkill(path, home string) bool {
	if home == "" || filepath.Clean(path) != path {
		return false
	}
	for _, dir := range []string{userSkills, deckPlugin + "/skills"} {
		if strings.HasPrefix(path, filepath.Join(home, dir)+"/") {
			return true
		}
	}
	return false
}
