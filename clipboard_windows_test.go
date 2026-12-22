package main

import (
	"slices"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// 剪贴板跟着窗口站走：换到自己新建的窗口站里测，碰不到用户的剪贴板。
func TestWinClipboard(t *testing.T) {
	user32 := windows.NewLazySystemDLL("user32.dll")
	const all = 0x37F // WINSTA_ALL_ACCESS
	station, _, err := user32.NewProc("CreateWindowStationW").Call(0, 0, all, 0)
	if station == 0 {
		t.Fatal(err)
	}
	if ok, _, err := user32.NewProc("SetProcessWindowStation").Call(station); ok == 0 {
		t.Fatal(err)
	}
	var clip winClipboard
	if files, err := clip.Files(); err != nil || len(files) != 0 {
		t.Fatalf("新窗口站的剪贴板应该是空的：%v %v", files, err)
	}
	want := []string{`\\wsl.localhost\Ubuntu\home\edy\带 空格`, `C:\a😀.txt`}
	if err := clip.SetFiles(want); err != nil {
		t.Fatal(err)
	}
	if files, err := clip.Files(); err != nil || !slices.Equal(files, want) {
		t.Fatalf("%q %v", files, err)
	}
	if err := w32.SetClipboardText("只有文字"); err != nil {
		t.Fatal(err)
	}
	if files, err := clip.Files(); err != nil || len(files) != 0 {
		t.Fatalf("只有文字时不该有文件：%v %v", files, err)
	}
}
