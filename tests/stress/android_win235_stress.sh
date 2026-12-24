#!/usr/bin/env bash
# Multigravity Android Emulator High-Intensity Chaos & Stability Runner (on win235)
# Honors global rules:
#   - Zero local Android Emulator images; runs on win235 Pixel_8_API34 x86_64 AVD (WHPX)
#   - Never syncs local.properties or release .jks signing keys to win235
#   - Pre-flight checks win235 idle status (no Blender, no active emulator/MuMu, GPU < 35%, RAM >= 6GB)
#   - Explicitly isolates D:\Android\sdk\platform-tools\adb.exe from MuMuPlayer's system PATH adb
#   - Detaches background Windows daemons via PowerShell Start-Process so OpenSSH never hangs on exit
#   - Unconditionally kills Android emulator / chaos-gateway and cleans D:\Android\tmp\mgy-stress-* on exit

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
WIN235_HOST="${WIN235_HOST:-win235}"
SEED="${CHAOS_SEED:-42}"
MONKEY_EVENTS="${CHAOS_ANDROID_MONKEY_EVENTS:-600}"
AVD_NAME="${CHAOS_ANDROID_AVD:-Pixel_8_API34}"
CHAOS_PORT="${CHAOS_ANDROID_PORT:-58993}"
REPORT_DIR="${CHAOS_REPORT_DIR:-/tmp/mgy-stress-report/android}"
TABLET_MODE="${CHAOS_ANDROID_TABLET:-0}"
FORCE_RUN="${CHAOS_FORCE_WIN235:-0}"
MAX_GPU_UTIL="${CHAOS_WIN235_MAX_GPU_UTIL:-35}"
MIN_FREE_RAM_GB="${CHAOS_WIN235_MIN_FREE_RAM_GB:-6}"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --seed) SEED="$2"; shift 2 ;;
    --monkey-events) MONKEY_EVENTS="$2"; shift 2 ;;
    --avd) AVD_NAME="$2"; shift 2 ;;
    --port) CHAOS_PORT="$2"; shift 2 ;;
    --tablet) TABLET_MODE=1; shift ;;
    --force|--force-shutdown-ios) FORCE_RUN=1; shift ;;
    --report-dir) REPORT_DIR="$2"; shift 2 ;;
    --host) WIN235_HOST="$2"; shift 2 ;;
    *) echo "Unknown arg: $1" >&2; exit 2 ;;
  esac
done

mkdir -p "$REPORT_DIR"
GIT_BASH='D:\Program Files\Git\bin\bash.exe'
REMOTE_BASE="/d/Android/tmp/mgy-stress"
REMOTE_SRC="${REMOTE_BASE}/src"
REMOTE_OUT="${REMOTE_BASE}/out"
REMOTE_SCRIPT="${REMOTE_BASE}/run.sh"

win_bash() {
  ssh -o BatchMode=yes -o ConnectTimeout=8 "$WIN235_HOST" "\"$GIT_BASH\" -s"
}

cleanup_remote() {
  ssh -o BatchMode=yes -o ConnectTimeout=5 -o ServerAliveInterval=15 -o ServerAliveCountMax=3 "$WIN235_HOST" "\"$GIT_BASH\" -s" <<'CLEAN_EOF' >/dev/null 2>&1 || true
    # Only ask adb to kill an emulator if both an emulator process AND an adb daemon are already running;
    # calling `adb emu kill` when no adb server is running auto-spawns a fork-server inheriting SSH pipes.
    if tasklist.exe 2>/dev/null | grep -qiE "qemu-system-x86_64|emulator\.exe"; then
      if tasklist.exe 2>/dev/null | grep -qi "adb\.exe"; then
        /d/Android/sdk/platform-tools/adb.exe emu kill >/dev/null 2>&1 || true
      fi
    fi
    taskkill.exe //F //IM mgy-chaos-gateway-android.exe >/dev/null 2>&1 || true
    taskkill.exe //F //IM qemu-system-x86_64-headless.exe >/dev/null 2>&1 || true
    taskkill.exe //F //IM qemu-system-x86_64.exe >/dev/null 2>&1 || true
    taskkill.exe //F //IM emulator.exe >/dev/null 2>&1 || true
    # Always stop our official SDK adb server cleanly (never touch MuMuPlayer's adb.exe)
    /d/Android/sdk/platform-tools/adb.exe kill-server >/dev/null 2>&1 || true
    powershell.exe -NoProfile -Command 'Get-CimInstance Win32_Process | Where-Object { $_.Name -eq "adb.exe" -and $_.ExecutablePath -like "D:\Android\sdk\*" } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -EA SilentlyContinue }' >/dev/null 2>&1 || true
    sleep 1
    rm -rf /d/Android/tmp/mgy-stress
CLEAN_EOF
}
trap cleanup_remote EXIT

echo "[ANDROID-WIN235] Probing $WIN235_HOST..."
if ! ssh -o BatchMode=yes -o ConnectTimeout=4 "$WIN235_HOST" 'echo OK' >/dev/null 2>&1; then
  echo "[ANDROID-WIN235] $WIN235_HOST unreachable (offline or asleep)." >&2
  exit 12
fi

