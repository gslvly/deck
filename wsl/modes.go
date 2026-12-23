package main

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var modeRe = regexp.MustCompile(`\x1b(?:\[\?([0-9;]+)([hl])|\[([><])([0-9]*)u|(c))`)

// 这两个一开始就开着：自动折行、显示光标
var onByDefault = []string{"7", "25"}

// modes 记着程序改过哪些终端模式：备用屏、鼠标、括号粘贴、藏光标，还有 kitty 键盘协议。
// 开头的输出剪掉以后，重放前要先补上，不然后面的画面和按键都不对。
type modes struct {
	changed []string // 和一开始不一样的，按改的先后
	keys    []string // kitty 键盘协议一层层压进去的
}

func (m *modes) Scan(b []byte) {
	for _, g := range modeRe.FindAllSubmatch(b, -1) {
		switch {
		case len(g[5]) > 0: // 整个重置
			*m = modes{}
		case string(g[3]) == ">":
			m.keys = append(m.keys, string(g[4]))
		case string(g[3]) == "<":
			n, err := strconv.Atoi(string(g[4]))
			if err != nil {
				n = 1
			}
			m.keys = m.keys[:max(0, len(m.keys)-n)]
		default:
			for _, mode := range strings.Split(string(g[1]), ";") {
				m.set(mode, string(g[2]) == "h")
			}
		}
	}
}

func (m *modes) set(mode string, on bool) {
	m.changed = slices.DeleteFunc(m.changed, func(x string) bool { return x == mode })
	if on != slices.Contains(onByDefault, mode) {
		m.changed = append(m.changed, mode)
	}
}

// String 是把新终端变成这样要写的序列。
func (m *modes) String() string {
	var s strings.Builder
	for _, mode := range m.changed {
		end := "h"
		if slices.Contains(onByDefault, mode) {
			end = "l"
		}
		s.WriteString("\x1b[?" + mode + end)
	}
	for _, flags := range m.keys {
		s.WriteString("\x1b[>" + flags + "u")
	}
	return s.String()
}
