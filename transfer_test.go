package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// 用 sh 冒充 bridge：收到的请求都记进文件，回应写死
func TestTransfer(t *testing.T) {
	script := `printf '\002{"t":"ready"}\n'
n=0
while read -r x; do
  n=$((n+1))
  echo "$x" >> "$1"
  case "$x" in
  *'"m":"copy"'*) r='{"paths":["/x/a"]}' ;;
  *'"m":"trash"'*) r='[{"path":"/x/b","trash":"/t/b"}]' ;;
  *'"m":"create"'*) r='"/x/新"' ;;
  *'"m":"restore"'*) r='"/x/b"' ;;
  *) exit ;;
  esac
  printf '\002{"id":"s%d","r":%s}\n' $n "$r"
done`
	log := filepath.Join(t.TempDir(), "log")
	main, clip := &fakeConn{}, &memClipboard{}
	h := NewHub(func() *exec.Cmd { return exec.Command("sh", "-c", script, "sh", log) }, &fakeDesktop{}, LoadSettings(filepath.Join(t.TempDir(), "settings.json")))
	h.files.clip, h.files.distro = clip, "Ubuntu"
	h.AttachMain(main, map[string]any{"t": "shell"})
	if err := h.bridge.Start(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "ready", func() bool { return h.bridge.Ready() != nil })
	reply := func(req, want string) {
		t.Helper()
		h.FromMain([]byte(req))
		eventually(t, want, func() bool { return main.has(want) })
	}
	reply(`{"id":1,"m":"shell:paste","path":"/x"}`, `{"e":"剪贴板里没有文件`)
	_ = clip.SetFiles([]string{`C:\a.txt`, `\\nas\b.txt`})
	reply(`{"id":2,"m":"shell:paste","path":"/x"}`, `粘贴不了 \\\\nas\\b.txt`)
	reply(`{"id":3,"m":"shell:copy","path":"/home/a b"}`, `{"id":3,"r":null}`)
	if clip.files[0] != `\\wsl.localhost\Ubuntu\home\a b` {
		t.Fatal(clip.files)
	}
	_ = clip.SetFiles(append(clip.files, `C:\a.txt`))
	sent := func(want string) {
		t.Helper()
		b, _ := os.ReadFile(log)
		if !strings.Contains(string(b), want) {
			t.Fatalf("没发 %s：%s", want, b)
		}
	}
	if h.files.CanUndo() {
		t.Fatal("还没做过什么，不该能撤销")
	}
	reply(`{"id":4,"m":"shell:paste","path":"/x"}`, `{"id":4,"r":null}`)
	sent(`"srcs":["/home/a b","/mnt/c/a.txt"]`)
	reply(`{"id":5,"m":"shell:delete","path":"/x/b"}`, `{"id":5,"r":null}`)
	sent(`"m":"trash","srcs":["/x/b"]`)
	// 后做的先撤
	reply(`{"id":6,"m":"shell:undo"}`, `{"id":6,"r":null}`)
	sent(`"m":"restore","path":"/x/b","trash":"/t/b"`)
	if !h.files.CanUndo() {
		t.Fatal("粘贴还能撤销")
	}
	// WSL 断开时撤不了，但不能丢
	h.FromMain([]byte(`{"m":"x"}`))
	eventually(t, "断开", func() bool { return main.has("bridge-exit") })
	reply(`{"id":7,"m":"shell:undo"}`, `{"e":"WSL 连接已断开","id":7}`)
	if err := h.bridge.Start(); err != nil {
		t.Fatal(err)
	}
	h.bridge.mu.Lock()
	h.bridge.nextID = 0 // 冒充的 bridge 从头数
	h.bridge.mu.Unlock()
	reply(`{"id":8,"m":"shell:undo"}`, `{"id":8,"r":null}`)
	sent(`"m":"trash","srcs":["/x/a"]`)
	// 新建的也能撤
	reply(`{"id":10,"m":"shell:create","path":"/x","name":"新","folder":true}`, `{"id":10,"r":"/x/新"}`)
	sent(`"folder":true`)
	sent(`"name":"新"`)
	reply(`{"id":11,"m":"shell:undo"}`, `{"id":11,"r":null}`)
	sent(`"m":"trash","srcs":["/x/新"]`)
	reply(`{"id":9,"m":"shell:undo"}`, `{"id":9,"r":null}`) // 没有了，什么也不做
	h.FromMain([]byte(`{"m":"x"}`))                         // 让冒充的 bridge 自己结束
}
