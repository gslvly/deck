package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"deckweb/shell/proc"

	"golang.org/x/crypto/ssh"
)

// Direct 由 Deck 自己连服务器，不经系统的 ssh。一条连接上可以同时跑好几个程序；断了，下次用的时候再连。
type Direct struct {
	Find func() (Server, string, error) // 每次连都现问：地址、密码可能刚改过
	Idle time.Duration                  // 这么久没人用就断开

	mu    sync.Mutex
	conn  *ssh.Client
	users int
	timer *time.Timer
}

// Dial 连上，已经连着就什么也不做。greeted 见 dialServer。
func (d *Direct) Dial(ctx context.Context, greeted func()) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn != nil {
		return nil
	}
	s, secret, err := d.Find()
	if err != nil {
		return err
	}
	conn, err := dialServer(ctx, s, secret, greeted)
	if err != nil {
		return err
	}
	d.conn = conn
	go func() {
		_ = conn.Wait()
		d.drop(conn)
	}()
	return nil
}

func (d *Direct) Close() {
	d.mu.Lock()
	conn := d.conn
	d.mu.Unlock()
	d.drop(conn)
}

// Rest 没人在用就马上断开，不等 idle。
func (d *Direct) Rest() {
	d.mu.Lock()
	conn := d.conn
	if d.users > 0 {
		conn = nil
	}
	d.mu.Unlock()
	d.drop(conn)
}

func (d *Direct) drop(conn *ssh.Client) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if conn != nil && d.conn == conn {
		d.conn = nil
		_ = conn.Close()
	}
}

// Start 在服务器上跑 script。马上返回，连接在后台建；连不上的话，原因写进 said，程序当场结束。
func (d *Direct) Start(script string, said io.Writer) (*proc.Proc, error) {
	ctx, cancel := context.WithCancel(context.Background())
	in, feed := io.Pipe()
	out, print := io.Pipe()
	done := make(chan error, 1)
	go func() {
		defer cancel()
		err := d.run(ctx, script, in, print, said)
		_ = in.CloseWithError(io.ErrClosedPipe)
		_ = print.Close()
		done <- err
	}()
	kill := func() { cancel(); _ = out.Close() }
	return &proc.Proc{In: feed, Out: out, Wait: func() error { return <-done }, Kill: kill}, nil
}

func (d *Direct) run(ctx context.Context, script string, in io.Reader, out, said io.Writer) error {
	s, leave, err := d.session(ctx)
	if err != nil {
		if ctx.Err() == nil {
			fmt.Fprintln(said, err)
		}
		return err
	}
	defer leave()
	defer context.AfterFunc(ctx, func() { _ = s.Close() })()
	s.Stdin, s.Stdout, s.Stderr = in, out, said
	err = s.Run(proc.InShell(script))
	var lost *ssh.ExitMissingError
	if errors.As(err, &lost) {
		return errors.New("连接断了")
	}
	return err
}

// session 开一个通道，用完要 leave。连着的那条可能早就断了还没发现，换一条新的再试一次。
func (d *Direct) session(ctx context.Context) (s *ssh.Session, leave func(), err error) {
	for range 2 {
		if err = d.Dial(ctx, func() {}); err != nil {
			return nil, nil, err
		}
		d.mu.Lock()
		conn := d.conn
		if conn != nil {
			d.users++
		}
		d.mu.Unlock()
		if conn == nil {
			err = errors.New("连接断了")
			continue
		}
		if s, err = conn.NewSession(); err == nil {
			return s, d.leave, nil
		}
		d.leave()
		var full *ssh.OpenChannelError
		if errors.As(err, &full) { // 连接是好的，只是那头不让再开了
			return nil, nil, errors.New("服务器上同时开着的太多了，等一会儿再试")
		}
		d.drop(conn)
	}
	return nil, nil, err
}

func (d *Direct) leave() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.users--
	if d.timer != nil {
		d.timer.Stop()
	}
	conn := d.conn
	d.timer = time.AfterFunc(d.Idle, func() {
		d.mu.Lock()
		busy := d.users > 0
		d.mu.Unlock()
		if !busy {
			d.drop(conn)
		}
	})
}
