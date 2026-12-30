import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";

const ROOT = path.resolve(import.meta.dirname);

function readWeb(rel) {
  return fs.readFileSync(path.join(ROOT, rel), "utf8");
}

function readBundleDir(relDir) {
  const dir = path.join(ROOT, relDir);
  const files = fs.readdirSync(dir).filter((f) => f.endsWith(".js")).sort();
  return files.map((f) => fs.readFileSync(path.join(dir, f), "utf8")).join("\n");
}

test("SEC-SWARM-01: sanitizeRasterDataImageUrl & _filterImageUrls reject SVG/HTML data URIs and unsafe schemes", () => {
  const mediaSrc = readWeb("js/media/02-math-embeds-and-sandbox.js");
  const idx = mediaSrc.indexOf("function isSafeRasterDataImageUrl");
  const endIdx = mediaSrc.indexOf("function isSafeBlobMediaUrl", idx);
  assert.ok(idx >= 0 && endIdx > idx, "Expected sanitizeRasterDataImageUrl next to isSafeRasterDataImageUrl");

  const mediaCtx = {};
  vm.runInNewContext(mediaSrc.slice(idx, endIdx), mediaCtx, { filename: "02-math-embeds-and-sandbox.js#raster" });

  assert.equal(mediaCtx.sanitizeRasterDataImageUrl("data:image/png;base64,iVBORw0KGgo="), "data:image/png;base64,iVBORw0KGgo=");
  assert.equal(mediaCtx.sanitizeRasterDataImageUrl("iVBORw0KGgo=", "image/png"), "data:image/png;base64,iVBORw0KGgo=");
  assert.equal(mediaCtx.sanitizeRasterDataImageUrl("data:image/svg+xml;base64,PHN2Zz4="), "");
  assert.equal(mediaCtx.sanitizeRasterDataImageUrl("data:text/html;base64,PHNjcmlwdD4="), "");
  assert.equal(mediaCtx.sanitizeRasterDataImageUrl("data:image/png;base64,abc<script>"), "");
  assert.equal(mediaCtx.sanitizeRasterDataImageUrl('abc" onerror="alert(1)', "image/png"), "");
  assert.equal(mediaCtx.sanitizeRasterDataImageUrl("iVBORw0KGgo=", "image/svg+xml"), "data:image/jpeg;base64,iVBORw0KGgo=");

  // Verify ScheduledQueueManager._filterImageUrls and _safeInlineImageSrc
  const schedSrc = readWeb("js/chat/10-scheduled-prompts.js");
  const schedCtx = {
    window: {},
    document: { getElementById: () => null, addEventListener: () => {} },
    localStorage: { getItem: () => null, setItem: () => {} },
    isSafeRasterDataImageUrl: mediaCtx.isSafeRasterDataImageUrl,
    sanitizeRasterDataImageUrl: mediaCtx.sanitizeRasterDataImageUrl,
    setTimeout, clearTimeout, setInterval, clearInterval,
    Date, Math, Array, Set, Map, Number, String, Boolean, JSON, Object,
  };
  vm.runInNewContext(schedSrc, schedCtx, { filename: "10-scheduled-prompts.js" });
  const sqm = schedCtx.window.ScheduledQueueManager;

  const filteredSched = sqm._filterImageUrls([
    "data:image/png;base64,iVBORw0KGgo=",
    "data:image/svg+xml;base64,PHN2Zz4=",
    "data:text/html;base64,PHNjcmlwdD4=",
    "javascript:alert(1)",
    "vbscript:msgbox(1)",
    "a:foo",
    "ftp://evil.example/a",
    "/api/v1/attachments/abc123",
    "https://example.com/pic.webp",
    "C:\\Users\\alice\\photo.png",
    "D:/work/shot.png",
    "C:\\Users\\alice\\clip.mp4",
    "video.mp4",
  ]);
  assert.deepEqual(filteredSched, [
    "data:image/png;base64,iVBORw0KGgo=",
    "/api/v1/attachments/abc123",
    "https://example.com/pic.webp",
    "C:\\Users\\alice\\photo.png",
    "D:/work/shot.png",
  ]);
  assert.equal(sqm._safeInlineImageSrc("data:image/svg+xml;base64,PHN2Zz4="), "");
  assert.equal(sqm._safeInlineImageSrc("data:image/jpeg;base64,/9j/4AAQ"), "data:image/jpeg;base64,/9j/4AAQ");

  // Verify LocalQueueManager._filterImageUrls and _safeInlineImageSrc
  const queueSrc = readWeb("js/chat/06-queue-manager.js");
  const queueEnd = queueSrc.indexOf("// 语音连接失败后");
  assert.ok(queueEnd > 0);
  const queueCtx = {
    window: {},
    document: { getElementById: () => null },
    localStorage: { getItem: () => null, setItem: () => {} },
    isSafeRasterDataImageUrl: mediaCtx.isSafeRasterDataImageUrl,
    sanitizeRasterDataImageUrl: mediaCtx.sanitizeRasterDataImageUrl,
    setTimeout, clearTimeout,
    Date, Math, Array, Set, Map, Number, String, Boolean, JSON, Object,
  };
  vm.runInNewContext(queueSrc.slice(0, queueEnd) + "\nthis.LocalQueueManager = LocalQueueManager;", queueCtx, { filename: "06-queue-manager.js" });
  const lqm = queueCtx.LocalQueueManager;
  const filteredQueue = lqm._filterImageUrls([
    "data:image/webp;base64,UklGRg==",
    "data:image/svg+xml;base64,PHN2Zz4=",
    "javascript:alert(1)",
    "a:foo",
    "https://example.com/img.png",
    "C:\\Users\\alice\\photo.png",
    "D:/work/shot.png",
  ]);
  assert.deepEqual(filteredQueue, [
    "data:image/webp;base64,UklGRg==",
    "https://example.com/img.png",
    "C:\\Users\\alice\\photo.png",
    "D:/work/shot.png",
  ]);
  assert.equal(lqm._safeInlineImageSrc("data:image/svg+xml;base64,PHN2Zz4="), "");
  assert.equal(lqm._safeInlineImageSrc("iVBORw0KGgo="), "data:image/jpeg;base64,iVBORw0KGgo=");

  // Verify 04-grouping-and-item-html.js & 04-agent-embed-and-subagents.js enforce sanitizeRasterDataImageUrl
  const groupSrc = readWeb("js/chat/04-grouping-and-item-html.js");
  assert.match(groupSrc, /sanitizeRasterDataImageUrl/);
  assert.doesNotMatch(groupSrc, /item\.media\[idx\]\.startsWith\("data:"\)/);
  const subagentSrc = readWeb("js/phase3/04-agent-embed-and-subagents.js");
  assert.match(subagentSrc, /sanitizeRasterDataImageUrl\(rawImg,\s*"image\/png"\)/);
});

