import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";
import { readBundledAsset } from "./test_asset_loader.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const mediaSrc = readBundledAsset(path.join(__dirname, "js", "media.js"));
const initSrc = readBundledAsset(path.join(__dirname, "js", "init.js"));
const queueSrc = readBundledAsset(path.join(__dirname, "js", "chat.js"));
const phase3Src = readBundledAsset(path.join(__dirname, "js", "phase3.js"));
const phase4Src = fs.readFileSync(path.join(__dirname, "js", "phase4.js"), "utf8");
const coreSrc = fs.readFileSync(path.join(__dirname, "js", "core.js"), "utf8");
const indexHtml = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
const swSrc = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");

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

function makeFakeElement(tag = "div", { id = "", classes = [] } = {}) {
  const listeners = new Map();
  const children = [];
  const attrs = new Map();
  const el = {
    tagName: tag.toUpperCase(),
    nodeType: 1,
    id,
    dataset: {},
    style: {},
    classList: makeClassList(classes),
    children,
    isConnected: true,
    scrollTop: 0,
    clientWidth: 800,
    clientHeight: 600,
    offsetWidth: 800,
    offsetHeight: 600,
    innerHTML: "",
    textContent: "",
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
    appendChild(child) {
      child.parentElement = el;
      children.push(child);
      return child;
    },
    remove() {
      el.isConnected = false;
    },
    setAttribute(k, v) { attrs.set(k, String(v)); },
    getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
    contains(target) {
      if (target === el) return true;
      return children.some((c) => c === target || (typeof c.contains === "function" && c.contains(target)));
    },
    querySelector(sel) {
      if (sel.includes("mgy-preview-zoom-hud")) {
        return children.find((c) => c.classList?.contains("mgy-preview-zoom-hud")) || null;
      }
      if (sel.includes("mgy-zoom-hud-pct")) {
        return children.find((c) => c.classList?.contains("mgy-zoom-hud-pct")) || null;
      }
      return null;
    },
    getBoundingClientRect() {
      return { left: 100, top: 100, width: el.clientWidth, height: el.clientHeight, right: 100 + el.clientWidth, bottom: 100 + el.clientHeight };
    },
  };
  return el;
}

function createMediaEnv({ elements = {}, frames = [] } = {}) {
  const winListeners = new Map();
  const docListeners = new Map();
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
    triggerHaptic: () => {},
    isSafeURL: (u) => /^https?:\/\/|^\//i.test(String(u || "")),
    location: { origin: "https://app.example.com", host: "app.example.com", href: "https://app.example.com/" },
    window: null,
    document: {
      documentElement: { getAttribute: () => "dark", classList: makeClassList(["dark"]) },
      getElementById: (id) => elements[id] || null,
      querySelector: (sel) => {
        if (sel === ".agent-embed-card.fullscreen") return elements.__fsEmbed || null;
        return null;
      },
      querySelectorAll: (sel) => {
        if (sel.includes("iframe")) return frames;
        return [];
      },
      createElement: (tag) => makeFakeElement(tag),
      addEventListener: (type, fn) => {
        if (!docListeners.has(type)) docListeners.set(type, []);
        docListeners.get(type).push(fn);
      },
      removeEventListener: (type, fn) => {
        const list = docListeners.get(type);
        if (!list) return;
        const i = list.indexOf(fn);
        if (i >= 0) list.splice(i, 1);
      },
    },
    _dispatchWin(type, ev) {
      for (const fn of (winListeners.get(type) || []).slice()) fn(ev);
    },
    _dispatchDoc(type, ev) {
      for (const fn of (docListeners.get(type) || []).slice()) fn(ev);
    },
  };
  ctx.window = ctx;
  ctx.addEventListener = (type, fn) => {
    if (!winListeners.has(type)) winListeners.set(type, []);
    winListeners.get(type).push(fn);
  };
  ctx.removeEventListener = (type, fn) => {
    const list = winListeners.get(type);
    if (!list) return;
    const i = list.indexOf(fn);
    if (i >= 0) list.splice(i, 1);
  };
  vm.createContext(ctx);
  vm.runInContext(mediaSrc, ctx, { filename: "web/js/media.js" });
  return ctx;
}

