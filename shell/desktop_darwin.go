package main

import (
	"deckweb"
	"deckweb/shell/prefs"
	"deckweb/shell/system"
	"deckweb/shell/window"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Windows 管主窗口、右下角入口和菜单栏图标。关主窗口只是藏起来，退出才真的退出。
type Windows struct {
	app      *application.App
	main     *application.WebviewWindow
	dock     *window.Dock
	settings *prefs.Settings
	home     string // 选密钥文件从这里面的 .ssh 开始
	enter    func() // 告诉页面主窗口打开了
}

func NewWindows(app *application.App, settings *prefs.Settings, hidden bool) *Windows {
	w := &Windows{app: app, settings: settings}
	w.main = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "main", Title: "Deck", Width: 1280, Height: 800, MinWidth: 640, MinHeight: 400, Hidden: hidden, EnableFileDrop: true,
		BackgroundColour: bodyColour,
		Mac: application.MacWindow{
			TitleBar:                     application.MacTitleBarHiddenInset, // 标题栏是页面画的，只留系统的三个按钮
			Appearance:                   application.NSAppearanceNameDarkAqua,
			DisableEscapeExitsFullscreen: true, // Esc 是给智能体用的
		},
	})
	w.dock = window.NewDock(app, settings)
	return w
}

// Connect 接上 hub：关窗、菜单、全屏时让开。
func (w *Windows) Connect(hub *Hub, auto *system.AutoStart) {
	w.enter = func() { hub.main.Send([]byte(`{"t":"enter"}`)) }
	w.main.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		w.main.Hide()
		hub.Blur()
	})
	w.main.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		hub.Dropped(e.Context().DroppedFiles())
	})
	// 点程序坞里的图标。Wails 自己的做法会把入口也一起显示出来
	w.app.Event.RegisterApplicationEventHook(events.Mac.ApplicationShouldHandleReopen, func(e *application.ApplicationEvent) {
		e.Cancel()
		w.ShowMain()
	})

	w.app.Menu.Set(w.appMenu(hub))
	menu := application.NewMenu()
	menu.Add("打开 Deck").OnClick(func(*application.Context) { w.ShowMain() })
	bar := menu.AddCheckbox("显示右下角入口", !w.settings.Get().HideDock)
	bar.OnClick(func(*application.Context) {
		w.settings.Change(func(s *prefs.Data) { s.HideDock = !bar.Checked() })
		w.updateBar(hub)
	})
	menu.Add("入口放回右下角").OnClick(func(*application.Context) { w.dock.Reset() })
	login := menu.AddCheckbox("登录时启动", auto.Enabled())
	login.OnClick(func(*application.Context) {
		if err := auto.Set(login.Checked()); err != nil {
			login.SetChecked(auto.Enabled())
			application.InvokeAsync(func() { system.ErrorBox("改不了「登录时启动」", err.Error()) })
		}
	})
	menu.Add("连接服务器…").OnClick(func(*application.Context) { w.ShowMain(); hub.ShowPlaces() })
	menu.AddSeparator()
	menu.Add("退出").OnClick(func(*application.Context) { w.app.Quit() })
	tray := w.app.SystemTray.New()
	tray.SetIcon(deckweb.Icon).SetMenu(menu)
	tray.SetTooltip("Deck")

	hub.SetBar(!w.settings.Get().HideDock) // 程序还没跑起来，这时问不了有没有全屏
	go w.dock.Watch(func() { w.updateBar(hub); hub.CheckFocus() })
}

// appMenu 是屏幕顶上的菜单。「编辑」不能省：没有它，网页里的 ⌘C / ⌘V 不起作用。
// 不放「关闭窗口」，⌘W 是关终端的。
func (w *Windows) appMenu(hub *Hub) *application.Menu {
	menu := application.NewMenu()
	add := func(m *application.Menu, role application.Role, label string) {
		m.AddRole(role)
		m.FindByRole(role).SetLabel(label)
	}
	deck := menu.AddSubmenu("Deck")
	deck.Add("连接服务器…").OnClick(func(*application.Context) { w.ShowMain(); hub.ShowPlaces() })
	deck.AddSeparator()
	add(deck, application.Hide, "隐藏 Deck")
	add(deck, application.HideOthers, "隐藏其他")
	deck.AddSeparator()
	deck.Add("退出 Deck").SetAccelerator("CmdOrCtrl+Q").OnClick(func(*application.Context) { w.app.Quit() })
	edit := menu.AddSubmenu("编辑")
	add(edit, application.Undo, "撤销")
	add(edit, application.Redo, "重做")
	edit.AddSeparator()
	add(edit, application.Cut, "剪切")
	add(edit, application.Copy, "复制")
	add(edit, application.Paste, "粘贴")
	add(edit, application.SelectAll, "全选")
	return menu
}

func (w *Windows) updateBar(hub *Hub) {
	hub.SetBar(!w.settings.Get().HideDock && !system.FullscreenRunning())
}

// ShowMain 打开主窗口并切到前台；原来藏着的，让页面重新进场。
func (w *Windows) ShowMain() {
	fresh := !w.main.IsVisible()
	w.main.Show()
	if w.main.IsMinimised() {
		w.main.UnMinimise()
	}
	w.main.Focus()
	if fresh && w.enter != nil {
		w.enter()
	}
}

func (w *Windows) MainPainted() {}

func (w *Windows) MainFocused() bool { return w.main.IsFocused() }

// Attention 让程序坞里的图标跳一下。
func (w *Windows) Attention() {
	if !w.main.IsFocused() {
		w.main.Flash(true)
	}
}

func (w *Windows) ResizeDock(width, height int) { w.dock.Resize(width, height) }
func (w *Windows) FocusDock()                   { w.dock.Focus() }