test("SEC-SWARM-02: share_guest.js strips NUL bytes before stashing markdown code placeholders", () => {
  const src = readWeb("js/share_guest.js");
  const start = src.indexOf("function escHtml(");
  const end = src.indexOf("function setCenterState(", start);
  assert.ok(start >= 0 && end > start);

  const ctx = { String, Number, Array };
  vm.runInNewContext(src.slice(start, end) + "\nthis.renderSimpleMarkdown = renderSimpleMarkdown;\nthis.inlineMd = inlineMd;", ctx, {
    filename: "share_guest.js#markdown",
  });

  // Smuggled placeholder tokens containing \u0000 must be stripped rather than expanding stashed code blocks
  const crafted = "prefix \u0000CODE0\u0000 and \u0000ICODE0\u0000\n\n```js\nconst secret = 1;\n```\n\nuse `ok`";
  const html = ctx.renderSimpleMarkdown(crafted);
  // Only ONE <pre><code> block (from the real fenced block), never duplicated into the prefix paragraph
  assert.equal((html.match(/<pre><code>/g) || []).length, 1);
  assert.equal((html.match(/<code>ok<\/code>/g) || []).length, 1);
  assert.ok(!html.includes("\u0000"), "Output must contain zero NUL characters");
});

test("SEC-SWARM-03: sw.js bypasses /share/* subpaths without intercepting via cache", () => {
  const swSrc = readWeb("sw.js");
  let fetchListener = null;
  const ctx = {
    self: {
      location: { origin: "https://gw.example.com", hostname: "gw.example.com" },
      addEventListener: (ev, fn) => {
        if (ev === "fetch") fetchListener = fn;
      },
      skipWaiting: () => {},
      clients: { claim: () => {} },
    },
    caches: { open: async () => ({ addAll: async () => {} }), keys: async () => [], match: async () => null },
    indexedDB: undefined,
    URL,
    Request: function () {},
    Response: function () {},
    Headers: function () {},
    Uint8Array,
    TextEncoder,
    TextDecoder,
    console,
    setTimeout,
    clearTimeout,
  };
  vm.runInNewContext(swSrc, ctx, { filename: "sw.js" });
  assert.equal(typeof fetchListener, "function");

  let responded = false;
  fetchListener({
    request: { url: "https://gw.example.com/share/abc123", method: "GET", mode: "navigate", headers: { get: () => null } },
    respondWith: () => { responded = true; },
  });
  assert.equal(responded, false, "/share/* subpath must bypass SW fetch interception");
});

test("SEC-SWARM-04: core.js purgeAuthSessionData resets scheduled/queue/tasks/CI/turn-outline state and clears card expansion keys", async () => {
  const coreSrc = readWeb("js/core.js");
  const start = coreSrc.indexOf("async function purgeAuthSessionData(");
  const end = coreSrc.indexOf("// --- Session Drafts Manager", start);
  assert.ok(start >= 0 && end > start);

  const calls = [];
  const store = new Map([
    ["agy_session_drafts", "{}"],
    ["agy_steps_cache_lru", "[]"],
    ["agy_queue_cid1", "[]"],
    ["running-tasks-card-expanded-cid1", "true"],
    ["scheduled-messages-card-expanded-cid1", "true"],
    ["queued-messages-card-expanded-cid1", "false"],
    ["unrelated_pref", "keep"],
  ]);
  const localStorageMock = {
    get length() { return store.size; },
    key(i) { return Array.from(store.keys())[i] ?? null; },
    removeItem(k) { store.delete(k); },
    getItem(k) { return store.get(k) ?? null; },
    setItem(k, v) { store.set(k, String(v)); },
  };

  const ctx = {
    pollTimer: null,
    sessionStepsCache: { a: 1 },
    sessionStepsLRU: ["a"],
    currentTrajectories: { a: {} },
    _gatewayBootstrapPromise: Promise.resolve(),
    _gatewayBootstrapFetchedAt: 123,
    clearInterval: () => {},
    localStorage: localStorageMock,
    PersistentStepsCache: { clearAll: async () => { calls.push("idb.clearAll"); } },
    ScheduledQueueManager: { init: (id) => calls.push(["sched.init", id]) },
    LocalQueueManager: { init: (id) => calls.push(["queue.init", id]) },
    RunningTasksManager: { init: (id) => calls.push(["tasks.init", id]) },
    window: {
      CIRunsManager: { reset: () => calls.push("ci.reset") },
      MgyTurnOutline: { reset: (clearCaches) => calls.push(["outline.reset", clearCaches]) },
      MgyDraftsSync: { clearAllLocal: () => calls.push("drafts.clear") },
    },
  };
  vm.runInNewContext(coreSrc.slice(start, end) + "\nthis.purgeAuthSessionData = purgeAuthSessionData;", ctx, {
    filename: "core.js#purgeAuthSessionData",
  });

  await ctx.purgeAuthSessionData(true);
  assert.deepEqual(calls, [
    "ci.reset",
    ["sched.init", ""],
    ["queue.init", ""],
    ["tasks.init", null],
    ["outline.reset", true],
    "drafts.clear",
    "idb.clearAll",
  ]);
  assert.equal(store.has("scheduled-messages-card-expanded-cid1"), false);
  assert.equal(store.has("queued-messages-card-expanded-cid1"), false);
  assert.equal(store.has("agy_queue_cid1"), false);
  assert.equal(store.get("unrelated_pref"), "keep");
});

