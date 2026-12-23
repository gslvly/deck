package main

import (
	"errors"
	"strings"
)

// Site 是 bridge 跑在哪儿：那头的路径，和这台电脑上的程序（文件管理器、剪贴板）认得的路径怎么互换。
// 起 bridge 的命令由 main_*.go 给。以后经 SSH 连别的机器，加一种 Site 和一条 ssh 命令就行，别处不用知道。
type Site interface {
	// ToDesktop 把那头的路径换成这台电脑上的；文件够不着时说明原因。
	ToDesktop(path string) (string, error)
	// FromDesktop 反过来换。
	FromDesktop(path string) (string, error)
}

// wslSite 在 WSL 里，两边的文件互相都看得到，只是叫法不同。
type wslSite struct{ distro string }

func (s wslSite) ToDesktop(p string) (string, error) { return toWindowsPath(p, s.distro), nil }

func (s wslSite) FromDesktop(p string) (string, error) {
	if to := toWSLPath(p, s.distro); to != "" {
		return to, nil
	}
	return "", errors.New("粘贴不了 " + p + "：只支持当前 WSL 发行版和本机磁盘上的文件")
}

// localSite 就在这台电脑上，路径是同一个。
type localSite struct{}

func (localSite) ToDesktop(p string) (string, error) { return p, nil }

func (localSite) FromDesktop(p string) (string, error) {
	if !strings.HasPrefix(p, "/") {
		return "", errors.New("粘贴不了 " + p + "：不是本机上的文件")
	}
	return p, nil
}
