/**
 * Multigravity Public Tunnel Dispatcher (Cloudflare Serverless Worker)
 *
 * 架构：方案 A+ — Cloudflare 原生隧道与多 Zone 自动溢流 + 僵尸隧道 GC + TOFU 归属绑定 + Relay V1 协议预埋
 * 作用：
 *   1. 为 Multigravity 网关客户端自动按机器密钥创建、检索专属永久 Cloudflare Tunnel；
 *   2. 支持单 Zone（向后兼容 CF_ZONE_ID + BASE_DOMAIN）与多 Zone 域名池（CF_ZONES），
 *      在单域名触发免费版 200 条 DNS 配额上限时自动 GC 并溢流至备用域名，吃满单账号 1,000 Tunnel 配额；
 *   3. 自动回收长期失联的僵尸隧道与孤儿 DNS 记录（支持 Cron 定时触发 + 请求惰性触发 + 配额满即时触发）；
 *   4. 向前兼容的调度协议：读取客户端 capabilities / client_version 与 Cloudflare request.cf 地理区域，
 *      返回 mode / region / relay_endpoint / zone_domain，预埋无状态 HMAC 鉴权的自建中继（relay_v1）灰度/溢流入口。
 *
 * 安全加固 (CRIT-02):
 *   - 计算 256-bit `ownerHash = SHA256("mgy-owner:" + machineId)` 写入 Cloudflare Tunnel `metadata.owner_hash`；
 *   - 命中已有同名 `mgy-<8hex>` 隧道时：若存量隧道尚无 `metadata.owner_hash` 则自动补写绑定（TOFU 平滑迁移）；
 *     若已存在则使用恒定时间比较强校验，彻底阻断 32-bit `shortId` 碰撞接管；
 *   - 内置单 IP 滑动窗口注册限流（FIFO 满容淘汰）与 `INVITE_CODE` SHA-256 恒定时间校验。
 */

const WORKER_VERSION = "1.8.1";
const TEXT_ENCODER = new TextEncoder();
const TEXT_DECODER = new TextDecoder();
const HEX_LUT = Array.from({ length: 256 }, (_, i) => i.toString(16).padStart(2, "0"));
const MGY_TUNNEL_NAME_RE = /^mgy-([0-9a-f]{8})$/;
const PORTAL_HOST_RE = /^([0-9a-f]{8})\.multigravity\.app$/i;
const DISPATCHER_HOSTS = new Set(["dispatcher.multigravity.app", "dispatcher.jiuge.space"]);
const OPPORTUNISTIC_GC_INTERVAL_MS = 6 * 60 * 60 * 1000; // 6 hours per Worker isolate
const MAX_REGISTER_BODY_BYTES = 4096;

const IP_RATE_WINDOW_MS = 60_000;
const IP_MAX_REGISTERS_PER_WINDOW = 10;
const IP_RATE_MAX_ENTRIES = 4096;
const ipRegisterMap = new Map(); // clientIP -> { windowStartAt, count }

// Isolate-level immediate TOFU cache so concurrent/rapid re-queries before CF API metadata propagation stay protected
const ownerBindCache = new Map(); // tunnelId -> ownerHash (bounded FIFO)
const OWNER_CACHE_MAX_ENTRIES = 4096;

// Isolate-level HMAC CryptoKey cache (uses hardware-accelerated BoringSSL WebCrypto, eliminates 19x importKey on warm isolates)
const HMAC_KEY_CACHE_MAX = 64;
const hmacKeyCache = new Map(); // secret -> Promise<CryptoKey>

// Isolate-level legacy CF tunnel owner map cache (used when ALLOW_UNBOUND_RELAY_OWNERS=true to avoid per-user CF API fetches)
const CF_TUNNEL_MAP_TTL_MS = 10 * 60 * 1000;
let cfTunnelOwnerMapCache = null; // { accountId, expiresAt, map: Map<shortId, ownerHash>, inflight: Promise|null }

// Isolate-level parsed config & per-region response cache (avoids JSON.parse(RELAY_POOL) on every request)
let cachedConfigSnapshot = null;

let lastOpportunisticGcAt = 0;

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

function checkIPRegisterLimit(clientIP) {
  const now = Date.now();
  const key = normalizeRateLimitIP(clientIP);
  if (!ipRegisterMap.has(key) && ipRegisterMap.size >= IP_RATE_MAX_ENTRIES) {
    for (const [k, v] of ipRegisterMap) {
      if (now - v.windowStartAt >= IP_RATE_WINDOW_MS) {
        ipRegisterMap.delete(k);
      }
      if (ipRegisterMap.size < IP_RATE_MAX_ENTRIES) break;
    }
    if (ipRegisterMap.size >= IP_RATE_MAX_ENTRIES) {
      const oldestKey = ipRegisterMap.keys().next().value;
      if (oldestKey !== undefined) {
        ipRegisterMap.delete(oldestKey);
      }
    }
  }

  let entry = ipRegisterMap.get(key);
  if (!entry || now - entry.windowStartAt >= IP_RATE_WINDOW_MS) {
    entry = { windowStartAt: now, count: 0 };
  }
  entry.count += 1;
  // Refresh insertion order for active keys
  ipRegisterMap.delete(key);
  ipRegisterMap.set(key, entry);
  return entry.count <= IP_MAX_REGISTERS_PER_WINDOW;
}

const relayOwnerCache = new Map();

function rememberOwnerBinding(tunnelId, ownerHash) {
  if (!tunnelId || !ownerHash) return;
  if (!ownerBindCache.has(tunnelId) && ownerBindCache.size >= OWNER_CACHE_MAX_ENTRIES) {
    const oldest = ownerBindCache.keys().next().value;
    if (oldest !== undefined) ownerBindCache.delete(oldest);
  }
  ownerBindCache.delete(tunnelId);
  ownerBindCache.set(tunnelId, ownerHash);
}

