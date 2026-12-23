package main

import (
	"errors"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// tail 只留最后 4 KB，出错时用来说明原因。
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if n := len(t.buf) - 4<<10; n > 0 {
		t.buf = append([]byte(nil), t.buf[n:]...)
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.buf))
}

// lastLine 是最后一行，ssh 和 shell 都把真正的原因写在那里。
func lastLine(s string) string {
	s = strings.TrimSpace(s)
	return strings.TrimSpace(s[strings.LastIndexByte(s, '\n')+1:])
}

// runQuiet 运行到结束，失败时用它自己说的原因。
func runQuiet(cmd *exec.Cmd) error {
	var said tail
	cmd.Stderr = &said
	cmd.WaitDelay = time.Second
	return because(cmd.Run(), &said)
}

func because(err error, said *tail) error {
	if why := lastLine(said.String()); err != nil && why != "" {
		return errors.New(why)
	}
	return err
}
