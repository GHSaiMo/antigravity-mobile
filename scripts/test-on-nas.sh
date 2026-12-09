#!/usr/bin/env bash
# 在 Linux 环境（SSH 主机 nas 上的 Docker 容器）中复现 CI 的 Go 校验：
#   go vet ./... && go build ./... && go test -count=1 ./...
#
# 为什么需要：本机是 macOS，GitHub CI 是 ubuntu。路径约定、符号链接、可用工具等平台差异
# 会让“本机全绿、CI 变红”（例如测试写死了 macOS 的 Library/Application Support 路径）。
#
# 用法：
#   scripts/test-on-nas.sh                       # 等价于 CI：vet + build + test ./...
#   scripts/test-on-nas.sh ./internal/cockpit    # 只对指定包跑 test（仍会先跑全量 vet/build）
#   scripts/test-on-nas.sh -run TestFoo ./internal/proxy
#
# 可用环境变量（均有默认值）：
#   NAS_HOST         SSH 主机别名                       默认 nas
#   NAS_WORKDIR      NAS 上的工作目录（代码/工具链/缓存）  默认 /tmp/mgy-ci
#   NAS_GOPROXY      NAS 上可访问的 Go 模块代理           默认 http://127.0.0.1:10001
#   NAS_IMAGE        容器基础镜像（只提供根文件系统骨架）  默认 alpine:latest
#   NAS_CGO          是否启用 cgo（CI 默认启用，需 NAS 宿主机有 gcc） 默认 1
#
# 工作方式：Go 工具链通过 NAS_GOPROXY 以 golang.org/toolchain 模块下载并缓存（版本取自 go.mod），
# 依赖同样走该代理；测试在一次性容器里以普通用户（uid 1001）+ 临时 HOME 运行，用完即删。
# 容器把 NAS 宿主机（Debian）的 /usr、/lib、/bin 等以只读方式挂入，因此拥有与 ubuntu runner 相近的
# 用户态（sqlite3、lsof、python3、gcc、ss 等）——这些工具缺失时，依赖它们的测试会被 t.Skip，
# 从而漏掉只在 CI 上才暴露的失败。容器内不会写入宿主机的系统目录。
# 同步的是本地工作区（含未提交改动），不含 android/ ios/ images/ 等与 Go 无关的目录。
set -euo pipefail

NAS_HOST="${NAS_HOST:-nas}"
NAS_GOPROXY="${NAS_GOPROXY:-http://127.0.0.1:10001}"
NAS_GOSUMDB="${NAS_GOSUMDB:-sum.golang.org}"
NAS_IMAGE="${NAS_IMAGE:-alpine:latest}"
NAS_CGO="${NAS_CGO:-1}"

PROJECT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
cd "${PROJECT_DIR}"

GO_VERSION="$(awk '/^go /{print $2; exit}' go.mod)"
if [ -z "${GO_VERSION}" ]; then
    echo "❌ 无法从 go.mod 读取 Go 版本" >&2
    exit 2
fi
TOOLCHAIN_MOD="v0.0.1-go${GO_VERSION}.linux-amd64"

SSH=(ssh -o BatchMode=yes -o ConnectTimeout=10 "${NAS_HOST}")

if ! "${SSH[@]}" true 2>/dev/null; then
    echo "❌ 无法 SSH 到 ${NAS_HOST}。Linux 验证未执行，不能视为通过。" >&2
    exit 3
fi

# MED-05: 使用远端 SSH 用户私有目录（0700）与远端真实 UID:GID，避免共享 /tmp 下 0777 权限风险
read -r REMOTE_HOME REMOTE_UID REMOTE_GID < <("${SSH[@]}" 'printf "%s %s %s\n" "$HOME" "$(id -u)" "$(id -g)"')
NAS_WORKDIR="${NAS_WORKDIR:-${REMOTE_HOME}/.cache/mgy-ci}"
TOOLCHAIN_DIR="${NAS_WORKDIR}/toolchain/golang.org/toolchain@${TOOLCHAIN_MOD}"

Q_WORKDIR="$(printf '%q' "${NAS_WORKDIR}")"
Q_CACHE="$(printf '%q' "${NAS_WORKDIR}/cache")"
Q_GOPATH="$(printf '%q' "${NAS_WORKDIR}/gopath")"
Q_REPO="$(printf '%q' "${NAS_WORKDIR}/repo")"
Q_TOOLCHAIN_GO="$(printf '%q' "${TOOLCHAIN_DIR}/bin/go")"
Q_TOOLCHAIN_MOD="$(printf '%q' "${TOOLCHAIN_MOD}")"
Q_GOPROXY="$(printf '%q' "${NAS_GOPROXY}")"
Q_GOSUMDB="$(printf '%q' "${NAS_GOSUMDB}")"
Q_IMAGE="$(printf '%q' "${NAS_IMAGE}")"
Q_CGO="$(printf '%q' "${NAS_CGO}")"
Q_UID="$(printf '%q' "${REMOTE_UID}")"
Q_GID="$(printf '%q' "${REMOTE_GID}")"

