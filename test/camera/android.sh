#!/usr/bin/env bash
# The Android app's pictures in the README, taken from the app rather than drawn.
#
# task readme:pictures:app runs this from the repository's root, where adb and an
# emulator are - inside WSL on Windows - once it has built what this needs: the
# web binary for Linux in bin/linux and the app in bin/mobile. It serves a fresh
# instance beside the emulator, which reaches it as 10.0.2.2, answers its
# installer with the demo, as somebody trying QubitDesk out does, connects an
# agent's token, installs the app signed with a throwaway key - never the release
# key - and photographs four screens into doc/image:
#
#   app-connect    the screen that connects the app, as a new installation shows it
#   app-scan       the camera screen that reads a token's code
#   app-ticketlist the web interface in the app: the demo's tickets still to do
#   app-menu       the web interface's menu, opened over the page
#
# test/picture_test.go holds the README to exactly the names this shoots.
set -euo pipefail

sdk=${ANDROID_SDK_ROOT:-$HOME/android/sdk}
jdk=${JAVA_HOME:-$HOME/android/jdk}
port=${QUBITDESK_CAMERA_PORT:-8091}
package=io.github.dennisdko.qubitdesk
web_view_flags=/data/local/tmp/webview-command-line
apk=bin/mobile/outputs/apk/release/qubitdesk-mobile-release-unsigned.apk
into=doc/image

export PATH="$jdk/bin:$sdk/platform-tools:$PATH"

work=$(mktemp -d)
server=""
phone_zone=""

cleanup() {
  if [ -n "$server" ]; then kill "$server" 2> /dev/null || true; fi
  if [ -n "$phone_zone" ]; then adb shell cmd alarm set-timezone "$phone_zone" > /dev/null 2>&1 || true; fi
  adb shell rm -f "$web_view_flags" > /dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT

fail() {
  echo "android.sh: $*" >&2
  exit 1
}

[ -f bin/linux/qubitdesk-web ] || fail "no bin/linux/qubitdesk-web: run task readme:pictures:app"
[ -f "$apk" ] || fail "no $apk: run task readme:pictures:app"
adb get-state > /dev/null 2>&1 || fail "adb reaches no device: start an emulator first"

# ------------------------------------------------------------------ the phone

# English, as the README is. The app's own screens follow the phone's language
# and the web interface the browser's, which is the phone's as well. Changing it
# takes root, which an emulator's google_apis image allows, and a restart, after
# which the property that says the phone has booted starts again from nothing.
if [ "$(adb shell getprop persist.sys.locale | tr -d '\r')" != en-US ]; then
  adb root > /dev/null
  adb wait-for-device
  adb shell setprop persist.sys.locale en-US
  adb reboot
  adb wait-for-device
fi

for _ in $(seq 1 120); do
  [ "$(adb shell getprop sys.boot_completed 2> /dev/null | tr -d '\r')" = 1 ] && break
  sleep 2
done

# The screen stays the size the emulator started with, and the pictures are
# made half as wide afterwards by test/camera/shrink: a size set here with wm
# size is read by uiautomator with the bars of the starting size, so nothing
# in the last part of the screen had bounds for it - Connect once a code had
# filled the form, and the web interface's dock - though the picture showed it.
adb shell wm size reset > /dev/null
adb shell wm density reset > /dev/null

# An afternoon, whenever this runs, as the web interface's camera picks one -
# see afternoon in test/browser/readmepicture_test.go, and its note on POSIX's
# signs. The page follows the clock for its appearance until somebody chooses
# one, so the phone's own zone made every picture dark in the evening and light
# in the morning, beside web pictures that are always light. The phone is set to
# it, and the installation keeps it, so the tickets' times read in the zone the
# status bar shows; the phone's own zone is put back at the end.
phone_zone=$(adb shell getprop persist.sys.timezone | tr -d '\r')
offset=$((14 - $(date -u +%-H)))
case "$offset" in
  0) zone=Etc/GMT ;;
  -*) zone="Etc/GMT+${offset#-}" ;;
  *) zone="Etc/GMT-$offset" ;;
esac
adb shell cmd alarm set-timezone "$zone" > /dev/null

# --------------------------------------------------------- the installation

mkdir -p "$work/configs"
cp bin/linux/qubitdesk-web "$work/"
chmod +x "$work/qubitdesk-web"
tr -d '\r' < cmd/configs/.env > "$work/configs/.env"

# No database, so the binary serves its installer, which is answered with the
# demo as somebody trying QubitDesk out answers it.
(cd "$work" && exec env APP_ENV= HTTP_PORT="$port" METRICS_PORT=$((port + 1)) LOG_LEVEL=WARN \
  ./qubitdesk-web > "$work/log" 2>&1) &
server=$!

