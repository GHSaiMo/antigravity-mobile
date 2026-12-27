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

function makeBasicMediaCtx() {
  const ctx = {
    window: { location: { origin: "https://app.example.com" }, matchMedia: () => ({ matches: false }) },
    location: { origin: "https://app.example.com", host: "app.example.com" },
    document: { addEventListener() {}, querySelectorAll: () => [] },
    localStorage: { getItem: () => null },
    fetch: () => Promise.resolve({ ok: false, status: 404, json: async () => ({}) }),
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
  return ctx;
}

test("AUDIT-2026-SEC-01: buildAntigravityThemedHtml & applyHtmlRootThemeClass resist HTML comment and decoy-tag CSP bypasses", () => {
  const ctx = makeBasicMediaCtx();

  // 1. Commented <head> before real <head> must NOT trap CSP inside the comment
  const commentedHead = `<!-- <head> --><!DOCTYPE html><html><head><script src="https://evil.example/x.js"></script></head><body>ok</body></html>`;
  const out1 = ctx.window.buildAntigravityThemedHtml(commentedHead, true, { mode: "inline" });
  const commentEnd1 = out1.indexOf("-->");
  const cspIdx1 = out1.indexOf('http-equiv="Content-Security-Policy"');
  const scriptIdx1 = out1.indexOf("https://evil.example/x.js");
  assert.ok(cspIdx1 > commentEnd1, "CSP meta must be injected AFTER the leading HTML comment, not inside it");
  assert.ok(cspIdx1 < scriptIdx1, "CSP meta must appear BEFORE any attacker <script>");

  // 2. Decoy <head> after <script> must NOT let <script> run ahead of CSP
  const decoyHead = `<script src="https://evil.example/pwn.js"></script><head></head><body>hi</body>`;
  const out2 = ctx.window.buildAntigravityThemedHtml(decoyHead, true, { mode: "inline" });
  const cspIdx2 = out2.indexOf('http-equiv="Content-Security-Policy"');
  const scriptIdx2 = out2.indexOf("https://evil.example/pwn.js");
  assert.ok(cspIdx2 > 0 && cspIdx2 < scriptIdx2, "CSP meta must wrap ahead of leading <script> before decoy <head>");

  // 3. Commented <html> before real <html> without <head> must theme & inject after real <html>
  const commentedHtml = `<!-- <html class="decoy"> --><html lang="en"><body>hello</body></html>`;
  const out3 = ctx.window.buildAntigravityThemedHtml(commentedHtml, true, { mode: "inline" });
  assert.ok(out3.includes('<!-- <html class="decoy"> -->'), "commented <html> must stay untouched");
  assert.match(out3, /<html class="dark" lang="en"><head>/, "real <html> must receive theme class and real <head>");
  assert.ok(out3.indexOf('http-equiv="Content-Security-Policy"') > out3.indexOf("-->"));

  // 4. Standalone mode: commented-out viewport meta must NOT suppress real viewport injection
  const commentedVp = `<!DOCTYPE html><html><head><!-- <meta name="viewport" content="width=device-width"> --></head><body>hi</body></html>`;
  const out4 = ctx.window.buildAntigravityThemedHtml(commentedVp, false, { mode: "standalone" });
  const withoutComments = out4.replace(/<!--[\s\S]*?-->/g, "");
  assert.match(withoutComments, /<meta name="viewport"/, "standalone mode must still inject a live viewport meta when only a commented viewport exists");

  // 5. Quoted '>' inside <html>, <head>, and <meta charset=...> attributes must NOT split tag and trap CSP inside attribute
  const quotedHtmlAttr = `<html title=">"><body><script src="https://evil.example/a.js"></script></body></html>`;
  const out5a = ctx.window.buildAntigravityThemedHtml(quotedHtmlAttr, true, { mode: "inline" });
  assert.ok(out5a.includes('<html class="dark" title=">"><head>'), `expected CSP <head> after full <html title=">"> tag, got: ${out5a.slice(0, 140)}`);
  assert.ok(out5a.indexOf('http-equiv="Content-Security-Policy"') < out5a.indexOf("https://evil.example/a.js"));

  const quotedHeadAttr = `<head title=">"><script src="https://evil.example/b.js"></script></head>`;
  const out5b = ctx.window.buildAntigravityThemedHtml(quotedHeadAttr, true, { mode: "inline" });
  assert.ok(out5b.startsWith('<head title=">">\n<meta http-equiv="Content-Security-Policy"'), `expected CSP right after full <head title=">"> tag, got: ${out5b.slice(0, 120)}`);
  assert.ok(out5b.indexOf('http-equiv="Content-Security-Policy"') < out5b.indexOf("https://evil.example/b.js"));

  const quotedMetaAttr = `<head><meta charset="utf-8" content=">"><script src="https://evil.example/c.js"></script></head>`;
  const out5c = ctx.window.buildAntigravityThemedHtml(quotedMetaAttr, true, { mode: "inline" });
  assert.ok(out5c.startsWith('<head><meta charset="utf-8" content=">">\n<meta http-equiv="Content-Security-Policy"'), `expected CSP right after full <meta ... content=">"> tag, got: ${out5c.slice(0, 140)}`);
  assert.ok(out5c.indexOf('http-equiv="Content-Security-Policy"') < out5c.indexOf("https://evil.example/c.js"));

  // 6. HTML5 abrupt-closing comments (<!-->, <!--->) and bang-closing comments (--!>) must NOT skip past <script>
  for (const [label, payload] of [
    ["abrupt <!-->", `<!--><script src="https://evil.example/d.js"></script><!-- --><head></head>`],
    ["abrupt <!--->", `<!---><script src="https://evil.example/e.js"></script><!-- --><head></head>`],
    ["bang --!>", `<!-- x --!><script src="https://evil.example/f.js"></script><!-- --><head></head>`],
    ["malformed attr quote", `<head a"b><script src="https://evil.example/g.js">/* " */</script></head>`],
    ["unclosed attr quote", `<head title="unclosed><script src="https://evil.example/h.js"></script></head>`],
    ["doctype quoted > breakout", `<!DOCTYPE html PUBLIC ">"><html><head><script src="https://evil.example/i.js"></script></head><body>pwn</body></html>`],
  ]) {
    const out = ctx.window.buildAntigravityThemedHtml(payload, true, { mode: "inline" });
    const cspPos = out.indexOf('http-equiv="Content-Security-Policy"');
    const scriptPos = out.indexOf("https://evil.example/");
    assert.ok(cspPos > 0 && cspPos < scriptPos, `${label}: CSP meta must appear BEFORE attacker <script>, got: ${out.slice(0, 220)}`);
    if (label === "doctype quoted > breakout") {
      assert.ok(cspPos < out.indexOf('PUBLIC ">">'), "DOCTYPE quoted '>' breakout must fail closed and wrap entire document behind CSP");
    }
  }
});

test("AUDIT-2026-SEC-02: e2ee.js generates non-extractable ephemeral ECDH P-256 privateKey while completing handshake", async () => {
  const e2eeSrc = readWeb("js", "e2ee.js");
  const generatedKeyPairs = [];
  const serverKp = await webcrypto.subtle.generateKey({ name: "ECDH", namedCurve: "P-256" }, true, ["deriveBits"]);
  const serverRawPub = new Uint8Array(await webcrypto.subtle.exportKey("raw", serverKp.publicKey));
  const serverPubB64 = Buffer.from(serverRawPub).toString("base64url");

  const wrappedSubtle = new Proxy(webcrypto.subtle, {
    get(target, prop) {
      if (prop === "generateKey") {
        return async (algo, extractable, usages) => {
          const res = await target.generateKey(algo, extractable, usages);
          generatedKeyPairs.push({ algo, extractable, kp: res });
          return res;
        };
      }
      const v = target[prop];
      return typeof v === "function" ? v.bind(target) : v;
    },
  });

  const storage = new Map();
  const sess = new Map([["mgy_portal_sso_tried", "1"]]);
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
    crypto: {
      subtle: wrappedSubtle,
      getRandomValues: (arr) => webcrypto.getRandomValues(arr),
    },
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
      serviceWorker: { controller: null, addEventListener: () => {}, getRegistration: async () => null },
    },
    document: { cookie: "" },
    history: { replaceState: () => {} },
    location: {
      protocol: "https:",
      hostname: "r-ecdh.tw2.multigravity.app",
      host: "r-ecdh.tw2.multigravity.app",
      origin: "https://r-ecdh.tw2.multigravity.app",
      pathname: "/",
      search: "",
      hash: "",
      href: "https://r-ecdh.tw2.multigravity.app/",
      replace: () => {},
    },
    WebSocket: class {},
    fetch: async (input) => {
      const urlStr = typeof input === "string" ? input : input.url;
      if (urlStr === "/healthz") {
        return new Response(JSON.stringify({ status: "ok", e2ee_pub: serverPubB64 }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (urlStr === "/api/v1/e2ee/pair") {
        return new Response(JSON.stringify({ error: "mock_stop" }), { status: 400 });
      }
      return new Response("{}", { status: 200 });
    },
  };
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(e2eeSrc, sandbox, { filename: "web/js/e2ee.js" });

  await sandbox.window.fetch("/api/v1/auth/pair", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ pairing_code: "123456" }),
  });

  const ecdhCall = generatedKeyPairs.find((c) => c.algo?.name === "ECDH");
  assert.ok(ecdhCall, "pairing must generate an ephemeral ECDH key pair");
  assert.equal(ecdhCall.extractable, false, "ephemeral ECDH generateKey must pass extractable=false");
  assert.equal(ecdhCall.kp.privateKey.extractable, false, "ephemeral ECDH privateKey must not be extractable");
  assert.equal(ecdhCall.kp.publicKey.extractable, true, "ephemeral ECDH publicKey remains exportable");
});

