package main

import (
	"slices"
	"strings"
)

// 服务器上的任务：断着时工人接着干，连回来再对上。Deck 退出过也一样，所以要用的都存在文件里。

// view 是给别人看的一份。
func (b *Tasks) view(t *Task) Task {
	x := *t
	x.away = t.At != "" && b.crew(t.At) == nil
	return x
}

// reach 是能替 t 传话的那台。没连着，或者那头已经不是开工时的那次运行，就是 nil：编号会从头来，不能把话交给别人。
func (b *Tasks) reach(t *Task) Crew {
	crew := b.crew(t.At)
	if crew == nil || (t.Sid != 0 || t.Tried) && t.Run != crew.Run() {
		return nil
	}
	return crew
}

// reopened 是 Deck 重新打开了。还没开工的不自己接着开，用户可能早忘了。
func (b *Tasks) reopened() {
	b.change(func() {
		for _, t := range b.list {
			switch {
			case t.At == "":
			case t.Sid == 0 && !t.Tried && t.Next != "":
				t.stop(taskBroken, "还没开工，Deck 就退出了")
			case t.Mine || t.Tried: // 等它的命令从头数
				t.sent = 1
			}
		}
	})
}

var crewStates = []string{taskStarting, taskTrust, taskStuck, taskIdle, taskWorking, taskAsking, taskLinger}

const maxAnswer = 256 << 10

// tidy 收拾一下报来的近况：服务器可能乱说，状态只认工人会有的，回答不能没完没了。
func (e *crewEvent) tidy() {
	if !slices.Contains(crewStates, e.State) {
		e.State = taskWorking
	}
	if len(e.Answer) > maxAnswer {
		e.Answer = strings.ToValidUTF8(e.Answer[:maxAnswer], "") + "\n（太长，后面的去它的终端里看）"
	}
}

// Moved 是服务器的地址改了。是不是还是那台，连上后看 Run 就知道。
func (b *Tasks) Moved(old, id, label string) {
	b.change(func() {
		for _, t := range b.list {
			if t.At == old && old != "" {
				t.At, t.Where = id, label
			}
		}
	})
}

// Watch 记着有没有命令在等 id；没人等的，做完了要直接告诉用户。
func (b *Tasks) Watch(id, n int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if t := b.find(id); t != nil {
		t.waiting += n
	}
}

// Place 是连上了，定下在哪个仓库里干，可以排队开工了。
func (b *Tasks) Place(id int, at Task) {
	b.change(func() {
		if t := b.find(id); t != nil && t.State == taskConnect {
			t.State, t.Ws, t.Dir, t.Root, t.Branch = taskQueued, at.Ws, at.Dir, at.Root, at.Branch
		}
	})
}

// Drop 取消一件还在等连接的。
func (b *Tasks) Drop(id int, why string) {
	b.change(func() {
		if t := b.find(id); t != nil && t.State == taskConnect {
			t.stop(taskDropped, why)
		}
	})
}

type stopped struct {
	crewEvent
	report bool // 有命令在等，由秘书汇报
}

// Back 是一台服务器连回来了，照那头现在的样子对上。返回断着的时候停下的。
func (b *Tasks) Back(at string, back homecoming) (list []stopped) {
	b.change(func() {
		for _, t := range b.list {
			if t.At != at || t.Sid == 0 && !t.Tried {
				continue
			}
			if t.Run != back.Run {
				t.leave("服务器重启过，或者那头的后台重新起过")
				continue
			}
			mine := func(sid int, key string) bool { return sid == t.Sid || t.Sid == 0 && key == t.Key }
			hear := func(sid int, e crewEvent) {
				if t.Sid == 0 { // 断在开工的半路，其实开成了
					t.Sid, t.Next, t.Tried = sid, "", false
				}
				e.Sid = sid
				if ok, report := t.news(e); ok {
					list = append(list, stopped{e, report})
				}
			}
			if i := slices.IndexFunc(back.Kept, func(k kept) bool { return k.Crew != nil && mine(k.Sid, k.Key) }); i >= 0 {
				hear(back.Kept[i].Sid, *back.Kept[i].Crew)
				continue
			}
			i := slices.IndexFunc(back.Ended, func(e endedWorker) bool { return mine(e.Exit.Sid, e.Key) && validSid(e.Exit.Sid) })
			switch {
			case i >= 0:
				e := back.Ended[i]
				hear(e.Exit.Sid, e.Crew)
				t.leave(exitWhy(e.Exit.Code, e.Exit.Say))
			case t.Sid != 0:
				t.leave("断着的时候，它的终端结束了")
			} // 剩下的是没开成的，advance 会再开一次
		}
	})
	return list
}
