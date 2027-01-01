package system

import (
	"encoding/hex"

	"golang.org/x/sys/windows/registry"
)

// SetString 写一个字符串值，键不存在就建；name 为空是默认值。
func SetString(path, name, value string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(name, value)
}

// ReadTree 列出 root 下所有的值，键是「相对路径:值名」；二进制的写成十六进制。
func ReadTree(root string) map[string]string {
	values := map[string]string{}
	var walk func(path string)
	walk = func(path string) {
		k, err := registry.OpenKey(registry.CURRENT_USER, root+path, registry.READ)
		if err != nil {
			return
		}
		defer k.Close()
		names, _ := k.ReadValueNames(0)
		for _, name := range names {
			value, _, err := k.GetStringValue(name)
			if err != nil {
				raw, _, _ := k.GetBinaryValue(name)
				value = hex.EncodeToString(raw)
			}
			values[path+":"+name] = value
		}
		subs, _ := k.ReadSubKeyNames(0)
		for _, sub := range subs {
			walk(path + `\` + sub)
		}
	}
	walk("")
	return values
}
