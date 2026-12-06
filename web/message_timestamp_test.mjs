import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { webcrypto } from "node:crypto";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "..");

const e2eeSource = fs.readFileSync(path.join(__dirname, "js/e2ee.js"), "utf8");
const swSource = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");
const coreSource = fs.readFileSync(path.join(__dirname, "js/core.js"), "utf8");
const navSource = fs.readFileSync(path.join(__dirname, "js/nav.js"), "utf8");
const chatSource = fs.readFileSync(path.join(__dirname, "js/chat.js"), "utf8");
const actionsSource = fs.readFileSync(path.join(__dirname, "js/actions.js"), "utf8");
const v233Source = fs.readFileSync(path.join(__dirname, "js/v233.js"), "utf8");
const initSource = fs.readFileSync(path.join(__dirname, "js/init.js"), "utf8");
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

test("Scheme A message timestamps: smart dividers, AI duration, action copy-time pill, and turn outline time", () => {
  const chatSource = fs.readFileSync(path.join(__dirname, "js/chat.js"), "utf8");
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

  assert.equal(mt.dividerLabel(t1, "", now), "今天 16:20");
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

  const agentHtml = sandbox.generateItemHtml(items[1], false, false, false);
  assert.ok(agentHtml.includes("msg-swipe-stage"), "agent row must include swipe stage");
  assert.ok(agentHtml.includes("msg-time-rail"), "agent row must include time rail");
  assert.ok(agentHtml.includes("16:21:02"), "agent time rail must show seconds");
  assert.ok(agentHtml.includes("用时 57s"), "agent time rail must show AI duration");
  assert.ok(agentHtml.includes('data-msg-action="copy-time"'), "agent actions must include copy-time pill");

  // turn_outline.js preserves timestamp and renders .mgy-outline-turn-time
  sandbox.MgyTurnOutline.update("cid-ts-1", [
    { turnNumber: 1, stepIndex: 0, prompt: "First turn", timestamp: t1 },
    { turnNumber: 2, stepIndex: 2, prompt: "Second turn", timestamp: t3 },
  ]);
  sandbox.MgyTurnOutline.openSheet();
  assert.ok(mockListEl.innerHTML.includes("mgy-outline-turn-time"), "turn outline must render timestamp");
  assert.ok(mockListEl.innerHTML.includes("16:20") && mockListEl.innerHTML.includes("16:27"), "turn outline must show minute-precision timestamps");

  // P0-1 regression guard: .message-row.user must stay right-aligned for optimistic/queued/error rows without .msg-swipe-stage
  const cssSource = fs.readFileSync(path.join(__dirname, "style.css"), "utf8");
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
  const desktopToolsSrc = fs.readFileSync(path.join(repoRoot, "internal/proxy/desktop_power_tools.js"), "utf8");
  assert.ok(desktopToolsSrc.includes('if (n < 1000) return "<1s";'), "desktop fmtDurationMs must render sub-second as <1s");
  assert.ok(!desktopToolsSrc.includes("Math.max(1, Math.round(n / 100) / 10)"), "must not contain broken Math.max(1, ...) sub-second formula");
  assert.ok(desktopToolsSrc.includes('stepList.querySelectorAll(".mgy-msg-time-hover").forEach'), "empty conversation must clear stale desktop hover chips");
});
