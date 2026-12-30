package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	hookMaxStdinBytes  = 1 << 20 // 1 MiB
	hookSocketTimeout  = 500 * time.Millisecond
	serverReadTimeout  = 2 * time.Second
	serverMaxLineBytes = 8 << 20 // 工人的完整回答、秘书交代的话都走这里
)

type hookPacket struct {
	Sid     int    `json:"sid"`
	Kind    string `json:"kind"` // "approval" | "done"
	Source  string `json:"source,omitempty"`
	Title   string `json:"title,omitempty"`
	Message string `json:"message,omitempty"`
	// Subtype refines Kind: askPermission (tool permission dialog, can be answered with 1 / Esc)
	// or askInTerminal (question dialog, must be answered in the terminal). Empty = unknown.
	Subtype string `json:"subtype,omitempty"`
	Tool    string `json:"tool,omitempty"`   // tool name from PermissionRequest, e.g. "Bash"
	Detail  string `json:"detail,omitempty"` // what is about to happen, see describeAsk

	// kindOpen：打开哪个文件夹，成没成要回一句；kindConsent：Claude 记信任的文件
	Path  string `json:"path,omitempty"`
	reply func(error)

	Crew *crewHook   `json:"crew,omitempty"` // kindCrew：秘书或工人的一次 hook
	Task *taskPacket `json:"task,omitempty"` // kindTask：秘书运行了 deck task
	conn *net.UnixConn
}

type claudeHookInput struct {
	HookEventName        string          `json:"hook_event_name"`
	NotificationType     string          `json:"notification_type"`
	Title                string          `json:"title"`
	Message              string          `json:"message"`
	ToolName             string          `json:"tool_name"`
	ToolInput            json.RawMessage `json:"tool_input"`
	Cwd                  string          `json:"cwd"`
	PermissionMode       string          `json:"permission_mode"`
	LastAssistantMessage string          `json:"last_assistant_message"`
}

// defaultSocketPaths returns the per-PID socket path and the default convenience symlink path.
func defaultSocketPaths(pid int) (sockPath string, linkPath string) {
	if xdg := os.Getenv("XDG_RUNTIME_DIR"); xdg != "" {
		if st, err := os.Stat(xdg); err == nil && st.IsDir() {
			return filepath.Join(xdg, fmt.Sprintf("deck-%d.sock", pid)),
				filepath.Join(xdg, "deck.sock")
		}
	}
	uid := os.Getuid()
	tmp := os.TempDir()
	return filepath.Join(tmp, fmt.Sprintf("deck-%d-%d.sock", uid, pid)),
		filepath.Join(tmp, fmt.Sprintf("deck-%d.sock", uid))
}

func defaultSocketLink() string {
	_, link := defaultSocketPaths(os.Getpid())
	return link
}

// signalServer listens on a Unix domain socket for signals from `deck hook`.
type signalServer struct {
	path     string
	linkPath string
	ln       net.Listener
	onPacket func(hookPacket)

	closeOnce sync.Once
	done      chan struct{}
}

func newSignalServer(explicitPath string, onPacket func(hookPacket)) (*signalServer, error) {
	var sockPath, linkPath string
	if explicitPath != "" {
		sockPath = explicitPath
	} else {
		sockPath, linkPath = defaultSocketPaths(os.Getpid())
	}

	if err := os.MkdirAll(filepath.Dir(sockPath), 0o700); err != nil {
		return nil, err
	}
	_ = os.Remove(sockPath)

	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(sockPath, 0o600)

	if linkPath != "" {
		updateSymlink(sockPath, linkPath)
	}

	s := &signalServer{
		path:     sockPath,
		linkPath: linkPath,
		ln:       ln,
		onPacket: onPacket,
		done:     make(chan struct{}),
	}
	go s.acceptLoop()
	return s, nil
}

func updateSymlink(target, link string) {
	tmp := fmt.Sprintf("%s.tmp.%d", link, os.Getpid())
	_ = os.Remove(tmp)
	if err := os.Symlink(target, tmp); err != nil {
		return
	}
	if err := os.Rename(tmp, link); err != nil {
		_ = os.Remove(tmp)
	}
}

func (s *signalServer) Path() string {
	return s.path
}

func (s *signalServer) acceptLoop() {
	defer close(s.done)
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			return
		}
		go s.handleConn(conn)
	}
}

func (s *signalServer) handleConn(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(serverReadTimeout))

	r := bufio.NewReader(io.LimitReader(conn, serverMaxLineBytes))
	line, err := r.ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return
	}
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return
	}

	var pkt hookPacket
	if err := json.Unmarshal(line, &pkt); err != nil {
		return
	}
	if pkt.Kind == kindOpen && s.onPacket != nil {
		pkt.reply = func(err error) { replyOpen(conn, err) }
		s.onPacket(pkt)
		return
	}
	if (pkt.Kind == kindCrew || pkt.Kind == kindTask || pkt.Kind == kindConsent) && s.onPacket != nil {
		pkt.conn, _ = conn.(*net.UnixConn)
		s.onPacket(pkt)
		return
	}
	if pkt.Sid <= 0 || (pkt.Kind != "approval" && pkt.Kind != "done") {
		return
	}
	if pkt.Source == "" {
		pkt.Source = "hook"
	}
	if s.onPacket != nil {
		s.onPacket(pkt)
	}
}

