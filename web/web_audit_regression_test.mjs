import assert from "node:assert/strict";
import { readBundledAsset } from "./test_asset_loader.mjs";
import { createCipheriv, randomBytes, webcrypto } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const readWeb = (...segs) => readBundledAsset(path.join(__dirname, ...segs));

test("AUDIT-SEC-01: media.js blocks tab/CR/LF protocol-relative URL bypasses, sanitizes icon names, guards prototype lookups, caps markdown recursion, and deduplicates Mermaid renders", async () => {
  const mediaSource = readWeb("js", "media.js");
  let resolveMermaidScript;
  let mermaidRenderCalls = 0;
  let loadScriptCalls = 0;

  const ctx = {
    window: { location: { origin: "https://app.example.com" }, matchMedia: () => ({ matches: false }) },
    location: { origin: "https://app.example.com", host: "app.example.com", href: "https://app.example.com/" },
    document: {
      head: {
        appendChild: (el) => {
          loadScriptCalls++;
          resolveMermaidScript = (ok) => {
            if (ok) {
              ctx.mermaid = {
                initialize: () => {},
                parse: async () => true,
                render: async (id, code) => {
                  mermaidRenderCalls++;
                  return { svg: `<svg><text>${code}</text></svg>` };
                },
              };
              el.onload?.();
            } else {
              el.onerror?.(new Error("load failed"));
            }
          };
        },
      },
      createElement: () => ({ src: "", onload: null, onerror: null }),
      getElementById: () => null,
      querySelector: () => null,
    },
    DOMParser: class {
      parseFromString(s) {
        return {
          querySelector: () => ({
            tagName: "svg",
            parentNode: {},
            textContent: "",
            children: [],
            attributes: [],
            getAttribute: () => null,
            setAttribute: () => {},
            removeAttribute: () => {},
            querySelectorAll: () => [],
            outerHTML: s,
          }),
        };
      }
    },
    fetch: () => Promise.resolve({
      ok: true,
      json: () => Promise.resolve({
        fileNames: { "evil.txt": 'bad" onerror="alert(1)', "ok.txt": "valid_icon-1" },
        fileExtensions: { xss: "../../etc/passwd", safe: "markdown" },
      }),
    }),
    URL,
    URLSearchParams,
    console,
    setTimeout,
    clearTimeout,
    Map,
    Set,
    Object,
    Array,
    String,
    Number,
    Boolean,
    RegExp,
    Math,
    Date,
    decodeURIComponent,
    encodeURIComponent,
  };
  vm.createContext(ctx);
  vm.runInContext(mediaSource, ctx, { filename: "web/js/media.js#audit-reg" });

  // 1. Protocol-relative bypass via embedded ASCII control chars
  for (const bad of [
    "/\t/evil.com",
    "/\n/evil.com",
    "/\r/evil.com",
    "/\t\\evil.com",
    "/\x00/evil.com",
    "java\tscript:alert(1)",
    "http\r\n://evil.com",
  ]) {
    assert.equal(ctx.isSafeURL(bad), false, `isSafeURL must reject ${JSON.stringify(bad)}`);
  }
  assert.equal(ctx.isSafeURL("/safe/path?q=1#top"), true);
  assert.equal(ctx.isSafeURL("  https://example.com/a  "), true);

  // 2. Prototype-chain lookup safety on LANGUAGE_REGISTRY
  for (const protoKey of ["constructor", "toString", "__proto__", "valueOf"]) {
    const info = ctx.resolveLanguageInfo(protoKey);
    assert.equal(typeof info, "object");
    assert.equal(info.color, "#9da5b4");
    assert.equal(info.displayName, protoKey.toUpperCase());
  }

  // 3. resolveFileIcon rejects unsafe theme identifiers
  ctx.loadFileIconThemeIfNeeded();
  await new Promise((r) => setTimeout(r, 10));
  assert.equal(ctx.resolveFileIcon("evil.txt"), null);
  assert.equal(ctx.resolveFileIcon("file.xss"), null);
  assert.equal(ctx.resolveFileIcon("ok.txt"), "valid_icon-1");
  assert.equal(ctx.resolveFileIcon("note.safe"), "markdown");

  // 4. Deeply nested <details> does not overflow call stack
  let deepMd = "leaf";
  for (let i = 0; i < 25; i++) {
    deepMd = `<details><summary>L${i}</summary>\n${deepMd}\n</details>`;
  }
  const deepHtml = ctx.renderMarkdown(deepMd);
  assert.ok(deepHtml.includes("leaf"), "deeply nested markdown should degrade gracefully without RangeError");

  // 5. Concurrent renderAllMermaidDiagrams while script loads renders each diagram only once
  const attrs = new Map([
    ["data-processed", "false"],
    ["data-raw-code", encodeURIComponent("graph TD; A-->B;")],
  ]);
  const target = {
    isConnected: true,
    innerHTML: "",
    getAttribute: (k) => (attrs.has(k) ? attrs.get(k) : null),
    setAttribute: (k, v) => attrs.set(k, String(v)),
  };
  const fakeRoot = {
    querySelectorAll: (sel) => (sel.includes('data-processed="false"') && attrs.get("data-processed") === "false" ? [target] : []),
  };
  const p1 = ctx.renderAllMermaidDiagrams(fakeRoot);
  assert.equal(attrs.get("data-processed"), "pending", "target must be marked pending before awaiting script load");
  const p2 = ctx.renderAllMermaidDiagrams(fakeRoot);
  assert.equal(loadScriptCalls, 1, "script loader should only append one script tag");
  resolveMermaidScript(true);
  await Promise.all([p1, p2]);
  assert.equal(mermaidRenderCalls, 1, "concurrent calls must not double-render the same Mermaid target");
  assert.equal(attrs.get("data-processed"), "true");
});

test("AUDIT-SEC-02: embed_sandbox.html verifies parent e.origin from location.href and never broadcasts token to wildcard or empty token", () => {
  const sandboxHtml = readWeb("js", "embed_sandbox.html");
  const scriptMatch = sandboxHtml.match(/<script>([\s\S]*?)<\/script>/i);
  assert.ok(scriptMatch);
  const scriptSrc = scriptMatch[1];

  const runSandbox = (href) => {
    const u = new URL(href);
    const listeners = [];
    const written = [];
    const posted = [];
    const parentWin = { postMessage: (msg, targetOrigin) => posted.push({ msg, targetOrigin }) };
    const win = {
      location: { href: u.href, hash: u.hash },
      parent: parentWin,
      addEventListener: (ev, fn) => { if (ev === "message") listeners.push(fn); },
      removeEventListener: () => {},
    };
    const doc = { open: () => {}, write: (h) => written.push(h), close: () => {} };
    vm.runInNewContext(scriptSrc, { window: win, location: win.location, document: doc, URL, decodeURIComponent }, { filename: "web/js/embed_sandbox.html#audit" });
    return { listeners, written, posted, parentWin };
  };

  // Empty token must NOT post ready
  const empty = runSandbox("https://app.example.com/js/embed_sandbox.html?v=2");
  assert.equal(empty.posted.length, 0, "empty token must not post ready handshake");

  // With token, ready postMessage targets derived origin, NOT '*'
  const sb = runSandbox("https://app.example.com/js/embed_sandbox.html?v=2#t=tok_secret");
  assert.equal(sb.posted.length, 1);
  assert.equal(sb.posted[0].targetOrigin, "https://app.example.com");
  assert.equal(sb.posted[0].msg.token, "tok_secret");

  // Foreign or opaque e.origin must be rejected even with matching source & token
  sb.listeners[0]({ origin: "https://evil.example", source: sb.parentWin, data: { type: "mgy:embed-sandbox-render", token: "tok_secret", html: "<p>evil</p>" } });
  sb.listeners[0]({ origin: "null", source: sb.parentWin, data: { type: "mgy:embed-sandbox-render", token: "tok_secret", html: "<p>opaque</p>" } });
  assert.equal(sb.written.length, 0);

  // Exact matching parent origin succeeds
  sb.listeners[0]({ origin: "https://app.example.com", source: sb.parentWin, data: { type: "mgy:embed-sandbox-render", token: "tok_secret", html: "<p>safe</p>" } });
  assert.deepEqual(sb.written, ["<p>safe</p>"]);
});

test("AUDIT-SEC-03: v233.js validates pr.url against javascript:/data: and escapes single quotes", async () => {
  const v233Src = readWeb("js", "v233.js");
  let streamClickHandler = null;
  let prApiPayload = {};
  const els = new Map([
    ["messages-stream", { addEventListener: (ev, fn) => { if (ev === "click") streamClickHandler = fn; }, querySelectorAll: () => [] }],
    ["dialog-github-pr", { open: false, showModal() { this.open = true; }, setAttribute() {}, close() {} }],
    ["pr-dialog-state", { className: "", textContent: "" }],
    ["pr-dialog-title", { textContent: "" }],
    ["pr-dialog-body", { innerHTML: "" }],
    ["pr-dialog-open-ext", { href: "" }],
    ["btn-pr-dialog-ask", { onclick: null }],
    ["btn-pr-dialog-close", { addEventListener() {} }],
  ]);
  const ctx = {
    window: { addEventListener: () => {}, matchMedia: () => ({ matches: false, addEventListener: () => {} }) },
    document: {
      readyState: "complete",
      documentElement: { setAttribute() {}, removeAttribute() {} },
      addEventListener: () => {},
      getElementById: (id) => els.get(id) || null,
      querySelector: () => null,
      querySelectorAll: () => [],
      createElement: () => ({ className: "", innerHTML: "", dataset: {}, setAttribute() {} }),
    },
    localStorage: { getItem: () => null, setItem: () => {} },
    fetch: async () => ({ ok: true, json: async () => prApiPayload }),
    URL,
    Map,
    Set,
    RegExp,
    Number,
    String,
    Array,
    Object,
    encodeURIComponent,
    decodeURIComponent,
    console,
    isSafeURL: (u) => typeof u === "string" && /^https?:\/\//i.test(u.trim()),
  };
  // Expose internal openPRDetailModal for direct defense-in-depth verification alongside end-to-end pill click
  const instrumented = v233Src.replace("window.V233 = {", "window.__testOpenPRDetailModal = openPRDetailModal; window.V233 = {");
  vm.runInNewContext(instrumented, ctx, { filename: "web/js/v233.js#audit" });

  assert.ok(typeof streamClickHandler === "function");
  assert.ok(typeof ctx.window.__testOpenPRDetailModal === "function");

  // 1. Direct openPRDetailModal defense-in-depth blocks javascript:/data:/vbscript:/relative URLs
  for (const badUrl of ["javascript:alert(1)", "data:text/html,<script>1</script>", "vbscript:msgbox(1)", "/local/path"]) {
    els.get("pr-dialog-open-ext").href = "";
    ctx.window.__testOpenPRDetailModal({ number: 7, title: "O'Reilly", state: "OPEN", url: badUrl, body: "it's ok" });
    assert.equal(els.get("pr-dialog-open-ext").href, "#", `unsafe PR URL must fall back to #: ${badUrl}`);
  }
  assert.ok(els.get("pr-dialog-body").innerHTML.includes("it&#39;s ok"), "escapeHtmlLocal must escape single quotes");

  // 2. End-to-end hydrateChatPRPills + pill click opens valid https PR URL cleanly
  const validUrl = "https://github.com/org/repo/pull/8";
  prApiPayload = { pullRequests: [{ number: 8, title: "Good PR", state: "OPEN", url: validUrl, body: "body" }] };
  const anchor = { getAttribute: (k) => (k === "href" ? validUrl : null) };
  const bubble = { querySelectorAll: () => [anchor], querySelector: () => null, appendChild: () => {} };
  await ctx.window.V233.hydrateChatPRPills({ querySelectorAll: () => [bubble] });
  const pill = { getAttribute: (k) => (k === "data-pr-url" ? encodeURIComponent(validUrl) : null) };
  streamClickHandler({
    target: { closest: (sel) => (sel === ".v233-pr-pill" ? pill : null) },
    preventDefault: () => {},
  });
  assert.equal(els.get("pr-dialog-open-ext").href, validUrl);
});

test("AUDIT-SEC-04 & BUG: phase4.js allowlists raster data URLs in browser viewer and drops stale artifact snapshot fetches", async () => {
  const phase4Src = readWeb("js", "phase4.js");
  const imgEl = { src: "", classList: { remove: () => {}, add: () => {}, contains: () => false } };
  const histBtn = { hidden: true, title: "", addEventListener: () => {}, classList: { add() { histBtn.hidden = true; }, remove() { histBtn.hidden = false; } } };
  const snapshotResolvers = [];
  let nextFramePayload = {};

  const ctx = {
    window: { addEventListener: () => {} },
    document: {
      visibilityState: "visible",
      activeElement: null,
      addEventListener: () => {},
      getElementById: (id) => (id === "p4-bv-img" ? imgEl : id === "btn-md-viewer-history" ? histBtn : null),
    },
    location: { origin: "https://app.example.com", host: "app.example.com", protocol: "https:" },
    fetch: (url) => {
      if (String(url).startsWith("/gateway/browser/frame")) {
        return Promise.resolve({ ok: true, json: async () => nextFramePayload });
      }
      if (String(url).startsWith("/gateway/artifacts/snapshots")) {
        return new Promise((res) => snapshotResolvers.push(res));
      }
      return Promise.resolve({ ok: true, json: async () => ({}) });
    },
    setInterval: () => 1,
    clearInterval: () => {},
    setTimeout,
    clearTimeout,
    URL,
    URLSearchParams,
    encodeURIComponent,
    console,
  };
  ctx.window.document = ctx.document;
  vm.runInNewContext(phase4Src, ctx, { filename: "web/js/phase4.js#audit" });
  const p4 = ctx.window.Phase4;
  p4._bv.open = true;
  p4._bv.sessionId = "s1";
  p4._bv.tabId = "t1";

  // Reject SVG & HTML data URLs
  for (const payload of [
    { imageData: "data:image/svg+xml;base64,PHN2Zy8+" },
    { imageData: "data:text/html;base64,PHNjcmlwdD4xPC9zY3JpcHQ+" },
    { imageData: "not-valid-base64!!!", mimeType: "image/png" },
  ]) {
    imgEl.src = "";
    nextFramePayload = payload;
    await p4.pullBrowserFrame();
    assert.equal(imgEl.src, "", `unsafe frame payload must be rejected: ${JSON.stringify(payload)}`);
  }

  // Raw base64 with malicious mimeType is coerced to safe image/jpeg
  nextFramePayload = { imageData: "AAAA", mimeType: "image/svg+xml" };
  await p4.pullBrowserFrame();
  assert.equal(imgEl.src, "data:image/jpeg;base64,AAAA");

  // Valid raster data URL accepted
  nextFramePayload = { imageData: "data:image/png;base64,iVBORw0KGgo=" };
  await p4.pullBrowserFrame();
  assert.equal(imgEl.src, "data:image/png;base64,iVBORw0KGgo=");

  // Stale refreshArtifactSnapshots race
  const pOld = p4.refreshArtifactSnapshots("cid-1", "file:///old.md");
  const pNew = p4.refreshArtifactSnapshots("cid-1", "file:///new.md");
  assert.equal(snapshotResolvers.length, 2);
  snapshotResolvers[1]({ ok: true, json: async () => ({ snapshots: [{ id: "new-only" }] }) });
  await pNew;
  assert.equal(histBtn.hidden, true);
  assert.deepEqual(p4._activeSnapshots, [{ id: "new-only" }]);

  // Late response from old artifact with 3 snapshots must be ignored
  snapshotResolvers[0]({ ok: true, json: async () => ({ snapshots: [{ id: "a" }, { id: "b" }, { id: "c" }] }) });
  await pOld;
  assert.equal(histBtn.hidden, true, "stale snapshot response must not unhide history button");
  assert.deepEqual(p4._activeSnapshots, [{ id: "new-only" }]);
});

test("AUDIT-SEC-05 & BUG: phase3.js enforces userActivation + rate limits on embed bridge and guards narration/dictation lifecycle", async () => {
  const phase3Src = readWeb("js", "phase3.js");
  const msgListeners = [];
  const posted = [];
  const openedUrls = [];
  const rpcCalls = [];
  const createdBlobs = [];
  const revokedBlobs = [];
  const narrFetchResolvers = [];

  const frameWin = { postMessage: (msg) => posted.push(msg) };
  const fakeCard = {
    getAttribute: (k) => (k === "data-src" ? "ui://srv/panel" : k === "data-cascade-id" ? "cid-1" : ""),
    classList: { contains: () => false },
  };
  const fakeFrame = { isConnected: true, contentWindow: frameWin, closest: () => fakeCard, style: {} };
  const userActivation = { isActive: false };

  const ctx = {
    window: {
      addEventListener: (ev, fn) => { if (ev === "message") msgListeners.push(fn); },
      open: (u) => openedUrls.push(u),
      isWebDarkTheme: () => true,
    },
    document: {
      readyState: "loading",
      addEventListener: () => {},
      getElementById: () => null,
      querySelectorAll: (sel) => (sel === "iframe.agent-embed-frame" ? [fakeFrame] : []),
    },
    location: { origin: "https://app.example.com", host: "app.example.com", protocol: "https:" },
    navigator: { language: "en-US", userActivation },
    URL: Object.assign(URL, {
      createObjectURL: (b) => { const u = `blob:test/${createdBlobs.length}`; createdBlobs.push(u); return u; },
      revokeObjectURL: (u) => revokedBlobs.push(u),
    }),
    Audio: class {
      constructor(u) { this.src = u; }
      play() { return Promise.resolve(); }
      pause() {}
      removeAttribute() {}
    },
    activeCascadeId: "cid-1",
    activeModel: "m1",
    rpc: async (method, payload) => { rpcCalls.push({ method, payload }); },
    fetch: (url) => {
      if (url === "/gateway/narration") {
        return new Promise((res) => narrFetchResolvers.push(res));
      }
      return Promise.resolve({ ok: true, json: async () => ({}) });
    },
    Intl,
    URLSearchParams,
    encodeURIComponent,
    WeakMap,
    Map,
    Set,
    Date,
    console,
  };
  vm.runInNewContext(phase3Src, ctx, { filename: "web/js/phase3.js#audit" });
  const p3 = ctx.window.Phase3;
  p3.bindAgentEmbedBridge();
  const onMsg = msgListeners[0];

  // 1. ui/open-link blocked without userActivation
  await onMsg({ origin: "null", source: frameWin, data: { jsonrpc: "2.0", id: 1, method: "ui/open-link", params: { url: "https://example.com" } } });
  assert.equal(openedUrls.length, 0);
  assert.match(posted[posted.length - 1].error.message, /activation/i);

  // 2. With userActivation active, rate limit caps ui/open-link at 5 per window
  userActivation.isActive = true;
  for (let i = 0; i < 7; i++) {
    await onMsg({ origin: "null", source: frameWin, data: { jsonrpc: "2.0", id: 10 + i, method: "ui/open-link", params: { url: `https://example.com/${i}` } } });
  }
  assert.equal(openedUrls.length, 5, "ui/open-link must be rate-limited per frame");
  assert.match(posted[posted.length - 1].error.message, /too many/i);

  // 3. sendMessage rate-limited at 8 per window
  for (let i = 0; i < 10; i++) {
    await onMsg({ origin: "null", source: frameWin, data: { jsonrpc: "2.0", id: 30 + i, method: "sendMessage", params: { text: `hi ${i}` } } });
  }
  assert.equal(rpcCalls.length, 8, "sendMessage must be rate-limited per frame");
  assert.match(posted[posted.length - 1].error.message, /too many/i);

  // 4. narrateText cancelled mid-fetch does NOT create leaked blob URL
  const narrP = p3.narrateText("hello world");
  p3.stopNarration();
  narrFetchResolvers[0]({ ok: true, blob: async () => ({ size: 10 }) });
  await narrP;
  assert.equal(createdBlobs.length, 0, "stopped narration must not create orphaned blob URL on late fetch resolution");
});

