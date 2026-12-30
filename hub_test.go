package main

import (
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeDesktop struct{ shown, attention, painted atomic.Int32 }

func (f *fakeDesktop) ShowMain()           { f.shown.Add(1) }
func (f *fakeDesktop) MainPainted()        { f.painted.Add(1) }
func (f *fakeDesktop) MainFocused() bool   { return false }
func (f *fakeDesktop) Attention()          { f.attention.Add(1) }
func (f *fakeDesktop) ResizeDock(_, _ int) {}
func (f *fakeDesktop) FocusDock()          {}

type fakeConn struct {
	mu    sync.Mutex
	lines []string
}

func (c *fakeConn) Send(b []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lines = append(c.lines, string(b))
	return nil
}

// all 是到现在为止收到的。
func (c *fakeConn) all() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.lines)
}

func (c *fakeConn) has(part string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.Contains(strings.Join(c.lines, "\n"), part)
}

// newHub 开一个只有本机的窗口。
func newHub(launch Launch, desk Desktop, settings *Settings) (*Hub, *Machine) {
	h := NewHub(desk, settings)
	m := h.NewMachine(About{Label: "Ubuntu", Kind: "WSL"}, launch, settings)
	h.fleet.SetHere(m)
	return h, m
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("等不到：" + what)
		}
	}
}

// 用 sh 冒充 bridge：第一个请求当 spawn 回应，之后收到什么就写进文件
func TestHubSpawnSignalAnswerReconnect(t *testing.T) {
	got := filepath.Join(t.TempDir(), "got")
	script := `printf '\002{"t":"ready"}\n'; read x; printf '\002{"id":"s1","r":{"sid":7,"cwd":"/tmp"}}\n\002{"t":"signal","sid":7,"kind":"approval","tool":"Bash","detail":"ls"}\n'; read y; printf '%s' "$y" > "$1"`
	desk, main := &fakeDesktop{}, &fakeConn{}
	settings := LoadSettings(filepath.Join(t.TempDir(), "settings.json"))
	settings.Change(func(s *settingsData) { s.Workspaces = []string{"/tmp"} })
	h, m := newHub(program(func() *exec.Cmd { return exec.Command("sh", "-c", script, "sh", got) }), desk, settings)
	h.Open("", "/early")
	h.AttachMain(main, map[string]any{"t": "shell"})
	if !main.has(`"/early"`) {
		t.Fatal("页面连上前要打开的目录丢了")
	}
	if err := m.bridge.Start(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "ready", func() bool { return m.bridge.Ready() != nil })
	h.FromMain([]byte(`{"id":3,"m":"spawn","ws":"/tmp","cwd":"/tmp","cols":80,"rows":24}`))
	eventually(t, "提醒", func() bool { l := m.sessions.List(); return len(l) == 1 && l[0].Card && l[0].Alert.Detail == "ls" })
	if !main.has(`"id":3`) || !main.has(`"sid":7`) {
		t.Fatalf("页面没收到 spawn 回应：%v", main.lines)
	}
	h.FromDock([]byte(`{"m":"dock:open","sid":7}`))
	h.FromDock([]byte(`{"m":"dock:answer","sid":7,"action":"approve"}`))
	eventually(t, "断开", func() bool { return main.has("bridge-exit") })
	line, err := os.ReadFile(got)
	if err != nil || !strings.Contains(string(line), `"d":"1"`) {
		t.Fatalf("允许没有写进终端：%s %v", line, err)
	}
	if desk.shown.Load() != 1 || desk.attention.Load() != 1 || len(m.sessions.List()) != 0 {
		t.Fatalf("shown=%d attention=%d 会话=%v", desk.shown.Load(), desk.attention.Load(), m.sessions.List())
	}
	if err := m.bridge.Call("info", nil, &struct{}{}); err != errBridgeDown {
		t.Fatalf("断开后应该马上报错，得到 %v", err)
	}
	h.FromMain([]byte(`{"m":"shell:reconnect"}`))
	eventually(t, "重新连上", func() bool { return m.bridge.Ready() != nil })
	h.FromMain([]byte("{\"m\":\"x\"}"))
	h.FromMain([]byte("{\"m\":\"x\"}")) // 让冒充的 bridge 自己结束
}

// 终端都空着时，入口里只剩「打开 Deck」：只打开主窗口，不去动正在看哪个终端
func TestDockOpensMainAlone(t *testing.T) {
	desk, main := &fakeDesktop{}, &fakeConn{}
	h, _ := newHub(nil, desk, &Settings{})
	h.AttachMain(main, map[string]any{"t": "shell"})
	h.FromDock([]byte(`{"m":"dock:open"}`))
	if desk.shown.Load() != 1 || main.has("activate") {
		t.Fatalf("shown=%d，页面收到 %v", desk.shown.Load(), main.lines)
	}
}

