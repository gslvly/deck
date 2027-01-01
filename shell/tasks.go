package main

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// 任务现在怎样。前几种和 wsl/crew.go 里的一样，是工人的近况。
const (
	taskStarting = "starting"
	taskTrust    = "trust" // 卡片在问信不信任
	taskStuck    = "stuck" // 停在 claude 自己的启动画面上
	taskIdle     = "idle"  // 停下了：做完了，或者有话要问
	taskWorking  = "working"
	taskAsking   = "asking"
	taskLinger   = "linger"  // 话说完了，后台命令还在跑
	taskConnect  = "connect" // 在等用户连上那台服务器
	taskQueued   = "queued"  // 还没开工人
	taskBroken   = "broken"  // 中断
	taskDropped  = "dropped"

	endDone   = "done"
	endFailed = "failed"
	endCut    = "cut"

	keepTasks = 100
)

// Task 是交给一个工人的一件事。
type Task struct {
	ID      int       `json:"id"`
	At      string    `json:"at"`              // 哪台机器，空的是本机
	Where   string    `json:"where,omitempty"` // 那台叫什么，本机是空的
	Run     string    `json:"run,omitempty"`   // 那头常驻进程的编号，变了工人就不在了
	Ws      string    `json:"ws"`
	Dir     string    `json:"dir"`               // 工人在哪个文件夹里
	Root    string    `json:"root"`              // 哪个仓库，同一个仓库一次只有一个在干
	Branch  string    `json:"branch,omitempty"`  // 单独开的 worktree 用的分支
	Sid     int       `json:"sid"`               // 工人的会话，没有就是 0
	Session string    `json:"session,omitempty"` // 工人的 claude 对话
	Title   string    `json:"title"`
	State   string    `json:"state"`
	End     string    `json:"end,omitempty"`    // 最近一次是怎么停的
	Answer  string    `json:"answer,omitempty"` // 最近一次的完整回答
	Note    string    `json:"note,omitempty"`   // 为什么中断
	Next    string    `json:"next,omitempty"`   // 还没交给工人的话
	News    int       `json:"news"`             // 该让秘书知道的事有过几件
	Seen    int       `json:"seen"`             // 秘书知道了几件
	Made    time.Time `json:"made"`

	Turn  int    `json:"turn,omitempty"`  // 工人停下过几次
	Mine  bool   `json:"mine,omitempty"`  // 这一轮是秘书让干的，不是用户自己和工人说的
	Key   string `json:"key,omitempty"`   // Next 这一句的编号
	Tried bool   `json:"tried,omitempty"` // Next 发过去了，还不知道到没到：断在半路的话，连回来拿同一个 Key 再发

	away     bool  // 那台现在没连着，只在给别人看的那份里有
	waiting  int   // 有几条命令在等它
	sent     int   // 交过去几次话
	answered int   // 第几次的有了结果
	order    int   // 排队的先后
	sending  bool  // 正在交过去
	bounce   error // 哪次没交过去，为什么
	bounced  int
	handed   int // 交给秘书几件了，在后台等的那条命令出的结果，要到它下一轮才看得到
	reading  int // 这一轮里给它看了几件，说完才算知道
}

// active 报告它是不是占着仓库。
func (t *Task) active() bool {
	return t.sending || t.Mine || slices.Contains([]string{taskStarting, taskTrust, taskStuck, taskWorking, taskAsking, taskLinger}, t.State)
}

// Crew 是干活的那台机器要会的。
type Crew interface {
	Hire(h hiring, done func(sid int, err error))
	Tell(sid int, key, text string, done func(turn int, err error))
	Halt(sid int, done func(error))
	Fire(sid int, why string)
	Run() string
}

// Tasks 记着所有任务，让它们一件件开工，存在一个文件里。
type Tasks struct {
	path string
	crew func(at string) Crew // 那台不在、没连着就是 nil

	mu      sync.Mutex
	list    []*Task
	orders  int
	changed chan struct{} // 有变化就关掉，换一个新的
}

