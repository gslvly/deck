package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// 右下角入口不列空终端。里面还剩着程序的绝不能算空，尤其是没关的智能体。
func TestEmptyMeansNothingLeft(t *testing.T) {
	b := newStatusBridge(t)
	dir := t.TempDir()
	// 冒充智能体：自己接按键，一直开着。名字按链接的算
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	claude, wrapper := filepath.Join(dir, "claude"), filepath.Join(dir, "wrapper")
	if err := os.Symlink(bash, claude); err != nil {
		t.Fatal(err)
	}
	inside := claude + ` -c 'stty -icanon; while read -rsn1 k; do [ "$k" != q ] || break; done; stty icanon'`
	if err := os.WriteFile(wrapper, []byte("#!"+bash+"\n"+inside+"\ntrue\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	info := func() aliveInfoItem {
		t.Helper()
		var list []aliveInfoItem
		if err := json.Unmarshal(b.call("info", map[string]any{"sids": []int{b.sid}}).Result, &list); err != nil || len(list) != 1 {
			t.Fatalf("info：%v %v", list, err)
		}
		return list[0]
	}
	send := func(d string) { b.call("write", map[string]any{"sid": b.sid, "d": d}) }
	// want 等到 ok，再看一阵，中间不能变
	want := func(what string, empty bool, ok func(aliveInfoItem) bool) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			if i := info(); i.Empty == empty && ok(i) {
				break
			} else if time.Now().After(end) {
				t.Fatalf("%s：%+v", what, i)
			}
		}
		for range 15 {
			if i := info(); i.Empty != empty {
				t.Fatalf("%s，过一会儿变了：%+v", what, i)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	idle := func(i aliveInfoItem) bool { return !i.Busy }
	busy := func(i aliveInfoItem) bool { return i.Busy && i.Keys }

	want("刚开的", true, idle)
	send(inside + "\r")
	want("开着智能体", false, busy)
	send("\x1a")
	want("智能体挂起了，没关", false, idle)
	send("fg\r")
	want("又回到前台", false, func(i aliveInfoItem) bool { return i.Busy })
	send("q\r") // 假的不会像真的那样重新接管按键，这时要按回车才收得到
	want("智能体退了", true, idle)

	send(wrapper + "\r")
	want("包在脚本里的智能体", false, busy)
	send("q")
	want("脚本也退了", true, idle)

	pidFile := filepath.Join(dir, "pid")
	send("(sleep 300 & echo $! > " + pidFile + ")\r") // 开它的已经退了，也还在这个终端里
	want("后台还有程序", false, idle)
	send("kill $(cat " + pidFile + ")\r") // macOS 的 pkill 没有 -s
	want("后台的结束了", true, idle)

	send("bash --norc --noprofile\r")
	want("里面又开了个 bash", true, busy)
	send(inside + "\r")
	want("在里面的 bash 里开着智能体", false, busy)
	send("q")
	want("只剩两层 bash", true, busy)
	send("read -r x\r")
	want("在等输入的命令", false, func(i aliveInfoItem) bool { return !i.Keys })
}
