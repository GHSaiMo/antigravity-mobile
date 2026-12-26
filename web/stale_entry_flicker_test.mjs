import test from "node:test";
import assert from "node:assert/strict";
import vm from "node:vm";
import { readBundledAsset } from "./test_asset_loader.mjs";

function makeClassList(initial = []) {
  const set = new Set(initial);
  return {
    add(...names) {
      for (const n of names) set.add(n);
    },
    remove(...names) {
      for (const n of names) set.delete(n);
    },
    toggle(name, force) {
      if (force === undefined) {
        if (set.has(name)) set.delete(name);
        else set.add(name);
      } else if (force) {
        set.add(name);
      } else {
        set.delete(name);
      }
    },
    contains(name) {
      return set.has(name);
    },
  };
}

test("isCachedStepsKnownStale detects newer stepCount and running->idle transitions without false positives", () => {
  const navSrc = readBundledAsset("js/nav.js");
  const start = navSrc.indexOf("const webActivePrefetchMeta = new Map();");
  const end = navSrc.indexOf("\nlet listSyncState =", start);
  assert.ok(start > 0 && end > start, "failed to slice web active prefetch module");

  let nowMs = 100_000;
  const fetchedUrls = [];
  const memCache = {};
  const ctx = {
    window: {},
    document: { visibilityState: "visible" },
    navigator: {},
    Date: {
      now: () => nowMs,
      parse: Date.parse,
    },
    Map,
    Set,
    Array,
    Number,
    String,
    Boolean,
    Object,
    Math,
    encodeURIComponent,
    activeCascadeId: "",
    currentTrajectories: {},
    sessionStepsCache: memCache,
    getSessionStepsCache: (cid) => memCache[cid] || null,
    setSessionStepsCache: (cid, entry) => {
      memCache[cid] = entry;
    },
    hasActiveRunningTasks: (tasks) => Array.isArray(tasks) && tasks.length > 0,
    isCascadeRunning: () => false,
    isConversationNeedsAction: () => false,
    isConversationUnread: (item) => Boolean(item && item.unread),
    fetch: async (url) => {
      fetchedUrls.push(url);
      return {
        ok: true,
        json: async () => ({ steps: [{ type: "step" }], offset: 0, totalSteps: 44 }),
      };
    },
  };

  vm.runInNewContext(navSrc.slice(start, end), ctx, { filename: "web/js/nav.js#prefetch" });

  // 1. Higher server stepCount -> known stale
  assert.equal(
    ctx.isCachedStepsKnownStale(
      { steps: new Array(10), stepsOffset: 24, totalSteps: 34, isRunning: false },
      { stepCount: 44, status: "CASCADE_RUN_STATUS_IDLE" }
    ),
    true
  );

  // 2. Running -> idle transition -> known stale even if stepCount missing
  assert.equal(
    ctx.isCachedStepsKnownStale(
      { steps: new Array(10), totalSteps: 34, isRunning: true },
      { stepCount: 0, status: "CASCADE_RUN_STATUS_IDLE" }
    ),
    true
  );

  // 3. Up-to-date equal stepCount & idle -> fresh
  assert.equal(
    ctx.isCachedStepsKnownStale(
      { steps: new Array(10), totalSteps: 44, isRunning: false },
      { stepCount: 44, status: "CASCADE_RUN_STATUS_IDLE" }
    ),
    false
  );

  // 4. Unknown summary stepCount on idle cache -> fresh (no false positive)
  assert.equal(
    ctx.isCachedStepsKnownStale(
      { steps: new Array(10), totalSteps: 34, isRunning: false },
      { stepCount: 0, status: "CASCADE_RUN_STATUS_IDLE" }
    ),
    false
  );

  // 5. Prefetch cooldown bypasses 30s down to 1.5s when cache is known stale and sig changed
  memCache["cid-1"] = { steps: new Array(10), stepsOffset: 24, totalSteps: 34, isRunning: false };
  ctx.scheduleWebActiveTasksPrefetch({
    "cid-1": {
      status: "CASCADE_RUN_STATUS_IDLE",
      stepCount: 34,
      lastModifiedTime: "2026-12-26T00:00:01Z",
      unread: true,
    },
  });
  assert.equal(fetchedUrls.length, 1, "first prefetch should run immediately");

  // Wait for microtask completion (inFlight cleared), then simulate fresh update 2 seconds later (< 30s)
  return new Promise((resolve) => setTimeout(resolve, 10)).then(() => {
    memCache["cid-1"] = { steps: new Array(10), stepsOffset: 24, totalSteps: 34, isRunning: false };
    nowMs += 2_000;

    // Same signature -> still strict 1-shot dedup
    ctx.scheduleWebActiveTasksPrefetch({
      "cid-1": {
        status: "CASCADE_RUN_STATUS_IDLE",
        stepCount: 34,
        lastModifiedTime: "2026-12-26T00:00:01Z",
        unread: true,
      },
    });
    assert.equal(fetchedUrls.length, 1, "unchanged signature must remain deduplicated");

    // StepCount grew to 44 -> cache is now known stale -> 2s elapsed exceeds 1.5s urgent floor (bypasses 30s)
    ctx.scheduleWebActiveTasksPrefetch({
      "cid-1": {
        status: "CASCADE_RUN_STATUS_IDLE",
        stepCount: 44,
        lastModifiedTime: "2026-12-26T00:00:03Z",
        unread: true,
      },
    });
    assert.equal(fetchedUrls.length, 2, "known-stale cache must bypass 30s cooldown down to 1.5s");
  });
});

