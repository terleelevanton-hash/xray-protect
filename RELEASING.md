# Процесс релизов Xray-protect

## Версионирование

| Что | Где | Формат |
| :-- | :-- | :-- |
| Ядро (Xray-protect core) | `core/core.go` → `Version_x/y/z` | календарный, как у апстрима (`26.11.9`) |
| Панель и пакеты | тег репозитория, `scripts/build-release.sh` | semver (`0.1.0`) |

Версия ядра и версия пакетов независимы: пакет `0.1.0` может содержать ядро `26.11.9`.

## Шаги выпуска

1. **Обновите версии** (при необходимости):
   - ядро: `core/core.go` (`Version_x`, `Version_y`, `Version_z`);
   - панель: `panel/internal/api.PanelVersion` (или оставьте — подхватится из ldflags).
2. **Проверьте локально:**

   ```bash
   go build ./...
   cd panel && go build ./... && go vet ./... && cd ..
   bash scripts/build-release.sh X.Y.Z
   python3 scripts/gen-manifest.py X.Y.Z
   ```

3. **Закоммитьте** изменения, включая обновлённый `RELEASE.json`.
4. **Затегируйте** и запушьте:

   ```bash
   git tag vX.Y.Z
   git push origin vX.Y.Z
   ```

5. **CI** (`.github/workflows/release.yml`) соберёт пакеты под все платформы,
   опубликует GitHub Release с артефактами и `SHA256SUMS`, обновит
   `RELEASE.json` на ветке `main`.

## Артефакты

Каждый релиз содержит для `linux/amd64`, `linux/arm64`, `darwin/amd64`,
`darwin/arm64`, `windows/amd64`:

- `xray-protect-X.Y.Z-<os>-<arch>.tar.gz` (`.zip` для Windows) — архив с:
  - `xray-protect` — ядро;
  - `xray-protect-panel` — панель с встроенным ядром и веб-интерфейсом;
  - `install.sh`, `xray-protect-panel.service`, `config.example.json`;
  - `README.md`, `LICENSE`.
- `SHA256SUMS` — чексуммы всех архивов.

## Манифест

`RELEASE.json` — машиночитаемый манифест для клиентов и автообновлений:
версии, URL, размеры, SHA-256. Генерируется только из содержимого `dist/`
скриптом `scripts/gen-manifest.py` — не редактируйте его вручную.
