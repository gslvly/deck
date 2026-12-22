package main

import "image"

const dockMargin = 12

// placeDock 算出入口窗口的位置：右下角对着 corner 往左上长，整个留在工作区里。corner 为 nil 时用屏幕右下角。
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
