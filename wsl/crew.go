package main

import (
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"
)

// 秘书和工人：由外壳开的终端，里面直接跑 claude，关掉它终端就结束。
const (
	roleSecretary = "secretary"
	roleWorker    = "worker"
)

// 工人现在怎样。停下以后（idle）才能往里面打字。
const (
	crewStarting = "starting" // claude 还没起来，或者卡在信任之类的框上
	crewTrust    = "trust"    // 卡片在问信不信任这个文件夹
	crewStuck    = "stuck"    // claude 自己停在启动画面上，多半也是在问信不信任
	crewIdle     = "idle"
	crewWorking  = "working"
	crewAsking   = "asking" // 等用户审批、回答提问、确认计划
	crewLinger   = "linger" // 话说完了，后台命令还在跑
	turnDone     = "done"   // 这一轮正常说完
	turnFailed   = "failed" // 出错停下的，比如接口报错
	turnCut      = "cut"    // 被打断，没有完整回答
	hookStart    = "SessionStart"
	hookPrompt   = "UserPromptSubmit"
	hookTool     = "PreToolUse"
	hookStop     = "Stop"
	hookStopFail = "StopFailure"
	hookAsk      = "PermissionRequest"
	hookNotice   = "Notification"
)

const (
	cutAfter        = 2 * time.Second        // 状态变成空闲这么久还没等到 Stop，就是被打断了
	pasteWait       = 200 * time.Millisecond // 粘贴完隔一会儿再按回车，不然会算进粘贴里
	askGrace        = 2 * time.Second        // 在等人了，过这么久还没有 hook 说是什么事，就自己提醒一声
	submitWait      = 6 * time.Second        // 按了回车，等 claude 说收到了
	crewHookTimeout = 15                     // 秒，要比 submitWait 长
)

// crewEvent 是秘书或工人的近况，每次都给全，重连后补一条就能对上。
type crewEvent struct {
	Type    string `json:"t"`
	Sid     int    `json:"sid"`
	State   string `json:"state"`
	Turn    int    `json:"turn"`              // 停下过几次
	End     string `json:"end,omitempty"`     // 最近一次是怎么停的
	Answer  string `json:"answer,omitempty"`  // 最近一次的完整回答
	Session string `json:"session,omitempty"` // claude 的对话编号，说过话才有，可以接着聊
}

// crew 记着一个秘书或工人停没停，并且只在它停着时放字进去。
//
// 审批框只会在 claude 要用工具时弹出来，而用工具之前它要先等我们的 PreToolUse 回话（blocking hook）。
// 打字和回这句话用同一把锁 gate，所以从检查到按下回车，中间不可能冒出审批框。
type crew struct {
	role   string
	key    string // 哪次 hire 开的
	write  func(string)
	status func() string // 程序自己报的（OSC 7501）
	tell   func(crewEvent)
	raise  func(askCard) // 有事要用户处理

	consent consent
	gate    sync.Mutex
	told    toldBook

	mu                   sync.Mutex
	e                    crewEvent
	stopped              bool // 收到了 Stop，等它自己报空闲
	stopEnd              string
	asked                bool // 已经提醒过用户在等什么
	draft                bool // 用户在输入框里打了字，还没发出去
	change               int  // 每有动静加一，过一会儿再看时用来认出没再变
	submitted            chan struct{}
	cutAfter, submitWait time.Duration
	askGrace             time.Duration
}

func newCrew(role string, sid int, write func(string), status func() string, tell func(crewEvent), raise func(askCard)) *crew {
	return &crew{role: role, write: write, status: status, tell: tell, raise: raise, cutAfter: cutAfter, submitWait: submitWait, askGrace: askGrace,
		e: crewEvent{Type: "crew", Sid: sid, State: crewStarting}}
}

func (c *crew) report() { c.tell(c.e) }

func (c *crew) set(state string) {
	if c.e.State != state {
		c.e.State = state
		c.report()
	}
}

// Hook 收到 claude 的一次 hook。返回以后 claude 才往下走。
func (c *crew) Hook(h crewHook) {
	if h.Event == hookTool {
		c.gate.Lock() // 正在往里打字的话，等打完
		defer c.gate.Unlock()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if h.Ask != nil {
		c.asked = true
		c.raise(*h.Ask)
		return
	}
	c.change++
	switch h.Event {
	case hookStart:
		c.draft = false
		c.set(crewIdle)
	case hookPrompt:
		c.draft, c.stopped, c.asked = false, false, false
		c.e.Session = h.Session
		c.set(crewWorking)
		if c.submitted != nil {
			close(c.submitted)
			c.submitted = nil
		}
	case hookTool:
		c.stopped, c.asked = false, false
		c.set(crewWorking)
	case hookStop, hookStopFail:
		c.stopped, c.stopEnd = true, turnDone
		if h.Event == hookStopFail {
			c.stopEnd = turnFailed
		}
		c.e.Answer = h.Answer
		if c.role == roleSecretary { // 它派出去的都在后台等着，话说完就是说完了
			c.finish(c.stopEnd)
			return
		}
		if h.Background {
			c.set(crewLinger)
		}
		c.settle(c.status())
	}
}

// Status 是程序报的状态变了。
func (c *crew) Status(state string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.change++
	now := c.e.State
	switch {
	case now == crewTrust:
	case now == crewStarting && state == statusBlocked:
		c.set(crewStuck)
		c.raise(askCard{Subtype: askInTerminal, Message: "Claude 停在启动画面上，多半在问信不信任这个文件夹。要到它的终端里自己选"})
	case now == crewStuck && state != statusBlocked:
		c.set(crewStarting)
	case now == crewStarting || now == crewStuck:
	case state == statusBlocked:
		c.set(crewAsking)
		c.remind()
	case state == "working":
		if now == crewAsking {
			c.set(crewWorking)
		}
	default:
		c.settle(state)
	}
}

// remind 在没有 hook 说明的时候也提醒一声：有的框不经过 hook。
func (c *crew) remind() {
	at := c.change
	time.AfterFunc(c.askGrace, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.change == at && !c.asked {
			c.asked = true
			c.raise(askCard{Subtype: askInTerminal, Message: "它停在一个要你选的画面上"})
		}
	})
}

