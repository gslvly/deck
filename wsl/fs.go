package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/fsnotify/fsnotify"
)

type listEntry struct {
	Name    string `json:"n"`
	Dir     bool   `json:"d"`
	Link    bool   `json:"l"`
	Hidden  bool   `json:"h"`
	Ignored bool   `json:"i"` // 被 git 忽略
}

type listResult struct {
	Path    string      `json:"path"`
	Entries []listEntry `json:"entries"`
}

type statResult struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	Dir    bool   `json:"dir"`
}

func expandPath(home, p string) string {
	if p == "" || p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Clean(filepath.Join(home, p[2:]))
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(home, p))
}

func listDir(home, p string, hidden bool) (listResult, error) {
	dir := expandPath(home, p)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return listResult{}, err
	}
	out := make([]listEntry, 0, len(ents))
	for _, e := range ents {
		name := e.Name()
		h := strings.HasPrefix(name, ".")
		if h && !hidden {
			continue
		}
		isLink := e.Type()&os.ModeSymlink != 0
		isDir := e.IsDir()
		if isLink {
			if st, err := os.Stat(filepath.Join(dir, name)); err == nil {
				isDir = st.IsDir()
			} else {
				isDir = false
			}
		}
		out = append(out, listEntry{
			Name:   name,
			Dir:    isDir,
			Link:   isLink,
			Hidden: h,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return naturalLess(out[i].Name, out[j].Name)
	})
	markIgnored(dir, out)
	return listResult{Path: dir, Entries: out}, nil
}

func statPath(home, p string) statResult {
	full := expandPath(home, p)
	st, err := os.Stat(full)
	if err != nil {
		return statResult{Path: full, Exists: false, Dir: false}
	}
	return statResult{Path: full, Exists: true, Dir: st.IsDir()}
}

func completeDir(home, prefix string) []string {
	tilde := strings.HasPrefix(prefix, "~")
	var dir, base string
	switch {
	case strings.HasSuffix(prefix, "/"):
		dir = expandPath(home, prefix)
		base = ""
	case strings.LastIndexByte(prefix, '/') >= 0:
		idx := strings.LastIndexByte(prefix, '/')
		dir = expandPath(home, prefix[:idx+1])
		base = prefix[idx+1:]
	default:
		full := expandPath(home, prefix)
		dir = filepath.Dir(full)
		base = filepath.Base(full)
	}

	ents, err := os.ReadDir(dir)
	if err != nil {
		return []string{}
	}
	lb := strings.ToLower(base)
	res := make([]string, 0)
	for _, e := range ents {
		name := e.Name()
		if !strings.HasPrefix(strings.ToLower(name), lb) {
			continue
		}
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(base, ".") {
			continue
		}
		isDir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			if st, err := os.Stat(filepath.Join(dir, name)); err == nil {
				isDir = st.IsDir()
			} else {
				isDir = false
			}
		}
		if !isDir {
			continue
		}
		p := filepath.Join(dir, name)
		if tilde && (p == home || strings.HasPrefix(p, home+"/")) {
			p = "~" + p[len(home):]
		}
		res = append(res, p)
	}
	sort.Slice(res, func(i, j int) bool {
		return naturalLess(res[i], res[j])
	})
	if len(res) > 50 {
		res = res[:50]
	}
	return res
}

