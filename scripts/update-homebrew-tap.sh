#!/usr/bin/env bash
# Update Formula/mgy.rb in GHSaiMo/homebrew-tap for a given release tag.
#
# Usage:
#   ./scripts/update-homebrew-tap.sh v1.3.0 [path/to/checksums.txt]
#
# Environment variables:
#   HOMEBREW_TAP_REPO   Target repo (default: GHSaiMo/homebrew-tap)
#   HOMEBREW_TAP_TOKEN  Optional PAT with Contents: Read & Write on target repo
#                       (used in GitHub Actions; locally falls back to SSH/gh auth)
#   DRY_RUN=1           Print generated Formula/mgy.rb to stdout without pushing

set -euo pipefail

TAG="${1:-}"
CHECKSUMS_FILE="${2:-}"
TAP_REPO="${HOMEBREW_TAP_REPO:-GHSaiMo/homebrew-tap}"
SOURCE_REPO="GHSaiMo/antigravity-mobile"

if [ -z "$TAG" ]; then
  echo "Usage: $0 <tag> [checksums.txt]" >&2
  exit 1
fi

if [[ "$TAG" != v* ]]; then
  TAG="v${TAG}"
fi
VERSION="${TAG#v}"
if ! [[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+([+-][0-9A-Za-z.-]+)?$ ]]; then
  echo "Error: invalid SemVer tag/version: ${TAG}" >&2
  exit 1
fi

TMP_DIR="$(mktemp -d /tmp/mgy-homebrew-tap-XXXXXX)"
trap 'rm -rf "$TMP_DIR"' EXIT

if [ -z "$CHECKSUMS_FILE" ]; then
  CHECKSUMS_FILE="$TMP_DIR/checksums.txt"
  echo "Downloading checksums.txt for ${TAG} from ${SOURCE_REPO}..." >&2
  if command -v gh >/dev/null 2>&1; then
    gh release download "$TAG" --repo "$SOURCE_REPO" -p checksums.txt -O "$CHECKSUMS_FILE"
  else
    curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 "https://github.com/${SOURCE_REPO}/releases/download/${TAG}/checksums.txt" -o "$CHECKSUMS_FILE"
  fi
fi

if [ ! -s "$CHECKSUMS_FILE" ]; then
  echo "Error: checksums file is missing or empty: $CHECKSUMS_FILE" >&2
  exit 1
fi

lookup_sha() {
  local asset="$1"
  local sha
  sha="$(awk -v f="$asset" '
    NF >= 2 && $1 ~ /^[0-9a-fA-F]{64}$/ {
      name = $2
      sub(/^\*/, "", name)
      sub(/^\.\//, "", name)
      sub(/^.*\//, "", name)
      if (name == f) {
        print tolower($1)
        exit
      }
    }
  ' "$CHECKSUMS_FILE")"
  if [ -z "$sha" ] || ! [[ "$sha" =~ ^[0-9a-f]{64}$ ]]; then
    echo "Error: valid SHA-256 for ${asset} not found in ${CHECKSUMS_FILE}" >&2
    exit 1
  fi
  printf '%s' "$sha"
}

SHA_DARWIN_ARM64="$(lookup_sha "multigravity-darwin-arm64.tar.gz")"
SHA_DARWIN_AMD64="$(lookup_sha "multigravity-darwin-amd64.tar.gz")"
SHA_LINUX_ARM64="$(lookup_sha "multigravity-linux-arm64.tar.gz")"
SHA_LINUX_AMD64="$(lookup_sha "multigravity-linux-amd64.tar.gz")"

FORMULA_OUT="$TMP_DIR/mgy.rb"
cat > "$FORMULA_OUT" <<EOF
class Mgy < Formula
  desc "Open-source local E2EE gateway for Multigravity (Google Antigravity mobile companion)"
  homepage "https://multigravity.app/"
  version "${VERSION}"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/${SOURCE_REPO}/releases/download/v#{version}/multigravity-darwin-arm64.tar.gz"
      sha256 "${SHA_DARWIN_ARM64}"
    end
    on_intel do
      url "https://github.com/${SOURCE_REPO}/releases/download/v#{version}/multigravity-darwin-amd64.tar.gz"
      sha256 "${SHA_DARWIN_AMD64}"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/${SOURCE_REPO}/releases/download/v#{version}/multigravity-linux-arm64.tar.gz"
      sha256 "${SHA_LINUX_ARM64}"
    end
    on_intel do
      url "https://github.com/${SOURCE_REPO}/releases/download/v#{version}/multigravity-linux-amd64.tar.gz"
      sha256 "${SHA_LINUX_AMD64}"
    end
  end

  def install
    bin.install "mgy"
  end

  def caveats
    <<~EOS
      For a new installation, start the gateway in a private terminal:
        mgy

      Already running? Check status and pair locally (keep the code private):
        mgy service status
        mgy pair

      For auto-start, stop the foreground process first, then run:
        mgy service install

      Upgrade later with Homebrew:
        brew upgrade mgy

      Mobile apps & documentation:
        https://multigravity.app/
    EOS
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/mgy --version")
  end
end
EOF

if [ "${DRY_RUN:-0}" = "1" ]; then
  cat "$FORMULA_OUT"
  exit 0
fi

run_git_auth() {
  if [ -n "${HOMEBREW_TAP_TOKEN:-}" ]; then
    local auth_b64
    auth_b64="$(printf 'x-access-token:%s' "$HOMEBREW_TAP_TOKEN" | base64 | tr -d '\n')"
    GIT_CONFIG_COUNT=1 \
    GIT_CONFIG_KEY_0="http.https://github.com/.extraheader" \
    GIT_CONFIG_VALUE_0="AUTHORIZATION: basic ${auth_b64}" \
    git "$@"
  else
    git "$@"
  fi
}

if [ -n "${HOMEBREW_TAP_TOKEN:-}" ]; then
  CLONE_URL="https://github.com/${TAP_REPO}.git"
else
  CLONE_URL="git@github.com:${TAP_REPO}.git"
fi

echo "Cloning ${TAP_REPO}..."
run_git_auth clone --depth 1 "$CLONE_URL" "$TMP_DIR/tap"
mkdir -p "$TMP_DIR/tap/Formula"
cp "$FORMULA_OUT" "$TMP_DIR/tap/Formula/mgy.rb"

cd "$TMP_DIR/tap"
if git diff --quiet && [ -z "$(git status --porcelain Formula/mgy.rb)" ]; then
  echo "Formula/mgy.rb is already up to date for ${TAG}."
  exit 0
fi

if [ -z "$(git config user.name || true)" ]; then
  git config user.name "github-actions[bot]"
fi
if [ -z "$(git config user.email || true)" ]; then
  git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
fi

git add Formula/mgy.rb
git commit -m "chore(mgy): update formula to ${TAG}"
run_git_auth push origin HEAD:main
echo "✅ Updated ${TAP_REPO} Formula/mgy.rb to ${TAG}"
