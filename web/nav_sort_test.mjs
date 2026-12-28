import assert from "node:assert/strict";
import { readBundledAsset } from "./test_asset_loader.mjs";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const navSource = readBundledAsset(path.join(__dirname, "js/nav.js"));

function loadNavSortingHelpers({ nowMs = 1_796_430_000_000 } = {}) {
  let fakeNow = nowMs;
  class FakeDate extends Date {
    constructor(...args) {
      if (args.length === 0) {
        super(fakeNow);
      } else {
        super(...args);
      }
    }
    static now() {
      return fakeNow;
    }
  }

  const sandbox = {
    console,
    Date: FakeDate,
    RegExp,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Math,
    Promise,
    Error,
    JSON,
    setTimeout: () => 1,
    clearTimeout: () => {},
    setInterval: () => 1,
    clearInterval: () => {},
    window: { addEventListener: () => {} },
    localStorage: {
      getItem: () => null,
      setItem: () => {},
      removeItem: () => {},
    },
    document: {
      getElementById: () => null,
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener: () => {},
      body: { classList: { contains: () => false, add: () => {}, remove: () => {} } },
    },
    navigator: { onLine: true },
    location: { origin: "https://example.invalid", search: "", pathname: "/" },
    fetch: () => Promise.resolve({ ok: true, json: async () => ({}) }),
    t: (s) => s,
    escapeHtml: (s) => String(s ?? ""),
    DraftManager: { has: () => false, getDraft: () => null },
    isConversationListActive: () => true,
  };
  sandbox.globalThis = sandbox;
  sandbox.self = sandbox;

  vm.createContext(sandbox);
  vm.runInContext(navSource, sandbox, { filename: "web/js/nav.js" });

  return {
    sandbox,
    setNow(ms) {
      fakeNow = ms;
    },
    sortConversationsWithBranches: sandbox.sortConversationsWithBranches,
    applyConversationReorderBuffer: sandbox.applyConversationReorderBuffer,
    isConversationRunning: sandbox.isConversationRunning,
    isConversationUnread: sandbox.isConversationUnread,
    getConversationActiveTier: sandbox.getConversationActiveTier,
    getBranchAggregateStatus: sandbox.getBranchAggregateStatus,
    groupConversationsForSorting: sandbox.groupConversationsForSorting,
  };
}

