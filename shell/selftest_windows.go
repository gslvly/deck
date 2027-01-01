package main

import (
	"encoding/json"
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"deckweb/shell/drag"
	"deckweb/shell/site"
	"deckweb/shell/window"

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
	start    func(exe, last string) string // 再次启动自己的命令
	pointer  atomic.Pointer[testMouse]
	turn     atomic.Int64 // 页面最近一次拖的编号
}

// testMouse 是假的鼠标：自测不碰真的。
type testMouse struct {
	X, Y int
	Held bool
}

func (t *SelfTest) mouse() (image.Point, bool) {
	m := t.pointer.Load()
	if m == nil {
		return image.Point{}, false
	}
	return image.Pt(m.X, m.Y), m.Held
}

// revealNothing 不真的弹出资源管理器，把要运行的命令当成出错原因报给页面，由它核对。
func revealNothing(path string, folder bool) error {
	return errors.New(site.RevealCommand(path, folder))
}

func (t *SelfTest) FromMain(line []byte) {
	var r struct {
		ID   json.RawMessage `json:"id"`
		M    string          `json:"m"`
		Op   string          `json:"op"`
		Arg  string          `json:"arg"`
		JS   string          `json:"js"`
		Data json.RawMessage `json:"data"`
		Turn int             `json:"turn"`
	}
	if json.Unmarshal(line, &r) != nil {
		return
	}
	switch r.M {
	case "test:report":
		_ = os.WriteFile(t.path, r.Data, 0o600)
	case "test:shot": // 截图由 scripts/verify.ps1 来做：看到这个文件就截，截好了删掉
		go func() { t.hub.reply(r.ID, nil, t.shot(r.Arg)) }()
	case "test:ssh": // 像在命令行里再运行一次 Deck --ssh
		go func() {
			exe, err := os.Executable()
			if err == nil {
				err = launch(t.start(exe, "--ssh="+r.Arg))
			}
			t.hub.reply(r.ID, nil, err)
		}()
	case "test:server": // 测试服务器的端口，和自己的进程号
		port, err := os.ReadFile(filepath.Join(filepath.Dir(t.path), "port"))
		t.hub.reply(r.ID, map[string]any{"port": strings.TrimSpace(string(port)), "pid": os.Getpid()}, err)
	case "test:drop": // 自测拖不了真文件，路径直接给
		var files []string
		_ = json.Unmarshal(r.Data, &files)
		t.hub.Dropped(files)
	case "test:dock": // 在入口页面里点按钮
		t.windows.dock.Window.ExecJS(r.JS)
	case "shell:lift":
		t.turn.Store(int64(r.Turn))
		t.next(line)
	case "test:drag": // 冒充系统的拖放报消息，turn 是和最近一次差多少
		var news drag.News
		_ = json.Unmarshal(r.Data, &news)
		news.Turn += int(t.turn.Load())
		t.hub.Dragging(news, nil)
	case "test:mouse":
		var m testMouse
		_ = json.Unmarshal(r.Data, &m)
		t.pointer.Store(&m)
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
		b := window.ClippedBox(uintptr(t.windows.dock.Window.NativeWindow()))
		at := w32.GetWindowRect(uintptr(t.windows.dock.Window.NativeWindow()))
		fg := uintptr(windows.GetForegroundWindow())
		js := mustJSON(map[string]any{
			"t": "where", "main": t.windows.main.IsVisible(), "dock": t.windows.dock.Window.IsVisible(),
			"solid": w32.GetWindowLong(uintptr(t.windows.main.NativeWindow()), w32.GWL_EXSTYLE)&w32.WS_EX_LAYERED == 0, // 淡入完了
			"x":     b.Min.X, "y": b.Min.Y, "w": b.Dx(), "h": b.Dy(),                                                   // 入口面板
			"left": at.Left, "top": at.Top, // 入口窗口在屏幕哪儿
			"focus":       map[bool]string{true: "main"}[fg == uintptr(t.windows.main.NativeWindow())] + map[bool]string{true: "dock"}[fg == uintptr(t.windows.dock.Window.NativeWindow())],
			"movedByUser": t.windows.settings.Get().DockCorner != nil,
		})
		t.hub.main.Send(js)
	default:
		t.next(line)
	}
}

func (t *SelfTest) shot(name string) error {
	want := filepath.Join(filepath.Dir(t.path), name+".want")
	if err := os.WriteFile(want, nil, 0o600); err != nil {
		return err
	}
	for range 100 {
		time.Sleep(50 * time.Millisecond)
		if _, err := os.Stat(want); errors.Is(err, os.ErrNotExist) {
			return nil
		}
	}
	return errors.New("没截成图：" + name)
}
