// Package deckweb 只做一件事：把界面、图标和自带的 Linux 版 deck 打包进去。go:embed 够不着上层文件夹，所以留在根目录。
package deckweb

import "embed"

// Pages 是界面，在 ui/dist 下面。
//
//go:embed all:ui/dist
var Pages embed.FS

// Icon 是程序图标。
//
//go:embed assets/icon.png
var Icon []byte

// Remote 是自带的 Linux 版 deck，由 scripts/remote.sh 生成。直接 go build 的里面是空的，那就用服务器上现有的。
//
//go:embed all:remote
var Remote embed.FS
