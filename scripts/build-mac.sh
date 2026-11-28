#!/usr/bin/env bash
# Builds orOS for Mac (launcher/macos.go) on a macOS machine:
#   out/mac/orOS-<version>-mac.dmg       to open and drag to Applications
#   out/mac/orOS-<version>-mac.zip       what the launcher updates itself with
#   out/mac/install-mac.sh               the one-line Terminal install
# each with a .sha256 beside it.
#
# Usage: scripts/build-mac.sh <version> <orOS app folder>
# The app folder is the app/ of the lite zip of the same build, so every
# form of this release serves the same orOS commit.
# Needs: Xcode command line tools (clang, lipo, codesign, iconutil, sips,
# hdiutil, ditto), go, and gh (with GH_TOKEN) for orOS Drive.
#
# No Apple Developer account (Chris 2026-11-28): the app is signed ad hoc
# only, which Apple Silicon needs to run it at all; Gatekeeper asks once
# (README "orOS for Mac").
set -euo pipefail

VERSION="${1:?version}"
APP_SRC="${2:?orOS app folder}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$ROOT/out/mac"
WORK="$(mktemp -d)"
BUNDLE="$WORK/dmg/orOS.app"
RES="$BUNDLE/Contents/Resources"
export MACOSX_DEPLOYMENT_TARGET=11.0
rm -rf "$OUT" && mkdir -p "$OUT" "$BUNDLE/Contents/MacOS" "$RES"
test -f "$APP_SRC/index.html" -a -f "$APP_SRC/shell.js"

