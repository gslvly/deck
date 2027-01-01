package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 以下输入都是 Claude Code 2.1.354 / Codex 0.177.4 真实发出来的，只去掉了无关字段。
const (
	askRuleHook   = `{"permission_mode":"bypassPermissions","hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"git stash drop","description":"Drop the top stash entry"}}`
	questionHook  = `{"permission_mode":"bypassPermissions","hook_event_name":"PermissionRequest","tool_name":"AskUserQuestion","tool_input":{"questions":[{"question":"Red or blue?","header":"Color","options":[{"label":"Red","description":"Choose red"},{"label":"Blue","description":"Choose blue"}],"multiSelect":false}]}}`
	planHook      = `{"permission_mode":"plan","hook_event_name":"PermissionRequest","tool_name":"ExitPlanMode","tool_input":{"plan":"Create b.txt.\n","planFilePath":"/tmp/plans/a.md"}}`
	defaultHook   = `{"permission_mode":"default","hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"touch d.txt","description":"Create empty file d.txt"},"permission_suggestions":[{"type":"setMode","mode":"acceptEdits","destination":"session"}]}`
	elicitHook    = `{"hook_event_name":"Notification","message":"Claude Code needs your input","notification_type":"elicitation_dialog"}`
	promptHook    = `{"hook_event_name":"Notification","message":"Claude needs your permission","notification_type":"permission_prompt"}`
	stopHook      = `{"permission_mode":"bypassPermissions","hook_event_name":"Stop","stop_hook_active":false,"last_assistant_message":"done","background_tasks":[],"session_crons":[]}`
	claudeWorking = "7501;state=working:app=claude-code"
	claudeBlocked = "7501;state=blocked:app=claude-code:kind=permission:msg=YXBwcm92ZSBCYXNoOiBnaXQgc3Rhc2ggZHJvcA=="
	codexWorking  = "7501;state=working:app=codex"
	codexBlocked  = "7501;state=blocked:app=codex:kind=permission"
	agyIdle       = "7501;state=idle:app=antigravity:title=5L+u5aSN55m75b2VCui2heaXtg" // agy 1.6.7 的格式，标题换过
	codexApproval = "9;Approval requested: touch /tmp/deck-bypass-fix/cx.txt"
	codexAnswer   = "9;改好了。请确认一下是否符合预期，需要的话我再调整 permission 部分。"
	claudeIdle    = "9;Claude is waiting for your input"
)

func TestParseOSCStatus(t *testing.T) {
	for _, c := range []struct {
		payload, state, title string
		query, ok             bool
	}{
		{"7501;?", "", "", true, true},
		{claudeWorking, "working", "", false, true},
		{claudeBlocked, "blocked", "", false, true},
		{"7501;state=blocked:app=claude-code:kind=question:msg=TUNQIGlucHV0OiBlbA==", "blocked", "", false, true},
		{codexBlocked, "blocked", "", false, true},
		{"7501;state=done:app=codex", "done", "", false, true},
		{"7501;state=clear", "", "", false, true},
		{"7501;state=working:app=claude-code:id=a1327b1d79a1163f9:title=eA==", "", "", false, false}, // 子代理的
		{agyIdle, "idle", "修复登录 超时", false, true},                                                    // 补不补等号都行，换行压成空格
		{agyIdle + "==", "idle", "修复登录 超时", false, true},
		{"7501;state=idle:app=x:title=%%%", "idle", "", false, true}, // 标题坏了，状态照样算
		{"7501;state=dancing", "", "", false, false},
		{codexApproval, "", "", false, false},
	} {
		state, title, query, ok := parseOSCStatus(c.payload)
		if state != c.state || title != c.title || query != c.query || ok != c.ok {
			t.Errorf("%s：得到 %q %q %v %v", c.payload, state, title, query, ok)
		}
	}
}

func TestProgramStatusBelongsToItsProgram(t *testing.T) {
	var p programStatus
	set := func(state string, wantChanged, wantResolved bool) {
		t.Helper()
		if changed, resolved := p.Set(state, "标题", 1); changed != wantChanged || resolved != wantResolved {
			t.Errorf("%s：变了 %v，有结果 %v", state, changed, resolved)
		}
	}
	set("working", true, false)
	set("working", false, false) // 只换了说明，不用再通知
	set("blocked", true, false)
	if state, title := p.For(1); state != "blocked" || title != "标题" {
		t.Errorf("得到 %q %q", state, title)
	}
	if state, title := p.For(2); state != "" || title != "" {
		t.Error("状态和标题只对报它的程序有效")
	}
	set("working", true, true) // 只在不再等用户的那一下算有结果
	set("done", true, false)
}

