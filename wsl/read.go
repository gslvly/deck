package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"
)

// 文件预览（Windows 端右侧抽屉）用：读文件开头一段。
const (
	defaultReadMax = 10 << 20 // 默认最多读 10 MiB，再大编辑和保存就卡了
	maxReadMax     = 32 << 20 // 调用方最多能要 32 MiB（图片）
	binarySniffLen = 8000     // 和 git 一样，前 8000 字节里有 NUL 就当二进制
)

type readResult struct {
	Path      string `json:"path"`
	RealPath  string `json:"real_path,omitempty"` // 软链接指向的真实路径，和 Path 一样时不填
	Size      int64  `json:"size"`
	Mtime     int64  `json:"mtime"` // Unix 毫秒
	Truncated bool   `json:"truncated"`
	Binary    bool   `json:"binary"`
	// 文本里有非法 UTF-8（比如 GBK 文件）：显示时换成了 U+FFFD，存回去会毁掉原字节，所以不能编辑
	InvalidUTF8 bool   `json:"invalid_utf8,omitempty"`
	Text        string `json:"text,omitempty"`
	Data        string `json:"data,omitempty"` // raw 时是 base64 原始字节
}

// readFile 读普通文件的前 max 字节。raw 时原样返回 base64（给图片用）；否则文本按 UTF-8 返回，二进制只报 binary。
func readFile(home, p string, max int, raw bool) (readResult, error) {
	full := expandPath(home, p)
	st, err := os.Stat(full)
	if err != nil {
		return readResult{}, err
	}
	if st.IsDir() {
		return readResult{}, fmt.Errorf("%s 是文件夹", full)
	}
	// FIFO、设备文件读起来会卡住或没有尽头
	if !st.Mode().IsRegular() {
		return readResult{}, fmt.Errorf("%s 不是普通文件", full)
	}
	if max <= 0 {
		max = defaultReadMax
	}
	if max > maxReadMax {
		max = maxReadMax
	}

	f, err := os.Open(full)
	if err != nil {
		return readResult{}, err
	}
	defer f.Close()
	buf, err := io.ReadAll(io.LimitReader(f, int64(max)+1))
	if err != nil {
		return readResult{}, err
	}

	res := readResult{
		Path:  full,
		Size:  st.Size(),
		Mtime: st.ModTime().UnixMilli(),
	}
	if real, err := filepath.EvalSymlinks(full); err == nil {
		if real = filepath.Clean(real); real != full {
			res.RealPath = real
		}
	}
	if len(buf) > max {
		res.Truncated = true
		buf = buf[:max]
	}
	sniff := buf
	if len(sniff) > binarySniffLen {
		sniff = sniff[:binarySniffLen]
	}
	res.Binary = bytes.IndexByte(sniff, 0) >= 0

	switch {
	case raw:
		res.Data = base64.StdEncoding.EncodeToString(buf)
	case !res.Binary:
		if res.Truncated {
			buf = trimPartialRune(buf)
		}
		// 非法 UTF-8 由 JSON 编码换成 U+FFFD
		res.InvalidUTF8 = !utf8.Valid(buf)
		res.Text = string(buf)
	}
	return res, nil
}

// trimPartialRune 去掉末尾被截断的半个多字节字符。
func trimPartialRune(b []byte) []byte {
	for i := 1; i <= utf8.UTFMax && i <= len(b); i++ {
		if utf8.RuneStart(b[len(b)-i]) {
			if utf8.FullRune(b[len(b)-i:]) {
				return b
			}
			return b[:len(b)-i]
		}
	}
	return b
}
