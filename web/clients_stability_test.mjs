import assert from "node:assert/strict";
import { readBundledAsset } from "./test_asset_loader.mjs";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { webcrypto } from "node:crypto";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "..");

const e2eeSource = readBundledAsset(path.join(__dirname, "js/e2ee.js"));
const swSource = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");
const coreSource = fs.readFileSync(path.join(__dirname, "js/core.js"), "utf8");
const navSource = readBundledAsset(path.join(__dirname, "js/nav.js"));
const chatSource = readBundledAsset(path.join(__dirname, "js/chat.js"));
const actionsSource = readBundledAsset(path.join(__dirname, "js/actions.js"));
const modelsSource = fs.readFileSync(path.join(__dirname, "js/models.js"), "utf8");
const v233Source = fs.readFileSync(path.join(__dirname, "js/v233.js"), "utf8");
const initSource = readBundledAsset(path.join(__dirname, "js/init.js"));
const desktopOrderSource = fs.readFileSync(
  path.join(repoRoot, "internal/proxy/desktop_conversation_order.js"),
  "utf8"
);

function createMemStorage(initial = {}) {
  const map = new Map(Object.entries(initial));
  return {
    _map: map,
    get length() {
      return map.size;
    },
    key: (i) => Array.from(map.keys())[i] ?? null,
    getItem: (k) => (map.has(String(k)) ? map.get(String(k)) : null),
    setItem: (k, v) => map.set(String(k), String(v)),
    removeItem: (k) => map.delete(String(k)),
    clear: () => map.clear(),
  };
}

