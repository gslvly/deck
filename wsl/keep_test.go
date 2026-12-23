package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func settle(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("等不到：" + what)
		}
	}
}

func TestSessionsOutliveClient(t *testing.T) {
	k := startKeep(t)
	a := k.connect()
	if len(a.first.Sessions) != 0 {
		t.Fatalf("一开始不该有会话：%+v", a.first.Sessions)
	}
	sid := a.spawn("/w")
	_ = os.Mkdir(filepath.Join(k.home, "sub"), 0o755)
	a.run(sid, `cd sub; echo one$((1+1))`)
	a.shows(sid, "one2")
	time.Sleep(50 * time.Millisecond) // 等提示符出完
	before, at := a.seen(sid)
	_ = a.conn.Close()
	settle(t, "断开", func() bool {
		k.bridge.events.mu.Lock()
		defer k.bridge.events.mu.Unlock()
		return k.bridge.events.to == nil
	})
	_ = k.bridge.ptys.Write(sid, "echo two$((1+1))\r") // 没人连着时接着输出
	settle(t, "输出", func() bool {
		r := k.bridge.ptys.Get(sid).out
		r.mu.Lock()
		defer r.mu.Unlock()
		return strings.Contains(string(r.buf), "two2")
	})

	b := k.connect()
	if s := b.first.Sessions; len(s) != 1 || s[0].Sid != sid || s[0].Ws != "/w" || !strings.HasSuffix(s[0].Cwd, "/sub") || s[0].Alerts == nil || b.first.Run != a.first.Run {
		t.Fatalf("会话没留下：%+v", b.first)
	}
	k.bridge.ptys.Get(sid).out.Add([]byte("还没接上"))
	time.Sleep(20 * time.Millisecond)
	if text, _ := b.seen(sid); text != "" {
		t.Errorf("没 attach 就收到了输出：%q", text)
	}
	var missed, all attachResult
	b.call("attach", map[string]any{"sid": sid, "at": at}, &missed)
	if missed.Reset || !strings.Contains(missed.Data, "two2") || strings.Contains(missed.Data, "one2") || !strings.HasSuffix(missed.Data, "还没接上") {
		t.Errorf("该只补缺的：%+v", missed)
	}
	b.run(sid, `stty size; echo three$((1+1))`)
	b.shows(sid, "three2")
	b.shows(sid, "20 90")
	live, end := b.seen(sid)
	if int64(len(live)) != end-missed.At {
		t.Errorf("补的和后来的接不上：%d %d %d", len(live), missed.At, end)
	}
	b.call("attach", map[string]any{"sid": sid, "at": 0}, &all)
	if !all.Reset || all.Cols != 90 || all.Rows != 20 || !strings.HasPrefix(all.Data, before+missed.Data+live) {
		t.Errorf("从头补的不对：%+v", all)
	}
	if e := b.call("attach", map[string]any{"sid": 99}, nil); e != "终端已经结束了" {
		t.Error(e)
	}
}

