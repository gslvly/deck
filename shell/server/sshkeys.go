package server

import (
	"bytes"
	"crypto/x509"
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/crypto/ssh"
)

// ErrPassphrase 是密钥有口令，还没给。
var ErrPassphrase = errors.New("登录不了：这把密钥有口令")

// KeyDir 是可能有密钥的文件夹，From 说它在哪边。
type KeyDir struct{ Path, From string }

// WSLKeyDirs 列出 WSL 里每个用户的 .ssh，root 是那个发行版在这台电脑上的位置。
func WSLKeyDirs(root string) []KeyDir {
	dirs := []KeyDir{{filepath.Join(root, "root", ".ssh"), "WSL"}}
	users, _ := os.ReadDir(filepath.Join(root, "home"))
	for _, u := range users {
		dirs = append(dirs, KeyDir{filepath.Join(root, "home", u.Name(), ".ssh"), "WSL"})
	}
	return dirs
}

// KeyFile 是找到的一把私钥。
type KeyFile struct {
	Path string `json:"path"`
	Name string `json:"name"`
	From string `json:"from"`
}

// FindKeys 列出这些文件夹里的私钥，按文件内容认，不看名字。
func FindKeys(dirs []KeyDir) []KeyFile {
	keys := []KeyFile{}
	for _, d := range dirs {
		files, _ := os.ReadDir(d.Path)
		for _, f := range files {
			st, err := f.Info()
			if err != nil || st.IsDir() || st.Size() > 64<<10 {
				continue
			}
			p := filepath.Join(d.Path, f.Name())
			if raw, err := os.ReadFile(p); err == nil && isPrivateKey(raw) {
				keys = append(keys, KeyFile{p, f.Name(), d.From})
			}
		}
	}
	return keys
}

func isPrivateKey(raw []byte) bool {
	raw = bytes.TrimSpace(raw)
	line, _, _ := bytes.Cut(raw, []byte("\n"))
	return bytes.HasPrefix(line, []byte("-----BEGIN ")) && bytes.Contains(line, []byte("PRIVATE KEY-----"))
}

// readKey 读一把私钥。passphrase 是它的口令，没有口令的不看。
func readKey(file, passphrase string) (ssh.Signer, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, errors.New("读不了密钥 " + file + "，看看它还在不在")
	}
	switch {
	case bytes.HasPrefix(raw, []byte("PuTTY-User-Key-File")):
		return nil, errors.New("读不了密钥：这是 PuTTY 的格式，先用 PuTTYgen 导出成 OpenSSH 的")
	case bytes.HasPrefix(raw, []byte("ssh-")), bytes.HasPrefix(raw, []byte("ecdsa-")):
		return nil, errors.New("读不了密钥：这是公钥，要选旁边没有 .pub 的那个")
	}
	key, err := ssh.ParsePrivateKey(raw)
	var locked *ssh.PassphraseMissingError
	if errors.As(err, &locked) {
		if passphrase == "" {
			return nil, ErrPassphrase
		}
		key, err = ssh.ParsePrivateKeyWithPassphrase(raw, []byte(passphrase))
		if errors.Is(err, x509.IncorrectPasswordError) {
			return nil, errors.New("登录不了：密钥的口令不对")
		}
	}
	if err != nil {
		return nil, errors.New("读不了密钥：认不出 " + filepath.Base(file) + " 是什么格式")
	}
	return key, nil
}
