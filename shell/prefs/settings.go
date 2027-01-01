// Package prefs 存设置。
package prefs

import (
	"encoding/json"
	"image"
	"log"
	"os"
	"path/filepath"
	"sync"
)

// Settings 是要记到下次的几个选项，改了就写盘。settings.json 是窗口和本机的；每台服务器另有一份，只用其中的工作台，见 FileName。
type Settings struct {
	path string
	mu   sync.Mutex
	data Data
}

type Data struct {
	DockCorner   *image.Point `json:"dockCorner,omitempty"` // 用户拖过之后，入口右下角的位置
	HideDock     bool         `json:"hideDock,omitempty"`
	Workspaces   []string     `json:"workspaces,omitempty"`   // 工作台的 WSL 路径，按侧栏里的顺序
	Workspace    string       `json:"workspace,omitempty"`    // 当前工作台
	PreviewWidth int          `json:"previewWidth,omitempty"` // 文件预览的宽度，拖过才有
	ShowAgents   bool         `json:"showAgents,omitempty"`   // 侧栏停在「智能体」模式

	Secretary string `json:"secretary,omitempty"` // 秘书正在聊的那次对话，claude 的编号

	Joined  []string       `json:"joined,omitempty"`  // 侧栏里有哪些服务器，按顺序；下次启动还列着，但不自动连
	Machine string         `json:"machine,omitempty"` // 当前在哪台，空的是本机
	Folded  []string       `json:"folded,omitempty"`  // 哪几台的分组折叠着
	Looks   map[string]int `json:"looks,omitempty"`   // 不是在 Deck 里添加的那些服务器的外观，见 Looks
}

func Load(path string) *Settings {
	s := &Settings{path: path}
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(raw, &s.data)
	}
	if err != nil && !os.IsNotExist(err) {
		log.Printf("读设置失败，用默认值：%v", err)
	}
	return s
}

// Beside 是放在设置旁边的另一个文件。
func (s *Settings) Beside(name string) string { return filepath.Join(filepath.Dir(s.path), name) }

// Get 里的列表和表都不要改，要改的先复制一份，再用 Change 换上。
func (s *Settings) Get() Data {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data
}

func (s *Settings) Change(fn func(*Data)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.data)
	raw, err := json.Marshal(s.data)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(s.path), 0o700)
	}
	if err == nil {
		err = os.WriteFile(s.path, raw, 0o600)
	}
	if err != nil {
		log.Printf("写设置失败：%v", err)
	}
}
