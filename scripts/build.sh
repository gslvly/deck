#!/usr/bin/env bash
# 编译 Deck Windows 端（WPF / net48 / x64）
# 用法：scripts/build.sh [Release|Debug]
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
CONFIG=${1:-Release}
NUPKG=${DECK_TERMINAL_NUPKG:-"$HOME/termhub-dl/nuget/terminal.wpf.1.25.nupkg"}
LIB_DIR="$ROOT/win/lib"

# 1. 从本地 nupkg 提取 Microsoft.Terminal.Wpf.dll 和 native Microsoft.Terminal.Control.dll
if [ ! -f "$LIB_DIR/Microsoft.Terminal.Wpf.dll" ] || [ ! -f "$LIB_DIR/Microsoft.Terminal.Control.dll" ]; then
  if [ ! -f "$NUPKG" ]; then
    echo "缺少 Terminal.Wpf 包：$NUPKG" >&2
    exit 1
  fi
  mkdir -p "$LIB_DIR"
  python3 - "$NUPKG" "$LIB_DIR" <<'PY'
import os, sys, zipfile

nupkg, out_dir = sys.argv[1], sys.argv[2]
targets = {
    "lib/net472/Microsoft.Terminal.Wpf.dll": "Microsoft.Terminal.Wpf.dll",
    "runtimes/win-x64/native/Microsoft.Terminal.Control.dll": "Microsoft.Terminal.Control.dll",
}
with zipfile.ZipFile(nupkg, "r") as z:
    by_norm = {name.replace("\\", "/"): name for name in z.namelist()}
    for src, dst in targets.items():
        if src not in by_norm:
            raise SystemExit(f"nupkg 中缺少 {src}")
        with open(os.path.join(out_dir, dst), "wb") as f:
            f.write(z.read(by_norm[src]))
print(f"已提取 Terminal.Wpf DLL 到 {out_dir}")
PY
fi

# 1.5 确保 Deck 图标存在（由 scripts/mkicon.js 生成）
if [ ! -f "$ROOT/win/assets/icon.ico" ]; then
  if command -v node >/dev/null 2>&1; then
    node "$ROOT/scripts/mkicon.js" "$ROOT/win/assets"
  else
    echo "缺少 $ROOT/win/assets/icon.ico 且未找到 node" >&2
    exit 1
  fi
fi

# 2. 查找 dotnet SDK（优先 ~/.dotnet/dotnet）
DOTNET=""
if [ -x "$HOME/.dotnet/dotnet" ]; then
  DOTNET="$HOME/.dotnet/dotnet"
elif command -v dotnet >/dev/null 2>&1; then
  DOTNET=$(command -v dotnet)
else
  echo "未找到 .NET SDK。请先安装到 ~/.dotnet：" >&2
  echo "  curl -fsSL https://dot.net/v1/dotnet-install.sh | bash -s -- --channel 8.0 --install-dir ~/.dotnet --no-path" >&2
  exit 1
fi

# Ubuntu 26.04 等无旧版 libicu 的环境需要开启 invariant globalization
export DOTNET_SYSTEM_GLOBALIZATION_INVARIANT="${DOTNET_SYSTEM_GLOBALIZATION_INVARIANT:-1}"
export DOTNET_CLI_TELEMETRY_OPTOUT=1

"$DOTNET" build "$ROOT/win/Deck.csproj" -c "$CONFIG" --nologo
echo "构建产物：$ROOT/win/bin/$CONFIG/net48/Deck.exe"
