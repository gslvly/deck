package main

import (
	"context"
	"errors"
	"strings"
	"sync"

	"deckweb/shell/cargo"
)

// sshSite 在另一台机器上，两边的文件互相看不到，要传过去。
// 那头的路径放进剪贴板前写成 ssh://主机/路径，和这台电脑上的分得开。
type sshSite struct {
	host   string
	upload func(files []string) ([]string, error)
}

func (s sshSite) mark() string { return "ssh://" + strings.TrimPrefix(s.host, "ssh://") }

func (s sshSite) ToDesktop(p string) (string, error) { return s.mark() + p, nil }

func (sshSite) Modes(string) bool { return true }

func (s sshSite) FromDesktop(files []string) ([]string, error) {
	there := make([]string, len(files))
	for i, f := range files {
		p, ok := strings.CutPrefix(f, s.mark()+"/")
		if !ok {
			return s.upload(files)
		}
		there[i] = "/" + p
	}
	return there, nil
}

// sshClipboard 复制服务器上的文件时先记下是哪个，在 Deck 里粘贴不用传；同时在后台下载，
// 下载好了再放进系统剪贴板，别的程序、别的机器也能粘贴。
type sshClipboard struct {
	desktop *Clipboard
	site    sshSite
	fetch   func(ctx context.Context, path string) (string, error)
	tell    func(title, text string)

	mu     sync.Mutex
	held   []string
	serial int // 复制时剪贴板的编号，变了就是用户又复制了别的
}

func (c *sshClipboard) SetFiles(paths []string) error {
	ctx, done := c.desktop.Hold(c)
	c.mu.Lock()
	c.held, c.serial = paths, c.desktop.Serial()
	c.mu.Unlock()
	go func() {
		defer done()
		c.bring(ctx, paths)
	}()
	return nil
}

func (c *sshClipboard) bring(ctx context.Context, paths []string) {
	here := make([]string, len(paths))
	var err error
	for i, p := range paths {
		if here[i], err = c.fetch(ctx, strings.TrimPrefix(p, c.site.mark())); err != nil {
			break
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if ctx.Err() != nil || c.desktop.Serial() != c.serial {
		return // 又复制了别的，不能盖掉
	}
	if err == nil {
		err = c.desktop.SetFiles(here)
		c.serial = c.desktop.Serial()
	}
	switch {
	case errors.Is(err, cargo.ErrTooBig):
		c.tell("太大了，没有下载到这台电脑", "超过 500 MB 的只能在 Deck 的目录树里粘贴。")
	case err != nil:
		c.tell("没有下载到这台电脑", "在 Deck 的目录树里粘贴不受影响。"+err.Error())
	}
}

func (c *sshClipboard) Files() ([]string, error) {
	c.mu.Lock()
	held, mine := c.held, c.held != nil && c.desktop.HeldBy(c) && c.desktop.Serial() == c.serial
	c.mu.Unlock()
	if mine {
		return held, nil
	}
	return c.desktop.Files()
}

func (c *sshClipboard) Serial() int { return c.desktop.Serial() }
