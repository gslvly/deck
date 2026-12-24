package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// newRepo 建一个仓库，files 里以 / 结尾的是文件夹。不受这台机器上 git 设置的影响。
func newRepo(t *testing.T, rules string, files ...string) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	put(t, filepath.Join(dir, ignoreFile), rules)
	for _, f := range files {
		p := filepath.Join(dir, f)
		if f[len(f)-1] == '/' {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		put(t, p, "")
	}
	return dir
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

func wantIgnored(t *testing.T, dir string, want ...string) {
	t.Helper()
	res, err := listDir(dir, dir, true)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, e := range res.Entries {
		if e.Ignored {
			got = append(got, e.Name)
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s 里被忽略的是 %q，应该是 %q", dir, got, want)
	}
}

func TestIgnored(t *testing.T) {
	odd := []string{":x.log", "-n.log", "换\n行.log", "中 文.log", `"q".log`}
	dir := newRepo(t, "*.log\nbuild/\n.cache\n!keep.log\n",
		append(odd, "a.txt", ".env", "keep.log", "kept.log", ".cache/x", "build/in/x.txt", "sub/build", "sub/b.log", "sub/own.tmp")...)
	put(t, filepath.Join(dir, "sub", ignoreFile), "*.tmp\n!b.log\n")
	runGit(t, dir, "add", "-f", "kept.log")

	wantIgnored(t, dir, append(odd, ".cache", "build")...) // 已经提交的 kept.log 不算
	wantIgnored(t, filepath.Join(dir, "sub"), "own.tmp")   // build/ 只管文件夹；下一级的规则盖过上一级
	wantIgnored(t, filepath.Join(dir, "build"), "in")      // 被忽略的文件夹里面也都算
	wantIgnored(t, filepath.Join(dir, ".git"))

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(filepath.Join(dir, "sub"), link); err != nil {
		t.Fatal(err)
	}
	wantIgnored(t, link, "own.tmp")
}

func TestIgnoredWithoutRepoOrGit(t *testing.T) {
	plain := t.TempDir()
	put(t, filepath.Join(plain, ignoreFile), "*\n")
	wantIgnored(t, plain)

	dir := newRepo(t, "*.log\n", "a.log")
	t.Setenv("PATH", t.TempDir())
	wantIgnored(t, dir)
}

// 改了 .gitignore，下面展开着的目录也要重新读，旁边的不用
func TestWatchIgnoreFile(t *testing.T) {
	dir := t.TempDir()
	sub, beside := filepath.Join(dir, "a", "b"), dir+"-beside"
	for _, d := range []string{sub, beside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	defer os.RemoveAll(beside)
	told := make(chan string, 9)
	w, err := newDirWatcher(20*time.Millisecond, func(p string) { told <- p })
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	for _, d := range []string{dir, sub, beside} {
		if !w.Watch(d) {
			t.Fatal("盯不上", d)
		}
	}
	put(t, filepath.Join(dir, ignoreFile), "*.log\n")
	got := map[string]bool{}
	for len(got) < 2 {
		select {
		case p := <-told:
			got[p] = true
		case <-time.After(3 * time.Second):
			t.Fatalf("只通知了 %v", got)
		}
	}
	if !got[dir] || !got[sub] {
		t.Errorf("通知了 %v", got)
	}
}
