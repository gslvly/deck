package main

import (
	"os"
	"testing"
)

// macOS 默认的临时目录路径太长，放不下 socket（最多 104 字节），而且本身是个链接。
func TestMain(m *testing.M) {
	_ = os.Setenv("TMPDIR", "/private/tmp")
	os.Exit(m.Run())
}
