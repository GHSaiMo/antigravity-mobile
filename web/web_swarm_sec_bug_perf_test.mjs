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
    "ftp://evil.example/a",
    "/api/v1/attachments/abc123",
    "https://example.com/pic.webp",
    "video.mp4",
  ]);
  assert.deepEqual(filteredSched, [
    "data:image/png;base64,iVBORw0KGgo=",
    "/api/v1/attachments/abc123",
    "https://example.com/pic.webp",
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
    "https://example.com/img.png",
  ]);
  assert.deepEqual(filteredQueue, [
    "data:image/webp;base64,UklGRg==",
    "https://example.com/img.png",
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
