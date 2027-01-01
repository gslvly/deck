package system

import (
	"errors"
	"os"
	"os/exec"
	"syscall"

	"deckweb/shell/site"
)

// Reveal 在资源管理器中打开：文件夹是进到里面，文件是打开它所在的文件夹并选中它。
func Reveal(path string, folder bool) error {
	// 不存在时资源管理器不报错，只会打开「文档」，所以先看一眼
	if _, err := os.Lstat(path); err != nil {
		return errors.New("在资源管理器中打不开 " + path + "：可能已经删掉，或名字里有 Windows 不支持的字符")
	}
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: site.RevealCommand(path, folder)}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }() // 打开了退出码也是 1，不用看
	return nil
}
