package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"deckweb/shell/prefs"
	"deckweb/shell/proc"
	"deckweb/shell/testkit"
)

// 用真的 Claude Code 走一遍秘书派活，接口是本机假的，不花额度，也不碰用户的设置。平时跳过，Claude Code 升级后跑一次：
//
//	DECK_REAL_CLAUDE=~/.local/bin/claude go test -run RealClaude -v ./shell
func TestRealClaude(t *testing.T) {
	o := realOffice(t, fakeModel)
	home, settings := o.home, o.hub.settings
	_ = os.MkdirAll(home+"/secretary", 0o755)
	testkit.WriteFile(t, home+"/secretary/settings.json", `{"permissions":{"ask":["Bash(ls:*)"]}}`)
	got := make(chan error, 1)
	boss, say := o.boss()
	say("派活")
	o.reads(boss, "Doyouwanttoproceed") // 用户在秘书的设置里写了 ls 要问，就还是问
	if len(o.hub.tasks.List()) != 0 {
		t.Fatal("没点就往下走了")
	}
	if a := o.card(func() int { return boss }, "permission"); a.Tool != "Bash" || !strings.Contains(a.Detail, "ls ~") {
		t.Fatalf("%+v", a)
	}
	o.here.mail.Post(boss, "记一句") // 弹着审批框，不能变成按键
	time.Sleep(1500 * time.Millisecond)
	if o.here.mail.Waiting(boss) != 1 {
		t.Fatal("弹着审批框，回复却交过去了")
	}
	o.press(boss, "approve", "")
	o.state(1, taskAsking) // touch 要审批
	o.reads(boss, "ls点了才跑")
	testkit.Eventually(t, "说完了才交过去", func() bool { return o.here.mail.Waiting(boss) == 0 })
	o.reads(boss, "知道了")
	say("追加1")
	o.reads(boss, "汇报：它正在等用户审批")
	if strings.Contains(plainScreen(o.screen(o.task(1).Sid)), "登录修好了") {
		t.Fatal("秘书替用户批了")
	}
	time.Sleep(500 * time.Millisecond)
	if a := o.card(func() int { return o.task(1).Sid }, "permission"); a.Tool != "Bash" || a.Detail != "touch x" {
		t.Fatalf("%+v", a)
	}
	o.press(o.task(1).Sid, "approve", "")
	o.reads(o.task(1).Sid, "Makeautomodeyourdefault") // Claude 只推荐这一次，点掉才算停下。秘书那里不弹，它不读用户平时的设置
	time.Sleep(500 * time.Millisecond)
	o.types(o.task(1).Sid, "\x1b")
	o.reads(boss, "汇报：任务1「修登录x$y」（shop/api）停下了")
	o.reads(boss, "登录修好了")

	say("追加后台")
	o.state(1, taskLinger)
	o.reads(boss, "后台也跑完了")
	if strings.Contains(plainScreen(o.screen(boss)), "先停一下") {
		t.Fatal("后台没跑完就汇报了")
	}
	say("追加提问")
	o.state(1, taskAsking)
	o.types(o.task(1).Sid, "\x1b") // 用户按了 Esc
	o.reads(boss, "被打断了")
	say("追加提问")
	o.state(1, taskAsking)
	say("叫停")
	testkit.Eventually(t, "叫停了", func() bool { return o.task(1).News == 4 && o.task(1).End == endCut })
	say("追加出错")
	o.reads(boss, "出错停下了")

	say("换个仓库")
	if a := o.card(func() int { return o.task(2).Sid }, subtypeTrust); a.Dir != home+"/shop/web" {
		t.Fatalf("%+v", a)
	}
	o.press(o.task(2).Sid, "deny", "")
	testkit.Eventually(t, "取消", func() bool { return o.task(2).State == taskDropped })
	say("换个仓库")
	o.card(func() int { return o.task(3).Sid }, subtypeTrust)
	o.press(o.task(3).Sid, "approve", "")
	o.state(3, taskIdle)
	for _, s := range o.here.sessions.List() { // 记过了，它自己不再问
		if strings.Contains(plainScreen(o.screen(s.Sid)), "Trustthis") {
			t.Fatal("记过信任还在问")
		}
	}
	say("追加提问") // 留一件没完的，等秘书回来补报
	o.state(1, taskAsking)
	o.hub.FromMain(mustJSON(map[string]any{"m": "kill", "sid": boss}))
	o.hub.FromMain(mustJSON(map[string]any{"m": "kill", "sid": o.task(1).Sid}))

	// 关了再开，接着原来的对话，断了的先说
	session := settings.Get().Secretary
	testkit.Eventually(t, "记下对话", func() bool { return settings.Get().Secretary != "" })
	o.hub.secretary.Open(120, 40, false, func(_ int, err error) { got <- err })
	if err := <-got; err != nil {
		t.Fatal(err)
	}
	boss = o.hub.secretary.sid
	o.reads(boss, "有这些事")
	o.reads(boss, "知道了")
	if settings.Get().Secretary != session {
		t.Fatal("没接着原来的对话")
	}
}

