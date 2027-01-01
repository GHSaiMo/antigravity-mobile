import assert from "node:assert/strict";
import { readBundledAsset } from "./test_asset_loader.mjs";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { webcrypto } from "node:crypto";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "..");

const e2eeSource = readBundledAsset(path.join(__dirname, "js/e2ee.js"));
const swSource = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");
const coreSource = fs.readFileSync(path.join(__dirname, "js/core.js"), "utf8");
const navSource = readBundledAsset(path.join(__dirname, "js/nav.js"));
const chatSource = readBundledAsset(path.join(__dirname, "js/chat.js"));
const actionsSource = readBundledAsset(path.join(__dirname, "js/actions.js"));
const v233Source = fs.readFileSync(path.join(__dirname, "js/v233.js"), "utf8");
const initSource = readBundledAsset(path.join(__dirname, "js/init.js"));
const desktopOrderSource = fs.readFileSync(
  path.join(repoRoot, "internal/proxy/desktop_conversation_order.js"),
  "utf8"
);

function createMemStorage(initial = {}) {
  const map = new Map(Object.entries(initial));
  return {
    _map: map,
    get length() {
      return map.size;
    },
    key: (i) => Array.from(map.keys())[i] ?? null,
    getItem: (k) => (map.has(String(k)) ? map.get(String(k)) : null),
    setItem: (k, v) => map.set(String(k), String(v)),
    removeItem: (k) => map.delete(String(k)),
    clear: () => map.clear(),
  };
}

// =============================================================================
// #F5: BYO-Relay custom domain E2EE auto-detection & persistence (e2ee.js + sw.js)
// =============================================================================

