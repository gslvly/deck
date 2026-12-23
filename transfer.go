package main

import (
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
)

// FileClipboard 是剪贴板里的文件，路径都是 Windows 的。
type FileClipboard interface {
	SetFiles(paths []string) error
	Files() ([]string, error) // 剪贴板里不是文件时返回空
}

// Transfer 管目录树里的新建、复制、粘贴、拖入、删除和撤销。剪贴板里放的是文件本身，和资源管理器、微信等互通。
type Transfer struct {
	clip     FileClipboard
	distro   string
	bridge   *Bridge
	onChange func()

	mu    sync.Mutex // 一件一件做：前一件没完就按撤销，等它完了再撤
	undos []undo
	left  atomic.Int32 // len(undos)，不用等正在做的事就能看

	copied atomic.Pointer[copied]
}

// copied 是最近一次复制：file 是放进剪贴板的 Windows 路径，path 是在目录树里点的那个，可能是链接。
type copied struct{ file, path string }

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

// Copy 把一个文件或文件夹放进剪贴板。Windows 程序读不了 WSL 里的符号链接，放哪个路径由 WSL 端定。
func (t *Transfer) Copy(path string) error {
	var real string
	if err := t.call("clip", map[string]any{"path": path}, &real); err != nil {
		return err
	}
	file := toWindowsPath(real, t.distro)
	if err := t.clip.SetFiles([]string{file}); err != nil {
		return err
	}
	t.copied.Store(&copied{file, path})
	return nil
}

// Paste 把剪贴板里的文件复制到 dir 里，复制完才返回，返回实际放进了哪个文件夹。
// 复制的就是 dir 自己时，放到 beside（它的上一级）里，在旁边多出一份副本；beside 为空就照样报错。
func (t *Transfer) Paste(dir, beside string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	files, err := t.clip.Files()
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", errors.New("剪贴板里没有文件。先复制文件或文件夹，再粘贴")
	}
	srcs, err := t.sources(files)
	if err != nil {
		return "", err
	}
	// 自己复制的链接，在自己这里粘贴时还当成那个链接，才认得出是不是粘贴到它自己上
	if c := t.copied.Load(); c != nil && len(files) == 1 && files[0] == c.file {
		srcs[0] = c.path
	}
	if beside != "" && slices.Contains(srcs, dir) {
		dir = beside
	}
	_, err = t.copyInto(dir, srcs)
	return dir, err
}

// Drop 把从资源管理器拖进来的文件复制到 dir 里，复制完才返回，返回复制出来的路径。
func (t *Transfer) Drop(dir string, files []string) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(files) == 0 || slices.Contains(files, "") {
		return nil, errors.New("拿不到拖进来的文件在哪。先存到磁盘上，再拖进来")
	}
	srcs, err := t.sources(files)
	if err != nil {
		return nil, err
	}
	return t.copyInto(dir, srcs)
}

// sources 把 Windows 路径都转成 WSL 路径，有一个转不了就报错。
func (t *Transfer) sources(files []string) ([]string, error) {
	srcs := make([]string, len(files))
	for i, f := range files {
		if srcs[i] = toWSLPath(f, t.distro); srcs[i] == "" {
			return nil, errors.New("粘贴不了 " + f + "：只支持当前 WSL 发行版和本机磁盘上的文件")
		}
	}
	return srcs, nil
}

// copyInto 复制并记下可以撤销，返回复制出来的路径。
func (t *Transfer) copyInto(dir string, srcs []string) ([]string, error) {
	var made struct{ Paths []string }
	if err := t.call("copy", map[string]any{"path": dir, "srcs": srcs}, &made); err != nil {
		return nil, err
	}
	t.remember(undo{made: made.Paths})
	return made.Paths, nil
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
