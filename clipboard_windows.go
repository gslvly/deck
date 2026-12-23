package main

import (
	"errors"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

var (
	registerClipboardFormat    = windows.NewLazySystemDLL("user32.dll").NewProc("RegisterClipboardFormatW")
	getClipboardSequenceNumber = windows.NewLazySystemDLL("user32.dll").NewProc("GetClipboardSequenceNumber")
)

// winClipboard 是系统剪贴板里的文件列表（CF_HDROP），和资源管理器里 Ctrl+C / Ctrl+V 用的是同一种。
type winClipboard struct{}

func (winClipboard) SetFiles(paths []string) error {
	return withClipboard(func() error {
		if !w32.EmptyClipboard() {
			return errors.New("清空剪贴板失败")
		}
		if err := putClipboard(w32.CF_HDROP, dropFiles(paths)); err != nil {
			return err
		}
		// 告诉粘贴的程序这是复制，不是剪切
		name, _ := windows.UTF16PtrFromString("Preferred DropEffect")
		format, _, _ := registerClipboardFormat.Call(uintptr(unsafe.Pointer(name)))
		return putClipboard(uint(format), []byte{1, 0, 0, 0}) // DROPEFFECT_COPY
	})
}

func (winClipboard) Files() (files []string, err error) {
	if !w32.IsClipboardFormatAvailable(w32.CF_HDROP) {
		return nil, nil
	}
	err = withClipboard(func() error {
		drop := w32.HDROP(w32.GetClipboardData(w32.CF_HDROP))
		if drop == 0 {
			return errors.New("读不出剪贴板里的文件")
		}
		_, n := w32.DragQueryFile(drop, 0xFFFFFFFF)
		for i := range n {
			name, _ := w32.DragQueryFile(drop, i)
			files = append(files, name)
		}
		return nil
	})
	return files, err
}

func (winClipboard) Serial() int {
	n, _, _ := getClipboardSequenceNumber.Call()
	return int(n)
}

// withClipboard 打开剪贴板做一件事。别的程序可能正占着，等一会儿；开和关必须在同一个线程。
func withClipboard(fn func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for end := time.Now().Add(time.Second); !w32.OpenClipboard(0); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			return errors.New("剪贴板正被别的程序占用，稍后再试")
		}
	}
	defer w32.CloseClipboard()
	return fn()
}

func putClipboard(format uint, data []byte) error {
	const moveable = 0x0002
	h := w32.GlobalAlloc(moveable, uint32(len(data)))
	copy(unsafe.Slice((*byte)(w32.GlobalLock(h)), len(data)), data)
	w32.GlobalUnlock(h)
	if w32.SetClipboardData(format, w32.HANDLE(h)) == 0 {
		w32.GlobalFree(h) // 成功后归系统管，失败了要自己放掉
		return errors.New("写剪贴板失败")
	}
	return nil
}

// dropFiles 拼出 DROPFILES：20 字节的头，后面是 UTF-16 路径，每个以 0 结尾，最后再加一个 0。
func dropFiles(paths []string) []byte {
	data := make([]byte, 20)
	data[0] = 20 // pFiles：路径从哪里开始
	data[16] = 1 // fWide：路径是 UTF-16
	for _, u := range utf16.Encode([]rune(strings.Join(paths, "\x00") + "\x00\x00")) {
		data = append(data, byte(u), byte(u>>8))
	}
	return data
}
