#!/usr/bin/env bash
# 在 Windows 交互桌面会话中启动已安装的 Deck.exe，验证多工作台、右键子文件夹开 bash、切换工作台与会话，并截图到 win/out/
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT_DIR="$ROOT/win/out"
mkdir -p "$OUT_DIR"

CMD_EXE="/mnt/c/Windows/System32/cmd.exe"
PS_EXE="/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe"

# 确保使用交互桌面会话（Session > 0）的 WSL_INTEROP，避免 Session 0 无桌面导致 DXGI CreateSwapChainForHwnd 失败
pick_interactive_interop() {
  local cur="${WSL_INTEROP:-}"
  if [ -n "$cur" ] && [ -S "$cur" ]; then
    local sid
    sid=$( (cd /mnt/c && WSL_INTEROP="$cur" "$PS_EXE" -NoProfile -Command '(Get-Process -Id $PID).SessionId' </dev/null 2>/dev/null) | tr -d '\r\n' || true )
    if [ -n "$sid" ] && [ "$sid" != "0" ]; then
      echo "$cur"
      return 0
    fi
  fi
  local s
  for s in $(ls -t /run/WSL/*_interop 2>/dev/null); do
    local sid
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
  echo "未找到 Windows 交互桌面会话的 WSL_INTEROP（当前处于 Session 0，无法创建 DXGI 窗口）" >&2
  exit 1
fi

LOCALAPPDATA_WIN=$( (cd /mnt/c && WSL_INTEROP="$INTEROP" "$CMD_EXE" /c "echo %LOCALAPPDATA%" </dev/null 2>/dev/null) | tr -d '\r\n' )
LOCALAPPDATA_WSL=$(wslpath -u "$LOCALAPPDATA_WIN")
DECK_EXE="$LOCALAPPDATA_WSL/Programs/Deck/Deck.exe"
LOG_FILE="$LOCALAPPDATA_WSL/Deck/deck.log"
OUT_DIR_WIN=$(wslpath -w "$OUT_DIR")

WS1="${1:-$ROOT}"
if [ -n "${2:-}" ]; then
  WS2="$2"
elif [ -d "$HOME/termhub" ]; then
  WS2="$HOME/termhub"
else
  WS2="$HOME"
fi

if [ ! -x "$DECK_EXE" ]; then
  echo "未找到 $DECK_EXE，请先运行 scripts/install.sh" >&2
  exit 1
fi

rm -f "$LOG_FILE" "$OUT_DIR"/verify-*.png
echo "启动验证（WSL_INTEROP=$INTEROP, ws1=$WS1, ws2=$WS2）..."
(cd /mnt/c && WSL_INTEROP="$INTEROP" "$DECK_EXE" "--selftest=$OUT_DIR_WIN" "$WS1" "$WS2" </dev/null)

echo "=== deck.log ==="
cat "$LOG_FILE" 2>/dev/null || true
echo "=== 截图 ==="
ls -lh "$OUT_DIR"/verify-*.png