// 真的有人在等的都要报；claude -p 没人可问，会直接被拒绝，不报。
func TestHookReportsOnlyWhenSomeoneCanAnswer(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "t.sock")
	got := make(chan hookPacket, 1)
	srv, err := newSignalServer(sock, func(p hookPacket) { got <- p })
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	for _, c := range []struct{ name, in, attended, want string }{
		{"bypass 下命中 ask 规则", askRuleHook, "1", "approval"},
		{"bypass 下提问", questionHook, "1", "approval"},
		{"计划确认", planHook, "1", "approval"},
		{"普通模式权限确认", defaultHook, "1", "approval"},
		{"MCP elicitation", elicitHook, "1", "approval"},
		{"旧版没有这个变量", askRuleHook, "", "approval"},
		{"claude -p 自动拒绝", askRuleHook, "0", ""},
		{"claude -p 普通模式", defaultHook, "0", ""},
		{"claude -p 完成", stopHook, "0", "done"},
	} {
		env := map[string]string{"DECK_SESSION": "1", "DECK_SOCKET": sock, "CLAUDE_CODE_SESSION_ATTENDED": c.attended}
		if err := runHook(nil, strings.NewReader(c.in), func(k string) string { return env[k] }); err != nil {
			t.Fatal(err)
		}
		kind := ""
		wait := 2 * time.Second
		if c.want == "" {
			wait = 100 * time.Millisecond
		}
		select {
		case p := <-got:
			kind = p.Kind
		case <-time.After(wait):
		}
		if kind != c.want {
			t.Errorf("%s：得到 %q，应为 %q", c.name, kind, c.want)
		}
	}
}

// statusBridge 起一个会话，在里面打印 OSC、发 hook，再看报了哪些提醒。
type statusBridge struct {
	*bridgeHarness
	sid, marks int
}

func newStatusBridge(t *testing.T) *statusBridge {
	h := startTestBridge(t, t.TempDir(), time.Millisecond)
	t.Cleanup(h.close)
	var sr spawnResult
	if err := json.Unmarshal(h.call("spawn", map[string]any{"cols": 80, "rows": 24}).Result, &sr); err != nil {
		t.Fatal(err)
	}
	return &statusBridge{bridgeHarness: h, sid: sr.Sid}
}

func (b *statusBridge) osc(payloads ...string) {
	b.t.Helper()
	b.marks++
	cmd := "printf '"
	for _, p := range payloads {
		cmd += `\033]` + p + `\007`
	}
	// 命令回显里是 %s，只有真正执行后才会出现 mark<数字>
	b.call("write", map[string]any{"sid": b.sid, "d": cmd + fmt.Sprintf("mark%%s\\n' %d\r", b.marks)})
	b.waitOutputContains(b.sid, fmt.Sprintf("mark%d", b.marks), 3*time.Second)
}

func (b *statusBridge) hook(raw string) {
	b.t.Helper()
	pkt, ok := parseClaudeHook([]byte(raw), "")
	if !ok {
		b.t.Fatal("hook 没认出来：" + raw)
	}
	pkt.Sid, pkt.Source = b.sid, "hook"
	b.bridge.handleHookPacket(pkt)
	time.Sleep(5 * time.Millisecond) // 过掉去重窗口
}

func (b *statusBridge) expect(want string) {
	b.t.Helper()
	var got []string
	read := func() string {
		b.mu.Lock()
		defer b.mu.Unlock()
		got = nil
		for _, e := range b.events {
			switch e.Type {
			case "signal":
				got = append(got, e.Kind)
			case "resolved":
				got = append(got, e.Type)
			}
		}
		return strings.Join(got, " ")
	}
	for end := time.Now().Add(2 * time.Second); read() != want && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond) // 不该有的也等一下
	if s := read(); s != want {
		b.t.Errorf("得到 %q，应为 %q", s, want)
	}
}

func TestCodexNotificationsFollowItsStatus(t *testing.T) {
	b := newStatusBridge(t)
	b.osc(codexWorking, codexAnswer, "7501;state=done:app=codex") // 回答里有「确认」和 permission
	b.expect("done")
	b.osc(codexWorking, codexBlocked, codexApproval)
	b.expect("done approval")
	b.osc(codexWorking, codexAnswer)
	b.expect("done approval resolved done")
}

