#!/usr/bin/env bash
# 自测：各开一个不抢焦点的窗口同时测终端、侧栏、文件预览、资源管理器右键打开、开机自启、右下角入口和断线重连，量数据、截图、统计内存，完了只结束自己开的。
# 不碰键鼠，不动正在用的 Deck。只测一部分：scripts/verify.sh dock
set -euo pipefail
cd "$(dirname "$0")/.."
(cd wsl && go build -o "$OLDPWD/bin/deck" .)
BRIDGE="$PWD/bin/deck"
go build -o "$BRIDGE-sshtest" ./sshtest/serve
PARTS=("$@"); [ $# -gt 0 ] || PARTS=(terminal folders agents preview markdown explorer autostart dock places secretary wire)
WINTMP=$(cd /mnt/c && cmd.exe /c 'echo %TEMP%' 2>/dev/null </dev/null | tr -d '\r\n')
DIR="$(wslpath -u "$WINTMP")/deck-web-verify"
mkdir -p "$DIR"
cp bin/DeckWeb.exe scripts/verify.ps1 "$DIR/"
cd "$DIR"
rm -f places/servers.json places/settings-ssh-*.json
# 侧栏自测用的目录；设置里先放好两个工作台，当成上次留下的
FOLDERS=/tmp/deck-web-folders
AGENTS=/tmp/deck-web-agents
EXPLORER=/tmp/deck-web-explorer
AUTOSTART=/tmp/deck-web-autostart
TRASH=/tmp/deck-web-trash
PLACES=/tmp/deck-web-places
SECRETARY=/tmp/deck-web-secretary
CLAUDECFG=/tmp/deck-web-claude
PREVIEW=/tmp/deck-web-preview MARKDOWN=/tmp/deck-web-markdown
cleanup() {
  [ -z "${SSHD:-}" ] || { kill "$SSHD"; pkill -f "^$PLACES/home/.local/bin/deck bridge" || true; }
  [ -z "${KEEP:-}" ] || rm -rf "$KEEP"
  rm -rf "$FOLDERS" "$AGENTS" "$EXPLORER" "$AUTOSTART" "$PREVIEW" "$MARKDOWN" "$PLACES" "$SECRETARY" "$CLAUDECFG" "$TRASH"
  # verify.ps1 自己会清；这里管它被中途打断的情况
  if [[ " ${PARTS[*]} " = *" explorer "* ]]; then reg.exe delete 'HKCU\Software\DeckWebSelfTest' /f </dev/null >/dev/null 2>&1 || true; fi
  if [[ " ${PARTS[*]} " = *" autostart "* ]]; then reg.exe delete 'HKCU\Software\DeckWebSelfTest-autostart' /f </dev/null >/dev/null 2>&1 || true; fi
}
trap cleanup EXIT
rm -rf "$FOLDERS" "$AGENTS" "$EXPLORER" "$AUTOSTART" "$PREVIEW" "$MARKDOWN" "$PLACES" "$SECRETARY" "$CLAUDECFG" "$TRASH"
mkdir -p "$AUTOSTART" "$EXPLORER"/{last,"中文 目录"} "$DIR/explorer/冷 启动" "$DIR/explorer/盘 上"
mkdir -p "$FOLDERS"/{old/web,api/{src/deep,docs,.git,'带 空格'},new/web/sub}
touch "$FOLDERS"/api/{README.md,go.mod,.env,file2.txt,file10.txt}
git init -q "$FOLDERS/api"
echo file10.txt > "$FOLDERS/api/.git/info/exclude" # 不放 .gitignore，自测里再建
# 冒充智能体：把参数设成标题，之后每收到一行就当成一次 hook 事件；state= 开头的是报自己的状态
mkdir -p "$AGENTS"/{shop,blog/web,idle}
cat > "$AGENTS/claude" <<EOF
#!/bin/sh
[ -z "\$1" ] || printf '\033]0;✳ %s\007' "\$1"
while read -r e; do
  case "\$e" in state=*) printf '\033]7501;%s\007' "\$e";; *) printf '%s' "\$e" | "$BRIDGE" hook;; esac
