import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { webcrypto } from "node:crypto";
import { fileURLToPath } from "node:url";
import { readBundledAsset } from "./test_asset_loader.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const readWeb = (...parts) => readBundledAsset(path.join(__dirname, ...parts));

function makeMockClassList(initial = []) {
  const set = new Set(initial);
  return {
    add: (...cls) => cls.forEach((c) => set.add(c)),
    remove: (...cls) => cls.forEach((c) => set.delete(c)),
    contains: (c) => set.has(c),
    toggle: (c, force) => {
      if (force === undefined) {
        if (set.has(c)) { set.delete(c); return false; }
        set.add(c);
        return true;
      }
      if (force) set.add(c);
      else set.delete(c);
      return Boolean(force);
    },
  };
}

function makeMediaContext(extra = {}) {
  const elements = extra.elements || new Map();
  const winListeners = new Map();
  const rafQueue = [];
  let rafId = 0;
  const ctx = {
    window: {
      location: { origin: "https://app.example.com", host: "app.example.com", href: "https://app.example.com/" },
      matchMedia: () => ({ matches: false }),
      innerWidth: 1200,
      addEventListener: (ev, fn) => {
        if (!winListeners.has(ev)) winListeners.set(ev, []);
        winListeners.get(ev).push(fn);
      },
      open: () => {},
    },
    location: { origin: "https://app.example.com", host: "app.example.com", href: "https://app.example.com/" },
    document: {
      addEventListener() {},
      querySelectorAll: () => [],
      getElementById: (id) => elements.get(id) || null,
      createElement: (tag) => ({
        tagName: String(tag).toUpperCase(),
        style: {},
        click() {},
        remove() {},
        setAttribute() {},
      }),
      body: { appendChild() {} },
    },
    localStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    fetch: () => Promise.resolve({ ok: false, status: 404, json: async () => ({}) }),
    triggerHaptic: () => {},
    requestAnimationFrame: (cb) => {
      const id = ++rafId;
      rafQueue.push({ id, cb, cancelled: false });
      return id;
    },
    cancelAnimationFrame: (id) => {
      const item = rafQueue.find((r) => r.id === id);
      if (item) item.cancelled = true;
    },
    Image: extra.Image || class MockImage {
      constructor() { this.naturalWidth = 100; this.naturalHeight = 100; }
      set src(v) { this._src = v; }
      get src() { return this._src || ""; }
    },
    DOMParser: extra.DOMParser,
    URL,
    URLSearchParams,
    Map,
    Set,
    WeakMap,
    WeakSet,
    RegExp,
    Array,
    Object,
    String,
    Number,
    Boolean,
    JSON,
    Math,
    Date,
    Promise,
    Error,
    console,
    setTimeout: () => 0,
    clearTimeout() {},
    decodeURIComponent,
    encodeURIComponent,
  };
  ctx.window.document = ctx.document;
  ctx.globalThis = ctx;
  vm.createContext(ctx);
  vm.runInContext(readWeb("js", "media.js"), ctx, { filename: "web/js/media.js" });
  return { ctx, winListeners, rafQueue };
}

