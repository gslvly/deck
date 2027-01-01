package main

import (
	"regexp"
	"strings"
	"unicode"
)

const maxOSCPayload = 4096

type oscNotification struct {
	Kind    string // "approval" | "done"
	Title   string
	Message string
}

type oscState int

const (
	oscIdle oscState = iota
	oscEsc
	oscBody
	oscBodyEsc
)

// oscScanner incrementally parses a terminal byte stream for OSC 9 and OSC 777 notifications,
// OSC 0 / 2 window titles (Claude Code puts the conversation topic there) and OSC 7501 program status.
// It never modifies the stream and safely handles sequences split across arbitrary read chunks.
type oscScanner struct {
	state    oscState
	buf      []byte
	overflow bool
	onNotify func(oscNotification)
	onTitle  func(string)                          // optional; empty string = title cleared
	onStatus func(state, title string, query bool) // optional; see parseOSCStatus
}

func newOSCScanner(onNotify func(oscNotification)) *oscScanner {
	return &oscScanner{onNotify: onNotify}
}

func (s *oscScanner) Feed(data []byte) {
	for _, b := range data {
		switch s.state {
		case oscIdle:
			if b == 0x1b {
				s.state = oscEsc
			}
		case oscEsc:
			switch b {
			case ']':
				s.buf = s.buf[:0]
				s.overflow = false
				s.state = oscBody
			case 0x1b:
				s.state = oscEsc
			default:
				s.state = oscIdle
			}
		case oscBody:
			switch b {
			case 0x07: // BEL terminates OSC
				s.finish()
				s.state = oscIdle
			case 0x1b: // Potential ST (ESC \)
				s.state = oscBodyEsc
			case 0x18, 0x1a: // CAN / SUB abort
				s.buf = s.buf[:0]
				s.overflow = false
				s.state = oscIdle
			default:
				if !s.overflow {
					if len(s.buf) < maxOSCPayload {
						s.buf = append(s.buf, b)
					} else {
						s.overflow = true
					}
				}
			}
		case oscBodyEsc:
			switch b {
			case '\\': // ST terminates OSC
				s.finish()
				s.state = oscIdle
			case ']': // Unterminated previous OSC; start a new one
				s.buf = s.buf[:0]
				s.overflow = false
				s.state = oscBody
			case 0x1b:
				s.state = oscBodyEsc
			default:
				s.buf = s.buf[:0]
				s.overflow = false
				s.state = oscIdle
			}
		}
	}
}

func (s *oscScanner) finish() {
	if s.overflow || len(s.buf) == 0 {
		s.buf = s.buf[:0]
		s.overflow = false
		return
	}
	payload := string(s.buf)
	s.buf = s.buf[:0]
	if title, ok := parseOSCTitle(payload); ok {
		if s.onTitle != nil {
			s.onTitle(title)
		}
		return
	}
	if state, title, query, ok := parseOSCStatus(payload); ok {
		if s.onStatus != nil {
			s.onStatus(state, title, query)
		}
		return
	}
	if n, ok := parseOSCPayload(payload); ok && s.onNotify != nil {
		s.onNotify(n)
	}
}

// parseOSCTitle handles "0;title" (icon + window title) and "2;title" (window title).
func parseOSCTitle(payload string) (string, bool) {
	code, rest, ok := strings.Cut(payload, ";")
	if !ok || (code != "0" && code != "2") {
		return "", false
	}
	return oneLineTitle(rest), true
}

// oneLineTitle 去掉标题里的换行和控制字符。
func oneLineTitle(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, "")))
}

// ConEmu / Windows Terminal OSC 9 subcommands (e.g., 9;4;... progress bar, 9;9;... cwd).
var conEmuOSC9Re = regexp.MustCompile(`^([1-9]|1[0-2])(;|$)`)

func parseOSCPayload(payload string) (oscNotification, bool) {
	code, rest, ok := strings.Cut(payload, ";")
	if !ok {
		return oscNotification{}, false
	}

	switch code {
	case "9":
		// Ignore ConEmu / Windows Terminal progress (9;4;...), CWD (9;9;...), etc.
		if conEmuOSC9Re.MatchString(rest) {
			return oscNotification{}, false
		}
		msg := strings.TrimSpace(rest)
		if msg == "" {
			return oscNotification{}, false
		}
		return oscNotification{
			Kind:    classifyNotificationText("", msg),
			Message: msg,
		}, true

	case "777":
		sub, after, ok := strings.Cut(rest, ";")
		if !ok || sub != "notify" {
			return oscNotification{}, false
		}
		title, body, _ := strings.Cut(after, ";")
		title = strings.TrimSpace(title)
		body = strings.TrimSpace(body)
		if title == "" && body == "" {
			return oscNotification{}, false
		}
		return oscNotification{
			Kind:    classifyNotificationText(title, body),
			Title:   title,
			Message: body,
		}, true

	default:
		return oscNotification{}, false
	}
}

// Claude Code 完成约 60 秒没人理时发的通知。不是审批，但会命中下面的 "waiting for"。
const claudeIdleMessage = "Claude is waiting for your input"

// 只在程序没有自己报状态（OSC 7501）时才靠关键词猜。
var approvalKeywords = []string{
	"approval",
	"approve",
	"permission",
	"confirm",
	"allow",
	"waiting for",
	"needs your",
	"input needed",
	"action required",
	"审批",
	"确认",
	"授权",
	"请求权限",
	"需要权限",
	"等待输入",
}

func classifyNotificationText(title, message string) string {
	combined := strings.ToLower(title + " " + message)
	for _, kw := range approvalKeywords {
		if strings.Contains(combined, kw) {
			return "approval"
		}
	}
	return "done"
}
