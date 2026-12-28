import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";
import { readBundledAsset } from "./test_asset_loader.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const mediaSrc = readBundledAsset(path.join(__dirname, "js", "media.js"));
const chatSrc = readBundledAsset(path.join(__dirname, "js", "chat.js"));
const actionsSrc = readBundledAsset(path.join(__dirname, "js", "actions.js"));
const msgmenuSrc = fs.readFileSync(path.join(__dirname, "js", "msgmenu.js"), "utf8");
const styleCss = readBundledAsset(path.join(__dirname, "style.css"));
const indexHtml = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
const swJs = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");

function makeClassList(initial = []) {
  const set = new Set(initial);
  return {
    add(...cls) { cls.forEach((c) => set.add(c)); },
    remove(...cls) { cls.forEach((c) => set.delete(c)); },
    contains(c) { return set.has(c); },
    toggle(c, force) {
      if (force === undefined) {
        if (set.has(c)) { set.delete(c); return false; }
        set.add(c); return true;
      }
      if (force) { set.add(c); return true; }
      set.delete(c); return false;
    },
  };
}

function makeFakeElement(tag = "div", {
  id = "",
  classes = [],
  attrs = {},
  clientWidth = 400,
  scrollWidth = 400,
  scrollLeft = 0,
  textContent = "",
  dir = "",
} = {}) {
  const listeners = new Map();
  const attrMap = new Map(Object.entries(attrs).map(([k, v]) => [k, String(v)]));
  const children = [];
  const calls = { scrollBy: [], scrollTo: [], pointerCapture: [] };

  const el = {
    tagName: tag.toUpperCase(),
    nodeType: 1,
    id,
    dataset: {},
    style: {},
    classList: makeClassList(classes),
    children,
    parentElement: null,
    isConnected: true,
    clientWidth,
    scrollWidth,
    scrollLeft,
    textContent,
    _dir: dir,
    _calls: calls,
    appendChild(child) {
      child.parentElement = el;
      children.push(child);
      return child;
    },
    setAttribute(k, v) { attrMap.set(k, String(v)); },
    getAttribute(k) { return attrMap.has(k) ? attrMap.get(k) : null; },
    removeAttribute(k) { attrMap.delete(k); },
    hasAttribute(k) { return attrMap.has(k); },
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    removeEventListener(type, fn) {
      const list = listeners.get(type);
      if (!list) return;
      const idx = list.indexOf(fn);
      if (idx >= 0) list.splice(idx, 1);
    },
    dispatch(type, ev) {
      for (const fn of (listeners.get(type) || []).slice()) {
        fn(ev);
      }
    },
    scrollBy(opts) {
      calls.scrollBy.push(opts);
      const dx = Number(opts?.left) || 0;
      const max = Math.max(0, el.scrollWidth - el.clientWidth);
      if (el._dir === "rtl") {
        el.scrollLeft = Math.max(-max, Math.min(0, el.scrollLeft + dx));
      } else {
        el.scrollLeft = Math.max(0, Math.min(max, el.scrollLeft + dx));
      }
    },
    scrollTo(opts) {
      calls.scrollTo.push(opts);
      const target = Number(opts?.left) || 0;
      const max = Math.max(0, el.scrollWidth - el.clientWidth);
      if (el._dir === "rtl") {
        el.scrollLeft = Math.max(-max, Math.min(0, target));
      } else {
        el.scrollLeft = Math.max(0, Math.min(max, target));
      }
    },
    setPointerCapture(pid) { calls.pointerCapture.push({ op: "set", pid }); },
    releasePointerCapture(pid) { calls.pointerCapture.push({ op: "release", pid }); },
    hasPointerCapture() { return true; },
    matches(sel) {
      return matchesSimpleSelector(el, sel);
    },
    closest(sel) {
      let cur = el;
      while (cur) {
        if (matchesSimpleSelector(cur, sel)) return cur;
        cur = cur.parentElement;
      }
      return null;
    },
    querySelectorAll(sel) {
      const out = [];
      const walk = (node) => {
        for (const ch of node.children || []) {
          if (matchesSimpleSelector(ch, sel)) out.push(ch);
          walk(ch);
        }
      };
      walk(el);
      return out;
    },
    querySelector(sel) {
      return el.querySelectorAll(sel)[0] || null;
    },
  };
  return el;
}

