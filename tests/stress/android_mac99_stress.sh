#!/usr/bin/env bash
# Multigravity Android Emulator High-Intensity Chaos & Stability Runner (on mac99)
# Honors global rules:
#   - Zero local Android Emulator images; runs on mac99 Pixel_8_API34 AVD
#   - Never syncs local.properties or release .jks signing keys to mac99
#   - Strictly staggered against iOS Simulator (shuts down iOS sims first)
#   - Unconditionally kills Android emulator and cleans /tmp on mac99 on exit

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
MAC99_HOST="${MAC99_HOST:-mac99}"
SEED="${CHAOS_SEED:-42}"
MONKEY_EVENTS="${CHAOS_ANDROID_MONKEY_EVENTS:-600}"
AVD_NAME="${CHAOS_ANDROID_AVD:-Pixel_8_API34}"
CHAOS_PORT="${CHAOS_ANDROID_PORT:-58993}"
REPORT_DIR="${CHAOS_REPORT_DIR:-/tmp/mgy-stress-report/android}"
TABLET_MODE="${CHAOS_ANDROID_TABLET:-0}"
FORCE_SHUTDOWN_IOS="${CHAOS_FORCE_SHUTDOWN_IOS:-0}"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --seed) SEED="$2"; shift 2 ;;
    --monkey-events) MONKEY_EVENTS="$2"; shift 2 ;;
    --avd) AVD_NAME="$2"; shift 2 ;;
    --port) CHAOS_PORT="$2"; shift 2 ;;
    --tablet) TABLET_MODE=1; shift ;;
    --force-shutdown-ios) FORCE_SHUTDOWN_IOS=1; shift ;;
    --report-dir) REPORT_DIR="$2"; shift 2 ;;
    *) echo "Unknown arg: $1" >&2; exit 2 ;;
  esac
done

mkdir -p "$REPORT_DIR"
REMOTE_SRC="/tmp/mgy-android-stress-src"
REMOTE_OUT="/tmp/mgy-android-stress-out"

cleanup_remote() {
  ssh -o BatchMode=yes "$MAC99_HOST" '
    source ~/.zshenv 2>/dev/null || true
    pkill -f "/tmp/mgy-chaos-gateway-android" >/dev/null 2>&1 || true
    adb emu kill >/dev/null 2>&1 || true
    pkill -f "qemu-system-" >/dev/null 2>&1 || true
    rm -rf /tmp/mgy-android-stress-src /tmp/mgy-android-stress-out /tmp/mgy-chaos-gateway-android /tmp/mgy-emu-stress.log /tmp/mgy_android_remote_run.sh
  ' >/dev/null 2>&1 || true
}
trap cleanup_remote EXIT

echo "[ANDROID-CHAOS] Probing $MAC99_HOST..."
ssh -o BatchMode=yes -o ConnectTimeout=5 "$MAC99_HOST" 'echo OK' >/dev/null

# 16GB RAM stagger rule + concurrent session safety: refuse to interrupt an active iOS Simulator / xcodebuild job
if [[ "$FORCE_SHUTDOWN_IOS" != "1" ]]; then
  BUSY_INFO="$(ssh -o BatchMode=yes "$MAC99_HOST" '
    ios_booted="$(xcrun simctl list devices booted 2>/dev/null | grep -c "(Booted)" || true)"
    xcode_busy="$(pgrep -f "xcodebuild" >/dev/null 2>&1 && echo 1 || echo 0)"
    echo "${ios_booted}:${xcode_busy}"
  ')"
  if [[ "$BUSY_INFO" != "0:0" ]]; then
    echo "[ANDROID-CHAOS] $MAC99_HOST has active iOS Simulator/xcodebuild (booted:xcode=${BUSY_INFO}); refusing to run concurrently (pass --force-shutdown-ios only when idle)." >&2
    exit 12
  fi
fi

echo "[ANDROID-CHAOS] Syncing Android + chaos-gateway source to $MAC99_HOST:$REMOTE_SRC ..."
ssh -o BatchMode=yes "$MAC99_HOST" "mkdir -p $REMOTE_SRC"
rsync -az --delete \
  --exclude 'build' \
  --exclude '.gradle' \
  --exclude 'local.properties' \
  --exclude '*.jks' \
  --exclude '*.keystore' \
  --exclude 'app/build' \
  --exclude '.idea' \
  --exclude '.cxx' \
  "$REPO_ROOT/android/" "$MAC99_HOST:$REMOTE_SRC/android/"

