package main

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

// crewTest 是一个工人，状态由测试来报，打进去的字记下来。
type crewTest struct {
	*crew
	mu     sync.Mutex
	typed  []string
	status string
	onType func(string)
	cards  []askCard
}

func newCrewTest() *crewTest { return newCrewAs(roleWorker) }

func newCrewAs(role string) *crewTest {
	c := &crewTest{}
	c.crew = newCrew(role, 1, func(d string) {
		c.mu.Lock()
		c.typed = append(c.typed, d)
		fn := c.onType
		c.mu.Unlock()
		if fn != nil {
			fn(d)
		}
	}, func() string { c.mu.Lock(); defer c.mu.Unlock(); return c.status }, func(crewEvent) {}, func(a askCard) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.cards = append(c.cards, a)
	})
	c.cutAfter, c.submitWait, c.askGrace = 30*time.Millisecond, 200*time.Millisecond, 30*time.Millisecond
	return c
}

func (c *crewTest) says(status string) {
	c.mu.Lock()
	c.status = status
	c.mu.Unlock()
	c.Status(status)
}

func (c *crewTest) keys() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.Join(c.typed, "|")
}

func (c *crewTest) idle() {
	c.says("idle")
	c.Hook(crewHook{Event: hookStart})
}

func (c *crewTest) is(t *testing.T, state, end string, turn int) {
	t.Helper()
	if e := c.Snapshot(); e.State != state || e.End != end || e.Turn != turn {
		t.Fatalf("应该是 %s %s %d，得到 %+v", state, end, turn, e)
	}
}

func TestCrewTurns(t *testing.T) {
	c := newCrewTest()
	c.says(statusBlocked)
	c.is(t, crewStuck, "", 0)
	c.says("")
	c.idle()
	c.is(t, crewIdle, "", 0)

	c.says("working")
	c.Hook(crewHook{Event: hookPrompt, Session: "s1"})
	c.Hook(crewHook{Event: hookTool})
	c.says(statusBlocked)
	c.is(t, crewAsking, "", 0)
	c.says("working")
	c.is(t, crewWorking, "", 0)
	// 说完了，后台还在跑：不算完。跑完它自己又说了一轮才算
	c.Hook(crewHook{Event: hookStop, Answer: "等后台", Background: true})
	c.says("working")
	c.is(t, crewLinger, "", 0)
	c.Hook(crewHook{Event: hookPrompt, Session: "s1"})
	c.Hook(crewHook{Event: hookStop, Answer: "好了"})
	c.is(t, crewWorking, "", 0) // 用户自己的 Stop hook 可能还在跑，还会让它接着干
	c.says("done")
	c.is(t, crewIdle, turnDone, 1)
	if e := c.Snapshot(); e.Answer != "好了" || e.Session != "s1" {
		t.Fatalf("%+v", e)
	}

	c.says("working")
	c.Hook(crewHook{Event: hookPrompt})
	c.says("error") // 比 hook 先到
	c.Hook(crewHook{Event: hookStopFail, Answer: "API Error"})
	c.is(t, crewIdle, turnFailed, 2)

	c.says("working")
	c.Hook(crewHook{Event: hookPrompt})
	c.says("idle")
	c.is(t, crewWorking, turnFailed, 2)
	time.Sleep(100 * time.Millisecond)
	c.is(t, crewIdle, turnCut, 3)
}

func TestCrewTell(t *testing.T) {
	c := newCrewTest()
	c.onType = func(d string) {
		if d == "\r" {
			go c.Hook(crewHook{Event: hookPrompt})
		}
	}
	refuse := func(want error) {
		t.Helper()
		before := c.keys()
		if err := c.Tell("1"); err != want || c.keys() != before {
			t.Fatalf("应该说 %v、不打字，得到 %v %q", want, err, c.keys())
		}
	}
	refuse(errCrewStarting)
	c.says(statusBlocked) // 信任框
	refuse(errCrewStarting)
	c.says("")
	c.idle()
	if err := c.Tell("改\x1b[201~成\r\n摘要"); err != nil || c.keys() != "\x1b[200~改[201~成\n摘要\x1b[201~|\r" {
		t.Fatalf("%v %q", err, c.keys())
	}
	c.says("working")
	refuse(errCrewBusy)
	c.says(statusBlocked)
	refuse(errCrewAsking)
	c.says("working")
	c.Hook(crewHook{Event: hookStop})
	c.says("done")

	c.Typed("\x1b[I") // 焦点变了，不是打字
	c.Typed("好")
	refuse(errCrewDraft)
	c.Typed("\x03")
	if err := c.Tell("继续"); err != nil {
		t.Fatal(err)
	}
	c.Hook(crewHook{Event: hookStop})
	c.says("idle")
	c.onType = nil // 没说收到
	if err := c.Tell("继续"); err != errCrewUnsure {
		t.Fatal(err)
	}
	refuse(errCrewDraft) // 可能还留在输入框里
}

