package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
)

const (
	kindApproval = "approval"
	kindDone     = "done"
)

// Alert 是会话在等用户处理的一件事：待审批，或者已完成。
// 待审批的 Message 是一句话说明，Detail 是要执行的内容（见 wsl/ask.go）；没有 Detail 就是不知道在批什么。
type Alert struct {
	Kind    string `json:"kind"`
	Title   string `json:"title,omitempty"`
	Message string `json:"message,omitempty"`
	Subtype string `json:"subtype,omitempty"`
	Tool    string `json:"tool,omitempty"`
	Detail  string `json:"detail,omitempty"`
	Dir     string `json:"dir,omitempty"` // 信任卡片问的是哪个文件夹

	several []string // 几件事一起在等时，各是什么
}

// subtypeTrust 是信任卡片：只能在卡片上点，在终端里打字、正看着它，都不算处理过。
const subtypeTrust = "trust"

// join 把同时在等的两次审批并成一条。几个子代理会一起来问，终端里却一次只问一条，
// 点「允许」批的可能不是看到的那条，所以只列出来，去终端里逐个批。
func (a Alert) join(next Alert) Alert {
	if a.several == nil {
		a.several = []string{a.gist()}
	}
	all := append(slices.Clone(a.several), next.gist())
	return Alert{
		Kind: kindApproval, Subtype: subtypeQuestion, Tool: next.Tool,
		Message: fmt.Sprintf("有 %d 件事一起在等你", len(all)), Detail: strings.Join(all, "\n"), several: all,
	}
}

// gist 是一行说完的内容。
func (a Alert) gist() string {
	if first, _, _ := strings.Cut(a.Detail, "\n"); a.Message == "" {
		return first
	}
	return a.Message
}

// Session 是一个终端。Card 表示要不要弹卡片：正在看着它，或者已经收起，就不弹。
type Session struct {
	Sid   int    `json:"sid"`
	Ws    string `json:"ws"`             // 属于哪个工作台；在终端里 cd 到别处也不变
	Role  string `json:"role,omitempty"` // 秘书、工人，见 crew.go；普通的是空
	Cwd   string `json:"cwd"`
	Fg    string `json:"fg"`
	Title string `json:"title"`
	Busy  bool   `json:"busy"`  // 前台开着程序，不一定在干活
	Agent bool   `json:"agent"` // 前台开着智能体
	Run   bool   `json:"run"`   // 真的在运行，见 running.go
	Quiet bool   `json:"quiet"` // 有一阵没动静了，见 activity.go
	Alert *Alert `json:"alert,omitempty"`
	Card  bool   `json:"card"`

	dismissed bool
	activity
	reported
}

// SessionInfo 是 bridge 对 info 的回应。
type SessionInfo struct {
	Sid   int    `json:"sid"`
	Alive bool   `json:"alive"`
	Cwd   string `json:"cwd"`
	Fg    string `json:"fg"`
	Busy  bool   `json:"busy"`
	Title string `json:"title"`
	reported
}

// Sessions 记着所有会话和它们的提醒。主窗口藏起来时页面会被系统降速，所以这些由外壳来记，
// 主窗口和右下角入口都只是照着显示。有变化时调 onChange（不带锁）。
type Sessions struct {
	onChange func()

	mu      sync.Mutex
	list    []*Session
	active  int
	focused bool
}

func (s *Sessions) Add(sid int, ws, cwd string) { s.AddCrew(sid, ws, cwd, "") }

func (s *Sessions) AddCrew(sid int, ws, cwd, role string) {
	s.change(func() bool {
		s.list = append(s.list, &Session{Sid: sid, Ws: ws, Cwd: cwd, Role: role})
		return true
	})
}

func (s *Sessions) Remove(sid int) {
	s.change(func() bool {
		n := len(s.list)
		s.list = slices.DeleteFunc(s.list, func(x *Session) bool { return x.Sid == sid })
		return len(s.list) != n
	})
}

func (s *Sessions) Reset() {
	s.change(func() bool { s.list = nil; return true })
}

// Keep 换成那头还在的这些终端，原来就有的保留状态和提醒。
func (s *Sessions) Keep(list []kept) {
	s.change(func() bool {
		next := make([]*Session, len(list))
		for i, k := range list {
			if next[i] = s.find(k.Sid); next[i] == nil {
				next[i] = &Session{Sid: k.Sid, Ws: k.Ws, Cwd: k.Cwd, Role: k.Role}
			}
		}
		s.list = next
		return true
	})
}

