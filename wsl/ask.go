package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// 审批卡片上说什么。能在卡片上点「允许」，就得看得清在批什么：一句人话，加上真正要执行的内容。
// 长的只留该看的几行，注明还有多少没显示；挑不出来就不给内容，卡片上只能去终端里看。

const (
	askLines = 6   // 最多几行
	askWidth = 200 // 一行最多几个字
	askShort = 240 // 命令不超过这么多字就原样给
)

const (
	askPermission = "permission"  // 同意或不同意，按 1 / Esc
	askInTerminal = "elicitation" // 答案不止两种，只能在终端里选
)

type askInput struct {
	Description string `json:"description"`
	Command     string `json:"command"`
	FilePath    string `json:"file_path"`
	OldString   string `json:"old_string"`
	NewString   string `json:"new_string"`
	Content     string `json:"content"`
	URL         string `json:"url"`
	Plan        string `json:"plan"`
	Questions   []struct {
		Question string `json:"question"`
		Options  []struct {
			Label string `json:"label"`
		} `json:"options"`
	} `json:"questions"`
}

// describeAsk 说清一次审批：say 是一句话，内容本身就说得清时是空的；detail 是内容。
func describeAsk(hook claudeHookInput) (say, detail, subtype string) {
	var in askInput
	_ = json.Unmarshal(hook.ToolInput, &in) // 类型对不上的字段会跳过，其余照样读得出来
	tool, path := strings.TrimSpace(hook.ToolName), shortPath(in.FilePath, hook.Cwd)
	server, name, mcp := strings.Cut(strings.TrimPrefix(tool, "mcp__"), "__")
	switch {
	case tool == "AskUserQuestion":
		say, detail = describeQuestions(in)
		return say, detail, askInTerminal
	case tool == "ExitPlanMode": // 第一项是「同意，而且之后都不再问」，不能当成「允许」
		return "计划写好了，等你定", head(strings.Split(strings.TrimSpace(in.Plan), "\n"), 0), askInTerminal
	case in.Command != "":
		var lines int
		detail, lines = keyLines(in.Command, hook.PermissionMode == "bypassPermissions")
		say = summarizeText(in.Description, 160)
		if detail == "" && say == "" {
			say = fmt.Sprintf("要运行一段 %d 行的命令", lines)
		} else if detail == "" {
			say = fmt.Sprintf("%s（命令有 %d 行）", say, lines)
		}
	case tool == "Edit":
		say, detail = "要改 "+path, changedLines(in.OldString, in.NewString)
	case tool == "Write":
		say, detail = "要新建 "+path, head(strings.Split(strings.TrimRight(in.Content, "\n"), "\n"), 0)
		if _, err := os.Stat(in.FilePath); err == nil {
			say = "要覆盖 " + path
		}
	case tool == "Read":
		say, detail = "要读 "+path, in.FilePath
	case tool == "WebFetch":
		say, detail = "要打开一个网页", in.URL
	default:
		say, detail = "要用 "+tool, describeFields(hook.ToolInput)
	}
	if mcp && strings.HasPrefix(tool, "mcp__") {
		say = fmt.Sprintf("要用 %s 的 %s", server, name)
	}
	return say, detail, askPermission
}

func describeQuestions(in askInput) (say, detail string) {
	var lines []string
	for _, q := range in.Questions {
		var options, numbered []string
		for i, o := range q.Options {
			options = append(options, o.Label)
			numbered = append(numbered, fmt.Sprintf("%d. %s", i+1, o.Label)) // 和终端里的编号一样
		}
		if len(in.Questions) == 1 {
			return summarizeText(q.Question, 300), head(numbered, 0)
		}
		lines = append(lines, fmt.Sprintf("%s（%s）", summarizeText(q.Question, 160), strings.Join(options, " / ")))
	}
	return fmt.Sprintf("有 %d 个问题要你选", len(lines)), head(lines, 0)
}

// describeFields 把参数一行一个列出来。
func describeFields(raw json.RawMessage) string {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return ""
	}
	var lines []string
	for name, v := range fields {
		var text string
		if json.Unmarshal(v, &text) != nil {
			var buf bytes.Buffer
			_ = json.Compact(&buf, v)
			text = buf.String()
		}
		lines = append(lines, name+": "+strings.Join(strings.Fields(text), " "))
	}
	sort.Strings(lines)
	return head(lines, 0)
}

