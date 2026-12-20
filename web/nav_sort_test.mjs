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
