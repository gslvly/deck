package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Target 是要连的一台服务器：打字、装 deck 走 Line，传文件走 Files。
type Target struct {
	ID    string // --ssh 后面写的
	Label string
	Line  Remote
	Files Remote
}

// target 找出 id 是哪台：在 Deck 里添加的由 Deck 自己连，别的交给系统的 ssh。
func target(id string, servers *Servers, vault Vault) Target {
	s, ok := servers.Find(id)
	if !ok {
		return Target{id, id, SSH{id}, SSH{id}}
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
	return Target{id, s.Label(), &Direct{find: find, idle: time.Minute}, &Direct{find: find, idle: 5 * time.Minute}}
}

// close 断开还留着的连接。系统的 ssh 每次自己连，不用管。
func (t Target) close() { t.each((*Direct).Close) }

// rest 只断开没在用的，正在传的文件接着传。
func (t Target) rest() { t.each((*Direct).Rest) }

func (t Target) each(do func(*Direct)) {
	for _, r := range []Remote{t.Line, t.Files} {
		if d, ok := r.(*Direct); ok {
			do(d)
		}
	}
}

// Garage 造服务器的机器：断线重连、装 deck、传文件、剪贴板都接好。
type Garage struct {
	Hub     *Hub
	Servers *Servers
	Vault   Vault
	Bundle  *Bundle
	Looks   *Looks
	Clip    *Clipboard
	Home    string
	Dir     string // 每台的工作台存在这里面，见 settingsName
}

func (g *Garage) Make(id string) *Machine {
	far := target(id, g.Servers, g.Vault)
	about := About{ID: id, Label: far.Label, Kind: "SSH", Look: g.Looks.Of(id, sshHosts(g.Home))}
	var m *Machine
	launch := func(said io.Writer) (*Proc, error) {
		return far.Line.Start(connectScript(g.Bundle, m.link.Upgrading()), said)
	}
	m = g.Hub.NewMachine(about, launch, LoadSettings(g.settings(id)))
	m.link.Install = func(arch string) error { return g.Bundle.Install(far.Line, arch) }
	courier := &Courier{remote: far.Files, dir: downloads(id), stage: func() (dir string, err error) {
		err = m.bridge.Call("stage", nil, &dir)
		return dir, err
	}}
	site := sshSite{id, func(files []string) ([]string, error) {
		job := g.Hub.jobs.Start(&Job{Name: uploadName(files), To: id})
		defer g.Hub.jobs.Finish(job)
		return courier.Upload(job.ctx, files, job)
	}}
	fetch := func(ctx context.Context, path string) (string, error) { return courier.Fetch(ctx, path) }
	m.files.site, m.files.shell, m.files.promise = site, far.Files, courier.Promise
	m.files.clip = &sshClipboard{desktop: g.Clip, site: site, fetch: fetch, tell: g.Hub.Tell}
	m.reveal = func(string, bool) error {
		return errors.New("它在 " + m.About().Label + " 上，不在这台电脑上")
	}
	m.release, m.rest = far.close, far.rest
	return m
}

// uploadName 是传上去的这几个文件叫什么。
func uploadName(files []string) string {
	name := filepath.Base(files[0])
	if len(files) > 1 {
		name += fmt.Sprintf(" 等 %d 个", len(files))
	}
	return name
}

func (g *Garage) settings(id string) string { return filepath.Join(g.Dir, settingsName(id)) }

// Places 是「在哪干活」的列表，Here、KeyDirs、Pick 由 main 补上。
func (g *Garage) Places(here Here) *Places {
	return &Places{
		Here: here, Home: g.Home, Servers: g.Servers, Vault: g.Vault, Bundle: g.Bundle, Looks: g.Looks,
		Joined: func() []string { return g.Hub.settings.Get().Joined },
		Open:   g.Hub.Join, Close: g.Hub.Leave, Saved: g.saved, Styled: g.styled,
		Reply: g.Hub.reply, Say: func(line []byte) { g.Hub.main.Send(line) }, Next: g.Hub.FromMain,
	}
}

// saved 是连上并存好了一台：连进窗口里。改过的，跟着地址走的设置也搬过去；还没连上的用新的再连一次。
func (g *Garage) saved(old, id string) {
	if old != "" && old != id {
		moveSettings(g.settings(old), g.settings(id))
		g.Hub.Moved(old, id)
		return
	}
	if m := g.Hub.fleet.Find(id); m != nil {
		g.styled(id)
		m.link.Retry()
		return
	}
	g.Hub.Join(id)
}

// styled 是名字或者外观改了。
func (g *Garage) styled(id string) {
	if m := g.Hub.fleet.Find(id); m != nil {
		label := id
		if s, ok := g.Servers.Find(id); ok {
			label = s.Label()
		}
		m.Restyle(label, g.Looks.Of(id, nil))
	}
}

// moveSettings 把 old 里跟着地址走的设置给 to 用一份，工作台不用重新添加。
func moveSettings(old, to string) {
	if _, err := os.Stat(to); err == nil {
		return
	}
	if raw, err := os.ReadFile(old); err == nil {
		_ = os.WriteFile(to, raw, 0o600)
	}
}

// strays 是连着却不在配置里的主机，用 --ssh 连进来的。
func strays(joined, hosts []string, servers *Servers) []string {
	return slices.DeleteFunc(slices.Clone(joined), func(id string) bool {
		_, ok := servers.Find(id)
		return ok || slices.Contains(hosts, id)
	})
}
