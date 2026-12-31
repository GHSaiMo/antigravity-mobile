// Antigravity Mobile Gateway - Web & PWA Client

// --- Global Auth Token Interceptor & 401 Handler (C-1) ---
// Web/PWA relies on HttpOnly Session Cookie (agy_dt) automatically managed by the browser.
// Secret tokens are not kept in localStorage to eliminate token theft via XSS.
const originalFetch = window.fetch;
function hasExplicitGatewayAuthError(response) {
  try {
    const h = response && response.headers && typeof response.headers.get === "function"
      ? (response.headers.get("X-Mgy-Auth-Error") || response.headers.get("X-Mgy-Error") || "").trim()
      : "";
    return Boolean(h && /^(?:unauthorized|invalid_auth|invalid_token|revoked|missing_token|e2ee_unauthenticated)/i.test(h));
  } catch (_) {
    return false;
  }
}

function isNonSessionAuth401Path(rawUrl, response = null) {
  try {
    const parsed = new URL(rawUrl, window.location.origin);
    if (parsed.origin !== window.location.origin) return true;
    const pathname = parsed.pathname;
    if (
      pathname === "/api/v1/auth/pair" ||
      pathname === "/gateway/diagnostics/logs" ||
      pathname === "/gateway/diagnostics/client-reports"
    ) {
      return true;
    }
    if (
      /^\/gateway\/(?:plugins|mcp|oauth|marketplace|desktop|self|sidecar-ui|dev-preview)(?:\/|$)/.test(pathname) ||
      /^\/api\/v1\/cockpit(?:\/|$)/.test(pathname)
    ) {
      return !hasExplicitGatewayAuthError(response);
    }
    return false;
  } catch (_) {
    return String(rawUrl || "").includes("/api/v1/auth/pair");
  }
}

function classifyDiagFileTransfer(rawUrl) {
  try {
    const u = new URL(rawUrl, window.location.origin);
    const p = u.pathname || "";
    if (p.startsWith("/api/v1/files/")) {
      const uriParam = u.searchParams.get("uri") || "";
      const cleanUri = uriParam.split("#")[0].split("?")[0];
      const base = cleanUri.split(/[\\/]/).filter(Boolean).pop() || p;
      return { tag: "File", op: p.slice("/api/v1/files/".length) || "file", label: base.slice(0, 80) };
    }
    if (p === "/api/v1/attachments" || p.startsWith("/api/v1/attachments/")) {
      return { tag: "Attachment", op: "attachment", label: p.slice("/api/v1/attachments".length) || "upload" };
    }
  } catch (_) {}
  return null;
}

window.fetch = async function (url, options = {}) {
  const skipGlobal401 = Boolean(options && typeof options === "object" && options._mgySkipGlobal401);
  let fetchOptions = options;
  if (skipGlobal401) {
    fetchOptions = { ...options };
    delete fetchOptions._mgySkipGlobal401;
  }
  const reqUrlStr = typeof url === "string" ? url : (url && typeof url.url === "string" ? url.url : "");
  const fileDiag = reqUrlStr ? classifyDiagFileTransfer(reqUrlStr) : null;
  const startedAt = fileDiag ? performance.now() : 0;
  let response;
  try {
    response = await originalFetch(url, fetchOptions);
  } catch (err) {
    if (fileDiag && err?.name !== "AbortError") {
      const ms = Math.round(performance.now() - startedAt);
      window.MgyDiagLogs?.record?.(
        "ERROR",
        fileDiag.tag,
        `${fileDiag.op} failed file=${fileDiag.label} ms=${ms} | ${err?.message || String(err)}`
      );
    }
    throw err;
  }
  if (fileDiag) {
    const ms = Math.round(performance.now() - startedAt);
    if (!response.ok) {
      window.MgyDiagLogs?.record?.(
        "ERROR",
        fileDiag.tag,
        `${fileDiag.op} HTTP ${response.status} file=${fileDiag.label} ms=${ms}`
      );
    } else if (ms >= 2000) {
      window.MgyDiagLogs?.record?.(
        "WARN",
        fileDiag.tag,
        `${fileDiag.op} slow file=${fileDiag.label} ms=${ms}`
      );
    }
  }

  // Auto trigger pairing sheet if 401 Unauthorized encountered on protected session API routes
  if (response.status === 401 && !skipGlobal401 && reqUrlStr && !isNonSessionAuth401Path(reqUrlStr, response)) {
    console.warn("[Auth] 401 Unauthorized received for:", reqUrlStr);
    try {
      localStorage.removeItem("agy_paired");
      localStorage.removeItem("agy_device_id");
      localStorage.removeItem("agy_device_token");
    } catch (_) {}
    purgeAuthSessionData(false).catch(() => {});
    if (typeof updateAuthUI === "function") updateAuthUI();
    const inputEl = document.getElementById("input-pairing-code");
    const hasCode = inputEl && inputEl.value.trim().length > 0;
    if (!hasCode && typeof openPairingSheet === "function") {
      openPairingSheet("设备凭据已失效或被网关吊销，请重新配对");
    } else if (typeof openPairingSheet === "function") {
      openPairingSheet();
    }
  }

  return response;
};

// One-time purge of legacy token from localStorage
try {
  if (localStorage.getItem("agy_device_token")) {
    localStorage.setItem("agy_paired", "1");
    localStorage.removeItem("agy_device_token");
  }
} catch (_) {}

function isDevicePaired() {
  try {
    return localStorage.getItem("agy_paired") === "1" || !!localStorage.getItem("agy_device_id");
  } catch (_) {
    return false;
  }
}

let activeCascadeId = null;
let pollTimer = null;
let currentTrajectories = {};
let availableModels = [];
let sessionStepsCache = {};
const MAX_SESSION_STEPS_CACHE = 10;
const sessionStepsLRU = [];

// --- CSP-Safe On-Demand Lazy Script Loader (#11.2) ---
// Keeps secondary modal/feature JS (~400 KB raw) off the critical boot path while
// preserving strict script-src 'self' CSP and exact sw.js ?v=N Cache-First parity.
const LAZY_SCRIPT_URLS = {
  cockpit: "/js/cockpit.js?v=72",
  phase4: "/js/phase4.js?v=21",
  workflows: "/js/workflows.js?v=10",
  hub_devices: "/js/shared/hub_devices.js?v=8",
  share_card: "/js/shared/share_card.js?v=13",
  git: "/js/git.js?v=19",
  changes: "/js/changes.js?v=5",
  scan: "/js/scan.js?v=4",
  revert_sheet: "/js/shared/revert_sheet.js?v=6",
  egg: "/js/egg.js?v=2",
};

const _lazyScriptLoaded = new Set();
const _lazyScriptInFlight = new Map();
const _lazyFeatureInited = new Set();

function loadLazyScript(src) {
  if (typeof src !== "string" || !src.startsWith("/") || src.startsWith("//")) {
    return Promise.resolve(false);
  }
  if (_lazyScriptLoaded.has(src)) return Promise.resolve(true);
  if (_lazyScriptInFlight.has(src)) return _lazyScriptInFlight.get(src);
  if (typeof document === "undefined" || !document.head) return Promise.resolve(false);

  // If already present as a static <script> tag (e.g. test harness), treat as loaded.
  const basePath = src.split("?")[0];
  const existingTag = typeof document.querySelector === "function"
    ? document.querySelector(`script[src^="${basePath}"]`)
    : null;
  if (existingTag && existingTag.dataset?.mgyLazyState !== "loading" && existingTag.dataset?.mgyLazyState !== "failed") {
    _lazyScriptLoaded.add(src);
    return Promise.resolve(true);
  }

  const p = new Promise((resolve) => {
    const s = document.createElement("script");
    s.src = src;
    s.async = true;
    if (s.dataset) s.dataset.mgyLazyState = "loading";
    s.onload = () => {
      if (s.dataset) s.dataset.mgyLazyState = "loaded";
      _lazyScriptLoaded.add(src);
      _lazyScriptInFlight.delete(src);
      resolve(true);
    };
    s.onerror = () => {
      if (s.dataset) s.dataset.mgyLazyState = "failed";
      _lazyScriptInFlight.delete(src);
      try {
        if (typeof s.remove === "function") s.remove();
        else if (s.parentNode && typeof s.parentNode.removeChild === "function") s.parentNode.removeChild(s);
      } catch (_) {}
      resolve(false);
    };
    document.head.appendChild(s);
  });
  _lazyScriptInFlight.set(src, p);
  return p;
}

async function ensureLazyFeature(key) {
  const url = LAZY_SCRIPT_URLS[key];
  if (!url) return false;
  const ok = await loadLazyScript(url);
  if (!ok) return false;
  if (!_lazyFeatureInited.has(key)) {
    _lazyFeatureInited.add(key);
    try {
      if (key === "cockpit" && typeof initQuotaModule === "function") initQuotaModule();
      else if (key === "workflows" && typeof initWorkflowTemplates === "function") initWorkflowTemplates();
      else if (key === "git" && typeof initGitSheet === "function") initGitSheet();
      else if (key === "changes" && typeof initChangesSheet === "function") initChangesSheet();
      else if (key === "scan" && typeof initPairingScan === "function") initPairingScan();
    } catch (_) {}
  }
  return true;
}

window.LAZY_SCRIPT_URLS = LAZY_SCRIPT_URLS;
window.loadLazyScript = loadLazyScript;
window.ensureLazyFeature = ensureLazyFeature;

window.getActiveCascadeId = () => activeCascadeId;
window.getCurrentTrajectories = () => currentTrajectories;
window.getSessionStepsCache = (cascadeId) => (cascadeId ? sessionStepsCache[cascadeId] : sessionStepsCache);
try {
  Object.defineProperty(window, "activeCascadeId", {
    get: () => activeCascadeId,
    set: (v) => { activeCascadeId = v; },
    configurable: true,
  });
  Object.defineProperty(window, "currentTrajectories", {
    get: () => currentTrajectories,
    set: (v) => { currentTrajectories = v; },
    configurable: true,
  });
} catch (_) {}

