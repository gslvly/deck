package main

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Errands 办秘书的 deck task：看有哪些东西、派活、等结果。话是说给 claude 听的。
type Errands struct {
	tasks *Tasks
	fleet *Fleet
	doors *Doors
	quiet time.Duration // 工人开了这么久还没动静就说一声，空的用 startWait
}

const (
	startWait = 20 * time.Second
	haltWait  = 8 * time.Second
	maxOrder  = 100 << 10 // 交代的话最长多少，和 wsl/hire.go 一致
)

const errandUsage = `用法：
  deck task ls
  deck task look <工作台>
  deck task open <文件夹或名字> [--create]
  deck task run --dir <仓库> [--parallel] <<'EOF' … EOF
  deck task send <任务号> <<'EOF' … EOF
  deck task wait|read|stop <任务号>
look、open、run 用 --at 写哪台机器，不写就是本机。`

// order 是拆好的一条命令。
type order struct {
	name             string
	rest             []string
	at, dir          string
	parallel, create bool
}

func parseOrder(args []string) (o order, err error) {
	if len(args) == 0 {
		return o, errors.New(errandUsage)
	}
	o.name = args[0]
	for i := 1; i < len(args); i++ {
		key, value, given := strings.Cut(args[i], "=")
		switch key {
		case "--at", "--dir":
			if !given {
				if i++; i == len(args) {
					return o, errors.New(key + " 后面要写值")
				}
				value = args[i]
			}
			if key == "--at" {
				o.at = value
			} else {
				o.dir = value
			}
		case "--parallel":
			o.parallel = true
		case "--create":
			o.create = true
		default:
			if strings.HasPrefix(key, "--") {
				return o, errors.New("不认识 " + key + "\n" + errandUsage)
			}
			o.rest = append(o.rest, args[i])
		}
	}
	return o, nil
}

// wish 是卡片上说的：要用那台服务器干什么。
func (o order) wish() string {
	if o.name == "look" {
		return "看看工作台 " + strings.Join(o.rest, " ") + " 里有哪些仓库"
	}
	return "打开文件夹 " + strings.Join(o.rest, " ")
}

// Do 办一条命令。shown 是把哪件任务的最新情况给它看了，没有是 0。
func (e *Errands) Do(ctx context.Context, args []string, text string) (said string, shown int, err error) {
	o, err := parseOrder(args)
	if err != nil {
		return "", 0, err
	}
	var m *Machine
	if o.name == "look" || o.name == "open" || o.name == "run" { // 别的不分机器，任务自己记着在哪台
		if m, err = e.machine(o.at); err != nil {
			return "", 0, err
		}
		if o.name != "run" && !m.online() {
			if err := e.doors.Reach(ctx, m, o.wish()); err != nil {
				return "", 0, err
			}
		}
	}
	switch o.name {
	case "ls":
		return e.list(), 0, nil
	case "look":
		said, err = e.look(m, strings.Join(o.rest, " "))
		return hearsay(m, said), 0, fromFar(m, err)
	case "open":
		said, err = e.open(m, strings.Join(o.rest, " "), o.create)
		return hearsay(m, said), 0, fromFar(m, err)
	case "run":
		return e.run(ctx, m, o, cmpText(text, o.rest))
	case "send", "wait", "read", "stop":
		if len(o.rest) == 0 {
			return "", 0, errors.New("要写任务号\n" + errandUsage)
		}
		id, err := strconv.Atoi(strings.TrimPrefix(o.rest[0], "#"))
		if err != nil {
			return "", 0, errors.New("任务号是个数字，不是「" + o.rest[0] + "」")
		}
		return e.about(ctx, o.name, id, cmpText(text, o.rest[1:]))
	}
	return "", 0, errors.New("没有这个命令：" + o.name + "\n" + errandUsage)
}

func cmpText(text string, rest []string) string {
	if strings.TrimSpace(text) != "" {
		return strings.TrimSpace(text)
	}
	return strings.TrimSpace(strings.Join(rest, " "))
}

// about 是对着一件已有的任务做的。
func (e *Errands) about(ctx context.Context, name string, id int, text string) (string, int, error) {
	t, _, ok := e.tasks.Get(id)
	if !ok {
		return "", 0, errNoTask
	}
	switch name {
	case "send":
		if err := checkText(text); err != nil {
			return "", 0, err
		}
		nth, err := e.tasks.Send(id, text)
		if err != nil {
			return "", 0, err
		}
		return e.await(ctx, id, nth, false)
	case "wait":
		nth := t.sent
		if t.Next != "" && !t.sending && !t.Tried {
			nth++
		}
		if t.Seen >= t.News && !t.active() && t.Next == "" {
			return "", 0, errors.New(t.name() + stateText(t) + "，没有新的结果可等")
		}
		return e.await(ctx, id, nth, false)
	case "stop":
		got := make(chan error, 1)
		e.tasks.Stop(id, func(err error) { got <- err })
		if err := <-got; err != nil {
			return "", 0, err
		}
		e.until(ctx, id, haltWait, func(t Task) bool { return !t.active() })
		t, _, _ = e.tasks.Get(id)
		return t.name() + stateText(t) + "。", id, nil
	}
	return result(t), id, nil
}

