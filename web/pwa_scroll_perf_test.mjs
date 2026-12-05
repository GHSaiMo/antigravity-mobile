import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

function readWebFile(relPath) {
  return fs.readFileSync(path.join(__dirname, relPath), "utf8");
}

function makeClassList(initial = []) {
  const set = new Set(initial);
  let writes = 0;
  return {
    get writes() {
      return writes;
    },
    add(...cls) {
      writes++;
      cls.forEach((c) => set.add(c));
    },
    remove(...cls) {
      writes++;
      cls.forEach((c) => set.delete(c));
    },
    toggle(c, force) {
      writes++;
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
    contains(c) {
      return set.has(c);
    },
  };
}

test("style.css removes wasted/nested backdrop-filters and adds message-row containment", () => {
  const css = readWebFile("style.css");

  const msgRowMatch = css.match(/\.message-row\s*\{[^}]*\}/);
  assert.ok(msgRowMatch, ".message-row rule must exist");
  assert.match(msgRowMatch[0], /contain\s*:\s*layout\s+style\s*;/);

  const msgActionBtnMatch = css.match(/\.msg-action-btn\s*\{[^}]*\}/);
  assert.ok(msgActionBtnMatch, ".msg-action-btn rule must exist");
  assert.doesNotMatch(msgActionBtnMatch[0], /backdrop-filter\s*:/, ".msg-action-btn must not allocate per-message backdrop-filter layers");

  for (const sel of [
    /\.ios-navbar::before\s*\{[^}]*\}/g,
    /\.chat-bottom-stack::before\s*\{[^}]*\}/g,
  ]) {
    const blocks = css.match(sel) || [];
    assert.ok(blocks.length >= 1, `expected rule for ${sel}`);
    for (const block of blocks) {
      assert.doesNotMatch(block, /backdrop-filter\s*:\s*blur/, `nested backdrop-filter blur forbidden in ${block}`);
      assert.doesNotMatch(block, /mask-image\s*:\s*linear-gradient/, `masked blur gradient forbidden in ${block}`);
    }
  }

  const chipBlocks = css.match(/^\.chip-pill\s*\{[^}]*\}/gm) || [];
  assert.ok(chipBlocks.length >= 1, ".chip-pill rule must exist");
  for (const block of chipBlocks) {
    assert.doesNotMatch(block, /backdrop-filter\s*:\s*var\(--glass-filter\)/, "opaque .chip-pill must not inherit glass backdrop-filter");
  }

  const coarseIdx = css.search(/^@media\s*\(pointer:\s*coarse\)\s*\{/m);
  const reducedIdx = css.search(/^@media\s*\(prefers-reduced-transparency:\s*reduce\)\s*\{/m);
  assert.ok(coarseIdx > 0, "@media (pointer: coarse) mobile glass tuning must exist");
  assert.ok(reducedIdx > coarseIdx, "prefers-reduced-transparency rule must come after pointer: coarse so --glass-filter: none wins");
});

test("index.html and sw.js keep cache-busted asset query versions in sync", () => {
  const html = readWebFile("index.html");
  const sw = readWebFile("sw.js");
  for (const asset of [
    "/style.css",
    "/js/shared/turn_outline.js",
    "/js/nav.js",
    "/js/wechat_archive.js",
    "/js/chat.js",
    "/js/media.js",
    "/js/v233.js",
  ]) {
    const escaped = asset.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    const htmlMatch = html.match(new RegExp(`${escaped}\\?v=\\d+`));
    const swMatch = sw.match(new RegExp(`${escaped}\\?v=\\d+`));
    assert.ok(htmlMatch, `index.html missing versioned ${asset}`);
    assert.ok(swMatch, `sw.js missing versioned ${asset}`);
    assert.equal(htmlMatch[0], swMatch[0], `version mismatch for ${asset}`);
  }
});

