package main

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWinPathToWSL(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`C:\Users\EDY\AppData\Local`, "/mnt/c/Users/EDY/AppData/Local"},
		{`D:\Work\Deck`, "/mnt/d/Work/Deck"},
		{`C:\`, "/mnt/c"},
	}
	for _, tc := range cases {
		got, err := winPathToWSL(tc.in)
		if err != nil {
			t.Fatalf("winPathToWSL(%q) err: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("winPathToWSL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRunOpenWithFakeDeckExe(t *testing.T) {
	tmp := t.TempDir()
	targetDir := filepath.Join(tmp, "项目 dir")
	if err := os.Mkdir(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}

	outFile := filepath.Join(tmp, "args.txt")
	fakeExe := filepath.Join(tmp, "fake-deck.sh")
	script := "#!/bin/sh\nprintf '%s' \"$1\" > \"" + outFile + "\"\n"
	if err := os.WriteFile(fakeExe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	env := map[string]string{"DECK_EXE": fakeExe}
	if err := runOpen([]string{targetDir}, func(k string) string { return env[k] }); err != nil {
		t.Fatalf("runOpen failed: %v", err)
	}

	// Detached process writes asynchronously; poll briefly.
	deadline := time.Now().Add(2 * time.Second)
	var got string
	for time.Now().Before(deadline) {
		b, err := os.ReadFile(outFile)
		if err == nil && len(b) > 0 {
			got = string(b)
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	want := "--open=" + url.PathEscape(targetDir)
	if got != want {
		t.Fatalf("fake Deck.exe received %q, want %q", got, want)
	}

	// Non-directory must fail.
	notDir := filepath.Join(tmp, "file.txt")
	if err := os.WriteFile(notDir, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runOpen([]string{notDir}, func(k string) string { return env[k] }); err == nil || !strings.Contains(err.Error(), "不是目录") {
		t.Fatalf("expected error for file path, got %v", err)
	}
}