echo "▶ [1/4] 准备 NAS 工作目录与 Go ${GO_VERSION} 工具链 (${NAS_HOST}:${NAS_WORKDIR})"
"${SSH[@]}" "mkdir -p -m 700 ${Q_WORKDIR} ${Q_CACHE} ${Q_GOPATH} && chmod 700 ${Q_WORKDIR} ${Q_CACHE} ${Q_GOPATH}"
if ! "${SSH[@]}" "test -x ${Q_TOOLCHAIN_GO}"; then
    echo "  下载工具链 golang.org/toolchain@${TOOLCHAIN_MOD}（首次请求代理可能先返回 404，会自动重试）"
    "${SSH[@]}" "bash -s -- ${Q_WORKDIR} ${Q_GOPROXY} ${Q_TOOLCHAIN_MOD} ${Q_UID} ${Q_GID} ${Q_IMAGE} ${Q_TOOLCHAIN_GO}" <<'EOF'
set -e
umask 077
workdir="$1"
goproxy="$2"
tc_mod="$3"
ruid="$4"
rgid="$5"
image="$6"
tc_go="$7"
cd "${workdir}"
ok=0
for i in 1 2 3 4 5 6; do
    code=$(curl -s -m 600 -o go-toolchain.zip -w '%{http_code}' "${goproxy}/golang.org/toolchain/@v/${tc_mod}.zip" || true)
    if [ "$code" = "200" ]; then ok=1; break; fi
    echo "  代理返回 $code，10 秒后重试 ($i/6)"; sleep 10
done
[ "$ok" = "1" ] || { echo "❌ 无法从 ${goproxy} 下载 Go 工具链" >&2; exit 4; }
rm -rf toolchain && mkdir -m 700 toolchain
docker run --rm -u "${ruid}:${rgid}" -v "${workdir}:/work" "${image}" sh -c 'unzip -q /work/go-toolchain.zip -d /work/toolchain && chmod -R u+rwX,go-rwx /work/toolchain'
rm -f go-toolchain.zip
test -x "${tc_go}"
EOF
fi

echo "▶ [2/4] 同步本地工作区到 NAS（含未提交改动）"
# 以文件清单打包：已跟踪 + 未忽略的新文件，排除与 Go 无关的大目录和已删除文件。
FILELIST="$(mktemp)"
trap 'rm -f "${FILELIST}"' EXIT
git ls-files -z --cached --others --exclude-standard \
    | tr '\0' '\n' \
    | grep -Ev '^(android|ios|images|logs|bin|dist|build)/' \
    | while IFS= read -r f; do [ -e "$f" ] && printf '%s\n' "$f"; done > "${FILELIST}"
COPYFILE_DISABLE=1 tar -cf - -T "${FILELIST}" \
    | "${SSH[@]}" "umask 077 && rm -rf ${Q_REPO} && mkdir -p -m 700 ${Q_REPO} && tar -xf - -C ${Q_REPO} 2>/dev/null && chmod -R u+rwX,go-rwx ${Q_REPO}"

echo "▶ [3/4] 在 Linux 容器中执行 vet / build / test"
GO_TEST_ARGS=("$@")
if [ "${#GO_TEST_ARGS[@]}" -eq 0 ]; then
    GO_TEST_ARGS=("./...")
fi
# 将参数安全地传入远端 shell
QUOTED_ARGS="$(printf '%q ' "${GO_TEST_ARGS[@]}")"

set +e
"${SSH[@]}" "docker run --rm --network host -u ${Q_UID}:${Q_GID} \
  -v /usr:/usr:ro -v /lib:/lib:ro -v /lib64:/lib64:ro -v /bin:/bin:ro -v /sbin:/sbin:ro \
  -e HOME=/home/runner -e CI=true \
  -e GOROOT=/work/toolchain/golang.org/toolchain@${Q_TOOLCHAIN_MOD} \
  -e GOTOOLCHAIN=local -e GOPROXY=${Q_GOPROXY} -e GOSUMDB=${Q_GOSUMDB} -e GOFLAGS=-mod=mod -e CGO_ENABLED=${Q_CGO} \
  -e GOCACHE=/work/cache -e GOPATH=/work/gopath \
  --tmpfs /home/runner:rw,exec,uid=${Q_UID},gid=${Q_GID},mode=0700 \
  -v ${Q_WORKDIR}:/work -w /work/repo \
  --entrypoint /bin/bash ${Q_IMAGE} -c 'export PATH=\$GOROOT/bin:\$PATH; \
    go version && echo --- go vet && go vet ./... && echo --- go build && go build ./... \
    && echo --- go test && go test -count=1 ${QUOTED_ARGS//\'/\'\\\'\'}'"
RC=$?
set -e

echo "▶ [4/4] 结果"
if [ "${RC}" -eq 0 ]; then
    echo "✅ Linux 验证通过（对齐 CI：vet + build + test）"
else
    echo "❌ Linux 验证失败（退出码 ${RC}）" >&2
fi
exit "${RC}"
