package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestJudge(t *testing.T) {
	there := newParcel("/a", nil, nil)
	there.Begin()
	hold := make(chan error)
	coming := newParcel("/b", func(context.Context) error { return <-hold }, nil)
	coming.Begin()
	bad := newParcel("/c", func(context.Context) error { return errors.New("断了") }, nil)
	bad.Begin()
	<-bad.done
	for _, c := range []struct {
		name                      string
		esc, held, home, accepted bool
		p                         *Parcel
		want                      dragStep
	}{
		{"按着", false, true, false, false, there, dragOn},
		{"按着，还在下载", false, true, false, true, coming, dragOn},
		{"回到自己窗口", false, true, true, true, there, dragReturn},
		{"按了 Esc", true, true, false, true, there, dragQuit},
		{"松手", false, false, false, true, there, dragLand},
		{"松手，那里不收", false, false, false, false, there, dragQuit},
		{"松手，还在下载", false, false, false, true, coming, dragWait},
		{"松手，还在下载，那里不收", false, false, false, false, coming, dragQuit},
		{"下载失败，不用等松手", false, true, false, true, bad, dragQuit},
	} {
		if got := judge(c.esc, c.held, c.home, c.accepted, c.p); got != c.want {
			t.Errorf("%s：%d，该是 %d", c.name, got, c.want)
		}
	}
	hold <- nil
	<-coming.done
	if judge(false, false, false, true, coming) != dragLand {
		t.Error("下载完了该放下")
	}
}

// 拖到外面去的先占位，下载完才换成真的；不要了就收拾干净。
func TestPromise(t *testing.T) {
	c, _ := newCourier(t)
	from := t.TempDir()
	file, folder := filepath.Join(from, "it's 中.txt"), filepath.Join(from, "夹")
	writeFile(t, file, "你好")
	_ = os.MkdirAll(filepath.Join(folder, "里面"), 0o755)
	writeFile(t, filepath.Join(folder, "里面", "a"), "深处")

	lift := func(path string, folder bool) *Parcel {
		t.Helper()
		p, err := c.Promise(path, folder, func(ctx context.Context) (*Job, func()) { return &Job{ctx: ctx}, func() {} })
		if err != nil {
			t.Fatal(err)
		}
		st, err := os.Stat(p.File)
		if err != nil || st.IsDir() != folder || filepath.Base(p.File) != filepath.Base(path) {
			t.Fatal("没占好位置", p.File, err)
		}
		return p
	}
	p := lift(file, false)
	p.Begin()
	if <-p.done; p.err != nil || readFile(p.File) != "你好" {
		t.Fatal(p.err, readFile(p.File))
	}
	if p = lift(folder, true); readFile(filepath.Join(p.File, "里面", "a")) != "" {
		t.Fatal("还没开始就有了")
	}
	p.Begin()
	if <-p.done; p.err != nil || readFile(filepath.Join(p.File, "里面", "a")) != "深处" {
		t.Fatal(p.err)
	}
	if rest, _ := os.ReadDir(filepath.Join(filepath.Dir(p.File), ".part")); len(rest) != 0 {
		t.Fatal("没搬完", rest)
	}
	for _, p := range []*Parcel{lift(file, false), lift(filepath.Join(from, "没有"), false)} {
		if filepath.Base(p.File) == "没有" {
			p.Begin()
		} else {
			p.Discard()
		}
		<-p.done
		if ready, err := p.Ready(); ready || err == nil {
			t.Fatal("不该算好了")
		}
		eventually(t, "收拾占着的位置", func() bool { _, err := os.Stat(filepath.Dir(p.File)); return err != nil })
	}
	p = lift(file, false) // 下好了却没放过去，也要删
	p.Begin()
	<-p.done
	p.Discard()
	eventually(t, "删掉下好的", func() bool { _, err := os.Stat(filepath.Dir(p.File)); return err != nil })
	if _, err := c.Promise("/", true, nil); err == nil {
		t.Fatal("根目录没法拖")
	}
}
