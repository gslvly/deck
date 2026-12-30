package main

import (
	"bytes"
	"encoding/binary"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// macOS 没有 /proc，进程的事用 sysctl 和 proc_info 问。

const (
	ioctlGetTermios = syscall.TIOCGETA
	fallbackShell   = "/bin/zsh"
	fallbackLang    = "en_US.UTF-8"
	procZombie      = 5 // SZOMB
)

// procForeground 是 pid 所在终端的前台进程组，问不到是 0。
func procForeground(pid int) int {
	p, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return 0
	}
	return int(p.Eproc.Tpgid)
}

// procCwd 问进程的当前目录，相当于 libproc 的 proc_pidinfo(PROC_PIDVNODEPATHINFO)。
func procCwd(pid int) (string, error) {
	const (
		callPidInfo   = 2
		vnodePathInfo = 9
		infoSize      = 2352 // struct proc_vnodepathinfo：当前目录和根目录各一份
		pathAt        = 152  // 前面是 struct vnode_info
		pathMax       = 1024
	)
	var info [infoSize]byte
	n, _, errno := syscall.Syscall6(syscall.SYS_PROC_INFO, callPidInfo, uintptr(pid), vnodePathInfo, 0, uintptr(unsafe.Pointer(&info[0])), infoSize)
	if errno != 0 {
		return "", errno
	}
	path, _, _ := bytes.Cut(info[pathAt:pathAt+pathMax], []byte{0})
	if n < infoSize || len(path) == 0 {
		return "", syscall.ESRCH
	}
	return string(path), nil
}

// procCommand 是进程名和完整的命令行，问不到的留空。
// 进程名取启动时用的那个名字：系统记的是链接指向的文件名，codex 会变成 codex-aarch64-ap。
func procCommand(pid int) (comm string, argv []string) {
	if b, err := unix.SysctlRaw("kern.procargs2", pid); err == nil {
		if path, args := parseProcArgs(b); path != "" {
			return filepath.Base(path), args
		}
	}
	if p, err := unix.SysctlKinfoProc("kern.proc.pid", pid); err == nil { // 别的用户的进程看不到命令行
		comm = unix.ByteSliceToString(p.Proc.P_comm[:])
	}
	return comm, nil
}

// parseProcArgs 解开 kern.procargs2：参数个数、程序路径、几个补齐用的 0、各个参数，再后面是环境变量。
func parseProcArgs(b []byte) (path string, argv []string) {
	if len(b) < 4 {
		return "", nil
	}
	argc := int(binary.NativeEndian.Uint32(b))
	exe, rest, _ := bytes.Cut(b[4:], []byte{0})
	args := splitNullArgs(bytes.TrimLeft(rest, "\x00"))
	return string(exe), args[:min(max(argc, 0), len(args))]
}

func isProcMissingOrZombie(pid int) bool {
	p, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	return err != nil || p.Proc.P_stat == procZombie
}

func findProcessInGroup(pgid, excludePID int) int {
	list, err := unix.SysctlKinfoProcSlice("kern.proc.pgrp", pgid)
	if err != nil {
		return 0
	}
	for _, p := range list {
		if pid := int(p.Proc.P_pid); pid != excludePID && p.Proc.P_stat != procZombie {
			return pid
		}
	}
	return 0
}

// procsUnder 是这几个终端里各有哪些进程，按终端的 shell 分。
func procsUnder(shells []int) map[int][]int {
	found := map[int][]int{}
	for _, shell := range shells {
		p, err := unix.SysctlKinfoProc("kern.proc.pid", shell)
		if err != nil {
			continue
		}
		list, err := unix.SysctlKinfoProcSlice("kern.proc.tty", int(p.Eproc.Tdev))
		if err != nil {
			continue
		}
		for _, q := range list {
			found[shell] = append(found[shell], int(q.Proc.P_pid))
		}
	}
	return found
}
