package window

import "testing"

func TestFocusRule(t *testing.T) {
	var r focusRule
	own, pass, later := focusStep{skipWails: true, later: true}, focusStep{}, focusStep{later: true}
	for _, c := range []struct {
		name     string
		msg      uint32
		wParam   uintptr
		fromPage bool
		want     focusStep
	}{
		{"切到前台", wmActivate, 1, false, own},
		{"点窗口切到前台", wmActivate, 2, false, own},
		{"最小化着被激活", wmActivate, 1 | 1<<16, false, own},
		{"切走", wmActivate, 0, false, pass},
		{"最小化着切走", wmActivate, 1 << 16, false, pass},
		{"激活后窗口拿到焦点", wmSetFocus, 0, false, own},
		{"从网页里按 Tab 出来", wmSetFocus, 0, true, pass},
		{"开始拖窗口", wmEnterSizeMove, 0, false, pass},
		{"拖窗口时焦点被拿出来", wmSetFocus, 0, true, own},
		{"拖完", wmExitSizeMove, 0, false, later},
		{"拖完以后再按 Tab 出来", wmSetFocus, 0, true, pass},
		{"无关的消息", 0x000F, 1, false, pass},
	} {
		if got := r.next(c.msg, c.wParam, c.fromPage); got != c.want {
			t.Errorf("%s：得到 %+v，应该是 %+v", c.name, got, c.want)
		}
	}
}