// Consent 记下是不是在等用户决定信不信任。
func (c *crew) Consent(waiting bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.change++
	if waiting {
		c.set(crewTrust)
	} else if c.e.State == crewTrust {
		c.set(crewStarting)
	}
}

// settle 看这一轮是不是真的完了：说完了，而且它自己也说不忙了。后台命令没跑完时它报的还是在忙。
func (c *crew) settle(status string) {
	if c.e.State == crewIdle || status == "working" || status == statusBlocked {
		return
	}
	if c.stopped {
		c.finish(c.stopEnd)
		return
	}
	at := c.change
	time.AfterFunc(c.cutAfter, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.change == at {
			c.e.Answer = ""
			c.finish(turnCut)
		}
	})
}

func (c *crew) finish(end string) {
	c.stopped = false
	c.e.Turn++
	c.e.End = end
	c.set(crewIdle)
}

// 终端自己发的应答、焦点和鼠标，不是用户在打字
var notTyped = regexp.MustCompile(`^\x1b(\]|P|\[[IO]|\[<|\[M|\[\?|\[>|\[\d+;\d+R|$)`)

// Typed 记下用户往里打的字：还没发出去时，后面不能接别的话。
func (c *crew) Typed(data string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case data == "" || data == "\r" || notTyped.MatchString(data):
	case data == "\x03": // Ctrl+C 清空输入框
		c.draft = false
	case c.e.State == crewIdle || c.e.State == crewWorking || c.e.State == crewLinger: // 别的时候按的是框里的选项
		c.draft = true
	}
}

// 不能打字的原因。前面那个词给外壳认，见 dispatch 的 tell。
var (
	errCrewStarting = errors.New("starting")
	errCrewAsking   = errors.New("asking")
	errCrewBusy     = errors.New("busy")
	errCrewDraft    = errors.New("draft")
	errCrewUnsure   = errors.New("unsure") // 字打进去了，但没等到它说收到
	errCrewGone     = errors.New("gone")
	errCrewIdle     = errors.New("idle") // 本来就停着，没什么可打断
)

// ready 看现在能不能往里打字。
func (c *crew) ready() error {
	status := c.status()
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.e.State == crewStarting || c.e.State == crewTrust || c.e.State == crewStuck:
		return errCrewStarting
	case c.e.State == crewAsking || status == statusBlocked:
		return errCrewAsking
	case c.e.State != crewIdle || status == "working" && c.role != roleSecretary: // 秘书的后台命令在跑也算在忙
		return errCrewBusy
	case c.draft:
		return errCrewDraft
	}
	return nil
}

// Tell 把一段话交给停着的 claude，等到它说收到了才算成。
func (c *crew) Tell(text string) error {
	c.gate.Lock()
	defer c.gate.Unlock()
	if err := c.ready(); err != nil {
		return err
	}
	got := make(chan struct{})
	c.mu.Lock()
	c.submitted = got
	c.mu.Unlock()
	c.write("\x1b[200~" + plainText(text) + "\x1b[201~")
	time.Sleep(pasteWait)
	if c.ready() == nil { // 这一会儿里用户自己按了回车的话，就别再按了
		c.write("\r")
	}
	select {
	case <-got:
		return nil
	case <-time.After(c.submitWait):
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.submitted, c.draft = nil, true
	return errCrewUnsure
}

// Halt 打断它，等于按一下 Esc；在等审批的话就是不同意。
func (c *crew) Halt() error {
	c.gate.Lock()
	defer c.gate.Unlock()
	c.mu.Lock()
	state := c.e.State
	c.mu.Unlock()
	switch state {
	case crewWorking, crewAsking:
		c.write("\x1b")
		return nil
	case crewStarting, crewTrust, crewStuck:
		return errCrewStarting
	case crewLinger: // Esc 停不掉后台命令
		return errCrewBusy
	}
	return errCrewIdle
}

func (c *crew) Snapshot() crewEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.e
}

// plainText 去掉控制字符，免得里面的内容提前结束粘贴，变成按键。
func plainText(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && (r < 0x20 || r >= 0x7f && r < 0xa0) {
			return -1
		}
		return r
	}, s)
}
