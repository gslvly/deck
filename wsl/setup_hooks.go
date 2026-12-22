package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

func getHooksObject(root *jsonValue, create bool) (*jsonValue, bool, error) {
	raw, exists := root.getMember("hooks")
	if !exists || raw == nil || raw.kind == jsonNull {
		if !create {
			return nil, false, nil
		}
		m := newJSONObject()
		root.setMember("hooks", m)
		return m, true, nil
	}
	if raw.kind != jsonObject {
		return nil, false, errors.New("settings.json 中 hooks 字段不是 JSON 对象")
	}
	return raw, false, nil
}

func inspectDeckHooksStatus(root *jsonValue) (bool, map[string]bool, error) {
	events := make(map[string]bool, len(deckHookSpecs))
	hooksObj, _, err := getHooksObject(root, false)
	if err != nil {
		return false, events, err
	}
	if hooksObj == nil {
		return false, events, nil
	}
	allInstalled := true
	for _, sp := range deckHookSpecs {
		found := false
		if groupsVal, ok := hooksObj.getArray(sp.Event); ok {
			for _, g := range groupsVal.arr.elems {
				gm := g.val
				if gm == nil || gm.kind != jsonObject {
					continue
				}
				handlersVal, ok := gm.getArray("hooks")
				if !ok {
					continue
				}
				for _, h := range handlersVal.arr.elems {
					hm := h.val
					if hm != nil && hm.kind == jsonObject && isDeckHookHandler(hm) {
						found = true
						break
					}
				}
				if found {
					break
				}
			}
		}
		events[sp.Event] = found
		if !found {
			allInstalled = false
		}
	}
	return allInstalled, events, nil
}

func mergeAllDeckHooks(root *jsonValue, deckBin string) (bool, error) {
	hooksObj, createdHooks, err := getHooksObject(root, true)
	if err != nil {
		return false, err
	}
	changed := createdHooks

	for _, sp := range deckHookSpecs {
		evChanged, err := mergeEventHook(hooksObj, sp, deckBin)
		if err != nil {
			return false, err
		}
		if evChanged {
			changed = true
		}
	}
	return changed, nil
}

func mergeEventHook(hooksObj *jsonValue, sp hookSpec, deckBin string) (bool, error) {
	var (
		groupsVal *jsonValue
		groups    []orderedElement
	)
	if raw, exists := hooksObj.getMember(sp.Event); exists && raw != nil && raw.kind != jsonNull {
		if raw.kind != jsonArray {
			return false, fmt.Errorf("settings.json 中 hooks.%s 字段不是数组", sp.Event)
		}
		groupsVal = raw
		groups = raw.arr.elems
	}

	desiredCmd := formatDeckHookCommand(deckBin, sp.Event)
	desiredHandler := newDeckHandler(desiredCmd, sp.Timeout)
	desiredGroup := newDeckGroup(sp, desiredHandler)

	changed := false
	placed := false
	outGroups := make([]orderedElement, 0, len(groups)+1)

	for _, el := range groups {
		gm := el.val
		if gm == nil || gm.kind != jsonObject {
			outGroups = append(outGroups, el)
			continue
		}
		handlersVal, ok := gm.getArray("hooks")
		if !ok {
			outGroups = append(outGroups, el)
			continue
		}

		deckCount := 0
		otherCount := 0
		for _, hel := range handlersVal.arr.elems {
			if hel.val != nil && hel.val.kind == jsonObject && isDeckHookHandler(hel.val) {
				deckCount++
			} else {
				otherCount++
			}
		}

		if deckCount == 0 {
			outGroups = append(outGroups, el)
			continue
		}

		if otherCount == 0 {
			// Group belongs exclusively to Deck.
			if !placed {
				placed = true
				if isExactDeckGroup(gm, sp, desiredCmd) {
					outGroups = append(outGroups, el)
				} else {
					el.val = desiredGroup
					outGroups = append(outGroups, el)
					changed = true
				}
			} else {
				// Deduplicate extra Deck-only group.
				changed = true
			}
			continue
		}

		// Mixed group (contains both user hooks and Deck hook(s)): never alter user hooks.
		matcherStr, _ := gm.getString("matcher")
		canReuseInPlace := !placed && matcherStr == sp.Matcher
		newHandlers := make([]orderedElement, 0, len(handlersVal.arr.elems))
		keptOneInGroup := false
		groupChanged := false
		for _, hel := range handlersVal.arr.elems {
			hm := hel.val
			if hm == nil || hm.kind != jsonObject || !isDeckHookHandler(hm) {
				newHandlers = append(newHandlers, hel)
				continue
			}
			if canReuseInPlace && !keptOneInGroup {
				keptOneInGroup = true
				placed = true
				if isExactDeckHandler(hm, desiredCmd, sp.Timeout) {
					newHandlers = append(newHandlers, hel)
				} else {
					hel.val = desiredHandler
					newHandlers = append(newHandlers, hel)
					groupChanged = true
					changed = true
				}
			} else {
				groupChanged = true
				changed = true
			}
		}
		if groupChanged {
			handlersVal.arr.elems = newHandlers
			handlersVal.dirty = true
		}
		outGroups = append(outGroups, el)
	}

	if !placed {
		outGroups = append(outGroups, orderedElement{val: desiredGroup})
		changed = true
	}

	if changed {
		if groupsVal != nil {
			groupsVal.arr.elems = outGroups
			groupsVal.dirty = true
		} else {
			hooksObj.setMember(sp.Event, newJSONArray(outGroups))
		}
	}
	return changed, nil
}

