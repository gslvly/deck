package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"deckweb/shell/prefs"
	"deckweb/shell/proc"
	"deckweb/shell/testkit"
)

// office 是一整套真的：真的 deck bridge，真的终端，只有 claude 是假的（wsl/testdata/claude.sh）。
type office struct {
	t      *testing.T
	home   string
	bridge string
	hub    *Hub
	here   *Machine
	page   *fakeConn
}

func TestMain(m *testing.M) {
	code := m.Run()
	if builtIn != "" {
		_ = os.RemoveAll(builtIn)
	}
	os.Exit(code)
}

var builtIn string // 测试用的 deck 编在哪，跑完删掉

var buildDeck = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "deck-test-")
	if err != nil {
		return "", err
	}
	builtIn = dir
	cmd := exec.Command("go", "build", "-o", filepath.Join(dir, "deck"), ".")
	cmd.Dir = "../wsl"
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("%s", out)
	}
	return filepath.Join(dir, "deck"), nil
})

func newOffice(t *testing.T) *office {
	t.Helper()
	deck, err := buildDeck()
	if err != nil {
		t.Fatal(err)
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"shop/api/.git", "shop/web/.git", "untrusted/.git", "stubborn/.git", "secretary", "cfg"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	testkit.WriteFile(t, filepath.Join(home, ".zshrc"), "") // 没有它 zsh 会先开新用户向导
	o := &office{t: t, home: home, bridge: deck}
	o.trust(home+"/shop/api", home+"/shop/web", home+"/stubborn", home+"/secretary")
	o.open(home+"/shop", home+"/untrusted", home+"/stubborn")
	t.Cleanup(o.quit)
	return o
}

// trust 先记上信任过的文件夹。
func (o *office) trust(dirs ...string) {
	projects := map[string]any{}
	for _, dir := range dirs {
		projects[dir] = map[string]any{"hasTrustDialogAccepted": true}
	}
	testkit.WriteFile(o.t, o.home+"/cfg/.claude.json", string(mustJSON(map[string]any{"projects": projects})))
}

func (o *office) open(workspaces ...string) {
	o.t.Helper()
	settings := prefs.Load(filepath.Join(o.home, "conf/settings.json"))
	if len(workspaces) > 0 {
		settings.Change(func(s *prefs.Data) { s.Workspaces = workspaces })
	}
	fake, _ := filepath.Abs("../wsl/testdata/claude.sh")
	o.page = &fakeConn{}
	o.hub, o.here = newHub(proc.Program(func() *exec.Cmd {
		c := exec.Command(o.bridge, "bridge", "--socket", filepath.Join(o.home, "s"), "--trash="+o.home+"/trash", "--claude="+fake, "--secretary="+o.home+"/secretary", "--claude-config="+o.home+"/cfg")
		c.Env = append(os.Environ(), "HOME="+o.home, "SHELL=/bin/bash", "FAKE_SLOW=1")
		return c
	}), &fakeDesktop{}, settings)
	o.hub.AttachMain(o.page, map[string]any{"t": "shell"})
	if err := o.here.Connect(); err != nil {
		o.t.Fatal(err)
	}
	testkit.Eventually(o.t, "bridge", o.here.connected)
	go o.here.Watch()
}

// quit 像退出 Deck：终端都没了，只留下存着的东西。
func (o *office) quit() {
	o.here.Close()
	o.here.bridge.Wait()
}

func (o *office) secretary(fresh bool) {
	o.t.Helper()
	got := make(chan error, 1)
	o.hub.secretary.Open(100, 30, fresh, func(_ int, err error) { got <- err })
	if err := <-got; err != nil {
		o.t.Fatal(err)
	}
	o.sees("你好，有什么要办的")
}

// says 是在秘书的终端里打一行。
func (o *office) says(line string) { o.types(o.hub.secretary.sid, line+"\r") }

func (o *office) types(sid int, d string) {
	o.hub.FromMain(mustJSON(map[string]any{"m": "write", "sid": sid, "d": d}))
}

// screen 是一个终端到现在为止的输出。
func (o *office) screen(sid int) string {
	o.page.mu.Lock()
	defer o.page.mu.Unlock()
	var b strings.Builder
	for _, line := range o.page.lines {
		var e struct {
			T, D string
			Sid  int
		}
		if strings.HasPrefix(line, `{"t":"data"`) && json.Unmarshal([]byte(line), &e) == nil && e.Sid == sid {
			b.WriteString(e.D)
		}
	}
	return b.String()
}

func (o *office) sees(part string) { o.t.Helper(); o.shows(o.hub.secretary.sid, part) }

func (o *office) shows(sid int, part string) {
	o.t.Helper()
	for end := time.Now().Add(8 * time.Second); !strings.Contains(o.screen(sid), part); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			o.t.Fatalf("终端 %d 里等不到「%s」：\n%s\n%+v", sid, part, o.screen(sid), o.hub.tasks.List())
		}
	}
}