// --- IndexedDB Persistent Steps Cache (P1 / B-3) ---
const PersistentStepsCache = {
  dbPromise: null,
  resetDB() {
    this.dbPromise = null;
  },
  getDB() {
    if (!this.dbPromise) {
      this.dbPromise = new Promise((resolve) => {
        if (typeof window === "undefined" || !window.indexedDB) {
          this.dbPromise = null;
          return resolve(null);
        }
        try {
          const req = indexedDB.open("agy_sessions_db", 1);
          req.onupgradeneeded = (e) => {
            const db = e.target.result;
            if (!db.objectStoreNames.contains("session_steps")) {
              db.createObjectStore("session_steps", { keyPath: "cascadeId" });
            }
          };
          req.onsuccess = () => {
            const db = req.result;
            if (db) {
              db.onclose = () => { this.dbPromise = null; };
              db.onversionchange = () => {
                try { db.close(); } catch (_) {}
                this.dbPromise = null;
              };
            }
            resolve(db);
          };
          req.onerror = () => {
            this.dbPromise = null;
            resolve(null);
          };
          req.onblocked = () => {
            this.dbPromise = null;
            resolve(null);
          };
        } catch (_) {
          this.dbPromise = null;
          resolve(null);
        }
      });
    }
    return this.dbPromise;
  },
  // The stream re-renders several times per second while an agent runs; each IndexedDB put
  // structured-clones the whole step list, so writes are coalesced per session (latest wins).
  pending: new Map(),
  flushTimer: null,
  WRITE_INTERVAL_MS: 1500,
  MAX_SESSIONS: 200,
  LRU_KEY: "agy_steps_cache_lru",
  RETENTION_DAYS_KEY: "mgy_cache_retention_days",
  MEDIA_MAX_MB_KEY: "mgy_media_cache_max_mb",
  getRetentionDays() {
    try {
      const v = Number(localStorage.getItem(this.RETENTION_DAYS_KEY) || "2");
      return Number.isFinite(v) && v >= 1 && v <= 30 ? Math.round(v) : 2;
    } catch (_) { return 2; }
  },
  setRetentionDays(days) {
    const clamped = Math.max(1, Math.min(30, Math.round(Number(days) || 2)));
    try { localStorage.setItem(this.RETENTION_DAYS_KEY, String(clamped)); } catch (_) {}
    this.pruneExpired().catch(() => {});
    return clamped;
  },
  getMediaMaxMB() {
    try {
      const v = Number(localStorage.getItem(this.MEDIA_MAX_MB_KEY) || "1024");
      return Number.isFinite(v) && v >= 100 && v <= 4096 ? Math.round(v) : 1024;
    } catch (_) { return 1024; }
  },
  setMediaMaxMB(mb) {
    const clamped = Math.max(100, Math.min(4096, Math.round(Number(mb) || 1024)));
    try { localStorage.setItem(this.MEDIA_MAX_MB_KEY, String(clamped)); } catch (_) {}
    this.pruneExpired().catch(() => {});
    return clamped;
  },
  async pruneExpired() {
    const cutoffMs = Date.now() - this.getRetentionDays() * 86400 * 1000;
    const deletedIds = new Set();
    const db = await this.getDB();
    if (db) {
      await new Promise((resolve) => {
        try {
          const tx = db.transaction("session_steps", "readwrite");
          const store = tx.objectStore("session_steps");
          const req = store.openCursor();
          req.onsuccess = (ev) => {
            const cursor = ev.target.result;
            if (!cursor) { resolve(); return; }
            const val = cursor.value;
            if (val && typeof val.updatedAt === "number" && val.updatedAt > 0 && val.updatedAt < cutoffMs) {
              if (val.cascadeId) deletedIds.add(val.cascadeId);
              cursor.delete();
            }
            cursor.continue();
          };
          req.onerror = () => resolve();
        } catch (_) { resolve(); }
      });
    }
    if (deletedIds.size > 0) {
      try {
        const ids = JSON.parse(localStorage.getItem(this.LRU_KEY) || "[]");
        if (Array.isArray(ids)) {
          localStorage.setItem(this.LRU_KEY, JSON.stringify(ids.filter((id) => !deletedIds.has(id))));
        }
      } catch (_) {}
    }
    if (typeof caches !== "undefined") {
      try {
        const cache = await caches.open("mgy-media-cache-v1");
        const reqs = await cache.keys();
        const maxBytes = this.getMediaMaxMB() * 1024 * 1024;
        const surviving = [];
        let totalBytes = 0;
        for (const req of reqs) {
          const res = await cache.match(req);
          const cachedAt = Number(res?.headers?.get("x-mgy-cached-at") || "0");
          if (cachedAt > 0 && cachedAt < cutoffMs) {
            await cache.delete(req);
            continue;
          }
          const headerBytes = Number(res?.headers?.get("x-mgy-cached-bytes") || res?.headers?.get("content-length") || "0");
          const sizeBytes = Number.isFinite(headerBytes) && headerBytes > 0 ? headerBytes : 0;
          totalBytes += sizeBytes;
          surviving.push({ req, cachedAt, sizeBytes });
        }
        if (totalBytes > maxBytes && surviving.length > 0) {
          surviving.sort((a, b) => a.cachedAt - b.cachedAt);
          for (const item of surviving) {
            if (totalBytes <= maxBytes) break;
            await cache.delete(item.req);
            totalBytes -= item.sizeBytes;
          }
        }
      } catch (_) {}
    }
  },

  schedule(cascadeId, data) {
    if (!cascadeId || !data) return;
    this.pending.set(cascadeId, data);
    // Defer synchronous Structured Clone IDB writes while actively streaming;
    // snapshots remain readable via this.pending and flush on turn completion, route leave, or visibilitychange:hidden.
    if (data.isRunning) return;
    if (!this.flushTimer) {
      this.flushTimer = setTimeout(() => this.flush(), this.WRITE_INTERVAL_MS);
    }
  },
  flush() {
    if (this.flushTimer) {
      clearTimeout(this.flushTimer);
      this.flushTimer = null;
    }
    const entries = Array.from(this.pending.entries());
    this.pending.clear();
    for (const [id, data] of entries) {
      this.set(id, data);
    }
  },
  // Keeps the store bounded: remembers write order in localStorage and drops the oldest sessions.
  touchLRU(cascadeId) {
    let ids = [];
    try {
      ids = JSON.parse(localStorage.getItem(this.LRU_KEY) || "[]");
    } catch (_) {}
    ids = ids.filter((id) => id !== cascadeId);
    ids.push(cascadeId);
    const evicted = ids.length > this.MAX_SESSIONS ? ids.splice(0, ids.length - this.MAX_SESSIONS) : [];
    try {
      localStorage.setItem(this.LRU_KEY, JSON.stringify(ids));
    } catch (_) {}
    for (const id of evicted) {
      if (id !== activeCascadeId) this.delete(id);
    }
  },

  async get(cascadeId) {
    if (!cascadeId) return null;
    if (this.pending.has(cascadeId)) return this.pending.get(cascadeId);
    const db = await this.getDB();
    if (!db) return null;
    return new Promise((resolve) => {
      try {
        const tx = db.transaction("session_steps", "readonly");
        const store = tx.objectStore("session_steps");
        const req = store.get(cascadeId);
        req.onsuccess = () => resolve(req.result?.data || null);
        req.onerror = () => resolve(null);
      } catch (err) {
        if (err && err.name === "InvalidStateError") this.resetDB();
        resolve(null);
      }
    });
  },
  async set(cascadeId, data) {
    if (!cascadeId || !data) return;
    const db = await this.getDB();
    if (!db) return;
    try {
      const tx = db.transaction("session_steps", "readwrite");
      const store = tx.objectStore("session_steps");
      store.put({ cascadeId, data, updatedAt: Date.now() });
    } catch (err) {
      if (err && err.name === "InvalidStateError") this.resetDB();
    }
    this.touchLRU(cascadeId);
  },
  async delete(cascadeId) {
    if (!cascadeId) return;
    this.pending.delete(cascadeId);
    const db = await this.getDB();
    if (!db) return;
    try {
      const tx = db.transaction("session_steps", "readwrite");
      const store = tx.objectStore("session_steps");
      store.delete(cascadeId);
    } catch (err) {
      if (err && err.name === "InvalidStateError") this.resetDB();
    }
  },
  async clearAll() {
    if (this.flushTimer) {
      clearTimeout(this.flushTimer);
      this.flushTimer = null;
    }
    this.pending.clear();
    try {
      localStorage.removeItem(this.LRU_KEY);
    } catch (_) {}
    const db = await this.getDB();
    if (!db) return;
    return new Promise((resolve) => {
      try {
        const tx = db.transaction("session_steps", "readwrite");
        const store = tx.objectStore("session_steps");
        const req = store.clear();
        req.onsuccess = () => resolve();
        req.onerror = () => resolve();
      } catch (err) {
        if (err && err.name === "InvalidStateError") this.resetDB();
        resolve();
      }
    });
  }
};

function setSessionStepsCache(cascadeId, data) {
  if (!cascadeId) return;
  sessionStepsCache[cascadeId] = data;
  const idx = sessionStepsLRU.indexOf(cascadeId);
  if (idx !== -1) sessionStepsLRU.splice(idx, 1);
  sessionStepsLRU.push(cascadeId);
  while (sessionStepsLRU.length > MAX_SESSION_STEPS_CACHE) {
    const evictIdx = sessionStepsLRU.findIndex((id) => id && id !== activeCascadeId);
    if (evictIdx === -1) break;
    const [oldest] = sessionStepsLRU.splice(evictIdx, 1);
    if (oldest) {
      delete sessionStepsCache[oldest];
    }
  }
  // Persist to IndexedDB (coalesced) for zero-latency instant restores
  PersistentStepsCache.schedule(cascadeId, data);
}

// Write any coalesced session snapshots before the page is hidden or unloaded.
document.addEventListener("visibilitychange", () => {
  if (document.visibilityState === "hidden") PersistentStepsCache.flush();
});
window.addEventListener("pagehide", () => PersistentStepsCache.flush());
setTimeout(() => { PersistentStepsCache.pruneExpired().catch(() => {}); }, 2500);

async function purgeAuthSessionData(clearDrafts = false) {
  if (pollTimer) {
    clearInterval(pollTimer);
    pollTimer = null;
  }
  if (typeof closeActiveWs === "function") {
    try { closeActiveWs(); } catch (_) {}
  }
  if (typeof WebVoiceCallManager !== "undefined" && typeof WebVoiceCallManager.endCall === "function") {
    try { WebVoiceCallManager.endCall(); } catch (_) {}
  }
  if (typeof stopListEvents === "function") {
    try { stopListEvents(); } catch (_) {}
  }
  if (window.__MGY_E2EE__ && typeof window.__MGY_E2EE__.clearCreds === "function") {
    try { window.__MGY_E2EE__.clearCreds(); } catch (_) {}
  }
  if (window.Phase3) {
    try { window.Phase3.activeTerminalWs?.close?.(); } catch (_) {}
    window.Phase3.activeTerminalWs = null;
    try { window.Phase3.stopDictation?.(); } catch (_) {}
  }
  if (typeof SwarmManager !== "undefined" && SwarmManager.toggleSwarmModal) {
    try { SwarmManager.toggleSwarmModal(false); } catch (_) {}
  }
  if (window.GuestShareHost && typeof window.GuestShareHost.reset === "function") {
    try { window.GuestShareHost.reset(); } catch (_) {}
  }
  if (window.MgyComposerExtras && typeof window.MgyComposerExtras.stopAudioClipRecording === "function") {
    try { window.MgyComposerExtras.stopAudioClipRecording(true); } catch (_) {}
  }
  if (typeof abortAllPendingUploads === "function") {
    try { abortAllPendingUploads(); } catch (_) {}
  }
  sessionStepsCache = {};
  sessionStepsLRU.length = 0;
  currentTrajectories = {};
  _gatewayBootstrapPromise = null;
  _gatewayBootstrapFetchedAt = 0;
  if (typeof streamResumeCache !== "undefined" && streamResumeCache?.clear) streamResumeCache.clear();
  if (typeof mdContentCache !== "undefined" && mdContentCache?.clear) mdContentCache.clear();
  if (typeof agentEmbedContentCache !== "undefined" && agentEmbedContentCache?.clear) agentEmbedContentCache.clear();
  if (typeof window.clearMediaCaches === "function") {
    try { window.clearMediaCaches(); } catch (_) {}
  } else if (typeof clearMarkdownCache === "function") {
    clearMarkdownCache();
  } else if (typeof markdownCache !== "undefined" && markdownCache?.clear) {
    markdownCache.clear();
  }
  if (typeof window.clearChatMemoryCaches === "function") {
    try { window.clearChatMemoryCaches(); } catch (_) {}
  }
  if (typeof window.clearInitMemoryCaches === "function") {
    try { window.clearInitMemoryCaches(); } catch (_) {}
  }
  if (window.V233 && typeof window.V233.clearCaches === "function") {
    try { window.V233.clearCaches(); } catch (_) {}
  }
  if (typeof changesFullCache !== "undefined" && changesFullCache?.clear) {
    try { changesFullCache.clear(); } catch (_) {}
  }
  const swarmMgr = window.SwarmManager || (typeof SwarmManager !== "undefined" ? SwarmManager : null);
  if (swarmMgr && typeof swarmMgr.reset === "function") {
    try { swarmMgr.reset(); } catch (_) {}
  }
  if (window.CIRunsManager && typeof window.CIRunsManager.reset === "function") {
    try { window.CIRunsManager.reset(); } catch (_) {}
  }
  if (typeof ScheduledQueueManager !== "undefined" && typeof ScheduledQueueManager.init === "function") {
    try { ScheduledQueueManager.init(""); } catch (_) {}
  }
  if (typeof LocalQueueManager !== "undefined" && typeof LocalQueueManager.init === "function") {
    try { LocalQueueManager.init(""); } catch (_) {}
  }
  if (typeof RunningTasksManager !== "undefined" && typeof RunningTasksManager.init === "function") {
    try { RunningTasksManager.init(null); } catch (_) {}
  }
  if (window.MgyTurnOutline && typeof window.MgyTurnOutline.reset === "function") {
    try { window.MgyTurnOutline.reset(true); } catch (_) {}
  }
  if (clearDrafts) {
    try {
      window.MgyDraftsSync?.clearAllLocal?.();
      localStorage.removeItem("agy_session_drafts");
      localStorage.removeItem("agy_steps_cache_lru");
      for (let i = localStorage.length - 1; i >= 0; i--) {
        const k = localStorage.key(i);
        if (k && (
          k.startsWith("agy_queue_") ||
          k.startsWith("running-tasks-card-expanded-") ||
          k.startsWith("scheduled-messages-card-expanded-") ||
          k.startsWith("queued-messages-card-expanded-")
        )) {
          localStorage.removeItem(k);
        }
      }
    } catch (_) {}
    if (typeof caches !== "undefined" && typeof caches.delete === "function") {
      caches.delete("mgy-media-cache-v1").catch(() => {});
    }
  }
  await PersistentStepsCache.clearAll();
}