// =============================================================================
// #F5: BYO-Relay custom domain E2EE auto-detection & persistence (e2ee.js + sw.js)
// =============================================================================
test("#F5 e2ee.js auto-detects 426 on custom BYO-Relay origin, persists flag, notifies SW, and transparently upgrades /api/v1/auth/pair", async () => {
  const storage = createMemStorage();
  const swMessages = [];
  const nativeCalls = [];

  // Generate a real gateway P-256 ECDH key pair for /healthz e2ee_pub
  const gwKp = await webcrypto.subtle.generateKey(
    { name: "ECDH", namedCurve: "P-256" },
    true,
    ["deriveBits"]
  );
  const gwRawPub = new Uint8Array(await webcrypto.subtle.exportKey("raw", gwKp.publicKey));
  const gwPubB64Url = Buffer.from(gwRawPub).toString("base64url");

  const nativeFetch = async (input, init = {}) => {
    const urlStr = typeof input === "string" ? input : input.url;
    const u = new URL(urlStr, "https://relay.example.com");
    nativeCalls.push({ path: u.pathname, method: init.method || "GET", body: init.body });

    if (u.pathname === "/api/v1/auth/pair") {
      return new Response(JSON.stringify({ error: "e2ee_required" }), { status: 426 });
    }
    if (u.pathname === "/healthz") {
      return new Response(
        JSON.stringify({ status: "ok", e2ee_required: true, e2ee_pub: gwPubB64Url }),
        { status: 200, headers: { "Content-Type": "application/json" } }
      );
    }
    if (u.pathname === "/api/v1/e2ee/pair") {
      const parsed = JSON.parse(String(init.body || "{}"));
      assert.ok(parsed.client_pub, "encrypted pair request must carry client_pub");
      assert.ok(parsed.ciphertext, "encrypted pair request must carry ciphertext");

      // Derive the matching pair AES-GCM key on the mock gateway side
      const clientPubRaw = Buffer.from(parsed.client_pub, "base64url");
      const clientPubKey = await webcrypto.subtle.importKey(
        "raw",
        clientPubRaw,
        { name: "ECDH", namedCurve: "P-256" },
        false,
        []
      );
      const shared = new Uint8Array(
        await webcrypto.subtle.deriveBits({ name: "ECDH", public: clientPubKey }, gwKp.privateKey, 256)
      );
      const saltKey = await webcrypto.subtle.importKey(
        "raw",
        new TextEncoder().encode("mgy-e2ee-pair-v1"),
        { name: "HMAC", hash: "SHA-256" },
        false,
        ["sign"]
      );
      const prk = new Uint8Array(await webcrypto.subtle.sign("HMAC", saltKey, shared));
      const prkKey = await webcrypto.subtle.importKey(
        "raw",
        prk,
        { name: "HMAC", hash: "SHA-256" },
        false,
        ["sign"]
      );
      const info = new TextEncoder().encode(`pair:${parsed.client_pub}:${gwPubB64Url}`);
      const expandIn = new Uint8Array(info.length + 1);
      expandIn.set(info, 0);
      expandIn[info.length] = 0x01;
      const pairAesRaw = new Uint8Array(await webcrypto.subtle.sign("HMAC", prkKey, expandIn));
      const pairAes = await webcrypto.subtle.importKey(
        "raw",
        pairAesRaw,
        { name: "AES-GCM" },
        false,
        ["encrypt", "decrypt"]
      );

      // Verify gateway can decrypt the client pair request
      const frame = Buffer.from(parsed.ciphertext, "base64");
      const plainReq = await webcrypto.subtle.decrypt(
        {
          name: "AES-GCM",
          iv: frame.subarray(0, 12),
          additionalData: new TextEncoder().encode(`mgy-e2ee-pair-v1:${parsed.client_pub}:c2s`),
        },
        pairAes,
        frame.subarray(12)
      );
      const reqJson = JSON.parse(new TextDecoder().decode(plainReq));
      assert.equal(reqJson.code, "123456");

      // Encrypt mock gateway pair response (matches { status, body } schema in e2ee.js)
      const saltB64 = Buffer.from(webcrypto.getRandomValues(new Uint8Array(16))).toString("base64url");
      const respObj = {
        status: 200,
        body: {
          device_id: "dev-byo-1",
          device_token: "tok-session-abc",
          e2ee_gateway_pub: gwPubB64Url,
          e2ee_salt: saltB64,
        },
      };
      const nonce = webcrypto.getRandomValues(new Uint8Array(12));
      const ct = new Uint8Array(
        await webcrypto.subtle.encrypt(
          {
            name: "AES-GCM",
            iv: nonce,
            additionalData: new TextEncoder().encode(`mgy-e2ee-pair-v1:${parsed.client_pub}:s2c`),
          },
          pairAes,
          new TextEncoder().encode(JSON.stringify(respObj))
        )
      );
      const outFrame = new Uint8Array(12 + ct.length);
      outFrame.set(nonce, 0);
      outFrame.set(ct, 12);
      return new Response(JSON.stringify({ ciphertext: Buffer.from(outFrame).toString("base64") }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    }
    return new Response("not found", { status: 404 });
  };

  function bootE2EE(memStorage) {
    class FakeWS {}
    const swController = { postMessage: (m) => swMessages.push(m) };
    const sandbox = {
      console,
      Date,
      Math,
      JSON,
      URL,
      URLSearchParams,
      Headers,
      Request,
      Response,
      Uint8Array,
      DataView,
      ArrayBuffer,
      TextEncoder,
      TextDecoder,
      EventTarget,
      Set,
      Map,
      Promise,
      Error,
      setTimeout,
      clearTimeout,
      btoa: (s) => Buffer.from(s, "binary").toString("base64"),
      atob: (s) => Buffer.from(s, "base64").toString("binary"),
      crypto: webcrypto,
      fetch: nativeFetch,
      WebSocket: FakeWS,
      localStorage: memStorage,
      sessionStorage: createMemStorage(),
      location: {
        protocol: "https:",
        hostname: "relay.example.com",
        host: "relay.example.com",
        origin: "https://relay.example.com",
        pathname: "/",
        search: "",
        hash: "",
        href: "https://relay.example.com/",
        replace: () => {},
      },
      history: { replaceState: () => {} },
      navigator: {
        serviceWorker: {
          controller: swController,
          addEventListener: () => {},
          getRegistration: async () => ({ active: swController }),
        },
      },
      document: {
        querySelector: () => null,
        documentElement: { getAttribute: () => "" },
      },
    };
    sandbox.window = sandbox;
    vm.createContext(sandbox);
    vm.runInContext(e2eeSource, sandbox, { filename: "web/js/e2ee.js" });
    return sandbox;
  }

  const win1 = bootE2EE(storage);
  assert.equal(win1.__MGY_E2EE__.isRelayOrigin(), false, "custom domain starts non-relay before 426/healthz");

  // First tap pair: hits 426 -> persists flag -> transparently upgrades to /api/v1/e2ee/pair!
  const pairResp = await win1.fetch("/api/v1/auth/pair", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ code: "123456" }),
  });
  assert.equal(pairResp.status, 200);
  const pairBody = await pairResp.json();
  assert.equal(pairBody.device_id, "dev-byo-1");
  assert.equal(storage.getItem("mgy_e2ee_required_origin"), "1");
  assert.equal(win1.__MGY_E2EE__.isRelayOrigin(), true);
  assert.equal(win1.__MGY_E2EE__.getCreds()?.deviceId, "dev-byo-1", "device creds must be derived and persisted");
  assert.ok(
    swMessages.some((m) => m.type === "MGY_E2EE_CREDS" && m.forceE2EE === true),
    "must sync forceE2EE: true to Service Worker"
  );

  // Subsequent reload on same origin reads persisted LS_E2EE_REQUIRED immediately
  const win2 = bootE2EE(storage);
  assert.equal(win2.__MGY_E2EE__.isRelayOrigin(), true, "persisted origin flag must restore relay mode on reload");

  // Generic non-E2EE 426 (e.g. reverse proxy Upgrade Required) must NOT persist forceE2EEOrigin
  const plainStorage = createMemStorage();
  const nonE2eeSandbox = {
    console, Date, Math, JSON, URL, URLSearchParams, Headers, Request, Response, Uint8Array,
    DataView, ArrayBuffer, TextEncoder, TextDecoder, EventTarget, Set, Map, Promise, Error,
    setTimeout, clearTimeout,
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    crypto: webcrypto,
    fetch: async (input) => {
      const u = typeof input === "string" ? input : input.url;
      if (u.endsWith("/healthz")) {
        return new Response(JSON.stringify({ status: "ok", e2ee_required: false }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      return new Response("Upgrade Required", { status: 426 });
    },
    WebSocket: class {},
    localStorage: plainStorage,
    sessionStorage: createMemStorage(),
    location: {
      protocol: "https:", hostname: "proxy.example.com", host: "proxy.example.com",
      origin: "https://proxy.example.com", pathname: "/", search: "", hash: "",
      href: "https://proxy.example.com/", replace: () => {},
    },
    history: { replaceState: () => {} },
    navigator: {},
    document: { querySelector: () => null, documentElement: { getAttribute: () => "" } },
  };
  nonE2eeSandbox.window = nonE2eeSandbox;
  vm.createContext(nonE2eeSandbox);
  vm.runInContext(e2eeSource, nonE2eeSandbox, { filename: "web/js/e2ee.js#non-e2ee-426" });
  const r426 = await nonE2eeSandbox.fetch("/gateway/status");
  assert.equal(r426.status, 426);
  assert.equal(nonE2eeSandbox.__MGY_E2EE__.isRelayOrigin(), false, "generic 426 must not enable forceE2EEOrigin");
  assert.equal(plainStorage.getItem("mgy_e2ee_required_origin"), null);

  // Self-healing downgrade: persisted flag clears when /healthz explicitly reports e2ee_required: false without e2ee_pub
  nonE2eeSandbox.__MGY_E2EE__.setForceE2EEOrigin(true);
  assert.equal(nonE2eeSandbox.__MGY_E2EE__.isRelayOrigin(), true);
  await nonE2eeSandbox.fetch("/healthz");
  await new Promise((r) => setTimeout(r, 10));
  assert.equal(nonE2eeSandbox.__MGY_E2EE__.isRelayOrigin(), false, "healthz e2ee_required=false must self-heal forceE2EEOrigin");
});

test("#F5 sw.js persists swForceE2EE in IDB and enables isSwRelayOrigin for custom HTTPS domains only", async () => {
  const idbData = new Map();
  const listeners = new Map();

  const fakeIDB = {
    open() {
      const req = { result: null };
      queueMicrotask(() => {
        req.result = {
          objectStoreNames: { contains: () => true },
          transaction(_store, _mode) {
            const tx = {
              objectStore() {
                return {
                  get(key) {
                    const r = {};
                    queueMicrotask(() => {
                      r.result = idbData.get(key);
                      r.onsuccess?.();
                    });
                    return r;
                  },
                  put(val, key) {
                    idbData.set(key, val);
                    queueMicrotask(() => tx.oncomplete?.());
                  },
                  delete(key) {
                    idbData.delete(key);
                    queueMicrotask(() => tx.oncomplete?.());
                  },
                };
              },
            };
            return tx;
          },
        };
        req.onsuccess?.();
      });
      return req;
    },
  };

  const sandbox = {
    console,
    URL,
    Request,
    Response,
    Headers,
    TextEncoder,
    TextDecoder,
    Uint8Array,
    DataView,
    Promise,
    Set,
    Map,
    indexedDB: fakeIDB,
    crypto: webcrypto,
    location: { protocol: "https:", hostname: "relay.example.com", origin: "https://relay.example.com" },
    addEventListener: (type, fn) => listeners.set(type, fn),
    skipWaiting: () => {},
    clients: { claim: () => {} },
    caches: { open: async () => ({ add: async () => {}, match: async () => null, put: async () => {} }), keys: async () => [] },
    fetch: async () => new Response("ok"),
  };
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(swSource, sandbox, { filename: "web/sw.js" });

  assert.equal(sandbox.isSwRelayOrigin(new URL("https://relay.example.com/")), false);
  assert.equal(sandbox.isSwRelayOrigin(new URL("https://r-deadbeef.tw2.multigravity.app/")), true);
  assert.equal(sandbox.isSwRelayOrigin(new URL("https://localhost:58900/")), false);

  let waitPromise = null;
  listeners.get("message")({
    data: { type: "MGY_E2EE_CREDS", creds: { deviceId: "d1", keyB64: "AAAA", bearer: "b1" }, forceE2EE: true },
    waitUntil: (p) => { waitPromise = p; },
  });
  await waitPromise;

  assert.equal(idbData.get("forceE2EE"), true);
  assert.equal(sandbox.isSwRelayOrigin(new URL("https://relay.example.com/")), true);
  assert.equal(sandbox.isSwRelayOrigin(new URL("http://relay.example.com/")), false);
  assert.equal(sandbox.isSwRelayOrigin(new URL("https://192.168.1.10/")), false);
});

// =============================================================================
// #F3: Stream WS non-destructive retry frame
// =============================================================================
test("#F3 chat.js applyStreamDelta preserves ws state on retry frame without wiping steps/messages", () => {
  const fnStart = chatSource.indexOf("function applyStreamDelta(ws, data)");
  const fnEnd = chatSource.indexOf("\nfunction ", fnStart + 10);
  const snippet = chatSource.slice(fnStart, fnEnd);

  const sandbox = {
    Map,
    Array,
    Math,
    Boolean,
    setStepsWindowState: () => {},
  };
  vm.createContext(sandbox);
  vm.runInContext(snippet, sandbox, { filename: "web/js/chat.js#applyStreamDelta" });

  const ws = {
    __cascadeId: "cid-1",
    __steps: [{ type: "CORTEX_STEP_TYPE_USER_INPUT" }],
    __messages: [{ id: "m1", type: "user", text: "hi" }],
    __serverStepsOffset: 10,
    __loadedStepsOffset: 10,
  };
  const ok = sandbox.applyStreamDelta(ws, { type: "retry", cascadeId: "cid-1" });
  assert.equal(ok, true);
  assert.equal(ws.__steps.length, 1);
  assert.equal(ws.__messages.length, 1);
  assert.equal(ws.__serverStepsOffset, 10);

  // Also verify ws.onmessage handles retry before applyStreamDelta, sets sync pill to "syncing", and WS URL advertises retry=1
  const msgStart = chatSource.indexOf("ws.onmessage = (event) => {");
  const msgSlice = chatSource.slice(msgStart, msgStart + 900);
  assert.match(msgSlice, /if \(data\.type === "retry"\)/);
  assert.match(msgSlice, /setChatSyncPillState\("syncing"\)/);
  assert.match(chatSource, /\/gateway\/cascade\/stream\?cascadeId=.*&retry=1/);
});

// =============================================================================
// #F9: getSessionStepsCache(cid) 0-arg & 1-arg + prewarm schema compatibility
// =============================================================================
test("#F9 core.js getSessionStepsCache(cid) supports both 0-arg map and 1-arg entry lookup", () => {
  const sandbox = {
    console,
    Date,
    Math,
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    JSON,
    Promise,
    Error,
    RegExp,
    setTimeout: () => 1,
    clearTimeout: () => {},
    setInterval: () => 1,
    clearInterval: () => {},
    localStorage: createMemStorage(),
    document: {
      addEventListener: () => {},
      getElementById: () => null,
      querySelector: () => null,
      querySelectorAll: () => [],
      visibilityState: "visible",
    },
    navigator: { onLine: true },
    location: { origin: "https://example.invalid", protocol: "https:", host: "example.invalid" },
    addEventListener: () => {},
    fetch: async () => ({ ok: true, status: 200, headers: new Map(), json: async () => ({}) }),
  };
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(coreSource, sandbox, { filename: "web/js/core.js" });

  const entry = { steps: [{ type: "CORTEX_STEP_TYPE_USER_INPUT" }], isRunning: false, stepsOffset: 0 };
  sandbox.setSessionStepsCache("cid-alpha", entry);

  assert.deepEqual(sandbox.window.getSessionStepsCache("cid-alpha"), entry);
  assert.equal(sandbox.window.getSessionStepsCache("cid-missing"), undefined);
  assert.equal(sandbox.window.getSessionStepsCache()["cid-alpha"], entry);
});

test("#F8 and #F15 nav.js tracks conversationOrderRev with 409 rebase retry and refreshes roaming watermarks on hello unchanged", async () => {
  const fetchLog = [];
  let postAttempt = 0;
  let orderRefreshes = 0;
  let uiPrefsPulls = 0;
  let draftsPulls = 0;
  let quotaFetches = 0;

  const sandbox = {
    console,
    Date,
    RegExp,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Math,
    Promise,
    Error,
    JSON,
    setTimeout: () => 1,
    clearTimeout: () => {},
    setInterval: () => 1,
    clearInterval: () => {},
    addEventListener: () => {},
    removeEventListener: () => {},
    localStorage: createMemStorage(),
    document: {
      visibilityState: "visible",
      getElementById: () => null,
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener: () => {},
      body: { classList: { contains: () => false, add: () => {}, remove: () => {} } },
    },
    navigator: { onLine: true },
    location: { origin: "https://example.invalid", search: "", pathname: "/" },
    fetch: async (url, init = {}) => {
      const u = String(url);
      const body = init.body ? JSON.parse(init.body) : null;
      fetchLog.push({ url: u, method: init.method || "GET", body });
      if (u === "/gateway/conversation-order" && (init.method || "GET") === "GET") {
        return {
          ok: true,
          status: 200,
          json: async () => ({
            rev: 5,
            updatedAtMs: 1000,
            pinnedFolderIds: ["project:old"],
            expandedFolderIds: ["project:exp1"],
          }),
        };
      }
      if (u === "/gateway/conversation-order" && init.method === "POST") {
        postAttempt++;
        if (postAttempt === 1) {
          return {
            ok: false,
            status: 409,
            json: async () => ({
              error: "conflict",
              prefs: {
                rev: 7,
                updatedAtMs: 2000,
                pinnedFolderIds: ["project:stale-remote"],
                expandedFolderIds: ["project:remote-expanded"],
              },
            }),
          };
        }
        return {
          ok: true,
          status: 200,
          json: async () => ({ rev: 8, updatedAtMs: 3000 }),
        };
      }
      return { ok: true, status: 200, json: async () => ({}) };
    },
    t: (s) => s,
    escapeHtml: (s) => String(s ?? ""),
    DraftManager: { has: () => false, getDraft: () => null },
    isConversationListActive: () => true,
    MgyUIPrefsSync: { pull: () => { uiPrefsPulls++; } },
    MgyDraftsSync: { pullNow: () => { draftsPulls++; } },
    fetchCockpitQuotas: () => { quotaFetches++; },
    renderLinkHealth: () => {},
    pulseLinkDot: () => {},
  };
  sandbox.window = sandbox;
  sandbox.globalThis = sandbox;
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(navSource, sandbox, { filename: "web/js/nav.js" });

  // #F8: Seed rev=5 via syncMobileWebOrderModeFromGateway, then push a field-scoped patch that hits 409 and retries with rev=7
  sandbox.window.loadConversationOrder();
  await new Promise((r) => setTimeout(r, 10));
  sandbox.window.gatewayOrderState.pinnedFolderIds = ["project:new-pin"];
  await sandbox.window.pushGatewayOrderPatch({ pinnedFolderIds: ["project:new-pin"] });

  const posts = fetchLog.filter((c) => c.method === "POST" && c.url === "/gateway/conversation-order");
  assert.equal(posts.length, 2, "409 conflict must trigger exactly one rebase retry");
  assert.deepEqual(posts[0].body, { pinnedFolderIds: ["project:new-pin"], baseRev: 5 });
  assert.deepEqual(posts[1].body, { pinnedFolderIds: ["project:new-pin"], baseRev: 7 });
  // Non-mutated remote field hydrated from 409 prefs, while our mutated pinnedFolderIds stayed intact!
  assert.deepEqual(Array.from(sandbox.window.gatewayOrderState.expandedFolderIds), ["project:remote-expanded"]);
  assert.deepEqual(Array.from(sandbox.window.gatewayOrderState.pinnedFolderIds), ["project:new-pin"]);

  // #F15: hello roaming watermarks
  sandbox.window.loadConversationOrder = () => { orderRefreshes++; };
  sandbox.window.handleListEventFrame({
    type: "hello",
    rev: 10,
    unchanged: false,
    orderRev: 1,
    uiPrefsRev: 2,
    draftsRev: 3,
    accountEpoch: 4,
  });
  assert.equal(orderRefreshes, 0, "initial hello only records baseline watermarks");
  assert.equal(uiPrefsPulls, 0);
  assert.equal(draftsPulls, 0);
  assert.equal(quotaFetches, 0);

  // Reconnect hello with unchanged: true BUT advanced watermarks -> must trigger all 4 targeted refreshes!
  sandbox.window.handleListEventFrame({
    type: "hello",
    rev: 10,
    unchanged: true,
    orderRev: 2,
    uiPrefsRev: 3,
    draftsRev: 4,
    accountEpoch: 5,
  });
  assert.equal(orderRefreshes, 1);
  assert.equal(uiPrefsPulls, 1);
  assert.equal(draftsPulls, 1);
  assert.equal(quotaFetches, 1);

  // Another hello with identical watermarks -> zero duplicate refreshes
  sandbox.window.handleListEventFrame({
    type: "hello",
    rev: 10,
    unchanged: true,
    orderRev: 2,
    uiPrefsRev: 3,
    draftsRev: 4,
    accountEpoch: 5,
  });
  assert.equal(orderRefreshes, 1);
  assert.equal(uiPrefsPulls, 1);
  assert.equal(draftsPulls, 1);
  assert.equal(quotaFetches, 1);

  // Gateway restart resetting accountEpoch 5 -> 1 must invoke onGatewayAccountSwitched (refreshing models + quotas)
  let switchedCalls = 0;
  sandbox.window.onGatewayAccountSwitched = () => { switchedCalls++; };
  sandbox.window.handleListEventFrame({
    type: "hello",
    rev: 10,
    unchanged: true,
    orderRev: 2,
    uiPrefsRev: 3,
    draftsRev: 4,
    accountEpoch: 1,
  });
  assert.equal(switchedCalls, 1, "gateway restart epoch reset must trigger onGatewayAccountSwitched");
});

// =============================================================================
// #F8: desktop_conversation_order.js field-scoped patches + baseRev + 409 rebase
// =============================================================================
test("#F8 desktop_conversation_order.js sends field-scoped patches with baseRev and rebases on 409", async () => {
  const store = new Map();
  class FakeStorage {
    getItem(k) { return store.has(String(k)) ? store.get(String(k)) : null; }
    setItem(k, v) { store.set(String(k), String(v)); }
    removeItem(k) { store.delete(String(k)); }
  }
  const localStorage = new FakeStorage();
  const posts = [];
  let postCount = 0;

  const sandbox = {
    console,
    Date,
    Math,
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    JSON,
    Promise,
    Storage: FakeStorage,
    StorageEvent: function StorageEvent(type, init) { this.type = type; Object.assign(this, init); },
    localStorage,
    setTimeout: (fn) => { fn(); return 1; },
    clearTimeout: () => {},
    requestAnimationFrame: (fn) => fn(),
    addEventListener: () => {},
    dispatchEvent: () => {},
    document: {
      visibilityState: "visible",
      hidden: false,
      getElementById: () => null,
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener: () => {},
    },
    location: { protocol: "https:", host: "example.invalid" },
    __MGY_GET_EVENTS_BUS__: () => ({ subscribe: () => () => {} }),
    fetch: async (url, init = {}) => {
      if (url === "/gateway/projects") return { ok: true, json: async () => [] };
      if (url === "/gateway/conversation-order" && (init.method || "GET") === "GET") {
        return {
          ok: true,
          status: 200,
          json: async () => ({
            rev: 10,
            updatedAtMs: 5000,
            orderMode: "activity",
            webPinnedProjectIds: ["p1"],
            webProjectsOrder: ["p1", "p2"],
          }),
        };
      }
      if (url === "/gateway/conversation-order" && init.method === "POST") {
        const body = JSON.parse(init.body);
        posts.push(body);
        postCount++;
        if (postCount === 1) {
          return {
            ok: false,
            status: 409,
            json: async () => ({
              error: "conflict",
              prefs: {
                rev: 12,
                updatedAtMs: 6000,
                orderMode: "creation",
                webPinnedProjectIds: ["p1"],
                webProjectsOrder: ["p1", "p2"],
              },
            }),
          };
        }
        return { ok: true, status: 200, json: async () => ({ rev: 13, updatedAtMs: 7000 }) };
      }
      return { ok: true, status: 200, json: async () => ({}) };
    },
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(`${desktopOrderSource}("en");`, sandbox, { filename: "desktop_conversation_order.js" });
  await new Promise((r) => setTimeout(r, 15));

  // Mutate ONLY pinned_conversations_order via hooked localStorage.setItem
  localStorage.setItem("pinned_conversations_order", JSON.stringify(["c-top"]));
  await new Promise((r) => setTimeout(r, 15));

  assert.equal(posts.length, 2, "409 must trigger single rebase retry");
  assert.deepEqual(
    Object.keys(posts[0]).sort(),
    ["baseRev", "pinnedConversationOrder"],
    "must send ONLY the mutated field + baseRev, never dumping all 9 fields"
  );
  assert.equal(posts[0].baseRev, 10);
  assert.deepEqual(posts[0].pinnedConversationOrder, ["c-top"]);
  assert.equal(posts[1].baseRev, 12, "retry must use latest rev from 409 prefs");
  assert.deepEqual(posts[1].pinnedConversationOrder, ["c-top"]);
  assert.equal(sandbox.window.mgyDesktopConversationOrder.byCreation, true, "non-mutated orderMode hydrated from 409 prefs");
});

// =============================================================================
// #F4, #F16, #F17, #F18: actions.js + v233.js + core.js
// =============================================================================
test("#F4 and #F16 /btw waits for uploading images, partitions mediaAttachmentIds, and sends X-Client-Message-Id", async () => {
  const btwFetchCalls = [];
  const toasts = [];

  const v233Sandbox = {
    console,
    Date,
    Math,
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    JSON,
    Promise,
    Error,
    RegExp,
    URL,
    encodeURIComponent,
    setTimeout: () => 1,
    clearTimeout: () => {},
    addEventListener: () => {},
    removeEventListener: () => {},
    document: {
      readyState: "complete",
      documentElement: { removeAttribute: () => {}, setAttribute: () => {}, getAttribute: () => "" },
      getElementById: () => null,
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener: () => {},
      body: { appendChild: () => {} },
    },
    localStorage: createMemStorage(),
    location: { origin: "https://example.invalid" },
    activeCascadeId: "parent-1",
    activeModel: "MODEL_A",
    fetch: async (url, init = {}) => {
      btwFetchCalls.push({ url: String(url), headers: init.headers || {}, body: JSON.parse(init.body || "{}") });
      return { ok: true, json: async () => ({ cascadeId: "side-1" }) };
    },
    showToast: (m) => toasts.push(m),
    loadConversations: () => {},
    navigateTo: () => {},
  };
  v233Sandbox.window = v233Sandbox;
  vm.createContext(v233Sandbox);
  vm.runInContext(v233Source, v233Sandbox, { filename: "web/js/v233.js" });

  const inputEl = { value: "/btw inspect this screenshot", style: { height: "" } };
  const actionsSandbox = {
    console,
    Date,
    Math,
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    JSON,
    Promise,
    Error,
    RegExp,
    Event: function Event(t) { this.type = t; },
    setTimeout: () => 1,
    clearTimeout: () => {},
    document: { getElementById: (id) => (id === "chat-input" ? inputEl : null) },
    activeCascadeId: "parent-1",
    activeDraftSession: null,
    pendingImages: [{ uploading: true, name: "wait.png" }],
    pendingAttachments: [],
    draftDebounceTimer: null,
    isCascadeRunning: () => false,
    renderImagePreviews: () => {},
    updateChatControls: () => {},
    DraftManager: { clear: () => {} },
    MgyDraftsSync: {
      supportsCloudDraftSend: () => true,
      supportsBtwMediaAttachmentIds: () => false,
    },
    showToast: (m) => toasts.push(m),
    V233: v233Sandbox.window.V233,
  };
  actionsSandbox.window = actionsSandbox;
  vm.createContext(actionsSandbox);
  vm.runInContext(actionsSource, actionsSandbox, { filename: "web/js/actions.js" });

  // 1. Must block /btw while an image is still uploading
  await actionsSandbox.sendMessage();
  assert.equal(btwFetchCalls.length, 0, "must not send /btw while image is uploading");
  assert.equal(toasts.length, 1);

  // 2. Legacy v1.3.x gateway (cloudDraftSend=true, btwMediaAttachmentIds=false): MUST keep inline media[] and not strip into mediaAttachmentIds
  actionsSandbox.pendingImages = [
    { uploading: false, attachmentId: "att_img_legacy", base64Data: "bGVnYWN5", mimeType: "image/png" },
  ];
  actionsSandbox.pendingAttachments = [];
  await actionsSandbox.sendMessage();
  assert.equal(btwFetchCalls.length, 1);
  assert.equal(btwFetchCalls[0].body.mediaAttachmentIds, undefined, "legacy gateway must not receive stripped mediaAttachmentIds on /btw");
  assert.equal(btwFetchCalls[0].body.media.length, 1);
  assert.equal(btwFetchCalls[0].body.media[0].inlineData, "bGVnYWN5");

  // 3. Modern gateway (btwMediaAttachmentIds=true): must partition attachmentId into mediaAttachmentIds and send X-Client-Message-Id
  actionsSandbox.MgyDraftsSync.supportsBtwMediaAttachmentIds = () => true;
  inputEl.value = "/btw inspect this screenshot";
  actionsSandbox.pendingImages = [
    { uploading: false, attachmentId: "att_img_1", mimeType: "image/png" },
    { uploading: false, base64Data: "aW5saW5l", mimeType: "image/jpeg" },
  ];
  actionsSandbox.pendingAttachments = [{ uploading: false, id: "att_file_1" }];
  await actionsSandbox.sendMessage();

  assert.equal(btwFetchCalls.length, 2);
  assert.equal(btwFetchCalls[1].url, "/gateway/btw/start");
  assert.match(btwFetchCalls[1].headers["X-Client-Message-Id"], /^web-btw-/);
  assert.deepEqual(Array.from(btwFetchCalls[1].body.mediaAttachmentIds), ["att_img_1"]);
  assert.equal(btwFetchCalls[1].body.media.length, 1);
  assert.equal(btwFetchCalls[1].body.media[0].inlineData, "aW5saW5l");
  assert.deepEqual(Array.from(btwFetchCalls[1].body.attachments, (a) => a.id), ["att_file_1"]);
});

test("#F18 core.js rpc() attaches isTimeout/code on 502/504/524 and AbortError, and actions.js detects all 20 locales", async () => {
  // 1. Test core.js rpc() timeout flagging (even without ErrorDiagnostics loaded)
  let nextFetchBehavior = async () => ({ ok: false, status: 504, statusText: "Gateway Timeout", headers: new Map(), json: async () => ({}) });
  const coreSandbox = {
    console,
    Date,
    Math,
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    JSON,
    Promise,
    Error,
    RegExp,
    setTimeout: () => 1,
    clearTimeout: () => {},
    setInterval: () => 1,
    clearInterval: () => {},
    localStorage: createMemStorage(),
    document: {
      addEventListener: () => {},
      getElementById: () => null,
      querySelector: () => null,
      querySelectorAll: () => [],
      visibilityState: "visible",
    },
    navigator: { onLine: true },
    location: { origin: "https://example.invalid", protocol: "https:", host: "example.invalid" },
    addEventListener: () => {},
    fetch: (...args) => nextFetchBehavior(...args),
  };
  coreSandbox.window = coreSandbox;
  coreSandbox.self = coreSandbox;
  vm.createContext(coreSandbox);
  vm.runInContext(coreSource, coreSandbox, { filename: "web/js/core.js" });

  await assert.rejects(
    () => coreSandbox.rpc("SendUserCascadeMessage", {}),
    (err) => err.isTimeout === true && err.code === "gateway_timeout"
  );

  nextFetchBehavior = async () => {
    const e = new Error("The user aborted a request.");
    e.name = "AbortError";
    throw e;
  };
  await assert.rejects(
    () => coreSandbox.rpc("SendUserCascadeMessage", {}),
    (err) => err.isTimeout === true && err.code === "gateway_timeout"
  );

  // 2. Test actions.js isSendTimeoutOrDispatchedError across structured flags & all 8 locales
  const actionsSandbox = {
    console,
    Date,
    Math,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    setTimeout: () => 1,
    clearTimeout: () => {},
  };
  actionsSandbox.window = actionsSandbox;
  vm.createContext(actionsSandbox);
  vm.runInContext(actionsSource, actionsSandbox, { filename: "web/js/actions.js" });

  assert.equal(actionsSandbox.isSendTimeoutOrDispatchedError({ isTimeout: true, message: "opaque" }), true);
  assert.equal(actionsSandbox.isSendTimeoutOrDispatchedError({ code: "gateway_timeout", message: "opaque" }), true);
  assert.equal(actionsSandbox.isSendTimeoutOrDispatchedError(new Error("HTTP 400 Bad Request")), false);
  for (const phrase of [
    "Request timed out",
    "指令已成功送达服务器，但等待响应超时",
    "指令已成功送達伺服器，但等待回應逾時",
    "指示はサーバーに届きましたが、応答がタイムアウトしました",
    "명령이 서버에 도달했지만 응답 시간이 초과되었어요",
    "O comando chegou ao servidor, mas a resposta expirou",
    "Komut sunucuya ulaştı ancak yanıt zaman aşımına uğradı",
    "Lệnh đã tới máy chủ nhưng hết thời gian chờ phản hồi",
    "Команда доставлена на сервер, но время ожидания ответа истекло",
    "El comando llegó al servidor, pero expiró el tiempo de espera",
    "Der Befehl hat den Server erreicht, aber die Antwortzeit ist abgelaufen",
    "La commande a atteint le serveur, mais le délai d'attente de réponse a expiré",
    "Perintah sampai di server, tetapi respons habis waktu",
    "ส่งคำสั่งถึงเซิร์ฟเวอร์แล้ว แต่หมดเวลารอการตอบกลับ",
    "Il comando ha raggiunto il server, ma la risposta è andata in timeout",
    "Polecenie dotarło do serwera, ale upłynął limit czasu odpowiedzi",
    "وصل الأمر إلى الخادم، لكن انتهت مهلة الاستجابة",
    "Команду доставлено на сервер, але час очікування відповіді вичерпано",
    "הפקודה הגיעה לשרת, אך פג זמן ההמתנה לתגובה",
    "Perintah sampai ke pelayan, tetapi masa menunggu respons tamat",
  ]) {
    assert.equal(
      actionsSandbox.isSendTimeoutOrDispatchedError(new Error(phrase)),
      true,
      `actions.js must recognize localized timeout: ${phrase}`
    );
  }
});

// =============================================================================
// #F31: init.js MgyDiagLogs.sanitize redacts all expanded secret patterns
// =============================================================================
test("#F31 init.js sanitizeDiag masks relay/OAuth/JWT/API/GitHub tokens, CLI flags, and email local-parts", () => {
  const start = initSource.indexOf("const sanitizeDiag = (raw) =>");
  assert.ok(start > 0, "sanitizeDiag must exist in web/js/init.js");
  const end = initSource.indexOf("\n    const pushWebLog", start);
  assert.ok(end > start, "pushWebLog marker must follow sanitizeDiag in web/js/init.js");
  const snippet = initSource.slice(start, end) + "\nthis.sanitizeDiag = sanitizeDiag;";

  const sandbox = { String };
  vm.createContext(sandbox);
  vm.runInContext(snippet, sandbox, { filename: "web/js/init.js#sanitizeDiag" });

  const input = [
    "relay=mgyr1.payload123.sig456",
    "tok_abc123456789",
    "ya29.a0AfH6SM_ACCESS_SECRET",
    "1//04abcDEF_REFRESH_SECRET",
    "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV",
    "sk-proj-secretKey123456",
    "rk_live_secretKey123456",
    "pk_live_secretKey123456",
    "AIzaSySecretGoogleKey1234567890",
    "ghp_githubPersonalToken12345",
    "ghr_githubRefreshToken12345",
    "--csrf_token myCsrfSecret999",
    "--auth-token=myEqSecret888",
    "--api-key secretApiKey777",
    "--password 'my quoted pass'",
    "--csrf rawCsrfVal555",
    "user bob.jones@company.org signed in",
    "asset icon@2x.png hero@3x.webp repo git@github.com:org/repo.git",
  ].join(" ");

  const out = sandbox.sanitizeDiag(input);
  for (const leaked of [
    "mgyr1.payload123",
    "tok_abc123456789",
    "ya29.a0AfH6SM_ACCESS_SECRET",
    "1//04abcDEF_REFRESH_SECRET",
    "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9",
    "sk-proj-secretKey123456",
    "rk_live_secretKey123456",
    "pk_live_secretKey123456",
    "AIzaSySecretGoogleKey1234567890",
    "ghp_githubPersonalToken12345",
    "ghr_githubRefreshToken12345",
    "myCsrfSecret999",
    "myEqSecret888",
    "secretApiKey777",
    "my quoted pass",
    "rawCsrfVal555",
    "bob.jones@company.org",
  ]) {
    assert.equal(out.includes(leaked), false, `sanitizeDiag leaked: ${leaked}\nOutput: ${out}`);
  }
  assert.match(out, /b\*\*\*@company\.org/);
  assert.ok(out.includes("icon@2x.png"), "must not corrupt Retina @2x asset filenames");
  assert.ok(out.includes("hero@3x.webp"), "must not corrupt Retina @3x asset filenames");
  assert.ok(out.includes("git@github.com"), "must not corrupt git SSH remote URLs");
});

// =============================================================================
// #P2-9a: actions.js attachment-only fallback text uses t("请查收附件") everywhere
// =============================================================================
test("#P2-9a actions.js translates attachment-only fallback text via t(\"请查收附件\") in all send paths", () => {
  const occurrences = actionsSource.match(/["']请查收附件["']/g) || [];
  assert.ok(occurrences.length >= 2, "expected attachment fallback text in both draft and active send paths");
  const translatedOccurrences = actionsSource.match(/t\("请查收附件"\)/g) || [];
  assert.equal(
    translatedOccurrences.length,
    2,
    "both draft-send and sendMessage() attachment-only paths must call t(\"请查收附件\")"
  );
  assert.equal(
    /\?\s*"请查收附件"\s*:\s*""/.test(actionsSource),
    false,
    "actions.js must not contain bare untranslated ? \"请查收附件\" : \"\" literal"
  );
});

// =============================================================================
// Web PWA model sync priority, JetboxWriteState X-Cascade-Id & synthetic Orchestrator,
// and open-session catalog refresh protection
// =============================================================================
test("Web PWA prioritizes session activeModel over global desktopActiveModel and syncs JetboxWriteState cleanly", async () => {
  const rpcCalls = [];
  const storage = createMemStorage({
    agy_favorite_model_1: "gemini-4-neon-high",
    agy_favorite_model_2: "claude-sonnet-5-5-medium",
    agy_active_model: "gemini-4-neon-high",
  });
  const sandbox = {
    console,
    Date,
    Math,
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    JSON,
    Promise,
    Error,
    RegExp,
    setTimeout: () => 1,
    clearTimeout: () => {},
    setInterval: () => 1,
    clearInterval: () => {},
    localStorage: storage,
    document: {
      addEventListener: () => {},
      getElementById: () => null,
      querySelector: () => null,
      querySelectorAll: () => [],
      visibilityState: "visible",
    },
    navigator: { onLine: true },
    location: { origin: "https://example.invalid", protocol: "https:", host: "example.invalid" },
    addEventListener: () => {},
    escapeHtml: (s) => String(s ?? ""),
    activeDraftSession: null,
    fetch: async (url, init = {}) => {
      rpcCalls.push({
        url: String(url),
        headers: init.headers || {},
        body: init.body ? JSON.parse(init.body) : null,
      });
      return { ok: true, status: 200, headers: new Map(), json: async () => ({}) };
    },
  };
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(coreSource, sandbox, { filename: "web/js/core.js" });
  vm.runInContext(modelsSource, sandbox, { filename: "web/js/models.js" });
  vm.runInContext('activeCascadeId = "conv-neon-1";', sandbox);
  // Ensure scripts see the live catalog with a synthetic Orchestrator+effort option (no enum)
  sandbox.applyModelCatalog({
    live: true,
    models: [
      { id: "gemini-4-neon-xhigh", name: "Gemini 4 Neon (XHigh)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M535" },
      { id: "gemini-4-neon-high", name: "Gemini 4 Neon (High)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M532" },
      { id: "claude-sonnet-5-5-medium", name: "Claude Sonnet 5.5 (Medium)", provider: "claude", enum: "MODEL_PLACEHOLDER_M404" },
      { id: "gemini-pro-orchestrator-neon-xhigh", name: "Orchestrator (Neon) (XHigh)", provider: "orchestrator" },
    ],
    defaults: { gemini: "gemini-4-neon-high", claude: "claude-sonnet-5-5-medium" },
    modelPreferences: {
      customized: true,
      favoriteModel1: "claude-sonnet-5-5-medium",
      favoriteModel2: "gemini-4-neon-high",
    },
  }, { fromCache: false, adoptRemote: true });

  // 1. Open existing conversation must NOT be overwritten by remote favoriteModel1 during catalog refresh
  assert.equal(
    vm.runInContext("activeModel", sandbox),
    "gemini-4-neon-high",
    "applyModelCatalog must not clobber activeModel while viewing an existing conversation"
  );

  // 2. Session activeModel MUST win over global desktopActiveModel (parity with iOS/Android)
  const aligned1 = sandbox.resolveAlignedConversationModel({
    activeModel: "gemini-4-neon-xhigh",
    desktopActiveModel: "claude-sonnet-5-5-medium",
  }, { isDraft: false });
  assert.equal(aligned1, "gemini-4-neon-xhigh");
  sandbox.syncActiveModel(aligned1);
  assert.equal(vm.runInContext("activeModel", sandbox), "gemini-4-neon-xhigh");

  // 3. Subsequent frame without activeModel (e.g. transient retry/error) must NOT regress to desktopActiveModel
  const aligned2 = sandbox.resolveAlignedConversationModel({
    activeModel: "",
    desktopActiveModel: "claude-sonnet-5-5-medium",
  }, { isDraft: false });
  assert.equal(aligned2, "");

  // 4. Fresh non-draft conversation before session model resolves falls back cleanly to desktopActiveModel
  vm.runInContext("hasResolvedSessionModel = false; hasUserManuallySelectedModel = false;", sandbox);
  const aligned3 = sandbox.resolveAlignedConversationModel({
    activeModel: "",
    desktopActiveModel: "gemini-4-neon-high",
  }, { isDraft: false });
  assert.equal(aligned3, "gemini-4-neon-high");

  // 5. Draft session must ignore desktopActiveModel so Favorite 1 stays intact
  const alignedDraft = sandbox.resolveAlignedConversationModel({
    activeModel: "",
    desktopActiveModel: "claude-sonnet-5-5-medium",
  }, { isDraft: true });
  assert.equal(alignedDraft, "");

  // 6. applySelectedModel sends X-Cascade-Id and preserves synthetic Orchestrator+effort IDs
  rpcCalls.length = 0;
  await sandbox.applySelectedModel("gemini-pro-orchestrator-neon-xhigh");
  assert.equal(rpcCalls.length, 1);
  assert.match(rpcCalls[0].url, /\/JetboxWriteState$/);
  assert.equal(rpcCalls[0].headers["X-Cascade-Id"], "conv-neon-1");
  assert.equal(rpcCalls[0].body.appState.lastSelectedAgentModel, "gemini-pro-orchestrator-neon-xhigh");

  // Regular model still sends its protobuf enum with X-Cascade-Id
  await sandbox.applySelectedModel("gemini-4-neon-xhigh");
  assert.equal(rpcCalls.length, 2);
  assert.equal(rpcCalls[1].headers["X-Cascade-Id"], "conv-neon-1");
  assert.equal(rpcCalls[1].body.appState.lastSelectedAgentModel, "MODEL_PLACEHOLDER_M535");

  // 7. chat.js must never revert to prioritizing desktopActiveModel before activeModel
  assert.equal(
    /desktopActiveModel\s*\|\|\s*(data|info)\.activeModel/.test(chatSource),
    false,
    "web/js/chat.js must prioritize activeModel over desktopActiveModel"
  );

  // 8. When the active account downgrades from Pro to Free (live catalog drops Neon),
  // applyModelCatalog AND syncActiveModel must automatically downgrade the open old conversation
  // off the unavailable Pro model instead of leaving it stuck on a failing model.
  sandbox.applyModelCatalog({
    live: true,
    models: [
      { id: "gemini-4-hydrogen-high", name: "Gemini 4 Hydrogen (High)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M525" },
      { id: "gemini-3.8-flash-high", name: "Gemini 3.8 Flash (High)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M318" },
    ],
    defaults: { gemini: "gemini-4-hydrogen-high" },
  }, { fromCache: false, adoptRemote: true });
  assert.equal(
    vm.runInContext("activeModel", sandbox),
    "gemini-4-hydrogen-high",
    "applyModelCatalog must downgrade unavailable Pro activeModel on an open old conversation"
  );
  assert.equal(
    vm.runInContext("hasUserManuallySelectedModel", sandbox),
    false,
    "downgrading an unavailable manual selection should clear stale manual lock"
  );
  sandbox.syncActiveModel("gemini-4-neon-high");
  assert.equal(
    vm.runInContext("activeModel", sandbox),
    "gemini-4-hydrogen-high",
    "syncActiveModel must not re-apply an unavailable Pro model from an old trajectory"
  );
});

test("e2ee.js forwards mgy_lang cookie (never auth cookies) and browser Accept-Language inside encrypted RPC and bypasses /gateway/desktop-bundle.js", async () => {
  const { webcrypto } = await import("node:crypto");
  const rawKey = new Uint8Array(32).fill(0x33);
  const keyB64 = Buffer.from(rawKey).toString("base64url");
  const aesKey = await webcrypto.subtle.importKey("raw", rawKey, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);

  const capturedInner = [];
  const bypassCalls = [];

  const storage = (() => {
    const m = new Map([
      ["agy_e2ee_device_id", "dev-lang-1"],
      ["agy_e2ee_key_b64", keyB64],
      ["agy_e2ee_bearer", "tok-lang-secret"],
    ]);
    return {
      getItem: (k) => (m.has(k) ? m.get(k) : null),
      setItem: (k, v) => m.set(k, String(v)),
      removeItem: (k) => m.delete(k),
    };
  })();

  const sandbox = {
    console, Date, Math, JSON, URL, URLSearchParams, Headers, Request, Response, Uint8Array,
    DataView, ArrayBuffer, TextEncoder, TextDecoder, EventTarget, Set, Map, Promise, Error,
    setTimeout, clearTimeout,
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    crypto: webcrypto,
    fetch: async (input, init = {}) => {
      const u = typeof input === "string" ? input : input.url;
      if (u === "/api/v1/e2ee/rpc") {
        const frame = new Uint8Array(init.body);
        const aad = new TextEncoder().encode("mgy-e2ee-v1:dev-lang-1:c2s");
        const plain = new Uint8Array(
          await webcrypto.subtle.decrypt({ name: "AES-GCM", iv: frame.slice(0, 12), additionalData: aad }, aesKey, frame.slice(12))
        );
        const decoded = JSON.parse(new TextDecoder().decode(plain));
        capturedInner.push(decoded);

        const respPlain = new TextEncoder().encode(JSON.stringify({ s: 200, h: { "Content-Type": "text/html" }, b: Buffer.from("<html></html>").toString("base64") }));
        const iv = webcrypto.getRandomValues(new Uint8Array(12));
        const s2cAad = new TextEncoder().encode("mgy-e2ee-v1:dev-lang-1:s2c");
        const ct = new Uint8Array(await webcrypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData: s2cAad }, aesKey, respPlain));
        const out = new Uint8Array(12 + ct.length);
        out.set(iv, 0);
        out.set(ct, 12);
        return new Response(out, { status: 200 });
      }
      bypassCalls.push(u);
      return new Response("/*bundle*/", { status: 200 });
    },
    WebSocket: class {},
    localStorage: storage,
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    location: {
      protocol: "https:", hostname: "r-8e3080a9.hk2.multigravity.app", host: "r-8e3080a9.hk2.multigravity.app",
      origin: "https://r-8e3080a9.hk2.multigravity.app", pathname: "/", search: "", hash: "",
      href: "https://r-8e3080a9.hk2.multigravity.app/", replace: () => {},
    },
    history: { replaceState: () => {} },
    navigator: { languages: ["zh-CN", "zh", "en-US"], language: "zh-CN" },
    document: {
      cookie: "agy_dt=must_never_leak; mgy_lang=zh; other=1",
      querySelector: () => null,
      documentElement: { getAttribute: () => "" },
    },
    __MGY_FORCE_E2EE__: true,
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(e2eeSource, sandbox, { filename: "web/js/e2ee.js#locale-forward" });

  const resp = await sandbox.fetch("/desktop", { headers: { Accept: "text/html" } });
  assert.equal(resp.status, 200);
  assert.equal(capturedInner.length, 1);
  assert.equal(capturedInner[0].p, "/desktop");
  assert.equal(capturedInner[0].h["Cookie"], "mgy_lang=zh", "only mgy_lang cookie must be forwarded");
  assert.equal(capturedInner[0].h["Accept-Language"], "zh-CN,zh;q=0.9,en-US;q=0.8");
  assert.equal(capturedInner[0].h["Authorization"], "Bearer tok-lang-secret");

  // /gateway/desktop-bundle.js must bypass E2EE RPC just like /main.js
  await sandbox.fetch("/gateway/desktop-bundle.js?v=abcd1234");
  assert.equal(bypassCalls.length, 1);
  assert.match(bypassCalls[0], /^\/gateway\/desktop-bundle\.js\?v=abcd1234$/);
});

test("e2ee.js preserves Content-Disposition filename*=UTF-8'' when legacy gateway sends non-ASCII filename", async () => {
  const { webcrypto } = await import("node:crypto");
  const rawKey = new Uint8Array(32).fill(0x55);
  const keyB64 = Buffer.from(rawKey).toString("base64url");
  const aesKey = await webcrypto.subtle.importKey("raw", rawKey, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);

  const legacyDisp =
    'attachment; filename="Article_80_雷电9_Antigravity_0刀开通GeminiPro教程.html"; ' +
    "filename*=UTF-8''Article_80_%E9%9B%B7%E7%94%B59_Antigravity_0%E5%88%80%E5%BC%80%E9%80%9AGeminiPro%E6%95%99%E7%A8%8B.html";

  const storage = (() => {
    const m = new Map([
      ["agy_e2ee_device_id", "dev-cd-1"],
      ["agy_e2ee_key_b64", keyB64],
      ["agy_e2ee_bearer", "tok-cd-secret"],
    ]);
    return {
      getItem: (k) => (m.has(k) ? m.get(k) : null),
      setItem: (k, v) => m.set(k, String(v)),
      removeItem: (k) => m.delete(k),
    };
  })();

  const sandbox = {
    console, Date, Math, JSON, URL, URLSearchParams, Headers, Request, Response, Uint8Array,
    DataView, ArrayBuffer, TextEncoder, TextDecoder, EventTarget, Set, Map, Promise, Error,
    setTimeout, clearTimeout,
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    crypto: webcrypto,
    fetch: async (input) => {
      const u = typeof input === "string" ? input : input.url;
      assert.equal(u, "/api/v1/e2ee/rpc");
      const respPlain = new TextEncoder().encode(
        JSON.stringify({
          s: 200,
          h: {
            "Content-Type": "text/html; charset=utf-8",
            "Content-Disposition": legacyDisp,
          },
          b: Buffer.from("<html><body>ok</body></html>").toString("base64"),
        })
      );
      const iv = webcrypto.getRandomValues(new Uint8Array(12));
      const s2cAad = new TextEncoder().encode("mgy-e2ee-v1:dev-cd-1:s2c");
      const ct = new Uint8Array(await webcrypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData: s2cAad }, aesKey, respPlain));
      const out = new Uint8Array(12 + ct.length);
      out.set(iv, 0);
      out.set(ct, 12);
      return new Response(out, { status: 200 });
    },
    WebSocket: class {},
    localStorage: storage,
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    location: {
      protocol: "https:", hostname: "r-2b6ce1ef.hk2.multigravity.app", host: "r-2b6ce1ef.hk2.multigravity.app",
      origin: "https://r-2b6ce1ef.hk2.multigravity.app", pathname: "/", search: "", hash: "",
      href: "https://r-2b6ce1ef.hk2.multigravity.app/", replace: () => {},
    },
    history: { replaceState: () => {} },
    navigator: { languages: ["zh-CN"], language: "zh-CN" },
    document: { cookie: "", querySelector: () => null, documentElement: { getAttribute: () => "" } },
    __MGY_FORCE_E2EE__: true,
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(e2eeSource, sandbox, { filename: "web/js/e2ee.js#non-ascii-cd" });

  const resp = await sandbox.fetch("/api/v1/files/raw?uri=file:///tmp/test.html");
  assert.equal(resp.status, 200);
  const cd = resp.headers.get("Content-Disposition");
  assert.ok(cd, "Content-Disposition header must not be dropped");
  assert.ok(cd.startsWith("attachment;"), `expected attachment prefix, got ${cd}`);
  assert.ok(
    cd.includes("filename*=UTF-8''Article_80_%E9%9B%B7%E7%94%B59_Antigravity_0%E5%88%80%E5%BC%80%E9%80%9AGeminiPro%E6%95%99%E7%A8%8B.html"),
    `expected RFC 5987 filename* preserved, got ${cd}`
  );
  assert.equal(await resp.text(), "<html><body>ok</body></html>");
});

test("e2ee.js preserves creds on sidecar-ui upstream 401 and encodes cross-realm ArrayBuffer WS frames as binary", async () => {
  const { webcrypto } = await import("node:crypto");
  const rawKey = new Uint8Array(32).fill(0x66);
  const keyB64 = Buffer.from(rawKey).toString("base64url");
  const aesKey = await webcrypto.subtle.importKey("raw", rawKey, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);

  const storageMap = new Map([
    ["agy_e2ee_device_id", "dev-sc-1"],
    ["agy_e2ee_key_b64", keyB64],
    ["agy_e2ee_bearer", "tok-sc-secret"],
  ]);
  const storage = {
    getItem: (k) => (storageMap.has(k) ? storageMap.get(k) : null),
    setItem: (k, v) => storageMap.set(k, String(v)),
    removeItem: (k) => storageMap.delete(k),
  };

  const sentWSFrames = [];
  class FakeRawWS extends EventTarget {
    constructor(url) {
      super();
      this.url = url;
      this.readyState = 1;
      setTimeout(() => this.dispatchEvent(new Event("open")), 0);
    }
    send(frame) {
      sentWSFrames.push(frame);
    }
    close() {
      this.readyState = 3;
    }
  }
  FakeRawWS.CONNECTING = 0;
  FakeRawWS.OPEN = 1;
  FakeRawWS.CLOSING = 2;
  FakeRawWS.CLOSED = 3;

  const sandbox = {
    console, Date, Math, JSON, URL, URLSearchParams, Headers, Request, Response, Uint8Array,
    DataView, ArrayBuffer, TextEncoder, TextDecoder, EventTarget, Event, MessageEvent,
    CloseEvent: typeof CloseEvent !== "undefined" ? CloseEvent : class extends Event {},
    Set, Map, Promise, Error, Blob, setTimeout, clearTimeout,
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    crypto: webcrypto,
    fetch: async () => {
      const respPlain = new TextEncoder().encode(
        JSON.stringify({
          s: 401,
          h: { "Content-Type": "application/json" },
          b: Buffer.from(JSON.stringify({ error: "unauthorized" })).toString("base64"),
        })
      );
      const iv = webcrypto.getRandomValues(new Uint8Array(12));
      const s2cAad = new TextEncoder().encode("mgy-e2ee-v1:dev-sc-1:s2c");
      const ct = new Uint8Array(await webcrypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData: s2cAad }, aesKey, respPlain));
      const out = new Uint8Array(12 + ct.length);
      out.set(iv, 0);
      out.set(ct, 12);
      return new Response(out, { status: 200 });
    },
    WebSocket: FakeRawWS,
    localStorage: storage,
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    location: {
      protocol: "https:", hostname: "r-2b6ce1ef.hk2.multigravity.app", host: "r-2b6ce1ef.hk2.multigravity.app",
      origin: "https://r-2b6ce1ef.hk2.multigravity.app", pathname: "/", search: "", hash: "",
      href: "https://r-2b6ce1ef.hk2.multigravity.app/", replace: () => {},
    },
    history: { replaceState: () => {} },
    navigator: { languages: ["en"], language: "en" },
    document: { cookie: "", querySelector: () => null, documentElement: { getAttribute: () => "" } },
    __MGY_FORCE_E2EE__: true,
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(e2eeSource, sandbox, { filename: "web/js/e2ee.js#sidecar-hardening" });

  // 1. Upstream 401 {"error":"unauthorized"} from /gateway/sidecar-ui/ must NOT wipe E2EE credentials.
  const resp = await sandbox.fetch("/gateway/sidecar-ui/agy-market/market_pane/api/state");
  assert.equal(resp.status, 401);
  assert.equal(storageMap.get("agy_e2ee_device_id"), "dev-sc-1");
  assert.equal(storageMap.get("agy_e2ee_key_b64"), keyB64);

  // 2. Cross-realm ArrayBuffer sent from a child iframe into parent E2EEWebSocket must be encrypted as binary (msgType=2).
  const childArrayBuffer = vm.runInNewContext("new Uint8Array([0xde, 0xad, 0xbe, 0xef]).buffer");
  assert.equal(childArrayBuffer instanceof ArrayBuffer, false, "test precondition: cross-realm ArrayBuffer");
  const ws = new sandbox.WebSocket("wss://r-2b6ce1ef.hk2.multigravity.app/gateway/sidecar-ui/agy-market/market_pane/ws");
  await new Promise((r) => setTimeout(r, 25));
  ws.send(childArrayBuffer);
  await new Promise((r) => setTimeout(r, 25));
  assert.equal(sentWSFrames.length, 2, "expected open frame + 1 data frame");
  const dataFrame = sentWSFrames[1];
  const plain = new Uint8Array(
    await webcrypto.subtle.decrypt(
      { name: "AES-GCM", iv: dataFrame.subarray(0, 12), additionalData: new TextEncoder().encode("mgy-e2ee-v1:dev-sc-1:ws-c2s") },
      aesKey,
      dataFrame.subarray(12)
    )
  );
  assert.equal(plain[0], 2, "expected binary WS message type (2), not stringified text (1)");
  assert.deepEqual(Array.from(plain.subarray(1)), [0xde, 0xad, 0xbe, 0xef]);
});

test("sidecar HTML runtime shim preserves blob/external CSP boundary, clamps relative paths, and supports XHR abort", async () => {
  const goSrc = fs.readFileSync(path.join(__dirname, "../internal/proxy/phase3_mcp_sidecar_git.go"), "utf8");
  const m = goSrc.match(/shimCode := `([^`]+)` \+ quotedPrefix \+ `([^`]+)`/);
  assert.ok(m, "expected shimCode template in phase3_mcp_sidecar_git.go");
  const shimSource = m[1] + JSON.stringify("/gateway/sidecar-ui/agy-market/market_pane") + m[2];

  const parentFetches = [];
  const localFetches = [];
  const parentWS = [];
  const localWS = [];

  class FakeParentWS {
    constructor(u, pr) {
      parentWS.push({ u, pr });
    }
  }
  class FakeLocalWS {
    constructor(u, pr) {
      localWS.push({ u, pr });
    }
  }
  FakeLocalWS.CONNECTING = 0;
  FakeLocalWS.OPEN = 1;
  FakeLocalWS.CLOSING = 2;
  FakeLocalWS.CLOSED = 3;

  class FakeXHR extends EventTarget {
    open(m, u) {
      this._nativeOpen = [m, u];
    }
    setRequestHeader() {}
    send() {
      this._nativeSend = true;
    }
    abort() {
      this._nativeAbort = true;
    }
    getResponseHeader() { return null; }
    getAllResponseHeaders() { return ""; }
  }

  let abortReject = null;
  const parentWin = {
    __MGY_E2EE__: { isRelayOrigin: () => true },
    fetch: (u, opts) => {
      parentFetches.push({ u, opts });
      if (u.endsWith("/hang")) {
        return new Promise((_, reject) => {
          abortReject = reject;
          if (opts && opts.signal) {
            opts.signal.addEventListener("abort", () => reject(new Error("aborted")));
          }
        });
      }
      return Promise.resolve(new Response('{"ok":true}', { status: 200, headers: { "Content-Type": "application/json" } }));
    },
    WebSocket: FakeParentWS,
  };

  const childSandbox = {
    console, URL, URLSearchParams, Headers, Request, Response, Uint8Array, Event, EventTarget, AbortController,
    location: {
      href: "https://r-demo.multigravity.app/gateway/sidecar-ui/agy-market/market_pane/sub/index.html?k=1",
      origin: "https://r-demo.multigravity.app",
      host: "r-demo.multigravity.app",
      pathname: "/gateway/sidecar-ui/agy-market/market_pane/sub/index.html",
      search: "?k=1",
    },
    fetch: (i, n) => {
      localFetches.push({ i, n });
      return Promise.resolve(new Response("local"));
    },
    XMLHttpRequest: FakeXHR,
    WebSocket: FakeLocalWS,
    EventSource: class { constructor(u) { this.u = u; } },
    parent: parentWin,
  };
  childSandbox.window = childSandbox;
  vm.createContext(childSandbox);
  vm.runInContext(shimSource, childSandbox, { filename: "sidecar-shim.js" });

  // 1. blob: and external URLs must stay untouched and use iframe's local fetch (never bypass iframe CSP via parent.fetch).
  await childSandbox.fetch("blob:https://r-demo.multigravity.app/1234-5678");
  await childSandbox.fetch("https://external.example/data.json");
  assert.equal(parentFetches.length, 0, "external/blob fetch must not delegate to parent E2EE fetch");
  assert.equal(localFetches[0].i, "blob:https://r-demo.multigravity.app/1234-5678");
  assert.equal(localFetches[1].i, "https://external.example/data.json");

  // 2. Relative ../ traversal clamps inside sidecar prefix and bridges via parent.fetch; headers fold case-insensitively.
  await childSandbox.fetch("../../api/state", { headers: [["X-Test", "a"], ["x-test", "b"]] });
  assert.equal(parentFetches.length, 1);
  assert.equal(parentFetches[0].u, "/gateway/sidecar-ui/agy-market/market_pane/api/state");
  assert.deepEqual({ ...parentFetches[0].opts.headers }, { "X-Test": "a, b" });

  // 3. External WebSocket stays on iframe's local WebSocket; relative same-host WS bridges via parent.WebSocket.
  new childSandbox.WebSocket("wss://external.example/live");
  new childSandbox.WebSocket("../../ws");
  assert.equal(localWS.length, 1);
  assert.equal(localWS[0].u, "wss://external.example/live");
  assert.equal(parentWS.length, 1);
  assert.equal(parentWS[0].u, "wss://r-demo.multigravity.app/gateway/sidecar-ui/agy-market/market_pane/ws");
  assert.equal(childSandbox.WebSocket.OPEN, 1);

  // 4. Async XHR with URL object + abort() cancels via AbortController and fires abort (never load).
  const xhr = new childSandbox.XMLHttpRequest();
  const events = [];
  xhr.addEventListener("load", () => events.push("load"));
  xhr.addEventListener("abort", () => events.push("abort"));
  xhr.addEventListener("loadend", () => events.push("loadend"));
  xhr.open("POST", new URL("/hang", "https://r-demo.multigravity.app"));
  xhr.setRequestHeader("X-Custom", "1");
  xhr.setRequestHeader("x-custom", "2");
  xhr.send("payload");
  xhr.abort();
  await new Promise((r) => setTimeout(r, 10));
  assert.deepEqual({ ...parentFetches[1].opts.headers }, { "X-Custom": "1, 2" });
  assert.equal(parentFetches[1].u, "/gateway/sidecar-ui/agy-market/market_pane/hang");
  assert.ok(events.includes("abort") && events.includes("loadend") && !events.includes("load"), `unexpected XHR events: ${events}`);
  assert.ok(abortReject !== null);
});

test("sidecar HTML runtime shim delegates relay EventSource and GET SSE fetch to parent E2EE stream bridge while preserving external CSP", async () => {
  const goSrc = fs.readFileSync(path.join(__dirname, "../internal/proxy/phase3_mcp_sidecar_git.go"), "utf8");
  const m = goSrc.match(/shimCode := `([^`]+)` \+ quotedPrefix \+ `([^`]+)`/);
  assert.ok(m, "expected shimCode template in phase3_mcp_sidecar_git.go");
  const shimSource = m[1] + JSON.stringify("/gateway/sidecar-ui/sse-demo/live") + m[2];

  const parentFetches = [];
  const parentStreamFetches = [];
  const parentES = [];
  const localES = [];

  class FakeLocalES {
    constructor(u, o) {
      this.url = u;
      this.opts = o;
      localES.push({ u, o });
    }
  }
  FakeLocalES.CONNECTING = 0;
  FakeLocalES.OPEN = 1;
  FakeLocalES.CLOSED = 2;

  const parentWin = {
    __MGY_E2EE__: {
      isRelayOrigin: () => true,
      fetchSidecarStream: (u, opts, ownerWin) => {
        parentStreamFetches.push({ u, opts, ownerWin });
        return Promise.resolve(new Response("data: ok\n\n", { status: 200, headers: { "Content-Type": "text/event-stream" } }));
      },
      createSidecarEventSource: (u, opts, ownerWin) => {
        const fake = { bridged: true, url: u, opts, ownerWin };
        parentES.push(fake);
        return fake;
      },
    },
    fetch: (u, opts) => {
      parentFetches.push({ u, opts });
      return Promise.resolve(new Response('{"ok":true}', { status: 200 }));
    },
    WebSocket: class {},
  };

  const childSandbox = {
    console, URL, URLSearchParams, Headers, Request, Response, Uint8Array, Event, EventTarget, AbortController,
    location: {
      href: "https://r-demo.multigravity.app/gateway/sidecar-ui/sse-demo/live/index.html",
      origin: "https://r-demo.multigravity.app",
      host: "r-demo.multigravity.app",
      pathname: "/gateway/sidecar-ui/sse-demo/live/index.html",
      search: "",
    },
    fetch: () => Promise.resolve(new Response("local")),
    EventSource: FakeLocalES,
    WebSocket: class {},
    parent: parentWin,
  };
  childSandbox.window = childSandbox;
  vm.createContext(childSandbox);
  vm.runInContext(shimSource, childSandbox, { filename: "sidecar-shim-sse.js" });

  const childGlobalWin = vm.runInContext("window", childSandbox);

  // 1. Same-origin EventSource delegates to parent.__MGY_E2EE__.createSidecarEventSource with child window ref.
  const es1 = new childSandbox.EventSource("/events?channel=1", { withCredentials: true });
  assert.equal(es1.bridged, true);
  assert.equal(es1.url, "/gateway/sidecar-ui/sse-demo/live/events?channel=1");
  assert.equal(es1.ownerWin, childGlobalWin);
  assert.equal(childSandbox.EventSource.OPEN, 1);

  // 2. External EventSource stays on iframe's local EventSource (never bypasses CSP via parent).
  new childSandbox.EventSource("https://external.example/sse");
  assert.equal(localES.length, 1);
  assert.equal(localES[0].u, "https://external.example/sse");
  assert.equal(parentES.length, 1);

  // 3. GET fetch with Accept: text/event-stream delegates to fetchSidecarStream; POST SSE and normal GET stay on parent.fetch.
  await childSandbox.fetch("/events?k=2", { headers: { accept: "text/event-stream" } });
  await childSandbox.fetch(new Request("https://r-demo.multigravity.app/events?k=3", { headers: { Accept: "text/event-stream" } }));
  await childSandbox.fetch("/api/chat", { method: "POST", headers: { Accept: "text/event-stream" }, body: "{}" });
  await childSandbox.fetch("/api/state");

  assert.equal(parentStreamFetches.length, 2);
  assert.equal(parentStreamFetches[0].u, "/gateway/sidecar-ui/sse-demo/live/events?k=2");
  assert.equal(parentStreamFetches[0].ownerWin, childGlobalWin);
  assert.equal(parentStreamFetches[1].u, "/gateway/sidecar-ui/sse-demo/live/events?k=3");
  assert.equal(parentFetches.length, 2);
  assert.equal(parentFetches[0].u, "/gateway/sidecar-ui/sse-demo/live/api/chat");
  assert.equal(parentFetches[1].u, "/gateway/sidecar-ui/sse-demo/live/api/state");
});

test("e2ee.js SidecarEventSource & fetchSidecarStream tunnel SSE over dedicated E2EE rpc-mux WS with UTF-8 split, Last-Event-ID, 307 redirect, cancel, and leak guard", async () => {
  const { webcrypto } = await import("node:crypto");
  const rawKey = webcrypto.getRandomValues(new Uint8Array(32));
  const keyB64 = Buffer.from(rawKey).toString("base64url");
  const aesKey = await webcrypto.subtle.importKey("raw", rawKey, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);

  const enc = new TextEncoder();
  const dec = new TextDecoder();
  const openedWSPaths = [];
  const receivedMuxOpens = [];
  const receivedMuxCancels = [];
  let streamOpenCount = 0;

  function buildMuxFrame(type, id, payload) {
    const body = payload || new Uint8Array(0);
    const out = new Uint8Array(5 + body.length);
    out[0] = type;
    new DataView(out.buffer).setUint32(1, id >>> 0, false);
    if (body.length > 0) out.set(body, 5);
    return out;
  }

  class MockEncryptedRelayWS extends EventTarget {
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
        plain[0] = 2; // binary WS frame
        plain.set(muxFrame, 1);
        const iv = webcrypto.getRandomValues(new Uint8Array(12));
        const aadStr = this._useSeq
          ? `mgy-e2ee-v1:dev-sse-1:ws-s2c:${this._s2cSeq++}`
          : "mgy-e2ee-v1:dev-sse-1:ws-s2c";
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
              { name: "AES-GCM", iv: u8.subarray(0, 12), additionalData: enc.encode("mgy-e2ee-v1:dev-sse-1:ws-open") },
              aesKey,
              u8.subarray(12)
            )
          );
          const openMeta = JSON.parse(dec.decode(openPlain));
          this._useSeq = openMeta.seq === "v1";
          openedWSPaths.push(openMeta.path);
          return;
        }
        const aadStr = this._useSeq
          ? `mgy-e2ee-v1:dev-sse-1:ws-c2s:${this._c2sSeq++}`
          : "mgy-e2ee-v1:dev-sse-1:ws-c2s";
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
        const payload = mux.subarray(5);
        if (typ === 3) {
          receivedMuxCancels.push(id);
          return;
        }
        if (typ !== 1) return;
        const metaLen = new DataView(payload.buffer, payload.byteOffset).getUint32(0, false);
        const meta = JSON.parse(dec.decode(payload.subarray(4, 4 + metaLen)));
        receivedMuxOpens.push({ id, meta });

        if (meta.path === "/gateway/sidecar-ui/demo/old-events?channel=1") {
          this._sendS2C(buildMuxFrame(4, id, enc.encode(JSON.stringify({
            status: 307,
            headers: { Location: "/gateway/sidecar-ui/demo/events?channel=1" },
          }))));
          this._sendS2C(buildMuxFrame(6, id, null));
          return;
        }
        if (meta.path === "/gateway/sidecar-ui/demo/events?channel=1") {
          streamOpenCount++;
          this._sendS2C(buildMuxFrame(4, id, enc.encode(JSON.stringify({
            status: 200,
            headers: { "Content-Type": "text/event-stream; charset=utf-8" },
          }))));
          if (streamOpenCount === 1) {
            // Split multi-byte UTF-8 ("你好🚀") and \r\n across two chunks, plus retry clamp & custom event.
            const full = Buffer.from("\uFEFF: keepalive\r\nretry: 50\nid: evt-7\nevent: status\ndata: 你好🚀\r\ndata: line2\r\n\r\n", "utf8");
            const splitAt = full.indexOf(Buffer.from("🚀", "utf8")) + 2; // cut mid-emoji
            this._sendS2C(buildMuxFrame(5, id, new Uint8Array(full.subarray(0, splitAt))));
            this._sendS2C(buildMuxFrame(5, id, new Uint8Array(full.subarray(splitAt))));
            // End stream to trigger automatic reconnect carrying Last-Event-ID: evt-7
            this._sendS2C(buildMuxFrame(6, id, null));
          } else {
            this._sendS2C(buildMuxFrame(5, id, enc.encode("data: reconnected\n\n")));
          }
          return;
        }
        if (meta.path === "/gateway/sidecar-ui/demo/legacy-err") {
          this._sendS2C(buildMuxFrame(7, id, enc.encode("path not allowed")));
          return;
        }
        if (meta.path === "/gateway/sidecar-ui/demo/no-content") {
          this._sendS2C(buildMuxFrame(4, id, enc.encode(JSON.stringify({ status: 204, headers: {} }))));
          this._sendS2C(buildMuxFrame(6, id, null));
          return;
        }
        if (meta.path === "/gateway/sidecar-ui/demo/raw-fetch") {
          this._sendS2C(buildMuxFrame(4, id, enc.encode(JSON.stringify({
            status: 200,
            headers: { "Content-Type": "text/event-stream" },
          }))));
          this._sendS2C(buildMuxFrame(5, id, enc.encode("data: chunk-a\n\n")));
          return;
        }
      });
    }
    close() {
      this.readyState = 3;
      this.dispatchEvent(new CloseEvent("close", { code: 1000, reason: "", wasClean: true }));
    }
  }
  MockEncryptedRelayWS.CONNECTING = 0;
  MockEncryptedRelayWS.OPEN = 1;
  MockEncryptedRelayWS.CLOSING = 2;
  MockEncryptedRelayWS.CLOSED = 3;

  const storageMap = new Map([
    ["agy_e2ee_device_id", "dev-sse-1"],
    ["agy_e2ee_key_b64", keyB64],
    ["agy_e2ee_bearer", "tok-sse-1"],
  ]);
  const sandbox = {
    console, Date, Math, JSON, URL, URLSearchParams, Headers, Request, Response, ReadableStream,
    AbortController, DOMException, Uint8Array, DataView, ArrayBuffer, TextEncoder, TextDecoder,
    EventTarget, Event, MessageEvent,
    CloseEvent: typeof CloseEvent !== "undefined" ? CloseEvent : class extends Event {},
    Set, Map, Promise, Error, Blob, setTimeout, clearTimeout,
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    crypto: webcrypto,
    fetch: async () => new Response("ok"),
    WebSocket: MockEncryptedRelayWS,
    localStorage: {
      getItem: (k) => (storageMap.has(k) ? storageMap.get(k) : null),
      setItem: (k, v) => storageMap.set(k, String(v)),
      removeItem: (k) => storageMap.delete(k),
    },
    sessionStorage: { getItem: () => "ws-seq1", setItem: () => {}, removeItem: () => {} },
    location: {
      protocol: "https:", hostname: "r-2b6ce1ef.hk2.multigravity.app", host: "r-2b6ce1ef.hk2.multigravity.app",
      origin: "https://r-2b6ce1ef.hk2.multigravity.app", pathname: "/", search: "", hash: "",
      href: "https://r-2b6ce1ef.hk2.multigravity.app/", replace: () => {},
    },
    history: { replaceState: () => {} },
    navigator: { languages: ["en"], language: "en" },
    document: { cookie: "", querySelector: () => null, documentElement: { getAttribute: () => "" } },
    __MGY_FORCE_E2EE__: true,
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(e2eeSource, sandbox, { filename: "web/js/e2ee.js#sidecar-sse" });

  // Fake child iframe window for leak guard + cross-realm event checks
  const fakeFrameEl = { isConnected: true };
  const fakeChildDoc = {};
  const fakeChildWin = new EventTarget();
  fakeChildWin.closed = false;
  fakeChildWin.frameElement = fakeFrameEl;
  fakeChildWin.document = fakeChildDoc;
  fakeChildWin.Event = Event;
  fakeChildWin.MessageEvent = MessageEvent;

  // 1. SidecarEventSource with mgy_node, 307 redirect, UTF-8 split, custom event, retry clamp, and Last-Event-ID reconnect.
  const receivedStatus = [];
  const receivedMessages = [];
  const es = sandbox.__MGY_E2EE__.createSidecarEventSource(
    "/gateway/sidecar-ui/demo/old-events?channel=1&mgy_node=mac2",
    {},
    fakeChildWin
  );
  es.addEventListener("status", (ev) => receivedStatus.push({ data: ev.data, id: ev.lastEventId }));
  es.onmessage = (ev) => receivedMessages.push({ data: ev.data, id: ev.lastEventId });

  await new Promise((r) => setTimeout(r, 1250));
  assert.deepEqual(openedWSPaths, ["/gateway/rpc-mux?mgy_node=mac2"], "WS must target mgy_node and strip it from inner path");
  assert.equal(receivedStatus.length, 1);
  assert.equal(receivedStatus[0].data, "你好🚀\nline2");
  assert.equal(receivedStatus[0].id, "evt-7");
  assert.equal(receivedMessages.length, 1);
  assert.equal(receivedMessages[0].data, "reconnected");
  // Verify the reconnect sent Last-Event-ID: evt-7
  const reconnectOpen = receivedMuxOpens.find((x) => x.meta.path === "/gateway/sidecar-ui/demo/events?channel=1" && x.meta.headers["Last-Event-ID"] === "evt-7");
  assert.ok(reconnectOpen, "expected reconnect muxOpen to carry Last-Event-ID: evt-7");

  // Close EventSource and verify immediate MUX_CANCEL frame.
  const cancelsBeforeClose = receivedMuxCancels.length;
  es.close();
  await new Promise((r) => setTimeout(r, 30));
  assert.equal(es.readyState, 2);
  assert.ok(receivedMuxCancels.length > cancelsBeforeClose, "expected MUX_CANCEL immediately on es.close()");

  // 2. Legacy gateway path-not-allowed and 204 permanent failures must close without retrying.
  let legacyErrors = 0;
  const esLegacy = sandbox.__MGY_E2EE__.createSidecarEventSource("/gateway/sidecar-ui/demo/legacy-err", {}, fakeChildWin);
  esLegacy.onerror = () => { legacyErrors++; };
  let noContentErrors = 0;
  const es204 = sandbox.__MGY_E2EE__.createSidecarEventSource("/gateway/sidecar-ui/demo/no-content", {}, fakeChildWin);
  es204.onerror = () => { noContentErrors++; };
  await new Promise((r) => setTimeout(r, 80));
  assert.equal(esLegacy.readyState, 2);
  assert.equal(legacyErrors, 1);
  assert.equal(es204.readyState, 2);
  assert.equal(noContentErrors, 1);

  // 3. fetchSidecarStream returns streaming Response and sends MUX_CANCEL when reader cancels.
  const streamResp = await sandbox.__MGY_E2EE__.fetchSidecarStream(
    "/gateway/sidecar-ui/demo/raw-fetch",
    { method: "GET", headers: { Accept: "text/event-stream" } },
    fakeChildWin
  );
  assert.equal(streamResp.status, 200);
  const reader = streamResp.body.getReader();
  const first = await reader.read();
  assert.equal(dec.decode(first.value), "data: chunk-a\n\n");
  const cancelsBeforeReaderCancel = receivedMuxCancels.length;
  await reader.cancel();
  await new Promise((r) => setTimeout(r, 30));
  assert.ok(receivedMuxCancels.length > cancelsBeforeReaderCancel, "expected MUX_CANCEL on reader.cancel()");

  // 4. Orphaned iframe removal (pagehide) automatically cancels active EventSource stream.
  const orphanWin = new EventTarget();
  orphanWin.closed = false;
  orphanWin.frameElement = { isConnected: true };
  orphanWin.document = {};
  orphanWin.Event = Event;
  orphanWin.MessageEvent = MessageEvent;
  const esOrphan = sandbox.__MGY_E2EE__.createSidecarEventSource("/gateway/sidecar-ui/demo/raw-fetch", {}, orphanWin);
  await new Promise((r) => setTimeout(r, 40));
  const cancelsBeforeUnload = receivedMuxCancels.length;
  orphanWin.dispatchEvent(new Event("pagehide"));
  await new Promise((r) => setTimeout(r, 30));
  assert.equal(esOrphan.readyState, 2);
  assert.ok(receivedMuxCancels.length > cancelsBeforeUnload, "expected MUX_CANCEL on iframe pagehide");
});

