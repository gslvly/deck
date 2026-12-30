package main

import (
	"encoding/json"
	"errors"
	"log"
	"strings"
)

// 秘书和工人的终端，见 wsl/crew.go、wsl/hire.go。里面直接跑 claude，关掉它终端就结束。
const (
	roleSecretary = "secretary"
	roleWorker    = "worker"

	// 秘书不在哪个工作台里。工作台都是绝对路径，不会和它重；ui/src/secretary.ts 里也用这个
	secretaryWs = "deck:secretary"
)

// CrewWatch 是机器把秘书和工人的事报给谁。
type CrewWatch struct {
	News       func(crewEvent) *Alert                       // 返回要不要提醒用户
	Refused    func(sid int)                                // 用户不信任它的文件夹
	Unsent     func(sid int, text string, err error)        // 卡片上写的话没交过去
	Ended      func(sid int, why string)                    // 终端结束了，普通终端也会报
	Lost       func(why string)                             // 这台的终端全没了
	Errand     func(n, sid int, args []string, text string) // 秘书运行了 deck task
	ErrandGone func(n int)                                  // 那条命令不等了
}

// crewEvent 是秘书或工人的近况，每次都是全的。
type crewEvent struct {
	Sid     int
	State   string
	Turn    int
	End     string
	Answer  string
	Session string
}

type hiring struct {
	Role, Ws, Cwd string
	Text          string // 一开始就交给它的话
	Resume        string // 接着聊哪次对话
	Cols, Rows    int
}

// crewLine 处理和秘书、工人有关的一行，返回是不是。
func (m *Machine) crewLine(line []byte) bool {
	switch {
	case isEvent(line, "crew"):
		var e crewEvent
		if json.Unmarshal(line, &e) == nil {
			m.crewNews(e)
		}
	case isEvent(line, "task"), isEvent(line, "task-gone"):
		if m.link.ID != "" { // 秘书只在本机。服务器说的不算，不然它就能指挥别的机器
			return true
		}
		var e struct {
			T, Text string
			N, Sid  int
			Args    []string
		}
		switch {
		case json.Unmarshal(line, &e) != nil:
		case e.T == "task":
			m.out.Crew.Errand(e.N, e.Sid, e.Args, e.Text)
		default:
			m.out.Crew.ErrandGone(e.N)
		}
	default:
		return false
	}
	return true
}

func (m *Machine) crewNews(e crewEvent) {
	if a := m.out.Crew.News(e); a != nil {
		m.out.CheckFocus()
		if m.sessions.Signal(e.Sid, *a) {
			m.out.Alerted()
		}
	}
	m.mail.Try(e.Sid)
}

// newMail 管用户在卡片上写给秘书和工人的话。
func (m *Machine) newMail() *Mail {
	warn := func(sid int, say, text string) {
		m.out.CheckFocus()
		if m.sessions.Signal(sid, Alert{Kind: kindApproval, Subtype: subtypeQuestion, Message: say, Detail: text}) {
			m.out.Alerted()
		}
	}
	return &Mail{
		tell: m.Tell,
		held: func(sid int, text string) {
			warn(sid, "你的回复还没交给它：它的输入框里有没发出去的字。发出去或者按 Ctrl+C 清空，就会自动交过去", text)
		},
		sent: m.sessions.Resolve,
		lost: func(sid int, text string, err error) {
			if err == refusals["unsure"] {
				warn(sid, "你的回复打进去了，但它没说收到，可能还留在输入框里", text)
				return
			}
			m.out.Crew.Unsent(sid, text, err)
		},
	}
}

// consent 是用户在信任卡片上点了一下。点信任才告诉 bridge，由它去记。
func (m *Machine) consent(sid int, a Alert, yes bool) {
	if !yes {
		m.out.Crew.Refused(sid)
		m.Fire(sid, "没起来：你没有信任它的文件夹")
		return
	}
	m.bridge.Request("trust", map[string]any{"sid": sid, "path": a.Dir}, func(_ json.RawMessage, err error) {
		if err != nil {
			log.Printf("信任没有送到：%v", err)
		}
	})
}

