package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
)

// 开秘书和工人：终端里先起用户的登录 shell，为的是和他平时一样的 PATH 和变量，再换成 claude。

//go:embed secretary.md
var secretaryDuty string

const (
	hireEnv     = "DECK_HIRE"
	maxPrompt   = 100 << 10 // 系统限制一个参数最长 128 KB
	workerOrder = "这件事是 Deck 的秘书替用户交代的。你停下来时说的最后一段话会原样交给秘书转告用户，所以要能单独看懂：做了什么、怎么验证的、还有什么要用户定。用户也可能直接在这里和你说话。不要留下不会自己结束的后台命令，不然会一直算没做完。"
	notesHint   = "# 给秘书的补充说明\n\n写给秘书看的，Deck 升级不会动这个文件。比如：\n\n<!-- shop 的代码都在 ~/work/shop。改完要跑一遍测试再算完。 -->\n"
)

// hiring 是要开的一个秘书或工人。
type hiring struct {
	role  string
	key   string
	deck  string
	run   hireRun
	tell  func(crewEvent)
	raise func(sid int, a askCard)
}

// hireRun 是要跑的程序，经环境变量交给 `deck hire`：参数里什么都可能有，不能让各种 shell 去拆。
type hireRun struct {
	Bin    string   `json:"bin,omitempty"` // 空的就从 PATH 里找 claude
	Args   []string `json:"args"`
	Config string   `json:"config,omitempty"` // 换一个 CLAUDE_CONFIG_DIR，自测用
}

func (h *hiring) command() []string {
	return []string{"-l", "-i", "-c", "exec " + shellQuote(h.deck) + " hire"}
}

func (h *hiring) env() string {
	raw, _ := json.Marshal(h.run)
	return hireEnv + "=" + string(raw)
}

// hire 开一个秘书或工人。工人的权限模式跟用户的设置走，这里不加。
func (b *Bridge) hire(req Request, out *Sender) (spawnResult, error) {
	if b.cfg.Keep && req.Role == roleSecretary {
		return spawnResult{}, errors.New("秘书只在本机，不能开在服务器上")
	}
	deck, err := os.Executable()
	if err != nil {
		return spawnResult{}, err
	}
	if len(req.Text) > maxPrompt {
		return spawnResult{}, fmt.Errorf("交代的话太长了，最多 %d KB", maxPrompt>>10)
	}
	var args []string
	cwd := req.Cwd
	switch req.Role {
	case roleSecretary:
		if cwd, err = b.secretaryHome(); err != nil {
			return spawnResult{}, err
		}
		args = secretaryArgs(deck, cwd)
	case roleWorker:
		if st, err := os.Stat(expandPath(b.cfg.Home, cwd)); err != nil || !st.IsDir() { // 不能换个地方开工
			return spawnResult{}, errors.New("没有这个文件夹：" + cwd)
		}
		args = []string{"--settings", crewSettings(deck, roleWorker), "--append-system-prompt", workerOrder}
	default:
		return spawnResult{}, errors.New("不认识的角色：" + req.Role)
	}
	if req.Resume != "" {
		args = append(args, "--resume", req.Resume)
	}
	if req.Text != "" {
		args = append(args, "--", plainText(req.Text))
	}
	return b.ptys.start(cwd, req.Ws, req.Cols, req.Rows, out, &hiring{
		role: req.Role, key: req.Key, deck: deck, run: hireRun{Bin: b.cfg.Claude, Args: args, Config: b.cfg.ClaudeConfig}, tell: func(e crewEvent) { b.events.Send(e) }, raise: b.raise,
	})
}

