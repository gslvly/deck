package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenameTo(t *testing.T) {
	home := t.TempDir()
	at := func(p string) string { return filepath.Join(home, p) }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(at("夹/里面"), 0o755))
	must(os.WriteFile(at("f 1.txt"), []byte("一"), 0o755))
	must(os.WriteFile(at("占用"), []byte("旧的"), 0o644))
	must(os.Symlink("夹", at("链接")))
	must(os.Symlink("没有", at("断的")))
	must(os.Link(at("占用"), at("硬链接"))) // 是同一个文件，但两个名字都在，也算重名

	for _, c := range []struct{ path, name, want string }{
		{at("f 1.txt"), "占用", "已经有「占用」"},
		{at("f 1.txt"), "夹", "已经有「夹」"},
		{at("f 1.txt"), "断的", "已经有「断的」"},
		{at("硬链接"), "占用", "已经有「占用」"},
		{at("没有"), "x", "已经不在了"},
		{at("f 1.txt"), "", "名字不能是空的"},
		{at("f 1.txt"), "..", "名字不能是空的"},
		{at("f 1.txt"), "夹/x", "也不能有 /"},
		{home, "x", "不能给"},
		{"/mnt/c", "x", "不能给"},
	} {
		if _, err := renameTo(home, c.path, c.name); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s → %q：%v", c.path, c.name, err)
		}
	}
	if b, _ := os.ReadFile(at("占用")); string(b) != "旧的" {
		t.Fatalf("被盖掉了：%s", b)
	}

	p, err := renameTo(home, "~/f 1.txt", "-新 名字.md")
	if b, _ := os.ReadFile(at("-新 名字.md")); err != nil || p != at("-新 名字.md") || string(b) != "一" {
		t.Fatal(p, err, string(b))
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o755 {
		t.Fatal("权限变了", st.Mode())
	}
	if _, err := renameTo(home, at("链接"), "别名"); err != nil {
		t.Fatal(err)
	}
	if to, _ := os.Readlink(at("别名")); to != "夹" {
		t.Fatal("链接该只改它自己", to)
	}
	if _, err := renameTo(home, at("夹"), "目录"); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(at("目录/里面")); err != nil || !st.IsDir() {
		t.Fatal("里面的没跟着", err)
	}
	// 只改大小写：分不分大小写的盘上都要能改
	if _, err := renameTo(home, at("目录/里面"), "Abc"); err != nil {
		t.Fatal(err)
	}
	if _, err := renameTo(home, at("目录/Abc"), "abc"); err != nil || !listed(at("目录"), "abc") || listed(at("目录"), "Abc") {
		t.Fatal(err)
	}
}

func TestBridgeRenameProtocol(t *testing.T) {
	home := t.TempDir()
	h := startTestBridge(t, home, 0)
	defer h.close()
	_ = os.WriteFile(filepath.Join(home, "a"), []byte("x"), 0o644)
	args := map[string]any{"path": filepath.Join(home, "a"), "name": "b"}
	if r := h.call("rename", args); r.Error != "" || string(r.Result) != `"`+home+`/b"` {
		t.Fatalf("%s %s", r.Result, r.Error)
	}
	if r := h.call("rename", args); !strings.Contains(r.Error, "已经不在了") {
		t.Fatal(r.Error)
	}
}
