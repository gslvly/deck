package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/w32"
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

// openTest 打开服务器的窗口时，让它也是自测的，结果写在旁边。
func openTest(result string) func(id string) error {
	return func(id string) error {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		return exec.Command(exe, "--ssh", id, "--part", "remote", "--selftest", farResult(result)).Start()
	}
}

func farResult(result string) string { return filepath.Join(filepath.Dir(result), "far.json") }

// revealNothing 不真的弹出资源管理器，把要运行的命令当成出错原因报给页面，由它核对。
func revealNothing(path string, folder bool) error { return errors.New(revealCommand(path, folder)) }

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
	case "test:far": // 另开的那个窗口测完了没有
		raw, _ := os.ReadFile(farResult(t.path))
		t.hub.reply(r.ID, string(raw), nil)
	case "test:server": // 测试服务器的端口，和自己的进程号
		port, err := os.ReadFile(filepath.Join(filepath.Dir(t.path), "port"))
		t.hub.reply(r.ID, map[string]any{"port": strings.TrimSpace(string(port)), "pid": os.Getpid()}, err)
	case "test:drop": // 自测拖不了真文件，路径直接给
		var files []string
		_ = json.Unmarshal(r.Data, &files)
		t.hub.Dropped(files)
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
		b := clippedBox(uintptr(t.windows.dock.window.NativeWindow()))
		fg := uintptr(windows.GetForegroundWindow())
		js := mustJSON(map[string]any{
			"t": "where", "main": t.windows.main.IsVisible(), "dock": t.windows.dock.window.IsVisible(),
			"solid": w32.GetWindowLong(uintptr(t.windows.main.NativeWindow()), w32.GWL_EXSTYLE)&w32.WS_EX_LAYERED == 0, // 淡入完了
			"x":     b.Min.X, "y": b.Min.Y, "w": b.Dx(), "h": b.Dy(),                                                   // 入口面板
			"focus":       map[bool]string{true: "main"}[fg == uintptr(t.windows.main.NativeWindow())] + map[bool]string{true: "dock"}[fg == uintptr(t.windows.dock.window.NativeWindow())],
			"movedByUser": t.windows.settings.Get().DockCorner != nil,
		})
		t.hub.main.Send(js)
	default:
		t.next(line)
	}
}
