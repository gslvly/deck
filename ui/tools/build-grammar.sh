#!/usr/bin/env bash
# 把一种语法的 C 源码编成 wasm。只在 docker 里编，断网，源码只读挂进去。
# 用法：tools/build-grammar.sh <源码目录，里面有 src/parser.c> <语法名> <输出.wasm>
set -euo pipefail
SRC=$(realpath "$1") NAME=$2 OUT=$(realpath -m "$3")
TMP=$(mktemp -d); trap 'rm -rf "$TMP"' EXIT
docker run --rm --network none -u "$(id -u):$(id -g)" -e EM_CACHE=/tmp/cache -v "$SRC:/src:ro" -v "$TMP:/out" -w /tmp emscripten/emsdk:4.0.15 \
  bash -c 'files=(/src/src/parser.c); [ -f /src/src/scanner.c ] && files+=(/src/src/scanner.c)
    emcc -Os -s WASM=1 -s SIDE_MODULE=2 -s "EXPORTED_FUNCTIONS=[\"_tree_sitter_$0\"]" -fno-exceptions -fvisibility=hidden -I /src/src "${files[@]}" -o /out/g.wasm' "$NAME"
cp "$TMP/g.wasm" "$OUT"
ls -l "$OUT"
