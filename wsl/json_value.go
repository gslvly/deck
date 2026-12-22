package main

import "strconv"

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
