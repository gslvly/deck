package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"deckweb/shell/prefs"
	"deckweb/shell/proc"
)

// About 是一台机器的样子。
type About struct {
	ID    string `json:"id"` // 空的是本机
	Label string `json:"label"`
	Kind  string `json:"kind"`
	Look  int    `json:"look"` // 外观编号，见 looks.go
}

// Outside 是机器要用到的外面的东西。
type Outside struct {
	Send       func(line []byte) bool // 给主窗口
	Reply      func(id json.RawMessage, result any, err error)
	Changed    func()            // 状态变了，该推给页面
	CheckFocus func()            // 记提醒前核对一下主窗口在不在前台
	Alerted    func()            // 有用户没看到的提醒
	Open       func(path string) // 让页面打开这台上的一个目录
	Show       func()            // 把主窗口叫出来
	Crew       CrewWatch
}

// Machine 是窗口里的一台机器：自己的连接、会话、工作台和文件。一台断了、连不上，不影响别的。
// 里面用的都是那头的会话编号，进出页面时才换算，见 sid.go。
type Machine struct {
	slot       slot
	bridge     *Bridge
	link       *Link
	sessions   *Sessions
	workspaces *Workspaces
	files      *Transfer
	mail       *Mail
	guard      Guard
	reveal     func(path string, folder bool) error // 在文件管理器中打开，路径是这台电脑上的
	release    func()                               // 去掉以后还要收拾的
	rest       func()                               // 用户断开了，没在用的连接不留着
	out        Outside
	stale      chan struct{} // 程序报的状态变了，该马上问一次
	gone       chan struct{} // 从窗口里去掉时关闭
	closed     atomic.Bool

	mu    sync.Mutex
	about About
	early []string // 还没连上时要打开的目录
}

func NewMachine(about About, slot slot, launch proc.Launch, settings *prefs.Settings, out Outside) *Machine {
	m := &Machine{slot: slot, about: about, workspaces: &Workspaces{settings}, out: out, stale: make(chan struct{}, 1), gone: make(chan struct{}), release: func() {}, rest: func() {}}
	host := about.Label
	if about.ID == "" {
		host = ""
	}
	m.sessions = &Sessions{onChange: out.Changed}
	m.bridge = NewBridge(launch, m.fromBridge, m.lost)
	m.mail = m.newMail()
	m.files = &Transfer{onChange: out.Changed, bridge: m.bridge}
	m.link = NewLink(about.ID, host, slot, m.sessions, m.workspaces)
	m.link.Dial = func() { _ = m.Connect() }
	m.link.Hang = m.bridge.Hang
	m.link.Kill = func(sid int) { m.bridge.Send(mustJSON(map[string]any{"m": "kill", "sid": sid})) }
	m.link.OnText = func(event []byte) {
		if event != nil {
			m.send(event)
		}
		out.Changed()
	}
	return m
}

func (m *Machine) About() About {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.about
}

// Restyle 换名字和外观，不用重新连。
func (m *Machine) Restyle(label string, look int) {
	m.mu.Lock()
	m.about.Label, m.about.Look = label, look
	m.mu.Unlock()
	if m.link.ID != "" {
		m.link.Rename(label)
	}
	m.out.Changed()
}

// Connect 起 bridge。经 SSH 连的，起不来也只是说一声。
func (m *Machine) Connect() error {
	err := m.bridge.Start()
	if err != nil {
		m.lost(err.Error())
	}
	return err
}

// Close 从窗口里去掉。终端留在服务器上跑，刚关掉的那几个会先告诉它。
func (m *Machine) Close() {
	if m.closed.Swap(true) {
		return
	}
	close(m.gone)
	m.link.Close()
	m.bridge.Close()
	go func() {
		m.bridge.Wait()
		m.release()
	}()
}

func (m *Machine) send(line []byte) bool { return !m.closed.Load() && m.out.Send(line) }