test("AUDIT-2026-SEC-03: wechat_archive.js uses rel='noopener noreferrer' and v233.js strips PUA sentinels in /btw preview", () => {
  const wxSrc = readWeb("js", "wechat_archive.js");
  assert.doesNotMatch(wxSrc, /target="_blank"\s+rel="noopener"(?!\s*noreferrer)/, "external file link must include noreferrer");
  assert.match(wxSrc, /target="_blank"\s+rel="noopener noreferrer"/);

  const v233Src = readWeb("js", "v233.js");
  assert.match(v233Src, /normalizeCompactPreviewMarkdown\(raw\)\.replace\(\/\[\\uE020\\uE021\]\/g,\s*""\)/);
});

test("AUDIT-2026-BUG-01: ErrorDiagnostics.diagnose handles Gemini API key errors without ReferenceError", () => {
  const diagSrc = readWeb("js", "error_diagnostics.js");
  const ctx = {
    window: { location: { origin: "https://gw.example.com", host: "gw.example.com" } },
    navigator: { onLine: true },
    document: { addEventListener() {}, getElementById: () => null },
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
    Error,
    console,
  };
  ctx.window.document = ctx.document;
  ctx.globalThis = ctx;
  vm.createContext(ctx);
  vm.runInContext(diagSrc, ctx, { filename: "web/js/error_diagnostics.js" });

  const d1 = ctx.window.ErrorDiagnostics.diagnose({ rawMessage: "API_KEY_INVALID: generativelanguage.googleapis.com rejected key" });
  assert.equal(d1.category, "api_key_error");
  assert.ok(d1.summary.includes("API_KEY_INVALID"));

  const d2 = ctx.window.ErrorDiagnostics.diagnose({ mgyError: "gemini_api_key_error", rawMessage: "" });
  assert.equal(d2.category, "api_key_error");
  assert.ok(d2.summary.length > 0);
});

