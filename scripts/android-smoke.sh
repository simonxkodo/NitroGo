#!/bin/bash
# Tries the Android app on an emulator: the interface must appear, and a file
# sent by the command-line tool must arrive once accepted on the screen.
#
#   scripts/android-smoke.sh APK OUTPUT_DIR
#
# Needs ANDROID_HOME, KVM and an APK that includes x86_64. Screenshots and
# the system log are left in OUTPUT_DIR.
set -euo pipefail
apk=$1 out=$2 app=com.kodobeat.nitrogo
mkdir -p "$out"
out=$(cd "$out" && pwd)
image="system-images;android-34;google_apis;x86_64"
sdk="$ANDROID_HOME/cmdline-tools/latest/bin"
adb="$ANDROID_HOME/platform-tools/adb"
# Both tools below must agree on where the virtual device is.
export ANDROID_AVD_HOME="${RUNNER_TEMP:-/tmp}/avd"
mkdir -p "$ANDROID_AVD_HOME"

command -v convert >/dev/null || { sudo apt-get update -qq && sudo apt-get install -y -qq imagemagick; } >/dev/null 2>&1 || true
[ -w /dev/kvm ] || sudo chmod 666 /dev/kvm
(yes || true) | "$sdk/sdkmanager" emulator platform-tools "$image" >/dev/null
echo no | "$sdk/avdmanager" create avd -n smoke -k "$image" -d pixel_5 --force >/dev/null
"$ANDROID_HOME/emulator/emulator" -avd smoke -no-window -no-audio -no-boot-anim \
  -no-snapshot -gpu swiftshader_indirect >"$out/emulator.log" 2>&1 &
emulator=$!
finish() {
  # shellcheck disable=SC2181
  if [ $? -ne 0 ]; then
    echo "::group::Crashes and messages of the app"
    echo "Process: $("$adb" shell pidof "$app" || echo gone)"
    "$adb" logcat -b crash -d 2>/dev/null | tail -n 150 || true
    "$adb" logcat -d 2>/dev/null | grep -iE "wails|nitrogo|GoLog|am_|ActivityManager|lowmemory" | tail -n 80 || true
    echo "::endgroup::"
  fi
  "$adb" logcat -d >"$out/logcat.txt" 2>/dev/null || true
  "$adb" exec-out screencap -p >"$out/last.png" 2>/dev/null || true
  kill "$emulator" 2>/dev/null || true
}
trap finish EXIT

timeout 300 "$adb" wait-for-device
timeout 300 "$adb" shell 'while [ "$(getprop sys.boot_completed)" != 1 ]; do sleep 2; done'
"$adb" shell settings put global window_animation_scale 0
"$adb" install -r "$apk"
"$adb" logcat -c || true
"$adb" shell am start -W -n "$app/com.wails.app.MainActivity"

# screen_has TEXT: waits up to a minute for a text on the screen.
screen_has() {
  for _ in $(seq 1 20); do
    "$adb" shell uiautomator dump /sdcard/ui.xml >/dev/null 2>&1 || true
    "$adb" exec-out cat /sdcard/ui.xml >"$out/ui.xml" 2>/dev/null || true
    grep -qF "$1" "$out/ui.xml" && return 0
    sleep 3
  done
  echo "::error::\"$1\" did not appear on the screen"
  shot failed
  return 1
}
# tap TEXT: taps the middle of the last element with exactly that text (a
# dialog comes after the page it covers, which may have the same button).
tap() {
  local at
  at=$(python3 - "$out/ui.xml" "$1" <<'PY'
import re, sys, xml.etree.ElementTree as ET
at = ""
for n in ET.parse(sys.argv[1]).iter("node"):
    if sys.argv[2] in (n.get("text"), n.get("content-desc")):
        a, b, c, d = map(int, re.findall(r"\d+", n.get("bounds")))
        at = f"{(a + c) // 2} {(b + d) // 2}"
print(at)
PY
)
  [ -n "$at" ] || { echo "::error::no \"$1\" to tap"; return 1; }
  # shellcheck disable=SC2086
  "$adb" shell input tap $at
}

# shot NAME: keeps a screenshot, and prints the texts on the screen and a
# thumbnail (base64 JPEG) in the log, for who cannot download the artifact.
shot() {
  "$adb" exec-out screencap -p >"$out/$1.png"
  echo "::group::Screen: $1"
  grep -o ' text="[^"]\+"' "$out/ui.xml" || true
  if command -v convert >/dev/null; then
    echo "IMG:$1:$(convert "$out/$1.png" -resize 540x -quality 60 jpg:- | base64 -w0)"
  fi
  echo "::endgroup::"
}

screen_has "Ready to receive"
screen_has "Settings"
shot 1-start
echo "The interface is up."

# Cold starts: the app must still be there a few seconds later.
for i in $(seq 1 10); do
  "$adb" shell am force-stop "$app"
  "$adb" shell am start -W -n "$app/com.wails.app.MainActivity" >/dev/null
  sleep 4
  "$adb" shell pidof "$app" >/dev/null || { echo "::error::the app closed by itself at start $i of 10"; exit 1; }
done
echo "Ten starts, no crash."
screen_has "Ready to receive"

# The search: 10.0.2.2 is this machine as the emulator sees it. Broadcast does
# not reach it, so only the search can find the device answering there.
python3 - <<'PY' &
import json, socket
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
s.bind(("127.0.0.1", 40816))
while True:
    data, at = s.recvfrom(65536)
    if json.loads(data).get("direct"):
        s.sendto(json.dumps({"uuid": "{office}", "name": "Office PC", "operating_system": "windows",
                             "port": "40818", "uses_tls": False}).encode(), at)
PY
office=$!
screen_has "Search the network"
tap "Search the network"
screen_has "Office PC"
shot 2-search
kill "$office"
echo "The search found the device."

go build -o "$out/nitrogo" ./cmd/nitrogo
"$adb" forward tcp:41818 tcp:40818
head -c 3000000 /dev/urandom >"$out/sent.bin"
"$out/nitrogo" send -to 127.0.0.1:41818 "$out/sent.bin" >"$out/send.log" 2>&1 &
sender=$!
screen_has "Incoming files"
shot 3-offer
tap "Accept"
wait "$sender" || { tail -n 1 "$out/send.log"; screen_has "Completed"; exit 1; }
screen_has "Completed"
shot 4-received
got=$("$adb" shell "find /sdcard/Download/NitroGo /sdcard/Android/data/$app -name sent.bin 2>/dev/null; true" | tr -d '\r' | head -1)
echo "Received as: $got"
"$adb" pull "$got" "$out/got.bin" >/dev/null
cmp "$out/sent.bin" "$out/got.bin"
rm -f "$out/nitrogo" "$out/sent.bin" "$out/got.bin"
echo "The file arrived intact."
