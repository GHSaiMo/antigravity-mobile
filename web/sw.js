const SW_CACHE_PREFIX = "antigravity-mobile-";
const CACHE_NAME = "antigravity-mobile-v275";
const ASSETS = [
  "/index.html",
  "/style.css?v=156",
  "/js/vendor/katex/katex.min.css?v=1",
  "/js/vendor/katex/katex.min.js?v=1",
  "/js/vendor/katex/mhchem.min.js?v=1",
  "/js/vendor/katex/fonts/KaTeX_Main-Regular.woff2",
  "/js/vendor/katex/fonts/KaTeX_Main-Bold.woff2",
  "/js/vendor/katex/fonts/KaTeX_Main-Italic.woff2",
  "/js/vendor/katex/fonts/KaTeX_Math-Italic.woff2",
  "/js/vendor/katex/fonts/KaTeX_AMS-Regular.woff2",
  "/js/vendor/katex/fonts/KaTeX_Size1-Regular.woff2",
  "/js/vendor/katex/fonts/KaTeX_Size2-Regular.woff2",
  "/js/boot.js?v=45",
  "/js/embed_sandbox.html?v=3",
  "/js/i18n.js?v=88",
  "/js/shared/mgy_dialog.js?v=5",
  "/js/shared/text_interactions.js?v=5",
  "/js/shared/browser_alerts.js?v=8",
  "/js/shared/events_bus.js?v=1",
  "/js/shared/turn_outline.js?v=8",
  "/js/shared/revert_sheet.js?v=6",
  "/js/shared/ai_assist_extras.js?v=10",
  "/js/shared/share_card.js?v=13",
  "/js/shared/composer_extras.js?v=5",
  "/js/shared/power_ux.js?v=5",
  "/js/shared/hub_devices.js?v=8",
  "/js/shared/ui_prefs_sync.js?v=14",
  "/js/shared/drafts_sync.js?v=9",
  "/js/e2ee.js?v=19",
  "/js/error_diagnostics.js?v=17",
  "/js/core.js?v=93",
  "/js/nav.js?v=110",
  "/js/wechat_archive.js?v=5",
  "/js/chat.js?v=102",
  "/js/actions.js?v=79",
  "/js/media.js?v=70",
  "/js/cockpit.js?v=72",
  "/js/scan.js?v=4",
  "/js/msgmenu.js?v=18",
  "/js/slash.js?v=13",
  "/js/workflows.js?v=10",
  "/js/changes.js?v=5",
  "/js/git.js?v=19",
  "/js/models.js?v=12",
  "/js/subagents.js?v=10",
  "/js/swarm.js?v=17",
  "/js/egg.js?v=2",
  "/js/phase3.js?v=55",
  "/js/v233.js?v=39",
  "/js/phase4.js?v=21",
  "/js/push_channels.js?v=8",
  "/js/guest_share_host.js?v=8",
  "/js/init.js?v=124",
  "/favicon.ico?v=4",
  "/icons/favicon-32.png?v=4",
  "/icons/apple-touch-icon.png?v=4",
  "/icons/icon.svg",
  "/icons/icon-192.png?v=4",
  "/icons/icon-512.png",
  "/icons/push-success.png?v=2",
  "/icons/push-action.png?v=2",
  "/icons/push-alert.png?v=2",
  "/icons/push-quota.png?v=2"
];

function parseSwStrictIPv4(h) {
  const m = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(h);
  if (!m) return null;
  const octets = [Number(m[1]), Number(m[2]), Number(m[3]), Number(m[4])];
  for (let i = 0; i < 4; i++) {
    if (!Number.isInteger(octets[i]) || octets[i] < 0 || octets[i] > 255 || String(octets[i]) !== m[i + 1]) {
      return null;
    }
  }
  return octets;
}

function isSwLocalHost(host) {
  const h = String(host || "").toLowerCase();
  if (!h) return true;
  if (h === "localhost" || h === "::1" || h === "[::1]" || h.endsWith(".local")) return true;
  const ipv4 = parseSwStrictIPv4(h);
  if (ipv4) {
    const [a, b] = ipv4;
    if (a === 127 || a === 10) return true;
    if (a === 192 && b === 168) return true;
    if (a === 172 && b >= 16 && b <= 31) return true;
    return false;
  }
  if (h.endsWith(".ts.net")) return true;
  return false;
}

let swForceE2EE = false;

