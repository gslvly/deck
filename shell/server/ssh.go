package server

import (
	"io"
	"os/exec"

	"deckweb/shell/proc"
)

// SSH 用系统的 ssh 在另一台机器上跑命令，密钥、端口、跳板机都照 ~/.ssh/config。
// 在 Deck 里添加的服务器不走这里，见 Direct。
type SSH struct{ Host string }

// 不能停下来问密码，窗口程序没地方输。断网 15 秒左右就能发现。
var sshOptions = []string{"-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "ServerAliveInterval=5", "-o", "ServerAliveCountMax=3", "--"}

func (s SSH) Start(script string, said io.Writer) (*proc.Proc, error) {
	return proc.StartCmd(s.command(script), said)
}

func (s SSH) command(script string) *exec.Cmd {
	args := append(append([]string{}, sshOptions...), s.Host, proc.InShell(script))
	cmd := exec.Command("ssh", args...)
	proc.HideConsole(cmd)
	return cmd
}
