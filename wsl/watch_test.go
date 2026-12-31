package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func waitPaths(t *testing.T, ch <-chan string, timeout time.Duration, want ...string) {
	t.Helper()
	got := map[string]bool{}
	deadline := time.After(timeout)
	for {
		all := true
		for _, w := range want {
			if !got[w] {
				all = false
				break
			}
		}
		if all {
			return
		}
		select {
		case p := <-ch:
			got[p] = true
		case <-deadline:
			t.Fatalf("超时没等到 %v，只收到 %v", want, got)
		}
	}
}

// 真实目录和软链目录同时监控：两边都能收到变化；收起一个不会把另一个的监控删掉。
func TestDirWatcherSymlinkAlias(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	linkDir := filepath.Join(root, "link")
	if err := os.Mkdir(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}

	told := make(chan string, 16)
	w, err := newDirWatcher(30*time.Millisecond, func(p string) { told <- p })
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	if !w.Watch(realDir) || !w.Watch(linkDir) {
		t.Fatal("应该都能监控上")
	}

	// 在目录里新建子文件夹和内部文件，两个路径都要收到通知
	sub := filepath.Join(realDir, "added")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "SKILL.md"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitPaths(t, told, 2*time.Second, realDir, linkDir)

	// 取消真实路径的监控后，软链路径的监控必须继续生效
	if !w.Unwatch(realDir) {
		t.Fatal("unwatch realDir 失败")
	}
	if err := os.WriteFile(filepath.Join(realDir, "after.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitPaths(t, told, 2*time.Second, linkDir)
}

// 目录删掉重建（不管有没有父目录监控）后，不用重新 Watch 也能继续收到后续改动。
func TestDirWatcherRecreateAndEnsure(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	told := make(chan string, 16)
	w, err := newDirWatcher(40*time.Millisecond, func(p string) { told <- p })
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	if !w.Watch(sub) {
		t.Fatal("watch sub 失败")
	}

	// 快速删掉重建（常见于构建工具或脚本覆盖目录）
	if err := os.RemoveAll(sub); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	waitPaths(t, told, 2*time.Second, sub)

	// 重建之后再新建文件，仍能收到通知
	if err := os.WriteFile(filepath.Join(sub, "a.txt"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitPaths(t, told, 2*time.Second, sub)

	// 删掉后过一阵子（超过防抖时间）再重建，Ensure 也能重新挂上
	if err := os.RemoveAll(sub); err != nil {
		t.Fatal(err)
	}
	waitPaths(t, told, 2*time.Second, sub)
	time.Sleep(60 * time.Millisecond)

	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	w.Ensure(sub)
	if err := os.WriteFile(filepath.Join(sub, "b.txt"), []byte("2"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitPaths(t, told, 2*time.Second, sub)
}

// 父目录也开着监控时，软链改了指向后自动切换到新目标继续监控。
func TestDirWatcherSymlinkRetarget(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a")
	b := filepath.Join(root, "b")
	link := filepath.Join(root, "cur")
	for _, d := range []string{a, b} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(a, link); err != nil {
		t.Fatal(err)
	}

	told := make(chan string, 16)
	w, err := newDirWatcher(30*time.Millisecond, func(p string) { told <- p })
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	if !w.Watch(root) || !w.Watch(link) {
		t.Fatal("watch 失败")
	}

	// 把软链改指向 b
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(b, link); err != nil {
		t.Fatal(err)
	}
	waitPaths(t, told, 2*time.Second, root, link)

	// 在新目标 b 里写文件，link 应该收到通知
	if err := os.WriteFile(filepath.Join(b, "fresh.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitPaths(t, told, 2*time.Second, link)
}

// 没展开的软链接也列在目录里：删掉、重新建、指向的东西不存在，都要刷新它所在的目录。
func TestDirWatcherSymlinkItself(t *testing.T) {
	root, target := t.TempDir(), t.TempDir()
	link := filepath.Join(root, "cur")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	told := make(chan string, 16)
	w, err := newDirWatcher(30*time.Millisecond, func(p string) { told <- p })
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if !w.Watch(root) {
		t.Fatal("watch 失败")
	}
	for _, step := range []func() error{
		func() error { return os.Remove(link) },
		func() error { return os.Symlink(filepath.Join(root, "没有"), link) },
		func() error { return os.Remove(link) },
		func() error { return os.Symlink(target, link) },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
		waitPaths(t, told, 2*time.Second, root)
		time.Sleep(80 * time.Millisecond) // 等这一步的通知都到齐，不算到下一步头上
		for len(told) > 0 {
			<-told
		}
	}
}

// 文件夹改名时，里面盯着的子目录也换到新路径；之后取消老路径，不能把新的一起取消。
func TestDirWatcherRenamedAbove(t *testing.T) {
	root := t.TempDir()
	at := func(p string) string { return filepath.Join(root, p) }
	if err := os.MkdirAll(at("old/sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	told := make(chan string, 16)
	w, err := newDirWatcher(30*time.Millisecond, func(p string) { told <- p })
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if !w.Watch(root) || !w.Watch(at("old/sub")) {
		t.Fatal("watch 失败")
	}
	if err := os.Rename(at("old"), at("new")); err != nil {
		t.Fatal(err)
	}
	waitPaths(t, told, 2*time.Second, root, at("old/sub"))
	if !w.Watch(at("new/sub")) || !w.Unwatch(at("old/sub")) {
		t.Fatal("换不到新路径")
	}
	if err := os.WriteFile(at("new/sub/f"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	waitPaths(t, told, 2*time.Second, at("new/sub"))
}
