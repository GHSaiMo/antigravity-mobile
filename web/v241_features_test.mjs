import test from "node:test";
import { readBundledAsset } from "./test_asset_loader.mjs";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "..");

test("v2.41 MCP App CSP allows wasm-unsafe-eval without unsafe-eval across Web, iOS, and Android", () => {
  const webMedia = readBundledAsset(path.join(repoRoot, "web/js/media.js"));
  const iosEmbed = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/Views/AgentEmbedView.swift"), "utf8");
  const androidHelper = fs.readFileSync(
    path.join(repoRoot, "android/app/src/main/java/com/antigravity/mobile/ui/components/GenerativeUIHtmlHelper.kt"),
    "utf8"
  );

  for (const [label, src] of [["web", webMedia], ["ios", iosEmbed], ["android", androidHelper]]) {
    assert.match(
      src,
      /script-src 'unsafe-inline' 'wasm-unsafe-eval' https:\/\/www\.gstatic\.com\/antigravity\/web\/dev\/tailwindcss\.min\.js;/,
      `${label} embed CSP must allow wasm-unsafe-eval`
    );
    assert.doesNotMatch(
      src,
      /script-src[^"]*'unsafe-eval'/,
      `${label} embed CSP must never allow unsafe-eval`
    );
  }
});

test("v2.41 inline widget quote bridge, Swarm stuck status, streaming toolCalls, and plugin updates wiring", () => {
  const webMedia = readBundledAsset(path.join(repoRoot, "web/js/media.js"));
  assert.match(webMedia, /mgy:embed-quote-add/);
  assert.match(webMedia, /buildSandboxIframeQuoteBridgeJs/);
  assert.match(webMedia, /window\.Phase3\.addQuote/);

  const webChat = readBundledAsset(path.join(repoRoot, "web/js/chat.js"));
  assert.match(webChat, /plannerToolCalls/);
  assert.match(webChat, /prefix:\s*"Preparing"/);

  const webSwarm = fs.readFileSync(path.join(repoRoot, "web/js/swarm.js"), "utf8");
  assert.match(webSwarm, /m\.status === "error" \|\| m\.status === "stuck"/);
  assert.match(webSwarm, /st === "error" \|\| st === "stuck"/);

  const webPhase3 = readBundledAsset(path.join(repoRoot, "web/js/phase3.js"));
  assert.match(webPhase3, /\/gateway\/plugins\/updates\/dismiss/);
  assert.match(webPhase3, /isUpgrade:\s*true/);
  assert.match(webPhase3, /!hasErr && running && sc\.nextRunAt/);
});
