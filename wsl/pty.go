package main

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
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
	Title string  `json:"title"` // terminal title set by the current foreground program, "" if none
	// 前台程序自己报的状态（OSC 7501），没报过是空；Keys 见 ReadsKeys
	Status string `json:"status"`
	Keys   bool   `json:"keys"`
}

type ptySession struct {
	sid        int
	pid        int
	initialCwd string
	cmd        *exec.Cmd
	ptmx       *os.File
	shellName  string
	ws         string
	out        *record
	alerts     pending

	// Per-session ordered write queue so large pastes never block the bridge loop.
	writeMu     sync.Mutex
	writeCond   *sync.Cond
	writeQueue  [][]byte
	writeClosed bool

	// Last hook signal timestamp for OSC fallback deduplication.
	signalMu   sync.Mutex
	lastHookAt time.Time

	// Last OSC title and the foreground process group that set it.
	titleMu   sync.Mutex
	title     string
	titlePgid int

	status programStatus
	crew   *crew // 秘书和工人才有
	last   lastWords

	done chan struct{}
}

func newPTYSession(sid int, initialCwd string, cmd *exec.Cmd, ptmx *os.File, shellName, ws string, out *record) *ptySession {
	s := &ptySession{
		sid:        sid,
		pid:        cmd.Process.Pid,
		initialCwd: initialCwd,
		cmd:        cmd,
		ptmx:       ptmx,
		shellName:  shellName,
		ws:         ws,
		out:        out,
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

// Size 是终端现在的大小；已经结束的问不到。
func (s *ptySession) Size() (cols, rows int, err error) {
	rows, cols, err = pty.Getsize(s.ptmx)
	return cols, rows, err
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

// SetTitle remembers a terminal title together with the program that set it.
func (s *ptySession) SetTitle(title string) {
	pgid := s.foregroundPgid()
	s.titleMu.Lock()
	s.title, s.titlePgid = title, pgid
	s.titleMu.Unlock()
}

// TitleFor returns the title only if process group pgid set it, so titles left behind by
// the shell prompt or a program that already exited are never attributed to another one.
func (s *ptySession) TitleFor(pgid int) string {
	s.titleMu.Lock()
	defer s.titleMu.Unlock()
	if s.titlePgid != pgid {
		return ""
	}
	return s.title
}

// Hooked 表示这个会话里的 Claude Code 装了 hook，而且报过信号。
func (s *ptySession) Hooked() bool {
	s.signalMu.Lock()
	defer s.signalMu.Unlock()
	return !s.lastHookAt.IsZero()
}

// Status 是前台程序自己报的状态，没报过就是空。
func (s *ptySession) Status() string {
	return s.status.For(s.foregroundPgid())
}

type ptyManager struct {
	home       string
	shell      string
	socketPath func() string
	onExit     func(sid int, code int, signal int, say string)
	onOSC      func(sid int, n oscNotification)
	onStatus   func(sid int, resolved bool) // 程序报的状态变了；resolved：刚才在等用户，现在不等了
	keep       int                          // 每个会话留多少字节的输出，0 是不留

	mu       sync.Mutex
	nextSid  int
	sessions map[int]*ptySession
}

func newPTYManager(
	home, shell string,
	socketPath func() string,
	onExit func(sid int, code int, signal int, say string),
	onOSC func(sid int, n oscNotification),
	onStatus func(sid int, resolved bool),
) *ptyManager {
	return &ptyManager{
		home:       home,
		shell:      shell,
		socketPath: socketPath,
		onExit:     onExit,
		onOSC:      onOSC,
		onStatus:   onStatus,
		nextSid:    1,
		sessions:   make(map[int]*ptySession),
	}
}

// Spawn 开一个终端，输出送给 to。
func (m *ptyManager) Spawn(cwd, ws string, cols, rows int, to *Sender) (spawnResult, error) {
	return m.start(cwd, ws, cols, rows, to, nil)
}

// start 开一个终端。given 是秘书和工人的，里面直接跑 claude。
func (m *ptyManager) start(cwd, ws string, cols, rows int, to *Sender, given *hiring) (spawnResult, error) {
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
	if given != nil {
		cmd = exec.Command(m.shell, given.command()...)
		env = append(env, given.env())
	}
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
	s := newPTYSession(sid, dir, cmd, ptmx, shellName, ws, &record{sid: sid, keep: m.keep, to: to})

	if given != nil {
		s.crew = newCrew(given.role, sid, func(d string) { s.EnqueueWrite([]byte(d)) }, s.Status, given.tell, func(a askCard) { given.raise(sid, a) })
	}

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
		utf8Tail []byte
		rawBuf   = make([]byte, 16384)
		osc      = newOSCScanner(func(n oscNotification) {
			if m.onOSC != nil {
				m.onOSC(s.sid, n)
			}
		})
	)
	osc.onTitle = s.SetTitle
	osc.onStatus = func(state string, query bool) {
		if query {
			s.EnqueueWrite([]byte(statusQueryReply))
		} else if changed, resolved := s.status.Set(state, s.foregroundPgid()); changed && m.onStatus != nil {
			m.onStatus(s.sid, resolved)
			if s.crew != nil {
				s.crew.Status(state)
			}
		}
	}

	out := newBatch(s.out.Add)

	for {
		n, err := s.ptmx.Read(rawBuf)
		if n > 0 {
			chunk := rawBuf[:n]
			osc.Feed(chunk)
			if s.crew != nil {
				s.last.Add(chunk)
			}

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
			out.Push(complete)
		}
		if err != nil {
			if len(utf8Tail) > 0 {
				out.Push(utf8Tail)
				utf8Tail = nil
			}
			break
		}
	}

	// Wait for child process exit status and flush buffered output before sending exit event.
	waitErr := s.cmd.Wait()
	s.closeWrites()
	_ = s.ptmx.Close()
	out.Flush()

	code, sig := extractExitStatus(s.cmd.ProcessState, waitErr)

	m.mu.Lock()
	delete(m.sessions, s.sid)
	m.mu.Unlock()

	if m.onExit != nil {
		say := ""
		if s.crew != nil && code != 0 {
			say = s.last.String()
		}
		m.onExit(s.sid, code, sig, say)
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

// Count 是还开着几个终端。
func (m *ptyManager) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions)
}

// Kept 列出还开着的会话，按编号排，也就是打开的先后。
func (m *ptyManager) Kept() []keptSession {
	m.mu.Lock()
	list := slices.SortedFunc(maps.Values(m.sessions), func(a, b *ptySession) int { return a.sid - b.sid })
	m.mu.Unlock()
	kept := make([]keptSession, len(list))
	for i, s := range list {
		kept[i] = keptSession{Sid: s.sid, Ws: s.ws, Cwd: s.initialCwd, Alerts: s.alerts.List()}
		if s.crew != nil {
			now := s.crew.Snapshot()
			kept[i].Role, kept[i].Crew = s.crew.role, &now
		}
		if cwd := inspectSessionProc(s).Cwd; cwd != nil {
			kept[i].Cwd = *cwd
		}
	}
	return kept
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
