package main

import (
	"image"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// Dock 是屏幕右下角的常驻入口窗口：置顶、不进任务栏、弹出时不抢焦点。
// 内容和大小由页面决定，这里只管放在哪、显不显示。
//
// 窗口是一块不变大小的透明画布，面板贴着右下角，由页面自己展开收起；别处裁掉，点得到后面的东西。
// 不能靠改窗口大小来展开：页面总要慢一帧才跟上，那一帧里小条会跑到左上角。
type Dock struct {
	app      *application.App
	window   *application.WebviewWindow
	settings *Settings

	mu     sync.Mutex
	size   image.Point // 面板的大小
	shown  bool
	canvas image.Rectangle // 窗口该在哪
	target image.Rectangle // 系统实际把窗口放在哪
	work   image.Rectangle
}

func NewDock(app *application.App, settings *Settings) *Dock {
	d := &Dock{app: app, settings: settings}
	d.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "dock", Title: "Deck 入口", URL: "/dock.html", Hidden: true,
		Width: 200, Height: 44, MinWidth: 1, MinHeight: 1,
		Frameless: true, DisableResize: true, AlwaysOnTop: true,
		BackgroundType: application.BackgroundTypeTransparent,
		Windows: application.WindowsWindow{
			Theme: application.Dark, DisableFramelessWindowDecorations: true,
			ExStyle: wsExTopmost | wsExToolWindow | wsExNoActivate | w32.WS_EX_NOREDIRECTIONBITMAP,
		},
	})
	d.window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) { e.Cancel() })
	d.window.OnWindowEvent(events.Common.WindowDidMove, func(*application.WindowEvent) { d.moved() })
	return d
}

// Resize 按页面内容改大小；宽或高为 0 表示没东西可显示，藏起来。
func (d *Dock) Resize(w, h int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.size = image.Pt(w, h)
	if w <= 0 || h <= 0 {
		d.shown = false
		d.window.Hide()
		return
	}
	d.place()
	if !d.shown {
		d.shown = true
		bare(uintptr(d.window.NativeWindow()))
		d.window.Show()
	}
}

// Watch 盯着屏幕变化（分辨率、任务栏、拔显示器），变了就重新摆放；onTick 顺便跑。
func (d *Dock) Watch(onTick func()) {
	for range time.Tick(2 * time.Second) {
		d.mu.Lock()
		if d.shown && d.workArea() != d.work {
			d.place()
		}
		d.mu.Unlock()
		onTick()
	}
}

// Reset 忘掉用户拖过的位置，放回屏幕右下角。
func (d *Dock) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.settings.Change(func(s *settingsData) { s.DockCorner = nil })
	if d.shown {
		d.place()
	}
}

// Focus 拿键盘焦点，写回复时用。
func (d *Dock) Focus() { withFocus(func() { bringToFront(d.window) }) }

func (d *Dock) place() {
	d.work = d.workArea()
	canvas := dockCanvas(d.work, placeDock(d.work, d.settings.Get().DockCorner, d.size))
	if canvas != d.canvas {
		d.canvas = canvas
		d.window.SetBounds(application.Rect{X: canvas.Min.X, Y: canvas.Min.Y, Width: canvas.Dx(), Height: canvas.Dy()})
		// 缩放取整会差一点，以实际位置为准，免得误当成用户拖过
		d.target = d.bounds()
	}
	clipWindow(uintptr(d.window.NativeWindow()), d.size)
}

func (d *Dock) bounds() image.Rectangle {
	b := d.window.Bounds()
	return image.Rect(b.X, b.Y, b.X+b.Width, b.Y+b.Height)
}

func (d *Dock) workArea() image.Rectangle {
	screen := d.app.Screen.GetPrimary()
	if c := d.settings.Get().DockCorner; c != nil {
		screen = d.app.Screen.ScreenNearestDipPoint(application.Point{X: c.X, Y: c.Y})
	}
	if screen == nil {
		return d.work
	}
	w := screen.WorkArea
	return image.Rect(w.X, w.Y, w.X+w.Width, w.Y+w.Height)
}

// moved 在窗口移动后调用。位置和自己摆的不一样，说明是用户拖的，记下来。
func (d *Dock) moved() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.shown {
		return
	}
	b := d.bounds()
	if off := b.Max.Sub(d.target.Max); max(off.X, -off.X, off.Y, -off.Y) <= 2 {
		return // 换算缩放比例的误差
	}
	d.target, d.canvas = b, b
	corner := b.Max.Sub(image.Pt(dockShade, dockShade))
	d.settings.Change(func(s *settingsData) { s.DockCorner = &corner })
}
