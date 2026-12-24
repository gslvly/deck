package main

import (
	"context"
	"errors"
	"path"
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
			job := h.jobs.Start(&Job{Name: path.Base(r.Src), From: from.link.ID, To: to.link.ID})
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
	h.lifter.Follow(func() (*Parcel, error) {
		real, err := m.files.real(r.Path)
		if err != nil {
			return nil, err
		}
		if m.files.promise == nil {
			file, err := m.files.site.ToDesktop(real)
			return newParcel(file, nil), err
		}
		file, fill, err := m.files.promise(real, r.Folder)
		if err != nil {
			return nil, err
		}
		return newParcel(file, func(ctx context.Context) error {
			job := h.jobs.Start(&Job{Name: path.Base(r.Path), From: m.link.ID, Out: true})
			defer h.jobs.Finish(job)
			defer context.AfterFunc(ctx, job.stop)()
			return fill(job.ctx, job)
		}), nil
	})
}

// Dragging 告诉主窗口：out 是出了窗口，交给系统了；back 是又回来了；end 是在外面放下了，或者不拖了。
func (h *Hub) Dragging(state string, err error) {
	h.main.Send(mustJSON(map[string]any{"t": "drag", "state": state}))
	if err != nil && !errors.Is(err, context.Canceled) {
		h.Tell("没有拖出去", err.Error())
	}
}
