package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	clipMark = "-clip-" // 子目录名字里带这个的，是给剪贴板备的
	clipKeep = 24 * time.Hour
)

// ForClipboard 返回能交给 Windows 程序读的路径。它们读不了 WSL 里的符号链接，要给原始文件；
// 原始文件不叫这个名字时，就按链接的名字备一份，粘贴出来名字才不变。文件夹可能很大，不备，直接给原始的。
func (t Trash) ForClipboard(p string) (string, error) {
	full := expandPath(t.home, p)
	real, err := filepath.EvalSymlinks(full)
	if err != nil {
		return "", fmt.Errorf("复制不了 %s：文件不在了，或是链接指向的文件不在了", filepath.Base(full))
	}
	st, err := os.Stat(real)
	if err != nil {
		return "", err
	}
	if st.IsDir() || filepath.Base(real) == filepath.Base(full) {
		return real, nil
	}
	now := time.Now()
	t.Clean(now) // 以前备的过了一天就不要了
	if err := os.MkdirAll(t.dir, 0o700); err != nil {
		return "", err
	}
	holder, err := os.MkdirTemp(t.dir, now.Format(trashStamp)+clipMark)
	if err != nil {
		return "", err
	}
	to := filepath.Join(holder, filepath.Base(full))
	if err := copyTree(real, to); err != nil {
		_ = os.RemoveAll(holder)
		return "", fmt.Errorf("复制不了 %s：%w", filepath.Base(full), err)
	}
	return to, nil
}

// keepFor 是临时目录里的一个子目录要留多久。
func keepFor(name string) time.Duration {
	if mark := name[len(trashStamp):]; strings.HasPrefix(mark, clipMark) || strings.HasPrefix(mark, stageMark) {
		return clipKeep
	}
	return trashKeep
}
