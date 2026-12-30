(function () {
  "use strict";

  const enc = new TextEncoder();
  const dec = new TextDecoder();
  const tr = (s) => (typeof window.t === "function" ? window.t(s) : s);
  const HEADER_DEVICE_ID = "X-Mgy-E2EE-Device";
  const HEADER_ACCEPT_ENC = "X-Mgy-E2EE-Enc";
  const HEADER_CAPS = "X-Mgy-E2EE-Caps";
  const CAP_WS_SEQ1 = "ws-seq1";
  const SUPPORTS_DEFLATE_RAW = (() => {
    try {
      if (typeof DecompressionStream !== "function") return false;
      new DecompressionStream("deflate-raw");
      return true;
    } catch (_) {
      return false;
    }
  })();

  const elDot = document.getElementById("live-dot");
  const elTitle = document.getElementById("share-title");
  const elSub = document.getElementById("share-sub");
  const elMode = document.getElementById("mode-pill");
  const elTTL = document.getElementById("ttl-pill");
  const elClipNote = document.getElementById("clip-note");
  const elStateView = document.getElementById("state-view");
  const elStateIcon = document.getElementById("state-icon");
  const elStateTitle = document.getElementById("state-title");
  const elStateDesc = document.getElementById("state-desc");
  const elStatePill = document.getElementById("state-pill");
  const elMessages = document.getElementById("messages-list");
  const elBottom = document.getElementById("bottom-area");
  const elQueueBanner = document.getElementById("queue-banner");
  const elQueueText = document.getElementById("queue-banner-text");
  const elQueueCount = document.getElementById("queue-banner-count");
  const elWaitBanner = document.getElementById("wait-banner");
  const elQCard = document.getElementById("question-card");
  const elComposerWrap = document.getElementById("composer-wrap");
  const elInput = document.getElementById("guest-input");
  const elSend = document.getElementById("btn-send");
  const elHint = document.getElementById("composer-hint");
  const elTurns = document.getElementById("turn-counter");
  const elRoBanner = document.getElementById("ro-banner");
  const elToast = document.getElementById("toast");

  let creds = null; // In-memory ONLY: { deviceId, token, keyB64, aesKey }
  let shareState = null;
  let lastMessages = [];
  let lastQueued = [];
  let lastPending = null;
  let isCascadeRunning = false;
  let useE2EE = false;
  let activeWS = null;
  let wsConnectSeq = 0;
  let refreshSeq = 0;
  let renewPollInFlight = false;
  let reconnectTimer = null;
  let renewPollTimer = null;
  let countdownTimer = null;
  let clockOffsetMs = 0;
  let toastTimer = null;
  let lastRenderedQuestionSig = "";
  let lastRenderedMessagesHTML = "";
  let lastRowHtmls = [];
  let reconnectAttempt = 0;
  const rowRenderCache = new Map();
  const ROW_RENDER_CACHE_MAX = 400;
  const GUEST_REVOKE_CLOSE_CODES = new Set([4401, 4001, 4003]);
  const GUEST_REVOKE_CLOSE_REASONS = new Set([
    "e2ee_open_decrypt_failed",
    "device_revoked",
    "devices_cleared",
    "invalid_auth",
    "share_revoked",
  ]);
  const guestServerCaps = new Set();

  function parseGuestStrictIPv4(h) {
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

  function isGuestLocalHost(host) {
    const h = String(host || "").toLowerCase();
    if (!h) return true;
    if (h === "localhost" || h === "::1" || h === "[::1]" || h.endsWith(".local")) return true;
    const ipv4 = parseGuestStrictIPv4(h);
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

  function isGuestRelayOrigin() {
    return location.protocol === "https:" && !isGuestLocalHost(location.hostname);
  }

  function observeGuestCaps(resp) {
    try {
      const raw = resp && resp.headers && typeof resp.headers.get === "function" ? resp.headers.get(HEADER_CAPS) : "";
      if (!raw) return;
      raw.split(",").forEach((tok) => {
        const clean = tok.trim().toLowerCase();
        if (clean) guestServerCaps.add(clean);
      });
    } catch (_) {}
  }

  function clearReconnectTimer() {
    if (reconnectTimer) {
      clearTimeout(reconnectTimer);
      reconnectTimer = null;
    }
  }

  function nextReconnectBackoffMs() {
    const exp = Math.min(reconnectAttempt, 4);
    reconnectAttempt += 1;
    return Math.min(30000, Math.round(2500 * Math.pow(2, exp)));
  }

  function scheduleReconnect(delayMs) {
    clearReconnectTimer();
    if (!creds) return;
    const waitMs = (typeof delayMs === "number" && Number.isFinite(delayMs) && delayMs > 0)
      ? delayMs
      : nextReconnectBackoffMs();
    reconnectTimer = setTimeout(() => {
      reconnectTimer = null;
      refreshStateAndReconnect();
    }, waitMs);
  }

  function handleWsClosePolicy(ev) {
    const code = ev && typeof ev.code === "number" ? ev.code : 0;
    const reason = ev && typeof ev.reason === "string" ? ev.reason.trim() : "";
    const lowerReason = reason.toLowerCase();
    if (GUEST_REVOKE_CLOSE_CODES.has(code) || (code === 1008 && GUEST_REVOKE_CLOSE_REASONS.has(lowerReason))) {
      enterRevokedState();
      return;
    }
    let overrideDelay = 0;
    if (reason.startsWith("e2ee_replay_clock_skew:")) {
      const parsedTs = parseInt(reason.slice("e2ee_replay_clock_skew:".length), 10);
      if (Number.isFinite(parsedTs) && parsedTs > 0) {
        clockOffsetMs = parsedTs - Date.now();
        overrideDelay = 300;
      }
    } else if (code === 4429 || lowerReason.startsWith("e2ee_decrypt_rate_limited:")) {
      const parsedSec = parseInt(lowerReason.split(":")[1] || "", 10);
      const retrySec = Math.min(Math.max(Number.isFinite(parsedSec) && parsedSec > 0 ? parsedSec : 60, 1), 120);
      overrideDelay = retrySec * 1000;
    }
    if (creds && shareState && shareState.status === "active") {
      scheduleReconnect(overrideDelay);
    }
  }

  function stopCountdownTimer() {
    if (countdownTimer) {
      clearInterval(countdownTimer);
      countdownTimer = null;
    }
  }

  function showToast(msg) {
    if (!elToast) return;
    elToast.textContent = String(msg || "");
    elToast.classList.remove("hidden");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => elToast.classList.add("hidden"), 2400);
  }

  function b64UrlDecode(str) {
    let s = String(str || "").replace(/-/g, "+").replace(/_/g, "/");
    while (s.length % 4 !== 0) s += "=";
    const bin = atob(s);
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
    return out;
  }

  function b64StdEncode(bytes) {
    let bin = "";
    for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
    return btoa(bin);
  }

  function b64StdDecode(str) {
    const bin = atob(str);
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
    return out;
  }

  function randomId() {
    const b = new Uint8Array(12);
    crypto.getRandomValues(b);
    return Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
  }

  function frameAad(deviceId, dir) {
    return enc.encode("mgy-e2ee-v1:" + String(deviceId || "").trim() + ":" + dir);
  }

  function frameSeqAad(deviceId, dir, seq) {
    return enc.encode("mgy-e2ee-v1:" + String(deviceId || "").trim() + ":" + dir + ":" + seq);
  }

  async function aesEncrypt(aesKey, plainBytes, aad) {
    const nonce = new Uint8Array(12);
    crypto.getRandomValues(nonce);
    const ct = new Uint8Array(
      await crypto.subtle.encrypt({ name: "AES-GCM", iv: nonce, additionalData: aad }, aesKey, plainBytes)
    );
    const out = new Uint8Array(12 + ct.length);
    out.set(nonce, 0);
    out.set(ct, 12);
    return out;
  }

  async function aesDecrypt(aesKey, sealedBytes, aad) {
    if (!sealedBytes || sealedBytes.length < 28) throw new Error("truncated ciphertext");
    const nonce = sealedBytes.subarray(0, 12);
    const ct = sealedBytes.subarray(12);
    return new Uint8Array(
      await crypto.subtle.decrypt({ name: "AES-GCM", iv: nonce, additionalData: aad }, aesKey, ct)
    );
  }

  async function inflateRawBytes(bytes) {
    const ds = new DecompressionStream("deflate-raw");
    const stream = new Blob([bytes]).stream().pipeThrough(ds);
    return new Uint8Array(await new Response(stream).arrayBuffer());
  }

  async function guestFetch(path, opts) {
    if (!creds) return { status: 401, json: { error: "unauthorized" }, text: "" };
    const method = (opts && opts.method) || "GET";
    const bodyStr = opts && opts.body !== undefined ? String(opts.body) : "";
    const headers = { Authorization: "Bearer " + creds.token };
    if (bodyStr) headers["Content-Type"] = "application/json";

    if (!useE2EE || !creds.aesKey) {
      if (isGuestRelayOrigin()) {
        return { status: 401, json: { error: "e2ee_required" }, text: "" };
      }
      const res = await fetch(path, {
        method,
        credentials: "omit",
        headers,
        body: bodyStr || undefined,
      });
      const text = await res.text();
      let json = null;
      try { json = JSON.parse(text); } catch (_) {}
      return { status: res.status, json, text };
    }

    const doEnc = async (retried) => {
      const inner = {
        m: method,
        p: path,
        h: headers,
        ts: Date.now() + clockOffsetMs,
        id: randomId(),
      };
      if (bodyStr) inner.b = b64StdEncode(enc.encode(bodyStr));
      const sealed = await aesEncrypt(creds.aesKey, enc.encode(JSON.stringify(inner)), frameAad(creds.deviceId, "c2s"));
      const resp = await fetch("/api/v1/e2ee/rpc", {
        method: "POST",
        credentials: "omit",
        headers: {
          "Content-Type": "application/octet-stream",
          [HEADER_DEVICE_ID]: creds.deviceId,
          [HEADER_ACCEPT_ENC]: SUPPORTS_DEFLATE_RAW ? "bin2,flate" : "bin2",
        },
        body: sealed,
      });
      observeGuestCaps(resp);
      if (resp.status !== 200) {
        const txt = await resp.text();
        let js = null;
        try { js = JSON.parse(txt); } catch (_) {}
        if (resp.status === 401 && !retried && js && js.error === "e2ee_replay_clock_skew" && js.server_ts_ms > 0) {
          clockOffsetMs = js.server_ts_ms - Date.now();
          return doEnc(true);
        }
        return { status: resp.status, json: js, text: txt };
      }
      const encResp = new Uint8Array(await resp.arrayBuffer());
      const plain = await aesDecrypt(creds.aesKey, encResp, frameAad(creds.deviceId, "s2c"));
      let status = 200;
      let rawBody = new Uint8Array(0);
      if (plain.length > 0 && (plain[0] === 0x01 || plain[0] === 0x02)) {
        const unpacked = plain[0] === 0x02 ? await inflateRawBytes(plain.subarray(1)) : plain.subarray(1);
        if (unpacked.byteLength < 4) {
          throw new Error("truncated E2EE binary envelope");
        }
        const dv = new DataView(unpacked.buffer, unpacked.byteOffset, unpacked.byteLength);
        const metaLen = dv.getUint32(0, false);
        if (metaLen > unpacked.byteLength - 4) {
          throw new Error("malformed E2EE binary envelope length");
        }
        const meta = JSON.parse(dec.decode(unpacked.subarray(4, 4 + metaLen)));
        status = meta.s || 200;
        rawBody = unpacked.subarray(4 + metaLen);
      } else {
        const obj = JSON.parse(dec.decode(plain));
        status = obj.s || 200;
        rawBody = obj.b ? b64StdDecode(obj.b) : new Uint8Array(0);
      }
      const text = dec.decode(rawBody);
      let json = null;
      try { json = JSON.parse(text); } catch (_) {}
      return { status, json, text };
    };
    return doEnc(false);
  }

  function formatTTL(sec) {
    const s = Math.max(0, Math.floor(sec || 0));
    const h = Math.floor(s / 3600);
    const m = Math.floor((s % 3600) / 60);
    const r = s % 60;
    if (h > 0) return `${h}:${String(m).padStart(2, "0")}`;
    return `${String(m).padStart(2, "0")}:${String(r).padStart(2, "0")}`;
  }

  function escHtml(s) {
    return String(s || "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function renderSimpleMarkdown(md) {
    const src = String(md || "").replace(/\u0000/g, "");
    const codeBlocks = [];
    let tmp = src.replace(/```([\w-]*)\n([\s\S]*?)```/g, (_, lang, code) => {
      const idx = codeBlocks.length;
      codeBlocks.push(`<pre><code>${escHtml(code.replace(/\n$/, ""))}</code></pre>`);
      return `\u0000CODE${idx}\u0000`;
    });
    const lines = tmp.split("\n");
    const out = [];
    let inList = false;
    for (let i = 0; i < lines.length; i++) {
      let line = lines[i];
      if (/^\u0000CODE\d+\u0000$/.test(line.trim())) {
        if (inList) { out.push("</ul>"); inList = false; }
        out.push(line.trim());
        continue;
      }
      const li = line.match(/^\s*[-*•]\s+(.*)$/);
      if (li) {
        if (!inList) { out.push('<ul dir="auto">'); inList = true; }
        out.push(`<li dir="auto">${inlineMd(li[1])}</li>`);
        continue;
      }
      if (inList) { out.push("</ul>"); inList = false; }
      if (!line.trim()) continue;
      const h = line.match(/^(#{1,4})\s+(.*)$/);
      if (h) {
        out.push(`<p dir="auto"><strong>${inlineMd(h[2])}</strong></p>`);
      } else {
        out.push(`<p dir="auto">${inlineMd(line)}</p>`);
      }
    }
    if (inList) out.push("</ul>");
    return out.join("").replace(/\u0000CODE(\d+)\u0000/g, (_, idx) => codeBlocks[Number(idx)] || "");
  }

  function inlineMd(text) {
    const inlineCodes = [];
    const clean = String(text || "").replace(/\u0000/g, "");
    const escaped = escHtml(clean).replace(/`([^`]+)`/g, (_, code) => {
      const idx = inlineCodes.length;
      inlineCodes.push(`<code>${code}</code>`);
      return `\u0000ICODE${idx}\u0000`;
    });
    return escaped
      .replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>")
      .replace(/\*([^*]+)\*/g, "<em>$1</em>")
      .replace(/\u0000ICODE(\d+)\u0000/g, (_, idx) => inlineCodes[Number(idx)] || "");
  }

  function setCenterState(kind, icon, title, desc, pillText) {
    lastRenderedMessagesHTML = "";
    lastRowHtmls = [];
    elMessages.classList.add("hidden");
    elBottom.classList.add("hidden");
    elClipNote.classList.add("hidden");
    elStateView.classList.remove("hidden");
    elStateIcon.className = "state-icon" + (kind ? " " + kind : "");
    elStateIcon.textContent = icon;
    elStateTitle.textContent = title;
    elStateDesc.textContent = desc;
    if (pillText) {
      elStatePill.textContent = pillText;
      elStatePill.classList.remove("hidden");
    } else {
      elStatePill.classList.add("hidden");
    }
  }

  function updateHeader() {
    if (!shareState) return;
    const st = shareState.status || "active";
    const mode = shareState.mode || "collaborate";
    const perm = shareState.permission_mode || shareState.permissionMode || "strict";
    elTitle.textContent = shareState.title || tr("共享对话");
    if (st === "expired") {
      elDot.className = "dot exp";
      elMode.className = "pill exp";
      elMode.textContent = tr("已暂停");
      elTTL.textContent = "00:00";
      elSub.textContent = tr("授权已到期暂停 · 等待会话主延续");
      return;
    }
    if (st === "revoked") {
      elDot.className = "dot rev";
      elMode.className = "pill rev";
      elMode.textContent = tr("已撤销");
      elTTL.textContent = "--:--";
      elSub.textContent = tr("分享链接已永久失效");
      return;
    }
    const isRo = mode === "readonly";
    elDot.className = "dot" + (isRo ? " ro" : "");
    elMode.className = "pill" + (isRo ? " ro" : (perm === "auto" || perm === "turbo" ? " auto" : ""));
    elMode.textContent = isRo ? tr("仅围观") : (perm === "turbo" ? tr("Turbo 协作") : (perm === "auto" ? tr("Auto 协作") : tr("审批协作")));
    elSub.textContent = isRo ? tr("实时同步中 · 当前仅可查看") : tr("端到端加密 · 审批操作由机主 App 确认");
    elTTL.textContent = formatTTL(shareState.remaining_seconds ?? shareState.remainingSeconds ?? 0);
  }

  function renderMessages() {
    elStateView.classList.add("hidden");
    elMessages.classList.remove("hidden");
    elBottom.classList.remove("hidden");
    elClipNote.classList.remove("hidden");
    if (shareState && (shareState.from_turn_number || shareState.fromTurnNumber)) {
      const tn = shareState.from_turn_number || shareState.fromTurnNumber;
      elClipNote.textContent = tr("此对话从机主选定的第 %d 轮起共享 · 更早历史已在服务端隐藏").replace("%d", String(tn));
    } else {
      elClipNote.textContent = tr("此对话从机主选定轮次起共享 · 更早历史已在服务端隐藏");
    }

    const langKey = window.I18n?.getLanguage?.() || "";
    const renderRowHtml = (m) => {
      const cacheKey = m.type === "user"
        ? `u|${m.text || m.content || ""}`
        : m.type === "agent"
          ? `a|${m.text || m.content || ""}`
          : m.type === "tools"
            ? `t|${langKey}|${m.focusText || ""}|${m.toolCount || 0}`
            : m.type === "error"
              ? `e|${langKey}|${m.text || ""}`
              : "";
      if (!cacheKey) return "";
      const hit = rowRenderCache.get(cacheKey);
      if (hit !== undefined) return hit;
      let built = "";
      if (m.type === "user") {
        built = `<div class="row user"><div class="bubble">${escHtml(m.text || m.content || "")}</div></div>`;
      } else if (m.type === "agent") {
        built = `<div class="row agent"><div class="bubble">${renderSimpleMarkdown(m.text || m.content || "")}</div></div>`;
      } else if (m.type === "tools") {
        const label = m.focusText || (m.toolCount ? tr("执行了 %d 项工具步骤").replace("%d", String(m.toolCount)) : tr("正在处理中…"));
        built = `<div class="tool-chip">⚙️ ${escHtml(label)}</div>`;
      } else if (m.type === "error") {
        built = `<div class="tool-chip">⚠️ ${escHtml(m.text || tr("执行出现异常"))}</div>`;
      }
      if (rowRenderCache.size >= ROW_RENDER_CACHE_MAX) {
        const oldest = rowRenderCache.keys().next().value;
        rowRenderCache.delete(oldest);
      }
      rowRenderCache.set(cacheKey, built);
      return built;
    };

    const rowHtmls = [];
    for (const m of lastMessages) {
      const rowHtml = renderRowHtml(m);
      if (rowHtml) rowHtmls.push(rowHtml);
    }
    if (isCascadeRunning) {
      rowHtmls.push(`<div class="tool-chip">● ${escHtml(tr("AI 正在思考与回复中…"))}</div>`);
    }
    const nextHTML = rowHtmls.join("");
    if (nextHTML !== lastRenderedMessagesHTML) {
      const nearBottom = !lastRenderedMessagesHTML || (elMessages.scrollHeight - elMessages.scrollTop - elMessages.clientHeight < 90);
      const canPatchIncremental =
        lastRowHtmls.length > 0 &&
        typeof elMessages.insertAdjacentHTML === "function" &&
        typeof elMessages.replaceChild === "function" &&
        typeof elMessages.removeChild === "function" &&
        elMessages.children &&
        elMessages.children.length === lastRowHtmls.length;
      if (canPatchIncremental) {
        const common = Math.min(lastRowHtmls.length, rowHtmls.length);
        for (let i = 0; i < common; i++) {
          if (rowHtmls[i] !== lastRowHtmls[i]) {
            const tmp = document.createElement("div");
            tmp.innerHTML = rowHtmls[i];
            if (tmp.firstElementChild && elMessages.children[i]) {
              elMessages.replaceChild(tmp.firstElementChild, elMessages.children[i]);
            }
          }
        }
        if (rowHtmls.length > lastRowHtmls.length) {
          elMessages.insertAdjacentHTML("beforeend", rowHtmls.slice(lastRowHtmls.length).join(""));
        } else {
          while (elMessages.children.length > rowHtmls.length && elMessages.lastElementChild) {
            elMessages.removeChild(elMessages.lastElementChild);
          }
        }
      } else {
        elMessages.innerHTML = nextHTML;
      }
      lastRenderedMessagesHTML = nextHTML;
      lastRowHtmls = rowHtmls;
      if (nearBottom) {
        elMessages.scrollTop = elMessages.scrollHeight;
      }
    }
    renderBottomControls();
  }

  function formatQueuedCount(count) {
    const n = Math.max(0, Number(count) || 0);
    const lang = window.I18n?.getLanguage?.() || "";
    if (lang === "ar") {
      if (n === 1) return "رسالة واحدة";
      if (n === 2) return "رسالتان";
      const mod100 = n % 100;
      return mod100 >= 3 && mod100 <= 10 ? `${n} رسائل` : `${n} رسالة`;
    }
    if (lang === "he") {
      return n === 1 ? "הודעה אחת" : `${n} הודעות`;
    }
    return tr("%d 条").replace("%d", String(n));
  }

  function renderBottomControls() {
    if (!shareState) return;
    const isRo = shareState.mode === "readonly";
    const turns = shareState.guest_turn_count ?? shareState.guestTurnCount ?? 0;
    const maxTurns = shareState.max_guest_turns ?? shareState.maxGuestTurns ?? 30;
    elTurns.textContent = `${turns} / ${maxTurns}`;

    if (lastQueued && lastQueued.length > 0 && !isRo) {
      elQueueBanner.classList.remove("hidden");
      const preview = lastQueued[lastQueued.length - 1].text || "";
      elQueueText.textContent = tr("排队等待合并：") + (preview ? `\u2068${preview}\u2069` : "");
      elQueueCount.textContent = formatQueuedCount(lastQueued.length);
    } else {
      elQueueBanner.classList.add("hidden");
    }

    const isHostWait = lastPending && lastPending.type === "host_approval_wait";
    elWaitBanner.classList.toggle("hidden", !isHostWait);

    const isAskQ = !isRo && lastPending && lastPending.type === "ask_question";
    if (isAskQ) {
      let sig = "";
      try {
        sig = JSON.stringify({
          lang: window.I18n?.getLanguage?.() || "",
          tid: lastPending.trajectoryId || "",
          si: lastPending.stepIndex,
          t: lastPending.title || "",
          q: lastPending.questions || null,
          o: lastPending.options || null,
          ms: Boolean(lastPending.isMultiSelect),
          wi: Boolean(lastPending.hasWriteIn),
        });
      } catch (_) {
        sig = String(lastPending.stepIndex ?? "") + ":" + String(lastPending.title || "");
      }
      if (sig !== lastRenderedQuestionSig) {
        lastRenderedQuestionSig = sig;
        renderQuestionCard(lastPending);
      }
      elQCard.classList.remove("hidden");
    } else {
      lastRenderedQuestionSig = "";
      elQCard.classList.add("hidden");
      elQCard.innerHTML = "";
    }

    elComposerWrap.classList.toggle("hidden", isRo);
    elRoBanner.classList.toggle("hidden", !isRo);
    elHint.textContent = isCascadeRunning ? tr("AI 正在回复，此时发送将自动进入排队队列") : tr("AI 回复中发消息会自动排队不打断");
  }

  function renderQuestionCard(pi) {
    const qList = Array.isArray(pi.questions) && pi.questions.length > 0
      ? pi.questions
      : [{ title: pi.title || tr("AI 提问"), options: pi.options || [], isMultiSelect: Boolean(pi.isMultiSelect), hasWriteIn: Boolean(pi.hasWriteIn) }];
    const q0 = qList[0];
    const selected = new Set();
    elQCard.innerHTML = "";

    const titleEl = document.createElement("div");
    titleEl.className = "q-title";
    titleEl.textContent = q0.title || pi.title || tr("请选择");
    elQCard.appendChild(titleEl);

    const optBtns = [];
    (q0.options || []).forEach((opt) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "q-opt";
      btn.textContent = opt.text || opt.label || opt.id;
      btn.addEventListener("click", () => {
        if (!q0.isMultiSelect) {
          selected.clear();
          optBtns.forEach((b) => b.classList.remove("selected"));
        }
        if (selected.has(opt.id)) {
          selected.delete(opt.id);
          btn.classList.remove("selected");
        } else {
          selected.add(opt.id);
          btn.classList.add("selected");
        }
      });
      optBtns.push(btn);
      elQCard.appendChild(btn);
    });

    let writeInput = null;
    if (q0.hasWriteIn || (q0.options || []).length === 0) {
      writeInput = document.createElement("input");
      writeInput.className = "q-write";
      writeInput.placeholder = pi.writeInPlaceholder || tr("补充你的想法…");
      elQCard.appendChild(writeInput);
    }

    const submitBtn = document.createElement("button");
    submitBtn.type = "button";
    submitBtn.className = "btn-primary";
    submitBtn.textContent = tr("提交回答");
    submitBtn.addEventListener("click", async () => {
      const writeVal = writeInput ? writeInput.value.trim() : "";
      if (selected.size === 0 && !writeVal) {
        showToast(tr("请先选择选项或填写回答"));
        return;
      }
      submitBtn.disabled = true;
      try {
        const res = await guestFetch("/gateway/cascade/interaction", {
          method: "POST",
          body: JSON.stringify({
            cascadeId: shareState.cascade_id || shareState.cascadeId,
            trajectoryId: pi.trajectoryId || shareState.cascade_id || shareState.cascadeId,
            stepIndex: pi.stepIndex,
            type: "ask_question",
            optionId: Array.from(selected)[0] || "",
            writeInResponse: writeVal,
            questionResponses: [{
              selectedOptionIds: Array.from(selected),
              writeInResponse: writeVal,
              skipped: false,
            }],
          }),
        });
        if (res.status === 410) {
          enterExpiredState();
        } else if (res.status === 401) {
          enterRevokedState();
        } else if (!creds || !shareState || shareState.status !== "active") {
          return;
        } else if (res.status >= 200 && res.status < 300) {
          showToast(tr("已提交回答"));
          lastPending = null;
          renderBottomControls();
        } else {
          showToast((res.json && res.json.error) || tr("提交失败"));
          submitBtn.disabled = false;
        }
      } catch (_) {
        if (!creds || !shareState || shareState.status !== "active") return;
        showToast(tr("网络异常，请重试"));
        submitBtn.disabled = false;
      }
    });
    elQCard.appendChild(submitBtn);
  }

  function closeActiveWS() {
    wsConnectSeq++;
    clearReconnectTimer();
    if (activeWS) {
      const ws = activeWS;
      activeWS = null;
      ws.onopen = null;
      ws.onmessage = null;
      ws.onclose = null;
      ws.onerror = null;
      try { ws.close(); } catch (_) {}
    }
  }

  function enterExpiredState() {
    refreshSeq++;
    closeActiveWS();
    if (shareState) {
      shareState.status = "expired";
      shareState.remaining_seconds = 0;
    }
    updateHeader();
    setCenterState(
      "exp",
      "⏱",
      tr("分享授权已到期暂停"),
      tr("本次分享已到达有效时间自动暂停。请提醒会话主在 App 顶部点击「一键延续 +2h」，延续后本页面将自动重连，无需重发链接。"),
      tr("等待会话主延续权限中…（自动检测重连）")
    );
    startRenewPoller();
  }

  function enterRevokedState() {
    refreshSeq++;
    closeActiveWS();
    stopRenewPoller();
    stopCountdownTimer();
    creds = null; // Wipe in-memory token & AES key immediately
    if (shareState) shareState.status = "revoked";
    updateHeader();
    setCenterState(
      "rev",
      "🔒",
      tr("分享已撤销或失效"),
      tr("会话主已撤销本次外链分享（或已超过宽限时间）。连接已断开，本页临时密钥已从内存清除。"),
      ""
    );
  }

  function stopRenewPoller() {
    if (renewPollTimer) {
      clearInterval(renewPollTimer);
      renewPollTimer = null;
    }
  }

  async function pollRenewOnce(myTimer) {
    if (renewPollTimer !== myTimer) return;
    if (!creds) { stopRenewPoller(); return; }
    if (typeof document !== "undefined" && document.visibilityState === "hidden") return;
    if (renewPollInFlight) return;
    renewPollInFlight = true;
    try {
      const res = await guestFetch("/gateway/guest/state", { method: "GET" });
      if (renewPollTimer !== myTimer || !creds) return;
      if (res.status === 401 || res.status === 403 || res.status === 404) {
        enterRevokedState();
        return;
      }
      if (res.status === 200 && res.json) {
        shareState = res.json;
        if (shareState.status === "active") {
          stopRenewPoller();
          showToast(tr("会话主已延续权限，正在重连…"));
          updateHeader();
          connectStream();
        }
      }
    } catch (_) {
    } finally {
      renewPollInFlight = false;
    }
  }

  function startRenewPoller() {
    stopRenewPoller();
    const myTimer = setInterval(() => {
      pollRenewOnce(myTimer);
    }, 4500);
    renewPollTimer = myTimer;
  }

  async function connectStream() {
    closeActiveWS();
    const mySeq = wsConnectSeq;
    if (!creds || !shareState || shareState.status !== "active") return;
    const cid = shareState.cascade_id || shareState.cascadeId;
    const wsProto = location.protocol === "https:" ? "wss:" : "ws:";

    if (useE2EE && creds.aesKey) {
      const ws = new WebSocket(`${wsProto}//${location.host}/api/v1/e2ee/ws?d=${encodeURIComponent(creds.deviceId)}`);
      ws.binaryType = "arraybuffer";
      activeWS = ws;
      const useSeq = guestServerCaps.has(CAP_WS_SEQ1);
      let s2cSeq = 0;
      let recvChain = Promise.resolve();
      ws.onopen = async () => {
        if (activeWS !== ws || !creds || !creds.aesKey) return;
        try {
          const openFrame = {
            path: `/gateway/cascade/stream?cascadeId=${encodeURIComponent(cid)}&format=messages`,
            headers: { Authorization: "Bearer " + creds.token },
            ts: Date.now() + clockOffsetMs,
            id: randomId(),
          };
          if (SUPPORTS_DEFLATE_RAW) openFrame.enc = "flate";
          if (useSeq) openFrame.seq = "v1";
          const f0 = await aesEncrypt(creds.aesKey, enc.encode(JSON.stringify(openFrame)), frameAad(creds.deviceId, "ws-open"));
          if (activeWS === ws && ws.readyState === WebSocket.OPEN) ws.send(f0);
        } catch (_) {
          if (activeWS === ws) {
            try { ws.close(1008, "e2ee_open_failed"); } catch (__) {}
          }
        }
      };
      ws.onmessage = (ev) => {
        const rawData = ev.data;
        recvChain = recvChain.then(async () => {
          if (activeWS !== ws || !creds || !creds.aesKey) return;
          let seq = 0;
          let parsedFrame = null;
          try {
            const buf = rawData instanceof ArrayBuffer ? new Uint8Array(rawData) : new Uint8Array(await rawData.arrayBuffer());
            if (activeWS !== ws || !creds || !creds.aesKey) return;
            seq = s2cSeq++;
            const aad = useSeq
              ? frameSeqAad(creds.deviceId, "ws-s2c", seq)
              : frameAad(creds.deviceId, "ws-s2c");
            const plain = await aesDecrypt(creds.aesKey, buf, aad);
            if (!plain || plain.length < 2) return;
            const hb = plain[0];
            const comp = (hb & 0x80) !== 0;
            const body = comp ? await inflateRawBytes(plain.subarray(1)) : plain.subarray(1);
            parsedFrame = JSON.parse(dec.decode(body));
          } catch (_) {
            if (activeWS !== ws) return;
            if (useSeq && seq === 0) {
              guestServerCaps.delete(CAP_WS_SEQ1);
            }
            try { ws.close(1008, "e2ee_decrypt_failed"); } catch (__) {}
            return;
          }
          if (activeWS === ws && parsedFrame) {
            try {
              handleStreamFrame(parsedFrame);
            } catch (_) {}
          }
        });
      };
      ws.onclose = (ev) => {
        if (activeWS !== ws) return;
        activeWS = null;
        handleWsClosePolicy(ev);
      };
      return;
    }

    if (isGuestRelayOrigin()) {
      enterRevokedState();
      return;
    }

    // Direct HTTP LAN fallback: exchange one-time WS ticket
    let tickRes;
    try {
      tickRes = await guestFetch("/api/v1/auth/ws-ticket", { method: "POST" });
    } catch (_) {
      if (mySeq === wsConnectSeq && creds && shareState && shareState.status === "active") {
        scheduleReconnect();
      }
      return;
    }
    if (mySeq !== wsConnectSeq || !creds || !shareState || shareState.status !== "active") return;
    if (tickRes.status === 410) { enterExpiredState(); return; }
    if (tickRes.status >= 500) { scheduleReconnect(); return; }
    if (tickRes.status !== 200 || !tickRes.json || !tickRes.json.ticket) { enterRevokedState(); return; }
    const ws = new WebSocket(`${wsProto}//${location.host}/gateway/cascade/stream?cascadeId=${encodeURIComponent(cid)}&format=messages&ticket=${encodeURIComponent(tickRes.json.ticket)}`);
    activeWS = ws;
    ws.onmessage = (ev) => {
      if (activeWS !== ws) return;
      try { handleStreamFrame(JSON.parse(ev.data)); } catch (_) {}
    };
    ws.onclose = (ev) => {
      if (activeWS !== ws) return;
      activeWS = null;
      handleWsClosePolicy(ev);
    };
  }

  function handleStreamFrame(frame) {
    if (!frame || typeof frame !== "object") return;
    reconnectAttempt = 0;
    if (frame.type === "noop" || frame.type === "progress") return;
    if (frame.type === "guest_state") {
      if (frame.status === "expired") { enterExpiredState(); return; }
      if (frame.status === "revoked") { enterRevokedState(); return; }
    }
    if (frame.guestShare) {
      shareState = Object.assign({}, shareState || {}, {
        share_id: frame.guestShare.shareId,
        cascade_id: frame.guestShare.cascadeId,
        from_step_index: frame.guestShare.fromStepIndex,
        from_turn_number: frame.guestShare.fromTurnNumber,
        title: frame.guestShare.title,
        mode: frame.guestShare.mode,
        status: frame.guestShare.status,
        permission_mode: frame.guestShare.permissionMode,
        remaining_seconds: frame.guestShare.remainingSeconds,
        guest_turn_count: frame.guestShare.guestTurnCount,
        max_guest_turns: frame.guestShare.maxGuestTurns,
      });
      if (shareState.status === "expired") { enterExpiredState(); return; }
      if (shareState.status === "revoked") { enterRevokedState(); return; }
      if (shareState.status === "active") { stopRenewPoller(); }
    }
    if (Array.isArray(frame.messages)) lastMessages = frame.messages;
    if (Array.isArray(frame.queuedMessages)) lastQueued = frame.queuedMessages;
    lastPending = frame.pendingInteraction || null;
    isCascadeRunning = String(frame.status || "").toUpperCase() === "CASCADE_RUN_STATUS_RUNNING";
    updateHeader();
    renderMessages();
  }

  async function refreshStateAndReconnect() {
    clearReconnectTimer();
    if (!creds) return;
    const myRefreshSeq = ++refreshSeq;
    try {
      const res = await guestFetch("/gateway/guest/state", { method: "GET" });
      if (myRefreshSeq !== refreshSeq || !creds) return;
      if (res.status === 410) {
        enterExpiredState();
        return;
      }
      if (res.status === 401 || res.status === 403 || res.status === 404) {
        enterRevokedState();
        return;
      }
      if (res.status === 200 && res.json) {
        shareState = res.json;
        updateHeader();
        if (shareState.status === "expired") {
          enterExpiredState();
        } else if (shareState.status === "active") {
          stopRenewPoller();
          connectStream();
        } else {
          enterRevokedState();
        }
      } else {
        scheduleReconnect();
      }
    } catch (_) {
      if (myRefreshSeq === refreshSeq && creds) {
        scheduleReconnect();
      }
    }
  }

  async function sendGuestMessage() {
    if (!creds || !shareState || shareState.status !== "active" || shareState.mode === "readonly") return;
    const text = (elInput.value || "").trim();
    if (!text) return;
    if (text.length > 4000) {
      showToast(tr("单条消息最多 4000 字"));
      return;
    }
    elSend.disabled = true;
    try {
      const res = await guestFetch("/gateway/guest/message", {
        method: "POST",
        body: JSON.stringify({ text }),
      });
      if (res.status === 200 || res.status === 202) {
        elInput.value = "";
        elInput.style.height = "auto";
        if (res.json) {
          shareState.guest_turn_count = res.json.guest_turn_count ?? shareState.guest_turn_count;
          if (res.json.queued) {
            showToast(tr("AI 正在回复，消息已自动排队合并"));
          }
        }
        renderBottomControls();
      } else if (res.status === 410) {
        enterExpiredState();
      } else if (res.status === 401) {
        enterRevokedState();
      } else {
        showToast((res.json && (res.json.message || res.json.error)) || tr("发送失败"));
      }
    } catch (_) {
      showToast(tr("发送失败，请检查网络"));
    } finally {
      elSend.disabled = false;
    }
  }

  elSend.addEventListener("click", sendGuestMessage);
  elInput.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
      e.preventDefault();
      sendGuestMessage();
    }
  });
  elInput.addEventListener("input", () => {
    elInput.style.height = "auto";
    elInput.style.height = Math.min(elInput.scrollHeight, 120) + "px";
  });

  function syncStaticGuestI18n() {
    if (typeof document !== "undefined") {
      document.title = tr("Multigravity · 共享对话");
      if (window.I18n && typeof window.I18n.translateDOM === "function") {
        window.I18n.translateDOM(document, true);
      }
    }
    if (shareState) {
      updateHeader();
      if (!elMessages.classList.contains("hidden")) {
        renderMessages();
      }
    }
  }

  if (typeof window.addEventListener === "function") {
    window.addEventListener("mgy:languagechange", syncStaticGuestI18n);
  }
  if (typeof document !== "undefined" && typeof document.addEventListener === "function") {
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "visible" && renewPollTimer) {
        pollRenewOnce(renewPollTimer);
      }
    });
  }

  async function bootstrap() {
    if (window.I18n && typeof window.I18n.ready === "function") {
      try { await window.I18n.ready(); } catch (_) {}
      syncStaticGuestI18n();
    }
    const hash = window.location.hash || "";
    const m = hash.match(/[#&]g=([^&]+)/);
    if (!m || !m[1]) {
      setCenterState("rev", "🔗", tr("分享链接无效或缺少密钥"), tr("请确认完整复制了会话主发来的分享链接（含 #g= 密钥片段）。"), "");
      return;
    }
    // Scrub fragment immediately from URL bar & browser history.
    try {
      history.replaceState(null, "", location.pathname + location.search);
    } catch (_) {}

    let parsed;
    try {
      parsed = JSON.parse(dec.decode(b64UrlDecode(m[1])));
    } catch (_) {
      setCenterState("rev", "🔗", tr("无法解析分享密钥"), tr("链接可能已被截断，请联系会话主重新发送。"), "");
      return;
    }
    if (!parsed || !parsed.d || !parsed.t || !parsed.k) {
      setCenterState("rev", "🔗", tr("分享链接格式不完整"), tr("请联系会话主重新复制完整分享链接。"), "");
      return;
    }

    let aesKey = null;
    if (window.crypto && window.crypto.subtle) {
      try {
        const rawKey = b64UrlDecode(parsed.k);
        if (rawKey.length === 32) {
          aesKey = await crypto.subtle.importKey("raw", rawKey, { name: "AES-GCM" }, false, ["encrypt", "decrypt"]);
          useE2EE = true;
        }
      } catch (_) {}
      if (!useE2EE || !aesKey) {
        setCenterState("rev", "🔒", tr("端到端密钥无效"), tr("分享链接中的端到端加密密钥无效或已损坏，无法建立安全连接。"), "");
        return;
      }
    } else if (isGuestRelayOrigin()) {
      setCenterState("rev", "🔒", tr("浏览器不支持端到端加密"), tr("当前浏览器上下文缺少 WebCrypto 安全能力，无法在公网中继上安全打开分享链接。"), "");
      return;
    }

    creds = { deviceId: parsed.d, token: parsed.t, keyB64: parsed.k, aesKey };

    stopCountdownTimer();
    countdownTimer = setInterval(() => {
      if (shareState && shareState.status === "active" && typeof shareState.remaining_seconds === "number" && shareState.remaining_seconds > 0) {
        shareState.remaining_seconds -= 1;
        elTTL.textContent = formatTTL(shareState.remaining_seconds);
        if (shareState.remaining_seconds === 0) {
          enterExpiredState();
        }
      }
    }, 1000);

    await refreshStateAndReconnect();
  }

  bootstrap();
})();
