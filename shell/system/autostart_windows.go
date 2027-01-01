package system

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows/registry"
)

const (
	AutoStartRoot = `Software\Microsoft\Windows\CurrentVersion` // 只对当前用户，不需要管理员
	AutoStartName = "DeckWeb"
	maxRunCommand = 260 // 启动项的命令再长系统就不认了
)

// AutoStart 是开机自启。启动项和别的程序放在同一个键里，所以只读写自己那个值，不动键本身。
// 开没开以注册表为准，不另外记。
type AutoStart struct {
	Root    string // HKEY_CURRENT_USER 下面的位置，自测时换成别处
	Command string // 登录后运行什么
}

func (a *AutoStart) Run() string { return a.Root + `\Run` }

// approved 是任务管理器和系统设置记「禁用了哪些启动项」的地方。
func (a *AutoStart) Approved() string { return a.Root + `\Explorer\StartupApproved\Run` }

// Enabled 报告登录后会不会真的启动：在任务管理器里禁用了也算没开。
func (a *AutoStart) Enabled() bool { return a.registered() && !a.blocked() }

func (a *AutoStart) registered() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, a.Run(), registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(AutoStartName)
	return err == nil
}

func (a *AutoStart) blocked() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, a.Approved(), registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	state, _, err := k.GetBinaryValue(AutoStartName)
	return err == nil && len(state) > 0 && state[0]&1 == 1 // 第一个字节是奇数表示禁用
}

// Set 打开或关掉。打开时也解除任务管理器里的禁用；没能全部写好就撤回。
func (a *AutoStart) Set(on bool) error {
	if !on {
		return a.remove()
	}
	if err := errors.Join(a.write(), deleteValue(a.Approved(), AutoStartName)); err != nil {
		return errors.Join(err, a.remove())
	}
	return nil
}

// Refresh 在启动时调用：开着的话重写命令，程序换了位置也还能用。用户在任务管理器里禁用的，仍然禁用。
func (a *AutoStart) Refresh() error {
	if !a.registered() {
		return nil
	}
	return a.write()
}

func (a *AutoStart) write() error {
	if n := len(utf16.Encode([]rune(a.Command))); n > maxRunCommand {
		return fmt.Errorf("启动命令有 %d 个字符，系统最多允许 %d 个；把程序放到短一点的路径下再试", n, maxRunCommand)
	}
	return SetString(a.Run(), AutoStartName, a.Command)
}

func (a *AutoStart) remove() error {
	return errors.Join(deleteValue(a.Run(), AutoStartName), deleteValue(a.Approved(), AutoStartName))
}

// Sweep 清掉以前的版本给每台服务器各写的一个启动项，它们会再开一个 Deck。
func (a *AutoStart) Sweep() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, a.Run(), registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	names, err := k.ReadValueNames(0)
	_ = k.Close()
	for _, name := range names {
		if strings.HasPrefix(name, AutoStartName+"-ssh-") {
			err = errors.Join(err, deleteValue(a.Run(), name), deleteValue(a.Approved(), name))
		}
	}
	return err
}

// deleteValue 删一个值，本来就没有不算错。
func deleteValue(path, name string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err == nil {
		defer k.Close()
		err = k.DeleteValue(name)
	}
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}
