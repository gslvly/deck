// Package drag 把目录树里的文件拖到窗口外面去。
package drag

import (
	"context"
	"errors"
	"sync"
)

// Lifter 能把文件拖到窗口外面去：桌面、文件管理器、别的程序。
type Lifter interface {
	// Follow 从页面开始拖一行起跟着鼠标，出了窗口就交给系统，回来了再还给页面。
	// turn 是页面给这次拖动编的号，prepare 备好要拖的文件。
	Follow(turn int, prepare func() (*Parcel, error))
	// Stop 是页面自己放下了，或者按了 Esc。
	Stop()
}

// News 告诉页面往外拖到哪一步了：
// out 出了窗口，交给系统了；back 又回来了，还给页面；end 在外面放下了，或者不拖了。
// macOS 的系统拖放收不回来，回到窗口里以后由外壳说：over 鼠标在 X、Y，drop 在那里松手了。
type News struct {
	Turn  int    `json:"turn"`
	State string `json:"state"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Copy  bool   `json:"copy"` // 按着「复制」的键
}

var (
	errStillOut = errors.New("上一个还没放好，等它好了再往外拖。还在下载的话，侧栏底下能看到进度，也能停。")
	ErrUnsure   = errors.New("已经下载好了，但那边可能没有收下。没看到文件的话，请再拖一次。")
)

// Parcel 是往外拖的一个文件或文件夹。在服务器上的，要用时才下载，路径一开始就定好。
type Parcel struct {
	File string // 在这台电脑上的路径

	fill   func(ctx context.Context) error // 空的是本来就在
	clear  func()                          // 删掉下载来的
	cancel context.CancelFunc
	once   sync.Once
	done   chan struct{}
	err    error
}

func NewParcel(file string, fill func(ctx context.Context) error, clear func()) *Parcel {
	return &Parcel{File: file, fill: fill, clear: clear, done: make(chan struct{})}
}

// Begin 开始下载；开始过的、本来就在的不用再来。
func (p *Parcel) Begin() { p.start(false) }

// start 只有第一次管用。dead：不要了，不用真的下载。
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

// Discard 是没放到外面去：没下完的不用再下，下好的也删掉。
func (p *Parcel) Discard() {
	p.start(true)
	p.cancel()
	if p.clear != nil {
		go func() {
			<-p.done
			p.clear()
		}()
	}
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
