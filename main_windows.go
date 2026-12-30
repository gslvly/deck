package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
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
	// 从右键启动时当前目录就是那个文件夹，不离开的话它会一直删不掉、改不了名
	if err := os.Chdir(filepath.Dir(exe)); err != nil {
		log.Print(err)
	}

	given := o // 写进注册表的命令只带命令行给过的，其余的以后仍从 config.json 读
	if o, err = o.withConfig(filepath.Join(filepath.Dir(exe), "config.json")); err != nil {
		errorBox("Deck", err.Error())
		os.Exit(1)
	}

	assets, err := fs.Sub(dist, "ui/dist")
	if err != nil {
		log.Fatal(err)
	}
	opts := application.Options{
		Name:   "Deck",
		Icon:   iconPNG,
		Assets: application.AssetOptions{Handler: application.BundledAssetFileServer(assets)},
	}
	// 主窗口藏起来后终端还要照常处理输出，不能让浏览器内核降速
	opts.Windows.AdditionalBrowserArgs = []string{"--disable-background-timer-throttling", "--disable-renderer-backgrounding"}
	guard := &FocusGuard{}
	var windows *Windows
	opts.Windows.WndProcInterceptor = func(hwnd uintptr, msg uint32, wParam, lParam uintptr) (uintptr, bool) {
		if windows != nil && (windows.move.Intercept(hwnd, msg, wParam) || windows.out.Intercept(msg)) {
			return 0, true
		}
		return guard.Intercept(hwnd, msg, wParam, lParam)
	}
	settingsPath := filepath.Join(os.Getenv("APPDATA"), "DeckWeb", settingsName(""))
	logPath := filepath.Join(filepath.Dir(settingsPath), "deck.log")
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	inWSL := func(folder string) string { return folderToOpen(folder, o.Distro) }

	var hub *Hub
	opts.SingleInstance = &application.SingleInstanceOptions{
		UniqueID: "deck",
		OnSecondInstanceLaunch: func(d application.SecondInstanceData) {
			if len(d.Args) > 1 {
				if again, err := parseOptions(d.Args[1:]); err == nil {
					if again.Hidden {
						return // 自启碰上已经开着的，不用弹窗口
					}
					hub.Arrive(again, inWSL)
				}
			}
			windows.ShowMain()
		},
	}
	menuRoot, startRoot := explorerRoot, autoStartRoot
	if o.Selftest == "" {
		letFirstFocus()
		setAppID("Deck.Desktop") // 任务栏上固定的图标也是这个，不然会多出一个按钮
	} else {
		opts.SingleInstance.UniqueID = "deck-web-selftest-" + o.Part // 不能转给用户正在用的
		menuRoot, startRoot = explorerTestRoot, autoStartTestRoot
		o.Background = true
		time.AfterFunc(80*time.Second, func() { os.Exit(3) }) // 脚本没来得及收尾时自己退出
		// 窗口被盖住也照常渲染，否则测不准
		opts.Windows.DisabledFeatures = []string{"CalculateNativeWinOcclusion"}
		opts.Windows.WebviewUserDataPath = os.TempDir() + `\deck-web-selftest-` + o.Part
		settingsPath, logPath = o.Selftest+".settings", o.Selftest+".log"
	}
	opts.Logger = startLog(logPath)

	dir, vault := filepath.Dir(settingsPath), Vault{"Deck"}
	if o.Selftest != "" {
		vault.service = "DeckWebSelfTest"
	}
	servers := &Servers{path: filepath.Join(dir, "servers.json")}
	settings := LoadSettings(settingsPath)
	keepFocus()
	app := application.New(opts)
	windows = NewWindows(app, settings, guard, o.Background, o.Hidden)
	launch := program(func() *exec.Cmd {
		args := []string{"-d", o.Distro, "--cd", "~", "--exec", o.Bridge, "bridge"}
		if o.Selftest != "" { // 默认的 socket 和临时目录留给用户正在用的
			crew := "/tmp/deck-web-secretary" // 秘书待的地方和设置，不碰真的 claude
			if o.Part == "places" {
				crew = "/tmp/deck-web-places/secretary"
			}
			args = append(args, "--socket", fmt.Sprintf("/tmp/deck-web-%d.sock", os.Getpid()), "--trash=/tmp/deck-web-trash",
				"--claude="+crew+"/claude", "--secretary="+crew+"/home", "--claude-config="+crew+"/config")
		}
		cmd := exec.Command("wsl.exe", args...)
		hideConsole(cmd)
		return cmd
	})
	hub = NewHub(windows, settings)
	clip, look := &Clipboard{FileClipboard: winClipboard{}}, reveal
	if o.Selftest != "" {
		clip.FileClipboard, look = &memClipboard{}, revealNothing
	}
	here := Here{o.Distro, "WSL"}
	local := hub.NewMachine(About{Label: here.Name, Kind: here.Kind}, launch, settings)
	local.files.site, local.files.clip, local.reveal = wslSite{o.Distro}, clip, look
	local.files.shell = wslShell{o.Distro}
	hub.lifter, windows.out.tell = windows.out, hub.Dragging
	hub.fleet.SetHere(local)
	garage := &Garage{Hub: hub, Servers: servers, Vault: vault, Bundle: NewBundle(remoteFiles), Looks: &Looks{Servers: servers, Settings: settings}, Clip: clip, Home: home, Dir: dir}
	hub.fleet.Make = garage.Make

	explorer := &ExplorerMenu{root: menuRoot, command: given.openCommand(exe), icon: exe}
	auto := &AutoStart{root: startRoot, command: given.startCommand(exe)}
	if err := explorer.Refresh(); err != nil {
		log.Printf("更新右键菜单失败：%v", err)
	}
	if err := errors.Join(auto.Sweep(), auto.Refresh()); err != nil {
		log.Printf("更新开机自启失败：%v", err)
	}
	windows.Connect(hub, explorer, auto)

	windows.home = home
	places := garage.Places(here)
	places.Pick = windows.pickFile
	places.KeyDirs = func() []KeyDir {
		return append([]KeyDir{{filepath.Join(home, ".ssh"), "Windows"}}, wslKeyDirs(`\\wsl.localhost\`+o.Distro)...)
	}
	fromMain := places.FromMain
	if o.Selftest != "" {
		test := &SelfTest{path: o.Selftest, windows: windows, hub: hub, start: given.command, explorer: explorerTest{explorer, filepath.Dir(settingsPath)}, auto: autoStartTest{auto}, next: places.FromMain}
		windows.move.mouse, windows.out.mouse = test.mouse, test.mouse
		fromMain = test.FromMain
	}
	serve(app, "main", func(w *Wire) {
		hub.AttachMain(w, map[string]any{"t": "shell", "selftest": o.Part, "started": started.UnixMilli()})
		defer hub.main.Detach(w)
		w.Each(fromMain)
	})
	serve(app, "dock", func(w *Wire) {
		hub.AttachDock(w)
		defer hub.dock.Detach(w)
		w.Each(hub.FromDock)
	})

	go sweepDownloads()
	hub.Restore()
	hub.Arrive(o, inWSL)
	if err := local.Connect(); err != nil {
		log.Fatal(err)
	}
	go hub.Run()
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// wslShell 在 WSL 里跑一段脚本。
type wslShell struct{ distro string }

func (s wslShell) Start(script string, said io.Writer) (*Proc, error) {
	cmd := exec.Command("wsl.exe", "-d", s.distro, "--cd", "~", "--exec", "sh", "-c", script)
	hideConsole(cmd)
	return startCmd(cmd, said)
}
