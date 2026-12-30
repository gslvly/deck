package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func writeText(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRepos(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	api := filepath.Join(home, "shop/api")
	writeText(t, api+"/.git/HEAD", "")
	writeText(t, api+"/README.md", "<img src=x>\n\n# 接口\n\n商店的后端，Go 写的。\n\n## 安装\n")
	writeText(t, api+"/.claude/skills/deploy/SKILL.md", "---\nname: deploy\ndescription: \"发到测试环境\"\n---\n")
	writeText(t, api+"/node_modules/x/.git/HEAD", "")
	writeText(t, home+"/shop/docs/a.md", "")
	writeText(t, home+"/blog/a", "")
	writeText(t, home+"/old/my-blog/a", "")

	r, err := lookInto(home + "/shop")
	if err != nil || len(r.Repos) != 1 || r.Repos[0].Path != api || r.Repos[0].About != "接口 商店的后端，Go 写的。" || len(r.Dirs) != 1 || r.Dirs[0] != "docs" {
		t.Fatalf("%+v %v", r, err)
	}
	if s := r.Repos[0].Skills; len(s) != 1 || s[0] != (skillInfo{"deploy", "发到测试环境"}) {
		t.Fatalf("%+v", s)
	}
	writeText(t, api+"/src/a", "")
	if r, err := repoOf(api + "/src"); err != nil || !r.Git || r.Root != api {
		t.Fatalf("%+v %v", r, err)
	}
	if r, err := repoOf(home + "/blog"); err != nil || r.Git || r.Root != home+"/blog" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := repoOf(home + "/没有"); err == nil {
		t.Fatal("没有的文件夹应该报错")
	}
	if got := findDirs(home, "Blog", nil); len(got) != 1 || got[0] != home+"/blog" {
		t.Fatalf("有一字不差的就只给它：%v", got)
	}
	if got := findDirs(home, "log", []string{home + "/shop"}); len(got) != 2 {
		t.Fatalf("%v", got)
	}
}

func TestWorktree(t *testing.T) {
	root := filepath.Join(t.TempDir(), "api")
	if out, err := exec.Command("sh", "-c", `git init -q "$1" && git -C "$1" -c user.name=a -c user.email=a@a commit -q --allow-empty -m a`, "sh", root).CombinedOutput(); err != nil {
		t.Fatalf("%s %v", out, err)
	}
	dir, err := addWorktree(root, "deck/1")
	if err != nil || dir != root+".deck-1" || !isRepo(dir) {
		t.Fatalf("%q %v", dir, err)
	}
	if _, err := addWorktree(root, "deck/1"); err == nil {
		t.Fatal("重名应该报错")
	}
	if _, err := addWorktree(t.TempDir(), "deck/2"); err == nil {
		t.Fatal("不是仓库应该报错")
	}
}