if [[ "$FORCE_RUN" != "1" ]]; then
  PROBE_LINE="$(ssh -o BatchMode=yes -o ConnectTimeout=8 "$WIN235_HOST" "powershell -NoProfile -Command \"\$os=Get-CimInstance Win32_OperatingSystem; \$freeGb=[math]::Round(\$os.FreePhysicalMemory/1MB,1); \$blender=@(Get-Process -Name blender -EA SilentlyContinue).Count; \$emu=@(Get-Process -Name qemu-system-x86_64-headless,qemu-system-x86_64,emulator -EA SilentlyContinue).Count; \$mumu=@(Get-Process -Name MuMuPlayer,MuMuNxDevice,MuMuVMMHeadless -EA SilentlyContinue).Count; \$gpu=0; try{\$g=(& nvidia-smi --query-gpu=utilization.gpu --format=csv,noheader,nounits 2>\$null | Select-Object -First 1); if(\$g){\$gpu=[int]\$g.Trim()}}catch{}; \$sdkOk=(Test-Path 'D:\Android\sdk\emulator\emulator.exe') -and (Test-Path 'D:\Android\avd\\${AVD_NAME}.ini'); Write-Output ('OK|'+\$sdkOk+'|'+\$blender+'|'+\$emu+'|'+\$mumu+'|'+\$gpu+'|'+\$freeGb)\"" 2>/dev/null | tr -d '\r' | grep '^OK|' | head -1 || true)"

  if [[ -z "$PROBE_LINE" ]]; then
    echo "[ANDROID-WIN235] Failed to query $WIN235_HOST resource state." >&2
    exit 12
  fi
  IFS='|' read -r _ SDK_OK BLENDER_CNT EMU_CNT MUMU_CNT GPU_UTIL FREE_GB <<< "$PROBE_LINE"
  echo "[ANDROID-WIN235] Resource check: sdkOk=$SDK_OK blender=$BLENDER_CNT emu=$EMU_CNT mumu=$MUMU_CNT gpu=${GPU_UTIL}% freeRAM=${FREE_GB}GB"

  if [[ "$SDK_OK" != "True" ]]; then
    echo "[ANDROID-WIN235] Android SDK or AVD '$AVD_NAME' missing on $WIN235_HOST." >&2
    exit 12
  fi
  if [[ "$BLENDER_CNT" != "0" ]]; then
    echo "[ANDROID-WIN235] $WIN235_HOST is running Blender ($BLENDER_CNT proc); refusing to compete." >&2
    exit 12
  fi
  if [[ "$EMU_CNT" != "0" ]]; then
    echo "[ANDROID-WIN235] $WIN235_HOST already has an active Android Emulator ($EMU_CNT proc)." >&2
    exit 12
  fi
  if [[ "$MUMU_CNT" != "0" ]]; then
    echo "[ANDROID-WIN235] $WIN235_HOST is running MuMuPlayer ($MUMU_CNT proc); refusing to interrupt." >&2
    exit 12
  fi
  if (( GPU_UTIL > MAX_GPU_UTIL )); then
    echo "[ANDROID-WIN235] $WIN235_HOST GPU busy (${GPU_UTIL}% > ${MAX_GPU_UTIL}%); refusing to interrupt active workload." >&2
    exit 12
  fi
  if awk "BEGIN{exit !(${FREE_GB:-0} < ${MIN_FREE_RAM_GB})}"; then
    echo "[ANDROID-WIN235] $WIN235_HOST low free RAM (${FREE_GB}GB < ${MIN_FREE_RAM_GB}GB)." >&2
    exit 12
  fi
fi

echo "[ANDROID-WIN235] Streaming Android + chaos-gateway source to $WIN235_HOST:$REMOTE_SRC ..."
win_bash <<EOF
set -euo pipefail
rm -rf "$REMOTE_BASE"
mkdir -p "$REMOTE_SRC/android" "$REMOTE_OUT"
EOF

# Stream android/ (excluding build artifacts and private signing files) via tar over SSH (no rsync needed on Windows)
COPYFILE_DISABLE=1 tar \
  --no-xattrs \
  --no-mac-metadata \
  --exclude='build' \
  --exclude='.gradle' \
  --exclude='local.properties' \
  --exclude='*.jks' \
  --exclude='*.keystore' \
  --exclude='app/build' \
  --exclude='.idea' \
  --exclude='.cxx' \
  -czf - -C "$REPO_ROOT/android" . \
  | ssh -o BatchMode=yes "$WIN235_HOST" "\"$GIT_BASH\" -c 'tar -xzf - -C $REMOTE_SRC/android'"

# Stream Go chaos-gateway sources (go.mod, go.sum, cmd, web, internal)
COPYFILE_DISABLE=1 tar \
  --no-xattrs \
  --no-mac-metadata \
  --exclude='.git' \
  --exclude='node_modules' \
  --exclude='*.log' \
  -czf - -C "$REPO_ROOT" go.mod go.sum cmd web internal \
  | ssh -o BatchMode=yes "$WIN235_HOST" "\"$GIT_BASH\" -c 'tar -xzf - -C $REMOTE_SRC'"

echo "[ANDROID-WIN235] Running Android Emulator chaos suite on $WIN235_HOST (avd=$AVD_NAME, tablet=$TABLET_MODE, seed=$SEED, monkey=$MONKEY_EVENTS)..."