func TestAlertsWaitForClient(t *testing.T) {
	k := startKeep(t)
	a := k.connect()
	sid, other := a.spawn("/w"), a.spawn("/w")
	hook := func(sid int, kind, tool string) {
		if err := sendHookPacket(filepath.Join(k.dir, signalSock), hookPacket{Sid: sid, Kind: kind, Tool: tool}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	hook(sid, "approval", "Bash")
	if m := a.wait("提醒", func(m keptMsg) bool { return m.T == "signal" }); m.N != 1 || m.Sid != sid {
		t.Fatalf("%+v", m)
	}
	_ = a.conn.Close()
	hook(sid, "approval", "Edit")
	hook(other, "done", "")

	b := k.connect()
	s := b.first.Sessions
	if len(s) != 2 || len(s[0].Alerts) != 2 || s[0].Alerts[1].N != 2 || s[0].Alerts[1].Tool != "Edit" || len(s[1].Alerts) != 1 || s[1].Alerts[0].N != 3 {
		t.Fatalf("提醒没留下：%+v", s)
	}
	b.call("write", map[string]any{"sid": sid, "d": "\x1b[I"}, nil) // 终端自己的应答
	if n := len(k.bridge.ptys.Get(sid).alerts.List()); n != 2 {
		t.Errorf("不是用户操作，却清掉了：%d", n)
	}
	b.call("write", map[string]any{"sid": sid, "d": "1"}, nil)
	if n := len(k.bridge.ptys.Get(sid).alerts.List()); n != 0 {
		t.Errorf("用户处理过了，还留着 %d 条", n)
	}
	hook(sid, "approval", "Bash")
	k.bridge.resolve(sid)
	b.wait("有结果了", func(m keptMsg) bool { return m.T == "resolved" && m.Sid == sid })
	if n := len(k.bridge.ptys.Get(sid).alerts.List()); n != 0 {
		t.Errorf("已经有结果了，还留着 %d 条", n)
	}
}

func TestNewClientTakesOver(t *testing.T) {
	k := startKeep(t)
	a := k.connect()
	sid := a.spawn("/w")
	a.call("watch", map[string]any{"path": k.home}, nil)
	b := k.connect()
	a.wait("被顶掉", func(m keptMsg) bool { return m.T == "taken" })
	a.closed()
	if _, err := os.Create(filepath.Join(k.home, "x")); err != nil {
		t.Fatal(err)
	}
	b.call("attach", map[string]any{"sid": sid}, nil)
	b.run(sid, `echo mine$((1+1))`)
	b.shows(sid, "mine2")
	time.Sleep(300 * time.Millisecond)
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, m := range b.lines {
		if m.T == "fs" {
			t.Error("前一个客户端盯的目录还留着")
		}
	}
}

// 客户端不读了（比如电脑睡了）：先等一阵，然后当它断了，程序接着跑
func TestStuckClientDoesNotStallTerminal(t *testing.T) {
	if testing.Short() {
		t.Skip("要等 10 秒")
	}
	k := startKeep(t)
	a := k.connect()
	sid := a.spawn("/w")
	a.shows(sid, "$")
	_ = a.conn.Close()
	settle(t, "断开", func() bool {
		k.bridge.events.mu.Lock()
		defer k.bridge.events.mu.Unlock()
		return k.bridge.events.to == nil
	})

	stuck := k.connectStuck(sid)
	defer stuck.Close()
	done := filepath.Join(k.home, "done")
	k.bridge.ptys.Write(sid, "seq 1 400000; touch "+done+"\r")
	for end := time.Now().Add(writeTimeout + 15*time.Second); ; time.Sleep(50 * time.Millisecond) {
		if _, err := os.Stat(done); err == nil {
			break
		}
		if time.Now().After(end) {
			t.Fatal("终端里的程序卡住了")
		}
	}
	c := k.connect()
	var r attachResult
	c.call("attach", map[string]any{"sid": sid}, &r)
	if !r.Reset || !strings.Contains(r.Data, "400000") {
		t.Errorf("输出没留下：%d 字节", len(r.Data))
	}
}

func TestKeeperLeavesWhenIdle(t *testing.T) {
	k := startKeep(t)
	a := k.connect()
	sid := a.spawn("/w")
	_ = a.conn.Close()
	time.Sleep(100 * time.Millisecond)
	select {
	case <-k.done:
		t.Fatal("还有终端，不该退出")
	default:
	}
	b := k.connect()
	b.call("kill", map[string]any{"sid": sid}, nil)
	b.wait("结束", func(m keptMsg) bool { return m.T == "exit" && m.Sid == sid })
	time.Sleep(50 * time.Millisecond)
	select {
	case <-k.done:
		t.Fatal("还连着，不该退出")
	default:
	}
	_ = b.conn.Close()
	k.ended()
	for _, name := range []string{keepSock, signalSock} {
		if _, err := os.Stat(filepath.Join(k.dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s 没删掉", name)
		}
	}
}

func TestStageThenCopy(t *testing.T) {
	k := startKeep(t)
	a := k.connect()
	var stage string
	if e := a.call("stage", nil, &stage); e != "" || !strings.HasPrefix(stage, filepath.Join(k.home, ".cache/deck/trash")+"/") {
		t.Fatal(stage, e)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(stage, "夹/里"), 0o755))
	must(os.WriteFile(filepath.Join(stage, "a.txt"), []byte("新"), 0o644))
	must(os.WriteFile(filepath.Join(k.home, "a.txt"), []byte("旧"), 0o644))
	var res copyResult
	if e := a.call("copy", map[string]any{"path": "~", "srcs": []string{stage + "/a.txt", stage + "/夹"}}, &res); e != "" {
		t.Fatal(e)
	}
	if want := []string{k.home + "/a - 副本.txt", k.home + "/夹"}; strings.Join(res.Paths, "|") != strings.Join(want, "|") {
		t.Fatal(res.Paths)
	}
	if _, err := os.Stat(stage); !os.IsNotExist(err) {
		t.Error("搬空以后，暂放的文件夹还在")
	}
	// 别处的照常复制，原来的还在
	if e := a.call("copy", map[string]any{"path": "~/夹", "srcs": []string{k.home + "/a.txt"}}, &res); e != "" {
		t.Fatal(e)
	}
	if b, _ := os.ReadFile(k.home + "/a.txt"); string(b) != "旧" {
		t.Error("原来的没了")
	}

	tr := k.bridge.trash
	left, err := tr.Stage()
	must(err)
	tr.Clean(time.Now().Add(23 * time.Hour))
	if _, err := os.Stat(left); err != nil {
		t.Error("清早了")
	}
	tr.Clean(time.Now().Add(25 * time.Hour))
	if _, err := os.Stat(left); err == nil {
		t.Error("过了一天还没清")
	}
}

func TestOpenThroughKeeper(t *testing.T) {
	k := startKeep(t)
	a := k.connect()
	a.spawn("/w") // 留着它，断开后常驻进程才不退出
	env := map[string]string{"DECK_SOCKET": filepath.Join(k.dir, signalSock)}
	open := func() error { return runOpen([]string{k.home}, func(n string) string { return env[n] }) }
	if err := open(); err != nil {
		t.Fatal(err)
	}
	real, _ := filepath.EvalSymlinks(k.home)
	a.wait("打开", func(m keptMsg) bool { return m.T == "open" && m.Path == real })
	_ = a.conn.Close()
	settle(t, "断开", func() bool {
		k.bridge.events.mu.Lock()
		defer k.bridge.events.mu.Unlock()
		return k.bridge.events.to == nil
	})
	if err := open(); err == nil || err.Error() != "Deck 没有连着" {
		t.Errorf("没人连着要说清楚：%v", err)
	}
	env["DECK_SOCKET"] = filepath.Join(k.home, signalSock)
	if err := open(); err != errNoKeeper {
		t.Errorf("常驻进程不在：%v", err)
	}
}