func TestSessionsCards(t *testing.T) {
	s := &Sessions{onChange: func() {}}
	s.Add(1, "/w", "/a")
	s.Add(2, "/w", "/b")
	card := func(i int) bool { return s.List()[i].Card }
	s.SetView(1, true)

	if s.Signal(1, Alert{Kind: kindDone}) || s.List()[0].Alert != nil {
		t.Error("正看着的会话完成了，不该提醒")
	}
	if s.Signal(1, Alert{Kind: kindApproval, Tool: "Bash"}) || card(0) || s.List()[0].Alert == nil {
		t.Error("正看着的会话待审批：有状态点，不弹卡片")
	}
	s.SetView(1, false)
	if !card(0) {
		t.Error("离开后还没处理，应该弹卡片")
	}
	if !s.Signal(2, Alert{Kind: kindApproval, Tool: "Bash", Detail: "ls"}) || !card(1) {
		t.Error("没看着的会话应该弹卡片")
	}
	s.Dismiss(2)
	s.Signal(2, Alert{Kind: kindApproval, Subtype: "permission", Message: "Claude needs your permission"})
	if a := s.List()[1].Alert; card(1) || a.Detail != "ls" || a.Message != "" {
		t.Errorf("补来的笼统通知不该重新弹，也不该盖掉内容：%+v", a)
	}
	// 又来一条，前一条还没批：分不清终端里问的是哪条，列出来，不能在卡片上批
	s.Signal(2, Alert{Kind: kindApproval, Tool: "Edit", Message: "要改 a.go", Detail: "- 1\n+ 2"})
	if a := s.List()[1].Alert; !card(1) || a.Subtype != subtypeQuestion || a.Message != "有 2 件事一起在等你" || a.Detail != "ls\n要改 a.go" {
		t.Errorf("同时在等两件事：%+v", a)
	}
	s.Signal(2, Alert{Kind: kindApproval, Tool: "Bash", Detail: "rm x\nrm y"})
	if a := s.List()[1].Alert; a.Message != "有 3 件事一起在等你" || a.Detail != "ls\n要改 a.go\nrm x" {
		t.Errorf("同时在等三件事：%+v", a)
	}
	// 批完了再来的，重新说清楚是什么
	s.Resolve(2)
	s.Signal(2, Alert{Kind: kindApproval, Tool: "Bash", Detail: "git push"})
	if a := s.List()[1].Alert; !card(1) || a.Detail != "git push" || a.Subtype != "" {
		t.Errorf("新的审批：%+v", a)
	}
	s.Signal(2, Alert{Kind: kindDone})
	s.SetView(2, true)
	if s.List()[1].Alert != nil || s.Take(2) != nil {
		t.Error("看到了已完成的会话，提醒应该清掉")
	}
	s.Update([]SessionInfo{{Sid: 2, Alive: true, Cwd: "/c", Fg: "claude", Title: "⠂ 修登录"}})
	if x := s.List()[1]; x.Title != "修登录" || x.Cwd != "/c" {
		t.Errorf("更新不对：%+v", x)
	}
}

func TestHubResolved(t *testing.T) {
	_, m := newHub(nil, &fakeDesktop{}, LoadSettings(filepath.Join(t.TempDir(), "settings.json")))
	m.sessions.Add(7, "/w", "/a")
	alert := func() *Alert { return m.sessions.List()[0].Alert }
	m.fromBridge([]byte(`{"t":"signal","sid":7,"kind":"approval","tool":"Bash"}`))
	if a := alert(); a == nil || a.Kind != kindApproval {
		t.Fatalf("应该是待审批：%+v", a)
	}
	m.fromBridge([]byte(`{"t":"resolved","sid":7}`))
	if a := alert(); a != nil {
		t.Fatalf("已经有结果了，不该还是待审批：%+v", a)
	}
	m.fromBridge([]byte(`{"t":"signal","sid":7,"kind":"done"}`))
	m.fromBridge([]byte(`{"t":"resolved","sid":7}`))
	if a := alert(); a == nil || a.Kind != kindDone {
		t.Fatalf("「已完成」不该被清掉：%+v", a)
	}
}

