package main

import (
	"log"
	"sync/atomic"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

const (
	createNoWindow = 0x08000000
	wsExTopmost    = 0x00000008
	wsExToolWindow = 0x00000080
	wsExNoActivate = 0x08000000
)

var (
	notificationState  = windows.NewLazySystemDLL("shell32.dll").NewProc("SHQueryUserNotificationState")
	setAppUserModelID  = windows.NewLazySystemDLL("shell32.dll").NewProc("SetCurrentProcessExplicitAppUserModelID")
	allowSetForeground = windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow")
)

// fullscreenRunning 报告是不是有别的程序在全屏（视频、游戏、放映）。
func fullscreenRunning() bool {
	var state uint32
	if hr, _, _ := notificationState.Call(uintptr(unsafe.Pointer(&state))); hr != 0 {
		return false
	}
	return state >= 2 && state <= 4 // QUNS_BUSY、QUNS_RUNNING_D3D_FULL_SCREEN、QUNS_PRESENTATION_MODE
}

var (
	setWindowsHookEx = windows.NewLazySystemDLL("user32.dll").NewProc("SetWindowsHookExW")
	allowActivate    atomic.Bool
)

// keepFocus 让带 WS_EX_NOACTIVATE 的窗口（入口、自测窗口）在显示、被点击、别的窗口关掉时都不抢走键盘焦点。
// 这个样式本身只管一部分情况，所以用 CBT 钩子在激活之前拒绝。要在界面线程（main）里调用。
func keepFocus() {
	const whCBT, hcbtActivate = 5, 5
	hook := windows.NewCallback(func(code int32, hwnd, lParam uintptr) uintptr {
		if code == hcbtActivate && !allowActivate.Load() && w32.GetWindowLong(hwnd, w32.GWL_EXSTYLE)&wsExNoActivate != 0 {
			return 1
		}
		return 0
	})
	if h, _, err := setWindowsHookEx.Call(whCBT, hook, 0, uintptr(windows.GetCurrentThreadId())); h == 0 {
		log.Printf("装不上焦点钩子，入口弹出时可能抢焦点：%v", err)
	}
}

// withFocus 里可以激活入口窗口。
func withFocus(fn func()) {
	allowActivate.Store(true)
	defer allowActivate.Store(false)
	fn()
}

// letFirstFocus 让已经开着的那个 Deck 可以把窗口放到前台：系统只允许刚被用户启动的程序（这里的自己）这么做。
func letFirstFocus() {
	const anyProcess = 0xFFFFFFFF
	_, _, _ = allowSetForeground.Call(anyProcess)
}

// setAppID 告诉任务栏这个程序是谁，要在开窗口之前调用。
func setAppID(id string) {
	p, _ := windows.UTF16PtrFromString(id)
	_, _, _ = setAppUserModelID.Call(uintptr(unsafe.Pointer(p)))
}

func errorBox(title, text string) {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(text)
	_, _ = windows.MessageBox(0, m, t, windows.MB_OK|windows.MB_ICONERROR|windows.MB_SETFOREGROUND|windows.MB_TOPMOST)
}

func confirmBox(title, text string) bool {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(text)
	const idYes = 6
	r, err := windows.MessageBox(0, m, t, windows.MB_YESNO|windows.MB_ICONWARNING|windows.MB_DEFBUTTON2|windows.MB_SETFOREGROUND|windows.MB_TOPMOST)
	return err == nil && r == idYes
}
