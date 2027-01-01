package main

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"

	"deckweb/shell/server"
	"deckweb/shell/testkit"
	"deckweb/sshtest"

	"github.com/zalando/go-keyring"
)

// branch 是本机的一套（office），再加一台测试服务器：真的 SSH、真的常驻 deck，那头的 claude 是假的。
type branch struct {
	*office
	far    *sshtest.Server
	garage *Garage
	at     string // 服务器的编号
}

func newBranch(t *testing.T) *branch {
	t.Helper()
	if _, err := os.Stat("/usr/bin/sha256sum"); err != nil {
		t.Skip("要在 Linux 上冒充服务器")
	}
	keyring.MockInit()
	b := &branch{office: newOffice(t), far: &sshtest.Server{Password: "对"}}
	s := openServer(t, b.far)
	s.Name = "甲"
	home := b.far.Home
	for _, dir := range []string{"proj/api/.git", "proj/web/.git", "bin"} {
		_ = os.MkdirAll(filepath.Join(home, dir), 0o755)
	}
	fake, _ := filepath.Abs("../wsl/testdata/claude.sh")
	if err := os.Symlink(fake, home+"/bin/claude"); err != nil {
		t.Fatal(err)
	}
	for _, rc := range []string{".zshrc", ".bash_profile", ".profile"} {
		testkit.WriteFile(t, filepath.Join(home, rc), "PATH="+home+"/bin:/usr/bin:/bin; FAKE_SLOW=0.4; export PATH FAKE_SLOW\n")
	}
	testkit.WriteFile(t, home+"/heard", "")
	b.trustFar("proj/api", "proj/web")
	b.wire()
	places := b.garage.Places(Here{"Ubuntu", "WSL"})
	if got, err := places.handle(placeRequest{Method: "place:connect", Server: s, Secret: "对", Trust: s.HostKey}); err != nil || got != (connected{}) {
		t.Fatal(got, err)
	}
	b.at = s.ID()
	b.online()
	b.there().addFolder("~/proj", func(string, error) {})
	testkit.Eventually(t, "服务器上的工作台", func() bool { return len(b.there().workspaces.List()) == 1 })
	t.Cleanup(func() { b.reboot(); b.leave() })
	return b
}

// wire 让这个窗口能连服务器。重开 Deck 以后也要再来一次。
func (b *branch) wire() {
	keep, _ := os.MkdirTemp("", "dk") // socket 的路径不能太长
	_ = os.Remove(keep)
	if old, err := os.ReadFile(b.home + "/keep"); err == nil {
		keep = string(old)
	}
	testkit.WriteFile(b.t, b.home+"/keep", keep)
	b.t.Cleanup(func() { _ = os.RemoveAll(keep) })
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	_, _ = fmt.Fprintf(w, "#!/bin/sh\ncase \"$*\" in 'bridge --keep'*) shift 2; exec '%s' bridge --keep=%s \"$@\";; esac\nexec '%s' \"$@\"\n", b.bridge, keep, b.bridge)
	_ = w.Close()
	files := fstest.MapFS{"remote/deck-linux-amd64.gz": {Data: z.Bytes()}, "remote/deck-linux-arm64.gz": {Data: z.Bytes()}}
	settings, servers := b.hub.settings, &server.Servers{Path: filepath.Join(b.home, "conf/servers.json")}
	b.garage = &Garage{Hub: b.hub, Servers: servers, Vault: server.Vault{Service: "test"}, Bundle: NewBundle(files), Looks: &Looks{Servers: servers, Settings: settings}, Clip: &Clipboard{FileClipboard: &memClipboard{}}, Home: b.home, Dir: b.home + "/conf"}
	b.hub.fleet.Make = b.garage.Make
}

func (b *branch) there() *Machine { return b.hub.fleet.Find(b.at) }

func (b *branch) online() {
	b.t.Helper()
	testkit.Eventually(b.t, "连上服务器", func() bool { m := b.there(); return m != nil && m.online() })
}

func (b *branch) press(name string) {
	b.hub.FromMain(mustJSON(map[string]any{"m": "shell:" + name, "at": b.at}))
}

// pause 断开，等收完摊。
func (b *branch) pause() {
	b.press("pause")
	b.there().bridge.Wait()
	testkit.Eventually(b.t, "断开", func() bool { return !b.there().connected() })
}

func (b *branch) trustFar(dirs ...string) {
	projects := map[string]any{}
	for _, dir := range dirs {
		projects[filepath.Join(b.far.Home, dir)] = map[string]any{"hasTrustDialogAccepted": true}
	}
	testkit.WriteFile(b.t, b.far.Home+"/.claude.json", string(mustJSON(map[string]any{"projects": projects})))
}

