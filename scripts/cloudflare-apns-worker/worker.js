/**
 * Multigravity APNs Stateless Push Relay (Cloudflare Worker)
 *
 * 架构：零存储、无状态 APNs HTTP/2 签名中继
 * 安全与隐私边界 (MED-06 / v1.3.1 加固):
 *   - 不建数据库、不落盘、不记录任何通知正文与设备映射；
 *   - apns-topic 严格锁定为 Worker Secret 中配置的 APNS_BUNDLE_ID，绝不接受客户端覆盖；
 *   - Alert / Critical Live Activity 与 Routine Live Activity / Background 彻底分桶隔离限流，
 *     常规进度刷屏绝不误伤关键审批/报错送达；
 *   - 叠加单 Token 小时级持续预算、APNs apns-expiration 分层 TTL 与零 PII Analytics Engine 打点；
 *   - 移除浏览器跨域通配符 CORS (*)，且限制跳转 `url` 仅允许应用内安全协议 (`antigravity://`, `agy://`) 或站内相对路径 (`/`)。
 */

const WORKER_VERSION = "1.4.0";
const TEXT_ENCODER = new TextEncoder();
const TEXT_DECODER = new TextDecoder();
const APNS_PROD_HOST = "https://api.push.apple.com";
const APNS_SANDBOX_HOST = "https://api.sandbox.push.apple.com";
const FCM_DEFAULT_TOKEN_URL = "https://oauth2.googleapis.com/token";
const FCM_API_BASE_URL = "https://fcm.googleapis.com";
const FCM_MESSAGING_SCOPE = "https://www.googleapis.com/auth/firebase.messaging";
const JWT_CACHE_TTL_MS = 45 * 60 * 1000;       // 45 minutes (< Apple 50-minute refresh ceiling)
const FCM_TOKEN_CACHE_TTL_MS = 50 * 60 * 1000; // 50 minutes (< Google OAuth2 60-minute TTL)
const MAX_REQUEST_BYTES = 8 * 1024;            // 8 KB request guard
const MAX_APNS_PAYLOAD_BYTES = 4096;           // Apple APNs hard limit (4 KB)
const MAX_FCM_PAYLOAD_BYTES = 4096;            // Firebase FCM data payload hard limit (4 KB)
const MAX_FCM_DATA_KEYS = 32;
const HEX_TOKEN_RE = /^[0-9a-fA-F]{64,256}$/;
const FCM_TOKEN_RE = /^[A-Za-z0-9:_-]{20,512}$/;
const SAFE_APP_SCHEME_RE = /^(?:agy|antigravity|multigravity):\/\/[A-Za-z0-9._~:/?#\[\]@!$&'()*+,;=%-]+$/;
const SAFE_BG_ACTION_RE = /^[a-z0-9][a-z0-9_.-]{0,63}$/i;
const SAFE_FCM_DATA_KEY_RE = /^[A-Za-z0-9_.-]{1,64}$/;
const SAFE_COLLAPSE_KEY_RE = /^[A-Za-z0-9_.:-]{1,64}$/;
const CONTROL_CHAR_RE = /[\x00-\x1f\x7f]/;
const MAX_RAW_COLLAPSE_ID_BYTES = 256;

async function normalizeAPNsCollapseId(raw) {
  if (raw === undefined || raw === null || raw === "") {
    return { ok: true, value: "" };
  }
  const str = String(raw);
  if (CONTROL_CHAR_RE.test(str)) {
    return { ok: false, value: "" };
  }
  const trimmed = str.trim();
  if (!trimmed) {
    return { ok: true, value: "" };
  }
  const encoded = TEXT_ENCODER.encode(trimmed);
  if (encoded.byteLength > MAX_RAW_COLLAPSE_ID_BYTES) {
    return { ok: false, value: "" };
  }
  if (SAFE_COLLAPSE_KEY_RE.test(trimmed)) {
    return { ok: true, value: trimmed };
  }
  const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", encoded));
  let hex = "";
  for (let i = 0; i < 16; i++) {
    hex += digest[i].toString(16).padStart(2, "0");
  }
  return { ok: true, value: `norm-${hex}` };
}

// Isolate-level in-memory cache (zero persistence, zero PII)
let cachedSigningKey = null;
let cachedKeyFingerprint = "";
let cachedJWT = "";
let cachedJWTIssuedAt = 0;
let inflightAPNsJWTRefresh = null;

let cachedFCMSigningKey = null;
let cachedFCMKeyFingerprint = "";
let cachedFCMAccessToken = "";
let cachedFCMAccessTokenExpiresAt = 0;
let inflightFCMRefresh = null;

// Isolate-level parsed config caches (avoids JSON.parse(FIREBASE_SERVICE_ACCOUNT_JSON) on every FCM push)
let cachedFCMConfigRaw = "";
let cachedFCMConfigParsed = null;
let cachedAPNsConfigKey = "";
let cachedAPNsConfigObj = null;

// Per-token coalescing & tiered rate limits
const TOKEN_THROTTLE_MAX_ENTRIES = 2000;
const TOKEN_ROUTINE_UPDATE_MIN_MS = 45_000;   // Edge guard: clamps legacy <=v1.3.0 15s/30s gateways to >=45s
const TOKEN_IDENTICAL_STATE_TTL_MS = 180_000; // Suppress unchanged routine Live Activity state for 3m
const BG_DEDUP_WINDOW_MS = 2_000;
const TOKEN_WINDOW_MS = 10_000;
const TOKEN_HOUR_WINDOW_MS = 3_600_000;
const TOKEN_ENTRY_IDLE_EVICT_MS = 300_000;

const TOKEN_MAX_BURST_PER_WINDOW = 12;
const ALERT_MAX_BURST_PER_WINDOW = 8;
const TOKEN_ROUTINE_MAX_PER_HOUR = 60;   // Routine p=5 Live Activity soft cap -> silent edge coalesce
const TOKEN_CRITICAL_MAX_PER_HOUR = 120; // Critical Live Activity (start / p=10) hourly ceiling
const TOKEN_END_MAX_PER_HOUR = 120;      // Separate end budget so stale cards always dismiss cleanly
const ALERT_MAX_PER_HOUR = 120;          // Alert hourly ceiling per device token
const BG_MAX_PER_HOUR = 120;             // Background silent push hourly cap -> silent edge coalesce
const tokenThrottleMap = new Map();

// Per-IP tiered sliding windows (separate critical vs routine buckets so routine spam never blocks alerts)
const IP_THROTTLE_MAX_ENTRIES = 4096;
const IP_WINDOW_MS = 10_000;
const IP_GLOBAL_ABUSE_MAX_PER_WINDOW = 160; // Pre-parse flood shield only
const IP_CRITICAL_MAX_PER_WINDOW = 60;      // Dedicated bucket for /alert & critical Live Activity
const IP_ROUTINE_MAX_PER_WINDOW = 40;       // Dedicated bucket for routine Live Activity & /background
const ipThrottleMap = new Map();

// APNs expiration TTLs (seconds)
const APNS_TTL_ALERT_SEC = 3600;       // 1h: approvals/completions/errors survive brief offline periods
const APNS_TTL_BACKGROUND_SEC = 300;   // 5m: silent dismiss_approval doesn't linger forever
const APNS_TTL_LA_CRITICAL_SEC = 900;  // 15m: start/end/WAITING_APPROVAL Live Activity transitions
const APNS_TTL_LA_ROUTINE_SEC = 120;   // 2m: short TTL avoids APNs offline queue buildup & wake storms

// Retry-After hints (seconds)
const RELAY_BURST_RETRY_AFTER_SEC = 15;
const RELAY_HOURLY_RETRY_AFTER_SEC = 60;
const APNS_UPSTREAM_RETRY_AFTER_SEC = 60;

function canonicalizeValue(val) {
  if (val === null || typeof val !== "object") {
    return val;
  }
  if (Array.isArray(val)) {
    return val.map(canonicalizeValue);
  }
  const sorted = {};
  for (const key of Object.keys(val).sort()) {
    if (key === "lastUpdated") continue;
    sorted[key] = canonicalizeValue(val[key]);
  }
  return sorted;
}

function contentStateSignature(state) {
  if (!state || typeof state !== "object") return "";
  try {
    return JSON.stringify(canonicalizeValue(state));
  } catch {
    return "";
  }
}

function evictMapFIFO(map, maxEntries, idleMs, now) {
  if (map.size < maxEntries) return;
  for (const [k, v] of map) {
    const ts = v.lastSeenAt || v.windowStartAt || 0;
    if (now - ts > idleMs) {
      map.delete(k);
    }
    if (map.size < maxEntries) return;
  }
  while (map.size >= maxEntries) {
    const oldestKey = map.keys().next().value;
    if (oldestKey === undefined) break;
    map.delete(oldestKey);
  }
}

export function normalizeRateLimitIP(raw) {
  let s = String(raw || "").trim();
  if (!s) return "unknown";
  if (s.startsWith("[") && s.endsWith("]")) s = s.slice(1, -1);
  const pct = s.indexOf("%");
  if (pct >= 0) s = s.slice(0, pct);
  if (!s.includes(":")) {
    return s.slice(0, 64) || "unknown";
  }
  const lower = s.toLowerCase();
  const v4Mapped = lower.match(/^::ffff:(\d{1,3}(?:\.\d{1,3}){3})$/);
  if (v4Mapped) return v4Mapped[1];
  let work = lower;
  const lastColon = work.lastIndexOf(":");
  if (lastColon >= 0 && work.slice(lastColon + 1).includes(".")) {
    const octs = work.slice(lastColon + 1).split(".").map((n) => Number(n));
    if (octs.length === 4 && octs.every((n) => Number.isInteger(n) && n >= 0 && n <= 255)) {
      const hi = ((octs[0] << 8) | octs[1]).toString(16);
      const lo = ((octs[2] << 8) | octs[3]).toString(16);
      work = `${work.slice(0, lastColon)}:${hi}:${lo}`;
    } else {
      return lower.slice(0, 64);
    }
  }
  const halves = work.split("::");
  if (halves.length > 2) return lower.slice(0, 64);
  const left = halves[0] ? halves[0].split(":") : [];
  const right = halves.length === 2 && halves[1] ? halves[1].split(":") : [];
  let groups;
  if (halves.length === 2) {
    const missing = 8 - left.length - right.length;
    if (missing < 0) return lower.slice(0, 64);
    groups = [...left, ...Array(missing).fill("0"), ...right];
  } else {
    if (left.length !== 8) return lower.slice(0, 64);
    groups = left;
  }
  const nums = [];
  for (const g of groups) {
    if (!/^[0-9a-f]{1,4}$/.test(g)) return lower.slice(0, 64);
    nums.push(parseInt(g, 16));
  }
  if (nums[0] === 0 && nums[1] === 0 && nums[2] === 0 && nums[3] === 0 && nums[4] === 0 && nums[5] === 0xffff) {
    return `${nums[6] >> 8}.${nums[6] & 0xff}.${nums[7] >> 8}.${nums[7] & 0xff}`;
  }
  return `${nums[0].toString(16)}:${nums[1].toString(16)}:${nums[2].toString(16)}:${nums[3].toString(16)}::/64`;
}

function checkIPBucket(clientIP, bucket, maxPerWindow) {
  const now = Date.now();
  const ipPart = normalizeRateLimitIP(clientIP);
  const key = `${bucket}:${ipPart}`;
  if (!ipThrottleMap.has(key)) {
    evictMapFIFO(ipThrottleMap, IP_THROTTLE_MAX_ENTRIES, 60_000, now);
  }
  let entry = ipThrottleMap.get(key);
  if (!entry || now - entry.windowStartAt >= IP_WINDOW_MS) {
    entry = { windowStartAt: now, lastSeenAt: now, count: 0 };
  }
  entry.count += 1;
  entry.lastSeenAt = now;
  ipThrottleMap.delete(key);
  ipThrottleMap.set(key, entry);
  return entry.count <= maxPerWindow;
}

function newTokenEntry(now) {
  return {
    lastSeenAt: now,
    // 10s burst windows
    windowStartAt: now,
    alertCount: 0,
    bgCount: 0,
    criticalCount: 0,
    endCount: 0,
    routineBurstCount: 0,
    // 1h sustained windows
    hourWindowStartAt: now,
    alertHourCount: 0,
    bgHourCount: 0,
    criticalHourCount: 0,
    endHourCount: 0,
    routineHourCount: 0,
    // Coalescing state
    lastRoutineAt: 0,
    lastRoutineSig: "",
    lastRoutineSigAt: 0,
    lastBgSig: "",
    lastBgAt: 0,
  };
}

// Fast non-reversible 64-bit dual FNV-1a hash for ephemeral in-memory throttle keys
// (avoids async WebCrypto SHA-256 + TextEncoder allocation on every single push request).
function fastTokenKeyHash(str) {
  let h1 = 0x811c9dc5;
  let h2 = 0x050c5d1f;
  for (let i = 0; i < str.length; i++) {
    const c = str.charCodeAt(i);
    h1 ^= c;
    h1 = Math.imul(h1, 0x01000193);
    h2 ^= c ^ (i & 0xff);
    h2 = Math.imul(h2, 0x01000193);
  }
  return (h1 >>> 0).toString(16).padStart(8, "0") + (h2 >>> 0).toString(16).padStart(8, "0");
}

async function readRequestTextLimited(request, maxBytes) {
  if (!request.body || typeof request.body.getReader !== "function") {
    const text = await request.text();
    if (TEXT_ENCODER.encode(text).byteLength > maxBytes) {
      return { tooLarge: true, text: "" };
    }
    return { tooLarge: false, text };
  }
  const reader = request.body.getReader();
  const chunks = [];
  let totalBytes = 0;
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      if (!value) continue;
      totalBytes += value.byteLength;
      if (totalBytes > maxBytes) {
        try { await reader.cancel(); } catch {}
        return { tooLarge: true, text: "" };
      }
      chunks.push(value);
    }
  } finally {
    try { reader.releaseLock(); } catch {}
  }
  if (chunks.length === 0) {
    return { tooLarge: false, text: "" };
  }
  if (chunks.length === 1) {
    return { tooLarge: false, text: TEXT_DECODER.decode(chunks[0]) };
  }
  const combined = new Uint8Array(totalBytes);
  let offset = 0;
  for (const c of chunks) {
    combined.set(c, offset);
    offset += c.byteLength;
  }
  return { tooLarge: false, text: TEXT_DECODER.decode(combined) };
}