function isSwRelayOrigin(url) {
  const loc = url || self.location;
  if (!loc || loc.protocol !== "https:") return false;
  const h = String(loc.hostname || "").toLowerCase();
  if (isSwLocalHost(h)) return false;
  return swForceE2EE || h.startsWith("r-");
}
const SW_IDB_NAME = "mgy-e2ee-sw";
const SW_IDB_STORE = "kv";
const SW_ENC = new TextEncoder();
const SW_DEC = new TextDecoder();
const SW_SUPPORTS_DEFLATE_RAW = (() => {
  try {
    if (typeof DecompressionStream === "undefined") return false;
    new DecompressionStream("deflate-raw");
    return true;
  } catch (_) {
    return false;
  }
})();

let swCredsCache = null;
let swCredsLoaded = false;
let swCredsGen = 0;
let swCredsLoadPromise = null;
let swAesKey = null;
let swAesKeyB64 = null;
let swClockOffsetMs = 0;
const swDecryptRateLimitUntilByDevice = new Map();
const SW_MAX_TRANSIENT_429_RETRIES = 4;
const SW_RELAY_BURST_PACING_WINDOW_MS = 3500;
const SW_RELAY_BURST_SLOT_INTERVAL_MS = 45;
const SW_RELAY_BURST_INITIAL_PAUSE_MS = 140;
const SW_RELAY_BURST_MAX_HORIZON_MS = 6000;
let swRelayBurstPacedUntil = 0;
let swRelayBurstNextSlot = 0;

function swRecordRelayBurstThrottle() {
  const now = Date.now();
  swRelayBurstPacedUntil = Math.max(swRelayBurstPacedUntil, now + SW_RELAY_BURST_PACING_WINDOW_MS);
  const minNext = now + SW_RELAY_BURST_INITIAL_PAUSE_MS;
  const maxNext = now + SW_RELAY_BURST_MAX_HORIZON_MS;
  swRelayBurstNextSlot = Math.min(Math.max(swRelayBurstNextSlot, minNext), maxNext);
}

function swReserveRelayBurstDelayMs() {
  const now = Date.now();
  if (now >= swRelayBurstPacedUntil) {
    swRelayBurstPacedUntil = 0;
    swRelayBurstNextSlot = 0;
    return 0;
  }
  const maxHorizon = now + SW_RELAY_BURST_MAX_HORIZON_MS;
  const slot = Math.min(Math.max(now, swRelayBurstNextSlot), maxHorizon);
  swRelayBurstNextSlot = Math.min(slot + SW_RELAY_BURST_SLOT_INTERVAL_MS, maxHorizon);
  return Math.max(0, slot - now);
}

function swComputeTransient429BackoffMs(attempt, retryAfterHeader) {
  const bases = [220, 450, 850, 1350];
  const idx = Math.max(0, Math.min(attempt, bases.length - 1));
  let delayMs = bases[idx] + Math.floor(Math.random() * 250);
  const parsedSec = parseInt(String(retryAfterHeader || "").trim(), 10);
  if (Number.isFinite(parsedSec) && parsedSec > 1) {
    delayMs = Math.max(delayMs, Math.min(parsedSec * 1000, 2500));
  }
  return Math.min(delayMs, 2500);
}

function swIsTransientOuter429Code(errCode) {
  return (
    errCode === "tunnel_busy" ||
    errCode === "tunnel_ip_busy" ||
    errCode === "tunnel_rate_limited" ||
    errCode === "e2ee_rpc_busy"
  );
}

let swDbPromise = null;

function openSwIDB() {
  if (swDbPromise) return swDbPromise;
  swDbPromise = new Promise((resolve, reject) => {
    const req = indexedDB.open(SW_IDB_NAME, 1);
    req.onupgradeneeded = () => {
      if (!req.result.objectStoreNames.contains(SW_IDB_STORE)) {
        req.result.createObjectStore(SW_IDB_STORE);
      }
    };
    req.onsuccess = () => {
      const db = req.result;
      if (db && typeof db === "object") {
        db.onclose = () => {
          swDbPromise = null;
        };
        db.onversionchange = () => {
          swDbPromise = null;
          try { db.close?.(); } catch (_) {}
        };
      }
      resolve(db);
    };
    req.onerror = () => {
      swDbPromise = null;
      reject(req.error);
    };
  });
  return swDbPromise;
}

async function idbGetKey(key) {
  try {
    const db = await openSwIDB();
    return await new Promise((resolve) => {
      const tx = db.transaction(SW_IDB_STORE, "readonly");
      const req = tx.objectStore(SW_IDB_STORE).get(key);
      req.onsuccess = () => resolve(req.result !== undefined ? req.result : null);
      req.onerror = () => resolve(null);
    });
  } catch (_) {
    swDbPromise = null;
    return null;
  }
}