test("AUDIT-2026-BUG-02 & PERF-03: nav archive unarchive count has no double-decrement, rolls back on error, and has no duplicate PTR prefetch", async () => {
  const nav04Src = readWeb("js", "nav", "04-delegation-drag-gestures.js");

  // 1. Verify initPullToRefresh no longer attaches duplicate pointerdown/pointerover prefetch listeners
  const ptrSlice = nav04Src.slice(nav04Src.indexOf("function initPullToRefresh()"), nav04Src.indexOf("const M_RAW_W"));
  assert.equal(ptrSlice.includes("prefetchConversationOnIntent"), false, "initPullToRefresh must not duplicate intent-prefetch listeners");

  // 2. Behavioral test of toggleArchiveConversation + Archived Modal unarchive count & rollback
  let rpcShouldFail = false;
  const archivedModalClicks = [];
  const makeFakeEl = () => ({
    innerHTML: "",
    textContent: "",
    value: "",
    classList: { add() {}, remove() {}, contains: () => false },
    querySelector: () => null,
    querySelectorAll: (sel) => {
      if (sel === "[data-arch-unarchive]") {
        return [{
          getAttribute: () => "cid-1",
          addEventListener: (ev, fn) => { if (ev === "click") archivedModalClicks.push(fn); },
        }];
      }
      return [];
    },
  });
  const modalEl = {
    classList: { add() {}, remove() {}, contains: () => false },
    querySelectorAll: () => [],
    querySelector: (sel) => {
      if (sel === ".mgy-archived-search") return { value: "" };
      if (sel === ".mgy-archived-modal-title") return { textContent: "" };
      if (sel === ".mgy-archived-list") return makeFakeEl();
      return null;
    },
  };

  const navSlice = nav04Src.slice(
    nav04Src.indexOf("function renderArchivedConversationsModalBody()"),
    nav04Src.indexOf("function closeDeleteActionSheet()")
  );
  const ctx = {
    window: {},
    document: { getElementById: (id) => (id === "mgy-archived-modal" ? modalEl : null) },
    archivedProjectsState: { tab: "conversations" },
    serverArchivedCount: 3,
    archivedPageState: {
      items: [
        { id: "cid-1", summary: "One", annotations: { archived: true } },
        { id: "cid-2", summary: "Two", annotations: { archived: true } },
        { id: "cid-3", summary: "Three", annotations: { archived: true } },
      ],
      total: 3,
      loading: false,
      hasMore: false,
      completedQuery: "",
    },
    currentTrajectories: {},
    lastReturnedCascadeId: "",
    syncReturnedConversationCard() {},
    closeOtherCards() {},
    renderConversationList() {},
    formatConversationTitle: (_a, s) => s || "Untitled",
    formatRelativeTime: () => "1m",
    isSubagentSummary: () => false,
    escapeHtml: (s) => String(s ?? ""),
    showToast() {},
    navigateTo() {},
    loadArchivedConversationsPage: async () => {},
    rpc: async () => {
      if (rpcShouldFail) throw new Error("network down");
      return { ok: true };
    },
    Object,
    Array,
    Math,
    String,
    Number,
    Boolean,
    console: { error() {}, warn() {}, log() {} },
  };
  vm.createContext(ctx);
  vm.runInContext(navSlice, ctx, { filename: "web/js/nav/04-delegation-drag-gestures.js#archive" });

  // Render modal and click unarchive once -> count must drop from 3 to 2 (NOT 1!)
  ctx.renderArchivedConversationsModalBody();
  assert.equal(archivedModalClicks.length, 1);
  await archivedModalClicks[0]({ stopPropagation() {} });
  assert.equal(ctx.serverArchivedCount, 2, "unarchiving 1 item must decrement serverArchivedCount by 1, not 2");
  assert.equal(ctx.archivedPageState.total, 2, "unarchiving 1 item must decrement archivedPageState.total by 1");
  assert.equal(ctx.archivedPageState.items.length, 2);
  assert.ok(ctx.currentTrajectories["cid-1"], "unarchived item should be restored into currentTrajectories");

  // Archive failure must roll back serverArchivedCount, archivedPageState.items/total, and currentTrajectories
  rpcShouldFail = true;
  const okArch = await ctx.toggleArchiveConversation("cid-1", true);
  assert.equal(okArch, false);
  assert.equal(ctx.serverArchivedCount, 2, "failed archive must roll back serverArchivedCount");
  assert.equal(ctx.archivedPageState.total, 2, "failed archive must roll back archivedPageState.total");
  assert.equal(ctx.archivedPageState.items.length, 2, "failed archive must roll back archivedPageState.items");
  assert.ok(ctx.currentTrajectories["cid-1"] && ctx.currentTrajectories["cid-1"].annotations.archived === false, "failed archive must restore original trajectory");

  // Unarchive failure must also roll back cleanly
  const okUnarch = await ctx.toggleArchiveConversation("cid-2", false);
  assert.equal(okUnarch, false);
  assert.equal(ctx.serverArchivedCount, 2, "failed unarchive must roll back serverArchivedCount");
  assert.equal(ctx.archivedPageState.total, 2, "failed unarchive must roll back archivedPageState.total");
  assert.equal(ctx.archivedPageState.items.length, 2, "failed unarchive must restore item in archivedPageState.items");
  assert.equal(ctx.currentTrajectories["cid-2"], undefined, "failed unarchive must not leave item in currentTrajectories");
});

