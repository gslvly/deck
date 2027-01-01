package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"

	"deckweb/shell/server"

	"golang.org/x/crypto/ssh"
)

// Places 管「在哪干活」：列出这台电脑和各台服务器，添加、修改、移除服务器，连进窗口、从窗口里去掉。
// 页面发来的 `place:` 开头的请求归它，其余的交给 Next。
type Places struct {
	Here    Here
	Home    string
	Servers *server.Servers
	Vault   server.Vault
	Bundle  *Bundle
	Looks   *Looks
	KeyDirs func() []server.KeyDir
	Pick    func() (string, error)            // 让用户选一个文件，没选是空的
	Joined  func() []string                   // 窗口里有哪些
	Open    func(id string)                   // 连进窗口里，不等连上
	Close   func(id string)                   // 从窗口里去掉
	Saved   func(old, id string)              // 连上并存好了一台；修改的话 old 是改之前的
	Styled  func(id string)                   // 名字或者外观改了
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
	Server server.Server   `json:"server"`
	Secret string          `json:"secret"`
	Trust  string          `json:"trust"` // 用户刚确认过的主机公钥
	Look   int             `json:"look"`  // place:look：换成哪种外观
}

// place 是列表里的一台。
type place struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	server.Server
	Joined bool `json:"joined"`
}

// host 是 ~/.ssh/config 里的一台。
type host struct {
	ID     string `json:"id"`
	Look   int    `json:"look"`
	Joined bool   `json:"joined"`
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
		return server.FindKeys(p.KeyDirs()), nil
	case "place:pick":
		return p.Pick()
	case "place:open":
		if r.Place != "" {
			p.Open(r.Place)
		}
		return nil, nil
	case "place:close":
		p.Close(r.Place)
		return nil, nil
	case "place:look":
		look, err := p.Looks.Set(r.Place, r.Look)
		p.Styled(r.Place)
		return look, err
	case "place:remove":
		p.Close(r.Place) // 先断开，不然它发现自己被移除了，会报连不上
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
	joined, servers, hosts := p.Joined(), []place{}, []host{}
	names := server.Hosts(p.Home)
	looks := p.Looks.Preview(names) // 顺便给没有外观的服务器补上
	for _, s := range p.Servers.List() {
		servers = append(servers, place{s.ID(), s.Label(), s, slices.Contains(joined, s.ID())})
	}
	for _, id := range append(names, strays(joined, names, p.Servers)...) {
		hosts = append(hosts, host{id, looks[id], slices.Contains(joined, id)})
	}
	return map[string]any{"here": p.Here, "servers": servers, "hosts": hosts}
}

// connect 照填的试着连一次，缺 deck 就装上；都行了才存下来，再连进窗口里。
func (p *Places) connect(ctx context.Context, r placeRequest) (any, error) {
	s, err := r.Server.Check()
	if err != nil {
		return nil, err
	}
	old, editing := p.Servers.Find(r.Place)
	if s.HostKey = r.Trust; s.HostKey == "" && editing && old.Address() == s.Address() {
		s.HostKey = old.HostKey
	}
	if !slices.Contains(lookChoices, s.Look) { // 没选就照旧；新的存下来以后再分
		s.Look = old.Look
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

	line := &server.Direct{Find: func() (server.Server, string, error) { return s, secret, nil }}
	defer line.Close()
	defer context.AfterFunc(ctx, line.Close)()
	var stranger *server.HostKeyError
	switch err := line.Dial(ctx, func() { p.step("login") }); {
	case errors.As(err, &stranger):
		return connected{Trust: &trust{stranger.Line(), ssh.FingerprintSHA256(stranger.Key), stranger.Changed}}, nil
	case errors.Is(err, server.ErrPassphrase):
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

// keep 存下来，连进窗口里。
func (p *Places) keep(s server.Server, secret, old string, editing bool) error {
	id := s.ID()
	if err := p.Vault.Set(id, secret); err != nil {
		return errors.New("连上了，但是密码存不进系统的凭据库：" + err.Error())
	}
	if err := p.Servers.Save(s, old); err != nil {
		return err
	}
	if !editing {
		old = ""
	} else if old != id {
		_ = p.Vault.Set(old, "")
	}
	p.step("open")
	p.Saved(old, id)
	return nil
}

func (p *Places) step(name string) {
	p.Say(mustJSON(map[string]any{"t": "place-step", "step": name}))
}
