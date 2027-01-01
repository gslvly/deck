package main

import (
	"path/filepath"
	"reflect"
	"testing"

	"deckweb/shell/prefs"
	"deckweb/shell/server"
)

func TestPickLook(t *testing.T) {
	for _, c := range []struct {
		used []int
		want int
	}{
		{nil, 1}, {[]int{1, 2, 4}, 3}, {[]int{1, 2, 3, 4, 5}, 7},
		{lookChoices, 1}, {append([]int{1, 1, 2}, lookChoices...), 3},
	} {
		if got := pickLook(c.used); got != c.want {
			t.Errorf("用掉了 %v：得到 %d，应为 %d", c.used, got, c.want)
		}
	}
}

func TestLooks(t *testing.T) {
	dir := t.TempDir()
	servers := &server.Servers{Path: filepath.Join(dir, "servers.json")}
	open := func() *Looks {
		return &Looks{Servers: servers, Settings: prefs.Load(filepath.Join(dir, "settings.json"))}
	}
	l := open()
	a, b, c := server.Server{Host: "a", Port: 22, User: "me"}, server.Server{Host: "b", Port: 22, User: "me", Look: 1}, server.Server{Host: "c", Port: 22, User: "me"}
	for _, s := range []server.Server{a, b, c} { // 以前添加的没有外观
		_ = servers.Save(s, "")
	}
	hosts := []string{"x", "y", "z"}
	if got, want := l.Preview(hosts), map[string]int{"x": 4, "y": 5, "z": 7}; !reflect.DeepEqual(got, want) {
		t.Fatal("还没连过的，各看各的", got)
	}
	looks := func() (got []int) {
		for _, s := range servers.List() {
			got = append(got, s.Look)
		}
		return got
	}
	if got := looks(); !reflect.DeepEqual(got, []int{2, 1, 3}) {
		t.Fatal("读的时候补上并存住，选过的不动", got)
	}
	if got := l.Of("y", hosts); got != 5 {
		t.Fatal("连的时候用列表里看到的那种", got)
	}
	_ = servers.Remove(b.ID())
	l = open()
	if got := l.Of("y", nil); got != 5 || l.Of(a.ID(), nil) != 2 || l.Of(c.ID(), nil) != 3 {
		t.Fatal("别的机器走了，不该跟着变", got, looks())
	}
	if got, err := l.Set(a.ID(), 11); got != 11 || err != nil || looks()[0] != 11 {
		t.Fatal(got, err, looks())
	}
	if got, _ := l.Set("y", 11); got != 11 || l.Of("y", nil) != 11 {
		t.Fatal("用户选的，和别的一样也行")
	}
	if got, _ := l.Set("y", 6); got != 11 {
		t.Fatal("不能用的编号当没选", got)
	}
}
