package main

import (
	"bytes"
	"encoding/json"
	"io"
	"sync"
)

const frameMark = "\x02"

// Request represents one JSON-RPC line received on stdin.
// Protocol matches ~/termhub/server/server.js: {id, m, ...params}.
type Request struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"m"`

	// Filesystem params
	Path   string   `json:"path"`
	Hidden bool     `json:"hidden"`
	Prefix string   `json:"prefix"`
	Max    int      `json:"max"`    // read：最多读多少字节
	Raw    bool     `json:"raw"`    // read：返回 base64 原始字节
	Text   string   `json:"text"`   // save：要写入的全部内容；format：要格式化的内容
	Mtime  int64    `json:"mtime"`  // save：调用方读到的 mtime（Unix 毫秒）；> 0 时先核对，磁盘上变了就不写
	Size   int64    `json:"size"`   // save：调用方读到的大小，和 mtime 一起核对
	Srcs   []string `json:"srcs"`   // copy：要复制到 path 里的文件和文件夹；trash：要删的
	Trash  string   `json:"trash"`  // restore：在临时目录里的位置，path 是原来的位置
	Name   string   `json:"name"`   // create：在 path 里新建的名字
	Folder bool     `json:"folder"` // create：建的是文件夹

	// PTY params
	Cwd  string `json:"cwd"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
	Sid  int    `json:"sid"`
	Data string `json:"d"`
	Sids []int  `json:"sids"`
}

type okResponse struct {
	ID     json.RawMessage `json:"id"`
	Result any             `json:"r"`
}

type errResponse struct {
	ID    json.RawMessage `json:"id"`
	Error string          `json:"e"`
}

type readyEvent struct {
	Type   string `json:"t"`
	Home   string `json:"home"`
	Shell  string `json:"shell"`
	User   string `json:"user"`
	Distro string `json:"distro"`
	PID    int    `json:"pid"`
	Go     string `json:"go"`
	Socket string `json:"socket,omitempty"`
}

type helloResult struct {
	Home   string `json:"home"`
	Shell  string `json:"shell"`
	User   string `json:"user"`
	Distro string `json:"distro"`
	PID    int    `json:"pid"`
	Go     string `json:"go"`
	Socket string `json:"socket,omitempty"`
}

type dataEvent struct {
	Type string `json:"t"`
	Sid  int    `json:"sid"`
	Data string `json:"d"`
}

type exitEvent struct {
	Type   string `json:"t"`
	Sid    int    `json:"sid"`
	Code   int    `json:"code"`
	Signal int    `json:"signal"`
}

type fsEvent struct {
	Type string `json:"t"`
	Path string `json:"path"`
}

type signalEvent struct {
	Type    string `json:"t"`
	Sid     int    `json:"sid"`
	Kind    string `json:"kind"`   // "approval" | "done"
	Source  string `json:"source"` // "hook" | "osc"
	Title   string `json:"title,omitempty"`
	Message string `json:"message,omitempty"`
	Subtype string `json:"subtype,omitempty"`
	Tool    string `json:"tool,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// sidEvent 只说哪个会话有变化。
// resolved：等用户决定的事已经有结果了（用户答了、超时了、程序退出了）；status：程序报的状态变了，该重新问 info 了。
type sidEvent struct {
	Type string `json:"t"`
	Sid  int    `json:"sid"`
}

// Sender writes framed JSON lines ("\x02" + JSON + "\n") safely from multiple goroutines.
type Sender struct {
	mu      sync.Mutex
	w       io.Writer
	onError func(error)
}

func NewSender(w io.Writer, onError func(error)) *Sender {
	return &Sender{w: w, onError: onError}
}

func (s *Sender) Send(v any) error {
	var buf bytes.Buffer
	buf.WriteString(frameMark)
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}

	s.mu.Lock()
	_, err := s.w.Write(buf.Bytes())
	s.mu.Unlock()

	if err != nil && s.onError != nil {
		s.onError(err)
	}
	return err
}

func (s *Sender) SendResult(id json.RawMessage, r any) {
	if !hasID(id) {
		return
	}
	_ = s.Send(okResponse{ID: id, Result: r})
}

func (s *Sender) SendError(id json.RawMessage, msg string) {
	if !hasID(id) {
		return
	}
	_ = s.Send(errResponse{ID: id, Error: msg})
}

// hasID mimics JS truthiness of msg.id (non-empty, non-null, non-zero, non-empty-string).
func hasID(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return false
	}
	switch string(trimmed) {
	case "null", "0", `""`, "false":
		return false
	default:
		return true
	}
}
