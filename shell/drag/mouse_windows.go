package drag

import (
	"image"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

// RealMouse 是鼠标在哪、主键按着没有。
func RealMouse() (image.Point, bool) {
	key := w32.VK_LBUTTON
	if w32.GetSystemMetrics(w32.SM_SWAPBUTTON) != 0 { // 左右键对调了，这里问的是实际的键
		key = w32.VK_RBUTTON
	}
	x, y, ok := w32.GetCursorPos()
	return image.Pt(x, y), ok && w32.GetAsyncKeyState(key)&0x8000 != 0
}
