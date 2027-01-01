package main

import (
	"io"
	"os/exec"
	"strings"
)

// SSH 用系统的 ssh 在另一台机器上跑命令，密钥、端口、跳板机都照 ~/.ssh/config。
// 在 Deck 里添加的服务器不走这里，见 Direct。
type SSH struct{ Host string }

// 不能停下来问密码，窗口程序没地方输。断网 15 秒左右就能发现。
var sshOptions = []string{"-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "ServerAliveInterval=5", "-o", "ServerAliveCountMax=3", "--"}

func (s SSH) Start(script string, said io.Writer) (*Proc, error) {
	return startCmd(s.command(script), said)
}

func (s SSH) command(script string) *exec.Cmd {
	args := append(append([]string{}, sshOptions...), s.Host, inShell(script))
	cmd := exec.Command("ssh", args...)
	hideConsole(cmd)
	return cmd
}

// inShell 让那头用 sh 运行 script。不管用户的登录 shell 是哪种，写法都一样。
func inShell(script string) string { return "exec sh -c " + shQuote(script) }

// connectScript 起那头的 bridge。自带的和那头的不一样时不起，回一条 need 事件，装好再来。
// 装好了，常驻着的还是旧的那份、里面又有终端，就回一条 stale；upgrade 是用户点了升级，结束它换成新的。
func connectScript(b *Bundle, upgrade bool) string { return b.check() + loginRun(deckPath, upgrade) }

// loginRun 经登录 shell 起 bridge，格式化时才找得到 node、gofmt。
func loginRun(deck string, upgrade bool) string {
	run := "exec " + deck + " bridge --keep"
	if upgrade {
		run += " --upgrade"
	}
	return `exec "${SHELL:-/bin/sh}" -lc ` + shQuote(run)
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
