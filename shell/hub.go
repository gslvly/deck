package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"

	"deckweb/shell/cargo"
	"deckweb/shell/drag"
	"deckweb/shell/prefs"
	"deckweb/shell/proc"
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

// Hub 把几台机器和两个页面（主窗口、右下角入口）接起来：请求分给对的机器，状态合起来推给页面。
// 窗口自己的事（侧栏模式、预览宽度……）在这里处理，某一台的在 Machine。
type Hub struct {
	fleet      *Fleet
	settings   *prefs.Settings
	desktop    Desktop
	jobs       *cargo.Jobs
	tasks      *Tasks
	secretary  *Secretary
	doors      *Doors
	lifter     drag.Lifter // 空的就是不能往窗口外面拖
	main, dock Page
	changed    chan struct{}
	pushing    sync.Mutex // 算状态和推出去连着做，不然旧的可能盖掉新的

	mu      sync.Mutex
	unsaved string       // 预览里改了还没保存的文件
	pending []openFolder // 主窗口的页面还没连上时要打开的目录
	barOff  bool
}

type openFolder struct {
	At   string `json:"at"`
	Path string `json:"path"`
}

func NewHub(desktop Desktop, settings *prefs.Settings) *Hub {
	h := &Hub{desktop: desktop, settings: settings, fleet: NewFleet(settings), changed: make(chan struct{}, 1)}
	h.jobs = &cargo.Jobs{Show: func(line []byte) { h.main.Send(line) }}
	h.tasks = LoadTasks(settings.Beside("tasks.json"), h.crewAt)
	h.secretary = &Secretary{settings: settings, tasks: h.tasks, here: func() *Machine { return h.fleet.Find("") }, onChange: h.touch}
	h.doors = &Doors{fleet: h.fleet, onChange: h.touch, onAsk: desktop.Attention}
	h.secretary.errands = &Errands{tasks: h.tasks, fleet: h.fleet, doors: h.doors}
	return h
}

// NewMachine 造一台接在这个窗口上的机器，还没放进来，也没开始连。
func (h *Hub) NewMachine(about About, launch proc.Launch, settings *prefs.Settings) *Machine {
	return NewMachine(about, h.fleet.Slot(about.ID), launch, settings, Outside{
		Send: h.main.Send, Reply: h.reply, Changed: h.touch,
		CheckFocus: h.CheckFocus, Alerted: h.desktop.Attention, Show: h.desktop.ShowMain,
		Open: func(path string) { h.deliver(openFolder{about.ID, path}) },
		Crew: h.crewWatch(about.ID),
	})
}

// Run 推送状态变化。
func (h *Hub) Run() {
	if here := h.fleet.Find(""); here != nil {
		go here.Watch()
	}
	for range h.changed {
		h.push()
	}
}

// Restore 把上次在窗口里的服务器放回来，不连，要用哪台由用户自己点。
func (h *Hub) Restore() {
	for _, m := range h.fleet.Restore() {
		go m.Watch()
	}
}

// Join 把一台服务器连进这个窗口，不等它连上。已经在了、又没断开的，什么也不做。
func (h *Hub) Join(id string) {
	m, fresh := h.fleet.Join(id)
	switch {
	case fresh:
		h.welcome(m)
	case m.link.Paused():
		m.link.Retry()
	}
}

// Leave 从窗口里去掉一台，终端留在那头跑。
func (h *Hub) Leave(id string) {
	if h.fleet.Leave(id) {
		h.doors.settle(id, true)
		h.push()
	}
}

// Moved 是 old 的地址改成了 id，在原来的位置重新连。
func (h *Hub) Moved(old, id string) {
	h.pushing.Lock() // 换到一半的样子不能给页面看，不然它会先跳回本机
	m, fresh := h.fleet.Replace(old, id)
	h.pushing.Unlock()
	h.doors.settle(old, true)
	h.tasks.Moved(old, id, m.About().Label)
	if fresh {
		h.welcome(m)
		return
	}
	h.push()
}

// Visit 把一台连进来，并且让页面切过去。
func (h *Hub) Visit(id string) {
	h.Join(id)
	h.fleet.SetCurrent(id)
	h.main.Send(mustJSON(map[string]any{"t": "visit", "at": id})) // 页面还没连上的话，看 shell 里的 current
}

// Arrive 照命令行说的做：连上服务器，打开文件夹。here 把本机的文件夹换成 bridge 认得的写法。
func (h *Hub) Arrive(o Options, here func(string) string) {
	if o.SSH != "" {
		h.Visit(o.SSH)
		h.Open(o.SSH, o.Folder)
		return
	}
	h.Open("", here(o.Folder))
}

func (h *Hub) welcome(m *Machine) {
	h.push() // 页面先知道有这台，再收它的东西
	m.Greet()
	h.start(m)
}

func (h *Hub) start(m *Machine) {
	go m.Watch()
	go m.link.dial()
}

// touch 记下「状态变了」；连着变几次只推最后一次。
func (h *Hub) touch() { nudge(h.changed) }

