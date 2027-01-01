package system

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>
#include "native_darwin.h"
*/
import "C"

// FullscreenRunning 报告现在是不是有程序在全屏。
func FullscreenRunning() bool {
	return application.InvokeSyncWithResult(func() bool { return bool(C.deckFullscreen()) })
}

func ErrorBox(title, text string) { alert(title, text, false) }

func ConfirmBox(title, text string) bool { return alert(title, text, true) }

// alert 弹一个系统的提示框，要在主线程里调用。
func alert(title, text string, confirm bool) bool {
	t, m := C.CString(title), C.CString(text)
	defer C.free(unsafe.Pointer(t))
	defer C.free(unsafe.Pointer(m))
	return bool(C.deckAlert(t, m, C.bool(confirm)))
}

// Clipboard 是系统剪贴板里的文件，和访达里 ⌘C / ⌘V 用的是同一种。
type Clipboard struct{}

func (Clipboard) SetFiles(paths []string) error {
	all := strings.Join(paths, "\x00")
	data := C.CString(all)
	defer C.free(unsafe.Pointer(data))
	if !application.InvokeSyncWithResult(func() bool { return bool(C.deckSetFiles(data, C.int(len(all)))) }) {
		return errors.New("写剪贴板失败")
	}
	return nil
}

func (Clipboard) Files() ([]string, error) {
	all := application.InvokeSyncWithResult(func() string {
		var n C.int
		data := C.deckFiles(&n)
		defer C.deckFree(data)
		return C.GoStringN(data, n)
	})
	if all == "" {
		return nil, nil
	}
	return strings.Split(all, "\x00"), nil
}

func (Clipboard) Serial() int {
	return application.InvokeSyncWithResult(func() int { return int(C.deckPasteboardSerial()) })
}

// Reveal 在访达中打开：文件夹是进到里面，文件是打开它所在的文件夹并选中它。
func Reveal(path string, folder bool) error {
	if _, err := os.Lstat(path); err != nil {
		return errors.New("在访达中打不开 " + path + "：可能已经删掉")
	}
	args := []string{"-R", path}
	if folder {
		args = []string{"-a", "Finder", path} // 直接 open 的话，.app 这样的文件夹会运行起来
	}
	return exec.Command("/usr/bin/open", args...).Run()
}
