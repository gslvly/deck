package main

import (
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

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
	if o.Bridge == "" && o.SSH == "" { // Deck.app 里自带一份，两边版本总是一样
		o.Bridge = filepath.Join(filepath.Dir(exe), "../Resources/bin/deck")
	}
	assets, err := fs.Sub(dist, "ui/dist")
	if err != nil {
		log.Fatal(err)
	}

	var hub *Hub
	var windows *Windows
	app := application.New(application.Options{
		Name:   "Deck",
		Icon:   iconPNG,
		Assets: application.AssetOptions{Handler: application.BundledAssetFileServer(assets)},
		ShouldQuit: func() bool {
			warning := hub.QuitWarning()
			return warning == "" || confirmBox("确定退出 Deck 吗？", warning)
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: appID + instanceSuffix(o.SSH),
			OnSecondInstanceLaunch: func(d application.SecondInstanceData) {
				if len(d.Args) > 1 {
					if again, err := parseOptions(d.Args[1:]); err == nil {
						if again.Hidden {
							return
						}
						hub.Open(again.Folder)
					}
				}
				windows.ShowMain()
			},
		},
	})
	settings := LoadSettings(filepath.Join(home, "Library/Application Support/Deck", settingsName(o.SSH)))
	windows = NewWindows(app, settings, windowTitle(o.SSH), o.Hidden)
	auto := &AutoStart{dir: filepath.Join(home, "Library/LaunchAgents"), id: appID + instanceSuffix(o.SSH), command: []string{exe, "--hidden"}}
	if o.SSH == "" {
		hub = NewHub(func() *exec.Cmd { return localBridge(o.Bridge, home) }, windows, settings)
		hub.files.site, hub.files.clip, hub.reveal = localSite{}, macClipboard{}, reveal
	} else {
		remote, bundle := SSH{o.SSH, o.Bridge}, NewBundle(remoteFiles)
		hub = NewHub(func() *exec.Cmd { return remote.Connect(bundle) }, windows, settings)
		useSSH(hub, remote, bundle, macClipboard{})
		auto.command = []string{exe, "--ssh", o.SSH, "--hidden"}
	}
	if err := auto.Refresh(); err != nil {
		log.Printf("更新登录时启动失败：%v", err)
	}
	windows.Connect(hub, auto, home)

	app.HandleStream("main", func(c *application.StreamConn) {
		hub.AttachMain(c, map[string]any{"t": "shell", "selftest": "", "started": started.UnixMilli()})
		defer hub.main.Detach(c)
		receive(c, hub.FromMain)
	})
	app.HandleStream("dock", func(c *application.StreamConn) {
		hub.AttachDock(c)
		defer hub.dock.Detach(c)
		receive(c, hub.FromDock)
	})

	hub.Open(o.Folder)
	if err := hub.Connect(); err != nil && o.SSH == "" {
		log.Fatal(err)
	}
	go hub.Run()
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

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
