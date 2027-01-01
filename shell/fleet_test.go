package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"deckweb/shell/prefs"
	"deckweb/shell/proc"
	"deckweb/shell/server"
	"deckweb/shell/testkit"
	"deckweb/sshtest"

	"github.com/zalando/go-keyring"
)

// 冒充的 deck：收到什么记什么；开终端总是给 1 号，马上输出一句。
const fakeDeck = `#!/bin/sh
[ "$1" = bridge ] || { echo Claude Code; exit; }
printf '\002{"t":"ready","home":"%s","keep":true,"run":"%s","sessions":[%s]}\n' "$HOME" "$HOME" "$(cat "$HOME/sessions" 2>/dev/null)"
while read -r l; do
  echo "$l" >> "$HOME/log"
  id=$(printf '%s' "$l" | sed -n 's/.*"id":"\{0,1\}\([^",]*\).*/\1/p')
  case $l in
    *'"stat"'*) printf '\002{"id":"%s","r":{"path":"/w","exists":true,"dir":true}}\n' "$id" ;;
    *'"spawn"'*) echo '{"sid":1,"ws":"/w","cwd":"/w","alerts":[]}' > "$HOME/sessions"
      printf '\002{"id":"%s","r":{"sid":1,"cwd":"/w"}}\n\002{"t":"data","sid":1,"d":"在 %s","at":9}\n' "$id" "$HOME" ;;
    *'"list"'*) printf '\002{"id":%s,"r":"%s"}\n\002{"t":"fs","path":"%s"}\n' "$id" "$HOME" "$HOME" ;;
    *'"boom"'*) exit 1 ;;
  esac
done
`

// yard 是一个窗口和它能连的服务器。
type yard struct {
	t      *testing.T
	dir    string
	hub    *Hub
	garage *Garage
	places *Places
	page   *fakeConn
}

func newYard(t *testing.T) *yard {
	t.Helper()
	if _, err := os.Stat("/usr/bin/sha256sum"); err != nil {
		t.Skip("要在 Linux 上冒充服务器")
	}
	keyring.MockInit()
	y := &yard{t: t, dir: t.TempDir()}
	y.open()
	return y
}

// open 开窗口；再开一次就像退出后重新启动。
func (y *yard) open() {
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	_, _ = w.Write([]byte(fakeDeck))
	_ = w.Close()
	files := fstest.MapFS{"remote/deck-linux-amd64.gz": {Data: z.Bytes()}, "remote/deck-linux-arm64.gz": {Data: z.Bytes()}}
	settings := prefs.Load(filepath.Join(y.dir, "settings.json"))
	servers := &server.Servers{Path: filepath.Join(y.dir, "servers.json")}
	h, _ := newHub(proc.Program(nil), &fakeDesktop{}, settings)
	y.hub, y.page = h, &fakeConn{}
	y.garage = &Garage{Hub: h, Servers: servers, Vault: server.Vault{Service: "test"}, Bundle: NewBundle(files), Looks: &Looks{Servers: servers, Settings: settings}, Clip: &Clipboard{FileClipboard: &memClipboard{}}, Home: y.dir, Dir: y.dir}
	h.fleet.Make = y.garage.Make
	y.places = y.garage.Places(Here{"Ubuntu", "WSL"})
	h.AttachMain(y.page, map[string]any{"t": "shell"})
	y.t.Cleanup(func() { y.quit(h) })
}

// quit 断开所有的，等它们收摊，设置里记着的不动。
func (y *yard) quit(h *Hub) {
	for _, m := range h.fleet.List() {
		m.Close()
		m.bridge.Wait()
	}
}

func (y *yard) add(far *sshtest.Server, name, old string) (id string) {
	y.t.Helper()
	s := openServer(y.t, far)
	s.Name = name
	return y.connect(s, old)
}

func (y *yard) connect(s server.Server, old string) string {
	y.t.Helper()
	if got, err := y.places.handle(placeRequest{Method: "place:connect", Place: old, Server: s, Secret: "对", Trust: s.HostKey}); err != nil || got != (connected{}) {
		y.t.Fatal(got, err)
	}
	return s.ID()
}

