// Cross-tab single-leader multiplexer for /gateway/events WebSocket & lightweight aux sync.
// Uses BroadcastChannel + Web Locks API (with localStorage lease fallback on HTTP LAN) so
// N open browser tabs share 1 /gateway/events WebSocket and deduplicate alerts & quota fetches.
(() => {
  if (typeof window !== "undefined" && window.MgyEventsBus) return;

  const LEASE_RENEW_MS = 3000;
  const LEASE_TTL_MS = 9000;
  const PEER_TTL_MS = 12000;
  const RECONNECT_ACK_MS = 1600;

  function makeTabId() {
    try {
      if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
        return crypto.randomUUID();
      }
    } catch (_) {}
    return `tab-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`;
  }

  function createController(opts = {}) {
    const win = opts.window || (typeof window !== "undefined" ? window : null);
    const doc = opts.document || (typeof document !== "undefined" ? document : null);
    const nav = opts.navigator || (typeof navigator !== "undefined" ? navigator : null);
    const BC = opts.BroadcastChannel !== undefined
      ? opts.BroadcastChannel
      : (typeof BroadcastChannel !== "undefined" ? BroadcastChannel : null);
    const storage = opts.storage !== undefined
      ? opts.storage
      : (() => {
        try { return win && win.localStorage ? win.localStorage : null; } catch (_) { return null; }
      })();
    const locks = opts.locks !== undefined
      ? opts.locks
      : (nav && nav.locks && typeof nav.locks.request === "function" ? nav.locks : null);
    const nowFn = typeof opts.now === "function" ? opts.now : () => Date.now();
    const setIntervalFn = opts.setInterval || setInterval;
    const clearIntervalFn = opts.clearInterval || clearInterval;
    const setTimeoutFn = opts.setTimeout || setTimeout;
    const clearTimeoutFn = opts.clearTimeout || clearTimeout;

    const host = String(opts.host || (win && win.location ? win.location.host : "default") || "default");
    const tabId = String(opts.tabId || makeTabId());
    const channelName = `mgy-events-bus-v1:${host}`;
    const lockName = `mgy-events-leader-v1:${host}`;
    const leaseKey = `mgy_events_leader_v1:${host}`;

    let callbacks = {
      onAcquireLeader: null,
      onReleaseLeader: null,
      onRemoteOpen: null,
      onRemoteFrame: null,
      onRemoteClose: null,
      onLeaderState: null,
      onCommandReconnect: null,
      onAuxMessage: null,
      getLeaderState: null,
    };

    let initialized = false;
    let destroyed = false;
    let active = false;
    let isLeader = false;
    let leaderId = null;
    let lastLeaderSeenAt = 0;
    let leaderConnected = false;
    let lockReleaseFn = null;
    let lockAcquiring = false;
    let channel = null;
    let monitorTimer = null;
    let reconnectAckTimer = null;
    const peers = new Map(); // tabId -> { visible, focused, ts }

    function isVisible() {
      if (!doc) return true;
      return doc.visibilityState !== "hidden";
    }

    function isFocused() {
      if (!isVisible()) return false;
      if (doc && typeof doc.hasFocus === "function") {
        try { return Boolean(doc.hasFocus()); } catch (_) {}
      }
      return true;
    }

    function post(msg) {
      if (!channel) return;
      try {
        channel.postMessage({ ...msg, from: tabId, ts: nowFn() });
      } catch (_) {}
    }

    function readLease() {
      if (!storage) return null;
      try {
        const raw = storage.getItem(leaseKey);
        if (!raw) return null;
        const parsed = JSON.parse(raw);
        if (parsed && typeof parsed.id === "string" && typeof parsed.ts === "number") {
          return parsed;
        }
      } catch (_) {}
      return null;
    }

    function writeLease(id, ts) {
      if (!storage) return;
      try {
        storage.setItem(leaseKey, JSON.stringify({ id, ts }));
      } catch (_) {}
    }

    function clearOwnLease() {
      if (!storage) return;
      try {
        const cur = readLease();
        if (cur && cur.id === tabId) {
          storage.removeItem(leaseKey);
        }
      } catch (_) {}
    }

    function prunePeers() {
      const cutoff = nowFn() - PEER_TTL_MS;
      for (const [id, info] of peers.entries()) {
        if (!info || info.ts < cutoff) peers.delete(id);
      }
    }

    function hasFocusedPeer() {
      prunePeers();
      for (const info of peers.values()) {
        if (info && info.visible && info.focused) return true;
      }
      return false;
    }

    function broadcastPeerState() {
      post({
        type: "peer_state",
        visible: isVisible(),
        focused: isFocused(),
      });
    }

    function buildLeaderSnapshot() {
      const extra = typeof callbacks.getLeaderState === "function" ? (callbacks.getLeaderState() || {}) : {};
      return {
        connected: Boolean(extra.connected),
        linkHealth: extra.linkHealth || null,
        lastRev: extra.lastRev !== undefined ? extra.lastRev : null,
      };
    }

    function broadcastLeaderState() {
      if (!isLeader) return;
      const snap = buildLeaderSnapshot();
      leaderConnected = snap.connected;
      if (!locks) writeLease(tabId, nowFn());
      post({
        type: "leader_state",
        connected: snap.connected,
        linkHealth: snap.linkHealth,
        lastRev: snap.lastRev,
      });
    }

    function clearReconnectAckTimer() {
      if (reconnectAckTimer) {
        clearTimeoutFn(reconnectAckTimer);
        reconnectAckTimer = null;
      }
    }

    function enterLeader() {
      if (destroyed || !active) {
        releaseLockOnly();
        return;
      }
      if (isLeader) return;
      isLeader = true;
      leaderId = tabId;
      lastLeaderSeenAt = nowFn();
      clearReconnectAckTimer();
      if (!locks) writeLease(tabId, nowFn());
      post({ type: "leader_claim", visible: isVisible() });
      try {
        callbacks.onAcquireLeader?.();
      } catch (_) {}
      broadcastLeaderState();
    }

    function releaseLockOnly() {
      if (lockReleaseFn) {
        const fn = lockReleaseFn;
        lockReleaseFn = null;
        try { fn(); } catch (_) {}
      }
    }

    function stepDown(broadcastBye) {
      if (!isLeader) {
        releaseLockOnly();
        return;
      }
      isLeader = false;
      leaderConnected = false;
      if (leaderId === tabId) leaderId = null;
      clearOwnLease();
      try {
        callbacks.onReleaseLeader?.();
      } catch (_) {}
      releaseLockOnly();
      if (broadcastBye) {
        post({ type: "leader_bye" });
      }
    }

    function shouldYieldToPeer(from) {
      if (!locks && storage) {
        const lease = readLease();
        if (lease && lease.id === from) return true;
        if (lease && lease.id === tabId && nowFn() - lease.ts < LEASE_TTL_MS) {
          return from < tabId;
        }
      }
      return from < tabId;
    }

    function tryAcquireLeadership(retriesLeft = 0) {
      if (destroyed || !active || isLeader) return;
      if (!channel) {
        // No BroadcastChannel support -> standalone mode (always leader while active).
        enterLeader();
        return;
      }
      if (locks) {
        if (lockAcquiring) return;
        lockAcquiring = true;
        try {
          const req = locks.request(lockName, { ifAvailable: true }, (lock) => {
            lockAcquiring = false;
            if (!lock) {
              if (retriesLeft > 0 && !destroyed && active && !isLeader) {
                setTimeoutFn(() => tryAcquireLeadership(retriesLeft - 1), retriesLeft > 1 ? 50 : 200);
              }
              return;
            }
            if (destroyed || !active) return;
            return new Promise((resolve) => {
              lockReleaseFn = resolve;
              enterLeader();
            });
          });
          if (req && typeof req.catch === "function") {
            req.catch(() => {
              lockAcquiring = false;
            });
          }
        } catch (_) {
          lockAcquiring = false;
          // Fallback to lease election if locks.request threw unexpectedly
          tryAcquireLeaseFallback();
        }
        return;
      }
      tryAcquireLeaseFallback();
    }

    function tryAcquireLeaseFallback() {
      if (destroyed || !active || isLeader) return;
      const now = nowFn();
      const lease = readLease();
      if (lease && lease.id !== tabId && now - lease.ts < LEASE_TTL_MS) {
        leaderId = lease.id;
        lastLeaderSeenAt = Math.max(lastLeaderSeenAt, lease.ts);
        return;
      }
      writeLease(tabId, now);
      const verify = readLease();
      if (!verify || verify.id === tabId) {
        enterLeader();
      }
    }

    function handleMessage(rawMsg) {
      if (destroyed || !rawMsg || typeof rawMsg !== "object") return;
      const from = rawMsg.from;
      if (!from || from === tabId) return;
      const ts = typeof rawMsg.ts === "number" ? rawMsg.ts : nowFn();

      switch (rawMsg.type) {
        case "peer_state":
          peers.set(from, {
            visible: Boolean(rawMsg.visible),
            focused: Boolean(rawMsg.focused),
            ts: nowFn(),
          });
          break;
        case "peer_bye":
          peers.delete(from);
          break;
        case "follower_hello":
          peers.set(from, {
            visible: Boolean(rawMsg.visible),
            focused: Boolean(rawMsg.focused),
            ts: nowFn(),
          });
          if (isLeader) {
            broadcastLeaderState();
          }
          break;
        case "leader_claim":
          if (isLeader) {
            if (shouldYieldToPeer(from)) {
              leaderId = from;
              lastLeaderSeenAt = nowFn();
              stepDown(false);
            } else {
              broadcastLeaderState();
            }
          } else {
            leaderId = from;
            lastLeaderSeenAt = nowFn();
          }
          break;
        case "leader_state":
          if (isLeader) {
            if (shouldYieldToPeer(from)) {
              leaderId = from;
              lastLeaderSeenAt = nowFn();
              leaderConnected = Boolean(rawMsg.connected);
              stepDown(false);
            } else {
              broadcastLeaderState();
              return;
            }
          }
          leaderId = from;
          lastLeaderSeenAt = nowFn();
          leaderConnected = Boolean(rawMsg.connected);
          clearReconnectAckTimer();
          if (active) {
            try {
              callbacks.onLeaderState?.({
                connected: Boolean(rawMsg.connected),
                linkHealth: rawMsg.linkHealth || null,
                lastRev: rawMsg.lastRev !== undefined ? rawMsg.lastRev : null,
                ts,
              });
            } catch (_) {}
          }
          break;
        case "leader_bye":
          peers.delete(from);
          if (leaderId === from) {
            leaderId = null;
            leaderConnected = false;
            lastLeaderSeenAt = 0;
          }
          if (active && !isLeader) {
            tryAcquireLeadership(2);
          }
          break;
        case "ws_open":
          leaderId = from;
          lastLeaderSeenAt = nowFn();
          leaderConnected = true;
          clearReconnectAckTimer();
          if (active && !isLeader) {
            try {
              callbacks.onRemoteOpen?.({
                linkHealth: rawMsg.linkHealth || null,
                lastRev: rawMsg.lastRev !== undefined ? rawMsg.lastRev : null,
              });
            } catch (_) {}
          }
          break;
        case "ws_frame":
          leaderId = from;
          lastLeaderSeenAt = nowFn();
          leaderConnected = true;
          if (active && !isLeader && rawMsg.frame) {
            try {
              callbacks.onRemoteFrame?.(rawMsg.frame);
            } catch (_) {}
          }
          break;
        case "ws_close":
          if (leaderId === from) {
            lastLeaderSeenAt = nowFn();
            leaderConnected = false;
          }
          if (active && !isLeader) {
            try {
              callbacks.onRemoteClose?.();
            } catch (_) {}
          }
          break;
        case "cmd_reconnect":
          if (isLeader) {
            try {
              callbacks.onCommandReconnect?.();
            } catch (_) {}
          }
          break;
        case "aux":
          if (rawMsg.kind) {
            try {
              callbacks.onAuxMessage?.(rawMsg.kind, rawMsg.payload);
            } catch (_) {}
          }
          break;
        default:
          break;
      }
    }

    function onMonitorTick() {
      if (destroyed) return;
      prunePeers();
      if (!active) return;
      if (isLeader) {
        broadcastLeaderState();
      } else {
        broadcastPeerState();
        const age = nowFn() - lastLeaderSeenAt;
        if (!leaderId || age >= LEASE_TTL_MS - 1000) {
          tryAcquireLeadership();
        }
      }
    }

    function onVisibilityOrFocus() {
      if (destroyed) return;
      broadcastPeerState();
      if (active && !isLeader && isVisible()) {
        post({ type: "follower_hello", visible: isVisible(), focused: isFocused() });
      }
    }

    function onPageHide() {
      if (destroyed) return;
      post({ type: "peer_bye" });
      if (isLeader) {
        stepDown(true);
      }
    }

    function onPageShow(event) {
      if (destroyed) return;
      if (event && event.persisted && active && !isLeader) {
        post({ type: "follower_hello", visible: isVisible(), focused: isFocused() });
        tryAcquireLeadership();
      }
    }

    function init(cbs = {}) {
      callbacks = { ...callbacks, ...cbs };
      if (initialized) return api;
      initialized = true;

      if (BC) {
        try {
          channel = new BC(channelName);
          channel.onmessage = (ev) => handleMessage(ev && ev.data ? ev.data : ev);
        } catch (_) {
          channel = null;
        }
      }

      if (doc && typeof doc.addEventListener === "function") {
        doc.addEventListener("visibilitychange", onVisibilityOrFocus);
      }
      if (win && typeof win.addEventListener === "function") {
        win.addEventListener("focus", onVisibilityOrFocus);
        win.addEventListener("blur", onVisibilityOrFocus);
        win.addEventListener("pagehide", onPageHide);
        win.addEventListener("beforeunload", onPageHide);
        win.addEventListener("pageshow", onPageShow);
      }

      if (channel) {
        monitorTimer = setIntervalFn(onMonitorTick, LEASE_RENEW_MS);
      }
      return api;
    }

    function setActive(wantActive) {
      const next = Boolean(wantActive);
      if (next === active) {
        if (next && !isLeader) {
          const age = nowFn() - lastLeaderSeenAt;
          if (!leaderId || age >= LEASE_TTL_MS - 1000) {
            tryAcquireLeadership();
          } else {
            post({ type: "follower_hello", visible: isVisible(), focused: isFocused() });
          }
        }
        return;
      }
      active = next;
      if (active) {
        broadcastPeerState();
        if (!channel) {
          enterLeader();
          return;
        }
        post({ type: "follower_hello", visible: isVisible(), focused: isFocused() });
        tryAcquireLeadership();
      } else {
        clearReconnectAckTimer();
        if (isLeader) {
          stepDown(true);
        }
      }
    }

    function notifyOpen() {
      if (!isLeader) return;
      const snap = buildLeaderSnapshot();
      leaderConnected = true;
      if (!locks) writeLease(tabId, nowFn());
      post({
        type: "ws_open",
        linkHealth: snap.linkHealth,
        lastRev: snap.lastRev,
      });
    }

    function broadcastFrame(frame) {
      if (!isLeader || !frame) return;
      lastLeaderSeenAt = nowFn();
      post({ type: "ws_frame", frame });
    }

    function notifyClose() {
      if (!isLeader) return;
      leaderConnected = false;
      post({ type: "ws_close" });
    }

    function broadcastAux(kind, payload) {
      if (!kind || !channel) return;
      post({ type: "aux", kind, payload });
    }

    function requestReconnect() {
      if (!active) return;
      if (isLeader || !channel) {
        try { callbacks.onCommandReconnect?.(); } catch (_) {}
        return;
      }
      post({ type: "cmd_reconnect" });
      clearReconnectAckTimer();
      reconnectAckTimer = setTimeoutFn(() => {
        reconnectAckTimer = null;
        if (!destroyed && active && !isLeader && (!leaderConnected || nowFn() - lastLeaderSeenAt >= LEASE_RENEW_MS)) {
          tryAcquireLeadership();
        }
      }, RECONNECT_ACK_MS);
    }

    function isFollowingHealthyLeader() {
      if (isLeader || !channel || !leaderId || !leaderConnected) return false;
      return nowFn() - lastLeaderSeenAt < LEASE_TTL_MS;
    }

    function destroy() {
      if (destroyed) return;
      destroyed = true;
      clearReconnectAckTimer();
      if (monitorTimer) {
        clearIntervalFn(monitorTimer);
        monitorTimer = null;
      }
      if (isLeader) {
        stepDown(true);
      } else {
        post({ type: "peer_bye" });
      }
      if (channel) {
        try { channel.close(); } catch (_) {}
        channel = null;
      }
      if (doc && typeof doc.removeEventListener === "function") {
        doc.removeEventListener("visibilitychange", onVisibilityOrFocus);
      }
      if (win && typeof win.removeEventListener === "function") {
        win.removeEventListener("focus", onVisibilityOrFocus);
        win.removeEventListener("blur", onVisibilityOrFocus);
        win.removeEventListener("pagehide", onPageHide);
        win.removeEventListener("beforeunload", onPageHide);
        win.removeEventListener("pageshow", onPageShow);
      }
    }

    const api = {
      tabId,
      init,
      setActive,
      notifyOpen,
      broadcastFrame,
      notifyClose,
      broadcastAux,
      requestReconnect,
      isLeader: () => isLeader,
      isActive: () => active,
      getLeaderId: () => leaderId,
      isFollowingHealthyLeader,
      hasFocusedPeer,
      destroy,
      _tickForTest: onMonitorTick,
    };
    return api;
  }

  const singleton = createController();
  singleton.createController = createController;
  if (typeof window !== "undefined") {
    window.MgyEventsBus = singleton;
  }
})();
