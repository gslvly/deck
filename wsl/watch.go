package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// dirWatcher 按引用计数盯住展开的目录，防抖后通知上层。
// 软链接目录按真实路径去重挂给 fsnotify，避免多个路径共用同一个 wd 时互相顶掉或误删；
// 目录被删或移走后保留登记，重建或再次列目录时自动重新挂上。
type dirWatcher struct {
	mu       sync.Mutex
	fsw      *fsnotify.Watcher
	names    *nameWatch                     // 补 fsnotify 在 macOS 上漏掉的
	entries  map[string]*watchEntry         // 虚拟路径 -> 登记项
	byReal   map[string]map[string]struct{} // 真实路径 -> 正在共用它的虚拟路径
	debounce time.Duration
	onChange func(dir string)
	closed   bool
	done     chan struct{}
}

type watchEntry struct {
	refs  int
	real  string // 当前挂在 fsnotify 上的真实路径；空表示暂时脱管，待重新挂上
	timer *time.Timer
}

func newDirWatcher(debounce time.Duration, onChange func(dir string)) (*dirWatcher, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	if debounce <= 0 {
		debounce = 200 * time.Millisecond
	}
	w := &dirWatcher{
		fsw:      fsw,
		entries:  make(map[string]*watchEntry),
		byReal:   make(map[string]map[string]struct{}),
		debounce: debounce,
		onChange: onChange,
		done:     make(chan struct{}),
	}
	if w.names, err = newNameWatch(w.namesChanged); err != nil {
		_ = fsw.Close()
		return nil, err
	}
	go w.loop()
	return w, nil
}

func resolveRealDir(dir string) (string, bool) {
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return "", false
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		return filepath.Clean(real), true
	}
	return dir, true
}

func (w *dirWatcher) Watch(dir string) bool {
	dir = filepath.Clean(dir)
	real, ok := resolveRealDir(dir)
	if !ok {
		return false
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return false
	}
	if rec, exists := w.entries[dir]; exists {
		rec.refs++
		if rec.real != real {
			_ = w.attachRealLocked(dir, rec, real)
		}
		return true
	}
	rec := &watchEntry{refs: 1}
	if !w.attachRealLocked(dir, rec, real) {
		return false
	}
	w.entries[dir] = rec
	return true
}

func (w *dirWatcher) Unwatch(dir string) bool {
	dir = filepath.Clean(dir)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return false
	}
	rec, ok := w.entries[dir]
	if !ok {
		return false
	}
	rec.refs--
	if rec.refs <= 0 {
		w.detachRealLocked(dir, rec)
		if rec.timer != nil {
			rec.timer.Stop()
		}
		delete(w.entries, dir)
	}
	return true
}

// Ensure 若 dir 已经登记过但因删除/重建暂时脱管，重新把 fsnotify 挂上。
func (w *dirWatcher) Ensure(dir string) {
	dir = filepath.Clean(dir)
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	rec, ok := w.entries[dir]
	need := ok && rec.real == ""
	w.mu.Unlock()
	if !need {
		return
	}
	real, valid := resolveRealDir(dir)
	if !valid {
		return
	}
	w.mu.Lock()
	if !w.closed {
		if rec, ok := w.entries[dir]; ok && rec.real == "" {
			_ = w.attachRealLocked(dir, rec, real)
		}
	}
	w.mu.Unlock()
}

// Clear 一个也不盯了。
func (w *dirWatcher) Clear() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for dir, rec := range w.entries {
		if rec.timer != nil {
			rec.timer.Stop()
		}
		delete(w.entries, dir)
	}
	for real := range w.byReal {
		w.unhook(real)
		delete(w.byReal, real)
	}
}

func (w *dirWatcher) Close() {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.closed = true
	for _, rec := range w.entries {
		if rec.timer != nil {
			rec.timer.Stop()
		}
	}
	w.entries = nil
	w.byReal = nil
	w.mu.Unlock()

	w.names.Close()
	_ = w.fsw.Close()
	<-w.done
}

func (w *dirWatcher) attachRealLocked(dir string, rec *watchEntry, real string) bool {
	if rec.real == real {
		return true
	}
	if rec.real != "" {
		w.detachRealLocked(dir, rec)
	}
	vdirs := w.byReal[real]
	if len(vdirs) == 0 {
		if err := w.fsw.Add(real); err != nil {
			return false
		}
		w.names.Add(real)
		vdirs = make(map[string]struct{})
		w.byReal[real] = vdirs
	}
	vdirs[dir] = struct{}{}
	rec.real = real
	return true
}

func (w *dirWatcher) detachRealLocked(dir string, rec *watchEntry) {
	if rec.real == "" {
		return
	}
	old := rec.real
	rec.real = ""
	if vdirs, ok := w.byReal[old]; ok {
		delete(vdirs, dir)
		if len(vdirs) == 0 {
			delete(w.byReal, old)
			w.unhook(old)
		}
	}
}

func (w *dirWatcher) unhook(real string) {
	_ = w.fsw.Remove(real)
	w.names.Remove(real)
}

func (w *dirWatcher) loop() {
	defer close(w.done)
	for {
		select {
		case ev, ok := <-w.fsw.Events:
			if !ok {
				return
			}
			w.handleEvent(ev)
		case err, ok := <-w.fsw.Errors:
			if !ok {
				return
			}
			// 内核事件队列溢出时漏掉的目录统一补刷一次
			if errors.Is(err, fsnotify.ErrEventOverflow) {
				w.notifyAll()
			}
		}
	}
}

