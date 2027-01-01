package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"deckweb/shell/prefs"
)

// Secretary 是秘书：一个用 deck task 派活的 claude，跑在本机。用户点开才起，关了再开接着聊。
type Secretary struct {
	settings *prefs.Settings
	tasks    *Tasks
	errands  *Errands
	here     func() *Machine
	onChange func()

	mu      sync.Mutex
	sid     int // 没开着就是 0
	opening bool
	resumed bool   // 这次是接着聊的，还没起来
	last    int    // 最近一个的编号，关了也留着
	turn    int    // 说完过几轮
	state   string // 见 crewEvent
	why     string // 上次为什么没起来、退出了
	size    [2]int
	unsent  []string                   // 用户在卡片上回复它，还没交过去它就关了
	waiting map[int]context.CancelFunc // 正在办的 deck task
}

type secretaryState struct {
	On  bool   `json:"on"`
	Why string `json:"why"`
}

func (s *Secretary) State() secretaryState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return secretaryState{s.sid != 0 || s.opening, s.why}
}

// Open 打开秘书，已经开着就什么也不做。fresh 是不接着原来的聊，开新对话。done 收到的是给页面的会话编号。
func (s *Secretary) Open(cols, rows int, fresh bool, done func(sid int, err error)) {
	here := s.here()
	s.mu.Lock()
	old := s.sid
	switch {
	case here == nil || !here.connected():
		s.mu.Unlock()
		done(0, errBridgeDown)
		return
	case s.opening:
		s.mu.Unlock()
		done(0, errors.New("正在打开"))
		return
	case old != 0 && !fresh:
		s.mu.Unlock()
		done(here.slot.out(old), nil)
		return
	}
	s.opening, s.why, s.size = true, "", [2]int{cols, rows}
	s.mu.Unlock()
	if fresh {
		if old != 0 {
			here.Fire(old, "") // 会走到 Ended
		}
		s.settings.Change(func(d *prefs.Data) { d.Secretary = "" })
	}
	s.start(here, done)
}

func (s *Secretary) start(here *Machine, done func(sid int, err error)) {
	s.mu.Lock()
	h := hiring{Role: roleSecretary, Ws: secretaryWs, Resume: s.settings.Get().Secretary, Cols: s.size[0], Rows: s.size[1]}
	s.mu.Unlock()
	h.Text = s.greeting()
	here.Hire(h, func(sid int, err error) {
		s.mu.Lock()
		s.opening, s.sid, s.last, s.turn, s.state, s.resumed = false, sid, sid, 0, "", h.Resume != ""
		if err != nil {
			s.why = err.Error()
		}
		s.mu.Unlock()
		s.onChange()
		done(here.slot.out(sid), err)
	})
}

// greeting 是打开时先交给它的话：错过的事，和用户没交过去的回复。
func (s *Secretary) greeting() string {
	s.mu.Lock()
	unsent := s.unsent
	s.unsent = nil
	s.mu.Unlock()
	parts := unsent
	if text := s.tasks.missed(); text != "" {
		parts = append(parts, text)
	}
	return strings.Join(parts, "\n\n")
}

// Unsent 留下没交过去的回复，下次打开时先给它。返回 sid 是不是秘书。
func (s *Secretary) Unsent(sid int, text string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sid != s.last {
		return false
	}
	s.unsent = append(s.unsent, text)
	return true
}

// On 报告秘书开着没有。
func (s *Secretary) On() bool { return s.State().On }

// is 看 sid 是不是秘书。
func (s *Secretary) is(sid int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return sid != 0 && s.sid == sid
}

// News 是秘书的近况，mine 是 e 是不是它的。说完一轮就提醒用户：汇报、提问都在里面。
func (s *Secretary) News(e crewEvent) (a *Alert, mine bool) {
	s.mu.Lock()
	if s.sid == 0 || e.Sid != s.sid {
		s.mu.Unlock()
		return nil, false
	}
	started := e.State == taskWorking && s.state != taskWorking
	stopped := e.Turn != s.turn
	s.state = e.State
	s.turn = e.Turn
	if e.State != taskStarting && e.State != taskTrust && e.State != taskStuck {
		s.resumed = false
	}
	s.mu.Unlock()
	if e.Session != "" && e.Session != s.settings.Get().Secretary { // 在里面 /clear 也会换
		s.settings.Change(func(d *prefs.Data) { d.Secretary = e.Session })
	}
	if started {
		s.tasks.Reading()
	}
	if stopped && e.End == endDone {
		s.tasks.Confirm(true)
	}
	if stopped {
		a = spoken(e)
	}
	return a, true
}

const spokenRunes = 1500

// spoken 是说完一轮的提醒，被用户打断的不用说。
func spoken(e crewEvent) *Alert {
	text := strings.TrimSpace(e.Answer)
	switch e.End {
	case endCut:
		return nil
	case endFailed:
		text = strings.TrimSpace("出错停下了\n" + text)
	}
	if r := []rune(text); len(r) > spokenRunes {
		text = string(r[:spokenRunes]) + "…"
	}
	return &Alert{Kind: kindDone, Message: text}
}