// changedLines 只留改了的行：- 是去掉的，+ 是加上的。
func changedLines(before, after string) string {
	a, b := strings.Split(before, "\n"), strings.Split(after, "\n")
	for len(a) > 0 && len(b) > 0 && a[0] == b[0] {
		a, b = a[1:], b[1:]
	}
	for len(a) > 0 && len(b) > 0 && a[len(a)-1] == b[len(b)-1] {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	var lines []string
	for _, l := range a {
		lines = append(lines, "- "+l)
	}
	for _, l := range b {
		lines = append(lines, "+ "+l)
	}
	return head(lines, 0)
}

// risky 是会删、会丢、收不回来，或者影响到外面的。
var risky = regexp.MustCompile(`(?i)` + strings.Join([]string{
	`\b(rm|rmdir|unlink|shred|truncate|sudo|kill|pkill|killall|taskkill)\s+[^\s=(]`,
	`\s-delete\b`, `\b(rmtree|rmSync|os\.remove|Remove-Item)\b`, `\bdd\s+\w+=`, `\bmkfs`, `\b(chmod|chown)\s+-R\b`,
	`\bgit\s+(-\S+\s+(\S+\s+)?)*(push|reset|restore|checkout|revert|clean|rebase|stash\s+(drop|clear|pop)|branch\s+-d|tag\s+-d|update-ref|filter-\w+)\b`,
	`\bdocker\s.*\b(rm|rmi|prune|down)\b`, `\bkubectl\s.*\b(delete|apply|scale|rollout|patch)\b`, `\bsystemctl\s.*\b(stop|restart|disable)\b`,
	`\b(npm|pnpm|yarn|cargo)\s+publish\b`, `\b(drop|truncate)\s+(table|database|index)\b`, `\bdelete\s+from\b`, `\bupdate\s+\S+\s+set\b`,
	`\b(curl|wget)\b.*\|\s*(sudo\s+)?\w*sh\b`, `\breg(\.exe)?\s+delete\b`,
}, "|"))

// keyLines 挑出一条命令里该看的：短的原样给；长的只留 risky 的那几句，没有就给开头。
// flagged 表示平时不问、这次有哪句被拦下了：认不出是哪句就给空的，别让人对着开头几行点允许。
// lines 是整条命令有几行，一行里用 && 连起来的分开算。
func keyLines(command string, flagged bool) (shown string, lines int) {
	command = strings.TrimSpace(command)
	all := statements(command)
	if strings.Count(command, "\n") < askLines && utf8.RuneCountInString(command) <= askShort {
		return command, len(all)
	}
	var key []string
	for _, s := range all {
		if at := risky.FindStringIndex(s); at != nil && !strings.HasPrefix(s, "#") {
			key = append(key, around(s, at[0]))
		}
	}
	switch {
	case key != nil:
		return head(key, len(all)), len(all)
	case flagged:
		return "", len(all)
	}
	return head(all[:min(3, len(all))], len(all)), len(all)
}

// statements 把命令拆成一句一句：换行、;、&&、|| 都算断开，引号里的不算，用反斜杠续行的接成一句。
func statements(command string) (out []string) {
	for _, line := range strings.Split(strings.ReplaceAll(command, "\\\n", " "), "\n") {
		quote, start := byte(0), 0
		cut := func(end, next int) {
			if s := strings.TrimSpace(line[start:end]); s != "" {
				out = append(out, s)
			}
			start = next
		}
		for i := 0; i < len(line); i++ {
			switch c := line[i]; {
			case c == '\\' && quote != '\'':
				i++
			case quote != 0:
				if c == quote {
					quote = 0
				}
			case c == '\'' || c == '"':
				quote = c
			case c == ';':
				cut(i, i+1)
			case (c == '&' || c == '|') && i+1 < len(line) && line[i+1] == c:
				cut(i, i+2)
				i++
			}
		}
		cut(len(line), len(line))
	}
	return out
}

// around 截出 at 附近的一段，at 是字节位置。
func around(s string, at int) string {
	if utf8.RuneCountInString(s) <= askWidth {
		return s
	}
	if before := []rune(s[:at]); len(before) > 40 {
		return "…" + string(before[len(before)-20:]) + s[at:]
	}
	return s
}

// head 留开头几行，每行太长也截掉，最后注明还有多少。total 是一共几行，0 表示就是 lines 这些。
func head(lines []string, total int) string {
	total = max(total, len(lines))
	if keep := askLines - 1; len(lines) > askLines {
		lines = lines[:keep]
	}
	var out []string
	for _, l := range lines {
		out = append(out, truncateRunes(strings.TrimRight(l, " \t\r"), askWidth))
	}
	if more := total - len(lines); more > 0 {
		out = append(out, fmt.Sprintf("⋯ 另有 %d 行", more))
	}
	return strings.Join(out, "\n")
}

// shortPath 在当前目录里的写相对路径，在主目录里的用 ~。
func shortPath(path, cwd string) string {
	if rel, err := filepath.Rel(cwd, path); err == nil && cwd != "" && !strings.HasPrefix(rel, "..") {
		return rel
	}
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, home+"/") {
		return "~" + path[len(home):]
	}
	return path
}
