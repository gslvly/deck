package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBridgeFullProtocolAndSignals(t *testing.T) {
	home := t.TempDir()
	subDir := filepath.Join(home, "sub")
	if err := os.Mkdir(subDir, 0o755); err != nil {
		t.Fatal(err)
	}

	h := startTestBridge(t, home, 200*time.Millisecond)
	defer h.close()

	// 1. hello + unknown method
	resp := h.call("hello", nil)
	if resp.Error != "" {
		t.Fatalf("hello error: %s", resp.Error)
	}
	var hr helloResult
	if err := json.Unmarshal(resp.Result, &hr); err != nil {
		t.Fatal(err)
	}
	if hr.Home != home || hr.Socket != h.bridge.SocketPath() {
		t.Fatalf("unexpected hello result: %+v", hr)
	}

	bad := h.call("noSuchMethod", nil)
	if !strings.Contains(bad.Error, "unknown method") {
		t.Fatalf("expected unknown method error, got %+v", bad)
	}

	// 2. list / stat / complete / watch
	resp = h.call("list", map[string]any{"path": "~"})
	var lr listResult
	if err := json.Unmarshal(resp.Result, &lr); err != nil {
		t.Fatal(err)
	}
	if len(lr.Entries) != 1 || lr.Entries[0].Name != "sub" || !lr.Entries[0].Dir {
		t.Fatalf("unexpected list result: %+v", lr)
	}

	resp = h.call("watch", map[string]any{"path": "~/sub"})
	if string(resp.Result) != "true" {
		t.Fatalf("watch result = %s, want true", resp.Result)
	}
	if err := os.WriteFile(filepath.Join(subDir, "hello.txt"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	fsEv := h.waitEvent(2*time.Second, func(m rawMsg) bool {
		return m.Type == "fs" && m.Path == subDir
	})
	if fsEv.Path != subDir {
		t.Fatalf("unexpected fs event: %+v", fsEv)
	}
	_ = h.call("unwatch", map[string]any{"path": "~/sub"})

	// 3. spawn PTY + verify DECK_SESSION & DECK_SOCKET + Chinese UTF-8 + resize + info (idle & busy)
	resp = h.call("spawn", map[string]any{"cwd": "~", "cols": 100, "rows": 30})
	if resp.Error != "" {
		t.Fatalf("spawn error: %s", resp.Error)
	}
	var sr spawnResult
	if err := json.Unmarshal(resp.Result, &sr); err != nil {
		t.Fatal(err)
	}
	if sr.Sid != 1 || sr.PID <= 0 || sr.Cwd != home {
		t.Fatalf("unexpected spawn result: %+v", sr)
	}

	// Check env vars, UTF-8, arithmetic.
	h.call("write", map[string]any{
		"sid": sr.Sid,
		"d":   "printf 'ENV:%s|%s|中文-%d\\n' \"$DECK_SESSION\" \"$DECK_SOCKET\" \"$((40+2))\"\r",
	})
	h.waitOutputContains(sr.Sid, "ENV:1|"+h.bridge.SocketPath()+"|中文-42", 4*time.Second)

	// Idle info: must include current directory.
	resp = h.call("info", map[string]any{"sids": []int{sr.Sid, 999}})
	var infos []map[string]any
	if err := json.Unmarshal(resp.Result, &infos); err != nil {
		t.Fatal(err)
	}
	if len(infos) != 2 || infos[0]["alive"] != true || infos[0]["busy"] != false || infos[0]["cwd"] != home || infos[1]["alive"] != false {
		t.Fatalf("unexpected idle info: %+v", infos)
	}

	// Busy info (foreground sleep in subDir).
	h.call("write", map[string]any{"sid": sr.Sid, "d": "cd sub && sleep 30\r"})
	deadline := time.Now().Add(3 * time.Second)
	var busyOK bool
	for time.Now().Before(deadline) {
		resp = h.call("info", map[string]any{"sids": []int{sr.Sid}})
		_ = json.Unmarshal(resp.Result, &infos)
		if len(infos) == 1 && infos[0]["busy"] == true && infos[0]["fg"] == "sleep" && infos[0]["cwd"] == subDir {
			busyOK = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !busyOK {
		t.Fatalf("expected busy info with fg=sleep cwd=%s, last=%+v", subDir, infos)
	}

	// Resize + Ctrl-C + stty size.
	h.call("resize", map[string]any{"sid": sr.Sid, "cols": 120, "rows": 40})
	h.call("write", map[string]any{"sid": sr.Sid, "d": "\x03"})
	time.Sleep(150 * time.Millisecond)
	h.call("write", map[string]any{"sid": sr.Sid, "d": "stty size\r"})
	h.waitOutputContains(sr.Sid, "40 120", 3*time.Second)

	// 4. Signal from hook (via Unix socket) + OSC deduplication within window.
	env := map[string]string{
		"DECK_SESSION": "1",
		"DECK_SOCKET":  h.bridge.SocketPath(),
	}
	if err := runHook(nil, strings.NewReader(`{"hook_event_name":"Notification","notification_type":"permission_prompt","message":"Allow Edit?"}`), func(k string) string { return env[k] }); err != nil {
		t.Fatal(err)
	}
	sigEv := h.waitEvent(2*time.Second, func(m rawMsg) bool {
		return m.Type == "signal" && m.Sid == sr.Sid && m.Source == "hook" && m.Kind == "approval"
	})
	if sigEv.Message != "Allow Edit?" {
		t.Fatalf("unexpected hook signal: %+v", sigEv)
	}

	// Emit an OSC notification immediately (within 200ms dedupe window) -> should be suppressed.
	h.call("write", map[string]any{"sid": sr.Sid, "d": "printf '\\033]9;Suppressed OSC\\007'\r"})
	time.Sleep(100 * time.Millisecond)

	// Wait past dedupe window (200ms) and emit OSC 777 notification -> should arrive!
	time.Sleep(250 * time.Millisecond)
	h.call("write", map[string]any{"sid": sr.Sid, "d": "printf '\\033]777;notify;Codex;Task done\\007'\r"})
	oscEv := h.waitEvent(3*time.Second, func(m rawMsg) bool {
		return m.Type == "signal" && m.Sid == sr.Sid && m.Source == "osc" && m.Kind == "done" && m.Title == "Codex"
	})
	if oscEv.Message != "Task done" {
		t.Fatalf("unexpected osc signal: %+v", oscEv)
	}

	// Verify suppressed OSC was indeed not emitted.
	h.mu.Lock()
	for _, e := range h.events {
		if e.Type == "signal" && e.Message == "Suppressed OSC" {
			h.mu.Unlock()
			t.Fatalf("expected OSC inside dedupe window to be suppressed, got %+v", e)
		}
	}
	h.mu.Unlock()

	// 5. Kill session -> exit event.
	h.call("kill", map[string]any{"sid": sr.Sid})
	h.waitEvent(3*time.Second, func(m rawMsg) bool {
		return m.Type == "exit" && m.Sid == sr.Sid
	})
}

func TestBridgeEdgeCasesAndShutdownCleanup(t *testing.T) {
	home := t.TempDir()
	h := startTestBridge(t, home, 100*time.Millisecond)
	sockPath := h.bridge.SocketPath()

	// Spawn a session, wait for shell to finish startup (so interactive signal handlers
	// are installed even if test runner inherited SIGHUP=SIG_IGN), then kill via notification (no id).
	resp := h.call("spawn", map[string]any{"cwd": "~", "cols": 80, "rows": 24})
	var sr spawnResult
	if err := json.Unmarshal(resp.Result, &sr); err != nil {
		t.Fatal(err)
	}
	h.call("write", map[string]any{"sid": sr.Sid, "d": "echo READY_FOR_KILL\r"})
	h.waitOutputContains(sr.Sid, "READY_FOR_KILL", 3*time.Second)

	// Signal for unknown sid must be ignored.
	_ = sendHookPacket(sockPath, hookPacket{Sid: 9999, Kind: "done", Source: "hook", Message: "ghost"})

	// Send fire-and-forget notification without id.
	if _, err := h.inW.Write([]byte(`{"m":"kill","sid":1}` + "\n")); err != nil {
		t.Fatal(err)
	}
	h.waitEvent(3*time.Second, func(m rawMsg) bool {
		return m.Type == "exit" && m.Sid == sr.Sid
	})

	// Signal for already-exited sid must also be ignored.
	_ = sendHookPacket(sockPath, hookPacket{Sid: sr.Sid, Kind: "done", Source: "hook", Message: "dead"})
	time.Sleep(80 * time.Millisecond)

	h.mu.Lock()
	for _, e := range h.events {
		if e.Type == "signal" {
			h.mu.Unlock()
			t.Fatalf("unexpected signal for unknown/dead sid: %+v", e)
		}
	}
	h.mu.Unlock()

	// Graceful shutdown on stdin EOF removes Unix socket.
	h.close()
	if _, err := os.Stat(sockPath); !os.IsNotExist(err) {
		t.Fatalf("expected socket %s to be removed on shutdown, stat err=%v", sockPath, err)
	}
}

func TestBridgeInfoCurrentDirectory(t *testing.T) {
	home := t.TempDir()
	dirA := filepath.Join(home, "alpha")
	dirB := filepath.Join(home, "beta")
	dirSub := filepath.Join(dirA, "nested")
	for _, d := range []string{dirA, dirB, dirSub} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	h := startTestBridge(t, home, 100*time.Millisecond)
	defer h.close()

	spawn := func(cwd string) int {
		t.Helper()
		resp := h.call("spawn", map[string]any{"cwd": cwd, "cols": 80, "rows": 24})
		if resp.Error != "" {
			t.Fatalf("spawn %s error: %s", cwd, resp.Error)
		}
		var sr spawnResult
		if err := json.Unmarshal(resp.Result, &sr); err != nil {
			t.Fatal(err)
		}
		return sr.Sid
	}

	sid1 := spawn(dirA)
	sid2 := spawn(dirB)

	queryInfo := func(sids ...int) []map[string]any {
		t.Helper()
		resp := h.call("info", map[string]any{"sids": sids})
		if resp.Error != "" {
			t.Fatalf("info error: %s", resp.Error)
		}
		var out []map[string]any
		if err := json.Unmarshal(resp.Result, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	waitInfo := func(timeout time.Duration, sids []int, check func([]map[string]any) bool) []map[string]any {
		t.Helper()
		deadline := time.Now().Add(timeout)
		var last []map[string]any
		for time.Now().Before(deadline) {
			last = queryInfo(sids...)
			if check(last) {
				return last
			}
			time.Sleep(40 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for info condition; last=%+v", last)
		return nil
	}

	// 1. Both sessions start idle in their respective initial directories.
	waitInfo(3*time.Second, []int{sid1, sid2}, func(infos []map[string]any) bool {
		return len(infos) == 2 &&
			infos[0]["alive"] == true && infos[0]["busy"] == false && infos[0]["cwd"] == dirA &&
			infos[1]["alive"] == true && infos[1]["busy"] == false && infos[1]["cwd"] == dirB
	})

	// 2. Shell 1 changes directory while idle -> info reflects updated idle cwd for sid1 only.
	h.call("write", map[string]any{"sid": sid1, "d": "cd nested && echo CD_DONE\r"})
	h.waitOutputContains(sid1, "CD_DONE", 3*time.Second)

	waitInfo(3*time.Second, []int{sid1, sid2}, func(infos []map[string]any) bool {
		return len(infos) == 2 &&
			infos[0]["busy"] == false && infos[0]["cwd"] == dirSub &&
			infos[1]["busy"] == false && infos[1]["cwd"] == dirB
	})

	// 3. Foreground subshell changes to another directory (dirB) while shell 1 stays in dirSub.
	h.call("write", map[string]any{"sid": sid1, "d": "bash -c 'cd \"" + dirB + "\" && exec sleep 30'\r"})
	waitInfo(3*time.Second, []int{sid1}, func(infos []map[string]any) bool {
		return len(infos) == 1 && infos[0]["busy"] == true && infos[0]["fg"] == "sleep" && infos[0]["cwd"] == dirB
	})

	// After Ctrl-C, shell 1 is idle again and back to dirSub.
	h.call("write", map[string]any{"sid": sid1, "d": "\x03"})
	waitInfo(3*time.Second, []int{sid1}, func(infos []map[string]any) bool {
		return len(infos) == 1 && infos[0]["busy"] == false && infos[0]["cwd"] == dirSub
	})

	// 4. Pipeline where process-group leader exits immediately (`true | sleep 30`):
	// should still resolve fg="sleep" and cwd=dirB from live member of the process group.
	h.call("write", map[string]any{"sid": sid2, "d": "true | sleep 30\r"})
	waitInfo(3*time.Second, []int{sid2}, func(infos []map[string]any) bool {
		return len(infos) == 1 && infos[0]["busy"] == true && infos[0]["fg"] == "sleep" && infos[0]["cwd"] == dirB
	})
	h.call("write", map[string]any{"sid": sid2, "d": "\x03"})

	// 5. A title set by the foreground program is reported while it runs, but one set by the
	// shell itself (prompt) is not attributed to the next program.
	h.call("write", map[string]any{"sid": sid1, "d": "bash -c 'printf \"\\033]0;my topic\\007\"; sleep 30; :'\r"})
	waitInfo(3*time.Second, []int{sid1}, func(infos []map[string]any) bool {
		return len(infos) == 1 && infos[0]["busy"] == true && infos[0]["title"] == "my topic"
	})
	h.call("write", map[string]any{"sid": sid1, "d": "\x03"})
	waitInfo(3*time.Second, []int{sid1}, func(infos []map[string]any) bool {
		return len(infos) == 1 && infos[0]["busy"] == false && infos[0]["title"] == ""
	})
	h.call("write", map[string]any{"sid": sid1, "d": "printf '\\033]0;shell title\\007TITLE_%s\\n' SET\r"})
	h.waitOutputContains(sid1, "TITLE_SET", 3*time.Second)
	h.call("write", map[string]any{"sid": sid1, "d": "sleep 30\r"})
	waitInfo(3*time.Second, []int{sid1}, func(infos []map[string]any) bool {
		return len(infos) == 1 && infos[0]["fg"] == "sleep" && infos[0]["title"] == ""
	})
	h.call("write", map[string]any{"sid": sid1, "d": "\x03"})
}

func TestSplitUTF8Complete(t *testing.T) {
	// "中文" is 6 bytes: [e4 b8 ad] [e4 b6 87 -> wait: e6 96 87]
	full := []byte("hello中文")
	// Split right after first byte of '文' (index 8: "hello中" + 1 byte of '文')
	c1, r1 := splitUTF8Complete(full[:9])
	if string(c1) != "hello中" || len(r1) != 1 {
		t.Fatalf("split 1: complete=%q rem=%x", c1, r1)
	}
	// Combine remainder with rest of '文'
	combined := append(r1, full[9:]...)
	c2, r2 := splitUTF8Complete(combined)
	if string(c2) != "文" || len(r2) != 0 {
		t.Fatalf("split 2: complete=%q rem=%x", c2, r2)
	}
}

func TestPrettyCmd(t *testing.T) {
	cases := []struct {
		comm string
		argv []string
		want string
	}{
		{"node", []string{"/usr/bin/node", "/home/edy/.local/lib/node_modules/@anthropic-ai/claude-code/cli.js"}, "claude"},
		{"node", []string{"node", "/home/edy/.local/lib/node_modules/@openai/codex/bin/codex.js"}, "codex"},
		{"node", []string{"node", "/home/edy/app/server.js"}, "server.js"},
		{"python3", []string{"/usr/bin/python3", "train.py"}, "train.py"},
		{"2.1.347", []string{"/home/edy/.local/share/claude/versions/2.1.347"}, "claude"},
		{"MainThread", []string{"/usr/bin/claude"}, "claude"},
		{"sleep", []string{"sleep", "30"}, ""},
		{"bash", []string{"bash", "/Users/gs/.local/bin/agy-ram", "--conversation=1"}, "agy-ram"},
		{"bash", []string{"bash", "-c", "sleep 1"}, ""},
		{"zsh", []string{"/bin/zsh", "-l"}, ""},
		{"zsh", []string{"-zsh"}, ""},
	}
	for _, tc := range cases {
		if got := prettyCmd(tc.comm, tc.argv); got != tc.want {
			t.Errorf("prettyCmd(%q, %v) = %q, want %q", tc.comm, tc.argv, got, tc.want)
		}
	}
}
