package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"time"
)

const (
	fetchLimit = 500 << 20 // 复制时最多下载这么多，再大的只能在 Deck 里粘贴
	fetchKeep  = 24 * time.Hour
)

// Courier 在这台电脑和服务器之间传文件。不和打字用同一条连接，大文件堵不住它。
type Courier struct {
	remote Remote
	stage  func() (string, error) // 在服务器上开一个空的临时目录；bridge 复制走里面的东西，过一天清掉
	dir    string                 // 下载到这里
}

// Upload 把这台电脑上的文件传到服务器的临时目录，返回在那头的路径。
func (c *Courier) Upload(files []string) ([]string, error) {
	dir, err := c.stage()
	if err != nil {
		return nil, err
	}
	var said tail
	p, err := c.remote.Start("exec tar -xof - -C "+shQuote(dir), &said)
	if err != nil {
		return nil, err
	}
	packed := make(chan error, 1)
	go func() {
		err := pack(p.In, files)
		packed <- errors.Join(err, p.In.Close())
	}()
	_, _ = io.Copy(io.Discard, p.Out)
	sent := because(p.Wait(), &said)
	_ = p.In.Close() // 那头中途退出时，让 pack 停下
	if err := <-packed; err != nil && sent == nil {
		return nil, err
	}
	if sent != nil {
		return nil, errors.New("没传上去：" + sent.Error())
	}
	there := make([]string, len(files))
	for i, f := range files {
		there[i] = path.Join(dir, strconv.Itoa(i), filepath.Base(f))
	}
	return there, nil
}

// Fetch 把服务器上的一个文件或文件夹下载下来，返回在这台电脑上的路径。太大时返回 errTooBig。
func (c *Courier) Fetch(ctx context.Context, file string) (string, error) {
	c.clean()
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(c.dir, "")
	if err != nil {
		return "", err
	}
	if err := c.fetch(ctx, file, dir); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return filepath.Join(dir, path.Base(file)), nil
}

func (c *Courier) fetch(ctx context.Context, file, dir string) error {
	var said tail
	p, err := c.remote.Start("exec tar -cf - -C "+shQuote(path.Dir(file))+" "+shQuote("./"+path.Base(file)), &said)
	if err != nil {
		return err
	}
	defer context.AfterFunc(ctx, p.Kill)()
	got := unpack(p.Out, dir, fetchLimit)
	if got != nil {
		p.Kill()
	} else {
		_, _ = io.Copy(io.Discard, p.Out) // tar 末尾还有一截补齐的，不读完那头结束不了
	}
	err = because(p.Wait(), &said)
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case got != nil && errors.Is(got, errTooBig):
		return got
	case err != nil:
		return err
	}
	return got
}

// clean 去掉一天前下载的。刚下载的可能还没粘贴完，不能动。
func (c *Courier) clean() {
	old, _ := os.ReadDir(c.dir)
	for _, d := range old {
		if st, err := d.Info(); err == nil && time.Since(st.ModTime()) > fetchKeep {
			_ = os.RemoveAll(filepath.Join(c.dir, d.Name()))
		}
	}
}
