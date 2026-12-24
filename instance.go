package main

import "net/url"

// instanceSuffix 加在每台服务器各有一份的名字后面，本机的是空的。
func instanceSuffix(host string) string {
	if host == "" {
		return ""
	}
	return "-ssh-" + url.QueryEscape(host) // 主机写成 ssh://user@host:22 时也能当文件名
}

func settingsName(host string) string { return "settings" + instanceSuffix(host) + ".json" }
