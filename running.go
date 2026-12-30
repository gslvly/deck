package main

import "slices"

// reported 是 bridge 说的终端里的情况，用来分清「空着」「开着」和「在干活」。
type reported struct {
	Status string `json:"status"` // 程序自己报的（OSC 7501），没报过是空
	Keys   bool   `json:"keys"`   // 程序自己在接按键：停在提示符上的 shell、智能体的界面
	Empty  bool   `json:"empty"`  // 停在提示符上，里面什么都没剩，见 wsl/empty.go
}

var shells = []string{"bash", "zsh", "fish", "sh", "dash"}

// running 看会话是不是真的在运行。
// 智能体开着不算，它自己说在干活才算：后台命令、子代理没跑完时，它也说在干活。普通程序没退出就算。
func (x *Session) running() bool {
	switch {
	case !x.Busy:
		return false
	case x.Status != "":
		return x.Status == "working"
	case !x.Keys: // 正在跑的脚本，还有 claude -p 这种跑完就退的
		return true
	case slices.Contains(shells, x.Fg): // 停在提示符上
		return false
	case x.Agent: // 不会报状态的智能体，只能看有没有输出
		return !x.Quiet
	}
	return true
}

// vacant 看会话是不是空终端，右下角入口的列表不列它。有事找人、还算在运行的照样列，不然数目和小条上说的对不上。
// 服务器上还在跑旧版 deck 的不会报 Empty，就一直列着。
func (x *Session) vacant() bool {
	return x.Empty && x.Role == "" && x.Alert == nil && !x.running()
}
