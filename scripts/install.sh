#!/usr/bin/env bash
# 构建并装到 %LOCALAPPDATA%\Programs\Deck，用 scripts/install.sh --check 只看会做什么、不动任何东西。
# 不关正在运行的 Deck：正在用的 exe 改名让位，旧窗口照常用，退出后再打开就是新版。
set -euo pipefail
cd "$(dirname "$0")/.."
CHECK=; [ "${1:-}" != --check ] || CHECK=1
winpath() { wslpath -u "$(cd /mnt/c && cmd.exe /c "echo %$1%" 2>/dev/null </dev/null | tr -d '\r\n')"; }
APPS=${DECK_APPS:-$(winpath LOCALAPPDATA)/Programs}
OLDSTATE=${DECK_OLDSTATE:-$(winpath LOCALAPPDATA)/Deck/state.json}
SETTINGS=${DECK_SETTINGS:-$(winpath APPDATA)/DeckWeb/settings.json}
BRIDGE=${DECK_BRIDGE:-$HOME/.local/bin/deck}
DIR="$APPS/Deck"
do_() { echo "  $1"; shift; [ -n "$CHECK" ] || "$@"; }

if [ -z "$CHECK" ]; then
  scripts/build.sh
  (cd wsl && go build -o "$OLDPWD/bin/deck" .)
  mkdir -p "$DIR" "$(dirname "$BRIDGE")" "$(dirname "$SETTINGS")"
fi

# WPF 旧版整套留作备份：改名后仍能双击打开
if [ -f "$DIR/Deck.exe.config" ]; then
  do_ "旧版 Deck.exe 改名为 Deck-wpf.exe 留作备份" mv "$DIR/Deck.exe" "$DIR/Deck-wpf.exe"
  do_ "旧版的 .config 一起改名" mv "$DIR/Deck.exe.config" "$DIR/Deck-wpf.exe.config"
  [ ! -f "$BRIDGE" ] || do_ "旧的 $BRIDGE 备份为 $BRIDGE-wpf" cp -p "$BRIDGE" "$BRIDGE-wpf"
elif [ -f "$DIR/Deck.exe" ]; then
  [ -n "$CHECK" ] || rm -f "$DIR"/Deck-prev-*.exe 2>/dev/null || true # 还在运行的删不掉，下次再删
  do_ "上一版改名为 Deck-prev-*.exe" mv "$DIR/Deck.exe" "$DIR/Deck-prev-$(date +%s).exe"
fi
do_ "装上新的 $DIR/Deck.exe" cp bin/DeckWeb.exe "$DIR/Deck.exe"
# 先写到旁边再改名，正在运行的那份不受影响
install_bridge() { cp bin/deck "$BRIDGE.new" && mv -f "$BRIDGE.new" "$BRIDGE"; }
do_ "更新 $BRIDGE" install_bridge
write_config() { printf '{\n  "distro": "%s",\n  "user": "%s",\n  "bridge": "%s",\n  "cwd": "%s"\n}\n' "$WSL_DISTRO_NAME" "$(id -un)" "$BRIDGE" "$HOME" > "$DIR/config.json"; }
do_ "写 $DIR/config.json" write_config

# 第一次装：把旧版的工作台搬过来
if [ -f "$OLDSTATE" ] && [ ! -f "$SETTINGS" ]; then
  import_state() { python3 -I - "$OLDSTATE" "$SETTINGS" <<'PY'
import json, sys
old = json.load(open(sys.argv[1], encoding="utf-8-sig"))
new = {"workspaces": old.get("openWorkspaces") or [], "workspace": old.get("activeWorkspace") or "", "previewWidth": int(old.get("previewWidth") or 0)}
json.dump(new, open(sys.argv[2], "w", encoding="utf-8"), ensure_ascii=False)
PY
  }
  do_ "把旧版的工作台列表搬到 $SETTINGS" import_state
fi
if [ -n "$CHECK" ]; then echo "以上只是预览，什么都没动。"; else echo "装好了。从开始菜单或任务栏打开 Deck 就是新版。"; fi
