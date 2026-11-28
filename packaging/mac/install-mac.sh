#!/bin/sh
# orOS for Mac, installed from the Terminal in one line:
#
#   curl -fsSL https://github.com/koulaxizis/oros-portable/releases/latest/download/install-mac.sh | sh
#
# It downloads the latest orOS-<version>-mac.zip from this repository's
# releases, checks it against its .sha256, puts orOS.app in /Applications
# (or ~/Applications when /Applications is not writable for you) and opens
# it. A download by curl is not marked as "from the internet", so macOS
# does not ask about the app that has no Apple signature (orOS is free and
# has no Apple Developer account). An orOS.app already there is replaced;
# your orOS data (~/Library/Application Support/orOS) is not touched.
set -eu

REPO=koulaxizis/oros-portable
TAG="$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" |
  sed -n 's/.*"tag_name": *"\(v[0-9][^"]*\)".*/\1/p' | head -n 1)"
[ -n "$TAG" ] || { echo "orOS: no release found" >&2; exit 1; }
VER="${TAG#v}"
ZIP="orOS-$VER-mac.zip"
URL="https://github.com/$REPO/releases/download/$TAG/$ZIP"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
echo "orOS $VER: downloading..."
curl -fL --retry 3 --progress-bar -o "$TMP/$ZIP" "$URL"
curl -fsSL --retry 3 -o "$TMP/$ZIP.sha256" "$URL.sha256"
(cd "$TMP" && shasum -a 256 -c "$ZIP.sha256") >/dev/null || { echo "orOS: the download does not match its checksum" >&2; exit 1; }
ditto -x -k "$TMP/$ZIP" "$TMP/x"
[ -x "$TMP/x/orOS.app/Contents/MacOS/orOS" ] || { echo "orOS: orOS.app is missing in the download" >&2; exit 1; }

DEST=/Applications
if ! [ -w "$DEST" ]; then
  DEST="$HOME/Applications"
  mkdir -p "$DEST"
fi
if [ -e "$DEST/orOS.app" ]; then
  rm -rf "$DEST/.orOS-old.app"
  mv "$DEST/orOS.app" "$DEST/.orOS-old.app"
fi
mv "$TMP/x/orOS.app" "$DEST/orOS.app"
rm -rf "$DEST/.orOS-old.app"
xattr -dr com.apple.quarantine "$DEST/orOS.app" 2>/dev/null || true
echo "orOS $VER is in $DEST. Opening it..."
open "$DEST/orOS.app"
