import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { fileURLToPath } from "node:url";
import { readBundledAsset } from "./test_asset_loader.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

function readWeb(...parts) {
  return readBundledAsset(path.join(__dirname, ...parts));
}

function createMediaContext() {
  const ctx = {
    window: {},
    document: {
      createElement: () => ({ style: {}, setAttribute() {}, querySelectorAll: () => [] }),
      querySelectorAll: () => [],
      getElementById: () => null,
    },
    location: { origin: "https://app.example.com", host: "app.example.com", href: "https://app.example.com/" },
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
    t: (s) => s,
    subagentDisplayName: (s) => s?.typeName || "sub",
    escapeHtml: (s) =>
      String(s ?? "")
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;")
        .replace(/'/g, "&#039;"),
    setTimeout: () => 0,
    clearTimeout: () => {},
    fetch: async () => ({ ok: false, status: 404, json: async () => ({}) }),
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;
  vm.createContext(ctx);
  vm.runInContext(readWeb("js", "media.js"), ctx, { filename: "web/js/media.js" });
  return ctx;
}

test("SWARM-SEC-01: SVG CSS sanitizer defeats multi-pass hex escapes, line continuations, and CSS Nesting breakout", () => {
  const ctx = createMediaContext();

  // 1. Double-escaped CSS function names & line continuations must be decoded to fixed point and neutralized
  const doubleEsc = ctx.sanitizeSvgStyleDeclarations(`g { background: \\5c 75 rl(https://evil.example/leak); }`);
  assert.ok(!doubleEsc.includes("evil.example"), `double-escaped url() leaked: ${doubleEsc}`);
  assert.ok(!/\\75/i.test(doubleEsc), `residual hex escape survived: ${doubleEsc}`);
  assert.ok(doubleEsc.includes("url(about:invalid#)"), `expected about:invalid# replacement, got: ${doubleEsc}`);

  const deepEsc = ctx.sanitizeSvgStyleDeclarations(
    `g { background: ${"\\5c ".repeat(20)}75 rl(https://evil.example/deep); }`
  );
  assert.ok(!deepEsc.includes("\\"), `deep backslash escape chain survived: ${deepEsc}`);

  const imgSetEsc = ctx.sanitizeSvgStyleDeclarations(
    `g { background-image: \\5c 69 mage-set(\\5c 75 rl("https://evil.example/a.png") 1x); }`
  );
  assert.ok(!imgSetEsc.includes("evil.example"), `double-escaped image-set leaked: ${imgSetEsc}`);

  const srcEsc = ctx.sanitizeSvgStyleDeclarations(
    `g { background-image: \\5c 73 rc("https://evil.example/src.png"); }`
  );
  assert.ok(!srcEsc.includes("evil.example"), `double-escaped src() leaked: ${srcEsc}`);

  const lineCont = ctx.sanitizeSvgStyleDeclarations(
    `g { background: u\\\nrl(https://evil.example/nl); }`
  );
  assert.ok(!lineCont.includes("evil.example"), `line-continuation url() leaked: ${lineCont}`);

  // Safe local fragment references still work
  const safeFrag = ctx.sanitizeSvgStyleDeclarations(`g { fill: url(#grad-1); }`);
  assert.ok(safeFrag.includes("url(#grad-1)"), `safe local #fragment url() broken: ${safeFrag}`);

  // 2. CSS Nesting breakout (:root:has(&) body { ... }) must be stripped from normal rules
  const nestedEscape = ctx.scopeSvgCssBlock(
    `g { :root:has(&) body { display: none !important; } }`,
    "mermaid-svg-42"
  );
  assert.ok(!nestedEscape.includes(":root:has"), `CSS Nesting breakout survived: ${nestedEscape}`);
  assert.ok(!nestedEscape.includes("display: none"), `nested declaration survived: ${nestedEscape}`);

  // Mixed flat declarations + nested breakout: keep safe flat declarations, drop nested rule
  const mixed = ctx.scopeSvgCssBlock(
    `g { fill: red; :root:has(&) .interaction-card { opacity: 0; } stroke: blue; }`,
    "mermaid-svg-42"
  );
  assert.ok(mixed.includes("#mermaid-svg-42 g"), `outer scoped rule missing: ${mixed}`);
  assert.ok(mixed.includes("fill: red;"), `flat declaration before nested block dropped: ${mixed}`);
  assert.ok(mixed.includes("stroke: blue;"), `flat declaration after nested block dropped: ${mixed}`);
  assert.ok(!mixed.includes(":root:has") && !mixed.includes(".interaction-card"), `nested selector survived: ${mixed}`);

  // Nested @media inside normal rule is also stripped
  const nestedMedia = ctx.scopeSvgCssBlock(
    `g { @media all { :root:has(&) body { visibility: hidden; } } }`,
    "mermaid-svg-42"
  );
  assert.ok(!nestedMedia.includes(":root:has") && !nestedMedia.includes("visibility"), `nested @media survived: ${nestedMedia}`);

  // Quoted braces inside CSS string and top-level @keyframes remain intact
  const quotedBraces = ctx.scopeSvgCssBlock(
    `g::after { content: "{safe}"; } @keyframes pulse { from { opacity: 0.4; } to { opacity: 1; } }`,
    "mermaid-svg-42"
  );
  assert.ok(quotedBraces.includes('content: "{safe}"'), `quoted braces should be preserved: ${quotedBraces}`);
  assert.ok(quotedBraces.includes("@keyframes pulse") && quotedBraces.includes("opacity: 1"), `@keyframes should be preserved: ${quotedBraces}`);
});

test("SWARM-SEC-02: renderInlineMarkdown strips PUA sentinels and never restores protectedHtmlBlocks inside HTML tags", () => {
  const ctx = createMediaContext();

  // Payload: sentinel inside link URL followed by bare local path (Step 5.5 calls stashHtmlBlock)
  const payload1 = `[click](https://example.com/\uE014HTML0\uE015) /tmp/demo.md`;
  const out1 = ctx.renderInlineMarkdown(payload1);
  assert.ok(!out1.includes("\uE014") && !out1.includes("\uE015"), `sentinel leaked in output: ${out1}`);
  const firstAnchorMatch = out1.match(/<a\b[^>]*>/);
  assert.ok(firstAnchorMatch, `expected anchor tag in: ${out1}`);
  assert.ok(
    firstAnchorMatch[0].includes('href="https://example.com/HTML0"'),
    `first anchor href must contain only literal text without injected HTML: ${firstAnchorMatch[0]}`
  );
  assert.ok(
    !firstAnchorMatch[0].includes("file-link") && !firstAnchorMatch[0].includes("data-md-url"),
    `second stashed HTML block leaked into first anchor tag: ${firstAnchorMatch[0]}`
  );

  // Payload: sentinel inside link URL followed by <agent-embed> (Step 5 calls stashHtmlBlock)
  const payload2 = `[click](https://example.com/\uE014HTML0\uE015) <agent-embed src="https://example.com/embed"></agent-embed>`;
  const out2 = ctx.renderInlineMarkdown(payload2);
  const anchor2 = out2.match(/<a\b[^>]*>/);
  assert.ok(anchor2 && !anchor2[0].includes("agent-embed-card"), `agent-embed HTML leaked into anchor attribute: ${anchor2?.[0]}`);

  // Payload: code sentinel in link URL alongside real inline code
  const payload3 = `[go](https://example.com/\uE010CODE0\uE011) \`realCode\``;
  const out3 = ctx.renderInlineMarkdown(payload3);
  assert.ok(!out3.includes("\uE010") && !out3.includes("\uE011"), `code sentinel leaked: ${out3}`);
  assert.ok(out3.includes('<code class="inline-code">realCode</code>'), `real inline code must still render: ${out3}`);
});

test("SWARM-SEC-03: sw.js bypasses /voice/* REST routes, /share shells, and upstream unversioned Desktop assets", () => {
  const swSrc = readWeb("sw.js");
  let fetchHandler = null;
  const selfObj = {
    location: { origin: "http://127.0.0.1:9800", protocol: "http:", hostname: "127.0.0.1" },
    addEventListener(type, fn) {
      if (type === "fetch") fetchHandler = fn;
    },
    skipWaiting() {},
    clients: { claim: () => Promise.resolve() },
    crypto: globalThis.crypto,
    navigator: { language: "en-US" },
  };
  const ctx = {
    self: selfObj,
    URL,
    URLSearchParams,
    Request,
    Response,
    Headers,
    Map,
    Set,
    TextEncoder,
    TextDecoder,
    indexedDB: { open: () => ({}) },
    caches: {
      open: async () => ({ match: async () => null, put: async () => {} }),
      keys: async () => [],
      delete: async () => true,
    },
    fetch: async () => new Response("ok", { status: 200 }),
    console,
    setTimeout: () => 0,
    clearTimeout: () => {},
    fetch: async () => ({ ok: false, status: 404, json: async () => ({}) }),
  };
  vm.createContext(ctx);
  vm.runInContext(swSrc, ctx, { filename: "web/sw.js" });
  assert.equal(typeof fetchHandler, "function", "sw.js must register fetch listener");

  const bypassPaths = [
    "/voice/chats",
    "/voice/health",
    "/voice/config.json",
    "/share",
    "/share.html",
    "/jetbox.css",
    "/compiled_tailwind.css",
    "/prism_bundle.js",
    "/diff_worker.js",
    "/audio_processor.js",
    "/workers/ts.worker.js",
    "/icon.png",
  ];
  for (const p of bypassPaths) {
    let responded = false;
    fetchHandler({
      request: {
        url: `http://127.0.0.1:9800${p}`,
        method: "GET",
        mode: p.startsWith("/share") ? "navigate" : "cors",
        headers: new Headers(),
      },
      respondWith() { responded = true; },
      waitUntil() {},
    });
    assert.equal(responded, false, `sw.js must pass ${p} straight through to network`);
  }
});

test("SWARM-SEC-04 & BUG: phase3 openSidecarSheet guards stale relay responses, escapes non-HTML responses, and openSubagentDetail allowlists raster image data URLs", async () => {
  const phase3Src = readWeb("js", "phase3.js");
  const elements = new Map();
  const makeEl = (id) => {
    const classes = new Set(["hidden"]);
    const el = {
      id,
      innerHTML: "",
      textContent: "",
      src: "",
      srcdoc: "",
      style: {},
      classList: {
        add: (...c) => c.forEach((x) => classes.add(x)),
        remove: (...c) => c.forEach((x) => classes.delete(x)),
        contains: (c) => classes.has(c),
        toggle: (c, f) => (f === undefined ? (classes.has(c) ? classes.delete(c) : classes.add(c)) : (f ? classes.add(c) : classes.delete(c))),
      },
      removeAttribute(name) { this[name] = ""; },
      addEventListener() {},
      querySelector: () => null,
      querySelectorAll: () => [],
      closest: () => null,
    };
    return el;
  };
  ["sheet-sidecar-web", "sidecar-web-title", "sidecar-web-frame", "sheet-subagent-detail", "subagent-detail-title", "subagent-detail-body", "btn-dev-preview-pick", "p3-el-picker-bar"].forEach(
    (id) => elements.set(id, makeEl(id))
  );

  const pendingFetches = [];
  const ctx = {
    window: {},
    activeCascadeId: "cid-1",
    document: {
      documentElement: { dir: "ltr" },
      body: { appendChild() {} },
      getElementById: (id) => elements.get(id) || null,
      createElement: (tag) => makeEl(tag),
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener() {},
    },
    location: { origin: "https://r-12345678.multigravity.app", host: "r-12345678.multigravity.app", protocol: "https:", href: "https://r-12345678.multigravity.app/" },
    localStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    URL,
    URLSearchParams,
    AbortController,
    Headers,
    Map,
    Set,
    Promise,
    JSON,
    console,
    addEventListener() {},
    removeEventListener() {},
    setTimeout,
    clearTimeout,
    t: (s) => s,
    subagentDisplayName: (s) => s?.typeName || "sub",
    escapeHtml: (s) =>
      String(s ?? "")
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;")
        .replace(/'/g, "&#39;"),
    __MGY_E2EE__: { isRelayOrigin: () => true },
    fetch: (url, opts) =>
      new Promise((resolve, reject) => {
        const entry = { url, opts, resolve, reject, aborted: false };
        if (opts?.signal) {
          opts.signal.addEventListener("abort", () => {
            entry.aborted = true;
            const err = new Error("Aborted");
            err.name = "AbortError";
            reject(err);
          });
        }
        pendingFetches.push(entry);
      }),
  };
  ctx.window = ctx;
  vm.createContext(ctx);
  vm.runInContext(phase3Src, ctx, { filename: "web/js/phase3.js" });
  pendingFetches.length = 0;

  // 1. Open dev-preview A (slow), then open dev-preview B (fast, non-HTML JSON)
  ctx.Phase3.openSidecarSheet("App A", "/gateway/dev-preview/3000/a");
  ctx.Phase3.openSidecarSheet("App B", "/gateway/dev-preview/3000/b");
  assert.equal(pendingFetches.length, 2);
  assert.equal(pendingFetches[0].aborted, true, "opening second dev-preview must abort previous fetch");

  pendingFetches[1].resolve({
    ok: true,
    status: 200,
    headers: new Headers({ "Content-Type": "application/json; charset=utf-8" }),
    text: async () => `{"html":"<img src=x onerror=alert(1)>"}`,
  });
  await new Promise((r) => setTimeout(r, 15));

  const frame = elements.get("sidecar-web-frame");
  assert.ok(frame.srcdoc.includes("<pre"), "non-HTML dev-preview response must render in <pre>");
  assert.ok(frame.srcdoc.includes("&lt;img src=x onerror=alert(1)&gt;"), "non-HTML response must be HTML-escaped");
  assert.ok(!frame.srcdoc.includes("<img src=x"), "raw HTML must not be injected for JSON content-type");

  // Resolve slow A (even if abort didn't fire) -> must not overwrite B
  pendingFetches[0].resolve({
    ok: true,
    status: 200,
    headers: new Headers({ "Content-Type": "text/html" }),
    text: async () => "<h1>STALE A</h1>",
  });
  await new Promise((r) => setTimeout(r, 15));
  assert.ok(!frame.srcdoc.includes("STALE A"), "stale dev-preview fetch A must not overwrite B");

  // 2. openSubagentDetail rejects non-raster data URL (e.g. data:image/svg+xml)
  const subPromise = ctx.Phase3.openSubagentDetail({ conversationId: "sub-1", typeName: "browser_subagent" });
  const subFetch = pendingFetches[pendingFetches.length - 1];
  subFetch.resolve({
    ok: true,
    status: 200,
    json: async () => ({
      url: "https://example.com",
      imageBase64: "data:image/svg+xml;base64,PHN2Zy8+",
    }),
  });
  await subPromise;
  const subBody = elements.get("subagent-detail-body");
  assert.ok(!subBody.innerHTML.includes("data:image/svg+xml"), "openSubagentDetail must reject SVG data URLs");

  // Raster PNG data URL is allowed
  const subPromise2 = ctx.Phase3.openSubagentDetail({ conversationId: "sub-2", typeName: "browser_subagent" });
  const subFetch2 = pendingFetches[pendingFetches.length - 1];
  subFetch2.resolve({
    ok: true,
    status: 200,
    json: async () => ({
      url: "https://example.com",
      imageBase64: "data:image/png;base64,iVBORw0KGgo=",
    }),
  });
  await subPromise2;
  assert.ok(subBody.innerHTML.includes("data:image/png;base64,iVBORw0KGgo="), "openSubagentDetail must allow raster PNG data URL");
});

test("SWARM-LIFE-01: CIRunsManager stops timer on cascade mismatch/reset, blocks cross-cascade mount, and drops stale refreshRun", async () => {
  const ciSrc = readWeb("js", "chat", "09-ci-workflow-card.js");
  const intervals = new Map();
  let nextIntervalId = 1;
  const appended = new Map();
  const makeNode = (id = "") => {
    const classes = new Set();
    const attrs = new Map();
    const listeners = {};
    const node = {
      id,
      className: "",
      innerHTML: "",
      textContent: "",
      children: [],
      parentNode: null,
      classList: {
        add: (...c) => c.forEach((x) => classes.add(x)),
        remove: (...c) => c.forEach((x) => classes.delete(x)),
        contains: (c) => classes.has(c),
        toggle: (c, f) => (f ? classes.add(c) : classes.delete(c)),
      },
      setAttribute: (k, v) => attrs.set(k, String(v)),
      getAttribute: (k) => attrs.get(k) ?? null,
      appendChild(ch) {
        ch.parentNode = this;
        this.children.push(ch);
        if (ch.id) appended.set(ch.id, ch);
        return ch;
      },
      insertBefore(ch) { return this.appendChild(ch); },
      remove() {
        if (this.parentNode) {
          this.parentNode.children = this.parentNode.children.filter((x) => x !== this);
        }
        if (this.id) appended.delete(this.id);
      },
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener(ev, fn) { (listeners[ev] ||= []).push(fn); },
      _fire(ev, arg) { (listeners[ev] || []).forEach((fn) => fn(arg)); },
    };
    return node;
  };
  const streamEl = makeNode("messages-stream");
  appended.set("messages-stream", streamEl);

  const fetchResolvers = [];
  const ctx = {
    window: {},
    activeCascadeId: "cid-A",
    document: {
      visibilityState: "visible",
      getElementById: (id) => appended.get(id) || null,
      createElement: () => makeNode(),
      addEventListener() {},
    },
    setInterval(fn, ms) {
      const id = nextIntervalId++;
      intervals.set(id, { fn, ms });
      return id;
    },
    clearInterval(id) {
      intervals.delete(id);
    },
    fetch: () => new Promise((resolve) => fetchResolvers.push(resolve)),
    Map,
    Set,
    Date,
    Number,
    Array,
    String,
    JSON,
    URL,
    console,
    t: (s) => s,
  };
  ctx.window = ctx;
  vm.createContext(ctx);
  vm.runInContext(ciSrc, ctx, { filename: "web/js/chat/09-ci-workflow-card.js" });

  // 1. Active CI run on cid-A mounts and starts 1s interval
  ctx.CIRunsManager.syncFromServer("cid-A", [
    { host: "github.com", owner: "acme", repo: "app", runId: 101, status: "in_progress", startedAt: new Date().toISOString() },
  ]);
  assert.equal(intervals.size, 1, "active run must start live timer");
  assert.ok(appended.has("mgy-ci-runs-container"), "CI run container must mount on active cid-A");

  // 2. Switching to cid-B without reset must still refuse mounting cid-A runs and stop timer
  ctx.activeCascadeId = "cid-B";
  ctx.CIRunsManager.mountInStream(streamEl);
  assert.equal(intervals.size, 0, "mismatched activeCascadeId must stop live timer");
  assert.equal(appended.has("mgy-ci-runs-container"), false, "stale cid-A CI runs must be removed on cid-B");

  // 3. Explicit reset() stops timer & drops stale in-flight refreshRun without repopulating cid-B
  ctx.activeCascadeId = "cid-A";
  const run102 = {
    host: "github.com",
    owner: "acme",
    repo: "app",
    runId: 102,
    status: "in_progress",
    url: "https://github.com/acme/app/actions/runs/102",
  };
  ctx.CIRunsManager.syncFromServer("cid-A", [run102]);
  assert.equal(intervals.size, 1);
  const triggerRefreshClick = (key) => {
    const container = appended.get("mgy-ci-runs-container");
    assert.ok(container, "expected mounted CI runs container");
    container._fire("click", {
      stopPropagation() {},
      target: {
        closest: (sel) => (sel === "[data-ci-action]" ? {
          getAttribute: (k) => (k === "data-ci-action" ? "refresh" : (k === "data-ci-key" ? key : null)),
        } : null),
      },
    });
  };
  const key102 = "github.com/acme/app#102";
  triggerRefreshClick(key102);
  assert.equal(fetchResolvers.length, 1, "refresh click must start fetch #1");

  // Switch to cid-B and reset before fetch #1 returns
  ctx.activeCascadeId = "cid-B";
  ctx.CIRunsManager.reset();
  assert.equal(intervals.size, 0, "reset() must stop 1s live timer");
  assert.equal(appended.has("mgy-ci-runs-container"), false, "reset() must clear mounted CI containers");

  fetchResolvers[0]({
    ok: true,
    json: async () => ({ runs: [run102] }),
  });
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  assert.equal(intervals.size, 0, "stale refreshRun response must not restart timer on cid-B");
  assert.equal(appended.has("mgy-ci-runs-container"), false, "stale refreshRun response must not mount cid-A card on cid-B");

  // 4. Stale refreshRun #1 finishing after returning to cid-A must NOT delete newer refreshRun #2's refreshingKeys lock
  fetchResolvers.length = 0;
  ctx.activeCascadeId = "cid-A";
  ctx.CIRunsManager.syncFromServer("cid-A", [run102]);
  triggerRefreshClick(key102); // fetch #1
  assert.equal(fetchResolvers.length, 1);
  ctx.CIRunsManager.reset();
  ctx.CIRunsManager.syncFromServer("cid-A", [run102]);
  triggerRefreshClick(key102); // fetch #2 (new reqSeq)
  assert.equal(fetchResolvers.length, 2);

  // Resolve stale fetch #1 while fetch #2 is still pending
  fetchResolvers[0]({ ok: true, json: async () => ({ runs: [run102] }) });
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));

  // Clicking refresh again must be ignored because fetch #2 still owns refreshingKeys lock
  triggerRefreshClick(key102);
  assert.equal(fetchResolvers.length, 2, "stale refreshRun finally must not clear newer refreshRun's refreshingKeys lock");

  // Resolve fetch #2 -> cleans lock cleanly
  fetchResolvers[1]({ ok: true, json: async () => ({ runs: [{ ...run102, status: "completed", conclusion: "success" }] }) });
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  assert.equal(intervals.size, 0, "completed run stops timer");
});

test("SWARM-LIFE-02: GuestShareHost stops countdown timer on cascade mismatch and drops stale share mutations", async () => {
  const gshSrc = readWeb("js", "guest_share_host.js");
  const intervals = new Map();
  let nextIntervalId = 1;
  const barClasses = new Set(["hidden"]);
  const barEl = {
    id: "mgy-guest-share-bar",
    className: "mgy-share-bar hidden",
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
  const ctx = {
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
    setInterval(fn, ms) {
      const id = nextIntervalId++;
      intervals.set(id, { fn, ms });
      return id;
    },
    clearInterval(id) { intervals.delete(id); },
    setTimeout,
    clearTimeout,
    fetch: () => new Promise((resolve) => fetchQueue.push(resolve)),
    showToast() {},
    Map,
    Set,
    JSON,
    console,
    t: (s) => s,
  };
  ctx.window = ctx;
  vm.createContext(ctx);
  vm.runInContext(gshSrc, ctx, { filename: "web/js/guest_share_host.js" });

  ctx.GuestShareHost.onStreamUpdate({
    cascadeId: "cid-A",
    guestShare: { shareId: "sh-1", cascadeId: "cid-A", status: "active", mode: "collaborate", remainingSeconds: 3600 },
  });
  assert.equal(intervals.size, 1, "active share on cid-A starts 1s countdown timer");

  // Switch activeCascadeId to unshared cid-B and receive cid-B frame with guestShare: null
  ctx.activeCascadeId = "cid-B";
  ctx.GuestShareHost.onStreamUpdate({ cascadeId: "cid-B", guestShare: null });
  assert.equal(intervals.size, 0, "switching to unshared cid-B must stop cid-A countdown timer");
  assert.equal(barEl.classList.contains("hidden"), true, "share bar must hide on unshared cid-B");

  // Trigger renew click on cid-A, then reset + switch to cid-B before fetch resolves
  ctx.activeCascadeId = "cid-A";
  ctx.GuestShareHost.onStreamUpdate({
    cascadeId: "cid-A",
    guestShare: { shareId: "sh-1", cascadeId: "cid-A", status: "expired", mode: "collaborate", remainingSeconds: 0 },
  });
  const clickPromise = barEl.onclick({
    target: { closest: () => ({ getAttribute: () => "renew", textContent: "renew" }) },
  });
  assert.equal(fetchQueue.length, 1);
  ctx.activeCascadeId = "cid-B";
  ctx.GuestShareHost.reset();
  fetchQueue[0]({
    ok: true,
    status: 200,
    json: async () => ({ share_id: "sh-1", cascade_id: "cid-A", status: "active", mode: "collaborate", remaining_seconds: 7200 }),
  });
  await clickPromise;
  assert.equal(ctx.GuestShareHost.hasActiveShare("cid-A"), false, "stale renew response must not resurrect share after reset/switch");
  assert.equal(intervals.size, 0, "stale renew response must not restart countdown timer");
});

test("SWARM-LIFE-03: MgyPowerUX Escape invokes overlay _cleanup and proper sheet closers; nav renderRoute resets CI/GuestShare/AudioClip", () => {
  const powerSrc = readWeb("js", "shared", "power_ux.js");
  const navSrc = readWeb("js", "nav", "01-state-sort-and-filters.js");
  const shareCardSrc = readWeb("js", "shared", "share_card.js");

  // Static wiring checks on nav renderRoute & share_card _cleanup
  assert.ok(navSrc.includes("window.MgyComposerExtras?.stopAudioClipRecording?.(true)"), "nav renderRoute must stop audio clip recording on scope leave");
  assert.ok((navSrc.match(/window\.CIRunsManager\?\.reset\?\.\(\)/g) || []).length >= 3, "nav renderRoute must reset CIRunsManager across #c=, #draft=, and list routes");
  assert.ok((navSrc.match(/window\.GuestShareHost\?\.reset\?\.\(\)/g) || []).length >= 3, "nav renderRoute must reset GuestShareHost across #c=, #draft=, and list routes");
  assert.ok(shareCardSrc.includes("overlay._cleanup = cleanup"), "share_card overlay must expose _cleanup for Escape dismissal");

  // Behavioral test for MgyPowerUX Escape handler
  const keyHandlers = [];
  let cleanupCalls = 0;
  let removed = false;
  let toolsClosed = 0;
  let sidecarClosed = 0;
  let mdViewerClosed = 0;
  let curPopEl = {
    id: "mgy-currency-popover",
    _cleanup() { cleanupCalls += 1; },
    remove() { removed = true; curPopEl = null; },
  };
  let openSheets = [];

  const ctx = {
    window: {},
    document: {
      readyState: "complete",
      head: { appendChild() {} },
      body: { appendChild() {} },
      getElementById: (id) => (id === "mgy-currency-popover" ? curPopEl : null),
      querySelector: () => null,
      querySelectorAll: (sel) => (sel === ".ios-sheet-overlay:not(.hidden)" ? openSheets : []),
      addEventListener(ev, fn) { if (ev === "keydown") keyHandlers.push(fn); },
      createElement: () => ({ id: "", textContent: "", style: {} }),
    },
    getComputedStyle: () => ({ zIndex: "100" }),
    Phase3: {
      closeToolsBoard() { toolsClosed += 1; },
      closeSidecarSheet() { sidecarClosed += 1; },
    },
    closeMarkdownViewer() { mdViewerClosed += 1; },
    console,
  };
  ctx.window = ctx;
  vm.createContext(ctx);
  vm.runInContext(powerSrc, ctx, { filename: "web/js/shared/power_ux.js" });

  assert.ok(keyHandlers.length >= 1, "MgyPowerUX must register Escape keydown listener");
  const fireEsc = () => keyHandlers.forEach((fn) => fn({ key: "Escape", defaultPrevented: false }));

  // 1. Escape closes currency popover via _cleanup() before remove()
  fireEsc();
  assert.equal(cleanupCalls, 1, "Escape must invoke el._cleanup() before removing topOverlay");
  assert.equal(removed, true);

  // 2. Escape invokes dedicated closers for sheet-tools, sheet-sidecar-web, sheet-markdown-viewer
  openSheets = [{ id: "sheet-tools", classList: { add() {} } }];
  fireEsc();
  assert.equal(toolsClosed, 1, "Escape must call Phase3.closeToolsBoard()");

  openSheets = [{ id: "sheet-sidecar-web", classList: { add() {} } }];
  fireEsc();
  assert.equal(sidecarClosed, 1, "Escape must call Phase3.closeSidecarSheet()");

  openSheets = [{ id: "sheet-markdown-viewer", classList: { add() {} } }];
  fireEsc();
  assert.equal(mdViewerClosed, 1, "Escape must call closeMarkdownViewer()");
});

test("SWARM-LIFE-04: Phase3 Tools Board prevents zombie terminal WS on mid-ticket close, closes WS on tab switch, and drops stale renderToolsTab", async () => {
  const phase3Src = readWeb("js", "phase3.js");
  const elements = new Map();
  const tabButtons = [];
  const makeEl = (id, attrs = {}) => {
    const classes = new Set();
    const listeners = {};
    const el = {
      id,
      innerHTML: "",
      textContent: "",
      className: "",
      classList: {
        add: (...c) => c.forEach((x) => classes.add(x)),
        remove: (...c) => c.forEach((x) => classes.delete(x)),
        contains: (c) => classes.has(c),
        toggle: (c, f) => (f ? classes.add(c) : classes.delete(c)),
      },
      getAttribute: (k) => attrs[k] ?? null,
      addEventListener(ev, fn) { (listeners[ev] ||= []).push(fn); },
      _fire(ev, arg) { (listeners[ev] || []).forEach((fn) => fn(arg || {})); },
      querySelector: () => null,
      querySelectorAll: (sel) => (sel === "#tools-tab-bar .p3-tab" ? tabButtons : []),
    };
    return el;
  };

  const sheetTools = makeEl("sheet-tools");
  const bodyEl = makeEl("tools-tab-body");
  elements.set("sheet-tools", sheetTools);
  elements.set("tools-tab-body", bodyEl);
  elements.set("p3-terminal-drawer", makeEl("p3-terminal-drawer"));
  elements.set("p3-term-active-label", makeEl("p3-term-active-label"));

  const createdSockets = [];
  class MockWS {
    constructor(url) {
      this.url = url;
      this.closed = false;
      createdSockets.push(this);
    }
    close() { this.closed = true; }
  }

  const fetchPending = [];
  const ctx = {
    window: {},
    activeCascadeId: "cid-1",
    document: {
      body: { appendChild() {} },
      getElementById: (id) => elements.get(id) || null,
      createElement: (tag) => makeEl(tag),
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener() {},
    },
    location: { protocol: "http:", host: "127.0.0.1:9800", origin: "http://127.0.0.1:9800", href: "http://127.0.0.1:9800/" },
    localStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    WebSocket: MockWS,
    URL,
    URLSearchParams,
    Map,
    Set,
    Promise,
    JSON,
    console,
    addEventListener() {},
    removeEventListener() {},
    setTimeout,
    clearTimeout,
    t: (s) => s,
    subagentDisplayName: (s) => s?.typeName || "sub",
    escapeHtml: (s) => String(s ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;"),
    fetch: (url) => new Promise((resolve) => fetchPending.push({ url, resolve })),
  };
  ctx.window = ctx;
  vm.createContext(ctx);
  vm.runInContext(phase3Src, ctx, { filename: "web/js/phase3.js" });
  fetchPending.length = 0;

  // 1. Mid-ticket closeToolsBoard must prevent creating zombie WS
  const openTermPromise = ctx.Phase3.openTerminalStream("term-1");
  assert.equal(fetchPending.length, 1);
  assert.ok(fetchPending[0].url.includes("/api/v1/auth/ws-ticket"));
  ctx.Phase3.closeToolsBoard();
  fetchPending[0].resolve({ ok: true, json: async () => ({ ticket: "tk-1" }) });
  await openTermPromise;
  assert.equal(createdSockets.length, 0, "closeToolsBoard during ws-ticket fetch must prevent zombie terminal WS");

  // 1b. Live terminal WS closes cleanly via _closeActiveTerminalStream (invoked on leaving tasks tab or closeToolsBoard)
  fetchPending.length = 0;
  const openTerm2 = ctx.Phase3.openTerminalStream("term-2");
  assert.equal(fetchPending.length, 1);
  fetchPending[0].resolve({ ok: true, json: async () => ({ ticket: "tk-2" }) });
  await openTerm2;
  assert.equal(createdSockets.length, 1, "expected live terminal WS");
  ctx.Phase3._closeActiveTerminalStream();
  assert.equal(createdSockets[0].closed, true, "leaving tasks tab / closing board must close live terminal WS");
  assert.equal(ctx.Phase3.activeTerminalId, null);

  // 2. renderToolsTab stale-tab guard: mcp (slow) -> plugins (fast)
  sheetTools.classList.remove("hidden");
  ctx.Phase3.toolsTab = "mcp";
  const mcpPromise = ctx.Phase3.renderToolsTab(false);
  ctx.Phase3.toolsTab = "plugins";
  const plugPromise = ctx.Phase3.renderToolsTab(false);

  const mcpFetch = fetchPending.find((f) => f.url === "/gateway/mcp/states");
  const plugFetch = fetchPending.find((f) => f.url === "/gateway/plugins");
  assert.ok(mcpFetch && plugFetch);

  plugFetch.resolve({ ok: true, json: async () => ({ plugins: [{ name: "FreshPlugin", id: "p1" }] }) });
  await plugPromise;
  assert.ok(bodyEl.innerHTML.includes("FreshPlugin"), "fast plugins tab should render");

  mcpFetch.resolve({ ok: true, json: async () => ({ states: [{ serverName: "StaleMCP" }] }) });
  await mcpPromise;
  assert.ok(bodyEl.innerHTML.includes("FreshPlugin") && !bodyEl.innerHTML.includes("StaleMCP"), "stale MCP tab response must not overwrite plugins tab");
});

test("SWARM-LIFE-05: /btw send revokes media blob URLs on success and on cross-conversation failure without clobbering new composer", async () => {
  const actionsSrc = readWeb("js", "actions.js");
  const revoked = [];
  const inputEl = { value: "/btw check this", style: {}, focus() {} };
  let startBtwResolve = null;

  const ctx = {
    window: {},
    document: {
      getElementById: (id) => (id === "chat-input" ? inputEl : null),
      addEventListener() {},
      querySelector: () => null,
      querySelectorAll: () => [],
    },
    activeCascadeId: "cid-A",
    pendingImages: [{ id: "img-1", previewUrl: "blob:https://app/img-1", base64Data: "AA==" }],
    pendingAttachments: [{ id: "vid-1", previewUrl: "blob:https://app/vid-1", attachmentId: "att-1", kind: "video", name: "a.mp4" }],
    draftDebounceTimer: 0,
    DraftManager: { clear() {}, set() {} },
    Phase3: { consumeContextItems: () => [], closeExpandedComposer() {}, restoreContextItems() {} },
    V233: {
      startBtwAndOpen: () => new Promise((r) => { startBtwResolve = r; }),
    },
    isCascadeRunning: () => false,
    renderImagePreviews() {},
    updateChatControls() {},
    clearSelectedSlash() {},
    getSelectedSlashCommands: () => [],
    revokeMediaBlobUrl(item) {
      const u = typeof item === "string" ? item : item?.previewUrl;
      if (u) revoked.push(u);
    },
    clearTimeout() {},
    setTimeout,
    t: (s) => s,
    console,
  };
  ctx.window = ctx;
  vm.createContext(ctx);
  vm.runInContext(actionsSrc, ctx, { filename: "web/js/actions.js" });

  // 1. Success revokes both image and video blob URLs
  const p1 = ctx.sendMessage();
  startBtwResolve(true);
  await p1;
  assert.deepEqual(revoked, ["blob:https://app/img-1", "blob:https://app/vid-1"], "successful /btw must revoke blob URLs");

  // 2. Failure after switching conversation revokes blobs and does NOT overwrite cid-B input
  revoked.length = 0;
  ctx.activeCascadeId = "cid-A";
  inputEl.value = "/btw old question";
  ctx.pendingImages = [{ id: "img-2", previewUrl: "blob:https://app/img-2", base64Data: "BB==" }];
  ctx.pendingAttachments = [];
  const p2 = ctx.sendMessage();
  // User switches to cid-B and types something new while /btw request is in-flight
  ctx.activeCascadeId = "cid-B";
  inputEl.value = "new draft on B";
  startBtwResolve(false);
  await p2;
  assert.equal(inputEl.value, "new draft on B", "failed /btw from cid-A must not overwrite cid-B input");
  assert.equal(ctx.pendingImages.length, 0, "failed /btw from cid-A must not restore cid-A images into cid-B");
  assert.deepEqual(revoked, ["blob:https://app/img-2"], "failed /btw after switching away must revoke orphaned blob URLs");
});

test("SWARM-LIFE-06: share_guest.js applies exponential backoff, stops on revoke codes, respects 4429 cooldown, pauses hidden renew poll, and patches DOM incrementally", async () => {
  const guestSrc = readWeb("js", "share_guest.js");
  const scheduledTimeouts = [];
  const intervals = new Map();
  let nextIntervalId = 1;
  let nextTimeoutId = 1;

  let innerHtmlWrites = 0;
  let replaceChildCalls = 0;
  let insertAdjacentCalls = 0;
  const msgChildren = [];
  const makeChild = (html) => ({ _html: html, outerHTML: html });

  const elems = new Map();
  const makeEl = (id) => {
    const classes = new Set();
    const el = {
      id,
      textContent: "",
      value: "",
      disabled: false,
      className: "",
      style: {},
      scrollTop: 0,
      scrollHeight: 0,
      clientHeight: 400,
      get children() { return id === "messages-list" ? msgChildren : []; },
      get lastElementChild() { return msgChildren[msgChildren.length - 1] || null; },
      classList: {
        add: (...c) => c.forEach((x) => classes.add(x)),
        remove: (...c) => c.forEach((x) => classes.delete(x)),
        contains: (c) => classes.has(c),
        toggle: (c, f) => (f === undefined ? (classes.has(c) ? classes.delete(c) : classes.add(c)) : (f ? classes.add(c) : classes.delete(c))),
      },
      addEventListener() {},
      appendChild(ch) { msgChildren.push(ch); return ch; },
      replaceChild(nextNode, oldNode) {
        replaceChildCalls += 1;
        const idx = msgChildren.indexOf(oldNode);
        if (idx >= 0) msgChildren[idx] = nextNode;
      },
      removeChild(node) {
        const idx = msgChildren.indexOf(node);
        if (idx >= 0) msgChildren.splice(idx, 1);
      },
      insertAdjacentHTML(_pos, htmlStr) {
        insertAdjacentCalls += 1;
        msgChildren.push(makeChild(htmlStr));
      },
      _html: "",
      get innerHTML() { return this._html; },
      set innerHTML(v) {
        if (id === "messages-list") {
          innerHtmlWrites += 1;
          msgChildren.length = 0;
          const parts = String(v).match(/<div class="(?:row [^"]+|tool-chip)">[\s\S]*?<\/div>(?:<\/div>)?/g) || [];
          parts.forEach((p) => msgChildren.push(makeChild(p)));
        }
        this._html = String(v);
        this.scrollHeight = Math.max(400, this._html.length);
      },
    };
    return el;
  };
  const getEl = (id) => {
    if (!elems.has(id)) elems.set(id, makeEl(id));
    return elems.get(id);
  };

  let wsInstance = null;
  class MockWS {
    constructor(url) {
      this.url = url;
      this.readyState = 1;
      wsInstance = this;
    }
    send() {}
    close() { this.readyState = 3; }
  }
  MockWS.OPEN = 1;

  let fetchCalls = [];
  let guestStatus = "active";
  const payloadB64 = Buffer.from(JSON.stringify({
    d: "guest_1",
    t: "mgyg_tok",
    k: Buffer.alloc(32, 7).toString("base64url"),
  })).toString("base64url");

  const docObj = {
    visibilityState: "visible",
    title: "",
    getElementById: getEl,
    createElement: () => ({
      _html: "",
      set innerHTML(v) { this._html = String(v); },
      get firstElementChild() { return makeChild(this._html); },
    }),
    addEventListener() {},
  };

  const ctx = {
    window: {},
    document: docObj,
    location: { protocol: "http:", hostname: "127.0.0.1", host: "127.0.0.1:9800", pathname: "/share", search: "", hash: `#g=${payloadB64}` },
    history: { replaceState() {} },
    crypto: undefined,
    WebSocket: MockWS,
    TextEncoder,
    TextDecoder,
    atob,
    btoa,
    Map,
    Set,
    JSON,
    Math,
    Date,
    Number,
    Array,
    String,
    console,
    setTimeout(fn, ms) {
      const id = nextTimeoutId++;
      scheduledTimeouts.push({ id, fn, ms, cleared: false });
      return id;
    },
    clearTimeout(id) {
      const item = scheduledTimeouts.find((x) => x.id === id);
      if (item) item.cleared = true;
    },
    setInterval(fn, ms) {
      const id = nextIntervalId++;
      intervals.set(id, { fn, ms });
      return id;
    },
    clearInterval(id) { intervals.delete(id); },
    fetch: async (url) => {
      fetchCalls.push(url);
      if (url === "/gateway/guest/state") {
        return {
          status: guestStatus === "expired" ? 410 : 200,
          text: async () => JSON.stringify({
            share_id: "sh-1",
            cascade_id: "cid-1",
            status: guestStatus,
            mode: "collaborate",
            remaining_seconds: guestStatus === "expired" ? 0 : 1200,
          }),
        };
      }
      if (url === "/api/v1/auth/ws-ticket") {
        return { status: 200, text: async () => JSON.stringify({ ticket: "tk-1" }) };
      }
      return { status: 200, text: async () => "{}" };
    },
  };
  ctx.window = ctx;
  vm.createContext(ctx);
  vm.runInContext(guestSrc, ctx, { filename: "web/js/share_guest.js" });
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));

  assert.ok(wsInstance, "share_guest.js must connect WebSocket");

  // 1. Incremental DOM patching: initial render writes innerHTML once, streaming token updates only child #1
  wsInstance.onmessage({
    data: JSON.stringify({
      status: "CASCADE_RUN_STATUS_RUNNING",
      messages: [
        { type: "user", text: "Hello" },
        { type: "agent", text: "Draft 1" },
      ],
    }),
  });
  assert.equal(innerHtmlWrites, 1, "initial frame uses innerHTML once");
  const firstUserNode = msgChildren[0];

  wsInstance.onmessage({
    data: JSON.stringify({
      status: "CASCADE_RUN_STATUS_RUNNING",
      messages: [
        { type: "user", text: "Hello" },
        { type: "agent", text: "Draft 1 + more tokens" },
      ],
    }),
  });
  assert.equal(innerHtmlWrites, 1, "streaming token update must NOT rewrite full messages innerHTML");
  assert.equal(replaceChildCalls, 1, "streaming token update must replace only the changed message row");
  assert.equal(msgChildren[0], firstUserNode, "unchanged message DOM node must be preserved intact");

  // 2. Exponential backoff on open-then-immediate-drop (no valid frame received -> must NOT reset backoff)
  wsInstance.onopen?.();
  wsInstance.onclose({ code: 1006, reason: "" });
  const t1 = scheduledTimeouts[scheduledTimeouts.length - 1];
  assert.equal(t1.ms, 2500, "first reconnect delay should be 2500ms");
  t1.fn();
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));

  wsInstance.onopen?.();
  wsInstance.onclose({ code: 1006, reason: "" });
  const t2 = scheduledTimeouts[scheduledTimeouts.length - 1];
  assert.equal(t2.ms, 5000, "second consecutive open-then-drop must still back off to 5000ms");

  // Receiving a valid server frame resets backoff back to 2500ms on next drop
  t2.fn();
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  wsInstance.onopen?.();
  wsInstance.onmessage({ data: JSON.stringify({ type: "noop" }) });
  wsInstance.onclose({ code: 1006, reason: "" });
  const tReset = scheduledTimeouts[scheduledTimeouts.length - 1];
  assert.equal(tReset.ms, 2500, "valid server frame must reset reconnect backoff to 2500ms");

  // 3. 4429 rate-limit cooldown respected
  tReset.fn();
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  wsInstance.onclose({ code: 4429, reason: "e2ee_decrypt_rate_limited:45" });
  const tRate = scheduledTimeouts[scheduledTimeouts.length - 1];
  assert.equal(tRate.ms, 45000, "4429 close must honor Retry-After cooldown (45s)");

  // 4. Hidden tab pauses renew poller
  tRate.cleared = true;
  guestStatus = "expired";
  tRate.fn();
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  const renewTimerEntry = Array.from(intervals.values()).find((x) => x.ms === 4500);
  assert.ok(renewTimerEntry, "expired state starts renew poller");
  docObj.visibilityState = "hidden";
  const callsBeforeHiddenTick = fetchCalls.length;
  renewTimerEntry.fn();
  assert.equal(fetchCalls.length, callsBeforeHiddenTick, "renew poller must skip fetches while document is hidden");

  // 5. Auth/revoke close code stops reconnecting and enters revoked state immediately
  docObj.visibilityState = "visible";
  guestStatus = "active";
  renewTimerEntry.fn();
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  const countBeforeRevoke = scheduledTimeouts.length;
  wsInstance.onclose({ code: 4401, reason: "invalid_auth" });
  assert.equal(scheduledTimeouts.length, countBeforeRevoke, "4401 close must NOT schedule any reconnect");
  assert.equal(elems.get("mode-pill").textContent, "已撤销", "4401 close must enter revoked state");
});

