package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

const serveFlag = "--serve=" // 内部用：做常驻进程，监听的 socket 是 3 号文件

const (
	relayTries  = 5
	helloWithin = 15 * time.Second
)

// runRelay 是 `deck bridge --keep`：把标准输入输出接到常驻进程上，还没有就起一个。哪头断了都退出，终端留在常驻进程里。
// 常驻的是另一份 deck 时不接：里面空着，或者 upgrade（用户点了升级），就换成自己这份；不然说一声就走。
func runRelay(dir, trash string, upgrade bool, in io.Reader, out io.Writer) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := makeKeepDir(dir); err != nil {
		return err
	}
	start := func(ln *os.File) error { return startKeeper(exe, dir, trash, ln) }
	conn, err := joinKeeper(dir, start)
	if err != nil {
		return err
	}
	if old := conn.info(); !old.current() {
		if !upgrade && !old.idle() {
			_ = conn.Close()
			return NewSender(out, nil).Send(staleEvent{"stale", len(old.Sessions), len(old.Ended)})
		}
		_ = conn.Close()
		if err := old.quit(dir); err != nil {
			return err
		}
		if conn, err = joinKeeper(dir, start); err != nil {
			return err
		}
		if !conn.info().current() { // 正好又装了一份，或者别处的 Deck 抢先起了它的
			_ = conn.Close()
			return errors.New("服务器上的 deck 正在换")
		}
	}
	defer conn.Close()
	if _, err := out.Write(conn.hello); err != nil {
		return nil
	}
	done := make(chan struct{}, 2)
	pipe := func(w io.Writer, r io.Reader) { _, _ = io.Copy(w, r); done <- struct{}{} }
	go pipe(conn, in)
	go pipe(out, conn)
	<-done
	return nil
}

// keeperConn 是连着常驻进程的一条连接，hello 是它的开场白，已经读出来了。
type keeperConn struct {
	net.Conn
	r     *bufio.Reader
	hello []byte
}

func (c *keeperConn) Read(p []byte) (int, error) { return c.r.Read(p) }

func (c *keeperConn) info() (i keeperInfo) {
	_ = json.Unmarshal(bytes.TrimPrefix(c.hello, []byte(frameMark)), &i)
	return i
}

// joinKeeper 连上常驻进程，等它先开口说完一行。它可能正好在退出，那就再来一次。
func joinKeeper(dir string, start func(*os.File) error) (*keeperConn, error) {
	var last error
	for range relayTries {
		conn, err := dialKeeper(dir, start)
		if err != nil {
			return nil, err
		}
		r := bufio.NewReader(conn)
		_ = conn.SetReadDeadline(time.Now().Add(helloWithin))
		hello, err := r.ReadBytes('\n')
		if err == nil {
			_ = conn.SetReadDeadline(time.Time{})
			return &keeperConn{conn, r, hello}, nil
		}
		_ = conn.Close()
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return nil, errors.New("常驻的 deck 没有回应")
		}
		last = err
	}
	return nil, fmt.Errorf("常驻的 deck 起不来：%w", last)
}

func dialKeeper(dir string, start func(*os.File) error) (net.Conn, error) {
	unlock, err := lockKeepDir(dir)
	if err != nil {
		return nil, err
	}
	defer unlock()
	sock := filepath.Join(dir, keepSock)
	if conn, err := net.Dial("unix", sock); err == nil {
		return conn, nil
	}
	_ = os.Remove(sock) // 上次没收拾干净的
	// 自己先听着再交给它：马上就能连，不用等它起来
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: sock, Net: "unix"})
	if err != nil {
		return nil, err
	}
	ln.SetUnlinkOnClose(false)
	defer ln.Close()
	f, err := ln.File()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := start(f); err != nil {
		_ = os.Remove(sock)
		return nil, err
	}
	return net.Dial("unix", sock)
}

// startKeeper 起常驻进程。和这边脱开：单独的会话，不占着标准输入输出，不然 SSH 断不干净。
func startKeeper(exe, dir, trash string, ln *os.File) error {
	args := []string{"bridge", serveFlag + dir}
	if trash != "" {
		args = append(args, "--trash="+trash)
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir, _ = os.UserHomeDir()
	cmd.ExtraFiles = []*os.File{ln}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
