package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// 文件预览抽屉里编辑后保存。
type saveResult struct {
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	Mtime int64  `json:"mtime"` // Unix 毫秒，和 read 的一致
	// 磁盘上的文件和调用方读到的不一样（被别处改过，或已删除 = Missing），没有写
	Conflict bool `json:"conflict,omitempty"`
	Missing  bool `json:"missing,omitempty"`
}

// saveFile 把 text 原样写进文件。expectMtime > 0 时先核对磁盘上的 mtime 和大小，
// 和调用方读到的不一致（期间被 AI / 别的编辑器改过、或被删了）就不写，报 conflict，由调用方问用户要不要覆盖；
// expectMtime == 0 表示强制写，文件不存在就新建（父目录必须已存在）。
// 就地覆盖而不是写临时文件再 rename：权限、属主、硬链接都保留，符号链接写到它指向的文件。
func saveFile(home, p, text string, expectMtime, expectSize int64) (saveResult, error) {
	full := expandPath(home, p)
	st, err := os.Stat(full)
	switch {
	case err == nil:
		if st.IsDir() {
			return saveResult{}, fmt.Errorf("%s 是文件夹", full)
		}
		if !st.Mode().IsRegular() {
			return saveResult{}, fmt.Errorf("%s 不是普通文件", full)
		}
		if expectMtime > 0 && (st.ModTime().UnixMilli() != expectMtime || st.Size() != expectSize) {
			return saveResult{Path: full, Size: st.Size(), Mtime: st.ModTime().UnixMilli(), Conflict: true}, nil
		}
	case errors.Is(err, fs.ErrNotExist):
		if expectMtime > 0 {
			return saveResult{Path: full, Conflict: true, Missing: true}, nil
		}
	default:
		return saveResult{}, err
	}

	f, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return saveResult{}, err
	}
	_, werr := f.WriteString(text)
	cerr := f.Close()
	if werr != nil {
		return saveResult{}, werr
	}
	if cerr != nil {
		return saveResult{}, cerr
	}

	st, err = os.Stat(full)
	if err != nil {
		return saveResult{}, err
	}
	return saveResult{Path: full, Size: st.Size(), Mtime: st.ModTime().UnixMilli()}, nil
}
