package main

import (
	"encoding/json"
	"testing"
	"time"

	"deckweb/shell/prefs"
)

func TestRunning(t *testing.T) {
	for _, c := range []struct {
		name, info string
		heard      bool // 刚有输出
		want       bool
	}{
		{"停在提示符上", `"busy":false`, true, false},
		{"claude 打开着没干活", `"busy":true,"fg":"claude","keys":true,"status":"idle"`, true, false},
		{"claude 在干活，一时没输出", `"busy":true,"fg":"claude","keys":true,"status":"working"`, false, true},
		{"claude 停下来等审批", `"busy":true,"fg":"claude","keys":true,"status":"blocked"`, true, false},
		{"codex 做完了", `"busy":true,"fg":"codex","keys":true,"status":"done"`, true, false},
		{"claude -p", `"busy":true,"fg":"claude"`, false, true},
		{"不报状态的智能体，有输出", `"busy":true,"fg":"aider","keys":true`, true, true},
		{"不报状态的智能体，没输出", `"busy":true,"fg":"aider","keys":true`, false, false},
		{"没输出的普通命令", `"busy":true,"fg":"sleep"`, false, true},
		{"开着的 vim", `"busy":true,"fg":"vim","keys":true`, false, true},
		{"bash 在跑脚本", `"busy":true,"fg":"bash"`, false, true},
		{"里面又开了个 bash，没干活", `"busy":true,"fg":"bash","keys":true`, true, false},
	} {
		s := &Sessions{onChange: func() {}}
		s.Add(1, "/w", "/w")
		if c.heard {
			s.list[0].heard = time.Now()
		}
		var info SessionInfo
		if err := json.Unmarshal([]byte(`{"sid":1,"alive":true,`+c.info+`}`), &info); err != nil {
			t.Fatal(err)
		}
		s.Update([]SessionInfo{info})
		if got := s.List()[0].Run; got != c.want {
			t.Errorf("%s：得到 %v", c.name, got)
		}
	}
}

// 空终端不列在右下角入口里；有事找人的、秘书和工人的照样列
func TestVacant(t *testing.T) {
	for _, c := range []struct {
		name, info, role string
		alert, want      bool
	}{
		{"空的", `"empty":true`, "", false, true},
		{"里面又开了个 bash", `"busy":true,"fg":"bash","keys":true,"empty":true`, "", false, true},
		{"空了，做完的事还没看", `"empty":true`, "", true, false},
		{"claude 开着没干活", `"busy":true,"fg":"claude","keys":true,"status":"idle"`, "", false, false},
		{"claude 挂起了", `"busy":false`, "", false, false},
		{"工人", `"empty":true`, "worker", false, false},
	} {
		s := &Sessions{onChange: func() {}}
		s.AddCrew(1, "/w", "/w", c.role)
		var info SessionInfo
		if err := json.Unmarshal([]byte(`{"sid":1,"alive":true,`+c.info+`}`), &info); err != nil {
			t.Fatal(err)
		}
		s.Update([]SessionInfo{info})
		if c.alert {
			s.Signal(1, Alert{Kind: kindDone})
		}
		if got := s.List()[0].Empty; got != c.want {
			t.Errorf("%s：得到 %v", c.name, got)
		}
	}
}

// 程序报的状态一变就马上去问，不等下一次轮询；这条不用转给页面
func TestHubAsksWhenStatusChanges(t *testing.T) {
	_, m := newHub(nil, &fakeDesktop{}, &prefs.Settings{})
	m.fromBridge([]byte(`{"t":"status","sid":7}`))
	m.fromBridge([]byte(`{"t":"status","sid":7}`)) // 连着来也不会卡住
	select {
	case <-m.stale:
	default:
		t.Fatal("没去问")
	}
}
