package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const defaultOSCDedupeWindow = 2 * time.Second

type bridgeConfig struct {
	Stdin           io.Reader
	Stdout          io.Writer
	Home            string
	Shell           string
	User            string
	Distro          string
	SocketPath      string
	TrashDir        string
	Claude          string // 秘书和工人用哪个 claude，空的就从 PATH 里找
	ClaudeConfig    string // 它们用的 CLAUDE_CONFIG_DIR，空的就跟用户的
	SecretaryDir    string // 秘书待的文件夹，空的就用默认的，见 secretaryDesk
	WatchDebounce   time.Duration
	OSCDedupeWindow time.Duration
	Keep            bool // 常驻：客户端断开后终端留着，见 serve.go
}

type Bridge struct {
	cfg     bridgeConfig
	run     string // 这次运行的编号，常驻时才有
	build   string // 跑着的是哪一份 deck，常驻时才有，见 upgrade.go
	events  outlet
	watcher *dirWatcher
	signals *signalServer
	ptys    *ptyManager
	trash   Trash
	tasks   taskDesk
	hires   hireBook
	ended   endedCrew

	cancel   context.CancelFunc
	stopOnce sync.Once
	wg       sync.WaitGroup
	busy     atomic.Int32  // 还有几件慢的没做完
	changed  chan struct{} // 终端结束了，或者慢的做完了：常驻进程看看能不能退出
}

func runBridge(args []string) error {
	var socketFlag, trashDir, keepDir, serveDir, claude, claudeConfig, secretaryDir string
	upgrade := false
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--keep":
			keepDir = defaultKeepDir()
		case strings.HasPrefix(args[i], "--keep="):
			keepDir = strings.TrimPrefix(args[i], "--keep=")
		case args[i] == "--upgrade":
			upgrade = true
		case strings.HasPrefix(args[i], serveFlag):
			serveDir = strings.TrimPrefix(args[i], serveFlag)
		case args[i] == "--socket" && i+1 < len(args):
			socketFlag = args[i+1]
			i++
		case strings.HasPrefix(args[i], "--socket="):
			socketFlag = strings.TrimPrefix(args[i], "--socket=")
		case strings.HasPrefix(args[i], "--trash="):
			trashDir = strings.TrimPrefix(args[i], "--trash=")
		case strings.HasPrefix(args[i], "--claude="):
			claude = strings.TrimPrefix(args[i], "--claude=")
		case strings.HasPrefix(args[i], "--claude-config="):
			claudeConfig = strings.TrimPrefix(args[i], "--claude-config=")
		case strings.HasPrefix(args[i], "--secretary="):
			secretaryDir = strings.TrimPrefix(args[i], "--secretary=")
		}
	}
	switch {
	case serveDir != "":
		return runServe(serveDir, trashDir)
	case keepDir != "":
		return runRelay(keepDir, trashDir, upgrade, os.Stdin, os.Stdout)
	}
	if socketFlag == "" {
		socketFlag = strings.TrimSpace(os.Getenv("DECK_SOCKET"))
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)
	defer stop()

	b, err := newBridge(bridgeConfig{
		Stdin:        os.Stdin,
		Stdout:       os.Stdout,
		SocketPath:   socketFlag,
		TrashDir:     trashDir,
		Claude:       claude,
		ClaudeConfig: claudeConfig,
		SecretaryDir: secretaryDir,
	})
	if err != nil {
		return err
	}
	return b.Run(ctx)
}

func newBridge(cfg bridgeConfig) (*Bridge, error) {
	if cfg.Home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			cfg.Home = h
		} else {
			cfg.Home = "/"
		}
	}
	if cfg.Shell == "" {
		cfg.Shell = detectUserShell()
	}
	if cfg.User == "" {
		if u, err := user.Current(); err == nil {
			cfg.User = u.Username
		} else {
			cfg.User = os.Getenv("USER")
		}
	}
	if cfg.Distro == "" {
		cfg.Distro = os.Getenv("WSL_DISTRO_NAME")
	}
	if cfg.WatchDebounce <= 0 {
		cfg.WatchDebounce = 200 * time.Millisecond
	}
	if cfg.OSCDedupeWindow <= 0 {
		cfg.OSCDedupeWindow = defaultOSCDedupeWindow
	}

	if cfg.TrashDir == "" {
		cfg.TrashDir = filepath.Join(cfg.Home, ".cache/deck/trash")
	}

	b := &Bridge{cfg: cfg, trash: Trash{cfg.Home, cfg.TrashDir}, changed: make(chan struct{}, 1)}
	if cfg.Keep {
		b.run, b.build = newRunID(), ownBuild()
	} else {
		b.events.to = NewSender(cfg.Stdout, func(error) {
			b.stop()
		})
	}

	watcher, err := newDirWatcher(cfg.WatchDebounce, func(dir string) {
		b.events.Send(fsEvent{Type: "fs", Path: dir})
	})
	if err != nil {
		return nil, err
	}
	b.watcher = watcher

	sigSrv, err := newSignalServer(cfg.SocketPath, b.handleHookPacket)
	if err != nil {
		watcher.Close()
		return nil, err
	}
	b.signals = sigSrv

	b.ptys = newPTYManager(
		cfg.Home,
		cfg.Shell,
		func() string { return b.signals.Path() },
		func(s *ptySession, code int, sig int) {
			b.exited(s, exitEvent{Type: "exit", Sid: s.sid, Code: code, Signal: sig, Say: s.lastSaid(code)})
			b.nudge()
		},
		b.handleOSCSignal,
		func(sid int, resolved bool) {
			if resolved {
				b.resolve(sid)
			}
			b.events.Send(sidEvent{Type: "status", Sid: sid})
		},
	)
	if cfg.Keep {
		b.ptys.keep = keepOutput
	}

	return b, nil
}

