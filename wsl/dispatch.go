package main

import (
	"context"
	"encoding/json"
)

// dispatch 处理一个请求，回应交给 out。
func (b *Bridge) dispatch(ctx context.Context, out *Sender, req Request) {
	home := b.cfg.Home
	switch req.Method {
	// Ordered fast methods run inline to preserve causality (spawn -> write -> resize -> kill, watch -> unwatch).
	case "hello":
		out.SendResult(req.ID, b.hello())
	case "watch":
		out.SendResult(req.ID, b.watcher.Watch(expandPath(home, req.Path)))
	case "unwatch":
		out.SendResult(req.ID, b.watcher.Unwatch(expandPath(home, req.Path)))
	case "spawn":
		res, err := b.ptys.Spawn(req.Cwd, req.Ws, req.Cols, req.Rows, out)
		out.SendReply(req.ID, res, err)
	case "hire":
		res, err := b.hires.Once(req.Key, func() (spawnResult, error) { return b.hire(req, out) })
		if err == nil && b.ptys.Get(res.Sid) == nil && req.Key != "" {
			err = errCrewGone
		}
		out.SendReply(req.ID, res, err)
	case "task-reply":
		b.tasks.Reply(req.N, req.Text, req.Fail)
	case "trust": // 用户在卡片上点了信任
		out.SendReply(req.ID, true, b.grant(req))
	case "ended-seen": // 外壳收到了这几个工人的结局
		b.ended.Seen(req.Sids)
		b.nudge()
	case "attach":
		b.attach(out, req)
	case "write":
		if s := b.ptys.Get(req.Sid); s != nil && byUser(req.Data) {
			if s.crew != nil && s.crew.consent.Pending() { // 这时打的字会留给 claude 当成按键
				out.SendResult(req.ID, true)
				return
			}
			s.alerts.Clear()
			if s.crew != nil {
				s.crew.Typed(req.Data)
			}
		}
		out.SendResult(req.ID, b.ptys.Write(req.Sid, req.Data))
	case "resize":
		out.SendResult(req.ID, b.ptys.Resize(req.Sid, req.Cols, req.Rows))
	case "kill":
		out.SendResult(req.ID, b.ptys.Kill(req.Sid))

	// Potentially slow filesystem / /proc queries run concurrently so keystrokes never stall.
	case "list":
		b.slow(out, req.ID, func() (any, error) {
			res, err := listDir(home, req.Path, req.Hidden)
			if err == nil {
				b.watcher.Ensure(res.Path)
			}
			return res, err
		})
	case "tell", "halt": // 要等 claude 说收到了才算
		b.slow(out, req.ID, func() (any, error) {
			s := b.ptys.Get(req.Sid)
			switch {
			case s == nil || s.crew == nil:
				return nil, errCrewGone
			case req.Method == "halt":
				return true, s.crew.Halt()
			}
			return s.crew.TellOnce(req.Key, req.Text)
		})
	case "repo":
		b.slow(out, req.ID, func() (any, error) { return repoOf(expandPath(home, req.Path)) })
	case "repos":
		b.slow(out, req.ID, func() (any, error) { return lookInto(expandPath(home, req.Path)) })
	case "find":
		b.slow(out, req.ID, func() (any, error) { return findDirs(home, req.Name, req.Srcs), nil })
	case "worktree":
		b.slow(out, req.ID, func() (any, error) { return addWorktree(expandPath(home, req.Path), req.Branch) })
	case "stat":
		b.slow(out, req.ID, func() (any, error) { return statPath(home, req.Path), nil })
	case "read":
		b.slow(out, req.ID, func() (any, error) { return readFile(home, req.Path, req.Max, req.Raw) })
	case "save":
		b.slow(out, req.ID, func() (any, error) { return saveFile(home, req.Path, req.Text, req.Mtime, req.Size) })
	case "format":
		b.slow(out, req.ID, func() (any, error) { return formatText(ctx, home, req.Path, req.Text) })
	case "create":
		b.slow(out, req.ID, func() (any, error) { return createIn(home, req.Path, req.Name, req.Folder) })
	case "rename":
		b.slow(out, req.ID, func() (any, error) { return renameTo(home, req.Path, req.Name) })
	case "copy":
		b.slow(out, req.ID, func() (any, error) { return putInto(home, req.Srcs, req.Path, b.trash.PutStaged) })
	case "move":
		b.slow(out, req.ID, func() (any, error) { return moveInto(home, req.Srcs, req.Path) })
	case "stage":
		b.slow(out, req.ID, func() (any, error) { return b.trash.Stage() })
	case "clip":
		b.slow(out, req.ID, func() (any, error) { return b.trash.ForClipboard(req.Path) })
	case "trash":
		b.slow(out, req.ID, func() (any, error) { return b.trash.Put(req.Srcs) })
	case "restore":
		b.slow(out, req.ID, func() (any, error) { return b.trash.Restore(trashed{Path: req.Path, Trash: req.Trash}) })
	case "complete":
		b.slow(out, req.ID, func() (any, error) { return completeDir(home, req.Prefix), nil })
	case "info":
		b.slow(out, req.ID, func() (any, error) { return b.ptys.Info(req.Sids), nil })

	default:
		out.SendError(req.ID, "unknown method "+req.Method)
	}
}

// slow 另起一个协程做慢的事，不耽误后面的按键。
func (b *Bridge) slow(out *Sender, id json.RawMessage, fn func() (any, error)) {
	b.wg.Add(1)
	b.busy.Add(1)
	go func() {
		defer b.wg.Done()
		res, err := fn()
		out.SendReply(id, res, err)
		b.busy.Add(-1)
		b.nudge()
	}()
}
