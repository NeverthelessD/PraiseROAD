#!/bin/bash
# PraiseROAD 맥 빌드 (맥에서만 돌아요 — 맥 빌드 서버 scripts/ci-mac.sh 가 불러요)
#   Go 엔진(darwin/arm64) + Swift 앱 껍데기(app/shell/main.swift) + 도우미(app/kit/praisekit.swift) → dist/PraiseROAD.app
#   → 앱 전체에 임시 서명(ad-hoc) → dist/PraiseROAD-<버전>.zip (업데이트용) · dist/PraiseROAD.zip (처음 설치용, 사용 가이드 포함)
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="$(tr -d ' \n' < "$ROOT/VERSION")"
DIST="$ROOT/dist"
APP="$DIST/PraiseROAD.app"
rm -rf "$DIST"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"

echo "▶ 엔진 테스트 · 빌드 (darwin/arm64, v$VERSION)"
( cd "$ROOT/engine" && go test ./... )
( cd "$ROOT/engine" && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 \
    go build -trimpath -ldflags "-s -w -X main.build=$VERSION" -o "$APP/Contents/Resources/praiseroad-engine" . )
chmod 755 "$APP/Contents/Resources/praiseroad-engine"

echo "▶ 앱 껍데기 빌드 (Swift)"
xcrun swiftc --version
xcrun --show-sdk-version
xcrun swiftc -O -target arm64-apple-macos13.0 \
  -o "$APP/Contents/MacOS/PraiseROAD" "$ROOT/app/shell/main.swift" \
  -framework AppKit -framework WebKit -framework UniformTypeIdentifiers
chmod 755 "$APP/Contents/MacOS/PraiseROAD"

echo "▶ 도우미 빌드 (Swift: 맥 글자 인식 Vision · 맥 안의 AI FoundationModels)"
KITFLAGS=()
SDKV="$(xcrun --show-sdk-version | cut -d. -f1)"
if [ "${SDKV:-0}" -ge 26 ]; then
  # macOS 26 보다 옛 맥에서도 도우미가 켜지게 FoundationModels 는 약하게(weak) 이어요
  KITFLAGS=(-Xlinker -weak_framework -Xlinker FoundationModels)
fi
xcrun swiftc -O -target arm64-apple-macos13.0 \
  -o "$APP/Contents/Resources/praisekit" "$ROOT/app/kit/praisekit.swift" \
  -framework AppKit -framework Vision -framework ImageIO "${KITFLAGS[@]+"${KITFLAGS[@]}"}"
chmod 755 "$APP/Contents/Resources/praisekit"
otool -L "$APP/Contents/Resources/praisekit" | sed 's/^/  /'

echo "▶ 아이콘 (AppIcon.png → AppIcon.icns)"
ICONSET="$DIST/AppIcon.iconset"
mkdir -p "$ICONSET"
for s in 16 32 128 256 512; do
  sips -z "$s" "$s" "$ROOT/app/AppIcon.png" --out "$ICONSET/icon_${s}x${s}.png" >/dev/null
  d=$((s * 2))
  sips -z "$d" "$d" "$ROOT/app/AppIcon.png" --out "$ICONSET/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$ICONSET" -o "$APP/Contents/Resources/AppIcon.icns"
rm -rf "$ICONSET"

sed "s/__VERSION__/$VERSION/g" "$ROOT/app/Info.plist" > "$APP/Contents/Info.plist"
plutil -lint "$APP/Contents/Info.plist"
printf '%s' "$VERSION" > "$APP/Contents/Resources/version.txt"
printf 'APPL????' > "$APP/Contents/PkgInfo"

echo "▶ 임시 서명 (ad-hoc) · 확인"
codesign --force --deep --sign - --timestamp=none "$APP"
codesign --verify --deep --strict --verbose=2 "$APP"
codesign -dv "$APP" 2>&1 | sed 's/^/  /'

echo "▶ 압축"
ditto -c -k --norsrc --keepParent "$APP" "$DIST/PraiseROAD-$VERSION.zip"
mkdir -p "$DIST/first/PraiseROAD"
ditto "$APP" "$DIST/first/PraiseROAD/PraiseROAD.app"
[ -f "$ROOT/docs/PraiseROAD_사용가이드.png" ] && cp "$ROOT/docs/PraiseROAD_사용가이드.png" "$DIST/first/PraiseROAD/"
ditto -c -k --norsrc --keepParent "$DIST/first/PraiseROAD" "$DIST/PraiseROAD.zip"

echo "▶ 업데이트 파일을 풀어도 서명이 그대로인지 확인 (앱의 업데이트 기능처럼 unzip)"
CHECK="$DIST/check"; rm -rf "$CHECK"; mkdir -p "$CHECK"
( cd "$CHECK" && unzip -q "$DIST/PraiseROAD-$VERSION.zip" )
codesign --verify --deep --strict "$CHECK/PraiseROAD.app"
[ "$(cat "$CHECK/PraiseROAD.app/Contents/Resources/version.txt")" = "$VERSION" ]
rm -rf "$CHECK"
echo "✔ dist/PraiseROAD-$VERSION.zip · dist/PraiseROAD.zip"