func (b *Bridge) SocketPath() string {
	return b.signals.Path()
}

func (b *Bridge) stop() {
	b.stopOnce.Do(func() {
		if b.cancel != nil {
			b.cancel()
		}
	})
}

func (b *Bridge) Run(parentCtx context.Context) error {
	ctx, cancel := context.WithCancel(parentCtx)
	b.cancel = cancel
	defer cancel()

	// Announce readiness immediately, matching ~/termhub/server/server.js.
	out := b.events.to
	_ = out.Send(b.ready())

	go b.trash.Clean(time.Now())

	lines := make(chan []byte, 64)
	go func() {
		defer close(lines)
		eachLine(b.cfg.Stdin, func(line []byte) { lines <- line })
	}()

loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case raw, ok := <-lines:
			if !ok {
				break loop
			}
			b.receive(ctx, out, raw)
		}
	}

	b.shutdown()
	return nil
}

// eachLine 逐行读到头，最后没有换行的也算一行。
func eachLine(in io.Reader, fn func([]byte)) {
	r := bufio.NewReader(in)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			fn(line)
		}
		if err != nil {
			return
		}
	}
}

// receive 处理 out 那头发来的一行，回应也只给它。
func (b *Bridge) receive(ctx context.Context, out *Sender, raw []byte) {
	line := bytes.TrimSpace(raw)
	var req Request
	if len(line) == 0 || json.Unmarshal(line, &req) != nil {
		return
	}
	b.dispatch(ctx, out, req)
}

func (b *Bridge) nudge() {
	select {
	case b.changed <- struct{}{}:
	default:
	}
}

func (b *Bridge) shutdown() {
	b.signals.Close()
	b.watcher.Close()
	b.ptys.KillAllAndWait(300 * time.Millisecond)
	b.wg.Wait()
}

func (b *Bridge) hello() helloResult {
	return helloResult{
		Home:   b.cfg.Home,
		Shell:  b.cfg.Shell,
		User:   b.cfg.User,
		Distro: b.cfg.Distro,
		PID:    os.Getpid(),
		Go:     runtime.Version(),
		Socket: b.signals.Path(),
	}
}

func (b *Bridge) ready() readyEvent {
	h := b.hello()
	e := readyEvent{
		Type:   "ready",
		Home:   h.Home,
		Shell:  h.Shell,
		User:   h.User,
		Distro: h.Distro,
		PID:    h.PID,
		Go:     h.Go,
		Socket: h.Socket,
	}
	if b.cfg.Keep {
		kept := b.ptys.Kept()
		e.Keep, e.Run, e.Sessions, e.Ended, e.Build = true, b.run, &kept, b.ended.List(), b.build
	}
	return e
}

func (b *Bridge) handleHookPacket(pkt hookPacket) {
	if pkt.Kind == kindOpen {
		pkt.reply(b.openInDeck(pkt.Path))
		return
	}
	if pkt.Kind == kindTask {
		b.serveTask(pkt)
		return
	}
	s := b.ptys.Get(pkt.Sid)
	if s == nil {
		return
	}
	if pkt.Kind == kindCrew { // 只认从这个终端里来的
		if s.crew != nil && pkt.Crew != nil && s.owns(pkt.conn) {
			s.crew.Hook(*pkt.Crew)
		}
		return
	}
	if pkt.Kind == kindConsent {
		b.serveConsent(s, pkt)
		return
	}
	if s.crew != nil { // 它们自带 hook，装过 deck setup 的不要再报一遍
		return
	}
	s.MarkHookSignal(time.Now())
	// 子代理还在等审批时主线程也会停下来，别让「已完成」把待审批冲掉
	if pkt.Kind == "done" && s.Status() == statusBlocked {
		return
	}
	b.signal(s, signalEvent{
		Type:    "signal",
		Sid:     pkt.Sid,
		Kind:    pkt.Kind,
		Source:  pkt.Source,
		Title:   pkt.Title,
		Message: pkt.Message,
		Subtype: pkt.Subtype,
		Tool:    pkt.Tool,
		Detail:  pkt.Detail,
	})
}

func (b *Bridge) handleOSCSignal(sid int, n oscNotification) {
	s := b.ptys.Get(sid)
	if s == nil || s.crew != nil {
		return
	}
	// Suppress fallback OSC notification when a Claude hook already signaled this session recently.
	if s.RecentlyHooked(time.Now(), b.cfg.OSCDedupeWindow) {
		return
	}
	if n.Message == claudeIdleMessage {
		if s.Hooked() { // Stop 已经报过「已完成」了
			return
		}
		n.Kind = "done"
	}
	// 程序自己报了状态就以它为准：通知正文常常是回答的开头，里面有「确认」不等于在等审批
	switch s.Status() {
	case "":
	case statusBlocked:
		n.Kind = "approval"
	default:
		n.Kind = "done"
	}
	b.signal(s, signalEvent{
		Type:    "signal",
		Sid:     sid,
		Kind:    n.Kind,
		Source:  "osc",
		Title:   n.Title,
		Message: n.Message,
	})
}
