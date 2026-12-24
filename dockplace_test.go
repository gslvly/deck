package main

import (
	"image"
	"testing"
)

func TestDragDock(t *testing.T) {
	size, grip := image.Pt(420, 1032), image.Pt(60, 30)
	for name, c := range map[string]struct {
		mouse image.Point
		ratio float64
		size  image.Point
		want  image.Point
	}{
		"没动":         {image.Pt(1000, 900), 1, size, image.Pt(640, -102)},
		"跟着鼠标":       {image.Pt(900, 850), 1, size, image.Pt(540, -152)},
		"拖到左边那块屏幕":   {image.Pt(-500, 850), 1, size, image.Pt(-860, -152)},
		"拖到放大一半的屏幕上": {image.Pt(1000, 900), 1.5, image.Pt(630, 1548), image.Pt(460, -603)},
	} {
		if got := dragDock(c.mouse, grip, c.ratio, c.size); got != c.want {
			t.Errorf("%s：得到 %v，应为 %v", name, got, c.want)
		}
	}
}
