package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func testEnvWithHome(home string) func(string) string {
	return func(k string) string {
		if k == "HOME" {
			return home
		}
		return ""
	}
}

func readJSONFile(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	obj, err := decodeJSONObject(b)
	if err != nil {
		t.Fatalf("invalid JSON in %s: %v\n%s", path, err, string(b))
	}
	return obj
}

func TestSetupFreshInstallIdempotentAndUninstall(t *testing.T) {
	home := t.TempDir()
	settingsPath := filepath.Join(home, ".claude", "settings.json")
	deckBin := filepath.Join(home, ".local", "bin", "deck")
	getenv := testEnvWithHome(home)

	// Status before install -> returns error, does not create file.
	var statusBuf bytes.Buffer
	if err := runSetup([]string{"--status"}, &statusBuf, getenv); err == nil {
		t.Fatalf("expected --status to fail before install, out=%q", statusBuf.String())
	}
	if _, err := os.Stat(settingsPath); !os.IsNotExist(err) {
		t.Fatalf("status check must not create settings.json, stat err=%v", err)
	}

	// Uninstall before install -> clean no-op, does not create file.
	var out bytes.Buffer
	if err := runSetup([]string{"--uninstall"}, &out, getenv); err != nil {
		t.Fatalf("uninstall on missing file failed: %v", err)
	}
	if _, err := os.Stat(settingsPath); !os.IsNotExist(err) {
		t.Fatalf("uninstall must not create settings.json, stat err=%v", err)
	}

	// 1. Fresh install creates ~/.claude/settings.json with Notification + Stop hooks.
	out.Reset()
	if err := runSetup(nil, &out, getenv); err != nil {
		t.Fatalf("fresh setup failed: %v", err)
	}
	if !strings.Contains(out.String(), "已合并") {
		t.Fatalf("unexpected setup output: %q", out.String())
	}

	root := readJSONFile(t, settingsPath)
	hooks := root["hooks"].(map[string]any)
	notifGroups := hooks["Notification"].([]any)
	stopGroups := hooks["Stop"].([]any)
	if len(notifGroups) != 1 || len(stopGroups) != 1 {
		t.Fatalf("unexpected group counts: Notification=%d Stop=%d", len(notifGroups), len(stopGroups))
	}

	ng := notifGroups[0].(map[string]any)
	if ng["matcher"] != "permission_prompt|elicitation_dialog" {
		t.Fatalf("unexpected Notification matcher: %v", ng["matcher"])
	}
	nh := ng["hooks"].([]any)[0].(map[string]any)
	if nh["type"] != "command" || nh["command"] != deckBin+" hook Notification" {
		t.Fatalf("unexpected Notification handler: %+v", nh)
	}

	sg := stopGroups[0].(map[string]any)
	if _, hasMatcher := sg["matcher"]; hasMatcher {
		t.Fatalf("Stop group should not have matcher: %+v", sg)
	}
	sh := sg["hooks"].([]any)[0].(map[string]any)
	if sh["type"] != "command" || sh["command"] != deckBin+" hook Stop" {
		t.Fatalf("unexpected Stop handler: %+v", sh)
	}

	// Status after install -> succeeds.
	statusBuf.Reset()
	if err := runSetup([]string{"--status"}, &statusBuf, getenv); err != nil {
		t.Fatalf("expected --status to succeed after install: %v (%s)", err, statusBuf.String())
	}

	// 2. Idempotent second run -> reports unchanged and does not duplicate hooks.
	firstBytes, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := runSetup(nil, &out, getenv); err != nil {
		t.Fatalf("second setup failed: %v", err)
	}
	if !strings.Contains(out.String(), "无需修改") {
		t.Fatalf("expected idempotent no-op message, got: %q", out.String())
	}
	secondBytes, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(firstBytes, secondBytes) {
		t.Fatalf("idempotent setup modified file:\nBEFORE:\n%s\nAFTER:\n%s", firstBytes, secondBytes)
	}

	// 3. Uninstall removes Deck hooks and removes empty hooks object.
	out.Reset()
	if err := runSetup([]string{"--uninstall"}, &out, getenv); err != nil {
		t.Fatalf("uninstall failed: %v", err)
	}
	if !strings.Contains(out.String(), "已卸载") {
		t.Fatalf("unexpected uninstall output: %q", out.String())
	}
	rootAfter := readJSONFile(t, settingsPath)
	if _, hasHooks := rootAfter["hooks"]; hasHooks {
		t.Fatalf("expected empty hooks object to be removed after uninstall, got: %+v", rootAfter)
	}

	// Status after uninstall -> fails again.
	if err := runSetup([]string{"--status"}, &statusBuf, getenv); err == nil {
		t.Fatalf("expected --status to fail after uninstall")
	}

	// Second uninstall -> clean no-op.
	out.Reset()
	if err := runSetup([]string{"uninstall"}, &out, getenv); err != nil {
		t.Fatalf("second uninstall failed: %v", err)
	}
	if !strings.Contains(out.String(), "无需修改") {
		t.Fatalf("expected no-op message on second uninstall, got: %q", out.String())
	}
}

