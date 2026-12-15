package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type jsonKind int

const (
	jsonNull jsonKind = iota
	jsonBool
	jsonNumber
	jsonString
	jsonArray
	jsonObject
)

type jsonStyle struct {
	indent            string
	newline           string
	colonSep          string
	compactAfterComma string
	compact           bool
}

func defaultJSONStyle() jsonStyle {
	return jsonStyle{
		indent:            "  ",
		newline:           "\n",
		colonSep:          ": ",
		compactAfterComma: " ",
		compact:           false,
	}
}

type jsonDoc struct {
	leading  []byte
	root     *jsonValue
	trailing []byte
	style    jsonStyle
}

func newEmptyJSONDoc() *jsonDoc {
	return &jsonDoc{
		root:     newJSONObject(),
		trailing: []byte("\n"),
		style:    defaultJSONStyle(),
	}
}

type jsonValue struct {
	kind    jsonKind
	raw     []byte
	dirty   bool
	obj     *orderedObject
	arr     *orderedArray
	str     string
	num     string
	boolean bool
}

type orderedMember struct {
	leadWS  []byte
	rawKey  []byte // nil for newly added members
	key     string
	colonWS []byte
	val     *jsonValue
	afterWS []byte
}

type orderedObject struct {
	members           []orderedMember
	closeWS           []byte
	hasCloseWS        bool
	origFirstHadSpace bool
}

type orderedElement struct {
	leadWS     []byte
	val        *jsonValue
	afterWS    []byte
	fromSource bool
}

type orderedArray struct {
	elems             []orderedElement
	closeWS           []byte
	hasCloseWS        bool
	origFirstHadSpace bool
}

func newJSONObject() *jsonValue {
	return &jsonValue{
		kind:  jsonObject,
		dirty: true,
		obj:   &orderedObject{},
	}
}

func newJSONArray(elems []orderedElement) *jsonValue {
	return &jsonValue{
		kind:  jsonArray,
		dirty: true,
		arr:   &orderedArray{elems: elems},
	}
}

func newJSONString(s string) *jsonValue {
	return &jsonValue{
		kind:  jsonString,
		dirty: true,
		str:   s,
	}
}

func newJSONInt(n int) *jsonValue {
	return &jsonValue{
		kind:  jsonNumber,
		dirty: true,
		num:   strconv.Itoa(n),
	}
}

func (v *jsonValue) isDirty() bool {
	if v.dirty || len(v.raw) == 0 {
		return true
	}
	switch v.kind {
	case jsonObject:
		for _, m := range v.obj.members {
			if m.val.isDirty() {
				return true
			}
		}
	case jsonArray:
		for _, el := range v.arr.elems {
			if el.val.isDirty() {
				return true
			}
		}
	}
	return false
}

func (v *jsonValue) objLen() int {
	if v == nil || v.kind != jsonObject || v.obj == nil {
		return 0
	}
	return len(v.obj.members)
}

func (v *jsonValue) getMember(key string) (*jsonValue, bool) {
	if v == nil || v.kind != jsonObject || v.obj == nil {
		return nil, false
	}
	for i := len(v.obj.members) - 1; i >= 0; i-- {
		if v.obj.members[i].key == key {
			return v.obj.members[i].val, true
		}
	}
	return nil, false
}

func (v *jsonValue) getString(key string) (string, bool) {
	m, ok := v.getMember(key)
	if !ok || m == nil || m.kind != jsonString {
		return "", false
	}
	return m.str, true
}

func (v *jsonValue) getArray(key string) (*jsonValue, bool) {
	m, ok := v.getMember(key)
	if !ok || m == nil || m.kind != jsonArray {
		return nil, false
	}
	return m, true
}

func (v *jsonValue) setMember(key string, val *jsonValue) {
	for i := len(v.obj.members) - 1; i >= 0; i-- {
		if v.obj.members[i].key == key {
			v.obj.members[i].val = val
			v.dirty = true
			return
		}
	}
	v.obj.members = append(v.obj.members, orderedMember{
		key: key,
		val: val,
	})
	v.dirty = true
}