function rememberRelayOwner(shortId, ownerHash) {
  if (!shortId || !ownerHash) return;
  if (!relayOwnerCache.has(shortId) && relayOwnerCache.size >= OWNER_CACHE_MAX_ENTRIES) {
    const oldest = relayOwnerCache.keys().next().value;
    if (oldest !== undefined) relayOwnerCache.delete(oldest);
  }
  relayOwnerCache.delete(shortId);
  relayOwnerCache.set(shortId, ownerHash);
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

// Enforces persistent shortId -> ownerHash ownership for Relay V1 using `env.RELAY_OWNERS` KV
// (fail-closed on mismatch, KV error, or pre-existing Cloudflare Tunnel owner conflict).
// Keeps the 8-char shortId format unchanged while blocking 32-bit shortId collision hijacks.
async function verifyAndBindRelayOwner(env, shortId, ownerHash, opts = {}) {
  const cfg = opts && opts.cfg;
  const checkExistingCF = Boolean(opts && opts.checkExistingCF && cfg && cfg.hasCFConfig);
  const kv = env && env.RELAY_OWNERS;
  const hasKV = kv && typeof kv.get === "function" && typeof kv.put === "function";

  const verifyNoConflictingCFTunnel = async () => {
    if (!checkExistingCF) {
      return { ok: true };
    }
    const tunnelName = `mgy-${shortId}`;
    try {
      const searchRes = await fetch(
        `https://api.cloudflare.com/client/v4/accounts/${cfg.accountId}/cfd_tunnel?name=${encodeURIComponent(tunnelName)}&is_deleted=false`,
        { headers: cfg.headers }
      );
      if (!searchRes.ok) {
        return { ok: false, status: 503, error: "Relay ownership verification temporarily unavailable" };
      }
      const searchData = await searchRes.json();
      if (!searchData || !searchData.success) {
        return { ok: false, status: 503, error: "Relay ownership verification temporarily unavailable" };
      }
      if (Array.isArray(searchData.result) && searchData.result.length > 0) {
        const existingTunnel = searchData.result[0];
        const existingMeta = (existingTunnel && typeof existingTunnel.metadata === "object" && existingTunnel.metadata)
          ? existingTunnel.metadata
          : {};
        const storedOwnerHash = String(existingMeta.owner_hash || ownerBindCache.get(existingTunnel.id) || "").trim();
        if (storedOwnerHash) {
          const ownerOK = await constantTimeStringEqual(ownerHash, storedOwnerHash);
          if (!ownerOK) {
            return { ok: false, status: 403, error: "Forbidden: relay subdomain ownership verification failed" };
          }
          rememberOwnerBinding(existingTunnel.id, storedOwnerHash);
        }
      }
      return { ok: true };
    } catch (e) {
      console.error("Failed to verify existing CF tunnel owner for relay_v1:", shortId, e);
      return { ok: false, status: 503, error: "Relay ownership verification temporarily unavailable" };
    }
  };

  if (hasKV) {
    const key = `relay-owner:${shortId}`;
    let stored;
    try {
      stored = await kv.get(key);
    } catch (e) {
      console.error("Failed to read RELAY_OWNERS KV:", shortId, e);
      return { ok: false, status: 503, error: "Relay ownership store temporarily unavailable" };
    }
    if (stored && typeof stored === "string" && stored.trim()) {
      const ownerOK = await constantTimeStringEqual(ownerHash, stored.trim());
      if (!ownerOK) {
        return { ok: false, status: 403, error: "Forbidden: relay subdomain ownership verification failed" };
      }
      rememberRelayOwner(shortId, stored.trim());
      return { ok: true };
    }
    const cfCheck = await verifyNoConflictingCFTunnel();
    if (!cfCheck.ok) {
      return cfCheck;
    }
    try {
      await kv.put(key, ownerHash);
    } catch (e) {
      console.error("Failed to write RELAY_OWNERS KV:", shortId, e);
      return { ok: false, status: 503, error: "Relay ownership store temporarily unavailable" };
    }
    rememberRelayOwner(shortId, ownerHash);
    return { ok: true };
  }

  // Public dispatchers without INVITE_CODE MUST bind RELAY_OWNERS KV so cross-PoP isolates cannot
  // issue colliding mgyr1.* tokens for another user's shortId.
  const hasInvite = Boolean(env && String(env.INVITE_CODE || "").trim());
  const allowUnbound = Boolean(env && String(env.ALLOW_UNBOUND_RELAY_OWNERS || "").trim().toLowerCase() === "true");
  if (!hasInvite && !allowUnbound) {
    return { ok: false, status: 503, error: "Relay ownership KV (RELAY_OWNERS) must be bound on public dispatchers" };
  }

  const cached = relayOwnerCache.get(shortId);
  if (cached) {
    const ownerOK = await constantTimeStringEqual(ownerHash, cached);
    if (!ownerOK) {
      return { ok: false, status: 403, error: "Forbidden: relay subdomain ownership verification failed" };
    }
    return { ok: true };
  }
  const skipCFConflict = String(env && env.RELAY_SKIP_CF_OWNER_LOOKUP || "").trim().toLowerCase() === "true";
  if (checkExistingCF && !skipCFConflict) {
    const cfMapCheck = await verifyNoConflictingCFTunnelCached(cfg, shortId, ownerHash);
    if (!cfMapCheck.ok) {
      return cfMapCheck;
    }
  }
  rememberRelayOwner(shortId, ownerHash);
  return { ok: true };
}

async function verifyNoConflictingCFTunnelCached(cfg, shortId, ownerHash) {
  const now = Date.now();
  if (!cfTunnelOwnerMapCache || cfTunnelOwnerMapCache.accountId !== cfg.accountId || now >= cfTunnelOwnerMapCache.expiresAt) {
    if (!cfTunnelOwnerMapCache || cfTunnelOwnerMapCache.accountId !== cfg.accountId || !cfTunnelOwnerMapCache.inflight) {
      const fetchTask = (async () => {
        const res = await fetch(
          `https://api.cloudflare.com/client/v4/accounts/${cfg.accountId}/cfd_tunnel?is_deleted=false&per_page=100`,
          { headers: cfg.headers }
        );
        if (!res.ok) {
          throw new Error(`cfd_tunnel list HTTP ${res.status}`);
        }
        const data = await res.json();
        if (!data || data.success !== true || !Array.isArray(data.result)) {
          throw new Error("cfd_tunnel list malformed");
        }
        const map = new Map();
        for (const t of data.result) {
          const m = MGY_TUNNEL_NAME_RE.exec(String(t?.name || ""));
          if (!m) continue;
          const oh = String(t?.metadata?.owner_hash || ownerBindCache.get(t.id) || "").trim();
          if (oh) {
            map.set(m[1], oh);
          }
        }
        return map;
      })();
      cfTunnelOwnerMapCache = {
        accountId: cfg.accountId,
        expiresAt: 0,
        map: null,
        inflight: fetchTask,
      };
    }
    try {
      const map = await cfTunnelOwnerMapCache.inflight;
      cfTunnelOwnerMapCache = {
        accountId: cfg.accountId,
        expiresAt: Date.now() + CF_TUNNEL_MAP_TTL_MS,
        map,
        inflight: null,
      };
    } catch (e) {
      cfTunnelOwnerMapCache = null;
      console.error("Failed to refresh legacy CF tunnel owner map:", e);
      return { ok: false, status: 503, error: "Relay ownership verification temporarily unavailable" };
    }
  }

  const storedOwnerHash = cfTunnelOwnerMapCache.map ? cfTunnelOwnerMapCache.map.get(shortId) : "";
  if (storedOwnerHash) {
    const ownerOK = await constantTimeStringEqual(ownerHash, storedOwnerHash);
    if (!ownerOK) {
      return { ok: false, status: 403, error: "Forbidden: relay subdomain ownership verification failed" };
    }
  }
  return { ok: true };
}

/**
 * Parses configured Cloudflare DNS zones.
 * Supports:
 *   1. Legacy single zone via CF_ZONE_ID + BASE_DOMAIN (always preserved as primary zone[0] when set).
 *   2. Multi-zone pool via CF_ZONES:
 *      - JSON array: `[{"zone_id":"...","base_domain":"jiuge.space"}, ...]`
 *      - Compact string: `zoneId1:jiuge.space,zoneId2:mgy1.xyz`
 */
export function parseZonesConfig(env) {
  const zones = [];
  const seenZoneIds = new Set();
  const seenDomains = new Set();

  const pushZone = (zoneId, baseDomain) => {
    const zid = String(zoneId || "").trim();
    const dom = String(baseDomain || "").trim().toLowerCase().replace(/^\.+|\.+$/g, "");
    if (!zid || !dom) return;
    if (seenZoneIds.has(zid) || seenDomains.has(dom)) return;
    seenZoneIds.add(zid);
    seenDomains.add(dom);
    zones.push({ zoneId: zid, baseDomain: dom });
  };

  const legacyZoneId = (env.CF_ZONE_ID || env.CLOUDFLARE_ZONE_ID || "").trim();
  const legacyBaseDomain = (env.BASE_DOMAIN || "jiuge.space").trim().toLowerCase();
  if (legacyZoneId && legacyBaseDomain) {
    pushZone(legacyZoneId, legacyBaseDomain);
  }

  const rawZones = String(env.CF_ZONES || env.CLOUDFLARE_ZONES || "").trim();
  if (rawZones) {
    if (rawZones.startsWith("[")) {
      try {
        const parsed = JSON.parse(rawZones);
        if (Array.isArray(parsed)) {
          for (const item of parsed) {
            if (item && typeof item === "object") {
              pushZone(item.zone_id || item.zoneId || item.id, item.base_domain || item.baseDomain || item.domain);
            }
          }
        }
      } catch (e) {
        console.error("Failed to parse CF_ZONES JSON:", e);
      }
    } else {
      for (const token of rawZones.split(",")) {
        const trimmed = token.trim();
        if (!trimmed) continue;
        const sepIdx = trimmed.indexOf(":");
        if (sepIdx <= 0) continue;
        pushZone(trimmed.slice(0, sepIdx), trimmed.slice(sepIdx + 1));
      }
    }
  }

  return zones;
}

/**
 * Parses a JSON map or single scalar value for regional relay config.
 */
export function parseRegionMap(raw) {
  const trimmed = String(raw || "").trim();
  if (!trimmed) return {};
  if (trimmed.startsWith("{")) {
    try {
      const obj = JSON.parse(trimmed);
      if (obj && typeof obj === "object" && !Array.isArray(obj)) {
        const out = {};
        for (const [k, v] of Object.entries(obj)) {
          const key = String(k).trim().toLowerCase();
          const val = String(v || "").trim();
          if (key && val) out[key] = val;
        }
        return out;
      }
    } catch (e) {
      console.error("Failed to parse region map JSON:", e);
      return {};
    }
  }
  return { default: trimmed };
}

/**
 * Maps Cloudflare request.cf continent metadata to coarse routing region ("ap" | "us" | "eu" | "auto").
 */
export function detectClientRegion(request) {
  const continent = String(request?.cf?.continent || "").trim().toUpperCase();
  switch (continent) {
    case "AS":
    case "OC":
      return "ap";
    case "EU":
    case "AF":
      return "eu";
    case "NA":
    case "SA":
      return "us";
    default:
      return "auto";
  }
}

/**
 * Orders candidate zones for new tunnel allocation.
 * - "spillover" (default): always try primary zone[0] first, then overflow to backup zones when quotaExceeded.
 * - "hash": deterministically start at (shortId % zones.length), then spill over to remaining zones.
 */
export function selectOrderedZones(zones, shortId, strategy = "spillover") {
  if (!Array.isArray(zones) || zones.length <= 1) {
    return Array.isArray(zones) ? zones.slice() : [];
  }
  if (String(strategy || "").toLowerCase() !== "hash") {
    return zones.slice();
  }
  const hashNum = parseInt(String(shortId || "0").slice(0, 8), 16);
  const startIdx = Number.isFinite(hashNum) ? Math.abs(hashNum) % zones.length : 0;
  const ordered = [];
  for (let i = 0; i < zones.length; i++) {
    ordered.push(zones[(startIdx + i) % zones.length]);
  }
  return ordered;
}

function resolveZoneFromMetadata(zones, meta) {
  if (!Array.isArray(zones) || zones.length === 0) return null;
  if (meta && typeof meta === "object") {
    const metaZoneId = String(meta.zone_id || "").trim();
    const metaDomain = String(meta.zone_domain || "").trim().toLowerCase();
    if (metaZoneId) {
      const byId = zones.find((z) => z.zoneId === metaZoneId);
      if (byId) return byId;
    }
    if (metaDomain) {
      const byDom = zones.find((z) => z.baseDomain === metaDomain);
      if (byDom) return byDom;
    }
  }
  return zones[0];
}

function parseCapabilities(raw) {
  if (!Array.isArray(raw) || raw.length === 0) {
    return new Set(["cloudflare"]);
  }
  const caps = new Set();
  for (const item of raw) {
    const s = String(item || "").trim().toLowerCase();
    if (s) caps.add(s);
  }
  if (caps.size === 0) caps.add("cloudflare");
  return caps;
}

/**
 * Parses the multi-VPS relay pool configuration.
 * Primary format: `RELAY_POOL` JSON array:
 *   [{"id":"us1","region":"us","priority":10,"endpoint":"wss://relay.jiuge.space/_mgy_tunnel","health_url":"https://relay.jiuge.space/healthz","base_domain":"jiuge.space","subdomain_prefix":"r-"}]
 * Backward-compatible fallback: synthesizes pool nodes from RELAY_ENDPOINTS + RELAY_BASE_DOMAINS + RELAY_SUBDOMAIN_PREFIX.
 */
export function parseRelayPool(env) {
  const nodes = [];
  const seenIds = new Set();
  const defaultPrefix = String(env.RELAY_SUBDOMAIN_PREFIX || "").trim().toLowerCase();

  const deriveHealthUrl = (endpoint) => {
    try {
      const u = new URL(endpoint);
      const scheme = u.protocol === "wss:" ? "https:" : (u.protocol === "ws:" ? "http:" : u.protocol);
      return `${scheme}//${u.host}/healthz`;
    } catch {
      return "";
    }
  };

  const pushNode = (raw) => {
    if (!raw || typeof raw !== "object") return;
    if (raw.enabled === false) return;
    const endpoint = String(raw.endpoint || "").trim();
    let baseDomain = String(raw.base_domain || raw.baseDomain || "").trim().toLowerCase().replace(/^\.+|\.+$/g, "");
    let prefix = raw.subdomain_prefix !== undefined
      ? String(raw.subdomain_prefix || "").trim().toLowerCase()
      : (raw.subdomainPrefix !== undefined ? String(raw.subdomainPrefix || "").trim().toLowerCase() : defaultPrefix);

    // Also accept compact `host_template` (e.g. "r-{sid}.jiuge.space" or "r-{sid}.jp1.jiuge.space")
    const hostTemplate = String(raw.host_template || raw.hostTemplate || "").trim().toLowerCase();
    if (!baseDomain && hostTemplate.includes("{sid}.")) {
      const idx = hostTemplate.indexOf("{sid}.");
      prefix = hostTemplate.slice(0, idx);
      baseDomain = hostTemplate.slice(idx + "{sid}.".length).replace(/^\.+|\.+$/g, "");
    }
    if (!endpoint || !baseDomain) return;

    const region = String(raw.region || "auto").trim().toLowerCase() || "auto";
    const id = String(raw.id || `${region}-${nodes.length + 1}`).trim().toLowerCase();
    if (seenIds.has(id)) return;
    seenIds.add(id);
    const priority = Number.isFinite(Number(raw.priority)) ? Number(raw.priority) : (nodes.length + 1) * 10;
    const healthUrl = String(raw.health_url || raw.healthUrl || "").trim() || deriveHealthUrl(endpoint);
    const secretEnv = String(raw.secret_env || raw.secretEnv || "").trim();
    const signingSecret = (secretEnv && String(env[secretEnv] || "").trim()) || String(env.RELAY_SIGNING_SECRET || "").trim();
    nodes.push({
      id,
      region,
      priority,
      endpoint,
      healthUrl,
      baseDomain,
      subdomainPrefix: prefix,
      secretEnv,
      signingSecret,
    });
  };

  const rawPool = String(env.RELAY_POOL || "").trim();
  if (rawPool.startsWith("[")) {
    try {
      const parsed = JSON.parse(rawPool);
      if (Array.isArray(parsed)) {
        for (const item of parsed) pushNode(item);
      }
    } catch (e) {
      console.error("Failed to parse RELAY_POOL JSON:", e);
    }
  }

  if (nodes.length === 0) {
    const endpoints = parseRegionMap(env.RELAY_ENDPOINTS || "");
    const baseDomains = parseRegionMap(env.RELAY_BASE_DOMAINS || "");
    const keys = new Set([...Object.keys(endpoints), ...Object.keys(baseDomains)]);
    for (const key of keys) {
      const ep = endpoints[key] || endpoints.default || "";
      const bd = baseDomains[key] || baseDomains.default || "";
      if (!ep || !bd) continue;
      pushNode({
        id: key === "default" ? "primary" : key,
        region: key === "default" ? "auto" : key,
        priority: key === "default" ? 100 : 10,
        endpoint: ep,
        base_domain: bd,
        subdomain_prefix: defaultPrefix,
      });
    }
  }

  nodes.sort((a, b) => a.priority - b.priority || a.id.localeCompare(b.id));
  return nodes;
}

function matchesCachedConfig(snap, env) {
  if (!snap || !env) return false;
  if (
    snap.rawAccountId !== (env.CF_ACCOUNT_ID || env.CLOUDFLARE_ACCOUNT_ID || "") ||
    snap.rawApiToken !== (env.CF_API_TOKEN || env.CLOUDFLARE_API_TOKEN || "") ||
    snap.rawZoneId !== (env.CF_ZONE_ID || env.CLOUDFLARE_ZONE_ID || "") ||
    snap.rawBaseDomain !== (env.BASE_DOMAIN || "") ||
    snap.rawZones !== (env.CF_ZONES || env.CLOUDFLARE_ZONES || "") ||
    snap.rawStaleDays !== (env.STALE_DAYS ?? "") ||
    snap.rawNeverUsedDays !== (env.NEVER_USED_DAYS ?? "") ||
    snap.rawZoneStrategy !== (env.ZONE_STRATEGY || "") ||
    snap.rawRelayPolicy !== (env.RELAY_POLICY || "") ||
    snap.rawRelayEndpoints !== (env.RELAY_ENDPOINTS || "") ||
    snap.rawRelayBaseDomains !== (env.RELAY_BASE_DOMAINS || "") ||
    snap.rawRelaySigningSecret !== (env.RELAY_SIGNING_SECRET || "") ||
    snap.rawRelaySubdomainPrefix !== (env.RELAY_SUBDOMAIN_PREFIX || "") ||
    snap.rawRelayPool !== (env.RELAY_POOL || "") ||
    snap.rawAllowNewCF !== (env.CF_ALLOW_NEW_TUNNELS ?? "")
  ) {
    return false;
  }
  for (let i = 0; i < snap.secretEnvChecks.length; i++) {
    const [k, v] = snap.secretEnvChecks[i];
    if ((env[k] || "") !== v) return false;
  }
  return true;
}

export function readWorkerConfig(env) {
  if (!env || typeof env !== "object") {
    return null;
  }
  if (matchesCachedConfig(cachedConfigSnapshot, env)) {
    return cachedConfigSnapshot.cfg;
  }

  const rawAccountId = env.CF_ACCOUNT_ID || env.CLOUDFLARE_ACCOUNT_ID || "";
  const rawApiToken = env.CF_API_TOKEN || env.CLOUDFLARE_API_TOKEN || "";
  const rawZoneId = env.CF_ZONE_ID || env.CLOUDFLARE_ZONE_ID || "";
  const rawBaseDomain = env.BASE_DOMAIN || "";
  const rawZones = env.CF_ZONES || env.CLOUDFLARE_ZONES || "";
  const rawStaleDays = env.STALE_DAYS ?? "";
  const rawNeverUsedDays = env.NEVER_USED_DAYS ?? "";
  const rawZoneStrategy = env.ZONE_STRATEGY || "";
  const rawRelayPolicy = env.RELAY_POLICY || "";
  const rawRelayEndpoints = env.RELAY_ENDPOINTS || "";
  const rawRelayBaseDomains = env.RELAY_BASE_DOMAINS || "";
  const rawRelaySigningSecret = env.RELAY_SIGNING_SECRET || "";
  const rawRelaySubdomainPrefix = env.RELAY_SUBDOMAIN_PREFIX || "";
  const rawRelayPool = env.RELAY_POOL || "";
  const rawAllowNewCF = env.CF_ALLOW_NEW_TUNNELS ?? "";

  const CF_ACCOUNT_ID = String(rawAccountId).trim();
  const CF_API_TOKEN = String(rawApiToken).trim();
  const zones = parseZonesConfig(env);
  const staleDays = Math.max(3, Number(rawStaleDays) || 14);
  const neverUsedDays = Math.max(1, Number(rawNeverUsedDays) || 3);
  const zoneStrategy = String(rawZoneStrategy || "spillover").trim().toLowerCase() === "hash" ? "hash" : "spillover";
  const normRelayPolicy = String(rawRelayPolicy || "off").trim().toLowerCase();
  const relayPolicy = (normRelayPolicy === "prefer" || normRelayPolicy === "spillover") ? normRelayPolicy : "off";
  const relayEndpoints = parseRegionMap(rawRelayEndpoints);
  const relayBaseDomains = parseRegionMap(rawRelayBaseDomains);
  const relaySigningSecret = String(rawRelaySigningSecret).trim();
  const relaySubdomainPrefix = String(rawRelaySubdomainPrefix).trim().toLowerCase();
  const relayPool = parseRelayPool(env);
  const normAllowNewCF = String(rawAllowNewCF === "" ? "true" : rawAllowNewCF).trim().toLowerCase();
  const allowNewCFTunnels = !(normAllowNewCF === "false" || normAllowNewCF === "0" || normAllowNewCF === "off" || normAllowNewCF === "no");

  const secretEnvChecks = [];
  const seenSecretKeys = new Set();
  for (const n of relayPool) {
    if (n.secretEnv && !seenSecretKeys.has(n.secretEnv)) {
      seenSecretKeys.add(n.secretEnv);
      secretEnvChecks.push([n.secretEnv, env[n.secretEnv] || ""]);
    }
  }

  const hasCFConfig = Boolean(CF_ACCOUNT_ID && CF_API_TOKEN && zones.length > 0);
  const hasRelaySecret = Boolean(relaySigningSecret) || relayPool.some((n) => Boolean(n.signingSecret));
  const hasRelayConfig = relayPolicy !== "off" && relayPool.length > 0 && hasRelaySecret;

  const cfg = (!hasCFConfig && !hasRelayConfig) ? null : {
    hasCFConfig,
    accountId: CF_ACCOUNT_ID,
    apiToken: CF_API_TOKEN,
    zones,
    zoneId: zones[0]?.zoneId || "",
    baseDomain: zones[0]?.baseDomain || "",
    zoneStrategy,
    relayPolicy,
    allowNewCFTunnels,
    relayEndpoints,
    relayBaseDomains,
    relaySigningSecret,
    relaySubdomainPrefix,
    relayPool,
    hasDispatchableRelay: relayPool.some((n) => Boolean(n.signingSecret || relaySigningSecret)),
    orderedByRegion: new Map(),
    poolJsonByRegion: new Map(),
    staleMs: staleDays * 86400 * 1000,
    neverUsedMs: neverUsedDays * 86400 * 1000,
    headers: {
      "Authorization": `Bearer ${CF_API_TOKEN}`,
      "Content-Type": "application/json",
    },
  };

  cachedConfigSnapshot = {
    rawAccountId,
    rawApiToken,
    rawZoneId,
    rawBaseDomain,
    rawZones,
    rawStaleDays,
    rawNeverUsedDays,
    rawZoneStrategy,
    rawRelayPolicy,
    rawRelayEndpoints,
    rawRelayBaseDomains,
    rawRelaySigningSecret,
    rawRelaySubdomainPrefix,
    rawRelayPool,
    rawAllowNewCF,
    secretEnvChecks,
    cfg,
  };
  return cfg;
}

function getOrderedRelayNodes(cfg, pool, region) {
  const norm = String(region || "auto").toLowerCase();
  if (cfg && cfg.orderedByRegion) {
    let ordered = cfg.orderedByRegion.get(norm);
    if (!ordered) {
      ordered = orderRelayNodesForRegion(cfg.relayPool, norm);
      cfg.orderedByRegion.set(norm, ordered);
    }
    return ordered;
  }
  return orderRelayNodesForRegion(pool, norm);
}

function isDispatcherHost(hostname) {
  const h = String(hostname || "").toLowerCase();
  return DISPATCHER_HOSTS.has(h) || h.endsWith(".workers.dev") || h === "localhost" || h === "127.0.0.1";
}

export default {
  async fetch(request, env, ctx) {
    const url = new URL(request.url);
    const hostname = url.hostname.toLowerCase();

    // Dedicated permanent portal subdomain: https://<8hex>.multigravity.app
    const portalMatch = PORTAL_HOST_RE.exec(hostname);
    if (portalMatch) {
      return handleDedicatedPortal(request, env, url, portalMatch[1].toLowerCase());
    }

    // Pass through non-dispatcher proxied hosts (e.g. r-<sid>.multigravity.app for Orange-Cloud E2EE relay)
    if (!isDispatcherHost(hostname)) {
      return fetch(request);
    }

    if (request.method === "OPTIONS") {
      return new Response(null, {
        status: 204,
        headers: {
          "Access-Control-Allow-Origin": "*",
          "Access-Control-Allow-Methods": "GET, POST, OPTIONS",
          "Access-Control-Allow-Headers": "Content-Type, X-Invite-Code",
          "Access-Control-Max-Age": "86400",
        },
      });
    }

    if (request.method === "GET" && (url.pathname === "/" || url.pathname === "/healthz")) {
      const cfg = readWorkerConfig(env);
      const zones = cfg ? cfg.zones : parseZonesConfig(env);
      const pool = cfg ? cfg.relayPool : parseRelayPool(env);
      return jsonResponse({
        status: "ok",
        service: "Multigravity Cloudflare Tunnel Dispatcher",
        version: WORKER_VERSION,
        architecture: "Scheme A+ (Multi-Node E2EE Relay Pool + Permanent Portal + Legacy CF Sunset + Auto GC)",
        base_domain: zones[0]?.baseDomain || env.BASE_DOMAIN || "jiuge.space",
        zones_count: zones.length,
        zone_strategy: cfg ? cfg.zoneStrategy : "spillover",
        relay_policy: cfg ? cfg.relayPolicy : "off",
        allow_new_cf_tunnels: cfg ? cfg.allowNewCFTunnels : true,
        relay_nodes_count: pool.length,
      });
    }

    if (request.method === "GET" && url.pathname === "/api/relay/pool") {
      const cfg = readWorkerConfig(env);
      const region = detectClientRegion(request);
      let bodyJson = cfg && cfg.poolJsonByRegion ? cfg.poolJsonByRegion.get(region) : "";
      if (!bodyJson) {
        const pool = cfg ? cfg.relayPool : parseRelayPool(env);
        const ordered = getOrderedRelayNodes(cfg, pool, region);
        bodyJson = JSON.stringify({
          status: "ok",
          version: WORKER_VERSION,
          region,
          relay_policy: cfg ? cfg.relayPolicy : "off",
          nodes: ordered.map((n) => ({
            id: n.id,
            region: n.region,
            priority: n.priority,
            health_url: n.healthUrl,
            host_template: `${n.subdomainPrefix}{sid}.${n.baseDomain}`,
          })),
        });
        if (cfg && cfg.poolJsonByRegion) {
          cfg.poolJsonByRegion.set(region, bodyJson);
        }
      }
      return new Response(bodyJson, {
        status: 200,
        headers: {
          "Content-Type": "application/json; charset=utf-8",
          "Cache-Control": "public, max-age=300",
          "Access-Control-Allow-Origin": "*",
        },
      });
    }

    if (url.pathname === "/api/tunnel/register" && request.method === "POST") {
      return handleTunnelRegister(request, env, ctx);
    }

    return jsonResponse({ error: "Not Found" }, 404);
  },

  async scheduled(event, env, ctx) {
    ctx.waitUntil(cleanupStaleTunnels(env));
  },
};

async function handleTunnelRegister(request, env, ctx) {
  const cfg = readWorkerConfig(env);
  if (!cfg) {
    return jsonResponse({
      error: "Worker environment misconfigured. Please check CF_ACCOUNT_ID, CF_API_TOKEN, CF_ZONE_ID/CF_ZONES, BASE_DOMAIN.",
    }, 500);
  }

  const clientIP = normalizeRateLimitIP(request.headers.get("CF-Connecting-IP") || "unknown");
  if (!checkIPRegisterLimit(clientIP)) {
    return jsonResponse({ error: "Too many registration requests, please retry later" }, 429);
  }

  const contentLen = Number(request.headers.get("content-length") || "0");
  if (contentLen > MAX_REGISTER_BODY_BYTES) {
    return jsonResponse({ error: "Payload too large" }, 413);
  }

  let readResult;
  try {
    readResult = await readRequestTextLimited(request, MAX_REGISTER_BODY_BYTES);
  } catch {
    return jsonResponse({ error: "Failed to read request body" }, 400);
  }
  if (readResult.tooLarge) {
    return jsonResponse({ error: "Payload too large" }, 413);
  }

  let body;
  try {
    body = JSON.parse(readResult.text);
  } catch {
    return jsonResponse({ error: "Invalid JSON body" }, 400);
  }
  if (!body || typeof body !== "object" || Array.isArray(body)) {
    return jsonResponse({ error: "JSON body must be an object" }, 400);
  }

  const machineId = String(body.machine_id || "").trim();
  const inviteCode = String(body.invite_code || request.headers.get("X-Invite-Code") || "").trim();
  const capabilities = parseCapabilities(body.capabilities);
  const region = detectClientRegion(request);

  if (machineId.length < 16 || machineId.length > 256) {
    return jsonResponse({ error: "machine_id must be between 16 and 256 characters" }, 400);
  }

  const requiredInvite = (env.INVITE_CODE || "").trim();
  if (requiredInvite !== "") {
    const inviteOK = await constantTimeStringEqual(inviteCode, requiredInvite);
    if (!inviteOK) {
      return jsonResponse({ error: "Invalid invite code" }, 403);
    }
  }

  // Optional opportunistic background GC (off by default when Cron handles GC, so fetch CPU stays under 10ms Free limit)
  const enableOpportunisticGc = String(env.ENABLE_OPPORTUNISTIC_GC || "").trim().toLowerCase() === "true";
  const now = Date.now();
  if (enableOpportunisticGc && cfg.hasCFConfig && ctx && typeof ctx.waitUntil === "function" && now - lastOpportunisticGcAt > OPPORTUNISTIC_GC_INTERVAL_MS) {
    lastOpportunisticGcAt = now;
    ctx.waitUntil(cleanupStaleTunnels(env).catch((e) => console.error("Background GC error:", e)));
  }

  const [shortId, ownerHash] = await Promise.all([
    generateStableShortId(machineId),
    computeOwnerHash(machineId),
  ]);
  const tunnelName = `mgy-${shortId}`;
  const reqPort = String(body.target_port || "").trim();
  const targetPort = reqPort === "58900" ? reqPort : (env.TARGET_PORT || "58900");

  // Optional Relay V1 preferred dispatch (or explicit relay-only capability request for dual-track migration)
  const relayOnlyReq = capabilities.has("relay_v1") && !capabilities.has("cloudflare");
  if ((cfg.relayPolicy === "prefer" || (relayOnlyReq && cfg.relayPolicy !== "off")) &&
      capabilities.has("relay_v1") && canDispatchRelay(cfg, region)) {
    const ownerCheck = await verifyAndBindRelayOwner(env, shortId, ownerHash, { cfg, checkExistingCF: true });
    if (!ownerCheck.ok) {
      return jsonResponse({ error: ownerCheck.error }, ownerCheck.status);
    }
    const relayResp = await buildRelayV1Response(cfg, shortId, ownerHash, region);
    if (relayResp) {
      return jsonResponse(relayResp);
    }
  }

  if (!cfg.hasCFConfig) {
    return jsonResponse({
      error: "Relay-only dispatcher requires relay_v1 capability (Cloudflare Tunnel fallback is not configured)",
    }, 400);
  }

  try {
    // 1. Check existing Tunnel by deterministic name
    const searchRes = await fetch(
      `https://api.cloudflare.com/client/v4/accounts/${cfg.accountId}/cfd_tunnel?name=${encodeURIComponent(tunnelName)}&is_deleted=false`,
      { headers: cfg.headers }
    );
    let searchData = null;
    try {
      searchData = await searchRes.json();
    } catch (_) {}
    if (!searchRes.ok || !searchData || searchData.success !== true || !Array.isArray(searchData.result)) {
      return jsonResponse({
        error: "Failed to query existing Cloudflare Tunnel",
        details: (searchData && searchData.errors) || undefined,
      }, 502);
    }

    if (searchData.result.length > 0) {
      const existingTunnel = searchData.result[0];
      const tunnelId = existingTunnel.id;
      const existingMeta = (existingTunnel && typeof existingTunnel.metadata === "object" && existingTunnel.metadata)
        ? existingTunnel.metadata
        : {};
      const storedOwnerHash = String(existingMeta.owner_hash || ownerBindCache.get(tunnelId) || "").trim();

      if (storedOwnerHash) {
        // CRIT-02: Enforce cryptographic ownership match before issuing tunnel token
        const ownerOK = await constantTimeStringEqual(ownerHash, storedOwnerHash);
        if (!ownerOK) {
          return jsonResponse({
            error: "Forbidden: tunnel ownership verification failed",
          }, 403);
        }
      }

      const boundZone = resolveZoneFromMetadata(cfg.zones, existingMeta);
      const candidateZones = [boundZone, ...cfg.zones.filter((z) => z.zoneId !== boundZone.zoneId)];
      const provision = await provisionDnsAcrossZones(env, cfg, candidateZones, tunnelId, shortId);
      if (!provision.ok) {
        if (cfg.relayPolicy === "spillover" && capabilities.has("relay_v1") && canDispatchRelay(cfg, region)) {
          const ownerCheck = await verifyAndBindRelayOwner(env, shortId, ownerHash);
          if (!ownerCheck.ok) {
            return jsonResponse({ error: ownerCheck.error }, ownerCheck.status);
          }
          const relayResp = await buildRelayV1Response(cfg, shortId, ownerHash, region);
          if (relayResp) return jsonResponse(relayResp);
        }
        return jsonResponse({
          error: "Failed to bind Cloudflare DNS record for existing tunnel",
          details: provision.errors,
        }, 502);
      }

      const winZone = provision.zone;
      const subdomain = `${shortId}.${winZone.baseDomain}`;
      const needsMetaPatch = !storedOwnerHash ||
        existingMeta.zone_id !== winZone.zoneId ||
        existingMeta.zone_domain !== winZone.baseDomain;

      let metaPatchedOK = !needsMetaPatch;
      if (needsMetaPatch) {
        const [, patchOK] = await Promise.all([
          setTunnelConfigurations(cfg.accountId, tunnelId, subdomain, targetPort, cfg.headers),
          bindTunnelMetadata(cfg.accountId, tunnelId, existingMeta, {
            owner_hash: ownerHash,
            zone_id: winZone.zoneId,
            zone_domain: winZone.baseDomain,
          }, cfg.headers),
        ]);
        metaPatchedOK = patchOK;
      } else {
        await setTunnelConfigurations(cfg.accountId, tunnelId, subdomain, targetPort, cfg.headers);
      }
      if (metaPatchedOK || storedOwnerHash) {
        rememberOwnerBinding(tunnelId, ownerHash);
      }

      const token = await fetchTunnelToken(cfg.accountId, tunnelId, cfg.headers);
      if (!token) {
        return jsonResponse({
          error: "Existing tunnel found but failed to retrieve run token",
        }, 502);
      }
      return jsonResponse({
        success: true,
        reused: true,
        mode: "cloudflare",
        region,
        relay_endpoint: "",
        zone_domain: winZone.baseDomain,
        tunnel_id: tunnelId,
        tunnel_name: tunnelName,
        subdomain,
        url: `https://${subdomain}`,
        token,
      });
    }

    // 2. Create new Tunnel with cryptographic owner_hash + initial zone metadata
    // Sunset gate: when CF_ALLOW_NEW_TUNNELS is disabled, existing tunnels still renew above
    // while brand-new Cloudflare Tunnel provisioning is blocked in favor of the E2EE relay pool.
    if (!cfg.allowNewCFTunnels) {
      if (capabilities.has("relay_v1") && canDispatchRelay(cfg, region)) {
        const ownerCheck = await verifyAndBindRelayOwner(env, shortId, ownerHash);
        if (!ownerCheck.ok) {
          return jsonResponse({ error: ownerCheck.error }, ownerCheck.status);
        }
        const relayResp = await buildRelayV1Response(cfg, shortId, ownerHash, region);
        if (relayResp) return jsonResponse(relayResp);
      }
      return jsonResponse({
        error: "cloudflare_tunnel_deprecated",
        message: "New Cloudflare Tunnel provisioning is disabled. Please upgrade Multigravity to v1.2.5+ to use the zero-knowledge E2EE relay pool.",
      }, 410);
    }

    const candidateZones = selectOrderedZones(cfg.zones, shortId, cfg.zoneStrategy);
    const primaryCand = candidateZones[0];

    const rawSecret = new Uint8Array(32);
    crypto.getRandomValues(rawSecret);
    const tunnelSecretBase64 = btoa(String.fromCharCode(...rawSecret));

    const createRes = await fetch(
      `https://api.cloudflare.com/client/v4/accounts/${cfg.accountId}/cfd_tunnel`,
      {
        method: "POST",
        headers: cfg.headers,
        body: JSON.stringify({
          name: tunnelName,
          tunnel_secret: tunnelSecretBase64,
          metadata: {
            owner_hash: ownerHash,
            zone_id: primaryCand.zoneId,
            zone_domain: primaryCand.baseDomain,
          },
        }),
      }
    );
    let createData = null;
    try {
      createData = await createRes.json();
    } catch (_) {}
    if (!createRes.ok || !createData || createData.success !== true || !createData.result) {
      if (cfg.relayPolicy === "spillover" && capabilities.has("relay_v1") && canDispatchRelay(cfg, region)) {
        const ownerCheck = await verifyAndBindRelayOwner(env, shortId, ownerHash, { cfg, checkExistingCF: true });
        if (!ownerCheck.ok) {
          return jsonResponse({ error: ownerCheck.error }, ownerCheck.status);
        }
        const relayResp = await buildRelayV1Response(cfg, shortId, ownerHash, region);
        if (relayResp) return jsonResponse(relayResp);
      }
      return jsonResponse({
        error: "Failed to create Cloudflare Tunnel",
        details: (createData && createData.errors) || undefined,
      }, 502);
    }
    const tunnelId = createData.result.id;
    rememberOwnerBinding(tunnelId, ownerHash);

    // 3. Provision DNS across configured zones (with GC retry + automatic zone spillover)
    const provision = await provisionDnsAcrossZones(env, cfg, candidateZones, tunnelId, shortId);
    if (!provision.ok) {
      // Roll back newly created orphan tunnel so we do not leak an unroutable tunnel
      ownerBindCache.delete(tunnelId);
      await deleteTunnelSafe(cfg.accountId, tunnelId, cfg.headers);
      if (cfg.relayPolicy === "spillover" && capabilities.has("relay_v1") && canDispatchRelay(cfg, region)) {
        const ownerCheck = await verifyAndBindRelayOwner(env, shortId, ownerHash);
        if (!ownerCheck.ok) {
          return jsonResponse({ error: ownerCheck.error }, ownerCheck.status);
        }
        const relayResp = await buildRelayV1Response(cfg, shortId, ownerHash, region);
        if (relayResp) return jsonResponse(relayResp);
      }
      return jsonResponse({
        error: "Failed to provision Cloudflare DNS record (zone record quota may be full)",
        details: provision.errors,
      }, 502);
    }

    const winZone = provision.zone;
    const subdomain = `${shortId}.${winZone.baseDomain}`;
    const postTasks = [
      setTunnelConfigurations(cfg.accountId, tunnelId, subdomain, targetPort, cfg.headers),
    ];
    if (winZone.zoneId !== primaryCand.zoneId) {
      postTasks.push(bindTunnelMetadata(cfg.accountId, tunnelId, { owner_hash: ownerHash }, {
        owner_hash: ownerHash,
        zone_id: winZone.zoneId,
        zone_domain: winZone.baseDomain,
      }, cfg.headers));
    }
    await Promise.all(postTasks);

    const token = await fetchTunnelToken(cfg.accountId, tunnelId, cfg.headers);
    if (!token) {
      return jsonResponse({
        error: "Tunnel created but failed to retrieve run token",
      }, 502);
    }

    return jsonResponse({
      success: true,
      reused: false,
      mode: "cloudflare",
      region,
      relay_endpoint: "",
      zone_domain: winZone.baseDomain,
      tunnel_id: tunnelId,
      tunnel_name: tunnelName,
      subdomain,
      url: `https://${subdomain}`,
      token,
    });
  } catch (err) {
    return jsonResponse({
      error: "Internal error processing tunnel dispatch",
      message: err.message,
    }, 500);
  }
}

export function orderRelayNodesForRegion(pool, region) {
  if (!Array.isArray(pool) || pool.length === 0) return [];
  const norm = String(region || "auto").toLowerCase();
  return pool.slice().sort((a, b) => {
    const aMatch = (norm !== "auto" && a.region === norm) ? 0 : 1;
    const bMatch = (norm !== "auto" && b.region === norm) ? 0 : 1;
    if (aMatch !== bMatch) return aMatch - bMatch;
    if (a.priority !== b.priority) return a.priority - b.priority;
    return a.id.localeCompare(b.id);
  });
}

function canDispatchRelay(cfg) {
  if (!cfg || !Array.isArray(cfg.relayPool)) return false;
  if (typeof cfg.hasDispatchableRelay === "boolean") return cfg.hasDispatchableRelay;
  return cfg.relayPool.some((n) => Boolean(n.signingSecret || cfg.relaySigningSecret));
}

function getCachedHmacKey(secret) {
  let keyPromise = hmacKeyCache.get(secret);
  if (!keyPromise) {
    if (hmacKeyCache.size >= HMAC_KEY_CACHE_MAX) {
      const oldest = hmacKeyCache.keys().next().value;
      if (oldest !== undefined) hmacKeyCache.delete(oldest);
    }
    keyPromise = crypto.subtle
      .importKey(
        "raw",
        TEXT_ENCODER.encode(secret),
        { name: "HMAC", hash: "SHA-256" },
        false,
        ["sign"]
      )
      .catch((err) => {
        hmacKeyCache.delete(secret);
        throw err;
      });
    hmacKeyCache.set(secret, keyPromise);
  }
  return keyPromise;
}

async function buildRelayV1Response(cfg, shortId, ownerHash, region) {
  if (!canDispatchRelay(cfg)) {
    return null;
  }
  const ordered = getOrderedRelayNodes(cfg, cfg.relayPool, region);
  const iat = Math.floor(Date.now() / 1000);
  const ohPrefix = ownerHash.slice(0, 32);

  const signTasks = [];
  let primaryBaseDomain = "";
  for (const node of ordered) {
    const secret = node.signingSecret || cfg.relaySigningSecret;
    if (!secret) continue;
    if (!primaryBaseDomain) {
      primaryBaseDomain = node.baseDomain;
    }
    const subdomain = `${node.subdomainPrefix}${shortId}.${node.baseDomain}`;
    signTasks.push(
      signRelayV1Token(secret, {
        v: 1,
        sid: shortId,
        oh: ohPrefix,
        dom: subdomain,
        reg: node.region || region,
        iat,
      }).then((token) => ({
        id: node.id,
        region: node.region,
        priority: node.priority,
        endpoint: node.endpoint,
        health_url: node.healthUrl,
        subdomain,
        url: `https://${subdomain}`,
        token,
      }))
    );
  }
  if (signTasks.length === 0) {
    return null;
  }

  const relayNodes = await Promise.all(signTasks);
  const primary = relayNodes[0];
  return {
    success: true,
    reused: false,
    mode: "relay_v1",
    region,
    relay_endpoint: primary.endpoint,
    zone_domain: primaryBaseDomain || ordered[0].baseDomain,
    tunnel_id: `relay-${shortId}`,
    tunnel_name: `mgy-${shortId}`,
    subdomain: primary.subdomain,
    url: primary.url,
    token: primary.token,
    relay_nodes: relayNodes,
  };
}

export async function signRelayV1Token(secret, payload) {
  const payloadB64 = base64UrlEncode(TEXT_ENCODER.encode(JSON.stringify(payload)));
  const key = await getCachedHmacKey(secret);
  const sigBuf = await crypto.subtle.sign("HMAC", key, TEXT_ENCODER.encode(payloadB64));
  const sigB64 = base64UrlEncode(new Uint8Array(sigBuf));
  return `mgyr1.${payloadB64}.${sigB64}`;
}

function base64UrlEncode(bytes) {
  const u8 = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
  let binary = "";
  for (let i = 0; i < u8.length; i += 0x8000) {
    binary += String.fromCharCode.apply(null, u8.subarray(i, i + 0x8000));
  }
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/g, "");
}