test("sw.js skips Accept: text/event-stream on /gateway/sidecar-ui/ so SSE never hangs in unary /api/v1/e2ee/rpc", () => {
  const swSource = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");
  const m = swSource.match(/function shouldBridgeRelayE2EEPath\([\s\S]*?\n\}/);
  assert.ok(m, "expected shouldBridgeRelayE2EEPath in web/sw.js");
  const sandbox = { Headers };
  vm.createContext(sandbox);
  vm.runInContext(m[0], sandbox, { filename: "web/sw.js#bridge-check" });

  assert.equal(
    sandbox.shouldBridgeRelayE2EEPath("/gateway/sidecar-ui/demo/events", "GET", {
      headers: new Headers({ Accept: "text/event-stream" }),
    }),
    false
  );
  assert.equal(
    sandbox.shouldBridgeRelayE2EEPath("/gateway/sidecar-ui/demo/app.js", "GET", {
      headers: new Headers({ Accept: "*/*" }),
    }),
    true
  );
  assert.equal(
    sandbox.shouldBridgeRelayE2EEPath("/gateway/dev-preview/5173/src/api/company.ts", "GET", {
      headers: new Headers({ Accept: "*/*" }),
    }),
    true
  );
  assert.equal(
    sandbox.shouldBridgeRelayE2EEPath("/gateway/dev-preview/5173/events", "GET", {
      headers: new Headers({ Accept: "text/event-stream" }),
    }),
    false
  );
  assert.equal(
    sandbox.shouldBridgeRelayE2EEPath("/gateway/dev-preview/ports", "GET", {
      headers: new Headers({ Accept: "application/json" }),
    }),
    false
  );
});

