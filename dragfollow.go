package main

import (
	"image"
	"sync/atomic"
	"time"
)

// DragFollower 从页面开始拖一行起跟着鼠标：到了别的窗口上就交给系统，回来了再还给页面。
// 系统的拖放收得回来才能这么做，macOS 上不行，见 dragout_darwin.go。
type DragFollower struct {
	mouse func() (at image.Point, held bool) // 自测时换成假的
	home  func(at image.Point) bool          // 鼠标下面是不是自己的主窗口
	// hand 交给系统去拖，放下了、回来了、不拖了才返回。松手后还要等下载的，先叫一声 waiting
	hand func(p *Parcel, waiting func()) (dragStep, error)
	tell func(DragNews, error)

	now  atomic.Int64 // 页面正在拖的是第几次，0 是没在拖
	busy atomic.Bool  // 有一个在系统手里，可能已经松手了，还在等下载
}

func (d *DragFollower) Stop() { d.now.Store(0) }

func (d *DragFollower) Follow(turn int, prepare func() (*Parcel, error)) {
	d.now.Store(int64(turn))
	go d.follow(turn, prepare)
}

func (d *DragFollower) follow(turn int, prepare func() (*Parcel, error)) {
	var parcel *Parcel
	var why error
	prepared := make(chan struct{})
	go func() { // 先备着，出窗口时就不用等
		defer close(prepared)
		parcel, why = prepare()
	}()
	landed := false
	defer func() {
		if <-prepared; parcel != nil && !landed {
			parcel.Discard()
		}
	}()
	tell := func(state string, err error) { d.tell(DragNews{Turn: turn, State: state}, err) }
	for at, held := d.mouse(); held && d.now.Load() == int64(turn); at, held = d.mouse() {
		if d.home(at) {
			time.Sleep(8 * time.Millisecond)
			continue
		}
		if <-prepared; why != nil {
			tell("end", why)
			return
		}
		if !d.busy.CompareAndSwap(false, true) { // 系统一次只能拖一个
			tell("end", errStillOut)
			return
		}
		parcel.Begin()
		tell("out", nil)
		last, err := d.hand(parcel, func() { tell("end", nil) }) // 手已经松开了，页面不用陪着等
		d.busy.Store(false)
		if last == dragReturn {
			tell("back", nil)
			continue
		}
		landed = last == dragLand
		tell("end", err)
		return
	}
}
