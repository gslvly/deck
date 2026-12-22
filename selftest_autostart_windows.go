package main

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

// 自测时启动项写在这里，系统不会去读；scripts/verify.ps1 前后都会清一遍。
// 和右键菜单的分开放：几部分自测同时跑，清的时候不能清掉对方的
const autoStartTestRoot = `Software\DeckWebSelfTest-autostart`

// autoStartTest 开关自启，冒充任务管理器和别的程序，再照着写下的命令真的启动一次。
type autoStartTest struct{ auto *AutoStart }

func (t autoStartTest) do(op, arg string) (any, error) {
	if t.auto.root != autoStartTestRoot {
		return nil, errors.New("自测不能写真正的启动项")
	}
	switch op {
	case "set":
		return nil, t.auto.Set(arg == "on")
	case "enabled":
		return t.auto.Enabled(), nil
	case "refresh":
		return nil, t.auto.Refresh()
	case "read":
		return readTree(autoStartTestRoot), nil
	case "others": // 别的程序的启动项，一个还被禁用了
		return nil, errors.Join(
			setString(t.auto.run(), "Deck", "old"),
			setString(t.auto.run(), "Other", "other"),
			t.approve("Other", 3))
	case "old": // 程序换位置前写的命令
		return nil, setString(t.auto.run(), autoStartName, "old")
	case "disable": // 在任务管理器里禁用、启用
		return nil, t.approve(autoStartName, 3)
	case "enable":
		return nil, t.approve(autoStartName, 2)
	case "run":
		command := readTree(autoStartTestRoot)[`\Run:`+autoStartName]
		if command == "" {
			return nil, errors.New("注册表里没有命令")
		}
		return nil, launch(command)
	}
	return nil, errors.New("没有这个操作：" + op)
}

func (t autoStartTest) approve(name string, state byte) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, t.auto.approved(), registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetBinaryValue(name, append([]byte{state}, make([]byte, 11)...))
}
