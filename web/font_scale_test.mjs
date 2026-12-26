import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { readBundledAsset } from "./test_asset_loader.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const indexHtml = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
const v233Js = fs.readFileSync(path.join(__dirname, "js/v233.js"), "utf8");
const initJs = readBundledAsset("js/init.js");
const styleCss = readBundledAsset("style.css");

test("Web 9-tier font size Plan B subpage wiring, CSS scale variables, and swipe-back guard", () => {
  // Settings entry row & subpage markup
  assert.match(indexHtml, /id="btn-open-font-size-settings"/);
  assert.match(indexHtml, /id="settings-font-size-summary"/);
  assert.match(indexHtml, /id="settings-sub-font-size"/);
  assert.match(indexHtml, /id="settings-font-size-slider"[^>]*min="0"[^>]*max="8"[^>]*step="1"/s);
  assert.doesNotMatch(indexHtml, /id="settings-font-size-scale"/);

  // v233 subpage allowlist, open/header sync, and touchstart swipe-back guard
  assert.match(v233Js, /kind === "fontSize"/);
  assert.match(v233Js, /activeSettingsSubpage === "fontSize"/);
  assert.match(v233Js, /fontSize:\s*"字号缩放"/);
  assert.match(v233Js, /closest\("\.font-scale-slider-dock"\)/);

  // init.js 9-tier definition (90%..130% in 5% steps) and legacy key preservation
  for (const key of ["compact", "scale95", "default", "scale105", "scale110", "comfortable", "scale120", "scale125", "large"]) {
    assert.ok(initJs.includes(`key: "${key}"`), `missing font scale step ${key}`);
  }
  assert.match(initJs, /if \(!val \|\| val === "standard"\) return "default"/);

  // CSS scale variables & legacy classes
  for (const cls of ["body.font-compact", "body.font-scale-95", "body.font-scale-105", "body.font-scale-110", "body.font-comfortable", "body.font-scale-120", "body.font-scale-125", "body.font-large"]) {
    assert.ok(styleCss.includes(cls), `missing CSS class ${cls}`);
  }
  assert.match(styleCss, /--mgy-body-scale/);
  assert.match(styleCss, /--mgy-code-scale/);
});