// 检查过以后、按回车以前，工人正好要用工具：它得等我们打完，审批框才弹得出来。
func TestCrewTellHoldsTools(t *testing.T) {
	c := newCrewTest()
	c.idle()
	var asked time.Time
	tool := make(chan struct{})
	c.onType = func(d string) {
		if d != "\r" { // 刚粘贴完
			go func() {
				c.Hook(crewHook{Event: hookTool})
				asked = time.Now()
				close(tool)
			}()
			return
		}
		time.Sleep(50 * time.Millisecond)
		go c.Hook(crewHook{Event: hookPrompt})
	}
	if err := c.Tell("继续"); err != nil {
		t.Fatal(err)
	}
	typed := time.Now()
	<-tool
	if asked.Before(typed.Add(-10*time.Millisecond)) || !strings.HasSuffix(c.keys(), "|\r") {
		t.Fatalf("字还没打完，工具就放行了：%q", c.keys())
	}
}

// 粘贴完发现它已经忙起来了，就不能再按回车。
func TestCrewTellStopsHalfway(t *testing.T) {
	c := newCrewTest()
	c.idle()
	c.onType = func(string) { go c.says(statusBlocked) }
	if err := c.Tell("1"); err != errCrewUnsure || strings.Contains(c.keys(), "\r") {
		t.Fatalf("%v %q", err, c.keys())
	}
}

// 有 hook 说是什么事的，不用再笼统地提醒一次；没有的要补一句。
func TestCrewReminds(t *testing.T) {
	c := newCrewTest()
	c.idle()
	c.Hook(crewHook{Event: hookPrompt})
	c.Hook(crewHook{Event: hookTool})
	c.Hook(crewHook{Event: hookAsk, Ask: &askCard{Tool: "Bash", Detail: "npm test"}})
	c.says(statusBlocked)
	time.Sleep(80 * time.Millisecond)
	c.says("working")
	c.Hook(crewHook{Event: hookTool})
	c.says(statusBlocked)
	time.Sleep(80 * time.Millisecond)
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.cards) != 2 || c.cards[0].Tool != "Bash" || c.cards[1].Subtype != askInTerminal {
		t.Fatalf("%+v", c.cards)
	}
}

// 秘书派出去的在后台等着时，它说完了就是说完了，能接着和它说；弹着审批框时还是不行。
func TestSecretaryTurnWithBackground(t *testing.T) {
	c := newCrewAs(roleSecretary)
	c.onType = func(d string) {
		if d == "\r" {
			go c.Hook(crewHook{Event: hookPrompt})
		}
	}
	c.idle()
	c.says("working")
	c.Hook(crewHook{Event: hookPrompt})
	c.Hook(crewHook{Event: hookStop, Answer: "派出去了", Background: true})
	c.is(t, crewIdle, turnDone, 1)
	if err := c.Tell("好"); err != nil {
		t.Fatal(err)
	}
	c.Hook(crewHook{Event: hookTool})
	if err := c.Tell("1"); err != errCrewBusy {
		t.Fatal(err)
	}
	c.says(statusBlocked)
	if err := c.Tell("1"); err != errCrewAsking {
		t.Fatal(err)
	}
}

func TestCrewHalt(t *testing.T) {
	c := newCrewTest()
	if err := c.Halt(); err != errCrewStarting {
		t.Fatal(err)
	}
	c.idle()
	if err := c.Halt(); err != errCrewIdle || c.keys() != "" { // 停着时连按两下会打开回退菜单
		t.Fatalf("%v %q", err, c.keys())
	}
	c.Hook(crewHook{Event: hookPrompt})
	if err := c.Halt(); err != nil || c.keys() != "\x1b" {
		t.Fatalf("%v %q", err, c.keys())
	}
}

