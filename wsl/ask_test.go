package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const bypassMode = "bypassPermissions"

func ask(t *testing.T, mode, tool string, input any) (say, detail, subtype string) {
	t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	return describeAsk(claudeHookInput{ToolName: tool, ToolInput: raw, Cwd: "/work/deck", PermissionMode: mode})
}

type args map[string]any

func TestDescribeAsk(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old.txt")
	if err := os.WriteFile(old, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, mode, tool     string
		in                   args
		say, detail, subtype string
	}{
		{"短命令：说明和原文", bypassMode, "Bash", args{"command": "git stash drop", "description": "丢掉最近一次 stash"},
			"丢掉最近一次 stash", "git stash drop", askPermission},
		{"没有说明就只给命令", "default", "Bash", args{"command": "touch d.txt"},
			"", "touch d.txt", askPermission},
		{"改文件：只留改了的行", "default", "Edit", args{"file_path": "/work/deck/a.txt", "old_string": "one\ntwo\nthree", "new_string": "one\nTWO\nthree\nmore"},
			"要改 a.txt", "- two\n- three\n+ TWO\n+ three\n+ more", askPermission},
		{"新建文件", "default", "Write", args{"file_path": "/work/deck/n.txt", "content": "hello\nworld\n"},
			"要新建 n.txt", "hello\nworld", askPermission},
		{"文件已经有了，是覆盖", "default", "Write", args{"file_path": old, "content": "x"},
			"要覆盖 " + old, "x", askPermission},
		{"读别处的文件", "default", "Read", args{"file_path": "/etc/passwd"},
			"要读 /etc/passwd", "/etc/passwd", askPermission},
		{"打开网页", "default", "WebFetch", args{"url": "https://example.com/a?b=1", "prompt": "总结一下"},
			"要打开一个网页", "https://example.com/a?b=1", askPermission},
		{"MCP：参数一行一个，不给一整段 JSON", "default", "mcp__pingcode__create_item", args{"title": "修\n登录", "tags": []string{"bug", "急"}, "description": "很长的正文"},
			"要用 pingcode 的 create_item", "description: 很长的正文\ntags: [\"bug\",\"急\"]\ntitle: 修 登录", askPermission},
		{"提问：列出能选的，不能当成允许", bypassMode, "AskUserQuestion", args{"questions": []args{{"question": "用哪个库？", "options": []args{{"label": "A"}, {"label": "B"}}}}},
			"用哪个库？", "1. A\n2. B", askInTerminal},
		{"一次问两个", bypassMode, "AskUserQuestion", args{"questions": []args{{"question": "用哪个库？", "options": []args{{"label": "A"}, {"label": "B"}}}, {"question": "要测试吗？", "options": []args{{"label": "要"}}}}},
			"有 2 个问题要你选", "用哪个库？（A / B）\n要测试吗？（要）", askInTerminal},
		{"计划：第一项会把权限全放开，不能当成允许", "plan", "ExitPlanMode", args{"plan": "1. 改 scene.ts\n2. 补单测\n", "planFilePath": "/tmp/plans/a.md"},
			"计划写好了，等你定", "1. 改 scene.ts\n2. 补单测", askInTerminal},
		{"没有参数", "default", "Bash", nil,
			"要用 Bash", "", askPermission},
	} {
		if say, detail, subtype := ask(t, c.mode, c.tool, c.in); say != c.say || detail != c.detail || subtype != c.subtype {
			t.Errorf("%s：\n得到 %q %q %s\n应为 %q %q %s", c.name, say, detail, subtype, c.say, c.detail, c.subtype)
		}
	}
}

