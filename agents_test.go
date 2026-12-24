package main

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestIsAgent(t *testing.T) {
	for fg, want := range map[string]bool{
		"claude": true, "Codex": true, "codex-linux-x64": true, "claude_dev": true, "cursor-agent": true,
		"": false, "bash": false, "vim": false, "ampere": false, "cursor": false,
	} {
		if isAgent(fg) != want {
			t.Errorf("%q 应为 %v", fg, want)
		}
	}
}

func TestSessionsAgent(t *testing.T) {
	s := &Sessions{onChange: func() {}}
	s.Add(1, "/w", "/w")
	for _, c := range []struct {
		fg         string
		busy, want bool
	}{{"claude", true, true}, {"vim", true, false}, {"codex", true, true}, {"", false, false}} {
		s.Update([]SessionInfo{{Sid: 1, Alive: true, Fg: c.fg, Busy: c.busy}})
		if s.List()[0].Agent != c.want {
			t.Errorf("前台是 %q 时应为 %v", c.fg, c.want)
		}
	}
}

func TestSidebarModeRemembered(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	open := func() (*Hub, *fakeConn) {
		h, c := NewHub(program(func() *exec.Cmd { return exec.Command("true") }), &fakeDesktop{}, LoadSettings(file)), &fakeConn{}
		h.AttachMain(c, map[string]any{"t": "shell"})
		return h, c
	}
	h, c := open()
	if !c.has(`"agents":false`) {
		t.Fatal("第一次打开应该是「文件夹」")
	}
	h.FromMain([]byte(`{"m":"shell:sidebar","agents":true}`))
	if h, c = open(); !c.has(`"agents":true`) {
		t.Fatal("没记住「智能体」")
	}
	h.FromMain([]byte(`{"m":"shell:sidebar","agents":false}`))
	if _, c = open(); !c.has(`"agents":false`) {
		t.Fatal("没记住切回「文件夹」")
	}
}
