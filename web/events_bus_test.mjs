import assert from "node:assert/strict";
import { readBundledAsset } from "./test_asset_loader.mjs";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const eventsBusSrc = fs.readFileSync(path.join(__dirname, "js/shared/events_bus.js"), "utf8");
const browserAlertsSrc = fs.readFileSync(path.join(__dirname, "js/shared/browser_alerts.js"), "utf8");
const phase4Src = fs.readFileSync(path.join(__dirname, "js/phase4.js"), "utf8");
const initSrc = readBundledAsset(path.join(__dirname, "js/init.js"));
const cockpitSrc = readBundledAsset(path.join(__dirname, "js/cockpit.js"));

function loadEventsBusFactory() {
  const sandbox = {
    console,
    Date,
    Math,
    Promise,
    Map,
    Set,
    JSON,
    setInterval,
    clearInterval,
    setTimeout,
    clearTimeout,
    window: {},
    document: { visibilityState: "visible", addEventListener() {}, removeEventListener() {} },
    navigator: {},
  };
  sandbox.window = sandbox;
  vm.runInNewContext(eventsBusSrc, sandbox, { filename: "web/js/shared/events_bus.js" });
  return sandbox.window.MgyEventsBus.createController;
}

function createFakeBroadcastHub() {
  const channels = new Map(); // name -> Set<instance>
  class FakeBroadcastChannel {
    constructor(name) {
      this.name = name;
      this.onmessage = null;
      this.closed = false;
      if (!channels.has(name)) channels.set(name, new Set());
      channels.get(name).add(this);
    }
    postMessage(data) {
      if (this.closed) return;
      const peers = channels.get(this.name);
      if (!peers) return;
      const cloned = JSON.parse(JSON.stringify(data));
      for (const peer of Array.from(peers)) {
        if (peer !== this && !peer.closed && typeof peer.onmessage === "function") {
          peer.onmessage({ data: cloned });
        }
      }
    }
    close() {
      this.closed = true;
      channels.get(this.name)?.delete(this);
    }
  }
  return FakeBroadcastChannel;
}

function createFakeStorage() {
  const map = new Map();
  return {
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => map.set(k, String(v)),
    removeItem: (k) => map.delete(k),
  };
}

function createFakeLocks() {
  const held = new Map(); // name -> true
  return {
    request(name, options, cb) {
      if (held.get(name)) {
        if (options && options.ifAvailable) {
          return Promise.resolve(cb(null));
        }
      }
      held.set(name, true);
      let res;
      try {
        res = cb({ name });
      } catch (err) {
        held.delete(name);
        return Promise.reject(err);
      }
      return Promise.resolve(res).finally(() => {
        held.delete(name);
      });
    },
  };
}

function createEventTargetDoc(initialVisible = true, initialFocused = true) {
  const listeners = new Map();
  return {
    visibilityState: initialVisible ? "visible" : "hidden",
    _focused: initialFocused,
    hasFocus() {
      return this._focused;
    },
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, new Set());
      listeners.get(type).add(fn);
    },
    removeEventListener(type, fn) {
      listeners.get(type)?.delete(fn);
    },
    emit(type, ev = {}) {
      for (const fn of Array.from(listeners.get(type) || [])) fn(ev);
    },
  };
}