test("nav.js conversation scroll handler batches via rAF, skips idle rect scans, and avoids SVG innerHTML churn", () => {
  const navSource = readWebFile("js/nav.js");
  const startIdx = navSource.indexOf("let listEdgeJumpMode =");
  const endIdx = navSource.indexOf("// --- iOS Conversation List Card Interactions");
  assert.ok(startIdx > 0 && endIdx > startIdx, "failed to slice nav.js scroll helpers");
  const snippet = navSource.slice(startIdx, endIdx);

  const listeners = new Map();
  let scrollRectReads = 0;
  let iconHtmlWrites = 0;
  let barHtmlWrites = 0;
  let rafQueue = [];

  const scrollWrap = {
    scrollHeight: 2400,
    clientHeight: 600,
    scrollTop: 0,
    addEventListener(evt, fn) {
      listeners.set(evt, fn);
    },
    getBoundingClientRect() {
      scrollRectReads++;
      return { top: 0, bottom: 600 };
    },
    scrollTo() {},
  };

  const btn = {
    classList: makeClassList(["hidden"]),
    dataset: {},
    style: {},
    title: "",
    addEventListener() {},
    setAttribute() {},
  };

  let iconInner = "";
  const icon = {
    dataset: {},
    get innerHTML() {
      return iconInner;
    },
    set innerHTML(v) {
      iconHtmlWrites++;
      iconInner = v;
    },
  };

  let barInner = "";
  const bar = {
    classList: makeClassList(["hidden"]),
    dataset: { stickySig: "" },
    get innerHTML() {
      return barInner;
    },
    set innerHTML(v) {
      barHtmlWrites++;
      barInner = v;
    },
    querySelector: () => null,
  };

  const elements = new Map([
    ["list-edge-jump-btn", btn],
    ["list-edge-jump-icon", icon],
    ["conversations-scroll-wrap", scrollWrap],
    ["ws-sticky-collapse-bar", bar],
    ["conv-search", { value: "" }],
  ]);

  const ctx = {
    document: {
      getElementById: (id) => elements.get(id) || null,
      querySelectorAll: () => [],
      querySelector: () => null,
    },
    window: {
      WorkbenchPrefs: { filterOverflow: () => true },
    },
    requestAnimationFrame: (cb) => {
      rafQueue.push(cb);
      return rafQueue.length;
    },
    expandedOverflowWsFolders: new Set(),
    activeStatusFilter: "all",
    showArchivedOnly: false,
    currentVisibleFolderKeys: [],
    currentTrajectories: {},
    escapeHtml: (s) => String(s),
    t: (s) => s,
    Math,
    Set,
    Array,
    String,
  };

  vm.runInNewContext(snippet, ctx, { filename: "web/js/nav.js#scroll" });
  ctx.updateWsStickyCollapseBar();

  const onScroll = listeners.get("scroll");
  assert.ok(typeof onScroll === "function", "scroll listener must be bound");

  // Burst 5 scroll events before a single paint -> must coalesce into 1 rAF
  scrollWrap.scrollTop = 200;
  onScroll();
  scrollWrap.scrollTop = 260;
  onScroll();
  scrollWrap.scrollTop = 320;
  onScroll();
  scrollWrap.scrollTop = 380;
  onScroll();
  scrollWrap.scrollTop = 440;
  onScroll();
  assert.equal(rafQueue.length, 1, "rapid scroll events must coalesce into a single rAF callback");

  rafQueue.shift()();
  assert.equal(scrollRectReads, 0, "no getBoundingClientRect calls when no overflow folder is expanded");
  assert.equal(iconHtmlWrites, 1, "edge jump SVG should render once on initial mode");
  assert.equal(barHtmlWrites, 0, "already-hidden sticky bar must not rewrite innerHTML");

  // Continue scrolling in same direction -> SVG must NOT be re-parsed
  scrollWrap.scrollTop = 520;
  onScroll();
  rafQueue.shift()();
  scrollWrap.scrollTop = 640;
  onScroll();
  rafQueue.shift()();
  assert.equal(iconHtmlWrites, 1, "scrolling in same direction must not rewrite icon.innerHTML");

  // Reverse scroll direction -> SVG updates once for flipped mode
  scrollWrap.scrollTop = 500;
  onScroll();
  rafQueue.shift()();
  assert.equal(iconHtmlWrites, 2, "direction flip should update icon.innerHTML once");
});

