#!/usr/bin/env bash
# Cross-compile Xray-protect core + panel for all supported platforms,
# package them with docs and produce SHA256SUMS.
#
# Usage: bash scripts/build-release.sh [VERSION]
set -euo pipefail

cd "$(dirname "$0")/.."

VERSION="${1:-0.1.0}"
DIST="dist"
CORE_PKG="github.com/xray-protect/xray-protect/core"
PANEL_PKG="github.com/xray-protect/xray-protect/panel/internal/api"

TARGETS=(
  "linux/amd64"
  "linux/arm64"
  "darwin/amd64"
  "darwin/arm64"
  "windows/amd64"
)

export CGO_ENABLED=0
export GOFLAGS="-buildvcs=false"
export GOMEMLIMIT="${GOMEMLIMIT:-1400MiB}"

rm -rf "$DIST"
mkdir -p "$DIST"

CORE_LDFLAGS="-s -w -X ${CORE_PKG}.build=v${VERSION}"
PANEL_LDFLAGS="-s -w -X ${PANEL_PKG}.PanelVersion=v${VERSION}"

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

  cp README.md LICENSE "$stage/"
  cp deploy/config.example.json "$stage/"
  cp deploy/install.sh "$stage/"
  cp deploy/systemd/xray-protect-panel.service "$stage/"
  chmod +x "$stage/xray-protect${ext}" "$stage/xray-protect-panel${ext}" "$stage/install.sh"

  if [ "$GOOS" = "windows" ]; then
    (cd "$DIST" && zip -qr "xray-protect-${VERSION}-${GOOS}-${GOARCH}.zip" \
      "xray-protect-${VERSION}-${GOOS}-${GOARCH}")
  else
    tar -C "$DIST" -czf "$DIST/xray-protect-${VERSION}-${GOOS}-${GOARCH}.tar.gz" \
      "xray-protect-${VERSION}-${GOOS}-${GOARCH}"
  fi
  rm -rf "$stage"
done

(cd "$DIST" && sha256sum ./*.tar.gz ./*.zip > SHA256SUMS)
echo ">>> artifacts:"
ls -la "$DIST"