async function checkTokenThrottle(rawToken, event, priority, dedupSig = "", keyPrefix = "") {
  const now = Date.now();
  const kind = keyPrefix || (event === "alert" ? "a" : event === "background" ? "bg" : "la");
  const digest = fastTokenKeyHash(rawToken);
  const key = `${kind}:${digest}`;
  if (!tokenThrottleMap.has(key)) {
    evictMapFIFO(tokenThrottleMap, TOKEN_THROTTLE_MAX_ENTRIES, TOKEN_ENTRY_IDLE_EVICT_MS, now);
  }

  let entry = tokenThrottleMap.get(key);
  if (!entry) {
    entry = newTokenEntry(now);
  } else {
    if (now - entry.windowStartAt >= TOKEN_WINDOW_MS) {
      entry.windowStartAt = now;
      entry.alertCount = 0;
      entry.bgCount = 0;
      entry.criticalCount = 0;
      entry.endCount = 0;
      entry.routineBurstCount = 0;
    }
    if (now - entry.hourWindowStartAt >= TOKEN_HOUR_WINDOW_MS) {
      entry.hourWindowStartAt = now;
      entry.alertHourCount = 0;
      entry.bgHourCount = 0;
      entry.criticalHourCount = 0;
      entry.endHourCount = 0;
      entry.routineHourCount = 0;
    }
  }
  entry.lastSeenAt = now;
  tokenThrottleMap.delete(key);
  tokenThrottleMap.set(key, entry);

  // 1. Routine Live Activity updates (event="update", priority="5"):
  //    Coalesce unchanged state (3m), rapid interval (<45s), or hourly cap (>60/h) silently at edge.
  if (event === "update" && priority === "5") {
    if (
      dedupSig &&
      entry.lastRoutineSig === dedupSig &&
      now - entry.lastRoutineSigAt < TOKEN_IDENTICAL_STATE_TTL_MS
    ) {
      return { action: "coalesce", reason: "coalesced_unchanged" };
    }
    if (now - entry.lastRoutineAt < TOKEN_ROUTINE_UPDATE_MIN_MS) {
      return { action: "coalesce", reason: "coalesced_interval" };
    }
    if (entry.routineHourCount >= TOKEN_ROUTINE_MAX_PER_HOUR) {
      return { action: "coalesce", reason: "coalesced_hourly_cap" };
    }
    if (entry.routineBurstCount >= TOKEN_MAX_BURST_PER_WINDOW) {
      return { action: "coalesce", reason: "coalesced_interval" };
    }
    entry.routineBurstCount += 1;
    entry.routineHourCount += 1;
    entry.lastRoutineAt = now;
    if (dedupSig) {
      entry.lastRoutineSig = dedupSig;
      entry.lastRoutineSigAt = now;
    }
    return { action: "allow" };
  }

  // 2. Terminal Live Activity "end" events get a dedicated budget so cards always dismiss cleanly.
  if (event === "end") {
    if (entry.endCount >= TOKEN_MAX_BURST_PER_WINDOW) {
      return { action: "ratelimit", reason: "RelayRateLimited", retryAfter: RELAY_BURST_RETRY_AFTER_SEC };
    }
    if (entry.endHourCount >= TOKEN_END_MAX_PER_HOUR) {
      return { action: "ratelimit", reason: "RelayHourlyRateLimited", retryAfter: RELAY_HOURLY_RETRY_AFTER_SEC };
    }
    entry.endCount += 1;
    entry.endHourCount += 1;
    entry.lastRoutineAt = 0;
    entry.lastRoutineSig = "";
    entry.lastRoutineSigAt = 0;
    return { action: "allow" };
  }

  // 3. Critical Live Activity events ("start" or priority="10" transitions)
  if (event === "start" || event === "update") {
    if (entry.criticalCount >= TOKEN_MAX_BURST_PER_WINDOW) {
      return { action: "ratelimit", reason: "RelayRateLimited", retryAfter: RELAY_BURST_RETRY_AFTER_SEC };
    }
    if (entry.criticalHourCount >= TOKEN_CRITICAL_MAX_PER_HOUR) {
      return { action: "ratelimit", reason: "RelayHourlyRateLimited", retryAfter: RELAY_HOURLY_RETRY_AFTER_SEC };
    }
    entry.criticalCount += 1;
    entry.criticalHourCount += 1;
    entry.lastRoutineSig = dedupSig || "";
    entry.lastRoutineSigAt = dedupSig ? now : 0;
    return { action: "allow" };
  }

  // 4. Silent background pushes (e.g. dismiss_approval): dedup bursts within 2s & soft-cap hourly
  if (event === "background") {
    if (
      dedupSig &&
      entry.lastBgSig === dedupSig &&
      now - entry.lastBgAt < BG_DEDUP_WINDOW_MS
    ) {
      return { action: "coalesce", reason: "coalesced_background" };
    }
    if (entry.bgHourCount >= BG_MAX_PER_HOUR) {
      return { action: "coalesce", reason: "coalesced_hourly_cap" };
    }
    if (entry.bgCount >= ALERT_MAX_BURST_PER_WINDOW) {
      return { action: "ratelimit", reason: "RelayRateLimited", retryAfter: RELAY_BURST_RETRY_AFTER_SEC };
    }
    entry.bgCount += 1;
    entry.bgHourCount += 1;
    if (dedupSig) {
      entry.lastBgSig = dedupSig;
      entry.lastBgAt = now;
    }
    return { action: "allow" };
  }

  // 5. High-priority user alerts (/v1/push/alert)
  if (entry.alertCount >= ALERT_MAX_BURST_PER_WINDOW) {
    return { action: "ratelimit", reason: "RelayRateLimited", retryAfter: RELAY_BURST_RETRY_AFTER_SEC };
  }
  if (entry.alertHourCount >= ALERT_MAX_PER_HOUR) {
    return { action: "ratelimit", reason: "RelayHourlyRateLimited", retryAfter: RELAY_HOURLY_RETRY_AFTER_SEC };
  }
  entry.alertCount += 1;
  entry.alertHourCount += 1;
  return { action: "allow" };
}

