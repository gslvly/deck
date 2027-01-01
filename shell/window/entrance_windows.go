package window

import (
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

var dwmFlush = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmFlush")

// Entrance 让藏着的主窗口淡入。系统里可能关了窗口动画，所以自己做。
//
// 窗口藏起来时停在最后一帧（通常是鼠标正按在红色的叉上），再显示会先露出那一帧。
// 所以先透明地显示，等页面把新的一帧画好再淡入。
type Entrance struct {
	window *application.WebviewWindow
	// Tell 告诉页面该进场了；页面还没连上时返回 false
	Tell func() bool

	playing sync.Mutex
	painted chan struct{}
}

func NewEntrance(w *application.WebviewWindow) *Entrance {
	return &Entrance{window: w, Tell: func() bool { return false }, painted: make(chan struct{}, 1)}
}

// Painted 由页面在新的一帧画好后报告。
func (e *Entrance) Painted() {
	select {
	case e.painted <- struct{}{}:
	default:
	}
}

// Play 用 show 把窗口显示出来并淡入。show 返回时窗口已经在了，淡入在后台做完。
func (e *Entrance) Play(show func()) {
	hwnd := uintptr(e.window.NativeWindow())
	if hwnd == 0 || !e.playing.TryLock() {
		show()
		return
	}
	select { // 上次来晚了的不算
	case <-e.painted:
	default:
	}
	application.InvokeSync(func() {
		setLayered(hwnd, true)
		w32.SetLayeredWindowAttributes(hwnd, 0, 0, w32.LWA_ALPHA)
	})
	show()
	go func() {
		defer e.playing.Unlock()
		// 不管中间怎样，最后都要是不透明的
		defer application.InvokeSync(func() { setLayered(hwnd, false) })
		if e.Tell() {
			select {
			case <-e.painted:
			case <-time.After(paintWait):
			}
		}
		for start := time.Now(); ; {
			passed := time.Since(start)
			w32.SetLayeredWindowAttributes(hwnd, 0, entranceAlpha(passed), w32.LWA_ALPHA)
			if passed >= entranceTime {
				return
			}
			if hr, _, _ := dwmFlush.Call(); hr != 0 { // 等屏幕刷新一次
				time.Sleep(10 * time.Millisecond)
			}
		}
	}()
}

func setLayered(hwnd uintptr, on bool) {
	style := uint32(w32.GetWindowLong(hwnd, w32.GWL_EXSTYLE)) &^ w32.WS_EX_LAYERED
	if on {
		style |= w32.WS_EX_LAYERED
	}
	w32.SetWindowLong(hwnd, w32.GWL_EXSTYLE, style)
}
