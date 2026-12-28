import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import vm from "node:vm";
import { readBundledAsset } from "./test_asset_loader.mjs";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

function createFakeButton(attrs = {}) {
  const classes = new Set();
  const attrMap = new Map(Object.entries(attrs));
  return {
    scrolledIntoViewCount: 0,
    classList: {
      add: (...cs) => cs.forEach((c) => classes.add(c)),
      remove: (...cs) => cs.forEach((c) => classes.delete(c)),
      contains: (c) => classes.has(c),
      toggle: (c, force) =>
        force === undefined
          ? (classes.has(c) ? classes.delete(c) : classes.add(c))
          : (force ? classes.add(c) : classes.delete(c)),
    },
    setAttribute(k, v) {
      attrMap.set(k, String(v));
    },
    getAttribute(k) {
      return attrMap.has(k) ? attrMap.get(k) : null;
    },
    scrollIntoView() {
      this.scrolledIntoViewCount += 1;
    },
  };
}

function createFakeElement(id = "") {
  const classes = new Set();
  const listeners = new Map();
  let html = "";
  let cachedButtons = [];
  return {
    id,
    value: "",
    selectionStart: 0,
    selectionEnd: 0,
    style: {},
    dataset: {},
    scrollHeight: 40,
    focused: false,
    get innerHTML() {
      return html;
    },
    set innerHTML(v) {
      html = String(v || "");
      cachedButtons = [];
      const re = /class="([^"]*)"[^>]*data-slash-idx="(\d+)"[^>]*aria-selected="(true|false)"/g;
      let m;
      while ((m = re.exec(html)) !== null) {
        const btn = createFakeButton({ "data-slash-idx": m[2], "aria-selected": m[3] });
        m[1].split(/\s+/).filter(Boolean).forEach((c) => btn.classList.add(c));
        cachedButtons.push(btn);
      }
    },
    classList: {
      add: (...cs) => cs.forEach((c) => classes.add(c)),
      remove: (...cs) => cs.forEach((c) => classes.delete(c)),
      contains: (c) => classes.has(c),
      toggle: (c, force) =>
        force === undefined
          ? (classes.has(c) ? classes.delete(c) : classes.add(c))
          : (force ? classes.add(c) : classes.delete(c)),
    },
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    dispatchEvent(evt) {
      const fns = listeners.get(evt?.type) || [];
      for (const fn of fns) {
        fn(evt);
        if (evt?._stoppedImmediate) break;
      }
    },
    focus() {
      this.focused = true;
    },
    setSelectionRange(start, end) {
      this.selectionStart = start;
      this.selectionEnd = end;
    },
    querySelectorAll(sel) {
      if (sel === ".slash-item") return cachedButtons;
      return [];
    },
  };
}

function createKeyEvent(overrides = {}) {
  const evt = {
    type: overrides.type || "keydown",
    key: overrides.key || "",
    keyCode: overrides.keyCode || 0,
    repeat: Boolean(overrides.repeat),
    ctrlKey: Boolean(overrides.ctrlKey),
    metaKey: Boolean(overrides.metaKey),
    altKey: Boolean(overrides.altKey),
    shiftKey: Boolean(overrides.shiftKey),
    isComposing: Boolean(overrides.isComposing),
    currentTarget: overrides.currentTarget || null,
    defaultPrevented: false,
    _stoppedImmediate: false,
    preventDefault() {
      this.defaultPrevented = true;
    },
    stopImmediatePropagation() {
      this._stoppedImmediate = true;
    },
  };
  return evt;
}

