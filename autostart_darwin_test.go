package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutoStart(t *testing.T) {
	a := &AutoStart{dir: filepath.Join(t.TempDir(), "LaunchAgents"), id: appID, command: []string{"/Users/me/a & b/Deck", "--hidden"}}
	if err := a.Refresh(); err != nil || a.Enabled() {
		t.Fatal("没开过，不该自己打开", err)
	}
	if err := a.Set(true); err != nil || !a.Enabled() {
		t.Fatal("没打开", err)
	}
	out, err := exec.Command("plutil", "-extract", "ProgramArguments", "json", "-o", "-", a.path()).Output()
	if got := strings.ReplaceAll(string(out), `\/`, "/"); err != nil || got != `["/Users/me/a & b/Deck","--hidden"]` {
		t.Fatal(got, err)
	}
	for range 2 { // 本来就关着，再关也不算错
		if err := a.Set(false); err != nil || a.Enabled() {
			t.Fatal("没关掉", err)
		}
	}
}
