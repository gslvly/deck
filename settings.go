package main

import (
	"encoding/json"
	"image"
	"log"
	"os"
	"path/filepath"
	"sync"
)

// Settings 是要记到下次的几个选项，改了就写盘。
type Settings struct {
	path string
	mu   sync.Mutex
	data settingsData
}

type settingsData struct {
	DockCorner   *image.Point `json:"dockCorner,omitempty"` // 用户拖过之后，入口右下角的位置
	HideDock     bool         `json:"hideDock,omitempty"`
	Workspaces   []string     `json:"workspaces,omitempty"`   // 工作台的 WSL 路径，按侧栏里的顺序
	Workspace    string       `json:"workspace,omitempty"`    // 当前工作台
	PreviewWidth int          `json:"previewWidth,omitempty"` // 文件预览的宽度，拖过才有
	ShowAgents   bool         `json:"showAgents,omitempty"`   // 侧栏停在「智能体」模式
}

func LoadSettings(path string) *Settings {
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

func (s *Settings) Get() settingsData {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data
}

func (s *Settings) Change(fn func(*settingsData)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.data)
	err := os.MkdirAll(filepath.Dir(s.path), 0o700)
	if err == nil {
		err = os.WriteFile(s.path, mustJSON(s.data), 0o600)
	}
	if err != nil {
		log.Printf("写设置失败：%v", err)
	}
}
