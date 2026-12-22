package main

import (
	"strings"
	"testing"
)

func TestOSCScannerNotifications(t *testing.T) {
	var got []oscNotification
	s := newOSCScanner(func(n oscNotification) {
		got = append(got, n)
	})

	stream := strings.Join([]string{
		"normal output ",
		"\x1b]9;Codex finished task\x07",
		"\x1b]9;Approval required for Bash\x1b\\",
		"\x1b]777;notify;Codex;Turn complete\x07",
		"\x1b]777;notify;Claude;需要您的审批\x1b\\",
		// Should be ignored: ConEmu progress bar & CWD, non-notify 777, OSC 0 title
		"\x1b]9;4;1;50\x07",
		"\x1b]9;4;0\x07",
		"\x1b]9;9;/home/edy/deck\x1b\\",
		"\x1b]777;other;foo;bar\x07",
		"\x1b]0;Window Title\x07",
		// Overflowing OSC 52 clipboard must not corrupt following OSC 9
		"\x1b]52;c;" + strings.Repeat("A", 5000) + "\x07",
		"\x1b]9;5 tasks completed\x07",
	}, "")

	// Feed byte-by-byte to stress chunk boundary handling.
	for i := 0; i < len(stream); i++ {
		s.Feed([]byte{stream[i]})
	}

	want := []oscNotification{
		{Kind: "done", Message: "Codex finished task"},
		{Kind: "approval", Message: "Approval required for Bash"},
		{Kind: "done", Title: "Codex", Message: "Turn complete"},
		{Kind: "approval", Title: "Claude", Message: "需要您的审批"},
		{Kind: "done", Message: "5 tasks completed"},
	}

	if len(got) != len(want) {
		t.Fatalf("got %d notifications (%+v), want %d (%+v)", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestOSCScannerUnterminatedAndAbort(t *testing.T) {
	var got []oscNotification
	s := newOSCScanner(func(n oscNotification) {
		got = append(got, n)
	})

	// Aborted with CAN, then unterminated OSC followed by new OSC 9.
	s.Feed([]byte("\x1b]9;aborted\x18\x1b]0;unterminated\x1b]9;recovered\x07"))
	if len(got) != 1 || got[0].Message != "recovered" {
		t.Fatalf("got %+v, want single recovered notification", got)
	}
}

func TestOSCScannerTitles(t *testing.T) {
	var titles []string
	s := newOSCScanner(func(n oscNotification) { t.Errorf("unexpected notification %+v", n) })
	s.onTitle = func(title string) { titles = append(titles, title) }

	// OSC 0 / 2 with BEL or ST, multi-byte text split across reads, cleared title; OSC 1 (icon only) ignored.
	stream := "\x1b]0;✳ 修复侧栏; 加切换\x07text\x1b]2;codex\x1b\\\x1b]1;icon\x07\x1b]0;\x07"
	for i := 0; i < len(stream); i++ {
		s.Feed([]byte{stream[i]})
	}
	want := []string{"✳ 修复侧栏; 加切换", "codex", ""}
	if strings.Join(titles, "|") != strings.Join(want, "|") || len(titles) != len(want) {
		t.Fatalf("got %q, want %q", titles, want)
	}
}