rsync -az --delete \
  --exclude '.git' \
  --exclude 'android' \
  --exclude 'ios' \
  --exclude 'private-docs' \
  --exclude 'images' \
  --exclude 'dist' \
  --exclude 'bin' \
  --exclude 'logs' \
  --exclude 'node_modules' \
  "$REPO_ROOT/go.mod" "$REPO_ROOT/go.sum" "$REPO_ROOT/cmd" "$REPO_ROOT/web" "$REPO_ROOT/internal" \
  "$MAC99_HOST:$REMOTE_SRC/"

echo "[ANDROID-CHAOS] Running Android Emulator chaos suite on $MAC99_HOST (avd=$AVD_NAME, tablet=$TABLET_MODE, seed=$SEED, monkey=$MONKEY_EVENTS)..."

REMOTE_EXIT=0
ssh -o BatchMode=yes "$MAC99_HOST" "cat > /tmp/mgy_android_remote_run.sh" <<'EOF'
set -euo pipefail
source ~/.zshenv 2>/dev/null || true
export PATH="/opt/homebrew/bin:/usr/local/bin:$PATH"
export GOPROXY="http://192.168.50.39:10001,https://goproxy.cn,direct"
export NO_PROXY="localhost,127.0.0.1,::1,192.168.50.0/24,192.168.50.39,192.168.50.99,*.local"
export no_proxy="$NO_PROXY"

PKG="com.antigravity.mobile"
mkdir -p "$REMOTE_OUT"

# 16GB RAM stagger rule: ensure no leftover iOS simulator is running when forced, or re-check idle
if [[ "${FORCE_SHUTDOWN_IOS:-0}" == "1" ]]; then
  xcrun simctl shutdown all >/dev/null 2>&1 || true
else
  if xcrun simctl list devices booted 2>/dev/null | grep -q "(Booted)"; then
    echo "[ANDROID-CHAOS] iOS Simulator became active on mac99; aborting before booting Android Emulator." >&2
    exit 12
  fi
fi
adb emu kill >/dev/null 2>&1 || true
sleep 1

# Build chaos-gateway binary
echo "[ANDROID-CHAOS] Building chaos-gateway..."
(cd "$REMOTE_SRC" && go build -o /tmp/mgy-chaos-gateway-android ./cmd/chaos-gateway)

# Start chaos-gateway on mac99 loopback
/tmp/mgy-chaos-gateway-android -host 127.0.0.1 -port "$CHAOS_PORT" -scenario baseline -seed "$SEED" >"$REMOTE_OUT/chaos_gateway.log" 2>&1 &
GW_PID=$!
trap 'kill "$GW_PID" >/dev/null 2>&1 || true' EXIT

for _ in $(seq 1 30); do
  if curl -fsS "http://127.0.0.1:${CHAOS_PORT}/healthz" >/dev/null 2>&1; then break; fi
  sleep 0.2
done
curl -fsS "http://127.0.0.1:${CHAOS_PORT}/healthz" >/dev/null

# Build Direct Debug APK on mac99 (no release keystore ever leaves local Mac)
echo "[ANDROID-CHAOS] Building assembleDirectDebug APK..."
(cd "$REMOTE_SRC/android" && chmod +x gradlew && ./gradlew assembleDirectDebug --no-daemon >"$REMOTE_OUT/gradle_build.log" 2>&1) || {
  tail -n 60 "$REMOTE_OUT/gradle_build.log" >&2
  exit 11
}
APK_PATH="$REMOTE_SRC/android/app/build/outputs/apk/direct/debug/app-direct-debug.apk"