func (m *Machine) lost(reason string) {
	if m.closed.Load() {
		return
	}
	if m.link.ID == "" { // 服务器上的还在那头跑着，连回来再对，见 ready
		m.out.Crew.Lost("Deck 的后台断了")
		m.mail.DropAll()
	}
	m.guard.Forget()
	log.Printf("%s 的 bridge 断了：%.300q", m.About().Label, cmp.Or(reason, "没说原因"))
	m.send(m.link.Lost(reason))
	if m.link.Paused() {
		go m.rest()
	}
	m.out.Changed()
}

// Pause 是用户点了「断开」：还在窗口里，等他自己再连。本机不能断开。
func (m *Machine) Pause() {
	if m.link.ID != "" {
		m.link.Pause()
		go m.rest() // 正在连的话会等一会儿
	}
}

func (m *Machine) connected() bool { return m.bridge.Ready() != nil }

// online 报告现在能不能给它派活。用户刚点了断开、还没收完摊的，不算。
func (m *Machine) online() bool {
	state, _ := m.link.Status()
	return state == stateOn && m.connected()
}

// toPage 把那头发来的一行转给页面。本机的原样转，服务器的先过一遍 Guard。
func (m *Machine) toPage(line []byte) {
	if m.link.ID != "" {
		if line = m.guard.Pass(line, m.slot, m.link.ID); line == nil {
			return
		}
	}
	m.send(line)
}

// Watch 每 1.5 秒问一次前台程序和标题；程序说自己状态变了就马上问。从窗口里去掉时返回。
func (m *Machine) Watch() {
	tick := time.NewTicker(1500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
		case <-m.stale:
		case <-m.gone:
			return
		}
		var sids []int
		for _, s := range m.sessions.List() {
			sids = append(sids, s.Sid)
		}
		if len(sids) == 0 {
			continue
		}
		var infos []SessionInfo
		if m.bridge.Call("info", map[string]any{"sids": sids}, &infos) == nil {
			m.sessions.Update(infos)
		}
	}
}

// Greet 给主窗口的页面补上这台的工作台和连接情况。
func (m *Machine) Greet() {
	m.sendWorkspaces()
	if line := m.link.Page(); line != nil {
		m.send(line)
	}
}

// Open 让页面打开一个目录。服务器还没连上的先留着。
func (m *Machine) Open(path string) {
	m.mu.Lock()
	wait := m.link.ID != "" && !m.connected()
	if wait {
		m.early = append(m.early, path)
	}
	m.mu.Unlock()
	if !wait {
		m.out.Open(path)
	}
}

func (m *Machine) fromBridge(line []byte) {
	if m.closed.Load() {
		return
	}
	switch {
	case isEvent(line, "data"):
		m.sessions.Heard(readSid(line))
		m.toPage(line)
		return
	case isEvent(line, "ready"):
		m.ready(line)
		return
	case isEvent(line, "need"):
		var e struct{ Arch string }
		if json.Unmarshal(line, &e) == nil {
			m.link.Need(e.Arch)
		}
		return
	case isEvent(line, "stale"):
		var e struct{ Sessions, Ended int }
		if json.Unmarshal(line, &e) == nil {
			m.link.Stale(e.Sessions, e.Ended)
		}
		return
	case isEvent(line, "taken"):
		m.link.Taken()
		return
	case isEvent(line, "open"): // 那头运行了 deck open
		var e struct{ Path string }
		if json.Unmarshal(line, &e) == nil {
			m.out.Open(e.Path)
			m.out.Show()
		}
		return
	case m.crewLine(line):
		return
	case isEvent(line, "exit"):
		sid := readSid(line)
		m.crewExit(sid, line)
		m.link.Ended(sid)
		m.sessions.Remove(sid)
		m.toPage(line)
		return
	case isEvent(line, "resolved"):
		m.sessions.Resolve(readSid(line))
		return
	case isEvent(line, "status"):
		nudge(m.stale)
		return
	case isEvent(line, "signal"):
		var e struct {
			Sid, N int
			Alert
		}
		m.out.CheckFocus()
		if json.Unmarshal(line, &e) == nil && m.link.New(e.N) && m.sessions.Signal(e.Sid, e.Alert) {
			m.out.Alerted()
		}
		return
	case isEvent(line, "fs") && m.link.ID == "":
		line = stamp(line, "")
	}
	m.toPage(line) // 页面自己发的请求的回应，编号整个窗口里不重
}