type pushed struct {
	Sessions []sessionState
	Machines []machineState
	Current  string
}

func (y *yard) state() (s pushed) {
	y.t.Helper()
	if err := json.Unmarshal(y.hub.state(), &s); err != nil {
		y.t.Fatal(err)
	}
	return s
}

func (y *yard) wait(what string, ok func(pushed) bool) {
	y.t.Helper()
	testkit.Eventually(y.t, what, func() bool { return ok(y.state()) })
}

func (y *yard) on(id string) {
	y.t.Helper()
	y.wait("连上 "+id, func(s pushed) bool {
		return slices.ContainsFunc(s.Machines, func(m machineState) bool { return m.ID == id && m.State == stateOn })
	})
}

func (y *yard) send(m map[string]any) { y.hub.FromMain(mustJSON(m)) }

func (y *yard) saw(part string) {
	y.t.Helper()
	testkit.Eventually(y.t, part, func() bool { return y.page.has(part) })
}

func ids(s pushed) (list []string) {
	for _, m := range s.Machines {
		list = append(list, m.ID)
	}
	return list
}

func TestTwoServers(t *testing.T) {
	y := newYard(t)
	fars := []*sshtest.Server{{Password: "对"}, {Password: "对"}}
	a, b := y.add(fars[0], "甲", ""), y.add(fars[1], "乙", "")
	y.on(a)
	y.on(b)
	s := y.state()
	if !reflect.DeepEqual(ids(s), []string{"", a, b}) || s.Machines[0].Kind != "WSL" || s.Machines[1].Label != "甲" || s.Machines[1].Kind != "SSH" || s.Machines[1].Look != 1 || s.Machines[2].Look != 2 || s.Machines[0].State != stateJoining {
		t.Fatalf("%+v", s.Machines)
	}

	// 两台的终端都是 1 号，页面看到的不一样；打的字送到对的那台
	for i, id := range []string{a, b} {
		y.send(map[string]any{"id": 10 + i, "m": "shell:add", "at": id, "path": "/w"})
		y.saw(`{"at":"` + id + `","current":"","list":["/w"],"t":"workspaces"}`)
		y.send(map[string]any{"id": 20 + i, "m": "spawn", "at": id, "ws": "/w", "cwd": "/w"})
	}
	y.saw(`"id":20,"r":{"sid":1000001`)
	y.saw(`"id":21,"r":{"sid":2000001`)
	y.saw(`{"t":"data","sid":2000001,"d":"在 ` + fars[1].Home + `","at":9}`)
	y.send(map[string]any{"m": "write", "sid": 2000001, "d": "给乙"})
	y.send(map[string]any{"m": "attach", "sid": 1000001, "at": 5})
	log := func(i int, want string) {
		t.Helper()
		testkit.Eventually(t, want, func() bool { return strings.Contains(testkit.ReadFile(filepath.Join(fars[i].Home, "log")), want) })
	}
	log(1, `"sid":1`)
	log(0, `"at":5`)
	if strings.Contains(testkit.ReadFile(filepath.Join(fars[0].Home, "log")), "给乙") {
		t.Fatal("打错地方了")
	}
	y.send(map[string]any{"id": 30, "m": "list", "at": b, "path": "/"})
	y.saw(`{"id":30,"r":"` + fars[1].Home + `"}`)
	y.saw(`{"t":"fs","path":"` + fars[1].Home + `","at":"` + b + `"}`)

	// 看着甲的 1 号，乙的 1 号来了提醒还得说
	y.hub.fleet.Find(b).fromBridge([]byte(`{"t":"signal","sid":1,"n":1,"kind":"approval","tool":"Bash","detail":"ls"}`))
	y.send(map[string]any{"m": "shell:view", "at": a, "ws": "/w", "sid": 1000001, "focused": true})
	s = y.state()
	if x := s.Sessions; len(x) != 2 || x[0].Alert != nil || !x[1].Card || x[1].Sid != 2000001 || x[1].At != b || x[1].Look != 2 || s.Current != a {
		t.Fatalf("%+v", s)
	}
	y.hub.FromDock([]byte(`{"m":"dock:dismiss","sid":2000001}`))
	if y.state().Sessions[1].Card {
		t.Fatal("收起的是哪台的卡片")
	}

	// 乙断了：甲照常；自己连回来，编号不变
	fars[1].Cut()
	y.saw("和 乙 的连接断了，终端还在上面跑着，正在重新连接。")
	if s := y.state(); s.Machines[1].State != stateOn {
		t.Fatal("连累了甲")
	}
	y.on(b)
	y.saw(`"sessions":[{"sid":2000001,`)
	if y.hub.QuitWarning() != "" {
		t.Fatal("终端都留在服务器上，退出不用提醒")
	}

	// 去掉甲：从窗口里没了，会话也没了；再连进来排在最后，编号还是那个
	y.send(map[string]any{"m": "shell:fold", "at": a, "folded": true})
	_, _ = y.places.handle(placeRequest{Method: "place:close", Place: a})
	s = y.state()
	if !reflect.DeepEqual(ids(s), []string{"", b}) || len(s.Sessions) != 1 || s.Current != "" {
		t.Fatalf("%+v", s)
	}
	y.send(map[string]any{"id": 40, "m": "list", "at": a, "path": "/"})
	y.saw(`{"e":"连接已断开","id":40}`)
	_, _ = y.places.handle(placeRequest{Method: "place:open", Place: a})
	_, _ = y.places.handle(placeRequest{Method: "place:open", Place: a}) // 已经连着就什么都不做
	y.on(a)
	y.wait("接回会话", func(s pushed) bool { return len(s.Sessions) == 2 && s.Sessions[1].Sid == 1000001 })
	if s := y.state(); !reflect.DeepEqual(ids(s), []string{"", b, a}) || !s.Machines[2].Folded {
		t.Fatalf("%+v", s.Machines)
	}

	// 退出再启动：都列着，顺序、外观没变，但是一台都不连，从本机看起
	y.send(map[string]any{"m": "shell:view", "at": b, "ws": "/w", "sid": 0})
	y.quit(y.hub)
	y.open()
	logins := fars[0].Logins.Load() + fars[1].Logins.Load()
	y.hub.Restore()
	if s := y.state(); !reflect.DeepEqual(ids(s), []string{"", b, a}) || s.Current != "" || s.Machines[2].Look != 1 || !s.Machines[2].Folded {
		t.Fatalf("%+v", s)
	}
	time.Sleep(100 * time.Millisecond)
	if s := y.state(); s.Machines[1].State != statePaused || s.Machines[2].State != statePaused || fars[0].Logins.Load()+fars[1].Logins.Load() != logins {
		t.Fatalf("没让它连就连了：%+v", s.Machines)
	}
	// 点哪台连哪台
	y.send(map[string]any{"m": "shell:reconnect", "at": a})
	y.on(a)
	if s := y.state(); s.Machines[1].State != statePaused {
		t.Fatalf("%+v", s.Machines)
	}
	_, _ = y.places.handle(placeRequest{Method: "place:open", Place: b}) // 从列表里点也行
	y.on(b)

	// 移除：先断开再删
	if _, err := y.places.handle(placeRequest{Method: "place:remove", Place: b}); err != nil || !reflect.DeepEqual(ids(y.state()), []string{"", a}) {
		t.Fatal(ids(y.state()), err)
	}
}

