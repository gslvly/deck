package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSaveFileWritesInPlace(t *testing.T) {
	home := t.TempDir()
	p := filepath.Join(home, "a.txt")
	if err := os.WriteFile(p, []byte("old\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home, "link.txt")
	if err := os.Symlink(p, link); err != nil {
		t.Fatal(err)
	}
	before, err := readFile(home, p, 0, false)
	if err != nil {
		t.Fatal(err)
	}

	// 经符号链接保存：写到目标文件，链接本身不变，权限不变
	res, err := saveFile(home, "~/link.txt", "新内容\r\nline2\n", before.Mtime, before.Size)
	if err != nil || res.Conflict {
		t.Fatalf("save failed: %+v %v", res, err)
	}
	got, _ := os.ReadFile(p)
	if string(got) != "新内容\r\nline2\n" {
		t.Fatalf("content not written verbatim: %q", got)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("symlink was replaced")
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o640 {
		t.Fatalf("permissions changed: %v", fi.Mode().Perm())
	}
	if res.Size != int64(len(got)) || res.Mtime <= 0 {
		t.Fatalf("result should carry new size/mtime: %+v", res)
	}

	// 返回的 mtime 能直接用于下一次保存
	if res2, err := saveFile(home, p, "third", res.Mtime, res.Size); err != nil || res2.Conflict {
		t.Fatalf("second save with returned mtime should succeed: %+v %v", res2, err)
	}
}

func TestSaveFileConflict(t *testing.T) {
	home := t.TempDir()
	p := filepath.Join(home, "a.txt")
	if err := os.WriteFile(p, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, _ := readFile(home, p, 0, false)

	// 别处改了（mtime 变了）：不写，报冲突
	later := time.UnixMilli(r.Mtime).Add(3 * time.Second)
	if err := os.WriteFile(p, []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, later, later); err != nil {
		t.Fatal(err)
	}
	res, err := saveFile(home, p, "mine", r.Mtime, r.Size)
	if err != nil || !res.Conflict || res.Missing || res.Mtime != later.UnixMilli() {
		t.Fatalf("want conflict with current mtime, got %+v %v", res, err)
	}
	if got, _ := os.ReadFile(p); string(got) != "v2" {
		t.Fatalf("conflict must not write, got %q", got)
	}

	// 只有大小变了（mtime 碰巧一样）也算冲突
	if err := os.WriteFile(p, []byte("v2 longer"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, later, later); err != nil {
		t.Fatal(err)
	}
	if res, _ := saveFile(home, p, "mine", later.UnixMilli(), 2); !res.Conflict {
		t.Fatalf("size change should conflict: %+v", res)
	}

	// 强制（mtime=0）：覆盖
	if res, err := saveFile(home, p, "mine", 0, 0); err != nil || res.Conflict {
		t.Fatalf("forced save failed: %+v %v", res, err)
	}
	if got, _ := os.ReadFile(p); string(got) != "mine" {
		t.Fatalf("forced save content %q", got)
	}
}

func TestSaveFileMissingAndInvalidTargets(t *testing.T) {
	home := t.TempDir()
	p := filepath.Join(home, "gone.txt")

	// 编辑期间被删了：报 missing，不重建
	res, err := saveFile(home, p, "x", 12345, 1)
	if err != nil || !res.Conflict || !res.Missing {
		t.Fatalf("want missing conflict, got %+v %v", res, err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("missing conflict must not create the file")
	}
	// 强制：新建
	if res, err := saveFile(home, p, "x", 0, 0); err != nil || res.Conflict || res.Size != 1 {
		t.Fatalf("forced save should create: %+v %v", res, err)
	}

	if _, err := saveFile(home, home, "x", 0, 0); err == nil || !strings.Contains(err.Error(), "文件夹") {
		t.Fatalf("dir should be rejected, err=%v", err)
	}
	if _, err := saveFile(home, filepath.Join(home, "no-dir", "f.txt"), "x", 0, 0); err == nil {
		t.Fatal("missing parent dir should error")
	}
}

func TestReadFileFlagsInvalidUTF8(t *testing.T) {
	home := t.TempDir()
	p := filepath.Join(home, "gbk.txt")
	if err := os.WriteFile(p, []byte{0xD6, 0xD0, 0xCE, 0xC4, '\n'}, 0o644); err != nil { // GBK「中文」
		t.Fatal(err)
	}
	res, err := readFile(home, p, 0, false)
	if err != nil || !res.InvalidUTF8 || res.Binary {
		t.Fatalf("want invalid_utf8 text, got %+v %v", res, err)
	}
	ok := filepath.Join(home, "ok.txt")
	_ = os.WriteFile(ok, []byte("中文"), 0o644)
	if res, _ := readFile(home, ok, 0, false); res.InvalidUTF8 {
		t.Fatal("valid utf-8 flagged invalid")
	}
}

func TestBridgeSaveProtocol(t *testing.T) {
	home := t.TempDir()
	p := filepath.Join(home, "note.txt")
	if err := os.WriteFile(p, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := startTestBridge(t, home, 0)
	defer h.close()

	var rr readResult
	if err := json.Unmarshal(h.call("read", map[string]any{"path": "~/note.txt"}).Result, &rr); err != nil {
		t.Fatal(err)
	}
	text := "第一行\n\t缩进 \"引号\" \\ \u0000 结尾\n"
	resp := h.call("save", map[string]any{"path": "~/note.txt", "text": text, "mtime": rr.Mtime, "size": rr.Size})
	var sr saveResult
	if err := json.Unmarshal(resp.Result, &sr); err != nil || sr.Conflict {
		t.Fatalf("bad save result %+v: %v", resp, err)
	}
	if got, _ := os.ReadFile(p); string(got) != text {
		t.Fatalf("saved content %q", got)
	}

	// 用过期的 mtime 再存：冲突
	resp = h.call("save", map[string]any{"path": "~/note.txt", "text": "stale", "mtime": rr.Mtime, "size": rr.Size})
	if err := json.Unmarshal(resp.Result, &sr); err != nil || !sr.Conflict {
		t.Fatalf("stale save should conflict: %+v", resp)
	}

	bad := h.call("save", map[string]any{"path": "~", "text": "x"})
	if !strings.Contains(bad.Error, "文件夹") {
		t.Fatalf("saving to a dir should error, got %+v", bad)
	}
}