async function checkOptionalEdgeRateLimiter(limiter, key) {
  if (!limiter || typeof limiter.limit !== "function") {
    return true;
  }
  try {
    const res = await limiter.limit({ key: String(key || "unknown").slice(0, 96) });
    return res ? res.success !== false : true;
  } catch {
    return true;
  }
}

function recordMetric(env, { endpoint, event = "", priority = "", outcome, status = 200, reason = "", apnsEnv = "" }) {
  const ds = env && env.APNS_METRICS;
  if (!ds || typeof ds.writeDataPoint !== "function") {
    return;
  }
  try {
    // Zero-PII telemetry: only operational dimensions, never tokens, IPs, titles, or bodies.
    ds.writeDataPoint({
      blobs: [
        String(endpoint || ""),
        String(event || ""),
        String(priority || ""),
        String(outcome || ""),
        String(reason || "").slice(0, 64),
        String(apnsEnv || ""),
      ],
      doubles: [1, Number(status) || 0],
      indexes: [String(endpoint || "unknown").slice(0, 32)],
    });
  } catch {
    // Never fail a push due to telemetry errors.
  }
}

function isSafePushTargetURL(raw) {
  const u = String(raw || "").trim();
  if (!u || u.length > 512) return false;
  if (/[\r\n\t\\]/.test(u) || u.includes("..")) return false;
  if (u.startsWith("/")) {
    return !u.startsWith("//");
  }
  return SAFE_APP_SCHEME_RE.test(u);
}

async function verifyOptionalRelayAuth(request, env) {
  const requiredSecret = (env.APNS_RELAY_AUTH_TOKEN || "").trim();
  if (!requiredSecret) {
    return true;
  }
  const authHeader = String(request.headers.get("authorization") || "").trim();
  const match = /^Bearer\s+(.+)$/i.exec(authHeader);
  if (!match || !match[1]) {
    return false;
  }
  const [da, db] = await Promise.all([
    crypto.subtle.digest("SHA-256", TEXT_ENCODER.encode(match[1].trim())),
    crypto.subtle.digest("SHA-256", TEXT_ENCODER.encode(requiredSecret)),
  ]);
  if (typeof crypto.subtle.timingSafeEqual === "function") {
    return crypto.subtle.timingSafeEqual(da, db);
  }
  const ua = new Uint8Array(da);
  const ub = new Uint8Array(db);
  let diff = 0;
  for (let i = 0; i < ua.length; i++) {
    diff |= ua[i] ^ ub[i];
  }
  return diff === 0;
}

function relayRateLimitResponse(reason, retryAfterSec) {
  const retryAfter = Math.max(1, Math.floor(Number(retryAfterSec) || RELAY_BURST_RETRY_AFTER_SEC));
  return jsonResponse(
    {
      ok: false,
      status: 429,
      reason: reason || "RelayRateLimited",
      source: "relay",
      retry_after: retryAfter,
      unregistered: false,
    },
    429,
    { "Retry-After": String(retryAfter) }
  );
}

export default {
  async fetch(request, env) {
    const url = new URL(request.url);

    if (request.method === "GET" && (url.pathname === "/" || url.pathname === "/healthz")) {
      const apnsConfigured = Boolean(readAPNsConfig(env));
      const fcmConfigured = Boolean(readFCMConfig(env));
      const configured = apnsConfigured || fcmConfigured;
      return jsonResponse({
        status: configured ? "ok" : "unconfigured",
        service: "Multigravity Unified Stateless Push Relay",
        version: WORKER_VERSION,
        configured,
        apns_configured: apnsConfigured,
        fcm_configured: fcmConfigured,
        metrics: Boolean(env && env.APNS_METRICS && typeof env.APNS_METRICS.writeDataPoint === "function"),
      });
    }

    if (request.method !== "POST") {
      return jsonResponse({ ok: false, error: "method not allowed" }, 405);
    }

    if (!(await verifyOptionalRelayAuth(request, env))) {
      return jsonResponse({ ok: false, error: "unauthorized" }, 401);
    }

    const clientIP = normalizeRateLimitIP(request.headers.get("CF-Connecting-IP") || "unknown");
    // Pre-parse flood shield only (high ceiling so normal NAT users & critical alerts are unaffected).
    if (!checkIPBucket(clientIP, "g", IP_GLOBAL_ABUSE_MAX_PER_WINDOW)) {
      recordMetric(env, { endpoint: url.pathname, outcome: "ratelimited", status: 429, reason: "GlobalIPFlood" });
      return relayRateLimitResponse("RelayRateLimited", RELAY_BURST_RETRY_AFTER_SEC);
    }

    // Enforce strict request size cap incrementally while streaming chunks
    const contentLength = Number(request.headers.get("content-length") || "0");
    if (contentLength > MAX_REQUEST_BYTES) {
      return jsonResponse({ ok: false, error: "payload too large" }, 413);
    }

    let rawText;
    try {
      const readRes = await readRequestTextLimited(request, MAX_REQUEST_BYTES);
      if (readRes.tooLarge) {
        return jsonResponse({ ok: false, error: "payload too large" }, 413);
      }
      rawText = readRes.text;
    } catch {
      return jsonResponse({ ok: false, error: "failed to read request body" }, 400);
    }

    let body;
    try {
      body = JSON.parse(rawText);
    } catch {
      return jsonResponse({ ok: false, error: "invalid json" }, 400);
    }
    if (!body || typeof body !== "object" || Array.isArray(body)) {
      return jsonResponse({ ok: false, error: "json body must be an object" }, 400);
    }

    if (url.pathname === "/v1/push/alert") {
      return handleAlertPush(body, env, clientIP);
    }

    if (url.pathname === "/v1/push/background") {
      return handleBackgroundPush(body, env, clientIP);
    }

    if (url.pathname === "/v1/push/live-activity") {
      return handleLiveActivityPush(body, env, clientIP);
    }

    if (url.pathname === "/v1/push/fcm") {
      return handleFCMPush(body, env, clientIP);
    }

    return jsonResponse({ ok: false, error: "not found" }, 404);
  },
};

