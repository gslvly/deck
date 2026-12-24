package main

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
)

// 每台机器的 bridge 都从 1 开始给会话编号，会重。所以每台分一个槽（本机是 0），页面看到的是错开以后的编号。
// ui/src 里也用这个宽度，改了要一起改。
const sidStride = 1_000_000

type slot int

// out 把那头的编号换成给页面的。
func (s slot) out(sid int) int { return int(s)*sidStride + sid }

// splitSid 反过来，拆成哪个槽、那头的编号是多少。
func splitSid(sid int) (slot, int) { return slot(sid / sidStride), sid % sidStride }

// outLine 换掉一行事件或回应里的 sid。输出可能很多，只看到 sid 为止，不整行解析；本机的原样返回。
func (s slot) outLine(line []byte) []byte {
	if s == 0 {
		return line
	}
	return setField(line, "sid", strconv.AppendInt(nil, int64(s.out(readSid(line))), 10))
}

// readSid 取出一行里的会话编号，没有就是 0。
func readSid(line []byte) int {
	from, to, _ := field(line, "sid")
	sid, _ := strconv.Atoi(string(line[from:to]))
	return sid
}

// field 找出 line 这个 JSON 对象最外层的 key，返回它的值从哪到哪。找到就停，后面多长都不看。
func field(line []byte, key string) (from, to int, ok bool) {
	i := bytes.IndexByte(line, '{') + 1
	for i > 0 && i < len(line) {
		if line[i] != '"' { // 空白和逗号
			if line[i] == '}' {
				break
			}
			i++
			continue
		}
		end := valueEnd(line, i)
		name := line[i:end]
		for i = end; i < len(line) && (line[i] == ':' || isSpace(line[i])); i++ {
		}
		end = valueEnd(line, i)
		if len(name) == len(key)+2 && string(name[1:len(name)-1]) == key {
			return i, end, true
		}
		i = end
	}
	return 0, 0, false
}

// valueEnd 是从 i 开始的那个值到哪结束。
func valueEnd(line []byte, i int) int {
	depth := 0
	for i < len(line) {
		switch c := line[i]; {
		case c == '"':
			i = stringEnd(line, i)
			if depth == 0 {
				return i
			}
			continue
		case c == '{' || c == '[':
			depth++
		case depth == 0 && (c == ',' || c == '}' || c == ']' || isSpace(c)): // 数字、true、null
			return i
		case c == '}' || c == ']':
			if depth--; depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return i
}

func stringEnd(line []byte, i int) int {
	for i++; i < len(line); i++ {
		n := bytes.IndexAny(line[i:], `"\`)
		if n < 0 {
			break
		}
		if i += n; line[i] == '"' {
			return i + 1
		}
		i++ // 跳过反斜杠后面那个
	}
	return len(line)
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// setField 换掉最外层 key 的值；没有这个 key 就原样返回。
func setField(line []byte, key string, value []byte) []byte {
	from, to, ok := field(line, key)
	if !ok {
		return line
	}
	return slices.Concat(line[:from], value, line[to:])
}

// stamp 在一条事件最后加上是哪台机器的。
func stamp(line []byte, at string) []byte {
	end := bytes.LastIndexByte(line, '}')
	if end < 0 {
		return line
	}
	return slices.Concat(line[:end], []byte(`,"at":`), mustJSON(at), line[end:])
}

// machineAt 是请求里的 at：哪台机器。attach 的 at 是数字，说的是输出到哪了，不是机器。
type machineAt string

func (a *machineAt) UnmarshalJSON(raw []byte) error {
	if raw[0] != '"' {
		return nil
	}
	return json.Unmarshal(raw, (*string)(a))
}

// toBridge 把页面的一行改成那头认得的：编号换回去，机器的 at 去掉（那头的 at 是数字，写成字符串整行都读不了）。
func toBridge(line []byte, sid int) []byte {
	if sid != 0 {
		return setField(line, "sid", strconv.AppendInt(nil, int64(sid), 10))
	}
	if from, _, ok := field(line, "at"); ok && line[from] == '"' {
		return setField(line, "at", []byte("0"))
	}
	return line
}
