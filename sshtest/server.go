// Package sshtest 是测试用的 SSH 服务器：命令交给本机的 sh，家目录换成临时的，碰不到用户自己的东西。
package sshtest

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/crypto/ssh"
)

type Server struct {
	User, Password string        // Password 是空的就不让用密码
	Key            ssh.PublicKey // 认哪把密钥，空的就不让用密钥
	Asks           bool          // 密码要一问一答地给
	Home           string
	HostKey        ssh.Signer
	Logins         atomic.Int32
	Open           atomic.Int32 // 现在有几条登录着的连接

	listener net.Listener
	mu       sync.Mutex
	conns    []net.Conn
	frozen   atomic.Bool
}

func NewKey() ssh.Signer {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	s, err := ssh.NewSignerFromKey(key)
	if err != nil {
		panic(err)
	}
	return s
}

// Listen 开始接客，返回端口。
func (s *Server) Listen(address string) (int, error) {
	l, err := net.Listen("tcp", address)
	if err != nil {
		return 0, err
	}
	s.listener = l
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.conns = append(s.conns, c)
			s.mu.Unlock()
			go s.serve(&stiff{c, &s.frozen})
		}
	}()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// Cut 断开所有连接，还可以再连。
func (s *Server) Cut() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.conns {
		_ = c.Close()
	}
	s.conns = nil
}

// Freeze 让它不再回话，连接却不断，像网络卡死了一样。
func (s *Server) Freeze(on bool) { s.frozen.Store(on) }

func (s *Server) Close() { _ = s.listener.Close(); s.Cut() }

// stiff 冻住以后收发的东西都丢掉。
type stiff struct {
	net.Conn
	frozen *atomic.Bool
}

func (c *stiff) Write(p []byte) (int, error) {
	if c.frozen.Load() {
		return len(p), nil
	}
	return c.Conn.Write(p)
}

func (s *Server) config() *ssh.ServerConfig {
	c := &ssh.ServerConfig{}
	c.AddHostKey(s.HostKey)
	check := func(m ssh.ConnMetadata, ok bool) (*ssh.Permissions, error) {
		if ok && m.User() == s.User {
			return nil, nil
		}
		return nil, errors.New("不认识")
	}
	if s.Key != nil {
		c.PublicKeyCallback = func(m ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
			return check(m, string(k.Marshal()) == string(s.Key.Marshal()))
		}
	}
	switch {
	case s.Password == "":
	case s.Asks:
		c.KeyboardInteractiveCallback = func(m ssh.ConnMetadata, ask ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			a, err := ask("", "", []string{"Password: "}, []bool{false})
			return check(m, err == nil && len(a) == 1 && a[0] == s.Password)
		}
	default:
		c.PasswordCallback = func(m ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) { return check(m, string(p) == s.Password) }
	}
	return c
}

func (s *Server) serve(c net.Conn) {
	defer c.Close()
	conn, chans, reqs, err := ssh.NewServerConn(c, s.config())
	if err != nil {
		return
	}
	defer conn.Close()
	s.Logins.Add(1)
	s.Open.Add(1)
	defer s.Open.Add(-1)
	go ssh.DiscardRequests(reqs)
	for n := range chans {
		if n.ChannelType() != "session" {
			_ = n.Reject(ssh.UnknownChannelType, "")
			continue
		}
		if ch, reqs, err := n.Accept(); err == nil {
			go s.session(ch, reqs)
		}
	}
}

func (s *Server) session(ch ssh.Channel, reqs <-chan *ssh.Request) {
	defer ch.Close()
	for r := range reqs {
		var command struct{ Line string }
		if r.Type != "exec" || ssh.Unmarshal(r.Payload, &command) != nil {
			_ = r.Reply(false, nil)
			continue
		}
		_ = r.Reply(true, nil)
		go ssh.DiscardRequests(reqs)
		_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{s.run(ch, command.Line)}))
		return
	}
}

func (s *Server) run(ch ssh.Channel, line string) uint32 {
	cmd := exec.Command("/bin/sh", "-c", line)
	for _, kv := range os.Environ() { // 跑测试的可能就是 claude，它的变量不能带到“服务器”上
		if !strings.HasPrefix(kv, "CLAUDE") && !strings.HasPrefix(kv, "ANTHROPIC") && !strings.HasPrefix(kv, "DECK_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "HOME="+s.Home, "SHELL=/bin/sh")
	cmd.Dir = s.Home
	cmd.Stdout, cmd.Stderr = ch, ch.Stderr()
	in, err := cmd.StdinPipe()
	if err != nil || cmd.Start() != nil {
		return 127
	}
	go func() { _, _ = io.Copy(in, ch); _ = in.Close() }()
	_ = cmd.Wait()
	return uint32(cmd.ProcessState.ExitCode())
}