async function provisionDnsAcrossZones(env, cfg, candidateZones, tunnelId, shortId) {
  let lastResult = { ok: false, quotaExceeded: false, errors: [{ message: "No DNS zones configured" }] };
  let gcAttempted = false;

  for (const zone of candidateZones) {
    if (!zone) continue;
    const subdomain = `${shortId}.${zone.baseDomain}`;
    let dnsRes = await syncTunnelDns(zone.zoneId, tunnelId, subdomain, cfg.headers);
    if (dnsRes.ok) {
      return { ok: true, zone };
    }
    if (dnsRes.quotaExceeded && !gcAttempted) {
      gcAttempted = true;
      await cleanupStaleTunnels(env);
      dnsRes = await syncTunnelDns(zone.zoneId, tunnelId, subdomain, cfg.headers);
      if (dnsRes.ok) {
        return { ok: true, zone };
      }
    }
    lastResult = dnsRes;
    if (!dnsRes.quotaExceeded) {
      // Non-quota transient API failure: stop rather than scattering records across zones
      break;
    }
  }
  return lastResult;
}

async function bindTunnelMetadata(accountId, tunnelId, existingMeta, patch, headers) {
  try {
    const res = await fetch(
      `https://api.cloudflare.com/client/v4/accounts/${accountId}/cfd_tunnel/${tunnelId}`,
      {
        method: "PATCH",
        headers,
        body: JSON.stringify({
          metadata: {
            ...(existingMeta || {}),
            ...patch,
          },
        }),
      }
    );
    let data = null;
    try {
      data = await res.json();
    } catch (_) {}
    if (!res.ok || !data || data.success !== true) {
      console.error("Failed to patch tunnel metadata:", tunnelId, res.status, data?.errors || null);
      return false;
    }
    return true;
  } catch (e) {
    console.error("Failed to patch tunnel metadata:", tunnelId, e);
    return false;
  }
}

