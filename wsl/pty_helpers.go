package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"
)

func buildSessionEnv(base []string, cwd string, sid int, socketPath string) []string {
	overrides := map[string]string{
		"TERM":         "xterm-256color",
		"COLORTERM":    "truecolor",
		"TERM_PROGRAM": "Deck",
		"PWD":          cwd,
		"DECK_SESSION": strconv.Itoa(sid),
	}
	if socketPath != "" {
		overrides["DECK_SOCKET"] = socketPath
	}

	hasLang := false
	out := make([]string, 0, len(base)+len(overrides)+1)
	for _, kv := range base {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if k == "LANG" && v != "" {
			hasLang = true
		}
		if _, replaced := overrides[k]; replaced {
			continue
		}
		out = append(out, kv)
	}
	if !hasLang {
		out = append(out, "LANG=C.UTF-8")
	}
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}

// splitUTF8Complete separates trailing incomplete UTF-8 multi-byte bytes (at most 3)
// so multi-byte characters split across PTY reads are never corrupted into U+FFFD.
func splitUTF8Complete(data []byte) (complete []byte, remainder []byte) {
	n := len(data)
	if n == 0 {
		return data, nil
	}
	// Check up to the last 3 bytes for a UTF-8 leading byte whose sequence is incomplete.
	limit := n - 3
	if limit < 0 {
		limit = 0
	}
	for i := n - 1; i >= limit; i-- {
		b := data[i]
		if b < 0x80 {
			// ASCII byte: everything up to here is complete.
			return data, nil
		}
		if b >= 0xC0 {
			if utf8.FullRune(data[i:]) {
				return data, nil
			}
			return data[:i], data[i:]
		}
		// Continuation byte (0x80..0xBF): keep scanning left for its leading byte.
	}
	return data, nil
}

func extractExitStatus(ps *os.ProcessState, waitErr error) (code int, signal int) {
	if ps != nil {
		if ws, ok := ps.Sys().(syscall.WaitStatus); ok {
			if ws.Signaled() {
				return -1, int(ws.Signal())
			}
			return ws.ExitStatus(), 0
		}
		return ps.ExitCode(), 0
	}
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) && exitErr.ProcessState != nil {
		return exitErr.ProcessState.ExitCode(), 0
	}
	return -1, 0
}

// foregroundPgid returns the terminal's foreground process group (the shell's own pid when idle), 0 if unknown.
func (s *ptySession) foregroundPgid() int {
	statBytes, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", s.pid))
	if err != nil {
		return 0
	}
	tpgid, ok := parseProcTPGID(string(statBytes))
	if !ok {
		return 0
	}
	return tpgid
}

// inspectSessionProc mirrors ~/termhub/server/server.js info() using Linux /proc.
func inspectSessionProc(s *ptySession) aliveInfoItem {
	item := aliveInfoItem{
		Sid:   s.sid,
		Alive: true,
		Shell: s.shellName,
	}

	if cwd, err := os.Readlink(fmt.Sprintf("/proc/%d/cwd", s.pid)); err == nil {
		item.Cwd = &cwd
	} else if s.initialCwd != "" {
		fallback := s.initialCwd
		item.Cwd = &fallback
	}

	tpgid := s.foregroundPgid()
	if tpgid <= 0 || tpgid == s.pid {
		return item
	}

	item.Busy = true
	item.Title = s.TitleFor(tpgid)
	item.Status, item.Keys = s.status.For(tpgid), s.ReadsKeys()
	fgPID := tpgid
	fg := "?"
	if isProcMissingOrZombie(fgPID) {
		// In pipelines where the process-group leader has exited (e.g. `true | sleep 30`),
		// find another live member of process group tpgid.
		if alt := findProcessInGroup(tpgid, s.pid); alt > 0 {
			fgPID = alt
		}
	}
	if commBytes, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", fgPID)); err == nil {
		fg = strings.TrimSpace(string(commBytes))
	}
	if cmdlineBytes, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", fgPID)); err == nil {
		argv := splitNullArgs(cmdlineBytes)
		if guess := prettyCmd(fg, argv); guess != "" {
			fg = guess
		}
	}
	item.Fg = &fg

	if fgCwd, err := os.Readlink(fmt.Sprintf("/proc/%d/cwd", fgPID)); err == nil {
		item.Cwd = &fgCwd
	}

	return item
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

func splitNullArgs(b []byte) []string {
	parts := bytes.Split(b, []byte{0})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) > 0 {
			out = append(out, string(p))
		}
	}
	return out
}

var (
	runtimeBinRe  = regexp.MustCompile(`^(node|bun|deno|python\d?(\.\d+)?)$`)
	nodeModulesRe = regexp.MustCompile(`node_modules/(@[^/]+/[^/]+|[^/]+)/`)
	versionCommRe = regexp.MustCompile(`^\d+\.\d+`)
)

func prettyCmd(comm string, argv []string) string {
	if len(argv) == 0 {
		return ""
	}
	first := filepath.Base(argv[0])
	if runtimeBinRe.MatchString(first) && len(argv) > 1 {
		script := argv[1]
		if m := nodeModulesRe.FindStringSubmatch(script); len(m) > 1 {
			pkg := m[1]
			if strings.Contains(pkg, "claude-code") {
				return "claude"
			}
			if strings.Contains(pkg, "codex") {
				return "codex"
			}
			return filepath.Base(pkg)
		}
		return filepath.Base(script)
	}
	if versionCommRe.MatchString(comm) || comm == "MainThread" {
		if strings.Contains(argv[0], "/claude/versions/") {
			return "claude"
		}
		return first
	}
	return ""
}

// detectUserShell returns the user's login shell from /etc/passwd, falling back to $SHELL or /bin/bash.
func detectUserShell() string {
	uid := strconv.Itoa(os.Getuid())
	if f, err := os.Open("/etc/passwd"); err == nil {
		defer f.Close()
		r := bufio.NewReader(f)
		for {
			line, err := r.ReadString('\n')
			if line != "" {
				fields := strings.Split(strings.TrimRight(line, "\r\n"), ":")
				if len(fields) >= 7 && fields[2] == uid && fields[6] != "" {
					return fields[6]
				}
			}
			if err != nil {
				if err == io.EOF {
					break
				}
				break
			}
		}
	}
	if sh := os.Getenv("SHELL"); sh != "" {
		return sh
	}
	return "/bin/bash"
}