test("BUG-SWARM-01: SendSlidePicker wires window.ScheduledQueueManager and window.blur cancels stuck hold gesture", () => {
  const actionsSrc = readWeb("js/actions/01-send-and-task-controls.js");
  const start = actionsSrc.indexOf("function executeSendSlideAction(");
  const end = actionsSrc.indexOf("window.sendMessageAlternate", start);
  assert.ok(start >= 0 && end > start);

  const elements = new Map();
  const winListeners = new Map();
  const makeEl = (id) => {
    const classes = new Set();
    const listeners = new Map();
    const el = {
      id,
      value: "",
      dataset: {},
      style: {},
      innerHTML: "",
      offsetHeight: 146,
      classList: {
        add: (...cs) => cs.forEach((c) => classes.add(c)),
        remove: (...cs) => cs.forEach((c) => classes.delete(c)),
        toggle: (c, f) => (f === undefined ? (classes.has(c) ? (classes.delete(c), false) : (classes.add(c), true)) : (f ? classes.add(c) : classes.delete(c), !!f)),
        contains: (c) => classes.has(c),
      },
      setAttribute: () => {},
      addEventListener: (ev, fn) => {
        if (!listeners.has(ev)) listeners.set(ev, []);
        listeners.get(ev).push(fn);
      },
      removeEventListener: (ev, fn) => {
        const list = listeners.get(ev);
        if (!list) return;
        const i = list.indexOf(fn);
        if (i >= 0) list.splice(i, 1);
      },
      dispatch(ev, evtObj) {
        (listeners.get(ev) || []).slice().forEach((fn) => fn(evtObj));
      },
      getBoundingClientRect: () =>
        el.id === "composer-send-slide-menu"
          ? { left: 164, top: 604, right: 378, bottom: 750, width: 214, height: 146 }
          : { left: 334, top: 760, right: 378, bottom: 804, width: 44, height: 44 },
      querySelectorAll: () => [],
    };
    if (id) elements.set(id, el);
    return el;
  };

  const chatInput = makeEl("chat-input");
  chatInput.value = "schedule me";
  const sendBtn = makeEl("btn-send");
  sendBtn.classList.add("send-mode");

  let closedAttachCount = 0;
  let openedScheduleCount = 0;
  let timers = [];

  const ctx = {
    hasSendableComposerDraft: () => true,
    canAlternateSendMessage: () => false,
    canScheduleComposerDraft: () => true,
    sendMessage: () => {},
    LocalQueueManager: { isImmediateDeliveryStrategy: () => false },
    t: (s) => s,
    escapeHtml: (s) => String(s),
    triggerHaptic: () => {},
    document: {
      documentElement: { dir: "ltr" },
      body: { appendChild: (el) => { if (el.id) elements.set(el.id, el); } },
      getElementById: (id) => elements.get(id) || null,
      createElement: () => makeEl(""),
      addEventListener: () => {},
      removeEventListener: () => {},
    },
    window: {
      innerWidth: 390,
      innerHeight: 844,
      ScheduledQueueManager: {
        closeAttachMenu: () => { closedAttachCount++; },
        openCreateModal: () => { openedScheduleCount++; },
      },
      addEventListener: (ev, fn) => {
        if (!winListeners.has(ev)) winListeners.set(ev, []);
        winListeners.get(ev).push(fn);
      },
      removeEventListener: (ev, fn) => {
        const list = winListeners.get(ev);
        if (!list) return;
        const i = list.indexOf(fn);
        if (i >= 0) list.splice(i, 1);
      },
      dispatch(ev, evtObj) {
        (winListeners.get(ev) || []).slice().forEach((fn) => fn(evtObj));
      },
    },
    setTimeout: (fn) => { timers.push(fn); return timers.length; },
    clearTimeout: (id) => { if (id > 0 && id <= timers.length) timers[id - 1] = null; },
    Date, Math, Array, Boolean, Number, String,
  };

  vm.runInNewContext(
    actionsSrc.slice(start, end) + "\nthis.SendSlidePicker = SendSlidePicker;\nthis.bindSendButtonLongPress = bindSendButtonLongPress;",
    ctx,
    { filename: "01-send-and-task-controls.js#SendSlidePicker" }
  );

  // 1. Opening picker closes ScheduledQueueManager attach menu, selecting schedule calls ScheduledQueueManager.openCreateModal
  assert.equal(ctx.SendSlidePicker.open(sendBtn), true);
  assert.equal(closedAttachCount, 1);
  ctx.SendSlidePicker.updateDrag(240, 604 + 6 + 46 * 2 + 20);
  ctx.SendSlidePicker.endDrag();
  assert.equal(openedScheduleCount, 1);

  // 2. Window blur during long-press dismisses opened picker and cleans up window listeners
  ctx.bindSendButtonLongPress(sendBtn);
  sendBtn.dispatch("pointerdown", { pointerType: "mouse", button: 0, pointerId: 1, clientX: 350, clientY: 780 });
  assert.equal((winListeners.get("blur") || []).length, 1);
  const fireHold = timers.find(Boolean);
  assert.ok(fireHold);
  fireHold();
  assert.equal(ctx.SendSlidePicker._isOpen, true);
  ctx.window.dispatch("blur", {});
  assert.equal(ctx.SendSlidePicker._isOpen, false);
  assert.equal((winListeners.get("blur") || []).length, 0);
});