func (o *office) task(id int) Task { t, _, _ := o.hub.tasks.Get(id); return t }

func (o *office) state(id int, state string) {
	o.t.Helper()
	for end := time.Now().Add(8 * time.Second); o.task(id).State != state; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			o.t.Fatalf("任务 %d 等不到 %s：%+v", id, state, o.task(id))
		}
	}
}

// 走完整的一遍：派活，工人停下，拿到结果，追加一句，再拿到结果。
func TestSecretaryRunSend(t *testing.T) {
	o := newOffice(t)
	o.secretary(false)
	o.says("deck task ls")
	o.sees("工作台 " + o.home + "/shop")
	o.sees("还没派过")
	o.says("deck task look shop")
	o.sees("仓库 " + o.home + "/shop/api")

	o.says("deck task run --dir ~/shop/api 修登录")
	o.sees("做完了：修登录")
	o.sees("（退出码 0）")
	w := o.task(1)
	if w.State != taskIdle || w.End != endDone || w.Dir != o.home+"/shop/api" || w.Ws != o.home+"/shop" || w.At != "" || w.Session == "" {
		t.Fatalf("%+v", w)
	}
	if !o.page.has(`"t":"opened"`) || !o.page.has(`"role":"worker"`) {
		t.Fatal("页面不知道多了个终端")
	}
	o.says(`deck task send 1 '只放摘要' `)
	o.sees("做完了：只放摘要")
	if got := o.task(1); got.Sid != w.Sid || got.News != 2 {
		t.Fatalf("应该还是原来的工人：%+v", got)
	}
	// 后台命令没跑完不算完
	o.says(`deck task send 1 后台跑测试`)
	o.state(1, taskLinger)
	if s := o.screen(o.hub.secretary.sid); strings.Contains(s, "先停下") {
		t.Fatal("后台还在跑就汇报了")
	}
	o.sees("做完了：后台跑测试")

	// 用户自己和工人说的，不算秘书的，问起来看得到
	o.types(w.Sid, "顺手改下文案\r")
	testkit.Eventually(t, "用户说的", func() bool { return o.task(1).Answer == "做完了：顺手改下文案" })
	if o.task(1).News != 3 {
		t.Fatalf("%+v", o.task(1))
	}
	o.says("deck task read 1")
	o.sees("做完了：顺手改下文案")
}

// 等审批的时候发不出去，用户处理完才行；也不能把字发进信任框。
func TestSecretaryBlocked(t *testing.T) {
	o := newOffice(t)
	o.secretary(false)
	o.says("deck task run --dir ~/shop/api 要审批的活")
	o.state(1, taskAsking)
	sid := o.task(1).Sid
	o.says("deck task send 1 1")
	o.sees("正在等用户审批")
	// 外壳这头没拦住，那头也不放
	got := make(chan error, 1)
	o.here.Tell(sid, "", "1", func(_ int, err error) { got <- err })
	if err := <-got; err != errAsking {
		t.Fatalf("bridge 应该挡住：%v", err)
	}
	time.Sleep(200 * time.Millisecond)
	if strings.Contains(o.screen(sid), "按了") {
		t.Fatal("字被当成按键了")
	}
	o.types(sid, "1") // 用户批了
	o.sees("做完了：要审批的活")

	o.says("deck task run --dir ~/stubborn 看看")
	o.sees("多半是 Claude 在问信不信任")
	if a := o.alert(o.task(2).Sid); a == nil || a.Subtype != subtypeQuestion {
		t.Fatalf("要提醒用户去终端里点：%+v", a)
	}
	o.says("deck task send 2 y")
	o.sees("还没起来")
	o.says("deck task wait 2")
	o.types(o.task(2).Sid, "y")
	o.sees("做完了：看看")
}

