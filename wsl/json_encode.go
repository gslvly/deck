package main

import (
	"bytes"
	"encoding/json"
	"strings"
)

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
