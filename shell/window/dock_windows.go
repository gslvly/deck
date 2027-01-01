package window

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

func dockStyle(o *application.WebviewWindowOptions) {
	o.Windows = application.WindowsWindow{
		Theme: application.Dark, DisableFramelessWindowDecorations: true,
		ExStyle: wsExTopmost | wsExToolWindow | ExNoActivate | w32.WS_EX_NOREDIRECTIONBITMAP,
	}
}

func moveDock(w *application.WebviewWindow, to application.Rect) { w.SetBounds(to) }

func focusDock(w *application.WebviewWindow) { withFocus(func() { BringToFront(w) }) }

// unclipWindow 在入口藏起来后调用。裁剪跟着窗口走，不用收拾。
func unclipWindow() {}