func (v *jsonValue) deleteMember(key string) bool {
	if v == nil || v.kind != jsonObject || v.obj == nil {
		return false
	}
	removed := false
	out := make([]orderedMember, 0, len(v.obj.members))
	for _, m := range v.obj.members {
		if m.key == key {
			removed = true
			continue
		}
		out = append(out, m)
	}
	if removed {
		v.obj.members = out
		v.dirty = true
	}
	return removed
}

func (v *jsonValue) intValue() (int, bool) {
	if v == nil || v.kind != jsonNumber {
		return 0, false
	}
	if i, err := strconv.Atoi(v.num); err == nil {
		return i, true
	}
	if f, err := strconv.ParseFloat(v.num, 64); err == nil && float64(int(f)) == f {
		return int(f), true
	}
	return 0, false
}

// parseJSONObjectDoc parses a JSON document whose root value must be a JSON object,
// preserving member order, raw source slices, and formatting style.
func parseJSONObjectDoc(data []byte) (*jsonDoc, error) {
	p := &jsonParser{data: data}
	leading := p.consumeWS()
	if p.pos >= len(p.data) {
		return nil, errors.New("空的 JSON 文档")
	}
	root, err := p.parseValue(0)
	if err != nil {
		return nil, err
	}
	trailing := p.consumeWS()
	if p.pos != len(p.data) {
		return nil, errors.New("JSON 末尾存在多余内容")
	}
	if root.kind != jsonObject {
		return nil, errors.New("根节点必须是 JSON 对象")
	}
	return &jsonDoc{
		leading:  leading,
		root:     root,
		trailing: trailing,
		style:    detectJSONStyle(data, root),
	}, nil
}

const maxJSONNestingDepth = 10000

type jsonParser struct {
	data []byte
	pos  int
}

func isJSONSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

func (p *jsonParser) consumeWS() []byte {
	start := p.pos
	for p.pos < len(p.data) && isJSONSpace(p.data[p.pos]) {
		p.pos++
	}
	return p.data[start:p.pos]
}

func (p *jsonParser) parseValue(depth int) (*jsonValue, error) {
	if depth > maxJSONNestingDepth {
		return nil, errors.New("JSON 嵌套层级过深")
	}
	if p.pos >= len(p.data) {
		return nil, errors.New("意外的 JSON 结束")
	}
	start := p.pos
	var (
		val *jsonValue
		err error
	)
	switch p.data[p.pos] {
	case '{':
		val, err = p.parseObject(depth)
	case '[':
		val, err = p.parseArray(depth)
	case '"':
		var s string
		s, _, err = p.parseString()
		if err == nil {
			val = &jsonValue{kind: jsonString, str: s}
		}
	case 't':
		if bytes.HasPrefix(p.data[p.pos:], []byte("true")) {
			p.pos += 4
			val = &jsonValue{kind: jsonBool, boolean: true}
		} else {
			err = fmt.Errorf("位置 %d 处非法字面量", p.pos)
		}
	case 'f':
		if bytes.HasPrefix(p.data[p.pos:], []byte("false")) {
			p.pos += 5
			val = &jsonValue{kind: jsonBool, boolean: false}
		} else {
			err = fmt.Errorf("位置 %d 处非法字面量", p.pos)
		}
	case 'n':
		if bytes.HasPrefix(p.data[p.pos:], []byte("null")) {
			p.pos += 4
			val = &jsonValue{kind: jsonNull}
		} else {
			err = fmt.Errorf("位置 %d 处非法字面量", p.pos)
		}
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		var num string
		num, err = p.parseNumber()
		if err == nil {
			val = &jsonValue{kind: jsonNumber, num: num}
		}
	default:
		err = fmt.Errorf("位置 %d 处非法字符 %q", p.pos, p.data[p.pos])
	}
	if err != nil {
		return nil, err
	}
	val.raw = p.data[start:p.pos]
	return val, nil
}

