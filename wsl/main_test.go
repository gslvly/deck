package main

import (
	"os"
	"runtime"
	"testing"
)

func TestMain(m *testing.M) {
	// 测试程序自己冒充 deck：转接端靠它起常驻进程，工人的终端靠它换成 claude
	if len(os.Args) > 1 && (os.Args[1] == "bridge" || os.Args[1] == "hire") {
		if build := os.Getenv("DECK_TEST_BUILD"); build != "" { // 冒充另一个版本
			ownBuild = func() string { return build }
		}
		main()
		return
	}
	if runtime.GOOS == "darwin" {
		// 默认的临时目录路径太长，放不下 socket（最多 104 字节），而且本身是个链接
		_ = os.Setenv("TMPDIR", "/private/tmp")
	}
	os.Exit(m.Run())
}
