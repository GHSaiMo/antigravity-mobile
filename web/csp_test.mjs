import assert from "node:assert/strict";
import { readBundledAsset } from "./test_asset_loader.mjs";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

function listFirstPartyJsFiles(dir) {
  const out = [];
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === "vendor") continue;
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      out.push(...listFirstPartyJsFiles(full));
    } else if (entry.isFile() && entry.name.endsWith(".js")) {
      out.push(full);
    }
  }
  return out.sort();
}

test("web/index.html has zero inline <script> blocks, zero inline on*= handlers, and loads boot.js synchronously in <head>", () => {
  const html = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");

  // Every <script> tag in index.html must load an external src and contain no inline code body.
  const scripts = [...html.matchAll(/<script\b([^>]*)>([\s\S]*?)<\/script>/gi)];
  assert.ok(scripts.length > 20, "expected external script tags in web/index.html");
  for (const [, attrs, body] of scripts) {
    assert.match(attrs, /\bsrc\s*=\s*"\/js\/[^"]+"/i, `inline or non-self <script> found in web/index.html: <script${attrs}>`);
    assert.equal(body.trim(), "", `non-empty inline <script> body found for <script${attrs}>`);
  }

  // Boot script must load synchronously inside <head> (no defer/async) to avoid theme/i18n FOUC.
  const headMatch = html.match(/<head>([\s\S]*?)<\/head>/i);
  assert.ok(headMatch, "web/index.html missing <head>");
  const bootTag = headMatch[1].match(/<script\b([^>]*)src="\/js\/boot\.js\?v=\d+"([^>]*)><\/script>/i);
  assert.ok(bootTag, "web/index.html <head> must load /js/boot.js?v=...");
  assert.doesNotMatch(`${bootTag[1]} ${bootTag[2]}`, /\b(?:defer|async)\b/i, "boot.js must load synchronously in <head>");

  // Zero inline event handler attributes anywhere in web/index.html.
  const inlineHandlers = [...html.matchAll(/<[^>]+\s(on[a-z]{2,24})\s*=\s*["']/gi)];
  assert.deepEqual(
    inlineHandlers.map((m) => m[0].slice(0, 120)),
    [],
    "web/index.html must not contain inline HTML on*= event handler attributes"
  );

  // Zero javascript: URLs in web/index.html.
  assert.doesNotMatch(html, /\b(?:href|src|action)\s*=\s*["']\s*javascript:/i, "web/index.html must not contain javascript: URLs");
});

test("first-party web/js/**/*.js and web/sw.js contain zero host-DOM inline on*= handlers, eval(), new Function(), or javascript: links", () => {
  const jsFiles = [path.join(__dirname, "sw.js"), ...listFirstPartyJsFiles(path.join(__dirname, "js"))];
  const htmlEventAttrRe = /<[a-z][^>]*\s(on[a-z]{2,24})\s*=\s*(?:"[^"]*"|'[^']*')/gi;
  const jsUriAttrRe = /\b(?:href|src|action)\s*=\s*["']\s*javascript:/i;

  const violations = [];
  for (const absPath of jsFiles) {
    const rel = path.relative(__dirname, absPath);
    const src = fs.readFileSync(absPath, "utf8");

    for (const m of src.matchAll(htmlEventAttrRe)) {
      const line = src.slice(0, m.index).split("\n").length;
      violations.push(`${rel}:${line} inline HTML event attribute (${m[1]}): ${m[0].slice(0, 140)}`);
    }

    if (/\beval\s*\(|\bnew\s+Function\s*\(/.test(src)) {
      violations.push(`${rel}: contains eval() or new Function()`);
    }

    if (jsUriAttrRe.test(src)) {
      violations.push(`${rel}: contains javascript: URL attribute`);
    }
  }

  assert.deepEqual(violations, [], `CSP violations in first-party Web JS:\n${violations.join("\n")}`);

  // Verify sw.js precaches boot.js and embed_sandbox.html without eagerly caching /mgy-i18n/ or /i18n/ packs.
  const swSrc = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");
  const swAssetsBlock = (swSrc.match(/const ASSETS = \[[\s\S]*?\];/) || [""])[0];
  assert.match(swAssetsBlock, /"\/js\/boot\.js\?v=\d+"/);
  assert.match(swAssetsBlock, /"\/js\/embed_sandbox\.html\?v=\d+"/);
  assert.equal(swAssetsBlock.includes('"/i18n/'), false);
  assert.equal(swAssetsBlock.includes('"/mgy-i18n/'), false);
});

test("web/js/boot.js initializes theme, language, manifest href, and i18n preload cleanly", () => {
  const bootSrc = fs.readFileSync(path.join(__dirname, "js", "boot.js"), "utf8");
  const storage = new Map([
    ["antigravity_theme", "nord"],
    ["antigravity_language", "ja"],
  ]);
  const rootAttrs = new Map();
  const metaAttrs = new Map();
  const manifestAttrs = new Map();
  const fetched = [];

  const ctx = {
    window: {},
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
    },
    navigator: { languages: ["en-US"], language: "en-US" },
    document: {
      documentElement: { setAttribute: (k, v) => rootAttrs.set(k, String(v)) },
      querySelector(sel) {
        if (sel === 'meta[name="color-scheme"]') return { setAttribute: (k, v) => metaAttrs.set(k, String(v)) };
        if (sel === 'link[rel="manifest"]') return { setAttribute: (k, v) => manifestAttrs.set(k, String(v)) };
        return null;
      },
    },
    fetch(url) {
      fetched.push(url);
      return Promise.resolve({ ok: true, json: () => Promise.resolve({ dict: {}, rules: [] }) });
    },
    encodeURIComponent,
  };
  ctx.window = ctx;

  vm.runInNewContext(bootSrc, ctx, { filename: "web/js/boot.js" });

  assert.equal(storage.get("antigravity_theme"), "dark");
  assert.equal(rootAttrs.get("data-theme"), "dark");
  assert.equal(metaAttrs.get("content"), "dark");
  assert.equal(rootAttrs.get("lang"), "ja");
  assert.equal(rootAttrs.get("dir"), "ltr");
  assert.equal(rootAttrs.get("data-lang"), "ja");
  assert.equal(manifestAttrs.get("href"), "/manifest-ja.json");
  assert.equal(fetched.length, 1);
  assert.match(fetched[0], /^\/mgy-i18n\/ja\.json\?v=\d+$/);
  assert.ok(ctx.__mgyI18nPreload && ctx.__mgyI18nPreload.ja);

  // Arabic sets dir="rtl", lang="ar", manifest-ar.json, and preloads ONLY /mgy-i18n/ar.json
  const arRootAttrs = new Map();
  const arManifestAttrs = new Map();
  const arFetched = [];
  const arCtx = {
    window: {},
    localStorage: {
      getItem: (k) => (k === "antigravity_language" ? "ar" : null),
      setItem: () => {},
    },
    navigator: { languages: ["en-US"], language: "en-US" },
    document: {
      documentElement: { setAttribute: (k, v) => arRootAttrs.set(k, String(v)) },
      querySelector(sel) {
        if (sel === 'link[rel="manifest"]') return { setAttribute: (k, v) => arManifestAttrs.set(k, String(v)) };
        return null;
      },
    },
    fetch(url) {
      arFetched.push(url);
      return Promise.resolve({ ok: true, json: () => Promise.resolve({ dict: {}, rules: [] }) });
    },
    encodeURIComponent,
  };
  arCtx.window = arCtx;
  vm.runInNewContext(bootSrc, arCtx, { filename: "web/js/boot.js" });
  assert.equal(arRootAttrs.get("lang"), "ar");
  assert.equal(arRootAttrs.get("dir"), "rtl");
  assert.equal(arCtx.document.documentElement.dir, "rtl");
  assert.equal(arRootAttrs.get("data-lang"), "ar");
  assert.equal(arManifestAttrs.get("href"), "/manifest-ar.json");
  assert.equal(arFetched.length, 1);
  assert.match(arFetched[0], /^\/mgy-i18n\/ar\.json\?v=\d+$/);

  // Hebrew (including legacy iw-IL browser tag), Ukrainian, and Malay boot.js initialization
  for (const tc of [
    { saved: "he", nav: ["en-US"], lang: "he", dir: "rtl", manifest: "/manifest-he.json", packRe: /^\/mgy-i18n\/he\.json\?v=\d+$/ },
    { saved: null, nav: ["iw-IL"], lang: "he", dir: "rtl", manifest: "/manifest-he.json", packRe: /^\/mgy-i18n\/he\.json\?v=\d+$/ },
    { saved: "uk", nav: ["en-US"], lang: "uk", dir: "ltr", manifest: "/manifest-uk.json", packRe: /^\/mgy-i18n\/uk\.json\?v=\d+$/ },
    { saved: "ms", nav: ["en-US"], lang: "ms", dir: "ltr", manifest: "/manifest-ms.json", packRe: /^\/mgy-i18n\/ms\.json\?v=\d+$/ },
  ]) {
    const rAttrs = new Map();
    const mAttrs = new Map();
    const tFetched = [];
    const tCtx = {
      window: {},
      localStorage: {
        getItem: (k) => (k === "antigravity_language" ? tc.saved : null),
        setItem: () => {},
      },
      navigator: { languages: tc.nav, language: tc.nav[0] },
      document: {
        documentElement: { setAttribute: (k, v) => rAttrs.set(k, String(v)) },
        querySelector(sel) {
          if (sel === 'link[rel="manifest"]') return { setAttribute: (k, v) => mAttrs.set(k, String(v)) };
          return null;
        },
      },
      fetch(url) {
        tFetched.push(url);
        return Promise.resolve({ ok: true, json: () => Promise.resolve({ dict: {}, rules: [] }) });
      },
      encodeURIComponent,
    };
    tCtx.window = tCtx;
    vm.runInNewContext(bootSrc, tCtx, { filename: "web/js/boot.js" });
    assert.equal(rAttrs.get("lang"), tc.lang);
    assert.equal(rAttrs.get("dir"), tc.dir);
    assert.equal(tCtx.document.documentElement.dir, tc.dir);
    assert.equal(rAttrs.get("data-lang"), tc.lang);
    assert.equal(mAttrs.get("href"), tc.manifest);
    assert.equal(tFetched.length, 1);
    assert.match(tFetched[0], tc.packRe);
  }
});

test("error_diagnostics.js renders zero onclick attributes and dispatches actions via delegated listeners", () => {
  const diagSrc = fs.readFileSync(path.join(__dirname, "js", "error_diagnostics.js"), "utf8");
  const docListeners = new Map();
  const elements = new Map();
  let newClicked = 0;

  const makeEl = (id) => {
    const classes = new Set(["hidden"]);
    const el = {
      id,
      innerHTML: "",
      className: "",
      open: false,
      textContent: "",
      classList: {
        add: (...cs) => cs.forEach((c) => classes.add(c)),
        remove: (...cs) => cs.forEach((c) => classes.delete(c)),
        toggle: (c) => {
          if (classes.has(c)) {
            classes.delete(c);
            return false;
          }
          classes.add(c);
          return true;
        },
        contains: (c) => classes.has(c),
      },
      click() {
        if (id === "btn-new") newClicked++;
      },
      showModal() {
        this.open = true;
      },
      close() {
        this.open = false;
      },
      setAttribute() {},
      addEventListener() {},
    };
    elements.set(id, el);
    return el;
  };

  makeEl("btn-new");
  const bannerEl = makeEl("chat-error-banner");
  const dlgEl = makeEl("dialog-error-troubleshoot");
  const dlgBodyEl = makeEl("err-troubleshoot-body");

  const ctx = {
    window: { location: { origin: "https://gw.example.com", host: "gw.example.com" } },
    navigator: { onLine: true, clipboard: { writeText: () => Promise.resolve() } },
    document: {
      addEventListener(type, fn) {
        if (!docListeners.has(type)) docListeners.set(type, []);
        docListeners.get(type).push(fn);
      },
      getElementById: (id) => elements.get(id) || null,
    },
    setTimeout: () => 0,
    clearTimeout() {},
    Date,
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    RegExp,
    JSON,
    Promise,
    Error,
    encodeURIComponent,
    console,
  };
  ctx.window.document = ctx.document;
  ctx.globalThis = ctx;

  vm.runInNewContext(diagSrc, ctx, { filename: "web/js/error_diagnostics.js" });

  let retried = 0;
  const stateHtml = ctx.window.ErrorDiagnostics.renderErrorStateHtml(new Error("network down"), {
    action: "fetchConversations",
    onRetry: () => { retried++; },
    showNewSession: true,
  });
  assert.doesNotMatch(stateHtml, /\bonclick\s*=/i, "renderErrorStateHtml must not emit onclick");
  const uidMatch = stateHtml.match(/data-err-uid="(errdiag-\d+)"/);
  assert.ok(uidMatch, "expected data-err-uid in rendered error state");

  const bubbleHtml = ctx.window.ErrorDiagnostics.renderGuidedBubbleCardHtml(
    { severity: "warning", title: "Context", summary: "Summary", primaryAction: "new_session", checks: ["Step 1"] },
    "ERROR",
    "raw err"
  );
  assert.doesNotMatch(bubbleHtml, /\bonclick\s*=/i, "renderGuidedBubbleCardHtml must not emit onclick");

  ctx.window.ErrorDiagnostics.showChatErrorBanner(new Error("upstream offline"), {
    action: "sendMessage",
    onRetry: () => { retried++; },
  });
  assert.doesNotMatch(bannerEl.innerHTML, /\bonclick\s*=/i, "showChatErrorBanner must not emit onclick");

  // Simulate delegated click on retry button from renderErrorStateHtml
  const clickHandlers = docListeners.get("click") || [];
  assert.ok(clickHandlers.length >= 1, "expected delegated click listener");
  const fakeRetryBtn = {
    getAttribute(attr) {
      if (attr === "data-err-action") return "retry";
      if (attr === "data-err-uid") return uidMatch[1];
      return null;
    },
    closest(sel) {
      return sel === "[data-err-action]" ? this : null;
    },
  };
  clickHandlers.forEach((fn) => fn({ target: fakeRetryBtn }));
  assert.equal(retried, 1, "delegated retry click must invoke onRetry callback");

  // Simulate delegated click on banner to open troubleshoot dialog
  const fakeBannerMain = {
    getAttribute: (a) => (a === "data-err-action" ? "open-troubleshoot" : null),
    closest: (sel) => (sel === "[data-err-action]" ? fakeBannerMain : null),
  };
  clickHandlers.forEach((fn) => fn({ target: fakeBannerMain }));
  assert.equal(dlgEl.open, true, "delegated banner click must open troubleshoot dialog");
  assert.doesNotMatch(dlgBodyEl.innerHTML, /\bonclick\s*=/i, "openTroubleshootDialog must not emit onclick");

  // Simulate delegated click on new-session button
  const fakeNewBtn = {
    getAttribute: (a) => (a === "data-err-action" ? "new-session" : null),
    closest: (sel) => (sel === "[data-err-action]" ? fakeNewBtn : null),
  };
  clickHandlers.forEach((fn) => fn({ target: fakeNewBtn }));
  assert.equal(newClicked, 1, "delegated new-session click must click #btn-new");
});

test("media.js delegates thumbnail load/error, mermaid/code/carousel clicks, and sandboxes iframe via embed_sandbox.html", () => {
  const mediaSrc = readBundledAsset(path.join(__dirname, "js", "media.js"));
  const docListeners = [];
  const winListeners = [];

  const ctx = {
    window: {
      addEventListener(type, fn) {
        winListeners.push({ type, fn });
      },
    },
    document: {
      addEventListener(type, fn, capture) {
        docListeners.push({ type, fn, capture: Boolean(capture) });
      },
      querySelectorAll: () => [],
    },
    localStorage: { getItem: () => null },
    navigator: {},
    URL,
    URLSearchParams,
    Map,
    Set,
    RegExp,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Math,
    Date,
    Promise,
    Error,
    setTimeout: () => 0,
    clearTimeout() {},
    console,
    escapeHtml: (s) =>
      String(s ?? "")
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;")
        .replace(/'/g, "&#39;"),
    encodeURIComponent,
  };
  ctx.globalThis = ctx;

  vm.runInNewContext(mediaSrc, ctx, { filename: "web/js/media.js" });

  // Verify rendered markup has zero inline event handlers
  const mdHtml = ctx.renderMarkdown([
    "![demo](/tmp/a.png)",
    "",
    "<agent-embed src=\"/tmp/widget.html\"></agent-embed>",
    "",
    "```mermaid",
    "graph TD; A-->B;",
    "```",
    "",
    "```js",
    "console.log(1);",
    "```",
    "",
    "````carousel",
    "slide 1",
    "<!-- slide -->",
    "slide 2",
    "````",
  ].join("\n"));
  assert.doesNotMatch(mdHtml, /\bon[a-z]{2,20}\s*=/i, "rendered markdown must not contain inline on*= attributes");

  // Verify capture-phase load/error listeners invoke thumbnail handlers
  const loadCap = docListeners.find((l) => l.type === "load" && l.capture === true);
  const errCap = docListeners.find((l) => l.type === "error" && l.capture === true);
  assert.ok(loadCap, "expected capture-phase load listener for thumbnails");
  assert.ok(errCap, "expected capture-phase error listener for thumbnails");

  const cardClasses = new Set();
  const imgClasses = new Set();
  const fakeImg = {
    tagName: "IMG",
    naturalWidth: 100,
    naturalHeight: 200,
    src: "/thumb.png",
    dataset: { fallbackSrc: "/fallback.png", originalSrc: "/orig.png" },
    classList: {
      contains: (c) => c === "image-thumb-img" || imgClasses.has(c),
      add: (c) => imgClasses.add(c),
    },
    closest: (sel) =>
      sel === ".image-thumb-card"
        ? {
            classList: { add: (c) => cardClasses.add(c), remove: (c) => cardClasses.delete(c) },
            querySelector: () => null,
          }
        : null,
  };
  loadCap.fn({ target: fakeImg });
  assert.ok(imgClasses.has("loaded") && cardClasses.has("loaded"), "capture load listener must mark thumbnail loaded");

  errCap.fn({ target: fakeImg });
  assert.equal(fakeImg.src, "/fallback.png", "capture error listener must trigger thumbnail fallback");

  // Verify renderSandboxedHtmlInFrame uses /js/embed_sandbox.html?v=1#t=... handshake
  const posted = [];
  const fakeFrame = {
    src: "about:blank",
    dataset: {},
    contentWindow: {
      postMessage(msg, targetOrigin) {
        posted.push({ msg, targetOrigin });
      },
    },
  };
  ctx.window.renderSandboxedHtmlInFrame(fakeFrame, "<!doctype html><html><body>hi</body></html>");
  assert.match(fakeFrame.src, /^\/js\/embed_sandbox\.html\?v=\d+#t=sb_/);
  const tok = fakeFrame.dataset.sandboxToken;
  const msgListeners = winListeners.filter((l) => l.type === "message");
  assert.ok(msgListeners.length >= 1, "expected window message listener for sandbox handshake");
  msgListeners.forEach((l) =>
    l.fn({
      source: fakeFrame.contentWindow,
      data: { type: "mgy:embed-sandbox-ready", token: tok },
    })
  );
  assert.equal(posted.length, 1);
  assert.equal(posted[0].msg.type, "mgy:embed-sandbox-render");
  assert.equal(posted[0].msg.token, tok);
  assert.equal(posted[0].msg.html, "<!doctype html><html><body>hi</body></html>");

  // Verify delegated click listeners handle embed refresh, mermaid toggle, and carousel nav
  const clickListener = docListeners.find((l) => l.type === "click");
  assert.ok(clickListener, "expected delegated click listener in media.js");
  let toggledMode = null;
  let navDir = null;
  let refreshed = false;
  ctx.window.toggleMermaidCard = (_btn, mode) => { toggledMode = mode; };
  ctx.window.navigateCarousel = (_btn, dir) => { navDir = dir; };
  ctx.window.refreshAgentEmbedCard = () => { refreshed = true; };

  clickListener.fn({
    target: {
      closest: (sel) =>
        sel === "[data-media-action]"
          ? { getAttribute: (a) => (a === "data-media-action" ? "toggle-mermaid" : a === "data-mode" ? "code" : null) }
          : null,
    },
  });
  assert.equal(toggledMode, "code");

  clickListener.fn({
    target: {
      closest: (sel) =>
        sel === "[data-media-action]"
          ? { getAttribute: (a) => (a === "data-media-action" ? "carousel-nav" : a === "data-dir" ? "1" : null) }
          : null,
    },
  });
  assert.equal(navDir, 1);

  clickListener.fn({
    target: {
      closest: (sel) =>
        sel === "[data-embed-action]"
          ? { getAttribute: (a) => (a === "data-embed-action" ? "refresh" : null) }
          : null,
    },
  });
  assert.equal(refreshed, true);
});
