package main

import (
	"sync"
	"time"
)

// 连接断在半路时，外壳不知道刚才那句送到没有。它连回来后拿同一个编号再说一遍，这里认得出，不会开两个工人、交两遍话。

// crewVersion 写在 ready 里。以前的 deck 还常驻在服务器上时没有它，外壳就知道派不了活。
const crewVersion = 1

// hireBook 记着哪次 hire 开了哪个终端。
type hireBook struct {
	mu   sync.Mutex
	done map[string]spawnResult
}

func (h *hireBook) Once(key string, open func() (spawnResult, error)) (spawnResult, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r, ok := h.done[key]; ok {
		return r, nil
	}
	r, err := open()
	if err == nil && key != "" {
		if h.done == nil {
			h.done = map[string]spawnResult{}
		}
		h.done[key] = r
	}
	return r, err
}

// toldBook 记着一个工人收过哪些话。
type toldBook struct {
	mu   sync.Mutex // 交话的整个过程都拿着，同一句再来时等前一次有结果
	done map[string]told
}

type told struct {
	turn int
	err  error
}

// TellOnce 同 Tell，同一个 key 只打一次字。turn 是交的时候它停下过几次，外壳靠它知道这句是不是已经有了结果。
func (c *crew) TellOnce(key, text string) (turn int, err error) {
	c.told.mu.Lock()
	defer c.told.mu.Unlock()
	if was, ok := c.told.done[key]; ok {
		return was.turn, was.err
	}
	turn = c.Snapshot().Turn
	err = c.Tell(text)
	if key != "" && (err == nil || err == errCrewUnsure) { // 别的都是没打字
		if c.told.done == nil {
			c.told.done = map[string]told{}
		}
		c.told.done[key] = told{turn, err}
	}
	return turn, err
}

const (
	maxEnded  = 50
	keepEnded = 72 * time.Hour // 一直没人来领，常驻进程不能永远等着
)

// endedWorker 是已经结束的一个工人：最后怎样，说了什么。
type endedWorker struct {
	Key  string    `json:"key"`
	Crew crewEvent `json:"crew"`
	Exit exitEvent `json:"exit"`
}

// endedCrew 留着结束了的工人，等外壳说收到了再丢：断着的时候结束的，结果不能跟着没了。
type endedCrew struct {
	mu   sync.Mutex
	list []endedWorker
}

func (e *endedCrew) Add(w endedWorker) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.list = append(e.list, w)
	e.list = e.list[max(0, len(e.list)-maxEnded):]
}

// Seen 是外壳收到了这几个。
func (e *endedCrew) Seen(sids []int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var left []endedWorker
	for _, w := range e.list {
		seen := false
		for _, sid := range sids {
			seen = seen || sid == w.Exit.Sid
		}
		if !seen {
			left = append(left, w)
		}
	}
	e.list = left
}

func (e *endedCrew) List() []endedWorker {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]endedWorker(nil), e.list...)
}

func (e *endedCrew) Count() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.list)
}

// exited 报告一个终端结束了。
func (b *Bridge) exited(s *ptySession, e exitEvent) {
	if b.cfg.Keep && s.crew != nil {
		b.ended.Add(endedWorker{s.crew.key, s.crew.Snapshot(), e})
		time.AfterFunc(keepEnded, func() { b.ended.Seen([]int{s.sid}); b.nudge() })
	}
	b.events.Send(e)
}
