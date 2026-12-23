package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// sshHosts 列出 ~/.ssh/config 里写了名字的主机，按写的先后；带通配符的不是主机，跳过。
func sshHosts(home string) []string {
	var hosts []string
	readSSHConfig(filepath.Join(home, ".ssh"), "config", 0, &hosts)
	return hosts
}

func readSSHConfig(dir, name string, depth int, hosts *[]string) {
	if rest, ok := strings.CutPrefix(name, "~/"); ok {
		name = filepath.Join(filepath.Dir(dir), rest)
	} else if !filepath.IsAbs(name) {
		name = filepath.Join(dir, name)
	}
	files, _ := filepath.Glob(name)
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for line := range strings.Lines(string(raw)) {
			words := strings.Fields(strings.Replace(line, "=", " ", 1))
			if len(words) < 2 {
				continue
			}
			switch strings.ToLower(words[0]) {
			case "include":
				for _, w := range words[1:] {
					if depth < 4 { // 可能互相引用
						readSSHConfig(dir, strings.Trim(w, `"`), depth+1, hosts)
					}
				}
			case "host":
				for _, w := range words[1:] {
					w = strings.Trim(w, `"`)
					if strings.HasPrefix(w, "#") {
						break
					}
					if !strings.ContainsAny(w, "*?!") && !strings.HasPrefix(w, "-") && !slices.Contains(*hosts, w) {
						*hosts = append(*hosts, w)
					}
				}
			}
		}
	}
}
