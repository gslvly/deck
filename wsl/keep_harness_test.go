package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// keeper 是测试里的常驻进程，和测试在同一个进程里。
type keeper struct {
	t      *testing.T
	bridge *Bridge
	dir    string
	home   string
	done   chan error
}

func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "dk") // t.TempDir() 太长，放不下 socket
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func startKeep(t *testing.T) *keeper {
	t.Helper()
	k := &keeper{t: t, dir: shortDir(t), home: t.TempDir(), done: make(chan error, 1)}
	b, err := newBridge(bridgeConfig{Home: k.home, Shell: "/bin/bash", SocketPath: filepath.Join(k.dir, signalSock), OSCDedupeWindow: time.Millisecond, Keep: true})
	if err != nil {
		t.Fatal(err)
	}
	k.bridge = b
	ln, err := net.Listen("unix", filepath.Join(k.dir, keepSock))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { k.done <- b.Serve(ctx, ln, k.dir) }()
	t.Cleanup(func() { cancel(); k.ended() })
	return k
}

func (k *keeper) ended() {
	k.t.Helper()
	select {
	case err := <-k.done:
		k.done <- err
	case <-time.After(5 * time.Second):
		k.t.Error("常驻进程没有退出")
	}
}

// deck 是连着常驻进程的一个 Deck。
type deck struct {
	t     *testing.T
	conn  net.Conn
	first keptReady

	mu    sync.Mutex
	next  int
	lines []keptMsg
	ended bool
}

type keptReady struct {
	T        string
	Keep     bool
	Run      string
	Sessions []keptSession
	Ended    []endedWorker
}

type keptMsg struct {
	ID   int             `json:"id"`
	R    json.RawMessage `json:"r"`
	E    string          `json:"e"`
	T    string          `json:"t"`
	Sid  int             `json:"sid"`
	D    string          `json:"d"`
	At   int64           `json:"at"`
	Kind string          `json:"kind"`
	N    int64           `json:"n"`
	Path string          `json:"path"`
}

func (k *keeper) connect() *deck {
	k.t.Helper()
	conn, err := net.Dial("unix", filepath.Join(k.dir, keepSock))
	if err != nil {
		k.t.Fatal(err)
	}
	d := &deck{t: k.t, conn: conn}
	r := bufio.NewReader(conn)
	line, err := r.ReadString('\n')
	if err == nil {
		err = json.Unmarshal([]byte(strings.TrimPrefix(line, frameMark)), &d.first)
	}
	if err != nil || d.first.T != "ready" || !d.first.Keep || d.first.Run == "" || d.first.Sessions == nil {
		k.t.Fatalf("第一条应该是 ready：%s %v", line, err)
	}
	go func() {
		eachLine(r, func(line []byte) {
			var m keptMsg
			if err := json.Unmarshal(line[1:], &m); err != nil {
				return // 断开时可能只收到半行
			}
			d.mu.Lock()
			d.lines = append(d.lines, m)
			d.mu.Unlock()
		})
		d.mu.Lock()
		d.ended = true
		d.mu.Unlock()
	}()
	k.t.Cleanup(func() { _ = conn.Close() })
	return d
}

func (d *deck) wait(what string, ok func(keptMsg) bool) keptMsg {
	d.t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		d.mu.Lock()
		for _, m := range d.lines {
			if ok(m) {
				d.mu.Unlock()
				return m
			}
		}
		d.mu.Unlock()
	}
	d.t.Fatal("等不到：" + what)
	return keptMsg{}
}

func (d *deck) call(method string, args map[string]any, out any) string {
	d.t.Helper()
	d.next++
	id := d.next
	req := map[string]any{"id": id, "m": method}
	for k, v := range args {
		req[k] = v
	}
	line, _ := json.Marshal(req)
	if _, err := d.conn.Write(append(line, '\n')); err != nil {
		d.t.Fatal(err)
	}
	m := d.wait(method, func(m keptMsg) bool { return m.ID == id })
	if m.E == "" && out != nil {
		if err := json.Unmarshal(m.R, out); err != nil {
			d.t.Fatal(err)
		}
	}
	return m.E
}

func (d *deck) spawn(ws string) int {
	d.t.Helper()
	var s spawnResult
	if e := d.call("spawn", map[string]any{"ws": ws, "cwd": "~", "cols": 90, "rows": 20}, &s); e != "" {
		d.t.Fatal(e)
	}
	return s.Sid
}

func (d *deck) run(sid int, cmd string) {
	d.t.Helper()
	d.call("write", map[string]any{"sid": sid, "d": cmd + "\r"}, nil)
}

// seen 是这个客户端收到的一个会话的全部输出，和收到哪了。
func (d *deck) seen(sid int) (text string, at int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, m := range d.lines {
		if m.T == "data" && m.Sid == sid {
			text, at = text+m.D, m.At
		}
	}
	return text, at
}

func (d *deck) shows(sid int, part string) {
	d.t.Helper()
	settle(d.t, part, func() bool { text, _ := d.seen(sid); return strings.Contains(text, part) })
}

func (d *deck) closed() {
	d.t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		d.mu.Lock()
		ended := d.ended
		d.mu.Unlock()
		if ended {
			return
		}
	}
	d.t.Fatal("连接没有断开")
}

// connectStuck 连上来、接上一个会话，然后再也不读。
func (k *keeper) connectStuck(sid int) net.Conn {
	k.t.Helper()
	conn, err := net.Dial("unix", filepath.Join(k.dir, keepSock))
	if err != nil {
		k.t.Fatal(err)
	}
	line, _ := json.Marshal(map[string]any{"id": 1, "m": "attach", "sid": sid})
	if _, err := conn.Write(append(line, '\n')); err != nil {
		k.t.Fatal(err)
	}
	r := bufio.NewReader(conn)
	for got := ""; !strings.Contains(got, `"id":1`); {
		if got, err = r.ReadString('\n'); err != nil {
			k.t.Fatal(err)
		}
	}
	return conn
}
