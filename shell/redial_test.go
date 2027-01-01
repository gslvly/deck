package main

import (
	"testing"
	"time"
)

func TestRedial(t *testing.T) {
	dialed := make(chan struct{}, 9)
	r := &Redial{dial: func() { dialed <- struct{}{} }}
	for range 9 {
		r.Later()
	}
	if r.wait != redialMax {
		t.Fatal("最多等 30 秒", r.wait)
	}
	r.Reset()
	r.Later()
	if r.wait != time.Second {
		t.Fatal("连上后该从头算", r.wait)
	}
	select {
	case <-dialed:
	case <-time.After(3 * time.Second):
		t.Fatal("没有重连")
	}
}
