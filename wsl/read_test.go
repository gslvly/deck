package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unicode/utf8"
)

func TestReadFileText(t *testing.T) {
	home := t.TempDir()
	p := filepath.Join(home, "a.md")
	if err := os.WriteFile(p, []byte("# 标题\nline2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := readFile(home, "~/a.md", 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Path != p || res.Text != "# 标题\nline2\n" || res.Binary || res.Truncated || res.Data != "" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.Size != int64(len("# 标题\nline2\n")) || res.Mtime <= 0 {
		t.Fatalf("size/mtime wrong: %+v", res)
	}
	if res.RealPath != "" {
		t.Fatalf("普通文件不该填 RealPath: %+v", res)
	}

	link := filepath.Join(home, "alias.md")
	if err := os.Symlink(p, link); err != nil {
		t.Fatal(err)
	}
	lres, err := readFile(home, link, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if lres.Path != link || lres.RealPath != p {
		t.Fatalf("软链文件 RealPath 不对: %+v", lres)
	}
}

func TestReadFileTruncatesOnRuneBoundary(t *testing.T) {
	home := t.TempDir()
	p := filepath.Join(home, "zh.txt")
	content := strings.Repeat("中文", 10) // 每个字 3 字节
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := readFile(home, p, 7, false) // 切在第 3 个字中间
	if err != nil {
		t.Fatal(err)
	}
	if !res.Truncated || res.Text != "中文" || !utf8.ValidString(res.Text) {
		t.Fatalf("want truncated \"中文\", got %+v", res)
	}
	if res.Size != int64(len(content)) {
		t.Fatalf("size should be full file size, got %d", res.Size)
	}

	exact, err := readFile(home, p, len(content), false)
	if err != nil {
		t.Fatal(err)
	}
	if exact.Truncated || exact.Text != content {
		t.Fatalf("max == size should not truncate: %+v", exact)
	}
}

func TestReadFileDefaultMax(t *testing.T) {
	home := t.TempDir()
	p := filepath.Join(home, "big.txt")
	for size, truncated := range map[int]bool{10 << 20: false, 10<<20 + 1: true} {
		if err := os.WriteFile(p, []byte(strings.Repeat("a", size)), 0o644); err != nil {
			t.Fatal(err)
		}
		res, err := readFile(home, p, 0, false)
		if err != nil {
			t.Fatal(err)
		}
		if res.Truncated != truncated || len(res.Text) != 10<<20 {
			t.Fatalf("size %d: truncated=%v len=%d", size, res.Truncated, len(res.Text))
		}
	}
}

func TestReadFileBinaryAndRaw(t *testing.T) {
	home := t.TempDir()
	p := filepath.Join(home, "img.png")
	data := []byte{0x89, 'P', 'N', 'G', 0x00, 0x01, 0x02}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := readFile(home, p, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Binary || res.Text != "" || res.Data != "" {
		t.Fatalf("binary without raw should carry no content: %+v", res)
	}

	raw, err := readFile(home, p, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	got, err := base64.StdEncoding.DecodeString(raw.Data)
	if err != nil || string(got) != string(data) || !raw.Binary {
		t.Fatalf("raw data mismatch: %+v", raw)
	}
}

func TestReadFileRejectsDirAndSpecialFiles(t *testing.T) {
	home := t.TempDir()
	if _, err := readFile(home, home, 0, false); err == nil || !strings.Contains(err.Error(), "文件夹") {
		t.Fatalf("dir should be rejected, err=%v", err)
	}

	fifo := filepath.Join(home, "pipe")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Skip("mkfifo not supported:", err)
	}
	if _, err := readFile(home, fifo, 0, false); err == nil || !strings.Contains(err.Error(), "不是普通文件") {
		t.Fatalf("fifo should be rejected without blocking, err=%v", err)
	}

	if _, err := readFile(home, filepath.Join(home, "missing"), 0, false); err == nil {
		t.Fatal("missing file should error")
	}
}

func TestBridgeReadProtocol(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "note.txt"), []byte("hello world"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := startTestBridge(t, home, 0)
	defer h.close()

	resp := h.call("read", map[string]any{"path": "~/note.txt", "max": 5})
	var rr readResult
	if err := json.Unmarshal(resp.Result, &rr); err != nil {
		t.Fatalf("bad read result %+v: %v", resp, err)
	}
	if rr.Text != "hello" || !rr.Truncated || rr.Size != 11 {
		t.Fatalf("unexpected read result: %+v", rr)
	}

	bad := h.call("read", map[string]any{"path": "~"})
	if !strings.Contains(bad.Error, "文件夹") {
		t.Fatalf("reading a dir should return an error, got %+v", bad)
	}
}