# Boot headless Android Emulator (fallback to swiftshader_indirect if host Metal unavailable)
boot_emu() {
  local gpu_mode="$1"
  echo "[ANDROID-CHAOS] Booting $AVD_NAME (gpu=$gpu_mode)..."
  nohup emulator -avd "$AVD_NAME" -no-window -no-audio -no-boot-anim -no-snapshot-save \
    -gpu "$gpu_mode" -feature -Vulkan >"$REMOTE_OUT/emu_${gpu_mode}.log" 2>&1 < /dev/null &
  for _ in $(seq 1 60); do
    if adb devices 2>/dev/null | grep -qE "emulator-[0-9]+[[:space:]]+device"; then
      break
    fi
    sleep 1
  done
  if ! adb devices 2>/dev/null | grep -qE "emulator-[0-9]+[[:space:]]+device"; then
    echo "[ANDROID-CHAOS] Emulator did not appear in adb devices (gpu=$gpu_mode)" >&2
    tail -n 25 "$REMOTE_OUT/emu_${gpu_mode}.log" >&2 || true
    return 1
  fi
  for _ in $(seq 1 90); do
    if [[ "$(adb shell getprop sys.boot_completed 2>/dev/null | tr -d '\r\n')" == "1" ]]; then
      echo "[ANDROID-CHAOS] Emulator boot_completed=1 (gpu=$gpu_mode)"
      return 0
    fi
    sleep 1
  done
  echo "[ANDROID-CHAOS] Timed out waiting for sys.boot_completed=1" >&2
  return 1
}

if ! boot_emu host; then
  echo "[ANDROID-CHAOS] Host GPU boot failed; falling back to swiftshader_indirect..."
  adb emu kill >/dev/null 2>&1 || true
  pkill -f "qemu-system-" >/dev/null 2>&1 || true
  sleep 2
  boot_emu swiftshader_indirect
fi

# Wait briefly for cold-boot post-boot I/O burst to settle before Phase 1
sleep 3
for _ in $(seq 1 10); do
  pm_ok="$(adb shell pm path android 2>/dev/null | tr -d '\r\n' || true)"
  io_line="$(adb shell cat /proc/pressure/io 2>/dev/null | tr -d '\r' || true)"
  some10="$(printf '%s\n' "$io_line" | awk '/^some / {for(i=1;i<=NF;i++) if($i~/^avg10=/) {sub("avg10=","",$i); print $i; exit}}')"
  full10="$(printf '%s\n' "$io_line" | awk '/^full / {for(i=1;i<=NF;i++) if($i~/^avg10=/) {sub("avg10=","",$i); print $i; exit}}')"
  some10="${some10:-0}"
  full10="${full10:-0}"
  if [[ "$pm_ok" == package:* ]] && awk "BEGIN{exit !($full10 < 15.0 && $some10 < 35.0)}"; then
    break
  fi
  sleep 2
done

# Reverse loopback port so Android connects cleanly to 127.0.0.1:$CHAOS_PORT
adb reverse "tcp:${CHAOS_PORT}" "tcp:${CHAOS_PORT}"

# Install APK, grant notification & audio permissions, configure layout/animations
# If an older APK signed with a different keystore (e.g. local release/debug build) remains on the AVD,
# uninstall it cleanly before installing the mac99 debug build to prevent INSTALL_FAILED_UPDATE_INCOMPATIBLE.
if ! adb install -r "$APK_PATH" >/dev/null 2>&1; then
  adb uninstall "$PKG" >/dev/null 2>&1 || true
  adb install -r "$APK_PATH" >/dev/null
fi
adb shell pm grant "$PKG" android.permission.POST_NOTIFICATIONS >/dev/null 2>&1 || true
adb shell pm grant "$PKG" android.permission.RECORD_AUDIO >/dev/null 2>&1 || true
adb shell settings put global window_animation_scale 0.0 || true
adb shell settings put global transition_animation_scale 0.0 || true
adb shell settings put global animator_duration_scale 0.0 || true
adb shell settings put system accelerometer_rotation 0 || true
adb shell settings put system user_rotation 0 || true
adb shell svc wifi enable >/dev/null 2>&1 || true
if [[ "$TABLET_MODE" == "1" ]]; then
  echo "[ANDROID-CHAOS] Applying simulated tablet/foldable split-layout display (1800x2400 @ 320dpi)..."
  adb shell wm size 1800x2400 || true
  adb shell wm density 320 || true
  LIST_TAP_X=360
  DETAIL_X=1250
  COMPOSER_X=1250
  sleep 1
else
  adb shell wm size reset || true
  adb shell wm density reset || true
  LIST_TAP_X=540
  DETAIL_X=540
  COMPOSER_X=540
fi

# Start continuous logcat capture
adb logcat -c
adb logcat -v time > "$REMOTE_OUT/logcat.txt" 2>&1 &
LOGCAT_PID=$!