func TestClaudeApprovalEndsWithoutUserInput(t *testing.T) {
	b := newStatusBridge(t)
	b.osc(claudeWorking, claudeBlocked)
	b.hook(askRuleHook)
	b.hook(promptHook)
	b.expect("approval approval")
	b.osc(claudeWorking) // 安全检查的确认框 120 秒没人理，自动拒绝后接着干活
	b.expect("approval approval resolved")
}

func TestStopDoesNotHidePendingApproval(t *testing.T) {
	b := newStatusBridge(t)
	b.osc(claudeWorking, claudeBlocked)
	b.hook(askRuleHook) // 子代理在等审批
	b.hook(stopHook)    // 主线程先停了
	b.expect("approval")
	b.osc(claudeWorking)
	b.hook(stopHook)
	b.expect("approval resolved done")
}

func TestClaudeIdleIsNotApproval(t *testing.T) {
	b := newStatusBridge(t)
	b.osc(claudeIdle) // 没装 hook：当成已完成
	b.expect("done")
	b.hook(stopHook)
	b.osc(claudeIdle) // 装了 hook：Stop 已经报过
	b.expect("done done")
}

func TestBridgeAnswersStatusQuery(t *testing.T) {
	b := newStatusBridge(t)
	b.call("write", map[string]any{"sid": b.sid, "d": `printf '\033]7501;?\007'; IFS= read -rs -t 3 -d '\' x; printf 'reply=%q\n' "$x"` + "\r"})
	b.waitOutputContains(b.sid, `reply=$'\E]7501;?\E'`, 4*time.Second)
}

// 外壳靠 info 里的 status 和 keys 判断是不是真的在运行；状态一变要马上通知，不等下一次轮询
func TestInfoTellsWhetherProgramIsWorking(t *testing.T) {
	b := newStatusBridge(t)
	info := func() (i aliveInfoItem) {
		t.Helper()
		var list []aliveInfoItem
		if err := json.Unmarshal(b.call("info", map[string]any{"sids": []int{b.sid}}).Result, &list); err != nil || len(list) != 1 {
			t.Fatalf("info：%v %v", list, err)
		}
		return list[0]
	}
	until := func(what string, ok func(aliveInfoItem) bool) {
		t.Helper()
		for end := time.Now().Add(3 * time.Second); !ok(info()); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s：%+v", what, info())
			}
		}
	}
	run := func(cmd string) { b.call("write", map[string]any{"sid": b.sid, "d": cmd + "\r"}) }

	run(`sh -c 'printf "\033]7501;state=working:app=x\007"; sleep 0.6; printf "\033]7501;state=idle:app=x\007"; sleep 0.6'`)
	until("在干活", func(i aliveInfoItem) bool { return i.Busy && i.Status == "working" && !i.Keys })
	b.waitEvent(2*time.Second, func(m rawMsg) bool { return m.Type == "status" && m.Sid == b.sid })
	until("闲着", func(i aliveInfoItem) bool { return i.Busy && i.Status == "idle" })
	until("退出后不留着", func(i aliveInfoItem) bool { return !i.Busy && i.Status == "" })

	// 标题（甲、乙、窗口）：只在状态里带的也认，每次报都换成新的；自己设了窗口标题的用窗口标题
	run(`sh -c 'printf "\033]7501;state=idle:app=x:title=55Sy\007"; sleep 0.5; printf "\033]7501;state=idle:app=x:title=5LmZ\007"; sleep 0.5; printf "\033]2;win\007"; sleep 0.5'`)
	until("状态里带的标题", func(i aliveInfoItem) bool { return i.Title == "甲" })
	until("换了标题", func(i aliveInfoItem) bool { return i.Title == "乙" && i.Status == "idle" })
	until("窗口标题优先", func(i aliveInfoItem) bool { return i.Title == "win" })
	until("退出后标题不留着", func(i aliveInfoItem) bool { return !i.Busy && i.Title == "" })

	run("bash --norc --noprofile")
	until("里面又开了个 bash，停在提示符上", func(i aliveInfoItem) bool { return i.Busy && i.Fg != nil && *i.Fg == "bash" && i.Keys })
	run("bash -c 'sleep 0.5; true'")
	until("bash 在跑脚本", func(i aliveInfoItem) bool { return i.Fg != nil && *i.Fg == "bash" && !i.Keys })

	wrapper := filepath.Join(t.TempDir(), "agy-ram")
	if err := os.WriteFile(wrapper, []byte("#!/usr/bin/env bash\nsleep 0.5\ntrue\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	run(wrapper)
	until("外面包了一层脚本，用脚本的名字", func(i aliveInfoItem) bool { return i.Busy && i.Fg != nil && *i.Fg == "agy-ram" })
}
