package system

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	notificationState  = windows.NewLazySystemDLL("shell32.dll").NewProc("SHQueryUserNotificationState")
	setAppUserModelID  = windows.NewLazySystemDLL("shell32.dll").NewProc("SetCurrentProcessExplicitAppUserModelID")
	allowSetForeground = windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow")
)

// FullscreenRunning 报告是不是有别的程序在全屏（视频、游戏、放映）。
func FullscreenRunning() bool {
	var state uint32
	if hr, _, _ := notificationState.Call(uintptr(unsafe.Pointer(&state))); hr != 0 {
		return false
	}
	return state >= 2 && state <= 4 // QUNS_BUSY、QUNS_RUNNING_D3D_FULL_SCREEN、QUNS_PRESENTATION_MODE
}

// LetFirstFocus 让已经开着的那个 Deck 可以把窗口放到前台：系统只允许刚被用户启动的程序（这里的自己）这么做。
func LetFirstFocus() {
	const anyProcess = 0xFFFFFFFF
	_, _, _ = allowSetForeground.Call(anyProcess)
}

// SetAppID 告诉任务栏这个程序是谁，要在开窗口之前调用。
func SetAppID(id string) {
	p, _ := windows.UTF16PtrFromString(id)
	_, _, _ = setAppUserModelID.Call(uintptr(unsafe.Pointer(p)))
}

func ErrorBox(title, text string) {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(text)
	_, _ = windows.MessageBox(0, m, t, windows.MB_OK|windows.MB_ICONERROR|windows.MB_SETFOREGROUND|windows.MB_TOPMOST)
}

func ConfirmBox(title, text string) bool {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(text)
	const idYes = 6
	r, err := windows.MessageBox(0, m, t, windows.MB_YESNO|windows.MB_ICONWARNING|windows.MB_DEFBUTTON2|windows.MB_SETFOREGROUND|windows.MB_TOPMOST)
	return err == nil && r == idYes
}
