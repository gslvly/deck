package main

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newJob() *Job {
	ctx, stop := context.WithCancel(context.Background())
	return &Job{ctx: ctx, stop: stop}
}

// 两台机器直接传：权限、链接、Windows 上不能用的名字都要原样到。
func TestFerry(t *testing.T) {
	from, stage := t.TempDir(), t.TempDir()
	top := filepath.Join(from, "it's 项目")
	_ = os.MkdirAll(filepath.Join(top, "空"), 0o755)
	writeFile(t, filepath.Join(top, "a:b?.txt"), "你好")
	writeFile(t, filepath.Join(top, "跑.sh"), "#!/bin/sh")
	_ = os.Chmod(filepath.Join(top, "跑.sh"), 0o755)
	_ = os.Symlink("a:b?.txt", filepath.Join(top, "链接"))
	_ = os.Link(filepath.Join(top, "a:b?.txt"), filepath.Join(top, "硬链接"))
	then := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	_ = os.Chtimes(filepath.Join(top, "跑.sh"), then, then)

	job := newJob()
	there, err := ferry(job.ctx, here{"/"}, here{"/"}, top, stage, true, job)
	if err != nil || there != filepath.Join(stage, "it's 项目") {
		t.Fatal(there, err)
	}
	if readFile(filepath.Join(there, "a:b?.txt")) != "你好" || readFile(filepath.Join(there, "硬链接")) != "你好" {
		t.Fatal("内容不对")
	}
	if to, _ := os.Readlink(filepath.Join(there, "链接")); to != "a:b?.txt" {
		t.Fatal("链接不对", to)
	}
	st, err := os.Stat(filepath.Join(there, "跑.sh"))
	if err != nil || st.Mode().Perm() != 0o755 || !st.ModTime().Equal(then) {
		t.Fatal(st, err)
	}
	if st, err := os.Stat(filepath.Join(there, "空")); err != nil || !st.IsDir() {
		t.Fatal("空文件夹没了", err)
	}
	if job.total.Load() != 0 || job.bytes.Load() == 0 {
		t.Fatal(job.bytes.Load(), job.total.Load())
	}

	// 单个文件：知道一共多大；权限不作数的，不带可执行
	one := newJob()
	other := t.TempDir()
	if there, err = ferry(one.ctx, here{"/"}, here{"/"}, filepath.Join(top, "跑.sh"), other, false, one); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(there); st.Mode().Perm()&0o111 != 0 || one.total.Load() != 9 || one.bytes.Load() != 9 {
		t.Fatal(st.Mode(), one.total.Load(), one.bytes.Load())
	}
}

// slowly 是一直有东西传，停不下来的那种。
type slowly struct{}

func (slowly) Start(_ string, said io.Writer) (*Proc, error) {
	return startCmd(exec.Command("sh", "-c", `cd "$(mktemp -d)" && mkfifo p && head -c 100000000 /dev/zero > a && { tar -cf - ./a; sleep 30; }`), said)
}

func TestFerryFails(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a")
	writeFile(t, file, strings.Repeat("x", 1<<20))
	run := func(from, to Remote, file, stage string) error {
		job := newJob()
		_, err := ferry(job.ctx, from, to, file, stage, true, job)
		return err
	}
	for what, c := range map[string]struct {
		err  error
		want string
	}{
		"没有的文件":  {run(here{"/"}, here{"/"}, file+"没有", t.TempDir()), "没传过来"},
		"来的那头断了": {run(broken{}, here{"/"}, file, t.TempDir()), "没传过来：断了"},
		"去的那头断了": {run(here{"/"}, broken{}, file, t.TempDir()), "没传过去：断了"},
		"放不下":    {run(here{"/"}, here{"/"}, file, "/没有这个文件夹"), "没传过去"},
	} {
		if c.err == nil || !strings.Contains(c.err.Error(), c.want) || strings.Contains(c.err.Error(), "previous errors") {
			t.Errorf("%s：%v", what, c.err)
		}
	}

	job := newJob()
	go func() {
		for job.bytes.Load() == 0 {
			time.Sleep(time.Millisecond)
		}
		job.stop()
	}()
	began := time.Now()
	if _, err := ferry(job.ctx, slowly{}, here{"/"}, "/x/a", t.TempDir(), true, job); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if took := time.Since(began); took > 10*time.Second {
		t.Fatal("停得太慢", took)
	}
}

// 名字是那头给的：不能放到别处去，也不能借着链接出去。
func TestRelayStaysInside(t *testing.T) {
	for _, evil := range [][]tar.Header{
		{{Name: "./b", Typeflag: tar.TypeReg}},
		{{Name: "./a/../../out", Typeflag: tar.TypeReg}},
		{{Name: "/a/x", Typeflag: tar.TypeReg}},
		{{Name: "./a/d", Typeflag: tar.TypeSymlink, Linkname: "/tmp"}, {Name: "./a/d/out", Typeflag: tar.TypeReg}},
		{{Name: "./a", Typeflag: tar.TypeSymlink, Linkname: "/tmp/x"}, {Name: "./a", Typeflag: tar.TypeReg}},
		{{Name: "./a/h", Typeflag: tar.TypeLink, Linkname: "/etc/passwd"}},
	} {
		var in, out bytes.Buffer
		w := tar.NewWriter(&in)
		for _, h := range evil {
			h.Mode = 0o644
			if err := w.WriteHeader(&h); err != nil {
				t.Fatal(err)
			}
		}
		_ = w.Close()
		if err := relay(&out, &in, "a", true, nil); err == nil {
			t.Errorf("%s 没有拦住", evil[len(evil)-1].Name)
		}
	}
}

func TestJobs(t *testing.T) {
	page := &fakeConn{}
	jobs := &Jobs{show: func(line []byte) { _ = page.Send(line) }}
	jobs.Finish(jobs.Start(&Job{Name: "很快的"}))
	slow := jobs.Start(&Job{Name: "大的", From: "ssh://a", Out: true})
	slow.expect(100)
	_, _ = slow.Write(make([]byte, 40))
	eventually(t, "报进度", func() bool {
		return page.has(`"name":"大的","from":"ssh://a","to":"","out":true,"bytes":40,"total":100`)
	})
	if page.has("很快的") {
		t.Fatal("一闪而过的不用说")
	}
	jobs.Stop(slow.ID)
	if slow.ctx.Err() == nil {
		t.Fatal("没停")
	}
	jobs.Finish(slow)
	eventually(t, "收起来", func() bool { return page.has(`"list":[]`) })
}
