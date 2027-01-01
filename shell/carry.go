package main

import (
	"context"
	"errors"
	"path"

	"deckweb/shell/cargo"
	"deckweb/shell/drag"
)

// 目录树里拖一行：放进别的文件夹（同一台上是移动，不同机器之间是复制），或者拖到窗口外面去。

// carry 把 r.From 那台上的 r.Src 放进 r.At 那台的 r.Path 里，回应放好以后的路径。
func (h *Hub) carry(r request) {
	to, from := h.fleet.Find(string(r.At)), h.fleet.Find(string(r.From))
	if to == nil || from == nil {
		h.reply(r.ID, nil, errBridgeDown)
		return
	}
	go func() {
		var made []string
		var err error
		switch {
		case to != from:
			job := h.jobs.Start(&cargo.Job{Name: path.Base(r.Src), From: from.link.ID, To: to.link.ID})
			made, err = to.files.Receive(from.files, r.Src, r.Path, job)
			h.jobs.Finish(job)
		case r.Copy:
			made, err = to.files.Duplicate(r.Path, r.Src)
		default:
			made, err = to.files.Move(r.Path, r.Src)
		}
		h.reply(r.ID, made, err)
	}()
}

// lift 是页面开始拖一行了，可能会拖到窗口外面去。
func (h *Hub) lift(r request) {
	m := h.fleet.Find(string(r.At))
	if m == nil || h.lifter == nil {
		return
	}
	h.lifter.Follow(r.Turn, func() (*drag.Parcel, error) {
		real, err := m.files.real(r.Path)
		if err != nil {
			return nil, err
		}
		if m.files.promise == nil {
			file, err := m.files.site.ToDesktop(real)
			return drag.NewParcel(file, nil, nil), err
		}
		return m.files.promise(real, r.Folder, func(ctx context.Context) (*cargo.Job, func()) {
			job := h.jobs.Start(&cargo.Job{Name: path.Base(r.Path), From: m.link.ID, Out: true})
			unhook := context.AfterFunc(ctx, job.Cancel)
			return job, func() { unhook(); h.jobs.Finish(job) }
		})
	})
}

// Dragging 告诉主窗口往外拖到哪一步了，没拖成就说明原因。
func (h *Hub) Dragging(news drag.News, err error) {
	h.main.Send(mustJSON(struct {
		T string `json:"t"`
		drag.News
	}{"drag", news}))
	switch {
	case err == nil || errors.Is(err, context.Canceled):
	case errors.Is(err, drag.ErrUnsure):
		h.Tell("不确定放好了没有", err.Error())
	default:
		h.Tell("没有拖出去", err.Error())
	}
}
