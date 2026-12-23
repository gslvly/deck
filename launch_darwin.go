package main

import (
	"os"
	"os/exec"
	"strings"
)

// openHost 另开一个 Deck 连 host，空的是连本机。
func openHost(host string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	app, _, ok := strings.Cut(exe, "/Contents/MacOS/")
	if !ok {
		app = exe
	}
	args := []string{"-n", "-a", app}
	if host != "" {
		args = append(args, "--args", "--ssh", host)
	}
	return runQuiet(exec.Command("/usr/bin/open", args...))
}
