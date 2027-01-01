package main

import "sync"

// Page 是一个页面的连接。页面可能还没连上，或者刷新后重连；没连上时发的东西丢掉，连上后由 hello 补全。
type Page struct {
	mu   sync.Mutex
	conn conn
}

type conn interface{ Send([]byte) error }

func (p *Page) Attach(c conn) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.conn = c
}

func (p *Page) Detach(c conn) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.conn == c {
		p.conn = nil
	}
}

func (p *Page) Send(line []byte) bool {
	p.mu.Lock()
	c := p.conn
	p.mu.Unlock()
	return c != nil && c.Send(line) == nil
}