test("MgyEventsBus (Web Locks mode): 3 tabs elect 1 leader, fan out frames, and hand off on leader close", async () => {
  const createController = loadEventsBusFactory();
  const FakeBC = createFakeBroadcastHub();
  const fakeLocks = createFakeLocks();
  let now = 1000;
  const timers = [];

  const makeTab = (tabId, visible = true, focused = false) => {
    const doc = createEventTargetDoc(visible, focused);
    const win = createEventTargetDoc(visible, focused);
    win.location = { host: "r-abc12345.tw2.multigravity.app" };
    const events = { acquired: 0, released: 0, remoteFrames: [], remoteOpens: 0, reconnectCmds: 0, aux: [] };
    const ctrl = createController({
      tabId,
      host: win.location.host,
      window: win,
      document: doc,
      BroadcastChannel: FakeBC,
      locks: fakeLocks,
      storage: null,
      now: () => now,
      setInterval: (fn) => {
        timers.push(fn);
        return timers.length;
      },
      clearInterval: () => {},
      setTimeout: (fn) => setTimeout(fn, 0),
      clearTimeout: (id) => clearTimeout(id),
    });
    ctrl.init({
      onAcquireLeader: () => {
        events.acquired++;
        ctrl.notifyOpen();
      },
      onReleaseLeader: () => {
        events.released++;
      },
      onRemoteOpen: () => {
        events.remoteOpens++;
      },
      onRemoteFrame: (frame) => {
        events.remoteFrames.push(frame);
      },
      onCommandReconnect: () => {
        events.reconnectCmds++;
      },
      onAuxMessage: (kind, payload) => {
        events.aux.push({ kind, payload });
      },
      getLeaderState: () => ({ connected: true, lastRev: 42 }),
    });
    return { ctrl, doc, win, events };
  };

  const tab1 = makeTab("tab-1", true, true);
  const tab2 = makeTab("tab-2", false, false);
  const tab3 = makeTab("tab-3", false, false);

  tab1.ctrl.setActive(true);
  tab2.ctrl.setActive(true);
  tab3.ctrl.setActive(true);
  await Promise.resolve();

  assert.equal(tab1.ctrl.isLeader(), true);
  assert.equal(tab2.ctrl.isLeader(), false);
  assert.equal(tab3.ctrl.isLeader(), false);
  assert.equal(tab1.events.acquired, 1);
  assert.equal(tab2.events.acquired, 0);
  assert.equal(tab3.events.acquired, 0);
  assert.equal(tab2.ctrl.isFollowingHealthyLeader(), true);

  // Leader broadcasts a WS frame and aux quota snapshot to followers
  tab1.ctrl.broadcastFrame({ type: "changed", rev: 43 });
  tab1.ctrl.broadcastAux("quota_snapshot", { account_epoch: 7 });
  assert.equal(tab2.events.remoteFrames.length, 1);
  assert.equal(tab2.events.remoteFrames[0].rev, 43);
  assert.equal(tab3.events.remoteFrames.length, 1);
  assert.equal(tab2.events.aux[0].kind, "quota_snapshot");
  assert.equal(tab3.events.aux[0].payload.account_epoch, 7);

  // Follower manual reconnect routes command to leader
  tab2.ctrl.requestReconnect();
  assert.equal(tab1.events.reconnectCmds, 1);

  // Leader closes (pagehide) -> remaining follower takes over leadership cleanly
  tab1.win.emit("pagehide");
  await new Promise((r) => setTimeout(r, 20));

  assert.equal(tab1.ctrl.isLeader(), false);
  const leaders = [tab2, tab3].filter((t) => t.ctrl.isLeader());
  assert.equal(leaders.length, 1, "exactly one remaining tab should take over leadership");

  tab1.ctrl.destroy();
  tab2.ctrl.destroy();
  tab3.ctrl.destroy();
});

test("MgyEventsBus (HTTP LAN localStorage lease fallback): resolves split-brain and recovers after leader freeze", () => {
  const createController = loadEventsBusFactory();
  const FakeBC = createFakeBroadcastHub();
  const storage = createFakeStorage();
  let now = 5000;

  const makeLanTab = (tabId) => {
    const doc = createEventTargetDoc(true, false);
    const win = createEventTargetDoc(true, false);
    const events = { acquired: 0, released: 0 };
    const ctrl = createController({
      tabId,
      host: "192.168.50.10:58900",
      window: win,
      document: doc,
      BroadcastChannel: FakeBC,
      locks: null, // Simulate non-secure HTTP LAN where navigator.locks is unavailable
      storage,
      now: () => now,
      setInterval: () => 1,
      clearInterval: () => {},
      setTimeout: () => 1,
      clearTimeout: () => {},
    });
    ctrl.init({
      onAcquireLeader: () => {
        events.acquired++;
      },
      onReleaseLeader: () => {
        events.released++;
      },
      getLeaderState: () => ({ connected: true, lastRev: 10 }),
    });
    return { ctrl, events };
  };

  const tabA = makeLanTab("tab-a");
  const tabB = makeLanTab("tab-b");

  tabA.ctrl.setActive(true);
  tabB.ctrl.setActive(true);
  assert.equal(tabA.ctrl.isLeader(), true);
  assert.equal(tabB.ctrl.isLeader(), false);

  // Simulate silent freeze/crash of tabA (no leader_bye, time advances past LEASE_TTL_MS=9000)
  now += 10000;
  tabB.ctrl._tickForTest();
  assert.equal(tabB.ctrl.isLeader(), true);
  assert.equal(tabA.ctrl.isLeader(), false, "thawed stale leader must yield when follower owns fresher lease");
  assert.equal(tabB.events.acquired, 1);

  tabA.ctrl.destroy();
  tabB.ctrl.destroy();
});

