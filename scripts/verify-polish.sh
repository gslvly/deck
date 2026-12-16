#!/usr/bin/env bash
# 在 Windows 交互桌面会话中实测 Deck 打磨功能（TODO 6）：
# 1. Deck 专属图标（exe 嵌入 + 窗口标题栏）
# 2. Shift+Enter 发送 ESC+CR (1b 0d)
# 3. Ctrl+C：无选中时中断进程，有选中时复制到剪贴板
# 4. Ctrl+V：剪贴板有文本时粘贴（CRLF 归一），只有图片或图片带 "[图片]" 占位文字时发送 0x16 给 Claude Code
# 5. 字号：Ctrl+= / Ctrl+- / Ctrl+0 / Ctrl+滚轮 + 持久化
# 6. 拖放插入路径：OLE RegisterDragDrop + 资源树路径 & Windows 资源管理器路径转换/引号转义
# 7. 记住窗口位置/大小与字号：退出后重启自动恢复
# 截图输出到 win/out/verify-polish-*.png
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

VERIFY_DATA_WSL="$TEMP_WSL/deck-verify-polish"
VERIFY_DATA_WIN="$TEMP_WIN\\deck-verify-polish"
VERIFY_INSTANCE="deck-verify-polish-$$"

WS1="${1:-$ROOT}"
WS1_ESC=$(python3 -c 'import sys, urllib.parse; print(urllib.parse.quote(sys.argv[1], safe=""))' "$WS1")

if [ ! -x "$DECK_EXE" ]; then
  echo "未找到 $DECK_EXE，请先运行 scripts/install.sh" >&2
  exit 1
fi

rm -rf "$VERIFY_DATA_WSL"
mkdir -p "$VERIFY_DATA_WSL"
rm -f "$LOG_FILE" "$OUT_DIR"/verify-polish-*.png

echo "=== 阶段 4：按键 / 剪贴板 / Shift+Enter / 字号 / 拖放 / 图标实测 ==="
echo "WSL_INTEROP=$INTEROP  instance=$VERIFY_INSTANCE  ws1=$WS1"

set +e
(cd /mnt/c && WSL_INTEROP="$INTEROP" "$DECK_EXE" \
  "--selftest=$OUT_DIR_WIN" \
  "--selftest-stage=4" \
  "--data-dir=$VERIFY_DATA_WIN" \
  "--instance=$VERIFY_INSTANCE" \
  "--open=$WS1_ESC" </dev/null)
RC4=$?
set -e

echo "Stage 4 退出码：$RC4"
if [ "$RC4" -ne 0 ]; then
  cat "$LOG_FILE" 2>/dev/null || true
  exit "$RC4"
fi

echo "=== state.json（阶段 4 退出后）==="
cat "$VERIFY_DATA_WSL/state.json"

echo "=== 阶段 5：重启验证窗口位置/大小与字号恢复 ==="
set +e
(cd /mnt/c && WSL_INTEROP="$INTEROP" "$DECK_EXE" \
  "--selftest=$OUT_DIR_WIN" \
  "--selftest-stage=5" \
  "--data-dir=$VERIFY_DATA_WIN" \
  "--instance=$VERIFY_INSTANCE" </dev/null)
RC5=$?
set -e

echo "Stage 5 退出码：$RC5"
echo "=== deck.log ==="
cat "$LOG_FILE" 2>/dev/null || true
echo "=== 截图 ==="
ls -lh "$OUT_DIR"/verify-polish-*.png 2>/dev/null || true

exit "$RC5"
