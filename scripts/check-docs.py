#!/usr/bin/env python3
"""Check localized documentation and optionally a local website checkout, without network access."""
import argparse
from collections import Counter
from datetime import date
import hashlib
import json
from pathlib import Path
import re
import sys
from urllib.parse import unquote, urlsplit
import unicodedata

sys.dont_write_bytecode = True
from release_assets import asset_names


ROOT = Path(__file__).resolve().parents[1]
FACTS = json.loads((ROOT / "docs/distribution.json").read_text(encoding="utf-8"))
STABLE = FACTS["stable"]
RELEASES = "https://github.com/GHSaiMo/antigravity-mobile/releases/"
BETA = RELEASES + "tag/" + FACTS["beta_tag"]
SOURCE = "https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/"
INSTALL = "curl -fsSL " + SOURCE + "install.sh | bash"
GUIDES = ("", "_en", "_ja", "_tr", "_zh_hant")
# Keep the availability condition in the same sentence as the optional artifact.
CONDITIONS = {
    "en": "only if", "zh": "仅当", "zh-hant": "只有", "ja": "場合のみ",
    "tr": "Yalnızca", "vi": "Chỉ", "ko": "경우에만", "pt-br": "só",
    "ru": "только если", "es": "solo", "de": "nur", "fr": "uniquement si",
    "id": "hanya", "th": "เฉพาะ", "it": "solo se", "pl": "tylko",
    "ar": "إلا إذا", "uk": "лише якщо", "he": "רק אם", "ms": "hanya",
}
ERRORS = []
COUNTS = Counter()


def require(condition, path, message):
    if not condition:
        ERRORS.append(f"{path}: {message}")


def read(path):
    file = ROOT / path
    require(file.is_file(), path, "missing file")
    return file.read_text(encoding="utf-8") if file.is_file() else ""


def contains(path, text, *strings):
    for item in strings:
        require(item in text, path, f"missing {item!r}")


def slug(title):
    # GitHub preserves hyphens, underscores and repeated spaces in heading anchors.
    title = re.sub(r"\[([^]]+)\]\([^)]+\)|<[^>]+>", r"\1", title.lower().strip())
    return "".join(c for c in title if c in "-_ " or unicodedata.category(c)[0] in "LNM").replace(" ", "-")


def links(path, text, headings=False):
    body = re.sub(r"^```.*?^```[ \t]*$", "", text, flags=re.M | re.S)
    body = re.sub(r"`[^`\n]+`", "", body)
    refs = re.findall(r"""(?:\]\(|(?:src|href)=["'])([^"'\s)]+)""", body)
    for ref in refs:
        parsed = urlsplit(ref)
        if parsed.scheme or parsed.netloc:
            continue
        target = (ROOT / path).parent / unquote(parsed.path) if parsed.path else ROOT / path
        target = target.resolve()
        if ROOT not in target.parents and target != ROOT:
            require(False, path, f"path outside repository {ref}")
            continue
        require(target.exists(), path, f"missing local link {ref}")
        COUNTS["local links"] += 1
        if parsed.path.startswith("images/"):
            COUNTS["image references"] += 1
        if parsed.fragment and target.is_file() and target.suffix == ".md" and (headings or not parsed.path):
            dest = target.read_text(encoding="utf-8")
            anchors = set(re.findall(r'\b(?:id|name)="([^"]+)"', dest))
            anchors.update(slug(t) for t in re.findall(r"^#+ (.+)$", dest, re.M))
            require(unquote(parsed.fragment) in anchors, path, f"missing anchor {ref}")
            COUNTS["anchors"] += 1
    require(text.count("<details") == text.count("</details>"), path, "unbalanced details")
    require(len(re.findall(r"^ *```", text, re.M)) % 2 == 0, path, "unclosed code fence")


def filename(lang):
    return "README" + ("" if lang == "en" else "_" + lang.replace("-", "_").upper()) + ".md"


def common(path, text):
    for pattern in (
        r"MGY_(?:CHANNEL|LANG)=[^\s]+[ \t]+(?:curl|wget)\b",
        r"install\.ps1\s*\|\s*(?:iex|Invoke-Expression)\b",
        r"ghfast\.top/.+?[\|]\s*(?:bash|iex)",
        r"(?:uninstall\.sh\s*\|\s*bash|uninstall\.ps1\s*\|\s*iex)",
        r"E2EE\s+v2\b", r"English[- ]only UI|仅支持英文|仅英文界面|純英文|纯英文",
        r"zero (?:OAuth exposure|credential access)|never (?:exposes or )?extracts Google",
        r"100% (?:local inference|locally executed)|所有模型调用.{0,8}100%",
        r"\{\{\s*(?:version|lang|stable)\s*\}\}|__(?:VERSION|LANG|STABLE)__",
    ):
        match = re.search(pattern, text, re.I)
        if match:
            require(False, path, f"obsolete or unsafe example {match[0]!r}")


