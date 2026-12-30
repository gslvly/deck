package main

import (
	"bytes"
	"encoding/json"
	"strconv"
	"sync"
)

// Guard 把着一台服务器发给页面的东西。服务器不可信：页面不分消息是哪台来的，照单转过去的话，
// 它能冒充别的机器回应、替本机打开文件夹。所以只认几种，照认得的字段重新拼一遍，别的丢掉。
type Guard struct {
	mu    sync.Mutex
	asked map[string]bool // 页面问过它、还没回的
}

func (g *Guard) Ask(id json.RawMessage) {
	if len(id) == 0 {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.asked == nil {
		g.asked = map[string]bool{}
	}
	g.asked[string(id)] = true
}

// Forget 是断开了，没回的都不会再有回应。
func (g *Guard) Forget() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.asked = nil
}

func (g *Guard) answered(id json.RawMessage) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	was := g.asked[string(id)]
	delete(g.asked, string(id))
	return was
}

// Pass 返回能给页面的，不能给的是 nil。
func (g *Guard) Pass(line []byte, slot slot, at string) []byte {
	switch {
	case isEvent(line, "data"):
		if plainData(line) {
			return slot.outLine(line)
		}
	case isEvent(line, "exit"):
		var e struct{ Sid, Code int }
		if json.Unmarshal(line, &e) == nil && validSid(e.Sid) {
			return mustJSON(map[string]any{"t": "exit", "sid": slot.out(e.Sid), "code": e.Code})
		}
	case isEvent(line, "fs"):
		var e struct{ Path string }
		if json.Unmarshal(line, &e) == nil {
			return stamp(mustJSON(struct {
				T    string `json:"t"`
				Path string `json:"path"`
			}{"fs", e.Path}), at)
		}
	case bytes.HasPrefix(line, []byte(`{"id":`)):
		var r struct {
			ID, R json.RawMessage
			E     *string
		}
		if json.Unmarshal(line, &r) != nil || !g.answered(r.ID) {
			return nil
		}
		if r.E != nil {
			return mustJSON(map[string]any{"id": r.ID, "e": *r.E})
		}
		if r.R == nil {
			r.R = json.RawMessage("null")
		}
		return bytes.Join([][]byte{[]byte(`{"id":`), r.ID, []byte(`,"r":`), r.R, []byte(`}`)}, nil)
	}
	return nil
}

// validSid 看服务器报来的会话编号会不会落到别的机器那一段里。
func validSid(sid int) bool { return sid > 0 && sid < sidStride }

// plainData 看一行输出是不是正好这几样：{"t":"data","sid":1,"d":"…","at":2}。
// 重复的键页面取最后一个，后面再跟一个 t 就能变成别的消息。输出是最热的路，所以不整行解析。
func plainData(line []byte) bool {
	rest, ok := bytes.CutPrefix(line, []byte(`{"t":"data","sid":`))
	if !ok {
		return false
	}
	n := digits(rest)
	if sid, err := strconv.Atoi(string(rest[:n])); err != nil || !validSid(sid) {
		return false
	}
	if rest, ok = bytes.CutPrefix(rest[n:], []byte(`,"d":"`)); !ok {
		return false
	}
	i := 0
	for i < len(rest) && rest[i] != '"' {
		if rest[i] == '\\' {
			i++
		}
		i++
	}
	if i >= len(rest) {
		return false
	}
	rest = rest[i+1:]
	if after, ok := bytes.CutPrefix(rest, []byte(`,"at":`)); ok {
		if n = digits(after); n == 0 {
			return false
		}
		rest = after[n:]
	}
	return string(rest) == "}"
}

func digits(b []byte) (n int) {
	for n < len(b) && b[n] >= '0' && b[n] <= '9' {
		n++
	}
	return n
}
