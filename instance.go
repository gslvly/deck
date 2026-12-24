package main

import "net/url"

// 每台主机各开一个 Deck：各有各的窗口、设置和入口，和连本机的那个互不影响。

// instanceSuffix 加在各种名字后面把它们分开，连本机（WSL）的是空的。
func instanceSuffix(host string) string {
	if host == "" {
		return ""
	}
	return "-ssh-" + url.QueryEscape(host) // 主机写成 ssh://user@host:22 时也能当文件名
}

func settingsName(host string) string { return "settings" + instanceSuffix(host) + ".json" }

func windowTitle(name string) string {
	if name == "" {
		return "Deck"
	}
	return "Deck — " + name
}
