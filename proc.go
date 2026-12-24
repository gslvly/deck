package main

import (
	"errors"
	"io"
	"os/exec"
	"time"
)

// Proc 是正在跑的一个程序，可能是这台电脑上的进程，也可能在服务器上。
type Proc struct {
	In   io.WriteCloser
	Out  io.Reader
	Wait func() error // 等它结束，要先把 Out 读完
	Kill func()
}

// Launch 起一个程序，它在 stderr 里说的写进 said。
type Launch func(said io.Writer) (*Proc, error)

// Remote 能在服务器上用 sh 跑一段脚本。
type Remote interface {
	Start(script string, said io.Writer) (*Proc, error)
}

// program 每次用 command 给的命令起一个本机的进程。
func program(command func() *exec.Cmd) Launch {
	return func(said io.Writer) (*Proc, error) { return startCmd(command(), said) }
}

func startCmd(cmd *exec.Cmd, said io.Writer) (*Proc, error) {
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = said
	cmd.WaitDelay = time.Second // 它起的别的程序可能还占着 stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &Proc{In: in, Out: out, Wait: cmd.Wait, Kill: func() { _ = cmd.Process.Kill() }}, nil
}

// output 在服务器上跑完一段脚本，返回它打印的。input 可以是空的；失败时用它自己说的原因。
func output(r Remote, script string, input io.Reader) (string, error) {
	var said tail
	p, err := r.Start(script, &said)
	if err != nil {
		return "", err
	}
	fed := make(chan struct{})
	go func() {
		defer close(fed)
		if input != nil {
			_, _ = io.Copy(p.In, input) // 那头中途退出了，原因在 said 里
		}
		_ = p.In.Close()
	}()
	raw, read := io.ReadAll(p.Out)
	err = because(p.Wait(), &said)
	_ = p.In.Close()
	<-fed
	return string(raw), errors.Join(err, read)
}