test("MgyBrowserAlerts deduplicates chime and OS notifications across multi-tab leader/follower", () => {
  let chimes = 0;
  let osNotifs = 0;

  function loadAlertsTab({ visible, focused }) {
    const FakeAudioCtx = function () {
      this.state = "running";
      this.currentTime = 0;
      this.destination = {};
      this.createOscillator = () => ({
        type: "",
        frequency: { setValueAtTime() {} },
        connect() {},
        start() {
          chimes++;
        },
        stop() {},
      });
      this.createGain = () => ({
        gain: { setValueAtTime() {}, exponentialRampToValueAtTime() {} },
        connect() {},
      });
    };
    const fakeEl = () => ({
      id: "",
      className: "",
      innerHTML: "",
      textContent: "",
      isConnected: true,
      setAttribute() {},
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener() {},
      appendChild() {},
      prepend() {},
      insertBefore() {},
      remove() {},
    });
    const doc = {
      visibilityState: visible ? "visible" : "hidden",
      title: "Multigravity",
      hasFocus: () => focused,
      head: { appendChild() {} },
      body: { appendChild() {} },
      getElementById: () => null,
      createElement: () => fakeEl(),
      addEventListener() {},
    };
    const sandbox = {
      console,
      Date,
      Map,
      Set,
      Number,
      String,
      Boolean,
      Array,
      CSS: { escape: (s) => s },
      setInterval: () => 1,
      clearInterval() {},
      setTimeout: () => 1,
      localStorage: createFakeStorage(),
      document: doc,
      isSecureContext: true,
      AudioContext: FakeAudioCtx,
      Notification: class {
        static permission = "granted";
        constructor() {
          osNotifs++;
        }
        close() {}
      },
      window: {},
      location: { hash: "#list" },
      addEventListener() {},
      removeEventListener() {},
      focus() {},
    };
    sandbox.window = sandbox;
    vm.runInNewContext(browserAlertsSrc, sandbox, { filename: "web/js/shared/browser_alerts.js" });
    return sandbox.window.MgyBrowserAlerts;
  }

  // Case 1: Both leader & follower are in background -> ONLY leader chimes (once) and fires OS notif (once)
  const bgLeader = loadAlertsTab({ visible: false, focused: false });
  const bgFollower = loadAlertsTab({ visible: false, focused: false });
  const payload = { kind: "done", cascadeId: "cid-1", title: "Build done", body: "OK" };
  bgLeader.handleAlertFrame(payload, { isLeader: true, hasFocusedPeer: false });
  bgFollower.handleAlertFrame(payload, { isLeader: false, hasFocusedPeer: false });
  assert.equal(osNotifs, 1, "only leader should fire OS notification when all tabs are backgrounded");
  assert.equal(chimes, 2, "playChime('done') plays 2 notes once (only from leader, not follower)");

  // Case 2: Leader is backgrounded while follower is visible & focused on another view -> ONLY follower chimes, 0 OS notif
  chimes = 0;
  osNotifs = 0;
  const focusedFollower = loadAlertsTab({ visible: true, focused: true });
  const payload2 = { kind: "done", cascadeId: "cid-2", title: "Task 2", body: "OK" };
  bgLeader.handleAlertFrame(payload2, { isLeader: true, hasFocusedPeer: true });
  focusedFollower.handleAlertFrame(payload2, { isLeader: false, hasFocusedPeer: false });
  assert.equal(osNotifs, 0, "no OS notification should fire when another Multigravity tab is focused");
  assert.equal(chimes, 2, "only the focused follower tab should play the 2-note chime");
});

test("phase4 Host Browser Viewer pauses 850ms frame polling while hidden and resumes immediately on visible", async () => {
  const fetches = [];
  const doc = createEventTargetDoc(true, true);
  const fakeNode = () => ({
    id: "",
    className: "",
    innerHTML: "",
    value: "",
    src: "",
    classList: { add() {}, remove() {} },
    addEventListener() {},
    querySelector: () => null,
    getBoundingClientRect: () => ({ left: 0, top: 0, width: 100, height: 100 }),
  });
  const overlayEl = fakeNode();
  doc.readyState = "complete";
  doc.body = { appendChild() {} };
  doc.createElement = () => fakeNode();
  doc.getElementById = (id) => (id === "p4-browser-overlay" ? overlayEl : null);
  let pollFn = null;

  const sandbox = {
    console,
    Date,
    Promise,
    JSON,
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    encodeURIComponent,
    document: doc,
    window: {},
    setInterval: (fn) => {
      pollFn = fn;
      return 99;
    },
    clearInterval: () => {
      pollFn = null;
    },
    setTimeout: () => 1,
    clearTimeout: () => {},
    fetch: async (url) => {
      fetches.push(String(url));
      if (String(url).includes("/gateway/browser/tabs")) {
        return { ok: true, json: async () => ({ tabs: [{ tabId: "t1", active: true, url: "https://example.com" }] }) };
      }
      if (String(url).includes("/gateway/browser/open")) {
        return { ok: true, json: async () => ({ sessionId: "s1", tab: { tabId: "t1", url: "https://example.com" } }) };
      }
      return { ok: true, json: async () => ({}) };
    },
  };
  sandbox.window = sandbox;
  vm.runInNewContext(phase4Src, sandbox, { filename: "web/js/phase4.js" });

  await sandbox.window.Phase4.openBrowserViewer("t1");
  assert.equal(typeof pollFn, "function", "poll timer should be scheduled after openBrowserViewer");
  fetches.length = 0;

  // Tick while visible -> pulls frame
  pollFn();
  await new Promise((r) => setTimeout(r, 0));
  assert.equal(fetches.filter((u) => u.includes("/gateway/browser/frame")).length, 1);

  // Switch tab to hidden -> ticks must NOT fetch any frames or renew lease
  fetches.length = 0;
  doc.visibilityState = "hidden";
  for (let i = 0; i < 20; i++) {
    pollFn();
  }
  await new Promise((r) => setTimeout(r, 0));
  assert.equal(fetches.length, 0, "hidden tab must not poll browser frames or renew lease");

  // Return to visible -> visibilitychange immediately renews lease and pulls fresh frame
  doc.visibilityState = "visible";
  doc.emit("visibilitychange");
  await new Promise((r) => setTimeout(r, 0));
  assert.ok(fetches.some((u) => u.includes("/gateway/browser/renew")), "returning visible should renew lease");
  assert.ok(fetches.some((u) => u.includes("/gateway/browser/frame")), "returning visible should pull fresh frame immediately");

  sandbox.window.Phase4.closeBrowserViewer();
});