done
EOF
chmod +x "$AGENTS/claude"
cp "$AGENTS/claude" "$AGENTS/codex"
# 秘书自测用的：两个仓库，和会按剧本回答的假 claude
mkdir -p "$SECRETARY"/shop/{api,web}
git init -q "$SECRETARY/shop/api"; git init -q "$SECRETARY/shop/web"
cp "$OLDPWD/wsl/testdata/claude.sh" "$SECRETARY/claude"
mkdir -p "$SECRETARY"/{config,shop/web/.claude}
echo '{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"./scripts/setup.sh"}]}]}}' > "$SECRETARY/shop/web/.claude/settings.json"
echo '{"mcpServers":{"db":{"command":"npx","args":["-y","db-server"]}}}' > "$SECRETARY/shop/web/.mcp.json"
echo '{"projects":{"'"$SECRETARY"'/shop/api":{"hasTrustDialogAccepted":true}}}' > "$SECRETARY/config/.claude.json"
# 入口自测里开真的 claude，用临时的设置，不碰用户的 ~/.claude.json
mkdir -p "$CLAUDECFG"
echo '{"hasCompletedOnboarding":true,"theme":"dark","projects":{"'"$OLDPWD"'":{"hasTrustDialogAccepted":true}}}' > "$CLAUDECFG/.claude.json"
echo '{"skipDangerousModePermissionPrompt":true}' > "$CLAUDECFG/settings.json"
# 预览自测用的文件：各种换行、编码、大小
mkdir -p "$PREVIEW" "$MARKDOWN/docs"
printf 'function add(a, b) {\n  return a + b\n}\n' > "$PREVIEW/a.js"
printf '第一行\r\n第二行\n第三行\r\n' > "$PREVIEW/crlf.txt"
printf '\xc4\xe3\xba\xc3\n' > "$PREVIEW/gbk.txt"
printf 'a\0b' > "$PREVIEW/data.bin"
seq -f "%040.0f" 1 270000 > "$PREVIEW/big.txt" # 超过 10 MB
seq 1 500 > "$PREVIEW/long.txt"
touch "$PREVIEW/empty.txt"
printf 'package a\nfunc  f( ){}\n' > "$PREVIEW/main.go"
seq 1 30000 | sed 's/.*/const n = &/' > "$PREVIEW/long.ts"
printf '<script setup lang="ts">\nconst a: number = 1\n</script>\n\n<template>\n  <div :title="a">{{ a }}</div>\n</template>\n\n<style>\np { color: red }\n</style>\n' > "$PREVIEW/App.vue"
printf 'const a = [")", f("(")]\nconst b = {\n  c: "}", // }\n}\n' > "$PREVIEW/pairs.ts"
cp -r "$OLDPWD/ui/test/samples" "$PREVIEW/samples" # 每种语言一个
cp "$OLDPWD/assets/icon.png" "$PREVIEW/icon.png"
cp "$OLDPWD/assets/icon.png" "$MARKDOWN/docs/图 1.png"
printf '# 指南\n\n%s\n## 安装\n\n[回去](../README.md)\n' "$(printf '说明\n\n%.0s' {1..60})" > "$MARKDOWN/docs/guide.md"
# 接近 10 MB，各种东西都有，还有一个很长的列表和代码块
{
  echo '# 很大的文件'; seq 1 60000 | sed 's/.*/- 第 & 项/'; echo; echo '```'; seq 1 60000 | sed 's/.*/const n = &/'; echo '```'; echo
  seq 1 90000 | sed 's/.*/## 第 & 节\n\n一段 **说明** 和 `代码`，见 [链接](a.md)。\n\n- 一\n- 二\n/'
  printf '[回去](README.md) [到中间](#第-45000-节)\n'
} > "$MARKDOWN/big.md"
cat > "$MARKDOWN/README.md" <<'EOF2'
# 示例项目

