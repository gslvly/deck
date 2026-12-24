package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
)

// Places 管「在哪干活」：列出这台电脑和各台服务器，添加、修改、移除服务器，切过去。
// 页面发来的 `place:` 开头的请求归它，其余的交给 Next。
type Places struct {
	Self    string // 这个窗口连的是哪台，空的是这台电脑
	Here    Here
	Home    string
	Servers *Servers
	Vault   Vault
	Bundle  *Bundle
	KeyDirs func() []KeyDir
	Pick    func() (string, error)            // 让用户选一个文件，没选是空的
	Open    func(id string) error             // 打开连 id 的窗口，空的是连这台电脑
	Moved   func(old, new string)             // 地址改了，跟着地址走的设置也搬过去
	Redial  func()                            // 这个窗口连的那台改过了，重新连
	Reply   func(json.RawMessage, any, error) // 回应页面的请求
	Say     func(line []byte)                 // 告诉页面进行到哪了
	Next    func([]byte)

	mu     sync.Mutex
	cancel context.CancelFunc // 停下正在连的
}

// Here 是不经 SSH 的那个。
type Here struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type placeRequest struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"m"`
	Place  string          `json:"place"` // 哪一台；修改时是改之前的
	Server Server          `json:"server"`
	Secret string          `json:"secret"`
	Trust  string          `json:"trust"` // 用户刚确认过的主机公钥
}

// place 是列表里的一台。
type place struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Server
}

// connected 是试着连一次的结果：Trust 要先确认指纹，Passphrase 要先给密钥的口令，都没有就是连上了。
type connected struct {
	Trust      *trust `json:"trust,omitempty"`
	Passphrase bool   `json:"passphrase,omitempty"`
}

type trust struct {
	Key     string `json:"key"`
	Print   string `json:"print"`
	Changed bool   `json:"changed"`
}

func (p *Places) FromMain(line []byte) {
	var r placeRequest
	if json.Unmarshal(line, &r) != nil || !strings.HasPrefix(r.Method, "place:") {
		p.Next(line)
		return
	}
	if r.Method == "place:cancel" {
		p.stop()
		return
	}
	go func() {
		result, err := p.handle(r)
		p.Reply(r.ID, result, err)
	}()
}

func (p *Places) handle(r placeRequest) (any, error) {
	switch r.Method {
	case "place:list":
		return p.list(), nil
	case "place:keys":
		return findKeys(p.KeyDirs()), nil
	case "place:pick":
		return p.Pick()
	case "place:open":
		return nil, p.Open(r.Place)
	case "place:remove":
		return nil, errors.Join(p.Servers.Remove(r.Place), p.Vault.Set(r.Place, ""))
	case "place:connect":
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		p.stop()
		p.mu.Lock()
		p.cancel = cancel
		p.mu.Unlock()
		return p.connect(ctx, r)
	}
	return nil, errors.New("没有这个请求：" + r.Method)
}

func (p *Places) stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cancel != nil {
		p.cancel()
	}
}

func (p *Places) list() any {
	list := []place{}
	for _, s := range p.Servers.List() {
		list = append(list, place{s.ID(), s.Label(), s})
	}
	hosts := sshHosts(p.Home)
	if hosts == nil {
		hosts = []string{}
	}
	return map[string]any{"self": p.Self, "here": p.Here, "servers": list, "hosts": hosts}
}

// connect 照填的试着连一次，缺 deck 就装上；都行了才存下来，再打开它的窗口。
func (p *Places) connect(ctx context.Context, r placeRequest) (any, error) {
	s, err := r.Server.check()
	if err != nil {
		return nil, err
	}
	old, editing := p.Servers.Find(r.Place)
	if s.HostKey = r.Trust; s.HostKey == "" && editing && old.address() == s.address() {
		s.HostKey = old.HostKey
	}
	secret := r.Secret
	if secret == "" && editing && old.Key == s.Key { // 修改时没重填，就用以前存的
		if secret, err = p.Vault.Get(r.Place); err != nil {
			return nil, err
		}
	}
	if s.Key == "" && secret == "" {
		return nil, errors.New("还没填密码")
	}

	line := &Direct{find: func() (Server, string, error) { return s, secret, nil }}
	defer line.Close()
	defer context.AfterFunc(ctx, line.Close)()
	var stranger *hostKeyError
	switch err := line.Dial(ctx, func() { p.step("login") }); {
	case errors.As(err, &stranger):
		return connected{Trust: &trust{stranger.line(), ssh.FingerprintSHA256(stranger.key), stranger.changed}}, nil
	case errors.Is(err, errPassphrase):
		return connected{Passphrase: true}, nil
	case err != nil:
		return nil, err
	}
	p.step("check")
	err = p.Bundle.Prepare(line, func() { p.step("install") })
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, errors.New("登录上了，但是没装好 deck：" + err.Error())
	}
	return connected{}, p.keep(s, secret, r.Place, editing)
}

// keep 存下来，打开它的窗口；改的就是这个窗口连的那台，就在这里重新连。
func (p *Places) keep(s Server, secret, old string, editing bool) error {
	id := s.ID()
	if err := p.Vault.Set(id, secret); err != nil {
		return errors.New("连上了，但是密码存不进系统的凭据库：" + err.Error())
	}
	if err := p.Servers.Save(s, old); err != nil {
		return err
	}
	if editing && old != id {
		_ = p.Vault.Set(old, "")
		p.Moved(old, id)
	}
	p.step("open")
	if id == p.Self {
		p.Redial()
		return nil
	}
	return p.Open(id)
}

func (p *Places) step(name string) {
	p.Say(mustJSON(map[string]any{"t": "place-step", "step": name}))
}

// moveSettings 把 dir 里跟着 old 的设置给 id 用一份，工作台不用重新添加。
func moveSettings(name func(id string) string, old, id string) {
	if _, err := os.Stat(name(id)); err == nil {
		return
	}
	if raw, err := os.ReadFile(name(old)); err == nil {
		_ = os.WriteFile(name(id), raw, 0o600)
	}
}