func TestSetupPreservesExistingHooksAndSettings(t *testing.T) {
	home := t.TempDir()
	claudeDir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settingsPath := filepath.Join(claudeDir, "settings.json")

	// Mirror real-world settings.json complexity: existing Stop & PreToolUse hooks,
	// shell commands with <, >, &, Unicode, numbers, booleans, nested maps.
	originalJSON := `{
  "cleanupPeriodDays": 7,
  "language": "简体中文",
  "env": {
    "CLAUDE_CODE_SHELL": "/usr/bin/bash"
  },
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [
          {
            "type": "command",
            "command": "rtk hook claude"
          }
        ]
      }
    ],
    "Stop": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "if [ -n \"$HOME\" ] && [ -x \"$HOME/bin/other\" ]; then exec cat >/dev/null 2>&1; fi",
            "timeout": 10
          }
        ]
      }
    ]
  },
  "statusLine": {
    "type": "command",
    "command": "bash /home/edy/.claude/statusline-command.sh",
    "refreshInterval": 5
  }
}
`
	if err := os.WriteFile(settingsPath, []byte(originalJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	origObj := readJSONFile(t, settingsPath)
	getenv := testEnvWithHome(home)

	// Install Deck hooks.
	if err := runSetup(nil, &bytes.Buffer{}, getenv); err != nil {
		t.Fatalf("setup merge failed: %v", err)
	}

	// File permissions preserved (0600).
	st, err := os.Stat(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("expected permissions 0600 preserved, got %o", st.Mode().Perm())
	}

	// Raw output must NOT HTML-escape && or >/dev/null.
	rawBytes, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawBytes), `\u0026`) || strings.Contains(string(rawBytes), `\u003e`) {
		t.Fatalf("JSON encoder HTML-escaped shell operators:\n%s", string(rawBytes))
	}

	merged := readJSONFile(t, settingsPath)
	if merged["language"] != "简体中文" {
		t.Fatalf("language lost: %v", merged["language"])
	}
	if !reflect.DeepEqual(merged["statusLine"], origObj["statusLine"]) {
		t.Fatalf("statusLine altered: got=%+v want=%+v", merged["statusLine"], origObj["statusLine"])
	}

	hooks := merged["hooks"].(map[string]any)
	if !reflect.DeepEqual(hooks["PreToolUse"], origObj["hooks"].(map[string]any)["PreToolUse"]) {
		t.Fatalf("PreToolUse altered")
	}

	stopGroups := hooks["Stop"].([]any)
	if len(stopGroups) != 2 {
		t.Fatalf("expected 2 Stop groups (existing + Deck), got %d", len(stopGroups))
	}
	// Existing Stop hook remains first and untouched.
	origStop0 := origObj["hooks"].(map[string]any)["Stop"].([]any)[0]
	if !reflect.DeepEqual(stopGroups[0], origStop0) {
		t.Fatalf("existing Stop hook altered:\ngot=%+v\nwant=%+v", stopGroups[0], origStop0)
	}
	if len(hooks["Notification"].([]any)) != 1 {
		t.Fatalf("expected 1 Notification group, got %+v", hooks["Notification"])
	}

	// Run setup again -> idempotent.
	if err := runSetup(nil, &bytes.Buffer{}, getenv); err != nil {
		t.Fatalf("second setup failed: %v", err)
	}
	merged2 := readJSONFile(t, settingsPath)
	if !reflect.DeepEqual(merged, merged2) {
		t.Fatalf("second setup changed settings")
	}

	// Uninstall -> must restore exact original structure (Notification removed, Stop back to 1 group).
	if err := runSetup([]string{"--uninstall"}, &bytes.Buffer{}, getenv); err != nil {
		t.Fatalf("uninstall failed: %v", err)
	}
	restored := readJSONFile(t, settingsPath)
	if !reflect.DeepEqual(restored, origObj) {
		t.Fatalf("uninstall did not restore original settings:\ngot=%+v\nwant=%+v", restored, origObj)
	}
}

