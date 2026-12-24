package main

import (
	"image"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// DockMove 拖动入口时让窗口跟着鼠标走，不用系统的拖动。
// 系统关了「拖动时显示窗口内容」的话，系统只画一个和窗口一样大的框，而入口的窗口是一整条透明画布，框会有满屏高。
type DockMove struct {
	window *application.WebviewWindow
	mouse  func() (at image.Point, held bool) // 自测时换成假的
	busy   atomic.Bool
}

// Intercept 接在 Wails 处理窗口消息之前。页面说要拖动时，Wails 发来的就是「按住了标题栏」。
func (m *DockMove) Intercept(hwnd uintptr, msg uint32, wParam uintptr) bool {
	if msg != w32.WM_NCLBUTTONDOWN || wParam != w32.HTCAPTION || uintptr(m.window.NativeWindow()) != hwnd {
		return false
	}
	if m.busy.CompareAndSwap(false, true) {
		go m.follow(hwnd)
	}
	return true
}

// follow 一直跟到松开鼠标。按住和位置都直接问系统：入口不在前台，鼠标甩出去以后收不到消息。
func (m *DockMove) follow(hwnd uintptr) {
	defer m.busy.Store(false)
	last, held := m.mouse()
	r := w32.GetWindowRect(hwnd)
	if !held || r == nil {
		return
	}
	grip, scale := image.Pt(int(r.Right), int(r.Bottom)).Sub(last), scaleOf(hwnd)
	for ; held; last, held = m.next(last, hwnd, grip, scale) {
		time.Sleep(8 * time.Millisecond)
	}
}

func (m *DockMove) next(last image.Point, hwnd uintptr, grip image.Point, scale float64) (image.Point, bool) {
	at, held := m.mouse()
	if !held || at == last {
		return at, held
	}
	application.InvokeSync(func() {
		if r := w32.GetWindowRect(hwnd); r != nil {
			to := dragDock(at, grip, scaleOf(hwnd)/scale, image.Pt(int(r.Right-r.Left), int(r.Bottom-r.Top)))
			w32.SetWindowPos(hwnd, 0, to.X, to.Y, 0, 0, w32.SWP_NOSIZE|w32.SWP_NOZORDER|w32.SWP_NOACTIVATE)
		}
	})
	return at, held
}

// realMouse 是鼠标在哪、主键按着没有。
func realMouse() (image.Point, bool) {
	key := w32.VK_LBUTTON
	if w32.GetSystemMetrics(w32.SM_SWAPBUTTON) != 0 { // 左右键对调了，这里问的是实际的键
		key = w32.VK_RBUTTON
	}
	x, y, ok := w32.GetCursorPos()
	return image.Pt(x, y), ok && w32.GetAsyncKeyState(key)&0x8000 != 0
}