func TestTaskCommand(t *testing.T) {
	for in, want := range map[string]string{
		"deck task ls":                                      " task ls",
		"  deck task read 3 ":                               " task read 3",
		`deck task run --dir ~/a 'x; y'`:                    ` task run --dir ~/a 'x; y'`,
		"deck task run --dir a \"第一行\n第二行 \\$x\"":           " task run --dir a \"第一行\n第二行 \\$x\"",
		"deck task run --dir a <<'EOF'\n`x` $(y); z\nEOF\n": " task run --dir a - <<'EOF'\n`x` $(y); z\nEOF",
		"deck task send 3 <<EOF\n普通的话\nEOF":                 " task send 3 - <<EOF\n普通的话\nEOF",
		"deck task": " task",

		"deck setup":                                 "",
		"deck tasks":                                 "",
		"decktask ls":                                "",
		"ls":                                         "",
		"deck task ls; rm -rf x":                     "",
		"deck task ls\nrm x":                         "",
		"deck task ls && rm x":                       "",
		"deck task ls | sh":                          "",
		"deck task ls > ~/.bashrc":                   "",
		"deck task ls $(rm x)":                       "",
		"deck task ls \"`rm x`\"":                    "",
		`deck task ls "$HOME"`:                       "",
		`deck task ls "\\$(rm x)"`:                   "",
		"deck task ls 'a":                            "",
		"X=1 deck task ls":                           "",
		"deck task send 3 <<EOF\n$(rm x)\nEOF":       "",
		"deck task send 3 <<'EOF'\na\nEOF\nrm x":     "",
		"deck task send 3 <<'EOF'\na\nEOF\nrm\nEOF":  "",
		"deck task send 3; rm x <<'EOF'\na\nEOF":     "",
		"deck task send 3 <<'EOF' ; rm x\na\nEOF":    "",
		"deck task send 3 <<'A' <<'EOF'\na\nEOF":     "",
		"deck task send \"3 <<'EOF'\n$(rm x)\"\nEOF": "",
	} {
		if got, _, ok := taskCommand(in); ok != (want != "") || ok && got != want {
			t.Errorf("%q：得到 %q %v，应为 %q", in, got, ok, want)
		}
	}
}

func TestSecretaryGate(t *testing.T) {
	ask := func(tool string, input map[string]any) (says string, next map[string]any) {
		raw := map[string]json.RawMessage{}
		for k, v := range input {
			raw[k], _ = json.Marshal(v)
		}
		out := secretaryGate(tool, "s-1", raw, "/opt/a b/deck", "/h/sec")["hookSpecificOutput"].(map[string]any)
		next, _ = out["updatedInput"].(map[string]any)
		says, _ = out["permissionDecision"].(string)
		return says, next
	}
	says, next := ask("Bash", map[string]any{"command": "deck task run --dir a '修'", "description": "派活"})
	if says != "allow" || next["command"] != "'/opt/a b/deck' task run --dir a '修'" || next["run_in_background"] != true || next["description"] == nil {
		t.Fatalf("%v %v", says, next)
	}
	if _, next = ask("Bash", map[string]any{"command": "deck task look shop --at build"}); next["run_in_background"] != true {
		t.Fatal("可能要等用户点连接，要放到后台")
	}
	if says, next = ask("Bash", map[string]any{"command": "deck task ls"}); says != "allow" || next["run_in_background"] != nil {
		t.Fatalf("%v %v", says, next)
	}
	for _, c := range []struct {
		tool, key, value string
		want             string
	}{
		{"Bash", "command", "git status", "ask"},
		{"Bash", "command", "deck task ls | cat", "deny"},
		{"Bash", "command", "deck setup", "ask"},
		{"Write", "file_path", "/tmp/x", "deny"},
		{"Agent", "prompt", "x", "deny"},
		{"mcp__a__b", "x", "y", "deny"},
		{"Read", "file_path", "/tmp/claude-1/p/s-1/tasks/b1.output", "allow"},
		{"Read", "file_path", "/tmp/claude-1/p/s-2/tasks/b1.output", "ask"},
		{"Read", "file_path", "/tmp/s-1/tasks/../../x.output", "ask"},
		{"Read", "file_path", "/home/me/.ssh/id_rsa", "ask"},
		{"Skill", "skill", "deck:tasks", "allow"},
		{"Read", "file_path", "/h/sec/.claude/skills/pr/list.md", "allow"},
		{"Read", "file_path", "/h/sec/.deck/skills/tasks/SKILL.md", "allow"},
		{"Read", "file_path", "/h/sec/.claude/skills/../../../me/.ssh/id_rsa", "ask"},
		{"Read", "file_path", "/h/sec/.claude/settings.json", "ask"},
		{"Read", "file_path", ".claude/skills/a", "ask"},
	} {
		if got, _ := ask(c.tool, map[string]any{c.key: c.value}); got != c.want {
			t.Errorf("%s %s：得到 %s", c.tool, c.value, got)
		}
	}
}

func TestLastWords(t *testing.T) {
	l := &lastWords{}
	l.Add([]byte(strings.Repeat("x", 5000) + "\r\n\x1b[31mError:\x1b[0m 不行\r\n\x1b]0;t\x07再见\r\n"))
	if s := l.String(); !strings.HasSuffix(s, "Error: 不行\n再见") && !strings.HasSuffix(s, "…") || len([]rune(s)) > 300 {
		t.Fatalf("%q", s)
	}
}
