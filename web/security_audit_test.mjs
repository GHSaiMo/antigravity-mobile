import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { webcrypto } from "node:crypto";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const e2eeSource = fs.readFileSync(path.join(__dirname, "js", "e2ee.js"), "utf8");
const swSource = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");
const mediaSource = fs.readFileSync(path.join(__dirname, "js", "media.js"), "utf8");
const sandboxHtml = fs.readFileSync(path.join(__dirname, "js", "embed_sandbox.html"), "utf8");

function makeE2EESandbox({
  origin = "https://r-deadbeef.tw2.multigravity.app",
  storageEntries = [],
  sessionEntries = [],
  nativeFetchImpl = null,
} = {}) {
  const u = new URL(origin);
  const storage = new Map(storageEntries);
  const sess = new Map(sessionEntries);
  const nativeFetchCalls = [];
  const nativeWsCalls = [];
  const swMessages = [];

  class MockNativeWS extends EventTarget {
    constructor(url, protocols) {
      super();
      this.url = url;
      this.protocols = protocols;
      this.readyState = 1;
      this.binaryType = "arraybuffer";
      this.sent = [];
      nativeWsCalls.push(this);
    }
    send(d) { this.sent.push(d); }
    close(code, reason) {
      this.readyState = 3;
      this.closedWith = { code, reason };
    }
  }
  MockNativeWS.CONNECTING = 0;
  MockNativeWS.OPEN = 1;
  MockNativeWS.CLOSING = 2;
  MockNativeWS.CLOSED = 3;

  const sandbox = {
    console,
    URL,
    URLSearchParams,
    Request,
    Response,
    Headers,
    Blob,
    Event,
    EventTarget,
    MessageEvent,
    CloseEvent: class CloseEvent extends Event {
      constructor(t, init = {}) { super(t); Object.assign(this, init); }
    },
    TextEncoder,
    TextDecoder,
    Uint8Array,
    ArrayBuffer,
    DataView,
    Promise,
    Set,
    Map,
    Error,
    TypeError,
    setTimeout,
    clearTimeout,
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    crypto: webcrypto,
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    sessionStorage: {
      getItem: (k) => (sess.has(k) ? sess.get(k) : null),
      setItem: (k, v) => sess.set(k, String(v)),
      removeItem: (k) => sess.delete(k),
    },
    navigator: {
      languages: ["en-US"],
      language: "en-US",
      serviceWorker: {
        controller: { postMessage: (msg) => swMessages.push(msg) },
        addEventListener: () => {},
        getRegistration: async () => null,
      },
    },
    document: { cookie: "" },
    history: { replaceState: () => {} },
    location: {
      protocol: u.protocol,
      hostname: u.hostname,
      host: u.host,
      origin: u.origin,
      pathname: "/",
      search: "",
      hash: "",
      href: u.origin + "/",
      replace: () => {},
    },
    WebSocket: MockNativeWS,
    fetch: async (input, init) => {
      const urlStr = typeof input === "string" ? input : input.url;
      nativeFetchCalls.push({ url: urlStr, init });
      if (nativeFetchImpl) return await nativeFetchImpl(input, init);
      return new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } });
    },
  };
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(e2eeSource, sandbox, { filename: "web/js/e2ee.js" });
  return { sandbox, storage, sess, nativeFetchCalls, nativeWsCalls, swMessages };
}

async function encryptS2C(aesKey, deviceId, innerObj) {
  const plain = new TextEncoder().encode(JSON.stringify(innerObj));
  const iv = webcrypto.getRandomValues(new Uint8Array(12));
  const aad = new TextEncoder().encode(`mgy-e2ee-v1:${deviceId}:s2c`);
  const ct = new Uint8Array(await webcrypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData: aad }, aesKey, plain));
  const wire = new Uint8Array(12 + ct.length);
  wire.set(iv, 0);
  wire.set(ct, 12);
  return wire;
}