test("AUDIT-BUG-01: e2ee.js protects freshly rotated creds from stale 401, guards 205/HEAD/bad-status, WS close regression, and mux bad-status hang", async () => {
  const e2eeSrc = readWeb("js", "e2ee.js");
  const rawKeyOld = webcrypto.getRandomValues(new Uint8Array(32));
  const keyOldB64 = Buffer.from(rawKeyOld).toString("base64");
  const rawKeyNew = webcrypto.getRandomValues(new Uint8Array(32));
  const keyNewB64 = Buffer.from(rawKeyNew).toString("base64");
  const aesKeyNew = await webcrypto.subtle.importKey("raw", rawKeyNew, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);

  const storage = new Map([
    ["agy_e2ee_device_id", "dev-old"],
    ["agy_e2ee_key_b64", keyOldB64],
    ["agy_e2ee_bearer", "tok-old"],
    ["agy_e2ee_portal_synced", "dev-old"],
  ]);
  const sessionStore = new Map([["mgy_portal_sync_tried", "dev-old"]]);

  let resolveOldRpc;
  let nextInnerStatus = 205;
  const nativeWsInstances = [];

  class MockNativeWS extends EventTarget {
    constructor(url) {
      super();
      this.url = url;
      this.readyState = 0;
      this.binaryType = "blob";
      nativeWsInstances.push(this);
    }
    send() {}
    close() {
      this.readyState = 3;
      this.onclose?.({ code: 1000 });
    }
  }
  MockNativeWS.CONNECTING = 0;
  MockNativeWS.OPEN = 1;
  MockNativeWS.CLOSING = 2;
  MockNativeWS.CLOSED = 3;

  const encryptS2C = async (obj, devId, aesKey) => {
    const iv = webcrypto.getRandomValues(new Uint8Array(12));
    const aad = new TextEncoder().encode(`mgy-e2ee-v1:${devId}:s2c`);
    const ct = new Uint8Array(await webcrypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData: aad }, aesKey, new TextEncoder().encode(JSON.stringify(obj))));
    const wire = new Uint8Array(12 + ct.length);
    wire.set(iv, 0);
    wire.set(ct, 12);
    return wire;
  };

  class MockCloseEvent extends Event {
    constructor(type, init = {}) {
      super(type);
      Object.assign(this, init);
    }
  }

  const sandbox = {
    console, URL, URLSearchParams, Request, Response, Headers, Blob, Uint8Array, ArrayBuffer, DataView,
    TextEncoder, TextDecoder, ReadableStream, Event, EventTarget, MessageEvent, CloseEvent: MockCloseEvent, Promise, Map, Set,
    setTimeout, clearTimeout,
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    crypto: webcrypto,
    location: new URL("https://r-deadbeef.tw2.multigravity.app/"),
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    sessionStorage: {
      getItem: (k) => (sessionStore.has(k) ? sessionStore.get(k) : null),
      setItem: (k, v) => sessionStore.set(k, String(v)),
      removeItem: (k) => sessionStore.delete(k),
    },
    navigator: { language: "en-US" },
    document: { cookie: "" },
    WebSocket: MockNativeWS,
    fetch: async (input, init) => {
      if (input === "/api/v1/e2ee/rpc") {
        const hdrs = init?.headers || {};
        const dev = hdrs["X-Mgy-E2EE-Device"] || hdrs["x-mgy-e2ee-device"];
        if (dev === "dev-old") {
          return await new Promise((res) => { resolveOldRpc = res; });
        }
        const wire = await encryptS2C({ s: nextInnerStatus, h: {}, b: Buffer.from("body").toString("base64") }, "dev-new", aesKeyNew);
        return new Response(wire, { status: 200 });
      }
      return new Response("ok", { status: 200 });
    },
  };
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(e2eeSrc, sandbox, { filename: "web/js/e2ee.js#audit" });

  // 1. In-flight RPC with dev-old returns 401 AFTER creds rotated to dev-new -> must NOT wipe dev-new!
  const staleRpc = sandbox.fetch("/gateway/status");
  await new Promise((r) => setTimeout(r, 15));
  storage.set("agy_e2ee_device_id", "dev-new");
  storage.set("agy_e2ee_key_b64", keyNewB64);
  storage.set("agy_e2ee_bearer", "tok-new");
  resolveOldRpc(new Response("unauthorized", { status: 401 }));
  const r401 = await staleRpc;
  assert.equal(r401.status, 401);
  assert.equal(storage.get("agy_e2ee_device_id"), "dev-new", "stale 401 must never wipe freshly rotated credentials");

  // 2. Status 205 (Reset Content) with non-empty decoded body constructs null-body Response cleanly
  nextInnerStatus = 205;
  const r205 = await sandbox.fetch("/gateway/status");
  assert.equal(r205.status, 205);

  // 3. Invalid decrypted status 101 and 999 both return 502 instead of throwing RangeError
  for (const invalidStatus of [101, 999]) {
    nextInnerStatus = invalidStatus;
    const rBad = await sandbox.fetch("/gateway/status");
    assert.equal(rBad.status, 502, `e2ee.js must return 502 for invalid decrypted status ${invalidStatus}`);
  }

  // 4. E2EEWebSocket.close() on already CLOSED socket does not regress readyState to CLOSING
  const ews = new sandbox.WebSocket("wss://r-deadbeef.tw2.multigravity.app/gateway/events");
  ews.readyState = MockNativeWS.CLOSED;
  ews.close(1000, "already closed");
  assert.equal(ews.readyState, MockNativeWS.CLOSED);

  // 5. sidecarMuxClients.connect() clears sockPromise on sync WS throw, and openSidecarMuxOnce.head(101/999)
  //    rejects cleanly, sends MUX_CANCEL (type=3), removes stream from client.streams, and schedules 30s idle close.
  let muxWsAttempts = 0;
  const muxWsInstances = [];
  const muxTimers = [];
  class MockMuxWS extends EventTarget {
    constructor(url) {
      super();
      muxWsAttempts++;
      if (muxWsAttempts === 1) throw new Error("sync ws ctor failure");
      this.url = url;
      this.readyState = 0;
      this.binaryType = "blob";
      this.sent = [];
      muxWsInstances.push(this);
    }
    send(data) { this.sent.push(new Uint8Array(data instanceof Uint8Array ? data : new Uint8Array(data))); }
    close() { this.readyState = 3; this.onclose?.({ code: 1000 }); }
  }
  MockMuxWS.CONNECTING = 0;
  MockMuxWS.OPEN = 1;
  MockMuxWS.CLOSING = 2;
  MockMuxWS.CLOSED = 3;

  const muxStorage = new Map([
    ["agy_e2ee_device_id", "dev-mux"],
    ["agy_e2ee_key_b64", keyNewB64],
    ["agy_e2ee_bearer", "tok-mux"],
    ["agy_e2ee_portal_synced", "dev-mux"],
  ]);
  const muxSession = new Map([["mgy_portal_sync_tried", "dev-mux"]]);
  const muxSb = {
    console, URL, URLSearchParams, Request, Response, Headers, Blob, Uint8Array, ArrayBuffer, DataView,
    TextEncoder, TextDecoder, ReadableStream, Event, EventTarget, MessageEvent, CloseEvent: MockCloseEvent, Promise, Map, Set,
    setTimeout: (fn, ms) => { muxTimers.push({ fn, ms }); return muxTimers.length; },
    clearTimeout: () => {},
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    crypto: webcrypto,
    location: new URL("https://r-deadbeef.tw2.multigravity.app/"),
    localStorage: {
      getItem: (k) => (muxStorage.has(k) ? muxStorage.get(k) : null),
      setItem: (k, v) => muxStorage.set(k, String(v)),
      removeItem: (k) => muxStorage.delete(k),
    },
    sessionStorage: {
      getItem: (k) => (muxSession.has(k) ? muxSession.get(k) : null),
      setItem: (k, v) => muxSession.set(k, String(v)),
      removeItem: (k) => muxSession.delete(k),
    },
    navigator: { language: "en-US" },
    document: { cookie: "" },
    WebSocket: MockMuxWS,
    fetch: async () => new Response("ok", { status: 200 }),
  };
  muxSb.window = muxSb;
  muxSb.self = muxSb;
  vm.createContext(muxSb);
  vm.runInContext(e2eeSrc, muxSb, { filename: "web/js/e2ee.js#mux-audit" });
  const fakeOwner = { closed: false, addEventListener: () => {}, removeEventListener: () => {}, frameElement: { isConnected: true }, document: {} };

  // First connect throws synchronously -> must reject AND clear sockPromise so next call tries again
  await assert.rejects(
    () => muxSb.window.__MGY_E2EE__.fetchSidecarStream("/gateway/sidecar-ui/demo/events", {}, fakeOwner),
    /sync ws ctor failure/
  );
  assert.equal(muxWsAttempts, 1);

  // Second attempt succeeds connecting; send encrypted MUX_HEAD with invalid status 101 -> must reject, send MUX_CANCEL, and schedule 30s idle close
  const badStreamP = muxSb.window.__MGY_E2EE__.fetchSidecarStream("/gateway/sidecar-ui/demo/events", {}, fakeOwner);
  assert.equal(muxWsAttempts, 2);
  const muxWs = muxWsInstances[0];
  muxWs.readyState = MockMuxWS.OPEN;
  muxWs.dispatchEvent(new Event("open"));
  if (typeof muxWs.onopen === "function") muxWs.onopen();
  await new Promise((r) => setTimeout(r, 25));
  assert.ok(muxWs.sent.length >= 2, "expected ws-open + encrypted MUX_OPEN frames");

  const decC2S = async (wire) => {
    const aad = new TextEncoder().encode("mgy-e2ee-v1:dev-mux:ws-c2s");
    const plain = new Uint8Array(await webcrypto.subtle.decrypt({ name: "AES-GCM", iv: wire.subarray(0, 12), additionalData: aad }, aesKeyNew, wire.subarray(12)));
    return plain.subarray(1); // strip 1-byte E2EE WS frame header
  };
  const openMuxPayload = await decC2S(muxWs.sent[1]);
  assert.equal(openMuxPayload[0], 1, "frame type must be MUX_OPEN (1)");
  const streamId = new DataView(openMuxPayload.buffer, openMuxPayload.byteOffset).getUint32(1, false);

  const headPayload = new TextEncoder().encode(JSON.stringify({ status: 101, headers: {} }));
  const headMuxFrame = new Uint8Array(1 + 5 + headPayload.length);
  headMuxFrame[0] = 2; // E2EE WS binary uncompressed
  headMuxFrame[1] = 4; // MUX_HEAD
  new DataView(headMuxFrame.buffer).setUint32(2, streamId, false);
  headMuxFrame.set(headPayload, 6);
  const s2cIv = webcrypto.getRandomValues(new Uint8Array(12));
  const s2cAad = new TextEncoder().encode("mgy-e2ee-v1:dev-mux:ws-s2c");
  const s2cCt = new Uint8Array(await webcrypto.subtle.encrypt({ name: "AES-GCM", iv: s2cIv, additionalData: s2cAad }, aesKeyNew, headMuxFrame));
  const s2cWire = new Uint8Array(12 + s2cCt.length);
  s2cWire.set(s2cIv, 0);
  s2cWire.set(s2cCt, 12);
  muxWs.dispatchEvent(new MessageEvent("message", { data: s2cWire.buffer }));

  await assert.rejects(() => badStreamP, /Invalid mux response status/i);
  await new Promise((r) => setTimeout(r, 20));
  const sentMuxPayloads = [];
  for (let i = 1; i < muxWs.sent.length; i++) {
    sentMuxPayloads.push(await decC2S(muxWs.sent[i]));
  }
  assert.equal(
    sentMuxPayloads.some((f) => f[0] === 3 && new DataView(f.buffer, f.byteOffset).getUint32(1, false) === streamId),
    true,
    "invalid mux head status must send MUX_CANCEL (type=3)"
  );
  assert.equal(muxTimers.some((t) => t.ms === 30000), true, "removing failed stream from client.streams must schedule 30s idle close");
});

test("AUDIT-BUG-02: sw.js preserves rotated creds on stale 401, guards 205/bad-status, and awaits clients.claim() in activate", async () => {
  const swSrc = readWeb("sw.js");
  const rawKeyOld = webcrypto.getRandomValues(new Uint8Array(32));
  const keyOldB64 = Buffer.from(rawKeyOld).toString("base64");
  const rawKeyNew = webcrypto.getRandomValues(new Uint8Array(32));
  const keyNewB64 = Buffer.from(rawKeyNew).toString("base64");
  const aesKeyNew = await webcrypto.subtle.importKey("raw", rawKeyNew, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);

  const listeners = new Map();
  const idbStore = new Map([["creds", { deviceId: "dev-old", keyB64: keyOldB64, bearer: "tok-old" }]]);
  let resolveOldFetch;
  let claimed = false;
  let nextStatus = 205;

  const encryptS2C = async (obj, devId, aesKey) => {
    const iv = webcrypto.getRandomValues(new Uint8Array(12));
    const aad = new TextEncoder().encode(`mgy-e2ee-v1:${devId}:s2c`);
    const ct = new Uint8Array(await webcrypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData: aad }, aesKey, new TextEncoder().encode(JSON.stringify(obj))));
    const wire = new Uint8Array(12 + ct.length);
    wire.set(iv, 0);
    wire.set(ct, 12);
    return wire;
  };

  const sb = {
    console, URL, Request, Response, Headers, Blob, Uint8Array, ArrayBuffer, DataView, TextEncoder, TextDecoder, Promise, Set, Map,
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    crypto: webcrypto,
    location: new URL("https://r-deadbeef.tw2.multigravity.app/"),
    navigator: { language: "en-US" },
    clients: { claim: async () => { claimed = true; } },
    skipWaiting: () => {},
    caches: { open: async () => ({ match: async () => undefined, put: async () => {} }), keys: async () => [], delete: async () => true },
    indexedDB: {
      open: () => {
        const req = {};
        queueMicrotask(() => {
          req.result = {
            objectStoreNames: { contains: () => true },
            createObjectStore: () => {},
            transaction: () => ({
              objectStore: () => ({
                get: (k) => { const r = {}; queueMicrotask(() => { r.result = idbStore.get(k); r.onsuccess?.(); }); return r; },
                put: (v, k) => idbStore.set(k, v),
                delete: (k) => idbStore.delete(k),
              }),
              set oncomplete(fn) { queueMicrotask(() => fn()); },
            }),
          };
          req.onsuccess?.();
        });
        return req;
      },
    },
    addEventListener: (name, fn) => listeners.set(name, fn),
    fetch: async (input, init) => {
      if (input === "/api/v1/e2ee/rpc") {
        const dev = init?.headers?.["X-Mgy-E2EE-Device"] || init?.headers?.["x-mgy-e2ee-device"];
        if (dev === "dev-old") {
          return await new Promise((res) => { resolveOldFetch = res; });
        }
        const wire = await encryptS2C({ s: nextStatus, h: {}, b: Buffer.from("x").toString("base64") }, "dev-new", aesKeyNew);
        return new Response(wire, { status: 200 });
      }
      return new Response("ok", { status: 200 });
    },
  };
  sb.self = sb;
  vm.createContext(sb);
  vm.runInContext(swSrc, sb, { filename: "web/sw.js#audit" });

  // 1. activate awaits clients.claim() inside waitUntil
  let activateWaitPromise = null;
  listeners.get("activate")({ waitUntil: (p) => { activateWaitPromise = p; } });
  assert.ok(activateWaitPromise);
  await activateWaitPromise;
  assert.equal(claimed, true, "activate event.waitUntil must await self.clients.claim()");

  // 2. Stale 401 does NOT wipe newly posted MGY_E2EE_CREDS
  let staleRespP = null;
  listeners.get("fetch")({
    request: new Request("https://r-deadbeef.tw2.multigravity.app/api/v1/files/raw?uri=a.png"),
    respondWith: (p) => { staleRespP = p; },
    waitUntil: () => {},
  });
  await new Promise((r) => setTimeout(r, 15));
  listeners.get("message")({
    data: { type: "MGY_E2EE_CREDS", creds: { deviceId: "dev-new", keyB64: keyNewB64, bearer: "tok-new" } },
    waitUntil: () => {},
  });
  resolveOldFetch(new Response("unauth", { status: 401 }));
  assert.equal((await staleRespP).status, 401);
  assert.equal(idbStore.get("creds")?.deviceId, "dev-new", "stale 401 must not wipe rotated SW creds");

  // 3. Status 205 & invalid status 999 handled safely
  nextStatus = 205;
  let r205P = null;
  listeners.get("fetch")({
    request: new Request("https://r-deadbeef.tw2.multigravity.app/api/v1/files/raw?uri=b.png"),
    respondWith: (p) => { r205P = p; },
    waitUntil: () => {},
  });
  assert.equal((await r205P).status, 205);

  for (const invalidStatus of [101, 999]) {
    nextStatus = invalidStatus;
    let rBadP = null;
    listeners.get("fetch")({
      request: new Request(`https://r-deadbeef.tw2.multigravity.app/api/v1/files/raw?uri=bad-${invalidStatus}.png`),
      respondWith: (p) => { rBadP = p; },
      waitUntil: () => {},
    });
    assert.equal((await rBadP).status, 502, `sw.js must return 502 for invalid decrypted status ${invalidStatus}`);
  }
});