// reboot 结束那头的常驻进程，像服务器重启。
func (b *branch) reboot() {
	if pid := b.keeper(); pid != 0 {
		if p, err := os.FindProcess(pid); err == nil { // Windows 上编得过
			_ = p.Signal(syscall.SIGTERM)
		}
		testkit.Eventually(b.t, "常驻进程退出", func() bool { return b.keeper() == 0 })
	}
}

// keeper 是那头常驻进程的进程号，没有就是 0。
func (b *branch) keeper() int {
	files, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	for _, f := range files {
		if raw, _ := os.ReadFile(f); strings.Contains(string(raw), "\x00--serve="+testkit.ReadFile(b.home+"/keep")+"\x00") {
			pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(f)))
			return pid
		}
	}
	return 0
}

func (b *branch) leave() {
	for _, m := range b.hub.fleet.List() {
		m.Close()
		m.bridge.Wait()
	}
}

// restart 退出 Deck 再打开。
func (b *branch) restart() {
	b.leave()
	b.office.open()
	b.wire()
	b.hub.Restore()
}

func (b *branch) worker(id int) *Session {
	for _, s := range b.there().sessions.List() {
		if s.Sid == b.task(id).Sid {
			return &s
		}
	}
	return nil
}

func (b *branch) wants(id int, subtype string) Alert {
	b.t.Helper()
	var a *Alert
	testkit.Eventually(b.t, "服务器上的卡片 "+subtype, func() bool {
		s := b.worker(id)
		if s == nil || s.Alert == nil || !s.Card || s.Alert.Subtype != subtype || !b.there().online() {
			return false
		}
		a = s.Alert
		return true
	})
	return *a
}

func (b *branch) tap(id int, action, text string) {
	b.hub.FromDock(mustJSON(map[string]any{"m": "dock:answer", "sid": b.there().slot.out(b.task(id).Sid), "action": action, "text": text}))
}

// heard 是一个工人收到了几次 text。从那头的终端里看，不受断线影响。
func (b *branch) heard(id int, text string) int {
	b.t.Helper()
	return strings.Count(b.drawn(b.task(id).Sid), "● "+text)
}

// drawn 是那头一个终端里出过的全部内容。
func (b *branch) drawn(sid int) string {
	b.t.Helper()
	var got struct{ D string }
	if err := b.there().bridge.Call("attach", map[string]any{"sid": sid, "at": 0}, &got); err != nil {
		b.t.Fatal(err)
	}
	return got.D
}

var farDir = regexp.MustCompile(`@(--dir )(\S+)`)

// says 里 @ 是「在甲上」。~ 要加引号，不然展开成本机的。
func (b *branch) says(line string) {
	b.office.says(strings.ReplaceAll(farDir.ReplaceAllString(line, "@$1'$2'"), "@", "--at 甲 "))
}

// hand 直接派一件，不先问那头仓库在哪：那头不回话的时候用。
func (b *branch) hand(repo, text string) {
	proj := b.far.Home + "/proj"
	b.hub.tasks.Add(Task{At: b.at, Where: "甲", Ws: proj, Dir: proj + "/" + repo, Root: proj + "/" + repo}, text)
}

// sentTo 等那头的 claude 真的收到了 text：假的 claude 会把对话记下来。
func (b *branch) sentTo(text string) {
	b.t.Helper()
	testkit.Eventually(b.t, "那头收到 "+text, func() bool {
		raw, _ := os.ReadFile(b.far.Home + "/heard")
		return strings.Contains(string(raw), text)
	})
}

// child 是工人的进程号。
func (b *branch) child(id int) int {
	keeper := b.keeper()
	dirs, _ := filepath.Glob("/proc/[0-9]*/environ")
	for _, f := range dirs {
		var pid, parent int
		_, _ = fmt.Sscanf(f, "/proc/%d/", &pid)
		stat, _ := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		_, _ = fmt.Sscanf(string(stat[bytes.LastIndexByte(stat, ')')+1:]), " %1s %d", new(string), &parent)
		if raw, _ := os.ReadFile(f); parent == keeper && strings.Contains(string(raw), fmt.Sprintf("DECK_SESSION=%d\x00", b.task(id).Sid)) {
			return pid
		}
	}
	b.t.Fatal("找不到工人的进程")
	return 0
}

// openServer 开一台测试服务器，返回连它要填的。
func openServer(t *testing.T, s *sshtest.Server) server.Server {
	t.Helper()
	port, key := testkit.Listen(t, s)
	return server.Server{Host: "127.0.0.1", Port: port, User: "me", HostKey: key}
}
