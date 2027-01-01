package main

import (
	"context"
	"errors"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"deckweb/shell/cargo"
	"deckweb/shell/drag"
	"deckweb/shell/prefs"
	"deckweb/shell/proc"
)

const (
	fetchLimit = 500 << 20 // 复制时最多下载这么多，再大的只能在 Deck 里粘贴
	fetchKeep  = 24 * time.Hour
)

// Courier 在这台电脑和服务器之间传文件。不和打字用同一条连接，大文件堵不住它。
type Courier struct {
	remote proc.Remote
	stage  func() (string, error) // 在服务器上开一个空的临时目录；bridge 复制走里面的东西，过一天清掉
	dir    string                 // 下载到这里
}

// Upload 把这台电脑上的文件传到服务器的临时目录，返回在那头的路径。
func (c *Courier) Upload(ctx context.Context, files []string, job *cargo.Job) ([]string, error) {
	dir, err := c.stage()
	if err != nil {
		return nil, err
	}
	var said proc.Tail
	p, err := c.remote.Start("exec tar -xof - -C "+proc.Quote(dir), &said)
	if err != nil {
		return nil, err
	}
	defer context.AfterFunc(ctx, p.Kill)()
	packed := make(chan error, 1)
	go func() {
		err := cargo.Pack(p.In, files, job)
		packed <- errors.Join(err, p.In.Close())
	}()
	_, _ = io.Copy(io.Discard, p.Out)
	sent := proc.Because(p.Wait(), &said)
	_ = p.In.Close() // 那头中途退出时，让 pack 停下
	err = <-packed
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil && sent == nil {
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

// Fetch 把服务器上的一个文件或文件夹下载下来，返回在这台电脑上的路径。太大时返回 cargo.ErrTooBig。
func (c *Courier) Fetch(ctx context.Context, file string) (string, error) {
	dir, err := c.room()
	if err != nil {
		return "", err
	}
	if err := c.fetch(ctx, file, dir, fetchLimit, nil); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return filepath.Join(dir, path.Base(file)), nil
}

// Promise 先在这台电脑上占好位置，开始用时才下载，下载完换成真的。
// 往外拖的时候，一开始就要告诉系统文件在哪，等不了下载。用户自己要的，多大都下。
// start 登记这次下载，在它给的 job 里数传了多少；下完了要叫 finish。
func (c *Courier) Promise(file string, folder bool, start func(ctx context.Context) (job *cargo.Job, finish func())) (*drag.Parcel, error) {
	name := path.Base(file)
	bad := errors.New("这台电脑上不能用这个名字：" + name)
	if name != filepath.Base(name) || !filepath.IsLocal(name) { // 名字是那头给的，里面可能有反斜杠
		return nil, bad
	}
	dir, err := c.room()
	if err != nil {
		return nil, err
	}
	clear := func() { _ = os.RemoveAll(dir) }
	here := filepath.Join(dir, name)
	if folder {
		err = os.Mkdir(here, 0o700)
	} else {
		err = os.WriteFile(here, nil, 0o600)
	}
	if err != nil {
		clear()
		return nil, bad
	}
	return drag.NewParcel(here, func(ctx context.Context) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		job, finish := start(ctx)
		defer finish()
		part := filepath.Join(dir, ".part")
		err := os.Mkdir(part, 0o700)
		if err == nil {
			err = c.fetch(job.Context(), file, part, math.MaxInt64, job)
		}
		if err == nil {
			err = swap(filepath.Join(part, name), here)
		}
		if err != nil {
			clear()
		}
		return err
	}, clear), nil
}

// swap 用 from 换掉 to。刚写完的文件，杀毒软件可能还占着，等它一会儿。
func swap(from, to string) (err error) {
	for range 40 {
		if err = os.RemoveAll(to); err == nil {
			if err = os.Rename(from, to); err == nil {
				return nil
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	return err
}

// room 开一个空的下载目录。
func (c *Courier) room() (string, error) {
	c.clean()
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return "", err
	}
	return os.MkdirTemp(c.dir, "")
}

func (c *Courier) fetch(ctx context.Context, file, dir string, limit int64, job *cargo.Job) error {
	var said proc.Tail
	p, err := c.remote.Start(cargo.PackScript(file), &said)
	if err != nil {
		return err
	}
	defer context.AfterFunc(ctx, p.Kill)()
	got := cargo.Unpack(p.Out, dir, limit, job)
	if got != nil {
		p.Kill()
	} else {
		_, _ = io.Copy(io.Discard, p.Out) // tar 末尾还有一截补齐的，不读完那头结束不了
	}
	err = cargo.TarError(p.Wait(), &said)
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(got, cargo.ErrTooBig), errors.Is(got, cargo.ErrNoRoom): // 是这边不要了，不是那头出错
		return got
	case err != nil:
		return err
	}
	return got
}

// downloads 是从一台服务器下载到哪。
func downloads(id string) string { return filepath.Join(os.TempDir(), "deck"+prefs.Suffix(id)) }

// sweepDownloads 清掉每台服务器一天前下载的，移除了的服务器也算。启动时做一次：不然很久不下载，就一直占着地方。
func sweepDownloads() {
	dirs, _ := filepath.Glob(strings.TrimSuffix(downloads("x"), "x") + "*")
	for _, dir := range dirs {
		(&Courier{dir: dir}).clean()
	}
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
