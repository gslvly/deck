#!/usr/bin/env bash
# 构建 Windows 端 bin/DeckWeb.exe（界面打包在里面）
set -euo pipefail
cd "$(dirname "$0")/.."
(cd ui && rm -rf dist/assets && npm run -s build)
scripts/remote.sh
GOOS=windows CGO_ENABLED=0 go build -trimpath -ldflags '-s -w -H windowsgui' -o bin/DeckWeb.exe ./shell
ls -lh bin/DeckWeb.exe | awk '{print $5, $9}'