function matchesSingleSelector(el, part) {
  const s = part.trim();
  if (!s) return false;
  if (s === "thead th") {
    return el.tagName === "TH" && el.parentElement?.parentElement?.tagName === "THEAD";
  }
  if (s === "a[href]") {
    return el.tagName === "A" && el.hasAttribute("href");
  }
  const attrMatch = s.match(/^([a-z0-9_.*#-]*)\[([^=\]]+)(?:=['"]?([^'"\]]+)['"]?)?\]$/i);
  if (attrMatch) {
    const [, base, attrName, attrVal] = attrMatch;
    if (base && !matchesSingleSelector(el, base)) return false;
    if (!el.hasAttribute(attrName)) return false;
    if (attrVal !== undefined) return el.getAttribute(attrName) === attrVal;
    return true;
  }
  if (s.startsWith(".")) {
    return el.classList.contains(s.slice(1));
  }
  return el.tagName.toLowerCase() === s.toLowerCase();
}

function matchesSimpleSelector(el, selectorList) {
  return String(selectorList || "")
    .split(",")
    .some((part) => matchesSingleSelector(el, part));
}

function makeEvent(props = {}) {
  const ev = {
    defaultPrevented: false,
    propagationStopped: false,
    preventDefault() { ev.defaultPrevented = true; },
    stopPropagation() { ev.propagationStopped = true; },
    ...props,
  };
  return ev;
}

function buildTableWrapper({
  clientWidth = 400,
  scrollWidth = 900,
  scrollLeft = 0,
  headers = ["字段", "类型", "默认值", "说明"],
  dir = "",
  withLink = false,
} = {}) {
  const wrapper = makeFakeElement("div", {
    classes: ["table-wrapper"],
    clientWidth,
    scrollWidth,
    scrollLeft,
    dir,
  });
  const table = makeFakeElement("table", { classes: ["ios-markdown-table"] });
  const thead = makeFakeElement("thead");
  const hrow = makeFakeElement("tr");
  for (const h of headers) {
    hrow.appendChild(makeFakeElement("th", { textContent: h }));
  }
  thead.appendChild(hrow);
  table.appendChild(thead);

  const tbody = makeFakeElement("tbody");
  const drow = makeFakeElement("tr");
  const cell = makeFakeElement("td", { textContent: "value" });
  if (withLink) {
    cell.appendChild(makeFakeElement("a", { attrs: { href: "https://example.com" }, textContent: "docs" }));
  }
  drow.appendChild(cell);
  tbody.appendChild(drow);
  table.appendChild(tbody);
  wrapper.appendChild(table);
  return { wrapper, table, cell, link: withLink ? cell.children[0] : null };
}

function createMediaEnv({
  reducedMotion = false,
  docDir = "ltr",
  selectionText = "",
  activeElement = null,
} = {}) {
  const docListeners = new Map();
  const winListeners = new Map();
  const observedTargets = [];
  const docRoot = makeFakeElement("div", { id: "doc-root" });

  class MockResizeObserver {
    constructor(cb) { this.cb = cb; }
    observe(target) { observedTargets.push(target); }
    disconnect() {}
  }

  const documentObj = {
    readyState: "complete",
    activeElement,
    documentElement: makeFakeElement("html", { attrs: { dir: docDir } }),
    querySelectorAll: (sel) => docRoot.querySelectorAll(sel),
    querySelector: (sel) => docRoot.querySelector(sel),
    addEventListener(type, fn, opts) {
      const key = `${type}:${opts === true || opts?.capture ? "cap" : "bub"}`;
      if (!docListeners.has(key)) docListeners.set(key, []);
      docListeners.get(key).push(fn);
    },
    removeEventListener() {},
  };

  let curSelectionText = selectionText;

  const ctx = {
    console,
    Math,
    Number,
    String,
    Boolean,
    Array,
    Map,
    Set,
    WeakMap,
    WeakSet,
    Date,
    RegExp,
    URL,
    URLSearchParams,
    JSON,
    Object,
    Promise,
    Error,
    parseInt,
    parseFloat,
    isNaN,
    isFinite,
    encodeURIComponent,
    decodeURIComponent,
    setTimeout: () => 1,
    clearTimeout: () => {},
    requestAnimationFrame: (fn) => { fn(); return 1; },
    cancelAnimationFrame: () => {},
    ResizeObserver: MockResizeObserver,
    location: { origin: "https://app.example.com", host: "app.example.com" },
    document: documentObj,
    window: null,
    _docRoot: docRoot,
    _observedTargets: observedTargets,
    _setSelection(txt) { curSelectionText = txt; },
    _setActiveElement(el) { documentObj.activeElement = el; },
    _dispatchDoc(type, ev, phase = "bub") {
      const key = `${type}:${phase}`;
      for (const fn of (docListeners.get(key) || []).slice()) fn(ev);
    },
  };

  ctx.window = ctx;
  ctx.matchMedia = (q) => ({ matches: q.includes("prefers-reduced-motion") ? reducedMotion : false });
  ctx.getComputedStyle = (el) => ({ direction: el?._dir || docDir });
  ctx.getSelection = () => ({
    isCollapsed: !curSelectionText,
    toString: () => curSelectionText,
  });
  ctx.addEventListener = (type, fn) => {
    if (!winListeners.has(type)) winListeners.set(type, []);
    winListeners.get(type).push(fn);
  };
  ctx.removeEventListener = () => {};

  vm.runInNewContext(mediaSrc, ctx, { filename: "web/js/media.js" });
  return ctx;
}

test("dynamic scrollability toggles tabindex=0, role=region, header-derived aria-label, and edge hints", () => {
  const env = createMediaEnv();
  const wide = buildTableWrapper({ clientWidth: 400, scrollWidth: 920 });
  const narrow = buildTableWrapper({ clientWidth: 400, scrollWidth: 400, headers: ["A", "B"] });
  const emptyHead = buildTableWrapper({ clientWidth: 400, scrollWidth: 800, headers: [] });
  env._docRoot.appendChild(wide.wrapper);
  env._docRoot.appendChild(narrow.wrapper);
  env._docRoot.appendChild(emptyHead.wrapper);

  const count = env.MgyTableScroll.sync(env._docRoot);
  assert.equal(count, 2);

  assert.equal(wide.wrapper.getAttribute("data-scrollable-x"), "1");
  assert.equal(wide.wrapper.getAttribute("tabindex"), "0");
  assert.equal(wide.wrapper.getAttribute("role"), "region");
  assert.notEqual(wide.wrapper.getAttribute("role"), "button");
  assert.equal(wide.wrapper.getAttribute("aria-label"), "字段 / 类型 / 默认值");
  assert.equal(wide.wrapper.getAttribute("data-can-scroll-start"), null);
  assert.equal(wide.wrapper.getAttribute("data-can-scroll-end"), "1");

  assert.equal(narrow.wrapper.getAttribute("data-scrollable-x"), null);
  assert.equal(narrow.wrapper.getAttribute("tabindex"), null);
  assert.equal(narrow.wrapper.getAttribute("role"), null);
  assert.equal(narrow.wrapper.getAttribute("aria-label"), null);

  assert.equal(emptyHead.wrapper.getAttribute("tabindex"), "0");
  assert.equal(emptyHead.wrapper.getAttribute("role"), null, "must not add unnamed region landmark");

  // Resize wide table until it fits: must clean up tabindex & region attributes
  wide.wrapper.clientWidth = 960;
  env.MgyTableScroll.syncOne(wide.wrapper);
  assert.equal(wide.wrapper.getAttribute("data-scrollable-x"), null);
  assert.equal(wide.wrapper.getAttribute("tabindex"), null);
  assert.equal(wide.wrapper.getAttribute("role"), null);
  assert.equal(wide.wrapper.getAttribute("aria-label"), null);
  assert.equal(wide.wrapper.getAttribute("data-can-scroll-end"), null);

  // Hidden container (clientWidth === 0) must not remain focusable
  emptyHead.wrapper.clientWidth = 0;
  env.MgyTableScroll.syncOne(emptyHead.wrapper);
  assert.equal(emptyHead.wrapper.getAttribute("tabindex"), null);
});

test("keyboard navigation handles ArrowLeft/Right, safe Shift+Arrow acceleration, Home/End (LTR & RTL), and respects conflicts", () => {
  const env = createMediaEnv({ reducedMotion: false });
  const { wrapper, link } = buildTableWrapper({ clientWidth: 400, scrollWidth: 1000, withLink: true });
  env._docRoot.appendChild(wrapper);
  env.MgyTableScroll.sync(env._docRoot);
  env._setActiveElement(wrapper);

  // ArrowRight steps by max(72, 18% of 400 = 72)
  const evRight = makeEvent({ key: "ArrowRight", target: wrapper });
  env._dispatchDoc("keydown", evRight);
  assert.equal(evRight.defaultPrevented, true);
  assert.equal(wrapper.scrollLeft, 72);
  assert.equal(wrapper._calls.scrollBy[0].behavior, "smooth");
  assert.equal(wrapper.getAttribute("data-can-scroll-start"), "1");
  assert.equal(wrapper.getAttribute("data-can-scroll-end"), "1");

  // Shift+ArrowRight accelerates by 75% of 400 = 300 when no selection and wrapper focused
  const evShiftRight = makeEvent({ key: "ArrowRight", shiftKey: true, target: wrapper });
  env._dispatchDoc("keydown", evShiftRight);
  assert.equal(evShiftRight.defaultPrevented, true);
  assert.equal(wrapper.scrollLeft, 372);

  // Shift+ArrowRight must NOT hijack when user has active text selection
  env._setSelection("selected cell text");
  const evShiftWithSel = makeEvent({ key: "ArrowRight", shiftKey: true, target: wrapper });
  env._dispatchDoc("keydown", evShiftWithSel);
  assert.equal(evShiftWithSel.defaultPrevented, false);
  assert.equal(wrapper.scrollLeft, 372);
  env._setSelection("");

  // Shift+ArrowRight must NOT hijack when focus is on inner link, while plain ArrowRight still scrolls
  env._setActiveElement(link);
  const evShiftOnLink = makeEvent({ key: "ArrowRight", shiftKey: true, target: link });
  env._dispatchDoc("keydown", evShiftOnLink);
  assert.equal(evShiftOnLink.defaultPrevented, false);

  const evPlainOnLink = makeEvent({ key: "ArrowLeft", target: link });
  env._dispatchDoc("keydown", evPlainOnLink);
  assert.equal(evPlainOnLink.defaultPrevented, true);
  assert.equal(wrapper.scrollLeft, 300);

  // Home / End in LTR
  env._setActiveElement(wrapper);
  const evEnd = makeEvent({ key: "End", target: wrapper });
  env._dispatchDoc("keydown", evEnd);
  assert.equal(evEnd.defaultPrevented, true);
  assert.equal(wrapper.scrollLeft, 600);
  assert.equal(wrapper.getAttribute("data-can-scroll-end"), null);
  assert.equal(wrapper.getAttribute("data-can-scroll-start"), "1");

  const evHome = makeEvent({ key: "Home", target: wrapper });
  env._dispatchDoc("keydown", evHome);
  assert.equal(evHome.defaultPrevented, true);
  assert.equal(wrapper.scrollLeft, 0);
  assert.equal(wrapper.getAttribute("data-can-scroll-start"), null);

  // Vertical keys, global shortcuts, IME, and editable controls are NEVER hijacked
  for (const ignored of [
    { key: "ArrowUp", target: wrapper },
    { key: "ArrowDown", target: wrapper },
    { key: "PageUp", target: wrapper },
    { key: "PageDown", target: wrapper },
    { key: " ", target: wrapper },
    { key: "Escape", target: wrapper },
    { key: "ArrowRight", ctrlKey: true, target: wrapper },
    { key: "ArrowRight", metaKey: true, target: wrapper },
    { key: "ArrowRight", altKey: true, target: wrapper },
    { key: "ArrowRight", isComposing: true, target: wrapper },
  ]) {
    const ev = makeEvent(ignored);
    env._dispatchDoc("keydown", ev);
    assert.equal(ev.defaultPrevented, false, `must not hijack key=${ignored.key}`);
  }

  const inputEl = makeFakeElement("textarea");
  env._setActiveElement(inputEl);
  const evInInput = makeEvent({ key: "ArrowRight", target: inputEl });
  env._dispatchDoc("keydown", evInInput);
  assert.equal(evInInput.defaultPrevented, false);

  // Reduced motion uses behavior: "auto" (direct scrollLeft update without smooth scrollBy)
  const rmEnv = createMediaEnv({ reducedMotion: true });
  const rmTbl = buildTableWrapper({ clientWidth: 400, scrollWidth: 900 });
  rmEnv._docRoot.appendChild(rmTbl.wrapper);
  rmEnv.MgyTableScroll.sync(rmEnv._docRoot);
  rmEnv._setActiveElement(rmTbl.wrapper);
  rmEnv._dispatchDoc("keydown", makeEvent({ key: "ArrowRight", target: rmTbl.wrapper }));
  assert.equal(rmTbl.wrapper.scrollLeft, 72);
  assert.equal(rmTbl.wrapper._calls.scrollBy.length, 0);

  // RTL Home/End uses 0 (logical start) and -maxScroll (logical end)
  const rtlEnv = createMediaEnv({ docDir: "rtl" });
  const rtlTbl = buildTableWrapper({ clientWidth: 400, scrollWidth: 1000, dir: "rtl" });
  rtlEnv._docRoot.appendChild(rtlTbl.wrapper);
  rtlEnv.MgyTableScroll.sync(rtlEnv._docRoot);
  rtlEnv._setActiveElement(rtlTbl.wrapper);
  rtlEnv._dispatchDoc("keydown", makeEvent({ key: "End", target: rtlTbl.wrapper }));
  assert.equal(rtlTbl.wrapper.scrollLeft, -600);
  assert.equal(rtlTbl.wrapper.getAttribute("data-can-scroll-start"), "1");
  assert.equal(rtlTbl.wrapper.getAttribute("data-can-scroll-end"), null);
  rtlEnv._dispatchDoc("keydown", makeEvent({ key: "Home", target: rtlTbl.wrapper }));
  assert.equal(rtlTbl.wrapper.scrollLeft, 0);
  assert.equal(rtlTbl.wrapper.getAttribute("data-can-scroll-start"), null);
  assert.equal(rtlTbl.wrapper.getAttribute("data-can-scroll-end"), "1");
});

test("Shift+Wheel scrolls horizontally without hijacking vertical scroll or zoom", () => {
  const env = createMediaEnv();
  const { wrapper } = buildTableWrapper({ clientWidth: 400, scrollWidth: 1000 });
  env._docRoot.appendChild(wrapper);
  env.MgyTableScroll.sync(env._docRoot);

  // Plain vertical wheel must NOT be hijacked
  const plainWheel = makeEvent({ deltaY: 120, deltaX: 0, deltaMode: 0, shiftKey: false });
  wrapper.dispatch("wheel", plainWheel);
  assert.equal(plainWheel.defaultPrevented, false);
  assert.equal(wrapper.scrollLeft, 0);

  // Ctrl+Wheel (zoom) must NOT be hijacked
  const zoomWheel = makeEvent({ deltaY: -100, shiftKey: true, ctrlKey: true });
  wrapper.dispatch("wheel", zoomWheel);
  assert.equal(zoomWheel.defaultPrevented, false);
  assert.equal(wrapper.scrollLeft, 0);

  // Windows/Linux Shift+Wheel (deltaY in line mode)
  const winShiftWheel = makeEvent({ deltaY: 5, deltaX: 0, deltaMode: 1, shiftKey: true });
  wrapper.dispatch("wheel", winShiftWheel);
  assert.equal(winShiftWheel.defaultPrevented, true);
  assert.equal(winShiftWheel.propagationStopped, true);
  assert.equal(wrapper.scrollLeft, 80);

  // macOS Shift+Wheel (axis swapped into deltaX)
  const macShiftWheel = makeEvent({ deltaX: 120, deltaY: 0, deltaMode: 0, shiftKey: true });
  wrapper.dispatch("wheel", macShiftWheel);
  assert.equal(macShiftWheel.defaultPrevented, true);
  assert.equal(macShiftWheel.propagationStopped, true);
  assert.equal(wrapper.scrollLeft, 200);
});

test("Alt+Left and Middle-button drag pan horizontally while preserving plain left-drag text selection and middle-click links", () => {
  const env = createMediaEnv();
  const { wrapper, cell, link } = buildTableWrapper({ clientWidth: 400, scrollWidth: 1000, withLink: true });
  env._docRoot.appendChild(wrapper);
  env.MgyTableScroll.sync(env._docRoot);

  // Plain left-button pointerdown on cell is NOT hijacked (native text selection preserved)
  const plainDown = makeEvent({ button: 0, altKey: false, pointerType: "mouse", clientX: 200, pointerId: 1, target: cell });
  env._dispatchDoc("pointerdown", plainDown, "cap");
  assert.equal(plainDown.defaultPrevented, false);
  assert.equal(wrapper.classList.contains("is-panning"), false);

  // Middle-click on <a href> is NOT hijacked (preserves open link in new tab)
  const midLinkDown = makeEvent({ button: 1, pointerType: "mouse", clientX: 200, pointerId: 2, target: link });
  env._dispatchDoc("pointerdown", midLinkDown, "cap");
  assert.equal(midLinkDown.defaultPrevented, false);
  const midLinkMouseDown = makeEvent({ button: 1, target: link });
  env._dispatchDoc("mousedown", midLinkMouseDown, "cap");
  assert.equal(midLinkMouseDown.defaultPrevented, false);

  // Middle-button mousedown on cell suppresses autoscroll
  const midCellMouseDown = makeEvent({ button: 1, target: cell });
  env._dispatchDoc("mousedown", midCellMouseDown, "cap");
  assert.equal(midCellMouseDown.defaultPrevented, true);

  // Alt+Left drag > 4px pans horizontally and swallows trailing click
  const altDown = makeEvent({ button: 0, altKey: true, pointerType: "mouse", clientX: 300, pointerId: 3, target: cell });
  env._dispatchDoc("pointerdown", altDown, "cap");
  assert.equal(altDown.defaultPrevented, true);

  env._dispatchDoc("pointermove", makeEvent({ clientX: 180, pointerId: 3 }));
  assert.equal(wrapper.classList.contains("is-panning"), true);
  assert.equal(wrapper.scrollLeft, 120);

  env._dispatchDoc("pointerup", makeEvent({ pointerId: 3 }));
  assert.equal(wrapper.classList.contains("is-panning"), false);
  assert.equal(env.MgyTableScroll.isRecentlyPanned(wrapper), true);

  const trailingClick = makeEvent({ target: cell });
  env._dispatchDoc("click", trailingClick, "cap");
  assert.equal(trailingClick.defaultPrevented, true);
  assert.equal(trailingClick.propagationStopped, true);
});

test("stream scroll positions survive streaming settle capture/restore", () => {
  const env = createMediaEnv();
  const t1 = buildTableWrapper({ clientWidth: 400, scrollWidth: 1000, scrollLeft: 240 });
  const t2 = buildTableWrapper({ clientWidth: 400, scrollWidth: 900, scrollLeft: 0 });
  const host = makeFakeElement("div");
  host.appendChild(t1.wrapper);
  host.appendChild(t2.wrapper);

  const snap = env.MgyTableScroll.captureScrollPositions(host);
  assert.deepEqual(
    Array.from(snap, (x) => ({ index: x.index, scrollLeft: x.scrollLeft })),
    [{ index: 0, scrollLeft: 240 }]
  );

  // Simulate DOM rebuild with fresh wrappers at scrollLeft=0
  const freshHost = makeFakeElement("div");
  const nt1 = buildTableWrapper({ clientWidth: 400, scrollWidth: 1000, scrollLeft: 0 });
  const nt2 = buildTableWrapper({ clientWidth: 400, scrollWidth: 900, scrollLeft: 0 });
  freshHost.appendChild(nt1.wrapper);
  freshHost.appendChild(nt2.wrapper);

  assert.equal(env.MgyTableScroll.restoreScrollPositions(freshHost, snap), true);
  assert.equal(nt1.wrapper.scrollLeft, 240);
  assert.equal(nt1.wrapper.getAttribute("data-can-scroll-start"), "1");
  assert.equal(nt2.wrapper.scrollLeft, 0);
});

test("msgmenu ignores overflowing tables while preserving tap-to-open on narrow tables", () => {
  const ignoreMatch = msgmenuSrc.match(/const MESSAGE_ACTION_IGNORE\s*=\s*"([^"]+)";/);
  assert.ok(ignoreMatch, "MESSAGE_ACTION_IGNORE must remain parseable by existing regression checks");
  assert.ok(
    ignoreMatch[1].includes(".table-wrapper[data-scrollable-x='1']"),
    "MESSAGE_ACTION_IGNORE must exclude overflowing .table-wrapper"
  );
  assert.ok(
    msgmenuSrc.includes("window.MgyTableScroll?.isRecentlyPanned?.(tableWrap)"),
    "msgmenu must suppress clicks immediately after table drag panning"
  );
  assert.ok(
    msgmenuSrc.includes("window.MgyTableScroll?.sync?.(bodyEl)"),
    "msgmenu renderAgentBodyMarkdown must sync tables after manual translation rerender"
  );
});

test("chat auto-follow wheel guard, hydration hooks, CSS scrollbar standard isolation, and SW/HTML cache parity", () => {
  // Auto-follow wheel listener must skip defaultPrevented, shiftKey, and horizontal-dominant table wheel
  assert.match(
    chatSrc,
    /streamEl\.addEventListener\("wheel",\s*\(e\)\s*=>\s*\{\s*if\s*\(e\.defaultPrevented\s*\|\|\s*e\.shiftKey\)\s*return;\s*if\s*\(Math\.abs\(e\.deltaX\s*\|\|\s*0\)\s*>\s*Math\.abs\(e\.deltaY\s*\|\|\s*0\)\s*&&\s*e\.target\?\.closest\?\.\("\.table-wrapper"\)\)\s*return;/
  );
  assert.ok(chatSrc.includes("window.MgyTableScroll?.sync?.(root)"));
  assert.ok(chatSrc.includes("window.MgyTableScroll?.captureScrollPositions"));
  assert.ok(chatSrc.includes("window.MgyTableScroll?.restoreScrollPositions"));
  assert.ok(actionsSrc.includes("window.MgyTableScroll?.sync?.(contentEl)"));

  // CSS standard scrollbar + @supports not (scrollbar-color: auto) fallback + RTL edge shadows + zero magenta
  assert.match(styleCss, /\.table-wrapper\s*\{[\s\S]*?overscroll-behavior-x:\s*contain;/);
  assert.match(styleCss, /@media\s*\(hover:\s*hover\)\s*and\s*\(pointer:\s*fine\)\s*\{\s*\.table-wrapper\s*\{[\s\S]*?scrollbar-width:\s*auto;\s*scrollbar-color:\s*var\(--table-scrollbar-thumb\)\s+var\(--table-scrollbar-track\);/);
  assert.match(styleCss, /@supports\s+not\s*\(scrollbar-color:\s*auto\)\s*\{\s*@media\s*\(hover:\s*hover\)\s*and\s*\(pointer:\s*fine\)\s*\{[\s\S]*?\.table-wrapper::-webkit-scrollbar\s*\{[\s\S]*?height:\s*10px;/);
  assert.match(styleCss, /html\[dir="rtl"\]\s+\.table-wrapper\[data-scrollable-x="1"\]::before/);
  assert.match(styleCss, /\.table-wrapper\.is-panning\s*\{[\s\S]*?cursor:\s*grabbing;/);

  // Verify no forbidden magenta hex codes introduced in table styles
  const tableCssChunk = styleCss.slice(styleCss.indexOf(".table-wrapper {"));
  assert.doesNotMatch(tableCssChunk, /#(?:bf5af2|9333ea|a855f7|c026d3|d946ef|ec4899|ff00ff)\b/i);

  // Verify index.html and sw.js cache-busting versions stay aligned
  for (const asset of ["/style.css", "/js/chat.js", "/js/actions.js", "/js/media.js", "/js/msgmenu.js"]) {
    const escaped = asset.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    const htmlMatch = indexHtml.match(new RegExp(`${escaped}\\?v=(\\d+)`));
    const swMatch = swJs.match(new RegExp(`${escaped}\\?v=(\\d+)`));
    assert.ok(htmlMatch && swMatch, `expected versioned ${asset} in index.html and sw.js`);
    assert.equal(htmlMatch[1], swMatch[1], `${asset} version mismatch between index.html and sw.js`);
  }
});