// --- Session Drafts Manager (Backed by Cross-Device MgyDraftsSync) ---
function getConversationDraftMeta(cascadeId) {
  if (!cascadeId || typeof currentTrajectories !== "object" || !currentTrajectories) return null;
  const summary = currentTrajectories[cascadeId];
  if (!summary) return null;
  const wsUri = summary.workspaceUris?.[0] || summary.workspaces?.[0]?.workspaceFolderAbsoluteUri || "";
  const wsName = summary.workspaceName || wsUri.split("/").filter(Boolean).pop() || "";
  const title = summary.annotations?.title || summary.summary || "";
  return { workspaceUri: wsUri, workspaceName: wsName, title };
}

function getActiveDraftScopeKey() {
  if (activeCascadeId) {
    return window.MgyDraftsSync ? window.MgyDraftsSync.scopeForConversation(activeCascadeId) : `conv:${activeCascadeId}`;
  }
  if (typeof activeDraftSession !== "undefined" && activeDraftSession) {
    if (!activeDraftSession.draftScopeKey && window.MgyDraftsSync) {
      activeDraftSession.draftScopeKey = window.MgyDraftsSync.createSessionScope();
    }
    return activeDraftSession.draftScopeKey || "";
  }
  return "";
}
window.getActiveDraftScopeKey = getActiveDraftScopeKey;

function getActiveDraftMeta(scopeKey) {
  const sk = scopeKey || getActiveDraftScopeKey();
  if (!sk) return null;
  if (sk.startsWith("conv:")) {
    return getConversationDraftMeta(sk.slice(5));
  }
  if (typeof activeDraftSession !== "undefined" && activeDraftSession && (!activeDraftSession.draftScopeKey || activeDraftSession.draftScopeKey === sk)) {
    const isPure = Boolean(activeDraftSession.isPure);
    return {
      workspaceUri: isPure ? "" : (activeDraftSession.uri || ""),
      workspaceName: isPure ? "" : (activeDraftSession.name || ""),
    };
  }
  const existing = window.MgyDraftsSync?.getDraft?.(sk);
  if (existing) {
    return {
      workspaceUri: existing.workspaceUri || "",
      workspaceName: existing.workspaceName || "",
      title: existing.title || "",
    };
  }
  return null;
}
window.getActiveDraftMeta = getActiveDraftMeta;

const DraftManager = {
  get(cascadeId) {
    if (!cascadeId) return "";
    if (window.MgyDraftsSync) {
      const d = window.MgyDraftsSync.getConversationDraft(cascadeId);
      return d && typeof d.text === "string" ? d.text : "";
    }
    const drafts = this.getAll();
    return drafts[cascadeId] || "";
  },
  getDraft(cascadeId) {
    if (!cascadeId) return null;
    if (window.MgyDraftsSync) {
      return window.MgyDraftsSync.getConversationDraft(cascadeId);
    }
    const txt = this.get(cascadeId);
    return txt ? { scopeKey: `conv:${cascadeId}`, text: txt, attachments: [] } : null;
  },
  has(cascadeId) {
    if (!cascadeId) return false;
    if (window.MgyDraftsSync) {
      return window.MgyDraftsSync.hasConversationDraft(cascadeId);
    }
    return !!this.get(cascadeId).trim();
  },
  set(cascadeId, text, options = {}) {
    if (!cascadeId) return;
    if (window.MgyDraftsSync) {
      const sk = window.MgyDraftsSync.scopeForConversation(cascadeId);
      window.MgyDraftsSync.updateText(sk, typeof text === "string" ? text : "", getConversationDraftMeta(cascadeId), options);
      return;
    }
    const drafts = this.getAll();
    if (text && text.trim()) {
      drafts[cascadeId] = text;
    } else {
      delete drafts[cascadeId];
    }
    try {
      localStorage.setItem("agy_session_drafts", JSON.stringify(drafts));
    } catch (_) {}
  },
  clear(cascadeId, options = {}) {
    if (!cascadeId) return;
    if (window.MgyDraftsSync) {
      const sk = window.MgyDraftsSync.scopeForConversation(cascadeId);
      window.MgyDraftsSync.clearDraft(sk, options);
      return;
    }
    const drafts = this.getAll();
    if (drafts[cascadeId]) {
      delete drafts[cascadeId];
      try {
        localStorage.setItem("agy_session_drafts", JSON.stringify(drafts));
      } catch (_) {}
    }
  },
  getAll() {
    if (window.MgyDraftsSync) {
      const out = {};
      for (const d of window.MgyDraftsSync.listActiveDrafts()) {
        if (window.MgyDraftsSync.isConversationScope(d.scopeKey) && d.text && d.text.trim()) {
          out[window.MgyDraftsSync.conversationIdFromScope(d.scopeKey)] = d.text;
        }
      }
      return out;
    }
    try {
      return JSON.parse(localStorage.getItem("agy_session_drafts") || "{}");
    } catch (_) {
      return {};
    }
  }
};

// Active model & Image attachments state
let activeModel = (() => {
  try {
    return localStorage.getItem("agy_active_model") || (typeof getFavoriteModel === "function" ? getFavoriteModel(1) : "gemini-4-neon-high");
  } catch (_) {
    return typeof getFavoriteModel === "function" ? getFavoriteModel(1) : "gemini-4-neon-high";
  }
})();
let hasUserManuallySelectedModel = false;
let hasResolvedSessionModel = false;
let pendingImages = []; // [{ id, name, mimeType, base64Data, previewUrl }]
let pendingAttachments = []; // [{ id, name, size, kind }]

// iOS Haptic Simulation & App Badge helpers
function triggerHaptic(type = "light") {
  if (navigator.vibrate) {
    try {
      if (type === "light") navigator.vibrate(10);
      else if (type === "selection") navigator.vibrate(8);
      else if (type === "medium") navigator.vibrate(22);
      else if (type === "heavy") navigator.vibrate(40);
      else if (type === "success") navigator.vibrate([12, 45, 18]);
    } catch (_) {}
  }
}

function updateAppBadge(count) {
  if ("setAppBadge" in navigator) {
    if (count > 0) navigator.setAppBadge(count).catch(() => {});
    else navigator.clearAppBadge().catch(() => {});
  }
}

function clearAppBadge() {
  if ("clearAppBadge" in navigator) {
    navigator.clearAppBadge().catch(() => {});
  }
}

function updateAppBadgeFromList(items) {
  let unreadCount = 0;
  for (const item of items) {
    if (item.needsInput || isConversationUnread(item)) {
      unreadCount++;
    }
  }
  updateAppBadge(unreadCount);
}

function updateModelSwitchUI() {
  const btn = document.getElementById("btn-model-switch");
  const text = document.getElementById("model-switch-text");
  if (!btn || !text) return;

  const kind = typeof modelProviderKind === "function" ? modelProviderKind(activeModel) : "gemini";
  const label = typeof compactModelDisplayName === "function" ? compactModelDisplayName(activeModel) : modelProviderLabel(activeModel);
  const name = modelDisplayName(activeModel);
  const xhighRank = typeof EFFORT_RANK_XHIGH === "number" ? EFFORT_RANK_XHIGH : 5;
  const isXHigh = typeof modelEffortRank === "function" && modelEffortRank(activeModel) === xhighRank;
  const activeQuotaPct = typeof activeModelQuotaPercent === "function" ? activeModelQuotaPercent(activeModel) : null;
  const isLowQuota = activeQuotaPct !== null && activeQuotaPct <= 20;
  const chipClass = kind === "claude" ? "chip-claude" : (kind === "orchestrator" ? "chip-orchestrator" : (kind === "other" ? "chip-other" : "chip-gemini"));
  btn.className = `chip-pill chip-model-switch ${chipClass}${isXHigh ? " chip-xhigh" : ""}${isLowQuota ? " is-low-quota" : ""}`;
  text.textContent = label;
  const rawTitle = `当前模型: ${name} · 短按快切首选/次选 · 长按/右键手选模型`;
  btn.title = typeof t === "function" ? t(rawTitle) : rawTitle;
}

async function applySelectedModel(nextModelId) {
  activeModel = nextModelId;
  hasUserManuallySelectedModel = true;
  try { localStorage.setItem("agy_active_model", activeModel); } catch (_) {}
  updateModelSwitchUI();

  const newModelSelect = document.getElementById("new-model");
  if (newModelSelect) {
    newModelSelect.value = activeModel;
  }

  try {
    const extraHeaders = {};
    if (typeof activeCascadeId !== "undefined" && activeCascadeId && !String(activeCascadeId).startsWith("draft_")) {
      extraHeaders["X-Cascade-Id"] = activeCascadeId;
    }
    const writeModelValue = typeof modelWriteStateValueFor === "function"
      ? modelWriteStateValueFor(activeModel)
      : modelEnumFor(activeModel);
    await rpc("JetboxWriteState", {
      appState: {
        lastSelectedAgentModel: writeModelValue
      }
    }, extraHeaders);
  } catch (err) {
    console.warn("[Model] Failed to sync model to Language Server:", err);
  }
}

async function toggleModel() {
  await applySelectedModel(modelToggleTarget(activeModel));
}

async function selectModel(modelId) {
  if (!modelId || activeModel === modelId) return;
  await applySelectedModel(modelId);
}

// Prioritize the current conversation's resolved activeModel over the global desktopActiveModel
// (aligned with iOS/Android). Only fall back to desktopActiveModel for non-draft sessions before
// any session-specific model has been resolved.
function resolveAlignedConversationModel(payload, { isDraft = false } = {}) {
  const sessionModel = String(payload?.activeModel || "").trim();
  if (sessionModel) {
    hasResolvedSessionModel = true;
    return sessionModel;
  }
  if (isDraft || hasResolvedSessionModel) {
    return "";
  }
  return String(payload?.desktopActiveModel || "").trim();
}

function syncActiveModel(rawModel) {
  if (!rawModel || hasUserManuallySelectedModel) return;
  const target = resolveActiveModel(rawModel, activeModel);
  if (activeModel !== target) {
    activeModel = target;
    try { localStorage.setItem("agy_active_model", activeModel); } catch (_) {}
    updateModelSwitchUI();
    const newModelSelect = document.getElementById("new-model");
    if (newModelSelect) {
      newModelSelect.value = activeModel;
    }
  }
}


