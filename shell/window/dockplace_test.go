package window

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

func TestPlaceDock(t *testing.T) {
	work := image.Rect(0, 0, 1000, 800)
	for _, c := range []struct {
		corner *image.Point
		size   image.Point
		want   image.Rectangle
	}{
		{nil, image.Pt(100, 40), image.Rect(888, 748, 988, 788)},
		{&image.Point{X: 500, Y: 400}, image.Pt(100, 40), image.Rect(400, 360, 500, 400)},
		{&image.Point{X: 50, Y: 30}, image.Pt(360, 200), image.Rect(0, 0, 360, 200)},
		{&image.Point{X: 5000, Y: 5000}, image.Pt(100, 40), image.Rect(900, 760, 1000, 800)},
		{nil, image.Pt(100, 2000), image.Rect(888, 0, 988, 800)},
	} {
		if got := placeDock(work, c.corner, c.size); got != c.want {
			t.Errorf("%v %v：得到 %v，应为 %v", c.corner, c.size, got, c.want)
		}
	}
}

func TestDockCanvas(t *testing.T) {
	work := image.Rect(0, 0, 1000, 800)
	small := dockCanvas(work, placeDock(work, nil, image.Pt(98, 42)))
	if big := dockCanvas(work, placeDock(work, nil, image.Pt(360, 500))); big != small {
		t.Errorf("面板展开时窗口不该动：%v → %v", small, big)
	}
	if want := image.Pt(998, 798); small.Max != want {
		t.Errorf("窗口右下角在 %v，应为 %v", small.Max, want)
	}
}

func TestDockRegion(t *testing.T) {
	for _, c := range []struct {
		panel image.Point
		scale float64
		want  image.Rectangle
	}{
		{image.Pt(100, 40), 1, image.Rect(300, 740, 420, 800)},
		{image.Pt(100, 41), 1.25, image.Rect(270, 723, 420, 800)},
		{image.Pt(400, 2000), 1, image.Rect(0, 0, 420, 800)},
	} {
		if got := dockRegion(image.Pt(420, 800), c.panel, c.scale); got != c.want {
			t.Errorf("%v ×%v：得到 %v，应为 %v", c.panel, c.scale, got, c.want)
		}
	}
}