func TestSetupMixedGroupAndDedupAndPathUpdate(t *testing.T) {
	home := t.TempDir()
	settingsPath := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatal(err)
	}

	// Pre-seed: Stop has a mixed group (user hook + old Deck hook) AND a duplicate Deck-only group;
	// Notification has an older `deck hook Notification` command.
	seed := `{
  "hooks": {
    "Notification": [
      {
        "matcher": "permission_prompt",
        "hooks": [
          {
            "type": "command",
            "command": "deck hook Notification"
          }
        ]
      }
    ],
    "Stop": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "/usr/local/bin/my-stop-hook"
          },
          {
            "type": "command",
            "command": "~/.local/bin/deck hook Stop"
          }
        ]
      },
      {
        "hooks": [
          {
            "type": "command",
            "command": "/old/path/deck hook Stop"
          }
        ]
      }
    ]
  }
}`
	if err := os.WriteFile(settingsPath, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	getenv := testEnvWithHome(home)
	wantBin := filepath.Join(home, ".local", "bin", "deck")

	// Setup should normalize Notification, update Stop's Deck hook in-place, and drop the duplicate Stop group.
	if err := runSetup(nil, &bytes.Buffer{}, getenv); err != nil {
		t.Fatalf("setup failed: %v", err)
	}

	after := readJSONFile(t, settingsPath)
	hooks := after["hooks"].(map[string]any)

	notifGroups := hooks["Notification"].([]any)
	if len(notifGroups) != 1 {
		t.Fatalf("expected 1 Notification group, got %d", len(notifGroups))
	}
	if notifGroups[0].(map[string]any)["matcher"] != "permission_prompt|elicitation_dialog" {
		t.Fatalf("Notification matcher not updated: %+v", notifGroups[0])
	}
	nh := notifGroups[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)
	if nh["command"] != wantBin+" hook Notification" {
		t.Fatalf("Notification command not updated: %+v", nh)
	}

	stopGroups := hooks["Stop"].([]any)
	if len(stopGroups) != 1 {
		t.Fatalf("expected duplicate Deck Stop group to be removed, got %d groups: %+v", len(stopGroups), stopGroups)
	}
	stopHandlers := stopGroups[0].(map[string]any)["hooks"].([]any)
	if len(stopHandlers) != 2 {
		t.Fatalf("expected user hook + updated Deck hook in Stop group, got %+v", stopHandlers)
	}
	if stopHandlers[0].(map[string]any)["command"] != "/usr/local/bin/my-stop-hook" {
		t.Fatalf("user hook altered: %+v", stopHandlers[0])
	}
	if stopHandlers[1].(map[string]any)["command"] != wantBin+" hook Stop" {
		t.Fatalf("Deck Stop hook not updated: %+v", stopHandlers[1])
	}

	// Uninstall must remove ONLY the Deck hook from the mixed Stop group, leaving the user hook intact.
	if err := runSetup([]string{"--uninstall"}, &bytes.Buffer{}, getenv); err != nil {
		t.Fatalf("uninstall failed: %v", err)
	}
	afterUninstall := readJSONFile(t, settingsPath)
	hooksAfter := afterUninstall["hooks"].(map[string]any)
	if _, hasNotif := hooksAfter["Notification"]; hasNotif {
		t.Fatalf("expected Notification to be deleted, got %+v", hooksAfter["Notification"])
	}
	stopAfter := hooksAfter["Stop"].([]any)
	if len(stopAfter) != 1 {
		t.Fatalf("expected 1 Stop group remaining, got %+v", stopAfter)
	}
	remHandlers := stopAfter[0].(map[string]any)["hooks"].([]any)
	if len(remHandlers) != 1 || remHandlers[0].(map[string]any)["command"] != "/usr/local/bin/my-stop-hook" {
		t.Fatalf("expected only user Stop hook remaining, got %+v", remHandlers)
	}
}

