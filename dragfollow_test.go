package main

import (
	"context"
	"errors"
	"image"
	"sync/atomic"
	"testing"
	"time"
)

// handed 是冒充系统的拖放：交给它的是哪个，松手了没有，最后怎样。
type handed struct {
	parcel  *Parcel
	waiting func()
	end     chan dragStep
}

type followTest struct {
	*DragFollower
	out, held atomic.Bool // 鼠标在窗口外面，按着
	system    chan handed
	said      chan string
}

func newFollowTest() *followTest {
	f := &followTest{system: make(chan handed), said: make(chan string, 9)}
	f.held.Store(true)
	f.DragFollower = &DragFollower{
		mouse: func() (image.Point, bool) { return image.Point{}, f.held.Load() },
		home:  func(image.Point) bool { return !f.out.Load() },
		hand: func(p *Parcel, waiting func()) (dragStep, error) {
			h := handed{p, waiting, make(chan dragStep)}
			f.system <- h
			return <-h.end, nil
		},
		tell: func(n DragNews, err error) {
			said := n.State + string(rune('0'+n.Turn))
			if err != nil {
				said += " " + err.Error()
			}
			f.said <- said
		},
	}
	return f
}

func (f *followTest) hears(t *testing.T, want string) {
	t.Helper()
	select {
	case got := <-f.said:
		if got != want {
			t.Fatalf("说的是 %q，该是 %q", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("等不到 %q", want)
	}
}

func local() (*Parcel, error) { return newParcel("/a", nil, nil), nil }

// 出去、回来、再出去，手不用松开。
func TestFollowOutAndBack(t *testing.T) {
	f := newFollowTest()
	f.Follow(1, local)
	f.out.Store(true)
	h := <-f.system
	f.hears(t, "out1")
	f.out.Store(false)
	h.end <- dragReturn
	f.hears(t, "back1")
	f.out.Store(true)
	h = <-f.system
	f.hears(t, "out1")
	h.end <- dragLand
	f.hears(t, "end1")
}

// 松手后还在下载：页面马上知道；这时能接着拖别的，但不能再往外拖。
func TestFollowWhileWaiting(t *testing.T) {
	f := newFollowTest()
	f.out.Store(true)
	f.Follow(1, local)
	first := <-f.system
	f.hears(t, "out1")
	first.waiting()
	f.hears(t, "end1")

	cleared := make(chan struct{})
	f.Follow(2, func() (*Parcel, error) {
		return newParcel("/b", func(ctx context.Context) error { return ctx.Err() }, func() { close(cleared) }), nil
	})
	f.hears(t, "end2 "+errStillOut.Error())
	<-cleared // 没拖成的不留着

	first.end <- dragLand
	f.hears(t, "end1")
	f.Follow(3, local) // 上一个好了，又能拖了
	h := <-f.system
	f.hears(t, "out3")
	h.end <- dragQuit
	f.hears(t, "end3")
}

// 在窗口里放下了，或者又拖了别的，就不再跟着上一个。
func TestFollowStops(t *testing.T) {
	f := newFollowTest()
	gone := make(chan string, 2)
	lift := func(name string) func() (*Parcel, error) {
		return func() (*Parcel, error) {
			return newParcel(name, func(ctx context.Context) error { return ctx.Err() }, func() { gone <- name }), nil
		}
	}
	f.Follow(1, lift("一"))
	f.Follow(2, lift("二"))
	if name := <-gone; name != "一" {
		t.Fatal(name)
	}
	f.Stop()
	if name := <-gone; name != "二" {
		t.Fatal(name)
	}
	f.out.Store(true)
	f.Follow(3, func() (*Parcel, error) { return nil, errors.New("找不到") })
	f.hears(t, "end3 找不到")
}