test("SEC-01: resolveMediaRawUrl, buildImageThumbnailCard, and ImageViewerManager.open block SVG data URIs and unsafe schemes while preserving valid raster/blob/local media", () => {
  const loadedImageSrcs = [];
  const modal = {
    dataset: {},
    classList: makeMockClassList(["hidden"]),
  };
  const viewportListeners = new Map();
  const viewport = {
    style: {},
    scrollTop: 0,
    addEventListener: (ev, fn) => {
      if (!viewportListeners.has(ev)) viewportListeners.set(ev, []);
      viewportListeners.get(ev).push(fn);
    },
  };
  const imgTransforms = [];
  const imgEl = {
    style: {
      set transform(v) { imgTransforms.push(v); this._t = v; },
      get transform() { return this._t || ""; },
    },
    classList: makeMockClassList(),
    src: "",
    addEventListener() {},
  };
  const elements = new Map([
    ["image-viewer-modal", modal],
    ["image-viewer-viewport", viewport],
    ["image-viewer-img", imgEl],
    ["image-viewer-filename", { textContent: "" }],
    ["image-viewer-meta", { textContent: "" }],
    ["image-viewer-loading", { classList: makeMockClassList(["hidden"]) }],
    ["image-viewer-zoom-label", { textContent: "" }],
  ]);

  const { ctx, winListeners, rafQueue } = makeMediaContext({
    elements,
    Image: class TrackingImage {
      set src(v) {
        this._src = v;
        loadedImageSrcs.push(v);
      }
      get src() { return this._src || ""; }
    },
  });

  // 1. resolveMediaRawUrl blocks unsafe schemes & SVG data URLs
  for (const bad of [
    "data:image/svg+xml;base64,PHN2ZyBvbmxvYWQ9YWxlcnQoMSkvPg==",
    "data:image/svg+xml,<svg onload=alert(1)>",
    "DATA:image/svg+xml,<svg/>",
    "data:text/html,<script>alert(1)</script>",
    "javascript:alert(1)",
    "JAVASCRIPT:alert(1)",
    "vbscript:msgbox(1)",
    "blob:javascript:alert(1)",
    "blob:data:text/html,<script>1</script>",
    "https://example.com/a\nb.png",
  ]) {
    assert.equal(ctx.resolveMediaRawUrl(bad), "", `resolveMediaRawUrl must reject ${bad}`);
  }

  // 2. Legitimate raster data URLs, valid browser blob URLs, https URLs, and local .svg paths still work
  const validPng = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB";
  const validBlob = "blob:https://app.example.com/11111111-2222-3333-4444-555555555555";
  assert.equal(ctx.resolveMediaRawUrl(validPng), validPng);
  assert.equal(ctx.resolveMediaRawUrl(validBlob), validBlob);
  assert.equal(ctx.resolveMediaRawUrl("https://cdn.example.com/a.png"), "https://cdn.example.com/a.png");
  assert.equal(
    ctx.resolveMediaRawUrl("/Users/alice/arch.svg", "cid-42"),
    "/api/v1/files/raw?uri=%2FUsers%2Falice%2Farch.svg&cascade_id=cid-42"
  );

  // 3. isImageResource rejects SVG data URI while preserving raster data URI & local .svg file
  assert.equal(ctx.isImageResource("data:image/svg+xml,<svg/>"), false);
  assert.equal(ctx.isImageResource(validPng), true);
  assert.equal(ctx.isImageResource("/Users/alice/arch.svg"), true);

  // 4. buildImageThumbnailCard & renderMarkdown refuse to emit unsafe cards
  const badCard = ctx.buildImageThumbnailCard("data:image/svg+xml,<svg onload=alert(1)>", null, "<img onerror=1>");
  assert.equal(badCard.includes("image-thumb-card"), false);
  assert.equal(badCard.includes("<img"), false);
  assert.equal(badCard, "&lt;img onerror=1&gt;");

  const mdUnsafe = ctx.renderMarkdown("![diagram](data:image/svg+xml;base64,PHN2Zy8+)");
  assert.equal(mdUnsafe.includes("data:image/svg+xml"), false);
  assert.equal(mdUnsafe.includes("<img"), false);

  const mdValid = ctx.renderMarkdown(`![ok](${validPng})`);
  assert.ok(mdValid.includes("image-thumb-card"));
  assert.ok(mdValid.includes(validPng));

  // 5. ImageViewerManager.open rejects unsafe URLs before assigning img/tempImg src
  const ivm = vm.runInContext("ImageViewerManager", ctx);
  for (const bad of [
    "javascript:alert(1)",
    "data:image/svg+xml,<svg onload=alert(1)>",
    "data:text/html,<script>1</script>",
    "blob:javascript:alert(1)",
  ]) {
    ivm.open(bad, "evil");
  }
  assert.equal(loadedImageSrcs.length, 0, "unsafe URLs must never trigger Image load");
  assert.equal(ivm.currentUrl, "");
  assert.equal(modal.classList.contains("hidden"), true);

  // 6. Valid raster data URL opens normally and mousemove pan rAF-coalesces transform writes
  ivm.open(validPng, "ok.png");
  assert.equal(loadedImageSrcs.length, 1);
  assert.equal(ivm.currentUrl, validPng);
  assert.equal(modal.classList.contains("hidden"), false);

  ivm.currentScale = 2.0;
  ivm.isDragging = true;
  ivm.dragStartX = 0;
  ivm.dragStartY = 0;
  imgTransforms.length = 0;
  const moveHandlers = winListeners.get("mousemove") || [];
  assert.ok(moveHandlers.length > 0);
  moveHandlers[0]({ clientX: 10, clientY: 20 });
  moveHandlers[0]({ clientX: 30, clientY: 40 });
  moveHandlers[0]({ clientX: 50, clientY: 60 });
  assert.equal(imgTransforms.length, 0, "drag mousemove must coalesce via requestAnimationFrame");
  assert.equal(rafQueue.filter((r) => !r.cancelled).length, 1, "multiple drag events must schedule only one rAF");
  rafQueue[0].cb();
  assert.equal(imgTransforms.length, 1);
  assert.equal(imgTransforms[0], "translate(50px, 60px) scale(2)");

  // Close cancels pending rAF
  moveHandlers[0]({ clientX: 80, clientY: 90 });
  const pendingBeforeClose = rafQueue.filter((r) => !r.cancelled).length;
  assert.equal(pendingBeforeClose, 2); // first already ran, second pending
  ivm.close();
  assert.equal(rafQueue[1].cancelled, true, "close() must cancel pending transform rAF");
});

test("SEC-02: renderInlineMarkdown strips PUA sentinels and blocks literal ___HTML_*___ injection while preserving legitimate HTML/KaTeX/<details>", () => {
  const { ctx } = makeMediaContext();

  const literalInject = ctx.renderInlineMarkdown("plain ___HTML_U_OPEN___spoof___HTML_U_CLOSE___ ___HTML_BR___ ___HTML_SUP_OPEN___x");
  assert.equal(literalInject.includes("<u>"), false, "literal ___HTML_U_OPEN___ must not become raw <u> tag");
  assert.equal(literalInject.includes("<br/>"), false, "literal ___HTML_BR___ must not become raw <br/> tag");
  assert.equal(literalInject.includes("<sup>"), false, "literal ___HTML_SUP_OPEN___ must not become raw <sup> tag");
  assert.ok(literalInject.includes("___HTML_U_OPEN___"));

  const puaInject = ctx.renderInlineMarkdown("raw \uE016\uE017u\uE018\uE019s\uE01A\uE01Bb\uE01C");
  assert.equal(puaInject.includes("<br/>"), false);
  assert.equal(puaInject.includes("<u>"), false);
  assert.equal(puaInject.includes("<sup>"), false);
  assert.equal(puaInject.includes("<sub>"), false);

  const legit = ctx.renderInlineMarkdown("<u>under</u> <sup>2</sup> <sub>0</sub><br/>line2 $x^2$");
  assert.ok(legit.includes("<u>under</u>"));
  assert.ok(legit.includes("<sup>2</sup>"));
  assert.ok(legit.includes("<sub>0</sub>"));
  assert.ok(legit.includes("<br/>line2"));
  assert.ok(legit.includes("math-inline"));

  const detailsMd = ctx.renderMarkdown("<details>\n<summary>Info</summary>\n\nHello **world**\n</details>");
  assert.ok(detailsMd.includes('class="md-details"'));
  assert.ok(detailsMd.includes("<strong>world</strong>"));
});

