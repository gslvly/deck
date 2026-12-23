#!/usr/bin/env bash
# 构建要装到 SSH 服务器上的 deck，放进 remote/，编译外壳时打包进去。
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p bin
for arch in amd64 arm64; do
  # 不写进提交号和 cgo：源码没变，编译出来就一字不差，不会白白重装一次
  (cd wsl && CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -buildvcs=false -trimpath -ldflags '-s -w' -o "$OLDPWD/bin/deck-linux-$arch" .)
  gzip -9nc "bin/deck-linux-$arch" > "remote/deck-linux-$arch.gz"
done
ls -lh remote/*.gz | awk '{print $5, $9}'
