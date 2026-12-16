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
	serverMaxLineBytes = 64 * 1024
)

type hookPacket struct {
	Sid     int    `json:"sid"`
	Kind    string `json:"kind"` // "approval" | "done"
	Source  string `json:"source,omitempty"`
	Title   string `json:"title,omitempty"`
	Message string `json:"message,omitempty"`
	// Subtype refines Kind: "permission" (tool permission dialog, can be answered with 1 / Esc)
	// or "elicitation" (question dialog, must be answered in the terminal). Empty = unknown.
	Subtype string `json:"subtype,omitempty"`
	Tool    string `json:"tool,omitempty"`   // tool name from PermissionRequest, e.g. "Bash"
	Detail  string `json:"detail,omitempty"` // tool input preview, e.g. the shell command or file path
}

type claudeHookInput struct {
	HookEventName        string          `json:"hook_event_name"`
	NotificationType     string          `json:"notification_type"`
	Title                string          `json:"title"`
	Message              string          `json:"message"`
	ToolName             string          `json:"tool_name"`
	ToolInput            json.RawMessage `json:"tool_input"`
	LastAssistantMessage string          `json:"last_assistant_message"`
}

const hookDetailMaxRunes = 600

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
	conn, err := net.DialTimeout("unix", sockPath, hookSocketTimeout)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(hookSocketTimeout))

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(pkt); err != nil {
		return err
	}
	_, err = conn.Write(buf.Bytes())
	return err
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
			pkt.Kind, pkt.Subtype = "approval", "permission"
			return pkt, true
		case "elicitation_dialog":
			pkt.Kind, pkt.Subtype = "approval", "elicitation"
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
		pkt.Kind, pkt.Subtype = "approval", "permission"
		pkt.Tool = strings.TrimSpace(in.ToolName)
		desc, detail := summarizeToolInput(pkt.Tool, in.ToolInput)
		pkt.Detail = detail
		if pkt.Message == "" {
			pkt.Message = desc
		}
		if pkt.Message == "" && pkt.Tool != "" {
			pkt.Message = "Permission requested: " + pkt.Tool
		}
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

// summarizeToolInput extracts a human readable description and a preview of what the tool is about to do.
func summarizeToolInput(tool string, raw json.RawMessage) (desc, detail string) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return "", ""
	}
	var fields map[string]interface{}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return "", truncateRunes(string(raw), hookDetailMaxRunes)
	}
	str := func(key string) string {
		if v, ok := fields[key].(string); ok {
			return strings.TrimSpace(v)
		}
		return ""
	}

	desc = summarizeText(str("description"), 160)

	for _, key := range []string{"command", "file_path", "notebook_path", "url", "query", "pattern", "path", "prompt"} {
		if v := str(key); v != "" {
			return desc, truncateRunes(v, hookDetailMaxRunes)
		}
	}

	// Unknown tool (e.g. MCP): show compact JSON of its input.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(fields); err == nil {
		return desc, truncateRunes(strings.TrimSpace(buf.String()), hookDetailMaxRunes)
	}
	return desc, ""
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
