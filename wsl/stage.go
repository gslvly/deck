package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

const stageMark = "-stage-" // 子目录名字里带这个的，是给上传暂放的，和 clipMark 一样留一天

// Stage 新建一个空文件夹，给从别的电脑传来的文件暂放。
func (t Trash) Stage() (string, error) {
	now := time.Now()
	t.Clean(now)
	if err := os.MkdirAll(t.dir, 0o700); err != nil {
		return "", err
	}
	return os.MkdirTemp(t.dir, now.Format(trashStamp)+stageMark)
}

// holder 是 p 所在的暂放文件夹，不在暂放的地方就是空。
func (t Trash) holder(p string) string {
	rest, ok := strings.CutPrefix(filepath.Clean(p), t.dir+"/")
	name, _, inside := strings.Cut(rest, "/")
	if !ok || !inside || len(name) <= len(trashStamp) || !strings.HasPrefix(name[len(trashStamp):], stageMark) {
		return ""
	}
	return filepath.Join(t.dir, name)
}

// PutStaged 把 from 放到 to：暂放的移过去，不用再复制一遍；别的照常复制。
func (t Trash) PutStaged(from, to string) error {
	holder := t.holder(from)
	if holder == "" {
		return copyTree(from, to)
	}
	if err := move(from, to); err != nil {
		return err
	}
	_ = os.Remove(holder) // 搬空了才删得掉
	return nil
}
