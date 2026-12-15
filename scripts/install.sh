#!/usr/bin/env bash
# 构建并安装 Deck 到 Windows 端 %LOCALAPPDATA%\Programs\Deck
# 用法：scripts/install.sh [--no-build] [--kill]
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
NO_BUILD=0
KILL_RUNNING=0
for arg in "$@"; do
  case "$arg" in
    --no-build) NO_BUILD=1 ;;
    --kill) KILL_RUNNING=1 ;;
    *) echo "未知参数：$arg" >&2; exit 2 ;;
  esac
done

CMD_EXE="/mnt/c/Windows/System32/cmd.exe"
TASKLIST_EXE="/mnt/c/Windows/System32/tasklist.exe"
TASKKILL_EXE="/mnt/c/Windows/System32/taskkill.exe"

if [ ! -x "$CMD_EXE" ]; then
  echo "无法访问 $CMD_EXE，请在 WSL 中运行本脚本" >&2
  exit 1
fi

if [ "$NO_BUILD" -eq 0 ]; then
  "$ROOT/scripts/build.sh" Release
fi

BUILD_OUT="$ROOT/win/bin/Release/net48"
if [ ! -f "$BUILD_OUT/Deck.exe" ]; then
  echo "未找到构建产物：$BUILD_OUT/Deck.exe" >&2
  exit 1
fi

LOCALAPPDATA_WIN=$( (cd /mnt/c && "$CMD_EXE" /c "echo %LOCALAPPDATA%" </dev/null 2>/dev/null) | tr -d '\r\n' )
if [ -z "$LOCALAPPDATA_WIN" ]; then
  echo "无法获取 Windows %LOCALAPPDATA%" >&2
  exit 1
fi

if command -v wslpath >/dev/null 2>&1; then
  LOCALAPPDATA_WSL=$(wslpath -u "$LOCALAPPDATA_WIN")
else
  LOCALAPPDATA_WSL=$(python3 -c 'import sys,re; s=sys.argv[1]; m=re.match(r"^([A-Za-z]):\\(.*)$", s); print(f"/mnt/{m.group(1).lower()}/" + m.group(2).replace("\\","/"))' "$LOCALAPPDATA_WIN")
fi

DEST="$LOCALAPPDATA_WSL/Programs/Deck"
DEST_WIN="$LOCALAPPDATA_WIN\\Programs\\Deck"

DISTRO="${WSL_DISTRO_NAME:-}"
if [ -z "$DISTRO" ] && command -v wslpath >/dev/null 2>&1; then
  DISTRO=$(wslpath -w / | sed -nE 's#^\\\\wsl(\.localhost|\$)\\([^\\]+).*#\2#Ip')
fi
DISTRO="${DISTRO:-Ubuntu}"

NODE_BIN=$(command -v node || true)
if [ -z "$NODE_BIN" ]; then
  echo "WSL 中未找到 node（当前骨架阶段需要连 ~/termhub/server/server.js）" >&2
  exit 1
fi
SERVER_JS="${DECK_SERVER_JS:-$HOME/termhub/server/server.js}"
if [ ! -f "$SERVER_JS" ]; then
  echo "未找到 server.js：$SERVER_JS" >&2
  exit 1
fi

is_running() {
  (cd /mnt/c && "$TASKLIST_EXE" /FI "IMAGENAME eq Deck.exe" /NH </dev/null 2>/dev/null) \
    | tr -d '\r' | grep -qi '^Deck\.exe'
}

if is_running; then
  if [ "$KILL_RUNNING" -eq 1 ]; then
    echo "正在关闭已运行的 Deck.exe..."
    (cd /mnt/c && "$TASKKILL_EXE" /IM Deck.exe /F </dev/null >/dev/null 2>&1) || true
    sleep 0.5
  else
    echo "Deck.exe 正在运行，请先关闭或使用 scripts/install.sh --kill" >&2
    exit 1
  fi
fi

mkdir -p "$DEST"
cp -f "$BUILD_OUT/Deck.exe" \
      "$BUILD_OUT/Deck.exe.config" \
      "$BUILD_OUT/Microsoft.Terminal.Wpf.dll" \
      "$BUILD_OUT/Microsoft.Terminal.Control.dll" \
      "$DEST/"
[ -f "$BUILD_OUT/Deck.pdb" ] && cp -f "$BUILD_OUT/Deck.pdb" "$DEST/" || true

cat > "$DEST/config.json" <<EOF
{
  "distro": "$DISTRO",
  "user": "$(id -un)",
  "node": "$NODE_BIN",
  "server": "$SERVER_JS",
  "cwd": "$ROOT"
}
EOF

echo "安装完成：$DEST_WIN\\Deck.exe"
echo "配置：$DEST_WIN\\config.json（distro=$DISTRO, server=$SERVER_JS）"