// LoadTasks 读上次留下的。本机的终端跟着 Deck 一起没了，没做完的算中断；服务器上的等连上了再对。
func LoadTasks(path string, crew func(at string) Crew) *Tasks {
	b := &Tasks{path: path, crew: crew, changed: make(chan struct{})}
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(raw, &b.list)
	}
	if err != nil && !os.IsNotExist(err) {
		log.Printf("读任务记录失败，从头来：%v", err)
	}
	b.Lost("", "Deck 退出了")
	b.reopened()
	return b
}

// change 改完存盘，叫醒在等的，再看看能不能开工下一件。
func (b *Tasks) change(fn func()) {
	b.mu.Lock()
	fn()
	starts := b.advance()
	b.save()
	close(b.changed)
	b.changed = make(chan struct{})
	b.mu.Unlock()
	for _, start := range starts { // 回话可能马上就来，不能拿着锁
		start()
	}
}

func (b *Tasks) save() {
	if len(b.list) == 0 {
		return
	}
	if n := len(b.list) - keepTasks; n > 0 { // 太多了，去掉早就了结的
		b.list = slices.DeleteFunc(b.list, func(t *Task) bool {
			old := n > 0 && t.Sid == 0 && t.State != taskQueued && !t.sending && t.Seen >= t.News
			if old {
				n--
			}
			return old
		})
	}
	err := os.MkdirAll(filepath.Dir(b.path), 0o700)
	if err == nil {
		err = os.WriteFile(b.path+".new", mustJSON(b.list), 0o600)
	}
	if err == nil {
		err = os.Rename(b.path+".new", b.path)
	}
	if err != nil {
		log.Printf("存任务记录失败：%v", err)
	}
}

func (b *Tasks) last() int {
	n := 0
	for _, t := range b.list {
		n = max(n, t.ID)
	}
	return n
}