win_bash <<'REMOTE_UPLOAD_EOF'
cat > /d/Android/tmp/mgy-stress/run.sh <<'INNER_EOF'
#!/usr/bin/env bash
set -euo pipefail

export PYTHONUTF8=1
export JAVA_HOME="D:\\Android\\jdk17"
export ANDROID_HOME="D:\\Android\\sdk"
export ANDROID_SDK_ROOT="D:\\Android\\sdk"
export ANDROID_AVD_HOME="D:\\Android\\avd"
export GOPROXY="http://192.168.50.39:10001,https://goproxy.cn,direct"
# Windows .NET Start-Process env dictionary is case-insensitive: never export both NO_PROXY and no_proxy
unset no_proxy http_proxy https_proxy || true
export NO_PROXY="localhost,127.0.0.1,::1,192.168.50.0/24,192.168.50.39,192.168.50.99,192.168.50.235,*.local"
# Put official SDK platform-tools/emulator/JDK ahead of system PATH (isolating from MuMuPlayer's adb.exe)
export PATH="/d/Android/sdk/platform-tools:/d/Android/sdk/emulator:/d/Android/jdk17/bin:/c/Program Files/Go/bin:/c/Python314:$PATH"

ADB="/d/Android/sdk/platform-tools/adb.exe"
EMU="/d/Android/sdk/emulator/emulator.exe"
GO_BIN="/c/Program Files/Go/bin/go.exe"
PY="/c/Python314/python.exe"
PKG="com.antigravity.mobile"

REMOTE_BASE="/d/Android/tmp/mgy-stress"
REMOTE_SRC="${REMOTE_BASE}/src"
REMOTE_OUT="${REMOTE_BASE}/out"
WIN_OUT='D:\Android\tmp\mgy-stress\out'
WIN_GW='D:\Android\tmp\mgy-stress\mgy-chaos-gateway-android.exe'
mkdir -p "$REMOTE_OUT"

stop_sdk_adb() {
  "$ADB" kill-server >/dev/null 2>&1 || true
  powershell.exe -NoProfile -Command 'Get-CimInstance Win32_Process | Where-Object { $_.Name -eq "adb.exe" -and $_.ExecutablePath -like "D:\Android\sdk\*" } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -EA SilentlyContinue }' >/dev/null 2>&1 || true
}

cleanup_inner() {
  if [[ -n "${LOGCAT_PID:-}" ]]; then
    taskkill.exe //F //PID "$LOGCAT_PID" >/dev/null 2>&1 || true
  fi
  if tasklist.exe 2>/dev/null | grep -qiE "qemu-system-x86_64|emulator\.exe"; then
    if tasklist.exe 2>/dev/null | grep -qi "adb\.exe"; then
      "$ADB" emu kill >/dev/null 2>&1 || true
    fi
  fi
  taskkill.exe //F //IM mgy-chaos-gateway-android.exe >/dev/null 2>&1 || true
  taskkill.exe //F //IM qemu-system-x86_64-headless.exe >/dev/null 2>&1 || true
  taskkill.exe //F //IM qemu-system-x86_64.exe >/dev/null 2>&1 || true
  taskkill.exe //F //IM emulator.exe >/dev/null 2>&1 || true
  stop_sdk_adb
}
trap cleanup_inner EXIT

# Clean stale stress processes without spawning an adb daemon inheriting SSH FDs
taskkill.exe //F //IM mgy-chaos-gateway-android.exe >/dev/null 2>&1 || true
taskkill.exe //F //IM qemu-system-x86_64-headless.exe >/dev/null 2>&1 || true
taskkill.exe //F //IM qemu-system-x86_64.exe >/dev/null 2>&1 || true
taskkill.exe //F //IM emulator.exe >/dev/null 2>&1 || true

# Build chaos-gateway binary natively for Windows BEFORE starting adb/emulator
echo "[ANDROID-WIN235] Building chaos-gateway..."
(cd "$REMOTE_SRC" && "$GO_BIN" build -o "${REMOTE_BASE}/mgy-chaos-gateway-android.exe" ./cmd/chaos-gateway)

# Start chaos-gateway detached via PowerShell Start-Process (zero inherited SSH FDs)
powershell.exe -NoProfile -Command "Start-Process -FilePath '$WIN_GW' -ArgumentList '-host','127.0.0.1','-port','$CHAOS_PORT','-scenario','baseline','-seed','$SEED' -RedirectStandardOutput '$WIN_OUT\chaos_gateway.out.log' -RedirectStandardError '$WIN_OUT\chaos_gateway.err.log' -WindowStyle Hidden" >/dev/null 2>&1 </dev/null

for _ in $(seq 1 30); do
  if curl -fsS "http://127.0.0.1:${CHAOS_PORT}/healthz" >/dev/null 2>&1; then break; fi
  sleep 0.2
done
curl -fsS "http://127.0.0.1:${CHAOS_PORT}/healthz" >/dev/null