function formatAttachmentBytes(bytes) {
  if (!bytes || bytes <= 0) return "";
  if (bytes >= 1048576) return `${(bytes / 1048576).toFixed(1)} MB`;
  if (bytes >= 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${bytes} B`;
}

const cancelledTempUploadIds = new Set();
const pendingUploadControllers = new Map();

function abortPendingUpload(id) {
  if (!id) return;
  cancelledTempUploadIds.add(id);
  const ctrl = pendingUploadControllers.get(id);
  if (ctrl) {
    pendingUploadControllers.delete(id);
    try { ctrl.abort(); } catch (_) {}
  }
}

function abortAllPendingUploads() {
  for (const [id, ctrl] of pendingUploadControllers.entries()) {
    cancelledTempUploadIds.add(id);
    try { ctrl.abort(); } catch (_) {}
  }
  pendingUploadControllers.clear();
}

function resolveUploadImageFilename(file, uploadBlob) {
  const rawName = String(file?.name || "").trim();
  const transcodedToJpeg = Boolean(uploadBlob && uploadBlob !== file && String(uploadBlob.type || "").toLowerCase() === "image/jpeg");
  if (!rawName) {
    if (transcodedToJpeg || String(file?.type || "").toLowerCase() === "image/jpeg") return `image-${Date.now()}.jpg`;
    if (String(file?.type || "").toLowerCase() === "image/png") return `image-${Date.now()}.png`;
    if (String(file?.type || "").toLowerCase() === "image/webp") return `image-${Date.now()}.webp`;
    if (String(file?.type || "").toLowerCase() === "image/gif") return `image-${Date.now()}.gif`;
    return `image-${Date.now()}.jpg`;
  }
  if (transcodedToJpeg && !/\.(jpe?g)$/i.test(rawName)) {
    const base = rawName.replace(/\.[^./\\]+$/, "");
    return `${base || "image"}.jpg`;
  }
  return rawName;
}

function revokeMediaBlobUrl(urlOrItem) {
  const url = typeof urlOrItem === "string" ? urlOrItem : (urlOrItem && urlOrItem.previewUrl);
  if (url && String(url).startsWith("blob:")) {
    try { URL.revokeObjectURL(url); } catch (_) {}
  }
}

function clearPendingMedia() {
  for (const img of pendingImages) {
    if (img && img.uploading && img.id) abortPendingUpload(img.id);
    revokeMediaBlobUrl(img);
  }
  for (const att of pendingAttachments) {
    if (att && att.uploading && att.id) abortPendingUpload(att.id);
    revokeMediaBlobUrl(att);
  }
  pendingImages = [];
  pendingAttachments = [];
  renderImagePreviews();
}
window.clearPendingMedia = clearPendingMedia;

function restoreComposerAttachmentsFromDraft(draft, { preserveUploading = false } = {}) {
  const uploadingImgs = preserveUploading ? pendingImages.filter((i) => i && i.uploading) : [];
  const uploadingAtts = preserveUploading ? pendingAttachments.filter((a) => a && a.uploading) : [];

  const prevBlobByAttId = new Map();
  for (const img of pendingImages) {
    if (!img) continue;
    if (img.uploading && preserveUploading) continue;
    if (img.attachmentId && img.previewUrl && String(img.previewUrl).startsWith("blob:")) {
      prevBlobByAttId.set(img.attachmentId, img.previewUrl);
    } else {
      revokeMediaBlobUrl(img);
    }
  }
  for (const att of pendingAttachments) {
    if (!att) continue;
    if (att.uploading && preserveUploading) continue;
    if (att.attachmentId && att.previewUrl && String(att.previewUrl).startsWith("blob:")) {
      prevBlobByAttId.set(att.attachmentId, att.previewUrl);
    } else {
      revokeMediaBlobUrl(att);
    }
  }

  const nextImgs = [];
  const nextAtts = [];
  const usedBlobAttIds = new Set();
  const list = Array.isArray(draft?.attachments) ? draft.attachments : [];
  for (const raw of list) {
    const att = window.MgyDraftsSync ? window.MgyDraftsSync.normalizeAttachment(raw) : raw;
    if (!att || !att.attachmentId) continue;
    const isImg = window.MgyDraftsSync
      ? window.MgyDraftsSync.isImageAttachment(att)
      : isUploadableRasterImageMeta(att.mimeType, att.filename || att.name, att.kind);
    if (isImg) {
      const reusedBlob = prevBlobByAttId.get(att.attachmentId) || "";
      if (reusedBlob) usedBlobAttIds.add(att.attachmentId);
      nextImgs.push({
        id: att.attachmentId,
        attachmentId: att.attachmentId,
        name: att.filename || att.attachmentId,
        mimeType: att.mimeType || "image/jpeg",
        sizeBytes: att.sizeBytes || 0,
        sha256: att.sha256 || "",
        gatewayPath: att.gatewayPath || "",
        estimatedTokens: att.estimatedTokens || 0,
        base64Data: "",
        previewUrl: reusedBlob,
        thumbUrl: `/api/v1/attachments/${encodeURIComponent(att.attachmentId)}?preview=thumb`,
        uploading: false,
      });
    } else {
      const reusedBlob = prevBlobByAttId.get(att.attachmentId) || "";
      if (reusedBlob) usedBlobAttIds.add(att.attachmentId);
      nextAtts.push({
        id: att.attachmentId,
        attachmentId: att.attachmentId,
        name: att.filename || att.attachmentId,
        size: att.sizeBytes || 0,
        sizeBytes: att.sizeBytes || 0,
        mimeType: att.mimeType || "",
        sha256: att.sha256 || "",
        gatewayPath: att.gatewayPath || "",
        kind: att.kind || "file",
        previewUrl: reusedBlob,
        estimatedTokens: att.estimatedTokens || 0,
        uploading: false,
      });
    }
  }

  // Revoke any un-reused blob URLs
  for (const [attId, blobUrl] of prevBlobByAttId.entries()) {
    if (!usedBlobAttIds.has(attId)) {
      revokeMediaBlobUrl(blobUrl);
    }
  }

  pendingImages = [...nextImgs, ...uploadingImgs];
  pendingAttachments = [...nextAtts, ...uploadingAtts];
  renderImagePreviews();
}
window.restoreComposerAttachmentsFromDraft = restoreComposerAttachmentsFromDraft;

function renderDraftConflictBanner(scopeKey) {
  const banner = document.getElementById("draft-conflict-banner");
  if (!banner) return;
  const sk = scopeKey || getActiveDraftScopeKey();
  const conflict = sk ? window.MgyDraftsSync?.getConflict?.(sk) : null;
  if (!conflict || !conflict.serverDraft) {
    banner.innerHTML = "";
    banner.classList.add("hidden");
    return;
  }
  const sd = conflict.serverDraft;
  const tr = typeof t === "function" ? t : (s) => s;
  const devLabel = sd.updatedByDeviceLabel || tr("其他设备");
  const titleText = tr(`来自 ${devLabel} 的草稿更新`);
  const remoteText = String(sd.text || "").trim();
  const remoteAttCount = Array.isArray(sd.attachments) ? sd.attachments.length : 0;
  const snippetParts = [];
  if (remoteText) {
    const oneLine = remoteText.replace(/\s+/g, " ");
    snippetParts.push(oneLine.length > 72 ? oneLine.slice(0, 72) + "…" : oneLine);
  }
  if (remoteAttCount > 0) {
    snippetParts.push(`📎 ${remoteAttCount}`);
  }
  const snippetHtml = snippetParts.length > 0
    ? `<div class="draft-conflict-snippet" data-i18n-skip="1">${escapeHtml(snippetParts.join(" · "))}</div>`
    : "";

  banner.classList.remove("hidden");
  banner.setAttribute("data-scope-key", sk);
  banner.innerHTML = `
    <div class="draft-conflict-head">
      <span class="draft-conflict-icon" aria-hidden="true">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M21 12a9 9 0 0 0-9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"></path>
          <path d="M3 3v5h5"></path>
          <path d="M3 12a9 9 0 0 0 9 9 9.75 9.75 0 0 0 6.74-2.74L21 16"></path>
          <path d="M16 16h5v5"></path>
        </svg>
      </span>
      <div class="draft-conflict-copy">
        <div class="draft-conflict-title">${escapeHtml(titleText)}</div>
        ${snippetHtml}
      </div>
    </div>
    <div class="draft-conflict-actions">
      <button type="button" class="draft-conflict-btn" data-draft-conflict-action="use-remote">${escapeHtml(tr("使用远端版本"))}</button>
      <button type="button" class="draft-conflict-btn" data-draft-conflict-action="keep-local">${escapeHtml(tr("保留当前并覆盖"))}</button>
      <button type="button" class="draft-conflict-btn is-primary" data-draft-conflict-action="merge-both">${escapeHtml(tr("合并两版"))}</button>
    </div>
  `;
}
window.renderDraftConflictBanner = renderDraftConflictBanner;

function handleDraftConflictAction(action, scopeKeyOverride) {
  const sk = scopeKeyOverride || getActiveDraftScopeKey();
  if (!sk || !window.MgyDraftsSync) return;
  const chatInput = document.getElementById("chat-input");
  const expInput = document.getElementById("composer-expand-textarea");
  const expOverlay = document.getElementById("composer-expand-overlay");
  const isExpOpen = Boolean(expOverlay && !expOverlay.classList.contains("hidden"));
  const liveText = isExpOpen && expInput ? expInput.value : (chatInput ? chatInput.value : "");

  if (action === "use-remote") {
    const resolved = window.MgyDraftsSync.resolveConflictUseRemote(sk);
    if (resolved && sk === getActiveDraftScopeKey()) {
      restoreComposerFromDraft(sk, { preserveUploading: true });
    }
  } else if (action === "keep-local") {
    window.MgyDraftsSync.resolveConflictKeepLocal(sk, liveText);
    renderDraftConflictBanner(sk);
  } else if (action === "merge-both") {
    const resolved = window.MgyDraftsSync.resolveConflictMergeBoth(sk, liveText);
    if (resolved && sk === getActiveDraftScopeKey()) {
      restoreComposerFromDraft(sk, { preserveUploading: true });
    }
  }
}
window.handleDraftConflictAction = handleDraftConflictAction;

function restoreComposerFromDraft(scopeKey, { prefillText = "", preserveUploading = false } = {}) {
  const sk = scopeKey || getActiveDraftScopeKey();
  const draft = sk ? window.MgyDraftsSync?.getDraft?.(sk) : null;
  const nextText = draft && typeof draft.text === "string" && draft.text.length > 0
    ? draft.text
    : (typeof prefillText === "string" ? prefillText : "");

  const chatInput = document.getElementById("chat-input");
  if (chatInput) {
    chatInput.value = nextText;
    chatInput.style.height = "auto";
    if (nextText) {
      chatInput.style.height = Math.min(chatInput.scrollHeight, 120) + "px";
    }
  }
  const expInput = document.getElementById("composer-expand-textarea");
  const expOverlay = document.getElementById("composer-expand-overlay");
  if (expInput && expOverlay && !expOverlay.classList.contains("hidden")) {
    expInput.value = nextText;
  }

  restoreComposerAttachmentsFromDraft(draft, { preserveUploading });
  renderDraftConflictBanner(sk);
  if (typeof updateChatControls === "function") {
    const wsUri = activeCascadeId ? null : (typeof activeDraftSession !== "undefined" && activeDraftSession && !activeDraftSession.isPure ? activeDraftSession.uri : "");
    updateChatControls(isCascadeRunning(activeCascadeId), wsUri, false);
  }
  window.Phase3?.syncExpandInputButton?.();
}
window.restoreComposerFromDraft = restoreComposerFromDraft;

function syncCurrentComposerToDraft(scopeKey, { immediate = false, keepalive = false } = {}) {
  const sk = scopeKey || getActiveDraftScopeKey();
  if (!sk || !window.MgyDraftsSync) return;
  const chatInput = document.getElementById("chat-input");
  const expInput = document.getElementById("composer-expand-textarea");
  const expOverlay = document.getElementById("composer-expand-overlay");
  const isExpOpen = Boolean(expOverlay && !expOverlay.classList.contains("hidden"));
  const liveText = isExpOpen && expInput ? expInput.value : (chatInput ? chatInput.value : "");
  const existing = window.MgyDraftsSync.getDraft(sk);
  const storedText = existing ? (existing.text || "") : "";
  if (liveText !== storedText) {
    window.MgyDraftsSync.updateText(sk, liveText, getActiveDraftMeta(sk), { immediate, keepalive });
  } else if (immediate) {
    window.MgyDraftsSync.flushScope(sk, { keepalive });
  }
}
window.syncCurrentComposerToDraft = syncCurrentComposerToDraft;

function isVideoAttachmentItem(att) {
  if (!att) return false;
  if (String(att.kind || "").toLowerCase() === "video") return true;
  if (String(att.mimeType || att.mime || "").toLowerCase().startsWith("video/")) return true;
  const name = String(att.name || att.filename || "").toLowerCase();
  return /\.(mp4|mov|webm|mkv|m4v|avi|3gp)$/.test(name);
}
window.isVideoAttachmentItem = isVideoAttachmentItem;

function renderImagePreviews() {
  const bar = document.getElementById("image-previews-bar");
  if (!bar) return;

  if (pendingImages.length === 0 && pendingAttachments.length === 0) {
    bar.innerHTML = "";
    bar.classList.add("hidden");
    updateChatControls(isCascadeRunning(activeCascadeId));
    window.Phase3?.renderSuggestedResponses?.();
    return;
  }

  bar.classList.remove("hidden");
  const imagesHtml = pendingImages.map(img => {
    const imgSrc = img.previewUrl || img.dataUrl || img.thumbUrl || (img.attachmentId ? `/api/v1/attachments/${encodeURIComponent(img.attachmentId)}?preview=thumb` : "");
    const origSrc = img.previewUrl || img.dataUrl || (img.attachmentId ? `/api/v1/attachments/${encodeURIComponent(img.attachmentId)}` : imgSrc);
    const imgLabel = img.name || (typeof t === "function" ? t("图片") : "图片");
    const uploadingOverlay = img.uploading
      ? `<div class="image-preview-uploading" aria-label="上传中"><span class="ios-spinner-xs"></span></div>`
      : "";
    return `
      <div class="image-preview-item${img.uploading ? " is-uploading" : ""}" data-id="${escapeHtml(img.id)}">
        <img src="${escapeHtml(imgSrc)}" data-action="preview-image" data-src="${escapeHtml(origSrc)}" data-original-url="${escapeHtml(origSrc)}" data-thumb-url="${escapeHtml(imgSrc)}" data-title="${escapeHtml(imgLabel)}" alt="${escapeHtml(imgLabel)}" />
        ${uploadingOverlay}
        <button class="image-preview-remove" type="button" aria-label="删除图片" data-action="remove-pending-image" data-id="${escapeHtml(img.id)}">✕</button>
      </div>
    `;
  }).join("");
  const videoAtts = pendingAttachments.filter(isVideoAttachmentItem);
  const docAtts = pendingAttachments.filter(att => !isVideoAttachmentItem(att));
  const videosHtml = videoAtts.map(att => {
    const vidSrc = att.previewUrl || (att.attachmentId ? `/api/v1/attachments/${encodeURIComponent(att.attachmentId)}` : "");
    const ext = (String(att.name || "").split(".").pop() || "VIDEO").toUpperCase().slice(0, 4);
    const uploadingOverlay = att.uploading
      ? `<div class="image-preview-uploading" aria-label="上传中"><span class="ios-spinner-xs"></span></div>`
      : `<div class="video-thumb-play" aria-hidden="true"><svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor"><polygon points="6 4 20 12 6 20 6 4"></polygon></svg></div>`;
    const mediaEl = vidSrc
      ? `<video class="video-thumb-media" src="${escapeHtml(vidSrc)}#t=0.1" muted playsinline preload="metadata"></video>`
      : `<div class="video-thumb-placeholder"></div>`;
    return `
      <div class="image-preview-item is-video${att.uploading ? " is-uploading" : ""}" data-id="${escapeHtml(att.id)}" data-action="preview-video" data-url="${escapeHtml(vidSrc)}" data-name="${escapeHtml(att.name || (typeof t === "function" ? t("视频") : "视频"))}">
        ${mediaEl}
        ${uploadingOverlay}
        <div class="video-thumb-badge"><svg width="9" height="9" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M17 10.5V7c0-.55-.45-1-1-1H4c-.55 0-1 .45-1 1v10c0 .55.45 1 1 1h12c.55 0 1-.45 1-1v-3.5l4 4v-11l-4 4z"/></svg><span>${escapeHtml(ext)}</span></div>
        <button class="image-preview-remove" type="button" aria-label="移除视频" data-action="remove-pending-attachment" data-id="${escapeHtml(att.id)}">✕</button>
      </div>
    `;
  }).join("");
  const filesHtml = docAtts.map(att => {
    const rawIcon = (typeof resolveFileIcon === "function" && att.name) ? resolveFileIcon(att.name) : null;
    const svgIcon = (typeof rawIcon === "string" && /^[A-Za-z0-9_-]+$/.test(rawIcon)) ? rawIcon : null;
    const iconHtml = svgIcon
      ? `<img src="/icons/files/${escapeHtml(svgIcon)}.svg" class="v233-attachment-file-icon" alt="" />`
      : `<span>${att.kind === "audio" ? "🎵" : "📎"}</span>`;
    const estTok = Number(att.estimatedTokens) || 0;
    const tokSuffix = (!att.uploading && estTok >= 10000)
      ? ` · ~${typeof formatTokensCompact === "function" ? formatTokensCompact(estTok) : Math.round(estTok / 1000) + "k"} tok`
      : "";
    const meta = att.uploading ? "上传中…" : (formatAttachmentBytes(att.size || att.sizeBytes) + tokSuffix);
    return `
      <div class="v233-attachment-chip" data-id="${escapeHtml(att.id)}">
        ${iconHtml}
        <span class="v233-attachment-name">${escapeHtml(att.name)}</span>
        ${meta ? `<span style="color:var(--ios-secondary-label);font-size:11px;flex-shrink:0;">${escapeHtml(meta)}</span>` : ""}
        <button type="button" class="v233-mini-link" aria-label="删除附件" data-action="remove-pending-attachment" data-id="${escapeHtml(att.id)}">✕</button>
      </div>
    `;
  }).join("");
  bar.innerHTML = imagesHtml + videosHtml + filesHtml;
  updateChatControls(isCascadeRunning(activeCascadeId));
  window.Phase3?.renderSuggestedResponses?.();
  // Sync --bottom-stack-h immediately and preserve bottom viewport alignment when images expand the composer
  requestAnimationFrame(() => {
    const stack = document.getElementById("chat-bottom-stack");
    const stream = document.getElementById("messages-stream");
    if (stack) {
      const h = Math.ceil(stack.getBoundingClientRect().height);
      if (h > 0) document.documentElement.style.setProperty("--bottom-stack-h", `${h}px`);
    }
    if (stream && typeof userIsNearBottom !== "undefined" && userIsNearBottom) {
      stream.scrollTop = stream.scrollHeight;
    }
  });
}

