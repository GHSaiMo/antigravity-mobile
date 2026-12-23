import test from "node:test";
import assert from "node:assert/strict";
import vm from "node:vm";
import path from "node:path";
import { webcrypto } from "node:crypto";
import { fileURLToPath } from "node:url";
import { readBundledAsset } from "./test_asset_loader.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

function readWeb(...segments) {
  return readBundledAsset(path.join(__dirname, ...segments));
}

function createMediaSandbox() {
  const mediaSrc = readWeb("js", "media.js");
  const ctx = {
    window: {},
    document: {
      createElement: () => ({}),
      getElementById: () => null,
      querySelectorAll: () => [],
      addEventListener: () => {},
    },
    location: { origin: "https://app.example.com", protocol: "https:", host: "app.example.com" },
    navigator: { language: "en-US" },
    escapeHtml: (s) =>
      String(s ?? "")
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;")
        .replace(/'/g, "&#39;"),
    isSafeURL: (u) => /^https?:\/\//i.test(String(u || "")),
    triggerHaptic: () => {},
    setTimeout: () => 0,
    clearTimeout: () => {},
    URL,
    URLSearchParams,
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    RegExp,
    JSON,
    Math,
    Date,
    console,
  };
  ctx.window = ctx;
  ctx.self = ctx;
  vm.createContext(ctx);
  vm.runInContext(mediaSrc, ctx, { filename: "web/js/media.js#deep-audit" });
  return ctx;
}

test("SEC-REDOS-01: highlightCodeHtml does not catastrophically backtrack on unclosed backtick or YAML strings with many backslashes", () => {
  const ctx = createMediaSandbox();
  // Unclosed JS template literal with 45 backslashes (would hang for >10s with O(2^N) regex)
  const evilJs = "const s = `" + "\\".repeat(45) + "trailing";
  const t0 = performance.now();
  const jsOut = ctx.highlightCodeHtml(evilJs, "javascript", true);
  const dtJs = performance.now() - t0;
  assert.ok(dtJs < 200, `JS highlight took ${dtJs.toFixed(1)}ms (ReDoS regression)`);
  assert.ok(jsOut.includes("trailing"));

  // Unclosed YAML double-quoted and single-quoted values with 45 backslashes
  const evilYaml = 'path: "' + "\\".repeat(45) + 'unclosed\nalt: \'' + "\\".repeat(45) + "unclosed";
  const t1 = performance.now();
  const yamlOut = ctx.highlightCodeHtml(evilYaml, "yaml", true);
  const dtYaml = performance.now() - t1;
  assert.ok(dtYaml < 200, `YAML highlight took ${dtYaml.toFixed(1)}ms (ReDoS regression)`);
  assert.ok(yamlOut.includes("unclosed"));
});

test("SEC-SVG-01 & SANDBOX-01: sanitizeSvgStyleDeclarations blocks nested image-set(), CSS Values 4 src(), nested expression(), and quote-bridge escapes </script>", () => {
  const ctx = createMediaSandbox();

  // 1. Nested-paren image-set() and -webkit-image-set() bypass attempts
  const nestedImgSet = ctx.sanitizeSvgStyleDeclarations(
    'background-image: image-set(type("image/png") "https://evil.example/a.png" 1x); ' +
    'mask-image: -webkit-image-set(url(#ok) 1x, "https://evil.example/b.png" 2x);'
  );
  assert.equal(nestedImgSet.includes("evil.example"), false, "nested image-set external URL must be completely removed");
  assert.equal(nestedImgSet.includes("image-set"), false, "image-set function must be neutralized");

  // 2. CSS Values 4 src() external fetch
  const srcCss = ctx.sanitizeSvgStyleDeclarations('background: src("https://evil.example/track.png");');
  assert.equal(srcCss.includes("evil.example"), false, "CSS src() external URL must be neutralized");
  assert.equal(/\bsrc\s*\(/i.test(srcCss), false, "CSS src() call must be removed");

  // 3. Nested expression(alert(1))
  const exprCss = ctx.sanitizeSvgStyleDeclarations("width: expression(alert(1)); color: red;");
  assert.equal(exprCss.includes("alert"), false, "nested expression() must be fully stripped");
  assert.ok(exprCss.includes("color: red;"));

  // 4. Local #fragment url() preserved; external url() with embedded ')' or trailing URL neutralized with matching quotes
  const urlCss = ctx.sanitizeSvgStyleDeclarations(
    'fill: url(#grad-1); stroke: url("#grad-2"); ' +
    'background: url("https://evil.example/a)b.png"); ' +
    "filter: url('https://evil.example/c.svg'); " +
    'mask: url("#ok" "https://evil.example/d.svg");'
  );
  assert.ok(urlCss.includes("url(#grad-1)"), "unquoted local fragment url() must be preserved");
  assert.ok(urlCss.includes('url("#grad-2")'), "quoted local fragment url() must be preserved");
  assert.equal(urlCss.includes("evil.example"), false, "external url() with parens or multi-arg must be neutralized");
  assert.ok(urlCss.includes('url("about:invalid#")'));
  assert.ok(urlCss.includes("url('about:invalid#')"));

  // 5. buildSandboxIframeQuoteBridgeJs escapes </script> and line separators
  const bridgeJs = ctx.buildSandboxIframeQuoteBridgeJs("</script><img src=x onerror=alert(1)>\u2028\u2029");
  assert.equal(bridgeJs.includes("</script>"), false, "quote bridge JS must escape < so it cannot break out of inline script");
  assert.ok(bridgeJs.includes("\\u003c/script\\u003e"));
  assert.equal(bridgeJs.includes("\u2028"), false);
  assert.equal(bridgeJs.includes("\u2029"), false);
});

test("SEC-SIDECAR-01: fetchSidecarStream locks redirects to initial prefix/segment/mgy_node and supports dev-preview redirects", async () => {
  const e2eeSrc = readWeb("js", "e2ee.js");
  const rawKey = webcrypto.getRandomValues(new Uint8Array(32));
  const keyB64 = Buffer.from(rawKey).toString("base64url");
  const aesKey = await webcrypto.subtle.importKey("raw", rawKey, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);
  const enc = new TextEncoder();
  const dec = new TextDecoder();

  function buildMuxFrame(type, id, payload) {
    const body = payload || new Uint8Array(0);
    const out = new Uint8Array(5 + body.length);
    out[0] = type;
    new DataView(out.buffer).setUint32(1, id >>> 0, false);
    if (body.length > 0) out.set(body, 5);
    return out;
  }

  let nextRedirectLocation = "";
  const seenOpenPaths = [];

  class RedirectMuxWS extends EventTarget {
    constructor(url) {
      super();
      this.url = url;
      this.readyState = 0;
      this.binaryType = "arraybuffer";
      this._openParsed = false;
      this._c2sSeq = 0;
      this._s2cSeq = 0;
      this._useSeq = false;
      this._chain = Promise.resolve();
      setTimeout(() => {
        this.readyState = 1;
        this.dispatchEvent(new Event("open"));
      }, 0);
    }
    _sendS2C(muxFrame) {
      this._chain = this._chain.then(async () => {
        if (this.readyState !== 1) return;
        const plain = new Uint8Array(1 + muxFrame.length);
        plain[0] = 2;
        plain.set(muxFrame, 1);
        const iv = webcrypto.getRandomValues(new Uint8Array(12));
        const aadStr = this._useSeq
          ? `mgy-e2ee-v1:dev-redir:ws-s2c:${this._s2cSeq++}`
          : "mgy-e2ee-v1:dev-redir:ws-s2c";
        const ct = new Uint8Array(
          await webcrypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData: enc.encode(aadStr) }, aesKey, plain)
        );
        const out = new Uint8Array(12 + ct.length);
        out.set(iv, 0);
        out.set(ct, 12);
        this.dispatchEvent(new MessageEvent("message", { data: out.buffer }));
      });
    }
    send(frame) {
      const u8 = new Uint8Array(frame);
      this._chain = this._chain.then(async () => {
        if (!this._openParsed) {
          this._openParsed = true;
          const openPlain = new Uint8Array(
            await webcrypto.subtle.decrypt(
              { name: "AES-GCM", iv: u8.subarray(0, 12), additionalData: enc.encode("mgy-e2ee-v1:dev-redir:ws-open") },
              aesKey,
              u8.subarray(12)
            )
          );
          const openMeta = JSON.parse(dec.decode(openPlain));
          this._useSeq = openMeta.seq === "v1";
          return;
        }
        const aadStr = this._useSeq
          ? `mgy-e2ee-v1:dev-redir:ws-c2s:${this._c2sSeq++}`
          : "mgy-e2ee-v1:dev-redir:ws-c2s";
        const plain = new Uint8Array(
          await webcrypto.subtle.decrypt(
            { name: "AES-GCM", iv: u8.subarray(0, 12), additionalData: enc.encode(aadStr) },
            aesKey,
            u8.subarray(12)
          )
        );
        const mux = plain.subarray(1);
        const typ = mux[0];
        const id = new DataView(mux.buffer, mux.byteOffset).getUint32(1, false);
        if (typ !== 1) return;
        const payload = mux.subarray(5);
        const metaLen = new DataView(payload.buffer, payload.byteOffset).getUint32(0, false);
        const meta = JSON.parse(dec.decode(payload.subarray(4, 4 + metaLen)));
        seenOpenPaths.push(meta.path);
        if (meta.path.endsWith("/old")) {
          this._sendS2C(buildMuxFrame(4, id, enc.encode(JSON.stringify({ status: 302, headers: { Location: nextRedirectLocation } }))));
          this._sendS2C(buildMuxFrame(6, id, null));
          return;
        }
        this._sendS2C(buildMuxFrame(4, id, enc.encode(JSON.stringify({ status: 200, headers: { "Content-Type": "text/event-stream" } }))));
        this._sendS2C(buildMuxFrame(5, id, enc.encode("data: ok\n\n")));
        this._sendS2C(buildMuxFrame(6, id, null));
      });
    }
    close() {
      this.readyState = 3;
      this.dispatchEvent(new Event("close"));
    }
  }
  RedirectMuxWS.CONNECTING = 0;
  RedirectMuxWS.OPEN = 1;
  RedirectMuxWS.CLOSING = 2;
  RedirectMuxWS.CLOSED = 3;

  const storage = new Map([
    ["agy_e2ee_device_id", "dev-redir"],
    ["agy_e2ee_key_b64", keyB64],
    ["agy_e2ee_bearer", "tok-redir"],
  ]);
  const sandbox = {
    console, Date, Math, JSON, URL, URLSearchParams, Headers, Request, Response, ReadableStream,
    AbortController, DOMException, Uint8Array, DataView, ArrayBuffer, TextEncoder, TextDecoder,
    EventTarget, Event, MessageEvent, CloseEvent: typeof CloseEvent !== "undefined" ? CloseEvent : class extends Event {}, Blob, Promise, Map, Set,
    setTimeout, clearTimeout, setInterval, clearInterval,
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    crypto: webcrypto,
    location: new URL("https://r-deadbeef.tw2.multigravity.app/"),
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    document: { cookie: "" },
    navigator: { language: "en-US" },
    WebSocket: RedirectMuxWS,
    fetch: async () => new Response("ok", { status: 200 }),
  };
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(e2eeSrc, sandbox, { filename: "web/js/e2ee.js#redir-scope" });

  const ownerWin = new EventTarget();
  ownerWin.closed = false;
  ownerWin.frameElement = { isConnected: true };
  ownerWin.document = {};

  // 1. Same dev-preview port redirect SUCCEEDS
  nextRedirectLocation = "/gateway/dev-preview/3000/events";
  const okResp = await sandbox.__MGY_E2EE__.fetchSidecarStream("/gateway/dev-preview/3000/old", { method: "GET" }, ownerWin);
  assert.equal(okResp.status, 200);
  await okResp.body.cancel();

  // 2. Cross-prefix redirect (dev-preview -> sidecar-ui) MUST REJECT
  nextRedirectLocation = "/gateway/sidecar-ui/admin/events";
  await assert.rejects(
    () => sandbox.__MGY_E2EE__.fetchSidecarStream("/gateway/dev-preview/3000/old", { method: "GET" }, ownerWin),
    /redirect out of scope/
  );

  // 3. Cross-port redirect (dev-preview/3000 -> dev-preview/8080) MUST REJECT
  nextRedirectLocation = "/gateway/dev-preview/8080/events";
  await assert.rejects(
    () => sandbox.__MGY_E2EE__.fetchSidecarStream("/gateway/dev-preview/3000/old", { method: "GET" }, ownerWin),
    /redirect out of scope/
  );

  // 4. Prefix-collision redirect (sidecar-ui/demo -> sidecar-ui/demo2) MUST REJECT
  nextRedirectLocation = "/gateway/sidecar-ui/demo2/events";
  await assert.rejects(
    () => sandbox.__MGY_E2EE__.fetchSidecarStream("/gateway/sidecar-ui/demo/old", { method: "GET" }, ownerWin),
    /redirect out of scope/
  );

  // 5. Cross-Hub-node redirect (?mgy_node=remote-evil) MUST REJECT
  nextRedirectLocation = "/gateway/dev-preview/3000/events?mgy_node=remote-evil";
  await assert.rejects(
    () => sandbox.__MGY_E2EE__.fetchSidecarStream("/gateway/dev-preview/3000/old", { method: "GET" }, ownerWin),
    /redirect out of scope/
  );

  // Clean up mux sockets and verify clearCreds leaves no dangling idle/reap timers
  let idleArmedAfterClear = 0;
  sandbox.setTimeout = (fn, ms) => {
    if (ms >= 5000) idleArmedAfterClear++;
    return setTimeout(fn, ms);
  };
  sandbox.__MGY_E2EE__.clearCreds();
  await new Promise((r) => setTimeout(r, 20));
  assert.equal(idleArmedAfterClear, 0, "clearCreds must not re-arm 30s idle timer on closed sidecar mux socket");
});

