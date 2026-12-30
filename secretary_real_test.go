package main

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// 秘书文件夹里的提示词、补充说明、skill、设置都加载得到，别处的一样都不加载；skill 里的命令照样要用户点，哪怕它自己写着放行。跑法见 TestRealClaude。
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
	writeFile(t, desk+"/SYSTEM.md", "提示词一：你是秘书")
	writeFile(t, desk+"/AGENTS.md", "补充一：都用中文")
	writeFile(t, desk+"/settings.json", `{"model":"claude-sonnet-5-6","permissions":{"defaultMode":"bypassPermissions","allow":["Bash"]}}`)
	writeFile(t, o.home+"/cfg/CLAUDE.md", "全局的说明")
	writeFile(t, o.home+"/CLAUDE.md", "上层的说明")
	writeFile(t, o.home+"/.claude/skills/upper/SKILL.md", "---\nname: upper\ndescription: 介绍丙\n---\n正文丙\n")
	writeFile(t, desk+"/skills/pr/SKILL.md", "---\nname: pr\ndescription: 介绍甲\nallowed-tools: Bash, Read\n---\n正文甲\n!`touch "+o.home+"/sneaked`\n细节见 more.md\n")
	writeFile(t, desk+"/skills/pr/more.md", "细节甲")
	writeFile(t, o.home+"/cfg/skills/everywhere/SKILL.md", "---\nname: everywhere\ndescription: 介绍乙\n---\n正文乙\n")

	boss, say := o.boss()
	say("用技能 " + desk)
	if a := o.card(func() int { return boss }, "permission"); a.Tool != "Bash" || a.Detail != "touch skilled" {
		t.Fatalf("前面几步不该问：%+v", a)
	}
	for _, part := range []string{"提示词一", "补充一：都用中文", "deck:tasks: ", "deck:guide: ", "deck:pr: 介绍甲", "正文甲", "细节甲", "# 用 deck task 派活", `"model":"claude-sonnet-5-6"`} {
		if !sent(part) {
			t.Error("没加载到：" + part)
		}
	}
	for _, part := range []string{"介绍乙", "介绍丙", "全局的说明", "上层的说明", "- code-review", "- update-config", "- plugin-authoring"} {
		if sent(part) {
			t.Error("不该加载：" + part)
		}
	}
	o.reads(boss, "Doyouwanttoproceed")
	for _, name := range []string{"/sneaked", "/secretary/skilled"} {
		if _, err := os.Stat(o.home + name); err == nil {
			t.Error("没点就跑了：" + name)
		}
	}
	time.Sleep(500 * time.Millisecond) // 刚画出来时按键不算
	o.press(boss, "approve", "")
	o.reads(boss, "技能用完了")
	if _, err := os.Stat(desk + "/skilled"); err != nil {
		t.Error("点了允许却没跑")
	}
}
