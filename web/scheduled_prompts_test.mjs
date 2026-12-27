import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";
import { readBundledAsset } from "./test_asset_loader.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const schedSrc = fs.readFileSync(path.join(__dirname, "js/chat/10-scheduled-prompts.js"), "utf8");
const schedCss = fs.readFileSync(path.join(__dirname, "css/17-scheduled-prompts.css"), "utf8");
const htmlSrc = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");

function makeClassList(initial = []) {
  const set = new Set(initial);
  return {
    add: (...cs) => cs.forEach((c) => set.add(c)),
    remove: (...cs) => cs.forEach((c) => set.delete(c)),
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
    toArray: () => Array.from(set),
  };
}

function makeMockEl(id, initialClasses = []) {
  const attrs = new Map();
  const listeners = new Map();
  const el = {
    id,
    innerHTML: "",
    textContent: "",
    value: "",
    disabled: false,
    open: false,
    returnValue: "",
    children: [],
    dataset: {},
    style: {},
    classList: makeClassList(initialClasses),
    setAttribute: (k, v) => attrs.set(k, String(v)),
    getAttribute: (k) => (attrs.has(k) ? attrs.get(k) : null),
    removeAttribute: (k) => attrs.delete(k),
    querySelector: () => null,
    querySelectorAll: () => [],
    closest: () => null,
    contains: () => false,
    getBoundingClientRect: () => ({ left: 16, right: 50, top: 600, bottom: 632, width: 34, height: 32 }),
    addEventListener: (ev, fn) => {
      if (!listeners.has(ev)) listeners.set(ev, []);
      listeners.get(ev).push(fn);
    },
    removeEventListener: () => {},
    dispatchEvent: (ev) => {
      for (const fn of listeners.get(ev.type) || []) fn(ev);
    },
    showModal() {
      this.open = true;
    },
    close(rv = "") {
      this.returnValue = rv;
      this.open = false;
      this.dispatchEvent({ type: "close" });
    },
    focus() {},
  };
  return el;
}

function createSandbox({ activeCascadeId = "cid-1", queue = [], quotas = null, fetchHandler = null } = {}) {
  const elements = new Map();
  for (const [id, cls] of [
    ["scheduled-messages-card", ["hidden"]],
    ["scheduled-badge-count", []],
    ["scheduled-error-pill", ["hidden"]],
    ["scheduled-next-pill", ["hidden"]],
    ["scheduled-expand-label", []],
    ["scheduled-content-wrapper", []],
    ["scheduled-top-status", ["hidden"]],
    ["scheduled-items-list", []],
    ["schedule-prompt-modal", []],
    ["sched-modal-title", []],
    ["btn-sched-cancel", []],
    ["btn-sched-submit", []],
    ["sched-modal-error", ["hidden"]],
    ["sched-prompt-textarea", []],
    ["sched-char-count", []],
    ["sched-model-select", []],
    ["sched-att-pill", ["hidden"]],
    ["sched-preset-grid", []],
    ["sched-date-input", []],
    ["sched-time-input", []],
    ["sched-countdown-pill", []],
    ["sched-existing-hint", ["hidden"]],
    ["sched-grace-text", []],
    ["sched-detail-modal", []],
    ["sched-detail-title", []],
    ["sched-detail-body", []],
    ["sched-detail-foot", []],
    ["chat-input", []],
    ["btn-add-image", []],
    ["image-file-input", []],
  ]) {
    elements.set(id, makeMockEl(id, cls));
  }
  const arrowEl = makeMockEl("arrow", []);
  elements.get("scheduled-messages-card").querySelector = (sel) => (sel === ".expand-arrow" ? arrowEl : null);

  const storage = new Map();
  const toasts = [];
  const fetchCalls = [];

  const sandbox = {
    console,
    Date,
    Math,
    Number,
    String,
    Boolean,
    Array,
    Object,
    Set,
    Map,
    JSON,
    RegExp,
    Error,
    Promise,
    encodeURIComponent,
    setTimeout,
    clearTimeout,
    setInterval,
    clearInterval,
    requestAnimationFrame: (fn) => fn(),
    performance: { now: () => 1000 },
    HTMLDialogElement: { prototype: {} },
    activeCascadeId,
    activeModel: "gemini-4-neon-high",
    pendingImages: [],
    pendingAttachments: [],
    LocalQueueManager: { queue },
    currentCockpitQuotas: quotas,
    modelCatalog: {
      models: [
        { id: "gemini-4-neon-high", name: "Gemini 4 Neon (High)", provider: "gemini" },
        { id: "claude-opus-5-5-high", name: "Claude Opus 5.5 (High)", provider: "claude" },
      ],
    },
    modelProviderKind: (id) => (String(id).includes("claude") ? "claude" : "gemini"),
    modelDisplayName: (id) => (String(id).includes("claude") ? "Claude Opus 5.5 (High)" : "Gemini 4 Neon (High)"),
    allSortedModelOptions: () => sandbox.modelCatalog.models,
    showToast: (msg) => toasts.push(msg),
    t: (s) => s,
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
    },
    document: {
      documentElement: { dir: "ltr" },
      body: {
        appendChild: (el) => {
          if (el && el.id) elements.set(el.id, el);
        },
      },
      getElementById: (id) => elements.get(id) || null,
      createElement: (tag) => makeMockEl(`created-${tag}`, []),
      addEventListener: () => {},
      removeEventListener: () => {},
    },
    fetch: async (url, init = {}) => {
      fetchCalls.push({ url, init });
      if (fetchHandler) return fetchHandler(url, init);
      return { ok: true, status: 200, json: async () => ({ ok: true }) };
    },
    innerWidth: 390,
    innerHeight: 844,
    addEventListener: () => {},
    removeEventListener: () => {},
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(schedSrc, sandbox, { filename: "web/js/chat/10-scheduled-prompts.js" });
  return { sandbox, mgr: sandbox.window.ScheduledQueueManager, elements, toasts, fetchCalls };
}

