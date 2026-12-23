package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestForClipboard(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	at := func(p string) string { return filepath.Join(home, p) }
	tr := Trash{home, at("trash")}
	_ = os.MkdirAll(at("db/7.8"), 0o755)
	_ = os.MkdirAll(at("deploy"), 0o755)
	_ = os.WriteFile(at("db/7.8/table.sql"), []byte("内容"), 0o644)
	_ = os.Symlink("../db/7.8/table.sql", at("deploy/生产库.sql"))
	_ = os.Symlink("生产库.sql", at("deploy/两层.sql"))
	_ = os.Symlink("../db/7.8/table.sql", at("deploy/table.sql"))
	_ = os.Symlink("db", at("夹"))
	_ = os.Symlink("没有", at("断的"))

	// 不用改名的直接给原始文件，中间经过的文件夹是链接也一样
	for p, want := range map[string]string{
		"db/7.8/table.sql": "db/7.8/table.sql", "deploy/table.sql": "db/7.8/table.sql", "夹/7.8/table.sql": "db/7.8/table.sql", "夹": "db",
	} {
		if got, err := tr.ForClipboard(at(p)); err != nil || got != at(want) {
			t.Errorf("%s：%s %v", p, got, err)
		}
	}
	if _, err := os.Stat(at("trash")); err == nil {
		t.Error("不用备的也备了")
	}
	// 名字不同的备一份，叫链接的名字，是真文件
	for _, name := range []string{"生产库.sql", "两层.sql"} {
		got, err := tr.ForClipboard(at("deploy/" + name))
		if err != nil || filepath.Base(got) != name {
			t.Fatalf("%s %v", got, err)
		}
		if st, err := os.Lstat(got); err != nil || !st.Mode().IsRegular() {
			t.Fatalf("不是真文件：%v %v", st, err)
		}
		if b, _ := os.ReadFile(got); string(b) != "内容" {
			t.Fatalf("内容不对：%q", b)
		}
	}
	for _, p := range []string{"断的", "nope"} {
		if _, err := tr.ForClipboard(at(p)); err == nil {
			t.Errorf("%s 应该报错", p)
		}
	}
	// 备的过一天就清，删掉的照旧留着
	kept := at("trash/" + time.Now().Format(trashStamp) + "-1")
	_ = os.MkdirAll(kept, 0o700)
	tr.Clean(time.Now().Add(23 * time.Hour))
	if ents, _ := os.ReadDir(at("trash")); len(ents) != 3 {
		t.Fatalf("清早了：%v", ents)
	}
	tr.Clean(time.Now().Add(25 * time.Hour))
	if ents, _ := os.ReadDir(at("trash")); len(ents) != 1 || ents[0].Name() != filepath.Base(kept) {
		t.Fatalf("清得不对：%v", ents)
	}
}