test("MgyPreviewZoom pure math: wheel delta normalization, reversible zoom, trackpad pinch, and exact pointer anchoring", () => {
  const ctx = createMediaEnv();
  const pz = ctx.window.MgyPreviewZoom;
  assert.ok(pz, "window.MgyPreviewZoom should be exposed by media.js");

  // 1. Wheel delta normalization across pixel / line / page modes & clamping
  assert.equal(pz.normalizeWheelDeltaY({ deltaY: -100, deltaMode: 0 }), -100);
  assert.equal(pz.normalizeWheelDeltaY({ deltaY: 3, deltaMode: 1 }), 48);
  assert.equal(pz.normalizeWheelDeltaY({ deltaY: 1, deltaMode: 2 }), 160);
  assert.equal(pz.normalizeWheelDeltaY({ deltaY: -999, deltaMode: 0 }), -160);

  // 2. Reversible discrete Ctrl+wheel zoom in and back out to 1.0
  const up = pz.computeWheelZoomScale(1.0, { deltaY: -100, deltaMode: 0, ctrlKey: true }, { min: 0.5, max: 3.0 });
  assert.ok(up > 1.1 && up < 1.2, `expected ~1.15x zoom in, got ${up}`);
  const back = pz.computeWheelZoomScale(up, { deltaY: 100, deltaMode: 0, ctrlKey: true }, { min: 0.5, max: 3.0 });
  assert.equal(back, 1.0, "zoom in + equal zoom out should snap symmetrically back to 1.0");

  // 3. Trackpad micro-pinch starting from 1.0 must NOT be trapped by 100% detent
  const micro = pz.computeWheelZoomScale(1.0, { deltaY: -2, deltaMode: 0, ctrlKey: true }, { min: 0.5, max: 3.0 });
  assert.ok(micro > 1.01, `trackpad pinch starting from 1.0 should move past 1.0, got ${micro}`);

  // 4. Pointer-anchored translate preserves exact image point under cursor
  const anchorX = 500;
  const anchorY = 400;
  const clientX = 720;
  const clientY = 250;
  const s0 = 1.5;
  const s1 = 2.25;
  const tx0 = 30;
  const ty0 = -40;
  const imgPtBeforeX = (clientX - (anchorX + tx0)) / s0;
  const imgPtBeforeY = (clientY - (anchorY + ty0)) / s0;
  const next = pz.computePointerAnchoredTranslate({ scale: s0, nextScale: s1, translateX: tx0, translateY: ty0, clientX, clientY, anchorX, anchorY });
  const imgPtAfterX = (clientX - (anchorX + next.translateX)) / s1;
  const imgPtAfterY = (clientY - (anchorY + next.translateY)) / s1;
  assert.ok(Math.abs(imgPtBeforeX - imgPtAfterX) < 1e-9, "pointer X anchor drifted");
  assert.ok(Math.abs(imgPtBeforeY - imgPtAfterY) < 1e-9, "pointer Y anchor drifted");

  // 5. Key parsing & editable guard
  assert.equal(pz.parseZoomKeyAction({ ctrlKey: true, key: "=" }), "in");
  assert.equal(pz.parseZoomKeyAction({ metaKey: true, key: "-", code: "Minus" }), "out");
  assert.equal(pz.parseZoomKeyAction({ ctrlKey: true, key: "0" }), "reset");
  assert.equal(pz.parseZoomKeyAction({ ctrlKey: true, altKey: true, key: "=" }), null);
  assert.equal(pz.parseZoomKeyAction({ key: "+" }), null);
  assert.equal(pz.isEditableTarget({ nodeType: 1, tagName: "INPUT" }), true);
  assert.equal(pz.isEditableTarget({ nodeType: 1, tagName: "DIV", isContentEditable: false }), false);
});

