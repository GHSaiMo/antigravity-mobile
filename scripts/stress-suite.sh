#!/usr/bin/env bash
# Multigravity Unified High-Intensity Simulator & Chaos Stress Suite Orchestrator
#
# Tiers:
#   --tier l1      : Fast local Web PWA Playwright chaos suite (~30s)
#   --tier ios     : iOS Simulator chaos + XCUITest Seed Monkey on mac99 (~3-5m)
#   --tier android : Android Emulator chaos + StrictMode + Seed Monkey on mac99 (~4-6m)
#   --tier l2      : Full staggered MVP (Web -> mac99 iOS -> shutdown -> mac99 Android -> report)
#
# Examples:
#   scripts/stress-suite.sh --tier l1
#   scripts/stress-suite.sh --tier ios --tsan --seed 108
#   scripts/stress-suite.sh --tier l2 --seed 42

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TIER="l1"
SEED="${CHAOS_SEED:-42}"
IOS_TSAN=0
WEB_STEPS="${CHAOS_MONKEY_STEPS:-60}"
IOS_STEPS="${CHAOS_IOS_MONKEY_STEPS:-50}"
ANDROID_EVENTS="${CHAOS_ANDROID_MONKEY_EVENTS:-300}"
REPORT_ROOT="${CHAOS_REPORT_ROOT:-/tmp/mgy-stress-report-$(date +%Y%m%d-%H%M%S)}"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --tier) TIER="$2"; shift 2 ;;
    --seed) SEED="$2"; shift 2 ;;
    --tsan) IOS_TSAN=1; shift ;;
    --web-steps) WEB_STEPS="$2"; shift 2 ;;
    --ios-steps) IOS_STEPS="$2"; shift 2 ;;
    --android-events) ANDROID_EVENTS="$2"; shift 2 ;;
    --report-dir) REPORT_ROOT="$2"; shift 2 ;;
    -h|--help)
      sed -n '2,15p' "$0"
      exit 0
      ;;
    *) echo "Unknown arg: $1" >&2; exit 2 ;;
  esac
done

mkdir -p "$REPORT_ROOT"
OVERALL_EXIT=0

run_web() {
  echo "============================================================"
  echo "[STRESS] Running Web PWA Chaos Suite (seed=$SEED, steps=$WEB_STEPS)..."
  echo "============================================================"
  if ! node "$REPO_ROOT/tests/stress/web_chaos_suite.mjs" \
      --seed "$SEED" \
      --monkey-steps "$WEB_STEPS" \
      --report-dir "$REPORT_ROOT/web"; then
    OVERALL_EXIT=1
  fi
}

run_ios() {
  echo "============================================================"
  echo "[STRESS] Running iOS Simulator Chaos Suite on mac99 (seed=$SEED, steps=$IOS_STEPS, tsan=$IOS_TSAN)..."
  echo "============================================================"
  local extra=()
  if [[ "$IOS_TSAN" == "1" ]]; then extra+=(--tsan); fi
  if ! bash "$REPO_ROOT/tests/stress/ios_mac99_stress.sh" \
      --seed "$SEED" \
      --monkey-steps "$IOS_STEPS" \
      --report-dir "$REPORT_ROOT/ios" \
      ${extra[@]+"${extra[@]}"}; then
    OVERALL_EXIT=1
  fi
}

run_android() {
  echo "============================================================"
  echo "[STRESS] Running Android Emulator Chaos Suite on mac99 (seed=$SEED, events=$ANDROID_EVENTS)..."
  echo "============================================================"
  if ! bash "$REPO_ROOT/tests/stress/android_mac99_stress.sh" \
      --seed "$SEED" \
      --monkey-events "$ANDROID_EVENTS" \
      --report-dir "$REPORT_ROOT/android"; then
    OVERALL_EXIT=1
  fi
}

case "$TIER" in
  l1|web)
    run_web
    ;;
  ios)
    run_ios
    ;;
  android)
    run_android
    ;;
  l2|all)
    run_web
    # Strictly staggered on mac99 (16 GB RAM): iOS completes & shuts down before Android starts
    run_ios
    run_android
    ;;
  *)
    echo "Invalid --tier '$TIER' (use: l1, ios, android, l2)" >&2
    exit 2
    ;;
esac

# Generate consolidated Markdown report
python3 - "$REPORT_ROOT" "$TIER" "$SEED" <<'PY'
import json, os, sys
from pathlib import Path

root = Path(sys.argv[1])
tier = sys.argv[2]
seed = sys.argv[3]

lines = [
    f"# Multigravity Chaos & Simulator Stress Report",
    f"",
    f"- **Tier**: `{tier}`",
    f"- **Seed**: `{seed}`",
    f"- **Report Directory**: `{root}`",
    f"",
    f"| Platform | Status | Key Metrics |",
    f"| :--- | :---: | :--- |",
]

web_p = root / "web" / "web_chaos_report.json"
if web_p.exists():
    w = json.loads(web_p.read_text())
    st = "✅ PASS" if w.get("passed") else "❌ FAIL"
    heap = w.get("heapMB", {})
    stats = w.get("chaosStats", {}) or {}
    lines.append(
        f"| Web PWA | {st} | pageErrors={len(w.get('pageErrors', []))}, rejections={len(w.get('unhandledRejections', []))}, "
        f"xss={w.get('xssTriggered')}, heap={heap.get('start')}→{heap.get('peak')}→{heap.get('end')}MB, reqs={stats.get('totalRequests', 0)} |"
    )

ios_p = root / "ios" / "ios_chaos_report.json"
if ios_p.exists():
    d = json.loads(ios_p.read_text())
    st = "✅ PASS" if d.get("passed") else "❌ FAIL"
    mem = d.get("memory", {})
    c_p = root / "ios" / "chaos_state.json"
    reqs = json.loads(c_p.read_text()).get("stats", {}).get("totalRequests", 0) if c_p.exists() else 0
    lines.append(
        f"| iOS Simulator ({d.get('device','')}) | {st} | passed={d.get('testsPassed')}, failed={d.get('testsFailed')}, "
        f"crashes={d.get('crashReports')}, tsan={d.get('tsanWarnings')}, mtc={d.get('mainThreadCheckerWarnings')}, "
        f"rss={mem.get('startMB')}→{mem.get('peakMB')}→{mem.get('endMB')}MB, reqs={reqs} |"
    )

and_p = root / "android" / "android_chaos_report.json"
if and_p.exists():
    a = json.loads(and_p.read_text())
    st = "✅ PASS" if a.get("passed") else "❌ FAIL"
    mem = a.get("memory", {})
    lines.append(
        f"| Android Emulator ({a.get('avd','')}) | {st} | fatal={a.get('fatalCrashes')}, anr={a.get('anrCount')}, "
        f"strictMode(app)={a.get('strictModeWarnings')}, monkeyExit={a.get('monkeyExitCode')}, "
        f"pss={mem.get('startPssMB')}→{mem.get('peakPssMB')}→{mem.get('endPssMB')}MB, reqs={a.get('chaosTotalRequests', 0)} |"
    )

summary_path = root / "stress_summary.md"
summary_path.write_text("\n".join(lines) + "\n")
print("\n" + summary_path.read_text())
PY

exit "$OVERALL_EXIT"
