  // ---- Sandboxed HTML Artifact / Embed Iframe Clipboard Bridge ----
  // Electron grants `clipboard-sanitized-write` to opaque-origin `sandbox="allow-scripts"` iframes,
  // whereas standard browsers block `navigator.clipboard.writeText` without `allow="clipboard-write"`
  // and omit `navigator.clipboard` altogether on non-HTTPS LAN origins.

  function generateClipboardBridgeToken() {
    try {
      if (typeof crypto !== "undefined" && typeof crypto.getRandomValues === "function") {
        const bytes = new Uint8Array(16);
        crypto.getRandomValues(bytes);
        let hex = "";
        for (let i = 0; i < bytes.length; i++) {
          hex += bytes[i].toString(16).padStart(2, "0");
        }
        return hex;
      }
    } catch (_) {}
    return "mgy_" + Math.random().toString(36).slice(2) + "_" + Date.now().toString(36);
  }

  const IFRAME_CLIPBOARD_BRIDGE_BODY = `(function(){
    if (window.__MGY_IFRAME_CLIPBOARD_BRIDGE__) return;
    window.__MGY_IFRAME_CLIPBOARD_BRIDGE__ = true;
    var bridgeToken = "__MGY_CB_TOKEN__";
    var seq = 0;
    var pending = Object.create(null);
    window.addEventListener("message", function(e) {
      if (!e || e.source !== window.parent || !e.data || e.data.type !== "mgy:clipboard-write:ack") return;
      var entry = pending[e.data.id];
      if (!entry) return;
      delete pending[e.data.id];
      clearTimeout(entry.timer);
      if (e.data.ok !== false || entry.alreadyCopied) entry.resolve();
      else entry.reject(new Error(e.data.error || "Clipboard write failed"));
    });
    function execCopySync(text) {
      try {
        var host = document.body || document.documentElement;
        if (!host) return false;
        var ta = document.createElement("textarea");
        ta.value = text;
        ta.setAttribute("readonly", "");
        ta.setAttribute("aria-hidden", "true");
        ta.style.cssText = "position:fixed;top:-9999px;left:-9999px;width:1px;height:1px;opacity:0;pointer-events:none;";
        var prev = document.activeElement;
        host.appendChild(ta);
        try { ta.focus({ preventScroll: true }); } catch (_) { try { ta.focus(); } catch (__) {} }
        ta.select();
        try { ta.setSelectionRange(0, text.length); } catch (_) {}
        var ok = false;
        try { ok = !!document.execCommand("copy"); } catch (_) {}
        ta.remove();
        if (prev && prev !== ta && typeof prev.focus === "function") {
          try { prev.focus({ preventScroll: true }); } catch (_) {}
        }
        return ok;
      } catch (_) {
        return false;
      }
    }
    var nav = window.navigator;
    if (!nav) return;
    var origClipboard = null;
    try { origClipboard = nav.clipboard || null; } catch (_) {}
    var origWriteText = origClipboard && typeof origClipboard.writeText === "function"
      ? origClipboard.writeText.bind(origClipboard)
      : null;
    function bridgeWriteText(rawText) {
      var text = String(rawText == null ? "" : rawText);
      var syncOk = execCopySync(text);
      var nativePromise = null;
      if (origWriteText) {
        try { nativePromise = origWriteText(text); } catch (_) { nativePromise = null; }
      }
      function postToHost(alreadyCopied) {
        if (!window.parent || window.parent === window || typeof window.parent.postMessage !== "function") {
          return alreadyCopied ? Promise.resolve() : Promise.reject(new Error("Clipboard unavailable"));
        }
        return new Promise(function(resolve, reject) {
          var id = "mgy_cb_" + (++seq) + "_" + Date.now();
          var timer = setTimeout(function() {
            if (!pending[id]) return;
            delete pending[id];
            resolve();
          }, 300);
          pending[id] = { resolve: resolve, reject: reject, timer: timer, alreadyCopied: !!alreadyCopied };
          try {
            window.parent.postMessage({
              type: "mgy:clipboard-write",
              id: id,
              token: bridgeToken,
              text: text
            }, "*");
          } catch (err) {
            delete pending[id];
            clearTimeout(timer);
            if (alreadyCopied) resolve();
            else reject(err);
          }
        });
      }
      if (nativePromise && typeof nativePromise.then === "function") {
        return nativePromise.then(
          function() {
            try {
              if (window.parent && window.parent !== window) {
                window.parent.postMessage({
                  type: "mgy:clipboard-write",
                  id: "mgy_cb_native_" + (++seq),
                  token: bridgeToken,
                  toastOnly: true
                }, "*");
              }
            } catch (_) {}
          },
          function() { return postToHost(syncOk); }
        );
      }
      return postToHost(syncOk);
    }
    function fallbackWriteItems(items, fallbackErr) {
      if (Array.isArray(items) && items.length > 0 && items[0] && typeof items[0].getType === "function") {
        return items[0].getType("text/plain")
          .then(function(blob) { return blob.text(); })
          .then(function(txt) { return bridgeWriteText(txt); });
      }
      return Promise.reject(fallbackErr);
    }
    function bridgeWrite(items) {
      if (origClipboard && typeof origClipboard.write === "function") {
        try {
          return origClipboard.write(items).catch(function(err) { return fallbackWriteItems(items, err); });
        } catch (_) {}
      }
      return fallbackWriteItems(items, new Error("ClipboardItem write unavailable"));
    }
    try {
      if (origClipboard) {
        try {
          Object.defineProperty(origClipboard, "writeText", { configurable: true, writable: true, value: bridgeWriteText });
          return;
        } catch (_) {}
        if (typeof Clipboard !== "undefined" && Clipboard.prototype) {
          try {
            Object.defineProperty(Clipboard.prototype, "writeText", { configurable: true, writable: true, value: bridgeWriteText });
            return;
          } catch (_) {}
        }
      }
      var shim = { writeText: bridgeWriteText, write: bridgeWrite };
      try {
        Object.defineProperty(nav, "clipboard", { configurable: true, get: function() { return shim; } });
        return;
      } catch (_) {}
      if (typeof Navigator !== "undefined" && Navigator.prototype) {
        Object.defineProperty(Navigator.prototype, "clipboard", { configurable: true, get: function() { return shim; } });
      }
    } catch (_) {}
  })();`;

  const SAFE_CSP_NONCE_RE = /^[A-Za-z0-9+/=_-]{1,128}$/;

  function injectClipboardBridgeIntoSrcdoc(rawHtml, bridgeToken) {
    if (typeof rawHtml !== "string" || !rawHtml) return rawHtml;
    if (rawHtml.includes('id="mgy-iframe-clipboard-bridge"')) return rawHtml;

    let nonceAttr = "";
    const cspMatch = rawHtml.match(/<meta\b[^>]*http-equiv\s*=\s*(["']?)Content-Security-Policy\1[^>]*>/i);
    if (cspMatch) {
      const tag = cspMatch[0];
      const contentMatch = tag.match(/\bcontent\s*=\s*(["'])([\s\S]*?)\1/i);
      if (contentMatch) {
        const policy = contentMatch[2];
        const scriptSrcMatch = policy.match(/(?:^|;)\s*script-src\s+([^;]+)/i);
        if (scriptSrcMatch) {
          const dir = scriptSrcMatch[1];
          if (/\b'none'/i.test(dir)) return rawHtml;
          if (!/'unsafe-inline'/i.test(dir)) {
            const nonceMatch = dir.match(/'nonce-([^']+)'/i);
            if (!nonceMatch || !SAFE_CSP_NONCE_RE.test(nonceMatch[1])) return rawHtml;
            nonceAttr = ` nonce="${nonceMatch[1]}"`;
          }
        } else if (/(?:^|;)\s*default-src\s+[^;]*'none'/i.test(policy)) {
          return rawHtml;
        }
      }
    }

    const tok = (typeof bridgeToken === "string" && bridgeToken) ? bridgeToken : generateClipboardBridgeToken();
    const bridgeBody = IFRAME_CLIPBOARD_BRIDGE_BODY.replace('"__MGY_CB_TOKEN__"', () => JSON.stringify(tok));
    const scriptTag = `<script id="mgy-iframe-clipboard-bridge"${nonceAttr}>${bridgeBody}\x3c/script>`;
    if (cspMatch && typeof cspMatch.index === "number") {
      const insertPos = cspMatch.index + cspMatch[0].length;
      return rawHtml.slice(0, insertPos) + scriptTag + rawHtml.slice(insertPos);
    }
    if (/<head\b[^>]*>(?:\s*<meta\s+[^>]*charset[^>]*>)?/i.test(rawHtml)) {
      return rawHtml.replace(/<head\b[^>]*>(?:\s*<meta\s+[^>]*charset[^>]*>)?/i, (m) => m + scriptTag);
    }
    if (/<html\b[^>]*>/i.test(rawHtml)) {
      return rawHtml.replace(/<html\b[^>]*>/i, (m) => m + scriptTag);
    }
    return scriptTag + rawHtml;
  }

  function execParentCopyFallback(text, restoreEl) {
    try {
      const host = document.body || document.documentElement;
      if (!host) return false;
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.setAttribute("readonly", "");
      ta.setAttribute("aria-hidden", "true");
      ta.style.cssText = "position:fixed;top:-9999px;left:-9999px;width:1px;height:1px;opacity:0;pointer-events:none;";
      host.appendChild(ta);
      try { ta.focus({ preventScroll: true }); } catch (_) { try { ta.focus(); } catch (__) {} }
      ta.select();
      try { ta.setSelectionRange(0, text.length); } catch (_) {}
      let ok = false;
      try { ok = !!document.execCommand("copy"); } catch (_) {}
      ta.remove();
      if (restoreEl && typeof restoreEl.focus === "function") {
        try { restoreEl.focus({ preventScroll: true }); } catch (_) {}
      }
      return ok;
    } catch (_) {
      return false;
    }
  }

  function findMountedSourceIframe(sourceWin) {
    if (!sourceWin) return null;
    const frames = document.querySelectorAll("iframe");
    for (let i = 0; i < frames.length; i++) {
      if (frames[i].isConnected && frames[i].contentWindow === sourceWin) {
        return frames[i];
      }
    }
    return null;
  }

  function showCompactCopyToast() {
    if (!document.body) return;
    ensureStyles();
    let stack = document.getElementById("mgy-toast-stack");
    if (!stack) {
      stack = document.createElement("div");
      stack.id = "mgy-toast-stack";
      stack.setAttribute("data-mgy-ai-ui", "1");
      if (IS_RTL) stack.setAttribute("dir", "rtl");
      document.body.appendChild(stack);
    }
    stack.querySelectorAll('[data-mgy-copy-toast="1"]').forEach((el) => el.remove());
    const item = document.createElement("div");
    item.className = "mgy-notif-toast";
    item.setAttribute("data-mgy-copy-toast", "1");
    item.style.padding = "8px 12px";
    item.innerHTML = `
      <span style="display:inline-flex;align-items:center;color:var(--mgy-green-text);flex:0 0 auto;">${ICONS.checkCircle}</span>
      <div style="font-weight:500;font-size:12.5px;color:var(--mgy-ink);">${esc(T.copiedToast)}</div>
    `;
    item.addEventListener("click", () => item.remove());
    stack.appendChild(item);
    setTimeout(() => { if (item.isConnected) item.remove(); }, 2000);
  }

  function installSandboxedIframeClipboardBridge() {
    const prevSetAttribute = Element.prototype.setAttribute;
    const srcdocBridgeTokens = new WeakMap();
    function ensureAllowClipboardWrite(iframe) {
      if (!iframe || iframe.tagName !== "IFRAME") return;
      const cur = iframe.getAttribute("allow") || "";
      if (/\bclipboard-write\b/i.test(cur)) return;
      const next = cur.trim() ? `${cur.trim().replace(/;\s*$/, "")}; clipboard-write` : "clipboard-write";
      prevSetAttribute.call(iframe, "allow", next);
    }

    function applyBridgeToSrcdoc(iframe, str) {
      const tok = generateClipboardBridgeToken();
      const injected = injectClipboardBridgeIntoSrcdoc(str, tok);
      if (injected !== str && injected.includes('id="mgy-iframe-clipboard-bridge"')) {
        srcdocBridgeTokens.set(iframe, tok);
      } else if (!str.includes('id="mgy-iframe-clipboard-bridge"')) {
        srcdocBridgeTokens.delete(iframe);
      }
      return injected;
    }

    if (typeof HTMLIFrameElement !== "undefined" && HTMLIFrameElement.prototype) {
      const desc = Object.getOwnPropertyDescriptor(HTMLIFrameElement.prototype, "srcdoc");
      if (desc && typeof desc.set === "function" && desc.configurable) {
        Object.defineProperty(HTMLIFrameElement.prototype, "srcdoc", {
          configurable: true,
          enumerable: desc.enumerable,
          get: desc.get,
          set: function(val) {
            try {
              ensureAllowClipboardWrite(this);
              if (val != null) {
                const str = typeof val === "string" ? val : String(val);
                return desc.set.call(this, applyBridgeToSrcdoc(this, str));
              }
              srcdocBridgeTokens.delete(this);
            } catch (_) {}
            return desc.set.call(this, val);
          }
        });
      }
    }

    Element.prototype.setAttribute = function(name, val) {
      if (this && this.tagName === "IFRAME" && typeof name === "string") {
        const lower = name.toLowerCase();
        if (lower === "srcdoc") {
          ensureAllowClipboardWrite(this);
          val = applyBridgeToSrcdoc(this, String(val == null ? "" : val));
        } else if (lower === "sandbox" && String(val || "").includes("allow-scripts")) {
          ensureAllowClipboardWrite(this);
        }
      }
      return prevSetAttribute.call(this, name, val);
    };

    const copyWriteTimestamps = [];
    window.addEventListener("message", async (e) => {
      if (!e || !e.data || typeof e.data !== "object" || e.data.type !== "mgy:clipboard-write") return;
      const sourceFrame = findMountedSourceIframe(e.source);
      if (!sourceFrame || !sourceFrame.hasAttribute("srcdoc")) return;
      const expectedToken = srcdocBridgeTokens.get(sourceFrame);
      if (!expectedToken || typeof e.data.token !== "string" || e.data.token !== expectedToken) return;
      e.stopImmediatePropagation();

      const toastOnly = e.data.toastOnly === true;
      const text = typeof e.data.text === "string" ? e.data.text : "";
      const reqId = e.data.id;
      const reply = (ok, error) => {
        try {
          sourceFrame.contentWindow?.postMessage({
            type: "mgy:clipboard-write:ack",
            id: reqId,
            ok: !!ok,
            error: error || undefined
          }, "*");
        } catch (_) {}
      };

      if (navigator.userActivation && !navigator.userActivation.isActive) {
        reply(false, "User activation required");
        return;
      }

      if (!toastOnly && (!text || text.length > 1048576)) {
        reply(false, "Invalid clipboard payload");
        return;
      }

      const now = Date.now();
      while (copyWriteTimestamps.length > 0 && now - copyWriteTimestamps[0] > 2000) {
        copyWriteTimestamps.shift();
      }
      if (copyWriteTimestamps.length >= 8) {
        reply(false, "Rate limited");
        return;
      }
      copyWriteTimestamps.push(now);

      if (toastOnly) {
        // Iframe's own native navigator.clipboard.writeText() already succeeded; do not call
        // parent clipboard or execParentCopyFallback (which would steal focus from the iframe).
        reply(true);
        showCompactCopyToast();
        return;
      }

      let copied = false;
      if (window.isSecureContext && navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
        try {
          await navigator.clipboard.writeText(text);
          copied = true;
        } catch (_) {}
      }
      if (!copied) {
        copied = execParentCopyFallback(text, sourceFrame);
      }

      reply(copied, copied ? undefined : "Clipboard write blocked");
      if (copied) {
        showCompactCopyToast();
      }
    }, true);
  }

  installSandboxedIframeClipboardBridge();

  // ---- Shared Utilities ----

  function esc(s) {
    return String(s == null ? "" : s)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  function fmtTok(n) {
    const v = Number(n || 0);
    if (!Number.isFinite(v) || v <= 0) return "0";
    if (v >= 1e9) return (v / 1e9).toFixed(2) + "B";
    if (v >= 1e6) return (v / 1e6).toFixed(2) + "M";
    if (v >= 1e3) return (v / 1e3).toFixed(v >= 1e5 ? 0 : 1) + "K";
    return String(Math.round(v));
  }

  function fmtNum(n) {
    return Number(n || 0).toLocaleString(IS_RTL ? "en-US" : undefined);
  }

  function serverNow() {
    return window.__mgyServerNow ? window.__mgyServerNow() : Date.now();
  }

  function fmtSubMinuteCountdown() {
    if (IS_EN || IS_DE || IS_PL) return "<1m";
    if (IS_RU) return "<1м";
    if (IS_FR || IS_IT || IS_ES || IS_PT_BR || IS_MS) return "<1min";
    if (IS_ID) return "<1mnt";
    if (IS_TH) return "<1น.";
    if (IS_AR) return "\u2066<1د\u2069";
    if (IS_UK) return "<1хв";
    if (IS_HE) return "\u2066<1ד׳\u2069";
    if (IS_VI) return "<1p";
    if (IS_KO) return "<1분";
    if (IS_TR) return "<1dk";
    return "<1分";
  }

  function formatResetFriendlyLabel(raw) {
    const s = String(raw || "").trim();
    if (!s) return "";
    const low = s.toLowerCase();
    if (s === "已就绪" || s === "就绪" || s === "已就緒" || s === "就緒" || low === "ready") {
      return pick20(
        "已就绪", "已就緒", "Ready", "準備完了", "Hazır", "Sẵn sàng", "준비됨", "Pronto",
        "Готово", "Listo", "Bereit", "Prêt", "Siap", "พร้อมใช้งาน", "Pronto", "Gotowe",
        "جاهز", "Готово", "מוכן", "Sedia"
      );
    }
    if (s === "未知" || low === "unknown") {
      return pick20(
        "未知", "未知", "Unknown", "不明", "Bilinmiyor", "Không rõ", "알 수 없음", "Desconhecido",
        "Неизвестно", "Desconocido", "Unbekannt", "Inconnu", "Tidak diketahui", "ไม่ทราบ",
        "Sconosciuto", "Nieznane", "غير معروف", "Невідомо", "לא ידוע", "Tidak diketahui"
      );
    }
    if (s === "配额充足" || s === "配額充足") {
      return pick20(
        "配额充足", "配額充足", "Sufficient", "残枠十分", "Yeterli", "Đủ hạn mức", "충분", "Suficiente",
        "Достаточно", "Suficiente", "Ausreichend", "Suffisant", "Cukup", "เพียงพอ", "Sufficiente",
        "Wystarczający", "كافية", "Достатньо", "מספקת", "Mencukupi"
      );
    }
    if (low === "<1m") {
      return fmtSubMinuteCountdown();
    }
    if (!IS_ZH && !IS_ZH_HANT && !IS_JA && /[\u4e00-\u9fff]/.test(s)) {
      return "";
    }
    return s;
  }

  function fmtCountdown(iso) {
    if (!iso) return "";
    const ts = Date.parse(iso);
    if (!Number.isFinite(ts)) return "";
    const diff = Math.max(0, Math.floor((ts - serverNow()) / 1000));
    if (diff <= 0) return "";
    if (diff < 60) return fmtSubMinuteCountdown();
    const d = Math.floor(diff / 86400);
    const h = Math.floor((diff % 86400) / 3600);
    const m = Math.floor((diff % 3600) / 60);
    if (IS_EN || IS_PT_BR || IS_ES) return d > 0 ? `${d}d ${h}h` : (h > 0 ? `${h}h ${m}m` : `${m}m`);
    if (IS_RU) return d > 0 ? `${d}д ${h}ч` : (h > 0 ? `${h}ч ${m}м` : `${m}м`);
    if (IS_DE) return d > 0 ? `${d}T ${h}h` : (h > 0 ? `${h}h ${m}m` : `${m}m`);
    if (IS_FR) return d > 0 ? `${d}j ${h}h` : (h > 0 ? `${h}h ${m}min` : `${m}min`);
    if (IS_ID) return d > 0 ? `${d}hr ${h}j` : (h > 0 ? `${h}j ${m}mnt` : `${m}mnt`);
    if (IS_TH) return d > 0 ? `${d}วัน ${h}ชม.` : (h > 0 ? `${h}ชม. ${m}น.` : `${m}น.`);
    if (IS_IT) return d > 0 ? `${d}g ${h}h` : (h > 0 ? `${h}h ${m}min` : `${m}min`);
    if (IS_PL) return d > 0 ? `${d}d ${h}g` : (h > 0 ? `${h}g ${m}m` : `${m}m`);
    if (IS_AR) return d > 0 ? `${d}ي ${h}س` : (h > 0 ? `${h}س ${m}د` : `${m}د`);
    if (IS_UK) return d > 0 ? `${d}д ${h}год` : (h > 0 ? `${h}год ${m}хв` : `${m}хв`);
    if (IS_HE) return d > 0 ? `${d}י׳ ${h}ש׳` : (h > 0 ? `${h}ש׳ ${m}ד׳` : `${m}ד׳`);
    if (IS_MS) return d > 0 ? `${d}hr ${h}j` : (h > 0 ? `${h}j ${m}min` : `${m}min`);
    if (IS_VI) return d > 0 ? `${d}ng ${h}g` : (h > 0 ? `${h}g ${m}p` : `${m}p`);
    if (IS_KO) return d > 0 ? `${d}일 ${h}시간` : (h > 0 ? `${h}시간 ${m}분` : `${m}분`);
    if (IS_TR) return d > 0 ? `${d}g ${h}sa` : (h > 0 ? `${h}sa ${m}dk` : `${m}dk`);
    if (IS_JA) return d > 0 ? `${d}日${h}時間` : (h > 0 ? `${h}時間${m}分` : `${m}分`);
    const uH = IS_ZH_HANT ? "時" : "时";
    return d > 0 ? `${d}天${h}${uH}` : (h > 0 ? `${h}${uH}${m}分` : `${m}分`);
  }

  function getActiveCascadeId() {
    const m = location.pathname.match(/\/c\/([0-9a-fA-F-]{8,})/);
    return m ? m[1] : "";
  }

  function maskEmailAddr(email, masked) {
    const s = String(email || "");
    if (!masked || !s.includes("@")) return s;
    const [u, dom] = s.split("@");
    const head = u.slice(0, Math.min(2, u.length));
    const tail = u.length > 3 ? u.slice(-1) : "";
    return `${head}***${tail}@${dom}`;
  }

  function pctColor(pct, invertForUsage) {
    if (invertForUsage) {
      if (pct >= 85) return "var(--mgy-red-text)";
      if (pct >= 62) return "var(--mgy-orange-text)";
      return "var(--mgy-green-text)";
    }
    if (pct <= 15) return "var(--mgy-red-text)";
    if (pct < 40) return "var(--mgy-orange-text)";
    return "var(--mgy-green-text)";
  }

  function contextRingSvg(pct, color) {
    const r = 5.5;
    const c = 2 * Math.PI * r;
    const clamped = Math.max(0, Math.min(100, Number(pct || 0)));
    const dash = (clamped / 100) * c;
    return `<svg width="13" height="13" viewBox="0 0 16 16" style="flex:0 0 auto;transform:rotate(-90deg);"><circle cx="8" cy="8" r="${r}" fill="none" stroke="currentColor" stroke-opacity="0.22" stroke-width="2"/><circle cx="8" cy="8" r="${r}" fill="none" stroke="${color}" stroke-width="2" stroke-linecap="round" stroke-dasharray="${dash.toFixed(2)} ${c.toFixed(2)}"/></svg>`;
  }

