// Package cargo 用 tar 在几台机器之间搬文件，并记着搬了多少。
package cargo

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// jobQuiet 之内传完的不用说，免得一闪而过。
const jobQuiet = 400 * time.Millisecond

// Jobs 是正在传的文件。主窗口列出来，能看到传了多少，也能停。
type Jobs struct {
	Show func(line []byte)

	mu     sync.Mutex
	next   int
	list   []*Job
	ticker bool // 有一个在定时报
}

// Job 是正在传的一件。给 nil 也能用，就是不计数。
type Job struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	From string `json:"from"` // 从哪台机器到哪台，空的是本机、这台电脑
	To   string `json:"to"`
	Out  bool   `json:"out"` // 拖到窗口外面去的

	ctx   context.Context
	stop  context.CancelFunc
	began time.Time
	bytes atomic.Int64
	total atomic.Int64
}

type jobState struct {
	*Job
	Bytes int64 `json:"bytes"`
	Total int64 `json:"total"` // 0 是不知道
}

// Start 记下开始传一件，传完了要 Finish。
func (j *Jobs) Start(job *Job) *Job {
	job.ctx, job.stop = context.WithCancel(context.Background())
	job.began = time.Now()
	j.mu.Lock()
	defer j.mu.Unlock()
	j.next++
	job.ID = j.next
	j.list = append(j.list, job)
	if !j.ticker {
		j.ticker = true
		go j.report()
	}
	return job
}

func (j *Jobs) Finish(job *Job) {
	job.stop()
	j.mu.Lock()
	defer j.mu.Unlock()
	j.list = slices.DeleteFunc(j.list, func(x *Job) bool { return x == job })
}

// Stop 是用户不要了。
func (j *Jobs) Stop(id int) {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, job := range j.list {
		if job.ID == id {
			job.stop()
		}
	}
}

// report 隔一会儿报一次，都传完了再报一次空的就停。
func (j *Jobs) report() {
	shown := false
	for {
		time.Sleep(jobQuiet / 2)
		j.mu.Lock()
		list := []jobState{}
		for _, job := range j.list {
			if time.Since(job.began) >= jobQuiet {
				list = append(list, jobState{job, job.bytes.Load(), job.total.Load()})
			}
		}
		done := len(j.list) == 0
		j.ticker = !done
		if shown || len(list) > 0 {
			line, _ := json.Marshal(map[string]any{"t": "jobs", "list": list}) // 都是字和数，不会失败
			j.Show(line)
		}
		shown = len(list) > 0
		j.mu.Unlock()
		if done {
			return
		}
	}
}

// Context 在用户不要了的时候取消。
func (job *Job) Context() context.Context { return job.ctx }

// Cancel 是不传了。
func (job *Job) Cancel() { job.stop() }

// Write 只是数一数传了多少。
func (job *Job) Write(p []byte) (int, error) {
	if job != nil {
		job.bytes.Add(int64(len(p)))
	}
	return len(p), nil
}

// expect 记下一共有多少，只有传单个文件时才知道。
func (job *Job) expect(n int64) {
	if job != nil {
		job.total.Store(n)
	}
}
