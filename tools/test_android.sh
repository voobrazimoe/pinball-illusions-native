#!/bin/sh
# Tests of the Android app that need neither a device nor the game. The shared
# host has its own in the Pinball Fantasies repository.
set -eu
cd "$(dirname "$0")/.."
trilogy=github.com/voobrazimoe/pinball-fantasies-native/trilogy
go mod download "$trilogy"
shared=$(go list -m -f '{{.Dir}}' "$trilogy")/hosts/android/java/io/github/voobrazimoe/trilogy
own=hosts/android/app/src/main/java/io/github/voobrazimoe/trilogy
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT HUP INT TERM
javac -d "$scratch" "$shared/Game.java" "$shared/SemanticUi.java" "$shared/Controls.java" "$shared/InteractionGeometry.java" \
    "$own/IllusionsGame.java" hosts/android/tests/IllusionsGameTest.java
java -cp "$scratch" io.github.voobrazimoe.trilogy.IllusionsGameTest
