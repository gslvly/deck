package main

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"deckweb/shell/proc"
	"deckweb/shell/testkit"
)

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
	s := testkit.Here(home)
	connect := func() string {
		out, _ := proc.Output(s, connectScript(b, false), nil)
		return out
	}
	install := func() error {
		_, err := proc.Output(s, installScript, bytes.NewReader(z.Bytes()))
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
	if got, _ := proc.Output(s, connectScript(b, true), nil); got != "bridge --keep --upgrade\n" {
		t.Fatalf("点了升级：%q", got)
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
}
