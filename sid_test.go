package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestField(t *testing.T) {
	for _, c := range []struct{ line, key, want string }{
		{`{"t":"data","sid":7,"d":"x"}`, "sid", "7"},
		{`{"d":"\"sid\":9,\\","sid":7}`, "sid", "7"},
		{`{"a":{"sid":1,"s":"}"},"b":[{"sid":2},"]"], "sid" : 7 }`, "sid", "7"},
		{`{"r":{"sid":1}}`, "sid", ""},
		{`{"sid":7}`, "si", ""},
		{`{"at":"ssh:\/\/me@h","x":1}`, "at", `"ssh:\/\/me@h"`},
		{`{"ok":true,"at":12}`, "at", "12"},
		{`{}`, "sid", ""}, {``, "sid", ""}, {`{"sid`, "sid", ""}, {`{"sid":`, "sid", ""}, {`{"a":"b\`, "sid", ""},
	} {
		from, to, _ := field([]byte(c.line), c.key)
		if got := c.line[from:to]; got != c.want {
			t.Errorf("%s 里的 %s：得到 %q，应为 %q", c.line, c.key, got, c.want)
		}
	}
}

func TestSlots(t *testing.T) {
	for _, sid := range []int{1, 42, sidStride - 1} {
		for _, s := range []slot{0, 1, 30} {
			if slot, raw := splitSid(s.out(sid)); slot != s || raw != sid {
				t.Fatal(s, sid, slot, raw)
			}
		}
	}
	line := `{"t":"data","sid":7,"d":"\"sid\":7 中","at":99}`
	if got := string(slot(0).outLine([]byte(line))); got != line {
		t.Fatal("本机的不用动", got)
	}
	if got := string(slot(2).outLine([]byte(line))); got != `{"t":"data","sid":2000007,"d":"\"sid\":7 中","at":99}` {
		t.Fatal(got)
	}
	if got := string(stamp([]byte(`{"t":"fs","path":"/a}"}`), `ssh://a"b`)); got != `{"t":"fs","path":"/a}","at":"ssh://a\"b"}` {
		t.Fatal(got)
	}
}

// 机器的 at 不能带给 bridge，它的 at 是数字，读到字符串会整行丢掉；attach 自己的 at 要留着。
func TestToBridge(t *testing.T) {
	for _, c := range []struct {
		line string
		sid  int
		want string
	}{
		{`{"id":1,"m":"list","at":"ssh://h","path":"/"}`, 0, `{"id":1,"m":"list","at":0,"path":"/"}`},
		{`{"id":1,"m":"list","at":"","path":"/"}`, 0, `{"id":1,"m":"list","at":0,"path":"/"}`},
		{`{"id":1,"m":"list","path":"/"}`, 0, `{"id":1,"m":"list","path":"/"}`},
		{`{"m":"attach","sid":2000003,"at":55}`, 3, `{"m":"attach","sid":3,"at":55}`},
	} {
		var r request
		if err := json.Unmarshal([]byte(c.line), &r); err != nil {
			t.Fatal(c.line, err)
		}
		if got := string(toBridge([]byte(c.line), c.sid)); got != c.want {
			t.Errorf("得到 %s，应为 %s", got, c.want)
		}
	}
}

// 输出是最热的路：换编号只抄一遍，不解析内容。
func TestOutLineIsCheap(t *testing.T) {
	line := []byte(`{"t":"data","sid":7,"d":"` + strings.Repeat(`\u001b[31mx\"`, 5000) + `"}`)
	if n := testing.AllocsPerRun(100, func() { slot(1).outLine(line) }); n > 3 {
		t.Fatal("分配了", n, "次")
	}
}

func BenchmarkOutLine(b *testing.B) {
	line := slotLine(32 << 10)
	b.SetBytes(int64(len(line)))
	for b.Loop() {
		slot(1).outLine(line)
	}
}

func slotLine(n int) []byte {
	return slot(0).outLine([]byte(`{"t":"data","sid":7,"d":"` + string(bytes.Repeat([]byte("x"), n)) + `"}`))
}