async function setTunnelConfigurations(accountId, tunnelId, subdomain, targetPort, headers) {
  const res = await fetch(
    `https://api.cloudflare.com/client/v4/accounts/${accountId}/cfd_tunnel/${tunnelId}/configurations`,
    {
      method: "PUT",
      headers,
      body: JSON.stringify({
        config: {
          ingress: [
            {
              hostname: subdomain,
              service: `http://localhost:${targetPort}`,
            },
            {
              service: `http://localhost:${targetPort}`,
            },
          ],
        },
      }),
    }
  );
  try {
    return await res.json();
  } catch {
    return { success: false, errors: [{ message: `Tunnel config HTTP ${res.status}` }] };
  }
}

async function syncTunnelDns(zoneId, tunnelId, subdomain, headers) {
  const dnsTarget = `${tunnelId}.cfargotunnel.com`;

  try {
    const dnsSearchRes = await fetch(
      `https://api.cloudflare.com/client/v4/zones/${zoneId}/dns_records?name=${encodeURIComponent(subdomain)}`,
      { headers }
    );
    let dnsSearchData = null;
    try {
      dnsSearchData = await dnsSearchRes.json();
    } catch (_) {}
    if (!dnsSearchRes.ok || !dnsSearchData || dnsSearchData.success !== true || !Array.isArray(dnsSearchData.result)) {
      return parseDnsMutationResult({
        success: false,
        errors: (dnsSearchData && Array.isArray(dnsSearchData.errors) && dnsSearchData.errors.length > 0)
          ? dnsSearchData.errors
          : [{ message: `DNS lookup HTTP ${dnsSearchRes.status}` }],
      });
    }

    if (dnsSearchData.result.length > 0) {
      const existing = dnsSearchData.result[0];
      if (existing.type === "CNAME" && existing.content === dnsTarget && existing.proxied) {
        return { ok: true };
      }
      const updateRes = await fetch(
        `https://api.cloudflare.com/client/v4/zones/${zoneId}/dns_records/${existing.id}`,
        {
          method: "PUT",
          headers,
          body: JSON.stringify({
            type: "CNAME",
            name: subdomain,
            content: dnsTarget,
            proxied: true,
            ttl: 1,
          }),
        }
      );
      let updateData = null;
      try {
        updateData = await updateRes.json();
      } catch (_) {}
      if (!updateRes.ok && (!updateData || updateData.success !== false)) {
        return parseDnsMutationResult({ success: false, errors: [{ message: `DNS update HTTP ${updateRes.status}` }] });
      }
      return parseDnsMutationResult(updateData);
    }

    const createRes = await fetch(
      `https://api.cloudflare.com/client/v4/zones/${zoneId}/dns_records`,
      {
        method: "POST",
        headers,
        body: JSON.stringify({
          type: "CNAME",
          name: subdomain,
          content: dnsTarget,
          proxied: true,
          ttl: 1,
        }),
      }
    );
    let createData = null;
    try {
      createData = await createRes.json();
    } catch (_) {}
    if (!createRes.ok && (!createData || createData.success !== false)) {
      return parseDnsMutationResult({ success: false, errors: [{ message: `DNS create HTTP ${createRes.status}` }] });
    }
    return parseDnsMutationResult(createData);
  } catch (e) {
    return { ok: false, quotaExceeded: false, errors: [{ message: e.message }] };
  }
}

function parseDnsMutationResult(data) {
  if (data && data.success) {
    return { ok: true };
  }
  const errors = (data && Array.isArray(data.errors)) ? data.errors : [];
  const quotaExceeded = errors.some((err) => {
    const msg = String(err?.message || "").toLowerCase();
    return err?.code === 81045 || msg.includes("quota") || msg.includes("limit");
  });
  return { ok: false, quotaExceeded, errors };
}

export function isTunnelStale(t, nowMs, staleMs, neverUsedMs) {
  if (!t || typeof t !== "object") return false;
  const hasLiveConns = Array.isArray(t.connections) && t.connections.length > 0;
  if (t.status === "healthy" || t.status === "degraded" || hasLiveConns) {
    return false;
  }

  const status = String(t.status || "").toLowerCase();
  const createdMs = t.created_at ? Date.parse(t.created_at) : NaN;
  const inactiveMs = t.conns_inactive_at ? Date.parse(t.conns_inactive_at) : NaN;
  const activeMs = t.conns_active_at ? Date.parse(t.conns_active_at) : NaN;

  // Cloudflare sets status="inactive" when a tunnel has never connected (conns_inactive_at === created_at).
  if (status === "inactive") {
    return Number.isFinite(createdMs) && (nowMs - createdMs > neverUsedMs);
  }

  // Cloudflare clears conns_active_at=null on "down" tunnels and records disconnect time in conns_inactive_at.
  const lastOfflineMs = Number.isFinite(inactiveMs)
    ? inactiveMs
    : (Number.isFinite(activeMs) ? activeMs : createdMs);
  return Number.isFinite(lastOfflineMs) && (nowMs - lastOfflineMs > staleMs);
}

/**
 * Reclaims stale `mgy-<8hex>` tunnels and orphaned `<8hex>.<zone.baseDomain>` CNAME records across all configured zones.
 * Strictly ignores `hal9000` and all non-`mgy-<8hex>` custom subdomains.
 */
async function cleanupStaleTunnels(env) {
  const cfg = readWorkerConfig(env);
  if (!cfg || !cfg.hasCFConfig) {
    return { ok: false, reason: cfg ? "relay_only" : "misconfigured" };
  }

  const now = Date.now();
  const activeTunnelIds = new Set();
  const deletedTunnels = [];
  const deletedDns = [];

  // 1. Paginate all non-deleted Cloudflare Tunnels in the account
  let page = 1;
  let tunnelListComplete = false;
  const allTunnels = [];
  while (page <= 10) {
    const res = await fetch(
      `https://api.cloudflare.com/client/v4/accounts/${cfg.accountId}/cfd_tunnel?is_deleted=false&per_page=100&page=${page}`,
      { headers: cfg.headers }
    );
    let data = null;
    try {
      data = await res.json();
    } catch (_) {}
    if (!res.ok || !data || data.success !== true || !Array.isArray(data.result)) {
      break;
    }
    allTunnels.push(...data.result);
    if (data.result.length < 100) {
      tunnelListComplete = true;
      break;
    }
    page++;
  }

  // 2. Identify stale mgy-<8hex> tunnels
  for (const t of allTunnels) {
    const match = MGY_TUNNEL_NAME_RE.exec(String(t.name || ""));
    if (!match) {
      // Never touch non-mgy tunnels (e.g. hal9000)
      activeTunnelIds.add(t.id);
      continue;
    }

    const shortId = match[1];
    if (!isTunnelStale(t, now, cfg.staleMs, cfg.neverUsedMs)) {
      activeTunnelIds.add(t.id);
      continue;
    }

    // Delete matching CNAME record + Tunnel (bounded per invocation to stay well within Worker subrequest limits)
    if (deletedTunnels.length >= 10) {
      activeTunnelIds.add(t.id);
      continue;
    }

    const zone = resolveZoneFromMetadata(cfg.zones, t.metadata);
    const subdomain = `${shortId}.${zone.baseDomain}`;
    await deleteDnsByNameAndTunnel(zone.zoneId, subdomain, t.id, cfg.headers, deletedDns);
    const removed = await deleteTunnelSafe(cfg.accountId, t.id, cfg.headers);
    if (removed) {
      ownerBindCache.delete(t.id);
      deletedTunnels.push(t.name);
    } else {
      activeTunnelIds.add(t.id);
    }
  }

  // 3. Sweep orphaned <8hex>.<baseDomain> CNAME records pointing to deleted tunnels across configured zones
  let remainingPageBudget = 4;
  for (const zone of cfg.zones) {
    if (!tunnelListComplete || remainingPageBudget <= 0 || deletedDns.length >= 15) {
      break;
    }
    const escapedBase = zone.baseDomain.replace(/\./g, "\\.");
    const mgySubdomainRe = new RegExp(`^[0-9a-f]{8}\\.${escapedBase}$`);

    let dnsPage = 1;
    while (remainingPageBudget > 0 && dnsPage <= 4 && deletedDns.length < 15) {
      remainingPageBudget--;
      const res = await fetch(
        `https://api.cloudflare.com/client/v4/zones/${zone.zoneId}/dns_records?type=CNAME&per_page=100&page=${dnsPage}`,
        { headers: cfg.headers }
      );
      let data = null;
      try {
        data = await res.json();
      } catch (_) {}
      if (!res.ok || !data || !data.success || !Array.isArray(data.result) || data.result.length === 0) {
        break;
      }
      for (const rec of data.result) {
        if (deletedDns.length >= 20) break;
        const recName = String(rec.name || "").toLowerCase();
        const recContent = String(rec.content || "").toLowerCase();
        if (!mgySubdomainRe.test(recName) || !recContent.endsWith(".cfargotunnel.com")) {
          continue;
        }
        const refTunnelId = recContent.slice(0, -".cfargotunnel.com".length);
        if (refTunnelId && allTunnels.length > 0 && !activeTunnelIds.has(refTunnelId)) {
          const delRes = await fetch(
            `https://api.cloudflare.com/client/v4/zones/${zone.zoneId}/dns_records/${rec.id}`,
            { method: "DELETE", headers: cfg.headers }
          );
          if (delRes.ok) {
            deletedDns.push(recName);
          }
        }
      }
      if (data.result.length < 100) {
        break;
      }
      dnsPage++;
    }
  }

  return {
    ok: true,
    deleted_tunnels: deletedTunnels,
    deleted_dns: deletedDns,
  };
}

