package main

import (
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
)

// FileClipboard 是剪贴板里的文件，路径都是 Windows 的。
type FileClipboard interface {
	SetFiles(paths []string) error
	Files() ([]string, error) // 剪贴板里不是文件时返回空
}

// Transfer 管目录树里的新建、复制、粘贴、删除和撤销。剪贴板里放的是文件本身，和资源管理器、微信等互通。
type Transfer struct {
	clip     FileClipboard
	distro   string
	bridge   *Bridge
	onChange func()

	mu    sync.Mutex // 一件一件做：前一件没完就按撤销，等它完了再撤
	undos []undo
	left  atomic.Int32 // len(undos)，不用等正在做的事就能看
}

// undo 是一步可以撤销的操作：放回删掉的，或者拿走新建、粘贴出来的。
type undo struct {
	deleted []trashed
	made    []string
}

// trashed 是一个删掉的文件：原来在哪，现在在临时目录的哪里。
type trashed struct {
	Path  string `json:"path"`
	Trash string `json:"trash"`
}

// Copy 把一个文件或文件夹放进剪贴板。
func (t *Transfer) Copy(path string) error {
	return t.clip.SetFiles([]string{toWindowsPath(path, t.distro)})
}

// Paste 把剪贴板里的文件复制到 dir 里，复制完才返回。
func (t *Transfer) Paste(dir string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	files, err := t.clip.Files()
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return errors.New("剪贴板里没有文件。先复制文件或文件夹，再粘贴")
	}
	srcs := make([]string, len(files))
	for i, f := range files {
		if srcs[i] = toWSLPath(f, t.distro); srcs[i] == "" {
			return errors.New("粘贴不了 " + f + "：只支持当前 WSL 发行版和本机磁盘上的文件")
		}
	}
	var made struct{ Paths []string }
	if err := t.call("copy", map[string]any{"path": dir, "srcs": srcs}, &made); err != nil {
		return err
	}
	t.remember(undo{made: made.Paths})
	return nil
}

// Create 在 dir 里新建一个空文件或文件夹，返回它的路径。
func (t *Transfer) Create(dir, name string, folder bool) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var path string
	if err := t.call("create", map[string]any{"path": dir, "name": name, "folder": folder}, &path); err != nil {
		return "", err
	}
	t.remember(undo{made: []string{path}})
	return path, nil
}

// Delete 把一个文件或文件夹移到临时目录。
func (t *Transfer) Delete(path string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	var items []trashed
	if err := t.call("trash", map[string]any{"srcs": []string{path}}, &items); err != nil {
		return err
	}
	t.remember(undo{deleted: items})
	return nil
}

func (t *Transfer) CanUndo() bool { return t.left.Load() > 0 }

// Undo 撤销最近一次新建、粘贴或删除；没有可撤的就什么也不做。
// 撤不了的不再留着，免得挡住更早的；只有 WSL 断开时留着，连上还能再撤。
func (t *Transfer) Undo() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.undos) == 0 {
		return nil
	}
	last := t.undos[len(t.undos)-1]
	t.setUndos(t.undos[:len(t.undos)-1])
	var err error
	for _, item := range last.deleted {
		var to string
		err = errors.Join(err, t.call("restore", map[string]any{"path": item.Path, "trash": item.Trash}, &to))
	}
	if len(last.made) > 0 {
		// 可能已经改过，也是移到临时目录，不直接删
		err = t.call("trash", map[string]any{"srcs": last.made}, &[]trashed{})
	}
	if errors.Is(err, errBridgeDown) {
		t.remember(last)
	}
	return err
}

func (t *Transfer) remember(u undo) { t.setUndos(append(t.undos, u)) }

func (t *Transfer) setUndos(undos []undo) {
	t.undos = undos
	t.left.Store(int32(len(undos)))
	t.onChange()
}

// call 和 Bridge.Call 一样，只是不限时：大文件夹要很久。
func (t *Transfer) call(method string, args map[string]any, out any) error {
	got := make(chan error, 1)
	t.bridge.Request(method, args, func(r json.RawMessage, err error) {
		if err == nil {
			err = json.Unmarshal(r, out)
		}
		got <- err
	})
	return <-got
}

// memClipboard 是自测用的假剪贴板，不动用户真正的那个。
type memClipboard struct {
	mu    sync.Mutex
	files []string
}

func (c *memClipboard) SetFiles(paths []string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.files = paths
	return nil
}

func (c *memClipboard) Files() ([]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.files, nil
}