func TestEditServer(t *testing.T) {
	y := newYard(t)
	first, second := &sshtest.Server{Password: "对"}, &sshtest.Server{Password: "对"}
	a := y.add(first, "甲", "")
	y.on(a)
	b := y.add(&sshtest.Server{Password: "对"}, "乙", "")
	y.on(b)
	y.send(map[string]any{"id": 1, "m": "shell:add", "at": a, "path": "/w"})
	y.saw(`"list":["/w"]`)
	y.send(map[string]any{"m": "shell:view", "at": a})

	// 只改名字和外观：连接不动
	logins := first.Logins.Load()
	if look, err := y.places.handle(placeRequest{Method: "place:look", Place: a, Look: 9}); look != 9 || err != nil {
		t.Fatal(look, err)
	}
	s, _ := y.garage.Servers.Find(a)
	s.Name, s.Look = "改过的", 0
	y.connect(s, a)
	if m := y.state().Machines[1]; m.Label != "改过的" || m.Look != 9 || m.State != stateOn {
		t.Fatalf("%+v", m)
	}
	if n := first.Logins.Load(); n != logins+1 {
		t.Fatal("除了试的那次，不该重新登录", n-logins)
	}

	// 改了地址：留在原位，工作台跟着走，还是当前那台
	c := y.add(second, "甲二", a)
	y.on(c)
	got := y.state()
	if !reflect.DeepEqual(ids(got), []string{"", c, b}) || got.Current != c {
		t.Fatalf("%+v", got)
	}
	if l := y.hub.fleet.Find(c).workspaces.List(); !reflect.DeepEqual(l, []string{"/w"}) {
		t.Fatal("工作台没跟过来", l)
	}
	if joined := y.hub.settings.Get().Joined; !reflect.DeepEqual(joined, []string{c, b}) {
		t.Fatal(joined)
	}
}

