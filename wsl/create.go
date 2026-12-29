package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// checkName 看名字能不能用来新建、改名。
func checkName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
		return errors.New("名字不能是空的、. 或 ..，也不能有 /")
	}
	return nil
}

// createIn 在 dir 里新建一个空文件或文件夹，返回完整路径。已经有同名的就报错，不动它。
func createIn(home, dir, name string, folder bool) (string, error) {
	if err := checkName(name); err != nil {
		return "", err
	}
	p := filepath.Join(expandPath(home, dir), name)
	var err error
	if folder {
		err = os.Mkdir(p, 0o777)
	} else {
		var f *os.File
		if f, err = os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666); err == nil {
			err = f.Close()
		}
	}
	var pe *fs.PathError
	switch {
	case errors.Is(err, fs.ErrExist):
		return "", fmt.Errorf("这里已经有「%s」了", name)
	case errors.As(err, &pe):
		return "", fmt.Errorf("建不了「%s」：%w", name, pe.Err)
	}
	return p, err
}
