package main

import (
	"bytes"
	"strings"
	"time"
)

const (
	quietAfter = 5 * time.Second        // 这么久没输出，就算安静
	waitAfter  = time.Minute            // 在等人的多动一会儿，好让人注意到
	echoWithin = 150 * time.Millisecond // 刚打完字，这么快就来的输出是回显
)

// activity 记着一个会话最近有没有动静。有一阵没动静了，页面上的光就静下来，不空转。
type activity struct{ heard, typed time.Time }

func (x *Session) calm() bool {
	limit := quietAfter
	if x.Alert != nil && x.Alert.Kind == kindApproval {
		limit = waitAfter
	}
	return time.Since(x.heard) > limit
}

// stir 记下刚有动静，返回之前是不是安静着。
func (x *Session) stir() bool {
	was := x.Quiet
	x.heard, x.Quiet = time.Now(), false
	return was
}

// Heard 记下会话刚有输出。打字的回显不算动静。
func (s *Sessions) Heard(sid int) {
	s.change(func() bool {
		x := s.find(sid)
		return x != nil && time.Since(x.typed) >= echoWithin && x.stir()
	})
}

// Typed 记下用户刚在会话里打字。带回车的不算：接着出来的是命令的输出。
func (s *Sessions) Typed(sid int, text string) {
	if strings.ContainsAny(text, "\r\n") {
		return
	}
	s.change(func() bool {
		if x := s.find(sid); x != nil {
			x.typed = time.Now()
		}
		return false
	})
}

// dataSid 从一行 data 事件的开头取出会话编号。输出可能很多，不整行解析。
func dataSid(line []byte) int {
	rest, _ := bytes.CutPrefix(line, []byte(`{"t":"data","sid":`))
	sid := 0
	for _, c := range rest {
		if c < '0' || c > '9' {
			break
		}
		sid = sid*10 + int(c-'0')
	}
	return sid
}
