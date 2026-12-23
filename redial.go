package main

import (
	"sync"
	"time"
)

const redialMax = 30 * time.Second

// Redial 在连接断开后自动重连，一次比一次等得久，连上了从头算。
type Redial struct {
	dial func()

	mu    sync.Mutex
	wait  time.Duration
	timer *time.Timer
}

// Later 过一会儿再连。
func (r *Redial) Later() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.wait = min(max(2*r.wait, time.Second), redialMax)
	r.stop()
	r.timer = time.AfterFunc(r.wait, r.dial)
}

// Reset 不再等了：连上了，或者用户自己点了重新连接。
func (r *Redial) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stop()
	r.wait = 0
}

func (r *Redial) stop() {
	if r.timer != nil {
		r.timer.Stop()
	}
}
