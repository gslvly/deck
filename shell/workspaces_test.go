package main

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"deckweb/shell/prefs"
	"deckweb/shell/proc"
	"deckweb/shell/testkit"
)

func TestWorkspacesRemembered(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	load := func() *Workspaces { return &Workspaces{prefs.Load(file)} }
	w := load()
	if l := w.List(); l == nil || len(l) != 0 {
		t.Fatalf("一开始应该是空列表：%#v", l)
	}
	w.Add("/a")
	w.Add("/b")
	w.Add("/a")
	w.SetCurrent("/b")
	w.SetCurrent("/没有")
	w = load()
	if !reflect.DeepEqual(w.List(), []string{"/a", "/b"}) || w.Current() != "/b" {
		t.Fatalf("重新打开后不对：%v %q", w.List(), w.Current())
	}
	w.Remove("/b")
	w = load()
	if !reflect.DeepEqual(w.List(), []string{"/a"}) || w.Current() != "" {
		t.Fatalf("移除后不对：%v %q", w.List(), w.Current())
	}
}

// 用 sh 冒充 bridge：按收到的请求回应；收到 kill 就用一条事件说出来
const fakeBridge = `printf '\002{"t":"ready"}\n'
sid=0
while read -r l; do
  id=$(printf '%s' "$l" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
  case $l in
    *'"/none"'*) r='{"path":"/none","exists":false,"dir":false}' ;;
    *'"/file"'*) r='{"path":"/file","exists":true,"dir":false}' ;;
    *'"stat"'*) r='{"path":"/work","exists":true,"dir":true}' ;;
    *'"spawn"'*) sid=$((sid+1)); r='{"sid":'$sid',"cwd":"/work"}' ;;
    *'"kill"'*) printf '\002{"t":"killed %s"}\n' "$(printf '%s' "$l" | tr -dc 0-9)"; continue ;;
    *) exit ;;
  esac
  printf '\002{"id":"%s","r":%s}\n' "$id" "$r"
done`

func TestHubWorkspaces(t *testing.T) {
	main := &fakeConn{}
	settings := prefs.Load(filepath.Join(t.TempDir(), "settings.json"))
	h, m := newHub(proc.Program(func() *exec.Cmd { return exec.Command("sh", "-c", fakeBridge) }), &fakeDesktop{}, settings)
	h.AttachMain(main, map[string]any{"t": "shell"})
	h.FromMain([]byte(`{"id":1,"m":"list","path":"/x"}`))
	if !main.has(`{"e":"连接已断开","id":1}`) {
		t.Fatal("没连上时请求应该马上报错，不能一直等")
	}
	if err := m.bridge.Start(); err != nil {
		t.Fatal(err)
	}
	defer m.bridge.Send([]byte("结束"))
	wait := func(s string) { t.Helper(); testkit.Eventually(t, s, func() bool { return main.has(s) }) }

	h.FromMain([]byte(`{"id":2,"m":"shell:add","path":"/none"}`))
	wait(`"e":"没有这个文件夹：/none","id":2`)
	h.FromMain([]byte(`{"id":3,"m":"shell:add","path":"/file"}`))
	wait(`"e":"这不是文件夹：/file","id":3`)
	h.FromMain([]byte(`{"id":9,"m":"shell:add","path":"\\\\nas\\share"}`))
	wait(`"e":"打不开这个位置`)
	h.FromMain([]byte(`{"id":4,"m":"shell:add","path":"~/work/"}`))
	wait("{\"at\":\"\",\"current\":\"\",\"list\":[\"/work\"],\"t\":\"workspaces\"}\n{\"id\":4,\"r\":\"/work\"}")

	h.FromMain([]byte(`{"m":"shell:view","ws":"/work"}`))
	if m.workspaces.Current() != "/work" {
		t.Fatal("没记住当前工作台")
	}
	h.FromMain([]byte(`{"id":5,"m":"spawn","ws":"/work","cwd":"/work"}`))
	wait(`"id":5,"r"`)
	if l := m.sessions.List(); len(l) != 1 || l[0].Ws != "/work" {
		t.Fatalf("终端没归到工作台：%+v", l)
	}
	h.FromMain([]byte(`{"m":"shell:remove","path":"/work"}`))
	wait(`killed 1`)
	h.FromMain([]byte(`{"id":6,"m":"spawn","ws":"/work","cwd":"/work"}`)) // 移除时还没开好的
	wait(`"e":"工作台已移除","id":6`)
	wait(`killed 2`)
	if len(m.sessions.List()) != 0 || m.workspaces.Has("/work") {
		t.Fatal("移除后还留着终端或工作台")
	}
}

func TestParseOptions(t *testing.T) {
	o, err := parseOptions([]string{"--distro", "D", "--bridge", "/bin/deck", "--background", `C:\a b`})
	if err != nil || o.Distro != "D" || o.Folder != `C:\a b` || !o.Background {
		t.Fatalf("%+v %v", o, err)
	}
	if o, _ = parseOptions([]string{"--bridge", "/bin/deck"}); o.Folder != "" {
		t.Fatalf("没给文件夹，却得到 %q", o.Folder)
	}
}

func TestOpenCommand(t *testing.T) {
	o := Options{Distro: "Ubuntu", Bridge: "/home/me/deck"}
	if got, want := (Options{}).openCommand(`C:\Deck.exe`), `"C:\Deck.exe" "%V"`; got != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
	want := `"C:\Program Files\DeckWeb.exe" "--distro" "Ubuntu" "--bridge" "/home/me/deck" "%V"`
	if got := o.openCommand(`C:\Program Files\DeckWeb.exe`); got != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
}