# Build Direct Debug APK on win235 (no release keystore ever leaves local Mac)
echo "[ANDROID-WIN235] Building assembleDirectDebug APK..."
(
  cd "$REMOTE_SRC/android"
  cmd.exe //c "gradlew.bat assembleDirectDebug --no-daemon" >"$REMOTE_OUT/gradle_build.log" 2>&1
) || {
  tail -n 60 "$REMOTE_OUT/gradle_build.log" >&2
  exit 11
}
APK_PATH="$REMOTE_SRC/android/app/build/outputs/apk/direct/debug/app-direct-debug.apk"
if [[ ! -f "$APK_PATH" ]]; then
  echo "[ANDROID-WIN235] APK not found at $APK_PATH" >&2
  exit 11
fi

# Start official adb server completely detached AFTER builds succeed.
# Poll TCP 127.0.0.1:5037 via Python socket instead of `adb get-state`/`adb devices` so no direct
# child `adb` can race Start-Process and auto-fork a daemon inheriting OpenSSH stdout/stderr FDs.
stop_sdk_adb
powershell.exe -NoProfile -Command "Start-Process -FilePath 'D:\Android\sdk\platform-tools\adb.exe' -ArgumentList 'start-server' -WindowStyle Hidden" >/dev/null 2>&1 </dev/null || true
ADB_READY=0
for _ in $(seq 1 20); do
  if "$PY" -c "import socket; s=socket.create_connection(('127.0.0.1', 5037), 0.5); s.close()" >/dev/null 2>&1; then
    ADB_READY=1
    break
  fi
  sleep 0.5
done
if [[ "$ADB_READY" != "1" ]]; then
  echo "[ANDROID-WIN235] Warning: detached adb server did not open 127.0.0.1:5037 within 10s" >&2
fi

# Boot headless Android Emulator detached (auto selects RTX 2080 Ti or Lavapipe/SwiftShader in Session 0)
GPU_SELECTED=""
boot_emu() {
  local gpu_mode="$1"
  local t0
  t0="$(date +%s)"
  echo "[ANDROID-WIN235] Booting $AVD_NAME (gpu=$gpu_mode)..."
  powershell.exe -NoProfile -Command "\$env:ANDROID_HOME='D:\Android\sdk'; \$env:ANDROID_SDK_ROOT='D:\Android\sdk'; \$env:ANDROID_AVD_HOME='D:\Android\avd'; Start-Process -FilePath 'D:\Android\sdk\emulator\emulator.exe' -ArgumentList '-avd','$AVD_NAME','-no-window','-no-audio','-no-boot-anim','-no-snapshot-save','-gpu','$gpu_mode' -RedirectStandardOutput '$WIN_OUT\emu_${gpu_mode}.out.log' -RedirectStandardError '$WIN_OUT\emu_${gpu_mode}.err.log' -WindowStyle Hidden" >/dev/null 2>&1 </dev/null
  local appeared=0
  for _ in $(seq 1 60); do
    if "$ADB" devices 2>/dev/null | grep -qE "emulator-[0-9]+[[:space:]]+device"; then
      appeared=1
      break
    fi
    sleep 1
  done
  if [[ "$appeared" != "1" ]]; then
    echo "[ANDROID-WIN235] Emulator did not appear in adb devices (gpu=$gpu_mode)" >&2
    tail -n 25 "$REMOTE_OUT/emu_${gpu_mode}.err.log" "$REMOTE_OUT/emu_${gpu_mode}.out.log" >&2 2>/dev/null || true
    return 1
  fi
  for _ in $(seq 1 90); do
    if [[ "$("$ADB" shell getprop sys.boot_completed 2>/dev/null | tr -d '\r\n')" == "1" ]]; then
      local t1
      t1="$(date +%s)"
      GPU_SELECTED="$gpu_mode"
      echo "[ANDROID-WIN235] Emulator boot_completed=1 in $((t1 - t0))s (gpu=$gpu_mode)"
      return 0
    fi
    sleep 1
  done
  echo "[ANDROID-WIN235] Timed out waiting for sys.boot_completed=1" >&2
  return 1
}

GPU_PREF="${CHAOS_WIN235_GPU_MODE:-swiftshader_indirect}"
if ! boot_emu "$GPU_PREF"; then
  "$ADB" emu kill >/dev/null 2>&1 || true
  taskkill.exe //F //IM qemu-system-x86_64-headless.exe >/dev/null 2>&1 || true
  taskkill.exe //F //IM qemu-system-x86_64.exe >/dev/null 2>&1 || true
  sleep 2
  boot_emu auto
fi

# Resolve exact emulator serial in case any other adb device exists
EMU_SERIAL="$("$ADB" devices 2>/dev/null | awk '/^emulator-[0-9]+[[:space:]]+device/ {print $1; exit}' | tr -d '\r\n')"
if [[ -z "$EMU_SERIAL" ]]; then
  echo "[ANDROID-WIN235] Failed to resolve emulator serial." >&2
  exit 1
fi
adbe() {
  MSYS_NO_PATHCONV=1 "$ADB" -s "$EMU_SERIAL" "$@"
}

# Wait briefly for PackageManager readiness before APK install
for _ in $(seq 1 15); do
  if [[ "$(adbe shell pm path android 2>/dev/null | tr -d '\r\n' || true)" == package:* ]]; then
    break
  fi
  sleep 1
done

# Reverse loopback port so Android connects cleanly to 127.0.0.1:$CHAOS_PORT
adbe reverse "tcp:${CHAOS_PORT}" "tcp:${CHAOS_PORT}"

