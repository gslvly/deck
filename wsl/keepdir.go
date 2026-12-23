package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

const (
	keepSock   = "keep.sock"   // 转接端连常驻进程
	signalSock = "signal.sock" // hook 和 deck open 用；名字固定，常驻进程换了也还是它
	keepLock   = "lock"
)

// defaultKeepDir 固定在 /tmp 下：XDG_RUNTIME_DIR 登出后会被清掉，TMPDIR 每次登录可能不一样。
func defaultKeepDir() string { return "/tmp/deck-" + strconv.Itoa(os.Getuid()) }

// makeKeepDir 建好这个文件夹。/tmp 谁都能写，已经有的要核对是自己的、别人进不来，免得连到别人的进程上。
func makeKeepDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !st.IsDir() || !ok || int(sys.Uid) != os.Getuid() || st.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s 不能用：要是自己的文件夹，权限 700，别人进不来", dir)
	}
	return nil
}

// lockKeepDir 拿住锁，起常驻进程和它退出时都要拿，同一时间只有一个。
func lockKeepDir(dir string) (unlock func(), err error) {
	f, err := os.OpenFile(filepath.Join(dir, keepLock), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() { _ = f.Close() }, nil
}