func (p *jsonParser) parseObject(depth int) (*jsonValue, error) {
	p.pos++ // skip '{'
	ws0 := p.consumeWS()
	obj := &orderedObject{}
	if p.pos >= len(p.data) {
		return nil, errors.New("JSON 对象未闭合")
	}
	if p.data[p.pos] == '}' {
		p.pos++
		obj.closeWS = ws0
		obj.hasCloseWS = bytes.ContainsRune(ws0, '\n')
		return &jsonValue{kind: jsonObject, obj: obj}, nil
	}
	obj.origFirstHadSpace = len(ws0) > 0 && !bytes.ContainsRune(ws0, '\n')

	leadWS := ws0
	for {
		if p.pos >= len(p.data) || p.data[p.pos] != '"' {
			return nil, fmt.Errorf("位置 %d 处期望对象键名字符串", p.pos)
		}
		key, rawKey, err := p.parseString()
		if err != nil {
			return nil, err
		}
		colonStart := p.pos
		p.consumeWS()
		if p.pos >= len(p.data) || p.data[p.pos] != ':' {
			return nil, fmt.Errorf("位置 %d 处期望 ':'", p.pos)
		}
		p.pos++
		p.consumeWS()
		colonWS := p.data[colonStart:p.pos]

		val, err := p.parseValue(depth + 1)
		if err != nil {
			return nil, err
		}
		afterWS := p.consumeWS()
		if p.pos >= len(p.data) {
			return nil, errors.New("JSON 对象未闭合")
		}
		switch p.data[p.pos] {
		case ',':
			obj.members = append(obj.members, orderedMember{
				leadWS:  leadWS,
				rawKey:  rawKey,
				key:     key,
				colonWS: colonWS,
				val:     val,
				afterWS: afterWS,
			})
			p.pos++
			leadWS = p.consumeWS()
		case '}':
			obj.members = append(obj.members, orderedMember{
				leadWS:  leadWS,
				rawKey:  rawKey,
				key:     key,
				colonWS: colonWS,
				val:     val,
			})
			obj.closeWS = afterWS
			obj.hasCloseWS = true
			p.pos++
			return &jsonValue{kind: jsonObject, obj: obj}, nil
		default:
			return nil, fmt.Errorf("位置 %d 处期望 ',' 或 '}'", p.pos)
		}
	}
}

func (p *jsonParser) parseArray(depth int) (*jsonValue, error) {
	p.pos++ // skip '['
	ws0 := p.consumeWS()
	arr := &orderedArray{}
	if p.pos >= len(p.data) {
		return nil, errors.New("JSON 数组未闭合")
	}
	if p.data[p.pos] == ']' {
		p.pos++
		arr.closeWS = ws0
		arr.hasCloseWS = bytes.ContainsRune(ws0, '\n')
		return &jsonValue{kind: jsonArray, arr: arr}, nil
	}
	arr.origFirstHadSpace = len(ws0) > 0 && !bytes.ContainsRune(ws0, '\n')

	leadWS := ws0
	for {
		val, err := p.parseValue(depth + 1)
		if err != nil {
			return nil, err
		}
		afterWS := p.consumeWS()
		if p.pos >= len(p.data) {
			return nil, errors.New("JSON 数组未闭合")
		}
		switch p.data[p.pos] {
		case ',':
			arr.elems = append(arr.elems, orderedElement{
				leadWS:     leadWS,
				val:        val,
				afterWS:    afterWS,
				fromSource: true,
			})
			p.pos++
			leadWS = p.consumeWS()
		case ']':
			arr.elems = append(arr.elems, orderedElement{
				leadWS:     leadWS,
				val:        val,
				fromSource: true,
			})
			arr.closeWS = afterWS
			arr.hasCloseWS = true
			p.pos++
			return &jsonValue{kind: jsonArray, arr: arr}, nil
		default:
			return nil, fmt.Errorf("位置 %d 处期望 ',' 或 ']'", p.pos)
		}
	}
}

