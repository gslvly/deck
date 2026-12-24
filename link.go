package main

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
)

// Link 管经 SSH 连着的那头：断开后终端还在不在、要不要自动重连、重新连上时怎么对上。
// 本机和 WSL 的 bridge 断了终端就没了，Host 是空的，这里只负责说一声。
type Link struct {
	Host    string                  // 给人看的名字
	Install func(arch string) error // 把自带的 deck 装过去
	Kill    func(sid int)
	Dial    func()
	OnText  func(event []byte) // 连接断着的时候，说明变了

	sessions   *Sessions
	workspaces *Workspaces
	redial     Redial

	mu        sync.Mutex
	hello     map[string]any // 最近一次 ready
	up        bool           // 这一次连接收到过 ready
	keep      bool           // 断开后终端还在那头跑着
	run       string         // 那头常驻进程的编号，变了就是以前的终端都没了
	seen      int            // 收到过的最后一条提醒
	doomed    map[int]bool   // 要结束的终端，等那头确认
	need      string         // 那头缺哪种架构的 deck
	installed bool           // 已经装过一次，还说缺就不再装
	taken     bool           // 被别的窗口接走了
	offline   []byte         // 断着的时候页面要显示的，页面后连上时补发
}

// kept 是重新连上时，那头还在的一个终端。
type kept struct {
	Sid    int    `json:"sid"`
	Ws     string `json:"ws"`
	Cwd    string `json:"cwd"`
	Alerts []struct {
		N int `json:"n"`
		Alert
	} `json:"alerts"`
}

func NewLink(sessions *Sessions, workspaces *Workspaces) *Link {
	l := &Link{sessions: sessions, workspaces: workspaces, doomed: map[int]bool{}}
	l.redial.dial = func() { l.Dial() }
	return l
}

// Ready 对上那头还在的终端和提醒，返回给页面的 ready，以及有没有用户没看到的新提醒。
func (l *Link) Ready(line []byte) (page []byte, unseen bool) {
	var r struct {
		Keep     bool
		Run      string
		Sessions []kept
	}
	hello := map[string]any{}
	if json.Unmarshal(line, &r) != nil || json.Unmarshal(line, &hello) != nil {
		return line, false
	}
	l.redial.Reset()
	l.mu.Lock()
	fresh := l.run != "" && l.run != r.Run
	if l.run != r.Run {
		l.seen, l.doomed = 0, map[int]bool{}
	}
	l.hello, l.up, l.keep, l.run = hello, true, r.Keep, r.Run
	l.need, l.installed, l.taken, l.offline = "", false, false, nil
	list := slices.DeleteFunc(r.Sessions, func(k kept) bool { return l.doomed[k.Sid] })
	doomed := l.doomed
	l.doomed = map[int]bool{}
	l.mu.Unlock()

	for sid := range doomed { // 断开前后关掉的，那头可能没收到
		l.End(sid)
	}
	if fresh || !r.Keep {
		l.sessions.Reset()
	}
	if r.Keep {
		l.sessions.Keep(list)
		unseen = l.restore(list)
	}
	return l.page(fresh), unseen
}

// restore 补上断开时错过的提醒；断开时已经有结果的审批去掉。
func (l *Link) restore(list []kept) (unseen bool) {
	for _, k := range list {
		if !l.workspaces.Has(k.Ws) {
			l.workspaces.Add(k.Ws)
		}
		waiting := false
		for _, a := range k.Alerts {
			waiting = waiting || a.Kind == kindApproval
		}
		if !waiting {
			l.sessions.Resolve(k.Sid)
		}
		for _, a := range k.Alerts {
			if l.New(a.N) && l.sessions.Signal(k.Sid, a.Alert) {
				unseen = true
			}
		}
	}
	return unseen
}

// New 看编号是 n 的提醒是不是第一次收到。没有编号的都算。
func (l *Link) New(n int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if n != 0 && n <= l.seen {
		return false
	}
	l.seen = max(l.seen, n)
	return true
}

// Page 是页面刚连上时要补的：连着就是 ready，断着就是断线的说明，还没连过是 nil。
func (l *Link) Page() []byte {
	l.mu.Lock()
	up, offline := l.up, l.offline
	l.mu.Unlock()
	if up {
		return l.page(false)
	}
	return offline
}

func (l *Link) page(fresh bool) []byte {
	l.mu.Lock()
	hello := map[string]any{}
	for k, v := range l.hello {
		hello[k] = v
	}
	keep := l.keep
	l.mu.Unlock()
	list := []kept{}
	if keep {
		for _, s := range l.sessions.List() {
			list = append(list, kept{Sid: s.Sid, Ws: s.Ws, Cwd: s.Cwd})
		}
	}
	hello["keep"], hello["fresh"], hello["sessions"] = keep, fresh, list
	return mustJSON(hello)
}

