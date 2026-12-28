#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
NDK="${ANDROID_NDK_HOME:-${ANDROID_NDK_ROOT:-/opt/android-ndk}}"
if [[ ! -d "$NDK" ]]; then
  echo "ERROR: Android NDK not found. Set ANDROID_NDK_HOME (e.g. /opt/android-ndk)" >&2
  exit 1
fi

HOST_TAG="linux-x86_64"
CC_ARM64="$NDK/toolchains/llvm/prebuilt/$HOST_TAG/bin/aarch64-linux-android26-clang"
if [[ ! -x "$CC_ARM64" ]]; then
  echo "ERROR: NDK clang not found at $CC_ARM64" >&2
  exit 1
fi

JNI_DIR="$ROOT_DIR/android/app/src/main/jniLibs/arm64-v8a"
mkdir -p "$JNI_DIR"
OUT_SO="$JNI_DIR/libtiven_go.so"
OUT_JNI="$JNI_DIR/libtiven_jni.so"

echo "[1/3] Building Go + Turbo-C (ARM64 NEON + EGL/GLES3) -> libtiven_go.so ..."
(
  cd "$ROOT_DIR"
  GOOS=android GOARCH=arm64 CGO_ENABLED=1 CC="$CC_ARM64" \
    go build -buildmode=c-shared -trimpath -ldflags="-s -w" -o "$OUT_SO" ./cmd/android
)

echo "[2/3] Building NativeActivity C glue -> libtiven_jni.so ..."
GLUE_DIR="$NDK/sources/android/native_app_glue"
"$CC_ARM64" -shared -O3 -fPIC \
  -I"$GLUE_DIR" \
  "$ROOT_DIR/android/app/src/main/cpp/android_main.c" \
  "$GLUE_DIR/android_native_app_glue.c" \
  -L"$JNI_DIR" -ltiven_go -Wl,-rpath,'$ORIGIN' \
  -u ANativeActivity_onCreate \
  -landroid -llog -lm \
  -o "$OUT_JNI"

echo "[3/3] Packaging & signing debug APK (zero Gradle / Android Studio) ..."
SDK="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}"
if [[ -z "$SDK" ]]; then
  for cand in /opt/android-sdk "$HOME/Android/Sdk"; do
    if [[ -d "$cand" ]]; then SDK="$cand"; break; fi
  done
fi

AAPT2=""
ZIPALIGN=""
APKSIGNER=""
D8=""
ANDROID_JAR=""

if [[ -n "$SDK" && -d "$SDK/build-tools" ]]; then
  BT_DIR="$(ls -1d "$SDK/build-tools"/* 2>/dev/null | sort -V | tail -n 1 || true)"
  if [[ -n "$BT_DIR" ]]; then
    [[ -x "$BT_DIR/aapt2" ]]     && AAPT2="$BT_DIR/aapt2"
    [[ -x "$BT_DIR/zipalign" ]]  && ZIPALIGN="$BT_DIR/zipalign"
    [[ -x "$BT_DIR/apksigner" ]] && APKSIGNER="$BT_DIR/apksigner"
    [[ -x "$BT_DIR/d8" ]]        && D8="$BT_DIR/d8"
  fi
fi
[[ -z "$AAPT2" ]]     && AAPT2="$(command -v aapt2 || true)"
[[ -z "$ZIPALIGN" ]]  && ZIPALIGN="$(command -v zipalign || true)"
[[ -z "$APKSIGNER" ]] && APKSIGNER="$(command -v apksigner || true)"
[[ -z "$D8" ]]        && D8="$(command -v d8 || true)"
JAVAC="$(command -v javac || true)"

if [[ -n "$SDK" && -d "$SDK/platforms" ]]; then
  PLAT_DIR="$(ls -1d "$SDK/platforms"/android-* 2>/dev/null | sort -V | tail -n 1 || true)"
  [[ -n "$PLAT_DIR" && -f "$PLAT_DIR/android.jar" ]] && ANDROID_JAR="$PLAT_DIR/android.jar"
fi

if [[ -z "$AAPT2" || -z "$ZIPALIGN" || -z "$APKSIGNER" || -z "$ANDROID_JAR" ]]; then
  echo ""
  echo "Native ARM64 libraries built cleanly:"
  echo "  - $OUT_SO"
  echo "  - $OUT_JNI"
  echo ""
  echo "To package & sign the APK directly without Android Studio, install Android build-tools + platform:"
  echo "  yay -S android-sdk-build-tools android-platform"
  echo "Then re-run: bash android/build_android.sh"
  exit 0
