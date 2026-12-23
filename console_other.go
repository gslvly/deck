//go:build !windows

package main

import "os/exec"

// hideConsole 只有 Windows 要用。
func hideConsole(*exec.Cmd) {}
