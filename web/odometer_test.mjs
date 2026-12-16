import assert from "node:assert/strict";
import { readBundledAsset } from "./test_asset_loader.mjs";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

function loadCockpitContext({ reducedMotion = false } = {}) {
  const storage = new Map();
  const sandbox = {
    console,
    Math,
    Number,
    String,
    Array,
    Map,
    Set,
    Date,
    JSON,
    RegExp,
    Error,
    setTimeout: (fn) => {
      sandbox._timers.push(fn);
      return sandbox._timers.length;
    },
    clearTimeout: () => {},
    setInterval: () => 1,
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k)
    },
    document: {
      visibilityState: "visible",
      getElementById: () => null,
      addEventListener: () => {},
      createDocumentFragment: () => ({
        children: [],
        appendChild(node) {
          this.children.push(node);
          return node;
        }
      }),
      createElement: (tag) => {
        const attrs = new Map();
        const classes = new Set();
        const styleProps = new Map();
        return {
          tagName: tag.toUpperCase(),
          children: [],
          textContent: "",
          className: "",
          classList: {
            add: (...cls) => cls.forEach((c) => classes.add(c)),
            remove: (...cls) => cls.forEach((c) => classes.delete(c)),
            contains: (c) => classes.has(c)
          },
          setAttribute: (k, v) => attrs.set(k, String(v)),
          getAttribute: (k) => attrs.get(k) ?? null,
          removeAttribute: (k) => attrs.delete(k),
          style: {
            transform: "",
            setProperty: (k, v) => styleProps.set(k, v),
            getPropertyValue: (k) => styleProps.get(k) || ""
          },
          appendChild(node) {
            if (node && Array.isArray(node.children) && !node.tagName) {
              this.children.push(...node.children);
            } else {
              this.children.push(node);
            }
            return node;
          }
        };
      }
    },
    _timers: []
  };
  sandbox.window = sandbox;
  sandbox.matchMedia = (q) => ({
    matches: q.includes("reduce") ? reducedMotion : !reducedMotion
  });

  const src = fs.readFileSync(path.join(__dirname, "js", "cockpit.js"), "utf8");
  vm.runInNewContext(src, sandbox, { filename: "web/js/cockpit.js" });
  return sandbox;
}

test("Token History refresh cooldown is 15 seconds on Web", () => {
  const src = fs.readFileSync(path.join(__dirname, "js", "cockpit.js"), "utf8");
  assert.match(src, /TOKEN_HISTORY_REFRESH_INTERVAL_MS\s*=\s*15\s*\*\s*1000/);
});

