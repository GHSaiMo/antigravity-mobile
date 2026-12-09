#!/usr/bin/env bash
# 对本机正在运行的 language_server 发一个 ConnectRPC(JSON) 请求，用于逆向探测接口形状。
#
# 用法：scripts/ls-rpc-probe.sh <Method> ['{"json":"body"}']
#   scripts/ls-rpc-probe.sh GetAvailableModels
#   scripts/ls-rpc-probe.sh SearchConversations '{"query":"gateway"}' | jq .
#
# 约束：
# - 仅限探测只读方法。SendUserCascadeMessage / ManageSidecar / SendAllQueuedMessages /
#   Git* 等有副作用的方法不要随手调用；探测其必填字段时请用 '{}'，看校验报错即可。
# - 从进程参数读取 CSRF token 与监听端口，不会打印 token。
# - 请求/响应字段名多为 camelCase（如 conversationId / cascadeId / stepIndex），
#   报错信息里的 snake_case（如 project_path is required）只是提示缺字段。
set -euo pipefail
umask 077
[[ $# -ge 1 ]] || { sed -n 2,12p "$0"; exit 2; }
BODY="${2:-"{}"}"

CURL_CFG="$(mktemp)"
chmod 600 "${CURL_CFG}"
trap 'rm -f "${CURL_CFG}"' EXIT

write_csrf_cfg() {
  local token="$1"
  local safe="${token//\\/\\\\}"
  safe="${safe//\"/\\\"}"
  printf 'header = "x-codeium-csrf-token: %s"\n' "$safe" > "${CURL_CFG}"
}

# 1. 优先从 ~/.gemini/antigravity/daemon/{hub,ls}_*.json 读取（Antigravity 2.30+ 默认无 --csrf_token 命令行参数）
DAEMON_DIR="${HOME}/.gemini/antigravity/daemon"
if [[ -d "$DAEMON_DIR" ]]; then
  while IFS= read -r -d '' f; do
    P="$(python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); print(d.get("httpsPort") or "")' "$f" 2>/dev/null || true)"
    CSRF="$(python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); print(d.get("csrfToken") or "")' "$f" 2>/dev/null || true)"
    if [[ -n "$P" && -n "$CSRF" ]]; then
      write_csrf_cfg "$CSRF"
      CODE="$(curl -sk -o /dev/null -w '%{http_code}' -m 2 \
        -X POST "https://127.0.0.1:$P/exa.language_server_pb.LanguageServerService/GetStatus" \
        -H 'Content-Type: application/json' -H 'Connect-Protocol-Version: 1' \
        -K "${CURL_CFG}" -d '{}' || true)"
      if [[ "$CODE" == "200" ]]; then
        R="$(curl -sk -m 10 -X POST "https://127.0.0.1:$P/exa.language_server_pb.LanguageServerService/$1" \
              -H 'Content-Type: application/json' -H 'Connect-Protocol-Version: 1' \
              -K "${CURL_CFG}" -d "$BODY" || true)"
        [[ -n "$R" ]] && { echo "$R"; exit 0; }
      fi
    fi
  done < <(python3 -c '
import glob, os, sys
d = sys.argv[1]
files = glob.glob(os.path.join(d, "hub_*.json")) + glob.glob(os.path.join(d, "ls_*.json"))
files.sort(key=lambda p: os.path.getmtime(p), reverse=True)
sys.stdout.buffer.write(b"".join(f.encode("utf-8") + b"\0" for f in files))
' "$DAEMON_DIR")
fi

# 2. 回退：从进程参数读取 --csrf_token
PID="$(pgrep -f 'language_server( |$)' | while read -r p; do
  ps -o args= -p "$p" | grep -q -- '--csrf_token' && { echo "$p"; break; }; done)"
[[ -n "$PID" ]] || { echo "未找到运行中的 language_server" >&2; exit 3; }
CSRF="$(ps -o args= -p "$PID" | grep -oE -- '--csrf_token +[0-9a-fA-F-]+' | awk '{print $2}')"
write_csrf_cfg "$CSRF"
for P in $(lsof -nP -a -p "$PID" -iTCP -sTCP:LISTEN 2>/dev/null | awk 'NR>1{n=split($9,a,":"); print a[n]}'); do
  R="$(curl -sk -m 10 -X POST "https://127.0.0.1:$P/exa.language_server_pb.LanguageServerService/$1" \
        -H 'Content-Type: application/json' -H 'Connect-Protocol-Version: 1' \
        -K "${CURL_CFG}" -d "$BODY" || true)"
  [[ -n "$R" ]] && { echo "$R"; exit 0; }
done
echo "无响应（language_server 可能刚重启，或使用了 http 端口）" >&2; exit 4