func uninstallAllDeckHooks(root *jsonValue) (bool, error) {
	hooksObj, _, err := getHooksObject(root, false)
	if err != nil {
		return false, err
	}
	if hooksObj == nil {
		return false, nil
	}

	changed := false
	var emptyEvents []string
	for _, m := range hooksObj.obj.members {
		ev := m.key
		evVal := m.val
		if evVal == nil || evVal.kind != jsonArray {
			continue
		}
		evChanged := false
		outGroups := make([]orderedElement, 0, len(evVal.arr.elems))
		for _, el := range evVal.arr.elems {
			gm := el.val
			if gm == nil || gm.kind != jsonObject {
				outGroups = append(outGroups, el)
				continue
			}
			handlersVal, ok := gm.getArray("hooks")
			if !ok {
				outGroups = append(outGroups, el)
				continue
			}
			kept := make([]orderedElement, 0, len(handlersVal.arr.elems))
			removedHere := false
			for _, hel := range handlersVal.arr.elems {
				if hel.val != nil && hel.val.kind == jsonObject && isDeckHookHandler(hel.val) {
					removedHere = true
					continue
				}
				kept = append(kept, hel)
			}
			if !removedHere {
				outGroups = append(outGroups, el)
				continue
			}
			evChanged = true
			if len(kept) > 0 {
				handlersVal.arr.elems = kept
				handlersVal.dirty = true
				outGroups = append(outGroups, el)
			}
			// If len(kept) == 0, drop the now-empty Deck group.
		}
		if evChanged {
			changed = true
			if len(outGroups) == 0 {
				emptyEvents = append(emptyEvents, ev)
			} else {
				evVal.arr.elems = outGroups
				evVal.dirty = true
			}
		}
	}

	for _, ev := range emptyEvents {
		hooksObj.deleteMember(ev)
	}
	if changed && hooksObj.objLen() == 0 {
		root.deleteMember("hooks")
	}
	return changed, nil
}

func newDeckHandler(cmd string, timeout int) *jsonValue {
	h := newJSONObject()
	h.setMember("type", newJSONString("command"))
	h.setMember("command", newJSONString(cmd))
	h.setMember("timeout", newJSONInt(timeout))
	return h
}

