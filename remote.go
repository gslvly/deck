package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Target 是这个窗口要连的那台：打字、装 deck 走 Line，传文件走 Files。
type Target struct {
	ID    string // --ssh 后面写的
	Label string
	Row   int // 在列表里排第几，从 1 开始。右下角的几个入口按它往上摞，不叠在一起
	Line  Remote
	Files Remote
}

// target 找出 id 是哪台：在 Deck 里添加的由 Deck 自己连，别的交给系统的 ssh。
func target(id string, servers *Servers, vault Vault, home string) Target {
	s, ok := servers.Find(id)
	if !ok {
		hosts := sshHosts(home)
		row := slices.Index(hosts, id)
		if row < 0 {
			row = len(hosts)
		}
		return Target{id, id, len(servers.List()) + row + 1, SSH{id}, SSH{id}}
	}
	find := func() (Server, string, error) {
		s, ok := servers.Find(id)
		if !ok {
			return s, "", errors.New("这台服务器已经从 Deck 里移除了")
		}
		secret, err := vault.Get(id)
		if err != nil {
			return s, "", errors.New("取不出存着的密码：" + err.Error())
		}
		return s, secret, nil
	}
	row := slices.IndexFunc(servers.List(), func(x Server) bool { return x.ID() == id })
	return Target{id, s.Label(), row + 1, &Direct{find: find, idle: time.Minute}, &Direct{find: find, idle: 5 * time.Minute}}
}

// bridge 起那头的 bridge，path 见 connectScript。
func (t Target) bridge(path string, b *Bundle) Launch {
	return func(said io.Writer) (*Proc, error) { return t.Line.Start(connectScript(path, b), said) }
}

// wire 让 hub 连这台：断线重连、装 deck、传文件、剪贴板。
func (t Target) wire(hub *Hub, b *Bundle, clip FileClipboard) {
	hub.link.Host = t.Label
	hub.link.Install = func(arch string) error { return b.Install(t.Line, arch) }
	courier := &Courier{remote: t.Files, dir: filepath.Join(os.TempDir(), "deck"+instanceSuffix(t.ID)), stage: func() (dir string, err error) {
		err = hub.bridge.Call("stage", nil, &dir)
		return dir, err
	}}
	site := sshSite{t.ID, courier.Upload}
	fetch := func(ctx context.Context, path string) (string, error) { return courier.Fetch(ctx, path) }
	hub.files.site = site
	hub.files.clip = &sshClipboard{desktop: clip, site: site, fetch: fetch, tell: hub.Tell}
	hub.reveal = func(string, bool) error { return errors.New("它在 " + t.Label + " 上，不在这台电脑上") }
}