test("#11.6 actions.js clearWebCache preserves agy_e2ee_*/mgy_e2ee_* credentials and dirty offline drafts without calling localStorage.clear()", () => {
  const actionsSource = readBundledAsset(path.join(__dirname, "js", "actions.js"));
  assert.equal(actionsSource.includes("localStorage.clear()"), false, "clearWebCache must never call localStorage.clear()");

  const startIdx = actionsSource.indexOf("const CACHE_CLEAR_PRESERVE_EXACT_KEYS");
  const endIdx = actionsSource.indexOf("async function clearWebCache()");
  assert.ok(startIdx > 0 && endIdx > startIdx, "expected clearNonCriticalLocalStorage helper in web/js/actions.js");
  const helperSrc = actionsSource.slice(startIdx, endIdx);

  const backing = new Map([
    ["agy_paired", "1"],
    ["agy_device_id", "dev-1"],
    ["agy_device_key", "key-1"],
    ["agy_e2ee_creds_v1", '{"deviceId":"d1","keyB64":"secret"}'],
    ["agy_e2ee_pub_pin", "pk123"],
    ["mgy_e2ee_force_origin", "1"],
    ["antigravity_language", "en"],
    ["antigravity_theme", "dark"],
    ["mgy_roaming_drafts_v1", JSON.stringify({
      globalRev: 12,
      drafts: {
        "conv:dirty-1": { text: "unsent work", dirty: true, rev: 1, updatedAt: 100 },
        "conv:clean-2": { text: "already synced", dirty: false, rev: 2, updatedAt: 90 },
        "session:draft-3": { text: "local only", dirty: false, rev: 0, updatedAt: 80 },
      },
    })],
    ["agy_session_drafts", JSON.stringify({
      "dirty-1": "unsent work",
      "clean-2": "stale synced",
      "unsynced-local": "local only note",
    })],
    ["mgy_ephemeral_cache_foo", "drop-me"],
    ["mgy_scroll_bookmarks", "drop-me-too"],
  ]);

  let clearCalled = false;
  const mockStorage = {
    get length() { return backing.size; },
    key(i) { return Array.from(backing.keys())[i] ?? null; },
    getItem(k) { return backing.has(k) ? backing.get(k) : null; },
    setItem(k, v) { backing.set(k, String(v)); },
    removeItem(k) { backing.delete(k); },
    clear() { clearCalled = true; backing.clear(); },
  };

  const sandbox = { Set, Array, Object, JSON, Number, String, Boolean };
  vm.createContext(sandbox);
  vm.runInContext(helperSrc, sandbox, { filename: "web/js/actions.js#clearWebCache" });

  sandbox.clearNonCriticalLocalStorage(mockStorage);

  assert.equal(clearCalled, false, "must remove non-critical keys selectively instead of calling storage.clear()");
  assert.equal(backing.get("agy_e2ee_creds_v1"), '{"deviceId":"d1","keyB64":"secret"}');
  assert.equal(backing.get("agy_e2ee_pub_pin"), "pk123");
  assert.equal(backing.get("mgy_e2ee_force_origin"), "1");
  assert.equal(backing.get("agy_paired"), "1");
  assert.equal(backing.get("agy_device_id"), "dev-1");
  assert.equal(backing.get("agy_device_key"), "key-1");
  assert.equal(backing.get("antigravity_language"), "en");
  assert.equal(backing.get("antigravity_theme"), "dark");
  assert.equal(backing.has("mgy_ephemeral_cache_foo"), false, "non-critical cache key must be removed");
  assert.equal(backing.has("mgy_scroll_bookmarks"), false, "ephemeral bookmark cache must be removed");

  const keptRoaming = JSON.parse(backing.get("mgy_roaming_drafts_v1"));
  assert.equal(keptRoaming.globalRev, 12);
  assert.ok(keptRoaming.drafts["conv:dirty-1"], "dirty roaming draft must be preserved");
  assert.ok(keptRoaming.drafts["session:draft-3"], "unsynced roaming draft must be preserved");
  assert.equal(keptRoaming.drafts["conv:clean-2"], undefined, "clean synced roaming draft should be pruned");

  const keptSession = JSON.parse(backing.get("agy_session_drafts"));
  assert.equal(keptSession["dirty-1"], "unsent work", "session draft matching dirty roaming entry must be preserved");
  assert.equal(keptSession["unsynced-local"], "local only note", "unsynced local session draft must be preserved");
  assert.equal(keptSession["clean-2"], undefined, "clean synced session draft should be pruned");
});

