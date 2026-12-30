package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// 用户放的一个字不动，自带的每次换成这一版的。
func TestSecretaryHome(t *testing.T) {
	b := &Bridge{cfg: bridgeConfig{SecretaryDir: filepath.Join(t.TempDir(), "sec")}}
	dir, err := b.secretaryHome()
	if err != nil {
		t.Fatal(err)
	}
	at := func(p string) string { return filepath.Join(dir, p) }
	mine := map[string]string{"CLAUDE.md": "我写的", ".claude/skills/pr/SKILL.md": "我的 skill"}
	for p, text := range mine {
		_ = os.MkdirAll(filepath.Dir(at(p)), 0o700)
		if err := os.WriteFile(at(p), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.MkdirAll(at(".deck/skills/old"), 0o700)
	_ = os.WriteFile(at(".deck/skills/tasks/SKILL.md"), []byte("旧的"), 0o600)
	if _, err := b.secretaryHome(); err != nil {
		t.Fatal(err)
	}
	for p, text := range mine {
		if raw, _ := os.ReadFile(at(p)); string(raw) != text {
			t.Fatal("动了用户的", p)
		}
	}
	for _, name := range []string{"tasks", "guide"} {
		raw, _ := os.ReadFile(at(".deck/skills/" + name + "/SKILL.md"))
		if !strings.HasPrefix(string(raw), "---\nname: "+name+"\n") || !strings.Contains(secretaryDuty, "`deck:"+name+"`") {
			t.Fatalf("%s：%.60s", name, raw)
		}
	}
	if _, err := os.Stat(at(".deck/skills/old")); err == nil {
		t.Fatal("旧版的还在")
	}
	args := secretaryArgs("/deck", dir)
	if i := slices.Index(args, "--plugin-dir"); i < 0 || args[i+1] != at(".deck") {
		t.Fatal(args)
	}
}
