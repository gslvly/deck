package main

import (
	"os"
	"os/exec"
)

// openHost 另开一个 Deck 连 host，空的是连 WSL。
func openHost(host string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe)
	if host != "" {
		cmd.Args = append(cmd.Args, "--ssh", host)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
