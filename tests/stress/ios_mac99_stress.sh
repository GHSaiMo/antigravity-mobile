#!/usr/bin/env bash
# Multigravity iOS Simulator High-Intensity Chaos & Stability Runner (on mac99)
# Honors global rules:
#   - Zero local iOS Simulator runtimes; all simulator builds/runs happen on mac99 /tmp
#   - Strictly staggered against Android Emulator (kills any running Android emulator first)
#   - Unconditionally shuts down simulators and cleans /tmp on mac99 on exit

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
MAC99_HOST="${MAC99_HOST:-mac99}"
SEED="${CHAOS_SEED:-42}"
MONKEY_STEPS="${CHAOS_MONKEY_STEPS:-50}"
ENABLE_TSAN="${CHAOS_IOS_TSAN:-0}"
SIM_DEVICE_NAME="${CHAOS_IOS_DEVICE:-iPhone 18 Pro}"
CHAOS_PORT="${CHAOS_IOS_PORT:-58992}"
REPORT_DIR="${CHAOS_REPORT_DIR:-/tmp/mgy-stress-report/ios}"
MIN_FREE_GB="${MGY_IOS_MIN_FREE_GB:-10}"
ONLY_TESTING="${CHAOS_IOS_ONLY_TESTING:-}"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --seed) SEED="$2"; shift 2 ;;
    --monkey-steps) MONKEY_STEPS="$2"; shift 2 ;;
    --tsan) ENABLE_TSAN=1; shift ;;
    --device) SIM_DEVICE_NAME="$2"; shift 2 ;;
    --port) CHAOS_PORT="$2"; shift 2 ;;
    --report-dir) REPORT_DIR="$2"; shift 2 ;;
    --only-testing) ONLY_TESTING="$2"; shift 2 ;;
    *) echo "Unknown arg: $1" >&2; exit 2 ;;
  esac
done

mkdir -p "$REPORT_DIR"
REMOTE_SRC="/tmp/mgy-ios-stress-src"
REMOTE_OUT="/tmp/mgy-ios-stress-out"

CLEANUP_DONE=0
cleanup_remote() {
  if [[ "$CLEANUP_DONE" == "1" ]]; then
    return 0
  fi
  CLEANUP_DONE=1
  if [[ ! -f "$REPORT_DIR/ios_chaos_report.json" ]]; then
    ssh -o BatchMode=yes -o ConnectTimeout=5 "$MAC99_HOST" "xcrun simctl io booted screenshot '$REMOTE_OUT/final_screen.png' >/dev/null 2>&1 || true; tail -n 300 '$REMOTE_OUT/sim_app.log' > '$REMOTE_OUT/sim_app.tail.log' 2>/dev/null || true" >/dev/null 2>&1 || true
    for rf in uitest.log autopair.log monkey_trace.log tsan_reports.txt chaos_gateway.log memory_samples.csv final_screen.png sim_app.tail.log; do
      scp -q -o BatchMode=yes -o ConnectTimeout=5 "$MAC99_HOST:$REMOTE_OUT/$rf" "$REPORT_DIR/$rf" 2>/dev/null || true
    done
    if [[ ! -s "$REPORT_DIR/autopair.log" ]]; then
      scp -q -o BatchMode=yes -o ConnectTimeout=5 "$MAC99_HOST:/tmp/mgy-ios-autopair.log" "$REPORT_DIR/autopair.log" 2>/dev/null || true
    fi
    if [[ ! -s "$REPORT_DIR/tsan_reports.txt" ]]; then
      ssh -o BatchMode=yes -o ConnectTimeout=6 "$MAC99_HOST" '
        if [[ -d /tmp/mgy-ios-tsan ]]; then
          for tf in /tmp/mgy-ios-tsan/tsan*; do
            if [[ -f "$tf" ]]; then
              echo "===== $(basename "$tf") ====="
              cat "$tf"
            fi
          done
        fi
      ' > "$REPORT_DIR/tsan_reports.txt" 2>/dev/null || true
    fi
  fi
  ssh -o BatchMode=yes -o ConnectTimeout=8 "$MAC99_HOST" 'bash -s' <<'CLEANEOF' >/dev/null 2>&1 || true
    pkill -f '[/]tmp/mgy_ios_remote_run.sh' >/dev/null 2>&1 || true
    pkill -f '[/]tmp/mgy-chaos-gateway-ios' >/dev/null 2>&1 || true
    pkill -f '[/]tmp/mgy-ios-stress-dd' >/dev/null 2>&1 || true
    pkill -f '[/]tmp/mgy-ios-uitest-dd' >/dev/null 2>&1 || true
    pkill -f 'simctl [d]iagnose.*mgy-ios-uitest-dd' >/dev/null 2>&1 || true
    pkill -f 'log [s]tream .*process == "Multigravity"' >/dev/null 2>&1 || true
    sleep 1
    pkill -9 -f '[/]tmp/mgy-ios-stress-dd' >/dev/null 2>&1 || true
    pkill -9 -f '[/]tmp/mgy-ios-uitest-dd' >/dev/null 2>&1 || true
    pkill -9 -f 'simctl [d]iagnose.*mgy-ios-uitest-dd' >/dev/null 2>&1 || true
    xcrun simctl shutdown all >/dev/null 2>&1 || true
    rm -rf /tmp/mgy-ios-stress-src /tmp/mgy-ios-stress-dd /tmp/mgy-ios-uitest-dd /tmp/mgy-ios-stress-out /tmp/mgy-chaos-gateway-ios /tmp/mgy-ios-monkey-trace.log /tmp/mgy_ios_remote_run.sh /tmp/mgy-ios-tsan /tmp/mgy-ios-autopair.log
CLEANEOF
}
trap cleanup_remote EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

