package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/windows/registry"
)

// readTree 列出 root 下所有的值，键是「相对路径:值名」；二进制的写成十六进制。
func readTree(root string) map[string]string {
	values := map[string]string{}
	var walk func(path string)
	walk = func(path string) {
		k, err := registry.OpenKey(registry.CURRENT_USER, root+path, registry.READ)
		if err != nil {
			return
		}
		defer k.Close()
		names, _ := k.ReadValueNames(0)
		for _, name := range names {
			value, _, err := k.GetStringValue(name)
			if err != nil {
				raw, _, _ := k.GetBinaryValue(name)
				value = hex.EncodeToString(raw)
			}
			values[path+":"+name] = value
		}
		subs, _ := k.ReadSubKeyNames(0)
		for _, sub := range subs {
			walk(path + `\` + sub)
		}
	}
	walk("")
	return values
}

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
