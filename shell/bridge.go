package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"strconv"
	"sync"
	"time"

	"deckweb/shell/proc"
)

const frameMark = 0x02

var errBridgeDown = errors.New("连接已断开")

// Bridge 是 `deck bridge` 的这一头。那头在哪都行（WSL、本机、SSH 连着的服务器），只要能用 stdin/stdout 说话：起程序、按行收发，断了可以再起一次。
type Bridge struct {
	launch proc.Launch
	onLine func([]byte)        // 事件，以及页面自己发的请求的回应
	onExit func(reason string) // reason 是它在 stderr 里说的，可能没有

	mu      sync.Mutex
	run     *bridgeRun
	closed  bool   // 这台断开了，不再起
	ready   []byte // 这次运行的 ready 事件，页面后连上时补发
	waiting map[string]func(json.RawMessage, error)
	nextID  int
}

// bridgeRun 是一次运行，进程退出时 done 关闭。
type bridgeRun struct {
	input chan []byte
	leave chan struct{} // 关闭：写完已经排着的就收摊
	left  bool          // leave 关过了
	done  chan struct{}
}

const leaveWait = 2 * time.Second // 收摊最多等这么久，网络卡死时不能一直挂着

func NewBridge(launch proc.Launch, onLine func([]byte), onExit func(reason string)) *Bridge {
	return &Bridge{launch: launch, onLine: onLine, onExit: onExit, waiting: map[string]func(json.RawMessage, error){}}
}

// Start 起程序；已经在运行时什么也不做。
func (b *Bridge) Start() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.run != nil || b.closed {
		return nil
	}
	said := &proc.Tail{}
	p, err := b.launch(said)
	if err != nil {
		return err
	}
	run := &bridgeRun{input: make(chan []byte, 1024), leave: make(chan struct{}), done: make(chan struct{})}
	b.run = run
	go run.write(p)
	go func() {
		readFrames(p.Out, b.handle)
		_ = p.Wait()
		b.ended(run, said.String())
	}()
	return nil
}

// Close 断开，以后也不再起。前面发的先送完：刚关掉的终端，那头要知道。
func (b *Bridge) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.hang()
	b.closed = true
}

// Hang 断开这一次，之后还能再起。返回是不是正跑着；是的话，收完摊照常调 onExit。
func (b *Bridge) Hang() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.hang()
}

func (b *Bridge) hang() bool {
	if b.run != nil && !b.run.left {
		b.run.left = true
		close(b.run.leave)
	}
	return b.run != nil
}

// Wait 等这次运行结束。
func (b *Bridge) Wait() {
	b.mu.Lock()
	run := b.run
	b.mu.Unlock()
	if run != nil {
		<-run.done
	}
}

// Send 发一行 JSON；没连上时丢掉。
func (b *Bridge) Send(line []byte) bool {
	b.mu.Lock()
	run := b.run
	b.mu.Unlock()
	if run == nil {
		return false
	}
	select {
	case run.input <- line:
		return true
	case <-run.done:
		return false
	}
}

// Request 发请求。done 在读取协程里调用，所以和之后的事件保持先后，里面不能等别的回应。
func (b *Bridge) Request(method string, args map[string]any, done func(json.RawMessage, error)) {
	b.mu.Lock()
	b.nextID++
	id := "s" + strconv.Itoa(b.nextID) // 页面用数字 id，不会撞
	b.waiting[id] = done
	b.mu.Unlock()

	req := map[string]any{"id": id, "m": method}
	for k, v := range args {
		req[k] = v
	}
	if !b.Send(mustJSON(req)) {
		b.finish(id, nil, errBridgeDown)
	}
}

// Call 发请求并等回应。
func (b *Bridge) Call(method string, args map[string]any, out any) error {
	type reply struct {
		result json.RawMessage
		err    error
	}
	got := make(chan reply, 1)
	b.Request(method, args, func(r json.RawMessage, err error) { got <- reply{result: r, err: err} })
	select {
	case r := <-got:
		if r.err != nil {
			return r.err
		}
		return json.Unmarshal(r.result, out)
	case <-time.After(10 * time.Second):
		return errors.New(method + "：等不到回应")
	}
}

func (b *Bridge) Ready() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.ready
}

func (b *Bridge) handle(line []byte) {
	if bytes.HasPrefix(line, []byte(`{"id":"s`)) {
		var r struct {
			ID     string          `json:"id"`
			Result json.RawMessage `json:"r"`
			Error  string          `json:"e"`
		}
		if err := json.Unmarshal(line, &r); err != nil {
			log.Printf("bridge 回应解析失败：%v", err)
			return
		}
		var err error
		if r.Error != "" {
			err = errors.New(r.Error)
		}
		b.finish(r.ID, r.Result, err)
		return
	}
	if isEvent(line, "ready") {
		b.mu.Lock()
		b.ready = line
		b.mu.Unlock()
	}
	b.onLine(line)
}

func (b *Bridge) finish(id string, result json.RawMessage, err error) {
	b.mu.Lock()
	done := b.waiting[id]
	delete(b.waiting, id)
	b.mu.Unlock()
	if done != nil {
		done(result, err)
	}
}

func (b *Bridge) ended(run *bridgeRun, reason string) {
	close(run.done)
	b.mu.Lock()
	waiting := b.waiting
	b.waiting = map[string]func(json.RawMessage, error){}
	b.run, b.ready = nil, nil
	b.mu.Unlock()
	for _, done := range waiting {
		done(nil, errBridgeDown)
	}
	b.onExit(reason)
}

func (r *bridgeRun) write(p *proc.Proc) {
	send := func(line []byte) bool {
		_, err := p.In.Write(append(line, '\n'))
		if err != nil {
			log.Printf("写 bridge 失败：%v", err)
		}
		return err == nil
	}
	for {
		select {
		case line := <-r.input:
			if !send(line) { // 多半是正在退出；没退的话也用不了了，结束它，不然后面打的字都没人收，也没人知道
				defer time.AfterFunc(leaveWait, p.Kill).Stop()
				<-r.done
				return
			}
		case <-r.leave:
			defer time.AfterFunc(leaveWait, p.Kill).Stop()
			for len(r.input) > 0 && send(<-r.input) {
			}
			_ = p.In.Close()
			<-r.done
			return
		case <-r.done:
			return
		}
	}
}

func isEvent(line []byte, name string) bool {
	return bytes.HasPrefix(line, []byte(`{"t":"`+name+`"`))
}

// readFrames 逐行读，只交出带帧标记的 JSON；登录脚本之类打印的杂音丢掉。
func readFrames(r io.Reader, fn func([]byte)) {
	br := bufio.NewReaderSize(r, 256<<10)
	for {
		line, err := br.ReadBytes('\n')
		if i := bytes.LastIndexByte(line, frameMark); i >= 0 {
			fn(bytes.TrimSpace(line[i+1:]))
		}
		if err != nil {
			return
		}
	}
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
