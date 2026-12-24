#!/bin/bash
# Usage: tools/build_macos.sh GAMEDIR [universal|arm64|x86_64]
# GAMEDIR is the game unpacked by tools/pmax.py. The app holds the translated
# program: a private development build. Needs Xcode's command line tools, Go
# and Python 3 with capstone.
set -euo pipefail
game=$(cd "$1" && pwd)
target=${2:-universal}
cd "$(dirname "$0")/.."
case "$target" in
    universal) archs=(arm64 x86_64) ;;
    arm64|x86_64) archs=("$target") ;;
    *) echo 'target: universal, arm64 or x86_64' >&2; exit 2 ;;
esac
python3 tools/x86go.py "$game" build/gen
build=build/macos-$target
mkdir -p "$build"
trilogy=github.com/voobrazimoe/pinball-fantasies-native/trilogy
go mod download "$trilogy"
shared=$(go list -m -f '{{.Dir}}' "$trilogy")/hosts/macos
export CC="$(xcrun --find clang)" MACOSX_DEPLOYMENT_TARGET=13.0
export SDKROOT="$(xcrun --sdk macosx --show-sdk-path)"
frameworks=(AppKit AudioToolbox CoreAudio IOKit Security CoreFoundation CoreGraphics QuartzCore Metal CoreVideo GameController)
objc=(-fobjc-arc -fblocks "${frameworks[@]/#/-Wl,-framework,}")
binaries=()
for arch in "${archs[@]}"; do
    case "$arch" in arm64) goarch=arm64 ;; x86_64) goarch=amd64 ;; esac
    flags="-isysroot $SDKROOT -arch $arch -mmacosx-version-min=13.0"
    GOOS=darwin GOARCH="$goarch" CGO_ENABLED=1 CGO_CFLAGS="$flags" CGO_LDFLAGS="$flags" \
        go build -tags recomp -trimpath -buildmode=c-archive -o "$build/libpiengine-$arch.a" ./cmd/piengine
    "$CC" -arch "$arch" -isysroot "$SDKROOT" -mmacosx-version-min=13.0 -Wall -Wextra -O2 "${objc[@]}" \
        -Ihosts/macos -I"$shared" "$shared"/{main,gamepad,frame_view,audio_host,native_input}.m \
        "$shared/host_logic.c" hosts/macos/storage.m "$build/libpiengine-$arch.a" -o "$build/pinballillusions-$arch"
    binaries+=("$build/pinballillusions-$arch")
done
app="$build/Pinball Illusions.app"
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp hosts/macos/Info.plist "$app/Contents/Info.plist"
/usr/libexec/PlistBuddy -c "Add :PFHostBuild string $(git rev-parse --short HEAD)" "$app/Contents/Info.plist"
/usr/libexec/PlistBuddy -c "Add :PFHostArchitecture string $target" "$app/Contents/Info.plist"
lipo -create "${binaries[@]}" -output "$app/Contents/MacOS/pinballillusions"
codesign --force --sign - "$app"
echo "built $app"
