package window

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// wmFocusPage 是发给自己的消息：窗口激活完了，把焦点交给网页。
const wmFocusPage = w32.WM_APP + 0x2D0

var (
	isChild  = windows.NewLazySystemDLL("user32.dll").NewProc("IsChild")
	isIconic = windows.NewLazySystemDLL("user32.dll").NewProc("IsIconic")
)

// FocusGuard 按 focusRule 管窗口的焦点。只在界面线程里用。
type FocusGuard struct {
	windows []*guardedWindow
}

type guardedWindow struct {
	window  *application.WebviewWindow
	onFocus func()
	rule    focusRule
}

// Watch 开始管一个窗口；onFocus 在它到前台后调用。
func (g *FocusGuard) Watch(w *application.WebviewWindow, onFocus func()) {
	g.windows = append(g.windows, &guardedWindow{window: w, onFocus: onFocus})
}

// Intercept 接在 Wails 处理窗口消息之前。
func (g *FocusGuard) Intercept(hwnd uintptr, msg uint32, wParam, lParam uintptr) (uintptr, bool) {
	switch msg {
	case wmActivate, wmSetFocus, wmEnterSizeMove, wmExitSizeMove, wmFocusPage:
	default:
		return 0, false
	}
	for _, w := range g.windows {
		if uintptr(w.window.NativeWindow()) == hwnd {
			return w.handle(hwnd, msg, wParam, lParam)
		}
	}
	return 0, false
}

func (w *guardedWindow) handle(hwnd uintptr, msg uint32, wParam, lParam uintptr) (uintptr, bool) {
	if msg == wmFocusPage {
		if w32.GetForegroundWindow() != hwnd {
			return 0, true // 又切走了
		}
		w.onFocus()
		// 焦点还在窗口上才交；用户直接点进网页的话，它自己已经拿到了
		if w32.GetFocus() == hwnd {
			w.window.Focus()
		}
		return 0, true
	}
	fromPage := false
	if msg == wmSetFocus && wParam != 0 {
		r, _, _ := isChild.Call(hwnd, wParam)
		fromPage = r != 0
	}
	step := w.rule.next(msg, wParam, fromPage)
	if step.later {
		w32.PostMessage(hwnd, wmFocusPage, 0, 0)
	}
	if !step.skipWails {
		return 0, false
	}
	if msg == wmActivate { // 跳过的这一步里，Wails 还会给没有系统边框的窗口加上阴影和圆角
		_ = w32.ExtendFrameIntoClientArea(hwnd, true)
	}
	return w32.DefWindowProc(hwnd, msg, wParam, lParam), true
}

// BringToFront 把窗口切到前台。不用 Wails 的 Focus，它会马上把焦点塞进网页；这里由 FocusGuard 随后交。
func BringToFront(w *application.WebviewWindow) {
	application.InvokeSync(func() {
		hwnd := uintptr(w.NativeWindow())
		if hwnd == 0 {
			return
		}
		if r, _, _ := isIconic.Call(hwnd); r != 0 {
			w32.ShowWindow(hwnd, w32.SW_RESTORE)
		}
		w32.SetForegroundWindow(hwnd)
	})
}
