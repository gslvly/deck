#!/usr/bin/env bash
# 构建 bin/Deck.app。加 --install 再装到 ~/Applications，并把 deck 命令放到 ~/.local/bin。
set -euo pipefail
cd "$(dirname "$0")/.."
APP=bin/Deck.app
(cd ui && rm -rf dist/assets && npm run -s build)
scripts/remote.sh
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources/bin"
# 最低支持的 macOS，编译、链接和 Info.plist 都用它。Go 链接时默认写 11，不一致的话每个目标文件都要警告一次
export MACOSX_DEPLOYMENT_TARGET=27.0
# private_mac_apis：右下角入口的网页要透明，macOS 没有公开的办法
go build -tags production,private_mac_apis -trimpath -ldflags "-s -w '-extldflags=-mmacosx-version-min=$MACOSX_DEPLOYMENT_TARGET -Wl,-no_warn_duplicate_libraries,-no_adhoc_codesign'" -o "$APP/Contents/MacOS/Deck" ./shell
(cd wsl && go build -trimpath -ldflags '-s -w' -o "$OLDPWD/$APP/Contents/Resources/bin/deck" .)
SET=$(mktemp -d)/icon.iconset
mkdir "$SET"
for n in 16 32 128 256 512; do
  sips -z $n $n assets/icon.png --out "$SET/icon_${n}x$n.png" >/dev/null
  sips -z $((n * 2)) $((n * 2)) assets/icon.png --out "$SET/icon_${n}x$n@2x.png" >/dev/null
done
iconutil -c icns "$SET" -o "$APP/Contents/Resources/icon.icns"
rm -rf "$(dirname "$SET")"
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>com.gslvly.deck</string>
<key>CFBundleName</key><string>Deck</string>
<key>CFBundleExecutable</key><string>Deck</string>
<key>CFBundleIconFile</key><string>icon</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>1.0.0</string>
<key>CFBundleVersion</key><string>1</string>
<key>LSMinimumSystemVersion</key><string>$MACOSX_DEPLOYMENT_TARGET</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
codesign --force --deep --sign - "$APP" # 没有开发者证书，只签给本机用
du -sh "$APP"
[ "${1:-}" = --install ] || exit 0
# 先放到旁边再改名，正在运行的那份不受影响，退出后再打开就是新版
mkdir -p ~/Applications ~/.local/bin
rm -rf ~/Applications/.Deck.new ~/Applications/.Deck.old
cp -R "$APP" ~/Applications/.Deck.new
[ ! -e ~/Applications/Deck.app ] || mv ~/Applications/Deck.app ~/Applications/.Deck.old
mv ~/Applications/.Deck.new ~/Applications/Deck.app
rm -rf ~/Applications/.Deck.old
cp "$APP/Contents/Resources/bin/deck" ~/.local/bin/deck.new && mv -f ~/.local/bin/deck.new ~/.local/bin/deck
echo "装好了：~/Applications/Deck.app"