test("BUG-SWARM-02: ScheduledQueueManager preserves same-cascade state across init polls and guards stale fetch/sendNow races", async () => {
  const schedSrc = readWeb("js/chat/10-scheduled-prompts.js");
  let closeAttachCalls = 0;
  let fetchResolvers = [];
  let updateControlsCalls = 0;
  let navCalls = [];

  const ctx = {
    activeCascadeId: "cid-1",
    currentTrajectories: { "cid-1": { status: "CASCADE_RUN_STATUS_IDLE" } },
    updateChatControls: () => { updateControlsCalls++; },
    navigateTo: (h) => { navCalls.push(h); },
    showToast: () => {},
    window: {},
    document: { getElementById: () => null, addEventListener: () => {} },
    localStorage: { getItem: () => null, setItem: () => {} },
    fetch: (url) => new Promise((resolve) => { fetchResolvers.push({ url, resolve }); }),
    setTimeout, clearTimeout, setInterval, clearInterval,
    Date, Math, Array, Set, Map, Number, String, Boolean, JSON, Object, Promise, Error,
  };
  vm.runInNewContext(schedSrc, ctx, { filename: "10-scheduled-prompts.js#races" });
  const sqm = ctx.window.ScheduledQueueManager;
  const origClose = sqm.closeAttachMenu.bind(sqm);
  sqm.closeAttachMenu = () => { closeAttachCalls++; return origClose(); };

  // 1. Sync items for cid-1, then re-init same cid-1 (as loadChat background poll does every 1.5s)
  sqm.syncFromServer("cid-1", [{ id: "sp-1", cascadeId: "cid-1", text: "hello", status: "scheduled", deliverAtMs: Date.now() + 60000 }]);
  assert.equal(sqm.items.length, 1);
  const closeCountBefore = closeAttachCalls;
  sqm.init("cid-1");
  assert.equal(sqm.items.length, 1, "same-cascade init must preserve items");
  assert.equal(sqm.hasSyncedCascade("cid-1"), true, "same-cascade init must preserve synced flag");
  assert.equal(closeAttachCalls, closeCountBefore, "same-cascade init must not close open attach menu");

  // 2. Concurrent fetchFromServer: older response must NOT overwrite newer response
  const pOld = sqm.fetchFromServer("cid-1");
  const pNew = sqm.fetchFromServer("cid-1");
  assert.equal(fetchResolvers.length, 2);
  // Newer resolves first with sp-new
  fetchResolvers[1].resolve({ ok: true, json: async () => ({ items: [{ id: "sp-new", cascadeId: "cid-1", text: "new", status: "scheduled", deliverAtMs: Date.now() + 60000 }] }) });
  await pNew;
  assert.deepEqual(sqm.items.map((i) => i.id), ["sp-new"]);
  // Older resolves second with stale sp-old -> must be dropped
  fetchResolvers[0].resolve({ ok: true, json: async () => ({ items: [{ id: "sp-old", cascadeId: "cid-1", text: "old", status: "scheduled", deliverAtMs: Date.now() + 60000 }] }) });
  await pOld;
  assert.deepEqual(sqm.items.map((i) => i.id), ["sp-new"]);

  // 3. sendNow across cascade switch: must not mutate cid-2 items or call updateChatControls/navigateTo
  fetchResolvers = [];
  const pSend = sqm.sendNow("sp-new");
  // User switches to cid-2 while sendNow is in flight
  ctx.activeCascadeId = "cid-2";
  sqm.syncFromServer("cid-2", [{ id: "sp-2", cascadeId: "cid-2", text: "other", status: "scheduled", deliverAtMs: Date.now() + 60000 }]);
  fetchResolvers[0].resolve({ ok: true, json: async () => ({ ok: true, cascadeId: "cid-materialized" }) });
  await pSend;
  assert.deepEqual(sqm.items.map((i) => i.id), ["sp-2"], "sendNow from cid-1 must not touch cid-2 items");
  assert.equal(updateControlsCalls, 0, "sendNow from cid-1 must not flip cid-2 chat controls");
  assert.deepEqual(navCalls, [], "sendNow from cid-1 must not hijack navigation after user switched to cid-2");
});

test("BUG-SWARM-03: LocalQueueManager.init preserves tombstones and queue on same-cascade poll and resets on switch", () => {
  const queueSrc = readWeb("js/chat/06-queue-manager.js");
  const queueEnd = queueSrc.indexOf("// 语音连接失败后");
  const store = new Map([["agy_queue_cid-1", JSON.stringify([{ id: "srv-1", text: "from-ls" }])]]);
  const ctx = {
    activeCascadeId: "cid-1",
    window: {},
    document: { getElementById: () => null },
    localStorage: {
      getItem: (k) => store.get(k) ?? null,
      setItem: (k, v) => store.set(k, String(v)),
    },
    setTimeout, clearTimeout,
    Date, Math, Array, Set, Map, Number, String, Boolean, JSON, Object,
  };
  vm.runInNewContext(queueSrc.slice(0, queueEnd) + "\nthis.LocalQueueManager = LocalQueueManager;", ctx, { filename: "06-queue-manager.js#init" });
  const lqm = ctx.LocalQueueManager;

  lqm.init("cid-1");
  assert.equal(lqm.queue.length, 1);
  lqm.deletedTombstones.push({ id: "srv-1", text: "", deletedAt: Date.now() });
  lqm.queue = [];
  // Same-cascade background poll must NOT wipe deletedTombstones or resurrect from stale localStorage
  lqm.init("cid-1");
  assert.equal(lqm.deletedTombstones.length, 1);
  assert.equal(lqm.queue.length, 0);

  // Switching to cid-2 resets tombstones & loads cid-2 queue
  lqm.init("cid-2");
  assert.equal(lqm.deletedTombstones.length, 0);
  assert.equal(lqm.cascadeId, "cid-2");
});

