#!/usr/bin/env bash
# 在 Windows 交互桌面会话中实测 Deck.exe：
# 1. 添加工作台（~/ 路径补全、最近工作台列表与搜索）
# 2. 第二次启动（--open=<encoded>）经命名管道转给已有实例
# 3. 重启后自动恢复工作台（无命令行参数）
# 4. Jump List 写入（.customDestinations-ms）与开始菜单快捷方式（Deck.lnk）
# 5. Nerd Font 图标渲染回归验证
# 截图输出到 win/out/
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
APPDATA_WIN=$( (cd /mnt/c && WSL_INTEROP="$INTEROP" "$CMD_EXE" /c "echo %APPDATA%" </dev/null 2>/dev/null) | tr -d '\r\n' )
TEMP_WIN=$( (cd /mnt/c && WSL_INTEROP="$INTEROP" "$CMD_EXE" /c "echo %TEMP%" </dev/null 2>/dev/null) | tr -d '\r\n' )

LOCALAPPDATA_WSL=$(wslpath -u "$LOCALAPPDATA_WIN")
APPDATA_WSL=$(wslpath -u "$APPDATA_WIN")
TEMP_WSL=$(wslpath -u "$TEMP_WIN")

DECK_EXE="${DECK_EXE:-$LOCALAPPDATA_WSL/Programs/Deck/Deck.exe}"  # 可用环境变量指向未安装的构建
LOG_FILE="$LOCALAPPDATA_WSL/Deck/deck.log"
OUT_DIR_WIN=$(wslpath -w "$OUT_DIR")

VERIFY_DATA_WSL="$TEMP_WSL/deck-verify-state"
VERIFY_DATA_WIN="$TEMP_WIN\\deck-verify-state"
VERIFY_INSTANCE="deck-verify-$$"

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
rm -f "$LOG_FILE" "$OUT_DIR"/verify-[0-9]*.png

CUSTOM_DEST_DIR="$APPDATA_WSL/Microsoft/Windows/Recent/CustomDestinations"
START_T=$(date +%s)

echo "=== 阶段 1：启动主实例 + 路径补全 + 单实例命名管道转发 + Jump List ==="
echo "WSL_INTEROP=$INTEROP  instance=$VERIFY_INSTANCE  ws1=$WS1  ws2=$WS2"

(cd /mnt/c && WSL_INTEROP="$INTEROP" "$DECK_EXE" \
  "--selftest=$OUT_DIR_WIN" \
  "--selftest-stage=1" \
  "--data-dir=$VERIFY_DATA_WIN" \
  "--instance=$VERIFY_INSTANCE" \
  "--open=$WS1_ESC" </dev/null) &
STAGE1_PID=$!

READY_FLAG="$VERIFY_DATA_WSL/stage1-ready.txt"
WAITED=0
while [ ! -f "$READY_FLAG" ]; do
  if ! kill -0 "$STAGE1_PID" 2>/dev/null; then
    wait "$STAGE1_PID" || true
    echo "阶段 1 主实例在就绪前退出" >&2
    cat "$LOG_FILE" 2>/dev/null || true
    exit 1
  fi
  if [ "$WAITED" -ge 300 ]; then
    echo "等待阶段 1 就绪超时" >&2
    kill "$STAGE1_PID" 2>/dev/null || true
    cat "$LOG_FILE" 2>/dev/null || true
    exit 1
  fi
  sleep 0.1
  WAITED=$((WAITED + 1))
done

echo "主实例已就绪，启动第二次 Deck.exe（--open=$WS2_ESC）转发给已有实例..."
(cd /mnt/c && WSL_INTEROP="$INTEROP" "$DECK_EXE" \
  "--instance=$VERIFY_INSTANCE" \
  "--open=$WS2_ESC" </dev/null)
SECOND_RC=$?
echo "第二次启动退出码：$SECOND_RC"
if [ "$SECOND_RC" -ne 0 ]; then
  echo "第二次启动转发失败（exit=$SECOND_RC）" >&2
  kill "$STAGE1_PID" 2>/dev/null || true
  cat "$LOG_FILE" 2>/dev/null || true
  exit 1
fi

wait "$STAGE1_PID"
STAGE1_RC=$?
echo "阶段 1 退出码：$STAGE1_RC"
if [ "$STAGE1_RC" -ne 0 ]; then
  echo "阶段 1 失败" >&2
  cat "$LOG_FILE" 2>/dev/null || true
  exit 1
fi

echo "=== state.json（阶段 1 退出后持久化）==="
cat "$VERIFY_DATA_WSL/state.json"

echo "=== 阶段 2：无工作台参数重启，验证工作台恢复与最近记录搜索 ==="
(cd /mnt/c && WSL_INTEROP="$INTEROP" "$DECK_EXE" \
  "--selftest=$OUT_DIR_WIN" \
  "--selftest-stage=2" \
  "--data-dir=$VERIFY_DATA_WIN" \
  "--instance=$VERIFY_INSTANCE" </dev/null)
STAGE2_RC=$?
echo "阶段 2 退出码：$STAGE2_RC"
if [ "$STAGE2_RC" -ne 0 ]; then
  echo "阶段 2 失败" >&2
  cat "$LOG_FILE" 2>/dev/null || true
  exit 1
fi

echo "=== Jump List 与快捷方式检查 ==="
LNK_PATH="$APPDATA_WSL/Microsoft/Windows/Start Menu/Programs/Deck.lnk"
if [ -f "$LNK_PATH" ]; then
  echo "Start Menu shortcut OK: $LNK_PATH"
else
  echo "WARNING: 未找到 $LNK_PATH"
fi

if [ -d "$CUSTOM_DEST_DIR" ]; then
  echo "最近更新的 CustomDestinations 文件："
  find "$CUSTOM_DEST_DIR" -maxdepth 1 -name '*.customDestinations-ms' -printf '%T@ %TY-%Tm-%Td %TH:%TM:%TS %s %f\n' \
    | sort -nr | head -n 5
  UPDATED=$(find "$CUSTOM_DEST_DIR" -maxdepth 1 -name '*.customDestinations-ms' -newermt "@$((START_T - 2))" | wc -l)
  echo "本次测试期间写入/更新的 CustomDestinations 数量：$UPDATED"
fi

echo "=== deck.log ==="
cat "$LOG_FILE" 2>/dev/null || true
echo "=== 截图 ==="
ls -lh "$OUT_DIR"/verify-[0-9]*.png
