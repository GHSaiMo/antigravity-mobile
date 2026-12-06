#!/usr/bin/env bash
# Multigravity Dual-Node Android Emulator Auto-Scheduler (win235 preferred -> mac99 fallback)
#
# Probes both Android-capable LAN hosts and dispatches to the best available idle node:
#   1. win235 (Intel i9-9900KF 8C/16T, 32GB RAM, RTX 2080 Ti, WHPX x86_64 Pixel_8_API34):
#      Preferred when online & idle (no Blender, no active Emulator/MuMu, GPU <= 35%, RAM >= 6GB),
#      leaving mac99 completely free for concurrent iOS Simulator tasks.
#   2. mac99 (Apple Silicon M4, 16GB RAM, arm64 Pixel_8_API34):
#      Automatic fallback when win235 is offline or busy, honoring mac99's 16GB iOS/Android stagger rule.
#
# Usage:
#   tests/stress/android_auto_stress.sh --probe-only
#   tests/stress/android_auto_stress.sh [--host auto|win235|mac99] [--tablet] [--seed 42] [--monkey-events 700] [--report-dir ...]

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
WIN235_HOST="${WIN235_HOST:-win235}"
MAC99_HOST="${MAC99_HOST:-mac99}"
AVD_NAME="${CHAOS_ANDROID_AVD:-Pixel_8_API34}"
MAX_GPU_UTIL="${CHAOS_WIN235_MAX_GPU_UTIL:-35}"
MIN_FREE_RAM_GB="${CHAOS_WIN235_MIN_FREE_RAM_GB:-6}"

HOST_PREF="${CHAOS_ANDROID_HOST:-auto}"
PROBE_ONLY=0
declare -a FORWARD_ARGS=()

while [[ $# -gt 0 ]]; do
  case "$1" in
    --host) HOST_PREF="$2"; shift 2 ;;
    --probe-only) PROBE_ONLY=1; shift ;;
    --avd) AVD_NAME="$2"; FORWARD_ARGS+=("$1" "$2"); shift 2 ;;
    *) FORWARD_ARGS+=("$1"); shift ;;
  esac
done

probe_win235() {
  if ! ssh -o BatchMode=yes -o ConnectTimeout=3 "$WIN235_HOST" 'echo OK' >/dev/null 2>&1; then
    echo "offline|win235_unreachable"
    return 0
  fi
  local line
  line="$(ssh -o BatchMode=yes -o ConnectTimeout=6 "$WIN235_HOST" "powershell -NoProfile -Command \"\$os=Get-CimInstance Win32_OperatingSystem; \$freeGb=[math]::Round(\$os.FreePhysicalMemory/1MB,1); \$blender=@(Get-Process -Name blender -EA SilentlyContinue).Count; \$emu=@(Get-Process -Name qemu-system-x86_64-headless,qemu-system-x86_64,emulator -EA SilentlyContinue).Count; \$mumu=@(Get-Process -Name MuMuPlayer,MuMuNxDevice,MuMuVMMHeadless -EA SilentlyContinue).Count; \$gpu=0; try{\$g=(& nvidia-smi --query-gpu=utilization.gpu --format=csv,noheader,nounits 2>\$null | Select-Object -First 1); if(\$g){\$gpu=[int]\$g.Trim()}}catch{}; \$sdkOk=(Test-Path 'D:\Android\sdk\emulator\emulator.exe') -and (Test-Path 'D:\Android\avd\\${AVD_NAME}.ini'); Write-Output ('OK|'+\$sdkOk+'|'+\$blender+'|'+\$emu+'|'+\$mumu+'|'+\$gpu+'|'+\$freeGb)\"" 2>/dev/null | tr -d '\r' | grep '^OK|' | head -1 || true)"

  if [[ -z "$line" ]]; then
    echo "error|win235_probe_failed"
    return 0
  fi
  local _ sdk_ok blender emu mumu gpu free_gb
  IFS='|' read -r _ sdk_ok blender emu mumu gpu free_gb <<< "$line"
  if [[ "$sdk_ok" != "True" ]]; then
    echo "unready|sdk_or_avd_missing"
  elif [[ "$blender" != "0" ]]; then
    echo "busy|blender_active(${blender})"
  elif [[ "$emu" != "0" ]]; then
    echo "busy|emulator_active(${emu})"
  elif [[ "$mumu" != "0" ]]; then
    echo "busy|mumu_active(${mumu})"
  elif (( gpu > MAX_GPU_UTIL )); then
    echo "busy|gpu_busy(${gpu}%)"
  elif awk "BEGIN{exit !(${free_gb:-0} < ${MIN_FREE_RAM_GB})}"; then
    echo "busy|low_ram(${free_gb}GB)"
  else
    echo "ready|gpu=${gpu}%,freeRAM=${free_gb}GB,avd=${AVD_NAME}"
  fi
}