test("SEC-03: sanitizeSVG preserves attribute/functional commas in CSS selectors, strips ping, and blocks CSS-escaped url() in arbitrary attributes", () => {
  function makeNode(tagName, attrs = {}, textContent = "") {
    const attrMap = new Map(Object.entries(attrs));
    const node = {
      tagName,
      textContent,
      parentNode: {},
      children: [],
      get attributes() {
        return Array.from(attrMap.entries()).map(([name, value]) => ({ name, value }));
      },
      getAttribute(name) { return attrMap.has(name) ? attrMap.get(name) : null; },
      setAttribute(name, value) { attrMap.set(name, String(value)); },
      removeAttribute(name) { attrMap.delete(name); },
      remove() { this.parentNode = null; },
      querySelectorAll() {
        const out = [];
        const walk = (n) => {
          for (const ch of n.children) {
            out.push(ch);
            walk(ch);
          }
        };
        walk(this);
        return out;
      },
      get outerHTML() {
        const a = Array.from(attrMap.entries()).map(([k, v]) => ` ${k}="${v}"`).join("");
        const inner = this.children.filter((c) => c.parentNode).map((c) => c.outerHTML).join("") || this.textContent;
        return `<${this.tagName}${a}>${inner}</${this.tagName}>`;
      },
    };
    return node;
  }

  let nextTree = null;
  const { ctx } = makeMediaContext({
    DOMParser: class MockDOMParser {
      parseFromString() {
        return { querySelector: () => nextTree };
      }
    },
  });

  const svg = makeNode("svg", { id: "mermaid-99" });
  const styleEl = makeNode(
    "style",
    {},
    '[data-label="a,b"], :is(.node, .edge) { fill: #fff; } body { display: none; }'
  );
  const linkEl = makeNode("a", { href: "https://example.com/doc", ping: "https://evil.example/beacon" });
  const customEscEl = makeNode("g", { "data-bg": "\\75 rl(https://evil.example/leak.png)" });
  const goodRect = makeNode("rect", { fill: "url(#local-grad)" });
  svg.children = [styleEl, linkEl, customEscEl, goodRect];
  nextTree = svg;

  const out = ctx.sanitizeSVG("<svg/>");
  assert.equal(svg.getAttribute("id"), "mermaid-99", "legitimate mermaid-* scope ID must be preserved");
  assert.ok(
    styleEl.textContent.includes('#mermaid-99 [data-label="a,b"], #mermaid-99 :is(.node, .edge)'),
    `commas inside quotes and :is() must stay intact; got: ${styleEl.textContent}`
  );
  assert.ok(styleEl.textContent.includes("#mermaid-99 body"));
  assert.equal(linkEl.getAttribute("ping"), null, "ping attribute must be stripped from SVG <a>");
  assert.equal(linkEl.getAttribute("rel"), "noopener noreferrer");
  assert.equal(linkEl.getAttribute("target"), "_blank");
  assert.equal(String(customEscEl.getAttribute("data-bg") || "").includes("evil.example"), false, "CSS-escaped url() in arbitrary attr must be neutralized");
  assert.equal(goodRect.getAttribute("fill"), "url(#local-grad)");
  assert.ok(out.includes("mermaid-99"));
});

test("SEC-04: parseStepArgsWeb, drafts_sync.js, and nav launchpad guard against prototype pollution", () => {
  // 1. parseStepArgsWeb in chat.js (extracted function test)
  const chatStepSrc = fs.readFileSync(path.join(__dirname, "js", "chat", "03-timestamps-and-tool-steps.js"), "utf8");
  const startIdx = chatStepSrc.indexOf("function parseStepArgsWeb(s) {");
  const endIdx = chatStepSrc.indexOf("function argStrWeb(", startIdx);
  assert.ok(startIdx >= 0 && endIdx > startIdx);
  const fnCtx = { Object, Array, JSON };
  vm.createContext(fnCtx);
  vm.runInContext(chatStepSrc.slice(startIdx, endIdx), fnCtx);

  const parsed = fnCtx.parseStepArgsWeb({
    generic: { args: JSON.parse('{"__proto__":{"polluted":"yes"},"constructor":"bad","path":"/tmp/a.txt"}') },
    metadata: { toolCall: { argumentsJson: '{"__proto__":{"polluted2":"yes"},"prototype":"bad","toString":"custom-str","limit":5}' } },
  });
  assert.equal(Object.getPrototypeOf(parsed), null);
  assert.equal(({}).polluted, undefined);
  assert.equal(({}).polluted2, undefined);
  assert.equal("__proto__" in parsed, false);
  assert.equal("constructor" in parsed, false);
  assert.equal("prototype" in parsed, false);
  assert.equal(parsed.path, "/tmp/a.txt");
  assert.equal(parsed.toString, "custom-str", "null-prototype map must allow legitimate own key 'toString'");
  assert.equal(parsed.limit, 5);

  // 2. drafts_sync.js ignores __proto__/constructor/prototype in legacyMirror
  const draftsSrc = fs.readFileSync(path.join(__dirname, "js", "shared", "drafts_sync.js"), "utf8");
  const storeMap = new Map([
    ["mgy_roaming_drafts_v1", JSON.stringify({
      globalRev: 2,
      drafts: {
        "conv:__proto__": { rev: 1, text: "proto-payload", dirty: true },
        "conv:constructor": { rev: 1, text: "ctor-payload", dirty: true },
        "conv:safe-cid-1": { rev: 1, text: "hello draft", dirty: true },
      },
    })],
  ]);
  const dCtx = {
    window: { addEventListener() {}, location: { origin: "https://app.example.com" } },
    document: { addEventListener() {}, visibilityState: "visible" },
    navigator: { sendBeacon: () => true },
    localStorage: {
      getItem: (k) => (storeMap.has(k) ? storeMap.get(k) : null),
      setItem: (k, v) => storeMap.set(k, String(v)),
      removeItem: (k) => storeMap.delete(k),
    },
    crypto: webcrypto,
    fetch: () => Promise.resolve({ ok: true, status: 200, json: async () => ({ globalRev: 2, drafts: [] }) }),
    URL,
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    JSON,
    Math,
    Date,
    Promise,
    Uint8Array,
    Uint32Array,
    TextEncoder,
    console,
    setTimeout: () => 0,
    clearTimeout() {},
  };
  dCtx.globalThis = dCtx;
  vm.createContext(dCtx);
  vm.runInContext(draftsSrc, dCtx, { filename: "web/js/shared/drafts_sync.js" });
  dCtx.window.MgyDraftsSync.updateText("conv:safe-cid-1", "hello draft updated");
  dCtx.window.MgyDraftsSync.flushScope("conv:safe-cid-1");
  const legacySaved = JSON.parse(storeMap.get("agy_session_drafts") || "{}");
  assert.equal(legacySaved["safe-cid-1"], "hello draft updated");
  assert.equal(Object.prototype.hasOwnProperty.call(legacySaved, "__proto__"), false);
  assert.equal(Object.prototype.hasOwnProperty.call(legacySaved, "constructor"), false);
  assert.equal(({}).polluted, undefined);
});

