// Package system 和操作系统打交道：剪贴板、开机自启、右键菜单、提示框、日志。
package system

import (
	"io"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

const logLimit = 1 << 20 // 写到这么大就换一个，旧的留一份

// LogFile 是设置旁边的 deck.log：记连接为什么断、哪里出错。不记终端内容、打的字和密码。
type LogFile struct {
	path string

	mu   sync.Mutex
	file *os.File
	size int64
}

// StartLog 让 log 和 Wails 的报错都写进 path，返回给 Wails 用的。写不了就算了，不能因为它打不开程序。
func StartLog(path string) *slog.Logger {
	f := &LogFile{path: path}
	log.SetOutput(io.MultiWriter(f, os.Stderr)) // 窗口程序没有 stderr，会写失败，所以放后面
	return slog.New(slog.NewTextHandler(f, &slog.HandlerOptions{Level: slog.LevelWarn}))
}

func (l *LogFile) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil && l.size+int64(len(p)) > logLimit {
		_ = l.file.Close()
		l.file = nil
		_ = os.Rename(l.path, l.path+".old")
	}
	if l.file == nil && l.open() != nil {
		return len(p), nil
	}
	n, err := l.file.Write(p)
	l.size += int64(n)
	return n, err
}

func (l *LogFile) open() error {
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	l.file, l.size = f, 0
	if st, err := f.Stat(); err == nil {
		l.size = st.Size()
	}
	return nil
}
