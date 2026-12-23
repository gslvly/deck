package main

import (
	"strings"
	"testing"
)

func TestToWSLPath(t *testing.T) {
	for in, want := range map[string]string{
		`\\wsl.localhost\Ubuntu\home\edy\deck`: "/home/edy/deck",
		`\\wsl$\ubuntu\home\`:                  "/home",
		`\\wsl.localhost\Ubuntu`:               "/",
		`\\wsl.localhost\Debian\home`:          "",
		`\\nas\share`:                          "",
		`C:\Users\a b`:                         "/mnt/c/Users/a b",
		`D:\`:                                  "/mnt/d",
		`"/home/edy"`:                          "/home/edy",
		`foo`:                                  "",
	} {
		if got := toWSLPath(in, "Ubuntu"); got != want {
			t.Errorf("%s: got %q want %q", in, got, want)
		}
	}
}

func TestToWindowsPath(t *testing.T) {
	for in, want := range map[string]string{
		"/home/edy/a b": `\\wsl.localhost\Ubuntu\home\edy\a b`,
		"/mnt/c/Users":  `C:\Users`,
		"/mnt/d":        `D:\`,
		"/mnt/wsl/x":    `\\wsl.localhost\Ubuntu\mnt\wsl\x`,
	} {
		got := toWindowsPath(in, "Ubuntu")
		if got != want {
			t.Errorf("%s: got %q want %q", in, got, want)
		}
		if back := toWSLPath(got, "Ubuntu"); back != in {
			t.Errorf("%s 转回来成了 %s", in, back)
		}
	}
}

func TestRevealCommand(t *testing.T) {
	if got := revealCommand(`C:\a, b`, true); got != `explorer.exe "C:\a, b"` {
		t.Error(got)
	}
	if got := revealCommand(`C:\a, b.txt`, false); got != `explorer.exe /select,"C:\a, b.txt"` {
		t.Error(got)
	}
}

func TestFolderToOpen(t *testing.T) {
	for in, want := range map[string]string{
		`D:"`:         "/mnt/d", // 盘的根目录：命令里的 "D:\\" 被当成转义的引号
		`\\nas\share`: `\\nas\share`,
		``:            "",
		`C:\中文 目录\-x`: "/mnt/c/中文 目录/-x",
	} {
		if got := folderToOpen(in, "Ubuntu"); got != want {
			t.Errorf("%s: got %q want %q", in, got, want)
		}
	}
}

func TestReadFrames(t *testing.T) {
	var got []string
	readFrames(strings.NewReader("banner\n\x02{\"a\":1}\nnoise\x02{\"b\":2}\r\n\x02{\"c\":3}"), func(b []byte) { got = append(got, string(b)) })
	if s := strings.Join(got, "|"); s != `{"a":1}|{"b":2}|{"c":3}` {
		t.Fatal(s)
	}
}
