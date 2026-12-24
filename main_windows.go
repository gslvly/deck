package main

import (
	"fmt"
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

	installed := filepath.Join(filepath.Dir(exe), "config.json")
	given := o // 写进注册表的命令只带命令行给过的，其余的以后仍从 config.json 读
	if o, err = o.withConfig(installed); err != nil {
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
	opts.Windows.WndProcInterceptor = guard.Intercept
	settingsPath := filepath.Join(os.Getenv("APPDATA"), "DeckWeb", settingsName(o.SSH))
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	place := func(folder string) string { // 命令行里给的文件夹，在那头叫什么
		if o.SSH != "" {
			return folder
		}
		return folderToOpen(folder, o.Distro)
	}

	var hub *Hub
	var windows *Windows
	opts.SingleInstance = &application.SingleInstanceOptions{
		UniqueID: "deck" + instanceSuffix(o.SSH),
		OnSecondInstanceLaunch: func(d application.SecondInstanceData) {
			if len(d.Args) > 1 {
				if again, err := parseOptions(d.Args[1:]); err == nil {
					if again.Hidden {
						return // 自启碰上已经开着的，不用弹窗口
					}
					hub.Open(place(again.Folder))
				}
			}
			windows.ShowMain()
		},
	}
	menuRoot, startRoot := explorerRoot, autoStartRoot
	if o.Selftest == "" {
		letFirstFocus()
		setAppID("Deck.Desktop" + instanceSuffix(o.SSH)) // 任务栏上固定的图标也是这个，不然会多出一个按钮
	} else {
		opts.SingleInstance.UniqueID = "deck-web-selftest-" + o.Part // 不能转给用户正在用的
		menuRoot, startRoot = explorerTestRoot, autoStartTestRoot
		o.Background = true
		time.AfterFunc(80*time.Second, func() { os.Exit(3) }) // 脚本没来得及收尾时自己退出
		// 窗口被盖住也照常渲染，否则测不准
		opts.Windows.DisabledFeatures = []string{"CalculateNativeWinOcclusion"}
		opts.Windows.WebviewUserDataPath = os.TempDir() + `\deck-web-selftest-` + o.Part
		settingsPath = o.Selftest + ".settings"
	}

	dir, vault := filepath.Dir(settingsPath), Vault{"Deck"}
	if o.Selftest != "" {
		vault.service = "DeckWebSelfTest"
	}
	servers := &Servers{path: filepath.Join(dir, "servers.json")}
	settings := LoadSettings(settingsPath)
	var far Target
	if o.SSH != "" {
		far = target(o.SSH, servers, vault, home)
	}
	keepFocus()
	app := application.New(opts)
	windows = NewWindows(app, settings, guard, windowTitle(far.Label), far.Row, o.Background, o.Hidden)
	bundle := NewBundle(remoteFiles)
	launch := program(func() *exec.Cmd {
		args := []string{"-d", o.Distro, "--cd", "~", "--exec", o.Bridge, "bridge"}
		if o.Selftest != "" { // 默认的 socket 和临时目录留给用户正在用的
			args = append(args, "--socket", fmt.Sprintf("/tmp/deck-web-%d.sock", os.Getpid()), "--trash=/tmp/deck-web-trash")
		}
		cmd := exec.Command("wsl.exe", args...)
		hideConsole(cmd)
		return cmd
	})
	if o.SSH != "" {
		launch = far.bridge(o.Bridge, bundle)
	}
	hub = NewHub(launch, windows, settings)
	hub.files.site, hub.files.clip, hub.reveal = wslSite{o.Distro}, winClipboard{}, reveal
	if o.SSH != "" {
		far.wire(hub, bundle, winClipboard{})
	}
	if o.Selftest != "" {
		hub.files.clip, hub.reveal = &memClipboard{}, revealNothing
	}
	explorer := &ExplorerMenu{root: menuRoot, command: given.openCommand(exe), icon: exe}
	auto := &AutoStart{root: startRoot, name: autoStartName + instanceSuffix(o.SSH), command: given.startCommand(exe)}
	if o.SSH == "" {
		if err := explorer.Refresh(); err != nil {
			log.Printf("更新右键菜单失败：%v", err)
		}
	}
	if err := auto.Refresh(); err != nil {
		log.Printf("更新开机自启失败：%v", err)
	}
	windows.Connect(hub, explorer, auto)

	distro := o.Distro
	if distro == "" { // 连着服务器的窗口也列得出这台电脑
		c, _ := readConfig(installed)
		distro = c.Distro
	}
	windows.home = home
	places := &Places{
		Self: o.SSH, Here: Here{distro, "WSL"}, Home: home, Servers: servers, Vault: vault, Bundle: bundle,
		KeyDirs: func() []KeyDir {
			return append([]KeyDir{{filepath.Join(home, ".ssh"), "Windows"}}, wslKeyDirs(`\\wsl.localhost\`+distro)...)
		}, Pick: windows.pickFile, Open: openHost,
		Moved: func(old, id string) {
			moveSettings(func(id string) string { return filepath.Join(dir, settingsName(id)) }, old, id)
		},
		Redial: hub.link.Retry, Reply: hub.reply, Say: func(line []byte) { hub.main.Send(line) }, Next: hub.FromMain,
	}
	fromMain := places.FromMain
	if o.Selftest != "" {
		places.Open = openTest(o.Selftest)
		fromMain = (&SelfTest{path: o.Selftest, windows: windows, hub: hub, explorer: explorerTest{explorer, filepath.Dir(settingsPath)}, auto: autoStartTest{auto}, next: places.FromMain}).FromMain
	}
	app.HandleStream("main", func(c *application.StreamConn) {
		hub.AttachMain(c, map[string]any{"t": "shell", "selftest": o.Part, "started": started.UnixMilli()})
		defer hub.main.Detach(c)
		receive(c, fromMain)
	})
	app.HandleStream("dock", func(c *application.StreamConn) {
		hub.AttachDock(c)
		defer hub.dock.Detach(c)
		receive(c, hub.FromDock)
	})

	hub.Open(place(o.Folder))
	if err := hub.Connect(); err != nil && o.SSH == "" {
		log.Fatal(err)
	}
	go hub.Run()
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