echo "== launcher $VERSION (arm64 + x86_64)"
# cgo for the menu bar icon (fyne.io/systray) and the reopen event.
for arch in arm64 amd64; do
  carch="$arch"; [ "$arch" = amd64 ] && carch=x86_64
  (cd "$ROOT/launcher" &&
    CGO_ENABLED=1 GOOS=darwin GOARCH=$arch CC="clang -arch $carch" \
      go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$WORK/orOS-$arch" .)
done
lipo -create -output "$BUNDLE/Contents/MacOS/orOS" "$WORK/orOS-arm64" "$WORK/orOS-amd64"
lipo -info "$BUNDLE/Contents/MacOS/orOS"

echo "== orOS Drive"
# The latest orOS Drive release, built from its tagged source (it ships no
# Mac build of its own). Mirrored folders only: the disk in Finder would
# need a signed File Provider extension or macFUSE.
DRIVE_TAG="$(gh release view --repo koulaxizis/oros-drive --json tagName -q .tagName)"
gh api "repos/koulaxizis/oros-drive/tarball/$DRIVE_TAG" > "$WORK/drive.tar.gz"
mkdir -p "$WORK/drive" && tar -xzf "$WORK/drive.tar.gz" -C "$WORK/drive" --strip-components 1
# cgo: its own menu bar icon (fyne.io/systray), shown only when orOS does
# not manage it.
for arch in arm64 amd64; do
  carch="$arch"; [ "$arch" = amd64 ] && carch=x86_64
  (cd "$WORK/drive" && CGO_ENABLED=1 GOOS=darwin GOARCH=$arch CC="clang -arch $carch" \
    go build -trimpath -ldflags "-s -w -X main.version=${DRIVE_TAG#v}" -o "$WORK/orosdrive-$arch" ./cmd/orosdrive)
done
mkdir -p "$RES/drive/darwin"
lipo -create -output "$RES/drive/darwin/orosdrive" "$WORK/orosdrive-arm64" "$WORK/orosdrive-amd64"
codesign --force --sign - "$RES/drive/darwin/orosdrive"

echo "== orOS"
cp -R "$APP_SRC" "$RES/app"
touch "$RES/installed"

echo "== icon"
ICONSET="$WORK/orOS.iconset"
mkdir -p "$ICONSET"
for s in 16 32 128 256 512; do
  sips -z $s $s "$ROOT/launcher/icons/oros.png" --out "$ICONSET/icon_${s}x${s}.png" >/dev/null
  d=$((s * 2))
  sips -z $d $d "$ROOT/launcher/icons/oros.png" --out "$ICONSET/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$ICONSET" -o "$RES/orOS.icns"

echo "== licences"
mkdir -p "$RES/LICENSES"
cp "$ROOT/LICENSE" "$RES/LICENSES/orOS-Portable-MIT.txt"
if [ -f "$APP_SRC/LICENSE" ]; then cp "$APP_SRC/LICENSE" "$RES/LICENSES/orOS-MIT.txt"; fi
cp "$ROOT/packaging/CREDITS.txt" "$RES/LICENSES/CREDITS.txt"
cp "$(go env GOROOT)/LICENSE" "$RES/LICENSES/Go-BSD.txt"
for m in "fyne.io/systray:systray-Apache-2.0.txt" "golang.org/x/sys:golang-x-sys-BSD.txt" \
         "github.com/ProtonMail/go-crypto:go-crypto-BSD.txt" "github.com/cloudflare/circl:circl-BSD.txt" \
         "golang.org/x/crypto:golang-x-crypto-BSD.txt" "github.com/ulikunitz/xz:xz-BSD.txt" \
         "github.com/klauspost/compress:klauspost-compress-BSD.txt"; do
  mdir="$(cd "$ROOT/launcher" && go list -m -f '{{.Dir}}' "${m%%:*}")"
  cp "$mdir/LICENSE" "$RES/LICENSES/${m#*:}"
done
cp "$WORK/drive/LICENSE" "$RES/LICENSES/orOS-Drive-MIT.txt"
printf '%s\n' "orOS Drive ${DRIVE_TAG}: https://github.com/koulaxizis/oros-drive/tree/$DRIVE_TAG" \
  "Its Go modules are listed in its go.mod at that tag." > "$RES/LICENSES/orOS-Drive-SOURCE.txt"

echo "== Info.plist"
NUMVER="${VERSION%%-*}"
cat > "$BUNDLE/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key><string>en</string>
	<key>CFBundleDisplayName</key><string>orOS</string>
	<key>CFBundleExecutable</key><string>orOS</string>
	<key>CFBundleIconFile</key><string>orOS</string>
	<key>CFBundleIdentifier</key><string>online.useoros.app</string>
	<key>CFBundleInfoDictionaryVersion</key><string>6.0</string>
	<key>CFBundleName</key><string>orOS</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>$NUMVER</string>
	<key>CFBundleVersion</key><string>$NUMVER</string>
	<key>LSApplicationCategoryType</key><string>public.app-category.productivity</string>
	<key>LSMinimumSystemVersion</key><string>11.0</string>
	<key>LSUIElement</key><true/>
	<key>NSHighResolutionCapable</key><true/>
	<key>NSHumanReadableCopyright</key><string>MIT License, orOS contributors</string>
</dict>
</plist>
EOF
plutil -lint "$BUNDLE/Contents/Info.plist"

echo "== ad-hoc signature"
codesign --force --sign - --timestamp=none "$BUNDLE"
codesign --verify --strict --verbose=2 "$BUNDLE"

echo "== zip, dmg, install script"
ditto -c -k --keepParent "$BUNDLE" "$OUT/orOS-$VERSION-mac.zip"
ln -s /Applications "$WORK/dmg/Applications"
cp "$ROOT/packaging/mac/READ-ME-FIRST.txt" "$WORK/dmg/READ ME FIRST - ΔΙΑΒΑΣΕ ΜΕ.txt"
hdiutil create -quiet -volname "orOS $NUMVER" -srcfolder "$WORK/dmg" -ov -format UDZO "$OUT/orOS-$VERSION-mac.dmg"
cp "$ROOT/packaging/mac/install-mac.sh" "$OUT/install-mac.sh"
(cd "$OUT" && for f in "orOS-$VERSION-mac.dmg" "orOS-$VERSION-mac.zip" install-mac.sh; do
  shasum -a 256 "$f" > "$f.sha256"
done && shasum -a 256 -c ./*.sha256)
rm -rf "$WORK"
ls -lh "$OUT"
