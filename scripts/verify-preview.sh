#!/usr/bin/env bash
# 实测文件预览抽屉和资源树 Ctrl+C（自测阶段 7）：
# 1. 点文件 → 右侧抽屉显示内容、行号，焦点挪到资源树
# 2. 资源树有焦点时 Ctrl+C 复制文件（不会变成 SIGINT）；焦点在终端时 Ctrl+C 照旧放行
# 3. 抽屉里选中文字能复制；文件变了自动刷新且保留滚动位置
# 4. 大文件截断提示、二进制、空文件、图片；点文件夹不影响抽屉；Esc 关抽屉回终端
# 不模拟鼠标键盘（不会往别的窗口打字），但测试窗口会短暂切到前台。
# 不需要安装、不关正在用的 Deck：构建产物复制到 %TEMP% 运行，bridge 用临时编译的副本。
# 截图输出到 win/out/verify-preview-*.png
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT_DIR="$ROOT/win/out"
mkdir -p "$OUT_DIR"

CMD_EXE="/mnt/c/Windows/System32/cmd.exe"
PS_EXE="/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe"

pick_interactive_interop() {
  local s sid
  for s in "${WSL_INTEROP:-}" $(ls -t /run/WSL/*_interop 2>/dev/null); do
    [ -n "$s" ] && [ -S "$s" ] || continue
    sid=$( (cd /mnt/c && WSL_INTEROP="$s" "$PS_EXE" -NoProfile -Command '(Get-Process -Id $PID).SessionId' </dev/null 2>/dev/null) | tr -d '\r\n' || true )
    if [ -n "$sid" ] && [ "$sid" != "0" ]; then
      echo "$s"
      return 0
    fi
  done
  return 1
}

INTEROP=$(pick_interactive_interop || true)
if [ -z "$INTEROP" ]; then
  echo "未找到 Windows 交互桌面会话的 WSL_INTEROP" >&2
  exit 1
fi

"$ROOT/scripts/build.sh" Release >/dev/null

TMP=$(mktemp -d /tmp/deck-verify-preview.XXXXXX)
SOCK_LINK="${XDG_RUNTIME_DIR:-/tmp}/deck.sock"
[ -n "${XDG_RUNTIME_DIR:-}" ] || SOCK_LINK="/tmp/deck-$(id -u).sock"
OLD_LINK=$(readlink "$SOCK_LINK" 2>/dev/null || true)
cleanup() {
  # 测试 bridge 会把 deck.sock 软链指向自己、退出时删掉；指回正在用的 Deck
  if [ -n "$OLD_LINK" ] && [ -S "$OLD_LINK" ]; then
    ln -sfn "$OLD_LINK" "$SOCK_LINK"
  fi
  rm -rf "$TMP"
}
trap cleanup EXIT

(cd "$ROOT/wsl" && go build -o "$TMP/deck" .)

WS="$TMP/ws"
mkdir -p "$WS/sub"
python3 - "$WS" <<'PY'
import os, struct, sys, zlib
ws = sys.argv[1]
with open(os.path.join(ws, "a.txt"), "w", encoding="utf-8") as f:
    f.write("".join(f"line {i} 中文\n" for i in range(1, 301)))
with open(os.path.join(ws, "big.log"), "w", encoding="utf-8") as f:
    f.write(("0123456789 日志行 abcdefghij\n" * 50000))
with open(os.path.join(ws, "bin.dat"), "wb") as f:
    f.write(bytes(range(256)) * 8)
open(os.path.join(ws, "empty.txt"), "w").close()
open(os.path.join(ws, "sub", "b.md"), "w").write("# sub\n")
w, h = 96, 48
raw = b"".join(b"\x00" + b"".join(bytes((76, 141, 255) if (x // 12 + y // 12) % 2 else (229, 165, 10))
                                   for x in range(w)) for y in range(h))
def chunk(t, d):
    return struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d) & 0xffffffff)
png = b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)) + \
      chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b"")
open(os.path.join(ws, "pic.png"), "wb").write(png)
PY

win() { (cd /mnt/c && WSL_INTEROP="$INTEROP" "$CMD_EXE" /c "$1" </dev/null 2>/dev/null) | tr -d '\r\n'; }
TEMP_WIN=$(win "echo %TEMP%")
LOCALAPPDATA_WIN=$(win "echo %LOCALAPPDATA%")
APP_WSL="$(wslpath -u "$TEMP_WIN")/deck-verify-preview-app"
DATA_WIN="$TEMP_WIN\\deck-verify-preview-data"
LOG_FILE="$(wslpath -u "$LOCALAPPDATA_WIN")/Deck/deck.log"
BUILD_OUT="$ROOT/win/bin/Release/net48"

rm -rf "$APP_WSL" "$(wslpath -u "$DATA_WIN")"
mkdir -p "$APP_WSL"
cp -f "$BUILD_OUT"/Deck.exe "$BUILD_OUT"/Deck.exe.config "$BUILD_OUT"/Microsoft.Terminal.*.dll "$APP_WSL/"
rm -f "$OUT_DIR"/verify-preview-*.png
LOG_START=$(stat -c %s "$LOG_FILE" 2>/dev/null || echo 0)

WS_ESC=$(python3 -c 'import sys, urllib.parse; print(urllib.parse.quote(sys.argv[1], safe=""))' "$WS")
echo "=== 阶段 7：文件预览 / 资源树 Ctrl+C ==="
set +e
(cd /mnt/c && WSL_INTEROP="$INTEROP" "$APP_WSL/Deck.exe" \
  "--selftest=$(wslpath -w "$OUT_DIR")" \
  "--selftest-stage=7" \
  "--data-dir=$DATA_WIN" \
  "--instance=deck-verify-preview-$$" \
  "--distro=${WSL_DISTRO_NAME:-Ubuntu}" \
  "--bridge=$TMP/deck" \
  "--open=$WS_ESC" </dev/null)
RC=$?
set -e

echo "退出码：$RC"
tail -c +"$((LOG_START + 1))" "$LOG_FILE" 2>/dev/null | grep -E "Stage 7|SelfTest|ERROR|Exception" | cut -c1-300 || true
ls -lh "$OUT_DIR"/verify-preview-*.png 2>/dev/null || true
rm -rf "$APP_WSL"
exit "$RC"
