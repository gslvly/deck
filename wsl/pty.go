package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/creack/pty"
)

const (
	ptyFlushInterval = 4 * time.Millisecond
	ptyFlushMaxBytes = 65536
)

type spawnResult struct {
	Sid   int    `json:"sid"`
	PID   int    `json:"pid"`
	Cwd   string `json:"cwd"`
	Shell string `json:"shell"`
}

type deadInfoItem struct {
	Sid   int  `json:"sid"`
	Alive bool `json:"alive"`
}

type aliveInfoItem struct {
	Sid   int     `json:"sid"`
	Alive bool    `json:"alive"`
	Cwd   *string `json:"cwd"`
	Fg    *string `json:"fg"`
	Busy  bool    `json:"busy"`
	Shell string  `json:"shell"`
}

type ptySession struct {
	sid        int
	pid        int
	initialCwd string
	cmd        *exec.Cmd
	ptmx       *os.File
	shellName  string

	// Per-session ordered write queue so large pastes never block the bridge loop.
	writeMu     sync.Mutex
	writeCond   *sync.Cond
	writeQueue  [][]byte
	writeClosed bool

	// Last hook signal timestamp for OSC fallback deduplication.
	signalMu   sync.Mutex
	lastHookAt time.Time

	done chan struct{}
}

func newPTYSession(sid int, initialCwd string, cmd *exec.Cmd, ptmx *os.File, shellName string) *ptySession {
	s := &ptySession{
		sid:        sid,
		pid:        cmd.Process.Pid,
		initialCwd: initialCwd,
		cmd:        cmd,
		ptmx:       ptmx,
		shellName:  shellName,
		done:       make(chan struct{}),
	}
	s.writeCond = sync.NewCond(&s.writeMu)
	go s.writeLoop()
	return s
}

func (s *ptySession) EnqueueWrite(data []byte) bool {
	if len(data) == 0 {
		return true
	}
	cp := make([]byte, len(data))
	copy(cp, data)

	s.writeMu.Lock()
	if s.writeClosed {
		s.writeMu.Unlock()
		return false
	}
	s.writeQueue = append(s.writeQueue, cp)
	s.writeCond.Signal()
	s.writeMu.Unlock()
	return true
}

func (s *ptySession) closeWrites() {
	s.writeMu.Lock()
	if !s.writeClosed {
		s.writeClosed = true
		s.writeQueue = nil
		s.writeCond.Broadcast()
	}
	s.writeMu.Unlock()
}

func (s *ptySession) writeLoop() {
	for {
		s.writeMu.Lock()
		for len(s.writeQueue) == 0 && !s.writeClosed {
			s.writeCond.Wait()
		}
		if s.writeClosed {
			s.writeMu.Unlock()
			return
		}
		chunk := s.writeQueue[0]
		s.writeQueue = s.writeQueue[1:]
		s.writeMu.Unlock()

		for len(chunk) > 0 {
			n, err := s.ptmx.Write(chunk)
			if err != nil {
				return
			}
			chunk = chunk[n:]
		}
	}
}

func (s *ptySession) Resize(cols, rows int) {
	if cols < 2 {
		cols = 2
	}
	if rows < 2 {
		rows = 2
	}
	_ = pty.Setsize(s.ptmx, &pty.Winsize{
		Cols: uint16(cols),
		Rows: uint16(rows),
	})
}

func (s *ptySession) Kill() {
	// Send SIGHUP to the entire PTY process group first, then direct PID as fallback.
	if err := syscall.Kill(-s.pid, syscall.SIGHUP); err != nil {
		_ = syscall.Kill(s.pid, syscall.SIGHUP)
	}
}

func (s *ptySession) MarkHookSignal(now time.Time) {
	s.signalMu.Lock()
	s.lastHookAt = now
	s.signalMu.Unlock()
}

func (s *ptySession) RecentlyHooked(now time.Time, window time.Duration) bool {
	s.signalMu.Lock()
	t := s.lastHookAt
	s.signalMu.Unlock()
	return !t.IsZero() && now.Sub(t) < window
}

type ptyManager struct {
	home       string
	shell      string
	socketPath func() string
	onData     func(sid int, data string)
	onExit     func(sid int, code int, signal int)
	onOSC      func(sid int, n oscNotification)

	mu       sync.Mutex
	nextSid  int
	sessions map[int]*ptySession
}

