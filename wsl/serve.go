package main

import (
	"context"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

const (
	writeTimeout = 10 * time.Second // 这么久写不动，就当那头已经断了
	kickTimeout  = time.Second      // 请旧客户端走的话最多写这么久
	firstWithin  = 10 * time.Second // 起来以后这么久没人连，就不等了
)

func newRunID() string {
	return strconv.Itoa(os.Getpid()) + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
}

// runServe 是常驻进程：终端都在这里，客户端断开也不结束。
func runServe(dir, trash string) error {
	f := os.NewFile(3, keepSock)
	ln, err := net.FileListener(f)
	_ = f.Close()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	// 收下但不理。不能用 signal.Ignore：开出来的 shell 会跟着不理，就关不掉了
	signal.Notify(make(chan os.Signal, 1), syscall.SIGHUP)
	b, err := newBridge(bridgeConfig{SocketPath: filepath.Join(dir, signalSock), TrashDir: trash, Keep: true})
	if err != nil {
		return err
	}
	return b.Serve(ctx, ln, dir)
}

// client 是连着的一个 Deck。
type client struct {
	*Sender
	conn net.Conn
	done chan struct{} // 它发来的都处理完了
}

// steadyConn 写不动太久就断开，终端里的程序不能陪着等。
type steadyConn struct{ net.Conn }

func (c steadyConn) Write(p []byte) (int, error) {
	_ = c.SetWriteDeadline(time.Now().Add(writeTimeout))
	n, err := c.Conn.Write(p)
	if err != nil {
		_ = c.Close()
	}
	return n, err
}

// kick 请它走：别处连上来了。它可能早就断了，不多等。
func (c *client) kick() {
	late := time.AfterFunc(kickTimeout, func() { _ = c.conn.Close() })
	_ = c.Send(map[string]string{"t": "taken"})
	late.Stop()
	_ = c.conn.Close()
	<-c.done
}

// Serve 一次伺候一个客户端，新来的顶掉旧的。没有客户端、终端也都结束了就退出。
func (b *Bridge) Serve(ctx context.Context, ln net.Listener, dir string) error {
	go b.trash.Clean(time.Now())
	conns := make(chan net.Conn)
	quit := make(chan struct{})
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			select {
			case conns <- conn:
			case <-quit:
				_ = conn.Close() // 那头会再来一次，连到新起的
				return
			}
		}
	}()

	var now *client
	waiting := true // 还没有人来过
	first := time.NewTimer(firstWithin)
	for ctx.Err() == nil && (now != nil || waiting || b.ptys.Count() > 0 || b.busy.Load() > 0 || b.ended.Count() > 0) {
		var gone chan struct{}
		if now != nil {
			gone = now.done
		}
		select {
		case <-ctx.Done():
		case <-first.C:
			waiting = false
		case <-b.changed:
		case conn := <-conns:
			waiting = false
			if now != nil {
				now.kick()
			}
			now = b.welcome(ctx, conn)
		case <-gone:
			b.switchTo(nil)
			_ = now.conn.Close()
			now = nil
		}
	}

	// 拿着锁收拾，正要连过来的会等着，然后自己起一个新的
	unlock, err := lockKeepDir(dir)
	if err == nil {
		defer unlock()
	}
	close(quit)
	_ = ln.Close()
	_ = os.Remove(filepath.Join(dir, keepSock))
	if now != nil {
		_ = now.conn.Close()
	}
	b.shutdown()
	return err
}

// welcome 接待新客户端，然后开始听它的。
func (b *Bridge) welcome(ctx context.Context, conn net.Conn) *client {
	c := &client{Sender: NewSender(steadyConn{conn}, nil), conn: conn, done: make(chan struct{})}
	b.switchTo(c.Sender)
	go func() {
		defer close(c.done)
		eachLine(conn, func(line []byte) { b.receive(ctx, c.Sender, line) })
	}()
	return c
}

// switchTo 把事件换到另一个客户端，先告诉它有哪些会话。前一个要盯的目录都不盯了。
func (b *Bridge) switchTo(to *Sender) {
	b.watcher.Clear()
	o := &b.events
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.to = to; to != nil {
		_ = to.Send(b.ready())
	}
}

// attach 把一个会话接给客户端：先补上它没收到的输出。
func (b *Bridge) attach(out *Sender, req Request) {
	if s := b.ptys.Get(req.Sid); s != nil {
		if cols, rows, err := s.Size(); err == nil {
			s.out.Attach(out, req.ID, req.At, cols, rows)
			return
		}
	}
	out.SendError(req.ID, "终端已经结束了")
}