func checkText(text string) error {
	switch {
	case text == "":
		return errors.New("还没写要交代什么。用 <<'EOF' 传进来")
	case len(text) > maxOrder:
		return errors.New("交代的话太长了，最多 100 KB")
	}
	return nil
}

func (e *Errands) machine(at string) (*Machine, error) {
	here := e.fleet.Find("")
	if at == "本机" {
		at = ""
	}
	m := e.fleet.Find(at)
	if m == nil {
		var same []*Machine
		for _, x := range e.fleet.List() {
			if x.About().Label == at {
				same = append(same, x)
			}
		}
		switch len(same) {
		case 0:
			return nil, errors.New("没有这台机器：" + at + "。用 deck task ls 看有哪些；不在里面的，请用户从侧栏左下角的「连接服务器」里加上")
		case 1:
			m = same[0]
		default:
			return nil, errors.New("有几台都叫「" + at + "」，--at 写 ls 里括号中的地址")
		}
	}
	switch {
	case m == here && !m.connected():
		return nil, errors.New("本机的后台没连着，请用户点「重新连接」")
	case m.online() && !m.link.Hires():
		return nil, errors.New(m.About().Label + " 上还常驻着旧版的 deck，派不了活。请用户把那台上开着的终端都关掉，断开再连一次，就会换成新的")
	}
	return m, nil
}

func (e *Errands) open(m *Machine, folder string, create bool) (string, error) {
	if folder == "" {
		return "", errors.New("要写打开哪个文件夹")
	}
	if !strings.HasPrefix(folder, "/") && !strings.HasPrefix(folder, "~") {
		var found []string
		if create {
			return "", errors.New("新建文件夹要写完整的位置")
		}
		if err := m.bridge.Call("find", map[string]any{"name": folder, "srcs": m.workspaces.List()}, &found); err != nil {
			return "", err
		}
		if len(found) == 0 {
			return "", errors.New("没找到叫「" + folder + "」的文件夹。问用户在哪，或者要不要新建")
		}
		if len(found) > 1 || path.Base(found[0]) != folder {
			return "没有加。像的有这些，问用户是哪个，再写完整的位置：\n- " + strings.Join(found, "\n- "), nil
		}
		folder = found[0]
	}
	if create {
		var made string
		if err := m.bridge.Call("create", map[string]any{"path": path.Dir(folder), "name": path.Base(folder), "folder": true}, &made); err != nil {
			return "", err
		}
	}
	type opened struct {
		path string
		had  bool
		err  error
	}
	got, before := make(chan opened, 1), m.workspaces.List()
	m.addFolder(folder, func(p string, err error) { got <- opened{p, slices.Contains(before, p), err} })
	switch r := <-got; {
	case r.err != nil:
		return "", r.err
	case r.had:
		return "本来就是工作台：" + r.path, nil
	default:
		return "加好了工作台：" + r.path, nil
	}
}

// workspace 按完整路径或者名字找工作台。
func (e *Errands) workspace(m *Machine, name string) (string, error) {
	var like []string
	for _, ws := range m.workspaces.List() {
		if ws == strings.TrimSuffix(name, "/") {
			return ws, nil
		}
		if path.Base(ws) == path.Base(name) {
			like = append(like, ws)
		}
	}
	switch {
	case len(like) == 1 && !strings.HasPrefix(name, "/"):
		return like[0], nil
	case len(like) > 1:
		return "", errors.New("有几个同名的，写完整的位置：" + strings.Join(like, "、"))
	}
	return "", errors.New("没有这个工作台：" + name + "。用 deck task ls 看有哪些，或者用 open 加上")
}

type repoInfo struct {
	Path, Real, Root string
	Git              bool
}

// run 派一件新的活。
func (e *Errands) run(ctx context.Context, m *Machine, o order, text string) (string, int, error) {
	if o.dir == "" {
		return "", 0, errors.New("要用 --dir 写明在哪个仓库里干")
	}
	if err := checkText(text); err != nil {
		return "", 0, err
	}
	if !m.online() { // 先记下来，等用户连上再定在哪个仓库里
		t := Task{At: m.link.ID, Where: m.About().Label, Dir: o.dir, State: taskConnect}
		id := e.tasks.Add(t, text)
		go e.whenOnline(id, m, o)
		return e.await(ctx, id, 1, true)
	}
	t, err := e.place(m, o)
	if err != nil {
		return "", 0, fromFar(m, err)
	}
	return e.await(ctx, e.tasks.Add(t, text), 1, true)
}