def check_ipa(path, text, lang):
    lines = [line for line in text.splitlines() if ".ipa" in line.lower()]
    require(len(lines) == 1, path, "expected one conditional IPA note")
    for line in lines:
        contains(path, line, "Beta", "Assets", "`*-unsigned.ipa`", "APNs")
        require(CONDITIONS[lang].casefold() in line.casefold(), path, "IPA availability needs a condition")
        require(line.count(".ipa") == 1, path, "extra IPA filename")


def check_install(path, text):
    contains(path, text, INSTALL + "\n", INSTALL + " -s -- --beta\n", r".\install.ps1 -Beta",
             "brew install GHSaiMo/tap/mgy", "brew upgrade mgy", "brew uninstall mgy",
             "winget install GHSaiMo.Multigravity", "winget upgrade GHSaiMo.Multigravity",
             "winget uninstall GHSaiMo.Multigravity", "mgy update --beta",
             "mgy service status", "mgy pair", "mgy service uninstall",
             "--keep-config --keep-cf", "-KeepConfig -KeepCloudflared")
    before, _, _ = text.partition("uninstall.sh")
    require("mgy service uninstall" in before and "cloudflared" in before, path, "warn before removal commands")
    require(not re.search(r"(?m)^(?:rm -rf ~/.multigravity|pkill -f mgy)", text), path, "unsafe test cleanup")


def install_guide_name(lang):
    return "installation_and_testing_guide" + ("" if lang == "zh" else "_" + lang.replace("-", "_")) + ".md"


def check_readme(lang, all_pages):
    path = filename(lang)
    text = read(path)
    links(path, text, headings=True)
    common(path, text)
    check_ipa(path, text, lang)
    check_install(path, text)
    nav, _, body = text.partition("</p>")
    expected = all_pages - {path}
    actual = re.findall(r'href="(README[^"]*\.md)"', nav)
    require(Counter(actual) == Counter(expected), path, "language navigation is incomplete or duplicated")
    intro = body.partition("## ")[0]
    contains(path, intro, STABLE, RELEASES + "latest", FACTS["app_store"], FACTS["google_play"],
             FACTS["testflight"], *FACTS["platforms"],
             "https://multigravity.app/" + ("" if lang == "en" else lang + ".html"))
    require(re.findall(r"\bv\d+\.\d+\.\d+(?:-[\w.-]+)?", intro) == [STABLE],
            path, "unexpected version in the opening")
    require(0 < text.find("/hero.jpg") < text.find("https://multigravity.app/install.md") < text.find(INSTALL),
            path, "put hero artwork and AI agent install prompt above shell installation")
    require(0 < text.find(INSTALL) < text.find("brew install GHSaiMo/tap/mgy") < text.find("winget install GHSaiMo.Multigravity") < text.find("<details>"),
            path, "put shell installation before optional Homebrew/WinGet and before the gallery")
    contains(path, text, "](docs/" + install_guide_name(lang) + ")")
    require(len(re.findall(r"^https://github\.com/user-attachments/assets/[\w-]+$", text, re.M)) == 1,
            path, "missing or duplicate demo video")
    images = re.findall(r'src="images/([^"]+)"', text)
    localized = [ref for ref in images if ref.startswith(lang.replace("-", "_") + "/")]
    require(len(set(localized)) == 17, path, "check localized artwork, hero and foldable gallery")
    current = re.sub(r"^> .*Demo Mode · .+$", "", body.split('<a id="community-ecosystem"')[0], flags=re.M)
    require(not re.search(r"(?i)Antigravity.{0,12}2\.\d+\.\d+|\b(?:174|177)\b|(?:50|200)\s*MB", current),
            path, "stale feature version, coverage or upload limit")
    contains(path, current, "mgy-e2ee-v1", "MGY_PUSH_REDACT=1", "OAuth", "200 MiB", "64 MiB",
             "dataSync", "FCM", "WebRTC", "Android 14+", "iPadOS 26+", "Gemini Enterprise",
             "ARM64", "x86_64", "Windows x64", "checksums.txt",
             "docs/README.md", "CONTRIBUTING.md", "go test ./...", "docs/ls_rpc_integration_notes.md",
             "Go " + go_version(), BETA, FACTS["comparison_reviewed"])
    for part in ("mobile/overview", "mobile/workflows", "remote-control", "settings"):
        contains(path, current, "https://antigravity.google/docs/" + part + "/")
    for policy in ("SECURITY.md", "PRIVACY.md"):
        require(current.count("](" + policy + ")") >= 2, path, "link " + policy + " near setup and FAQ")
    for url in re.findall(r'https://(?:apps\.apple\.com|play\.google\.com|testflight\.apple\.com)/[^)\s">]+', text):
        require(url in (FACTS["app_store"], FACTS["google_play"], FACTS["testflight"]), path, f"store URL {url}")
    COUNTS["languages"] += 1


