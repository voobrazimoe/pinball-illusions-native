#!/bin/sh
# Builds the engine for the Android app into build/android/<abi>.
# Usage: ANDROID_NDK_HOME=... tools/build_android_engine.sh [arm64-v8a|x86_64]
set -eu
cd "$(dirname "$0")/.."
ndk=${ANDROID_NDK_HOME:-${ANDROID_NDK_ROOT:-}}
test -n "$ndk" || { echo 'ANDROID_NDK_HOME must point to Android NDK r28 or newer' >&2; exit 2; }
bin="$ndk/toolchains/llvm/prebuilt/${PF_ANDROID_NDK_HOST_TAG:-linux-x86_64}/bin"
for abi in ${1:-arm64-v8a x86_64}; do
    case "$abi" in
        arm64-v8a) goarch=arm64 cc=aarch64-linux-android27-clang ;;
        x86_64) goarch=amd64 cc=x86_64-linux-android27-clang ;;
        *) echo "unknown ABI: $abi" >&2; exit 2 ;;
    esac
    out="build/android/$abi"
    mkdir -p "$out"
    echo "==> $abi"
    # Android 15 and later may use 16 KB pages.
    CGO_ENABLED=1 GOOS=android GOARCH="$goarch" CC="$bin/$cc" \
        CGO_LDFLAGS='-Wl,-z,max-page-size=16384 -Wl,-z,common-page-size=16384' \
        go build -trimpath -buildvcs=false -buildmode=c-shared -o "$out/libpfengine.so" ./cmd/piengine
    rm -f "$out/libpfengine.h"
done