test("AUDIT-BUG-03: core.js recovers from Safari IDB onclose/InvalidStateError, keeps activeCascadeId in LRU, and handles throwing localStorage", async () => {
  const coreSrc = readWeb("js", "core.js");
  let idbOpenCount = 0;
  let dbInstances = [];
  const fakeIndexedDB = {
    open: () => {
      idbOpenCount++;
      const req = {};
      queueMicrotask(() => {
        const db = {
          id: idbOpenCount,
          objectStoreNames: { contains: () => true },
          createObjectStore: () => {},
          close() {},
          transaction: () => {
            if (db.forceInvalidState) {
              const e = new Error("closing");
              e.name = "InvalidStateError";
              throw e;
            }
            return {
              objectStore: () => ({
                get: () => { const r = {}; queueMicrotask(() => { r.result = { data: { steps: [db.id] } }; r.onsuccess?.(); }); return r; },
              }),
            };
          },
        };
        dbInstances.push(db);
        req.result = db;
        req.onsuccess?.();
      });
      return req;
    },
  };
  const ctx = {
    window: { location: { origin: "https://app.example.com" }, addEventListener: () => {}, fetch: async () => new Response("{}", { status: 200 }), indexedDB: fakeIndexedDB },
    indexedDB: fakeIndexedDB,
    location: { origin: "https://app.example.com", hostname: "app.example.com", protocol: "https:" },
    document: { getElementById: () => null, querySelectorAll: () => [], addEventListener: () => {} },
    localStorage: {
      getItem: () => { throw new Error("SecurityError"); },
      setItem: () => { throw new Error("QuotaExceededError"); },
      removeItem: () => { throw new Error("SecurityError"); },
    },
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    performance: { now: () => 0 },
    URL, Headers, Response, Map, Set, Promise, console,
    setTimeout: () => 0,
    clearTimeout: () => {},
  };
  ctx.self = ctx.window;
  vm.runInNewContext(coreSrc, ctx, { filename: "web/js/core.js#audit" });

  // 1. Throwing localStorage never breaks boot or isDevicePaired()
  assert.equal(ctx.isDevicePaired(), false);

  // 2. Safari IDB onclose & InvalidStateError reset dbPromise and reopen cleanly
  const psc = vm.runInContext("PersistentStepsCache", ctx);
  const first = await psc.get("c1");
  assert.deepEqual(first, { steps: [1] });
  assert.equal(idbOpenCount, 1);
  // Simulate Safari background close
  dbInstances[0].onclose();
  const second = await psc.get("c1");
  assert.deepEqual(second, { steps: [2] });
  assert.equal(idbOpenCount, 2);
  // Simulate InvalidStateError during transaction
  dbInstances[1].forceInvalidState = true;
  assert.equal(await psc.get("c1"), null);
  const third = await psc.get("c1");
  assert.deepEqual(third, { steps: [3] });
  assert.equal(idbOpenCount, 3);

  // 3. setSessionStepsCache preserves activeCascadeId in LRU instead of dropping it untracked
  vm.runInContext(`
    activeCascadeId = "cid-0";
    for (let i = 0; i <= MAX_SESSION_STEPS_CACHE + 2; i++) {
      setSessionStepsCache("cid-" + i, { steps: [i] });
    }
  `, ctx);
  const cacheKeys = vm.runInContext("Object.keys(sessionStepsCache)", ctx);
  const lruSnapshot = vm.runInContext("sessionStepsLRU.slice()", ctx);
  assert.ok(cacheKeys.includes("cid-0"), "activeCascadeId must remain cached");
  assert.ok(lruSnapshot.includes("cid-0"), "activeCascadeId must remain tracked in sessionStepsLRU");
  assert.equal(cacheKeys.length, lruSnapshot.length, "cache size must stay bounded and equal to LRU length");
});

test("AUDIT-BUG-04: drafts_sync.js clearEpoch prevents in-flight pullAll/pushScope from resurrecting drafts or clobbering post-login state", async () => {
  const draftsSrc = readWeb("js", "shared", "drafts_sync.js");
  const storage = new Map();
  const pullResolvers = [];
  const ctx = {
    window: {
      location: { origin: "https://app.example.com" },
      addEventListener: () => {},
      fetch: () => new Promise((res) => { pullResolvers.push(res); }),
      crypto: webcrypto,
    },
    document: { readyState: "complete", visibilityState: "visible", addEventListener: () => {} },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    sessionStorage: { getItem: () => "pwa-test-1", setItem: () => {} },
    navigator: { userAgent: "Mozilla/5.0" },
    URLSearchParams,
    TextEncoder,
    Uint8Array,
    Uint32Array,
    DataView,
    Map,
    Set,
    Promise,
    Date,
    Math,
    setTimeout: () => 0,
    clearTimeout: () => {},
    console,
  };
  vm.runInNewContext(draftsSrc, ctx, { filename: "web/js/shared/drafts_sync.js#audit" });

  const ds = ctx.window.MgyDraftsSync;
  // 1. Pre-logout pull starts
  const oldPullP = ds.pullAll({ full: true, force: true });
  assert.equal(pullResolvers.length, 1);
  // 2. Logout clears local state, then post-login pull starts while pre-logout pull is still in flight
  ds.clearAllLocal();
  const newPullP = ds.pullAll({ full: true, force: true });
  assert.equal(pullResolvers.length, 2);

  // 3. Pre-logout pull resolves late -> must NOT resurrect old draft AND must NOT null out newPullP's pullingPromise!
  pullResolvers[0]({
    ok: true,
    json: async () => ({
      globalRev: 42,
      drafts: {
        "conv:secret": {
          scopeKey: "conv:secret",
          rev: 3,
          globalRev: 42,
          text: "previous user secret draft",
          attachments: [],
          updatedAtMs: Date.now(),
        },
      },
    }),
  });
  await oldPullP;
  assert.equal(ds.getDraft("conv:secret"), null, "in-flight pull resolving after clearAllLocal must not resurrect old drafts");
  assert.equal(storage.has("mgy_drafts_sync_v1"), false, "localStorage must remain cleared after logout");

  // Calling pullAll again while newPullP is still in flight must coalesce instead of starting a 3rd fetch!
  const coalescedP = ds.pullAll({ full: true, force: true });
  assert.equal(pullResolvers.length, 2, "stale pre-logout pullAll finally must not clear post-login pullingPromise");
  pullResolvers[1]({ ok: true, json: async () => ({ globalRev: 1, drafts: {} }) });
  await Promise.all([newPullP, coalescedP]);
});

test("AUDIT-BUG-05: revert_sheet.js discards stale revert preview response so wrong step cannot overwrite active rollback dialog", async () => {
  const revertSrc = readWeb("js", "shared", "revert_sheet.js");
  const resolvers = [];
  const bodyEl = { innerHTML: "", querySelector: () => null, querySelectorAll: () => [] };
  const titleEl = { textContent: "" };
  const hiddenSet = new Set(["hidden"]);
  const overlayEl = {
    id: "sheet-revert-confirm",
    className: "ios-sheet-overlay hidden",
    classList: {
      add: (c) => hiddenSet.add(c),
      remove: (c) => hiddenSet.delete(c),
      contains: (c) => hiddenSet.has(c),
    },
    setAttribute: () => {},
    addEventListener: () => {},
    querySelector: (sel) => (sel === "#mgy-revert-body" ? bodyEl : sel === ".sheet-title" ? titleEl : null),
  };

  const ctx = {
    window: {},
    document: {
      getElementById: (id) => (id === "sheet-revert-confirm" ? overlayEl : null),
      body: { appendChild: () => {} },
    },
    fetch: () => new Promise((res) => resolvers.push(res)),
    Number,
    String,
    Array,
    Boolean,
    console,
  };
  vm.runInNewContext(revertSrc, ctx, { filename: "web/js/shared/revert_sheet.js#audit" });

  const pStep1 = ctx.window.MgyRevertSheet.open("cid-1", 1, "old prompt");
  const pStep2 = ctx.window.MgyRevertSheet.open("cid-1", 2, "new prompt");
  assert.equal(resolvers.length, 2);

  resolvers[1]({ ok: true, json: async () => ({ targetStepIndex: 2, promptText: "NEW_STEP_2_PROMPT", files: [] }) });
  await pStep2;
  assert.ok(bodyEl.innerHTML.includes("NEW_STEP_2_PROMPT"));

  // Late step 1 response MUST be discarded
  resolvers[0]({ ok: true, json: async () => ({ targetStepIndex: 1, promptText: "STALE_STEP_1_PROMPT", files: [] }) });
  await pStep1;
  assert.ok(bodyEl.innerHTML.includes("NEW_STEP_2_PROMPT"));
  assert.equal(bodyEl.innerHTML.includes("STALE_STEP_1_PROMPT"), false);
});

test("AUDIT-SEC-06 & BUG: text_interactions blocks protocol-relative URLs, wechat_archive drops stale async open, and composer_extras prevents double getUserMedia", async () => {
  // 1. text_interactions.js
  const tiSrc = readWeb("js", "shared", "text_interactions.js");
  const tiCtx = { window: { location: { origin: "https://app.example.com", host: "app.example.com" } }, URL, Set, Math, Number, String, console };
  vm.runInNewContext(tiSrc, tiCtx, { filename: "web/js/shared/text_interactions.js#audit" });
  const makeLink = (href) => ({
    getAttribute: (k) => (k === "href" ? href : null),
    hasAttribute: () => false,
    classList: { contains: () => false },
    textContent: "link",
  });
  for (const bad of ["//evil.com/x", "/\\evil.com/x", "/\t/evil.com/x", "\\/evil.com/x"]) {
    assert.equal(tiCtx.window.TextInteractions.classifyLinkTarget(makeLink(bad)).kind, "unsafe", `must classify ${JSON.stringify(bad)} as unsafe`);
  }

  // 2. wechat_archive.js stale open race & safe color_index
  const wxSrc = readWeb("js", "wechat_archive.js");
  const wxResolvers = [];
  let downloaded = 0;
  const wxHidden = new Set(["hidden"]);
  const wxBody = { innerHTML: "" };
  const wxTitle = { textContent: "" };
  const wxSub = { textContent: "" };
  const wxModal = {
    classList: { add: (c) => wxHidden.add(c), remove: (c) => wxHidden.delete(c), contains: (c) => wxHidden.has(c) },
    setAttribute: () => {},
    querySelector: (s) => (s === "#wx-archive-body" ? wxBody : s === "#wx-archive-title" ? wxTitle : s === "#wx-archive-subtitle" ? wxSub : null),
    querySelectorAll: () => [],
    addEventListener: () => {},
  };
  const wxCtx = {
    window: {},
    document: {
      body: { appendChild: () => {} },
      createElement: (tag) => {
        if (tag === "a") return { click() { downloaded++; }, remove() {}, set href(v) { this._h = v; } };
        return wxModal;
      },
    },
    fetch: () => new Promise((res) => wxResolvers.push(res)),
    URLSearchParams,
    escapeHtml: (s) => String(s ?? ""),
    resolveMediaRawUrl: (u) => `/api/v1/files/raw?uri=${encodeURIComponent(u)}`,
    isSafeURL: (u) => typeof u === "string" && u.startsWith("/"),
    encodeURIComponent,
    Number,
    Math,
    String,
    Array,
    console,
  };
  vm.runInNewContext(wxSrc, wxCtx, { filename: "web/js/wechat_archive.js#audit" });
  const wxOpenA = wxCtx.window.WeChatArchiveModal.open("file:///a.zip", "a.zip");
  const wxOpenB = wxCtx.window.WeChatArchiveModal.open("file:///b.zip", "b.zip");
  wxResolvers[1]({
    ok: true,
    json: async () => ({ is_wechat_archive: true, title: "Archive B", date_range: "2026", messages: [{ sender: "Bob", sender_initial: "B", color_index: "NaN", content: "hi", type: "text" }] }),
  });
  await wxOpenB;
  assert.equal(wxTitle.textContent, "Archive B");
  assert.ok(wxBody.innerHTML.includes("background:#"), "NaN color_index must fall back to valid palette color");
  // Late non-archive response for A must NOT close modal B or download B's zip!
  wxResolvers[0]({ ok: true, json: async () => ({ is_wechat_archive: false }) });
  await wxOpenA;
  assert.equal(downloaded, 0, "stale archive A response must not trigger downloadRawZip on B");
  assert.equal(wxTitle.textContent, "Archive B");

  // 3. composer_extras.js prevents concurrent getUserMedia leak
  const ceSrc = readWeb("js", "shared", "composer_extras.js");
  let gumCalls = 0;
  let resolveGum;
  const ceCtx = {
    window: {},
    document: {
      readyState: "loading",
      addEventListener: () => {},
      getElementById: () => ({ id: "mgy-composer-extras-styles" }),
      querySelector: () => null,
      head: { appendChild: () => {} },
      createElement: () => ({ id: "", className: "", innerHTML: "", querySelector: () => ({ onclick: null }) }),
    },
    navigator: {
      mediaDevices: {
        getUserMedia: () => {
          gumCalls++;
          return new Promise((res) => { resolveGum = res; });
        },
      },
    },
    MediaRecorder: class {
      constructor() { this.state = "inactive"; }
      start() { this.state = "recording"; }
      stop() { this.state = "inactive"; }
      static isTypeSupported() { return false; }
    },
    setInterval: () => 1,
    clearInterval: () => {},
    requestAnimationFrame: () => 1,
    cancelAnimationFrame: () => {},
    console,
  };
  vm.runInNewContext(ceSrc, ceCtx, { filename: "web/js/shared/composer_extras.js#audit" });
  const r1 = ceCtx.window.MgyComposerExtras.startAudioClipRecording();
  const r2 = ceCtx.window.MgyComposerExtras.startAudioClipRecording();
  assert.equal(gumCalls, 1, "double-click during getUserMedia must not open a second leaked microphone stream");
  resolveGum({ getTracks: () => [{ stop() {} }] });
  await Promise.all([r1, r2]);
});