func nudge(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

func (h *Hub) push() {
	h.pushing.Lock()
	defer h.pushing.Unlock()
	state := h.state()
	h.main.Send(state)
	h.dock.Send(state)
}

type sessionState struct {
	Session
	At   string `json:"at"`
	Look int    `json:"look"`
	Held int    `json:"held,omitempty"` // 卡片上写的话，还有几句没交给它
}

type machineState struct {
	About
	State  string `json:"state"` // on、joining、off、paused，见 Link.Status
	Text   string `json:"text"`
	Stale  bool   `json:"stale"` // 那头常驻的是旧版，等用户点升级
	Undo   bool   `json:"undo"`
	Folded bool   `json:"folded"`
}

func (h *Hub) state() []byte {
	h.mu.Lock()
	bar := !h.barOff
	h.mu.Unlock()
	sessions, machines := []sessionState{}, []machineState{}
	for _, m := range h.fleet.List() {
		about := m.About()
		state, text := m.link.Status()
		machines = append(machines, machineState{about, state, text, m.link.Outdated(), m.files.CanUndo(), h.fleet.Folded(about.ID)})
		for _, s := range m.sessions.List() {
			held := m.mail.Waiting(s.Sid)
			s.Sid = m.slot.out(s.Sid)
			s.Card = s.Card && m.connected() // 断着时批了也送不过去，先不弹
			sessions = append(sessions, sessionState{s, about.ID, about.Look, held})
		}
	}
	return mustJSON(map[string]any{"t": "state", "sessions": sessions, "machines": machines, "current": h.fleet.Current(), "bar": bar, "secretary": h.secretary.State(), "doors": h.doors.State()})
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
		h.Blur()
	}
}

// Blur 记下主窗口不在前台了。
func (h *Hub) Blur() {
	for _, m := range h.fleet.List() {
		m.sessions.Blur()
	}
}

// QuitWarning 说明现在退出会丢掉什么；没有就返回空。服务器上的终端会接着跑，不算。
func (h *Hub) QuitWarning() string {
	h.mu.Lock()
	unsaved := h.unsaved
	h.mu.Unlock()
	busy, held := 0, 0
	for _, m := range h.fleet.List() {
		for _, s := range m.sessions.List() {
			if s.Busy && !m.link.Keeps() {
				busy++
			}
			held += m.mail.Waiting(s.Sid) // 记在这边，留在服务器上的也会丢
		}
	}
	var lines []string
	if unsaved != "" {
		lines = append(lines, path.Base(unsaved)+" 改了还没保存，退出后修改会丢掉。")
	}
	if busy > 0 {
		lines = append(lines, fmt.Sprintf("还有 %d 个会话在运行，退出后会一起结束。", busy))
	}
	if held > 0 {
		lines = append(lines, fmt.Sprintf("你有 %d 句回复还没交过去，退出后会丢掉。", held))
	}
	return strings.Join(lines, "\n")
}

// Open 把 at 那台上的一个目录作为工作台打开（命令行参数、资源管理器右键、再次启动）。
func (h *Hub) Open(at, dir string) {
	if m := h.fleet.Find(at); m != nil && dir != "" {
		m.Open(dir)
	}
}

func (h *Hub) deliver(f openFolder) {
	if !h.main.Send(mustJSON(map[string]any{"t": "open", "at": f.At, "path": f.Path})) {
		h.mu.Lock()
		h.pending = append(h.pending, f)
		h.mu.Unlock()
	}
}

// ShowPlaces 让主窗口列出可以连的服务器。
func (h *Hub) ShowPlaces() { h.main.Send([]byte(`{"t":"places"}`)) }

// Dropped 告诉主窗口拖进来的是哪些文件；放在哪个文件夹上只有页面知道，由它再发 shell:drop。
func (h *Hub) Dropped(files []string) {
	h.main.Send(mustJSON(map[string]any{"t": "dropped", "files": files}))
}

// Tell 在主窗口里弹一条说明：后台做的事没做成。
func (h *Hub) Tell(title, text string) {
	h.main.Send(mustJSON(map[string]any{"t": "tell", "title": title, "text": text}))
}

// AttachMain 接上主窗口的页面，先补上它错过的东西。
func (h *Hub) AttachMain(c conn, hello map[string]any) {
	h.mu.Lock()
	h.unsaved = "" // 页面重新打开过，没保存的已经不在了
	h.mu.Unlock()
	hello["open"] = h.take()
	hello["current"], hello["workspace"] = h.fleet.Current(), ""
	if m := h.fleet.Find(h.fleet.Current()); m != nil {
		hello["workspace"] = m.workspaces.Current()
	}
	hello["agents"] = h.settings.Get().ShowAgents
	hello["previewWidth"] = h.settings.Get().PreviewWidth
	_ = c.Send(mustJSON(hello)) // 接上之前先说，别的事才不会抢在前面
	h.main.Attach(c)
	h.push()
	for _, m := range h.fleet.List() {
		m.Greet()
	}
	h.push()
	for _, f := range h.take() { // 刚才那一会儿里来的
		h.deliver(f)
	}
}

