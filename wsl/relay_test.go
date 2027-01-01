package main

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// relayed 是真的起一个 `deck bridge --keep` 进程，常驻进程由它自己起。
type relayed struct {
	in    io.WriteCloser
	out   *bufio.Reader
	cmd   *exec.Cmd
	line  string // 它说的第一行
	ready struct {
		PID      int
		Run      string
		Build    string
		Sessions []keptSession
	}
}

func relay(dir, home string) (*relayed, error) { return relayAs("", dir, home) }

// relayAs 冒充第 build 份 deck 来连。
func relayAs(build, dir, home string, flags ...string) (*relayed, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	r := &relayed{cmd: exec.Command(exe, append([]string{"bridge", "--keep=" + dir}, flags...)...)}
	r.cmd.Env = append(os.Environ(), "HOME="+home, "DECK_TEST_BUILD="+build)
	r.in, _ = r.cmd.StdinPipe()
	out, _ := r.cmd.StdoutPipe()
	r.out = bufio.NewReader(out)
	if err := r.cmd.Start(); err != nil {
		return nil, err
	}
	if r.line, err = r.out.ReadString('\n'); err == nil && strings.Contains(r.line, `"t":"ready"`) {
		err = json.Unmarshal([]byte(strings.TrimPrefix(r.line, frameMark)), &r.ready)
	}
	return r, err
}

func (r *relayed) leave() { _ = r.in.Close(); _ = r.cmd.Wait() }

func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

func TestRelayReconnects(t *testing.T) {
	dir, home := filepath.Join(shortDir(t), "k"), t.TempDir()
	_ = os.WriteFile(filepath.Join(home, ".zshrc"), nil, 0o600) // 没有它 zsh 会先开新用户向导，那时关不掉
	a, err := relay(dir, home)
	if err != nil {
		t.Fatal(err)
	}
	pid := a.ready.PID
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGTERM) })
	_, _ = io.WriteString(a.in, `{"id":1,"m":"spawn","ws":"/w","cwd":"~"}`+"\n")
	for line := ""; !strings.Contains(line, `"id":1`); {
		if line, err = a.out.ReadString('\n'); err != nil {
			t.Fatal(err)
		}
	}
	_ = a.cmd.Process.Kill() // 像网络断了那样，突然没了
	_ = a.cmd.Wait()

	b, err := relay(dir, home)
	if err != nil || b.ready.Run != a.ready.Run || len(b.ready.Sessions) != 1 {
		t.Fatalf("应该还是原来那个：%+v %v", b.ready, err)
	}
	// 别处连上来，这边说一声再断开
	c, err := relay(dir, home)
	if err != nil {
		t.Fatal(err)
	}
	if rest, _ := io.ReadAll(b.out); !strings.Contains(string(rest), `{"t":"taken"}`) {
		t.Errorf("没说为什么断开：%q", rest)
	}
	_ = b.cmd.Wait()
	_, _ = io.WriteString(c.in, `{"id":1,"m":"kill","sid":1}`+"\n")
	for line := ""; !strings.Contains(line, `"t":"exit"`); {
		if line, err = c.out.ReadString('\n'); err != nil {
			t.Fatal(err)
		}
	}
	c.leave()
	settle(t, "常驻进程退出", func() bool { return !alive(pid) })
	if _, err := os.Stat(filepath.Join(dir, keepSock)); !os.IsNotExist(err) {
		t.Error("socket 没删掉")
	}
}

// 同时起很多个，常驻进程只能有一个；它们互相顶掉，所以收到的编号要一样
func TestRelaysShareOneKeeper(t *testing.T) {
	dir, home := filepath.Join(shortDir(t), "k"), t.TempDir()
	keep, err := relay(dir, home)
	if err != nil {
		t.Fatal(err)
	}
	pid := keep.ready.PID
	keep.leave()
	settle(t, "空着就退出", func() bool { return !alive(pid) })

	var wg sync.WaitGroup
	got := make([]*relayed, 6)
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := relay(dir, home)
			if err != nil {
				t.Error(err)
			}
			got[i] = r
		}()
	}
	wg.Wait()
	runs := map[string]bool{}
	for _, r := range got {
		if r == nil {
			t.FailNow()
		}
		runs[r.ready.Run] = true
	}
	if len(runs) != 1 {
		t.Errorf("起了 %d 个常驻进程", len(runs))
	}
	for _, r := range got {
		r.leave()
	}
	settle(t, "都走了就退出", func() bool { return !alive(got[0].ready.PID) })
}

func TestKeepDirMustBePrivate(t *testing.T) {
	base := shortDir(t)
	at := func(n string) string { return filepath.Join(base, n) }
	if err := makeKeepDir(at("新的")); err != nil {
		t.Error(err)
	}
	if err := makeKeepDir(at("新的")); err != nil {
		t.Error("自己建的，下次还能用：", err)
	}
	_ = os.Mkdir(at("open"), 0o700)
	_ = os.Chmod(at("open"), 0o755)
	_ = os.Symlink(at("新的"), at("link"))
	_ = os.WriteFile(at("file"), nil, 0o600)
	for _, n := range []string{"open", "link", "file"} {
		if makeKeepDir(at(n)) == nil {
			t.Errorf("%s 不该能用", n)
		}
	}
	if os.Getuid() != 0 && makeKeepDir("/usr") == nil {
		t.Error("别人的文件夹不该能用")
	}
}

// 常驻进程正好在退出：连上了却什么都没说就断开，要再试
func TestJoinRetriesWhenKeeperIsLeaving(t *testing.T) {
	dir := shortDir(t)
	starts := 0
	start := func(ln *os.File) error {
		starts++
		says := ""
		if starts == 2 {
			says = "hi\n"
		}
		l, err := net.FileListener(ln)
		if err != nil {
			return err
		}
		go func() {
			defer l.Close()
			if c, err := l.Accept(); err == nil {
				_, _ = io.WriteString(c, says)
				_ = l.Close()
				_ = c.Close()
			}
		}()
		return nil
	}
	conn, err := joinKeeper(dir, start)
	if err != nil || string(conn.hello) != "hi\n" || starts != 2 {
		t.Fatalf("%+v %d %v", conn, starts, err)
	}
	_ = conn.Close()
	time.Sleep(10 * time.Millisecond)
}