function removePendingImage(id) {
  const img = pendingImages.find(i => i.id === id);
  if (img && img.uploading) {
    abortPendingUpload(id);
  }
  if (img && img.previewUrl && String(img.previewUrl).startsWith("blob:")) {
    if (typeof ImageViewerManager !== "undefined" && ImageViewerManager.currentUrl === img.previewUrl && typeof ImageViewerManager.close === "function") {
      ImageViewerManager.close();
    }
    try { URL.revokeObjectURL(img.previewUrl); } catch (_) {}
  }
  pendingImages = pendingImages.filter(item => item.id !== id);
  renderImagePreviews();
  const attId = img && !img.uploading ? (img.attachmentId || "") : "";
  const scopeKey = getActiveDraftScopeKey();
  if (attId && scopeKey && window.MgyDraftsSync) {
    window.MgyDraftsSync.removeAttachment(scopeKey, attId);
  }
}

function removePendingAttachment(id) {
  const att = pendingAttachments.find(a => a.id === id);
  if (att && att.uploading) {
    abortPendingUpload(id);
  }
  revokeMediaBlobUrl(att);
  pendingAttachments = pendingAttachments.filter(item => item.id !== id);
  renderImagePreviews();
  const attId = att && !att.uploading ? (att.attachmentId || att.id || "") : "";
  const scopeKey = getActiveDraftScopeKey();
  if (attId && scopeKey && window.MgyDraftsSync) {
    window.MgyDraftsSync.removeAttachment(scopeKey, attId);
  }
}

// Phone photos are 3-12 MB, so shrink them like Antigravity 2.42+ does before uploading: longest side 2000 px, JPEG.
const UPLOAD_IMAGE_MAX_DIM = 2000;
const UPLOAD_IMAGE_JPEG_QUALITY = 0.8;
const UPLOAD_IMAGE_KEEP_BELOW_BYTES = 1.5 * 1024 * 1024;

async function shrinkImageForUpload(file) {
  // Animated GIFs and vector images would lose what makes them what they are.
  if (file.type === "image/gif" || file.type === "image/svg+xml" || typeof createImageBitmap !== "function") {
    return file;
  }
  try {
    const bitmap = await createImageBitmap(file); // applies EXIF orientation
    try {
      const scale = Math.min(1, UPLOAD_IMAGE_MAX_DIM / Math.max(bitmap.width, bitmap.height));
      if (scale === 1 && file.size <= UPLOAD_IMAGE_KEEP_BELOW_BYTES) {
        return file;
      }
      const canvas = document.createElement("canvas");
      canvas.width = Math.max(1, Math.round(bitmap.width * scale));
      canvas.height = Math.max(1, Math.round(bitmap.height * scale));
      const ctx = canvas.getContext("2d");
      if (!ctx) {
        canvas.width = 0;
        canvas.height = 0;
        return file;
      }
      ctx.fillStyle = "#fff"; // JPEG has no alpha: keep transparent PNGs readable
      ctx.fillRect(0, 0, canvas.width, canvas.height);
      ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
      const blob = await new Promise((resolve) => canvas.toBlob(resolve, "image/jpeg", UPLOAD_IMAGE_JPEG_QUALITY));
      canvas.width = 0;
      canvas.height = 0;
      return blob && blob.size < file.size ? blob : file;
    } finally {
      try { bitmap.close(); } catch (_) {}
    }
  } catch (_) {
    return file;
  }
}

const UPLOAD_RASTER_IMAGE_MIMES = new Set([
  "image/png",
  "image/jpeg",
  "image/jpg",
  "image/webp",
  "image/gif",
  "image/bmp",
  "image/x-ms-bmp",
  "image/heic",
  "image/heif",
  "image/avif",
]);
const UPLOAD_RASTER_IMAGE_EXT_RE = /\.(png|jpe?g|gif|webp|bmp|heic|heif|avif)$/i;
const UPLOAD_NON_RASTER_IMAGE_EXT_RE = /\.(dwg|dxf|svgz?|psd|ai|eps|tiff?|ico|cur|dng|cr[23]|nef|arw|orf|rw2|raf)$/i;

function isUploadableRasterImageMeta(rawMime, fileName, kind) {
  const name = String(fileName || "").trim();
  const baseMime = String(rawMime || "").split(";")[0].toLowerCase().trim();
  if (UPLOAD_NON_RASTER_IMAGE_EXT_RE.test(name)) return false;
  if (baseMime.startsWith("image/") && !UPLOAD_RASTER_IMAGE_MIMES.has(baseMime)) return false;
  if (String(kind || "").toLowerCase().trim() === "image") return true;
  if (UPLOAD_RASTER_IMAGE_EXT_RE.test(name)) return true;
  return UPLOAD_RASTER_IMAGE_MIMES.has(baseMime);
}

