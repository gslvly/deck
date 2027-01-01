package window

import (
	"log"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

const (
	wsExTopmost    = 0x00000008
	wsExToolWindow = 0x00000080
	ExNoActivate   = 0x08000000
)

var (
	setWindowsHookEx = windows.NewLazySystemDLL("user32.dll").NewProc("SetWindowsHookExW")
	allowActivate    atomic.Bool
)

// KeepFocus 让带 WS_EX_NOACTIVATE 的窗口（入口、自测窗口）在显示、被点击、别的窗口关掉时都不抢走键盘焦点。
// 这个样式本身只管一部分情况，所以用 CBT 钩子在激活之前拒绝。要在界面线程（main）里调用。
func KeepFocus() {
	const whCBT, hcbtActivate = 5, 5
	hook := windows.NewCallback(func(code int32, hwnd, lParam uintptr) uintptr {
		if code == hcbtActivate && !allowActivate.Load() && w32.GetWindowLong(hwnd, w32.GWL_EXSTYLE)&ExNoActivate != 0 {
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
