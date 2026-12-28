  // ---- Real-Time Events WebSocket (/gateway/events) via Shared Singleton Bus ----
  // Authoritative task alerts ("done" | "action" | "error") are emitted by the Go server's
  // notifier.Watcher (which tracks background tasks, subagents, transitional messages, and dedup)
  // rather than naive client-side status diffing.

  let eventsBus = null;
  let eventsUnsub = null;
  let metaRefreshTimer = null;
  let lastMetaPollAt = 0;

  function ensureSharedEventsBus() {
    if (typeof window.__MGY_GET_EVENTS_BUS__ === "function") {
      return window.__MGY_GET_EVENTS_BUS__();
    }
    let busInstance = null;
    window.__MGY_GET_EVENTS_BUS__ = function() {
      if (busInstance) return busInstance;
      const subscribers = new Set();
      let ws = null;
      let reconnectTimer = null;
      let retryDelay = 2000;

      function scheduleReconnect() {
        if (reconnectTimer || document.hidden || subscribers.size === 0) return;
        const delay = retryDelay;
        retryDelay = Math.min(30000, Math.round(retryDelay * 1.8));
        reconnectTimer = setTimeout(() => {
          reconnectTimer = null;
          if (!document.hidden && subscribers.size > 0) connect();
        }, delay);
      }

      function connect() {
        if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) return;
        if (reconnectTimer) {
          clearTimeout(reconnectTimer);
          reconnectTimer = null;
        }
        try {
          const proto = location.protocol === "https:" ? "wss:" : "ws:";
          const sock = new WebSocket(`${proto}//${location.host}/gateway/events?delta=1`);
          ws = sock;
          sock.onopen = () => {
            retryDelay = 2000;
          };
          sock.onmessage = (ev) => {
            let msg = null;
            try { msg = JSON.parse(ev.data); } catch (_) { return; }
            if (!msg || typeof msg !== "object") return;
            subscribers.forEach((fn) => {
              try { fn(msg); } catch (_) {}
            });
          };
          sock.onclose = () => {
            if (ws === sock) ws = null;
            scheduleReconnect();
          };
          sock.onerror = () => {
            try { sock.close(); } catch (_) {}
          };
        } catch (_) {
          scheduleReconnect();
        }
      }

      document.addEventListener("visibilitychange", () => {
        if (!document.hidden && subscribers.size > 0 && (!ws || ws.readyState === WebSocket.CLOSED)) {
          retryDelay = 2000;
          connect();
        }
      });
      window.addEventListener("online", () => {
        if (!document.hidden && subscribers.size > 0 && (!ws || ws.readyState === WebSocket.CLOSED)) {
          retryDelay = 2000;
          connect();
        }
      });

      busInstance = {
        subscribe(fn) {
          if (typeof fn !== "function") return () => {};
          subscribers.add(fn);
          if (!document.hidden) connect();
          return () => {
            subscribers.delete(fn);
          };
        },
        isOpen() {
          return Boolean(ws && ws.readyState === WebSocket.OPEN);
        },
        reconnect() {
          retryDelay = 2000;
          if (reconnectTimer) {
            clearTimeout(reconnectTimer);
            reconnectTimer = null;
          }
          if (ws && ws.readyState !== WebSocket.OPEN && ws.readyState !== WebSocket.CONNECTING) {
            ws = null;
          }
          connect();
        }
      };
      return busInstance;
    };
    return window.__MGY_GET_EVENTS_BUS__();
  }

  function scheduleActiveMetaRefresh() {
    if (metaRefreshTimer || !getActiveCascadeId()) return;
    metaRefreshTimer = setTimeout(() => {
      metaRefreshTimer = null;
      if (getActiveCascadeId()) {
        lastMetaPollAt = Date.now();
        fetchActiveSessionMeta(false);
      }
    }, 600);
  }

  function stripPushEmojiPrefix(s) {
    return String(s || "").replace(/^[^\p{L}\p{N}\[【(（]+/u, "").trim();
  }

  let accountReloadScheduled = false;

  function showAccountReloadToast(text) {
    try {
      let el = document.getElementById("mgy-account-reload-toast");
      if (!el) {
        el = document.createElement("div");
        el.id = "mgy-account-reload-toast";
        if (IS_RTL) el.setAttribute("dir", "rtl");
        el.style.cssText = [
          "position:fixed",
          "top:16px",
          "left:50%",
          "transform:translateX(-50%)",
          "z-index:2147483647",
          "padding:8px 16px",
          "border-radius:999px",
          "background:rgba(15,23,42,0.92)",
          "color:#f8fafc",
          "font-size:12.5px",
          "font-weight:600",
          "box-shadow:0 8px 28px rgba(0,0,0,0.35)",
          "border:1px solid rgba(148,163,184,0.28)",
          "backdrop-filter:blur(10px)",
          "pointer-events:none",
          "white-space:nowrap",
        ].join(";");
        document.body.appendChild(el);
      }
      el.textContent = text;
    } catch (_) {}
  }

  function scheduleAccountSwitchSoftReload(epoch, email, reason) {
    if (accountReloadScheduled) return;
    const epochNum = Number(epoch || 0) || 0;
    try {
      const lastEpoch = Number(sessionStorage.getItem("mgy_last_reload_account_epoch") || "0") || 0;
      const lastTs = Number(sessionStorage.getItem("mgy_last_reload_account_ts") || "0") || 0;
      if (epochNum > 0 && epochNum === lastEpoch) return;
      if (Date.now() - lastTs < 4000) return;
      if (epochNum > 0) sessionStorage.setItem("mgy_last_reload_account_epoch", String(epochNum));
      sessionStorage.setItem("mgy_last_reload_account_ts", String(Date.now()));
    } catch (_) {}
    accountReloadScheduled = true;
    const label = pick20(
      "账号已切换，正在同步工作台…",
      "帳號已切換，正在同步工作台…",
      "Account switched — syncing workbench…",
      "アカウントを切り替えました。ワークベンチを同期中…",
      "Hesap değiştirildi — çalışma alanı eşitleniyor…",
      "Đã đổi tài khoản — đang đồng bộ bàn làm việc…",
      "계정이 전환되었습니다 — 워크벤치 동기화 중…",
      "Conta trocada — sincronizando área de trabalho…",
      "Аккаунт переключён — синхронизация рабочей среды…",
      "Cuenta cambiada — sincronizando el entorno de trabajo…",
      "Konto gewechselt — Workbench wird synchronisiert…",
      "Compte changé — synchronisation de l'espace de travail…",
      "Akun diganti — menyinkronkan workbench…",
      "สลับบัญชีแล้ว — กำลังซิงค์ Workbench…",
      "Account cambiato — sincronizzazione workbench…",
      "Konto przełączone — synchronizowanie środowiska roboczego…",
      "تم تبديل الحساب — جارٍ مزامنة مساحة العمل…",
      "Акаунт перемкнуто — синхронізація робочого середовища…",
      "החשבון הוחלף — מסנכרן את סביבת העבודה…",
      "Akaun ditukar — menyegerakkan ruang kerja…"
    );
    showAccountReloadToast(label);
    setTimeout(() => {
      try {
        window.location.reload();
      } catch (_) {
        accountReloadScheduled = false;
      }
    }, 450);
  }

  function connectEventsSocket() {
    if (eventsUnsub) return;
    eventsBus = ensureSharedEventsBus();
    if (!eventsBus || typeof eventsBus.subscribe !== "function") return;
    eventsUnsub = eventsBus.subscribe((msg) => {
      if (!msg || typeof msg !== "object") return;
      if (msg.type === "alert" && msg.alert && msg.alert.kind) {
        dispatchConversationNotification(msg.alert.kind, msg.alert, msg.alert.cascadeId || "", false);
        scheduleSidebarStatusRefresh();
      } else if (msg.type === "summaries_delta" && msg.summariesDelta) {
        if (applySidebarTrajectoriesDelta(msg.summariesDelta)) {
          scheduleActiveMetaRefresh();
        } else {
          scheduleActiveMetaRefresh();
          scheduleSidebarStatusRefresh();
        }
      } else if (msg.type === "hello" || msg.type === "changed") {
        if (msg.type === "hello") {
          const helloEpoch = Number(msg.accountEpoch || msg.account_epoch || 0) || 0;
          if (helloEpoch > 0) {
            try {
              const lastEpoch = Number(sessionStorage.getItem("mgy_last_reload_account_epoch") || "0") || 0;
              if (lastEpoch > 0 && helloEpoch < lastEpoch) {
                sessionStorage.setItem("mgy_last_reload_account_epoch", String(helloEpoch));
              }
            } catch (_) {}
          }
        }
        scheduleActiveMetaRefresh();
        scheduleSidebarStatusRefresh();
      } else if (msg.type === "account_switched") {
        if (window.__mgyRefreshSidebarQuota) window.__mgyRefreshSidebarQuota();
        scheduleAccountSwitchSoftReload(msg.account && msg.account.epoch, msg.account && msg.account.email, msg.account && msg.account.reason);
      } else if (msg.type === "quota_changed") {
        if (window.__mgyRefreshSidebarQuota) window.__mgyRefreshSidebarQuota();
        if (getLiveCockpitModal()) loadCockpitQuotas(false);
      } else if (msg.type === "drafts_changed") {
        renderSidebarStatusUI();
      } else if (msg.type === "ui_preferences_changed") {
        loadUIPreferences();
      } else if (msg.type === "conversation_order_changed") {
        loadOrderMode();
      }
    });
  }

  // ---- Desktop Sidebar Status Filter Bar & Native Conversation Status / Draft Badges ----

  const sidebarStatusState = {
    filter: "all", // "all" | "running" | "waiting" | "drafts" | "done"
    trajectories: new Map(), // cascadeId -> { cascadeId, title, workspace, statusKind, rawStatus, stepCount, updatedAtMs, pinned, archived }
    inFlight: false,
    lastFetchedAt: 0,
    lastEtag: "",
    refreshTimer: null,
    lastBarSig: "",
    lastViewSig: "",
  };

  const SB_UNREAD_COLD_START_MS = 14 * 24 * 3600 * 1000;

  function classifyTrajectoryStatus(item) {
    if (!item || typeof item !== "object") return "done";
    const resolved = String(item.resolvedStatus || "").toUpperCase();
    if (resolved === "ACTION") return "waiting";
    if (resolved === "RUNNING") return "running";
    if (resolved === "ERROR") return "error";
    if (resolved === "CANCELLED" || resolved === "IDLE") return "done";
    const st = String(item.status || "").toUpperCase();
    if (item.needsInput || st.includes("WAITING")) {
      return "waiting";
    }
    const isRunning =
      st === "CASCADE_RUN_STATUS_RUNNING" ||
      st === "CASCADE_RUN_STATUS_TASK_RUNNING" ||
      Boolean(item.isWorking) ||
      Boolean(item.hasRunningTasks) ||
      Number(item.runningTaskCount || 0) > 0 ||
      Number(item.backgroundTaskCount || 0) > 0 ||
      Boolean(item.notFullyIdle) ||
      Boolean(item.hasRunningSubagents) ||
      Number(item.swarmWorkingCount || 0) > 0;
    if (isRunning) {
      return "running";
    }
    const term = String(item.latestExecutorTerminationReason || "").toUpperCase();
    if (
      !item.errorDismissed &&
      (item.hasError ||
        st === "CASCADE_RUN_STATUS_ERROR" ||
        st === "CASCADE_RUN_STATUS_FAILED" ||
        term === "EXECUTOR_TERMINATION_REASON_ERROR")
    ) {
      return "error";
    }
    return "done";
  }

  function parseIsoOrProtoMs(val) {
    if (!val) return 0;
    if (typeof val === "number" && Number.isFinite(val)) return val;
    if (typeof val === "string") {
      const ms = Date.parse(val);
      return Number.isFinite(ms) ? ms : 0;
    }
    if (typeof val === "object" && val.seconds != null) {
      return Number(val.seconds) * 1000 + Math.round(Number(val.nanos || 0) / 1e6);
    }
    return 0;
  }

  function fmtRelShort(ms) {
    if (!ms || !Number.isFinite(ms)) return "";
    const diff = Math.max(0, Date.now() - ms);
    const mins = Math.floor(diff / 60000);
    if (mins < 1) return T.sbJustNow;
    if (mins < 60) return T.sbMinsAgo(mins);
    const hrs = Math.floor(mins / 60);
    if (hrs < 24) return T.sbHoursAgo(hrs);
    return T.sbDaysAgo(Math.floor(hrs / 24));
  }

  function extractWorkspaceLabel(item) {
    if (!item || typeof item !== "object") return "";
    if (item.workspaceName && String(item.workspaceName).trim()) {
      return String(item.workspaceName).trim();
    }
    const wss = Array.isArray(item.workspaces) ? item.workspaces : [];
    for (const w of wss) {
      const uri = String(w?.workspaceFolderAbsoluteUri || w?.gitRootAbsoluteUri || "").trim();
      if (uri) {
        const clean = uri.replace(/^file:\/\//, "").replace(/\/+$/, "");
        const base = clean.split("/").pop();
        if (base) {
          try { return decodeURIComponent(base); } catch (_) { return base; }
        }
      }
      if (w?.repository?.computedName) {
        const parts = String(w.repository.computedName).split("/");
        return parts[parts.length - 1] || String(w.repository.computedName);
      }
    }
    return "";
  }

  function getActiveDraftsList() {
    try {
      if (window.__MGY_DESKTOP_DRAFTS__ && typeof window.__MGY_DESKTOP_DRAFTS__.getActiveDrafts === "function") {
        const arr = window.__MGY_DESKTOP_DRAFTS__.getActiveDrafts();
        if (Array.isArray(arr)) return arr;
      }
    } catch (_) {}
    return [];
  }

  function getDraftsByCascadeMap() {
    const map = new Map();
    const list = getActiveDraftsList();
    for (const d of list) {
      if (d && d.cascadeId) {
        map.set(d.cascadeId, d);
      }
    }
    return { list, byCascade: map };
  }

  function extractWorkspaceUris(item) {
    if (!item || typeof item !== "object") return [];
    const out = [];
    const seen = new Set();
    const pushUri = (val) => {
      const s = String(val || "").trim();
      if (!s || seen.has(s)) return;
      seen.add(s);
      out.push(s);
    };
    if (Array.isArray(item.workspaceUris)) {
      for (const u of item.workspaceUris) pushUri(u);
    }
    const wss = Array.isArray(item.workspaces) ? item.workspaces : [];
    for (const w of wss) {
      pushUri(w?.workspaceFolderAbsoluteUri);
      pushUri(w?.gitRootAbsoluteUri);
    }
    return out;
  }

  function buildSidebarTrajectoryRecord(cid, item) {
    if (!item || typeof item !== "object" || item.isSideQuestion === true) return null;
    const ann = item.annotations && typeof item.annotations === "object" ? item.annotations : {};
    if (ann.archived) return null;
    const title = String(ann.title || item.summary || "").trim() || T.sbUntitled;
    const statusKind = classifyTrajectoryStatus(item);
    const resolvedUpper = String(item.resolvedStatus || "").toUpperCase();
    const rawUpper = String(item.status || "").toUpperCase();
    const termUpper = String(item.latestExecutorTerminationReason || "").toUpperCase();
    const isCancelled =
      resolvedUpper === "CANCELLED" ||
      rawUpper === "CASCADE_RUN_STATUS_CANCELLED" ||
      rawUpper === "CASCADE_RUN_STATUS_CANCELED" ||
      rawUpper === "CANCELLED" ||
      rawUpper === "CANCELED" ||
      termUpper === "EXECUTOR_TERMINATION_REASON_CANCELLED" ||
      termUpper === "EXECUTOR_TERMINATION_REASON_CANCELED";
    const updatedAtMs = parseIsoOrProtoMs(item.lastModifiedTime) || parseIsoOrProtoMs(item.createdTime);
    const lastViewMs = parseIsoOrProtoMs(ann.lastUserViewTime);
    const attentionDismissed = Boolean(item.attentionDismissed || item.errorDismissed || item.interactionDismissed || item.proceedDismissed);
    const stepCount = Number(item.stepCount || 0) || 0;
    const isUnread = statusKind !== "running" && statusKind !== "waiting" && statusKind !== "error" && !isCancelled && (
      typeof item.isUnread === "boolean"
        ? item.isUnread
        : (Boolean(ann.markedAsUnread) ||
          (updatedAtMs > 0 && lastViewMs > 0 && updatedAtMs > lastViewMs) ||
          (updatedAtMs > 0 && lastViewMs === 0 && stepCount > 0 && (Date.now() - updatedAtMs) <= SB_UNREAD_COLD_START_MS))
    );
    const projectId = String(item.trajectoryMetadata?.projectId || "").trim();
    const workspaceUris = extractWorkspaceUris(item);
    return {
      cascadeId: cid,
      title,
      projectId,
      workspaceUris,
      workspace: extractWorkspaceLabel(item) || T.sbStandaloneWs,
      statusKind,
      isCancelled,
      rawStatus: String(item.status || ""),
      stepCount,
      updatedAtMs,
      pinned: Boolean(ann.pinned),
      isUnread,
      attentionDismissed,
      errorDismissed: Boolean(item.errorDismissed),
      interactionDismissed: Boolean(item.interactionDismissed),
      proceedDismissed: Boolean(item.proceedDismissed),
    };
  }

  async function toggleAttentionDismiss(cascadeId, kind, stepCount, restore) {
    if (!cascadeId) return;
    try {
      const res = await fetch("/gateway/cascade/attention/dismiss", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          cascadeId,
          kind: kind || "all",
          totalSteps: Number(stepCount || 0) || 0,
          restore: Boolean(restore),
        }),
      });
      if (res.ok) {
        sidebarStatusState.lastEtag = "";
        sidebarStatusState.lastBarSig = "";
        sidebarStatusState.lastViewSig = "";
        await fetchSidebarTrajectories(true);
      }
    } catch (_) {}
  }

  function applySidebarTrajectoriesDelta(delta) {
    if (!delta || typeof delta !== "object" || sidebarStatusState.trajectories.size === 0) {
      return false;
    }
    let mutated = false;
    if (Array.isArray(delta.removed)) {
      for (const cid of delta.removed) {
        if (sidebarStatusState.trajectories.delete(cid)) mutated = true;
      }
    }
    if (delta.upserted && typeof delta.upserted === "object") {
      for (const [cid, item] of Object.entries(delta.upserted)) {
        const rec = buildSidebarTrajectoryRecord(cid, item);
        if (rec) {
          sidebarStatusState.trajectories.set(cid, rec);
        } else {
          sidebarStatusState.trajectories.delete(cid);
        }
        mutated = true;
      }
    }
    if (mutated) {
      sidebarStatusState.lastEtag = "";
      sidebarStatusState.lastFetchedAt = Date.now();
      renderSidebarStatusUI();
    }
    return true;
  }

  async function fetchSidebarTrajectories(force) {
    if (sidebarStatusState.inFlight) return;
    const now = Date.now();
    if (!force && now - sidebarStatusState.lastFetchedAt < 2500) return;
    sidebarStatusState.inFlight = true;
    try {
      const headers = {
        "Content-Type": "application/json",
        "Connect-Protocol-Version": "1",
      };
      if (sidebarStatusState.lastEtag) {
        headers["If-None-Match"] = sidebarStatusState.lastEtag;
      }
      const res = await fetch("/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", {
        method: "POST",
        credentials: "same-origin",
        headers,
        body: "{}",
      });
      if (res.status === 304) {
        sidebarStatusState.lastFetchedAt = Date.now();
        return;
      }
      if (!res.ok) return;
      const nextEtag = res.headers.get("ETag") || "";
      if (nextEtag) sidebarStatusState.lastEtag = nextEtag;
      const data = await res.json();
      const sums = data && data.trajectorySummaries && typeof data.trajectorySummaries === "object"
        ? data.trajectorySummaries
        : null;
      if (!sums) return;
      const next = new Map();
      for (const [cid, item] of Object.entries(sums)) {
        const rec = buildSidebarTrajectoryRecord(cid, item);
        if (rec) next.set(cid, rec);
      }
      sidebarStatusState.trajectories = next;
      sidebarStatusState.lastFetchedAt = Date.now();
      renderSidebarStatusUI();
    } catch (_) {
    } finally {
      sidebarStatusState.inFlight = false;
    }
  }

  function scheduleSidebarStatusRefresh() {
    if (sidebarStatusState.refreshTimer) return;
    sidebarStatusState.refreshTimer = setTimeout(() => {
      sidebarStatusState.refreshTimer = null;
      if (document.visibilityState === "visible") {
        fetchSidebarTrajectories(true);
      }
    }, 550);
  }

  function computeSidebarStatusCounts() {
    let running = 0;
    let waiting = 0;
    let otherErrors = 0;
    let done = 0;
    for (const item of sidebarStatusState.trajectories.values()) {
      if (item.statusKind === "waiting") {
        waiting++;
      } else if (item.statusKind === "running") {
        running++;
      } else if (item.statusKind === "error") {
        otherErrors++;
      } else if (item.isUnread) {
        waiting++;
      } else {
        done++;
      }
    }
    return {
      all: sidebarStatusState.trajectories.size,
      running,
      waiting,
      drafts: otherErrors,
      otherErrors,
      otherIgnored: 0,
      done,
    };
  }

  function setSidebarFilter(nextFilter) {
    const normalized = nextFilter === "other" ? "drafts" : nextFilter;
    const valid = normalized === "running" || normalized === "waiting" || normalized === "drafts" || normalized === "done"
      ? normalized
      : "all";
    sidebarStatusState.filter = sidebarStatusState.filter === valid && valid !== "all" ? "all" : valid;
    sidebarStatusState.lastBarSig = "";
    sidebarStatusState.lastViewSig = "";
    renderSidebarStatusUI();
    if (sidebarStatusState.filter !== "all") {
      fetchSidebarTrajectories(false);
    }
  }

  function navigateToCascadeSPA(cid) {
    if (!cid) return;
    try {
      if (location.pathname !== `/c/${cid}`) {
        history.pushState(null, "", `/c/${cid}`);
        window.dispatchEvent(new PopStateEvent("popstate"));
      }
    } catch (_) {
      location.href = `/c/${cid}`;
    }
    sidebarStatusState.lastViewSig = "";
    setTimeout(renderSidebarStatusUI, 80);
  }

  function decorateNativeSidebarRows() {
    const rows = document.querySelectorAll('[data-testid="conversation-row-sidebar"][data-cascade-id]');
    if (!rows.length) return;
    const { byCascade: draftsByCid } = getDraftsByCascadeMap();
    for (let i = 0; i < rows.length; i++) {
      const row = rows[i];
      const cid = row.getAttribute("data-cascade-id");
      if (!cid) continue;
      const info = sidebarStatusState.trajectories.get(cid);
      const draft = draftsByCid.get(cid);
      const kind = info ? info.statusKind : "";
      const hasDraft = Boolean(draft);
      const draftTip = hasDraft
        ? T.sbDraftPreviewTip(
            String(draft.text || "").slice(0, 120),
            draft.attachmentCount || 0,
            draft.deviceLabel || ""
          )
        : "";
      const statusHost = row.querySelector(".agy-row-status");
      if (!statusHost) continue;
      // Avoid duplicating Antigravity's native red (!) SVG when the row is already read,
      // while always surfacing our red (!) badge on unread errored rows where native UI only shows a blue dot.
      const hasNativeStatusSvg = Boolean(statusHost.querySelector(":scope > svg, :scope > :not(.mgy-row-badges) svg"));
      const showErrorBadge = kind === "error" && !hasNativeStatusSvg;
      const sig = `${kind}|${showErrorBadge ? "1" : "0"}|${hasDraft ? "1" : "0"}|${draftTip.slice(0, 48)}`;
      if (row.dataset.mgyBadgeSig === sig) continue;
      row.dataset.mgyBadgeSig = sig;

      let holder = statusHost.querySelector(":scope > .mgy-row-badges");
      // Running state is already expressed natively by Antigravity's 4-dot animated indicator;
      // only attach crisp restrained vector glyphs for unsent drafts, waiting approval, or unread error.
      const wantAny = hasDraft || kind === "waiting" || showErrorBadge;
      if (!wantAny) {
        if (holder) holder.remove();
        continue;
      }
      if (!holder) {
        holder = document.createElement("span");
        holder.className = "mgy-row-badges";
        holder.setAttribute("data-mgy-ai-ui", "1");
        statusHost.insertBefore(holder, statusHost.firstChild);
      }
      let html = "";
      if (hasDraft) {
        html += `<span class="mgy-ri mgy-ri-draft" title="${esc(draftTip)}">${ICONS.sfDraft}</span>`;
      }
      if (kind === "waiting") {
        html += `<span class="mgy-ri mgy-ri-waiting is-live" title="${esc(T.sbBadgeWaiting)}">${ICONS.sfWaiting}</span>`;
      } else if (showErrorBadge) {
        html += `<span class="mgy-ri mgy-ri-error" title="${esc(T.sbBadgeError)}">${ICONS.sfError}</span>`;
      }
      holder.innerHTML = html;
    }
  }

  function getDesktopPinnedProjectIdSet() {
    const out = new Set();
    try {
      const raw = localStorage.getItem("pinnedProjectIds");
      if (raw) {
        const parsed = JSON.parse(raw);
        if (Array.isArray(parsed)) {
          for (const id of parsed) {
            const s = typeof id === "string" ? id.trim() : "";
            if (s) out.add(s);
          }
        }
      }
    } catch (_) {}
    return out;
  }

  function addRecordToProjectAgg(bucket, rec, hasDraft) {
    if (!bucket || !rec) return;
    if (rec.statusKind === "waiting") bucket.hasAction = true;
    if (rec.statusKind === "error") bucket.hasError = true;
    if (rec.statusKind === "running") bucket.workingCount++;
    if (hasDraft) bucket.hasDraft = true;
    if (rec.statusKind === "done" && !rec.isCancelled && rec.isUnread) bucket.unreadCount++;
  }

  function makeEmptyProjectAgg() {
    return { hasAction: false, hasError: false, workingCount: 0, hasDraft: false, unreadCount: 0 };
  }

  function finalizeDesktopProjectAgg(raw) {
    if (!raw) return { status: "none", unreadCount: 0, workingCount: 0, sig: "none:0:0" };
    let status = "none";
    if (raw.hasAction) status = "action";
    else if (raw.hasError) status = "error";
    else if (raw.workingCount > 0) status = "working";
    else if (raw.hasDraft) status = "draft";
    else if (raw.unreadCount > 0) status = "unread";
    return {
      status,
      unreadCount: raw.unreadCount,
      workingCount: raw.workingCount,
      sig: `${status}:${raw.unreadCount}:${raw.workingCount}`,
    };
  }

  function computeDesktopProjectAggregates() {
    const { byCascade: draftsByCid } = getDraftsByCascadeMap();
    const pinnedProjects = getDesktopPinnedProjectIdSet();
    const byProjectId = new Map();
    const byWorkspaceUri = new Map();
    const byLabelRaw = new Map();
    const labelOwners = new Map();
    const pinnedSectionAgg = makeEmptyProjectAgg();

    const bumpMap = (map, key, rec, hasDraft) => {
      if (!key) return;
      let bucket = map.get(key);
      if (!bucket) {
        bucket = makeEmptyProjectAgg();
        map.set(key, bucket);
      }
      addRecordToProjectAgg(bucket, rec, hasDraft);
    };

    for (const rec of sidebarStatusState.trajectories.values()) {
      if (!rec) continue;
      const hasDraft = draftsByCid.has(rec.cascadeId);
      const pid = rec.projectId || "";
      const inPinnedProject = Boolean(pid && pid !== "outside-of-project" && pinnedProjects.has(pid));
      const isPinnedStandalone = rec.pinned && !inPinnedProject;
      if (isPinnedStandalone || inPinnedProject) {
        addRecordToProjectAgg(pinnedSectionAgg, rec, hasDraft);
      }
      if (isPinnedStandalone) {
        continue;
      }
      const primaryKey = pid || "outside-of-project";
      bumpMap(byProjectId, primaryKey, rec, hasDraft);
      if (Array.isArray(rec.workspaceUris)) {
        for (const uri of rec.workspaceUris) {
          bumpMap(byWorkspaceUri, uri, rec, hasDraft);
        }
      }
      const label = String(rec.workspace || "").trim().toLowerCase();
      if (label) {
        const owner = pid || (rec.workspaceUris && rec.workspaceUris[0]) || "outside-of-project";
        let owners = labelOwners.get(label);
        if (!owners) {
          owners = new Set();
          labelOwners.set(label, owners);
        }
        owners.add(owner);
        bumpMap(byLabelRaw, label, rec, hasDraft);
      }
    }

    const byUniqueLabel = new Map();
    for (const [label, owners] of labelOwners.entries()) {
      if (owners.size === 1 && byLabelRaw.has(label)) {
        byUniqueLabel.set(label, byLabelRaw.get(label));
      }
    }

    return { byProjectId, byWorkspaceUri, byUniqueLabel, pinnedSectionAgg };
  }

  function applyDesktopProjectBadgeEl(hostEl, agg, keySig) {
    if (!hostEl) return;
    const sig = `${keySig}|${agg.sig}`;
    if (hostEl.dataset.mgyProjBadgeSig === sig) return;
    hostEl.dataset.mgyProjBadgeSig = sig;

    let badge = hostEl.querySelector(":scope > .mgy-proj-agg-badge");
    if (!agg || agg.status === "none") {
      if (badge) badge.remove();
      return;
    }
    if (!badge) {
      badge = document.createElement("span");
      badge.setAttribute("data-mgy-ai-ui", "1");
      badge.setAttribute("data-testid", "mgy-project-agg-badge");
      hostEl.appendChild(badge);
    }

    badge.setAttribute("data-agg-status", agg.status);
    if (agg.status === "unread") {
      const count = agg.unreadCount;
      const tip = count > 1 ? `${T.sbBadgeUnread} · ${count}` : T.sbBadgeUnread;
      badge.setAttribute("data-unread-count", String(count));
      badge.title = tip;
      badge.setAttribute("aria-label", tip);
      if (count > 1) {
        badge.className = "mgy-proj-agg-badge is-unread-pill";
        badge.innerHTML = `<span class="mgy-proj-agg-dot" aria-hidden="true"></span><span class="mgy-proj-agg-count">${count}</span>`;
      } else {
        badge.className = "mgy-proj-agg-badge is-unread-dot";
        badge.innerHTML = `<span class="mgy-proj-agg-dot" aria-hidden="true"></span>`;
      }
      return;
    }

    badge.removeAttribute("data-unread-count");
    if (agg.status === "action") {
      badge.className = "mgy-proj-agg-badge is-pill-status is-action";
      badge.title = T.sbBadgeWaiting;
      badge.setAttribute("aria-label", T.sbBadgeWaiting);
      badge.textContent = T.sbBadgeWaiting;
    } else if (agg.status === "error") {
      badge.className = "mgy-proj-agg-badge is-pill-status is-error";
      badge.title = T.sbBadgeError;
      badge.setAttribute("aria-label", T.sbBadgeError);
      badge.textContent = T.sbBadgeError;
    } else if (agg.status === "working") {
      const label = agg.workingCount > 1 ? String(agg.workingCount) : T.sbBadgeRunning;
      const tip = agg.workingCount > 1 ? `${T.sbBadgeRunning} · ${agg.workingCount}` : T.sbBadgeRunning;
      badge.className = "mgy-proj-agg-badge is-pill-status is-working";
      badge.title = tip;
      badge.setAttribute("aria-label", tip);
      badge.innerHTML = `<span class="mgy-proj-agg-dot" aria-hidden="true"></span><span>${esc(label)}</span>`;
    } else if (agg.status === "draft") {
      badge.className = "mgy-proj-agg-badge is-pill-status is-draft";
      badge.title = T.sbBadgeDraft;
      badge.setAttribute("aria-label", T.sbBadgeDraft);
      badge.textContent = T.sbBadgeDraft;
    }
  }

  function decorateNativeProjectHeaders(isCollapsedRail) {
    const sidebarList = document.querySelector('[data-testid="conversation-list-sidebar"]');
    if (!sidebarList) return;
    const emptyAgg = { status: "none", unreadCount: 0, workingCount: 0, sig: "none:0:0" };
    const aggregates = isCollapsedRail ? null : computeDesktopProjectAggregates();

    const containers = sidebarList.querySelectorAll('[data-testid="project-header-container"]');
    for (let i = 0; i < containers.length; i++) {
      const container = containers[i];
      if (container.closest('[aria-hidden="true"]')) continue;
      const headerBtn = container.querySelector('[data-testid="project-header"]');
      if (!headerBtn) continue;
      if (isCollapsedRail) {
        applyDesktopProjectBadgeEl(headerBtn, emptyAgg, "rail");
        continue;
      }
      const rowWrap = container.closest("[data-sidebar-section-drop-id]");
      const dropId = rowWrap ? String(rowWrap.getAttribute("data-sidebar-section-drop-id") || "").trim() : "";
      const isCollapsed =
        (rowWrap && rowWrap.getAttribute("data-sidebar-section-collapsed") === "true") ||
        headerBtn.getAttribute("aria-expanded") === "false";

      let rawAgg = null;
      if (isCollapsed) {
        if (dropId && aggregates.byProjectId.has(dropId)) {
          rawAgg = aggregates.byProjectId.get(dropId);
        } else if (dropId && aggregates.byWorkspaceUri.has(dropId)) {
          rawAgg = aggregates.byWorkspaceUri.get(dropId);
        } else if (dropId && dropId.includes("|")) {
          const uriPart = dropId.slice(dropId.indexOf("|") + 1);
          if (uriPart && aggregates.byWorkspaceUri.has(uriPart)) {
            rawAgg = aggregates.byWorkspaceUri.get(uriPart);
          }
        }
        if (!rawAgg) {
          const rawLabel =
            headerBtn.getAttribute("data-project-label") ||
            container.querySelector('[data-testid="project-header-name"]')?.textContent ||
            "";
          const normLabel = String(rawLabel).trim().toLowerCase();
          if (normLabel && aggregates.byUniqueLabel.has(normLabel)) {
            rawAgg = aggregates.byUniqueLabel.get(normLabel);
          }
        }
      }

      const agg = isCollapsed && rawAgg ? finalizeDesktopProjectAgg(rawAgg) : emptyAgg;
      applyDesktopProjectBadgeEl(headerBtn, agg, `${dropId}|${isCollapsed ? "1" : "0"}`);
    }

    const sectionHeaders = sidebarList.querySelectorAll('[data-testid="section-header"][data-section-id]');
    for (let i = 0; i < sectionHeaders.length; i++) {
      const secHeader = sectionHeaders[i];
      if (secHeader.closest('[aria-hidden="true"]')) continue;
      const secId = String(secHeader.getAttribute("data-section-id") || "").trim();
      if (secId !== "pinned" && secId !== "standalone") continue;
      const secHost = secHeader.querySelector("button") || secHeader;
      if (isCollapsedRail) {
        applyDesktopProjectBadgeEl(secHost, emptyAgg, `sec:${secId}:rail`);
        continue;
      }
      const secWrap = secHeader.closest("[data-sidebar-section-collapsed]");
      const isSecCollapsed =
        secHeader.getAttribute("data-collapsed") === "true" ||
        (secWrap && secWrap.getAttribute("data-sidebar-section-collapsed") === "true") ||
        secHost.getAttribute("aria-expanded") === "false";
      const rawSecAgg = secId === "pinned"
        ? aggregates.pinnedSectionAgg
        : aggregates.byProjectId.get("outside-of-project");
      const secAgg = isSecCollapsed && rawSecAgg ? finalizeDesktopProjectAgg(rawSecAgg) : emptyAgg;
      applyDesktopProjectBadgeEl(secHost, secAgg, `sec:${secId}|${isSecCollapsed ? "1" : "0"}`);
    }
  }

  function renderSidebarFilteredPanel(panelEl) {
    const filter = sidebarStatusState.filter;
    if (filter === "all") {
      panelEl.classList.remove("is-visible");
      return;
    }
    const wasVisible = panelEl.classList.contains("is-visible");
    if (!wasVisible) {
      panelEl.classList.add("is-visible");
    }
    const activeCid = getActiveCascadeId();
    const { list: draftsList, byCascade: draftsByCid } = getDraftsByCascadeMap();

    if (filter === "drafts") {
      const errorItems = [];
      const ignoredItems = [];
      for (const item of sidebarStatusState.trajectories.values()) {
        if (item.statusKind === "error") errorItems.push(item);
        else if (item.attentionDismissed) ignoredItems.push(item);
      }
      errorItems.sort((a, b) => (b.updatedAtMs || 0) - (a.updatedAtMs || 0));
      ignoredItems.sort((a, b) => (b.updatedAtMs || 0) - (a.updatedAtMs || 0));
      const totalErrors = errorItems.length;
      const sig = "errors|" + activeCid + "|" +
        errorItems.map((e) => `${e.cascadeId}:${e.stepCount}`).join(",") + "|" +
        ignoredItems.map((e) => `${e.cascadeId}:${e.stepCount}`).join(",");
      if (sig === sidebarStatusState.lastViewSig) return;
      sidebarStatusState.lastViewSig = sig;

      let html = `<div class="mgy-sf-subheader"><span>${esc(T.sbFilterDrafts)} · ${totalErrors}</span><button type="button" class="mgy-sf-clear-btn" data-mgy-sf-clear="1">${esc(T.sbBackAll)}</button></div>`;
      if (errorItems.length === 0 && ignoredItems.length === 0) {
        html += `<div class="mgy-sf-empty">${esc(T.sbEmptyDrafts)}</div>`;
      } else {
        if (errorItems.length > 0) {
          html += `<div class="mgy-sf-group-hdr"><span>${esc(T.sbSecErrors)}</span><span class="mgy-sf-group-cnt">${errorItems.length}</span></div>`;
          for (const item of errorItems) {
            const isActive = item.cascadeId === activeCid;
            const metaParts = [item.workspace];
            if (item.stepCount > 0) metaParts.push(T.sbStepsUnit(item.stepCount));
            if (item.updatedAtMs) metaParts.push(fmtRelShort(item.updatedAtMs));
            html += `
              <div class="mgy-sf-item${isActive ? " is-active" : ""}" data-mgy-sf-cid="${esc(item.cascadeId)}">
                <div class="mgy-sf-item-top">
                  <span class="mgy-sf-item-title">${esc(item.title)}</span>
                  <span class="mgy-ri mgy-ri-error" title="${esc(T.sbBadgeError)}">${ICONS.sfError}</span>
                  <button type="button" class="mgy-sf-clear-btn" data-mgy-sf-ignore="${esc(item.cascadeId)}" data-mgy-sf-kind="error" data-mgy-sf-steps="${item.stepCount || 0}" style="font-size:10.5px;padding:1px 6px;">${esc(T.sbIgnoreBtn)}</button>
                </div>
                <div class="mgy-sf-item-meta">${esc(metaParts.filter(Boolean).join(" · "))}</div>
              </div>
            `;
          }
        }
        if (ignoredItems.length > 0) {
          html += `<div class="mgy-sf-group-hdr"><span>${esc(T.sbSecIgnored)}</span><span class="mgy-sf-group-cnt">${ignoredItems.length}</span></div>`;
          for (const item of ignoredItems) {
            const isActive = item.cascadeId === activeCid;
            const metaParts = [item.workspace, T.sbBadgeIgnored];
            if (item.updatedAtMs) metaParts.push(fmtRelShort(item.updatedAtMs));
            html += `
              <div class="mgy-sf-item${isActive ? " is-active" : ""}" data-mgy-sf-cid="${esc(item.cascadeId)}">
                <div class="mgy-sf-item-top">
                  <span class="mgy-sf-item-title">${esc(item.title)}</span>
                  <button type="button" class="mgy-sf-clear-btn" data-mgy-sf-restore="${esc(item.cascadeId)}" style="font-size:10.5px;padding:1px 6px;">${esc(T.sbRestoreBtn)}</button>
                </div>
                <div class="mgy-sf-item-meta">${esc(metaParts.filter(Boolean).join(" · "))}</div>
              </div>
            `;
          }
        }
      }
      panelEl.innerHTML = html;
      return;
    }

    const matched = [];
    for (const item of sidebarStatusState.trajectories.values()) {
      if (filter === "running" && item.statusKind === "running") matched.push(item);
      else if (filter === "waiting" && (item.statusKind === "waiting" || (item.statusKind === "done" && item.isUnread))) matched.push(item);
      else if (filter === "done" && item.statusKind === "done" && !item.isUnread) matched.push(item);
    }
    matched.sort((a, b) => {
      if (a.pinned !== b.pinned) return a.pinned ? -1 : 1;
      return (b.updatedAtMs || 0) - (a.updatedAtMs || 0);
    });

    const sig = `${filter}|${activeCid}|${matched.length}|` + matched.slice(0, 40).map((m) => `${m.cascadeId}:${m.statusKind}:${m.stepCount}:${draftsByCid.has(m.cascadeId) ? 1 : 0}`).join(",");
    if (sig === sidebarStatusState.lastViewSig) return;
    sidebarStatusState.lastViewSig = sig;

    const filterLabel = filter === "running" ? T.sbFilterRunning : filter === "waiting" ? T.sbFilterWaiting : T.sbFilterDone;
    let html = `<div class="mgy-sf-subheader"><span>${esc(filterLabel)} · ${matched.length}</span><button type="button" class="mgy-sf-clear-btn" data-mgy-sf-clear="1">${esc(T.sbBackAll)}</button></div>`;
    if (matched.length === 0) {
      const emptyMsg = filter === "running" ? T.sbEmptyRunning : filter === "waiting" ? T.sbEmptyWaiting : T.sbEmptyDone;
      html += `<div class="mgy-sf-empty">${esc(emptyMsg)}</div>`;
    } else {
      const groups = new Map();
      for (const item of matched) {
        const ws = item.workspace || T.sbStandaloneWs;
        if (!groups.has(ws)) groups.set(ws, []);
        groups.get(ws).push(item);
      }
      for (const [wsName, items] of groups.entries()) {
        html += `<div class="mgy-sf-group-hdr"><span>${esc(wsName)}</span><span class="mgy-sf-group-cnt">${items.length}</span></div>`;
        for (const item of items) {
          const isActive = item.cascadeId === activeCid;
          const draft = draftsByCid.get(item.cascadeId);
          const statusGlyph = item.statusKind === "running"
            ? `<span class="mgy-ri mgy-ri-running is-live" title="${esc(T.sbBadgeRunning)}">${ICONS.sfRunning}</span>`
            : item.statusKind === "waiting"
              ? `<span class="mgy-ri mgy-ri-waiting is-live" title="${esc(T.sbBadgeWaiting)}">${ICONS.sfWaiting}</span>`
              : item.statusKind === "error"
                ? `<span class="mgy-ri mgy-ri-error" title="${esc(T.sbBadgeError)}">${ICONS.sfError}</span>`
                : item.isUnread
                  ? `<span style="width:7px;height:7px;border-radius:50%;background:var(--mgy-accent,#3b82f6);flex-shrink:0;" title="${esc(T.sbBadgeUnread)}"></span>`
                  : "";
          const ignoreBtnHtml = (item.statusKind === "waiting" || item.statusKind === "error")
            ? `<button type="button" class="mgy-sf-clear-btn" data-mgy-sf-ignore="${esc(item.cascadeId)}" data-mgy-sf-kind="${item.statusKind === "error" ? "error" : "all"}" data-mgy-sf-steps="${item.stepCount || 0}" style="font-size:10.5px;padding:1px 6px;">${esc(T.sbIgnoreBtn)}</button>`
            : "";
          const draftGlyph = draft ? `<span class="mgy-ri mgy-ri-draft" title="${esc(T.sbBadgeDraft)}">${ICONS.sfDraft}</span>` : "";
          const metaParts = [];
          if (item.stepCount > 0) metaParts.push(T.sbStepsUnit(item.stepCount));
          if (item.updatedAtMs) metaParts.push(fmtRelShort(item.updatedAtMs));
          const draftPrev = draft && draft.text ? String(draft.text).trim().slice(0, 110) : "";
          html += `
            <div class="mgy-sf-item${isActive ? " is-active" : ""}" data-mgy-sf-cid="${esc(item.cascadeId)}">
              <div class="mgy-sf-item-top">
                <span class="mgy-sf-item-title">${esc(item.title)}</span>
                ${draftGlyph}${statusGlyph}${ignoreBtnHtml}
              </div>
              ${draftPrev ? `<div class="mgy-sf-draft-preview">${esc(draftPrev)}</div>` : ""}
              <div class="mgy-sf-item-meta">${esc(metaParts.join(" · "))}</div>
            </div>
          `;
        }
      }
    }
    panelEl.innerHTML = html;
  }

  function syncSidebarFilterThumb(bar) {
    if (!bar || !bar.isConnected) return;
    const track = bar.querySelector(".mgy-sf-track");
    const thumb = bar.querySelector(".mgy-sf-thumb");
    const activeBtn = bar.querySelector(".mgy-sf-btn.active");
    if (!track || !thumb || !activeBtn) return;
    const w = activeBtn.offsetWidth;
    if (w <= 0) return;
    thumb.style.setProperty("--x", `${activeBtn.offsetLeft}px`);
    thumb.style.setProperty("--w", `${w}px`);
    thumb.classList.add("is-ready");
  }

  function positionSidebarGlideTip(bar, btn) {
    if (!bar || !btn) return;
    const track = bar.querySelector(".mgy-sf-track");
    const tip = bar.querySelector(".mgy-sf-glide-tip");
    if (!track || !tip) return;
    const label = btn.getAttribute("data-mgy-sf-tip") || "";
    if (!label) return;
    tip.textContent = label;
    const maxX = Math.max(0, track.clientWidth - tip.offsetWidth);
    const center = btn.offsetLeft + btn.offsetWidth / 2 - tip.offsetWidth / 2;
    const clamped = Math.max(0, Math.min(maxX, Math.round(center)));
    tip.style.setProperty("--tx", `${clamped}px`);
    tip.classList.add("is-visible");
  }

  function renderSidebarStatusUI() {
    const sidebarList = document.querySelector('[data-testid="conversation-list-sidebar"]');
    if (!sidebarList || !sidebarList.parentElement) return;
    const parent = sidebarList.parentElement;
    if (sidebarList.getAttribute("data-sidebar-scroll-container") === "true" && parent.dataset.mgySidebarScrollFix !== "1") {
      parent.dataset.mgySidebarScrollFix = "1";
      parent.style.display = "flex";
      parent.style.flexDirection = "column";
      parent.style.minHeight = "0";
      parent.style.overflow = "hidden";
    }
    if (!cockpitState.showDesktopSidebarFilter) {
      if (sidebarStatusState.filter !== "all") {
        sidebarStatusState.filter = "all";
      }
      sidebarStatusState.lastBarSig = "";
      sidebarStatusState.lastViewSig = "";
      const existingBar = document.getElementById("mgy-sidebar-status-bar");
      if (existingBar) existingBar.remove();
      const existingPanel = document.getElementById("mgy-sidebar-filtered-view");
      if (existingPanel) existingPanel.remove();
      if (sidebarList.style.display === "none") {
        sidebarList.style.display = "";
      }
      const noFilterWidth = parent.getBoundingClientRect().width;
      const noFilterCollapsedRail = noFilterWidth > 0 && noFilterWidth < 150;
      decorateNativeSidebarRows();
      decorateNativeProjectHeaders(noFilterCollapsedRail);
      updateSidebarStickyFolderCollapse(sidebarList, parent);
      return;
    }
    const width = parent.getBoundingClientRect().width;
    const isCollapsedRail = width > 0 && width < 150;

    let bar = document.getElementById("mgy-sidebar-status-bar");
    if (!bar) {
      bar = document.createElement("div");
      bar.id = "mgy-sidebar-status-bar";
      bar.setAttribute("data-mgy-ai-ui", "1");
      bar.setAttribute("data-mgy-drafts-ui", "1");
      if (IS_RTL) bar.setAttribute("dir", "rtl");
      bar.innerHTML = `
        <div class="mgy-sf-track" role="tablist">
          <span class="mgy-sf-thumb" aria-hidden="true"></span>
          <button type="button" class="mgy-sf-btn sf-all" data-mgy-sf="all" role="tab" aria-label="${esc(T.sbFilterAll)}">${ICONS.sfAll}</button>
          <button type="button" class="mgy-sf-btn sf-running" data-mgy-sf="running" role="tab" aria-label="${esc(T.sbFilterRunning)}">${ICONS.sfRunning}<span class="mgy-sf-cnt" data-mgy-sf-cnt="running"></span><span class="mgy-sf-pin" aria-hidden="true"></span></button>
          <button type="button" class="mgy-sf-btn sf-waiting" data-mgy-sf="waiting" role="tab" aria-label="${esc(T.sbFilterWaiting)}">${ICONS.sfWaiting}<span class="mgy-sf-cnt" data-mgy-sf-cnt="waiting"></span><span class="mgy-sf-pin" aria-hidden="true"></span></button>
          <button type="button" class="mgy-sf-btn sf-drafts" data-mgy-sf="drafts" role="tab" aria-label="${esc(T.sbFilterDrafts)}">${ICONS.sfError}<span class="mgy-sf-cnt" data-mgy-sf-cnt="drafts"></span><span class="mgy-sf-pin" aria-hidden="true"></span></button>
          <button type="button" class="mgy-sf-btn sf-done" data-mgy-sf="done" role="tab" aria-label="${esc(T.sbFilterDone)}">${ICONS.sfDone}</button>
        </div>
        <div class="mgy-sf-glide-tip" aria-hidden="true"></div>
      `;
      const track = bar.querySelector(".mgy-sf-track");
      const tip = bar.querySelector(".mgy-sf-glide-tip");
      bar.addEventListener("click", (ev) => {
        const btn = ev.target && ev.target.closest ? ev.target.closest("[data-mgy-sf]") : null;
        if (!btn) return;
        ev.preventDefault();
        ev.stopPropagation();
        setSidebarFilter(btn.getAttribute("data-mgy-sf") || "all");
        if (tip) tip.classList.remove("is-visible");
      });
      if (track && tip) {
        track.addEventListener("pointerover", (ev) => {
          const btn = ev.target && ev.target.closest ? ev.target.closest(".mgy-sf-btn") : null;
          if (btn) positionSidebarGlideTip(bar, btn);
        });
        track.addEventListener("focusin", (ev) => {
          const btn = ev.target && ev.target.closest ? ev.target.closest(".mgy-sf-btn") : null;
          if (btn) positionSidebarGlideTip(bar, btn);
        });
        track.addEventListener("pointerleave", () => {
          tip.classList.remove("is-visible");
        });
        track.addEventListener("focusout", (ev) => {
          if (!track.contains(ev.relatedTarget)) tip.classList.remove("is-visible");
        });
      }
      parent.insertBefore(bar, sidebarList);
    }

    let panel = document.getElementById("mgy-sidebar-filtered-view");
    if (!panel) {
      panel = document.createElement("div");
      panel.id = "mgy-sidebar-filtered-view";
      panel.setAttribute("data-mgy-ai-ui", "1");
      panel.setAttribute("data-mgy-drafts-ui", "1");
      if (IS_RTL) panel.setAttribute("dir", "rtl");
      panel.addEventListener("click", (ev) => {
        const clearBtn = ev.target && ev.target.closest ? ev.target.closest("[data-mgy-sf-clear]") : null;
        if (clearBtn) {
          ev.preventDefault();
          ev.stopPropagation();
          setSidebarFilter("all");
          return;
        }
        const delBtn = ev.target && ev.target.closest ? ev.target.closest("[data-mgy-sf-del]") : null;
        if (delBtn) {
          ev.preventDefault();
          ev.stopPropagation();
          const sk = delBtn.getAttribute("data-mgy-sf-del");
          if (sk && window.__MGY_DESKTOP_DRAFTS__ && typeof window.__MGY_DESKTOP_DRAFTS__.deleteDraft === "function") {
            window.__MGY_DESKTOP_DRAFTS__.deleteDraft(sk);
          }
          return;
        }
        const ignBtn = ev.target && ev.target.closest ? ev.target.closest("[data-mgy-sf-ignore]") : null;
        if (ignBtn) {
          ev.preventDefault();
          ev.stopPropagation();
          const cid = ignBtn.getAttribute("data-mgy-sf-ignore");
          const kind = ignBtn.getAttribute("data-mgy-sf-kind") || "all";
          const steps = Number(ignBtn.getAttribute("data-mgy-sf-steps") || 0) || 0;
          toggleAttentionDismiss(cid, kind, steps, false);
          return;
        }
        const resBtn = ev.target && ev.target.closest ? ev.target.closest("[data-mgy-sf-restore]") : null;
        if (resBtn) {
          ev.preventDefault();
          ev.stopPropagation();
          const cid = resBtn.getAttribute("data-mgy-sf-restore");
          toggleAttentionDismiss(cid, "all", 0, true);
          return;
        }
        const item = ev.target && ev.target.closest ? ev.target.closest(".mgy-sf-item") : null;
        if (!item) return;
        ev.preventDefault();
        ev.stopPropagation();
        const cid = item.getAttribute("data-mgy-sf-cid");
        const scope = item.getAttribute("data-mgy-sf-scope");
        if (cid) {
          navigateToCascadeSPA(cid);
        } else if (scope && window.__MGY_DESKTOP_DRAFTS__ && typeof window.__MGY_DESKTOP_DRAFTS__.resumeDraft === "function") {
          window.__MGY_DESKTOP_DRAFTS__.resumeDraft(scope);
        }
      });
      if (sidebarList.nextSibling) {
        parent.insertBefore(panel, sidebarList.nextSibling);
      } else {
        parent.appendChild(panel);
      }
    }

    if (isCollapsedRail) {
      bar.style.display = "none";
      panel.classList.remove("is-visible");
      sidebarList.style.display = "";
      decorateNativeProjectHeaders(true);
      return;
    }
    bar.style.display = "flex";

    const counts = computeSidebarStatusCounts();
    const cur = sidebarStatusState.filter;
    const barSig = `${cur}|${counts.all}|${counts.running}|${counts.waiting}|${counts.drafts}|${counts.done}|${Math.round(width)}`;
    if (barSig !== sidebarStatusState.lastBarSig) {
      sidebarStatusState.lastBarSig = barSig;
      const meta = {
        all: { label: T.sbFilterAll, cnt: counts.all },
        running: { label: T.sbFilterRunning, cnt: counts.running },
        waiting: { label: T.sbFilterWaiting, cnt: counts.waiting },
        drafts: { label: T.sbFilterDrafts, cnt: counts.drafts },
        done: { label: T.sbFilterDone, cnt: counts.done },
      };
      bar.querySelectorAll(".mgy-sf-btn").forEach((btn) => {
        const id = btn.getAttribute("data-mgy-sf") || "all";
        const m = meta[id] || meta.all;
        const isActive = cur === id;
        const has = m.cnt > 0;
        btn.classList.toggle("active", isActive);
        btn.classList.toggle("has-items", has);
        btn.classList.toggle("is-live", has && (id === "running" || id === "waiting"));
        btn.setAttribute("aria-selected", isActive ? "true" : "false");
        btn.setAttribute("data-mgy-sf-tip", has || id === "all" ? `${m.label} · ${m.cnt}` : m.label);
        const cntEl = btn.querySelector("[data-mgy-sf-cnt]");
        if (cntEl) cntEl.textContent = has ? String(m.cnt) : "";
      });
      requestAnimationFrame(() => syncSidebarFilterThumb(bar));
    }

    if (cur === "all") {
      sidebarList.style.display = "";
      panel.classList.remove("is-visible");
      decorateNativeSidebarRows();
      decorateNativeProjectHeaders(false);
      updateSidebarStickyFolderCollapse(sidebarList, parent);
    } else {
      sidebarList.style.display = "none";
      renderSidebarFilteredPanel(panel);
      const stickyBar = document.getElementById("mgy-sidebar-sticky-collapse");
      if (stickyBar) stickyBar.style.display = "none";
    }
  }

  function updateSidebarStickyFolderCollapse(sidebarList, parent) {
    // Bottom sticky collapse bar is reserved exclusively for overflow-expanded earlier conversations;
    // regular folder expansion must not show a floating collapse button.
    const stickyBar = document.getElementById("mgy-sidebar-sticky-collapse");
    if (stickyBar) stickyBar.style.display = "none";
  }

  // ---- Mount Clean Monochrome Sidebar Quota Action ----

  function mountSidebarButtons() {
    const qHdr = document.querySelector("#mgy-desktop-quota-card > div:first-child");
    const qRefresh = document.getElementById("mgy-desktop-quota-refresh");
    const qBody = document.getElementById("mgy-desktop-quota-body");

    if (qHdr && qRefresh && !document.getElementById("mgy-desktop-cockpit-btn")) {
      const ckBtn = document.createElement("button");
      ckBtn.id = "mgy-desktop-cockpit-btn";
      ckBtn.type = "button";
      ckBtn.title = T.cockpitTitle;
      ckBtn.innerHTML = ICONS.chart;
      ckBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        openCockpitModal("accounts");
      });
      qHdr.insertBefore(ckBtn, qRefresh);
    }

    if (qBody && !qBody.getAttribute("data-mgy-ck-click")) {
      qBody.setAttribute("data-mgy-ck-click", "1");
      qBody.style.cursor = "pointer";
      qBody.title = T.cockpitTitle;
      qBody.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        openCockpitModal("accounts");
      });
    }
  }

  // ---- Boot & Lifecycle ----

  let lastPath = "";
  let domSyncScheduled = false;
  let lastTurnScanAt = 0;

  function onDomActivity() {
    if (domSyncScheduled) return;
    domSyncScheduled = true;
    requestAnimationFrame(() => {
      domSyncScheduled = false;
      mountSidebarButtons();
      renderSidebarStatusUI();
      mountInNativeNotificationsSettings();
      mountInNativeGeneralSettings();
      if (location.pathname !== lastPath) {
        lastPath = location.pathname;
        const activeCid = getActiveCascadeId();
        if (activeCid) {
          dismissNotificationsForCascade(activeCid);
          const activeRec = sidebarStatusState.trajectories.get(activeCid);
          if (activeRec && activeRec.statusKind === "done" && activeRec.isUnread) {
            activeRec.isUnread = false;
          }
        }
        lastMetaPollAt = Date.now();
        fetchActiveSessionMeta(true);
        sidebarStatusState.lastViewSig = "";
        renderSidebarStatusUI();
      } else {
        const now = Date.now();
        if (now - lastTurnScanAt >= 160) {
          lastTurnScanAt = now;
          updateVisibleTurnFromDOM();
        }
        syncConversationWidgets();
      }
    });
  }

  function boot() {
    ensureStyles();
    mountSidebarButtons();
    renderSidebarStatusUI();
    mountInNativeNotificationsSettings();
    lastPath = location.pathname;
    lastMetaPollAt = Date.now();
    fetchActiveSessionMeta(true);
    fetchSidebarTrajectories(true);
    pullFileLimitsFromGateway();
    loadUIPreferences();
    connectEventsSocket();

    window.addEventListener("mgy-drafts-changed", () => {
      renderSidebarStatusUI();
    });
    window.addEventListener("storage", (ev) => {
      if (ev && ev.key === "mgy_desktop_sidebar_filter") {
        const nextShow = ev.newValue === null ? true : ev.newValue !== "0";
        cockpitState.showDesktopSidebarFilter = nextShow;
        if (cockpitState.uiPrefs && typeof cockpitState.uiPrefs === "object") {
          cockpitState.uiPrefs.showDesktopSidebarFilter = nextShow;
        }
        renderSidebarStatusUI();
        const liveModal = getLiveCockpitModal();
        if (liveModal && cockpitState.tab === "roaming") {
          renderCockpitBody(liveModal, { resetScroll: false });
        }
        return;
      }
      if (ev && (ev.key === "inputDrafts" || ev.key === "pinnedProjectIds" || ev.key === "pinned_conversations_order" || ev.key === "sidebar_collapsed_sections")) {
        renderSidebarStatusUI();
      }
    });
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "visible") {
        fetchSidebarTrajectories(false);
      }
    });

    window.addEventListener("mgy-ai-prefs-updated", () => {
      sessionState.etag = "";
      sessionState.chaptersForKey = "";
      sessionState.dismissedSugKey = "";
      lastMetaPollAt = Date.now();
      fetchActiveSessionMeta(true);
      if (sessionState.outlineOpen) maybeFetchChapters();
    });

    window.addEventListener("resize", () => {
      if (sessionState.outlineOpen) renderOutlinePopover();
      if (sessionState.ctxPopoverOpen) renderContextPopover();
      const liveModal = getLiveCockpitModal();
      if (liveModal) syncCockpitNavIndicator(liveModal);
      renderSidebarStatusUI();
    }, { passive: true });

    document.addEventListener("click", (ev) => {
      const t = ev.target;
      if (sessionState.ctxPopoverOpen && t && !t.closest("#mgy-ctx-popover") && !t.closest("#mgy-composer-ctx-btn")) {
        sessionState.ctxPopoverOpen = false;
        renderComposerContextButton();
        renderContextPopover();
      }
      if (sessionState.outlineOpen && t && !t.closest("#mgy-outline-popover") && !t.closest("#mgy-tb-outline")) {
        sessionState.outlineOpen = false;
        renderTitlebarTurnNav();
        renderOutlinePopover();
      }
    });

    document.addEventListener("keydown", (ev) => {
      if (ev.key !== "Escape") return;
      if (sessionState.ctxPopoverOpen) {
        sessionState.ctxPopoverOpen = false;
        renderComposerContextButton();
        renderContextPopover();
        return;
      }
      if (sessionState.outlineOpen) {
        sessionState.outlineOpen = false;
        renderTitlebarTurnNav();
        renderOutlinePopover();
        return;
      }
      if (cockpitState.confirmSwitchId) {
        cockpitState.confirmSwitchId = "";
        const liveModal = getLiveCockpitModal();
        if (liveModal && cockpitState.tab === "accounts") renderCockpitBody(liveModal, { resetScroll: false });
        return;
      }
      const bd = document.getElementById("mgy-pt-backdrop");
      if (bd) {
        closeCockpitModal();
        return;
      }
      if (sidebarStatusState.filter !== "all") {
        setSidebarFilter("all");
      }
    });

    const unlockAudio = () => {
      try {
        const Ctx = window.AudioContext || window.webkitAudioContext;
        if (Ctx && !audioCtx) audioCtx = new Ctx();
        if (audioCtx && audioCtx.state === "suspended") audioCtx.resume().catch(() => {});
      } catch (_) {}
      document.removeEventListener("pointerdown", unlockAudio);
    };
    document.addEventListener("pointerdown", unlockAudio, { passive: true });

    const obs = new MutationObserver((mutations) => {
      let sawExternal = false;
      for (let i = 0; i < mutations.length; i++) {
        const t = mutations[i].target;
        if (t && t.nodeType === 1 && t.closest && t.closest('[data-mgy-ai-ui="1"]')) continue;
        sawExternal = true;
        break;
      }
      if (!sawExternal) return;
      // Mount the composer context skeleton synchronously before browser paint so the permission menu never jumps
      if (!document.getElementById("mgy-composer-ctx-btn") && getActiveCascadeId()) {
        renderComposerContextButton();
      }
      onDomActivity();
    });
    obs.observe(document.documentElement, { childList: true, subtree: true });

    setInterval(() => {
      if (document.visibilityState !== "visible") return;
      const wsHealthy = Boolean(eventsBus && eventsBus.isOpen());
      if (!wsHealthy && Date.now() - sidebarStatusState.lastFetchedAt >= 8000) {
        fetchSidebarTrajectories(false);
      }
      if (!getActiveCascadeId()) return;
      const isIdle = !sessionState.status || sessionState.status.includes("IDLE");
      if (wsHealthy && isIdle) return;
      if (Date.now() - lastMetaPollAt >= 8000) {
        lastMetaPollAt = Date.now();
        fetchActiveSessionMeta(false);
      }
    }, 8000);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }
})();