function handleFilesSelected(files) {
  if (!files || !files.length) return;
  const targetScopeKey = getActiveDraftScopeKey();
  const targetMeta = getActiveDraftMeta(targetScopeKey);
  const maxFilesPerMessage = 24;

  for (const file of Array.from(files)) {
    if (pendingImages.length + pendingAttachments.length >= maxFilesPerMessage) {
      const limitMsg = typeof t === "function" ? t("每条消息最多附带 24 个文件") : `每条消息最多附带 ${maxFilesPerMessage} 个文件`;
      if (typeof showToast === "function") showToast(limitMsg, 3200);
      else alert(limitMsg);
      break;
    }

    if (isUploadableRasterImageMeta(file.type, file.name)) {
      const tempId = `img-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
      const previewUrl = URL.createObjectURL(file);
      pendingImages.push({
        id: tempId,
        attachmentId: "",
        name: file.name || "image.jpg",
        mimeType: file.type || "image/jpeg",
        sizeBytes: file.size || 0,
        base64Data: "",
        previewUrl,
        thumbUrl: "",
        uploading: true,
      });
      renderImagePreviews();

      shrinkImageForUpload(file).then(async (upload) => {
        if (cancelledTempUploadIds.has(tempId)) {
          cancelledTempUploadIds.delete(tempId);
          revokeMediaBlobUrl(previewUrl);
          return;
        }
        const uploadName = resolveUploadImageFilename(file, upload);
        const uploadCtrl = typeof AbortController === "function" ? new AbortController() : null;
        if (uploadCtrl) pendingUploadControllers.set(tempId, uploadCtrl);
        try {
          const res = await fetch("/api/v1/attachments", {
            method: "POST",
            headers: { "X-File-Name": encodeURIComponent(uploadName) },
            body: upload,
            signal: uploadCtrl?.signal,
          });
          if (res.status === 404 || res.status === 405 || res.status === 501) {
            // Fallback for older gateways without /api/v1/attachments
            const dataUrl = await new Promise((resolve, reject) => {
              const reader = new FileReader();
              reader.onload = (e) => resolve(e.target.result);
              reader.onerror = () => reject(new Error("read failed"));
              reader.readAsDataURL(upload);
            });
            const base64Data = String(dataUrl || "").split(",")[1] || "";
            if (cancelledTempUploadIds.has(tempId)) {
              cancelledTempUploadIds.delete(tempId);
              revokeMediaBlobUrl(previewUrl);
              return;
            }
            const idx = pendingImages.findIndex((i) => i.id === tempId);
            if (idx >= 0) {
              pendingImages[idx] = {
                ...pendingImages[idx],
                name: uploadName,
                mimeType: upload.type || file.type || "image/jpeg",
                base64Data,
                uploading: false,
              };
              renderImagePreviews();
            } else {
              revokeMediaBlobUrl(previewUrl);
            }
            return;
          }
          const data = await res.json().catch(() => ({}));
          if (!res.ok || !data.id) {
            throw new Error(data.message || data.error || `HTTP ${res.status}`);
          }
          if (cancelledTempUploadIds.has(tempId)) {
            cancelledTempUploadIds.delete(tempId);
            revokeMediaBlobUrl(previewUrl);
            return;
          }
          const descriptor = {
            attachmentId: data.id,
            kind: "image",
            filename: data.name || uploadName,
            mimeType: data.mime || upload.type || file.type || "image/jpeg",
            sizeBytes: Number(data.size) || upload.size || file.size || 0,
            sha256: data.sha256 || "",
            gatewayPath: data.path || "",
            estimatedTokens: Number(data.estimatedTokens) || 0,
            addedAtMs: Date.now(),
            addedByDeviceId: window.MgyDraftsSync?.getDeviceId?.() || "",
          };
          const sameScopeNow = getActiveDraftScopeKey() === targetScopeKey;
          const idx = pendingImages.findIndex((i) => i.id === tempId);
          if (sameScopeNow && idx >= 0) {
            const dupIdx = pendingImages.findIndex((i, j) => j !== idx && i.attachmentId === data.id);
            if (dupIdx >= 0) {
              try { URL.revokeObjectURL(previewUrl); } catch (_) {}
              pendingImages.splice(idx, 1);
            } else {
              pendingImages[idx] = {
                id: data.id,
                attachmentId: data.id,
                name: descriptor.filename,
                mimeType: descriptor.mimeType,
                sizeBytes: descriptor.sizeBytes,
                sha256: descriptor.sha256,
                gatewayPath: descriptor.gatewayPath,
                estimatedTokens: descriptor.estimatedTokens,
                base64Data: "",
                _uploadBlob: upload,
                previewUrl,
                thumbUrl: `/api/v1/attachments/${encodeURIComponent(data.id)}?preview=thumb`,
                uploading: false,
              };
            }
            renderImagePreviews();
          } else {
            if (idx >= 0) {
              pendingImages.splice(idx, 1);
              renderImagePreviews();
            }
            try { URL.revokeObjectURL(previewUrl); } catch (_) {}
          }
          if (targetScopeKey && window.MgyDraftsSync) {
            window.MgyDraftsSync.addAttachment(targetScopeKey, descriptor, targetMeta);
          }
        } catch (err) {
          const wasCancelled = err?.name === "AbortError" || cancelledTempUploadIds.has(tempId);
          cancelledTempUploadIds.delete(tempId);
          const idx = pendingImages.findIndex((i) => i.id === tempId);
          if (idx >= 0) {
            if (pendingImages[idx].previewUrl && String(pendingImages[idx].previewUrl).startsWith("blob:")) {
              try { URL.revokeObjectURL(pendingImages[idx].previewUrl); } catch (_) {}
            }
            pendingImages.splice(idx, 1);
            renderImagePreviews();
          } else {
            try { URL.revokeObjectURL(previewUrl); } catch (_) {}
          }
          if (!wasCancelled) {
            const imgErrPrefix = typeof t === "function" ? t("图片上传失败") : "图片上传失败";
            if (typeof showToast === "function") showToast(`${imgErrPrefix}: ${err.message}`, 3200);
          }
        } finally {
          pendingUploadControllers.delete(tempId);
        }
      });
      continue;
    }

    if (pendingImages.length + pendingAttachments.length >= maxFilesPerMessage) {
      const limitMsg = typeof t === "function" ? t("每条消息最多附带 24 个文件") : `每条消息最多附带 ${maxFilesPerMessage} 个文件`;
      if (typeof showToast === "function") showToast(limitMsg, 3200);
      else alert(limitMsg);
      break;
    }

    const isAV = window.V233?.isAudioOrVideoFile?.(file);
    const isRelay = window.V233?.isRelayUploadActive?.() || false;
    const directLimitMB = window.V233?.getConfiguredMaxUploadMB
      ? window.V233.getConfiguredMaxUploadMB()
      : 200;
    const maxBytes = window.V233?.maxUploadBytesForFile
      ? window.V233.maxUploadBytesForFile(file)
      : directLimitMB * 1024 * 1024;
    if (file.size > maxBytes) {
      const limitMB = Math.round(maxBytes / (1024 * 1024));
      const relayCapped = isRelay && directLimitMB > limitMB;
      const overMsg = relayCapped
        ? `「${file.name}」超过中继 ${limitMB} MB 上限（局域网直连最高支持 ${directLimitMB} MB）`
        : `「${file.name}」超过 ${limitMB} MB 上传上限`;
      if (typeof showToast === "function") showToast(overMsg, 3600);
      else if (window.MgyDialog?.alert) window.MgyDialog.alert(typeof t === "function" ? t(overMsg) : overMsg);
      else alert(typeof t === "function" ? t(overMsg) : overMsg);
      continue;
    }

    const tempId = `att-up-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
    const isVid = String(file.type || "").startsWith("video/") || /\.(mp4|mov|webm|mkv|m4v|avi|3gp)$/i.test(file.name || "");
    const fallbackKind = isVid ? "video" : (isAV ? "audio" : "file");
    const localPreviewUrl = isVid && typeof URL !== "undefined" && typeof URL.createObjectURL === "function"
      ? URL.createObjectURL(file)
      : "";
    pendingAttachments.push({
      id: tempId,
      attachmentId: "",
      name: file.name,
      size: file.size,
      sizeBytes: file.size,
      mimeType: file.type || "",
      kind: fallbackKind,
      previewUrl: localPreviewUrl,
      uploading: true
    });
    renderImagePreviews();

    const uploadCtrl = typeof AbortController === "function" ? new AbortController() : null;
    if (uploadCtrl) pendingUploadControllers.set(tempId, uploadCtrl);
    fetch("/api/v1/attachments", {
      method: "POST",
      headers: { "X-File-Name": encodeURIComponent(file.name) },
      body: file,
      signal: uploadCtrl?.signal,
    })
      .then(async (res) => {
        const data = await res.json().catch(() => ({}));
        if (!res.ok || !data.id) throw new Error(data.message || data.error || `HTTP ${res.status}`);
        if (cancelledTempUploadIds.has(tempId)) {
          cancelledTempUploadIds.delete(tempId);
          revokeMediaBlobUrl(localPreviewUrl);
          return;
        }
        const descriptor = {
          attachmentId: data.id,
          kind: data.kind || fallbackKind,
          filename: data.name || file.name,
          mimeType: data.mime || file.type || "",
          sizeBytes: Number(data.size) || file.size || 0,
          sha256: data.sha256 || "",
          gatewayPath: data.path || "",
          estimatedTokens: Number(data.estimatedTokens) || 0,
          addedAtMs: Date.now(),
          addedByDeviceId: window.MgyDraftsSync?.getDeviceId?.() || "",
        };
        const sameScopeNow = getActiveDraftScopeKey() === targetScopeKey;
        const idx = pendingAttachments.findIndex((a) => a.id === tempId);
        if (sameScopeNow && idx >= 0) {
          const dupIdx = pendingAttachments.findIndex((a, j) => j !== idx && (a.attachmentId === data.id || a.id === data.id));
          if (dupIdx >= 0) {
            revokeMediaBlobUrl(pendingAttachments[idx]?.previewUrl || localPreviewUrl);
            pendingAttachments.splice(idx, 1);
          } else {
            pendingAttachments[idx] = {
              id: data.id,
              attachmentId: data.id,
              name: descriptor.filename,
              size: descriptor.sizeBytes,
              sizeBytes: descriptor.sizeBytes,
              mimeType: descriptor.mimeType,
              sha256: descriptor.sha256,
              gatewayPath: descriptor.gatewayPath,
              kind: descriptor.kind,
              previewUrl: pendingAttachments[idx]?.previewUrl || localPreviewUrl || "",
              estimatedTokens: descriptor.estimatedTokens,
              uploading: false
            };
          }
          renderImagePreviews();
        } else {
          if (idx >= 0) {
            revokeMediaBlobUrl(pendingAttachments[idx]?.previewUrl || localPreviewUrl);
            pendingAttachments.splice(idx, 1);
            renderImagePreviews();
          } else {
            revokeMediaBlobUrl(localPreviewUrl);
          }
        }
        if (targetScopeKey && window.MgyDraftsSync) {
          window.MgyDraftsSync.addAttachment(targetScopeKey, descriptor, targetMeta);
        }
      })
      .catch((err) => {
        const wasCancelled = err?.name === "AbortError" || cancelledTempUploadIds.has(tempId);
        cancelledTempUploadIds.delete(tempId);
        const failed = pendingAttachments.find((a) => a.id === tempId);
        revokeMediaBlobUrl(failed?.previewUrl || localPreviewUrl);
        pendingAttachments = pendingAttachments.filter((a) => a.id !== tempId);
        renderImagePreviews();
        if (!wasCancelled && typeof showToast === "function") showToast(`上传失败: ${err.message}`, 3200);
      })
      .finally(() => {
        pendingUploadControllers.delete(tempId);
      });
  }
}

// Wire MgyDraftsSync active composer introspection + live UI reactions
(function bindDraftsSyncUI() {
  if (!window.MgyDraftsSync) return;
  window.MgyDraftsSync.setActiveComposerProvider(() => {
    const scopeKey = getActiveDraftScopeKey();
    if (!scopeKey) return null;
    const chatInput = document.getElementById("chat-input");
    const expInput = document.getElementById("composer-expand-textarea");
    const expOverlay = document.getElementById("composer-expand-overlay");
    const isExpOpen = Boolean(expOverlay && !expOverlay.classList.contains("hidden"));
    const focused = Boolean(
      (chatInput && document.activeElement === chatInput) ||
      (isExpOpen && expInput && document.activeElement === expInput)
    );
    const text = isExpOpen && expInput ? expInput.value : (chatInput ? chatInput.value : "");
    const meta = getActiveDraftMeta(scopeKey) || {};
    return {
      scopeKey,
      focused,
      text,
      workspaceUri: meta.workspaceUri || "",
      workspaceName: meta.workspaceName || "",
    };
  });

  let listRefreshTimer = 0;
  function scheduleDraftListRerender() {
    if (listRefreshTimer) return;
    listRefreshTimer = setTimeout(() => {
      listRefreshTimer = 0;
      if (typeof renderConversationList === "function" && currentTrajectories) {
        renderConversationList(currentTrajectories, { forceReorder: false });
      }
    }, 80);
  }

  window.MgyDraftsSync.subscribe((ev) => {
    if (!ev) return;
    const activeScope = getActiveDraftScopeKey();
    if (ev.type === "remote_applied") {
      if (ev.scopeKey && ev.scopeKey === activeScope) {
        restoreComposerFromDraft(activeScope, { preserveUploading: true });
      }
      scheduleDraftListRerender();
    } else if (ev.type === "remote_deleted") {
      if (ev.scopeKey && ev.scopeKey === activeScope) {
        restoreComposerFromDraft(activeScope, { preserveUploading: false });
        if (ev.fromSentTombstone && ev.prevHadContent && typeof showToast === "function") {
          const msg = typeof t === "function" ? t("该草稿已在其他设备发送") : "该草稿已在其他设备发送";
          showToast(msg, 2400);
        }
      }
      scheduleDraftListRerender();
    } else if (ev.type === "conflict") {
      if (ev.scopeKey && ev.scopeKey === activeScope) {
        renderDraftConflictBanner(activeScope);
      }
    } else if (ev.type === "conflict_resolved") {
      if (ev.scopeKey && ev.scopeKey === activeScope) {
        renderDraftConflictBanner(activeScope);
      }
      scheduleDraftListRerender();
    } else if (
      ev.type === "local_change" ||
      ev.type === "cleared" ||
      ev.type === "deleted" ||
      ev.type === "sent_local" ||
      ev.type === "pull_complete" ||
      ev.type === "cleared_all"
    ) {
      if (ev.type !== "local_change" || ev.presenceChanged || ev.cleared || window.MgyDraftsSync.isSessionOrNewScope(ev.scopeKey)) {
        scheduleDraftListRerender();
      }
    }
  });
})();

// --- ConnectRPC & Gateway API ---

function formatUpstreamUnavailableError(resp, errBody) {
  if (!resp || resp.status !== 503) return "";
  const mgyErr = (resp.headers?.get?.("X-Mgy-Error") || "").trim().toLowerCase();
  const code = String(errBody?.code || "").trim().toLowerCase();
  const reason = String(errBody?.reason || "").trim().toLowerCase();
  const hint = `${errBody?.error || ""} ${errBody?.message || ""}`.toLowerCase();
  const matched =
    mgyErr === "upstream_not_connected" ||
    code === "upstream_not_connected" ||
    hint.includes("antigravity upstream not connected") ||
    hint.includes("language_server is not connected") ||
    hint.includes("language_server not connected") ||
    hint.includes("upstream not connected");
  if (!matched) return "";
  let key = "电脑端 Antigravity 未打开或尚未连接，请先在电脑上启动 Antigravity 后重试";
  if (reason === "ls_access_denied") {
    key = "检测到电脑端 Antigravity 权限隔离（如管理员权限启动），请以相同权限运行 mgy 或用普通权限重启 Antigravity 后重试";
  } else if (reason === "ls_not_ready") {
    key = "已检测到电脑端 Antigravity，正在等待服务就绪（请确认已登录并进入主界面），请稍后重试";
  } else if (reason === "cli_missing_csrf") {
    key = "检测到手动启动的 agy 缺少 --csrf_token，请改用 mgy -cli 或在 .env 中配置 MGY_AUTO_START_CLI=1";
  }
  return typeof t === "function" ? t(key) : key;
}

async function rpc(method, body = {}, extraHeaders = {}, options = {}) {
  const headers = {
    "Content-Type": "application/json",
    "Connect-Protocol-Version": "1",
    ...extraHeaders
  };
  if (activeModel) {
    headers["X-Antigravity-Model"] = activeModel;
  }
  const fetchOpts = {
    method: "POST",
    headers: headers,
    body: JSON.stringify(body)
  };
  if (options && options.signal) {
    fetchOpts.signal = options.signal;
  }
  let resp;
  try {
    resp = await fetch(`/api/exa.language_server_pb.LanguageServerService/${method}`, fetchOpts);
  } catch (fetchErr) {
    const isAbortOrTimeout = Boolean(
      fetchErr && (
        fetchErr.name === "AbortError" ||
        fetchErr.name === "TimeoutError" ||
        window.ErrorDiagnostics?.isTimeoutError?.(fetchErr) ||
        /timeout|timed out|deadline|超时|逾時|タイムアウト|시간 초과|시간이 초과|tempo limite|tempo esgotado|expirou|zaman aşım|quá thời gian|hết thời gian/i.test(String(fetchErr.message || fetchErr || ""))
      )
    );
    if (isAbortOrTimeout && fetchErr && typeof fetchErr === "object") {
      try {
        fetchErr.isTimeout = true;
        if (!fetchErr.code) fetchErr.code = "gateway_timeout";
      } catch (_) {}
    }
    throw fetchErr;
  }

  if (resp.status === 304 && options && options.allowNotModified) {
    const archHeader = resp.headers.get("X-Archived-Count");
    const parsedArch = archHeader !== null && archHeader !== "" && !Number.isNaN(Number(archHeader)) ? Number(archHeader) : null;
    return { _notModified: true, _etag: resp.headers.get("ETag") || "", _archivedCount: parsedArch };
  }

  if (!resp.ok) {
    let errMsg = resp.statusText;
    let errObj = null;
    try {
      errObj = await resp.json();
      errMsg = errObj.message || errObj.error || errMsg;
    } catch (_) {}
    const friendly = formatUpstreamUnavailableError(resp, errObj);
    if (friendly) {
      const reason = String(errObj?.reason || "").trim().toLowerCase();
      const e = new Error(friendly);
      e.statusCode = resp.status;
      e.mgyError = "upstream_not_connected";
      e.upstreamReason = reason;
      e.canLaunchUpstream = Boolean(errObj?.can_launch_upstream);
      e.launchTarget = String(errObj?.launch_target || "").trim().toLowerCase();
      e.rawMessage = reason ? `${friendly} (${reason})` : friendly;
      throw e;
    }
    if (window.ErrorDiagnostics && typeof window.ErrorDiagnostics.buildHttpError === "function") {
      throw window.ErrorDiagnostics.buildHttpError(resp, errObj, method);
    }
    const fallbackErr = new Error(errMsg || `HTTP ${resp.status}`);
    fallbackErr.statusCode = resp.status;
    if (resp.status === 502 || resp.status === 504 || resp.status === 522 || resp.status === 524) {
      fallbackErr.isTimeout = true;
      fallbackErr.code = "gateway_timeout";
    }
    throw fallbackErr;
  }
  const parsed = await resp.json();
  if (options && options.captureETag && parsed && typeof parsed === "object") {
    const etag = resp.headers.get("ETag") || "";
    const archHeader = resp.headers.get("X-Archived-Count");
    if (archHeader !== null && archHeader !== "" && !Number.isNaN(Number(archHeader))) {
      parsed._archivedCount = Number(archHeader);
    }
    if (etag) {
      Object.defineProperty(parsed, "_etag", { value: etag, enumerable: false, configurable: true });
    }
  }
  return parsed;
}

let settingsUpstreamLaunching = false;
let settingsUpstreamStopping = false;

function updateSettingsUpstreamLaunchUI(data) {
  const launchBtn = document.getElementById("btn-launch-upstream-settings");
  const stopBtn = document.getElementById("btn-stop-upstream-settings");
  const feedbackEl = document.getElementById("settings-launch-feedback");
  if (!launchBtn && !stopBtn) return;
  const _t = (s) => (typeof t === "function" ? t(s) : s);

  if (data && (data.status === "connected" || data.upstream?.is_healthy)) {
    if (launchBtn) {
      launchBtn.classList.add("hidden");
      launchBtn.disabled = false;
      launchBtn.dataset.launchTarget = "";
    }
    if (stopBtn) {
      const canStop = Boolean(data.can_stop_upstream);
      const stopTarget = String(data.stop_target || "").trim().toLowerCase();
      if (canStop || settingsUpstreamStopping) {
        stopBtn.classList.remove("hidden");
        if (stopTarget) stopBtn.dataset.stopTarget = stopTarget;
        if (!settingsUpstreamStopping) {
          stopBtn.disabled = false;
          const label = stopTarget === "cli"
            ? _t("退出电脑端 Antigravity CLI")
            : _t("退出电脑端 Antigravity");
          const span = stopBtn.querySelector("span");
          if (span) span.textContent = label;
          else stopBtn.textContent = label;
        }
      } else {
        stopBtn.classList.add("hidden");
        stopBtn.disabled = false;
        stopBtn.dataset.stopTarget = "";
      }
    }
    if (feedbackEl && !settingsUpstreamStopping && (!stopBtn || stopBtn.classList.contains("hidden"))) {
      feedbackEl.textContent = "";
      feedbackEl.classList.add("hidden");
    }
    return;
  }

  if (stopBtn && !settingsUpstreamStopping) {
    stopBtn.classList.add("hidden");
    stopBtn.disabled = false;
    stopBtn.dataset.stopTarget = "";
  }
  if (!launchBtn) return;

  const reason = String(data?.upstream_reason || "").trim().toLowerCase();
  const canLaunch = Boolean(data?.can_launch_upstream) && (!reason || reason === "antigravity_not_running");
  const target = String(data?.launch_target || "").trim().toLowerCase();
  if (canLaunch || settingsUpstreamLaunching) {
    launchBtn.classList.remove("hidden");
    if (target) launchBtn.dataset.launchTarget = target;
    if (!settingsUpstreamLaunching) {
      const label = target === "cli"
        ? _t("启动电脑端 Antigravity CLI")
        : _t("启动电脑端 Antigravity");
      const span = launchBtn.querySelector("span");
      if (span) span.textContent = label;
      else launchBtn.textContent = label;
    }
  } else {
    launchBtn.classList.add("hidden");
    launchBtn.dataset.launchTarget = "";
    if (feedbackEl && !settingsUpstreamStopping) {
      feedbackEl.textContent = "";
      feedbackEl.classList.add("hidden");
    }
  }
}

async function stopUpstreamFromSettings() {
  const stopBtn = document.getElementById("btn-stop-upstream-settings");
  const feedbackEl = document.getElementById("settings-launch-feedback");
  if (!stopBtn || settingsUpstreamStopping || stopBtn.disabled) return;
  const _t = (s) => (typeof t === "function" ? t(s) : s);
  const target = String(stopBtn.dataset.stopTarget || "").trim().toLowerCase();
  const origLabel = target === "cli" ? _t("退出电脑端 Antigravity CLI") : _t("退出电脑端 Antigravity");
  const confirmMsg = target === "cli"
    ? _t("确定要停止电脑端 Antigravity CLI 吗？网关会保持运行，稍后可随时重新启动。")
    : _t("确定要退出电脑端 Antigravity 吗？网关会保持运行，如存在运行中的 Agent 任务或未保存弹窗将自动中止退出以保护数据。");

  const confirmed = window.MgyDialog?.confirm
    ? await window.MgyDialog.confirm(confirmMsg, {
        title: origLabel,
        confirmText: _t("确认退出"),
        destructive: true
      })
    : false;
  if (!confirmed) return;

  const setLabel = (msg) => {
    const span = stopBtn.querySelector("span");
    if (span) span.textContent = msg;
    else stopBtn.textContent = msg;
  };

  settingsUpstreamStopping = true;
  stopBtn.disabled = true;
  if (feedbackEl) {
    feedbackEl.textContent = "";
    feedbackEl.classList.add("hidden");
  }

  try {
    const runner = window.ErrorDiagnostics?.stopUpstreamAndWait;
    const result = typeof runner === "function"
      ? await runner({
          targetHint: target,
          onStatus: (msg) => setLabel(msg)
        })
      : { ok: false, message: _t("退出电脑端 Antigravity 失败，请检查电脑状态后重试") };

    settingsUpstreamStopping = false;
    stopBtn.disabled = false;

    if (result?.ok) {
      stopBtn.classList.add("hidden");
      setLabel(origLabel);
      if (feedbackEl) {
        feedbackEl.textContent = "";
        feedbackEl.classList.add("hidden");
      }
      await checkGatewayStatus();
      return;
    }
    setLabel(origLabel);
    if (feedbackEl && !result?.cancelled) {
      feedbackEl.textContent = result?.message || _t("退出电脑端 Antigravity 失败，请检查电脑状态后重试");
      feedbackEl.classList.remove("hidden");
    }
  } catch (err) {
    settingsUpstreamStopping = false;
    stopBtn.disabled = false;
    setLabel(origLabel);
    if (feedbackEl) {
      feedbackEl.textContent = err?.message || _t("退出电脑端 Antigravity 失败，请检查电脑状态后重试");
      feedbackEl.classList.remove("hidden");
    }
  }
}

async function launchUpstreamFromSettings() {
  const launchBtn = document.getElementById("btn-launch-upstream-settings");
  const feedbackEl = document.getElementById("settings-launch-feedback");
  if (!launchBtn || settingsUpstreamLaunching || launchBtn.disabled) return;
  const _t = (s) => (typeof t === "function" ? t(s) : s);
  const target = String(launchBtn.dataset.launchTarget || "").trim().toLowerCase();
  const setLabel = (msg) => {
    const span = launchBtn.querySelector("span");
    if (span) span.textContent = msg;
    else launchBtn.textContent = msg;
  };
  const origLabel = target === "cli" ? _t("启动电脑端 Antigravity CLI") : _t("启动电脑端 Antigravity");

  settingsUpstreamLaunching = true;
  launchBtn.disabled = true;
  if (feedbackEl) {
    feedbackEl.textContent = "";
    feedbackEl.classList.add("hidden");
  }

  try {
    const runner = window.ErrorDiagnostics?.launchUpstreamAndWait;
    const result = typeof runner === "function"
      ? await runner({
          targetHint: target,
          onStatus: (msg) => setLabel(msg)
        })
      : { ok: false, message: _t("启动电脑端 Antigravity 失败，请检查电脑状态后重试") };

    settingsUpstreamLaunching = false;
    launchBtn.disabled = false;

    if (result?.ok) {
      launchBtn.classList.add("hidden");
      if (feedbackEl) {
        feedbackEl.textContent = "";
        feedbackEl.classList.add("hidden");
      }
      await checkGatewayStatus();
      if (typeof loadConversations === "function") loadConversations(false);
      return;
    }
    setLabel(origLabel);
    if (feedbackEl && !result?.cancelled) {
      feedbackEl.textContent = result?.message || _t("启动电脑端 Antigravity 失败，请检查电脑状态后重试");
      feedbackEl.classList.remove("hidden");
    }
  } catch (err) {
    settingsUpstreamLaunching = false;
    launchBtn.disabled = false;
    setLabel(origLabel);
    if (feedbackEl) {
      feedbackEl.textContent = err?.message || _t("启动电脑端 Antigravity 失败，请检查电脑状态后重试");
      feedbackEl.classList.remove("hidden");
    }
  }
}

async function checkGatewayStatus() {
  const statusPill = document.getElementById("settings-status-pill");
  const portEl = document.getElementById("settings-upstream-port");
  const pidEl = document.getElementById("settings-upstream-pid");

  try {
    const resp = await fetch("/gateway/status", { cache: "no-store" });
    if (resp.status === 401) {
      throw new Error("unauthorized");
    }
    const data = await resp.json();

    if (data.status === "connected" && data.upstream) {
      if (statusPill) {
        statusPill.className = "status-badge connected";
        statusPill.textContent = "已连接";
      }
      if (portEl) portEl.textContent = data.upstream.port;
      if (pidEl) pidEl.textContent = data.upstream.pid;
    } else {
      if (statusPill) {
        statusPill.className = "status-badge disconnected";
        statusPill.textContent = "未连接";
      }
      if (portEl) portEl.textContent = "-";
      if (pidEl) pidEl.textContent = "-";
    }
    updateSettingsUpstreamLaunchUI(data);
  } catch (err) {
    if (statusPill) {
      statusPill.className = "status-badge disconnected";
      statusPill.textContent = "未连接";
    }
    updateSettingsUpstreamLaunchUI(null);
  }

  const versionEl = document.getElementById("settings-app-version");
  if (versionEl) {
    fetch("/api/v1/version")
      .then(r => r.json())
      .then(d => { if (d && d.version) versionEl.textContent = d.version; })
      .catch(() => {});
  }
}

async function rescanGateway() {
  const btn = document.getElementById("btn-rescan-gateway");
  if (btn) btn.textContent = "正在重新探测...";

  try {
    const resp = await fetch("/gateway/rescan", { method: "POST" });
    await resp.json();
    await checkGatewayStatus();
    loadConversations();
  } catch (e) {
    await checkGatewayStatus();
  } finally {
    if (btn) btn.textContent = "重新嗅探 Antigravity 实例";
  }
}


// ---------------------------------------------------------------------------
// 升级自检（网关 /gateway/status 的 compat 字段）
//
// Antigravity 升级后 language_server 的接口可能消失。网关读取其二进制里的方法清单，告诉客户端哪些
// 功能不可用；客户端隐藏对应入口，核心功能缺失时在首页顶部给出提示条。
// 原则与原生端一致：拿不到、解析不了、旧网关没有这个字段、网关无法检测时一律「放行」，宁可保留入口，
// 也不误隐藏可用功能。
// ---------------------------------------------------------------------------
const GATEWAY_FEATURE = {
  SEARCH: "search",
  EXPORT: "export",
  CHANGES: "changes",
  REVERT: "revert",
  SLASH: "slash",
  SUBAGENTS: "subagents",
  VOICE_CALL: "voice_call",
  REMOTES: "remotes",
};

let gatewayCompat = { version: "", checked: false, coreOk: true, unavailable: [], cloudConversations: false, cloudBackend: "" };
let lastCompatRefreshAt = 0;
const GATEWAY_COMPAT_TTL_MS = 30000;
let _gatewayCompatInFlight = null;

function parseGatewayCompat(data) {
  const c = data && typeof data === "object" ? data.compat : null;
  const cloudConversations = Boolean(data && typeof data === "object" && data.cloud_conversations === true);
  const cloudBackend = (data && typeof data === "object" && typeof data.cloud_backend === "string") ? data.cloud_backend : "";
  if (!c || typeof c !== "object") {
    return { version: "", checked: false, coreOk: true, unavailable: [], cloudConversations, cloudBackend };
  }
  return {
    version: typeof c.version === "string" ? c.version : "",
    checked: c.checked === true,
    coreOk: c.coreOk !== false,
    unavailable: Array.isArray(c.unavailable) ? c.unavailable.filter((x) => typeof x === "string") : [],
    cloudConversations,
    cloudBackend,
  };
}

function isCloudConversationsAvailable() {
  return Boolean(gatewayCompat && gatewayCompat.cloudConversations);
}
window.isCloudConversationsAvailable = isCloudConversationsAvailable;

function isFeatureAvailable(featureId) {
  return !(gatewayCompat.checked && gatewayCompat.unavailable.includes(featureId));
}

function markFeatureUnavailable(featureId) {
  if (!featureId) return;
  gatewayCompat.checked = true;
  if (!gatewayCompat.unavailable.includes(featureId)) {
    gatewayCompat.unavailable = [...gatewayCompat.unavailable, featureId];
  }
  applyGatewayCompat();
}

function isGatewayIncompatible() {
  return gatewayCompat.checked && !gatewayCompat.coreOk;
}

function gatewayCompatBannerText() {
  const isCjk = typeof window !== "undefined" && window.I18n && (window.I18n.isZh?.() || window.I18n.isJa?.());
  const ver = gatewayCompat.version
    ? (isCjk ? `（${gatewayCompat.version}）` : ` (${gatewayCompat.version})`)
    : "";
  return `当前 Antigravity 版本${ver} 与网关不兼容，部分基础功能可能无法使用。请升级网关（mgy）。`;
}

// 按自检结果隐藏带 data-feature 的入口，并刷新首页提示条。
// 不可用的功能记在 <html data-unavail="a b"> 上，由 CSS 属性选择器统一隐藏，
// 这样之后才动态生成的入口（如聊天气泡里的按钮）也自动生效。
function applyGatewayCompat() {
  const unavailable = gatewayCompat.checked ? gatewayCompat.unavailable : [];
  document.documentElement.setAttribute("data-unavail", unavailable.join(" "));
  const banner = document.getElementById("compat-banner");
  if (banner) {
    const text = document.getElementById("compat-banner-text");
    if (text) text.textContent = gatewayCompatBannerText();
    banner.classList.toggle("hidden", !isGatewayIncompatible());
  }
}

let _gatewayBootstrapPromise = null;
let _gatewayBootstrapFetchedAt = 0;
const GATEWAY_BOOTSTRAP_TTL_MS = 15000;

function fetchGatewayBootstrap(force = false) {
  const now = Date.now();
  if (!force && _gatewayBootstrapPromise && (now - _gatewayBootstrapFetchedAt) < GATEWAY_BOOTSTRAP_TTL_MS) {
    return _gatewayBootstrapPromise;
  }
  _gatewayBootstrapFetchedAt = now;
  const p = fetch("/gateway/bootstrap", { credentials: "same-origin" })
    .then(async (resp) => {
      if (!resp || !resp.ok) return null;
      const data = await resp.json().catch(() => null);
      if (!data || typeof data !== "object" || data.ok === false) return null;
      return data;
    })
    .catch(() => null);
  _gatewayBootstrapPromise = p;
  p.then((data) => {
    if (!data && _gatewayBootstrapPromise === p) {
      _gatewayBootstrapPromise = null;
    }
  });
  return p;
}
window.fetchGatewayBootstrap = fetchGatewayBootstrap;

async function refreshGatewayCompat(force = false) {
  const now = Date.now();
  if (!force && lastCompatRefreshAt > 0 && (now - lastCompatRefreshAt) < GATEWAY_COMPAT_TTL_MS) {
    return gatewayCompat;
  }
  if (!force && _gatewayCompatInFlight) {
    return _gatewayCompatInFlight;
  }
  const run = (async () => {
    try {
      if (!force) {
        const boot = await fetchGatewayBootstrap(false);
        if (boot && boot.status && typeof boot.status === "object") {
          gatewayCompat = parseGatewayCompat(boot.status);
          applyGatewayCompat();
          if (String(boot.status.status || "").toLowerCase() === "connected") {
            lastCompatRefreshAt = Date.now();
          } else {
            lastCompatRefreshAt = 0;
          }
          return gatewayCompat;
        }
      }
      const resp = await fetch("/gateway/status", { credentials: "same-origin", cache: "no-store" });
      if (!resp.ok) {
        if (!gatewayCompat.checked) lastCompatRefreshAt = 0;
        return gatewayCompat; // 失败时保持上一次的结果，且不进入 30s 静默冷却
      }
      const data = await resp.json();
      gatewayCompat = parseGatewayCompat(data);
      applyGatewayCompat();
      if (String(data?.status || "").toLowerCase() === "connected") {
        lastCompatRefreshAt = Date.now();
      } else {
        lastCompatRefreshAt = 0;
      }
      return gatewayCompat;
    } catch (_) {
      if (!gatewayCompat.checked) lastCompatRefreshAt = 0;
      return gatewayCompat;
    } finally {
      if (_gatewayCompatInFlight === run) {
        _gatewayCompatInFlight = null;
      }
    }
  })();
  _gatewayCompatInFlight = run;
  return run;
}
window.refreshGatewayCompat = refreshGatewayCompat;

// 网关 JSON 接口（POST）。失败时抛出带服务端错误文案的 Error。
async function postGatewayJson(path, body) {
  const resp = await fetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body || {}),
  });
  let data = null;
  try {
    data = await resp.json();
  } catch (_) {}
  if (!resp.ok) {
    if (window.ErrorDiagnostics && typeof window.ErrorDiagnostics.buildHttpError === "function") {
      throw window.ErrorDiagnostics.buildHttpError(resp, data, path);
    }
    throw new Error((data && (data.error || data.message)) || `请求失败 (HTTP ${resp.status})`);
  }
  return data || {};
}


