package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const appID = "com.gslvly.deck"

// AutoStart 是登录时启动，写在 ~/Library/LaunchAgents 里。不用系统的「登录项」接口：它不能带参数，每次都会弹出主窗口。
// 开没开以那个文件在不在为准，不另外记。
type AutoStart struct {
	dir     string
	id      string   // 连不同主机的各有一份
	command []string // 登录后运行什么
}

func (a *AutoStart) path() string { return filepath.Join(a.dir, a.id+".plist") }

func (a *AutoStart) Enabled() bool {
	_, err := os.Stat(a.path())
	return err == nil
}

func (a *AutoStart) Set(on bool) error {
	if on {
		return a.write()
	}
	if err := os.Remove(a.path()); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Refresh 在启动时调用：开着的话重写命令，程序换了位置也还能用。
func (a *AutoStart) Refresh() error {
	if !a.Enabled() {
		return nil
	}
	return a.write()
}

func (a *AutoStart) write() error {
	var args strings.Builder
	for _, arg := range a.command {
		var b bytes.Buffer
		if err := xml.EscapeText(&b, []byte(arg)); err != nil {
			return err
		}
		args.WriteString("<string>" + b.String() + "</string>")
	}
	if err := os.MkdirAll(a.dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(a.path(), []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>`+a.id+`</string>
<key>ProgramArguments</key><array>`+args.String()+`</array>
<key>RunAtLoad</key><true/>
<key>ProcessType</key><string>Interactive</string>
</dict></plist>
`), 0o644)
}
