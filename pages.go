//go:build windows || darwin

package main

import (
	"embed"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:ui/dist
var dist embed.FS

//go:embed assets/icon.png
var iconPNG []byte

// bodyColour 和 ui/src/base.css 的 --body 一样，页面还没画出来时不闪。
var bodyColour = application.NewRGB(15, 18, 24)

// serve 等叫 name 的页面连进来。open 每个页面调一次，断了重连不算。
func serve(app *application.App, name string, open func(*Wire)) {
	door := &WireDoor{name: name, open: open}
	app.HandleStream(name, func(c *application.StreamConn) { door.Serve(c) })
}
