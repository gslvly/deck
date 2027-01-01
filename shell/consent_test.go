package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"deckweb/shell/testkit"
)

func (o *office) alert(sid int) *Alert {
	for _, s := range o.here.sessions.List() {
		if s.Sid == sid && s.Card {
			return s.Alert
		}
	}
	return nil
}

// card 等到 sid 有张卡片。
func (o *office) card(sid func() int, subtype string) Alert {
	o.t.Helper()
	var a *Alert
	testkit.Eventually(o.t, "卡片 "+subtype, func() bool { a = o.alert(sid()); return a != nil && a.Subtype == subtype })
	return *a
}

func (o *office) press(sid int, action, text string) {
	o.hub.FromDock(mustJSON(map[string]any{"m": "dock:answer", "sid": sid, "action": action, "text": text}))
}

func (o *office) config() string {
	raw, _ := os.ReadFile(o.home + "/cfg/.claude.json")
	return string(raw)
}

// 没信任过的先弹卡片；在终端里打字、秘书追加都不算数，只有点了才记。
func TestConsentCard(t *testing.T) {
	o := newOffice(t)
	o.secretary(false)
	testkit.WriteFile(t, o.home+"/untrusted/.mcp.json", `{"mcpServers":{"db":{"command":"npx db"}}}`)
	o.says("deck task run --dir ~/untrusted 看看")
	worker := func() int { return o.task(1).Sid }
	a := o.card(worker, subtypeTrust)
	if a.Dir != o.home+"/untrusted" || !strings.HasPrefix(a.Detail, a.Dir+"\n") || !strings.Contains(a.Detail, "1 个 MCP：db npx db") {
		t.Fatalf("%+v", a)
	}
	o.state(1, taskTrust)
	before := o.config()
	o.says("deck task send 1 1")
	o.sees("在等用户决定信不信任")
	o.types(worker(), "1\r")
	o.hub.FromMain(mustJSON(map[string]any{"m": "shell:seen", "sid": worker()}))
	o.hub.FromMain(mustJSON(map[string]any{"m": "shell:view", "sid": worker(), "ws": o.home + "/untrusted", "focused": true}))
	o.hub.FromDock(mustJSON(map[string]any{"m": "dock:dismiss", "sid": worker()}))
	// 从终端里冒充：文件夹对不对都不行，只有第一个进程、第一次问才理
	o.says(fmt.Sprintf("deck trust %s; DECK_HIRE='{\"bin\":\"/bin/true\",\"args\":[]}' DECK_SESSION=%d '%s' hire", a.Dir, worker(), o.bridge))
	time.Sleep(300 * time.Millisecond)
	if o.alert(worker()) == nil || o.config() != before || o.task(1).State != taskTrust {
		t.Fatalf("没点就算数了：%+v\n%s", o.task(1), o.config())
	}
	got := make(chan error, 1)
	o.here.crewCall("trust", map[string]any{"sid": worker(), "path": o.home}, func(err error) { got <- err })
	if <-got == nil {
		t.Fatal("和卡片上写的不是同一个文件夹，也信任了")
	}

	o.press(worker(), "approve", "")
	o.sees("做完了：看看")
	if !strings.Contains(o.config(), `"`+a.Dir+`"`) || !strings.Contains(o.config(), "/shop/api") {
		t.Fatal(o.config())
	}
	if o.alert(worker()) != nil {
		t.Fatalf("卡片还在：%+v", o.alert(worker()))
	}
	if strings.Contains(o.screen(worker()), "● 1") {
		t.Fatal("等的时候打的字留给了 claude")
	}
	o.says("deck task run --dir ~/untrusted 再看看") // 第二次不问
	o.sees("做完了：再看看")
}

func TestConsentRefused(t *testing.T) {
	o := newOffice(t)
	o.secretary(false)
	before := o.config()
	o.says("deck task run --dir ~/untrusted 看看")
	o.card(func() int { return o.task(1).Sid }, subtypeTrust)
	o.press(o.task(1).Sid, "deny", "")
	o.sees("取消了：用户不信任这个文件夹")
	if got := o.task(1); got.State != taskDropped || got.Sid != 0 || got.News != 1 || o.config() != before {
		t.Fatalf("%+v", got)
	}
	testkit.Eventually(t, "终端收掉", func() bool { return len(o.here.sessions.List()) == 1 })
}

// 秘书自己的文件夹也一样问。
func TestConsentSecretary(t *testing.T) {
	o := newOffice(t)
	o.trust()
	open := func() int {
		got := make(chan error, 1)
		o.hub.secretary.Open(100, 30, false, func(_ int, err error) { got <- err })
		if err := <-got; err != nil {
			t.Fatal(err)
		}
		return o.hub.secretary.sid
	}
	sid := open()
	o.card(func() int { return sid }, subtypeTrust)
	o.press(sid, "deny", "")
	if s := o.hub.secretary.State(); s.On || s.Why != "你没有信任它的文件夹" {
		t.Fatalf("%+v", s)
	}
	sid = open()
	o.card(func() int { return sid }, subtypeTrust)
	o.press(sid, "approve", "")
	o.sees("你好，有什么要办的")
	if !strings.Contains(o.config(), o.home+"/secretary") {
		t.Fatal(o.config())
	}
}