echo "[IOS-CHAOS] Probing $MAC99_HOST..."
ssh -o BatchMode=yes -o ConnectTimeout=5 "$MAC99_HOST" 'echo OK' >/dev/null
AVAIL_GB="$(ssh -o BatchMode=yes -o ConnectTimeout=5 "$MAC99_HOST" "df -Pk /System/Volumes/Data /tmp 2>/dev/null | awk 'NR==2 {printf \"%.1f\", \$4/1048576}'" 2>/dev/null || echo "")"
if [[ -n "$AVAIL_GB" ]] && awk "BEGIN{exit !(${AVAIL_GB} < ${MIN_FREE_GB})}"; then
  echo "[IOS-CHAOS] ERROR: $MAC99_HOST free disk space too low (${AVAIL_GB} GiB < ${MIN_FREE_GB} GiB required). Clean old Simulator runtimes/devices first." >&2
  exit 13
fi

echo "[IOS-CHAOS] Syncing source to $MAC99_HOST:$REMOTE_SRC ..."
rsync -az --delete \
  --exclude '.git' \
  --exclude 'DerivedData' \
  --exclude 'build' \
  --exclude 'node_modules' \
  --exclude 'private-docs' \
  --exclude 'android' \
  --exclude 'images' \
  --exclude 'dist' \
  --exclude 'bin' \
  --exclude 'logs' \
  "$REPO_ROOT/" "$MAC99_HOST:$REMOTE_SRC/"

echo "[IOS-CHAOS] Running iOS Simulator chaos suite on $MAC99_HOST (device='$SIM_DEVICE_NAME', seed=$SEED, steps=$MONKEY_STEPS, tsan=$ENABLE_TSAN)..."

REMOTE_EXIT=0
ssh -o BatchMode=yes "$MAC99_HOST" "cat > /tmp/mgy_ios_remote_run.sh" <<'EOF'
set -euo pipefail
source ~/.zshenv 2>/dev/null || true
export PATH="/opt/homebrew/bin:/usr/local/bin:$PATH"
export GOPROXY="http://192.168.50.39:10001,https://goproxy.cn,direct"
export NO_PROXY="localhost,127.0.0.1,::1,192.168.50.0/24,192.168.50.39,192.168.50.99,*.local"
export no_proxy="$NO_PROXY"

rm -rf /tmp/mgy-ios-stress-dd /tmp/mgy-ios-uitest-dd "$REMOTE_OUT" /tmp/mgy-ios-tsan /tmp/mgy-ios-autopair.log
mkdir -p "$REMOTE_OUT"