test("ScheduledQueueManager sorts missed/failed first, auto-expands on errors, and auto-collapses when coexisting with LocalQueueManager", () => {
  const now = Date.now();
  const { mgr, elements } = createSandbox({
    activeCascadeId: "cid-1",
    queue: [{ id: "q1", text: "queued item" }],
  });

  // 1. Scheduled-only while queue is active -> auto-collapsed slim bar
  mgr.syncFromServer("cid-1", [
    { id: "s2", cascadeId: "cid-1", text: "Later", deliverAtMs: now + 7200_000, status: "scheduled" },
    { id: "s1", cascadeId: "cid-1", text: "Sooner", deliverAtMs: now + 3600_000, status: "scheduled", triggerKind: "quota_reset_5h" },
  ]);
  assert.equal(mgr.isExpanded, false, "should auto-collapse when coexisting with active LocalQueueManager");
  assert.equal(mgr.items[0].id, "s1", "earliest scheduled item should sort first");
  assert.equal(elements.get("scheduled-messages-card").classList.contains("hidden"), false);
  assert.equal(elements.get("scheduled-content-wrapper").classList.contains("collapsed"), true);
  assert.equal(elements.get("scheduled-badge-count").textContent, "2");

  // 2. When a missed item appears -> auto-expands even while LocalQueueManager is active, and pins missed to top
  mgr.syncFromServer("cid-1", [
    { id: "s1", cascadeId: "cid-1", text: "Sooner", deliverAtMs: now + 3600_000, status: "scheduled" },
    { id: "s-miss", cascadeId: "cid-1", text: "Missed prompt", deliverAtMs: now - 3600_000, status: "missed", lastError: "host slept" },
  ]);
  assert.equal(mgr.isExpanded, true, "must auto-expand whenever any item is missed or failed");
  assert.equal(mgr.items[0].id, "s-miss", "missed item must be pinned to top");
  assert.equal(elements.get("scheduled-messages-card").classList.contains("has-errors"), true);
  assert.equal(elements.get("scheduled-error-pill").classList.contains("hidden"), false);
  assert.match(elements.get("scheduled-items-list").innerHTML, /sched-ordinal-badge is-error/);
});

test("resolveModel5hResetMs uses live Gemini/Claude 5h reset_time + 1m and falls back when unavailable", () => {
  const now = Date.now();
  const gemReset = new Date(now + 2 * 3600_000).toISOString();
  const claudeReset = new Date(now + 4 * 3600_000).toISOString();
  const { mgr } = createSandbox({
    quotas: {
      current_account: {
        gemini_5h: { remaining_percent: 10, reset_time: gemReset },
        claude_5h: { remaining_percent: 0, reset_time: claudeReset },
      },
    },
  });

  const gemMs = mgr.resolveModel5hResetMs("gemini-4-neon-high");
  assert.equal(gemMs, Date.parse(gemReset) + 60_000);

  const claudeMs = mgr.resolveModel5hResetMs("claude-opus-5-5-high");
  assert.equal(claudeMs, Date.parse(claudeReset) + 60_000);

  // Fallback when no quota snapshot exists
  const emptyEnv = createSandbox({ quotas: null });
  assert.equal(emptyEnv.mgr.resolveModel5hResetMs("gemini-4-neon-high"), null);
});

