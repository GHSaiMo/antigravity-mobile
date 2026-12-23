#!/usr/bin/env python3
"""Synchronize pre-compressed internal/i18n/catalogs/*.json.gz files from human-editable *.json sources.

Uses deterministic gzip (mtime=0, compresslevel=9) so regenerated archives are identical
across macOS and Linux. Run this script whenever editing internal/i18n/catalogs/*.json,
or pass --check in CI/tests to verify parity.
"""
import argparse
import gzip
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
CATALOG_DIR = ROOT / "internal" / "i18n" / "catalogs"


def deterministic_gzip(raw: bytes) -> bytes:
    return gzip.compress(raw, compresslevel=9, mtime=0)


def main() -> int:
    parser = argparse.ArgumentParser(description="Sync internal/i18n/catalogs/*.json -> *.json.gz")
    parser.add_argument("--check", action="store_true", help="Verify .json.gz matches .json without writing")
    args = parser.parse_args()

    json_files = sorted(CATALOG_DIR.glob("*.json"))
    if not json_files:
        print(f"No JSON files found in {CATALOG_DIR}", file=sys.stderr)
        return 1

    expected_gz = {p.name + ".gz" for p in json_files}
    actual_gz = {p.name for p in CATALOG_DIR.glob("*.json.gz")}
    orphans = sorted(actual_gz - expected_gz)
    if orphans:
        if args.check:
            print(f"Orphan .json.gz files without .json source: {orphans}", file=sys.stderr)
            return 1
        for name in orphans:
            (CATALOG_DIR / name).unlink()
            print(f"Removed orphan: internal/i18n/catalogs/{name}")

    drifted = []
    total_raw = 0
    total_gz = 0
    for jp in json_files:
        raw = jp.read_bytes()
        gz_path = CATALOG_DIR / (jp.name + ".gz")
        expected = deterministic_gzip(raw)
        total_raw += len(raw)
        total_gz += len(expected)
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
                print(f"Synced internal/i18n/catalogs/{gz_path.name}: {len(raw)/1024:.1f} KB -> {len(expected)/1024:.1f} KB")
            else:
                print(f"Up-to-date internal/i18n/catalogs/{gz_path.name}: {len(raw)/1024:.1f} KB -> {len(expected)/1024:.1f} KB")

    if drifted:
        for name, reason in drifted:
            print(f"DRIFT internal/i18n/catalogs/{name}.gz: {reason}", file=sys.stderr)
        print("Run: python3 scripts/sync-gw-i18n-gz.py", file=sys.stderr)
        return 1

    print(f"Total ({len(json_files)} catalogs): {total_raw/1024:.1f} KB raw -> {total_gz/1024:.1f} KB gz ({total_raw/max(total_gz,1):.2f}x)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