# Install APK (fallback uninstall on signature mismatch)
WIN_APK='D:\Android\tmp\mgy-stress\src\android\app\build\outputs\apk\direct\debug\app-direct-debug.apk'
if ! adbe install -r "$WIN_APK" >/dev/null 2>&1; then
  adbe uninstall "$PKG" >/dev/null 2>&1 || true
  adbe install -r "$WIN_APK" >/dev/null
fi
adbe shell pm grant "$PKG" android.permission.POST_NOTIFICATIONS >/dev/null 2>&1 || true
adbe shell pm grant "$PKG" android.permission.RECORD_AUDIO >/dev/null 2>&1 || true
adbe shell settings put global window_animation_scale 0.0 || true
adbe shell settings put global transition_animation_scale 0.0 || true
adbe shell settings put global animator_duration_scale 0.0 || true
adbe shell settings put system accelerometer_rotation 0 || true
adbe shell settings put system user_rotation 0 || true
adbe shell svc wifi enable >/dev/null 2>&1 || true
if [[ "$TABLET_MODE" == "1" ]]; then
  echo "[ANDROID-WIN235] Applying simulated tablet/foldable split-layout display (1800x2400 @ 320dpi)..."
  adbe shell wm size 1800x2400 || true
  adbe shell wm density 320 || true
  # In split-layout (1800x2400 @ 320dpi), the conversation list occupies the left pane (~0..640px)
  # and the active chat detail occupies the right pane (~640..1800px).
  LIST_TAP_X=360
  DETAIL_X=1250
  COMPOSER_X=1250
  sleep 1
else
  adbe shell wm size reset || true
  adbe shell wm density reset || true
  LIST_TAP_X=540
  DETAIL_X=540
  COMPOSER_X=540
fi

# Wait AFTER APK install for delayed cold-boot / PACKAGE_ADDED I/O bursts
# (WatchlistLoggingHandler APK hashing, GMS indexing, installd/dexopt on cold WoL boot).
# Require 2 consecutive quiet samples (low PSI I/O + 1m loadavg) so Phase 1 never starts mid-storm.
wait_post_boot_settle() {
  local t0 now elapsed io_line some10 full10 load1 quiet_streak=0 settled=0
  t0="$(date +%s)"
  sleep 10
  for _ in $(seq 1 25); do
    io_line="$(adbe shell cat /proc/pressure/io 2>/dev/null | tr -d '\r' || true)"
    some10="$(printf '%s\n' "$io_line" | awk '/^some / {for(i=1;i<=NF;i++) if($i~/^avg10=/) {sub("avg10=","",$i); print $i; exit}}')"
    full10="$(printf '%s\n' "$io_line" | awk '/^full / {for(i=1;i<=NF;i++) if($i~/^avg10=/) {sub("avg10=","",$i); print $i; exit}}')"
    load1="$(adbe shell cat /proc/loadavg 2>/dev/null | awk '{print $1}' | tr -d '\r\n' || true)"
    some10="${some10:-0}"
    full10="${full10:-0}"
    load1="${load1:-0}"
    if awk "BEGIN{exit !($full10 < 15.0 && $some10 < 35.0 && $load1 < 6.0)}"; then
      quiet_streak=$((quiet_streak + 1))
      if (( quiet_streak >= 2 )); then
        now="$(date +%s)"
        elapsed=$((now - t0))
        echo "[ANDROID-WIN235] Post-install I/O settled in ${elapsed}s (io_some10=${some10}%, io_full10=${full10}%, load1=${load1})"
        settled=1
        break
      fi
    else
      quiet_streak=0
    fi
    sleep 3
  done
  if [[ "$settled" != "1" ]]; then
    now="$(date +%s)"
    echo "[ANDROID-WIN235] Post-install settle cap reached after $((now - t0))s (io_some10=${some10:-?}%, io_full10=${full10:-?}%, load1=${load1:-?}), proceeding..."
  fi
}
wait_post_boot_settle

# Start continuous logcat capture (write PID to file instead of $() pipe so child adb never blocks command substitution)
adbe logcat -c
rm -f "$REMOTE_OUT/logcat.pid"
powershell.exe -NoProfile -Command "\$p = Start-Process -FilePath 'D:\Android\sdk\platform-tools\adb.exe' -ArgumentList '-s','$EMU_SERIAL','logcat','-v','time' -RedirectStandardOutput '$WIN_OUT\logcat.txt' -RedirectStandardError '$WIN_OUT\logcat.err.txt' -WindowStyle Hidden -PassThru; Set-Content -Path '$WIN_OUT\logcat.pid' -Value \$p.Id -NoNewline" >/dev/null 2>&1 </dev/null
LOGCAT_PID="$(cat "$REMOTE_OUT/logcat.pid" 2>/dev/null | tr -d '\r\n' || true)"

pull_screencap() {
  local out_file="$1"
  local win_dest="$2"
  adbe shell screencap -p /sdcard/mgy_stress_shot.png >/dev/null 2>&1 || return 0
  adbe pull /sdcard/mgy_stress_shot.png "$win_dest" >/dev/null 2>&1 || true
  adbe shell rm -f /sdcard/mgy_stress_shot.png >/dev/null 2>&1 || true
}

