#!/usr/bin/env python3
"""Validate local uploads before publishing and check GitHub's reported assets afterwards."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import sys
import time
from urllib.error import URLError
from urllib.request import Request, urlopen


ROOT = Path(__file__).resolve().parents[1]
REPO = "GHSaiMo/antigravity-mobile"
VERSION = r"v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?"


def asset_names(tag, beta=False, ipa=False):
    files = {f"Multigravity-{tag}.apk", "checksums.txt", "multigravity-windows-amd64.zip"}
    for system in ("linux", "darwin"):
        for arch in ("amd64", "arm64"):
            files.add(f"multigravity-{system}-{arch}.tar.gz")
    files.add("multigravity-darwin-universal.tar.gz")
    if beta:
        files.add("version.txt")
    if ipa:
        files.add(f"Multigravity-{tag}-unsigned.ipa")
    return files


def validate_version(tag, beta):
    if not re.fullmatch(VERSION, tag) or (not beta and "-" in tag):
        raise ValueError(f"invalid channel/version pair: {tag}, beta={beta}")


def compare(expected, actual):
    if expected != actual:
        raise ValueError(f"missing {sorted(expected - actual)}, unexpected {sorted(actual - expected)}")


def validate_directory(folder, tag, beta, ipa):
    validate_version(tag, beta)
    expected = asset_names(tag, beta, ipa)
    compare(expected, {p.name for p in folder.iterdir()})
    for path in folder.iterdir():
        if path.is_symlink() or not path.is_file() or path.stat().st_size <= 0:
            raise ValueError(f"{path.name}: missing, empty or not a regular file")
    if beta and (folder / "version.txt").read_text().strip() != tag:
        raise ValueError("version.txt does not match the rolling version")
    hashes = {}
    for line in (folder / "checksums.txt").read_text().splitlines():
        match = re.fullmatch(r"([a-f0-9]{64}) [ *](\S+)", line)
        if not match or match[2] in hashes:
            raise ValueError("invalid or duplicate checksum entry")
        hashes[match[2]] = match[1]
    compare(expected - {"checksums.txt"}, set(hashes))
    for name, digest in hashes.items():
        h = hashlib.sha256()
        with (folder / name).open("rb") as stream:
            for block in iter(lambda: stream.read(1024 * 1024), b""):
                h.update(block)
        if h.hexdigest() != digest:
            raise ValueError(f"checksum mismatch for {name}")
    hashes["checksums.txt"] = hashlib.sha256((folder / "checksums.txt").read_bytes()).hexdigest()
    return hashes


def validate_remote(data, tag, beta, ipa, hashes=None):
    validate_version(tag, beta)
    if data["draft"] or data["prerelease"] != beta or data["tag_name"] != ("beta" if beta else tag):
        raise ValueError("unexpected GitHub release channel or draft state")
    assets = {entry["name"]: entry for entry in data["assets"]}
    compare(asset_names(tag, beta, ipa), set(assets))
    if len(assets) != len(data["assets"]):
        raise ValueError("duplicate release assets")
    for name, asset in assets.items():
        if asset["state"] != "uploaded" or asset["size"] < 1:
            raise ValueError(f"{name}: incomplete upload")
        if hashes and asset.get("digest") != "sha256:" + hashes[name]:
            raise ValueError(f"{name}: GitHub digest differs from local file")
    if beta:
        # The workflow writes a trailing LF. Verify the marker without downloading an executable.
        marker = hashlib.sha256((tag + "\n").encode()).hexdigest()
        if assets["version.txt"].get("digest") != "sha256:" + marker:
            raise ValueError("rolling Beta version.txt does not identify this build")
    return assets


def get(url, *, api=False):
    headers = {"User-Agent": "Multigravity-docs-check"}
    if api and os.getenv("GH_TOKEN"):
        headers["Authorization"] = "Bearer " + os.environ["GH_TOKEN"]
    with urlopen(Request(url, headers=headers), timeout=20) as response:
        return response.read().decode("utf-8")


def release(which):
    return json.loads(get(f"https://api.github.com/repos/{REPO}/releases/{which}", api=True))


def check_publication(folder, tag, beta, ipa):
    hashes = validate_directory(folder, tag, beta, ipa)
    print(f"{tag}: verified {len(hashes)} local artifacts, beta={beta}, ipa={ipa}")
    return hashes


def check_live(tag, beta, ipa, hashes):
    selector = "tags/beta" if beta else "latest"
    mismatch = None
    for delay in (0, 3, 8):
        if delay:
            time.sleep(delay)
        try:
            data = release(selector)
            validate_remote(data, tag, beta, ipa, hashes)
            print(f"GitHub {selector}: matched all {len(hashes)} uploads and SHA-256 digests.")
            return
        except (URLError, TimeoutError, json.JSONDecodeError, KeyError) as exc:
            print(f"::warning::GitHub {selector} status unknown ({type(exc).__name__}).")
        except ValueError as exc:
            mismatch = exc
    if mismatch:
        raise mismatch
    print("::warning::Verify publication manually before announcing availability.")


def check_channels():
    """Read-only audit. Distinguish a missing network result from a confirmed mismatch."""
    facts = json.loads((ROOT / "docs/distribution.json").read_text(encoding="utf-8"))
    stable = facts["stable"]
    failures = []
    for beta in (False, True):
        label = "tags/beta" if beta else "latest"
        try:
            data = release(label)
            names = {x["name"] for x in data["assets"]}
            apks = [re.fullmatch(r"Multigravity-(" + VERSION + r")\.apk", x) for x in names]
            versions = [m[1] for m in apks if m]
            if len(versions) != 1:
                raise ValueError("expected one versioned APK")
            tag = versions[0] if beta else stable
            ipa = beta and any(x.endswith(".ipa") for x in names)
            assets = validate_remote(data, tag, beta, ipa)
            print(f"GitHub {label}: {tag}, {len(assets)} uploaded, IPA={ipa}")
            if not beta:
                check_brew(assets, stable)
                check_winget(assets, stable, facts["winget_package"])
        except (URLError, TimeoutError, json.JSONDecodeError, KeyError) as exc:
            print(f"::warning::{label} status unknown ({type(exc).__name__})")
        except ValueError as exc:
            failures.append(f"{label} {exc}")
    if failures:
        raise ValueError(" / ".join(failures))


def check_winget(assets, stable, package_id):
    ver = stable[1:]
    owner, pkg = package_id.split(".", 1)
    url = (f"https://raw.githubusercontent.com/microsoft/winget-pkgs/master/manifests/"
           f"{owner[0].lower()}/{owner}/{pkg}/{ver}/{package_id}.installer.yaml")
    try:
        manifest = get(url)
    except (URLError, TimeoutError) as exc:
        print(f"::warning::WinGet {package_id} {ver} status unknown ({type(exc).__name__})")
        return
    name = "multigravity-windows-amd64.zip"
    match = re.search(r"InstallerSha256:\s*([A-Fa-f0-9]{64})", manifest)
    if not match or assets[name].get("digest") != "sha256:" + match[1].lower():
        raise ValueError(f"WinGet checksum differs for {name}")
    print(f"WinGet {package_id} {stable}: Windows x64 checksum matches GitHub.")


def check_brew(assets, stable):
    try:
        formula = get("https://raw.githubusercontent.com/GHSaiMo/homebrew-tap/main/Formula/mgy.rb")
    except (URLError, TimeoutError) as exc:
        print(f"::warning::Homebrew status unknown ({type(exc).__name__})")
        return
    if f'version "{stable[1:]}"' not in formula:
        print("::warning::Homebrew has not been verified at the documented version yet.")
        return
    for platform in ("darwin", "linux"):
        for arch in ("amd64", "arm64"):
            name = f"multigravity-{platform}-{arch}.tar.gz"
            match = re.search(re.escape(name) + r'"\s+sha256 "([a-f0-9]{64})"', formula)
            if not match or assets[name].get("digest") != "sha256:" + match[1]:
                raise ValueError(f"Homebrew checksum differs for {name}")
    print(f"Homebrew {stable}: all four architecture checksums match GitHub.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--directory", type=Path)
    parser.add_argument("--tag")
    parser.add_argument("--channel", choices=("stable", "beta"))
    parser.add_argument("--ipa", choices=("true", "false"))
    parser.add_argument("--verify-remote", action="store_true")
    parser.add_argument("--channels", action="store_true", help="audit live stable, beta, Homebrew and WinGet status")
    args = parser.parse_args()
    if args.channels:
        check_channels()
        return
    if not all([args.directory, args.tag, args.channel, args.ipa]):
        parser.error("provide --directory, --tag, --channel and --ipa, or use --channels")
    beta, ipa = args.channel == "beta", args.ipa == "true"
    hashes = check_publication(args.directory, args.tag, beta, ipa)
    if args.verify_remote:
        check_live(args.tag, beta, ipa, hashes)


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError) as error:
        sys.exit(str(error))
