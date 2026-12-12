#!/usr/bin/env bash
# Publish or update GHSaiMo.Multigravity manifests in microsoft/winget-pkgs
# for a given release tag using the GitHub REST & Git Data APIs (zero full clone).
#
# Usage:
#   ./scripts/update-winget-pkgs.sh v1.3.0 [path/to/checksums.txt]
#
# Environment variables:
#   WINGET_PKGS_REPO   Upstream repo (default: microsoft/winget-pkgs)
#   WINGET_FORK_OWNER  GitHub user/org holding the winget-pkgs fork (default: GHSaiMo)
#   WINGET_TOKEN       GitHub PAT with public_repo scope (required in GitHub Actions;
#                      locally falls back to `gh auth token`)
#   RELEASE_DATE       Optional YYYY-MM-DD override (defaults to release published_at UTC date)
#   DRY_RUN=1          Print generated manifests to stdout without calling GitHub write APIs

set -euo pipefail

TAG="${1:-}"
CHECKSUMS_FILE="${2:-}"
UPSTREAM_REPO="${WINGET_PKGS_REPO:-microsoft/winget-pkgs}"
FORK_OWNER="${WINGET_FORK_OWNER:-GHSaiMo}"
SOURCE_REPO="GHSaiMo/antigravity-mobile"
PACKAGE_ID="GHSaiMo.Multigravity"
MANIFEST_VERSION="1.28.0"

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

TMP_DIR="$(mktemp -d /tmp/mgy-winget-pkgs-XXXXXX)"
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

