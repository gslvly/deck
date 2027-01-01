package main

import (
	"errors"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "bridge":
		err = runBridge(os.Args[2:])
	case "hook":
		err = runHook(os.Args[2:], os.Stdin, os.Getenv)
	case "open":
		err = runOpen(os.Args[2:], os.Getenv)
	case "task":
		err = runTask(os.Args[2:], os.Stdin, os.Stdout, os.Getenv)
	case "crew":
		err = runCrew(os.Args[2:], os.Stdin, os.Stdout, os.Getenv)
	case "hire":
		err = runHire(os.Environ())
	case "setup":
		err = runSetup(os.Args[2:], os.Stdout, os.Getenv)
	case "-h", "--help", "help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "未知子命令：%s\n", os.Args[1])
		usage()
		os.Exit(2)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		var no unfit
		if errors.As(err, &no) {
			os.Exit(exitUnfit)
		}
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `用法: deck <子命令> [参数]

子命令:
  bridge [--socket <path>]   启动桥接进程（stdin/stdout JSON 协议）
  bridge --keep[=<目录>]     同上，但断开后终端留着，再连上接着用（经 SSH 连接时用）
  bridge --keep --upgrade    同上，常驻的是另一份 deck 时换掉它，里面的终端会结束
  hook [event]               接收 Claude Code hook stdin 并转发信号到 bridge
  open [dir]                 在 Deck 中打开指定目录（默认当前目录）
  task <命令>                看各个工作台、派工人干活，只有 Deck 里的秘书能用
  setup [--uninstall]        合并/卸载 Claude Code hooks 到 ~/.claude/settings.json`)
}
