package main

import (
	"image"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

var (
	user32dll       = windows.NewLazySystemDLL("user32.dll")
	windowFromPoint = user32dll.NewProc("WindowFromPoint")
	getAncestor     = user32dll.NewProc("GetAncestor")
	getGUIThread    = user32dll.NewProc("GetGUIThreadInfo")
)

// DragOut 把目录树里的文件拖到窗口外面去。
// 在窗口里拖是页面自己画的（终端不丢焦点），鼠标一到别的窗口上就换成系统的拖放，回来再换回去，手不用松开。
// 只问系统鼠标下面是谁：别的窗口可能就盖在 Deck 上面，页面自己看不出来。
type DragOut struct {
	window  *application.WebviewWindow
	mouse   func() (at image.Point, held bool) // 自测时换成假的
	tell    func(state string, err error)
	message uint32
	busy    atomic.Bool
	stopped atomic.Bool
	turn    atomic.Pointer[func()] // 等着在界面线程里做的
}

func NewDragOut(window *application.WebviewWindow) *DragOut {
	name, _ := windows.UTF16PtrFromString("Deck.DragOut")
	return &DragOut{window: window, mouse: realMouse, message: w32.RegisterWindowMessage(name)}
}

func (d *DragOut) Stop() { d.stopped.Store(true) }

// Follow 前一件松手了还在下载时，不能再往外拖。
func (d *DragOut) Follow(prepare func() (*Parcel, error)) {
	if !d.busy.CompareAndSwap(false, true) {
		return
	}
	d.stopped.Store(false)
	go func() {
		defer d.busy.Store(false)
		d.follow(prepare)
	}()
}

func (d *DragOut) follow(prepare func() (*Parcel, error)) {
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
	for at, held := d.mouse(); held && !d.stopped.Load(); at, held = d.mouse() {
		if d.home(at) {
			time.Sleep(8 * time.Millisecond)
			continue
		}
		if <-prepared; why != nil {
			d.tell("end", why)
			return
		}
		parcel.Begin()
		d.tell("out", nil)
		last, err := d.hand(parcel)
		if last == dragReturn {
			d.tell("back", nil)
			continue
		}
		landed = last == dragLand
		d.tell("end", err)
		return
	}
}

// home 报告鼠标下面是不是自己的主窗口。
func (d *DragOut) home(at image.Point) bool {
	const root = 2 // GA_ROOT
	under, _, _ := windowFromPoint.Call(uintptr(uint32(at.X)) | uintptr(uint32(at.Y))<<32)
	top, _, _ := getAncestor.Call(under, root)
	return top != 0 && top == uintptr(d.window.NativeWindow())
}

// Intercept 接在 Wails 处理窗口消息之前。不用 InvokeAsync：它把排着的几件连着做，拖多久后面的就等多久。
func (d *DragOut) Intercept(msg uint32) bool {
	if msg != d.message {
		return false
	}
	if turn := d.turn.Swap(nil); turn != nil {
		(*turn)()
	}
	return true
}

// hand 交给系统去拖，返回最后是放下了、回来了还是不拖了。
func (d *DragOut) hand(p *Parcel) (last dragStep, err error) {
	hwnd, done := uintptr(d.window.NativeWindow()), make(chan struct{})
	last = dragQuit
	turn := func() {
		defer close(done)
		dropped, failed := shellDrag(hwnd, p.File, func(esc, held, accepted bool) uintptr {
			at, still := d.mouse()
			last = judge(esc, held && still, d.home(at), accepted, p)
			if last == dragWait {
				last = waitFor(p)
			}
			switch last {
			case dragOn:
				return dragGoOn
			case dragLand:
				return dragDrop
			}
			return dragCancel
		})
		if err = failed; last == dragLand && !dropped {
			last = dragQuit
		}
		if _, why := p.Ready(); err == nil {
			err = why
		}
	}
	d.turn.Store(&turn)
	if !w32.PostMessage(hwnd, d.message, 0, 0) {
		d.turn.Store(nil)
		return dragQuit, nil
	}
	thread, _ := w32.GetWindowThreadProcessId(hwnd)
	for {
		select {
		case <-done:
			return last, err
		case <-time.After(40 * time.Millisecond):
			// 系统只在鼠标、键盘有动静时才来问。松手那一下可能没收到，下载也可能失败了，推它一下
			_, held := d.mouse()
			if _, why := p.Ready(); !held || why != nil {
				nudgeDrag(uint32(thread), held)
			}
		}
	}
}

// waitFor 松手以后等下载完，期间窗口照常能用。
func waitFor(p *Parcel) dragStep {
	w32.ReleaseCapture() // 不然点什么都被拖放截走
	var msg w32.MSG
	for {
		for w32.PeekMessage(&msg, 0, 0, 0, w32.PM_REMOVE) {
			if msg.Message == w32.WM_QUIT {
				w32.PostQuitMessage(int(msg.WParam))
				return dragQuit
			}
			w32.TranslateMessage(&msg)
			w32.DispatchMessage(&msg)
		}
		switch ready, err := p.Ready(); {
		case err != nil:
			return dragQuit
		case ready:
			return dragLand
		}
		waitMessage(15 * time.Millisecond)
	}
}

var msgWait = user32dll.NewProc("MsgWaitForMultipleObjectsEx")

// waitMessage 等到有消息，最多等 d。
func waitMessage(d time.Duration) {
	const allInput, alsoQueued = 0x04FF, 0x0004 // QS_ALLINPUT、MWMO_INPUTAVAILABLE
	_, _, _ = msgWait.Call(0, 0, uintptr(d.Milliseconds()), allInput, alsoQueued)
}

// nudgeDrag 给正在拖放的那个线程补一条「鼠标动了」，位置是鼠标现在在的地方。不碰真的鼠标。
func nudgeDrag(thread uint32, held bool) {
	info := struct {
		size, flags                                 uint32
		active, focus, capture, menu, moving, caret uintptr
		box                                         w32.RECT
	}{}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := getGUIThread.Call(uintptr(thread), uintptr(unsafe.Pointer(&info))); ok == 0 || info.capture == 0 {
		return
	}
	x, y, _ := w32.GetCursorPos()
	x, y, _ = w32.ScreenToClient(info.capture, x, y)
	keys := uintptr(0)
	if held {
		keys = leftDown
	}
	w32.PostMessage(info.capture, w32.WM_MOUSEMOVE, keys, uintptr(uint16(x))|uintptr(uint16(y))<<16)
	runtime.KeepAlive(&info)
}