test("setChatSyncPillState delays is-syncing-cached dim by 280ms so fast LAN/Wi-Fi sync never flashes 0.62 opacity", () => {
  const chatSrc = readBundledAsset("js/chat.js");
  const startIdx = chatSrc.indexOf('let chatSyncState = "live";');
  const endIdx = chatSrc.indexOf("\nwindow.setChatSyncPillState = setChatSyncPillState;", startIdx);
  assert.ok(startIdx > 0 && endIdx > startIdx, "failed to slice setChatSyncPillState");

  const timers = new Map();
  let nextTimerId = 1;
  const streamEl = {
    scrollHeight: 1600,
    clientHeight: 600,
    scrollTop: 1000,
    classList: makeClassList(),
    querySelector: () => ({ id: "row-1" }),
  };
  const pillEl = { classList: makeClassList(["hidden"]), innerHTML: "", setAttribute() {} };

  const ctx = {
    window: {},
    document: {
      getElementById: (id) => ({ "messages-stream": streamEl, "chat-sync-pill": pillEl }[id] || null),
    },
    requestAnimationFrame: (cb) => cb(),
    setTimeout: (cb, ms) => {
      const id = nextTimerId++;
      timers.set(id, { cb, ms });
      return id;
    },
    clearTimeout: (id) => {
      timers.delete(id);
    },
    markProgrammaticStreamScroll() {},
    activeCascadeId: "cid-fast",
    autoFollowStream: true,
    userIsNearBottom: true,
    pjsLastScrollTop: 1000,
    pjsLastScrollHeight: 1600,
    chatEntryScrollContext: {
      cascadeId: "cid-fast",
      bookmark: null,
      isUnreadOnEntry: false,
      hasAppliedAnchor: false,
      hasUserManuallyScrolled: false,
    },
    t: (s) => s,
    Boolean,
    Math,
  };

  vm.runInNewContext(chatSrc.slice(startIdx, endIdx), ctx, { filename: "web/js/chat.js#syncDim" });

  // Fast sync: syncing -> live before 280ms timer fires
  ctx.setChatSyncPillState("syncing");
  assert.equal(streamEl.classList.contains("is-syncing-cached"), false, "must NOT dim synchronously at t=0ms");
  const dimTimerEntry = [...timers.values()].find((entry) => entry.ms === 280);
  assert.ok(dimTimerEntry, "must schedule a 280ms grace timer before adding is-syncing-cached");

  ctx.setChatSyncPillState("live");
  assert.equal(streamEl.classList.contains("is-syncing-cached"), false, "live transition keeps opacity undimmed");
  assert.equal([...timers.values()].some((entry) => entry.ms === 280), false, "live transition must cancel pending dim timer");

  // Slow sync: 280ms timer fires -> dims cleanly; subsequent live clears dim immediately
  ctx.setChatSyncPillState("syncing");
  const slowDimEntry = [...timers.values()].find((entry) => entry.ms === 280);
  assert.ok(slowDimEntry, "slow sync schedules 280ms dim timer");
  slowDimEntry.cb();
  assert.equal(streamEl.classList.contains("is-syncing-cached"), true, "slow sync dims after 280ms grace");

  ctx.setChatSyncPillState("live");
  assert.equal(streamEl.classList.contains("is-syncing-cached"), false, "live sync clears dim immediately");
});

test("Web stale entry guard contracts are wired in nav and chat render modules", () => {
  const navSrc = readBundledAsset("js/nav.js");
  const chatSrc = readBundledAsset("js/chat.js");

  assert.match(navSrc, /const WEB_STALE_CACHE_REVEAL_GRACE_MS = 360;/);
  assert.match(navSrc, /scheduleStaleCacheRevealFallback\(/);
  assert.match(navSrc, /cancelStaleCacheRevealTimer\(\)/);
  assert.match(chatSrc, /isCacheKnownStale: false/);
  assert.match(chatSrc, /totalSteps: computedTotalSteps/);
  assert.match(chatSrc, /const skipEntranceAnim = preserveScrollOnPrepend \|\| isSessionSwitch \|\| !hasInitiallyAligned \|\| isFromCache;/);
  assert.match(chatSrc, /const isStaleFallback = isFromCache && Boolean\(chatEntryScrollContext/);
});
