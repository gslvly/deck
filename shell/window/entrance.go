package window

import "time"

const (
	entranceTime = 260 * time.Millisecond // 淡入多久
	paintWait    = 250 * time.Millisecond // 页面迟迟不说画好了，最多等这么久
)

// entranceAlpha 是淡入到 passed 时窗口有多不透明：先快后慢，到点正好 255。
func entranceAlpha(passed time.Duration) byte {
	left := 1 - min(1, max(0, float64(passed)/float64(entranceTime)))
	return byte(255 * (1 - left*left*left))
}
