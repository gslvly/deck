package main

import (
	"encoding/base64"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

// OSC 7501（Program Status Protocol）：程序自己报「在干活 / 在等用户 / 完成了」。
// Claude Code 2.1.295 起会先问终端支不支持，有回应才报；Codex 直接就报。
const statusQueryReply = "\x1b]7501;?\x1b\\"

const statusBlocked = "blocked" // 停下来等用户决定：权限确认、提问、计划确认、MCP 表单

// parseOSCStatus 解析 "7501;state=blocked:app=codex:kind=permission"。
// query 表示程序在问支不支持；state 为空表示状态被清掉了。
// 带 id 的是子任务的状态，不代表整个程序，不算。
// title 是会话的标题，base64 编过；agy 只在这里报标题，不设窗口标题。
func parseOSCStatus(payload string) (state, title string, query, ok bool) {
	body, ok := strings.CutPrefix(payload, "7501;")
	if !ok {
		return "", "", false, false
	}
	if body == "?" {
		return "", "", true, true
	}
	for _, field := range strings.Split(body, ":") {
		switch k, v, _ := strings.Cut(field, "="); k {
		case "state":
			state = v
		case "title":
			if b, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(v, "=")); err == nil {
				title = oneLineTitle(string(b))
			}
		case "id":
			return "", "", false, false
		}
	}
	switch state {
	case "idle", "working", "done", "error", statusBlocked:
		return state, title, false, true
	case "clear":
		return "", "", false, true
	}
	return "", "", false, false
}

// programStatus 记着最近一次报的状态和标题，以及是哪个前台进程组报的。
type programStatus struct {
	mu    sync.Mutex
	state string
	title string
	pgid  int
}

// Set 记下新状态。changed 表示状态和上次不一样，只换了标题不算；resolved 表示刚才在等用户，现在不等了。
func (p *programStatus) Set(state, title string, pgid int) (changed, resolved bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	changed = p.state != state || p.pgid != pgid
	resolved = p.state == statusBlocked && state != statusBlocked
	p.state, p.title, p.pgid = state, title, pgid
	return changed, resolved
}

// For 返回 pgid 报的状态和标题；没报过，或者是别的程序留下的，返回空。
func (p *programStatus) For(pgid int) (state, title string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.pgid != pgid {
		return "", ""
	}
	return p.state, p.title
}

// ReadsKeys 看前台程序是不是自己在接按键（终端不在按行输入的模式）：停在提示符上的 shell、智能体的界面都是，
// 正在跑的脚本、claude -p 不是。
func (s *ptySession) ReadsKeys() bool {
	conn, err := s.ptmx.SyscallConn()
	if err != nil {
		return false
	}
	var t syscall.Termios
	var errno syscall.Errno
	err = conn.Control(func(fd uintptr) {
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, fd, ioctlGetTermios, uintptr(unsafe.Pointer(&t)))
	})
	return err == nil && errno == 0 && t.Lflag&syscall.ICANON == 0
}
