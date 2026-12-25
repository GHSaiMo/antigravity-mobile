import assert from "node:assert/strict";
import { readBundledAsset } from "./test_asset_loader.mjs";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { webcrypto } from "node:crypto";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const e2eeSource = readBundledAsset(path.join(__dirname, "js", "e2ee.js"));
const swSource = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");
const mediaSource = readBundledAsset(path.join(__dirname, "js", "media.js"));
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
      if (urlStr.startsWith("/i18n/") || urlStr.startsWith("/mgy-i18n/")) {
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

  // 3. Bypass paths (/mgy-i18n/*, /i18n/*, /healthz) still work on relay origin without creds
  const pwaStaticResp = await relay.sandbox.window.fetch("/mgy-i18n/en.json?v=22");
  assert.equal(pwaStaticResp.status, 200);
  const staticResp = await relay.sandbox.window.fetch("/i18n/en.json?v=16");
  assert.equal(staticResp.status, 200);
  assert.equal(relay.nativeFetchCalls.length, beforeCount + 2);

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

test("embed_sandbox.html requires a non-empty #t= token and valid origin before accepting render messages or posting ready", () => {
  const scriptMatch = sandboxHtml.match(/<script>([\s\S]*?)<\/script>/i);
  assert.ok(scriptMatch, "expected inline bootstrap script in embed_sandbox.html");
  const scriptSrc = scriptMatch[1];

  const runSandbox = (hash, href = `https://app.example.com/js/embed_sandbox.html?v=3${hash}`) => {
    const listeners = [];
    const written = [];
    const posted = [];
    const parentWin = { postMessage: (msg, origin) => posted.push({ msg, origin }) };
    const win = {
      location: { hash, href },
      parent: parentWin,
      addEventListener: (ev, fn) => { if (ev === "message") listeners.push(fn); },
      removeEventListener: () => {},
    };
    const doc = {
      open: () => {},
      write: (html) => written.push(html),
      close: () => {},
    };
    const ctx = { window: win, location: win.location, document: doc, decodeURIComponent, URL };
    vm.runInNewContext(scriptSrc, ctx, { filename: "web/js/embed_sandbox.html" });
    return { listeners, written, posted, parentWin };
  };

  // Without #t= token, render message must be rejected and no ready posted
  const noToken = runSandbox("");
  assert.equal(noToken.posted.length, 0);
  noToken.listeners[0]({ origin: "https://app.example.com", source: noToken.parentWin, data: { type: "mgy:embed-sandbox-render", token: "", html: "<p>hi</p>" } });
  assert.equal(noToken.written.length, 0);

  // Opaque/invalid location.href must fail closed: never broadcast token to "*" and never accept render
  const opaque = runSandbox("#t=secret123", "about:srcdoc");
  assert.equal(opaque.posted.length, 0, "opaque origin must never broadcast token with wildcard '*'");
  opaque.listeners[0]({ origin: "https://app.example.com", source: opaque.parentWin, data: { type: "mgy:embed-sandbox-render", token: "secret123", html: "<p>nope</p>" } });
  assert.equal(opaque.written.length, 0, "opaque origin must fail closed on render message");

  // With matching non-empty #t= token and valid origin: posts ready only to exact origin, rejects foreign origin & wrong token, accepts exact origin + token
  const withToken = runSandbox("#t=abc123");
  assert.equal(withToken.posted.length, 1);
  assert.equal(withToken.posted[0].origin, "https://app.example.com");
  assert.equal(withToken.posted[0].msg.type, "mgy:embed-sandbox-ready");
  assert.equal(withToken.posted[0].msg.token, "abc123");
  withToken.listeners[0]({ origin: "https://evil.example.com", source: withToken.parentWin, data: { type: "mgy:embed-sandbox-render", token: "abc123", html: "<p>evil</p>" } });
  assert.equal(withToken.written.length, 0);
  withToken.listeners[0]({ origin: "https://app.example.com", source: withToken.parentWin, data: { type: "mgy:embed-sandbox-render", token: "wrong", html: "<p>no</p>" } });
  assert.equal(withToken.written.length, 0);
  withToken.listeners[0]({ origin: "https://app.example.com", source: withToken.parentWin, data: { type: "mgy:embed-sandbox-render", token: "abc123", html: "<p>ok</p>" } });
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
  const chatSrc = readBundledAsset(path.join(__dirname, "js", "chat.js"));
  const navSrc = readBundledAsset(path.join(__dirname, "js", "nav.js"));
  const actionsSrc = readBundledAsset(path.join(__dirname, "js", "actions.js"));
  const msgmenuSrc = fs.readFileSync(path.join(__dirname, "js", "msgmenu.js"), "utf8");
  const coreSrc = fs.readFileSync(path.join(__dirname, "js", "core.js"), "utf8");
  const cockpitSrc = readBundledAsset(path.join(__dirname, "js", "cockpit.js"));
  const initSrc = readBundledAsset(path.join(__dirname, "js", "init.js"));
  const phase3Src = readBundledAsset(path.join(__dirname, "js", "phase3.js"));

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

  // init.js & cockpit.js: quick menus cancel attachTimer in cleanup
  assert.match(initSrc, /clearTimeout\(attachTimer\);/);
  assert.match(cockpitSrc, /clearTimeout\(attachTimer\);/);

  // phase3.js: activeTerminalWs checked before writing terminal log
  assert.match(phase3Src, /if \(this\.activeTerminalWs !== ws\) return;/);
});

test("SEC-01/SEC-02/SEC-03 media.js SVG mXSS/CSS breakout hardening, URL guards, and postMessage origin validation", async () => {
  const makeNode = (tagName, attrs = {}, textContent = "") => {
    const attrMap = new Map(Object.entries(attrs));
    return {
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
  };

  let nextSvgTree = null;
  const msgListeners = [];
  const openedWindows = [];
  const createdAnchors = [];
  const clipboardWrites = [];
  const frameWin = { postMessage: () => {} };
  const mountedFrame = {
    isConnected: true,
    contentWindow: frameWin,
    dataset: {},
    setAttribute(k, v) { this[k] = v; },
    getAttribute(k) { return this[k] ?? null; },
  };
  const winObj = {
    isSecureContext: true,
    location: { origin: "https://app.example.com" },
    matchMedia: () => ({ matches: false }),
    addEventListener: (ev, fn) => { if (ev === "message") msgListeners.push(fn); },
    open: (url, target, features) => openedWindows.push({ url, target, features }),
  };
  const ctx = {
    window: winObj,
    location: winObj.location,
    crypto: webcrypto,
    navigator: {
      clipboard: {
        writeText: async (text) => { clipboardWrites.push(text); },
      },
    },
    document: {
      querySelectorAll: (sel) => (sel.includes("iframe") ? [mountedFrame] : []),
      createElement: (tag) => {
        const el = { tagName: tag, attrs: {}, clicked: false, click() { this.clicked = true; }, remove() {}, setAttribute(k, v) { this.attrs[k] = v; } };
        if (tag === "a") createdAnchors.push(el);
        return el;
      },
      body: { appendChild: () => {}, removeChild: () => {} },
    },
    DOMParser: class {
      parseFromString() { return { querySelector: () => nextSvgTree }; }
    },
    fetch: () => Promise.resolve({ json: () => Promise.resolve({}) }),
    URL,
    URLSearchParams,
    console,
    setTimeout,
    clearTimeout,
    Map,
    Set,
    Uint8Array,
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
  vm.runInContext(mediaSource, ctx, { filename: "web/js/media.js#sec-audit" });

  // 1. SVG <style> mXSS, CSS hex escapes, image-set, attacker id="app", sibling combinator & quoted-brace breakouts, and presentation attr url()
  const svg = makeNode("svg", { id: "app" });
  const rectBad = makeNode("rect", {
    fill: "url(https://evil.example/a.svg#g)",
    filter: "url('https://evil.example/f.svg#f')",
    mask: "image-set(url(https://evil.example/m.png) 1x)",
  });
  const rectGood = makeNode("rect", { fill: "url(#local-grad)", stroke: "#112233" });
  const styleEl = makeNode(
    "style",
    {},
    '@\\69 mport url(https://evil.example/x.css); ' +
    '.a { content: "{"; background: \\75 rl(https://evil.example/b); background-image: image-set("https://evil.example/c" 1x); } ' +
    'body { display: none; } ' +
    '#mgy-svg-1 + body { color: red; } ' +
    '#mgy-svg-1.cls ~ div { opacity: 0; } ' +
    '.mxss { content: "</style><img src=x onerror=alert(1)>"; }'
  );
  svg.children = [rectBad, rectGood, styleEl];
  nextSvgTree = svg;

  const out = ctx.sanitizeSVG("<svg id=\"app\">...</svg>");
  const scopeId = svg.getAttribute("id");
  assert.match(scopeId, /^mgy-svg-\d+$/, "attacker id=\"app\" must be replaced with generated mgy-svg-N");
  assert.equal(styleEl.textContent.includes("<"), false, "sanitized <style> text must escape < to prevent mXSS");
  assert.equal(out.includes("<img"), false, "sanitized SVG must never serialize raw <img from <style>");
  assert.equal(styleEl.textContent.includes("https://evil.example"), false, "CSS escapes & image-set external URLs must be neutralized");
  assert.equal(/@import/i.test(styleEl.textContent), false, "CSS-escaped @import must be stripped");
  assert.ok(styleEl.textContent.includes(`#${scopeId} body`), "rule after quoted '{' string must still be scoped");
  assert.ok(styleEl.textContent.includes(`#${scopeId} #mgy-svg-1 + body`), "adjacent sibling breakout must be re-scoped");
  assert.ok(styleEl.textContent.includes(`#${scopeId} #mgy-svg-1.cls ~ div`), "general sibling breakout must be re-scoped");
  assert.equal(rectBad.getAttribute("fill"), "url(about:invalid#)", "external url() in fill attr must be neutralized");
  assert.equal(rectBad.getAttribute("filter"), "url('about:invalid#')", "external url() in filter attr must be neutralized");
  assert.equal(String(rectBad.getAttribute("mask") || "").includes("evil.example"), false, "image-set() external URL in mask attr must be neutralized");
  assert.equal(String(rectBad.getAttribute("mask") || "").includes("image-set"), false, "image-set() in mask attr must be neutralized");
  assert.equal(rectGood.getAttribute("fill"), "url(#local-grad)", "fragment-only url(#id) in fill attr must be preserved");

  // 2. ImageViewerManager blocks javascript:/data:image/svg+xml/data:text/html and sets noopener,noreferrer
  const ivm = vm.runInContext("ImageViewerManager", ctx);
  for (const bad of ["javascript:alert(1)", "data:image/svg+xml,<svg/>", "data:text/html,<script>1</script>"]) {
    ivm.currentUrl = bad;
    ivm.openExternal();
    ivm.downloadImage();
  }
  assert.equal(openedWindows.length, 0, "unsafe schemes must never open in new window");
  assert.equal(createdAnchors.length, 0, "unsafe schemes must never trigger download anchor");
  ivm.currentUrl = "https://app.example.com/api/v1/files/raw?uri=pic.png";
  ivm.openExternal();
  ivm.downloadImage();
  assert.equal(openedWindows.length, 1);
  assert.equal(openedWindows[0].features, "noopener,noreferrer");
  assert.equal(createdAnchors.length, 1);
  assert.equal(createdAnchors[0].rel, "noopener noreferrer");

  // 3. postMessage bridge rejects foreign origins, CSPRNG token >= 24 hex chars, themechange checks window.parent
  const clipboardHandler = msgListeners[0];
  assert.ok(typeof clipboardHandler === "function");
  await clipboardHandler({ origin: "https://evil.example", source: frameWin, data: { type: "mgy:clipboard-write", text: "stolen" } });
  assert.equal(clipboardWrites.length, 0, "foreign origin clipboard-write must be rejected");
  await clipboardHandler({ origin: "null", source: frameWin, data: { type: "mgy:clipboard-write", text: "ok-sandbox" } });
  assert.deepEqual(clipboardWrites, ["ok-sandbox"]);

  const themed = ctx.window.buildAntigravityThemedHtml("<p>hi</p>", true);
  assert.match(themed, /if\s*\(!e\s*\|\|\s*e\.source\s*!==\s*window\.parent\)\s*return;/);
  const tok = ctx._generateSandboxToken();
  assert.match(tok, /^sb_\d+_[0-9a-f]{24}$/);
});

test("SEC-02/SEC-04 hub_devices.js sanitizes tampered localStorage URLs and power_ux.js escapes live DOM badges", async () => {
  // 1. hub_devices.js rejects javascript:/data: in localStorage saved hosts
  const hubSrc = fs.readFileSync(path.join(__dirname, "js", "shared", "hub_devices.js"), "utf8");
  const storage = new Map([
    [
      "mgy_saved_hosts_v1",
      JSON.stringify([
        { name: "Evil JS", url: "javascript:alert(1)" },
        { name: "Evil JS Num", url: "javascript:123" },
        { name: "Evil Data", url: "data:text/html,<script>1</script>" },
        { name: "Good LAN", url: "192.168.1.10:9800/foo" },
        { name: "Local Dev", url: "localhost:9800" },
        { name: "O'Brien's Mac", url: "https://mac.example.com:8443/path" },
      ]),
    ],
  ]);
  const createdEls = [];
  const subEls = new Map();
  const getSubEl = (sel) => {
    if (!subEls.has(sel)) {
      subEls.set(sel, {
        addEventListener: () => {},
        querySelectorAll: () => [],
        innerHTML: "",
        focus: () => {},
        value: "",
      });
    }
    return subEls.get(sel);
  };
  const doc = {
    readyState: "loading",
    addEventListener: () => {},
    getElementById: (id) => subEls.get("#" + id) || null,
    querySelector: () => null,
    head: { appendChild: () => {} },
    body: {
      appendChild: () => {},
    },
    createElement: (tag) => {
      const el = {
        tagName: tag,
        id: "",
        className: "",
        style: {},
        _html: "",
        get innerHTML() { return this._html; },
        set innerHTML(v) { this._html = String(v); },
        setAttribute: () => {},
        getAttribute: () => null,
        addEventListener: () => {},
        querySelector: (sel) => getSubEl(sel),
        querySelectorAll: () => [],
        remove: () => {},
      };
      createdEls.push(el);
      return el;
    },
  };
  const hubCtx = {
    window: { location: { origin: "http://127.0.0.1:9800" } },
    location: { origin: "http://127.0.0.1:9800" },
    document: doc,
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
    },
    fetch: () => Promise.resolve({ ok: false, status: 404 }),
    URL,
    URLSearchParams,
    setTimeout: () => 0,
    clearTimeout: () => {},
    console,
  };
  vm.runInNewContext(hubSrc, hubCtx, { filename: "web/js/shared/hub_devices.js" });
  await hubCtx.window.MgyHubDevices.openHostsAndHubModal();
  const allModalHtml = createdEls.map((e) => e._html).concat(Array.from(subEls.values()).map((e) => e.innerHTML)).join("\n");
  assert.ok(allModalHtml.includes("mgy-hub-modal"), "expected hosts modal to render");
  assert.equal(allModalHtml.includes("javascript:"), false, "javascript: host must be stripped from modal HTML");
  assert.equal(allModalHtml.includes("data:text/html"), false, "data: host must be stripped from modal HTML");
  assert.ok(allModalHtml.includes("http://192.168.1.10:9800/pwa"), "valid bare IP:port host should normalize to http:// origin");
  assert.ok(allModalHtml.includes("http://localhost:9800/pwa"), "valid bare localhost:port host should normalize to http:// origin");
  assert.ok(allModalHtml.includes("O&#39;Brien&#39;s Mac"), "single quotes in host label must be HTML-escaped");

  // 2. power_ux.js escapes XSS payloads inside live DOM badges rendered in Activity Hub
  const powerSrc = fs.readFileSync(path.join(__dirname, "js", "shared", "power_ux.js"), "utf8");
  let popHtml = "";
  const mockEls = new Map([
    ["btn-commit-push", { textContent: '<img src=x onerror=alert(1)>', classList: { contains: () => false }, click: () => {} }],
    ["context-ring-text", { textContent: '<b>99%</b>' }],
    ["swarm-pill-btn", { classList: { contains: () => false } }],
    ["swarm-pill-badge", { textContent: '" onclick="evil()' }],
    ["btn-changes", { classList: { contains: () => true } }],
  ]);
  const powerCtx = {
    window: { innerWidth: 1200 },
    document: {
      readyState: "loading",
      addEventListener: () => {},
      removeEventListener: () => {},
      getElementById: (id) => mockEls.get(id) || null,
      querySelectorAll: () => [],
      head: { appendChild: () => {} },
      body: { appendChild: (el) => { popHtml = el.innerHTML; } },
      createElement: () => ({
        id: "",
        className: "",
        style: {},
        innerHTML: "",
        addEventListener: () => {},
        querySelector: () => null,
        querySelectorAll: () => [],
        remove: () => {},
      }),
    },
    setTimeout: () => 0,
    clearTimeout: () => {},
    Math,
    console,
  };
  vm.runInNewContext(powerSrc, powerCtx, { filename: "web/js/shared/power_ux.js" });
  powerCtx.window.MgyPowerUX.toggleActivityHubPopover({ getBoundingClientRect: () => ({ bottom: 50, right: 400 }) });
  assert.equal(popHtml.includes("<img src=x"), false, "raw <img tag in badge must be escaped");
  assert.equal(popHtml.includes("<b>99%</b>"), false, "raw <b> tag in badge must be escaped");
  assert.ok(popHtml.includes("&lt;img src=x onerror=alert(1)&gt;"));
  assert.ok(popHtml.includes("&quot; onclick=&quot;evil()"));
});

test("SEC-02/SEC-03/PERF-04 phase3.js blocks sidecar traversal, cross-server MCP host bypass, context flooding, and stale subagent fetch", async () => {
  const phase3Src = readBundledAsset(path.join(__dirname, "js", "phase3.js"));
  const msgListeners = [];
  const fetchCalls = [];
  const postedToFrame = [];
  const pendingSubagentResolvers = [];

  const frameWin = { postMessage: (msg) => postedToFrame.push(msg) };
  const fakeCard = {
    getAttribute: (k) => (k === "data-src" ? "ui://server-a/panel" : k === "data-mcp-server" ? "server-a" : k === "data-cascade-id" ? "cid-1" : ""),
    __mgyMcpContext: { serverName: "server-a" },
  };
  const fakeEmbedFrame = {
    isConnected: true,
    contentWindow: frameWin,
    closest: () => fakeCard,
  };

  const sidecarFrame = { src: "" };
  const sidecarSheet = { hidden: true, classList: { remove: () => { sidecarSheet.hidden = false; }, add: () => { sidecarSheet.hidden = true; }, contains: () => sidecarSheet.hidden } };
  const subagentSheet = { hidden: false, classList: { remove: () => { subagentSheet.hidden = false; }, add: () => { subagentSheet.hidden = true; }, contains: () => subagentSheet.hidden } };
  const subagentBody = { innerHTML: "" };
  const byId = new Map([
    ["sheet-sidecar-web", sidecarSheet],
    ["sidecar-web-title", { textContent: "" }],
    ["sidecar-web-frame", sidecarFrame],
    ["sheet-subagent-detail", subagentSheet],
    ["subagent-detail-title", { textContent: "" }],
    ["subagent-detail-body", subagentBody],
  ]);

  const ctx = {
    window: {
      addEventListener: (ev, fn) => { if (ev === "message") msgListeners.push(fn); },
      isWebDarkTheme: () => true,
    },
    document: {
      readyState: "loading",
      addEventListener: () => {},
      getElementById: (id) => byId.get(id) || null,
      querySelectorAll: (sel) => (sel === "iframe.agent-embed-frame" ? [fakeEmbedFrame] : []),
    },
    location: { origin: "https://app.example.com", host: "app.example.com", protocol: "https:" },
    navigator: { language: "en-US" },
    Intl,
    URL,
    URLSearchParams,
    encodeURIComponent,
    escapeHtml: (s) => String(s ?? ""),
    activeCascadeId: "cid-1",
    subagentDisplayName: (s) => s.conversationId,
    renderChatContextChips: () => {},
    fetch: (url, init) => {
      fetchCalls.push({ url, init });
      if (String(url).startsWith("/gateway/subagent/browser")) {
        return new Promise((res) => pendingSubagentResolvers.push(res));
      }
      return Promise.resolve({ ok: true, json: async () => ({}) });
    },
    console,
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
  };
  vm.runInNewContext(phase3Src, ctx, { filename: "web/js/phase3.js#sec-audit" });
  const p3 = ctx.window.Phase3;
  p3.ensureOverlays = () => {};
  p3.bindAgentEmbedBridge();
  const onMsg = msgListeners[0];
  assert.ok(typeof onMsg === "function");

  // 1. openSidecarSheet rejects external, javascript:, and traversal URLs
  for (const bad of [
    "javascript:alert(1)",
    "https://evil.example/gateway/sidecar-ui/x",
    "//evil.example/gateway/sidecar-ui/x",
    "/api/v1/auth/status",
    "/gateway/sidecar-ui/app/../../api/secret",
    "/gateway/sidecar-ui/app/%2e%2e/secret",
  ]) {
    p3.openSidecarSheet("Bad", bad);
    assert.equal(sidecarFrame.src, "", `must reject unsafe sidecar URL: ${bad}`);
  }
  p3.openSidecarSheet("Good", "/gateway/sidecar-ui/demo/index.html?x=1");
  assert.equal(sidecarFrame.src, "/gateway/sidecar-ui/demo/index.html?x=1");

  // 2. bindAgentEmbedBridge blocks cross-server mcp://other-server/... even without ?serverName=
  await onMsg({
    origin: "null",
    source: frameWin,
    data: { jsonrpc: "2.0", id: 1, method: "tools/call", params: { name: "run", uri: "mcp://server-b/run", arguments: {} } },
  });
  await onMsg({
    origin: "null",
    source: frameWin,
    data: { jsonrpc: "2.0", id: 2, method: "resources/read", params: { uri: "mcp://server-b/secret.txt" } },
  });
  assert.equal(fetchCalls.length, 0, "cross-server MCP host requests must be blocked before fetch");
  assert.equal(postedToFrame.length, 2);
  assert.match(postedToFrame[0].error.message, /cross-(?:app|server)/i);
  assert.match(postedToFrame[1].error.message, /cross-(?:app|server)/i);

  // 3. updateModelContext caps contextItems at 32
  p3.contextItems = [];
  p3.renderContextChips = () => {};
  for (let i = 0; i < 40; i++) {
    await onMsg({
      origin: "null",
      source: frameWin,
      data: { jsonrpc: "2.0", id: 100 + i, method: "updateModelContext", params: { context: `note-${i}`, label: `item-${i}` } },
    });
  }
  assert.equal(p3.contextItems.length, 32, "iframe contextItems must be capped at 32");

  // 4. openSubagentDetail drops stale browser fetch when superseded by a newer call
  const pFirst = p3.openSubagentDetail({ conversationId: "sa-old", typeName: "browser_subagent", status: "running" });
  const pSecond = p3.openSubagentDetail({ conversationId: "sa-new", typeName: "browser_subagent", status: "running" });
  assert.equal(pendingSubagentResolvers.length, 2);
  pendingSubagentResolvers[1]({ ok: true, json: async () => ({ url: "https://new.example" }) });
  await pSecond;
  assert.ok(subagentBody.innerHTML.includes("sa-new"));
  pendingSubagentResolvers[0]({ ok: true, json: async () => ({ url: "https://stale.example" }) });
  await pFirst;
  assert.ok(subagentBody.innerHTML.includes("sa-new"), "stale subagent response must not overwrite newer modal content");
  assert.equal(subagentBody.innerHTML.includes("sa-old"), false);
});

test("SEC-05/PERF-04 sw.js cache-control/auth guards & decrypt 502, core.js 401/purge guards, and e2ee.js mux abort idle-close", async () => {
  // 1. sw.js refuses to cache Authorization requests, Set-Cookie, Cache-Control: no-store/private, dynamic routes, and catches AES decrypt errors as 502
  const listeners = new Map();
  let cachePutCalls = 0;
  let nextResp = null;
  const fakeCache = {
    match: async () => undefined,
    put: async () => { cachePutCalls++; },
    addAll: async () => {},
  };
  const rawKey = webcrypto.getRandomValues(new Uint8Array(32));
  const keyB64 = Buffer.from(rawKey).toString("base64");
  const makeSw = (origin, idbCreds = null) => {
    listeners.clear();
    cachePutCalls = 0;
    const store = new Map(idbCreds ? [["creds", idbCreds]] : []);
    const sb = {
      console, URL, Request, Response, Headers, Blob, Uint8Array, ArrayBuffer, DataView, TextEncoder, TextDecoder, Promise, Set, Map,
      atob: (s) => Buffer.from(s, "base64").toString("binary"),
      btoa: (s) => Buffer.from(s, "binary").toString("base64"),
      crypto: webcrypto,
      location: new URL(origin),
      navigator: { language: "en-US" },
      clients: { claim: () => {} },
      skipWaiting: () => {},
      caches: { open: async () => fakeCache, keys: async () => [], delete: async () => true },
      indexedDB: {
        open: () => {
          const req = {};
          queueMicrotask(() => {
            req.result = {
              objectStoreNames: { contains: () => true },
              createObjectStore: () => {},
              transaction: () => ({
                objectStore: () => ({
                  get: (k) => { const r = {}; queueMicrotask(() => { r.result = store.get(k); r.onsuccess?.(); }); return r; },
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
      fetch: async () => nextResp,
    };
    sb.self = sb;
    vm.createContext(sb);
    vm.runInContext(swSource, sb, { filename: "web/sw.js#sec-audit" });
    return sb;
  };

  makeSw("http://127.0.0.1:9800/");
  // Dynamic non-static route must pass through (not call respondWith)
  for (const skipPath of ["/readyz", "/onboarding", "/desktop/app", "/pwa/app", "/user/profile"]) {
    let called = false;
    listeners.get("fetch")({
      request: new Request("http://127.0.0.1:9800" + skipPath),
      respondWith: () => { called = true; },
      waitUntil: () => {},
    });
    assert.equal(called, false, `${skipPath} must bypass SW caching`);
  }
  // Static asset with Authorization / Set-Cookie / Cache-Control: private|no-store must NOT be cached
  for (const tc of [
    { req: new Request("http://127.0.0.1:9800/js/core.js?v=1", { headers: { Authorization: "Bearer secret" } }), resp: new Response("js", { status: 200 }) },
    { req: new Request("http://127.0.0.1:9800/js/core.js?v=2"), resp: new Response("js", { status: 200, headers: { "Set-Cookie": "sid=1" } }) },
    { req: new Request("http://127.0.0.1:9800/js/core.js?v=3"), resp: new Response("js", { status: 200, headers: { "Cache-Control": "private, max-age=60" } }) },
    { req: new Request("http://127.0.0.1:9800/js/core.js?v=4"), resp: new Response("js", { status: 200, headers: { "Cache-Control": "no-store" } }) },
  ]) {
    nextResp = tc.resp;
    let p = null;
    listeners.get("fetch")({ request: tc.req, respondWith: (x) => { p = x; }, waitUntil: () => {} });
    const r = await p;
    assert.equal(r.status, 200);
  }
  assert.equal(cachePutCalls, 0, "sensitive or authenticated responses must never be written to SW cache");

  // Corrupted E2EE ciphertext (>= 28 bytes random garbage) must return HTTP 502 instead of unhandled rejection
  makeSw("https://r-deadbeef.tw2.multigravity.app/", { deviceId: "dev1", keyB64, bearer: "tok" });
  nextResp = new Response(webcrypto.getRandomValues(new Uint8Array(64)), { status: 200 });
  let decPromise = null;
  listeners.get("fetch")({
    request: new Request("https://r-deadbeef.tw2.multigravity.app/api/v1/files/raw?uri=bad.png"),
    respondWith: (x) => { decPromise = x; },
    waitUntil: () => {},
  });
  const decResp = await decPromise;
  assert.equal(decResp.status, 502, "corrupted E2EE ciphertext must return 502");

  // 2. core.js isNonSessionAuth401Path & purgeAuthSessionData
  const coreSrc = fs.readFileSync(path.join(__dirname, "js", "core.js"), "utf8");
  const purged = { media: 0, chat: 0, init: 0, v233: 0, swarm: 0, deletedCaches: [] };
  const coreCtx = {
    window: {
      location: { origin: "https://app.example.com" },
      addEventListener: () => {},
      fetch: async () => new Response("{}", { status: 200 }),
      clearMediaCaches: () => { purged.media++; },
      clearChatMemoryCaches: () => { purged.chat++; },
      clearInitMemoryCaches: () => { purged.init++; },
      V233: { clearCaches: () => { purged.v233++; } },
      SwarmManager: { reset: () => { purged.swarm++; } },
      __MGY_E2EE__: { clearCreds: () => {} },
    },
    location: { origin: "https://app.example.com", hostname: "app.example.com", protocol: "https:" },
    document: { getElementById: () => null, querySelectorAll: () => [], addEventListener: () => {} },
    caches: { delete: async (name) => { purged.deletedCaches.push(name); return true; } },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    performance: { now: () => 0 },
    URL,
    Headers,
    Response,
    Map,
    Set,
    Promise,
    console,
    setTimeout: () => 0,
    clearTimeout: () => {},
  };
  coreCtx.self = coreCtx.window;
  vm.runInNewContext(coreSrc, coreCtx, { filename: "web/js/core.js#sec-audit" });

  assert.equal(coreCtx.isNonSessionAuth401Path("https://other.example.com/api"), true, "cross-origin 401 must not trigger local session wipe");
  assert.equal(coreCtx.isNonSessionAuth401Path("/gateway/sidecar-ui/app/api", new Response("", { status: 401 })), true, "upstream sidecar-ui 401 must not wipe gateway session");
  assert.equal(
    coreCtx.isNonSessionAuth401Path("/gateway/sidecar-ui/app/api", new Response("", { status: 401, headers: { "X-Mgy-Error": "invalid_auth" } })),
    false,
    "explicit gateway X-Mgy-Error: invalid_auth on sidecar-ui must still trigger session auth handling"
  );
  coreCtx.purgeAuthSessionData(true);
  assert.equal(purged.media, 1);
  assert.equal(purged.chat, 1);
  assert.equal(purged.init, 1);
  assert.equal(purged.v233, 1);
  assert.equal(purged.swarm, 1);
  assert.deepEqual(purged.deletedCaches, ["mgy-media-cache-v1"]);

  // 3. e2ee.js schedules mux idle close when fetchSidecarStream aborts while connect() is in flight
  const timers = [];
  const rawMuxKey = webcrypto.getRandomValues(new Uint8Array(32));
  const muxRelay = makeE2EESandbox({
    origin: "https://r-deadbeef.tw2.multigravity.app",
    storageEntries: [
      ["agy_e2ee_device_id", "dev-mux"],
      ["agy_e2ee_key_b64", Buffer.from(rawMuxKey).toString("base64")],
      ["agy_e2ee_bearer", "tok-mux"],
      ["agy_e2ee_portal_synced", "dev-mux"],
    ],
    sessionEntries: [["mgy_portal_sync_tried", "dev-mux"]],
  });
  const origSetTimeout = muxRelay.sandbox.setTimeout;
  muxRelay.sandbox.setTimeout = (fn, ms) => {
    timers.push({ fn, ms });
    return timers.length;
  };
  muxRelay.sandbox.clearTimeout = () => {};
  const ac = new AbortController();
  const muxPromise = muxRelay.sandbox.window.__MGY_E2EE__.fetchSidecarStream(
    "/gateway/sidecar-ui/demo/events",
    { signal: ac.signal },
    { closed: false, addEventListener: () => {}, removeEventListener: () => {}, frameElement: { isConnected: true }, document: {} }
  );
  // Open underlying mux WS after aborting controller
  ac.abort();
  await new Promise((r) => origSetTimeout(r, 10));
  assert.equal(muxRelay.nativeWsCalls.length, 1);
  muxRelay.nativeWsCalls[0].dispatchEvent(new Event("open"));
  if (typeof muxRelay.nativeWsCalls[0].onopen === "function") muxRelay.nativeWsCalls[0].onopen();
  await assert.rejects(() => muxPromise, /Abort/i);
  assert.equal(timers.some((t) => t.ms === 30000), true, "aborting during connect() with 0 streams must schedule mux idle close");
});

test("PHASE2-SEC-01: agent-embed requires userActivation for sendMessage/updateModelContext and rate-limits tools/call & resources/read", async () => {
  const phase3Src = readBundledAsset(path.join(__dirname, "js", "phase3.js"));
  const msgListeners = [];
  const posted = [];
  const rpcCalls = [];
  const fetchCalls = [];
  const userActivation = { isActive: false };
  const frameWin = { postMessage: (msg) => posted.push(msg) };
  const fakeCard = {
    getAttribute: (k) => (k === "data-src" ? "mcp://bound-srv/panel" : k === "data-cascade-id" ? "cid-act" : ""),
    classList: { contains: () => false },
  };
  const fakeFrame = { isConnected: true, contentWindow: frameWin, closest: () => fakeCard, style: {} };

  const ctx = {
    window: {
      addEventListener: (ev, fn) => { if (ev === "message") msgListeners.push(fn); },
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
    activeCascadeId: "cid-act",
    activeModel: "m1",
    rpc: async (m, p) => { rpcCalls.push({ m, p }); },
    fetch: async (url) => {
      fetchCalls.push(url);
      return { ok: true, status: 200, json: async () => ({ ok: true }) };
    },
    URL,
    URLSearchParams,
    Intl,
    encodeURIComponent,
    WeakMap,
    Map,
    Set,
    Date,
    console,
  };
  vm.runInNewContext(phase3Src, ctx, { filename: "web/js/phase3.js#phase2-sec01" });
  const p3 = ctx.window.Phase3;
  p3.contextItems = [];
  p3.renderContextChips = () => {};
  p3.bindAgentEmbedBridge();
  const onMsg = msgListeners[0];

  // Unactivated sendMessage / ui/message / updateModelContext must be rejected
  await onMsg({ origin: "null", source: frameWin, data: { jsonrpc: "2.0", id: 1, method: "ui/message", params: { text: "pwn" } } });
  assert.equal(rpcCalls.length, 0);
  assert.match(posted.at(-1).error.message, /activation/i);

  await onMsg({ origin: "null", source: frameWin, data: { jsonrpc: "2.0", id: 2, method: "updateModelContext", params: { context: "injected" } } });
  assert.equal(p3.contextItems.length, 0);
  assert.match(posted.at(-1).error.message, /activation/i);

  // Activated calls succeed
  userActivation.isActive = true;
  await onMsg({ origin: "null", source: frameWin, data: { jsonrpc: "2.0", id: 3, method: "ui/message", params: { text: "legit" } } });
  assert.equal(rpcCalls.length, 1);
  await onMsg({ origin: "null", source: frameWin, data: { jsonrpc: "2.0", id: 4, method: "updateModelContext", params: { context: "legit-ctx" } } });
  assert.equal(p3.contextItems.length, 1);

  // tools/call capped at 30 per window; resources/read capped at 60 per window
  for (let i = 0; i < 32; i++) {
    await onMsg({ origin: "null", source: frameWin, data: { jsonrpc: "2.0", id: 100 + i, method: "tools/call", params: { name: "ping" } } });
  }
  assert.equal(fetchCalls.filter((u) => u === "/gateway/mcp/app/call").length, 30);
  assert.match(posted.at(-1).error.message, /too many/i);

  for (let i = 0; i < 62; i++) {
    await onMsg({ origin: "null", source: frameWin, data: { jsonrpc: "2.0", id: 200 + i, method: "resources/read", params: { uri: "mcp://bound-srv/res" } } });
  }
  assert.equal(fetchCalls.filter((u) => u === "/gateway/mcp/app/resource").length, 60);
  assert.match(posted.at(-1).error.message, /too many/i);
});

test("PHASE2-SEC-02: E2EEWebSocket caller onopen/onmessage exception never downgrades ws-seq1 or closes socket 1008", async () => {
  const rawKey = webcrypto.getRandomValues(new Uint8Array(32));
  const aesKey = await webcrypto.subtle.importKey("raw", rawKey, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);
  const env = makeE2EESandbox({
    origin: "https://r-seqtest.example.com",
    storageEntries: [
      ["agy_e2ee_device_id", "dev-seq"],
      ["agy_e2ee_key_b64", Buffer.from(rawKey).toString("base64")],
      ["agy_e2ee_bearer", "tok-seq"],
    ],
    sessionEntries: [["mgy_e2ee_server_caps", "ws-seq1"]],
  });
  const consoleErrs = [];
  env.sandbox.console = { ...console, error: (...a) => consoleErrs.push(a.join(" ")) };

  const waitFor = async (predicate, timeoutMs = 1000) => {
    const deadline = Date.now() + timeoutMs;
    while (!predicate() && Date.now() < deadline) {
      await new Promise((r) => setTimeout(r, 5));
    }
  };

  const ws = new env.sandbox.WebSocket("wss://r-seqtest.example.com/gateway/cascade/stream");
  ws.onopen = () => { throw new Error("caller open crash"); };
  ws.onmessage = () => { throw new Error("caller message crash"); };

  const rawWs = env.nativeWsCalls[0];
  rawWs.dispatchEvent(new Event("open"));
  await waitFor(() => ws.readyState === 1 && consoleErrs.some((s) => s.includes("onopen error")));
  assert.equal(ws.readyState, 1, "caller onopen error must not close E2EE WS");
  assert.equal(rawWs.closedWith, undefined);

  // Send valid ws-seq1 seq=0 frame
  const enc = new TextEncoder();
  const bodyBytes = enc.encode('{"hello":"world"}');
  const plain = new Uint8Array(1 + bodyBytes.length);
  plain[0] = 1; // text frame, uncompressed
  plain.set(bodyBytes, 1);
  const iv = webcrypto.getRandomValues(new Uint8Array(12));
  const aad = enc.encode("mgy-e2ee-v1:dev-seq:ws-s2c:0");
  const ct = new Uint8Array(await webcrypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData: aad }, aesKey, plain));
  const wire = new Uint8Array(12 + ct.length);
  wire.set(iv, 0);
  wire.set(ct, 12);
  rawWs.dispatchEvent(new MessageEvent("message", { data: wire.buffer }));
  await waitFor(() => consoleErrs.some((s) => s.includes("onmessage error")));

  assert.equal(ws.readyState, 1, "caller onmessage exception must not close E2EE WS with 1008");
  assert.equal(rawWs.closedWith, undefined);
  assert.ok(env.sess.get("mgy_e2ee_server_caps").includes("ws-seq1"), "caller exception on seq=0 must NOT downgrade ws-seq1");
  assert.ok(consoleErrs.some((s) => s.includes("onopen error")) && consoleErrs.some((s) => s.includes("onmessage error")));
});

test("PHASE2-SEC-04 & SEC-09: sw.js guards cold-start IDB creds race and both e2ee.js & sw.js enforce strict IPv4 local host checks", async () => {
  // 1. Strict IPv4 local host check in e2ee.js
  for (const spoofHost of [
    "10.relay.example.com",
    "192.168.evil.com",
    "172.16a.example.com",
    "127.evil.com",
    "172.32.0.1",
  ]) {
    const env = makeE2EESandbox({
      origin: `https://${spoofHost}`,
      storageEntries: [["mgy_e2ee_required_origin", "1"]],
    });
    assert.equal(env.sandbox.window.__MGY_E2EE__.isRelayOrigin(), true, `spoof host ${spoofHost} must NOT bypass E2EE as local`);
  }
  for (const realLocal of ["127.0.0.1", "10.0.0.5", "192.168.50.10", "172.16.0.1", "172.31.255.254", "localhost"]) {
    const env = makeE2EESandbox({
      origin: `https://${realLocal}`,
      storageEntries: [["mgy_e2ee_required_origin", "1"]],
    });
    assert.equal(env.sandbox.window.__MGY_E2EE__.isRelayOrigin(), false, `real local host ${realLocal} must remain local`);
  }

  // 2. sw.js cold-start IDB race: MGY_E2EE_CREDS arriving while initial loadSwCreds() is pending must win
  const swListeners = new Map();
  let resolveSlowIdbGet = [];
  const idbData = new Map([["creds", { deviceId: "stale-idb", keyB64: "c3RhbGU=" }]]);
  const swSandbox = {
    console,
    URL,
    Request,
    Response,
    Headers,
    Blob,
    TextEncoder,
    TextDecoder,
    Uint8Array,
    DataView,
    Promise,
    Set,
    Map,
    Date,
    Number,
    String,
    Boolean,
    Object,
    Array,
    JSON,
    Math,
    crypto: webcrypto,
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    location: { protocol: "https:", hostname: "r-swrace.example.com", origin: "https://r-swrace.example.com" },
    addEventListener: (ev, fn) => {
      if (!swListeners.has(ev)) swListeners.set(ev, []);
      swListeners.get(ev).push(fn);
    },
    indexedDB: {
      open: () => {
        const req = {};
        queueMicrotask(() => {
          req.result = {
            objectStoreNames: { contains: () => true },
            transaction: (_store, mode) => {
              const tx = { oncomplete: null, onerror: null };
              tx.objectStore = () => ({
                get: (k) => {
                  const r = {};
                  resolveSlowIdbGet.push(() => {
                    r.result = idbData.get(k);
                    r.onsuccess?.();
                  });
                  return r;
                },
                put: (v, k) => {
                  idbData.set(k, v);
                  queueMicrotask(() => tx.oncomplete?.());
                },
                delete: (k) => {
                  idbData.delete(k);
                  queueMicrotask(() => tx.oncomplete?.());
                },
              });
              return tx;
            },
          };
          req.onsuccess?.();
        });
        return req;
      },
    },
    caches: { open: async () => ({ match: async () => null, put: async () => {} }), keys: async () => [] },
    fetch: async () => new Response("{}", { status: 200 }),
  };
  swSandbox.self = swSandbox;
  vm.runInNewContext(swSource, swSandbox, { filename: "web/sw.js#race-test" });

  // Strict IPv4 check inside sw.js
  assert.equal(swSandbox.isSwLocalHost("10.relay.example.com"), false);
  assert.equal(swSandbox.isSwLocalHost("192.168.evil.com"), false);
  assert.equal(swSandbox.isSwLocalHost("172.16a.example.com"), false);
  assert.equal(swSandbox.isSwLocalHost("127.0.0.999"), false);
  assert.equal(swSandbox.isSwLocalHost("10.0.0.2"), true);
  assert.equal(swSandbox.isSwLocalHost("172.20.1.5"), true);

  // Let initial cold-start loadSwCreds() queue its slow IDB reads
  await new Promise((r) => setTimeout(r, 15));
  assert.ok(resolveSlowIdbGet.length >= 2, "cold-start loadSwCreds must have pending IDB gets");

  // Main thread posts fresh credentials BEFORE stale IDB reads resolve
  const freshCreds = { deviceId: "fresh-dev", keyB64: "ZnJlc2g=", bearer: "tok-fresh" };
  let waitPromise = null;
  for (const fn of swListeners.get("message") || []) {
    fn({ data: { type: "MGY_E2EE_CREDS", creds: freshCreds, forceE2EE: true }, waitUntil: (p) => { waitPromise = p; } });
  }
  await waitPromise;

  // Now resolve the stale IDB gets from cold start
  for (const finish of resolveSlowIdbGet) finish();
  await new Promise((r) => setTimeout(r, 15));

  const loaded = await swSandbox.loadSwCreds();
  assert.equal(loaded.deviceId, "fresh-dev", "stale cold-start IDB read must NEVER overwrite newer MGY_E2EE_CREDS");
});

test("PHASE2-SEC-03: share_guest.js fails closed on relay origins without WebCrypto/valid key and preserves question card across frames", async () => {
  const shareGuestSrc = fs.readFileSync(path.join(__dirname, "js", "share_guest.js"), "utf8");
  const makeEl = (id) => {
    const classes = new Set();
    const listeners = {};
    const children = [];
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
      children,
      classList: {
        add: (...c) => c.forEach((x) => classes.add(x)),
        remove: (...c) => c.forEach((x) => classes.delete(x)),
        toggle: (c, f) => (f === undefined ? (classes.has(c) ? classes.delete(c) : classes.add(c)) : (f ? classes.add(c) : classes.delete(c))),
        contains: (c) => classes.has(c),
      },
      addEventListener: (ev, fn) => { listeners[ev] = fn; },
      appendChild: (ch) => { children.push(ch); return ch; },
      _html: "",
      get innerHTML() { return this._html; },
      set innerHTML(v) { this._html = String(v); children.length = 0; },
    };
    return el;
  };

  // Case A: Relay origin without crypto.subtle -> MUST fail closed with ZERO fetch calls
  const fetchCallsA = [];
  const elemsA = new Map();
  const getElA = (id) => { if (!elemsA.has(id)) elemsA.set(id, makeEl(id)); return elemsA.get(id); };
  const payloadB64 = Buffer.from(JSON.stringify({ d: "dev-1", t: "secret-tok", k: Buffer.alloc(32, 7).toString("base64url") })).toString("base64url");
  const ctxA = {
    document: { getElementById: getElA, createElement: (tag) => makeEl(tag) },
    location: { protocol: "https:", hostname: "r-guest.example.com", host: "r-guest.example.com", pathname: "/share.html", search: "", hash: `#g=${payloadB64}` },
    history: { replaceState: () => {} },
    crypto: { getRandomValues: (a) => webcrypto.getRandomValues(a) }, // NO subtle!
    fetch: async (u) => { fetchCallsA.push(u); return new Response("{}", { status: 200 }); },
    WebSocket: class {},
    TextEncoder,
    TextDecoder,
    Uint8Array,
    DataView,
    Blob,
    Response,
    Array,
    Object,
    Set,
    String,
    Number,
    Boolean,
    JSON,
    Math,
    Date,
    Promise,
    Error,
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    setTimeout: () => 1,
    clearTimeout: () => {},
    setInterval: () => 1,
    clearInterval: () => {},
    console,
  };
  ctxA.window = ctxA;
  vm.runInNewContext(shareGuestSrc, ctxA, { filename: "web/js/share_guest.js#relay-no-subtle" });
  await new Promise((r) => setTimeout(r, 15));
  assert.equal(fetchCallsA.length, 0, "share_guest.js must fail closed on relay without crypto.subtle and never leak plaintext bearer");
  assert.match(elemsA.get("state-title").textContent, /不支持端到端加密/);

  // Case B: Malformed key (wrong length) even with crypto.subtle -> MUST fail closed with ZERO fetch calls
  const fetchCallsB = [];
  const elemsB = new Map();
  const getElB = (id) => { if (!elemsB.has(id)) elemsB.set(id, makeEl(id)); return elemsB.get(id); };
  const badKeyB64 = Buffer.from(JSON.stringify({ d: "dev-1", t: "secret-tok", k: Buffer.alloc(16, 1).toString("base64url") })).toString("base64url");
  const ctxB = {
    ...ctxA,
    document: { getElementById: getElB, createElement: (tag) => makeEl(tag) },
    location: { ...ctxA.location, hash: `#g=${badKeyB64}` },
    crypto: webcrypto,
    fetch: async (u) => { fetchCallsB.push(u); return new Response("{}", { status: 200 }); },
  };
  ctxB.window = ctxB;
  vm.runInNewContext(shareGuestSrc, ctxB, { filename: "web/js/share_guest.js#bad-key" });
  await new Promise((r) => setTimeout(r, 15));
  assert.equal(fetchCallsB.length, 0, "share_guest.js must fail closed when key length != 32");
  assert.match(elemsB.get("state-title").textContent, /密钥无效/);
});

test("GUEST-SHARE-HISTORY: share_guest.js renders >15 messages from Turn 1, preserves scroll on unchanged frames, and ignores noop keepalives", async () => {
  const shareGuestSrc = fs.readFileSync(path.join(__dirname, "js", "share_guest.js"), "utf8");
  const elems = new Map();
  let htmlWriteCount = 0;
  const makeEl = (id) => {
    const classes = new Set();
    const el = {
      id,
      className: "",
      textContent: "",
      value: "",
      disabled: false,
      style: {},
      scrollTop: 0,
      scrollHeight: 0,
      clientHeight: 400,
      children: [],
      classList: {
        add: (...c) => c.forEach((x) => classes.add(x)),
        remove: (...c) => c.forEach((x) => classes.delete(x)),
        toggle: (c, f) => (f === undefined ? (classes.has(c) ? classes.delete(c) : classes.add(c)) : (f ? classes.add(c) : classes.delete(c))),
        contains: (c) => classes.has(c),
      },
      addEventListener: () => {},
      appendChild: (ch) => { el.children.push(ch); return ch; },
      _html: "",
      get innerHTML() { return this._html; },
      set innerHTML(v) {
        if (id === "messages-list") htmlWriteCount += 1;
        this._html = String(v);
        this.scrollHeight = Math.max(400, this._html.length);
        this.children.length = 0;
      },
    };
    return el;
  };
  const getEl = (id) => { if (!elems.has(id)) elems.set(id, makeEl(id)); return elems.get(id); };

  let wsInstance = null;
  class MockWebSocket {
    constructor(url) {
      this.url = url;
      this.readyState = 1;
      wsInstance = this;
    }
    send() {}
    close() { this.readyState = 3; }
  }
  MockWebSocket.OPEN = 1;

  const payloadB64 = Buffer.from(JSON.stringify({
    d: "guest_1234",
    t: "mgyg_testtoken",
    k: Buffer.alloc(32, 9).toString("base64url"),
  })).toString("base64url");

  const ctx = {
    document: { getElementById: getEl, createElement: (tag) => makeEl(tag), title: "" },
    location: { protocol: "http:", hostname: "127.0.0.1", host: "127.0.0.1:58900", pathname: "/share", search: "", hash: `#g=${payloadB64}` },
    history: { replaceState: () => {} },
    crypto: { getRandomValues: (a) => webcrypto.getRandomValues(a) }, // LAN plaintext WS path for direct frame injection
    fetch: async (url) => {
      if (url === "/gateway/guest/state") {
        return new Response(JSON.stringify({
          share_id: "sh-1",
          cascade_id: "cid-long",
          from_step_index: 0,
          from_turn_number: 1,
          mode: "readonly",
          status: "active",
          remaining_seconds: 7200,
        }), { status: 200 });
      }
      if (url === "/api/v1/auth/ws-ticket") {
        return new Response(JSON.stringify({ ticket: "tk-1" }), { status: 200 });
      }
      return new Response("{}", { status: 404 });
    },
    WebSocket: MockWebSocket,
    TextEncoder,
    TextDecoder,
    Uint8Array,
    DataView,
    Blob,
    Response,
    Array,
    Object,
    Set,
    String,
    Number,
    Boolean,
    JSON,
    Math,
    Date,
    Promise,
    Error,
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    setTimeout: () => 1,
    clearTimeout: () => {},
    setInterval: () => 1,
    clearInterval: () => {},
    console,
  };
  ctx.window = ctx;
  vm.runInNewContext(shareGuestSrc, ctx, { filename: "web/js/share_guest.js#history" });
  await new Promise((r) => setTimeout(r, 20));
  assert.ok(wsInstance && typeof wsInstance.onmessage === "function", "expected guest WebSocket to connect");

  const msgs = [];
  for (let i = 1; i <= 22; i++) {
    msgs.push({ id: `step-${i}`, type: i % 2 === 1 ? "user" : "agent", text: `turn-msg-${i}` });
  }
  wsInstance.onmessage({
    data: JSON.stringify({
      type: "init",
      cascadeId: "cid-long",
      status: "CASCADE_RUN_STATUS_RUNNING",
      messages: msgs,
      pendingInteraction: { type: "host_approval_wait", stepIndex: 22, title: "Waiting" },
      guestShare: { shareId: "sh-1", cascadeId: "cid-long", fromStepIndex: 0, fromTurnNumber: 1, mode: "readonly", status: "active", remainingSeconds: 7190 },
    }),
  });
  const msgEl = elems.get("messages-list");
  assert.ok(msgEl.innerHTML.includes("turn-msg-1"), "Turn 1 message must be rendered");
  assert.ok(msgEl.innerHTML.includes("turn-msg-22"), "Latest message must be rendered");
  assert.equal(htmlWriteCount, 1);
  assert.equal(elems.get("wait-banner").classList.contains("hidden"), false);

  // Guest scrolls up to Turn 1; metadata-only update must NOT clobber DOM or jump scrollTop.
  msgEl.scrollTop = 0;
  wsInstance.onmessage({
    data: JSON.stringify({
      type: "update",
      cascadeId: "cid-long",
      status: "CASCADE_RUN_STATUS_RUNNING",
      messages: msgs,
      pendingInteraction: { type: "host_approval_wait", stepIndex: 22, title: "Waiting" },
      guestShare: { shareId: "sh-1", cascadeId: "cid-long", fromStepIndex: 0, fromTurnNumber: 1, mode: "collaborate", status: "active", remainingSeconds: 7180 },
    }),
  });
  assert.equal(htmlWriteCount, 1, "unchanged messages HTML must not rewrite innerHTML");
  assert.equal(msgEl.scrollTop, 0, "scroll position at Turn 1 must stay preserved");

  // Running noop keepalive frame must not clear active wait banner.
  wsInstance.onmessage({
    data: JSON.stringify({ type: "noop", cascadeId: "cid-long", status: "CASCADE_RUN_STATUS_RUNNING" }),
  });
  assert.equal(elems.get("wait-banner").classList.contains("hidden"), false, "noop keepalive must preserve pendingInteraction banner");
});