func TestSetupSpacesInPathAndHookRoundTrip(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "my home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	getenv := testEnvWithHome(home)

	if err := runSetup(nil, &bytes.Buffer{}, getenv); err != nil {
		t.Fatalf("setup with spaces in HOME failed: %v", err)
	}

	settingsPath := filepath.Join(home, ".claude", "settings.json")
	root := readJSONFile(t, settingsPath)
	hooks := root["hooks"].(map[string]any)
	notifCmd := hooks["Notification"].([]any)[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)["command"].(string)
	stopCmd := hooks["Stop"].([]any)[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)["command"].(string)

	if !strings.HasPrefix(notifCmd, "'") || !isDeckHookCommand(notifCmd) {
		t.Fatalf("expected single-quoted deck command recognized by isDeckHookCommand, got %q", notifCmd)
	}
	if !isDeckHookCommand(stopCmd) {
		t.Fatalf("stop command not recognized: %q", stopCmd)
	}

	// Verify the generated hook args actually round-trip through runHook -> signalServer.
	sock := filepath.Join(base, "deck.sock")
	ch := make(chan hookPacket, 2)
	srv, err := newSignalServer(sock, func(pkt hookPacket) { ch <- pkt })
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	hookEnv := func(k string) string {
		switch k {
		case "DECK_SESSION":
			return "3"
		case "DECK_SOCKET":
			return sock
		default:
			return ""
		}
	}

	notifWords := splitShellWords(notifCmd)
	if err := runHook(notifWords[2:], strings.NewReader(`{"hook_event_name":"Notification","notification_type":"permission_prompt","message":"Allow?"}`), hookEnv); err != nil {
		t.Fatal(err)
	}
	stopWords := splitShellWords(stopCmd)
	if err := runHook(stopWords[2:], strings.NewReader(`{"hook_event_name":"Stop","last_assistant_message":"Done!"}`), hookEnv); err != nil {
		t.Fatal(err)
	}

	gotKinds := map[string]bool{}
	for i := 0; i < 2; i++ {
		select {
		case pkt := <-ch:
			if pkt.Sid != 3 || pkt.Source != "hook" {
				t.Fatalf("unexpected packet: %+v", pkt)
			}
			gotKinds[pkt.Kind] = true
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for hook packet")
		}
	}
	if !gotKinds["approval"] || !gotKinds["done"] {
		t.Fatalf("expected approval & done signals, got %+v", gotKinds)
	}

	// Re-run setup (idempotent with spaces) and uninstall cleanly.
	var out bytes.Buffer
	if err := runSetup(nil, &out, getenv); err != nil {
		t.Fatalf("second setup failed: %v", err)
	}
	if !strings.Contains(out.String(), "无需修改") {
		t.Fatalf("expected no-op on second setup with spaces, got %q", out.String())
	}
	if err := runSetup([]string{"--uninstall"}, &bytes.Buffer{}, getenv); err != nil {
		t.Fatalf("uninstall failed: %v", err)
	}
	after := readJSONFile(t, settingsPath)
	if _, hasHooks := after["hooks"]; hasHooks {
		t.Fatalf("expected hooks removed after uninstall, got %+v", after)
	}
}

func TestSetupInvalidSettingsDoesNotCorrupt(t *testing.T) {
	home := t.TempDir()
	settingsPath := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	getenv := testEnvWithHome(home)

	cases := []struct {
		name    string
		content string
	}{
		{"malformed JSON", `{ "hooks": [`},
		{"top-level array", `[1, 2, 3]`},
		{"hooks is array", `{"hooks": []}`},
		{"hooks.Stop is object", `{"hooks": {"Stop": {}}}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(settingsPath, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := runSetup(nil, &bytes.Buffer{}, getenv); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
			got, err := os.ReadFile(settingsPath)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.content {
				t.Fatalf("invalid file was modified! got=%q want=%q", string(got), tc.content)
			}
		})
	}
}

func TestIsDeckHookCommand(t *testing.T) {
	cases := []struct {
		cmd  string
		want bool
	}{
		{"/home/edy/.local/bin/deck hook Notification", true},
		{"/home/edy/.local/bin/deck hook Stop", true},
		{"~/.local/bin/deck hook Stop", true},
		{"$HOME/.local/bin/deck hook", true},
		{"deck hook Notification", true},
		{"'/tmp/my dir/.local/bin/deck' hook Stop", true},
		{`"/tmp/my dir/.local/bin/deck" hook Notification`, true},
		{"rtk hook claude", false},
		{"/home/edy/.claude/hooks/strip-notify-idle.sh", false},
		{"echo deck hook Stop", false},
		{"/home/edy/.local/bin/deck open .", false},
		{"/home/edy/.local/bin/mydeck hook Stop", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := isDeckHookCommand(tc.cmd); got != tc.want {
			t.Errorf("isDeckHookCommand(%q) = %v, want %v", tc.cmd, got, tc.want)
		}
	}
}

func TestSetupDoesNotEncodeJSONNumbersAsFloats(t *testing.T) {
	home := t.TempDir()
	settingsPath := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settingsPath, []byte(`{"bigInt": 9007199254740993}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runSetup(nil, &bytes.Buffer{}, testEnvWithHome(home)); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	if string(raw["bigInt"]) != "9007199254740993" {
		t.Fatalf("bigInt corrupted: %s", string(raw["bigInt"]))
	}
}