func (w *dirWatcher) notifyAll() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	for dir, rec := range w.entries {
		w.scheduleLocked(dir, rec)
	}
}

func (w *dirWatcher) handleEvent(ev fsnotify.Event) {
	if ev.Name == "" {
		return
	}
	name := filepath.Clean(ev.Name)
	parent := filepath.Dir(name)

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}

	// 1. 被监控目录里的子项变了，防抖通知对应的所有虚拟路径
	if parent != name {
		w.scheduleRealLocked(parent)
	}

	// 2. .gitignore 变了，管着下面所有展开的目录（虚拟路径和真实路径都看）
	if filepath.Base(name) == ignoreFile {
		prefix := strings.TrimSuffix(parent, "/") + "/"
		for vdir, rec := range w.entries {
			if strings.HasPrefix(vdir, prefix) || (rec.real != "" && strings.HasPrefix(rec.real, prefix)) {
				w.scheduleLocked(vdir, rec)
			}
		}
	}

	// 3. 被监控的真实目录自身被改、删或移走
	if vdirs, ok := w.byReal[name]; ok {
		if ev.Op&(fsnotify.Remove|fsnotify.Rename) != 0 {
			w.dropRealLocked(name, vdirs)
		} else {
			w.scheduleRealLocked(name)
		}
	}

	// 4. 文件夹改了名或移走，下面盯着的收不到通知，还挂在老路径上。
	// 不摘掉的话，再盯新路径时是同一个 wd，之后取消老的会把新的一起取消
	if ev.Op&fsnotify.Rename != 0 {
		for real, vdirs := range w.byReal {
			if strings.HasPrefix(real, name+"/") {
				w.dropRealLocked(real, vdirs)
			}
		}
	}

	// 5. 父目录里的变动正好落在某个已登记目录上（目录重建、原子替换或软链改了目标）
	w.recheckCandidatesLocked(name, parent, ev.Op)
}

// dropRealLocked 摘掉一个已经不在原处的真实目录，登记留着，等它重建。
func (w *dirWatcher) dropRealLocked(real string, vdirs map[string]struct{}) {
	w.unhook(real)
	delete(w.byReal, real)
	for vdir := range vdirs {
		if rec, ok := w.entries[vdir]; ok {
			rec.real = ""
			w.scheduleLocked(vdir, rec)
		}
	}
}

func (w *dirWatcher) scheduleRealLocked(real string) {
	for vdir := range w.byReal[real] {
		if rec, ok := w.entries[vdir]; ok {
			w.scheduleLocked(vdir, rec)
		}
	}
}

func (w *dirWatcher) recheckCandidatesLocked(name, parent string, op fsnotify.Op) {
	baseName := filepath.Base(name)
	candidates := []string{name}
	if parent != name {
		for vp := range w.byReal[parent] {
			if cand := filepath.Join(vp, baseName); cand != name {
				candidates = append(candidates, cand)
			}
		}
	}
	for _, cand := range candidates {
		rec, ok := w.entries[cand]
		if !ok {
			continue
		}
		if rec.real != "" && op&(fsnotify.Create|fsnotify.Remove|fsnotify.Rename) == 0 {
			continue
		}
		if real, valid := resolveRealDir(cand); valid {
			if rec.real != real {
				_ = w.attachRealLocked(cand, rec, real)
			}
		} else if rec.real != "" {
			w.detachRealLocked(cand, rec)
		}
		w.scheduleLocked(cand, rec)
	}
}

// namesChanged：真实目录 real 里多了、少了或换了名字，但不知道是哪个。
// 刷新它，再看里面登记着的目录是不是还指着原来的地方。
func (w *dirWatcher) namesChanged(real string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	w.scheduleRealLocked(real)
	for vdir, rec := range w.entries {
		parent := filepath.Dir(vdir)
		if _, ok := w.byReal[real][parent]; !ok && parent != real || parent == vdir {
			continue
		}
		now, valid := resolveRealDir(vdir)
		switch {
		case valid && rec.real != now:
			_ = w.attachRealLocked(vdir, rec, now)
		case !valid && rec.real != "":
			w.detachRealLocked(vdir, rec)
		default:
			continue
		}
		w.scheduleLocked(vdir, rec)
	}
}

func (w *dirWatcher) scheduleLocked(dir string, rec *watchEntry) {
	if rec.timer != nil {
		return
	}
	rec.timer = time.AfterFunc(w.debounce, func() {
		w.fire(dir)
	})
}

func (w *dirWatcher) fire(dir string) {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	cur, ok := w.entries[dir]
	if !ok {
		w.mu.Unlock()
		return
	}
	cur.timer = nil
	needRebind := cur.real == ""
	cb := w.onChange
	w.mu.Unlock()

	if needRebind {
		if real, valid := resolveRealDir(dir); valid {
			w.mu.Lock()
			if !w.closed {
				if rec, ok := w.entries[dir]; ok && rec.real == "" {
					_ = w.attachRealLocked(dir, rec, real)
				}
			}
			w.mu.Unlock()
		}
	}
	if cb != nil {
		cb(dir)
	}
}
