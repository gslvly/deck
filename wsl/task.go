package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"slices"
	"strings"
	"sync"
	"time"
)

// deck task：秘书用的命令。这头只管转：命令交给外壳，外壳的回话原样打出来。
// 外壳认得所有机器，所以命令是什么意思都在它那边。

const kindTask = "task"

// taskPacket 是一条 deck task。
type taskPacket struct {
	Args []string `json:"args"`
	Text string   `json:"text,omitempty"` // 从标准输入来的
}

// taskEvent 把命令交给外壳；外壳用 task-reply 回应，带着同一个 n。
type taskEvent struct {
	Type string   `json:"t"`
	N    int64    `json:"n"`
	Sid  int      `json:"sid"`
	Args []string `json:"args"`
	Text string   `json:"text,omitempty"`
}

// taskGoneEvent：等着的那条命令没了，结果送不到了。
type taskGoneEvent struct {
	Type string `json:"t"`
	N    int64  `json:"n"`
}

type taskReply struct {
	Text string `json:"text"`
	Fail bool   `json:"fail,omitempty"`
}

var errNotSecretary = errors.New("只有 Deck 里的秘书能用 deck task")

// runTask 实现 deck task。
func runTask(args []string, stdin io.Reader, stdout io.Writer, getenv func(string) string) error {
	pkt := hookPacket{Kind: kindTask, Task: &taskPacket{Args: args}}
	if len(args) > 0 && args[len(args)-1] == "-" { // 明说了要从标准输入读
		raw, err := io.ReadAll(io.LimitReader(stdin, maxPrompt+1))
		if err != nil {
			return err
		}
		pkt.Task.Args, pkt.Task.Text = args[:len(args)-1], string(raw)
	}
	sock := getenv("DECK_SOCKET")
	if sock == "" {
		return errNotSecretary
	}
	conn, err := dialSignal(sock, pkt)
	if err != nil {
		return errors.New("Deck 没有连着")
	}
	defer conn.Close()
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	var r taskReply
	if err != nil || json.Unmarshal(line, &r) != nil {
		return errors.New("Deck 断开了，没等到结果")
	}
	if r.Fail {
		return errors.New(r.Text)
	}
	_, err = fmt.Fprintln(stdout, strings.TrimRight(r.Text, "\n"))
	return err
}

// taskDesk 记着还在等回话的命令。
type taskDesk struct {
	mu   sync.Mutex
	n    int64
	open map[int64]chan taskReply
}

func (d *taskDesk) add() (int64, chan taskReply) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.open == nil {
		d.open = map[int64]chan taskReply{}
	}
	d.n++
	d.open[d.n] = make(chan taskReply, 1)
	return d.n, d.open[d.n]
}

func (d *taskDesk) drop(n int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.open, n)
}

// Reply 是外壳的回话。
func (d *taskDesk) Reply(n int64, text string, fail bool) {
	d.mu.Lock()
	got := d.open[n]
	delete(d.open, n)
	d.mu.Unlock()
	if got != nil {
		got <- taskReply{text, fail}
	}
}

// serveTask 处理一条 deck task，等到有回话，或者那头不等了。只认秘书的终端：看的是哪个进程连过来的，环境变量可以编，这个不行。
func (b *Bridge) serveTask(pkt hookPacket) {
	answer := func(r taskReply) {
		_ = pkt.conn.SetWriteDeadline(time.Now().Add(hookSocketTimeout))
		_ = json.NewEncoder(pkt.conn).Encode(r)
	}
	if pkt.conn == nil || pkt.Task == nil {
		return
	}
	s := b.ptys.secretary(pkt.conn)
	if s == nil {
		answer(taskReply{errNotSecretary.Error(), true})
		return
	}
	n, got := b.tasks.add()
	defer b.tasks.drop(n)
	b.events.Send(taskEvent{Type: "task", N: n, Sid: s.sid, Args: pkt.Task.Args, Text: pkt.Task.Text})
	_ = pkt.conn.SetReadDeadline(time.Time{})
	gone := make(chan struct{})
	go func(conn net.Conn) {
		defer close(gone)
		_, _ = io.Copy(io.Discard, conn)
	}(pkt.conn)
	select {
	case r := <-got:
		answer(r)
	case <-gone:
		b.events.Send(taskGoneEvent{Type: "task-gone", N: n})
	}
}

// secretary 是 conn 从哪个秘书的终端里来的，不是就返回 nil。换新对话时，旧的那个可能还没退完。
func (m *ptyManager) secretary(conn *net.UnixConn) *ptySession {
	m.mu.Lock()
	list := slices.Collect(maps.Values(m.sessions))
	m.mu.Unlock()
	for _, s := range list {
		if s.crew != nil && s.crew.role == roleSecretary && s.owns(conn) {
			return s
		}
	}
	return nil
}
