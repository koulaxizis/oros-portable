#!/usr/bin/env bash
# Tests orOS for Mac on a macOS machine (CI: a GitHub macOS runner, which
# has a desktop session and Google Chrome). Nobody on the team has a Mac,
# so this is the whole check before a release (Chris 2026-11-28).
#   1. the .dmg opens and holds an orOS.app with a valid ad-hoc signature,
#      a universal launcher and a universal orOS Drive;
#   2. orOS.app opened through LaunchServices (as from Finder) serves orOS
#      from the bundle, with its data in ~/Library/Application Support/orOS;
#   3. the Mail socket (/__oros/mail/sock) answers the orOS page and
#      refuses other origins;
#   4. opening orOS.app again (the reopen event) opens a window in an
#      installed Chromium-family browser with orOS's own profile;
#   5. the menu bar app ends cleanly.
# Usage: scripts/test-mac.sh <out/mac folder>
set -euo pipefail
OUT="${1:?out/mac folder}"
DMG="$(ls "$OUT"/orOS-*-mac.dmg)"
DATA="$HOME/Library/Application Support/orOS"
APPS="$(mktemp -d)/Applications"
mkdir -p "$APPS"
fail() { echo "FAIL: $*"; [ -f "$DATA/tray.log" ] && cat "$DATA/tray.log"; exit 1; }

if curl -fs http://localhost:47800/ >/dev/null; then fail "port 47800 is busy before the test"; fi
rm -rf "$DATA"

echo "== 1. the disk image"
MNT="$(mktemp -d)"
hdiutil attach -quiet -nobrowse -readonly -mountpoint "$MNT" "$DMG"
trap 'hdiutil detach -quiet "$MNT" 2>/dev/null || true; pkill -f "orOS.app/Contents/MacOS/orOS" 2>/dev/null || true' EXIT
test -L "$MNT/Applications" || fail "no Applications link in the dmg"
ls "$MNT"/READ*ME*FIRST* >/dev/null || fail "no read-me in the dmg"
ditto "$MNT/orOS.app" "$APPS/orOS.app"
hdiutil detach -quiet "$MNT"
APP="$APPS/orOS.app"
codesign --verify --strict --verbose=2 "$APP" || fail "signature"
lipo -info "$APP/Contents/MacOS/orOS" | grep -q 'x86_64 arm64\|arm64 x86_64' || fail "launcher is not universal"
lipo -info "$APP/Contents/Resources/drive/darwin/orosdrive" | grep -q 'x86_64 arm64\|arm64 x86_64' || fail "Drive is not universal"
"$APP/Contents/Resources/drive/darwin/orosdrive" version || fail "orOS Drive does not run"
"$APP/Contents/MacOS/orOS" version | grep -q '^oros-portable ' || fail "launcher version"
test -f "$APP/Contents/Resources/installed" -a -f "$APP/Contents/Resources/app/index.html" || fail "bundle layout"
plutil -extract LSUIElement raw "$APP/Contents/Info.plist" | grep -q true || fail "not a menu bar app"
echo "ok: dmg, signature, universal launcher and Drive"

echo "== 2. open orOS.app (menu bar app, serves orOS)"
# "tray" alone: no window yet, so the reopen below is what opens one.
open -a "$APP" --args tray
for _ in $(seq 40); do curl -fs http://localhost:47800/ >/dev/null && break; sleep 1; done
page="$(curl -fs http://localhost:47800/)" || fail "orOS is not served"
js="$(curl -fs http://localhost:47800/shell.js)"
grep -q "<title>orOS" <<<"$page" || fail "not orOS's page"
grep -q 'APP_VERSION = "' <<<"$js" || fail "no shell.js"
test -f "$DATA/tray.log" || fail "no log in $DATA"
grep -q "Resources/app" "$DATA/tray.log" || fail "not served from the bundle"
pgrep -f "orOS.app/Contents/MacOS/orOS tray" >/dev/null || fail "the menu bar app does not run"
echo "ok: served from the bundle, data in ~/Library/Application Support/orOS"

echo "== 3. Mail socket"
JAR="$(mktemp)"
curl -fs -c "$JAR" -o /dev/null http://localhost:47800/
grep -q oros_mail "$JAR" || fail "no Mail cookie on orOS's page"
key="dGhlIHNhbXBsZSBub25jZQ=="
ws() { # ws <origin>: the status line of a WebSocket upgrade to Bridge's IMAP port
  curl -s -i -b "$JAR" --http1.1 --max-time 3 \
    -H "Origin: $1" -H "Connection: Upgrade" -H "Upgrade: websocket" \
    -H "Sec-WebSocket-Version: 13" -H "Sec-WebSocket-Key: $key" \
    "http://localhost:47800/__oros/mail/sock?host=127.0.0.1&port=1143&mode=starttls" | head -n 1 || true
}
ws http://localhost:47800 | grep -q " 101 " || fail "the Mail socket refused orOS"
ws https://example.com | grep -q " 101 " && fail "the Mail socket let another origin in"
echo "ok: Mail socket for orOS only"

echo "== 4. open orOS.app again: a window"
open "$APP"
for _ in $(seq 60); do
  pgrep -f -- "--user-data-dir=$DATA/profile-system" >/dev/null && break
  sleep 1
done
pgrep -fl -- "--user-data-dir=$DATA/profile-system" | head -n 3 || true
pgrep -f -- "--user-data-dir=$DATA/profile-system" >/dev/null || fail "no browser runs with orOS's profile"
grep -q "starting /Applications/" "$DATA/tray.log" || fail "no installed browser started"
# The launcher knows a window is open by Chromium's SingletonLock (lock_other.go).
for _ in $(seq 30); do [ -L "$DATA/profile-system/SingletonLock" ] && break; sleep 1; done
ls -la "$DATA/profile-system" | grep -i singleton || true
test -L "$DATA/profile-system/SingletonLock" || fail "the browser runs, but its profile has no SingletonLock"
echo "ok: reopen opened $(grep -o 'starting /Applications/[^(]*' "$DATA/tray.log" | head -n 1)"
pkill -f -- "--user-data-dir=$DATA/profile-system" 2>/dev/null || true

echo "== 5. quit"
pkill -TERM -f "orOS.app/Contents/MacOS/orOS" || true
for _ in $(seq 15); do pgrep -f "orOS.app/Contents/MacOS/orOS" >/dev/null || break; sleep 1; done
pgrep -f "orOS.app/Contents/MacOS/orOS" >/dev/null && fail "orOS did not end"
echo "ok: orOS for Mac"