// SetView 记下主窗口正显示哪个会话、是不是在前台。看到了「已完成」就算处理过。
func (s *Sessions) SetView(active int, focused bool) {
	s.change(func() bool {
		if s.active == active && s.focused == focused {
			return false
		}
		s.active, s.focused = active, focused
		if x := s.find(active); x != nil && focused && x.Alert != nil && x.Alert.Kind == kindDone {
			x.Alert = nil
		}
		return true
	})
}

// Blur 记下主窗口不在前台了。
func (s *Sessions) Blur() {
	s.change(func() bool {
		was := s.focused
		s.focused = false
		return was
	})
}

func (s *Sessions) Update(infos []SessionInfo) {
	s.change(func() bool {
		changed := false
		for _, i := range infos {
			x := s.find(i.Sid)
			if x == nil || !i.Alive {
				continue
			}
			next := *x
			next.Fg, next.Busy, next.Title = i.Fg, i.Busy, cleanTitle(i.Title)
			next.Agent = i.Busy && isAgent(i.Fg)
			next.reported = i.reported
			next.Quiet = x.calm()
			if i.Cwd != "" {
				next.Cwd = i.Cwd
			}
			if next != *x {
				*x, changed = next, true
			}
		}
		return changed
	})
}

// Signal 收到一条提醒，返回用户是不是还没看到。
func (s *Sessions) Signal(sid int, a Alert) (unseen bool) {
	s.change(func() bool {
		x := s.find(sid)
		if x == nil {
			return false
		}
		seen := s.focused && s.active == sid
		unseen = !seen
		if seen && a.Kind == kindDone {
			x.Alert = nil
			return true
		}
		switch old := x.Alert; {
		case old == nil || old.Kind != a.Kind:
			x.dismissed = false
		case a.Tool != "" && old.Tool != "":
			a, x.dismissed = old.join(a), false
		case a.Tool != "":
			x.dismissed = false
		case old.Tool != "": // 同一次审批过几秒会补来一条笼统的通知，前一条说得更清楚
			return false
		}
		x.Alert = &a
		x.stir()
		return true
	})
	return unseen
}

// Take 取走提醒：卡片上点了操作，或者用户已经在终端里处理。没有提醒时返回 nil。
func (s *Sessions) Take(sid int) (a *Alert) {
	s.change(func() bool {
		if x := s.find(sid); x != nil {
			a, x.Alert = x.Alert, nil
		}
		return a != nil
	})
	return a
}

// Seen 是用户在终端里打字了，提醒就算处理过。
func (s *Sessions) Seen(sid int) {
	s.change(func() bool {
		x := s.find(sid)
		if x == nil || x.Alert == nil || x.Alert.Subtype == subtypeTrust {
			return false
		}
		x.Alert = nil
		return true
	})
}

// Alerted 报告 sid 有没有还没处理的提醒。
func (s *Sessions) Alerted(sid int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	x := s.find(sid)
	return x != nil && x.Alert != nil
}

// Has 报告有没有 sid。
func (s *Sessions) Has(sid int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.find(sid) != nil
}

// Role 是 sid 的角色，普通终端是空的。
func (s *Sessions) Role(sid int) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if x := s.find(sid); x != nil {
		return x.Role
	}
	return ""
}

// Resolve 去掉待审批：等用户决定的事已经有结果了。「已完成」不动。
func (s *Sessions) Resolve(sid int) {
	s.change(func() bool {
		x := s.find(sid)
		if x == nil || x.Alert == nil || x.Alert.Kind != kindApproval {
			return false
		}
		x.Alert = nil
		return true
	})
}

// Dismiss 只收起卡片，状态点还留着。
func (s *Sessions) Dismiss(sid int) {
	s.change(func() bool {
		x := s.find(sid)
		if x == nil || x.Alert == nil || x.Alert.Subtype == subtypeTrust {
			return false
		}
		x.dismissed = true
		return true
	})
}

func (s *Sessions) List() []Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Session, len(s.list))
	for i, x := range s.list {
		out[i] = *x
		out[i].Run, out[i].Empty = x.running(), x.vacant()
		out[i].Card = x.Alert != nil && (x.Alert.Subtype == subtypeTrust || !x.dismissed && !(s.focused && s.active == x.Sid))
	}
	return out
}

func (s *Sessions) change(fn func() bool) {
	s.mu.Lock()
	changed := fn()
	s.mu.Unlock()
	if changed {
		s.onChange()
	}
}

func (s *Sessions) find(sid int) *Session {
	for _, x := range s.list {
		if x.Sid == sid {
			return x
		}
	}
	return nil
}

// Claude Code 的标题开头有 ✳ 或者转圈符号
var titlePrefix = regexp.MustCompile(`^[✳✻✽·\x{2800}-\x{28ff}\s]+`)

func cleanTitle(t string) string { return titlePrefix.ReplaceAllString(t, "") }