sample_mem() {
  local tag="$1"
  local dump_file="${2:-}"
  local raw
  raw="$(adb shell dumpsys meminfo "$PKG" 2>/dev/null || true)"
  if [[ -n "$dump_file" ]]; then
    printf '%s\n' "$raw" > "$dump_file"
  fi
  local pss_kb
  pss_kb="$(printf '%s\n' "$raw" | awk '/TOTAL PSS:/ {print $3; exit} /TOTAL / {print $2; exit}' | tr -d '\r\n')"
  local pss_mb
  pss_mb="$(awk "BEGIN{printf \"%.2f\", ${pss_kb:-0}/1024}")"
  echo "${tag},${pss_mb}" >> "$REMOTE_OUT/memory_samples.csv"
}

assert_alive() {
  local phase="$1"
  local pid
  pid="$(adb shell pidof "$PKG" 2>/dev/null | tr -d '\r\n' || true)"
  if [[ -z "$pid" ]]; then
    echo "[ANDROID-CHAOS] PROCESS DIED during phase: $phase" >&2
    adb exec-out screencap -p > "$REMOTE_OUT/crash_${phase}.png" 2>/dev/null || true
    return 1
  fi
  return 0
}

chaos_post() {
  curl -fsS -X POST "http://127.0.0.1:${CHAOS_PORT}$1" -H "Content-Type: application/json" -d "${2:-{}}" >/dev/null
}

echo "phase,pss_mb" > "$REMOTE_OUT/memory_samples.csv"
adb shell dumpsys gfxinfo "$PKG" reset >/dev/null 2>&1 || true

# ---- Phase 1: Auto-Pair + Baseline + Rapid Back Key ----
echo "[ANDROID-CHAOS] Phase 1: baseline auto-pair & rapid back-key stress..."
chaos_post "/_chaos/reset"
adb shell am force-stop "$PKG"
adb shell am start -W -n "$PKG/.MainActivity" \
  --ez chaos_strict_mode true \
  --ez chaos_reset true \
  --es chaos_pair_url "http://127.0.0.1:${CHAOS_PORT}" \
  --es chaos_pair_code "CHAOS-000000" >/dev/null
sleep 4
sample_mem "baseline_paired"
assert_alive "phase1_baseline"

# Tap first conversation row, scroll, and hammer Back key (regression check for chat-back crash)
adb shell input tap "$LIST_TAP_X" 520
sleep 1.5
adb shell input swipe "$DETAIL_X" 1600 "$DETAIL_X" 500 180
adb shell input swipe "$DETAIL_X" 500 "$DETAIL_X" 1600 180
adb shell input keyevent 4
sleep 0.4
adb shell input tap "$LIST_TAP_X" 520
sleep 0.6
adb shell input keyevent 4
adb shell input keyevent 4
sleep 0.8
# Re-bring to foreground if double-back sent it home
adb shell am start -W -n "$PKG/.MainActivity" >/dev/null
sleep 1
assert_alive "phase1_back_stress"

# ---- Phase 2: Empty State ----
echo "[ANDROID-CHAOS] Phase 2: empty_state resilience..."
chaos_post "/_chaos/scenario" "{\"scenario\":\"empty_state\",\"seed\":$SEED}"
adb shell input swipe "$LIST_TAP_X" 450 "$LIST_TAP_X" 1500 250
sleep 1.5
assert_alive "phase2_empty"
sample_mem "empty_state"

# ---- Phase 3: Giant Scale (260 Chats + 110KB Torture Markdown/KaTeX) ----
echo "[ANDROID-CHAOS] Phase 3: giant_scale (260 chats + 110KB torture payload)..."
chaos_post "/_chaos/scenario" "{\"scenario\":\"giant_scale\",\"seed\":$SEED}"
adb shell input swipe "$LIST_TAP_X" 450 "$LIST_TAP_X" 1500 250
sleep 2.5
for _ in 1 2 3 4; do
  adb shell input swipe "$LIST_TAP_X" 1800 "$LIST_TAP_X" 400 120
done
for _ in 1 2 3 4; do
  adb shell input swipe "$LIST_TAP_X" 400 "$LIST_TAP_X" 1800 120
done
# Open top pinned 110KB torture conversation
adb shell input tap "$LIST_TAP_X" 520
sleep 2.5
for _ in 1 2 3 4 5; do
  adb shell input swipe "$DETAIL_X" 600 "$DETAIL_X" 1800 120
  adb shell input swipe "$DETAIL_X" 1800 "$DETAIL_X" 600 120
