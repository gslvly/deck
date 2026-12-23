//go:build windows || darwin

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// addHosts 加一个「连接 SSH 主机」子菜单，列出 ~/.ssh/config 里的。点了另开一个窗口，已经开着就切过去。
func addHosts(menu *application.Menu, hub *Hub, home, self string) {
	hosts := sshHosts(home)
	if len(hosts) == 0 && self == "" {
		return
	}
	sub := menu.AddSubmenu("连接 SSH 主机")
	add := func(name, host string) {
		sub.Add(name).SetEnabled(host != self).OnClick(func(*application.Context) {
			go func() {
				if err := openHost(host); err != nil {
					hub.Tell("打不开 "+name, err.Error())
				}
			}()
		})
	}
	if self != "" {
		add("不经 SSH", "")
		sub.AddSeparator()
	}
	for _, h := range hosts {
		add(h, h)
	}
}

// useSSH 让 hub 连 o.SSH 那台：断线重连、装 deck、传文件、剪贴板。
func useSSH(hub *Hub, s SSH, b *Bundle, clip FileClipboard) {
	hub.link.Host = s.Host
	hub.link.Install = func(arch string) error { return b.Install(s, arch) }
	courier := &Courier{run: s.Command, dir: filepath.Join(os.TempDir(), "deck"+instanceSuffix(s.Host)), stage: func() (dir string, err error) {
		err = hub.bridge.Call("stage", nil, &dir)
		return dir, err
	}}
	site := sshSite{s.Host, courier.Upload}
	fetch := func(ctx context.Context, path string) (string, error) { return courier.Fetch(ctx, path) }
	hub.files.site = site
	hub.files.clip = &sshClipboard{desktop: clip, site: site, fetch: fetch, tell: hub.Tell}
	hub.reveal = func(string, bool) error { return errors.New("它在 " + s.Host + " 上，不在这台电脑上") }
}
