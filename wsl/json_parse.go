package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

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
