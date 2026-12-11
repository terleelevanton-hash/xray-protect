# Xray-protect

**Xray-protect** — форк [XTLS/Xray-core](https://github.com/XTLS/Xray-core) с полным ребрендингом, веб-панелью управления и инфраструктурой релизов. Ядро сохраняет полную совместимость с конфигурациями и подписками Xray.

[![License: MPL-2.0](https://img.shields.io/badge/license-MPL--2.0-blue)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Release](https://img.shields.io/badge/release-v0.1.0-brightgreen)](../../releases)

## Что входит

| Компонент | Описание |
| :-- | :-- |
| **Ядро** (`xray-protect`) | Полноценный форк Xray-core: VLESS + REALITY, VMess, Trojan, Shadowsocks, Hysteria2, SOCKS5, HTTP, WireGuard, XHTTP и всё остальное из апстрима |
| **Панель** (`xray-protect-panel`) | Веб-панель управления с встроенным ядром: инбаунды, ссылки, подписки, статистика, логи, редактор конфигурации |
| **Платформа** | Скрипты кросс-сборки, манифест релизов `RELEASE.json`, GitHub Actions, systemd-юниты и установщик |

## Быстрый старт

### Из бинарных пакетов

```bash
# распаковать пакет для вашей платформы из Releases, затем:
sudo ./install.sh
# или вручную:
chmod +x xray-protect xray-protect-panel
./xray-protect-panel -dir ./data -listen 0.0.0.0:2096
```

Откройте `http://SERVER:2096`, задайте пароль администратора — ядро запустится автоматически с тестовым SOCKS-инбаундом (`127.0.0.1:10808`).

### Сборка из исходников

```bash
git clone https://github.com/terleelevanton-hash/xray-protect.git
cd xray-protect

# ядро
go build -o bin/xray-protect ./main

# панель
cd panel && go build -o ../bin/xray-protect-panel . && cd ..

# кросс-сборка всех платформ + пакеты + чексуммы
bash scripts/build-release.sh 0.1.0
```

## Загрузки

| Платформа | Архитектура | Пакет |
| :-- | :-- | :-- |
| Linux | x86_64 | `xray-protect-0.1.0-linux-amd64.tar.gz` |
| Linux | ARM64 | `xray-protect-0.1.0-linux-arm64.tar.gz` |
| macOS | Apple Silicon | `xray-protect-0.1.0-darwin-arm64.tar.gz` |
| macOS | Intel | `xray-protect-0.1.0-darwin-amd64.tar.gz` |
| Windows | x64 | `xray-protect-0.1.0-windows-amd64.zip` |
| Windows 7 SP1+ | x64 | `xray-protect-0.1.0-windows7-amd64.zip` |
| Windows | ARM64 | `xray-protect-0.1.0-windows-arm64.zip` |
| Android | universal | [`Xray-protect-v0.1.0.apk`](../../releases) |
| Windows | x64 (tray-приложение) | [`xray-protect-desktop-v0.1.0-windows-amd64.exe`](../../releases) |
| Windows 7 SP1+ | x64 (tray-приложение) | [`xray-protect-desktop-v0.1.0-windows7-amd64.exe`](../../releases) |

Актуальные ссылки, версии и SHA-256 — в [`RELEASE.json`](RELEASE.json) и на [странице релизов](../../releases).

## Приложения

| Приложение | Платформа | Описание |
| :-- | :-- | :-- |
| **Xray-protect Desktop** | Windows 7 SP1 – Windows 11 (x64, ARM64) | Нативное tray-приложение: ядро и панель встроены в один `.exe`, иконка в трее, автозапуск ядра, «Открыть панель» в браузере, старт/стоп/рестарт ядра из меню, без консольного окна |
| **Xray-protect для Android** | Android 7.0+ | APK-оболочка с адресной строкой: подключается к вашей панели по LAN/интернету (`com.xrayprotect.app`) |
| **PWA** | Android, iPhone, iPad | Панель — Progressive Web App: в мобильном браузере «Установить приложение» / «На экран „Домой"» — иконка на главном экране, работа без адресной строки |

Сборки с суффиксом **windows7** (пакет и desktop exe) собраны патченным Go SDK [XTLS/go-win7](https://github.com/XTLS/go-win7) — это единственные сборки, запускающиеся на Windows 7 SP1; обычные пакеты требуют Windows 10+.

📖 **Пошаговая инструкция по запуску на Windows 11:** [docs/windows11-guide.md](docs/windows11-guide.md) — скачивание, SmartScreen, первичная настройка, меню трея, автозапуск, файловый доступ с телефона. Для iPhone без App Store: PWA из Safari даёт тот же интерфейс, что и приложение.
Сборка IPA требует macOS + Xcode и пока не входит в релизы.

## Панель управления

| Функция | Описание |
| :-- | :-- |
| **Дашборд** | Состояние ядра, версия, аптайм, трафик по инбаундам в реальном времени |
| **Инбаунды** | Создание/редактирование/удаление: VLESS (в т.ч. REALITY с генерацией ключей), VMess, Trojan, Shadowsocks, SOCKS, HTTP |
| **Ссылки** | Генерация `vless://`, `vmess://`, `trojan://`, `ss://` для каждого клиента |
| **Подписки** | Токенизированный endpoint `/sub/{token}` в формате base64-подписки |
| **Конфигурация** | Редактор JSON с валидацией и применением без перезапуска панели |
| **Логи** | Журнал ядра и панели в реальном времени |
| **Безопасность** | PBKDF2-хеширование паролей, подписанные сессии, защита от брутфорса, проверка Origin |

Приватность: серверы, ключи и подписки никогда не покидают ваш сервер — панель не отправляет никакой телеметрии.

## Протоколы

`VLESS` · `VMess` · `Trojan` · `Shadowsocks` · `Hysteria2` · `SOCKS5` · `HTTP` · `WireGuard` · `XHTTP` · `REALITY` · `XTLS-Vision`

## Структура репозитория

```
xray-protect/
├── app/ common/ core/ features/ infra/ main/ proxy/ transport/   — ядро (форк Xray-core)
├── panel/                    — веб-панель (отдельный Go-модуль, встраивает ядро)
│   ├── internal/             — store, corex (управление ядром), links, api
│   ├── desktop/              — Windows tray-приложение (xray-protect-desktop)
│   └── web/                  — фронтенд (vanilla JS + PWA, встраивается в бинарник)
├── scripts/                  — build-release.sh, gen-manifest.py
├── mobile/android/           — Android-приложение (WebView, без Gradle)
├── deploy/                   — systemd, install.sh, пример конфига
├── .github/workflows/        — CI и публикация релизов
├── RELEASE.json              — манифест релизов (версии, URL, чексуммы)
└── RELEASING.md              — процесс выпуска релизов
```

## Разработка

```bash
# тесты ядра
go test ./core/... ./main/... ./infra/conf/...

# линтовка панели
cd panel && go vet ./... && gofmt -l .

# панель в dev-режиме
cd panel && go run . -dir /tmp/xp-data -listen 127.0.0.1:2096
```

## Лицензия

[ MPL-2.0 ](LICENSE) — производная работа от [XTLS/Xray-core](https://github.com/XTLS/Xray-core) (MPL-2.0). Изменения в этом репозитории распространяются на тех же условиях. Название и бренд «Xray-protect» — проект форка; все права на протоколы и оригинальный код принадлежат авторам Xray-core.