// whenOnline 等用户连上那台，再开工。和派活的那条命令没关系：秘书关了，这件事也还在。
func (e *Errands) whenOnline(id int, m *Machine, o order) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { // 取消了就不用连了
		e.until(ctx, id, 0, func(t Task) bool { return t.State != taskConnect })
		cancel()
	}()
	t, _, _ := e.tasks.Get(id)
	if err := e.doors.Reach(ctx, m, t.Title+"（在 "+o.dir+"）"); err != nil {
		e.tasks.Drop(id, err.Error())
		return
	}
	_, err := e.machine(m.link.ID)
	var at Task
	if err == nil {
		at, err = e.place(m, o)
	}
	if err != nil {
		e.tasks.Drop(id, "连上了，但是没派成。"+fromFar(m, err).Error())
		return
	}
	e.tasks.Place(id, at)
}

// place 定下在哪个工作台、哪个仓库里干。
func (e *Errands) place(m *Machine, o order) (t Task, err error) {
	var repo repoInfo
	if err := m.bridge.Call("repo", map[string]any{"path": o.dir}, &repo); err != nil {
		return t, err
	}
	ws := ""
	for _, w := range m.workspaces.List() {
		if (inside(repo.Path, w) || inside(repo.Real, w)) && len(w) > len(ws) {
			ws = w
		}
	}
	if ws == "" {
		return t, errors.New(repo.Path + " 不在哪个工作台里。先用 deck task open 加上")
	}
	t = Task{At: m.link.ID, Ws: ws, Dir: repo.Real, Root: repo.Root}
	if t.At != "" {
		t.Where = m.About().Label
	}
	if inside(repo.Root, ws) { // 从仓库的根目录开，它的说明和 skill 才都加载得到
		t.Dir = repo.Root
	}
	if o.parallel {
		t.Branch = "deck/" + strings.ReplaceAll(time.Now().Format("0102-150405.000"), ".", "-")
		if err := m.bridge.Call("worktree", map[string]any{"path": repo.Root, "branch": t.Branch}, &t.Root); err != nil {
			return t, err
		}
		t.Dir = t.Root
	}
	return t, nil
}

func inside(p, dir string) bool {
	rel, err := filepath.Rel(filepath.FromSlash(dir), filepath.FromSlash(p))
	return err == nil && rel != ".." && !strings.HasPrefix(filepath.ToSlash(rel), "../")
}

// await 等到第 nth 次交过去的话有了结果。fresh 是刚开的：停在 claude 自己的启动画面上时先回来说一声，好让用户去点。
func (e *Errands) await(ctx context.Context, id, nth int, fresh bool) (string, int, error) {
	e.tasks.Watch(id, 1)
	defer e.tasks.Watch(id, -1)
	stuck := false
	quiet := e.quiet
	if quiet == 0 {
		quiet = startWait
	}
	ready := func(t Task) bool {
		return t.answered >= nth && t.sent >= nth || t.bounced == nth || t.State == taskBroken || t.State == taskDropped
	}
	begun := func(t Task) bool { return t.Sid != 0 && t.State != taskStarting || t.away } // 断着的，等它连回来
	stop := func(t Task) bool { return ready(t) || fresh && t.State == taskStuck }
	if fresh {
		e.until(ctx, id, 0, func(t Task) bool { return ready(t) || t.Sid != 0 }) // 排队的时候不算
		e.until(ctx, id, quiet, func(t Task) bool { return ready(t) || begun(t) })
		t, _, _ := e.tasks.Get(id)
		stuck = !ready(t) && !begun(t)
	}
	if !stuck {
		e.until(ctx, id, 0, stop) // 卡片在问信不信任的，也接着等
	}
	if ctx.Err() != nil {
		return "", 0, ctx.Err()
	}
	t, _, _ := e.tasks.Get(id)
	switch {
	case !ready(t) && t.State == taskStuck:
		return fmt.Sprintf("%s的工人停在启动画面上，多半是 Claude 在问信不信任这个文件夹：%s\n只能由用户决定。请他切到工作台 %s 里那个终端自己选，选完会接着干。\n用 deck task wait %d 接着等。", t.name(), t.Dir, t.Ws, id), 0, nil
	case stuck:
		return fmt.Sprintf("%s的工人开了一会儿还没动静，多半停在要用户处理的画面上。请他切到工作台 %s 里那个终端看看。\n用 deck task wait %d 接着等。", t.name(), t.Ws, id), 0, nil
	case t.bounced == nth && t.answered < nth:
		return "", 0, fmt.Errorf("没有交给%s：%w", t.name(), t.bounce)
	}
	return result(t), id, nil
}

// until 等到 ok，最多等 limit，0 是一直等。
func (e *Errands) until(ctx context.Context, id int, limit time.Duration, ok func(Task) bool) {
	var late <-chan time.Time
	if limit > 0 {
		late = time.After(limit)
	}
	for {
		t, changed, found := e.tasks.Get(id)
		if !found || ok(t) {
			return
		}
		select {
		case <-changed:
		case <-late:
			return
		case <-ctx.Done():
			return
		}
	}
}
