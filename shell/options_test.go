package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"deckweb/shell/prefs"
)

// 写进注册表的命令，启动后要能原样解析回来。
func TestCommands(t *testing.T) {
	const exe = `C:\Program Files\DeckWeb\DeckWeb.exe`
	o := Options{Distro: "Ubuntu 24", Bridge: "/home/a b/deck"}
	parse := func(command string) Options {
		var args []string
		for _, m := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(command, -1) {
			args = append(args, m[1])
		}
		if args[0] != exe {
			t.Fatalf("程序不对：%s", command)
		}
		got, err := parseOptions(args[1:])
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	want := o
	want.Folder = "%V"
	if got := parse(o.openCommand(exe)); got != want {
		t.Errorf("右键：got %+v want %+v", got, want)
	}
	want = o
	want.Hidden = true
	if got := parse(o.startCommand(exe)); got != want {
		t.Errorf("自启：got %+v want %+v", got, want)
	}
}

func TestWithConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if _, err := (Options{}).withConfig(path); err == nil {
		t.Error("没有配置应该报错")
	}
	if o, err := (Options{Distro: "D", Bridge: "/b"}).withConfig(path); err != nil || o.Distro != "D" {
		t.Errorf("命令行都给了就不用配置：%+v %v", o, err)
	}
	if err := os.WriteFile(path, []byte(`{"distro":"Ubuntu","user":"me","bridge":"/bin/deck","cwd":"/x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if o, err := (Options{Bridge: "/b"}).withConfig(path); err != nil || o.Distro != "Ubuntu" || o.Bridge != "/b" {
		t.Errorf("got %+v %v", o, err)
	}
}

func TestOpenFlag(t *testing.T) {
	if o, err := parseOptions([]string{"--open=%2Fhome%2Fme%2F%E4%B8%AD%20a"}); err != nil || o.Folder != "/home/me/中 a" {
		t.Errorf("got %+v %v", o, err)
	}
}

func TestInstanceNames(t *testing.T) {
	if prefs.FileName("") != "settings.json" || prefs.FileName("ssh://me@h:22") != "settings-ssh-ssh%3A%2F%2Fme%40h%3A22.json" {
		t.Fatal(prefs.FileName("ssh://me@h:22"))
	}
	o, err := parseOptions([]string{"--ssh", "h"})
	if err != nil || o.SSH != "h" {
		t.Fatal(o, err)
	}
	if got := o.startCommand("D"); got != `"D" "--hidden"` {
		t.Fatal("连着哪些设置里记着，自启不用带", got)
	}
}
