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
});
