package system

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutoStart(t *testing.T) {
	a := &AutoStart{Dir: filepath.Join(t.TempDir(), "LaunchAgents"), Command: []string{"/Users/me/a & b/Deck", "--hidden"}}
	if err := a.Refresh(); err != nil || a.Enabled() {
		t.Fatal("没开过，不该自己打开", err)
	}
	if err := a.Set(true); err != nil || !a.Enabled() {
		t.Fatal("没打开", err)
	}
	old := filepath.Join(a.Dir, AppID+"-ssh-h.plist")
	if err := os.WriteFile(old, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.Sweep(); err != nil || !a.Enabled() {
		t.Fatal("清旧的，却把自己的清了", err)
	}
	if _, err := os.Stat(old); err == nil {
		t.Fatal("以前给服务器写的没清掉")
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
