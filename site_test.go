package main

import "testing"

func TestSites(t *testing.T) {
	for _, c := range []struct {
		site         Site
		there, local string
	}{
		{wslSite{"Ubuntu"}, "/home/me/a b", `\\wsl.localhost\Ubuntu\home\me\a b`},
		{wslSite{"Ubuntu"}, "/mnt/c/x", `C:\x`},
		{localSite{}, "/Users/me/a b", "/Users/me/a b"},
	} {
		if got, err := c.site.ToDesktop(c.there); err != nil || got != c.local {
			t.Errorf("%T.ToDesktop(%q) = %q, %v", c.site, c.there, got, err)
		}
		if got, err := c.site.FromDesktop([]string{c.local}); err != nil || got[0] != c.there {
			t.Errorf("%T.FromDesktop(%q) = %q, %v", c.site, c.local, got, err)
		}
	}
	if _, err := (wslSite{"Ubuntu"}).FromDesktop([]string{`\\nas\a`}); err == nil {
		t.Error("网络共享上的文件，WSL 里够不着")
	}
	if _, err := (localSite{}).FromDesktop([]string{"/b", "a"}); err == nil {
		t.Error("不完整的路径不该接受")
	}
}
