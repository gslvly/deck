#!/usr/bin/env bash
# 自己写的语法：packs/<语言>/grammar.js（有的还带 scanner.c）→ 生成 C → 编成同目录的 grammar.wasm。都在断网的 docker 里。
# 用法：tools/build-own.sh <tree-sitter 命令行程序> <语言> [源码目录]
# 别人的语法要改 grammar.js，或者仓库里没带生成好的 C 时，第三个参数给下载的源码目录
# 命令行程序从 github tree-sitter/tree-sitter 的发布页下载 tree-sitter-linux-x64.gz（用的 0.27.3），解压即可
set -euo pipefail
CLI=$(realpath "$1") NAME=$2 HERE=$(cd "$(dirname "$0")" && pwd)
PACK=$HERE/../src/highlight/packs/$NAME
SRC=$(realpath "${3:-$PACK}")
WORK=$(mktemp -d); trap 'rm -rf "$WORK"' EXIT
mkdir "$WORK/src"; cp "$SRC/grammar.js" "$WORK/"
for f in "$SRC/scanner.c" "$SRC/src/scanner.c"; do [ -f "$f" ] && cp "$f" "$WORK/src/"; done
docker run --rm --network none -u "$(id -u):$(id -g)" -e HOME=/tmp -v "$CLI:/ts:ro" -v "$WORK:/work" -w /work emscripten/emsdk:4.0.15 \
  /ts generate --js-runtime native --abi 14 grammar.js
"$HERE/build-grammar.sh" "$WORK" "$NAME" "$PACK/grammar.wasm"
chmod 644 "$PACK/grammar.wasm"