test("SEC-05: share_card.js escapes modalTitle, attaches _cleanup on openShareModal, and invokes prior _cleanup before re-opening poster modal", () => {
  const shareSrc = fs.readFileSync(path.join(__dirname, "js", "shared", "share_card.js"), "utf8");
  const docKeydownListeners = new Set();
  const createdCanvases = [];
  let currentOverlay = null;

  const makeMockCanvas = () => {
    const c = {
      width: 1000,
      height: 1500,
      getContext: () => ({
        scale() {},
        fillRect() {},
        beginPath() {},
        moveTo() {},
        lineTo() {},
        arcTo() {},
        arc() {},
        closePath() {},
        fill() {},
        stroke() {},
        save() {},
        restore() {},
        translate() {},
        rotate() {},
        clip() {},
        fillText() {},
        strokeText() {},
        drawImage() {},
        quadraticCurveTo() {},
        bezierCurveTo() {},
        ellipse() {},
        rect() {},
        clearRect() {},
        strokeRect() {},
        createLinearGradient: () => ({ addColorStop() {} }),
        createRadialGradient: () => ({ addColorStop() {} }),
        measureText: (txt) => ({ width: String(txt || "").length * 8 }),
        setLineDash() {},
      }),
      toDataURL: () => "data:image/png;base64,AAAA",
      toBlob: (cb) => cb(new Blob(["ok"], { type: "image/png" })),
    };
    createdCanvases.push(c);
    return c;
  };

  const makeEl = (tag) => {
    if (tag === "canvas") return makeMockCanvas();
    const el = {
      tagName: String(tag).toUpperCase(),
      id: "",
      className: "",
      innerHTML: "",
      textContent: "",
      style: {},
      children: [],
      setAttribute() {},
      removeAttribute() {},
      addEventListener() {},
      appendChild(ch) { this.children.push(ch); },
      remove() {
        if (currentOverlay === this) currentOverlay = null;
      },
      querySelector(sel) {
        return {
          addEventListener() {},
          removeAttribute() {},
          set onclick(_) {},
          set src(_) {},
          querySelectorAll: () => [],
        };
      },
      querySelectorAll: () => [],
    };
    return el;
  };

  const sCtx = {
    window: {
      t: (s) => (s === "分享长图卡片" ? '<img src=x onerror="alert(1)">' : s),
      matchMedia: () => ({ matches: false }),
      isSecureContext: true,
      showToast() {},
    },
    document: {
      head: { appendChild() {} },
      body: {
        appendChild(el) { if (el.id === "mgy-share-card-overlay") currentOverlay = el; },
        contains: (el) => el === currentOverlay,
      },
      documentElement: { getAttribute: () => "dark" },
      getElementById: (id) => (id === "mgy-share-card-overlay" ? currentOverlay : null),
      createElement: makeEl,
      addEventListener: (ev, fn) => { if (ev === "keydown") docKeydownListeners.add(fn); },
      removeEventListener: (ev, fn) => { if (ev === "keydown") docKeydownListeners.delete(fn); },
    },
    localStorage: { getItem: () => null, setItem() {} },
    Image: class { set src(_) {} },
    Path2D: class {},
    Blob,
    URL,
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    JSON,
    Math,
    Date,
    Promise,
    console,
    setTimeout: () => 0,
    clearTimeout() {},
  };
  sCtx.window.document = sCtx.document;
  sCtx.globalThis = sCtx;
  vm.createContext(sCtx);
  vm.runInContext(shareSrc, sCtx, { filename: "web/js/shared/share_card.js" });

  // 1. openMessageShareCard escapes modalTitle and attaches _cleanup releasing canvas
  sCtx.window.MgyShareCard.openMessageShareCard({ text: "hello world" });
  assert.ok(currentOverlay);
  assert.equal(currentOverlay.innerHTML.includes('<img src=x onerror="alert(1)">'), false, "modalTitle must be HTML-escaped");
  assert.ok(currentOverlay.innerHTML.includes("&lt;img src=x onerror=&quot;alert(1)&quot;&gt;"));
  assert.equal(typeof currentOverlay._cleanup, "function", "openShareModal must attach overlay._cleanup for Escape cleanup");
  const msgCanvas = createdCanvases[createdCanvases.length - 1];
  assert.ok(msgCanvas.width > 0);
  currentOverlay._cleanup();
  assert.equal(msgCanvas.width, 0);
  assert.equal(msgCanvas.height, 0);

  // 2. Re-opening Token Poster invokes prior overlay._cleanup (no leaked keydown listener or canvas)
  const posterData = {
    summary: {
      total_tokens: 123456,
      input_tokens: 50000,
      output_tokens: 40000,
      cache_read_tokens: 33456,
      estimated_cost_usd: 1.23,
      active_days: 7,
      total_calls: 42,
    },
    daily: [{ date: "2026-12-26", total_tokens: 123456 }],
    by_model: [{ model: "Claude", total_tokens: 123456 }],
  };
  sCtx.window.MgyShareCard.openTokenPosterShareCard(posterData);
  assert.equal(docKeydownListeners.size, 1);
  const firstPosterCanvas = createdCanvases[createdCanvases.length - 1];
  assert.ok(firstPosterCanvas.width > 0);

  sCtx.window.MgyShareCard.openTokenPosterShareCard(posterData);
  assert.equal(docKeydownListeners.size, 1, "re-opening poster must clean up previous keydown listener");
  assert.equal(firstPosterCanvas.width, 0, "re-opening poster must release previous canvas backing store");
});

