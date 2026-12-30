package main

import (
	"path/filepath"
	"slices"
	"strings"
)

// 空终端：shell 停在提示符上，里面什么都没剩。右下角入口的列表不列它。
// 宁可多列，不能漏：挂起的（Ctrl+Z）、放到后台的、包在脚本里的程序都算剩着；问不清楚的也不算空。

var plainShells = []string{"bash", "zsh", "fish", "sh", "dash", "ash", "ksh"}

// promptHelpers 是 shell 的提示符自己在后台开着的，不是用户的程序。
var promptHelpers = []string{"gitstatusd"}

// emptyOnes 挑出空的。先看前台，停在提示符上的才去翻进程。
func emptyOnes(list []*ptySession) []*ptySession {
	list = slices.DeleteFunc(list, func(s *ptySession) bool { return !s.atPrompt() })
	if len(list) == 0 {
		return nil
	}
	shells := make([]int, len(list))
	for i, s := range list {
		shells[i] = s.pid
	}
	inside := procsUnder(shells)
	return slices.DeleteFunc(list, func(s *ptySession) bool { return !s.bare(inside[s.pid]) })
}

// atPrompt 看前台是不是一个在等人打字的 shell。
func (s *ptySession) atPrompt() bool {
	fg := s.foregroundPgid()
	if s.crew != nil || fg <= 0 || !s.plainShell(fg) {
		return false
	}
	if s.ReadsKeys() {
		return true
	}
	comm, _ := procCommand(fg)
	return comm == "sh" || comm == "dash" // 它们停在提示符上时也按行输入
}

// bare 看终端里的这些进程是不是只有 shell。
func (s *ptySession) bare(inside []int) bool {
	if !slices.Contains(inside, s.pid) { // 没问到
		return false
	}
	return !slices.ContainsFunc(inside, func(pid int) bool {
		return !s.plainShell(pid) && !promptHelper(pid) && !isProcMissingOrZombie(pid)
	})
}

// plainShell 看进程是不是给人打字用的 shell。带着脚本或命令的不是。
func (s *ptySession) plainShell(pid int) bool {
	comm, argv := procCommand(pid)
	if len(argv) == 0 || comm != s.shellName && !slices.Contains(plainShells, comm) {
		return false
	}
	return !slices.ContainsFunc(argv[1:], func(a string) bool { return !strings.HasPrefix(a, "-") })
}

func promptHelper(pid int) bool {
	_, argv := procCommand(pid)
	return len(argv) > 0 && slices.ContainsFunc(promptHelpers, func(name string) bool {
		return strings.HasPrefix(filepath.Base(argv[0]), name)
	})
}
