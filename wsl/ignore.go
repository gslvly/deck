package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	ignoreFile = ".gitignore"
	// 仓库特别大、盘特别慢时不等了，当作没有被忽略的，不能耽误列目录
	ignoreTimeout = time.Second
)

// markIgnored 标出被 git 忽略的。问的是 git 自己：各级 .gitignore、全局的规则、已经提交的不算，都由它说了算。
// 没装 git、不在仓库里、git 不认这个仓库时，一个也不标。
func markIgnored(dir string, entries []listEntry) {
	if len(entries) == 0 || !inRepo(dir) {
		return
	}
	var names strings.Builder
	for _, e := range entries {
		names.WriteString("./" + e.Name + "\x00") // 冒号开头的名字，不加 ./ 会被当成特殊写法
	}
	ctx, cancel := context.WithTimeout(context.Background(), ignoreTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "check-ignore", "-z", "--stdin")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(names.String())
	cmd.WaitDelay = 100 * time.Millisecond
	out, err := cmd.Output()
	if err != nil { // 一个都没忽略时也算出错，退出码是 1
		return
	}
	ignored := map[string]bool{}
	for name := range strings.SplitSeq(string(out), "\x00") {
		ignored[strings.TrimPrefix(name, "./")] = true
	}
	for i := range entries {
		entries[i].Ignored = ignored[entries[i].Name]
	}
}

// inRepo 往上找 .git。先看一眼再叫 git：多数目录用不着，没装开发工具的 macOS 一叫 git 还会弹窗要装。
func inRepo(dir string) bool {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		up := filepath.Dir(dir)
		if up == dir {
			return false
		}
		dir = up
	}
}