test("e2ee.js fails closed on relay origins for missing pubkey pairing and unauthenticated fetch/WS while keeping bypass & LAN functional", async () => {
  // 1. Relay origin without creds: pairing fails closed when /healthz omits e2ee_pub (no plaintext /api/v1/auth/pair)
  const relay = makeE2EESandbox({
    origin: "https://r-deadbeef.tw2.multigravity.app",
    sessionEntries: [["mgy_portal_sso_tried", "1"]],
    nativeFetchImpl: async (input) => {
      const urlStr = typeof input === "string" ? input : input.url;
      if (urlStr === "/healthz") {
        return new Response(JSON.stringify({ status: "ok" }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (urlStr.startsWith("/i18n/")) {
        return new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } });
      }
      return new Response("unexpected", { status: 500 });
    },
  });

  await assert.rejects(
    () => relay.sandbox.window.fetch("/api/v1/auth/pair", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ pairing_code: "123456" }),
    }),
    /refusing plaintext pairing/i
  );
  assert.equal(
    relay.nativeFetchCalls.some((c) => c.url.includes("/api/v1/auth/pair")),
    false,
    "relay pairing without gateway e2ee_pub must never fall back to plaintext /api/v1/auth/pair"
  );

  // 2. Relay origin without creds: API fetch returns synthetic 401 and never hits nativeFetch
  const beforeCount = relay.nativeFetchCalls.length;
  const apiResp = await relay.sandbox.window.fetch("/gateway/cascade/list");
  assert.equal(apiResp.status, 401);
  assert.equal(apiResp.headers.get("X-Mgy-Error"), "e2ee_unauthenticated");
  assert.equal(relay.nativeFetchCalls.length, beforeCount, "unauthenticated relay API fetch must fail closed locally");

  // 3. Bypass paths (/i18n/*, /healthz) still work on relay origin without creds
  const staticResp = await relay.sandbox.window.fetch("/i18n/en.json?v=16");
  assert.equal(staticResp.status, 200);
  assert.equal(relay.nativeFetchCalls.length, beforeCount + 1);

  // 4. Relay origin without creds: WebSocket returns fail-closed socket (code 4401) and never creates NativeWebSocket
  const ws = new relay.sandbox.window.WebSocket("wss://r-deadbeef.tw2.multigravity.app/gateway/events");
  assert.equal(relay.nativeWsCalls.length, 0, "unauthenticated relay WebSocket must never open plaintext NativeWebSocket");
  assert.equal(ws.readyState, 3);
  const closeCode = await new Promise((resolve) => {
    ws.onclose = (ev) => resolve(ev.code);
  });
  assert.equal(closeCode, 4401);

  // 5. Non-relay LAN origin without creds remains completely unaffected
  const lan = makeE2EESandbox({ origin: "http://127.0.0.1:9800" });
  const lanResp = await lan.sandbox.window.fetch("/gateway/cascade/list");
  assert.equal(lanResp.status, 200);
  assert.equal(lan.nativeFetchCalls.length, 1);
  const lanWs = new lan.sandbox.window.WebSocket("ws://127.0.0.1:9800/gateway/events");
  assert.equal(lan.nativeWsCalls.length, 1);
  assert.equal(lanWs.readyState, 1);
});