func newPTYManager(
	home, shell string,
	socketPath func() string,
	onData func(sid int, data string),
	onExit func(sid int, code int, signal int),
	onOSC func(sid int, n oscNotification),
) *ptyManager {
	return &ptyManager{
		home:       home,
		shell:      shell,
		socketPath: socketPath,
		onData:     onData,
		onExit:     onExit,
		onOSC:      onOSC,
		nextSid:    1,
		sessions:   make(map[int]*ptySession),
	}
}

func (m *ptyManager) Spawn(cwd string, cols, rows int) (spawnResult, error) {
	dir := expandPath(m.home, cwd)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		dir = m.home
	}
	if cols <= 0 {
		cols = 80
	} else if cols < 2 {
		cols = 2
	}
	if rows <= 0 {
		rows = 24
	} else if rows < 2 {
		rows = 2
	}

	m.mu.Lock()
	sid := m.nextSid
	m.nextSid++
	m.mu.Unlock()

	env := buildSessionEnv(os.Environ(), dir, sid, m.getSocketPath())
	cmd := exec.Command(m.shell, "-l")
	cmd.Dir = dir
	cmd.Env = env

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{
		Cols: uint16(cols),
		Rows: uint16(rows),
	})
	if err != nil {
		return spawnResult{}, err
	}

	shellName := filepath.Base(m.shell)
	s := newPTYSession(sid, dir, cmd, ptmx, shellName)

	m.mu.Lock()
	m.sessions[sid] = s
	m.mu.Unlock()

	go m.readLoop(s)

	return spawnResult{
		Sid:   sid,
		PID:   s.pid,
		Cwd:   dir,
		Shell: shellName,
	}, nil
}

func (m *ptyManager) getSocketPath() string {
	if m.socketPath == nil {
		return ""
	}
	return m.socketPath()
}

func (m *ptyManager) readLoop(s *ptySession) {
	defer close(s.done)

	var (
		bufMu     sync.Mutex
		outBuf    bytes.Buffer
		flushTmr  *time.Timer
		utf8Tail  []byte
		rawBuf    = make([]byte, 16384)
		osc       = newOSCScanner(func(n oscNotification) {
			if m.onOSC != nil {
				m.onOSC(s.sid, n)
			}
		})
	)

	flush := func() {
		bufMu.Lock()
		if flushTmr != nil {
			flushTmr.Stop()
			flushTmr = nil
		}
		if outBuf.Len() == 0 {
			bufMu.Unlock()
			return
		}
		chunk := outBuf.String()
		outBuf.Reset()
		bufMu.Unlock()

		if m.onData != nil {
			m.onData(s.sid, chunk)
		}
	}

	push := func(data []byte) {
		if len(data) == 0 {
			return
		}
		bufMu.Lock()
		outBuf.Write(data)
		needImmediate := outBuf.Len() > ptyFlushMaxBytes
		if needImmediate {
			if flushTmr != nil {
				flushTmr.Stop()
				flushTmr = nil
			}
			chunk := outBuf.String()
			outBuf.Reset()
			bufMu.Unlock()
			if m.onData != nil {
				m.onData(s.sid, chunk)
			}
			return
		}
		if flushTmr == nil {
			flushTmr = time.AfterFunc(ptyFlushInterval, flush)
		}
		bufMu.Unlock()
	}

	for {
		n, err := s.ptmx.Read(rawBuf)
		if n > 0 {
			chunk := rawBuf[:n]
			osc.Feed(chunk)

			if len(utf8Tail) > 0 {
				combined := make([]byte, len(utf8Tail)+len(chunk))
				copy(combined, utf8Tail)
				copy(combined[len(utf8Tail):], chunk)
				chunk = combined
			}
			complete, rem := splitUTF8Complete(chunk)
			if len(rem) > 0 {
				utf8Tail = append(utf8Tail[:0], rem...)
			} else {
				utf8Tail = utf8Tail[:0]
			}
			push(complete)
		}
		if err != nil {
			if len(utf8Tail) > 0 {
				push(utf8Tail)
				utf8Tail = nil
			}
			break
		}
	}

	// Wait for child process exit status and flush buffered output before sending exit event.
	waitErr := s.cmd.Wait()
	s.closeWrites()
	_ = s.ptmx.Close()
	flush()

	code, sig := extractExitStatus(s.cmd.ProcessState, waitErr)

	m.mu.Lock()
	delete(m.sessions, s.sid)
	m.mu.Unlock()

	if m.onExit != nil {
		m.onExit(s.sid, code, sig)
	}
}

