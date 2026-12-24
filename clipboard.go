package main

import (
	"context"
	"errors"
	"sync"
)

// Clipboard 是系统剪贴板，几台机器共用。从服务器上复制的要下载一会儿才放得进来，
// 这时到别的机器上粘贴要说一声，不能悄悄粘出以前复制的。
type Clipboard struct {
	FileClipboard

	mu   sync.Mutex
	last *holding
}

// holding 是最近一次从服务器上复制。
type holding struct {
	by     *sshClipboard
	serial int // 复制时系统剪贴板的编号，变了就是用户又在别处复制了
	stop   context.CancelFunc
	busy   bool // 还在下载
}

// Hold 记下 by 刚复制了东西，前一次还没下载完的不要了。下载完调 done。
func (c *Clipboard) Hold(by *sshClipboard) (ctx context.Context, done func()) {
	ctx, cancel := context.WithCancel(context.Background())
	now := &holding{by: by, serial: c.Serial(), stop: cancel, busy: true}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last != nil {
		c.last.stop()
	}
	c.last = now
	return ctx, func() {
		cancel()
		c.mu.Lock()
		defer c.mu.Unlock()
		now.busy = false
	}
}

// HeldBy 看最近一次从服务器上复制的是不是 by。
func (c *Clipboard) HeldBy(by *sshClipboard) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.last != nil && c.last.by == by
}

func (c *Clipboard) Files() ([]string, error) {
	c.mu.Lock()
	busy := c.last != nil && c.last.busy && c.last.serial == c.Serial()
	c.mu.Unlock()
	if busy {
		return nil, errors.New("刚从服务器上复制的还在下载到这台电脑，好了再粘贴")
	}
	return c.FileClipboard.Files()
}
