// Package window 管窗口本身：右下角入口摆在哪、裁剪、焦点、主窗口淡入。
package window

import (
	"image"
	"math"
)

const (
	dockMargin = 12
	dockShade  = 10  // 面板四周留给影子，和 ui/src/dock.css 里一样
	dockRoom   = 400 // 面板最多这么宽
)

// placeDock 算出入口面板的位置：右下角对着 corner 往左上长，整个留在工作区里。corner 为 nil 时用屏幕右下角。
func placeDock(work image.Rectangle, corner *image.Point, size image.Point) image.Rectangle {
	size.X = min(size.X, work.Dx())
	size.Y = min(size.Y, work.Dy())
	c := work.Max.Sub(image.Pt(dockMargin, dockMargin))
	if corner != nil {
		c = *corner
	}
	c.X = max(min(c.X, work.Max.X), work.Min.X+size.X)
	c.Y = max(min(c.Y, work.Max.Y), work.Min.Y+size.Y)
	return image.Rectangle{Min: c.Sub(size), Max: c}
}

// dockCanvas 是透明窗口占的地方：和面板右下角对齐，大小只跟工作区有关，面板变大变小时不用动。
func dockCanvas(work, panel image.Rectangle) image.Rectangle {
	c := panel.Max.Add(image.Pt(dockShade, dockShade))
	return image.Rectangle{Min: c.Sub(image.Pt(dockRoom+2*dockShade, work.Dy())), Max: c}
}

// dragDock 算出拖动时窗口的左上角。grip 是按下时鼠标离窗口右下角多远（面板在那一角），
// ratio 是缩放比例变了多少倍：拖到另一块屏幕上，窗口大小会变，鼠标还要按在小条的同一处。
func dragDock(mouse, grip image.Point, ratio float64, size image.Point) image.Point {
	px := func(v int) int { return int(math.Round(float64(v) * ratio)) }
	return mouse.Add(image.Pt(px(grip.X), px(grip.Y))).Sub(size)
}

// dockRegion 是窗口里露出来、能点的那一块（面板加影子），按窗口里的像素算。canvas 是窗口的像素大小。
func dockRegion(canvas, panel image.Point, scale float64) image.Rectangle {
	px := func(v int) int { return int(math.Ceil(float64(v+2*dockShade) * scale)) }
	return image.Rect(max(0, canvas.X-px(panel.X)), max(0, canvas.Y-px(panel.Y)), canvas.X, canvas.Y)
}
