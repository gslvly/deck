#!/bin/bash
# 自测用的假 claude：像真的一样报状态（OSC 7501）、调用 --settings 里的 hook，回答是编的。
# 交代的话里有这些字，就照着演：「审批」停下来等人按键；「后台」话说完了命令还在跑；「慢慢」多干一会儿；「退出」自己退出。
# 文件夹名字带 stubborn 的，记过信任也还是先问。秘书这边，用户打 deck 开头的一行，就照着运行。
case "$1 $2" in # deck hire 开工前会问的；放一个 ~/logged-out 就是没登录
  '--version ') echo '2.1.358 (Claude Code)'; exit;;
  'auth status') [ -e "$HOME/logged-out" ] && echo '{"loggedIn":false,"authMethod":"none"}' && exit 1; echo '{"loggedIn":true}'; exit;;
esac
settings= prompt= resume=
while [ $# -gt 0 ]; do
  case $1 in
    --settings) settings=$2; shift;;
    --resume) resume=$2; shift;;
    --) prompt=$2; break;;
  esac
  shift
done
[ ! -f "$settings" ] || settings=$(<"$settings") # 秘书给的是文件
[[ $settings =~ \'([^\']+)\'\ crew\ ([a-z]+) ]] || { echo '没有给 hook'; exit 1; }
deck=${BASH_REMATCH[1]} role=${BASH_REMATCH[2]}
id=${resume:-$(printf '%08x-0000-4000-8000-000000000000' $$)}
[ "$resume" != gone ] || { echo 'No conversation found with session ID: gone'; exit 1; }
json() { local s=${1//\\/\\\\}; s=${s//\"/\\\"}; s=${s//$'\t'/ }; printf '%s' "${s//$'\n'/\\n}"; }
hook() { printf '{"hook_event_name":"%s","session_id":"%s"%s}' "$1" "$id" "$2" | "$deck" crew "$role" >/dev/null; }
status() { printf '\033]7501;state=%s\033\\' "$1"; }
stop() { hook Stop ",\"last_assistant_message\":\"$(json "$1")\",\"background_tasks\":[$2]"; }
turn() {
  status working
  hook UserPromptSubmit
  printf '● %s\r\n' "$1"
  [ ! -e "$HOME/heard" ] || printf '%s\n' "$1" >> "$HOME/heard" # 有这个文件就记一份，断着线也看得到
  case $1 in
    *慢慢*) sleep "${FAKE_SLOW:-1}";;
    *审批*)
      hook PreToolUse ',"tool_name":"Bash","tool_input":{}'
      hook PermissionRequest ',"tool_name":"Bash","tool_input":{"command":"npm test"}'
      # 装过 deck setup 的，还会照样再报一遍
      printf '{"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"npm test"}}' | "$deck" hook
      status blocked
      printf '要运行 npm test，可以吗？1 可以\r\n'
      IFS= read -rsn1 key
      printf '按了 %q\r\n' "$key"
      status working;;
    *后台*)
      stop '先停下，后台还在跑' '{"id":"a"}'
      sleep "${FAKE_SLOW:-1}"
      hook UserPromptSubmit;;
    *退出*) echo '坏掉了'; exit 3;;
  esac
  stop "做完了：$1"
  status done
}
printf '\033]7501;?\033\\'
IFS= read -rsd '\' -t 5 _ # 终端说支持
if [[ $PWD = *stubborn* ]]; then
  status blocked
  echo '信任这个文件夹吗？'
  IFS= read -rsn1 _
  status clear
fi
hook SessionStart
status idle
printf '\033]0;✳ %s\007' "$([ "$role" = secretary ] && echo 秘书 || echo 工人)"
echo "${resume:+接着聊}你好，有什么要办的？"
[ -z "$prompt" ] || turn "$prompt"
while printf '> ' && IFS= read -r line; do
  if [[ $line = *$'\033[200~'* ]]; then
    while [[ $line != *$'\033[201~'* ]]; do IFS= read -r more; line+=$'\n'$more; done
    line=${line//$'\033[200~'/}; line=${line//$'\033[201~'/}
  fi
  case $line in
    '') ;;
    'deck '*) (eval "\"\$deck\" ${line#deck }" 2>&1; echo "（退出码 $?）") & ;;
    *) turn "$line";;
  esac
done
