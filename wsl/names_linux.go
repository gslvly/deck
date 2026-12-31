package main

// nameWatch 只有 macOS 用得上（names_darwin.go），Linux 的 inotify 会报软链接自己的变化。
type nameWatch struct{}

func newNameWatch(func(dir string)) (*nameWatch, error) { return &nameWatch{}, nil }
func (*nameWatch) Add(string)                           {}
func (*nameWatch) Remove(string)                        {}
func (*nameWatch) Close()                               {}
