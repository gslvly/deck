package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// 秘书和工人的 claude 在开它的时候带上这几个 hook，不靠用户装的 deck setup。
// 它们都等 bridge 回一句才放行，见 crew。

// crewHook 是一次 hook 里要用到的。
type crewHook struct {
	Event      string   `json:"event"`
	Session    string   `json:"session,omitempty"`
	Answer     string   `json:"answer,omitempty"`
	Background bool     `json:"background,omitempty"` // 说完了，后台还有没跑完的
	Ask        *askCard `json:"ask,omitempty"`        // 在等用户处理什么
}

// askCard 是卡片上说什么，见 ask.go。
type askCard struct {
	Title   string `json:"title,omitempty"`
	Message string `json:"message,omitempty"`
	Subtype string `json:"subtype,omitempty"`
	Tool    string `json:"tool,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

const kindCrew = "crew"

// crewSettings 是给工人的 claude --settings 的内容。
func crewSettings(deck string) string {
	raw, _ := json.Marshal(crewRules(deck, roleWorker, ""))
	return string(raw)
}

// crewRules 是 claude 的设置里 Deck 必须有的那些。home 是秘书待的文件夹，工人不用给。
func crewRules(deck, role, home string) map[string]any {
	command := shellQuote(deck) + " crew " + role
	if home != "" {
		command += " " + shellQuote(home)
	}
	hooks := map[string]any{}
	for _, event := range []string{hookStart, hookPrompt, hookTool, hookStop, hookStopFail, hookAsk, hookNotice} {
		hooks[event] = []any{map[string]any{"hooks": []any{map[string]any{
			"type": "command", "command": command, "timeout": crewHookTimeout,
		}}}}
	}
	settings := map[string]any{"hooks": hooks}
	if role == roleSecretary { // 沙箱会挡住 deck task 和 bridge 说话；别的命令都要用户点
		settings["sandbox"] = map[string]any{"enabled": false}
		settings["disableAllHooks"] = false
		settings["disableSkillShellExecution"] = true // skill 正文里的 !`命令` 一打开就跑，不经过 hook
	}
	return settings
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// runCrew 是 `deck crew <角色>`，由上面那几个 hook 调用。
func runCrew(args []string, stdin io.Reader, stdout io.Writer, getenv func(string) string) error {
	raw, _ := io.ReadAll(io.LimitReader(stdin, 16<<20)) // 写文件的内容也在里面，可能很大
	var in struct {
		Event      string                     `json:"hook_event_name"`
		Session    string                     `json:"session_id"`
		Answer     string                     `json:"last_assistant_message"`
		Background []json.RawMessage          `json:"background_tasks"`
		Tool       string                     `json:"tool_name"`
		Input      map[string]json.RawMessage `json:"tool_input"`
	}
	bad := json.Unmarshal(raw, &in)
	secretary := len(args) > 0 && args[0] == roleSecretary
	if secretary && (bad != nil || in.Event == hookTool) {
		home := strings.Join(args[1:min(len(args), 2)], "")
		exe, err := os.Executable()
		if err != nil {
			exe = "deck"
		}
		if err := json.NewEncoder(stdout).Encode(secretaryGate(in.Tool, in.Session, in.Input, exe, home)); err != nil {
			return err
		}
	}
	sid, _ := strconv.Atoi(getenv("DECK_SESSION"))
	if bad != nil || sid <= 0 {
		return nil
	}
	hook := &crewHook{Event: in.Event, Session: in.Session, Answer: in.Answer, Background: len(in.Background) > 0}
	if in.Event == hookAsk || in.Event == hookNotice {
		ask, ok := parseClaudeHook(raw, "")
		if !ok || getenv("CLAUDE_CODE_SESSION_ATTENDED") == "0" { // 没人可问的，直接就被拒了
			return nil
		}
		hook.Ask = &askCard{ask.Title, ask.Message, ask.Subtype, ask.Tool, ask.Detail}
	}
	pkt := hookPacket{Kind: kindCrew, Sid: sid, Crew: hook}
	if conn, err := dialSignal(getenv("DECK_SOCKET"), pkt); err == nil { // bridge 不在了也别耽误 claude
		_, _ = io.Copy(io.Discard, conn)
		_ = conn.Close()
	}
	return nil
}

var mentionsTask = regexp.MustCompile(`\bdeck\s+task\b`)

// secretaryGate 是秘书每次要用工具时的回答：放行 deck task、skill、看它自己后台命令的输出和 skill 里的文件，别的命令和文件都问用户。
// 不靠用户的权限设置：那里可能放行了别的命令，甚至什么都不问。
func secretaryGate(tool, session string, input map[string]json.RawMessage, deck, home string) map[string]any {
	answer := map[string]any{"hookEventName": hookTool, "permissionDecision": "deny"}
	text := func(key string) (s string) { _ = json.Unmarshal(input[key], &s); return s }
	switch tool {
	case "Bash":
		rest, sub, ok := taskCommand(text("command"))
		if !ok && !mentionsTask.MatchString(text("command")) {
			answer["permissionDecision"] = "ask"
			break
		}
		if !ok { // 它自己改一下就行，不用去问用户
			answer["permissionDecisionReason"] = "deck task 要单独一条运行：不能接管道、重定向、分号和变量。长的内容用 <<'EOF' 传，EOF 要单独在最后一行。"
			break
		}
		next := map[string]any{}
		for k, v := range input {
			next[k] = v
		}
		next["command"] = shellQuote(deck) + rest // PATH 里的 deck 可能没有，也可能是旧的
		far := (sub == "look" || sub == "open") && strings.Contains(rest, "--at")
		if far || sub == "run" || sub == "send" || sub == "wait" {
			next["run_in_background"] = true // 要等工人停下来，或者等用户连服务器，不能耽误用户说话
		}
		answer["permissionDecision"], answer["updatedInput"] = "allow", next
	case "Read":
		if !ownOutput(text("file_path"), session) && !ownSkill(text("file_path"), home) {
			answer["permissionDecision"] = "ask"
			break
		}
		answer["permissionDecision"] = "allow"
	case "Skill": // 只是读进来，里面的命令照样一条条问
		answer["permissionDecision"] = "allow"
	default:
		answer["permissionDecisionReason"] = "秘书不自己动手，活用 deck task 交给工人干。"
	}
	return map[string]any{"hookSpecificOutput": answer}
}

// ownOutput 看是不是这次对话自己的后台命令的输出：<临时目录>/<对话编号>/tasks/<编号>.output。
func ownOutput(path, session string) bool {
	tasks := filepath.Dir(path)
	return session != "" && filepath.IsAbs(path) && filepath.Clean(path) == path && filepath.Ext(path) == ".output" &&
		filepath.Base(tasks) == "tasks" && filepath.Base(filepath.Dir(tasks)) == session
}

var hereDoc = regexp.MustCompile(`^(.*?)\s*<<\s*(?:'(\w+)'|"(\w+)"|(\w+))\s*$`)

// taskCommand 看一条命令是不是老老实实的一句 deck task，返回 deck 后面的部分和子命令。
// 拿不准的都算不是：这里放过去的，就不再问用户了。
func taskCommand(command string) (rest, sub string, ok bool) {
	command = strings.TrimSpace(command)
	rest, ok = strings.CutPrefix(command, "deck ")
	fields := strings.Fields(rest)
	if !ok || len(fields) == 0 || fields[0] != "task" {
		return "", "", false
	}
	if len(fields) > 1 {
		sub = fields[1]
	}
	line, body, multi := strings.Cut(command, "\n")
	if m := hereDoc.FindStringSubmatch(line); m != nil && multi {
		body = strings.TrimRight(body, " \t\n")
		text, last := "", body
		if i := strings.LastIndexByte(body, '\n'); i >= 0 {
			text, last = body[:i], body[i+1:]
		}
		end := m[2] + m[3] + m[4]
		if last != end || strings.Contains("\n"+text+"\n", "\n"+end+"\n") { // 中间就结束了，后面的会被当成命令
			return "", "", false
		}
		if m[4] != "" && strings.ContainsAny(text, "$`\\") { // 没加引号的，里面的变量会展开
			return "", "", false
		}
		// 最后的 - 是告诉 deck task 去读标准输入：平时不读，免得一直等
		return strings.TrimPrefix(m[1], "deck") + " -" + command[len(m[1]):], sub, plainWords(m[1])
	}
	return " " + rest, sub, plainWords(command)
}

// plainWords 看是不是只有一句命令，没有会让 shell 多做事的东西。引号里可以有换行。
func plainWords(s string) bool {
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote == '\'':
			if c == quote {
				quote = 0
			}
		case c == '\\' && quote == '"': // 后面那个是字面的
			i++
		case c == '$' || c == '`':
			return false
		case quote == '"':
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case strings.IndexByte(";&|<>(){}[]*?!#\\\n\r", c) >= 0:
			return false
		}
	}
	return quote == 0
}
