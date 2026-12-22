package main

import (
	_ "embed"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed assets/icon.png
var iconPNG []byte

// Windows 管主窗口、右下角入口和托盘图标。关主窗口只是藏起来，从托盘退出才真的退出。
type Windows struct {
	app      *application.App
	main     *application.WebviewWindow
	dock     *Dock
	settings *Settings
	quiet    bool // 自测：不抢焦点
}

func NewWindows(app *application.App, settings *Settings, quiet, hidden bool) *Windows {
	w := &Windows{app: app, settings: settings, quiet: quiet}
	opts := application.WebviewWindowOptions{
		Name: "main", Title: "Deck", Width: 1280, Height: 800, Hidden: hidden,
		BackgroundColour: application.NewRGB(12, 12, 12),
		Windows:          application.WindowsWindow{Theme: application.Dark},
	}
	if quiet {
		opts.Windows.ExStyle = wsExNoActivate
	}
	w.main = app.Window.NewWithOptions(opts)
	w.main.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) { w.main.Flash(false) })
	w.dock = NewDock(app, settings)
	return w
}

// Connect 接上 hub：关窗、托盘菜单、全屏时让开。
func (w *Windows) Connect(hub *Hub, explorer *ExplorerMenu, auto *AutoStart) {
	w.main.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		w.main.Hide()
		hub.sessions.Blur()
	})

	menu := application.NewMenu()
	menu.Add("打开 Deck").OnClick(func(*application.Context) { w.ShowMain() })
	bar := menu.AddCheckbox("显示右下角入口", !w.settings.Get().HideDock)
	bar.OnClick(func(*application.Context) {
		w.settings.Change(func(s *settingsData) { s.HideDock = !bar.Checked() })
		w.updateBar(hub)
	})
	menu.Add("入口放回右下角").OnClick(func(*application.Context) { w.dock.Reset() })
	addSwitch(menu, "资源管理器右键菜单", explorer)
	addSwitch(menu, "开机自启", auto)
	menu.AddSeparator()
	menu.Add("退出").OnClick(func(*application.Context) { go w.quit(hub) })

	tray := w.app.SystemTray.New()
	tray.SetIcon(iconPNG).SetMenu(menu)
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
			go errorBox("Deck", "改不了「"+name+"」：\n"+err.Error())
		}
	})
}

func (w *Windows) updateBar(hub *Hub) { hub.SetBar(!w.settings.Get().HideDock && !fullscreenRunning()) }

func (w *Windows) quit(hub *Hub) {
	if warning := hub.QuitWarning(); warning != "" && !confirmBox("退出 Deck", warning+"\n确定退出吗？") {
		return
	}
	w.app.Quit()
}

func (w *Windows) ShowMain() {
	w.main.Show()
	if !w.quiet {
		w.main.Focus()
	}
}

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
