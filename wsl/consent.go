package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 开秘书和工人之前，先替 Claude 问用户信不信任那个文件夹。
//
// deck hire 在换成 claude 之前来问一声：它的环境和 claude 的一样，知道设置在哪。没信任过就让外壳弹卡片，
// 用户点了，外壳发 trust 过来，由这里记下。没有别的路：deck 没有能记信任的命令，deck hire 自己也不写。

const (
	kindConsent = "consent"
	askTrust    = "trust" // 提醒的 Subtype：信任卡片
)

// consent 是一个终端在等的那次决定。只问一次。
type consent struct {
	mu    sync.Mutex
	asked bool
	dir   string // 正在问哪个文件夹
	yes   chan struct{}
}

func (c *consent) begin() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	was := c.asked
	c.asked = true
	return !was
}

func (c *consent) wait(dir string) <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dir, c.yes = dir, make(chan struct{})
	return c.yes
}

// Pending 报告是不是还在等用户决定。
func (c *consent) Pending() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.yes != nil
}

// Grant 是用户点了信任。dir 是卡片上写的那个，对不上就不算。
func (c *consent) Grant(dir string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.yes == nil || c.dir != dir {
		return errors.New("它已经不在等了")
	}
	close(c.yes)
	c.yes = nil
	return nil
}

func (c *consent) end() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.yes = nil
}

type consentReply struct {
	Ask string `json:"ask,omitempty"` // 要等用户决定，先在终端里说这句
	Go  bool   `json:"go,omitempty"`
}

// serveConsent 处理 deck hire 的询问。只认这个终端里最早的那个进程，这时 claude 还没起来，没有别人能冒充。
func (b *Bridge) serveConsent(s *ptySession, pkt hookPacket) {
	if s.crew == nil || pkt.conn == nil || peerPID(pkt.conn) != s.pid || !s.crew.consent.begin() {
		return
	}
	answer := func(r consentReply) {
		_ = pkt.conn.SetWriteDeadline(time.Now().Add(hookSocketTimeout))
		_ = json.NewEncoder(pkt.conn).Encode(r)
	}
	defer answer(consentReply{Go: true}) // 不管怎样都放它走：没记上的话 claude 自己会问
	place, err := placeOf(s.initialCwd)
	if err != nil || place.key == realOr(b.cfg.Home) { // 整个家目录不替他信任
		return
	}
	if ok, err := isTrusted(pkt.Path, place); ok || err != nil {
		return
	}
	yes := s.crew.consent.wait(place.key)
	s.crew.Consent(true)
	say := "秘书要在这里派活，这个文件夹还没信任过。信任后，里面带的 hook 等可以直接运行代码"
	if s.crew.role == roleSecretary {
		say = "这是秘书自己待的文件夹，第一次用要你信任一下"
	}
	b.signal(s, signalEvent{Type: "signal", Sid: s.sid, Kind: "approval", Source: "deck", Subtype: askTrust,
		Message: say, Dir: place.key, Detail: head(append([]string{place.key}, place.carries()...), 0)})
	answer(consentReply{Ask: "还没信任过这个文件夹：" + place.key + "\r\n在屏幕右下角的卡片上选，选了信任就开始。"})
	_ = pkt.conn.SetReadDeadline(time.Time{})
	gone := make(chan struct{})
	go func(conn net.Conn) {
		defer close(gone)
		_, _ = io.Copy(io.Discard, conn)
	}(pkt.conn)
	select {
	case <-gone: // 终端关了
		s.crew.consent.end()
		return
	case <-yes:
	}
	if err := grantTrust(pkt.Path, place); err != nil {
		fmt.Fprintf(os.Stderr, "没记上信任：%v\n", err)
	}
	s.crew.Consent(false)
	b.resolve(s.sid)
}

func realOr(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}

// grant 是外壳说：用户在卡片上点了信任。
func (b *Bridge) grant(req Request) error {
	s := b.ptys.Get(req.Sid)
	if s == nil || s.crew == nil {
		return errCrewGone
	}
	return s.crew.consent.Grant(req.Path)
}

// seekConsent 是 deck hire 那头：问一声，等到能开始。问不成就直接开始，claude 自己会问。
func seekConsent(getenv func(string) string, out io.Writer) {
	sid, _ := strconv.Atoi(getenv("DECK_SESSION"))
	conn, err := dialSignal(getenv("DECK_SOCKET"), hookPacket{Kind: kindConsent, Sid: sid, Path: claudeFile(getenv)})
	if err != nil {
		return
	}
	defer conn.Close()
	for r := bufio.NewScanner(conn); r.Scan(); {
		var got consentReply
		if json.Unmarshal(r.Bytes(), &got) != nil || got.Go {
			return
		}
		fmt.Fprint(out, strings.TrimSpace(got.Ask)+"\r\n")
	}
}