test("SEC-06 & BUG-01: sw.js validates MGY_E2EE_CREDS origin/shape & malformed fetch URLs; e2ee.js records WS 4429 rate-limit and survives repeated clock skew", async () => {
  // --- Part A: sw.js ---
  const swSrc = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");
  const swListeners = new Map();
  const idbStore = new Map();
  const swCtx = {
    self: null,
    location: { origin: "https://r-test.example.com", hostname: "r-test.example.com", protocol: "https:" },
    crypto: webcrypto,
    indexedDB: {
      open: () => {
        const req = {};
        queueMicrotask(() => {
          req.result = {
            objectStoreNames: { contains: () => true },
            transaction: () => ({
              objectStore: () => ({
                get: (k) => {
                  const r = {};
                  queueMicrotask(() => { r.result = idbStore.get(k); r.onsuccess?.(); });
                  return r;
                },
                put: (v, k) => { idbStore.set(k, v); },
                delete: (k) => { idbStore.delete(k); },
              }),
              set oncomplete(fn) { queueMicrotask(() => fn()); },
            }),
          };
          req.onsuccess?.();
        });
        return req;
      },
    },
    caches: { open: async () => ({ match: async () => null, put: async () => {} }), keys: async () => [] },
    addEventListener: (ev, fn) => swListeners.set(ev, fn),
    fetch: async () => new Response("ok", { status: 200 }),
    Response,
    Request,
    Headers,
    URL,
    Blob,
    TextEncoder,
    TextDecoder,
    Uint8Array,
    Map,
    Set,
    Promise,
    Date,
    Math,
    JSON,
    Number,
    String,
    Boolean,
    Array,
    Object,
    setTimeout,
    clearTimeout,
    console,
  };
  swCtx.self = swCtx;
  vm.createContext(swCtx);
  vm.runInContext(swSrc, swCtx, { filename: "web/sw.js" });

  const msgFn = swListeners.get("message");
  const fetchFn = swListeners.get("fetch");
  assert.ok(typeof msgFn === "function" && typeof fetchFn === "function");

  // 1. Valid creds normalized (extra keys stripped)
  let p = null;
  msgFn({
    origin: "https://r-test.example.com",
    data: { type: "MGY_E2EE_CREDS", creds: { deviceId: "dev-1", keyB64: "AAAA", bearer: "tok-1", evil: 1 } },
    waitUntil: (pr) => { p = pr; },
  });
  await p;
  assert.deepEqual({ ...idbStore.get("creds") }, { deviceId: "dev-1", keyB64: "AAAA", bearer: "tok-1" });

  // 2. Foreign origin message ignored
  p = null;
  msgFn({
    origin: "https://evil.example.com",
    data: { type: "MGY_E2EE_CREDS", creds: { deviceId: "attacker", keyB64: "BBBB" } },
    waitUntil: (pr) => { p = pr; },
  });
  assert.equal(p, null, "foreign origin MGY_E2EE_CREDS must be ignored");
  assert.equal(idbStore.get("creds").deviceId, "dev-1");

  // 3. Malformed creds object rejected to null
  p = null;
  msgFn({
    origin: "https://r-test.example.com",
    data: { type: "MGY_E2EE_CREDS", creds: { deviceId: 12345, keyB64: null } },
    waitUntil: (pr) => { p = pr; },
  });
  await p;
  assert.equal(idbStore.has("creds"), false, "malformed creds must clear stored creds rather than persist invalid object");

  // 4. Malformed URL in fetch handler does not throw
  assert.doesNotThrow(() => {
    fetchFn({ request: { url: "http://[::1", method: "GET" }, respondWith() {} });
  });

  // --- Part B: e2ee.js WS 4429 cooldown + clock-skew credential preservation ---
  const e2eeSrc = readWeb("js", "e2ee.js");
  const keyBytes = new Uint8Array(32).fill(7);
  const keyB64 = Buffer.from(keyBytes).toString("base64");
  const lsMap = new Map([
    ["agy_e2ee_device_id", "dev-ws-1"],
    ["agy_e2ee_key_b64", keyB64],
    ["agy_e2ee_bearer", "bearer-1"],
  ]);
  const rawSockets = [];
  let outerFetchCount = 0;
  let outerFetchHandler = async () => {
    outerFetchCount++;
    return new Response(JSON.stringify({ error: "e2ee_replay_clock_skew", server_ts_ms: Date.now() + 5000 }), {
      status: 401,
      headers: { "Content-Type": "application/json" },
    });
  };

  class MockNativeWS {
    static CONNECTING = 0;
    static OPEN = 1;
    static CLOSING = 2;
    static CLOSED = 3;
    constructor(url) {
      this.url = url;
      this.readyState = 0;
      this.listeners = new Map();
      rawSockets.push(this);
    }
    addEventListener(ev, fn) {
      if (!this.listeners.has(ev)) this.listeners.set(ev, []);
      this.listeners.get(ev).push(fn);
    }
    emit(ev, payload) {
      for (const fn of (this.listeners.get(ev) || [])) fn(payload);
    }
    send() {}
    close() { this.readyState = 3; }
  }

  const eCtx = {
    window: {
      location: { origin: "https://r-test.example.com", hostname: "r-test.example.com", host: "r-test.example.com", protocol: "https:", href: "https://r-test.example.com/" },
      crypto: webcrypto,
      addEventListener() {},
      dispatchEvent() {},
    },
    location: { origin: "https://r-test.example.com", hostname: "r-test.example.com", host: "r-test.example.com", protocol: "https:", href: "https://r-test.example.com/" },
    document: { cookie: "" },
    navigator: { language: "en-US", languages: ["en-US"], serviceWorker: { controller: null, addEventListener() {} } },
    localStorage: {
      getItem: (k) => (lsMap.has(k) ? lsMap.get(k) : null),
      setItem: (k, v) => lsMap.set(k, String(v)),
      removeItem: (k) => lsMap.delete(k),
    },
    crypto: webcrypto,
    fetch: (input, init) => outerFetchHandler(input, init),
    WebSocket: MockNativeWS,
    Response,
    Request,
    Headers,
    URL,
    Blob,
    Event,
    CustomEvent: class CustomEvent extends Event { constructor(t, o) { super(t); this.detail = o?.detail; } },
    CloseEvent: class CloseEvent extends Event { constructor(t, o) { super(t); this.code = o?.code; this.reason = o?.reason || ""; this.wasClean = Boolean(o?.wasClean); } },
    MessageEvent: class MessageEvent extends Event { constructor(t, o) { super(t); this.data = o?.data; } },
    EventTarget,
    TextEncoder,
    TextDecoder,
    Uint8Array,
    DataView,
    ArrayBuffer,
    Map,
    Set,
    Promise,
    Date,
    Math,
    JSON,
    Number,
    String,
    Boolean,
    Array,
    Object,
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    setTimeout,
    clearTimeout,
    console,
  };
  eCtx.window.fetch = eCtx.fetch;
  eCtx.window.WebSocket = eCtx.WebSocket;
  eCtx.globalThis = eCtx;
  vm.createContext(eCtx);
  vm.runInContext(e2eeSrc, eCtx, { filename: "web/js/e2ee.js" });

  // 1. Repeated 401 e2ee_replay_clock_skew must NOT wipe valid device credentials!
  const skewResp = await eCtx.window.fetch("/api/v1/status");
  assert.equal(skewResp.status, 401);
  assert.equal(outerFetchCount, 2, "must attempt exactly 1 clock-skew retry");
  assert.equal(lsMap.get("agy_e2ee_device_id"), "dev-ws-1", "repeated clock skew must NEVER wipe stored E2EE credentials");

  // 2. WS close with 4429 / e2ee_decrypt_rate_limited:30 records decrypt cooldown and clears _pendingSends
  const ws = new eCtx.window.WebSocket("wss://r-test.example.com/gateway/cascade/stream");
  ws.send("queued-before-open");
  assert.equal(ws._pendingSends.length, 1);
  assert.equal(rawSockets.length, 1);
  rawSockets[0].emit("close", { code: 4429, reason: "e2ee_decrypt_rate_limited:30", wasClean: false });
  assert.equal(ws._pendingSends.length, 0, "WS remote close must drain _pendingSends");

  const callsBeforeCooldownCheck = outerFetchCount;
  const blockedResp = await eCtx.window.fetch("/api/v1/status");
  assert.equal(blockedResp.status, 429, "HTTP RPC must immediately honor decrypt cooldown recorded from WS 4429 close");
  assert.equal(outerFetchCount, callsBeforeCooldownCheck, "cooled-down RPC must not hit network");
});