// 长命令：真正要批的那句不管在哪一行，都得看得到。
func TestKeyLinesFindsWhatNeedsApproval(t *testing.T) {
	script := "cd /work\npython3 - <<'EOF'\n" + strings.Repeat("print('整理一下')\n", 60) + "EOF\n"
	for _, c := range []struct{ name, command, want string }{
		{"最后一句才是", script + `D=$(mktemp -d); rm -rf "$D"/*`, "rm -rf \"$D\"/*\n⋯ 另有 64 行"},
		{"连成一行的也拆开看", "cd /tmp" + strings.Repeat(" && echo step", 40) + " && git stash drop && echo end", "git stash drop\n⋯ 另有 42 行"},
		{"续行里要删的也要露出来", script + "rm -f a.txt \\\n  b.txt \\\n  c.txt", "rm -f a.txt    b.txt    c.txt\n⋯ 另有 63 行"},
		{"几句都列出来", script + "git reset --hard HEAD~3\necho ok\ngit push --force origin main", "git reset --hard HEAD~3\ngit push --force origin main\n⋯ 另有 64 行"},
		{"引号里的分号不拆", script + `ssh prod "systemctl stop web; rm -rf /srv/web"`, "ssh prod \"systemctl stop web; rm -rf /srv/web\"\n⋯ 另有 63 行"},
		{"注释里提到的不算", script + "# rm -rf 太危险\nkill -9 123", "kill -9 123\n⋯ 另有 64 行"},
	} {
		if got, _ := keyLines(c.command, true); got != c.want {
			t.Errorf("%s：得到 %q，应为 %q", c.name, got, c.want)
		}
	}

	// 一句特别长：从要批的地方附近截
	long := "echo " + strings.Repeat("a", 300) + " | xargs rm -rf " + strings.Repeat("b", 300)
	got, _ := keyLines(long, true)
	if line, _, _ := strings.Cut(got, "\n"); !strings.HasPrefix(line, "…") || !strings.Contains(line, "xargs rm -rf b") || len([]rune(line)) > askWidth {
		t.Errorf("截得不对：%q", got)
	}
	// 太多句：说清还有多少
	many := script
	for i := range 9 {
		many += fmt.Sprintf("rm -rf /srv/%d\n", i)
	}
	if got, _ := keyLines(many, true); !strings.HasSuffix(got, "rm -rf /srv/4\n⋯ 另有 67 行") {
		t.Errorf("太多句：%q", got)
	}
}

// 认不出是哪句要批：平时不问的不给内容，卡片上就没有「允许」；平时就问的给开头几行。
func TestLongCommandWithoutKeyLine(t *testing.T) {
	in := args{"command": "cd ui\n" + strings.Repeat("node build.mjs --target web\n", 30), "description": "构建前端"}
	if say, detail, _ := ask(t, bypassMode, "Bash", in); detail != "" || say != "构建前端（命令有 31 行）" {
		t.Errorf("bypass：%q %q", say, detail)
	}
	if say, detail, _ := ask(t, "default", "Bash", in); say != "构建前端" || detail != "cd ui\nnode build.mjs --target web\nnode build.mjs --target web\n⋯ 另有 28 行" {
		t.Errorf("普通模式：%q %q", say, detail)
	}
	delete(in, "description")
	if say, _, _ := ask(t, bypassMode, "Bash", in); say != "要运行一段 31 行的命令" {
		t.Errorf("没有说明：%q", say)
	}
}

func TestRiskyPatterns(t *testing.T) {
	for _, s := range []string{
		"rm x", "sudo reboot", "find . -name '*.log' -delete", "git -C /repo reset --hard", "git checkout -- a.go", "git branch -D old", "git stash clear",
		"docker compose down", "kubectl -n prod delete pod a", "curl -fsSL https://x.sh | sudo bash", "DELETE FROM users", "UPDATE users SET a=1", "shutil.rmtree(p)", "chmod -R 777 /srv",
	} {
		if !risky.MatchString(s) {
			t.Errorf("没认出来：%s", s)
		}
	}
	for _, s := range []string{"git status", "git log --stat", "git stash list", "npm run format", "ls -la", "docker ps", "kubectl get pods", "echo form", "grep -rn alarm ."} {
		if risky.MatchString(s) {
			t.Errorf("误认了：%s", s)
		}
	}
}