test("BUG-SWARM-04: MgyPreviewZoom.attachIframeZoom tears down previous named controller when frameEl is replaced", () => {
  const zoomSrc = readWeb("js/media/06-preview-zoom-controller.js");
  const makeNode = () => {
    const listeners = new Map();
    const children = [];
    const classes = new Set();
    return {
      style: {},
      dataset: {},
      listeners,
      children,
      classList: {
        add: (...cs) => cs.forEach((c) => classes.add(c)),
        remove: (...cs) => cs.forEach((c) => classes.delete(c)),
        toggle: (c, f) => (f ? classes.add(c) : classes.delete(c)),
        contains: (c) => classes.has(c),
      },
      setAttribute: () => {},
      removeAttribute: () => {},
      appendChild: (ch) => { children.push(ch); return ch; },
      remove: () => {},
      querySelector: () => null,
      addEventListener: (ev, fn) => {
        if (!listeners.has(ev)) listeners.set(ev, []);
        listeners.get(ev).push(fn);
      },
      removeEventListener: (ev, fn) => {
        const list = listeners.get(ev);
        if (!list) return;
        const i = list.indexOf(fn);
        if (i >= 0) list.splice(i, 1);
      },
    };
  };

  const overlay = makeNode();
  const wrap = makeNode();
  const frame1 = makeNode();
  const frame2 = makeNode();

  const ctx = {
    escapeHtml: (s) => String(s),
    window: { addEventListener: () => {}, removeEventListener: () => {} },
    document: {
      createElement: () => makeNode(),
      addEventListener: () => {},
      removeEventListener: () => {},
      getElementById: () => null,
      querySelector: () => null,
    },
    WeakMap, Map, Set, Math, Number, String, Boolean, Array, Object,
    setTimeout, clearTimeout,
  };
  vm.runInNewContext(zoomSrc, ctx, { filename: "06-preview-zoom-controller.js" });

  const c1 = ctx.window.MgyPreviewZoom.attachIframeZoom({ name: "html-artifact", overlayEl: overlay, wrapEl: wrap, frameEl: frame1 });
  assert.equal((overlay.listeners.get("wheel") || []).length, 1);
  // Attaching a NEW frameEl under the same name must destroy c1 so wheel listeners never stack
  const c2 = ctx.window.MgyPreviewZoom.attachIframeZoom({ name: "html-artifact", overlayEl: overlay, wrapEl: wrap, frameEl: frame2 });
  assert.equal((overlay.listeners.get("wheel") || []).length, 1, "replacing named iframe must not leak old wheel listener");
  assert.equal(ctx.window.MgyPreviewZoom.getIframeController(frame1), null);
  assert.equal(ctx.window.MgyPreviewZoom.getIframeController(frame2), c2);
  c2.destroy();
  assert.equal((overlay.listeners.get("wheel") || []).length, 0);
});

