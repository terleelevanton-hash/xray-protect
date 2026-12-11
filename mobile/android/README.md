# Xray-protect для Android

Лёгкая оболочка (WebView) над веб-панелью Xray-protect: адресная строка,
подключение к вашей панели, навигация. Полный функционал — во встроенном
веб-интерфейсе панели.

## Готовый APK

Скачайте `Xray-protect-vX.Y.Z.apk` из [релизов](../../releases) и установите
на телефон (разрешите установку из неизвестных источников).

- Пакет: `com.xrayprotect.app`
- minSdk 24 (Android 7.0+), targetSdk 34
- Разрешён HTTP (cleartext) — панель часто работает по LAN без TLS

При первом запуске приложение спросит адрес панели, например
`http://192.168.1.10:2096` (IP сервера в локальной сети или публичный адрес).
Сменить адрес — кнопка меню на телефоне.

## Сборка из исходников

Тулчеки нужны один раз (без Gradle и Android Studio):

```bash
# 1. Android build-tools (aapt2, d8, apksigner, zipalign)
mkdir -p ~/android-tools && cd ~/android-tools
curl -LO https://dl.google.com/android/repository/build-tools_r34-linux.zip
unzip -q build-tools_r34-linux.zip -d bt

# 2. android.jar (платформа API 34)
curl -Lo android.jar \
  https://raw.githubusercontent.com/Sable/android-platforms/master/android-34/android.jar

# 3. сборка (нужен JDK 11+)
cd mobile/android
bash build.sh 0.1.0
# → Xray-protect-v0.1.0.apk (подписан debug-ключом)
```

## Альтернатива без APK: PWA

Панель — PWA: откройте адрес панели в мобильном Chrome/Edge → меню →
**«Установить приложение»** (Android) или в Safari → **«Поделиться» →
«На экран „Домой"»** (iPhone). Иконка появится на главном экране,
приложение откроется без адресной строки.

## iOS

Сборка IPA требует macOS + Xcode, поэтому на iPhone используйте PWA
(см. выше) — функционал идентичен.
