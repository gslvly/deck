package main

import "slices"

// Workspaces 是侧栏里的工作台（WSL 里的文件夹）和当前那个，记在设置里，下次打开还在。
type Workspaces struct{ settings *Settings }

func (w *Workspaces) List() []string {
	return append([]string{}, w.settings.Get().Workspaces...) // 没有时也给页面 []，不给 null
}

func (w *Workspaces) Current() string { return w.settings.Get().Workspace }

func (w *Workspaces) Has(path string) bool {
	return slices.Contains(w.settings.Get().Workspaces, path)
}

// Add 加到最后；已经有了就不动。
func (w *Workspaces) Add(path string) {
	if w.Has(path) {
		return
	}
	w.settings.Change(func(s *settingsData) { s.Workspaces = append(slices.Clone(s.Workspaces), path) })
}

func (w *Workspaces) Remove(path string) {
	w.settings.Change(func(s *settingsData) {
		s.Workspaces = slices.DeleteFunc(slices.Clone(s.Workspaces), func(p string) bool { return p == path })
		if s.Workspace == path {
			s.Workspace = ""
		}
	})
}

// SetCurrent 记下正在看哪个工作台。
func (w *Workspaces) SetCurrent(path string) {
	if w.Current() != path && w.Has(path) {
		w.settings.Change(func(s *settingsData) { s.Workspace = path })
	}
}
