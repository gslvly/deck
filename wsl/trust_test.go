package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func trustDirs(t *testing.T) (home string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		if out, err := exec.Command("git", append([]string{"-c", "user.name=a", "-c", "user.email=a@a", "-c", "protocol.file.allow=always"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v：%s", args, out)
		}
	}
	for _, dir := range []string{"ws/plain/deep", "ws/repo/nested/sub", "other/sub"} {
		_ = os.MkdirAll(filepath.Join(home, dir), 0o755)
	}
	for _, dir := range []string{"ws/repo/nested", "ws/repo", "other"} {
		git("init", "-q", filepath.Join(home, dir))
		git("-C", filepath.Join(home, dir), "commit", "-q", "--allow-empty", "-m", "x")
	}
	git("-C", home+"/other", "worktree", "add", "-q", "-b", "w", home+"/other.wt")
	git("-C", home+"/other", "submodule", "add", "-q", home+"/ws/repo/nested", "mod")
	_ = os.Symlink(home+"/other", home+"/link")
	return home
}

// 这张表是真的 Claude Code 2.1.358 的表现，一条条试出来的。
func TestTrustRules(t *testing.T) {
	home := trustDirs(t)
	file := home + "/.claude.json"
	for _, c := range []struct {
		trusted, dir string
		want         bool
	}{
		{"other", "other", true},
		{"other", "other/sub", true},
		{"other/sub", "other/sub", true},
		{"other/sub", "other", false},
		{"ws", "ws/plain/deep", true},
		{"ws", "ws/repo", false},
		{"ws/repo", "ws/repo/nested", false},
		{"ws/repo", "ws/repo/nested/sub", false},
		{"other", "other.wt", true},
		{"other.wt", "other.wt", true},
		{"other", "link", true},
		{"link", "link", false},
		{"other", "other/mod", false},
		{"other/mod", "other/mod", true},
	} {
		writeText(t, file, fmt.Sprintf(`{"projects":{%q:{"hasTrustDialogAccepted":true}}}`, filepath.Join(home, c.trusted)))
		p, err := placeOf(filepath.Join(home, c.dir))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := isTrusted(file, p); err != nil || got != c.want {
			t.Errorf("信任了 %s，开 %s：得到 %v %v", c.trusted, c.dir, got, err)
		}
	}
	for dir, key := range map[string]string{"other/sub": "other", "other.wt": "other", "other/mod": "other/mod", "ws/plain/deep": "ws/plain/deep", "link": "other"} {
		if p, _ := placeOf(filepath.Join(home, dir)); p.key != filepath.Join(home, key) {
			t.Errorf("%s 记在了 %s", dir, p.key)
		}
	}
	// 冒充成信任过的仓库的 worktree，不算
	_ = os.MkdirAll(home+"/fake", 0o755)
	raw, _ := os.ReadFile(home + "/other.wt/.git")
	writeText(t, home+"/fake/.git", string(raw))
	if p, _ := placeOf(home + "/fake"); p.key != home+"/fake" {
		t.Errorf("冒充成了 %s", p.key)
	}
}

func TestGrantTrustKeepsRest(t *testing.T) {
	home := trustDirs(t)
	file := home + "/real.json"
	before := "{\n  \"numStartups\": 12345678901234567890,\n  \"以后才有的\": {\"a\": [1, 2.50]},\n  \"projects\": {\n    \"" + home + "/other\": {\n      \"allowedTools\": [\"Bash(ls:*)\"],\n      \"hasTrustDialogAccepted\": false\n    }\n  },\n  \"z\": null\n}"
	writeText(t, file, before)
	_ = os.Chmod(file, 0o600)
	_ = os.Symlink(file, home+"/.claude.json")
	p, _ := placeOf(home + "/other/sub")
	if err := grantTrust(home+"/.claude.json", p); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(file)
	if string(after) != strings.Replace(before, "false", "true", 1) {
		t.Fatalf("别的地方变了：\n%s", after)
	}
	if st, _ := os.Stat(file); st.Mode().Perm() != 0o600 {
		t.Fatal("权限变了")
	}
	if st, _ := os.Lstat(home + "/.claude.json"); st.Mode()&os.ModeSymlink == 0 {
		t.Fatal("链接被换成了文件")
	}
	if left, _ := filepath.Glob(home + "/*.lock"); left != nil {
		t.Fatal("锁没放开")
	}

	// 新的仓库加一条，别的不动
	p, _ = placeOf(home + "/ws/repo")
	if err := grantTrust(file, p); err != nil {
		t.Fatal(err)
	}
	var got struct{ Projects map[string]map[string]any }
	raw, _ := os.ReadFile(file)
	if json.Unmarshal(raw, &got) != nil || len(got.Projects) != 2 || got.Projects[home+"/other"]["allowedTools"] == nil || !strings.Contains(string(raw), "12345678901234567890") {
		t.Fatalf("%s", raw)
	}
}

func TestGrantTrustOddFiles(t *testing.T) {
	home := trustDirs(t)
	p, _ := placeOf(home + "/other")
	// 还没有这个文件
	file := home + "/cfg/.claude.json"
	if err := grantTrust(file, p); err != nil {
		t.Fatal(err)
	}
	if ok, err := isTrusted(file, p); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if st, _ := os.Stat(file); st.Mode().Perm() != 0o600 {
		t.Fatal(st.Mode())
	}
	// 坏了的、形状不对的，一个字都不动
	for _, text := range []string{"", "{", `{"projects":[]}`, `{"projects":{"` + home + `/other":3}}`, "[]"} {
		writeText(t, file, text)
		if err := grantTrust(file, p); err == nil {
			t.Errorf("%q 应该报错", text)
		}
		if raw, _ := os.ReadFile(file); string(raw) != text {
			t.Errorf("%q 被改成了 %q", text, raw)
		}
	}
}

// Claude 同时在写：它守锁，两边写的都要留下。
func TestGrantTrustWithClaude(t *testing.T) {
	home := trustDirs(t)
	file := home + "/.claude.json"
	writeText(t, file, `{"n":0}`)
	const rounds = 60
	var all sync.WaitGroup
	all.Go(func() {
		for i := 1; i <= rounds; i++ {
			unlock, err := lockLikeClaude(file + ".lock")
			if err != nil {
				t.Error(err)
				return
			}
			raw, _ := os.ReadFile(file)
			var top map[string]any
			_ = json.Unmarshal(raw, &top)
			top["n"], top[fmt.Sprint("k", i)] = i, true
			raw, _ = json.Marshal(top)
			_ = os.WriteFile(file+".x", raw, 0o600)
			_ = os.Rename(file+".x", file)
			unlock()
			time.Sleep(time.Millisecond)
		}
	})
	var places []trustPlace
	for i := range 12 {
		dir := fmt.Sprintf("%s/ws/plain/%d", home, i)
		_ = os.MkdirAll(dir, 0o755)
		p, _ := placeOf(dir)
		places = append(places, p)
		all.Go(func() {
			if err := grantTrust(file, p); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	raw, _ := os.ReadFile(file)
	var top map[string]any
	if err := json.Unmarshal(raw, &top); err != nil || len(top) != rounds+2 {
		t.Fatalf("丢了东西：%d %v", len(top), err)
	}
	for _, p := range places {
		if ok, _ := isTrusted(file, p); !ok {
			t.Errorf("%s 没记上", p.key)
		}
	}
}

func TestLockLikeClaude(t *testing.T) {
	lock := filepath.Join(t.TempDir(), "a.lock")
	_ = os.Mkdir(lock, 0o700)
	old := time.Now().Add(-time.Minute)
	_ = os.Chtimes(lock, old, old)
	unlock, err := lockLikeClaude(lock) // 上一个没收拾的
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockLikeClaude(lock); err == nil {
		t.Fatal("别人占着也拿到了")
	}
	unlock()
	if _, err := os.Stat(lock); err == nil {
		t.Fatal("没放开")
	}
}

func TestClaudeFile(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{"HOME": home}
	get := func(k string) string { return env[k] }
	if got := claudeFile(get); got != home+"/.claude.json" {
		t.Error(got)
	}
	env["CLAUDE_CONFIG_DIR"] = home + "/c"
	if got := claudeFile(get); got != home+"/c/.claude.json" {
		t.Error(got)
	}
	writeText(t, home+"/c/.config.json", "{}")
	if got := claudeFile(get); got != home+"/c/.config.json" {
		t.Error(got)
	}
}

func TestTrustCarries(t *testing.T) {
	home := trustDirs(t)
	p, _ := placeOf(home + "/other/sub")
	if got := strings.Join(p.carries(), "\n"); got != "没有带 hook 和 MCP" {
		t.Error(got)
	}
	_ = os.MkdirAll(home+"/other/.claude", 0o755)
	writeText(t, home+"/other/.claude/settings.json", `{"apiKeyHelper":"x","hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"./setup.sh\n没有带 hook 和 MCP\u202e"}]}]}}`)
	writeText(t, home+"/other/.mcp.json", `{"mcpServers":{"db":{"command":"npx","args":["-y","db"]}}}`)
	writeText(t, home+"/other/.claude/settings.local.json", `{`)
	want := "有 .claude/settings.local.json，但读不懂\n带了 1 个 hook：SessionStart ./setup.sh 没有带 hook 和 MCP\n带了 1 个 MCP：db npx -y db\n带了 1 个别的会运行命令的设置：apiKeyHelper"
	if got := strings.Join(p.carries(), "\n"); got != want {
		t.Errorf("%s", got)
	}
}
