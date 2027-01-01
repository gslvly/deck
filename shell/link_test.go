package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"deckweb/shell/prefs"
	"deckweb/shell/proc"
	"deckweb/shell/testkit"
)

// 冒充常驻在服务器上的那头：第几次连接就念第几份开场，之后把收到的请求记下来，收到 bye 就断开。
const fakeKeep = `n=$(($(cat "$1/n" 2>/dev/null)+1)); echo $n > "$1/n"
cat "$1/$n"
while read -r l; do
  echo "$n $l" >> "$1/log"
  case $l in *bye*) echo "$l" | sed 's/.*bye//' >&2; exit;; esac
done`

func startKeep(t *testing.T, scripts ...string) (*Hub, *Machine, *fakeConn, *fakeDesktop, func(string) bool) {
	t.Helper()
	dir := t.TempDir()
	for i, s := range scripts {
		testkit.WriteFile(t, filepath.Join(dir, string(rune('1'+i))), strings.ReplaceAll(s, "@", "\x02"))
	}
	desk, main := &fakeDesktop{}, &fakeConn{}
	h := NewHub(desk, prefs.Load(filepath.Join(dir, "settings.json")))
	launch := proc.Program(func() *exec.Cmd { return exec.Command("sh", "-c", fakeKeep, "sh", dir) })
	h.fleet.Make = func(id string) *Machine {
		return h.NewMachine(About{id, "edy", "SSH", 3}, launch, prefs.Load(filepath.Join(dir, "edy.json")))
	}
	m, _ := h.fleet.Join("me@edy") // 自己连，好等它
	h.AttachMain(main, map[string]any{"t": "shell"})
	if err := m.Connect(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // 等它退出，不然它还在写，临时目录删不干净
		m.link.Dial = func() {}
		m.bridge.Send([]byte("bye"))
		testkit.Eventually(t, "收摊", func() bool { m.bridge.mu.Lock(); defer m.bridge.mu.Unlock(); return m.bridge.run == nil })
	})
	return h, m, main, desk, func(s string) bool { return strings.Contains(testkit.ReadFile(filepath.Join(dir, "log")), s) }
}

func TestLinkReconnect(t *testing.T) {
	h, m, main, desk, got := startKeep(t,
		`@{"t":"ready","home":"/h","keep":true,"run":"A","sessions":[{"sid":1,"ws":"/w","cwd":"/w/a","alerts":[{"n":3,"kind":"approval","tool":"Bash","detail":"ls"}]},{"sid":2,"ws":"/w","cwd":"/w","alerts":[]},{"sid":4,"ws":"/w","cwd":"/w","alerts":[]}]}
`,
		// 断开时：1 的审批有了结果，2 又完成了，4 退出了；3 是关掉时没送到的
		`@{"t":"ready","home":"/h","keep":true,"run":"A","sessions":[{"sid":1,"ws":"/w","cwd":"/w/a","alerts":[]},{"sid":2,"ws":"/w","cwd":"/w","alerts":[{"n":4,"kind":"done"}]},{"sid":3,"ws":"/w","cwd":"/w","alerts":[]}]}
`,
		`@{"t":"ready","home":"/h","keep":true,"run":"B","sessions":[]}
`)
	testkit.Eventually(t, "接回会话", func() bool { return len(m.sessions.List()) == 3 })
	if !m.workspaces.Has("/w") {
		t.Fatal("会话的工作台没加进侧栏")
	}
	testkit.Eventually(t, "页面的 ready", func() bool { return main.has(`"fresh":false`) && main.has(`{"sid":1000001,"ws":"/w","cwd":"/w/a"`) })
	if l := m.sessions.List(); l[0].Alert == nil || !l[0].Card {
		t.Fatalf("没补上待审批：%+v", l[0])
	}
	testkit.Eventually(t, "闪一下图标", func() bool { return desk.attention.Load() == 1 })
	if h.QuitWarning() != "" {
		t.Fatal("退出后终端还在，不用提醒")
	}
	m.sessions.Add(3, "/w", "/w")
	m.bridge.Send([]byte("bye"))
	testkit.Eventually(t, "断开", func() bool { return main.has("终端还在上面跑着，正在重新连接") })
	if len(m.sessions.List()) != 4 {
		t.Fatal("断开后会话不该没")
	}
	if s := string(h.state()); strings.Contains(s, `"card":true`) {
		t.Fatal("断着的时候不能批，不该弹卡片", s)
	}
	h.FromDock([]byte(`{"m":"dock:answer","sid":1000001,"action":"approve"}`))
	h.FromMain([]byte(`{"m":"shell:seen","sid":1000001}`))
	if m.sessions.List()[0].Alert == nil {
		t.Fatal("没批成，提醒却没了")
	}
	late := &fakeConn{}
	h.AttachMain(late, map[string]any{"t": "shell"})
	if !late.has("bridge-exit") {
		t.Fatal("页面后连上，也该知道断着")
	}
	h.main.Attach(main)
	h.FromMain([]byte(`{"m":"kill","sid":1000003}`))
	testkit.Eventually(t, "自动重连", m.connected)
	testkit.Eventually(t, "再送一次结束", func() bool { return got(`2 {"m":"kill","sid":3}`) })
	testkit.Eventually(t, "对上", func() bool { return len(m.sessions.List()) == 2 })
	l := m.sessions.List()
	if l[0].Alert != nil || l[1].Alert == nil || l[1].Alert.Kind != kindDone {
		t.Fatalf("提醒没对上：%+v", l)
	}
	m.fromBridge([]byte(`{"t":"signal","sid":1,"n":4,"kind":"done"}`))
	if m.sessions.List()[0].Alert != nil {
		t.Fatal("收到过的提醒不该再弹")
	}
	m.bridge.Send([]byte("bye"))
	testkit.Eventually(t, "换了一个常驻进程", func() bool { return main.has(`"fresh":true`) })
	if len(m.sessions.List()) != 0 {
		t.Fatal("以前的终端都不在了")
	}
}

