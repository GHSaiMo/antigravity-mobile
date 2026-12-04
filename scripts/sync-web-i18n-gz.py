#!/usr/bin/env python3
"""Synchronize pre-compressed web/i18n/*.json.gz files from human-editable web/i18n/*.json sources.

Uses deterministic gzip (mtime=0, compresslevel=9) so regenerated archives are identical
across macOS and Linux. Run this script whenever editing web/i18n/*.json, or pass --check
in CI/tests to verify parity.
"""
import argparse
import gzip
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
I18N_DIR = ROOT / "web" / "i18n"


def deterministic_gzip(raw: bytes) -> bytes:
    return gzip.compress(raw, compresslevel=9, mtime=0)


def main() -> int:
    parser = argparse.ArgumentParser(description="Sync web/i18n/*.json -> *.json.gz")
    parser.add_argument("--check", action="store_true", help="Verify .json.gz matches .json without writing")
    args = parser.parse_args()

    json_files = sorted(I18N_DIR.glob("*.json"))
    if not json_files:
        print(f"No JSON files found in {I18N_DIR}", file=sys.stderr)
        return 1

    # Check for orphan .json.gz files without a matching .json source
    expected_gz = {p.name + ".gz" for p in json_files}
    actual_gz = {p.name for p in I18N_DIR.glob("*.json.gz")}
    orphans = sorted(actual_gz - expected_gz)
    if orphans:
        if args.check:
            print(f"Orphan .json.gz files without .json source: {orphans}", file=sys.stderr)
            return 1
        for name in orphans:
            (I18N_DIR / name).unlink()
            print(f"Removed orphan: web/i18n/{name}")

    drifted = []
    for jp in json_files:
        raw = jp.read_bytes()
        gz_path = I18N_DIR / (jp.name + ".gz")
        expected = deterministic_gzip(raw)
        if args.check:
            if not gz_path.exists():
                drifted.append((jp.name, "missing"))
            else:
                try:
                    actual_raw = gzip.decompress(gz_path.read_bytes())
                except Exception as exc:
                    drifted.append((jp.name, f"corrupt gzip: {exc}"))
                else:
                    if actual_raw != raw:
                        drifted.append((jp.name, "content mismatch"))
        else:
            if not gz_path.exists() or gz_path.read_bytes() != expected:
                gz_path.write_bytes(expected)
                print(f"Synced web/i18n/{gz_path.name}: {len(raw)/1024:.1f} KB -> {len(expected)/1024:.1f} KB")
            else:
                print(f"Up-to-date web/i18n/{gz_path.name}: {len(raw)/1024:.1f} KB -> {len(expected)/1024:.1f} KB")

    if drifted:
        for name, reason in drifted:
            print(f"DRIFT web/i18n/{name}.gz: {reason}", file=sys.stderr)
        print("Run: python3 scripts/sync-web-i18n-gz.py", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
