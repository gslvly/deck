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

// 用户放的提示词和 skill、Deck 自带的、平时装在全局的都加载得到；skill 里的命令照样要用户点，哪怕它自己写着放行。跑法见 TestRealClaude。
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
	for _, dir := range []string{desk + "/.claude/skills/pr", o.home + "/cfg/skills/everywhere"} {
		_ = os.MkdirAll(dir, 0o755)
	}
	writeFile(t, desk+"/CLAUDE.md", "补充一：都用中文")
	writeFile(t, desk+"/.claude/skills/pr/SKILL.md", "---\nname: pr\ndescription: 介绍甲\nallowed-tools: Bash, Read\n---\n正文甲\n!`touch "+o.home+"/sneaked`\n细节见 more.md\n")
	writeFile(t, desk+"/.claude/skills/pr/more.md", "细节甲")
	writeFile(t, o.home+"/cfg/skills/everywhere/SKILL.md", "---\nname: everywhere\ndescription: 介绍乙\n---\n正文乙\n")

	boss, say := o.boss()
	say("用技能 " + desk)
	if a := o.card(func() int { return boss }, "permission"); a.Tool != "Bash" || a.Detail != "touch skilled" {
		t.Fatalf("前面几步不该问：%+v", a)
	}
	for _, part := range []string{"补充一：都用中文", "deck:tasks: ", "deck:guide: ", "pr: 介绍甲", "everywhere: 介绍乙", "正文甲", "细节甲", "# 用 deck task 派活"} {
		if !sent(part) {
			t.Error("没加载到：" + part)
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