async function idbSetKey(key, value) {
  try {
    const db = await openSwIDB();
    await new Promise((resolve) => {
      const tx = db.transaction(SW_IDB_STORE, "readwrite");
      const store = tx.objectStore(SW_IDB_STORE);
      if (value !== null && value !== undefined && value !== false) store.put(value, key);
      else store.delete(key);
      tx.oncomplete = () => resolve();
      tx.onerror = () => resolve();
    });
  } catch (_) {
    swDbPromise = null;
  }
}

async function idbGetCreds() {
  return await idbGetKey("creds");
}

async function idbSetCreds(creds) {
  return await idbSetKey("creds", creds);
}

async function idbSetForceE2EE(flag) {
  return await idbSetKey("forceE2EE", Boolean(flag) ? true : null);
}

async function loadSwCreds() {
  if (swCredsLoaded) return swCredsCache;
  if (swCredsLoadPromise) return swCredsLoadPromise;
  const gen = swCredsGen;
  swCredsLoadPromise = Promise.all([idbGetCreds(), idbGetKey("forceE2EE")])
    .then(([creds, forceFlag]) => {
      // Only commit IDB results if no newer MGY_E2EE_CREDS / 401 clear superseded this read.
      if (gen === swCredsGen) {
        swCredsCache = normalizeSwCreds(creds);
        if (forceFlag === true) swForceE2EE = true;
        swCredsLoaded = true;
      }
      return swCredsCache;
    })
    .finally(() => {
      swCredsLoadPromise = null;
    });
  return swCredsLoadPromise;
}
loadSwCreds().catch(() => {});

