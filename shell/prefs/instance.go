package prefs

import "net/url"

// Suffix 加在每台服务器各有一份的名字后面，本机的是空的。
func Suffix(host string) string {
	if host == "" {
		return ""
	}
	return "-ssh-" + url.QueryEscape(host) // 主机写成 ssh://user@host:22 时也能当文件名
}

func FileName(host string) string { return "settings" + Suffix(host) + ".json" }