function loadSlashRuntime() {
  let fakeNow = 1000;
  let sendCount = 0;
  let alternateSendCount = 0;
  let canAlt = false;
  let expandedClosedCount = 0;
  let mentionHighlightMoves = [];
  let mentionConfirmCount = 0;
  let mentionCloseCount = 0;

  const elements = {
    "chat-input": createFakeElement("chat-input"),
    "composer-expand-textarea": createFakeElement("composer-expand-textarea"),
    "slash-picker": createFakeElement("slash-picker"),
    "slash-chip": createFakeElement("slash-chip"),
  };
  elements["slash-picker"].classList.add("hidden");
  elements["slash-chip"].classList.add("hidden");

  const phase3Mock = {
    isComposerExpanded: false,
    mentionOpen: false,
    mentionItems: [],
    _mentionLoading: false,
    _mentionSuppressNavKeyup: false,
    syncExpandInputButton() {},
    renderSuggestedResponses() {},
    closeExpandedComposer() {
      this.isComposerExpanded = false;
      expandedClosedCount += 1;
    },
    moveMentionHighlight(delta) {
      mentionHighlightMoves.push(delta);
    },
    confirmMentionHighlight() {
      mentionConfirmCount += 1;
      this.mentionOpen = false;
      return true;
    },
    closeMentionPicker() {
      mentionCloseCount += 1;
      this.mentionOpen = false;
    },
  };

  const sandbox = {
    console,
    Date,
    Math,
    JSON,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    RegExp,
    Promise,
    performance: { now: () => fakeNow },
    document: {
      getElementById: (id) => elements[id] || null,
      addEventListener() {},
    },
    window: {
      __mgySkillPillBound: true,
      Phase3: phase3Mock,
      canAlternateSendMessage: () => canAlt,
      sendMessageAlternate: () => {
        alternateSendCount += 1;
      },
      recordLocalSlashUsage() {},
    },
    activeCascadeId: "conv-1",
    activeDraftSession: null,
    currentTrajectories: {},
    GATEWAY_FEATURE: { SLASH: "slash" },
    isFeatureAvailable: () => true,
    escapeHtml: (s) =>
      String(s ?? "")
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;"),
    triggerHaptic() {},
    updateChatControls() {},
    sendMessage() {
      sendCount += 1;
    },
    fetch: async () => ({ ok: false }),
  };

  vm.createContext(sandbox);
  const slashSrc = fs.readFileSync(path.join(repoRoot, "web/js/slash.js"), "utf8");
  vm.runInContext(slashSrc, sandbox, { filename: "web/js/slash.js" });
  const slashState = vm.runInContext("slashState", sandbox);
  slashState.commands = [
    { name: "plan", title: "Plan", kind: "system", description: "Plan steps" },
    { name: "goal", title: "Goal", kind: "system", description: "Long goal" },
    { name: "compact", title: "Compact", kind: "system", description: "Compact context" },
  ];
  slashState.loaded = true;
  slashState.scopeKey = "c:conv-1";
  slashState.cacheByScope.set("c:conv-1", slashState.commands);
  sandbox.initSlashCommands();

  return {
    sandbox,
    slashState,
    elements,
    phase3Mock,
    setNow: (v) => { fakeNow = v; },
    setCanAlt: (v) => { canAlt = v; },
    getStats: () => ({
      sendCount,
      alternateSendCount,
      expandedClosedCount,
      mentionHighlightMoves,
      mentionConfirmCount,
      mentionCloseCount,
    }),
  };
}