test("BUG-02: RunningTasksManager.stopTask pins targetCascadeId across confirm dialog; cockpit/actions/init survive throwing localStorage", async () => {
  // 1. RunningTasksManager.stopTask race test
  const tasksChunk = fs.readFileSync(path.join(__dirname, "js", "chat", "05-render-messages-and-tasks.js"), "utf8");
  const start = tasksChunk.indexOf("const RunningTasksManager = {");
  const end = tasksChunk.indexOf("render() {", start);
  assert.ok(start >= 0 && end > start);
  const managerSrc = tasksChunk.slice(start, end) + "render() {} }; this.RunningTasksManager = RunningTasksManager;";

  let resolveConfirm = null;
  const fetchBodies = [];
  const tCtx = {
    activeCascadeId: "cid-A",
    window: {
      CompactModePrefs: { shouldCollapseTasks: () => false },
      MgyDialog: { confirm: () => new Promise((r) => { resolveConfirm = r; }) },
    },
    localStorage: {
      getItem: () => { throw new Error("SecurityError"); },
      setItem: () => { throw new Error("SecurityError"); },
      removeItem: () => { throw new Error("SecurityError"); },
    },
    fetch: async (_url, init) => {
      fetchBodies.push(JSON.parse(init.body));
      return { ok: true, status: 200, json: async () => ({}) };
    },
    Promise,
    JSON,
    Array,
    String,
    Boolean,
    Error,
  };
  vm.createContext(tCtx);
  vm.runInContext(managerSrc, tCtx);

  tCtx.RunningTasksManager.init("cid-A");
  tCtx.RunningTasksManager.syncFromServer([{ stepIndex: 1, id: "t-a", isDaemon: true }]);
  const stopPromise = tCtx.RunningTasksManager.stopTask(1, "t-a", false);
  // Switch conversation while confirm dialog is open
  tCtx.activeCascadeId = "cid-B";
  tCtx.RunningTasksManager.init("cid-B");
  tCtx.RunningTasksManager.syncFromServer([{ stepIndex: 1, id: "t-a", isDaemon: true }]);
  resolveConfirm(true);
  await stopPromise;

  assert.equal(fetchBodies.length, 1);
  assert.equal(fetchBodies[0].cascadeId, "cid-A", "stopTask must stop the conversation captured before confirm");
  assert.equal(tCtx.RunningTasksManager.tasks.length, 1, "stopTask must NOT mutate the newly switched conversation's tasks");

  // 2. cockpit/01-quota-fetch-and-pace.js top-level localStorage throws do not crash module load
  const cockpitSrc = readWeb("js", "cockpit.js");
  const throwingStorage = {
    getItem: () => { throw new Error("SecurityError"); },
    setItem: () => { throw new Error("SecurityError"); },
    removeItem: () => { throw new Error("SecurityError"); },
  };
  const cCtx = {
    window: { addEventListener() {}, matchMedia: () => ({ matches: false }) },
    document: { addEventListener() {}, getElementById: () => null, querySelector: () => null, querySelectorAll: () => [] },
    localStorage: throwingStorage,
    fetch: async () => ({ ok: false, status: 404, json: async () => ({}) }),
    navigator: { language: "en-US" },
    Map, Set, Array, Object, String, Number, Boolean, JSON, Math, Date, Promise, RegExp, Error, console,
    setTimeout: () => 0, clearTimeout() {}, setInterval: () => 0, clearInterval() {},
  };
  cCtx.globalThis = cCtx;
  vm.createContext(cCtx);
  assert.doesNotThrow(() => {
    vm.runInContext(cockpitSrc, cCtx, { filename: "web/js/cockpit.js" });
  }, "cockpit.js must survive SecurityError from localStorage at module load");
});

