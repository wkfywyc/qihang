#!/usr/bin/env bash
# One-command local build. Resolves modules (creates go.sum), installs the
# Wails CLI if needed, then builds the native platform binary.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT"

if ! command -v go >/dev/null 2>&1; then
  echo "Go 1.22+ is required: https://go.dev/dl/" >&2
  exit 1
fi

echo "[1/3] go mod tidy (generates go.sum on first run)"
go mod tidy

if ! command -v wails >/dev/null 2>&1; then
  echo "[2/3] installing Wails v2 CLI"
  go install github.com/wailsapp/wails/v2/cmd/wails@v2.10.2
  export PATH="$PATH:$(go env GOPATH)/bin"
else
  echo "[2/3] Wails CLI present"
fi

echo "[3/3] wails build"
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*|Windows_NT)
    wails build -platform windows/amd64 -o qihang.exe
    echo "-> build/bin/qihang.exe"
    ;;
  Linux)
    echo "Requires: libgtk-3-dev libwebkit2gtk-4.0-dev (Ubuntu 22.04)"
    wails build -platform linux/amd64 -o qihang
    echo "-> build/bin/qihang"
    if command -v dpkg-deb >/dev/null 2>&1; then
      bash build/linux/build-packages.sh
    fi
    ;;
  *)
    echo "macOS is a non-goal." >&2
    exit 1
    ;;
esac
