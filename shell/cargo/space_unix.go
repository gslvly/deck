//go:build !windows

package cargo

import "syscall"

// diskFree 是 dir 所在的盘还能写多少字节。
func diskFree(dir string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}
