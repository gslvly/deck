package window

import (
	"testing"
	"time"
)

func TestEntranceAlpha(t *testing.T) {
	if a, b := entranceAlpha(-time.Second), entranceAlpha(0); a != 0 || b != 0 {
		t.Fatalf("一开始应该看不见：%d、%d", a, b)
	}
	last := byte(0)
	for p := time.Duration(0); p < entranceTime; p += 5 * time.Millisecond {
		a := entranceAlpha(p)
		if a < last {
			t.Fatalf("%v 时反而变淡了：%d → %d", p, last, a)
		}
		last = a
	}
	if a, b := entranceAlpha(entranceTime), entranceAlpha(time.Hour); a != 255 || b != 255 {
		t.Fatalf("到点应该完全不透明：%d、%d", a, b)
	}
}