test("init.js does not duplicate unthrottled fetchCockpitQuotas on visibilitychange and cockpit.js coalesces + shares snapshots", async () => {
  // 1. Verify init.js visibilitychange handler delegates quota refresh solely to cockpit.js
  const visBlockStart = initSrc.indexOf('document.addEventListener("visibilitychange"');
  assert.ok(visBlockStart >= 0, "init.js should still have its visibilitychange handler");
  const visBlock = initSrc.slice(visBlockStart, visBlockStart + 500);
  assert.doesNotMatch(visBlock, /fetchCockpitQuotas/, "init.js visibilitychange must not bypass cockpit.js 60s throttle");

  // 2. Verify cockpit.js coalesces concurrent non-manual fetchCockpitQuotas calls and shares snapshot via MgyEventsBus
  let quotaFetchCount = 0;
  let resolveFetch;
  const auxBroadcasts = [];
  const storage = createFakeStorage();
  const doc = createEventTargetDoc(true, true);
  doc.getElementById = () => null;
  doc.querySelector = () => null;
  doc.querySelectorAll = () => [];

  const sandbox = {
    console,
    Date,
    Math,
    Promise,
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    JSON,
    localStorage: storage,
    document: doc,
    window: {},
    setInterval: () => 1,
    setTimeout: () => 1,
    t: (s) => s,
    renderQuotaStatusBar: () => {},
    renderQuotaSheet: () => {},
    fetch: () => {
      quotaFetchCount++;
      return new Promise((resolve) => {
        resolveFetch = () =>
          resolve({
            ok: true,
            json: async () => ({
              account_epoch: 5,
              updated_at: 1000,
              current_account: { email: "dev@example.com" },
            }),
          });
      });
    },
  };
  sandbox.window = sandbox;
  sandbox.MgyEventsBus = {
    broadcastAux: (kind, payload) => auxBroadcasts.push({ kind, payload }),
  };

  vm.runInNewContext(cockpitSrc, sandbox, { filename: "web/js/cockpit.js" });

  // Concurrent calls must coalesce into 1 HTTP request
  const p1 = sandbox.fetchCockpitQuotas(false);
  const p2 = sandbox.fetchCockpitQuotas(false);
  assert.equal(quotaFetchCount, 1, "concurrent non-manual fetchCockpitQuotas must coalesce to 1 fetch");
  resolveFetch();
  await Promise.all([p1, p2]);
  assert.equal(auxBroadcasts.length, 1);
  assert.equal(auxBroadcasts[0].kind, "quota_snapshot");

  // Receiving a broadcasted quota snapshot must NOT re-broadcast (prevent broadcast storm)
  sandbox.window.onSharedCockpitQuotaSnapshot({ account_epoch: 6, updated_at: 2000 });
  assert.equal(auxBroadcasts.length, 1, "shared quota snapshot must not re-broadcast");

  // 3. Same-epoch empty current_account must preserve existing displayable current_account,
  // while a newer account_epoch (sign-out or switch) clears it cleanly.
  const validSnapshot = {
    account_epoch: 7,
    updated_at: 3000,
    current_account: {
      email: "user@example.com",
      subscription_tier: "PRO",
      gemini_5h: { remaining_percent: 74, reset_friendly: "4h 12m" },
    },
    accounts: [],
  };
  assert.equal(sandbox.applyCockpitQuotaSnapshot(validSnapshot, { fromBroadcast: true }), true);
  assert.equal(sandbox.applyCockpitQuotaSnapshot({
    account_epoch: 7,
    updated_at: 4000,
    current_account: null,
    accounts: [],
  }, { fromBroadcast: true }), true);
  assert.equal(
    vm.runInContext("currentCockpitQuotas.current_account && currentCockpitQuotas.current_account.gemini_5h.remaining_percent", vm.createContext ? sandbox : sandbox),
    74
  );

  // Newer epoch with null current_account clears prior account
  assert.equal(sandbox.applyCockpitQuotaSnapshot({
    account_epoch: 8,
    updated_at: 5000,
    current_account: null,
    accounts: [],
  }, { fromBroadcast: true }), true);
  assert.equal(vm.runInContext("currentCockpitQuotas.current_account", sandbox), null);

  // 4. Gateway restart resetting account_epoch (8 -> 2):
  // - Overlapping/broadcast stale lower epoch without allowEpochReset is still rejected.
  assert.equal(sandbox.applyCockpitQuotaSnapshot({
    account_epoch: 2,
    updated_at: 6000,
    current_account: {
      email: "restarted@example.com",
      subscription_tier: "PRO",
      gemini_5h: { remaining_percent: 88, reset_friendly: "4h 50m" },
    },
    accounts: [],
  }, { fromBroadcast: true }), false);

  // - Non-overlapping request after existing snapshot was applied (allowEpochReset: true)
  //   must accept and re-baseline lastObservedCockpitEpoch to 2.
  assert.equal(sandbox.applyCockpitQuotaSnapshot({
    account_epoch: 2,
    updated_at: 7000,
    current_account: {
      email: "restarted@example.com",
      subscription_tier: "PRO",
      gemini_5h: { remaining_percent: 88, reset_friendly: "4h 50m" },
    },
    accounts: [],
  }, { allowEpochReset: true, fromBroadcast: true }), true);
  assert.equal(vm.runInContext("currentCockpitQuotas.current_account.email", sandbox), "restarted@example.com");
  assert.equal(vm.runInContext("lastObservedCockpitEpoch", sandbox), 2);

  // - onGatewayAccountSwitched with a regressed epoch (e.g. hello_watermark after restart 2 -> 1)
  //   must re-baseline lastObservedCockpitEpoch and currentCockpitQuotas.account_epoch immediately.
  sandbox.window.onGatewayAccountSwitched({ epoch: 1, reason: "hello_watermark" }, { isLeader: false });
  assert.equal(vm.runInContext("lastObservedCockpitEpoch", sandbox), 1);
  assert.equal(vm.runInContext("currentCockpitQuotas.account_epoch", sandbox), 1);
  assert.equal(sandbox.applyCockpitQuotaSnapshot({
    account_epoch: 1,
    updated_at: 8000,
    current_account: {
      email: "post-hello@example.com",
      subscription_tier: "PRO",
      gemini_5h: { remaining_percent: 95, reset_friendly: "4h 59m" },
    },
    accounts: [],
  }, { fromBroadcast: true }), true);
  assert.equal(vm.runInContext("currentCockpitQuotas.current_account.email", sandbox), "post-hello@example.com");
});