// crewAnswer 是在秘书或工人的卡片上点了一下，返回办了没有。
func (m *Machine) crewAnswer(role string, a Alert, r request) bool {
	switch {
	case a.Subtype == subtypeTrust:
		m.consent(r.Sid, a, r.Action == "approve")
	case role != "" && r.Action == "reply" && r.Text != "":
		if a.Kind == kindApproval && a.Subtype != subtypeQuestion { // 先不同意，等它停下来再把话给它
			m.bridge.Send(mustJSON(map[string]any{"m": "write", "sid": r.Sid, "d": "\x1b"}))
		}
		m.mail.Post(r.Sid, r.Text)
	default:
		return false
	}
	return true
}

// crewExit 是终端自己结束了。
func (m *Machine) crewExit(sid int, line []byte) {
	var e struct{ Say string }
	_ = json.Unmarshal(line, &e)
	why := "claude 退出了"
	if e.Say != "" {
		why += "：" + e.Say
	}
	m.out.Crew.Ended(sid, why)
	m.mail.Drop(sid)
}

// Hire 开一个秘书或工人。done 在读取协程里调用，它之后的消息都在 done 之后到。
func (m *Machine) Hire(h hiring, done func(sid int, err error)) {
	args := map[string]any{"role": h.Role, "ws": h.Ws, "cwd": h.Cwd, "text": h.Text, "resume": h.Resume, "cols": h.Cols, "rows": h.Rows}
	m.bridge.Request("hire", args, func(result json.RawMessage, err error) {
		var s struct {
			Sid int
			Cwd string
		}
		if err == nil {
			err = json.Unmarshal(result, &s)
		}
		if err != nil {
			done(0, err)
			return
		}
		m.sessions.AddCrew(s.Sid, h.Ws, s.Cwd, h.Role)
		m.send(mustJSON(map[string]any{"t": "opened", "at": m.link.ID, "sid": m.slot.out(s.Sid), "ws": h.Ws, "cwd": s.Cwd, "role": h.Role}))
		done(s.Sid, nil)
		if h.Role == roleWorker && !m.workspaces.Has(h.Ws) { // 开的过程中工作台被移除了
			m.kill(s.Sid, "工作台被移除了")
			m.send(mustJSON(map[string]any{"t": "exit", "sid": m.slot.out(s.Sid)}))
		}
	})
}

// 工人不收话的几种情况，bridge 用一个词说。
var refusals = map[string]error{
	"starting": errors.New("它还没起来，可能在等用户决定信不信任这个文件夹。用户处理完它才会开始"),
	"asking":   errAsking,
	"busy":     errBusy,
	"idle":     errors.New("它本来就停着"),
	"draft":    errors.New("用户在它的输入框里打了字还没发出去，不能接在后面。请用户先发出去，或者清空"),
	"unsure":   errors.New("字打进去了，但它没说收到，可能留在了输入框里。请用户到它的终端里看看"),
	"gone":     errors.New("它的终端已经不在了"),
}

var (
	errAsking = errors.New("它正在等用户审批或者选择，现在发不过去。请用户在卡片上或者它的终端里处理，处理完再发")
	errBusy   = errors.New("它正忙着")
)

func (m *Machine) crewCall(method string, args map[string]any, done func(error)) {
	m.bridge.Request(method, args, func(_ json.RawMessage, err error) {
		if err != nil {
			if known := refusals[strings.TrimSpace(err.Error())]; known != nil {
				err = known
			}
		}
		done(err)
	})
}

// Tell 把一段话交给停着的工人。能不能打字由 bridge 那头把关。
func (m *Machine) Tell(sid int, text string, done func(error)) {
	m.crewCall("tell", map[string]any{"sid": sid, "text": text}, done)
}

// Halt 打断工人。
func (m *Machine) Halt(sid int, done func(error)) {
	m.crewCall("halt", map[string]any{"sid": sid}, done)
}

// Fire 结束工人的终端，页面上的标签也收掉。
func (m *Machine) Fire(sid int, why string) {
	m.kill(sid, why)
	m.send(mustJSON(map[string]any{"t": "exit", "sid": m.slot.out(sid)}))
}
