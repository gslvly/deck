package main

import (
	"image"

	"github.com/wailsapp/wails/v3/pkg/application"
)

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa
#include "native_darwin.h"
*/
import "C"

// dockStyle：浮在所有桌面和全屏程序上面的面板，点它、在里面打字都不会把别的程序切走。
func dockStyle(o *application.WebviewWindowOptions) {
	o.Mac = application.MacWindow{
		Backdrop: application.MacBackdropTransparent, DisableShadow: true,
		CornerType:       application.MacWindowCornerTypeSquare,
		Appearance:       application.NSAppearanceNameDarkAqua,
		WindowClass:      application.MacWindowClassPanel,
		PanelPreferences: application.MacPanelPreferences{FloatingPanel: true, NonActivating: true, BecomesKeyOnlyIfNeeded: true},
		CollectionBehavior: application.MacWindowCollectionBehaviorCanJoinAllSpaces |
			application.MacWindowCollectionBehaviorStationary |
			application.MacWindowCollectionBehaviorIgnoresCycle |
			application.MacWindowCollectionBehaviorFullScreenAuxiliary,
	}
}

// moveDock 不用 Wails 的 SetBounds：它先按旧大小挪、再往上长，还带动画，摆完位置不对。
func moveDock(w *application.WebviewWindow, to application.Rect) {
	window := C.uintptr_t(uintptr(w.NativeWindow()))
	application.InvokeSync(func() {
		C.deckMove(window, C.int(to.X), C.int(to.Y), C.int(to.Width), C.int(to.Height))
	})
}

func focusDock(w *application.WebviewWindow) { w.Focus() }

// bare 只有 Windows 要用。
func bare(uintptr) {}

// clipWindow 只让右下角放面板的那一块接鼠标，别处点得到后面的东西。
func clipWindow(window uintptr, panel image.Point) {
	application.InvokeSync(func() {
		C.deckClip(C.uintptr_t(window), C.int(panel.X+2*dockShade), C.int(panel.Y+2*dockShade))
	})
}

func unclipWindow() { application.InvokeSync(func() { C.deckUnclip() }) }