test("recent sort bubbles idle parent with running /btw side branch above newer idle items", () => {
  const { sortConversationsWithBranches } = loadNavSortingHelpers();

  const items = [
    { id: "greeting", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-05T00:00:00Z" },
    { id: "surface", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-04T20:00:00Z" },
    { id: "surface-btw", status: "CASCADE_RUN_STATUS_IDLE", isSideQuestion: true, branchParentId: "surface", lastModifiedTime: "2026-12-04T20:00:00Z" },
    { id: "parent-1", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-04T14:00:00Z" },
    { id: "btw-1", status: "CASCADE_RUN_STATUS_RUNNING", isSideQuestion: true, branchParentId: "parent-1", lastModifiedTime: "2026-12-05T00:44:00Z" },
    { id: "parent-2", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-04T14:00:00Z" },
    { id: "btw-2a", status: "CASCADE_RUN_STATUS_IDLE", isSideQuestion: true, branchParentId: "parent-2", lastModifiedTime: "2026-12-04T15:00:00Z" },
    { id: "btw-2b", status: "CASCADE_RUN_STATUS_RUNNING", isSideQuestion: true, branchParentId: "parent-2", lastModifiedTime: "2026-12-05T00:45:00Z" },
  ];

  const sorted = sortConversationsWithBranches(items, { sortOrder: "recent" });
  assert.deepEqual(
    Array.from(sorted, (it) => it.id),
    ["parent-2", "btw-2b", "btw-2a", "parent-1", "btw-1", "greeting", "surface", "surface-btw"]
  );
});

test("recent sort respects pinned > action side branch > working side branch (including hasRunningTasks) > idle", () => {
  const { sortConversationsWithBranches, isConversationRunning } = loadNavSortingHelpers();

  const taskBranch = {
    id: "b-task",
    status: "CASCADE_RUN_STATUS_IDLE",
    hasRunningTasks: true,
    isSideQuestion: true,
    branchParentId: "p-task",
    lastModifiedTime: "2026-12-05T00:48:00Z",
  };
  assert.equal(isConversationRunning(taskBranch), true);

  const items = [
    { id: "idle-new", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-05T00:49:00Z" },
    { id: "p-task", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-04T10:00:00Z" },
    taskBranch,
    { id: "p-act", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-04T10:00:00Z" },
    { id: "b-act", status: "CASCADE_RUN_STATUS_IDLE", needsInput: true, isSideQuestion: true, branchParentId: "p-act", lastModifiedTime: "2026-12-05T00:40:00Z" },
    { id: "main-run", status: "CASCADE_RUN_STATUS_RUNNING", lastModifiedTime: "2026-12-05T00:50:00Z" },
    { id: "pinned", status: "CASCADE_RUN_STATUS_IDLE", annotations: { pinned: true }, lastModifiedTime: "2026-12-01T00:00:00Z" },
  ];

  const sorted = sortConversationsWithBranches(items, { sortOrder: "recent" });
  assert.deepEqual(
    Array.from(sorted, (it) => it.id),
    ["pinned", "p-act", "b-act", "main-run", "p-task", "b-task", "idle-new"]
  );
});

test("nested /btw side-question chain bubbles root parent and recently finished branch stays near top", () => {
  const { sortConversationsWithBranches } = loadNavSortingHelpers();

  const items = [
    { id: "idle-mid", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-05T00:10:00Z" },
    { id: "old-finished-parent", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-03T00:00:00Z" },
    { id: "just-finished-btw", status: "CASCADE_RUN_STATUS_IDLE", isSideQuestion: true, branchParentId: "old-finished-parent", lastModifiedTime: "2026-12-05T00:40:00Z" },
    { id: "nested-root", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-04T00:00:00Z" },
    { id: "nested-b1", status: "CASCADE_RUN_STATUS_IDLE", isSideQuestion: true, branchParentId: "nested-root", lastModifiedTime: "2026-12-04T01:00:00Z" },
    { id: "nested-b2", status: "CASCADE_RUN_STATUS_RUNNING", isSideQuestion: true, branchParentId: "nested-b1", lastModifiedTime: "2026-12-05T00:45:00Z" },
  ];

  const sorted = sortConversationsWithBranches(items, { sortOrder: "recent" });
  assert.deepEqual(
    Array.from(sorted, (it) => it.id),
    ["nested-root", "nested-b2", "nested-b1", "old-finished-parent", "just-finished-btw", "idle-mid"]
  );
});

test("reorder cooldown keeps parent and running side branch glued together and immediately bubbles newly running branch", () => {
  const t0 = 1_796_430_000_000;
  const { setNow, sortConversationsWithBranches, applyConversationReorderBuffer } = loadNavSortingHelpers({ nowMs: t0 });

  const initial = sortConversationsWithBranches([
    { id: "idle-1", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-05T00:10:00Z" },
    { id: "parent-1", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-04T10:00:00Z" },
    { id: "btw-1", status: "CASCADE_RUN_STATUS_IDLE", isSideQuestion: true, branchParentId: "parent-1", lastModifiedTime: "2026-12-04T10:00:00Z" },
  ]);
  assert.deepEqual(Array.from(applyConversationReorderBuffer(initial, false), (it) => it.id), ["idle-1", "parent-1", "btw-1"]);

  // 2s later (inside 8s cooldown), btw-1 starts running -> must immediately bypass cooldown and bubble parent-1 + btw-1!
  setNow(t0 + 2000);
  const runningSorted = sortConversationsWithBranches([
    { id: "idle-1", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-05T00:10:00Z" },
    { id: "parent-1", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-04T10:00:00Z" },
    { id: "btw-1", status: "CASCADE_RUN_STATUS_RUNNING", isSideQuestion: true, branchParentId: "parent-1", lastModifiedTime: "2026-12-05T00:45:00Z" },
  ]);
  assert.deepEqual(Array.from(applyConversationReorderBuffer(runningSorted, false), (it) => it.id), ["parent-1", "btw-1", "idle-1"]);

  // 2s later (still inside cooldown, no new running item): parent-1 + btw-1 must remain glued at the top without splitting!
  setNow(t0 + 4000);
  const nextPollSorted = sortConversationsWithBranches([
    { id: "idle-1", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-05T00:46:00Z" },
    { id: "parent-1", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-04T10:00:00Z" },
    { id: "btw-1", status: "CASCADE_RUN_STATUS_RUNNING", isSideQuestion: true, branchParentId: "parent-1", lastModifiedTime: "2026-12-05T00:45:00Z" },
  ]);
  assert.deepEqual(Array.from(applyConversationReorderBuffer(nextPollSorted, false), (it) => it.id), ["parent-1", "btw-1", "idle-1"]);
});

test("creation sort does not bubble running side branch above newer creation", () => {
  const { sortConversationsWithBranches } = loadNavSortingHelpers();

  const items = [
    { id: "older-parent", status: "CASCADE_RUN_STATUS_IDLE", createdTime: "2026-12-04T00:00:00Z", lastModifiedTime: "2026-12-04T00:00:00Z" },
    { id: "running-btw", status: "CASCADE_RUN_STATUS_RUNNING", isSideQuestion: true, branchParentId: "older-parent", createdTime: "2026-12-05T00:45:00Z", lastModifiedTime: "2026-12-05T00:45:00Z" },
    { id: "newer-main", status: "CASCADE_RUN_STATUS_IDLE", createdTime: "2026-12-05T00:00:00Z", lastModifiedTime: "2026-12-05T00:00:00Z" },
  ];

  const sorted = sortConversationsWithBranches(items, { sortOrder: "created" });
  assert.deepEqual(Array.from(sorted, (it) => it.id), ["newer-main", "older-parent", "running-btw"]);
});

test("side questions never show unread state, keep active statuses, and restore unread after promotion", () => {
  const { isConversationUnread, getConversationActiveTier, getBranchAggregateStatus } = loadNavSortingHelpers();

  const sideIdleUnviewed = {
    id: "side-idle",
    status: "CASCADE_RUN_STATUS_IDLE",
    stepCount: 4,
    isSideQuestion: true,
    isUnread: true,
    activeTier: 3,
    lastModifiedTime: "2026-12-05T00:45:00Z",
    annotations: { markedAsUnread: true },
  };
  assert.equal(isConversationUnread(sideIdleUnviewed), false);
  assert.equal(getConversationActiveTier(sideIdleUnviewed), -1);
  assert.equal(getBranchAggregateStatus([sideIdleUnviewed]), "none");

  const sideRunning = {
    id: "side-run",
    status: "CASCADE_RUN_STATUS_RUNNING",
    stepCount: 4,
    isSideQuestion: true,
    lastModifiedTime: "2026-12-05T00:45:00Z",
  };
  assert.equal(isConversationUnread(sideRunning), false);
  assert.equal(getConversationActiveTier(sideRunning), 1);
  assert.equal(getBranchAggregateStatus([sideIdleUnviewed, sideRunning]), "working");

  const sideAction = {
    id: "side-act",
    status: "CASCADE_RUN_STATUS_IDLE",
    needsInput: true,
    stepCount: 4,
    isSideQuestion: true,
    lastModifiedTime: "2026-12-05T00:45:00Z",
  };
  assert.equal(getConversationActiveTier(sideAction), 0);
  assert.equal(getBranchAggregateStatus([sideIdleUnviewed, sideAction]), "action");

  const promotedStandalone = {
    id: "promoted-main",
    status: "CASCADE_RUN_STATUS_IDLE",
    stepCount: 5,
    isSideQuestion: false,
    branchParentId: "parent-1",
    forkStepIndex: -1,
    lastModifiedTime: "2026-12-05T00:45:00Z",
  };
  assert.equal(isConversationUnread(promotedStandalone), true);
  assert.equal(getConversationActiveTier(promotedStandalone), 3);
});

function loadNavRenderHarness() {
  const storage = new Map();
  const pushedPatches = [];
  const listEl = {
    innerHTML: "",
    childElementCount: 0,
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener: () => {},
    classList: { contains: () => false, add: () => {}, remove: () => {} },
  };
  const stickyEl = {
    innerHTML: "",
    classList: { add: () => {}, remove: () => {}, contains: () => false },
  };
  const sandbox = {
    console,
    Date,
    RegExp,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Math,
    Promise,
    Error,
    JSON,
    setTimeout: () => 1,
    clearTimeout: () => {},
    setInterval: () => 1,
    clearInterval: () => {},
    requestAnimationFrame: (cb) => cb(),
    window: {
      addEventListener: () => {},
      matchMedia: () => ({ matches: true }),
      I18n: { isZhHans: () => true, isZh: () => true, getLang: () => "zh-CN" },
      WorkbenchPrefs: {
        folderCollapse: () => false,
        filterOverflow: () => false,
        branchBadge: () => false,
        isFloatingComposerEnabled: () => false,
      },
      MgyDraftsSync: { listSessionDrafts: () => [] },
    },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    document: {
      getElementById: (id) => {
        if (id === "conversations-list") return listEl;
        if (id === "conversations-sticky-header") return stickyEl;
        return null;
      },
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener: () => {},
      body: { classList: { contains: () => false, add: () => {}, remove: () => {} } },
    },
    navigator: { onLine: true },
    location: { origin: "https://example.invalid", search: "", pathname: "/" },
    fetch: (url, opts = {}) => {
      if (url === "/gateway/conversation-order" && opts.method === "POST") {
        pushedPatches.push(JSON.parse(opts.body));
      }
      return Promise.resolve({ ok: true, json: async () => ({}) });
    },
    t: (s) => s,
    escapeHtml: (s) => String(s ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;"),
    DraftManager: { has: () => false, getDraft: () => null },
    isConversationListActive: () => true,
    formatConversationTitle: (ann, sum, fb) => ann?.title || sum || fb || "Untitled",
    formatRelativeTime: () => "1m",
    formatConvPrBadge: () => "",
    isSubagentSummary: () => false,
    renderCloudIconHtml: () => "",
    renderSideQuestionIconHtml: () => "",
    renderScheduledAlarmIconHtml: () => "",
    renderMutedBellIconHtml: () => "",
    scheduleWebActiveTasksPrefetch: () => {},
    syncSplitSelectedCard: () => {},
    syncReturnedConversationCard: () => {},
    updateAppBadgeFromList: () => {},
    activeCascadeId: "",
    activeDraftSession: null,
  };
  sandbox.globalThis = sandbox;
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(navSource, sandbox, { filename: "web/js/nav.js" });
  return { sandbox, listEl, storage, pushedPatches };
}

test("PWA grouped mode extracts cross-project pinned conversations into top Pinned section without duplicating and keeps collapse local-only", () => {
  const { sandbox, listEl, storage, pushedPatches } = loadNavRenderHarness();
  const orderState = sandbox.window.gatewayOrderState;
  orderState.pinnedConversationOrder = ["pin-chat", "pin-alpha"];
  orderState.customFolderOrder = ["project:proj-old", "project:proj-new"];
  orderState.folderOrderAnchored = false;
  sandbox.localStorage.setItem("mgy_group_by_workspace", "1");

  const summaries = {
    "pin-alpha": {
      summary: "Pinned In Alpha",
      status: "CASCADE_RUN_STATUS_IDLE",
      lastModifiedTime: "2026-12-26T08:00:00Z",
      workspaceName: "AlphaRepo",
      trajectoryMetadata: { projectId: "proj-alpha" },
      annotations: { pinned: true, title: "Pinned In Alpha" },
    },
    "pin-chat": {
      summary: "Pinned Standalone",
      status: "CASCADE_RUN_STATUS_IDLE",
      lastModifiedTime: "2026-12-25T08:00:00Z",
      workspaceName: "Chat",
      trajectoryMetadata: { projectId: "outside-of-project" },
      annotations: { pinned: true, title: "Pinned Standalone" },
    },
    "reg-new": {
      summary: "Recent Project Conv",
      status: "CASCADE_RUN_STATUS_IDLE",
      lastModifiedTime: "2026-12-26T09:00:00Z",
      workspaceName: "NewRepo",
      trajectoryMetadata: { projectId: "proj-new" },
    },
    "reg-old": {
      summary: "Older Project Conv",
      status: "CASCADE_RUN_STATUS_IDLE",
      lastModifiedTime: "2026-12-24T09:00:00Z",
      workspaceName: "OldRepo",
      trajectoryMetadata: { projectId: "proj-old" },
    },
  };

  sandbox.renderConversationList(summaries, { forceReorder: true });
  const html = listEl.innerHTML;

  // 1. Top dedicated Pinned section appears first with cross-project pinnedConversationOrder.
  const folderMatches = Array.from(html.matchAll(/<section[^>]*data-ws-folder-key="([^"]+)"/g), (m) => m[1]);
  assert.deepEqual(folderMatches, ["__pinned__", "project:proj-new", "project:proj-old"]);
  assert.match(html, /data-ws-folder-key="__pinned__"[^>]*data-ws-pinned-section="1"/);
  assert.doesNotMatch(html, /data-ws-folder-pin="__pinned__"/);

  // 2. Pinned conversations appear once (inside __pinned__, never duplicated in project folders below).
  const slotMatches = Array.from(
    html.matchAll(/data-drag-conv-id="([^"]+)"\s+data-drag-folder-key="([^"]+)"/g),
    (m) => [m[1], m[2]]
  );
  assert.deepEqual(slotMatches, [
    ["pin-chat", "__pinned__"],
    ["pin-alpha", "__pinned__"],
    ["reg-new", "project:proj-new"],
    ["reg-old", "project:proj-old"],
  ]);

  // 3. Collapsing __pinned__ is strictly local-only and never pushes gateway order state.
  sandbox.setWsFolderCollapsed("__pinned__", true);
  assert.equal(sandbox.isWsFolderCollapsed("__pinned__"), true);
  assert.equal(storage.get("mgy_pinned_convs_collapsed"), "1");
  assert.equal(pushedPatches.length, 0);
  assert.deepEqual(Array.from(orderState.collapsedFolderIds), []);

  // Re-render reflects collapsed Pinned section without showing its cards.
  sandbox.renderConversationList(summaries, { forceReorder: false });
  assert.doesNotMatch(listEl.innerHTML, /data-drag-conv-id="pin-chat"/);
  assert.match(listEl.innerHTML, /class="conv-ws-folder is-pinned-convs-section is-collapsed"/);

  // 4. Anchoring customFolderOrder switches folder order to customFolderOrder while keeping __pinned__ first.
  sandbox.setWsFolderCollapsed("__pinned__", false);
  orderState.folderOrderAnchored = true;
  sandbox.renderConversationList(summaries, { forceReorder: true });
  const anchoredFolders = Array.from(listEl.innerHTML.matchAll(/<section[^>]*data-ws-folder-key="([^"]+)"/g), (m) => m[1]);
  assert.deepEqual(anchoredFolders, ["__pinned__", "project:proj-old", "project:proj-new"]);

  // 5. When no conversations are pinned, no Pinned section is rendered (zero UI change).
  const unpinnedOnly = { "reg-new": summaries["reg-new"], "reg-old": summaries["reg-old"] };
  sandbox.renderConversationList(unpinnedOnly, { forceReorder: true });
  assert.doesNotMatch(listEl.innerHTML, /data-ws-pinned-section="1"/);
  assert.doesNotMatch(listEl.innerHTML, /data-ws-folder-key="__pinned__"/);
});

test("Web PWA status quick filter pills match iOS count/dot styling and German label parity", () => {
  const navSrc = fs.readFileSync(path.join(__dirname, "js/nav/03-cards-and-list-render.js"), "utf8");
  const cssPill = fs.readFileSync(path.join(__dirname, "css/11-branch-and-stepplan.css"), "utf8");
  const cssDot = fs.readFileSync(path.join(__dirname, "css/06-slash-git-subagents-glass.css"), "utf8");

  // Counts render inside dedicated tabular span without ASCII parentheses (matching iOS/Android).
  assert.match(navSrc, /data-conv-filter="all"><span>\$\{escapeHtml\(_tr\("全部"\)\)\}<\/span><span class="conv-filter-count">\$\{activeItems\.length\}<\/span><\/button>/);
  assert.match(navSrc, /data-conv-filter="pending">\$\{pendingCount > 0 \? '<span class="conv-filter-dot is-pending"><\/span>' : ""\}<span>\$\{escapeHtml\(_tr\("待处理"\)\)\}<\/span>\$\{pendingCount > 0 \? `<span class="conv-filter-count">\$\{pendingCount\}<\/span>` : ""\}<\/button>/);
  assert.doesNotMatch(navSrc, /data-conv-filter="all">[^<]*\(\$\{activeItems\.length\}\)/);

  // Pill flex alignment, active weight, count opacity, and 5.5px indicator dot match iOS StatusQuickFilterBar.
  assert.match(cssPill, /\.conv-filter-pill\s*\{[\s\S]*?display:\s*inline-flex;[\s\S]*?gap:\s*4\.5px;[\s\S]*?padding:\s*5\.5px 10px;/);
  assert.match(cssPill, /\.conv-filter-pill\.active\s*\{[\s\S]*?font-weight:\s*600;/);
  assert.match(cssPill, /\.conv-filter-count\s*\{[\s\S]*?font-size:\s*11px;[\s\S]*?font-variant-numeric:\s*tabular-nums;[\s\S]*?opacity:\s*0\.58;/);
  assert.match(cssDot, /\.conv-filter-dot\s*\{[\s\S]*?width:\s*5\.5px;[\s\S]*?height:\s*5\.5px;/);

  // German filter labels stay unified across Web PWA and Android (matching iOS Alle/Läuft/Offen/Fehler/Fertig).
  const webDe = JSON.parse(fs.readFileSync(path.join(__dirname, "i18n/de.json"), "utf8")).dict;
  const androidDe = JSON.parse(fs.readFileSync(path.join(__dirname, "..", "android/app/src/main/assets/i18n/de.json"), "utf8"));
  const expectedDe = { "全部": "Alle", "运行中": "Läuft", "待处理": "Offen", "异常": "Fehler", "已完成": "Fertig" };
  for (const [k, want] of Object.entries(expectedDe)) {
    assert.equal(webDe[k], want, `web/i18n/de.json[${k}] should be ${want}`);
    assert.equal(androidDe[k], want, `android de.json[${k}] should be ${want}`);
  }
});

test("last_prompt sort preserves pinned > action > running priority and sorts same-tier sessions by lastUserInputTime with fallback", () => {
  const { sortConversationsWithBranches } = loadNavSortingHelpers();

  const items = [
    {
      id: "bg-updated",
      status: "CASCADE_RUN_STATUS_IDLE",
      lastModifiedTime: "2026-12-28T09:20:00Z",
      lastUserInputTime: "2026-12-28T08:30:00Z",
    },
    {
      id: "fresh-prompt",
      status: "CASCADE_RUN_STATUS_IDLE",
      lastModifiedTime: "2026-12-28T09:16:00Z",
      lastUserInputTime: "2026-12-28T09:15:00Z",
    },
    {
      id: "fallback-no-prompt",
      status: "CASCADE_RUN_STATUS_IDLE",
      lastModifiedTime: "2026-12-28T09:00:00Z",
    },
    {
      id: "action-old-prompt",
      status: "CASCADE_RUN_STATUS_IDLE",
      needsInput: true,
      lastModifiedTime: "2026-12-28T09:19:00Z",
      lastUserInputTime: "2026-12-28T08:40:00Z",
    },
    {
      id: "running-old-prompt",
      status: "CASCADE_RUN_STATUS_RUNNING",
      lastModifiedTime: "2026-12-28T09:21:00Z",
      lastUserInputTime: "2026-12-28T08:50:00Z",
    },
    {
      id: "pinned-old",
      status: "CASCADE_RUN_STATUS_IDLE",
      annotations: { pinned: true },
      lastModifiedTime: "2026-12-20T00:00:00Z",
      lastUserInputTime: "2026-12-20T00:00:00Z",
    },
  ];

  const sorted = sortConversationsWithBranches(items, { sortOrder: "last_prompt" });
  assert.deepEqual(
    Array.from(sorted, (it) => it.id),
    ["pinned-old", "action-old-prompt", "running-old-prompt", "fresh-prompt", "fallback-no-prompt", "bg-updated"]
  );
});

test("Web PWA gateway snapshot syncs 3-state orderMode (activity / last_prompt / creation)", () => {
  const { sandbox } = loadNavRenderHarness();
  assert.equal(sandbox.window.getConversationSortOrder(), "recent");

  sandbox.applyGatewayOrderSnapshot({ orderMode: "last_prompt", rev: 2, updatedAtMs: 100 });
  assert.equal(sandbox.window.getConversationSortOrder(), "last_prompt");

  sandbox.applyGatewayOrderSnapshot({ orderMode: "creation", rev: 3, updatedAtMs: 200 });
  assert.equal(sandbox.window.getConversationSortOrder(), "created");

  sandbox.applyGatewayOrderSnapshot({ orderMode: "activity", rev: 4, updatedAtMs: 300 });
  assert.equal(sandbox.window.getConversationSortOrder(), "recent");
});

test("Issue #273 sort labels (Last Updated / Last Prompt / Manual Order) match across iOS, Android, and Desktop Web", () => {
  const iosCatalog = JSON.parse(
    fs.readFileSync(path.join(__dirname, "..", "ios", "Multigravity", "Localizable.xcstrings"), "utf8")
  ).strings;
  const androidEn = JSON.parse(
    fs.readFileSync(path.join(__dirname, "..", "android/app/src/main/assets/i18n/en.json"), "utf8")
  );
  const androidDe = JSON.parse(
    fs.readFileSync(path.join(__dirname, "..", "android/app/src/main/assets/i18n/de.json"), "utf8")
  );
  const desktopOrderJS = fs.readFileSync(
    path.join(__dirname, "..", "internal/proxy/desktop_conversation_order.js"),
    "utf8"
  );

  const expectedEn = {
    "最近更新": "Last Updated",
    "最近提问": "Last Prompt",
    "手动排序": "Manual Order",
  };
  const expectedDe = {
    "最近更新": "Zuletzt aktualisiert",
    "最近提问": "Letzter Prompt",
    "手动排序": "Manuelle Reihenfolge",
  };
  for (const [k, enVal] of Object.entries(expectedEn)) {
    const deVal = expectedDe[k];
    assert.equal(iosCatalog[k]?.localizations?.en?.stringUnit?.value, enVal, `iOS en[${k}]`);
    assert.equal(iosCatalog[k]?.localizations?.de?.stringUnit?.value, deVal, `iOS de[${k}]`);
    assert.equal(androidEn[k], enVal, `Android en[${k}]`);
    assert.equal(androidDe[k], deVal, `Android de[${k}]`);
    assert.ok(desktopOrderJS.includes(enVal), `Desktop order JS includes ${enVal}`);
    assert.ok(desktopOrderJS.includes(deVal), `Desktop order JS includes ${deVal}`);
  }
});