GW_PID=""
SIMLOG_PID=""
MEM_PID=""
cleanup_inner() {
  kill ${MEM_PID:-} ${SIMLOG_PID:-} ${GW_PID:-} >/dev/null 2>&1 || true
}
trap cleanup_inner EXIT INT TERM

# 16GB RAM stagger rule: ensure no Android Emulator is running before booting iOS Simulator
adb emu kill >/dev/null 2>&1 || true
xcrun simctl shutdown all >/dev/null 2>&1 || true

# Resolve Simulator UDID dynamically (latest iOS runtime matching exact device name)
SIM_ID="$(xcrun simctl list devices available | awk -v name="$SIM_DEVICE_NAME" '{
  s = $0
  sub(/^[ \t]+/, "", s)
  if (index(s, name " (") == 1) line = s
} END { print line }' | sed -E 's/.*\(([0-9A-F]{8}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{12})\).*/\1/')"
if [[ -z "$SIM_ID" ]]; then
  echo "[IOS-CHAOS] ERROR: Could not find available simulator '$SIM_DEVICE_NAME'" >&2
  exit 10
fi
echo "[IOS-CHAOS] Selected simulator: $SIM_DEVICE_NAME ($SIM_ID)"

# Build chaos-gateway binary on mac99
echo "[IOS-CHAOS] Building chaos-gateway..."
(cd "$REMOTE_SRC" && go build -o /tmp/mgy-chaos-gateway-ios ./cmd/chaos-gateway)

# Start chaos-gateway in background
/tmp/mgy-chaos-gateway-ios -host 127.0.0.1 -port "$CHAOS_PORT" -scenario baseline -seed "$SEED" >"$REMOTE_OUT/chaos_gateway.log" 2>&1 &
GW_PID=$!

for _ in $(seq 1 30); do
  if curl -fsS "http://127.0.0.1:${CHAOS_PORT}/healthz" >/dev/null 2>&1; then
    break
  fi
  sleep 0.2
done
curl -fsS "http://127.0.0.1:${CHAOS_PORT}/healthz" >/dev/null

# Build Multigravity.app for iOS Simulator (optional TSan)
TSAN_ARGS=()
TSAN_LOG_PREFIX=""
rm -rf /tmp/mgy-ios-tsan
if [[ "$ENABLE_TSAN" == "1" ]]; then
  mkdir -p /tmp/mgy-ios-tsan
  chmod 777 /tmp/mgy-ios-tsan
  TSAN_LOG_PREFIX="/tmp/mgy-ios-tsan/tsan"
  TSAN_ARGS=(-enableThreadSanitizer YES ENABLE_THREAD_SANITIZER=YES ENABLE_DEBUG_DYLIB=NO)
  echo "[IOS-CHAOS] Building Multigravity.app WITH Thread Sanitizer (TSan)..."
else
  echo "[IOS-CHAOS] Building Multigravity.app for Simulator..."
fi

DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer xcodebuild \
  -project "$REMOTE_SRC/ios/Multigravity.xcodeproj" \
  -scheme Multigravity \
  -sdk iphonesimulator \
  -destination "platform=iOS Simulator,id=$SIM_ID" \
  -derivedDataPath /tmp/mgy-ios-stress-dd \
  ${TSAN_ARGS[@]+"${TSAN_ARGS[@]}"} \
  build \
  CODE_SIGN_IDENTITY="-" CODE_SIGNING_REQUIRED=NO CODE_SIGNING_ALLOWED=YES AD_HOC_CODE_SIGNING_ALLOWED=YES \
  >"$REMOTE_OUT/app_build.log" 2>&1 || { tail -n 60 "$REMOTE_OUT/app_build.log" >&2; exit 11; }

APP_BUNDLE="/tmp/mgy-ios-stress-dd/Build/Products/Debug-iphonesimulator/Multigravity.app"
TSAN_LINKED=false
if [[ "$ENABLE_TSAN" == "1" ]]; then
  OTOOL_TARGETS=("$APP_BUNDLE/Multigravity")
  if [[ -f "$APP_BUNDLE/Multigravity.debug.dylib" ]]; then
    OTOOL_TARGETS+=("$APP_BUNDLE/Multigravity.debug.dylib")
  fi
  if otool -L "${OTOOL_TARGETS[@]}" 2>/dev/null | grep -qi "tsan"; then
    TSAN_LINKED=true
    echo "[IOS-CHAOS] Verified TSan runtime linked into Multigravity.app"
  else
    echo "[IOS-CHAOS] ERROR: --tsan requested but libclang_rt.tsan was NOT linked into Multigravity.app!" >&2
    otool -L "${OTOOL_TARGETS[@]}" >&2 || true
    exit 12
  fi
