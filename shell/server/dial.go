package server

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	dialWait  = 10 * time.Second // 等服务器接起来
	greetWait = 15 * time.Second // 接起来以后，核对身份和登录
	pingEvery = 3 * time.Second
	pingWait  = 7 * time.Second // 这么久什么都没收到，就当断了
)

// HostKeyError 是服务器的公钥还没认过，或者和认过的不一样。
type HostKeyError struct {
	Key     ssh.PublicKey
	Changed bool
}

func (e *HostKeyError) Error() string {
	if e.Changed {
		return "服务器的指纹和上次不一样，先不连。要是重装过系统，在左下角编辑这台服务器，重新确认一次"
	}
	return "服务器的指纹还没确认过。在左下角编辑这台服务器，确认一次"
}

// line 是记下来的写法。
func (e *HostKeyError) Line() string { return KeyLine(e.Key) }

func KeyLine(k ssh.PublicKey) string { return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k))) }

// dialServer 连上 s 并登录。secret 是密码，或者密钥的口令。greeted 在认过服务器、要登录时叫一下。
func dialServer(ctx context.Context, s Server, secret string, greeted func()) (*ssh.Client, error) {
	var tried bool // 服务器让不让用这种方式登录
	auth, err := authFor(s, secret, &tried)
	if err != nil {
		return nil, err
	}
	raw, err := (&net.Dialer{Timeout: dialWait}).DialContext(ctx, "tcp", s.Address())
	if err != nil {
		return nil, whyNoAnswer(ctx, err)
	}
	conn := &aliveConn{Conn: raw}
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	_ = conn.SetDeadline(time.Now().Add(greetWait))

	var stranger *HostKeyError
	config := &ssh.ClientConfig{User: s.User, Auth: auth, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
		if KeyLine(key) != s.HostKey {
			stranger = &HostKeyError{key, s.HostKey != ""}
			return stranger
		}
		greeted()
		return nil
	}}
	if known, _, _, _, err := ssh.ParseAuthorizedKey([]byte(s.HostKey)); err == nil {
		config.HostKeyAlgorithms = algorithmsFor(known.Type()) // 一台服务器有好几把，要它拿认过的那把出来
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, s.Address(), config)
	if err != nil {
		_ = conn.Close()
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case stranger != nil:
			return nil, stranger
		case strings.Contains(err.Error(), "unable to authenticate"):
			return nil, whyNoLogin(s, tried)
		case strings.Contains(err.Error(), "no common algorithm for host key"):
			return nil, errors.New("服务器的指纹和上次不一样，先不连。要是重装过系统，在左下角编辑这台服务器，重新确认一次")
		}
		return nil, errors.New("刚连上就被断开了，可能是连得太频繁，或者那个端口上不是 SSH")
	}
	_ = conn.SetDeadline(time.Time{})
	client := ssh.NewClient(c, chans, reqs)
	go conn.watch(client)
	return client, nil
}

func authFor(s Server, secret string, tried *bool) ([]ssh.AuthMethod, error) {
	if s.Key != "" {
		key, err := readKey(s.Key, secret)
		if err != nil {
			return nil, err
		}
		return []ssh.AuthMethod{ssh.PublicKeysCallback(func() ([]ssh.Signer, error) { *tried = true; return []ssh.Signer{key}, nil })}, nil
	}
	if secret == "" {
		return nil, errors.New("登录不了：没有存着密码。在左下角编辑这台服务器，重新填一次")
	}
	return []ssh.AuthMethod{
		ssh.PasswordCallback(func() (string, error) { *tried = true; return secret, nil }),
		// 有的服务器只肯一问一答，问的还是密码
		ssh.KeyboardInteractive(func(_, _ string, questions []string, _ []bool) ([]string, error) {
			answers := make([]string, len(questions))
			for i := range answers {
				*tried, answers[i] = true, secret
			}
			return answers, nil
		}),
	}, nil
}

func algorithmsFor(kind string) []string {
	if kind == ssh.KeyAlgoRSA {
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	}
	return []string{kind}
}

func whyNoLogin(s Server, tried bool) error {
	switch {
	case s.Key != "" && !tried:
		return errors.New("登录不了：这台服务器不让用密钥登录，换成密码试试")
	case s.Key != "":
		return errors.New("登录不了：服务器不认这把密钥。看看用户名对不对，公钥加进那边的 ~/.ssh/authorized_keys 没有")
	case !tried:
		return errors.New("登录不了：这台服务器不让用密码登录，换成密钥")
	}
	return errors.New("登录不了：用户名或密码不对")
}

func whyNoAnswer(ctx context.Context, err error) error {
	var dns *net.DNSError
	var timeout net.Error
	var code syscall.Errno
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.As(err, &dns):
		return errors.New("找不到这个地址，看看写对没有，或者网络通不通")
	case errors.As(err, &code) && (code == syscall.ECONNREFUSED || code == 10061): // 后一个是 Windows 的
		return errors.New("那边拒绝了连接，看看端口对不对，sshd 开着没有")
	case errors.As(err, &timeout) && timeout.Timeout():
		return errors.New("等了 10 秒没有回应，看看地址、端口和防火墙")
	}
	return err
}

// aliveConn 记着最近一次收到东西是什么时候。
type aliveConn struct {
	net.Conn
	heard atomic.Int64
}

func (c *aliveConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		c.heard.Store(time.Now().UnixNano())
	}
	return n, err
}

// watch 隔一会儿问一声，那头不应了就断开，不等系统自己发现（要好几分钟）。
// 正在传大文件时回应会排在后面，所以收到什么都算它还在。
func (c *aliveConn) watch(client *ssh.Client) {
	gone := make(chan struct{})
	go func() { _ = client.Wait(); close(gone) }()
	c.heard.Store(time.Now().UnixNano())
	for {
		select {
		case <-gone:
			return
		case <-time.After(pingEvery):
		}
		go func() { _, _, _ = client.SendRequest("keepalive@openssh.com", true, nil) }()
		if time.Since(time.Unix(0, c.heard.Load())) > pingWait { // 电脑睡过一觉也算，醒来马上重连
			_ = client.Close()
			return
		}
	}
}
