package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatText(t *testing.T) {
	home := t.TempDir()
	write := func(p, text string, mode os.FileMode) {
		p = filepath.Join(home, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	format := func(p, text string) (string, string) {
		r, err := formatText(context.Background(), home, "~/"+p, text)
		if err != nil {
			return "", err.Error()
		}
		if r.Text == nil {
			return "没有工具", ""
		}
		return *r.Text, ""
	}

	if s, e := format("a.go", "package a\nfunc  f( ){}\n"); s != "package a\n\nfunc f() {}\n" {
		t.Fatalf("%q %s", s, e)
	}
	if _, e := format("a.go", "package a\nfunc {\n"); !strings.Contains(e, "2:6") {
		t.Fatalf("语法错误没说在哪：%s", e)
	}
	if s, e := format("loose/a.json", "{}"); s != "没有工具" {
		t.Fatalf("%q %s", s, e)
	}

	// 用最近的那个 prettier，在它的项目目录里跑
	write("web/node_modules/.bin/prettier", "#!/bin/sh\necho \"$PWD|$*\"\ncat\n", 0o755)
	write("web/.prettierrc", "{}", 0o644)
	if s, e := format("web/src/[id]/a b.ts", "x"); s != home+"/web|--stdin-filepath "+home+"/web/src/[id]/a b.ts\nx" {
		t.Fatalf("%q %s", s, e)
	}
	write("bad/node_modules/.bin/prettier", "#!/bin/sh\necho '[error] a.ts: 坏了 (1:2)' >&2\necho 别的 >&2\nexit 2\n", 0o755)
	if _, e := format("bad/a.ts", "x"); e != "[error] a.ts: 坏了 (1:2)" {
		t.Fatal(e)
	}

	// 配置了没装：说清楚，不凑合
	write("[x]/.prettierrc.json", "{}", 0o644)
	write("pkg/package.json", `{"prettier":{"semi":false}}`, 0o644)
	for _, d := range []string{"[x]", "pkg"} {
		if _, e := format(d+"/src/a.ts", "x"); !strings.Contains(e, home+"/"+d+" 配置了 prettier 但没有安装") {
			t.Fatalf("%s：%s", d, e)
		}
	}
	write("plain/package.json", `{"name":"x"}`, 0o644)
	if s, e := format("plain/a.ts", "x"); s != "没有工具" {
		t.Fatalf("%q %s", s, e)
	}
}

func TestBridgeFormatProtocol(t *testing.T) {
	home := t.TempDir()
	h := startTestBridge(t, home, 0)
	defer h.close()
	if r := h.call("format", map[string]any{"path": "~/a.go", "text": "package  a\n"}); string(r.Result) != `{"text":"package a\n"}` {
		t.Fatalf("%s %s", r.Result, r.Error)
	}
	if r := h.call("format", map[string]any{"path": "~/a.json", "text": "{}"}); string(r.Result) != `{}` {
		t.Fatalf("%s %s", r.Result, r.Error)
	}
}
