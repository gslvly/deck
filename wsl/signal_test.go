package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseClaudeHook(t *testing.T) {
	cases := []struct {
		name        string
		stdin       string
		arg         string
		wantOK      bool
		wantKind    string
		wantMsg     string
		wantSubtype string
		wantTool    string
		wantDetail  string
	}{
		{
			name:        "Notification permission_prompt",
			stdin:       `{"hook_event_name":"Notification","notification_type":"permission_prompt","title":"Claude Code","message":"Allow Bash?"}`,
			wantOK:      true,
			wantKind:    "approval",
			wantMsg:     "Allow Bash?",
			wantSubtype: "permission",
		},
		{
			name:        "Notification elicitation_dialog",
			stdin:       `{"hook_event_name":"Notification","notification_type":"elicitation_dialog","message":"Choose option"}`,
			wantOK:      true,
			wantKind:    "approval",
			wantMsg:     "Choose option",
			wantSubtype: "elicitation",
		},
		{
			name:   "Notification idle_prompt ignored",
			stdin:  `{"hook_event_name":"Notification","notification_type":"idle_prompt","message":"Idle"}`,
			wantOK: false,
		},
		{
			name:   "Notification auth_success ignored",
			stdin:  `{"hook_event_name":"Notification","notification_type":"auth_success","message":"OK"}`,
			wantOK: false,
		},
		{
			name:     "Stop with last_assistant_message",
			stdin:    `{"hook_event_name":"Stop","stop_hook_active":false,"last_assistant_message":"All tests\npassed!"}`,
			wantOK:   true,
			wantKind: "done",
			wantMsg:  "All tests passed!",
		},
		{
			name:        "PermissionRequest with tool_name",
			stdin:       `{"hook_event_name":"PermissionRequest","tool_name":"Bash"}`,
			wantOK:      true,
			wantKind:    "approval",
			wantMsg:     "Permission requested: Bash",
			wantSubtype: "permission",
			wantTool:    "Bash",
		},
		{
			name:        "PermissionRequest Bash with command and description",
			stdin:       `{"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"cd /home/edy/deck && git clean -n","description":"预演清理未跟踪文件"}}`,
			wantOK:      true,
			wantKind:    "approval",
			wantMsg:     "预演清理未跟踪文件",
			wantSubtype: "permission",
			wantTool:    "Bash",
			wantDetail:  "cd /home/edy/deck && git clean -n",
		},
		{
			name:        "PermissionRequest Edit shows file path",
			stdin:       `{"hook_event_name":"PermissionRequest","tool_name":"Edit","tool_input":{"file_path":"/home/edy/deck/README.md","old_string":"a","new_string":"b"}}`,
			wantOK:      true,
			wantKind:    "approval",
			wantMsg:     "Permission requested: Edit",
			wantTool:    "Edit",
			wantDetail:  "/home/edy/deck/README.md",
			wantSubtype: "permission",
		},
		{
			name:        "PermissionRequest MCP tool falls back to JSON",
			stdin:       `{"hook_event_name":"PermissionRequest","tool_name":"mcp__db__run","tool_input":{"sql":"select 1"}}`,
			wantOK:      true,
			wantKind:    "approval",
			wantTool:    "mcp__db__run",
			wantDetail:  `{"sql":"select 1"}`,
			wantSubtype: "permission",
		},
		{
			name:     "CLI arg fallback",
			stdin:    `{}`,
			arg:      "Stop",
			wantOK:   true,
			wantKind: "done",
		},
		{
			name:   "Unknown event ignored",
			stdin:  `{"hook_event_name":"PreToolUse"}`,
			wantOK: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pkt, ok := parseClaudeHook([]byte(tc.stdin), tc.arg)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if pkt.Kind != tc.wantKind {
				t.Errorf("kind = %q, want %q", pkt.Kind, tc.wantKind)
			}
			if tc.wantMsg != "" && pkt.Message != tc.wantMsg {
				t.Errorf("msg = %q, want %q", pkt.Message, tc.wantMsg)
			}
			if pkt.Subtype != tc.wantSubtype {
				t.Errorf("subtype = %q, want %q", pkt.Subtype, tc.wantSubtype)
			}
			if pkt.Tool != tc.wantTool {
				t.Errorf("tool = %q, want %q", pkt.Tool, tc.wantTool)
			}
			if pkt.Detail != tc.wantDetail {
				t.Errorf("detail = %q, want %q", pkt.Detail, tc.wantDetail)
			}
		})
	}
}

func TestRunHookOutsideDeckExitsCleanly(t *testing.T) {
	// No DECK_SESSION -> must exit nil immediately without connecting anywhere.
	err := runHook(nil, strings.NewReader(`{"hook_event_name":"Stop"}`), func(string) string { return "" })
	if err != nil {
		t.Fatalf("expected nil error outside Deck, got %v", err)
	}
}

func TestRunHookMissingSocketDoesNotFail(t *testing.T) {
	missingSock := filepath.Join(t.TempDir(), "nonexistent.sock")
	env := map[string]string{
		"DECK_SESSION": "1",
		"DECK_SOCKET":  missingSock,
	}
	err := runHook(nil, strings.NewReader(`{"hook_event_name":"Stop"}`), func(k string) string { return env[k] })
	if err != nil {
		t.Fatalf("expected nil error when bridge socket is down, got %v", err)
	}
}

func TestSignalServerAndHookRoundTrip(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "test.sock")
	ch := make(chan hookPacket, 4)

	srv, err := newSignalServer(sock, func(pkt hookPacket) {
		ch <- pkt
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	env := map[string]string{
		"DECK_SESSION": "7",
		"DECK_SOCKET":  sock,
	}
	payload := `{"hook_event_name":"Notification","notification_type":"permission_prompt","title":"Claude","message":"Run go test?"}`
	if err := runHook(nil, strings.NewReader(payload), func(k string) string { return env[k] }); err != nil {
		t.Fatal(err)
	}

	select {
	case pkt := <-ch:
		if pkt.Sid != 7 || pkt.Kind != "approval" || pkt.Source != "hook" || pkt.Message != "Run go test?" {
			t.Fatalf("unexpected packet: %+v", pkt)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for hook packet")
	}
}