// Ended 是有个终端结束了，返回是不是秘书的。工人不受影响，结果先存着。
func (s *Secretary) Ended(sid int, why string) bool {
	s.mu.Lock()
	if s.sid == 0 || sid != s.sid {
		s.mu.Unlock()
		return false
	}
	lost := s.resumed && strings.Contains(why, "No conversation found") // 原来的对话被清掉了，只能重新开始
	s.sid, s.resumed, s.why = 0, false, ""
	if _, said, ok := strings.Cut(why, "："); ok {
		s.why = said
	}
	for _, cancel := range s.waiting {
		cancel()
	}
	s.waiting = nil
	s.mu.Unlock()
	s.tasks.Confirm(false)
	if lost {
		s.settings.Change(func(d *prefs.Data) { d.Secretary = "" })
		s.mu.Lock()
		s.opening, s.why = true, ""
		s.mu.Unlock()
		s.start(s.here(), func(int, error) {})
	}
	s.onChange()
	return true
}

// Errand 办秘书的一条 deck task，办完回话。
func (s *Secretary) Errand(n, sid int, args []string, text string) {
	here := s.here()
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	mine := s.sid != 0 && sid == s.sid
	if mine {
		if s.waiting == nil {
			s.waiting = map[int]context.CancelFunc{}
		}
		s.waiting[n] = cancel
	}
	s.mu.Unlock()
	reply := func(text string, fail bool) {
		here.bridge.Send(mustJSON(map[string]any{"m": "task-reply", "n": n, "text": text, "fail": fail}))
	}
	if !mine {
		cancel()
		reply("只有 Deck 里的秘书能用 deck task", true)
		return
	}
	go func() {
		defer cancel()
		defer s.ErrandGone(n)
		said, shown, err := s.errands.Do(ctx, args, text)
		switch {
		case ctx.Err() != nil: // 没人在等了，结果留着以后补报
		case err != nil:
			reply(err.Error(), true)
		default:
			reply(said, false)
		}
		if ctx.Err() == nil && shown != 0 {
			s.tasks.Hand(shown, len(args) > 0 && (args[0] == "read" || args[0] == "stop"))
		}
	}()
}

func (s *Secretary) ErrandGone(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cancel := s.waiting[n]; cancel != nil {
		cancel()
		delete(s.waiting, n)
	}
}

// missed 是秘书刚打开时要先告诉它的：错过的结果、断了的、还在干的。没有就是空的。
func (b *Tasks) missed() string {
	var lines []string
	b.change(func() {
		for _, t := range b.list {
			name := t.name()
			if t.At != "" { // 这些话会当成用户说的交给它，服务器报来的不能带进去
				name = fmt.Sprintf("任务 %d「%s」（在 %s 上）", t.ID, t.Title, t.Where)
			}
			switch {
			case t.Seen < t.News && (t.State == taskBroken || t.State == taskDropped):
				if t.At != "" {
					lines = append(lines, fmt.Sprintf("- %s没做成，原因看 deck task read %d", name, t.ID))
					continue
				}
				lines = append(lines, "- "+name+stateText(*t))
				t.handed = t.News
			case t.Seen < t.News:
				lines = append(lines, fmt.Sprintf("- %s停下来了，结果你还没看过：deck task read %d", name, t.ID))
			case t.Mine || t.Next != "":
				lines = append(lines, fmt.Sprintf("- %s%s，接着等它：deck task wait %d", name, stateText(b.view(t)), t.ID))
			}
		}
	})
	if lines == nil {
		return ""
	}
	return "（Deck）你不在的时候，有这些事：\n" + strings.Join(lines, "\n") + "\n先看完结果，再告诉用户。中断的不要自己重开，先问用户。"
}

// crewAt 是 at 那台上能干活的，不在、没连着就是 nil。
func (h *Hub) crewAt(at string) Crew {
	if m := h.fleet.Find(at); m != nil && m.online() {
		return m
	}
	return nil
}

// crewWatch 把一台机器上秘书和工人的事分给对的人。
func (h *Hub) crewWatch(at string) CrewWatch {
	w := CrewWatch{
		News: func(e crewEvent) *Alert {
			if at == "" {
				if a, mine := h.secretary.News(e); mine {
					return a
				}
			}
			stopped, report := h.tasks.News(at, e)
			if !stopped || report && h.secretary.On() { // 由秘书汇报，不用提醒两次
				return nil
			}
			return spoken(e)
		},
		Refused: func(sid int) {
			if at != "" || !h.secretary.is(sid) {
				h.tasks.Refused(at, sid)
			}
		},
		Unsent: func(sid int, text string, err error) {
			if at != "" || !h.secretary.Unsent(sid, text) {
				h.Tell("你的回复没交过去", err.Error()+"。你写的是：\n"+text)
			}
		},
		Ended: func(sid int, why string) {
			if at != "" || !h.secretary.Ended(sid, why) {
				h.tasks.Ended(at, sid, why)
			}
		},
		Lost: func(why string) {
			if at == "" {
				h.secretary.Lost()
			}
			h.tasks.Lost(at, why)
		},
		Back: func(back homecoming) map[int]*Alert {
			h.doors.Opened(at)
			alerts := map[int]*Alert{}
			for _, s := range h.tasks.Back(at, back) {
				if a := spoken(s.crewEvent); a != nil && !(s.report && h.secretary.On()) {
					alerts[s.Sid] = a
				}
			}
			return alerts
		},
	}
	if at == "" { // 秘书只在本机
		w.Errand, w.ErrandGone = h.secretary.Errand, h.secretary.ErrandGone
	}
	return w
}

// Lost 是本机的后台断了。
func (s *Secretary) Lost() {
	s.mu.Lock()
	sid := s.sid
	s.mu.Unlock()
	s.Ended(sid, "")
}