// 同一个仓库排队，别的仓库同时干；打断和取消。
func TestSecretaryQueue(t *testing.T) {
	o := newOffice(t)
	o.secretary(false)
	o.says("deck task run --dir ~/shop/api 审批一")
	o.state(1, taskAsking)
	o.says("deck task run --dir ~/shop/api 第二件")
	o.state(2, taskQueued)
	o.says("deck task run --dir ~/shop/web 第三件")
	o.sees("做完了：第三件")
	o.says("deck task ls")
	o.sees("在排队，等任务 1")
	if o.task(2).Sid != 0 {
		t.Fatal("同一个仓库里不该同时有两个在干")
	}
	o.types(o.task(1).Sid, "1")
	o.sees("做完了：审批一")
	o.sees("做完了：第二件")

	o.says("deck task run --dir ~/shop/api 审批四")
	o.state(4, taskAsking)
	o.says("deck task run --dir ~/shop/api 第五件")
	o.state(5, taskQueued)
	o.says("deck task stop 5")
	o.sees("第五件」（shop/api）取消了")
	o.says("deck task run --at 别处 --dir ~/shop/api x")
	o.sees("没有这台机器")
}

// 工人没了算中断；秘书不在时结果留着，回来补报；重开以后接着原来的对话。
func TestSecretaryComesBack(t *testing.T) {
	o := newOffice(t)
	o.secretary(false)
	o.says("记住我") // 说过话才有对话可以接
	testkit.Eventually(t, "记下秘书的对话", func() bool { return o.hub.settings.Get().Secretary != "" })
	session := o.hub.settings.Get().Secretary
	o.says("deck task run --dir ~/shop/api 审批一")
	o.state(1, taskAsking)
	o.hub.FromMain(mustJSON(map[string]any{"m": "kill", "sid": o.task(1).Sid}))
	o.sees("中断了：它的终端被关掉了")
	o.says("deck task run --dir ~/shop/web 退出")
	o.sees("中断了：claude 退出了")
	o.sees("坏掉了")

	// 关掉秘书，工人接着干
	o.says("deck task run --dir ~/shop/api 慢慢干")
	o.state(3, taskWorking)
	o.hub.FromMain(mustJSON(map[string]any{"m": "kill", "sid": o.hub.secretary.sid}))
	o.state(3, taskIdle)
	if got := o.task(3); got.Seen >= got.News {
		t.Fatalf("没人看过，不能算汇报过：%+v", got)
	}
	o.secretary(false)
	o.sees("接着聊")
	o.sees("慢慢干」（shop/api）停下来了，结果你还没看过：deck task read 3")
	o.says("deck task read 3")
	o.sees("做完了：慢慢干")
	o.says("好")
	testkit.Eventually(t, "看过了", func() bool { return o.task(3).Seen == o.task(3).News })

	o.says("deck task run --dir ~/shop/api 审批四")
	o.state(4, taskAsking)
	o.says("deck task run --dir ~/shop/api 第五件")
	o.state(5, taskQueued)
	o.quit()
	o.open()
	for _, id := range []int{4, 5} {
		if got := o.task(id); got.State != taskBroken || got.Sid != 0 {
			t.Fatalf("重开以后应该是中断：%+v", got)
		}
	}
	o.secretary(false)
	o.sees("审批四」（shop/api）中断了：Deck ")
	o.sees("第五件」（shop/api）中断了：Deck ")
	if strings.Contains(o.screen(o.hub.secretary.sid), "慢慢干") {
		t.Fatal("看过的又报了一遍")
	}
	if o.hub.settings.Get().Secretary != session {
		t.Fatal("没接着原来的对话")
	}
	old := o.hub.secretary.sid
	o.secretary(true)
	if o.hub.secretary.sid == old || strings.Contains(o.screen(o.hub.secretary.sid), "接着聊") {
		t.Fatal("没开新对话")
	}
}

