package main

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"deckweb/shell/cargo"
	"deckweb/shell/drag"
	"deckweb/shell/proc"
	"deckweb/shell/site"
)

// FileClipboard 是剪贴板里的文件，路径都是这台电脑上的，见 Site。
type FileClipboard interface {
	SetFiles(paths []string) error
	Files() ([]string, error) // 剪贴板里不是文件时返回空
	Serial() int              // 剪贴板的编号，内容每变一次都不一样
}

// Transfer 管目录树里的新建、改名、复制、粘贴、拖入、删除和撤销。剪贴板里放的是文件本身，和资源管理器、微信等互通。
type Transfer struct {
	clip     FileClipboard
	site     site.Site
	bridge   *Bridge
	shell    proc.Remote // 在那头跑 tar，和别的机器直接传文件
	onChange func()
	// 先在这台电脑上占个位置，要用时再下载，见 Courier.Promise；文件本来就读得到的是空的
	promise func(real string, folder bool, start func(context.Context) (*cargo.Job, func())) (*drag.Parcel, error)

	mu    sync.Mutex // 一件一件做：前一件没完就按撤销，等它完了再撤
	undos []undo
	left  atomic.Int32 // len(undos)，不用等正在做的事就能看

	copied atomic.Pointer[copied]
}

// copied 是最近一次复制：file 是放进剪贴板的路径，path 是在目录树里点的那个，可能是链接。
type copied struct{ file, path string }

// undo 是一步可以撤销的操作：放回删掉的，拿走新建、粘贴出来的，或者把移走的、改了名的弄回去。
type undo struct {
	deleted []trashed
	made    []string
	moved   []moved
}

// moved 是一个移走或改了名的文件：原来在哪，现在在哪。
type moved struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// trashed 是一个删掉的文件：原来在哪，现在在临时目录的哪里。
type trashed struct {
	Path  string `json:"path"`
	Trash string `json:"trash"`
}

// Copy 把一个文件或文件夹放进剪贴板。Windows 程序读不了 WSL 里的符号链接，放哪个路径由 WSL 端定。
func (t *Transfer) Copy(path string) error {
	real, err := t.real(path)
	if err != nil {
		return err
	}
	file, err := t.site.ToDesktop(real)
	if err != nil {
		return err
	}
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
	srcs, err := t.site.FromDesktop(files)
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
	srcs, err := t.site.FromDesktop(files)
	if err != nil {
		return nil, err
	}
	return t.copyInto(dir, srcs)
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

// Move 把同一台上的 src 移到 dir 里，返回移过去以后的路径。不覆盖重名的。
func (t *Transfer) Move(dir, src string) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	paths, err := t.move(dir, src)
	if err == nil {
		t.remember(undo{moved: []moved{{src, paths[0]}}})
	}
	return paths, err
}

func (t *Transfer) move(dir, src string) ([]string, error) {
	var made struct{ Paths []string }
	err := t.call("move", map[string]any{"path": dir, "srcs": []string{src}}, &made)
	if err == nil && len(made.Paths) != 1 {
		err = errors.New("没有移过去")
	}
	return made.Paths, outdated(err)
}

// outdated 把「不认识这个请求」说成人话：服务器上的终端开着时，常驻的那个 deck 不会换。
func outdated(err error) error {
	if err != nil && strings.HasPrefix(err.Error(), "unknown method") {
		return errors.New("那台上跑着的 deck 还是旧的。把它的终端都关掉，断开再连上，就会换成新的")
	}
	return err
}

// Rename 给一个文件或文件夹改名，返回改完的路径。不覆盖重名的。
func (t *Transfer) Rename(path, name string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	to, err := t.rename(path, name)
	if err == nil {
		t.remember(undo{moved: []moved{{path, to}}})
	}
	return to, err
}

func (t *Transfer) rename(path, name string) (to string, err error) {
	err = t.call("rename", map[string]any{"path": path, "name": name}, &to)
	return to, outdated(err)
}

// Duplicate 把同一台上的 src 复制一份到 dir 里。
func (t *Transfer) Duplicate(dir, src string) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.copyInto(dir, []string{src})
}

// Receive 把另一台机器上的 src 传过来，放到 dir 里。传的时候不占着，别的事照做。
func (t *Transfer) Receive(from *Transfer, src, dir string, job *cargo.Job) ([]string, error) {
	real, err := from.real(src)
	if err != nil {
		return nil, err
	}
	var stage string
	if err := t.call("stage", nil, &stage); err != nil {
		return nil, err
	}
	there, err := cargo.Ferry(job.Context(), from.shell, t.shell, real, stage, from.site.Modes(real), job)
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.copyInto(dir, []string{there})
}

// real 是交给别处读的路径：是链接就换成它指向的，名字不变，见 WSL 端的 ForClipboard。
func (t *Transfer) real(path string) (real string, err error) {
	err = t.call("clip", map[string]any{"path": path}, &real)
	return real, err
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

// Undo 撤销最近一次新建、改名、粘贴、移动或删除；没有可撤的就什么也不做。返回哪些从哪回到了哪，页面里开着的文件要跟着。
// 撤不了的不再留着，免得挡住更早的；只有 WSL 断开时留着，连上还能再撤。
func (t *Transfer) Undo() ([]moved, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.undos) == 0 {
		return nil, nil
	}
	last := t.undos[len(t.undos)-1]
	t.setUndos(t.undos[:len(t.undos)-1])
	var err error
	var back []moved
	for _, item := range last.deleted {
		var to string
		err = errors.Join(err, t.call("restore", map[string]any{"path": item.Path, "trash": item.Trash}, &to))
	}
	for _, item := range last.moved {
		var failed error
		if dir := path.Dir(item.From); dir == path.Dir(item.To) {
			_, failed = t.rename(item.To, path.Base(item.From))
		} else {
			_, failed = t.move(dir, item.To)
		}
		if failed == nil {
			back = append(back, moved{item.To, item.From})
		}
		err = errors.Join(err, failed)
	}
	if len(last.made) > 0 {
		// 可能已经改过，也是移到临时目录，不直接删
		err = t.call("trash", map[string]any{"srcs": last.made}, &[]trashed{})
	}
	if errors.Is(err, errBridgeDown) {
		t.remember(last)
	}
	return back, err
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
	mu     sync.Mutex
	files  []string
	serial int
}

func (c *memClipboard) SetFiles(paths []string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.files = paths
	c.serial++
	return nil
}

func (c *memClipboard) Files() ([]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.files, nil
}

func (c *memClipboard) Serial() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.serial
}
