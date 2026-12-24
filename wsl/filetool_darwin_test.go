package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// 没装 Homebrew 的机器上也要能用；「下载」那样带「不许删除」的文件夹，副本要删得掉。
func TestFileToolsAreSystemOnes(t *testing.T) {
	t.Setenv("PATH", "")
	home := t.TempDir()
	at := func(p string) string { return filepath.Join(home, p) }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(at("下载/sub"), 0o755))
	must(os.Mkdir(at("to"), 0o755))
	must(os.WriteFile(at("下载/sub/f"), []byte("x"), 0o640))
	must(os.Symlink("没有", at("下载/sub/link")))
	must(os.Symlink(at("下载"), at("alias")))
	old := time.Unix(1_600_000_000, 123_456_789)
	for _, p := range []string{"下载/sub/f", "下载/sub", "下载"} {
		must(os.Chtimes(at(p), old, old))
	}
	defer func() { // 不解开的话，测试的临时目录删不掉
		_ = exec.Command("/usr/bin/chflags", "nouchg", at("下载/sub/f")).Run()
		_ = exec.Command("/bin/chmod", "-N", at("下载")).Run()
	}()
	must(exec.Command("/bin/chmod", "+a", "everyone deny delete", at("下载")).Run())
	must(exec.Command("/usr/bin/chflags", "uchg", at("下载/sub/f")).Run())

	res, err := copyInto(home, []string{at("下载"), at("alias")}, at("to"))
	must(err)
	for _, p := range []string{"to/下载", "to/下载/sub", "to/下载/sub/f", "to/alias", "to/alias/sub/f"} {
		st, err := os.Lstat(at(p))
		must(err)
		if !st.ModTime().Equal(old) {
			t.Errorf("%s 的修改时间没保留：%v", p, st.ModTime())
		}
	}
	if l, _ := os.Readlink(at("to/下载/sub/link")); l != "没有" {
		t.Errorf("断掉的链接应该原样复制：%q", l)
	}

	tr := Trash{home, at("trash")}
	items, err := tr.Put(res.Paths)
	must(err)
	to, err := tr.Restore(items[0])
	must(err)
	if b, _ := os.ReadFile(filepath.Join(to, "sub/f")); string(b) != "x" {
		t.Errorf("恢复出来的不对：%q", b)
	}
	// 出错时只说原因，不带命令名
	if err := move(at("nope"), at("x")); err == nil || err.Error()[:7] != "rename " {
		t.Errorf("错误信息不对：%v", err)
	}
}
