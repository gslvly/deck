package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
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
	WatchDebounce   time.Duration
	OSCDedupeWindow time.Duration
}

type Bridge struct {
	cfg     bridgeConfig
	sender  *Sender
	watcher *dirWatcher
	signals *signalServer
	ptys    *ptyManager
	trash   Trash

	cancel   context.CancelFunc
	stopOnce sync.Once
	wg       sync.WaitGroup
}

func runBridge(args []string) error {
	var socketFlag, trashDir string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--socket" && i+1 < len(args):
			socketFlag = args[i+1]
			i++
		case strings.HasPrefix(args[i], "--socket="):
			socketFlag = strings.TrimPrefix(args[i], "--socket=")
		case strings.HasPrefix(args[i], "--trash="):
			trashDir = strings.TrimPrefix(args[i], "--trash=")
		}
	}
	if socketFlag == "" {
		socketFlag = strings.TrimSpace(os.Getenv("DECK_SOCKET"))
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)
	defer stop()

	b, err := newBridge(bridgeConfig{
		Stdin:      os.Stdin,
		Stdout:     os.Stdout,
		SocketPath: socketFlag,
		TrashDir:   trashDir,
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

	b := &Bridge{cfg: cfg, trash: Trash{cfg.Home, cfg.TrashDir}}
	b.sender = NewSender(cfg.Stdout, func(error) {
		b.stop()
	})

	watcher, err := newDirWatcher(cfg.WatchDebounce, func(dir string) {
		_ = b.sender.Send(fsEvent{Type: "fs", Path: dir})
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
		func(sid int, data string) {
			_ = b.sender.Send(dataEvent{Type: "data", Sid: sid, Data: data})
		},
		func(sid int, code int, sig int) {
			_ = b.sender.Send(exitEvent{Type: "exit", Sid: sid, Code: code, Signal: sig})
		},
		b.handleOSCSignal,
		func(sid int, resolved bool) {
			if resolved {
				_ = b.sender.Send(sidEvent{Type: "resolved", Sid: sid})
			}
			_ = b.sender.Send(sidEvent{Type: "status", Sid: sid})
		},
	)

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
	h := b.hello()
	_ = b.sender.Send(readyEvent{
		Type:   "ready",
		Home:   h.Home,
		Shell:  h.Shell,
		User:   h.User,
		Distro: h.Distro,
		PID:    h.PID,
		Go:     h.Go,
		Socket: h.Socket,
	})

	go b.trash.Clean(time.Now())

	lines := make(chan []byte, 64)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		defer close(lines)
		r := bufio.NewReader(b.cfg.Stdin)
		for {
			line, err := r.ReadBytes('\n')
			if len(line) > 0 {
				lines <- line
			}
			if err != nil {
				if !errors.Is(err, io.EOF) {
					return
				}
				return
			}
		}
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
			line := bytes.TrimSpace(raw)
			if len(line) == 0 {
				continue
			}
			var req Request
			if err := json.Unmarshal(line, &req); err != nil {
				continue
			}
			b.dispatch(ctx, req)
		}
	}

	b.shutdown()
	return nil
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

func (b *Bridge) dispatch(ctx context.Context, req Request) {
	switch req.Method {
	// Ordered fast methods run inline to preserve causality (spawn -> write -> resize -> kill, watch -> unwatch).
	case "hello":
		b.sender.SendResult(req.ID, b.hello())

	case "watch":
		dir := expandPath(b.cfg.Home, req.Path)
		b.sender.SendResult(req.ID, b.watcher.Watch(dir))

	case "unwatch":
		dir := expandPath(b.cfg.Home, req.Path)
		b.sender.SendResult(req.ID, b.watcher.Unwatch(dir))

	case "spawn":
		res, err := b.ptys.Spawn(req.Cwd, req.Cols, req.Rows)
		if err != nil {
			b.sender.SendError(req.ID, err.Error())
			return
		}
		b.sender.SendResult(req.ID, res)

	case "write":
		b.sender.SendResult(req.ID, b.ptys.Write(req.Sid, req.Data))

	case "resize":
		b.sender.SendResult(req.ID, b.ptys.Resize(req.Sid, req.Cols, req.Rows))

	case "kill":
		b.sender.SendResult(req.ID, b.ptys.Kill(req.Sid))

	// Potentially slow filesystem / /proc queries run concurrently so keystrokes never stall.
	case "list":
		b.wg.Add(1)
		go func(r Request) {
			defer b.wg.Done()
			res, err := listDir(b.cfg.Home, r.Path, r.Hidden)
			if err != nil {
				b.sender.SendError(r.ID, err.Error())
				return
			}
			b.sender.SendResult(r.ID, res)
		}(req)

	case "stat":
		b.wg.Add(1)
		go func(r Request) {
			defer b.wg.Done()
			b.sender.SendResult(r.ID, statPath(b.cfg.Home, r.Path))
		}(req)

	case "read":
		b.wg.Add(1)
		go func(r Request) {
			defer b.wg.Done()
			res, err := readFile(b.cfg.Home, r.Path, r.Max, r.Raw)
			if err != nil {
				b.sender.SendError(r.ID, err.Error())
				return
			}
			b.sender.SendResult(r.ID, res)
		}(req)

	case "save":
		b.wg.Add(1)
		go func(r Request) {
			defer b.wg.Done()
			res, err := saveFile(b.cfg.Home, r.Path, r.Text, r.Mtime, r.Size)
			if err != nil {
				b.sender.SendError(r.ID, err.Error())
				return
			}
			b.sender.SendResult(r.ID, res)
		}(req)

	case "format":
		b.wg.Add(1)
		go func(r Request) {
			defer b.wg.Done()
			res, err := formatText(ctx, b.cfg.Home, r.Path, r.Text)
			if err != nil {
				b.sender.SendError(r.ID, err.Error())
				return
			}
			b.sender.SendResult(r.ID, res)
		}(req)

	case "create":
		b.wg.Add(1)
		go func(r Request) {
			defer b.wg.Done()
			res, err := createIn(b.cfg.Home, r.Path, r.Name, r.Folder)
			if err != nil {
				b.sender.SendError(r.ID, err.Error())
				return
			}
			b.sender.SendResult(r.ID, res)
		}(req)

	case "copy":
		b.wg.Add(1)
		go func(r Request) {
			defer b.wg.Done()
			res, err := copyInto(b.cfg.Home, r.Srcs, r.Path)
			if err != nil {
				b.sender.SendError(r.ID, err.Error())
				return
			}
			b.sender.SendResult(r.ID, res)
		}(req)

	case "clip":
		b.wg.Add(1)
		go func(r Request) {
			defer b.wg.Done()
			res, err := b.trash.ForClipboard(r.Path)
			if err != nil {
				b.sender.SendError(r.ID, err.Error())
				return
			}
			b.sender.SendResult(r.ID, res)
		}(req)

	case "trash":
		b.wg.Add(1)
		go func(r Request) {
			defer b.wg.Done()
			res, err := b.trash.Put(r.Srcs)
			if err != nil {
				b.sender.SendError(r.ID, err.Error())
				return
			}
			b.sender.SendResult(r.ID, res)
		}(req)

	case "restore":
		b.wg.Add(1)
		go func(r Request) {
			defer b.wg.Done()
			res, err := b.trash.Restore(trashed{Path: r.Path, Trash: r.Trash})
			if err != nil {
				b.sender.SendError(r.ID, err.Error())
				return
			}
			b.sender.SendResult(r.ID, res)
		}(req)

	case "complete":
		b.wg.Add(1)
		go func(r Request) {
			defer b.wg.Done()
			b.sender.SendResult(r.ID, completeDir(b.cfg.Home, r.Prefix))
		}(req)

	case "info":
		b.wg.Add(1)
		go func(r Request) {
			defer b.wg.Done()
			b.sender.SendResult(r.ID, b.ptys.Info(r.Sids))
		}(req)

	default:
		b.sender.SendError(req.ID, "unknown method "+req.Method)
	}
}

func (b *Bridge) handleHookPacket(pkt hookPacket) {
	s := b.ptys.Get(pkt.Sid)
	if s == nil {
		return
	}
	s.MarkHookSignal(time.Now())
	// 子代理还在等审批时主线程也会停下来，别让「已完成」把待审批冲掉
	if pkt.Kind == "done" && s.Status() == statusBlocked {
		return
	}
	_ = b.sender.Send(signalEvent{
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
	if s == nil {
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
	_ = b.sender.Send(signalEvent{
		Type:    "signal",
		Sid:     sid,
		Kind:    n.Kind,
		Source:  "osc",
		Title:   n.Title,
		Message: n.Message,
	})
}
