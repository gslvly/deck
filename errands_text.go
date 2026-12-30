package main

import (
	"fmt"
	"path"
	"strings"
)

// deck task 打出来的字。

func (t Task) name() string {
	return fmt.Sprintf("任务 %d「%s」（%s）", t.ID, t.Title, strings.TrimPrefix(t.Dir, path.Dir(t.Ws)+"/"))
}

func stateText(t Task) string {
	switch {
	case t.State == taskBroken:
		return "中断了：" + t.Note
	case t.State == taskDropped:
		return "取消了：" + t.Note
	case t.State == taskQueued:
		return "在排队"
	case t.State == taskStarting:
		return "刚开，还没动静"
	case t.State == taskTrust:
		return "在等用户决定信不信任这个文件夹，屏幕右下角有卡片"
	case t.State == taskStuck:
		return "停在启动画面上，要用户到它的终端里处理"
	case t.State == taskAsking:
		return "在等用户审批或者选择"
	case t.State == taskLinger:
		return "话说完了，后台命令还在跑"
	case t.State == taskWorking || t.mine:
		return "在干活"
	case t.Next != "":
		return "停着，有句话在排队等着交给它"
	}
	text := "停下了"
	switch t.End {
	case endFailed:
		text = "出错停下了"
	case endCut:
		text = "被打断了"
	}
	if t.Sid == 0 {
		text += "，终端已经关了"
	}
	return text
}

// result 是一件任务现在的情况，带上最近一次的完整回答。
func result(t Task) string {
	text := t.name() + stateText(t) + "。"
	if t.Branch != "" {
		text += fmt.Sprintf("\n它在单独的 worktree 里：%s，分支 %s。从最近一次提交开始，原来没提交的改动不在里面。", t.Dir, t.Branch)
	}
	switch {
	case t.End == endCut && t.State == taskIdle:
		text += "\n没有完整的回答。要是用户自己打断的，他可能正直接和它说话。"
	case t.Answer != "" && t.State == taskIdle:
		text += "\n\n它最后说：\n" + t.Answer
	case t.Answer != "":
		text += "\n\n它上一次停下时说：\n" + t.Answer
	}
	return text
}

func (e *Errands) list() string {
	var b strings.Builder
	tasks := e.tasks.List()
	for _, m := range e.fleet.List() {
		about := m.About()
		name, state := about.Label, "连着"
		if about.ID == "" {
			name = "本机（" + about.Label + "）"
		}
		if !m.connected() {
			state = "没连着"
		}
		if about.ID != "" {
			state += "，还不能派活"
		}
		fmt.Fprintf(&b, "# %s：%s\n", name, state)
		sessions := m.sessions.List()
		for _, ws := range m.workspaces.List() {
			fmt.Fprintf(&b, "工作台 %s\n", ws)
			for _, s := range sessions {
				if s.Ws == ws {
					fmt.Fprintf(&b, "  - %s\n", sessionText(s, about.ID, tasks))
				}
			}
		}
		if len(m.workspaces.List()) == 0 {
			b.WriteString("还没有工作台\n")
		}
	}
	b.WriteString("\n# 任务\n")
	if len(tasks) == 0 {
		b.WriteString("还没派过\n")
	}
	for _, t := range tasks[max(0, len(tasks)-30):] {
		line := t.name() + stateText(t)
		if t.State == taskQueued || t.Next != "" {
			if by := e.tasks.blocker(t.ID); by != 0 {
				line += fmt.Sprintf("，等任务 %d", by)
			}
		}
		if t.Seen < t.News {
			line += "，有新结果你还没看"
		}
		fmt.Fprintf(&b, "- %s\n", line)
	}
	return b.String()
}

// blocker 是 id 在等哪件任务让出仓库，没有就是 0。
func (b *Tasks) blocker(id int) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	if t := b.find(id); t != nil {
		if x := b.ahead(t); x != nil {
			return x.ID
		}
	}
	return 0
}

func sessionText(s Session, at string, tasks []Task) string {
	what := "终端"
	if s.Busy {
		what = s.Fg
	}
	if s.Title != "" {
		what += "「" + s.Title + "」"
	}
	for _, t := range tasks {
		if t.At == at && t.Sid == s.Sid {
			what = fmt.Sprintf("任务 %d 的工人", t.ID)
		}
	}
	switch {
	case s.Alert != nil && s.Alert.Kind == kindApproval:
		what += "，在等用户"
	case s.Run:
		what += "，在忙"
	}
	if s.Cwd != s.Ws {
		what += "，在 " + s.Cwd
	}
	return what
}

// look 列出一个工作台里的仓库。
func (e *Errands) look(m *Machine, name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("要写看哪个工作台")
	}
	ws, err := e.workspace(m, name)
	if err != nil {
		return "", err
	}
	var r struct {
		Path  string
		Repos []struct {
			Path, About string
			Notes       []string
			Skills      []struct{ Name, About string }
		}
		Dirs []string
		More bool
	}
	if err := m.bridge.Call("repos", map[string]any{"path": ws}, &r); err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "工作台 %s\n", ws)
	if len(r.Repos) == 0 {
		b.WriteString("里面没有 git 仓库，可以直接在工作台这层派活\n")
	}
	for _, repo := range r.Repos {
		fmt.Fprintf(&b, "\n仓库 %s\n", repo.Path)
		if repo.About != "" {
			fmt.Fprintf(&b, "  %s\n", repo.About)
		}
		if len(repo.Notes) > 0 {
			fmt.Fprintf(&b, "  说明文件：%s\n", strings.Join(repo.Notes, "、"))
		}
		for _, s := range repo.Skills {
			fmt.Fprintf(&b, "  skill %s：%s\n", s.Name, s.About)
		}
	}
	if len(r.Dirs) > 0 {
		fmt.Fprintf(&b, "\n不是仓库的文件夹：%s\n", strings.Join(r.Dirs, "、"))
	}
	if r.More {
		b.WriteString("\n太多了，没有列全\n")
	}
	return b.String(), nil
}
