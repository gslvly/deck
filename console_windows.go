package main

import (
	"os/exec"
	"syscall"
)

// hideConsole 让命令行程序不弹黑窗口。
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