// ready 先对上那头还在的终端，再告诉页面。
func (m *Machine) ready(line []byte) {
	m.out.CheckFocus()
	page, back, unseen := m.link.Ready(line)
	if page == nil {
		return
	}
	m.sendWorkspaces()
	m.send(page)
	m.homecoming(back)
	m.out.Changed()
	if unseen {
		m.out.Alerted()
	}
	m.mu.Lock()
	early := m.early
	m.early = nil
	m.mu.Unlock()
	for _, path := range early {
		m.out.Open(path)
	}
}

// Handle 处理主窗口发给这台的一行，r.Sid 已经是那头的编号。
func (m *Machine) Handle(r request, line []byte) {
	switch r.Method {
	case "spawn":
		m.spawn(r)
	case "kill":
		m.kill(r.Sid, "它的终端被关掉了")
	case "info":
		m.info(r)
	case "shell:add":
		m.addWorkspace(r)
	case "shell:remove":
		m.removeWorkspace(r.Path)
	case "shell:copy": // 剪贴板可能要等别的程序让出来，不能挡住后面的按键
		go func() { m.out.Reply(r.ID, nil, m.files.Copy(r.Path)) }()
	case "shell:paste":
		go func() {
			dir, err := m.files.Paste(r.Path, r.Beside)
			m.out.Reply(r.ID, dir, err)
		}()
	case "shell:drop":
		go func() {
			made, err := m.files.Drop(r.Path, r.Files)
			m.out.Reply(r.ID, made, err)
		}()
	case "shell:create":
		go func() {
			path, err := m.files.Create(r.Path, r.Name, r.Folder)
			m.out.Reply(r.ID, path, err)
		}()
	case "shell:rename":
		go func() {
			path, err := m.files.Rename(r.Path, r.Name)
			m.out.Reply(r.ID, path, err)
		}()
	case "shell:delete":
		go func() { m.out.Reply(r.ID, nil, m.files.Delete(r.Path)) }()
	case "shell:reveal": // 第一次访问 \\wsl.localhost 可能要等一会儿
		go func() {
			path, err := m.files.site.ToDesktop(r.Path)
			if err == nil {
				err = m.reveal(path, r.Folder)
			}
			m.out.Reply(r.ID, nil, err)
		}()
	case "shell:undo":
		go func() {
			back, err := m.files.Undo()
			m.out.Reply(r.ID, back, err)
		}()
	case "shell:seen":
		if m.connected() { // 断着的时候打的字没送到，还得等用户处理
			m.sessions.Seen(r.Sid)
		}
	case "shell:reconnect":
		m.link.Retry()
	case "shell:upgrade":
		m.link.Upgrade()
	case "shell:pause":
		m.Pause()
	default:
		if r.Method == "write" {
			m.sessions.Typed(r.Sid, r.D)
		}
		m.guard.Ask(r.ID)
		if !m.bridge.Send(toBridge(line, r.Sid)) {
			m.out.Reply(r.ID, nil, errBridgeDown)
		}
	}
}

func (m *Machine) sendWorkspaces() {
	m.send(mustJSON(map[string]any{"t": "workspaces", "at": m.link.ID, "list": m.workspaces.List(), "current": m.workspaces.Current()}))
}

// addWorkspace 核对路径后加进侧栏，回应完整路径。先发新列表再回应，页面拿到回应时侧栏里已经有它了。
func (m *Machine) addWorkspace(r request) {
	if m.link.ID == "" && strings.HasPrefix(r.Path, `\\`) {
		m.out.Reply(r.ID, nil, errors.New("打不开这个位置：只支持当前 WSL 发行版和本机磁盘上的文件夹"))
		return
	}
	m.addFolder(r.Path, func(path string, err error) { m.out.Reply(r.ID, path, err) })
}

