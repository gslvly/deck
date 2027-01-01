package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"deckweb/shell/prefs"
	"deckweb/shell/proc"
	"deckweb/shell/server"
	"deckweb/shell/testkit"
	"deckweb/sshtest"

	"github.com/zalando/go-keyring"
)

func TestServers(t *testing.T) {
	l := &server.Servers{Path: filepath.Join(t.TempDir(), "子", "servers.json")}
	if l.List() != nil {
		t.Fatal("还没有文件")
	}
	a, b := server.Server{Host: "a", Port: 22, User: "me"}, server.Server{Host: "::1", Port: 2222, User: "you@corp", Name: "六"}
	if a.ID() != "ssh://me@a:22" || b.ID() != "ssh://you%40corp@[::1]:2222" || b.Label() != "六" || a.Label() != "a" {
		t.Fatal(a.ID(), b.ID())
	}
	_ = l.Save(a, "")
	_ = l.Save(b, "")
	moved := a
	moved.Port = 23
	_ = l.Save(moved, a.ID())
	if got := l.List(); !reflect.DeepEqual(got, []server.Server{moved, b}) {
		t.Fatal("改了要留在原位", got)
	}
	_ = l.Save(b, moved.ID())
	if got := l.List(); !reflect.DeepEqual(got, []server.Server{b}) {
		t.Fatal("改成一样的只留一个", got)
	}
	_ = l.Remove(b.ID())
	if len(l.List()) != 0 {
		t.Fatal(l.List())
	}
	_ = os.WriteFile(l.Path, []byte("坏了"), 0o600)
	if err := l.Save(a, ""); err == nil || testkit.ReadFile(l.Path) != "坏了" {
		t.Fatal("读不懂的文件不能盖掉", err)
	}
}

func TestServerCheck(t *testing.T) {
	s, err := server.Server{Host: " [::1] ", User: " me "}.Check()
	if err != nil || s.Host != "::1" || s.Port != 22 || s.User != "me" {
		t.Fatal(s, err)
	}
	for _, bad := range []server.Server{{User: "me"}, {Host: "a b", User: "me"}, {Host: "a", Port: 70000, User: "me"}, {Host: "a"}} {
		if _, err := bad.Check(); err == nil {
			t.Fatal(bad)
		}
	}
}

// newPlaces 接一个临时的，opened 记着连进来过哪些。
func newPlaces(t *testing.T) (p *Places, opened *[]string, steps *[]string) {
	t.Helper()
	keyring.MockInit()
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	_, _ = w.Write([]byte("#!/bin/sh\necho Claude Code\n"))
	_ = w.Close()
	files := fstest.MapFS{"remote/deck-linux-amd64.gz": {Data: z.Bytes()}, "remote/deck-linux-arm64.gz": {Data: z.Bytes()}}
	opened, steps = &[]string{}, &[]string{}
	var joined []string
	servers := &server.Servers{Path: filepath.Join(t.TempDir(), "servers.json")}
	p = &Places{
		Servers: servers, Looks: &Looks{Servers: servers, Settings: prefs.Load(filepath.Join(t.TempDir(), "settings.json"))}, Vault: server.Vault{Service: "test"}, Bundle: NewBundle(files), Home: t.TempDir(),
		Joined: func() []string { return joined },
		Saved: func(old, id string) {
			joined = []string{id}
			if old != "" {
				id = old + " → " + id
			}
			*opened = append(*opened, id)
		},
		Close: func(id string) { *opened = append(*opened, "断开 "+id) },
		Say: func(line []byte) {
			var e struct{ Step string }
			_ = json.Unmarshal(line, &e)
			*steps = append(*steps, e.Step)
		},
	}
	return p, opened, steps
}

