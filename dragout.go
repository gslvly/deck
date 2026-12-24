package main

import (
	"context"
	"sync"
)

// Lifter 能把文件拖到窗口外面去：桌面、资源管理器、别的程序。
type Lifter interface {
	// Follow 从页面开始拖一行起跟着鼠标，出了窗口就交给系统，回来了再还给页面。prepare 备好要拖的文件。
	Follow(prepare func() (*Parcel, error))
	// Stop 是页面自己放下了，或者按了 Esc。
	Stop()
}

// Parcel 是往外拖的一个文件或文件夹。在服务器上的，出了窗口才开始下载，路径一开始就定好。
type Parcel struct {
	File string // 在这台电脑上的路径

	fill   func(ctx context.Context) error // 空的是本来就在
	cancel context.CancelFunc
	once   sync.Once
	done   chan struct{}
	err    error
}

func newParcel(file string, fill func(ctx context.Context) error) *Parcel {
	return &Parcel{File: file, fill: fill, done: make(chan struct{})}
}

// Begin 开始下载；开始过的、本来就在的不用再来。
func (p *Parcel) Begin() { p.start(false) }

// start 只有第一次管用。dead：不要了，fill 只用收拾占着的位置。
func (p *Parcel) start(dead bool) {
	p.once.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())
		if p.cancel = cancel; dead {
			cancel()
		}
		if p.fill == nil {
			close(p.done)
			return
		}
		go func() {
			defer close(p.done)
			p.err = p.fill(ctx)
		}()
	})
}

// Ready 看能不能读了，下载失败时说明原因。
func (p *Parcel) Ready() (bool, error) {
	select {
	case <-p.done:
		return p.err == nil, p.err
	default:
		return false, nil
	}
}

// Discard 是没放到外面去，不用再下载了。
func (p *Parcel) Discard() {
	p.start(true)
	p.cancel()
}

type dragStep int

const (
	dragOn     dragStep = iota // 接着拖
	dragWait                   // 松手了，等下载完
	dragLand                   // 放下
	dragReturn                 // 回到自己窗口里了，还给页面
	dragQuit                   // 不拖了
)

// judge 决定往外拖时下一步怎么办。home 是鼠标在自己窗口上，accepted 是指着的地方肯收。
func judge(esc, held, home, accepted bool, p *Parcel) dragStep {
	ready, err := p.Ready()
	switch {
	case esc || err != nil:
		return dragQuit
	case home:
		return dragReturn
	case held:
		return dragOn
	case !accepted:
		return dragQuit
	case !ready:
		return dragWait
	}
	return dragLand
}