sample_mem() {
  local tag="$1"
  local dump_file="${2:-}"
  local raw
  raw="$(adbe shell dumpsys meminfo "$PKG" 2>/dev/null || true)"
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
  pid="$(adbe shell pidof "$PKG" 2>/dev/null | tr -d '\r\n' || true)"
  if [[ -z "$pid" ]]; then
    echo "[ANDROID-WIN235] PROCESS DIED during phase: $phase" >&2
    pull_screencap "$REMOTE_OUT/crash_${phase}.png" "${WIN_OUT}\\crash_${phase}.png"
    return 1
  fi
  return 0
}

chaos_post() {
  curl -fsS -X POST "http://127.0.0.1:${CHAOS_PORT}$1" -H "Content-Type: application/json" -d "${2:-{}}" >/dev/null
}

echo "phase,pss_mb" > "$REMOTE_OUT/memory_samples.csv"
adbe shell dumpsys gfxinfo "$PKG" reset >/dev/null 2>&1 || true

# ---- Phase 1: Auto-Pair + Baseline + Rapid Back Key ----
echo "[ANDROID-WIN235] Phase 1: baseline auto-pair & rapid back-key stress..."
chaos_post "/_chaos/reset"
adbe shell am force-stop "$PKG"
adbe shell am start -W -n "$PKG/.MainActivity" \
  --ez chaos_strict_mode true \
  --ez chaos_reset true \
  --es chaos_pair_url "http://127.0.0.1:${CHAOS_PORT}" \
  --es chaos_pair_code "CHAOS-000000" >/dev/null
sleep 4
sample_mem "baseline_paired"
assert_alive "phase1_baseline"

adbe shell input tap "$LIST_TAP_X" 520
sleep 1.5
adbe shell input swipe "$DETAIL_X" 1600 "$DETAIL_X" 500 180
adbe shell input swipe "$DETAIL_X" 500 "$DETAIL_X" 1600 180
adbe shell input keyevent 4
sleep 0.4
adbe shell input tap "$LIST_TAP_X" 520
sleep 0.6
adbe shell input keyevent 4
adbe shell input keyevent 4
sleep 0.8
adbe shell am start -W -n "$PKG/.MainActivity" >/dev/null
sleep 1
assert_alive "phase1_back_stress"

# ---- Phase 2: Empty State ----
echo "[ANDROID-WIN235] Phase 2: empty_state resilience..."
chaos_post "/_chaos/scenario" "{\"scenario\":\"empty_state\",\"seed\":$SEED}"
adbe shell input swipe "$LIST_TAP_X" 450 "$LIST_TAP_X" 1500 250
sleep 1.5
assert_alive "phase2_empty"
sample_mem "empty_state"

# ---- Phase 3: Giant Scale (260 Chats + 110KB Torture Markdown/KaTeX) ----
echo "[ANDROID-WIN235] Phase 3: giant_scale (260 chats + 110KB torture payload)..."
chaos_post "/_chaos/scenario" "{\"scenario\":\"giant_scale\",\"seed\":$SEED}"
adbe shell input swipe "$LIST_TAP_X" 450 "$LIST_TAP_X" 1500 250
sleep 2.5
for _ in 1 2 3 4; do
  adbe shell input swipe "$LIST_TAP_X" 1800 "$LIST_TAP_X" 400 120
done
for _ in 1 2 3 4; do
  adbe shell input swipe "$LIST_TAP_X" 400 "$LIST_TAP_X" 1800 120
done
adbe shell input tap "$LIST_TAP_X" 520
sleep 2.5
for _ in 1 2 3 4 5; do
  adbe shell input swipe "$DETAIL_X" 600 "$DETAIL_X" 1800 120
  adbe shell input swipe "$DETAIL_X" 1800 "$DETAIL_X" 600 120
done
sample_mem "giant_scale"
assert_alive "phase3_giant_scale"
adbe shell input keyevent 4
sleep 1

# ---- Phase 4: Stream Storm + Mid-Stream Switches + Network Chaos + Wi-Fi Oscillation ----
echo "[ANDROID-WIN235] Phase 4: stream_storm + concurrent switch/draft + network_chaos + Wi-Fi oscillation..."
chaos_post "/_chaos/scenario" "{\"scenario\":\"stream_storm\",\"seed\":$SEED}"
adbe shell input swipe "$LIST_TAP_X" 450 "$LIST_TAP_X" 1500 250
sleep 1.5
for row_y in 520 760 1000; do
  adbe shell input tap "$LIST_TAP_X" "$row_y"
  sleep 1.2
  adbe shell input tap "$COMPOSER_X" 2220
  sleep 0.3
  adbe shell input text "raceprobe" >/dev/null 2>&1 || true
  sleep 0.4
  if [[ "$row_y" != "1000" && "$TABLET_MODE" != "1" ]]; then
    adbe shell input keyevent 4
    sleep 0.4
    adbe shell input keyevent 4
    sleep 0.5
  fi