func (p *jsonParser) parseString() (string, []byte, error) {
	start := p.pos
	p.pos++ // skip opening '"'
	for p.pos < len(p.data) {
		c := p.data[p.pos]
		if c == '"' {
			p.pos++
			raw := p.data[start:p.pos]
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return "", nil, err
			}
			return s, raw, nil
		}
		if c == '\\' {
			p.pos += 2
			if p.pos > len(p.data) {
				return "", nil, errors.New("JSON 字符串转义未完成")
			}
			continue
		}
		if c < 0x20 {
			return "", nil, fmt.Errorf("位置 %d 处字符串包含非法控制字符", p.pos)
		}
		p.pos++
	}
	return "", nil, errors.New("JSON 字符串未闭合")
}

func (p *jsonParser) parseNumber() (string, error) {
	start := p.pos
	if p.pos < len(p.data) && p.data[p.pos] == '-' {
		p.pos++
	}
	if p.pos >= len(p.data) {
		return "", fmt.Errorf("位置 %d 处非法数字", start)
	}
	if p.data[p.pos] == '0' {
		p.pos++
	} else if p.data[p.pos] >= '1' && p.data[p.pos] <= '9' {
		p.pos++
		for p.pos < len(p.data) && p.data[p.pos] >= '0' && p.data[p.pos] <= '9' {
			p.pos++
		}
	} else {
		return "", fmt.Errorf("位置 %d 处非法数字", start)
	}
	if p.pos < len(p.data) && p.data[p.pos] == '.' {
		p.pos++
		fracStart := p.pos
		for p.pos < len(p.data) && p.data[p.pos] >= '0' && p.data[p.pos] <= '9' {
			p.pos++
		}
		if p.pos == fracStart {
			return "", fmt.Errorf("位置 %d 处非法小数", start)
		}
	}
	if p.pos < len(p.data) && (p.data[p.pos] == 'e' || p.data[p.pos] == 'E') {
		p.pos++
		if p.pos < len(p.data) && (p.data[p.pos] == '+' || p.data[p.pos] == '-') {
			p.pos++
		}
		expStart := p.pos
		for p.pos < len(p.data) && p.data[p.pos] >= '0' && p.data[p.pos] <= '9' {
			p.pos++
		}
		if p.pos == expStart {
			return "", fmt.Errorf("位置 %d 处非法指数", start)
		}
	}
	return string(p.data[start:p.pos]), nil
}

func extractLineIndent(ws []byte) (string, bool) {
	idx := bytes.LastIndexByte(ws, '\n')
	if idx < 0 {
		return "", false
	}
	return string(ws[idx+1:]), true
}

func detectJSONStyle(data []byte, root *jsonValue) jsonStyle {
	st := defaultJSONStyle()
	if bytes.Contains(data, []byte("\r\n")) {
		st.newline = "\r\n"
	}
	if root == nil || root.kind != jsonObject || root.obj == nil {
		return st
	}
	if len(root.obj.members) > 0 && !bytes.ContainsRune(root.raw, '\n') {
		st.compact = true
	}

	if cs, ok := findColonSep(root); ok {
		st.colonSep = cs
	}

	if st.compact {
		if sep, ok := findCompactAfterComma(root); ok {
			st.compactAfterComma = sep
		} else if st.colonSep == ":" {
			st.compactAfterComma = ""
		} else {
			st.compactAfterComma = " "
		}
	} else {
		if ind, ok := findIndentUnit(root); ok {
			st.indent = ind
		}
	}
	return st
}

func findColonSep(v *jsonValue) (string, bool) {
	switch v.kind {
	case jsonObject:
		for _, m := range v.obj.members {
			if len(m.colonWS) > 0 {
				cs := string(m.colonWS)
				if cs == ":" || cs == ": " || cs == " : " {
					return cs, true
				}
				return ": ", true
			}
		}
		for _, m := range v.obj.members {
			if cs, ok := findColonSep(m.val); ok {
				return cs, true
			}
		}
	case jsonArray:
		for _, el := range v.arr.elems {
			if cs, ok := findColonSep(el.val); ok {
				return cs, true
			}
		}
	}
	return "", false
}

