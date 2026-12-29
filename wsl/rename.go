package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// renameTo 给一个文件或文件夹改名，还在原来的文件夹里，返回改完的完整路径。是符号链接就只改链接。从不覆盖。
func renameTo(home, p, name string) (string, error) {
	if err := checkName(name); err != nil {
		return "", err
	}
	full := expandPath(home, p)
	dir, old := filepath.Split(full)
	if precious(home, full) {
		return "", fmt.Errorf("不能给 %s 改名", full)
	}
	st, err := os.Lstat(full)
	if err != nil {
		return "", fmt.Errorf("%s 已经不在了", full)
	}
	to := filepath.Join(dir, name)
	if there, err := os.Lstat(to); err == nil && (!os.SameFile(st, there) || listed(dir, name)) {
		return "", fmt.Errorf("这里已经有「%s」了", name)
	}
	if err := os.Rename(full, to); err != nil {
		var le *os.LinkError
		if errors.As(err, &le) {
			err = le.Err
		}
		return "", fmt.Errorf("改不了「%s」的名字：%w", old, err)
	}
	return to, nil
}

// listed 报告 dir 里是不是真有叫 name 的。Windows 盘和 macOS 不分大小写，
// 把 a 改成 A 时，按 A 去找，找到的是 a 自己，不算重名。
func listed(dir, name string) bool {
	ents, err := os.ReadDir(dir)
	return err != nil || slices.ContainsFunc(ents, func(e os.DirEntry) bool { return e.Name() == name })
}
