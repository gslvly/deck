package window

// Windows 消息号，放这里是为了能在 Linux 上单测。
const (
	wmActivate      = 0x0006
	wmSetFocus      = 0x0007
	wmEnterSizeMove = 0x0231
	wmExitSizeMove  = 0x0232
)

type focusStep struct {
	skipWails bool // 不让 Wails 处理，只走系统默认的
	later     bool // 等这一串消息处理完，再把焦点交给网页
}

// focusRule 决定窗口拿到焦点时怎么办。
//
// Wails 在窗口激活到一半时就把焦点塞进 WebView2，输入法会因此接到错的地方：
// 候选框跑到屏幕左上角，拼音也进不了网页（wailsapp/wails#6595）。所以这几步不让它做，晚一点自己来。
// 等 Wails 合并了 #6596 就可以把 focusguard 整个删掉。
type focusRule struct {
	moving bool // 正在拖动窗口或改大小
}

// next 看一条消息。fromPage：焦点是从这个窗口自己的网页里出来的。
func (r *focusRule) next(msg uint32, wParam uintptr, fromPage bool) focusStep {
	switch msg {
	case wmActivate:
		if wParam&0xffff != 0 {
			return focusStep{skipWails: true, later: true}
		}
	case wmSetFocus:
		// 从网页里按 Tab 出来的，Wails 有自己的一套，不管；拖窗口时 Wails 也会把焦点拿出来，那个要还回去
		if !fromPage || r.moving {
			return focusStep{skipWails: true, later: true}
		}
	case wmEnterSizeMove:
		r.moving = true
	case wmExitSizeMove:
		r.moving = false
		return focusStep{later: true}
	}
	return focusStep{}
}