func findCompactAfterComma(v *jsonValue) (string, bool) {
	switch v.kind {
	case jsonObject:
		if len(v.obj.members) >= 2 {
			lead := v.obj.members[1].leadWS
			if !bytes.ContainsRune(lead, '\n') {
				return string(lead), true
			}
		}
		for _, m := range v.obj.members {
			if sep, ok := findCompactAfterComma(m.val); ok {
				return sep, true
			}
		}
	case jsonArray:
		if len(v.arr.elems) >= 2 {
			lead := v.arr.elems[1].leadWS
			if !bytes.ContainsRune(lead, '\n') {
				return string(lead), true
			}
		}
		for _, el := range v.arr.elems {
			if sep, ok := findCompactAfterComma(el.val); ok {
				return sep, true
			}
		}
	}
	return "", false
}

func findIndentUnit(root *jsonValue) (string, bool) {
	// Prefer depth-1 members of the root object.
	for _, m := range root.obj.members {
		if ind, ok := extractLineIndent(m.leadWS); ok && ind != "" {
			return ind, true
		}
	}
	return findNestedIndentUnit(root, 0)
}

func findNestedIndentUnit(v *jsonValue, depth int) (string, bool) {
	switch v.kind {
	case jsonObject:
		childDepth := depth + 1
		for _, m := range v.obj.members {
			if ind, ok := extractLineIndent(m.leadWS); ok && ind != "" {
				if unit, ok := splitIndentUnit(ind, childDepth); ok {
					return unit, true
				}
			}
		}
		for _, m := range v.obj.members {
			if unit, ok := findNestedIndentUnit(m.val, childDepth); ok {
				return unit, true
			}
		}
	case jsonArray:
		childDepth := depth + 1
		for _, el := range v.arr.elems {
			if ind, ok := extractLineIndent(el.leadWS); ok && ind != "" {
				if unit, ok := splitIndentUnit(ind, childDepth); ok {
					return unit, true
				}
			}
		}
		for _, el := range v.arr.elems {
			if unit, ok := findNestedIndentUnit(el.val, childDepth); ok {
				return unit, true
			}
		}
	}
	return "", false
}

func splitIndentUnit(ind string, depth int) (string, bool) {
	if depth <= 1 {
		return ind, ind != ""
	}
	if len(ind)%depth != 0 {
		return "", false
	}
	unit := ind[:len(ind)/depth]
	if strings.Repeat(unit, depth) == ind {
		return unit, true
	}
	return "", false
}

func (d *jsonDoc) encode() []byte {
	var buf bytes.Buffer
	buf.Write(d.leading)
	writeJSONValue(&buf, d.root, 0, d.style)
	buf.Write(d.trailing)
	return buf.Bytes()
}

