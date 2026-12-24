package main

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
		if err := unpack(&buf, in, 100, nil); err == nil {
			t.Errorf("%s 没有拦住", evil[len(evil)-1].Name)
		}
		if _, err := os.Lstat(filepath.Join(top, "out")); err == nil {
			t.Error("写到外面去了")
		}
	}
}
