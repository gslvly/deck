package cargo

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
	"strings"
)

var (
	ErrTooBig = errors.New("太大了")
	ErrNoRoom = errors.New("这台电脑的磁盘空间不够")
)

// Pack 把这台电脑上的文件和文件夹打成一个 tar 流。第几个就放在叫几的文件夹里，重名也不会混。
// 选中的是链接就传它指向的内容，里面的链接照样是链接；套接字、设备之类的跳过。
func Pack(w io.Writer, files []string, job *Job) error {
	t := tar.NewWriter(w)
	for i, f := range files {
		real, err := filepath.EvalSymlinks(f)
		if err != nil {
			return fmt.Errorf("找不到 %s", f)
		}
		if st, err := os.Stat(real); err == nil && len(files) == 1 && st.Mode().IsRegular() {
			job.expect(st.Size())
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
			return packOne(t, p, path.Join(top, filepath.ToSlash(rel)), d, job)
		})
		if err != nil {
			return err
		}
	}
	return t.Close()
}

func packOne(t *tar.Writer, file, name string, d fs.DirEntry, job *Job) error {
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
	if _, err := io.CopyN(io.MultiWriter(t, job), f, h.Size); err != nil { // 传的时候又变长了，多的不要
		return fmt.Errorf("读 %s 失败：%w", file, err)
	}
	return nil
}

// FreeSpace 问 dir 所在的盘还剩多少，单测时换成假的。
var FreeSpace = diskFree

// roomFor 看放不放得下，免得下了半天把盘写满。小文件不问，问不出来就当放得下。
func roomFor(dir string, size int64) error {
	const small = 1 << 20
	if size < small {
		return nil
	}
	if left, err := FreeSpace(dir); err == nil && uint64(size) > left {
		return fmt.Errorf("%w：要 %d MB，只剩 %d MB", ErrNoRoom, size>>20, left>>20)
	}
	return nil
}

// Unpack 把服务器传来的 tar 流解到 dir 里，加起来超过 limit 字节就停下。
// 名字是那头给的，不能信：os.Root 保证写不到 dir 外面去。
func Unpack(r io.Reader, dir string, limit int64, job *Job) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	first := true
	for t := tar.NewReader(r); ; first = false {
		h, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if limit -= h.Size; limit < 0 {
			return ErrTooBig
		}
		if first && h.Typeflag == tar.TypeReg {
			job.expect(h.Size)
		}
		if err := roomFor(dir, h.Size); err != nil {
			return err
		}
		if err := unpackOne(root, t, h, job); err != nil {
			return err
		}
	}
}

func unpackOne(root *os.Root, t *tar.Reader, h *tar.Header, job *Job) error {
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
	_, err = io.Copy(io.MultiWriter(f, job), t)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return root.Chtimes(name, h.ModTime, h.ModTime)
}

// relay 把一台机器打的 tar 流转给另一台去解。名字是那头给的，不能信：只放行 base 自己和它里面的，
// 写到链接里面去的也不行。链接本身照原样传。
func relay(w io.Writer, r io.Reader, base string, modes bool, job *Job) error {
	in, out := tar.NewReader(r), tar.NewWriter(w)
	links := map[string]bool{}
	inside := func(name string) (string, error) {
		clean := path.Clean(name)
		if clean != base && !strings.HasPrefix(clean, base+"/") {
			return "", fmt.Errorf("那头给的名字不对：%q", name)
		}
		for up := clean; up != "."; up = path.Dir(up) {
			if links[up] {
				return "", fmt.Errorf("那头给的名字不对：%q", name)
			}
		}
		return clean, nil
	}
	for first := true; ; first = false {
		h, err := in.Next()
		if err == io.EOF {
			return out.Close()
		}
		if err != nil {
			return err
		}
		name, err := inside(h.Name)
		if err != nil {
			return err
		}
		to := tar.Header{Typeflag: h.Typeflag, Name: "./" + name, Mode: h.Mode & 0o777, ModTime: h.ModTime, Format: tar.FormatPAX}
		switch h.Typeflag {
		case tar.TypeReg:
			if to.Size = h.Size; first {
				job.expect(h.Size)
			}
		case tar.TypeDir:
			to.Name += "/"
		case tar.TypeSymlink:
			to.Linkname = h.Linkname
			links[name] = true
		case tar.TypeLink:
			target, err := inside(h.Linkname)
			if err != nil {
				return err
			}
			to.Linkname = "./" + target
		default: // 套接字、设备之类的跳过
			continue
		}
		if !modes {
			to.Mode = 0o644
			if h.Typeflag == tar.TypeDir {
				to.Mode = 0o755
			}
		}
		if err := out.WriteHeader(&to); err != nil {
			return err
		}
		if _, err := io.Copy(io.MultiWriter(out, job), in); err != nil {
			return err
		}
	}
}