test("AUDIT-BUG-06 & PERF: chat.js, nav.js, actions.js, init.js, models.js, swarm.js, phase3.js & SW cache-bump invariants", () => {
  const chatSrc = readWeb("js", "chat.js");
  const navSrc = readWeb("js", "nav.js");
  const actionsSrc = readWeb("js", "actions.js");
  const initSrc = readWeb("js", "init.js");
  const modelsSrc = readWeb("js", "models.js");
  const swarmSrc = readWeb("js", "swarm.js");
  const phase3Src = readWeb("js", "phase3.js");
  const swSrc = readWeb("sw.js");
  const mediaSrc = readWeb("js", "media.js");

  // nav.js: listEventsWs guards & 4401 stop
  assert.match(navSrc, /ws\.onopen = \(\) => \{\s*if \(listEventsWs !== ws\) return;/);
  assert.match(navSrc, /ws\.onmessage = \(event\) => \{\s*if \(listEventsWs !== ws\) return;/);
  assert.match(navSrc, /if \(ev && ev\.code === 4401\) return;/);

  // init.js: restricts video cache writes to same-origin 200 non-opaque responses
  assert.match(initSrc, /isSameOriginUrl = new URL\(url,\s*location\.origin\)\.origin === location\.origin/);
  assert.match(initSrc, /resp\.status !== 200 \|\| resp\.type === "opaque"/);

  // models.js: escapes optgroup label
  assert.match(modelsSrc, /<optgroup label="\$\{escapeHtml\(grp\.title\)\}">/);

  // swarm.js: reset stops replayTimer and clears pollTimer
  assert.match(swarmSrc, /function reset\(\) \{[\s\S]*?stopReplayTimer\(\);[\s\S]*?clearTimeout\(pollTimer\);/);

  // phase3.js: stopDictation early return also checks dictateCtx (and input-box hold flag)
  assert.match(phase3Src, /if \(!this\.isDictating && !this\.dictateWs && !this\.dictateStream && !this\.dictateCtx(?: && !this\._inputBoxHoldActive)?\) return;/);

  // SW cache version bumped (>= v192) and embed_sandbox.html ?v=N matches between sw.js and media.js
  const swCacheVer = Number((swSrc.match(/const CACHE_NAME = "antigravity-mobile-v(\d+)";/) || [])[1] || 0);
  assert.ok(swCacheVer >= 192, `expected SW CACHE_NAME >= v192, got v${swCacheVer}`);
  const swEmbedVer = (swSrc.match(/\/js\/embed_sandbox\.html\?v=(\d+)/) || [])[1];
  const mediaEmbedVer = (mediaSrc.match(/\/js\/embed_sandbox\.html\?v=(\d+)/) || [])[1];
  assert.ok(swEmbedVer && swEmbedVer === mediaEmbedVer && Number(swEmbedVer) >= 3, "embed_sandbox.html ?v=N must match across sw.js and media.js");

  // actions.js + chat.js checks supplemented by behavioral test AUDIT-BUG-07 below
  assert.match(chatSrc, /Object\.prototype\.hasOwnProperty\.call\(activeLiveTextTranslations,\s*trimmed\)/);
  assert.match(actionsSrc, /revokeBlobs: !willRestoreToComposer/);
});

test("AUDIT-BUG-07 (Behavioral): chat.js 4401 stops polling/reconnect, loadEarlierSteps drops offset drift, and optimistic image blobs revoke on confirm/away while preserving composer restore", async () => {
  const chatSrc = readWeb("js", "chat.js");
  const actionsSrc = readWeb("js", "actions.js");

  // --- 1. Behavioral test of chat.js connectStreamWs (onerror -> onclose 4401) & loadEarlierSteps offset drift ---
  const wsSliceStart = chatSrc.indexOf("let streamWsSeq = 0;");
  const wsSliceEnd = chatSrc.indexOf("const STEP_PLAN_VALID_STATUSES", wsSliceStart);
  assert.ok(wsSliceStart > 0 && wsSliceEnd > wsSliceStart);
  const wsSlice = chatSrc.slice(wsSliceStart, wsSliceEnd);

  const createdWs = [];
  const clearedIntervals = [];
  const clearedTimeouts = [];
  let rpcCalls = 0;
  let renderCalls = 0;
  let resolveEarlierSteps;

  class MockStreamWS {
    constructor(url) {
      this.url = url;
      this.readyState = MockStreamWS.CLOSED; // matches FailClosedE2EEWebSocket initial state
      createdWs.push(this);
    }
    close() { this.readyState = MockStreamWS.CLOSED; }
  }
  MockStreamWS.CONNECTING = 0;
  MockStreamWS.OPEN = 1;
  MockStreamWS.CLOSING = 2;
  MockStreamWS.CLOSED = 3;

  const streamEl = {
    __currentCascadeId: "cid-1",
    children: [{}],
    firstChild: null,
    scrollHeight: 100,
    scrollTop: 0,
    querySelector: () => null,
    querySelectorAll: () => [],
    insertBefore: () => {},
    prepend: () => {},
    getBoundingClientRect: () => ({ top: 0 }),
  };
  const winMap = new Map();
  const chatCtx = {
    window: {},
    document: {
      visibilityState: "visible",
      getElementById: (id) => (id === "messages-stream" ? streamEl : null),
      createElement: () => ({ className: "", innerHTML: "", textContent: "", dataset: {}, setAttribute: () => {}, querySelector: () => null, addEventListener: () => {}, remove: () => {} }),
    },
    location: { protocol: "https:", host: "r-deadbeef.tw2.multigravity.app" },
    navigator: { language: "en-US" },
    WebSocket: MockStreamWS,
    URLSearchParams,
    encodeURIComponent,
    activeCascadeId: "cid-1",
    activeWs: null,
    wsReconnectTimer: null,
    wsReconnectAttempts: 0,
    pollTimer: null,
    currentTrajectories: { "cid-1": { status: "CASCADE_RUN_STATUS_RUNNING" } },
    streamResumeCache: new Map(),
    MAX_STREAM_RESUME_CACHE: 8,
    delta2FallbackCascades: new Set(),
    scheduledTaskCascadeMap: new Map(),
    activeLiveTextTranslations: { hello: "你好" },
    activeLiveTextTranslationsCascadeId: "cid-1",
    getStepsWindowState: (cid) => winMap.get(cid) || null,
    setStepsWindowState: (cid, patch) => {
      const next = Object.assign({ serverOffset: 0, loadedOffset: 0, totalSteps: 0, hasMore: false, loading: false }, winMap.get(cid) || {}, patch);
      winMap.set(cid, next);
      return next;
    },
    getSessionStepsCache: () => ({ steps: [{ id: "s1" }] }),
    closeActiveWs: () => {},
    initScrollListener: () => {},
    setChatSyncPillState: () => {},
    updateLoadEarlierStepsBanner: () => {},
    hasActiveRunningTasks: () => false,
    isCascadeRunning: () => false,
    renderMessages: () => { renderCalls++; },
    escapeHtml: (s) => String(s ?? ""),
    rpc: async () => { rpcCalls++; return { trajectory: { steps: [] } }; },
    originalFetch: async () => ({ ok: false }),
    fetch: () => new Promise((res) => { resolveEarlierSteps = res; }),
    setInterval: () => 501,
    clearInterval: (id) => clearedIntervals.push(id),
    setTimeout: () => 601,
    clearTimeout: (id) => clearedTimeouts.push(id),
    requestAnimationFrame: () => {},
    Date,
    Math,
    Number,
    Array,
    Object,
    String,
    Boolean,
    Map,
    Set,
    Promise,
    console,
  };
  vm.createContext(chatCtx);
  vm.runInContext(wsSlice, chatCtx, { filename: "web/js/chat.js#stream-slice" });

  // Prototype-safe live text translation
  chatCtx.setLiveTextTranslations("cid-1", { hello: "你好" });
  assert.equal(chatCtx.resolveLiveTranslatedText("constructor"), "constructor");
  assert.equal(chatCtx.resolveLiveTranslatedText("hello"), "你好");

  // 1a. FailClosedE2EEWebSocket fires onerror (while CLOSED) then onclose(4401) -> ZERO HTTP fallback, ZERO pollTimer, ZERO wsReconnectTimer
  await chatCtx.connectStreamWs("cid-1");
  assert.equal(createdWs.length, 1);
  createdWs[0].onerror(new Event("error"));
  createdWs[0].onclose({ code: 4401, reason: "e2ee_unauthenticated" });
  assert.equal(rpcCalls, 0, "4401 fail-closed WS must not trigger HTTP loadChat fallback");
  assert.equal(chatCtx.pollTimer, null, "4401 fail-closed WS must leave pollTimer null");
  assert.equal(chatCtx.wsReconnectTimer, null, "4401 fail-closed WS must leave wsReconnectTimer null");

  // 1b. Pre-existing pollTimer & wsReconnectTimer are cleared when onclose(4401) arrives
  await chatCtx.connectStreamWs("cid-1");
  chatCtx.pollTimer = 777;
  chatCtx.wsReconnectTimer = 888;
  createdWs[1].onclose({ code: 4401 });
  assert.equal(chatCtx.pollTimer, null);
  assert.equal(chatCtx.wsReconnectTimer, null);
  assert.ok(clearedIntervals.includes(777), "onclose(4401) must clear active pollTimer");
  assert.ok(clearedTimeouts.includes(888), "onclose(4401) must clear active wsReconnectTimer");

  // 1c. loadEarlierSteps aborts cleanly without duplicating steps if loadedOffset changed mid-fetch
  chatCtx.setStepsWindowState("cid-1", { loadedOffset: 200, totalSteps: 300, hasMore: true, loading: false });
  chatCtx.activeWs = { __cascadeId: "cid-1", __steps: [{ id: "existing-1" }] };
  const earlierP = chatCtx.loadEarlierSteps("cid-1");
  // Simulate WS init resetting loadedOffset to 0 while HTTP fetch is in flight
  chatCtx.setStepsWindowState("cid-1", { loadedOffset: 0, hasMore: false });
  resolveEarlierSteps({ ok: true, json: async () => ({ steps: [{ id: "dup-1" }, { id: "dup-2" }], offset: 80, hasMore: true, totalSteps: 300 }) });
  await earlierP;
  assert.equal(renderCalls, 0, "stale loadEarlierSteps after loadedOffset drift must not render duplicate steps");
  assert.equal(chatCtx.activeWs.__steps.length, 1, "activeWs.__steps must not have duplicates prepended");
  assert.equal(chatCtx.getStepsWindowState("cid-1").loading, false);

  // --- 2. Behavioral test of optimistic image blob URL lifecycle (confirm revokes, error+restore preserves, error+away revokes) ---
  const optStart = chatSrc.indexOf("const pendingOptimisticSendsByCascade = new Map();");
  const optEnd = chatSrc.indexOf("decorateItemsWithTimestamps(items, isRunning);", optStart);
  assert.ok(optStart > 0 && optEnd > optStart);
  const optSlice = chatSrc.slice(optStart, optEnd) + "\n}\n";

  const revokedUrls = [];
  const optCtx = {
    window: {},
    document: { getElementById: (id) => (id === "messages-stream" ? { querySelector: () => null, innerHTML: "" } : null) },
    activeCascadeId: "cid-opt",
    chatSyncState: "live",
    revokeMediaBlobUrl: (u) => revokedUrls.push(u),
    setChatSyncPillState: () => {},
    buildUserDeliveryStatusHtml: () => "",
    initScrollListener: () => {},
    getVoiceChatItemsForCascade: () => [],
    getStepsWindowState: () => null,
    getSessionStepsCache: () => null,
    setSessionStepsCache: () => {},
    mergeVoiceItemsIntoWebRenderItems: (x) => x,
    groupSteps: () => [{ id: "srv-user-1", type: "user" }],
    setTimeout: () => 1,
    clearTimeout: () => {},
    Map,
    Array,
    Object,
    Date,
    Math,
  };
  vm.createContext(optCtx);
  vm.runInContext(optSlice, optCtx, { filename: "web/js/chat.js#opt-slice" });

  // 2a. Normal send confirmation inside renderMessages revokes optimistic image blob URL
  optCtx.window.recordPendingOptimisticSend("cid-opt", {
    id: "temp-1",
    preSendUserCount: 0,
    sentAt: Date.now(),
    images: [{ previewUrl: "blob:https://app/confirm-img" }],
  });
  optCtx.renderMessages([{ type: "CORTEX_STEP_TYPE_USER_INPUT" }], false);
  assert.deepEqual(revokedUrls, ["blob:https://app/confirm-img"], "confirming optimistic send in renderMessages must revoke its blob URL");

  // 2b. clearPendingOptimisticSend with { revokeBlobs: false } preserves blob URL for composer restore
  revokedUrls.length = 0;
  optCtx.window.recordPendingOptimisticSend("cid-opt", {
    id: "temp-2",
    preSendUserCount: 1,
    sentAt: Date.now(),
    images: [{ previewUrl: "blob:https://app/restore-img" }],
  });
  optCtx.window.clearPendingOptimisticSend("cid-opt", "temp-2", { revokeBlobs: false });
  assert.deepEqual(revokedUrls, [], "clearPendingOptimisticSend({ revokeBlobs: false }) must preserve blob URL when restoring to composer");

  // 2c. actions.js sendMessage catch path behavioral check: restore keeps blob URL; navigated-away revokes blobs
  const sendStart = actionsSrc.indexOf("async function sendMessage(");
  const sendEnd = actionsSrc.indexOf("async function handleDismissProceed()", sendStart);
  assert.ok(sendStart > 0 && sendEnd > sendStart);
  const sendSlice = actionsSrc.slice(sendStart, sendEnd);

  const runFailedSend = async ({ switchAway }) => {
    const localRevoked = [];
    const inputEl = { value: "hello", style: { height: "" }, dispatchEvent: () => {} };
    const streamMock = { insertAdjacentHTML: () => {}, scrollHeight: 0, scrollTop: 0 };
    const actCtx = {
      window: {
        recordPendingOptimisticSend: optCtx.window.recordPendingOptimisticSend,
        clearPendingOptimisticSend: (cid, id, opts) => {
          // Delegate to real chat.js clearPendingOptimisticSend wired to localRevoked
          optCtx.revokeMediaBlobUrl = (u) => localRevoked.push(u);
          optCtx.window.clearPendingOptimisticSend(cid, id, opts);
        },
        MgyDialog: { alert: () => {} },
      },
      document: {
        getElementById: (id) => (id === "chat-input" ? inputEl : id === "messages-stream" ? streamMock : null),
      },
      Event: class { constructor(t) { this.type = t; } },
      activeCascadeId: "cid-send",
      activeDraftSession: null,
      activeModel: "m1",
      isSendingMessage: false,
      pendingImages: [{ id: "img-1", name: "a.png", mimeType: "image/png", base64Data: "AA==", previewUrl: "blob:https://app/send-img" }],
      pendingAttachments: [{ id: "att-1", name: "v.mp4", previewUrl: "blob:https://app/send-vid" }],
      slashSelected: [],
      currentCanProceed: false,
      currentTrajectories: { "cid-send": { status: "IDLE" } },
      sessionStepsCache: {},
      activeWs: null,
      draftDebounceTimer: 0,
      autoFollowStream: false,
      userIsNearBottom: false,
      LocalQueueManager: { isQueueModeActive: () => false, queue: [] },
      DraftManager: { clear: () => {}, get: () => "", set: () => {} },
      triggerHaptic: () => {},
      clearTimeout: () => {},
      setTimeout: () => 1,
      armPostSendStopGuard: () => {},
      clearPostSendStopGuard: () => {},
      isCascadeRunning: () => false,
      renderImagePreviews: () => {},
      clearSelectedSlash: () => {},
      updateProceedButton: () => {},
      updateContinueButton: () => {},
      updateChatControls: () => {},
      buildSendItems: (txt) => [{ text: txt }],
      slashDisplayText: (txt) => txt,
      partitionMediaAndAttachmentsForSend: () => ({ mediaPayload: [{ data: "AA==" }], mediaAttachmentIds: [], attachmentRefs: [] }),
      escapeHtml: (s) => String(s ?? ""),
      isSendTimeoutOrDispatchedError: () => false,
      revokeMediaBlobUrl: (u) => localRevoked.push(u),
      sendUserCascadeMessageWithCloudFallback: async () => {
        if (switchAway) actCtx.activeCascadeId = "cid-other";
        throw new Error("network boom");
      },
      Math,
      Date,
      Array,
      Object,
      String,
      Boolean,
      Error,
      console,
    };
    vm.createContext(actCtx);
    vm.runInContext(sendSlice, actCtx, { filename: "web/js/actions.js#send-slice" });
    const ok = await actCtx.sendMessage();
    assert.equal(ok, false);
    return { localRevoked, pendingImages: actCtx.pendingImages, pendingAttachments: actCtx.pendingAttachments };
  };

  // Same conversation on send error -> restored into composer, blob URLs MUST NOT be revoked!
  const sameRes = await runFailedSend({ switchAway: false });
  assert.equal(sameRes.pendingImages.length, 1);
  assert.equal(sameRes.pendingImages[0].previewUrl, "blob:https://app/send-img");
  assert.deepEqual(sameRes.localRevoked, [], "restoring failed send to composer must preserve image/attachment blob URLs");

  // Navigated away before send failed -> NOT restored into composer, BOTH image and attachment blob URLs MUST be revoked!
  const awayRes = await runFailedSend({ switchAway: true });
  assert.equal(awayRes.pendingImages.length, 0);
  assert.ok(awayRes.localRevoked.includes("blob:https://app/send-img"), "failed send after switching chats must revoke image blob URL");
  assert.ok(awayRes.localRevoked.includes("blob:https://app/send-vid"), "failed send after switching chats must revoke attachment blob URL");
});

test("AUDIT-SEC-07 (Behavioral): e2ee.js pins gateway pubkey across handoff/portal/autoHeal and guards ?reauth=1 against untrusted referrers", async () => {
  const e2eeSrc = readWeb("js", "e2ee.js");
  const keyB64 = Buffer.from(webcrypto.getRandomValues(new Uint8Array(32))).toString("base64");
  const pubKeyA = Buffer.from(webcrypto.getRandomValues(new Uint8Array(65))).toString("base64");
  const pubKeyB = Buffer.from(webcrypto.getRandomValues(new Uint8Array(65))).toString("base64");

  const runE2EE = ({
    href = "https://r-deadbeef.node1.multigravity.app/",
    referrer = "",
    storageInit = [],
    sessionInit = [],
    fetchImpl = async () => new Response("{}", { status: 200 }),
  } = {}) => {
    const parsedUrl = new URL(href);
    const ls = new Map(storageInit);
    const ss = new Map(sessionInit);
    const redirects = [];
    const historyCalls = [];
    class FakeWS {
      static CONNECTING = 0;
      static OPEN = 1;
      static CLOSING = 2;
      static CLOSED = 3;
      constructor(u) {
        this.url = u;
        this.readyState = FakeWS.CONNECTING;
        wsCalls.push(this);
      }
      addEventListener() {}
      close() { this.readyState = FakeWS.CLOSED; }
      send() {}
    }
    const wsCalls = [];
    const loc = {
      href: parsedUrl.href,
      origin: parsedUrl.origin,
      protocol: parsedUrl.protocol,
      host: parsedUrl.host,
      hostname: parsedUrl.hostname,
      pathname: parsedUrl.pathname,
      search: parsedUrl.search,
      hash: parsedUrl.hash,
      replace: (u) => { redirects.push(String(u)); },
    };
    const ctx = {
      window: null,
      self: null,
      location: loc,
      document: { referrer },
      history: { replaceState: (_s, _t, u) => { historyCalls.push(String(u)); } },
      localStorage: {
        getItem: (k) => (ls.has(k) ? ls.get(k) : null),
        setItem: (k, v) => { ls.set(k, String(v)); },
        removeItem: (k) => { ls.delete(k); },
      },
      sessionStorage: {
        getItem: (k) => (ss.has(k) ? ss.get(k) : null),
        setItem: (k, v) => { ss.set(k, String(v)); },
        removeItem: (k) => { ss.delete(k); },
      },
      navigator: {},
      crypto: webcrypto,
      fetch: fetchImpl,
      WebSocket: FakeWS,
      Headers,
      Request,
      Response,
      URL,
      URLSearchParams,
      TextEncoder,
      TextDecoder,
      AbortController,
      Event,
      EventTarget,
      MessageEvent,
      Uint8Array,
      ArrayBuffer,
      DataView,
      Promise,
      Map,
      Set,
      Object,
      Array,
      String,
      Number,
      Boolean,
      RegExp,
      Math,
      Date,
      Error,
      TypeError,
      JSON,
      atob: (s) => Buffer.from(s, "base64").toString("binary"),
      btoa: (s) => Buffer.from(s, "binary").toString("base64"),
      setTimeout: (fn, ms) => {
        const t = setTimeout(fn, ms);
        if (t && typeof t.unref === "function") t.unref();
        return t;
      },
      clearTimeout,
      console,
    };
    ctx.window = ctx;
    ctx.self = ctx;
    vm.createContext(ctx);
    vm.runInContext(e2eeSrc, ctx, { filename: "web/js/e2ee.js#sec07" });
    return { ctx, ls, ss, redirects, historyCalls, wsCalls };
  };

  // 1. Untrusted external referrer with ?reauth=1 MUST NOT wipe stored E2EE credentials
  const extReauth = runE2EE({
    href: "https://r-deadbeef.node1.multigravity.app/?reauth=1",
    referrer: "https://evil.example/phish",
    storageInit: [
      ["agy_e2ee_device_id", "dev1"],
      ["agy_e2ee_key_b64", keyB64],
      ["agy_e2ee_bearer", "tok1"],
      ["agy_e2ee_pinned_pub", pubKeyA],
    ],
  });
  assert.equal(extReauth.ls.get("agy_e2ee_device_id"), "dev1", "untrusted ?reauth=1 referrer must not wipe device_id");
  assert.equal(extReauth.ls.get("agy_e2ee_pinned_pub"), pubKeyA, "untrusted ?reauth=1 referrer must not wipe pinned pubkey");

  // 2. Trusted same-SID official portal referrer with ?reauth=1 MUST wipe creds + pinned pubkey AND ignore #mgy_handoff=
  const handoffPayload = Buffer.from(JSON.stringify({ d: "dev-inj", k: keyB64, b: "tok-inj", s: "deadbeef", g: pubKeyB })).toString("base64url");
  const trustedReauth = runE2EE({
    href: `https://r-deadbeef.node1.multigravity.app/?reauth=1#mgy_handoff=${handoffPayload}`,
    referrer: "https://deadbeef.multigravity.app/",
    storageInit: [
      ["agy_e2ee_device_id", "dev1"],
      ["agy_e2ee_key_b64", keyB64],
      ["agy_e2ee_bearer", "tok1"],
      ["agy_e2ee_pinned_pub", pubKeyA],
      ["agy_e2ee_gw_pub", pubKeyA],
    ],
  });
  assert.equal(trustedReauth.ls.has("agy_e2ee_device_id"), false, "trusted portal ?reauth=1 must clear stored creds");
  assert.equal(trustedReauth.ls.has("agy_e2ee_pinned_pub"), false, "trusted portal ?reauth=1 must clear pinned pubkey");
  assert.equal(trustedReauth.ls.has("agy_e2ee_gw_pub"), false, "trusted portal ?reauth=1 must clear legacy gw pubkey");

  // 3. Handoff fragment persists g -> agy_e2ee_pinned_pub and syncCredsToPortal forwards g
  const validHandoff = Buffer.from(JSON.stringify({ d: "dev2", k: keyB64, b: "tok2", s: "deadbeef", g: pubKeyA, p: "https://deadbeef.multigravity.app" })).toString("base64url");
  const absorbed = runE2EE({
    href: `https://r-deadbeef.node1.multigravity.app/#mgy_handoff=${validHandoff}`,
  });
  assert.equal(absorbed.ls.get("agy_e2ee_pinned_pub"), pubKeyA, "absorbHandoffFragment must store parsed.g into agy_e2ee_pinned_pub");
  assert.equal(absorbed.redirects.length, 1, "syncCredsToPortal should redirect to portal on first sync");
  const syncedHash = absorbed.redirects[0].split("#mgy_handoff=")[1] || "";
  const syncedObj = JSON.parse(Buffer.from(syncedHash, "base64url").toString("utf8"));
  assert.equal(syncedObj.g, pubKeyA, "syncCredsToPortal must include g pinned pubkey in handoff payload");

  // 4. autoHealOnOffline verifies peer /healthz e2ee_pub against pinned pubkey:
  //    rejects mismatched peer (node2) and redirects to verified peer (node3) WITH #mgy_handoff= containing g.
  const pinnedHeal = runE2EE({
    href: "https://r-deadbeef.node1.multigravity.app/chat",
    storageInit: [
      ["agy_e2ee_device_id", "dev-heal"],
      ["agy_e2ee_key_b64", keyB64],
      ["agy_e2ee_bearer", "tok-heal"],
      ["agy_e2ee_portal_synced", "dev-heal"],
      ["agy_e2ee_pinned_pub", pubKeyA],
    ],
    sessionInit: [["mgy_portal_sync_tried", "dev-heal"]],
    fetchImpl: async (url) => {
      const u = String(url);
      if (u.endsWith("/api/relay/pool")) {
        return new Response(JSON.stringify({
          nodes: [
            { host_template: "r-{sid}.evil-node.multigravity.app" },
            { host_template: "r-{sid}.good-node.multigravity.app" },
          ],
        }), { status: 200 });
      }
      if (u.includes("evil-node") && u.endsWith("/healthz")) {
        return new Response(JSON.stringify({ status: "ok", e2ee_pub: pubKeyB }), { status: 200 });
      }
      if (u.includes("good-node") && u.endsWith("/healthz")) {
        return new Response(JSON.stringify({ status: "ok", e2ee_pub: pubKeyA }), { status: 200 });
      }
      if (u.endsWith("/api/v1/e2ee/rpc")) {
        return new Response(JSON.stringify({ error: "gateway_offline" }), { status: 503 });
      }
      return new Response("{}", { status: 200 });
    },
  });
  await pinnedHeal.ctx.fetch("/api/v1/status").catch(() => {});
  await new Promise((r) => setTimeout(r, 30));
  assert.equal(pinnedHeal.redirects.length, 1, "autoHealOnOffline should redirect to verified peer");
  assert.ok(pinnedHeal.redirects[0].startsWith("https://r-deadbeef.good-node.multigravity.app/chat#mgy_handoff="), "must reject mismatched peer and pick pinned-matching peer");
  const healObj = JSON.parse(Buffer.from(pinnedHeal.redirects[0].split("#mgy_handoff=")[1], "base64url").toString("utf8"));
  assert.equal(healObj.g, pubKeyA);

  // 5. autoHealOnOffline with UNPINNED legacy creds fails closed: bounces via portal WITHOUT #mgy_handoff=
  const unpinnedHeal = runE2EE({
    href: "https://r-deadbeef.node1.multigravity.app/chat",
    storageInit: [
      ["agy_e2ee_device_id", "dev-legacy"],
      ["agy_e2ee_key_b64", keyB64],
      ["agy_e2ee_bearer", "tok-legacy"],
      ["agy_e2ee_portal_synced", "dev-legacy"],
    ],
    sessionInit: [["mgy_portal_sync_tried", "dev-legacy"]],
    fetchImpl: async (url) => {
      const u = String(url);
      if (u.endsWith("/api/relay/pool")) {
        return new Response(JSON.stringify({
          nodes: [{ host_template: "r-{sid}.node2.multigravity.app" }],
        }), { status: 200 });
      }
      if (u.includes("node2") && u.endsWith("/healthz")) {
        return new Response(JSON.stringify({ status: "ok", e2ee_pub: pubKeyB }), { status: 200 });
      }
      if (u.endsWith("/api/v1/e2ee/rpc")) {
        return new Response(JSON.stringify({ error: "gateway_offline" }), { status: 503 });
      }
      return new Response("{}", { status: 200 });
    },
  });
  await unpinnedHeal.ctx.fetch("/api/v1/status").catch(() => {});
  await new Promise((r) => setTimeout(r, 30));
  assert.equal(unpinnedHeal.redirects.length, 1);
  assert.ok(unpinnedHeal.redirects[0].startsWith("https://deadbeef.multigravity.app/?next="), "unpinned autoHeal must bounce through portal");
  assert.equal(unpinnedHeal.redirects[0].includes("#mgy_handoff="), false, "unpinned autoHeal must never expose credentials in #mgy_handoff=");
});

test("AUDIT-SEC-08 (Behavioral): media.js gates mgy:embed-quote-add by userActivation + cascadeId, caps CSS recursion, and drops stale embed loads", async () => {
  const mediaSrc = readWeb("js", "media.js");
  const msgListeners = [];
  const addedQuotes = [];
  let userActive = false;
  let curCid = "cid-active";
  let cardCid = "cid-active";
  const frameWin = { postMessage: () => {} };
  const cardEl = {
    isConnected: true,
    classList: { contains: (c) => c === "agent-embed-card" },
    getAttribute: (k) => (k === "data-cascade-id" ? cardCid : null),
    setAttribute: () => {},
    querySelector: () => frameEl,
  };
  const frameEl = {
    isConnected: true,
    contentWindow: frameWin,
    closest: (sel) => (sel === ".agent-embed-card" ? cardEl : null),
  };

  let resolveFetch1;
  let resolveFetch2;
  let fetchCount = 0;
  const renderedHtmls = [];

  const ctx = {
    window: {
      location: { origin: "https://app.example.com" },
      addEventListener: (ev, fn) => { if (ev === "message") msgListeners.push(fn); },
      matchMedia: () => ({ matches: false }),
      isWebDarkTheme: () => false,
      buildAntigravityThemedHtml: (html) => html,
      renderSandboxedHtmlInFrame: (_f, html) => { renderedHtmls.push(html); },
      Phase3: { addQuote: (txt) => { addedQuotes.push(txt); } },
      showToast: () => {},
    },
    location: { origin: "https://app.example.com", host: "app.example.com", href: "https://app.example.com/" },
    navigator: {
      get userActivation() { return { isActive: userActive }; },
    },
    document: {
      documentElement: { getAttribute: () => "", classList: { contains: () => false } },
      querySelectorAll: (sel) => (sel.includes("agent-embed-frame") ? [frameEl] : []),
      getElementById: () => null,
      querySelector: () => null,
    },
    fetch: () => {
      fetchCount++;
      return new Promise((res) => {
        if (fetchCount === 1) resolveFetch1 = res;
        else resolveFetch2 = res;
      });
    },
    get activeCascadeId() { return curCid; },
    escapeHtml: (s) => String(s ?? ""),
    URL,
    URLSearchParams,
    Map,
    Set,
    Object,
    Array,
    String,
    Number,
    Boolean,
    RegExp,
    Math,
    Date,
    Promise,
    setTimeout,
    clearTimeout,
    console,
  };
  vm.createContext(ctx);
  vm.runInContext(mediaSrc, ctx, { filename: "web/js/media.js#sec08" });

  const quoteListener = msgListeners.find((fn) => String(fn).includes("mgy:embed-quote-add"));
  assert.ok(typeof quoteListener === "function", "expected mgy:embed-quote-add listener");

  // 1. Without user gesture -> rejected
  userActive = false;
  quoteListener({ origin: "null", source: frameWin, data: { type: "mgy:embed-quote-add", text: "injected" } });
  assert.deepEqual(addedQuotes, [], "mgy:embed-quote-add without userActivation must be ignored");

  // 2. With user gesture but stale/mismatched conversation card -> rejected
  userActive = true;
  cardCid = "cid-other";
  quoteListener({ origin: "null", source: frameWin, data: { type: "mgy:embed-quote-add", text: "wrong-chat" } });
  assert.deepEqual(addedQuotes, [], "mgy:embed-quote-add from mismatched cascade card must be ignored");

  // 3. With user gesture AND matching active conversation -> accepted
  cardCid = "cid-active";
  quoteListener({ origin: "null", source: frameWin, data: { type: "mgy:embed-quote-add", text: "valid quote" } });
  assert.deepEqual(addedQuotes, ["valid quote"]);

  // 4. Deeply nested @media rules in scopeSvgCssBlock terminate cleanly without stack overflow
  const deepCss = "@media all {".repeat(30) + "rect { fill: red; }" + "}".repeat(30);
  const scoped = ctx.scopeSvgCssBlock(deepCss, "mgy-svg-1");
  assert.equal(typeof scoped, "string");
  assert.equal(scoped.includes("fill: red"), false, "rules nested past depth cap must be truncated safely");

  // 5. loadAgentEmbedContent ignores stale fetch response when a newer load ran for the same card
  ctx.window.buildAntigravityThemedHtml = (html) => html;
  ctx.window.renderSandboxedHtmlInFrame = (_f, html) => { renderedHtmls.push(html); };
  ctx.window.loadAgentEmbedContent(cardEl, "file:///embed1.html", true);
  ctx.window.loadAgentEmbedContent(cardEl, "file:///embed2.html", true);
  resolveFetch2({ ok: true, json: async () => ({ content: "<p>SECOND</p>" }) });
  await new Promise((r) => setTimeout(r, 10));
  resolveFetch1({ ok: true, json: async () => ({ content: "<p>FIRST-STALE</p>" }) });
  await new Promise((r) => setTimeout(r, 10));
  assert.deepEqual(renderedHtmls, ["<p>SECOND</p>"], "stale loadAgentEmbedContent response must not overwrite newer embed render");
});

test("AUDIT-SEC-09 & BUG (Behavioral): v233.js rejects cross-origin media preview iframes and drops stale trust/btw-status responses", async () => {
  const v233Src = readWeb("js", "v233.js");
  let fetchCalls = [];
  const resolvers = new Map();
  const makeClassList = (initial = []) => {
    const s = new Set(initial);
    return {
      add: (...c) => c.forEach((x) => s.add(x)),
      remove: (...c) => c.forEach((x) => s.delete(x)),
      toggle: (x, f) => (f === undefined ? (s.has(x) ? (s.delete(x), false) : (s.add(x), true)) : (f ? (s.add(x), true) : (s.delete(x), false))),
      contains: (x) => s.has(x),
    };
  };
  const trustBanner = { classList: makeClassList(["hidden"]) };
  const trustDesc = { textContent: "" };
  const dlgMedia = { open: false, showModal() { this.open = true; }, close() { this.open = false; }, addEventListener() {} };
  const mediaBody = { innerHTML: "", querySelector: () => null };
  const btwOverlay = {
    id: "sheet-btw-status",
    classList: makeClassList(["hidden"]),
    setAttribute() {},
    addEventListener() {},
    querySelector(sel) {
      if (sel === "#btw-status-body") return btwBody;
      return null;
    },
  };
  const btwBody = { innerHTML: "", querySelector: () => null };
  const byId = new Map([
    ["workspace-trust-banner", trustBanner],
    ["wtb-workspace-path", trustDesc],
    ["dialog-media-preview", dlgMedia],
    ["media-dialog-body", mediaBody],
    ["sheet-btw-status", btwOverlay],
  ]);

  let activeCid = "cid-A";
  const ctx = {
    window: {
      location: { origin: "https://app.example.com" },
      isRelayOrigin: () => false,
      resolveMediaRawUrl: (u) => u,
    },
    get activeCascadeId() { return activeCid; },
    document: {
      readyState: "loading",
      addEventListener() {},
      getElementById: (id) => byId.get(id) || null,
      createElement: () => btwOverlay,
      body: { appendChild() {} },
    },
    fetch: (url) => {
      fetchCalls.push(String(url));
      return new Promise((res) => resolvers.set(String(url), res));
    },
    isSafeURL: () => true,
    URL,
    URLSearchParams,
    encodeURIComponent,
    decodeURIComponent,
    Map,
    Set,
    Array,
    String,
    Number,
    Boolean,
    Promise,
    Object,
    console,
  };
  vm.runInNewContext(v233Src, ctx, { filename: "web/js/v233.js#sec09" });

  // 1. Cross-origin PDF link must NOT open in unsandboxed preview iframe
  const opened = ctx.window.V233.openMediaPreviewModal("https://evil.example/payload.pdf", "payload.pdf");
  assert.equal(opened, false, "cross-origin PDF URL must be declined by openMediaPreviewModal");
  assert.equal(dlgMedia.open, false);

  // 2. Stale workspace trust check for cid-A must NOT pop up banner after switching to cid-B (trusted)
  const pTrustA = ctx.window.V233.checkWorkspaceTrust("cid-A", "file:///untrusted-a");
  activeCid = "cid-B";
  const pTrustB = ctx.window.V233.checkWorkspaceTrust("cid-B", "file:///trusted-b");
  resolvers.get("/gateway/projects/trust?cascadeId=cid-B&workspaceUri=file%3A%2F%2F%2Ftrusted-b")({
    ok: true,
    json: async () => ({ ok: true, isProjectTrusted: true }),
  });
  await pTrustB;
  assert.equal(trustBanner.classList.contains("hidden"), true);
  resolvers.get("/gateway/projects/trust?cascadeId=cid-A&workspaceUri=file%3A%2F%2F%2Funtrusted-a")({
    ok: true,
    json: async () => ({ ok: true, isProjectTrusted: false, projectId: "proj-a" }),
  });
  await pTrustA;
  assert.equal(trustBanner.classList.contains("hidden"), true, "stale untrusted response for cid-A must not show banner on cid-B");

  // 3. Stale openBtwStatusDrawer response must NOT overwrite newer branch
  const pBtw1 = ctx.window.V233.openBtwStatusDrawer("side-1");
  const pBtw2 = ctx.window.V233.openBtwStatusDrawer("side-2");
  resolvers.get("/gateway/btw/status?cascadeId=side-2")({
    ok: true,
    json: async () => ({ answer: "ANSWER-TWO" }),
  });
  await pBtw2;
  assert.ok(btwBody.innerHTML.includes("ANSWER-TWO"));
  resolvers.get("/gateway/btw/status?cascadeId=side-1")({
    ok: true,
    json: async () => ({ answer: "ANSWER-ONE-STALE" }),
  });
  await pBtw1;
  assert.ok(btwBody.innerHTML.includes("ANSWER-TWO"), "stale /gateway/btw/status must not clobber newer drawer");
  assert.equal(btwBody.innerHTML.includes("ANSWER-ONE-STALE"), false);
});

test("AUDIT-BUG-08 (Behavioral): i18n.js blocks Object.prototype lookup & $-expansion, and e2ee.js mux clears sockPromise on open", async () => {
  // 1. i18n.js null-prototype dictionary and $-safe replacements
  const i18nSrc = readWeb("js", "i18n.js");
  const i18nCtx = {
    window: {},
    localStorage: { getItem: () => "en", setItem: () => {}, removeItem: () => {} },
    navigator: { language: "en-US", languages: ["en-US"] },
    document: undefined,
    Map,
    Set,
    Object,
    Array,
    String,
    Number,
    Boolean,
    RegExp,
    Promise,
    console,
  };
  i18nCtx.window = i18nCtx;
  vm.runInNewContext(i18nSrc, i18nCtx, { filename: "web/js/i18n.js#bug08" });
  const I18n = i18nCtx.window.I18n;
  I18n.registerPack("en", {
    dict: { "价格": "Cost $& $$ $'" },
    rules: [["^总额\\s+(.+)$", "Total $1"]],
  });
  await I18n.setLanguage("en");
  assert.equal(I18n.t("Total {amt}", { amt: "$& $$ $'" }), "Total $& $$ $'", "t() params must not expand $ replacement patterns");
  assert.equal(I18n.t("  价格  "), "  Cost $& $$ $'  ", "trimmed dict replacement must not expand $ patterns");
  assert.equal(I18n.t("  总额 $&  "), "  Total $&  ", "regex rule replacement must not expand $ patterns on outer replace");
  assert.equal(I18n.t("constructor"), "constructor", "Object.prototype property names must not be corrupted by dict lookup");

  // Verify translateDOM explicit data-i18n="constructor" does not hit Object.prototype.constructor
  const el = {
    nodeType: 1,
    tagName: "SPAN",
    textContent: "constructor",
    getAttribute: (a) => (a === "data-i18n" ? "constructor" : null),
    setAttribute() {},
    querySelectorAll: () => [],
  };
  i18nCtx.Node = { ELEMENT_NODE: 1, TEXT_NODE: 3 };
  i18nCtx.document = { body: el };
  I18n.translateDOM(el, true);
  assert.equal(el.textContent, "constructor", "data-i18n='constructor' must not resolve to Object.prototype.constructor");

  // 2. e2ee.js sidecar mux connect() clears sockPromise on ws.onopen so CLOSING socket opens a fresh WS
  const e2eeSrc = readWeb("js", "e2ee.js");
  assert.match(e2eeSrc, /ws\.onopen\s*=\s*\(\)\s*=>\s*\{[\s\S]*?if\s*\(this\.sockPromise\s*===\s*p\)\s*this\.sockPromise\s*=\s*null;/);
  assert.match(e2eeSrc, /this\._aesPromise\s*=\s*getActiveAesKey\(creds\.keyB64\);\s*this\._aesPromise\.catch\(\(\)\s*=>\s*\{\}\);/);
});

test("AUDIT-BUG-09 (Behavioral): cross-chat & media lifecycle races fixed across turn_outline, revert_sheet, scan, composer_extras, hub_devices, swarm, browser_alerts, sw", async () => {
  // 1. turn_outline.js snapshots targetCid before fetch so switching chats never poisons new chat's chapters cache
  const outlineSrc = readWeb("js", "shared", "turn_outline.js");
  let resolveChap;
  let listHtml = "";
  const listEl = {
    get innerHTML() { return listHtml; },
    set innerHTML(v) { listHtml = String(v); },
    querySelectorAll: () => [],
  };
  const sheetHidden = new Set(["hidden"]);
  const outlineOverlay = {
    id: "sheet-turn-outline",
    className: "",
    innerHTML: "",
    classList: {
      add: (c) => sheetHidden.add(c),
      remove: (c) => sheetHidden.delete(c),
      contains: (c) => sheetHidden.has(c),
    },
    setAttribute() {},
    addEventListener() {},
    querySelector: () => null,
  };
  const fetchBodies = [];
  const outlineCtx = {
    window: { addEventListener: () => {} },
    document: {
      readyState: "loading",
      getElementById: (id) => (id === "sheet-turn-outline" ? outlineOverlay : id === "mgy-outline-list" ? listEl : null),
      querySelector: () => null,
      addEventListener: () => {},
      createElement: () => ({ id: "", textContent: "" }),
      head: { appendChild: () => {} },
      body: { appendChild: () => {} },
    },
    fetch: (_u, opts) => {
      fetchBodies.push(JSON.parse(opts.body));
      return new Promise((r) => { resolveChap = r; });
    },
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Promise,
    console,
  };
  vm.runInNewContext(outlineSrc, outlineCtx, { filename: "web/js/shared/turn_outline.js#bug09" });
  const turnsA = [
    { turnNumber: 1, stepIndex: 0, prompt: "a1" },
    { turnNumber: 2, stepIndex: 2, prompt: "a2" },
    { turnNumber: 3, stepIndex: 4, prompt: "a3" },
  ];
  const turnsB = [
    { turnNumber: 1, stepIndex: 0, prompt: "b1" },
    { turnNumber: 2, stepIndex: 2, prompt: "b2" },
    { turnNumber: 3, stepIndex: 4, prompt: "b3" },
  ];
  outlineCtx.window.MgyTurnOutline.update("cid-A", { turns: turnsA });
  outlineCtx.window.MgyTurnOutline.openSheet();
  assert.equal(fetchBodies[0]?.cascadeId, "cid-A");
  // Switch to cid-B before cid-A's chapters response resolves
  outlineCtx.window.MgyTurnOutline.update("cid-B", { turns: turnsB });
  resolveChap({ ok: true, json: async () => ({ chapters: ["Chapter From A"] }) });
  await new Promise((r) => setTimeout(r, 15));
  assert.equal(listHtml.includes("Chapter From A"), false, "stale chapters for cid-A must not render under cid-B");
  // Opening sheet on cid-B must fetch cid-B's own chapters (not read poisoned cid-A cache!)
  outlineCtx.fetch = (_u, opts) => {
    fetchBodies.push(JSON.parse(opts.body));
    return Promise.resolve({ ok: true, json: async () => ({ chapters: ["Chapter From B"] }) });
  };
  outlineCtx.window.MgyTurnOutline.openSheet();
  await new Promise((r) => setTimeout(r, 15));
  assert.equal(fetchBodies[1]?.cascadeId, "cid-B", "cid-B must fetch its own chapters instead of poisoned cache");
  assert.ok(listHtml.includes("Chapter From B"), "cid-B sheet must render its own chapters");

  // 2. scan.js stops getUserMedia tracks if scanner closes before permission resolves
  const scanSrc = readWeb("js", "scan.js");
  let resolveGum;
  let tracksStopped = 0;
  const fakeTrack = { stop: () => { tracksStopped++; } };
  const scanOverlay = {
    _hidden: false,
    classList: {
      add: (c) => { if (c === "hidden") scanOverlay._hidden = true; },
      remove: (c) => { if (c === "hidden") scanOverlay._hidden = false; },
      contains: (c) => (c === "hidden" ? scanOverlay._hidden : false),
      toggle: () => {},
    },
  };
  const scanCtx = {
    window: { isSecureContext: true, addEventListener: () => {} },
    navigator: { mediaDevices: { getUserMedia: () => new Promise((r) => { resolveGum = r; }) } },
    document: {
      hidden: false,
      addEventListener: () => {},
      getElementById: (id) => (id === "scan-overlay" ? scanOverlay : id === "scan-video" ? { srcObject: null, play: async () => {} } : null),
    },
    setTimeout,
    clearTimeout,
    Promise,
    String,
    Number,
    Boolean,
    console,
  };
  vm.createContext(scanCtx);
  vm.runInContext(scanSrc, scanCtx, { filename: "web/js/scan.js#bug09" });
  const startP = scanCtx.startLiveCamera();
  scanCtx.closePairingScan();
  resolveGum({ getTracks: () => [fakeTrack] });
  const okCam = await startP;
  assert.equal(okCam, false);
  assert.equal(tracksStopped, 1, "camera stream resolving after closePairingScan must immediately stop all tracks");

  // 3. composer_extras.js stops getUserMedia tracks if cancelled while permission is pending
  const compSrc = readWeb("js", "shared", "composer_extras.js");
  let resolveMic;
  let micStopped = 0;
  let recorderCreated = false;
  const compCtx = {
    window: { showToast: () => {} },
    navigator: { mediaDevices: { getUserMedia: () => new Promise((r) => { resolveMic = r; }) } },
    MediaRecorder: class {
      constructor() { recorderCreated = true; }
      static isTypeSupported() { return true; }
    },
    document: {
      readyState: "loading",
      addEventListener: () => {},
      getElementById: () => null,
      querySelector: () => null,
      createElement: () => ({ id: "", textContent: "", style: {} }),
      head: { appendChild: () => {} },
    },
    Promise,
    String,
    Boolean,
    console,
  };
  vm.runInNewContext(compSrc, compCtx, { filename: "web/js/shared/composer_extras.js#bug09" });
  const recP = compCtx.window.MgyComposerExtras.startAudioClipRecording();
  compCtx.window.MgyComposerExtras.stopAudioClipRecording(true);
  resolveMic({ getTracks: () => [{ stop: () => { micStopped++; } }] });
  await recP;
  assert.equal(micStopped, 1, "cancelled audio clip recording must stop late getUserMedia tracks");
  assert.equal(recorderCreated, false, "cancelled audio clip must not construct MediaRecorder");

  // 4. hub_devices.js aborts add-node when user cancels 2nd prompt (returns null)
  const hubSrc = readWeb("js", "shared", "hub_devices.js");
  let hubPostCount = 0;
  let promptIdx = 0;
  const listenersBySel = new Map();
  const makeBtnStub = (sel) => ({
    addEventListener: (ev, fn) => { if (ev === "click") listenersBySel.set(sel, fn); },
    querySelectorAll: () => [],
    innerHTML: "",
  });
  const hubOverlay = {
    id: "",
    className: "",
    innerHTML: "",
    setAttribute: () => {},
    addEventListener: () => {},
    querySelector: (sel) => makeBtnStub(sel),
    querySelectorAll: () => [],
    remove: () => {},
  };
  const hubCtx = {
    window: {
      location: { origin: "http://127.0.0.1:9800" },
      showToast: () => {},
      MgyDialog: {
        prompt: async () => {
          promptIdx++;
          return promptIdx === 1 ? "http://192.168.1.20:9800" : null;
        },
      },
    },
    location: { origin: "http://127.0.0.1:9800" },
    document: {
      readyState: "loading",
      addEventListener: () => {},
      getElementById: () => null,
      querySelector: () => null,
      head: { appendChild: () => {} },
      body: { appendChild: () => {} },
      createElement: () => hubOverlay,
    },
    localStorage: { getItem: () => "[]", setItem: () => {} },
    fetch: async (u, opts) => {
      if (String(u) === "/gateway/hub/nodes" && opts?.method === "POST") hubPostCount++;
      return { ok: true, status: 200, json: async () => ({ enabled: true, nodes: [] }) };
    },
    URL,
    URLSearchParams,
    console,
  };
  vm.runInNewContext(hubSrc, hubCtx, { filename: "web/js/shared/hub_devices.js#bug09" });
  await hubCtx.window.MgyHubDevices.openHostsAndHubModal();
  const addNodeHandler = listenersBySel.get("#mgy-hub-add-node");
  assert.ok(typeof addNodeHandler === "function");
  await addNodeHandler();
  assert.equal(hubPostCount, 0, "cancelling 2nd prompt in Add Node must abort without POSTing /gateway/hub/nodes");

  // 5. Static/structural checks for revert_sheet, swarm, core, browser_alerts, and sw.js
  assert.match(readWeb("js", "shared", "revert_sheet.js"), /const stillSameChat = typeof activeCascadeId === "undefined" \|\| activeCascadeId === cascadeId;/);
  assert.match(readWeb("js", "swarm.js"), /const reqCascadeId = activeCascadeId;[\s\S]*?if \(reqCascadeId !== activeCascadeId\) return;/);
  assert.match(readWeb("js", "core.js"), /const sameScopeNow = getActiveDraftScopeKey\(\) === targetScopeKey;/);
  assert.match(readWeb("js", "shared", "browser_alerts.js"), /SAFE_ALERT_KINDS = new Set\(/);
  assert.match(readWeb("js", "shared", "browser_alerts.js"), /if \(state\.dedupMap\.size > 128\)/);
  assert.match(readWeb("sw.js"), /const safeAscii = valStr[\s\S]*?respHeaders\.set\(k, safeAscii\)/);
});

test("InteractionCard single-question fallback: renders and submits questions[0] options when top-level options is empty", async () => {
  const chatSrc = readWeb("js", "chat.js");
  let containerHtml = "";
  let containerHidden = true;
  const postedPayloads = [];
  const containerStub = {
    classList: {
      add: (c) => { if (c === "hidden") containerHidden = true; },
      remove: (c) => { if (c === "hidden") containerHidden = false; },
      contains: (c) => (c === "hidden" ? containerHidden : false),
    },
    get innerHTML() { return containerHtml; },
    set innerHTML(v) { containerHtml = String(v); },
    get firstElementChild() { return containerHtml ? {} : null; },
    querySelector: () => null,
    querySelectorAll: () => [],
  };
  const ctx = {
    window: { t: (s) => s, Phase3: {}, WorkbenchPrefs: {} },
    document: {
      getElementById: (id) => (id === "interaction-card-container" ? containerStub : null),
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener: () => {},
      documentElement: { dir: "ltr" },
    },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    location: { origin: "http://127.0.0.1:9800", protocol: "http:", host: "127.0.0.1:9800", href: "http://127.0.0.1:9800/" },
    activeCascadeId: "cid-single-q",
    activeWs: null,
    currentTrajectories: {},
    escapeHtml: (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c])),
    authHeaders: () => ({}),
    showToast: () => {},
    triggerHaptic: () => {},
    fetch: async (url, opts) => {
      if (String(url) === "/gateway/cascade/interaction") {
        postedPayloads.push(JSON.parse(opts.body));
        return { ok: true, status: 200, json: async () => ({ ok: true }) };
      }
      return { ok: true, status: 200, json: async () => ({}) };
    },
    URL,
    URLSearchParams,
    console,
    setTimeout: () => 0,
    clearTimeout: () => {},
    Map,
    Set,
    WeakMap,
    Array,
    Object,
    String,
    Number,
    Boolean,
    JSON,
    Math,
    Date,
    RegExp,
    Error,
    Promise,
  };
  vm.createContext(ctx);
  vm.runInContext(chatSrc, ctx, { filename: "web/js/chat.js#single-q-fallback" });
  ctx.loadChat = () => Promise.resolve();

  // Case 1: Single-select payload with empty top-level options and options inside questions[0]
  ctx.updatePendingInteraction({
    stepIndex: 7,
    type: "ask_question",
    options: [],
    questions: [
      {
        question: "Confirm Rollout Strategy",
        defaultOptionId: "canary",
        hasWriteIn: true,
        writeInLabel: "Custom rollout",
        writeInPlaceholder: "Describe rollout...",
        options: [
          { id: "canary", text: "Canary 10% first", scope: 2 },
          { id: "full", text: "Immediate 100%", scope: 1 },
        ],
      },
    ],
  }, true);

  assert.equal(containerHidden, false, "single-question interaction card must become visible");
  assert.match(containerHtml, /Confirm Rollout Strategy/, "must fall back to questions[0].question for title");
  assert.match(containerHtml, /data-opt-id="canary"/, "must render questions[0] option canary");
  assert.match(containerHtml, /data-opt-id="full"/, "must render questions[0] option full");
  assert.match(containerHtml, /data-opt-id="__write_in__"/, "must render write-in option from questions[0].hasWriteIn");
  assert.match(containerHtml, /Custom rollout/, "must use questions[0].writeInLabel");

  await ctx.handleInteractionSubmit(false);
  assert.equal(postedPayloads.length, 1);
  assert.equal(postedPayloads[0].optionId, "canary");
  assert.equal(postedPayloads[0].scope, 2);

  // Case 2: Single-question multi-select payload with empty top-level options
  ctx.updatePendingInteraction({
    stepIndex: 8,
    type: "ask_question",
    options: [],
    questions: [
      {
        question: "Select target environments",
        isMultiSelect: true,
        options: [
          { id: "staging", text: "Staging" },
          { id: "prod", text: "Production" },
        ],
      },
    ],
  }, true);
  vm.runInContext('singleMultiSelections = ["prod", "staging"];', ctx);
  await ctx.handleInteractionSubmit(false);
  assert.equal(postedPayloads.length, 2);
  assert.deepEqual(postedPayloads[1].questionResponses, [
    { questionIndex: 0, selectedOptionIds: ["staging", "prod"], writeInResponse: "", skipped: false },
  ]);
  assert.equal(postedPayloads[1].optionId, "staging");
});

test("PHASE2-BUG-05/07/10/11/12: nested <details>, narration fallback, guest_share_host race, hub modal dedup, and upload abort", async () => {
  // 1. #10: media.js renderMarkdown handles nested <details>, fenced </details>, inline backticks, and trailing text
  const mediaSrc = readWeb("js", "media.js");
  const mediaCtx = {
    window: { I18n: { t: (s) => s } },
    document: { createElement: () => ({ style: {} }) },
    location: { origin: "http://127.0.0.1:9800", protocol: "http:", host: "127.0.0.1:9800" },
    escapeHtml: (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c])),
    isSafeURL: (u) => !String(u).trim().toLowerCase().startsWith("javascript:"),
    activeCascadeId: "cid-md",
    URL,
    Map,
    Set,
    WeakMap,
    RegExp,
    String,
    Number,
    Array,
    Object,
    Math,
    JSON,
    setTimeout: () => 0,
    clearTimeout: () => {},
    console,
  };
  vm.runInNewContext(mediaSrc, mediaCtx, { filename: "web/js/media.js#details-test" });

  const nestedMd = [
    "<details>",
    "<summary>Outer</summary>",
    "<details>",
    "<summary>Inner</summary>",
    "Inner body",
    "</details>",
    "Outer tail",
    "</details> Trailing after close",
  ].join("\n");
  const nestedHtml = mediaCtx.renderMarkdown(nestedMd);
  assert.equal((nestedHtml.match(/<details class="md-details"/g) || []).length, 2, "must render both outer and inner <details>");
  assert.match(nestedHtml, /Inner body/);
  assert.match(nestedHtml, /Outer tail/);
  assert.match(nestedHtml, /Trailing after close/, "trailing text after closing </details> must not be dropped");

  const fencedMd = [
    "<details>",
    "<summary>Code</summary>",
    "```html",
    "</details>",
    "```",
    "Still inside details with `</details>` inline",
    "</details>",
  ].join("\n");
  const fencedHtml = mediaCtx.renderMarkdown(fencedMd);
  assert.equal((fencedHtml.match(/<details class="md-details"/g) || []).length, 1);
  assert.match(fencedHtml, /Still inside details/, "</details> inside fenced code block or inline code must not prematurely close <details>");

  // 2. #7: phase3.js narrateText falls back to speechSynthesis when audio.play() rejects (and stopDictation closes CONNECTING WS)
  const phase3Src = readWeb("js", "phase3.js");
  const spokenTexts = [];
  const revokedUrls = [];
  let wsClosed = false;
  let procDisconnected = false;
  let srcDisconnected = false;
  const p3Ctx = {
    window: { addEventListener: () => {}, isWebDarkTheme: () => true, I18n: { isZhHans: () => true } },
    document: { readyState: "loading", addEventListener: () => {}, getElementById: () => ({ classList: { remove: () => {}, add: () => {} }, textContent: "" }), querySelectorAll: () => [] },
    location: { origin: "https://app.example.com", host: "app.example.com", protocol: "https:" },
    navigator: { language: "zh-CN" },
    URL: { createObjectURL: () => "blob:narr-1", revokeObjectURL: (u) => revokedUrls.push(u) },
    Audio: class {
      constructor(u) { this.src = u; }
      play() { return Promise.reject(new Error("NotAllowedError")); }
      pause() {}
      removeAttribute() {}
    },
    SpeechSynthesisUtterance: class { constructor(txt) { this.text = txt; } },
    speechSynthesis: { cancel: () => {}, speak: (u) => spokenTexts.push(u.text) },
    fetch: async () => ({ ok: true, blob: async () => ({ size: 12 }) }),
    activeCascadeId: "cid-1",
    activeModel: "m1",
    showToast: () => {},
    Intl,
    URLSearchParams,
    encodeURIComponent,
    WeakMap,
    Map,
    Set,
    Date,
    Promise,
    console,
  };
  vm.runInNewContext(phase3Src, p3Ctx, { filename: "web/js/phase3.js#narr-fallback" });
  await p3Ctx.window.Phase3.narrateText("Fallback voice check");
  assert.deepEqual(spokenTexts, ["Fallback voice check"], "rejected audio.play() must fall back to speechSynthesis");
  assert.deepEqual(revokedUrls, ["blob:narr-1"], "failed Audio blob URL must still be revoked");

  // stopDictation closes CONNECTING (readyState === 0) WS immediately and disconnects retained audio nodes
  p3Ctx.window.Phase3.isDictating = true;
  p3Ctx.window.Phase3.dictateWs = { readyState: 0, close: () => { wsClosed = true; } };
  p3Ctx.window.Phase3._dictateAudioProc = { onaudioprocess: () => {}, disconnect: () => { procDisconnected = true; } };
  p3Ctx.window.Phase3._dictateAudioSource = { disconnect: () => { srcDisconnected = true; } };
  p3Ctx.window.Phase3.stopDictation();
  assert.equal(wsClosed, true, "stopDictation must immediately close a CONNECTING WebSocket");
  assert.equal(procDisconnected, true, "stopDictation must disconnect ScriptProcessorNode");
  assert.equal(srcDisconnected, true, "stopDictation must disconnect MediaStreamAudioSourceNode");

  // 3. #5: guest_share_host.js drops stale refreshForCascade and assigns stable #mgy-share-anchor-divider id
  const guestHostSrc = readWeb("js", "guest_share_host.js");
  const shareResolvers = [];
  const clearedIntervals = [];
  const barEl = { id: "mgy-guest-share-bar", className: "mgy-share-bar hidden", innerHTML: "", classList: { _s: new Set(["hidden"]), add(c) { this._s.add(c); }, remove(c) { this._s.delete(c); }, contains(c) { return this._s.has(c); } } };
  const targetRow = {
    parentNode: null,
    inserted: [],
  };
  const streamNode = {
    children: [targetRow],
    querySelector: (sel) => (sel === '.message-row[data-step-index="2"]' ? targetRow : null),
    querySelectorAll: () => [],
    insertBefore: (node) => { targetRow.inserted.push(node); },
  };
  targetRow.parentNode = streamNode;
  const hostCtx = {
    window: {},
    document: {
      head: { appendChild: () => {} },
      body: { appendChild: () => {} },
      getElementById: (id) => (id === "mgy-guest-share-bar" ? barEl : id === "messages-stream" ? streamNode : null),
      createElement: (tag) => ({ tag, id: "", className: "", innerHTML: "", style: {}, querySelector: () => null, remove: () => {} }),
    },
    activeCascadeId: "cid-B",
    fetch: () => new Promise((res) => shareResolvers.push(res)),
    setInterval: () => 42,
    clearInterval: (id) => clearedIntervals.push(id),
    setTimeout: () => 1,
    clearTimeout: () => {},
    encodeURIComponent,
    Math,
    Number,
    String,
    Boolean,
    Object,
    Date,
    Promise,
    console,
  };
  vm.runInNewContext(guestHostSrc, hostCtx, { filename: "web/js/guest_share_host.js#audit" });
  const pOldShare = hostCtx.window.GuestShareHost.refreshForCascade("cid-A");
  const pNewShare = hostCtx.window.GuestShareHost.refreshForCascade("cid-B");
  shareResolvers[1]({ ok: true, json: async () => ({ share: { share_id: "sh-B", cascade_id: "cid-B", from_step_index: 2, status: "active", remaining_seconds: 120 } }) });
  await pNewShare;
  shareResolvers[0]({ ok: true, json: async () => ({ share: { share_id: "sh-A", cascade_id: "cid-A", from_step_index: 0, status: "active", remaining_seconds: 60 } }) });
  await pOldShare;
  assert.equal(hostCtx.window.GuestShareHost.hasActiveShare("cid-B"), true, "stale refreshForCascade(cid-A) must not overwrite cid-B share");
  assert.equal(targetRow.inserted.at(-1)?.id, "mgy-share-anchor-divider", "anchor divider must use stable id #mgy-share-anchor-divider");
  hostCtx.window.GuestShareHost.reset();
  assert.equal(hostCtx.window.GuestShareHost.hasActiveShare("cid-B"), false);
  assert.ok(clearedIntervals.includes(42), "reset() must stop active countdown interval");

  // 4. #11: hub_devices.js deduplicates concurrent openHostsAndHubModal overlays
  const hubSrc = readWeb("js", "shared", "hub_devices.js");
  const hubFetchResolvers = [];
  const appendedModals = [];
  const hubCtx = {
    window: { location: { origin: "http://127.0.0.1:9800" }, showToast: () => {}, loadConversations: () => {} },
    location: { origin: "http://127.0.0.1:9800" },
    localStorage: { getItem: () => null, setItem: () => {} },
    document: {
      readyState: "loading",
      addEventListener: () => {},
      querySelector: () => null,
      head: { appendChild: () => {} },
      body: {
        appendChild: (el) => { appendedModals.push(el); },
      },
      getElementById: (id) => (id === "mgy-hub-modal-overlay" ? appendedModals.find((m) => !m._removed) || null : null),
      createElement: (tag) => ({
        tag,
        id: "",
        className: "",
        innerHTML: "",
        _removed: false,
        setAttribute: () => {},
        addEventListener: () => {},
        querySelector: () => ({ innerHTML: "", addEventListener: () => {}, onclick: null }),
        querySelectorAll: () => [],
        remove() { this._removed = true; },
      }),
    },
    fetch: () => new Promise((res) => hubFetchResolvers.push(res)),
    URL,
    URLSearchParams,
    encodeURIComponent,
    Array,
    Object,
    String,
    Number,
    Boolean,
    JSON,
    Promise,
    console,
  };
  vm.runInNewContext(hubSrc, hubCtx, { filename: "web/js/shared/hub_devices.js#dedup" });
  const m1 = hubCtx.window.MgyHubDevices.openHostsAndHubModal();
  const m2 = hubCtx.window.MgyHubDevices.openHostsAndHubModal();
  assert.equal(hubFetchResolvers.length, 2);
  hubFetchResolvers[0]({ ok: true, json: async () => ({ enabled: true, nodes: [] }) });
  hubFetchResolvers[1]({ ok: true, json: async () => ({ enabled: true, nodes: [] }) });
  await Promise.all([m1, m2]);
  assert.equal(appendedModals.filter((m) => !m._removed).length, 1, "concurrent openHostsAndHubModal must mount at most 1 overlay");

  // 5. #12: core.js removePendingAttachment & clearPendingMedia abort in-flight upload fetch without error toast
  const coreSrc = readWeb("js", "core.js");
  const uploadSignals = [];
  const coreToasts = [];
  const coreCtx = {
    window: { addEventListener: () => {}, MgyDraftsSync: null, V233: null },
    document: {
      addEventListener: () => {},
      getElementById: () => null,
      documentElement: { style: { setProperty: () => {} } },
    },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    location: { origin: "http://127.0.0.1:9800", protocol: "http:", host: "127.0.0.1:9800", href: "http://127.0.0.1:9800/" },
    fetch: (url, opts) => {
      if (url === "/api/v1/attachments") {
        uploadSignals.push(opts.signal);
        return new Promise((_res, rej) => {
          opts.signal?.addEventListener("abort", () => {
            const err = new Error("Aborted");
            err.name = "AbortError";
            rej(err);
          });
        });
      }
      return Promise.resolve({ ok: true, status: 200, json: async () => ({}) });
    },
    showToast: (m) => coreToasts.push(m),
    renderImagePreviews: () => {},
    AbortController,
    URL,
    Headers,
    Response,
    Promise,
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
    RegExp,
    Error,
    encodeURIComponent,
    setTimeout: () => 0,
    clearTimeout: () => {},
    requestAnimationFrame: () => 0,
    console,
  };
  coreCtx.self = coreCtx.window;
  vm.createContext(coreCtx);
  vm.runInContext(coreSrc, coreCtx, { filename: "web/js/core.js#upload-abort" });
  coreCtx.handleFilesSelected([{ name: "report.pdf", size: 1024, type: "application/pdf" }]);
  assert.equal(uploadSignals.length, 1, "attachment upload must attach AbortController signal");
  assert.equal(uploadSignals[0].aborted, false);
  const tempAttId = vm.runInContext("pendingAttachments[0].id", coreCtx);
  coreCtx.removePendingAttachment(tempAttId);
  await new Promise((r) => setTimeout(r, 10));
  assert.equal(uploadSignals[0].aborted, true, "removing an uploading attachment must abort its in-flight fetch");
  assert.equal(coreToasts.length, 0, "user-cancelled upload abort must not show error toast");
});

test("E2EE decrypt rate-limit respects Retry-After cooldown across RPC + WS and 1008 e2ee_open_decrypt_failed clears stale creds", async () => {
  const e2eeSrc = readWeb("js", "e2ee.js");
  const rawKey = webcrypto.getRandomValues(new Uint8Array(32));
  const keyB64 = Buffer.from(rawKey).toString("base64");
  const storage = new Map([
    ["agy_e2ee_device_id", "dev-rl"],
    ["agy_e2ee_key_b64", keyB64],
    ["agy_e2ee_bearer", "tok-rl"],
  ]);
  const sessionStore = new Map();
  let rpcNetworkCalls = 0;
  let wsNetworkDials = 0;
  const wsInstances = [];

  class MockNativeWS extends EventTarget {
    constructor(url) {
      super();
      wsNetworkDials++;
      this.url = url;
      this.readyState = 0;
      wsInstances.push(this);
    }
    send() {}
    close() { this.readyState = 3; }
  }
  MockNativeWS.CONNECTING = 0;
  MockNativeWS.OPEN = 1;
  MockNativeWS.CLOSING = 2;
  MockNativeWS.CLOSED = 3;

  class MockCloseEvent extends Event {
    constructor(type, init = {}) {
      super(type);
      Object.assign(this, init);
    }
  }

  const sandbox = {
    console, URL, URLSearchParams, Request, Response, Headers, Blob, Uint8Array, ArrayBuffer, DataView,
    TextEncoder, TextDecoder, ReadableStream, Event, EventTarget, MessageEvent, CloseEvent: MockCloseEvent, Promise, Map, Set,
    setTimeout, clearTimeout,
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    crypto: webcrypto,
    location: new URL("https://r-deadbeef.tw2.multigravity.app/"),
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    sessionStorage: {
      getItem: (k) => (sessionStore.has(k) ? sessionStore.get(k) : null),
      setItem: (k, v) => sessionStore.set(k, String(v)),
      removeItem: (k) => sessionStore.delete(k),
    },
    navigator: { language: "en-US" },
    document: { cookie: "" },
    WebSocket: MockNativeWS,
    fetch: async (input) => {
      if (input === "/api/v1/e2ee/rpc") {
        rpcNetworkCalls++;
        return new Response(JSON.stringify({ error: "e2ee_decrypt_rate_limited" }), {
          status: 429,
          headers: {
            "Content-Type": "application/json",
            "X-Mgy-Error": "e2ee_decrypt_rate_limited",
            "Retry-After": "45",
          },
        });
      }
      return new Response("ok", { status: 200 });
    },
  };
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(e2eeSrc, sandbox, { filename: "web/js/e2ee.js#decrypt-rl" });

  // 1. First RPC hits network, gets 429 e2ee_decrypt_rate_limited (Retry-After: 45)
  const r1 = await sandbox.fetch("/gateway/status");
  assert.equal(r1.status, 429);
  assert.equal(rpcNetworkCalls, 1);

  // 2. Immediate second RPC MUST fail fast locally with synthetic 429 without hitting network
  const r2 = await sandbox.fetch("/gateway/status");
  assert.equal(r2.status, 429);
  assert.equal(r2.headers.get("X-Mgy-Error"), "e2ee_decrypt_rate_limited");
  assert.ok(parseInt(r2.headers.get("Retry-After"), 10) >= 1);
  assert.equal(rpcNetworkCalls, 1, "RPC during active Retry-After cooldown must not hit network");

  // 3. Opening a WebSocket during active cooldown must fail locally with 4429 e2ee_decrypt_rate_limited:<sec> without dialing network
  const wsCooldown = new sandbox.WebSocket("wss://r-deadbeef.tw2.multigravity.app/gateway/events");
  const cooldownClose = await new Promise((resolve) => { wsCooldown.onclose = resolve; });
  assert.equal(cooldownClose.code, 4429);
  assert.match(cooldownClose.reason, /^e2ee_decrypt_rate_limited:\d+$/);
  assert.equal(wsNetworkDials, 0, "WS during active decrypt cooldown must not open network socket");

  // 4. Rotating to a fresh deviceId bypasses old cooldown; server closing 1008 e2ee_open_decrypt_failed clears stored creds
  storage.set("agy_e2ee_device_id", "dev-fresh");
  const wsFresh = new sandbox.WebSocket("wss://r-deadbeef.tw2.multigravity.app/gateway/events");
  assert.equal(wsNetworkDials, 1);
  const rawSock = wsInstances[0];
  rawSock.dispatchEvent(new MockCloseEvent("close", { code: 1008, reason: "e2ee_open_decrypt_failed", wasClean: true }));
  assert.equal(storage.has("agy_e2ee_device_id"), false, "1008 e2ee_open_decrypt_failed must clear stale stored creds");
  assert.equal(wsFresh.readyState, MockNativeWS.CLOSED);
});

test("AUDIT-E2EE-TRANSIENT-429-RETRY: e2ee.js auto-retries transient relay/RPC 429s without retrying decrypt lockouts, quota caps, or mutating e2ee_rpc_busy", async () => {
  const e2eeSrc = readWeb("js", "e2ee.js");
  const keyBytes = randomBytes(32);
  const keyB64 = keyBytes.toString("base64");
  const devId = "dev-429-retry";

  function encryptInnerResponse(status, headers, bodyText) {
    const inner = JSON.stringify({
      s: status,
      h: headers || { "Content-Type": "text/javascript" },
      b: Buffer.from(bodyText || "", "utf8").toString("base64"),
    });
    const nonce = randomBytes(12);
    const cipher = createCipheriv("aes-256-gcm", keyBytes, nonce);
    cipher.setAAD(Buffer.from(`mgy-e2ee-v1:${devId}:s2c`, "utf8"));
    const ct = Buffer.concat([cipher.update(inner, "utf8"), cipher.final(), cipher.getAuthTag()]);
    return Buffer.concat([nonce, ct]);
  }

  const storage = new Map([
    ["agy_e2ee_device_id", devId],
    ["agy_e2ee_key_b64", keyB64],
    ["agy_e2ee_bearer", "tok_test_429"],
  ]);
  const sessionStore = new Map();

  let scenario = [];
  let rpcCalls = 0;

  const sandbox = {
    console,
    URL,
    URLSearchParams,
    Headers,
    Request,
    Response,
    Blob,
    ReadableStream,
    TextEncoder,
    TextDecoder,
    Uint8Array,
    ArrayBuffer,
    DataView,
    EventTarget,
    Event,
    MessageEvent,
    Map,
    Set,
    Math,
    Date,
    Promise,
    Error,
    // Fast-forward timers so retry backoff completes instantaneously in unit test.
    setTimeout: (fn) => {
      const t = setImmediate(fn);
      return t;
    },
    clearTimeout: (t) => clearImmediate(t),
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    crypto: webcrypto,
    location: new URL("https://r-deadbeef.tw2.multigravity.app/"),
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    sessionStorage: {
      getItem: (k) => (sessionStore.has(k) ? sessionStore.get(k) : null),
      setItem: (k, v) => sessionStore.set(k, String(v)),
      removeItem: (k) => sessionStore.delete(k),
    },
    navigator: { language: "en-US" },
    document: { cookie: "" },
    WebSocket: class {},
    fetch: async (input) => {
      if (input === "/api/v1/e2ee/rpc") {
        rpcCalls++;
        const next = scenario.shift();
        if (next.ok) {
          return new Response(encryptInnerResponse(200, { "Content-Type": "text/javascript" }, next.body || "export const ok = 1;"), {
            status: 200,
          });
        }
        return new Response(JSON.stringify({ error: next.error }), {
          status: 429,
          headers: {
            "Content-Type": "application/json",
            ...(next.hdr ? { "X-Mgy-Error": next.hdr } : {}),
            "Retry-After": "1",
          },
        });
      }
      return new Response("ok", { status: 200 });
    },
  };
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(e2eeSrc, sandbox, { filename: "web/js/e2ee.js#transient-429" });

  // 1. Vite ESM GET hitting tunnel_rate_limited then tunnel_ip_busy succeeds transparently on attempt 3
  rpcCalls = 0;
  scenario = [
    { error: "tunnel_rate_limited" },
    { error: "tunnel_ip_busy" },
    { ok: true, body: "export const company = 42;" },
  ];
  const rVite = await sandbox.fetch("/gateway/dev-preview/5173/src/api/company.ts");
  assert.equal(rVite.status, 200);
  assert.equal(await rVite.text(), "export const company = 42;");
  assert.equal(rpcCalls, 3);

  // 2. Idempotent GET hitting e2ee_rpc_busy retries and succeeds; mutating POST hitting e2ee_rpc_busy does NOT retry
  rpcCalls = 0;
  scenario = [
    { error: "e2ee_rpc_busy", hdr: "e2ee_rpc_busy" },
    { ok: true, body: "chunk-ok" },
  ];
  const rChunk = await sandbox.fetch("/gateway/dev-preview/5173/node_modules/.vite/deps/chunk.js");
  assert.equal(rChunk.status, 200);
  assert.equal(rpcCalls, 2);

  rpcCalls = 0;
  scenario = [{ error: "e2ee_rpc_busy", hdr: "e2ee_rpc_busy" }];
  const rMutPost = await sandbox.fetch("/gateway/dev-preview/5173/api/orders", { method: "POST", body: "{}" });
  assert.equal(rMutPost.status, 429);
  assert.equal(rpcCalls, 1, "mutating POST must not auto-retry gateway e2ee_rpc_busy");

  // 3. Hard 24h tunnel_quota_exceeded must NEVER retry
  rpcCalls = 0;
  scenario = [{ error: "tunnel_quota_exceeded" }];
  const rQuota = await sandbox.fetch("/gateway/dev-preview/5173/src/main.ts");
  assert.equal(rQuota.status, 429);
  assert.equal(rpcCalls, 1, "tunnel_quota_exceeded must never auto-retry");
});

test("AUDIT-WEB-L10N-RTL-2026: Dev Preview height, CI RTL/sys-dark/lang-switch, Auto-Compact, Quote split, Share theme, BrowserViewer OAuth & SW cache invariants", () => {
  const indexHtml = readWeb("index.html");
  const shareHtml = readWeb("share.html");
  const swSrc = readWeb("sw.js");
  const bootSrc = readWeb("js", "boot.js");
  const i18nSrc = readWeb("js", "i18n.js");
  const coreSrc = readWeb("js", "core.js");
  const chatSrc = readWeb("js", "chat.js");
  const slashSrc = readWeb("js", "slash.js");
  const tiSrc = readWeb("js", "shared", "text_interactions.js");
  const phase3Src = readWeb("js", "phase3.js");
  const phase4Src = readWeb("js", "phase4.js");
  const initSrc = readWeb("js", "init.js");
  const workflowsSrc = readWeb("js", "workflows.js");
  const styleCss = readWeb("style.css");

  // 1. Dev Preview sheet explicit height & RTL logical margin
  assert.match(styleCss, /\.ios-sheet-card\.p3-sidecar-card\s*\{[^}]*height:\s*88dvh;/s);
  assert.match(styleCss, /\.p3-el-picker-clear\s*\{[^}]*margin-inline-start:\s*auto;/s);

  // 2. CI Card RTL logical positioning + System-Dark failed/completed CTA + live language switch + localized step duration
  assert.match(styleCss, /\.ci-gear-menu\s*\{[^}]*inset-inline-end:\s*0;/s);
  assert.match(styleCss, /\.ci-gear-menu-item\s*\{[^}]*text-align:\s*start;/s);
  assert.ok(styleCss.includes(':root:not([data-theme="light"]) .ci-cta-btn.is-failed'), "CI failed CTA must adapt in system-dark");
  assert.ok(styleCss.includes(':root:not([data-theme="light"]) .ci-status-text-failure'), "CI failure status text must adapt in system-dark");
  assert.ok(styleCss.includes(':root:not([data-theme="light"]) .ci-step-row.is-failure .ci-step-name'), "CI failed step name must adapt in system-dark");
  assert.ok(chatSrc.includes('window.addEventListener("mgy:languagechange"'), "CI card must subscribe to mgy:languagechange");
  assert.ok(!chatSrc.includes('return `${m}m ${rem}s`;'), "CI step duration must not hardcode English m/s suffixes");
  assert.ok(chatSrc.includes('"1 行 · {chars} 字"'), "Long user prompt meta must handle singular 1-line label");

  // 3. Auto-Compact Off label + 350K option + Quiet Hours LTR time input + Youdao RTL placeholder
  assert.ok(indexHtml.includes('<option value="off">已关闭</option>'), "Auto-Compact off option must use 已关闭");
  assert.ok(indexHtml.includes('<option value="350000">350K</option>'), "Auto-Compact custom tokens must include 350K");
  assert.match(styleCss, /\.ios-cell input\[type="time"\]\.ai-engine-select\s*\{[^}]*direction:\s*ltr;/s);
  assert.ok(styleCss.includes('html[dir="rtl"] #settings-ai-app-id::placeholder'), "Youdao AppKey placeholder must have RTL override");

  // 4. Quote vs Mention split + Dev Preview localized Element Picker quote
  assert.ok(tiSrc.includes('_t("引用回复")'), "text_interactions quote button must use 引用回复");
  assert.ok(slashSrc.includes('tr("引用回复")'), "slash quote header must use 引用回复");
  assert.ok(phase3Src.includes('_t("[网页元素]")') && phase3Src.includes('_t("元素:")') && phase3Src.includes('_t("样式:")'));

  // 5. Share page explicit data-theme light/dark support
  assert.ok(shareHtml.includes(':root[data-theme="light"]'), "share.html must honor explicit data-theme=light");
  assert.ok(shareHtml.includes(':root:not([data-theme="dark"])'), "share.html prefers-color-scheme light must respect data-theme=dark");

  // 6. BrowserViewer OAuth cascadeId guard, multi-tab wrap, RTL dir=auto, aligned builtin browser copy
  assert.ok(phase4Src.includes('canUseBuiltinBrowser'), "openOAuthHybrid must gate built-in browser takeover on active cascadeId");
  assert.ok(phase4Src.includes('id="p4-bv-tabs" class="p4-bv-tabs hidden" dir="auto"'), "BrowserViewer tabs select must declare dir=auto");
  assert.ok(!phase3Src.includes('本地预览与宿主机浏览器'), "Tasks header must not use legacy host browser copy");
  assert.ok(!phase3Src.includes('本地预览与内置浏览器'), "Tasks header must only show local preview");
  assert.ok(!phase3Src.includes('btn-host-browser-takeover') && !phase3Src.includes('Antigravity 内置浏览器'), "Tasks tab must not render built-in browser entry");
  assert.ok(!tiSrc.includes('在宿主机浏览器中接管查看'), "Link popover must use aligned builtin browser copy");
  assert.match(styleCss, /\.p4-bv-actions\s+\.p3-mini-btn\s*\{[^}]*white-space:\s*nowrap;/s);

  // 7. zh-Hant typo & RTL arrow fix + voice audio toast + workflows slate backward compat
  assert.ok(!initSrc.includes("宿主持閘道"), "zh-Hant gateway typo must be fixed");
  assert.ok(initSrc.includes("تهيئة المحرك الرئيسي لمساعد AI ←"), "Arabic arrow must point left");
  assert.ok(initSrc.includes("הגדרת המנוע הראשי של עוזר AI ←"), "Hebrew arrow must point left");
  assert.ok(chatSrc.includes('t("无法初始化音频设备")'), "voice audio error toast must be localized");
  assert.ok(!workflowsSrc.includes('label: "紫色"'), "workflows catalog must replace 紫色 label");
  assert.ok(workflowsSrc.includes('colorKey === "purple" ? "slate" : colorKey'), "workflows must preserve purple backward compatibility");

  // 8. SW cache & PACK_VERSION bump parity
  const swCacheVer = Number((swSrc.match(/const CACHE_NAME = "antigravity-mobile-v(\d+)";/) || [])[1] || 0);
  assert.ok(swCacheVer >= 237, `expected SW CACHE_NAME >= v237, got v${swCacheVer}`);
  const packVer = (i18nSrc.match(/const PACK_VERSION = "(\d+)";/) || [])[1];
  assert.ok(Number(packVer) >= 34, `expected PACK_VERSION >= 34, got ${packVer}`);
  assert.ok(bootSrc.includes(`.json?v=${packVer}"`), "boot.js preload version must match PACK_VERSION");
  for (const assetPath of ["/style.css", "/js/boot.js", "/js/i18n.js", "/js/shared/text_interactions.js", "/js/core.js", "/js/chat.js", "/js/slash.js", "/js/phase3.js", "/js/init.js"]) {
    const htmlVer = (indexHtml.match(new RegExp(`${assetPath.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}\\?v=(\\d+)`)) || [])[1];
    assert.ok(htmlVer && swSrc.includes(`${assetPath}?v=${htmlVer}`), `sw.js must match index.html version for ${assetPath}?v=${htmlVer}`);
  }
  const p4Ver = (coreSrc.match(/\/js\/phase4\.js\?v=(\d+)/) || [])[1];
  const wfVer = (coreSrc.match(/\/js\/workflows\.js\?v=(\d+)/) || [])[1];
  assert.ok(p4Ver && swSrc.includes(`/js/phase4.js?v=${p4Ver}`), "sw.js must match core.js phase4.js version");
  assert.ok(wfVer && swSrc.includes(`/js/workflows.js?v=${wfVer}`), "sw.js must match core.js workflows.js version");
});

test("SIDE-QUESTION-TRANSLATE-223: openBtwStatusDrawer renders translated title and wires thinking block to AIAssist step-detail translation", async () => {
  const v233Src = readWeb("js", "v233.js");
  const initSrc = readWeb("js", "init.js");
  const indexHtml = readWeb("index.html");
  const swSrc = readWeb("sw.js");

  // 1. Static contract & SW cache parity for v233.js and init.js
  assert.ok(initSrc.includes("toggleStepDetailBlock(detailsEl)"), "init.js must expose AIAssist.toggleStepDetailBlock");
  assert.ok(initSrc.includes('hydrateOpenStepDetailsWeb(document.getElementById("btw-status-body"), true)'), "init.js must refresh open /btw drawer on prefs/lang updates");
  for (const assetPath of ["/js/v233.js", "/js/init.js"]) {
    const htmlVer = (indexHtml.match(new RegExp(`${assetPath.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}\\?v=(\\d+)`)) || [])[1];
    assert.ok(htmlVer && swSrc.includes(`${assetPath}?v=${htmlVer}`), `sw.js must match index.html version for ${assetPath}?v=${htmlVer}`);
  }

  // 2. Runtime behavior of openBtwStatusDrawer: translated title + thinking toggle/pill delegation
  const hydrateCalls = [];
  const toggleCalls = [];
  const listeners = new Map();
  const thinkBody = { dataset: {} };
  const thinkDetails = {
    open: false,
    querySelector: (sel) => (sel === ":scope > .desktop-thinking-body" ? thinkBody : null),
    addEventListener: (ev, fn) => { listeners.set(ev, fn); },
  };
  const hdrTitle = {
    textContent: "",
    attrs: new Map(),
    setAttribute(k, v) { this.attrs.set(k, String(v)); },
    removeAttribute(k) { this.attrs.delete(k); },
  };
  const bodyEl = {
    innerHTML: "",
    querySelector: (sel) => (sel === "details.desktop-thinking-row" ? thinkDetails : null),
  };
  const overlay = {
    id: "btw-status-overlay",
    className: "ios-sheet-overlay hidden",
    classList: {
      hidden: true,
      remove(c) { if (c === "hidden") this.hidden = false; },
      add(c) { if (c === "hidden") this.hidden = true; },
      contains(c) { return c === "hidden" ? this.hidden : false; },
    },
    setAttribute() {},
    addEventListener() {},
    querySelector: (sel) => {
      if (sel === ".sheet-title") return hdrTitle;
      if (sel === "#btw-status-body") return bodyEl;
      return null;
    },
  };

  const ctx = {
    window: {
      addEventListener: () => {},
      matchMedia: () => ({ matches: false, addEventListener: () => {} }),
      AIAssist: {
        hydrateOpenStepDetails: (root, force) => hydrateCalls.push({ root, force }),
        toggleStepDetailBlock: (el) => toggleCalls.push(el),
      },
    },
    document: {
      readyState: "complete",
      body: { appendChild: () => {} },
      documentElement: { setAttribute() {}, removeAttribute() {} },
      addEventListener: () => {},
      getElementById: (id) => (id === "btw-status-overlay" ? overlay : null),
      querySelector: () => null,
      querySelectorAll: () => [],
      createElement: () => overlay,
    },
    localStorage: { getItem: () => null, setItem: () => {} },
    fetch: async () => ({
      ok: true,
      status: 200,
      json: async () => ({
        title: "解释 OAuth2 PKCE 流程",
        forkTurnNumber: 2,
        isRunning: false,
        thinking: "Checking PKCE code verifier and challenge flow.",
        answer: "PKCE binds the authorization code to a client secret verifier.",
      }),
    }),
    renderMarkdown: (md) => `<p>${md}</p>`,
    URL,
    Map,
    Set,
    RegExp,
    Number,
    String,
    Array,
    Object,
    encodeURIComponent,
    decodeURIComponent,
    console,
  };
  const instrumented = v233Src.replace("window.V233 = {", "window.__testOpenBtwStatusDrawer = openBtwStatusDrawer; window.V233 = {");
  vm.runInNewContext(instrumented, ctx, { filename: "web/js/v233.js#side-question-223" });

  await ctx.window.__testOpenBtwStatusDrawer("side-cid-223");
  assert.equal(hdrTitle.textContent, "解释 OAuth2 PKCE 流程");
  assert.equal(hdrTitle.attrs.get("data-i18n-skip"), "1");
  assert.equal(thinkBody.dataset.rawText, "Checking PKCE code verifier and challenge flow.");
  assert.ok(bodyEl.innerHTML.includes('class="desktop-thinking-row"'));
  assert.ok(bodyEl.innerHTML.includes('class="desktop-thinking-body compact-markdown-body" data-i18n-skip="1"'));

  // Expanding <details> invokes AIAssist.hydrateOpenStepDetails(bodyEl, false)
  thinkDetails.open = true;
  listeners.get("toggle")?.();
  assert.equal(hydrateCalls.length, 1);
  assert.equal(hydrateCalls[0].root, bodyEl);
  assert.equal(hydrateCalls[0].force, false);

  // Clicking .step-tr-pill delegates to AIAssist.toggleStepDetailBlock(thinkDetails)
  let prevented = false;
  let stopped = false;
  listeners.get("click")?.({
    target: { closest: (sel) => (sel === ".step-tr-pill" ? {} : null) },
    preventDefault: () => { prevented = true; },
    stopPropagation: () => { stopped = true; },
  });
  assert.equal(prevented, true);
  assert.equal(stopped, true);
  assert.deepEqual(toggleCalls, [thinkDetails]);
});

test("SUBAGENT-WORKFLOW-TRANSLATE: init.js shares title/subagent cache bucket and wires workflow & subagent cards/detail to AIAssist", () => {
  const initSrc = readWeb("js", "init.js");
  const chatSrc = readWeb("js", "chat.js");
  const subagentsSrc = readWeb("js", "subagents.js");
  const phase3Src = readWeb("js", "phase3.js");

  // 1. init.js normalizes title & subagent kinds into the shared "text" bucket
  const normStart = initSrc.indexOf("function normalizeStepDetailCacheKindWeb(kind)");
  const normEnd = initSrc.indexOf("function stepDetailCacheGet(", normStart);
  assert.ok(normStart > 0 && normEnd > normStart, "normalizeStepDetailCacheKindWeb and stepDetailHashKey must exist in init.js");
  const keyCtx = {};
  vm.runInNewContext(
    `${initSrc.slice(normStart, normEnd)}\nthis.norm = normalizeStepDetailCacheKindWeb; this.hashKey = stepDetailHashKey;`,
    keyCtx,
    { filename: "web/js/init.js#cache-bucket" }
  );
  assert.equal(keyCtx.norm("title"), "text");
  assert.equal(keyCtx.norm("subagent"), "text");
  assert.equal(keyCtx.norm("focus"), "text");
  assert.equal(keyCtx.norm("step_plan"), "step_plan");
  const sample = "R2 Verify: R2 Android Core, Backup, Security & API";
  assert.equal(keyCtx.hashKey("title", "zh-Hans", sample), keyCtx.hashKey("subagent", "zh-Hans", sample));
  assert.notEqual(keyCtx.hashKey("subagent", "zh-Hans", sample), keyCtx.hashKey("swarm_board", "zh-Hans", sample));

  // 2. init.js exposes subagent translation hooks and hydrates them inside hydrateOpenStepDetailsWeb
  assert.ok(initSrc.includes("function isSubagentTranslateActiveWeb()"), "init.js must define isSubagentTranslateActiveWeb");
  assert.ok(initSrc.includes("function hydrateWorkflowAndSubagentTextsWeb("), "init.js must define hydrateWorkflowAndSubagentTextsWeb");
  assert.ok(initSrc.includes("getCachedSubagentText(rawText)"), "AIAssist must expose getCachedSubagentText");
  assert.ok(initSrc.includes("translateSubagentTexts(items, cascadeId"), "AIAssist must expose translateSubagentTexts");

  // 3. Workflow card, inline subagent card, and detail sheet render cached translations & mark translatable nodes
  assert.ok(chatSrc.includes('class="workflow-translatable"'), "buildWorkflowCardHtml must tag translatable fields");
  assert.ok(chatSrc.includes("getCachedSubagentText"), "buildWorkflowCardHtml must consult cached subagent translations");
  assert.ok(chatSrc.includes('tr("并发子智能体")'), "buildWorkflowCardHtml must use unified 并发子智能体 label");
  assert.ok(subagentsSrc.includes("getCachedSubagentText"), "subagents.js must consult cached subagent translations");
  assert.ok(subagentsSrc.includes("hydrateSubagentElements"), "subagents.js must hydrate floating subagent cards");
  assert.ok(phase3Src.includes("translateSubagentTexts"), "openSubagentDetail must translate uncached title/prompt asynchronously");
  assert.ok(phase3Src.includes('id="p3-sa-prompt-text"'), "openSubagentDetail must render translated initial prompt when present");
});

test("CAD & non-raster image/* MIME types (.dwg/.dxf/.svg/.psd) stay file attachments across core.js and drafts_sync.js", () => {
  const draftsSrc = readWeb("js", "shared", "drafts_sync.js");
  const dCtx = {
    console, Date, Math, Number, String, Boolean, Array, Object, Set, Map, JSON,
    Uint8Array, Uint32Array, DataView, TextEncoder, URLSearchParams, encodeURIComponent,
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    setTimeout: () => 1,
    clearTimeout: () => {},
    document: { readyState: "complete", visibilityState: "visible", addEventListener: () => {} },
    addEventListener: () => {},
    window: null,
  };
  dCtx.window = dCtx;
  vm.createContext(dCtx);
  vm.runInContext(draftsSrc, dCtx, { filename: "web/js/shared/drafts_sync.js#cad-mime" });
  const api = dCtx.window.MgyDraftsSync;

  for (const sample of [
    { attachmentId: "1111111111111111", kind: "", filename: "光伏钢结构工程量清单-01.dwg", mimeType: "image/vnd.dwg" },
    { attachmentId: "2222222222222222", kind: "image", filename: "plan.dxf", mimeType: "image/vnd.dxf" },
    { attachmentId: "3333333333333333", kind: "image", filename: "vector.svg", mimeType: "image/svg+xml" },
    { attachmentId: "4444444444444444", kind: "", filename: "design.psd", mimeType: "image/vnd.adobe.photoshop" },
    { attachmentId: "5555555555555555", kind: "", filename: "blob", mimeType: "image/vnd.dwg" },
  ]) {
    const norm = api.normalizeAttachment(sample);
    assert.equal(api.isImageAttachment(norm), false, `expected ${sample.filename} (${sample.mimeType}) not to be an image attachment`);
    if (!sample.kind) {
      assert.equal(norm.kind, "file", `expected ${sample.filename} to normalize as kind=file`);
    }
  }

  for (const sample of [
    { attachmentId: "aaaa111111111111", kind: "", filename: "preview_cad_light.png", mimeType: "image/png" },
    { attachmentId: "bbbb222222222222", kind: "", filename: "photo.avif", mimeType: "" },
    { attachmentId: "cccc333333333333", kind: "", filename: "pasted", mimeType: "image/jpeg; charset=binary" },
  ]) {
    const norm = api.normalizeAttachment(sample);
    assert.equal(api.isImageAttachment(norm), true, `expected ${sample.filename} (${sample.mimeType}) to be an image attachment`);
    assert.equal(norm.kind, "image");
  }

  // core.js handleFilesSelected must route CAD/SVG/PSD with image/* MIME to pendingAttachments, not pendingImages
  const coreSrc = readWeb("js", "core.js");
  const coreCtx = {
    window: {
      MgyDraftsSync: api,
      addEventListener: () => {},
      location: { origin: "http://127.0.0.1:58900", pathname: "/", search: "", hash: "" },
    },
    document: {
      getElementById: () => null,
      querySelector: () => null,
      querySelectorAll: () => [],
      createElement: () => ({ style: {}, classList: { add() {}, remove() {}, toggle() {} }, appendChild() {} }),
      addEventListener: () => {},
    },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    URL: { createObjectURL: () => "blob:mock", revokeObjectURL: () => {} },
    AbortController,
    fetch: () => new Promise(() => {}),
    renderImagePreviews: () => {},
    renderAttachmentPreviews: () => {},
    getActiveDraftScopeKey: () => "conv:cad-test",
    getActiveDraftMeta: () => ({ scopeKey: "conv:cad-test" }),
    t: (s) => s,
    Array, Object, String, Number, Boolean, JSON, Math, Date, RegExp, Error, Set, Map,
    encodeURIComponent,
    setTimeout: () => 0,
    clearTimeout: () => {},
    requestAnimationFrame: () => 0,
    console,
  };
  coreCtx.self = coreCtx.window;
  vm.createContext(coreCtx);
  vm.runInContext(coreSrc, coreCtx, { filename: "web/js/core.js#cad-upload" });
  coreCtx.handleFilesSelected([
    { name: "光伏钢结构工程量清单-01.dwg", size: 21504, type: "image/vnd.dwg" },
    { name: "diagram.svg", size: 4096, type: "image/svg+xml" },
    { name: "preview_cad_light.png", size: 8192, type: "image/png" },
  ]);
  const imgNames = Array.from(vm.runInContext("pendingImages.map(x => x.name)", coreCtx));
  const attNames = Array.from(vm.runInContext("pendingAttachments.map(x => x.name)", coreCtx));
  assert.deepEqual(imgNames, ["preview_cad_light.png"]);
  assert.deepEqual(attNames, ["光伏钢结构工程量清单-01.dwg", "diagram.svg"]);
});
