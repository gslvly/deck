package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// runOpen implements `deck open [dir]`: resolves the target directory and launches Deck
// with `--open=<percent-encoded-path>`, detached in a new session.
func runOpen(args []string, getenv func(string) string) error {
	if getenv == nil {
		getenv = os.Getenv
	}
	target := "."
	if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
		target = args[0]
	}

	dir, err := resolveOpenDir(target)
	if err != nil {
		return err
	}

	// 在经 SSH 开的终端里：Deck 在另一台电脑上，请常驻进程转告它
	sock, exe := getenv("DECK_SOCKET"), ""
	if getenv("DECK_EXE") == "" && filepath.Base(sock) == signalSock {
		return askToOpen(sock, dir)
	}
	if exe, err = findDeckExe(getenv); err != nil {
		if reply := askToOpen(filepath.Join(defaultKeepDir(), signalSock), dir); !errors.Is(reply, errNoKeeper) {
			return reply
		}
		return err
	}

	arg := "--open=" + url.PathEscape(dir)
	cmd := exec.Command(exe, arg)
	if st, err := os.Stat("/mnt/c"); err == nil && st.IsDir() {
		cmd.Dir = "/mnt/c"
	}
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动 Deck 失败: %w", err)
	}
	_ = cmd.Process.Release()
	return nil
}

func resolveOpenDir(target string) (string, error) {
	if target == "~" || strings.HasPrefix(target, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			if target == "~" {
				target = home
			} else {
				target = filepath.Join(home, target[2:])
			}
		}
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	st, err := os.Stat(abs)
	if err != nil || !st.IsDir() {
		return "", fmt.Errorf("不是目录：%s", abs)
	}
	return abs, nil
}

func findDeckExe(getenv func(string) string) (string, error) {
	if override := strings.TrimSpace(getenv("DECK_EXE")); override != "" {
		st, err := os.Stat(override)
		if err != nil || st.IsDir() {
			return "", fmt.Errorf("DECK_EXE 不存在或不是文件：%s", override)
		}
		return override, nil
	}

	return installedDeck()
}

// installedWindowsDeck 是装在 Windows 里的 Deck.exe。
func installedWindowsDeck() (string, error) {
	localAppDataWin, err := queryWindowsLocalAppData()
	if err != nil {
		return "", err
	}
	localAppDataWSL, err := winPathToWSL(localAppDataWin)
	if err != nil {
		return "", err
	}

	exe := filepath.Join(localAppDataWSL, "Programs", "Deck", "Deck.exe")
	st, err := os.Stat(exe)
	if err != nil || st.IsDir() {
		return "", fmt.Errorf("还没安装 Deck：未找到 %s", exe)
	}
	return exe, nil
}

func queryWindowsLocalAppData() (string, error) {
	cmdPath, err := exec.LookPath("cmd.exe")
	if err != nil {
		const fallback = "/mnt/c/Windows/System32/cmd.exe"
		if _, statErr := os.Stat(fallback); statErr == nil {
			cmdPath = fallback
		} else {
			return "", errors.New("找不到 cmd.exe，无法定位 %LOCALAPPDATA%（可设置 DECK_EXE 环境变量）")
		}
	}

	cmd := exec.Command(cmdPath, "/c", "echo", "%LOCALAPPDATA%")
	if st, err := os.Stat("/mnt/c"); err == nil && st.IsDir() {
		cmd.Dir = "/mnt/c"
	}
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("查询 %%LOCALAPPDATA%% 失败: %w", err)
	}
	val := strings.TrimSpace(strings.ReplaceAll(string(out), "\r", ""))
	if val == "" || val == "%LOCALAPPDATA%" {
		return "", errors.New("无法解析 %LOCALAPPDATA%")
	}
	return val, nil
}

func winPathToWSL(winPath string) (string, error) {
	winPath = strings.TrimSpace(winPath)
	if len(winPath) >= 2 && winPath[1] == ':' {
		drive := strings.ToLower(string(winPath[0]))
		rest := strings.ReplaceAll(winPath[2:], "\\", "/")
		rest = strings.TrimPrefix(rest, "/")
		if rest == "" {
			return "/mnt/" + drive, nil
		}
		return "/mnt/" + drive + "/" + rest, nil
	}
	wslpathBin, err := exec.LookPath("wslpath")
	if err != nil {
		return "", fmt.Errorf("无法转换 Windows 路径: %s", winPath)
	}
	out, err := exec.Command(wslpathBin, "-u", winPath).Output()
	if err != nil {
		return "", fmt.Errorf("wslpath 转换失败: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}
