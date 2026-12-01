#!/usr/bin/env bash
# Emulator check of background music: start a StreamMKV server on the host with one
# music library, have the app sign in and play (autotest.json hook), then look for the
# media session + media notification and take screenshots (app, notification shade,
# lock screen). Results go to music-test/ (uploaded as an artifact).
set -u
PKG=dev.un4ckn0wl3z.streammkv
OUT=music-test; mkdir -p "$OUT"
FILES=/sdcard/Android/data/$PKG/files

# One run: start the app (it signs in, plays, saves two songs and plays one from the
# device), then check the media session, the media notification and offline playback.
# The emulator sometimes posts none of the app's notifications at all (seen on busy CI
# runners, with the app's own log identical to a good run), so a run is tried twice.
run_once() {
  local try=$1
  ok=1
  adb shell am force-stop "$PKG"
  adb shell mkdir -p "$FILES"
  printf '{"server":"http://10.0.2.2:8090","user":"ci","pass":"ci-pass-123","play":"music","offline":true}' > /tmp/autotest.json
  adb push /tmp/autotest.json "$FILES/autotest.json"
  adb shell pm grant "$PKG" android.permission.POST_NOTIFICATIONS 2>/dev/null || true
  adb shell dumpsys package "$PKG" | grep -m1 "POST_NOTIFICATIONS" || echo "(POST_NOTIFICATIONS not listed)"
  adb logcat -c
  adb shell monkey -p "$PKG" -c android.intent.category.LAUNCHER 1 >/dev/null
  # wait for the app to sign in, play, save two songs and play one of them from the device
  for i in $(seq 1 40); do
    adb logcat -d | grep -qE "AUTOTEST: offline (playing|save timed out)" && break
    sleep 5
  done
  sleep 8
  adb exec-out screencap -p > "$OUT/$try-1-app.png"
  APP_PID=$(adb shell pidof "$PKG" | tr -d '\r')
  adb logcat -d --pid="$APP_PID" | grep -iE "AUTOTEST|media session|audio_service|AudioService|flutter|System.err|Exception" > "$OUT/logcat.txt"
  adb shell dumpsys media_session > "$OUT/media_session.txt"
  adb shell dumpsys notification --noredact > "$OUT/notification.txt"
  adb shell cmd statusbar expand-notifications; sleep 2
  adb exec-out screencap -p > "$OUT/$try-2-shade.png"
  adb shell cmd statusbar collapse
  adb shell input keyevent 26; sleep 2; adb shell input keyevent 26; sleep 3   # lock, then wake to the lock screen
  adb exec-out screencap -p > "$OUT/$try-3-lockscreen.png"

  echo "==== try $try"
  cat "$OUT/logcat.txt" | tail -80
  echo "---- media sessions for $PKG"
  grep -A12 "package=$PKG" "$OUT/media_session.txt" | head -40
  echo "---- notifications for $PKG"
  grep -E "pkg=$PKG" -A3 "$OUT/notification.txt" | head -30
  grep -q "package=$PKG" "$OUT/media_session.txt" || { echo "::warning::no media session for the app"; ok=0; }
  grep -A12 "package=$PKG" "$OUT/media_session.txt" | grep -q "state=PlaybackState {state=PLAYING\|state=3" || { echo "::warning::media session is not PLAYING"; ok=0; }
  notif=0
  for i in $(seq 1 10); do   # the notification is re-posted when the track changes: give it a moment
    adb shell dumpsys notification --noredact > "$OUT/notification.txt"
    grep -E "NotificationRecord.*pkg=$PKG" "$OUT/notification.txt" | grep -q "category=transport" && { notif=1; break; }
    sleep 2
  done
  [ $notif = 1 ] || { echo "::warning::no media notification (try $try)"; ok=0;
    echo "---- why? notification policy / foreground services for $PKG"
    grep -iE "$PKG" "$OUT/notification.txt" | grep -iE "block|ban|importance|snooz|channel" | head -15
    adb shell cmd appops get "$PKG" 2>/dev/null | grep -iE "NOTIFICATION|FOREGROUND|START_FOREGROUND" | head
    adb shell dumpsys activity services "$PKG" | grep -iE "ServiceRecord|isForeground|foregroundId|fgs" | head -15
    adb logcat -d | grep -iE "shedding|NotificationService|notification.*$PKG|$PKG.*notif|startForeground|fgs.*$PKG|$PKG.*fgs" | grep -v "^\s*at " | tail -30; }
  grep -q "AUTOTEST: offline playing=true file=true" "$OUT/logcat.txt" || { echo "::warning::saved song didn't play from the device"; ok=0; }
}

run_once 1
if [ $ok = 0 ]; then
  echo "::warning::music check failed once — trying again"
  run_once 2
fi
[ $ok = 1 ] && echo "Media session, notification and offline music OK" || exit 1