func (m *Machine) addFolder(path string, done func(path string, err error)) {
	m.bridge.Request("stat", map[string]any{"path": path}, func(result json.RawMessage, err error) {
		var st struct {
			Path        string
			Exists, Dir bool
		}
		if err == nil {
			err = json.Unmarshal(result, &st)
		}
		switch {
		case err != nil:
		case !st.Exists:
			err = errors.New("没有这个文件夹：" + st.Path)
		case !st.Dir || !strings.HasPrefix(st.Path, "/"):
			err = errors.New("这不是文件夹：" + st.Path)
		default:
			m.workspaces.Add(st.Path)
			m.sendWorkspaces()
		}
		done(st.Path, err)
	})
}

// removeWorkspace 从侧栏去掉工作台，并结束它的终端；磁盘上的文件不动。
func (m *Machine) removeWorkspace(path string) {
	m.workspaces.Remove(path)
	for _, s := range m.sessions.List() {
		if s.Ws == path {
			m.kill(s.Sid, "工作台被移除了")
		}
	}
	m.sendWorkspaces()
}

// kill 结束一个终端，why 是说给秘书听的原因。
func (m *Machine) kill(sid int, why string) {
	m.out.Crew.Ended(sid, why)
	m.mail.Drop(sid)
	m.sessions.Remove(sid)
	m.link.End(sid)
}

// newborn 是刚开的一个终端。
type newborn struct {
	Sid int    `json:"sid"`
	Cwd string `json:"cwd"`
}

func opened(result json.RawMessage, err error) (s newborn, _ error) {
	if err == nil {
		err = json.Unmarshal(result, &s)
	}
	if err == nil && !validSid(s.Sid) {
		err = errors.New("那头给的终端编号不对")
	}
	return s, err
}

func (m *Machine) spawn(r request) {
	args := map[string]any{"ws": r.Ws, "cwd": r.Cwd, "cols": r.Cols, "rows": r.Rows}
	m.bridge.Request("spawn", args, func(result json.RawMessage, err error) {
		s, err := opened(result, err)
		if err == nil {
			m.sessions.Add(s.Sid, r.Ws, s.Cwd)
			// 开的过程中工作台被移除了。先登记再查，和 removeWorkspace 总有一边能收掉它
			if !m.workspaces.Has(r.Ws) {
				m.kill(s.Sid, "工作台被移除了")
				err = errors.New("工作台已移除")
			}
		}
		m.out.Reply(r.ID, newborn{m.slot.out(s.Sid), s.Cwd}, err)
	})
}

// info 是页面现问几个会话的情况，都是同一台的。
func (m *Machine) info(r request) {
	sids := slices.Clone(r.Sids)
	for i, sid := range sids {
		_, sids[i] = splitSid(sid)
	}
	m.bridge.Request("info", map[string]any{"sids": sids}, func(result json.RawMessage, err error) {
		infos := []SessionInfo{}
		if err == nil {
			err = json.Unmarshal(result, &infos)
		}
		infos = slices.DeleteFunc(infos, func(i SessionInfo) bool { return !slices.Contains(sids, i.Sid) })
		for i := range infos {
			infos[i].Sid = m.slot.out(infos[i].Sid)
		}
		m.out.Reply(r.ID, infos, err)
	})
}

// answer 是右下角卡片上点了一下。
func (m *Machine) answer(r request) {
	role := m.sessions.Role(r.Sid)
	if !m.connected() {
		if role != "" && r.Action == "reply" && r.Text != "" { // 写的时候刚好断了：留着，连上再交
			m.mail.Post(r.Sid, r.Text)
		}
		return
	}
	if a := m.sessions.Take(r.Sid); a != nil && !m.crewAnswer(role, *a, r) {
		write := func(d string) {
			m.bridge.Send(mustJSON(map[string]any{"m": "write", "sid": r.Sid, "d": d}))
		}
		go answer(*a, r.Action, r.Text, write, time.Sleep)
	}
}
