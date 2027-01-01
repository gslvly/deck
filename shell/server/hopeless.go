package server

import (
	"strings"

	"deckweb/shell/proc"
)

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

// Hopeless 看是不是再试也没用。只看最后一行，前面可能是无关的警告。
func Hopeless(reason string) bool { return Explain(reason) != "" }

func Explain(reason string) string {
	why := proc.LastLine(reason)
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