def go_version():
    return re.search(r"^go ([\d.]+)$", read("go.mod"), re.M)[1]


def check_platforms():
    gradle = "android/app/build.gradle.kts"
    android = read(gradle)
    # API 26 corresponds to Android 8.0. Review device requirements when this changes.
    require(re.findall(r"^\s*minSdk\s*=\s*(\d+)", android, re.M) == ["26"],
            gradle, "review the documented Android minimum")
    apps = re.findall(r'^\s*applicationId\s*=\s*"([^"]+)"', android, re.M)
    require(apps == ["com.antigravity.mobile", "com.ghsaimo.multigravity"], gradle,
            "review the Direct and Play package IDs")
    if len(apps) == 2:
        require(FACTS["google_play"] == "https://play.google.com/store/apps/details?id=" + apps[1],
                "docs/distribution.json", "wrong Google Play package")
    project = "ios/Multigravity.xcodeproj/project.pbxproj"
    settings = read(project)
    for platform, label in (("IPHONEOS", "iOS"), ("WATCHOS", "watchOS")):
        versions = set(re.findall(platform + r"_DEPLOYMENT_TARGET = ([\d.]+);", settings))
        require(len(versions) == 1, project, f"review {label} deployment targets")
        for version in versions:
            require(label + " " + version.removesuffix(".0") + "+" in FACTS["platforms"],
                    project, f"{label} minimum differs from the documentation")
    require("Android 8.0+" in FACTS["platforms"], gradle, "wrong minimum in distribution.json")


def check_snapshot():
    path = "internal/proxy/testdata/ls_rpc_methods.txt"
    text = read(path)
    header = re.search(r"^# generated: (\S+) ide_version: (\S+) count: (\d+)$", text, re.M)
    require(header, path, "invalid snapshot header")
    if not header:
        return
    stamp, version, count = header.groups()
    methods = [s for s in text.splitlines() if s and not s.startswith("#")]
    require(len(methods) == len(set(methods)) == int(count), path, "RPC count or duplicates")
    for doc in ("docs/README.md", "docs/ls_rpc_integration_notes.md"):
        intro = read(doc).split("\n## ", 1)[0]
        contains(doc, intro, stamp, "`" + version + "`", count + " methods")
    COUNTS["RPCs"] = len(methods)


def check_guides():
    for path in ["README_EN.md", "docs/README.md", "docs/distribution.md", "PRIVACY.md", "SECURITY.md",
                 "android/docs/build_environment.md", "skills/multigravity-setup/SKILL.md"]:
        text = read(path)
        links(path, text, headings=True)
        common(path, text)
    contains("README_EN.md", read("README_EN.md"), "](README.md)")
    check_ipa("docs/distribution.md", read("docs/distribution.md"), "en")
    contains("docs/README.md", read("docs/README.md"), STABLE, BETA, FACTS["winget_package"], FACTS["winget_pr"])
    expected_assets = set(asset_names(STABLE))
    for lang in FACTS["languages"]:
        path = "docs/" + install_guide_name(lang)
        text = read(path)
        common(path, text)
        links(path, text, headings=True)
        contains(path, text.split("\n---\n")[0], STABLE)
        check_ipa(path, text, lang)
        check_install(path, text)
        contains(path, text, "https://multigravity.app/install.md", "main.Version=", "git describe", "Go " + go_version())
        actual = set(re.findall(r"^\| `([^`]+(?:\.ipa|\.apk|\.tar\.gz|\.zip)|checksums\.txt)` \|", text, re.M))
        require(expected_assets == actual, path, f"wrong Stable table: {expected_assets ^ actual}")
        contains("docs/README.md", read("docs/README.md"), "(" + install_guide_name(lang) + ")")
        COUNTS["guides"] += 1
    for suffix, lang in zip(GUIDES, ("zh", "en", "ja", "tr", "zh-hant")):
        for name in ("ios_build", "hub", "self_hosted_relay", "ipv6_direct"):
            path = "docs/" + name + "_guide" + suffix + ".md"
            text = read(path)
            common(path, text)
            links(path, text, headings=True)
            if name in ("hub", "self_hosted_relay"):
                contains(path, text.split("\n---\n")[0], STABLE)
            if name == "ios_build":
                check_ipa(path, text, lang)
                contains(path, text, "iOS 17.0+", "watchOS 11.0+")
            COUNTS["guides"] += 1