test("MgyBrowserAlerts clears OS notifications on tab focus, starts toast TTL once visible, pauses on hover, and clears on hashchange", () => {
  const docListeners = new Map();
  const winListeners = new Map();
  const createdNotifs = [];
  const timers = new Map();
  let nextTimerId = 1;
  let nowMs = 10000;

  function makeFakeNode(tag = "div") {
    const listeners = new Map();
    const attrs = new Map();
    const node = {
      tagName: tag.toUpperCase(),
      id: "",
      className: "",
      innerHTML: "",
      textContent: "",
      isConnected: false,
      children: [],
      parentNode: null,
      get nextSibling() {
        if (!this.parentNode) return null;
        const idx = this.parentNode.children.indexOf(this);
        return idx >= 0 && idx + 1 < this.parentNode.children.length ? this.parentNode.children[idx + 1] : null;
      },
      setAttribute(k, v) { attrs.set(k, String(v)); },
      getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
      addEventListener(type, fn) {
        if (!listeners.has(type)) listeners.set(type, []);
        listeners.get(type).push(fn);
      },
      dispatch(type, ev = {}) {
        for (const fn of listeners.get(type) || []) fn(ev);
      },
      appendChild(child) {
        child.parentNode = this;
        child.isConnected = true;
        this.children.push(child);
        return child;
      },
      prepend(child) {
        child.parentNode = this;
        child.isConnected = true;
        this.children.unshift(child);
        return child;
      },
      insertBefore(child, ref) {
        child.parentNode = this;
        child.isConnected = true;
        const idx = this.children.indexOf(ref);
        if (idx >= 0) this.children.splice(idx, 0, child);
        else this.children.push(child);
        return child;
      },
      remove() {
        if (this.parentNode) {
          const idx = this.parentNode.children.indexOf(this);
          if (idx >= 0) this.parentNode.children.splice(idx, 1);
          this.parentNode = null;
        }
        this.isConnected = false;
      },
      querySelector(sel) {
        return this.querySelectorAll(sel)[0] || null;
      },
      querySelectorAll(sel) {
        const parts = sel.split(",").map((s) => s.trim());
        const matches = (el) => parts.some((p) => {
          if (p.startsWith(".")) return String(el.className || "").split(/\s+/).includes(p.slice(1));
          const m = p.match(/^\[data-alert-cid="(.+)"\]$/);
          if (m) return el.getAttribute("data-alert-cid") === m[1];
          return false;
        });
        return this.children.filter(matches);
      },
    };
    return node;
  }

  const head = makeFakeNode("head");
  const body = makeFakeNode("body");
  body.isConnected = true;
  const doc = {
    visibilityState: "hidden",
    title: "Multigravity",
    hasFocus: () => false,
    head,
    body,
    getElementById(id) {
      return [...head.children, ...body.children].find((el) => el.id === id) || null;
    },
    createElement: (tag) => makeFakeNode(tag),
    addEventListener(type, fn) {
      if (!docListeners.has(type)) docListeners.set(type, []);
      docListeners.get(type).push(fn);
    },
  };

  const sandbox = {
    console,
    Date: { now: () => nowMs },
    Math,
    Map,
    Set,
    Number,
    String,
    Boolean,
    Array,
    decodeURIComponent,
    CSS: { escape: (s) => s },
    setInterval: () => 1,
    clearInterval() {},
    setTimeout(fn, delay) {
      const id = nextTimerId++;
      timers.set(id, { fn, delay, due: nowMs + delay });
      return id;
    },
    clearTimeout(id) {
      timers.delete(id);
    },
    localStorage: createFakeStorage(),
    document: doc,
    isSecureContext: true,
    Notification: class {
      static permission = "granted";
      constructor(title, opts) {
        this.title = title;
        this.opts = opts;
        this.closed = false;
        createdNotifs.push(this);
      }
      close() {
        this.closed = true;
        if (typeof this.onclose === "function") this.onclose();
      }
    },
    window: {},
    location: { hash: "#list" },
    addEventListener(type, fn) {
      if (!winListeners.has(type)) winListeners.set(type, []);
      winListeners.get(type).push(fn);
    },
    removeEventListener() {},
    focus() {},
  };
  sandbox.window = sandbox;
  vm.runInNewContext(browserAlertsSrc, sandbox, { filename: "web/js/shared/browser_alerts.js" });
  const alerts = sandbox.window.MgyBrowserAlerts;

  // 1. Background "action" + "done" alerts create OS notifications and toasts without starting toast TTL while hidden
  alerts.handleAlertFrame({ kind: "action", cascadeId: "cid-a", title: "Need approval", body: "Run cmd" }, { isLeader: true, hasFocusedPeer: false });
  alerts.handleAlertFrame({ kind: "done", cascadeId: "cid-b", title: "Done", body: "Finished" }, { isLeader: true, hasFocusedPeer: false });
  assert.equal(createdNotifs.length, 2);
  assert.equal(createdNotifs[0].opts.requireInteraction, true);
  assert.equal(createdNotifs[1].opts.requireInteraction, false);

  const stack = doc.getElementById("mgy-web-alert-stack");
  assert.equal(stack.querySelectorAll(".mgy-alert-toast").length, 2);
  // Only the OS fallback auto-close timer for "done" (8000ms) should exist while hidden; neither toast has started its TTL yet
  assert.equal(timers.size, 1);

  // 2. Switching back to the tab closes ALL pending OS notifications immediately and arms toast auto-dismiss timers
  doc.visibilityState = "visible";
  doc.hasFocus = () => true;
  for (const fn of docListeners.get("visibilitychange") || []) fn();
  assert.equal(createdNotifs[0].closed, true, "returning to tab must close pending action OS notification");
  assert.equal(createdNotifs[1].closed, true, "returning to tab must close pending done OS notification");
  assert.equal(timers.size, 2, "both in-app toasts must arm their visible auto-dismiss timers upon tab return");

  // 3. Hovering a toast pauses its timer; leaving resumes it
  const cards = stack.querySelectorAll(".mgy-alert-toast");
  const actionCard = cards.find((c) => c.getAttribute("data-alert-cid") === "cid-a");
  const doneCard = cards.find((c) => c.getAttribute("data-alert-cid") === "cid-b");
  nowMs += 3000;
  actionCard.dispatch("mouseenter");
  assert.equal(timers.size, 1, "hovering toast must pause its auto-dismiss timer");

  // Fire doneCard's timer -> doneCard removes itself automatically without clicking ×
  const [doneTimerId, doneTimer] = Array.from(timers.entries())[0];
  timers.delete(doneTimerId);
  doneTimer.fn();
  assert.equal(doneCard.isConnected, false, "done toast must auto-dismiss after its visible lifetime");

  // Mouseleave resumes actionCard timer; navigating directly to #c=cid-a dismisses it immediately
  actionCard.dispatch("mouseleave");
  assert.equal(timers.size, 1, "leaving toast must resume auto-dismiss timer");
  sandbox.location.hash = "#c=cid-a";
  for (const fn of winListeners.get("hashchange") || []) fn();
  assert.equal(actionCard.isConnected, false, "navigating to the alerted conversation must dismiss its toast");
  assert.equal(timers.size, 0, "dismissing toast must clear its pending timer");
});

