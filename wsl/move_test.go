package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMoveInto(t *testing.T) {
	home := t.TempDir()
	at := func(p string) string { return filepath.Join(home, p) }
	for _, d := range []string{"a/里面", "b", "空"} {
		if err := os.MkdirAll(at(d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range map[string]string{"a/f 1.txt": "一", "b/重名": "旧的", "a/重名": "新的", "a/里面/x": "深处"} {
		if err := os.WriteFile(at(name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, to := range map[string]string{"a/链接": "里面", "到b": "b"} {
		if err := os.Symlink(to, at(name)); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string { b, _ := os.ReadFile(at(name)); return string(b) }

	for _, c := range []struct {
		srcs []string
		dir  string
		want string
	}{
		{[]string{"a/f 1.txt", "a/重名"}, "b", "已经有 重名"},
		{[]string{"a/f 1.txt", "a/没有"}, "b", "已经不在了"},
		{[]string{"a"}, "a/里面", "它自己里面"},
		{[]string{"a"}, "a", "它自己里面"},
		{[]string{"a/f 1.txt"}, "a", "已经在这个文件夹里"},
		{[]string{"b/重名"}, "到b", "已经在这个文件夹里"},
		{[]string{"a/f 1.txt"}, "b/重名", "不是文件夹"},
		{[]string{""}, "b", "不能移动"},
	} {
		var srcs []string
		for _, s := range c.srcs {
			srcs = append(srcs, at(s))
		}
		if _, err := moveInto(home, srcs, at(c.dir)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v → %s：%v", c.srcs, c.dir, err)
		}
	}
	if read("a/f 1.txt") != "一" || read("a/重名") != "新的" || read("b/重名") != "旧的" {
		t.Fatal("有一个不行，就一个也不该动")
	}

	res, err := moveInto(home, []string{at("a/f 1.txt"), at("a/链接")}, "~/到b")
	if err != nil || len(res.Paths) != 2 || read("b/f 1.txt") != "一" {
		t.Fatal(res, err)
	}
	if to, _ := os.Readlink(at("b/链接")); to != "里面" || read("a/里面/x") != "深处" {
		t.Fatal("链接该只移它自己", to)
	}
	if st, _ := os.Stat(at("b/f 1.txt")); st.Mode().Perm() != 0o755 {
		t.Fatal("权限变了", st.Mode())
	}
	if _, err := moveInto(home, []string{at("a")}, at("空")); err != nil || read("空/a/里面/x") != "深处" {
		t.Fatal(err)
	}
}

func TestBridgeMoveProtocol(t *testing.T) {
	home := t.TempDir()
	h := startTestBridge(t, home, 0)
	defer h.close()
	_ = os.Mkdir(filepath.Join(home, "to"), 0o755)
	_ = os.WriteFile(filepath.Join(home, "f"), []byte("x"), 0o644)
	args := map[string]any{"path": "~/to", "srcs": []string{filepath.Join(home, "f")}}
	if r := h.call("move", args); r.Error != "" || string(r.Result) != `{"paths":["`+home+`/to/f"]}` {
		t.Fatalf("%s %s", r.Result, r.Error)
	}
	if r := h.call("move", args); !strings.Contains(r.Error, "已经不在了") {
		t.Fatal(r.Error)
	}
}
