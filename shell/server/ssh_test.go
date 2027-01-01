package server

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"deckweb/shell/testkit"
)

func TestSSHCommand(t *testing.T) {
	cmd := SSH{Host: "me@h"}.command(`echo 'a b' "$HOME"`)
	args := cmd.Args
	if n := len(args); args[n-3] != "--" || args[n-2] != "me@h" {
		t.Fatalf("主机名前面要有 --，不然 - 开头的会被当成选项：%q", args)
	}
	out, err := testkit.Here("/家").Command(args[len(args)-1]).Output()
	if err != nil || string(out) != "a b /家\n" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestSSHHosts(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".ssh")
	_ = os.MkdirAll(filepath.Join(dir, "conf.d"), 0o700)
	_ = os.WriteFile(filepath.Join(dir, "config"), []byte("Include conf.d/*\nInclude config\nHost a b *.x !c # 说明\n  HostName 1.2.3.4\nhost=d\nHost a\nHost *\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "conf.d/one"), []byte("Host \"z\"\r\n"), 0o600)
	if got := Hosts(home); !reflect.DeepEqual(got, []string{"z", "a", "b", "d"}) {
		t.Fatal(got)
	}
	if got := Hosts(t.TempDir()); len(got) != 0 {
		t.Fatal(got)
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
		if Hopeless(reason) != want {
			t.Errorf("%q 应为 %v", reason, want)
		}
	}
}
