package main

import (
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"deckweb/shell/prefs"
	"deckweb/shell/proc"
)

func TestSessionsQuiet(t *testing.T) {
	changes := 0
	s := &Sessions{onChange: func() { changes++ }}
	s.Add(1, "/w", "/w")
	quiet := func() bool { return s.List()[0].Quiet }
	poll := func() bool {
		s.Update([]SessionInfo{{Sid: 1, Alive: true, Fg: "claude", Busy: true}})
		return quiet()
	}
	ago := func(d time.Duration) { s.list[0].heard = time.Now().Add(-d) }

	s.Heard(1)
	if poll() {
		t.Fatal("刚有输出，不该安静")
	}
	ago(quietAfter - time.Second)
	if poll() {
		t.Fatal("还没到时候就安静了")
	}
	ago(quietAfter + time.Second)
	if !poll() {
		t.Fatal("好一阵没输出，应该安静")
	}

	// 打字的回显不算动静；回车之后的算
	s.Typed(1, "a")
	s.Heard(1)
	if !quiet() {
		t.Fatal("回显不该把它叫醒")
	}
	s.list[0].typed = time.Time{}
	s.Typed(1, "\r")
	was := changes
	s.Heard(1)
	if quiet() || changes != was+1 {
		t.Fatal("有输出应该马上醒，并且告诉页面")
	}
	s.Heard(1)
	if changes != was+1 {
		t.Fatal("一直在输出时，不该每次都推状态")
	}
	s.Heard(9) // 没有这个会话也不出错
	s.Typed(9, "a")
}

// 等人的时候多动一会儿，从提醒来的那一刻算起
func TestQuietWhileWaiting(t *testing.T) {
	s := &Sessions{onChange: func() {}}
	s.Add(1, "/w", "/w")
	info := []SessionInfo{{Sid: 1, Alive: true, Fg: "claude", Busy: true}}
	s.Update(info)
	if !s.List()[0].Quiet {
		t.Fatal("还没输出过，应该安静")
	}
	s.Signal(1, Alert{Kind: kindApproval, Tool: "Bash"})
	if s.List()[0].Quiet {
		t.Fatal("来了提醒应该动起来")
	}
	s.list[0].heard = time.Now().Add(-quietAfter * 2)
	if s.Update(info); s.List()[0].Quiet {
		t.Fatal("在等人，不该这么快就静下来")
	}
	s.list[0].heard = time.Now().Add(-waitAfter - time.Second)
	if s.Update(info); !s.List()[0].Quiet {
		t.Fatal("等了很久没人理，应该静静地亮着")
	}
}

func TestDataSid(t *testing.T) {
	for line, want := range map[string]int{
		`{"t":"data","sid":7,"d":"x"}`: 7, `{"t":"data","sid":120,"d":"9"}`: 120, `{"t":"data"}`: 0, `{"t":"exit","sid":7}`: 7,
	} {
		if got := readSid([]byte(line)); got != want {
			t.Errorf("%s 取出 %d，应为 %d", line, got, want)
		}
	}
}

// 从 bridge 来的输出、从页面来的按键，都要记到
func TestHubActivity(t *testing.T) {
	h, m := newHub(proc.Program(func() *exec.Cmd { return exec.Command("true") }), &fakeDesktop{}, prefs.Load(filepath.Join(t.TempDir(), "settings.json")))
	m.sessions.Add(3, "/w", "/w")
	m.sessions.Update([]SessionInfo{{Sid: 3, Alive: true, Fg: "claude", Busy: true}})
	quiet := func() bool { return m.sessions.List()[0].Quiet }
	h.FromMain([]byte(`{"m":"write","sid":3,"d":"x"}`))
	m.fromBridge([]byte(`{"t":"data","sid":3,"d":"x"}`))
	if !quiet() {
		t.Fatal("回显把它叫醒了")
	}
	m.sessions.list[0].typed = time.Time{}
	m.fromBridge([]byte(`{"t":"data","sid":3,"d":"output"}`))
	if quiet() {
		t.Fatal("有输出还安静着")
	}
}