test("SWARM-LIFE-07 & CACHE-01: workspace search / translation logs stale-request guards and full immutable ?v=N cache parity", async () => {
  // 1. ai_assist_extras translation logs stale-request guard (testing real overlay reuse & close abort)
  const aiSrc = readWeb("js", "shared", "ai_assist_extras.js");
  const mountedById = new Map();
  let createOverlayCount = 0;
  const makeOverlay = () => {
    createOverlayCount += 1;
    const classes = new Set();
    const closeListeners = [];
    const bodyEl = {
      innerHTML: "",
      querySelectorAll: () => [],
      querySelector: () => null,
    };
    const closeBtn = {
      addEventListener(ev, fn) { if (ev === "click") closeListeners.push(fn); },
      click() { closeListeners.forEach((fn) => fn()); },
    };
    return {
      id: "",
      className: "",
      classList: {
        add: (...c) => c.forEach((x) => classes.add(x)),
        remove: (...c) => c.forEach((x) => classes.delete(x)),
        contains: (c) => classes.has(c),
      },
      setAttribute() {},
      querySelector: (sel) => (sel === "#mgy-ai-logs-body" ? bodyEl : (sel === "#btn-ai-logs-close" ? closeBtn : null)),
      addEventListener() {},
      _bodyEl: bodyEl,
      _closeBtn: closeBtn,
    };
  };
  const logFetches = [];
  const aiCtx = {
    window: {},
    document: {
      readyState: "complete",
      body: {
        appendChild(el) {
          if (el && el.id) mountedById.set(el.id, el);
          return el;
        },
      },
      getElementById: (id) => mountedById.get(id) || null,
      createElement: () => makeOverlay(),
      addEventListener() {},
    },
    URLSearchParams,
    AbortController,
    Promise,
    JSON,
    console,
    fetch: (url, opts) => new Promise((resolve, reject) => {
      const entry = { url, opts, resolve, reject, aborted: false };
      opts?.signal?.addEventListener("abort", () => {
        entry.aborted = true;
        const e = new Error("Aborted");
        e.name = "AbortError";
        reject(e);
      });
      logFetches.push(entry);
    }),
  };
  aiCtx.window = aiCtx;
  vm.createContext(aiCtx);
  vm.runInContext(aiSrc, aiCtx, { filename: "web/js/shared/ai_assist_extras.js" });

  aiCtx.MgyAIAssistExtras.openTranslationLogsModal();
  aiCtx.MgyAIAssistExtras.openTranslationLogsModal();
  assert.equal(createOverlayCount, 1, "second open must reuse existing #sheet-ai-translation-logs overlay");
  const overlayEl = mountedById.get("sheet-ai-translation-logs");
  assert.ok(overlayEl, "expected mounted #sheet-ai-translation-logs overlay");
  const bodyEl = overlayEl._bodyEl;
  assert.equal(logFetches.length, 2);
  assert.equal(logFetches[0].aborted, true, "second log modal open must abort prior in-flight log fetch");

  logFetches[1].resolve({
    ok: true,
    json: async () => ({ entries: [{ module: "fresh-mod", status: "ok", durationMs: 12 }] }),
  });
  await new Promise((r) => setTimeout(r, 15));
  assert.ok(bodyEl.innerHTML.includes("fresh-mod"));

  logFetches[0].resolve({
    ok: true,
    json: async () => ({ entries: [{ module: "stale-mod", status: "ok", durationMs: 99 }] }),
  });
  await new Promise((r) => setTimeout(r, 15));
  assert.ok(bodyEl.innerHTML.includes("fresh-mod") && !bodyEl.innerHTML.includes("stale-mod"), "stale log fetch must not overwrite fresh logs");

  // Closing the logs modal aborts an in-flight fetch and ignores any late resolution
  aiCtx.MgyAIAssistExtras.openTranslationLogsModal();
  assert.equal(logFetches.length, 3);
  overlayEl._closeBtn.click();
  assert.equal(overlayEl.classList.contains("hidden"), true, "close button hides modal");
  assert.equal(logFetches[2].aborted, true, "closing modal must abort in-flight log fetch");
  const htmlAfterClose = bodyEl.innerHTML;
  logFetches[2].resolve({
    ok: true,
    json: async () => ({ entries: [{ module: "after-close-mod", status: "ok", durationMs: 5 }] }),
  });
  await new Promise((r) => setTimeout(r, 15));
  assert.equal(bodyEl.innerHTML, htmlAfterClose, "late response after modal close must not mutate bodyEl");

  // 2. phase4 renderWorkspaceSearchTab stale-request guard
  const phase4Src = readWeb("js", "phase4.js");
  assert.ok(phase4Src.includes("let searchSeq = 0;") && phase4Src.includes("mySeq !== searchSeq || !resEl.isConnected"), "phase4 workspace search must guard against stale responses");

  // 3. Full immutable ?v=N version parity across index.html, share.html, core.js, boot.js, i18n.js, and sw.js
  const indexHtml = readWeb("index.html");
  const shareHtml = readWeb("share.html");
  const coreJs = readWeb("js", "core.js");
  const bootJs = readWeb("js", "boot.js");
  const i18nJs = readWeb("js", "i18n.js");
  const swJs = readWeb("sw.js");

  const swVer = Number((swJs.match(/const CACHE_NAME = "antigravity-mobile-v(\d+)";/) || [])[1] || 0);
  assert.ok(swVer >= 244, `expected SW CACHE_NAME >= v244, got v${swVer}`);

  const packVer = (i18nJs.match(/const PACK_VERSION = "(\d+)";/) || [])[1];
  assert.ok(Number(packVer) >= 36, `expected PACK_VERSION >= 36, got ${packVer}`);
  assert.ok(bootJs.includes(`.json?v=${packVer}"`), "boot.js i18n preload version must match i18n.js PACK_VERSION");

  const indexVersioned = [...indexHtml.matchAll(/(?:src|href)="(\/(?:style\.css|js\/[^"]+|icons\/[^"]+|favicon\.ico)\?v=\d+)"/g)].map((m) => m[1]);
  assert.ok(indexVersioned.length >= 25, "expected versioned assets in index.html");
  for (const asset of indexVersioned) {
    assert.ok(swJs.includes(`"${asset}"`), `sw.js ASSETS must include exact versioned index.html asset ${asset}`);
  }

  const lazyVersioned = [...coreJs.matchAll(/:\s*"(\/js\/[^"]+\?v=\d+)"/g)].map((m) => m[1]);
  assert.ok(lazyVersioned.length >= 8, "expected lazy script URLs in core.js");
  for (const asset of lazyVersioned) {
    assert.ok(swJs.includes(`"${asset}"`), `sw.js ASSETS must include exact versioned core.js lazy asset ${asset}`);
  }

  for (const sharedAsset of ["/js/boot.js", "/js/i18n.js"]) {
    const idxV = (indexHtml.match(new RegExp(`${sharedAsset.replace(/\./g, "\\.")}\\?v=(\\d+)`)) || [])[1];
    const shrV = (shareHtml.match(new RegExp(`${sharedAsset.replace(/\./g, "\\.")}\\?v=(\\d+)`)) || [])[1];
    assert.ok(idxV && idxV === shrV, `share.html ${sharedAsset}?v=${shrV} must match index.html ?v=${idxV}`);
  }
  const guestVer = Number((shareHtml.match(/\/js\/share_guest\.js\?v=(\d+)/) || [])[1] || 0);
  assert.ok(guestVer >= 6, `share.html share_guest.js version must be bumped >= 6, got ${guestVer}`);
});
