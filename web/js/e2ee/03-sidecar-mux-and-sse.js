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
  const DEV_PREVIEW_UI_PREFIX = "/gateway/dev-preview/";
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
    const matchedPrefix = rawPath.startsWith(SIDECAR_UI_PREFIX)
      ? SIDECAR_UI_PREFIX
      : (rawPath.startsWith(DEV_PREVIEW_UI_PREFIX) ? DEV_PREVIEW_UI_PREFIX : "");
    if (
      !matchedPrefix ||
      rawPath.length <= matchedPrefix.length ||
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
      if (segments[i] === ".." || segments[i] === ".") {
        throw new TypeError("sidecar stream path not allowed");
      }
    }
    const appSegment = segments[3] || "";
    if (!appSegment) {
      throw new TypeError("sidecar stream path not allowed");
    }
    const scopeBase = matchedPrefix + appSegment;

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
      scopeBase,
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
        if (!this.sock && !this.sockPromise) {
          if (sidecarMuxClients.get(this.nodeKey) === this) {
            sidecarMuxClients.delete(this.nodeKey);
          }
          return;
        }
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
    let initialScopeBase = "";
    let initialNodeKey = "";

    for (let hop = 0; hop <= SIDECAR_MAX_REDIRECTS; hop++) {
      const target = normalizeSidecarStreamTarget(currentUrl);
      if (hop === 0) {
        initialScopeBase = target.scopeBase;
        initialNodeKey = target.nodeKey;
      } else if (
        target.scopeBase !== initialScopeBase ||
        target.nodeKey !== initialNodeKey
      ) {
        throw new TypeError("sidecar stream redirect out of scope");
      }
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
      const nextPath = nextUrl.pathname || "/";
      if (
        nextUrl.origin !== window.location.origin ||
        (nextPath !== initialScopeBase && !nextPath.startsWith(initialScopeBase + "/"))
      ) {
        throw new TypeError("sidecar stream redirect out of scope");
      }
      if (nextUrl.searchParams.has("mgy_node")) {
        const nextNode = String(nextUrl.searchParams.get("mgy_node") || "").trim();
        if (nextNode !== initialNodeKey) {
          throw new TypeError("sidecar stream redirect out of scope");
        }
      } else if (initialNodeKey) {
        nextUrl.searchParams.set("mgy_node", initialNodeKey);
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

  function getPublicCredsSummary() {
    const c = getStoredCreds();
    return c ? { deviceId: c.deviceId } : null;
  }

  window.__MGY_E2EE__ = {
    getCreds: getPublicCredsSummary,
    hasCreds: () => Boolean(getStoredCreds()),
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
