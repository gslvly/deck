//go:build windows || darwin

package main

import (
	"os"
	"path/filepath"
	"strings"
)

// pickFile 让用户选密钥文件，从 ~/.ssh 开始；没选是空的。
func (w *Windows) pickFile() (string, error) {
	d := w.app.Dialog.OpenFile().SetTitle("选择密钥文件").CanChooseFiles(true).ShowHiddenFiles(true).AttachToWindow(w.main)
	if dir := filepath.Join(w.home, ".ssh"); isDir(dir) {
		d.SetDirectory(dir)
	}
	file, err := d.PromptForSingleSelection()
	if err != nil && strings.Contains(err.Error(), "cancel") {
		return "", nil
	}
	return file, err
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}