test("#11.2 & #11.14 sw.js preserves mgy-media-cache-v1 on activate, copies unchanged ?v=N entries on install, and caches singleton IDB handle", async () => {
  const swSource = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");
  const listeners = new Map();
  const idbData = new Map();
  let idbOpenCalls = 0;

  const fakeIDB = {
    open() {
      idbOpenCalls++;
      const req = { result: null };
      queueMicrotask(() => {
        req.result = {
          objectStoreNames: { contains: () => true },
          transaction() {
            const tx = {
              objectStore() {
                return {
                  get(key) {
                    const r = {};
                    queueMicrotask(() => { r.result = idbData.get(key); r.onsuccess?.(); });
                    return r;
                  },
                  put(val, key) {
                    idbData.set(key, val);
                    queueMicrotask(() => tx.oncomplete?.());
                  },
                  delete(key) {
                    idbData.delete(key);
                    queueMicrotask(() => tx.oncomplete?.());
                  },
                };
              },
            };
            return tx;
          },
        };
        req.onsuccess?.();
      });
      return req;
    },
  };

  const bootAsset = (swSource.match(/\/js\/boot\.js\?v=\d+/) || [])[0] || "/js/boot.js?v=6";
  const navAsset = (swSource.match(/\/js\/nav\.js\?v=\d+/) || [])[0] || "/js/nav.js?v=79";
  const cacheStore = new Map([
    ["antigravity-mobile-v166", new Map([
      [bootAsset, new Response("cached-boot", { status: 200 })],
      [navAsset, new Response("cached-nav", { status: 200 })],
    ])],
    ["mgy-media-cache-v1", new Map([
      ["/api/v1/files/raw?uri=video.mp4", new Response("video-bytes", { status: 200 })],
    ])],
  ]);
  const deletedCaches = [];
  const fetchedUrls = [];

  const makeCacheApi = (name) => {
    if (!cacheStore.has(name)) cacheStore.set(name, new Map());
    const map = cacheStore.get(name);
    return {
      async match(req) {
        const key = typeof req === "string" ? req : req.url.replace(/^https:\/\/relay\.example\.com/, "");
        return map.get(key) || null;
      },
      async put(req, resp) {
        const key = typeof req === "string" ? req : req.url.replace(/^https:\/\/relay\.example\.com/, "");
        map.set(key, resp);
      },
      async add(req) {
        const key = typeof req === "string" ? req : req.url.replace(/^https:\/\/relay\.example\.com/, "");
        map.set(key, new Response("added", { status: 200 }));
      },
    };
  };

  const sandbox = {
    console,
    URL,
    Request,
    Response,
    Headers,
    TextEncoder,
    TextDecoder,
    Uint8Array,
    DataView,
    Promise,
    Set,
    Map,
    indexedDB: fakeIDB,
    crypto: webcrypto,
    location: { protocol: "https:", hostname: "relay.example.com", origin: "https://relay.example.com" },
    addEventListener: (type, fn) => listeners.set(type, fn),
    skipWaiting: () => {},
    clients: { claim: () => {} },
    caches: {
      async open(name) { return makeCacheApi(name); },
      async keys() { return Array.from(cacheStore.keys()); },
      async delete(name) { deletedCaches.push(name); return cacheStore.delete(name); },
    },
    fetch: async (req) => {
      const u = typeof req === "string" ? req : req.url;
      fetchedUrls.push(u);
      return new Response("network-ok", { status: 200 });
    },
  };
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(swSource, sandbox, { filename: "web/sw.js#phase1" });

  // Wait for initial loadSwCreds + dispatch a message write -> must reuse single IDB handle
  await new Promise((r) => setTimeout(r, 15));
  let msgDone = null;
  listeners.get("message")({
    data: { type: "MGY_E2EE_CREDS", creds: { deviceId: "d1", keyB64: "AAAA" }, forceE2EE: true },
    waitUntil: (p) => { msgDone = p; },
  });
  await msgDone;
  assert.equal(idbOpenCalls, 1, "openSwIDB must cache and reuse a single IDB handle across reads/writes");

  // Trigger install -> unchanged ?v=N entries in v166 must be copied, NOT re-fetched
  let installDone = null;
  listeners.get("install")({ waitUntil: (p) => { installDone = p; } });
  await installDone;

  const newCacheName = vm.runInContext("CACHE_NAME", sandbox);
  const newCacheMap = cacheStore.get(newCacheName);
  assert.ok(newCacheMap.has(bootAsset), `unchanged ${bootAsset} must be copied into new SW cache`);
  assert.ok(newCacheMap.has(navAsset), `unchanged ${navAsset} must be copied into new SW cache`);
  assert.equal(fetchedUrls.some((u) => u.includes(bootAsset)), false, "copied ?v=N asset must not be re-fetched over network");
  assert.equal(fetchedUrls.some((u) => u.includes(navAsset)), false, "copied ?v=N asset must not be re-fetched over network");

  // Trigger activate -> old antigravity-mobile-v166 deleted, mgy-media-cache-v1 PRESERVED!
  let activateDone = null;
  listeners.get("activate")({ waitUntil: (p) => { activateDone = p; } });
  await activateDone;

  assert.deepEqual(deletedCaches, ["antigravity-mobile-v166"], "activate must delete only obsolete antigravity-mobile-* caches");
  assert.ok(cacheStore.has("mgy-media-cache-v1"), "activate must NEVER delete user mgy-media-cache-v1");
});

test("#11.14 e2ee.js bypasses /mgy-i18n/ and /i18n/ static packs, uses zero-copy subarray(1), and drops post-close WS frames", async () => {
  const e2eeSource = readBundledAsset(path.join(__dirname, "js", "e2ee.js"));
  assert.match(e2eeSource, /pathname\.startsWith\("\/mgy-i18n\/"\)/);
  assert.match(e2eeSource, /pathname\.startsWith\("\/i18n\/"\)/);
  assert.match(e2eeSource, /const rawPayload = plain\.subarray\(1\);/);

  const rawKey = webcrypto.getRandomValues(new Uint8Array(32));
  const keyB64 = Buffer.from(rawKey).toString("base64");
  const aesKey = await webcrypto.subtle.importKey("raw", rawKey, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);

  let nativeFetchCalls = [];
  let lastRawWs = null;
  class MockNativeWS extends EventTarget {
    constructor(url) {
      super();
      this.url = url;
      this.readyState = 1;
      this.binaryType = "arraybuffer";
      this.sent = [];
      lastRawWs = this;
    }
    send(d) { this.sent.push(d); }
    close() { this.readyState = 3; }
  }
  MockNativeWS.CONNECTING = 0;
  MockNativeWS.OPEN = 1;
  MockNativeWS.CLOSING = 2;
  MockNativeWS.CLOSED = 3;

  const storage = new Map([
    ["agy_e2ee_device_id", "dev1"],
    ["agy_e2ee_key_b64", keyB64],
    ["agy_e2ee_bearer", "tok"],
  ]);
  const sandbox = {
    console,
    URL,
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
    atob: (s) => Buffer.from(s, "base64").toString("binary"),
    btoa: (s) => Buffer.from(s, "binary").toString("base64"),
    crypto: webcrypto,
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    navigator: { languages: ["en-US"], language: "en-US" },
    document: { cookie: "" },
    location: { protocol: "https:", hostname: "r-deadbeef.tw2.multigravity.app", host: "r-deadbeef.tw2.multigravity.app", origin: "https://r-deadbeef.tw2.multigravity.app", href: "https://r-deadbeef.tw2.multigravity.app/" },
    WebSocket: MockNativeWS,
    fetch: async (input) => {
      const u = typeof input === "string" ? input : input.url;
      nativeFetchCalls.push(u);
      return new Response('{"dict":{}}', { status: 200, headers: { "Content-Type": "application/json" } });
    },
  };
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(e2eeSource, sandbox, { filename: "web/js/e2ee.js#phase1" });

  // 1. Both /mgy-i18n/en.json (PWA) and /i18n/en.json (upstream Desktop) must bypass /api/v1/e2ee/rpc completely
  const pwaI18nResp = await sandbox.window.fetch("/mgy-i18n/en.json?v=22");
  assert.equal(pwaI18nResp.status, 200);
  const desktopI18nResp = await sandbox.window.fetch("/i18n/en.json?v=8");
  assert.equal(desktopI18nResp.status, 200);
  assert.equal(nativeFetchCalls.length, 2);
  assert.equal(nativeFetchCalls[0], "/mgy-i18n/en.json?v=22", "/mgy-i18n/ fetch must hit direct nativeFetch, never /api/v1/e2ee/rpc");
  assert.equal(nativeFetchCalls[1], "/i18n/en.json?v=8", "/i18n/ fetch must hit direct nativeFetch, never /api/v1/e2ee/rpc");

  // 2. E2EEWebSocket must drop queued/incoming encrypted frames after close()
  const ws = new sandbox.window.WebSocket("wss://r-deadbeef.tw2.multigravity.app/gateway/stream");
  let deliveredAfterClose = 0;
  ws.onmessage = () => { deliveredAfterClose++; };

  const encPayload = new TextEncoder().encode("post-close-frame");
  const plain = new Uint8Array(1 + encPayload.length);
  plain[0] = 1;
  plain.set(encPayload, 1);
  const nonce = webcrypto.getRandomValues(new Uint8Array(12));
  const aad = new TextEncoder().encode("mgy-e2ee-v1:dev1:ws-s2c");
  const ct = new Uint8Array(await webcrypto.subtle.encrypt({ name: "AES-GCM", iv: nonce, additionalData: aad }, aesKey, plain));
  const wire = new Uint8Array(12 + ct.length);
  wire.set(nonce, 0);
  wire.set(ct, 12);

  // Close socket before frame decrypts/dispatches
  ws.close(1000, "switching");
  lastRawWs.dispatchEvent(new MessageEvent("message", { data: wire.buffer }));
  await new Promise((r) => setTimeout(r, 25));
  assert.equal(deliveredAfterClose, 0, "E2EEWebSocket must never deliver frames after CLOSING/CLOSED");
});

