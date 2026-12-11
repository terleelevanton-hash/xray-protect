#!/usr/bin/env bash
# Build the Xray-protect Android app (WebView client) without Gradle:
# javac + aapt2 + d8 + apksigner from the Android build-tools.
#
# Prerequisites (installed once):
#   ~/android-tools/bt/            — extracted build-tools_rXX-linux.zip
#   ~/android-tools/android.jar    — platform android.jar (API 34)
#
# Usage: bash build.sh [VERSION]
set -euo pipefail

cd "$(dirname "$0")"
VERSION="${1:-0.1.0}"
BT_DIR="$HOME/android-tools/bt"
ANDROID_JAR="$HOME/android-tools/android.jar"

AAPT2="$(find "$BT_DIR" -name aapt2 -type f | head -1)"
D8="$(find "$BT_DIR" -name d8 -type f | head -1)"
ZIPALIGN="$(find "$BT_DIR" -name zipalign -type f | head -1)"
APKSIGNER="$(find "$BT_DIR" -name apksigner -type f | head -1)"

for tool in "$AAPT2" "$D8" "$ZIPALIGN" "$APKSIGNER"; do
  [ -x "$tool" ] || { echo "не найден тулчек: $tool (см. Prerequisites)"; exit 1; }
done
[ -f "$ANDROID_JAR" ] || { echo "нет $ANDROID_JAR"; exit 1; }

OUT=build
rm -rf "$OUT"
mkdir -p "$OUT/classes"

echo ">>> javac"
SRC=$(find src -name '*.java')
if ! javac -encoding UTF-8 -source 8 -target 8 -classpath "$ANDROID_JAR" -d "$OUT/classes" $SRC 2>"$OUT/javac.log"; then
  # newer JDKs may reject source 8 — retry with 11
  javac -encoding UTF-8 -source 11 -target 11 -classpath "$ANDROID_JAR" -d "$OUT/classes" $SRC 2>>"$OUT/javac.log" \
    || { echo "javac failed:"; cat "$OUT/javac.log"; exit 1; }
fi

echo ">>> d8"
CLASSES=$(find "$OUT/classes" -name '*.class')
"$D8" --release --lib "$ANDROID_JAR" --output "$OUT" $CLASSES

echo ">>> aapt2 link"
"$AAPT2" link \
  -o "$OUT/base.apk" \
  -I "$ANDROID_JAR" \
  --manifest AndroidManifest.xml \
  --min-sdk-version 24 \
  --target-sdk-version 34 \
  --version-name "v$VERSION" \
  --version-code 1

echo ">>> packaging dex"
(cd "$OUT" && zip -q base.apk classes.dex)

echo ">>> zipalign"
"$ZIPALIGN" -f 4 "$OUT/base.apk" "$OUT/aligned.apk"

echo ">>> sign"
KS="$OUT/debug.keystore"
if [ ! -f "$KS" ]; then
  keytool -genkeypair -keystore "$KS" -storepass android -keypass android \
    -alias androiddebugkey -keyalg RSA -keysize 2048 -validity 10000 \
    -dname "CN=Xray-protect, O=xray-protect, C=US" >/dev/null 2>&1
fi
APK="Xray-protect-v${VERSION}.apk"
"$APKSIGNER" sign --ks "$KS" --ks-pass pass:android --key-pass pass:android \
  --out "$APK" "$OUT/aligned.apk"
"$APKSIGNER" verify "$APK" >/dev/null && echo ">>> signed OK"

ls -la "$APK"
