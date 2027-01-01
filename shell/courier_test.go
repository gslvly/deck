package main

import (
	"bytes"
	"context"
	"deckweb/sshtest"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"deckweb/shell/cargo"
	"deckweb/shell/server"
	"deckweb/shell/testkit"
)

func newCourier(t *testing.T) (*Courier, string) {
	stage := t.TempDir()
	return &Courier{
		remote: testkit.Here("/"),
		stage:  func() (string, error) { return stage, nil },
		dir:    filepath.Join(t.TempDir(), "下载"),
	}, stage
}

func TestCourier(t *testing.T) {
	c, stage := newCourier(t)
	from := t.TempDir()
	name := filepath.Join(from, "it's 中.txt")
	testkit.WriteFile(t, name, "你好")
	there, err := c.Upload(context.Background(), []string{name}, nil)
	if err != nil || len(there) != 1 || there[0] != filepath.Join(stage, "0/it's 中.txt") || testkit.ReadFile(there[0]) != "你好" {
		t.Fatal(there, err)
	}
	if _, err := c.Upload(context.Background(), []string{filepath.Join(from, "没有")}, nil); err == nil {
		t.Fatal("没有的文件应该报错")
	}
	here, err := c.Fetch(context.Background(), name)
	if err != nil || filepath.Base(here) != "it's 中.txt" || testkit.ReadFile(here) != "你好" {
		t.Fatal(here, err)
	}
	if _, err := c.Fetch(context.Background(), from+"/没有"); err == nil {
		t.Fatal("没有的文件应该报错")
	}
	old := time.Now().Add(-25 * time.Hour)
	_ = os.Chtimes(filepath.Dir(here), old, old)
	c.clean()
	if _, err := os.Stat(here); err == nil {
		t.Fatal("一天前下载的该清掉")
	}
	c.remote = testkit.Broken{}
	if _, err := c.Upload(context.Background(), []string{name}, nil); err == nil || err.Error() != "没传上去：断了" {
		t.Fatal(err)
	}
}

func TestSSHClipboard(t *testing.T) {
	system := &memClipboard{}
	desktop := &Clipboard{FileClipboard: system}
	_ = desktop.SetFiles([]string{"/桌面/旧的"})
	uploaded := false
	site := sshSite{"edy", func([]string) ([]string, error) { uploaded = true; return []string{"/stage/0/x"}, nil }}
	hold, told := make(chan error), make(chan string, 1)
	c := &sshClipboard{desktop: desktop, site: site, tell: func(title, _ string) { told <- title },
		fetch: func(_ context.Context, p string) (string, error) { return "/下载" + p, <-hold }}
	mark, _ := site.ToDesktop("/w/a")
	copyIt := func() { _ = c.SetFiles([]string{mark}) }
	paste := func() string {
		f, _ := c.Files()
		there, err := site.FromDesktop(f)
		if err != nil {
			t.Fatal(err)
		}
		return there[0]
	}

	copyIt()
	if paste() != "/w/a" || uploaded {
		t.Fatal("还没下载完，在 Deck 里也该能粘贴")
	}
	other := &sshClipboard{desktop: desktop, site: sshSite{"别的", nil}}
	for _, c := range []FileClipboard{desktop, other} {
		if f, err := c.Files(); err == nil {
			t.Fatal("还没下载完，别的机器上不能粘出以前的", f)
		}
	}
	hold <- nil
	testkit.Eventually(t, "放进系统剪贴板", func() bool { f, err := desktop.Files(); return err == nil && f[0] == "/下载/w/a" })
	if paste() != "/w/a" || uploaded {
		t.Fatal("下载完了，在 Deck 里粘贴不该再传回去")
	}
	copyIt()
	_ = desktop.SetFiles([]string{"/桌面/新的"})
	hold <- nil
	if paste() != "/stage/0/x" || !uploaded {
		t.Fatal("后来在别处复制了，该用新的")
	}
	time.Sleep(20 * time.Millisecond)
	if f, _ := desktop.Files(); f[0] != "/桌面/新的" {
		t.Fatal("盖掉了用户后来复制的")
	}
	copyIt()
	hold <- errors.New("断了")
	if got := <-told; got != "没有下载到这台电脑" {
		t.Fatal(got)
	}
	if paste() != "/w/a" {
		t.Fatal("没下载成，在 Deck 里照样能粘贴")
	}
}

// 启动时把每台的旧下载都清掉，移除了的服务器也算；刚下的、别人的不动。
func TestSweepDownloads(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	t.Setenv("TMP", temp)
	mine, other := filepath.Join(downloads("ssh://me@far:22"), "1"), filepath.Join(temp, "deck-web-verify", "1")
	fresh := filepath.Join(downloads("ecs"), "2")
	old := time.Now().Add(-25 * time.Hour)
	for _, dir := range []string{mine, other, fresh} {
		_ = os.MkdirAll(dir, 0o700)
		if dir != fresh {
			_ = os.Chtimes(dir, old, old)
		}
	}
	sweepDownloads()
	there := func(dir string) bool { _, err := os.Stat(dir); return err == nil }
	if there(mine) || !there(other) || !there(fresh) {
		t.Fatal(there(mine), there(other), there(fresh))
	}
}

func TestNoRoom(t *testing.T) {
	defer func(was func(string) (uint64, error)) { cargo.FreeSpace = was }(cargo.FreeSpace)
	cargo.FreeSpace = func(string) (uint64, error) { return 3 << 20, nil }
	c, _ := newCourier(t)
	big, small := filepath.Join(t.TempDir(), "大的"), filepath.Join(t.TempDir(), "小的")
	testkit.WriteFile(t, big, "")
	_ = os.Truncate(big, 5<<20)
	testkit.WriteFile(t, small, "你好")
	if _, err := c.Fetch(context.Background(), big); err == nil || err.Error() != "这台电脑的磁盘空间不够：要 5 MB，只剩 3 MB" {
		t.Fatal(err)
	}
	if _, err := c.Fetch(context.Background(), small); err != nil {
		t.Fatal(err)
	}
}

func TestDirectCourier(t *testing.T) {
	far := &sshtest.Server{Password: "对"}
	s := openServer(t, far)
	d := &server.Direct{Find: func() (server.Server, string, error) { return s, "对", nil }, Idle: time.Minute}
	defer d.Close()
	stage, from := t.TempDir(), t.TempDir()
	c := &Courier{remote: d, stage: func() (string, error) { return stage, nil }, dir: filepath.Join(t.TempDir(), "下载")}
	name := filepath.Join(from, "it's 中.bin")
	big := bytes.Repeat([]byte("数据"), 500000)
	testkit.WriteFile(t, name, string(big))
	there, err := c.Upload(context.Background(), []string{name}, nil)
	if err != nil || testkit.ReadFile(there[0]) != string(big) {
		t.Fatal(there, err)
	}
	back, err := c.Fetch(context.Background(), there[0])
	if err != nil || testkit.ReadFile(back) != string(big) {
		t.Fatal(back, err)
	}
	if n := far.Logins.Load(); n != 1 {
		t.Fatal("传几次都该用一条连接", n)
	}
}
