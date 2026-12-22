package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCopyInto(t *testing.T) {
	home := t.TempDir()
	at := func(p string) string { return filepath.Join(home, p) }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(at("src/sub/空 的"), 0o755))
	must(os.Mkdir(at("dst"), 0o755))
	must(os.WriteFile(at("src/sub/run.sh"), []byte("hi"), 0o750))
	must(os.Symlink("run.sh", at("src/sub/link")))
	must(os.Symlink(at("src"), at("alias")))
	must(os.WriteFile(at("-a.txt"), []byte("one"), 0o644))
	must(os.WriteFile(at(".env"), []byte("k=v"), 0o600))
	old := time.Unix(1_600_000_000, 0)
	must(os.Chtimes(at("-a.txt"), old, old))

	paste := func(dir string, srcs ...string) string {
		t.Helper()
		for i := range srcs {
			srcs[i] = at(srcs[i])
		}
		res, err := copyInto(home, srcs, at(dir))
		must(err)
		names := []string{}
		for _, p := range res.Paths {
			names = append(names, strings.TrimPrefix(p, at(dir)+"/"))
		}
		return strings.Join(names, "|")
	}
	if got := paste("dst", "-a.txt", ".env", "src"); got != "-a.txt|.env|src" {
		t.Fatal(got)
	}
	must(os.WriteFile(at("dst/-a.txt"), []byte("改过"), 0o644))
	if got := paste("dst", "-a.txt", ".env", "src"); got != "-a - 副本.txt|.env - 副本|src - 副本" {
		t.Fatal(got)
	}
	if got := paste("dst", "-a.txt"); got != "-a - 副本 (2).txt" {
		t.Fatal(got)
	}
	if b, _ := os.ReadFile(at("dst/-a.txt")); string(b) != "改过" {
		t.Fatalf("原来的被覆盖了：%s", b)
	}
	st, err := os.Stat(at("dst/-a - 副本.txt"))
	must(err)
	if !st.ModTime().Equal(old) {
		t.Fatalf("修改时间没保留：%v", st.ModTime())
	}
	st, err = os.Stat(at("dst/src/sub/run.sh"))
	must(err)
	if st.Mode().Perm() != 0o750 {
		t.Fatalf("权限变了：%v", st.Mode())
	}
	if l, _ := os.Readlink(at("dst/src/sub/link")); l != "run.sh" {
		t.Fatalf("里面的链接不对：%q", l)
	}
	if _, err := os.Stat(at("dst/src/sub/空 的")); err != nil {
		t.Fatal(err)
	}
	// 在原来的文件夹里粘贴 = 做一个副本
	if got := paste("src/sub", "src/sub/run.sh"); got != "run - 副本.sh" {
		t.Fatal(got)
	}
	// 复制的是链接时，得到它指向的内容
	paste("dst", "alias")
	if st, err := os.Lstat(at("dst/alias")); err != nil || !st.IsDir() {
		t.Fatalf("链接没有跟进去：%v %v", st, err)
	}
}

func TestCopyIntoRefuses(t *testing.T) {
	home := t.TempDir()
	at := func(p string) string { return filepath.Join(home, p) }
	_ = os.MkdirAll(at("a/in"), 0o755)
	_ = os.MkdirAll(at("ab"), 0o755)
	_ = os.WriteFile(at("f"), nil, 0o644)
	_ = os.Symlink(at("a/in"), at("alias"))
	for _, c := range []struct{ src, dir, want string }{
		{"a", "a", "它自己里面"},
		{"a", "a/in", "它自己里面"},
		{"a", "alias", "它自己里面"},
		{"nope", "a", "找不到"},
		{"ab", "f", "不是文件夹"},
	} {
		// 前面那个没问题的也不能先复制进去
		_, err := copyInto(home, []string{at("f"), at(c.src)}, at(c.dir))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s → %s：%v", c.src, c.dir, err)
		}
	}
	if ents, _ := os.ReadDir(at("a")); len(ents) != 1 {
		t.Errorf("拒绝了还留下东西：%v", ents)
	}
	if _, err := copyInto(home, []string{at("a")}, at("ab")); err != nil {
		t.Errorf("只是名字开头一样，不该拒绝：%v", err)
	}
}

func TestOnWindowsDisk(t *testing.T) {
	for p, want := range map[string]bool{"/mnt/c": true, "/mnt/d/x": true, "/mnt/wsl/x": false, "/mnt/": false, "/home/mnt/c": false} {
		if onWindowsDisk(p) != want {
			t.Errorf("%s 应该是 %v", p, want)
		}
	}
}

func TestBridgeCopyProtocol(t *testing.T) {
	home := t.TempDir()
	h := startTestBridge(t, home, 0)
	defer h.close()
	_ = os.Mkdir(filepath.Join(home, "to"), 0o755)
	_ = os.WriteFile(filepath.Join(home, "f"), []byte("x"), 0o644)
	args := map[string]any{"path": "~/to", "srcs": []string{filepath.Join(home, "f")}}
	if r := h.call("copy", args); r.Error != "" || string(r.Result) != `{"paths":["`+home+`/to/f"]}` {
		t.Fatalf("%s %s", r.Result, r.Error)
	}
	args["path"] = "~/nope"
	if r := h.call("copy", args); r.Error == "" {
		t.Fatal("目标不存在应该报错")
	}
}