test("e2ee.js preserves keepalive (<60KB), enforces bin2 bounds, handles inner-401 revocation/subroute, and cleans up creds on logout", async () => {
  const rawKey = webcrypto.getRandomValues(new Uint8Array(32));
  const keyB64 = Buffer.from(rawKey).toString("base64");
  const aesKey = await webcrypto.subtle.importKey("raw", rawKey, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);

  let nextReplyMode = "ok";
  const relay = makeE2EESandbox({
    origin: "https://r-deadbeef.tw2.multigravity.app",
    storageEntries: [
      ["agy_e2ee_device_id", "dev-1"],
      ["agy_e2ee_key_b64", keyB64],
      ["agy_e2ee_bearer", "tok-1"],
      ["agy_e2ee_portal", "https://deadbeef.multigravity.app"],
      ["agy_e2ee_portal_synced", "dev-1"],
    ],
    sessionEntries: [["mgy_portal_sync_tried", "dev-1"]],
    nativeFetchImpl: async (input) => {
      const urlStr = typeof input === "string" ? input : input.url;
      if (urlStr === "/api/v1/e2ee/rpc") {
        if (nextReplyMode === "truncated_bin2") {
          const iv = webcrypto.getRandomValues(new Uint8Array(12));
          const aad = new TextEncoder().encode("mgy-e2ee-v1:dev-1:s2c");
          // Flag 0x01 + only 2 bytes (< 4 byte header)
          const badPlain = new Uint8Array([0x01, 0x00, 0x02]);
          const ct = new Uint8Array(await webcrypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData: aad }, aesKey, badPlain));
          const wire = new Uint8Array(12 + ct.length);
          wire.set(iv, 0);
          wire.set(ct, 12);
          return new Response(wire, { status: 200 });
        }
        if (nextReplyMode === "upstream_401") {
          const wire = await encryptS2C(aesKey, "dev-1", {
            s: 401,
            h: { "Content-Type": "application/json" },
            b: Buffer.from(JSON.stringify({ error: "unauthorized" })).toString("base64"),
          });
          return new Response(wire, { status: 200 });
        }
        if (nextReplyMode === "upstream_explicit_hdr_401") {
          const wire = await encryptS2C(aesKey, "dev-1", {
            s: 401,
            h: { "Content-Type": "application/json", "X-Mgy-Error": "invalid_auth" },
            b: Buffer.from(JSON.stringify({ error: "unauthorized" })).toString("base64"),
          });
          return new Response(wire, { status: 200 });
        }
        if (nextReplyMode === "revoked_401") {
          const wire = await encryptS2C(aesKey, "dev-1", {
            s: 401,
            h: { "Content-Type": "application/json" },
            b: Buffer.from(JSON.stringify({ error: "unauthorized: invalid or revoked token" })).toString("base64"),
          });
          return new Response(wire, { status: 200 });
        }
        const wire = await encryptS2C(aesKey, "dev-1", {
          s: 200,
          h: { "Content-Type": "application/json" },
          b: Buffer.from('{"ok":true}').toString("base64"),
        });
        return new Response(wire, { status: 200 });
      }
      return new Response("{}", { status: 200 });
    },
  });

  // 1. Small keepalive fetch forwards keepalive: true to /api/v1/e2ee/rpc
  const kaResp = await relay.sandbox.window.fetch("/gateway/drafts", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ text: "hello" }),
    keepalive: true,
  });
  assert.equal(kaResp.status, 200);
  const smallCall = relay.nativeFetchCalls.at(-1);
  assert.equal(smallCall.url, "/api/v1/e2ee/rpc");
  assert.equal(smallCall.init.keepalive, true);

  // 2. Large (>60KB) keepalive fetch omits keepalive to stay under browser 64KB cap
  const bigBody = JSON.stringify({ text: "a".repeat(65 * 1024) });
  await relay.sandbox.window.fetch("/gateway/drafts", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: bigBody,
    keepalive: true,
  });
  const bigCall = relay.nativeFetchCalls.at(-1);
  assert.equal(bigCall.init.keepalive, undefined);

  // 3. Truncated bin2 envelope throws explicit error instead of DataView RangeError / corrupt slice
  nextReplyMode = "truncated_bin2";
  await assert.rejects(
    () => relay.sandbox.window.fetch("/gateway/status"),
    /Truncated E2EE binary response/i
  );

  // 4. Upstream /api/exa.language_server_pb.* 401 without explicit gateway auth header must NOT wipe stored E2EE creds
  nextReplyMode = "upstream_401";
  const upResp = await relay.sandbox.window.fetch("/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", {
    method: "POST",
    body: "{}",
  });
  assert.equal(upResp.status, 401);
  assert.equal(relay.storage.get("agy_e2ee_device_id"), "dev-1", "upstream ConnectRPC 401 must preserve E2EE creds");

  // 4b. Explicit gateway X-Mgy-Error: invalid_auth header on upstream subroute MUST clear creds
  nextReplyMode = "upstream_explicit_hdr_401";
  const upHdrResp = await relay.sandbox.window.fetch("/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", {
    method: "POST",
    body: "{}",
  });
  assert.equal(upHdrResp.status, 401);
  assert.equal(relay.storage.has("agy_e2ee_device_id"), false, "explicit X-Mgy-Error: invalid_auth must clear E2EE creds even on upstream subroutes");

  // Re-seed creds to test body-based revocation on regular gateway route
  relay.storage.set("agy_e2ee_device_id", "dev-1");
  relay.storage.set("agy_e2ee_key_b64", keyB64);
  relay.storage.set("agy_e2ee_bearer", "tok-1");
  relay.storage.set("agy_e2ee_portal", "https://deadbeef.multigravity.app");
  relay.sess.set("mgy_portal_sync_tried", "dev-1");

  // 5. Gateway inner 401 "unauthorized: invalid or revoked token" clears creds, LS_PORTAL, SS_PORTAL_SYNC_TRIED, and notifies SW
  nextReplyMode = "revoked_401";
  const revResp = await relay.sandbox.window.fetch("/gateway/cascade/list");
  assert.equal(revResp.status, 401);
  assert.equal(relay.storage.has("agy_e2ee_device_id"), false);
  assert.equal(relay.storage.has("agy_e2ee_key_b64"), false);
  assert.equal(relay.storage.has("agy_e2ee_portal"), false);
  assert.equal(relay.sess.has("mgy_portal_sync_tried"), false);
  assert.equal(relay.swMessages.some((m) => m.type === "MGY_E2EE_CREDS" && m.creds === null), true);
});

