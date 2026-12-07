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
  const SS_SERVER_CAPS = "mgy_e2ee_server_caps";
  let clockOffsetMs = 0;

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
      try {
        sessionStorage.setItem(SS_SERVER_CAPS, Array.from(serverCaps).join(","));
      } catch (_) {}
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

  function saveStoredCreds(deviceId, keyB64, bearer) {
    try {
      localStorage.setItem(LS_DEVICE_ID, deviceId);
      localStorage.setItem(LS_KEY_B64, keyB64);
      if (bearer) localStorage.setItem(LS_BEARER, bearer);
      cachedAesKey = null;
      cachedAesKeyB64 = null;
    } catch (_) {}
    syncCredsToSW();
  }

  function clearStoredCreds() {
    try {
      localStorage.removeItem(LS_DEVICE_ID);
      localStorage.removeItem(LS_KEY_B64);
      localStorage.removeItem(LS_BEARER);
      localStorage.removeItem(LS_PORTAL_SYNCED);
      cachedAesKey = null;
      cachedAesKeyB64 = null;
    } catch (_) {}
    syncCredsToSW();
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
      const existing = getStoredCreds();
      if (existing && isValidKeyB64(existing.keyB64)) {
        if (
          parsed.v === 1 &&
          parsed.d === existing.deviceId &&
          parsed.k === existing.keyB64 &&
          parsed.b === existing.bearer
        ) {
          try { localStorage.setItem(LS_PORTAL_SYNCED, existing.deviceId); } catch (_) {}
        }
        return;
      }
      saveStoredCreds(parsed.d, parsed.k, parsed.b);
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
    const payload = JSON.stringify({
      d: creds.deviceId,
      k: creds.keyB64,
      b: creds.bearer,
      s: sid,
      p: portal,
    });
    const hash = "#mgy_handoff=" + b64UrlEncode(enc.encode(payload));
    window.location.replace(portal + "/?next=" + encodeURIComponent(buildCleanNextURL()) + hash);
    return true;
  }

  let portalRedirecting = false;
  if (isRelayOrigin()) {
    try {
      const qs = new URLSearchParams(window.location.search || "");
      if (qs.get("reauth") === "1") {
        clearStoredCreds();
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
            return origin;
          } finally {
            clearTimeout(timer);
          }
        };
        const liveOrigin = await Promise.any(origins.map(probe));
        const safeLiveOrigin = validateNextRelayURL(liveOrigin, sid);
        if (!safeLiveOrigin) return false;
        const creds = getStoredCreds();
        let hash = "";
        if (creds && creds.bearer) {
          let portal = "";
          try { portal = (localStorage.getItem(LS_PORTAL) || "").trim(); } catch (_) {}
          const portalMatch = OFFICIAL_PORTAL_ORIGIN_RE.exec(portal);
          const safePortal = (portalMatch && portalMatch[1] === sid)
            ? portal
            : ("https://" + sid + ".multigravity.app");
          const payload = JSON.stringify({
            d: creds.deviceId,
            k: creds.keyB64,
            b: creds.bearer,
            s: sid,
            p: safePortal,
          });
          hash = "#mgy_handoff=" + b64UrlEncode(enc.encode(payload));
        }
        window.location.replace(safeLiveOrigin + window.location.pathname + window.location.search + hash);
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
      saveStoredCreds(bodyObj.device_id, b64UrlEncode(devKeyRaw), bodyObj.device_token || "");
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
    return { method, headers: hdrs, bodyBytes, signal };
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

    const outerResp = await nativeFetch("/api/v1/e2ee/rpc", {
      method: "POST",
      credentials: "omit",
      headers: {
        "Content-Type": "application/octet-stream",
        [HEADER_DEVICE_ID]: creds.deviceId,
        [HEADER_ACCEPT_ENC]: SUPPORTS_DEFLATE_RAW ? "bin2,flate" : "bin2",
      },
      body: encPayload,
      signal: reqNorm.signal,
    });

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
        clearStoredCreds();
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
      const dv = new DataView(unpacked.buffer, unpacked.byteOffset, unpacked.byteLength);
      const metaLen = dv.getUint32(0, false);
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
        /^\/(?:exa\.language_server_pb\.|gateway\/(?:plugins|mcp|oauth|marketplace|desktop|self|sidecar-ui)(?:\/|$)|api\/v1\/cockpit(?:\/|$))/.test(innerPath);
      let isGatewayAuthReject = false;
      const authErrHdr = (respHeaders.get("X-Mgy-Auth-Error") || respHeaders.get("X-Mgy-Error") || "").trim();
      if (authErrHdr && /^(?:unauthorized|invalid_auth|invalid_token|revoked|missing_token)/i.test(authErrHdr)) {
        isGatewayAuthReject = true;
      } else if (!isUpstreamSubroute && respBody && respBody.length > 0 && respBody.length <= 2048) {
        try {
          const errJson = JSON.parse(dec.decode(respBody));
          const errStr = typeof errJson?.error === "string" ? errJson.error.trim().toLowerCase() : "";
          if (
            errStr === "unauthorized" ||
            errStr === "unauthorized: missing authentication token" ||
            errStr === "unauthorized: missing token" ||
            errStr === "unauthorized: invalid token" ||
            errStr === "invalid_auth"
          ) {
            isGatewayAuthReject = true;
          }
        } catch (_) {}
      }
      if (isGatewayAuthReject && !isUpstreamSubroute) {
        clearStoredCreds();
      }
    }
    return new Response(status === 204 || status === 304 ? null : respBody, {
      status,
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
      if (isRelayOrigin() && creds) {
        try {
          const reqNorm = await normalizeFetchRequest(input, init);
          return await executeEncryptedRPC(parsedUrl, reqNorm, creds);
        } finally {
          clearStoredCreds();
        }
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
    if (isRelayOrigin() && creds) {
      const reqNorm = await normalizeFetchRequest(input, init);
      return await executeEncryptedRPC(parsedUrl, reqNorm, creds);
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
            this.close(1008, "e2ee_open_failed");
          }
        });
      });

      this._raw.addEventListener("message", (ev) => {
        const rawData = ev.data;
        this._recvChain = this._recvChain.then(async () => {
          let seq = 0;
          try {
            const aesKey = await this._aesPromise;
            let buf;
            if (rawData instanceof ArrayBuffer) {
              buf = new Uint8Array(rawData);
            } else if (rawData instanceof Blob) {
              buf = new Uint8Array(await rawData.arrayBuffer());
            } else {
              return;
            }
            seq = this._s2cSeq++;
            const aad = this._useSeq
              ? frameSeqAad(creds.deviceId, "ws-s2c", seq)
              : frameAad(creds.deviceId, "ws-s2c");
            const plain = await aesDecrypt(aesKey, buf, aad);
            if (!plain || plain.length < 1) return;
            const headerByte = plain[0];
            const isCompressed = (headerByte & 0x80) !== 0;
            const msgType = headerByte & 0x7f;
            const rawPayload = plain.slice(1);
            const payload = isCompressed ? await inflateRawBytes(rawPayload) : rawPayload;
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
            if (this._useSeq && seq === 0) {
              serverCaps.delete(CAP_WS_SEQ1);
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
      if (this.readyState !== NativeWebSocket.OPEN) {
        this._pendingSends.push(data);
        return;
      }
      this._sendEncrypted(data);
    }

    _sendEncrypted(data) {
      this._sendChain = this._sendChain.then(async () => {
        try {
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
      this.readyState = NativeWebSocket.CLOSING;
      try {
        this._raw.close(code, reason);
      } catch (_) {}
    }
  }

  E2EEWebSocket.CONNECTING = NativeWebSocket.CONNECTING;
  E2EEWebSocket.OPEN = NativeWebSocket.OPEN;
  E2EEWebSocket.CLOSING = NativeWebSocket.CLOSING;
  E2EEWebSocket.CLOSED = NativeWebSocket.CLOSED;

  window.WebSocket = function (url, protocols) {
    try {
      const parsed = new URL(url, window.location.href);
      const creds = getStoredCreds();
      if (
        creds &&
        parsed.host === window.location.host &&
        !parsed.pathname.startsWith("/api/v1/e2ee/") &&
        isRelayOrigin()
      ) {
        return new E2EEWebSocket(url, protocols);
      }
    } catch (_) {}
    return protocols !== undefined ? new NativeWebSocket(url, protocols) : new NativeWebSocket(url);
  };
  window.WebSocket.CONNECTING = NativeWebSocket.CONNECTING;
  window.WebSocket.OPEN = NativeWebSocket.OPEN;
  window.WebSocket.CLOSING = NativeWebSocket.CLOSING;
  window.WebSocket.CLOSED = NativeWebSocket.CLOSED;
  window.WebSocket.prototype = NativeWebSocket.prototype;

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
  };
})();
