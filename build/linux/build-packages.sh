#!/usr/bin/env bash
# Produces build/dist/qihang-x86_64.AppImage and build/dist/qihang_1.0.0_amd64.deb
# after `wails build -platform linux/amd64 -o qihang`.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BIN="$ROOT/build/bin/qihang"
DIST="$ROOT/build/dist"
STAGE="$ROOT/build/.stage"
APPDIR="$STAGE/AppDir"
DEBROOT="$STAGE/debroot"
VERSION="1.0.0"

if [ ! -f "$BIN" ]; then
  echo "missing $BIN - run 'wails build -platform linux/amd64 -o qihang' first" >&2
  exit 1
fi
mkdir -p "$DIST" "$STAGE"

# ---------------------------------------------------------------- AppImage
rm -rf "$APPDIR"
mkdir -p "$APPDIR/usr/bin" "$APPDIR/usr/share/applications" "$APPDIR/usr/share/doc/qihang"
install -m 0755 "$BIN" "$APPDIR/usr/bin/qihang"
install -m 0644 "$ROOT/build/linux/qihang.desktop" "$APPDIR/qihang.desktop"
install -m 0644 "$ROOT/build/linux/qihang.desktop" "$APPDIR/usr/share/applications/qihang.desktop"
install -m 0755 "$ROOT/build/linux/AppDir/AppRun" "$APPDIR/AppRun"
install -m 0644 "$ROOT/LICENSE" "$APPDIR/usr/share/doc/qihang/copyright"

TOOL="$STAGE/appimagetool"
if [ ! -x "$TOOL" ]; then
  timeout 300 curl -fsSL \
    "https://github.com/AppImage/AppImageKit/releases/download/continuous/appimagetool-x86_64.AppImage" \
    -o "$TOOL"
  chmod +x "$TOOL"
fi
timeout 300 "$TOOL" --appimage-extract-and-run "$APPDIR" \
  "$DIST/qihang-${VERSION}-x86_64.AppImage"

# ---------------------------------------------------------------- .deb
rm -rf "$DEBROOT"
mkdir -p "$DEBROOT/DEBIAN" "$DEBROOT/usr/bin" \
  "$DEBROOT/usr/share/applications" "$DEBROOT/usr/share/doc/qihang"
install -m 0755 "$BIN" "$DEBROOT/usr/bin/qihang"
install -m 0644 "$ROOT/build/linux/qihang.desktop" \
  "$DEBROOT/usr/share/applications/qihang.desktop"
install -m 0644 "$ROOT/LICENSE" "$DEBROOT/usr/share/doc/qihang/copyright"

cat > "$DEBROOT/DEBIAN/control" <<EOF
Package: qihang
Version: ${VERSION}
Section: utils
Priority: optional
Architecture: amd64
Depends: libgtk-3-0, libwebkit2gtk-4.0-37 | libwebkit2gtk-4.1-0, libayatana-appindicator3-1 | libappindicator3-1
Maintainer: qihang contributors <noreply@example.com>
Description: Qihang - personal AI tools workbench (unofficial)
 Local AI desktop app launcher plus 32 AI developer consoles opened in
 frameless in-app WebView windows. Not affiliated with any listed platform.
EOF

dpkg-deb --build "$DEBROOT" "$DIST/qihang_${VERSION}_amd64.deb"

echo "built:"
ls -lh "$DIST"
