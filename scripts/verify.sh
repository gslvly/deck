#!/usr/bin/env bash
# 自测：各开一个不抢焦点的窗口同时测终端、侧栏、文件预览、资源管理器右键打开、开机自启和右下角入口，量数据、截图、统计内存，完了只结束自己开的。
# 不碰键鼠，不动正在用的 Deck。只测一部分：scripts/verify.sh dock
set -euo pipefail
cd "$(dirname "$0")/.."
(cd wsl && go build -o "$OLDPWD/bin/deck" .)
BRIDGE="$PWD/bin/deck"
PARTS=("$@"); [ $# -gt 0 ] || PARTS=(terminal folders agents preview markdown explorer autostart dock)
WINTMP=$(cd /mnt/c && cmd.exe /c 'echo %TEMP%' 2>/dev/null </dev/null | tr -d '\r\n')
DIR="$(wslpath -u "$WINTMP")/deck-web-verify"
mkdir -p "$DIR"
cp bin/DeckWeb.exe scripts/verify.ps1 "$DIR/"
cd "$DIR"
# 侧栏自测用的目录；设置里先放好两个工作台，当成上次留下的
FOLDERS=/tmp/deck-web-folders
AGENTS=/tmp/deck-web-agents
EXPLORER=/tmp/deck-web-explorer
AUTOSTART=/tmp/deck-web-autostart
TRASH=/tmp/deck-web-trash
PREVIEW=/tmp/deck-web-preview MARKDOWN=/tmp/deck-web-markdown
cleanup() {
  rm -rf "$FOLDERS" "$AGENTS" "$EXPLORER" "$AUTOSTART" "$PREVIEW" "$MARKDOWN" "$TRASH"
  # verify.ps1 自己会清；这里管它被中途打断的情况
  if [[ " ${PARTS[*]} " = *" explorer "* ]]; then reg.exe delete 'HKCU\Software\DeckWebSelfTest' /f </dev/null >/dev/null 2>&1 || true; fi
  if [[ " ${PARTS[*]} " = *" autostart "* ]]; then reg.exe delete 'HKCU\Software\DeckWebSelfTest-autostart' /f </dev/null >/dev/null 2>&1 || true; fi
}
trap cleanup EXIT
rm -rf "$FOLDERS" "$AGENTS" "$EXPLORER" "$AUTOSTART" "$PREVIEW" "$MARKDOWN" "$TRASH"
mkdir -p "$AUTOSTART" "$EXPLORER"/{last,"中文 目录"} "$DIR/explorer/冷 启动" "$DIR/explorer/盘 上"
mkdir -p "$FOLDERS"/{old/web,api/{src/deep,docs,.git,'带 空格'},new/web/sub}
touch "$FOLDERS"/api/{README.md,go.mod,.env,file2.txt,file10.txt}
# 冒充智能体：把参数设成标题，之后每收到一行就当成一次 hook 事件
mkdir -p "$AGENTS"/{shop,blog/web,idle}
cat > "$AGENTS/claude" <<EOF
#!/bin/sh
[ -z "\$1" ] || printf '\033]0;✳ %s\007' "\$1"
while read -r e; do printf '%s' "\$e" | "$BRIDGE" hook; done
EOF
chmod +x "$AGENTS/claude"
cp "$AGENTS/claude" "$AGENTS/codex"
# 预览自测用的文件：各种换行、编码、大小
mkdir -p "$PREVIEW" "$MARKDOWN/docs"
printf 'function add(a, b) {\n  return a + b\n}\n' > "$PREVIEW/a.js"
printf '第一行\r\n第二行\n第三行\r\n' > "$PREVIEW/crlf.txt"
printf '\xc4\xe3\xba\xc3\n' > "$PREVIEW/gbk.txt"
printf 'a\0b' > "$PREVIEW/data.bin"
seq -f "%040.0f" 1 30000 > "$PREVIEW/big.txt"
seq 1 500 > "$PREVIEW/long.txt"
touch "$PREVIEW/empty.txt"
cp "$OLDPWD/assets/icon.png" "$PREVIEW/icon.png"
cp "$OLDPWD/assets/icon.png" "$MARKDOWN/docs/图 1.png"
printf '# 指南\n\n%s\n## 安装\n\n[回去](../README.md)\n' "$(printf '说明\n\n%.0s' {1..60})" > "$MARKDOWN/docs/guide.md"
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
run() {
  mkdir -p "$1"
  rm -f "$1"/{result.json,result.json.settings,shot.png,dock.png}
  if [ "$1" = folders ]; then
    printf '{"workspaces":["%s/old/web","%s/api"],"workspace":"%s/api"}' "$FOLDERS" "$FOLDERS" "$FOLDERS" > "$1/result.json.settings"
  fi
  if [ "$1" = agents ]; then
    printf '{"workspaces":["%s/shop","%s/blog","%s/idle"],"workspace":"%s/shop","showAgents":true}' "$AGENTS" "$AGENTS" "$AGENTS" "$AGENTS" > "$1/result.json.settings"
  fi
  if [ "$1" = explorer ]; then printf '{"workspaces":["%s/last"],"workspace":"%s/last"}' "$EXPLORER" "$EXPLORER" > "$1/result.json.settings"; fi
  if [ "$1" = autostart ]; then printf '{"workspaces":["%s"],"workspace":"%s"}' "$AUTOSTART" "$AUTOSTART" > "$1/result.json.settings"; fi
  if [ "$1" = preview ]; then printf '{"workspaces":["%s"],"workspace":"%s"}' "$PREVIEW" "$PREVIEW" > "$1/result.json.settings"; fi
  if [ "$1" = markdown ]; then printf '{"workspaces":["%s"],"workspace":"%s","previewWidth":600}' "$MARKDOWN" "$MARKDOWN" > "$1/result.json.settings"; fi
  timeout 70 powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$(wslpath -w "$DIR/verify.ps1")" \
    -Distro "$WSL_DISTRO_NAME" -Bridge "$BRIDGE" -Part "$1" </dev/null 2>&1 | tr -d '\r' > "$1/log.txt"
}
for p in "${PARTS[@]}"; do run "$p" & done
wait
failed=0
for p in "${PARTS[@]}"; do
  echo "== $p（截图在 $DIR/$p）"
  cat "$p/log.txt"
  if ! [ -s "$p/result.json" ] || grep -q '"error"' "$p/result.json"; then failed=1; echo "!! $p 没通过"; fi
done
exit $failed