func (b *Tasks) find(id int) *Task {
	for _, t := range b.list {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func (b *Tasks) holding(at string, sid int) *Task {
	for _, t := range b.list {
		if sid != 0 && t.At == at && t.Sid == sid {
			return t
		}
	}
	return nil
}

func (b *Tasks) List() []Task {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Task, len(b.list))
	for i, t := range b.list {
		out[i] = b.view(t)
	}
	return out
}

// Get 是一件任务现在的样子，和下次有变化时会关闭的通道。
func (b *Tasks) Get(id int) (t Task, changed <-chan struct{}, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if x := b.find(id); x != nil {
		t, ok = b.view(x), true
	}
	return t, b.changed, ok
}

// Add 记下一件新任务，仓库空着就马上开工；State 已经是 taskConnect 的，等 Place 再开。返回编号。
func (b *Tasks) Add(t Task, text string) (id int) {
	b.change(func() {
		t.ID, t.State, t.Next, t.Title, t.Made = b.last()+1, cmp.Or(t.State, taskQueued), text, titleOf(text), time.Now()
		b.orders++
		t.order = b.orders
		id = t.ID
		b.list = append(b.list, &t)
	})
	return id
}

// Send 给原来的工人追加一句，它忙着就等它停下来再给。nth 是第几次交话，等结果时用。
func (b *Tasks) Send(id int, text string) (nth int, err error) {
	b.change(func() {
		t := b.find(id)
		switch {
		case t == nil:
			err = errNoTask
		case t.Sid == 0:
			err = errors.New("它的终端已经关了，要接着做就用 run 重新派")
		case b.reach(t) == nil && t.At != "":
			err = errors.New("和服务器 " + t.Where + " 断着，没有发出去。请用户连上它再发一遍；工人在那头接着干，连上后结果会补上")
		case t.State == taskAsking:
			err = errAsking
		case t.State == taskTrust || t.State == taskStuck || t.State == taskStarting:
			err = refusals["starting"]
		case t.Next != "" || t.sending:
			err = errors.New("上一句还没交给它，等它停下来")
		default:
			b.orders++
			t.Next, t.order, nth = text, b.orders, t.sent+1
		}
	})
	return nth, err
}

var errNoTask = errors.New("没有这个任务，用 deck task ls 看看有哪些")

// advance 让能开工的开工：同一个仓库一次只有一个在干，先来的先干。返回要去做的，放了锁再做。
func (b *Tasks) advance() (starts []func()) {
	waiting := slices.DeleteFunc(slices.Clone(b.list), func(t *Task) bool {
		return t.Next == "" || t.State == taskConnect || t.sending || t.active() && !t.Tried
	})
	slices.SortFunc(waiting, func(x, y *Task) int { return x.order - y.order })
	for _, t := range waiting {
		crew := b.reach(t)
		if crew == nil || b.ahead(t) != nil {
			continue
		}
		if !t.Tried {
			t.sent++
			t.Key, t.Run = rand.Text(), crew.Run()
		}
		t.sending, t.Mine, t.Tried = true, true, true
		id, key, text := t.ID, t.Key, t.Next
		if t.Sid == 0 {
			h := hiring{Role: roleWorker, Ws: t.Ws, Cwd: t.Dir, Text: text, Key: key, Cols: 120, Rows: 36}
			starts = append(starts, func() { crew.Hire(h, func(sid int, err error) { b.hired(id, sid, err) }) })
		} else {
			sid := t.Sid
			starts = append(starts, func() { crew.Tell(sid, key, text, func(turn int, err error) { b.told(id, turn, err) }) })
		}
	}
	return starts
}

// ahead 是占着同一个仓库的那件，没有就是 nil。
func (b *Tasks) ahead(t *Task) *Task {
	for _, x := range b.list {
		if x != t && x.At == t.At && x.Root == t.Root && x.active() {
			return x
		}
	}
	return nil
}

func (b *Tasks) hired(id, sid int, err error) {
	b.change(func() {
		t := b.find(id)
		t.sending = false
		if t.State != taskQueued { // 等回话的时候后台断了，已经算中断，不用再说一次；或者连回来时已经对上了
			return
		}
		if err == errBridgeDown { // 不知道开成没有，连回来再对。本机的接着会算中断
			return
		}
		t.Tried = false
		if err != nil {
			t.stop(taskBroken, "工人没开成："+err.Error())
			return
		}
		t.Sid, t.State, t.Next = sid, taskStarting, ""
	})
}

// told 是一句话交完了。turn 是交的时候工人停下过几次。
func (b *Tasks) told(id, turn int, err error) {
	if err == errBusy { // 刚好有别的事插进来，过一会儿再试
		time.AfterFunc(time.Second, func() {
			b.change(func() { t := b.find(id); t.sending, t.Mine, t.Tried = false, false, false; t.sent-- })
		})
		return
	}
	b.change(func() {
		t := b.find(id)
		t.sending = false
		switch {
		case err == errBridgeDown && t.Next != "": // 不知道到了没有，连回来再问一遍
			return
		case err != nil:
			t.Mine, t.bounce, t.bounced = false, err, t.sent
		case t.Turn > turn: // 断着的时候就干完了，结果已经记下
			t.Mine, t.answered = false, t.sent
		}
		t.Next, t.Tried = "", false
	})
}

// stop 记下它再也不会有结果了，要让秘书知道。
func (t *Task) stop(state, note string) {
	t.State, t.Note, t.Next, t.Mine, t.Tried, t.Sid = state, note, "", false, false, 0
	t.answered = t.sent
	t.News++
}

// News 是一个工人的近况。stopped 是它刚停下，report 是停下的这一轮由秘书汇报。
func (b *Tasks) News(at string, e crewEvent) (stopped, report bool) {
	b.change(func() {
		if t := b.holding(at, e.Sid); t != nil {
			stopped, report = t.news(e)
		}
	})
	return stopped, report
}

func (t *Task) news(e crewEvent) (stopped, report bool) {
	e.tidy()
	t.State, t.Session = e.State, cmp.Or(e.Session, t.Session)
	if e.Turn == t.Turn {
		return false, false
	}
	t.Turn, t.End, t.Answer = e.Turn, e.End, e.Answer
	if t.Mine { // 用户自己和工人说的，不去打扰秘书，它问起时看得到
		t.Mine, t.answered = false, t.sent
		t.News++
		report = t.waiting > 0
	}
	return true, report
}

// Refused 是用户不信任工人的文件夹，这件事就取消了。
func (b *Tasks) Refused(at string, sid int) {
	b.change(func() {
		if t := b.holding(at, sid); t != nil {
			t.stop(taskDropped, "用户不信任这个文件夹")
		}
	})
}

// Ended 是工人的终端没了。停着的不算中断。
func (b *Tasks) Ended(at string, sid int, why string) {
	b.change(func() {
		if t := b.holding(at, sid); t != nil {
			t.leave(why)
		}
	})
}

// Lost 是一台机器上的终端都没了。
func (b *Tasks) Lost(at, why string) {
	b.change(func() {
		for _, t := range b.list {
			if t.At == at && (t.Sid != 0 || t.Next != "") {
				t.leave(why)
			}
		}
	})
}

func (t *Task) leave(why string) {
	if t.active() || t.Next != "" {
		t.stop(taskBroken, why)
	}
	t.Sid = 0
}

// Stop 打断工人；还没开工的就取消。done 报告有没有做到。
func (b *Tasks) Stop(id int, done func(error)) {
	then := func() { done(nil) }
	b.change(func() {
		t := b.find(id)
		if t == nil {
			then = func() { done(errNoTask) }
			return
		}
		crew := b.reach(t)
		switch {
		case t.State == taskConnect:
			t.stop(taskDropped, "还没连上服务器就取消了")
		case crew == nil && t.At != "" && (t.Sid != 0 || t.Tried):
			then = func() { done(errors.New("和服务器 " + t.Where + " 断着，停不了。请用户连上它再停")) }
		case t.sending || t.Tried:
			then = func() { done(errors.New("正在交给它，过一会儿再停")) }
		case t.Next != "" && t.Sid == 0:
			t.stop(taskDropped, "还没开工就取消了")
		case t.Next != "": // 只撤回还没给的那句
			t.sent++
			t.Next, t.bounce, t.bounced = "", errors.New("还没交给它就取消了"), t.sent
		case t.Sid == 0 || crew == nil:
			then = func() { done(errors.New("它的终端已经不在了")) }
		case t.State == taskStarting || t.State == taskTrust || t.State == taskStuck:
			sid := t.Sid
			then = func() { crew.Fire(sid, "还没开始就停掉了"); done(nil) }
		case t.State == taskLinger:
			then = func() {
				done(errors.New("它已经停下了，是它开的后台命令还在跑。要停掉的话请用户到它的终端里处理"))
			}
		default:
			sid := t.Sid
			then = func() { crew.Halt(sid, done) }
		}
	})
	then()
}

// Hand 记下最近的事给秘书看了。now 是它当场就看得到，不用等后台命令的通知。
func (b *Tasks) Hand(id int, now bool) {
	b.change(func() {
		if t := b.find(id); t != nil {
			t.handed = t.News
			if now {
				t.reading = t.News
			}
		}
	})
}

// Reading 是秘书新的一轮开始了，前面交给它的这一轮看得到。
func (b *Tasks) Reading() {
	b.change(func() {
		for _, t := range b.list {
			t.reading = t.handed
		}
	})
}

// Confirm 是秘书说完了一轮，给它看过的都算知道了。ok 为假是秘书没了，都不算。
func (b *Tasks) Confirm(ok bool) {
	b.change(func() {
		for _, t := range b.list {
			if ok {
				t.Seen = max(t.Seen, t.reading)
			} else {
				t.handed = 0
			}
			t.reading = 0
		}
	})
}

// titleOf 取交代的话的第一行。
func titleOf(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if r := []rune(strings.TrimSpace(line)); len(r) > 40 {
		return string(r[:39]) + "…"
	}
	return strings.TrimSpace(line)
}
