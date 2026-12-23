package main

import (
	"bytes"
	"encoding/json"
	"sync"
	"unicode/utf8"
)

const (
	keepOutput = 256 << 10 // 每个会话留多少输出
	trimSlack  = 64 << 10  // 多出这么多才剪一次，不用每次都挪
)

// record 管一个会话的输出：送给正看着它的客户端，常驻时再留一份最近的，重连后补上。
type record struct {
	sid  int
	keep int // 留多少字节，0 是不留

	mu    sync.Mutex
	to    *Sender // 谁在看；断开了就没有
	buf   []byte
	total int64 // 从头到现在一共输出了多少字节，buf 是最后那一段
	modes modes // buf 开头那一刻开着哪些模式
}

// attachResult 是补给客户端的输出。Reset：不是接着上次的，要清空终端，按 Cols×Rows 从头放。
type attachResult struct {
	Data  string `json:"d"`
	At    int64  `json:"at"`
	Cols  int    `json:"cols"`
	Rows  int    `json:"rows"`
	Reset bool   `json:"reset"`
}

func (r *record) Add(chunk []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.keep > 0 {
		r.total += int64(len(chunk))
		r.buf = append(r.buf, chunk...)
		r.trim()
	}
	if r.to != nil && r.to.Send(dataEvent{Type: "data", Sid: r.sid, Data: string(chunk), At: r.total}) != nil {
		r.to = nil
	}
}

// Attach 把 at 之后的输出回应给 to，以后的也都送给它。拿着锁回应，中间不会漏，也不会重。
func (r *record) Attach(to *Sender, id json.RawMessage, at int64, cols, rows int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	res := attachResult{At: r.total, Cols: cols, Rows: rows}
	if start := r.total - int64(len(r.buf)); at > 0 && at >= start && at <= r.total {
		res.Data = string(r.buf[at-start:])
	} else {
		res.Data, res.Reset = r.modes.String()+string(r.buf), true
	}
	r.to = to
	to.SendResult(id, res)
}

func (r *record) trim() {
	if len(r.buf) <= r.keep+trimSlack {
		return
	}
	cut := cleanCut(r.buf, len(r.buf)-r.keep)
	r.modes.Scan(r.buf[:cut])
	r.buf = append(make([]byte, 0, r.keep+2*trimSlack), r.buf[cut:]...)
}

// cleanCut 从 from 往后找能下刀的地方：换行后面，或者转义序列前面，不会把一个序列切成两半。
func cleanCut(b []byte, from int) int {
	i := bytes.IndexAny(b[from:], "\n\x1b")
	switch {
	case i >= 0 && b[from+i] == '\n':
		return from + i + 1
	case i >= 0:
		return from + i
	}
	for from < len(b) && !utf8.RuneStart(b[from]) {
		from++
	}
	return from
}
