#!/usr/bin/env python3
"""Sync localized gesture guide snapshots from the Multigravity website into iOS and Android bundles.

Outputs:
  - ios/Multigravity/Resources/gestures/
  - android/app/src/main/assets/gestures/

Each directory receives:
  - gestures.css
  - gestures.js
  - gestures.html + 19 localized <slug>-gestures.html files
  - gestures-manifest.json (deterministic SHA-256 snapshot digest for verification)

Clients serve these bundled assets purely offline so the guide always matches the installed app version.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import shutil
import sys
from pathlib import Path

LOCALES = [
    "en",
    "zh",
    "zh-hant",
    "ja",
    "tr",
    "vi",
    "ko",
    "pt-br",
    "ru",
    "es",
    "de",
    "fr",
    "id",
    "th",
    "it",
    "pl",
    "ar",
    "uk",
    "he",
    "ms",
]


def html_filename(locale: str) -> str:
    return "gestures.html" if locale == "en" else f"{locale}-gestures.html"


def sync_assets(website_dir: Path, repo_root: Path, check_only: bool) -> int:
    css_src = website_dir / "css" / "gestures.css"
    js_src = website_dir / "js" / "gestures.js"
    required_sources: list[tuple[str, Path]] = [
        ("gestures.css", css_src),
        ("gestures.js", js_src),
    ]
    for loc in LOCALES:
        fname = html_filename(loc)
        required_sources.append((fname, website_dir / fname))

    missing = [str(p) for _, p in required_sources if not p.is_file()]
    if missing:
        print(f"ERROR: missing source files in {website_dir}:\n  " + "\n  ".join(missing), file=sys.stderr)
        return 1

    payloads: dict[str, bytes] = {}
    digest = hashlib.sha256()
    for name, src in required_sources:
        raw = src.read_bytes()
        payloads[name] = raw
        digest.update(name.encode("utf-8"))
        digest.update(b"\0")
        digest.update(raw)
        digest.update(b"\0")

    baseline_version = digest.hexdigest()[:16]
    manifest_bytes = (
        json.dumps(
            {
                "baselineVersion": baseline_version,
                "locales": LOCALES,
            },
            indent=2,
            ensure_ascii=False,
        )
        + "\n"
    ).encode("utf-8")
    payloads["gestures-manifest.json"] = manifest_bytes

    targets = [
        repo_root / "ios" / "Multigravity" / "Resources" / "gestures",
        repo_root / "android" / "app" / "src" / "main" / "assets" / "gestures",
    ]

    if check_only:
        mismatches: list[str] = []
        for target in targets:
            for name, expected in payloads.items():
                dest = target / name
                if not dest.is_file() or dest.read_bytes() != expected:
                    mismatches.append(str(dest.relative_to(repo_root)))
            if target.is_dir():
                extras = sorted(
                    p.name for p in target.iterdir() if p.is_file() and p.name not in payloads
                )
                for extra in extras:
                    mismatches.append(f"EXTRA:{(target / extra).relative_to(repo_root)}")
        if mismatches:
            print("Gesture guide snapshot mismatch:\n  " + "\n  ".join(mismatches), file=sys.stderr)
            return 1
        print(f"Verified {len(payloads)} gesture guide files across iOS & Android (baseline={baseline_version}).")
        return 0

    for target in targets:
        if target.exists():
            shutil.rmtree(target)
        target.mkdir(parents=True, exist_ok=True)
        for name, data in payloads.items():
            (target / name).write_bytes(data)

    total_bytes = sum(len(b) for b in payloads.values())
    print(
        f"Synced {len(payloads)} files ({total_bytes / 1024:.1f} KB raw) to iOS & Android "
        f"(baseline={baseline_version})."
    )
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--website-dir",
        type=Path,
        default=Path("/Users/hal9000/Websites/Multigravity"),
        help="Path to local Multigravity website repository.",
    )
    parser.add_argument(
        "--check",
        action="store_true",
        help="Verify bundled iOS/Android snapshots match the website without writing.",
    )
    args = parser.parse_args()
    repo_root = Path(__file__).resolve().parent.parent
    return sync_assets(args.website_dir, repo_root, args.check)


if __name__ == "__main__":
    raise SystemExit(main())
