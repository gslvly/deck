package window

import (
	"image"
	"math"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

var (
	setWindowRgn    = windows.NewLazySystemDLL("user32.dll").NewProc("SetWindowRgn")
	getWindowRgnBox = windows.NewLazySystemDLL("user32.dll").NewProc("GetWindowRgnBox")
	createRectRgn   = windows.NewLazySystemDLL("gdi32.dll").NewProc("CreateRectRgn")
	deleteObject    = windows.NewLazySystemDLL("gdi32.dll").NewProc("DeleteObject")
)

// bare 去掉系统标题栏的样式。窗口是透明的，留着的话系统画的标题栏和叉可能会透出来。
func bare(hwnd uintptr) {
	application.InvokeSync(func() {
		style := uint32(w32.GetWindowLong(hwnd, w32.GWL_STYLE)) &^ uint32(w32.WS_CAPTION|w32.WS_SYSMENU|w32.WS_MINIMIZEBOX|w32.WS_MAXIMIZEBOX)
		w32.SetWindowLong(hwnd, w32.GWL_STYLE, style)
		w32.SetWindowPos(hwnd, 0, 0, 0, 0, 0, w32.SWP_FRAMECHANGED|w32.SWP_NOMOVE|w32.SWP_NOSIZE|w32.SWP_NOZORDER|w32.SWP_NOACTIVATE)
	})
}

// clipWindow 只露出右下角放面板的那一块，别处点得到后面的东西。
func clipWindow(hwnd uintptr, panel image.Point) {
	application.InvokeSync(func() {
		w := w32.GetWindowRect(hwnd)
		if w == nil {
			return
		}
		r := dockRegion(image.Pt(int(w.Right-w.Left), int(w.Bottom-w.Top)), panel, scaleOf(hwnd))
		rgn, _, _ := createRectRgn.Call(uintptr(r.Min.X), uintptr(r.Min.Y), uintptr(r.Max.X), uintptr(r.Max.Y))
		if ok, _, _ := setWindowRgn.Call(hwnd, rgn, 1); ok == 0 { // 成功后归系统管
			_, _, _ = deleteObject.Call(rgn)
		}
	})
}

// ClippedBox 是现在露出来的面板有多大、在窗口里哪儿，自测用。
func ClippedBox(hwnd uintptr) image.Rectangle {
	var r w32.RECT
	if kind, _, _ := getWindowRgnBox.Call(hwnd, uintptr(unsafe.Pointer(&r))); kind == 0 {
		return image.Rectangle{}
	}
	dip := func(v int32) int { return int(math.Floor(float64(v) / scaleOf(hwnd))) }
	return image.Rect(dip(r.Left), dip(r.Top), dip(r.Right), dip(r.Bottom)).Inset(dockShade)
}

func scaleOf(hwnd uintptr) float64 { return float64(w32.GetDpiForWindow(hwnd)) / 96 }