func TestAnswer(t *testing.T) {
	permission, done := Alert{Kind: kindApproval}, Alert{Kind: kindDone}
	for _, c := range []struct {
		a            Alert
		action, text string
		want         []string
	}{
		{permission, "approve", "", []string{"1"}},
		{permission, "deny", "", []string{"\x1b"}},
		{permission, "reply", "改一下", []string{"\x1b", "改一下", "\r"}},
		{done, "reply", "继续", []string{"继续", "\r"}},
		{done, "approve", "", nil},
		{Alert{Kind: kindApproval, Subtype: "elicitation"}, "approve", "", nil},
	} {
		var got []string
		answer(c.a, c.action, c.text, func(d string) { got = append(got, d) }, func(time.Duration) {})
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %+v：得到 %q，应为 %q", c.action, c.a, got, c.want)
		}
	}
}

func TestPlaceDock(t *testing.T) {
	work := image.Rect(0, 0, 1000, 800)
	for _, c := range []struct {
		corner *image.Point
		size   image.Point
		want   image.Rectangle
	}{
		{nil, image.Pt(100, 40), image.Rect(888, 748, 988, 788)},
		{&image.Point{X: 500, Y: 400}, image.Pt(100, 40), image.Rect(400, 360, 500, 400)},
		{&image.Point{X: 50, Y: 30}, image.Pt(360, 200), image.Rect(0, 0, 360, 200)},
		{&image.Point{X: 5000, Y: 5000}, image.Pt(100, 40), image.Rect(900, 760, 1000, 800)},
		{nil, image.Pt(100, 2000), image.Rect(888, 0, 988, 800)},
	} {
		if got := placeDock(work, c.corner, c.size); got != c.want {
			t.Errorf("%v %v：得到 %v，应为 %v", c.corner, c.size, got, c.want)
		}
	}
}

func TestDockCanvas(t *testing.T) {
	work := image.Rect(0, 0, 1000, 800)
	small := dockCanvas(work, placeDock(work, nil, image.Pt(98, 42)))
	if big := dockCanvas(work, placeDock(work, nil, image.Pt(360, 500))); big != small {
		t.Errorf("面板展开时窗口不该动：%v → %v", small, big)
	}
	if want := image.Pt(998, 798); small.Max != want {
		t.Errorf("窗口右下角在 %v，应为 %v", small.Max, want)
	}
}

func TestDockRegion(t *testing.T) {
	for _, c := range []struct {
		panel image.Point
		scale float64
		want  image.Rectangle
	}{
		{image.Pt(100, 40), 1, image.Rect(300, 740, 420, 800)},
		{image.Pt(100, 41), 1.25, image.Rect(270, 723, 420, 800)},
		{image.Pt(400, 2000), 1, image.Rect(0, 0, 420, 800)},
	} {
		if got := dockRegion(image.Pt(420, 800), c.panel, c.scale); got != c.want {
			t.Errorf("%v ×%v：得到 %v，应为 %v", c.panel, c.scale, got, c.want)
		}
	}
}

func TestQuitWarning(t *testing.T) {
	h, m := newHub(nil, &fakeDesktop{}, LoadSettings(filepath.Join(t.TempDir(), "settings.json")))
	if w := h.QuitWarning(); w != "" {
		t.Fatalf("没什么会丢，却提醒了：%s", w)
	}
	h.FromMain([]byte(`{"m":"shell:unsaved","path":"/a/笔记.md"}`))
	m.sessions.Add(1, "/a", "/a")
	m.sessions.Update([]SessionInfo{{Sid: 1, Alive: true, Busy: true, Fg: "claude"}})
	if w := h.QuitWarning(); !strings.Contains(w, "笔记.md 改了还没保存") || !strings.Contains(w, "1 个会话") {
		t.Fatalf("提醒不全：%s", w)
	}
	h.FromMain([]byte(`{"m":"shell:unsaved","path":""}`))
	if w := h.QuitWarning(); strings.Contains(w, "保存") {
		t.Fatalf("保存后不该再提醒：%s", w)
	}
	h.FromMain([]byte(`{"m":"shell:unsaved","path":"/a/b"}`))
	h.FromMain([]byte(`{"m":"shell:preview","w":640}`))
	page := &fakeConn{}
	h.AttachMain(page, map[string]any{"t": "shell"}) // 页面刷新，修改已经没了
	if w := h.QuitWarning(); strings.Contains(w, "保存") || !page.has(`"previewWidth":640`) {
		t.Fatalf("页面重连后不对：%s %v", w, page.lines)
	}
}

func TestPaintedReachesDesktop(t *testing.T) {
	desk := &fakeDesktop{}
	h, _ := newHub(nil, desk, LoadSettings(filepath.Join(t.TempDir(), "settings.json")))
	h.FromMain([]byte(`{"m":"shell:painted"}`))
	if desk.painted.Load() != 1 {
		t.Fatal("页面画好了，窗口却没收到，会白等一阵才淡入")
	}
}
