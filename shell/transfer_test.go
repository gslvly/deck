package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"deckweb/shell/prefs"
	"deckweb/shell/proc"
	"deckweb/shell/site"
	"deckweb/shell/testkit"
)

// 用 sh 冒充 bridge：收到的请求都记进文件，回应写死
func TestTransfer(t *testing.T) {
	script := `printf '\002{"t":"ready"}\n'
n=0
while read -r x; do
  n=$((n+1))
  echo "$x" >> "$1"
  case "$x" in
  *'"m":"clip"'*'/断'*) printf '\002{"id":"s%d","e":"复制不了 断"}\n' $n; continue ;;
  *'"m":"clip"'*'/链接'*) r='"/real/夹"' ;;
  *'"m":"clip"'*) r='"/home/a b"' ;;
  *'"m":"copy"'*) r='{"paths":["/x/a"]}' ;;
  *'"m":"move"'*'/重名'*) printf '\002{"id":"s%d","e":"已经有 重名"}\n' $n; continue ;;
  *'"m":"move"'*'/旧的'*) printf '\002{"id":"s%d","e":"unknown method move"}\n' $n; continue ;;
  *'"m":"move"'*) r='{"paths":["/y/b c"]}' ;;
  *'"m":"trash"'*) r='[{"path":"/x/b","trash":"/t/b"}]' ;;
  *'"m":"create"'*) r='"/x/新"' ;;
  *'"m":"rename"'*'/旧的'*) printf '\002{"id":"s%d","e":"unknown method rename"}\n' $n; continue ;;
  *'"m":"rename"'*'"name":"重名"'*) printf '\002{"id":"s%d","e":"这里已经有「重名」了"}\n' $n; continue ;;
  *'"m":"rename"'*) r='"/x/改 后"' ;;
  *'"m":"restore"'*) r='"/x/b"' ;;
  *) exit ;;
  esac
  printf '\002{"id":"s%d","r":%s}\n' $n "$r"
done`
	log := filepath.Join(t.TempDir(), "log")
	main, clip := &fakeConn{}, &memClipboard{}
	h, m := newHub(proc.Program(func() *exec.Cmd { return exec.Command("sh", "-c", script, "sh", log) }), &fakeDesktop{}, prefs.Load(filepath.Join(t.TempDir(), "settings.json")))
	m.files.clip, m.files.site = clip, site.WSL{Distro: "Ubuntu"}
	h.AttachMain(main, map[string]any{"t": "shell"})
	if err := m.bridge.Start(); err != nil {
		t.Fatal(err)
	}
	testkit.Eventually(t, "ready", func() bool { return m.bridge.Ready() != nil })
	reply := func(req, want string) {
		t.Helper()
		h.FromMain([]byte(req))
		testkit.Eventually(t, want, func() bool { return main.has(want) })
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
	if m.files.CanUndo() {
		t.Fatal("还没做过什么，不该能撤销")
	}
	reply(`{"id":4,"m":"shell:paste","path":"/x","beside":"/"}`, `{"id":4,"r":"/x"}`)
	sent(`"srcs":["/home/a b","/mnt/c/a.txt"]`)
	reply(`{"id":5,"m":"shell:delete","path":"/x/b"}`, `{"id":5,"r":null}`)
	sent(`"m":"trash","srcs":["/x/b"]`)
	// 后做的先撤
	reply(`{"id":6,"m":"shell:undo"}`, `{"id":6,"r":null}`)
	sent(`"m":"restore","path":"/x/b","trash":"/t/b"`)
	if !m.files.CanUndo() {
		t.Fatal("粘贴还能撤销")
	}
	// WSL 断开时撤不了，但不能丢
	h.FromMain([]byte(`{"m":"x"}`))
	testkit.Eventually(t, "断开", func() bool { return main.has("bridge-exit") })
	reply(`{"id":7,"m":"shell:undo"}`, `{"e":"连接已断开","id":7}`)
	if err := m.bridge.Start(); err != nil {
		t.Fatal(err)
	}
	m.bridge.mu.Lock()
	m.bridge.nextID = 0 // 冒充的 bridge 从头数
	m.bridge.mu.Unlock()
	reply(`{"id":8,"m":"shell:undo"}`, `{"id":8,"r":null}`)
	sent(`"m":"trash","srcs":["/x/a"]`)
	// 复制文件夹后就在它上面粘贴，放到旁边
	_ = clip.SetFiles([]string{`C:\d`})
	reply(`{"id":12,"m":"shell:paste","path":"/mnt/c/d","beside":"/mnt/c"}`, `{"id":12,"r":"/mnt/c"}`)
	sent(`"path":"/mnt/c","srcs":["/mnt/c/d"]`)
	reply(`{"id":13,"m":"shell:undo"}`, `{"id":13,"r":null}`)
	// 复制链接：剪贴板里是 WSL 端给的；在自己这里粘贴还当成那个链接，能放到它自己旁边
	reply(`{"id":20,"m":"shell:copy","path":"/l/链接"}`, `{"id":20,"r":null}`)
	if clip.files[0] != `\\wsl.localhost\Ubuntu\real\夹` {
		t.Fatal(clip.files)
	}
	reply(`{"id":21,"m":"shell:paste","path":"/l/链接","beside":"/l"}`, `{"id":21,"r":"/l"}`)
	sent(`"path":"/l","srcs":["/l/链接"]`)
	reply(`{"id":22,"m":"shell:undo"}`, `{"id":22,"r":null}`)
	// 链接断了要说，剪贴板不动
	reply(`{"id":23,"m":"shell:copy","path":"/断"}`, `{"e":"复制不了 断"`)
	if len(clip.files) != 1 || !strings.HasSuffix(clip.files[0], "夹") {
		t.Fatal(clip.files)
	}
	// 从资源管理器拖进来的
	reply(`{"id":14,"m":"shell:drop","path":"/y","files":["C:\\拖 1.txt","\\\\wsl.localhost\\Ubuntu\\d"]}`, `{"id":14,"r":["/x/a"]}`)
	sent(`"path":"/y","srcs":["/mnt/c/拖 1.txt","/d"]`)
	reply(`{"id":15,"m":"shell:undo"}`, `{"id":15,"r":null}`)
	reply(`{"id":16,"m":"shell:drop","path":"/y","files":[""]}`, `{"e":"拿不到拖进来的文件`)
	reply(`{"id":17,"m":"shell:drop","path":"/y","files":["\\\\nas\\b"]}`, `"id":17}`)
	// 在目录树里拖：同一台上是移动，撤销就移回去；按着 Ctrl 是复制
	reply(`{"id":30,"m":"shell:carry","at":"","path":"/y","from":"","src":"/x/b c"}`, `{"id":30,"r":["/y/b c"]}`)
	sent(`"m":"move","path":"/y","srcs":["/x/b c"]`)
	reply(`{"id":31,"m":"shell:undo"}`, `{"id":31,"r":[{"from":"/y/b c","to":"/x/b c"}]}`)
	sent(`"m":"move","path":"/x","srcs":["/y/b c"]`)
	reply(`{"id":32,"m":"shell:carry","at":"","path":"/y","from":"","src":"/x/重名"}`, `{"e":"已经有 重名","id":32}`)
	reply(`{"id":33,"m":"shell:carry","at":"","path":"/y","from":"","src":"/旧的"}`, `{"e":"那台上跑着的 deck 还是旧的`)
	if m.files.CanUndo() {
		t.Fatal("没移成，没什么可撤的")
	}
	reply(`{"id":34,"m":"shell:carry","at":"","path":"/y","from":"","src":"/x/b c","copy":true}`, `{"id":34,"r":["/x/a"]}`)
	sent(`"m":"copy","path":"/y","srcs":["/x/b c"]`)
	reply(`{"id":35,"m":"shell:undo"}`, `{"id":35,"r":null}`)
	reply(`{"id":36,"m":"shell:carry","at":"没有的","path":"/y","from":"","src":"/x"}`, `{"e":"连接已断开","id":36}`)
	// 在资源管理器中打开：路径转成 Windows 的，出错了要告诉页面
	m.reveal = func(path string, folder bool) error {
		if path != `C:\d` || !folder {
			return errors.New("打不开 " + path)
		}
		return nil
	}
	reply(`{"id":18,"m":"shell:reveal","path":"/mnt/c/d","folder":true}`, `{"id":18,"r":null}`)
	reply(`{"id":19,"m":"shell:reveal","path":"/$a.txt"}`, `{"e":"打不开 \\\\wsl.localhost\\Ubuntu\\$a.txt","id":19}`)
	// 改名：撤销就改回去，还告诉页面改回了哪；没改成的不能撤
	reply(`{"id":40,"m":"shell:rename","path":"/x/改 前","name":"改 后"}`, `{"id":40,"r":"/x/改 后"}`)
	sent(`"m":"rename","name":"改 后","path":"/x/改 前"`)
	reply(`{"id":41,"m":"shell:undo"}`, `{"id":41,"r":[{"from":"/x/改 后","to":"/x/改 前"}]}`)
	sent(`"m":"rename","name":"改 前","path":"/x/改 后"`)
	reply(`{"id":42,"m":"shell:rename","path":"/x/a","name":"重名"}`, `{"e":"这里已经有「重名」了","id":42}`)
	reply(`{"id":43,"m":"shell:rename","path":"/旧的","name":"b"}`, `{"e":"那台上跑着的 deck 还是旧的`)
	if m.files.CanUndo() {
		t.Fatal("没改成，没什么可撤的")
	}
	// 新建的也能撤
	reply(`{"id":10,"m":"shell:create","path":"/x","name":"新","folder":true}`, `{"id":10,"r":"/x/新"}`)
	sent(`"folder":true`)
	sent(`"name":"新"`)
	reply(`{"id":11,"m":"shell:undo"}`, `{"id":11,"r":null}`)
	sent(`"m":"trash","srcs":["/x/新"]`)
	reply(`{"id":9,"m":"shell:undo"}`, `{"id":9,"r":null}`) // 没有了，什么也不做
	h.FromMain([]byte(`{"m":"x"}`))                         // 让冒充的 bridge 自己结束，等它写完，临时目录才删得掉
	testkit.Eventually(t, "冒充的 bridge 结束", func() bool { return m.bridge.Ready() == nil })
}
