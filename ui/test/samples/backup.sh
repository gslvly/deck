#!/usr/bin/env bash
# 每天备份一次，只留最近几份
set -euo pipefail

KEEP=${KEEP:-7}
target="/var/backups/app"
export LANG=C.UTF-8

log() {
  local level="$1"; shift
  echo "[$(date +%F)] $level: $*" >&2
}

backup() {
  local name="$target/$(date +%s).tar.gz"
  mkdir -p "$target"
  if ! tar -czf "$name" --exclude='*.log' /srv/app; then
    log error "没打成包：$name"
    return 1
  fi
  log info "好了 $name"
}

for arg in "$@"; do
  case "$arg" in
    -h | --help) echo '用法：backup.sh [--list]'; exit 0 ;;
    --list) LIST=1 ;;
    *) log warn "不认识 $arg" ;;
  esac
done

backup
if [[ -n "${LIST:-}" && $KEEP -gt 0 ]]; then
  ls -1t "$target" | head -n $((KEEP + 1)) | while read -r name; do
    echo "$target/$name"
  done
fi

cat <<EOF
目录：$target
EOF
