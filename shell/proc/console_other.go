//go:build !windows

package proc

import "os/exec"

// HideConsole 只有 Windows 要用。
func HideConsole(*exec.Cmd) {}