test("#11.10 & #11.2 core.js and phase3.js revoke blob: URLs across exit paths and init.js defers SW & runs boot in parallel with i18n", () => {
  // 1. core.js pendingAttachments blob URL revocation
  const coreSrc = fs.readFileSync(path.join(__dirname, "js", "core.js"), "utf8");
  const revoked = [];
  const start1 = coreSrc.indexOf("function revokeMediaBlobUrl(");
  const end1 = coreSrc.indexOf("window.restoreComposerAttachmentsFromDraft = restoreComposerAttachmentsFromDraft;");
  const start2 = coreSrc.indexOf("function removePendingAttachment(");
  const end2 = coreSrc.indexOf("\nfunction handleFilesSelected(", start2 + 10);
  assert.ok(start1 > 0 && end1 > start1 && start2 > 0 && end2 > start2, "expected revokeMediaBlobUrl and pending media helpers in core.js");
  const slice = coreSrc.slice(start1, end1) + "\n" + coreSrc.slice(start2, end2);
  const ctx = {
    URL: { revokeObjectURL: (u) => revoked.push(u) },
    pendingImages: [],
    pendingAttachments: [
      { id: "v1", previewUrl: "blob:https://app/vid-1", uploaded: true, attachmentId: "att-v1", name: "a.mp4" },
      { id: "v2", previewUrl: "blob:https://app/vid-2", uploaded: true, attachmentId: "att-v2", name: "b.mp4" },
    ],
    cancelledTempUploadIds: new Set(),
    activeDraftScopeKey: "",
    activeCascadeId: "",
    getActiveDraftScopeKey: () => "",
    renderImagePreviews() {},
    syncCurrentComposerToDraft() {},
    updateChatControls() {},
    isCascadeRunning: () => false,
    document: { getElementById: () => null },
    window: {},
    console,
    Array,
    Map,
    Set,
    String,
    Number,
    Boolean,
  };
  vm.createContext(ctx);
  vm.runInContext(slice, ctx, { filename: "web/js/core.js#blob-revoke" });

  ctx.removePendingAttachment("v1");
  assert.deepEqual(revoked, ["blob:https://app/vid-1"], "removePendingAttachment must revoke video blob URL");

  // Restoring draft that retains v2 (by attachmentId) must NOT revoke v2; clearing must revoke v2
  ctx.restoreComposerAttachmentsFromDraft({
    attachments: [{ attachmentId: "att-v2", name: "b.mp4", kind: "video", mimeType: "video/mp4" }],
  });
  assert.deepEqual(revoked, ["blob:https://app/vid-1"], "surviving attachment blob URL must not be revoked on restore");
  ctx.clearPendingMedia();
  assert.deepEqual(revoked, ["blob:https://app/vid-1", "blob:https://app/vid-2"], "clearPendingMedia must revoke remaining video blob URLs");

  // 2. phase3.js narrationBlobUrl revocation on stop/error/ended
  const phase3Src = readBundledAsset(path.join(__dirname, "js", "phase3.js"));
  assert.match(phase3Src, /narrationBlobUrl:\s*""/);
  const stopMatch = phase3Src.match(/stopNarration\s*\(\)\s*\{[\s\S]*?\n    \},/);
  assert.ok(stopMatch, "expected stopNarration() in web/js/phase3.js");
  const narrRevoked = [];
  let paused = false;
  let removedSrc = false;
  const narrObj = vm.runInNewContext(`({ narrationAudio, narrationBlobUrl, ${stopMatch[0]} })`, {
    narrationAudio: { pause() { paused = true; }, removeAttribute(a) { if (a === "src") removedSrc = true; } },
    narrationBlobUrl: "blob:https://app/narr-1",
    URL: { revokeObjectURL: (u) => narrRevoked.push(u) },
    document: { getElementById: () => null },
  });
  narrObj.stopNarration();
  assert.equal(paused, true, "stopNarration must pause audio");
  assert.equal(removedSrc, true, "stopNarration must detach src attribute");
  assert.deepEqual(narrRevoked, ["blob:https://app/narr-1"], "stopNarration must revoke narrationBlobUrl");
  assert.equal(narrObj.narrationBlobUrl, "", "stopNarration must clear narrationBlobUrl");
  assert.match(phase3Src, /audio\.onerror\s*=\s*\(\)\s*=>\s*\{\s*this\.stopNarration\(\);/);

  // 3. init.js defers SW registration to window.load and calls initApp() in parallel with I18n.ready()
  const initSrc = readBundledAsset(path.join(__dirname, "js", "init.js"));
  assert.match(initSrc, /window\.addEventListener\("load",\s*registerSw,\s*\{\s*once:\s*true\s*\}\)/);
  const bootMatch = initSrc.match(/function bootApp\(\)\s*\{[\s\S]*?\n\}/);
  assert.ok(bootMatch, "expected bootApp() in web/js/init.js");
  assert.equal(bootMatch[0].includes("ready().then(initApp"), false, "bootApp must not serialize initApp() behind I18n.ready()");
  assert.match(bootMatch[0], /initApp\(\);/);
});

test("#11.1 Phase 2 delta=2: applyStreamDelta reconstructs message & step plannerResponse UTF-16 appends (BMP + emoji) and flags mismatch for delta=1 fallback", () => {
  const chatSrc = readBundledAsset(path.join(__dirname, "js", "chat.js"));
  const start = chatSrc.indexOf("const delta2FallbackCascades = new Set();");
  const end = chatSrc.indexOf("let streamWsSeq = 0;", start);
  assert.ok(start > 0 && end > start, "expected delta=2 helpers and applyStreamDelta in chat.js");
  const slice = chatSrc.slice(start, end);

  const ctx = {
    setStepsWindowState() {},
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Math,
  };
  vm.createContext(ctx);
  vm.runInNewContext(slice, ctx, { filename: "web/js/chat.js#delta2" });

  // 1. Step-level (Web messages=0 mode) UTF-16 append with surrogate-pair emoji (🚀 has UTF-16 length 2)
  const baseResp = "Hello 🚀 ".repeat(20); // length = 180 UTF-16 code units
  const baseThink = "Thinking 💡 ".repeat(15); // length = 180 UTF-16 code units
  const baseRawThink = "Raw 🧠 ".repeat(22);
  const ws = { __cascadeId: "cid-d2" };
  assert.equal(ctx.applyStreamDelta(ws, {
    type: "init",
    stepsOffset: 0,
    totalSteps: 2,
    steps: [
      { type: "CORTEX_STEP_TYPE_USER_INPUT", content: "hi" },
      { type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE", plannerResponse: { response: baseResp, thinking: baseThink, rawThinking: baseRawThink } },
    ],
  }), true);

  const stepDelta = {
    type: "update",
    delta: true,
    stepsFrom: 1,
    totalSteps: 2,
    steps: [
      {
        type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
        plannerResponse: {
          responseAppend: "more text 🎉",
          responseBaseLen: baseResp.length,
          thinkingAppend: " step2",
          thinkingBaseLen: baseThink.length,
          rawThinkingAppend: " raw2",
          rawThinkingBaseLen: baseRawThink.length,
        },
      },
    ],
  };
  assert.equal(ctx.applyStreamDelta(ws, stepDelta), true);
  assert.equal(stepDelta.steps[1].plannerResponse.response, baseResp + "more text 🎉");
  assert.equal(stepDelta.steps[1].plannerResponse.thinking, baseThink + " step2");
  assert.equal(stepDelta.steps[1].plannerResponse.rawThinking, baseRawThink + " raw2");
  assert.equal(stepDelta.steps[1].plannerResponse.responseAppend, undefined);

  // 2. Step-level mismatch returns false and sets ws.__delta2Mismatch = true
  const badStepDelta = {
    type: "update",
    delta: true,
    stepsFrom: 1,
    totalSteps: 2,
    steps: [
      {
        type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
        plannerResponse: { responseAppend: "oops", responseBaseLen: 9999 },
      },
    ],
  };
  assert.equal(ctx.applyStreamDelta(ws, badStepDelta), false);
  assert.equal(ws.__delta2Mismatch, true);

  // 3. Message-level delta=2 append + mismatch fallback + delta=1 full-text backward compatibility
  const wsMsg = { __cascadeId: "cid-msg" };
  const mBase = "Alpha 🌟 ".repeat(20);
  const tBase = "Thought 🔍 ".repeat(20);
  assert.equal(ctx.applyStreamDelta(wsMsg, {
    type: "init",
    messages: [{ id: "m1", role: "agent", text: mBase, thinking: tBase }],
  }), true);

  const msgDelta2 = {
    type: "update",
    delta: true,
    messageIds: ["m1"],
    messages: [{ id: "m1", role: "agent", textAppend: "Beta", textBaseLen: mBase.length, thinkingAppend: "!", thinkingBaseLen: tBase.length }],
  };
  assert.equal(ctx.applyStreamDelta(wsMsg, msgDelta2), true);
  assert.equal(msgDelta2.messages[0].text, mBase + "Beta");
  assert.equal(msgDelta2.messages[0].thinking, tBase + "!");

  // delta=1 full replacement continues to work seamlessly
  const msgDelta1 = {
    type: "update",
    delta: true,
    messageIds: ["m1"],
    messages: [{ id: "m1", role: "agent", text: "Replaced full text", thinking: "" }],
  };
  assert.equal(ctx.applyStreamDelta(wsMsg, msgDelta1), true);
  assert.equal(msgDelta1.messages[0].text, "Replaced full text");

  // Message-level baseLen mismatch returns false + sets __delta2Mismatch
  const badMsgDelta = {
    type: "update",
    delta: true,
    messageIds: ["m1"],
    messages: [{ id: "m1", role: "agent", textAppend: "drift", textBaseLen: 12345 }],
  };
  assert.equal(ctx.applyStreamDelta(wsMsg, badMsgDelta), false);
  assert.equal(wsMsg.__delta2Mismatch, true);

  // Verify connectStreamWs opts in to delta=2 and falls back to delta=1 after mismatch
  assert.match(chatSrc, /const deltaVer = delta2FallbackCascades\.has\(cascadeId\) \? "1" : "2";/);
});

test("#11.2, #11.7, #11.9 & #11.11 Phase 2: lazy script loader, sw.js parity, MAX_SESSION_STEPS_CACHE=10, bootstrap consumer/404 fallback, incremental prefetch, and loadConversations singleflight/reqSeq", async () => {
  const coreSrc = fs.readFileSync(path.join(__dirname, "js", "core.js"), "utf8");
  const swSrc = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");
  const indexHtml = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");

  // 1. RAM sessionStepsCache capped to 10
  assert.match(coreSrc, /const MAX_SESSION_STEPS_CACHE = 10;/);

  // 2. loadLazyScript CSP safety, singleflight dedup, error retry, and exact sw.js parity
  const lazyStart = coreSrc.indexOf("const LAZY_SCRIPT_URLS = {");
  const lazyEnd = coreSrc.indexOf("window.ensureLazyFeature = ensureLazyFeature;", lazyStart);
  assert.ok(lazyStart > 0 && lazyEnd > lazyStart, "expected LAZY_SCRIPT_URLS and loadLazyScript in core.js");
  const lazySlice = coreSrc.slice(lazyStart, lazyEnd + 46);

  const appended = [];
  const headNodes = [];
  let failOnce = true;
  const lazyCtx = {
    window: {},
    document: {
      head: {
        appendChild(s) {
          appended.push(s);
          headNodes.push(s);
          s.parentNode = lazyCtx.document.head;
          queueMicrotask(() => {
            if (s.src.includes("fail.js") || (s.src.includes("flaky.js") && failOnce)) {
              if (s.src.includes("flaky.js")) failOnce = false;
              s.onerror?.();
            } else {
              s.onload?.();
            }
          });
        },
        removeChild(s) {
          const idx = headNodes.indexOf(s);
          if (idx >= 0) headNodes.splice(idx, 1);
          s.parentNode = null;
        },
      },
      createElement: () => {
        const node = {
          src: "",
          async: false,
          dataset: {},
          onload: null,
          onerror: null,
          parentNode: null,
          remove() {
            const idx = headNodes.indexOf(node);
            if (idx >= 0) headNodes.splice(idx, 1);
            node.parentNode = null;
          },
        };
        return node;
      },
      querySelector(sel) {
        const m = String(sel || "").match(/^script\[src\^="([^"]+)"\]$/);
        if (!m) return null;
        const prefix = m[1];
        return headNodes.find((n) => String(n.src || "").startsWith(prefix)) || null;
      },
    },
    Map,
    Set,
    Promise,
    String,
  };
  vm.createContext(lazyCtx);
  vm.runInNewContext(lazySlice, lazyCtx, { filename: "web/js/core.js#lazy" });

  // Must reject external/protocol-relative URLs (strict script-src 'self' CSP)
  assert.equal(await lazyCtx.loadLazyScript("https://evil.example/x.js"), false);
  assert.equal(await lazyCtx.loadLazyScript("//evil.example/x.js"), false);
  assert.equal(appended.length, 0);

  // Singleflight dedup on concurrent loads + cached resolve on repeat load
  const [r1, r2] = await Promise.all([
    lazyCtx.loadLazyScript("/js/git.js?v=17"),
    lazyCtx.loadLazyScript("/js/git.js?v=17"),
  ]);
  assert.equal(r1, true);
  assert.equal(r2, true);
  assert.equal(appended.length, 1, "concurrent loadLazyScript must coalesce to 1 <script> tag");
  assert.equal(await lazyCtx.loadLazyScript("/js/git.js?v=17"), true);
  assert.equal(appended.length, 1, "loaded script must resolve from memory cache");

  // Failed script clears in-flight map AND removes zombie <script> from document.head so retry actually reloads
  assert.equal(await lazyCtx.loadLazyScript("/js/fail.js"), false);
  assert.equal(headNodes.some((n) => n.src === "/js/fail.js"), false, "failed <script> must be removed from document.head");
  assert.equal(await lazyCtx.loadLazyScript("/js/fail.js"), false);
  assert.equal(appended.length, 3, "failed loadLazyScript must allow subsequent retry");

  // Transient failure recovers cleanly on next call instead of falsely resolving true against zombie DOM node
  assert.equal(await lazyCtx.loadLazyScript("/js/flaky.js?v=1"), false);
  assert.equal(headNodes.some((n) => n.src.startsWith("/js/flaky.js")), false);
  assert.equal(await lazyCtx.loadLazyScript("/js/flaky.js?v=1"), true);
  assert.equal(headNodes.some((n) => n.src === "/js/flaky.js?v=1" && n.dataset.mgyLazyState === "loaded"), true);

  // Every lazy script URL must exist with exact ?v=N in sw.js ASSETS and NOT in cold-start index.html
  const lazyUrls = Object.values(lazyCtx.window.LAZY_SCRIPT_URLS);
  assert.ok(lazyUrls.length >= 9, "expected >= 9 lazy-loaded secondary scripts");
  for (const url of lazyUrls) {
    assert.ok(swSrc.includes(`"${url}"`), `sw.js ASSETS missing lazy script version: ${url}`);
    assert.equal(indexHtml.includes(`src="${url}"`), false, `lazy script must not block cold-start index.html: ${url}`);
  }

  // 3. fetchGatewayBootstrap singleflight + 404 fallback
  const bootStart = coreSrc.indexOf("let _gatewayBootstrapPromise = null;");
  const bootEnd = coreSrc.indexOf("async function refreshGatewayCompat(", bootStart);
  assert.ok(bootStart > 0 && bootEnd > bootStart, "expected fetchGatewayBootstrap in core.js");
  let bootFetchCount = 0;
  let bootStatus = 200;
  const bootCtx = {
    window: {},
    Date,
    Promise,
    fetch: async () => {
      bootFetchCount++;
      if (bootStatus !== 200) return { ok: false, status: bootStatus };
      return { ok: true, status: 200, json: async () => ({ ok: true, status: { connected: true }, models: { models: [] }, fileLimits: { maxPreviewMB: 20 } }) };
    },
  };
  vm.createContext(bootCtx);
  vm.runInNewContext(coreSrc.slice(bootStart, bootEnd), bootCtx, { filename: "web/js/core.js#bootstrap" });

  const [b1, b2] = await Promise.all([bootCtx.fetchGatewayBootstrap(false), bootCtx.fetchGatewayBootstrap(false)]);
  assert.equal(bootFetchCount, 1, "concurrent fetchGatewayBootstrap calls must singleflight to 1 HTTP GET");
  assert.equal(b1?.ok, true);
  assert.equal(b2?.fileLimits?.maxPreviewMB, 20);

  bootStatus = 404;
  const b404 = await bootCtx.fetchGatewayBootstrap(true);
  assert.equal(b404, null, "404 /gateway/bootstrap must return null so callers gracefully fall back");

  // 4. nav.js loadConversations singleflight + reqSeq guard + incremental offset prefetch + saveData skip
  const navSrc = readBundledAsset(path.join(__dirname, "js", "nav.js"));
  assert.match(navSrc, /function buildIncrementalStepsPrefetchUrl\(cid, existing\)/);
  assert.match(navSrc, /url \+= `&offset=\$\{encodeURIComponent\(String\(nextOffset\)\)\}`;/);
  assert.match(navSrc, /if \(isSaveDataEnabled\(\)\) return;/);
  assert.match(navSrc, /const wsAlreadyOpen = Boolean\(listEventsWs && listEventsWs\.readyState === WebSocket\.OPEN\) \|\| followingHealthy;/);

  const lcStart = navSrc.indexOf("let loadConversationsInFlight = null;");
  const lcEnd = navSrc.indexOf("\nfunction ", lcStart);
  assert.ok(lcStart > 0 && lcEnd > lcStart, "expected loadConversations in nav.js");
  let rpcCount = 0;
  let resolveRpc = null;
  let renderedSummaries = null;
  const lcCtx = {
    window: { addEventListener() {} },
    document: { getElementById: () => ({ querySelector: () => null, innerHTML: "" }) },
    currentTrajectories: {},
    conversationsListEtag: "",
    listSyncState: "live",
    showArchivedOnly: false,
    serverArchivedCount: null,
    archivedPageState: { hasMore: false, completedQuery: "" },
    setListSyncPillState() {},
    refreshGatewayCompat() {},
    renderConversationList(s) { renderedSummaries = s; },
    escapeHtml: (s) => String(s || ""),
    rpc: () => {
      rpcCount++;
      return new Promise((res) => { resolveRpc = res; });
    },
    Object,
    Boolean,
    Promise,
    console,
  };
  vm.createContext(lcCtx);
  vm.runInNewContext(navSrc.slice(lcStart, lcEnd), lcCtx, { filename: "web/js/nav.js#loadConversations" });

  const pA = lcCtx.loadConversations(true);
  const pB = lcCtx.loadConversations(true);
  assert.equal(rpcCount, 1, "concurrent loadConversations must coalesce into 1 in-flight RPC");
  resolveRpc({ trajectorySummaries: { c1: { summary: "ok" } } });
  await Promise.all([pA, pB]);
  assert.deepEqual(renderedSummaries, { c1: { summary: "ok" } });
});

test("Web PWA Issue #127 regressions: action probe, search-clear patch guard, archived route, revert slash guard, retryable lazy stubs, and settings summary sync", () => {
  const actionsSrc = readBundledAsset(path.join(__dirname, "js", "actions.js"));
  const gitSrc = fs.readFileSync(path.join(__dirname, "js", "git.js"), "utf8");
  const changesSrc = fs.readFileSync(path.join(__dirname, "js", "changes.js"), "utf8");
  const navSrc = readBundledAsset(path.join(__dirname, "js", "nav.js"));
  const initSrc = readBundledAsset(path.join(__dirname, "js", "init.js"));
  const revertSrc = fs.readFileSync(path.join(__dirname, "js", "shared", "revert_sheet.js"), "utf8");
  const indexHtml = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");

  // 1. Changes/Commit probe lives in eager actions.js (no deadlock) and is not redeclared in lazy git.js
  assert.match(actionsSrc, /async function refreshActionAvailability\(\)/);
  assert.match(actionsSrc, /async function fetchCascadeChangesSummary\(id\)/);
  assert.doesNotMatch(gitSrc, /async function refreshActionAvailability\(/);
  assert.doesNotMatch(gitSrc, /let actionProbeSeq\b/);
  assert.match(changesSrc, /window\.ensureLazyFeature\("phase4"\)/);
  assert.match(gitSrc, /window\.ensureLazyFeature\("phase4"\)/);

  // 2. Empty/loading/error conversation list branches clear layout patch cache and in-place patch guards DOM integrity
  assert.match(navSrc, /function resetConversationListPatchState\(listEl\)/);
  const resetCalls = navSrc.match(/resetConversationListPatchState\(listEl\);/g) || [];
  assert.ok(resetCalls.length >= 4, `expected >= 4 resetConversationListPatchState calls in nav.js, got ${resetCalls.length}`);
  assert.match(navSrc, /const hasNonListState = Boolean\(listEl\.querySelector\("\.no-match-state, \.loading-state, \.err-diag-state"\)\);/);
  assert.match(navSrc, /const domMatchesFolderLayout =/);
  assert.match(navSrc, /const domMatchesFlatLayout =/);

  // 3. Archived modal opens conversations via #c= route (never invalid #chat/ prefix)
  assert.doesNotMatch(navSrc, /navigateTo\(`#chat\//);
  assert.match(navSrc, /navigateTo\(`#c=\$\{encodeURIComponent\(cid\)\}`\)/);

  // 4. In-sheet edit-and-resend never leaks draft slash commands
  assert.match(actionsSrc, /!preserveDraft && typeof getSelectedSlashCommands === "function"/);
  assert.match(revertSrc, /overrideSlashes:\s*\[\]/);

  // 5. Lazy feature click bootstrappers stay retryable on network error (no { once: true } dead-ends)
  assert.match(initSrc, /const bindLazyFeatureClick =/);
  assert.doesNotMatch(initSrc, /ensureLazyFeature\?\.\("(?:scan|workflows|changes|git|hub_devices|cockpit)"\)[\s\S]{0,220}\{\s*once:\s*true\s*\}/);

  // 6. Settings sheet syncs 3-menu summaries via openSettingsSheet(), removes Gemini API key & workbench mode & single-line task collapse
  assert.doesNotMatch(initSrc, /btn-open-settings/);
  assert.match(actionsSrc, /function openSettingsSheet\(\)[\s\S]{0,500}window\.syncSettingsSummaries\?\.\(\);/);
  assert.doesNotMatch(indexHtml, /settings-gemini-key-section/);
  assert.doesNotMatch(indexHtml, /settings-sub-workbench/);
  assert.doesNotMatch(indexHtml, /settings-display-running-tasks/);
  assert.match(indexHtml, /id="settings-sub-home-list"/);
  assert.match(indexHtml, /id="settings-sub-chat-interface"/);
  assert.match(indexHtml, /id="settings-sub-input-interaction"/);
});

test("Issue #128: browser subagent screenshot uses /api/v1/files/raw instead of dead /gateway/artifact-raw", () => {
  const phase3Src = readBundledAsset(path.join(__dirname, "js", "phase3.js"));
  const swSrc = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");
  assert.equal(phase3Src.includes("/gateway/artifact-raw"), false, "phase3.js must not reference non-existent /gateway/artifact-raw");
  assert.equal(swSrc.includes("/gateway/artifact-raw"), false, "sw.js must not list non-existent /gateway/artifact-raw");
  assert.match(phase3Src, /resolveMediaRawUrl\(bData\.screenshotUri,\s*cid\)/);
  assert.match(phase3Src, /\/api\/v1\/files\/raw\?uri=\$\{encodeURIComponent\(bData\.screenshotUri\)\}&cascade_id=\$\{encodeURIComponent\(cid\)\}/);
});

test("Quota status bar sits above sticky chrome with pace long-press menu, and bottom search bar leading button hosts quick display toggles + archived", () => {
  const indexHtml = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const cockpitSrc = readBundledAsset(path.join(__dirname, "js", "cockpit.js"));
  const initSrc = readBundledAsset(path.join(__dirname, "js", "init.js"));
  const navSrc = readBundledAsset(path.join(__dirname, "js", "nav.js"));

  const quotaIdx = indexHtml.indexOf('id="quota-status-bar"');
  const stickyIdx = indexHtml.indexOf('id="conversations-sticky-header"');
  assert.ok(quotaIdx > 0 && stickyIdx > quotaIdx, "quota-status-bar must precede conversations-sticky-header in web/index.html");

  const searchBarIdx = indexHtml.indexOf('class="ios-search-bar"');
  const quickMenuBtnIdx = indexHtml.indexOf('id="btn-home-quick-menu"', searchBarIdx);
  const searchCapsuleIdx = indexHtml.indexOf('class="search-capsule"', searchBarIdx);
  assert.ok(searchBarIdx > 0 && quickMenuBtnIdx > searchBarIdx && searchCapsuleIdx > quickMenuBtnIdx, "btn-home-quick-menu must sit on the left of search-capsule inside ios-search-bar");

  const homeSubIdx = indexHtml.indexOf('id="settings-sub-home-list"');
  const titleQuotaIdx = indexHtml.indexOf('data-i18n="标题与配额"', homeSubIdx);
  const listDisplayIdx = indexHtml.indexOf('data-i18n="列表展示"', homeSubIdx);
  const quickMenuHintIdx = indexHtml.indexOf('data-i18n="在首页点击搜索框左侧按钮，也可快速开关「列表分组」「状态筛选」「分支标签」或查看「已归档」。"', listDisplayIdx);
  assert.ok(homeSubIdx > 0 && titleQuotaIdx > homeSubIdx && listDisplayIdx > titleQuotaIdx, "标题与配额 must precede 列表展示 inside settings-sub-home-list");
  assert.ok(quickMenuHintIdx > listDisplayIdx, "bottom search bar quick menu hint must appear beneath 列表展示 inside settings-sub-home-list");
  assert.match(indexHtml, /data-i18n="首页界面"/);

  assert.match(initSrc, /window\.WorkbenchPrefs\.setFilterOverflow\s*=/);
  assert.match(initSrc, /window\.WorkbenchPrefs\.setBranchBadge\s*=/);
  assert.match(initSrc, /window\.CompactModePrefs\.setWeeklyPaceCursor\s*=/);
  assert.match(navSrc, /window\.WorkbenchPrefs\?\.branchBadge\?\.\(\)/);
  assert.match(cockpitSrc, /function openQuotaQuickSettingsMenu\(/);
  assert.match(cockpitSrc, /statusBar\.addEventListener\("contextmenu"/);
  assert.match(cockpitSrc, /statusBar\.addEventListener\("touchstart"/);
  assert.match(cockpitSrc, /tr\("配额条匀速刻度针"\)/);
  assert.match(cockpitSrc, /window\.CompactModePrefs\?\.setWeeklyPaceCursor/);
  assert.match(initSrc, /function openHomeQuickViewMenu\(/);
  assert.match(initSrc, /document\.getElementById\("btn-home-quick-menu"\)/);
  assert.match(initSrc, /window\.WorkbenchPrefs\?\.setFilterOverflow\?\./);
  assert.match(initSrc, /window\.WorkbenchPrefs\?\.setBranchBadge\?\./);
  assert.match(initSrc, /window\.setGroupByWorkspace\?\./);
  assert.match(initSrc, /tr\("列表分组"\)[\s\S]*tr\("状态筛选"\)[\s\S]*tr\("分支标签"\)[\s\S]*tr\("已归档"\)/);
  assert.match(initSrc, /openArchivedConversationsModal\(\)/);
});

test("Translation storm prevention: Web negative backoff/in-flight coalescing, Swarm 12-item chunks, and Desktop zero-token local templates", () => {
  const initSrc = readBundledAsset(path.join(__dirname, "js", "init.js"));
  const swarmSrc = fs.readFileSync(path.join(__dirname, "js", "swarm.js"), "utf8");
  const desktopAiSrc = readBundledAsset(path.join(repoRoot, "internal/proxy/desktop_ai_assist.js"));

  // 1. Web init.js: 5-min negative backoff, in-flight promise coalescing, 2800ms tail debounce
  assert.match(initSrc, /const STEP_DETAIL_CACHE_MAX = 1200;/);
  assert.match(initSrc, /const STEP_DETAIL_FAIL_BACKOFF_MS = 5 \* 60 \* 1000;/);
  assert.match(initSrc, /const stepDetailFailedUntil = new Map\(\);/);
  assert.match(initSrc, /const stepDetailInFlightPromises = new Map\(\);/);
  assert.match(initSrc, /stepDetailFailedUntil\.clear\(\);/);
  assert.match(initSrc, /stepDetailInFlightPromises\.clear\(\);/);
  assert.match(initSrc, /runBatch\(splitParagraphsWeb\(liveRaw\), false, false\);\s*\}, 2800\)\);/);

  // 2. Web swarm.js: negative backoff + 12-item chunks
  assert.match(swarmSrc, /const swarmBoardFailedUntil = new Map\(\);/);
  assert.match(swarmSrc, /const SWARM_TR_FAIL_BACKOFF_MS = 5 \* 60 \* 1000;/);
  assert.match(swarmSrc, /for \(let start = 0; start < items\.length; start \+= 12\)/);

  // 3. Desktop AI Assist: zero-token duration/count/status templates + true 2800ms tail debounce + 45s title kick throttle
  assert.match(desktopAiSrc, /const MAX_CACHE_ENTRIES = 3000;/);
  assert.match(desktopAiSrc, /const FAIL_BACKOFF_MS = 10 \* 60 \* 1000;/);
  assert.match(desktopAiSrc, /if \(!force && now - lastTitleKickAt < 45000\) return;/);
  assert.match(desktopAiSrc, /st\.lastTailText !== tailText \|\| !st\.tailTimer/);

  // Execute extracted local tool-label translator helper directly in a VM sandbox to verify 0-token outputs
  const helperStart = desktopAiSrc.indexOf("const LOCAL_FILE_VERB_RE =");
  const helperEnd = desktopAiSrc.indexOf("function isElementNearViewport(");
  assert.ok(helperStart > 0 && helperEnd > helperStart, "must locate tryLocalToolLabelTranslate helper block");
  const sandbox = {};
  vm.runInNewContext(`${desktopAiSrc.slice(helperStart, helperEnd)}\nthis.tryLocalToolLabelTranslate = tryLocalToolLabelTranslate;`, sandbox);
  assert.equal(sandbox.tryLocalToolLabelTranslate("Worked for 12s", "zh-Hans"), "已工作 12s");
  assert.equal(sandbox.tryLocalToolLabelTranslate("Thought for 5s", "zh-Hans"), "已思考 5s");
  assert.equal(sandbox.tryLocalToolLabelTranslate("Analyzed 4 files", "zh-Hans"), "已分析 4 个文件");
  assert.equal(sandbox.tryLocalToolLabelTranslate("Ran 3 commands", "zh-Hans"), "已运行 3 条命令");
  assert.equal(sandbox.tryLocalToolLabelTranslate("Working...", "zh-Hans"), "工作中…");
  assert.equal(sandbox.tryLocalToolLabelTranslate("Generating…", "ja"), "生成中…");
  assert.equal(sandbox.tryLocalToolLabelTranslate("Reading proxy.go", "zh-Hans"), "正在读取 proxy.go");
});

test("Desktop-synced message delivery strategy: hides merge-queue toggle when immediate and bypasses local queue with NEXT_INVOCATION", () => {
  const indexHtml = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const initSrc = readBundledAsset(path.join(__dirname, "js", "init.js"));
  const chatSrc = readBundledAsset(path.join(__dirname, "js", "chat.js"));
  const actionsSrc = readBundledAsset(path.join(__dirname, "js", "actions.js"));

  // 1. Settings subpage exposes primary Desktop-synced toggle above conditional merge-queue row
  const strategyIdx = indexHtml.indexOf('id="settings-delivery-strategy-row"');
  const mergeRowIdx = indexHtml.indexOf('id="settings-managed-queue-row"');
  assert.ok(strategyIdx > 0 && mergeRowIdx > strategyIdx, "delivery strategy row must precede managed queue row");
  assert.match(indexHtml, /data-delivery-strategy="immediate"/);
  assert.match(indexHtml, /data-delivery-strategy="queue"/);

  // 2. init.js syncs deliveryStrategy from /gateway/queue-mode, toggles hidden on managed-queue row, and PUTs changes
  assert.match(initSrc, /getMessageDeliveryStrategy\(\)/);
  assert.match(initSrc, /managedQueueRow\.classList\.toggle\("hidden",\s*isImmediateStrategy\)/);
  assert.match(initSrc, /JSON\.stringify\(\{\s*deliveryStrategy:\s*next\s*\}\)/);

  // 3. chat.js propagates stream & REST deliveryStrategy updates into LocalQueueManager
  assert.match(chatSrc, /isImmediateDeliveryStrategy\(\)/);
  assert.match(chatSrc, /LocalQueueManager\.setDeliveryStrategy\(data\.deliveryStrategy\)/);
  assert.match(chatSrc, /LocalQueueManager\.setDeliveryStrategy\(info\.deliveryStrategy\)/);

  // 4. actions.js skips local queue in immediate mode and sends explicit deliveryStrategy: 1 (NEXT_INVOCATION) when busy
  assert.match(actionsSrc, /const shouldQueue = deliveryOverride === "immediate"\s*\?\s*false\s*:/);
  assert.match(actionsSrc, /if \(deliveryOverride === "immediate" \|\| \(isImmediateStrategy && isBusyOrQueued\)\) \{\s*payload\.deliveryStrategy = 1;/);
});

test("Cloud conversations availability refresh: TTL retry, disconnected no-lockout, openNewSheet force refresh, and account switch refresh", async () => {
  const coreSrc = fs.readFileSync(path.join(__dirname, "js", "core.js"), "utf8");
  const actionsSrc = readBundledAsset(path.join(__dirname, "js", "actions.js"));
  const cockpitSrc = readBundledAsset(path.join(__dirname, "js", "cockpit.js"));

  // 1. Static guards: openNewSheet refreshes compat in parallel & re-renders on flip; account switch refreshes compat
  assert.match(actionsSrc, /refreshGatewayCompat\(true\)/);
  assert.match(cockpitSrc, /refreshGatewayCompat\(true\)/);

  // 2. Execute refreshGatewayCompat directly in VM sandbox to verify TTL, disconnected retry, and force refresh
  const compatStart = coreSrc.indexOf("let gatewayCompat =");
  const compatEnd = coreSrc.indexOf("// 网关 JSON 接口（POST）", compatStart);
  assert.ok(compatStart > 0 && compatEnd > compatStart, "expected gatewayCompat block in core.js");

  let fakeNow = 100000;
  let statusCalls = 0;
  const responses = [
    // Call 1: disconnected startup status -> must NOT lock out retries for 30s
    { ok: true, json: async () => ({ status: "disconnected", cloud_conversations: false }) },
    // Call 2: connected, cloud still probing (false) -> enters 30s TTL
    { ok: true, json: async () => ({ status: "connected", cloud_conversations: false }) },
    // Call 3: force=true (e.g. openNewSheet) -> bypasses 30s TTL and picks up cloud_conversations=true
    { ok: true, json: async () => ({ status: "connected", cloud_conversations: true, cloud_backend: "BACKEND_TYPE_REMOTE_AICODE" }) },
    // Call 4: after 31s TTL expires -> non-forced refresh fetches again
    { ok: true, json: async () => ({ status: "connected", cloud_conversations: false }) },
  ];

  const sandbox = {
    window: {},
    document: {
      documentElement: { setAttribute() {} },
      getElementById: () => null,
    },
    Date: { now: () => fakeNow },
    Promise,
    Boolean,
    Array,
    String,
    fetch: async (url) => {
      if (url === "/gateway/bootstrap") return { ok: false, status: 404 };
      statusCalls++;
      return responses.shift() || { ok: false, status: 503 };
    },
  };
  vm.createContext(sandbox);
  vm.runInNewContext(coreSrc.slice(compatStart, compatEnd), sandbox, { filename: "web/js/core.js#compat" });

  // Call 1: disconnected -> should NOT throttle the next call
  await sandbox.refreshGatewayCompat(false);
  assert.equal(statusCalls, 1);
  assert.equal(sandbox.isCloudConversationsAvailable(), false);

  // Call 2: immediately retries because previous status was disconnected
  await sandbox.refreshGatewayCompat(false);
  assert.equal(statusCalls, 2);
  assert.equal(sandbox.isCloudConversationsAvailable(), false);

  // Within 30s TTL, non-forced call is skipped
  fakeNow += 5000;
  await sandbox.refreshGatewayCompat(false);
  assert.equal(statusCalls, 2, "connected status should be throttled within 30s TTL");

  // Force refresh (e.g. openNewSheet) bypasses TTL and picks up cloud_conversations=true
  await sandbox.refreshGatewayCompat(true);
  assert.equal(statusCalls, 3);
  assert.equal(sandbox.isCloudConversationsAvailable(), true);

  // After 31s TTL expires, non-forced refresh works again (previously broken forever)
  fakeNow += 31000;
  await sandbox.refreshGatewayCompat(false);
  assert.equal(statusCalls, 4);
  assert.equal(sandbox.isCloudConversationsAvailable(), false);
});

test("VOC-20261213-06: /btw lightweight model candidates & model override without mutating activeModel", async () => {
  const fetchCalls = [];
  const sandbox = {
    console,
    Date,
    Math,
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    JSON,
    Promise,
    Error,
    RegExp,
    URL,
    encodeURIComponent,
    setTimeout: () => 1,
    clearTimeout: () => {},
    localStorage: createMemStorage(),
    activeCascadeId: "parent-heavy-1",
    activeModel: "gemini-pro-orchestrator-neon",
    t: (s) => s,
    showToast: () => {},
    loadConversations: () => {},
    navigateTo: () => {},
    document: {
      readyState: "complete",
      documentElement: { setAttribute() {}, removeAttribute() {}, classList: { add() {}, remove() {}, toggle() {} } },
      body: { appendChild() {}, classList: { add() {}, remove() {}, toggle() {} } },
      addEventListener: () => {},
      getElementById: () => null,
      querySelector: () => null,
      querySelectorAll: () => [],
      createElement: () => ({ style: {}, classList: { add() {}, remove() {} }, setAttribute() {}, querySelector: () => null, querySelectorAll: () => [] }),
    },
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    addEventListener: () => {},
    removeEventListener: () => {},
    location: { origin: "http://127.0.0.1:58900", host: "127.0.0.1:58900", protocol: "http:" },
    fetch: async (url, init) => {
      fetchCalls.push({ url, body: init?.body ? JSON.parse(init.body) : null });
      return { ok: true, status: 200, json: async () => ({ ok: true, cascadeId: "side-light-1" }) };
    },
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(modelsSource, sandbox, { filename: "web/js/models.js" });
  vm.runInContext(v233Source, sandbox, { filename: "web/js/v233.js" });

  // Seed live catalog with Orchestrator + flagship + lightweight tiers
  vm.runInContext(`
    modelCatalog.models = [
      { id: "gemini-pro-orchestrator-neon", name: "Orchestrator (Neon)", provider: "orchestrator" },
      { id: "gemini-4-hydrogen-high", name: "Gemini 4 Hydrogen (High)", provider: "gemini" },
      { id: "gemini-4-neon-high", name: "Gemini 4 Neon (High)", provider: "gemini" },
      { id: "gemini-4-neon-low", name: "Gemini 4 Neon (Low)", provider: "gemini" },
      { id: "gemini-4-carbon-medium", name: "Gemini 4 Carbon (Medium)", provider: "gemini" },
      { id: "gemini-4-carbon-low", name: "Gemini 4 Carbon (Low)", provider: "gemini" },
      { id: "claude-opus-5-5-high", name: "Claude Opus 5.5 (High)", provider: "claude" },
      { id: "claude-sonnet-5-5-low", name: "Claude Sonnet 5.5 (Low)", provider: "claude" }
    ];
  `, sandbox);

  const quick = Array.from(sandbox.btwQuickLightModelOptions("gemini-pro-orchestrator-neon", 3), (m) => m.id);
  assert.deepEqual(quick, ["gemini-4-carbon-low", "gemini-4-neon-low", "claude-sonnet-5-5-low"]);

  const ok = await sandbox.window.V233.startBtwAndOpen({
    parentCascadeId: "parent-heavy-1",
    question: "快速确认个问题",
    model: "gemini-4-carbon-low",
  });
  assert.equal(ok, true);
  assert.equal(fetchCalls.length, 1);
  assert.equal(fetchCalls[0].url, "/gateway/btw/start");
  assert.equal(fetchCalls[0].body.model, "gemini-4-carbon-low");
  assert.equal(sandbox.activeModel, "gemini-pro-orchestrator-neon", "main conversation activeModel must remain untouched");
});

test("phase3.js bindSidecarLinks narrows Swarm match to exact sidecarId and injects trusted mgy_cascade/mgy_theme", () => {
  const phase3Src = readBundledAsset(path.join(__dirname, "js", "phase3.js"));
  const clickListeners = [];
  const swarmCalls = [];
  const openedSheets = [];
  let themeAttr = "dark";

  const ctx = {
    window: {
      addEventListener: () => {},
      matchMedia: () => ({ matches: false }),
    },
    document: {
      readyState: "loading",
      documentElement: {
        getAttribute: (name) => (name === "data-theme" ? themeAttr : null),
      },
      addEventListener: (ev, fn) => {
        if (ev === "click") clickListeners.push(fn);
      },
      getElementById: () => null,
      querySelectorAll: () => [],
    },
    location: { origin: "https://app.example.com", host: "app.example.com", protocol: "https:" },
    navigator: { language: "en-US" },
    Intl,
    URL,
    URLSearchParams,
    encodeURIComponent,
    decodeURIComponent,
    escapeHtml: (s) => String(s ?? ""),
    activeCascadeId: "550e8400-e29b-41d4-a716-446655440000",
    activeDraftSession: null,
    SwarmManager: {
      toggleSwarmModal: (open) => swarmCalls.push(open),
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
  ctx.window.window = ctx.window;
  vm.runInNewContext(phase3Src, ctx, { filename: "web/js/phase3.js#sidecar-links" });
  const p3 = ctx.window.Phase3;
  p3.openSidecarSheet = (sid, url) => openedSheets.push({ sid, url });
  p3.bindSidecarLinks();
  assert.equal(clickListeners.length, 1);

  const clickLink = (href) => {
    let prevented = false;
    const fakeAnchor = { getAttribute: (k) => (k === "href" ? href : null) };
    clickListeners[0]({
      preventDefault: () => { prevented = true; },
      target: {
        closest: (sel) => (sel === 'a[href^="sidecar://"]' ? fakeAnchor : null),
      },
    });
    assert.equal(prevented, true, `expected preventDefault for ${href}`);
  };

  // 1. Exact swarm / swarm_board sidecarId triggers native Swarm modal
  for (const swarmHref of [
    "sidecar://swarm/swarm_board/",
    "sidecar://swarm",
    "sidecar://swarm_board/",
    "sidecar://SWARM_BOARD?tab=1",
  ]) {
    const before = swarmCalls.length;
    clickLink(swarmHref);
    assert.equal(swarmCalls.length, before + 1, `expected SwarmManager.toggleSwarmModal(true) for ${swarmHref}`);
    assert.equal(swarmCalls[swarmCalls.length - 1], true);
  }
  assert.equal(openedSheets.length, 0);

  // 2. Third-party plugins containing "swarm_board" in path or query must NOT trigger SwarmManager
  const nonSwarmCases = [
    { href: "sidecar://other-plugin/xswarm_board/", sid: "other-plugin", path: "/gateway/sidecar-ui/other-plugin/xswarm_board/" },
    { href: "sidecar://my-plugin/swarm_board/", sid: "my-plugin", path: "/gateway/sidecar-ui/my-plugin/swarm_board/" },
    { href: "sidecar://demo/panel?from=swarm_board&mgy_cascade=evil&mgy_theme=light&ticket=fake&TICKET=fake2", sid: "demo", path: "/gateway/sidecar-ui/demo/panel" },
    { href: "sidecar://demo?from=swarm_board", sid: "demo", path: "/gateway/sidecar-ui/demo/" },
  ];
  const swarmBefore = swarmCalls.length;
  for (const tc of nonSwarmCases) {
    clickLink(tc.href);
    assert.equal(swarmCalls.length, swarmBefore, `must not intercept ${tc.href} into Swarm modal`);
    const opened = openedSheets[openedSheets.length - 1];
    assert.equal(opened.sid, tc.sid);
    const parsed = new URL(opened.url, "https://app.example.com");
    assert.equal(parsed.pathname, tc.path);
    assert.equal(parsed.searchParams.get("mgy_cascade"), "550e8400-e29b-41d4-a716-446655440000");
    assert.equal(parsed.searchParams.get("mgy_theme"), "dark");
    assert.equal(parsed.searchParams.get("ticket"), null, "spoofed ticket must be stripped before opening sidecar sheet");
    assert.equal(parsed.searchParams.get("TICKET"), null, "uppercase spoofed TICKET must be stripped");
    if (tc.href.includes("from=swarm_board")) {
      assert.equal(parsed.searchParams.get("from"), "swarm_board");
    }
  }

  // 3. Light theme & draft conversation (including local_draft_* prefix) omit mgy_cascade and set mgy_theme=light
  themeAttr = "light";
  ctx.activeCascadeId = "";
  ctx.activeDraftSession = { isPure: true };
  clickLink("sidecar://demo/panel?mgy_cascade=spoofed&ticket=spoofed&tab=3");
  const draftOpened = openedSheets[openedSheets.length - 1];
  const draftParsed = new URL(draftOpened.url, "https://app.example.com");
  assert.equal(draftParsed.searchParams.get("mgy_cascade"), null);
  assert.equal(draftParsed.searchParams.get("ticket"), null);
  assert.equal(draftParsed.searchParams.get("mgy_theme"), "light");
  assert.equal(draftParsed.searchParams.get("tab"), "3");

  ctx.activeDraftSession = null;
  ctx.activeCascadeId = "local_draft_123";
  clickLink("sidecar://demo/panel?mgy_cascade=spoofed&tab=4");
  const localDraftOpened = openedSheets[openedSheets.length - 1];
  const localDraftParsed = new URL(localDraftOpened.url, "https://app.example.com");
  assert.equal(localDraftParsed.searchParams.get("mgy_cascade"), null);
  assert.equal(localDraftParsed.searchParams.get("mgy_theme"), "light");
  assert.equal(localDraftParsed.searchParams.get("tab"), "4");
});

test("sidecar SDK context bridge integrates with preload.js across top-level window, mobile sheet iframe, and desktop workbench yield", async () => {
  const goSrc = fs.readFileSync(path.join(__dirname, "../internal/proxy/phase3_mcp_sidecar_git.go"), "utf8");
  const shimMatch = goSrc.match(/shimCode := `([^`]+)` \+ quotedPrefix \+ `([^`]+)`/);
  assert.ok(shimMatch, "expected shimCode template in phase3_mcp_sidecar_git.go");
  const bridgeMatch = goSrc.match(/return `(\(function\(\)\{var C=)` \+ safeJSON \+ `([^`]+)`/);
  assert.ok(bridgeMatch, "expected buildSidecarSDKBridgeJS template in phase3_mcp_sidecar_git.go");

  const bridgePayload = {
    cid: "550e8400-e29b-41d4-a716-446655440000",
    hasCascade: true,
    uris: ["file:///Users/demo/my%20repo"],
    theme: "dark",
    cssVars: {
      "--background": "#09090b",
      "--foreground": "#fafafa",
      "color-scheme": "dark",
    },
  };
  const baseShim = shimMatch[1] + JSON.stringify("/gateway/sidecar-ui/demo-plugin/panel") + shimMatch[2];
  const bridgeJS = bridgeMatch[1] + JSON.stringify(bridgePayload) + bridgeMatch[2];
  const fullShim = baseShim + bridgeJS;

  // Faithful simulation of Antigravity's official sidecar_sdk/preload.js behavior
  const mockPreloadJS = `
    (function () {
      var cfg = window.__ANTIGRAVITY_SIDECAR_CONFIG__ || {};
      var currentWorkspaceUris = [];
      var hasInitialWorkspace = false;
      var wsListeners = new Set();
      var resolveInitial;
      var initialWorkspacePromise = new Promise(function (r) { resolveInitial = r; });

      window.addEventListener("message", function (ev) {
        var d = ev && ev.data;
        if (!d || typeof d !== "object") return;
        if (d.type === "workspace-change" && d.payload && Array.isArray(d.payload.workspaceUris)) {
          currentWorkspaceUris = d.payload.workspaceUris.slice();
          hasInitialWorkspace = true;
          resolveInitial(currentWorkspaceUris.slice());
          wsListeners.forEach(function (cb) { cb(currentWorkspaceUris.slice()); });
        }
      });

      window.sidecar = {
        conversationId: cfg.conversationId || null,
        getWorkspaceUris: function () {
          if (window.parent === window) {
            return Promise.resolve([]);
          }
          return hasInitialWorkspace ? Promise.resolve(currentWorkspaceUris.slice()) : initialWorkspacePromise;
        },
        onWorkspaceChange: function (cb) {
          wsListeners.add(cb);
          if (hasInitialWorkspace) {
            Promise.resolve().then(function () { cb(currentWorkspaceUris.slice()); });
          }
          return function () { wsListeners.delete(cb); };
        },
      };
    })();
  `;

  async function runScenario({ isTopLevel, frameElement, parentPathname, existingConfig, preloadSrc = mockPreloadJS, beforeDomContentLoaded }) {
    const cssProps = new Map();
    const docListeners = new Map();
    const winListeners = new Map();
    const postedMessages = [];

    const sandbox = {
      console,
      URL,
      URLSearchParams,
      Headers,
      Request,
      Response,
      Uint8Array,
      Event,
      EventTarget,
      AbortController,
      Promise,
      Set,
      Object,
      Array,
      String,
      setTimeout,
      clearTimeout,
      location: {
        href: "https://app.example.com/gateway/sidecar-ui/demo-plugin/panel/",
        origin: "https://app.example.com",
        host: "app.example.com",
        pathname: "/gateway/sidecar-ui/demo-plugin/panel/",
        search: "",
      },
      document: {
        readyState: "loading",
        documentElement: {
          style: {
            setProperty: (k, v) => cssProps.set(k, v),
          },
        },
        addEventListener: (ev, fn) => {
          if (!docListeners.has(ev)) docListeners.set(ev, []);
          docListeners.get(ev).push(fn);
        },
      },
      fetch: () => Promise.resolve(new Response("ok")),
      addEventListener: (ev, fn) => {
        if (!winListeners.has(ev)) winListeners.set(ev, []);
        winListeners.get(ev).push(fn);
      },
      postMessage: (data, targetOrigin) => {
        postedMessages.push({ data, targetOrigin });
        queueMicrotask(() => {
          for (const fn of winListeners.get("message") || []) {
            fn({ data, origin: sandbox.location.origin, source: sandbox.window });
          }
        });
      },
    };
    if (existingConfig) {
      sandbox.__ANTIGRAVITY_SIDECAR_CONFIG__ = existingConfig;
    }
    sandbox.window = sandbox;
    if (isTopLevel) {
      sandbox.parent = sandbox;
      sandbox.frameElement = null;
    } else {
      sandbox.parent = { location: { pathname: parentPathname } };
      sandbox.frameElement = frameElement;
    }

    vm.createContext(sandbox);
    // 1. Gateway-injected <script data-mgy-sidecar-base> executes first in <head>
    vm.runInContext(fullShim, sandbox, { filename: "sidecar-bridge-shim.js" });
    const cssPropsBeforePreload = new Map(cssProps);
    // 2. Plugin's /preload.js executes next
    vm.runInContext(preloadSrc, sandbox, { filename: "preload.js" });
    // 2.5 Optional module/defer script executing strictly BEFORE DOMContentLoaded
    let preDomResult;
    if (typeof beforeDomContentLoaded === "function") {
      preDomResult = await beforeDomContentLoaded(sandbox);
    }
    // 3. DOMContentLoaded fires once document scripts finish
    sandbox.document.readyState = "interactive";
    for (const fn of docListeners.get("DOMContentLoaded") || []) {
      fn();
    }
    await new Promise((r) => setTimeout(r, 15));

    return { sandbox, cssProps, cssPropsBeforePreload, postedMessages, winListeners, preDomResult };
  }

  // Scenario 1: Top-level window (iOS SFSafariViewController / Android Custom Tabs)
  // Must also resolve workspace URIs for ESM/defer scripts calling getWorkspaceUris() BEFORE DOMContentLoaded.
  const top = await runScenario({
    isTopLevel: true,
    beforeDomContentLoaded: async (sb) => Array.from(await sb.sidecar.getWorkspaceUris()),
  });
  assert.deepEqual(
    top.preDomResult,
    ["file:///Users/demo/my%20repo"],
    "top-level module/defer script calling getWorkspaceUris() before DOMContentLoaded must receive workspace URIs"
  );
  assert.equal(top.cssPropsBeforePreload.get("--background"), "#09090b", "CSS vars must apply synchronously before preload.js");
  assert.equal(top.cssPropsBeforePreload.get("color-scheme"), "dark");
  assert.equal(top.sandbox.__ANTIGRAVITY_SIDECAR_CONFIG__.remoteHost, true);
  assert.equal(top.sandbox.sidecar.conversationId, bridgePayload.cid);
  const topUris = await top.sandbox.sidecar.getWorkspaceUris();
  assert.deepEqual(Array.from(topUris), ["file:///Users/demo/my%20repo"]);
  const wsEvents = [];
  top.sandbox.sidecar.onWorkspaceChange((u) => wsEvents.push(Array.from(u)));
  await new Promise((r) => setTimeout(r, 10));
  assert.deepEqual(wsEvents, [["file:///Users/demo/my%20repo"]]);
  const themeMsg = top.postedMessages.find((m) => m.data?.type === "theme-change");
  assert.ok(themeMsg, "expected theme-change postMessage in top-level window");
  assert.equal(themeMsg.targetOrigin, "https://app.example.com");
  assert.equal(themeMsg.data.payload.theme, "dark");

  // Scenario 1b: Top-level window where preload.js assigns window.sidecar = {} then attaches getWorkspaceUris
  const topIncremental = await runScenario({
    isTopLevel: true,
    preloadSrc: `
      window.sidecar = {};
      window.sidecar.getWorkspaceUris = function () { return Promise.resolve([]); };
    `,
    beforeDomContentLoaded: async (sb) => Array.from(await sb.sidecar.getWorkspaceUris()),
  });
  assert.deepEqual(
    topIncremental.preDomResult,
    ["file:///Users/demo/my%20repo"],
    "top-level incrementally attached window.sidecar.getWorkspaceUris must be wrapped before DOMContentLoaded"
  );

  // Scenario 2: Mobile Web Sheet iframe (#sidecar-web-frame inside parent pathname "/")
  const sheet = await runScenario({
    isTopLevel: false,
    frameElement: { id: "sidecar-web-frame" },
    parentPathname: "/",
  });
  assert.equal(sheet.sandbox.sidecar.conversationId, bridgePayload.cid);
  const sheetUris = await sheet.sandbox.sidecar.getWorkspaceUris();
  assert.deepEqual(Array.from(sheetUris), ["file:///Users/demo/my%20repo"]);
  assert.ok(sheet.postedMessages.some((m) => m.data?.type === "theme-change"));
  assert.ok(sheet.postedMessages.some((m) => m.data?.type === "workspace-change"));

  // Scenario 3: Desktop Workbench iframe (parent pathname "/desktop/") automatically yields
  const desktop = await runScenario({
    isTopLevel: false,
    frameElement: { id: "sidecar-web-frame" },
    parentPathname: "/desktop/",
    existingConfig: { conversationId: "desktop-owned-cid", remoteHost: false },
  });
  assert.equal(desktop.sandbox.__ANTIGRAVITY_SIDECAR_CONFIG__.conversationId, "desktop-owned-cid");
  assert.equal(desktop.sandbox.__ANTIGRAVITY_SIDECAR_CONFIG__.remoteHost, false);
  assert.equal(desktop.cssProps.size, 0, "desktop workbench iframe must not mutate CSS vars");
  assert.equal(desktop.postedMessages.length, 0, "desktop workbench iframe must not emit duplicate postMessage events");
});

test("Configurable maxUploadMB syncs across Web PWA, Desktop Control Center, and enforces 64MB relay hard cap", () => {
  const indexHtml = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const initSrc = readBundledAsset(path.join(__dirname, "js", "init.js"));
  const v233Src = fs.readFileSync(path.join(__dirname, "js", "v233.js"), "utf8");
  const coreSrc = fs.readFileSync(path.join(__dirname, "js", "core.js"), "utf8");
  const desktopSrc = readBundledAsset(path.join(__dirname, "..", "internal", "proxy", "desktop_power_tools.js"));

  assert.match(indexHtml, /id="settings-max-upload-mb"/);
  assert.match(initSrc, /getElementById\("settings-max-upload-mb"\)/);
  assert.match(initSrc, /boot\.fileLimits\.maxUploadMB/);
  assert.match(initSrc, /JSON\.stringify\(\{\s*maxUploadMB:\s*v\s*\}\)/);
  assert.match(coreSrc, /window\.V233\?\.getConfiguredMaxUploadMB/);
  assert.match(desktopSrc, /data-roam-fl="maxUploadMB"/);
  assert.match(desktopSrc, /window\.__mgyUploadLimitBytes\s*=/);

  // Execute V233 upload limit helpers inside a clean VM sandbox
  const storage = new Map();
  let relayActive = false;
  const ctx = {
    window: {
      __MGY_E2EE__: { isRelayOrigin: () => relayActive },
      addEventListener() {},
      matchMedia: () => ({ matches: false, addEventListener() {} }),
    },
    document: {
      documentElement: { setAttribute() {}, removeAttribute() {}, classList: { toggle() {}, add() {}, remove() {} } },
      body: { classList: { toggle() {}, add() {}, remove() {} } },
      querySelector: () => null,
      querySelectorAll: () => [],
      getElementById: () => null,
      addEventListener() {},
      readyState: "complete",
    },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    URL,
    Set,
    Map,
    Math,
    Number,
    String,
    Boolean,
    Array,
    Object,
    RegExp,
    Date,
    console,
  };
  vm.createContext(ctx);
  vm.runInNewContext(v233Src, ctx, { filename: "web/js/v233.js" });

  const v233 = ctx.window.V233;
  assert.equal(v233.getConfiguredMaxUploadMB(), 200, "default maxUploadMB should be 200 MB");
  assert.equal(v233.maxUploadBytesForFile({ name: "wechat_chat.zip", type: "application/zip" }), 200 * 1024 * 1024);

  v233.setConfiguredMaxUploadMB(1024);
  assert.equal(v233.getConfiguredMaxUploadMB(), 1024);
  assert.equal(v233.maxUploadBytesForFile({ name: "wechat_chat.zip", type: "application/zip" }), 1024 * 1024 * 1024);

  relayActive = true;
  assert.equal(v233.maxUploadBytesForFile({ name: "wechat_chat.zip", type: "application/zip" }), 64 * 1024 * 1024, "relay must hard-cap uploads at 64 MB");

  v233.setConfiguredMaxUploadMB(32);
  assert.equal(v233.maxUploadBytesForFile({ name: "report.pdf", type: "application/pdf" }), 32 * 1024 * 1024, "stricter user cap must apply even over relay");
});

test("Custom OpenAI-compatible STT dictation engine: Web/Desktop UI contracts and 12s post-end finalize timeout", () => {
  const indexHtml = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const initSrc = readBundledAsset(path.join(__dirname, "js", "init.js"));
  const phase3Src = readBundledAsset(path.join(__dirname, "js", "phase3.js"));
  const v233Src = fs.readFileSync(path.join(__dirname, "js", "v233.js"), "utf8");
  const desktopAiSrc = readBundledAsset(path.join(__dirname, "..", "internal", "proxy", "desktop_ai_assist.js"));

  // Web dictation post-end close timeout raised to 12000ms for custom STT final chunk flush
  assert.match(phase3Src, /this\._dictateCloseTimer\s*=\s*setTimeout\([\s\S]{0,220}12000\);/);

  // Web Settings -> AI Assist -> Voice Dictation Engine entry & subpage wiring
  assert.match(indexHtml, /id="btn-open-ai-assist-stt"/);
  assert.match(indexHtml, /id="settings-sub-ai-assist-stt"/);
  assert.match(indexHtml, /id="settings-ai-stt-mode"/);
  assert.match(indexHtml, /id="settings-ai-stt-base-url"/);
  assert.match(indexHtml, /id="btn-ai-stt-save-test"/);
  assert.match(v233Src, /kind === "aiAssistDictation"/);
  assert.match(v233Src, /mountDictationSubpage/);
  assert.match(initSrc, /testTarget\s*=\s*"dictation"/);
  assert.match(initSrc, /dictationEngineMode/);
  assert.match(initSrc, /renderDictationEngineSubpage/);

  // Desktop AI Assist modal includes Voice Dictation Engine card with dictation test target
  assert.match(desktopAiSrc, /renderDictationEngineCardInto/);
  assert.match(desktopAiSrc, /testTarget\s*[:=]\s*"dictation"/);
  assert.match(desktopAiSrc, /dictationEngineMode/);

  // Dual-channel hotwords prompt, LLM speech polish settings, and end-of-utterance replace protocol
  assert.match(phase3Src, /supportsReplace=1/);
  assert.match(phase3Src, /msg\.replace/);
  assert.match(indexHtml, /id="settings-ai-stt-prompt-input"/);
  assert.match(indexHtml, /id="settings-ai-stt-refine-enabled"/);
  assert.match(indexHtml, /id="settings-ai-stt-refine-mode"/);
  assert.match(indexHtml, /id="btn-ai-stt-refine-save-test"/);
  assert.match(initSrc, /dictationRefineEnabled/);
  assert.match(initSrc, /"dictation_refine"/);
});

test("Model effort folding: GPT Max/Ultra/Minimal/None fold into ordered submenu with unknown-suffix guardrail", () => {
  const coreSource = fs.readFileSync(path.join(__dirname, "js", "core.js"), "utf8");
  const modelsSource = fs.readFileSync(path.join(__dirname, "js", "models.js"), "utf8");
  const elements = new Map();
  const makeEl = (id) => {
    const el = {
      id,
      className: "",
      textContent: "",
      title: "",
      innerHTML: "",
      value: "",
      classList: {
        _set: new Set(["hidden"]),
        add(c) { this._set.add(c); },
        remove(c) { this._set.delete(c); },
        toggle(c, on) { if (on) this._set.add(c); else this._set.delete(c); },
        contains(c) { return this._set.has(c); },
      },
      querySelector() { return null; },
      querySelectorAll() { return []; },
      addEventListener() {},
      getBoundingClientRect() { return { left: 24, top: 640, width: 120, height: 32 }; },
    };
    elements.set(id, el);
    return el;
  };
  const modelBtn = makeEl("btn-model-switch");
  const modelText = makeEl("model-switch-text");
  const overlay = makeEl("model-picker-overlay");

  const sandbox = {
    console,
    Math,
    Date,
    Set,
    Map,
    JSON,
    URL,
    Promise,
    setTimeout,
    clearTimeout,
    setInterval() { return 1; },
    clearInterval() {},
    addEventListener() {},
    removeEventListener() {},
    innerWidth: 390,
    innerHeight: 844,
    localStorage: {
      _m: new Map(),
      getItem(k) { return this._m.get(k) ?? null; },
      setItem(k, v) { this._m.set(k, String(v)); },
      removeItem(k) { this._m.delete(k); },
    },
    document: {
      visibilityState: "visible",
      getElementById(id) { return elements.get(id) || null; },
      addEventListener() {},
    },
    navigator: { userAgent: "" },
    escapeHtml(s) { return String(s || ""); },
    t(s) { return s; },
    activeModel: "gpt-6.3-astra-ultra",
    activeCascadeId: "",
    activeDraftSession: null,
    hasUserManuallySelectedModel: false,
    hasResolvedSessionModel: false,
    fetch: async () => ({ ok: true, json: async () => ({}) }),
  };
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(coreSource, sandbox, { filename: "web/js/core.js" });
  vm.runInContext(modelsSource, sandbox, { filename: "web/js/models.js" });

  sandbox.applyModelCatalog({
    live: true,
    models: [
      { id: "gpt-6.3-astra-medium", name: "GPT-6.3-Astra (Medium)", provider: "other" },
      { id: "gpt-6.3-astra-low", name: "GPT-6.3-Astra (Low)", provider: "other" },
      { id: "gpt-6.3-astra-high", name: "GPT-6.3-Astra (High)", provider: "other" },
      { id: "gpt-6.3-astra-xhigh", name: "GPT-6.3-Astra (XHigh)", provider: "other" },
      { id: "gpt-6.3-astra-max", name: "GPT-6.3-Astra (Max)", provider: "other" },
      { id: "gpt-6.3-astra-ultra", name: "GPT-6.3-Astra (Ultra)", provider: "other" },
      { id: "gpt-6.3-astra-minimal", name: "GPT-6.3-Astra (Minimal)", provider: "other" },
      { id: "gpt-6.3-astra-none", name: "GPT-6.3-Astra (None)", provider: "other" },
      // Mixed family with an unrecognized future suffix still folds via >=2 guardrail
      { id: "gpt-6.1-terra-high", name: "GPT-6.1 Terra (High)", provider: "other" },
      { id: "gpt-6.1-terra-low", name: "GPT-6.1 Terra (Low)", provider: "other" },
      { id: "gpt-6.1-terra-super", name: "GPT-6.1 Terra (Super)", provider: "other" },
      // Non-effort multi-variant family stays flat
      { id: "claude-opus-4-6", name: "Claude Opus 4.6", provider: "claude" },
      { id: "claude-opus-4-6-thinking", name: "Claude Opus 4.6 (Thinking)", provider: "claude" },
    ],
    defaults: { claude: "claude-opus-4-6-thinking" },
  }, { fromCache: false, adoptRemote: false });

  const families = sandbox.buildModelFamilies();
  const astra = families.find((f) => f.name === "GPT-6.3-Astra");
  assert.ok(astra, "expected GPT-6.3-Astra family");
  assert.equal(astra.hasEffortVariants, true);
  assert.deepEqual(
    Array.from(astra.variantsTopToBottom, (v) => v.id),
    [
      "gpt-6.3-astra-none",
      "gpt-6.3-astra-minimal",
      "gpt-6.3-astra-low",
      "gpt-6.3-astra-medium",
      "gpt-6.3-astra-high",
      "gpt-6.3-astra-xhigh",
      "gpt-6.3-astra-max",
      "gpt-6.3-astra-ultra",
    ]
  );
  assert.equal(astra.variantsTopToBottom[astra.defaultVariantIndex].id, "gpt-6.3-astra-medium");

  const terra = families.find((f) => f.name === "GPT-6.1 Terra");
  assert.ok(terra, "expected GPT-6.1 Terra family");
  assert.equal(terra.hasEffortVariants, true, "family with >=2 known efforts and unknown suffix must fold");
  assert.deepEqual(
    Array.from(terra.variantsTopToBottom, (v) => v.id),
    ["gpt-6.1-terra-low", "gpt-6.1-terra-high", "gpt-6.1-terra-super"]
  );

  const claude46 = families.find((f) => f.name === "Claude Opus 4.6");
  assert.ok(claude46, "expected Claude Opus 4.6 family");
  assert.equal(claude46.hasEffortVariants, false, "non-effort family must remain flat");

  assert.equal(sandbox.compactModelDisplayName("gpt-6.3-astra-ultra"), "GPT-6.3-Astra · Ultra");
  assert.equal(sandbox.compactModelDisplayName("gpt-6.3-astra-max"), "GPT-6.3-Astra · Max");
  assert.equal(sandbox.compactModelDisplayName("gpt-6.3-astra-minimal"), "GPT-6.3-Astra · Min");
  assert.equal(sandbox.compactModelDisplayName("gpt-6.3-astra-none"), "GPT-6.3-Astra · None");

  // Plan B chip shimmer: only XHigh carries chip-xhigh; Ultra/Max keep standard border
  vm.runInContext('activeModel = "gpt-6.3-astra-xhigh";', sandbox);
  sandbox.updateModelSwitchUI();
  assert.match(modelBtn.className, /\bchip-xhigh\b/);
  vm.runInContext('activeModel = "gpt-6.3-astra-ultra";', sandbox);
  sandbox.updateModelSwitchUI();
  assert.doesNotMatch(modelBtn.className, /\bchip-xhigh\b/);
  assert.equal(modelText.textContent, "GPT-6.3-Astra · Ultra");

  // Right submenu carries max-height for overflow scrolling on short screens
  sandbox.openWebModelPicker(modelBtn);
  assert.match(overlay.innerHTML, /class="mp-card mp-right [^"]*" style="[^"]*max-height:\d+px;/);

  // Same-family downgrade from unavailable Ultra -> Max
  sandbox.applyModelCatalog({
    live: true,
    models: [
      { id: "gpt-6.3-astra-max", name: "GPT-6.3-Astra (Max)", provider: "other" },
      { id: "gpt-6.3-astra-high", name: "GPT-6.3-Astra (High)", provider: "other" },
    ],
    defaults: {},
  }, { fromCache: false, adoptRemote: false });
  assert.equal(sandbox.validatedActiveModel("gpt-6.3-astra-ultra", "gpt-6.3-astra-high"), "gpt-6.3-astra-max");
});

test("models.js supports Gemini Helium display, compact name, orchestrator planner resolution, and /btw quick light ranking", () => {
  const modelsSrc = readBundledAsset(path.join(__dirname, "js", "models.js"));
  const sandbox = {
    console,
    localStorage: { getItem: () => null, setItem: () => {} },
    t: (s) => s,
    activeModel: "gemini-helium-high",
    activeCascadeId: "",
    activeDraftSession: null,
  };
  vm.createContext(sandbox);
  vm.runInContext(modelsSrc, sandbox, { filename: "web/js/models.js" });

  assert.equal(sandbox.modelDisplayName("gemini-helium-xhigh"), "Gemini Helium (XHigh)");
  assert.equal(sandbox.modelDisplayName("gemini-helium-high"), "Gemini Helium (High)");
  assert.equal(sandbox.modelDisplayName("gemini-helium-medium"), "Gemini Helium (Medium)");
  assert.equal(sandbox.modelDisplayName("gemini-helium-low"), "Gemini Helium (Low)");
  assert.equal(sandbox.compactModelDisplayName("gemini-helium-xhigh"), "Helium · XHigh");
  assert.equal(sandbox.compactModelDisplayName("gemini-helium-medium"), "Helium · Med");
  assert.equal(sandbox.compactModelDisplayName("gemini-pro-orchestrator-helium"), "Orch Helium");
  assert.equal(sandbox.resolvedPlannerModelIdFromOrchestrator("gemini-pro-orchestrator-helium-medium"), "gemini-helium-medium");
  assert.equal(sandbox.resolvedPlannerModelIdFromOrchestrator("gemini-pro-orchestrator-helium"), "gemini-helium-high");

  vm.runInContext(`
    modelCatalog.live = true;
    modelCatalog.models = [
      { id: "gemini-helium-medium", name: "Gemini Helium (Medium)", provider: "gemini" },
      { id: "gemini-helium-high", name: "Gemini Helium (High)", provider: "gemini" },
      { id: "gemini-4-neon-high", name: "Gemini 4 Neon (High)", provider: "gemini" }
    ];
    modelCatalog.defaults = { gemini: "gemini-helium-high" };
  `, sandbox);
  assert.equal(sandbox.validatedActiveModel("gemini-pro-orchestrator-helium-medium", "gemini-helium-high"), "gemini-helium-medium");
  assert.deepEqual(
    Array.from(sandbox.btwQuickLightModelOptions("gemini-helium-high", 3), (m) => m.id),
    ["gemini-helium-medium"]
  );

  // Antigravity 2.42+/2.43+ gemini-pro-coordinator anchor parity across Web, iOS, and Android
  assert.equal(sandbox.modelProviderKind("gemini-pro-coordinator"), "orchestrator");
  assert.equal(sandbox.modelDisplayName("gemini-pro-coordinator"), "Orchestrator");
  vm.runInContext(`
    modelCatalog.models = [
      { id: "gemini-4-neon-high", name: "Gemini 4 Neon (High)", provider: "gemini" },
      { id: "gemini-pro-coordinator", name: "Orchestrator", provider: "orchestrator" }
    ];
  `, sandbox);
  const coordFamilies = sandbox.buildModelFamilies();
  assert.ok(
    coordFamilies.some((f) => f.provider === "orchestrator" && f.variantsTopToBottom.some((v) => v.id === "gemini-pro-coordinator")),
    "buildModelFamilies must group gemini-pro-coordinator under orchestrator"
  );
  const iosCatalogSrc = fs.readFileSync(path.join(__dirname, "..", "ios", "Multigravity", "Models", "ModelCatalog.swift"), "utf8");
  const androidCatalogSrc = fs.readFileSync(path.join(__dirname, "..", "android", "app", "src", "main", "java", "com", "antigravity", "mobile", "data", "model", "GatewayExtras.kt"), "utf8");
  assert.match(iosCatalogSrc, /lower == "gemini-pro-coordinator"/);
  assert.match(androidCatalogSrc, /lower == "gemini-pro-coordinator"/);
});

test("Model picker tap mode clears default hover frame and preserves active tier on active-family left click", () => {
  const coreSource = fs.readFileSync(path.join(__dirname, "js", "core.js"), "utf8");
  const modelsSource = fs.readFileSync(path.join(__dirname, "js", "models.js"), "utf8");
  const cssSource = fs.readFileSync(path.join(__dirname, "css", "02-embed-and-composer.css"), "utf8");
  const iosSource = fs.readFileSync(
    path.join(__dirname, "..", "ios", "Multigravity", "Views", "ModelSlidePickerOverlay.swift"),
    "utf8"
  );
  const androidSource = fs.readFileSync(
    path.join(__dirname, "..", "android", "app", "src", "main", "java", "com", "antigravity", "mobile", "ui", "components", "ModelSlidePickerOverlay.kt"),
    "utf8"
  );

  // Visual hierarchy parity across Web, iOS, and Android
  assert.doesNotMatch(cssSource, /\.mp-row\.is-default\b/);
  assert.match(cssSource, /\.model-picker-overlay\s+\.mp-row\.is-active\s*\{[^}]*border-color:\s*color-mix\(in srgb,\s*currentColor 42%,\s*transparent\)/);
  assert.match(iosSource, /let isHovered = !state\.isInteractiveTapMode && state\.hoveredRowIndex == rowIndex && state\.hoveredVariantIndex == vIdx/);
  assert.match(iosSource, /state\.hoveredRowIndex = index\s+state\.hoveredVariantIndex = nil/);
  assert.match(androidSource, /val isHovered = !state\.isInteractiveTapMode && state\.hoveredRowIndex == hoveredIdx && state\.hoveredVariantIndex == vIdx/);
  assert.match(androidSource, /state\.hoveredRowIndex = index\s+state\.hoveredVariantIndex = null/);

  // Behavioral test for Web model picker left-column clicks
  const elements = new Map();
  let leftRowButtons = [];
  const parseLeftRowButtons = (html) => {
    const matches = [...html.matchAll(/<button[^>]*data-row-idx="(\d+)"[^>]*>/g)];
    return matches.map((m) => {
      const listeners = new Map();
      return {
        getAttribute(attr) { return attr === "data-row-idx" ? m[1] : null; },
        addEventListener(type, fn) { listeners.set(type, fn); },
        click() { listeners.get("click")?.({ stopPropagation() {} }); },
      };
    });
  };
  const makeEl = (id) => {
    let htmlVal = "";
    const el = {
      id,
      className: "",
      textContent: "",
      title: "",
      value: "",
      get innerHTML() { return htmlVal; },
      set innerHTML(v) {
        htmlVal = String(v);
        if (id === "model-picker-overlay") {
          leftRowButtons = parseLeftRowButtons(htmlVal);
        }
      },
      classList: {
        _set: new Set(["hidden"]),
        add(c) { this._set.add(c); },
        remove(c) { this._set.delete(c); },
        toggle(c, on) { if (on) this._set.add(c); else this._set.delete(c); },
        contains(c) { return this._set.has(c); },
      },
      querySelector() { return null; },
      querySelectorAll(sel) {
        if (id === "model-picker-overlay" && sel === ".mp-left .mp-row") return leftRowButtons;
        return [];
      },
      addEventListener() {},
      getBoundingClientRect() { return { left: 24, top: 640, width: 120, height: 32 }; },
    };
    elements.set(id, el);
    return el;
  };
  const modelBtn = makeEl("btn-model-switch");
  makeEl("model-switch-text");
  const overlay = makeEl("model-picker-overlay");
  const selectedIds = [];

  const sandbox = {
    console,
    Math,
    Date,
    Set,
    Map,
    JSON,
    URL,
    Promise,
    setTimeout,
    clearTimeout,
    setInterval() { return 1; },
    clearInterval() {},
    addEventListener() {},
    removeEventListener() {},
    innerWidth: 390,
    innerHeight: 844,
    localStorage: {
      _m: new Map(),
      getItem(k) { return this._m.get(k) ?? null; },
      setItem(k, v) { this._m.set(k, String(v)); },
      removeItem(k) { this._m.delete(k); },
    },
    document: {
      visibilityState: "visible",
      getElementById(id) { return elements.get(id) || null; },
      addEventListener() {},
    },
    navigator: { userAgent: "" },
    escapeHtml(s) { return String(s || ""); },
    t(s) { return s; },
    activeModel: "gemini-4-neon-high",
    activeCascadeId: "",
    activeDraftSession: null,
    hasUserManuallySelectedModel: false,
    hasResolvedSessionModel: false,
    fetch: async () => ({ ok: true, json: async () => ({}) }),
  };
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(coreSource, sandbox, { filename: "web/js/core.js" });
  vm.runInContext(modelsSource, sandbox, { filename: "web/js/models.js" });
  sandbox.selectModel = (id) => {
    selectedIds.push(id);
    vm.runInContext(`activeModel = ${JSON.stringify(id)};`, sandbox);
  };

  sandbox.applyModelCatalog({
    live: true,
    models: [
      { id: "gemini-4-neon-low", name: "Gemini 4 Neon (Low)", provider: "gemini" },
      { id: "gemini-4-neon-medium", name: "Gemini 4 Neon (Medium)", provider: "gemini" },
      { id: "gemini-4-neon-high", name: "Gemini 4 Neon (High)", provider: "gemini" },
      { id: "claude-opus-5-5-medium", name: "Claude Opus 5.5 (Medium)", provider: "claude" },
      { id: "claude-opus-5-5-high", name: "Claude Opus 5.5 (High)", provider: "claude" },
    ],
    defaults: {},
  }, { fromCache: false, adoptRemote: false });

  // 1) Clicking already-expanded active family row must keep active High tier and dismiss
  sandbox.openWebModelPicker(modelBtn);
  assert.equal(overlay.classList.contains("hidden"), false);
  assert.equal(leftRowButtons.length, 2);
  leftRowButtons[0].click();
  assert.deepEqual(selectedIds, [], "must not downgrade active High tier to default Medium");
  assert.equal(overlay.classList.contains("hidden"), true);

  // 2) Clicking an inactive family expands it first; clicking it a second time picks its default tier
  sandbox.openWebModelPicker(modelBtn);
  leftRowButtons[1].click();
  assert.deepEqual(selectedIds, [], "first click on inactive family should only expand submenu");
  assert.equal(overlay.classList.contains("hidden"), false);
  leftRowButtons[1].click();
  assert.deepEqual(selectedIds, ["claude-opus-5-5-medium"], "second click on inactive family should pick default tier");
  assert.equal(overlay.classList.contains("hidden"), true);
});

test("Free-tier quota card renders single full-width Gemini Weekly metric and resolves only gemini_weekly", () => {
  const cockpitSrc = readBundledAsset(path.join(__dirname, "js", "cockpit.js"));
  const styleCss = readBundledAsset(path.join(__dirname, "style.css"));
  assert.match(styleCss, /\.quota-metrics-grid\.single-col\s*\{[^}]*grid-template-columns:\s*1fr\s*;/);

  const createdEls = [];
  const sandbox = {
    console,
    Date,
    Math,
    JSON,
    Number,
    String,
    Array,
    Object,
    RegExp,
    Map,
    Set,
    URL,
    localStorage: { getItem: () => null, setItem: () => {} },
    window: {},
    document: {
      createElement: () => {
        const el = {
          className: "",
          innerHTML: "",
          querySelector: () => null,
          querySelectorAll: () => [],
          addEventListener: () => {},
        };
        createdEls.push(el);
        return el;
      },
      getElementById: () => null,
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener: () => {},
    },
    t: (s) => s,
    escapeHtml: (s) => String(s ?? ""),
    maskEmail: (s) => String(s ?? ""),
    formatRelativeTime: () => "",
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(cockpitSrc, sandbox, { filename: "web/js/cockpit.js#free-card" });

  const freeAcc = {
    id: "acc-free",
    email: "hagimi@example.com",
    subscription_tier: "FREE",
    is_current: true,
    gemini_weekly: { remaining_percent: 0, remaining_fraction: 0, reset_friendly: "1d 6h 36m", reset_time: "2030-01-01T17:05:00Z" },
    claude_weekly: { remaining_percent: 100, remaining_fraction: 1, reset_friendly: "Ready", reset_time: "" },
  };
  const resolvedAuto = sandbox.resolveAccountQuotaDisplay(freeAcc, "auto");
  assert.equal(resolvedAuto?.key, "gemini_weekly");
  const resolvedClaudePref = sandbox.resolveAccountQuotaDisplay(freeAcc, "claude_weekly");
  assert.equal(resolvedClaudePref?.key, "gemini_weekly");

  const card = sandbox.buildAccountQuotaCard(freeAcc, true);
  assert.match(card.innerHTML, /quota-metrics-grid single-col/);
  assert.match(card.innerHTML, /Gemini · Weekly/);
  assert.doesNotMatch(card.innerHTML, /Claude · Weekly/);
});
