package main

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"deckweb/shell/proc"
	"deckweb/shell/testkit"
)

// pipeConn 冒充底下的一次连接，页面那头由测试来当。
type pipeConn struct {
	up, down chan string
	gone     chan struct{}
	once     sync.Once
}

func dialDoor(d *WireDoor, first string) *pipeConn {
	c := &pipeConn{up: make(chan string), down: make(chan string, 1024), gone: make(chan struct{})}
	go d.Serve(c)
	c.say(first)
	return c
}

func (c *pipeConn) Send(b []byte) error {
	select {
	case <-c.gone:
		return errors.New("关了")
	case c.down <- string(b):
		return nil
	}
}

func (c *pipeConn) Receive() ([]byte, error) {
	select {
	case <-c.gone:
		return nil, errors.New("关了")
	case s := <-c.up:
		return []byte(s), nil
	}
}

func (c *pipeConn) Close() error { c.once.Do(func() { close(c.gone) }); return nil }

func (c *pipeConn) say(s string) {
	select {
	case c.up <- s:
	case <-c.gone:
	}
}

// next 是页面收到的下一条，不算对账的。
func (c *pipeConn) next(t *testing.T) string {
	t.Helper()
	for {
		select {
		case s := <-c.down:
			if !strings.HasPrefix(s, "0 ") {
				return s
			}
		case <-time.After(5 * time.Second):
			t.Fatal("等不到下一条")
		}
	}
}

func (c *pipeConn) first(t *testing.T) string {
	t.Helper()
	select {
	case s := <-c.down:
		return s
	case <-time.After(5 * time.Second):
		t.Fatal("外壳没说话")
		return ""
	}
}

type testPage struct {
	mu    sync.Mutex
	wires []*Wire
	heard []string
}

func (p *testPage) door() *WireDoor {
	return &WireDoor{name: "test", open: func(w *Wire) {
		p.mu.Lock()
		p.wires = append(p.wires, w)
		p.mu.Unlock()
		w.Each(func(b []byte) { p.mu.Lock(); p.heard = append(p.heard, string(b)); p.mu.Unlock() })
	}}
}

func (p *testPage) wire(t *testing.T, i int) *Wire {
	t.Helper()
	testkit.Eventually(t, "页面打开", func() bool { p.mu.Lock(); defer p.mu.Unlock(); return len(p.wires) > i })
	return p.wires[i]
}

func (p *testPage) got() []string { p.mu.Lock(); defer p.mu.Unlock(); return slices.Clone(p.heard) }

func TestWireResumes(t *testing.T) {
	p := &testPage{}
	d := p.door()
	a := dialDoor(d, `0 {"page":"p","got":0,"try":1}`)
	w := p.wire(t, 0)
	if s := a.first(t); s != `0 {"got":0,"sent":0}` {
		t.Fatalf("第一句该是对账：%s", s)
	}
	for i := range 3 {
		_ = w.Send(fmt.Appendf(nil, `{"t":"data","n":%d}`, i+1))
	}
	a.say(`1 {"m":"a"}`)
	a.say(`2 {"m":"b"}`)
	for i := range 3 {
		if s := a.next(t); s != fmt.Sprintf(`%d {"t":"data","n":%d}`, i+1, i+1) {
			t.Fatalf("第 %d 条不对：%s", i+1, s)
		}
	}
	testkit.Eventually(t, "处理两条", func() bool { return len(p.got()) == 2 })

	// 断了：页面只收到第 1 条。断着时发的、状态都留着，状态只留最新的
	_ = a.Close()
	testkit.Eventually(t, "断开", func() bool { w.mu.Lock(); defer w.mu.Unlock(); return w.conn == nil })
	_ = w.Send([]byte(`{"t":"state","v":"旧"}`))
	_ = w.Send([]byte(`{"t":"exit"}`))
	_ = w.Send([]byte(`{"t":"state","v":"新"}`))
	b := dialDoor(d, `0 {"page":"p","got":1,"try":2,"why":"Failed to fetch","away":120}`)
	if s := b.first(t); s != `0 {"got":2,"sent":1}` {
		t.Fatalf("重连后没说收到哪了：%s", s)
	}
	for _, want := range []string{`2 {"t":"data","n":2}`, `3 {"t":"data","n":3}`, `4 {"t":"exit"}`, `5 {"t":"state","v":"新"}`} {
		if s := b.next(t); s != want {
			t.Fatalf("补发的不对：%s，该是 %s", s, want)
		}
	}
	b.say(`2 {"m":"b"}`) // 那头没听到回应，又发了一遍
	b.say(`3 {"m":"c"}`)
	testkit.Eventually(t, "处理第三条", func() bool { return len(p.got()) == 3 })
	if got := strings.Join(p.got(), ""); got != `{"m":"a"}{"m":"b"}{"m":"c"}` {
		t.Fatalf("漏了或者重了：%s", got)
	}

	// 早先那次的话来晚了，不能把现在的顶掉；漏了一条的连接要断开
	late := dialDoor(d, `0 {"page":"p","got":0,"try":1}`)
	<-late.gone
	b.say(`5 {"m":"e"}`)
	<-b.gone
	if len(p.wires) != 1 {
		t.Fatal("重连不该算新页面")
	}
}

func TestWireNewPageAndRoom(t *testing.T) {
	p := &testPage{}
	d := p.door()
	c := dialDoor(d, `0 {"page":"p","try":1}`)
	w := p.wire(t, 0)
	big := []byte(`{"t":"data","d":"` + strings.Repeat("x", wireRoom) + `"}`)
	_ = w.Send(big)
	c.next(t)
	more := make(chan error, 1)
	go func() { more <- w.Send([]byte(`{"t":"data"}`)) }()
	select {
	case <-more:
		t.Fatal("页面没收走，输出该等着")
	case <-time.After(50 * time.Millisecond):
	}
	if err := w.Send([]byte(`{"id":1}`)); err != nil { // 别的不等，不然处理请求时会自己卡住自己
		t.Fatal(err)
	}
	c.say(`0 {"got":1}`)
	if err := <-more; err != nil {
		t.Fatal(err)
	}

	_ = w.Send(big)
	go func() { more <- w.Send([]byte(`{"t":"data"}`)) }()
	dialDoor(d, `0 {"page":"q","try":1}`) // 页面刷新了
	p.wire(t, 1)
	if err := <-more; err != errPageGone {
		t.Fatalf("旧页面不在了，等着的要放掉：%v", err)
	}
	<-c.gone
}

// 写不进去、进程又没退出时，要当成断开，不能悄悄停下。
func TestBridgeWriteFailureEndsRun(t *testing.T) {
	r, out := io.Pipe()
	killed := make(chan struct{})
	in, reader := brokenPipe{}, r
	said := make(chan string, 1)
	b := NewBridge(func(io.Writer) (*proc.Proc, error) {
		return &proc.Proc{In: in, Out: reader, Wait: func() error { return nil }, Kill: func() { close(killed); _ = out.Close() }}, nil
	}, func([]byte) {}, func(reason string) { said <- reason })
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	b.Send([]byte(`{"m":"write"}`))
	select {
	case <-said:
	case <-time.After(leaveWait + 3*time.Second):
		t.Fatal("写失败后没有当成断开")
	}
	<-killed
}

type brokenPipe struct{}

func (brokenPipe) Write([]byte) (int, error) { return 0, errors.New("管道断了") }
func (brokenPipe) Close() error              { return nil }
