package main

import (
	"cmp"
	"log"
	"maps"
	"slices"
	"sync"

	"deckweb/shell/prefs"
	"deckweb/shell/server"
)

// 服务器能用的外观编号，颜色和图形在 ui/src/machine/look.ts。0 是本机的，6 和它太像，不用。
var lookChoices = []int{1, 2, 3, 4, 5, 7, 8, 9, 10, 11}

// Looks 给每台服务器分一种外观，分好就存住，别的机器增删了也不变。
// 在 Deck 里添加的存在 servers.json，别的存在设置里。
type Looks struct {
	Servers  *server.Servers
	Settings *prefs.Settings
	mu       sync.Mutex // 两台同时来分，不能分到同一个
}

// Of 是 id 的外观，还没有就分一个存下来。hosts 见 Preview。
func (l *Looks) Of(id string, hosts []string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	used := l.servers()
	if s, ok := l.Servers.Find(id); ok {
		return cmp.Or(s.Look, pickLook(used))
	}
	look := l.preview(hosts, used)[id]
	if look == 0 {
		look = pickLook(used)
	}
	l.save(id, look)
	return look
}

// Preview 是还没连过的那些主机，连的时候会用哪种，先给列表看。它们不占着编号，不然配置里写了很多主机，添加的服务器就没得挑了。
func (l *Looks) Preview(hosts []string) map[string]int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.preview(hosts, l.servers())
}

// Set 是用户自己选了一种，和别的一样也行。编号不对就当没选。
func (l *Looks) Set(id string, look int) (int, error) {
	if !slices.Contains(lookChoices, look) {
		return l.Of(id, nil), nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	s, ok := l.Servers.Find(id)
	if !ok {
		l.save(id, look)
		return look, nil
	}
	s.Look = look
	return look, l.Servers.Save(s, id)
}

func (l *Looks) preview(hosts []string, used []int) map[string]int {
	looks := maps.Clone(l.Settings.Get().Looks)
	if looks == nil {
		looks = map[string]int{}
	}
	used = slices.Clone(used)
	for _, h := range hosts {
		if looks[h] == 0 {
			looks[h] = pickLook(used)
			used = append(used, looks[h])
		}
	}
	return looks
}

func (l *Looks) save(id string, look int) {
	if l.Settings.Get().Looks[id] == look {
		return
	}
	l.Settings.Change(func(s *prefs.Data) {
		looks := maps.Clone(s.Looks)
		if looks == nil {
			looks = map[string]int{}
		}
		looks[id] = look
		s.Looks = looks
	})
}

// servers 给还没有外观的服务器补上（以前添加的没有），返回已经用掉的编号。
func (l *Looks) servers() []int {
	used := slices.Collect(maps.Values(l.Settings.Get().Looks))
	bare := false
	for _, s := range l.Servers.List() {
		if bare = bare || s.Look == 0; s.Look != 0 {
			used = append(used, s.Look)
		}
	}
	if !bare {
		return used
	}
	err := l.Servers.Change(func(list []server.Server) []server.Server {
		for i := range list {
			if list[i].Look == 0 {
				list[i].Look = pickLook(used)
				used = append(used, list[i].Look)
			}
		}
		return list
	})
	if err != nil {
		log.Printf("存不下服务器的外观：%v", err)
	}
	return used
}

// pickLook 取第一个没用过的；都用过了，取用得最少的。
func pickLook(used []int) int {
	times := map[int]int{}
	for _, u := range used {
		times[u]++
	}
	return slices.MinFunc(lookChoices, func(a, b int) int { return times[a] - times[b] })
}