done
sleep 1.5
chaos_post "/_chaos/scenario" "{\"scenario\":\"network_chaos\",\"seed\":$SEED}"
chaos_post "/_chaos/trigger" '{"action":"drop_all_ws"}'
chaos_post "/_chaos/trigger" '{"action":"broadcast_draft_conflict","cascadeId":"chaos-conv-1"}'
chaos_post "/_chaos/trigger" '{"action":"broadcast_account_switch"}'
adbe shell svc wifi disable >/dev/null 2>&1 || true
sleep 1.5
adbe shell svc wifi enable >/dev/null 2>&1 || true
sleep 2.0
sample_mem "network_chaos"
assert_alive "phase4_network_chaos"

# ---- Phase 5: OS Boundary Torture ----
echo "[ANDROID-WIN235] Phase 5: OS boundaries (rotation, theme, font 1.85x, trim-memory, kill & restore)..."
adbe shell settings put system user_rotation 1 || true
sleep 1.0
adbe shell input swipe 540 800 540 300 180 || true
adbe shell settings put system user_rotation 0 || true
sleep 1.0
adbe shell cmd uimode night yes >/dev/null 2>&1 || true
sleep 0.7
adbe shell cmd uimode night no >/dev/null 2>&1 || true
sleep 0.7
adbe shell cmd uimode night yes >/dev/null 2>&1 || true
adbe shell settings put system font_scale 1.85 || true
sleep 1.2
adbe shell am send-trim-memory "$PKG" RUNNING_CRITICAL >/dev/null 2>&1 || true
sleep 1.0
adbe shell settings put system font_scale 1.0 || true
assert_alive "phase5_os_boundaries"

adbe shell input keyevent 3
sleep 0.8
adbe shell am kill "$PKG" >/dev/null 2>&1 || true
sleep 0.8
adbe shell am start -W -n "$PKG/.MainActivity" --ez chaos_strict_mode true >/dev/null
sleep 2.5
sample_mem "post_kill_restore"
assert_alive "phase5_cold_restore"

# ---- Phase 6: Deterministic Seeded Monkey Fuzzing ----
echo "[ANDROID-WIN235] Phase 6: seeded monkey ($MONKEY_EVENTS events, seed=$SEED)..."
chaos_post "/_chaos/scenario" "{\"scenario\":\"search_torture\",\"seed\":$SEED}"
adbe shell input swipe "$LIST_TAP_X" 450 "$LIST_TAP_X" 1500 250
sleep 1.5
# Keep the system status bar hidden/collapsed during Monkey so random top-edge drags never open
# Quick Settings and toggle Airplane Mode.
adbe shell settings put global policy_control 'immersive.status=*' >/dev/null 2>&1 || true
adbe shell cmd statusbar collapse >/dev/null 2>&1 || true
MONKEY_EXIT=0
adbe shell monkey -p "$PKG" -s "$SEED" --throttle 55 \
  --pct-syskeys 0 --pct-appswitch 5 --pct-touch 48 --pct-motion 30 --pct-nav 10 --pct-majornav 7 \
  "$MONKEY_EVENTS" > "$REMOTE_OUT/monkey.log" 2>&1 || MONKEY_EXIT=$?

adbe shell cmd statusbar collapse >/dev/null 2>&1 || true
adbe shell settings put global policy_control null >/dev/null 2>&1 || true
adbe shell cmd connectivity airplane-mode disable >/dev/null 2>&1 || true
adbe shell settings put global airplane_mode_on 0 >/dev/null 2>&1 || true
adbe shell svc wifi enable >/dev/null 2>&1 || true
sleep 1.5
adbe shell am start -W -n "$PKG/.MainActivity" >/dev/null 2>&1 || true
sleep 1.5
sample_mem "post_monkey" "$REMOTE_OUT/meminfo_post_monkey.txt"
pull_screencap "$REMOTE_OUT/final_screen.png" "${WIN_OUT}\\final_screen.png"
adbe shell dumpsys gfxinfo "$PKG" > "$REMOTE_OUT/gfxinfo.txt" 2>/dev/null || true
curl -fsS "http://127.0.0.1:${CHAOS_PORT}/_chaos/state" > "$REMOTE_OUT/chaos_state.json" 2>/dev/null || echo '{}' > "$REMOTE_OUT/chaos_state.json"
if [[ "${SETTLE_SEC:-30}" -gt 0 ]]; then
  echo "[ANDROID-WIN235] Cooling down ${SETTLE_SEC:-30}s (>25s idle WebView reclaim window) before settled memory sample..."
  sleep "${SETTLE_SEC:-30}"
  assert_alive "phase6_settled"
  sample_mem "post_monkey_settled" "$REMOTE_OUT/meminfo_post_monkey_settled.txt"
fi

if [[ -n "${LOGCAT_PID:-}" ]]; then
  taskkill.exe //F //PID "$LOGCAT_PID" >/dev/null 2>&1 || true
fi
sleep 0.5

