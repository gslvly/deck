package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

var (
	iidDropTarget = windows.GUID{Data1: 0x122, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	asFolderView  = windows.GUID{Data1: 0x3981e225, Data2: 0xf559, Data3: 0x11d3, Data4: [8]byte{0x8e, 0x3a, 0x00, 0xc0, 0x4f, 0x68, 0x37, 0xd5}} // BHID_SFUIObject
)

// inUIThread 占住一个线程，像界面线程那样初始化好。
func inUIThread(t *testing.T) {
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	ole := windows.NewLazySystemDLL("ole32.dll")
	if hr, _, _ := ole.NewProc("OleInitialize").Call(0); failed(hr) {
		t.Fatalf("%x", hr)
	}
	t.Cleanup(func() { _, _, _ = ole.NewProc("OleUninitialize").Call() })
}

// pump 处理消息，直到 ok。
func pump(t *testing.T, what string, ok func() bool) {
	t.Helper()
	var msg w32.MSG
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		for w32.PeekMessage(&msg, 0, 0, 0, w32.PM_REMOVE) {
			w32.DispatchMessage(&msg)
		}
		if time.Now().After(end) {
			t.Fatal("等不到：" + what)
		}
	}
}

// dropOn 冒充系统，把 file 拖到资源管理器的 dir 里：进入、经过、放下。不动鼠标。
// 拿到数据之后、放下之前运行 between。
func dropOn(t *testing.T, file, dir string, between func()) {
	t.Helper()
	data, err := shellHandler(file, &asDataObject, &iidDataObject)
	if err != nil {
		t.Fatal(err)
	}
	defer data.release()
	target, err := shellHandler(dir, &asFolderView, &iidDropTarget)
	if err != nil {
		t.Fatal(err)
	}
	defer target.release()
	const enter, over, drop, left, copyOnly = 3, 4, 6, 1, 1
	step := func(method int, args ...uintptr) {
		t.Helper()
		effect := new(uint32)
		*effect = copyOnly
		if hr := target.call(method, append(args, uintptr(unsafe.Pointer(effect)))...); failed(hr) || *effect != copyOnly {
			t.Fatalf("第 %d 个方法：%x，打算怎么收：%d", method, hr, *effect)
		}
	}
	step(enter, uintptr(unsafe.Pointer(data)), left, 0)
	between()
	step(over, left, 0)
	step(drop, uintptr(unsafe.Pointer(data)), 0, 0)
}

func TestDropOnExplorer(t *testing.T) {
	inUIThread(t)
	from, to := t.TempDir(), t.TempDir()
	file, folder := filepath.Join(from, "带 空格 😀.txt"), filepath.Join(from, "夹")
	writeAll := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(to, name)); return string(b) }
	// 先占位，拖到一半才换成真的
	writeAll(file, "")
	dropOn(t, file, to, func() {
		writeAll(file+".真的", "内容")
		if err := os.Rename(file+".真的", file); err != nil {
			t.Fatal(err)
		}
	})
	pump(t, "文件复制过去", func() bool { return read("带 空格 😀.txt") == "内容" })
	_ = os.Mkdir(folder, 0o755)
	dropOn(t, folder, to, func() {
		_ = os.MkdirAll(filepath.Join(from, "part", "里面"), 0o755)
		writeAll(filepath.Join(from, "part", "里面", "a"), "深处")
		_ = os.Remove(folder)
		if err := os.Rename(filepath.Join(from, "part"), folder); err != nil {
			t.Fatal(err)
		}
	})
	pump(t, "文件夹复制过去", func() bool { return read(`夹\里面\a`) == "深处" })
	if _, err := os.Stat(file); err != nil {
		t.Fatal("原来的不该动", err)
	}
}

// 真的走一遍系统的拖放。没有鼠标消息时系统不会来问，要推它一下；一问就取消，所以不会放到任何地方，也不动鼠标。
func TestShellDragAsks(t *testing.T) {
	inUIThread(t)
	file := filepath.Join(t.TempDir(), "a.txt")
	_ = os.WriteFile(file, nil, 0o644)
	thread, over := windows.GetCurrentThreadId(), make(chan struct{})
	go func() {
		for {
			select {
			case <-over:
				return
			case <-time.After(20 * time.Millisecond):
				nudgeDrag(thread, true)
			}
		}
	}()
	asked := 0
	dropped, err := shellDrag(0, file, func(_, _, _ bool) uintptr { asked++; return dragCancel })
	close(over)
	if err != nil || dropped || asked != 1 {
		t.Fatal(dropped, err, asked)
	}
	if _, err := shellDrag(0, file+"没有", nil); err == nil {
		t.Fatal("没有的文件该报错")
	}
}

// 松手以后等下载完：等的时候别的消息照常处理。
func TestWaitForDownload(t *testing.T) {
	inUIThread(t)
	done, handled := make(chan error), false
	p := newParcel("", func(context.Context) error { return <-done }, nil)
	p.Begin()
	timer := windows.NewCallback(func(_, _, _, _ uintptr) uintptr { handled = true; return 0 })
	if id, _, err := user32dll.NewProc("SetTimer").Call(0, 0, 30, timer); id == 0 {
		t.Fatal(err)
	} else {
		defer func() { _, _, _ = user32dll.NewProc("KillTimer").Call(0, id) }()
	}
	time.AfterFunc(200*time.Millisecond, func() { done <- nil })
	if step := waitFor(p); step != dragLand || !handled {
		t.Fatal(step, handled)
	}
	bad := newParcel("", func(context.Context) error { return errors.New("断了") }, nil)
	bad.Begin()
	if step := waitFor(bad); step != dragQuit {
		t.Fatal(step)
	}
}