function resolveAPNsTopic(bundleId, rawSuffix) {
  const suffix = String(rawSuffix || "").trim().toLowerCase();
  if (suffix === "") return bundleId;
  if (suffix === ".watchkitapp") return `${bundleId}.watchkitapp`;
  return null;
}

async function handleAlertPush(body, env, clientIP) {
  const apnsEnv = normalizeAPNsEnv(body.env);
  const cfg = readAPNsConfig(env);
  if (!cfg) {
    return jsonResponse({ ok: false, error: "relay not configured" }, 500);
  }

  const deviceToken = String(body.device_token || "").trim().toLowerCase();
  if (!HEX_TOKEN_RE.test(deviceToken)) {
    return jsonResponse({ ok: false, status: 400, error: "invalid device_token", reason: "BadDeviceToken", source: "relay", unregistered: true }, 400);
  }
  const normAlertCollapse = await normalizeAPNsCollapseId(body.collapse_id);
  if (!normAlertCollapse.ok) {
    return jsonResponse({ ok: false, error: "invalid collapse_id" }, 400);
  }
  const alertCollapseId = normAlertCollapse.value;

  const title = String(body.title || "").trim();
  const bodyText = String(body.body || "").trim();
  if (!title && !bodyText) {
    return jsonResponse({ ok: false, error: "title or body is required" }, 400);
  }

  if (body.url && String(body.url).trim()) {
    const candidateUrl = String(body.url).trim();
    if (!isSafePushTargetURL(candidateUrl)) {
      return jsonResponse({ ok: false, error: "disallowed url scheme (only relative '/' or app deep-links permitted)" }, 400);
    }
  }

  // Dedicated critical IP bucket (never shared with routine Live Activity traffic)
  if (
    !checkIPBucket(clientIP, "c", IP_CRITICAL_MAX_PER_WINDOW) ||
    !(await checkOptionalEdgeRateLimiter(env.APNS_CRITICAL_LIMITER, `alert:${clientIP}`))
  ) {
    recordMetric(env, { endpoint: "alert", event: "alert", priority: "10", outcome: "ratelimited", status: 429, reason: "CriticalIPLimit", apnsEnv });
    return relayRateLimitResponse("RelayRateLimited", RELAY_BURST_RETRY_AFTER_SEC);
  }

  const throttle = await checkTokenThrottle(deviceToken, "alert", "10");
  if (throttle.action === "ratelimit") {
    recordMetric(env, { endpoint: "alert", event: "alert", priority: "10", outcome: "ratelimited", status: 429, reason: throttle.reason, apnsEnv });
    return relayRateLimitResponse(throttle.reason, throttle.retryAfter);
  }

  const alert = {};
  if (title) alert.title = title;
  if (body.subtitle && String(body.subtitle).trim()) {
    alert.subtitle = String(body.subtitle).trim();
  }
  if (bodyText) alert.body = bodyText;

  const aps = {
    alert,
    sound: String(body.sound || "default").trim() || "default",
  };

  const level = normalizeInterruptionLevel(body.interruption_level);
  if (level) {
    aps["interruption-level"] = level;
  }
  if (typeof body.badge === "number" && body.badge >= 0) {
    aps.badge = Math.floor(body.badge);
  }
  if (body.thread_id && String(body.thread_id).trim()) {
    aps["thread-id"] = String(body.thread_id).trim();
  }
  if (body.category && String(body.category).trim()) {
    aps.category = String(body.category).trim();
  }

  const apnsPayload = { aps };
  if (body.cascade_id && String(body.cascade_id).trim()) {
    apnsPayload.cascadeId = String(body.cascade_id).trim();
  }
  if (body.gateway_id && /^[a-zA-Z0-9_-]{4,64}$/.test(String(body.gateway_id).trim())) {
    apnsPayload.gatewayId = String(body.gateway_id).trim();
  }
  if (body.url && String(body.url).trim()) {
    apnsPayload.url = String(body.url).trim();
  }
  if (body.category && String(body.category).trim()) {
    apnsPayload.category = String(body.category).trim();
  }

  const payloadStr = JSON.stringify(apnsPayload);
  if (TEXT_ENCODER.encode(payloadStr).byteLength > MAX_APNS_PAYLOAD_BYTES) {
    return jsonResponse({ ok: false, error: "apns payload exceeds 4KB limit" }, 400);
  }

  const apnsTopic = resolveAPNsTopic(cfg.bundleId, body.topic_suffix);
  if (!apnsTopic) {
    return jsonResponse({ ok: false, error: "disallowed topic_suffix" }, 400);
  }

  const nowSec = Math.floor(Date.now() / 1000);
  const extraHeaders = {
    "apns-push-type": "alert",
    "apns-topic": apnsTopic,
    "apns-priority": "10",
    "apns-expiration": String(nowSec + APNS_TTL_ALERT_SEC),
  };
  if (alertCollapseId) {
    extraHeaders["apns-collapse-id"] = alertCollapseId;
  }

  return dispatchToAPNs(cfg, env, apnsEnv, deviceToken, extraHeaders, payloadStr, {
    endpoint: "alert",
    event: "alert",
    priority: "10",
  });
}

