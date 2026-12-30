package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type testDesk struct {
	t   *testing.T
	dir string
}

func newTestDesk(t *testing.T) *testDesk { return &testDesk{t, filepath.Join(t.TempDir(), "sec")} }

func (d *testDesk) open() {
	d.t.Helper()
	b := &Bridge{cfg: bridgeConfig{SecretaryDir: d.dir}}
	if _, err := b.secretaryHome(); err != nil {
		d.t.Fatal(err)
	}
}

func (d *testDesk) read(p string) string {
	raw, _ := os.ReadFile(filepath.Join(d.dir, p))
	return string(raw)
}

func (d *testDesk) write(p, text string) {
	d.t.Helper()
	if err := putFile(filepath.Join(d.dir, p), []byte(text)); err != nil {
		d.t.Fatal(err)
	}
}

func (d *testDesk) has(p string) bool {
	_, err := os.Lstat(filepath.Join(d.dir, p))
	return err == nil
}

// 自带的：没改过的跟着更新，改过的不动，删掉就恢复。用户另外放的一个字不动。
func TestSecretaryHome(t *testing.T) {
	d := newTestDesk(t)
	d.open()
	system := d.read("SYSTEM.md")
	for _, name := range []string{"tasks", "guide"} {
		if !strings.HasPrefix(d.read("skills/"+name+"/SKILL.md"), "---\nname: "+name+"\n") || !strings.Contains(system, "`deck:"+name+"`") {
			t.Fatal(name)
		}
	}
	if got := d.read(deskPrompt); strings.TrimSpace(got) != strings.TrimSpace(system) {
		t.Fatalf("什么都没写，不该多出东西：%s", got)
	}

	guide := d.read("skills/guide/SKILL.md")
	for _, p := range []string{"skills/guide/SKILL.md", deskOriginal + "/skills/guide/SKILL.md"} { // 像是旧版放的，没改过
		d.write(p, "旧版的")
	}
	d.write("SYSTEM.md", "我改的提示词")
	d.write("AGENTS.md", "<!-- 例子\n不算 -->\n都用中文\n")
	d.write("skills/pr/SKILL.md", "我的 skill")
	_ = os.Remove(filepath.Join(d.dir, "skills/tasks/SKILL.md"))
	d.open()
	d.open() // 改过的，开几次都不动
	if d.read("skills/guide/SKILL.md") != guide {
		t.Error("没改过的没更新")
	}
	if d.read("SYSTEM.md") != "我改的提示词" || d.read("skills/pr/SKILL.md") != "我的 skill" {
		t.Error("动了用户的")
	}
	if d.read(deskOriginal+"/SYSTEM.md") != system {
		t.Error("原样没留着")
	}
	if d.read("skills/tasks/SKILL.md") == "" {
		t.Error("删掉的没恢复")
	}
	if got := d.read(deskPrompt); got != "我改的提示词\n\n# 用户写的补充说明\n\n都用中文\n" {
		t.Errorf("%q", got)
	}
	args := secretaryArgs(d.dir)
	if i := slices.Index(args, "--setting-sources"); i < 0 || args[i+1] != "" {
		t.Error("会加载别处的设置和 skill", args)
	}
}

// 旧版把补充说明放在 CLAUDE.md、skill 放在 .claude/skills，搬到新地方。
func TestMoveOldDesk(t *testing.T) {
	d := newTestDesk(t)
	d.write("CLAUDE.md", "我写的")
	d.write(".claude/skills/pr/SKILL.md", "我的 skill")
	d.write(".deck/skills/tasks/SKILL.md", "旧版自带的")
	d.open()
	if d.read("AGENTS.md") != "我写的" || d.read("skills/pr/SKILL.md") != "我的 skill" || !d.has("skills/tasks/SKILL.md") {
		t.Fatal("没搬过来")
	}
	for _, p := range []string{"CLAUDE.md", ".claude", ".deck/skills"} {
		if d.has(p) {
			t.Error("还留着", p)
		}
	}

	d = newTestDesk(t)
	d.write("CLAUDE.md", oldNotesHint)
	d.open()
	if d.has("CLAUDE.md") || d.read("AGENTS.md") != d.read(deskOriginal+"/AGENTS.md") {
		t.Error("没写过东西的不用搬")
	}
}

func TestSettleDesk(t *testing.T) {
	d := newTestDesk(t)
	home := t.TempDir()
	usual := func(text string) {
		if err := putFile(home+"/.claude/settings.json", []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	settle := func() (merged map[string]any, env []string) {
		t.Helper()
		env, err := settleDesk(d.dir, "/opt/deck", []string{"HOME=" + home, "A=旧"})
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(d.read(deskMerged)), &merged); err != nil {
			t.Fatal(err)
		}
		return merged, env
	}
	usual(`{"model":"opus","apiKeyHelper":"get-key","env":{"A":"新","N":1},"permissions":{"defaultMode":"bypassPermissions"},"hooks":{"Stop":[{"hooks":[]}]}}`)
	merged, env := settle()
	if merged["model"] != "opus" || merged["apiKeyHelper"] != "get-key" || merged["disableBundledSkills"] != true || merged["permissions"] != nil {
		t.Fatal(merged)
	}
	if getEnv(env, "A") != "新" || getEnv(env, "N") != "1" || slices.Contains(env, "A=旧") {
		t.Fatal(env)
	}
	if own := d.read(deskSettings); !strings.Contains(own, "opus") || strings.Contains(own, "get-key") {
		t.Fatal("密钥不该抄过来", own)
	}

	// 以后各管各的；用户写的都算数，只有 Deck 必须有的改不掉
	usual(`{"model":"haiku"}`)
	d.write(deskSettings, `{"model":"sonnet","disableBundledSkills":false,"disableAllHooks":true,"hooks":{"Stop":[{"hooks":[{"type":"command","command":"mine"}]}]}}`)
	merged, _ = settle()
	if merged["model"] != "sonnet" || merged["disableBundledSkills"] != false || merged["disableAllHooks"] != false || merged["disableSkillShellExecution"] != true {
		t.Fatal(merged)
	}
	hooks := merged["hooks"].(map[string]any)
	if stop := string(mustRaw(hooks["Stop"])); !strings.Contains(stop, "mine") || !strings.Contains(stop, "'/opt/deck' crew secretary") || hooks[hookTool] == nil {
		t.Fatal(stop)
	}

	d.write(deskSettings, `{"model":`)
	var no unfit
	if _, err := settleDesk(d.dir, "/opt/deck", []string{"HOME=" + home}); !errors.As(err, &no) || strings.Contains(err.Error(), "\n") {
		t.Fatal("写错了要说清楚", err)
	}
}

func mustRaw(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}