test("desktop_power_tools localizes quota reset_friendly labels (no Chinese leak) and manages browser notification lifecycle", () => {
  const desktopSrc = readBundledAsset(path.join(__dirname, "..", "internal", "proxy", "desktop_power_tools.js"));

  function runDesktopToolsHarness(lang) {
    const docListeners = new Map();
    const winListeners = new Map();
    const createdNotifs = [];
    const timers = new Map();
    let nextTimerId = 1;
    let nowMs = 1_700_000_000_000;

    function makeEl(tag = "div") {
      const listeners = new Map();
      const attrs = new Map();
      const el = {
        tagName: tag.toUpperCase(),
        id: "",
        className: "",
        innerHTML: "",
        textContent: "",
        style: {},
        isConnected: false,
        children: [],
        parentNode: null,
        setAttribute(k, v) { attrs.set(k, String(v)); },
        getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
        addEventListener(type, fn) {
          if (!listeners.has(type)) listeners.set(type, []);
          listeners.get(type).push(fn);
        },
        removeEventListener() {},
        dispatch(type, ev = {}) {
          for (const fn of listeners.get(type) || []) fn(ev);
        },
        appendChild(child) {
          child.parentNode = this;
          child.isConnected = true;
          this.children.push(child);
          return child;
        },
        prepend(child) {
          child.parentNode = this;
          child.isConnected = true;
          this.children.unshift(child);
          return child;
        },
        remove() {
          if (this.parentNode) {
            const idx = this.parentNode.children.indexOf(this);
            if (idx >= 0) this.parentNode.children.splice(idx, 1);
            this.parentNode = null;
          }
          this.isConnected = false;
        },
        querySelector(sel) {
          if (sel === "[data-notif-clear-all]" || sel === "[data-notif-count]") {
            return makeEl("span");
          }
          return this.querySelectorAll(sel)[0] || null;
        },
        querySelectorAll(sel) {
          if (sel.includes("data-notif-cid")) {
            const m = sel.match(/\[data-notif-cid="(.+)"\]/);
            return m ? this.children.filter((c) => c.getAttribute("data-notif-cid") === m[1]) : [];
          }
          if (sel.includes(".mgy-notif-toast")) {
            return this.children.filter((c) => String(c.className || "").includes("mgy-notif-toast"));
          }
          if (sel === ".mgy-notif-clear-bar") {
            return this.children.filter((c) => c.className === "mgy-notif-clear-bar");
          }
          return [];
        },
      };
      return el;
    }

    const head = makeEl("head");
    const body = makeEl("body");
    body.isConnected = true;
    const doc = {
      readyState: "complete",
      hidden: true,
      visibilityState: "hidden",
      title: "Antigravity",
      head,
      body,
      documentElement: makeEl("html"),
      hasFocus: () => false,
      getElementById(id) {
        return [...head.children, ...body.children].find((el) => el.id === id) || null;
      },
      createElement: (tag) => makeEl(tag),
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener(type, fn) {
        if (!docListeners.has(type)) docListeners.set(type, []);
        docListeners.get(type).push(fn);
      },
      removeEventListener() {},
    };

    const exposed = {};
    const instrumentedSrc = desktopSrc.replace(
      "  window.__mgyOpenCockpitModal = openCockpitModal;",
      "  window.__mgyTestHooks = { formatResetFriendlyLabel, fmtCountdown, renderAccountBucketRow, dispatchConversationNotification };\n  window.__mgyOpenCockpitModal = openCockpitModal;"
    );

    class FakeElement {
      setAttribute() {}
      getAttribute() { return null; }
      hasAttribute() { return false; }
    }
    class FakeIframe extends FakeElement {}
    Object.defineProperty(FakeIframe.prototype, "srcdoc", {
      configurable: true,
      enumerable: true,
      get() { return ""; },
      set() {},
    });

    const sandbox = {
      console,
      Date: class FakeDate extends Date {
        static now() { return nowMs; }
        static parse(s) { return Date.parse(s); }
      },
      Math,
      Map,
      Set,
      Number,
      String,
      Boolean,
      Array,
      Object,
      RegExp,
      JSON,
      Promise,
      URL,
      URLSearchParams,
      Error,
      Element: FakeElement,
      HTMLIFrameElement: FakeIframe,
      CSS: { escape: (s) => s },
      encodeURIComponent,
      decodeURIComponent,
      __MGY_DESKTOP_LANG__: lang,
      __mgyServerNow: () => nowMs,
      localStorage: createFakeStorage(),
      sessionStorage: createFakeStorage(),
      document: doc,
      location: { pathname: "/c/aaaa1111-1111-1111-1111-111111111111", protocol: "https:", host: "localhost", origin: "https://localhost" },
      history: { pushState() {}, replaceState() {} },
      navigator: { clipboard: { writeText: async () => {} } },
      MutationObserver: class { observe() {} disconnect() {} },
      requestAnimationFrame: () => 1,
      fetch: async () => ({ ok: false, status: 503, json: async () => ({}) }),
      WebSocket: class { static OPEN = 1; static CONNECTING = 0; static CLOSED = 3; close() {} },
      setInterval: () => 1,
      clearInterval() {},
      setTimeout(fn, delay) {
        const id = nextTimerId++;
        timers.set(id, { fn, delay });
        return id;
      },
      clearTimeout(id) { timers.delete(id); },
      isSecureContext: true,
      Notification: class {
        static permission = "granted";
        constructor(title, opts) {
          this.title = title;
          this.opts = opts;
          this.closed = false;
          createdNotifs.push(this);
        }
        close() {
          this.closed = true;
          if (typeof this.onclose === "function") this.onclose();
        }
      },
      window: {},
      addEventListener(type, fn) {
        if (!winListeners.has(type)) winListeners.set(type, []);
        winListeners.get(type).push(fn);
      },
      removeEventListener() {},
      dispatchEvent() {},
      focus() {},
      __mgyTestOut: exposed,
    };
    sandbox.window = sandbox;
    vm.runInNewContext(instrumentedSrc, sandbox, { filename: "internal/proxy/desktop_power_tools.js" });
    return { hooks: sandbox.__mgyTestHooks, doc, docListeners, winListeners, createdNotifs, timers, nowMs };
  }

  // 1. Quota reset_friendly localization in English & Russian must NEVER leak Chinese characters
  for (const [lang, wantReady, wantUnknown, wantSubMin] of [
    ["en", "Ready", "Unknown", "<1m"],
    ["ru", "Готово", "Неизвестно", "<1м"],
  ]) {
    const h = runDesktopToolsHarness(lang);
    const fullRow = h.hooks.renderAccountBucketRow("5h", { remaining_percent: 100, reset_friendly: "已就绪", reset_time: "" });
    const defaultRow = h.hooks.renderAccountBucketRow("5h", { remaining_percent: 100, reset_friendly: "就绪", reset_time: "" });
    const unknownRow = h.hooks.renderAccountBucketRow("Weekly", { remaining_percent: 42, reset_friendly: "未知", reset_time: "" });
    const subMinIso = new Date(h.nowMs + 25_000).toISOString();
    const subMinRow = h.hooks.renderAccountBucketRow("5h", { remaining_percent: 10, reset_friendly: "<1m", reset_time: subMinIso });
    for (const [name, html] of [["full", fullRow], ["default", defaultRow], ["unknown", unknownRow], ["subMin", subMinRow]]) {
      assert.equal(/[\u4e00-\u9fff]/.test(html), false, `${lang} ${name} bucket row leaked CJK: ${html}`);
    }
    assert.ok(fullRow.includes(wantReady), `${lang} full row should include ${wantReady}`);
    assert.ok(defaultRow.includes(wantReady), `${lang} default row should include ${wantReady}`);
    assert.ok(unknownRow.includes(wantUnknown), `${lang} unknown row should include ${wantUnknown}`);
    assert.equal(h.hooks.fmtCountdown(subMinIso), wantSubMin, `${lang} fmtCountdown(<60s) should return ${wantSubMin}`);
    assert.equal(h.hooks.formatResetFriendlyLabel("<1m"), wantSubMin, `${lang} formatResetFriendlyLabel('<1m') should return ${wantSubMin}`);
    assert.ok(subMinRow.includes(wantSubMin.replace("<", "&lt;")), `${lang} sub-minute row should include escaped ${wantSubMin}`);
  }

  // 2. Desktop Web browser notification lifecycle: requireInteraction only on "action", OS closes on focus, toasts auto-dismiss once visible
  const d = runDesktopToolsHarness("en");
  // Background done alert on another conversation + action alert on active conversation
  d.hooks.dispatchConversationNotification("done", { conversationTitle: "Build", summary: "OK" }, "bbbb2222-2222-2222-2222-222222222222", false);
  d.hooks.dispatchConversationNotification("action", { conversationTitle: "Active", summary: "Approve?" }, "aaaa1111-1111-1111-1111-111111111111", false);
  assert.equal(d.createdNotifs.length, 2);
  assert.equal(d.createdNotifs[0].opts.requireInteraction, false, "done OS notification must not set requireInteraction:true");
  assert.equal(d.createdNotifs[1].opts.requireInteraction, true, "action OS notification keeps requireInteraction:true until tab return");

  const stack = d.doc.getElementById("mgy-toast-stack");
  assert.equal(stack.querySelectorAll(".mgy-notif-toast").length, 2);

  // User switches back to the browser tab (viewing /c/aaaa1111-1111-1111-1111-111111111111)
  d.doc.hidden = false;
  d.doc.visibilityState = "visible";
  d.doc.hasFocus = () => true;
  for (const fn of d.docListeners.get("visibilitychange") || []) fn();

  assert.equal(d.createdNotifs[0].closed, true, "done OS notification must close when returning to tab");
  assert.equal(d.createdNotifs[1].closed, true, "action OS notification must close when returning to tab");
  // Active conversation toast cleared immediately; other conversation toast now has an active auto-dismiss timer
  const remaining = stack.querySelectorAll(".mgy-notif-toast");
  assert.equal(remaining.length, 1, "active conversation toast must clear immediately upon returning to tab");
  assert.equal(remaining[0].getAttribute("data-notif-cid"), "bbbb2222-2222-2222-2222-222222222222");
  assert.ok(d.timers.size >= 1, "remaining toast must arm auto-dismiss timer once tab is visible");

  // Firing the armed auto-dismiss timer removes the remaining toast cleanly without clicking ×
  for (const [id, entry] of Array.from(d.timers.entries())) {
    d.timers.delete(id);
    entry.fn();
  }
  assert.equal(stack.querySelectorAll(".mgy-notif-toast").length, 0, "remaining toast must auto-dismiss after its visible TTL");

  // Foreground alert for another conversation must NOT pop a sticky OS notification (in-app toast only)
  const beforeCount = d.createdNotifs.length;
  d.hooks.dispatchConversationNotification("done", { conversationTitle: "Other", summary: "Done" }, "cccc3333-3333-3333-3333-333333333333", false);
  assert.equal(d.createdNotifs.length, beforeCount, "foreground tab should show in-app toast without redundant OS notification");
});