async function handleBackgroundPush(body, env, clientIP) {
  const apnsEnv = normalizeAPNsEnv(body.env);
  const cfg = readAPNsConfig(env);
  if (!cfg) {
    return jsonResponse({ ok: false, error: "relay not configured" }, 500);
  }

  const deviceToken = String(body.device_token || "").trim().toLowerCase();
  if (!HEX_TOKEN_RE.test(deviceToken)) {
    return jsonResponse({ ok: false, status: 400, error: "invalid device_token", reason: "BadDeviceToken", source: "relay", unregistered: true }, 400);
  }

  const action = String(body.action || "").trim();
  if (!SAFE_BG_ACTION_RE.test(action)) {
    return jsonResponse({ ok: false, error: "invalid or missing action" }, 400);
  }

  const bgCascadeId = body.cascade_id ? String(body.cascade_id).trim().slice(0, 128) : "";
  const normBgCollapse = await normalizeAPNsCollapseId(body.collapse_id);
  if (!normBgCollapse.ok) {
    return jsonResponse({ ok: false, error: "invalid collapse_id" }, 400);
  }
  const bgCollapseId = normBgCollapse.value;
  const bgSig = `${action}|${bgCascadeId}|${bgCollapseId}`;

  if (
    !checkIPBucket(clientIP, "r", IP_ROUTINE_MAX_PER_WINDOW) ||
    !(await checkOptionalEdgeRateLimiter(env.APNS_ROUTINE_LIMITER, `bg:${clientIP}`))
  ) {
    recordMetric(env, { endpoint: "background", event: "background", priority: "5", outcome: "coalesced", status: 200, reason: "coalesced_ip_limit", apnsEnv });
    return jsonResponse({
      ok: true,
      status: 200,
      throttled: true,
      reason: "coalesced_ip_limit",
      env: apnsEnv,
    });
  }

  const throttle = await checkTokenThrottle(deviceToken, "background", "5", bgSig);
  if (throttle.action === "coalesce") {
    recordMetric(env, { endpoint: "background", event: "background", priority: "5", outcome: "coalesced", status: 200, reason: throttle.reason, apnsEnv });
    return jsonResponse({
      ok: true,
      status: 200,
      throttled: true,
      reason: throttle.reason || "coalesced_background",
      env: apnsEnv,
    });
  }
  if (throttle.action === "ratelimit") {
    recordMetric(env, { endpoint: "background", event: "background", priority: "5", outcome: "ratelimited", status: 429, reason: throttle.reason, apnsEnv });
    return relayRateLimitResponse(throttle.reason, throttle.retryAfter);
  }

  const apnsPayload = {
    aps: {
      "content-available": 1,
    },
    action,
    category: action,
  };
  if (bgCascadeId) {
    apnsPayload.cascadeId = bgCascadeId;
  }
  if (body.gateway_id && /^[a-zA-Z0-9_-]{4,64}$/.test(String(body.gateway_id).trim())) {
    apnsPayload.gatewayId = String(body.gateway_id).trim();
  }
  if (bgCollapseId) {
    apnsPayload.collapseId = bgCollapseId;
  }

  const payloadStr = JSON.stringify(apnsPayload);
  if (TEXT_ENCODER.encode(payloadStr).byteLength > MAX_APNS_PAYLOAD_BYTES) {
    return jsonResponse({ ok: false, error: "apns payload exceeds 4KB limit" }, 400);
  }

  const apnsTopic = resolveAPNsTopic(cfg.bundleId, body.topic_suffix);
  if (!apnsTopic) {
    return jsonResponse({ ok: false, error: "disallowed topic_suffix" }, 400);
  }

  const nowSec = Math.floor(Date.now() / 1000);
  const extraHeaders = {
    "apns-push-type": "background",
    "apns-topic": apnsTopic,
    "apns-priority": "5",
    "apns-expiration": String(nowSec + APNS_TTL_BACKGROUND_SEC),
  };
  if (bgCollapseId) {
    extraHeaders["apns-collapse-id"] = bgCollapseId;
  }

  return dispatchToAPNs(cfg, env, apnsEnv, deviceToken, extraHeaders, payloadStr, {
    endpoint: "background",
    event: "background",
    priority: "5",
  });
}

async function handleLiveActivityPush(body, env, clientIP) {
  const apnsEnv = normalizeAPNsEnv(body.env);
  const cfg = readAPNsConfig(env);
  if (!cfg) {
    return jsonResponse({ ok: false, error: "relay not configured" }, 500);
  }

  const pushToken = String(body.push_token || "").trim().toLowerCase();
  if (!HEX_TOKEN_RE.test(pushToken)) {
    return jsonResponse({ ok: false, status: 400, error: "invalid push_token", reason: "BadDeviceToken", source: "relay", unregistered: true }, 400);
  }

  const event = String(body.event || "").trim().toLowerCase();
  if (event !== "start" && event !== "update" && event !== "end") {
    return jsonResponse({ ok: false, error: "event must be start, update, or end" }, 400);
  }
  let laCollapseId = "";
  if (event !== "start") {
    const normLaCollapse = await normalizeAPNsCollapseId(body.collapse_id);
    if (!normLaCollapse.ok) {
      return jsonResponse({ ok: false, error: "invalid collapse_id" }, 400);
    }
    laCollapseId = normLaCollapse.value;
  }

  if (!body.content_state || typeof body.content_state !== "object" || Array.isArray(body.content_state)) {
    return jsonResponse({ ok: false, error: "content_state object is required" }, 400);
  }

  const nowSec = Math.floor(Date.now() / 1000);
  const timestamp = typeof body.timestamp === "number" && body.timestamp > 0
    ? Math.floor(body.timestamp)
    : nowSec;

  const aps = {
    timestamp,
    event,
    "content-state": body.content_state,
  };

  if (event === "start") {
    const attributesType = String(body.attributes_type || "").trim();
    if (!attributesType || !body.attributes || typeof body.attributes !== "object" || Array.isArray(body.attributes)) {
      return jsonResponse({ ok: false, error: "start event requires attributes_type and attributes" }, 400);
    }
    aps["attributes-type"] = attributesType;
    aps.attributes = body.attributes;
    if (body.input_push_token) {
      aps["input-push-token"] = 1;
    }
  }

  if (typeof body.stale_date === "number" && body.stale_date > 0) {
    aps["stale-date"] = Math.floor(body.stale_date);
  }
  if (event === "end" && typeof body.dismissal_date === "number" && body.dismissal_date >= 0) {
    aps["dismissal-date"] = Math.floor(body.dismissal_date);
  }

  if (body.alert && typeof body.alert === "object") {
    const laAlert = {};
    if (body.alert.title) laAlert.title = String(body.alert.title);
    if (body.alert.body) laAlert.body = String(body.alert.body);
    const laSound = body.alert.sound ? String(body.alert.sound).trim() : "";
    if (laSound) {
      laAlert.sound = laSound;
    }
    if (laAlert.title || laAlert.body) {
      aps.alert = laAlert;
      if (!laSound) {
        laAlert.sound = "";
      }
    }
  }

  const payloadStr = JSON.stringify({ aps });
  if (TEXT_ENCODER.encode(payloadStr).byteLength > MAX_APNS_PAYLOAD_BYTES) {
    return jsonResponse({ ok: false, error: "live activity payload exceeds 4KB limit" }, 400);
  }

  const priority = body.priority === 5 || String(body.priority) === "5" ? "5" : "10";
  const isRoutine = event === "update" && priority === "5";

  // Split IP rate limiting by priority tier:
  // routine p=5 floods silently coalesce at edge without blocking critical transitions or alerts.
  if (isRoutine) {
    if (
      !checkIPBucket(clientIP, "r", IP_ROUTINE_MAX_PER_WINDOW) ||
      !(await checkOptionalEdgeRateLimiter(env.APNS_ROUTINE_LIMITER, `la:${clientIP}`))
    ) {
      recordMetric(env, { endpoint: "live-activity", event, priority, outcome: "coalesced", status: 200, reason: "coalesced_ip_limit", apnsEnv });
      return jsonResponse({
        ok: true,
        status: 200,
        throttled: true,
        reason: "coalesced_ip_limit",
        env: apnsEnv,
      });
    }
  } else {
    if (
      !checkIPBucket(clientIP, "c", IP_CRITICAL_MAX_PER_WINDOW) ||
      !(await checkOptionalEdgeRateLimiter(env.APNS_CRITICAL_LIMITER, `lac:${clientIP}`))
    ) {
      recordMetric(env, { endpoint: "live-activity", event, priority, outcome: "ratelimited", status: 429, reason: "CriticalIPLimit", apnsEnv });
      return relayRateLimitResponse("RelayRateLimited", RELAY_BURST_RETRY_AFTER_SEC);
    }
  }

  const stateSig = event === "end" ? "" : contentStateSignature(body.content_state);
  const throttle = await checkTokenThrottle(pushToken, event, priority, stateSig);
  if (throttle.action === "coalesce") {
    recordMetric(env, { endpoint: "live-activity", event, priority, outcome: "coalesced", status: 200, reason: throttle.reason, apnsEnv });
    return jsonResponse({
      ok: true,
      status: 200,
      throttled: true,
      reason: throttle.reason || "coalesced_interval",
      env: apnsEnv,
    });
  }
  if (throttle.action === "ratelimit") {
    recordMetric(env, { endpoint: "live-activity", event, priority, outcome: "ratelimited", status: 429, reason: throttle.reason, apnsEnv });
    return relayRateLimitResponse(throttle.reason, throttle.retryAfter);
  }

  const ttlSec = isRoutine ? APNS_TTL_LA_ROUTINE_SEC : APNS_TTL_LA_CRITICAL_SEC;
  const extraHeaders = {
    "apns-push-type": "liveactivity",
    "apns-topic": `${cfg.bundleId}.push-type.liveactivity`,
    "apns-priority": priority,
    "apns-expiration": String(nowSec + ttlSec),
  };
  if (event !== "start" && laCollapseId) {
    extraHeaders["apns-collapse-id"] = laCollapseId;
  }

  return dispatchToAPNs(cfg, env, apnsEnv, pushToken, extraHeaders, payloadStr, {
    endpoint: "live-activity",
    event,
    priority,
  });
}

