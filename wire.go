package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"strconv"
	"sync"
	"time"
)

// 页面和外壳之间的线。底下是 Wails 的 stream，请求出错一次它就永久关掉，丢了东西也不一定说，所以在上面再加一层：
// 每条前面带编号（「12 {…}」，从 1 起），对方说收到了才扔；断了由页面重连，两边从对方收到的地方接着发，不漏、不重、不乱。
// 编号 0 的是两边对账用的，见 greeting 和 note。页面那头是 ui/src/wire.ts。

const (
	wireRoom      = 16 << 20               // 页面没收走的超过这么多，终端的输出就先等着
	noteDelay     = 200 * time.Millisecond // 收到东西后隔一会儿再说，不和回显抢路
	firstWordWait = 10 * time.Second       // 连进来不说话的，等这么久就关掉
)

var errPageGone = errors.New("页面已经不在了")

// rawConn 是底下的一次连接。
type rawConn interface {
	Send([]byte) error
	Receive() ([]byte, error)
	Close() error
}

// greeting 是页面连上后说的第一句。
type greeting struct {
	Page string `json:"page"` // 页面打开时自己起的名字，刷新后会变
	Got  int    `json:"got"`  // 收到第几条了
	Try  int    `json:"try"`  // 第几次连
	Why  string `json:"why"`  // 上次为什么断的
	Away int    `json:"away"` // 断了多少毫秒
}

// note 是之后对账用的。
type note struct {
	Got  int  `json:"got"`            // 收到第几条了
	Sent int  `json:"sent"`           // 外壳说的：这条之前发到第几条了，页面据此知道中间漏没漏
	Ping bool `json:"ping,omitempty"` // 页面说的：马上回一句
}

// Wire 是通到一个页面的线，底下可以换好几次连接。
type Wire struct {
	name, page string

	mu     sync.Mutex
	out    *sync.Cond // 有东西要发，或者连接换了
	in     *sync.Cond // 有东西收到
	room   *sync.Cond // 有地方放了
	conn   rawConn    // 正在用的，断着就是空的
	try    int
	closed bool

	lines [][]byte // 页面还没说收到的
	first int      // lines 里第一条的编号
	size  int      // lines 一共多大
	next  int      // 接下来发第几条
	state []byte   // 断着时的状态，只有最新的有用，接上再发
	owe   bool     // 该告诉页面收到哪了
	soon  bool     // 过一会儿就告诉
	got   int      // 从页面收到第几条了
	inbox [][]byte // 收到了还没处理的
}

func newWire(name, page string) *Wire {
	w := &Wire{name: name, page: page, first: 1, next: 1}
	w.out, w.in, w.room = sync.NewCond(&w.mu), sync.NewCond(&w.mu), sync.NewCond(&w.mu)
	return w
}

// Send 发给页面，断着时先留着。只有终端的输出积得太多时会等。
func (w *Wire) Send(line []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if isEvent(line, "state") && w.conn == nil && !w.closed {
		w.state = line
		return nil
	}
	for isEvent(line, "data") && w.size > wireRoom && !w.closed {
		w.room.Wait()
	}
	if w.closed {
		return errPageGone
	}
	w.push(line)
	return nil
}

func (w *Wire) push(line []byte) {
	w.lines = append(w.lines, line)
	w.size += len(line)
	w.out.Broadcast()
}

// Each 逐条交出页面发来的，页面换了才返回。底下在不断重连时，也不会同时处理两条。
func (w *Wire) Each(fn func([]byte)) {
	for {
		w.mu.Lock()
		for len(w.inbox) == 0 && !w.closed {
			w.in.Wait()
		}
		if w.closed {
			w.mu.Unlock()
			return
		}
		line := w.inbox[0]
		w.inbox[0] = nil
		w.inbox = w.inbox[1:]
		w.mu.Unlock()
		fn(line)
	}
}

// Close 在页面换了以后调用，没发完的都不要了。
func (w *Wire) Close() {
	w.mu.Lock()
	c := w.conn
	w.closed, w.conn, w.lines, w.inbox = true, nil, nil, nil
	w.out.Broadcast()
	w.in.Broadcast()
	w.room.Broadcast()
	w.mu.Unlock()
	if c != nil {
		_ = c.Close()
	}
}

// serve 用这次连接收发，断了才返回。
func (w *Wire) serve(c rawConn, g greeting) {
	if !w.attach(c, g) {
		return
	}
	go w.pump(c)
	for {
		raw, err := c.Receive()
		if err != nil || !w.accept(c, raw) {
			break
		}
	}
	w.mu.Lock()
	lost := w.conn == c
	if lost {
		w.conn = nil
	}
	w.out.Broadcast()
	w.mu.Unlock()
	if lost {
		log.Printf("%s 页面的连接断了，等它重连", w.name)
	}
}

