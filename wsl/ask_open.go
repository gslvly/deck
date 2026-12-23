package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net"
	"time"
)

const kindOpen = "open"

var errNoKeeper = errors.New("没有常驻的 deck")

type openReply struct {
	Error string `json:"e,omitempty"`
}

// askToOpen 请常驻进程让连着的 Deck 打开 dir；没有常驻进程时返回 errNoKeeper。
func askToOpen(sock, dir string) error {
	conn, err := net.DialTimeout("unix", sock, hookSocketTimeout)
	if err != nil {
		return errNoKeeper
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(writeTimeout + time.Second)) // 那头写不动时，最多等到它放弃
	if err := json.NewEncoder(conn).Encode(hookPacket{Kind: kindOpen, Path: dir}); err != nil {
		return err
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return errors.New("deck 没有回应")
	}
	var r openReply
	if err := json.Unmarshal(line, &r); err != nil {
		return err
	}
	if r.Error != "" {
		return errors.New(r.Error)
	}
	return nil
}

func replyOpen(w io.Writer, err error) {
	var r openReply
	if err != nil {
		r.Error = err.Error()
	}
	_ = json.NewEncoder(w).Encode(r)
}
