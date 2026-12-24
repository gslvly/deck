package main

import (
	"image"
	"math"
)

const (
	dockMargin = 12
	dockShade  = 10  // 面板四周留给影子，和 ui/src/dock.css 里一样
	dockRoom   = 400 // 面板最多这么宽
	dockRow    = 50  // 几个窗口的入口摞起来，一行占这么高
)

// placeDock 算出入口面板的位置：右下角对着 corner 往左上长，整个留在工作区里。corner 为 nil 时用屏幕右下角，往上让 row 行。
func placeDock(work image.Rectangle, corner *image.Point, row int, size image.Point) image.Rectangle {
	size.X = min(size.X, work.Dx())
	size.Y = min(size.Y, work.Dy())
	c := work.Max.Sub(image.Pt(dockMargin, dockMargin+row*dockRow))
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

// dockRegion 是窗口里露出来、能点的那一块（面板加影子），按窗口里的像素算。canvas 是窗口的像素大小。
func dockRegion(canvas, panel image.Point, scale float64) image.Rectangle {
	px := func(v int) int { return int(math.Ceil(float64(v+2*dockShade) * scale)) }
	return image.Rect(max(0, canvas.X-px(panel.X)), max(0, canvas.Y-px(panel.Y)), canvas.X, canvas.Y)
}
