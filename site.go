package main

import (
	"errors"
	"strings"
)

// Site 是 bridge 跑在哪儿：那头的路径，和这台电脑上的程序（文件管理器、剪贴板）认得的路径怎么互换。
// 起 bridge 的命令由 main_*.go 给。经 SSH 连别的机器的在 sshsite.go。
type Site interface {
	// ToDesktop 把那头的路径换成放进剪贴板的；文件够不着时说明原因。
	ToDesktop(path string) (string, error)
	// FromDesktop 反过来换，有一个换不了就报错。
	FromDesktop(files []string) ([]string, error)
	// Modes 说那头这个文件的权限作不作数，传到别的机器上时要不要带过去。
	Modes(path string) bool
}

// wslSite 在 WSL 里，两边的文件互相都看得到，只是叫法不同。
type wslSite struct{ distro string }

func (s wslSite) ToDesktop(p string) (string, error) { return toWindowsPath(p, s.distro), nil }

// Modes：Windows 盘上的文件在 WSL 里看起来全都可执行。
func (wslSite) Modes(p string) bool { return !onWindowsDisk(p) }

func (s wslSite) FromDesktop(files []string) ([]string, error) {
	there := make([]string, len(files))
	for i, p := range files {
		if there[i] = toWSLPath(p, s.distro); there[i] == "" {
			return nil, errors.New("粘贴不了 " + p + "：只支持当前 WSL 发行版和本机磁盘上的文件")
		}
	}
	return there, nil
}

// localSite 就在这台电脑上，路径是同一个。
type localSite struct{}

func (localSite) ToDesktop(p string) (string, error) { return p, nil }

func (localSite) Modes(string) bool { return true }

func (localSite) FromDesktop(files []string) ([]string, error) {
	for _, p := range files {
		if !strings.HasPrefix(p, "/") {
			return nil, errors.New("粘贴不了 " + p + "：不是本机上的文件")
		}
	}
	return files, nil
}