fi

# Boot Simulator & install Multigravity.app
xcrun simctl boot "$SIM_ID" >/dev/null 2>&1 || true
xcrun simctl bootstatus "$SIM_ID" -b
xcrun simctl ui "$SIM_ID" appearance dark >/dev/null 2>&1 || true
xcrun simctl uninstall "$SIM_ID" com.ghsaimo.antigravity >/dev/null 2>&1 || true
xcrun simctl install "$SIM_ID" "$APP_BUNDLE"

# Mark baseline crash timestamp
touch "$REMOTE_OUT/.crash_marker"

# Stream Multigravity simulator unified logs (captures Main Thread Checker, SwiftUI faults, runtime traps)
xcrun simctl spawn "$SIM_ID" log stream --style compact --predicate 'process == "Multigravity"' > "$REMOTE_OUT/sim_app.log" 2>&1 &
SIMLOG_PID=$!

# Background RSS memory sampler for Multigravity process on Simulator (tagged with active XCTest phase)
: > "$REMOTE_OUT/current_phase.txt"
(
  echo "ts_sec,rss_mb,phase" > "$REMOTE_OUT/memory_samples.csv"
  t0=$(date +%s)
  while true; do
    pid="$(pgrep -x Multigravity | head -1 || true)"
    if [[ -n "$pid" ]]; then
      rss_kb="$(ps -o rss= -p "$pid" 2>/dev/null | tr -d ' ' || echo 0)"
      rss_mb="$(awk "BEGIN{printf \"%.2f\", ${rss_kb:-0}/1024}")"
      phase="$(tr -cd 'A-Za-z0-9_.:-' < "$REMOTE_OUT/current_phase.txt" 2>/dev/null || true)"
      now=$(date +%s)
      echo "$((now - t0)),$rss_mb,${phase:-unknown}" >> "$REMOTE_OUT/memory_samples.csv"
    fi
    sleep 2
  done
) &
MEM_PID=$!

# Run standalone XCUITest chaos suite against installed Multigravity.app
echo "[IOS-CHAOS] Running ChaosStressUITests via xcodebuild test..."
UITEST_EXIT=0
ONLY_TESTING_ARGS=()
if [[ -n "${ONLY_TESTING:-}" ]]; then
  ONLY_TESTING_ARGS=("-only-testing:${ONLY_TESTING}")
fi
TEST_RUNNER_CHAOS_URL="http://127.0.0.1:${CHAOS_PORT}" \
TEST_RUNNER_CHAOS_CODE="CHAOS-000000" \
TEST_RUNNER_CHAOS_SEED="$SEED" \
TEST_RUNNER_CHAOS_MONKEY_STEPS="$MONKEY_STEPS" \
TEST_RUNNER_CHAOS_TRACE_FILE="$REMOTE_OUT/monkey_trace.log" \
TEST_RUNNER_CHAOS_PHASE_FILE="$REMOTE_OUT/current_phase.txt" \
TEST_RUNNER_CHAOS_TSAN_LOG_PREFIX="$TSAN_LOG_PREFIX" \
DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer xcodebuild test \
  -project "$REMOTE_SRC/tests/stress/ios/MultigravityChaosTests.xcodeproj" \
  -scheme MultigravityChaosTests \
  -sdk iphonesimulator \
  -destination "platform=iOS Simulator,id=$SIM_ID" \
  -derivedDataPath /tmp/mgy-ios-uitest-dd \
  ${ONLY_TESTING_ARGS[@]+"${ONLY_TESTING_ARGS[@]}"} \
  CODE_SIGN_IDENTITY="" CODE_SIGNING_REQUIRED=NO CODE_SIGNING_ALLOWED=NO \
  >"$REMOTE_OUT/uitest.log" 2>&1 || UITEST_EXIT=$?

