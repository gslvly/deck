package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// 这里都是从 /proc 里问进程的事，macOS 的在 proc_darwin.go。

const (
	ioctlGetTermios = syscall.TCGETS
	fallbackShell   = "/bin/bash"
	fallbackLang    = "C.UTF-8"
)

// procForeground 是 pid 所在终端的前台进程组，问不到是 0。
func procForeground(pid int) int {
	statBytes, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0
	}
	tpgid, ok := parseProcTPGID(string(statBytes))
	if !ok {
		return 0
	}
	return tpgid
}

func procCwd(pid int) (string, error) { return os.Readlink(fmt.Sprintf("/proc/%d/cwd", pid)) }

// procCommand 是进程名和完整的命令行，问不到的留空。
func procCommand(pid int) (comm string, argv []string) {
	if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid)); err == nil {
		comm = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid)); err == nil {
		argv = splitNullArgs(b)
	}
	return comm, argv
}

func parseProcStatFields(stat string) (state byte, pgrp int, tpgid int, ok bool) {
	idx := strings.LastIndexByte(stat, ')')
	if idx < 0 || idx+2 >= len(stat) {
		return 0, 0, 0, false
	}
	fields := strings.Fields(stat[idx+2:])
	// After ") ", field[0]=state (3), field[1]=ppid (4), field[2]=pgrp (5), ..., field[5]=tpgid (8).
	if len(fields) <= 5 || len(fields[0]) == 0 {
		return 0, 0, 0, false
	}
	pg, err1 := strconv.Atoi(fields[2])
	tp, err2 := strconv.Atoi(fields[5])
	if err1 != nil || err2 != nil {
		return 0, 0, 0, false
	}
	return fields[0][0], pg, tp, true
}

func parseProcTPGID(stat string) (int, bool) {
	_, _, tpgid, ok := parseProcStatFields(stat)
	return tpgid, ok
}

func isProcMissingOrZombie(pid int) bool {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return true
	}
	state, _, _, ok := parseProcStatFields(string(b))
	return !ok || state == 'Z' || state == 'X'
}

func findProcessInGroup(pgid, excludePID int) int {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 || pid == excludePID {
			continue
		}
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			continue
		}
		state, pg, _, ok := parseProcStatFields(string(b))
		if ok && pg == pgid && state != 'Z' && state != 'X' {
			return pid
		}
	}
	return 0
}