test("BUG-SWARM-05: SubagentManager.stop rollback respects newer sync, ui_prefs_sync drops stale pulls, and msgmenu/fork/blur/scroll guards exist", async () => {
  // 1. SubagentManager.stop failure must NOT overwrite newer sync() list
  const subSrc = readWeb("js/subagents.js");
  let rejectStop;
  let resolvePostStarted;
  const postStarted = new Promise((r) => { resolvePostStarted = r; });
  const subCtx = {
    window: {
      MgyDialog: { confirm: async () => true },
      I18n: { getLanguage: () => "zh" },
    },
    document: { getElementById: () => null },
    triggerHaptic: () => {},
    showToast: () => {},
    escapeHtml: (s) => String(s),
    postGatewayJson: () => new Promise((_, rej) => { rejectStop = rej; resolvePostStarted(); }),
    Map, Set, Array, String, Number, Boolean, Object, Promise, Error,
  };
  vm.runInNewContext(subSrc + "\nthis.SubagentManager = SubagentManager;", subCtx, { filename: "subagents.js" });
  const sm = subCtx.SubagentManager;
  sm.sync({ subagents: [{ conversationId: "sa-1", status: "running" }] });
  const stopP = sm.stop("sa-1");
  await postStarted;
  // Newer WS sync arrives with sa-2 running and sa-1 gone
  sm.sync({ subagents: [{ conversationId: "sa-2", status: "running" }] });
  rejectStop(new Error("timeout"));
  await stopP;
  assert.deepEqual(sm.list.map((s) => s.conversationId), ["sa-2"], "failed stop rollback must not clobber newer sync");

  // 2. ui_prefs_sync pull() drops stale older response when a newer pull completes first
  const prefsSrc = readWeb("js/shared/ui_prefs_sync.js");
  const fetchCalls = [];
  const storage = new Map();
  const prefsCtx = {
    window: {
      addEventListener: () => {},
      document: { visibilityState: "visible" },
      syncCompactDisplayUIFromStorage: () => {},
    },
    document: {
      visibilityState: "visible",
      getElementById: () => null,
      addEventListener: () => {},
    },
    localStorage: {
      getItem: (k) => storage.get(k) ?? null,
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    fetch: () => new Promise((resolve) => fetchCalls.push(resolve)),
    setTimeout: () => 0, clearTimeout: () => {}, Date, Number, String, Boolean, Object, JSON, Promise, Math,
  };
  vm.runInNewContext(prefsSrc, prefsCtx, { filename: "ui_prefs_sync.js" });
  const p1 = prefsCtx.window.MgyUIPrefsSync.pull(true);
  const p2 = prefsCtx.window.MgyUIPrefsSync.pull(true);
  assert.equal(fetchCalls.length, 2);
  // Second pull resolves first with shareCardSkinId="obsidian" at ts=200
  fetchCalls[1]({ ok: true, json: async () => ({ updatedAtMs: 200, shareCardSkinId: "obsidian" }) });
  await p2;
  // First pull resolves late with shareCardSkinId="ivory" at ts=300 (even with higher ts, stale seq must drop)
  fetchCalls[0]({ ok: true, json: async () => ({ updatedAtMs: 300, shareCardSkinId: "ivory" }) });
  const staleRes = await p1;
  assert.equal(staleRes, null);
  assert.equal(storage.get("mgy_share_card_skin"), "obsidian");

  // 3. Structural assertions on pinned cascade guards, blur drag cleanup, and programmatic scroll
  const msgMenuSrc = readWeb("js/msgmenu.js");
  assert.match(msgMenuSrc, /const targetCascadeId = typeof activeCascadeId === "string"[\s\S]*?ensureLazyFeature\("revert_sheet"\)/);
  assert.match(msgMenuSrc, /MgyRevertSheet\?\.open\?\.\(targetCascadeId/);

  const forkSrc = readWeb("js/phase3/03-suggestions-dictation-fork.js");
  assert.match(forkSrc, /async forkAtStep\(stepIndex\) \{\s*const targetCascadeId = typeof activeCascadeId === "string"/);

  const lightboxSrc = readWeb("js/media/05-mermaid-lightbox-plugins.js");
  assert.match(lightboxSrc, /window\.addEventListener\("blur", endMouseDrag\)/);

  const phase4Src = readWeb("js/phase4.js");
  assert.match(phase4Src, /window\.addEventListener\("blur", endMouseDrag\)/);

  const navVpSrc = readWeb("js/nav/05-viewport-and-launchpad.js");
  assert.match(navVpSrc, /markProgrammaticStreamScroll\(220\)[\s\S]*?streamEl\.scrollTop = streamEl\.scrollHeight/);

  const shareGuestSrc = readWeb("js/share_guest.js");
  assert.match(shareGuestSrc, /if \(shareState\.status === "active"\) \{\s*stopRenewPoller\(\);/);
});

test("SEC-SWARM-05: window.__MGY_E2EE__.getCreds exposes only non-secret deviceId and hasCreds() reflects auth state", () => {
  const e2eeBundle = readBundleDir("js/e2ee");
  const store = new Map([
    ["agy_e2ee_device_id", "dev-secret-check"],
    ["agy_e2ee_key_b64", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="],
    ["agy_e2ee_bearer", "super-secret-device-bearer-token"],
  ]);
  const sandbox = {
    console, Date, Math, JSON, URL, URLSearchParams, Headers, Request, Response, Uint8Array,
    DataView, ArrayBuffer, TextEncoder, TextDecoder, EventTarget, Set, Map, Promise, Error,
    setTimeout: () => 0, clearTimeout: () => {},
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    crypto: globalThis.crypto,
    fetch: async () => new Response("{}", { status: 200 }),
    WebSocket: function () {},
    location: { protocol: "https:", hostname: "r-abc123.multigravity.app", host: "r-abc123.multigravity.app", origin: "https://r-abc123.multigravity.app", href: "https://r-abc123.multigravity.app/", pathname: "/", search: "", hash: "" },
    history: { replaceState: () => {} },
    localStorage: {
      getItem: (k) => store.get(k) ?? null,
      setItem: (k, v) => store.set(k, String(v)),
      removeItem: (k) => store.delete(k),
    },
    navigator: {},
    document: { querySelector: () => null, documentElement: { getAttribute: () => "" } },
    addEventListener: () => {},
    removeEventListener: () => {},
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(e2eeBundle, sandbox, { filename: "web/js/e2ee.js" });

  assert.equal(sandbox.__MGY_E2EE__.hasCreds(), true);
  const creds = sandbox.__MGY_E2EE__.getCreds();
  assert.deepEqual({ ...creds }, { deviceId: "dev-secret-check" });
  assert.equal("keyB64" in creds, false, "getCreds must NEVER expose raw keyB64");
  assert.equal("bearer" in creds, false, "getCreds must NEVER expose raw bearer token");

  sandbox.__MGY_E2EE__.clearCreds();
  assert.equal(sandbox.__MGY_E2EE__.hasCreds(), false);
  assert.equal(sandbox.__MGY_E2EE__.getCreds(), null);
});

test("SEC-SWARM-06: URL auto-pairing, parsePairingInput, and parseScannedPairing preserve &pk= E2EE gateway key pin", () => {
  // 1. parsePairingInput handles agy://pair and https:// URLs with code/pair_code + pk
  const actionsSrc = readWeb("js/actions/02-viewer-and-session-actions.js");
  const pStart = actionsSrc.indexOf("function parsePairingInput(");
  const pEnd = actionsSrc.indexOf("function getDeviceKey(", pStart);
  assert.ok(pStart >= 0 && pEnd > pStart);
  const actCtx = { URL, String };
  vm.runInNewContext(actionsSrc.slice(pStart, pEnd) + "\nthis.parsePairingInput = parsePairingInput;", actCtx, { filename: "02-viewer-and-session-actions.js#parsePairingInput" });

  assert.deepEqual(
    { ...actCtx.parsePairingInput("agy://pair?host=r-abc.multigravity.app&code=CODE123&pk=PUBKEY_ABC") },
    { code: "CODE123", pk: "PUBKEY_ABC" }
  );
  assert.deepEqual(
    { ...actCtx.parsePairingInput("https://r-abc.multigravity.app/?code=CODE456&pk=PUBKEY_DEF") },
    { code: "CODE456", pk: "PUBKEY_DEF" }
  );
  assert.deepEqual(
    { ...actCtx.parsePairingInput("https://r-abc.multigravity.app/?pair_code=CODE789&pk=PUBKEY_GHI") },
    { code: "CODE789", pk: "PUBKEY_GHI" }
  );
  assert.deepEqual({ ...actCtx.parsePairingInput("RAWCODE") }, { code: "RAWCODE", pk: "" });

  // 2. parseScannedPairing handles https:// pairing URLs with pk while rejecting unrelated URLs
  const scanSrc = readWeb("js/scan.js");
  const sStart = scanSrc.indexOf("function parseScannedPairing(");
  const sEnd = scanSrc.indexOf("function scanSetStatus(", sStart);
  assert.ok(sStart >= 0 && sEnd > sStart);
  const scanCtx = { URL, String };
  vm.runInNewContext(scanSrc.slice(sStart, sEnd) + "\nthis.parseScannedPairing = parseScannedPairing;", scanCtx, { filename: "scan.js#parseScannedPairing" });

  assert.deepEqual(
    { ...scanCtx.parseScannedPairing("https://r-abc.multigravity.app/?code=SCANNED1&pk=SCAN_PK_1") },
    { code: "SCANNED1", pk: "SCAN_PK_1" }
  );
  assert.ok(scanCtx.parseScannedPairing("https://evil.example.com/no-code").error);

  // 3. init/01-delegation-sheets-prefs.js captures pk before replaceState and sets expectedPk / expectedPkCode
  const initSrc = readWeb("js/init/01-delegation-sheets-prefs.js");
  const iStart = initSrc.indexOf("const urlParams = new URLSearchParams(window.location.search);");
  const iEnd = initSrc.indexOf("updateAuthUI();", iStart);
  assert.ok(iStart >= 0 && iEnd > iStart);

  const inputEl = { value: "", dataset: {} };
  let replacedUrl = "";
  const initCtx = {
    URLSearchParams,
    window: {
      location: { search: "?code=AUTO99&pk=PINNED_PUB_99", pathname: "/", hash: "#c=1" },
      history: { replaceState: (_s, _t, u) => { replacedUrl = u; } },
    },
    document: {
      title: "Multigravity",
      getElementById: (id) => (id === "input-pairing-code" ? inputEl : null),
    },
    isDevicePaired: () => false,
    openPairingSheet: () => {},
  };
  vm.runInNewContext(initSrc.slice(iStart, iEnd), initCtx, { filename: "01-delegation-sheets-prefs.js#autoPair" });
  assert.equal(replacedUrl, "/#c=1", "query string must be scrubbed from URL");
  assert.equal(inputEl.value, "AUTO99");
  assert.equal(inputEl.dataset.expectedPk, "PINNED_PUB_99", "auto-pairing must preserve &pk= pin");
  assert.equal(inputEl.dataset.expectedPkCode, "AUTO99");
});

test("PERF-SWARM-01: MgyTableScroll unobserves detached targets, batches reads before writes, coalesces scheduleSync, and avoids post-write reflow", () => {
  const tableSrc = readWeb("js/media/07-table-scroll-controller.js");
  const ops = [];
  const observed = [];
  const unobserved = [];
  let roInstance = null;
  const rafQueue = [];

  class SpyResizeObserver {
    constructor(cb) { this.cb = cb; roInstance = this; }
    observe(target) { observed.push(target); }
    unobserve(target) { unobserved.push(target); }
    disconnect() {}
  }

  const makeTableWrap = (id, cw, sw) => {
    const attrs = new Map();
    let _sl = 0;
    const el = {
      tagName: "DIV",
      nodeType: 1,
      id,
      isConnected: true,
      dataset: {},
      classList: {
        contains: (c) => c === "table-wrapper",
        add: () => {},
        remove: () => {},
      },
      get clientWidth() { ops.push(`R:${id}:cw`); return cw; },
      get scrollWidth() { ops.push(`R:${id}:sw`); return sw; },
      get scrollLeft() { return _sl; },
      set scrollLeft(v) { ops.push(`W:${id}:sl`); _sl = v; },
      getAttribute: (k) => (attrs.has(k) ? attrs.get(k) : null),
      setAttribute: (k, v) => { ops.push(`W:${id}:attr:${k}`); attrs.set(k, String(v)); },
      removeAttribute: (k) => { ops.push(`W:${id}:rmattr:${k}`); attrs.delete(k); },
      addEventListener: () => {},
      querySelector: () => null,
      querySelectorAll: () => [],
    };
    return el;
  };

  const w1 = makeTableWrap("t1", 400, 900);
  const w2 = makeTableWrap("t2", 400, 900);
  const w3 = makeTableWrap("t3", 400, 900);
  const root = {
    nodeType: 1,
    isConnected: true,
    classList: { contains: () => false },
    querySelectorAll: () => [w1, w2, w3],
  };

  const ctx = {
    window: {
      addEventListener: () => {},
      getComputedStyle: () => ({ direction: "ltr" }),
      matchMedia: () => ({ matches: false }),
      getSelection: () => ({ isCollapsed: true, toString: () => "" }),
    },
    document: {
      readyState: "complete",
      documentElement: { getAttribute: () => "ltr" },
      addEventListener: () => {},
      querySelector: () => null,
      querySelectorAll: () => [],
    },
    ResizeObserver: SpyResizeObserver,
    requestAnimationFrame: (fn) => { rafQueue.push(fn); return rafQueue.length; },
    setTimeout: () => 1,
    clearTimeout: () => {},
    WeakSet, WeakMap, Set, Map, Array, Math, Number, String, Boolean, Date, Object,
  };
  vm.runInNewContext(tableSrc, ctx, { filename: "07-table-scroll-controller.js" });
  const ts = ctx.window.MgyTableScroll;

  // 1. Two-phase Read -> Write batching across multiple tables (all R strictly before first W)
  ops.length = 0;
  assert.equal(ts.sync(root), 3);
  const firstWriteIdx = ops.findIndex((o) => o.startsWith("W:"));
  const lastReadIdx = ops.findLastIndex((o) => o.startsWith("R:"));
  assert.ok(firstWriteIdx > 0 && lastReadIdx >= 0, "expected both reads and writes");
  assert.ok(lastReadIdx < firstWriteIdx, `expected all reads before writes, got ops=${JSON.stringify(ops)}`);

  // 2. Detached ResizeObserver targets are unobserved and cleared so re-attached wrappers can be re-observed
  assert.ok(roInstance, "ResizeObserver must be initialized");
  w3.isConnected = false;
  roInstance.cb([{ target: w3 }]);
  assert.deepEqual(unobserved, [w3], "detached observer target must be unobserved");
  const obsCountBeforeReattach = observed.length;
  w3.isConnected = true;
  ts.syncOne(w3);
  assert.equal(observed.length, obsCountBeforeReattach + 1, "re-attached wrapper must be re-observed");
  assert.equal(observed[observed.length - 1], w3);

  // 3. scheduleSync coalesces burst calls within the same animation frame
  rafQueue.length = 0;
  ts.scheduleSync(root);
  ts.scheduleSync(root);
  ts.scheduleSync(root);
  assert.equal(rafQueue.length, 1, "multiple scheduleSync calls in one frame must coalesce to 1 rAF");
  rafQueue.shift()();

  // 4. handleWheel updates edges without re-reading layout AFTER writing scrollLeft
  ops.length = 0;
  const wheelEv = { shiftKey: true, deltaY: 100, deltaX: 0, deltaMode: 0, preventDefault() {}, stopPropagation() {} };
  assert.equal(ts.handleWheel(w1, wheelEv), true);
  const slWriteIdx = ops.indexOf("W:t1:sl");
  assert.ok(slWriteIdx >= 0);
  const readsAfterScrollWrite = ops.slice(slWriteIdx + 1).filter((o) => o.startsWith("R:"));
  assert.deepEqual(readsAfterScrollWrite, [], `must not force reflow after scrollLeft write: ${JSON.stringify(ops)}`);
  assert.equal(w1.getAttribute("data-can-scroll-start"), "1");
  assert.equal(w1.getAttribute("data-can-scroll-end"), "1");
});

test("PERF-SWARM-02: syncSuggestedChipMaxWidth coalesces burst window.resize events via rAF", () => {
  const src = readWeb("js/phase3/03-suggestions-dictation-fork.js");
  const start = src.indexOf("bindSuggestedResponsesVisibility()");
  const end = src.indexOf("\n    syncSuggestedChipMaxWidth() {", start);
  assert.ok(start >= 0 && end > start);

  let resizeHandler = null;
  const rafQueue = [];
  let syncCalls = 0;
  const obj = {
    syncSuggestedChipMaxWidth() { syncCalls++; },
    renderSuggestedResponses() {},
  };
  const ctx = {
    obj,
    document: { getElementById: () => null },
    window: { addEventListener: (ev, fn) => { if (ev === "resize") resizeHandler = fn; } },
    requestAnimationFrame: (fn) => { rafQueue.push(fn); return rafQueue.length; },
  };
  vm.runInNewContext(`Object.assign(obj, { ${src.slice(start, end)} }); obj.bindSuggestedResponsesVisibility();`, ctx, {
    filename: "03-suggestions-dictation-fork.js#resize",
  });
  assert.equal(typeof resizeHandler, "function");
  resizeHandler();
  resizeHandler();
  resizeHandler();
  assert.equal(syncCalls, 0);
  assert.equal(rafQueue.length, 1);
  rafQueue.shift()();
  assert.equal(syncCalls, 1);
});

test("PERF-SWARM-03: chatScrollBookmarks enforces bounded LRU eviction (MAX_CHAT_SCROLL_BOOKMARKS = 256)", () => {
  const src = readWeb("js/chat/01-stream-and-interactions.js");
  const start = src.indexOf("const chatScrollBookmarks = new Map();");
  const end = src.indexOf("let chatEntryScrollContext = null;", start);
  assert.ok(start >= 0 && end > start);

  const ctx = { Map };
  vm.runInNewContext(
    src.slice(start, end) + "\nthis.chatScrollBookmarks = chatScrollBookmarks;\nthis.setChatScrollBookmark = setChatScrollBookmark;\nthis.MAX_CHAT_SCROLL_BOOKMARKS = MAX_CHAT_SCROLL_BOOKMARKS;",
    ctx,
    { filename: "01-stream-and-interactions.js#bookmarks" }
  );
  assert.equal(ctx.MAX_CHAT_SCROLL_BOOKMARKS, 256);
  for (let i = 0; i < 300; i++) {
    ctx.setChatScrollBookmark(`cid-${i}`, { anchorMessageId: `m-${i}`, offsetFromTop: i });
    if (i === 100) {
      // Touch cid-0 so it moves to MRU and survives eviction
      ctx.setChatScrollBookmark("cid-0", { anchorMessageId: "m-0-refreshed", offsetFromTop: 0 });
    }
  }
  assert.equal(ctx.chatScrollBookmarks.size, 256);
  assert.equal(ctx.chatScrollBookmarks.has("cid-0"), true, "LRU-touched entry must survive eviction");
  assert.equal(ctx.chatScrollBookmarks.has("cid-1"), false, "oldest untouched entry must be evicted");
  assert.equal(ctx.chatScrollBookmarks.has("cid-299"), true, "newest entry must be retained");
});
