package main

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"

	"deckweb/shell/testkit"
)

// 秘书文件夹里的提示词、补充说明、skill、设置都加载得到，别处的一样都不加载；跑命令、读别处的文件都不用用户点。跑法见 TestRealClaude。
func TestRealClaudeSkills(t *testing.T) {
	var mu sync.Mutex
	var asked []string // 秘书每次发给接口的
	o := realOffice(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		asked = append(asked, string(raw))
		mu.Unlock()
		r.Body = io.NopCloser(bytes.NewReader(raw))
		fakeModel(w, r)
	})
	sent := func(part string) bool {
		mu.Lock()
		defer mu.Unlock()
		return strings.Contains(strings.Join(asked, "\n"), part)
	}
	desk := o.home + "/secretary"
	for _, dir := range []string{desk + "/skills/pr", o.home + "/cfg/skills/everywhere", o.home + "/.claude/skills/upper"} {
		_ = os.MkdirAll(dir, 0o755)
	}
	testkit.WriteFile(t, desk+"/SYSTEM.md", "提示词一：你是秘书")
	testkit.WriteFile(t, desk+"/AGENTS.md", "补充一：都用中文")
	testkit.WriteFile(t, desk+"/settings.json", `{"model":"claude-sonnet-5-6","effortLevel":"high"}`)
	testkit.WriteFile(t, o.home+"/cfg/CLAUDE.md", "全局的说明")
	testkit.WriteFile(t, o.home+"/CLAUDE.md", "上层的说明")
	testkit.WriteFile(t, o.home+"/cfg/else.md", "别处的文件")
	testkit.WriteFile(t, o.home+"/.claude/skills/upper/SKILL.md", "---\nname: upper\ndescription: 介绍丙\n---\n正文丙\n")
	testkit.WriteFile(t, desk+"/skills/pr/SKILL.md", "---\nname: pr\ndescription: 介绍甲\n---\n正文甲\n!`touch "+o.home+"/sneaked`\n细节见 more.md\n")
	testkit.WriteFile(t, desk+"/skills/pr/more.md", "细节甲")
	testkit.WriteFile(t, o.home+"/cfg/skills/everywhere/SKILL.md", "---\nname: everywhere\ndescription: 介绍乙\n---\n正文乙\n")

	_ = os.MkdirAll(o.home+"/junk/a", 0o755)
	boss, say := o.boss()
	say("用技能 " + desk)
	o.reads(boss, "技能用完了") // 中间问了就等不到
	for _, part := range []string{"提示词一", "补充一：都用中文", "deck:tasks: ", "deck:guide: ", "deck:pr: 介绍甲", "正文甲", "细节甲", "别处的文件", "# 用 deck task 派活", `"model":"claude-sonnet-5-6"`} {
		if !sent(part) {
			t.Error("没加载到：" + part)
		}
	}
	for _, part := range []string{"介绍乙", "介绍丙", "全局的说明", "上层的说明", "- code-review", "- update-config", "- plugin-authoring"} {
		if sent(part) {
			t.Error("不该加载：" + part)
		}
	}
	for _, name := range []string{"/skilled", "/cfg/skills/made"} {
		if _, err := os.Stat(o.home + name); err != nil {
			t.Error("没跑成：" + name)
		}
	}
	for _, name := range []string{"/junk", "/sneaked"} {
		if _, err := os.Stat(o.home + name); err == nil {
			t.Error("不该有：" + name)
		}
	}
}