done
sample_mem "giant_scale"
assert_alive "phase3_giant_scale"
adb shell input keyevent 4
sleep 1

# ---- Phase 4: Stream Storm + Mid-Stream Switches + Network Chaos + Wi-Fi Oscillation ----
echo "[ANDROID-CHAOS] Phase 4: stream_storm + concurrent switch/draft + network_chaos + Wi-Fi oscillation..."
chaos_post "/_chaos/scenario" "{\"scenario\":\"stream_storm\",\"seed\":$SEED}"
adb shell input swipe "$LIST_TAP_X" 450 "$LIST_TAP_X" 1500 250
sleep 1.5
for row_y in 520 760 1000; do
  adb shell input tap "$LIST_TAP_X" "$row_y"
  sleep 1.2
  # Tap bottom composer area and inject quick text draft while 25Hz stream deltas arrive
  adb shell input tap "$COMPOSER_X" 2220
  sleep 0.3
  adb shell input text "raceprobe" >/dev/null 2>&1 || true
  sleep 0.4
  if [[ "$row_y" != "1000" && "$TABLET_MODE" != "1" ]]; then
    adb shell input keyevent 4
    sleep 0.4
    adb shell input keyevent 4
    sleep 0.5
  fi
done
sleep 1.5
chaos_post "/_chaos/scenario" "{\"scenario\":\"network_chaos\",\"seed\":$SEED}"
chaos_post "/_chaos/trigger" '{"action":"drop_all_ws"}'
chaos_post "/_chaos/trigger" '{"action":"broadcast_draft_conflict","cascadeId":"chaos-conv-1"}'
chaos_post "/_chaos/trigger" '{"action":"broadcast_account_switch"}'
adb shell svc wifi disable >/dev/null 2>&1 || true
sleep 1.5
adb shell svc wifi enable >/dev/null 2>&1 || true
sleep 2.0
sample_mem "network_chaos"
assert_alive "phase4_network_chaos"

# ---- Phase 5: OS Boundary Torture (Rotation, Dark/Light, 1.85x Font, LowMem Trim, Process Kill + Restore) ----
echo "[ANDROID-CHAOS] Phase 5: OS boundaries (rotation, theme, font 1.85x, trim-memory, kill & restore)..."
adb shell settings put system user_rotation 1 || true
sleep 1.0
adb shell input swipe 540 800 540 300 180 || true
adb shell settings put system user_rotation 0 || true
sleep 1.0
adb shell cmd uimode night yes >/dev/null 2>&1 || true
sleep 0.7
adb shell cmd uimode night no >/dev/null 2>&1 || true
sleep 0.7
adb shell cmd uimode night yes >/dev/null 2>&1 || true
adb shell settings put system font_scale 1.85 || true
sleep 1.2
adb shell am send-trim-memory "$PKG" RUNNING_CRITICAL >/dev/null 2>&1 || true
sleep 1.0
adb shell settings put system font_scale 1.0 || true
assert_alive "phase5_os_boundaries"

# Simulate OS background process kill & cold state restore (keep StrictMode active after restore!)
adb shell input keyevent 3 # Home
sleep 0.8
adb shell am kill "$PKG" >/dev/null 2>&1 || true
sleep 0.8
adb shell am start -W -n "$PKG/.MainActivity" --ez chaos_strict_mode true >/dev/null
sleep 2.5
sample_mem "post_kill_restore"
assert_alive "phase5_cold_restore"

# ---- Phase 6: Deterministic Seeded Monkey Fuzzing ----
echo "[ANDROID-CHAOS] Phase 6: seeded monkey ($MONKEY_EVENTS events, seed=$SEED)..."
chaos_post "/_chaos/scenario" "{\"scenario\":\"search_torture\",\"seed\":$SEED}"
adb shell input swipe "$LIST_TAP_X" 450 "$LIST_TAP_X" 1500 250
sleep 1.5
adb shell settings put global policy_control 'immersive.status=*' >/dev/null 2>&1 || true
adb shell cmd statusbar collapse >/dev/null 2>&1 || true
MONKEY_EXIT=0
adb shell monkey -p "$PKG" -s "$SEED" --throttle 55 \
  --pct-syskeys 0 --pct-appswitch 5 --pct-touch 48 --pct-motion 30 --pct-nav 10 --pct-majornav 7 \
  "$MONKEY_EVENTS" > "$REMOTE_OUT/monkey.log" 2>&1 || MONKEY_EXIT=$?