test("Odometer CSS opts in to transitions under prefers-reduced-motion: no-preference", () => {
  const css = readBundledAsset(path.join(__dirname, "style.css"));
  assert.match(css, /@media\s*\(prefers-reduced-motion:\s*no-preference\)\s*\{[\s\S]*?\.odometer-strip\.is-animating/);
  assert.match(css, /\.odometer-slot\.is-rolling/);
});

test("planOdometerTransition keeps leading digits static and rolls changed digits upward", () => {
  const ctx = loadCockpitContext();
  const plan = ctx.window.MgyOdometer.planOdometerTransition(
    "234.47M",
    "234.89M",
    234_470_000,
    234_890_000
  );
  assert.equal(plan.direction, 1);
  const byRight = new Map(plan.slots.map((s) => [s.rightIdx, s]));
  assert.equal(byRight.get(6).steps, 0); // '2'
  assert.equal(byRight.get(5).steps, 0); // '3'
  assert.equal(byRight.get(4).steps, 0); // '4'
  assert.equal(byRight.get(2).steps, 4); // '4' -> '8'
  assert.equal(byRight.get(1).steps, 2); // '7' -> '9'
  assert.equal(byRight.get(0).steps, 0); // 'M'
});

test("planOdometerTransition performs full carry revolution on unchanged lower digits within same number", () => {
  const ctx = loadCockpitContext();
  const plan = ctx.window.MgyOdometer.planOdometerTransition(
    "234.47M",
    "238.47M",
    234_470_000,
    238_470_000
  );
  const byRight = new Map(plan.slots.map((s) => [s.rightIdx, s]));
  assert.equal(byRight.get(6).steps, 0);
  assert.equal(byRight.get(5).steps, 0);
  assert.equal(byRight.get(4).steps, 4); // '4' -> '8'
  assert.equal(byRight.get(2).steps, 10); // carry revolution
  assert.equal(byRight.get(1).steps, 10); // carry revolution
});

test("planOdometerTransition does not carry across separate numbers in multi-number strings", () => {
  const ctx = loadCockpitContext();
  const plan = ctx.window.MgyOdometer.planOdometerTransition(
    "≈ ¥42,800.12 · Ultra 9.6x",
    "≈ ¥42,850.30 · Ultra 9.6x",
    42800.12,
    42850.30
  );
  const roiNine = plan.slots.find((s) => s.rightIdx === 3);
  const roiSix = plan.slots.find((s) => s.rightIdx === 1);
  assert.equal(roiNine.char, "9");
  assert.equal(roiNine.steps, 0);
  assert.equal(roiSix.char, "6");
  assert.equal(roiSix.steps, 0);
});

test("planOdometerTransition handles decreasing direction and unit transitions", () => {
  const ctx = loadCockpitContext();
  const dec = ctx.window.MgyOdometer.planOdometerTransition(
    "238.91M",
    "234.47M",
    238_910_000,
    234_470_000
  );
  assert.equal(dec.direction, -1);
  const byRight = new Map(dec.slots.map((s) => [s.rightIdx, s]));
  assert.equal(byRight.get(4).steps, -4);
  assert.equal(byRight.get(2).steps, -5);
  assert.equal(byRight.get(1).steps, -4);

  const unitChange = ctx.window.MgyOdometer.planOdometerTransition(
    "998.5k",
    "1.02M",
    998_500,
    1_020_000
  );
  assert.equal(unitChange.direction, 1);
  const unitSlot = unitChange.slots.find((s) => s.rightIdx === 0);
  assert.equal(unitSlot.kind, "symbol");
  assert.equal(unitSlot.oldChar, "k");
  assert.equal(unitSlot.char, "M");
  assert.equal(unitSlot.steps, 1);
});

test("setOdometerText respects reduced motion and settles cleanly back to plain text", () => {
  // 1. Reduced motion: never builds rolling slots.
  const reducedCtx = loadCockpitContext({ reducedMotion: true });
  const el1 = reducedCtx.document.createElement("strong");
  el1.dataset = {};
  el1.offsetParent = {};
  el1.offsetHeight = 20;
  reducedCtx.window.MgyOdometer.setOdometerText(el1, "234.47M", 234_470_000);
  reducedCtx.window.MgyOdometer.setOdometerText(el1, "238.91M", 238_910_000);
  assert.equal(el1.textContent, "238.91M");
  assert.equal(el1.children.length, 0);

  // 2. Normal motion: rolls on second update, exposes aria-label, and collapses on settle timer.
  const ctx = loadCockpitContext({ reducedMotion: false });
  const el2 = ctx.document.createElement("strong");
  el2.dataset = {};
  el2.offsetParent = {};
  el2.offsetHeight = 20;
  ctx.window.MgyOdometer.setOdometerText(el2, "234.47M", 234_470_000);
  assert.equal(el2.textContent, "234.47M");
  assert.equal(el2.children.length, 0); // first render is static

  ctx.window.MgyOdometer.setOdometerText(el2, "238.91M", 238_910_000);
  assert.equal(el2.getAttribute("aria-label"), "238.91M");
  assert.ok(el2.children.length > 0, "expected rolling digit slot DOM during animation");
  assert.equal(ctx._timers.length, 1);

  // Fire settle timer -> collapses cleanly back to plain text.
  ctx._timers[0]();
  assert.equal(el2.textContent, "238.91M");
  assert.equal(el2.getAttribute("aria-label"), null);
});

test("MgyCurrency auto mode uses active language currency as primary and USD as reference", () => {
  const ctx = loadCockpitContext({ reducedMotion: true });
  const sampleHistory = {
    summary: {
      estimated_cost_usd: 100,
      estimated_cost_cny: 720,
      plan_tier: "ULTRA",
      monthly_roi_multiple: 8.5
    },
    fx_rates: { CNY: 7.2, JPY: 150, EUR: 0.9 }
  };

  // Default Simplified Chinese -> CNY primary, ≈ $USD secondary
  ctx.window.I18n = { isZhHans: () => true };
  assert.equal(ctx.window.MgyCurrency.getPreference(), "auto");
  assert.equal(ctx.window.MgyCurrency.effectiveCode("auto"), "CNY");
  const zhPair = ctx.window.MgyCurrency.resolveSummaryPair(sampleHistory);
  assert.equal(zhPair.activeCode, "CNY");
  assert.equal(zhPair.secondaryCode, "USD");
  assert.equal(zhPair.primaryText, "¥720.00");
  assert.equal(zhPair.secondaryText, "≈ $100.00 · ULTRA 8.5x");

  // Japanese -> JPY primary (0 decimals), ≈ $USD secondary
  ctx.window.I18n = { isJa: () => true };
  assert.equal(ctx.window.MgyCurrency.effectiveCode("auto"), "JPY");
  const jaPair = ctx.window.MgyCurrency.resolveSummaryPair(sampleHistory);
  assert.equal(jaPair.activeCode, "JPY");
  assert.equal(jaPair.primaryText, "¥15,000");
  assert.equal(jaPair.secondaryText, "≈ $100.00 · ULTRA 8.5x");

  // Italian & Polish -> EUR primary, ≈ $USD secondary
  ctx.window.I18n = { isIt: () => true };
  assert.equal(ctx.window.MgyCurrency.effectiveCode("auto"), "EUR");
  const itPair = ctx.window.MgyCurrency.resolveSummaryPair(sampleHistory);
  assert.equal(itPair.activeCode, "EUR");
  assert.equal(itPair.primaryText, "€90.00");
  assert.equal(itPair.secondaryText, "≈ $100.00 · ULTRA 8.5x");

  ctx.window.I18n = { isPl: () => true };
  assert.equal(ctx.window.MgyCurrency.effectiveCode("auto"), "EUR");
  const plPair = ctx.window.MgyCurrency.resolveSummaryPair(sampleHistory);
  assert.equal(plPair.activeCode, "EUR");
  assert.equal(plPair.primaryText, "€90.00");
  assert.equal(plPair.secondaryText, "≈ $100.00 · ULTRA 8.5x");

  // Arabic -> USD primary with Western 0-9 digits
  ctx.window.I18n = { isAr: () => true };
  assert.equal(ctx.window.MgyCurrency.effectiveCode("auto"), "USD");
  const arPair = ctx.window.MgyCurrency.resolveSummaryPair(sampleHistory);
  assert.equal(arPair.activeCode, "USD");
  assert.equal(arPair.primaryText, "$100.00");
  assert.equal(arPair.secondaryText, "ULTRA 8.5x");
  assert.equal(/[\u0660-\u0669\u06f0-\u06f9]/.test(arPair.primaryText), false);
  assert.equal(/[\u0660-\u0669\u06f0-\u06f9]/.test(arPair.secondaryText), false);

  // Ukrainian, Hebrew (RTL, Western 0-9 digits), and Malay -> USD primary
  for (const [flagKey, label] of [["isUk", "uk"], ["isHe", "he"], ["isMs", "ms"]]) {
    ctx.window.I18n = { [flagKey]: () => true };
    assert.equal(ctx.window.MgyCurrency.effectiveCode("auto"), "USD", `${label} auto currency must be USD`);
    const pair = ctx.window.MgyCurrency.resolveSummaryPair(sampleHistory);
    assert.equal(pair.activeCode, "USD");
    assert.equal(pair.primaryText, "$100.00");
    assert.equal(pair.secondaryText, "ULTRA 8.5x");
    assert.equal(/[\u0660-\u0669\u06f0-\u06f9]/.test(pair.primaryText), false);
    assert.equal(/[\u0660-\u0669\u06f0-\u06f9]/.test(pair.secondaryText), false);
  }

  // English -> USD primary
  ctx.window.I18n = {};
  assert.equal(ctx.window.MgyCurrency.effectiveCode("auto"), "USD");
  const enPair = ctx.window.MgyCurrency.resolveSummaryPair(sampleHistory);
  assert.equal(enPair.activeCode, "USD");
  assert.equal(enPair.primaryText, "$100.00");
  assert.equal(enPair.secondaryText, "ULTRA 8.5x");

  // Explicit USD under Chinese overrides auto
  ctx.window.I18n = { isZhHans: () => true };
  ctx.window.MgyCurrency.setPreference("USD", { skipSync: true });
  assert.equal(ctx.window.MgyCurrency.effectiveCode(), "USD");
  const usdOverride = ctx.window.MgyCurrency.resolveSummaryPair(sampleHistory);
  assert.equal(usdOverride.activeCode, "USD");
  assert.equal(usdOverride.primaryText, "$100.00");
  assert.equal(usdOverride.secondaryText, "ULTRA 8.5x");

  // Switch back to auto -> CNY primary again
  ctx.window.MgyCurrency.setPreference("auto", { skipSync: true });
  assert.equal(ctx.window.MgyCurrency.effectiveCode(), "CNY");
  assert.equal(ctx.window.MgyCurrency.resolveSummaryPair(sampleHistory).primaryText, "¥720.00");

  // Desktop Power Tools also resolves auto -> localAutoCode as primary
  const desktopSrc = readBundledAsset(path.join(__dirname, "..", "internal", "proxy", "desktop_power_tools.js"));
  assert.match(desktopSrc, /const primaryCode = curPref === "auto" \? localAutoCode : curPref;/);
});