# ---- Oracles: Parse logcat, gfxinfo, memory ----
FATAL_COUNT="$(grep -cE "FATAL EXCEPTION|AndroidRuntime: FATAL|OutOfMemoryError" "$REMOTE_OUT/logcat.txt" 2>/dev/null || true)"
# Count unique ANR events via ActivityManager's canonical "ANR in <pkg>" header to avoid inflating 1 ANR into 4 via SystemUI dialog lines
ANR_IN_COUNT="$(grep -cE "ANR in ${PKG}([[:space:]]|$|\()" "$REMOTE_OUT/logcat.txt" 2>/dev/null || true)"
if [[ "${ANR_IN_COUNT:-0}" -gt 0 ]]; then
  ANR_COUNT="$ANR_IN_COUNT"
else
  ANR_COUNT="$(grep -cE "Application Not Responding.*${PKG}" "$REMOTE_OUT/logcat.txt" 2>/dev/null || true)"
fi
if [[ "${ANR_COUNT:-0}" -gt 0 ]]; then
  {
    echo "=== dumpsys dropbox --print data_app_anr (latest entry head — offending app main thread) ==="
    adbe shell dumpsys dropbox --print data_app_anr 2>/dev/null \
      | "$PY" -c 'import sys; txt=sys.stdin.read(); parts=txt.split("========================================"); latest=parts[-1] if parts else txt; print("\n".join(latest.splitlines()[:280]))' 2>/dev/null || true
    echo "=== /data/anr latest trace ==="
    LATEST_ANR="$(adbe shell "ls -t /data/anr 2>/dev/null | head -n 1" | tr -d '\r\n' || true)"
    if [[ -n "$LATEST_ANR" ]]; then
      echo "file: /data/anr/$LATEST_ANR"
      adbe shell "head -n 220 '/data/anr/$LATEST_ANR'" 2>/dev/null || true
    fi
  } > "$REMOTE_OUT/anr_traces.txt" 2>/dev/null || true
fi
APP_PIDS="$(grep -oE "Start proc [0-9]+:${PKG}" "$REMOTE_OUT/logcat.txt" | awk '{split($3,a,":"); print a[1]}' | sort -u | tr '\n' '|' | sed 's/|$//')"
if [[ -n "$APP_PIDS" ]]; then
  grep -E "StrictMode\([[:space:]]*(${APP_PIDS})\):" "$REMOTE_OUT/logcat.txt" > "$REMOTE_OUT/strictmode_full.txt" 2>/dev/null || true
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
grep -n -A 18 -E "FATAL EXCEPTION|ANR in ${PKG}|OutOfMemoryError" "$REMOTE_OUT/logcat.txt" > "$REMOTE_OUT/crashes_excerpt.txt" 2>/dev/null || true

TOTAL_REQS="$("$PY" -c 'import json; d=json.load(open(r"D:\Android\tmp\mgy-stress\out\chaos_state.json")); print(d.get("stats",{}).get("totalRequests",0))' 2>/dev/null || echo 0)"
echo "[ANDROID-WIN235] Chaos gateway totalRequests=$TOTAL_REQS"

PASSED=false
if [[ "$FATAL_COUNT" == "0" && "$ANR_COUNT" == "0" && "$MONKEY_EXIT" == "0" && "$TOTAL_REQS" -gt 15 ]]; then
  PASSED=true
fi

cat > "$REMOTE_OUT/android_chaos_report.json" <<JSON
{
  "platform": "android-emulator",
  "host": "win235",
  "abi": "x86_64",
  "gpuMode": "$GPU_SELECTED",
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

echo "[ANDROID-WIN235] Summary:"
cat "$REMOTE_OUT/android_chaos_report.json"
if [[ "$PASSED" != "true" ]]; then
  echo "--- Crash Excerpt ---"
  cat "$REMOTE_OUT/crashes_excerpt.txt" || true
  exit 1
fi
exit 0
INNER_EOF
chmod +x /d/Android/tmp/mgy-stress/run.sh
REMOTE_UPLOAD_EOF

REMOTE_EXIT=0
GPU_MODE_ENV="${CHAOS_WIN235_GPU_MODE:-swiftshader_indirect}"
SETTLE_SEC_ENV="${CHAOS_MEMORY_SETTLE_SEC:-30}"
ssh -o BatchMode=yes -o ServerAliveInterval=30 -o ServerAliveCountMax=6 "$WIN235_HOST" "\"$GIT_BASH\" -c 'AVD_NAME=\"$AVD_NAME\" TABLET_MODE=\"$TABLET_MODE\" SEED=\"$SEED\" MONKEY_EVENTS=\"$MONKEY_EVENTS\" CHAOS_PORT=\"$CHAOS_PORT\" CHAOS_WIN235_GPU_MODE=\"$GPU_MODE_ENV\" SETTLE_SEC=\"$SETTLE_SEC_ENV\" /d/Android/tmp/mgy-stress/run.sh'" || REMOTE_EXIT=$?

echo "[ANDROID-WIN235] Pulling artifacts to $REPORT_DIR ..."
ssh -o BatchMode=yes "$WIN235_HOST" "\"$GIT_BASH\" -c 'if [ -d $REMOTE_OUT ]; then tar -czf - -C $REMOTE_OUT .; fi'" \
  | tar -xzf - -C "$REPORT_DIR" 2>/dev/null || true

if [[ "$REMOTE_EXIT" -ne 0 ]] || [[ ! -f "$REPORT_DIR/android_chaos_report.json" ]]; then
  echo "[ANDROID-WIN235] FAILED (exit=$REMOTE_EXIT). See $REPORT_DIR" >&2
  exit $(( REMOTE_EXIT != 0 ? REMOTE_EXIT : 1 ))
fi
echo "[ANDROID-WIN235] PASSED. Report saved to $REPORT_DIR/android_chaos_report.json"