adb shell cmd statusbar collapse >/dev/null 2>&1 || true
adb shell settings put global policy_control null >/dev/null 2>&1 || true
adb shell cmd connectivity airplane-mode disable >/dev/null 2>&1 || true
adb shell settings put global airplane_mode_on 0 >/dev/null 2>&1 || true
adb shell svc wifi enable >/dev/null 2>&1 || true
sleep 1.5
adb shell am start -W -n "$PKG/.MainActivity" >/dev/null 2>&1 || true
sleep 1.5
sample_mem "post_monkey" "$REMOTE_OUT/meminfo_post_monkey.txt"
adb exec-out screencap -p > "$REMOTE_OUT/final_screen.png" 2>/dev/null || true
adb shell dumpsys gfxinfo "$PKG" > "$REMOTE_OUT/gfxinfo.txt" 2>/dev/null || true
curl -fsS "http://127.0.0.1:${CHAOS_PORT}/_chaos/state" > "$REMOTE_OUT/chaos_state.json" 2>/dev/null || echo '{}' > "$REMOTE_OUT/chaos_state.json"
if [[ "${SETTLE_SEC:-30}" -gt 0 ]]; then
  echo "[ANDROID-CHAOS] Cooling down ${SETTLE_SEC:-30}s (>25s idle WebView reclaim window) before settled memory sample..."
  sleep "${SETTLE_SEC:-30}"
  assert_alive "phase6_settled"
  sample_mem "post_monkey_settled" "$REMOTE_OUT/meminfo_post_monkey_settled.txt"
fi

kill "$LOGCAT_PID" >/dev/null 2>&1 || true
sleep 0.5

