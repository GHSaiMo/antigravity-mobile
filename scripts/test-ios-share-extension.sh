#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT_DIR"

plutil -lint ios/ShareExtension-Info.plist >/dev/null

TMP_BIN="$(mktemp /tmp/mgy-share-ext-tests.XXXXXX)"
trap 'rm -f "$TMP_BIN"' EXIT

swiftc \
  -parse-as-library \
  -swift-version 5 \
  ios/Multigravity/Models/ShareExtensionHandoff.swift \
  ios/ShareExtension/SharePayloadExtractor.swift \
  ios/Tests/ShareExtensionTests.swift \
  -o "$TMP_BIN"

"$TMP_BIN"
