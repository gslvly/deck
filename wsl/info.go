package main

import (
	"cmp"
	"maps"
	"slices"
)

type deadInfoItem struct {
	Sid   int  `json:"sid"`
	Alive bool `json:"alive"`
}

type aliveInfoItem struct {
	Sid   int     `json:"sid"`
	Alive bool    `json:"alive"`
	Cwd   *string `json:"cwd"`
	Fg    *string `json:"fg"`
	Busy  bool    `json:"busy"`
	Shell string  `json:"shell"`
	Title string  `json:"title"` // 前台程序的标题：自己设的窗口标题优先，没有就用报状态时带的
	// 前台程序自己报的状态（OSC 7501），没报过是空；Keys 见 ReadsKeys
	Status string `json:"status"`
	Keys   bool   `json:"keys"`
	Empty  bool   `json:"empty"` // 停在提示符上，里面什么都没剩，见 empty.go
}

// Info 是这几个会话现在的情况：前台是什么程序、在哪个目录、是不是空的。
func (m *ptyManager) Info(sids []int) []any {
	res := make([]any, len(sids))
	alive := map[*ptySession]*aliveInfoItem{}
	for i, sid := range sids {
		s := m.Get(sid)
		if s == nil {
			res[i] = deadInfoItem{Sid: sid, Alive: false}
			continue
		}
		item := inspectSessionProc(s)
		res[i], alive[s] = &item, &item
	}
	for _, s := range emptyOnes(slices.Collect(maps.Keys(alive))) {
		alive[s].Empty = true
	}
	return res
}

// inspectSessionProc mirrors ~/termhub/server/server.js info(). 怎么问系统见 proc_linux.go、proc_darwin.go。
func inspectSessionProc(s *ptySession) aliveInfoItem {
	item := aliveInfoItem{
		Sid:   s.sid,
		Alive: true,
		Shell: s.shellName,
	}

	if cwd, err := procCwd(s.pid); err == nil {
		item.Cwd = &cwd
	} else if s.initialCwd != "" {
		fallback := s.initialCwd
		item.Cwd = &fallback
	}

	tpgid := s.foregroundPgid()
	if tpgid <= 0 || tpgid == s.pid && s.crew == nil {
		return item
	}

	item.Busy = true
	status, title := s.status.For(tpgid)
	item.Title = cmp.Or(s.TitleFor(tpgid), title)
	item.Status, item.Keys = status, s.ReadsKeys()
	fgPID := tpgid
	fg := "?"
	if isProcMissingOrZombie(fgPID) {
		// In pipelines where the process-group leader has exited (e.g. `true | sleep 30`),
		// find another live member of process group tpgid.
		if alt := findProcessInGroup(tpgid, s.pid); alt > 0 {
			fgPID = alt
		}
	}
	comm, argv := procCommand(fgPID)
	if comm != "" {
		fg = comm
	}
	if guess := prettyCmd(fg, argv); guess != "" {
		fg = guess
	}
	if s.crew != nil { // 里面只会是它
		fg = "claude"
	}
	item.Fg = &fg

	if fgCwd, err := procCwd(fgPID); err == nil {
		item.Cwd = &fgCwd
	}

	return item
}
