package main

import (
	"os/exec"
	"strings"
)

// SSH 在另一台机器上运行命令。用系统的 ssh，密钥、端口、跳板机都照 ~/.ssh/config。
type SSH struct {
	Host   string
	Bridge string // 指定用那头的哪个 deck；空的就用自带的，见 Bundle
}

// 不能停下来问密码，窗口程序没地方输。断网 15 秒左右就能发现。
var sshOptions = []string{"-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "ServerAliveInterval=5", "-o", "ServerAliveCountMax=3", "--"}

// Command 在那头用 sh 运行 script。不管用户的登录 shell 是哪种，写法都一样。
func (s SSH) Command(script string) *exec.Cmd {
	args := append(append([]string{}, sshOptions...), s.Host, "exec sh -c "+shQuote(script))
	cmd := exec.Command("ssh", args...)
	hideConsole(cmd)
	return cmd
}

// Connect 起那头的 bridge。自带的和那头的不一样时不起，回一条 need 事件，装好再来。
func (s SSH) Connect(b *Bundle) *exec.Cmd {
	if s.Bridge != "" {
		return s.Command(loginRun(remotePath(s.Bridge)))
	}
	return s.Command(b.check() + `[ -x "$d" ] || { echo "服务器上没有 $d" >&2; exit 127; }; ` + loginRun(deckPath))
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
