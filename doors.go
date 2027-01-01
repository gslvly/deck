package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
)

// 自己在重连的，先等这么久再问用户：断一下马上就好的不用打扰他。
const doorPatience = 15 * time.Second

// Doors 是秘书要用没连着的服务器时，弹卡片请用户连。只有用户能点连接，点了才去连；这里自己从不连。
type Doors struct {
	fleet    *Fleet
	onChange func()
	onAsk    func() // 有新的卡片，提醒一下
	patience time.Duration

	mu   sync.Mutex
	n    int
	list []*door
}

// door 是一台在等用户连的服务器，几件事一起等的合成一张卡片。
type door struct {
	n       int
	at      string
	what    []string // 要在那台上干什么
	since   time.Time
	pressed bool          // 用户点过连接
	refused bool          // 用户点了不连
	settled chan struct{} // 连上了，或者不连了
}

type doorState struct {
	N    int      `json:"n"`
	At   string   `json:"at"`
	What []string `json:"what"`
	Text string   `json:"text,omitempty"` // 点过以后没连上，为什么
}

// Reach 等到 m 连上。用户不连，或者把它移出了侧栏，就报错。what 是要在上面干什么，写在卡片上。
func (d *Doors) Reach(ctx context.Context, m *Machine, what string) error {
	at := m.link.ID
	d.mu.Lock()
	i := slices.IndexFunc(d.list, func(x *door) bool { return x.at == at })
	fresh := i < 0
	if fresh {
		d.n++
		i = len(d.list)
		d.list = append(d.list, &door{n: d.n, at: at, since: time.Now(), settled: make(chan struct{})})
		time.AfterFunc(d.wait()+50*time.Millisecond, d.onChange)
	}
	x := d.list[i]
	x.what = append(x.what, what)
	d.mu.Unlock()
	d.onChange()
	if state, _ := m.link.Status(); fresh && state != stateJoining && state != stateOn {
		d.onAsk()
	}
	switch { // 登记以后再看一眼，正好连上、去掉了的话没人会来叫
	case m.online():
		d.Opened(at)
	case d.fleet.Find(at) != m:
		d.settle(at, true)
	}
	select {
	case <-x.settled:
	case <-ctx.Done():
		d.mu.Lock()
		if j := slices.Index(x.what, what); j >= 0 {
			x.what = slices.Delete(slices.Clone(x.what), j, j+1)
		}
		if len(x.what) == 0 {
			d.list = slices.DeleteFunc(d.list, func(y *door) bool { return x == y })
		}
		d.mu.Unlock()
		d.onChange()
		return ctx.Err()
	}
	if x.refused {
		return errors.New("用户没有连接 " + m.About().Label)
	}
	return nil
}

func (d *Doors) wait() time.Duration {
	if d.patience != 0 {
		return d.patience
	}
	return doorPatience
}

// Opened 是 at 连上了。
func (d *Doors) Opened(at string) { d.settle(at, false) }

func (d *Doors) settle(at string, refused bool) {
	d.mu.Lock()
	for _, x := range d.list {
		if x.at == at {
			x.refused = refused
			close(x.settled)
		}
	}
	d.list = slices.DeleteFunc(d.list, func(x *door) bool { return x.at == at })
	d.mu.Unlock()
	d.onChange()
}

// Answer 是用户在卡片上点了连接，或者不连。
func (d *Doors) Answer(n int, yes bool) {
	d.mu.Lock()
	i := slices.IndexFunc(d.list, func(x *door) bool { return x.n == n })
	if i < 0 {
		d.mu.Unlock()
		return
	}
	x := d.list[i]
	x.since, x.pressed = time.Now(), true
	d.mu.Unlock()
	if !yes {
		d.settle(x.at, true)
		return
	}
	time.AfterFunc(d.wait()+50*time.Millisecond, d.onChange)
	if m := d.fleet.Find(x.at); m != nil {
		m.link.Retry()
	}
	d.onChange()
}

// State 是现在该弹的卡片。正在连的先不弹，连太久了、连不上的再弹出来说。
func (d *Doors) State() []doorState {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := []doorState{}
	for _, x := range d.list {
		m := d.fleet.Find(x.at)
		if m == nil {
			continue
		}
		state, text := m.link.Status()
		if state == stateOn || state == stateJoining && time.Since(x.since) < d.wait() {
			continue
		}
		s := doorState{N: x.n, At: x.at, What: slices.Clone(x.what)}
		if x.pressed || state == stateOff || state == stateJoining {
			s.Text = strings.TrimSpace(text)
			if m.link.Outdated() { // 卡片上只能连，升级要去主窗口点
				s.Text += "请到 Deck 主窗口里点「升级」。"
			}
		}
		out = append(out, s)
	}
	return out
}