// 移除工作台，里面的任务算中断。
func TestSecretaryWorkspaceGone(t *testing.T) {
	o := newOffice(t)
	o.secretary(false)
	o.says("deck task run --dir ~/shop/api 审批一")
	o.state(1, taskAsking)
	o.hub.FromMain(mustJSON(map[string]any{"m": "shell:remove", "path": o.home + "/shop"}))
	o.sees("中断了：工作台被移除了")
	o.says("deck task run --dir ~/shop/api 再来")
	o.sees("不在哪个工作台里")
	o.says("deck task open shop")
	o.sees("加好了工作台：" + o.home + "/shop")
	o.says("deck task open ~/没有的")
	o.sees("没有这个文件夹")
	o.says("deck task open ~/没有的 --create")
	o.sees("加好了工作台：" + o.home + "/没有的")
}

// 只有秘书的终端能用，工人和普通终端都不行，抄了环境变量也不行。
func TestOnlySecretary(t *testing.T) {
	o := newOffice(t)
	o.secretary(false)
	o.says("deck task run --dir ~/shop/api 干活")
	o.sees("做完了：干活")
	worker := o.task(1).Sid
	o.types(worker, "deck task ls\r")
	o.shows(worker, "只有 Deck 里的秘书能用")

	o.hub.FromMain(mustJSON(map[string]any{"id": 9, "m": "spawn", "ws": o.home + "/shop", "cwd": o.home + "/shop"}))
	testkit.Eventually(t, "普通终端", func() bool { return len(o.here.sessions.List()) == 3 })
	plain := o.here.sessions.List()[2].Sid
	o.types(plain, fmt.Sprintf("DECK_SESSION=%d '%s' task ls\r", o.hub.secretary.sid, o.bridge))
	o.shows(plain, "只有 Deck 里的秘书能用")

	// 服务器那头的 bridge 说是秘书，也不理
	far := o.hub.NewMachine(About{ID: "me@far", Label: "far", Kind: "SSH", Look: 1}, nil, o.hub.settings)
	before := len(o.hub.tasks.List())
	far.fromBridge(mustJSON(map[string]any{"t": "task", "n": 1, "sid": o.hub.secretary.sid, "args": []string{"run", "--dir", o.home + "/shop/api", "坏事"}}))
	far.fromBridge([]byte(fmt.Sprintf(`{"t":"task","n":1,"sid":%d,"args":["run","--dir","%s/shop/api","坏事"]}`, o.hub.secretary.sid, o.home)))
	time.Sleep(300 * time.Millisecond)
	if len(o.hub.tasks.List()) != before {
		t.Fatal("服务器能派活了")
	}
}

func TestParseOrder(t *testing.T) {
	o, err := parseOrder([]string{"run", "--dir=/a", "--at", "本机", "修", "--parallel", "登录"})
	if err != nil || o.dir != "/a" || o.at != "本机" || !o.parallel || strings.Join(o.rest, " ") != "修 登录" {
		t.Fatalf("%+v %v", o, err)
	}
	for _, args := range [][]string{{}, {"run", "--dir"}, {"run", "--force"}} {
		if _, err := parseOrder(args); err == nil {
			t.Errorf("%q 应该报错", args)
		}
	}
	if ok, _ := regexp.MatchString("…$", titleOf(strings.Repeat("长", 60)+"\n第二行")); !ok {
		t.Error("标题太长应该截掉")
	}
}
