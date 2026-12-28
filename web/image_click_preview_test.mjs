import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";
import { readBundledAsset } from "./test_asset_loader.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const readWeb = (...parts) => fs.readFileSync(path.join(__dirname, ...parts), "utf8");

function makeClassList(initial = []) {
  const set = new Set(initial);
  return {
    add: (...cls) => cls.forEach((c) => set.add(c)),
    remove: (...cls) => cls.forEach((c) => set.delete(c)),
    contains: (c) => set.has(c),
    toggle: (c, force) => {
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
  };
}

function createMediaEnv({
  elements = new Map(),
  frames = [],
  userActivationActive = true,
  activeCascadeId = "cid-1",
  locationHref = "https://app.example.com/",
} = {}) {
  const winListeners = new Map();
  const docListeners = new Map();
  const openedLightboxes = [];
  const parsedLoc = new URL(locationHref);

  const ctx = {
    console,
    URL,
    URLSearchParams,
    Date,
    Math,
    JSON,
    RegExp,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Promise,
    encodeURIComponent,
    decodeURIComponent,
    setTimeout: () => 1,
    clearTimeout: () => {},
    fetch: () => Promise.resolve({ ok: false, status: 404, json: async () => ({}), text: async () => "" }),
    requestAnimationFrame: (cb) => {
      cb();
      return 1;
    },
    cancelAnimationFrame: () => {},
    activeCascadeId,
    escapeHtml: (s) =>
      String(s ?? "")
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;")
        .replace(/'/g, "&#039;"),
    isSafeURL: (u) => {
      const s = String(u || "").trim();
      if (!s || /^[\s]*(?:javascript|vbscript|data):/i.test(s) || /^\/\//.test(s)) return false;
      return /^https?:\/\//i.test(s) || s.startsWith("/");
    },
    resolveFileIcon: () => null,
    triggerHaptic: () => {},
    t: (s) => s,
    location: {
      href: parsedLoc.href,
      origin: parsedLoc.origin,
      host: parsedLoc.host,
      hostname: parsedLoc.hostname,
      protocol: parsedLoc.protocol,
    },
    navigator: {
      userActivation: { isActive: userActivationActive },
    },
    Image: class MockImage {
      set src(v) {
        this._src = v;
        this.naturalWidth = 320;
        this.naturalHeight = 200;
      }
      get src() {
        return this._src || "";
      }
    },
    document: {
      documentElement: {
        getAttribute: () => "dark",
        classList: makeClassList(["dark"]),
      },
      getElementById: (id) => elements.get(id) || null,
      querySelectorAll: (sel) => {
        if (sel.includes("iframe.")) return frames;
        return [];
      },
      addEventListener: (ev, fn, opts) => {
        if (!docListeners.has(ev)) docListeners.set(ev, []);
        docListeners.get(ev).push({ fn, opts });
      },
      createElement: () => ({
        click() {},
        remove() {},
        setAttribute() {},
      }),
      body: {
        appendChild() {},
      },
    },
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;
  ctx.addEventListener = (ev, fn, opts) => {
    if (!winListeners.has(ev)) winListeners.set(ev, []);
    winListeners.get(ev).push({ fn, opts });
  };
  vm.createContext(ctx);
  vm.runInContext(readBundledAsset("js/media.js"), ctx, { filename: "web/js/media.js" });
  return { ctx, winListeners, docListeners, openedLightboxes };
}

test("resolveMediaRawUrl, withImagePreviewUrl, resolveImageOriginalUrl, and buildImageThumbnailCard handle /api/v1/attachments/<id>", () => {
  const { ctx } = createMediaEnv();

  // /api/v1/attachments/<id> must pass through cleanly without /api/v1/files/raw double-wrapping
  assert.equal(ctx.resolveMediaRawUrl("/api/v1/attachments/att_123456"), "/api/v1/attachments/att_123456");
  assert.equal(
    ctx.resolveMediaRawUrl("/api/v1/attachments/att_123456?preview=thumb"),
    "/api/v1/attachments/att_123456?preview=thumb"
  );
  assert.equal(
    ctx.resolveMediaRawUrl("/api/v1/files/zip-entry?uri=chat.zip&entry=1.jpg"),
    "/api/v1/files/zip-entry?uri=chat.zip&entry=1.jpg"
  );
  // Path traversal must NOT pass through raw
  assert.notEqual(
    ctx.resolveMediaRawUrl("/api/v1/attachments/../secret.png"),
    "/api/v1/attachments/../secret.png"
  );

  // withImagePreviewUrl & resolveImageOriginalUrl support both /api/v1/attachments/ and /api/v1/files/raw
  assert.equal(
    ctx.withImagePreviewUrl("/api/v1/attachments/att_123456", "thumb"),
    "/api/v1/attachments/att_123456?preview=thumb"
  );
  assert.equal(
    ctx.resolveImageOriginalUrl("/api/v1/attachments/att_123456?preview=thumb"),
    "/api/v1/attachments/att_123456"
  );
  assert.equal(
    ctx.resolveImageOriginalUrl("/api/v1/files/raw?uri=shot.png&preview=thumb"),
    "/api/v1/files/raw?uri=shot.png&preview=1"
  );

  // buildImageThumbnailCard uses full attachment as originalUrl and ?preview=thumb as thumbUrl (protectMdAttr encodes _ as &#95;)
  const cardHtml = ctx.buildImageThumbnailCard("/api/v1/attachments/att_abc123", null, "preview");
  assert.match(cardHtml, /data-original-url="\/api\/v1\/attachments\/att&#95;abc123"/);
  assert.match(cardHtml, /data-thumb-url="\/api\/v1\/attachments\/att&#95;abc123\?preview&#61;thumb"/);

  // isRasterImagePath accepts raster formats and excludes .svg
  assert.equal(ctx.isRasterImagePath("/tmp/a.png"), true);
  assert.equal(ctx.isRasterImagePath("photo.WEBP?v=1"), true);
  assert.equal(ctx.isRasterImagePath("img.heic"), true);
  assert.equal(ctx.isRasterImagePath("diagram.svg"), false);
  assert.equal(ctx.isRasterImagePath("notes.md"), false);
});

test("Markdown bare <img> safely converts valid images into clickable cards while blocking XSS and preserving code spans", () => {
  const { ctx } = createMediaEnv();

  // Standalone & inline valid bare <img> become .image-thumb-card with stripped unsafe attrs
  const standalone = ctx.renderMarkdown('<img src="https://cdn.example.com/chart.png" width="420" onclick="alert(1)" alt="Chart" />');
  assert.match(standalone, /<div class="image-thumb-card" data-action="open-lightbox"/);
  assert.match(standalone, /data-original-url="https:\/\/cdn\.example\.com\/chart\.png"/);
  assert.equal(standalone.includes("onclick"), false);
  assert.equal(standalone.includes('width="420"'), false);

  const inline = ctx.renderMarkdown('请看 <img src="/Users/alice/demo.webp" alt="截图" style="width:999px"> 详情');
  assert.match(inline, /<div class="image-thumb-card" data-action="open-lightbox"/);
  assert.equal(inline.includes("style="), false);

  const pngData = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB";
  const inlineData = ctx.renderMarkdown(`<img src="${pngData}" alt="dot" />`);
  assert.match(inlineData, /image-thumb-card/);

  // Unsafe schemes, SVG data URIs, and non-image XSS payloads stay safely escaped with zero <img>
  for (const payload of [
    '<img src=x onerror="alert(1)">',
    '<img src="x" onerror="alert(1)">',
    '<img src="javascript:alert(1)" alt="bad">',
    '<img src="data:image/svg+xml;base64,PHN2Zy8+" alt="svg">',
    '<img src="data:text/html,<script>1</script>">',
  ]) {
    const out = ctx.renderMarkdown(payload);
    assert.equal(out.includes("<img"), false, `unsafe bare img must not render <img>: ${payload}`);
    assert.equal(out.includes("image-thumb-card"), false, `unsafe bare img must not render card: ${payload}`);
  }

  // Inline code & fenced code blocks remain literal text
  const inCode = ctx.renderMarkdown('`<img src="https://cdn.example.com/a.png">`');
  assert.equal(inCode.includes("image-thumb-card"), false);
  assert.match(inCode, /<code class="inline-code">&lt;img src=/);
});

test("ImageViewerManager upgrades to native <dialog> top-layer lifecycle and handles close/error cleanly", () => {
  const modalListeners = new Map();
  let showModalCalls = 0;
  let closeCalls = 0;
  const modal = {
    open: false,
    dataset: {},
    classList: makeClassList(["hidden"]),
    showModal() {
      showModalCalls++;
      this.open = true;
    },
    close() {
      closeCalls++;
      this.open = false;
      for (const fn of modalListeners.get("close") || []) fn();
    },
    addEventListener(ev, fn) {
      if (!modalListeners.has(ev)) modalListeners.set(ev, []);
      modalListeners.get(ev).push(fn);
    },
  };
  const imgEl = {
    src: "",
    style: { transform: "" },
    classList: makeClassList(),
    addEventListener() {},
  };
  const metaEl = { textContent: "" };
  const loadingEl = { classList: makeClassList(["hidden"]) };
  const elements = new Map([
    ["image-viewer-modal", modal],
    ["image-viewer-img", imgEl],
    ["image-viewer-meta", metaEl],
    ["image-viewer-loading", loadingEl],
    ["image-viewer-filename", { textContent: "" }],
    ["image-viewer-zoom-label", { textContent: "" }],
    ["image-viewer-viewport", { scrollTop: 0, style: {}, addEventListener() {} }],
  ]);

  const { ctx } = createMediaEnv({ elements });
  let lastImg;
  ctx.Image = class {
    constructor() {
      lastImg = this;
    }
  };
  const ivm = vm.runInContext("ImageViewerManager", ctx);
  ivm.open("https://cdn.example.com/photo.png", "photo.png");

  assert.equal(showModalCalls, 1);
  assert.equal(modal.open, true);
  assert.equal(modal.classList.contains("hidden"), false);
  assert.equal(ivm.isOpen(), true);

  // Error without backup hides broken img via is-error
  lastImg.onerror();
  assert.equal(imgEl.classList.contains("is-error"), true);

  // Native <dialog> close event (e.g. Esc) cleans up state without infinite recursion
  modal.open = false;
  for (const fn of modalListeners.get("close") || []) fn();
  assert.equal(ivm.isOpen(), false);
  assert.equal(ivm.currentUrl, "");
  assert.equal(modal.classList.contains("hidden"), true);
  assert.equal(imgEl.classList.contains("is-error"), false);
  assert.equal(closeCalls, 0);
});

test("Sandbox iframe mgy:embed-image-preview enforces strict source, userActivation, cascadeId, rate-limit, and URL whitelist", () => {
  const frameWin = { postMessage() {} };
  const embedFrame = {
    isConnected: true,
    contentWindow: frameWin,
    classList: makeClassList(["agent-embed-frame"]),
    closest: (sel) =>
      sel === ".agent-embed-card"
        ? { getAttribute: (k) => (k === "data-cascade-id" ? "cid-1" : "") }
        : null,
  };
  const { ctx, winListeners } = createMediaEnv({
    frames: [embedFrame],
    userActivationActive: false,
    activeCascadeId: "cid-1",
    locationHref: "https://app.example.com/",
  });

  const opened = [];
  const ivm = vm.runInContext("ImageViewerManager", ctx);
  ivm.open = (url, title, thumb) => opened.push({ url, title, thumb });

  const imgListenerEntry = (winListeners.get("message") || []).find((x) =>
    String(x.fn).includes("mgy:embed-image-preview")
  );
  assert.ok(imgListenerEntry, "expected mgy:embed-image-preview listener");
  const handler = imgListenerEntry.fn;

  // 1. URL validator matrix
  assert.equal(ctx.isSafeSandboxPreviewImageUrl("https://cdn.example.com/pic.png"), true);
  assert.equal(ctx.isSafeSandboxPreviewImageUrl("data:image/png;base64,iVBORw0KGgo="), true);
  assert.equal(ctx.isSafeSandboxPreviewImageUrl("data:image/svg+xml;base64,PHN2Zy8+"), false);
  assert.equal(ctx.isSafeSandboxPreviewImageUrl("javascript:alert(1)"), false);
  assert.equal(ctx.isSafeSandboxPreviewImageUrl("http://insecure.example/a.png"), false);
  assert.equal(ctx.isSafeSandboxPreviewImageUrl("blob:null/1234-5678"), false);
  assert.equal(ctx.isSafeSandboxPreviewImageUrl("/Users/alice/secret.png"), false);
  assert.equal(ctx.isSafeSandboxPreviewImageUrl("https://app.example.com/api/v1/files/raw?uri=/etc/passwd"), false);
  assert.equal(ctx.isSafeSandboxPreviewImageUrl("https://app.example.com/gateway/status"), false);

  // 2. Rejected without userActivation
  handler({
    origin: "null",
    source: frameWin,
    data: { type: "mgy:embed-image-preview", src: "https://cdn.example.com/a.png", title: "A" },
  });
  assert.equal(opened.length, 0);

  // Enable userActivation
  ctx.navigator.userActivation.isActive = true;

  // 3. Rejected on spoofed origin or unknown source
  handler({
    origin: "https://evil.example",
    source: frameWin,
    data: { type: "mgy:embed-image-preview", src: "https://cdn.example.com/a.png" },
  });
  handler({
    origin: "null",
    source: {},
    data: { type: "mgy:embed-image-preview", src: "https://cdn.example.com/a.png" },
  });
  assert.equal(opened.length, 0);

  // 4. Rejected when activeCascadeId mismatches inline agent-embed card
  ctx.activeCascadeId = "cid-other";
  handler({
    origin: "null",
    source: frameWin,
    data: { type: "mgy:embed-image-preview", src: "https://cdn.example.com/a.png" },
  });
  assert.equal(opened.length, 0);
  ctx.activeCascadeId = "cid-1";

  // 5. Rejected for SVG data URI / local path
  handler({
    origin: "null",
    source: frameWin,
    data: { type: "mgy:embed-image-preview", src: "data:image/svg+xml,<svg/>" },
  });
  handler({
    origin: "null",
    source: frameWin,
    data: { type: "mgy:embed-image-preview", src: "/api/v1/files/raw?uri=x.png" },
  });
  assert.equal(opened.length, 0);

  // 6. Accepted for valid https image and rate-limited past 6 hits/2s
  for (let i = 0; i < 8; i++) {
    handler({
      origin: "null",
      source: frameWin,
      data: { type: "mgy:embed-image-preview", src: `https://cdn.example.com/img-${i}.png`, title: `Img ${i}` },
    });
  }
  assert.equal(opened.length, 6);
  assert.equal(opened[0].url, "https://cdn.example.com/img-0.png");
  assert.equal(opened[0].title, "Img 0");

  // 7. buildAntigravityThemedHtml injects mgy-iframe-image-preview-bridge in both standalone and inline modes
  const standaloneHtml = ctx.buildAntigravityThemedHtml("<html><body><img src='https://cdn.example.com/x.png'></body></html>", true, { mode: "standalone" });
  const inlineHtml = ctx.buildAntigravityThemedHtml("<div>hello</div>", true, { mode: "inline" });
  assert.match(standaloneHtml, /id="mgy-iframe-image-preview-bridge"/);
  assert.match(inlineHtml, /id="mgy-iframe-image-preview-bridge"/);
  assert.match(standaloneHtml, /cursor:\s*zoom-in/);
});

test("Jupyter Notebook renders raster MIME outputs as clickable open-image elements and ignores SVG", () => {
  const { ctx } = createMediaEnv();
  const nb = {
    cells: [
      {
        cell_type: "code",
        execution_count: 1,
        source: ["plot()"],
        outputs: [
          { data: { "image/png": ["iVBORw0KGgo="] } },
          { data: { "image/jpeg": ["/9j/4AAQSkZJRg=="] } },
          { data: { "image/webp": ["UklGRg=="] } },
          { data: { "image/gif": ["R0lGODlh"] } },
          { data: { "image/svg+xml": ["<svg onload=alert(1)/>"] } },
        ],
      },
    ],
  };
  const html = ctx.renderJupyterNotebook(nb);
  assert.ok(html);
  assert.match(html, /data:image\/png;base64,iVBORw0KGgo=.*data-action="open-image"/);
  assert.match(html, /data:image\/jpeg;base64,\/9j\/4AAQSkZJRg==.*data-action="open-image"/);
  assert.match(html, /data:image\/webp;base64,UklGRg==.*data-action="open-image"/);
  assert.match(html, /data:image\/gif;base64,R0lGODlh.*data-action="open-image"/);
  assert.equal(html.includes("image/svg+xml"), false);
});

test("All host-page image surfaces are wired cleanly and zero calls to dead window.openImagePreview remain", () => {
  const queueSrc = readWeb("js", "chat", "06-queue-manager.js");
  assert.equal(queueSrc.includes("window.openImagePreview"), false, "dead window.openImagePreview must be removed");
  assert.match(queueSrc, /queued-item-thumb"[^>]*data-action="open-image"/);

  const schedSrc = readWeb("js", "chat", "10-scheduled-prompts.js");
  assert.match(schedSrc, /sched-item-thumb"[^>]*data-action="open-image"/);

  const coreSrc = readWeb("js", "core.js");
  assert.match(coreSrc, /image-preview-item[\s\S]*data-action="(?:open-image|preview-image)"[\s\S]*data-original-url=/);
  assert.match(coreSrc, /ImageViewerManager\.currentUrl === img\.previewUrl/);

  const subagentSrc = readWeb("js", "phase3", "04-agent-embed-and-subagents.js");
  assert.match(subagentSrc, /class="p3-browser-shot"[^>]*data-action="open-image"/);

  const shareSrc = readWeb("js", "shared", "share_card.js");
  assert.match(shareSrc, /ImageViewerManager\.open\(src,\s*modalTitle,\s*src\)/);
  assert.match(shareSrc, /ImageViewerManager\.isOpen/);
  assert.match(shareSrc, /cursor:\s*zoom-in/);

  const v233Src = readWeb("js", "v233.js");
  assert.match(v233Src, /isRasterImagePath\(name \|\| uri\)/);

  const actionsSrc = readWeb("js", "actions", "02-viewer-and-session-actions.js");
  assert.match(actionsSrc, /openImageOrMarkdownTarget/);

  const phase4Src = readWeb("js", "phase4.js");
  assert.match(phase4Src, /isRasterImagePath\(hitUri\)/);

  const indexHtml = readWeb("index.html");
  assert.match(indexHtml, /<dialog id="image-viewer-modal" class="image-viewer-modal hidden" aria-label="全屏查看图片">/);
  assert.equal(indexHtml.includes('<div id="image-viewer-modal"'), false);

  const cssSrc = readWeb("css", "05-ios-dialogs-lightboxes.css");
  assert.match(cssSrc, /dialog\.image-viewer-modal\[open\]/);
  assert.match(cssSrc, /dialog\.image-viewer-modal:not\(\[open\]\)/);
  assert.match(cssSrc, /@media \(hover: hover\) and \(pointer: fine\)[\s\S]*cursor:\s*zoom-in/);
});

test("Sandbox iframe image-preview bridge script filters interactive/icon images, converts blob via canvas, and posts valid images", () => {
  const { ctx } = createMediaEnv();
  const bridgeJs = ctx.buildSandboxIframeImagePreviewBridgeJs();

  const posted = [];
  const docHandlers = new Map();
  let selection = { isCollapsed: true, toString: () => "" };
  const fakeCanvas = {
    width: 0,
    height: 0,
    getContext: () => ({ drawImage() {} }),
    toDataURL: (mime) =>
      mime === "image/png"
        ? "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB"
        : "data:image/jpeg;base64,/9j/4AAQ",
  };
  const iframeCtx = {
    Math,
    Date,
    Number,
    String,
    URL,
    decodeURIComponent,
    getSelection: () => selection,
    parent: {
      postMessage: (msg, origin) => posted.push({ msg, origin }),
    },
    document: {
      addEventListener: (ev, fn) => {
        if (!docHandlers.has(ev)) docHandlers.set(ev, []);
        docHandlers.get(ev).push(fn);
      },
      createElement: (tag) => (tag === "canvas" ? fakeCanvas : {}),
    },
  };
  iframeCtx.window = iframeCtx;
  vm.createContext(iframeCtx);
  vm.runInContext(bridgeJs, iframeCtx, { filename: "mgy-iframe-image-preview-bridge.js" });

  const emit = (ev, payload) => {
    for (const fn of docHandlers.get(ev) || []) fn(payload);
  };
  const makeImg = ({
    src = "https://cdn.example.com/chart.png",
    alt = "Revenue",
    width = 240,
    height = 160,
    naturalWidth = 480,
    naturalHeight = 320,
    complete = true,
    interactive = false,
    noPreview = false,
    ariaHidden = false,
  } = {}) => ({
    tagName: "IMG",
    currentSrc: src,
    complete,
    naturalWidth,
    naturalHeight,
    getBoundingClientRect: () => ({ width, height }),
    getAttribute: (k) => {
      if (k === "src") return src;
      if (k === "alt") return alt;
      if (k === "data-mgy-no-preview") return noPreview ? "1" : null;
      if (k === "aria-hidden") return ariaHidden ? "true" : null;
      return null;
    },
    closest: (sel) => (interactive && sel.includes("button") ? {} : null),
  });

  // 1. Valid HTTPS content image posts message
  emit("pointerdown", { button: 0, clientX: 100, clientY: 100 });
  emit("click", { button: 0, detail: 1, clientX: 102, clientY: 101, target: makeImg() });
  assert.equal(posted.length, 1);
  assert.equal(posted[0].msg.type, "mgy:embed-image-preview");
  assert.equal(posted[0].msg.src, "https://cdn.example.com/chart.png");
  assert.equal(posted[0].msg.title, "Revenue");

  // 2. Drag (>6px) is ignored
  emit("pointerdown", { button: 0, clientX: 100, clientY: 100 });
  emit("click", { button: 0, detail: 1, clientX: 112, clientY: 100, target: makeImg() });
  assert.equal(posted.length, 1);

  // 3. Interactive ancestor, small icon, opt-out attr, and active selection are ignored
  emit("click", { button: 0, detail: 1, clientX: 50, clientY: 50, target: makeImg({ interactive: true }) });
  emit("click", { button: 0, detail: 1, clientX: 50, clientY: 50, target: makeImg({ width: 16, height: 16, naturalWidth: 16, naturalHeight: 16 }) });
  emit("click", { button: 0, detail: 1, clientX: 50, clientY: 50, target: makeImg({ noPreview: true }) });
  emit("click", { button: 0, detail: 1, clientX: 50, clientY: 50, target: makeImg({ ariaHidden: true }) });
  selection = { isCollapsed: false, toString: () => "selected" };
  emit("click", { button: 0, detail: 1, clientX: 50, clientY: 50, target: makeImg() });
  selection = { isCollapsed: true, toString: () => "" };
  assert.equal(posted.length, 1);

  // 4. Same-iframe blob: image is converted via canvas to raster data URL
  emit("click", {
    button: 0,
    detail: 1,
    clientX: 50,
    clientY: 50,
    target: makeImg({ src: "blob:null/1234-5678", alt: "Plot" }),
  });
  assert.equal(posted.length, 2);
  assert.match(posted[1].msg.src, /^data:image\/png;base64,/);
  assert.equal(posted[1].msg.title, "Plot");
});

test("Delegated image click/keyboard handlers enforce drag/selection/modifier guards and route raster vs SVG attachments", () => {
  const initSrc = readWeb("js", "init", "01-delegation-sheets-prefs.js");
  // Extract the exact event-delegation block from initApp() up to remove-pending-image for isolated behavioral testing
  const startIdx = initSrc.indexOf("let lastImagePointerDown = null;");
  const endIdx = initSrc.indexOf('} else if (action === "stop-task")');
  assert.ok(startIdx > 0 && endIdx > startIdx, "delegation block boundaries must exist");
  const delegationSnippet = initSrc.slice(startIdx, endIdx) + "}\n  });";

  const { ctx: mediaCtx } = createMediaEnv();
  const docHandlers = new Map();
  const openedLightboxes = [];
  const openedExternals = [];
  let selection = { isCollapsed: true, toString: () => "" };

  const delCtx = {
    Math,
    Date,
    Number,
    String,
    Boolean,
    t: (s) => s,
    getSelection: () => selection,
    open: (url, target, rel) => openedExternals.push({ url, target, rel }),
    isSafeURL: mediaCtx.isSafeURL,
    isRasterImagePath: mediaCtx.isRasterImagePath,
    resolveMediaRawUrl: mediaCtx.resolveMediaRawUrl,
    resolveImageOriginalUrl: mediaCtx.resolveImageOriginalUrl,
    withImagePreviewUrl: mediaCtx.withImagePreviewUrl,
    ImageViewerManager: {
      open: (orig, title, thumb, fallback) => openedLightboxes.push({ orig, title, thumb, fallback }),
    },
    document: {
      addEventListener: (ev, fn) => {
        if (!docHandlers.has(ev)) docHandlers.set(ev, []);
        docHandlers.get(ev).push(fn);
      },
    },
  };
  delCtx.window = delCtx;
  vm.createContext(delCtx);
  vm.runInContext(delegationSnippet, delCtx, { filename: "01-delegation-image-subset.js" });

  const emit = (ev, payload) => {
    for (const fn of docHandlers.get(ev) || []) fn(payload);
  };

  // 1. .image-thumb-card click, drag guard, selection guard, modifier guard, Enter keydown & Space keyup
  const thumbCard = {
    dataset: {
      originalUrl: "/api/v1/attachments/att_1",
      thumbUrl: "/api/v1/attachments/att_1?preview=thumb",
      fallbackUrl: "",
      title: "Mock.png",
    },
    closest: (sel) => (sel === ".image-thumb-card" ? thumbCard : null),
  };

  emit("pointerdown", { button: 0, clientX: 20, clientY: 20 });
  emit("click", { button: 0, detail: 1, clientX: 22, clientY: 21, target: thumbCard });
  assert.equal(openedLightboxes.length, 1);
  assert.equal(openedLightboxes[0].orig, "/api/v1/attachments/att_1");

  // Drag >6px ignored
  emit("pointerdown", { button: 0, clientX: 20, clientY: 20 });
  emit("click", { button: 0, detail: 1, clientX: 40, clientY: 20, target: thumbCard });
  assert.equal(openedLightboxes.length, 1);

  // Active text selection ignored
  selection = { isCollapsed: false, toString: () => "copied" };
  emit("click", { button: 0, detail: 1, clientX: 20, clientY: 20, target: thumbCard });
  selection = { isCollapsed: true, toString: () => "" };
  assert.equal(openedLightboxes.length, 1);

  // Modifier click ignored
  emit("click", { button: 0, detail: 1, metaKey: true, clientX: 20, clientY: 20, target: thumbCard });
  assert.equal(openedLightboxes.length, 1);

  // Keyboard Enter triggers on keydown; Space prevents default on keydown and triggers on keyup
  let prevented = 0;
  emit("keydown", { key: "Enter", target: thumbCard, preventDefault: () => prevented++ });
  assert.equal(openedLightboxes.length, 2);
  emit("keydown", { key: " ", target: thumbCard, preventDefault: () => prevented++ });
  assert.equal(openedLightboxes.length, 2);
  emit("keyup", { key: " ", target: thumbCard, preventDefault: () => prevented++ });
  assert.equal(openedLightboxes.length, 3);
  assert.equal(prevented, 3);

  // 2. open-image strips ?preview=thumb from attachment src
  const previewImg = {
    tagName: "IMG",
    currentSrc: "/api/v1/attachments/att_2?preview=thumb",
    dataset: { action: "open-image", title: "Queued" },
    getAttribute: (k) => (k === "src" ? "/api/v1/attachments/att_2?preview=thumb" : null),
    closest: (sel) => (sel === "[data-action]" ? previewImg : null),
  };
  emit("click", { button: 0, detail: 1, clientX: 10, clientY: 10, target: previewImg });
  assert.equal(openedLightboxes.length, 4);
  assert.equal(openedLightboxes[3].orig, "/api/v1/attachments/att_2");
  assert.equal(openedLightboxes[3].thumb, "/api/v1/attachments/att_2?preview=thumb");

  // 3. open-attachment-file opens raster PNG in lightbox and opens SVG externally (never lightbox)
  const pngCard = {
    dataset: { action: "open-attachment-file", uri: "/api/v1/attachments/att_png", name: "photo.png" },
    closest: (sel) => (sel === "[data-action]" ? pngCard : null),
  };
  emit("click", { button: 0, detail: 1, clientX: 10, clientY: 10, target: pngCard });
  assert.equal(openedLightboxes.length, 5);
  assert.equal(openedLightboxes[4].orig, "/api/v1/attachments/att_png");
  assert.equal(openedLightboxes[4].thumb, "/api/v1/attachments/att_png?preview=thumb");

  const svgCard = {
    dataset: { action: "open-attachment-file", uri: "/Users/alice/icon.svg", name: "icon.svg" },
    closest: (sel) => (sel === "[data-action]" ? svgCard : null),
  };
  emit("click", { button: 0, detail: 1, clientX: 10, clientY: 10, target: svgCard });
  assert.equal(openedLightboxes.length, 5);
  assert.equal(openedExternals.length, 1);

  // 4. Bare <img> inside .markdown-body opens lightbox while icon img is ignored
  const bareImg = {
    tagName: "IMG",
    currentSrc: "https://cdn.example.com/inline.webp",
    classList: makeClassList(),
    getAttribute: (k) => (k === "alt" ? "Inline" : null),
    closest: (sel) => (sel === "#md-viewer-content, .markdown-body" ? {} : null),
  };
  emit("click", { button: 0, detail: 1, clientX: 10, clientY: 10, target: bareImg });
  assert.equal(openedLightboxes.length, 6);
  assert.equal(openedLightboxes[5].orig, "https://cdn.example.com/inline.webp");
});
