package proc

import (
	"errors"
	"strings"
	"sync"
)

// Tail 只留最后 4 KB，出错时用来说明原因。
type Tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *Tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if n := len(t.buf) - 4<<10; n > 0 {
		t.buf = append([]byte(nil), t.buf[n:]...)
	}
	return len(p), nil
}

func (t *Tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.buf))
}

// LastLine 是最后一行，ssh 和 shell 都把真正的原因写在那里。
func LastLine(s string) string {
	s = strings.TrimSpace(s)
	return strings.TrimSpace(s[strings.LastIndexByte(s, '\n')+1:])
}

func Because(err error, said *Tail) error {
	if why := LastLine(said.String()); err != nil && why != "" {
		return errors.New(why)
	}
	return err
}
