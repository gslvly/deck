package main

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

const (
	explorerRoot = `Software\Classes` // 只对当前用户，不需要管理员
	explorerVerb = "Deck"             // 旧版也是它，装上新版就接着用
	explorerText = "使用 Deck 打开"
)

// ExplorerMenu 是资源管理器右键里的「使用 Deck 打开」：文件夹上和文件夹空白处各一项。
// 开没开以注册表为准，不另外记。
type ExplorerMenu struct {
	root    string // HKEY_CURRENT_USER 下面的位置，自测时换成别处
	command string // 点了以后运行什么
	icon    string // 图标取自哪个文件
}

func (m *ExplorerMenu) keys() []string {
	return []string{m.root + `\Directory\shell\` + explorerVerb, m.root + `\Directory\Background\shell\` + explorerVerb}
}

// Enabled 有一处在就算开着。
func (m *ExplorerMenu) Enabled() bool {
	for _, path := range m.keys() {
		if k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE); err == nil {
			_ = k.Close()
			return true
		}
	}
	return false
}

// Set 打开或关掉；没能全部写好就撤回，不留半个。
func (m *ExplorerMenu) Set(on bool) error {
	if !on {
		return m.remove()
	}
	if err := m.write(); err != nil {
		return errors.Join(err, m.remove())
	}
	return nil
}

// Refresh 在启动时调用：开着的话重写一遍，程序换了位置也还能用。
func (m *ExplorerMenu) Refresh() error {
	if !m.Enabled() {
		return nil
	}
	return m.write()
}

func (m *ExplorerMenu) write() error {
	for _, path := range m.keys() {
		err := errors.Join(
			setString(path+`\command`, "", m.command),
			setString(path, "Icon", `"`+m.icon+`"`),
			setString(path, "", explorerText))
		if err != nil {
			return err
		}
	}
	return nil
}

func (m *ExplorerMenu) remove() error {
	var errs []error
	for _, path := range m.keys() {
		for _, p := range []string{path + `\command`, path} {
			if err := registry.DeleteKey(registry.CURRENT_USER, p); !errors.Is(err, registry.ErrNotExist) {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// setString 写一个字符串值，键不存在就建；name 为空是默认值。
func setString(path, name, value string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(name, value)
}
