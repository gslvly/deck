package main

import (
	"crypto/rand"
	"sync"
	"time"
)

const mailRetry = time.Second

// Mail 把用户在卡片上写的话交给秘书或工人。它不在等输入时先留着，停下来再给：
// 能不能打字由 bridge 那头把关（wsl/crew.go 的 Tell），这里不自己往终端里写。
type Mail struct {
	tell func(sid int, key, text string, done func(error)) // 同一个 key 只会打一次字
	held func(sid int, text string)                        // 一时交不过去，要用户先收拾一下输入框
	sent func(sid int)                                     // 留过的那句交过去了
	lost func(sid int, text string, err error)             // 交不过去了

	mu    sync.Mutex
	boxes map[int]*mailbox
}

// letter 是一句话。key 从头到尾不变，断线后再交一遍，那头认得出。
type letter struct{ key, text string }

type mailbox struct {
	list    []letter
	sending bool
	warned  bool
}

// Post 交一句话，按写的先后给。
func (m *Mail) Post(sid int, text string) {
	m.mu.Lock()
	if m.boxes == nil {
		m.boxes = map[int]*mailbox{}
	}
	if m.boxes[sid] == nil {
		m.boxes[sid] = &mailbox{}
	}
	m.boxes[sid].list = append(m.boxes[sid].list, letter{rand.Text(), text})
	m.mu.Unlock()
	m.Try(sid)
}

// Try 看看现在能不能交。它有新动静时叫一次。
func (m *Mail) Try(sid int) {
	m.mu.Lock()
	box := m.boxes[sid]
	if box == nil || box.sending {
		m.mu.Unlock()
		return
	}
	box.sending = true
	next := box.list[0]
	m.mu.Unlock()
	m.tell(sid, next.key, next.text, func(err error) { m.told(sid, box, next.text, err) })
}

func (m *Mail) told(sid int, box *mailbox, text string, err error) {
	m.mu.Lock()
	if m.boxes[sid] != box { // 终端没了，Drop 已经都退回去了
		m.mu.Unlock()
		return
	}
	box.sending = false
	switch err {
	case errBridgeDown: // 不知道送到没有。留着，连回来再说；回不来的由 Drop 退回去
		m.mu.Unlock()
		return
	case errBusy, errAsking, refusals["starting"], refusals["draft"]:
		warn := err == refusals["draft"] && !box.warned
		box.warned = box.warned || warn
		m.mu.Unlock()
		if warn {
			m.held(sid, text)
		}
		time.AfterFunc(mailRetry, func() { m.Try(sid) })
		return
	}
	box.list = box.list[1:]
	warned, more := box.warned, len(box.list) > 0
	box.warned = false
	if !more {
		delete(m.boxes, sid)
	}
	m.mu.Unlock()
	if err != nil {
		m.lost(sid, text, err)
	} else if warned {
		m.sent(sid)
	}
	if more {
		m.Try(sid)
	}
}

// Drop 是终端没了，没交过去的退回去。
func (m *Mail) Drop(sid int) {
	m.mu.Lock()
	box := m.boxes[sid]
	delete(m.boxes, sid)
	m.mu.Unlock()
	if box != nil {
		for _, x := range box.list {
			m.lost(sid, x.text, refusals["gone"])
		}
	}
}

// DropAll 是这台的终端都没了。
func (m *Mail) DropAll() { m.Back(func(int) bool { return false }) }

// Back 是连回来了：终端还在的接着交，不在的退回去。
func (m *Mail) Back(alive func(sid int) bool) {
	m.mu.Lock()
	var sids []int
	for sid := range m.boxes {
		sids = append(sids, sid)
	}
	m.mu.Unlock()
	for _, sid := range sids {
		if alive(sid) {
			m.Try(sid)
		} else {
			m.Drop(sid)
		}
	}
}

// Waiting 是 sid 还有几句没交过去。
func (m *Mail) Waiting(sid int) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if box := m.boxes[sid]; box != nil {
		return len(box.list)
	}
	return 0
}
