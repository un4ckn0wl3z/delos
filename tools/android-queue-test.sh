#!/usr/bin/env bash
# Emulator check: a music queue goes on to the next song by itself even when the server is
# slow to answer /api/me, with the screen off (the "music stops in the middle of the queue"
# bug, crash report "Server did not respond (timeout)" from AudioController._load).
#
# Needs the CI server on :8090 (tools/ci-music-server.sh). Puts tools/ci-slow-proxy in front
# of it on :8091; the app's AutoTest.queue (app/lib/autotest.dart) switches the slow /api/me
# on, plays song 1 → 2 (A) and 2 → 3 (B), and logs the outcome. While each song change is
# under way this script samples the media session state and whether the music service is
# still a foreground service: a "paused" there takes the service out of the foreground,
# and with the screen off Android may then cut the app's network.
# Results go to queue-test/ (uploaded as an artifact).
set -u
PKG=dev.un4ckn0wl3z.streammkv
OUT=queue-test; mkdir -p "$OUT"
FILES=/sdcard/Android/data/$PKG/files

go build -o /tmp/ci-slow-proxy ./tools/ci-slow-proxy || exit 1
nohup /tmp/ci-slow-proxy -listen :8091 -to http://127.0.0.1:8090 > "$OUT/proxy.log" 2>&1 &
PROXY=$!
trap 'kill $PROXY 2>/dev/null' EXIT
for i in $(seq 1 20); do curl -sf http://127.0.0.1:8091/__slow?me=0 >/dev/null && break; sleep 1; done

# a fresh app: no songs saved on the device (a saved song plays without asking the server)
adb shell pm clear "$PKG" >/dev/null
adb shell pm grant "$PKG" android.permission.POST_NOTIFICATIONS 2>/dev/null || true
adb shell mkdir -p "$FILES"
printf '{"server":"http://10.0.2.2:8091","user":"ci","pass":"ci-pass-123","play":"queue"}' > /tmp/autotest.json
adb push /tmp/autotest.json "$FILES/autotest.json" >/dev/null
adb shell input keyevent KEYCODE_WAKEUP
adb logcat -c
adb shell monkey -p "$PKG" -c android.intent.category.LAUNCHER 1 >/dev/null

seen() { adb logcat -d -s flutter:I | grep -q "AUTOTEST: $1"; }
wait_for() { # marker, seconds
  for _ in $(seq 1 "$2"); do seen "$1" && return 0; seen "queue done" && return 1; sleep 1; done
  return 1
}
# media session state + foreground service, once a second, while a song change is under way
sample() {
  for i in $(seq 1 14); do
    st=$(adb shell dumpsys media_session | grep -A12 "package=$PKG" | grep -o "state=PlaybackState {state=[A-Z_]*([0-9]*)\|state=PlaybackState {state=[0-9]*" | head -1)
    fg=$(adb shell dumpsys activity services "$PKG" | grep -c "isForeground=true")
    echo "$1 t+${i}s ${st:-no session} foreground=$fg" | tee -a "$OUT/samples.txt"
    sleep 1
  done
}

ok=1
wait_for "queue started" 90 || { echo "::error::the queue did not start"; ok=0; }
adb shell input keyevent KEYCODE_SLEEP   # screen off, like a phone in a pocket
echo "screen off"
for step in A B; do
  if wait_for "queue $step transition" 120; then
    sample "$step"
  else
    echo "::error::song change $step did not begin"; ok=0
  fi
done
wait_for "queue done" 240 || { echo "::error::the test did not finish"; ok=0; }
adb shell input keyevent KEYCODE_WAKEUP

PID=$(adb shell pidof "$PKG" | tr -d '\r')
adb logcat -d > "$OUT/logcat-all.txt"
grep -E "flutter|AndroidRuntime|DEBUG" "$OUT/logcat-all.txt" | grep -E "AUTOTEST|music|media session|Unhandled|timeout|Fatal" > "$OUT/logcat.txt"

echo "---- app log"
cat "$OUT/logcat.txt" | tail -60
echo "---- proxy log"
grep -vE " (GET|HEAD) /api/(raw|cover)" "$OUT/proxy.log" | tail -40
echo "---- samples"
cat "$OUT/samples.txt" 2>/dev/null

[ -n "$PID" ] || { echo "::error::the app is not running any more"; ok=0; }
grep -qE "Fatal signal|FATAL EXCEPTION" "$OUT/logcat-all.txt" && { echo "::error::the app crashed"; ok=0; }
grep -q "Unhandled Exception" "$OUT/logcat-all.txt" && { echo "::error::unhandled Dart exception: $(grep -m1 -A1 'Unhandled Exception' "$OUT/logcat-all.txt")"; ok=0; }
for step in A B; do
  grep -q "AUTOTEST: queue $step ok" "$OUT/logcat.txt" || { echo "::error::song change $step: the next song did not start"; ok=0; }
done
if grep -q "AUTOTEST: queue failed" "$OUT/logcat.txt"; then echo "::error::$(grep -o 'AUTOTEST: queue failed.*' "$OUT/logcat.txt" | head -1)"; ok=0; fi
# B has to have met the slow /api/me (otherwise it tested nothing)
grep -q "slow: holding GET /api/me" "$OUT/proxy.log" || { echo "::error::the slow /api/me was never hit"; ok=0; }
if [ -s "$OUT/samples.txt" ]; then
  bad=$(grep -vE "(PLAYING|state=3).* foreground=[1-9]" "$OUT/samples.txt")
  if [ -n "$bad" ]; then
    echo "::error::during a song change the music was reported as not playing / the service left the foreground:"
    echo "$bad"; ok=0
  fi
fi

[ $ok = 1 ] && echo "Queue goes on through a slow server, screen off: OK" || exit 1