test("chat.js binary-search visible turn lookup, userRows cache, and stepper diff guard work accurately", () => {
  const chatSource = readWebFile("js/chat.js");
  const startIdx = chatSource.indexOf("function getCachedStreamUserRows(");
  const endIdx = chatSource.indexOf("function updatePromptJumpStepperStateOnly(");
  assert.ok(startIdx > 0 && endIdx > startIdx, "failed to slice chat.js scroll helpers");
  const snippet = chatSource.slice(startIdx, endIdx);

  const stepperEl = { dataset: {}, classList: makeClassList() };
  const btnUp = { classList: makeClassList(), disabled: false };
  const btnDown = { classList: makeClassList() };
  const btnBottom = { classList: makeClassList() };
  const byId = new Map([
    ["prompt-jump-stepper", stepperEl],
    ["pjs-btn-up", btnUp],
    ["pjs-btn-down", btnDown],
    ["pjs-btn-bottom", btnBottom],
  ]);

  const ctx = {
    document: { getElementById: (id) => byId.get(id) || null },
    Array,
    Boolean,
  };
  vm.runInNewContext(snippet, ctx, { filename: "web/js/chat.js#turn-lookup" });

  // Build 64 synthetic turns and count offsetTop reads to prove O(log N) binary search
  let offsetReads = 0;
  const rows = Array.from({ length: 64 }, (_, i) => ({
    get offsetTop() {
      offsetReads++;
      return i * 250;
    },
  }));

  const linearExpected = (scrollTop) => {
    let best = 0;
    for (let i = 0; i < 64; i++) {
      if (i * 250 <= scrollTop + 60) best = i;
      else break;
    }
    return best;
  };

  for (const scrollTop of [0, 10, 189, 190, 250, 4000, 15690, 20000]) {
    offsetReads = 0;
    const got = ctx.getVisibleTurnIndex(rows, { scrollTop, offsetTop: 0 }, scrollTop, 0);
    assert.equal(got, linearExpected(scrollTop), `mismatch at scrollTop=${scrollTop}`);
    assert.ok(offsetReads <= 8, `expected O(log N) <= 8 offsetTop reads for 64 turns, got ${offsetReads}`);
  }

  // Cache hit + invalidation
  let queryCount = 0;
  const streamEl = {
    childElementCount: 10,
    querySelectorAll() {
      queryCount++;
      return rows.slice(0, 3);
    },
  };
  assert.equal(ctx.getCachedStreamUserRows(streamEl).length, 3);
  assert.equal(ctx.getCachedStreamUserRows(streamEl).length, 3);
  assert.equal(queryCount, 1, "repeated reads with unchanged epoch/childCount must hit cache");
  ctx.invalidateStreamUserRowsCache(streamEl);
  assert.equal(ctx.getCachedStreamUserRows(streamEl).length, 3);
  assert.equal(queryCount, 2, "invalidateStreamUserRowsCache must refresh cache");

  // Stepper dirty-state guard prevents redundant classList writes
  ctx.applyPromptJumpStepperButtons(3, 10, false);
  const writesAfterFirst = stepperEl.classList.writes + btnUp.classList.writes + btnDown.classList.writes;
  ctx.applyPromptJumpStepperButtons(4, 10, false); // still middle turn -> identical signature
  ctx.applyPromptJumpStepperButtons(5, 10, false);
  assert.equal(
    stepperEl.classList.writes + btnUp.classList.writes + btnDown.classList.writes,
    writesAfterFirst,
    "staying in middle turns must produce 0 redundant stepper DOM writes"
  );
  ctx.applyPromptJumpStepperButtons(9, 10, false); // now at last turn -> updates
  assert.ok(btnDown.classList.contains("hidden"), "down button must hide at last turn");
});

test("turn_outline.js avoids duplicate scroll listener when chat.js drives scroll sync", () => {
  const source = readWebFile("js/shared/turn_outline.js");
  let streamScrollListeners = 0;
  const pillText = { textContent: "" };
  const pillBtn = { classList: makeClassList(["hidden"]), addEventListener() {} };
  const streamEl = {
    dataset: { turnOutlineDrivenByChat: "1" },
    addEventListener(evt) {
      if (evt === "scroll") streamScrollListeners++;
    },
  };
  const byId = new Map([
    ["messages-stream", streamEl],
    ["chat-turn-outline-btn", pillBtn],
    ["chat-turn-outline-text", pillText],
    ["mgy-turn-outline-style", {}],
  ]);

  const ctx = {
    window: {},
    document: {
      readyState: "complete",
      head: { appendChild() {} },
      getElementById: (id) => byId.get(id) || null,
      createElement: () => ({ id: "", textContent: "" }),
      addEventListener() {},
    },
    Map,
    Array,
    Number,
    String,
    Math,
    Boolean,
  };
  vm.runInNewContext(source, ctx, { filename: "web/js/shared/turn_outline.js" });

  ctx.window.MgyTurnOutline.update("cid-1", [
    { turnNumber: 1, stepIndex: 0, prompt: "first" },
    { turnNumber: 2, stepIndex: 5, prompt: "second" },
    { turnNumber: 3, stepIndex: 12, prompt: "third" },
  ]);

  assert.equal(streamScrollListeners, 0, "must not attach duplicate #messages-stream scroll listener when driven by chat.js");
  assert.equal(pillText.textContent, "3/3");

  ctx.window.MgyTurnOutline.syncFromVisibleUserRow({ getAttribute: () => "5" }, 0);
  assert.equal(pillText.textContent, "2/3", "syncFromVisibleUserRow must resolve stepIndex in O(1)");
});

