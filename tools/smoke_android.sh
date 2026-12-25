#!/bin/sh
# Starts the app without a game on the connected device or emulator: the first
# screen comes up, survives rotation, input and the background, and nothing crashes.
set -eu
apk=$1
package=io.github.voobrazimoe.pinballillusions
adb install -r "$apk"
adb shell settings put system accelerometer_rotation 0
adb shell settings put global hide_error_dialogs 1
adb shell settings put secure immersive_mode_confirmations confirmed
adb shell input keyevent KEYCODE_WAKEUP
adb shell wm dismiss-keyguard
adb shell wm user-rotation lock 0

log() { adb logcat -d -v brief -s PinballIllusions:I AndroidRuntime:E libc:F DEBUG:F '*:S'; }
wait_for() {
    n=0
    until log | grep -q "$1"; do
        n=$((n + 1))
        if [ "$n" -ge 120 ]; then
            echo "timed out waiting for: $1" >&2
            log | grep -v 'A6_PRESENT\|A4_AUDIO' >&2
            adb logcat -d | tail -150 >&2
            exit 1
        fi
        sleep 1
    done
    echo "ok: $1"
}

adb logcat -c
adb shell am start -W -n "$package/.PinballActivity" --ez PF_DIAGNOSTICS true
wait_for A1_FRAME_PRESENTED
wait_for A2_SHELL_NO_DATA
wait_for 'A3_INPUT_STATE resumed=1 focused=1'
pid=$(adb shell pidof "$package" | tr -d '\r')
test -n "$pid"
adb logcat -c
adb shell wm user-rotation lock 1
wait_for 'A1_VIEWPORT.*orientation=landscape'
adb shell wm user-rotation lock 0
wait_for 'A1_VIEWPORT.*orientation=portrait'
adb shell input keyevent KEYCODE_F1 KEYCODE_ENTER KEYCODE_SHIFT_LEFT KEYCODE_SPACE
adb shell input swipe 250 600 250 300 200
# not the home key: a busy emulator can lose it
adb shell am start -W -a android.intent.action.MAIN -c android.intent.category.HOME
wait_for 'A3_INPUT_STATE resumed=0'
adb logcat -c -b main
adb shell am start -W -n "$package/.PinballActivity" --ez PF_DIAGNOSTICS true
wait_for 'A3_INPUT_STATE resumed=1 focused=1'
now=$(adb shell pidof "$package" | tr -d '\r' || true)
if [ "$pid" != "$now" ]; then
    echo "the app was restarted in the background: process $pid, now ${now:-none}" >&2
    adb shell dumpsys activity exit-info "$package" >&2
    adb logcat -d -b crash | tail -80 >&2
    adb logcat -d -b events | grep -E 'am_(proc|kill|crash|anr|low)' | tail -30 >&2
    exit 1
fi
# the emulator's own system apps may crash; only this one counts
if log | grep -E "PinballIllusions.*ERROR|Process: $package|Fatal signal.*pid $pid |UnsatisfiedLinkError"; then exit 1; fi
echo 'OK: first screen, rotation, input and background'
