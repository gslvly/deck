package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"
	"syscall"
	"time"
)

// deck 换了新的以后，常驻进程可能还是旧的那份起的。不和旧的凑合：没有终端就直接换掉，有的话等用户点了升级再换。

const (
	quitWithin = 10 * time.Second // 请旧的退出最多等这么久，再不走就强行结束
	quitCheck  = 20 * time.Millisecond
)

// ownBuild 是自己这份程序的 SHA-256。常驻进程一起来就算好：之后文件可能被新的盖掉。
var ownBuild = sync.OnceValue(func() string {
	f, err := os.Open("/proc/self/exe") // 文件被盖掉了，这里读到的还是自己
	if err != nil {
		exe, _ := os.Executable()
		if f, err = os.Open(exe); err != nil {
			return "unknown"
		}
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(h.Sum(nil))
})

// staleEvent 告诉外壳：那头跑着的是另一份 deck，还有这些没完，要用户点了升级才换。
type staleEvent struct {
	Type     string `json:"t"`
	Sessions int    `json:"sessions"` // 还开着几个终端
	Ended    int    `json:"ended"`    // 几个工人的结果还没交回
}

// keeperInfo 是常驻进程开场白里，看要不要换它得知道的。以前的没有 build。
type keeperInfo struct {
	PID      int
	Build    string
	Sessions []json.RawMessage
	Ended    []json.RawMessage
}

func (i keeperInfo) current() bool { return i.Build == ownBuild() }

func (i keeperInfo) idle() bool { return len(i.Sessions)+len(i.Ended) == 0 }

// quit 让在 dir 里的这个常驻进程退出，等它真的走了。里面的终端会一起结束。
func (i keeperInfo) quit(dir string) error {
	// 进程号是它自己报的，先认准了再结束，免得伤到别的
	if _, argv := procCommand(i.PID); i.PID <= 1 || !slices.Contains(argv, serveFlag+dir) {
		return fmt.Errorf("认不出旧的常驻进程（进程号 %d），没有动它", i.PID)
	}
	if err := syscall.Kill(i.PID, syscall.SIGTERM); err != nil && err != syscall.ESRCH {
		return fmt.Errorf("结束不了旧的常驻进程：%w", err)
	}
	if i.gone(quitWithin) {
		return nil
	}
	_ = syscall.Kill(i.PID, syscall.SIGKILL)
	if !i.gone(time.Second) {
		return fmt.Errorf("旧的常驻进程（进程号 %d）一直不退出", i.PID)
	}
	return nil
}

func (i keeperInfo) gone(within time.Duration) bool {
	for end := time.Now().Add(within); time.Now().Before(end); time.Sleep(quitCheck) {
		if isProcMissingOrZombie(i.PID) {
			return true
		}
	}
	return false
}
