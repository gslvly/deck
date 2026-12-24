package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// here 冒充服务器：要在那头运行的交给本机的 shell，家目录换成 home。
type here struct{ home string }

func (h here) command(line string) *exec.Cmd {
	c := exec.Command("/bin/sh", "-c", line)
	c.Env = append(os.Environ(), "HOME="+h.home, "SHELL=/bin/sh")
	return c
}

func (h here) Start(script string, said io.Writer) (*Proc, error) {
	return startCmd(h.command(inShell(script)), said)
}

// broken 是连上就断。
type broken struct{}

func (broken) Start(_ string, said io.Writer) (*Proc, error) {
	return startCmd(exec.Command("sh", "-c", "echo 断了 >&2; exit 255"), said)
}

func TestSSHCommand(t *testing.T) {
	cmd := SSH{Host: "me@h"}.command(`echo 'a b' "$HOME"`)
	args := cmd.Args
	if n := len(args); args[n-3] != "--" || args[n-2] != "me@h" {
		t.Fatalf("主机名前面要有 --，不然 - 开头的会被当成选项：%q", args)
	}
	out, err := here{"/家"}.command(args[len(args)-1]).Output()
	if err != nil || string(out) != "a b /家\n" {
		t.Fatalf("%q %v", out, err)
	}
}