func (s *signalServer) Close() {
	s.closeOnce.Do(func() {
		_ = s.ln.Close()
		<-s.done
		_ = os.Remove(s.path)
		if s.linkPath != "" {
			if target, err := os.Readlink(s.linkPath); err == nil && target == s.path {
				_ = os.Remove(s.linkPath)
			}
		}
	})
}

// runHook implements `deck hook [event]`.
// When DECK_SESSION is unset (i.e. running outside Deck), it exits immediately with nil error.
func runHook(args []string, stdin io.Reader, getenv func(string) string) error {
	if getenv == nil {
		getenv = os.Getenv
	}
	sidStr := strings.TrimSpace(getenv("DECK_SESSION"))
	if sidStr == "" {
		return nil
	}
	sid, err := strconv.Atoi(sidStr)
	if err != nil || sid <= 0 {
		return nil
	}

	var argEvent string
	if len(args) > 0 {
		argEvent = strings.TrimSpace(args[0])
	}

	var raw []byte
	if stdin != nil {
		raw, _ = io.ReadAll(io.LimitReader(stdin, hookMaxStdinBytes))
	}

	pkt, ok := parseClaudeHook(raw, argEvent)
	if !ok {
		return nil
	}
	// claude -p 和 SDK 起的会话没人可问，要审批的操作会直接被拒绝，但照样触发 PermissionRequest
	if pkt.Kind == "approval" && getenv("CLAUDE_CODE_SESSION_ATTENDED") == "0" {
		return nil
	}
	pkt.Sid = sid
	pkt.Source = "hook"

	sockPath := strings.TrimSpace(getenv("DECK_SOCKET"))
	if sockPath == "" {
		sockPath = defaultSocketLink()
	}
	if err := sendHookPacket(sockPath, pkt); err != nil {
		// Never fail a Claude Code hook if bridge is unavailable.
		if getenv("DECK_DEBUG") != "" {
			fmt.Fprintf(os.Stderr, "deck hook: %v\n", err)
		}
	}
	return nil
}

func sendHookPacket(sockPath string, pkt hookPacket) error {
	conn, err := dialSignal(sockPath, pkt)
	if err == nil {
		_ = conn.Close()
	}
	return err
}

// dialSignal 连上 bridge，发一条过去；要等回话的自己接着读。
func dialSignal(sockPath string, pkt hookPacket) (net.Conn, error) {
	conn, err := net.DialTimeout("unix", sockPath, hookSocketTimeout)
	if err != nil {
		return nil, err
	}
	_ = conn.SetWriteDeadline(time.Now().Add(hookSocketTimeout))

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err = enc.Encode(pkt); err == nil {
		_, err = conn.Write(buf.Bytes())
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

// parseClaudeHook converts a Claude Code hook payload into a packet (Sid / Source are filled by the caller).
func parseClaudeHook(raw []byte, argEvent string) (hookPacket, bool) {
	var in claudeHookInput
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 {
		_ = json.Unmarshal(trimmed, &in)
	}

	eventName := strings.TrimSpace(in.HookEventName)
	if eventName == "" {
		eventName = argEvent
	}

	pkt := hookPacket{
		Title:   strings.TrimSpace(in.Title),
		Message: strings.TrimSpace(in.Message),
	}

	switch strings.ToLower(eventName) {
	case "notification":
		nt := strings.ToLower(strings.TrimSpace(in.NotificationType))
		switch nt {
		case "permission_prompt":
			pkt.Kind, pkt.Subtype = "approval", askPermission
			return pkt, true
		case "elicitation_dialog":
			pkt.Kind, pkt.Subtype = "approval", askInTerminal
			return pkt, true
		case "":
			if classifyNotificationText(pkt.Title, pkt.Message) == "approval" {
				pkt.Kind = "approval"
				return pkt, true
			}
			return hookPacket{}, false
		default:
			return hookPacket{}, false
		}

	case "permissionrequest":
		pkt.Kind, pkt.Tool = "approval", strings.TrimSpace(in.ToolName)
		pkt.Message, pkt.Detail, pkt.Subtype = describeAsk(in)
		return pkt, true

	case "stop":
		if pkt.Message == "" {
			pkt.Message = summarizeText(in.LastAssistantMessage, 160)
		}
		pkt.Kind = "done"
		return pkt, true

	case "approval":
		pkt.Kind = "approval"
		return pkt, true

	case "done":
		pkt.Kind = "done"
		return pkt, true

	default:
		return hookPacket{}, false
	}
}

func truncateRunes(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes-1]) + "…"
}

func summarizeText(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// Collapse newlines/whitespace into a single line preview.
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes-1]) + "…"
}
