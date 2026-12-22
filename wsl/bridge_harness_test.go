package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type bridgeHarness struct {
	t      *testing.T
	bridge *Bridge
	inW    *io.PipeWriter
	done   chan error

	mu      sync.Mutex
	nextID  int
	pending map[int]chan rawMsg
	events  []rawMsg
	evCh    chan rawMsg
}

type rawMsg struct {
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"r"`
	Error   string          `json:"e"`
	Type    string          `json:"t"`
	Sid     int             `json:"sid"`
	Data    string          `json:"d"`
	Code    int             `json:"code"`
	Signal  int             `json:"signal"`
	Path    string          `json:"path"`
	Kind    string          `json:"kind"`
	Source  string          `json:"source"`
	Title   string          `json:"title"`
	Message string          `json:"message"`
	Home    string          `json:"home"`
	Socket  string          `json:"socket"`
}

func startTestBridge(t *testing.T, home string, dedupe time.Duration) *bridgeHarness {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()

	sock := filepath.Join(t.TempDir(), "bridge.sock")
	b, err := newBridge(bridgeConfig{
		Stdin:           inR,
		Stdout:          outW,
		Home:            home,
		Shell:           "/bin/bash",
		SocketPath:      sock,
		WatchDebounce:   50 * time.Millisecond,
		OSCDedupeWindow: dedupe,
	})
	if err != nil {
		t.Fatal(err)
	}

	h := &bridgeHarness{
		t:       t,
		bridge:  b,
		inW:     inW,
		done:    make(chan error, 1),
		pending: make(map[int]chan rawMsg),
		evCh:    make(chan rawMsg, 256),
	}

	go func() {
		err := b.Run(context.Background())
		_ = outW.Close()
		h.done <- err
	}()

	go func() {
		r := bufio.NewReader(outR)
		for {
			line, err := r.ReadString('\n')
			if len(line) > 0 {
				idx := strings.LastIndex(line, frameMark)
				if idx >= 0 {
					var m rawMsg
					if uerr := json.Unmarshal([]byte(strings.TrimSpace(line[idx+1:])), &m); uerr == nil {
						if m.ID > 0 {
							h.mu.Lock()
							ch := h.pending[m.ID]
							delete(h.pending, m.ID)
							h.mu.Unlock()
							if ch != nil {
								ch <- m
							}
						} else {
							h.mu.Lock()
							h.events = append(h.events, m)
							h.mu.Unlock()
							select {
							case h.evCh <- m:
							default:
							}
						}
					}
				}
			}
			if err != nil {
				return
			}
		}
	}()

	// Wait for startup ready event.
	ready := h.waitEvent(2*time.Second, func(m rawMsg) bool { return m.Type == "ready" })
	if ready.Home != home || ready.Socket != sock {
		t.Fatalf("unexpected ready event: %+v", ready)
	}
	return h
}

func (h *bridgeHarness) close() {
	_ = h.inW.Close()
	select {
	case err := <-h.done:
		if err != nil {
			h.t.Errorf("bridge exited with error: %v", err)
		}
	case <-time.After(3 * time.Second):
		h.t.Error("timed out waiting for bridge shutdown")
	}
}

func (h *bridgeHarness) call(method string, params map[string]any) rawMsg {
	h.t.Helper()
	h.mu.Lock()
	h.nextID++
	id := h.nextID
	ch := make(chan rawMsg, 1)
	h.pending[id] = ch
	h.mu.Unlock()

	req := map[string]any{"id": id, "m": method}
	for k, v := range params {
		req[k] = v
	}
	b, err := json.Marshal(req)
	if err != nil {
		h.t.Fatal(err)
	}
	if _, err := h.inW.Write(append(b, '\n')); err != nil {
		h.t.Fatal(err)
	}

	select {
	case resp := <-ch:
		return resp
	case <-time.After(5 * time.Second):
		h.t.Fatalf("timeout waiting for RPC %s (id=%d)", method, id)
		return rawMsg{}
	}
}

func (h *bridgeHarness) waitEvent(timeout time.Duration, pred func(rawMsg) bool) rawMsg {
	h.t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		h.mu.Lock()
		for _, e := range h.events {
			if pred(e) {
				h.mu.Unlock()
				return e
			}
		}
		h.mu.Unlock()

		rem := time.Until(deadline)
		if rem <= 0 {
			h.t.Fatalf("timed out waiting for matching event")
		}
		select {
		case <-h.evCh:
		case <-time.After(rem):
		}
	}
}

func (h *bridgeHarness) ptyOutput(sid int) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var sb strings.Builder
	for _, e := range h.events {
		if e.Type == "data" && e.Sid == sid {
			sb.WriteString(e.Data)
		}
	}
	return sb.String()
}

func (h *bridgeHarness) waitOutputContains(sid int, substr string, timeout time.Duration) {
	h.t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if strings.Contains(h.ptyOutput(sid), substr) {
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	h.t.Fatalf("timed out waiting for sid=%d output to contain %q; got:\n%s", sid, substr, h.ptyOutput(sid))
}
