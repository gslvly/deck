package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

/*
#include <stdlib.h>
#include "dragout_darwin.h"
*/
import "C"

// DragOut 把目录树里的文件拖到窗口外面去。
// 服务器上的用系统的「文件承诺」：放下以后系统才来要，下载完直接搬过去，访达里能一直等着。
type DragOut struct {
	window *application.WebviewWindow
	tell   func(DragNews, error)
	news   chan dragSaid

	mu   sync.Mutex
	now  int            // 页面正在拖的是第几次，0 是没在拖
	held map[int]lifted // 备好了、还没了结的
}

// lifted 是备好的一件，或者没备好的原因。
type lifted struct {
	parcel *Parcel
	err    error
}

type dragSaid struct {
	news DragNews
	err  error
}

// dragOut 只有一个，系统回头来问时找它。
var dragOut *DragOut

func NewDragOut(window *application.WebviewWindow, tell func(DragNews, error)) *DragOut {
	dragOut = &DragOut{window: window, tell: tell, news: make(chan dragSaid, 64), held: map[int]lifted{}}
	go func() { // 页面可能一时收不下，不能让主线程等
		for s := range dragOut.news {
			tell(s.news, s.err)
		}
	}()
	return dragOut
}

func (d *DragOut) Follow(turn int, prepare func() (*Parcel, error)) {
	d.mu.Lock()
	d.now = turn
	d.mu.Unlock()
	go func() {
		parcel, err := prepare()
		if err != nil {
			parcel = newParcel("", nil, nil)
		}
		window := C.uintptr_t(uintptr(d.window.NativeWindow()))
		file := C.CString(parcel.File)
		defer C.free(unsafe.Pointer(file))
		folder := false
		if st, err := os.Stat(parcel.File); err == nil {
			folder = st.IsDir()
		}
		application.InvokeSync(func() {
			d.mu.Lock()
			fresh := d.now == turn
			if fresh {
				d.held[turn] = lifted{parcel, err}
			}
			d.mu.Unlock()
			if !fresh { // 备好之前就放下了
				parcel.Discard()
				return
			}
			C.deckDragWatch(window, C.int(turn), file, C.bool(parcel.fill != nil), C.bool(folder))
		})
	}()
}

func (d *DragOut) Stop() {
	d.mu.Lock()
	turn := d.now
	d.now = 0
	d.mu.Unlock()
	application.InvokeAsync(func() {
		if turn != 0 && !bool(C.deckDragUnwatch()) {
			d.drop(turn)
		}
	})
}

// take 取走备好的那件，只能取一次。
func (d *DragOut) take(turn int) (lifted, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	l, ok := d.held[turn]
	delete(d.held, turn)
	return l, ok
}

// drop 是没放到外面去，不要了。
func (d *DragOut) drop(turn int) {
	if l, ok := d.take(turn); ok {
		l.parcel.Discard()
	}
}

func (d *DragOut) say(news DragNews, err error) { d.news <- dragSaid{news, err} }

// moveInto 把下载好的搬到系统说的地方。在别的盘上时改名不行，交给 mv。
func moveInto(from, to string) error {
	err := os.Rename(from, to)
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	if said, err := exec.Command("/bin/mv", from, to).CombinedOutput(); err != nil {
		return errors.New("放不过去：" + strings.TrimSpace(string(said)))
	}
	return nil
}

// 下面几个由 dragout_darwin.m 来调，除了 deckDragFill 都在主线程里。

// deckDragLeft 是第一次出窗口，返回要不要交给系统。
//
//export deckDragLeft
func deckDragLeft(turn C.int) C.bool {
	d := dragOut
	d.mu.Lock()
	l, ok := d.held[int(turn)]
	d.mu.Unlock()
	if !ok || l.err != nil {
		d.drop(int(turn))
		d.say(DragNews{Turn: int(turn), State: "end"}, l.err)
		return false
	}
	d.say(DragNews{Turn: int(turn), State: "out"}, nil)
	return true
}

// deckDragOut 是回来以后又出去了。
//
//export deckDragOut
func deckDragOut(turn C.int) { dragOut.say(DragNews{Turn: int(turn), State: "out"}, nil) }

//export deckDragOver
func deckDragOver(turn, x, y C.int, copying C.bool) {
	select {
	case dragOut.news <- dragSaid{news: DragNews{int(turn), "over", int(x), int(y), bool(copying)}}:
	default: // 页面跟不上，少报一次没关系
	}
}

//export deckDragEnded
func deckDragEnded(turn, how, x, y C.int, copying C.bool) {
	d, news := dragOut, DragNews{int(turn), "end", int(x), int(y), bool(copying)}
	if how == C.deckDragHome {
		news.State = "drop"
	}
	if how != C.deckDragLanded {
		d.drop(int(turn))
	}
	d.mu.Lock()
	if l, ok := d.held[int(turn)]; ok && l.parcel.fill == nil {
		delete(d.held, int(turn)) // 本来就在的，放下就完了；服务器上的等系统来要
	}
	d.mu.Unlock()
	d.say(news, nil)
}

// deckDragFill 是系统来要文件了，放好了才返回。不在主线程里，可以慢慢等。
//
//export deckDragFill
func deckDragFill(turn C.int, to *C.char) C.bool {
	l, ok := dragOut.take(int(turn))
	if !ok {
		return false
	}
	p := l.parcel
	p.Begin()
	<-p.done
	_, err := p.Ready()
	if err == nil {
		err = moveInto(p.File, C.GoString(to))
	}
	p.Discard() // 搬走了，剩下的空目录也不要
	if err != nil && !errors.Is(err, context.Canceled) {
		dragOut.say(DragNews{Turn: int(turn), State: "end"}, err)
	}
	return err == nil
}