// 汇报弹卡片，能直接回复；它弹着审批框时回复先留着，不会变成按键。
func TestSecretaryReply(t *testing.T) {
	o := newOffice(t)
	o.secretary(false)
	boss := func() int { return o.hub.secretary.sid }
	o.says("修一下登录")
	done := func(part string) func() bool {
		return func() bool {
			a := o.alert(boss())
			return a != nil && a.Kind == kindDone && strings.Contains(a.Message, part)
		}
	}
	testkit.Eventually(t, "汇报", done("做完了：修一下登录"))
	o.press(boss(), "reply", "先看博客")
	testkit.Eventually(t, "回复到了", done("做完了：先看博客"))

	o.says("审批一下")
	a := o.card(boss, "permission")
	if a.Detail != "npm test" { // 装过 deck setup 的会报两遍，不能变成两件事
		t.Fatalf("%+v", a)
	}
	o.here.mail.Post(boss(), "1")
	time.Sleep(1500 * time.Millisecond)
	if strings.Contains(o.screen(boss()), "按了") || o.here.mail.Waiting(boss()) != 1 {
		t.Fatal("回复成了按键")
	}
	o.press(boss(), "approve", "")
	testkit.Eventually(t, "批完才交过去", done("做完了：1"))

	// 输入框里有没发的字：不接在后面，说一声，发出去以后再给
	o.types(boss(), "半句")
	o.here.mail.Post(boss(), "接着说")
	if a := o.card(boss, subtypeQuestion); a.Detail != "接着说" {
		t.Fatalf("%+v", a)
	}
	o.types(boss(), "\r")
	testkit.Eventually(t, "接上了", done("做完了：接着说"))

	// 还没交过去它就关了：下次打开先给它
	o.says("审批二")
	o.card(boss, "permission")
	o.here.mail.Post(boss(), "别忘了博客")
	o.hub.FromMain(mustJSON(map[string]any{"m": "kill", "sid": boss()}))
	o.secretary(false)
	o.sees("● 别忘了博客")
}

// 秘书让干的由它汇报，不另外弹「已完成」；用户自己和工人说的、秘书没开着的，照常弹。
func TestWorkerDoneCard(t *testing.T) {
	o := newOffice(t)
	o.secretary(false)
	o.says("deck task run --dir ~/shop/api 修登录")
	o.sees("做完了：修登录")
	sid := o.task(1).Sid
	if a := o.alert(sid); a != nil {
		t.Fatalf("重复提醒了：%+v", a)
	}
	o.types(sid, "改文案\r")
	testkit.Eventually(t, "自己说的", func() bool { a := o.alert(sid); return a != nil && a.Message == "做完了：改文案" })
	o.press(sid, "reply", "再改改")
	testkit.Eventually(t, "回复工人", func() bool { a := o.alert(sid); return a != nil && a.Message == "做完了：再改改" })

	o.says("deck task run --dir ~/shop/web 审批它")
	o.state(2, taskAsking)
	if a := o.card(func() int { return o.task(2).Sid }, "permission"); a.Detail != "npm test" {
		t.Fatalf("%+v", a)
	}
	o.press(o.task(2).Sid, "approve", "")
	o.sees("做完了：审批它")
}

func TestMail(t *testing.T) {
	var mu sync.Mutex
	var log []string
	answers := []error{errBusy, refusals["draft"], refusals["draft"], nil, nil, refusals["unsure"]}
	note := func(f string, a ...any) { mu.Lock(); defer mu.Unlock(); log = append(log, fmt.Sprintf(f, a...)) }
	m := &Mail{
		tell: func(_ int, _, text string, done func(error)) {
			mu.Lock()
			err := answers[0]
			answers = answers[1:]
			mu.Unlock()
			note("给 %s", text)
			go done(err)
		},
		held: func(_ int, text string) { note("留着 %s", text) },
		sent: func(int) { note("到了") },
		lost: func(_ int, text string, err error) { note("退回 %s", text) },
	}
	m.Post(1, "a")
	m.Post(1, "b")
	m.Post(1, "c")
	testkit.Eventually(t, "都有着落", func() bool { m.Try(1); return m.Waiting(1) == 0 })
	time.Sleep(20 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if got := strings.Join(log, "，"); got != "给 a，给 a，留着 a，给 a，给 a，到了，给 b，给 c，退回 c" {
		t.Fatal(got)
	}
}

// slowCrew 开工人要等一会儿才回话。
type slowCrew struct{ hired func(int, error) }

func (c *slowCrew) Hire(_ hiring, done func(int, error))       { c.hired = done }
func (c *slowCrew) Tell(int, string, string, func(int, error)) {}
func (c *slowCrew) Halt(int, func(error))                      {}
func (c *slowCrew) Fire(int, string)                           {}
func (c *slowCrew) Run() string                                { return "" }

// 正在开工人的时候后台断了：两头都会来说，只算一次中断。
func TestLostWhileHiring(t *testing.T) {
	for _, lostFirst := range []bool{true, false} {
		crew := &slowCrew{}
		b := LoadTasks(t.TempDir()+"/tasks.json", func(string) Crew { return crew })
		id := b.Add(Task{Dir: "/a", Root: "/a"}, "修")
		if lostFirst {
			b.Lost("", "后台断了")
			crew.hired(0, errors.New("断了"))
		} else {
			crew.hired(0, errors.New("断了"))
			b.Lost("", "后台断了")
		}
		if got, _, _ := b.Get(id); got.News != 1 || got.State != taskBroken || got.sending || got.active() {
			t.Errorf("%v：%+v", lostFirst, got)
		}
	}
}