test("AUDIT-2026-BUG-03 & PERF-01: swarm.js blocks cross-conversation translation DOM bleed, uses cached markdown + render sig dedup, and guards speedBtn replay timer", async () => {
  const swarmSrc = readWeb("js", "swarm.js");
  let cachedMdCalls = 0;
  let rawMdCalls = 0;
  let boardInnerHtmlWrites = 0;
  const fetchQueue = [];
  const intervals = new Map();
  let nextIntervalId = 1;

  const modalClasses = new Set();
  const modalEl = {
    id: "swarm-modal",
    classList: {
      add: (c) => modalClasses.add(c),
      remove: (c) => modalClasses.delete(c),
      contains: (c) => modalClasses.has(c),
    },
  };
  let boardMsgEl = { innerHTML: "SWARM-B-ORIGINAL", isConnected: true };
  let lastBoardSig = null;
  const bodyContainer = {
    _html: "",
    get innerHTML() { return this._html; },
    set innerHTML(v) {
      boardInnerHtmlWrites++;
      this._html = String(v);
      const m = this._html.match(/data-board-sig="([^"]+)"/);
      lastBoardSig = m ? m[1].replace(/&quot;/g, '"').replace(/&amp;/g, "&") : null;
    },
    querySelector(sel) {
      if (sel === ".swarm-board-container" && lastBoardSig !== null) {
        return { getAttribute: (k) => (k === "data-board-sig" ? lastBoardSig : null) };
      }
      if (sel === '.swarm-msg-text[data-swarm-seq="1"]') {
        return boardMsgEl;
      }
      return null;
    },
    querySelectorAll: () => [],
  };

  let trActive = false;
  const ctx = {
    window: {},
    document: {
      visibilityState: "visible",
      getElementById: (id) => {
        if (id === "swarm-modal") return modalEl;
        if (id === "swarm-modal-body") return bodyContainer;
        return null;
      },
      querySelectorAll: () => [],
      addEventListener() {},
      createElement: () => ({ id: "", className: "", innerHTML: "", addEventListener() {}, querySelectorAll: () => [] }),
      body: { appendChild() {} },
    },
    AIAssist: {
      isSwarmTranslateActive: () => trActive,
      getTargetLangTag: () => "zh",
      needsStepDetailTranslation: () => true,
    },
    getCachedMarkdown(s) {
      cachedMdCalls++;
      return `<p>${s}</p>`;
    },
    renderMarkdown(s) {
      rawMdCalls++;
      return `<p>${s}</p>`;
    },
    escapeHtml: (s) => String(s ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;"),
    fetch: (url, opts) => new Promise((resolve) => fetchQueue.push({ url, opts, resolve })),
    setInterval(fn, ms) {
      const id = nextIntervalId++;
      intervals.set(id, { fn, ms });
      return id;
    },
    clearInterval(id) { intervals.delete(id); },
    setTimeout: () => 0,
    clearTimeout() {},
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Date,
    Math,
    JSON,
    Promise,
    console,
  };
  ctx.window = ctx;
  ctx.window.addEventListener = () => {};
  vm.createContext(ctx);
  vm.runInContext(swarmSrc, ctx, { filename: "web/js/swarm.js" });

  const snapA = {
    title: "Swarm A",
    members: [{ name: "a", state: "working" }],
    messages: [{ seq: 1, agent: "a", text: "Hello from swarm A" }],
    hasMoreBefore: false,
  };
  assert.match(swarmSrc, /function renderBoardMessageHtml[\s\S]{0,160}typeof getCachedMarkdown === "function"/, "renderBoardMessageHtml must prefer getCachedMarkdown");
  assert.match(swarmSrc, /if \(reqCascadeId !== activeCascadeId\) break;/, "translation loop must abort when activeCascadeId changes");
  assert.match(swarmSrc, /function swarmBoardFailSet\(/, "swarmBoardFailedUntil must use bounded eviction helper");
  assert.match(swarmSrc, /const startReplayLoop = \(\) => \{[\s\S]{0,260}!modalEl \|\| modalEl\.classList\.contains\("hidden"\)[\s\S]{0,160}swarmSnapshot\?\.messages\?\.length/, "replay loop shared by playBtn and speedBtn must check hidden modal and live message length");

  // Also test behavioral cross-conversation translation isolation directly
  trActive = true;
  // Pull translateSwarmBoardMessagesAsync + renderBoardTab into an isolated check via render loop
  const boardSubCtx = {
    ...ctx,
    activeCascadeId: "swarm-A",
    swarmSnapshot: snapA,
    loadingEarlier: false,
    SWARM_TR_CACHE_MAX: 600,
    SWARM_TR_FAIL_BACKOFF_MS: 300000,
    swarmBoardTrCache: new Map(),
    swarmBoardTrInFlight: new Set(),
    swarmBoardFailedUntil: new Map(),
    extractBoardTargets: () => [],
    stripLeadingMentions: (s) => s,
    formatTime: () => "12:00",
    loadEarlierMessages: () => {},
  };
  const boardFnStart = swarmSrc.indexOf("function highlightSwarmMentionsInHtml");
  const boardFnEnd = swarmSrc.indexOf("function renderMembersTab");
  vm.createContext(boardSubCtx);
  vm.runInContext(swarmSrc.slice(boardFnStart, boardFnEnd), boardSubCtx, { filename: "web/js/swarm.js#board" });

  // First render on swarm-A triggers getCachedMarkdown and starts translation fetch
  cachedMdCalls = 0;
  rawMdCalls = 0;
  boardInnerHtmlWrites = 0;
  fetchQueue.length = 0;
  boardSubCtx.renderBoardTab(bodyContainer);
  assert.equal(boardInnerHtmlWrites, 1);
  assert.equal(cachedMdCalls, 1, "must use getCachedMarkdown");
  assert.equal(rawMdCalls, 0, "must not bypass markdown cache");
  assert.equal(fetchQueue.length, 1, "translation fetch started for swarm-A");

  // Second identical poll skips innerHTML rebuild (0 new writes, 0 new markdown parses)
  boardSubCtx.renderBoardTab(bodyContainer);
  assert.equal(boardInnerHtmlWrites, 1, "identical board poll must skip innerHTML rebuild");
  assert.equal(cachedMdCalls, 1, "identical board poll must not re-parse markdown");

  // Switch to swarm-B BEFORE swarm-A translation resolves -> swarm-B's seq=1 DOM must NOT be overwritten
  boardSubCtx.activeCascadeId = "swarm-B";
  boardMsgEl.innerHTML = "SWARM-B-ORIGINAL";
  fetchQueue[0].resolve({
    ok: true,
    json: async () => ({ translations: { ln_0: "来自蜂群A的翻译" } }),
  });
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  assert.equal(boardMsgEl.innerHTML, "SWARM-B-ORIGINAL", "stale swarm-A translation must never overwrite swarm-B seq=1 DOM");

  // Duplicate-body swarm messages (seq 5 & seq 6 both "ACK task done"): single translate populates BOTH DOM nodes under data-board-sig skip
  const dupEls = new Map([
    ["5", { innerHTML: "ACK task done", isConnected: true, attrs: new Map(), setAttribute(k, v) { this.attrs.set(k, v); }, getAttribute(k) { return this.attrs.get(k) ?? null; } }],
    ["6", { innerHTML: "ACK task done", isConnected: true, attrs: new Map(), setAttribute(k, v) { this.attrs.set(k, v); }, getAttribute(k) { return this.attrs.get(k) ?? null; } }],
  ]);
  let dupSig = null;
  let dupWrites = 0;
  const dupContainer = {
    _html: "",
    get innerHTML() { return this._html; },
    set innerHTML(v) {
      dupWrites++;
      this._html = String(v);
      const m = this._html.match(/data-board-sig="([^"]+)"/);
      dupSig = m ? m[1].replace(/&quot;/g, '"').replace(/&amp;/g, "&") : null;
    },
    querySelector(sel) {
      if (sel === ".swarm-board-container" && dupSig !== null) {
        return { getAttribute: (k) => (k === "data-board-sig" ? dupSig : null) };
      }
      const sm = sel.match(/data-swarm-seq="(\d+)"/);
      return sm ? (dupEls.get(sm[1]) || null) : null;
    },
    querySelectorAll: () => [],
  };
  fetchQueue.length = 0;
  boardSubCtx.activeCascadeId = "swarm-DUP";
  boardSubCtx.swarmSnapshot = {
    title: "Swarm DUP",
    members: [{ name: "a", state: "working" }],
    messages: [
      { seq: 5, agent: "a", text: "ACK task done" },
      { seq: 6, agent: "b", text: "ACK task done" },
    ],
    hasMoreBefore: false,
  };
  boardSubCtx.renderBoardTab(dupContainer);
  assert.equal(dupWrites, 1);
  assert.equal(fetchQueue.length, 1, "identical-body messages must issue only 1 translation fetch");
  fetchQueue[0].resolve({
    ok: true,
    json: async () => ({ translations: { ln_0: "确认任务完成" } }),
  });
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  assert.ok(dupEls.get("5").innerHTML.includes("确认任务完成"), "first duplicate-body message seq=5 must be translated");
  assert.ok(dupEls.get("6").innerHTML.includes("确认任务完成"), "second duplicate-body message seq=6 must also be translated");
  // Next poll skips innerHTML rebuild while keeping both translated
  boardSubCtx.renderBoardTab(dupContainer);
  assert.equal(dupWrites, 1);
});

test("AUDIT-2026-BUG-04: GuestShareHost clears stale bar immediately on cascade switch & fixes double-click copy; share_guest handles 401 on question submit", async () => {
  // 1. GuestShareHost
  const gshSrc = readWeb("js", "guest_share_host.js");
  const barClasses = new Set(["hidden"]);
  const timers = [];
  let copyBtnText = "复制链接";
  const barEl = {
    id: "mgy-guest-share-bar",
    _className: "mgy-share-bar hidden",
    get className() { return this._className; },
    set className(v) {
      this._className = String(v);
      barClasses.clear();
      this._className.split(/\s+/).filter(Boolean).forEach((c) => barClasses.add(c));
    },
    innerHTML: "",
    onclick: null,
    classList: {
      add: (...c) => c.forEach((x) => barClasses.add(x)),
      remove: (...c) => c.forEach((x) => barClasses.delete(x)),
      contains: (c) => barClasses.has(c),
    },
    querySelectorAll: () => [],
  };
  const fetchQueue = [];
  const intervals = new Map();
  let nextIid = 1;
  const gshCtx = {
    window: {},
    activeCascadeId: "cid-A",
    document: {
      head: { appendChild() {} },
      body: { appendChild() {} },
      getElementById: (id) => (id === "mgy-guest-share-bar" ? barEl : null),
      createElement: () => ({ id: "", textContent: "", innerHTML: "", className: "", addEventListener() {}, remove() {}, querySelectorAll: () => [] }),
      querySelector: () => null,
      querySelectorAll: () => [],
    },
    setInterval(fn, ms) { const id = nextIid++; intervals.set(id, fn); return id; },
    clearInterval(id) { intervals.delete(id); },
    setTimeout(fn, ms) { const entry = { fn, ms, cleared: false }; timers.push(entry); return timers.length; },
    clearTimeout(id) { if (timers[id - 1]) timers[id - 1].cleared = true; },
    fetch: () => new Promise((resolve) => fetchQueue.push(resolve)),
    copyTextToClipboard: async () => true,
    showToast() {},
    Map,
    Set,
    JSON,
    console,
    t: (s) => s,
  };
  gshCtx.window = gshCtx;
  vm.createContext(gshCtx);
  vm.runInContext(gshSrc, gshCtx, { filename: "web/js/guest_share_host.js" });

  gshCtx.GuestShareHost.onStreamUpdate({
    cascadeId: "cid-A",
    guestShare: { shareId: "sh-1", cascadeId: "cid-A", status: "active", mode: "collaborate", shareUrl: "https://example.com/s", remainingSeconds: 600 },
  });
  assert.equal(barEl.classList.contains("hidden"), false);
  assert.equal(intervals.size, 1);

  // Double-click copy button before 1.5s timer fires -> final restored label must be "复制链接", not "✓ 已复制"
  const fakeCopyBtn = {
    getAttribute: (k) => (k === "data-share-act" ? "copy" : null),
    get textContent() { return copyBtnText; },
    set textContent(v) { copyBtnText = v; },
  };
  await barEl.onclick({ target: { closest: () => fakeCopyBtn } });
  assert.equal(copyBtnText, "✓ 已复制");
  await barEl.onclick({ target: { closest: () => fakeCopyBtn } });
  assert.equal(copyBtnText, "✓ 已复制");
  const lastCopyTimer = timers.at(-1);
  assert.ok(lastCopyTimer && !lastCopyTimer.cleared);
  lastCopyTimer.fn();
  assert.equal(copyBtnText, "复制链接", "rapid double-click copy must still restore original label");

  // Switch to cid-B and call refreshForCascade("cid-B") while fetch is slow/failing -> cid-A bar must hide immediately
  gshCtx.activeCascadeId = "cid-B";
  const refP = gshCtx.GuestShareHost.refreshForCascade("cid-B");
  assert.equal(barEl.classList.contains("hidden"), true, "refreshForCascade must immediately clear previous cascade's bar before fetch settles");
  assert.equal(intervals.size, 0, "refreshForCascade must stop previous cascade's countdown immediately");
  fetchQueue[0]({ ok: false, status: 500, json: async () => ({}) });
  await refP;
  assert.equal(barEl.classList.contains("hidden"), true);

  // 2. share_guest.js handles HTTP 401 on question submit
  const guestSrc = readWeb("js", "share_guest.js");
  assert.match(guestSrc, /else if \(res\.status === 410\) \{\s*enterExpiredState\(\);\s*\} else if \(res\.status === 401\) \{\s*enterRevokedState\(\);/);
});

test("AUDIT-2026-BUG-05: phase4.js releases old browser session with previous cascadeId and drops stale marketplace/SSH fetches", async () => {
  const phase4Src = readWeb("js", "phase4.js");
  const fetchCalls = [];
  const pending = [];
  const elems = new Map();
  const makeEl = (id) => ({
    id,
    innerHTML: "",
    textContent: "",
    isConnected: true,
    classList: { add() {}, remove() {}, contains: () => false },
    addEventListener() {},
    querySelector: () => null,
    querySelectorAll: () => [],
  });
  ["p4-mkt-list", "p4-ssh-list"].forEach((id) => elems.set(id, makeEl(id)));

  const ctx = {
    window: { addEventListener: () => {} },
    document: {
      visibilityState: "visible",
      getElementById: (id) => elems.get(id) || null,
      createElement: (tag) => makeEl(tag),
      addEventListener: () => {},
    },
    location: { origin: "http://127.0.0.1:9800", host: "127.0.0.1:9800", protocol: "http:" },
    fetch: (url, init) => {
      fetchCalls.push({ url, init });
      if (String(url).startsWith("/gateway/marketplace/")) {
        return new Promise((resolve) => pending.push({ url, resolve }));
      }
      return Promise.resolve({ ok: true, json: async () => ({ tabs: [] }) });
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
  vm.createContext(ctx);
  vm.runInContext(phase4Src, ctx, { filename: "web/js/phase4.js" });

  // 1. openBrowserTab switching from cid-A to cid-B must release old session with cid-A
  const p4 = ctx.window.Phase4;
  p4._bv.open = true;
  p4._bv.cascadeId = "cid-A";
  p4._bv.sessionId = "sess-A";
  p4._bv.tabId = "tab-A";
  p4._bv.controlToken = "ctrl-A";
  await p4.openBrowserTab("tab-B", "", "cid-B");

  const relCall = fetchCalls.find((c) => c.url === "/gateway/browser/release");
  assert.ok(relCall, "expected /gateway/browser/release call");
  assert.equal(JSON.parse(relCall.init.body).cascadeId, "cid-A", "must release old session with PREVIOUS cascadeId cid-A, not new cid-B");

  // 2. renderMarketplaceSection drops slow featured response when superseded by faster search
  const mktContainer = makeEl("mkt-box");
  let searchClickFn = null;
  elems.set("p4-mkt-go", { addEventListener: (_e, fn) => { searchClickFn = fn; } });
  elems.set("p4-mkt-q", { value: "git", addEventListener() {} });
  p4.renderMarketplaceSection(mktContainer, new Set(), () => {});
  assert.equal(pending.length, 1);
  assert.equal(pending[0].url, "/gateway/marketplace/featured");

  searchClickFn();
  assert.equal(pending.length, 2);
  assert.match(pending[1].url, /\/gateway\/marketplace\/search\?q=git/);

  pending[1].resolve({ ok: true, status: 200, json: async () => ({ items: [{ id: "git-helper", name: "GitHelper" }] }) });
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  assert.ok(elems.get("p4-mkt-list").innerHTML.includes("GitHelper"));

  pending[0].resolve({ ok: true, status: 200, json: async () => ({ items: [{ id: "stale-feat", name: "StaleFeatured" }] }) });
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  assert.ok(elems.get("p4-mkt-list").innerHTML.includes("GitHelper"));
  assert.equal(elems.get("p4-mkt-list").innerHTML.includes("StaleFeatured"), false, "stale featured fetch must not overwrite search results");

  // 3. renderRemoteSshSection catch & renderCloudRemoteExtras ignore superseded/rejected renders
  const sshPending = [];
  let cloudExtrasCalls = 0;
  p4.renderCloudRemoteExtras = () => { cloudExtrasCalls++; };
  const origFetch = ctx.fetch;
  ctx.fetch = (url) => {
    if (url === "/gateway/remotes") {
      return new Promise((resolve, reject) => sshPending.push({ resolve, reject }));
    }
    return origFetch(url);
  };
  const sshContainer = makeEl("ssh-box");
  const pSsh1 = p4.renderRemoteSshSection(sshContainer);
  const pSsh2 = p4.renderRemoteSshSection(sshContainer);
  assert.equal(sshPending.length, 2);
  sshPending[1].resolve({ ok: true, status: 200, json: async () => ({ remotes: [{ remoteId: "r2", name: "FreshHost" }], connected: [] }) });
  await pSsh2;
  assert.ok(elems.get("p4-ssh-list").innerHTML.includes("FreshHost"));
  assert.equal(cloudExtrasCalls, 1);

  // Reject stale render #1 -> must NOT overwrite FreshHost or trigger a second renderCloudRemoteExtras
  sshPending[0].reject(new Error("stale ssh timeout"));
  await pSsh1;
  assert.ok(elems.get("p4-ssh-list").innerHTML.includes("FreshHost"), "stale rejected SSH fetch must not overwrite fresh list");
  assert.equal(elems.get("p4-ssh-list").innerHTML.includes("stale ssh timeout"), false);
  assert.equal(cloudExtrasCalls, 1, "stale rejected SSH render must not invoke renderCloudRemoteExtras");

  // 4. When /gateway/remotes returns unsupported:true, hide SSH section, mark remotes unavailable, and still render cloud extras
  let markedUnavail = [];
  ctx.GATEWAY_FEATURE = { REMOTES: "remotes" };
  ctx.isFeatureAvailable = (id) => !markedUnavail.includes(id);
  ctx.markFeatureUnavailable = (id) => { markedUnavail.push(id); };
  let remoteFetchCount = 0;
  ctx.fetch = async (url) => {
    if (url === "/gateway/remotes") {
      remoteFetchCount++;
      return { ok: true, status: 200, json: async () => ({ ok: true, supported: false, unsupported: true, remotes: [], connected: [] }) };
    }
    return origFetch(url);
  };
  await p4.renderRemoteSshSection(sshContainer);
  assert.equal(remoteFetchCount, 1);
  assert.deepEqual(markedUnavail, ["remotes"]);
  assert.equal(sshContainer.innerHTML, "");
  assert.equal(cloudExtrasCalls, 2, "unsupported SSH response must still render cloud extras");

  // Subsequent render must skip /gateway/remotes completely while still rendering cloud extras
  await p4.renderRemoteSshSection(sshContainer);
  assert.equal(remoteFetchCount, 1, "cached unavailable remotes must skip /gateway/remotes fetch");
  assert.equal(cloudExtrasCalls, 3);
});

test("AUDIT-2026-BUG-06: fnv1aHash uses exact 32-bit Math.imul, changes.js guards stale loadingMore, and git.js guards worktree actions", async () => {
  // 1. Exact 32-bit FNV-1a verification
  const mediaCtx = makeBasicMediaCtx();
  const refFnv1a32 = (s) => {
    let h = 0x811c9dc5;
    for (let i = 0; i < s.length; i++) {
      h ^= s.charCodeAt(i);
      h = Math.imul(h, 0x01000193) >>> 0;
    }
    return `${s.length}:${h.toString(36)}:${s.slice(-16)}`;
  };
  for (const sample of ["hello", "antigravity-mobile-fnv1a-precision-check-1234567890", "x".repeat(200)]) {
    assert.equal(mediaCtx.fnv1aHash(sample), refFnv1a32(sample), `fnv1aHash mismatch for ${sample.slice(0, 20)}`);
  }

  // 2. changes.js loadMoreCascadeChanges: (a) switching away without reopening does not leave loadingMore stuck true;
  //    (b) superseding via openChangesSheet + new loadMoreCascadeChanges does not let stale fetch reset active loadingMore
  const changesSrc = readWeb("js", "changes.js");
  const fetchQueue = [];
  const chCtx = {
    window: {},
    document: { getElementById: () => ({ classList: { remove() {}, add() {}, toggle() {}, contains: () => false }, innerHTML: "", querySelectorAll: () => [] }) },
    activeCascadeId: "cid-A",
    showToast() {},
    fetch: (url) => new Promise((resolve) => fetchQueue.push({ url, resolve })),
    URLSearchParams,
    Map,
    Set,
    Array,
    Number,
    String,
    Boolean,
    console,
  };
  chCtx.window = chCtx;
  vm.createContext(chCtx);
  vm.runInContext(changesSrc, chCtx, { filename: "web/js/changes.js" });
  const chState = vm.runInContext("changesState", chCtx);

  // (a) Switch away without calling openChangesSheet -> loadingMore must reset to false
  chState.data = { files: [{ fileUri: "a.js" }], hasMore: true };
  const pAway = chCtx.loadMoreCascadeChanges();
  assert.equal(chState.loadingMore, true);
  chCtx.activeCascadeId = "cid-OTHER";
  fetchQueue[0].resolve({ ok: true, status: 200, headers: new Headers(), json: async () => ({ files: [{ fileUri: "a2.js" }] }) });
  await pAway;
  assert.equal(chState.loadingMore, false, "switching cascade without reopening sheet must not leave loadingMore stuck true");

  // (b) Real superseding via openChangesSheet() + loadMoreCascadeChanges() on cid-B
  fetchQueue.length = 0;
  chCtx.activeCascadeId = "cid-A";
  chState.data = { files: [{ fileUri: "a.js" }], hasMore: true };
  const pOld = chCtx.loadMoreCascadeChanges();
  assert.equal(chState.loadingMore, true);
  assert.equal(fetchQueue.length, 1);

  chCtx.activeCascadeId = "cid-B";
  const pOpenB = chCtx.openChangesSheet();
  assert.equal(fetchQueue.length, 2);
  fetchQueue[1].resolve({ ok: true, status: 200, headers: new Headers(), json: async () => ({ files: [{ fileUri: "b.js" }], hasMore: true }) });
  await pOpenB;
  const pNewB = chCtx.loadMoreCascadeChanges();
  assert.equal(chState.loadingMore, true);
  assert.equal(fetchQueue.length, 3);

  // Stale cid-A load-more resolves while cid-B load-more is still in flight -> must NOT clear cid-B loadingMore
  fetchQueue[0].resolve({ ok: true, status: 200, headers: new Headers(), json: async () => ({ files: [{ fileUri: "a2.js" }] }) });
  await pOld;
  assert.equal(chState.loadingMore, true, "stale loadMoreCascadeChanges from cid-A must not reset cid-B loadingMore");

  // Resolve cid-B load-more -> cleanly resets loadingMore to false
  fetchQueue[2].resolve({ ok: true, status: 200, headers: new Headers(), json: async () => ({ files: [{ fileUri: "b2.js" }], hasMore: false }) });
  await pNewB;
  assert.equal(chState.loadingMore, false);

  // 3. git.js runWorktreeCheckout & runWorktreeDelete abort when activeCascadeId switches during confirm
  const gitSrc = readWeb("js", "git.js");
  const postCalls = [];
  const gitCtx = {
    window: {
      MgyDialog: {
        confirm: async () => {
          gitCtx.activeCascadeId = "cid-OTHER";
          return true;
        },
      },
    },
    document: { getElementById: () => null },
    activeCascadeId: "cid-A",
    currentTrajectories: { "cid-A": { workspaceUris: ["file:///tmp/wt"] } },
    showToast() {},
    fetch: async (url) => { postCalls.push(url); return { ok: true, json: async () => ({}) }; },
    Map,
    Set,
    Array,
    String,
    Boolean,
    JSON,
    console,
  };
  gitCtx.window.document = gitCtx.document;
  vm.createContext(gitCtx);
  vm.runInContext(gitSrc, gitCtx, { filename: "web/js/git.js" });

  await gitCtx.runWorktreeCheckout();
  gitCtx.activeCascadeId = "cid-A";
  await gitCtx.runWorktreeDelete();
  assert.equal(postCalls.length, 0, "worktree checkout/delete must abort when activeCascadeId changed during confirmation");
});

test("AUDIT-2026-BUG-07: QueueManager race/rollback/JSON guards, copyTaskCommandEl double-click, and lazy loader failure retry", async () => {
  // 1. LocalQueueManager (06-queue-manager.js)
  const qSrc = readWeb("js", "chat", "06-queue-manager.js");
  const putResolvers = [];
  const ls = new Map([["agy_queue_cid-bad", '{"not":"array"}']]);
  const qCtx = {
    window: {},
    document: { getElementById: () => null, querySelectorAll: () => [] },
    localStorage: {
      getItem: (k) => ls.get(k) ?? null,
      setItem: (k, v) => ls.set(k, String(v)),
      removeItem: (k) => ls.delete(k),
    },
    activeCascadeId: "cid-1",
    currentTrajectories: {},
    activeModel: "m1",
    updateChatControls() {},
    escapeHtml: (s) => String(s ?? ""),
    markProgrammaticStreamScroll() {},
    fetch: (url, opts) => {
      if (url === "/gateway/queue-mode" && opts?.method === "PUT") {
        return new Promise((resolve) => putResolvers.push(resolve));
      }
      return Promise.resolve({ ok: false, status: 500, text: async () => "boom" });
    },
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Date,
    Math,
    JSON,
    Promise,
    Error,
    console,
  };
  qCtx.window = qCtx;
  vm.createContext(qCtx);
  vm.runInContext(qSrc, qCtx, { filename: "web/js/chat/06-queue-manager.js" });
  const qm = vm.runInContext("LocalQueueManager", qCtx);

  // Non-array corrupted JSON -> safe empty array
  qm.init("cid-bad");
  assert.equal(Array.isArray(qm.queue), true);
  assert.equal(qm.queue.length, 0);

  // Out-of-order selectQueueMode PUT: merge -> sequential -> merge, slow sequential arrives last -> stays merge
  qCtx.activeCascadeId = "cid-1";
  qm.queueMode = "merge";
  const pSeq = qm.selectQueueMode("sequential");
  const pMerge = qm.selectQueueMode("merge");
  assert.equal(putResolvers.length, 2);
  putResolvers[1]({ ok: true, json: async () => ({ mode: "merge" }) });
  await pMerge;
  putResolvers[0]({ ok: true, json: async () => ({ mode: "sequential" }) });
  await pSeq;
  assert.equal(qm.queueMode, "merge", "stale PUT response must not revert newer queue mode selection");

  // sendAllMergedNow rollback clears _cancelledClientIds for restored items
  qm.queue = [
    { id: "q1", text: "one", clientMessageId: "cm-1" },
    { id: "q2", text: "two", clientMessageId: "cm-2" },
  ];
  await qm.sendAllMergedNow();
  assert.equal(qm.queue.length, 2, "failed sendAllMergedNow restores queue");
  assert.equal(qm._cancelledClientIds?.has("cm-1"), false, "restored cm-1 must be removed from _cancelledClientIds");
  assert.equal(qm._cancelledClientIds?.has("cm-2"), false, "restored cm-2 must be removed from _cancelledClientIds");

  // 2. copyTaskCommandEl double-click & HTTP-LAN copyTextToClipboard fallback
  const tasksSrc = readWeb("js", "chat", "05-render-messages-and-tasks.js");
  const copyFnSrc = tasksSrc.slice(tasksSrc.indexOf("function copyTaskCommandEl"));
  const copyTimers = [];
  const copiedPayloads = [];
  const tCtx = {
    window: { copyTextToClipboard: async (s) => { copiedPayloads.push(s); return true; } },
    navigator: {},
    setTimeout: (fn, ms) => { copyTimers.push({ fn, ms, cleared: false }); return copyTimers.length; },
    clearTimeout: (id) => { if (copyTimers[id - 1]) copyTimers[id - 1].cleared = true; },
    Promise,
  };
  vm.createContext(tCtx);
  vm.runInContext(copyFnSrc, tCtx, { filename: "web/js/chat/05-render-messages-and-tasks.js#copy" });
  const cls = new Set();
  const cmdEl = {
    textContent: "npm test",
    dataset: {},
    getAttribute: (k) => (k === "data-cmd" ? "npm test" : null),
    classList: { add: (c) => cls.add(c), remove: (c) => cls.delete(c), contains: (c) => cls.has(c) },
  };
  tCtx.copyTaskCommandEl(cmdEl);
  await new Promise((r) => setImmediate(r));
  assert.equal(cmdEl.textContent, "✓ 已复制命令");
  tCtx.copyTaskCommandEl(cmdEl);
  await new Promise((r) => setImmediate(r));
  copyTimers.at(-1).fn();
  assert.equal(cmdEl.textContent, "npm test", "double-click must restore original command text");
  assert.deepEqual(copiedPayloads, ["npm test", "npm test"]);

  // 3. loadFileIconThemeIfNeeded retries after transient failure
  const media01Src = readWeb("js", "media", "01-latex-document-converter.js");
  const iconSlice = media01Src.slice(
    media01Src.indexOf("let fileIconTheme = null;"),
    media01Src.indexOf("const fileIconFallback =")
  );
  let iconAttempts = 0;
  const iCtx = {
    fetch: async () => {
      iconAttempts++;
      if (iconAttempts === 1) return { ok: false, status: 503, json: async () => ({}) };
      return { ok: true, status: 200, json: async () => ({ iconDefinitions: {} }) };
    },
    Promise,
    Error,
    console: { warn() {} },
  };
  vm.createContext(iCtx);
  vm.runInContext(iconSlice, iCtx, { filename: "web/js/media/01-latex-document-converter.js#icons" });
  assert.equal(await iCtx.loadFileIconThemeIfNeeded(), null);
  const second = await iCtx.loadFileIconThemeIfNeeded();
  assert.deepEqual(second, { iconDefinitions: {} }, "second call must retry after transient fetch failure");
  assert.equal(iconAttempts, 2);

  // 4. loadJsQR clears promise latch when onload completes without window.jsQR
  const scanSrc = readWeb("js", "scan.js");
  const scriptsAppended = [];
  const sCtx = {
    window: {},
    document: {
      createElement: () => ({ src: "", onload: null, onerror: null }),
      head: { appendChild: (s) => scriptsAppended.push(s) },
      getElementById: () => null,
      addEventListener() {},
    },
    navigator: {},
    Promise,
    Error,
    URL,
    console,
  };
  sCtx.window = sCtx;
  vm.createContext(sCtx);
  vm.runInContext(scanSrc, sCtx, { filename: "web/js/scan.js" });
  const pFail = sCtx.loadJsQR();
  scriptsAppended[0].onload();
  await assert.rejects(() => pFail, /加载失败/);
  const pRetry = sCtx.loadJsQR();
  assert.equal(scriptsAppended.length, 2, "must allow retrying jsQR script load after empty onload");
  sCtx.window.jsQR = () => null;
  scriptsAppended[1].onload();
  assert.equal(await pRetry, sCtx.window.jsQR);
});

test("AUDIT-2026-PERF-02: Dev preview element picker rAF-coalesces scroll/resize and voiceChatMessagesByCascade is bounded & cleared", () => {
  // 1. Element picker rAF coalescing & cleanup cancellation
  const p3Src = readWeb("js", "phase3.js");
  let rectReads = 0;
  const rafQueue = [];
  const cancelledRafs = [];
  const winListeners = {};
  const fakeWin = {
    requestAnimationFrame(fn) { rafQueue.push(fn); return rafQueue.length; },
    cancelAnimationFrame(id) { cancelledRafs.push(id); },
    addEventListener(ev, fn) { (winListeners[ev] ||= []).push(fn); },
    removeEventListener() {},
  };
  const fakeDoc = {
    documentElement: { appendChild() {} },
    createElement: () => ({ style: {}, setAttribute() {}, remove() {} }),
    addEventListener() {},
    removeEventListener() {},
  };
  const fakeFrame = { contentWindow: fakeWin, contentDocument: fakeDoc };
  const ctx = {
    window: { addEventListener() {} },
    document: {
      readyState: "loading",
      getElementById: (id) => (id === "sidecar-web-frame" ? fakeFrame : null),
      addEventListener() {},
      querySelectorAll: () => [],
    },
    location: { origin: "https://app.example.com", host: "app.example.com", protocol: "https:" },
    localStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    URL,
    URLSearchParams,
    Map,
    Set,
    console,
  };
  ctx.window = ctx;
  vm.createContext(ctx);
  vm.runInContext(p3Src, ctx, { filename: "web/js/phase3.js#picker-raf" });

  const p3 = ctx.window.Phase3;
  p3._elPicker.active = true;
  p3._elPicker.isDevPreview = true;
  p3._attachDevPreviewPickerToFrame();
  p3._elPicker.selectedEl = {
    isConnected: true,
    tagName: "DIV",
    id: "hero",
    className: "",
    getBoundingClientRect: () => { rectReads++; return { top: 10, left: 20, width: 100, height: 40 }; },
  };

  // Fire 10 consecutive scroll/resize events in one frame -> only 1 rAF scheduled, 0 synchronous layout reads
  for (let i = 0; i < 10; i++) {
    winListeners.scroll[0]();
    winListeners.resize[0]();
  }
  assert.equal(rectReads, 0, "scroll/resize must not synchronously read getBoundingClientRect");
  assert.equal(rafQueue.length, 1, "multiple scroll/resize events must coalesce into a single rAF");
  rafQueue[0]();
  assert.equal(rectReads, 1, "rAF tick performs a single layout measurement");

  // Schedule another rAF then run cleanup -> pending rAF must be cancelled
  winListeners.scroll[0]();
  assert.equal(rafQueue.length, 2);
  p3._elPicker.cleanup();
  assert.deepEqual(cancelledRafs, [2], "cleanup must cancel pending overlay rAF");

  // 2. voiceChatMessagesByCascade LRU cap (64) and clearChatMemoryCaches cleanup
  const chat08 = readWeb("js", "chat", "08-context-audit-and-voice.js");
  const chat03 = readWeb("js", "chat", "03-timestamps-and-tool-steps.js");
  assert.match(chat03, /voiceChatMessagesByCascade\?\.clear/);

  const voiceSlice = chat08.slice(
    chat08.indexOf("const voiceChatMessagesByCascade = new Map();"),
    chat08.indexOf("function rerenderCurrentWebVoiceView()")
  );
  const vCtx = { Map, Array };
  vm.createContext(vCtx);
  vm.runInContext(voiceSlice, vCtx, { filename: "web/js/chat/08-context-audit-and-voice.js#cache" });
  for (let i = 0; i < 80; i++) {
    vCtx.syncVoiceChatMessagesFromServer(`cid-${i}`, [{ id: `v-${i}`, text: "hi", voiceChat: { startedAt: "2026-01-01" } }]);
  }
  const map = vm.runInContext("voiceChatMessagesByCascade", vCtx);
  assert.equal(map.size, 64, "voiceChatMessagesByCascade must be bounded to 64 cascades");
  assert.equal(map.has("cid-0"), false, "oldest cascade must be evicted");
  assert.equal(map.has("cid-79"), true, "newest cascade must be retained");
});