// naturalLess performs case-insensitive natural ordering (numeric chunks compared by value).
func naturalLess(a, b string) bool {
	ra := []rune(a)
	rb := []rune(b)
	ia, ib := 0, 0
	for ia < len(ra) && ib < len(rb) {
		ca, cb := ra[ia], rb[ib]
		if unicode.IsDigit(ca) && unicode.IsDigit(cb) {
			// Skip leading zeros for numeric value comparison.
			sa, sb := ia, ib
			for ia < len(ra) && unicode.IsDigit(ra[ia]) {
				ia++
			}
			for ib < len(rb) && unicode.IsDigit(rb[ib]) {
				ib++
			}
			na := trimLeadingZeros(ra[sa:ia])
			nb := trimLeadingZeros(rb[sb:ib])
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			for k := 0; k < len(na); k++ {
				if na[k] != nb[k] {
					return na[k] < nb[k]
				}
			}
			// Equal numeric value; prefer shorter raw representation (fewer leading zeros).
			if (ia - sa) != (ib - sb) {
				return (ia - sa) < (ib - sb)
			}
			continue
		}
		la := unicode.ToLower(ca)
		lb := unicode.ToLower(cb)
		if la != lb {
			return la < lb
		}
		ia++
		ib++
	}
	if len(ra) != len(rb) {
		return len(ra) < len(rb)
	}
	return a < b
}

func trimLeadingZeros(r []rune) []rune {
	i := 0
	for i < len(r)-1 && r[i] == '0' {
		i++
	}
	return r[i:]
}

// dirWatcher maintains ref-counted, non-recursive directory watches with debounced notifications.
type dirWatcher struct {
	mu       sync.Mutex
	fsw      *fsnotify.Watcher
	entries  map[string]*watchEntry
	debounce time.Duration
	onChange func(dir string)
	closed   bool
	done     chan struct{}
}

type watchEntry struct {
	refs  int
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
		debounce: debounce,
		onChange: onChange,
		done:     make(chan struct{}),
	}
	go w.loop()
	return w, nil
}

func (w *dirWatcher) Watch(dir string) bool {
	dir = filepath.Clean(dir)
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return false
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return false
	}
	if rec, ok := w.entries[dir]; ok {
		rec.refs++
		return true
	}
	if err := w.fsw.Add(dir); err != nil {
		return false
	}
	w.entries[dir] = &watchEntry{refs: 1}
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
		_ = w.fsw.Remove(dir)
		if rec.timer != nil {
			rec.timer.Stop()
		}
		delete(w.entries, dir)
	}
	return true
}

// Clear 一个也不盯了。
func (w *dirWatcher) Clear() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for dir, rec := range w.entries {
		_ = w.fsw.Remove(dir)
		if rec.timer != nil {
			rec.timer.Stop()
		}
		delete(w.entries, dir)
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
	w.mu.Unlock()

	_ = w.fsw.Close()
	<-w.done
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
		case _, ok := <-w.fsw.Errors:
			if !ok {
				return
			}
		}
	}
}

func (w *dirWatcher) handleEvent(ev fsnotify.Event) {
	name := filepath.Clean(ev.Name)
	parent := filepath.Dir(name)

	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}

	// If a child inside a watched directory changed, debounce and notify the parent dir.
	if parent != name {
		if rec, ok := w.entries[parent]; ok {
			w.scheduleLocked(parent, rec)
		}
	}
	// 忽略规则变了，管着下面所有的目录
	if filepath.Base(name) == ignoreFile {
		for dir, rec := range w.entries {
			if strings.HasPrefix(dir, strings.TrimSuffix(parent, "/")+"/") {
				w.scheduleLocked(dir, rec)
			}
		}
	}

	// If a watched directory itself was modified/removed/renamed, notify it.
	if rec, ok := w.entries[name]; ok {
		if ev.Op&(fsnotify.Remove|fsnotify.Rename) != 0 {
			if rec.timer != nil {
				rec.timer.Stop()
			}
			delete(w.entries, name)
			cb := w.onChange
			w.mu.Unlock()
			if cb != nil {
				cb(name)
			}
			return
		}
		w.scheduleLocked(name, rec)
	}
	w.mu.Unlock()
}

func (w *dirWatcher) scheduleLocked(dir string, rec *watchEntry) {
	if rec.timer != nil {
		return
	}
	rec.timer = time.AfterFunc(w.debounce, func() {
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
		cb := w.onChange
		w.mu.Unlock()
		if cb != nil {
			cb(dir)
		}
	})
}