func (m *ptyManager) Write(sid int, data string) bool {
	m.mu.Lock()
	s := m.sessions[sid]
	m.mu.Unlock()
	if s == nil {
		return false
	}
	return s.EnqueueWrite([]byte(data))
}

func (m *ptyManager) Resize(sid, cols, rows int) bool {
	m.mu.Lock()
	s := m.sessions[sid]
	m.mu.Unlock()
	if s == nil {
		return false
	}
	s.Resize(cols, rows)
	return true
}

func (m *ptyManager) Kill(sid int) bool {
	m.mu.Lock()
	s := m.sessions[sid]
	m.mu.Unlock()
	if s == nil {
		return false
	}
	s.Kill()
	return true
}

func (m *ptyManager) Get(sid int) *ptySession {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[sid]
}

func (m *ptyManager) Info(sids []int) []any {
	res := make([]any, 0, len(sids))
	for _, sid := range sids {
		s := m.Get(sid)
		if s == nil {
			res = append(res, deadInfoItem{Sid: sid, Alive: false})
			continue
		}
		res = append(res, inspectSessionProc(s))
	}
	return res
}

func (m *ptyManager) KillAllAndWait(timeout time.Duration) {
	m.mu.Lock()
	list := make([]*ptySession, 0, len(m.sessions))
	for _, s := range m.sessions {
		list = append(list, s)
	}
	m.mu.Unlock()

	for _, s := range list {
		s.Kill()
	}

	if len(list) == 0 {
		return
	}
	allDone := make(chan struct{})
	go func() {
		for _, s := range list {
			<-s.done
		}
		close(allDone)
	}()
	select {
	case <-allDone:
	case <-time.After(timeout):
	}
}

func buildSessionEnv(base []string, cwd string, sid int, socketPath string) []string {
	overrides := map[string]string{
		"TERM":         "xterm-256color",
		"COLORTERM":    "truecolor",
		"TERM_PROGRAM": "Deck",
		"PWD":          cwd,
		"DECK_SESSION": strconv.Itoa(sid),
	}
	if socketPath != "" {
		overrides["DECK_SOCKET"] = socketPath
	}

	hasLang := false
	out := make([]string, 0, len(base)+len(overrides)+1)
	for _, kv := range base {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if k == "LANG" && v != "" {
			hasLang = true
		}
		if _, replaced := overrides[k]; replaced {
			continue
		}
		out = append(out, kv)
	}
	if !hasLang {
		out = append(out, "LANG=C.UTF-8")
	}
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}

// splitUTF8Complete separates trailing incomplete UTF-8 multi-byte bytes (at most 3)
// so multi-byte characters split across PTY reads are never corrupted into U+FFFD.
func splitUTF8Complete(data []byte) (complete []byte, remainder []byte) {
	n := len(data)
	if n == 0 {
		return data, nil
	}
	// Check up to the last 3 bytes for a UTF-8 leading byte whose sequence is incomplete.
	limit := n - 3
	if limit < 0 {
		limit = 0
	}
	for i := n - 1; i >= limit; i-- {
		b := data[i]
		if b < 0x80 {
			// ASCII byte: everything up to here is complete.
			return data, nil
		}
		if b >= 0xC0 {
			if utf8.FullRune(data[i:]) {
				return data, nil
			}
			return data[:i], data[i:]
		}
		// Continuation byte (0x80..0xBF): keep scanning left for its leading byte.
	}
	return data, nil
}

func extractExitStatus(ps *os.ProcessState, waitErr error) (code int, signal int) {
	if ps != nil {
		if ws, ok := ps.Sys().(syscall.WaitStatus); ok {
			if ws.Signaled() {
				return -1, int(ws.Signal())
			}
			return ws.ExitStatus(), 0
		}
		return ps.ExitCode(), 0
	}
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) && exitErr.ProcessState != nil {
		return exitErr.ProcessState.ExitCode(), 0
	}
	return -1, 0
}

