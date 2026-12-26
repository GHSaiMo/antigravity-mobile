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

  const MAX_TRANSIENT_429_RETRIES = 4;
  const RELAY_BURST_PACING_WINDOW_MS = 3500;
  const RELAY_BURST_SLOT_INTERVAL_MS = 45;
  const RELAY_BURST_INITIAL_PAUSE_MS = 140;
  const RELAY_BURST_MAX_HORIZON_MS = 6000;
  let relayBurstPacedUntil = 0;
  let relayBurstNextSlot = 0;

  function recordRelayBurstThrottle() {
    const now = Date.now();
    relayBurstPacedUntil = Math.max(relayBurstPacedUntil, now + RELAY_BURST_PACING_WINDOW_MS);
    const minNext = now + RELAY_BURST_INITIAL_PAUSE_MS;
    const maxNext = now + RELAY_BURST_MAX_HORIZON_MS;
    relayBurstNextSlot = Math.min(Math.max(relayBurstNextSlot, minNext), maxNext);
  }

  function reserveRelayBurstDelayMs() {
    const now = Date.now();
    if (now >= relayBurstPacedUntil) {
      relayBurstPacedUntil = 0;
      relayBurstNextSlot = 0;
      return 0;
    }
    const maxHorizon = now + RELAY_BURST_MAX_HORIZON_MS;
    const slot = Math.min(Math.max(now, relayBurstNextSlot), maxHorizon);
    relayBurstNextSlot = Math.min(slot + RELAY_BURST_SLOT_INTERVAL_MS, maxHorizon);
    return Math.max(0, slot - now);
  }

  function sleepAbortable(ms, signal) {
    if (ms <= 0) return Promise.resolve();
    if (signal && signal.aborted) {
      const err = new Error("The operation was aborted.");
      err.name = "AbortError";
      return Promise.reject(err);
    }
    return new Promise((resolve, reject) => {
      const onAbort = () => {
        clearTimeout(timer);
        const err = new Error("The operation was aborted.");
        err.name = "AbortError";
        reject(err);
      };
      const timer = setTimeout(() => {
        if (signal && typeof signal.removeEventListener === "function") {
          signal.removeEventListener("abort", onAbort);
        }
        resolve();
      }, ms);
      if (signal && typeof signal.addEventListener === "function") {
        signal.addEventListener("abort", onAbort, { once: true });
      }
    });
  }

  function classifyOuterTransient429(errCode) {
    switch (errCode) {
      case "tunnel_busy":
      case "tunnel_ip_busy":
      case "tunnel_rate_limited":
        return "relay";
      case "e2ee_rpc_busy":
        return "rpc_busy";
      default:
        return "";
    }
  }

  function isIdempotentForTransientRetry(method, pathname, headersObj) {
    const m = String(method || "GET").toUpperCase();
    if (m === "GET" || m === "HEAD" || m === "OPTIONS") return true;
    if (headersObj && typeof headersObj === "object") {
      for (const k of Object.keys(headersObj)) {
        const lk = k.toLowerCase();
        if ((lk === "x-client-message-id" || lk === "idempotency-key") && String(headersObj[k] || "").trim()) {
          return true;
        }
      }
    }
    const p = String(pathname || "");
    if (p.endsWith("/api/v1/attachments")) return true;
    return /\/(?:GetAllCascadeTrajectories|GetCascadeTrajectory|GetCascadeTrajectorySteps|GetAuthStatus|GetCascadeNuxes|GetUserStatus|SearchConversations|GetModelConfigs|GetAvailableCascadePlugins|GetMcpServerStates)$/.test(p);
  }

  function computeTransient429BackoffMs(attempt, retryAfterHeader) {
    const bases = [220, 450, 850, 1350];
    const idx = Math.max(0, Math.min(attempt, bases.length - 1));
    let delayMs = bases[idx] + Math.floor(Math.random() * 250);
    const parsedSec = parseInt(String(retryAfterHeader || "").trim(), 10);
    if (Number.isFinite(parsedSec) && parsedSec > 1) {
      delayMs = Math.max(delayMs, Math.min(parsedSec * 1000, 2500));
    }
    return Math.min(delayMs, 2500);
  }

  async function executeEncryptedRPC(parsedUrl, reqNorm, creds, retriedClockSkew, rateLimitAttempt = 0) {
    const activeCooldownMs = remainingDecryptRateLimitMs(creds.deviceId);
    if (activeCooldownMs > 0) {
      return buildSyntheticDecryptRateLimitResponse(activeCooldownMs);
    }
    const paceDelayMs = reserveRelayBurstDelayMs();
    if (paceDelayMs > 0) {
      await sleepAbortable(paceDelayMs, reqNorm.signal);
    }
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
      if (outerResp.status === 429) {
        let errCode = String(outerResp.headers?.get?.("X-Mgy-Error") || "").trim().toLowerCase();
        if (!errCode) {
          try {
            const errJson = await outerResp.clone().json();
            errCode = String(errJson?.error || "").trim().toLowerCase();
          } catch (_) {}
        }
        if (errCode === "e2ee_decrypt_rate_limited") {
          recordDecryptRateLimit(creds.deviceId, parseRetryAfterSeconds(outerResp, 60));
          return outerResp;
        }
        const transientKind = classifyOuterTransient429(errCode);
        const canRetryTransient =
          transientKind === "relay" ||
          (transientKind === "rpc_busy" && isIdempotentForTransientRetry(method, parsedUrl.pathname, headersObj));
        if (canRetryTransient && rateLimitAttempt < MAX_TRANSIENT_429_RETRIES) {
          recordRelayBurstThrottle();
          const backoffMs = computeTransient429BackoffMs(
            rateLimitAttempt,
            outerResp.headers?.get?.("Retry-After")
          );
          await sleepAbortable(backoffMs, reqNorm.signal);
          return await executeEncryptedRPC(parsedUrl, reqNorm, creds, retriedClockSkew, rateLimitAttempt + 1);
        }
      }
      if (outerResp.status === 401) {
        let isClockSkew = false;
        try {
          const errJson = await outerResp.clone().json();
          if (errJson && errJson.error === "e2ee_replay_clock_skew") {
            isClockSkew = true;
            if (
              !retriedClockSkew &&
              typeof errJson.server_ts_ms === "number" &&
              errJson.server_ts_ms > 0
            ) {
              clockOffsetMs = errJson.server_ts_ms - Date.now();
              return await executeEncryptedRPC(parsedUrl, reqNorm, creds, true, rateLimitAttempt);
            }
          }
        } catch (_) {}
        if (!isClockSkew) {
          const curCreds = getStoredCreds();
          if (curCreds && curCreds.deviceId === creds.deviceId && curCreds.keyB64 === creds.keyB64) {
            clearStoredCreds();
          }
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
        /^\/(?:(?:api\/)?(?:exa\.(?:language_server_pb|browser_viewer_pb|remoting)\.|product\.v1\.)|gateway\/(?:plugins|mcp|oauth|marketplace|desktop|self|sidecar-ui|dev-preview)(?:\/|$)|api\/v1\/cockpit(?:\/|$))/.test(innerPath);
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
          } catch (err) {
            if (this.readyState < NativeWebSocket.CLOSING) {
              this.close(1008, "e2ee_open_failed");
            }
            return;
          }
          // Dispatch open callbacks outside the crypto try/catch so caller exceptions
          // never tear down the authenticated E2EE WebSocket with 1008.
          const ev = new Event("open");
          try {
            if (typeof this.onopen === "function") this.onopen(ev);
          } catch (cbErr) {
            console.error("[E2EE] WebSocket onopen error:", cbErr);
          }
          try {
            this.dispatchEvent(ev);
          } catch (cbErr) {
            console.error("[E2EE] WebSocket open listener error:", cbErr);
          }
        });
      });

      this._raw.addEventListener("message", (ev) => {
        if (this.readyState >= NativeWebSocket.CLOSING) return;
        const rawData = ev.data;
        this._recvChain = this._recvChain.then(async () => {
          if (this.readyState >= NativeWebSocket.CLOSING) return;
          let seq = 0;
          let outData;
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
            if (msgType === 1) {
              outData = dec.decode(payload);
            } else if (this.binaryType === "arraybuffer") {
              outData = payload.buffer.slice(payload.byteOffset, payload.byteOffset + payload.byteLength);
            } else {
              outData = new Blob([payload]);
            }
          } catch (_) {
            if (this.readyState >= NativeWebSocket.CLOSING) return;
            if (this._useSeq && seq === 0) {
              serverCaps.delete(CAP_WS_SEQ1);
              persistServerCaps();
            }
            this.close(1008, "e2ee_decrypt_failed");
            return;
          }
          // Dispatch decoded message outside crypto try/catch so application handler bugs
          // never downgrade ws-seq1 replay protection or close the socket with 1008.
          const msgEv = new MessageEvent("message", { data: outData });
          try {
            if (typeof this.onmessage === "function") this.onmessage(msgEv);
          } catch (cbErr) {
            console.error("[E2EE] WebSocket onmessage error:", cbErr);
          }
          try {
            this.dispatchEvent(msgEv);
          } catch (cbErr) {
            console.error("[E2EE] WebSocket message listener error:", cbErr);
          }
        });
      });

      this._raw.addEventListener("error", (ev) => {
        if (typeof this.onerror === "function") this.onerror(ev);
        this.dispatchEvent(new Event("error"));
      });

      this._raw.addEventListener("close", (ev) => {
        const closeReason = ev && typeof ev.reason === "string" ? ev.reason.trim() : "";
        const closeReasonLower = closeReason.toLowerCase();
        if (closeReason.startsWith("e2ee_replay_clock_skew:")) {
          const parsedTs = parseInt(closeReason.slice("e2ee_replay_clock_skew:".length), 10);
          if (Number.isFinite(parsedTs) && parsedTs > 0) {
            clockOffsetMs = parsedTs - Date.now();
          }
        } else if (
          (ev && ev.code === 4429) ||
          closeReasonLower === "e2ee_decrypt_rate_limited" ||
          closeReasonLower.startsWith("e2ee_decrypt_rate_limited:")
        ) {
          const suffix = closeReasonLower.startsWith("e2ee_decrypt_rate_limited:")
            ? closeReason.slice("e2ee_decrypt_rate_limited:".length)
            : "";
          const parsedSec = parseInt(suffix, 10);
          recordDecryptRateLimit(creds.deviceId, Number.isFinite(parsedSec) && parsedSec > 0 ? parsedSec : 60);
        } else if (ev && ev.code === 1008 && WS_E2EE_REVOKE_CLOSE_REASONS.has(closeReasonLower)) {
          const curCreds = getStoredCreds();
          if (curCreds && curCreds.deviceId === creds.deviceId && curCreds.keyB64 === creds.keyB64) {
            clearStoredCreds();
          }
        }
        this._pendingSends.length = 0;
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
    constructor(url, closeCode = 4401, closeReason = "e2ee_unauthenticated") {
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
            ? new CloseEvent("close", { code: closeCode, reason: closeReason, wasClean: false })
            : Object.assign(new Event("close"), { code: closeCode, reason: closeReason, wasClean: false });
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
        const activeCooldownMs = remainingDecryptRateLimitMs(creds.deviceId);
        if (activeCooldownMs > 0) {
          const retryAfterSec = Math.min(Math.max(Math.ceil(activeCooldownMs / 1000), 1), 120);
          return new FailClosedE2EEWebSocket(url, 4429, `e2ee_decrypt_rate_limited:${retryAfterSec}`);
        }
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

