#!/usr/bin/env bash
set -euo pipefail
umask 077

PROJECT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
DATA_DIR="${MULTIGRAVITY_DATA_DIR:-${HOME}/.multigravity}"
DATA_DIR="${DATA_DIR/#\~/$HOME}"
ADMIN_TOKEN_FILE="${DATA_DIR}/admin_token"
DEFAULT_STORE_FILE="${DATA_DIR}/auth_store.json"

if [ -z "${MULTIGRAVITY_ENV:-}" ] && [ -f "${PROJECT_DIR}/.env" ]; then
    export MULTIGRAVITY_ENV="${PROJECT_DIR}/.env"
fi

read_env_val() {
    local key="$1"
    local val=""
    for file in "${MULTIGRAVITY_ENV:-}" "${PROJECT_DIR}/.env" "${DATA_DIR}/.env"; do
        if [ -n "${file}" ] && [ -f "${file}" ]; then
            local found
            found="$(grep -E "^${key}=" "${file}" 2>/dev/null | tail -n 1 | cut -d'=' -f2- | tr -d '\r' | sed -e 's/^[[:space:]]*["'"'"']//' -e 's/["'"'"'][[:space:]]*$//' || true)"
            if [ -n "${found}" ]; then
                val="${found}"
                break
            fi
        fi
    done
    printf '%s' "${val}"
}

# Read configuration safely without sourcing (M-5)
PORT="58900"
ENV_PORT="$(read_env_val "MULTIGRAVITY_PORT")"
if [ -z "${ENV_PORT}" ]; then
    ENV_PORT="$(read_env_val "GATEWAY_PORT")"
fi
if [ -n "${ENV_PORT}" ]; then
    PORT="${ENV_PORT}"
fi
if [ -n "${GATEWAY_PORT:-}" ]; then
    PORT="$GATEWAY_PORT"
fi

ENV_STORE_FILE="$(read_env_val "MULTIGRAVITY_AUTH_STORE_PATH")"
if [ -z "${ENV_STORE_FILE}" ]; then
    ENV_STORE_FILE="$(read_env_val "AUTH_STORE_PATH")"
fi
STORE_FILE="${AUTH_STORE_PATH:-${ENV_STORE_FILE:-${DEFAULT_STORE_FILE}}}"
STORE_FILE="${STORE_FILE/#\~/$HOME}"

if [ -z "${ADMIN_TOKEN:-}" ]; then
    ADMIN_TOKEN="$(read_env_val "MULTIGRAVITY_ADMIN_TOKEN")"
    if [ -z "${ADMIN_TOKEN}" ]; then
        ADMIN_TOKEN="$(read_env_val "ADMIN_TOKEN")"
    fi
fi
if [ -z "${ADMIN_TOKEN:-}" ] && [ -f "${ADMIN_TOKEN_FILE}" ]; then
    ADMIN_TOKEN="$(tr -d ' \r\n' < "${ADMIN_TOKEN_FILE}")"
fi

TMP_RESP="$(mktemp)"
TMP_DATA="$(mktemp)"
CURL_CFG="$(mktemp)"
chmod 600 "${TMP_RESP}" "${TMP_DATA}" "${CURL_CFG}"
trap 'rm -f "${TMP_RESP}" "${TMP_DATA}" "${CURL_CFG}"' EXIT

AUTH_ARGS=()
if [ -n "${ADMIN_TOKEN:-}" ]; then
    SAFE_TOKEN="${ADMIN_TOKEN//\\/\\\\}"
    SAFE_TOKEN="${SAFE_TOKEN//\"/\\\"}"
    printf 'header = "Authorization: Bearer %s"\n' "${SAFE_TOKEN}" > "${CURL_CFG}"
    AUTH_ARGS=(-K "${CURL_CFG}")
fi

BASE_URL="http://127.0.0.1:${PORT}"
CURL_OPTS=(-sS)

# Parse CLI arguments
FORCE_FLAG=false
case "${FORCE:-0}" in
    1|true|TRUE|yes|YES)
        FORCE_FLAG=true
        ;;
esac

TARGET="all"
for arg in "$@"; do
    case "$arg" in
        -f|--force)
            FORCE_FLAG=true
            ;;
        all|"")
            TARGET="all"
            ;;
        *)
            TARGET="$arg"
            ;;
    esac
done

MODE="offline"
printf '[]' > "${TMP_DATA}"

# 1. Probe if gateway is running
HTTP_CODE="$(curl "${CURL_OPTS[@]}" -m 2 -o "${TMP_RESP}" -w '%{http_code}' "${BASE_URL}/healthz" 2>/dev/null || true)"

if [ "${HTTP_CODE}" = "200" ]; then
    DEV_CODE="$(curl "${CURL_OPTS[@]}" -m 3 -o "${TMP_RESP}" -w '%{http_code}' "${AUTH_ARGS[@]}" "${BASE_URL}/api/v1/devices" 2>/dev/null || true)"
    if [ "${DEV_CODE}" = "200" ]; then
        MODE="online"
        cp "${TMP_RESP}" "${TMP_DATA}"
    else
        echo "⚠️  网关已在线但获取设备接口返回 HTTP ${DEV_CODE}，回退至本地存储文件检查。" >&2
        if [ -f "${STORE_FILE}" ]; then
            cp "${STORE_FILE}" "${TMP_DATA}"
        fi
    fi
else
    if [ -f "${STORE_FILE}" ]; then
        cp "${STORE_FILE}" "${TMP_DATA}"
    fi
fi