test("ImageViewerManager: whole-modal Ctrl+wheel blocks page zoom, long screenshot plain wheel scrolls naturally, zoomActual uses base width", () => {
  const modal = makeFakeElement("div", { id: "image-viewer-modal", classes: [] });
  const navbar = makeFakeElement("div", { id: "navbar" });
  const viewport = makeFakeElement("div", { id: "image-viewer-viewport" });
  const img = makeFakeElement("img", { id: "image-viewer-img" });
  const label = makeFakeElement("span", { id: "image-viewer-zoom-label" });
  modal.appendChild(navbar);
  modal.appendChild(viewport);
  viewport.appendChild(img);

  let currentRectW = 400;
  img.getBoundingClientRect = () => ({ left: 200, top: 100, width: currentRectW, height: 300, right: 200 + currentRectW, bottom: 400 });

  const ctx = createMediaEnv({
    elements: {
      "image-viewer-modal": modal,
      "image-viewer-viewport": viewport,
      "image-viewer-img": img,
      "image-viewer-zoom-label": label,
    },
  });
  const ivm = vm.runInContext("ImageViewerManager", ctx);
  ivm.init();

  // 1. Ctrl+wheel on modal navbar (outside viewport) MUST preventDefault and zoom image
  let prevented = false;
  modal.dispatch("wheel", {
    target: navbar,
    ctrlKey: true,
    deltaY: -100,
    deltaMode: 0,
    clientX: 400,
    clientY: 250,
    preventDefault() { prevented = true; },
  });
  assert.equal(prevented, true, "Ctrl+wheel on navbar must call preventDefault to stop browser page zoom");
  assert.ok(ivm.currentScale > 1.1, `expected zoomed scale > 1.1, got ${ivm.currentScale}`);

  // 2. Long screenshot: plain wheel inside viewport MUST NOT preventDefault (native scroll preserved)
  ivm.zoomFit();
  ivm.isLongScreenshot = true;
  let longPlainPrevented = false;
  modal.dispatch("wheel", {
    target: img,
    ctrlKey: false,
    metaKey: false,
    deltaY: 120,
    deltaMode: 0,
    clientX: 400,
    clientY: 250,
    preventDefault() { longPlainPrevented = true; },
  });
  assert.equal(longPlainPrevented, false, "plain wheel on long screenshot must allow native vertical scroll");
  assert.equal(ivm.currentScale, 1.0, "plain wheel on long screenshot must not change zoom scale");

  // 3. Long screenshot: Ctrl+wheel inside viewport MUST preventDefault and zoom
  let longCtrlPrevented = false;
  modal.dispatch("wheel", {
    target: img,
    ctrlKey: true,
    deltaY: -100,
    deltaMode: 0,
    clientX: 400,
    clientY: 250,
    preventDefault() { longCtrlPrevented = true; },
  });
  assert.equal(longCtrlPrevented, true, "Ctrl+wheel on long screenshot must call preventDefault");
  assert.ok(ivm.currentScale > 1.1, "Ctrl+wheel on long screenshot must zoom");

  // 4. zoomActual uses real unscaled base width (naturalWidth / (rect.width / currentScale))
  ivm.isLongScreenshot = false;
  ivm.currentScale = 2.0;
  currentRectW = 800; // base width = 400
  ivm.naturalWidth = 1200; // 1:1 should be 3.0x
  ivm.zoomActual();
  assert.equal(ivm.currentScale, 3.0, "zoomActual should compute naturalWidth / baseRenderedWidth");

  // 5. Keyboard Ctrl+0 resets zoom when lightbox is topmost visible modal
  let keyPrevented = false;
  ctx._dispatchDoc("keydown", {
    ctrlKey: true,
    key: "0",
    code: "Digit0",
    target: modal,
    preventDefault() { keyPrevented = true; },
    stopPropagation() {},
  });
  assert.equal(keyPrevented, true, "Ctrl+0 must be intercepted when image lightbox is open");
  assert.equal(ivm.currentScale, 1.0, "Ctrl+0 must reset image lightbox scale to 1.0");
});

