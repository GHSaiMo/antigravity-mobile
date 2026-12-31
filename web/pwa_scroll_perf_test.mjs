import assert from "node:assert/strict";
import { readBundledAsset } from "./test_asset_loader.mjs";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

function readWebFile(relPath) {
  return readBundledAsset(path.join(__dirname, relPath));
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

test("#11.5 updateChatControls preserves workspace text on null wsUri, dirty-checks send button, and avoids reflows in Phase3/Subagent/V233", () => {
  // 1. chat.js updateChatControls: null wsUri preserves #chat-workspace-text instead of clobbering to "Chat"
  const chatSrc = readWebFile("js/chat.js");
  const ctrlStart = chatSrc.indexOf("function updateChatControls(");
  const ctrlEnd = chatSrc.indexOf("\nfunction ", ctrlStart + 10);
  assert.ok(ctrlStart > 0 && ctrlEnd > ctrlStart, "failed to slice updateChatControls");
  const ctrlSnippet = chatSrc.slice(ctrlStart, ctrlEnd);

  let wsTextWrites = 0;
  let _wsTextVal = "antigravity-mobile";
  const wsTextEl = {
    dataset: {},
    title: "file:///Users/demo/antigravity-mobile",
    get textContent() { return _wsTextVal; },
    set textContent(v) { wsTextWrites++; _wsTextVal = v; },
    innerHTML: "",
  };
  let sendClassWrites = 0;
  let _sendClass = "";
  const iconSend = { classList: makeClassList(["hidden"]) };
  const iconStop = { classList: makeClassList(["hidden"]) };
  const iconVoice = { classList: makeClassList(["hidden"]) };
  const iconHangup = { classList: makeClassList(["hidden"]) };
  const sendBtnEl = {
    dataset: {},
    title: "",
    attrs: new Map(),
    classList: makeClassList([]),
    get className() { return _sendClass; },
    set className(v) { sendClassWrites++; _sendClass = v; },
    removeAttribute(k) { this.attrs.delete(k); },
    setAttribute(k, v) { this.attrs.set(k, v); },
    querySelector: (sel) => ({ ".icon-send": iconSend, ".icon-stop": iconStop, ".icon-voice": iconVoice, ".icon-hangup": iconHangup }[sel] || null),
  };
  const chatInputEl = { value: "hello" };
  const chatCtx = {
    window: { I18n: { getLanguage: () => "en" }, Phase3: {} },
    document: {
      getElementById: (id) => ({ "chat-workspace-text": wsTextEl, "btn-send": sendBtnEl, "chat-input": chatInputEl }[id] || null),
    },
    currentTrajectories: {},
    activeCascadeId: "c1",
    pendingImages: [],
    pendingAttachments: [],
    getSelectedSlashCommand: () => null,
    isPostSendStopGuarded: () => false,
    escapeHtml: (s) => s,
    t: (s) => s,
    Boolean,
    String,
  };
  vm.runInNewContext(ctrlSnippet, chatCtx, { filename: "web/js/chat.js#updateChatControls" });

  // Passing null (as on every keystroke in init.js) MUST preserve existing workspace text
  chatCtx.updateChatControls(false, null, false);
  assert.equal(wsTextEl.textContent, "antigravity-mobile", "wsUri=null must never overwrite #chat-workspace-text with Chat");
  assert.equal(wsTextWrites, 0);
  assert.equal(sendClassWrites, 1);

  // Repeat identical call -> dirty-check skips DOM writes
  chatCtx.updateChatControls(false, null, false);
  assert.equal(sendClassWrites, 1, "identical updateChatControls call must skip redundant sendBtn writes");

  // Explicit empty string "" switches to Standalone Chat label ("独立对话")
  chatCtx.updateChatControls(false, "", false);
  assert.equal(wsTextEl.textContent, "独立对话");
  assert.equal(wsTextWrites, 1);

  // 2. Phase3.syncExpandInputButton fast-returns on empty value without reading scrollHeight,
  //    and renderSuggestedResponses skips syncSuggestedChipMaxWidth when visible is empty.
  const phase3Src = readWebFile("js/phase3.js");
  assert.match(phase3Src, /if\s*\(!val\)\s*\{\s*if\s*\(!btn\.classList\.contains\("hidden"\)\)/);
  const suggMatch = phase3Src.match(/renderSuggestedResponses\s*\(\)\s*\{[\s\S]*?\n    \},/);
  assert.ok(suggMatch, "expected renderSuggestedResponses in phase3.js");
  const visibleIdx = suggMatch[0].indexOf("if (visible.length === 0)");
  const chipMaxIdx = suggMatch[0].indexOf("this.syncSuggestedChipMaxWidth()");
  assert.ok(visibleIdx > 0 && chipMaxIdx > visibleIdx, "syncSuggestedChipMaxWidth must run only after visible.length > 0");

  // 3. SubagentManager.renderFloating dirty-checks _lastFloatingSig
  const subSrc = readWebFile("js/subagents.js");
  let floatingWrites = 0;
  let _cardHtml = "";
  const subCard = {
    classList: makeClassList(["hidden"]),
    get innerHTML() { return _cardHtml; },
    set innerHTML(v) { floatingWrites++; _cardHtml = v; },
  };
  const subCtx = {
    window: { I18n: { getLanguage: () => "en" } },
    document: { getElementById: (id) => (id === "subagents-card" ? subCard : null) },
    escapeHtml: (s) => String(s || ""),
    t: (s) => s,
    Map,
    Array,
    String,
    Boolean,
  };
  vm.runInNewContext(subSrc + "\nthis.__SM = SubagentManager;", subCtx, { filename: "web/js/subagents.js" });
  const sm = subCtx.__SM;
  sm.sync({ subagents: [] });
  const writesAfterEmpty1 = floatingWrites;
  sm.sync({ subagents: [] });
  assert.equal(floatingWrites, writesAfterEmpty1, "repeated empty SubagentManager.renderFloating must do 0 innerHTML writes");
  sm.sync({ subagents: [{ conversationId: "s1", status: "running", role: "auditor", stepCount: 3 }] });
  const writesAfterRun1 = floatingWrites;
  sm.sync({ subagents: [{ conversationId: "s1", status: "running", role: "auditor", stepCount: 3 }] });
  assert.equal(floatingWrites, writesAfterRun1, "unchanged running subagent list must skip innerHTML rewrite");

  // 4. V233.applyBranchDecorations O(1) fast-returns on non-branched chats without touching streamEl.children
  const v233Src = readWebFile("js/v233.js");
  let childrenAccessed = 0;
  const fakeStream = {
    dataset: {},
    get children() { childrenAccessed++; return []; },
  };
  const v233Ctx = {
    window: {},
    document: {
      readyState: "loading",
      addEventListener() {},
      getElementById: () => null,
    },
    Map,
    Set,
    Array,
    String,
    Number,
    Boolean,
  };
  vm.runInNewContext(v233Src, v233Ctx, { filename: "web/js/v233.js" });
  v233Ctx.window.V233.syncBranchState("plain-cid", { branchOrigin: null, sideQuestions: [] }, { deferApply: true });
  v233Ctx.window.V233.applyBranchDecorations(fakeStream, "plain-cid");
  assert.equal(childrenAccessed, 0, "applyBranchDecorations must O(1) fast-return on non-branched chats without scanning children");
});

test("#11.13 style.css mp-chip-rim-flow uses finite GPU-composited opacity with prefers-reduced-motion and zero magenta", () => {
  const css = readWebFile("style.css");
  const kfMatch = css.match(/@keyframes\s+mp-chip-rim-flow\s*\{[\s\S]*?\}/);
  assert.ok(kfMatch, "expected @keyframes mp-chip-rim-flow in style.css");
  assert.equal(kfMatch[0].includes("background-position"), false, "mp-chip-rim-flow must not animate non-composited background-position");
  assert.match(kfMatch[0], /opacity:/, "mp-chip-rim-flow should animate GPU-composited opacity");

  const ruleMatch = css.match(/\.chip-model-switch\.chip-xhigh::before\s*\{[\s\S]*?\}/);
  assert.ok(ruleMatch, "expected .chip-model-switch.chip-xhigh::before rule in style.css");
  assert.equal(ruleMatch[0].includes("infinite"), false, "mp-chip-rim-flow must not run infinitely while idle");
  assert.match(css, /@media\s*\(prefers-reduced-motion:\s*reduce\)\s*\{[\s\S]*?\.chip-model-switch\.chip-xhigh::before/);

  // Respect no-magenta rule in chip rim gradients
  const chipSection = css.slice(css.indexOf(".chip-model-switch.chip-gemini"), css.indexOf("/* Long-press 2-level Model Picker Popover */"));
  assert.equal(/#(ff00ff|ec4899|d946ef|f43f5e|a855f7|c026d3|e879f9)/i.test(chipSection), false, "chip rim colors must not use magenta/purple");
});

test("#11.1, #11.4, #11.8 & #11.11 Phase 2: append-only patchAgentBodyHtml, tool step WeakMap memo, lazy details hydration, delegated nav drag/folder, and content-visibility", () => {
  // 1. patchAgentBodyHtml append-only streaming DOM: never mutates .agent-md-prefix on pure tail updates
  const chatSrc = readWebFile("js/chat.js");
  const patchStart = chatSrc.indexOf("function patchAgentBodyHtml(");
  const patchEnd = chatSrc.indexOf("\nfunction scheduleRenderMessages(", patchStart);
  assert.ok(patchStart > 0 && patchEnd > patchStart, "failed to slice patchAgentBodyHtml");
  const patchSnippet = chatSrc.slice(patchStart, patchEnd);

  let bodyFullWrites = 0;
  let prefixFullWrites = 0;
  let prefixAppends = [];
  let tailWrites = [];
  const prefixNode = {
    get innerHTML() { return this._html || ""; },
    set innerHTML(v) { prefixFullWrites++; this._html = v; },
    insertAdjacentHTML(pos, html) { prefixAppends.push({ pos, html }); this._html = (this._html || "") + html; },
  };
  const tailNode = {
    get innerHTML() { return this._html || ""; },
    set innerHTML(v) { tailWrites.push(v); this._html = v; },
  };
  let mountedDual = false;
  const attrs = new Map();
  const bodyEl = {
    get innerHTML() { return this._html || ""; },
    set innerHTML(v) {
      bodyFullWrites++;
      this._html = v;
      mountedDual = v.includes("agent-md-prefix");
    },
    getAttribute: (k) => attrs.get(k) || null,
    setAttribute: (k, v) => attrs.set(k, String(v)),
    removeAttribute: (k) => attrs.delete(k),
    querySelector: (sel) => {
      if (!mountedDual) return null;
      if (sel === ":scope > .agent-md-prefix") return prefixNode;
      if (sel === ":scope > .agent-md-tail") return tailNode;
      return null;
    },
    querySelectorAll: () => [],
  };
  const patchCtx = { document: { createElement: () => ({ innerHTML: "", querySelectorAll: () => [], childNodes: [] }) }, Number, String, Array };
  vm.runInNewContext(patchSnippet, patchCtx, { filename: "web/js/chat.js#patchAgentBodyHtml" });

  // Frame 1: mount dual wrappers
  patchCtx.patchAgentBodyHtml(bodyEl, "<p>A</p><p>B</p>", { sessionId: 1, reset: false, prefixLen: 5, prefixHtml: "<p>A</p>", newlySealedHtml: "<p>A</p>", tailHtml: "<p>B</p>" });
  assert.equal(bodyFullWrites, 1);

  // Frame 2: pure tail token -> ZERO bodyEl/prefix writes, only tailEl updated!
  patchCtx.patchAgentBodyHtml(bodyEl, "<p>A</p><p>B2</p>", { sessionId: 1, reset: false, prefixLen: 5, prefixHtml: "<p>A</p>", newlySealedHtml: "", tailHtml: "<p>B2</p>" });
  assert.equal(bodyFullWrites, 1, "pure tail growth must not rebuild bodyEl.innerHTML");
  assert.equal(prefixFullWrites, 0, "pure tail growth must not touch prefixEl.innerHTML");
  assert.equal(prefixAppends.length, 0);
  assert.deepEqual(tailWrites, ["<p>B2</p>"]);

  // Frame 3: new block sealed -> append-only insertAdjacentHTML("beforeend", newlySealedHtml)!
  patchCtx.patchAgentBodyHtml(bodyEl, "<p>A</p><p>B2</p><p>C</p>", { sessionId: 1, reset: false, prefixLen: 12, prefixHtml: "<p>A</p><p>B2</p>", newlySealedHtml: "<p>B2</p>", tailHtml: "<p>C</p>" });
  assert.equal(bodyFullWrites, 1, "sealing new block must not rebuild bodyEl.innerHTML");
  assert.equal(prefixFullWrites, 0, "sealing new block must not overwrite prefixEl.innerHTML");
  assert.deepEqual(prefixAppends, [{ pos: "beforeend", html: "<p>B2</p>" }]);
  assert.deepEqual(tailWrites, ["<p>B2</p>", "<p>C</p>"]);

  // 2. WeakMap memoization of parseDesktopToolStepWeb & incremental patchToolBatchEl & lazy markdown store
  assert.match(chatSrc, /const _parsedToolStepMemo = typeof WeakMap === "function" \? new WeakMap\(\) : null;/);
  assert.match(chatSrc, /function patchToolBatchEl\(/);
  assert.match(chatSrc, /function hydrateLazyMarkdownIn\(/);
  assert.match(chatSrc, /maybeTriggerKatexLazyLoad\(isSessionSwitch \? items : changedItems/);

  // 3. nav.js binds drag/folder listeners ONCE via delegation and signature-guards stickyHeaderEl
  const navSrc = readWebFile("js/nav.js");
  assert.match(navSrc, /if \(!listEl \|\| listEl\.__dragFolderDelegated\) return;/);
  assert.match(navSrc, /if \(stickyHeaderEl\._lastStickyHtml !== quickFilterBarHtml\)/);
  assert.match(navSrc, /const canPatchInPlace = !forceReorder && layoutKey === listEl\._lastListLayoutKey/);

  // 4. style.css keeps native scroll anchoring + avoids content-visibility: auto jump on bottom-anchored chat rows,
  //    while preserving content-visibility: auto on uniform-height conversation list cards and display: contents wrappers.
  const css = readWebFile("style.css");
  const msgContainerMatch = css.match(/\.messages-container\s*\{[^}]*\}/);
  assert.ok(msgContainerMatch, ".messages-container rule must exist");
  assert.match(msgContainerMatch[0], /overflow-anchor:\s*auto;/, ".messages-container must allow native scroll anchoring");
  assert.doesNotMatch(msgContainerMatch[0], /overflow-anchor:\s*none;/, ".messages-container must not disable scroll anchoring");
  assert.doesNotMatch(
    css,
    /\.message-row[^{]*\{[^}]*content-visibility:\s*auto;/,
    "historical .message-row must not use content-visibility: auto (causes wheel & scrollbar drift in bottom-anchored chats, #303)"
  );
  assert.match(css, /\.conv-card-wrapper\s*\{[\s\S]*?content-visibility:\s*auto;/, "top-down .conv-card-wrapper should retain content-visibility: auto");
  assert.match(css, /\.agent-md-prefix,\s*\.agent-md-tail\s*\{\s*display:\s*contents;\s*\}/);
});

test("Issue #303: initScrollListener ignores native overflow-anchor deltaY==deltaH compensation without poisoning manual scroll or stepper", () => {
  const chatSource = readWebFile("js/chat.js");
  const startIdx = chatSource.indexOf("function initScrollListener()");
  const endIdx = chatSource.indexOf("  // 桌面端滚轮上滚");
  assert.ok(startIdx > 0 && endIdx > startIdx, "failed to slice initScrollListener");
  const snippet = chatSource.slice(startIdx, endIdx) + "\n}";

  const listeners = new Map();
  const rafQueue = [];
  let wakeCalls = 0;
  let dimCalls = 0;
  let bookmarkSaves = 0;

  const userRow0 = { offsetTop: 0, getAttribute: () => "0" };
  const userRow1 = { offsetTop: 500, getAttribute: () => "4" };
  const streamEl = {
    dataset: {},
    scrollTop: 400,
    scrollHeight: 1600,
    clientHeight: 600,
    offsetTop: 0,
    childElementCount: 4,
    querySelectorAll: () => [userRow0, userRow1],
    querySelector: () => userRow0,
    addEventListener(evt, fn) {
      if (!listeners.has(evt)) listeners.set(evt, []);
      listeners.get(evt).push(fn);
    },
    dispatchEvent(ev) {
      for (const fn of listeners.get(ev.type) || []) fn(ev);
    },
  };

  const ctx = {
    window: { onscrollend: null, MgyTurnOutline: { syncFromVisibleUserRow() {} } },
    document: { getElementById: (id) => (id === "messages-stream" ? streamEl : null) },
    CustomEvent: class CustomEvent { constructor(type) { this.type = type; } },
    requestAnimationFrame: (cb) => { rafQueue.push(cb); return rafQueue.length; },
    setTimeout: () => 1,
    clearTimeout: () => {},
    activeCascadeId: "cid-anchor",
    hasInitiallyAligned: true,
    autoFollowStream: false,
    userIsNearBottom: false,
    isUserTouching: false,
    isProgrammaticScroll: false,
    pjsLastScrollTop: 400,
    pjsLastScrollHeight: 1600,
    chatBookmarkSaveDebounceTimer: null,
    pendingScrollEndBookmarkCascadeId: null,
    chatEntryScrollContext: { cascadeId: "cid-anchor", hasUserManuallyScrolled: false },
    initPromptJumpStepper() {},
    getCachedStreamUserRows: () => [userRow0, userRow1],
    getVisibleTurnIndex: () => 0,
    markChatScrollBookmarkAtBottom() {},
    scheduleLiveChatBookmarkCapture() {},
    saveCurrentChatScrollBookmark() { bookmarkSaves++; },
    hidePromptJumpStepperImmediately() {},
    wakePromptJumpStepper() { wakeCalls++; },
    dimPromptJumpStepperOnScrollDown() { dimCalls++; },
    applyPromptJumpStepperButtons() {},
    getStepsWindowState: () => null,
    Math,
  };

  vm.runInNewContext(snippet, ctx, { filename: "web/js/chat.js#anchor-compensation" });
  ctx.initScrollListener();

  // 1. Browser overflow-anchor expands content above viewport by +240px and shifts scrollTop by +240px
  streamEl.scrollHeight = 1840;
  streamEl.scrollTop = 640;
  for (const fn of listeners.get("scroll") || []) fn();
  rafQueue.shift()();

  assert.equal(ctx.chatEntryScrollContext.hasUserManuallyScrolled, false, "anchor compensation must not poison hasUserManuallyScrolled");
  assert.equal(ctx.pendingScrollEndBookmarkCascadeId, null, "anchor compensation must not schedule a phantom bookmark");
  assert.equal(dimCalls, 0, "anchor compensation must not falsely dim stepper as downward scroll");
  assert.equal(wakeCalls, 0, "anchor compensation must not spuriously wake stepper");

  // 2. Real manual upward scroll (deltaY = -120, deltaH = 0) works normally
  streamEl.scrollTop = 520;
  for (const fn of listeners.get("scroll") || []) fn();
  rafQueue.shift()();

  assert.equal(ctx.chatEntryScrollContext.hasUserManuallyScrolled, true, "real manual scroll must mark hasUserManuallyScrolled");
  assert.equal(ctx.pendingScrollEndBookmarkCascadeId, "cid-anchor", "real manual scroll away from bottom must queue bookmark");
  assert.equal(wakeCalls, 1, "real upward scroll must wake prompt jump stepper");
  assert.equal(bookmarkSaves, 0);
});

test("PERF-01 i18n.js skips MutationObserver in zh-CN and caches rec.target skip checks across addedNodes", async () => {
  const i18nSrc = readWebFile("js/i18n.js");
  let observerCount = 0;
  let disconnectedCount = 0;
  let lastCallback = null;
  class MockMutationObserver {
    constructor(cb) {
      observerCount++;
      lastCallback = cb;
    }
    observe() {}
    disconnect() { disconnectedCount++; }
  }
  const storage = new Map([["antigravity_language", "zh"]]);
  const rootAttrs = new Map();
  const ctx = {
    window: {
      location: { origin: "http://127.0.0.1:9800" },
      dispatchEvent: () => {},
      CustomEvent: class { constructor(t, d) { this.type = t; this.detail = d?.detail; } },
      requestAnimationFrame: (cb) => { cb(); return 1; },
    },
    document: {
      readyState: "complete",
      documentElement: { setAttribute: (k, v) => rootAttrs.set(k, v), getAttribute: (k) => rootAttrs.get(k) || "" },
      body: { nodeType: 1, getAttribute: () => null, hasAttribute: () => false },
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener: () => {},
      createTreeWalker: () => ({ nextNode: () => null }),
    },
    navigator: { language: "zh-CN", languages: ["zh-CN"] },
    localStorage: { getItem: (k) => storage.get(k) || null, setItem: (k, v) => storage.set(k, String(v)) },
    fetch: async () => ({ ok: true, json: async () => ({ dict: {}, rules: [] }) }),
    MutationObserver: MockMutationObserver,
    Node: { ELEMENT_NODE: 1, TEXT_NODE: 3 },
    NodeFilter: { SHOW_ELEMENT: 1, SHOW_TEXT: 4, FILTER_ACCEPT: 1, FILTER_REJECT: 2 },
    Map,
    Set,
    Array,
    String,
    Object,
    RegExp,
    Promise,
    console,
  };
  vm.runInNewContext(i18nSrc, ctx, { filename: "web/js/i18n.js#perf01" });

  // In zh-CN, MutationObserver must NOT be started on boot
  assert.equal(observerCount, 0, "zh-CN must not allocate a document.body MutationObserver");

  // Switch to en -> observer starts, and 50 addedNodes inside a skipped target do at most 1 skip-check
  await ctx.window.I18n.setLanguage("en");
  assert.equal(observerCount, 1);
  let skipChecks = 0;
  const skippedTarget = {
    nodeType: 1,
    tagName: "DIV",
    parentElement: null,
    matches: (sel) => {
      skipChecks++;
      return sel.includes("data-i18n-skip");
    },
  };
  const addedNodes = Array.from({ length: 50 }, () => ({
    nodeType: 1,
    tagName: "SPAN",
    parentElement: skippedTarget,
    matches: () => { skipChecks++; return false; },
  }));
  lastCallback([{ type: "childList", target: skippedTarget, addedNodes }]);
  assert.equal(skipChecks, 1, "skipped rec.target must short-circuit all 50 addedNodes with O(1) matches() check");

  // Switching back to zh disconnects observer
  await ctx.window.I18n.setLanguage("zh");
  assert.equal(disconnectedCount, 1, "switching back to zh-CN must disconnect MutationObserver");
});

test("PERF-02 chat.js findFirstVisibleMessageRow is O(log N), handles hidden rows, pauses hidden elapsed timers, and gates branch decorations", () => {
  const chatSrc = readWebFile("js/chat.js");
  const startIdx = chatSrc.indexOf("function findFirstVisibleMessageRow(");
  const endIdx = chatSrc.indexOf("let pendingScrollEndBookmarkCascadeId =", startIdx);
  assert.ok(startIdx > 0 && endIdx > startIdx, "failed to slice findFirstVisibleMessageRow");
  const snippet = chatSrc.slice(startIdx, endIdx);
  const ctx = {};
  vm.runInNewContext(snippet, ctx, { filename: "web/js/chat.js#findFirstVisibleMessageRow" });

  // 400 rows including periodic zero-height hidden rows
  let rectReads = 0;
  const rows = Array.from({ length: 400 }, (_, i) => {
    const hidden = i % 17 === 0;
    return {
      idx: i,
      getBoundingClientRect() {
        rectReads++;
        if (hidden) return { top: 0, bottom: 0, height: 0 };
        return { top: i * 100 - 25000, bottom: (i + 1) * 100 - 25000, height: 100 };
      },
    };
  });
  const thresholdTop = 8;
  const linearExpected = rows.find((r) => {
    const rect = r.getBoundingClientRect();
    return rect.height > 0 && rect.bottom > thresholdTop;
  });

  rectReads = 0;
  const found = ctx.findFirstVisibleMessageRow(rows, thresholdTop);
  assert.ok(found && found.row === linearExpected, "binary search must return exact same first visible row as linear scan");
  assert.ok(rectReads <= 15, `expected O(log N) <= 15 rect reads for 400 rows, got ${rectReads}`);

  // Also verify visibilityState pause & branch decoration gate in chat.js
  assert.match(chatSrc, /const updateAll = \(\) => \{\s*if \(typeof document !== "undefined" && document\.visibilityState === "hidden"\) return;/);
  assert.match(chatSrc, /if \(hasDOMChanges \|\| isSessionSwitch\) \{\s*window\.V233\?\.applyBranchDecorations\?\.\(streamEl, activeCascadeId\);/);
});

test("PERF-03 v233.js fast-skips unchanged branch decorations, bounds caches, and guards stale media preview HEAD responses", async () => {
  const v233Src = readWebFile("js/v233.js");
  let resolveFirstHead;
  let resolveSecondHead;
  let headCount = 0;
  const dlg = { open: false, showModal() { this.open = true; }, close() { this.open = false; }, addEventListener() {} };
  const bodyEl = { innerHTML: "", querySelector: () => null };
  const byId = new Map([
    ["dialog-media-preview", dlg],
    ["media-dialog-title", { textContent: "" }],
    ["media-dialog-ext", { href: "" }],
    ["media-dialog-body", bodyEl],
  ]);

  const ctx = {
    window: {
      isRelayOrigin: () => false,
      resolveMediaRawUrl: (u) => `/api/v1/files/raw?uri=${encodeURIComponent(u)}`,
    },
    document: {
      readyState: "loading",
      addEventListener() {},
      getElementById: (id) => byId.get(id) || null,
    },
    fetch: () => {
      headCount++;
      return new Promise((res) => {
        if (headCount === 1) resolveFirstHead = res;
        else resolveSecondHead = res;
      });
    },
    encodeURIComponent,
    isSafeURL: () => true,
    Map,
    Set,
    Array,
    String,
    Number,
    Boolean,
    Promise,
  };
  vm.runInNewContext(v233Src, ctx, { filename: "web/js/v233.js#perf03" });

  // 1. applyBranchDecorations skips rescanning streamEl.children when fastDecorSig + node refs match,
  //    but immediately re-decorates after an innerHTML rebuild even with identical childCount & IDs
  ctx.window.V233.syncBranchState("cid-b", { branchOrigin: { parentCascadeId: "parent-1", forkStepIndex: 2, isSideQuestion: true }, sideQuestions: [] }, { deferApply: true });
  let childReads = 0;
  let currentRows = [
    { id: "row-0", classList: makeClassList(["message-row"]), dataset: { stepIndex: "0" }, getAttribute: () => "0", querySelector: () => null, insertBefore() {} },
  ];
  const fakeStream = {
    dataset: {},
    get childElementCount() { return currentRows.length; },
    get firstElementChild() { return currentRows[0] || null; },
    get lastElementChild() { return currentRows[currentRows.length - 1] || null; },
    querySelectorAll: () => [],
    insertBefore() {},
    get children() { childReads++; return currentRows; },
  };
  ctx.window.V233.applyBranchDecorations(fakeStream, "cid-b");
  const readsAfterFirst = childReads;
  assert.ok(readsAfterFirst >= 1);
  assert.equal(currentRows[0].classList.contains("branch-shared-hidden"), true, "initial render must decorate shared prefix row");
  ctx.window.V233.applyBranchDecorations(fakeStream, "cid-b");
  assert.equal(childReads, readsAfterFirst, "unchanged fastDecorSig + DOM refs must skip rescanning streamEl.children");

  // Simulate full streamEl.innerHTML rebuild with fresh DOM nodes carrying identical childCount & row ID
  currentRows = [
    { id: "row-0", classList: makeClassList(["message-row"]), dataset: { stepIndex: "0" }, getAttribute: () => "0", querySelector: () => null, insertBefore() {} },
  ];
  ctx.window.V233.applyBranchDecorations(fakeStream, "cid-b");
  assert.ok(childReads > readsAfterFirst, "innerHTML rebuild with fresh DOM nodes must invalidate fastDecorSig");
  assert.equal(currentRows[0].classList.contains("branch-shared-hidden"), true, "rebuilt DOM row must receive branch decorations");

  // Standalone forked / promoted-from-side-question conversation (isSideQuestion: false) must NEVER hide rows
  ctx.window.V233.syncBranchState("cid-promoted", { branchOrigin: { parentCascadeId: "parent-1", parentTitle: "Parent", forkStepIndex: 10, isSideQuestion: false }, sideQuestions: [] }, { deferApply: true });
  const promotedRow = { id: "row-p0", classList: makeClassList(["message-row", "agent"]), dataset: { stepIndex: "5" }, getAttribute: () => "5", querySelector: () => null, insertBefore() {}, appendChild() {} };
  currentRows = [promotedRow];
  ctx.window.V233.applyBranchDecorations(fakeStream, "cid-promoted");
  assert.equal(promotedRow.classList.contains("branch-shared-hidden"), false, "standalone forked/promoted conversation must never hide inherited messages");
  assert.equal(promotedRow.classList.contains("branch-shared-prefix"), false);

  // 2. openMediaPreviewModal ignores stale HEAD response after newer open
  ctx.window.V233.openMediaPreviewModal("old.mp4", "old.mp4");
  ctx.window.V233.openMediaPreviewModal("new.mp4", "new.mp4");
  resolveSecondHead({ status: 200, headers: { get: () => "1024" } });
  await new Promise((r) => setTimeout(r, 10));
  assert.ok(bodyEl.innerHTML.includes("new.mp4"));
  resolveFirstHead({ status: 200, headers: { get: () => "1024" } });
  await new Promise((r) => setTimeout(r, 10));
  assert.ok(bodyEl.innerHTML.includes("new.mp4"), "stale HEAD response must not overwrite newer media preview");
  assert.equal(bodyEl.innerHTML.includes("old.mp4"), false);
});

test("PERF-04 init.js video preview seq guard, cockpit.js idempotent initQuotaModule, and nav.js ResizeObserver borderBoxSize", async () => {
  // 1. init.js openVideoPreviewModal revokes stale blob URL if closed mid-cache-lookup and works on 2nd synchronous reopen
  const initSrc = readWebFile("js/init.js");
  const startIdx = initSrc.indexOf("let videoPreviewOpenSeq = 0;");
  const endIdx = initSrc.indexOf('if ("serviceWorker" in navigator)', startIdx);
  assert.ok(startIdx > 0 && endIdx > startIdx, "failed to slice openVideoPreviewModal");
  const videoSnippet = initSrc.slice(startIdx, endIdx);

  let resolveCacheOpen;
  const revokedUrls = [];
  let createdBlobSeq = 0;
  let overlayEl = null;
  let closeHandler = null;
  const vidEl = {
    dataset: {},
    style: {},
    src: "",
    paused: false,
    pause() { this.paused = true; },
    removeAttribute(k) { if (k === "src") this.src = ""; },
    load() {},
    play() { return Promise.resolve(); },
  };
  const closeBtn = { addEventListener: (ev, fn) => { if (ev === "click") closeHandler = fn; } };
  const videoCtx = {
    window: {},
    isSafeURL: (u) => !String(u).startsWith("javascript:"),
    URL: {
      createObjectURL: () => `blob:test-${++createdBlobSeq}`,
      revokeObjectURL: (u) => revokedUrls.push(u),
    },
    caches: {
      open: () => new Promise((res) => { resolveCacheOpen = res; }),
    },
    document: {
      getElementById: (id) => (id === "mgy-video-preview-modal" ? overlayEl : null),
      createElement: () => {
        overlayEl = {
          id: "",
          className: "",
          classList: makeClassList([]),
          style: {},
          innerHTML: "",
          addEventListener: () => {},
          querySelector: (sel) => (sel === "video" ? vidEl : sel === ".mgy-video-preview-close" ? closeBtn : { textContent: "" }),
        };
        return overlayEl;
      },
      body: { appendChild: () => {} },
      addEventListener: () => {},
    },
    Promise,
    String,
    Math,
  };
  vm.runInNewContext(videoSnippet, videoCtx, { filename: "web/js/init.js#video-preview" });

  // Open video 1 -> close BEFORE caches.open resolves -> stale cache hit must NOT assign src or leak blob
  videoCtx.window.openVideoPreviewModal("/api/v1/files/raw?uri=clip1.mp4", "clip1");
  closeHandler();
  assert.equal(overlayEl.classList.contains("hidden"), true);
  resolveCacheOpen({ match: async () => ({ blob: async () => ({ size: 100 }) }) });
  await new Promise((r) => setTimeout(r, 15));
  assert.equal(vidEl.src, "", "closed video modal must drop stale async cache resolution");
  assert.equal(createdBlobSeq, 0, "stale cache hit before blob creation must not allocate ObjectURL");

  // Reopen synchronously with blob: URL after close -> overlay must unhide BEFORE assignSrc so playback starts!
  videoCtx.window.openVideoPreviewModal("blob:direct-clip-2", "clip2");
  assert.equal(overlayEl.classList.contains("hidden"), false);
  assert.equal(vidEl.src, "blob:direct-clip-2", "reopening modal with blob: URL must assign src cleanly");

  // 2. cockpit.js initQuotaModule is idempotent (calling twice registers intervals only once)
  const cockpitSrc = readWebFile("js/cockpit.js");
  const qStart = cockpitSrc.indexOf("let _quotaModuleInitialized = false;");
  const qEnd = cockpitSrc.indexOf("let cachedGlobalBackgroundTasks =", qStart);
  assert.ok(qStart > 0 && qEnd > qStart, "failed to slice initQuotaModule");
  let intervalCalls = 0;
  const cockpitCtx = {
    document: { getElementById: () => null, addEventListener: () => {} },
    window: { addEventListener: () => {} },
    setInterval: () => { intervalCalls++; return intervalCalls; },
    setTimeout: () => 0,
    clearTimeout: () => {},
    quotaRefreshTimer: null,
    quotaCountdownTimer: null,
    quotaReconcileTimer: null,
    fetchCockpitQuotas: () => {},
    fetchGlobalBackgroundTasksBar: () => {},
    initQuotaTabs: () => {},
    refreshTokenHistoryIfStale: () => {},
    isTokenHistoryTabVisible: () => false,
    isConversationListActive: () => false,
    refreshQuotaState: () => {},
    updateQuotaCountdownLabels: () => {},
    renderQuotaBar: () => {},
    renderQuotaCard: () => {},
    cachedQuotaData: null,
    openQuotaDrawer: () => {},
    closeQuotaDrawer: () => {},
    toggleQuotaSettings: () => {},
    quotaConfig: {},
    saveQuotaConfig: () => {},
    renderQuotaSettingsBody: () => {},
  };
  vm.runInNewContext(cockpitSrc.slice(qStart, qEnd), cockpitCtx, { filename: "web/js/cockpit.js#initQuota" });
  cockpitCtx.initQuotaModule();
  const afterFirst = intervalCalls;
  assert.ok(afterFirst >= 3, "first initQuotaModule call must register timers");
  cockpitCtx.initQuotaModule();
  assert.equal(intervalCalls, afterFirst, "second initQuotaModule call must be a no-op");

  // 3. nav.js initBottomStackObserver uses borderBoxSize without getBoundingClientRect and diff-guards CSS var writes
  const navSrc = readWebFile("js/nav.js");
  const bStart = navSrc.indexOf("function initBottomStackObserver()");
  const bEnd = navSrc.indexOf("window.NewChatLaunchpadPrefs =", bStart);
  assert.ok(bStart > 0 && bEnd > bStart, "failed to slice initBottomStackObserver");
  let rectCalls = 0;
  let cssWrites = [];
  let roCb = null;
  const stackEl = { getBoundingClientRect: () => { rectCalls++; return { height: 112 }; } };
  const viewEl = { style: { setProperty: (k, v) => cssWrites.push([k, v]) } };
  const navCtx = {
    document: { getElementById: (id) => (id === "chat-bottom-stack" ? stackEl : id === "view-chat" ? viewEl : null) },
    ResizeObserver: class { constructor(cb) { roCb = cb; } observe() {} },
    Math,
    Number,
    Array,
  };
  vm.runInNewContext(navSrc.slice(bStart, bEnd), navCtx, { filename: "web/js/nav.js#bottomStack" });
  navCtx.initBottomStackObserver();
  assert.equal(rectCalls, 1);
  assert.deepEqual(cssWrites, [["--bottom-stack-h", "112px"]]);
  // Same height via borderBoxSize -> zero rect calls and zero CSS var writes
  roCb([{ borderBoxSize: [{ blockSize: 112 }] }]);
  assert.equal(rectCalls, 1, "ResizeObserver callback must use borderBoxSize without forcing reflow");
  assert.equal(cssWrites.length, 1, "unchanged height must skip setProperty write");
  // Changed height -> zero rect calls and 1 CSS var write
  roCb([{ borderBoxSize: [{ blockSize: 148.2 }] }]);
  assert.equal(rectCalls, 1);
  assert.deepEqual(cssWrites[1], ["--bottom-stack-h", "149px"]);
});

test("BTW-PROMOTE v233.js renders Proposal A banner, gates while running, and promotes to standalone chat", async () => {
  const v233Src = readWebFile("js/v233.js");
  let running = true;
  let sheetOpts = null;
  let promoteFetchReq = null;
  let navigatedHash = "";
  let refreshCount = 0;

  const bannerAttrs = new Map();
  const bannerListeners = new Map();
  const bannerEl = {
    id: "btw-branch-origin-banner",
    classList: makeClassList(["btw-branch-origin-banner", "hidden"]),
    innerHTML: "",
    getAttribute: (k) => bannerAttrs.get(k) ?? null,
    setAttribute: (k, v) => bannerAttrs.set(k, String(v)),
    querySelector: (sel) => ({
      addEventListener: (_ev, fn) => bannerListeners.set(sel, fn),
    }),
  };
  const streamEl = {
    dataset: {},
    parentNode: { insertBefore() {} },
    childElementCount: 0,
    firstElementChild: null,
    lastElementChild: null,
    children: [],
    querySelectorAll: () => [],
  };
  const byId = new Map([
    ["btw-branch-origin-banner", bannerEl],
    ["messages-stream", streamEl],
  ]);

  const ctx = {
    activeCascadeId: "side-1",
    currentTrajectories: {
      "side-1": { workspaceUris: ["file:///tmp/repo"] },
    },
    isCascadeRunning: () => running,
    navigateTo: (h) => { navigatedHash = h; },
    loadConversations: () => { refreshCount++; },
    window: {
      isRelayOrigin: () => false,
      showToast: () => {},
      MgyDialog: {
        actionSheet: async (opts) => {
          sheetOpts = opts;
          return "worktree";
        },
      },
    },
    document: {
      readyState: "loading",
      addEventListener() {},
      getElementById: (id) => byId.get(id) || null,
      querySelector: () => null,
    },
    fetch: async (url, init) => {
      promoteFetchReq = { url, body: JSON.parse(init.body) };
      return {
        ok: true,
        json: async () => ({
          ok: true,
          cascadeId: "standalone-99",
          promotedFromCascadeId: "side-1",
          parentCascadeId: "parent-1",
        }),
      };
    },
    encodeURIComponent,
    isSafeURL: () => true,
    Map,
    Set,
    Array,
    String,
    Number,
    Boolean,
    Promise,
  };
  vm.runInNewContext(v233Src, ctx, { filename: "web/js/v233.js#btw-promote" });

  // 1. While side question is running, Proposal A banner renders with disabled promote button
  ctx.window.V233.syncBranchState("side-1", {
    branchOrigin: { parentCascadeId: "parent-1", parentTitle: "论文答辩", forkStepIndex: 4, forkTurnNumber: 2, isSideQuestion: true },
    sideQuestions: [],
  });
  assert.equal(bannerEl.classList.contains("is-side-question"), true);
  assert.ok(bannerEl.innerHTML.includes('data-btw-action="promote-standalone"'), "side question banner must include promote button");
  assert.ok(bannerEl.innerHTML.includes("前文默认折叠"));
  assert.ok(bannerEl.innerHTML.includes("disabled"), "promote button must be disabled while side question is running");

  // 2. Once idle, promote button is enabled and triggers actionSheet + POST /gateway/btw/promote + navigation
  running = false;
  ctx.window.V233.applyBranchDecorations(streamEl, "side-1");
  assert.equal(bannerEl.innerHTML.includes("disabled"), false, "promote button must be enabled when idle");

  const onPromoteClick = bannerListeners.get('[data-btw-action="promote-standalone"]');
  assert.equal(typeof onPromoteClick, "function");
  await ctx.window.V233.confirmAndPromoteSideQuestion("side-1", { parentCascadeId: "parent-1", isSideQuestion: true });
  assert.ok(sheetOpts && sheetOpts.actions.some((a) => a.id === "current") && sheetOpts.actions.some((a) => a.id === "worktree"));
  assert.deepEqual(promoteFetchReq, {
    url: "/gateway/btw/promote",
    body: { cascadeId: "side-1", parentCascadeId: "parent-1", createWorktree: true },
  });
  assert.equal(navigatedHash, "#c=standalone-99");
  assert.equal(refreshCount, 1);
  assert.equal("side-1" in ctx.currentTrajectories, false, "promoted side question must be pruned from local trajectories");

  // 3. Standalone promoted conversation (isSideQuestion: false) must NOT render promote button
  ctx.activeCascadeId = "standalone-99";
  ctx.window.V233.syncBranchState("standalone-99", {
    branchOrigin: { parentCascadeId: "parent-1", parentTitle: "论文答辩", forkStepIndex: -1, isSideQuestion: false },
    sideQuestions: [],
  });
  assert.equal(bannerEl.classList.contains("is-side-question"), false);
  assert.equal(bannerEl.innerHTML.includes('data-btw-action="promote-standalone"'), false);
});

test("BTW-PROMOTE-FOOTER v233.js puts promote button only on latest branch agent reply, syncs state, and clears floating navbar in CSS", () => {
  const css = readWebFile("style.css");
  assert.ok(
    css.includes("margin: calc(var(--navbar-height) + var(--safe-top) + 8px) 14px 4px;"),
    "style.css must clear floating navbar height on .btw-branch-origin-banner"
  );
  assert.ok(
    css.includes("#view-chat .btw-branch-origin-banner:not(.hidden) + .messages-container"),
    "style.css must collapse duplicate top padding on .messages-container when banner is visible"
  );

  const v233Src = readWebFile("js/v233.js");
  let running = true;
  const createdBars = [];
  const makeFakeBar = () => {
    const attrs = new Map();
    const listeners = new Map();
    return {
      className: "",
      innerHTML: "",
      getAttribute: (k) => attrs.get(k) ?? null,
      setAttribute: (k, v) => attrs.set(k, String(v)),
      querySelector: (sel) => ({
        addEventListener: (_ev, fn) => listeners.set(sel, fn),
      }),
      remove() { this.removed = true; },
      _listeners: listeners,
    };
  };
  const makeFakeRow = (id, stepIdx, classes) => {
    let bar = null;
    return {
      id,
      classList: makeClassList(classes),
      getAttribute: (k) => (k === "data-step-index" ? String(stepIdx) : null),
      querySelector: (sel) => (sel === ":scope > .btw-insert-parent-bar" ? bar : null),
      appendChild: (el) => { bar = el; createdBars.push(el); return el; },
      insertBefore() {},
      getBar: () => bar,
    };
  };

  const rowShared = makeFakeRow("m-shared", 2, ["message-row", "agent"]);
  const rowAgent1 = makeFakeRow("m-agent-1", 6, ["message-row", "agent"]);
  const rowUser2 = makeFakeRow("m-user-2", 7, ["message-row", "user"]);
  const rowAgent2 = makeFakeRow("m-agent-2", 8, ["message-row", "agent"]);
  const allRows = [rowShared, rowAgent1, rowUser2, rowAgent2];

  const bannerAttrs = new Map();
  const bannerEl = {
    id: "btw-branch-origin-banner",
    classList: makeClassList(["btw-branch-origin-banner", "hidden"]),
    innerHTML: "",
    getAttribute: (k) => bannerAttrs.get(k) ?? null,
    setAttribute: (k, v) => bannerAttrs.set(k, String(v)),
    querySelector: () => ({ addEventListener() {} }),
  };
  const streamEl = {
    dataset: {},
    parentNode: { insertBefore() {} },
    get childElementCount() { return allRows.length; },
    get firstElementChild() { return allRows[0] || null; },
    get lastElementChild() { return allRows[allRows.length - 1] || null; },
    children: allRows,
    querySelectorAll: () => [],
  };
  const syncedBtns = [
    { disabled: false, classList: makeClassList(["btw-origin-btn", "primary"]) },
    { disabled: false, classList: makeClassList(["btw-origin-btn", "primary"]) },
  ];
  const byId = new Map([
    ["btw-branch-origin-banner", bannerEl],
    ["messages-stream", streamEl],
  ]);

  const ctx = {
    activeCascadeId: "side-2",
    currentTrajectories: {},
    isCascadeRunning: () => running,
    window: { isRelayOrigin: () => false },
    document: {
      readyState: "loading",
      addEventListener() {},
      getElementById: (id) => byId.get(id) || null,
      querySelector: () => syncedBtns[0],
      querySelectorAll: (sel) => (sel.includes('promote-standalone') ? syncedBtns : []),
      createElement: () => makeFakeBar(),
    },
    encodeURIComponent,
    isSafeURL: () => true,
    Map,
    Set,
    Array,
    String,
    Number,
    Boolean,
    Promise,
  };
  vm.runInNewContext(v233Src, ctx, { filename: "web/js/v233.js#btw-promote-footer" });

  ctx.window.V233.syncBranchState("side-2", {
    branchOrigin: { parentCascadeId: "parent-1", parentTitle: "主对话", forkStepIndex: 4, forkTurnNumber: 2, isSideQuestion: true },
    sideQuestions: [],
  });

  // Shared prefix row gets no bar; earlier branch agent gets only insert; latest branch agent gets insert + disabled promote
  assert.equal(rowShared.getBar(), null, "shared prefix row must not show branch footer");
  assert.ok(rowAgent1.getBar()?.innerHTML.includes('data-btw-action="insert-parent"'));
  assert.equal(rowAgent1.getBar()?.innerHTML.includes('data-btw-action="promote-standalone"'), false, "earlier branch reply must not duplicate promote button");
  assert.ok(rowAgent2.getBar()?.innerHTML.includes('data-btw-action="insert-parent"'));
  assert.ok(rowAgent2.getBar()?.innerHTML.includes('data-btw-action="promote-standalone"'), "latest branch reply must show promote button");
  assert.ok(rowAgent2.getBar()?.innerHTML.includes("disabled"), "latest reply promote button must be disabled while running");

  // Once idle, latest reply promote button becomes enabled
  running = false;
  ctx.window.V233.applyBranchDecorations(streamEl, "side-2");
  assert.equal(rowAgent2.getBar()?.innerHTML.includes("disabled"), false, "latest reply promote button must enable when idle");

  // syncPromoteButtonState must toggle both banner and footer promote buttons
  ctx.window.V233.syncPromoteButtonState("side-2", true);
  assert.equal(syncedBtns[0].disabled, true);
  assert.equal(syncedBtns[1].disabled, true);
  assert.equal(syncedBtns[1].classList.contains("is-disabled"), true);
  ctx.window.V233.syncPromoteButtonState("side-2", false);
  assert.equal(syncedBtns[0].disabled, false);
  assert.equal(syncedBtns[1].disabled, false);
  assert.equal(syncedBtns[1].classList.contains("is-disabled"), false);
});

test("chat.js setChatSyncPillState never overrides unread/bookmark anchors or writes redundant scrollTop when already at bottom", () => {
  const chatSrc = readWebFile("js/chat.js");
  const startIdx = chatSrc.indexOf('let chatSyncState = "live";');
  const endIdx = chatSrc.indexOf("\nfunction renderMessages(", startIdx);
  const funcEnd = chatSrc.indexOf("\n}\n", startIdx + 200);
  const sliceEnd = endIdx > startIdx && endIdx < funcEnd + 2000 ? endIdx : funcEnd + 3;
  assert.ok(startIdx > 0 && sliceEnd > startIdx, "failed to slice setChatSyncPillState");
  const snippet = chatSrc.slice(startIdx, sliceEnd);

  let scrollWrites = 0;
  let _scrollTop = 1000;
  const rafQueue = [];
  const streamEl = {
    scrollHeight: 1600,
    clientHeight: 600,
    classList: makeClassList(),
    querySelector: () => ({ id: "step-1" }),
    get scrollTop() {
      return _scrollTop;
    },
    set scrollTop(v) {
      scrollWrites++;
      _scrollTop = v;
    },
  };
  const pillEl = { classList: makeClassList(["hidden"]), innerHTML: "", setAttribute() {} };
  const ctx = {
    window: {},
    document: {
      getElementById: (id) => ({ "messages-stream": streamEl, "chat-sync-pill": pillEl }[id] || null),
    },
    requestAnimationFrame: (cb) => {
      rafQueue.push(cb);
      return rafQueue.length;
    },
    setTimeout: () => 1,
    clearTimeout: () => {},
    markProgrammaticStreamScroll() {},
    activeCascadeId: "cid-1",
    autoFollowStream: false,
    userIsNearBottom: false,
    pjsLastScrollTop: 1000,
    pjsLastScrollHeight: 1600,
    chatEntryScrollContext: {
      cascadeId: "cid-1",
      bookmark: null,
      isUnreadOnEntry: true,
      hasAppliedAnchor: true,
      hasUserManuallyScrolled: false,
    },
    t: (s) => s,
    Boolean,
    Math,
  };
  vm.runInNewContext(snippet, ctx, { filename: "web/js/chat.js#setChatSyncPillState" });

  // 1. Unread entry anchored mid-stream: syncing -> live must NOT slam to bottom or flip autoFollowStream
  _scrollTop = 320;
  ctx.setChatSyncPillState("syncing");
  ctx.setChatSyncPillState("live");
  while (rafQueue.length) rafQueue.shift()();
  assert.equal(scrollWrites, 0, "unread anchored entry must not be slammed to bottom on live sync");
  assert.equal(_scrollTop, 320);
  assert.equal(ctx.autoFollowStream, false);

  // 2. Normal auto-follow entry already flush at bottom: syncing -> live must be a zero-write no-op
  ctx.chatEntryScrollContext = {
    cascadeId: "cid-1",
    bookmark: null,
    isUnreadOnEntry: false,
    hasAppliedAnchor: false,
    hasUserManuallyScrolled: false,
  };
  ctx.autoFollowStream = true;
  _scrollTop = 1000;
  ctx.setChatSyncPillState("syncing");
  ctx.setChatSyncPillState("live");
  while (rafQueue.length) rafQueue.shift()();
  assert.equal(scrollWrites, 0, "already-at-bottom auto-follow entry must not perform redundant scrollTop writes");

  // 3. Normal auto-follow entry with newly appended live messages below viewport: snaps once cleanly
  streamEl.scrollHeight = 1850;
  ctx.setChatSyncPillState("syncing");
  ctx.setChatSyncPillState("live");
  while (rafQueue.length) rafQueue.shift()();
  assert.equal(scrollWrites, 1, "unseen content below viewport in auto-follow entry should snap once");
  assert.equal(_scrollTop, 1850);
});
