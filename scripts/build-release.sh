#!/usr/bin/env bash
# Cross-compile Xray-protect core + panel (+ desktop app for Windows)
# for all supported platforms, package them with docs, copy the Android
# APK if present and produce SHA256SUMS.
#
# Usage: bash scripts/build-release.sh [VERSION]
set -euo pipefail

cd "$(dirname "$0")/.."

VERSION="${1:-0.1.0}"
DIST="dist"
CORE_PKG="github.com/xray-protect/xray-protect/core"
PANEL_PKG="github.com/xray-protect/xray-protect/panel/internal/api"
DESKTOP_PKG="github.com/xray-protect/xray-protect/panel/desktop/version"

TARGETS=(
  "linux/amd64"
  "linux/arm64"
  "darwin/amd64"
  "darwin/arm64"
  "windows/amd64"
  "windows/arm64"
)

export CGO_ENABLED=0
export GOFLAGS="-buildvcs=false"
export GOMEMLIMIT="${GOMEMLIMIT:-1400MiB}"

rm -rf "$DIST"
mkdir -p "$DIST"

CORE_LDFLAGS="-s -w -X ${CORE_PKG}.build=v${VERSION}"
PANEL_LDFLAGS="-s -w -X ${PANEL_PKG}.PanelVersion=v${VERSION}"
DESKTOP_LDFLAGS="-H windowsgui -s -w -X ${DESKTOP_PKG}.Version=v${VERSION} -X ${PANEL_PKG}.PanelVersion=v${VERSION}"

for target in "${TARGETS[@]}"; do
  GOOS="${target%/*}"
  GOARCH="${target#*/}"
  ext=""
  [ "$GOOS" = "windows" ] && ext=".exe"

  stage="$DIST/xray-protect-${VERSION}-${GOOS}-${GOARCH}"
  mkdir -p "$stage"
  echo ">>> ${GOOS}/${GOARCH}"

  GOOS="$GOOS" GOARCH="$GOARCH" go build -trimpath -ldflags "$CORE_LDFLAGS" \
    -o "$stage/xray-protect${ext}" ./main
  (cd panel && GOOS="$GOOS" GOARCH="$GOARCH" go build -trimpath -ldflags "$PANEL_LDFLAGS" \
    -o "../$stage/xray-protect-panel${ext}" .)

  # Desktop app (system tray) — Windows only.
  if [ "$GOOS" = "windows" ]; then
    (cd panel && GOOS="$GOOS" GOARCH="$GOARCH" go build -trimpath -ldflags "$DESKTOP_LDFLAGS" \
      -o "../$stage/xray-protect-desktop${ext}" ./desktop)
    cp "$stage/xray-protect-desktop${ext}" \
      "$DIST/xray-protect-desktop-v${VERSION}-${GOOS}-${GOARCH}${ext}"
  fi

  cp README.md LICENSE "$stage/"
  cp deploy/config.example.json "$stage/"
  cp deploy/install.sh "$stage/"
  cp deploy/systemd/xray-protect-panel.service "$stage/"
  chmod +x "$stage/xray-protect${ext}" "$stage/xray-protect-panel${ext}"
  if [ -f "$stage/xray-protect-desktop${ext}" ]; then
    chmod +x "$stage/xray-protect-desktop${ext}"
  fi
  chmod +x "$stage/install.sh"

  if [ "$GOOS" = "windows" ]; then
    (cd "$DIST" && zip -qr "xray-protect-${VERSION}-${GOOS}-${GOARCH}.zip" \
      "xray-protect-${VERSION}-${GOOS}-${GOARCH}")
  else
    tar -C "$DIST" -czf "$DIST/xray-protect-${VERSION}-${GOOS}-${GOARCH}.tar.gz" \
      "xray-protect-${VERSION}-${GOOS}-${GOARCH}"
  fi
  rm -rf "$stage"
done

# Android APK (built separately via mobile/android/build.sh)
APK_SRC="mobile/android/Xray-protect-v${VERSION}.apk"
if [ -f "$APK_SRC" ]; then
  cp "$APK_SRC" "$DIST/"
  echo ">>> android apk"
fi

# Windows 7 builds with the patched Go SDK (github.com/XTLS/go-win7);
# runs only when the SDK is present at $GO7 or /tmp/go7/bin/go.
if [ -x "${GO7:-/tmp/go7/bin/go}" ]; then
  bash scripts/build-win7.sh "$VERSION"
fi

shopt -s nullglob
arts=("$DIST"/*.tar.gz "$DIST"/*.zip "$DIST"/*.apk "$DIST"/xray-protect-desktop-*.exe)
(cd "$DIST" && sha256sum "${arts[@]##*/}" > SHA256SUMS)
shopt -u nullglob

echo ">>> artifacts:"
ls -la "$DIST"