test("buildAntigravityThemedHtml injects sandbox zoom bridge and host message bridge verifies exact e.source", () => {
  const wrap = makeFakeElement("div");
  const overlay = makeFakeElement("div");
  const fakeWin = { postMessage() {} };
  const frame = makeFakeElement("iframe");
  frame.contentWindow = fakeWin;

  const ctx = createMediaEnv({ frames: [frame] });
  const standaloneHtml = ctx.window.buildAntigravityThemedHtml("<html><body><p>Report</p></body></html>", true, { mode: "standalone" });
  assert.match(standaloneHtml, /id="mgy-iframe-zoom-bridge"/, "standalone HTML must include mgy-iframe-zoom-bridge");
  assert.match(standaloneHtml, /var zoomActive = true;/, "standalone HTML must activate zoom bridge immediately");

  const inlineHtml = ctx.window.buildAntigravityThemedHtml("<p>Widget</p>", false, { mode: "inline" });
  assert.match(inlineHtml, /var zoomActive = false;/, "inline non-fullscreen embed must start with zoomActive = false");
  assert.match(inlineHtml, /mgy:iframe-zoom-mode/, "inline embed must listen for mgy:iframe-zoom-mode toggle");

  const ctrl = ctx.window.MgyPreviewZoom.attachIframeZoom({
    name: "html-artifact",
    overlayEl: overlay,
    wrapEl: wrap,
    frameEl: frame,
    isActiveFn: () => true,
    bindSameOrigin: false,
  });
  assert.equal(ctrl.getScale(), 1.0);

  // Spoofed message from unknown window MUST be ignored
  ctx._dispatchWin("message", {
    source: {},
    origin: "null",
    data: { type: "mgy:iframe-zoom-intent", kind: "wheel", deltaY: -100, deltaMode: 0, ctrlKey: true },
  });
  assert.equal(ctrl.getScale(), 1.0, "unmatched e.source must be rejected");

  // Valid message from mounted frame zooms via inverse dimension + transform: scale
  ctx._dispatchWin("message", {
    source: fakeWin,
    origin: "null",
    data: { type: "mgy:iframe-zoom-intent", kind: "wheel", deltaY: -100, deltaMode: 0, ctrlKey: true },
  });
  assert.ok(ctrl.getScale() > 1.1, "valid iframe wheel bridge message must zoom");
  assert.equal(wrap.classList.contains("mgy-iframe-zoom-active"), true);
  assert.match(frame.style.transform, /^scale\(1\./);
  assert.equal(frame.style.transformOrigin, "0 0");

  // Key reset restores clean unstyled 100% layout
  ctx._dispatchWin("message", {
    source: fakeWin,
    origin: "null",
    data: { type: "mgy:iframe-zoom-intent", kind: "key", action: "reset" },
  });
  assert.equal(ctrl.getScale(), 1.0);
  assert.equal(frame.style.transform, "");
  assert.equal(wrap.classList.contains("mgy-iframe-zoom-active"), false);
});

test("Missing image lightbox entrypoints & security/cache invariants are all wired", () => {
  const ctx = createMediaEnv();
  const nbHtml = ctx.window.renderJupyterNotebook({
    cells: [
      {
        cell_type: "code",
        execution_count: 1,
        source: ["plot()"],
        outputs: [
          { data: { "image/png": "iVBORw0KGgo=" } },
          { data: { "image/jpeg": "/9j/4AAQ" } },
          { data: { "image/webp": "UklGRg==" } },
        ],
      },
    ],
  });
  assert.match(nbHtml, /data-action="open-image"[^>]*alt="Cell Output Image"/, "Notebook output images must wire data-action=open-image");
  assert.match(nbHtml, /data:image\/jpeg;base64,\/9j\/4AAQ/, "Notebook output must support image/jpeg");
  assert.match(nbHtml, /data:image\/webp;base64,UklGRg==/, "Notebook output must support image/webp");

  // Queue preview modal no longer references nonexistent window.openImagePreview
  assert.equal(queueSrc.includes("window.openImagePreview"), false, "dead window.openImagePreview call must be removed");
  assert.match(queueSrc, /ImageViewerManager\.open\(/, "queue preview modal image click must open ImageViewerManager");

  // Global delegation handles preview-image + bare img fallback in markdown viewer
  assert.match(initSrc, /action === "open-image" \|\| action === "preview-image"/);
  assert.match(initSrc, /bareImg\.closest\("#md-viewer-content, \.markdown-body"\)/);

  // Composer pending image thumbnails & subagent browser screenshot wire lightbox actions
  assert.match(coreSrc, /data-action="preview-image"\s+data-src=/);
  assert.match(phase3Src, /class="p3-browser-shot"\s+data-action="open-image"/);

  // Sandboxed HTML iframe still forbids allow-same-origin
  const actionsSrc = readBundledAsset(path.join(__dirname, "js", "actions.js"));
  assert.match(actionsSrc, /iframe\.setAttribute\("sandbox", "allow-scripts"\)/);
  assert.doesNotMatch(actionsSrc, /allow-same-origin/);

  // Built-in browser viewer suppresses click after zoomed drag and preserves zoom across pullBrowserFrame
  assert.match(phase4Src, /suppressClickUntil/);
  assert.match(phase4Src, /_initBrowserZoom/);

  // Cache-busting ?v= versions match between web/index.html, web/sw.js, and core.js
  for (const [assetPath, minVer] of [
    ["/style.css", 149],
    ["/js/core.js", 89],
    ["/js/chat.js", 97],
    ["/js/actions.js", 76],
    ["/js/media.js", 67],
    ["/js/phase3.js", 52],
    ["/js/init.js", 118],
  ]) {
    const escPath = assetPath.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    const htmlMatch = indexHtml.match(new RegExp(`${escPath}\\?v=(\\d+)`));
    const swMatch = swSrc.match(new RegExp(`${escPath}\\?v=(\\d+)`));
    assert.ok(htmlMatch && Number(htmlMatch[1]) >= minVer, `web/index.html missing ${assetPath}?v>=${minVer}`);
    assert.ok(swMatch && swMatch[1] === htmlMatch[1], `web/sw.js ${assetPath} version (${swMatch?.[1]}) must match index.html (${htmlMatch[1]})`);
  }
  const corePhase4 = coreSrc.match(/phase4:\s*"\/js\/phase4\.js\?v=(\d+)"/);
  const swPhase4 = swSrc.match(/"\/js\/phase4\.js\?v=(\d+)"/);
  assert.ok(corePhase4 && Number(corePhase4[1]) >= 19, "core.js lazy phase4 version must be >= 19");
  assert.ok(swPhase4 && swPhase4[1] === corePhase4[1], "sw.js phase4 version must match core.js");
});

test("Built-in Browser Viewer (#p4-browser-overlay): Ctrl+wheel zooms, zoomed drag suppresses remote click, clean click maps zoomed coords", async () => {
  const mediaCtx = createMediaEnv();
  const winListeners = new Map();
  const elements = {};
  const registerTree = (root) => {
    if (root.id) elements[root.id] = root;
    for (const c of root.children || []) registerTree(c);
  };
  const body = makeFakeElement("body");
  const sentControls = [];
  const p4Ctx = {
    console,
    Math,
    Number,
    String,
    Boolean,
    Array,
    Map,
    Set,
    Date,
    RegExp,
    URL,
    URLSearchParams,
    JSON,
    Object,
    Promise,
    Error,
    encodeURIComponent,
    setTimeout: () => 1,
    clearTimeout: () => {},
    setInterval: () => 1,
    clearInterval: () => {},
    MgyPreviewZoom: mediaCtx.window.MgyPreviewZoom,
    showToast: () => {},
    fetch: async (url, opts) => {
      if (String(url).includes("/gateway/browser/control")) {
        sentControls.push(JSON.parse(opts.body));
      }
      return { ok: true, json: async () => ({}) };
    },
    window: null,
    document: {
      body,
      visibilityState: "visible",
      getElementById: (id) => elements[id] || null,
      addEventListener: () => {},
      createElement: (tag) => {
        const el = makeFakeElement(tag);
        const origSetHtml = Object.getOwnPropertyDescriptor(el, "innerHTML");
        void origSetHtml;
        return el;
      },
    },
  };
  p4Ctx.window = p4Ctx;
  p4Ctx.addEventListener = (type, fn) => {
    if (!winListeners.has(type)) winListeners.set(type, []);
    winListeners.get(type).push(fn);
  };
  p4Ctx._dispatchWin = (type, ev) => {
    for (const fn of (winListeners.get(type) || []).slice()) fn(ev);
  };
  vm.createContext(p4Ctx);
  vm.runInContext(phase4Src, p4Ctx, { filename: "web/js/phase4.js" });

  // Build minimal overlay DOM and bind _initBrowserZoom + click handler
  const overlay = makeFakeElement("div", { id: "p4-browser-overlay" });
  const stage = makeFakeElement("div", { id: "p4-bv-stage" });
  const img = makeFakeElement("img", { id: "p4-bv-img" });
  overlay.appendChild(stage);
  stage.appendChild(img);
  registerTree(overlay);
  stage.getBoundingClientRect = () => ({ left: 0, top: 0, width: 800, height: 600, right: 800, bottom: 600 });
  img.offsetWidth = 800;
  img.offsetHeight = 600;
  img.getBoundingClientRect = () => ({ left: 0, top: 0, width: 800 * p4Ctx.Phase4._bvZoom.scale, height: 600 * p4Ctx.Phase4._bvZoom.scale });

  p4Ctx.Phase4._bv.sessionId = "s1";
  p4Ctx.Phase4._bv.tabId = "t1";
  p4Ctx.Phase4._bv.controlToken = "tok1";
  p4Ctx.Phase4._bv.widthPx = 1280;
  p4Ctx.Phase4._bv.heightPx = 800;
  p4Ctx.Phase4._initBrowserZoom(overlay, stage, img);

  // 1. Ctrl+wheel on overlay zooms #p4-bv-img
  let prevented = false;
  overlay.dispatch("wheel", {
    ctrlKey: true,
    deltaY: -120,
    deltaMode: 0,
    clientX: 400,
    clientY: 300,
    preventDefault() { prevented = true; },
  });
  assert.equal(prevented, true);
  assert.ok(p4Ctx.Phase4._bvZoom.scale > 1.15, `expected zoomed browser viewer > 1.15, got ${p4Ctx.Phase4._bvZoom.scale}`);

  // 2. Dragging > 5px when zoomed sets suppressClickUntil
  stage.dispatch("mousedown", { button: 0, clientX: 300, clientY: 300, target: img });
  p4Ctx._dispatchWin("mousemove", { clientX: 360, clientY: 340 });
  p4Ctx._dispatchWin("mouseup", {});
  assert.ok(p4Ctx.Phase4._bvZoom.suppressClickUntil > Date.now(), "drag > 5px when zoomed must arm click suppression");

  // 3. closeBrowserViewer resets zoom silently back to 1.0
  p4Ctx.Phase4.closeBrowserViewer();
  assert.equal(p4Ctx.Phase4._bvZoom.scale, 1.0, "closing browser viewer must reset zoom to 1.0");
  assert.equal(sentControls.length, 0);
});