test("chat.js initScrollListener defers bookmark capture to scrollend (native and Safari < 26.2 fallback)", () => {
  const chatSource = readWebFile("js/chat.js");
  const startIdx = chatSource.indexOf("function initScrollListener()");
  const endIdx = chatSource.indexOf("  // 桌面端滚轮上滚");
  assert.ok(startIdx > 0 && endIdx > startIdx, "failed to slice initScrollListener");
  const snippet = chatSource.slice(startIdx, endIdx) + "\n}";

  for (const supportsNativeScrollEnd of [true, false]) {
    const listeners = new Map();
    const rafQueue = [];
    const timers = [];
    let bookmarkSaves = 0;
    let outlineSyncs = 0;
    let queryAllCalls = 0;

    const userRow0 = { offsetTop: 0, getAttribute: () => "0" };
    const userRow1 = { offsetTop: 500, getAttribute: () => "4" };
    const streamEl = {
      dataset: {},
      scrollTop: 900,
      scrollHeight: 1600,
      clientHeight: 600,
      offsetTop: 0,
      childElementCount: 4,
      querySelectorAll() {
        queryAllCalls++;
        return [userRow0, userRow1];
      },
      querySelector: () => userRow0,
      addEventListener(evt, fn) {
        if (!listeners.has(evt)) listeners.set(evt, []);
        listeners.get(evt).push(fn);
      },
      dispatchEvent(ev) {
        for (const fn of listeners.get(ev.type) || []) fn(ev);
      },
    };

    const winObj = {
      MgyTurnOutline: {
        syncFromVisibleUserRow() {
          outlineSyncs++;
        },
      },
    };
    if (supportsNativeScrollEnd) winObj.onscrollend = null;

    const ctx = {
      window: winObj,
      document: {
        getElementById: (id) => (id === "messages-stream" ? streamEl : null),
      },
      CustomEvent: class CustomEvent {
        constructor(type) {
          this.type = type;
        }
      },
      requestAnimationFrame: (cb) => {
        rafQueue.push(cb);
        return rafQueue.length;
      },
      setTimeout: (fn) => {
        const entry = { fn, cleared: false };
        timers.push(entry);
        return entry;
      },
      clearTimeout: (entry) => {
        if (entry) entry.cleared = true;
      },
      activeCascadeId: "cid-perf",
      hasInitiallyAligned: true,
      autoFollowStream: true,
      userIsNearBottom: true,
      isUserTouching: false,
      isProgrammaticScroll: false,
      pjsLastScrollTop: 900,
      pjsLastScrollHeight: 1600,
      chatBookmarkSaveDebounceTimer: null,
      pendingScrollEndBookmarkCascadeId: null,
      chatEntryScrollContext: { cascadeId: "cid-perf", hasUserManuallyScrolled: false },
      initPromptJumpStepper() {},
      getCachedStreamUserRows: (el) => {
        if (!el.__cache) el.__cache = el.querySelectorAll(".message-row.user");
        return el.__cache;
      },
      getVisibleTurnIndex: () => 0,
      markChatScrollBookmarkAtBottom() {},
      scheduleLiveChatBookmarkCapture() {},
      saveCurrentChatScrollBookmark() {
        bookmarkSaves++;
      },
      hidePromptJumpStepperImmediately() {},
      wakePromptJumpStepper() {},
      dimPromptJumpStepperOnScrollDown() {},
      applyPromptJumpStepperButtons() {},
      getStepsWindowState: () => null,
      Math,
    };

    vm.runInNewContext(snippet, ctx, { filename: "web/js/chat.js#initScrollListener" });
    ctx.initScrollListener();

    assert.equal(streamEl.dataset.turnOutlineDrivenByChat, "1");

    // Simulate active upward scroll frames
    streamEl.scrollTop = 600;
    for (const fn of listeners.get("scroll") || []) fn();
    rafQueue.shift()();
    streamEl.scrollTop = 300;
    for (const fn of listeners.get("scroll") || []) fn();
    rafQueue.shift()();

    assert.equal(bookmarkSaves, 0, `native=${supportsNativeScrollEnd}: bookmark scan must not run mid-scroll`);
    assert.equal(queryAllCalls, 1, `native=${supportsNativeScrollEnd}: userRows cache must avoid repeated DOM queries`);
    assert.ok(outlineSyncs >= 2, `native=${supportsNativeScrollEnd}: unified scroll loop must drive turn outline`);

    if (supportsNativeScrollEnd) {
      streamEl.dispatchEvent({ type: "scrollend" });
    } else {
      const pending = timers.filter((t) => !t.cleared);
      assert.equal(pending.length, 1, "fallback must keep only 1 active scrollend debounce timer");
      pending[0].fn();
    }
    assert.equal(bookmarkSaves, 1, `native=${supportsNativeScrollEnd}: bookmark scan must run once on scrollend`);
  }
});
