package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// moveInto 把 srcs（文件或文件夹）移到 dir 里，返回移过去以后的完整路径。是符号链接就只移链接。
// 从不覆盖，也不改名：有重名的就说一声。先都看一遍，有一个不行就一个也不移。
func moveInto(home string, srcs []string, dir string) (copyResult, error) {
	res := copyResult{Paths: []string{}}
	dir = expandPath(home, dir)
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return res, err
	}
	if st, err := os.Stat(real); err != nil || !st.IsDir() {
		return res, fmt.Errorf("%s 不是文件夹", dir)
	}
	from := make([]string, len(srcs))
	for i, src := range srcs {
		full := expandPath(home, src)
		from[i] = full
		name := filepath.Base(full)
		if precious(home, full) {
			return res, fmt.Errorf("不能移动 %s", full)
		}
		st, err := os.Lstat(full)
		if err != nil {
			return res, fmt.Errorf("%s 已经不在了", full)
		}
		up, err := filepath.EvalSymlinks(filepath.Dir(full))
		if err != nil {
			return res, err
		}
		if up == real {
			return res, fmt.Errorf("%s 已经在这个文件夹里了", name)
		}
		if st.IsDir() && strings.HasPrefix(real+"/", filepath.Join(up, name)+"/") {
			return res, fmt.Errorf("不能把文件夹 %s 移到它自己里面", name)
		}
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return res, fmt.Errorf("「%s」里已经有 %s，没有移动", filepath.Base(dir), name)
		}
	}
	for _, full := range from {
		to := filepath.Join(dir, filepath.Base(full))
		if err := move(full, to); err != nil {
			return res, fmt.Errorf("%s 没移完：%w", filepath.Base(full), err)
		}
		res.Paths = append(res.Paths, to)
	}
	return res, nil
}

// precious 是不可能想删、想移走的：根目录、家目录和它的上级、整个 Windows 盘。
func precious(home, full string) bool {
	return strings.HasPrefix(home+"/", strings.TrimRight(full, "/")+"/") || full == "/mnt" || (onWindowsDisk(full) && len(full) == len("/mnt/c"))
}