async function deleteDnsByNameAndTunnel(zoneId, subdomain, tunnelId, headers, deletedDns) {
  try {
    const res = await fetch(
      `https://api.cloudflare.com/client/v4/zones/${zoneId}/dns_records?type=CNAME&name=${encodeURIComponent(subdomain)}`,
      { headers }
    );
    let data = null;
    try {
      data = await res.json();
    } catch (_) {}
    if (!res.ok || !data || !data.success || !Array.isArray(data.result)) return;
    const expectedTarget = `${tunnelId}.cfargotunnel.com`.toLowerCase();
    for (const rec of data.result) {
      if (String(rec.content || "").toLowerCase() === expectedTarget) {
        const delRes = await fetch(
          `https://api.cloudflare.com/client/v4/zones/${zoneId}/dns_records/${rec.id}`,
          { method: "DELETE", headers }
        );
        if (delRes.ok) {
          deletedDns.push(subdomain);
        }
      }
    }
  } catch (e) {
    console.error("Failed to delete tunnel DNS record:", subdomain, e);
  }
}

async function deleteTunnelSafe(accountId, tunnelId, headers) {
  try {
    await fetch(
      `https://api.cloudflare.com/client/v4/accounts/${accountId}/cfd_tunnel/${tunnelId}/connections`,
      { method: "DELETE", headers }
    );
    const delRes = await fetch(
      `https://api.cloudflare.com/client/v4/accounts/${accountId}/cfd_tunnel/${tunnelId}`,
      { method: "DELETE", headers }
    );
    let delData = null;
    try {
      delData = await delRes.json();
    } catch (_) {}
    return Boolean(delRes.ok && delData && delData.success);
  } catch (e) {
    console.error("Failed to delete tunnel:", tunnelId, e);
    return false;
  }
}

async function fetchTunnelToken(accountId, tunnelId, headers) {
  const tokenRes = await fetch(
    `https://api.cloudflare.com/client/v4/accounts/${accountId}/cfd_tunnel/${tunnelId}/token`,
    { headers }
  );
  let tokenData = null;
  try {
    tokenData = await tokenRes.json();
  } catch (_) {}
  if (tokenRes.ok && tokenData && tokenData.success === true && tokenData.result) {
    return tokenData.result;
  }
  return null;
}

async function sha256Hex(input) {
  const hashBuffer = await crypto.subtle.digest("SHA-256", TEXT_ENCODER.encode(input));
  const bytes = new Uint8Array(hashBuffer);
  let out = "";
  for (let i = 0; i < bytes.length; i++) {
    out += HEX_LUT[bytes[i]];
  }
  return out;
}

async function generateStableShortId(input) {
  const hex = await sha256Hex(input.toLowerCase().trim());
  return hex.substring(0, 8);
}

async function computeOwnerHash(machineId) {
  return sha256Hex("mgy-owner:" + machineId.toLowerCase().trim());
}

async function constantTimeStringEqual(a, b) {
  if (!a || !b) {
    return false;
  }
  const ua = TEXT_ENCODER.encode(String(a));
  const ub = TEXT_ENCODER.encode(String(b));
  const len = Math.max(ua.length, ub.length);
  let diff = ua.length ^ ub.length;
  for (let i = 0; i < len; i++) {
    diff |= (ua[i] || 0) ^ (ub[i] || 0);
  }
  return diff === 0;
}

function jsonResponse(data, status = 200) {
  return new Response(JSON.stringify(data), {
    status,
    headers: {
      "Content-Type": "application/json; charset=utf-8",
      "Cache-Control": "no-store",
    },
  });
}

const DUAL_DOMAIN_NODE_LABELS = new Set(["tw1", "hk1", "jp1", "sg1", "la2", "la1", "use1"]);

export function buildPortalCandidateOrigins(orderedPool, sid) {
  const origins = [];
  const seen = new Set();
  const add = (origin) => {
    const clean = String(origin || "").trim().toLowerCase().replace(/\/+$/, "");
    if (!clean || seen.has(clean)) return;
    seen.add(clean);
    origins.push(clean);
  };
  for (const n of orderedPool || []) {
    if (!n || !n.baseDomain) continue;
    const prefix = n.subdomainPrefix || "";
    add(`https://${prefix}${sid}.${n.baseDomain}`);
  }
  // Dual-domain legacy fallback during rolling migration so gateways still on .jiuge.space are also discovered
  for (const n of orderedPool || []) {
    if (!n || !n.baseDomain) continue;
    const m = /^([a-z0-9-]+)\.multigravity\.app$/i.exec(n.baseDomain);
    if (m && DUAL_DOMAIN_NODE_LABELS.has(m[1].toLowerCase())) {
      const prefix = n.subdomainPrefix || "";
      add(`https://${prefix}${sid}.${m[1].toLowerCase()}.jiuge.space`);
    }
  }
  return origins;
}

function handleDedicatedPortal(request, env, url, sid) {
  if (request.method === "OPTIONS") {
    return new Response(null, { status: 204 });
  }
  if (url.pathname === "/healthz") {
    return jsonResponse({
      status: "portal",
      service: "Multigravity Dedicated Portal",
      version: WORKER_VERSION,
      sid,
    });
  }
  if (url.pathname === "/favicon.ico") {
    return new Response(null, {
      status: 204,
      headers: { "Cache-Control": "public, max-age=86400" },
    });
  }
  if (request.method !== "GET" && request.method !== "HEAD") {
    return jsonResponse({ error: "Method Not Allowed" }, 405);
  }
  const allowedPaths = new Set(["/", "/index.html", "/desktop", "/pwa"]);
  if (!allowedPaths.has(url.pathname)) {
    return jsonResponse({ error: "Not Found" }, 404);
  }

  const cfg = readWorkerConfig(env);
  const pool = cfg ? cfg.relayPool : parseRelayPool(env);
  const region = detectClientRegion(request);
  const ordered = getOrderedRelayNodes(cfg, pool, region);
  const candidates = buildPortalCandidateOrigins(ordered, sid);

  const nonceBytes = new Uint8Array(16);
  crypto.getRandomValues(nonceBytes);
  const cspNonce = btoa(String.fromCharCode.apply(null, nonceBytes)).replace(/=+$/g, "");

  const html = renderDedicatedPortalHTML(sid, candidates, cspNonce);
  return new Response(request.method === "HEAD" ? null : html, {
    status: 200,
    headers: {
      "Content-Type": "text/html; charset=utf-8",
      "Cache-Control": "no-store",
      "X-Content-Type-Options": "nosniff",
      "X-Frame-Options": "DENY",
      "Referrer-Policy": "no-referrer",
      "Content-Security-Policy": `default-src 'none'; script-src 'nonce-${cspNonce}'; style-src 'unsafe-inline'; connect-src 'self' https:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'`,
    },
  });
}

