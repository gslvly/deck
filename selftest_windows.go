package main

import (
	"encoding/json"
	"os"

	"golang.org/x/sys/windows"
)

// SelfTest 处理自测页面多出来的几个请求，其余照常交给 next。
type SelfTest struct {
	path     string
	windows  *Windows
	hub      *Hub
	explorer explorerTest
	auto     autoStartTest
	next     func([]byte)
}

func (t *SelfTest) FromMain(line []byte) {
	var r struct {
		ID   json.RawMessage `json:"id"`
		M    string          `json:"m"`
		Op   string          `json:"op"`
		Arg  string          `json:"arg"`
		JS   string          `json:"js"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(line, &r) != nil {
		return
	}
	switch r.M {
	case "test:report":
		_ = os.WriteFile(t.path, r.Data, 0o600)
	case "test:close": // 和点右上角的叉走同一条路
		t.windows.main.Close()
	case "test:dock": // 在入口页面里点按钮
		t.windows.dock.window.ExecJS(r.JS)
	case "test:explorer", "test:autostart":
		do := t.explorer.do
		if r.M == "test:autostart" {
			do = t.auto.do
		}
		go func() {
			result, err := do(r.Op, r.Arg)
			t.hub.reply(r.ID, result, err)
		}()
	case "test:where":
		b := t.windows.dock.window.Bounds()
		fg := uintptr(windows.GetForegroundWindow())
		js := mustJSON(map[string]any{
			"t": "where", "main": t.windows.main.IsVisible(), "dock": t.windows.dock.window.IsVisible(),
			"x": b.X, "y": b.Y, "w": b.Width, "h": b.Height,
			"focus":       map[bool]string{true: "main"}[fg == uintptr(t.windows.main.NativeWindow())] + map[bool]string{true: "dock"}[fg == uintptr(t.windows.dock.window.NativeWindow())],
			"movedByUser": t.windows.settings.Get().DockCorner != nil,
		})
		t.hub.main.Send(js)
	default:
		t.next(line)
	}
}