test("sw.js fails closed on relay without creds, avoids duplicate Authorization, checks bin2/encBytes bounds, and does not turn 206 into 504", async () => {
  const listeners = new Map();
  let cachePutCalls = 0;
  let networkFetchCalls = [];

  const createSwHarness = ({ origin, idbCreds = null, idbForce = null, fetchImpl }) => {
    listeners.clear();
    cachePutCalls = 0;
    networkFetchCalls = [];
    const store = new Map();
    if (idbCreds) store.set("creds", idbCreds);
    if (idbForce) store.set("forceE2EE", idbForce);

    const fakeCache = {
      match: async () => undefined,
      put: async (_req, resp) => {
        cachePutCalls++;
        if (resp.status === 206) throw new TypeError("Partial response (status code 206) is unsupported");
      },
      addAll: async () => {},
    };
    const sandbox = {
      console,
      URL,
      Request,
      Response,
      Headers,
      Blob,
      Uint8Array,
      ArrayBuffer,
      DataView,
      TextEncoder,
      TextDecoder,
      Promise,
      Set,
      Map,
      atob: (s) => Buffer.from(s, "base64").toString("binary"),
      btoa: (s) => Buffer.from(s, "binary").toString("base64"),
      crypto: webcrypto,
      location: new URL(origin),
      navigator: { language: "en-US" },
      clients: { claim: () => {} },
      skipWaiting: () => {},
      caches: {
        open: async () => fakeCache,
        keys: async () => [],
        delete: async () => true,
      },
      indexedDB: {
        open: () => {
          const req = {};
          queueMicrotask(() => {
            req.result = {
              objectStoreNames: { contains: () => true },
              createObjectStore: () => {},
              transaction: () => ({
                objectStore: () => ({
                  get: (k) => {
                    const r = {};
                    queueMicrotask(() => { r.result = store.get(k); r.onsuccess?.(); });
                    return r;
                  },
                  put: (v, k) => store.set(k, v),
                  delete: (k) => store.delete(k),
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
        const u = typeof input === "string" ? input : input.url;
        networkFetchCalls.push({ url: u, init });
        return await fetchImpl(input, init);
      },
    };
    sandbox.self = sandbox;
    vm.createContext(sandbox);
    vm.runInContext(swSource, sandbox, { filename: "web/sw.js" });
    return sandbox;
  };

  // 1. Relay origin without creds -> /api/v1/files/raw fails closed with synthetic 401 (no network fetch)
  createSwHarness({
    origin: "https://r-deadbeef.tw2.multigravity.app/",
    idbCreds: null,
    fetchImpl: async () => new Response("should-not-hit", { status: 200 }),
  });
  let responded = null;
  listeners.get("fetch")({
    request: new Request("https://r-deadbeef.tw2.multigravity.app/api/v1/files/raw?uri=foo.png"),
    respondWith: (p) => { responded = p; },
    waitUntil: () => {},
  });
  const unauthResp = await responded;
  assert.equal(unauthResp.status, 401);
  assert.equal(networkFetchCalls.length, 0);

  // 2. Relay origin with creds: truncated encrypted body (<28 bytes) returns 502 instead of uncaught AES error
  const rawKey = webcrypto.getRandomValues(new Uint8Array(32));
  const keyB64 = Buffer.from(rawKey).toString("base64");
  const aesKey = await webcrypto.subtle.importKey("raw", rawKey, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);
  let capturedInnerHeaders = null;
  createSwHarness({
    origin: "https://r-deadbeef.tw2.multigravity.app/",
    idbCreds: { deviceId: "dev1", keyB64, bearer: "tok-fallback" },
    fetchImpl: async (input, init) => {
      if (input === "/api/v1/e2ee/rpc") {
        const wire = new Uint8Array(init.body);
        const aad = new TextEncoder().encode("mgy-e2ee-v1:dev1:c2s");
        const plain = new Uint8Array(await webcrypto.subtle.decrypt({ name: "AES-GCM", iv: wire.subarray(0, 12), additionalData: aad }, aesKey, wire.subarray(12)));
        const parsed = JSON.parse(new TextDecoder().decode(plain));
        capturedInnerHeaders = parsed.h;
        return new Response(new Uint8Array(10), { status: 200 }); // < 28 bytes
      }
      return new Response("ok", { status: 200 });
    },
  });
  responded = null;
  listeners.get("fetch")({
    request: new Request("https://r-deadbeef.tw2.multigravity.app/api/v1/files/raw?uri=foo.png", {
      headers: { authorization: "Bearer caller-token" },
    }),
    respondWith: (p) => { responded = p; },
    waitUntil: () => {},
  });
  const badEncResp = await responded;
  assert.equal(badEncResp.status, 502);
  // Must not duplicate Authorization when caller already sent lowercase authorization
  const authKeys = Object.keys(capturedInnerHeaders).filter((k) => k.toLowerCase() === "authorization");
  assert.equal(authKeys.length, 1);
  assert.equal(capturedInnerHeaders[authKeys[0]], "Bearer caller-token");

  // 3. HTTP 206 Partial Content on versioned static asset must not be turned into 504 by cache.put
  createSwHarness({
    origin: "http://127.0.0.1:9800/",
    fetchImpl: async () => new Response("partial", { status: 206 }),
  });
  responded = null;
  listeners.get("fetch")({
    request: new Request("http://127.0.0.1:9800/js/core.js?v=999"),
    respondWith: (p) => { responded = p; },
    waitUntil: () => {},
  });
  const partialResp = await responded;
  assert.equal(partialResp.status, 206);
  assert.equal(cachePutCalls, 0);
});

test("media.js blocks /\\ in isSafeURL, hardens sanitizeSVG (<use> fragment-only & scoped <style>), and preserves <plugin-card> inside code", () => {
  const makeNode = (tagName, attrs = {}, textContent = "") => {
    const attrMap = new Map(Object.entries(attrs));
    const node = {
      tagName,
      parentNode: {},
      textContent,
      children: [],
      get attributes() {
        return Array.from(attrMap.entries()).map(([name, value]) => ({ name, value }));
      },
      getAttribute(k) { return attrMap.has(k) ? attrMap.get(k) : null; },
      setAttribute(k, v) { attrMap.set(k, String(v)); },
      removeAttribute(k) { attrMap.delete(k); },
      remove() { this.removed = true; this.parentNode = null; },
      querySelectorAll() { return this.children; },
      get outerHTML() {
        const a = Array.from(attrMap.entries()).map(([k, v]) => ` ${k}="${v}"`).join("");
        const inner = this.children.filter((c) => !c.removed).map((c) => c.outerHTML).join("") + this.textContent;
        return `<${this.tagName}${a}>${inner}</${this.tagName}>`;
      },
    };
    return node;
  };

  let nextSvgTree = null;
  const ctx = {
    window: { location: { origin: "http://localhost:8080" }, matchMedia: () => ({ matches: false }) },
    location: { origin: "http://localhost:8080", host: "localhost:8080" },
    document: {},
    DOMParser: class {
      parseFromString() {
        return { querySelector: () => nextSvgTree };
      }
    },
    fetch: () => Promise.resolve({ json: () => Promise.resolve({}) }),
    URL,
    URLSearchParams,
    console,
    setTimeout,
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
  vm.runInNewContext(mediaSource, ctx, { filename: "web/js/media.js" });

  // 1. isSafeURL rejects /\, \/, //, \\, javascript: while allowing safe paths & http(s)
  assert.equal(ctx.isSafeURL("/\\evil.com/x"), false);
  assert.equal(ctx.isSafeURL("\\/evil.com/x"), false);
  assert.equal(ctx.isSafeURL("//evil.com/x"), false);
  assert.equal(ctx.isSafeURL("/safe/path"), true);
  assert.equal(ctx.isSafeURL("#section"), true);
  assert.equal(ctx.isSafeURL("https://example.com/a"), true);

  // 2. sanitizeSVG strips external <use href> & <use xlink:href>, preserves #local, and scopes <style>
  const svg = makeNode("svg", {});
  const useExt = makeNode("use", { href: "https://evil.example/sprite.svg#x" });
  const useSameOrigin = makeNode("use", { "xlink:href": "/api/v1/other#y" });
  const useFrag = makeNode("use", { href: "#local-shape" });
  const styleEl = makeNode(
    "style",
    {},
    "@font-face{font-family:x;src:url(https://evil.example/f.woff)} body{display:none} .node{fill:url(#grad);background:url(\"https://evil.example/p\");mask:url('https://evil.example/q');color:red}"
  );
  svg.children = [useExt, useSameOrigin, useFrag, styleEl];
  nextSvgTree = svg;

  const out = ctx.sanitizeSVG("<svg>...</svg>");
  assert.equal(useExt.getAttribute("href"), null);
  assert.equal(useSameOrigin.getAttribute("xlink:href"), null);
  assert.equal(useFrag.getAttribute("href"), "#local-shape");
  const scopeId = svg.getAttribute("id");
  assert.match(scopeId, /^mgy-svg-\d+$/);
  assert.ok(!styleEl.textContent.includes("@font-face"));
  assert.ok(styleEl.textContent.includes(`#${scopeId} body{display:none}`));
  assert.ok(styleEl.textContent.includes("url(#grad)"));
  assert.ok(styleEl.textContent.includes('url("about:invalid#")'), "double-quoted CSS url() replacement must close quote cleanly");
  assert.ok(styleEl.textContent.includes("url('about:invalid#')"), "single-quoted CSS url() replacement must close quote cleanly");
  assert.ok(styleEl.textContent.includes("color:red"));
  assert.ok(!styleEl.textContent.includes("https://evil.example/p"));
  assert.ok(out.includes(`id="${scopeId}"`));

  // 3. <plugin-card> inside fenced code block or inline backticks must stay literal code
  const md = [
    "```html",
    '<plugin-card catalog-id="example/plugin"></plugin-card>',
    "```",
    "",
    'Inline: `<plugin-card catalog-id="inline/plugin"></plugin-card>`',
    "",
    '<plugin-card catalog-id="live/plugin"></plugin-card>',
  ].join("\n");
  const rendered = ctx.renderMarkdown(md);
  assert.equal((rendered.match(/plugin-card-view/g) || []).length, 1, "only top-level <plugin-card> outside code should render as live card");
  assert.ok(rendered.includes("live/plugin"));
  assert.ok(rendered.includes("example/plugin"));
  assert.ok(rendered.includes("inline/plugin"));
});

test("embed_sandbox.html requires a non-empty #t= token before accepting render messages", () => {
  const scriptMatch = sandboxHtml.match(/<script>([\s\S]*?)<\/script>/i);
  assert.ok(scriptMatch, "expected inline bootstrap script in embed_sandbox.html");
  const scriptSrc = scriptMatch[1];

  const runSandbox = (hash) => {
    const listeners = [];
    const written = [];
    const posted = [];
    const parentWin = { postMessage: (msg, origin) => posted.push({ msg, origin }) };
    const win = {
      location: { hash },
      parent: parentWin,
      addEventListener: (ev, fn) => { if (ev === "message") listeners.push(fn); },
      removeEventListener: () => {},
    };
    const doc = {
      open: () => {},
      write: (html) => written.push(html),
      close: () => {},
    };
    const ctx = { window: win, location: win.location, document: doc, decodeURIComponent };
    vm.runInNewContext(scriptSrc, ctx, { filename: "web/js/embed_sandbox.html" });
    return { listeners, written, posted, parentWin };
  };

  // Without #t= token, render message must be rejected
  const noToken = runSandbox("");
  noToken.listeners[0]({ source: noToken.parentWin, data: { type: "mgy:embed-sandbox-render", token: "", html: "<p>hi</p>" } });
  assert.equal(noToken.written.length, 0);

  // With matching non-empty #t= token, render message succeeds
  const withToken = runSandbox("#t=abc123");
  withToken.listeners[0]({ source: withToken.parentWin, data: { type: "mgy:embed-sandbox-render", token: "wrong", html: "<p>no</p>" } });
  assert.equal(withToken.written.length, 0);
  withToken.listeners[0]({ source: withToken.parentWin, data: { type: "mgy:embed-sandbox-render", token: "abc123", html: "<p>ok</p>" } });
  assert.deepEqual(withToken.written, ["<p>ok</p>"]);
});

test("phase4.js applies post-upgrade &refresh=1 status and closes leaked remote browser sessions on mid-open close", async () => {
  const phase4Src = fs.readFileSync(path.join(__dirname, "js", "phase4.js"), "utf8");

  // 1. Verify startGwPoll post-upgrade &refresh=1 uses postStopGen rather than stale gen
  assert.match(phase4Src, /stopGwPoll\(\);\s*const postStopGen = this\._gwUpdatePollGen;/);
  assert.match(phase4Src, /if \(this\._gwUpdatePollGen === postStopGen && fr\.ok\) state\.gateway = await fr\.json\(\);/);

  // 2. Runtime verification of openBrowserTab closing remote session when viewer closes mid-open
  let resolveOpenFetch;
  const fetchCalls = [];
  const intervals = [];
  const ctx = {
    window: { addEventListener: () => {} },
    document: {
      visibilityState: "visible",
      getElementById: () => null,
      addEventListener: () => {},
    },
    location: { origin: "http://127.0.0.1:9800", host: "127.0.0.1:9800", protocol: "http:" },
    fetch: (url, init) => {
      fetchCalls.push({ url, init });
      if (url === "/gateway/browser/tabs") {
        return Promise.resolve({ ok: true, json: async () => ({ tabs: [{ tabId: "tab-1", active: true }] }) });
      }
      if (url === "/gateway/browser/open") {
        return new Promise((res) => { resolveOpenFetch = res; });
      }
      return Promise.resolve({ ok: true, json: async () => ({}) });
    },
    setInterval: (fn, ms) => { intervals.push({ fn, ms }); return intervals.length; },
    clearInterval: () => {},
    setTimeout,
    clearTimeout,
    URL,
    URLSearchParams,
    encodeURIComponent,
    console,
  };
  ctx.window.document = ctx.document;
  vm.runInNewContext(phase4Src, ctx, { filename: "web/js/phase4.js" });

  const p4 = ctx.window.Phase4;
  p4._bv.open = true;
  const openPromise = p4.openBrowserTab("tab-1", "");
  // Wait for /tabs to resolve and /open to be in flight
  await new Promise((r) => setTimeout(r, 10));
  p4.closeBrowserViewer();
  resolveOpenFetch({ ok: true, json: async () => ({ sessionId: "sess-99", tab: { tabId: "tab-1" } }) });
  await openPromise;

  const closeCall = fetchCalls.find((c) => c.url === "/gateway/browser/close");
  assert.ok(closeCall, "closing viewer mid-open must immediately close the newly opened remote browser session");
  assert.deepEqual(JSON.parse(closeCall.init.body), { sessionId: "sess-99", tabId: "tab-1" });
  assert.equal(intervals.length, 0, "closing viewer mid-open must not start an orphaned pollTimer");
});

test("chat/nav/actions/msgmenu/core/cockpit/phase3 race & lifecycle hardening guards remain intact", () => {
  const chatSrc = fs.readFileSync(path.join(__dirname, "js", "chat.js"), "utf8");
  const navSrc = fs.readFileSync(path.join(__dirname, "js", "nav.js"), "utf8");
  const actionsSrc = fs.readFileSync(path.join(__dirname, "js", "actions.js"), "utf8");
  const msgmenuSrc = fs.readFileSync(path.join(__dirname, "js", "msgmenu.js"), "utf8");
  const coreSrc = fs.readFileSync(path.join(__dirname, "js", "core.js"), "utf8");
  const cockpitSrc = fs.readFileSync(path.join(__dirname, "js", "cockpit.js"), "utf8");
  const phase3Src = fs.readFileSync(path.join(__dirname, "js", "phase3.js"), "utf8");

  // chat.js: loadChat staleness guard, scheduleRenderMessages cascadeId tag, closeActiveWs streamWsSeq bump, loadEarlierSteps anchor & loading reset, VoiceCallManager _callSeq
  assert.match(chatSrc, /const data = await rpc\("GetCascadeTrajectory", \{ cascadeId \}\);\s*if \(activeCascadeId !== cascadeId\) return;/);
  assert.match(chatSrc, /pendingRenderData = \{ steps, isRunning, cascadeId: targetCascadeId \};/);
  assert.match(chatSrc, /if \(opts\?\.bumpSeq !== false\) \{\s*streamWsSeq\+\+;/);
  assert.match(chatSrc, /if \(activeCascadeId !== cascadeId\) \{\s*setStepsWindowState\(cascadeId, \{ loading: false \}\);\s*return;\s*\}/);
  assert.match(chatSrc, /\.message-row\[data-step-index\]/);
  assert.match(chatSrc, /const callSeq = \(this\._callSeq = \(this\._callSeq \|\| 0\) \+ 1\);/);

  // nav.js: PersistentStepsCache live race guard, #chat-title-text languagechange fix
  assert.match(navSrc, /if \(alreadyLoadedLive\) return;/);
  assert.match(navSrc, /const titleEl = document\.getElementById\("chat-title-text"\);/);
  assert.doesNotMatch(navSrc, /getElementById\("chat-title"\)/);

  // actions.js: sendMessage stillOnSameTarget guard, handleProceed/cancelCurrentTask captured targetCascadeId, openMarkdownViewer openSeq
  assert.match(actionsSrc, /const stillOnSameTarget = sendCascadeId/);
  assert.match(actionsSrc, /async function handleProceed\(\) \{\s*if \(!currentCanProceed \|\| !currentProceedArtifactUri \|\| !activeCascadeId\) return;\s*const targetCascadeId = activeCascadeId;/);
  assert.match(actionsSrc, /async function cancelCurrentTask\(\) \{[\s\S]{0,160}const targetCascadeId = activeCascadeId;/);
  assert.match(actionsSrc, /const openSeq = \+\+markdownViewerOpenSeq;/);

  // msgmenu.js: row.id msgId lookup, mermaid + agent-embed hydration, disconnected row silent exit
  assert.match(msgmenuSrc, /return row\.id \|\| row\.getAttribute\("data-id"\)/);
  assert.match(msgmenuSrc, /renderAllMermaidDiagrams\(bodyEl\)/);
  assert.match(msgmenuSrc, /hydrateAllAgentEmbeds\(bodyEl\)/);
  assert.match(msgmenuSrc, /if \(!row\.isConnected\) return;/);

  // core.js: purgeAuthSessionData clears E2EE creds, ends voice call, uses clearMarkdownCache()
  assert.match(coreSrc, /window\.__MGY_E2EE__\.clearCreds\(\)/);
  assert.match(coreSrc, /WebVoiceCallManager\.endCall\(\)/);
  assert.match(coreSrc, /clearMarkdownCache\(\)/);

  // cockpit.js: quota quick-filter timer cancelled in cleanup
  assert.match(cockpitSrc, /clearTimeout\(attachTimer\);/);

  // phase3.js: activeTerminalWs checked before writing terminal log
  assert.match(phase3Src, /if \(this\.activeTerminalWs !== ws\) return;/);
});