export function renderDedicatedPortalHTML(sid, candidates, nonce = "") {
  const safeSid = String(sid || "").replace(/[^0-9a-f]/gi, "").toLowerCase();
  const safeNonce = String(nonce || "").replace(/[^A-Za-z0-9+/=_-]/g, "");
  const scriptOpenTag = safeNonce ? `<script nonce="${safeNonce}">` : "<script>";
  const candidatesJSON = JSON.stringify(Array.isArray(candidates) ? candidates : []);
  return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<title>Multigravity · ${safeSid}</title>
<style>
  :root { color-scheme: light dark; --bg:#f5f6f8; --card:#ffffff; --fg:#18181b; --sub:#64748b; --line:#e2e8f0; --accent:#4f46e5; --accent-hover:#4338ca; --err:#dc2626; --ok:#16a34a; }
  @media (prefers-color-scheme: dark) { :root { --bg:#0f1115; --card:#171a21; --fg:#f1f5f9; --sub:#94a3b8; --line:#272c38; --accent:#6366f1; --accent-hover:#818cf8; --err:#f87171; --ok:#22c55e; } }
  * { box-sizing: border-box; }
  body { margin:0; min-height:100vh; display:flex; align-items:center; justify-content:center; padding:20px; background:var(--bg); color:var(--fg);
         font-family:-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","PingFang TC","Hiragino Sans","Microsoft YaHei",sans-serif; }
  .card { width:min(440px,100%); background:var(--card); border:1px solid var(--line); border-radius:16px; padding:28px; box-shadow:0 8px 30px rgba(0,0,0,0.06); }
  .top { display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:8px; margin-bottom:18px; }
  .brand { display:flex; align-items:center; gap:8px; font-weight:650; font-size:15px; letter-spacing:-0.01em; flex-shrink:0; }
  .dot { width:9px; height:9px; border-radius:50%; background:var(--accent); display:inline-block; }
  .dot.ok { background:var(--ok); }
  .dot.err { background:var(--err); }
  .lang { display:flex; flex-wrap:wrap; gap:4px; justify-content:flex-end; }
  .lang button { border:1px solid transparent; background:transparent; color:var(--sub); font-size:12px; padding:3px 7px; border-radius:6px; cursor:pointer; white-space:nowrap; }
  .lang button.active { color:var(--fg); border-color:var(--line); }
  h1 { font-size:20px; margin:0 0 8px; letter-spacing:-0.01em; }
  p { margin:0 0 18px; font-size:13.5px; line-height:1.58; color:var(--sub); }
  .spinner { width:26px; height:26px; border:2.5px solid var(--line); border-top-color:var(--accent); border-radius:50%; animation:spin .8s linear infinite; margin:10px 0 14px; }
  @keyframes spin { to { transform:rotate(360deg); } }
  .hidden { display:none !important; }
  input { width:100%; padding:11px 12px; font-size:15px; border:1px solid var(--line); border-radius:10px; background:transparent; color:var(--fg); font-family:ui-monospace,SFMono-Regular,Menlo,monospace; }
  input:focus { outline:2px solid var(--accent); outline-offset:-1px; }
  button.primary { width:100%; margin-top:14px; padding:11px 14px; font-size:15px; font-weight:600; border:0; border-radius:10px; background:var(--accent); color:#fff; cursor:pointer; transition:background .15s; }
  button.primary:hover { background:var(--accent-hover); }
  button.primary:disabled { opacity:.55; cursor:default; }
  #err { margin-top:12px; font-size:13px; color:var(--err); min-height:1.2em; word-break:break-word; }
  .meta { margin-top:16px; font-size:12px; color:var(--sub); display:flex; justify-content:space-between; gap:8px; flex-wrap:wrap; }
  code { font-family:ui-monospace,SFMono-Regular,Menlo,monospace; font-size:12px; }
</style>
</head>
<body>
<div class="card">
  <div class="top">
    <div class="brand"><span class="dot" id="dot"></span><span>Multigravity</span></div>
    <div class="lang" id="langBar">
      <button type="button" data-lang="en">EN</button>
      <button type="button" data-lang="ja">日本語</button>
      <button type="button" data-lang="ko">한국어</button>
      <button type="button" data-lang="vi">VI</button>
      <button type="button" data-lang="pt-BR">PT-BR</button>
      <button type="button" data-lang="ru">RU</button>
      <button type="button" data-lang="es">ES</button>
      <button type="button" data-lang="de">DE</button>
      <button type="button" data-lang="fr">FR</button>
      <button type="button" data-lang="id">ID</button>
      <button type="button" data-lang="th">TH</button>
      <button type="button" data-lang="it">IT</button>
      <button type="button" data-lang="pl">PL</button>
      <button type="button" data-lang="ar">AR</button>
      <button type="button" data-lang="uk">UK</button>
      <button type="button" data-lang="he">HE</button>
      <button type="button" data-lang="ms">MS</button>
      <button type="button" data-lang="tr">TR</button>
      <button type="button" data-lang="zh">简中</button>
      <button type="button" data-lang="zh-Hant">繁中</button>
    </div>
  </div>

  <div id="viewLoading">
    <div class="spinner"></div>
    <h1 id="loadTitle"></h1>
    <p id="loadDesc"></p>
  </div>

  <form id="viewPair" class="hidden" autocomplete="off">
    <h1 id="pairTitle"></h1>
    <p id="pairDesc"></p>
    <input id="codeInput" autofocus spellcheck="false">
    <button class="primary" id="pairBtn" type="submit"></button>
    <div id="err" role="alert"></div>
    <p class="meta"><span id="pairHint"></span></p>
  </form>

  <div id="viewOffline" class="hidden">
    <h1 id="offTitle"></h1>
    <p id="offDesc"></p>
    <button class="primary" id="retryBtn" type="button"></button>
  </div>

  <div class="meta">
    <span>E2EE · <code>${safeSid}.multigravity.app</code></span>
    <span id="nodeBadge"></span>
  </div>
</div>
${scriptOpenTag}
(function () {
  "use strict";
  const SID = ${JSON.stringify(safeSid)};
  const CANDIDATES = ${candidatesJSON};
  const LS_DEVICE_ID = "agy_e2ee_device_id";
  const LS_KEY_B64 = "agy_e2ee_key_b64";
  const LS_BEARER = "agy_e2ee_bearer";
  const LS_PINNED_PUB = "agy_e2ee_pinned_pub";
  const LS_DEV_KEY = "agy_device_key";
  const PAIR_SALT = new TextEncoder().encode("mgy-e2ee-pair-v1");
  const enc = new TextEncoder();
  const dec = new TextDecoder();

  const COPY = {
    en: {
      loadTitle: "Connecting to your gateway...",
      loadDesc: "Locating the active zero-knowledge E2EE relay node for this domain.",
      pairTitle: "Pair This Browser",
      pairDesc: "End-to-end encrypted relay is online. Enter the pairing code or link (agy://pair?...) from your computer to open the workbench.",
      placeholder: "Pairing code / agy://pair link",
      pairBtn: "Pair & Open Workbench",
      pairHint: "Run mgy pair on your computer or generate a code in the paired mobile app.",
      errEmpty: "Please enter a valid pairing code or link.",
      errFail: "Pairing failed. Check whether the code has expired.",
      errPkMismatch: "Gateway E2EE public key does not match the pairing link (&pk= verification failed).",
      offTitle: "Gateway Offline",
      offDesc: "No active E2EE relay tunnel was found for this gateway. Make sure mgy is running on your computer and try again.",
      retryBtn: "Retry Connection",
    },
    zh: {
      loadTitle: "正在连接您的专属网关…",
      loadDesc: "正在自动探测并锁定当前在线的端到端加密（E2EE）中继节点。",
      pairTitle: "配对此浏览器",
      pairDesc: "端到端加密通道已就绪。请输入电脑终端显示的配对码或配对链接（agy://pair?...）以进入网页工作台。",
      placeholder: "配对码 / agy://pair 配对链接",
      pairBtn: "端到端加密配对并进入",
      pairHint: "可在运行 mgy 的电脑终端执行 mgy pair，或在已配对的手机 App 中生成配对码。",
      errEmpty: "请输入有效的配对码或配对链接",
      errFail: "配对失败，请检查配对码是否过期",
      errPkMismatch: "网关 E2EE 公钥与配对链接不匹配（&pk= 指纹校验失败），已中止配对。",
      offTitle: "网关暂未在线",
      offDesc: "未探测到该专属域名的活跃中继连接。请确认电脑上的 mgy 网关正在运行且网络畅通后重试。",
      retryBtn: "重新连接",
    },
    "zh-Hant": {
      loadTitle: "正在連線至您的專屬閘道…",
      loadDesc: "正在自動探測並鎖定目前線上的端到端加密（E2EE）中繼節點。",
      pairTitle: "配對此瀏覽器",
      pairDesc: "端到端加密通道已就緒。請輸入電腦終端機顯示的配對碼或配對連結（agy://pair?...）以進入網頁工作台。",
      placeholder: "配對碼 / agy://pair 配對連結",
      pairBtn: "端到端加密配對並進入",
      pairHint: "可在執行 mgy 的電腦終端機執行 mgy pair，或在已配對的手機 App 中產生配對碼。",
      errEmpty: "請輸入有效的配對碼或配對連結",
      errFail: "配對失敗，請檢查配對碼是否過期",
      errPkMismatch: "閘道 E2EE 公鑰與配對連結不符（&pk= 驗證失敗），已中止配對。",
      offTitle: "閘道暫未上線",
      offDesc: "未探測到此專屬網域的活躍中繼連線。請確認電腦上的 mgy 閘道正在執行後重試。",
      retryBtn: "重新連線",
    },
    ja: {
      loadTitle: "ゲートウェイに接続しています…",
      loadDesc: "この専用ドメインのオンライン E2EE リレーノードを自動検出しています。",
      pairTitle: "このブラウザをペアリング",
      pairDesc: "エンドツーエンド暗号化リレーに接続しました。PC のペアリングコードまたはリンク（agy://pair?...）を入力してください。",
      placeholder: "ペアリングコード / agy://pair リンク",
      pairBtn: "E2EE ペアリングして開始",
      pairHint: "PC で mgy pair を実行するか、ペアリング済みモバイルアプリからコードを発行してください。",
      errEmpty: "有効なペアリングコードまたはリンクを入力してください。",
      errFail: "ペアリングに失敗しました。コードの有効期限を確認してください。",
      errPkMismatch: "ゲートウェイの E2EE 公開鍵がペアリングリンクと一致しません（&pk= 検証失敗）。",
      offTitle: "ゲートウェイがオフラインです",
      offDesc: "アクティブな E2EE リレー接続が見つかりませんでした。PC で mgy が起動しているか確認して再試行してください。",
      retryBtn: "再接続",
    },
    tr: {
      loadTitle: "Gateway'inize bağlanılıyor...",
      loadDesc: "Bu alan adı için aktif sıfır bilgili E2EE aktarım düğümü bulunuyor.",
      pairTitle: "Bu Tarayıcıyı Eşleştir",
      pairDesc: "Uçtan uca şifreli aktarım çevrimiçi. Workbench'i açmak için bilgisayarınızdaki eşleştirme kodunu veya bağlantısını (agy://pair?...) girin.",
      placeholder: "Eşleştirme kodu / agy://pair bağlantısı",
      pairBtn: "Eşleştir ve Workbench'i Aç",
      pairHint: "Bilgisayarınızda mgy pair çalıştırın veya eşleştirilmiş mobil uygulamadan kod oluşturun.",
      errEmpty: "Lütfen geçerli bir eşleştirme kodu veya bağlantısı girin.",
      errFail: "Eşleştirme başarısız. Kodun süresinin dolup dolmadığını kontrol edin.",
      errPkMismatch: "Gateway E2EE açık anahtarı eşleştirme bağlantısıyla eşleşmiyor (&pk= doğrulaması başarısız).",
      offTitle: "Gateway Çevrimdışı",
      offDesc: "Bu gateway için aktif bir E2EE aktarım tüneli bulunamadı. Bilgisayarınızda mgy'nin çalıştığından emin olup tekrar deneyin.",
      retryBtn: "Bağlantıyı Yeniden Dene",
    },
    vi: {
      loadTitle: "Đang kết nối tới Gateway của bạn...",
      loadDesc: "Đang tìm máy chủ Relay E2EE không lưu khóa đang hoạt động cho tên miền này.",
      pairTitle: "Ghép nối trình duyệt này",
      pairDesc: "Kênh Relay mã hóa đầu cuối đã trực tuyến. Nhập mã ghép nối hoặc liên kết (agy://pair?...) từ máy tính để mở Workbench.",
      placeholder: "Mã ghép nối / liên kết agy://pair",
      pairBtn: "Ghép nối & Mở Workbench",
      pairHint: "Chạy mgy pair trên máy tính hoặc tạo mã trong ứng dụng di động đã ghép nối.",
      errEmpty: "Vui lòng nhập mã ghép nối hoặc liên kết hợp lệ.",
      errFail: "Ghép nối thất bại. Hãy kiểm tra xem mã đã hết hạn chưa.",
      errPkMismatch: "Khóa công khai E2EE của Gateway không khớp với liên kết ghép nối (xác minh &pk= thất bại).",
      offTitle: "Gateway đang ngoại tuyến",
      offDesc: "Không tìm thấy kênh Relay E2EE nào đang hoạt động cho Gateway này. Hãy kiểm tra mgy trên máy tính rồi thử lại.",
      retryBtn: "Thử kết nối lại",
    },
    ko: {
      loadTitle: "게이트웨이에 연결하는 중...",
      loadDesc: "이 도메인의 활성 영지식 E2EE 릴레이 노드를 찾는 중이에요.",
      pairTitle: "이 브라우저 페어링",
      pairDesc: "종단간 암호화 릴레이가 온라인 상태예요. 워크벤치를 열려면 컴퓨터의 페어링 코드 또는 링크(agy://pair?...)를 입력해 주세요.",
      placeholder: "페어링 코드 / agy://pair 링크",
      pairBtn: "페어링 후 워크벤치 열기",
      pairHint: "컴퓨터에서 mgy pair를 실행하거나 페어링된 모바일 앱에서 코드를 생성해 주세요.",
      errEmpty: "유효한 페어링 코드 또는 링크를 입력해 주세요.",
      errFail: "페어링에 실패했어요. 코드가 만료되었는지 확인해 주세요.",
      errPkMismatch: "게이트웨이 E2EE 공개 키가 페어링 링크와 일치하지 않습니다(&pk= 검증 실패).",
      offTitle: "게이트웨이 오프라인",
      offDesc: "이 게이트웨이의 활성 E2EE 릴레이 터널을 찾지 못했어요. 컴퓨터에서 mgy가 실행 중인지 확인한 뒤 다시 시도해 주세요.",
      retryBtn: "다시 연결",
    },
    "pt-BR": {
      loadTitle: "Conectando ao seu gateway...",
      loadDesc: "Localizando o nó de relay E2EE de conhecimento zero ativo para este domínio.",
      pairTitle: "Parear este navegador",
      pairDesc: "O relay com criptografia de ponta a ponta está online. Digite o código ou link de pareamento (agy://pair?...) do computador para abrir o Workbench.",
      placeholder: "Código / link agy://pair",
      pairBtn: "Parear e abrir Workbench",
      pairHint: "Execute mgy pair no computador ou gere um código no app móvel já pareado.",
      errEmpty: "Digite um código ou link de pareamento válido.",
      errFail: "Falha no pareamento. Verifique se o código expirou.",
      errPkMismatch: "A chave pública E2EE do gateway não corresponde ao link de pareamento (falha na verificação &pk=).",
      offTitle: "Gateway offline",
      offDesc: "Nenhum túnel de relay E2EE ativo foi encontrado para este gateway. Confirme se o mgy está rodando no computador e tente novamente.",
      retryBtn: "Tentar conectar novamente",
    },
    ru: {
      loadTitle: "Подключение к шлюзу...",
      loadDesc: "Поиск активного узла Relay с E2EE с нулевым разглашением для этого домена.",
      pairTitle: "Сопряжение браузера",
      pairDesc: "Канал Relay со сквозным шифрованием в сети. Введите код или ссылку сопряжения (agy://pair?...) с компьютера, чтобы открыть рабочую среду.",
      placeholder: "Код / ссылка agy://pair",
      pairBtn: "Сопрячь и открыть",
      pairHint: "Выполните mgy pair на компьютере или создайте код в сопряжённом мобильном приложении.",
      errEmpty: "Введите корректный код или ссылку сопряжения.",
      errFail: "Ошибка сопряжения. Проверьте, не истёк ли срок действия кода.",
      errPkMismatch: "Открытый ключ E2EE шлюза не совпадает со ссылкой сопряжения (ошибка проверки &pk=).",
      offTitle: "Шлюз не в сети",
      offDesc: "Для этого шлюза не найден активный E2EE-туннель Relay. Убедитесь, что mgy запущен на компьютере, и повторите попытку.",
      retryBtn: "Повторить подключение",
    },
    es: {
      loadTitle: "Conectando a tu Gateway...",
      loadDesc: "Buscando el nodo Relay E2EE de conocimiento cero activo para este dominio.",
      pairTitle: "Vincular este navegador",
      pairDesc: "El Relay con cifrado de extremo a extremo está en línea. Ingresa el código o enlace de vinculación (agy://pair?...) desde tu computadora para abrir el espacio de trabajo.",
      placeholder: "Código / enlace agy://pair",
      pairBtn: "Vincular y abrir",
      pairHint: "Ejecuta mgy pair en tu computadora o genera un código desde la app móvil vinculada.",
      errEmpty: "Ingresa un código o enlace de vinculación válido.",
      errFail: "Error al vincular. Comprueba si el código venció.",
      errPkMismatch: "La clave pública E2EE del Gateway no coincide con el enlace de vinculación (falló la verificación &pk=).",
      offTitle: "Gateway desconectado",
      offDesc: "No se encontró ningún túnel Relay E2EE activo para este Gateway. Asegúrate de que mgy esté ejecutándose en tu computadora e intenta de nuevo.",
      retryBtn: "Reintentar conexión",
    },
    de: {
      loadTitle: "Verbinde mit deinem Gateway...",
      loadDesc: "Suche den aktiven Zero-Knowledge-E2EE-Relay-Knoten für diese Domain.",
      pairTitle: "Diesen Browser koppeln",
      pairDesc: "Das Ende-zu-Ende-verschlüsselte Relay ist online. Gib den Kopplungscode oder Link (agy://pair?...) von deinem Computer ein, um loszulegen.",
      placeholder: "Kopplungscode / agy://pair-Link",
      pairBtn: "Koppeln & öffnen",
      pairHint: "Führe mgy pair auf deinem Computer aus oder erstelle einen Code in der gekoppelten Mobile-App.",
      errEmpty: "Bitte gib einen gültigen Kopplungscode oder Link ein.",
      errFail: "Kopplung fehlgeschlagen. Prüfe, ob der Code abgelaufen ist.",
      errPkMismatch: "Der öffentliche E2EE-Schlüssel des Gateways stimmt nicht mit dem Kopplungslink überein (&pk=-Prüfung fehlgeschlagen).",
      offTitle: "Gateway offline",
      offDesc: "Kein aktiver E2EE-Relay-Tunnel für dieses Gateway gefunden. Stelle sicher, dass mgy auf deinem Computer läuft, und versuche es erneut.",
      retryBtn: "Verbindung wiederholen",
    },
    fr: {
      loadTitle: "Connexion à votre passerelle...",
      loadDesc: "Recherche du nœud Relay E2EE à connaissance nulle actif pour ce domaine.",
      pairTitle: "Associer ce navigateur",
      pairDesc: "Le Relay chiffré de bout en bout est en ligne. Saisissez le code ou le lien d'association (agy://pair?...) depuis votre ordinateur pour ouvrir l'espace de travail.",
      placeholder: "Code / lien agy://pair",
      pairBtn: "Associer et ouvrir",
      pairHint: "Exécutez mgy pair sur votre ordinateur ou générez un code depuis l'application mobile associée.",
      errEmpty: "Veuillez saisir un code ou un lien d'association valide.",
      errFail: "Échec de l'association. Vérifiez si le code a expiré.",
      errPkMismatch: "La clé publique E2EE de la passerelle ne correspond pas au lien d'association (échec de vérification &pk=).",
      offTitle: "Passerelle hors ligne",
      offDesc: "Aucun tunnel Relay E2EE actif trouvé pour cette passerelle. Vérifiez que mgy fonctionne sur votre ordinateur puis réessayez.",
      retryBtn: "Réessayer la connexion",
    },
    id: {
      loadTitle: "Menghubungkan ke Gateway Anda...",
      loadDesc: "Mencari node Relay E2EE zero-knowledge yang aktif untuk domain ini.",
      pairTitle: "Pasangkan Browser Ini",
      pairDesc: "Relay terenkripsi ujung-ke-ujung sedang online. Masukkan kode atau tautan pemasangan (agy://pair?...) dari komputer Anda untuk membuka workbench.",
      placeholder: "Kode / tautan agy://pair",
      pairBtn: "Pasangkan & Buka Workbench",
      pairHint: "Jalankan mgy pair di komputer Anda atau buat kode dari aplikasi seluler yang sudah dipasangkan.",
      errEmpty: "Masukkan kode atau tautan pemasangan yang valid.",
      errFail: "Pemasangan gagal. Periksa apakah kode sudah kedaluwarsa.",
      errPkMismatch: "Kunci publik E2EE Gateway tidak cocok dengan tautan pemasangan (verifikasi &pk= gagal).",
      offTitle: "Gateway Offline",
      offDesc: "Tidak ada tunnel Relay E2EE aktif untuk Gateway ini. Pastikan mgy berjalan di komputer Anda lalu coba lagi.",
      retryBtn: "Coba Hubungkan Lagi",
    },
    th: {
      loadTitle: "กำลังเชื่อมต่อกับ Gateway ของคุณ...",
      loadDesc: "กำลังค้นหาโหนด Relay E2EE แบบ Zero-Knowledge ที่ออนไลน์สำหรับโดเมนนี้",
      pairTitle: "จับคู่เบราว์เซอร์นี้",
      pairDesc: "Relay แบบเข้ารหัสต้นทางถึงปลายทางพร้อมใช้งานแล้ว กรอกรหัสหรือลิงก์จับคู่ (agy://pair?...) จากคอมพิวเตอร์ของคุณเพื่อเปิด Workbench",
      placeholder: "รหัส / ลิงก์ agy://pair",
      pairBtn: "จับคู่และเปิด Workbench",
      pairHint: "รัน mgy pair บนคอมพิวเตอร์ของคุณ หรือสร้างรหัสจากแอปมือถือที่จับคู่ไว้แล้ว",
      errEmpty: "กรุณากรอกรหัสหรือลิงก์จับคู่ที่ถูกต้อง",
      errFail: "จับคู่ไม่สำเร็จ โปรดตรวจสอบว่ารหัสหมดอายุแล้วหรือไม่",
      errPkMismatch: "คีย์สาธารณะ E2EE ของ Gateway ไม่ตรงกับลิงก์จับคู่ (การตรวจสอบ &pk= ล้มเหลว)",
      offTitle: "Gateway ออฟไลน์",
      offDesc: "ไม่พบการเชื่อมต่อ Relay E2EE ที่ใช้งานอยู่สำหรับ Gateway นี้ โปรดตรวจสอบว่า mgy กำลังทำงานบนคอมพิวเตอร์แล้วลองใหม่",
      retryBtn: "ลองเชื่อมต่ออีกครั้ง",
    },
    it: {
      loadTitle: "Connessione al tuo Gateway...",
      loadDesc: "Ricerca del nodo Relay E2EE zero-knowledge attivo per questo dominio.",
      pairTitle: "Associa questo browser",
      pairDesc: "Il Relay crittografato end-to-end è online. Inserisci il codice o il link di associazione (agy://pair?...) dal tuo computer per aprire il Workbench.",
      placeholder: "Codice / link agy://pair",
      pairBtn: "Associa e apri Workbench",
      pairHint: "Esegui mgy pair sul computer oppure genera un codice dall'app mobile associata.",
      errEmpty: "Inserisci un codice o un link di associazione valido.",
      errFail: "Associazione non riuscita. Verifica se il codice è scaduto.",
      errPkMismatch: "La chiave pubblica E2EE del Gateway non corrisponde al link di associazione (verifica &pk= non riuscita).",
      offTitle: "Gateway offline",
      offDesc: "Nessun tunnel Relay E2EE attivo trovato per questo Gateway. Assicurati che mgy sia in esecuzione sul computer e riprova.",
      retryBtn: "Riprova connessione",
    },
    pl: {
      loadTitle: "Łączenie z Twoim Gatewayem...",
      loadDesc: "Wyszukiwanie aktywnego węzła Relay E2EE typu zero-knowledge dla tej domeny.",
      pairTitle: "Sparuj tę przeglądarkę",
      pairDesc: "Szyfrowany od końca do końca Relay jest online. Wpisz kod lub link parowania (agy://pair?...) z komputera, aby otworzyć Workbench.",
      placeholder: "Kod / link agy://pair",
      pairBtn: "Sparuj i otwórz Workbench",
      pairHint: "Uruchom mgy pair na komputerze lub wygeneruj kod w sparowanej aplikacji mobilnej.",
      errEmpty: "Wpisz prawidłowy kod lub link parowania.",
      errFail: "Parowanie nie powiodło się. Sprawdź, czy kod nie wygasł.",
      errPkMismatch: "Klucz publiczny E2EE Gatewaya nie pasuje do linku parowania (weryfikacja &pk= nie powiodła się).",
      offTitle: "Gateway offline",
      offDesc: "Nie znaleziono aktywnego tunelu Relay E2EE dla tego Gatewaya. Upewnij się, że mgy działa na komputerze, i spróbuj ponownie.",
      retryBtn: "Ponów połączenie",
    },
    ar: {
      loadTitle: "جارٍ الاتصال ببوابتك...",
      loadDesc: "جارٍ البحث عن عقدة Relay E2EE النشطة لهذا النطاق.",
      pairTitle: "إقران هذا المتصفح",
      pairDesc: "قناة Relay المشفّرة من طرف إلى طرف متصلة الآن. أدخل رمز أو رابط الإقران (agy://pair?...) من حاسوبك لفتح واجهة العمل.",
      placeholder: "رمز / رابط agy://pair",
      pairBtn: "إقران وفتح واجهة العمل",
      pairHint: "شغّل mgy pair على حاسوبك أو أنشئ رمزاً من تطبيق الجوال المقترن.",
      errEmpty: "يرجى إدخال رمز أو رابط إقران صالح.",
      errFail: "فشل الإقران. تحقق مما إذا كانت صلاحية الرمز قد انتهت.",
      errPkMismatch: "المفتاح العام E2EE للبوابة لا يطابق رابط الإقران (فشل التحقق من &pk=).",
      offTitle: "البوابة غير متصلة",
      offDesc: "لم يتم العثور على نفق Relay E2EE نشط لهذه البوابة. تأكد من تشغيل mgy على حاسوبك ثم أعد المحاولة.",
      retryBtn: "إعادة المحاولة",
    },
    uk: {
      loadTitle: "Підключення до вашого шлюзу...",
      loadDesc: "Пошук активного вузла E2EE Relay із нульовим розголошенням для цього домену.",
      pairTitle: "Сполучити цей браузер",
      pairDesc: "Наскрізно зашифрований канал Relay в мережі. Введіть код або посилання сполучення (agy://pair?...) із комп'ютера, щоб відкрити робочий простір.",
      placeholder: "Код / посилання agy://pair",
      pairBtn: "Сполучити й відкрити Workbench",
      pairHint: "Запустіть mgy pair на комп'ютері або згенеруйте код у сполученому мобільному застосунку.",
      errEmpty: "Введіть дійсний код або посилання сполучення.",
      errFail: "Не вдалося виконати сполучення. Перевірте, чи не минув термін дії коду.",
      errPkMismatch: "Відкритий ключ E2EE шлюзу не відповідає посиланню сполучення (перевірка &pk= не пройшла).",
      offTitle: "Шлюз офлайн",
      offDesc: "Для цього шлюзу не знайдено активного тунелю E2EE Relay. Переконайтеся, що mgy запущено на комп'ютері, і спробуйте ще раз.",
      retryBtn: "Повторити підключення",
    },
    he: {
      loadTitle: "מתחבר לשער שלך...",
      loadDesc: "מאתר את צומת ה-E2EE Relay הפעיל באפס ידיעה עבור דומיין זה.",
      pairTitle: "צימוד דפדפן זה",
      pairDesc: "ממסר ה-E2EE המוצפן מקצה לקצה זמין. הזינו את קוד הצימוד או הקישור (agy://pair?...) מהמחשב שלכם כדי לפתוח את סביבת העבודה.",
      placeholder: "קוד צימוד / קישור agy://pair",
      pairBtn: "צמד ופתח את Workbench",
      pairHint: "הפעילו mgy pair במחשב שלכם או צרו קוד מאפליקציית הנייד המוצמדת.",
      errEmpty: "אנא הזינו קוד או קישור צימוד תקין.",
      errFail: "הצימוד נכשל. בדקו האם תוקף הקוד פג.",
      errPkMismatch: "המפתח הציבורי E2EE של השער אינו תואם לקישור הצימוד (אימות &pk= נכשל).",
      offTitle: "השער לא מקוון",
      offDesc: "לא נמצאה מנהרת E2EE Relay פעילה עבור שער זה. ודאו ש-mgy פועל במחשב שלכם ונסו שוב.",
      retryBtn: "נסה להתחבר שוב",
    },
    ms: {
      loadTitle: "Menyambung ke gateway anda...",
      loadDesc: "Mencari nod Relay E2EE pengetahuan sifar yang aktif untuk domain ini.",
      pairTitle: "Padankan Pelayar Ini",
      pairDesc: "Relay disulitkan hujung ke hujung sedang dalam talian. Masukkan kod atau pautan padanan (agy://pair?...) dari komputer anda untuk membuka Workbench.",
      placeholder: "Kod padanan / pautan agy://pair",
      pairBtn: "Padankan & Buka Workbench",
      pairHint: "Jalankan mgy pair di komputer anda atau jana kod dalam apl mudah alih yang telah dipadankan.",
      errEmpty: "Sila masukkan kod atau pautan padanan yang sah.",
      errFail: "Padanan gagal. Semak sama ada kod telah tamat tempoh.",
      errPkMismatch: "Kunci awam E2EE Gateway tidak sepadan dengan pautan padanan (pengesahan &pk= gagal).",
      offTitle: "Gateway Luar Talian",
      offDesc: "Tiada terowong Relay E2EE aktif ditemui untuk gateway ini. Pastikan mgy sedang berjalan di komputer anda dan cuba lagi.",
      retryBtn: "Cuba Sambung Semula",
    },
  };

  function detectLang() {
    try {
      const saved = localStorage.getItem("mgy_portal_lang");
      if (saved) {
        if (COPY[saved]) return saved;
        const sl = String(saved).toLowerCase().replace(/_/g, "-");
        if (sl === "in" || sl.startsWith("in-")) return "id";
        if (sl === "iw" || sl.startsWith("iw-")) return "he";
      }
    } catch (_) {}
    const nav = String(navigator.language || "en").toLowerCase().replace(/_/g, "-");
    if (nav.startsWith("zh-tw") || nav.startsWith("zh-hk") || nav.startsWith("zh-mo") || nav.startsWith("zh-hant")) return "zh-Hant";
    if (nav.startsWith("zh")) return "zh";
    if (nav.startsWith("ja")) return "ja";
    if (nav.startsWith("tr")) return "tr";
    if (nav.startsWith("vi")) return "vi";
    if (nav.startsWith("ko")) return "ko";
    if (nav.startsWith("pt")) return "pt-BR";
    if (nav.startsWith("ru")) return "ru";
    if (nav.startsWith("es")) return "es";
    if (nav.startsWith("de")) return "de";
    if (nav === "fr" || nav.startsWith("fr-")) return "fr";
    if (nav === "id" || nav.startsWith("id-") || nav === "in" || nav.startsWith("in-")) return "id";
    if (nav === "th" || nav.startsWith("th-")) return "th";
    if (nav === "it" || nav.startsWith("it-")) return "it";
    if (nav === "pl" || nav.startsWith("pl-")) return "pl";
    if (nav === "ar" || nav.startsWith("ar-")) return "ar";
    if (nav === "uk" || nav.startsWith("uk-")) return "uk";
    if (nav === "he" || nav.startsWith("he-") || nav === "iw" || nav.startsWith("iw-")) return "he";
    if (nav === "ms" || nav.startsWith("ms-")) return "ms";
    return "en";
  }

  let curLang = detectLang();
  function applyLang(l) {
    curLang = COPY[l] ? l : "en";
    const t = COPY[curLang];
    document.documentElement.lang = curLang === "zh" ? "zh-CN" : curLang;
    if (curLang === "ar" || curLang === "he") {
      document.documentElement.dir = "rtl";
    } else if (document.documentElement.dir === "rtl") {
      document.documentElement.removeAttribute("dir");
    }
    document.getElementById("loadTitle").textContent = t.loadTitle;
    document.getElementById("loadDesc").textContent = t.loadDesc;
    document.getElementById("pairTitle").textContent = t.pairTitle;
    document.getElementById("pairDesc").textContent = t.pairDesc;
    document.getElementById("codeInput").placeholder = t.placeholder;
    document.getElementById("pairBtn").textContent = t.pairBtn;
    document.getElementById("pairHint").textContent = t.pairHint;
    document.getElementById("offTitle").textContent = t.offTitle;
    document.getElementById("offDesc").textContent = t.offDesc;
    document.getElementById("retryBtn").textContent = t.retryBtn;
    document.querySelectorAll("#langBar button").forEach((b) => {
      b.classList.toggle("active", b.getAttribute("data-lang") === curLang);
    });
  }
  document.querySelectorAll("#langBar button").forEach((b) => {
    b.addEventListener("click", () => {
      const l = b.getAttribute("data-lang");
      try { localStorage.setItem("mgy_portal_lang", l); } catch (_) {}
      applyLang(l);
    });
  });
  applyLang(curLang);

  function showView(id, dotClass) {
    ["viewLoading", "viewPair", "viewOffline"].forEach((v) => {
      document.getElementById(v).classList.toggle("hidden", v !== id);
    });
    const dot = document.getElementById("dot");
    dot.className = "dot" + (dotClass ? " " + dotClass : "");
  }

  function b64UrlEncode(bytes) {
    const u8 = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
    let bin = "";
    for (let i = 0; i < u8.length; i += 0x8000) {
      bin += String.fromCharCode.apply(null, u8.subarray(i, i + 0x8000));
    }
    return btoa(bin).replace(/\\+/g, "-").replace(/\\//g, "_").replace(/=+$/, "");
  }
  function b64StdEncode(bytes) {
    const u8 = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
    let bin = "";
    for (let i = 0; i < u8.length; i += 0x8000) {
      bin += String.fromCharCode.apply(null, u8.subarray(i, i + 0x8000));
    }
    return btoa(bin);
  }
  function b64DecodeFlexible(str) {
    let s = String(str || "").trim().replace(/-/g, "+").replace(/_/g, "/");
    const rem = s.length % 4;
    if (rem > 0) s += "=".repeat(4 - rem);
    const bin = atob(s);
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
    return out;
  }

  function getPinnedPub() {
    try {
      return (localStorage.getItem(LS_PINNED_PUB) || "").trim();
    } catch (_) { return ""; }
  }
  function savePinnedPub(pub) {
    try {
      const p = typeof pub === "string" ? pub.trim() : "";
      if (p) localStorage.setItem(LS_PINNED_PUB, p);
    } catch (_) {}
  }
  function getStoredCreds() {
    try {
      const d = localStorage.getItem(LS_DEVICE_ID);
      const k = localStorage.getItem(LS_KEY_B64);
      const b = localStorage.getItem(LS_BEARER);
      if (d && k && b) return { d, k, b, g: getPinnedPub() };
    } catch (_) {}
    return null;
  }
  function saveStoredCreds(d, k, b, g) {
    try {
      localStorage.setItem(LS_DEVICE_ID, d);
      localStorage.setItem(LS_KEY_B64, k);
      localStorage.setItem(LS_BEARER, b);
      if (typeof g === "string" && g.trim()) {
        localStorage.setItem(LS_PINNED_PUB, g.trim());
      }
    } catch (_) {}
  }
  function clearStoredCreds() {
    try {
      localStorage.removeItem(LS_DEVICE_ID);
      localStorage.removeItem(LS_KEY_B64);
      localStorage.removeItem(LS_BEARER);
      localStorage.removeItem(LS_PINNED_PUB);
    } catch (_) {}
  }
  function getDeviceKey() {
    try {
      let k = localStorage.getItem(LS_DEV_KEY);
      if (!k || k.length < 16) {
        k = (window.crypto && crypto.randomUUID)
          ? crypto.randomUUID()
          : (Date.now().toString(36) + Math.random().toString(36).slice(2) + "0000000000000000");
        localStorage.setItem(LS_DEV_KEY, k);
      }
      return k;
    } catch (_) { return ""; }
  }

  function encodeHandoff(creds) {
    const obj = { d: creds.d, k: creds.k, b: creds.b, s: SID, p: location.origin, v: 1 };
    if (creds.g) obj.g = creds.g;
    const payload = JSON.stringify(obj);
    return b64UrlEncode(enc.encode(payload));
  }

  function validateNextRelayURL(raw) {
    if (!raw) return null;
    try {
      const u = new URL(raw);
      if (u.protocol !== "https:" || u.port) return null;
      const host = u.hostname.toLowerCase();
      const re = new RegExp("^r-" + SID + "\\\\.(?:[a-z0-9-]+\\\\.)?(?:multigravity\\\\.app|jiuge\\\\.space)$");
      if (!re.test(host)) return null;
      return u.origin + u.pathname + u.search;
    } catch (_) {
      return null;
    }
  }

  function publicKeysEqual(a, b) {
    if (typeof a !== "string" || typeof b !== "string") return false;
    const ta = a.trim();
    const tb = b.trim();
    if (!ta || !tb) return false;
    try {
      const ba = b64DecodeFlexible(ta);
      const bb = b64DecodeFlexible(tb);
      if (!ba.length || ba.length !== bb.length) return false;
      let diff = 0;
      for (let i = 0; i < ba.length; i++) diff |= ba[i] ^ bb[i];
      return diff === 0;
    } catch (_) {
      return false;
    }
  }

  function hasTrustedRelayReferrer() {
    return Boolean(document.referrer && validateNextRelayURL(document.referrer));
  }

  function absorbPortalHandoff() {
    const rawHash = location.hash || "";
    const prefix = "#mgy_handoff=";
    if (!rawHash.startsWith(prefix)) return null;
    const encoded = rawHash.slice(prefix.length).trim();
    try {
      history.replaceState(null, "", location.pathname + location.search);
    } catch (_) {}
    if (!encoded) return null;
    // Always require a valid same-SID relay referrer before writing credentials into the
    // portal vault (even when no existing credentials are stored) to prevent crafted link planting.
    if (!hasTrustedRelayReferrer()) {
      return null;
    }
    try {
      const parsed = JSON.parse(dec.decode(b64DecodeFlexible(encoded)));
      if (!parsed || typeof parsed.d !== "string" || typeof parsed.k !== "string" || typeof parsed.b !== "string") {
        return null;
      }
      if (!parsed.d || !parsed.k || !parsed.b) return null;
      if (typeof parsed.s !== "string" || parsed.s.trim().toLowerCase() !== SID) return null;
      const rawKey = b64DecodeFlexible(parsed.k);
      if (!rawKey || rawKey.length !== 32) return null;
      const gwPub = typeof parsed.g === "string" ? parsed.g.trim() : "";
      saveStoredCreds(parsed.d, parsed.k, parsed.b, gwPub);
      return { d: parsed.d, k: parsed.k, b: parsed.b, g: gwPub || getPinnedPub() };
    } catch (_) {
      return null;
    }
  }

  function buildTargetURL(liveOrigin, creds, nextTarget) {
    const hash = creds ? ("#mgy_handoff=" + encodeHandoff(creds)) : "";
    if (nextTarget) {
      return nextTarget + hash;
    }
    const qs = new URLSearchParams(location.search);
    qs.delete("reauth");
    qs.delete("pair_code");
    qs.delete("code");
    qs.delete("pk");
    qs.delete("sso");
    qs.delete("next");
    const searchStr = qs.toString() ? ("?" + qs.toString()) : "";
    const path = (location.pathname === "/pwa" || location.pathname === "/desktop") ? location.pathname : "/";
    return liveOrigin + path + searchStr + hash;
  }

  async function hkdfSha256(ikm, salt, info) {
    const k1 = await crypto.subtle.importKey("raw", salt, { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
    const prk = new Uint8Array(await crypto.subtle.sign("HMAC", k1, ikm));
    const k2 = await crypto.subtle.importKey("raw", prk, { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
    const t1Input = new Uint8Array(info.length + 1);
    t1Input.set(info, 0);
    t1Input[info.length] = 0x01;
    return new Uint8Array(await crypto.subtle.sign("HMAC", k2, t1Input));
  }

  async function e2eePair(liveOrigin, gwPub, code, expectedPubKey) {
    const expectedPk = typeof expectedPubKey === "string" ? expectedPubKey.trim() : "";
    if (expectedPk) {
      if (!gwPub || !publicKeysEqual(gwPub, expectedPk)) {
        throw new Error(COPY[curLang].errPkMismatch);
      }
    }
    const kp = await crypto.subtle.generateKey({ name: "ECDH", namedCurve: "P-256" }, true, ["deriveBits"]);
    const rawClientPub = new Uint8Array(await crypto.subtle.exportKey("raw", kp.publicKey));
    const clientPubB64 = b64UrlEncode(rawClientPub);
    const peerKey = await crypto.subtle.importKey("raw", b64DecodeFlexible(gwPub), { name: "ECDH", namedCurve: "P-256" }, false, []);
    const shared = new Uint8Array(await crypto.subtle.deriveBits({ name: "ECDH", public: peerKey }, kp.privateKey, 256));
    const pairKeyRaw = await hkdfSha256(shared, PAIR_SALT, enc.encode("pair:" + clientPubB64 + ":" + gwPub));
    const pairAes = await crypto.subtle.importKey("raw", pairKeyRaw, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);

    const isMobile = /iphone|ipad|ipod|android|mobile/i.test(navigator.userAgent || "");
    const plainBody = JSON.stringify({
      pairing_code: code,
      device_name: isMobile ? "Web Browser (Mobile)" : "Web Browser (Desktop)",
      platform: isMobile ? "pwa" : "web",
      device_key: getDeviceKey(),
      e2ee_pub: clientPubB64,
    });
    const nonce = crypto.getRandomValues(new Uint8Array(12));
    const ct = new Uint8Array(await crypto.subtle.encrypt(
      { name: "AES-GCM", iv: nonce, additionalData: enc.encode("mgy-e2ee-pair-v1:" + clientPubB64 + ":c2s") },
      pairAes,
      enc.encode(plainBody)
    ));
    const frame = new Uint8Array(12 + ct.length);
    frame.set(nonce, 0);
    frame.set(ct, 12);

    const outerResp = await fetch(liveOrigin + "/api/v1/e2ee/pair", {
      method: "POST",
      mode: "cors",
      credentials: "omit",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ client_pub: clientPubB64, ciphertext: b64StdEncode(frame) }),
    });
    if (!outerResp.ok) {
      let msg = "HTTP " + outerResp.status;
      try { const ej = await outerResp.json(); if (ej && ej.error) msg = ej.error; } catch (_) {}
      throw new Error(msg);
    }
    const outerJson = await outerResp.json();
    const respCipher = b64DecodeFlexible(outerJson.ciphertext || "");
    const respPlain = new Uint8Array(await crypto.subtle.decrypt(
      { name: "AES-GCM", iv: respCipher.subarray(0, 12), additionalData: enc.encode("mgy-e2ee-pair-v1:" + clientPubB64 + ":s2c") },
      pairAes,
      respCipher.subarray(12)
    ));
    const wrapped = JSON.parse(dec.decode(respPlain));
    const status = wrapped.status || 200;
    const bodyObj = wrapped.body || {};
    if (status !== 200 || !bodyObj.device_id || !bodyObj.device_token || !bodyObj.e2ee_gateway_pub || !bodyObj.e2ee_salt) {
      throw new Error(bodyObj.error || COPY[curLang].errFail);
    }
    if (expectedPk && !publicKeysEqual(bodyObj.e2ee_gateway_pub, expectedPk)) {
      throw new Error(COPY[curLang].errPkMismatch);
    }
    const devPeer = await crypto.subtle.importKey("raw", b64DecodeFlexible(bodyObj.e2ee_gateway_pub), { name: "ECDH", namedCurve: "P-256" }, false, []);
    const devShared = new Uint8Array(await crypto.subtle.deriveBits({ name: "ECDH", public: devPeer }, kp.privateKey, 256));
    const devKeyRaw = await hkdfSha256(devShared, b64DecodeFlexible(bodyObj.e2ee_salt), enc.encode("mgy-e2ee-device-v1:" + bodyObj.device_id));
    return { d: bodyObj.device_id, k: b64UrlEncode(devKeyRaw), b: bodyObj.device_token, g: bodyObj.e2ee_gateway_pub };
  }

  async function probeOrigin(origin, expectedPub) {
    const ctrl = new AbortController();
    const timer = setTimeout(() => ctrl.abort(), 4500);
    try {
      const r = await fetch(origin + "/healthz", { mode: "cors", credentials: "omit", cache: "no-store", signal: ctrl.signal });
      if (!r.ok) throw new Error("status " + r.status);
      const j = await r.json();
      if (!j || j.status !== "ok") throw new Error("not ok");
      const gwPub = typeof j.e2ee_pub === "string" ? j.e2ee_pub.trim() : "";
      if (expectedPub && (!gwPub || !publicKeysEqual(gwPub, expectedPub))) {
        throw new Error("e2ee_pub mismatch");
      }
      return { origin, e2ee_pub: gwPub };
    } finally {
      clearTimeout(timer);
    }
  }

  async function discoverLiveNode(expectedPub) {
    if (!CANDIDATES.length) return null;
    try {
      return await Promise.any(CANDIDATES.map((o) => probeOrigin(o, expectedPub)));
    } catch (_) {
      return null;
    }
  }

  function parsePairingInput(raw) {
    raw = String(raw || "").trim();
    if (raw.startsWith("agy://")) {
      let code = "";
      let pk = "";
      try {
        const u = new URL("https://" + raw.slice(6));
        code = (u.searchParams.get("code") || "").trim();
        pk = (u.searchParams.get("pk") || "").trim();
      } catch (_) {
        const mCode = raw.match(/[?&]code=([A-Za-z0-9_-]+)/);
        if (mCode) code = mCode[1];
        const mPk = raw.match(/[?&]pk=([A-Za-z0-9+/=_-]+)/);
        if (mPk) pk = mPk[1];
      }
      return { code, pk };
    }
    return { code: raw, pk: "" };
  }

  const qs = new URLSearchParams(location.search);
  const isReauth = qs.get("reauth") === "1";
  if (isReauth) {
    // Only allow a same-SID relay node to clear vaulted credentials via ?reauth=1,
    // and never absorb #mgy_handoff in the same navigation as ?reauth=1.
    if (hasTrustedRelayReferrer()) {
      clearStoredCreds();
    }
    if ((location.hash || "").startsWith("#mgy_handoff=")) {
      try { history.replaceState(null, "", location.pathname + location.search); } catch (_) {}
    }
  }
  const importedCreds = isReauth ? null : absorbPortalHandoff();
  const nextRelayURL = validateNextRelayURL(qs.get("next"));
  const preCode = qs.get("pair_code") || qs.get("code");
  const prePk = (qs.get("pk") || "").trim();
  if (preCode) {
    document.getElementById("codeInput").value = preCode;
  }

  let activeNode = null;

  async function boot() {
    showView("viewLoading", "");
    document.getElementById("nodeBadge").textContent = "";
    const creds = importedCreds || getStoredCreds();
    const pinnedPub = creds ? ((creds.g || getPinnedPub() || "").trim()) : "";
    let found = null;
    let pubMismatch = false;
    if (nextRelayURL) {
      try {
        found = await probeOrigin(new URL(nextRelayURL).origin, pinnedPub);
      } catch (ex) {
        if (ex && ex.message === "e2ee_pub mismatch") {
          pubMismatch = true;
        }
      }
    }
    if (!found) {
      found = await discoverLiveNode(pinnedPub);
    }
    if (!found && pinnedPub) {
      // Check if an unverified node is online on this shortId with a different E2EE key so we can
      // fail closed and warn the user instead of leaking vaulted credentials.
      const unpinned = await discoverLiveNode("");
      if (unpinned) {
        activeNode = unpinned;
        pubMismatch = true;
      }
    }
    if (pubMismatch && !found) {
      showView("viewPair", "err");
      document.getElementById("err").textContent = COPY[curLang].errPkMismatch;
      document.getElementById("codeInput").focus();
      return;
    }
    if (!found) {
      showView("viewOffline", "err");
      return;
    }
    activeNode = found;
    try {
      const u = new URL(found.origin);
      const parts = u.hostname.split(".");
      document.getElementById("nodeBadge").textContent = parts.length >= 4 ? parts[1] : "edge";
    } catch (_) {}

    if (creds) {
      if (pinnedPub && (!found.e2ee_pub || !publicKeysEqual(found.e2ee_pub, pinnedPub))) {
        showView("viewPair", "err");
        document.getElementById("err").textContent = COPY[curLang].errPkMismatch;
        document.getElementById("codeInput").focus();
        return;
      }
      if (!pinnedPub && found.e2ee_pub) {
        savePinnedPub(found.e2ee_pub);
        creds.g = found.e2ee_pub;
      }
      const targetNext = nextRelayURL && new URL(nextRelayURL).origin === found.origin ? nextRelayURL : null;
      location.replace(buildTargetURL(found.origin, creds, targetNext));
      return;
    }
    if (!found.e2ee_pub || !(window.crypto && window.crypto.subtle)) {
      location.replace(buildTargetURL(found.origin, null, null));
      return;
    }
    showView("viewPair", "ok");
    document.getElementById("codeInput").focus();
  }

  document.getElementById("retryBtn").addEventListener("click", boot);
  document.getElementById("viewPair").addEventListener("submit", async (e) => {
    e.preventDefault();
    const errEl = document.getElementById("err");
    const btn = document.getElementById("pairBtn");
    const parsedInput = parsePairingInput(document.getElementById("codeInput").value);
    const code = parsedInput.code;
    const expectedPk = parsedInput.pk || (preCode && code === preCode ? prePk : "");
    if (!code) { errEl.textContent = COPY[curLang].errEmpty; return; }
    if (!activeNode) { await boot(); return; }
    btn.disabled = true;
    errEl.textContent = "";
    try {
      const creds = await e2eePair(activeNode.origin, activeNode.e2ee_pub, code, expectedPk);
      saveStoredCreds(creds.d, creds.k, creds.b, creds.g || activeNode.e2ee_pub);
      const targetNext = nextRelayURL && new URL(nextRelayURL).origin === activeNode.origin ? nextRelayURL : null;
      location.replace(buildTargetURL(activeNode.origin, creds, targetNext));
    } catch (ex) {
      errEl.textContent = (ex && ex.message) ? ex.message : COPY[curLang].errFail;
      btn.disabled = false;
    }
  });

  boot();
})();
</script>
</body>
</html>`;
}