// 连不上的：说清楚，不影响别的；点「重新连接」再试。
func TestServerDown(t *testing.T) {
	y := newYard(t)
	far := &sshtest.Server{Password: "对"}
	a := y.add(far, "甲", "")
	y.on(a)
	_ = y.garage.Vault.Set(a, "错")
	far.Cut()
	y.wait("放弃", func(s pushed) bool { return s.Machines[1].State == stateOff })
	if text := y.state().Machines[1].Text; !strings.Contains(text, "连不上 甲：登录不了") {
		t.Fatal(text)
	}
	// 还没连上时让它打开的，连上了再说
	y.hub.Arrive(Options{SSH: a, Folder: "/w/中"}, nil)
	if !y.page.has(`{"at":"` + a + `","t":"visit"}`) {
		t.Fatal("没让页面切过去")
	}
	if y.page.has(`"t":"open"`) {
		t.Fatal("还没连上就让页面打开")
	}
	_ = y.garage.Vault.Set(a, "对")
	y.send(map[string]any{"m": "shell:reconnect", "at": a})
	y.on(a)
	y.saw(`{"at":"` + a + `","path":"/w/中","t":"open"}`)
}

// 用户点「断开」：还列着，连接马上放掉，不自己连回来；再点「连接」，会话接回来。
func TestPauseServer(t *testing.T) {
	y := newYard(t)
	far := &sshtest.Server{Password: "对"}
	a := y.add(far, "甲", "")
	y.on(a)
	y.send(map[string]any{"id": 1, "m": "shell:add", "at": a, "path": "/w"})
	y.saw(`"list":["/w"]`)
	y.send(map[string]any{"id": 2, "m": "spawn", "at": a, "ws": "/w", "cwd": "/w"})
	y.saw(`"id":2,"r":{"sid":1000001`)
	m := y.hub.fleet.Find(a)

	y.send(map[string]any{"m": "shell:pause", "at": a})
	if s := y.state(); s.Machines[1].State != statePaused || s.Machines[1].Text != "已断开 甲，终端还在上面跑着。" || len(s.Sessions) != 1 {
		t.Fatalf("%+v", s)
	}
	m.bridge.Wait()
	testkit.Eventually(t, "连接放掉了", func() bool { return far.Open.Load() == 0 })
	logins := far.Logins.Load()
	time.Sleep(1200 * time.Millisecond) // 自动重连最快一秒
	if y.state().Machines[1].State != statePaused || far.Logins.Load() != logins {
		t.Fatal("自己又连上了")
	}

	y.send(map[string]any{"m": "shell:reconnect", "at": a})
	y.on(a)
	if s := y.state(); len(s.Sessions) != 1 || s.Sessions[0].Sid != 1000001 {
		t.Fatalf("会话没接回来：%+v", s)
	}
	// 连着点：以最后一下为准
	for range 3 {
		y.send(map[string]any{"m": "shell:pause", "at": a})
		y.send(map[string]any{"m": "shell:reconnect", "at": a})
	}
	y.on(a)
	testkit.Eventually(t, "收得到东西", m.connected)
	y.send(map[string]any{"m": "shell:reconnect", "at": a})
	y.send(map[string]any{"m": "shell:pause", "at": a})
	m.bridge.Wait()
	testkit.Eventually(t, "停住", func() bool { return y.state().Machines[1].State == statePaused && !m.connected() })

	y.send(map[string]any{"m": "shell:pause", "at": ""}) // 本机不能断开
	if y.state().Machines[0].State == statePaused {
		t.Fatal("本机断开了")
	}
}