func TestPlacesConnect(t *testing.T) {
	if _, err := os.Stat("/usr/bin/sha256sum"); err != nil {
		t.Skip("要在 Linux 上冒充服务器")
	}
	p, opened, steps := newPlaces(t)
	far := &sshtest.Server{Password: "对"}
	s := openServer(t, far)
	key := s.HostKey
	s.HostKey = "" // 页面不会带这个，带了也不能信
	ask := func(r placeRequest) (connected, error) {
		t.Helper()
		*steps = nil
		r.Method = "place:connect"
		got, err := p.handle(r)
		c, _ := got.(connected)
		return c, err
	}

	got, err := ask(placeRequest{Server: s, Secret: "对"})
	if err != nil || got.Trust == nil || got.Trust.Key != key || got.Trust.Changed || !strings.HasPrefix(got.Trust.Print, "SHA256:") {
		t.Fatal("第一次要先确认指纹", got, err)
	}
	if _, err = ask(placeRequest{Server: s, Secret: "错", Trust: key}); err == nil || len(p.Servers.List()) != 0 {
		t.Fatal("没连上就不该存", err)
	}
	if got, err = ask(placeRequest{Server: s, Secret: "对", Trust: key}); err != nil || got.Trust != nil {
		t.Fatal(got, err)
	}
	if want := []string{"login", "check", "install", "open"}; !reflect.DeepEqual(*steps, want) {
		t.Fatal(*steps)
	}
	if _, err := os.Stat(filepath.Join(far.Home, ".local/bin/deck")); err != nil {
		t.Fatal("没装上", err)
	}
	id := s.ID()
	if !reflect.DeepEqual(*opened, []string{id}) {
		t.Fatal(*opened)
	}
	if raw := testkit.ReadFile(p.Servers.Path); strings.Contains(raw, "对") || !strings.Contains(raw, key) {
		t.Fatal("密码不能写进文件", raw)
	}

	// 再连：装过了就直接打开。修改时不重填密码，用存着的
	s.Name = "测试机"
	if _, err = ask(placeRequest{Server: s, Place: id}); err != nil || !reflect.DeepEqual(*steps, []string{"login", "check", "open"}) {
		t.Fatal(*steps, err)
	}
	if got := (*opened)[len(*opened)-1]; got != id+" → "+id {
		t.Fatal("要说清是改过的", got)
	}
	list := string(mustJSON(p.list()))
	for _, want := range []string{`"label":"测试机"`, `"look":1,"joined":true`, `"hosts":[]`} {
		if !strings.Contains(list, want) {
			t.Fatal(list)
		}
	}

	// 存着的，窗口自己连得上
	aim := target(id, p.Servers, p.Vault)
	if out, err := proc.Output(aim.Line, "echo 好", nil); out != "好\n" || err != nil || aim.Label != "测试机" {
		t.Fatal(out, err, aim)
	}
	// 服务器换了钥匙：不连，编辑时说明白是变了
	old, _ := p.Servers.Find(id)
	old.HostKey = server.KeyLine(sshtest.NewKey().PublicKey())
	_ = p.Servers.Save(old, id)
	if got, err = ask(placeRequest{Server: s, Place: id}); err != nil || got.Trust == nil || !got.Trust.Changed {
		t.Fatal(got, err)
	}
	if _, err := p.handle(placeRequest{Method: "place:remove", Place: id}); err != nil || len(p.Servers.List()) != 0 || (*opened)[len(*opened)-1] != "断开 "+id {
		t.Fatal(err)
	}
	if secret, err := p.Vault.Get(id); secret != "" || err != nil {
		t.Fatal("密码没跟着删", err)
	}
	if _, _, err := aim.Line.(*server.Direct).Find(); err == nil {
		t.Fatal("移除了还能连")
	}
}

func TestPlacesPassphrase(t *testing.T) {
	p, _, _ := newPlaces(t)
	file, pub := testkit.NewKeyFile(t, "口令")
	s := openServer(t, &sshtest.Server{Key: pub})
	s.Key = file
	got, err := p.handle(placeRequest{Method: "place:connect", Server: s, Trust: s.HostKey})
	if c, ok := got.(connected); err != nil || !ok || !c.Passphrase {
		t.Fatal("该问口令", got, err)
	}
}

func TestPlacesCancelAndNext(t *testing.T) {
	p, _, _ := newPlaces(t)
	far := &sshtest.Server{Password: "对"}
	s := openServer(t, far)
	far.Freeze(true)
	replied := make(chan error, 1)
	p.Reply = func(_ json.RawMessage, _ any, err error) { replied <- err }
	var passed string
	p.Next = func(line []byte) { passed = string(line) }
	p.FromMain([]byte(`{"m":"spawn"}`))
	if passed != `{"m":"spawn"}` {
		t.Fatal("别的请求要转下去")
	}
	p.FromMain(mustJSON(map[string]any{"id": 1, "m": "place:connect", "server": s, "secret": "对"}))
	testkit.Eventually(t, "在连", func() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.cancel != nil })
	p.FromMain([]byte(`{"m":"place:cancel"}`))
	if err := <-replied; err == nil {
		t.Fatal(errors.New("取消了却说连上了"))
	}
}

func TestMoveSettings(t *testing.T) {
	dir := t.TempDir()
	name := func(id string) string { return filepath.Join(dir, id) }
	testkit.WriteFile(t, name("旧"), "一")
	moveSettings(name("旧"), name("新"))
	testkit.WriteFile(t, name("旧"), "二")
	moveSettings(name("旧"), name("新"))
	if testkit.ReadFile(name("新")) != "一" {
		t.Fatal("已经有的不能盖掉")
	}
}
