#!/bin/bash
# Takes the App Store screenshots on the iOS Simulator (a Mac with an Apple
# processor): the real app, with made-up devices around it.
#
#   scripts/screenshots/ios.sh OUTPUT_DIR
set -euo pipefail
cd "$(dirname "$0")/../.."
mkdir -p "$1"
out=$(cd "$1" && pwd)
app=com.kodobeat.nitrogo
work=$(mktemp -d)
net=192.168.1

# 6.9" screen: 1320 x 2868.
type=$(xcrun simctl list devicetypes | grep -E "iPhone (17|16) Pro Max" | sort | tail -1 | sed -E 's/.*\((.*)\).*/\1/')
udid=$(xcrun simctl create shots "$type")
echo "Simulator: $type $udid"
xcrun simctl boot "$udid"

# The changes for the screenshots stay in this build.
cp frontend/app.js "$work/app.js"
pids=()
finish() {
  cp "$work/app.js" frontend/app.js
  kill "${pids[@]}" 2>/dev/null || true
  xcrun simctl delete "$udid" 2>/dev/null || true
}
trap finish EXIT
sed "s/SHOT_ADDRESS/\"$net.15\"/" scripts/screenshots/hook.js >>frontend/app.js
wails3 task ios:package NITROGO_VERSION=1.0.0 NITROGO_BUILD=1
go build -o "$work/nitrogo" ./cmd/nitrogo

xcrun simctl bootstatus "$udid" >/dev/null
xcrun simctl status_bar "$udid" override --time 9:41 --batteryState charged --batteryLevel 100 \
  --wifiBars 3 --cellularBars 4 --operatorName ""
xcrun simctl ui "$udid" appearance light
xcrun simctl install "$udid" bin/NitroGo.app

for n in 20 30 40; do sudo ifconfig lo0 alias "$net.$n/32"; done
python3 scripts/screenshots/lan.py announce "$net" & pids+=($!)
python3 scripts/screenshots/lan.py relay "$net.20" 24000000 & pids+=($!)

mkdir -p "$work/files" "$work/home"
head -c 4200000 /dev/urandom >"$work/files/Beach.jpg"
head -c 3100000 /dev/urandom >"$work/files/Sunset.jpg"
mkfile -n 700m "$work/files/Holiday.mov"
send() { HOME="$work/home" "$work/nitrogo" send -name "MacBook Pro" -to 127.0.0.1:41818 "$@" >>"$out/send.log" 2>&1; }

# A first start: it is slow, and it creates the settings file.
xcrun simctl launch "$udid" "$app"
data=$(xcrun simctl get_app_container "$udid" "$app" data)
for _ in $(seq 1 40); do
  config=$(find "$data" -name config.json | head -1)
  [ -n "$config" ] && break
  sleep 2
done
[ -n "$config" ] || { echo "::error::no settings file in $data"; find "$data" | head -50; exit 1; }
echo "Settings: ${config#"$data"}"
sleep 30

for lang in en it; do
  for n in 1 2 3 4; do
    xcrun simctl terminate "$udid" "$app" 2>/dev/null || true
    rm -rf "$data"/Documents/*
    cat >"$config" <<JSON
{"uuid": "{shot-$n}", "name": "iPhone", "language": "$lang", "auto_accept": true}
JSON
    xcrun simctl launch "$udid" "$app"
    sleep 12
    big=""
    case $n in
      3) send "$work/files/Holiday.mov" & big=$!; sleep 9 ;;
      4) send "$work/files/Beach.jpg" "$work/files/Sunset.jpg"
         if [ "$lang" = it ]; then send -text $'Prenotazione confermata per sabato, codice 4821.\nhttps://www.example.com'
         else send -text $'Booking confirmed for Saturday, code 4821.\nhttps://www.example.com'; fi
         sleep 7 ;; # the notice at the bottom goes away
    esac
    xcrun simctl io "$udid" screenshot --type=png "$out/$lang-$n.png"
    sips -g pixelWidth -g pixelHeight "$out/$lang-$n.png" | tail -2
    if [ -n "$big" ]; then kill "$big" 2>/dev/null || true; wait "$big" 2>/dev/null || true; fi
  done
done

# While here: after a while in the background the app must receive again.
ports() { lsof -nP -iTCP:40818 -sTCP:LISTEN -Fn | grep -c '^n' || true; }
echo "Before: $(ports) listening"
xcrun simctl launch "$udid" com.apple.mobilesafari
sleep 15
xcrun simctl launch "$udid" "$app"
sleep 5
echo "Back: $(ports) listening"
if send -text "after the background"; then
  echo "Received after the background."
else
  tail -n 2 "$out/send.log"
  echo "::error::the app does not receive after the background"
  exit 1
fi
xcrun simctl spawn "$udid" log show --last 1m --predicate 'process == "nitrogo"' 2>/dev/null | grep "receiving again" | tail -3 || true