function swB64Decode(str) {
  let s = String(str || "").trim().replace(/-/g, "+").replace(/_/g, "/");
  const rem = s.length % 4;
  if (rem > 0) s += "=".repeat(4 - rem);
  const bin = atob(s);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

async function swGetAesKey(keyB64) {
  if (swAesKey && swAesKeyB64 === keyB64) return swAesKey;
  const raw = swB64Decode(keyB64);
  if (raw.length !== 32) {
    throw new Error("invalid e2ee key length");
  }
  swAesKey = await self.crypto.subtle.importKey("raw", raw, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);
  swAesKeyB64 = keyB64;
  return swAesKey;
}

function swRandomHex16() {
  const b = self.crypto.getRandomValues(new Uint8Array(16));
  let s = "";
  for (let i = 0; i < b.length; i++) s += b[i].toString(16).padStart(2, "0");
  return s;
}

async function swInflateRaw(u8) {
  const ds = new DecompressionStream("deflate-raw");
  const stream = new Blob([u8]).stream().pipeThrough(ds);
  return new Uint8Array(await new Response(stream).arrayBuffer());
}

function shouldBridgeRelayE2EEPath(pathname, method, request) {
  const m = String(method || "GET").toUpperCase();
  if (m !== "GET" && m !== "HEAD") return false;
  if (pathname.startsWith("/gateway/sidecar-ui/") || /^\/gateway\/dev-preview\/\d+(?:\/|$)/.test(pathname)) {
    // Do not trap SSE streams inside unary buffered /api/v1/e2ee/rpc (which would hang until
    // relay timeout); Sidecar/DevPreview SSE is bridged via dedicated E2EE WebSocket /gateway/rpc-mux.
    const accept = request && request.headers && typeof request.headers.get === "function"
      ? String(request.headers.get("accept") || "").toLowerCase()
      : "";
    if (accept.includes("text/event-stream")) return false;
    return true;
  }
  return (
    pathname.startsWith("/static/artifacts/") ||
    pathname.startsWith("/api/v1/files/raw") ||
    pathname.startsWith("/api/v1/files/zip-entry") ||
    pathname.startsWith("/api/v1/attachments/")
  );
}

async function fetchViaRelayE2EE(request, url, retriedClockSkew = false, rateLimitAttempt = 0) {
  const creds = await loadSwCreds();
  if (!creds || !creds.deviceId || !creds.keyB64 || !self.crypto || !self.crypto.subtle) {
    if (isSwRelayOrigin(url)) {
      return new Response(
        JSON.stringify({ error: "unauthorized", code: "e2ee_unauthenticated" }),
        {
          status: 401,
          headers: {
            "Content-Type": "application/json",
            "X-Mgy-Error": "e2ee_unauthenticated",
          },
        }
      );
    }
    return fetch(request);
  }
  const devKey = String(creds.deviceId || "").trim();
  if (devKey) {
    const until = swDecryptRateLimitUntilByDevice.get(devKey) || 0;
    if (until > Date.now()) {
      const retryAfter = Math.min(Math.max(Math.ceil((until - Date.now()) / 1000), 1), 120);
      return new Response(JSON.stringify({ error: "e2ee_decrypt_rate_limited" }), {
        status: 429,
        statusText: "Too Many Requests",
        headers: {
          "Content-Type": "application/json; charset=utf-8",
          "Cache-Control": "no-store",
          "X-Mgy-Error": "e2ee_decrypt_rate_limited",
          "Retry-After": String(retryAfter),
        },
      });
    }
    if (until > 0) {
      swDecryptRateLimitUntilByDevice.delete(devKey);
    }
  }
  const swPaceDelayMs = swReserveRelayBurstDelayMs();
  if (swPaceDelayMs > 0) {
    await new Promise((r) => setTimeout(r, swPaceDelayMs));
  }
  const method = String(request.method || "GET").toUpperCase();
  const headersObj = {};
  let hasAuthHeader = false;
  request.headers.forEach((v, k) => {
    const lower = k.toLowerCase();
    if (lower === "accept-encoding" || lower === "cookie") return;
    if (lower === "authorization") hasAuthHeader = true;
    headersObj[k] = v;
  });
  if (!hasAuthHeader && creds.bearer) {
    headersObj["Authorization"] = "Bearer " + creds.bearer;
  }
  const inner = {
    m: method,
    p: (url.pathname || "/") + (url.search || ""),
    h: headersObj,
    ts: Math.round(Date.now() + swClockOffsetMs),
    id: swRandomHex16(),
  };
  let aesKey;
  let frame;
  try {
    aesKey = await swGetAesKey(creds.keyB64);
    const nonce = self.crypto.getRandomValues(new Uint8Array(12));
    const c2sAad = SW_ENC.encode("mgy-e2ee-v1:" + creds.deviceId.trim() + ":c2s");
    const ct = new Uint8Array(
      await self.crypto.subtle.encrypt(
        { name: "AES-GCM", iv: nonce, additionalData: c2sAad },
        aesKey,
        SW_ENC.encode(JSON.stringify(inner))
      )
    );
    frame = new Uint8Array(12 + ct.length);
    frame.set(nonce, 0);
    frame.set(ct, 12);
  } catch (_) {
    swAesKey = null;
    swAesKeyB64 = null;
    return new Response(
      JSON.stringify({ error: "unauthorized", code: "e2ee_key_invalid" }),
      {
        status: 401,
        headers: {
          "Content-Type": "application/json",
          "Cache-Control": "no-store",
          "X-Mgy-Error": "e2ee_key_invalid",
        },
      }
    );
  }

  const outerResp = await fetch("/api/v1/e2ee/rpc", {
    method: "POST",
    credentials: "omit",
    headers: {
      "Content-Type": "application/octet-stream",
      "X-Mgy-E2EE-Device": creds.deviceId,
      "X-Mgy-E2EE-Enc": SW_SUPPORTS_DEFLATE_RAW ? "bin2,flate" : "bin2",
    },
    body: frame,
  });
  if (outerResp.status !== 200) {
    if (outerResp.status === 429) {
      let errCode = String(outerResp.headers?.get?.("X-Mgy-Error") || "").trim().toLowerCase();
      if (!errCode) {
        try {
          const errJson = await outerResp.clone().json();
          errCode = String(errJson?.error || "").trim().toLowerCase();
        } catch (_) {}
      }
      if (errCode === "e2ee_decrypt_rate_limited" && devKey) {
        const rawRa = parseInt(String(outerResp.headers?.get?.("Retry-After") || "").trim(), 10);
        const sec = Math.min(Math.max(Number.isFinite(rawRa) && rawRa > 0 ? rawRa : 60, 1), 120);
        const until = Date.now() + sec * 1000;
        const prev = swDecryptRateLimitUntilByDevice.get(devKey) || 0;
        if (until > prev) {
          swDecryptRateLimitUntilByDevice.set(devKey, until);
        }
        return outerResp;
      }
      if (swIsTransientOuter429Code(errCode) && rateLimitAttempt < SW_MAX_TRANSIENT_429_RETRIES) {
        swRecordRelayBurstThrottle();
        const backoffMs = swComputeTransient429BackoffMs(
          rateLimitAttempt,
          outerResp.headers?.get?.("Retry-After")
        );
        await new Promise((r) => setTimeout(r, backoffMs));
        return await fetchViaRelayE2EE(request, url, retriedClockSkew, rateLimitAttempt + 1);
      }
    }
    if (outerResp.status === 401) {
      let isClockSkew = false;
      try {
        const errJson = await outerResp.clone().json();
        if (errJson && errJson.error === "e2ee_replay_clock_skew") {
          isClockSkew = true;
          if (!retriedClockSkew && typeof errJson.server_ts_ms === "number" && errJson.server_ts_ms > 0) {
            swClockOffsetMs = errJson.server_ts_ms - Date.now();
            return await fetchViaRelayE2EE(request, url, true, rateLimitAttempt);
          }
        }
      } catch (_) {}
      if (!isClockSkew) {
        if (
          swCredsCache &&
          creds &&
          swCredsCache.deviceId === creds.deviceId &&
          swCredsCache.keyB64 === creds.keyB64
        ) {
          swCredsGen++;
          swCredsCache = null;
          swCredsLoaded = true;
          swAesKey = null;
          swAesKeyB64 = null;
          await idbSetCreds(null);
        }
      }
    }
    return outerResp;
  }

  const encBytes = new Uint8Array(await outerResp.arrayBuffer());
  if (encBytes.byteLength < 28) {
    return new Response("Invalid E2EE response payload", { status: 502 });
  }
  let status = 200;
  let decodedHeaders = null;
  let respBody = null;
  try {
    const s2cAad = SW_ENC.encode("mgy-e2ee-v1:" + creds.deviceId.trim() + ":s2c");
    const plainBytes = new Uint8Array(
      await self.crypto.subtle.decrypt(
        { name: "AES-GCM", iv: encBytes.subarray(0, 12), additionalData: s2cAad },
        aesKey,
        encBytes.subarray(12)
      )
    );

    if (plainBytes.length > 0 && (plainBytes[0] === 0x01 || plainBytes[0] === 0x02)) {
      const unpacked =
        plainBytes[0] === 0x02 ? await swInflateRaw(plainBytes.subarray(1)) : plainBytes.subarray(1);
      if (unpacked.byteLength < 4) {
        return new Response("Truncated E2EE binary envelope", { status: 502 });
      }
      const dv = new DataView(unpacked.buffer, unpacked.byteOffset, unpacked.byteLength);
      const metaLen = dv.getUint32(0, false);
      if (metaLen > unpacked.byteLength - 4) {
        return new Response("Malformed E2EE binary envelope length", { status: 502 });
      }
      const meta = JSON.parse(SW_DEC.decode(unpacked.subarray(4, 4 + metaLen)));
      status = meta.s || 200;
      decodedHeaders = meta.h || null;
      const bodySlice = unpacked.subarray(4 + metaLen);
      respBody = bodySlice.length > 0 ? bodySlice : null;
    } else {
      const decoded = JSON.parse(SW_DEC.decode(plainBytes));
      status = decoded.s || 200;
      decodedHeaders = decoded.h || null;
      respBody = decoded.b ? swB64Decode(decoded.b) : null;
    }
  } catch (_) {
    return new Response("Invalid E2EE response payload", { status: 502 });
  }

  const respHeaders = new Headers();
  if (decodedHeaders && typeof decodedHeaders === "object") {
    for (const [k, v] of Object.entries(decodedHeaders)) {
      const lower = k.toLowerCase();
      if (lower === "set-cookie" || lower === "content-length" || lower === "transfer-encoding") continue;
      const valStr = String(v);
      try {
        respHeaders.set(k, valStr);
      } catch (_) {
        try {
          const safeAscii = valStr
            .replace(/[\r\n\u0000]/g, "")
            .replace(/[^\x20-\x7e\t]/g, "_");
          if (safeAscii) respHeaders.set(k, safeAscii);
        } catch (_) {}
      }
    }
  }
  const numericStatus = Number(status);
  if (!Number.isInteger(numericStatus) || numericStatus < 200 || numericStatus > 599) {
    return new Response("Invalid E2EE response status", { status: 502 });
  }
  const isNullBody =
    numericStatus === 204 ||
    numericStatus === 205 ||
    numericStatus === 304 ||
    method === "HEAD";
  return new Response(isNullBody ? null : respBody, {
    status: numericStatus,
    headers: respHeaders,
  });
}

function normalizeSwCreds(raw) {
  if (!raw || typeof raw !== "object") return null;
  const deviceId = typeof raw.deviceId === "string" ? raw.deviceId.trim() : "";
  const keyB64 = typeof raw.keyB64 === "string" ? raw.keyB64.trim() : "";
  if (!deviceId || !keyB64) return null;
  const out = { deviceId, keyB64 };
  if (typeof raw.bearer === "string" && raw.bearer.trim()) {
    out.bearer = raw.bearer.trim();
  }
  return out;
}

self.addEventListener("message", (event) => {
  if (event && event.origin && self.location && event.origin !== self.location.origin) return;
  const data = event.data;
  if (!data || data.type !== "MGY_E2EE_CREDS") return;
  swCredsGen++;
  swCredsCache = normalizeSwCreds(data.creds);
  swCredsLoaded = true;
  swAesKey = null;
  swAesKeyB64 = null;
  swDecryptRateLimitUntilByDevice.clear();
  swRelayBurstPacedUntil = 0;
  swRelayBurstNextSlot = 0;
  const tasks = [idbSetCreds(swCredsCache)];
  if (typeof data.forceE2EE === "boolean") {
    swForceE2EE = data.forceE2EE;
    tasks.push(idbSetForceE2EE(swForceE2EE));
  }
  event.waitUntil(Promise.all(tasks));
});

async function precacheAssetsIncremental() {
  const targetCache = await caches.open(CACHE_NAME);
  let priorCaches = [];
  try {
    const allKeys = await caches.keys();
    const priorKeys = allKeys.filter((k) => k.startsWith(SW_CACHE_PREFIX) && k !== CACHE_NAME);
    priorCaches = await Promise.all(priorKeys.map((k) => caches.open(k)));
  } catch (_) {
    priorCaches = [];
  }

  await Promise.allSettled(
    ASSETS.map(async (assetUrl) => {
      try {
        const existing = await targetCache.match(assetUrl);
        if (existing) return;

        // Immutable ?v=N entries can be copied directly from prior SW shell caches with zero network traffic.
        const isVersioned = assetUrl.includes("?v=");
        if (isVersioned && priorCaches.length > 0) {
          for (let i = 0; i < priorCaches.length; i++) {
            const hit = await priorCaches[i].match(assetUrl);
            if (hit && isCacheableStaticResponse(null, hit)) {
              await targetCache.put(assetUrl, hit.clone());
              return;
            }
          }
        }

        // Let versioned assets reuse HTTP cache on first visit; revalidate unversioned shell assets.
        const req = isVersioned
          ? new Request(assetUrl)
          : new Request(assetUrl, { cache: "no-cache" });
        const resp = await fetch(req);
        if (isCacheableStaticResponse(req, resp)) {
          await targetCache.put(assetUrl, resp);
        }
      } catch (_) {}
    })
  );
}

self.addEventListener("install", (event) => {
  event.waitUntil(precacheAssetsIncremental().catch(() => {}));
  self.skipWaiting();
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches.keys().then((keys) =>
      Promise.all(
        keys
          .filter((k) => k.startsWith(SW_CACHE_PREFIX) && k !== CACHE_NAME)
          .map((k) => caches.delete(k))
      )
    ).then(() => self.clients.claim())
  );
});