// secretaryArgs 是秘书的启动参数，职责和权限都在这里，要给它加东西就加在这里。
func secretaryArgs(deck, home string) []string {
	return []string{
		"--settings", crewSettings(deck, roleSecretary), // 哪些放行、哪些问用户，见 secretaryGate
		"--permission-mode", "default", // 用户可能把默认改成了什么都不问
		"--tools", "Bash,Read",
		"--strict-mcp-config",
		"--append-system-prompt", secretaryDuty + "\n用户写的补充说明在 " + filepath.Join(home, "CLAUDE.md") + "，已经读进来了。",
		"--system-prompt-snapshot", "off", // 不然接着聊时用的还是旧版的职责
	}
}

// raise 提醒用户：秘书或工人在等他处理。
func (b *Bridge) raise(sid int, a askCard) {
	if s := b.ptys.Get(sid); s != nil {
		b.signal(s, signalEvent{Type: "signal", Sid: sid, Kind: "approval", Source: "crew", Title: a.Title, Message: a.Message, Subtype: a.Subtype, Tool: a.Tool, Detail: a.Detail})
	}
}

// secretaryHome 备好秘书待的文件夹。补充说明是用户的，有了就不动。
func (b *Bridge) secretaryHome() (string, error) {
	dir := b.cfg.SecretaryDir
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	f, err := os.OpenFile(filepath.Join(dir, "CLAUDE.md"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		return dir, nil
	}
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(notesHint)
	return dir, errors.Join(err, f.Close())
}

// runHire 是 `deck hire`：把自己换成 claude。
func runHire(environ []string) error {
	var run hireRun
	env := make([]string, 0, len(environ))
	for _, kv := range environ {
		if raw, ok := strings.CutPrefix(kv, hireEnv+"="); ok {
			if err := json.Unmarshal([]byte(raw), &run); err != nil {
				return err
			}
			continue
		}
		env = append(env, kv)
	}
	if run.Args == nil {
		return errors.New("deck hire 由 Deck 自己调用，不用手动运行")
	}
	bin := run.Bin
	if bin == "" {
		var err error
		if bin, err = exec.LookPath("claude"); err != nil {
			return unfit("没找到 claude 命令：这台上没装 Claude Code，或者登录 shell 的 PATH 里没有它。在这台的终端里装好、能运行 claude 了再来")
		}
	}
	if run.Config != "" {
		_ = os.Setenv("CLAUDE_CONFIG_DIR", run.Config)
		env = append(slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "CLAUDE_CONFIG_DIR=") }), "CLAUDE_CONFIG_DIR="+run.Config)
	}
	if err := checkLogin(bin, env); err != nil {
		return err
	}
	seekConsent(os.Getenv, os.Stdout)
	return syscall.Exec(bin, append([]string{"claude"}, run.Args...), env)
}

// owns 看连过来的是不是这个终端里的程序。
func (s *ptySession) owns(conn *net.UnixConn) bool {
	if conn == nil {
		return false
	}
	for pid, n := peerPID(conn), 0; pid > 1 && n < 64; pid, n = parentPID(pid), n+1 {
		if pid == s.pid {
			return true
		}
	}
	return false
}

// lastWords 留着最后一点输出：没起来的时候好说明原因。
type lastWords struct{ raw []byte }

const lastBytes = 4 << 10

func (l *lastWords) Add(b []byte) {
	l.raw = append(l.raw, b...)
	if n := len(l.raw) - lastBytes; n > 0 {
		l.raw = append(l.raw[:0], l.raw[n:]...)
	}
}

var escapes = regexp.MustCompile(`\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b[\[(][0-9;?<>=]*[ -/]*[@-~]|\x1b.`)

func (l *lastWords) String() string {
	var lines []string
	for _, line := range strings.FieldsFunc(escapes.ReplaceAllString(strings.ToValidUTF8(string(l.raw), ""), ""), func(r rune) bool { return r == '\r' || r == '\n' }) {
		if line = strings.TrimSpace(plainText(line)); line != "" {
			lines = append(lines, line)
		}
	}
	return truncateRunes(strings.Join(lines[max(0, len(lines)-3):], "\n"), 300)
}
