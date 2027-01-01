package main

import (
	"deckweb"
	"deckweb/shell/drag"
	"deckweb/shell/prefs"
	"deckweb/shell/system"
	"deckweb/shell/window"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Windows 管主窗口、右下角入口和托盘图标。关主窗口只是藏起来，从托盘退出才真的退出。
type Windows struct {
	app      *application.App
	main     *application.WebviewWindow
	dock     *window.Dock
	move     *window.DockMove
	out      *drag.Out
	entrance *window.Entrance
	settings *prefs.Settings
	home     string // 选密钥文件从这里面的 .ssh 开始
	quiet    bool   // 自测：不抢焦点
}

func NewWindows(app *application.App, settings *prefs.Settings, guard *window.FocusGuard, quiet, hidden bool) *Windows {
	w := &Windows{app: app, settings: settings, quiet: quiet}
	opts := application.WebviewWindowOptions{
		Name: "main", Title: "Deck", Width: 1280, Height: 800, MinWidth: 640, MinHeight: 400, Hidden: hidden, EnableFileDrop: true,
		Frameless:        true, // 标题栏是页面自己画的，见 ui/src/title-bar.ts
		BackgroundColour: bodyColour,
		Windows:          application.WindowsWindow{Theme: application.Dark},
	}
	if quiet {
		opts.Windows.ExStyle = window.ExNoActivate
	}
	w.main = app.Window.NewWithOptions(opts)
	w.entrance = window.NewEntrance(w.main)
	w.dock = window.NewDock(app, settings)
	w.move = &window.DockMove{Window: w.dock.Window, Mouse: drag.RealMouse}
	w.out = drag.NewOut(w.main)
	guard.Watch(w.main, func() { w.main.Flash(false) })
	guard.Watch(w.dock.Window, func() {})
	return w
}

// Connect 接上 hub：关窗、托盘菜单、全屏时让开。
func (w *Windows) Connect(hub *Hub, explorer *system.ExplorerMenu, auto *system.AutoStart) {
	w.entrance.Tell = func() bool { return hub.main.Send([]byte(`{"t":"enter"}`)) }
	w.main.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		w.main.Hide()
		hub.Blur()
	})

	w.main.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		hub.Dropped(e.Context().DroppedFiles())
	})

	menu := application.NewMenu()
	menu.Add("打开 Deck").OnClick(func(*application.Context) { w.ShowMain() })
	bar := menu.AddCheckbox("显示右下角入口", !w.settings.Get().HideDock)
	bar.OnClick(func(*application.Context) {
		w.settings.Change(func(s *prefs.Data) { s.HideDock = !bar.Checked() })
		w.updateBar(hub)
	})
	menu.Add("入口放回右下角").OnClick(func(*application.Context) { w.dock.Reset() })
	addSwitch(menu, "资源管理器右键菜单", explorer)
	addSwitch(menu, "开机自启", auto)
	menu.Add("连接服务器…").OnClick(func(*application.Context) { w.ShowMain(); hub.ShowPlaces() })
	menu.AddSeparator()
	menu.Add("退出").OnClick(func(*application.Context) { go w.quit(hub) })

	tray := w.app.SystemTray.New()
	tray.SetIcon(deckweb.Icon).SetMenu(menu)
	tray.SetTooltip("Deck")
	tray.OnClick(w.ShowMain)

	w.updateBar(hub)
	go w.dock.Watch(func() { w.updateBar(hub); hub.CheckFocus() })
}

// addSwitch 加一个开关菜单项。开没开以注册表为准；没改成就恢复原样并说明原因。
func addSwitch(menu *application.Menu, name string, s interface {
	Enabled() bool
	Set(on bool) error
}) {
	item := menu.AddCheckbox(name, s.Enabled())
	item.OnClick(func(*application.Context) {
		if err := s.Set(item.Checked()); err != nil {
			item.SetChecked(s.Enabled())
			go system.ErrorBox("Deck", "改不了「"+name+"」：\n"+err.Error())
		}
	})
}

func (w *Windows) updateBar(hub *Hub) {
	hub.SetBar(!w.settings.Get().HideDock && !system.FullscreenRunning())
}

func (w *Windows) quit(hub *Hub) {
	if warning := hub.QuitWarning(); warning != "" && !system.ConfirmBox("退出 Deck", warning+"\n确定退出吗？") {
		return
	}
	w.app.Quit()
}

// ShowMain 打开主窗口。原来藏着或最小化了就淡入，已经在屏幕上的只切到前台。
func (w *Windows) ShowMain() {
	show := func() {
		w.main.Show()
		if !w.quiet {
			window.BringToFront(w.main)
		}
	}
	if w.main.IsVisible() && !w.main.IsMinimised() {
		show()
		return
	}
	w.entrance.Play(show)
}

func (w *Windows) MainPainted() { w.entrance.Painted() }

func (w *Windows) MainFocused() bool { return w.main.IsFocused() }

func (w *Windows) Attention() {
	if !w.main.IsFocused() {
		w.main.Flash(true)
	}
}

func (w *Windows) ResizeDock(width, height int) { w.dock.Resize(width, height) }
func (w *Windows) FocusDock() {
	if !w.quiet {
		w.dock.Focus()
	}
}
