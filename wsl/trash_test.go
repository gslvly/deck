package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTrash(t *testing.T) {
	// /dev/shm 和临时目录不在同一块盘上，跨盘也要能移
	shm, err := os.MkdirTemp("/dev/shm", "deck-trash-test-")
	if err != nil {
		shm = t.TempDir()
	}
	defer os.RemoveAll(shm)
	for _, dir := range []string{filepath.Join(t.TempDir(), "a/trash"), filepath.Join(shm, "trash")} {
		home := filepath.Join(t.TempDir(), "me")
		at := func(p string) string { return filepath.Join(home, p) }
		read := func(p string) string { b, _ := os.ReadFile(at(p)); return string(b) }
		gone := func(p string) bool { _, err := os.Lstat(at(p)); return os.IsNotExist(err) }
		_ = os.MkdirAll(at("p/dir/sub"), 0o755)
		_ = os.WriteFile(at("p/dir/sub/f"), []byte("旧"), 0o600)
		_ = os.Symlink(at("p/dir"), at("link"))
		tr := Trash{home, dir}

		items, err := tr.Put([]string{at("link"), at("p/dir")})
		if err != nil || len(items) != 2 || !gone("link") || !gone("p/dir") {
			t.Fatalf("%v %v", items, err)
		}
		// 上级没了、名字又被占了，都能恢复
		_ = os.RemoveAll(at("p"))
		if to, err := tr.Restore(items[1]); err != nil || to != at("p/dir") || read("p/dir/sub/f") != "旧" {
			t.Fatalf("%s %v", to, err)
		}
		_ = os.WriteFile(at("link"), []byte("新"), 0o644)
		if to, err := tr.Restore(items[0]); err != nil || to != at("link - 副本") || read("link") != "新" {
			t.Fatalf("%s %v", to, err)
		}
		if _, err := tr.Restore(items[0]); err == nil {
			t.Fatal("恢复过的不能再恢复")
		}
		if ents, _ := os.ReadDir(dir); len(ents) != 0 {
			t.Fatalf("恢复后没收拾干净：%v", ents)
		}
		// 家目录和它的上级不能删；没有的要报错
		for _, p := range []string{"", "~", home + "/", filepath.Dir(home), "/", "/mnt/c", at("nope")} {
			if _, err := tr.Put([]string{p}); err == nil {
				t.Fatalf("不该删：%q", p)
			}
		}
	}
}

func TestTrashClean(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	old, recent := now.Add(-31*24*time.Hour).Format(trashStamp)+"-1", now.Add(-29*24*time.Hour).Format(trashStamp)+"-2"
	for _, n := range []string{old, recent, "别人的"} {
		_ = os.MkdirAll(filepath.Join(dir, n, "x"), 0o755)
	}
	Trash{"/home/x", dir}.Clean(now)
	ents, _ := os.ReadDir(dir)
	if len(ents) != 2 || ents[0].Name() != recent {
		t.Fatalf("该留下 %s 和不认识的：%v", recent, ents)
	}
}

func TestBridgeTrashProtocol(t *testing.T) {
	home := t.TempDir()
	h := startTestBridge(t, home, 0)
	defer h.close()
	f := filepath.Join(home, "f")
	_ = os.WriteFile(f, nil, 0o644)
	r := h.call("trash", map[string]any{"srcs": []string{f}})
	var items []trashed
	if err := json.Unmarshal(r.Result, &items); err != nil || len(items) != 1 {
		t.Fatalf("%s %s", r.Result, r.Error)
	}
	if filepath.Dir(filepath.Dir(items[0].Trash)) != filepath.Join(home, ".cache/deck/trash") {
		t.Fatalf("放错地方了：%s", items[0].Trash)
	}
	r = h.call("restore", map[string]any{"path": f, "trash": items[0].Trash})
	if _, err := os.Stat(f); err != nil || string(r.Result) != `"`+f+`"` {
		t.Fatalf("%s %s", r.Result, r.Error)
	}
}