# Check device count using python3 (read JSON via stdin so tokens never appear in argv)
DEV_COUNT=$(python3 -c '
import json, sys
raw = sys.stdin.read().strip()
try:
    data = json.loads(raw) if raw else []
    print(len(data) if isinstance(data, list) else 0)
except Exception:
    print(0)
' < "${TMP_DATA}")

if [ "${DEV_COUNT}" -eq 0 ]; then
    echo "ℹ️  当前暂无已配对设备，无需清理。"
    exit 0
fi

# If target is a specific device, verify it exists
if [ "${TARGET}" != "all" ]; then
    FOUND=$(python3 -c '
import json, sys
raw = sys.stdin.read().strip()
target = sys.argv[1].strip()
try:
    data = json.loads(raw) if raw else []
    match = any(d.get("device_id") == target for d in data)
    print("yes" if match else "no")
except Exception:
    print("no")
' "${TARGET}" < "${TMP_DATA}")

    if [ "${FOUND}" != "yes" ]; then
        echo "❌ 未找到 ID 为 '${TARGET}' 的已配对设备。"
        echo "   可执行 make list 查看当前所有已配对设备 ID。"
        exit 1
    fi
fi

# Print pre-clear warning and summary
python3 -c '
import json, sys
raw = sys.stdin.read().strip()
target = sys.argv[1].strip()
try:
    data = json.loads(raw)
except Exception:
    data = []

if target == "all":
    print("==================================================")
    print(f"⚠️  准备清除所有已配对设备 (共 {len(data)} 台):")
    for d in data:
        d_id = d.get("device_id", "-")
        d_name = d.get("device_name", "未知设备")
        d_plat = d.get("platform", "未知平台")
        print(f"   • {d_id}: {d_name} ({d_plat})")
    print("⚠️  清除后所有手机/客户端将立即断开连接，必须重新扫码配对。")
    print("==================================================")
else:
    match = [d for d in data if d.get("device_id") == target]
    if match:
        d = match[0]
        d_id = d.get("device_id", "-")
        d_name = d.get("device_name", "未知设备")
        d_plat = d.get("platform", "未知平台")
        print("==================================================")
        print(f"⚠️  准备清除指定设备:")
        print(f"   • {d_id}: {d_name} ({d_plat})")
        print("⚠️  清除后该设备将失去访问权限。")
        print("==================================================")
' "${TARGET}" < "${TMP_DATA}"

# Prompt for confirmation if not forced
if [ "${FORCE_FLAG}" = false ]; then
    confirm=""
    prompt_msg="确认清除？[y/N]: "
    if [ "${TARGET}" = "all" ]; then
        prompt_msg="确认清除所有已配对设备？[y/N]: "
    fi

    if [ -t 0 ]; then
        read -r -p "${prompt_msg}" confirm
    else
        read -r confirm || confirm="n"
    fi

    case "${confirm:-}" in
        [yY][eE][sS]|[yY]) ;;
        *)
            echo "❌ 操作已取消，未清除任何设备。"
            exit 0
            ;;
    esac
fi

# Execute clear
CLEARED_COUNT=0

if [ "${MODE}" = "online" ]; then
    # Perform deletion via gateway API
    DEL_URL="${BASE_URL}/api/v1/devices/${TARGET}"
    HTTP_CODE="$(curl "${CURL_OPTS[@]}" -o "${TMP_RESP}" -w '%{http_code}' -X DELETE "${AUTH_ARGS[@]}" "${DEL_URL}" || true)"
    if [ "${HTTP_CODE}" != "200" ]; then
        echo "❌ 网关接口返回错误 (HTTP ${HTTP_CODE}):"
        cat "${TMP_RESP}"
        exit 1
    fi
    CLEARED_COUNT=$(python3 -c '
import json, sys
raw = sys.stdin.read().strip()
try:
    data = json.loads(raw)
    if "cleared" in data:
        print(data["cleared"])
    else:
        print(1)
except Exception:
    print(1)
' < "${TMP_RESP}")
else
    # Offline mode: perform file modification with strict 0600 permissions (MED-05)
    if [ -f "${STORE_FILE}" ]; then
        install -m 600 "${STORE_FILE}" "${STORE_FILE}.bak"
    fi
    python3 -c '
import json, sys, os
store_file = sys.argv[1]
target = sys.argv[2]

data = []
if os.path.exists(store_file):
    try:
        with open(store_file, "r") as f:
            data = json.load(f)
    except Exception:
        data = []

if target == "all":
    cleared = len(data)
    new_data = []
else:
    new_data = [d for d in data if d.get("device_id") != target]
    cleared = len(data) - len(new_data)

os.makedirs(os.path.dirname(store_file) or ".", mode=0o700, exist_ok=True)
fd = os.open(store_file + ".tmp", os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
with os.fdopen(fd, "w") as f:
    json.dump(new_data, f, indent=2)
os.replace(store_file + ".tmp", store_file)
os.chmod(store_file, 0o600)
print(cleared)
' "${STORE_FILE}" "${TARGET}" > "${TMP_RESP}"
    rm -f "${STORE_FILE}.bak"
    CLEARED_COUNT="$(cat "${TMP_RESP}")"
fi

echo
if [ "${TARGET}" = "all" ]; then
    echo "✅ 已成功清除所有已配对设备 (共 ${CLEARED_COUNT} 台)！"
    echo "💡 如需重新配对手机客户端，请执行 \`make pair\` 重新生成二维码扫码。"
else
    echo "✅ 已成功清除设备 '${TARGET}'！"
fi