setup=""
for _ in $(seq 1 60); do
  setup=$(grep -o -E 'setup token: [0-9a-f]{32}' "$work/log" | head -n 1 | cut -d' ' -f3 || true)
  [ -n "$setup" ] && break
  sleep 1
done
[ -n "$setup" ] || {
  tail -n 20 "$work/log" >&2
  fail "the installer logged no setup token"
}

curl -fsS -X POST -H 'Content-Type: application/json' -H "X-Setup-Token: $setup" \
  -d '{"dialect":"sqlite","name":"demo","demo":true,"language":"en"}' \
  "http://127.0.0.1:$port/install/save" > /dev/null

# The installer answers every path with its page - whose markup carries the
# word title, too - so the application is the one answering in GoFr's JSON
# envelope: see ApplicationAnswered in test/harness/installer.go.
taken_over() { grep -q '^{"data":' <<< "$(curl -fsS "http://127.0.0.1:$port/api/v1/branding" 2> /dev/null)"; }
for _ in $(seq 1 60); do
  taken_over && break
  sleep 1
done
taken_over || {
  tail -n 20 "$work/log" >&2
  fail "the application never took over from the installer"
}

base="http://127.0.0.1:$port/api/v1"
jar="$work/jar"

# A session's changes carry its CSRF cookie back in X-CSRF-Token, and any answer
# sets the cookie, so a session starts with a read.
session() {
  rm -f "$jar"
  curl -fsS -c "$jar" "http://127.0.0.1:$port/" > /dev/null
}

signed_in() {
  curl -fsS -b "$jar" -c "$jar" -X "$1" -H 'Content-Type: application/json' \
    -H "Origin: http://127.0.0.1:$port" \
    -H "X-CSRF-Token: $(awk '$6 == "qubitdesk_csrf" { print $7 }' "$jar" | tail -n 1)" \
    "$base$2" ${3:+-d "$3"}
}

# As the owner of the token the phone is connected with, the way a program asks.
as_robin() {
  curl -fsS -X "$1" -H 'Content-Type: application/json' -H "Authorization: Bearer $token" \
    "$base$2" ${3:+-d "$3"}
}

session
signed_in POST /auth/login '{"email":"admin@local","password":"changeme123"}' > /dev/null
signed_in PUT /me/password '{"currentPassword":"changeme123","newPassword":"a-camera-password-1"}' > /dev/null
session
signed_in POST /auth/login '{"email":"admin@local","password":"a-camera-password-1"}' > /dev/null
signed_in PUT /settings/timezone "{\"timezone\":\"$zone\"}" > /dev/null

# No role named, so Robin gets those a new agent gets, and with them the places
# the README says the menu holds.
signed_in POST /users \
  '{"name":"Robin Keller","email":"robin@example.com","password":"robin-password-1"}' > /dev/null

# An account's first password is one to replace before it may do anything else,
# a token included.
session
signed_in POST /auth/login '{"email":"robin@example.com","password":"robin-password-1"}' > /dev/null
signed_in PUT /me/password '{"currentPassword":"robin-password-1","newPassword":"robins-own-password-2"}' > /dev/null
session
signed_in POST /auth/login '{"email":"robin@example.com","password":"robins-own-password-2"}' > /dev/null
token=$(signed_in POST /me/tokens '{"name":"Phone"}' | grep -o -E '"secret":"[^"]+"' | cut -d'"' -f4)
[ -n "$token" ] || fail "the installation made no token"

# The walk through recorded as seen, so it does not open over the pictures.
as_robin PUT /me/tour '{"seen":true}' > /dev/null

# ------------------------------------------------------------------- the app

# A key of its own each run, so the app is put on afresh: Android refuses an
# update signed with a key other than the installed one's.
tools=$(printf '%s\n' "$sdk"/build-tools/* | sort -V | tail -n 1)
keytool -genkeypair -keystore "$work/throwaway.keystore" -storepass throwaway -keypass throwaway \
  -alias throwaway -keyalg RSA -keysize 2048 -validity 1 -dname CN=throwaway > /dev/null 2>&1
"$tools/zipalign" -f 4 "$apk" "$work/aligned.apk"
"$tools/apksigner" sign --ks "$work/throwaway.keystore" --ks-pass pass:throwaway \
  --out "$work/app.apk" "$work/aligned.apk"
adb uninstall "$package" > /dev/null 2>&1 || true
adb install "$work/app.apk" > /dev/null
adb shell pm grant "$package" android.permission.CAMERA

# seen reads the screen once and answers the bounds of the first node on it
# whose text or description is $1. A node of the page that is off the screen
# has bounds of nothing, and is not on the screen. A reading that fails leaves
# no file behind, so an earlier screen is never read as this one.
seen() {
  adb shell rm -f /sdcard/ui.xml
  adb shell uiautomator dump /sdcard/ui.xml > "$work/reading" 2>&1 || true
  adb shell cat /sdcard/ui.xml 2> /dev/null |
    grep -o -E "(text|content-desc)=\"$1\"[^>]*bounds=\"\[[0-9]+,[0-9]+\]\[[0-9]+,[0-9]+\]\"" |
    grep -o -E '\[[0-9]+,[0-9]+\]\[[0-9]+,[0-9]+\]' | grep -v -F '[0,0][0,0]' | head -n 1 || true
}

# where is seen, waiting up to thirty seconds for $1 to come.
where() {
  for _ in $(seq 1 15); do
    local bounds
    bounds=$(seen "$1")
    if [ -n "$bounds" ]; then
      echo "$bounds"
      return
    fi
    sleep 2
  done
}

# missing fails saying what the screen held instead of $1, and what the last
# reading of it answered.
missing() {
  echo "the last reading: $(tail -n 1 "$work/reading" 2> /dev/null)" >&2
  echo "the screen held: $(adb shell cat /sdcard/ui.xml 2> /dev/null |
    grep -o -E '(text|content-desc)="[^"]+"[^>]*bounds="[^"]*"' |
    sed -E 's/^(text|content-desc)=("[^"]*").*bounds=("[^"]*")$/\2 \3/' | head -n 25 | tr '\n' ' ')" >&2
  fail "\"$1\" never appeared on the screen"
}

await() { [ -n "$(where "$1")" ] || missing "$1"; }

# reveal waits for the page to settle and then scrolls it up, a third of the
# screen at a time, until $1 stands in the upper three quarters of the screen,
# clear of the dock that covers its foot: on a telephone the tickets' table
# stands below the form that searches it, which is several screens long.
reveal() {
  local size width height bounds y1
  size=$(adb shell wm size | grep -o -E '[0-9]+x[0-9]+' | tail -n 1)
  width=${size%x*}
  height=${size#*x}
  sleep 3
  for _ in $(seq 1 20); do
    bounds=$(seen "$1")
    if [ -n "$bounds" ]; then
      read -r _ y1 _ _ <<< "$(echo "$bounds" | tr -c '0-9' ' ')"
      [ "$y1" -lt $((height * 3 / 4)) ] && return
    fi
    adb shell input swipe $((width / 2)) $((height * 2 / 3)) $((width / 2)) $((height / 3)) 400
    sleep 1
  done
  missing "$1"
}

tap() {
  local bounds x1 y1 x2 y2
  bounds=$(where "$1")
  [ -n "$bounds" ] || missing "$1"
  read -r x1 y1 x2 y2 <<< "$(echo "$bounds" | tr -c '0-9' ' ')"
  adb shell input tap $(((x1 + x2) / 2)) $(((y1 + y2) / 2))
}

# shoot writes the screen as it is to doc/image under the picture's name.
shoot() {
  sleep 2
  adb exec-out screencap -p > "$into/$1.png"
  echo "$1.png: $(($(stat -c %s "$into/$1.png") / 1024)) KB"
}

# What stands in for a graphics chip in an emulator leaves parts of a long page
# undrawn: the titles of the first tickets, half a lock, a stretch of the card
# behind them. Android 15's WebView 124 left out the same parts every time, and
# none of them once the page was drawn without it.
adb shell "echo 'webview --disable-gpu-rasterization' > $web_view_flags"

adb shell monkey -p "$package" -c android.intent.category.LAUNCHER 1 > /dev/null 2>&1
await 'Connect to your installation'
shoot app-connect

tap 'Scan the code'
await "Scan the token's code"

# An emulator renders its camera's room in software, and the first frames take
# a few seconds; until they come the window in the veil is black, and a screen
# that is nearly all black makes a small PNG.
for _ in $(seq 1 20); do
  adb exec-out screencap -p > "$work/scan.png"
  [ "$(stat -c %s "$work/scan.png")" -gt 60000 ] && break
  sleep 2
done
shoot app-scan

# Back rather than Cancel: the camera's preview keeps the screen from ever
# settling, and uiautomator reads no screen that does not settle - on an
# Android 30 emulator it never did, so Cancel was never found. Back leaves the
# scanner the way a person would.
adb shell input keyevent KEYCODE_BACK
await 'Connect to your installation'

# The code's link, the way the phone's camera hands it over; the app offers it
# and connects only once Connect is pressed.
adb shell "am start -a android.intent.action.VIEW -d 'qubitdesk://connect?url=http%3A%2F%2F10.0.2.2%3A$port&token=$token'" > /dev/null
tap 'Connect'
tap 'Tickets'
reveal 'The VPN connection drops every few minutes'
shoot app-ticketlist

tap 'More'
# One of the places More holds for an agent; My account opens from the initials
# instead.
await 'Changes'
shoot app-menu