test("MgyComposerShortcuts policy covers Ctrl/Cmd+Enter, Shift alternate, picker nav, and IME grace", () => {
  const { sandbox } = loadSlashRuntime();
  const S = sandbox.window.MgyComposerShortcuts;

  assert.equal(
    S.resolveComposerKey({ key: "Enter", ctrlKey: true, isExpanded: false, canAlternateSend: false }),
    "send_default"
  );
  assert.equal(
    S.resolveComposerKey({ key: "Enter", ctrlKey: true, isExpanded: false, canAlternateSend: true }),
    "send_default",
    "Ctrl+Enter sends default even while running (aligned with Android & expanded box)"
  );
  assert.equal(
    S.resolveComposerKey({ key: "Enter", ctrlKey: true, shiftKey: true, isExpanded: false, canAlternateSend: true }),
    "send_alternate"
  );
  assert.equal(
    S.resolveComposerKey({ key: "Enter", metaKey: true, shiftKey: true, isExpanded: true, canAlternateSend: false }),
    "send_default",
    "Shift variant falls back to default send when idle"
  );
  assert.equal(
    S.resolveComposerKey({ key: "Enter", ctrlKey: true, altKey: true, isExpanded: false }),
    null,
    "Alt+Ctrl+Enter is ignored"
  );
  assert.equal(
    S.resolveComposerKey({ key: "Enter", shiftKey: true, isExpanded: false }),
    null,
    "Shift+Enter in compact composer preserves newline"
  );
  assert.equal(
    S.resolveComposerKey({ key: "Enter", isExpanded: true }),
    null,
    "Bare Enter in expanded composer preserves newline when picker is closed"
  );
  assert.equal(
    S.resolveComposerKey({ key: "Tab", isPickerOpen: true, pickerItemCount: 3 }),
    "picker_confirm"
  );
  assert.equal(
    S.resolveComposerKey({ key: "Enter", isPickerOpen: true, pickerItemCount: 3, isExpanded: false }),
    "picker_confirm",
    "Enter confirms picker instead of sending message"
  );
  assert.equal(
    S.resolveComposerKey({ key: "Tab", isPickerOpen: true, pickerItemCount: 3, nowMs: 1050, lastCompositionEndMs: 1000 }),
    "consume_noop",
    "Tab within 80ms after compositionend is safely consumed"
  );
  assert.equal(
    S.resolveComposerKey({ key: "Enter", isComposing: true, isPickerOpen: false, isExpanded: false }),
    null,
    "Active IME composition is never intercepted"
  );
  assert.equal(
    S.resolveComposerKey({ key: "Enter", keyCode: 229, isPickerOpen: true, pickerItemCount: 3 }),
    null,
    "keyCode 229 is never intercepted"
  );
});

test("Slash picker highlights first item by default, Tab selects it without sending, and Arrow navigation survives keyup", () => {
  const { sandbox, slashState, elements, getStats } = loadSlashRuntime();
  const chatInput = elements["chat-input"];
  const picker = elements["slash-picker"];

  chatInput.value = "/";
  chatInput.setSelectionRange(1, 1);
  chatInput.dispatchEvent({ type: "input" });

  assert.equal(picker.classList.contains("hidden"), false, "picker opens on /");
  assert.equal(slashState.highlightedIndex, 0, "first slash command is highlighted by default");
  assert.equal(picker.querySelectorAll(".slash-item")[0].classList.contains("is-highlighted"), true);

  // ArrowDown moves highlight to index 1, and subsequent keyup does NOT reset it back to 0
  const downEvt = createKeyEvent({ key: "ArrowDown", currentTarget: chatInput });
  assert.equal(sandbox.window.MgyComposerShortcuts.handleComposerKeydown(downEvt, { inputEl: chatInput, isExpanded: false }), true);
  assert.equal(downEvt.defaultPrevented, true);
  assert.equal(slashState.highlightedIndex, 1);
  chatInput.dispatchEvent({ type: "keyup", key: "ArrowDown" });
  assert.equal(slashState.highlightedIndex, 1, "keyup ArrowDown must not clobber keyboard highlight");

  // ArrowUp wraps back to 0, then wraps to last (2)
  sandbox.window.MgyComposerShortcuts.handleComposerKeydown(createKeyEvent({ key: "ArrowUp", currentTarget: chatInput }), { inputEl: chatInput, isExpanded: false });
  assert.equal(slashState.highlightedIndex, 0);
  sandbox.window.MgyComposerShortcuts.handleComposerKeydown(createKeyEvent({ key: "ArrowUp", currentTarget: chatInput }), { inputEl: chatInput, isExpanded: false });
  assert.equal(slashState.highlightedIndex, 2);

  // Reset to first option by typing "/p" and confirm with Tab
  chatInput.value = "/p";
  chatInput.setSelectionRange(2, 2);
  chatInput.dispatchEvent({ type: "input" });
  assert.equal(slashState.highlightedIndex, 0);

  const tabEvt = createKeyEvent({ key: "Tab", currentTarget: chatInput });
  sandbox.window.MgyComposerShortcuts.handleComposerKeydown(tabEvt, { inputEl: chatInput, isExpanded: false });
  assert.equal(tabEvt.defaultPrevented, true);
  assert.equal(chatInput.value, "", "Tab strips /p trigger from composer");
  assert.deepEqual(Array.from(slashState.selected.map((c) => c.name)), ["plan"]);
  assert.equal(getStats().sendCount, 0, "Tab confirming slash command must not send message");
  assert.equal(picker.classList.contains("hidden"), true);
});

