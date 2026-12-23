package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
)

// 各个系统问法不同，问出来的要一样。
func TestProcInfo(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// 经链接启动，名字按链接的算
	real, err := exec.LookPath("sleep")
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "codex")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(link, "30")
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	if got, err := procCwd(pid); err != nil || got != dir {
		t.Errorf("procCwd = %q, %v，应该是 %q", got, err, dir)
	}
	if comm, argv := procCommand(pid); comm != "codex" || !slices.Equal(argv, []string{link, "30"}) {
		t.Errorf("procCommand = %q, %q", comm, argv)
	}
	if isProcMissingOrZombie(pid) {
		t.Error("还在运行，却说没有了")
	}
	if got := findProcessInGroup(pid, os.Getpid()); got != pid {
		t.Errorf("findProcessInGroup = %d，应该是 %d", got, pid)
	}

	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if !isProcMissingOrZombie(pid) {
		t.Error("已经结束，却说还在")
	}
	if _, err := procCwd(pid); err == nil {
		t.Error("已经结束的进程不该有当前目录")
	}
}
