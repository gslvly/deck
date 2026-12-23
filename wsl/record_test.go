package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// attached 接上去，返回补的那一段
func attached(t *testing.T, r *record, at int64) attachResult {
	t.Helper()
	var out bytes.Buffer
	r.Attach(NewSender(&out, nil), json.RawMessage("1"), at, 80, 24)
	r.to = nil
	var m struct{ R attachResult }
	if err := json.Unmarshal(bytes.TrimPrefix(out.Bytes(), []byte(frameMark)), &m); err != nil {
		t.Fatal(err)
	}
	return m.R
}

func TestRecordReplay(t *testing.T) {
	r := &record{sid: 1, keep: 10}
	r.Add([]byte("你好\n"))
	r.Add([]byte("abc"))
	if a := attached(t, r, 7); a.Reset || a.Data != "abc" || a.At != 10 {
		t.Errorf("只差一段：%+v", a)
	}
	if a := attached(t, r, 10); a.Reset || a.Data != "" {
		t.Errorf("什么都没差：%+v", a)
	}
	for _, at := range []int64{0, 11} {
		if a := attached(t, r, at); !a.Reset || a.Data != "你好\nabc" || a.Cols != 80 || a.Rows != 24 {
			t.Errorf("从头来（%d）：%+v", at, a)
		}
	}

	// 开头剪掉以后，开过的模式要补上，关掉的不补
	r = &record{sid: 1, keep: 100}
	r.Add([]byte("\x1b[?1049h\x1b[?1000;1006h\x1b[?25l\x1b[?1000l\x1b[>1u"))
	line := strings.Repeat("x", 98) + "\n"
	for range trimSlack/len(line) + 2 {
		r.Add([]byte(line))
	}
	if len(r.buf) > r.keep+trimSlack {
		t.Fatalf("留多了：%d", len(r.buf))
	}
	a := attached(t, r, 5)
	const want = "\x1b[?1049h\x1b[?1006h\x1b[?25l\x1b[>1u"
	if rest, ok := strings.CutPrefix(a.Data, want); !a.Reset || !ok || !strings.HasPrefix(rest, "xx") || !strings.HasSuffix(rest, line) {
		t.Errorf("超出缓存：%+q", a.Data[:min(80, len(a.Data))])
	}
	if a.At != r.total {
		t.Errorf("位置不对：%d %d", a.At, r.total)
	}
}

func TestCleanCut(t *testing.T) {
	for _, c := range []struct {
		in   string
		from int
		want string
	}{
		{"abc\ndef", 1, "def"},
		{"ab\x1b[31mred\n", 1, "\x1b[31mred\n"},
		{"\x1b[31mred\nnext", 2, "next"}, // 落在序列中间，跳过它
		{"你好", 1, "好"},
		{"ab", 1, "b"},
	} {
		if got := c.in[cleanCut([]byte(c.in), c.from):]; got != c.want {
			t.Errorf("%q 从 %d：%q，应为 %q", c.in, c.from, got, c.want)
		}
	}
}

func TestModes(t *testing.T) {
	for in, want := range map[string]string{
		"\x1b[?2004h\x1b[?1h":            "\x1b[?2004h\x1b[?1h",
		"\x1b[?25l\x1b[?25h\x1b[?7h":     "",
		"\x1b[?1049h\x1b[?1049l":         "",
		"\x1b[>1u\x1b[>5u\x1b[<u":        "\x1b[>1u",
		"\x1b[>1u\x1b[<9u":               "",
		"\x1b[?1049h\x1bc\x1b[?1002;25l": "\x1b[?25l",
	} {
		var m modes
		m.Scan([]byte(in))
		if got := m.String(); got != want {
			t.Errorf("%q：%q，应为 %q", in, got, want)
		}
	}
}

func TestPendingAlerts(t *testing.T) {
	var p pending
	kinds := func() string {
		s := ""
		for _, e := range p.List() {
			s += e.Kind[:1] + e.Tool
		}
		return s
	}
	add := func(kind, tool string) { p.Add(signalEvent{Kind: kind, Tool: tool}) }
	step := func(want string) {
		t.Helper()
		if got := kinds(); got != want {
			t.Errorf("得到 %q，应为 %q", got, want)
		}
	}
	add("done", "1")
	add("done", "2")
	step("d2")
	p.Resolve()
	step("d2") // 「已完成」不算等审批
	add("approval", "1")
	add("approval", "2")
	step("a1a2")
	add("done", "3")
	step("d3")
	add("approval", "4")
	p.Resolve()
	step("")
	for range maxPending + 5 {
		add("approval", "")
	}
	if len(p.List()) != maxPending {
		t.Errorf("留了 %d 条", len(p.List()))
	}
	p.Clear()
	step("")
	for in, want := range map[string]bool{"1": true, "\x1b": true, "\x1b\r": true, "\x1b[I": false, "\x1b]11;rgb:0/0/0\x1b\\": false, "": false} {
		if byUser(in) != want {
			t.Errorf("%q 是不是用户的操作：%v", in, !want)
		}
	}
}