# ---- Oracles: Parse logcat, gfxinfo, memory ----
FATAL_COUNT="$(grep -cE "FATAL EXCEPTION|AndroidRuntime: FATAL|OutOfMemoryError" "$REMOTE_OUT/logcat.txt" 2>/dev/null || true)"
ANR_IN_COUNT="$(grep -cE "ANR in ${PKG}([[:space:]]|$|\()" "$REMOTE_OUT/logcat.txt" 2>/dev/null || true)"
if [[ "${ANR_IN_COUNT:-0}" -gt 0 ]]; then
  ANR_COUNT="$ANR_IN_COUNT"
else
  ANR_COUNT="$(grep -cE "Application Not Responding.*${PKG}" "$REMOTE_OUT/logcat.txt" 2>/dev/null || true)"
fi
if [[ "${ANR_COUNT:-0}" -gt 0 ]]; then
  {
    echo "=== dumpsys dropbox --print data_app_anr ==="
    adb shell dumpsys dropbox --print data_app_anr 2>/dev/null | tail -n 250 || true
    echo "=== /data/anr latest trace ==="
    LATEST_ANR="$(adb shell "ls -t /data/anr 2>/dev/null | head -n 1" | tr -d '\r\n' || true)"
    if [[ -n "$LATEST_ANR" ]]; then
      echo "file: /data/anr/$LATEST_ANR"
      adb shell "head -n 220 '/data/anr/$LATEST_ANR'" 2>/dev/null || true
    fi
  } > "$REMOTE_OUT/anr_traces.txt" 2>/dev/null || true
fi
# Count StrictMode violations, severe Choreographer frame skips, and runtime errors attributable to our app PIDs
APP_PIDS="$(grep -oE "Start proc [0-9]+:${PKG}" "$REMOTE_OUT/logcat.txt" | awk '{split($3,a,":"); print a[1]}' | sort -u | tr '\n' '|' | sed 's/|$//')"
if [[ -n "$APP_PIDS" ]]; then
  grep -E "StrictMode\([[:space:]]*(${APP_PIDS})\):" "$REMOTE_OUT/logcat.txt" > "$REMOTE_OUT/strictmode_full.txt" 2>/dev/null || true
  # Exclude known AOSP Android 14 (API 34) framework-internal @hide InsetsSourceControl SurfaceControl leash leak
  # (0 app frames, triggered during WindowManager/IME task-switch finalization) while preserving full log in strictmode_full.txt.
  AOSP_STRICT_IGNORED="$(grep -c "StrictMode policy violation.*Callsite: InsetsSourceControl" "$REMOTE_OUT/strictmode_full.txt" 2>/dev/null || true)"
  STRICT_COUNT="$(grep "StrictMode policy violation" "$REMOTE_OUT/strictmode_full.txt" 2>/dev/null | grep -cv "Callsite: InsetsSourceControl" || true)"
  head -n 120 "$REMOTE_OUT/strictmode_full.txt" > "$REMOTE_OUT/strictmode_excerpt.txt" 2>/dev/null || true
  SEVERE_JANK_COUNT="$(grep -E "Choreographer\([[:space:]]*(${APP_PIDS})\):" "$REMOTE_OUT/logcat.txt" | grep -cE "Skipped ([3-9][0-9]|[1-9][0-9]{2,}) frames" 2>/dev/null || true)"
  grep -E "Choreographer\([[:space:]]*(${APP_PIDS})\):" "$REMOTE_OUT/logcat.txt" | grep -E "Skipped ([3-9][0-9]|[1-9][0-9]{2,}) frames" > "$REMOTE_OUT/severe_jank.txt" 2>/dev/null || true
  grep -E " E/[^ ]+\([[:space:]]*(${APP_PIDS})\):" "$REMOTE_OUT/logcat.txt" | grep -vE "StrictMode|OpenGLRenderer|emugl|EGL_emulation|libEGL|GraphicBuffer|gralloc|Goldfish|HWUI|SurfaceSyncGroup" > "$REMOTE_OUT/runtime_errors.txt" 2>/dev/null || true
  RUNTIME_ERR_COUNT="$(wc -l < "$REMOTE_OUT/runtime_errors.txt" | tr -d ' ')"
else
  AOSP_STRICT_IGNORED=0
  STRICT_COUNT=0
  SEVERE_JANK_COUNT=0
  RUNTIME_ERR_COUNT=0
  : > "$REMOTE_OUT/strictmode_full.txt"
  : > "$REMOTE_OUT/strictmode_excerpt.txt"
  : > "$REMOTE_OUT/severe_jank.txt"
  : > "$REMOTE_OUT/runtime_errors.txt"
fi
JANK_LINE="$(grep -E "Janky frames:" "$REMOTE_OUT/gfxinfo.txt" | head -1 | tr -d '\r' || true)"
MEMINFO_FINAL="$REMOTE_OUT/meminfo_post_monkey_settled.txt"
if [[ ! -s "$MEMINFO_FINAL" ]]; then
  MEMINFO_FINAL="$REMOTE_OUT/meminfo_post_monkey.txt"
fi
MEMINFO_EXTRA=""
if [[ -s "$MEMINFO_FINAL" ]]; then
  MEMINFO_EXTRA="$(awk '
    { gsub(/\r/, "") }
    /Java Heap:/ { jh=$3 }
    /Native Heap:/ { nh=$3 }
    /^[[:space:]]*Unknown[[:space:]]+[0-9]+/ { unk=$2 }
    /WebViews:/ { for(i=1;i<=NF;i++) if($i=="WebViews:") wv=$(i+1) }
    /Activities:/ { for(i=1;i<=NF;i++) if($i=="Activities:") act=$(i+1) }
    END {
      out=""
      if(jh!="") out=out sprintf(",\"settledJavaHeapMB\":%.2f", jh/1024)
      if(nh!="") out=out sprintf(",\"settledNativeHeapMB\":%.2f", nh/1024)
      if(unk!="") out=out sprintf(",\"settledUnknownMB\":%.2f", unk/1024)
      if(wv!="") out=out sprintf(",\"settledWebViews\":%d", wv+0)
      if(act!="") out=out sprintf(",\"settledActivities\":%d", act+0)
      print out
    }' "$MEMINFO_FINAL" 2>/dev/null || true)"
fi
MEM_SUMMARY="$(awk -F, -v extra="$MEMINFO_EXTRA" 'NR>1 && $2+0>0 { if(s==""){s=$2} if($2+0>p){p=$2} if($1=="post_monkey"){pm=$2} if($1=="post_monkey_settled"){st=$2} e=$2; n++ } END { printf "{\"samples\":%d,\"startPssMB\":%.2f,\"peakPssMB\":%.2f,\"endPssMB\":%.2f", n+0, s+0, p+0, e+0; if(pm!=""){ printf ",\"postMonkeyPssMB\":%.2f", pm+0 } if(st!=""){ printf ",\"settledPssMB\":%.2f", st+0 } printf "%s}", extra }' "$REMOTE_OUT/memory_samples.csv")"

# Save filtered crash excerpts for quick triage
grep -n -A 18 -E "FATAL EXCEPTION|ANR in ${PKG}|OutOfMemoryError" "$REMOTE_OUT/logcat.txt" > "$REMOTE_OUT/crashes_excerpt.txt" 2>/dev/null || true

# Verify real traffic reached chaos-gateway (proving auto-pair worked and app talked to backend)
TOTAL_REQS="$(python3 -c 'import json; d=json.load(open("'"$REMOTE_OUT/chaos_state.json"'")); print(d.get("stats",{}).get("totalRequests",0))' 2>/dev/null || echo 0)"
echo "[ANDROID-CHAOS] Chaos gateway totalRequests=$TOTAL_REQS"

PASSED=false
if [[ "$FATAL_COUNT" == "0" && "$ANR_COUNT" == "0" && "$MONKEY_EXIT" == "0" && "$TOTAL_REQS" -gt 15 ]]; then
  PASSED=true
fi

cat > "$REMOTE_OUT/android_chaos_report.json" <<JSON
{
  "platform": "android-emulator",
  "avd": "$AVD_NAME",
  "tabletMode": $( [[ "$TABLET_MODE" == "1" ]] && echo true || echo false ),
  "seed": $SEED,
  "monkeyEvents": $MONKEY_EVENTS,
  "monkeyExitCode": $MONKEY_EXIT,
  "chaosTotalRequests": ${TOTAL_REQS:-0},
  "fatalCrashes": ${FATAL_COUNT:-0},
  "anrCount": ${ANR_COUNT:-0},
  "strictModeWarnings": ${STRICT_COUNT:-0},
  "aospFrameworkStrictModeIgnored": ${AOSP_STRICT_IGNORED:-0},
  "severeJankEvents": ${SEVERE_JANK_COUNT:-0},
  "runtimeErrorLines": ${RUNTIME_ERR_COUNT:-0},
  "gfxJankSummary": "$(echo "$JANK_LINE" | sed 's/"/\\"/g')",
  "memory": $MEM_SUMMARY,
  "passed": $PASSED
}
JSON

echo "[ANDROID-CHAOS] Summary:"
cat "$REMOTE_OUT/android_chaos_report.json"
if [[ "$PASSED" != "true" ]]; then
  echo "--- Crash Excerpt ---"
  cat "$REMOTE_OUT/crashes_excerpt.txt" || true
  exit 1
fi
exit 0
EOF
SETTLE_SEC_ENV="${CHAOS_MEMORY_SETTLE_SEC:-30}"
ssh -o BatchMode=yes "$MAC99_HOST" \
  "AVD_NAME='$AVD_NAME' TABLET_MODE='$TABLET_MODE' FORCE_SHUTDOWN_IOS='$FORCE_SHUTDOWN_IOS' SEED='$SEED' MONKEY_EVENTS='$MONKEY_EVENTS' CHAOS_PORT='$CHAOS_PORT' SETTLE_SEC='$SETTLE_SEC_ENV' REMOTE_SRC='$REMOTE_SRC' REMOTE_OUT='$REMOTE_OUT' bash /tmp/mgy_android_remote_run.sh" || REMOTE_EXIT=$?

echo "[ANDROID-CHAOS] Pulling artifacts to $REPORT_DIR ..."
scp -q -r "$MAC99_HOST:$REMOTE_OUT/." "$REPORT_DIR/" 2>/dev/null || true

if [[ "$REMOTE_EXIT" -ne 0 ]] || [[ ! -f "$REPORT_DIR/android_chaos_report.json" ]]; then
  echo "[ANDROID-CHAOS] FAILED (exit=$REMOTE_EXIT). See $REPORT_DIR" >&2
  exit $(( REMOTE_EXIT != 0 ? REMOTE_EXIT : 1 ))
fi
echo "[ANDROID-CHAOS] PASSED. Report saved to $REPORT_DIR/android_chaos_report.json"