// 区分真正阻塞当前回合的后台任务与常驻守护进程（IsDaemon=true）：
// 常驻进程在回合 IDLE 后仍保持 RUNNING，不应让会话整体处于执行中状态。
function hasActiveRunningTasks(tasks) {
  return Array.isArray(tasks) && tasks.some((t) => t && !t.isDaemon);
}

function isCascadeRunning(cascadeId) {
  if (!cascadeId) return false;
  const summary = currentTrajectories[cascadeId];
  return summary?.status === "CASCADE_RUN_STATUS_RUNNING" || summary?.status === "CASCADE_RUN_STATUS_BUSY" || hasActiveRunningTasks(summary?.runningTasks);
}

// --- 视口适配（添加到主屏幕的独立模式）---
// iOS 偶尔给独立模式的窗口比屏幕矮一截（实测差值恰好等于顶部安全区），超出部分系统直接裁掉，
// 页面无法绘制。此时按实际窗口排版，并把底部安全区清零（Home 条在窗口之外），保证控件完整可见。
function syncAppViewport() {
  if (document.documentElement.hasAttribute("data-kb-open")) return;
  const standalone = navigator.standalone === true || window.matchMedia("(display-mode: standalone)").matches;
  const portraitPhone = Math.min(screen.width, screen.height) < 768 && window.innerHeight > window.innerWidth;
  const gap = Math.max(screen.width, screen.height) - window.innerHeight;
  document.documentElement.toggleAttribute("data-clipped", standalone && portraitPhone && gap > 20 && gap <= 120);
}

["resize", "orientationchange", "pageshow"].forEach((ev) => window.addEventListener(ev, syncAppViewport));
document.addEventListener("visibilitychange", () => {
  if (document.visibilityState === "visible") syncAppViewport();
});
window.addEventListener("DOMContentLoaded", syncAppViewport);
