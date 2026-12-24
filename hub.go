package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"
	"time"
)

// Desktop 是 Hub 要用到的窗口操作。
type Desktop interface {
	ShowMain()
	MainPainted() // 主窗口打开后，页面画好了第一帧
	MainFocused() bool
	Attention() // 有新提醒，主窗口不在前台时让任务栏图标闪
	ResizeDock(w, h int)
	FocusDock()
}

// Hub 把 bridge、会话状态和两个页面（主窗口、右下角入口）接起来。
// 页面发来的请求里 `shell:` 开头的在这里处理，其余原样转给 bridge。
type Hub struct {
	bridge     *Bridge
	link       *Link
	sessions   *Sessions
	workspaces *Workspaces
	settings   *Settings
	desktop    Desktop
	files      *Transfer
	reveal     func(path string, folder bool) error // 在文件管理器中打开，路径是这台电脑上的
	main, dock Page
	changed    chan struct{}
	stale      chan struct{} // 程序报的状态变了，该马上问一次

	mu      sync.Mutex
	unsaved string   // 预览里改了还没保存的文件
	pending []string // 主窗口的页面还没连上时要打开的目录
	barOff  bool
}

func NewHub(launch Launch, desktop Desktop, settings *Settings) *Hub {
	h := &Hub{desktop: desktop, workspaces: &Workspaces{settings}, settings: settings, changed: make(chan struct{}, 1), stale: make(chan struct{}, 1)}
	h.sessions = &Sessions{onChange: h.touch}
	h.files = &Transfer{onChange: h.touch}
	h.bridge = NewBridge(launch, h.fromBridge, h.lost)
	h.link = NewLink(h.sessions, h.workspaces)
	h.link.Dial = func() { _ = h.Connect() }
	h.link.Kill = func(sid int) { h.bridge.Send(mustJSON(map[string]any{"m": "kill", "sid": sid})) }
	h.link.OnText = func(event []byte) { h.main.Send(event) }
	h.files.bridge = h.bridge
	return h
}

// Connect 起 bridge。经 SSH 连的，起不来也只是显示在断线条上。
func (h *Hub) Connect() error {
	err := h.bridge.Start()
	if err != nil {
		h.lost(err.Error())
	}
	return err
}

func (h *Hub) lost(reason string) {
	h.main.Send(h.link.Lost(reason))
	h.touch()
}

func (h *Hub) connected() bool { return h.bridge.Ready() != nil }

// Run 推送状态变化，并且每 1.5 秒问一次前台程序和标题；程序说自己状态变了就马上问。
func (h *Hub) Run() {
	go h.poll()
	for range h.changed {
		state := h.state()
		h.main.Send(state)
		h.dock.Send(state)
	}
}

func (h *Hub) poll() {
	for tick := time.Tick(1500 * time.Millisecond); ; {
		select {
		case <-tick:
		case <-h.stale:
		}
		var sids []int
		for _, s := range h.sessions.List() {
			sids = append(sids, s.Sid)
		}
		if len(sids) == 0 {
			continue
		}
		var infos []SessionInfo
		if h.bridge.Call("info", map[string]any{"sids": sids}, &infos) == nil {
			h.sessions.Update(infos)
		}
	}
}

// touch 记下「状态变了」；连着变几次只推最后一次。
func (h *Hub) touch() { nudge(h.changed) }