// realOffice 是用真的 claude 开的一套，设置在临时目录里，接口是 model。
func realOffice(t *testing.T, model http.HandlerFunc) *office {
	t.Helper()
	claude := os.Getenv("DECK_REAL_CLAUDE")
	if claude == "" {
		t.Skip("没给 DECK_REAL_CLAUDE")
	}
	api := httptest.NewServer(model)
	t.Cleanup(api.Close)
	deck, err := buildDeck()
	if err != nil {
		t.Fatal(err)
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	testkit.WriteFile(t, home+"/.zshrc", "")
	for _, dir := range []string{"shop/api", "shop/web", "cfg"} {
		_ = os.MkdirAll(filepath.Join(home, dir), 0o755)
		if dir != "cfg" {
			if out, err := exec.Command("git", "init", "-q", filepath.Join(home, dir)).CombinedOutput(); err != nil {
				t.Fatalf("%s", out)
			}
		}
	}
	// 秘书待的地方和 web 没信任过；用户平时的权限设置不管秘书
	testkit.WriteFile(t, home+"/cfg/.claude.json", string(mustJSON(map[string]any{
		"hasCompletedOnboarding": true, "theme": "dark", "projects": map[string]any{home + "/shop/api": map[string]any{"hasTrustDialogAccepted": true}}})))
	// 还装过 deck setup，审批不能报成两件事
	hooks := map[string]any{}
	for _, event := range []string{"PermissionRequest", "Notification", "Stop"} {
		hooks[event] = []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": deck + " hook"}}}}
	}
	testkit.WriteFile(t, home+"/cfg/settings.json", `{"hooks":`+string(mustJSON(hooks))+`,"skipDangerousModePermissionPrompt":true,"permissions":{"defaultMode":"bypassPermissions","allow":["Bash(ls:*)"],"ask":["Bash(touch:*)"]}}`)
	o := &office{t: t, home: home, bridge: deck, page: &fakeConn{}}
	settings := prefs.Load(filepath.Join(home, "conf/settings.json"))
	settings.Change(func(s *prefs.Data) { s.Workspaces = []string{home + "/shop"} })
	o.hub, o.here = newHub(proc.Program(func() *exec.Cmd {
		c := exec.Command(deck, "bridge", "--socket", home+"/s", "--trash="+home+"/trash", "--claude="+claude, "--secretary="+home+"/secretary")
		for _, kv := range os.Environ() {
			if !strings.HasPrefix(kv, "CLAUDE") && !strings.HasPrefix(kv, "ANTHROPIC") {
				c.Env = append(c.Env, kv)
			}
		}
		c.Env = append(c.Env, "HOME="+home, "CLAUDE_CONFIG_DIR="+home+"/cfg", "CLAUDE_CODE_TMPDIR="+home+"/tmp", "ANTHROPIC_BASE_URL="+api.URL, "ANTHROPIC_AUTH_TOKEN=x", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "DISABLE_AUTOUPDATER=1")
		return c
	}), &fakeDesktop{}, settings)
	o.hub.AttachMain(o.page, map[string]any{"t": "shell"})
	if err := o.here.Connect(); err != nil {
		t.Fatal(err)
	}
	testkit.Eventually(t, "bridge", o.here.connected)
	go o.here.Watch()
	t.Cleanup(func() {
		if t.Failed() {
			for _, s := range o.here.sessions.List() {
				t.Logf("== 终端 %d %+v\n%s", s.Sid, s, plainScreen(o.screen(s.Sid)))
			}
			t.Logf("%+v", o.hub.tasks.List())
		}
		o.quit()
	})
	return o
}

// boss 打开秘书，信任它的文件夹，返回它的终端和对它说话的办法。
func (o *office) boss() (sid int, say func(string)) {
	o.t.Helper()
	got := make(chan error, 1)
	o.hub.secretary.Open(120, 40, false, func(_ int, err error) { got <- err })
	if err := <-got; err != nil {
		o.t.Fatal(err)
	}
	boss := o.hub.secretary.sid
	o.card(func() int { return boss }, subtypeTrust)
	o.press(boss, "approve", "")
	o.reads(boss, "manualmodeon")
	time.Sleep(500 * time.Millisecond)
	return boss, func(text string) {
		o.types(boss, text)
		time.Sleep(400 * time.Millisecond)
		o.types(boss, "\r")
	}
}

var screenCodes = regexp.MustCompile(`\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b\[[0-9;?<>=]*[a-zA-Z]|\x1b.|[\s\x00-\x1f]`)

// plainScreen 去掉控制符和空白：全屏界面一格一格地画，空格靠不住。
func plainScreen(s string) string { return screenCodes.ReplaceAllString(s, "") }

func (o *office) reads(sid int, part string) {
	o.t.Helper()
	for end := time.Now().Add(20 * time.Second); !strings.Contains(plainScreen(o.screen(sid)), part); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			o.t.Fatalf("终端 %d 里等不到「%s」", sid, part)
		}
	}
}

