package main

import (
	"fmt"
	"strings"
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
	if why := lastLine(reason); why != "" {
		text += "（" + why + "）"
	}
	return text
}

// 再试也没用的几种，等用户处理好了自己点「重新连接」。一直试登录还可能被服务器封掉。
// 说明是空的就用原话。
var hopelessSigns = []struct{ sign, text string }{
	{"Permission denied", "登录不了。只支持密钥和 ssh-agent，先确认在终端里 ssh 不用输密码就能进去。"},
	{"Too many authentication", "登录不了，试的密钥太多。在 ~/.ssh/config 里给它写明用哪个密钥。"},
	{"Host key verification failed", "还没确认过它的主机密钥，或者密钥变了。先在终端里 ssh 一次。"},
	{"登录不了：", ""}, // 这几句是 Direct 说的
	{"读不了密钥", ""},
	{"取不出存着的密码", ""},
	{"服务器的指纹", ""},
	{"从 Deck 里移除了", ""},
	{"服务器上没有", "上面没有 deck，也没有自带适合它的。先自己编译一个放到 ~/.local/bin/deck。"},
	{"旧的常驻进程", ""},                   // 升级时结束不了它，见 wsl/upgrade.go
	{"o such file or directory", ""}, // 指定的 deck 不在
	{"command not found", ""},
	{"executable file not found", ""}, // 这台电脑上没有 ssh
	{"bad configuration options", ""},
}

// hopeless 看是不是再试也没用。只看最后一行，前面可能是无关的警告。
func hopeless(reason string) bool { return explain(reason) != "" }

func explain(reason string) string {
	why := lastLine(reason)
	for _, h := range hopelessSigns {
		if !strings.Contains(why, h.sign) {
			continue
		}
		if h.text == "" {
			return why
		}
		return h.text
	}
	return ""
}
