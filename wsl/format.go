package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const formatTimeout = 20 * time.Second

// Text 为 nil 表示这里没有合适的工具，由界面用自带的
type formatResult struct {
	Text *string `json:"text,omitempty"`
}

// formatText 用文件所在项目自己的工具格式化 text，不碰磁盘上的文件：.go 用 gofmt，别的用项目里装的 prettier。
// 项目配置了 prettier 却没装就报错，不拿默认配置凑合，免得改出一堆不合规矩的地方。
func formatText(ctx context.Context, home, p, text string) (formatResult, error) {
	full := expandPath(home, p)
	dir := filepath.Dir(full)
	if filepath.Ext(full) == ".go" {
		return runFormatter(ctx, dir, text, "gofmt")
	}
	configured := ""
	for d := dir; ; d = filepath.Dir(d) {
		bin := filepath.Join(d, "node_modules/.bin/prettier")
		if st, err := os.Stat(bin); err == nil && !st.IsDir() {
			return runFormatter(ctx, d, text, bin, "--stdin-filepath", full)
		}
		if configured == "" && hasPrettierConfig(d) {
			configured = d
		}
		if d == filepath.Dir(d) {
			break
		}
	}
	if configured != "" {
		return formatResult{}, fmt.Errorf("%s 配置了 prettier 但没有安装，先在那里装好依赖", configured)
	}
	return formatResult{}, nil
}

func hasPrettierConfig(dir string) bool {
	for _, pattern := range []string{".prettierrc*", "prettier.config.*"} {
		if found, _ := filepath.Glob(filepath.Join(escapeGlob(dir), pattern)); len(found) > 0 {
			return true
		}
	}
	b, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return false
	}
	var pkg struct {
		Prettier json.RawMessage `json:"prettier"`
	}
	return json.Unmarshal(b, &pkg) == nil && len(pkg.Prettier) > 0
}

// escapeGlob 让目录名里的 [ * ? 只当普通字，Next.js 的 [id] 目录很常见
func escapeGlob(s string) string {
	return strings.NewReplacer(`\`, `\\`, `[`, `\[`, `*`, `\*`, `?`, `\?`).Replace(s)
}

func runFormatter(ctx context.Context, dir, text, name string, args ...string) (formatResult, error) {
	ctx, cancel := context.WithTimeout(ctx, formatTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(text)
	cmd.WaitDelay = time.Second // 它留下的子进程还占着输出时不一直等
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	err := cmd.Run()
	switch {
	case err == nil:
		s := out.String()
		return formatResult{Text: &s}, nil
	case ctx.Err() != nil:
		return formatResult{}, errors.New("格式化太久，停掉了")
	case errors.Is(err, exec.ErrNotFound):
		return formatResult{}, fmt.Errorf("没有安装 %s", name)
	}
	// 多半是语法错误，第一行就说了在哪
	if line, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n"); line != "" {
		return formatResult{}, errors.New(line)
	}
	return formatResult{}, err
}