function isReservedFCMDataKey(key) {
  const lower = String(key || "").toLowerCase();
  if (lower === "from" || lower === "message_type" || lower === "collapse_key") {
    return true;
  }
  return lower.startsWith("google.") || lower.startsWith("gcm.");
}

async function handleFCMPush(body, env, clientIP) {
  const cfg = readFCMConfig(env);
  if (!cfg) {
    return jsonResponse({ ok: false, error: "fcm relay not configured" }, 503);
  }

  const deviceToken = String(body.device_token || "").trim();
  if (!FCM_TOKEN_RE.test(deviceToken)) {
    return jsonResponse({ ok: false, status: 400, error: "invalid device_token", reason: "INVALID_ARGUMENT", source: "relay", unregistered: true }, 400);
  }

  if (!body.data || typeof body.data !== "object" || Array.isArray(body.data)) {
    return jsonResponse({ ok: false, error: "data map is required" }, 400);
  }
  const rawEntries = Object.entries(body.data);
  if (rawEntries.length === 0) {
    return jsonResponse({ ok: false, error: "data map is required" }, 400);
  }
  if (rawEntries.length > MAX_FCM_DATA_KEYS) {
    return jsonResponse({ ok: false, error: "too many data keys" }, 400);
  }

  const cleanData = {};
  for (const [rawKey, rawVal] of rawEntries) {
    const key = String(rawKey || "").trim();
    if (!SAFE_FCM_DATA_KEY_RE.test(key) || isReservedFCMDataKey(key)) {
      return jsonResponse({ ok: false, error: `invalid or reserved data key: ${key}` }, 400);
    }
    cleanData[key] = rawVal === null || rawVal === undefined ? "" : String(rawVal);
  }

  for (const urlKey of ["url", "deeplink"]) {
    const candidate = String(cleanData[urlKey] || "").trim();
    if (candidate) {
      if (!isSafePushTargetURL(candidate)) {
        return jsonResponse({ ok: false, error: "disallowed url scheme (only relative '/' or app deep-links permitted)" }, 400);
      }
      cleanData[urlKey] = candidate;
    }
  }

  const isSilent = Boolean(body.silent) || String(cleanData.silent || "").trim().toLowerCase() === "true";
  const rawCollapseKey = String(body.collapse_key || "").trim().slice(0, 64);
  const collapseKey = rawCollapseKey && SAFE_COLLAPSE_KEY_RE.test(rawCollapseKey) ? rawCollapseKey : "";

  if (isSilent) {
    const action = String(cleanData.action || cleanData.category || "").trim();
    if (!SAFE_BG_ACTION_RE.test(action)) {
      return jsonResponse({ ok: false, error: "invalid or missing silent action" }, 400);
    }
    cleanData.silent = "true";
    if (
      !checkIPBucket(clientIP, "r", IP_ROUTINE_MAX_PER_WINDOW) ||
      !(await checkOptionalEdgeRateLimiter(env.APNS_ROUTINE_LIMITER, `fcmbg:${clientIP}`))
    ) {
      recordMetric(env, { endpoint: "fcm", event: "background", priority: "5", outcome: "coalesced", status: 200, reason: "coalesced_ip_limit", apnsEnv: "fcm" });
      return jsonResponse({ ok: true, status: 200, throttled: true, reason: "coalesced_ip_limit" });
    }
    const bgSig = `${action}|${String(cleanData.cascadeId || "").trim()}|${collapseKey}`;
    const throttle = await checkTokenThrottle(deviceToken, "background", "5", bgSig, "fcm_bg");
    if (throttle.action === "coalesce") {
      recordMetric(env, { endpoint: "fcm", event: "background", priority: "5", outcome: "coalesced", status: 200, reason: throttle.reason, apnsEnv: "fcm" });
      return jsonResponse({ ok: true, status: 200, throttled: true, reason: throttle.reason || "coalesced_background" });
    }
    if (throttle.action === "ratelimit") {
      recordMetric(env, { endpoint: "fcm", event: "background", priority: "5", outcome: "ratelimited", status: 429, reason: throttle.reason, apnsEnv: "fcm" });
      return relayRateLimitResponse(throttle.reason, throttle.retryAfter);
    }
  } else {
    if (!String(cleanData.title || "").trim() && !String(cleanData.body || "").trim()) {
      return jsonResponse({ ok: false, error: "data.title or data.body is required" }, 400);
    }
    if (
      !checkIPBucket(clientIP, "c", IP_CRITICAL_MAX_PER_WINDOW) ||
      !(await checkOptionalEdgeRateLimiter(env.APNS_CRITICAL_LIMITER, `fcm:${clientIP}`))
    ) {
      recordMetric(env, { endpoint: "fcm", event: "alert", priority: "10", outcome: "ratelimited", status: 429, reason: "CriticalIPLimit", apnsEnv: "fcm" });
      return relayRateLimitResponse("RelayRateLimited", RELAY_BURST_RETRY_AFTER_SEC);
    }
    const throttle = await checkTokenThrottle(deviceToken, "alert", "10", "", "fcm_a");
    if (throttle.action === "ratelimit") {
      recordMetric(env, { endpoint: "fcm", event: "alert", priority: "10", outcome: "ratelimited", status: 429, reason: throttle.reason, apnsEnv: "fcm" });
      return relayRateLimitResponse(throttle.reason, throttle.retryAfter);
    }
  }

  const androidPriority = String(body.priority || "").trim().toLowerCase() === "normal" ? "NORMAL" : "HIGH";
  let ttlSec = Number(body.ttl_sec) || 0;
  if (isSilent) {
    if (ttlSec <= 0) ttlSec = APNS_TTL_BACKGROUND_SEC;
    ttlSec = Math.max(30, Math.min(3600, Math.floor(ttlSec)));
  } else {
    if (ttlSec <= 0) ttlSec = APNS_TTL_ALERT_SEC;
    ttlSec = Math.max(60, Math.min(86400, Math.floor(ttlSec)));
  }

  const androidCfg = {
    priority: androidPriority,
    ttl: `${ttlSec}s`,
  };
  if (collapseKey) {
    androidCfg.collapse_key = collapseKey;
  }

  // Strictly Data-only message (NO top-level notification block) so Android
  // AntigravityMessagingService.onMessageReceived() always runs in background/killed states.
  const payloadStr = JSON.stringify({
    message: {
      token: deviceToken,
      data: cleanData,
      android: androidCfg,
    },
  });
  if (TEXT_ENCODER.encode(payloadStr).byteLength > MAX_FCM_PAYLOAD_BYTES) {
    return jsonResponse({ ok: false, error: "fcm payload exceeds 4KB limit" }, 400);
  }

  return dispatchToFCM(cfg, env, payloadStr, {
    endpoint: "fcm",
    event: isSilent ? "background" : "alert",
    priority: androidPriority === "HIGH" ? "10" : "5",
  });
}

