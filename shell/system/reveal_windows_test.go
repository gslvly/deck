package system

import (
	"path/filepath"
	"testing"
)

// 不存在的要报错，不能让资源管理器打开别的地方。存在的会真的弹窗口，不在这里测
func TestRevealMissing(t *testing.T) {
	for _, folder := range []bool{true, false} {
		if Reveal(filepath.Join(t.TempDir(), "没有 这个"), folder) == nil {
			t.Error("没报错")
		}
	}
}
