// Multigravity Zero-Knowledge E2EE Transport Layer (mgy-e2ee-v1)
// Loaded before core.js so both paired API calls and initial pairing transparently encrypt
// over relay_v1 hosts (`r-*`) using native Web Crypto API (ECDH P-256 + HKDF-SHA256 + AES-256-GCM).
(function () {
  "use strict";

  if (typeof window === "undefined" || !window.crypto || !window.crypto.subtle) {
    return;
  }
  if (window.__MGY_E2EE_INSTALLED__) {
    return;
  }
  window.__MGY_E2EE_INSTALLED__ = true;

  const subtle = window.crypto.subtle;
  const nativeFetch = window.fetch.bind(window);
  const NativeWebSocket = window.WebSocket;

  const LS_DEVICE_ID = "agy_e2ee_device_id";
  const LS_KEY_B64 = "agy_e2ee_key_b64";
  const LS_BEARER = "agy_e2ee_bearer";
  const LS_PORTAL = "agy_e2ee_portal";
  const LS_PORTAL_SYNCED = "agy_e2ee_portal_synced";
  const LS_PINNED_PUB = "agy_e2ee_pinned_pub";
  const LS_LEGACY_GW_PUB = "agy_e2ee_gw_pub";
  const LS_E2EE_REQUIRED = "mgy_e2ee_required_origin";
  const SS_PORTAL_SSO_TRIED = "mgy_portal_sso_tried";
  const SS_PORTAL_SYNC_TRIED = "mgy_portal_sync_tried";
  const HEADER_DEVICE_ID = "X-Mgy-E2EE-Device";
  const HEADER_ACCEPT_ENC = "X-Mgy-E2EE-Enc";
  const HEADER_CAPS = "X-Mgy-E2EE-Caps";
  const CAP_REQ_BIN2 = "req-bin2";
  const CAP_WS_SEQ1 = "ws-seq1";
  const PAIR_SALT = new TextEncoder().encode("mgy-e2ee-pair-v1");

  const SUPPORTS_DEFLATE_RAW = (() => {
    try {
      if (typeof DecompressionStream === "undefined") return false;
      new DecompressionStream("deflate-raw");
      return true;
    } catch (_) {
      return false;
    }
  })();

  const SUPPORTS_COMPRESS_DEFLATE_RAW = (() => {
    try {
      if (typeof CompressionStream === "undefined") return false;
      new CompressionStream("deflate-raw");
      return true;
    } catch (_) {
      return false;
    }
  })();

  const REQ_COMPRESS_MIN_BYTES = 1024;
  const REQ_COMPRESS_MAX_BYTES = 8 * 1024 * 1024;

  async function inflateRawBytes(u8) {
    if (!u8 || u8.length === 0) return new Uint8Array(0);
    const ds = new DecompressionStream("deflate-raw");
    const stream = new Blob([u8]).stream().pipeThrough(ds);
    return new Uint8Array(await new Response(stream).arrayBuffer());
  }

  async function deflateRawBytes(u8) {
    if (!u8 || u8.length === 0) return new Uint8Array(0);
    const cs = new CompressionStream("deflate-raw");
    const stream = new Blob([u8]).stream().pipeThrough(cs);
    return new Uint8Array(await new Response(stream).arrayBuffer());
  }

  function isCompressibleRequestPayload(headersObj, bodyBytes) {
    if (!bodyBytes || bodyBytes.length < REQ_COMPRESS_MIN_BYTES || bodyBytes.length > REQ_COMPRESS_MAX_BYTES) {
      return false;
    }
    let contentType = "";
    if (headersObj && typeof headersObj === "object") {
      for (const [k, v] of Object.entries(headersObj)) {
        const lk = k.toLowerCase();
        const lv = String(v || "").trim().toLowerCase();
        if (lk === "content-encoding" && lv && lv !== "identity") {
          return false;
        }
        if (lk === "content-type") {
          contentType = lv.split(";")[0].trim();
        }
      }
    }
    if (!contentType) {
      const b0 = bodyBytes[0];
      return b0 === 0x7b || b0 === 0x5b; // '{' or '[' JSON
    }
    if (
      contentType === "application/json" ||
      contentType.endsWith("+json") ||
      contentType.startsWith("text/") ||
      contentType === "application/javascript" ||
      contentType === "application/xml" ||
      contentType === "application/x-www-form-urlencoded" ||
      contentType === "image/svg+xml"
    ) {
      return true;
    }
    return false;
  }

  const enc = new TextEncoder();
  const dec = new TextDecoder();

  function readForcedE2EEFlag() {
    try {
      return localStorage.getItem(LS_E2EE_REQUIRED) === "1";
    } catch (_) {
      return false;
    }
  }

  let forceE2EEOrigin = Boolean(window.__MGY_FORCE_E2EE__) || readForcedE2EEFlag();
  let cachedGatewayPub = null;
  let cachedAesKey = null;
  let cachedAesKeyB64 = null;
  const serverCaps = new Set();
  const sidecarMuxClients = new Map();
  const SS_SERVER_CAPS = "mgy_e2ee_server_caps";
  let clockOffsetMs = 0;
  const decryptRateLimitUntilByDevice = new Map();

  function parseRetryAfterSeconds(resp, defaultSec = 60) {
    try {
      const raw = resp && resp.headers && typeof resp.headers.get === "function"
        ? String(resp.headers.get("Retry-After") || "").trim()
        : "";
      const parsed = parseInt(raw, 10);
      const effective = Number.isFinite(parsed) && parsed > 0 ? parsed : defaultSec;
      return Math.min(Math.max(effective, 1), 120);
    } catch (_) {
      return Math.min(Math.max(defaultSec, 1), 120);
    }
  }

  function recordDecryptRateLimit(deviceId, retryAfterSec) {
    const dev = String(deviceId || "").trim();
    if (!dev) return;
    const sec = Math.min(Math.max(Number(retryAfterSec) || 60, 1), 120);
    const until = Date.now() + sec * 1000;
    const prev = decryptRateLimitUntilByDevice.get(dev) || 0;
    if (until > prev) {
      decryptRateLimitUntilByDevice.set(dev, until);
    }
  }

  function remainingDecryptRateLimitMs(deviceId) {
    const dev = String(deviceId || "").trim();
    if (!dev) return 0;
    const until = decryptRateLimitUntilByDevice.get(dev) || 0;
    if (!until) return 0;
    const rem = until - Date.now();
    if (rem <= 0) {
      decryptRateLimitUntilByDevice.delete(dev);
      return 0;
    }
    return rem;
  }

  function clearDecryptRateLimits() {
    decryptRateLimitUntilByDevice.clear();
  }

  function buildSyntheticDecryptRateLimitResponse(remainingMs) {
    const retryAfter = Math.min(Math.max(Math.ceil((Number(remainingMs) || 1000) / 1000), 1), 120);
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

  const WS_E2EE_REVOKE_CLOSE_REASONS = new Set([
    "e2ee_open_decrypt_failed",
    "device_revoked",
    "devices_cleared",
    "invalid_auth",
  ]);

  function persistServerCaps() {
    try {
      if (serverCaps.size > 0) {
        sessionStorage.setItem(SS_SERVER_CAPS, Array.from(serverCaps).join(","));
      } else {
        sessionStorage.removeItem(SS_SERVER_CAPS);
      }
    } catch (_) {}
  }

  function observeCapsFromHeader(raw) {
    if (!raw || typeof raw !== "string") return;
    let added = false;
    raw.split(",").forEach((t) => {
      const clean = t.trim().toLowerCase();
      if (clean && !serverCaps.has(clean)) {
        serverCaps.add(clean);
        added = true;
      }
    });
    if (added) {
      persistServerCaps();
    }
  }

  // Seed server capabilities (e.g. req-bin2) early from bootstrap globals, meta tags, or sessionStorage.
  (function seedInitialCaps() {
    try {
      const cached = sessionStorage.getItem(SS_SERVER_CAPS);
      if (cached) observeCapsFromHeader(cached);
    } catch (_) {}
    try {
      if (typeof window.__MGY_E2EE_CAPS__ === "string") {
        observeCapsFromHeader(window.__MGY_E2EE_CAPS__);
      } else if (Array.isArray(window.__MGY_E2EE_CAPS__)) {
        observeCapsFromHeader(window.__MGY_E2EE_CAPS__.join(","));
      }
      const metaEl = typeof document !== "undefined"
        ? document.querySelector('meta[name="mgy-e2ee-caps"]')
        : null;
      if (metaEl && metaEl.content) {
        observeCapsFromHeader(metaEl.content);
      }
      const rootCaps = typeof document !== "undefined" && document.documentElement
        ? document.documentElement.getAttribute("data-e2ee-caps")
        : "";
      if (rootCaps) observeCapsFromHeader(rootCaps);
    } catch (_) {}
  })();

  function observeCaps(resp) {
    try {
      if (resp && resp.headers && typeof resp.headers.get === "function") {
        observeCapsFromHeader(resp.headers.get(HEADER_CAPS));
      }
    } catch (_) {}
  }

  function generateRequestId() {
    const bytes = window.crypto.getRandomValues(new Uint8Array(16));
    let hex = "";
    for (let i = 0; i < bytes.length; i++) {
      hex += bytes[i].toString(16).padStart(2, "0");
    }
    return hex;
  }

  function adjustedTimestampMs() {
    return Math.round(Date.now() + clockOffsetMs);
  }

  function parseStrictIPv4(h) {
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

  function isLocalHost(host) {
    const h = String(host || "").toLowerCase();
    if (!h) return true;
    if (h === "localhost" || h === "::1" || h === "[::1]" || h.endsWith(".local")) return true;
    const ipv4 = parseStrictIPv4(h);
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

  function isRelayOrigin() {
    if (window.location.protocol !== "https:") return false;
    const h = (window.location.hostname || "").toLowerCase();
    if (isLocalHost(h)) return false;
    return forceE2EEOrigin || h.startsWith("r-");
  }

  function b64UrlEncode(bytes) {
    const u8 = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
    let bin = "";
    for (let i = 0; i < u8.length; i += 0x8000) {
      bin += String.fromCharCode.apply(null, u8.subarray(i, i + 0x8000));
    }
    return btoa(bin).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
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
    let s = (str || "").trim().replace(/-/g, "+").replace(/_/g, "/");
    const rem = s.length % 4;
    if (rem > 0) s += "=".repeat(4 - rem);
    const bin = atob(s);
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
    return out;
  }

  async function hmacSha256(keyBytes, dataBytes) {
    const k = await subtle.importKey(
      "raw",
      keyBytes,
      { name: "HMAC", hash: "SHA-256" },
      false,
      ["sign"]
    );
    return new Uint8Array(await subtle.sign("HMAC", k, dataBytes));
  }

  async function hkdfSha256(ikm, salt, info) {
    const effSalt = salt && salt.length ? salt : new Uint8Array(32);
    const prk = await hmacSha256(effSalt, ikm);
    const expandInput = new Uint8Array(info.length + 1);
    expandInput.set(info, 0);
    expandInput[info.length] = 0x01;
    return await hmacSha256(prk, expandInput);
  }

  async function generateEphemeralKeyPair() {
    const kp = await subtle.generateKey(
      { name: "ECDH", namedCurve: "P-256" },
      false,
      ["deriveBits"]
    );
    const rawPub = new Uint8Array(await subtle.exportKey("raw", kp.publicKey));
    return { privateKey: kp.privateKey, publicKeyB64: b64UrlEncode(rawPub) };
  }

  async function computeSharedSecret(privateKey, peerPubB64) {
    const rawPeer = b64DecodeFlexible(peerPubB64);
    const peerKey = await subtle.importKey(
      "raw",
      rawPeer,
      { name: "ECDH", namedCurve: "P-256" },
      false,
      []
    );
    const bits = await subtle.deriveBits({ name: "ECDH", public: peerKey }, privateKey, 256);
    return new Uint8Array(bits);
  }

  async function importAesKey(raw32) {
    return await subtle.importKey("raw", raw32, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);
  }

  async function aesEncrypt(cryptoKey, plaintextBytes, aadBytes) {
    const nonce = window.crypto.getRandomValues(new Uint8Array(12));
    const ct = new Uint8Array(
      await subtle.encrypt(
        { name: "AES-GCM", iv: nonce, additionalData: aadBytes },
        cryptoKey,
        plaintextBytes
      )
    );
    const frame = new Uint8Array(12 + ct.length);
    frame.set(nonce, 0);
    frame.set(ct, 12);
    return frame;
  }

  async function aesDecrypt(cryptoKey, frameBytes, aadBytes) {
    const u8 = frameBytes instanceof Uint8Array ? frameBytes : new Uint8Array(frameBytes);
    if (u8.length < 28) throw new Error("e2ee frame too short");
    const nonce = u8.subarray(0, 12);
    const ct = u8.subarray(12);
    return new Uint8Array(
      await subtle.decrypt(
        { name: "AES-GCM", iv: nonce, additionalData: aadBytes },
        cryptoKey,
        ct
      )
    );
  }

  function frameAad(deviceId, dir) {
    return enc.encode("mgy-e2ee-v1:" + deviceId.trim() + ":" + dir);
  }

  function frameSeqAad(deviceId, dir, seq) {
    return enc.encode("mgy-e2ee-v1:" + deviceId.trim() + ":" + dir + ":" + seq);
  }

  function pairFrameAad(clientPubB64, dir) {
    return enc.encode("mgy-e2ee-pair-v1:" + clientPubB64.trim() + ":" + dir);
  }

  function getStoredCreds() {
    try {
      const deviceId = (localStorage.getItem(LS_DEVICE_ID) || "").trim();
      const keyB64 = (localStorage.getItem(LS_KEY_B64) || "").trim();
      const bearer = (localStorage.getItem(LS_BEARER) || "").trim();
      if (deviceId && keyB64) return { deviceId, keyB64, bearer };
    } catch (_) {}
    return null;
  }

  function setForceE2EEOrigin(val) {
    const next = Boolean(val);
    if (next && (window.location.protocol !== "https:" || isLocalHost(window.location.hostname))) {
      return;
    }
    forceE2EEOrigin = next;
    try {
      if (next) localStorage.setItem(LS_E2EE_REQUIRED, "1");
      else localStorage.removeItem(LS_E2EE_REQUIRED);
    } catch (_) {}
    syncCredsToSW(true);
  }

  function applyHealthzE2EEPolicy(j) {
    if (!j || typeof j !== "object") return;
    if (j.e2ee_required === true) {
      setForceE2EEOrigin(true);
    } else if (j.e2ee_required === false && !j.e2ee_pub && forceE2EEOrigin && !window.__MGY_FORCE_E2EE__) {
      setForceE2EEOrigin(false);
    }
  }

  async function isE2EERequired426Response(resp) {
    if (!resp || resp.status !== 426) return false;
    if (window.location.protocol !== "https:" || isLocalHost(window.location.hostname)) {
      return false;
    }
    try {
      const hdrErr = (resp.headers && typeof resp.headers.get === "function")
        ? String(resp.headers.get("X-Mgy-Error") || "").trim().toLowerCase()
        : "";
      if (hdrErr === "e2ee_required") return true;
      const hdrReq = (resp.headers && typeof resp.headers.get === "function")
        ? String(resp.headers.get("X-Mgy-E2EE-Required") || "").trim().toLowerCase()
        : "";
      if (hdrReq === "1" || hdrReq === "true") return true;
      if (resp.headers && typeof resp.headers.get === "function" && resp.headers.get(HEADER_CAPS)) {
        return true;
      }
    } catch (_) {}
    try {
      if (typeof resp.clone === "function") {
        const rawText = await resp.clone().text();
        if (rawText) {
          try {
            const parsed = JSON.parse(rawText);
            const errCode = String(parsed?.error || parsed?.code || "").trim().toLowerCase();
            if (errCode === "e2ee_required" || parsed?.e2ee_required === true) {
              return true;
            }
          } catch (_) {
            if (rawText.toLowerCase().includes("e2ee_required")) {
              return true;
            }
          }
        }
      }
    } catch (_) {}
    try {
      const hz = await nativeFetch("/healthz", { cache: "no-store" });
      if (hz && hz.ok) {
        const j = await hz.json().catch(() => null);
        if (j && j.e2ee_required === true) return true;
      }
    } catch (_) {}
    return false;
  }

  async function syncCredsToSW(forceSync = false) {
    if (!("serviceWorker" in navigator)) return;
    const relayNow = isRelayOrigin();
    if (!relayNow && !forceSync) return;
    const creds = getStoredCreds();
    const msg = { type: "MGY_E2EE_CREDS", creds: creds || null, forceE2EE: relayNow };
    try {
      if (navigator.serviceWorker.controller) {
        navigator.serviceWorker.controller.postMessage(msg);
      }
      const reg = await navigator.serviceWorker.getRegistration("/");
      if (reg) {
        if (reg.active) reg.active.postMessage(msg);
        if (reg.waiting) reg.waiting.postMessage(msg);
        if (reg.installing) reg.installing.postMessage(msg);
      }
    } catch (_) {}
  }

  function getPinnedPub() {
    try {
      const p = (localStorage.getItem(LS_PINNED_PUB) || localStorage.getItem(LS_LEGACY_GW_PUB) || "").trim();
      return p;
    } catch (_) {
      return "";
    }
  }

  function savePinnedPub(pub) {
    const clean = typeof pub === "string" ? pub.trim() : "";
    if (!clean) return;
    try {
      localStorage.setItem(LS_PINNED_PUB, clean);
    } catch (_) {}
  }

  function saveStoredCreds(deviceId, keyB64, bearer, gatewayPub) {
    try {
      localStorage.setItem(LS_DEVICE_ID, deviceId);
      localStorage.setItem(LS_KEY_B64, keyB64);
      if (bearer) localStorage.setItem(LS_BEARER, bearer);
      if (typeof gatewayPub === "string" && gatewayPub.trim()) {
        localStorage.setItem(LS_PINNED_PUB, gatewayPub.trim());
      }
      cachedAesKey = null;
      cachedAesKeyB64 = null;
      clearDecryptRateLimits();
    } catch (_) {}
    syncCredsToSW();
  }

  function closeAllSidecarMuxClients() {
    if (!sidecarMuxClients || sidecarMuxClients.size === 0) return;
    const clients = Array.from(sidecarMuxClients.values());
    sidecarMuxClients.clear();
    for (let i = 0; i < clients.length; i++) {
      const client = clients[i];
      if (!client) continue;
      const ws = client.sock;
      client.sock = null;
      client.sockPromise = null;
      try { client.clearReaper?.(); } catch (_) {}
      try { client.clearIdle?.(); } catch (_) {}
      if (ws) {
        try { ws.onopen = null; } catch (_) {}
        try { ws.onmessage = null; } catch (_) {}
        try { ws.onerror = null; } catch (_) {}
        try { ws.onclose = null; } catch (_) {}
        try { ws.close(1000, "e2ee_logout"); } catch (_) {}
      }
      try { client.failAll?.(new TypeError("e2ee_credentials_cleared")); } catch (_) {}
      try { client.clearIdle?.(); } catch (_) {}
    }
  }

  function clearStoredCreds() {
    try {
      localStorage.removeItem(LS_DEVICE_ID);
      localStorage.removeItem(LS_KEY_B64);
      localStorage.removeItem(LS_BEARER);
      localStorage.removeItem(LS_PORTAL_SYNCED);
      localStorage.removeItem(LS_PORTAL);
      localStorage.removeItem(LS_PINNED_PUB);
      localStorage.removeItem(LS_LEGACY_GW_PUB);
      sessionStorage.removeItem(SS_PORTAL_SYNC_TRIED);
      cachedAesKey = null;
      cachedAesKeyB64 = null;
      clearDecryptRateLimits();
    } catch (_) {}
    closeAllSidecarMuxClients();
    syncCredsToSW(true);
  }

  const OFFICIAL_RELAY_HOST_RE = /^r-([0-9a-f]{8})\.(?:[a-z0-9-]+\.)?(?:multigravity\.app|jiuge\.space)$/;
  const OFFICIAL_PORTAL_ORIGIN_RE = /^https:\/\/([0-9a-f]{8})\.(?:multigravity\.app|jiuge\.space)$/;

  function extractOfficialRelaySID(hostname) {
    const h = String(hostname || window.location.hostname || "").toLowerCase();
    const m = OFFICIAL_RELAY_HOST_RE.exec(h);
    return m ? m[1] : "";
  }

  function validateNextRelayURL(raw, sid) {
    if (!raw || !sid || !/^[0-9a-f]{8}$/.test(sid)) return null;
    try {
      const u = new URL(raw);
      if (u.protocol !== "https:" || u.port || u.pathname !== "/" || u.search || u.hash) return null;
      const host = u.hostname.toLowerCase();
      const re = new RegExp("^r-" + sid + "\\.(?:[a-z0-9-]+\\.)?(?:multigravity\\.app|jiuge\\.space)$");
      if (!re.test(host)) return null;
      return u.origin;
    } catch (_) {
      return null;
    }
  }

  function isValidKeyB64(keyB64) {
    if (typeof keyB64 !== "string" || !keyB64.trim()) return false;
    try {
      const raw = b64DecodeFlexible(keyB64);
      return raw && raw.length === 32;
    } catch (_) {
      return false;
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

  function makePubKeyPinError(msg) {
    const err = new Error(msg);
    err.name = "E2EEPubKeyPinError";
    return err;
  }

  function getOfficialPortalOrigin() {
    if (!isRelayOrigin()) return "";
    const sid = extractOfficialRelaySID();
    return sid ? ("https://" + sid + ".multigravity.app") : "";
  }

  function isTrustedReauthReferrer(sid) {
    try {
      const ref = (typeof document !== "undefined" && typeof document.referrer === "string")
        ? document.referrer.trim()
        : "";
      if (!ref) return false;
      const u = new URL(ref);
      if (u.origin === window.location.origin) return true;
      if (!sid || u.protocol !== "https:" || u.port) return false;
      const refRelaySid = extractOfficialRelaySID(u.hostname);
      if (refRelaySid && refRelaySid === sid) return true;
      const portalMatch = OFFICIAL_PORTAL_ORIGIN_RE.exec(u.origin.toLowerCase());
      if (portalMatch && portalMatch[1] === sid) return true;
      return false;
    } catch (_) {
      return false;
    }
  }

  // Synchronously import cross-node E2EE credential handoff from URL #fragment (never sent over HTTP)
  (function absorbHandoffFragment() {
    if (!isRelayOrigin()) return;
    const rawHash = window.location.hash || "";
    const prefix = "#mgy_handoff=";
    if (!rawHash.startsWith(prefix)) return;
    const encoded = rawHash.slice(prefix.length).trim();
    try {
      history.replaceState(null, "", window.location.pathname + window.location.search);
    } catch (_) {}
    if (!encoded) return;
    try {
      const qs = new URLSearchParams(window.location.search || "");
      if (qs.get("reauth") === "1") return;
    } catch (_) {}
    try {
      const currentSid = extractRelaySID();
      if (!currentSid) return;
      const parsed = JSON.parse(dec.decode(b64DecodeFlexible(encoded)));
      if (!parsed || typeof parsed.d !== "string" || typeof parsed.k !== "string" || typeof parsed.b !== "string") {
        return;
      }
      if (!parsed.d || !parsed.k || !parsed.b) return;
      const parsedSid = typeof parsed.s === "string" ? parsed.s.trim().toLowerCase() : "";
      if (!parsedSid || parsedSid !== currentSid) {
        return;
      }
      if (!isValidKeyB64(parsed.k)) {
        return;
      }
      const parsedGwPub = typeof parsed.g === "string" ? parsed.g.trim() : "";
      const existing = getStoredCreds();
      if (existing && isValidKeyB64(existing.keyB64)) {
        if (
          parsed.v === 1 &&
          parsed.d === existing.deviceId &&
          parsed.k === existing.keyB64 &&
          parsed.b === existing.bearer
        ) {
          if (parsedGwPub && !getPinnedPub()) {
            savePinnedPub(parsedGwPub);
          }
          try { localStorage.setItem(LS_PORTAL_SYNCED, existing.deviceId); } catch (_) {}
        }
        return;
      }
      saveStoredCreds(parsed.d, parsed.k, parsed.b, parsedGwPub);
      if (typeof parsed.p === "string") {
        const portalMatch = OFFICIAL_PORTAL_ORIGIN_RE.exec(parsed.p.trim());
        if (portalMatch && portalMatch[1] === currentSid) {
          try { localStorage.setItem(LS_PORTAL, parsed.p.trim()); } catch (_) {}
        }
      }
      if (parsed.v === 1) {
        try { localStorage.setItem(LS_PORTAL_SYNCED, parsed.d); } catch (_) {}
      }
    } catch (_) {}
  })();

  function buildCleanNextURL() {
    const cleanQs = new URLSearchParams(window.location.search || "");
    cleanQs.delete("reauth");
    cleanQs.delete("pair_code");
    cleanQs.delete("code");
    cleanQs.delete("pk");
    const cleanSearch = cleanQs.toString() ? ("?" + cleanQs.toString()) : "";
    return window.location.origin + window.location.pathname + cleanSearch;
  }

  function tryPortalSSO() {
    const portal = getOfficialPortalOrigin();
    if (!portal || getStoredCreds()) return false;
    try {
      const qs = new URLSearchParams(window.location.search || "");
      if (qs.get("reauth") === "1" || qs.get("pair_code") || qs.get("code")) return false;
      if (sessionStorage.getItem(SS_PORTAL_SSO_TRIED) === "1") return false;
      sessionStorage.setItem(SS_PORTAL_SSO_TRIED, "1");
    } catch (_) {
      return false;
    }
    window.location.replace(portal + "/?sso=1&next=" + encodeURIComponent(buildCleanNextURL()));
    return true;
  }

  function syncCredsToPortal(force) {
    const portal = getOfficialPortalOrigin();
    const creds = getStoredCreds();
    if (!portal || !creds || !creds.bearer) return false;
    try {
      if (!force && localStorage.getItem(LS_PORTAL_SYNCED) === creds.deviceId) return false;
      if (!force && sessionStorage.getItem(SS_PORTAL_SYNC_TRIED) === creds.deviceId) return false;
      sessionStorage.setItem(SS_PORTAL_SYNC_TRIED, creds.deviceId);
    } catch (_) {
      return false;
    }
    const sid = extractRelaySID();
    const pinnedPub = getPinnedPub();
    const handoffObj = {
      d: creds.deviceId,
      k: creds.keyB64,
      b: creds.bearer,
      s: sid,
      p: portal,
    };
    if (pinnedPub) handoffObj.g = pinnedPub;
    const payload = JSON.stringify(handoffObj);
    const hash = "#mgy_handoff=" + b64UrlEncode(enc.encode(payload));
    window.location.replace(portal + "/?next=" + encodeURIComponent(buildCleanNextURL()) + hash);
    return true;
  }

  let portalRedirecting = false;
  if (isRelayOrigin()) {
    try {
      const qs = new URLSearchParams(window.location.search || "");
      if (qs.get("reauth") === "1") {
        if (isTrustedReauthReferrer(extractOfficialRelaySID())) {
          clearStoredCreds();
        }
        qs.delete("reauth");
        const cleanSearch = qs.toString() ? ("?" + qs.toString()) : "";
        try { history.replaceState(null, "", window.location.pathname + cleanSearch); } catch (_) {}
      } else if (!getStoredCreds()) {
        portalRedirecting = tryPortalSSO();
      } else {
        portalRedirecting = syncCredsToPortal(false);
      }
    } catch (_) {}
  }

  if ("serviceWorker" in navigator) {
    navigator.serviceWorker.addEventListener("controllerchange", () => {
      if (isRelayOrigin()) syncCredsToSW();
    });
    if (isRelayOrigin()) {
      syncCredsToSW();
    }
  }

  let autoHealPromise = null;
  function extractRelaySID() {
    const h = (window.location.hostname || "").toLowerCase();
    const m = /^r-([0-9a-f]{8})\./.exec(h);
    return m ? m[1] : "";
  }

  async function autoHealOnOffline() {
    if (!isRelayOrigin()) return false;
    const sid = extractOfficialRelaySID();
    if (!sid) return false;
    if (autoHealPromise) return autoHealPromise;
    autoHealPromise = (async () => {
      try {
        const curHost = (window.location.hostname || "").toLowerCase();
        let nodes = [];
        for (const ep of [
          "https://dispatcher.multigravity.app/api/relay/pool",
          "https://dispatcher.jiuge.space/api/relay/pool",
        ]) {
          try {
            const r = await nativeFetch(ep, { mode: "cors", credentials: "omit", cache: "no-store" });
            if (!r.ok) continue;
            const j = await r.json();
            if (j && Array.isArray(j.nodes) && j.nodes.length > 0) {
              nodes = j.nodes;
              break;
            }
          } catch (_) {}
        }
        const origins = [];
        const seen = new Set();
        for (const n of nodes) {
          if (!n || !n.host_template) continue;
          const h = String(n.host_template).replace("{sid}", sid).trim().toLowerCase();
          if (!h || h === curHost) continue;
          const safeOrigin = validateNextRelayURL("https://" + h, sid);
          if (!safeOrigin || seen.has(safeOrigin)) continue;
          seen.add(safeOrigin);
          origins.push(safeOrigin);
        }
        if (!origins.length) return false;
        const pinnedPub = getPinnedPub();
        const probe = async (origin) => {
          const ctrl = new AbortController();
          const timer = setTimeout(() => ctrl.abort(), 4000);
          try {
            const r = await nativeFetch(origin + "/healthz", {
              mode: "cors",
              credentials: "omit",
              cache: "no-store",
              signal: ctrl.signal,
            });
            if (!r.ok) throw new Error("status");
            const j = await r.json();
            if (!j || j.status !== "ok") throw new Error("not ok");
            const peerPub = typeof j.e2ee_pub === "string" ? j.e2ee_pub.trim() : "";
            if (pinnedPub && (!peerPub || !publicKeysEqual(peerPub, pinnedPub))) {
              throw new Error("pubkey_mismatch");
            }
            return { origin, peerPub };
          } finally {
            clearTimeout(timer);
          }
        };
        const liveResult = await Promise.any(origins.map(probe));
        const safeLiveOrigin = validateNextRelayURL(liveResult && liveResult.origin, sid);
        if (!safeLiveOrigin) return false;
        const creds = getStoredCreds();
        let portal = "";
        try { portal = (localStorage.getItem(LS_PORTAL) || "").trim(); } catch (_) {}
        const portalMatch = OFFICIAL_PORTAL_ORIGIN_RE.exec(portal);
        const safePortal = (portalMatch && portalMatch[1] === sid)
          ? portal
          : ("https://" + sid + ".multigravity.app");
        const targetURL = safeLiveOrigin + window.location.pathname + window.location.search;
        if (creds && creds.bearer) {
          if (pinnedPub && liveResult.peerPub && publicKeysEqual(liveResult.peerPub, pinnedPub)) {
            const payload = JSON.stringify({
              d: creds.deviceId,
              k: creds.keyB64,
              b: creds.bearer,
              s: sid,
              p: safePortal,
              g: pinnedPub,
            });
            const hash = "#mgy_handoff=" + b64UrlEncode(enc.encode(payload));
            window.location.replace(targetURL + hash);
            return true;
          }
          // Fail closed when gateway pubkey is not pinned: never forward E2EE credentials
          // in #mgy_handoff= directly to an unverified peer origin; bounce through portal.
          window.location.replace(safePortal + "/?next=" + encodeURIComponent(targetURL));
          return true;
        }
        window.location.replace(targetURL);
        return true;
      } catch (_) {
        return false;
      } finally {
        setTimeout(() => { autoHealPromise = null; }, 5000);
      }
    })();
    return autoHealPromise;
  }

  async function getActiveAesKey(keyB64) {
    if (cachedAesKey && cachedAesKeyB64 === keyB64) return cachedAesKey;
    const raw = b64DecodeFlexible(keyB64);
    if (raw.length !== 32) throw new Error("invalid e2ee key length");
    cachedAesKey = await importAesKey(raw);
    cachedAesKeyB64 = keyB64;
    return cachedAesKey;
  }

  async function fetchGatewayPubKey(expectedPubKey) {
    const expected = typeof expectedPubKey === "string" ? expectedPubKey.trim() : "";
    if (cachedGatewayPub) {
      if (!expected || publicKeysEqual(cachedGatewayPub, expected)) {
        return cachedGatewayPub;
      }
      // Re-fetch once on mismatch in case cached key is stale; never silently accept mismatch.
      cachedGatewayPub = null;
    }
    let fetchedPub = null;
    try {
      const resp = await nativeFetch("/healthz", { credentials: "omit", cache: "no-store" });
      observeCaps(resp);
      if (resp.ok) {
        const j = await resp.json();
        if (j && Array.isArray(j.e2ee_caps)) {
          j.e2ee_caps.forEach((c) => observeCapsFromHeader(String(c)));
        }
        applyHealthzE2EEPolicy(j);
        if (j && j.e2ee_pub) {
          fetchedPub = String(j.e2ee_pub).trim();
          cachedGatewayPub = fetchedPub;
        }
      }
    } catch (_) {}
    if (expected) {
      if (!fetchedPub) {
        throw makePubKeyPinError("Gateway E2EE public key missing from /healthz (pinned &pk= verification failed)");
      }
      if (!publicKeysEqual(fetchedPub, expected)) {
        throw makePubKeyPinError("Gateway E2EE public key mismatch: server key does not match pairing URI &pk=");
      }
    }
    return fetchedPub;
  }

  async function handleEncryptedPairFetch(options) {
    let expectedPubKey = typeof options?.expectedPubKey === "string" ? options.expectedPubKey.trim() : "";
    let plainBodyStr = typeof options?.body === "string" ? options.body : "{}";
    let parsedBody = null;
    try {
      parsedBody = JSON.parse(plainBodyStr);
      if (!expectedPubKey && parsedBody && typeof parsedBody.expected_e2ee_pub === "string") {
        expectedPubKey = parsedBody.expected_e2ee_pub.trim();
      }
    } catch (_) {}

    const gwPub = await fetchGatewayPubKey(expectedPubKey);
    if (!gwPub) {
      if (expectedPubKey) {
        throw makePubKeyPinError("Gateway E2EE public key missing (pinned &pk= verification failed)");
      }
      if (isRelayOrigin()) {
        throw new Error("Gateway E2EE public key unavailable on relay origin; refusing plaintext pairing");
      }
      return await nativeFetch("/api/v1/auth/pair", options);
    }

    const kp = await generateEphemeralKeyPair();
    const shared = await computeSharedSecret(kp.privateKey, gwPub);
    const pairKeyRaw = await hkdfSha256(
      shared,
      PAIR_SALT,
      enc.encode("pair:" + kp.publicKeyB64 + ":" + gwPub)
    );
    const pairAes = await importAesKey(pairKeyRaw);

    if (parsedBody && typeof parsedBody === "object") {
      delete parsedBody.expected_e2ee_pub;
      if (!parsedBody.e2ee_pub) parsedBody.e2ee_pub = kp.publicKeyB64;
      plainBodyStr = JSON.stringify(parsedBody);
    }

    const cipherFrame = await aesEncrypt(
      pairAes,
      enc.encode(plainBodyStr),
      pairFrameAad(kp.publicKeyB64, "c2s")
    );

    const outerResp = await nativeFetch("/api/v1/e2ee/pair", {
      method: "POST",
      credentials: "omit",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        client_pub: kp.publicKeyB64,
        ciphertext: b64StdEncode(cipherFrame),
      }),
    });

    if (!outerResp.ok) {
      return outerResp;
    }

    const outerJson = await outerResp.json();
    const respCipher = b64DecodeFlexible(outerJson.ciphertext || "");
    const wrappedPlain = await aesDecrypt(
      pairAes,
      respCipher,
      pairFrameAad(kp.publicKeyB64, "s2c")
    );
    const wrapped = JSON.parse(dec.decode(wrappedPlain));
    const status = wrapped.status || 200;
    const bodyObj = wrapped.body || {};

    if (status === 200 && bodyObj.device_id && bodyObj.e2ee_gateway_pub && bodyObj.e2ee_salt) {
      if (expectedPubKey && !publicKeysEqual(bodyObj.e2ee_gateway_pub, expectedPubKey)) {
        throw makePubKeyPinError("Gateway E2EE public key mismatch in pairing response (&pk= pin verification failed)");
      }
      const devShared = await computeSharedSecret(kp.privateKey, bodyObj.e2ee_gateway_pub);
      const saltBytes = b64DecodeFlexible(bodyObj.e2ee_salt);
      const devKeyRaw = await hkdfSha256(
        devShared,
        saltBytes,
        enc.encode("mgy-e2ee-device-v1:" + bodyObj.device_id)
      );
      saveStoredCreds(
        bodyObj.device_id,
        b64UrlEncode(devKeyRaw),
        bodyObj.device_token || "",
        bodyObj.e2ee_gateway_pub
      );
    }

    return new Response(JSON.stringify(bodyObj), {
      status,
      headers: { "Content-Type": "application/json; charset=utf-8" },
    });
  }

  async function e2eePair(payload, expectedPubKey) {
    const body = typeof payload === "string" ? payload : JSON.stringify(payload || {});
    return await handleEncryptedPairFetch({
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body,
      expectedPubKey: typeof expectedPubKey === "string" ? expectedPubKey.trim() : "",
    });
  }

