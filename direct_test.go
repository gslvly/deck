package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"deckweb/sshtest"

	"golang.org/x/crypto/ssh"
)

// startServer 开一台测试服务器，返回连它要填的。
func startServer(t *testing.T, s *sshtest.Server) Server {
	t.Helper()
	s.User, s.Home, s.HostKey = "me", t.TempDir(), sshtest.NewKey()
	port, err := s.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return Server{Host: "127.0.0.1", Port: port, User: "me", HostKey: keyLine(s.HostKey.PublicKey())}
}

// newKeyFile 写一把私钥，passphrase 不空就加上口令。
func newKeyFile(t *testing.T, passphrase string) (string, ssh.PublicKey) {
	t.Helper()
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	block, err := ssh.MarshalPrivateKey(key, "")
	if passphrase != "" {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(key, "", []byte(passphrase))
	}
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "id")
	writeFile(t, file, string(pem.EncodeToMemory(block)))
	public, _ := ssh.NewPublicKey(pub)
	return file, public
}

func direct(s Server, secret string) *Direct {
	return &Direct{find: func() (Server, string, error) { return s, secret, nil }, idle: time.Minute}
}

func TestDirectLogin(t *testing.T) {
	open, pub := newKeyFile(t, "")
	locked, lockedPub := newKeyFile(t, "口令")
	other, _ := newKeyFile(t, "")
	putty := filepath.Join(t.TempDir(), "a.ppk")
	writeFile(t, putty, "PuTTY-User-Key-File-3: ssh-ed25519\n")
	for _, c := range []struct {
		name        string
		server      *sshtest.Server
		key, secret string
		want        string // 说明里要有的，空的是该连上
	}{
		{"密码", &sshtest.Server{Password: "对"}, "", "对", ""},
		{"一问一答", &sshtest.Server{Password: "对", Asks: true}, "", "对", ""},
		{"密码不对", &sshtest.Server{Password: "对"}, "", "错", "登录不了：用户名或密码不对"},
		{"不让用密码", &sshtest.Server{Key: pub}, "", "对", "不让用密码登录，换成密钥"},
		{"没存密码", &sshtest.Server{Password: "对"}, "", "", "没有存着密码"},
		{"密钥", &sshtest.Server{Key: pub}, open, "", ""},
		{"密钥不对", &sshtest.Server{Key: pub}, other, "", "不认这把密钥"},
		{"不让用密钥", &sshtest.Server{Password: "对"}, open, "", "不让用密钥登录"},
		{"有口令没给", &sshtest.Server{Key: lockedPub}, locked, "", "有口令"},
		{"口令不对", &sshtest.Server{Key: lockedPub}, locked, "错", "口令不对"},
		{"有口令", &sshtest.Server{Key: lockedPub}, locked, "口令", ""},
		{"PuTTY 的", &sshtest.Server{Key: pub}, putty, "", "PuTTYgen"},
		{"密钥没了", &sshtest.Server{Key: pub}, "/没有", "", "读不了密钥"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := startServer(t, c.server)
			s.Key = c.key
			d := direct(s, c.secret)
			defer d.Close()
			out, err := output(d, `cat; echo "$HOME"`, strings.NewReader("喂 "))
			if c.want == "" {
				if err != nil || out != "喂 "+c.server.Home+"\n" {
					t.Fatal(out, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatal(err)
			}
			if !hopeless(err.Error()) {
				t.Fatal("再试也没用，不该自动重连", err)
			}
		})
	}
}

func TestDirectHostKey(t *testing.T) {
	far := &sshtest.Server{Password: "对"}
	s := startServer(t, far)
	known := s.HostKey
	for _, saved := range []string{"", keyLine(sshtest.NewKey().PublicKey())} {
		s.HostKey = saved
		_, err := dialServer(context.Background(), s, "对", func() { t.Fatal("没认过的服务器，不能把密码给它") })
		var stranger *hostKeyError
		if !errors.As(err, &stranger) || stranger.changed != (saved != "") || stranger.line() != known {
			t.Fatal(err)
		}
		if !hopeless(err.Error()) {
			t.Fatal("要用户确认，不该自动重连")
		}
	}
	if far.Logins.Load() != 0 {
		t.Fatal("登录了")
	}
}

func TestDirectNoAnswer(t *testing.T) {
	far := &sshtest.Server{Password: "对"}
	s := startServer(t, far)
	far.Close()
	_, err := output(direct(s, "对"), "true", nil)
	if err == nil || !strings.Contains(err.Error(), "拒绝了连接") || hopeless(err.Error()) {
		t.Fatal("没开着的，过一会儿可以再试", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := dialServer(ctx, s, "对", func() {}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// 几个程序共用一条连接；断了以后再用会自己重连；出错码和它说的话都拿得到。
func TestDirectShares(t *testing.T) {
	far := &sshtest.Server{Password: "对"}
	d := direct(startServer(t, far), "对")
	defer d.Close()
	for range 3 {
		if out, err := output(d, "echo 好", nil); out != "好\n" || err != nil {
			t.Fatal(out, err)
		}
	}
	if n := far.Logins.Load(); n != 1 {
		t.Fatal("该只登录一次", n)
	}
	if _, err := output(d, "echo 坏了 >&2; exit 3", nil); err == nil || err.Error() != "坏了" {
		t.Fatal(err)
	}
	far.Cut()
	if out, err := output(d, "echo 好", nil); out != "好\n" || err != nil {
		t.Fatal("断了该重新连", out, err)
	}
	big := bytes.Repeat([]byte("0123456789abcde\n"), 200000)
	if out, err := output(d, "cat", bytes.NewReader(big)); out != string(big) || err != nil {
		t.Fatal(len(out), err)
	}
	p, err := d.Start("cat /dev/zero", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(p.Out, make([]byte, 1<<20)); err != nil {
		t.Fatal(err)
	}
	p.Kill()
	ended := make(chan error, 1)
	go func() { ended <- p.Wait() }()
	select {
	case <-ended:
	case <-time.After(3 * time.Second):
		t.Fatal("停不下来")
	}
	d.idle = 50 * time.Millisecond
	_, _ = output(d, "true", nil)
	eventually(t, "没人用就断开", func() bool { d.mu.Lock(); defer d.mu.Unlock(); return d.conn == nil })
}

// 网络卡死时，系统要好几分钟才报错，这里要自己发现。
func TestDirectNoticesSilence(t *testing.T) {
	t.Parallel()
	far := &sshtest.Server{Password: "对"}
	d := direct(startServer(t, far), "对")
	p, err := d.Start("cat", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = p.In.Write([]byte("在\n"))
	if _, err := io.ReadFull(p.Out, make([]byte, 4)); err != nil {
		t.Fatal(err)
	}
	far.Freeze(true)
	began := time.Now()
	if err := p.Wait(); err == nil {
		t.Fatal("该报断了")
	}
	if took := time.Since(began); took > 11*time.Second {
		t.Fatal("发现得太慢", took)
	} else {
		t.Log("发现断线用了", took)
	}
}

func TestDirectCourier(t *testing.T) {
	far := &sshtest.Server{Password: "对"}
	d := direct(startServer(t, far), "对")
	defer d.Close()
	stage, from := t.TempDir(), t.TempDir()
	c := &Courier{remote: d, stage: func() (string, error) { return stage, nil }, dir: filepath.Join(t.TempDir(), "下载")}
	name := filepath.Join(from, "it's 中.bin")
	big := bytes.Repeat([]byte("数据"), 500000)
	writeFile(t, name, string(big))
	there, err := c.Upload(context.Background(), []string{name}, nil)
	if err != nil || readFile(there[0]) != string(big) {
		t.Fatal(there, err)
	}
	back, err := c.Fetch(context.Background(), there[0])
	if err != nil || readFile(back) != string(big) {
		t.Fatal(back, err)
	}
	if n := far.Logins.Load(); n != 1 {
		t.Fatal("传几次都该用一条连接", n)
	}
}

func TestFindKeys(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "home/我/.ssh")
	_ = os.MkdirAll(filepath.Join(dir, "sub"), 0o700)
	key, _ := newKeyFile(t, "")
	writeFile(t, filepath.Join(dir, "随便起的名"), readFile(key))
	writeFile(t, filepath.Join(dir, "id.pub"), "ssh-ed25519 AAAA")
	writeFile(t, filepath.Join(dir, "cert.pem"), "-----BEGIN CERTIFICATE-----\n")
	writeFile(t, filepath.Join(dir, "known_hosts"), "h ssh-rsa AAAA")
	got := findKeys(wslKeyDirs(root))
	if len(got) != 1 || got[0].Name != "随便起的名" || got[0].From != "WSL" {
		t.Fatal(got)
	}
	if got := findKeys(nil); got == nil {
		t.Fatal("页面要的是空列表，不是 null")
	}
}