test("Expanded composer layered Escape dismisses slash picker first, then collapses expanded overlay", () => {
  const { sandbox, elements, phase3Mock, getStats } = loadSlashRuntime();
  const expInput = elements["composer-expand-textarea"];
  phase3Mock.isComposerExpanded = true;

  expInput.value = "/go";
  expInput.setSelectionRange(3, 3);
  expInput.dispatchEvent({ type: "input" });
  assert.equal(elements["slash-picker"].classList.contains("hidden"), false);

  // First Escape closes slash picker only
  const esc1 = createKeyEvent({ key: "Escape", currentTarget: expInput });
  sandbox.window.MgyComposerShortcuts.handleComposerKeydown(esc1, { inputEl: expInput, isExpanded: true });
  assert.equal(esc1.defaultPrevented, true);
  assert.equal(elements["slash-picker"].classList.contains("hidden"), true);
  assert.equal(getStats().expandedClosedCount, 0, "first Escape must not close expanded composer");

  // Second Escape collapses expanded composer
  const esc2 = createKeyEvent({ key: "Escape", currentTarget: expInput });
  sandbox.window.MgyComposerShortcuts.handleComposerKeydown(esc2, { inputEl: expInput, isExpanded: true });
  assert.equal(getStats().expandedClosedCount, 1, "second Escape collapses expanded composer");
});

test("Ctrl+Enter sends default and Ctrl+Shift+Enter sends alternate when busy", () => {
  const { sandbox, elements, setCanAlt, getStats } = loadSlashRuntime();
  const chatInput = elements["chat-input"];
  chatInput.value = "hello";
  chatInput.setSelectionRange(5, 5);

  setCanAlt(true);
  sandbox.window.MgyComposerShortcuts.handleComposerKeydown(
    createKeyEvent({ key: "Enter", ctrlKey: true, currentTarget: chatInput }),
    { inputEl: chatInput, isExpanded: false }
  );
  assert.equal(getStats().sendCount, 1);
  assert.equal(getStats().alternateSendCount, 0);

  sandbox.window.MgyComposerShortcuts.handleComposerKeydown(
    createKeyEvent({ key: "Enter", ctrlKey: true, shiftKey: true, currentTarget: chatInput }),
    { inputEl: chatInput, isExpanded: false }
  );
  assert.equal(getStats().sendCount, 1);
  assert.equal(getStats().alternateSendCount, 1);
});

test("Mention picker takes keyboard priority over slash picker when open", () => {
  const { sandbox, elements, phase3Mock, getStats } = loadSlashRuntime();
  const chatInput = elements["chat-input"];
  phase3Mock.mentionOpen = true;
  phase3Mock.mentionItems = [{ id: "file-1", label: "README.md" }, { id: "file-2", label: "go.mod" }];

  sandbox.window.MgyComposerShortcuts.handleComposerKeydown(
    createKeyEvent({ key: "ArrowDown", currentTarget: chatInput }),
    { inputEl: chatInput, isExpanded: false }
  );
  sandbox.window.MgyComposerShortcuts.handleComposerKeydown(
    createKeyEvent({ key: "Tab", currentTarget: chatInput }),
    { inputEl: chatInput, isExpanded: false }
  );

  assert.deepEqual(getStats().mentionHighlightMoves, [1]);
  assert.equal(getStats().mentionConfirmCount, 1);
  assert.equal(getStats().sendCount, 0);
});

test("Bundled Web assets wire MgyComposerShortcuts and Indigo highlight without magenta", () => {
  const initJs = readBundledAsset("js/init.js");
  const phase3Js = readBundledAsset("js/phase3.js");
  const styleCss = readBundledAsset("style.css");
  assert.match(initJs, /MgyComposerShortcuts\.handleComposerKeydown/);
  assert.match(phase3Js, /MgyComposerShortcuts\.handleComposerKeydown/);
  assert.match(styleCss, /\.slash-item\.is-highlighted/);
  assert.match(styleCss, /\.p3-mention-item\.is-highlighted/);
});