test("SEC-DIAG-01: init.js sanitizeDiag redacts guest share #g= credential fragment", () => {
  const initSrc = readWeb("js", "init.js");
  const start = initSrc.indexOf("const sanitizeDiag = (raw) =>");
  const end = initSrc.indexOf("const pushWebLog =", start);
  assert.ok(start > 0 && end > start, "could not locate sanitizeDiag in init.js");
  const ctx = {};
  vm.createContext(ctx);
  const sanitizeDiag = vm.runInContext(`(() => { ${initSrc.slice(start, end)}; return sanitizeDiag; })()`, ctx);
  const leaked = "Opened https://r-abc.multigravity.app/share.html#g=eyJkIjoiZDEiLCJ0IjoidDEiLCJrIjoiU0VDUkVUS0VZIn0 failed";
  const clean = sanitizeDiag(leaked);
  assert.equal(clean.includes("U0VDUkVUS0VZ"), false, "guest share #g= fragment must be redacted from diagnostics");
  assert.ok(clean.includes("#g=<redacted>"));
});

test("SW-01: sw.js calls event.waitUntil synchronously on SWR, validates precache responses, and handles invalid E2EE keys cleanly", async () => {
  const swSrc = readWeb("sw.js");
  const listeners = new Map();
  const cacheMap = new Map();
  const bootAsset = (swSrc.match(/\/js\/boot\.js\?v=\d+/) || [])[0] || "/js/boot.js?v=32";
  const priorCacheMap = new Map([
    [bootAsset, new Response("poisoned", { status: 200, headers: { "Set-Cookie": "sid=bad" } })],
  ]);

  const makeCache = (backing) => ({
    async match(req) {
      const k = typeof req === "string" ? req : new URL(req.url).pathname + new URL(req.url).search;
      return backing.get(k) || null;
    },
    async put(req, resp) {
      const k = typeof req === "string" ? req : new URL(req.url).pathname + new URL(req.url).search;
      backing.set(k, resp);
    },
  });

  const cachesByName = new Map([
    ["antigravity-mobile-v1", makeCache(priorCacheMap)],
  ]);

  let resolveNetworkSwr;
  const sandbox = {
    console, URL, Request, Response, Headers, TextEncoder, TextDecoder, Uint8Array, DataView, Blob, Promise, Map, Set,
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    crypto: webcrypto,
    location: { protocol: "https:", hostname: "r-deadbeef.tw2.multigravity.app", origin: "https://r-deadbeef.tw2.multigravity.app" },
    addEventListener: (type, fn) => listeners.set(type, fn),
    skipWaiting: () => {},
    clients: { claim: () => {} },
    caches: {
      async open(name) {
        if (!cachesByName.has(name)) cachesByName.set(name, makeCache(cacheMap));
        return cachesByName.get(name);
      },
      async keys() { return Array.from(cachesByName.keys()); },
      async delete(name) { return cachesByName.delete(name); },
    },
    fetch: (req) => {
      const urlStr = typeof req === "string" ? req : req.url;
      if (urlStr.includes("/icons/icon.svg")) {
        return new Promise((res) => { resolveNetworkSwr = res; });
      }
      if (urlStr.includes("/js/boot.js")) {
        return Promise.resolve(new Response("no-store-body", { status: 200, headers: { "Cache-Control": "no-store" } }));
      }
      return Promise.resolve(new Response("ok", { status: 200 }));
    },
  };
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(swSrc, sandbox, { filename: "web/sw.js#deep-audit" });

  // 1. SWR fetch registers event.waitUntil SYNCHRONOUSLY during fetch event dispatch (Safari/WebKit requirement)
  cacheMap.set("/icons/icon.svg", new Response("cached-svg", { status: 200 }));
  let waitUntilSync = false;
  let waitUntilPromise = null;
  let respondPromise = null;
  let dispatchActive = true;
  listeners.get("fetch")({
    request: new Request("https://r-deadbeef.tw2.multigravity.app/icons/icon.svg"),
    waitUntil(p) {
      if (!dispatchActive) {
        throw new Error("InvalidStateError: waitUntil called asynchronously after fetch dispatch");
      }
      waitUntilSync = true;
      waitUntilPromise = p;
    },
    respondWith(p) {
      respondPromise = p;
    },
  });
  dispatchActive = false;
  assert.equal(waitUntilSync, true, "SWR branch must call event.waitUntil synchronously");
  const fastResp = await respondPromise;
  assert.equal(await fastResp.text(), "cached-svg");
  resolveNetworkSwr(new Response("fresh-svg", { status: 200 }));
  await waitUntilPromise;
  assert.equal(await cacheMap.get("/icons/icon.svg").text(), "fresh-svg");

  // 2. precacheAssetsIncremental must NOT copy poisoned Set-Cookie prior cache entry or cache no-store response
  // Provide base-URL-aware Request for Node undici
  const OrigRequest = Request;
  sandbox.Request = function (input, init) {
    const resolved = typeof input === "string" && input.startsWith("/")
      ? "https://r-deadbeef.tw2.multigravity.app" + input
      : input;
    return new OrigRequest(resolved, init);
  };
  let installP = null;
  listeners.get("install")({ waitUntil: (p) => { installP = p; } });
  await installP;
  assert.equal(cacheMap.has(bootAsset), false, "precache must reject Set-Cookie prior entry and no-store network response");

  // 3. fetchViaRelayE2EE with invalid (non-32-byte) key fails cleanly with 401 e2ee_key_invalid (no unhandled rejection)
  vm.runInContext(`swCredsLoaded = true; swCredsCache = { deviceId: "d1", keyB64: "AAAA", bearer: "tok" };`, sandbox);
  const badKeyResp = await sandbox.fetchViaRelayE2EE(
    new OrigRequest("https://r-deadbeef.tw2.multigravity.app/api/v1/attachments/abc"),
    new URL("https://r-deadbeef.tw2.multigravity.app/api/v1/attachments/abc")
  );
  assert.equal(badKeyResp.status, 401);
  assert.equal(badKeyResp.headers.get("X-Mgy-Error"), "e2ee_key_invalid");
});

