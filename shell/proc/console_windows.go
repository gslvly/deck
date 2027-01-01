package proc

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// HideConsole 让命令行程序不弹黑窗口。
func HideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
