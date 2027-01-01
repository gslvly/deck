package cargo

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// 服务器给的名字不能写到外面去，借着链接也不行。
func TestUnpackStaysInside(t *testing.T) {
	for _, evil := range [][]tar.Header{
		{{Name: "../out", Typeflag: tar.TypeReg}},
		{{Name: "/tmp/deck-out", Typeflag: tar.TypeReg}},
		{{Name: "d", Typeflag: tar.TypeSymlink, Linkname: ".."}, {Name: "d/out", Typeflag: tar.TypeReg}},
	} {
		var buf bytes.Buffer
		w := tar.NewWriter(&buf)
		for _, h := range evil {
			h.Mode = 0o644
			if err := w.WriteHeader(&h); err != nil {
				t.Fatal(err)
			}
		}
		_ = w.Close()
		top := t.TempDir()
		in := filepath.Join(top, "in")
		_ = os.Mkdir(in, 0o755)
		if err := Unpack(&buf, in, 100, nil); err == nil {
			t.Errorf("%s 没有拦住", evil[len(evil)-1].Name)
		}
		if _, err := os.Lstat(filepath.Join(top, "out")); err == nil {
			t.Error("写到外面去了")
		}
	}
}

func TestPackUnpack(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	_ = os.MkdirAll(filepath.Join(src, "夹/空"), 0o755)
	_ = os.WriteFile(filepath.Join(src, "夹/a.sh"), []byte("hi"), 0o755)
	_ = os.WriteFile(filepath.Join(src, "b"), []byte("bb"), 0o600)
	_ = os.Symlink("a.sh", filepath.Join(src, "夹/链"))
	_ = os.Symlink("b", filepath.Join(src, "到b"))
	var buf bytes.Buffer
	if err := Pack(&buf, []string{filepath.Join(src, "夹"), filepath.Join(src, "到b")}, nil); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	if err := Unpack(bytes.NewReader(raw), dst, 100, nil); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dst, "1/到b")); err != nil || string(b) != "bb" {
		t.Fatal("选中的链接要传内容", err)
	}
	if to, err := os.Readlink(filepath.Join(dst, "0/夹/链")); err != nil || to != "a.sh" {
		t.Fatal("里面的链接照样是链接", to, err)
	}
	if st, err := os.Stat(filepath.Join(dst, "0/夹/a.sh")); err != nil || st.Mode().Perm() != 0o755 {
		t.Fatal(st, err)
	}
	if st, err := os.Stat(filepath.Join(dst, "0/夹/空")); err != nil || !st.IsDir() {
		t.Fatal("空文件夹丢了", err)
	}
	if err := Unpack(bytes.NewReader(raw), t.TempDir(), 3, nil); err != ErrTooBig {
		t.Fatal("超过上限该停下", err)
	}
}

func TestDiskFree(t *testing.T) {
	if left, err := diskFree(t.TempDir()); err != nil || left == 0 {
		t.Fatal(left, err)
	}
}
