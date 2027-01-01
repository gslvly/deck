package main

import (
	"slices"
	"sync"

	"deckweb/shell/prefs"
)

// Fleet 是窗口里的机器，本机永远排第一。有哪些服务器、在看哪台、折叠着哪些，都记在窗口的设置里。
type Fleet struct {
	settings *prefs.Settings
	Make     func(id string) *Machine // 造一台服务器的

	turn  sync.Mutex // 连进来、去掉一件一件做
	mu    sync.Mutex
	list  []*Machine
	slots map[string]slot
}

func NewFleet(settings *prefs.Settings) *Fleet {
	return &Fleet{settings: settings, slots: map[string]slot{"": 0}}
}

// Slot 是 id 的会话编号从哪开始。去掉再连进来还是同一个。
func (f *Fleet) Slot(id string) slot {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.slots[id]
	if !ok {
		n = slot(len(f.slots))
		f.slots[id] = n
	}
	return n
}

func (f *Fleet) List() []*Machine {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.list)
}

func (f *Fleet) Find(id string) *Machine {
	for _, m := range f.List() {
		if m.link.ID == id {
			return m
		}
	}
	return nil
}

// Whose 找出 sid 是哪台的，以及它在那头的编号。那台已经去掉了就是 nil。
func (f *Fleet) Whose(sid int) (*Machine, int) {
	slot, raw := splitSid(sid)
	for _, m := range f.List() {
		if m.slot == slot {
			return m, raw
		}
	}
	return nil, raw
}

// SetHere 放上本机。
func (f *Fleet) SetHere(m *Machine) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.list = append([]*Machine{m}, f.list...)
}

// Join 把 id 连进来，排在最后。已经在了就返回它，fresh 是假。
func (f *Fleet) Join(id string) (m *Machine, fresh bool) {
	f.turn.Lock()
	defer f.turn.Unlock()
	if m := f.Find(id); m != nil {
		return m, false
	}
	m = f.Make(id)
	f.mu.Lock()
	f.list = append(f.list, m)
	f.mu.Unlock()
	f.remember(func(*prefs.Data) {})
	return m, true
}

// Restore 放上上次在窗口里的那些，返回它们。都先不连，等用户自己点；所以从本机看起。
func (f *Fleet) Restore() []*Machine {
	f.turn.Lock()
	defer f.turn.Unlock()
	for _, id := range f.settings.Get().Joined {
		if f.Find(id) == nil {
			m := f.Make(id)
			m.link.Pause()
			f.mu.Lock()
			f.list = append(f.list, m)
			f.mu.Unlock()
		}
	}
	f.SetCurrent("")
	return slices.DeleteFunc(f.List(), func(m *Machine) bool { return m.link.ID == "" })
}

// Leave 断开 id，从窗口里去掉。本机不能去掉。
func (f *Fleet) Leave(id string) bool {
	f.turn.Lock()
	defer f.turn.Unlock()
	return f.leave(id)
}

func (f *Fleet) leave(id string) bool {
	m := f.Find(id)
	if id == "" || m == nil {
		return false
	}
	m.Close()
	f.mu.Lock()
	f.list = slices.DeleteFunc(slices.Clone(f.list), func(x *Machine) bool { return x == m })
	f.mu.Unlock()
	f.remember(func(s *prefs.Data) {
		if s.Machine == id {
			s.Machine = ""
		}
	})
	return true
}

// Replace 是 old 的地址改成了 id：换一台新的，留在原来的位置。old 没连着就当是新连进来的。
func (f *Fleet) Replace(old, id string) (m *Machine, fresh bool) {
	f.turn.Lock()
	was := f.Find(old)
	if was == nil || old == "" {
		f.turn.Unlock()
		return f.Join(id)
	}
	defer f.turn.Unlock()
	current := f.Current() == old
	defer func() {
		if current {
			f.SetCurrent(id)
		}
	}()
	if m = f.Find(id); m != nil { // 改成了和另一台一样的
		f.leave(old)
		return m, false
	}
	m = f.Make(id)
	was.Close()
	f.mu.Lock()
	f.list = slices.Clone(f.list)
	f.list[slices.Index(f.list, was)] = m
	f.mu.Unlock()
	f.remember(func(s *prefs.Data) {
		if slices.Contains(s.Folded, old) {
			s.Folded = append(slices.DeleteFunc(slices.Clone(s.Folded), func(x string) bool { return x == old || x == id }), id)
		}
	})
	return m, true
}

// remember 记下现在有哪些，顺便做 also。
func (f *Fleet) remember(also func(*prefs.Data)) {
	joined := []string{}
	for _, m := range f.List() {
		if m.link.ID != "" {
			joined = append(joined, m.link.ID)
		}
	}
	f.settings.Change(func(s *prefs.Data) {
		s.Joined = joined
		also(s)
	})
}

// Current 是正在看哪台；记着的那台不在了就是本机。
func (f *Fleet) Current() string {
	id := f.settings.Get().Machine
	if f.Find(id) == nil {
		return ""
	}
	return id
}

func (f *Fleet) SetCurrent(id string) {
	if f.settings.Get().Machine != id && f.Find(id) != nil {
		f.settings.Change(func(s *prefs.Data) { s.Machine = id })
	}
}

func (f *Fleet) Folded(id string) bool { return slices.Contains(f.settings.Get().Folded, id) }

func (f *Fleet) Fold(id string, on bool) {
	if f.Folded(id) == on {
		return
	}
	f.settings.Change(func(s *prefs.Data) {
		s.Folded = slices.DeleteFunc(slices.Clone(s.Folded), func(x string) bool { return x == id })
		if on {
			s.Folded = append(s.Folded, id)
		}
	})
}