async function dispatchToFCM(cfg, env, payloadStr, metricMeta) {
  let accessToken;
  try {
    accessToken = await getOrMintFCMAccessToken(cfg, "");
  } catch (err) {
    recordMetric(env, { ...metricMeta, outcome: "error", status: 502, reason: "FCMOAuthFailed", apnsEnv: "fcm" });
    return jsonResponse({ ok: false, status: 502, source: "fcm", error: `fcm oauth failed: ${err.message}` }, 502);
  }

  const endpoint = `${FCM_API_BASE_URL}/v1/projects/${encodeURIComponent(cfg.projectId)}/messages:send`;
  let lastErr = null;
  for (let attempt = 0; attempt < 2; attempt++) {
    try {
      const resp = await fetch(endpoint, {
        method: "POST",
        headers: {
          authorization: `Bearer ${accessToken}`,
          "content-type": "application/json; charset=utf-8",
        },
        body: payloadStr,
      });

      if (resp.status === 200) {
        let messageId = "";
        try {
          const parsed = await resp.json();
          messageId = String(parsed.name || "").trim();
        } catch {
          // ignore
        }
        recordMetric(env, { ...metricMeta, outcome: "sent", status: 200, reason: "", apnsEnv: "fcm" });
        return jsonResponse({
          ok: true,
          status: 200,
          message_id: messageId,
        });
      }

      const errText = await resp.text();
      if (attempt === 0 && (resp.status === 401 || resp.status >= 500)) {
        if (resp.status === 401) {
          try {
            accessToken = await getOrMintFCMAccessToken(cfg, accessToken);
          } catch (refreshErr) {
            lastErr = refreshErr;
            break;
          }
        }
        continue;
      }

      const { reason, unregistered } = parseFCMv1Error(resp.status, errText);
      const outStatus = resp.status >= 400 && resp.status < 600 ? resp.status : 502;
      const outPayload = {
        ok: false,
        status: resp.status,
        reason,
        source: "fcm",
        unregistered,
      };
      const extraRespHeaders = {};
      if (resp.status === 429) {
        const upstreamRetry = parseRetryAfterSeconds(resp.headers.get("retry-after"));
        const retrySec = upstreamRetry > 0 ? upstreamRetry : APNS_UPSTREAM_RETRY_AFTER_SEC;
        outPayload.retry_after = retrySec;
        extraRespHeaders["Retry-After"] = String(retrySec);
      }

      recordMetric(env, {
        ...metricMeta,
        outcome: unregistered ? "unregistered" : resp.status === 429 ? "fcm_429" : "fcm_err",
        status: resp.status,
        reason: reason || `http_${resp.status}`,
        apnsEnv: "fcm",
      });
      return jsonResponse(outPayload, outStatus, extraRespHeaders);
    } catch (err) {
      lastErr = err;
      if (attempt === 0) {
        continue;
      }
    }
  }

  recordMetric(env, { ...metricMeta, outcome: "upstream_error", status: 502, reason: "FetchFailed", apnsEnv: "fcm" });
  return jsonResponse(
    {
      ok: false,
      status: 502,
      source: "fcm",
      error: `fcm upstream error: ${lastErr ? lastErr.message : "unknown"}`,
    },
    502
  );
}

function parseFCMv1Error(statusCode, rawText) {
  let reason = "";
  let unregistered = false;
  try {
    const parsed = JSON.parse(rawText);
    const errObj = parsed && parsed.error ? parsed.error : null;
    if (errObj) {
      let fcmCode = "";
      if (Array.isArray(errObj.details)) {
        for (const d of errObj.details) {
          if (d && typeof d.errorCode === "string" && d.errorCode.trim()) {
            fcmCode = d.errorCode.trim();
            break;
          }
        }
      }
      reason = fcmCode || String(errObj.status || "").trim() || String(errObj.message || "").trim();
      const msgLower = String(errObj.message || "").toLowerCase();
      if (
        fcmCode === "UNREGISTERED" ||
        fcmCode === "SENDER_ID_MISMATCH" ||
        statusCode === 404 ||
        (statusCode === 400 &&
          (msgLower.includes("not a valid fcm registration token") ||
            msgLower.includes("registration token is not a valid")))
      ) {
        unregistered = true;
      }
    }
  } catch {
    reason = String(rawText || "").slice(0, 200);
  }
  return { reason: reason || String(rawText || "").slice(0, 200), unregistered };
}

function readFCMConfig(env) {
  const raw = String((env && env.FIREBASE_SERVICE_ACCOUNT_JSON) || "");
  if (!raw) return null;
  if (raw === cachedFCMConfigRaw) {
    return cachedFCMConfigParsed;
  }
  const trimmed = raw.trim();
  if (!trimmed) {
    cachedFCMConfigRaw = raw;
    cachedFCMConfigParsed = null;
    return null;
  }
  try {
    const parsed = JSON.parse(trimmed);
    const projectId = String(parsed.project_id || "").trim();
    const clientEmail = String(parsed.client_email || "").trim();
    const privateKey = String(parsed.private_key || "").trim();
    const tokenUri = String(parsed.token_uri || FCM_DEFAULT_TOKEN_URL).trim() || FCM_DEFAULT_TOKEN_URL;
    const cfg = (!projectId || !clientEmail || !privateKey)
      ? null
      : { projectId, clientEmail, privateKey, tokenUri };
    cachedFCMConfigRaw = raw;
    cachedFCMConfigParsed = cfg;
    return cfg;
  } catch {
    cachedFCMConfigRaw = raw;
    cachedFCMConfigParsed = null;
    return null;
  }
}

async function getOrMintFCMAccessToken(cfg, failedToken = "") {
  const now = Date.now();
  const fingerprint = `${cfg.projectId}:${cfg.clientEmail}:${cfg.privateKey.length}`;
  if (
    cachedFCMAccessToken &&
    cachedFCMKeyFingerprint === fingerprint &&
    now < cachedFCMAccessTokenExpiresAt &&
    (!failedToken || cachedFCMAccessToken !== failedToken)
  ) {
    return cachedFCMAccessToken;
  }
  if (inflightFCMRefresh) {
    return inflightFCMRefresh;
  }

  inflightFCMRefresh = (async () => {
    const startMs = Date.now();
    if (!cachedFCMSigningKey || cachedFCMKeyFingerprint !== fingerprint) {
      cachedFCMSigningKey = await importRSAPrivateKey(cfg.privateKey);
      cachedFCMKeyFingerprint = fingerprint;
    }

    const iat = Math.floor(startMs / 1000);
    const header = base64UrlEncodeString(JSON.stringify({ alg: "RS256", typ: "JWT" }));
    const payload = base64UrlEncodeString(
      JSON.stringify({
        iss: cfg.clientEmail,
        sub: cfg.clientEmail,
        scope: FCM_MESSAGING_SCOPE,
        aud: cfg.tokenUri,
        iat,
        exp: iat + 3600,
      })
    );
    const signingInput = `${header}.${payload}`;
    const signature = await crypto.subtle.sign(
      { name: "RSASSA-PKCS1-v1_5" },
      cachedFCMSigningKey,
      TEXT_ENCODER.encode(signingInput)
    );
    const assertion = `${signingInput}.${base64UrlEncodeBytes(new Uint8Array(signature))}`;

    const formBody = new URLSearchParams({
      grant_type: "urn:ietf:params:oauth:grant-type:jwt-bearer",
      assertion,
    }).toString();

    const resp = await fetch(cfg.tokenUri, {
      method: "POST",
      headers: { "content-type": "application/x-www-form-urlencoded" },
      body: formBody,
    });
    const text = await resp.text();
    if (resp.status !== 200) {
      throw new Error(`oauth token endpoint returned ${resp.status}: ${text.slice(0, 200)}`);
    }
    const parsed = JSON.parse(text);
    const token = String(parsed.access_token || "").trim();
    if (!token) {
      throw new Error("oauth token response missing access_token");
    }
    let ttlMs = FCM_TOKEN_CACHE_TTL_MS;
    const expiresIn = Number(parsed.expires_in) || 0;
    if (expiresIn > 0) {
      const margin = Math.min(600, Math.floor(expiresIn / 6));
      const candidateMs = Math.max(30_000, (expiresIn - margin) * 1000);
      ttlMs = Math.min(FCM_TOKEN_CACHE_TTL_MS, candidateMs);
    }
    cachedFCMAccessToken = token;
    cachedFCMAccessTokenExpiresAt = startMs + ttlMs;
    return token;
  })();

  try {
    return await inflightFCMRefresh;
  } finally {
    inflightFCMRefresh = null;
  }
}

async function importRSAPrivateKey(pem) {
  const normalized = pem.replace(/\\n/g, "\n");
  const base64 = normalized
    .replace(/-----BEGIN PRIVATE KEY-----/g, "")
    .replace(/-----END PRIVATE KEY-----/g, "")
    .replace(/\s+/g, "");
  const binary = atob(base64);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) {
    bytes[i] = binary.charCodeAt(i);
  }
  return crypto.subtle.importKey(
    "pkcs8",
    bytes.buffer,
    { name: "RSASSA-PKCS1-v1_5", hash: { name: "SHA-256" } },
    false,
    ["sign"]
  );
}

