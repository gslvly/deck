package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// spawnOne 开一个终端，等它开好。
func (r *relayed) spawnOne(t *testing.T) {
	t.Helper()
	_, _ = io.WriteString(r.in, `{"id":1,"m":"spawn","ws":"/w","cwd":"~"}`+"\n")
	for line := ""; !strings.Contains(line, `"id":1`); {
		var err error
		if line, err = r.out.ReadString('\n'); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUpgradeKeeper(t *testing.T) {
	dir, home := filepath.Join(shortDir(t), "k"), t.TempDir()
	_ = os.WriteFile(filepath.Join(home, ".zshrc"), nil, 0o600)
	as := func(build string, flags ...string) *relayed {
		t.Helper()
		r, err := relayAs(build, dir, home, flags...)
		if err != nil {
			t.Fatal(err)
		}
		if pid := r.ready.PID; pid > 1 {
			t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGTERM) })
		}
		return r
	}
	old := as("旧")
	old.spawnOne(t)

	// 还有终端：不接，也不动它
	asked := as("新")
	if asked.line != frameMark+`{"t":"stale","sessions":1,"ended":0}`+"\n" {
		t.Fatalf("%q", asked.line)
	}
	if rest, _ := io.ReadAll(asked.out); len(rest) != 0 {
		t.Errorf("说完就该走：%q", rest)
	}
	asked.leave()
	if !alive(old.ready.PID) {
		t.Fatal("没点升级就结束了")
	}
	// 同一份的照常接上，点了升级也不该白白结束终端
	same := as("旧", "--upgrade")
	if same.ready.Run != old.ready.Run || len(same.ready.Sessions) != 1 {
		t.Fatalf("应该还是原来那个：%+v", same.ready)
	}
	// 用户点了升级
	now := as("新", "--upgrade")
	if now.ready.Build != "新" || now.ready.Run == old.ready.Run || len(now.ready.Sessions) != 0 {
		t.Fatalf("没换成新的：%+v", now.ready)
	}
	if alive(old.ready.PID) && !isProcMissingOrZombie(old.ready.PID) {
		t.Error("旧的还在")
	}
	// 里面空着，不用问就换
	next := as("更新")
	if next.ready.Build != "更新" {
		t.Fatalf("空着的没换：%q", next.line)
	}
	next.leave()
}

// 进程号对不上的不能动。
func TestQuitOnlyKeeper(t *testing.T) {
	for _, pid := range []int{-1, 0, 1, os.Getpid()} {
		if err := (keeperInfo{PID: pid}).quit("/tmp/x"); err == nil || !strings.Contains(err.Error(), "认不出") {
			t.Errorf("%d：%v", pid, err)
		}
	}
}