type modelBlock struct {
	Type    string          `json:"type"`
	Text    string          `json:"text"`
	Content json.RawMessage `json:"content"`
	IsError bool            `json:"is_error"`
}

// fakeModel 冒充 Messages 接口，照最近一句话演。没有 Edit 工具的是秘书。
func fakeModel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Model    string
		Tools    []struct{ Name string }
		Messages []struct {
			Role    string
			Content json.RawMessage
		}
	}
	if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&req) != nil || !strings.HasSuffix(r.URL.Path, "/messages") {
		_, _ = w.Write([]byte(`{"input_tokens":1}`))
		return
	}
	blocks := func(raw json.RawMessage) (list []modelBlock) {
		var text string
		if json.Unmarshal(raw, &text) == nil {
			return []modelBlock{{Type: "text", Text: text}}
		}
		_ = json.Unmarshal(raw, &list)
		return list
	}
	known := regexp.MustCompile(`<task-notification>|用技能|记一句|派活|追加\S*|换个仓库|叫停|有这些事|修登录|后台|提问|出错|看看`)
	step, said, result := 0, "", ""
	for i := len(req.Messages) - 1; i >= 0 && said == ""; i-- {
		m := req.Messages[i]
		if m.Role == "assistant" {
			step++
			continue
		}
		for _, b := range blocks(m.Content) {
			if b.Type == "tool_result" && result == "" {
				for _, c := range blocks(b.Content) {
					result += c.Text
				}
			}
			if b.Type == "text" && m.Role == "user" && !strings.HasPrefix(b.Text, "<system-reminder>\n#") && !strings.HasPrefix(b.Text, "Base directory for this skill") && known.MatchString(b.Text) {
				said = b.Text
			}
		}
	}
	hasEdit := slices.ContainsFunc(req.Tools, func(t struct{ Name string }) bool { return t.Name == "Edit" })
	bash := func(command string, back bool) (string, any) {
		return "Bash", map[string]any{"command": command, "description": "跑", "run_in_background": back}
	}
	tool, input := "", any(nil)
	text := "好"
	run := func(command string) {
		if step == 0 {
			tool, input = bash(command, false)
		}
		text = "发出去了"
	}
	key := known.FindString(said)
	switch {
	case len(req.Tools) == 0:
		text = "标题"
	case key == "<task-notification>" && !hasEdit:
		if step == 0 {
			tool, input = "Read", map[string]any{"file_path": regexp.MustCompile(`<output-file>(.*?)</output-file>`).FindStringSubmatch(said)[1]}
		}
		text = "汇报：" + regexp.MustCompile(`(?m)^\s*\d+[\t→]`).ReplaceAllString(result, "")
	case key == "<task-notification>":
		text = "后台也跑完了"
	case !hasEdit && key == "用技能":
		_, dir, _ := strings.Cut(said, "用技能 ")
		dir = strings.Fields(dir + " .")[0]
		switch step {
		case 0:
			tool, input = "Skill", map[string]any{"skill": "deck:tasks"}
		case 1:
			tool, input = "Skill", map[string]any{"skill": "deck:pr"}
		case 2:
			tool, input = "Read", map[string]any{"file_path": dir + "/skills/pr/more.md"}
		case 4:
			tool, input = "Read", map[string]any{"file_path": filepath.Join(dir, "../cfg/else.md")}
		case 3:
			tool, input = bash("cd "+dir+"/.. && rm -rf junk && for f in $(echo skilled); do touch \"$f\"; done; echo 1 > cfg/skills/made", false) // 平时最爱问的几种
		default:
			text = "技能用完了"
		}
	case !hasEdit && key == "派活":
		switch step {
		case 0:
			tool, input = bash("ls ~", false)
		case 1:
			if text = "ls 没跑成"; strings.Contains(result, "shop") {
				tool, input = bash("deck task run --dir ~/shop/api <<'EOF'\n修登录 `x` $y\n第二行\nEOF", false)
			}
		default:
			text = "ls点了才跑，派出去了"
		}
	case !hasEdit && key == "换个仓库":
		run("deck task run --dir ~/shop/web 看看")
	case !hasEdit && key == "叫停":
		run("deck task stop 1")
	case !hasEdit && strings.HasPrefix(key, "追加"):
		run("deck task send 1 '" + strings.TrimPrefix(key, "追加") + "'")
	case !hasEdit:
		text = "知道了"
	case key == "修登录" && step == 0:
		tool, input = bash("touch x", false)
	case key == "修登录":
		text = "登录修好了"
	case key == "后台" && step == 0:
		tool, input = bash("sleep 3", true)
	case key == "后台":
		text = "先停一下"
	case key == "提问" && step == 0:
		tool, input = "AskUserQuestion", map[string]any{"questions": []any{map[string]any{"question": "全文还是摘要", "header": "选", "multiSelect": false,
			"options": []any{map[string]any{"label": "全文", "description": "a"}, map[string]any{"label": "摘要", "description": "b"}}}}}
	case key == "出错":
		w.Header().Set("content-type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"type":"error","error":{"type":"invalid_request_error","message":"坏了"}}`))
		return
	}
	block, delta, stop := map[string]any{"type": "text", "text": ""}, map[string]any{"type": "text_delta", "text": text}, "end_turn"
	if tool != "" {
		block = map[string]any{"type": "tool_use", "id": fmt.Sprintf("toolu_%d", time.Now().UnixNano()), "name": tool, "input": map[string]any{}}
		delta, stop = map[string]any{"type": "input_json_delta", "partial_json": string(mustJSON(input))}, "tool_use"
	}
	w.Header().Set("content-type", "text/event-stream")
	for _, e := range []map[string]any{
		{"type": "message_start", "message": map[string]any{"id": fmt.Sprintf("msg_%d", time.Now().UnixNano()), "type": "message", "role": "assistant", "model": req.Model, "content": []any{}, "usage": map[string]any{"input_tokens": 1, "output_tokens": 1}}},
		{"type": "content_block_start", "index": 0, "content_block": block},
		{"type": "content_block_delta", "index": 0, "delta": delta},
		{"type": "content_block_stop", "index": 0},
		{"type": "message_delta", "delta": map[string]any{"stop_reason": stop}, "usage": map[string]any{"output_tokens": 1}},
		{"type": "message_stop"},
	} {
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e["type"], mustJSON(e))
	}
}