func TestLinkGivesUp(t *testing.T) {
	_, m, main, _, _ := startKeep(t, "", "")
	m.bridge.Send([]byte("bye me@edy: Permission denied (publickey)."))
	testkit.Eventually(t, "说明原因", func() bool { return main.has("连不上 edy：登录不了") })
	if m.link.redial.wait != 0 {
		t.Fatal("登录不了还一直试，会被服务器封掉")
	}
}

func TestUpgradeStuck(t *testing.T) {
	_, m, main, _, _ := startKeep(t, "", "")
	m.bridge.Send([]byte("bye认不出旧的常驻进程（进程号 7），没有动它"))
	testkit.Eventually(t, "说明原因", func() bool { return main.has("连不上 edy：认不出旧的常驻进程") })
	if m.link.redial.wait != 0 {
		t.Fatal("结束不了就停下，不能一直试")
	}
}

func TestLinkTaken(t *testing.T) {
	_, m, main, _, _ := startKeep(t, `@{"t":"ready","keep":true,"run":"A","sessions":[]}
@{"t":"taken"}
`)
	testkit.Eventually(t, "连上", m.connected)
	m.bridge.Send([]byte("bye"))
	testkit.Eventually(t, "说明被接走", func() bool { return main.has("别处的 Deck 连上了 edy") })
	if m.link.redial.wait != 0 {
		t.Fatal("自动重连会互相顶来顶去")
	}
}

func TestLinkInstalls(t *testing.T) {
	ready := `@{"t":"ready","keep":true,"run":"A","sessions":[]}
`
	_, m, main, _, _ := startKeep(t, "@{\"t\":\"need\",\"arch\":\"x86_64\"}\n", ready)
	arch := make(chan string, 1)
	m.link.Install = func(a string) error { arch <- a; return nil }
	m.bridge.Send([]byte("bye"))
	if a := <-arch; a != "x86_64" {
		t.Fatal(a)
	}
	testkit.Eventually(t, "装完再连", m.connected)
	if !main.has("正在往 edy 上装 deck") {
		t.Fatal("没说在装")
	}
}

// 那头常驻的是旧版：不接，不自动重连，等用户点升级；点了才带着升级去连，连上就不再带。
func TestLinkUpgrades(t *testing.T) {
	h, m, main, _, _ := startKeep(t, `@{"t":"stale","sessions":3,"ended":1}
`, `@{"t":"ready","keep":true,"run":"B","build":"新","sessions":[]}
`)
	m.link.Upgrade()
	if m.link.Upgrading() {
		t.Fatal("还没说要升级，不该理")
	}
	m.bridge.Send([]byte("bye"))
	testkit.Eventually(t, "说明要升级", func() bool {
		return main.has("edy 上跑着的还是旧版 deck") && main.has("3 个开着的终端、1 个工人没交回的结果")
	})
	if state, _ := m.link.Status(); state != stateOff || !m.link.Outdated() || m.link.redial.wait != 0 || m.link.Upgrading() {
		t.Fatal("该等着用户点", state)
	}
	if s := string(h.state()); !strings.Contains(s, `"stale":true`) {
		t.Fatal("页面不知道要升级", s)
	}
	asked := make(chan bool, 1)
	dial := m.link.Dial
	m.link.Dial = func() { asked <- m.link.Upgrading(); dial() }
	h.FromMain([]byte(`{"m":"shell:upgrade","at":"me@edy"}`))
	if !<-asked {
		t.Fatal("去连的时候没说要升级")
	}
	testkit.Eventually(t, "换好连上", m.connected)
	if m.link.Upgrading() || m.link.Outdated() {
		t.Fatal("已经连上了，以后断线重连不能再结束终端")
	}
}

func TestRemoteOpen(t *testing.T) {
	_, _, main, desk, _ := startKeep(t, `@{"t":"ready","keep":true,"run":"A","sessions":[]}
@{"t":"open","path":"/w/中"}
`)
	testkit.Eventually(t, "打开", func() bool { return main.has(`{"at":"me@edy","path":"/w/中","t":"open"}`) })
	testkit.Eventually(t, "切到前台", func() bool { return desk.shown.Load() == 1 })
}
