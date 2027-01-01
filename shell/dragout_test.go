package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"deckweb/shell/cargo"
	"deckweb/shell/drag"
	"deckweb/shell/testkit"
)

// settle 等它下完或者下不成。
func settle(t *testing.T, p *drag.Parcel) (err error) {
	t.Helper()
	testkit.Eventually(t, "下完", func() (ok bool) { ok, err = p.Ready(); return ok || err != nil })
	return err
}

// 拖到外面去的先占位，下载完才换成真的；不要了就收拾干净。
func TestPromise(t *testing.T) {
	c, _ := newCourier(t)
	from := t.TempDir()
	file, folder := filepath.Join(from, "it's 中.txt"), filepath.Join(from, "夹")
	testkit.WriteFile(t, file, "你好")
	_ = os.MkdirAll(filepath.Join(folder, "里面"), 0o755)
	testkit.WriteFile(t, filepath.Join(folder, "里面", "a"), "深处")

	jobs := &cargo.Jobs{Show: func([]byte) {}}
	lift := func(path string, folder bool) *drag.Parcel {
		t.Helper()
		p, err := c.Promise(path, folder, func(ctx context.Context) (*cargo.Job, func()) {
			job := jobs.Start(&cargo.Job{})
			context.AfterFunc(ctx, job.Cancel)
			return job, func() { jobs.Finish(job) }
		})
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
	if err := settle(t, p); err != nil || testkit.ReadFile(p.File) != "你好" {
		t.Fatal(err, testkit.ReadFile(p.File))
	}
	if p = lift(folder, true); testkit.ReadFile(filepath.Join(p.File, "里面", "a")) != "" {
		t.Fatal("还没开始就有了")
	}
	p.Begin()
	if err := settle(t, p); err != nil || testkit.ReadFile(filepath.Join(p.File, "里面", "a")) != "深处" {
		t.Fatal(err)
	}
	if rest, _ := os.ReadDir(filepath.Join(filepath.Dir(p.File), ".part")); len(rest) != 0 {
		t.Fatal("没搬完", rest)
	}
	for _, p := range []*drag.Parcel{lift(file, false), lift(filepath.Join(from, "没有"), false)} {
		if filepath.Base(p.File) == "没有" {
			p.Begin()
		} else {
			p.Discard()
		}
		if settle(t, p) == nil {
			t.Fatal("不该算好了")
		}
		testkit.Eventually(t, "收拾占着的位置", func() bool { _, err := os.Stat(filepath.Dir(p.File)); return err != nil })
	}
	p = lift(file, false) // 下好了却没放过去，也要删
	p.Begin()
	if err := settle(t, p); err != nil {
		t.Fatal(err)
	}
	p.Discard()
	testkit.Eventually(t, "删掉下好的", func() bool { _, err := os.Stat(filepath.Dir(p.File)); return err != nil })
	if _, err := c.Promise("/", true, nil); err == nil {
		t.Fatal("根目录没法拖")
	}
}
