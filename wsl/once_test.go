package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 同一个编号的话只打一次字；没打成的，再来还能打。
func TestTellOnce(t *testing.T) {
	c := newCrewTest()
	c.onType = func(d string) {
		if d == "\r" {
			go c.Hook(crewHook{Event: hookPrompt})
		}
	}
	if _, err := c.TellOnce("a", "改"); err != errCrewStarting {
		t.Fatal(err)
	}
	c.idle()
	first := make(chan int, 2)
	for range 2 { // 前一次还没完又来问，等它的结果
		go func() {
			turn, err := c.TellOnce("a", "改")
			if err != nil {
				turn = -1
			}
			first <- turn
		}()
	}
	if x, y := <-first, <-first; x != 0 || y != 0 {
		t.Fatal(x, y)
	}
	c.Hook(crewHook{Event: hookStop, Answer: "好了"})
	c.says("idle")
	if turn, err := c.TellOnce("a", "改"); turn != 0 || err != nil || strings.Count(c.keys(), "改") != 1 {
		t.Fatal(turn, err, c.keys())
	}
	if turn, err := c.TellOnce("b", "再改"); turn != 1 || err != nil {
		t.Fatal(turn, err)
	}
}

// 常驻的那头：同一次 hire 不会开两个；断着的时候结束的工人留着结局，领走了才退出；不给开秘书。
func TestKeepWorkers(t *testing.T) {
	k := startKeep(t)
	fake := filepath.Join(k.home, "claude")
	script := "#!/bin/sh\ncase \"$1\" in --version|auth) exit;; esac\necho 起不来; exit 3\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	k.bridge.cfg.Claude = fake
	a := k.connect()
	args := map[string]any{"role": roleWorker, "ws": "/w", "cwd": k.home, "text": "活", "key": "k1", "cols": 80, "rows": 24}
	if e := a.call("hire", map[string]any{"role": roleSecretary, "ws": "/w"}, nil); !strings.Contains(e, "秘书只在本机") {
		t.Fatal(e)
	}
	var s spawnResult
	if e := a.call("hire", args, &s); e != "" || s.Sid == 0 {
		t.Fatal(e)
	}
	settle(t, "结束", func() bool { return k.bridge.ptys.Count() == 0 })
	if e := a.call("hire", args, nil); e != errCrewGone.Error() {
		t.Fatalf("同一次又开了一个：%q", e)
	}
	_ = a.conn.Close()
	time.Sleep(100 * time.Millisecond)

	b := k.connect() // 没人领的时候不能退出
	if b.first.Run != a.first.Run || len(b.first.Ended) != 1 || b.first.Ended[0].Key != "k1" || b.first.Ended[0].Exit.Sid != s.Sid || b.first.Ended[0].Exit.Code != 3 {
		t.Fatalf("%+v", b.first)
	}
	if _, err := fmt.Fprintf(b.conn, `{"m":"ended-seen","sids":[%d]}`+"\n", s.Sid); err != nil {
		t.Fatal(err)
	}
	settle(t, "领走了", func() bool { return k.bridge.ended.Count() == 0 })
	_ = b.conn.Close()
	k.ended()
}

func TestCheckLogin(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", dir)
	bin := filepath.Join(dir, "claude")
	try := func(version, status string) error {
		t.Helper()
		_ = os.Remove(filepath.Join(dir, "asked"))
		body := "#!/bin/sh\n[ \"$1\" = --version ] && echo '" + version + "' && exit\ntouch asked\necho '" + status + "'\n"
		if err := os.WriteFile(bin, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		return checkLogin(bin, os.Environ())
	}
	const out = `{"loggedIn":false,"authMethod":"none"}`
	var no unfit
	if err := try("2.1.358 (Claude Code)", out); !errors.As(err, &no) {
		t.Fatal("没登录要说", err)
	}
	for _, c := range [][2]string{{"2.1.358 (Claude Code)", `{"loggedIn":true}`}, {"2.1.358 (Claude Code)", "乱的"}, {"2.1.358 (Claude Code)", `{"loggedIn":false,"authMethod":"别的"}`}, {"2.1.40 (Claude Code)", out}, {"", out}} {
		if err := try(c[0], c[1]); err != nil {
			t.Fatal("说不准的要放行", c, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "asked")); err == nil {
		t.Fatal("旧版不认得 auth，会当成交代它的活")
	}
	// 仓库自己带着登录用的，还没信任时问不出来
	_ = os.MkdirAll(filepath.Join(dir, ".claude"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, ".claude/settings.local.json"), []byte(`{"env":{"ANTHROPIC_AUTH_TOKEN":"x"}}`), 0o600)
	if err := try("3.0.0", out); err != nil {
		t.Fatal(err)
	}
}
