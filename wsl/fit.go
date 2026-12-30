package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// 开工前看看 claude 能不能用：没装、没登录的当场说清楚，不让它停在登录画面上。
// 在 deck hire 里查，这时的 PATH 和变量就是 claude 要用的那些。

// unfit 是这台机器还干不了活，话是说给用户听的。
type unfit string

func (u unfit) Error() string { return string(u) }

const (
	exitUnfit   = 78 // deck hire 因为 unfit 退出，外壳照着这个认
	loginWithin = 5 * time.Second
)

// checkLogin 问 claude 自己登录了没有。问不出来的都放行，它会自己说。
func checkLogin(bin string, env []string) error {
	ask := func(args ...string) string {
		ctx, cancel := context.WithTimeout(context.Background(), loginWithin)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Env, cmd.Dir = env, os.Getenv("HOME") // 不在仓库里跑：还没信任过，里面的设置不能让它读
		cmd.WaitDelay = 100 * time.Millisecond
		out, _ := cmd.Output()
		return string(out)
	}
	if !knowsAuth(ask("--version")) { // 更早的会把 auth status 当成要它干的活
		return nil
	}
	var said struct {
		LoggedIn *bool  `json:"loggedIn"`
		Method   string `json:"authMethod"`
	}
	if json.Unmarshal([]byte(ask("auth", "status")), &said) != nil || said.LoggedIn == nil || *said.LoggedIn || said.Method != "none" || ownLogin() {
		return nil
	}
	return unfit("这台上的 Claude Code 还没登录。在这台开一个终端，运行 claude 登录好了再来")
}

// knowsAuth 看版本够不够新，2.1.41 起才有 claude auth。
func knowsAuth(version string) bool {
	number, _, _ := strings.Cut(strings.TrimSpace(version), " ")
	return newerThan(number, []int{2, 1, 41})
}

func newerThan(version string, least []int) bool {
	parts := strings.Split(version, ".")
	for i, want := range least {
		if i >= len(parts) {
			return false
		}
		n := 0
		for _, c := range parts[i] {
			if c < '0' || c > '9' {
				return false
			}
			n = n*10 + int(c-'0')
		}
		if n != want {
			return n > want
		}
	}
	return len(parts[0]) > 0
}

// ownLogin 看仓库是不是自己带着登录用的设置。那种要信任以后才读，上面问的时候没算进去。
func ownLogin() bool {
	dir, err := os.Getwd()
	if err != nil {
		return false
	}
	place, err := placeOf(dir)
	if err != nil {
		return false
	}
	for _, d := range place.dirs {
		for _, name := range []string{"settings.json", "settings.local.json"} {
			if hasLogin(filepath.Join(d, ".claude", name)) {
				return true
			}
		}
	}
	return false
}

// hasLogin 看一份设置里有没有登录用的。
func hasLogin(path string) bool {
	raw, _, _, _ := readSettingsFile(path)
	for _, sign := range []string{"ANTHROPIC_", "CLAUDE_CODE_", "apiKeyHelper"} {
		if strings.Contains(string(raw), sign) {
			return true
		}
	}
	return false
}

// lastSaid 是秘书或工人没有好好退出时，最后说了什么。
func (s *ptySession) lastSaid(code int) string {
	if s.crew == nil || code == 0 {
		return ""
	}
	said := s.last.String()
	if code == exitUnfit { // 只要自己说的那一行，前面的可能是用户的启动脚本打的
		said = said[strings.LastIndexByte(said, '\n')+1:]
	}
	return said
}