func newDeckGroup(sp hookSpec, handler *jsonValue) *jsonValue {
	g := newJSONObject()
	if sp.Matcher != "" {
		g.setMember("matcher", newJSONString(sp.Matcher))
	}
	g.setMember("hooks", newJSONArray([]orderedElement{{val: handler}}))
	return g
}

func isExactDeckGroup(gm *jsonValue, sp hookSpec, desiredCmd string) bool {
	expectedKeys := 1
	if sp.Matcher != "" {
		expectedKeys = 2
		m, ok := gm.getString("matcher")
		if !ok || m != sp.Matcher {
			return false
		}
	} else if _, hasMatcher := gm.getMember("matcher"); hasMatcher {
		return false
	}
	if gm.objLen() != expectedKeys {
		return false
	}
	handlersVal, ok := gm.getArray("hooks")
	if !ok || len(handlersVal.arr.elems) != 1 {
		return false
	}
	hm := handlersVal.arr.elems[0].val
	if hm == nil || hm.kind != jsonObject {
		return false
	}
	return isExactDeckHandler(hm, desiredCmd, sp.Timeout)
}

func isExactDeckHandler(hm *jsonValue, desiredCmd string, desiredTimeout int) bool {
	if hm.objLen() != 3 {
		return false
	}
	if t, ok := hm.getString("type"); !ok || t != "command" {
		return false
	}
	if c, ok := hm.getString("command"); !ok || c != desiredCmd {
		return false
	}
	toVal, ok := hm.getMember("timeout")
	if !ok {
		return false
	}
	to, ok := toVal.intValue()
	return ok && to == desiredTimeout
}

func formatDeckHookCommand(deckBin, event string) string {
	return quoteShellArg(deckBin) + " hook " + event
}

func quoteShellArg(s string) string {
	if s == "" {
		return "''"
	}
	safe := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '/' || c == '.' || c == '_' || c == '-' || c == ':' || c == '~') {
			safe = false
			break
		}
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func isDeckHookHandler(hm *jsonValue) bool {
	if t, ok := hm.getString("type"); ok && t != "" && t != "command" {
		return false
	}
	cmd, ok := hm.getString("command")
	if !ok {
		return false
	}
	return isDeckHookCommand(cmd)
}

// isDeckHookCommand reports whether a Claude Code hook command invokes `deck hook ...`.
func isDeckHookCommand(cmd string) bool {
	words := splitShellWords(cmd)
	if len(words) < 2 {
		return false
	}
	bin := filepath.Base(words[0])
	return bin == "deck" && words[1] == "hook"
}

// splitShellWords tokenizes a simple POSIX shell command string (supporting single/double quotes and backslash escapes).
func splitShellWords(s string) []string {
	var words []string
	var cur strings.Builder
	inToken := false
	inSingle := false
	inDouble := false

	for i := 0; i < len(s); i++ {
		c := s[i]
		if inSingle {
			if c == '\'' {
				inSingle = false
			} else {
				cur.WriteByte(c)
			}
			continue
		}
		if inDouble {
			if c == '"' {
				inDouble = false
			} else if c == '\\' && i+1 < len(s) {
				next := s[i+1]
				if next == '"' || next == '\\' || next == '$' || next == '`' {
					cur.WriteByte(next)
					i++
				} else {
					cur.WriteByte(c)
				}
			} else {
				cur.WriteByte(c)
			}
			continue
		}

		switch c {
		case ' ', '\t', '\r', '\n':
			if inToken {
				words = append(words, cur.String())
				cur.Reset()
				inToken = false
			}
		case '\'':
			inSingle = true
			inToken = true
		case '"':
			inDouble = true
			inToken = true
		case '\\':
			inToken = true
			if i+1 < len(s) {
				i++
				cur.WriteByte(s[i])
			}
		default:
			inToken = true
			cur.WriteByte(c)
		}
	}
	if inToken {
		words = append(words, cur.String())
	}
	return words
}
