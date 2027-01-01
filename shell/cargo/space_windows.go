package cargo

import "golang.org/x/sys/windows"

// diskFree 是 dir 所在的盘还能写多少字节。
func diskFree(dir string) (left uint64, err error) {
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	err = windows.GetDiskFreeSpaceEx(name, &left, nil, nil)
	return left, err
}
