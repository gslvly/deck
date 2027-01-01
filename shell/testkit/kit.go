// Package testkit 是几个包的单测共用的小工具。
package testkit

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"deckweb/shell/proc"
	"deckweb/sshtest"

	"golang.org/x/crypto/ssh"
)

// Here 冒充服务器：要在那头运行的交给本机的 shell，家目录换成它。
type Here string

func (h Here) Command(line string) *exec.Cmd {
	c := exec.Command("/bin/sh", "-c", line)
	c.Env = append(os.Environ(), "HOME="+string(h), "SHELL=/bin/sh")
	return c
}

func (h Here) Start(script string, said io.Writer) (*proc.Proc, error) {
	return proc.StartCmd(h.Command(proc.InShell(script)), said)
}

// Broken 是连上就断。
type Broken struct{}

func (Broken) Start(_ string, said io.Writer) (*proc.Proc, error) {
	return proc.StartCmd(exec.Command("sh", "-c", "echo 断了 >&2; exit 255"), said)
}

// Eventually 等 ok 成立，最多 5 秒。
func Eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("等不到：" + what)
		}
	}
}

func WriteFile(t *testing.T, name, text string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func ReadFile(name string) string {
	b, _ := os.ReadFile(name)
	return string(b)
}

// NewKeyFile 写一把私钥，passphrase 不空就加上口令。
func NewKeyFile(t *testing.T, passphrase string) (string, ssh.PublicKey) {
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
	WriteFile(t, file, string(pem.EncodeToMemory(block)))
	public, _ := ssh.NewPublicKey(pub)
	return file, public
}

// Listen 开一台测试服务器，返回端口和它的公钥。
func Listen(t *testing.T, s *sshtest.Server) (port int, hostKey string) {
	t.Helper()
	s.User, s.Home, s.HostKey = "me", t.TempDir(), sshtest.NewKey()
	port, err := s.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return port, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(s.HostKey.PublicKey())))
}
