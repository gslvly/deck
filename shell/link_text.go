package main

import (
	"fmt"
	"strings"

	"deckweb/shell/proc"
)

// 没连上时给人看的说明。

func staleText(host string, sessions, ended int) string {
	var left []string
	if sessions > 0 {
		left = append(left, fmt.Sprintf("%d 个开着的终端", sessions))
	}
	if ended > 0 {
		left = append(left, fmt.Sprintf("%d 个工人没交回的结果", ended))
	}
	text := host + " 上跑着的还是旧版 deck，要升级才能接着用。"
	if len(left) > 0 {
		text += "升级会结束旧的，里面有 " + strings.Join(left, "、") + "。"
	}
	return text
}

func connecting(host string) string {
	if host == "" {
		return "正在启动。"
	}
	return "正在连接 " + host + "。"
}

func pausedText(host string, keep bool) string {
	if keep {
		return "已断开 " + host + "，终端还在上面跑着。"
	}
	return "没有连接 " + host + "。"
}

func lostText(host, reason string, was, keep bool) string {
	text := "连不上 " + host + "，"
	switch {
	case keep:
		text = "和 " + host + " 的连接断了，终端还在上面跑着，"
	case was:
		text = "和 " + host + " 的连接断了，终端都已结束，"
	}
	text += "正在重新连接。"
	if why := proc.LastLine(reason); why != "" {
		text += "（" + why + "）"
	}
	return text
}