// End 结束一个终端。记着，等那头说它退出了才算；没送到的重新连上后再送。
func (l *Link) End(sid int) {
	l.mu.Lock()
	if l.keep {
		l.doomed[sid] = true
	}
	l.mu.Unlock()
	l.Kill(sid)
}

// Ended 是那头说终端已经退出。
func (l *Link) Ended(sid int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.doomed, sid)
}

// Need 是那头缺 deck，或者和自带的不是同一份；等这次连接结束就装。
func (l *Link) Need(arch string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.need = arch
}

// Taken 是别的窗口连上了同一台，把这里顶掉了。不能自动重连，不然会互相顶来顶去。
func (l *Link) Taken() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.taken = true
}

// Keeps 报告退出或断开后，终端是不是还在那头跑着。
func (l *Link) Keeps() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.keep
}

// Lost 在连接断开后调用，安排装 deck 或者重连，返回给页面的说明。
func (l *Link) Lost(reason string) []byte {
	l.mu.Lock()
	was, need, installed := l.up, l.need, l.installed
	l.up, l.need = false, ""
	keep, taken := l.keep, l.taken
	l.mu.Unlock()
	if !keep {
		l.sessions.Reset()
	}

	text := "连接已断开，终端都已结束。"
	switch {
	case l.Host == "":
	case taken:
		text = "别的窗口连上了 " + l.Host + "，这里先断开了，终端还在上面跑着。"
	case need != "" && installed:
		text = "连不上 " + l.Host + "：刚装上的 deck 还是和自带的对不上。"
	case need != "":
		text = "正在往 " + l.Host + " 上装 deck。"
		go l.install(need)
	case hopeless(reason):
		text = "连不上 " + l.Host + "：" + explain(reason)
	default:
		text = lostText(l.Host, reason, was, keep)
		l.redial.Later()
	}
	return l.say(text)
}

func (l *Link) install(arch string) {
	err := l.Install(arch)
	l.mu.Lock()
	l.installed = err == nil
	l.mu.Unlock()
	if err != nil {
		l.OnText(l.say("往 " + l.Host + " 上装 deck 没装成：" + err.Error()))
		return
	}
	l.Dial()
}

// Retry 是用户点了「重新连接」。
func (l *Link) Retry() {
	l.redial.Reset()
	l.mu.Lock()
	l.taken, l.installed = false, false
	l.mu.Unlock()
	l.Dial()
}

func (l *Link) say(text string) []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.offline = mustJSON(map[string]any{"t": "bridge-exit", "text": text, "kept": l.keep})
	return l.offline
}

func lostText(host, reason string, was, keep bool) string {
	text := "连不上 " + host + "，"
	switch {
	case keep:
		text = "和 " + host + " 的连接断了，终端还在上面跑着，"
	case was:
		text = "和 " + host + " 的连接断了，终端都已结束，"
	}
	text += "正在重新连接。"
	if why := lastLine(reason); why != "" {
		text += "（" + why + "）"
	}
	return text
}

// 再试也没用的几种，等用户处理好了自己点「重新连接」。一直试登录还可能被服务器封掉。
// 说明是空的就用原话。
var hopelessSigns = []struct{ sign, text string }{
	{"Permission denied", "登录不了。只支持密钥和 ssh-agent，先确认在终端里 ssh 不用输密码就能进去。"},
	{"Too many authentication", "登录不了，试的密钥太多。在 ~/.ssh/config 里给它写明用哪个密钥。"},
	{"Host key verification failed", "还没确认过它的主机密钥，或者密钥变了。先在终端里 ssh 一次。"},
	{"登录不了：", ""}, // 这几句是 Direct 说的
	{"读不了密钥", ""},
	{"取不出存着的密码", ""},
	{"服务器的指纹", ""},
	{"从 Deck 里移除了", ""},
	{"服务器上没有", "上面没有 deck，也没有自带适合它的。先自己编译一个放到 ~/.local/bin/deck。"},
	{"o such file or directory", ""}, // 指定的 deck 不在
	{"command not found", ""},
	{"executable file not found", ""}, // 这台电脑上没有 ssh
	{"bad configuration options", ""},
}

// hopeless 看是不是再试也没用。只看最后一行，前面可能是无关的警告。
func hopeless(reason string) bool { return explain(reason) != "" }

func explain(reason string) string {
	why := lastLine(reason)
	for _, h := range hopelessSigns {
		if !strings.Contains(why, h.sign) {
			continue
		}
		if h.text == "" {
			return why
		}
		return h.text
	}
	return ""
}