test("Scheme A message timestamps: smart dividers, AI duration, swipe time rail, and turn outline time", () => {
  const chatSource = readBundledAsset(path.join(__dirname, "js/chat.js"));
  const msgmenuSource = fs.readFileSync(path.join(__dirname, "js/msgmenu.js"), "utf8");
  const outlineSource = fs.readFileSync(path.join(__dirname, "js/shared/turn_outline.js"), "utf8");

  const listeners = new Map();
  const mockListEl = { innerHTML: "", querySelectorAll: () => [] };
  const mockHead = { appendChild: () => {} };
  const makeMockEl = () => ({
    id: "",
    className: "",
    innerHTML: "",
    textContent: "",
    setAttribute: () => {},
    addEventListener: () => {},
    querySelector: () => null,
    querySelectorAll: () => [],
    classList: { add: () => {}, remove: () => {}, contains: () => false },
  });
  const mockDoc = {
    readyState: "complete",
    head: mockHead,
    body: { appendChild: () => {} },
    getElementById: (id) => (id === "mgy-outline-list" ? mockListEl : null),
    querySelector: () => null,
    querySelectorAll: () => [],
    createElement: makeMockEl,
    addEventListener: (k, fn) => listeners.set(k, fn),
  };

  const sandbox = {
    console,
    Date,
    Math,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    JSON,
    RegExp,
    encodeURIComponent,
    setTimeout: () => 1,
    clearTimeout: () => {},
    requestAnimationFrame: (fn) => fn(),
    document: mockDoc,
    t: (s) => s,
    escapeHtml: (s) => String(s ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;"),
    getCachedMarkdown: (s) => `<p>${s}</p>`,
    isCascadeScheduledTask: () => false,
    activeCascadeId: "cid-ts-1",
    currentTrajectories: {},
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(msgmenuSource, sandbox, { filename: "web/js/msgmenu.js" });
  vm.runInContext(chatSource, sandbox, { filename: "web/js/chat.js" });
  vm.runInContext(outlineSource, sandbox, { filename: "web/js/shared/turn_outline.js" });

  const mt = sandbox.MgyMessageTime;
  assert.ok(mt, "MgyMessageTime must be exposed");

  const now = new Date(2026, 11, 5, 16, 30, 0);
  const t1 = new Date(2026, 11, 5, 16, 20, 5).toISOString();
  const t2 = new Date(2026, 11, 5, 16, 21, 2).toISOString(); // 57s later -> no new divider
  const t3 = new Date(2026, 11, 5, 16, 27, 10).toISOString(); // >5min later -> new divider
  const yesterday = new Date(2026, 11, 4, 9, 5, 3).toISOString();
  const lastYear = new Date(2025, 0, 15, 8, 9, 10).toISOString();

  assert.equal(mt.dividerLabel(t1, "", now), "16:20");
  assert.equal(mt.dividerLabel(t1, yesterday, now), "16:20");
  assert.equal(mt.dividerLabel(t2, t1, now), "");
  assert.equal(mt.dividerLabel(t3, t2, now), "16:27");
  assert.equal(mt.dividerLabel(yesterday, "", now), "昨天 09:05");
  assert.equal(mt.dividerLabel(lastYear, "", now), "2025-01-15 08:09");
  assert.equal(mt.railTimeLabel(t2), "16:21:02");
  assert.equal(mt.durationLabel(57_000), "用时 57s");
  assert.equal(mt.durationLabel(72_000), "用时 1m12s");
  assert.equal(mt.fullMenuHeader(t2, 57_000), "2026-12-05 16:21:02 · 用时 57s");

  // groupSteps + decorateItemsWithTimestamps + generateItemHtml
  const steps = [
    {
      type: "CORTEX_STEP_TYPE_USER_INPUT",
      metadata: { createdAt: t1 },
      userInput: { userResponse: "Hello", items: [{ text: "Hello" }] },
    },
    {
      type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
      metadata: { createdAt: t1, completedAt: t2 },
      plannerResponse: { response: "Hi there!" },
    },
    {
      type: "CORTEX_STEP_TYPE_USER_INPUT",
      metadata: { createdAt: t3 },
      userInput: { userResponse: "Follow up", items: [{ text: "Follow up" }] },
    },
  ];
  const items = sandbox.groupSteps(steps, 0);
  sandbox.decorateItemsWithTimestamps(items);
  assert.equal(items.length, 3);
  assert.equal(items[0]._railTime, "16:20:05");
  assert.ok(items[0]._timeDivider.endsWith("16:20"));
  assert.equal(items[1]._timeDivider, "");
  assert.equal(items[1].durationMs, 57_000);
  assert.equal(items[1]._durationLabel, "用时 57s");
  assert.ok(items[2]._timeDivider.endsWith("16:27"));

  const userHtml = sandbox.generateItemHtml(items[0], false, false, false);
  assert.ok(!userHtml.includes('data-msg-action="copy-time"'), "user actions must not include copy-time pill");
  assert.ok(!userHtml.includes("msg-action-time"), "user actions must not include msg-action-time button");
  const agentHtml = sandbox.generateItemHtml(items[1], false, false, false);
  assert.ok(agentHtml.includes("msg-swipe-stage"), "agent row must include swipe stage");
  assert.ok(agentHtml.includes("msg-time-rail"), "agent row must include time rail");
  assert.ok(agentHtml.includes("16:21:02"), "agent time rail must show seconds");
  assert.ok(agentHtml.includes("用时 57s"), "agent time rail must show AI duration");
  assert.ok(!agentHtml.includes('data-msg-action="copy-time"'), "agent actions must not include copy-time pill");
  assert.ok(!agentHtml.includes("msg-action-time"), "agent actions must not include msg-action-time button");

  // turn_outline.js preserves timestamp and renders .mgy-outline-turn-time
  // Use current calendar year so outlineLabel()'s same-year minute-precision branch stays deterministic across year rollovers.
  const curYear = new Date().getFullYear();
  const outlineT1 = new Date(curYear, 5, 15, 16, 20, 5).toISOString();
  const outlineT3 = new Date(curYear, 5, 15, 16, 27, 10).toISOString();
  sandbox.MgyTurnOutline.update("cid-ts-1", [
    { turnNumber: 1, stepIndex: 0, prompt: "First turn", timestamp: outlineT1 },
    { turnNumber: 2, stepIndex: 2, prompt: "Second turn", timestamp: outlineT3 },
  ]);
  sandbox.MgyTurnOutline.openSheet();
  assert.ok(mockListEl.innerHTML.includes("mgy-outline-turn-time"), "turn outline must render timestamp");
  assert.ok(mockListEl.innerHTML.includes("16:20") && mockListEl.innerHTML.includes("16:27"), "turn outline must show minute-precision timestamps");

  // P0-1 regression guard: .message-row.user must stay right-aligned for optimistic/queued/error rows without .msg-swipe-stage
  const cssSource = readBundledAsset(path.join(__dirname, "style.css"));
  assert.ok(cssSource.includes(".message-row.user.has-time-stage"), "column stretch must be scoped to .has-time-stage");
  assert.ok(cssSource.includes(".message-row.user:has(> .msg-swipe-stage)"), "column stretch must be scoped to :has(> .msg-swipe-stage)");

  // P0-2 regression guard: TIME_SWIPE_IGNORE must target real classes (.mermaid-card, .code-block-card, .carousel-card, .table-wrapper, .math-display-block)
  assert.ok(!chatSource.includes(".mermaid-container"), "must not use non-existent .mermaid-container");
  assert.ok(!chatSource.includes(".code-block-body"), "must not use non-existent .code-block-body");
  assert.ok(chatSource.includes(".mermaid-card") && chatSource.includes(".code-block-card") && chatSource.includes(".carousel-card") && chatSource.includes(".table-wrapper") && chatSource.includes(".math-display-block"), "TIME_SWIPE_IGNORE must protect real horizontally scrollable widgets");

  // P1 streaming guard: in-flight agent reply without completedAt/durationMs must NOT show bogus fallback duration
  const streamingItems = [
    { type: "user", id: "u1", timestamp: t1 },
    { type: "agent", id: "a1", timestamp: t2, completedAt: "", durationMs: 0, isStreaming: true },
  ];
  sandbox.decorateItemsWithTimestamps(streamingItems, true);
  assert.equal(streamingItems[1]._durationLabel, "", "streaming reply must suppress fallback duration");
  assert.equal(streamingItems[1]._fullTimeLabel, "2026-12-05 16:21:02");

  // P1 in-place rail patch: patchMessageTimestampChrome must update existing .msg-time-rail node in-place (preserving desktop :hover)
  const clockNode = { textContent: "16:21:02" };
  let durNode = null;
  const attrs = new Map([["title", "2026-12-05 16:21:02"], ["data-full-time", "2026-12-05 16:21:02"]]);
  const existingRail = {
    getAttribute: (k) => attrs.get(k) || "",
    setAttribute: (k, v) => attrs.set(k, v),
    querySelector: (sel) => (sel === ".msg-time-rail-clock" ? clockNode : (sel === ".msg-time-rail-dur" ? durNode : null)),
    appendChild: (el) => { durNode = el; },
    replaceWith: () => { throw new Error("existingRail must NOT be detached/replaced during streaming!"); },
  };
  const mockStage = {
    querySelector: (sel) => (sel === ":scope > .msg-time-rail" ? existingRail : null),
  };
  const mockRow = {
    querySelector: (sel) => (sel === ":scope > .msg-swipe-stage" ? mockStage : null),
  };
  sandbox.patchMessageTimestampChrome(mockRow, {
    type: "agent",
    _timeDivider: "",
    _railTime: "16:21:02",
    _durationLabel: "用时 57s",
    _fullTimeLabel: "2026-12-05 16:21:02 · 用时 57s",
  });
  assert.equal(attrs.get("data-full-time"), "2026-12-05 16:21:02 · 用时 57s");
  assert.equal(durNode?.textContent, "用时 57s");

  // P1 Desktop power tools regression guard: <1s duration & empty-session cleanup
  const desktopToolsSrc = readBundledAsset(path.join(repoRoot, "internal/proxy/desktop_power_tools.js"));
  assert.ok(desktopToolsSrc.includes('if (n < 1000) return "<1s";'), "desktop fmtDurationMs must render sub-second as <1s");
  assert.ok(!desktopToolsSrc.includes("Math.max(1, Math.round(n / 100) / 10)"), "must not contain broken Math.max(1, ...) sub-second formula");
  assert.ok(desktopToolsSrc.includes('stepList.querySelectorAll(".mgy-msg-time-hover").forEach'), "empty conversation must clear stale desktop hover chips");

  // P2-6 & P2-7 formatter parity: prior-year outlineLabel is yyyy-MM-dd (10 chars),
  // fallback duration cur - prev caps at 1h (3600000ms), and negative clock skew uses Math.abs.
  assert.equal(mt.outlineLabel(t1, now), "16:20");
  assert.equal(mt.outlineLabel(yesterday, now), "昨天 09:05");
  assert.equal(mt.outlineLabel(lastYear, now), "2025-01-15", "prior-year outlineLabel must be yyyy-MM-dd (10 chars)");

  // Negative clock skew >= 5m still shows a smart divider; < 5m stays suppressed.
  const skewBefore6m = new Date(2026, 11, 5, 16, 14, 0).toISOString();
  const skewBefore2m = new Date(2026, 11, 5, 16, 18, 30).toISOString();
  assert.equal(mt.dividerLabel(skewBefore6m, t1, now), "16:14", "negative clock skew >= 5m must still emit divider");
  assert.equal(mt.dividerLabel(skewBefore2m, t1, now), "", "negative clock skew < 5m must stay suppressed");

  // Fallback duration cur - prev caps at 1h (3600000ms), while explicit durationMs allows up to < 24h.
  const exact1hLater = new Date(Date.parse(t1) + 3_600_000).toISOString();
  const over1hLater = new Date(Date.parse(t1) + 3_601_000).toISOString();
  assert.equal(mt.resolveDurationMs({ type: "agent", timestamp: exact1hLater }, t1), 3_600_000, "1h exact fallback must be allowed");
  assert.equal(mt.resolveDurationMs({ type: "agent", timestamp: over1hLater }, t1), null, "fallback > 1h must be suppressed");
  assert.equal(mt.resolveDurationMs({ type: "agent", timestamp: over1hLater, durationMs: 7_200_000 }, t1), 7_200_000, "explicit durationMs up to <24h must still work");

  // P2-6 Desktop canonical 20-lang tookFmt & copied parity (tolerate pre-merge pick17 in isolated share worktree)
  const hasPick20 = desktopToolsSrc.includes("pick20(");
  if (hasPick20) {
    assert.ok(
      desktopToolsSrc.includes('tookFmt: pick20("用时 %s", "耗時 %s", "took %s", "所要 %s", "%s sürdü", "mất %s", "소요 %s", "levou %s", "заняло %s", "tardó %s", "dauerte %s", "durée %s", "durasi %s", "ใช้เวลา %s", "durata %s", "zajęło %s", "استغرق %s", "зайняло %s", "ארך %s", "tempoh %s")'),
      "desktop MGY_TIME_I18N.tookFmt must match canonical 20-lang table"
    );
    assert.ok(
      desktopToolsSrc.includes('copied: pick20("已复制时间", "已複製時間", "Time copied", "時刻をコピーしました", "Zaman kopyalandı", "Đã sao chép thời gian", "시간을 복사했습니다", "Horário copiado", "Время скопировано", "Hora copiada", "Zeit kopiert", "Heure copiée", "Waktu disalin", "คัดลอกเวลาแล้ว", "Ora copiata", "Skopiowano czas", "تم نسخ الوقت", "Час скопійовано", "הזמן הועתק", "Masa disalin")'),
      "desktop MGY_TIME_I18N.copied must match canonical 20-lang table"
    );
  } else {
    assert.ok(
      desktopToolsSrc.includes('tookFmt: pick17("用时 %s", "耗時 %s", "took %s", "所要 %s", "%s sürdü", "mất %s", "소요 %s", "levou %s", "заняло %s", "tardó %s", "dauerte %s", "durée %s", "durasi %s", "ใช้เวลา %s", "durata %s", "zajęło %s", "استغرق %s")'),
      "desktop MGY_TIME_I18N.tookFmt must match canonical 17-lang table"
    );
    assert.ok(
      desktopToolsSrc.includes('copied: pick17("已复制时间", "已複製時間", "Time copied", "時刻をコピーしました", "Zaman kopyalandı", "Đã sao chép thời gian", "시간을 복사했습니다", "Horário copiado", "Время скопировано", "Hora copiada", "Zeit kopiert", "Heure copiée", "Waktu disalin", "คัดลอกเวลาแล้ว", "Ora copiata", "Skopiowano czas", "تم نسخ الوقت")'),
      "desktop MGY_TIME_I18N.copied must match canonical 17-lang table"
    );
  }
});

test("P2-2, P2-3, P2-7: turn_outline.js re-translates cached shell on openSheet and mgy:languagechange, enforces single-line toolbar buttons, and formats prior-year fallback as yyyy-MM-dd", () => {
  const outlineSource = fs.readFileSync(path.join(__dirname, "js/shared/turn_outline.js"), "utf8");
  const enDict = JSON.parse(fs.readFileSync(path.join(__dirname, "i18n/en.json"), "utf8")).dict;
  const trDict = JSON.parse(fs.readFileSync(path.join(__dirname, "i18n/tr.json"), "utf8")).dict;

  let activeDict = enDict;
  const winListeners = new Map();
  const injectedStyles = [];

  const titleEl = { textContent: "" };
  const closeAttrs = new Map();
  const closeBtn = {
    setAttribute: (k, v) => closeAttrs.set(k, v),
    getAttribute: (k) => closeAttrs.get(k) || "",
    addEventListener: () => {},
  };
  const filterAttrs = new Map();
  let filterInputHandler = null;
  const filterEl = {
    value: "",
    placeholder: "",
    setAttribute: (k, v) => {
      filterAttrs.set(k, v);
      if (k === "placeholder") filterEl.placeholder = v;
    },
    getAttribute: (k) => filterAttrs.get(k) || "",
    addEventListener: (ev, fn) => { if (ev === "input") filterInputHandler = fn; },
  };
  const topBtn = { textContent: "", addEventListener: () => {} };
  const bottomBtn = { textContent: "", addEventListener: () => {} };
  const listEl = { innerHTML: "", querySelectorAll: () => [] };
  const sheetBody = { scrollTop: 0, scrollHeight: 200, addEventListener: () => {} };

  let createdOverlay = null;
  const overlayClasses = new Set(["ios-sheet-overlay", "hidden"]);
  const mockDoc = {
    readyState: "complete",
    head: { appendChild: (el) => injectedStyles.push(el.textContent || "") },
    body: {
      appendChild: (el) => {
        if (el.id === "sheet-turn-outline") createdOverlay = el;
      },
    },
    getElementById: (id) => {
      if (id === "sheet-turn-outline") return createdOverlay;
      if (id === "mgy-outline-list") return listEl;
      if (id === "mgy-turn-outline-style") return injectedStyles.length ? {} : null;
      return null;
    },
    querySelector: (sel) => (sel === "#sheet-turn-outline .mgy-outline-sheet-body" ? sheetBody : null),
    querySelectorAll: () => [],
    createElement: (tag) => {
      if (tag === "style") return { id: "", textContent: "" };
      return {
        id: "",
        className: "",
        innerHTML: "",
        setAttribute: () => {},
        addEventListener: () => {},
        classList: {
          add: (c) => overlayClasses.add(c),
          remove: (c) => overlayClasses.delete(c),
          contains: (c) => overlayClasses.has(c),
        },
        querySelector: (sel) => {
          if (sel === ".sheet-title") return titleEl;
          if (sel === "#btn-turn-outline-close") return closeBtn;
          if (sel === "#mgy-outline-filter") return filterEl;
          if (sel === "#btn-outline-top") return topBtn;
          if (sel === "#btn-outline-bottom") return bottomBtn;
          if (sel === ".mgy-outline-sheet-body") return sheetBody;
          return null;
        },
      };
    },
    addEventListener: () => {},
  };

  const sandbox = {
    console,
    Date,
    Math,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    JSON,
    RegExp,
    setTimeout: () => 1,
    clearTimeout: () => {},
    requestAnimationFrame: (fn) => fn(),
    document: mockDoc,
    t: (s) => (activeDict ? (activeDict[s] ?? s) : s),
    addEventListener: (ev, fn) => {
      if (!winListeners.has(ev)) winListeners.set(ev, []);
      winListeners.get(ev).push(fn);
    },
    dispatchEvent: (ev) => {
      for (const fn of winListeners.get(ev.type) || []) fn(ev);
    },
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(outlineSource, sandbox, { filename: "web/js/shared/turn_outline.js" });

  // Open first in English, including a prior-year turn timestamp (tests fallback yyyy-MM-dd when MgyMessageTime is absent)
  sandbox.MgyTurnOutline.update("cid-lang-1", [
    { turnNumber: 1, stepIndex: 0, prompt: "Old turn", timestamp: "2024-03-09T14:22:00Z" },
    { turnNumber: 2, stepIndex: 2, prompt: "Second turn", timestamp: "2024-03-10T08:05:00Z" },
  ]);
  sandbox.MgyTurnOutline.openSheet();

  // P2-3 CSS checks (injected lazily on update/openSheet)
  const styleText = injectedStyles.join("\n");
  assert.ok(styleText.includes(".mgy-outline-toolbar .p3-mini-btn"), "toolbar mini buttons must have dedicated CSS rule");
  assert.ok(styleText.includes("white-space: nowrap") && styleText.includes("flex-shrink: 0"), "toolbar buttons must stay single-line without shrinking");
  assert.ok(styleText.includes("min-width: 0"), "outline search input must allow shrinking with min-width: 0");
  assert.equal(titleEl.textContent, enDict["对话大纲"]);
  assert.equal(closeAttrs.get("aria-label"), enDict["关闭"]);
  assert.equal(closeAttrs.get("title"), enDict["关闭"]);
  assert.equal(filterEl.placeholder, enDict["搜索提问或章节…"]);
  assert.equal(topBtn.textContent, enDict["顶部"]);
  assert.equal(bottomBtn.textContent, enDict["底部"]);
  assert.ok(listEl.innerHTML.includes(">2024-03-09<"), "prior-year fallback outline timestamp must be yyyy-MM-dd (10 chars)");
  assert.ok(!listEl.innerHTML.includes("2024-03-09 "), "prior-year fallback outline timestamp must omit HH:mm");

  // Trigger non-matching filter to render empty state, then switch live to zh-CN via mgy:languagechange
  filterInputHandler({ target: { value: "no-such-turn" } });
  assert.ok(listEl.innerHTML.includes(enDict["无匹配轮次"]));

  activeDict = null; // zh-CN source language
  sandbox.dispatchEvent({ type: "mgy:languagechange", detail: { lang: "zh-CN" } });
  assert.equal(titleEl.textContent, "对话大纲");
  assert.equal(closeAttrs.get("aria-label"), "关闭");
  assert.equal(closeAttrs.get("title"), "关闭");
  assert.equal(filterEl.placeholder, "搜索提问或章节…");
  assert.equal(topBtn.textContent, "顶部");
  assert.equal(bottomBtn.textContent, "底部");
  assert.ok(listEl.innerHTML.includes("无匹配轮次"), "empty state must re-translate on mgy:languagechange");

  // Re-open cached sheet after switching to Turkish
  sandbox.MgyTurnOutline.closeSheet();
  activeDict = trDict;
  sandbox.MgyTurnOutline.openSheet();
  assert.equal(titleEl.textContent, trDict["对话大纲"]);
  assert.equal(closeAttrs.get("aria-label"), trDict["关闭"]);
  assert.equal(filterEl.placeholder, trDict["搜索提问或章节…"]);
  assert.equal(topBtn.textContent, trDict["顶部"]);
  assert.equal(bottomBtn.textContent, trDict["底部"]);
});

test("P2-1: msgmenu.js scrolls #messages-stream just enough when opening bottom-most .msg-actions below floating composer", () => {
  const msgmenuSource = fs.readFileSync(path.join(__dirname, "js/msgmenu.js"), "utf8");
  const cssSource = readBundledAsset(path.join(__dirname, "style.css"));
  assert.ok(cssSource.includes("@media (prefers-reduced-motion: reduce)"), "style.css must respect prefers-reduced-motion for .msg-actions");

  const streamListeners = new Map();
  const scrollToCalls = [];
  let streamScrollTop = 500;
  let actionsBottomBase = 795; // 60px behind floating composer at top=735

  const actionsEl = {
    getBoundingClientRect: () => ({ bottom: actionsBottomBase - (streamScrollTop - 500) }),
    getAnimations: () => [],
    addEventListener: () => {},
    removeEventListener: () => {},
  };
  const rowClasses = new Set(["message-row", "agent"]);
  const rowEl = {
    isConnected: true,
    classList: {
      contains: (c) => rowClasses.has(c),
      add: (c) => rowClasses.add(c),
      remove: (c) => rowClasses.delete(c),
      toggle: (c, force) => {
        const next = force === undefined ? !rowClasses.has(c) : Boolean(force);
        if (next) rowClasses.add(c);
        else rowClasses.delete(c);
        return next;
      },
    },
    querySelector: (sel) => (sel === ".msg-actions" ? actionsEl : null),
  };
  const bubbleEl = {
    classList: { contains: () => false },
    closest: (sel) => (sel === ".message-row" ? rowEl : null),
  };
  const streamEl = {
    get scrollTop() { return streamScrollTop; },
    set scrollTop(v) { streamScrollTop = v; },
    getBoundingClientRect: () => ({ top: 0, bottom: 780 }),
    scrollTo: ({ top }) => {
      scrollToCalls.push(top);
      streamScrollTop = top;
    },
    addEventListener: (ev, fn) => {
      if (!streamListeners.has(ev)) streamListeners.set(ev, []);
      streamListeners.get(ev).push(fn);
    },
    removeEventListener: () => {},
  };
  const dockEl = {
    getBoundingClientRect: () => ({ top: 735, bottom: 780, height: 45 }),
  };

  let perfNow = 0;
  let markCalled = 0;
  const sandbox = {
    console,
    Date,
    Math,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    performance: { now: () => (perfNow += 40) },
    setTimeout: () => 1,
    clearTimeout: () => {},
    requestAnimationFrame: (fn) => fn(),
    matchMedia: () => ({ matches: false }),
    markProgrammaticStreamScroll: () => { markCalled += 1; },
    document: {
      getElementById: (id) => {
        if (id === "messages-stream") return streamEl;
        if (id === "chat-bottom-stack") return dockEl;
        return null;
      },
      querySelector: () => null,
      querySelectorAll: () => [],
    },
    t: (s) => s,
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(msgmenuSource, sandbox, { filename: "web/js/msgmenu.js" });
  sandbox.initMessageActions();

  const clickHandler = streamListeners.get("click")?.[0];
  assert.ok(clickHandler, "click listener must be attached to #messages-stream");

  // Tap occluded bottom bubble: safeBottom = 735 - 10 = 725, actionsBottomBase = 795 => must scroll +70px
  clickHandler({
    target: {
      closest: (sel) => (sel === ".bubble" ? bubbleEl : null),
    },
  });
  assert.equal(rowClasses.has("actions-open"), true);
  assert.equal(streamScrollTop, 570, "stream must scroll down 70px so actions bottom sits 10px above composer top");
  assert.ok(markCalled >= 1, "must mark programmatic stream scroll");

  // Tap again to close, then tap a bubble already well above composer: scrollTop must stay untouched
  clickHandler({ target: { closest: (sel) => (sel === ".bubble" ? bubbleEl : null) } });
  assert.equal(rowClasses.has("actions-open"), false);
  actionsBottomBase = 400;
  const scrollBefore = streamScrollTop;
  clickHandler({ target: { closest: (sel) => (sel === ".bubble" ? bubbleEl : null) } });
  assert.equal(rowClasses.has("actions-open"), true);
  assert.equal(streamScrollTop, scrollBefore, "upper bubble above composer must not shift scrollTop");

  // Scheme C regression guards: tight 58px base + 6px asymptotic cap, differential agent parallax, and cohesive non-dialog row shift
  assert.ok(chatSource.includes("const baseReveal = 58;") && chatSource.includes("const overscrollCap = 6;"), "web swipe must cap reveal tightly at 58+6px");
  assert.ok(cssSource.includes(".message-row:not(.has-time-stage):not(:has(> .msg-swipe-stage))"), "non-dialog rows (Todolist/tool batches/subagents) must slide cohesively with bubbles");
  assert.ok(cssSource.includes("var(--mgy-time-drag, 0px) * -0.655"), "agent bubbles must use differential parallax to align flush with user/todolist rows");
});

test("Single-message Export MD exports exact bubble Markdown locally without ConvertTrajectoryToMarkdown", async () => {
  const msgmenuSource = fs.readFileSync(path.join(__dirname, "js/msgmenu.js"), "utf8");
  const chatSource = readBundledAsset(path.join(__dirname, "js/chat.js"));

  assert.doesNotMatch(
    msgmenuSource,
    /ConvertTrajectoryToMarkdown/,
    "bubble Export MD must not call full-trajectory ConvertTrajectoryToMarkdown"
  );
  assert.ok(
    chatSource.includes("setMessageRawMarkdown(item.id, item.text || \"\")"),
    "chat.js must record raw agent Markdown for both full render and streaming patch"
  );

  const rawStore = new Map();
  let rpcCalls = 0;
  const downloads = [];
  const toasts = [];
  let navTitle = "独立站点数据分析";

  const streamListeners = new Map();
  const streamEl = {
    addEventListener(type, fn) {
      if (!streamListeners.has(type)) streamListeners.set(type, []);
      streamListeners.get(type).push(fn);
    },
  };
  const toastEl = {
    id: "app-toast",
    className: "app-toast",
    setAttribute() {},
    classList: {
      add() {},
      remove() {},
    },
    set textContent(v) {
      toasts.push(v);
    },
    get textContent() {
      return toasts[toasts.length - 1] || "";
    },
  };

  let createdBlobParts = null;
  class FakeBlob {
    constructor(parts, opts) {
      this.parts = parts;
      this.type = opts?.type;
      createdBlobParts = parts;
    }
  }

  const sandbox = {
    console,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    RegExp,
    Blob: FakeBlob,
    URL: {
      createObjectURL: () => "blob:mock-md",
      revokeObjectURL: () => {},
    },
    navigator: {},
    setTimeout: () => 1,
    clearTimeout: () => {},
    activeCascadeId: "cid-1",
    currentTrajectories: {},
    rpc: async () => {
      rpcCalls += 1;
      throw new Error("RPC must not be called for single-message Markdown export");
    },
    getMessageRawMarkdown: (rowOrId) => {
      const id = typeof rowOrId === "string" ? rowOrId : rowOrId?.id;
      return rawStore.has(id) ? rawStore.get(id) : null;
    },
    document: {
      body: {
        appendChild() {},
      },
      getElementById(id) {
        if (id === "messages-stream") return streamEl;
        if (id === "app-toast") return toastEl;
        if (id === "chat-title-text") return { textContent: navTitle };
        return null;
      },
      createElement(tag) {
        if (tag === "a") {
          const a = {
            href: "",
            download: "",
            click() {
              downloads.push({
                fileName: a.download,
                content: createdBlobParts ? createdBlobParts.join("") : "",
              });
            },
            remove() {},
          };
          return a;
        }
        return toastEl;
      },
      querySelectorAll: () => [],
    },
    t: (s) => s,
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(msgmenuSource, sandbox, { filename: "web/js/msgmenu.js" });

  // 1. Export button must not carry data-feature="export" (works offline without LS ConvertTrajectoryToMarkdown)
  const agentActionsHtml = sandbox.buildMessageActionsHtml("agent");
  assert.ok(agentActionsHtml.includes('data-msg-action="export"'));
  assert.ok(!agentActionsHtml.includes('data-feature="export"'));

  // 2. Clicking export on a specific Agent row exports ONLY its raw Markdown verbatim (no RPC, no thinking/tools)
  const sampleMarkdown = "\n## 核心结论\n\n```swift\nlet answer = 42\n```\n\n| 列1 | 列2 |\n| --- | --- |\n| A | B |\n";
  rawStore.set("step-12", sampleMarkdown);
  const agentRow = {
    id: "step-12",
    classList: { contains: (c) => c === "agent", remove() {} },
    querySelector: () => ({ innerText: "PLAIN TEXT SHOULD NOT BE USED" }),
  };
  const exportBtn = {
    closest: (sel) => (sel === ".message-row" ? agentRow : null),
    getAttribute: (k) => (k === "data-msg-action" ? "export" : null),
  };
  sandbox.initMessageActions();
  const clickHandler = streamListeners.get("click")[0];
  await clickHandler({
    target: {
      closest: (sel) => (sel === ".msg-action-btn" ? exportBtn : null),
    },
  });

  assert.equal(rpcCalls, 0, "must not call RPC when exporting a single bubble");
  assert.equal(downloads.length, 1);
  assert.equal(downloads[0].fileName, "独立站点数据分析.md");
  assert.equal(downloads[0].content, `${sampleMarkdown.trim()}\n`);

  // 3. Generic placeholder session title falls back to first Markdown heading
  navTitle = "新对话";
  await sandbox.exportMessageMarkdown(agentRow);
  assert.equal(downloads.length, 2);
  assert.equal(downloads[1].fileName, "核心结论.md");

  // 4. Registered empty raw Markdown (e.g. still "执行中...") must show empty toast instead of exporting DOM placeholder text
  rawStore.set("step-empty", "");
  const emptyRow = {
    id: "step-empty",
    classList: { contains: (c) => c === "agent", remove() {} },
    querySelector: () => ({ innerText: "执行中..." }),
  };
  await sandbox.exportMessageMarkdown(emptyRow);
  assert.equal(downloads.length, 2, "must not download placeholder DOM text");
  assert.equal(toasts[toasts.length - 1], "会话内容为空，没有可导出的内容");
});

test("Web user message actions hide guest-share button while conversation has an active share", async () => {
  const msgmenuSource = fs.readFileSync(path.join(repoRoot, "web/js/msgmenu.js"), "utf8");
  const guestShareHostSource = fs.readFileSync(path.join(repoRoot, "web/js/guest_share_host.js"), "utf8");

  const makeClassList = (initial = []) => {
    const set = new Set(initial);
    return {
      add: (...cls) => cls.forEach((c) => set.add(c)),
      remove: (...cls) => cls.forEach((c) => set.delete(c)),
      contains: (c) => set.has(c),
      toggle: (c, force) => {
        if (force === undefined) {
          if (set.has(c)) {
            set.delete(c);
            return false;
          }
          set.add(c);
          return true;
        }
        if (force) set.add(c);
        else set.delete(c);
        return Boolean(force);
      },
    };
  };

  const guestShareBtn = {
    classList: makeClassList(["msg-action-btn"]),
    closest: (sel) => (sel === ".message-row" ? userRow : null),
    getAttribute: (k) => (k === "data-msg-action" ? "guest-share" : null),
  };
  const userRow = {
    classList: makeClassList(["message-row", "user"]),
    getAttribute: (k) => (k === "data-step-index" ? "4" : null),
    querySelector: (sel) => {
      if (sel === ".msg-actions") return { getAttribute: () => "user" };
      if (sel === '.msg-action-btn[data-msg-action="guest-share"]') return guestShareBtn;
      return null;
    },
  };
  const userBubble = {
    classList: makeClassList(["bubble"]),
    closest: (sel) => (sel === ".message-row" ? userRow : null),
  };

  const streamListeners = new Map();
  const streamEl = {
    addEventListener(type, fn) {
      const list = streamListeners.get(type) || [];
      list.push(fn);
      streamListeners.set(type, list);
    },
    querySelector: () => null,
    querySelectorAll: (sel) => {
      if (sel === '.msg-action-btn[data-msg-action="guest-share"]') return [guestShareBtn];
      if (sel === ".message-row.user") return [userRow];
      return [];
    },
  };
  let barEl = null;
  const viewChatEl = {
    insertBefore(el) {
      barEl = el;
    },
  };
  const bodyChildren = [];
  const headChildren = [];

  const sandbox = {
    console,
    setTimeout: () => 0,
    clearTimeout: () => {},
    setInterval: () => 0,
    clearInterval: () => {},
    activeCascadeId: "cid-share-gate",
    t: (s) => s,
    getSelection: () => null,
    document: {
      head: { appendChild: (el) => headChildren.push(el) },
      body: { appendChild: (el) => bodyChildren.push(el) },
      createElement: (tag) => ({
        tagName: tag.toUpperCase(),
        id: "",
        className: "",
        innerHTML: "",
        textContent: "",
        classList: makeClassList(),
        addEventListener() {},
        querySelectorAll: () => [],
        remove() {},
      }),
      getElementById: (id) => {
        if (id === "messages-stream") return streamEl;
        if (id === "view-chat") return viewChatEl;
        if (id === "mgy-guest-share-bar") return barEl;
        return null;
      },
      querySelectorAll: () => [],
    },
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(guestShareHostSource, sandbox, { filename: "web/js/guest_share_host.js" });
  vm.runInContext(msgmenuSource, sandbox, { filename: "web/js/msgmenu.js" });
  sandbox.initMessageActions();
  const clickHandler = streamListeners.get("click")[0];

  // 1. No active share: button is visible in generated HTML and existing DOM
  const beforeHtml = sandbox.buildMessageActionsHtml("user");
  assert.ok(beforeHtml.includes('class="msg-action-btn" data-msg-action="guest-share"'));
  assert.equal(guestShareBtn.classList.contains("hidden"), false);

  // 2. Active share arrives via stream: existing button is hidden and new HTML hides it too
  sandbox.GuestShareHost.onStreamUpdate({
    cascadeId: "cid-share-gate",
    guestShare: {
      shareId: "sh-1",
      cascadeId: "cid-share-gate",
      fromStepIndex: 2,
      mode: "collaborate",
      status: "active",
      permissionMode: "auto",
      remainingSeconds: 105,
    },
  });
  assert.equal(sandbox.GuestShareHost.hasActiveShare("cid-share-gate"), true);
  assert.equal(guestShareBtn.classList.contains("hidden"), true);
  const duringShareHtml = sandbox.buildMessageActionsHtml("user");
  assert.ok(duringShareHtml.includes('class="msg-action-btn hidden" data-msg-action="guest-share"'));

  // 3. Opening action bar or attempting to trigger guest-share while active keeps it hidden and does not open modal
  guestShareBtn.classList.remove("hidden");
  await clickHandler({
    target: {
      closest: (sel) => (sel === ".bubble" ? userBubble : null),
    },
  });
  assert.equal(guestShareBtn.classList.contains("hidden"), true);

  await clickHandler({
    target: {
      closest: (sel) => (sel === ".msg-action-btn" ? guestShareBtn : null),
    },
  });
  sandbox.GuestShareHost.openCreateModal("cid-share-gate", 4, 2);
  assert.equal(bodyChildren.length, 0, "must not open create-share modal while conversation is already actively shared");

  // 4. Share expires -> button becomes visible again
  sandbox.GuestShareHost.onStreamUpdate({
    cascadeId: "cid-share-gate",
    guestShare: {
      shareId: "sh-1",
      cascadeId: "cid-share-gate",
      fromStepIndex: 2,
      mode: "collaborate",
      status: "expired",
      permissionMode: "strict",
      remainingSeconds: 0,
    },
  });
  assert.equal(sandbox.GuestShareHost.hasActiveShare("cid-share-gate"), false);
  assert.equal(guestShareBtn.classList.contains("hidden"), false);
  const afterExpireHtml = sandbox.buildMessageActionsHtml("user");
  assert.ok(afterExpireHtml.includes('class="msg-action-btn" data-msg-action="guest-share"'));

  // 5. Re-activating then revoking (guestShare omitted) restores visibility cleanly
  sandbox.GuestShareHost.onStreamUpdate({
    cascadeId: "cid-share-gate",
    guestShare: {
      shareId: "sh-2",
      cascadeId: "cid-share-gate",
      fromStepIndex: 4,
      mode: "readonly",
      status: "active",
      permissionMode: "strict",
      remainingSeconds: 3600,
    },
  });
  assert.equal(guestShareBtn.classList.contains("hidden"), true);
  sandbox.GuestShareHost.onStreamUpdate({ cascadeId: "cid-share-gate" });
  assert.equal(guestShareBtn.classList.contains("hidden"), false);
});

test("MgyTurnOutline.getTurnNumberForStep resolves true turn number for windowed DOM guest-share creation", async () => {
  const outlineSource = fs.readFileSync(path.join(repoRoot, "web/js/shared/turn_outline.js"), "utf8");
  const msgmenuSource = fs.readFileSync(path.join(repoRoot, "web/js/msgmenu.js"), "utf8");

  const makeClassList = (initial = []) => {
    const s = new Set(initial);
    return {
      add: (...c) => c.forEach((x) => s.add(x)),
      remove: (...c) => c.forEach((x) => s.delete(x)),
      toggle: (c, force) => (force === undefined ? (s.has(c) ? s.delete(c) : s.add(c)) : (force ? s.add(c) : s.delete(c))),
      contains: (c) => s.has(c),
    };
  };

  let clickHandler = null;
  const userRow = {
    classList: makeClassList(["message-row", "user"]),
    getAttribute: (k) => (k === "data-step-index" ? "15" : null),
    querySelector: () => null,
    querySelectorAll: () => [],
  };
  const guestShareBtn = {
    getAttribute: (k) => (k === "data-msg-action" ? "guest-share" : null),
    closest: (sel) => (sel === ".message-row" ? userRow : null),
  };
  const streamEl = {
    dataset: { turnOutlineDrivenByChat: "1" },
    addEventListener: (ev, fn) => { if (ev === "click") clickHandler = fn; },
    querySelectorAll: (sel) => (sel === ".message-row.user" ? [userRow] : []),
  };
  const openedArgs = [];

  const sandbox = {
    console,
    setTimeout,
    clearTimeout,
    requestAnimationFrame: (fn) => fn(),
    activeCascadeId: "cid-windowed",
    t: (s) => s,
    GuestShareHost: {
      hasActiveShare: () => false,
      openCreateModal: (...args) => openedArgs.push(args),
    },
    document: {
      readyState: "complete",
      head: { appendChild: () => {} },
      body: { appendChild: () => {} },
      createElement: () => ({ id: "", textContent: "", style: {}, classList: makeClassList() }),
      getElementById: (id) => (id === "messages-stream" ? streamEl : null),
      querySelectorAll: () => [],
      addEventListener: () => {},
    },
    window: null,
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(outlineSource, sandbox, { filename: "web/js/shared/turn_outline.js" });
  vm.runInContext(msgmenuSource, sandbox, { filename: "web/js/msgmenu.js" });
  sandbox.initMessageActions();

  // Simulate Go TurnOutlineItem JSON shape for a 10-turn conversation where DOM only loaded step 15 (Turn 6).
  sandbox.MgyTurnOutline.update("cid-windowed", [
    { turnIndex: 1, startStepIndex: 0, promptSummary: "Turn 1" },
    { turnIndex: 6, startStepIndex: 15, promptSummary: "Turn 6" },
  ]);
  assert.equal(sandbox.MgyTurnOutline.getTurnNumberForStep("cid-windowed", 15), 6);

  await clickHandler({
    target: {
      closest: (sel) => (sel === ".msg-action-btn" ? guestShareBtn : null),
    },
  });
  assert.deepEqual(openedArgs, [["cid-windowed", 15, 6]]);
});

test("GuestShareHost opens inline permission menu from active collaborate pill and syncs live permission immediately", async () => {
  const guestShareHostSource = fs.readFileSync(path.join(repoRoot, "web/js/guest_share_host.js"), "utf8");
  const makeClassList = (initial = []) => {
    const s = new Set(initial);
    return {
      add: (...c) => c.forEach((x) => s.add(x)),
      remove: (...c) => c.forEach((x) => s.delete(x)),
      toggle: (c, force) => (force === undefined ? (s.has(c) ? s.delete(c) : s.add(c)) : (force ? s.add(c) : s.delete(c))),
      contains: (c) => s.has(c),
    };
  };

  let barEl = null;
  const permMenuEl = { id: "phase3-perm-menu", dataset: {}, classList: makeClassList(["p3-popover-menu", "hidden"]) };
  const openCalls = [];
  const fetchCalls = [];
  const sandbox = {
    console,
    setTimeout,
    clearTimeout,
    setInterval: () => 1,
    clearInterval: () => {},
    activeCascadeId: "cid-inline-perm",
    t: (s) => s,
    showToast: () => {},
    fetch: async (url, opts) => {
      fetchCalls.push({ url, opts });
      return {
        ok: true,
        status: 200,
        json: async () => ({
          share_id: "sh-inline",
          cascade_id: "cid-inline-perm",
          from_step_index: 2,
          mode: "collaborate",
          status: "active",
          permission_mode: "strict",
          remaining_seconds: 3600,
        }),
      };
    },
    Phase3: {
      openPermMenu(rect, placement) {
        openCalls.push({ rect, placement });
        permMenuEl.classList.remove("hidden");
      },
    },
    document: {
      head: { appendChild: () => {} },
      body: { appendChild: () => {} },
      createElement: (tag) => {
        const el = {
          tagName: tag.toUpperCase(),
          id: "",
          className: "",
          innerHTML: "",
          textContent: "",
          style: {},
          classList: makeClassList(),
          onclick: null,
        };
        if (tag === "div") barEl = el;
        return el;
      },
      getElementById: (id) => {
        if (id === "view-chat") return { insertBefore: (node) => { barEl = node; } };
        if (id === "messages-stream") return { querySelector: () => null, querySelectorAll: () => [] };
        if (id === "mgy-guest-share-bar") return barEl;
        if (id === "phase3-perm-menu") return permMenuEl;
        return null;
      },
      querySelectorAll: () => [],
    },
    window: null,
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(guestShareHostSource, sandbox, { filename: "web/js/guest_share_host.js" });

  // 1. Active collaborate mode renders caret affordance & aria-haspopup="menu"
  sandbox.GuestShareHost.onStreamUpdate({
    cascadeId: "cid-inline-perm",
    guestShare: {
      shareId: "sh-inline",
      cascadeId: "cid-inline-perm",
      fromStepIndex: 2,
      mode: "collaborate",
      status: "active",
      permissionMode: "strict",
      remainingSeconds: 3600,
    },
  });
  assert.ok(barEl.innerHTML.includes("mgy-share-seg-caret"), "active collaborate pill must render caret");
  assert.ok(barEl.innerHTML.includes('aria-haspopup="menu"'), "active collaborate pill must set aria-haspopup=menu");

  // 2. Clicking active collaborate pill opens Phase3 permission menu below-left, second click toggles closed
  const fakeRect = { left: 16, right: 112, bottom: 92, top: 66 };
  const fakeBtn = {
    getAttribute: (k) => (k === "data-share-act" ? "mode-collaborate" : null),
    getBoundingClientRect: () => fakeRect,
  };
  let stopped = 0;
  await barEl.onclick({
    target: { closest: (sel) => (sel === "[data-share-act]" ? fakeBtn : null) },
    stopPropagation: () => { stopped += 1; },
  });
  assert.equal(openCalls.length, 1);
  assert.equal(openCalls[0].placement, "below-left");
  assert.equal(permMenuEl.dataset.anchor, "guest-share");
  assert.equal(stopped, 1);
  assert.equal(fetchCalls.length, 0, "clicking already-active collaborate pill must not PATCH mode");

  await barEl.onclick({
    target: { closest: (sel) => (sel === "[data-share-act]" ? fakeBtn : null) },
    stopPropagation: () => { stopped += 1; },
  });
  assert.equal(permMenuEl.classList.contains("hidden"), true, "second click must toggle permission menu closed");

  // 3. syncLivePermissionMode immediately updates bar class and Auto label
  sandbox.GuestShareHost.syncLivePermissionMode("cid-inline-perm", "auto");
  assert.ok(barEl.className.includes("is-auto"), "syncLivePermissionMode(auto) must update bar border class");
  assert.ok(barEl.innerHTML.includes("Auto 协作"), "syncLivePermissionMode(auto) must update collaborate pill label");

  // 4. Readonly mode hides caret and clicking collaborate pill still PATCHes mode instead of opening menu
  sandbox.GuestShareHost.onStreamUpdate({
    cascadeId: "cid-inline-perm",
    guestShare: {
      shareId: "sh-inline",
      cascadeId: "cid-inline-perm",
      fromStepIndex: 2,
      mode: "readonly",
      status: "active",
      permissionMode: "strict",
      remainingSeconds: 3600,
    },
  });
  assert.equal(barEl.innerHTML.includes("mgy-share-seg-caret"), false, "readonly mode must not render caret");
  await barEl.onclick({
    target: { closest: (sel) => (sel === "[data-share-act]" ? fakeBtn : null) },
    stopPropagation: () => {},
  });
  assert.equal(fetchCalls.length, 1, "clicking inactive collaborate pill in readonly mode must PATCH mode=collaborate");
  assert.equal(openCalls.length, 1, "readonly -> collaborate click must not open permission menu");
});
