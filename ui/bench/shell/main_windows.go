// 测量染色用的窗口：和 Deck 一样用 Wails 从 embed 里提供页面，开着遥控端口。不抢焦点，标准输入一断就退出。
package main

import (
	"embed"
	"io"
	"io/fs"
	"log"
	"os"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:dist
var dist embed.FS

const wsExNoActivate = 0x08000000

// 用法：shell.exe <遥控端口> <浏览器数据目录>
func main() {
	assets, err := fs.Sub(dist, "dist")
	if err != nil {
		log.Fatal(err)
	}
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	}()
	time.AfterFunc(10*time.Minute, func() { os.Exit(3) })
	opts := application.Options{
		Name:   "染色测量",
		Assets: application.AssetOptions{Handler: application.BundledAssetFileServer(assets)},
	}
	opts.Windows.AdditionalBrowserArgs = []string{
		"--disable-background-timer-throttling", "--disable-renderer-backgrounding", "--remote-debugging-port=" + os.Args[1],
	}
	opts.Windows.DisabledFeatures = []string{"CalculateNativeWinOcclusion"} // 被盖住也照常渲染，否则测不准
	opts.Windows.WebviewUserDataPath = os.Args[2]
	app := application.New(opts)
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "染色测量", Width: 1000, Height: 800,
		Windows: application.WindowsWindow{Theme: application.Dark, ExStyle: wsExNoActivate},
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