func nudge(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

func (h *Hub) state() []byte {
	h.mu.Lock()
	bar := !h.barOff
	h.mu.Unlock()
	sessions, connected := h.sessions.List(), h.connected()
	if !connected { // 批了也送不过去，先不弹
		for i := range sessions {
			sessions[i].Card = false
		}
	}
	return mustJSON(map[string]any{"t": "state", "sessions": sessions, "connected": connected, "bar": bar, "undo": h.files.CanUndo(), "host": h.link.Host})
}

// SetBar 决定右下角入口平时显不显示；有卡片时总会弹出来。
func (h *Hub) SetBar(on bool) {
	h.mu.Lock()
	same := h.barOff == !on
	h.barOff = !on
	h.mu.Unlock()
	if !same {
		h.touch()
	}
}

// CheckFocus 按系统的说法纠正「主窗口在前台」：页面偶尔会误以为自己有焦点，那样会漏掉提醒。
func (h *Hub) CheckFocus() {
	if !h.desktop.MainFocused() {
		h.sessions.Blur()
	}
}

// QuitWarning 说明现在退出会丢掉什么；没有就返回空。
func (h *Hub) QuitWarning() string {
	h.mu.Lock()
	unsaved := h.unsaved
	h.mu.Unlock()
	busy := 0
	for _, s := range h.sessions.List() {
		if s.Busy {
			busy++
		}
	}
	var lines []string
	if unsaved != "" {
		lines = append(lines, path.Base(unsaved)+" 改了还没保存，退出后修改会丢掉。")
	}
	if busy > 0 && !h.link.Keeps() {
		lines = append(lines, fmt.Sprintf("还有 %d 个会话在运行，退出后会一起结束。", busy))
	}
	return strings.Join(lines, "\n")
}

// Open 把一个目录作为工作台打开（命令行参数、资源管理器右键、再次启动）。
func (h *Hub) Open(dir string) {
	if dir == "" {
		return
	}
	if !h.main.Send(mustJSON(map[string]any{"t": "open", "path": dir})) {
		h.mu.Lock()
		h.pending = append(h.pending, dir)
		h.mu.Unlock()
	}
}

// ShowPlaces 让主窗口列出可以连的服务器。
func (h *Hub) ShowPlaces() { h.main.Send([]byte(`{"t":"places"}`)) }

// Dropped 告诉主窗口拖进来的是哪些文件；放在哪个文件夹上只有页面知道，由它再发 shell:drop。
func (h *Hub) Dropped(files []string) {
	h.main.Send(mustJSON(map[string]any{"t": "dropped", "files": files}))
}

// AttachMain 接上主窗口的页面，先补上它错过的东西。
func (h *Hub) AttachMain(c conn, hello map[string]any) {
	h.mu.Lock()
	hello["open"], h.pending = h.pending, nil
	h.unsaved = "" // 页面重新打开过，没保存的已经不在了
	h.mu.Unlock()
	hello["host"] = h.link.Host
	hello["workspace"] = h.workspaces.Current()
	hello["agents"] = h.settings.Get().ShowAgents
	hello["previewWidth"] = h.settings.Get().PreviewWidth
	h.main.Attach(c)
	h.main.Send(mustJSON(hello))
	h.sendWorkspaces()
	if line := h.link.Page(); line != nil {
		h.main.Send(line)
	}
	h.main.Send(h.state())
}

func (h *Hub) AttachDock(c conn) {
	h.dock.Attach(c)
	h.dock.Send(h.state())
}

func (h *Hub) fromBridge(line []byte) {
	switch {
	case isEvent(line, "data"):
		h.sessions.Heard(dataSid(line))
	case isEvent(line, "ready"):
		h.ready(line)
		return
	case isEvent(line, "need"):
		var e struct{ Arch string }
		if json.Unmarshal(line, &e) == nil {
			h.link.Need(e.Arch)
		}
		return
	case isEvent(line, "taken"):
		h.link.Taken()
		return
	case isEvent(line, "open"): // 那头运行了 deck open
		var e struct{ Path string }
		if json.Unmarshal(line, &e) == nil {
			h.Open(e.Path)
			h.desktop.ShowMain()
		}
		return
	case isEvent(line, "exit"):
		var e struct{ Sid int }
		if json.Unmarshal(line, &e) == nil {
			h.link.Ended(e.Sid)
			h.sessions.Remove(e.Sid)
		}
	case isEvent(line, "resolved"):
		var e struct{ Sid int }
		if json.Unmarshal(line, &e) == nil {
			h.sessions.Resolve(e.Sid)
		}
		return
	case isEvent(line, "status"):
		nudge(h.stale)
		return
	case isEvent(line, "signal"):
		var e struct {
			Sid, N int
			Alert
		}
		h.CheckFocus()
		if json.Unmarshal(line, &e) == nil && h.link.New(e.N) && h.sessions.Signal(e.Sid, e.Alert) {
			h.desktop.Attention()
		}
		return
	}
	h.main.Send(line)
}

// ready 先对上那头还在的终端，再告诉页面。
func (h *Hub) ready(line []byte) {
	h.CheckFocus()
	page, unseen := h.link.Ready(line)
	h.sendWorkspaces()
	h.main.Send(page)
	h.touch()
	if unseen {
		h.desktop.Attention()
	}
}

// Tell 在主窗口里弹一条说明：后台做的事没做成。
func (h *Hub) Tell(title, text string) {
	h.main.Send(mustJSON(map[string]any{"t": "tell", "title": title, "text": text}))
}

type request struct {
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"m"`
	Sid     int             `json:"sid"`
	Ws      string          `json:"ws"`
	Path    string          `json:"path"`
	Beside  string          `json:"beside"` // shell:paste：见 Transfer.Paste
	Files   []string        `json:"files"`
	Name    string          `json:"name"`
	Folder  bool            `json:"folder"`
	Cwd     string          `json:"cwd"`
	Cols    int             `json:"cols"`
	Rows    int             `json:"rows"`
	Focused bool            `json:"focused"`
	Agents  bool            `json:"agents"`
	Action  string          `json:"action"`
	Text    string          `json:"text"`
	D       string          `json:"d"` // write：打的字
	W       int             `json:"w"`
	H       int             `json:"h"`
}

// FromMain 处理主窗口发来的一行。
func (h *Hub) FromMain(line []byte) {
	var r request
	if json.Unmarshal(line, &r) != nil {
		return
	}
	switch r.Method {
	case "spawn":
		h.spawn(r)
	case "kill":
		h.kill(r.Sid)
	case "shell:add":
		h.addWorkspace(r)
	case "shell:remove":
		h.removeWorkspace(r.Path)
	case "shell:copy": // 剪贴板可能要等别的程序让出来，不能挡住后面的按键
		go func() { h.reply(r.ID, nil, h.files.Copy(r.Path)) }()
	case "shell:paste":
		go func() {
			dir, err := h.files.Paste(r.Path, r.Beside)
			h.reply(r.ID, dir, err)
		}()
	case "shell:drop":
		go func() {
			made, err := h.files.Drop(r.Path, r.Files)
			h.reply(r.ID, made, err)
		}()
	case "shell:create":
		go func() {
			path, err := h.files.Create(r.Path, r.Name, r.Folder)
			h.reply(r.ID, path, err)
		}()
	case "shell:delete":
		go func() { h.reply(r.ID, nil, h.files.Delete(r.Path)) }()
	case "shell:reveal": // 第一次访问 \\wsl.localhost 可能要等一会儿
		go func() {
			path, err := h.files.site.ToDesktop(r.Path)
			if err == nil {
				err = h.reveal(path, r.Folder)
			}
			h.reply(r.ID, nil, err)
		}()
	case "shell:undo":
		go func() { h.reply(r.ID, nil, h.files.Undo()) }()
	case "shell:view":
		h.workspaces.SetCurrent(r.Ws)
		h.sessions.SetView(r.Sid, r.Focused && h.desktop.MainFocused())
	case "shell:sidebar":
		h.settings.Change(func(s *settingsData) { s.ShowAgents = r.Agents })
	case "shell:preview":
		h.settings.Change(func(s *settingsData) { s.PreviewWidth = r.W })
	case "shell:unsaved":
		h.mu.Lock()
		h.unsaved = r.Path
		h.mu.Unlock()
	case "shell:painted":
		h.desktop.MainPainted()
	case "shell:seen":
		if h.connected() { // 断着的时候打的字没送到，还得等用户处理
			h.sessions.Take(r.Sid)
		}
	case "shell:reconnect":
		h.link.Retry()
	default:
		if r.Method == "write" {
			h.sessions.Typed(r.Sid, r.D)
		}
		if !h.bridge.Send(line) {
			h.reply(r.ID, nil, errBridgeDown)
		}
	}
}

// reply 回应主窗口的一个请求；没带 id 的不用回。
func (h *Hub) reply(id json.RawMessage, result any, err error) {
	switch {
	case len(id) == 0:
	case err != nil:
		h.main.Send(mustJSON(map[string]any{"id": id, "e": err.Error()}))
	default:
		h.main.Send(mustJSON(map[string]any{"id": id, "r": result}))
	}
}

func (h *Hub) sendWorkspaces() {
	h.main.Send(mustJSON(map[string]any{"t": "workspaces", "list": h.workspaces.List()}))
}

// addWorkspace 核对路径后加进侧栏，回应完整路径。先发新列表再回应，页面拿到回应时侧栏里已经有它了。
func (h *Hub) addWorkspace(r request) {
	if h.link.Host == "" && strings.HasPrefix(r.Path, `\\`) {
		h.reply(r.ID, nil, errors.New("打不开这个位置：只支持当前 WSL 发行版和本机磁盘上的文件夹"))
		return
	}
	h.bridge.Request("stat", map[string]any{"path": r.Path}, func(result json.RawMessage, err error) {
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
		case !st.Dir:
			err = errors.New("这不是文件夹：" + st.Path)
		default:
			h.workspaces.Add(st.Path)
			h.sendWorkspaces()
		}
		h.reply(r.ID, st.Path, err)
	})
}

// removeWorkspace 从侧栏去掉工作台，并结束它的终端；磁盘上的文件不动。
func (h *Hub) removeWorkspace(path string) {
	h.workspaces.Remove(path)
	for _, s := range h.sessions.List() {
		if s.Ws == path {
			h.kill(s.Sid)
		}
	}
	h.sendWorkspaces()
}

func (h *Hub) kill(sid int) {
	h.sessions.Remove(sid)
	h.link.End(sid)
}

// FromDock 处理右下角入口发来的一行。
func (h *Hub) FromDock(line []byte) {
	var r request
	if json.Unmarshal(line, &r) != nil {
		return
	}
	switch r.Method {
	case "dock:size":
		h.desktop.ResizeDock(r.W, r.H)
	case "dock:focus":
		h.desktop.FocusDock()
	case "dock:show":
		h.desktop.ShowMain()
	case "dock:new":
		h.desktop.ShowMain()
		h.main.Send([]byte(`{"t":"new"}`))
	case "dock:dismiss":
		h.sessions.Dismiss(r.Sid)
	case "dock:open":
		h.main.Send(mustJSON(map[string]any{"t": "activate", "sid": r.Sid}))
		h.desktop.ShowMain()
	case "dock:answer":
		if !h.connected() {
			return
		}
		if a := h.sessions.Take(r.Sid); a != nil {
			write := func(d string) { h.bridge.Send(mustJSON(map[string]any{"m": "write", "sid": r.Sid, "d": d})) }
			go answer(*a, r.Action, r.Text, write, time.Sleep)
		}
	}
}

func (h *Hub) spawn(r request) {
	args := map[string]any{"ws": r.Ws, "cwd": r.Cwd, "cols": r.Cols, "rows": r.Rows}
	h.bridge.Request("spawn", args, func(result json.RawMessage, err error) {
		var s struct {
			Sid int
			Cwd string
		}
		if err == nil {
			err = json.Unmarshal(result, &s)
		}
		if err == nil {
			h.sessions.Add(s.Sid, r.Ws, s.Cwd)
			// 开的过程中工作台被移除了。先登记再查，和 removeWorkspace 总有一边能收掉它
			if !h.workspaces.Has(r.Ws) {
				h.kill(s.Sid)
				err = errors.New("工作台已移除")
			}
		}
		h.reply(r.ID, result, err)
	})
}
