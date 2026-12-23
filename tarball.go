package main

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
)

var errTooBig = errors.New("太大了")

// pack 把这台电脑上的文件和文件夹打成一个 tar 流。第几个就放在叫几的文件夹里，重名也不会混。
// 选中的是链接就传它指向的内容，里面的链接照样是链接；套接字、设备之类的跳过。
func pack(w io.Writer, files []string) error {
	t := tar.NewWriter(w)
	for i, f := range files {
		real, err := filepath.EvalSymlinks(f)
		if err != nil {
			return fmt.Errorf("找不到 %s", f)
		}
		top := path.Join(strconv.Itoa(i), filepath.Base(f))
		err = filepath.WalkDir(real, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(real, p)
			if err != nil {
				return err
			}
			return packOne(t, p, path.Join(top, filepath.ToSlash(rel)), d)
		})
		if err != nil {
			return err
		}
	}
	return t.Close()
}

func packOne(t *tar.Writer, file, name string, d fs.DirEntry) error {
	st, err := d.Info()
	if err != nil {
		return err
	}
	link := ""
	switch mode := st.Mode(); {
	case mode.IsRegular(), mode.IsDir():
	case mode&fs.ModeSymlink != 0:
		if link, err = os.Readlink(file); err != nil {
			return err
		}
		link = filepath.ToSlash(link)
	default:
		return nil
	}
	h, err := tar.FileInfoHeader(st, link)
	if err != nil {
		return err
	}
	h.Name, h.Uid, h.Gid, h.Uname, h.Gname = name, 0, 0, "", ""
	h.Format = tar.FormatPAX // 中文和很长的名字
	if err := t.WriteHeader(h); err != nil || !st.Mode().IsRegular() {
		return err
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := io.CopyN(t, f, h.Size); err != nil { // 传的时候又变长了，多的不要
		return fmt.Errorf("读 %s 失败：%w", file, err)
	}
	return nil
}

// unpack 把服务器传来的 tar 流解到 dir 里，加起来超过 limit 字节就停下。
// 名字是那头给的，不能信：os.Root 保证写不到 dir 外面去。
func unpack(r io.Reader, dir string, limit int64) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for t := tar.NewReader(r); ; {
		h, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if limit -= h.Size; limit < 0 {
			return errTooBig
		}
		if err := unpackOne(root, t, h); err != nil {
			return err
		}
	}
}

func unpackOne(root *os.Root, t *tar.Reader, h *tar.Header) error {
	name := filepath.FromSlash(path.Clean(h.Name))
	mode := h.FileInfo().Mode().Perm()
	if err := root.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	switch h.Typeflag {
	case tar.TypeDir:
		return root.MkdirAll(name, mode|0o700)
	case tar.TypeSymlink:
		_ = root.Symlink(filepath.FromSlash(h.Linkname), name) // Windows 上多半不让建，少个链接不算失败
		return nil
	case tar.TypeLink:
		return root.Link(filepath.FromSlash(path.Clean(h.Linkname)), name)
	case tar.TypeReg:
	default:
		return nil
	}
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode|0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, t)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return root.Chtimes(name, h.ModTime, h.ModTime)
}