probe_mac99() {
  if ! ssh -o BatchMode=yes -o ConnectTimeout=3 "$MAC99_HOST" 'echo OK' >/dev/null 2>&1; then
    echo "offline|mac99_unreachable"
    return 0
  fi
  local busy
  busy="$(ssh -o BatchMode=yes -o ConnectTimeout=6 "$MAC99_HOST" '
    source ~/.zshenv 2>/dev/null || true
    ios_b="$(xcrun simctl list devices booted 2>/dev/null | grep -c "(Booted)" || true)"
    xc_b="$(pgrep -f "xcodebuild|remote_capture_runner" >/dev/null 2>&1 && echo 1 || echo 0)"
    adb_b="$(adb devices 2>/dev/null | grep -cE "emulator-[0-9]+[[:space:]]+device" || true)"
    emu_p="$(pgrep -f "qemu-system-" >/dev/null 2>&1 && echo 1 || echo 0)"
    echo "${ios_b}:${xc_b}:${adb_b}:${emu_p}"
  ' 2>/dev/null || echo "err")"
  if [[ "$busy" == "0:0:0:0" ]]; then
    echo "ready|ios=0,xcode=0,emu=0"
  elif [[ "$busy" == "err" ]]; then
    echo "error|mac99_probe_failed"
  else
    echo "busy|ios:xcode:adb:qemu=${busy}"
  fi
}

WIN_RES="$(probe_win235)"
MAC_RES="$(probe_mac99)"
WIN_STATE="${WIN_RES%%|*}"
WIN_DETAIL="${WIN_RES#*|}"
MAC_STATE="${MAC_RES%%|*}"
MAC_DETAIL="${MAC_RES#*|}"

SELECTED="none"
if [[ "$HOST_PREF" == "win235" ]]; then
  [[ "$WIN_STATE" == "ready" ]] && SELECTED="win235"
elif [[ "$HOST_PREF" == "mac99" ]]; then
  [[ "$MAC_STATE" == "ready" ]] && SELECTED="mac99"
else
  if [[ "$WIN_STATE" == "ready" ]]; then
    SELECTED="win235"
  elif [[ "$MAC_STATE" == "ready" ]]; then
    SELECTED="mac99"
  fi
fi

if [[ "$PROBE_ONLY" == "1" ]]; then
  cat <<JSON
{
  "selected": "$SELECTED",
  "win235": {"state": "$WIN_STATE", "detail": "$WIN_DETAIL"},
  "mac99": {"state": "$MAC_STATE", "detail": "$MAC_DETAIL"}
}
JSON
  [[ "$SELECTED" != "none" ]] && exit 0 || exit 12
fi

echo "[ANDROID-AUTO] Probe: win235=${WIN_STATE}(${WIN_DETAIL}) | mac99=${MAC_STATE}(${MAC_DETAIL}) -> selected=${SELECTED}"

if [[ "$SELECTED" == "win235" ]]; then
  exec "$SCRIPT_DIR/android_win235_stress.sh" "${FORWARD_ARGS[@]}"
elif [[ "$SELECTED" == "mac99" ]]; then
  exec "$SCRIPT_DIR/android_mac99_stress.sh" "${FORWARD_ARGS[@]}"
else
  echo "[ANDROID-AUTO] No idle Android node available (pref=$HOST_PREF, win235=$WIN_STATE:$WIN_DETAIL, mac99=$MAC_STATE:$MAC_DETAIL)." >&2
  exit 12
fi