// 缺 deck 时先说缺哪种，装上之后就能起来；别的同名程序不覆盖。
func TestBundleInstall(t *testing.T) {
	const deck = "#!/bin/sh\n# Claude Code\necho \"$@\"\n"
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	_, _ = w.Write([]byte(deck))
	_ = w.Close()
	b := NewBundle(fstest.MapFS{"remote/deck-linux-amd64.gz": {Data: z.Bytes()}})
	if len(b.sum()) != 1 {
		t.Fatal("没带的架构不该有")
	}
	home := t.TempDir()
	bin := filepath.Join(home, "bin") // 冒充一台 Linux
	write := func(name, text string) {
		t.Helper()
		_ = os.MkdirAll(filepath.Dir(name), 0o755)
		if err := os.WriteFile(name, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(bin, "uname"), "#!/bin/sh\n[ \"$1\" = -m ] && echo x86_64 || echo Linux x86_64\n")
	write(filepath.Join(bin, "sha256sum"), "#!/bin/sh\nshasum -a 256 \"$@\"\n")
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	s, path := here{home}, ""
	connect := func() string {
		out, _ := output(s, connectScript(path, b), nil)
		return out
	}
	install := func() error {
		_, err := output(s, installScript, bytes.NewReader(z.Bytes()))
		return err
	}
	const need = "\x02{\"t\":\"need\",\"arch\":\"x86_64\"}\n"
	if got := connect(); got != need {
		t.Fatalf("%q", got)
	}
	if err := install(); err != nil {
		t.Fatal(err)
	}
	if got := connect(); got != "bridge --keep\n" {
		t.Fatalf("%q", got)
	}
	installed := filepath.Join(home, ".local/bin/deck")
	write(installed, "#!/bin/sh\n# 旧的\necho Claude Code\n")
	if got := connect(); got != need {
		t.Fatalf("旧的应该换掉：%q", got)
	}
	if err := install(); err != nil || connect() != "bridge --keep\n" {
		t.Fatal("没换成新的", err)
	}
	write(installed, "#!/bin/sh\necho 别的\n")
	if err := install(); err == nil || !strings.Contains(err.Error(), "别的程序") {
		t.Fatal("盖掉了别的程序", err)
	}
	if left, _ := filepath.Glob(installed + ".new*"); len(left) != 0 {
		t.Fatal("留下了临时文件", left)
	}
	path = "~/my deck"
	write(filepath.Join(home, "my deck"), deck)
	if got := connect(); got != "bridge --keep\n" {
		t.Fatalf("指定的 deck：%q", got)
	}
}

func TestSSHHosts(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".ssh")
	_ = os.MkdirAll(filepath.Join(dir, "conf.d"), 0o700)
	_ = os.WriteFile(filepath.Join(dir, "config"), []byte("Include conf.d/*\nInclude config\nHost a b *.x !c # 说明\n  HostName 1.2.3.4\nhost=d\nHost a\nHost *\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "conf.d/one"), []byte("Host \"z\"\r\n"), 0o600)
	if got := sshHosts(home); !reflect.DeepEqual(got, []string{"z", "a", "b", "d"}) {
		t.Fatal(got)
	}
	if got := sshHosts(t.TempDir()); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestInstanceNames(t *testing.T) {
	if settingsName("") != "settings.json" || settingsName("ssh://me@h:22") != "settings-ssh-ssh%3A%2F%2Fme%40h%3A22.json" {
		t.Fatal(settingsName("ssh://me@h:22"))
	}
	o, err := parseOptions([]string{"--ssh", "h"})
	if err != nil || o.SSH != "h" {
		t.Fatal(o, err)
	}
	if o, err = o.withConfig("/没有"); err != nil || o.Bridge != "" {
		t.Fatal("连 SSH 不用 config.json", err)
	}
	if got := o.startCommand("D"); got != `"D" "--ssh" "h" "--hidden"` {
		t.Fatal(got)
	}
}

func TestRedial(t *testing.T) {
	dialed := make(chan struct{}, 9)
	r := &Redial{dial: func() { dialed <- struct{}{} }}
	for range 9 {
		r.Later()
	}
	if r.wait != redialMax {
		t.Fatal("最多等 30 秒", r.wait)
	}
	r.Reset()
	r.Later()
	if r.wait != time.Second {
		t.Fatal("连上后该从头算", r.wait)
	}
	select {
	case <-dialed:
	case <-time.After(3 * time.Second):
		t.Fatal("没有重连")
	}
}

func TestHopeless(t *testing.T) {
	for reason, want := range map[string]bool{
		"me@h: Permission denied (publickey).":                              true,
		"Host key verification failed.":                                     true,
		"no such identity: /x: No such file or directory\nConnection reset": false,
		"ssh: connect to host h port 22: Operation timed out":               false,
		"ssh: Could not resolve hostname h: nodename nor servname provided": false,
		"": false,
	} {
		if hopeless(reason) != want {
			t.Errorf("%q 应为 %v", reason, want)
		}
	}
}

func TestPackUnpack(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	_ = os.MkdirAll(filepath.Join(src, "夹/空"), 0o755)
	_ = os.WriteFile(filepath.Join(src, "夹/a.sh"), []byte("hi"), 0o755)
	_ = os.WriteFile(filepath.Join(src, "b"), []byte("bb"), 0o600)
	_ = os.Symlink("a.sh", filepath.Join(src, "夹/链"))
	_ = os.Symlink("b", filepath.Join(src, "到b"))
	var buf bytes.Buffer
	if err := pack(&buf, []string{filepath.Join(src, "夹"), filepath.Join(src, "到b")}); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	if err := unpack(bytes.NewReader(raw), dst, 100); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dst, "1/到b")); err != nil || string(b) != "bb" {
		t.Fatal("选中的链接要传内容", err)
	}
	if to, err := os.Readlink(filepath.Join(dst, "0/夹/链")); err != nil || to != "a.sh" {
		t.Fatal("里面的链接照样是链接", to, err)
	}
	if st, err := os.Stat(filepath.Join(dst, "0/夹/a.sh")); err != nil || st.Mode().Perm() != 0o755 {
		t.Fatal(st, err)
	}
	if st, err := os.Stat(filepath.Join(dst, "0/夹/空")); err != nil || !st.IsDir() {
		t.Fatal("空文件夹丢了", err)
	}
	if err := unpack(bytes.NewReader(raw), t.TempDir(), 3); err != errTooBig {
		t.Fatal("超过上限该停下", err)
	}
}
