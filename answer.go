package main

import "time"

// answer 把卡片上的操作变成按键。允许 = 1，拒绝 = Esc，回复 = 先 Esc 退出审批，再输入文字和回车。
func answer(a Alert, action, text string, write func(string), sleep func(time.Duration)) {
	permission := a.Kind == kindApproval && a.Subtype != "elicitation_dialog"
	switch {
	case action == "approve" && permission:
		write("1")
	case action == "deny" && permission:
		write("\x1b")
	case action == "reply" && text != "":
		if permission {
			write("\x1b")
			sleep(700 * time.Millisecond)
		}
		write(text)
		sleep(150 * time.Millisecond)
		write("\r")
	}
}