func writeJSONValue(buf *bytes.Buffer, v *jsonValue, depth int, style jsonStyle) {
	if !v.isDirty() {
		buf.Write(v.raw)
		return
	}
	switch v.kind {
	case jsonNull:
		buf.WriteString("null")
	case jsonBool:
		if v.boolean {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case jsonNumber:
		buf.WriteString(v.num)
	case jsonString:
		writeJSONString(buf, v.str)
	case jsonObject:
		writeJSONObject(buf, v, depth, style)
	case jsonArray:
		writeJSONArray(buf, v, depth, style)
	}
}

func writeJSONString(buf *bytes.Buffer, s string) {
	var tmp bytes.Buffer
	enc := json.NewEncoder(&tmp)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	b := tmp.Bytes()
	if len(b) > 0 && b[len(b)-1] == '\n' {
		b = b[:len(b)-1]
	}
	buf.Write(b)
}

func writeJSONObject(buf *bytes.Buffer, v *jsonValue, depth int, style jsonStyle) {
	obj := v.obj
	if len(obj.members) == 0 {
		buf.WriteString("{}")
		return
	}

	hasExisting := false
	existingHasNL := false
	existingIndent := ""
	for _, m := range obj.members {
		if m.rawKey != nil {
			hasExisting = true
			if ind, ok := extractLineIndent(m.leadWS); ok {
				existingHasNL = true
				if existingIndent == "" {
					existingIndent = ind
				}
			}
		}
	}

	objCompact := style.compact
	if hasExisting {
		objCompact = !existingHasNL && !(obj.hasCloseWS && bytes.ContainsRune(obj.closeWS, '\n'))
	}

	childStyle := style
	if objCompact {
		childStyle.compact = true
	}

	newLeadIndent := existingIndent
	if newLeadIndent == "" {
		newLeadIndent = strings.Repeat(style.indent, depth+1)
	}

	buf.WriteByte('{')
	for i, m := range obj.members {
		if i > 0 {
			buf.WriteByte(',')
		}
		if m.rawKey != nil {
			lead := m.leadWS
			if i == 0 && objCompact && len(lead) > 0 && !bytes.ContainsRune(lead, '\n') && !obj.origFirstHadSpace {
				lead = nil
			}
			buf.Write(lead)
			buf.Write(m.rawKey)
			buf.Write(m.colonWS)
		} else {
			if objCompact {
				if i > 0 {
					buf.WriteString(style.compactAfterComma)
				}
			} else {
				buf.WriteString(style.newline)
				buf.WriteString(newLeadIndent)
			}
			writeJSONString(buf, m.key)
			buf.WriteString(style.colonSep)
		}
		writeJSONValue(buf, m.val, depth+1, childStyle)
		buf.Write(m.afterWS)
	}

	if obj.hasCloseWS {
		buf.Write(obj.closeWS)
	} else if !objCompact {
		buf.WriteString(style.newline)
		buf.WriteString(strings.Repeat(style.indent, depth))
	}
	buf.WriteByte('}')
}

func writeJSONArray(buf *bytes.Buffer, v *jsonValue, depth int, style jsonStyle) {
	arr := v.arr
	if len(arr.elems) == 0 {
		buf.WriteString("[]")
		return
	}

	hasExisting := false
	existingHasNL := false
	existingIndent := ""
	for _, el := range arr.elems {
		if el.fromSource {
			hasExisting = true
			if ind, ok := extractLineIndent(el.leadWS); ok {
				existingHasNL = true
				if existingIndent == "" {
					existingIndent = ind
				}
			}
		}
	}

	arrCompact := style.compact
	if hasExisting {
		arrCompact = !existingHasNL && !(arr.hasCloseWS && bytes.ContainsRune(arr.closeWS, '\n'))
	}

	childStyle := style
	if arrCompact {
		childStyle.compact = true
	}

	newLeadIndent := existingIndent
	if newLeadIndent == "" {
		newLeadIndent = strings.Repeat(style.indent, depth+1)
	}

	buf.WriteByte('[')
	for i, el := range arr.elems {
		if i > 0 {
			buf.WriteByte(',')
		}
		if el.fromSource {
			lead := el.leadWS
			if i == 0 && arrCompact && len(lead) > 0 && !bytes.ContainsRune(lead, '\n') && !arr.origFirstHadSpace {
				lead = nil
			}
			buf.Write(lead)
		} else {
			if arrCompact {
				if i > 0 {
					buf.WriteString(style.compactAfterComma)
				}
			} else {
				buf.WriteString(style.newline)
				buf.WriteString(newLeadIndent)
			}
		}
		writeJSONValue(buf, el.val, depth+1, childStyle)
		buf.Write(el.afterWS)
	}

	if arr.hasCloseWS {
		buf.Write(arr.closeWS)
	} else if !arrCompact {
		buf.WriteString(style.newline)
		buf.WriteString(strings.Repeat(style.indent, depth))
	}
	buf.WriteByte(']')
}
