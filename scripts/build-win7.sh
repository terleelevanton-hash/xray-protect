#!/usr/bin/env bash
# Build the Windows 7 SP1 compatible variants of Xray-protect using the
# patched Go SDK from github.com/XTLS/go-win7 (Go 1.27.x with backported
# Win7/8.1/Server 2008R2+ syscalls — the same approach XTLS uses for
# official Xray-win7 builds).
#
# Usage: GO7=/path/to/go/bin/go bash scripts/build-win7.sh [VERSION]
# Default SDK location: /tmp/go7/bin/go
set -euo pipefail

cd "$(dirname "$0")/.."

VERSION="${1:-0.1.0}"
GO7="${GO7:-/tmp/go7/bin/go}"
if [ ! -x "$GO7" ]; then
  echo "patched Go SDK not found at $GO7 — download go-for-win7-linux-amd64.zip" >&2
  echo "from https://github.com/XTLS/go-win7/releases and unpack it, or set GO7=" >&2
  exit 1
fi

GO7ROOT="$("$GO7" env GOROOT)"
export GOROOT="$GO7ROOT" PATH="$GO7ROOT/bin:$PATH" GOTOOLCHAIN=local
export CGO_ENABLED=0 GOFLAGS="${GOFLAGS:--buildvcs=false}"

CORE_PKG="github.com/xray-protect/xray-protect/core"
PANEL_PKG="github.com/xray-protect/xray-protect/panel/internal/api"
DESKTOP_PKG="github.com/xray-protect/xray-protect/panel/desktop/version"
CORE_LDFLAGS="-s -w -X ${CORE_PKG}.build=v${VERSION}"
PANEL_LDFLAGS="-s -w -X ${PANEL_PKG}.PanelVersion=v${VERSION}"
DESKTOP_LDFLAGS="-H windowsgui -s -w -X ${DESKTOP_PKG}.Version=v${VERSION} -X ${PANEL_PKG}.PanelVersion=v${VERSION}"

DIST="dist"
NAME="xray-protect-${VERSION}-windows7-amd64"
stage="$DIST/$NAME"
rm -rf "$stage"
mkdir -p "$stage"

echo ">>> windows7/amd64 (patched SDK: $($GO7 version))"

GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$CORE_LDFLAGS" \
  -o "$stage/xray-protect.exe" ./main
(cd panel && GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$PANEL_LDFLAGS" \
  -o "../$stage/xray-protect-panel.exe" .)
(cd panel && GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$DESKTOP_LDFLAGS" \
  -o "../$stage/xray-protect-desktop.exe" ./desktop)

cp README.md LICENSE deploy/config.example.json deploy/install.sh \
  deploy/systemd/xray-protect-panel.service "$stage/"
chmod +x "$stage/xray-protect.exe" "$stage/xray-protect-panel.exe" \
  "$stage/xray-protect-desktop.exe" "$stage/install.sh"

cp "$stage/xray-protect-desktop.exe" \
  "$DIST/xray-protect-desktop-v${VERSION}-windows7-amd64.exe"

(cd "$DIST" && zip -qr "${NAME}.zip" "$NAME")
rm -rf "$stage"
echo ">>> $DIST/${NAME}.zip"