async function dispatchToAPNs(cfg, env, apnsEnv, token, extraHeaders, payloadStr, metricMeta) {
  let jwt;
  try {
    jwt = await getOrMintAPNsJWT(cfg);
  } catch (err) {
    recordMetric(env, { ...metricMeta, outcome: "error", status: 500, reason: "JWTSignFailed", apnsEnv });
    return jsonResponse({ ok: false, error: `jwt sign failed: ${err.message}` }, 500);
  }

  const isSandbox = apnsEnv === "sandbox";
  const host = isSandbox ? APNS_SANDBOX_HOST : APNS_PROD_HOST;
  const endpoint = `${host}/3/device/${token}`;

  const headers = {
    authorization: `bearer ${jwt}`,
    "content-type": "application/json",
    ...extraHeaders,
  };

  let lastErr = null;
  for (let attempt = 0; attempt < 2; attempt++) {
    try {
      const resp = await fetch(endpoint, {
        method: "POST",
        headers,
        body: payloadStr,
      });

      const apnsId = resp.headers.get("apns-id") || "";
      if (resp.status === 200) {
        recordMetric(env, { ...metricMeta, outcome: "sent", status: 200, reason: "", apnsEnv });
        return jsonResponse({
          ok: true,
          status: 200,
          apns_id: apnsId,
          env: apnsEnv,
        });
      }

      const errText = await resp.text();
      let reason = "";
      try {
        const parsed = JSON.parse(errText);
        reason = parsed.reason || "";
      } catch {
        reason = errText.slice(0, 200);
      }

      // Retry once on transient 5xx from Apple or expired provider token (coalesced refresh)
      if (attempt === 0 && (resp.status >= 500 || reason === "ExpiredProviderToken")) {
        if (reason === "ExpiredProviderToken") {
          try {
            jwt = await getOrMintAPNsJWT(cfg, jwt);
            headers.authorization = `bearer ${jwt}`;
          } catch (refreshErr) {
            lastErr = refreshErr;
            break;
          }
        }
        continue;
      }

      const unregistered =
        resp.status === 410 ||
        reason === "Unregistered" ||
        reason === "BadDeviceToken" ||
        reason === "DeviceTokenNotForTopic" ||
        reason === "BadEnvironmentKeyInToken" ||
        reason === "TopicDisallowed" ||
        reason === "ExpiredToken";

      const outStatus = resp.status >= 400 && resp.status < 600 ? resp.status : 502;
      const outPayload = {
        ok: false,
        status: resp.status,
        apns_id: apnsId,
        reason,
        source: "apns",
        unregistered,
        env: apnsEnv,
      };
      const extraRespHeaders = {};
      if (resp.status === 429) {
        const upstreamRetry = parseRetryAfterSeconds(resp.headers.get("retry-after"));
        const retrySec = upstreamRetry > 0 ? upstreamRetry : APNS_UPSTREAM_RETRY_AFTER_SEC;
        outPayload.retry_after = retrySec;
        extraRespHeaders["Retry-After"] = String(retrySec);
      }

      recordMetric(env, {
        ...metricMeta,
        outcome: unregistered ? "unregistered" : resp.status === 429 ? "apns_429" : "apns_err",
        status: resp.status,
        reason: reason || `http_${resp.status}`,
        apnsEnv,
      });

      return jsonResponse(outPayload, outStatus, extraRespHeaders);
    } catch (err) {
      lastErr = err;
      if (attempt === 0) {
        continue;
      }
    }
  }

  recordMetric(env, { ...metricMeta, outcome: "upstream_error", status: 502, reason: "FetchFailed", apnsEnv });
  return jsonResponse(
    {
      ok: false,
      status: 502,
      source: "apns",
      error: `apns upstream error: ${lastErr ? lastErr.message : "unknown"}`,
    },
    502
  );
}

function normalizeAPNsEnv(raw) {
  return String(raw || "").trim().toLowerCase() === "sandbox" ? "sandbox" : "production";
}

function parseRetryAfterSeconds(raw) {
  if (!raw) return 0;
  const n = Number(String(raw).trim());
  if (Number.isFinite(n) && n > 0) {
    return Math.min(3600, Math.ceil(n));
  }
  const ts = Date.parse(String(raw));
  if (Number.isFinite(ts)) {
    const diff = Math.ceil((ts - Date.now()) / 1000);
    if (diff > 0) return Math.min(3600, diff);
  }
  return 0;
}

function readAPNsConfig(env) {
  const rawKey = (env && env.APNS_PRIVATE_KEY) || "";
  const rawKeyId = (env && env.APNS_KEY_ID) || "";
  const rawTeamId = (env && env.APNS_TEAM_ID) || "";
  const rawBundleId = (env && env.APNS_BUNDLE_ID) || "";
  const cacheKey = `${rawTeamId}\0${rawKeyId}\0${rawBundleId}\0${rawKey.length}\0${rawKey.slice(0, 32)}\0${rawKey.slice(-32)}`;
  if (cacheKey === cachedAPNsConfigKey && cachedAPNsConfigObj && cachedAPNsConfigObj._rawKey === rawKey) {
    return cachedAPNsConfigObj.cfg;
  }
  const privateKey = String(rawKey).trim();
  const keyId = String(rawKeyId).trim();
  const teamId = String(rawTeamId).trim();
  const bundleId = String(rawBundleId).trim();
  const cfg = (!privateKey || !keyId || !teamId || !bundleId)
    ? null
    : { privateKey, keyId, teamId, bundleId };
  cachedAPNsConfigKey = cacheKey;
  cachedAPNsConfigObj = { _rawKey: rawKey, cfg };
  return cfg;
}

function normalizeInterruptionLevel(raw) {
  const v = String(raw || "").trim().toLowerCase();
  if (v === "time-sensitive" || v === "timesensitive") return "time-sensitive";
  if (v === "passive") return "passive";
  if (v === "active") return "active";
  return "";
}

async function getOrMintAPNsJWT(cfg, failedToken = "") {
  const now = Date.now();
  const fingerprint = `${cfg.teamId}:${cfg.keyId}:${cfg.privateKey.length}`;
  if (
    cachedJWT &&
    cachedKeyFingerprint === fingerprint &&
    now - cachedJWTIssuedAt < JWT_CACHE_TTL_MS &&
    (!failedToken || cachedJWT !== failedToken)
  ) {
    return cachedJWT;
  }
  if (inflightAPNsJWTRefresh) {
    return inflightAPNsJWTRefresh;
  }

  inflightAPNsJWTRefresh = (async () => {
    const startMs = Date.now();
    if (!cachedSigningKey || cachedKeyFingerprint !== fingerprint) {
      cachedSigningKey = await importP8PrivateKey(cfg.privateKey);
      cachedKeyFingerprint = fingerprint;
    }

    const header = base64UrlEncodeString(JSON.stringify({ alg: "ES256", kid: cfg.keyId }));
    const payload = base64UrlEncodeString(
      JSON.stringify({ iss: cfg.teamId, iat: Math.floor(startMs / 1000) })
    );
    const signingInput = `${header}.${payload}`;

    const signature = await crypto.subtle.sign(
      { name: "ECDSA", hash: { name: "SHA-256" } },
      cachedSigningKey,
      TEXT_ENCODER.encode(signingInput)
    );

    const jwt = `${signingInput}.${base64UrlEncodeBytes(new Uint8Array(signature))}`;
    cachedJWT = jwt;
    cachedJWTIssuedAt = startMs;
    return jwt;
  })();

  try {
    return await inflightAPNsJWTRefresh;
  } finally {
    inflightAPNsJWTRefresh = null;
  }
}

async function importP8PrivateKey(pem) {
  const normalized = pem.replace(/\\n/g, "\n");
  const base64 = normalized
    .replace(/-----BEGIN PRIVATE KEY-----/g, "")
    .replace(/-----END PRIVATE KEY-----/g, "")
    .replace(/\s+/g, "");
  const binary = atob(base64);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) {
    bytes[i] = binary.charCodeAt(i);
  }
  return crypto.subtle.importKey(
    "pkcs8",
    bytes.buffer,
    { name: "ECDSA", namedCurve: "P-256" },
    false,
    ["sign"]
  );
}

function base64UrlEncodeString(str) {
  return base64UrlEncodeBytes(TEXT_ENCODER.encode(str));
}

function base64UrlEncodeBytes(bytes) {
  const u8 = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
  let binary = "";
  for (let i = 0; i < u8.length; i += 0x8000) {
    binary += String.fromCharCode.apply(null, u8.subarray(i, i + 0x8000));
  }
  return btoa(binary).replace(/=/g, "").replace(/\+/g, "-").replace(/\//g, "_");
}

function jsonResponse(data, status = 200, extraHeaders = {}) {
  return new Response(JSON.stringify(data), {
    status,
    headers: {
      "Content-Type": "application/json; charset=utf-8",
      "Cache-Control": "no-store",
      ...extraHeaders,
    },
  });
}