test("create modal POSTs to /gateway/scheduled-prompts, clears composer, and updates card", async () => {
  const now = Date.now();
  const createdItem = {
    id: "sched-new-1",
    cascadeId: "cid-1",
    text: "Run nightly tests",
    deliverAtMs: now + 3600_000,
    triggerKind: "preset_1h",
    status: "scheduled",
    targetModel: "gemini-4-neon-high",
    targetModelName: "Gemini 4 Neon (High)",
  };
  const { mgr, elements, fetchCalls } = createSandbox({
    activeCascadeId: "cid-1",
    fetchHandler: async (url, init) => {
      if (url === "/gateway/scheduled-prompts" && init.method === "POST") {
        return { ok: true, status: 201, json: async () => ({ ok: true, item: createdItem, graceWindowSec: 1200 }) };
      }
      return { ok: true, status: 200, json: async () => ({}) };
    },
  });

  elements.get("chat-input").value = "Run nightly tests";
  mgr.openCreateModal();
  assert.equal(elements.get("schedule-prompt-modal").open, true);
  assert.equal(elements.get("sched-prompt-textarea").value, "Run nightly tests");

  await mgr._submitScheduleModal();

  const postCall = fetchCalls.find((c) => c.url === "/gateway/scheduled-prompts" && c.init.method === "POST");
  assert.ok(postCall, "expected POST /gateway/scheduled-prompts");
  const body = JSON.parse(postCall.init.body);
  assert.equal(body.cascadeId, "cid-1");
  assert.equal(body.text, "Run nightly tests");
  assert.equal(body.triggerKind, "preset_1h");
  assert.equal(body.draftScopeKey, "conv:cid-1");
  assert.equal(elements.get("chat-input").value, "", "composer should clear after scheduling");
  assert.equal(elements.get("schedule-prompt-modal").open, false, "modal should close on success");
  assert.equal(mgr.items.length, 1);
  assert.equal(mgr.items[0].id, "sched-new-1");
});