test("BUG-03 & BUG-04: turn_outline per-cascade in-flight chapters, scan.js canvas release & live tick recovery, browser_alerts hash match, revert_sheet cancel openSeq", async () => {
  // 1. turn_outline.js: switching from A to B while A's chapter fetch is pending does NOT starve B
  const outlineSrc = fs.readFileSync(path.join(__dirname, "js", "shared", "turn_outline.js"), "utf8");
  const pendingFetches = [];
  const elById = new Map();
  const makeSheetEl = (id = "") => {
    const el = {
      id,
      className: "",
      innerHTML: "",
      textContent: "",
      value: "",
      placeholder: "",
      style: {},
      classList: makeMockClassList(),
      setAttribute() {},
      addEventListener() {},
      querySelector: () => ({
        textContent: "",
        value: "",
        placeholder: "",
        scrollTop: 0,
        scrollHeight: 0,
        innerHTML: "",
        setAttribute() {},
        addEventListener() {},
        querySelectorAll: () => [],
      }),
      querySelectorAll: () => [],
    };
    return el;
  };
  const oCtx = {
    window: { addEventListener() {} },
    document: {
      readyState: "complete",
      head: { appendChild() {} },
      body: {
        appendChild(el) {
          if (el.id) elById.set(el.id, el);
        },
      },
      getElementById: (id) => elById.get(id) || null,
      querySelector: () => null,
      createElement: () => makeSheetEl(),
      addEventListener() {},
    },
    fetch: (_url, init) => new Promise((resolve) => {
      pendingFetches.push({ body: JSON.parse(init.body), resolve });
    }),
    requestAnimationFrame: () => 0,
    Map, Set, Array, Object, String, Number, Boolean, JSON, Math, Date, Promise, console,
    setTimeout: () => 0, clearTimeout() {},
  };
  oCtx.globalThis = oCtx;
  vm.createContext(oCtx);
  vm.runInContext(outlineSrc, oCtx, { filename: "web/js/shared/turn_outline.js" });

  const turns = [
    { turnNumber: 1, stepIndex: 0, prompt: "one" },
    { turnNumber: 2, stepIndex: 2, prompt: "two" },
    { turnNumber: 3, stepIndex: 4, prompt: "three" },
  ];
  oCtx.window.MgyTurnOutline.update("cid-A", { turns });
  oCtx.window.MgyTurnOutline.openSheet();
  assert.equal(pendingFetches.length, 1);
  assert.equal(pendingFetches[0].body.cascadeId, "cid-A");

  // Switch to cid-B while cid-A is still in flight
  oCtx.window.MgyTurnOutline.update("cid-B", { turns });
  oCtx.window.MgyTurnOutline.openSheet();
  assert.equal(pendingFetches.length, 2, "in-flight fetch for cid-A must NOT block cid-B chapters fetch");
  assert.equal(pendingFetches[1].body.cascadeId, "cid-B");

  pendingFetches[1].resolve({ ok: true, json: async () => ({ chapters: [{ title: "B Chapter" }] }) });
  pendingFetches[0].resolve({ ok: true, json: async () => ({ chapters: [{ title: "A Chapter" }] }) });
  await new Promise((r) => setTimeout(r, 10));

  // 2. scan.js: decodeFromCanvasSource releases canvas even on jsQR throw, and stopLiveCamera releases PAIR_QR.canvas
  const scanSrc = fs.readFileSync(path.join(__dirname, "js", "scan.js"), "utf8");
  const createdScanCanvases = [];
  const scanCtx = {
    window: {
      isSecureContext: true,
      addEventListener() {},
      jsQR: () => { throw new Error("decode boom"); },
    },
    document: {
      getElementById: () => null,
      createElement: (tag) => {
        if (tag === "canvas") {
          const c = {
            width: 0,
            height: 0,
            getContext: () => ({
              drawImage() {},
              getImageData: () => ({ data: new Uint8ClampedArray(16) }),
            }),
          };
          createdScanCanvases.push(c);
          return c;
        }
        return {};
      },
    },
    navigator: {},
    Math, Number, String, Boolean, Array, Object, Error, Promise, setTimeout: () => 0, clearTimeout() {},
  };
  scanCtx.globalThis = scanCtx;
  vm.createContext(scanCtx);
  vm.runInContext(scanSrc, scanCtx, { filename: "web/js/scan.js" });

  assert.throws(() => scanCtx.decodeFromCanvasSource({}, 1600, 1200, 1600, true), /decode boom/);
  assert.equal(createdScanCanvases.length, 1);
  assert.equal(createdScanCanvases[0].width, 0, "canvas width must be zeroed in finally even on throw");
  assert.equal(createdScanCanvases[0].height, 0, "canvas height must be zeroed in finally even on throw");

  const liveCanvas = { width: 640, height: 480 };
  vm.runInContext("PAIR_QR", scanCtx).canvas = liveCanvas;
  scanCtx.stopLiveCamera();
  assert.equal(liveCanvas.width, 0);
  assert.equal(liveCanvas.height, 0);

  // 3. Static contracts for phase3, phase4, hub_devices, browser_alerts, revert_sheet
  const phase3Src = readWeb("js", "phase3.js");
  assert.match(phase3Src, /if\s*\(tid && this\.activeTerminalId === tid\)\s*\{\s*this\._closeActiveTerminalStream\(\);/);
  assert.match(phase3Src, /ws\.onclose = \(\) => \{\s*if \(this\.activeTerminalWs === ws\) this\.activeTerminalWs = null;\s*\};/);

  const phase4Src = fs.readFileSync(path.join(__dirname, "js", "phase4.js"), "utf8");
  assert.match(phase4Src, /try\s*\{\s*ans = await window\.MgyDialog\.prompt[\s\S]*?\}\s*finally\s*\{\s*promptOpen = false;\s*\}/);

  const hubSrc = fs.readFileSync(path.join(__dirname, "js", "shared", "hub_devices.js"), "utf8");
  assert.match(hubSrc, /let devicesModalOpenSeq = 0;/);
  assert.match(hubSrc, /let cacheAuditModalOpenSeq = 0;/);

  const alertsSrc = fs.readFileSync(path.join(__dirname, "js", "shared", "browser_alerts.js"), "utf8");
  assert.match(alertsSrc, /getCurrentHashCascadeId\(\) === cascadeId/);

  const revertSrc = fs.readFileSync(path.join(__dirname, "js", "shared", "revert_sheet.js"), "utf8");
  assert.match(revertSrc, /#btn-revert-cancel[\s\S]*openSeq\+\+/);
});

test("PERF-01: v233 R highlighter forwards skipCache & caps >60k chars; markdownCache/CODE_HIGHLIGHT_CACHE resist collisions; wechat_archive debounces search; bounded long-session caches", () => {
  // 1. v233.js R highlighter forwards skipCache and caps >60k R/Rmd inputs
  const v233Src = fs.readFileSync(path.join(__dirname, "js", "v233.js"), "utf8");
  const forwardedCalls = [];
  const vCtx = {
    window: {
      highlightCodeHtml: (rawCode, langClean, skipCache) => {
        forwardedCalls.push({ rawCode, langClean, skipCache });
        return "ORIG:" + rawCode;
      },
      addEventListener() {},
      matchMedia: () => ({ matches: false }),
      location: { origin: "https://app.example.com" },
    },
    document: {
      readyState: "loading",
      addEventListener() {},
      getElementById: () => null,
      querySelector: () => null,
      querySelectorAll: () => [],
      documentElement: { getAttribute: () => null, setAttribute() {}, removeAttribute() {}, classList: makeMockClassList() },
    },
    localStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    Map, Set, WeakMap, Array, Object, String, Number, Boolean, RegExp, Math, Date, JSON, Promise, console,
    setTimeout: () => 0, clearTimeout() {},
  };
  vCtx.window.document = vCtx.document;
  vCtx.globalThis = vCtx;
  vm.createContext(vCtx);
  vm.runInContext(v233Src, vCtx, { filename: "web/js/v233.js" });

  // Trigger installRHighlighter via V233 or DOMContentLoaded? Check if already wrapped or call via boot
  assert.match(v233Src, /const wrapped = function \(rawCode, langClean, skipCache\)/);
  assert.match(v233Src, /return orig\(rawCode, langClean, skipCache\);/);
  // Extract and directly invoke installRHighlighter + highlightRCode + highlightRmdCode
  const fnStart = v233Src.indexOf("function escapeHtmlLocal(");
  const fnEnd = v233Src.indexOf("// --- 3. GitHub Pull Request Pills", fnStart);
  assert.ok(fnStart > 0 && fnEnd > fnStart);
  const rCtx = {
    R_LANGS: new Set(["r", "rscript", "rmd", "rmarkdown"]),
    R_KEYWORDS: new Set(["function", "if", "else", "return"]),
    window: {
      highlightCodeHtml: (rawCode, langClean, skipCache) => {
        forwardedCalls.push({ rawCode, langClean, skipCache });
        return "ORIG";
      },
    },
    String,
  };
  vm.createContext(rCtx);
  vm.runInContext(v233Src.slice(fnStart, fnEnd) + "\ninstallRHighlighter();", rCtx);

  rCtx.window.highlightCodeHtml("const x = 1;", "js", true);
  assert.deepEqual(forwardedCalls, [{ rawCode: "const x = 1;", langClean: "js", skipCache: true }]);

  const hugeR = "x <- 1\n".repeat(10000) + "<script>";
  assert.ok(hugeR.length > 60000);
  const hugeOut = rCtx.window.highlightCodeHtml(hugeR, "r", false);
  assert.equal(hugeOut.includes("<span"), false, "oversized R code > 60k chars must skip regex highlighting");
  assert.ok(hugeOut.includes("&lt;script&gt;"));

  // 2. markdownCache & CODE_HIGHLIGHT_CACHE verify exact source equality on hash hit (collision-proof)
  const { ctx: mCtx } = makeMediaContext();
  const mdA = "hello **alpha**";
  const mdB = "hello **beta**";
  const keyB = mCtx.fnv1aHash(mdB);
  // Simulate hash collision by storing mdA's rendered HTML under mdB's key
  vm.runInContext("markdownCache", mCtx).set(keyB, { src: mdA, html: "<p>WRONG COLLISION</p>" });
  const renderedB = mCtx.getCachedMarkdown(mdB);
  assert.equal(renderedB.includes("WRONG COLLISION"), false, "markdownCache must reject hash-collided entry with different src");
  assert.ok(renderedB.includes("<strong>beta</strong>"));

  const codeB = "const beta = 2;";
  const codeKeyB = `js:${mCtx.fnv1aHash(codeB)}`;
  vm.runInContext("CODE_HIGHLIGHT_CACHE", mCtx).set(codeKeyB, { code: "const alpha = 1;", html: "<span>WRONG</span>" });
  const hiB = mCtx.highlightCodeHtml(codeB, "js", false);
  assert.equal(hiB.includes("WRONG"), false, "CODE_HIGHLIGHT_CACHE must reject hash-collided entry with different code");
  assert.ok(hiB.includes("beta"));

  // 3. wechat_archive.js debounces search input and clears timer on close()
  const wxSrc = fs.readFileSync(path.join(__dirname, "js", "wechat_archive.js"), "utf8");
  assert.match(wxSrc, /searchDebounceTimer = setTimeout\(/);
  assert.match(wxSrc, /function close\(\)\s*\{\s*openSeq\+\+;\s*clearSearchDebounce\(\);/);

  // 4. Bounded caches in chat.js and nav.js
  const chatSrc = readWeb("js", "chat.js");
  assert.match(chatSrc, /const MAX_SCHEDULED_TASK_CASCADE_CACHE = 256;/);
  assert.match(chatSrc, /const MAX_DELTA2_FALLBACK_CASCADES = 128;/);
  const navSrc = readWeb("js", "nav.js");
  assert.match(navSrc, /const _launchpadDraftGitCache = new Map\(\);/);
  assert.match(navSrc, /const _LP_MAX_DRAFT_GIT_CACHE = 32;/);
});
