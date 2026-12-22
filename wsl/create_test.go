package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCreateIn(t *testing.T) {
	home := t.TempDir()
	at := func(p string) string { return filepath.Join(home, p) }
	if p, err := createIn(home, "~", "新 文件夹", true); err != nil || p != at("新 文件夹") {
		t.Fatalf("%s %v", p, err)
	}
	if p, err := createIn(home, at("新 文件夹"), "-a.txt", false); err != nil || p != at("新 文件夹/-a.txt") {
		t.Fatalf("%s %v", p, err)
	}
	if st, err := os.Stat(at("新 文件夹/-a.txt")); err != nil || !st.Mode().IsRegular() || st.Size() != 0 || st.Mode()&0o111 != 0 {
		t.Fatalf("%v %v", st, err)
	}
	// 同名的不能动，断掉的链接也算
	_ = os.WriteFile(at("f"), []byte("旧"), 0o644)
	_ = os.Symlink(at("别处"), at("link"))
	for _, name := range []string{"f", "link", "新 文件夹"} {
		for _, folder := range []bool{false, true} {
			if _, err := createIn(home, home, name, folder); err == nil || err.Error() != "这里已经有「"+name+"」了" {
				t.Fatalf("%s：%v", name, err)
			}
		}
	}
	if b, _ := os.ReadFile(at("f")); string(b) != "旧" {
		t.Fatalf("被改了：%s", b)
	}
	if _, err := os.Lstat(at("别处")); err == nil {
		t.Fatal("顺着链接建到别处去了")
	}
	for _, name := range []string{"", ".", "..", "a/b", "../x", "/x", "a\x00"} {
		if _, err := createIn(home, home, name, false); err == nil {
			t.Fatalf("不该能建：%q", name)
		}
	}
	if _, err := createIn(home, at("没有"), "x", false); err == nil {
		t.Fatal("文件夹不在了，不该补上")
	}
}

func TestBridgeCreateProtocol(t *testing.T) {
	home := t.TempDir()
	h := startTestBridge(t, home, 0)
	defer h.close()
	for name, folder := range map[string]bool{"d": true, "f": false} {
		r := h.call("create", map[string]any{"path": home, "name": name, "folder": folder})
		st, err := os.Stat(filepath.Join(home, name))
		if err != nil || st.IsDir() != folder || string(r.Result) != `"`+filepath.Join(home, name)+`"` {
			t.Fatalf("%s %s %v", r.Result, r.Error, err)
		}
	}
}
