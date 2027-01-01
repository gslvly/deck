package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"deckweb/shell/testkit"
)

// 服务器上开真的 Claude Code，那头没装过 deck setup：没登录说得出来，信任、审批、结果都拿得到。跑法见 TestRealClaude。
func TestRealClaudeFar(t *testing.T) {
	claude := os.Getenv("DECK_REAL_CLAUDE")
	if claude == "" {
		t.Skip("没给 DECK_REAL_CLAUDE")
	}
	api := httptest.NewServer(http.HandlerFunc(fakeModel))
	defer api.Close()
	b := newBranch(t)
	t.Cleanup(func() {
		if m := b.there(); t.Failed() && m != nil {
			for _, s := range m.sessions.List() {
				t.Logf("== %+v\n%s", s, plainScreen(b.drawn(s.Sid)))
			}
			t.Logf("%+v", b.hub.tasks.List())
		}
	})
	_ = os.Remove(b.far.Home + "/bin/claude")
	install := func(env string) {
		testkit.WriteFile(t, b.far.Home+"/bin/claude", "#!/bin/sh\nexport CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 DISABLE_AUTOUPDATER=1 "+env+"\nexec '"+claude+"' \"$@\"\n")
		_ = os.Chmod(b.far.Home+"/bin/claude", 0o755)
	}
	cfg := b.far.Home + "/.claude.json"
	testkit.WriteFile(t, cfg, strings.Replace(testkit.ReadFile(cfg), "{", `{"hasCompletedOnboarding":true,"theme":"dark",`, 1))

	install("")
	b.hand("api", "修登录")
	b.state(1, taskBroken)
	if why := b.task(1).Note; !strings.Contains(why, "还没登录") {
		t.Fatalf("%+v", b.task(1))
	}
	install("ANTHROPIC_BASE_URL=" + api.URL + " ANTHROPIC_AUTH_TOKEN=x")
	b.trustFar()
	testkit.WriteFile(t, cfg, `{"hasCompletedOnboarding":true,"theme":"dark"}`)
	_ = os.MkdirAll(b.far.Home+"/.claude", 0o755)
	testkit.WriteFile(t, b.far.Home+"/.claude/settings.json", `{"permissions":{"defaultMode":"default","ask":["Bash(touch:*)"]}}`) // 这一版默认是 auto，不问
	b.hand("web", "修登录")
	if a := b.wants(2, subtypeTrust); a.Dir != b.far.Home+"/proj/web" {
		t.Fatalf("%+v", a)
	}
	b.tap(2, "approve", "")
	if a := b.wants(2, "permission"); a.Tool != "Bash" || a.Detail != "touch x" {
		t.Fatalf("%+v", a)
	}
	b.tap(2, "approve", "")
	sid := b.task(2).Sid
	testkit.Eventually(t, "推荐 auto", func() bool { return strings.Contains(plainScreen(b.drawn(sid)), "Makeautomodeyourdefault") })
	time.Sleep(500 * time.Millisecond)                                                     // 刚画出来时按键不算
	b.there().bridge.Send(mustJSON(map[string]any{"m": "write", "sid": sid, "d": "\x1b"})) // Claude 只推荐这一次，点掉才算停下
	b.state(2, taskIdle)
	if b.task(2).Answer != "登录修好了" || !strings.Contains(testkit.ReadFile(cfg), "/proj/web") {
		t.Fatalf("%+v", b.task(2))
	}
}