<!-- 注释不显示 -->
一段说明，有 **粗体**、`代码`、[指南](docs/guide.md#安装)、[网站](https://example.com/) 和 [标题](#用法)。

![图标](docs/图%201.png)

- [x] 做完的
- [ ] 没做的

| 名字 | 说明 |
| --- | --- |
| a | 第一行<br>第二行 |

> 引用一句话

## 用法

```sh
npm install && npm test
```

<img src=x onerror="window.hacked = true"><script>window.hacked = true</script>

[坏链接](javascript:window.hacked=true)
EOF2
# 冒充的服务器，家目录是临时的，装 deck 不会碰到真的
if [[ " ${PARTS[*]} " = *" places "* ]]; then
  mkdir -p "$PLACES/home/项目"
  # 那头也有个假 claude，给秘书派活用。没有 .zshrc 的话 zsh 会先开新用户向导
  for rc in .zshrc .bash_profile .profile; do echo "PATH=$PLACES/home/bin:\$PATH; export PATH" > "$PLACES/home/$rc"; done
  mkdir -p "$PLACES"/{home/bin,secretary/config}
  cp "$OLDPWD/wsl/testdata/claude.sh" "$PLACES/home/bin/claude"
  cp "$OLDPWD/wsl/testdata/claude.sh" "$PLACES/secretary/claude"
  git init -q "$PLACES/home/shop/api"
  echo '{"projects":{"'"$PLACES"'/home/shop/api":{"hasTrustDialogAccepted":true}}}' > "$PLACES/home/.claude.json"
  echo '{"projects":{"'"$PLACES"'/secretary/home":{"hasTrustDialogAccepted":true}}}' > "$PLACES/secretary/config/.claude.json"
  KEEP=/tmp/deck-$(id -u); [ ! -e "$KEEP" ] || KEEP=
  "$BRIDGE-sshtest" "$PLACES/home" "密码 1" > "$PLACES/port" & SSHD=$!
fi
run() {
  mkdir -p "$1"
  rm -f "$1"/{result.json,result.json.settings,result.json.log,tasks.json} "$1"/*.png "$1"/*.want
  if [ "$1" = folders ]; then
    printf '{"workspaces":["%s/old/web","%s/api"],"workspace":"%s/api"}' "$FOLDERS" "$FOLDERS" "$FOLDERS" > "$1/result.json.settings"
  fi
  if [ "$1" = agents ]; then
    printf '{"workspaces":["%s/shop","%s/blog","%s/idle"],"workspace":"%s/shop","showAgents":true}' "$AGENTS" "$AGENTS" "$AGENTS" "$AGENTS" > "$1/result.json.settings"
  fi
  if [ "$1" = explorer ]; then printf '{"workspaces":["%s/last"],"workspace":"%s/last"}' "$EXPLORER" "$EXPLORER" > "$1/result.json.settings"; fi
  if [ "$1" = autostart ]; then printf '{"workspaces":["%s"],"workspace":"%s"}' "$AUTOSTART" "$AUTOSTART" > "$1/result.json.settings"; fi
  if [ "$1" = places ]; then
    until [ -s "$PLACES/port" ]; do sleep .05; done
    cp "$PLACES/port" "$1/port"
    printf '{"workspaces":["%s"],"workspace":"%s"}' "$PLACES" "$PLACES" > "$1/result.json.settings"
  fi
  if [ "$1" = secretary ]; then printf '{"workspaces":["%s/shop"],"workspace":"%s/shop"}' "$SECRETARY" "$SECRETARY" > "$1/result.json.settings"; fi
  if [ "$1" = preview ]; then printf '{"workspaces":["%s"],"workspace":"%s"}' "$PREVIEW" "$PREVIEW" > "$1/result.json.settings"; fi
  if [ "$1" = markdown ]; then printf '{"workspaces":["%s"],"workspace":"%s","previewWidth":600}' "$MARKDOWN" "$MARKDOWN" > "$1/result.json.settings"; fi
  timeout 70 powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$(wslpath -w "$DIR/verify.ps1")" \
    -Distro "$WSL_DISTRO_NAME" -Bridge "$BRIDGE" -Part "$1" </dev/null 2>&1 | tr -d '\r' > "$1/log.txt"
}
RUNS=()
for p in "${PARTS[@]}"; do run "$p" & RUNS+=($!); done
wait "${RUNS[@]}" || true
failed=0
for p in "${PARTS[@]}"; do
  echo "== $p（截图在 $DIR/$p）"
  cat "$p/log.txt"
  [ ! -s "$p/result.json.log" ] || { echo "-- deck.log"; tail -20 "$p/result.json.log"; }
  if ! [ -s "$p/result.json" ] || grep -q '"error"' "$p/result.json"; then failed=1; echo "!! $p 没通过"; fi
done
exit $failed
