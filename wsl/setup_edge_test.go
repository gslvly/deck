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

func jsonObjectKeys(t *testing.T, data []byte) []string {
	t.Helper()
	doc, err := parseJSONObjectDoc(data)
	if err != nil {
		t.Fatalf("parseJSONObjectDoc failed: %v\n%s", err, string(data))
	}
	keys := make([]string, 0, len(doc.root.obj.members))
	for _, m := range doc.root.obj.members {
		keys = append(keys, m.key)
	}
	return keys
}

func TestSetupPreservesKeyOrderAndStyleByteForByte(t *testing.T) {
	cases := []struct {
		name              string
		original          string
		wantInstalledKeys []string
		wantIndentPrefix  string // expected prefix on newly inserted lines when non-empty
	}{
		{
			name: "4-space indent with non-alphabetical root and hooks keys",
			original: "{\n" +
				"    \"zeta\": true,\n" +
				"    \"alpha\": 1,\n" +
				"    \"hooks\": {\n" +
				"        \"Stop\": [\n" +
				"            {\n" +
				"                \"hooks\": [\n" +
				"                    {\n" +
				"                        \"type\": \"command\",\n" +
				"                        \"command\": \"echo stop\"\n" +
				"                    }\n" +
				"                ]\n" +
				"            }\n" +
				"        ],\n" +
				"        \"PreToolUse\": [\n" +
				"            {\n" +
				"                \"matcher\": \"Bash\",\n" +
				"                \"hooks\": [\n" +
				"                    {\n" +
				"                        \"type\": \"command\",\n" +
				"                        \"command\": \"rtk hook claude\"\n" +
				"                    }\n" +
				"                ]\n" +
				"            }\n" +
				"        ]\n" +
				"    },\n" +
				"    \"middle\": {\n" +
				"        \"second\": 2,\n" +
				"        \"first\": 1\n" +
				"    }\n" +
				"}\n",
			wantInstalledKeys: []string{"zeta", "alpha", "hooks", "middle"},
			wantIndentPrefix:  "\n        \"Notification\": [",
		},
		{
			name: "tab indent without hooks key, blank line, inline array and escaped unicode",
			original: "{\n" +
				"\t\"zKey\": 1.00,\n" +
				"\n" +
				"\t\"unicode\": \"\\u4e2d\\u6587\",\n" +
				"\t\"inlineObj\": { \"b\": [1, 2, 3], \"a\": true },\n" +
				"\t\"aKey\": \"end\"\n" +
				"}\n",
			wantInstalledKeys: []string{"zKey", "unicode", "inlineObj", "aKey", "hooks"},
			wantIndentPrefix:  "\n\t\"hooks\": {\n\t\t\"Notification\": [",
		},
		{
			name: "CRLF 2-space indent without trailing newline",
			original: "{\r\n" +
				"  \"model\": \"opus\",\r\n" +
				"  \"alwaysThinkingEnabled\": true,\r\n" +
				"  \"hooks\": {\r\n" +
				"    \"Notification\": [\r\n" +
				"      {\r\n" +
				"        \"matcher\": \"idle_prompt\",\r\n" +
				"        \"hooks\": [\r\n" +
				"          {\r\n" +
				"            \"type\": \"command\",\r\n" +
				"            \"command\": \"echo idle\"\r\n" +
				"          }\r\n" +
				"        ]\r\n" +
				"      }\r\n" +
				"    ]\r\n" +
				"  }\r\n" +
				"}",
			wantInstalledKeys: []string{"model", "alwaysThinkingEnabled", "hooks"},
			wantIndentPrefix:  "\r\n    \"Stop\": [",
		},
		{
			name:              "compact minified JSON without spaces",
			original:          `{"z":1,"a":2}`,
			wantInstalledKeys: []string{"z", "a", "hooks"},
			wantIndentPrefix:  `,"hooks":{"Notification":[`,
		},
		{
			name:              "compact single-line JSON with spaces",
			original:          `{"bigInt": 9007199254740993}`,
			wantInstalledKeys: []string{"bigInt", "hooks"},
			wantIndentPrefix:  `, "hooks": {"Notification": [`,
		},
		{
			name:              "empty object with trailing newline",
			original:          "{}\n",
			wantInstalledKeys: []string{"hooks"},
			wantIndentPrefix:  "\n  \"hooks\": {",
		},
		{
			name:              "empty object without trailing newline",
			original:          "{}",
			wantInstalledKeys: []string{"hooks"},
			wantIndentPrefix:  "\n  \"hooks\": {",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			settingsPath := filepath.Join(home, ".claude", "settings.json")
			if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(settingsPath, []byte(tc.original), 0o644); err != nil {
				t.Fatal(err)
			}
			getenv := testEnvWithHome(home)

			// 1. Install Deck hooks.
			if err := runSetup(nil, &bytes.Buffer{}, getenv); err != nil {
				t.Fatalf("setup failed: %v", err)
			}
			installedBytes, err := os.ReadFile(settingsPath)
			if err != nil {
				t.Fatal(err)
			}
			// Must remain valid JSON.
			_ = readJSONFile(t, settingsPath)

			// Verify root key order is preserved.
			gotKeys := jsonObjectKeys(t, installedBytes)
			if !reflect.DeepEqual(gotKeys, tc.wantInstalledKeys) {
				t.Fatalf("installed root key order changed:\ngot  = %v\nwant = %v\nfile:\n%s", gotKeys, tc.wantInstalledKeys, string(installedBytes))
			}

			// Verify indentation / formatting style is preserved on newly added content.
			if tc.wantIndentPrefix != "" && !strings.Contains(string(installedBytes), tc.wantIndentPrefix) {
				t.Fatalf("installed file did not preserve style (missing %q):\n%s", tc.wantIndentPrefix, string(installedBytes))
			}

			// Verify --status succeeds.
			if err := runSetup([]string{"--status"}, &bytes.Buffer{}, getenv); err != nil {
				t.Fatalf("--status failed after install: %v", err)
			}

			// 2. Idempotent second install does not change a single byte.
			var out bytes.Buffer
			if err := runSetup(nil, &out, getenv); err != nil {
				t.Fatalf("second setup failed: %v", err)
			}
			if !strings.Contains(out.String(), "无需修改") {
				t.Fatalf("expected no-op on second setup, got %q", out.String())
			}
			secondBytes, err := os.ReadFile(settingsPath)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(installedBytes, secondBytes) {
				t.Fatalf("second setup changed file:\nBEFORE:\n%q\nAFTER:\n%q", string(installedBytes), string(secondBytes))
			}

			// 3. Uninstall restores exact original file byte-for-byte.
			if err := runSetup([]string{"--uninstall"}, &bytes.Buffer{}, getenv); err != nil {
				t.Fatalf("uninstall failed: %v", err)
			}
			restoredBytes, err := os.ReadFile(settingsPath)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(restoredBytes, []byte(tc.original)) {
				t.Fatalf("install then uninstall did not restore original file byte-for-byte:\nGOT:\n%q\nWANT:\n%q", string(restoredBytes), tc.original)
			}
		})
	}
}