// 从窗口里去掉时，刚关掉的终端那头要收到。
func TestCloseSendsWhatIsQueued(t *testing.T) {
	y := newYard(t)
	far := &sshtest.Server{Password: "对"}
	a := y.add(far, "甲", "")
	y.on(a)
	m := y.hub.fleet.Find(a)
	for range 200 {
		m.bridge.Send([]byte(`{"m":"x"}`))
	}
	y.send(map[string]any{"m": "kill", "sid": 1000001})
	y.hub.Leave(a)
	m.bridge.Wait()
	testkit.Eventually(t, "送到", func() bool { return strings.Contains(testkit.ReadFile(filepath.Join(far.Home, "log")), `"kill"`) })
}

func TestStrayHosts(t *testing.T) {
	y := newYard(t)
	_ = os.MkdirAll(filepath.Join(y.dir, ".ssh"), 0o700)
	testkit.WriteFile(t, filepath.Join(y.dir, ".ssh/config"), "Host x\n")
	y.hub.settings.Change(func(s *prefs.Data) { s.Joined = []string{"me@z"}; s.Looks = map[string]int{"me@z": 3} })
	want := `"hosts":[{"id":"x","look":1,"joined":false},{"id":"me@z","look":3,"joined":true}]`
	if got := string(mustJSON(y.places.list())); !strings.Contains(got, want) {
		t.Fatal(got)
	}
}

// 页面刚接上时：先 shell，再 state 说有哪些机器，然后每台补上工作台和连接情况。
func TestAttachOrder(t *testing.T) {
	y := newYard(t)
	a := y.add(&sshtest.Server{Password: "对"}, "甲", "")
	y.on(a)
	testkit.Eventually(t, "接上", func() bool { return y.hub.fleet.Find(a).connected() })
	y.send(map[string]any{"m": "shell:view", "at": a, "ws": ""})
	y.hub.pending = []openFolder{{a, "/w"}}
	page := &fakeConn{}
	y.hub.AttachMain(page, map[string]any{"t": "shell"})
	if first := page.lines[0]; !strings.Contains(first, `"current":"`+a+`","open":[{"at":"`+a+`","path":"/w"}]`) {
		t.Fatal(first)
	}
	var order []string
	for _, line := range page.lines {
		var e struct{ T, At string }
		_ = json.Unmarshal([]byte(line), &e)
		order = append(order, strings.TrimSuffix(e.T+" "+map[string]string{a: "甲"}[e.At], " "))
	}
	if want := []string{"shell", "state", "workspaces", "workspaces 甲", "ready 甲", "state"}; !reflect.DeepEqual(order, want) {
		t.Fatal(order)
	}
	var s struct{ Machines []map[string]any }
	_ = json.Unmarshal([]byte(page.lines[1]), &s)
	for _, key := range []string{"id", "label", "kind", "look", "state", "text", "undo", "folded"} {
		if _, ok := s.Machines[1][key]; !ok {
			t.Fatal("少了", key, page.lines[1])
		}
	}
}
