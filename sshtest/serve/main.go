//go:build unix

// serve 给真窗口自测开一台冒充的服务器：serve 家目录 密码，打印端口。收到 USR1 就断开所有连接。
package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"deckweb/sshtest"
)

func main() {
	s := &sshtest.Server{User: "me", Password: os.Args[2], Home: os.Args[1], HostKey: sshtest.NewKey()}
	_ = os.Setenv("SSHTEST_PID", strconv.Itoa(os.Getpid()))
	port, err := s.Listen("127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(port)
	cut := make(chan os.Signal, 1)
	signal.Notify(cut, syscall.SIGUSR1)
	for range cut {
		s.Cut()
	}
}
