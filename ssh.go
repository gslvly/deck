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
// bridge 指定用那头的哪个 deck；空的就用自带的。
func connectScript(bridge string, b *Bundle) string {
	if bridge != "" {
		return loginRun(remotePath(bridge))
	}
	return b.check() + loginRun(deckPath)
}

// loginRun 经登录 shell 起 bridge，格式化时才找得到 node、gofmt。
func loginRun(deck string) string {
	return `exec "${SHELL:-/bin/sh}" -lc ` + shQuote("exec "+deck+" bridge --keep")
}

// remotePath 把 ~/ 开头的路径写成 shell 认得的样子，其余的整个引起来。
func remotePath(p string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return `"$HOME"/` + shQuote(rest)
	}
	return shQuote(p)
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