def check_templates():
    for path in (".github/release_notes.md", ".github/prerelease_notes.md",
                 "scripts/install.sh", "scripts/install.ps1", ".github/workflows/release.yml"):
        text = read(path)
        common(path, text)
        if path.endswith("_notes.md"):
            if path.endswith("/release_notes.md"):
                contains(path, text.splitlines()[0], STABLE)
            for line in text.splitlines():
                if ".ipa" in line:
                    require("Beta" in line and "Assets" in line and
                            ("only if" in line or "仅当" in line) and "`*-unsigned.ipa`" in line,
                            path, "do not promise an IPA in static notes")
        elif path.endswith("release.yml"):
            contains(path, text, INSTALL + " -s -- --beta", "scripts/release_assets.py", "--verify-remote")
            validation = text.find("python3 scripts/release_assets.py")
            cleanup = text.find("gh release delete-asset")
            upload = text.find("uses: softprops/action-gh-release@")
            require(0 < validation < cleanup < upload < text.find("--verify-remote"),
                    path, "check assets before cleanup and recheck digests after publishing")


def check_website(folder):
    """Compare local checkouts. No scripts from the other checkout are executed."""
    path = folder / "product.json"
    product = json.loads(path.read_text(encoding="utf-8"))
    require("v" + product["version"] == STABLE, path, "stable release drift")
    require(product["suitability"]["reviewed"] == FACTS["comparison_reviewed"], path, "review date drift")
    downloads = product["urls"]["downloads"]
    for key, url in (("iosAppStore", FACTS["app_store"]), ("androidGooglePlay", FACTS["google_play"]),
                     ("iosTestFlight", FACTS["testflight"]), ("rollingBeta", BETA),
                     ("androidApkReleases", RELEASES + "latest")):
        require(downloads.get(key) == url, path, f"download URL drift: {key}")
    skill = (ROOT / "skills/multigravity-setup/SKILL.md").read_bytes()
    index = folder / ".well-known/agent-skills"
    for f in (folder / "install.md", index / "multigravity-setup/SKILL.md"):
        require(f.read_bytes() == skill, f, "setup guide differs from the main repository")
    entries = json.loads((index / "index.json").read_text(encoding="utf-8"))["skills"]
    digests = [s["digest"] for s in entries if s["name"] == "multigravity-setup"]
    require(digests == ["sha256:" + hashlib.sha256(skill).hexdigest()], index, "stale setup digest")
    for lang in FACTS["languages"]:
        page = folder / "md" / (("index" if lang == "en" else lang) + ".md")
        markdown = page.read_text(encoding="utf-8").replace("`", "")
        source = re.sub(r'</?code(?: dir="ltr")?>', '', read(filename(lang))).replace("`", "")
        for marker in ("*-unsigned.ipa", "MGY_PUSH_REDACT=1", "200 MiB", "OAuth"):
            line = next((s for s in source.splitlines() if marker in s), "")
            statement = line.removeprefix("- **iOS** · ").split(" [", 1)[0].strip()
            require(statement and statement in markdown, page, f"README text drift near {marker}")
        COUNTS["website locales"] += 1


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--website", type=Path, help="also check the Multigravity website checkout")
    args = parser.parse_args()
    langs = FACTS["languages"]
    require(len(langs) == 20 and set(langs) == set(CONDITIONS), "docs/distribution.json", "unexpected languages")
    date.fromisoformat(FACTS["comparison_reviewed"])
    pages = {filename(lang) for lang in langs}
    require({p.name for p in ROOT.glob("README*.md")} == pages | {"README_EN.md"}, "README", "unexpected files")
    for lang in langs:
        check_readme(lang, pages)
    check_platforms()
    check_snapshot()
    check_guides()
    check_templates()
    if args.website:
        check_website(args.website)
    if ERRORS:
        print("\n".join(ERRORS), file=sys.stderr)
        return 1
    print(", ".join(f"{n} {label}" for label, n in COUNTS.items()))
    return 0


if __name__ == "__main__":
    sys.exit(main())
