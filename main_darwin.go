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
	dir := filepath.Join(home, "Library/Application Support/Deck")
	servers, vault, bundle := &Servers{path: filepath.Join(dir, "servers.json")}, Vault{"Deck"}, NewBundle(remoteFiles)
	settings := LoadSettings(filepath.Join(dir, settingsName(o.SSH)))
	var far Target
	if o.SSH != "" {
		far = target(o.SSH, servers, vault, home)
	}
	windows = NewWindows(app, settings, windowTitle(far.Label), far.Row, o.Hidden)
	auto := &AutoStart{dir: filepath.Join(home, "Library/LaunchAgents"), id: appID + instanceSuffix(o.SSH), command: []string{exe, "--hidden"}}
	if o.SSH == "" {
		hub = NewHub(program(func() *exec.Cmd { return localBridge(o.Bridge, home) }), windows, settings)
		hub.files.site, hub.files.clip, hub.reveal = localSite{}, macClipboard{}, reveal
	} else {
		hub = NewHub(far.bridge(o.Bridge, bundle), windows, settings)
		far.wire(hub, bundle, macClipboard{})
		auto.command = []string{exe, "--ssh", o.SSH, "--hidden"}
	}
	if err := auto.Refresh(); err != nil {
		log.Printf("更新登录时启动失败：%v", err)
	}
	windows.Connect(hub, auto)
	windows.home = home
	places := &Places{
		Self: o.SSH, Here: Here{"这台 Mac", "本机"}, Home: home, Servers: servers, Vault: vault, Bundle: bundle,
		KeyDirs: func() []KeyDir { return []KeyDir{{filepath.Join(home, ".ssh"), "这台 Mac"}} }, Pick: windows.pickFile, Open: openHost,
		Moved: func(old, id string) {
			moveSettings(func(id string) string { return filepath.Join(dir, settingsName(id)) }, old, id)
		},
		Redial: hub.link.Retry, Reply: hub.reply, Say: func(line []byte) { hub.main.Send(line) }, Next: hub.FromMain,
	}

	app.HandleStream("main", func(c *application.StreamConn) {
		hub.AttachMain(c, map[string]any{"t": "shell", "selftest": "", "started": started.UnixMilli()})
		defer hub.main.Detach(c)
		receive(c, places.FromMain)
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