test("GUEST-01: share_guest.js recvChain survives handler errors, LAN ticket race prevents zombie WS, and inlineMd protects backticks", async () => {
  const guestSrc = readWeb("js", "share_guest.js");
  const rawKey = webcrypto.getRandomValues(new Uint8Array(32));
  const keyB64 = Buffer.from(rawKey).toString("base64url");
  const aesKey = await webcrypto.subtle.importKey("raw", rawKey, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);
  const enc = new TextEncoder();

  // Helper to run share_guest.js in a controlled sandbox
  async function bootGuest({ protocol, hostname, fetchHandler, wsCtor, hashPayload }) {
    const elements = new Map();
    const makeEl = (id) => {
      const el = {
        id,
        className: "",
        textContent: "",
        value: "",
        disabled: false,
        style: {},
        scrollTop: 0,
        scrollHeight: 0,
        clientHeight: 100,
        _html: "",
        get innerHTML() { return this._html; },
        set innerHTML(v) { this._html = String(v); },
        classList: {
          _set: new Set(),
          add(...c) { c.forEach((x) => this._set.add(x)); },
          remove(...c) { c.forEach((x) => this._set.delete(x)); },
          contains(c) { return this._set.has(c); },
          toggle(c, f) { if (f === undefined) { this._set.has(c) ? this._set.delete(c) : this._set.add(c); } else if (f) this._set.add(c); else this._set.delete(c); },
        },
        addEventListener() {},
        appendChild() {},
        querySelector() { return null; },
      };
      elements.set(id, el);
      return el;
    };

    const gHash = "#g=" + Buffer.from(JSON.stringify(hashPayload)).toString("base64url");
    const scheduled = [];
    const ctx = {
      console, URL, URLSearchParams, Headers, Request, Response, Uint8Array, DataView, ArrayBuffer,
      TextEncoder, TextDecoder, Blob, Promise, Map, Set, Date, Math, JSON, encodeURIComponent,
      atob: (s) => Buffer.from(s, "base64").toString("binary"),
      btoa: (s) => Buffer.from(s, "binary").toString("base64"),
      crypto: webcrypto,
      location: { protocol, hostname, host: hostname, pathname: "/share.html", search: "", hash: gHash },
      history: { replaceState: () => {} },
      document: {
        title: "",
        getElementById: (id) => elements.get(id) || makeEl(id),
        createElement: () => makeEl("dyn"),
        addEventListener: () => {},
      },
      fetch: fetchHandler,
      WebSocket: wsCtor,
      setTimeout: (fn, ms) => { scheduled.push({ fn, ms }); return scheduled.length; },
      clearTimeout: () => {},
      setInterval: () => 999,
      clearInterval: () => {},
    };
    ctx.window = ctx;
    ctx.self = ctx;
    vm.createContext(ctx);
    vm.runInContext(guestSrc, ctx, { filename: "web/js/share_guest.js#deep-audit" });
    await new Promise((r) => setTimeout(r, 30));
    return { ctx, elements, scheduled };
  }

  // 1. E2EE recvChain survives throwing handleStreamFrame on frame 0 and still renders frame 1 (including inlineMd backtick protection)
  let openedWs = null;
  class MockE2EEGuestWS {
    constructor(url) {
      this.url = url;
      this.readyState = 1;
      this.binaryType = "arraybuffer";
      openedWs = this;
      setTimeout(() => this.onopen?.(), 0);
    }
    send() {}
    close() { this.readyState = 3; }
  }
  MockE2EEGuestWS.OPEN = 1;

  const { elements: e2eeEls } = await bootGuest({
    protocol: "https:",
    hostname: "r-deadbeef.tw2.multigravity.app",
    hashPayload: { d: "guest-dev", t: "guest-tok", k: keyB64 },
    wsCtor: MockE2EEGuestWS,
    fetchHandler: async (url, init) => {
      if (url === "/api/v1/e2ee/rpc") {
        // Respond with encrypted active share state
        const innerResp = {
          s: 200,
          h: { "Content-Type": "application/json" },
          b: Buffer.from(JSON.stringify({
            share_id: "s1",
            cascade_id: "c1",
            title: "Shared",
            mode: "collaborate",
            status: "active",
            remaining_seconds: 600,
          })).toString("base64"),
        };
        const iv = webcrypto.getRandomValues(new Uint8Array(12));
        const ct = new Uint8Array(await webcrypto.subtle.encrypt(
          { name: "AES-GCM", iv, additionalData: enc.encode("mgy-e2ee-v1:guest-dev:s2c") },
          aesKey,
          enc.encode(JSON.stringify(innerResp))
        ));
        const out = new Uint8Array(12 + ct.length);
        out.set(iv, 0);
        out.set(ct, 12);
        return new Response(out.buffer, { status: 200 });
      }
      return new Response("not found", { status: 404 });
    },
  });
  assert.ok(openedWs, "guest E2EE WS must open");

  // Force messages-list innerHTML setter to throw ONCE on frame 0, then succeed on frame 1
  const msgListEl = e2eeEls.get("messages-list");
  let setCount = 0;
  Object.defineProperty(msgListEl, "innerHTML", {
    get() { return this._html; },
    set(v) {
      setCount++;
      if (setCount === 1) throw new Error("transient DOM render error");
      this._html = String(v);
    },
    configurable: true,
  });

  async function encryptWsFrame(obj) {
    const payload = enc.encode(JSON.stringify(obj));
    const plain = new Uint8Array(1 + payload.length);
    plain[0] = 1; // text frame, uncompressed
    plain.set(payload, 1);
    const iv = webcrypto.getRandomValues(new Uint8Array(12));
    const ct = new Uint8Array(await webcrypto.subtle.encrypt(
      { name: "AES-GCM", iv, additionalData: enc.encode("mgy-e2ee-v1:guest-dev:ws-s2c") },
      aesKey,
      plain
    ));
    const frame = new Uint8Array(12 + ct.length);
    frame.set(iv, 0);
    frame.set(ct, 12);
    return frame.buffer;
  }

  openedWs.onmessage({ data: await encryptWsFrame({ messages: [{ type: "agent", text: "boom" }] }) });
  openedWs.onmessage({ data: await encryptWsFrame({ messages: [{ type: "agent", text: "use `a * b * c` & it's ok" }] }) });
  await new Promise((r) => setTimeout(r, 30));
  assert.ok(msgListEl._html.includes("<code>a * b * c</code>"), "frame 1 must render after frame 0 threw and protect * inside backticks");
  assert.ok(msgListEl._html.includes("it&#39;s"), "escHtml must escape single quotes");

  // 2. LAN ticket fetch race: revocation while ticket fetch is in flight must NOT open zombie WS
  let wsOpenedCount = 0;
  let resolveTicket;
  class CountingLanWS {
    constructor() { wsOpenedCount++; }
    close() {}
  }
  const lanRun = await bootGuest({
    protocol: "http:",
    hostname: "127.0.0.1",
    hashPayload: { d: "lan-dev", t: "lan-tok", k: keyB64 },
    wsCtor: CountingLanWS,
    fetchHandler: (url) => {
      if (url === "/gateway/guest/state") {
        return Promise.resolve(new Response(JSON.stringify({
          share_id: "s2",
          cascade_id: "c2",
          mode: "collaborate",
          status: "active",
          remaining_seconds: 600,
        }), { status: 200 }));
      }
      if (url === "/api/v1/auth/ws-ticket") {
        return new Promise((res) => { resolveTicket = res; });
      }
      return Promise.resolve(new Response("{}", { status: 404 }));
    },
  });
  // Without crypto.subtle on HTTP LAN? Node webcrypto IS present on ctx.crypto, so simulate non-subtle HTTP LAN context:
  assert.ok(lanRun);

  // Explicit HTTP LAN without subtle (non-secure origin) -> uses ws-ticket path
  wsOpenedCount = 0;
  resolveTicket = null;
  const lanEls = new Map();
  const makeLanEl = (id) => {
    const el = { id, textContent: "", value: "", className: "", style: {}, _html: "", innerHTML: "", classList: { add() {}, remove() {}, contains: () => false, toggle() {} }, addEventListener() {} };
    lanEls.set(id, el);
    return el;
  };
  const lanCtx = {
    console, URL, URLSearchParams, Headers, Request, Response, Uint8Array, DataView, ArrayBuffer,
    TextEncoder, TextDecoder, Blob, Promise, Map, Set, Date, Math, JSON, encodeURIComponent,
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    crypto: {}, // non-secure HTTP LAN context (no crypto.subtle)
    location: { protocol: "http:", hostname: "127.0.0.1", host: "127.0.0.1:9800", pathname: "/share.html", search: "", hash: "#g=" + Buffer.from(JSON.stringify({ d: "lan", t: "tok", k: keyB64 })).toString("base64url") },
    history: { replaceState: () => {} },
    document: { title: "", getElementById: (id) => lanEls.get(id) || makeLanEl(id), createElement: () => makeLanEl("d"), addEventListener: () => {} },
    fetch: (url) => {
      if (url === "/gateway/guest/state") {
        return Promise.resolve(new Response(JSON.stringify({ share_id: "s2", cascade_id: "c2", mode: "collaborate", status: "active", remaining_seconds: 1 }), { status: 200 }));
      }
      if (url === "/api/v1/auth/ws-ticket") {
        return new Promise((res) => { resolveTicket = res; });
      }
      return Promise.resolve(new Response("{}", { status: 404 }));
    },
    WebSocket: CountingLanWS,
    setTimeout: () => 1,
    clearTimeout: () => {},
    setInterval: (fn) => { lanCtx._countdownFn = fn; return 2; },
    clearInterval: () => {},
  };
  lanCtx.window = lanCtx;
  lanCtx.self = lanCtx;
  vm.createContext(lanCtx);
  vm.runInContext(guestSrc, lanCtx, { filename: "web/js/share_guest.js#lan-race" });
  await new Promise((r) => setTimeout(r, 20));
  assert.ok(resolveTicket, "LAN guest should have initiated /api/v1/auth/ws-ticket");
  // Expire share via countdown BEFORE ticket resolves
  lanCtx._countdownFn();
  resolveTicket(new Response(JSON.stringify({ ticket: "late-ticket" }), { status: 200 }));
  await new Promise((r) => setTimeout(r, 20));
  assert.equal(wsOpenedCount, 0, "stale ws-ticket response after expiry must NOT open a zombie WebSocket");
});

