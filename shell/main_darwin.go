package main

import (
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"deckweb"
	"deckweb/shell/drag"
	"deckweb/shell/prefs"
	"deckweb/shell/proc"
	"deckweb/shell/server"
	"deckweb/shell/site"
	"deckweb/shell/system"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func main() {
	started := time.Now()
	o, err := parseOptions(os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	if o.Bridge == "" { // Deck.app 里自带一份，两边版本总是一样
		o.Bridge = filepath.Join(filepath.Dir(exe), "../Resources/bin/deck")
	}
	assets, err := fs.Sub(deckweb.Pages, "ui/dist")
	if err != nil {
		log.Fatal(err)
	}

	dir := filepath.Join(home, "Library/Application Support/Deck")
	var hub *Hub
	var windows *Windows
	app := application.New(application.Options{
		Name:   "Deck",
		Logger: system.StartLog(filepath.Join(dir, "deck.log")),
		Icon:   deckweb.Icon,
		Assets: application.AssetOptions{Handler: application.BundledAssetFileServer(assets)},
		ShouldQuit: func() bool {
			warning := hub.QuitWarning()
			return warning == "" || system.ConfirmBox("确定退出 Deck 吗？", warning)
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: system.AppID,
			OnSecondInstanceLaunch: func(d application.SecondInstanceData) {
				if len(d.Args) > 1 {
					if again, err := parseOptions(d.Args[1:]); err == nil {
						if again.Hidden {
							return
						}
						hub.Arrive(again, asIs)
					}
				}
				windows.ShowMain()
			},
		},
	})
	servers := &server.Servers{Path: filepath.Join(dir, "servers.json")}
	settings := prefs.Load(filepath.Join(dir, prefs.FileName("")))
	windows = NewWindows(app, settings, o.Hidden)
	hub = NewHub(windows, settings)
	clip, here := &Clipboard{FileClipboard: system.Clipboard{}}, Here{"这台 Mac", "macOS"}
	local := hub.NewMachine(About{Label: here.Name, Kind: here.Kind}, proc.Program(func() *exec.Cmd { return localBridge(o.Bridge, home) }), settings)
	local.files.site, local.files.clip, local.reveal = site.Local{}, clip, system.Reveal
	local.files.shell = localShell{}
	hub.lifter = drag.NewOut(windows.main, hub.Dragging)
	hub.fleet.SetHere(local)
	garage := &Garage{Hub: hub, Servers: servers, Vault: server.Vault{Service: "Deck"}, Bundle: NewBundle(deckweb.Remote), Looks: &Looks{Servers: servers, Settings: settings}, Clip: clip, Home: home, Dir: dir}
	hub.fleet.Make = garage.Make
	auto := &system.AutoStart{Dir: filepath.Join(home, "Library/LaunchAgents"), Command: []string{exe, "--hidden"}}
	if err := errors.Join(auto.Sweep(), auto.Refresh()); err != nil {
		log.Printf("更新登录时启动失败：%v", err)
	}
	windows.Connect(hub, auto)
	windows.home = home
	places := garage.Places(here)
	places.Pick = windows.pickFile
	places.KeyDirs = func() []server.KeyDir { return []server.KeyDir{{Path: filepath.Join(home, ".ssh"), From: here.Name}} }

	serve(app, "main", func(w *Wire) {
		hub.AttachMain(w, map[string]any{"t": "shell", "selftest": "", "started": started.UnixMilli()})
		defer hub.main.Detach(w)
		w.Each(places.FromMain)
	})
	serve(app, "dock", func(w *Wire) {
		hub.AttachDock(w)
		defer hub.dock.Detach(w)
		w.Each(hub.FromDock)
	})

	go sweepDownloads()
	hub.Restore()
	hub.Arrive(o, asIs)
	if err := local.Connect(); err != nil {
		log.Fatal(err)
	}
	go hub.Run()
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// asIs：文件夹在两边是同一个路径。
func asIs(folder string) string { return folder }

// localBridge 在本机起 bridge。从访达打开的程序，PATH 里没有 Homebrew 之类的，所以经登录 shell 起，格式化时才找得到 node、gofmt。
func localBridge(bridge, home string) *exec.Cmd {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	cmd := exec.Command(shell, "-l", "-c", "exec '"+strings.ReplaceAll(bridge, "'", `'\''`)+"' bridge")
	cmd.Dir = home
	return cmd
}

// localShell 在本机跑一段脚本。
type localShell struct{}

func (localShell) Start(script string, said io.Writer) (*proc.Proc, error) {
	return proc.StartCmd(exec.Command("/bin/sh", "-c", script), said)
}