test("+ attachment menu renders 定时发送 at bottom, disables it on unsent drafts, and shows count badge on active chats", () => {
  const draftEnv = createSandbox({ activeCascadeId: "" });
  draftEnv.mgr.toggleAttachMenu(draftEnv.elements.get("btn-add-image"));
  const draftMenuHtml = draftEnv.elements.get("composer-attach-menu").innerHTML;
  assert.match(draftMenuHtml, /mgy-attach-menu-divider/);
  assert.match(draftMenuHtml, /data-attach-act="schedule"[^>]*disabled/);

  const activeEnv = createSandbox({ activeCascadeId: "cid-1" });
  activeEnv.mgr.syncFromServer("cid-1", [
    { id: "s1", cascadeId: "cid-1", text: "Ping", deliverAtMs: Date.now() + 3600_000, status: "scheduled" },
  ]);
  activeEnv.mgr.toggleAttachMenu(activeEnv.elements.get("btn-add-image"));
  const activeMenuHtml = activeEnv.elements.get("composer-attach-menu").innerHTML;
  assert.match(activeMenuHtml, /当前对话单次定时/);
  assert.doesNotMatch(activeMenuHtml, /空闲长按发送键亦可/);
  assert.match(activeMenuHtml, /mgy-attach-sched-badge">1</);
  assert.doesNotMatch(activeMenuHtml, /data-attach-act="schedule"[^>]*disabled/);
});

test("edit modal PUTs updated schedule, sendNow POSTs /send-now, remove DELETEs, and detail modal opens", async () => {
  const now = Date.now();
  const initialItem = {
    id: "sched-edit-1",
    cascadeId: "cid-1",
    text: "Initial prompt",
    deliverAtMs: now - 1800_000,
    triggerKind: "preset_15m",
    status: "missed",
    lastError: "Host slept past grace window",
    targetModel: "gemini-4-neon-high",
    targetModelName: "Gemini 4 Neon (High)",
    attachmentCount: 2,
  };
  const { mgr, elements, fetchCalls } = createSandbox({
    activeCascadeId: "cid-1",
    fetchHandler: async (url, init) => {
      if (url.startsWith("/gateway/scheduled-prompts/sched-edit-1?") && init.method === "PUT") {
        const body = JSON.parse(init.body);
        return {
          ok: true,
          status: 200,
          json: async () => ({
            ok: true,
            item: { ...initialItem, text: body.text, deliverAtMs: body.deliverAtMs, status: "scheduled", lastError: "" },
          }),
        };
      }
      if (url.startsWith("/gateway/scheduled-prompts/sched-edit-1/send-now?") && init.method === "POST") {
        return { ok: true, status: 200, json: async () => ({ ok: true, id: "sched-edit-1", cascadeId: "cid-1" }) };
      }
      if (url.startsWith("/gateway/scheduled-prompts/sched-del-1?") && init.method === "DELETE") {
        return { ok: true, status: 200, json: async () => ({ ok: true, id: "sched-del-1", cascadeId: "cid-1" }) };
      }
      return { ok: true, status: 200, json: async () => ({ ok: true }) };
    },
  });

  mgr.syncFromServer("cid-1", [
    initialItem,
    { id: "sched-del-1", cascadeId: "cid-1", text: "Delete me", deliverAtMs: now + 7200_000, status: "scheduled" },
  ]);

  // Detail modal
  mgr.openDetailModal("sched-edit-1");
  assert.equal(elements.get("sched-detail-modal").open, true);
  assert.match(elements.get("sched-detail-body").innerHTML, /Initial prompt/);
  assert.match(elements.get("sched-detail-body").innerHTML, /Host slept past grace window/);

  // Edit modal on missed item defaults to future time and PUTs
  mgr.openEditModal("sched-edit-1");
  assert.equal(elements.get("schedule-prompt-modal").open, true);
  assert.equal(elements.get("sched-modal-error").classList.contains("hidden"), false);
  elements.get("sched-prompt-textarea").value = "Updated prompt";
  await mgr._submitScheduleModal();
  assert.ok(fetchCalls.some((c) => c.url.includes("/gateway/scheduled-prompts/sched-edit-1?") && c.init.method === "PUT"));
  assert.equal(mgr.items.find((i) => i.id === "sched-edit-1")?.text, "Updated prompt");
  assert.equal(mgr.items.find((i) => i.id === "sched-edit-1")?.status, "scheduled");

  // Send now
  await mgr.sendNow("sched-edit-1");
  assert.ok(fetchCalls.some((c) => c.url.includes("/gateway/scheduled-prompts/sched-edit-1/send-now?") && c.init.method === "POST"));
  assert.equal(mgr.items.some((i) => i.id === "sched-edit-1"), false);

  // Delete
  await mgr.remove("sched-del-1");
  assert.ok(fetchCalls.some((c) => c.url.includes("/gateway/scheduled-prompts/sched-del-1?") && c.init.method === "DELETE"));
  assert.equal(mgr.items.length, 0);
});

test("bundled web assets wire ScheduledQueueManager, + menu entry only (no Send long-press), list error reason, and enforce zero-magenta CSS", () => {
  const actionsSrc = readBundledAsset("js/actions.js");
  const chatSrc = readBundledAsset("js/chat.js");
  const navSrc = readBundledAsset("js/nav.js");

  assert.doesNotMatch(actionsSrc, /function canScheduleSendMessage\(/);
  assert.doesNotMatch(actionsSrc, /charging-schedule/);
  assert.match(chatSrc, /ScheduledQueueManager\.syncFromServer\(cascadeId,\s*data\.scheduledMessages \|\| \[\]\)/);
  assert.match(chatSrc, /ScheduledQueueManager\.syncFromServer\(cascadeId,\s*info\.scheduledMessages \|\| \[\]\)/);
  assert.match(navSrc, /item\.scheduledErrorMessage/);
  assert.match(navSrc, /conv-sched-error-reason/);
  assert.match(htmlSrc, /<dialog id="schedule-prompt-modal"/);
  assert.match(htmlSrc, /id="scheduled-messages-card"/);

  // AGENTS.md §9: zero magenta / purple / pink hex colors in scheduled prompts CSS declarations
  const strippedCss = schedCss.replace(/\/\*[\s\S]*?\*\//g, "");
  assert.doesNotMatch(strippedCss, /#(?:bf5af2|9333ea|a855f7|c026d3|d946ef|ec4899|ff00ff)/i);
  assert.doesNotMatch(strippedCss, /\b(?:magenta|fuchsia)\b/i);

  // Modern Web Guidance: native modal dialog must not add redundant role="dialog" or aria-modal
  const schedDialogTag = htmlSrc.match(/<dialog id="schedule-prompt-modal"[^>]*>/)?.[0] || "";
  assert.ok(schedDialogTag);
  assert.doesNotMatch(schedDialogTag, /role="dialog"|aria-modal/);

  // Modern Web Guidance: overscroll-behavior: contain on :modal and ::backdrop with overflow: hidden
  assert.match(strippedCss, /dialog\.sched-modal:modal[\s\S]*overscroll-behavior:\s*contain/);
  assert.match(strippedCss, /dialog\.sched-modal::backdrop[\s\S]*overflow:\s*hidden[\s\S]*overscroll-behavior:\s*contain/);
});
