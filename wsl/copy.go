package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// copyResult 是粘贴出来的文件和文件夹的完整路径。
type copyResult struct {
	Paths []string `json:"paths"`
}

// copyInto 把 srcs（文件或文件夹）复制到 dir 里。从不覆盖：重名的另起名字，叫「名字 - 副本」。
func copyInto(home string, srcs []string, dir string) (copyResult, error) {
	return putInto(home, srcs, dir, copyTree)
}

// putInto 把 srcs 一个个放进 dir，怎么放由 put 定：to 是还没人占用的位置。
func putInto(home string, srcs []string, dir string, put func(from, to string) error) (copyResult, error) {
	res := copyResult{Paths: []string{}}
	dir = expandPath(home, dir)
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return res, err
	}
	if st, err := os.Stat(real); err != nil || !st.IsDir() {
		return res, fmt.Errorf("%s 不是文件夹", dir)
	}
	// 先都看一遍，有问题就一个也不复制
	isDir := make([]bool, len(srcs))
	for i, src := range srcs {
		from, err := filepath.EvalSymlinks(src)
		if err != nil {
			return res, fmt.Errorf("找不到要复制的 %s", src)
		}
		st, err := os.Stat(from)
		if err != nil {
			return res, err
		}
		isDir[i] = st.IsDir()
		if isDir[i] && strings.HasPrefix(real+"/", strings.TrimRight(from, "/")+"/") {
			return res, fmt.Errorf("不能把文件夹 %s 粘贴到它自己里面", filepath.Base(src))
		}
	}
	for i, src := range srcs {
		dst := freeName(dir, filepath.Base(src), isDir[i])
		if err := put(src, dst); err != nil {
			return res, fmt.Errorf("%s 没复制完：%w", filepath.Base(src), err)
		}
		res.Paths = append(res.Paths, dst)
	}
	return res, nil
}

// copyTree 用 cp 复制到还不存在的 dst：保留修改时间和里面的符号链接；src 自己是链接时复制它指向的内容。
func copyTree(src, dst string) error {
	args := []string{"-RHT", "--preserve=timestamps"}
	if onWindowsDisk(src) {
		// Windows 盘上的文件看起来都是可执行的，不能带过来
		args = append(args, "--no-preserve=mode")
	}
	return runFileTool("cp", append(args, "--", src, dst)...)
}

// onWindowsDisk 报告路径是不是在 /mnt/c 这样的 Windows 盘上。
func onWindowsDisk(p string) bool {
	rest, ok := strings.CutPrefix(p, "/mnt/")
	return ok && rest != "" && (len(rest) == 1 || rest[1] == '/')
}

// freeName 在 dir 里找一个没被占用的名字：a.txt、a - 副本.txt、a - 副本 (2).txt……
func freeName(dir, name string, isDir bool) string {
	ext := filepath.Ext(name)
	if isDir || ext == name { // .env 这样的整个是名字
		ext = ""
	}
	stem := strings.TrimSuffix(name, ext)
	for n := 0; ; n++ {
		switch {
		case n == 1:
			name = stem + " - 副本" + ext
		case n > 1:
			name = fmt.Sprintf("%s - 副本 (%d)%s", stem, n, ext)
		}
		p := filepath.Join(dir, name)
		if _, err := os.Lstat(p); err != nil {
			return p
		}
	}
}
