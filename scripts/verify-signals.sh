#!/usr/bin/env bash
# 在 Windows 交互桌面会话中实测 Deck 信号与提醒（运行期间约 40 秒别碰鼠标键盘，测试窗口要一直在前台）：
# 1. 正在看该会话：PermissionRequest -> 终端区右上角卡片（带命令），随后的 Notification 合并；卡片「允许」写 1；Stop 只亮状态点
# 2. 看别的工作台：右上角卡片 + 侧栏徽标 + 标签栏待处理计数；点卡片跳转（待审批保留到按键）；OSC 9 已完成卡片「回复」写进会话
# 3. 窗口最小化：右下角卡片 + 任务栏闪烁；已完成 8s 消失、待审批常驻；不恢复窗口直接「允许」；点卡片恢复并跳转
# 4. 卡片随窗口最小化 / 恢复在屏幕右下角和窗口右上角之间移动；「拒绝」写 Esc
# 截图输出到 win/out/verify-signal-*.png
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT_DIR="$ROOT/win/out"
mkdir -p "$OUT_DIR"

CMD_EXE="/mnt/c/Windows/System32/cmd.exe"
PS_EXE="/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe"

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
TEMP_WIN=$( (cd /mnt/c && WSL_INTEROP="$INTEROP" "$CMD_EXE" /c "echo %TEMP%" </dev/null 2>/dev/null) | tr -d '\r\n' )

LOCALAPPDATA_WSL=$(wslpath -u "$LOCALAPPDATA_WIN")
TEMP_WSL=$(wslpath -u "$TEMP_WIN")

DECK_EXE="${DECK_EXE:-$LOCALAPPDATA_WSL/Programs/Deck/Deck.exe}"  # 可用环境变量指向未安装的构建
LOG_FILE="$LOCALAPPDATA_WSL/Deck/deck.log"
OUT_DIR_WIN=$(wslpath -w "$OUT_DIR")

VERIFY_DATA_WSL="$TEMP_WSL/deck-verify-signals"
VERIFY_DATA_WIN="$TEMP_WIN\\deck-verify-signals"
VERIFY_INSTANCE="deck-verify-sig-$$"

WS1="${1:-$ROOT}"
if [ -n "${2:-}" ]; then
  WS2="$2"
elif [ -d "$HOME/termhub" ]; then
  WS2="$HOME/termhub"
else
  WS2="$HOME"
fi

url_escape() {
  python3 -c 'import sys, urllib.parse; print(urllib.parse.quote(sys.argv[1], safe=""))' "$1"
}

WS1_ESC=$(url_escape "$WS1")
WS2_ESC=$(url_escape "$WS2")

if [ ! -x "$DECK_EXE" ]; then
  echo "未找到 $DECK_EXE，请先运行 scripts/install.sh" >&2
  exit 1
fi

rm -rf "$VERIFY_DATA_WSL"
mkdir -p "$VERIFY_DATA_WSL"
rm -f "$LOG_FILE" "$OUT_DIR"/verify-signal-*.png

echo "=== 运行信号与提醒实测（Stage 3）==="
echo "WSL_INTEROP=$INTEROP  instance=$VERIFY_INSTANCE  ws1=$WS1  ws2=$WS2"

set +e
(cd /mnt/c && WSL_INTEROP="$INTEROP" "$DECK_EXE" \
  "--selftest=$OUT_DIR_WIN" \
  "--selftest-stage=3" \
  "--data-dir=$VERIFY_DATA_WIN" \
  "--instance=$VERIFY_INSTANCE" \
  "--open=$WS1_ESC" \
  "--open=$WS2_ESC" </dev/null)
RC=$?
set -e

echo "Stage 3 退出码：$RC"
echo "=== deck.log ==="
cat "$LOG_FILE" 2>/dev/null || true
echo "=== 截图 ==="
ls -lh "$OUT_DIR"/verify-signal-*.png 2>/dev/null || true

exit "$RC"
