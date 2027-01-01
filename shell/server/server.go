// Package server 管怎么连服务器：记着哪几台、密码和密钥、自己连（Direct）或用系统的 ssh（SSH）。
package server

import (
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Server 是在 Deck 里添加的一台服务器。密码和密钥口令不在这里，在系统的凭据库里，见 Vault。
type Server struct {
	Name    string `json:"name,omitempty"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
	User    string `json:"user"`
	Key     string `json:"key,omitempty"`     // 密钥文件；空的就是用密码
	HostKey string `json:"hostKey,omitempty"` // 用户认过的主机公钥，写法和 authorized_keys 一样
	Look    int    `json:"look,omitempty"`    // 外观编号，见 Looks
}

func (s Server) Address() string { return net.JoinHostPort(s.Host, strconv.Itoa(s.Port)) }

// ID 认的是哪台机器的哪个用户，也是 --ssh 后面写的。
func (s Server) ID() string {
	return (&url.URL{Scheme: "ssh", User: url.User(s.User), Host: s.Address()}).String()
}

// Label 是给人看的名字。
func (s Server) Label() string {
	if s.Name != "" {
		return s.Name
	}
	return s.Host
}

// check 去掉多余的空格，补上默认端口，说出哪里没填对。
func (s Server) Check() (Server, error) {
	s.Name, s.Host, s.User = strings.TrimSpace(s.Name), strings.Trim(strings.TrimSpace(s.Host), "[]"), strings.TrimSpace(s.User)
	if s.Port == 0 {
		s.Port = 22
	}
	switch {
	case s.Host == "" || strings.ContainsAny(s.Host, " /@"):
		return s, errors.New("地址没填对，写 IP 或者域名")
	case s.Port < 0 || s.Port > 65535:
		return s, errors.New("端口要在 1 到 65535 之间")
	case s.User == "":
		return s, errors.New("还没填用户名")
	}
	return s, nil
}

// Servers 是添加过的服务器，存在一个文件里，每次现读。
type Servers struct {
	Path string
	mu   sync.Mutex
}

func (l *Servers) List() []Server {
	list, _ := l.read()
	return list
}

func (l *Servers) read() (list []Server, err error) {
	raw, err := os.ReadFile(l.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &list)
	}
	return list, err
}

func (l *Servers) Find(id string) (Server, bool) {
	for _, s := range l.List() {
		if s.ID() == id {
			return s, true
		}
	}
	return Server{}, false
}

// Save 存一台；old 是它改之前的 ID，留在原来的位置。
func (l *Servers) Save(s Server, old string) error {
	return l.Change(func(list []Server) []Server {
		at := slices.IndexFunc(list, func(x Server) bool { return x.ID() == old })
		if at < 0 {
			at = slices.IndexFunc(list, func(x Server) bool { return x.ID() == s.ID() })
		}
		if at < 0 {
			return append(list, s)
		}
		list[at] = s
		kept := 0
		return slices.DeleteFunc(list, func(x Server) bool { // 改成了和另一台一样的，只留一个
			if x.ID() == s.ID() {
				kept++
			}
			return x.ID() == s.ID() && kept > 1
		})
	})
}

func (l *Servers) Remove(id string) error {
	return l.Change(func(list []Server) []Server {
		return slices.DeleteFunc(list, func(x Server) bool { return x.ID() == id })
	})
}

// change 读出来改了再写回去。文件坏了就不写，免得把别的服务器弄丢。
func (l *Servers) Change(fn func([]Server) []Server) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	list, err := l.read()
	if err != nil {
		return errors.New("读不了 " + l.Path + "：" + err.Error())
	}
	raw, err := json.MarshalIndent(fn(list), "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(l.Path), 0o700); err != nil {
		return err
	}
	next := l.Path + ".new"
	if err := os.WriteFile(next, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(next, l.Path)
}
