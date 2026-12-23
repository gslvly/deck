package main

import (
	"errors"
	"regexp"
	"slices"
	"sync"
)

const maxPending = 20

// pending 是一个会话还没处理的提醒，重连后补给客户端。
type pending struct {
	mu   sync.Mutex
	list []signalEvent
}

// Add 记下一条。几件事可以一起等审批；别的情况只有最新的有用。
func (p *pending) Add(e signalEvent) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.list) > 0 && (e.Kind != "approval" || p.list[0].Kind != e.Kind) {
		p.list = nil
	}
	p.list = append(p.list, e)
	p.list = p.list[max(0, len(p.list)-maxPending):]
}

// Resolve 去掉待审批的：已经有结果了。
func (p *pending) Resolve() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.list = slices.DeleteFunc(p.list, func(e signalEvent) bool { return e.Kind == "approval" })
}

func (p *pending) Clear() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.list = nil
}

func (p *pending) List() []signalEvent {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]signalEvent{}, p.list...)
}

// 终端自己发的应答，和界面里 onInput 用的规则一样
var autoReply = regexp.MustCompile(`^\x1b[\[\]P]`)

// byUser 报告写进终端的是不是用户的操作。
func byUser(data string) bool { return data != "" && !autoReply.MatchString(data) }

// outlet 是事件的出口，通到现在连着的客户端；没人连着就丢掉，要紧的由会话自己留着。
type outlet struct {
	mu sync.Mutex
	to *Sender
	n  int64 // 发到第几条提醒了
}

func (o *outlet) Send(v any) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.to != nil {
		_ = o.to.Send(v)
	}
}

// signal 发一条提醒。常驻时编上号并留着；和换客户端用同一把锁，不会两头都落下。
func (b *Bridge) signal(s *ptySession, e signalEvent) {
	o := &b.events
	o.mu.Lock()
	defer o.mu.Unlock()
	if b.cfg.Keep {
		o.n++
		e.N = o.n
		s.alerts.Add(e)
	}
	if o.to != nil {
		_ = o.to.Send(e)
	}
}

// resolve 说一声：等用户决定的事已经有结果了。
func (b *Bridge) resolve(sid int) {
	o := &b.events
	o.mu.Lock()
	defer o.mu.Unlock()
	if s := b.ptys.Get(sid); s != nil {
		s.alerts.Resolve()
	}
	if o.to != nil {
		_ = o.to.Send(sidEvent{Type: "resolved", Sid: sid})
	}
}

// openInDeck 让连着的 Deck 打开一个文件夹。
func (b *Bridge) openInDeck(path string) error {
	o := &b.events
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.to == nil || o.to.Send(openEvent{Type: "open", Path: path}) != nil {
		return errors.New("Deck 没有连着")
	}
	return nil
}
