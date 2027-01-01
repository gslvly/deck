package main

import (
	"strings"
	"testing"
)

func TestReadFrames(t *testing.T) {
	var got []string
	readFrames(strings.NewReader("banner\n\x02{\"a\":1}\nnoise\x02{\"b\":2}\r\n\x02{\"c\":3}"), func(b []byte) { got = append(got, string(b)) })
	if s := strings.Join(got, "|"); s != `{"a":1}|{"b":2}|{"c":3}` {
		t.Fatal(s)
	}
}
