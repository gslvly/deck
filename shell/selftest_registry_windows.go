package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// launch 照注册表里的命令启动一次：新进程应该把参数转给这边，然后自己退出。
func launch(command string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: command}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("照注册表里的命令启动失败：%w", err)
	}
	return nil
}
