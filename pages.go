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

// receive 逐条交出页面发来的消息，页面刷新或窗口关闭时返回。
func receive(c *application.StreamConn, fn func([]byte)) {
	defer c.Close()
	for {
		msg, err := c.Receive()
		if err != nil {
			return
		}
		fn(msg)
	}
}