kill "$MEM_PID" "$SIMLOG_PID" >/dev/null 2>&1 || true

# Capture final screenshot, auto-pair diagnostic log, TSan reports & chaos gateway stats
cp /tmp/mgy-ios-autopair.log "$REMOTE_OUT/autopair.log" 2>/dev/null || true
rm -f /tmp/mgy-ios-autopair.log 2>/dev/null || true
: > "$REMOTE_OUT/tsan_reports.txt"
if [[ -d /tmp/mgy-ios-tsan ]]; then
  for tf in /tmp/mgy-ios-tsan/tsan*; do
    if [[ -f "$tf" ]]; then
      echo "===== $(basename "$tf") =====" >> "$REMOTE_OUT/tsan_reports.txt"
      cat "$tf" >> "$REMOTE_OUT/tsan_reports.txt"
    fi
  done
fi
xcrun simctl io "$SIM_ID" screenshot "$REMOTE_OUT/final_screen.png" >/dev/null 2>&1 || true
curl -fsS "http://127.0.0.1:${CHAOS_PORT}/_chaos/state" > "$REMOTE_OUT/chaos_state.json" 2>/dev/null || echo '{}' > "$REMOTE_OUT/chaos_state.json"

# Collect any newly generated Multigravity .ips crash/hang reports
CRASH_COUNT=0
mkdir -p "$REMOTE_OUT/crashes"
while IFS= read -r f; do
  cp "$f" "$REMOTE_OUT/crashes/" 2>/dev/null || true
  CRASH_COUNT=$((CRASH_COUNT + 1))
done < <(find "$HOME/Library/Logs/DiagnosticReports" -maxdepth 1 -name "Multigravity*.ips" -newer "$REMOTE_OUT/.crash_marker" 2>/dev/null || true)

TSAN_WARNINGS="$( (grep -h "WARNING: ThreadSanitizer" "$REMOTE_OUT/tsan_reports.txt" "$REMOTE_OUT/sim_app.log" "$REMOTE_OUT/uitest.log" 2>/dev/null || true) | wc -l | tr -d ' ' )"
MTC_WARNINGS="$( (grep -h "Main Thread Checker" "$REMOTE_OUT/sim_app.log" "$REMOTE_OUT/uitest.log" 2>/dev/null || true) | wc -l | tr -d ' ' )"
SWIFTUI_FAULT_PATTERN="com\.apple\.SwiftUI:Invalid Configuration|multiple times per frame|Modifying state during view update|Publishing changes from background|AttributeGraph.*cycle"
(grep -hE "$SWIFTUI_FAULT_PATTERN" "$REMOTE_OUT/sim_app.log" "$REMOTE_OUT/uitest.log" 2>/dev/null || true) > "$REMOTE_OUT/swiftui_faults.txt"
SWIFTUI_FAULTS="$(wc -l < "$REMOTE_OUT/swiftui_faults.txt" | tr -d ' ')"
if [[ "${SWIFTUI_FAULTS:-0}" -gt 0 ]]; then
  (grep -n -C 20 -E "$SWIFTUI_FAULT_PATTERN" "$REMOTE_OUT/sim_app.log" 2>/dev/null | head -n 240 || true) > "$REMOTE_OUT/swiftui_faults_context.txt"
fi
TESTS_PASSED="$(grep -c "Test Case '.*' passed" "$REMOTE_OUT/uitest.log" 2>/dev/null || true)"
TESTS_FAILED="$(grep -c "Test Case '.*' failed" "$REMOTE_OUT/uitest.log" 2>/dev/null || true)"

# Compute memory min/peak/last plus post-monkey vs settled retention and XCTest phase at peak RSS
MEM_SUMMARY="$(awk -F, '
  NR>1 && $2+0>0 {
    if (s == "") { s = $2 }
    if ($2+0 > p) { p = $2; pt = $1; pp = ($3 != "" ? $3 : "unknown") }
    if ($3 ~ /^test04_monkey/) { pm = $2 }
    if ($3 == "test04_settle") { st = $2 }
    e = $2
    n++
  }
  END {
    endv = (st != "" ? st : e)
    printf "{\"samples\":%d,\"startMB\":%.2f,\"peakMB\":%.2f,\"endMB\":%.2f", n+0, s+0, p+0, endv+0
    if (pm != "") { printf ",\"postMonkeyMB\":%.2f", pm+0 }
    if (st != "") { printf ",\"settledEndMB\":%.2f", st+0 }
    printf ",\"peakAtSec\":%d,\"peakPhase\":\"%s\"}", pt+0, (pp != "" ? pp : "unknown")
  }
