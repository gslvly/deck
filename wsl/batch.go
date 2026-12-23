package main

import (
	"bytes"
	"sync"
	"time"
)

const (
	batchInterval = 4 * time.Millisecond
	batchMaxBytes = 65536
)

// batch 把零碎的输出攒一小会儿再一起送走。
type batch struct {
	send func([]byte)

	sending sync.Mutex // 送的时候拿着，先后不会乱；送不动时也只攒到 batchMaxBytes，不会越积越多
	mu      sync.Mutex
	buf     bytes.Buffer
	timer   *time.Timer
}

func newBatch(send func([]byte)) *batch { return &batch{send: send} }

func (b *batch) Push(data []byte) {
	if len(data) == 0 {
		return
	}
	b.mu.Lock()
	b.buf.Write(data)
	full := b.buf.Len() > batchMaxBytes
	if !full && b.timer == nil {
		b.timer = time.AfterFunc(batchInterval, b.Flush)
	}
	b.mu.Unlock()
	if full {
		b.Flush()
	}
}

func (b *batch) Flush() {
	b.sending.Lock()
	defer b.sending.Unlock()
	b.mu.Lock()
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
	chunk := bytes.Clone(b.buf.Bytes())
	b.buf.Reset()
	b.mu.Unlock()
	if len(chunk) > 0 {
		b.send(chunk)
	}
}
