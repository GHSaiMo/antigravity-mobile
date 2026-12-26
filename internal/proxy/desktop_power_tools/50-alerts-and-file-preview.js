  // ---- Feature 5: Browser Live Notifications + Native System Settings Integration ----

  const notifPrefs = {
    enabled: (() => {
      try {
        const v = localStorage.getItem("mgy_desktop_notif_enabled");
        return v === null ? true : v === "1";
      } catch (_) { return true; }
    })(),
    sound: (() => {
      try {
        const v = localStorage.getItem("mgy_desktop_notif_sound");
        return v === null ? true : v === "1";
      } catch (_) { return true; }
    })()
  };

  let prevSummariesMap = null;
  let titleBlinkTimer = null;
  let baseDocTitle = document.title || "Multigravity";
  let audioCtx = null;

  function playAlertChime(kind) {
    if (!notifPrefs.sound) return;
    try {
      const Ctx = window.AudioContext || window.webkitAudioContext;
      if (!Ctx) return;
      if (!audioCtx) audioCtx = new Ctx();
      if (audioCtx.state === "suspended") audioCtx.resume().catch(() => {});
      const now = audioCtx.currentTime;
      const notes = kind === "action" ? [587.33, 880] : (kind === "error" ? [330, 261.63] : [523.25, 659.25, 783.99]);
      notes.forEach((freq, i) => {
        const osc = audioCtx.createOscillator();
        const gain = audioCtx.createGain();
        osc.type = "sine";
        osc.frequency.setValueAtTime(freq, now + i * 0.11);
        gain.gain.setValueAtTime(0.001, now + i * 0.11);
        gain.gain.exponentialRampToValueAtTime(0.08, now + i * 0.11 + 0.02);
        gain.gain.exponentialRampToValueAtTime(0.0001, now + i * 0.11 + 0.24);
        osc.connect(gain);
        gain.connect(audioCtx.destination);
        osc.start(now + i * 0.11);
        osc.stop(now + i * 0.11 + 0.25);
      });
    } catch (_) {}
  }

  function startTitleBlink(badgeText) {
    if (!document.hidden) return;
    stopTitleBlink();
    baseDocTitle = document.title.replace(/^\[[^\]]+\]\s*/, "") || "Multigravity";
    let flip = false;
    titleBlinkTimer = setInterval(() => {
      if (!document.hidden) {
        stopTitleBlink();
        return;
      }
      flip = !flip;
      document.title = flip ? `[${badgeText}] ${baseDocTitle}` : baseDocTitle;
    }, 1100);
  }

  function stopTitleBlink() {
    if (titleBlinkTimer) {
      clearInterval(titleBlinkTimer);
      titleBlinkTimer = null;
      document.title = baseDocTitle;
    }
  }

  const activeSysNotifs = new Map();
  const allActiveSysNotifs = new Set();
  const TOAST_TTL_MS = { done: 7000, error: 12000, action: 20000 };
  const OS_NOTIF_TTL_MS = { done: 8000, error: 12000 };

  function clearTimerSafe(id) {
    if (id && typeof clearTimeout === "function") {
      try { clearTimeout(id); } catch (_) {}
    }
  }

  function closeSysNotif(n, cid) {
    if (!n) return;
    clearTimerSafe(n._mgyAutoCloseTimer);
    n._mgyAutoCloseTimer = 0;
    allActiveSysNotifs.delete(n);
    const key = cid || n._mgyCid || "";
    if (key && activeSysNotifs.get(key) === n) {
      activeSysNotifs.delete(key);
    }
    try { n.close(); } catch (_) {}
  }

  function closeAllSysNotifs() {
    Array.from(allActiveSysNotifs).forEach((n) => closeSysNotif(n, n._mgyCid));
    activeSysNotifs.clear();
    allActiveSysNotifs.clear();
  }

  function dismissNotificationsForCascade(cid) {
    if (!cid) return;
    if (activeSysNotifs.has(cid)) {
      closeSysNotif(activeSysNotifs.get(cid), cid);
    }
    const stack = document.getElementById("mgy-toast-stack");
    if (!stack) return;
    stack.querySelectorAll(`[data-notif-cid="${CSS.escape(cid)}"]`).forEach((el) => {
      if (typeof el._mgyDismiss === "function") el._mgyDismiss();
      else el.remove();
    });
    syncToastClearBar(stack);
  }

  function onAlertTabBecameActive() {
    stopTitleBlink();
    closeAllSysNotifs();
    const activeCid = getActiveCascadeId();
    if (activeCid) {
      dismissNotificationsForCascade(activeCid);
    }
    const stack = document.getElementById("mgy-toast-stack");
    if (stack) {
      stack.querySelectorAll('.mgy-notif-toast:not([data-mgy-copy-toast="1"])').forEach((el) => {
        if (typeof el._mgyArmAutoDismiss === "function") {
          el._mgyArmAutoDismiss();
        }
      });
    }
  }

  window.addEventListener("focus", onAlertTabBecameActive);
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden) onAlertTabBecameActive();
  });
  window.addEventListener("popstate", () => {
    const activeCid = getActiveCascadeId();
    if (activeCid) dismissNotificationsForCascade(activeCid);
  });

  function lookupSidebarTitleByCascadeId(cascadeId) {
    if (!cascadeId) return "";
    try {
      const link = document.querySelector(`a[href="/c/${CSS.escape(cascadeId)}"], [data-cascade-id="${CSS.escape(cascadeId)}"]`);
      if (link) {
        const txt = String(link.getAttribute("title") || link.textContent || "").trim().split("\n")[0].trim();
        if (txt && txt.length >= 2) return txt.slice(0, 80);
      }
    } catch (_) {}
    return "";
  }

  function clearAllInAppToasts() {
    const stack = document.getElementById("mgy-toast-stack");
    if (stack) {
      stack.querySelectorAll('.mgy-notif-toast:not([data-mgy-copy-toast="1"])').forEach((el) => {
        if (typeof el._mgyClearTimer === "function") el._mgyClearTimer();
        el.remove();
      });
      const bar = stack.querySelector(".mgy-notif-clear-bar");
      if (bar) bar.remove();
    }
    closeAllSysNotifs();
    stopTitleBlink();
  }

  function syncToastClearBar(stack) {
    if (!stack) return;
    const cards = Array.from(stack.querySelectorAll('.mgy-notif-toast:not([data-mgy-copy-toast="1"])'));
    let bar = stack.querySelector(".mgy-notif-clear-bar");
    if (cards.length < 2) {
      if (bar) bar.remove();
      return;
    }
    if (!bar) {
      bar = document.createElement("div");
      bar.className = "mgy-notif-clear-bar";
      bar.innerHTML = `
        <span data-notif-count></span>
        <button type="button" class="mgy-notif-clear-btn" data-notif-clear-all="1">${esc(T.notifClearAll)}</button>
      `;
      bar.querySelector("[data-notif-clear-all]").addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        clearAllInAppToasts();
      });
      stack.prepend(bar);
    }
    const countEl = bar.querySelector("[data-notif-count]");
    if (countEl) countEl.textContent = T.notifCountLabel(cards.length);
  }

  function showInAppToast(kind, heading, meta, cascadeId, sysNotif) {
    ensureStyles();
    let stack = document.getElementById("mgy-toast-stack");
    if (!stack) {
      stack = document.createElement("div");
      stack.id = "mgy-toast-stack";
      stack.setAttribute("data-mgy-ai-ui", "1");
      if (IS_RTL) stack.setAttribute("dir", "rtl");
      document.body.appendChild(stack);
    }
    if (cascadeId) {
      stack.querySelectorAll(`[data-notif-cid="${CSS.escape(cascadeId)}"]`).forEach((oldEl) => {
        if (typeof oldEl._mgyClearTimer === "function") oldEl._mgyClearTimer();
        oldEl.remove();
      });
    }

    const iconSvg = kind === "action" ? ICONS.bell : (kind === "error" ? ICONS.alertCircle : ICONS.checkCircle);
    const iconColor = kind === "action"
      ? "var(--mgy-orange-text)"
      : (kind === "error" ? "var(--mgy-red-text)" : "var(--mgy-green-text)");

    const isMetaObj = meta && typeof meta === "object";
    const convTitle = String(isMetaObj ? (meta.conversationTitle || "") : "").trim();
    const workspaceName = String(isMetaObj ? (meta.workspaceName || "") : "").trim();
    const stepCount = Number(isMetaObj ? (meta.stepCount || 0) : 0);
    const summaryText = String(isMetaObj ? (meta.summary || meta.body || "") : (meta || "")).trim();

    const item = document.createElement("div");
    item.className = "mgy-notif-toast";
    if (cascadeId) item.setAttribute("data-notif-cid", cascadeId);
    item.innerHTML = `
      <span style="display:inline-flex;margin-top:2px;color:${iconColor};flex:0 0 auto;">${iconSvg}</span>
      <div style="flex:1 1 auto;min-width:0;">
        <div class="mgy-notif-meta">
          <span class="mgy-notif-status" style="color:${iconColor};">${esc(heading)}</span>
          ${workspaceName ? `<span class="mgy-notif-ws-pill" title="${esc(workspaceName)}">${esc(workspaceName)}</span>` : ""}
          ${stepCount > 0 ? `<span class="mgy-notif-steps">${esc(T.notifSteps(stepCount))}</span>` : ""}
        </div>
        ${convTitle ? `<div class="mgy-notif-title" title="${esc(convTitle)}">${esc(convTitle)}</div>` : ""}
        ${summaryText ? `<div class="mgy-notif-summary">${esc(summaryText)}</div>` : ""}
        ${cascadeId ? `<div class="mgy-notif-cta">${esc(T.notifClickView)}</div>` : ""}
      </div>
      <button data-notif-close type="button" class="mgy-notif-close" aria-label="${esc(T.dismissTip)}" title="${esc(T.dismissTip)}">${ICONS.closeSm}</button>
    `;

    const ttlMs = TOAST_TTL_MS[kind] || TOAST_TTL_MS.done;
    let dismissTimer = 0;
    let remainingMs = ttlMs;
    let timerStartedAt = 0;
    let hovered = false;

    const clearAutoTimer = () => {
      clearTimerSafe(dismissTimer);
      dismissTimer = 0;
      timerStartedAt = 0;
    };

    const dismissBoth = () => {
      clearAutoTimer();
      item.remove();
      syncToastClearBar(stack);
      if (sysNotif) {
        closeSysNotif(sysNotif, cascadeId);
      }
    };

    const armAutoDismiss = () => {
      if (!item.isConnected || hovered || dismissTimer || document.hidden) return;
      timerStartedAt = Date.now();
      dismissTimer = setTimeout(() => {
        dismissTimer = 0;
        if (item.isConnected) dismissBoth();
      }, Math.max(1500, remainingMs));
    };

    item._mgyClearTimer = clearAutoTimer;
    item._mgyDismiss = dismissBoth;
    item._mgyArmAutoDismiss = armAutoDismiss;

    item.addEventListener("mouseenter", () => {
      hovered = true;
      if (dismissTimer) {
        const elapsed = timerStartedAt ? (Date.now() - timerStartedAt) : 0;
        remainingMs = Math.max(2500, remainingMs - elapsed);
        clearAutoTimer();
      }
    });
    item.addEventListener("mouseleave", () => {
      hovered = false;
      armAutoDismiss();
    });

    const closeBtn = item.querySelector("[data-notif-close]");
    if (closeBtn) {
      closeBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        dismissBoth();
      });
    }

    item.addEventListener("click", (ev) => {
      if (ev.target && ev.target.closest && ev.target.closest("[data-notif-close]")) return;
      dismissBoth();
      if (cascadeId && getActiveCascadeId() !== cascadeId) {
        history.pushState(null, "", `/c/${cascadeId}`);
        window.dispatchEvent(new PopStateEvent("popstate"));
      }
    });

    stack.appendChild(item);
    // Keep at most 8 alert cards stacked so viewport stays clean
    const allCards = Array.from(stack.querySelectorAll('.mgy-notif-toast:not([data-mgy-copy-toast="1"])'));
    while (allCards.length > 8) {
      const oldest = allCards.shift();
      if (oldest) {
        if (typeof oldest._mgyClearTimer === "function") oldest._mgyClearTimer();
        const oldCid = oldest.getAttribute("data-notif-cid");
        if (oldCid && activeSysNotifs.has(oldCid)) {
          closeSysNotif(activeSysNotifs.get(oldCid), oldCid);
        }
        oldest.remove();
      }
    }
    syncToastClearBar(stack);
    if (!document.hidden) {
      armAutoDismiss();
    }
    return item;
  }

  function dispatchConversationNotification(kind, payloadOrBody, cascadeId, forceEvenIfActive) {
    if (!notifPrefs.enabled && !forceEvenIfActive) return;
    const isObj = payloadOrBody && typeof payloadOrBody === "object";
    const resolvedCid = String(cascadeId || (isObj ? payloadOrBody.cascadeId : "") || "").trim();
    const isTabFocused = !document.hidden && (typeof document.hasFocus === "function" ? document.hasFocus() : true);
    const isViewingSame = isTabFocused && resolvedCid && getActiveCascadeId() === resolvedCid;
    if (isViewingSame && !forceEvenIfActive) return;

    const heading = kind === "action" ? T.notifActionTitle : (kind === "error" ? T.notifErrorTitle : T.notifDoneTitle);
    const rawBody = stripPushEmojiPrefix(isObj ? (payloadOrBody.body || payloadOrBody.title || "") : String(payloadOrBody || ""));
    const rawConvTitle = stripPushEmojiPrefix(isObj ? (payloadOrBody.conversationTitle || "") : "") || lookupSidebarTitleByCascadeId(resolvedCid);
    const rawWorkspace = String(isObj ? (payloadOrBody.workspaceName || "") : "").trim();
    const rawSummary = String(isObj ? (payloadOrBody.summary || "") : "").trim();
    const stepCount = Number(isObj ? (payloadOrBody.stepCount || 0) : 0);

    const meta = {
      conversationTitle: rawConvTitle,
      workspaceName: rawWorkspace,
      summary: rawSummary || rawBody,
      body: rawBody,
      stepCount: stepCount
    };

    playAlertChime(kind);
    startTitleBlink(rawConvTitle ? `${heading} · ${rawConvTitle}` : heading);

    const osTitle = rawConvTitle
      ? (rawWorkspace ? `[${rawWorkspace}] ${rawConvTitle}` : rawConvTitle)
      : heading;
    const osBody = meta.summary ? `${heading} · ${meta.summary}` : heading;

    let sysNotif = null;
    const shouldFireOS = Boolean(forceEvenIfActive || !isTabFocused);
    if (shouldFireOS && "Notification" in window && Notification.permission === "granted") {
      try {
        if (resolvedCid && activeSysNotifs.has(resolvedCid)) {
          closeSysNotif(activeSysNotifs.get(resolvedCid), resolvedCid);
        }
        const n = new Notification(osTitle, {
          body: osBody,
          tag: "mgy-" + (resolvedCid || "test"),
          requireInteraction: kind === "action"
        });
        n._mgyCid = resolvedCid || "";
        sysNotif = n;
        allActiveSysNotifs.add(n);
        if (resolvedCid) activeSysNotifs.set(resolvedCid, n);
        const osTtl = OS_NOTIF_TTL_MS[kind];
        if (osTtl) {
          n._mgyAutoCloseTimer = setTimeout(() => closeSysNotif(n, resolvedCid), osTtl);
        }
        n.onclose = () => {
          clearTimerSafe(n._mgyAutoCloseTimer);
          n._mgyAutoCloseTimer = 0;
          allActiveSysNotifs.delete(n);
          if (resolvedCid && activeSysNotifs.get(resolvedCid) === n) {
            activeSysNotifs.delete(resolvedCid);
          }
        };
        n.onclick = () => {
          window.focus();
          if (resolvedCid) {
            dismissNotificationsForCascade(resolvedCid);
            if (getActiveCascadeId() !== resolvedCid) {
              history.pushState(null, "", `/c/${resolvedCid}`);
              window.dispatchEvent(new PopStateEvent("popstate"));
            }
          }
          closeSysNotif(n, resolvedCid);
        };
      } catch (_) {}
    }

    showInAppToast(kind, heading, meta, resolvedCid, sysNotif);
  }

  function buildNotificationControlsHtml(includeHeading) {
    const hasSys = "Notification" in window && window.isSecureContext;
    const perm = ("Notification" in window) ? Notification.permission : "unsupported";
    const permText = !hasSys
      ? T.notifInsecure
      : (perm === "granted"
          ? T.notifGranted
          : (perm === "denied"
              ? T.notifDenied
              : (perm === "default" ? T.notifDefault : perm)));

    return `
      ${includeHeading ? `<div class="mgy-sc-sec-title">${esc(T.notifSecTitle)}</div>` : ""}
      <div class="mgy-sc-card">
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(T.notifEnable)}</div>
            <div class="mgy-sc-row-desc">${esc(T.notifEnableDesc)}</div>
          </div>
          <button data-nf-switch="enabled" type="button" role="switch" aria-checked="${notifPrefs.enabled ? "true" : "false"}" class="mgy-switch"><span class="mgy-switch-thumb"></span></button>
        </div>
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(T.notifSound)}</div>
            <div class="mgy-sc-row-desc">${esc(T.notifSoundDesc)}</div>
          </div>
          <button data-nf-switch="sound" type="button" role="switch" aria-checked="${notifPrefs.sound ? "true" : "false"}" class="mgy-switch"><span class="mgy-switch-thumb"></span></button>
        </div>
        <div class="mgy-sc-row" style="flex-wrap:wrap;">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(T.notifSysPerm)}</div>
            <div class="mgy-sc-row-desc">${esc(permText)}</div>
          </div>
          <div style="display:inline-flex;align-items:center;gap:6px;flex:0 0 auto;">
            ${hasSys && perm === "default" ? `
              <button data-nf-grant type="button" class="mgy-sc-btn primary sm">${esc(T.notifGrantBtn)}</button>
            ` : ""}
            <button data-nf-test type="button" class="mgy-sc-btn sm">${esc(T.notifTestBtn)}</button>
          </div>
        </div>
      </div>
    `;
  }

  function bindNotificationControlEvents(container, rerender) {
    container.querySelectorAll("[data-nf-switch]").forEach((sw) => {
      sw.addEventListener("click", () => {
        const key = sw.getAttribute("data-nf-switch");
        notifPrefs[key] = !notifPrefs[key];
        sw.setAttribute("aria-checked", notifPrefs[key] ? "true" : "false");
        try {
          localStorage.setItem(
            key === "enabled" ? "mgy_desktop_notif_enabled" : "mgy_desktop_notif_sound",
            notifPrefs[key] ? "1" : "0"
          );
        } catch (_) {}
        if (typeof flashCockpitSyncPill === "function" && container.closest("#mgy-pt-modal")) {
          flashCockpitSyncPill(pick20("已保存", "已儲存", "Saved", "保存済み", "Kaydedildi", "Đã lưu", "저장됨", "Salvo", "Сохранено", "Guardado", "Gespeichert", "Enregistré", "Tersimpan", "บันทึกแล้ว", "Salvato", "Zapisano", "تم الحفظ", "Збережено", "נשמר", "Disimpan"), false);
        }
      });
    });
    const grantBtn = container.querySelector("[data-nf-grant]");
    if (grantBtn) {
      grantBtn.addEventListener("click", async () => {
        try { await Notification.requestPermission(); } catch (_) {}
        rerender();
      });
    }
    const testBtn = container.querySelector("[data-nf-test]");
    if (testBtn) {
      testBtn.addEventListener("click", () => {
        const activeCid = getActiveCascadeId();
        const fallbackTitle = pick20(
          "Multigravity 测试对话",
          "Multigravity 測試對話",
          "Multigravity Test Session",
          "Multigravity テスト会話",
          "Multigravity Test Oturumu",
          "Phiên thử nghiệm Multigravity",
          "Multigravity 테스트 대화",
          "Sessão de Teste Multigravity",
          "Тестовая сессия Multigravity",
          "Sesión de prueba de Multigravity",
          "Multigravity-Testsitzung",
          "Session de test Multigravity",
          "Sesi Uji Multigravity",
          "เซสชันทดสอบ Multigravity",
          "Sessione di test Multigravity",
          "Sesja testowa Multigravity",
          "جلسة اختبار Multigravity",
          "Тестова сесія Multigravity",
          "סשן בדיקה של Multigravity",
          "Sesi Ujian Multigravity"
        );
        dispatchConversationNotification("done", {
          conversationTitle: lookupSidebarTitleByCascadeId(activeCid) || fallbackTitle,
          workspaceName: "multigravity",
          summary: T.notifTestBody,
          stepCount: 18
        }, "", true);
      });
    }
  }

  // Mount directly inside Antigravity's native System Settings -> Notifications screen (P9b)
  function mountInNativeNotificationsSettings() {
    const navBtn = document.querySelector('[data-testid="settings-nav-item-Notifications"]');
    if (!navBtn) return;

    const containers = document.querySelectorAll("div.max-w-2xl.mx-auto");
    let targetCol = null;
    for (let i = 0; i < containers.length; i++) {
      const c = containers[i];
      const hdr = c.firstElementChild;
      const txt = ((hdr ? hdr.textContent : c.textContent) || "").slice(0, 160);
      const trimmedTxt = txt.trim();
      const hEl = hdr ? hdr.querySelector("h1,h2,h3") : null;
      const hTxt = (hEl ? hEl.textContent : "").trim();
      if (
        txt.includes("消息与通知") ||
        txt.includes("Notifications") ||
        txt.includes("通知偏好") ||
        txt.includes("通知設定") ||
        txt.includes("デスクトップ通知") ||
        txt.includes("桌面通知") ||
        txt.includes("Уведомления") ||
        txt.includes("Notificaciones") ||
        txt.includes("Benachrichtigungen") ||
        txt.includes("Notifikasi") ||
        txt.includes("การแจ้งเตือน") ||
        txt.includes("Notifiche") ||
        txt.includes("Powiadomienia") ||
        txt.includes("الإشعارات") ||
        txt.includes("Сповіщення") ||
        txt.includes("התראות") ||
        txt.includes("Pemberitahuan") ||
        txt.includes("Notificações") ||
        txt.includes("Bildirimler") ||
        txt.includes("Thông báo") ||
        txt.includes("알림") ||
        hTxt === "通知" ||
        /^通知(?:\s|$|[：:·\-—(（])/.test(trimmedTxt)
      ) {
        targetCol = c;
        break;
      }
    }
    if (!targetCol) return;

    ensureStyles();
    let sec = targetCol.querySelector("#mgy-native-notif-section");
    if (!sec) {
      sec = document.createElement("div");
      sec.id = "mgy-native-notif-section";
      sec.className = "space-y-2";
      sec.setAttribute("data-mgy-ai-ui", "1");
      if (IS_RTL) sec.setAttribute("dir", "rtl");
      targetCol.appendChild(sec);
      renderNativeNotifSection(sec);
    }
  }

  function renderNativeNotifSection(sec) {
    if (!sec || !sec.isConnected) return;
    const bridgeTxt = pick20(
      "在 Multigravity 统一设置中心管理额度、AI 辅助与跨端同步偏好",
      "在 Multigravity 統一設定中心管理額度、AI 輔助與跨端同步偏好",
      "Manage Quotas, AI Assist, Cross-Device Sync & Updates in one place",
      "クォータ・AI翻訳・同期設定をまとめて管理",
      "Kotalar, AI Yardım, Cihazlar Arası Eşitleme ve Güncellemeleri tek yerden yönetin",
      "Quản lý Hạn mức, AI Assist, Đồng bộ đa thiết bị và Cập nhật tại một nơi",
      "할당량, AI 어시스트, 기기 간 동기화 및 업데이트를 한곳에서 관리",
      "Gerencie Cotas, AI Assist, Sincronização e Atualizações em um só lugar",
      "Управляйте квотами, ИИ-ассистентом, синхронизацией и обновлениями в одном месте",
      "Administra cuotas, AI Assist, sincronización y actualizaciones en un solo lugar",
      "Kontingente, KI-Assistent, Synchronisierung und Updates zentral verwalten",
      "Gérez quotas, assistant IA, synchronisation et mises à jour au même endroit",
      "Kelola Kuota, Asisten AI, Sinkronisasi Lintas Perangkat & Pembaruan di satu tempat",
      "จัดการโควตา ผู้ช่วย AI การซิงค์ข้ามอุปกรณ์ และการอัปเดตได้ในที่เดียว",
      "Gestisci quote, Assistente AI, sincronizzazione e aggiornamenti in un unico posto",
      "Zarządzaj limitami, Asystentem AI, synchronizacją i aktualizacjami w jednym miejscu",
      "إدارة الحصص ومساعد AI والمزامنة عبر الأجهزة والتحديثات في مكان واحد",
      "Керуйте квотами, ШІ-помічником, синхронізацією й оновленнями в одному місці",
      "נהל מכסות, עוזר AI, סנכרון בין מכשירים ועדכונים במקום אחד",
      "Urus Kuota, Pembantu AI, Penyegerakan Merentas Peranti & Kemas Kini di satu tempat"
    );
    const bridgeBtn = pick20("打开设置中心 →", "開啟設定中心 →", "Open Center →", "設定センターを開く →", "Merkezi Aç →", "Mở trung tâm →", "제어 센터 열기 →", "Abrir Central →", "Открыть центр →", "Abrir centro →", "Zentrale öffnen →", "Ouvrir le centre →", "Buka Pusat →", "เปิดศูนย์ควบคุม →", "Apri Centro →", "Otwórz Centrum →", "فتح المركز ←", "Відкрити центр →", "פתח מרכז ←", "Buka Pusat →");
    sec.innerHTML = `
      <div class="mgy-sc-bridge-bar">
        <span>${esc(bridgeTxt)}</span>
        <button type="button" class="mgy-sc-bridge-btn" data-open-mgy-center="system">${esc(bridgeBtn)}</button>
      </div>
      <div class="flex flex-col gap-1">
        <h3 class="m-0 font-medium">${esc(T.notifSecTitle)}</h3>
      </div>
      ${buildNotificationControlsHtml()}
    `;
    bindNotificationControlEvents(sec, () => renderNativeNotifSection(sec));
    const bBtn = sec.querySelector("[data-open-mgy-center]");
    if (bBtn) bBtn.addEventListener("click", () => openCockpitModal("system"));
  }

  // ---- Feature 6: Configurable File Inline Preview Limit & Direct Disk-Streamed Download ----

  const DEFAULT_MAX_PREVIEW_MB = 20;
  const DEFAULT_MAX_UPLOAD_MB = 200;
  const RELAY_MAX_SINGLE_FILE_MB = 64;

  function isRelayOriginDesktop() {
    try {
      if (window.__MGY_E2EE__ && typeof window.__MGY_E2EE__.isRelayOrigin === "function") {
        return Boolean(window.__MGY_E2EE__.isRelayOrigin());
      }
      const h = String(window.location.hostname || "").toLowerCase();
      return window.location.protocol === "https:" && h.startsWith("r-");
    } catch (_) {
      return false;
    }
  }

  function formatFileLimitOption(v, isDownload) {
    if (isDownload && v === 0) return T.fileUnlimited;
    const rawBase = v >= 1024 && v % 1024 === 0 ? `${v / 1024} GB` : `${v} MB`;
    const base = IS_RTL ? `\u2066${rawBase}\u2069` : rawBase;
    if (isDownload && v === RELAY_MAX_SINGLE_FILE_MB) return `${base} (${T.fileRelayCapTag})`;
    if (v > RELAY_MAX_SINGLE_FILE_MB) return `${base} (${T.fileLanOnlyTag})`;
    return base;
  }

  function syncRoamingFileLimitSelects() {
    const modal = document.getElementById("mgy-pt-modal");
    if (!modal) return;
    const prevSel = modal.querySelector('[data-roam-fl="maxPreviewMB"]');
    if (prevSel && Array.from(prevSel.options).some((o) => Number(o.value) === fileLimitPrefs.maxPreviewMB)) {
      prevSel.value = String(fileLimitPrefs.maxPreviewMB);
    }
    const dlSel = modal.querySelector('[data-roam-fl="maxDownloadMB"]');
    if (dlSel && Array.from(dlSel.options).some((o) => Number(o.value) === fileLimitPrefs.maxDownloadMB)) {
      dlSel.value = String(fileLimitPrefs.maxDownloadMB);
    }
    const upSel = modal.querySelector('[data-roam-fl="maxUploadMB"]');
    if (upSel && Array.from(upSel.options).some((o) => Number(o.value) === fileLimitPrefs.maxUploadMB)) {
      upSel.value = String(fileLimitPrefs.maxUploadMB);
    }
  }

  const fileLimitPrefs = {
    maxPreviewMB: (() => {
      try {
        const v = Number(localStorage.getItem("mgy_max_preview_mb") || String(DEFAULT_MAX_PREVIEW_MB));
        return Number.isFinite(v) && v >= 5 ? v : DEFAULT_MAX_PREVIEW_MB;
      } catch (_) { return DEFAULT_MAX_PREVIEW_MB; }
    })(),
    maxDownloadMB: (() => {
      try {
        const raw = localStorage.getItem("mgy_max_download_mb");
        if (raw === null) return 0;
        const v = Number(raw);
        return Number.isFinite(v) && v >= 0 ? v : 0;
      } catch (_) { return 0; }
    })(),
    maxUploadMB: (() => {
      try {
        const v = Number(localStorage.getItem("mgy_max_upload_mb") || String(DEFAULT_MAX_UPLOAD_MB));
        return Number.isFinite(v) && v >= 10 ? v : DEFAULT_MAX_UPLOAD_MB;
      } catch (_) { return DEFAULT_MAX_UPLOAD_MB; }
    })()
  };

  function applyFileLimitStateFromServer(d) {
    if (!d || typeof d !== "object") return false;
    let changed = false;
    if (typeof d.maxPreviewMB === "number" && d.maxPreviewMB >= 5) {
      if (fileLimitPrefs.maxPreviewMB !== d.maxPreviewMB) changed = true;
      fileLimitPrefs.maxPreviewMB = d.maxPreviewMB;
      try { localStorage.setItem("mgy_max_preview_mb", String(d.maxPreviewMB)); } catch (_) {}
    }
    if (typeof d.maxDownloadMB === "number" && d.maxDownloadMB >= 0) {
      if (fileLimitPrefs.maxDownloadMB !== d.maxDownloadMB) changed = true;
      fileLimitPrefs.maxDownloadMB = d.maxDownloadMB;
      try { localStorage.setItem("mgy_max_download_mb", String(d.maxDownloadMB)); } catch (_) {}
    }
    if (typeof d.maxUploadMB === "number" && d.maxUploadMB >= 10) {
      if (fileLimitPrefs.maxUploadMB !== d.maxUploadMB) changed = true;
      fileLimitPrefs.maxUploadMB = d.maxUploadMB;
      try { localStorage.setItem("mgy_max_upload_mb", String(d.maxUploadMB)); } catch (_) {}
    }
    return changed;
  }

  async function pullFileLimitsFromGateway() {
    try {
      const res = await fetch("/gateway/file-limits", { credentials: "same-origin" });
      if (!res.ok) return;
      const d = await res.json();
      const changed = applyFileLimitStateFromServer(d);
      if (changed && typeof cockpitState !== "undefined" && cockpitState.tab === "roaming") {
        const modal = document.getElementById("mgy-pt-modal");
        if (modal) renderCockpitBody(modal, { resetScroll: false });
      } else {
        syncRoamingFileLimitSelects();
      }
    } catch (_) {}
  }

  async function pushFileLimitsToGateway(patch) {
    if (typeof patch.maxPreviewMB === "number") {
      fileLimitPrefs.maxPreviewMB = patch.maxPreviewMB;
      try { localStorage.setItem("mgy_max_preview_mb", String(patch.maxPreviewMB)); } catch (_) {}
    }
    if (typeof patch.maxDownloadMB === "number") {
      fileLimitPrefs.maxDownloadMB = patch.maxDownloadMB;
      try { localStorage.setItem("mgy_max_download_mb", String(patch.maxDownloadMB)); } catch (_) {}
    }
    if (typeof patch.maxUploadMB === "number") {
      fileLimitPrefs.maxUploadMB = patch.maxUploadMB;
      try { localStorage.setItem("mgy_max_upload_mb", String(patch.maxUploadMB)); } catch (_) {}
    }
    try {
      const res = await fetch("/gateway/file-limits", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(patch)
      });
      if (!res.ok) return false;
      try {
        const d = await res.json();
        applyFileLimitStateFromServer(d);
      } catch (_) {}
      if (typeof cockpitState !== "undefined" && cockpitState.tab === "roaming") {
        const modal = document.getElementById("mgy-pt-modal");
        if (modal) renderCockpitBody(modal, { resetScroll: false });
      }
      return true;
    } catch (_) {
      return false;
    }
  }

  window.__mgyPreviewLimitBytes = function(_isMedia) {
    const raw = Number(fileLimitPrefs.maxPreviewMB) > 0 ? Number(fileLimitPrefs.maxPreviewMB) : DEFAULT_MAX_PREVIEW_MB;
    const eff = isRelayOriginDesktop() ? Math.min(raw, RELAY_MAX_SINGLE_FILE_MB) : raw;
    return eff * 1024 * 1024;
  };

  window.__mgyUploadLimitBytes = function() {
    const raw = Number(fileLimitPrefs.maxUploadMB) >= 10 ? Number(fileLimitPrefs.maxUploadMB) : DEFAULT_MAX_UPLOAD_MB;
    const eff = isRelayOriginDesktop() ? Math.min(raw, RELAY_MAX_SINGLE_FILE_MB) : raw;
    return eff * 1024 * 1024;
  };

  window.__mgyPreviewBlockedMsg = function(sizeBytes, capBytes) {
    const sizeMB = Math.max(1, Math.ceil((Number(sizeBytes) || 0) / 1048576));
    if (isRelayOriginDesktop() && Number(sizeBytes) > RELAY_MAX_SINGLE_FILE_MB * 1048576) {
      return T.relayDownloadBlockedMsg(sizeMB);
    }
    const capMB = Math.max(1, Math.round((Number(capBytes) || DEFAULT_MAX_PREVIEW_MB * 1048576) / 1048576));
    return T.previewBlockedMsg(sizeMB, capMB);
  };

  function buildGatewayRawDownloadUrl(rawUri, convId) {
    let clean = String(rawUri || "").trim();
    if (!clean) return "";
    try {
      if (clean.startsWith("file://")) {
        clean = decodeURIComponent(clean.slice(7));
      } else if (/^[a-z0-9+.-]+:\/\//i.test(clean) && !clean.startsWith("http://") && !clean.startsWith("https://")) {
        const u = new URL(clean);
        clean = decodeURIComponent(u.pathname || "");
      }
    } catch (_) {}
    clean = clean.split("#")[0].split("?")[0];
    if (!clean) return "";
    const params = new URLSearchParams();
    params.set("uri", clean);
    const cid = convId || getActiveCascadeId() || "";
    if (cid) params.set("cascade_id", cid);
    params.set("download", "1");
    return `/api/v1/files/raw?${params.toString()}`;
  }

  window.__mgyTriggerDirectDownload = function(rawUri, convId, knownSizeBytes) {
    const sizeBytes = Number(knownSizeBytes) || 0;
    const maxDlMB = Number(fileLimitPrefs.maxDownloadMB) || 0;
    const onRelay = isRelayOriginDesktop();
    if (onRelay) {
      if (maxDlMB > 0 && maxDlMB < RELAY_MAX_SINGLE_FILE_MB && sizeBytes > maxDlMB * 1048576) {
        const sizeMB = Math.ceil(sizeBytes / 1048576);
        showInAppToast("error", T.notifErrorTitle, { summary: T.downloadBlockedMsg(sizeMB, maxDlMB) }, "");
        return true;
      }
      if (sizeBytes > RELAY_MAX_SINGLE_FILE_MB * 1048576) {
        const sizeMB = Math.ceil(sizeBytes / 1048576);
        showInAppToast("error", T.notifErrorTitle, { summary: T.relayDownloadBlockedMsg(sizeMB) }, "");
        return true;
      }
    } else if (maxDlMB > 0 && sizeBytes > maxDlMB * 1048576) {
      const sizeMB = Math.ceil(sizeBytes / 1048576);
      showInAppToast("error", T.notifErrorTitle, { summary: T.downloadBlockedMsg(sizeMB, maxDlMB) }, "");
      return true;
    }
    const dlUrl = buildGatewayRawDownloadUrl(rawUri, convId);
    if (!dlUrl) return false;
    const a = document.createElement("a");
    a.href = dlUrl;
    a.rel = "noopener";
    a.style.display = "none";
    document.body.appendChild(a);
    a.click();
    setTimeout(() => a.remove(), 1000);
    return true;
  };

  window.__mgyRenderDirectDownloadBtn = function(ReactObj, rawUri, convId, sizeBytes) {
    if (!ReactObj || typeof ReactObj.createElement !== "function" || !rawUri) return null;
    if (isRelayOriginDesktop() && Number(sizeBytes) > RELAY_MAX_SINGLE_FILE_MB * 1048576) {
      return null;
    }
    const sizeMB = sizeBytes > 0 ? Math.max(1, Math.ceil(Number(sizeBytes) / 1048576)) : 0;
    return ReactObj.createElement(
      "button",
      {
        type: "button",
        onClick: (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          window.__mgyTriggerDirectDownload(rawUri, convId, sizeBytes);
        },
        style: {
          marginTop: "14px",
          height: "32px",
          padding: "0 14px",
          borderRadius: "8px",
          border: "1px solid var(--border, #2a2a2a)",
          background: "var(--primary, #007acc)",
          color: "var(--primary-foreground, #ffffff)",
          fontSize: "12.5px",
          fontWeight: 500,
          cursor: "pointer",
          display: "inline-flex",
          alignItems: "center",
          gap: "6px"
        }
      },
      T.directDownloadBtn(sizeMB)
    );
  };

  function renderNativeFileLimitsSection(sec) {
    if (!sec || !sec.isConnected) return;
    const bridgeTxt = pick20(
      "在 Multigravity 统一设置中心一站管理文件限额与全部跨端同步偏好",
      "在 Multigravity 統一設定中心一站管理檔案上限與全部跨端同步偏好",
      "Manage all Gateway, File Limits & Cross-Device Sync Preferences in one unified panel",
      "ゲートウェイ共通・ファイル上限・クロス端末同期設定を統合パネルで管理",
      "Tüm Ağ Geçidi, Dosya Sınırları ve Eşitleme Tercihlerini tek panelde yönetin",
      "Quản lý toàn bộ Cổng kết nối, Giới hạn tệp và Tùy chọn đồng bộ trong một bảng thống nhất",
      "게이트웨이, 파일 용량 제한 및 기기 간 동기화 설정을 한 패널에서 관리",
      "Gerencie Gateway, Limites de Arquivo e Preferências de Sincronização em um painel único",
      "Управляйте настройками шлюза, лимитами файлов и синхронизацией в единой панели",
      "Administra el gateway, los límites de archivo y la sincronización en un solo panel",
      "Gateway, Dateilimits und geräteübergreifende Einstellungen in einem Panel verwalten",
      "Gérez passerelle, limites de fichiers et préférences de synchronisation dans un seul panneau",
      "Kelola semua pengaturan Gateway, Batas File & Sinkronisasi Lintas Perangkat dalam satu panel",
      "จัดการตั้งค่า Gateway ขีดจำกัดไฟล์ และการซิงค์ข้ามอุปกรณ์ทั้งหมดได้ในหน้าเดียว",
      "Gestisci gateway, limiti file e preferenze di sincronizzazione in un unico pannello",
      "Zarządzaj gatewayem, limitami plików i preferencjami synchronizacji w jednym panelu",
      "إدارة البوابة وحدود الملفات وجميع تفضيلات المزامنة عبر الأجهزة من لوحة واحدة",
      "Керуйте шлюзом, лімітами файлів і всіма налаштуваннями синхронізації в одній панелі",
      "נהל את השער, מגבלות הקבצים וכל העדפות הסנכרון בין מכשירים בלוח אחד",
      "Urus semua tetapan Gerbang, Had Fail & Penyegerakan Merentas Peranti dalam satu panel"
    );
    const bridgeBtn = pick20("打开设置中心 →", "開啟設定中心 →", "Open Center →", "設定センターを開く →", "Merkezi Aç →", "Mở trung tâm →", "제어 센터 열기 →", "Abrir Central →", "Открыть центр →", "Abrir centro →", "Zentrale öffnen →", "Ouvrir le centre →", "Buka Pusat →", "เปิดศูนย์ควบคุม →", "Apri Centro →", "Otwórz Centrum →", "فتح المركز ←", "Відкрити центр →", "פתח מרכז ←", "Buka Pusat →");
    sec.innerHTML = `
      <div class="mgy-sc-bridge-bar" style="margin-top:12px;">
        <span>${esc(bridgeTxt)}</span>
        <button type="button" class="mgy-sc-bridge-btn" data-open-mgy-roaming="1">${esc(bridgeBtn)}</button>
      </div>
    `;
    const openCenterBtn = sec.querySelector("[data-open-mgy-roaming]");
    if (openCenterBtn) {
      openCenterBtn.addEventListener("click", () => openCockpitModal("roaming"));
    }
  }

  function mountInNativeGeneralSettings() {
    const orderSelect = document.getElementById("mgy-desktop-conversation-order");
    const orderCard = orderSelect ? orderSelect.closest("div.rounded-lg.border") : null;
    const layoutAnchor = !orderCard ? document.getElementById("general-interface-layout") : null;
    const anchorEl = orderCard || layoutAnchor;
    const parentCol = anchorEl ? anchorEl.parentElement : null;
    if (!parentCol) return;

    let sec = parentCol.querySelector("#mgy-native-file-limits-section");
    if (!sec) {
      sec = document.createElement("div");
      sec.id = "mgy-native-file-limits-section";
      sec.setAttribute("data-mgy-ai-ui", "1");
      if (IS_RTL) sec.setAttribute("dir", "rtl");
      if (orderCard && orderCard.nextSibling) {
        parentCol.insertBefore(sec, orderCard.nextSibling);
      } else if (layoutAnchor) {
        parentCol.insertBefore(sec, layoutAnchor);
      } else {
        parentCol.appendChild(sec);
      }
      renderNativeFileLimitsSection(sec);
    }
  }