' "$REMOTE_OUT/memory_samples.csv")"

cat > "$REMOTE_OUT/ios_chaos_report.json" <<JSON
{
  "platform": "ios-simulator",
  "device": "$SIM_DEVICE_NAME",
  "seed": $SEED,
  "monkeySteps": $MONKEY_STEPS,
  "tsanEnabled": $( [[ "$ENABLE_TSAN" == "1" ]] && echo true || echo false ),
  "tsanLinked": $TSAN_LINKED,
  "uitestExitCode": $UITEST_EXIT,
  "testsPassed": ${TESTS_PASSED:-0},
  "testsFailed": ${TESTS_FAILED:-0},
  "crashReports": $CRASH_COUNT,
  "tsanWarnings": ${TSAN_WARNINGS:-0},
  "mainThreadCheckerWarnings": ${MTC_WARNINGS:-0},
  "swiftuiFaults": ${SWIFTUI_FAULTS:-0},
  "memory": $MEM_SUMMARY,
  "passed": $( [[ "$UITEST_EXIT" == "0" && "$CRASH_COUNT" == "0" && "${TSAN_WARNINGS:-0}" == "0" && "${MTC_WARNINGS:-0}" == "0" && "${SWIFTUI_FAULTS:-0}" == "0" ]] && echo true || echo false )
}
JSON

echo "[IOS-CHAOS] Summary:"
cat "$REMOTE_OUT/ios_chaos_report.json"
if [[ "${TSAN_WARNINGS:-0}" != "0" ]]; then
  echo "--- First 80 lines of tsan_reports.txt ---"
  head -n 80 "$REMOTE_OUT/tsan_reports.txt"
fi
if [[ "${SWIFTUI_FAULTS:-0}" != "0" ]]; then
  echo "--- swiftui_faults.txt ---"
  head -n 40 "$REMOTE_OUT/swiftui_faults.txt"
fi
if [[ "$UITEST_EXIT" != "0" ]]; then
  echo "--- Last 60 lines of uitest.log ---"
  tail -n 60 "$REMOTE_OUT/uitest.log"
fi
exit $( [[ "$UITEST_EXIT" == "0" && "$CRASH_COUNT" == "0" && "${TSAN_WARNINGS:-0}" == "0" && "${MTC_WARNINGS:-0}" == "0" && "${SWIFTUI_FAULTS:-0}" == "0" ]] && echo 0 || echo 1 )
EOF
ssh -o BatchMode=yes "$MAC99_HOST" \
  "SIM_DEVICE_NAME='$SIM_DEVICE_NAME' SEED='$SEED' MONKEY_STEPS='$MONKEY_STEPS' ENABLE_TSAN='$ENABLE_TSAN' CHAOS_PORT='$CHAOS_PORT' ONLY_TESTING='$ONLY_TESTING' REMOTE_SRC='$REMOTE_SRC' REMOTE_OUT='$REMOTE_OUT' bash /tmp/mgy_ios_remote_run.sh" || REMOTE_EXIT=$?

echo "[IOS-CHAOS] Pulling artifacts to $REPORT_DIR ..."
scp -q -r "$MAC99_HOST:$REMOTE_OUT/." "$REPORT_DIR/" 2>/dev/null || true

if [[ "$REMOTE_EXIT" -ne 0 ]] || [[ ! -f "$REPORT_DIR/ios_chaos_report.json" ]]; then
  echo "[IOS-CHAOS] FAILED (exit=$REMOTE_EXIT). See $REPORT_DIR" >&2
  exit $(( REMOTE_EXIT != 0 ? REMOTE_EXIT : 1 ))
fi
echo "[IOS-CHAOS] PASSED. Report saved to $REPORT_DIR/ios_chaos_report.json"
