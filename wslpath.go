package main

import "strings"

// folderToOpen 把命令行里的文件夹转成 WSL 路径；转不了的原样留着，打开时会说明原因。
func folderToOpen(p, distro string) string {
	if s := toWSLPath(p, distro); s != "" {
		return s
	}
	return p
}

// toWSLPath 把资源管理器给的 Windows 路径转成 WSL 路径；转不了（别的发行版、网络共享）返回空。
func toWSLPath(p, distro string) string {
	p = strings.Trim(strings.TrimSpace(p), `"`)
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "~") {
		return p
	}
	s := strings.ReplaceAll(p, `\`, "/")
	if strings.HasPrefix(s, "//") {
		host, rest, _ := strings.Cut(s[2:], "/")
		if h := strings.ToLower(host); h != "wsl.localhost" && h != "wsl$" {
			return ""
		}
		name, rest, _ := strings.Cut(rest, "/")
		if !strings.EqualFold(name, distro) {
			return ""
		}
		return "/" + strings.TrimRight(rest, "/")
	}
	if len(s) >= 2 && s[1] == ':' {
		return strings.TrimRight("/mnt/"+strings.ToLower(s[:1])+"/"+strings.Trim(s[2:], "/"), "/")
	}
	return ""
}

// onWindowsDisk 报告 WSL 路径是不是在 /mnt/c 这样的 Windows 盘上。
func onWindowsDisk(p string) bool {
	rest, ok := strings.CutPrefix(p, "/mnt/")
	return ok && rest != "" && (len(rest) == 1 || rest[1] == '/')
}

// toWindowsPath 把 WSL 路径转成 Windows 程序认得的：/mnt/c/... 是 C:\...，其余从 \\wsl.localhost 进去。
func toWindowsPath(p, distro string) string {
	if onWindowsDisk(p) {
		rest := strings.TrimPrefix(p, "/mnt/")
		return strings.ToUpper(rest[:1]) + `:\` + strings.ReplaceAll(strings.TrimPrefix(rest[1:], "/"), "/", `\`)
	}
	return `\\wsl.localhost\` + distro + strings.ReplaceAll(p, "/", `\`)
}

// revealCommand 是资源管理器打开 path 的命令行。它有自己的一套引号规则，不能交给 exec 去拼。
func revealCommand(path string, folder bool) string {
	if folder {
		return `explorer.exe "` + path + `"`
	}
	return `explorer.exe /select,"` + path + `"`
}
