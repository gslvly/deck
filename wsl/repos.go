package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// 派活前要知道的：一个工作台里有哪些仓库，各是干什么的；文件夹在哪。

const (
	repoDepth  = 3 // 往里找几层
	repoMost   = 60
	findDepth  = 4
	findMost   = 20
	findWithin = 3 * time.Second
	gitWithin  = 8 * time.Second // 外壳最多等 10 秒
	aboutRunes = 200
)

type repoInfo struct {
	Path string `json:"path"` // 问的那个文件夹，还是问的时候的写法
	Real string `json:"real"` // 去掉链接以后
	Root string `json:"root"` // 所在仓库的根目录；不在仓库里就是它自己
	Git  bool   `json:"git"`
}

type skillInfo struct {
	Name  string `json:"name"`
	About string `json:"about"`
}

type repoSummary struct {
	Path   string      `json:"path"`
	About  string      `json:"about"`
	Notes  []string    `json:"notes"` // 有哪些说明文件
	Skills []skillInfo `json:"skills"`
}

type lookResult struct {
	Path  string        `json:"path"`
	Repos []repoSummary `json:"repos"`
	Dirs  []string      `json:"dirs"` // 不是仓库的一级文件夹
	More  bool          `json:"more"` // 太多了，没列全
}

func realDir(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", errors.New("没有这个文件夹：" + path)
	}
	if !st.IsDir() {
		return "", errors.New("这不是文件夹：" + path)
	}
	return filepath.EvalSymlinks(path)
}

// repoOf 找出文件夹在哪个仓库里。
func repoOf(path string) (repoInfo, error) {
	real, err := realDir(path)
	if err != nil {
		return repoInfo{}, err
	}
	for dir := real; ; dir = filepath.Dir(dir) {
		if isRepo(dir) {
			return repoInfo{path, real, dir, true}, nil
		}
		if dir == filepath.Dir(dir) {
			return repoInfo{path, real, real, false}, nil
		}
	}
}

func isRepo(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

func skipDir(name string) bool {
	return strings.HasPrefix(name, ".") || slices.Contains([]string{"node_modules", "vendor", "dist", "build", "target", "__pycache__"}, name)
}

// lookInto 列出一个文件夹里的仓库。
func lookInto(path string) (lookResult, error) {
	root, err := realDir(path)
	if err != nil {
		return lookResult{}, err
	}
	r := lookResult{Path: root, Repos: []repoSummary{}, Dirs: []string{}}
	found := map[string]bool{}
	walkDirs(root, repoDepth, time.Now().Add(findWithin), func(dir string) bool {
		if isRepo(dir) {
			if len(r.Repos) >= repoMost {
				r.More = true
				return false
			}
			r.Repos = append(r.Repos, summarize(dir))
			rel, _ := filepath.Rel(root, dir)
			found[strings.Split(rel, "/")[0]] = true
		}
		return true
	})
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if e.IsDir() && !skipDir(e.Name()) && !found[e.Name()] {
			if len(r.Dirs) >= repoMost {
				r.More = true
				break
			}
			r.Dirs = append(r.Dirs, e.Name())
		}
	}
	return r, nil
}

// walkDirs 从 root 起一层层往里走，fn 返回 false 就停。不跟着链接走。
func walkDirs(root string, depth int, until time.Time, fn func(dir string) bool) {
	level := []string{root}
	for d := 0; len(level) > 0; d++ {
		var next []string
		for _, dir := range level {
			if time.Now().After(until) || !fn(dir) {
				return
			}
			if d == depth {
				continue
			}
			entries, _ := os.ReadDir(dir)
			for _, e := range entries {
				if e.IsDir() && !skipDir(e.Name()) {
					next = append(next, filepath.Join(dir, e.Name()))
				}
			}
		}
		level = next
	}
}

func summarize(dir string) repoSummary {
	r := repoSummary{Path: dir, Notes: []string{}, Skills: []skillInfo{}}
	for _, name := range []string{"CLAUDE.md", "AGENTS.md", "README.md"} {
		text, err := readStart(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		r.Notes = append(r.Notes, name)
		if about := firstWords(text); r.About == "" || name == "README.md" && about != "" {
			r.About = about
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, ".claude/skills/*/SKILL.md"))
	for _, f := range files {
		text, err := readStart(f)
		if err != nil {
			continue
		}
		s := skillInfo{Name: filepath.Base(filepath.Dir(f))}
		for line := range strings.Lines(text) {
			if about, ok := strings.CutPrefix(line, "description:"); ok {
				s.About = summarizeText(strings.Trim(strings.TrimSpace(about), `"'>|`), aboutRunes)
				break
			}
		}
		r.Skills = append(r.Skills, s)
	}
	return r
}

func readStart(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		return "", errors.New("不是普通文件")
	}
	b, _ := bufio.NewReader(f).Peek(4 << 10)
	return strings.ToValidUTF8(string(b), ""), nil
}

// firstWords 取说明文件开头的标题和第一段。
func firstWords(text string) string {
	var out []string
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "<") || strings.HasPrefix(line, "![") || strings.HasPrefix(line, "@") {
			if len(out) > 1 {
				break
			}
			continue
		}
		out = append(out, strings.TrimSpace(strings.TrimLeft(line, "#")))
		if len(out) == 3 {
			break
		}
	}
	return summarizeText(strings.Join(out, " "), aboutRunes)
}

// findDirs 按名字找文件夹：先看 near 这些旁边，再从家目录往里找。有一字不差的就只给这些。
func findDirs(home, name string, near []string) []string {
	exact, like := []string{}, []string{}
	seen, want := map[string]bool{}, strings.ToLower(strings.TrimSpace(name))
	if want == "" {
		return exact
	}
	until := time.Now().Add(findWithin)
	look := func(dir string) bool {
		if real, err := filepath.EvalSymlinks(dir); err != nil || seen[real] {
			return true
		} else {
			seen[real] = true
		}
		switch base := strings.ToLower(filepath.Base(dir)); {
		case base == want:
			exact = append(exact, dir)
		case strings.Contains(base, want) && len(like) < findMost:
			like = append(like, dir)
		}
		return len(exact) < findMost
	}
	for _, dir := range near {
		walkDirs(filepath.Dir(dir), 1, until, look)
		walkDirs(dir, 2, until, look)
	}
	walkDirs(home, findDepth, until, look)
	if len(exact) > 0 {
		return exact
	}
	return like
}

// addWorktree 给仓库开一个单独的工作目录，放在它旁边，这样上层文件夹的说明照样读得到。
func addWorktree(root, branch string) (string, error) {
	if !isRepo(root) {
		return "", errors.New("这里不是 git 仓库，开不了 worktree：" + root)
	}
	dir := root + "." + strings.ReplaceAll(branch, "/", "-")
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		return "", errors.New("已经有这个文件夹了：" + dir)
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitWithin)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", root, "worktree", "add", "-b", branch, dir)
	cmd.WaitDelay = 100 * time.Millisecond
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("开 worktree 没成：%s", summarizeText(string(out)+" "+err.Error(), 300))
	}
	return dir, nil
}