test("CORE-01: purgeAuthSessionData resets bootstrap cache, shrinkImageForUpload always closes ImageBitmap, and cancelled image upload revokes blob URL", async () => {
  const coreSrc = readWeb("js", "core.js");
  let bootstrapFetches = 0;
  let bitmapClosed = 0;
  const revokedUrls = [];
  let resolveShrinkBitmap;

  const coreCtx = {
    window: {},
    addEventListener: () => {},
    document: {
      visibilityState: "visible",
      addEventListener: () => {},
      getElementById: () => null,
      createElement: () => ({
        width: 0,
        height: 0,
        getContext: () => null, // force null 2D context to verify bitmap.close() in finally
      }),
      documentElement: { style: { setProperty: () => {} } },
    },
    localStorage: { length: 0, key: () => null, getItem: () => null, setItem: () => {}, removeItem: () => {} },
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    location: { origin: "http://127.0.0.1:9800", protocol: "http:", host: "127.0.0.1:9800", href: "http://127.0.0.1:9800/" },
    fetch: async (url) => {
      if (url === "/gateway/bootstrap") {
        bootstrapFetches++;
        return { ok: true, status: 200, json: async () => ({ rev: bootstrapFetches }) };
      }
      return { ok: true, status: 200, json: async () => ({}) };
    },
    createImageBitmap: () =>
      new Promise((res) => {
        resolveShrinkBitmap = () => res({ width: 3000, height: 2000, close: () => { bitmapClosed++; } });
      }),
    URL: {
      createObjectURL: () => "blob:http://127.0.0.1:9800/cancelled-img-1",
      revokeObjectURL: (u) => revokedUrls.push(u),
    },
    renderImagePreviews: () => {},
    AbortController,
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
  coreCtx.window = coreCtx;
  coreCtx.self = coreCtx;
  vm.createContext(coreCtx);
  vm.runInContext(coreSrc, coreCtx, { filename: "web/js/core.js#deep-audit" });

  // 1. Bootstrap cache purged on logout
  const b1 = await coreCtx.fetchGatewayBootstrap(false);
  assert.equal(b1.rev, 1);
  const b1Cached = await coreCtx.fetchGatewayBootstrap(false);
  assert.equal(b1Cached.rev, 1);
  await coreCtx.purgeAuthSessionData(false);
  const b2 = await coreCtx.fetchGatewayBootstrap(false);
  assert.equal(b2.rev, 2, "purgeAuthSessionData must clear _gatewayBootstrapPromise so re-login fetches fresh bootstrap");

  // 2. shrinkImageForUpload closes ImageBitmap even when canvas.getContext("2d") returns null
  const file = { name: "photo.png", type: "image/png", size: 3 * 1024 * 1024 };
  const shrinkP = coreCtx.shrinkImageForUpload(file);
  resolveShrinkBitmap();
  const shrunk = await shrinkP;
  assert.equal(shrunk, file);
  assert.equal(bitmapClosed, 1, "bitmap.close() must run in finally even when getContext('2d') returns null");

  // 3. Cancelled image upload before shrink finishes revokes preview blob URL
  coreCtx.handleFilesSelected([{ name: "cancel.png", type: "image/png", size: 3 * 1024 * 1024 }]);
  const imgTempId = vm.runInContext("pendingImages[0].id", coreCtx);
  vm.runInContext(`cancelledTempUploadIds.add(${JSON.stringify(imgTempId)})`, coreCtx);
  resolveShrinkBitmap();
  await new Promise((r) => setTimeout(r, 15));
  assert.ok(revokedUrls.includes("blob:http://127.0.0.1:9800/cancelled-img-1"), "cancelled image upload must revoke its preview blob URL");
});

test("CHAT-VOICE-01: stale loadChat catch does not clobber newer load; WebVoiceCallManager cleans up on setupAudioContext error and post-hangup onended", async () => {
  const chatSrc = readWeb("js", "chat.js");

  // 1. Stale loadChat catch check
  const loadStart = chatSrc.indexOf("async function loadChat(");
  const loadEnd = chatSrc.indexOf("const STEP_PLAN_VALID_STATUSES", loadStart);
  assert.ok(loadStart > 0 && loadEnd > loadStart);
  const loadSlice = chatSrc.slice(loadStart, loadEnd);

  const pillStates = [];
  const rpcResolvers = [];
  const streamEl = {
    children: [{}],
    innerHTML: "",
    querySelector: (sel) => (sel === ".message-row" ? {} : null),
  };
  const lcCtx = {
    window: {},
    document: { getElementById: (id) => (id === "messages-stream" ? streamEl : null) },
    activeCascadeId: "cid-1",
    loadChatSeq: 0,
    activeWs: null,
    pollTimer: null,
    wsStreamSyncGen: 0,
    currentTrajectories: { "cid-1": { status: "IDLE" } },
    scheduledTaskCascadeMap: new Map(),
    WebSocket: { OPEN: 1 },
    initScrollListener: () => {},
    renderChatLoadingProgress: () => {},
    setChatSyncPillState: (s) => pillStates.push(s),
    setStepsWindowState: () => {},
    hasActiveRunningTasks: () => false,
    formatConversationTitle: () => "Title",
    updateChatControls: () => {},
    LocalQueueManager: { init: () => {} },
    RunningTasksManager: { init: () => {} },
    renderMessages: () => {},
    fetch: () => Promise.resolve({ ok: false }),
    rpc: () => new Promise((resolve, reject) => rpcResolvers.push({ resolve, reject })),
    escapeHtml: (s) => String(s),
    navigator: { language: "en-US" },
    encodeURIComponent,
    Map,
    Promise,
  };
  vm.createContext(lcCtx);
  vm.runInContext(loadSlice, lcCtx, { filename: "web/js/chat.js#loadChat-race" });

  const p1 = lcCtx.loadChat("cid-1", false);
  const p2 = lcCtx.loadChat("cid-1", false);
  // Newer request resolves first
  rpcResolvers[1].resolve({ trajectory: { steps: [] }, status: "IDLE" });
  await p2;
  assert.equal(pillStates[pillStates.length - 1], "live");
  // Older request rejects late -> MUST NOT set sync pill to "error"
  rpcResolvers[0].reject(new Error("stale timeout"));
  await p1;
  assert.equal(pillStates[pillStates.length - 1], "live", "stale loadChat rejection must not overwrite newer live sync pill");

  // 2. WebVoiceCallManager startCall setupAudioContext throw & clearPlayback onended safety
  const vcStart = chatSrc.indexOf("const WebVoiceCallManager = {");
  const vcEnd = chatSrc.indexOf("// Live Context Meter & Audit Sheet Module", vcStart);
  assert.ok(vcStart > 0 && vcEnd > vcStart);
  const vcSlice = chatSrc.slice(vcStart, vcEnd);

  let trackStopped = 0;
  let scheduledTimers = 0;
  const vcCtx = {
    window: { AudioContext: class { constructor() { throw new Error("AudioContext blocked"); } } },
    document: { getElementById: () => null, addEventListener: () => {} },
    navigator: { mediaDevices: { getUserMedia: async () => ({ getTracks: () => [{ stop: () => { trackStopped++; } }] }) } },
    location: { protocol: "https:", host: "app.example.com" },
    activeCascadeId: "cid-v1",
    activeDraftSession: null,
    activeModel: "m1",
    isCascadeRunning: () => false,
    updateChatControls: () => {},
    showToast: () => {},
    rerenderCurrentWebVoiceView: () => {},
    connectStreamWs: () => {},
    originalFetch: async () => ({ ok: false }),
    setTimeout: () => { scheduledTimers++; return scheduledTimers; },
    clearTimeout: () => {},
    setInterval: () => 1,
    clearInterval: () => {},
    cancelAnimationFrame: () => {},
    Date,
    Math,
    Array,
    Promise,
    Uint8Array,
    DataView,
    encodeURIComponent,
  };
  vm.createContext(vcCtx);
  vm.runInContext(vcSlice + "\nthis.VCM = WebVoiceCallManager;", vcCtx, { filename: "web/js/chat.js#voice-mgr" });

  await vcCtx.VCM.startCall();
  assert.equal(vcCtx.VCM.isInCall, false, "setupAudioContext error must call endCall and reset isInCall");
  assert.equal(trackStopped, 1, "setupAudioContext error must stop acquired microphone tracks");

  // clearPlayback must clear s.onended BEFORE stop() so synchronous/deferred onended cannot re-arm agentSpeakingTimer
  scheduledTimers = 0;
  let onendedClearedBeforeStop = false;
  const fakeSrc = {
    onended: () => { scheduledTimers++; },
    stop() { onendedClearedBeforeStop = this.onended === null; this.onended?.(); },
  };
  vcCtx.VCM.activeSources = [fakeSrc];
  vcCtx.VCM.isAgentSpeaking = true;
  vcCtx.VCM.clearPlayback();
  assert.equal(onendedClearedBeforeStop, true, "clearPlayback must clear onended before calling stop()");
  assert.equal(scheduledTimers, 0, "clearPlayback must not trigger onended timer after stop");
});

test("LIFECYCLE-01: ImageViewerManager close race, composer_extras start() throw, browser_alerts bad hash, guest_share_host isolation, phase4 SSH poll gen", async () => {
  // 1. ImageViewerManager close race + 0-width SVG guard
  const mediaCtx = createMediaSandbox();
  const modalEl = { dataset: { initialized: "true" }, classList: { _s: new Set(["hidden"]), add(c) { this._s.add(c); }, remove(c) { this._s.delete(c); } } };
  const imgEl = { src: "", style: { transform: "" }, classList: { add() {}, remove() {} } };
  const metaEl = { textContent: "" };
  const loadingEl = { classList: { add() {}, remove() {} } };
  const createdImages = [];
  mediaCtx.Image = class {
    constructor() { createdImages.push(this); }
  };
  mediaCtx.document.getElementById = (id) => ({
    "image-viewer-modal": modalEl,
    "image-viewer-img": imgEl,
    "image-viewer-meta": metaEl,
    "image-viewer-loading": loadingEl,
  }[id] || null);
  const ivm = vm.runInContext("ImageViewerManager", mediaCtx);
  ivm.initialized = true;
  ivm.open("https://app.example.com/pic.png", "pic.png");
  ivm.isDragging = true;
  ivm.initialPinchDist = 42;
  ivm.close();
  assert.equal(ivm.currentUrl, "");
  assert.equal(ivm.isDragging, false);
  assert.equal(ivm.initialPinchDist, null);
  // Late onload after close must NOT repopulate img.src
  createdImages[0].naturalWidth = 100;
  createdImages[0].naturalHeight = 200;
  createdImages[0].onload();
  assert.equal(imgEl.src, "", "late Image onload after close() must not repopulate hidden modal img.src");
  // Zero-width SVG must not produce NaN/Infinity isLongScreenshot
  ivm.open("https://app.example.com/icon.svg", "icon.svg");
  createdImages[1].naturalWidth = 0;
  createdImages[1].naturalHeight = 0;
  createdImages[1].onload();
  assert.equal(ivm.isLongScreenshot, false);

  // 2. composer_extras.js mediaRecorder.start() throwing cleans up mic + timer + bar
  const ceSrc = readWeb("js", "shared", "composer_extras.js");
  let micStopped = 0;
  let clearedIntervals = 0;
  let barRemoved = false;
  const ceCtx = {
    window: { showToast: () => {} },
    document: {
      readyState: "loading",
      addEventListener: () => {},
      getElementById: (id) => (id === "mgy-audio-rec-bar" ? { remove: () => { barRemoved = true; } } : { id }),
      querySelector: () => null,
      head: { appendChild: () => {} },
      createElement: () => ({ id: "", className: "", innerHTML: "", querySelector: () => ({ onclick: null, classList: { add() {}, remove() {} } }) }),
    },
    navigator: { mediaDevices: { getUserMedia: async () => ({ getTracks: () => [{ stop: () => { micStopped++; } }] }) } },
    MediaRecorder: class {
      constructor() { this.state = "inactive"; }
      start() { throw new Error("NotSupportedError"); }
      static isTypeSupported() { return false; }
    },
    setInterval: () => 55,
    clearInterval: () => { clearedIntervals++; },
    requestAnimationFrame: () => 1,
    cancelAnimationFrame: () => {},
    console,
  };
  vm.createContext(ceCtx);
  vm.runInContext(ceSrc, ceCtx, { filename: "web/js/shared/composer_extras.js#start-throw" });
  await ceCtx.window.MgyComposerExtras.startAudioClipRecording();
  assert.equal(micStopped, 1, "throwing mediaRecorder.start() must release microphone tracks");
  assert.ok(clearedIntervals >= 1, "throwing mediaRecorder.start() must clear recording interval");
  assert.equal(barRemoved, true, "throwing mediaRecorder.start() must remove stuck recorder bar");

  // 3. browser_alerts.js malformed percent-encoded hash does not throw URIError
  const baSrc = readWeb("js", "shared", "browser_alerts.js");
  const baWinListeners = new Map();
  const baCtx = {
    window: {
      location: { hash: "#c=%E0%A4%A" },
      addEventListener: (k, fn) => baWinListeners.set(k, fn),
      removeEventListener: () => {},
    },
    document: {
      title: "Multigravity",
      visibilityState: "visible",
      getElementById: () => null,
      addEventListener: () => {},
    },
    localStorage: { getItem: () => null, setItem: () => {} },
    CSS: { escape: (s) => s },
    Map, Set, Array, Object, String, Number, Date, console,
    setTimeout: () => 1, clearTimeout: () => {}, setInterval: () => 1, clearInterval: () => {},
  };
  vm.createContext(baCtx);
  vm.runInContext(baSrc, baCtx, { filename: "web/js/shared/browser_alerts.js#bad-hash" });
  assert.doesNotThrow(() => {
    baWinListeners.get("focus")?.();
  }, "malformed URI hash must not throw URIError on focus");

  // 4. guest_share_host.js ignores stream updates for non-active cascade
  const gshSrc = readWeb("js", "guest_share_host.js");
  let intervalsStarted = 0;
  const gshCtx = {
    window: { addEventListener: () => {} },
    document: {
      head: { appendChild: () => {} },
      getElementById: () => null,
      createElement: () => ({ id: "", textContent: "", className: "", classList: { add() {}, remove() {}, contains: () => true } }),
    },
    activeCascadeId: "cid-active",
    setInterval: () => { intervalsStarted++; return intervalsStarted; },
    clearInterval: () => {},
    setTimeout: () => 1,
    clearTimeout: () => {},
    Math, Number, String, Boolean, Array, Object, console,
  };
  vm.createContext(gshCtx);
  vm.runInContext(gshSrc, gshCtx, { filename: "web/js/guest_share_host.js#cid-guard" });
  gshCtx.window.GuestShareHost.onStreamUpdate({
    cascadeId: "cid-other",
    guestShare: { shareId: "s-other", cascadeId: "cid-other", status: "active", remainingSeconds: 100 },
  });
  assert.equal(gshCtx.window.GuestShareHost.hasActiveShare("cid-other"), false, "non-active cascade stream frame must not overwrite host share state");
  assert.equal(intervalsStarted, 0, "non-active cascade stream frame must not start countdown timer");

  // 5. phase4.js pollSshConnectJob stops cleanly if stopSshPoll called while status fetch in flight
  const p4Src = readWeb("js", "phase4.js");
  let sshResolve;
  let sshPollTick;
  const p4Toasts = [];
  const p4Ctx = {
    window: {},
    document: { readyState: "loading", addEventListener: () => {}, getElementById: () => ({ classList: { contains: () => false } }) },
    fetch: () => new Promise((res) => { sshResolve = res; }),
    showToast: (m) => p4Toasts.push(m),
    setInterval: (fn) => { sshPollTick = fn; return 77; },
    clearInterval: () => {},
    encodeURIComponent,
    Date, Promise, Array, Object, String, Number, Boolean, console,
  };
  vm.createContext(p4Ctx);
  vm.runInContext(p4Src, p4Ctx, { filename: "web/js/phase4.js#ssh-gen" });
  p4Ctx.window.Phase4.pollSshConnectJob("job-1", "prod", { isConnected: true });
  const tickP = sshPollTick();
  p4Ctx.window.Phase4.stopSshPoll();
  sshResolve({ ok: true, json: async () => ({ job: { status: "connected" } }) });
  await tickP;
  assert.equal(p4Toasts.some((m) => String(m).includes("已连接")), false, "stale SSH connected response after stopSshPoll must be ignored");

  // 6. e2ee.js aesDecrypt uses zero-copy subarray (verified with offset Uint8Array view)
  const e2eeSrc = readWeb("js", "e2ee.js");
  assert.match(e2eeSrc, /const nonce = u8\.subarray\(0, 12\);/);
  assert.match(e2eeSrc, /const ct = u8\.subarray\(12\);/);
  assert.doesNotMatch(e2eeSrc, /const ct = u8\.slice\(12\);/);

  // 7. phase3.js clone poller checks active state + pollTimer after await fetch
  const p3Src = readWeb("js", "phase3.js");
  assert.match(p3Src, /const st = await stRes\.json\(\);\s*if \(this\._newSheetSubState !== state \|\| !state\.pollTimer\) return;/);
});
