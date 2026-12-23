package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	trashKeep  = 30 * 24 * time.Hour
	trashStamp = "20060102-150405"
)

// Trash 是删掉的文件暂放的地方，每次删除占一个以时间开头的子目录，过了 30 天才真的删。
// 不用 /tmp：那里可能是内存盘，系统还会按文件自己的时间清理，刚删的旧文件夹会被掏空。
type Trash struct{ home, dir string }

// trashed 记下一个文件原来在哪、现在在哪，恢复时要用。
type trashed struct {
	Path  string `json:"path"`
	Trash string `json:"trash"`
}

// Put 把 paths 依次移进来；是符号链接就只移链接。
func (t Trash) Put(paths []string) ([]trashed, error) {
	done := []trashed{}
	for _, p := range paths {
		full := expandPath(t.home, p)
		// 这些不可能是想删的：根目录、家目录和它的上级、整个 Windows 盘
		if strings.HasPrefix(t.home+"/", strings.TrimRight(full, "/")+"/") || full == "/mnt" || (onWindowsDisk(full) && len(full) == len("/mnt/c")) {
			return done, fmt.Errorf("不能删除 %s", full)
		}
		if _, err := os.Lstat(full); err != nil {
			return done, fmt.Errorf("%s 已经不在了", full)
		}
		if err := os.MkdirAll(t.dir, 0o700); err != nil {
			return done, err
		}
		holder, err := os.MkdirTemp(t.dir, time.Now().Format(trashStamp)+"-")
		if err != nil {
			return done, err
		}
		to := filepath.Join(holder, filepath.Base(full))
		if err := move(full, to); err != nil {
			// 跨盘时可能移了一半，空的才能删
			if os.Remove(holder) != nil {
				err = fmt.Errorf("%w（已经移走的在 %s）", err, holder)
			}
			return done, fmt.Errorf("%s 没删掉：%w", filepath.Base(full), err)
		}
		done = append(done, trashed{full, to})
	}
	return done, nil
}

// Restore 放回原处，返回放到了哪。上级文件夹没了就补上；原来的名字又被占用了就另起一个，不覆盖。
func (t Trash) Restore(item trashed) (string, error) {
	st, err := os.Lstat(item.Trash)
	if err != nil {
		return "", fmt.Errorf("%s 已经不在临时目录里了", filepath.Base(item.Path))
	}
	dir := filepath.Dir(item.Path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("恢复不了 %s：%w（还在 %s）", filepath.Base(item.Path), err, item.Trash)
	}
	to := freeName(dir, filepath.Base(item.Path), st.IsDir())
	if err := move(item.Trash, to); err != nil {
		return "", fmt.Errorf("恢复不了 %s：%w（还在 %s）", filepath.Base(item.Path), err, item.Trash)
	}
	_ = os.Remove(filepath.Dir(item.Trash))
	return to, nil
}

// Clean 真的删掉放了 30 天以上的，给剪贴板备的只留一天。只认自己起的名字，别的不碰。
func (t Trash) Clean(now time.Time) {
	ents, _ := os.ReadDir(t.dir)
	for _, e := range ents {
		name := e.Name()
		if len(name) <= len(trashStamp) || name[len(trashStamp)] != '-' {
			continue
		}
		at, err := time.ParseInLocation(trashStamp, name[:len(trashStamp)], time.Local)
		if err == nil && now.Sub(at) > keepFor(name) {
			_ = os.RemoveAll(filepath.Join(t.dir, name))
		}
	}
}

// move 用 mv 移到还不存在的 to；不在同一块盘上时，mv 会先全部复制过去再删原来的。
func move(from, to string) error { return runFileTool("mv", "-T", "--", from, to) }

// runFileTool 运行 cp / mv，出错时取它说的第一行。
func runFileTool(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if msg := strings.TrimSpace(string(out)); err != nil && msg != "" {
		first, _, _ := strings.Cut(msg, "\n")
		return errors.New(strings.TrimPrefix(first, name+": "))
	}
	return err
}