// attach 换成这次连接。先说收到哪了，再从页面没收到的地方接着发。
func (w *Wire) attach(c rawConn, g greeting) bool {
	w.mu.Lock()
	if w.closed || g.Try < w.try { // 早先那次的话来晚了
		w.mu.Unlock()
		return false
	}
	old := w.conn
	w.conn, w.try, w.owe = c, g.Try, true
	w.forget(g.Got)
	w.next = max(g.Got+1, w.first)
	again := len(w.lines)
	if w.state != nil {
		w.push(w.state)
		w.state = nil
	}
	w.out.Broadcast()
	w.mu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	if g.Why != "" {
		log.Printf("%s 页面重新接上（第 %d 次连），断了 %.1f 秒，补发 %d 条，原因：%.300q", w.name, g.Try, float64(g.Away)/1000, again, g.Why)
	}
	return true
}

func (w *Wire) pump(c rawConn) {
	for {
		line := w.take(c)
		if line == nil || c.Send(line) != nil {
			return
		}
	}
}

// take 是接下来要发的一条；连接换了就是空的。
func (w *Wire) take(c rawConn) []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	for w.conn == c {
		if w.owe {
			w.owe = false
			return numbered(0, mustJSON(note{Got: w.got, Sent: w.next - 1}))
		}
		if i := w.next - w.first; i < len(w.lines) {
			w.next++
			return numbered(w.next-1, w.lines[i])
		}
		w.out.Wait()
	}
	return nil
}

// accept 收下页面的一条，返回这次连接还能不能用。
func (w *Wire) accept(c rawConn, raw []byte) bool {
	n, line, ok := splitNumber(raw)
	w.mu.Lock()
	defer w.mu.Unlock()
	switch {
	case !ok || w.conn != c:
		return false
	case n == 0:
		var said note
		if json.Unmarshal(line, &said) != nil {
			return false
		}
		w.forget(said.Got)
		if said.Ping {
			w.owe = true
			w.out.Broadcast()
		}
	case n > w.got+1:
		log.Printf("%s 页面发来的漏了：该是第 %d 条，来的是第 %d 条", w.name, w.got+1, n)
		return false
	case n == w.got+1: // 更小的是补发重了
		w.got = n
		w.inbox = append(w.inbox, line)
		w.in.Broadcast()
		w.tellSoon()
	}
	return true
}

func (w *Wire) tellSoon() {
	if w.soon {
		return
	}
	w.soon = true
	time.AfterFunc(noteDelay, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.soon, w.owe = false, true
		w.out.Broadcast()
	})
}

// forget 扔掉页面已经收到的，got 是收到第几条了。
func (w *Wire) forget(got int) {
	n := min(got-w.first+1, len(w.lines))
	if n <= 0 {
		return
	}
	for i := range n {
		w.size -= len(w.lines[i])
		w.lines[i] = nil
	}
	w.lines = w.lines[n:]
	w.first += n
	w.room.Broadcast()
}

// WireDoor 接住页面连进来的：同一个页面重连，接回原来那根线；页面刷新过，才算新的，交给 open。
type WireDoor struct {
	name string
	open func(*Wire)

	mu   sync.Mutex
	wire *Wire
}

// Serve 处理一次连接，断了才返回。
func (d *WireDoor) Serve(c rawConn) {
	defer c.Close()
	late := time.AfterFunc(firstWordWait, func() { _ = c.Close() })
	raw, err := c.Receive()
	late.Stop()
	if err != nil {
		return
	}
	var g greeting
	if n, line, ok := splitNumber(raw); !ok || n != 0 || json.Unmarshal(line, &g) != nil || g.Page == "" {
		return
	}
	d.find(g.Page).serve(c, g)
}

func (d *WireDoor) find(page string) *Wire {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.wire != nil && d.wire.page == page {
		return d.wire
	}
	if d.wire != nil {
		log.Printf("%s 页面重新打开了", d.name)
		d.wire.Close()
	}
	d.wire = newWire(d.name, page)
	go d.open(d.wire)
	return d.wire
}

func numbered(n int, line []byte) []byte {
	out := make([]byte, 0, len(line)+12)
	return append(append(strconv.AppendInt(out, int64(n), 10), ' '), line...)
}

func splitNumber(raw []byte) (n int, line []byte, ok bool) {
	head, line, ok := bytes.Cut(raw, []byte(" "))
	if !ok {
		return 0, nil, false
	}
	n, err := strconv.Atoi(string(head))
	return n, line, err == nil && n >= 0
}
