package main

import (
	"io/fs"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// 写全路径，只用系统自带的：PATH 里排在前面的可能是 Homebrew 的 GNU 版，参数不一样。
const (
	cpTool = "/bin/cp"
	mvTool = "/bin/mv"
)

// copyTree 用 cp 复制到还不存在的 dst：保留修改时间和里面的符号链接；src 自己是链接时复制它指向的内容。
// 不用 cp -p 保留时间：它会把「不许删除」的 ACL 和锁定标记也带过来，「下载」这样的文件夹，副本就删不掉了。
func copyTree(src, dst string) error {
	if err := runFileTool(cpTool, "-RH", "--", src, dst); err != nil {
		return err
	}
	copyTimes(src, dst)
	return nil
}

// copyTimes 把 src 里每一项的修改时间照搬到 dst。内容已经复制好了，个别的改不了就算了。
func copyTimes(src, dst string) {
	root, err := filepath.EvalSymlinks(src)
	if err != nil {
		return
	}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		st, err := d.Info()
		if err != nil {
			return nil
		}
		at, err := unix.TimeToTimespec(st.ModTime())
		if err != nil {
			return nil
		}
		to := filepath.Join(dst, strings.TrimPrefix(p, root))
		_ = unix.UtimesNanoAt(unix.AT_FDCWD, to, []unix.Timespec{at, at}, unix.AT_SYMLINK_NOFOLLOW)
		return nil
	})
}

// move 用 mv 移到还不存在的 to；不在同一块盘上时，mv 会先全部复制过去再删原来的。
func move(from, to string) error { return runFileTool(mvTool, "--", from, to) }
