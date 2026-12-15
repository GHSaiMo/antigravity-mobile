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

  function isLocalHost(host) {
    const h = (host || "").toLowerCase();
    if (!h) return true;
    if (h === "localhost" || h === "127.0.0.1" || h === "::1" || h.endsWith(".local")) return true;
    if (h.startsWith("192.168.") || h.startsWith("10.") || h.startsWith("127.")) return true;
    if (h.startsWith("172.")) {
      const parts = h.split(".");
      const second = parseInt(parts[1] || "0", 10);
      if (second >= 16 && second <= 31) return true;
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
      true,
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
    const nonce = u8.slice(0, 12);
    const ct = u8.slice(12);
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
      try { client.clearReaper?.(); } catch (_) {}
      try { client.failAll?.(new TypeError("e2ee_credentials_cleared")); } catch (_) {}
      try { client.clearIdle?.(); } catch (_) {}
      const ws = client.sock;
      client.sock = null;
      client.sockPromise = null;
      if (ws) {
        try { ws.close(1000, "e2ee_logout"); } catch (_) {}
      }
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

  function isCrossRealmArrayBuffer(v) {
    return v instanceof ArrayBuffer || Object.prototype.toString.call(v) === "[object ArrayBuffer]";
  }

  function isCrossRealmBlob(v) {
    return (
      (typeof Blob !== "undefined" && v instanceof Blob) ||
      (v != null &&
        typeof v === "object" &&
        typeof v.arrayBuffer === "function" &&
        Object.prototype.toString.call(v) === "[object Blob]")
    );
  }

  function isCrossRealmURLSearchParams(v) {
    return (
      (typeof URLSearchParams !== "undefined" && v instanceof URLSearchParams) ||
      Object.prototype.toString.call(v) === "[object URLSearchParams]"
    );
  }

  async function serializeFetchBodyBytes(body) {
    if (body == null) return new Uint8Array(0);
    if (typeof body === "string") return enc.encode(body);
    if (isCrossRealmArrayBuffer(body)) return new Uint8Array(body);
    if (ArrayBuffer.isView(body)) {
      return new Uint8Array(body.buffer, body.byteOffset, body.byteLength);
    }
    if (isCrossRealmBlob(body)) {
      return new Uint8Array(await body.arrayBuffer());
    }
    if (isCrossRealmURLSearchParams(body)) {
      return enc.encode(body.toString());
    }
    if (typeof Response !== "undefined") {
      try {
        return new Uint8Array(await new Response(body).arrayBuffer());
      } catch (_) {}
    }
    return enc.encode(String(body));
  }

  async function normalizeFetchRequest(input, init) {
    const isReq = typeof Request !== "undefined" && input instanceof Request;
    const method = String((init && init.method) || (isReq && input.method) || "GET").toUpperCase();
    const hdrs = new Headers(isReq ? input.headers : undefined);
    if (init && init.headers) {
      new Headers(init.headers).forEach((v, k) => hdrs.set(k, v));
    }
    let bodyBytes = new Uint8Array(0);
    if (init && init.body !== undefined) {
      bodyBytes = await serializeFetchBodyBytes(init.body);
    } else if (isReq && method !== "GET" && method !== "HEAD") {
      try {
        bodyBytes = new Uint8Array(await input.clone().arrayBuffer());
      } catch (_) {}
    }
    const signal = (init && init.signal) || (isReq ? input.signal : undefined);
    const keepalive = Boolean((init && init.keepalive) || (isReq && input.keepalive));
    return { method, headers: hdrs, bodyBytes, signal, keepalive };
  }

  function readMgyLangCookie() {
    try {
      if (typeof document === "undefined" || typeof document.cookie !== "string" || !document.cookie) {
        return "";
      }
      const parts = document.cookie.split(";");
      for (let i = 0; i < parts.length; i++) {
        const part = parts[i].trim();
        if (!part.startsWith("mgy_lang=")) continue;
        const val = decodeURIComponent(part.slice("mgy_lang=".length).trim());
        if (/^[A-Za-z0-9_-]{1,24}$/.test(val)) return val;
      }
    } catch (_) {}
    return "";
  }

  function buildBrowserAcceptLanguage() {
    try {
      if (typeof navigator === "undefined") return "";
      const rawList = Array.isArray(navigator.languages) && navigator.languages.length > 0
        ? navigator.languages
        : (navigator.language ? [navigator.language] : []);
      const clean = [];
      for (let i = 0; i < rawList.length && clean.length < 6; i++) {
        const tag = String(rawList[i] || "").trim();
        if (!/^[A-Za-z0-9-]{2,24}$/.test(tag)) continue;
        if (clean.includes(tag)) continue;
        clean.push(tag);
      }
      if (clean.length === 0) return "";
      return clean
        .map((tag, idx) => (idx === 0 ? tag : `${tag};q=${Math.max(1, 10 - idx) / 10}`))
        .join(",");
    } catch (_) {
      return "";
    }
  }

  function attachLocaleHeaders(headersObj) {
    if (!headersObj || typeof headersObj !== "object") return;
    let cookieKey = null;
    let hasAcceptLang = false;
    for (const k of Object.keys(headersObj)) {
      const lk = k.toLowerCase();
      if (lk === "cookie") cookieKey = k;
      else if (lk === "accept-language") hasAcceptLang = true;
    }
    const mgyLang = readMgyLangCookie();
    if (mgyLang) {
      if (!cookieKey) {
        headersObj["Cookie"] = "mgy_lang=" + mgyLang;
      } else if (!/(?:^|;\s*)mgy_lang=/.test(String(headersObj[cookieKey] || ""))) {
        headersObj[cookieKey] = String(headersObj[cookieKey]).replace(/;\s*$/, "") + "; mgy_lang=" + mgyLang;
      }
    }
    if (!hasAcceptLang) {
      const al = buildBrowserAcceptLanguage();
      if (al) headersObj["Accept-Language"] = al;
    }
  }

  async function executeEncryptedRPC(parsedUrl, reqNorm, creds, retriedClockSkew) {
    const method = reqNorm.method || "GET";
    const pathWithQuery = (parsedUrl.pathname || "/") + (parsedUrl.search || "");
    const headersObj = {};
    let hasAuth = false;
    if (reqNorm.headers) {
      reqNorm.headers.forEach((v, k) => {
        if (k.toLowerCase() === "accept-encoding") return;
        if (k.toLowerCase() === "authorization") hasAuth = true;
        headersObj[k] = v;
      });
    }
    if (!hasAuth && creds.bearer) {
      headersObj["Authorization"] = "Bearer " + creds.bearer;
    }
    attachLocaleHeaders(headersObj);

    const bodyBytes = reqNorm.bodyBytes && ArrayBuffer.isView(reqNorm.bodyBytes)
      ? new Uint8Array(reqNorm.bodyBytes.buffer, reqNorm.bodyBytes.byteOffset, reqNorm.bodyBytes.byteLength)
      : new Uint8Array(0);
    let plainReqBytes;
    if (serverCaps.has(CAP_REQ_BIN2) || bodyBytes.length > 1024 * 1024) {
      const metaBytes = enc.encode(
        JSON.stringify({
          m: method,
          p: pathWithQuery,
          h: headersObj,
          ts: adjustedTimestampMs(),
          id: generateRequestId(),
        })
      );
      const unpacked = new Uint8Array(4 + metaBytes.length + bodyBytes.length);
      new DataView(unpacked.buffer).setUint32(0, metaBytes.length, false);
      unpacked.set(metaBytes, 4);
      if (bodyBytes.length > 0) unpacked.set(bodyBytes, 4 + metaBytes.length);

      let compressed = null;
      if (SUPPORTS_COMPRESS_DEFLATE_RAW && isCompressibleRequestPayload(headersObj, bodyBytes)) {
        try {
          const flated = await deflateRawBytes(unpacked);
          if (flated && flated.length > 0 && flated.length < unpacked.length) {
            compressed = flated;
          }
        } catch (_) {}
      }
      if (compressed) {
        plainReqBytes = new Uint8Array(1 + compressed.length);
        plainReqBytes[0] = 0x02; // FrameTypeBinFlate
        plainReqBytes.set(compressed, 1);
      } else {
        plainReqBytes = new Uint8Array(1 + unpacked.length);
        plainReqBytes[0] = 0x01; // FrameTypeBinRaw
        plainReqBytes.set(unpacked, 1);
      }
    } else {
      const inner = {
        m: method,
        p: pathWithQuery,
        h: headersObj,
        ts: adjustedTimestampMs(),
        id: generateRequestId(),
      };
      if (bodyBytes.length > 0) inner.b = b64StdEncode(bodyBytes);
      plainReqBytes = enc.encode(JSON.stringify(inner));
    }

    const aesKey = await getActiveAesKey(creds.keyB64);
    const encPayload = await aesEncrypt(aesKey, plainReqBytes, frameAad(creds.deviceId, "c2s"));

    const outerFetchInit = {
      method: "POST",
      credentials: "omit",
      headers: {
        "Content-Type": "application/octet-stream",
        [HEADER_DEVICE_ID]: creds.deviceId,
        [HEADER_ACCEPT_ENC]: SUPPORTS_DEFLATE_RAW ? "bin2,flate" : "bin2",
      },
      body: encPayload,
      signal: reqNorm.signal,
    };
    if (reqNorm.keepalive && encPayload.byteLength < 60 * 1024) {
      outerFetchInit.keepalive = true;
    }
    const outerResp = await nativeFetch("/api/v1/e2ee/rpc", outerFetchInit);

    observeCaps(outerResp);
    if (outerResp.status !== 200) {
      if (outerResp.status === 503) {
        try {
          const errJson = await outerResp.clone().json();
          if (errJson && errJson.error === "gateway_offline") {
            autoHealOnOffline();
          }
        } catch (_) {}
      }
      if (outerResp.status === 401) {
        if (!retriedClockSkew) {
          try {
            const errJson = await outerResp.clone().json();
            if (
              errJson &&
              errJson.error === "e2ee_replay_clock_skew" &&
              typeof errJson.server_ts_ms === "number" &&
              errJson.server_ts_ms > 0
            ) {
              clockOffsetMs = errJson.server_ts_ms - Date.now();
              return await executeEncryptedRPC(parsedUrl, reqNorm, creds, true);
            }
          } catch (_) {}
        }
        const curCreds = getStoredCreds();
        if (curCreds && curCreds.deviceId === creds.deviceId && curCreds.keyB64 === creds.keyB64) {
          clearStoredCreds();
        }
      }
      return outerResp;
    }

    const encRespBytes = new Uint8Array(await outerResp.arrayBuffer());
    const plainBytes = await aesDecrypt(aesKey, encRespBytes, frameAad(creds.deviceId, "s2c"));
    let status = 200;
    let decodedHeaders = null;
    let respBody = null;

    if (plainBytes.length > 0 && (plainBytes[0] === 0x01 || plainBytes[0] === 0x02)) {
      const unpacked =
        plainBytes[0] === 0x02 ? await inflateRawBytes(plainBytes.subarray(1)) : plainBytes.subarray(1);
      if (unpacked.byteLength < 4) {
        throw new Error("Truncated E2EE binary response envelope");
      }
      const dv = new DataView(unpacked.buffer, unpacked.byteOffset, unpacked.byteLength);
      const metaLen = dv.getUint32(0, false);
      if (metaLen > unpacked.byteLength - 4) {
        throw new Error("Malformed E2EE binary response length");
      }
      const meta = JSON.parse(dec.decode(unpacked.subarray(4, 4 + metaLen)));
      status = meta.s || 200;
      decodedHeaders = meta.h || null;
      const bodySlice = unpacked.subarray(4 + metaLen);
      respBody = bodySlice.length > 0 ? bodySlice : null;
    } else {
      const decoded = JSON.parse(dec.decode(plainBytes));
      status = decoded.s || 200;
      decodedHeaders = decoded.h || null;
      respBody = decoded.b ? b64DecodeFlexible(decoded.b) : null;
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
          // Legacy gateways (<= v1.3.2) emitted unescaped UTF-8 inside Content-Disposition
          // filename="...". Fetch Headers.set throws TypeError on code points > 0xFF; sanitize
          // non-ASCII/control characters so filename*=UTF-8''... is preserved instead of dropped.
          try {
            const safeAscii = valStr
              .replace(/[\r\n\u0000]/g, "")
              .replace(/[^\x20-\x7e\t]/g, "_");
            if (safeAscii) respHeaders.set(k, safeAscii);
          } catch (_) {}
        }
      }
    }
    if (status === 401) {
      const innerPath = parsedUrl?.pathname || "";
      const isUpstreamSubroute =
        /^\/(?:(?:api\/)?(?:exa\.(?:language_server_pb|browser_viewer_pb|remoting)\.|product\.v1\.)|gateway\/(?:plugins|mcp|oauth|marketplace|desktop|self|sidecar-ui)(?:\/|$)|api\/v1\/cockpit(?:\/|$))/.test(innerPath);
      let isExplicitGatewayAuthHdr = false;
      let isGatewayAuthReject = false;
      const authErrHdr = (respHeaders.get("X-Mgy-Auth-Error") || respHeaders.get("X-Mgy-Error") || "").trim();
      if (authErrHdr && /^(?:unauthorized|invalid_auth|invalid_token|revoked|missing_token)/i.test(authErrHdr)) {
        isExplicitGatewayAuthHdr = true;
      } else if (!isUpstreamSubroute && respBody && respBody.length > 0 && respBody.length <= 2048) {
        try {
          const errJson = JSON.parse(dec.decode(respBody));
          const errStr = typeof errJson?.error === "string" ? errJson.error.trim().toLowerCase() : "";
          if (
            errStr === "unauthorized" ||
            errStr === "unauthorized: missing authentication token" ||
            errStr === "unauthorized: missing token" ||
            errStr === "unauthorized: invalid token" ||
            errStr === "unauthorized: invalid or revoked token" ||
            errStr === "unauthorized: revoked token" ||
            errStr === "invalid_auth"
          ) {
            isGatewayAuthReject = true;
          }
        } catch (_) {}
      }
      if (isExplicitGatewayAuthHdr || (isGatewayAuthReject && !isUpstreamSubroute)) {
        const curCreds = getStoredCreds();
        if (curCreds && curCreds.deviceId === creds.deviceId && curCreds.keyB64 === creds.keyB64) {
          clearStoredCreds();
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
      reqNorm.method === "HEAD";
    return new Response(isNullBody ? null : respBody, {
      status: numericStatus,
      headers: respHeaders,
    });
  }

  function shouldBypassPath(pathname) {
    if (!pathname) return true;
    if (pathname === "/healthz" || pathname.startsWith("/api/v1/e2ee/")) return true;
    if (
      pathname === "/" ||
      pathname === "/index.html" ||
      pathname === "/style.css" ||
      pathname === "/sw.js" ||
      pathname === "/favicon.ico" ||
      pathname === "/mermaid.min.js" ||
      pathname === "/main.js" ||
      pathname === "/jetbox.css" ||
      pathname === "/compiled_tailwind.css" ||
      pathname === "/prism_bundle.js" ||
      pathname === "/diff_worker.js" ||
      pathname === "/audio_processor.js" ||
      pathname === "/icon.png" ||
      pathname === "/gateway/desktop-bundle.js" ||
      pathname.startsWith("/js/") ||
      pathname.startsWith("/mgy-i18n/") ||
      pathname.startsWith("/i18n/") ||
      pathname.startsWith("/icons/") ||
      pathname.startsWith("/symbols-icons/") ||
      pathname.startsWith("/manifest")
    ) {
      return true;
    }
    return false;
  }

  // Wrap window.fetch transparently
  window.fetch = async function (input, init) {
    const rawUrl = typeof input === "string" ? input : input && input.url ? input.url : "";
    let parsedUrl = null;
    try {
      parsedUrl = new URL(rawUrl, window.location.origin);
    } catch (_) {
      return nativeFetch(input, init);
    }

    if (parsedUrl.origin !== window.location.origin || shouldBypassPath(parsedUrl.pathname)) {
      const bypassResp = await nativeFetch(input, init);
      if (parsedUrl.origin === window.location.origin && parsedUrl.pathname === "/healthz") {
        observeCaps(bypassResp);
        if (bypassResp && bypassResp.ok && typeof bypassResp.clone === "function") {
          bypassResp.clone().json().then((j) => {
            applyHealthzE2EEPolicy(j);
          }).catch(() => {});
        }
      }
      return bypassResp;
    }

    // Clear E2EE creds on logout/unpair
    if (parsedUrl.pathname === "/api/v1/auth/logout" || parsedUrl.pathname === "/api/v1/auth/unpair") {
      const creds = getStoredCreds();
      if (isRelayOrigin()) {
        if (creds) {
          try {
            const reqNorm = await normalizeFetchRequest(input, init);
            return await executeEncryptedRPC(parsedUrl, reqNorm, creds);
          } finally {
            clearStoredCreds();
          }
        }
        clearStoredCreds();
        return new Response(JSON.stringify({ status: "ok" }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      clearStoredCreds();
      return nativeFetch(input, init);
    }

    // Encrypted pairing on relay origins, or pinned &pk= verification on any HTTPS origin
    if (parsedUrl.pathname === "/api/v1/auth/pair") {
      if (isRelayOrigin()) {
        const reqNorm = await normalizeFetchRequest(input, init);
        const bodyStr = reqNorm.bodyBytes.length > 0 ? dec.decode(reqNorm.bodyBytes) : "{}";
        return await handleEncryptedPairFetch({ ...(init || {}), body: bodyStr });
      }
      const reqNorm = await normalizeFetchRequest(input, init);
      const bodyStr = reqNorm.bodyBytes.length > 0 ? dec.decode(reqNorm.bodyBytes) : "";
      if (bodyStr) {
        let parsedBody = null;
        try { parsedBody = JSON.parse(bodyStr); } catch (_) {}
        if (parsedBody && typeof parsedBody.expected_e2ee_pub === "string" && parsedBody.expected_e2ee_pub.trim()) {
          const expectedPk = parsedBody.expected_e2ee_pub.trim();
          await fetchGatewayPubKey(expectedPk);
          delete parsedBody.expected_e2ee_pub;
          const cleanBody = JSON.stringify(parsedBody);
          const resp = await nativeFetch(input, { ...(init || {}), body: cleanBody });
          if (resp.status === 426 && await isE2EERequired426Response(resp)) {
            setForceE2EEOrigin(true);
            return await handleEncryptedPairFetch({ ...(init || {}), body: cleanBody, expectedPubKey: expectedPk });
          }
          return resp;
        }
      }
    }

    const creds = getStoredCreds();
    if (isRelayOrigin()) {
      if (creds) {
        const reqNorm = await normalizeFetchRequest(input, init);
        return await executeEncryptedRPC(parsedUrl, reqNorm, creds);
      }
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

    const isReqObj = typeof Request !== "undefined" && input instanceof Request;
    let clonedReqFor426 = null;
    if (isReqObj) {
      try { clonedReqFor426 = input.clone(); } catch (_) {}
    }

    const resp = await nativeFetch(input, init);
    if (resp.status === 426 && await isE2EERequired426Response(resp)) {
      setForceE2EEOrigin(true);
      if (parsedUrl.pathname === "/api/v1/auth/pair") {
        const reqNorm = await normalizeFetchRequest(clonedReqFor426 || input, init);
        const bodyStr = reqNorm.bodyBytes.length > 0 ? dec.decode(reqNorm.bodyBytes) : "{}";
        return await handleEncryptedPairFetch({ ...(init || {}), body: bodyStr });
      }
      if (creds) {
        const reqNorm = await normalizeFetchRequest(clonedReqFor426 || input, init);
        return await executeEncryptedRPC(parsedUrl, reqNorm, creds);
      }
    }
    return resp;
  };

  // Transparent E2EE WebSocket wrapper for relay origins
  class E2EEWebSocket extends EventTarget {
    constructor(url, protocols) {
      super();
      this.url = url;
      this.protocol = "";
      this.extensions = "";
      this.bufferedAmount = 0;
      this.binaryType = "blob";
      this.readyState = NativeWebSocket.CONNECTING;
      this.onopen = null;
      this.onmessage = null;
      this.onerror = null;
      this.onclose = null;

      const parsed = new URL(url, window.location.href);
      const creds = getStoredCreds();
      const innerPath = (parsed.pathname || "/") + (parsed.search || "");
      const wsProto = parsed.protocol === "https:" || parsed.protocol === "wss:" ? "wss:" : "ws:";
      const outerUrl = `${wsProto}//${parsed.host}/api/v1/e2ee/ws?d=${encodeURIComponent(creds.deviceId)}`;

      this._creds = creds;
      this._aesPromise = getActiveAesKey(creds.keyB64);
      this._aesPromise.catch(() => {});
      this._pendingSends = [];
      this._useSeq = serverCaps.has(CAP_WS_SEQ1);
      this._c2sSeq = 0;
      this._s2cSeq = 0;
      this._sendChain = Promise.resolve();
      this._recvChain = Promise.resolve();
      this._raw = new NativeWebSocket(outerUrl);
      this._raw.binaryType = "arraybuffer";

      this._raw.addEventListener("open", () => {
        this._sendChain = this._sendChain.then(async () => {
          try {
            const aesKey = await this._aesPromise;
            this._useSeq = serverCaps.has(CAP_WS_SEQ1);
            const openHeaders = {};
            if (creds.bearer) openHeaders["Authorization"] = "Bearer " + creds.bearer;
            attachLocaleHeaders(openHeaders);
            if (protocols) {
              openHeaders["Sec-WebSocket-Protocol"] = Array.isArray(protocols)
                ? protocols.join(", ")
                : String(protocols);
            }
            const openFrame = {
              path: innerPath,
              headers: openHeaders,
              ts: adjustedTimestampMs(),
              id: generateRequestId(),
            };
            if (SUPPORTS_DEFLATE_RAW) openFrame.enc = "flate";
            if (this._useSeq) openFrame.seq = "v1";
            const frame0 = await aesEncrypt(
              aesKey,
              enc.encode(JSON.stringify(openFrame)),
              frameAad(creds.deviceId, "ws-open")
            );
            if (this.readyState >= NativeWebSocket.CLOSING) return;
            this._raw.send(frame0);
            this.readyState = NativeWebSocket.OPEN;
            while (this._pendingSends.length > 0) {
              const item = this._pendingSends.shift();
              this._sendEncrypted(item);
            }
            const ev = new Event("open");
            if (typeof this.onopen === "function") this.onopen(ev);
            this.dispatchEvent(ev);
          } catch (err) {
            if (this.readyState < NativeWebSocket.CLOSING) {
              this.close(1008, "e2ee_open_failed");
            }
          }
        });
      });

      this._raw.addEventListener("message", (ev) => {
        if (this.readyState >= NativeWebSocket.CLOSING) return;
        const rawData = ev.data;
        this._recvChain = this._recvChain.then(async () => {
          if (this.readyState >= NativeWebSocket.CLOSING) return;
          let seq = 0;
          try {
            const aesKey = await this._aesPromise;
            if (this.readyState >= NativeWebSocket.CLOSING) return;
            let buf;
            if (rawData instanceof ArrayBuffer) {
              buf = new Uint8Array(rawData);
            } else if (rawData instanceof Blob) {
              buf = new Uint8Array(await rawData.arrayBuffer());
            } else {
              return;
            }
            if (this.readyState >= NativeWebSocket.CLOSING) return;
            seq = this._s2cSeq++;
            const aad = this._useSeq
              ? frameSeqAad(creds.deviceId, "ws-s2c", seq)
              : frameAad(creds.deviceId, "ws-s2c");
            const plain = await aesDecrypt(aesKey, buf, aad);
            if (this.readyState >= NativeWebSocket.CLOSING) return;
            if (!plain || plain.length < 1) return;
            const headerByte = plain[0];
            const isCompressed = (headerByte & 0x80) !== 0;
            const msgType = headerByte & 0x7f;
            const rawPayload = plain.subarray(1);
            const payload = isCompressed ? await inflateRawBytes(rawPayload) : rawPayload;
            if (this.readyState >= NativeWebSocket.CLOSING) return;
            let outData;
            if (msgType === 1) {
              outData = dec.decode(payload);
            } else if (this.binaryType === "arraybuffer") {
              outData = payload.buffer.slice(payload.byteOffset, payload.byteOffset + payload.byteLength);
            } else {
              outData = new Blob([payload]);
            }
            const msgEv = new MessageEvent("message", { data: outData });
            if (typeof this.onmessage === "function") this.onmessage(msgEv);
            this.dispatchEvent(msgEv);
          } catch (_) {
            if (this.readyState >= NativeWebSocket.CLOSING) return;
            if (this._useSeq && seq === 0) {
              serverCaps.delete(CAP_WS_SEQ1);
              persistServerCaps();
            }
            this.close(1008, "e2ee_decrypt_failed");
          }
        });
      });

      this._raw.addEventListener("error", (ev) => {
        if (typeof this.onerror === "function") this.onerror(ev);
        this.dispatchEvent(new Event("error"));
      });

      this._raw.addEventListener("close", (ev) => {
        if (ev && typeof ev.reason === "string" && ev.reason.startsWith("e2ee_replay_clock_skew:")) {
          const parsedTs = parseInt(ev.reason.slice("e2ee_replay_clock_skew:".length), 10);
          if (Number.isFinite(parsedTs) && parsedTs > 0) {
            clockOffsetMs = parsedTs - Date.now();
          }
        }
        this.readyState = NativeWebSocket.CLOSED;
        const closeEv = new CloseEvent("close", {
          code: ev.code,
          reason: ev.reason,
          wasClean: ev.wasClean,
        });
        if (typeof this.onclose === "function") this.onclose(closeEv);
        this.dispatchEvent(closeEv);
      });
    }

    send(data) {
      if (this.readyState >= NativeWebSocket.CLOSING) return;
      if (this.readyState !== NativeWebSocket.OPEN) {
        this._pendingSends.push(data);
        return;
      }
      this._sendEncrypted(data);
    }

    _sendEncrypted(data) {
      this._sendChain = this._sendChain.then(async () => {
        try {
          if (this.readyState >= NativeWebSocket.CLOSING || !this._raw || this._raw.readyState !== NativeWebSocket.OPEN) {
            return;
          }
          const aesKey = await this._aesPromise;
          let msgType = 1;
          let payload;
          if (typeof data === "string") {
            msgType = 1;
            payload = enc.encode(data);
          } else if (isCrossRealmArrayBuffer(data)) {
            msgType = 2;
            payload = new Uint8Array(data);
          } else if (ArrayBuffer.isView(data)) {
            msgType = 2;
            payload = new Uint8Array(data.buffer, data.byteOffset, data.byteLength);
          } else if (isCrossRealmBlob(data)) {
            msgType = 2;
            payload = new Uint8Array(await data.arrayBuffer());
          } else {
            msgType = 1;
            payload = enc.encode(String(data));
          }
          const buf = new Uint8Array(1 + payload.length);
          buf[0] = msgType;
          buf.set(payload, 1);
          const seq = this._c2sSeq;
          const aad = this._useSeq
            ? frameSeqAad(this._creds.deviceId, "ws-c2s", seq)
            : frameAad(this._creds.deviceId, "ws-c2s");
          const frame = await aesEncrypt(aesKey, buf, aad);
          if (this.readyState >= NativeWebSocket.CLOSING || !this._raw || this._raw.readyState !== NativeWebSocket.OPEN) {
            return;
          }
          this._c2sSeq = seq + 1;
          this._raw.send(frame);
        } catch (_) {
          try {
            if (this._raw && this._raw.readyState === NativeWebSocket.OPEN) {
              this._raw.close(1011, "e2ee_send_failed");
            }
          } catch (__) {}
        }
      });
    }

    close(code, reason) {
      if (this.readyState >= NativeWebSocket.CLOSING) return;
      this.readyState = NativeWebSocket.CLOSING;
      this._pendingSends.length = 0;
      try {
        this._raw.close(code, reason);
      } catch (_) {}
    }
  }

  E2EEWebSocket.CONNECTING = NativeWebSocket.CONNECTING;
  E2EEWebSocket.OPEN = NativeWebSocket.OPEN;
  E2EEWebSocket.CLOSING = NativeWebSocket.CLOSING;
  E2EEWebSocket.CLOSED = NativeWebSocket.CLOSED;

  class FailClosedE2EEWebSocket extends EventTarget {
    constructor(url) {
      super();
      this.url = String(url || "");
      this.readyState = NativeWebSocket.CLOSED;
      this.bufferedAmount = 0;
      this.extensions = "";
      this.protocol = "";
      this.binaryType = "blob";
      this.onopen = null;
      this.onmessage = null;
      this.onerror = null;
      this.onclose = null;
      const fireClose = () => {
        try {
          const errEv = new Event("error");
          if (typeof this.onerror === "function") this.onerror(errEv);
          this.dispatchEvent(errEv);
        } catch (_) {}
        try {
          const closeEv = typeof CloseEvent === "function"
            ? new CloseEvent("close", { code: 4401, reason: "e2ee_unauthenticated", wasClean: false })
            : Object.assign(new Event("close"), { code: 4401, reason: "e2ee_unauthenticated", wasClean: false });
          if (typeof this.onclose === "function") this.onclose(closeEv);
          this.dispatchEvent(closeEv);
        } catch (_) {}
      };
      if (typeof setTimeout === "function") {
        setTimeout(fireClose, 0);
      } else {
        Promise.resolve().then(fireClose);
      }
    }
    send() {}
    close() {}
  }

  window.WebSocket = function (url, protocols) {
    let parsed = null;
    try {
      parsed = new URL(url, window.location.href);
    } catch (_) {}
    if (
      parsed &&
      parsed.host === window.location.host &&
      !parsed.pathname.startsWith("/api/v1/e2ee/") &&
      isRelayOrigin()
    ) {
      const creds = getStoredCreds();
      if (creds) {
        return new E2EEWebSocket(url, protocols);
      }
      return new FailClosedE2EEWebSocket(url);
    }
    return protocols !== undefined ? new NativeWebSocket(url, protocols) : new NativeWebSocket(url);
  };
  window.WebSocket.CONNECTING = NativeWebSocket.CONNECTING;
  window.WebSocket.OPEN = NativeWebSocket.OPEN;
  window.WebSocket.CLOSING = NativeWebSocket.CLOSING;
  window.WebSocket.CLOSED = NativeWebSocket.CLOSED;
  window.WebSocket.prototype = NativeWebSocket.prototype;

  // Dedicated lazy /gateway/rpc-mux client & WHATWG EventSource bridge for Sidecar UI SSE streams
  // over E2EE relay origins. Uses its own WebSocket per Hub node key (zero extra connections when
  // unused) so Sidecar SSE traffic is physically isolated from Desktop Workbench's AI ConnectRPC
  // mux WebSocket and works uniformly across both Desktop Workbench (/) and Mobile PWA sheets.
  const MUX_OPEN = 1;
  const MUX_CANCEL = 3;
  const MUX_HEAD = 4;
  const MUX_CHUNK = 5;
  const MUX_END = 6;
  const MUX_ERR = 7;
  const SIDECAR_UI_PREFIX = "/gateway/sidecar-ui/";
  const SIDECAR_MUX_IDLE_MS = 30000;
  const SIDECAR_REAP_INTERVAL_MS = 10000;
  const SIDECAR_MAX_REDIRECTS = 5;
  const SSE_DEFAULT_RETRY_MS = 3000;
  const SSE_MIN_RETRY_MS = 1000;
  const SSE_MAX_RETRY_MS = 60000;
  const SSE_MAX_BACKOFF_MS = 30000;
  const SIDECAR_ES_CONNECTING = 0;
  const SIDECAR_ES_OPEN = 1;
  const SIDECAR_ES_CLOSED = 2;

  function buildMuxFrame(type, id, payload) {
    const body = payload || new Uint8Array(0);
    const out = new Uint8Array(5 + body.length);
    out[0] = type;
    new DataView(out.buffer).setUint32(1, id >>> 0, false);
    if (body.length > 0) out.set(body, 5);
    return out;
  }

  function makeAbortError() {
    if (typeof DOMException === "function") {
      return new DOMException("The operation was aborted.", "AbortError");
    }
    const err = new Error("The operation was aborted.");
    err.name = "AbortError";
    return err;
  }

  function normalizeSidecarStreamTarget(rawUrl) {
    const parsed = new URL(String(rawUrl || ""), window.location.href);
    if (parsed.origin !== window.location.origin) {
      throw new TypeError("sidecar stream must be same-origin");
    }
    const rawPath = parsed.pathname || "/";
    if (
      !rawPath.startsWith(SIDECAR_UI_PREFIX) ||
      rawPath.length <= SIDECAR_UI_PREFIX.length ||
      rawPath.includes("//") ||
      rawPath.includes("\\")
    ) {
      throw new TypeError("sidecar stream path not allowed");
    }
    const lowerPath = rawPath.toLowerCase();
    if (
      lowerPath.includes("%2e") ||
      lowerPath.includes("%2f") ||
      lowerPath.includes("%5c") ||
      lowerPath.includes("%00")
    ) {
      throw new TypeError("sidecar stream path not allowed");
    }
    const segments = rawPath.split("/");
    for (let i = 0; i < segments.length; i++) {
      if (segments[i] === "..") {
        throw new TypeError("sidecar stream path not allowed");
      }
    }

    const cleanParams = new URLSearchParams(parsed.search || "");
    let nodeKey = String(cleanParams.get("mgy_node") || "").trim();
    if (nodeKey) {
      cleanParams.delete("mgy_node");
    } else {
      try {
        const pageParams = new URLSearchParams(window.location.search || "");
        nodeKey = String(pageParams.get("mgy_node") || "").trim();
      } catch (_) {}
    }
    const qs = cleanParams.toString();
    return {
      pathWithQuery: rawPath + (qs ? "?" + qs : ""),
      nodeKey,
      fullHref: parsed.href,
    };
  }

  function normalizeSidecarStreamHeaders(rawHeaders) {
    const out = {};
    const keyMap = {};
    function add(k, v) {
      const ks = String(k || "").trim();
      if (!ks) return;
      const lk = ks.toLowerCase();
      if (
        lk === "host" ||
        lk === "cookie" ||
        lk === "authorization" ||
        lk === "accept-encoding" ||
        lk === "content-length" ||
        lk === "connection" ||
        lk === "upgrade" ||
        lk === "x-sidecar-token" ||
        lk.startsWith("x-mgy-") ||
        lk.startsWith("x-antigravity-") ||
        lk.startsWith("x-forwarded-") ||
        lk.startsWith("cf-")
      ) {
        return;
      }
      const vs = String(v);
      if (Object.prototype.hasOwnProperty.call(keyMap, lk)) {
        out[keyMap[lk]] = out[keyMap[lk]] + ", " + vs;
      } else {
        keyMap[lk] = ks;
        out[ks] = vs;
      }
    }
    if (!rawHeaders) return out;
    if (Array.isArray(rawHeaders)) {
      for (let i = 0; i < rawHeaders.length; i++) {
        if (rawHeaders[i] && rawHeaders[i].length >= 2) add(rawHeaders[i][0], rawHeaders[i][1]);
      }
      return out;
    }
    if (typeof rawHeaders.forEach === "function") {
      try {
        rawHeaders.forEach((v, k) => add(k, v));
        return out;
      } catch (_) {}
    }
    if (typeof rawHeaders === "object") {
      const keys = Object.keys(rawHeaders);
      for (let i = 0; i < keys.length; i++) {
        add(keys[i], rawHeaders[keys[i]]);
      }
    }
    return out;
  }

  function buildMuxResponseHeaders(rawHeaders) {
    const respHeaders = new Headers();
    if (rawHeaders && typeof rawHeaders === "object") {
      for (const [k, v] of Object.entries(rawHeaders)) {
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
          } catch (__) {}
        }
      }
    }
    return respHeaders;
  }

  function captureOwnerDoc(ownerWin) {
    if (!ownerWin || ownerWin === window) return null;
    try {
      return ownerWin.document || null;
    } catch (_) {
      return null;
    }
  }

  function isOwnerWindowGone(ownerWin, ownerDoc) {
    if (!ownerWin || ownerWin === window) return false;
    try {
      if (ownerWin.closed === true) return true;
      const fe = ownerWin.frameElement;
      if (fe && fe.isConnected === false) return true;
      if (ownerDoc && ownerWin.document !== ownerDoc) return true;
    } catch (_) {
      return true;
    }
    return false;
  }

  function getSidecarMuxClient(nodeKey) {
    const key = String(nodeKey || "");
    let client = sidecarMuxClients.get(key);
    if (client) return client;

    client = {
      nodeKey: key,
      sock: null,
      sockPromise: null,
      nextId: 1,
      streams: new Map(),
      idleTimer: null,
      reapTimer: null,
      clearIdle() {
        if (this.idleTimer !== null) {
          clearTimeout(this.idleTimer);
          this.idleTimer = null;
        }
      },
      clearReaper() {
        if (this.reapTimer !== null) {
          clearTimeout(this.reapTimer);
          this.reapTimer = null;
        }
      },
      scheduleIdleClose() {
        this.clearIdle();
        if (this.streams.size > 0) return;
        this.clearReaper();
        this.idleTimer = setTimeout(() => {
          this.idleTimer = null;
          if (this.streams.size > 0) return;
          const ws = this.sock;
          this.sock = null;
          this.sockPromise = null;
          if (ws) {
            try { ws.close(1000, "sidecar_mux_idle"); } catch (_) {}
          }
          if (sidecarMuxClients.get(this.nodeKey) === this) {
            sidecarMuxClients.delete(this.nodeKey);
          }
        }, SIDECAR_MUX_IDLE_MS);
      },
      ensureReaper() {
        if (this.reapTimer !== null || this.streams.size === 0) return;
        const tick = () => {
          this.reapTimer = null;
          if (this.streams.size === 0) return;
          const toCancel = [];
          this.streams.forEach((entry) => {
            if (entry && typeof entry.isGone === "function" && entry.isGone()) {
              toCancel.push(entry);
            }
          });
          for (let i = 0; i < toCancel.length; i++) {
            try { toCancel[i].cancel(); } catch (_) {}
          }
          if (this.streams.size > 0) {
            this.reapTimer = setTimeout(tick, SIDECAR_REAP_INTERVAL_MS);
          }
        };
        this.reapTimer = setTimeout(tick, SIDECAR_REAP_INTERVAL_MS);
      },
      removeStream(id) {
        this.streams.delete(id);
        if (this.streams.size === 0) {
          this.scheduleIdleClose();
        }
      },
      failAll(err) {
        const entries = Array.from(this.streams.values());
        this.streams.clear();
        this.clearReaper();
        for (let i = 0; i < entries.length; i++) {
          try { entries[i].fail(err); } catch (_) {}
        }
        this.scheduleIdleClose();
      },
      connect() {
        this.clearIdle();
        if (this.sock && this.sock.readyState === NativeWebSocket.OPEN) {
          return Promise.resolve(this.sock);
        }
        if (this.sockPromise) return this.sockPromise;
        const p = new Promise((resolve, reject) => {
          let opened = false;
          const proto = window.location.protocol === "https:" ? "wss://" : "ws://";
          const qs = this.nodeKey ? ("?mgy_node=" + encodeURIComponent(this.nodeKey)) : "";
          const ws = new window.WebSocket(proto + window.location.host + "/gateway/rpc-mux" + qs);
          ws.binaryType = "arraybuffer";
          ws.onopen = () => {
            opened = true;
            this.sock = ws;
            if (this.sockPromise === p) this.sockPromise = null;
            resolve(ws);
          };
          ws.onmessage = (ev) => {
            let buf;
            if (ev.data instanceof ArrayBuffer || isCrossRealmArrayBuffer(ev.data)) {
              buf = new Uint8Array(ev.data);
            } else if (ArrayBuffer.isView(ev.data)) {
              buf = new Uint8Array(ev.data.buffer, ev.data.byteOffset, ev.data.byteLength);
            } else {
              return;
            }
            if (buf.length < 5) return;
            const type = buf[0];
            const id = new DataView(buf.buffer, buf.byteOffset).getUint32(1, false);
            const entry = this.streams.get(id);
            if (!entry) return;
            const payload = buf.subarray(5);
            if (type === MUX_HEAD) {
              try {
                entry.head(JSON.parse(dec.decode(payload)));
              } catch (parseErr) {
                this.removeStream(id);
                entry.fail(parseErr);
              }
            } else if (type === MUX_CHUNK) {
              if (entry.isGone()) {
                entry.cancel();
                return;
              }
              entry.chunk(payload.slice());
            } else if (type === MUX_END) {
              this.removeStream(id);
              entry.end();
            } else if (type === MUX_ERR) {
              this.removeStream(id);
              const msg = dec.decode(payload) || "sidecar stream error";
              const err = new TypeError(msg);
              if (
                msg === "path not allowed" ||
                msg === "method not allowed" ||
                msg === "cross-node sidecar stream not allowed" ||
                msg === "device revoked"
              ) {
                err.mgyMuxUnsupported = true;
              }
              entry.fail(err);
            }
          };
          ws.onerror = () => {
            if (!opened) {
              if (this.sockPromise === p) this.sockPromise = null;
              reject(new TypeError("sidecar rpc-mux unavailable"));
            }
          };
          ws.onclose = () => {
            if (this.sock === ws) this.sock = null;
            if (this.sockPromise === p) this.sockPromise = null;
            if (!opened) {
              reject(new TypeError("sidecar rpc-mux closed"));
              return;
            }
            this.failAll(new TypeError("sidecar rpc-mux network error"));
          };
        });
        this.sockPromise = p;
        p.catch(() => {
          if (this.sockPromise === p) this.sockPromise = null;
        });
        return p;
      },
    };
    sidecarMuxClients.set(key, client);
    return client;
  }

  async function openSidecarMuxOnce(target, headersObj, signal, ownerWindow) {
    const ownerDoc = captureOwnerDoc(ownerWindow);
    if (isOwnerWindowGone(ownerWindow, ownerDoc)) {
      throw makeAbortError();
    }
    if (signal && signal.aborted) {
      throw makeAbortError();
    }
    const client = getSidecarMuxClient(target.nodeKey);
    const ws = await client.connect();
    if (isOwnerWindowGone(ownerWindow, ownerDoc) || (signal && signal.aborted)) {
      if (client.streams.size === 0) {
        client.scheduleIdleClose();
      }
      throw makeAbortError();
    }

    return await new Promise((resolve, reject) => {
      const id = client.nextId;
      client.nextId = client.nextId >= 0x7fffffff ? 1 : client.nextId + 1;
      let ctrl = null;
      let settled = false;
      let closed = false;

      const onPageHide = () => {
        cancelStream();
      };
      const cleanupListeners = () => {
        if (signal) {
          try { signal.removeEventListener("abort", onAbort); } catch (_) {}
        }
        if (ownerWindow && ownerWindow !== window && typeof ownerWindow.removeEventListener === "function") {
          try { ownerWindow.removeEventListener("pagehide", onPageHide); } catch (_) {}
          try { ownerWindow.removeEventListener("unload", onPageHide); } catch (_) {}
        }
      };

      const sendCancel = () => {
        try {
          if (ws.readyState === NativeWebSocket.OPEN) {
            ws.send(buildMuxFrame(MUX_CANCEL, id, new Uint8Array(0)));
          }
        } catch (_) {}
      };

      const cancelStream = () => {
        if (closed) return;
        closed = true;
        cleanupListeners();
        client.removeStream(id);
        sendCancel();
        const err = makeAbortError();
        if (!settled) {
          settled = true;
          reject(err);
        }
        if (ctrl) {
          try { ctrl.error(err); } catch (_) {}
        }
      };

      const onAbort = () => {
        cancelStream();
      };

      if (signal) {
        if (signal.aborted) {
          cancelStream();
          return;
        }
        signal.addEventListener("abort", onAbort, { once: true });
      }
      if (ownerWindow && ownerWindow !== window && typeof ownerWindow.addEventListener === "function") {
        try { ownerWindow.addEventListener("pagehide", onPageHide, { once: true }); } catch (_) {}
        try { ownerWindow.addEventListener("unload", onPageHide, { once: true }); } catch (_) {}
      }

      const bodyStream = new ReadableStream({
        start(c) {
          ctrl = c;
        },
        cancel() {
          if (!closed) {
            closed = true;
            cleanupListeners();
            client.removeStream(id);
            sendCancel();
          }
        },
      });

      const entry = {
        isGone() {
          return isOwnerWindowGone(ownerWindow, ownerDoc);
        },
        cancel() {
          cancelStream();
        },
        head(h) {
          if (closed || settled) return;
          const rawStatus = h && h.status !== undefined ? Number(h.status) : 200;
          if (!Number.isInteger(rawStatus) || rawStatus < 200 || rawStatus > 599) {
            client.removeStream(id);
            sendCancel();
            entry.fail(new RangeError("Invalid mux response status"));
            return;
          }
          const noBody = rawStatus === 204 || rawStatus === 205 || rawStatus === 304;
          const respHeaders = buildMuxResponseHeaders(h && h.headers);
          let responseObj;
          try {
            responseObj = new Response(noBody ? null : bodyStream, { status: rawStatus, headers: respHeaders });
          } catch (err) {
            client.removeStream(id);
            sendCancel();
            entry.fail(err);
            return;
          }
          settled = true;
          if (noBody) {
            closed = true;
            cleanupListeners();
            client.removeStream(id);
            try { ctrl.close(); } catch (_) {}
          }
          resolve(responseObj);
        },
        chunk(b) {
          if (closed) return;
          try { ctrl.enqueue(b); } catch (_) {}
        },
        end() {
          if (closed) return;
          closed = true;
          cleanupListeners();
          if (!settled) {
            settled = true;
            resolve(new Response(null, { status: 200 }));
          }
          try { ctrl.close(); } catch (_) {}
        },
        fail(err) {
          if (closed) return;
          closed = true;
          cleanupListeners();
          if (!settled) {
            settled = true;
            reject(err);
          }
          try { ctrl.error(err); } catch (_) {}
        },
      };

      client.streams.set(id, entry);
      client.ensureReaper();

      const metaBytes = enc.encode(
        JSON.stringify({
          method: "GET",
          path: target.pathWithQuery,
          headers: headersObj,
        })
      );
      const payload = new Uint8Array(4 + metaBytes.length);
      new DataView(payload.buffer).setUint32(0, metaBytes.length, false);
      payload.set(metaBytes, 4);
      try {
        ws.send(buildMuxFrame(MUX_OPEN, id, payload));
      } catch (sendErr) {
        closed = true;
        cleanupListeners();
        client.removeStream(id);
        reject(sendErr);
      }
    });
  }

  async function fetchSidecarStream(rawUrl, init, ownerWindow) {
    if (!isRelayOrigin() || !getStoredCreds()) {
      throw new TypeError("sidecar E2EE stream unavailable");
    }
    const method = String((init && init.method) || "GET").toUpperCase();
    if (method !== "GET") {
      throw new TypeError("sidecar stream only supports GET");
    }
    const headersObj = normalizeSidecarStreamHeaders(init && init.headers);
    const signal = (init && init.signal) || null;
    let currentUrl = String(rawUrl || "");

    for (let hop = 0; hop <= SIDECAR_MAX_REDIRECTS; hop++) {
      const target = normalizeSidecarStreamTarget(currentUrl);
      const resp = await openSidecarMuxOnce(target, headersObj, signal, ownerWindow);
      const isRedirect =
        resp.status === 301 ||
        resp.status === 302 ||
        resp.status === 303 ||
        resp.status === 307 ||
        resp.status === 308;
      if (!isRedirect) {
        return resp;
      }
      const loc = resp.headers.get("Location");
      if (resp.body && typeof resp.body.cancel === "function") {
        try { await resp.body.cancel(); } catch (_) {}
      }
      if (!loc || hop >= SIDECAR_MAX_REDIRECTS) {
        return resp;
      }
      const nextUrl = new URL(loc, target.fullHref);
      if (nextUrl.origin !== window.location.origin || !nextUrl.pathname.startsWith(SIDECAR_UI_PREFIX)) {
        throw new TypeError("sidecar stream redirect out of scope");
      }
      if (target.nodeKey && !nextUrl.searchParams.has("mgy_node")) {
        nextUrl.searchParams.set("mgy_node", target.nodeKey);
      }
      currentUrl = nextUrl.href;
    }
    throw new TypeError("too many sidecar stream redirects");
  }

  class SidecarEventSource extends EventTarget {
    constructor(rawUrl, options, ownerWindow) {
      super();
      const target = normalizeSidecarStreamTarget(rawUrl);
      this.url = target.fullHref;
      this.withCredentials = Boolean(options && options.withCredentials);
      this.readyState = SIDECAR_ES_CONNECTING;
      this.onopen = null;
      this.onmessage = null;
      this.onerror = null;
      this.CONNECTING = SIDECAR_ES_CONNECTING;
      this.OPEN = SIDECAR_ES_OPEN;
      this.CLOSED = SIDECAR_ES_CLOSED;

      this._ownerWindow = ownerWindow && ownerWindow !== window ? ownerWindow : null;
      this._ownerDoc = captureOwnerDoc(this._ownerWindow);
      this._lastEventId = "";
      this._retryMs = SSE_DEFAULT_RETRY_MS;
      this._failCount = 0;
      this._reconnectTimer = null;
      this._ac = null;
      this._reader = null;
      this._onOwnerUnload = () => {
        this.close();
      };
      if (this._ownerWindow && typeof this._ownerWindow.addEventListener === "function") {
        try { this._ownerWindow.addEventListener("pagehide", this._onOwnerUnload, { once: true }); } catch (_) {}
        try { this._ownerWindow.addEventListener("unload", this._onOwnerUnload, { once: true }); } catch (_) {}
      }
      this._connect();
    }

    _makeEvent(type) {
      const EventCtor = (this._ownerWindow && this._ownerWindow.Event) || Event;
      try {
        return new EventCtor(type);
      } catch (_) {
        return new Event(type);
      }
    }

    _makeMessageEvent(type, init) {
      const MsgCtor = (this._ownerWindow && this._ownerWindow.MessageEvent) || MessageEvent;
      try {
        return new MsgCtor(type, init);
      } catch (_) {
        return new MessageEvent(type, init);
      }
    }

    _fireSimple(type, propName) {
      const ev = this._makeEvent(type);
      const handler = this[propName];
      if (typeof handler === "function") {
        try { handler.call(this, ev); } catch (_) {}
      }
      try { this.dispatchEvent(ev); } catch (_) {}
    }

    _fireMessage(eventType, data, lastEventId) {
      const ev = this._makeMessageEvent(eventType, {
        data,
        origin: window.location.origin,
        lastEventId,
      });
      if (eventType === "message" && typeof this.onmessage === "function") {
        try { this.onmessage.call(this, ev); } catch (_) {}
      }
      try { this.dispatchEvent(ev); } catch (_) {}
    }

    _cleanupOwnerListeners() {
      if (this._ownerWindow && typeof this._ownerWindow.removeEventListener === "function") {
        try { this._ownerWindow.removeEventListener("pagehide", this._onOwnerUnload); } catch (_) {}
        try { this._ownerWindow.removeEventListener("unload", this._onOwnerUnload); } catch (_) {}
      }
    }

    _permanentFail() {
      if (this.readyState === SIDECAR_ES_CLOSED) return;
      this.close();
      this._fireSimple("error", "onerror");
    }

    _scheduleReconnect() {
      if (this.readyState === SIDECAR_ES_CLOSED) return;
      if (isOwnerWindowGone(this._ownerWindow, this._ownerDoc)) {
        this.close();
        return;
      }
      if (!isRelayOrigin() || !getStoredCreds()) {
        this._permanentFail();
        return;
      }
      this.readyState = SIDECAR_ES_CONNECTING;
      this._fireSimple("error", "onerror");
      if (this.readyState === SIDECAR_ES_CLOSED) return;

      const expDelay = this._failCount > 0
        ? Math.min(SSE_MAX_BACKOFF_MS, this._retryMs * Math.pow(2, Math.min(this._failCount - 1, 4)))
        : this._retryMs;
      const delay = Math.max(SSE_MIN_RETRY_MS, expDelay);
      if (this._reconnectTimer !== null) clearTimeout(this._reconnectTimer);
      this._reconnectTimer = setTimeout(() => {
        this._reconnectTimer = null;
        if (this.readyState !== SIDECAR_ES_CLOSED) {
          this._connect();
        }
      }, delay);
    }

    async _connect() {
      if (this.readyState === SIDECAR_ES_CLOSED) return;
      if (isOwnerWindowGone(this._ownerWindow, this._ownerDoc)) {
        this.close();
        return;
      }
      if (!isRelayOrigin() || !getStoredCreds()) {
        this._permanentFail();
        return;
      }
      const ac = typeof AbortController === "function" ? new AbortController() : null;
      this._ac = ac;
      const headers = {
        Accept: "text/event-stream",
        "Cache-Control": "no-cache",
      };
      if (this._lastEventId) {
        headers["Last-Event-ID"] = this._lastEventId;
      }
      try {
        const resp = await fetchSidecarStream(
          this.url,
          { method: "GET", headers, signal: ac ? ac.signal : undefined },
          this._ownerWindow
        );
        if (this.readyState === SIDECAR_ES_CLOSED) {
          if (resp && resp.body && typeof resp.body.cancel === "function") {
            resp.body.cancel().catch(() => {});
          }
          return;
        }
        const ct = String((resp && resp.headers && resp.headers.get("content-type")) || "")
          .split(";")[0]
          .trim()
          .toLowerCase();
        if (!resp || resp.status !== 200 || ct !== "text/event-stream" || !resp.body) {
          if (resp && resp.body && typeof resp.body.cancel === "function") {
            resp.body.cancel().catch(() => {});
          }
          this._permanentFail();
          return;
        }

        this._failCount = 0;
        this.readyState = SIDECAR_ES_OPEN;
        this._fireSimple("open", "onopen");
        if (this.readyState === SIDECAR_ES_CLOSED) {
          resp.body.cancel().catch(() => {});
          return;
        }

        const reader = resp.body.getReader();
        this._reader = reader;
        const streamDec = new TextDecoder("utf-8");
        let pendingText = "";
        let pendingCR = false;
        let sawStart = false;
        let eventName = "";
        let dataLines = [];
        let lastEventIdBuffer = this._lastEventId;

        const dispatchBufferedEvent = () => {
          this._lastEventId = lastEventIdBuffer;
          if (dataLines.length === 0) {
            eventName = "";
            return;
          }
          const evType = eventName || "message";
          const data = dataLines.join("\n");
          eventName = "";
          dataLines = [];
          this._fireMessage(evType, data, this._lastEventId);
        };

        const processLine = (line) => {
          if (this.readyState === SIDECAR_ES_CLOSED) return;
          if (line === "") {
            dispatchBufferedEvent();
            return;
          }
          if (line.charCodeAt(0) === 58) {
            return; // comment line starting with ':'
          }
          const colonIdx = line.indexOf(":");
          let field = line;
          let val = "";
          if (colonIdx >= 0) {
            field = line.slice(0, colonIdx);
            val = line.slice(colonIdx + 1);
            if (val.length > 0 && val.charCodeAt(0) === 32) {
              val = val.slice(1);
            }
          }
          if (field === "event") {
            eventName = val;
          } else if (field === "data") {
            dataLines.push(val);
          } else if (field === "id") {
            if (!val.includes("\0")) {
              lastEventIdBuffer = val;
            }
          } else if (field === "retry") {
            if (/^\d+$/.test(val)) {
              const parsed = parseInt(val, 10);
              if (Number.isFinite(parsed)) {
                this._retryMs = Math.max(SSE_MIN_RETRY_MS, Math.min(SSE_MAX_RETRY_MS, parsed));
              }
            }
          }
        };

        const feedText = (chunkText) => {
          if (!chunkText) return;
          let text = chunkText;
          if (!sawStart) {
            sawStart = true;
            if (text.charCodeAt(0) === 0xfeff) {
              text = text.slice(1);
            }
          }
          if (pendingCR) {
            pendingCR = false;
            if (text.length > 0 && text.charCodeAt(0) === 10) {
              text = text.slice(1);
            }
          }
          let start = 0;
          for (let i = 0; i < text.length; i++) {
            const ch = text.charCodeAt(i);
            if (ch === 10 || ch === 13) {
              const line = pendingText + text.slice(start, i);
              pendingText = "";
              processLine(line);
              if (this.readyState === SIDECAR_ES_CLOSED) return;
              if (ch === 13) {
                if (i + 1 < text.length) {
                  if (text.charCodeAt(i + 1) === 10) i++;
                } else {
                  pendingCR = true;
                }
              }
              start = i + 1;
            }
          }
          if (start < text.length) {
            pendingText += text.slice(start);
          }
        };

        while (this.readyState !== SIDECAR_ES_CLOSED) {
          const { done, value } = await reader.read();
          if (this.readyState === SIDECAR_ES_CLOSED) break;
          if (done) {
            const tail = streamDec.decode();
            if (tail) feedText(tail);
            break;
          }
          if (isOwnerWindowGone(this._ownerWindow, this._ownerDoc)) {
            this.close();
            return;
          }
          if (value && value.byteLength > 0) {
            feedText(streamDec.decode(value, { stream: true }));
          }
        }
        this._reader = null;
        if (this.readyState !== SIDECAR_ES_CLOSED) {
          this._scheduleReconnect();
        }
      } catch (err) {
        this._reader = null;
        if (this.readyState === SIDECAR_ES_CLOSED) return;
        if (err && err.mgyMuxUnsupported) {
          this._permanentFail();
          return;
        }
        this._failCount++;
        this._scheduleReconnect();
      }
    }

    close() {
      if (this.readyState === SIDECAR_ES_CLOSED) return;
      this.readyState = SIDECAR_ES_CLOSED;
      this._cleanupOwnerListeners();
      if (this._reconnectTimer !== null) {
        clearTimeout(this._reconnectTimer);
        this._reconnectTimer = null;
      }
      const ac = this._ac;
      this._ac = null;
      if (ac) {
        try { ac.abort(); } catch (_) {}
      }
      const reader = this._reader;
      this._reader = null;
      if (reader && typeof reader.cancel === "function") {
        try { reader.cancel().catch(() => {}); } catch (_) {}
      }
    }
  }

  SidecarEventSource.CONNECTING = SIDECAR_ES_CONNECTING;
  SidecarEventSource.OPEN = SIDECAR_ES_OPEN;
  SidecarEventSource.CLOSED = SIDECAR_ES_CLOSED;

  function createSidecarEventSource(rawUrl, options, ownerWindow) {
    if (!isRelayOrigin()) {
      throw new TypeError("sidecar E2EE EventSource unavailable");
    }
    return new SidecarEventSource(rawUrl, options, ownerWindow);
  }

  window.__MGY_E2EE__ = {
    getCreds: getStoredCreds,
    clearCreds: clearStoredCreds,
    syncSW: syncCredsToSW,
    isRelayOrigin: isRelayOrigin,
    setForceE2EEOrigin: setForceE2EEOrigin,
    autoHealOnOffline: autoHealOnOffline,
    getOfficialPortalOrigin: getOfficialPortalOrigin,
    tryPortalSSO: tryPortalSSO,
    syncCredsToPortal: syncCredsToPortal,
    isPortalRedirecting: () => portalRedirecting,
    fetchGatewayPubKey: fetchGatewayPubKey,
    e2eePair: e2eePair,
    fetchSidecarStream: fetchSidecarStream,
    createSidecarEventSource: createSidecarEventSource,
  };
})();
