package main

import (
	"errors"
	"os"
	"strings"

	"deckweb/shell/system"
)

// 自测时右键菜单写在这里，资源管理器看不到；scripts/verify.ps1 前后都会清一遍
const explorerTestRoot = `Software\DeckWebSelfTest`

// explorerTest 开关右键菜单，读回写了什么，再照着其中的命令真的启动一次。
type explorerTest struct {
	menu *system.ExplorerMenu
	dir  string // 能用来测试的 Windows 文件夹
}

func (t explorerTest) do(op, arg string) (any, error) {
	if t.menu.Root != explorerTestRoot {
		return nil, errors.New("自测不能写真正的右键菜单")
	}
	switch op {
	case "set":
		return nil, t.menu.Set(arg == "on")
	case "old": // 冒充别的程序的菜单，也冒充程序换位置前写的命令
		return nil, system.SetString(explorerTestRoot+arg, "", "old")
	case "refresh":
		return nil, t.menu.Refresh()
	case "read":
		return system.ReadTree(explorerTestRoot), nil
	case "run":
		return nil, t.run(arg)
	case "where": // 自己的当前目录和能用来测试的 Windows 文件夹
		cwd, err := os.Getwd()
		return map[string]string{"cwd": cwd, "dir": t.dir}, err
	}
	return nil, errors.New("没有这个操作：" + op)
}

// run 像资源管理器那样在 folder 上点一下。
func (t explorerTest) run(folder string) error {
	command := system.ReadTree(explorerTestRoot)[`\Directory\shell\`+system.ExplorerVerb+`\command:`]
	if command == "" {
		return errors.New("注册表里没有命令")
	}
	return launch(strings.ReplaceAll(command, "%V", folder))
}