SHA_WIN_AMD64="$(awk '
  NF >= 2 && $1 ~ /^[0-9a-fA-F]{64}$/ {
    name = $2
    sub(/^\*/, "", name)
    sub(/^\.\//, "", name)
    sub(/^.*\//, "", name)
    if (name == "multigravity-windows-amd64.zip") {
      print toupper($1)
      exit
    }
  }
' "$CHECKSUMS_FILE")"
if [ -z "$SHA_WIN_AMD64" ] || ! [[ "$SHA_WIN_AMD64" =~ ^[0-9A-F]{64}$ ]]; then
  echo "Error: valid SHA-256 for multigravity-windows-amd64.zip not found in ${CHECKSUMS_FILE}" >&2
  exit 1
fi

TOKEN="${WINGET_TOKEN:-}"
if [ -z "$TOKEN" ] && [ "${DRY_RUN:-0}" != "1" ] && command -v gh >/dev/null 2>&1; then
  TOKEN="$(gh auth token 2>/dev/null || true)"
fi
if [ -z "$TOKEN" ] && [ "${DRY_RUN:-0}" != "1" ]; then
  echo "Error: WINGET_TOKEN is not set and \`gh auth token\` is unavailable." >&2
  exit 1
fi

export TAG VERSION UPSTREAM_REPO FORK_OWNER SOURCE_REPO PACKAGE_ID MANIFEST_VERSION SHA_WIN_AMD64 TOKEN
export DRY_RUN="${DRY_RUN:-0}"
export RELEASE_DATE="${RELEASE_DATE:-}"

python3 - <<'PY'
import base64
import datetime
import json
import os
import sys
import time
import urllib.error
import urllib.request

TAG = os.environ["TAG"]
VERSION = os.environ["VERSION"]
UPSTREAM_REPO = os.environ["UPSTREAM_REPO"]
FORK_OWNER = os.environ["FORK_OWNER"]
SOURCE_REPO = os.environ["SOURCE_REPO"]
PACKAGE_ID = os.environ["PACKAGE_ID"]
MANIFEST_VERSION = os.environ["MANIFEST_VERSION"]
SHA_WIN_AMD64 = os.environ["SHA_WIN_AMD64"]
TOKEN = os.environ.get("TOKEN", "")
DRY_RUN = os.environ.get("DRY_RUN", "0") == "1"
RELEASE_DATE = os.environ.get("RELEASE_DATE", "").strip()

UPSTREAM_NAME = UPSTREAM_REPO.split("/", 1)[1]
FORK_REPO = f"{FORK_OWNER}/{UPSTREAM_NAME}"
INSTALLER_URL = f"https://github.com/{SOURCE_REPO}/releases/download/{TAG}/multigravity-windows-amd64.zip"
RELEASE_NOTES_URL = f"https://github.com/{SOURCE_REPO}/releases/tag/{TAG}"

def gh_req(method, path, payload=None, allow_status=()):
    url = f"https://api.github.com{path}"
    headers = {
        "Accept": "application/vnd.github+json",
        "User-Agent": "multigravity-winget-sync",
        "X-GitHub-Api-Version": "2022-11-28",
    }
    if TOKEN:
        headers["Authorization"] = f"Bearer {TOKEN}"
    data = None
    if payload is not None:
        data = json.dumps(payload).encode("utf-8")
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            raw = resp.read().decode("utf-8")
            return resp.status, (json.loads(raw) if raw.strip() else {})
    except urllib.error.HTTPError as e:
        raw = e.read().decode("utf-8", errors="replace")
        if e.code in allow_status:
            try:
                return e.code, json.loads(raw)
            except Exception:
                return e.code, {"message": raw}
        raise RuntimeError(f"GitHub API {method} {path} failed ({e.code}): {raw}") from e

if not RELEASE_DATE:
    st, rel = gh_req("GET", f"/repos/{SOURCE_REPO}/releases/tags/{TAG}", allow_status=(404,))
    pub = rel.get("published_at") if st == 200 and isinstance(rel, dict) else ""
    if pub and len(pub) >= 10:
        RELEASE_DATE = pub[:10]
    else:
        RELEASE_DATE = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%d")

MANIFEST_DIR = f"manifests/g/GHSaiMo/Multigravity/{VERSION}"
FILES = {
    f"{MANIFEST_DIR}/{PACKAGE_ID}.yaml": (
        f"# yaml-language-server: $schema=https://aka.ms/winget-manifest.version.{MANIFEST_VERSION}.schema.json\n"
        f"\n"
        f"PackageIdentifier: {PACKAGE_ID}\n"
        f"PackageVersion: {VERSION}\n"
        f"DefaultLocale: en-US\n"
        f"ManifestType: version\n"
        f"ManifestVersion: {MANIFEST_VERSION}\n"
    ),
    f"{MANIFEST_DIR}/{PACKAGE_ID}.installer.yaml": (
        f"# yaml-language-server: $schema=https://aka.ms/winget-manifest.installer.{MANIFEST_VERSION}.schema.json\n"
        f"\n"
        f"PackageIdentifier: {PACKAGE_ID}\n"
        f"PackageVersion: {VERSION}\n"
        f"InstallerType: zip\n"
        f"NestedInstallerType: portable\n"
        f"NestedInstallerFiles:\n"
        f"- RelativeFilePath: mgy.exe\n"
        f"  PortableCommandAlias: mgy\n"
        f"ReleaseDate: {RELEASE_DATE}\n"
        f"Installers:\n"
        f"- Architecture: x64\n"
        f"  InstallerUrl: {INSTALLER_URL}\n"
        f"  InstallerSha256: {SHA_WIN_AMD64}\n"
        f"ManifestType: installer\n"
        f"ManifestVersion: {MANIFEST_VERSION}\n"
    ),
    f"{MANIFEST_DIR}/{PACKAGE_ID}.locale.en-US.yaml": (
        f"# yaml-language-server: $schema=https://aka.ms/winget-manifest.defaultLocale.{MANIFEST_VERSION}.schema.json\n"
        f"\n"
        f"PackageIdentifier: {PACKAGE_ID}\n"
        f"PackageVersion: {VERSION}\n"
        f"PackageLocale: en-US\n"
        f"Publisher: GHSaiMo\n"
        f"PublisherUrl: https://multigravity.app\n"
        f"PublisherSupportUrl: https://github.com/{SOURCE_REPO}/issues\n"
        f"PrivacyUrl: https://multigravity.app/privacy.html\n"
        f"Author: Jiuzhen Tao\n"
        f"PackageName: Multigravity\n"
        f"PackageUrl: https://multigravity.app\n"
        f"License: MIT\n"
        f"LicenseUrl: https://github.com/{SOURCE_REPO}/blob/main/LICENSE\n"
        f"Copyright: Copyright (c) 2026 Jiuzhen Tao\n"
        f"CopyrightUrl: https://github.com/{SOURCE_REPO}/blob/main/LICENSE\n"
        f"ShortDescription: Open-source local E2EE gateway for Multigravity (Google Antigravity mobile companion)\n"
        f"Description: Multigravity (mgy) is an open-source local Go gateway that connects your local Google Antigravity IDE or CLI sessions to native iOS, Android, and Web clients over LAN or a zero-knowledge end-to-end encrypted relay, with APNs lock-screen approvals, Live Activities, and multi-account quota monitoring.\n"
        f"Moniker: mgy\n"
        f"Tags:\n"
        f"- ai\n"
        f"- antigravity\n"
        f"- cli\n"
        f"- coding-agent\n"
        f"- e2ee\n"
        f"- gateway\n"
        f"- go\n"
        f"- mobile\n"
        f"- remote\n"
        f"ReleaseNotesUrl: {RELEASE_NOTES_URL}\n"
        f"ManifestType: defaultLocale\n"
        f"ManifestVersion: {MANIFEST_VERSION}\n"
    ),
}

if DRY_RUN:
    for path, content in FILES.items():
        print(f"=== {path} ===")
        print(content, end="")
    sys.exit(0)

# 1. Check whether this exact version is already published in upstream winget-pkgs
st_ver, _ = gh_req("GET", f"/repos/{UPSTREAM_REPO}/contents/{MANIFEST_DIR}", allow_status=(404,))
if st_ver == 200:
    print(f"WinGet manifest {PACKAGE_ID} {VERSION} already exists in {UPSTREAM_REPO}; skipping.")
    sys.exit(0)

st_pkg, _ = gh_req("GET", f"/repos/{UPSTREAM_REPO}/contents/manifests/g/GHSaiMo/Multigravity", allow_status=(404,))
is_new_package = (st_pkg == 404)
pr_prefix = "New package" if is_new_package else "New version"
pr_title = f"{pr_prefix}: {PACKAGE_ID} version {VERSION}"
branch_name = f"multigravity-{VERSION}"

# 2. Check for an existing open PR for this branch to stay idempotent
_, open_prs = gh_req("GET", f"/repos/{UPSTREAM_REPO}/pulls?state=open&head={FORK_OWNER}:{branch_name}")
existing_pr = open_prs[0] if isinstance(open_prs, list) and open_prs else None

# 3. Ensure fork exists and sync its default branch with upstream
_, upstream_info = gh_req("GET", f"/repos/{UPSTREAM_REPO}")
default_branch = upstream_info["default_branch"]

st_fork, _ = gh_req("GET", f"/repos/{FORK_REPO}", allow_status=(404,))
if st_fork == 404:
    print(f"Creating fork {FORK_REPO} from {UPSTREAM_REPO}...", file=sys.stderr)
    gh_req("POST", f"/repos/{UPSTREAM_REPO}/forks", {"default_branch_only": True})
    for _ in range(30):
        time.sleep(2)
        st_check, _ = gh_req("GET", f"/repos/{FORK_REPO}/git/ref/heads/{default_branch}", allow_status=(404, 409))
        if st_check == 200:
            break
    else:
        raise RuntimeError(f"Timed out waiting for fork {FORK_REPO} to initialize")

gh_req(
    "POST",
    f"/repos/{FORK_REPO}/merge-upstream",
    {"branch": default_branch},
    allow_status=(200, 409, 422),
)

_, base_ref = gh_req("GET", f"/repos/{FORK_REPO}/git/ref/heads/{default_branch}")
base_commit_sha = base_ref["object"]["sha"]
_, base_commit = gh_req("GET", f"/repos/{FORK_REPO}/git/commits/{base_commit_sha}")
base_tree_sha = base_commit["tree"]["sha"]

# 4. Create blobs, tree, commit, and branch on fork purely via Git Data API
tree_entries = []
for path, content in FILES.items():
    _, blob = gh_req(
        "POST",
        f"/repos/{FORK_REPO}/git/blobs",
        {"content": base64.b64encode(content.encode("utf-8")).decode("ascii"), "encoding": "base64"},
    )
    tree_entries.append({
        "path": path,
        "mode": "100644",
        "type": "blob",
        "sha": blob["sha"],
    })

_, new_tree = gh_req(
    "POST",
    f"/repos/{FORK_REPO}/git/trees",
    {"base_tree": base_tree_sha, "tree": tree_entries},
)

_, new_commit = gh_req(
    "POST",
    f"/repos/{FORK_REPO}/git/commits",
    {
        "message": pr_title,
        "tree": new_tree["sha"],
        "parents": [base_commit_sha],
    },
)

st_branch, _ = gh_req("GET", f"/repos/{FORK_REPO}/git/ref/heads/{branch_name}", allow_status=(404,))
if st_branch == 200:
    gh_req(
        "PATCH",
        f"/repos/{FORK_REPO}/git/refs/heads/{branch_name}",
        {"sha": new_commit["sha"], "force": True},
    )
else:
    gh_req(
        "POST",
        f"/repos/{FORK_REPO}/git/refs",
        {"ref": f"refs/heads/{branch_name}", "sha": new_commit["sha"]},
    )

if existing_pr:
    print(f"✅ Updated existing WinGet PR: {existing_pr['html_url']}")
    sys.exit(0)

pr_body = f"""## 📖 Description
{pr_prefix} manifest for **{PACKAGE_ID}** (`v{VERSION}`) — open-source (MIT) local Go gateway (`mgy`) for Multigravity, the native mobile companion for Google Antigravity.

- Release: {RELEASE_NOTES_URL}
- Asset: {INSTALLER_URL}
- SHA-256: `{SHA_WIN_AMD64}`
- Portable command alias: `mgy`

## 📦 Manifest Checklist

- [x] Checked that there aren't other open pull requests for the same manifest update/change
- [x] This PR only modifies one (1) manifest
- [x] Manifest conforms to the {MANIFEST_VERSION} schema
"""

_, created_pr = gh_req(
    "POST",
    f"/repos/{UPSTREAM_REPO}/pulls",
    {
        "title": pr_title,
        "head": f"{FORK_OWNER}:{branch_name}",
        "base": default_branch,
        "body": pr_body,
    },
)
print(f"✅ Opened WinGet PR: {created_pr['html_url']}")
PY
