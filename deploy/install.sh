#!/usr/bin/env bash
# Xray-protect installer (run from the unpacked release directory).
set -euo pipefail

PREFIX="${PREFIX:-/usr/local/bin}"
DATA_DIR="${DATA_DIR:-/opt/xray-protect}"
PANEL_PORT="${PANEL_PORT:-2096}"

cd "$(dirname "$0")"

echo "==> Установка бинарников в $PREFIX"
install -d "$PREFIX"
install -m 755 xray-protect xray-protect-panel "$PREFIX/"

echo "==> Данные панели: $DATA_DIR"
install -d "$DATA_DIR"
if [ ! -f "$DATA_DIR/config.json" ] && [ -f config.example.json ]; then
  install -m 600 config.example.json "$DATA_DIR/config.json"
fi

if [ "$(id -u)" -eq 0 ] && command -v systemctl >/dev/null 2>&1; then
  echo "==> Установка systemd-юнита"
  if ! id xrayprotect >/dev/null 2>&1; then
    useradd --system --home "$DATA_DIR" --shell /usr/sbin/nologin xrayprotect 2>/dev/null || true
  fi
  chown -R xrayprotect:xrayprotect "$DATA_DIR" 2>/dev/null || true
  sed -e "s|@DATA_DIR@|$DATA_DIR|g" -e "s|@PANEL_PORT@|$PANEL_PORT|g" \
    xray-protect-panel.service > /etc/systemd/system/xray-protect-panel.service
  systemctl daemon-reload
  systemctl enable --now xray-protect-panel
  echo "==> Панель: http://$(hostname -f 2>/dev/null || hostname):$PANEL_PORT"
else
  cat <<EOF
Установлено вручную. Запускайте панель так:

  $PREFIX/xray-protect-panel -dir $DATA_DIR -listen 0.0.0.0:$PANEL_PORT

Для ядра отдельно:

  $PREFIX/xray-protect run -c $DATA_DIR/config.json
EOF
fi

echo "==> Готово. Откройте панель и задайте пароль администратора."