function isCacheableStaticResponse(request, response) {
  if (!response || response.status !== 200 || response.type === "opaque") return false;
  try {
    if (request && request.headers && typeof request.headers.get === "function" && request.headers.get("authorization")) {
      return false;
    }
  } catch (_) {}
  try {
    if (response.headers && typeof response.headers.get === "function") {
      if (response.headers.get("set-cookie")) return false;
      const cc = String(response.headers.get("cache-control") || "");
      if (/\b(?:no-store|private)\b/i.test(cc)) return false;
    }
  } catch (_) {}
  return true;
}

function isStaticAssetPathname(pathname) {
  const p = String(pathname || "");
  if (/^\/(?:js|mgy-i18n|icons|symbols-icons)\//.test(p) || /^\/manifest(?:-[a-z0-9-]+)?\.json$/i.test(p)) {
    return true;
  }
  return /\.(?:css|js|mjs|json|png|jpg|jpeg|gif|webp|svg|ico|woff|woff2|ttf|otf|wasm)$/i.test(p);
}

self.addEventListener("fetch", (event) => {
  let url;
  try {
    url = new URL(event.request.url);
  } catch (_) {
    return;
  }

  if (url.origin === self.location.origin && shouldBridgeRelayE2EEPath(url.pathname, event.request.method, event.request)) {
    if (isSwRelayOrigin(url) || swCredsCache || !swCredsLoaded) {
      event.respondWith(fetchViaRelayE2EE(event.request, url));
      return;
    }
  }

  // On relay origins (https://r-*, persisted BYO-Relay forceE2EE, or active E2EE), never serve cached HTML for navigations so Desktop shell & 503 auto-heal always hit network.
  if (
    url.pathname === "/desktop" || url.pathname.startsWith("/desktop/") ||
    url.pathname === "/pwa" || url.pathname.startsWith("/pwa/") ||
    url.pathname === "/share" || url.pathname === "/share.html" || url.pathname.startsWith("/share/")
  ) {
    return;
  }
  if ((isSwRelayOrigin(url) || Boolean(swCredsCache)) && (event.request.mode === "navigate" || url.pathname === "/" || url.pathname === "/index.html")) {
    return;
  }

  // Network-only for cross-origin requests, APIs, dynamic gateway/RPC endpoints, websocket, or authenticated requests
  if (
    url.origin !== self.location.origin ||
    url.pathname.startsWith("/api/") ||
    url.pathname.startsWith("/gateway/") ||
    url.pathname.startsWith("/static/") ||
    url.pathname.startsWith("/_chaos/") ||
    url.pathname.startsWith("/exa.language_server_pb.") ||
    url.pathname.startsWith("/exa.browser_viewer_pb.") ||
    url.pathname.startsWith("/exa.remoting.") ||
    url.pathname.startsWith("/product.v1.") ||
    url.pathname === "/healthz" ||
    url.pathname === "/readyz" ||
    url.pathname === "/onboarding" ||
    url.pathname === "/connect-websocket" ||
    url.pathname.startsWith("/voice/") ||
    url.pathname === "/main.js" ||
    url.pathname === "/jetbox.css" ||
    url.pathname === "/compiled_tailwind.css" ||
    url.pathname === "/prism_bundle.js" ||
    url.pathname === "/diff_worker.js" ||
    url.pathname === "/audio_processor.js" ||
    url.pathname === "/icon.png" ||
    url.pathname === "/antigravityCascadeDone.mp3" ||
    url.pathname === "/antigravityActionRequired.mp3" ||
    url.pathname.startsWith("/workers/") ||
    url.pathname.startsWith("/i18n/") ||
    event.request.method !== "GET"
  ) {
    return;
  }

  // Network-first with offline fallback for navigation requests
  if (event.request.mode === "navigate" || url.pathname === "/" || url.pathname === "/index.html") {
    const canCacheAsIndex = url.pathname === "/" || url.pathname === "/index.html";
    event.respondWith(
      (async () => {
        if (!swCredsLoaded && !isSwLocalHost(url.hostname) && url.protocol === "https:") {
          await loadSwCreds();
        }
        const bypassHtmlCache = isSwRelayOrigin(url) || Boolean(swCredsCache);
        try {
          const networkResponse = await fetch(event.request);
          const navCt = String((networkResponse && networkResponse.headers && networkResponse.headers.get("content-type")) || "").toLowerCase();
          if (!bypassHtmlCache && canCacheAsIndex && isCacheableStaticResponse(event.request, networkResponse) && (!navCt || navCt.includes("text/html"))) {
            try {
              const cache = await caches.open(CACHE_NAME);
              await cache.put("/index.html", networkResponse.clone());
            } catch (_) {}
          }
          return networkResponse;
        } catch (err) {
          if (bypassHtmlCache) {
            throw err;
          }
          const cache = await caches.open(CACHE_NAME);
          const cached = await cache.match("/index.html", { ignoreSearch: true });
          if (cached) return cached;
          const navLang = String((self.navigator && self.navigator.language) || "").toLowerCase().replace(/_/g, "-");
          const offlineMsg = (navLang.startsWith("zh-hant") || navLang.startsWith("zh-tw") || navLang.startsWith("zh-hk") || navLang.startsWith("zh-mo"))
            ? "離線模式：無法連線至閘道"
            : (navLang.startsWith("zh")
                ? "离线模式：无法连接到网关"
                : (navLang.startsWith("ja")
                    ? "オフラインモード：ゲートウェイに接続できません"
                    : (navLang.startsWith("tr")
                        ? "Çevrimdışı: ağ geçidine bağlanılamıyor"
                        : (navLang.startsWith("vi")
                            ? "Ngoại tuyến: không thể kết nối đến gateway"
                            : (navLang.startsWith("ko")
                                ? "오프라인: 게이트웨이에 연결할 수 없습니다"
                                : (navLang.startsWith("pt")
                                    ? "Offline: não foi possível conectar ao gateway"
                                    : (navLang.startsWith("ru")
                                        ? "Офлайн: нет подключения к шлюзу"
                                        : (navLang.startsWith("es")
                                            ? "Sin conexión: no se pudo conectar con el gateway"
                                            : (navLang.startsWith("de")
                                                ? "Offline: keine Verbindung zum Gateway"
                                                : (navLang.startsWith("fr")
                                                    ? "Hors ligne : impossible de se connecter au Gateway"
                                                    : ((navLang === "id" || navLang.startsWith("id-") || navLang === "in" || navLang.startsWith("in-"))
                                                        ? "Offline: tidak dapat terhubung ke gateway"
                                                        : (navLang.startsWith("th")
                                                            ? "ออฟไลน์: ไม่สามารถเชื่อมต่อกับ Gateway ได้"
                                                            : (navLang.startsWith("it")
                                                                ? "Offline: impossibile connettersi al Gateway"
                                                                : (navLang.startsWith("pl")
                                                                    ? "Tryb offline: nie można połączyć z Gateway"
                                                                    : (navLang.startsWith("ar")
                                                                        ? "غير متصل: تعذر الاتصال بـ Gateway"
                                                                        : (navLang.startsWith("uk")
                                                                            ? "Офлайн: не вдається підключитися до Gateway"
                                                                            : ((navLang === "he" || navLang.startsWith("he-") || navLang === "iw" || navLang.startsWith("iw-"))
                                                                                ? "אופליין: לא ניתן להתחבר ל-Gateway"
                                                                                : ((navLang === "ms" || navLang.startsWith("ms-"))
                                                                                    ? "Luar talian: tidak dapat menyambung ke Gateway"
                                                                                    : "Offline: unable to connect to gateway"))))))))))))))))));
          return new Response(offlineMsg, {
            status: 503,
            headers: { "Content-Type": "text/html; charset=utf-8" }
          });
        }
      })()
    );
    return;
  }

  // Only cache recognized static assets; let dynamic/unknown same-origin paths pass straight through.
  if (!isStaticAssetPathname(url.pathname)) {
    return;
  }

  // Immutable versioned assets (?v=...) and bundled vendor fonts use pure Cache-First: zero redundant
  // background SWR fetches on startup, while on-demand heavy assets (e.g. mermaid.min.js?v=1, jsQR.js)
  // lazy-cache on first use.
  const hasVersionParam = url.searchParams.has("v");
  const isImmutableVendorFont = url.pathname.startsWith("/js/vendor/katex/fonts/");
  if (hasVersionParam || isImmutableVendorFont) {
    event.respondWith(
      caches.open(CACHE_NAME).then(async (cache) => {
        const cachedResponse = await cache.match(event.request);
        if (cachedResponse) return cachedResponse;
        try {
          const networkResponse = await fetch(event.request);
          if (isCacheableStaticResponse(event.request, networkResponse)) {
            try {
              await cache.put(event.request, networkResponse.clone());
            } catch (_) {}
          }
          return networkResponse;
        } catch (_) {
          const fallback = await cache.match(event.request, { ignoreSearch: true });
          return fallback || new Response("Asset not found", { status: 504 });
        }
      })
    );
    return;
  }

  // Unversioned same-origin shell assets: stale-while-revalidate with offline fallback
  let resolveBg = null;
  const bgDone = new Promise((resolve) => {
    resolveBg = resolve;
  });
  event.waitUntil(bgDone);
  event.respondWith(
    caches.open(CACHE_NAME).then(async (cache) => {
      const cachedResponse = await cache.match(event.request, { ignoreSearch: true });
      const networkFetch = fetch(event.request)
        .then(async (networkResponse) => {
          if (isCacheableStaticResponse(event.request, networkResponse)) {
            try {
              await cache.put(event.request, networkResponse.clone());
            } catch (_) {}
          }
          return networkResponse;
        })
        .catch(async () => {
          if (cachedResponse) return cachedResponse;
          return new Response("Asset not found", { status: 504 });
        })
        .finally(() => {
          if (resolveBg) resolveBg();
        });

      return cachedResponse || networkFetch;
    }).catch((err) => {
      if (resolveBg) resolveBg();
      throw err;
    })
  );
});