func (h *Hub) take() []openFolder {
	h.mu.Lock()
	defer h.mu.Unlock()
	list := h.pending
	h.pending = nil
	return list
}

func (h *Hub) AttachDock(c conn) {
	h.dock.Attach(c)
	h.push()
}

type request struct {
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"m"`
	At      machineAt       `json:"at"` // 哪台机器；带 sid 的按 sid 找
	Sid     int             `json:"sid"`
	Sids    []int           `json:"sids"`
	Ws      string          `json:"ws"`
	Path    string          `json:"path"`
	Beside  string          `json:"beside"` // shell:paste：见 Transfer.Paste
	Files   []string        `json:"files"`
	From    machineAt       `json:"from"` // shell:carry：从哪台的 Src 来
	Src     string          `json:"src"`
	Copy    bool            `json:"copy"`
	Turn    int             `json:"turn"` // shell:lift：页面第几次拖
	Job     int             `json:"job"`  // 哪件；dock:door：哪张卡片
	Name    string          `json:"name"`
	Folder  bool            `json:"folder"`
	Cwd     string          `json:"cwd"`
	Cols    int             `json:"cols"`
	Rows    int             `json:"rows"`
	Focused bool            `json:"focused"`
	Agents  bool            `json:"agents"`
	Fresh   bool            `json:"fresh"` // shell:secretary：开新对话，不接着聊
	Folded  bool            `json:"folded"`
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
	case "shell:view":
		h.view(r)
	case "shell:fold":
		h.fleet.Fold(string(r.At), r.Folded)
		h.touch()
	case "shell:sidebar":
		h.settings.Change(func(s *prefs.Data) { s.ShowAgents = r.Agents })
	case "shell:preview":
		h.settings.Change(func(s *prefs.Data) { s.PreviewWidth = r.W })
	case "shell:unsaved":
		h.mu.Lock()
		h.unsaved = r.Path
		h.mu.Unlock()
	case "shell:carry":
		h.carry(r)
	case "shell:lift":
		h.lift(r)
	case "shell:lift-stop":
		if h.lifter != nil {
			h.lifter.Stop()
		}
	case "shell:job-stop":
		h.jobs.Stop(r.Job)
	case "shell:secretary":
		h.secretary.Open(r.Cols, r.Rows, r.Fresh, func(sid int, err error) { h.reply(r.ID, sid, err) })
	case "shell:painted":
		h.desktop.MainPainted()
	default:
		var m *Machine
		switch {
		case r.Sid != 0:
			m, r.Sid = h.fleet.Whose(r.Sid)
		case len(r.Sids) > 0:
			m, _ = h.fleet.Whose(r.Sids[0])
		default:
			m = h.fleet.Find(string(r.At))
		}
		if m == nil { // 刚断开
			h.reply(r.ID, nil, errBridgeDown)
			return
		}
		m.Handle(r, line)
	}
}

// view 记下在看哪台的哪个会话。别的机器上的就都没在看了。
func (h *Hub) view(r request) {
	at, focused := h.fleet.Find(string(r.At)), r.Focused && h.desktop.MainFocused()
	if at == nil {
		return
	}
	h.fleet.SetCurrent(at.link.ID)
	at.workspaces.SetCurrent(r.Ws)
	whose, raw := h.fleet.Whose(r.Sid)
	for _, m := range h.fleet.List() {
		if m == whose {
			m.sessions.SetView(raw, focused)
		} else {
			m.sessions.SetView(0, focused)
		}
	}
}

// reply 回应主窗口的一个请求；没带 id 的不用回。用户自己不要了的不算出错，回应空的。
func (h *Hub) reply(id json.RawMessage, result any, err error) {
	switch {
	case len(id) == 0:
	case errors.Is(err, context.Canceled):
		h.main.Send(mustJSON(map[string]any{"id": id, "r": nil}))
	case err != nil:
		h.main.Send(mustJSON(map[string]any{"id": id, "e": err.Error()}))
	default:
		h.main.Send(mustJSON(map[string]any{"id": id, "r": result}))
	}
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
	case "dock:secretary": // 没开着的话，页面会去开
		h.main.Send([]byte(`{"t":"secretary"}`))
		h.desktop.ShowMain()
	case "dock:door": // 秘书要用的服务器没连着，用户点了连接，或者不连
		h.doors.Answer(r.Job, r.Action == "approve")
	case "dock:open":
		if r.Sid != 0 { // 没说哪个终端，就只打开主窗口
			h.main.Send(mustJSON(map[string]any{"t": "activate", "sid": r.Sid}))
		}
		h.desktop.ShowMain()
	case "dock:dismiss", "dock:answer":
		m, sid := h.fleet.Whose(r.Sid)
		if m == nil {
			return
		}
		if r.Sid = sid; r.Method == "dock:dismiss" {
			m.sessions.Dismiss(sid)
			return
		}
		m.answer(r)
	}
}