fi

BUILD_TMP="$ROOT_DIR/android/build_apk_tmp"
rm -rf "$BUILD_TMP"
mkdir -p "$BUILD_TMP/lib/arm64-v8a" "$BUILD_TMP/classes" "$BUILD_TMP/dex"
cp "$OUT_SO" "$OUT_JNI" "$BUILD_TMP/lib/arm64-v8a/"

MANIFEST_SRC="$ROOT_DIR/android/app/src/main/AndroidManifest.xml"
MANIFEST_USE="$BUILD_TMP/AndroidManifest.xml"
cp "$MANIFEST_SRC" "$MANIFEST_USE"

HAS_DEX=0
JAVA_SRC="$ROOT_DIR/android/app/src/main/java/dev/tiven/app/TivenActivity.java"
if [[ -n "$JAVAC" && -n "$D8" && -f "$JAVA_SRC" ]]; then
  echo "  Compiling TivenActivity.java -> classes.dex (full Ukrainian Cyrillic IME + WindowInsets)..."
  if "$JAVAC" -source 1.8 -target 1.8 -classpath "$ANDROID_JAR" -d "$BUILD_TMP/classes" "$JAVA_SRC" 2>/dev/null \
     && "$D8" --min-api 26 --release --lib "$ANDROID_JAR" --output "$BUILD_TMP/dex" "$BUILD_TMP/classes"/dev/tiven/app/*.class; then
    HAS_DEX=1
  else
    echo "  WARN: javac/d8 failed; falling back to pure NativeActivity."
  fi
fi

if [[ "$HAS_DEX" -eq 0 ]]; then
  echo "  Using pure NativeActivity mode (install jdk-openjdk + d8 for full Cyrillic Gboard IME)."
  sed -i 's/android:hasCode="true"/android:hasCode="false"/g' "$MANIFEST_USE"
  sed -i 's/android:name=".TivenActivity"/android:name="android.app.NativeActivity"/g' "$MANIFEST_USE"
fi

RES_DIR="$ROOT_DIR/android/app/src/main/res"
LINK_RES_ARGS=()
if [[ -d "$RES_DIR" ]]; then
  "$AAPT2" compile --dir "$RES_DIR" -o "$BUILD_TMP/res.zip"
  LINK_RES_ARGS=(-R "$BUILD_TMP/res.zip")
fi

"$AAPT2" link \
  -I "$ANDROID_JAR" \
  --manifest "$MANIFEST_USE" \
  "${LINK_RES_ARGS[@]}" \
  -o "$BUILD_TMP/base.apk"

python3 - "$BUILD_TMP/base.apk" "$BUILD_TMP/lib/arm64-v8a/libtiven_go.so" "$BUILD_TMP/lib/arm64-v8a/libtiven_jni.so" "$BUILD_TMP/dex/classes.dex" "$HAS_DEX" << 'PY'
import os, sys, zipfile
apk, so1, so2, dex, has_dex = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4], int(sys.argv[5])
with zipfile.ZipFile(apk, "a") as zf:
    zf.write(so1, "lib/arm64-v8a/libtiven_go.so", compress_type=zipfile.ZIP_STORED)
    zf.write(so2, "lib/arm64-v8a/libtiven_jni.so", compress_type=zipfile.ZIP_STORED)
    if has_dex and os.path.isfile(dex):
        zf.write(dex, "classes.dex", compress_type=zipfile.ZIP_DEFLATED)
PY

"$ZIPALIGN" -f -p 4 "$BUILD_TMP/base.apk" "$BUILD_TMP/aligned.apk"

KEYSTORE="$ROOT_DIR/android/debug.keystore"
if [[ ! -f "$KEYSTORE" ]]; then
  keytool -genkeypair -v -keystore "$KEYSTORE" \
    -storepass android -alias androiddebugkey -keypass android \
    -keyalg RSA -keysize 2048 -validity 10000 \
    -dname "CN=tiven Debug,O=Android,C=UA" >/dev/null 2>&1
fi

OUT_APK="$ROOT_DIR/android/tiven-debug.apk"
"$APKSIGNER" sign --ks "$KEYSTORE" --ks-pass pass:android --key-pass pass:android \
  --out "$OUT_APK" "$BUILD_TMP/aligned.apk"
rm -rf "$BUILD_TMP"

echo ""
echo "SUCCESS! Signed ARM64 Debug APK ready:"
echo "  $OUT_APK"
echo "Install on phone: adb install -r $OUT_APK"