// inspectSessionProc mirrors ~/termhub/server/server.js info() using Linux /proc.
func inspectSessionProc(s *ptySession) aliveInfoItem {
	item := aliveInfoItem{
		Sid:   s.sid,
		Alive: true,
		Shell: s.shellName,
	}

	if cwd, err := os.Readlink(fmt.Sprintf("/proc/%d/cwd", s.pid)); err == nil {
		item.Cwd = &cwd
	} else if s.initialCwd != "" {
		fallback := s.initialCwd
		item.Cwd = &fallback
	}

	statBytes, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", s.pid))
	if err != nil {
		return item
	}
	tpgid, ok := parseProcTPGID(string(statBytes))
	if !ok || tpgid <= 0 || tpgid == s.pid {
		return item
	}

	item.Busy = true
	fgPID := tpgid
	fg := "?"
	if isProcMissingOrZombie(fgPID) {
		// In pipelines where the process-group leader has exited (e.g. `true | sleep 30`),
		// find another live member of process group tpgid.
		if alt := findProcessInGroup(tpgid, s.pid); alt > 0 {
			fgPID = alt
		}
	}
	if commBytes, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", fgPID)); err == nil {
		fg = strings.TrimSpace(string(commBytes))
	}
	if cmdlineBytes, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", fgPID)); err == nil {
		argv := splitNullArgs(cmdlineBytes)
		if guess := prettyCmd(fg, argv); guess != "" {
			fg = guess
		}
	}
	item.Fg = &fg

	if fgCwd, err := os.Readlink(fmt.Sprintf("/proc/%d/cwd", fgPID)); err == nil {
		item.Cwd = &fgCwd
	}

	return item
}

func parseProcStatFields(stat string) (state byte, pgrp int, tpgid int, ok bool) {
	idx := strings.LastIndexByte(stat, ')')
	if idx < 0 || idx+2 >= len(stat) {
		return 0, 0, 0, false
	}
	fields := strings.Fields(stat[idx+2:])
	// After ") ", field[0]=state (3), field[1]=ppid (4), field[2]=pgrp (5), ..., field[5]=tpgid (8).
	if len(fields) <= 5 || len(fields[0]) == 0 {
		return 0, 0, 0, false
	}
	pg, err1 := strconv.Atoi(fields[2])
	tp, err2 := strconv.Atoi(fields[5])
	if err1 != nil || err2 != nil {
		return 0, 0, 0, false
	}
	return fields[0][0], pg, tp, true
}

func parseProcTPGID(stat string) (int, bool) {
	_, _, tpgid, ok := parseProcStatFields(stat)
	return tpgid, ok
}

func isProcMissingOrZombie(pid int) bool {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return true
	}
	state, _, _, ok := parseProcStatFields(string(b))
	return !ok || state == 'Z' || state == 'X'
}

func findProcessInGroup(pgid, excludePID int) int {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 || pid == excludePID {
			continue
		}
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			continue
		}
		state, pg, _, ok := parseProcStatFields(string(b))
		if ok && pg == pgid && state != 'Z' && state != 'X' {
			return pid
		}
	}
	return 0
}

func splitNullArgs(b []byte) []string {
	parts := bytes.Split(b, []byte{0})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) > 0 {
			out = append(out, string(p))
		}
	}
	return out
}

var (
	runtimeBinRe   = regexp.MustCompile(`^(node|bun|deno|python\d?(\.\d+)?)$`)
	nodeModulesRe  = regexp.MustCompile(`node_modules/(@[^/]+/[^/]+|[^/]+)/`)
	versionCommRe  = regexp.MustCompile(`^\d+\.\d+`)
)

func prettyCmd(comm string, argv []string) string {
	if len(argv) == 0 {
		return ""
	}
	first := filepath.Base(argv[0])
	if runtimeBinRe.MatchString(first) && len(argv) > 1 {
		script := argv[1]
		if m := nodeModulesRe.FindStringSubmatch(script); len(m) > 1 {
			pkg := m[1]
			if strings.Contains(pkg, "claude-code") {
				return "claude"
			}
			if strings.Contains(pkg, "codex") {
				return "codex"
			}
			return filepath.Base(pkg)
		}
		return filepath.Base(script)
	}
	if versionCommRe.MatchString(comm) || comm == "MainThread" {
		if strings.Contains(argv[0], "/claude/versions/") {
			return "claude"
		}
		return first
	}
	return ""
}

// detectUserShell returns the user's login shell from /etc/passwd, falling back to $SHELL or /bin/bash.
func detectUserShell() string {
	uid := strconv.Itoa(os.Getuid())
	if f, err := os.Open("/etc/passwd"); err == nil {
		defer f.Close()
		r := bufio.NewReader(f)
		for {
			line, err := r.ReadString('\n')
			if line != "" {
				fields := strings.Split(strings.TrimRight(line, "\r\n"), ":")
				if len(fields) >= 7 && fields[2] == uid && fields[6] != "" {
					return fields[6]
				}
			}
			if err != nil {
				if err == io.EOF {
					break
				}
				break
			}
		}
	}
	if sh := os.Getenv("SHELL"); sh != "" {
		return sh
	}
	return "/bin/bash"
}
