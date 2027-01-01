package system

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogFileRotates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "新的", "deck.log")
	l := &LogFile{path: path}
	line := []byte(strings.Repeat("x", 1000) + "\n")
	for range logLimit/len(line) + 5 {
		if _, err := l.Write(line); err != nil {
			t.Fatal(err)
		}
	}
	old, err := os.Stat(path + ".old")
	if err != nil || old.Size() > logLimit {
		t.Fatalf("旧的没留好：%v %v", old, err)
	}
	if now, err := os.Stat(path); err != nil || now.Size() > int64(10*len(line)) {
		t.Fatalf("没换新的：%v %v", now, err)
	}
}
