package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"sync"
)

// 自带的 Linux 版 deck，由 scripts/remote.sh 生成。直接 go build 的里面是空的，那就用服务器上现有的。
//
//go:embed all:remote
var remoteFiles embed.FS

const deckPath = `"$HOME"/.local/bin/deck` // 装在服务器的哪里，deck setup 写的也是它

// Bundle 是要装到服务器上的 deck，每种架构一份，和外壳一起编译，版本总是一样。
type Bundle struct {
	files fs.FS
	once  sync.Once
	sums  map[string]string // 架构（uname -m 的叫法）→ 解压后的 SHA-256
}

var bundled = map[string]string{"x86_64": "deck-linux-amd64.gz", "aarch64": "deck-linux-arm64.gz"}

func NewBundle(files fs.FS) *Bundle { return &Bundle{files: files} }

func (b *Bundle) sum() map[string]string {
	b.once.Do(func() {
		b.sums = map[string]string{}
		for arch, name := range bundled {
			raw, err := fs.ReadFile(b.files, "remote/"+name)
			if err != nil {
				continue
			}
			z, err := gzip.NewReader(bytes.NewReader(raw))
			if err != nil {
				continue
			}
			h := sha256.New()
			if _, err := io.Copy(h, z); err == nil {
				b.sums[arch] = fmt.Sprintf("%x", h.Sum(nil))
			}
		}
	})
	return b.sums
}

// check 是连接时先跑的一段：那头的 deck 和自带的不是同一份，就说缺哪种架构的，然后退出。
func (b *Bundle) check() string {
	var cases strings.Builder
	for arch, sum := range b.sum() {
		fmt.Fprintf(&cases, `"Linux %s") w=%s;; `, arch, sum)
	}
	return `d=` + deckPath + `; case "$(uname -sm)" in ` + cases.String() + `*) w=;; esac; ` +
		`if [ -n "$w" ] && [ "$(sha256sum "$d" 2>/dev/null | cut -c1-64)" != "$w" ]; then ` +
		`printf '\002{"t":"need","arch":"%s"}\n' "$(uname -m)"; exit 0; fi; `
}

// installScript 从标准输入收下压缩过的 deck。先写到旁边再改名，正在用的不受影响；同名的别的程序不覆盖。
const installScript = `d=` + deckPath + `; t="$d.new.$$"; mkdir -p "$HOME/.local/bin" || exit 1; ` +
	`if [ -e "$d" ] && ! "$d" help 2>&1 | grep -q "Claude Code"; then echo "$d 是别的程序，没有覆盖" >&2; exit 1; fi; ` +
	`gunzip -c > "$t" && chmod 755 "$t" && mv -f "$t" "$d" || { rm -f "$t"; exit 1; }`

// Install 把 arch 那份装到服务器上。
func (b *Bundle) Install(s SSH, arch string) error {
	raw, err := fs.ReadFile(b.files, "remote/"+bundled[arch])
	if err != nil {
		return errors.New("没有自带 " + arch + " 的 deck")
	}
	cmd := s.Command(installScript)
	cmd.Stdin = bytes.NewReader(raw)
	return runQuiet(cmd)
}
