package main

import (
	"regexp"
	"slices"
	"sync"
)

const (
	kindApproval = "approval"
	kindDone     = "done"
)

// Alert 是会话在等用户处理的一件事：待审批，或者已完成。
type Alert struct {
	Kind    string `json:"kind"`
	Title   string `json:"title,omitempty"`
	Message string `json:"message,omitempty"`
	Subtype string `json:"subtype,omitempty"`
	Tool    string `json:"tool,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// Session 是一个终端。Card 表示要不要弹卡片：正在看着它，或者已经收起，就不弹。
type Session struct {
	Sid   int    `json:"sid"`
	Ws    string `json:"ws"` // 属于哪个工作台；在终端里 cd 到别处也不变
	Cwd   string `json:"cwd"`
	Fg    string `json:"fg"`
	Title string `json:"title"`
	Busy  bool   `json:"busy"`
	Agent bool   `json:"agent"` // 前台正在运行智能体
	Alert *Alert `json:"alert,omitempty"`
	Card  bool   `json:"card"`

	dismissed bool
}

// SessionInfo 是 bridge 对 info 的回应。
type SessionInfo struct {
	Sid   int    `json:"sid"`
	Alive bool   `json:"alive"`
	Cwd   string `json:"cwd"`
	Fg    string `json:"fg"`
	Busy  bool   `json:"busy"`
	Title string `json:"title"`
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

func (s *Sessions) Add(sid int, ws, cwd string) {
	s.change(func() bool {
		s.list = append(s.list, &Session{Sid: sid, Ws: ws, Cwd: cwd})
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
		// 同一次审批会先后来两条（PermissionRequest 和 Notification），后一条没有命令内容：只补充，不重新弹
		if old := x.Alert; old != nil && old.Kind == a.Kind && a.Tool == "" {
			a.Tool, a.Detail = old.Tool, old.Detail
			if a.Message == "" {
				a.Message = old.Message
			}
		} else {
			x.dismissed = false
		}
		x.Alert = &a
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

// Dismiss 只收起卡片，状态点还留着。
func (s *Sessions) Dismiss(sid int) {
	s.change(func() bool {
		x := s.find(sid)
		if x == nil || x.Alert == nil {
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
		out[i].Card = x.Alert != nil && !x.dismissed && !(s.focused && s.active == x.Sid)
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
