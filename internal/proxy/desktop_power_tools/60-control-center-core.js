  // ---- Feature 3: Unified Multigravity Control Center (Accounts, Tokens, AI, Sync, System) ----

  const cockpitState = {
    tab: "accounts", // "accounts" | "tokens" | "ai" | "ai_logs" | "roaming" | "system"
    quotas: null,
    autoSwitch: null,
    tokenHistory: null,
    selfUpdate: null,
    uiPrefs: null,
    orderMode: "activity",
    loadingQuotas: false,
    loadingTokens: false,
    loadingSelfUpdate: false,
    applyingSelfUpdate: false,
    refreshingMcp: false,
    mcpRefreshStatus: "",
    mcpRefreshError: "",
    mcpServerCount: null,
    switchingId: "",
    confirmSwitchId: "",
    savingAutoSwitch: false,
    pendingPrefsPatches: 0,
    syncPillTimer: null,
    loadedTabs: Object.create(null),
    maskEmail: (() => {
      try { return localStorage.getItem("mgy_cockpit_mask_email") === "1"; } catch (_) { return false; }
    })(),
    showDesktopSidebarFilter: (() => {
      try {
        const v = localStorage.getItem("mgy_desktop_sidebar_filter");
        return v === null ? true : v !== "0";
      } catch (_) { return true; }
    })()
  };

  function getLiveCockpitModal() {
    const el = document.getElementById("mgy-pt-modal");
    return el && el.isConnected ? el : null;
  }

  function flashCockpitSyncPill(msg, isError) {
    const modal = getLiveCockpitModal();
    if (!modal) return;
    const pill = modal.querySelector("[data-ck-sync-pill]");
    if (!pill) return;
    pill.textContent = msg || pick20("已同步", "已同步", "Synced", "同期済み", "Eşitlendi", "Đã đồng bộ", "동기화됨", "Sincronizado", "Синхронизировано", "Sincronizado", "Synchronisiert", "Synchronisé", "Tersinkron", "ซิงค์แล้ว", "Sincronizzato", "Zsynchronizowano", "تمت المزامنة", "Синхронізовано", "סונכרן", "Disegerakkan");
    pill.classList.toggle("err", !!isError);
    pill.classList.add("show");
    if (cockpitState.syncPillTimer) clearTimeout(cockpitState.syncPillTimer);
    cockpitState.syncPillTimer = setTimeout(() => {
      cockpitState.syncPillTimer = null;
      const livePill = document.querySelector("#mgy-pt-modal [data-ck-sync-pill]");
      if (livePill) livePill.classList.remove("show");
    }, isError ? 2600 : 1600);
  }

  window.__mgyFlashCenterSyncPill = flashCockpitSyncPill;

  async function loadUIPreferences() {
    try {
      const res = await fetch("/gateway/ui-preferences", { credentials: "same-origin" });
      if (!res.ok) return;
      const d = await res.json();
      if (!d || typeof d !== "object") return;
      if (cockpitState.pendingPrefsPatches > 0) return;
      const prevMask = cockpitState.maskEmail;
      const prevSidebarFilter = cockpitState.showDesktopSidebarFilter;
      cockpitState.uiPrefs = d;
      if (typeof d.cockpitEmailMasked === "boolean" && Number(d.updatedAtMs) > 0) {
        cockpitState.maskEmail = d.cockpitEmailMasked;
        try { localStorage.setItem("mgy_cockpit_mask_email", d.cockpitEmailMasked ? "1" : "0"); } catch (_) {}
      }
      if (typeof d.showDesktopSidebarFilter === "boolean" && Number(d.updatedAtMs) > 0) {
        cockpitState.showDesktopSidebarFilter = d.showDesktopSidebarFilter;
        try { localStorage.setItem("mgy_desktop_sidebar_filter", d.showDesktopSidebarFilter ? "1" : "0"); } catch (_) {}
      }
      if (prevSidebarFilter !== cockpitState.showDesktopSidebarFilter) {
        renderSidebarStatusUI();
      }
      const modal = getLiveCockpitModal();
      if (!modal) return;
      updateCockpitChrome(modal);
      if (cockpitState.tab === "roaming") {
        renderCockpitBody(modal, { resetScroll: false });
      } else if (cockpitState.tab === "accounts" && prevMask !== cockpitState.maskEmail) {
        renderCockpitBody(modal, { resetScroll: false });
      }
    } catch (_) {}
  }

  async function patchUIPreferences(patch, opts) {
    const silentRender = !!(opts && opts.silentRender);
    const prevPrefs = cockpitState.uiPrefs ? Object.assign({}, cockpitState.uiPrefs) : null;
    const prevMask = cockpitState.maskEmail;
    const prevSidebarFilter = cockpitState.showDesktopSidebarFilter;
    cockpitState.uiPrefs = Object.assign({}, cockpitState.uiPrefs || {}, patch);
    if (typeof patch.cockpitEmailMasked === "boolean") {
      cockpitState.maskEmail = patch.cockpitEmailMasked;
      try { localStorage.setItem("mgy_cockpit_mask_email", patch.cockpitEmailMasked ? "1" : "0"); } catch (_) {}
    }
    if (typeof patch.showDesktopSidebarFilter === "boolean") {
      cockpitState.showDesktopSidebarFilter = patch.showDesktopSidebarFilter;
      try { localStorage.setItem("mgy_desktop_sidebar_filter", patch.showDesktopSidebarFilter ? "1" : "0"); } catch (_) {}
      renderSidebarStatusUI();
    }
    const modalNow = getLiveCockpitModal();
    if (modalNow) {
      updateCockpitChrome(modalNow);
      if (!silentRender && (cockpitState.tab === "roaming" || cockpitState.tab === "accounts")) {
        renderCockpitBody(modalNow, { resetScroll: false });
      }
    }
    cockpitState.pendingPrefsPatches++;
    try {
      const res = await fetch("/gateway/ui-preferences", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(patch)
      });
      if (!res.ok) throw new Error("HTTP " + res.status);
      const updated = await res.json().catch(() => null);
      if (cockpitState.pendingPrefsPatches <= 1 && updated && typeof updated === "object") {
        cockpitState.uiPrefs = updated;
      }
      flashCockpitSyncPill(pick20("已同步", "已同步", "Synced", "同期済み", "Eşitlendi", "Đã đồng bộ", "동기화됨", "Sincronizado", "Синхронизировано", "Sincronizado", "Synchronisiert", "Synchronisé", "Tersinkron", "ซิงค์แล้ว", "Sincronizzato", "Zsynchronizowano", "تمت المزامنة", "Синхронізовано", "סונכרן", "Disegerakkan"), false);
    } catch (_) {
      if (cockpitState.pendingPrefsPatches <= 1) {
        if (prevPrefs) cockpitState.uiPrefs = prevPrefs;
        cockpitState.maskEmail = prevMask;
        try { localStorage.setItem("mgy_cockpit_mask_email", prevMask ? "1" : "0"); } catch (__) {}
        cockpitState.showDesktopSidebarFilter = prevSidebarFilter;
        try { localStorage.setItem("mgy_desktop_sidebar_filter", prevSidebarFilter ? "1" : "0"); } catch (__) {}
        renderSidebarStatusUI();
        const liveModal = getLiveCockpitModal();
        if (liveModal) {
          updateCockpitChrome(liveModal);
          if (cockpitState.tab === "roaming" || cockpitState.tab === "accounts") {
            renderCockpitBody(liveModal, { resetScroll: false });
          }
        }
      }
      const errMsg = pick20("同步失败", "同步失敗", "Sync failed", "同期失敗", "Eşitleme başarısız", "Đồng bộ thất bại", "동기화 실패", "Falha na sincronização", "Ошибка синхронизации", "Error de sincronización", "Synchronisierung fehlgeschlagen", "Échec de la synchronisation", "Sinkronisasi gagal", "ซิงค์ไม่สำเร็จ", "Sincronizzazione non riuscita", "Synchronizacja nie powiodła się", "فشلت المزامنة", "Помилка синхронізації", "הסנכרון נכשל", "Penyegerakan gagal");
      flashCockpitSyncPill(errMsg, true);
      showInAppToast("error", errMsg, { summary: pick20("偏好保存至网关失败，已恢复原值。", "偏好儲存至閘道失敗，已恢復原值。", "Could not save preference to gateway.", "ゲートウェイへの設定保存に失敗しました。", "Tercih ağ geçidine kaydedilemedi.", "Không thể lưu tùy chọn vào cổng kết nối.", "게이트웨이에 설정을 저장하지 못했습니다.", "Não foi possível salvar a preferência no gateway.", "Не удалось сохранить настройку в шлюзе.", "No se pudo guardar la preferencia en el gateway.", "Einstellung konnte nicht im Gateway gespeichert werden.", "Impossible d'enregistrer la préférence sur la passerelle.", "Gagal menyimpan preferensi ke Gateway.", "ไม่สามารถบันทึกการตั้งค่าไปยัง Gateway ได้", "Impossibile salvare la preferenza sul gateway.", "Nie udało się zapisać ustawienia w gatewayu.", "تعذر حفظ التفضيل على البوابة.", "Не вдалося зберегти налаштування у шлюзі.", "לא ניתן לשמור את ההעדפה בשער.", "Gagal menyimpan keutamaan ke gerbang.") }, "");
    } finally {
      cockpitState.pendingPrefsPatches = Math.max(0, cockpitState.pendingPrefsPatches - 1);
    }
  }

  function normalizeOrderModeValue(raw) {
    const s = String(raw || "").trim().toLowerCase();
    if (s === "creation" || s === "manual" || s === "created") return "creation";
    if (s === "last_prompt" || s === "last_user_prompt" || s === "lastprompt" || s === "prompt") return "last_prompt";
    return "activity";
  }

  async function loadOrderMode() {
    try {
      const res = await fetch("/gateway/conversation-order", { credentials: "same-origin" });
      if (!res.ok) return;
      const d = await res.json();
      if (d && typeof d.orderMode === "string") {
        const nextMode = normalizeOrderModeValue(d.orderMode);
        const changed = cockpitState.orderMode !== nextMode;
        cockpitState.orderMode = nextMode;
        if (changed && cockpitState.tab === "roaming") {
          const modal = getLiveCockpitModal();
          if (modal) renderCockpitBody(modal, { resetScroll: false });
        }
      }
    } catch (_) {}
  }

  async function saveOrderMode(mode, opts) {
    const silentRender = !!(opts && opts.silentRender);
    const prevMode = cockpitState.orderMode;
    cockpitState.orderMode = normalizeOrderModeValue(mode);
    if (!silentRender && cockpitState.tab === "roaming") {
      const modal = getLiveCockpitModal();
      if (modal) renderCockpitBody(modal, { resetScroll: false });
    }
    try {
      if (window.mgyDesktopConversationOrder && typeof window.mgyDesktopConversationOrder.changeMode === "function") {
        window.mgyDesktopConversationOrder.changeMode(cockpitState.orderMode);
        flashCockpitSyncPill(pick20("已同步", "已同步", "Synced", "同期済み", "Eşitlendi", "Đã đồng bộ", "동기화됨", "Sincronizado", "Синхронизировано", "Sincronizado", "Synchronisiert", "Synchronisé", "Tersinkron", "ซิงค์แล้ว", "Sincronizzato", "Zsynchronizowano", "تمت المزامنة", "Синхронізовано", "סונכרן", "Disegerakkan"), false);
        return;
      }
      const res = await fetch("/gateway/conversation-order", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ orderMode: cockpitState.orderMode })
      });
      if (!res.ok) throw new Error("HTTP " + res.status);
      flashCockpitSyncPill(pick20("已同步", "已同步", "Synced", "同期済み", "Eşitlendi", "Đã đồng bộ", "동기화됨", "Sincronizado", "Синхронизировано", "Sincronizado", "Synchronisiert", "Synchronisé", "Tersinkron", "ซิงค์แล้ว", "Sincronizzato", "Zsynchronizowano", "تمت المزامنة", "Синхронізовано", "סונכרן", "Disegerakkan"), false);
    } catch (_) {
      cockpitState.orderMode = prevMode;
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "roaming") renderCockpitBody(modal, { resetScroll: false });
      flashCockpitSyncPill(pick20("同步失败", "同步失敗", "Sync failed", "同期失敗", "Eşitleme başarısız", "Đồng bộ thất bại", "동기화 실패", "Falha na sincronização", "Ошибка синхронизации", "Error de sincronización", "Synchronisierung fehlgeschlagen", "Échec de la synchronisation", "Sinkronisasi gagal", "ซิงค์ไม่สำเร็จ", "Sincronizzazione non riuscita", "Synchronizacja nie powiodła się", "فشلت المزامنة", "Помилка синхронізації", "הסנכרון נכשל", "Penyegerakan gagal"), true);
    }
  }

  function renderRoamingTabHtml() {
    const p = cockpitState.uiPrefs || {
      showToolDetails: true,
      showRunningTasksExpanded: true,
      showAlwaysContextMeter: true,
      newChatLaunchpadEnabled: false,
      weeklyPaceCursor: true,
      modelPickerQuotaEnabled: true,
      modelPickerQuotaWindow: "5h",
      showInputBarPermissionChip: false,
      confirmBeforeStop: false,
      groupByWorkspace: true,
      selectedQuotaBucket: "gemini_5h",
      cockpitEmailMasked: cockpitState.maskEmail,
      showDesktopSidebarFilter: cockpitState.showDesktopSidebarFilter,
      shareCardSkinId: "auto",
      displayCurrency: "auto",
      appLanguage: "system"
    };
    const pick = pick20;
    const badgeGlobal = `<span class="mgy-sc-scope global">${esc(pick("全端生效", "全端生效", "All Devices", "全端末", "Tüm Cihazlar", "Mọi thiết bị", "모든 기기", "Todos os dispositivos", "Все устройства", "Todos los dispositivos", "Alle Geräte", "Tous les appareils", "Semua Perangkat", "ทุกอุปกรณ์", "Tutti i dispositivi", "Wszystkie urządzenia", "كل الأجهزة", "Усі пристрої", "כל המכשירים", "Semua Peranti"))}</span>`;
    const badgeMobile = `<span class="mgy-sc-scope mobile">${esc(pick("PWA / 手机端", "PWA / 手機端", "PWA / Mobile", "PWA / モバイル", "PWA / Mobil", "PWA / Di động", "PWA / 모바일", "PWA / Celular", "PWA / Мобильные", "PWA / Móvil", "PWA / Mobil", "PWA / Mobile", "PWA / Seluler", "PWA / มือถือ", "PWA / Mobile", "PWA / Mobilne", "PWA / الجوال", "PWA / Мобільний", "PWA / נייד", "PWA / Mudah Alih"))}</span>`;
    const badgeDesktop = `<span class="mgy-sc-scope global">${esc(pick("电脑端网页", "電腦端網頁", "Desktop Web", "PC Web", "Masaüstü Web", "Desktop Web", "데스크톱 웹", "Desktop Web", "Desktop Web", "Desktop Web", "Desktop-Web", "Desktop Web", "Desktop Web", "Desktop Web", "Desktop Web", "Desktop Web", "ويب سطح المكتب", "Вебверсія ПК", "ווב שולחני", "Web Desktop"))}</span>`;
    const badgeLang = `<span class="mgy-sc-scope global">Desktop / PWA / Android</span>`;
    const swRow = (key, title, desc, checked, badgeHtml) => `
      <div class="mgy-sc-row">
        <div class="mgy-sc-row-main">
          <div class="mgy-sc-row-title"><span>${esc(title)}</span>${badgeHtml || ""}</div>
          <div class="mgy-sc-row-desc">${esc(desc)}</div>
        </div>
        <button type="button" role="switch" aria-checked="${checked ? "true" : "false"}" class="mgy-switch" data-roam-sw="${esc(key)}"><span class="mgy-switch-thumb"></span></button>
      </div>
    `;
    const skins = [
      { id: "auto", label: pick("跟随明暗", "跟隨明暗", "Auto", "自動", "Otomatik", "Tự động", "자동", "Automático", "Авто", "Automático", "Automatisch", "Auto", "Otomatis", "อัตโนมัติ", "Auto", "Auto", "تلقائي", "Авто", "אוטומטי", "Auto"), color: "linear-gradient(135deg,#161820 50%,#ffffff 50%)" },
      { id: "default-dark", label: pick("经典深色", "經典深色", "Dark", "ダーク", "Koyu", "Tối", "다크", "Escuro", "Тёмная", "Oscuro", "Dunkel", "Sombre", "Gelap", "โหมดมืด", "Scuro", "Ciemny", "داكن", "Темна", "כהה", "Gelap"), color: "#161820" },
      { id: "default-light", label: pick("经典浅色", "經典淺色", "Light", "ライト", "Açık", "Sáng", "라이트", "Claro", "Светлая", "Claro", "Hell", "Clair", "Terang", "โหมดสว่าง", "Chiaro", "Jasny", "فاتح", "Світла", "בהיר", "Cerah"), color: "#ffffff" },
      { id: "solarized-light", label: "Solarized", color: "#FDF6E3" },
      { id: "nord", label: "Nord", color: "#2E3440" },
      { id: "tokyo-night", label: "Tokyo Night", color: "#1A1B26" },
      { id: "catppuccin-dark", label: "Catppuccin", color: "#1E1E2E" },
      { id: "everforest-dark", label: "Everforest", color: "#272E33" }
    ];
    const prevOpts = [10, 20, 32, 50, 64, 100, 200];
    if (fileLimitPrefs.maxPreviewMB >= 5 && !prevOpts.includes(fileLimitPrefs.maxPreviewMB)) {
      prevOpts.push(fileLimitPrefs.maxPreviewMB);
      prevOpts.sort((a, b) => a - b);
    }
    const dlValues = [20, 32, 50, 64, 200, 500, 1024, 2048, 0];
    if (fileLimitPrefs.maxDownloadMB > 0 && !dlValues.includes(fileLimitPrefs.maxDownloadMB)) {
      dlValues.splice(dlValues.length - 1, 0, fileLimitPrefs.maxDownloadMB);
      const nonZero = dlValues.filter((v) => v > 0).sort((a, b) => a - b);
      dlValues.length = 0;
      dlValues.push(...nonZero, 0);
    }
    const dlOpts = dlValues.map((v) => ({ v, l: formatFileLimitOption(v, true) }));
    const upValues = [64, 200, 500, 1024, 2048];
    if (fileLimitPrefs.maxUploadMB >= 10 && !upValues.includes(fileLimitPrefs.maxUploadMB)) {
      upValues.push(fileLimitPrefs.maxUploadMB);
      upValues.sort((a, b) => a - b);
    }
    const upOpts = upValues.map((v) => ({ v, l: formatFileLimitOption(v, true) }));
    return `
      <div class="mgy-sc-sec-title">
        <span>${esc(pick("全端同步（含当前电脑端）", "全端同步（含目前電腦端）", "All Devices (Including This Desktop Web)", "全端末同期（PC Web 含む）", "Tüm Cihazlar (Bu Masaüstü Web Dahil)", "Mọi thiết bị (gồm Web máy tính này)", "모든 기기 (이 데스크톱 웹 포함)", "Todos os dispositivos (incl. este Desktop Web)", "Все устройства (включая этот ПК)", "Todos los dispositivos (incl. esta web)", "Alle Geräte (inkl. Desktop-Web)", "Tous les appareils (y compris ce Desktop Web)", "Semua Perangkat (Termasuk Desktop Web Ini)", "ทุกอุปกรณ์ (รวมถึง Desktop Web นี้)", "Tutti i dispositivi (incluso questo Desktop Web)", "Wszystkie urządzenia (w tym ten Desktop Web)", "كل الأجهزة (بما في ذلك ويب سطح المكتب الحالي)", "Усі пристрої (включно з цією вебверсією)", "כל המכשירים (כולל הווב השולחני הזה)", "Semua Peranti (Termasuk Web Desktop Ini)"))}</span>
        ${badgeGlobal}
      </div>
      <div class="mgy-sc-card">
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(pick("对话列表排序方式", "對話列表排序方式", "Conversation Sort Mode", "会話リストの並び順", "Sohbet Sıralama Modu", "Chế độ sắp xếp hội thoại", "대화 목록 정렬 방식", "Ordem das conversas", "Сортировка диалогов", "Orden de conversaciones", "Sortierung der Unterhaltungen", "Tri de la liste des conversations", "Mode Urutan Percakapan", "รูปแบบการเรียงแชท", "Ordine delle conversazioni", "Sortowanie listy rozmów", "ترتيب قائمة المحادثات", "Сортування списку розмов", "מיון רשימת השיחות", "Mod Isih Perbualan"))}</div>
            <div class="mgy-sc-row-desc">${esc(pick("与所有客户端双向同步，支持手动拖拽调整顺序", "與所有客戶端雙向同步，支援手動拖曳排序", "Synced across all clients with manual drag ordering", "全端末で並び順を双方向同期", "Tüm istemcilerle iki yönlü eşitlenir; sürükleyerek manuel sıralama desteklenir", "Đồng bộ hai chiều trên mọi ứng dụng, hỗ trợ kéo thả sắp xếp thủ công", "모든 클라이언트와 양방향 동기화 및 드래그 순서 변경 지원", "Sincronizado em todos os clientes com ordenação manual por arraste", "Двусторонняя синхронизация со всеми клиентами и ручная сортировка перетаскиванием", "Sincronizado en todos los clientes con reordenamiento manual", "Auf allen Clients synchronisiert, mit manuellem Sortieren per Drag-and-Drop", "Synchronisé sur tous les clients avec réorganisation par glisser-déposer", "Disinkronkan ke semua klien dengan urutan seret manual", "ซิงค์สองทางกับทุกไคลเอนต์ รองรับการลากจัดลำดับเอง", "Sincronizzato tra tutti i client con riordino manuale tramite trascinamento", "Synchronizowane ze wszystkimi klientami z ręcznym sortowaniem metodą przeciągnij i upuść", "متزامن عبر جميع الأجهزة مع دعم إعادة الترتيب بالسحب يدوياً", "Синхронізується між усіма клієнтами з підтримкою перетягування вручну", "מסונכרן בכל הלקוחות עם סידור ידני בגרירה", "Disegerakkan merentas semua klien dengan susunan seret manual"))}</div>
          </div>
          <div class="mgy-sc-seg">
            <button type="button" class="mgy-sc-seg-btn${cockpitState.orderMode === "activity" || !cockpitState.orderMode ? " active" : ""}" data-roam-order="activity">${esc(pick("最近更新", "最近更新", "Last Updated", "最終更新", "Son Güncelleme", "Cập nhật gần đây", "최근 업데이트", "Última atualização", "Последнее обновление", "Última actualización", "Zuletzt aktualisiert", "Dernière mise à jour", "Terakhir diperbarui", "อัปเดตล่าสุด", "Ultimo aggiornamento", "Ostatnia aktualizacja", "آخر تحديث", "Останнє оновлення", "עדכון אחרון", "Kemas Kini Terakhir"))}</button>
            <button type="button" class="mgy-sc-seg-btn${cockpitState.orderMode === "last_prompt" ? " active" : ""}" data-roam-order="last_prompt">${esc(pick("最近提问", "最近提問", "Last Prompt", "最後のプロンプト", "Son İstem", "Prompt gần nhất", "마지막 프롬프트", "Último prompt", "Последний запрос", "Último prompt", "Letzter Prompt", "Dernier prompt", "Prompt terakhir", "พรอมต์ล่าสุด", "Ultimo prompt", "Ostatni prompt", "آخر موجّه", "Останній запит", "הנחיה אחרונה", "Prompt Terakhir"))}</button>
            <button type="button" class="mgy-sc-seg-btn${cockpitState.orderMode === "creation" ? " active" : ""}" data-roam-order="creation">${esc(pick("手动排序", "手動排序", "Manual Order", "手動順", "Manuel Sıra", "Thứ tự thủ công", "수동 순서", "Ordem manual", "Ручной порядок", "Orden manual", "Manuelle Reihenfolge", "Ordre manuel", "Urutan manual", "ลำดับด้วยตนเอง", "Ordine manuale", "Ręczna kolejność", "ترتيب يدوي", "Ручний порядок", "סדר ידני", "Susunan Manual"))}</button>
          </div>
        </div>
        ${swRow("cockpitEmailMasked", pick("隐藏账号邮箱", "隱藏帳號信箱", "Mask Account Emails", "メールアドレスをマスク", "Hesap E-postalarını Gizle", "Ẩn email tài khoản", "계정 이메일 가리기", "Ocultar e-mails das contas", "Скрывать email аккаунтов", "Ocultar correos de cuentas", "Konto-E-Mails maskieren", "Masquer les e-mails des comptes", "Samarkan Email Akun", "ซ่อนอีเมลบัญชี", "Maschera e-mail degli account", "Maskuj adresy e-mail kont", "إخفاء عناوين بريد الحسابات", "Приховувати email акаунтів", "הסתר כתובות אימייל של חשבונות", "Samarkan E-mel Akaun"), pick("在额度看板、截图与录屏时自动隐藏邮箱中间字符", "在額度看板、截圖與錄屏時自動隱藏信箱中間字元", "Redact account emails across web & mobile quota views", "全端末のクォータ画面でメールを伏せ字表示", "Web ve mobil kota görünümlerinde hesap e-posta adreslerini maskeler", "Ẩn địa chỉ email tài khoản trên bảng hạn mức web và di động", "웹·모바일 할당량 화면에서 계정 이메일을 자동으로 가립니다", "Oculta e-mails das contas nas telas de cota na web e no celular", "Скрывает адреса email в панелях квот на веб- и мобильных клиентах", "Oculta los correos en las vistas de cuota web y móvil", "Blendet Konto-E-Mails in Web- und Mobil-Kontingentansichten teilweise aus", "Masque les adresses e-mail dans les vues de quota web et mobile", "Menyamarkan alamat email akun di tampilan kuota web & seluler", "ซ่อนอีเมลบัญชีอัตโนมัติบนหน้าแสดงโควตาทั้งเว็บและมือถือ", "Oscura gli indirizzi e-mail nelle viste quota su web e mobile", "Ukrywa adresy e-mail kont w widokach limitów w przeglądarce i na urządzeniach mobilnych", "إخفاء وسط عناوين البريد الإلكتروني في عروض الحصص واللقطات", "Маскує адреси email на екранах квот у вебверсії та на мобільному", "מסתיר כתובות אימייל בתצוגות המכסות בווב ובנייד", "Menyamarkan alamat e-mel akaun pada paparan kuota web & mudah alih"), p.cockpitEmailMasked)}
        ${swRow("showDesktopSidebarFilter", pick("侧边栏状态筛选栏", "側邊欄狀態篩選欄", "Desktop Sidebar Status Filter Bar", "サイドバーの状態フィルターバー", "Kenar Çubuğu Durum Filtre Çubuğu", "Thanh lọc trạng thái ở thanh bên", "사이드바 상태 필터 바", "Barra de filtro de status na barra lateral", "Панель фильтра статусов в боковой панели", "Barra de filtro de estado en la barra lateral", "Status-Filterleiste in der Seitenleiste", "Barre de filtre d'état dans la barre latérale", "Bilah Filter Status di Bilah Samping", "แถบกรองสถานะในแถบด้านข้าง", "Barra filtro stato nella barra laterale", "Pasek filtra statusu w panelu bocznym", "شريط تصفية حالة الشريط الجانبي", "Панель фільтра статусів у бічній панелі", "סרגל סינון סטטוס בסרגל הצד", "Bar Penapis Status Bar Sisi Desktop"), pick("在电脑端侧边栏顶部显示 5 标签会话状态筛选栏；关闭后保持原生纯净列表", "在電腦端側邊欄頂部顯示 5 標籤會話狀態篩選欄；關閉後保持原生純淨列表", "Show the 5-tab conversation status filter bar above the Desktop Web sidebar; turn off to keep the native list uncluttered", "PC Web サイドバー上部に5タブの状態フィルターを表示します（オフで標準リストのみ表示）", "Masaüstü Web kenar çubuğunun üstünde 5 sekmeli durum filtresini gösterir; yerel listeyi sade tutmak için kapatın", "Hiển thị thanh lọc trạng thái 5 tab phía trên thanh bên Desktop Web; tắt để giữ danh sách gốc gọn gàng", "데스크톱 웹 사이드바 상단에 5탭 상태 필터 바를 표시합니다. 끄면 기본 대화 목록만 깔끔하게 유지됩니다", "Exibe a barra de filtro de status com 5 abas acima da barra lateral no Desktop Web; desative para manter a lista nativa limpa", "Показывать фильтр статусов из 5 вкладок над боковой панелью Desktop Web; выключите для чистого стандартного списка", "Muestra la barra de filtro de estado de 5 pestañas sobre la barra lateral en Desktop Web; desactívela para mantener la lista nativa limpia", "Zeigt die 5-Tab-Statusfilterleiste über der Desktop-Web-Seitenleiste; deaktivieren für eine aufgeräumte native Liste", "Affiche la barre de filtre d'état à 5 onglets au-dessus de la barre latérale Desktop Web ; désactivez pour garder la liste native épurée", "Tampilkan bilah filter status 5 tab di atas bilah samping Desktop Web; matikan agar daftar asli tetap ringkas", "แสดงแถบกรองสถานะ 5 แท็บเหนือแถบด้านข้างบน Desktop Web ปิดเพื่อคงรายการสนทนาดั้งเดิมแบบคลีน", "Mostra la barra di filtro stato a 5 schede sopra la barra laterale Desktop Web; disattiva per mantenere l'elenco nativo pulito", "Pokazuje 5-kartowy pasek filtra statusu nad panelem bocznym Desktop Web; wyłącz, aby zachować czystą natywną listę", "عرض شريط تصفية حالة المحادثات ذي 5 تبويبات أعلى الشريط الجانبي؛ أوقفه لإبقاء القائمة الأصلية بسيطة", "Показує 5-вкладковий фільтр статусів над бічною панеллю вебверсії ПК; вимкніть для чистого стандартного списку", "מציג סרגל סינון סטטוס בן 5 לשוניות מעל סרגל הצד בווב השולחני; כבה לשמירה על הרשימה המקורית נקייה", "Paparkan bar penapis status perbualan 5 tab di atas bar sisi Web Desktop; matikan untuk mengekalkan senarai asal yang kemas"), cockpitState.showDesktopSidebarFilter, badgeDesktop)}
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(T.filePreviewTitle)}</div>
            <div class="mgy-sc-row-desc">${esc(T.filePreviewDesc)}</div>
          </div>
          <select class="mgy-sc-select" data-roam-fl="maxPreviewMB">
            ${prevOpts.map((v) => `<option value="${v}"${fileLimitPrefs.maxPreviewMB === v ? " selected" : ""}>${esc(formatFileLimitOption(v, false))}</option>`).join("")}
          </select>
        </div>
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(T.fileDownloadTitle)}</div>
            <div class="mgy-sc-row-desc">${esc(T.fileDownloadDesc)}</div>
          </div>
          <select class="mgy-sc-select" data-roam-fl="maxDownloadMB">
            ${dlOpts.map((o) => `<option value="${o.v}"${fileLimitPrefs.maxDownloadMB === o.v ? " selected" : ""}>${esc(o.l)}</option>`).join("")}
          </select>
        </div>
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(T.fileUploadTitle)}</div>
            <div class="mgy-sc-row-desc">${esc(T.fileUploadDesc)}</div>
          </div>
          <select class="mgy-sc-select" data-roam-fl="maxUploadMB">
            ${upOpts.map((o) => `<option value="${o.v}"${fileLimitPrefs.maxUploadMB === o.v ? " selected" : ""}>${esc(o.l)}</option>`).join("")}
          </select>
        </div>
      </div>

      <div class="mgy-sc-sec-title">
        <span>${esc(pick("手机端与 PWA 显示偏好", "手機端與 PWA 顯示偏好", "Mobile App & PWA Display Preferences", "モバイル・PWA 表示設定", "Mobil Uygulama ve PWA Görünüm Tercihleri", "Tùy chọn hiển thị Di động & PWA", "모바일 앱 및 PWA 표시 설정", "Preferências de exibição Mobile e PWA", "Настройки отображения Mobile и PWA", "Preferencias de visualización Móvil y PWA", "Anzeigeeinstellungen für Mobil-App & PWA", "Préférences d'affichage mobile et PWA", "Preferensi Tampilan Aplikasi Seluler & PWA", "การตั้งค่าการแสดงผลบนมือถือและ PWA", "Preferenze di visualizzazione Mobile e PWA", "Preferencje wyświetlania aplikacji mobilnej i PWA", "تفضيلات عرض تطبيق الجوال و PWA", "Налаштування відображення мобільного застосунку й PWA", "העדפות תצוגה בנייד וב-PWA", "Keutamaan Paparan Apl Mudah Alih & PWA"))}</span>
        ${badgeMobile}
      </div>
      <div class="mgy-sc-sec-hint">${esc(pick("以下选项保存在网关，会实时同步到您的手机 App 和 /pwa 页面；当前电脑端界面由官方工作台控制，不受影响。", "以下選項儲存在閘道，會即時同步到手機 App 與 /pwa 頁面；目前電腦端介面不受影響。", "Saved on the gateway and synced to iOS, Android & /pwa. The official Desktop Web layout is unaffected.", "ゲートウェイに保存され、iOS・Android・/pwa へ同期されます（PC Web のレイアウトには影響しません）。", "Ağ geçidinde saklanır ve iOS, Android ile /pwa ile eşitlenir. Resmi Masaüstü Web düzenini etkilemez.", "Lưu trên cổng kết nối và đồng bộ tức thì tới iOS, Android và /pwa. Giao diện Desktop Web chính thức không bị ảnh hưởng.", "게이트웨이에 저장되어 iOS, Android 및 /pwa와 실시간 동기화됩니다. 공식 데스크톱 웹 레이아웃에는 영향을 주지 않습니다.", "Salvo no gateway e sincronizado com iOS, Android e /pwa. O layout oficial do Desktop Web não é afetado.", "Сохраняется в шлюзе и синхронизируется с iOS, Android и /pwa. На интерфейс Desktop Web не влияет.", "Se guarda en el gateway y se sincroniza con iOS, Android y /pwa. No afecta al diseño de Desktop Web.", "Im Gateway gespeichert und mit iOS, Android & /pwa synchronisiert. Das offizielle Desktop-Web-Layout bleibt unverändert.", "Enregistré sur la passerelle et synchronisé avec iOS, Android et /pwa. L'interface officielle Desktop Web n'est pas affectée.", "Disimpan di Gateway dan disinkronkan ke iOS, Android & /pwa. Tata letak resmi Desktop Web tidak terpengaruh.", "บันทึกไว้ที่ Gateway และซิงค์ไปยัง iOS, Android และ /pwa แบบเรียลไทม์ โดยไม่กระทบหน้า Desktop Web ทางการ", "Salvato sul gateway e sincronizzato su iOS, Android e /pwa. Il layout ufficiale di Desktop Web resta invariato.", "Zapisywane w gatewayu i synchronizowane z iOS, Androidem oraz /pwa. Oficjalny układ Desktop Web pozostaje bez zmian.", "تُحفظ هذه الخيارات على البوابة وتتم مزامنتها مع iOS و Android و \u2066/pwa\u2069 دون التأثير على واجهة سطح المكتب الرسمية.", "Зберігається у шлюзі та синхронізується з iOS, Android і /pwa. Офіційний інтерфейс Desktop Web не змінюється.", "נשמר בשער ומסונכרן אל iOS, Android ו-\u2066/pwa\u2069. הפריסה הרשמית של הווב השולחני אינה מושפעת.", "Disimpan pada gerbang dan disegerakkan ke iOS, Android & /pwa. Susun atur rasmi Web Desktop tidak terjejas."))}</div>
      <div class="mgy-sc-card">
        ${swRow("showToolDetails", pick("默认展开命令与文件操作详情", "預設展開命令與檔案操作詳情", "Expand Tool & Command Details", "コマンド・ファイル操作詳細を展開", "Araç ve Komut Ayrıntılarını Genişlet", "Mở rộng chi tiết công cụ & lệnh", "도구 및 명령 세부 정보 펼치기", "Expandir detalhes de ferramentas e comandos", "Раскрывать детали инструментов и команд", "Expandir detalles de herramientas y comandos", "Tool- & Befehlsdetails standardmäßig ausklappen", "Déplier les détails des outils et commandes", "Bentangkan Detail Alat & Perintah", "ขยายรายละเอียดเครื่องมือและคำสั่ง", "Espandi dettagli strumenti e comandi", "Rozwijaj szczegóły narzędzi i poleceń", "توسيع تفاصيل الأدوات والأوامر افتراضياً", "Розгортати деталі інструментів і команд", "הרחב פרטי כלים ופקודות", "Kembangkan Butiran Alat & Arahan"), pick("关闭后检索、读写与命令步骤收起为单行摘要", "關閉後檢索與命令步驟收起為單行摘要", "Collapse search & command steps to a single summary line when off", "オフ時は単一行サマリーに折り畳み", "Kapalıyken arama ve komut adımlarını tek satır özete daraltır", "Khi tắt, các bước tìm kiếm và lệnh thu gọn thành một dòng tóm tắt", "끄면 검색 및 명령 단계를 한 줄 요약으로 접습니다", "Quando desativado, recolhe etapas de busca e comandos em uma linha", "Когда выключено, шаги поиска и команд сворачиваются в одну строку", "Si se desactiva, contrae los pasos de búsqueda y comandos a una sola línea", "Wenn deaktiviert, werden Such- und Befehlsschritte einzeilig zusammengefasst", "Une fois désactivé, réduit les étapes de recherche et de commande sur une seule ligne", "Jika nonaktif, langkah pencarian & perintah diringkas menjadi satu baris", "เมื่อปิด จะยุบขั้นตอนค้นหาและคำสั่งเหลือเพียงสรุปบรรทัดเดียว", "Se disattivato, comprime i passaggi di ricerca e comando su una sola riga", "Po wyłączeniu zwija kroki wyszukiwania i poleceń do pojedynczego wiersza podsumowania", "طي خطوات البحث والقراءة والأوامر إلى سطر ملخص واحد عند الإيقاف", "Коли вимкнено, кроки пошуку й команд згортаються в один рядок підсумку", "כשכבוי, שלבי חיפוש ופקודות מתכווצים לשורת סיכום אחת", "Apabila dimatikan, langkah carian & arahan dikuncupkan menjadi satu baris ringkasan"), p.showToolDetails)}
        ${swRow("showAlwaysContextMeter", pick("顶部始终显示上下文占用", "頂部始終顯示上下文佔用", "Always Show Context Usage", "コンテキスト残量を常時表示", "Bağlam Kullanımını Her Zaman Göster", "Luôn hiển thị mức dùng ngữ cảnh", "상단에 컨텍스트 사용량 항상 표시", "Sempre mostrar uso de contexto", "Всегда показывать заполнение контекста", "Mostrar siempre el uso de contexto", "Kontextauslastung immer anzeigen", "Toujours afficher l'usage du contexte", "Selalu Tampilkan Penggunaan Konteks", "แสดงการใช้บริบทด้านบนเสมอ", "Mostra sempre l'uso del contesto", "Zawsze pokazuj zużycie kontekstu", "عرض استهلاك السياق دائماً بالأعلى", "Завжди показувати заповнення контексту", "הצג תמיד צריכת הקשר", "Sentiasa Paparkan Penggunaan Konteks"), pick("关闭后仅在占用 ≥ 70% 或缓存预警时显示", "關閉後僅在佔用 ≥ 70% 或快取預警時顯示", "Only show at ≥ 70% or cache warning when off", "オフ時は70%以上または警告時のみ表示", "Kapalıyken yalnızca ≥ %70 kullanımda veya önbellek uyarısında gösterilir", "Khi tắt, chỉ hiển thị khi ≥ 70% hoặc có cảnh báo cache", "끄면 사용량 70% 이상이거나 캐시 경고 시에만 표시해요", "Quando desativado, exibe apenas em ≥ 70% ou alerta de cache", "Когда выключено, показывается только при ≥ 70% или предупреждении кэша", "Si se desactiva, solo aparece al ≥ 70% o con alerta de caché", "Wenn deaktiviert, erst ab ≥ 70 % oder bei Cache-Warnung sichtbar", "Si désactivé, s'affiche uniquement à ≥ 70 % ou en cas d'alerte cache", "Jika nonaktif, hanya tampil saat ≥ 70% atau ada peringatan cache", "เมื่อปิด จะแสดงเฉพาะเมื่อใช้ ≥ 70% หรือมีคำเตือนแคช", "Se disattivato, appare solo a ≥ 70% o in caso di avviso cache", "Po wyłączeniu pojawia się tylko przy ≥ 70% lub ostrzeżeniu pamięci podręcznej", "العرض فقط عند \u2066≥ 70%\u2069 أو عند تحذير الذاكرة المؤقتة عند الإيقاف", "Коли вимкнено, показується лише при ≥ 70% або попередженні кешу", "כשכבוי, מוצג רק ב-\u2066≥ 70%\u2069 או בהתראת מטמון", "Apabila dimatikan, hanya dipaparkan pada ≥ 70% atau amaran cache"), p.showAlwaysContextMeter)}
        ${swRow("newChatLaunchpadEnabled", pick("新建对话显示快捷入口", "新建對話顯示快捷入口", "Show New-Chat Quick Launch", "新規チャットランチャーを表示", "Yeni Sohbet Başlatıcısını Göster", "Hiển thị lối tắt khi tạo hội thoại mới", "새 대화 빠른 실행 표시", "Mostrar atalhos em nova conversa", "Быстрый старт в новом чате", "Mostrar accesos rápidos en nuevo chat", "Schnellstart bei neuem Chat anzeigen", "Afficher les raccourcis dans un nouveau chat", "Tampilkan Pintasan Chat Baru", "แสดงทางลัดในแชทใหม่", "Mostra scorciatoie in nuova chat", "Pokaż szybki start w nowym czacie", "عرض الاختصارات في المحادثة الجديدة", "Показувати швидкий старт у новому чаті", "הצג הפעלה מהירה בשיחה חדשה", "Paparkan Lancaran Pantas Sembang Baharu"), pick("展示快捷指令与常用模板；关闭后直达空白输入框", "展示快捷指令與常用範本；關閉後直達空白輸入框", "Show quick prompts & templates on new chat", "クイックプロンプトとテンプレートを表示", "Yeni sohbette hızlı istemleri ve şablonları gösterir", "Hiển thị lời nhắc nhanh và mẫu khi mở hội thoại mới", "새 대화에서 빠른 프롬프트와 템플릿을 표시해요", "Exibe prompts rápidos e modelos ao abrir uma nova conversa", "Показывает быстрые промпты и шаблоны в новом чате", "Muestra prompts rápidos y plantillas al abrir un nuevo chat", "Zeigt Schnell-Prompts und Vorlagen in neuen Chats", "Affiche des prompts rapides et modèles à l'ouverture d'un nouveau chat", "Tampilkan prompt cepat & templat saat membuka chat baru", "แสดงคำสั่งด่วนและเทมเพลตเมื่อเริ่มแชทใหม่ หากปิดจะเข้าช่องพิมพ์ทันที", "Mostra prompt rapidi e modelli all'apertura di una nuova chat", "Wyświetla szybkie prompty i szablony po otwarciu nowego czatu", "عرض الأوامر السريعة والقوالب في المحادثات الجديدة", "Показує швидкі промпти й шаблони в новому чаті", "מציג פרומפטים מהירים ותבניות בשיחה חדשה", "Paparkan prom pantas & templat dalam sembang baharu"), p.newChatLaunchpadEnabled)}
        ${swRow("groupByWorkspace", pick("对话按工作区分组", "對話按工作區分組", "Group Conversations by Workspace", "ワークスペース別にグループ化", "Sohbetleri Çalışma Alanına Göre Grupla", "Nhóm hội thoại theo Workspace", "워크스페이스별 대화 그룹화", "Agrupar conversas por workspace", "Группировать чаты по рабочим областям", "Agrupar chats por espacio de trabajo", "Chats nach Workspace gruppieren", "Grouper les conversations par workspace", "Kelompokkan Percakapan per Workspace", "จัดกลุ่มแชทตาม Workspace", "Raggruppa conversazioni per Workspace", "Grupuj rozmowy według Workspace", "تجميع المحادثات حسب مساحة العمل", "Групувати розмови за робочим простором", "קבץ שיחות לפי סביבת עבודה", "Kumpulkan Perbualan mengikut Ruang Kerja"), pick("在 PWA 与手机端以可折叠工作区文件夹组织对话", "在 PWA 與手機端以可摺疊工作區資料夾組織對話", "Organize conversations into collapsible workspace folders", "折りたたみ可能なワークスペース別に整理", "Sohbetleri daraltılabilir çalışma alanı klasörlerinde düzenler", "Sắp xếp hội thoại theo các thư mục Workspace có thể thu gọn", "접을 수 있는 워크스페이스 폴더별로 대화를 정리해요", "Organiza conversas em pastas recolhíveis por workspace", "Организует чаты в сворачиваемые папки рабочих областей", "Organiza los chats en carpetas plegables por espacio de trabajo", "Ordnet Chats in einklappbare Workspace-Ordner", "Organise les conversations dans des dossiers de workspace repliables", "Atur percakapan ke dalam folder workspace yang dapat diciutkan", "จัดระเบียบแชทเป็นโฟลเดอร์ Workspace ที่พับเก็บได้บน PWA และมือถือ", "Organizza le conversazioni in cartelle Workspace comprimibili", "Porządkuje rozmowy w zwijanych folderach Workspace", "تنظيم المحادثات داخل مجلدات مساحات عمل قابلة للطي", "Упорядковує розмови у згортані теки робочих просторів", "מארגן שיחות בתיקיות סביבת עבודה הניתנות לכיווץ", "Susun perbualan ke dalam folder ruang kerja yang boleh dikuncupkan"), p.groupByWorkspace)}
        ${swRow("showInputBarPermissionChip", pick("输入框旁显示权限快捷按钮", "輸入框旁顯示權限快捷按鈕", "Show Quick Permission Button", "入力欄に権限切替ボタンを表示", "Hızlı İzin Düğmesini Göster", "Hiển thị nút quyền nhanh cạnh ô nhập", "입력창 옆 빠른 권한 버튼 표시", "Mostrar botão rápido de permissão", "Кнопка прав рядом с полем ввода", "Mostrar botón rápido de permisos", "Schnell-Berechtigungstaste am Eingabefeld", "Afficher le bouton rapide d'autorisation", "Tampilkan Tombol Izin Cepat", "แสดงปุ่มสิทธิ์ด่วนข้างช่องพิมพ์", "Mostra pulsante rapido permessi", "Pokaż szybki przycisk uprawnień", "عرض زر الصلاحيات السريع بجانب الإدخال", "Показувати швидку кнопку дозволів", "הצג כפתור הרשאות מהיר", "Paparkan Butang Kebenaran Pantas"), pick("在手机端与 PWA 输入框旁一键切换当前对话的审批权限", "在手機端與 PWA 輸入框旁一鍵切換目前對話的審批權限", "Quick-toggle per-conversation approval mode beside the composer", "モバイル/PWA の入力欄横で承認モードを素早く切替", "Yazma alanının yanında sohbet onay modunu hızla değiştirin", "Chuyển nhanh chế độ phê duyệt của từng hội thoại ngay cạnh ô nhập", "모바일/PWA 입력창 옆에서 대화별 승인 모드를 빠르게 전환해요", "Alterna rapidamente o modo de aprovação da conversa ao lado do editor", "Быстрое переключение режима подтверждений рядом с полем ввода", "Cambia rápido el modo de aprobación junto al campo de texto", "Wechselt den Freigabemodus pro Chat direkt neben dem Eingabefeld", "Change rapidement le mode d'approbation du chat près du champ de saisie", "Ubah cepat mode persetujuan per percakapan di samping kotak input", "สลับโหมดการอนุมัติของแชทปัจจุบันอย่างรวดเร็วข้างช่องพิมพ์บนมือถือและ PWA", "Cambia rapidamente la modalità di approvazione della chat accanto al campo di input", "Szybko przełączaj tryb zatwierdzania dla bieżącej rozmowy obok pola wprowadzania", "تبديل وضع الموافقة لكل محادثة بسرعة بجانب مربع الإدخال", "Швидке перемикання режиму підтверджень для розмови біля поля вводу", "החלפה מהירה של מצב האישורים לשיחה לצד שדה הקלט", "Togol pantas mod kelulusan bagi setiap perbualan di sebelah kotak input"), p.showInputBarPermissionChip)}
        ${swRow("confirmBeforeStop", pick("点击停止时二次确认", "點擊停止時二次確認", "Confirm Before Stopping", "停止時に確認ダイアログを表示", "Durdurmadan Önce Onayla", "Xác nhận trước khi dừng", "중지 전 확인", "Confirmar antes de parar", "Подтверждать остановку", "Confirmar antes de detener", "Vor dem Stoppen bestätigen", "Confirmer avant d'arrêter", "Konfirmasi Sebelum Berhenti", "ยืนยันก่อนหยุดทำงาน", "Conferma prima di interrompere", "Potwierdź przed zatrzymaniem", "تأكيد قبل الإيقاف", "Підтверджувати перед зупинкою", "אישור לפני עצירה", "Sahkan Sebelum Berhenti"), pick("默认关闭；开启后点击任意停止按钮均会先弹窗确认，防止误触中断", "預設關閉；開啟後點擊任意停止按鈕均會先彈窗確認，防止誤觸中斷", "Off by default; ask for confirmation on every stop button to prevent accidental interrupts", "既定はオフ。オンにするとすべての停止ボタンで確認ダイアログを表示します", "Varsayılan kapalı; kazara kesintileri önlemek için her durdurma düğmesinde onay ister", "Mặc định tắt; khi bật sẽ hỏi xác nhận ở mọi nút dừng để tránh bấm nhầm", "기본값 꺼짐; 켜면 실수로 중단하지 않도록 모든 중지 버튼에서 확인 창을 표시해요", "Desativado por padrão; pede confirmação em todo botão parar para evitar interrupções acidentais", "По умолчанию выкл.; при включении запрашивает подтверждение перед остановкой", "Desactivado por defecto; pide confirmación al tocar detener para evitar interrupciones", "Standardmäßig aus; fragt bei jeder Stopp-Taste nach, um versehentliche Abbrüche zu vermeiden", "Désactivé par défaut ; demande confirmation avant d'arrêter pour éviter toute interruption accidentelle", "Nonaktif secara default; minta konfirmasi di setiap tombol berhenti untuk mencegah jeda tak sengaja", "ปิดเป็นค่าเริ่มต้น เมื่อเปิดจะถามยืนยันทุกครั้งที่กดหยุดเพื่อป้องกันการกดพลาด", "Disattivato per impostazione predefinita; chiede conferma su ogni pulsante di arresto per evitare interruzioni accidentali", "Domyślnie wyłączone; prosi o potwierdzenie przy każdym przycisku zatrzymania, aby uniknąć przypadkowych przerwań", "معطّل افتراضياً؛ يطلب التأكيد عند كل زر إيقاف لمنع المقاطعة غير المقصودة", "Типово вимкнено; запитує підтвердження на кожній кнопці зупинки, щоб уникнути випадкових переривань", "כבוי כברירת מחדל; מבקש אישור בכל לחיצה על עצירה למניעת הפסקות בשוגג", "Dimatikan secara lalai; minta pengesahan pada setiap butang berhenti untuk mengelakkan gangguan tidak sengaja"), p.confirmBeforeStop)}
        ${swRow("weeklyPaceCursor", pick("周额度显示消耗进度线", "週額度顯示消耗進度線", "Show Weekly Quota Pace Line", "週次クォータに基準ペース線を表示", "Haftalık Kota Tempo Çizgisini Göster", "Hiển thị vạch nhịp độ hạn mức tuần", "주간 할당량 소진 속도선 표시", "Mostrar linha de ritmo na cota semanal", "Линия темпа недельной квоты", "Mostrar indicador de ritmo semanal", "Tempo-Markierung im Wochenkontingent", "Afficher le repère de rythme hebdomadaire", "Tampilkan Garis Laju Kuota Mingguan", "แสดงเส้นเทียบอัตราใช้โควตารายสัปดาห์", "Mostra linea ritmo quota settimanale", "Pokaż linię tempa limitu tygodniowego", "عرض خط وتيرة الحصة الأسبوعية", "Показувати лінію темпу тижневої квоти", "הצג קו קצב מכסה שבועית", "Paparkan Garis Kadar Kuota Mingguan"), pick("在额度条上标出按时间均速消耗的参考位置", "在額度條上標出按時間均速消耗的參考位置", "Show time-paced reference notch on weekly quota bars", "週次バーに時間経過の基準線を表示", "Haftalık kota çubuklarında zamana göre eşit tüketim çizgisini gösterir", "Hiển thị mốc tham chiếu tiêu thụ đều theo thời gian trên thanh hạn mức tuần", "주간 할당량 막대에 시간 경과 기준선을 표시해요", "Exibe um marcador de ritmo proporcional ao tempo nas barras semanais", "Показывает на полосе квоты отметку равномерного расхода по времени", "Muestra una marca de referencia proporcional al tiempo en las barras semanales", "Zeigt eine zeitproportionale Referenzmarkierung auf Wochenkontingent-Balken", "Affiche un repère proportionnel au temps sur les barres de quota hebdomadaire", "Tampilkan penanda laju berbasis waktu pada bilah kuota mingguan", "แสดงขีดอ้างอิงอัตราการใช้ตามเวลาบนแถบโควตารายสัปดาห์", "Mostra un riferimento proporzionale al tempo sulle barre della quota settimanale", "Pokazuje znacznik równomiernego zużycia w czasie na paskach limitu tygodniowego", "إظهار علامة مرجعية للاستهلاك المتوازن زمنياً على أشرطة الحصة الأسبوعية", "Показує на шкалі тижневої квоти позначку рівномірної витрати за часом", "מציג סימן ייחוס לקצב צריכה אחיד בזמן על סרגלי המכסה השבועית", "Paparkan penanda rujukan kadar masa pada bar kuota mingguan"), p.weeklyPaceCursor)}
        ${swRow("modelPickerQuotaEnabled", pick("模型列表显示剩余额度", "模型列表顯示剩餘額度", "Show Quota in Model Picker", "モデル選択に残量を表示", "Model Seçicide Kotayı Göster", "Hiển thị hạn mức trong bộ chọn mô hình", "모델 선택기에 잔여 할당량 표시", "Mostrar cota no seletor de modelos", "Показывать квоту в списке моделей", "Mostrar cuota en el selector de modelos", "Kontingent in der Modellauswahl anzeigen", "Afficher le quota dans le sélecteur de modèle", "Tampilkan Kuota di Pemilih Model", "แสดงโควตาคงเหลือในตัวเลือกโมเดล", "Mostra quota nel selettore modelli", "Pokaż limit w selektorze modeli", "عرض الحصة في قائمة النماذج", "Показувати квоту у списку моделей", "הצג מכסה בבוחר המודלים", "Paparkan Kuota dalam Pemilih Model"), pick("在模型选择器右侧显示剩余百分比（低于 20% 标红）", "在模型選擇器右側顯示剩餘百分比（低於 20% 標紅）", "Display remaining quota beside each model", "各モデルの横にクォータ残量を表示", "Her modelin yanında kalan kota yüzdesini gösterir (%20 altı kırmızı)", "Hiển thị phần trăm hạn mức còn lại cạnh mỗi mô hình (dưới 20% tô đỏ)", "각 모델 옆에 남은 할당량 비율을 표시해요(20% 미만 빨간색)", "Exibe a porcentagem restante ao lado de cada modelo (<20% em vermelho)", "Отображает остаток квоты рядом с каждой моделью (<20% красным)", "Muestra el porcentaje restante junto a cada modelo (<20% en rojo)", "Zeigt das Restkontingent neben jedem Modell an (<20 % rot markiert)", "Affiche le pourcentage restant à côté de chaque modèle (<20 % en rouge)", "Menampilkan sisa kuota di samping setiap model (<20% berwarna merah)", "แสดงเปอร์เซ็นต์โควตาคงเหลือข้างแต่ละโมเดล (ต่ำกว่า 20% แสดงสีแดง)", "Mostra la percentuale di quota rimanente accanto a ogni modello (<20% in rosso)", "Wyświetla pozostały procent limitu obok każdego modelu (<20% na czerwono)", "عرض نسبة الحصة المتبقية بجانب كل نموذج (بالأحمر تحت 20%)", "Показує залишок квоти поруч із кожною моделлю (<20% червоним)", "מציג את אחוז המכסה הנותר לצד כל מודל (באדום מתחת ל-20%)", "Paparkan baki peratusan kuota di sebelah setiap model (<20% berwarna merah)"), p.modelPickerQuotaEnabled)}
        <div class="mgy-sc-row" data-roam-win-row="1" style="${p.modelPickerQuotaEnabled ? "" : "opacity:0.46;pointer-events:none;"}">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(pick("模型列表额度显示周期", "模型列表額度顯示週期", "Model Picker Quota Window", "モデル残量の表示期間", "Model Seçici Kota Penceresi", "Chu kỳ hạn mức ở bộ chọn mô hình", "모델 선택기 할당량 기간", "Janela de cota no seletor de modelos", "Период квоты в списке моделей", "Ventana de cuota en selector de modelos", "Kontingentfenster der Modellauswahl", "Période de quota du sélecteur", "Periode Kuota Pemilih Model", "รอบโควตาในตัวเลือกโมเดล", "Finestra quota del selettore modelli", "Okno limitu selektora modeli", "فترة حصة قائمة النماذج", "Період квоти у списку моделей", "חלון מכסה בבוחר המודלים", "Tempoh Kuota Pemilih Model"))}</div>
          </div>
          <div class="mgy-sc-seg">
            <button type="button" class="mgy-sc-seg-btn${p.modelPickerQuotaWindow !== "weekly" ? " active" : ""}" data-roam-win="5h">${esc(T.w5h)}</button>
            <button type="button" class="mgy-sc-seg-btn${p.modelPickerQuotaWindow === "weekly" ? " active" : ""}" data-roam-win="weekly">${esc(T.wWeek)}</button>
          </div>
        </div>
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(pick("首页默认展示的额度池", "首頁預設展示的額度池", "Default Home Quota Pool", "ホーム既定クォータ表示", "Varsayılan Ana Sayfa Kota Havuzu", "Nhóm hạn mức mặc định ở trang chủ", "홈 기본 표시 할당량 풀", "Pool de cota padrão na tela inicial", "Пул квоты на главном экране", "Grupo de cuota predeterminado en Inicio", "Standard-Kontingentpool auf der Startseite", "Pool de quota par défaut sur l'accueil", "Pool Kuota Default di Beranda", "กลุ่มโควตาเริ่มต้นบนหน้าหลัก", "Pool quota predefinito in Home", "Domyślna pula limitów na ekranie głównym", "مجموعة الحصص الافتراضية بالرئيسية", "Типовий пул квоти на головній", "מאגר מכסה ברירת מחדל במסך הבית", "Kumpulan Kuota Lalai Skrin Utama"))}</div>
            <div class="mgy-sc-row-desc">${esc(pick("同步手机端首页状态栏与桌面小组件默认展示的额度池", "同步手機端首頁狀態列與桌面小元件預設展示的額度池", "Syncs the primary quota pool shown on Home & Widgets", "ホームやウィジェットに表示する既定プール", "Ana Sayfa ve araç takımlarında gösterilen birincil kota havuzunu eşitler", "Đồng bộ nhóm hạn mức chính hiển thị trên Trang chủ và Widget", "홈 화면과 위젯에 기본 표시되는 할당량 풀을 동기화합니다", "Sincroniza o pool de cota principal exibido na Tela Inicial e Widgets", "Синхронизирует основной пул квоты для главного экрана и виджетов", "Sincroniza el grupo de cuota principal mostrado en Inicio y widgets", "Synchronisiert den primären Kontingentpool für Startseite & Widgets", "Synchronise le pool de quota principal affiché sur l'accueil et les widgets", "Menyinkronkan pool kuota utama yang ditampilkan di Beranda & Widget", "ซิงค์กลุ่มโควตาหลักที่แสดงบนหน้าหลักและวิดเจ็ตของมือถือ", "Sincronizza il pool quota principale mostrato su Home e widget", "Synchronizuje główną pulę limitów pokazywaną na ekranie głównym i widżetach", "تزامن مجموعة الحصص الأساسية المعروضة على الصفحة الرئيسية والأدوات المصغّرة", "Синхронізує основний пул квоти для головного екрана та віджетів", "מסנכרן את מאגר המכסה הראשי המוצג במסך הבית ובווידג׳טים", "Menyegerakkan kumpulan kuota utama yang dipaparkan pada Laman Utama & Widget"))}</div>
          </div>
          <select class="mgy-sc-select" data-roam-sel="selectedQuotaBucket">
            <option value="auto"${p.selectedQuotaBucket === "auto" ? " selected" : ""}>${esc(pick("自动最紧", "自動最緊", "Auto Tightest", "自動最小", "Oto En Dar", "Tự động chặt nhất", "자동 최저", "Automático (menor)", "Авто (минимальный)", "Auto (más ajustado)", "Auto (niedrigster)", "Auto (le plus bas)", "Otomatis (paling ketat)", "อัตโนมัติ (เหลือน้อยสุด)", "Auto (più basso)", "Auto (najniższy)", "تلقائي (الأضيق)", "Авто (найменша квота)", "אוטומטי (הצפופה ביותר)", "Auto (Paling Ketat)"))}</option>
            <option value="gemini_5h"${p.selectedQuotaBucket === "gemini_5h" ? " selected" : ""}>Gemini · ${esc(T.w5h)}</option>
            <option value="gemini_weekly"${p.selectedQuotaBucket === "gemini_weekly" ? " selected" : ""}>Gemini · ${esc(T.wWeek)}</option>
            <option value="claude_5h"${p.selectedQuotaBucket === "claude_5h" ? " selected" : ""}>Claude · ${esc(T.w5h)}</option>
            <option value="claude_weekly"${p.selectedQuotaBucket === "claude_weekly" ? " selected" : ""}>Claude · ${esc(T.wWeek)}</option>
          </select>
        </div>
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title"><span>${esc(pick("界面语言", "介面語言", "Interface Language", "表示言語", "Arayüz Dili", "Ngôn ngữ giao diện", "인터페이스 언어", "Idioma da interface", "Язык интерфейса", "Idioma de la interfaz", "Oberflächensprache", "Langue de l'interface", "Bahasa Antarmuka", "ภาษาของอินเทอร์เฟซ", "Lingua interfaccia", "Język interfejsu", "لغة الواجهة", "Мова інтерфейсу", "שפת ממשק", "Bahasa Antara Muka"))}</span>${badgeLang}</div>
            <div class="mgy-sc-row-desc">${esc(pick("同步电脑端、PWA 与 Android 界面语言（自动写入 mgy_lang 偏好，与左下角语言菜单保持一致）；iOS 遵循系统分应用语言", "同步電腦端、PWA 與 Android 介面語言（自動寫入 mgy_lang 偏好，與左下角語言選單保持一致）；iOS 遵循系統設定", "Synced across Desktop Web, PWA & Android (updates mgy_lang cookie alongside the bottom-left menu; iOS follows system app language)", "PC Web・PWA・Android の表示言語を同期（mgy_lang Cookie と左下メニューを連動更新）", "Masaüstü Web, PWA ve Android arasında eşitlenir (mgy_lang çerezini günceller; iOS sistem uygulama dilini izler)", "Đồng bộ giữa Desktop Web, PWA và Android (cập nhật cookie mgy_lang cùng menu góc dưới trái; iOS theo ngôn ngữ ứng dụng hệ thống)", "데스크톱 웹, PWA, Android 간 언어를 동기화합니다(mgy_lang 쿠키 자동 반영; iOS는 시스템 앱 언어 사용)", "Sincronizado entre Desktop Web, PWA e Android (atualiza o cookie mgy_lang; o iOS segue o idioma do app no sistema)", "Синхронизируется между Desktop Web, PWA и Android (обновляет cookie mgy_lang; iOS использует язык приложения в системе)", "Sincronizado entre Desktop Web, PWA y Android (actualiza la cookie mgy_lang; iOS sigue el idioma del sistema)", "Zwischen Desktop-Web, PWA & Android synchronisiert (aktualisiert mgy_lang-Cookie; iOS folgt der System-App-Sprache)", "Synchronisé entre Desktop Web, PWA et Android (met à jour le cookie mgy_lang ; iOS suit la langue système de l'app)", "Disinkronkan antar Desktop Web, PWA & Android (memperbarui cookie mgy_lang; iOS mengikuti bahasa aplikasi sistem)", "ซิงค์ภาษาระหว่าง Desktop Web, PWA และ Android (อัปเดตคุกกี้ mgy_lang โดย iOS ใช้ภาษาแอปของระบบ)", "Sincronizzata tra Desktop Web, PWA e Android (aggiorna il cookie mgy_lang; iOS segue la lingua di sistema dell'app)", "Synchronizowany między Desktop Web, PWA i Androidem (aktualizuje ciasteczko mgy_lang; iOS korzysta z języka aplikacji w systemie)", "متزامنة عبر ويب سطح المكتب و PWA و Android (تُحدّث تفضيل mgy_lang مع القائمة السفلية؛ يتبع iOS لغة التطبيق في النظام)", "Синхронізується між Desktop Web, PWA та Android (оновлює cookie mgy_lang; iOS використовує системну мову застосунку)", "מסונכרן בין Desktop Web, PWA ו-Android (מעדכן את עוגיית mgy_lang; ב-iOS נקבע לפי שפת האפליקציה במערכת)", "Disegerakkan merentas Web Desktop, PWA & Android (mengemas kini kuki mgy_lang bersama menu kiri bawah; iOS mengikut bahasa apl sistem)"))}</div>
          </div>
          <div style="display:inline-flex;align-items:center;gap:6px;flex-shrink:0;">
            <select class="mgy-sc-select" data-roam-sel="appLanguage">
              <option value="system"${p.appLanguage === "system" ? " selected" : ""}>${esc(pick("跟随系统", "跟隨系統", "Follow System", "システムに従う", "Sistemi İzle", "Theo hệ thống", "시스템 설정 따르기", "Seguir o sistema", "Как в системе", "Según el sistema", "Systemsprache", "Suivre le système", "Ikuti Sistem", "ตามระบบ", "Segui sistema", "Jak w systemie", "اتّباع النظام", "Як у системі", "לפי המערכת", "Ikut Sistem"))}</option>
              <option value="zh-CN"${p.appLanguage === "zh-CN" ? " selected" : ""}>简体中文</option>
              <option value="zh-Hant"${p.appLanguage === "zh-Hant" ? " selected" : ""}>繁體中文</option>
              <option value="en"${p.appLanguage === "en" ? " selected" : ""}>English</option>
              <option value="ja"${p.appLanguage === "ja" ? " selected" : ""}>日本語</option>
              <option value="ko"${p.appLanguage === "ko" ? " selected" : ""}>한국어</option>
              <option value="vi"${p.appLanguage === "vi" ? " selected" : ""}>Tiếng Việt</option>
              <option value="pt-BR"${p.appLanguage === "pt-BR" ? " selected" : ""}>Português (Brasil)</option>
              <option value="ru"${p.appLanguage === "ru" ? " selected" : ""}>Русский</option>
              <option value="es"${p.appLanguage === "es" ? " selected" : ""}>Español</option>
              <option value="de"${p.appLanguage === "de" ? " selected" : ""}>Deutsch</option>
              <option value="fr"${p.appLanguage === "fr" ? " selected" : ""}>Français</option>
              <option value="id"${p.appLanguage === "id" ? " selected" : ""}>Bahasa Indonesia</option>
              <option value="th"${p.appLanguage === "th" ? " selected" : ""}>ภาษาไทย</option>
              <option value="it"${p.appLanguage === "it" ? " selected" : ""}>Italiano</option>
              <option value="pl"${p.appLanguage === "pl" ? " selected" : ""}>Polski</option>
              <option value="ar"${p.appLanguage === "ar" ? " selected" : ""}>العربية</option>
              <option value="uk"${p.appLanguage === "uk" ? " selected" : ""}>Українська</option>
              <option value="he"${p.appLanguage === "he" ? " selected" : ""}>עברית</option>
              <option value="ms"${p.appLanguage === "ms" ? " selected" : ""}>Bahasa Melayu</option>
              <option value="tr"${p.appLanguage === "tr" ? " selected" : ""}>Türkçe</option>
            </select>
            <button type="button" class="mgy-sc-btn sm" data-roam-lang-reload="1" style="display:none;">${esc(pick("立即刷新", "立即重新整理", "Reload", "再読込", "Yenile", "Tải lại", "새로고침", "Recarregar", "Обновить", "Recargar", "Neu laden", "Recharger", "Muat ulang", "โหลดใหม่", "Ricarica", "Przeładuj", "إعادة التحميل", "Оновити", "טען מחדש", "Muat semula"))}</button>
          </div>
        </div>
        <div style="padding:11px 15px 0;font-size:13px;font-weight:500;">${esc(pick("长图分享默认皮肤", "長圖分享預設皮膚", "Default Share Card Skin", "共有カードの既定スキン", "Varsayılan Paylaşım Kartı Teması", "Giao diện mặc định thẻ chia sẻ", "공유 카드 기본 테마", "Tema padrão do cartão de compartilhamento", "Тема карточки экспорта по умолчанию", "Tema predeterminado de tarjeta compartida", "Standard-Design für Share-Karten", "Thème par défaut des cartes partagées", "Tema Default Kartu Bagikan", "ธีมเริ่มต้นของการ์ดแชร์", "Tema predefinito scheda condivisione", "Domyślny motyw karty udostępniania", "المظهر الافتراضي لبطاقة المشاركة", "Типова тема картки поширення", "ערכת נושא ברירת מחדל לכרטיס שיתוף", "Tema Lalai Kad Kongsi"))}</div>
        <div class="mgy-sc-skin-grid">
          ${skins.map((sk) => `
            <button type="button" class="mgy-sc-skin-chip${(p.shareCardSkinId || "auto") === sk.id ? " active" : ""}" data-roam-skin="${esc(sk.id)}">
              <span class="mgy-sc-skin-dot" style="background:${sk.color};"></span>
              <span>${esc(sk.label)}</span>
            </button>
          `).join("")}
        </div>
      </div>
    `;
  }

  function bindRoamingTabEvents(bodyEl) {
    if (!bodyEl) return;
    bodyEl.querySelectorAll("[data-roam-sw]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const key = btn.getAttribute("data-roam-sw");
        const nextVal = btn.getAttribute("aria-checked") !== "true";
        btn.setAttribute("aria-checked", nextVal ? "true" : "false");
        if (key === "modelPickerQuotaEnabled") {
          const winRow = bodyEl.querySelector('[data-roam-win-row="1"]');
          if (winRow) {
            winRow.style.opacity = nextVal ? "" : "0.46";
            winRow.style.pointerEvents = nextVal ? "" : "none";
          }
        }
        const patch = {};
        patch[key] = nextVal;
        patchUIPreferences(patch, { silentRender: true });
      });
    });
    bodyEl.querySelectorAll("[data-roam-win]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const win = btn.getAttribute("data-roam-win") === "weekly" ? "weekly" : "5h";
        bodyEl.querySelectorAll("[data-roam-win]").forEach((b) => {
          b.classList.toggle("active", b.getAttribute("data-roam-win") === win);
        });
        patchUIPreferences({ modelPickerQuotaWindow: win }, { silentRender: true });
      });
    });
    bodyEl.querySelectorAll("[data-roam-sel]").forEach((sel) => {
      sel.addEventListener("change", () => {
        const key = sel.getAttribute("data-roam-sel");
        const val = sel.value;
        const patch = {};
        patch[key] = val;
        if (key === "appLanguage") {
          const cookieVal = val === "zh-CN" ? "zh" : (val === "system" ? "auto" : val);
          try {
            const secureAttr = location.protocol === "https:" ? "; Secure" : "";
            if (cookieVal === "auto") {
              document.cookie = "mgy_lang=; Path=/; Max-Age=0; SameSite=Lax" + secureAttr;
              localStorage.removeItem("antigravity_language");
            } else {
              document.cookie = "mgy_lang=" + cookieVal + "; Path=/; Max-Age=31536000; SameSite=Lax" + secureAttr;
              localStorage.setItem("antigravity_language", cookieVal === "zh" ? "zh-CN" : cookieVal);
            }
          } catch (_) {}
          const sidebarLangSel = document.getElementById("mgy-desktop-lang-select");
          if (sidebarLangSel) {
            sidebarLangSel.value = cookieVal;
          }
          const reloadBtn = bodyEl.querySelector('[data-roam-lang-reload="1"]');
          if (reloadBtn) {
            const targetNorm = cookieVal === "auto" ? "" : cookieVal.toLowerCase();
            const curNorm = (UI_LANG === "in" || UI_LANG.startsWith("in-")) ? "id" : UI_LANG;
            reloadBtn.style.display = (targetNorm && targetNorm !== curNorm) || cookieVal === "auto" ? "inline-flex" : "none";
          }
        }
        patchUIPreferences(patch, { silentRender: true });
      });
    });
    const langReloadBtn = bodyEl.querySelector('[data-roam-lang-reload="1"]');
    if (langReloadBtn) {
      langReloadBtn.addEventListener("click", () => {
        try {
          const u = new URL(location.href);
          u.searchParams.delete("lang");
          location.replace(u.toString());
        } catch (_) {
          location.reload();
        }
      });
    }
    bodyEl.querySelectorAll("[data-roam-skin]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const sk = btn.getAttribute("data-roam-skin") || "auto";
        bodyEl.querySelectorAll("[data-roam-skin]").forEach((b) => {
          b.classList.toggle("active", b.getAttribute("data-roam-skin") === sk);
        });
        patchUIPreferences({ shareCardSkinId: sk }, { silentRender: true });
      });
    });
    bodyEl.querySelectorAll("[data-roam-order]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const mode = normalizeOrderModeValue(btn.getAttribute("data-roam-order"));
        bodyEl.querySelectorAll("[data-roam-order]").forEach((b) => {
          b.classList.toggle("active", normalizeOrderModeValue(b.getAttribute("data-roam-order")) === mode);
        });
        saveOrderMode(mode, { silentRender: true });
      });
    });
    bodyEl.querySelectorAll("[data-roam-fl]").forEach((sel) => {
      sel.addEventListener("change", async () => {
        const key = sel.getAttribute("data-roam-fl");
        const patch = {};
        patch[key] = Number(sel.value);
        const ok = await pushFileLimitsToGateway(patch);
        flashCockpitSyncPill(
          ok
            ? pick20("已同步", "已同步", "Synced", "同期済み", "Eşitlendi", "Đã đồng bộ", "동기화됨", "Sincronizado", "Синхронизировано", "Sincronizado", "Synchronisiert", "Synchronisé", "Tersinkron", "ซิงค์แล้ว", "Sincronizzato", "Zsynchronizowano", "تمت المزامنة", "Синхронізовано", "סונכרן", "Disegerakkan")
            : pick20("同步失败", "同步失敗", "Sync failed", "同期失敗", "Eşitleme başarısız", "Đồng bộ thất bại", "동기화 실패", "Falha na sincronização", "Ошибка синхронизации", "Error de sincronización", "Synchronisierung fehlgeschlagen", "Échec de la synchronisation", "Sinkronisasi gagal", "ซิงค์ไม่สำเร็จ", "Sincronizzazione non riuscita", "Synchronizacja nie powiodła się", "فشلت المزامنة", "Помилка синхронізації", "הסנכרון נכשל", "Penyegerakan gagal"),
          !ok
        );
      });
    });
  }

  function calcWeeklyPaceBadge(weeklyBucket) {
    if (!weeklyBucket || typeof weeklyBucket.remaining_percent !== "number" || !weeklyBucket.reset_time) return null;
    const resetMs = Date.parse(weeklyBucket.reset_time);
    if (!Number.isFinite(resetMs)) return null;
    const remSec = Math.max(0, (resetMs - serverNow()) / 1000);
    const weekSec = 7 * 86400;
    if (remSec <= 0 || remSec > weekSec) return null;
    const idealRemainingPct = (remSec / weekSec) * 100;
    const diff = weeklyBucket.remaining_percent - idealRemainingPct;
    const healthy = diff >= -8;
    return {
      healthy: healthy,
      label: healthy ? T.paceOk : T.paceFast
    };
  }

  function ensureTabDataLoaded(tab) {
    if (tab === "accounts") {
      if (!cockpitState.loadedTabs.accounts) {
        cockpitState.loadedTabs.accounts = true;
        loadCockpitQuotas(false);
        loadAutoSwitchConfig();
        if (!cockpitState.uiPrefs) loadUIPreferences();
      }
    } else if (tab === "tokens") {
      if (!cockpitState.loadedTabs.tokens) {
        cockpitState.loadedTabs.tokens = true;
        loadTokenHistory(false);
        if (!cockpitState.uiPrefs) loadUIPreferences();
      }
    } else if (tab === "roaming") {
      if (!cockpitState.loadedTabs.roaming) {
        cockpitState.loadedTabs.roaming = true;
        loadUIPreferences();
        loadOrderMode();
        pullFileLimitsFromGateway();
      }
    } else if (tab === "system") {
      if (!cockpitState.loadedTabs.system) {
        cockpitState.loadedTabs.system = true;
        loadSelfUpdateStatus(false);
      }
    }
    // Lightweight version check once per modal session for sidebar badge
    if (!cockpitState.loadedTabs._verChecked && !cockpitState.selfUpdate) {
      cockpitState.loadedTabs._verChecked = true;
      loadSelfUpdateStatus(false);
    }
  }

  function closeCockpitModal() {
    cockpitState.confirmSwitchId = "";
    const bd = document.getElementById("mgy-pt-backdrop");
    if (!bd || bd.classList.contains("is-closing")) return;
    bd.classList.remove("is-open");
    bd.classList.add("is-closing");
    setTimeout(() => {
      if (bd.isConnected && bd.classList.contains("is-closing")) {
        bd.remove();
      }
    }, 165);
  }

  function syncCockpitNavIndicator(modal) {
    if (!modal || !modal.isConnected) return;
    const wrap = modal.querySelector(".mgy-sc-nav-wrap");
    const ind = modal.querySelector(".mgy-sc-nav-indicator");
    const activeBtn = modal.querySelector(".mgy-sc-nav-btn.active");
    if (!wrap || !ind || !activeBtn) return;
    const top = activeBtn.offsetTop;
    const h = activeBtn.offsetHeight;
    if (h > 0) {
      ind.style.setProperty("--y", `${top}px`);
      ind.style.height = `${h}px`;
      ind.classList.add("is-ready");
    }
  }

  function openCockpitModal(initialTab) {
    ensureStyles();
    if (initialTab) {
      cockpitState.tab = initialTab === "notif" ? "system" : initialTab;
    }
    cockpitState.confirmSwitchId = "";
    cockpitState.loadedTabs = Object.create(null);

    let bd = document.getElementById("mgy-pt-backdrop");
    if (bd) bd.remove();

    bd = document.createElement("div");
    bd.id = "mgy-pt-backdrop";
    bd.setAttribute("data-mgy-ai-ui", "1");
    bd.addEventListener("click", (ev) => {
      if (ev.target === bd) {
        closeCockpitModal();
      }
    });

    const modal = document.createElement("div");
    modal.id = "mgy-pt-modal";
    modal.setAttribute("role", "dialog");
    modal.setAttribute("aria-modal", "true");
    if (IS_RTL) modal.setAttribute("dir", "rtl");
    bd.appendChild(modal);
    document.body.appendChild(bd);

    ensureCockpitShell(modal);
    updateCockpitChrome(modal);
    renderCockpitBody(modal, { resetScroll: true, animate: true });
    ensureTabDataLoaded(cockpitState.tab);
    requestAnimationFrame(() => {
      if (!bd.isConnected) return;
      bd.classList.add("is-open");
      syncCockpitNavIndicator(modal);
    });
  }

  async function loadSelfUpdateStatus(refresh, channelOverride) {
    if (cockpitState.loadingSelfUpdate) return;
    if (channelOverride === "stable" || channelOverride === "beta") {
      cockpitState.selfUpdateChannel = channelOverride;
    }
    cockpitState.loadingSelfUpdate = true;
    const m0 = getLiveCockpitModal();
    if (m0 && cockpitState.tab === "system") renderCockpitBody(m0, { resetScroll: false });
    try {
      const params = [];
      if (refresh) params.push("refresh=1");
      if (cockpitState.selfUpdateChannel === "beta" || cockpitState.selfUpdateChannel === "stable") {
        params.push("channel=" + encodeURIComponent(cockpitState.selfUpdateChannel));
      }
      const qs = params.length ? "?" + params.join("&") : "";
      const res = await fetch(`/gateway/self/update${qs}`, { credentials: "same-origin" });
      if (res.ok) {
        const st = await res.json();
        cockpitState.selfUpdate = st;
        if (!cockpitState.selfUpdateChannel && (st.channel === "beta" || st.channel === "stable")) {
          cockpitState.selfUpdateChannel = st.channel;
        }
      }
    } catch (_) {
    } finally {
      cockpitState.loadingSelfUpdate = false;
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "system") renderCockpitBody(modal, { resetScroll: false });
      }
    }
  }

  let selfUpdatePollTimer = null;
  let selfUpdatePollGen = 0;

  function stopSelfUpdatePoll() {
    selfUpdatePollGen++;
    if (selfUpdatePollTimer) {
      clearTimeout(selfUpdatePollTimer);
      selfUpdatePollTimer = null;
    }
  }

  function startSelfUpdatePoll(prevVersion, channel) {
    stopSelfUpdatePoll();
    const gen = selfUpdatePollGen;
    const maxPolls = 45; // bounded ~90s window
    let polls = 0;
    let sawDisconnect = false;
    let sawActive = false;
    let idleCount = 0;

    const scheduleNext = () => {
      if (gen !== selfUpdatePollGen || polls >= maxPolls) return;
      selfUpdatePollTimer = setTimeout(tick, 2000);
    };

    const refreshModal = () => {
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "system") renderCockpitBody(modal, { resetScroll: false });
      }
    };

    async function tick() {
      selfUpdatePollTimer = null;
      if (gen !== selfUpdatePollGen) return;
      polls++;
      try {
        const qs = (channel === "beta" || channel === "stable")
          ? "?channel=" + encodeURIComponent(channel)
          : "";
        const res = await fetch(`/gateway/self/update${qs}`, { credentials: "same-origin" });
        if (gen !== selfUpdatePollGen) return;
        if (!res.ok) {
          sawDisconnect = true;
          scheduleNext();
          return;
        }
        const st = await res.json();
        if (gen !== selfUpdatePollGen) return;
        cockpitState.selfUpdate = st;
        const state = String((st && st.state) || "").toLowerCase();
        const curVer = String((st && st.currentVersion) || "").replace(/^v/i, "");
        const prevNorm = String(prevVersion || "").replace(/^v/i, "");
        if (state && state !== "idle" && state !== "completed" && state !== "failed" && state !== "error" && state !== "manual_required") {
          sawActive = true;
          idleCount = 0;
        }
        refreshModal();

        if (state === "completed" || state === "failed" || state === "error" || state === "manual_required" || (st && st.error)) {
          stopSelfUpdatePoll();
          return;
        }
        if (prevNorm && curVer && curVer !== prevNorm) {
          stopSelfUpdatePoll();
          loadSelfUpdateStatus(true);
          return;
        }
        if (state === "idle" || !state) {
          idleCount++;
          if (sawDisconnect) {
            stopSelfUpdatePoll();
            loadSelfUpdateStatus(true);
            return;
          }
          if (idleCount >= (sawActive ? 2 : 3)) {
            stopSelfUpdatePoll();
            return;
          }
        }
      } catch (_) {
        if (gen !== selfUpdatePollGen) return;
        sawDisconnect = true;
      }
      scheduleNext();
    }

    scheduleNext();
  }

  async function applySelfUpdate() {
    if (cockpitState.applyingSelfUpdate) return;
    stopSelfUpdatePoll();
    const prevVersion = cockpitState.selfUpdate && cockpitState.selfUpdate.currentVersion ? String(cockpitState.selfUpdate.currentVersion) : "";
    cockpitState.applyingSelfUpdate = true;
    const m0 = getLiveCockpitModal();
    if (m0 && cockpitState.tab === "system") renderCockpitBody(m0, { resetScroll: false });
    let shouldPoll = false;
    const ch = cockpitState.selfUpdateChannel || (cockpitState.selfUpdate && cockpitState.selfUpdate.channel) || "stable";
    try {
      const res = await fetch("/gateway/self/update/apply", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ confirm: true, channel: ch })
      });
      if (res.ok) {
        const applyRes = await res.json();
        if (cockpitState.selfUpdate) {
          cockpitState.selfUpdate = Object.assign({}, cockpitState.selfUpdate, {
            state: applyRes.state || "checking",
            stageMessage: applyRes.message || "",
            error: applyRes.error || ""
          });
        } else {
          cockpitState.selfUpdate = applyRes;
        }
        const st = String((applyRes && applyRes.state) || "").toLowerCase();
        if (st !== "completed" && st !== "manual_required" && st !== "failed" && st !== "error" && !(applyRes && applyRes.error)) {
          shouldPoll = true;
        }
      } else {
        let errText = `HTTP ${res.status}`;
        try {
          const errJson = await res.json();
          if (errJson && (errJson.error || errJson.message)) errText = String(errJson.error || errJson.message);
        } catch (_) {}
        if (cockpitState.selfUpdate) {
          cockpitState.selfUpdate = Object.assign({}, cockpitState.selfUpdate, {
            state: "failed",
            error: errText
          });
        }
      }
    } catch (_) {
      shouldPoll = true;
    } finally {
      cockpitState.applyingSelfUpdate = false;
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "system") renderCockpitBody(modal, { resetScroll: false });
      }
      if (shouldPoll) {
        startSelfUpdatePoll(prevVersion, ch);
      }
    }
  }

  function renderBankedResetsRow(acc) {
    const list = Array.isArray(acc && acc.banked_resets)
      ? acc.banked_resets.filter((c) => c && Number(c.remaining_count || 0) > 0)
      : [];
    if (!list.length) return "";
    return `
      <div style="display:flex;flex-wrap:wrap;gap:6px;padding-top:6px;border-top:1px dashed var(--mgy-border);">
        ${list.map((c) => {
          const title = c.display_label || pick20("重置储备", "重置儲備", "Banked Reset", "リセット回数ストック", "Yedek Sıfırlama", "Lượt đặt lại dự trữ", "보유 초기화", "Redefinição acumulada", "Запас сбросов", "Reinicio acumulado", "Gespeicherter Reset", "Réinitialisation en réserve", "Reset Tersimpan", "สิทธิ์รีเซ็ตสะสม", "Ripristino accumulato", "Zapasowy reset", "إعادة تعيين مدّخرة", "Запас скидань", "איפוס צבור", "Tetapan Semula Terkumpul");
          const cnt = Number(c.remaining_count || 0);
          const exp = c.expire_time ? fmtCountdown(c.expire_time) : "";
          const badgeColor = c.claimable ? "var(--mgy-green-text)" : "var(--mgy-ink-2)";
          return `<span style="display:inline-flex;align-items:center;gap:4px;padding:2px 8px;border-radius:999px;font-size:11px;background:var(--mgy-surface-hover);color:${badgeColor};border:1px solid var(--mgy-border);">
            <b>×${cnt}</b><span>${esc(title)}</span>${exp ? `<span style="color:var(--mgy-ink-3);">· ${esc(exp)}</span>` : ""}
          </span>`;
        }).join("")}
      </div>
    `;
  }

  function resolveDesktopBookEquiv(th) {
    const s = th && th.summary;
    if (!s) return "";
    const tok = Number(s.last_7d_tokens || s.total_tokens || 0);
    if (tok < 50000) return "";
    const books = [
      { tok: 1200000, zh: "《三体》全三册", zht: "《三體》全三冊", en: "The Three-Body Problem Trilogy", ja: "『三体』全三部作", tr: "Üç Cisim Problemi Üçlemesi", vi: "Bộ ba Tam Thể", ko: "『삼체』 전 3부작", ptBR: "Trilogia O Problema dos Três Corpos", ru: "трилогии «Задача трёх тел»", es: "la trilogía de El problema de los tres cuerpos", de: "die Trisolaris-Trilogie", fr: "la trilogie du Problème à trois corps", id: "Trilogi Masalah Tiga Benda", th: "ไตรภาคดาวซานถี่", it: "la trilogia del Problema dei tre corpi", pl: "trylogii «Problem trzech ciał»", ar: "ثلاثية معضلة الأجسام الثلاثة", uk: "трилогії «Проблема трьох тіл»", he: "טרילוגיית בעיית שלושת הגופים", ms: "Trilogi The Three-Body Problem" },
      { tok: 1500000, zh: "《哈利·波特》全套", zht: "《哈利·波特》全套", en: "Complete Harry Potter Series", ja: "『ハリー・ポッター』全巻", tr: "Harry Potter Serisi", vi: "Trọn bộ Harry Potter", ko: "『해리 포터』 전권", ptBR: "Série Completa Harry Potter", ru: "всей серии «Гарри Поттер»", es: "la saga completa de Harry Potter", de: "die gesamte Harry-Potter-Reihe", fr: "la saga complète Harry Potter", id: "seri lengkap Harry Potter", th: "แฮร์รี่ พอตเตอร์ ครบชุด", it: "la saga completa di Harry Potter", pl: "całej serii «Harry Potter»", ar: "سلسلة هاري بوتر الكاملة", uk: "усієї серії «Гаррі Поттер»", he: "סדרת הארי פוטר המלאה", ms: "Siri Lengkap Harry Potter" },
      { tok: 750000, zh: "《红楼梦》", zht: "《紅樓夢》", en: "Dream of the Red Chamber", ja: "『紅楼夢』", tr: "Kızıl Köşkün Rüyası", vi: "Hồng Lâu Mộng", ko: "『홍루몽』", ptBR: "O Sonho da Câmara Vermelha", ru: "«Сна в красном тереме»", es: "Sueño en el pabellón rojo", de: "Der Traum der roten Kammer", fr: "Le Rêve dans le pavillon rouge", id: "Impian di Bilik Merah", th: "ความฝันในหอแดง", it: "Il sogno della camera rossa", pl: "«Snu czerwonego pawilonu»", ar: "حلم الغرفة الحمراء", uk: "«Сну в червоному теремі»", he: "חלום החדר האדום", ms: "Impian di Bilik Merah" },
      { tok: 580000, zh: "《魔戒》三部曲", zht: "《魔戒》三部曲", en: "The Lord of the Rings", ja: "『指輪物語』三部作", tr: "Yüzüklerin Efendisi Üçlemesi", vi: "Chúa Tể Những Chiếc Nhẫn", ko: "『반지의 제왕』 3부작", ptBR: "Trilogia O Senhor dos Anéis", ru: "«Властелина колец»", es: "El Señor de los Anillos", de: "Der Herr der Ringe", fr: "Le Seigneur des anneaux", id: "Trilogi The Lord of the Rings", th: "เดอะลอร์ดออฟเดอะริงส์ ไตรภาค", it: "la trilogia del Signore degli Anelli", pl: "trylogii «Władca Pierścieni»", ar: "ثلاثية سيد الخواتم", uk: "трилогії «Володар перснів»", he: "טרילוגיית שר הטבעות", ms: "Trilogi The Lord of the Rings" },
      { tok: 180000, zh: "《沙丘》", zht: "《沙丘》", en: "Dune", ja: "『デューン』", tr: "Dune", vi: "Xứ Cát (Dune)", ko: "『듄』", ptBR: "Duna", ru: "«Дюны»", es: "Dune", de: "Dune", fr: "Dune", id: "Dune", th: "ดูน (Dune)", it: "Dune", pl: "«Diuny»", ar: "كثيب (Dune)", uk: "«Дюни»", he: "חולית (Dune)", ms: "Dune" }
    ];
    const picked = books.find((b) => tok >= b.tok * 0.4) || books[books.length - 1];
    const count = (tok / picked.tok).toFixed(1);
    const is7d = Number(s.last_7d_tokens || 0) >= 50000;
    if (IS_VI) return `${is7d ? "7 ngày qua" : "Tổng cộng"} ≈ ${count}× ${picked.vi}`;
    if (IS_KO) return `${is7d ? "최근 7일" : "누적"} 사용량 ≈ ${picked.ko} ${count}권 분량`;
    if (IS_PT_BR) return `Uso (${is7d ? "7d" : "total"}) ≈ ${count}× ${picked.ptBR}`;
    if (IS_RU) return `${is7d ? "За 7 дн." : "Всего"} ≈ ${count}× ${picked.ru}`;
    if (IS_ES) return `Uso (${is7d ? "7 d" : "total"}) ≈ ${count}× ${picked.es}`;
    if (IS_DE) return `${is7d ? "Letzte 7 T." : "Gesamt"} ≈ ${count}× ${picked.de}`;
    if (IS_FR) return `${is7d ? "7 derniers j" : "Total"} ≈ ${count}× ${picked.fr}`;
    if (IS_ID) return `${is7d ? "7 hari terakhir" : "Total"} ≈ ${count}× ${picked.id}`;
    if (IS_TH) return `${is7d ? "7 วันล่าสุด" : "รวมทั้งหมด"} ≈ ${count}× ${picked.th}`;
    if (IS_IT) return `${is7d ? "Ultimi 7 g" : "Totale"} ≈ ${count}× ${picked.it}`;
    if (IS_PL) return `${is7d ? "Ostatnie 7 dni" : "Łącznie"} ≈ ${count}× ${picked.pl}`;
    if (IS_AR) return `${is7d ? "آخر 7 أيام" : "الإجمالي"} ≈ ${count}× ${picked.ar}`;
    if (IS_UK) return `${is7d ? "За 7 дн." : "Усього"} ≈ ${count}× ${picked.uk}`;
    if (IS_HE) return `${is7d ? "7 הימים האחרונים" : "סה״כ"} ≈ ${count}× ${picked.he}`;
    if (IS_MS) return `${is7d ? "7 hari lepas" : "Jumlah"} ≈ ${count}× ${picked.ms}`;
    if (IS_EN) return `${is7d ? "Last 7d" : "Total"} usage ≈ ${count}× ${picked.en}`;
    if (IS_TR) return `${is7d ? "Son 7 gün" : "Toplam"} kullanım ≈ ${count}× ${picked.tr}`;
    if (IS_JA) return `${is7d ? "直近7日" : "累計"}の使用量は ${picked.ja} 約 ${count} 冊分に相当`;
    if (IS_ZH_HANT) return `${is7d ? "近 7 日" : "累計"}用量約相當於 ${count} 部${picked.zht}`;
    return `${is7d ? "近 7 日" : "累计"}用量约相当于 ${count} 部${picked.zh}`;
  }

  function renderSelfUpdateCardHtml() {
    const st = cockpitState.selfUpdate;
    const secTitle = pick20("宿主机网关更新", "宿主機閘道更新", "Host Gateway Update", "ホストゲートウェイ更新", "Ağ Geçidi Güncellemesi", "Cập nhật cổng máy chủ", "호스트 게이트웨이 업데이트", "Atualização do Gateway", "Обновление шлюза хоста", "Actualización del gateway", "Host-Gateway-Update", "Mise à jour de la passerelle", "Pembaruan Gateway Host", "อัปเดต Host Gateway", "Aggiornamento Gateway host", "Aktualizacja Gatewaya hosta", "تحديث بوابة الجهاز المضيف", "Оновлення шлюзу хоста", "עדכון שער המארח", "Kemas Kini Gerbang Hos");
    const title = pick20("Multigravity 网关 (mgy)", "Multigravity 閘道 (mgy)", "Multigravity Gateway (mgy)", "Multigravity ゲートウェイ (mgy)", "Multigravity Ağ Geçidi (mgy)", "Multigravity Gateway (mgy)", "Multigravity 게이트웨이 (mgy)", "Multigravity Gateway (mgy)", "Шлюз Multigravity (mgy)", "Gateway de Multigravity (mgy)", "Multigravity-Gateway (mgy)", "Passerelle Multigravity (mgy)", "Multigravity Gateway (mgy)", "Multigravity Gateway (mgy)", "Multigravity Gateway (mgy)", "Multigravity Gateway (mgy)", "بوابة Multigravity (mgy)", "Шлюз Multigravity (mgy)", "שער Multigravity (mgy)", "Gerbang Multigravity (mgy)");
    const checkLbl = pick20("检查更新", "檢查更新", "Check", "確認", "Denetle", "Kiểm tra", "확인", "Verificar", "Проверить", "Comprobar", "Prüfen", "Vérifier", "Periksa", "ตรวจสอบ", "Controlla", "Sprawdź", "تحقق", "Перевірити", "בדוק", "Semak");
    const applyLbl = pick20("一键升级", "立即升級", "Update Now", "今すぐ更新", "Şimdi Güncelle", "Cập nhật ngay", "지금 업데이트", "Atualizar agora", "Обновить", "Actualizar ahora", "Jetzt aktualisieren", "Mettre à jour", "Perbarui Sekarang", "อัปเดตตอนนี้", "Aggiorna ora", "Zaktualizuj teraz", "تحديث الآن", "Оновити зараз", "עדכן כעת", "Kemas Kini Sekarang");
    const upToDateLbl = pick20("已是最新版本", "已是最新版本", "Up to date", "最新バージョンです", "Güncel", "Đã là bản mới nhất", "최신 버전입니다", "Atualizado", "Актуальная версия", "Actualizado", "Aktuell", "À jour", "Sudah terbaru", "เป็นเวอร์ชันล่าสุดแล้ว", "Aggiornato", "Aktualna wersja", "محدّث لآخر إصدار", "Актуальна версія", "מעודכן", "Terkini");
    const newVerLbl = pick20("发现新版本", "發現新版本", "New version ready", "新しいバージョンが利用可能", "Yeni sürüm hazır", "Có phiên bản mới", "새 버전 사용 가능", "Nova versão disponível", "Доступна новая версия", "Nueva versión disponible", "Neue Version verfügbar", "Nouvelle version disponible", "Versi baru tersedia", "พบเวอร์ชันใหม่", "Nuova versione disponibile", "Dostępna nowa wersja", "يتوفر إصدار جديد", "Доступна нова версія", "גרסה חדשה זמינה", "Versi baharu tersedia");
    if (!st) {
      return `
        <div class="mgy-sc-sec-title">${esc(secTitle)}</div>
        <div class="mgy-sc-card">
          <div class="mgy-sc-row">
            <div class="mgy-sc-row-main">
              <div class="mgy-sc-row-title">${esc(title)}</div>
              <div class="mgy-sc-row-desc">${cockpitState.loadingSelfUpdate ? esc(T.refreshing) : "—"}</div>
            </div>
            <button data-su-check type="button" class="mgy-sc-btn sm" ${cockpitState.loadingSelfUpdate ? "disabled" : ""}>${cockpitState.loadingSelfUpdate ? "…" : esc(checkLbl)}</button>
          </div>
        </div>
      `;
    }
    const verText = `v${String(st.currentVersion || "").replace(/^v/i, "")}` + (st.latestVersion ? ` → v${String(st.latestVersion).replace(/^v/i, "")}` : "");
    const statusMsg = st.stageMessage || st.error || st.checkError || (st.updateAvailable ? newVerLbl : upToDateLbl);
    const activeCh = cockpitState.selfUpdateChannel || st.channel || (String(st.currentVersion || "").includes("-") ? "beta" : "stable");
    const stableLbl = pick20("正式版", "正式版", "Stable", "安定版", "Kararlı", "Ổn định", "정식", "Estável", "Стабильная", "Estable", "Stabil", "Stable", "Stabil", "เสถียร", "Stabile", "Stabilna", "مستقر", "Стабільна", "יציבה", "Stabil");
    const betaLbl = "Beta";
    const canApply = Boolean(st.updateAvailable && st.canSelfUpdate && !cockpitState.applyingSelfUpdate && (st.state === "idle" || st.state === "failed" || !st.state));
    return `
      <div class="mgy-sc-sec-title">${esc(secTitle)}</div>
      <div class="mgy-sc-card">
        <div class="mgy-sc-row" style="flex-wrap:wrap;">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(title)}</div>
            <div class="mgy-sc-row-desc" style="font-variant-numeric:tabular-nums;">${esc(verText)} · ${esc(statusMsg)}</div>
            ${st.updateAvailable && !st.canSelfUpdate && st.cannotUpdateReason ? `<div style="font-size:11.5px;color:var(--mgy-orange);margin-top:4px;">${esc(st.cannotUpdateReason)}</div>` : ""}
          </div>
          <div style="display:inline-flex;align-items:center;gap:6px;flex-shrink:0;flex-wrap:wrap;">
            <span style="display:inline-flex;border:1px solid var(--mgy-border);border-radius:8px;overflow:hidden;">
              <button data-su-channel="stable" type="button" class="mgy-sc-btn sm${activeCh === "stable" ? " primary" : ""}" style="border:0;border-radius:0;" ${cockpitState.loadingSelfUpdate ? "disabled" : ""}>${esc(stableLbl)}</button>
              <button data-su-channel="beta" type="button" class="mgy-sc-btn sm${activeCh === "beta" ? " primary" : ""}" style="border:0;border-radius:0;" ${cockpitState.loadingSelfUpdate ? "disabled" : ""}>${esc(betaLbl)}</button>
            </span>
            <button data-su-check type="button" class="mgy-sc-btn sm" ${cockpitState.loadingSelfUpdate ? "disabled" : ""}>${cockpitState.loadingSelfUpdate ? "…" : esc(checkLbl)}</button>
            ${canApply ? `<button data-su-apply type="button" class="mgy-sc-btn primary sm">${esc(applyLbl)}</button>` : ""}
          </div>
        </div>
      </div>
    `;
  }

  async function refreshMcpServers() {
    if (cockpitState.refreshingMcp) return;
    cockpitState.refreshingMcp = true;
    cockpitState.mcpRefreshError = "";
    const m0 = getLiveCockpitModal();
    if (m0 && cockpitState.tab === "system") renderCockpitBody(m0, { resetScroll: false });

    const okMsg = pick20("MCP 已刷新", "MCP 已重新整理", "MCP refreshed", "MCP を更新しました", "MCP yenilendi", "Đã làm mới MCP", "MCP 새로고침 완료", "MCP atualizado", "MCP обновлён", "MCP actualizado", "MCP aktualisiert", "MCP actualisé", "MCP disegarkan", "รีเฟรช MCP แล้ว", "MCP aggiornato", "Odświeżono MCP", "تم تحديث MCP", "MCP оновлено", "MCP רוענן", "MCP dimuat semula");
    const failMsg = pick20("刷新 MCP 失败", "重新整理 MCP 失敗", "Failed to refresh MCP", "MCP の更新に失敗しました", "MCP yenilenemedi", "Làm mới MCP thất bại", "MCP 새로고침 실패", "Falha ao atualizar MCP", "Не удалось обновить MCP", "Error al actualizar MCP", "MCP-Aktualisierung fehlgeschlagen", "Échec de l'actualisation MCP", "Gagal menyegarkan MCP", "รีเฟรช MCP ไม่สำเร็จ", "Aggiornamento MCP non riuscito", "Nie udało się odświeżyć MCP", "تعذر تحديث MCP", "Не вдалося оновити MCP", "רענון MCP נכשל", "Gagal memuat semula MCP");
    try {
      const res = await fetch("/gateway/mcp/refresh", {
        method: "POST",
        credentials: "same-origin"
      });
      if (!res.ok) {
        let errText = failMsg;
        try {
          const payload = await res.json();
          if (payload && payload.error) errText = String(payload.error);
        } catch (_) {}
        cockpitState.mcpRefreshStatus = "error";
        cockpitState.mcpRefreshError = errText;
        flashCockpitSyncPill(errText, true);
      } else {
        cockpitState.mcpRefreshStatus = "ok";
        cockpitState.mcpRefreshError = "";
        try {
          const stRes = await fetch("/gateway/mcp/states", { credentials: "same-origin" });
          if (stRes.ok) {
            const stData = await stRes.json().catch(() => null);
            const list = Array.isArray(stData && stData.states)
              ? stData.states
              : (Array.isArray(stData && stData.servers) ? stData.servers : (Array.isArray(stData) ? stData : null));
            if (list) cockpitState.mcpServerCount = list.length;
          }
        } catch (_) {}
        flashCockpitSyncPill(okMsg, false);
      }
    } catch (_) {
      cockpitState.mcpRefreshStatus = "error";
      cockpitState.mcpRefreshError = failMsg;
      flashCockpitSyncPill(failMsg, true);
    } finally {
      cockpitState.refreshingMcp = false;
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "system") renderCockpitBody(modal, { resetScroll: false });
    }
  }

  function renderMcpToolsCardHtml() {
    const secTitle = pick20("MCP 工具服务", "MCP 工具服務", "MCP Servers", "MCP サーバー", "MCP Sunucuları", "Máy chủ MCP", "MCP 서버", "Servidores MCP", "Серверы MCP", "Servidores MCP", "MCP-Server", "Serveurs MCP", "Server MCP", "เซิร์ฟเวอร์ MCP", "Server MCP", "Serwery MCP", "خوادم MCP", "Сервери MCP", "שרתי MCP", "Pelayan MCP");
    const title = pick20("刷新 MCP 服务器", "重新整理 MCP 伺服器", "Refresh MCP Servers", "MCP サーバーを更新", "MCP Sunucularını Yenile", "Làm mới máy chủ MCP", "MCP 서버 새로고침", "Atualizar servidores MCP", "Обновить серверы MCP", "Actualizar servidores MCP", "MCP-Server aktualisieren", "Actualiser les serveurs MCP", "Segarkan Server MCP", "รีเฟรชเซิร์ฟเวอร์ MCP", "Aggiorna server MCP", "Odśwież serwery MCP", "تحديث خوادم MCP", "Оновити сервери MCP", "רענן שרתי MCP", "Muat Semula Pelayan MCP");
    const defaultDesc = pick20("重新加载本地及插件托管的 MCP 服务配置与工具列表", "重新載入本機及外掛託管的 MCP 服務設定與工具清單", "Reload local and plugin-managed MCP server configs and tools", "ローカルおよびプラグイン管理の MCP 設定とツール一覧を再読み込みします", "Yerel ve eklenti yönetimli MCP yapılandırmalarını ve araçlarını yeniden yükler", "Tải lại cấu hình và danh sách công cụ MCP cục bộ & do plugin quản lý", "로컬 및 플러그인 관리 MCP 설정과 도구 목록을 다시 불러옵니다", "Recarrega configurações e ferramentas MCP locais e gerenciadas por plugins", "Перезагружает конфигурации и инструменты локальных и плагинных MCP-серверов", "Recarga la configuración y herramientas MCP locales y de plugins", "Lädt lokale und Plugin-verwaltete MCP-Serverkonfigurationen und Tools neu", "Recharge les configurations et outils MCP locaux et gérés par plugin", "Muat ulang konfigurasi dan alat MCP lokal serta yang dikelola plugin", "โหลดการกำหนดค่าและรายการเครื่องมือของเซิร์ฟเวอร์ MCP ใหม่", "Ricarica le configurazioni e gli strumenti dei server MCP locali e gestiti da plugin", "Przeładowuje konfiguracje i listy narzędzi lokalnych oraz zarządzanych przez wtyczki serwerów MCP", "إعادة تحميل إعدادات وأدوات خوادم MCP المحلية والمدارة عبر الإضافات", "Перезавантажує локальні та керовані плагінами конфігурації й інструменти серверів MCP", "טוען מחדש תצורות וכלים של שרתי MCP מקומיים ומנוהלי תוספים", "Muat semula konfigurasi dan senarai alat pelayan MCP setempat serta yang diuruskan pemalam");
    const btnLbl = pick20("刷新 MCP", "重新整理 MCP", "Refresh MCP", "MCP 更新", "MCP Yenile", "Làm mới MCP", "MCP 새로고침", "Atualizar MCP", "Обновить MCP", "Actualizar MCP", "MCP aktualisieren", "Actualiser MCP", "Segarkan MCP", "รีเฟรช MCP", "Aggiorna MCP", "Odśwież MCP", "تحديث MCP", "Оновити MCP", "רענן MCP", "Muat semula MCP");
    const refreshedLbl = pick20("已刷新 MCP 服务", "已重新整理 MCP 服務", "MCP servers refreshed", "MCP サーバーを更新しました", "MCP sunucuları yenilendi", "Đã làm mới máy chủ MCP", "MCP 서버 새로고침됨", "Servidores MCP atualizados", "Серверы MCP обновлены", "Servidores MCP actualizados", "MCP-Server aktualisiert", "Serveurs MCP actualisés", "Server MCP disegarkan", "รีเฟรชเซิร์ฟเวอร์ MCP แล้ว", "Server MCP aggiornati", "Odświeżono serwery MCP", "تم تحديث خوادم MCP", "Сервери MCP оновлено", "שרתי MCP רועננו", "Pelayan MCP dimuat semula");

    let descHtml = `<div class="mgy-sc-row-desc">${esc(defaultDesc)}</div>`;
    if (cockpitState.refreshingMcp) {
      descHtml = `<div class="mgy-sc-row-desc">${esc(T.refreshing)}</div>`;
    } else if (cockpitState.mcpRefreshStatus === "error" && cockpitState.mcpRefreshError) {
      descHtml = `<div class="mgy-sc-row-desc" style="color:var(--mgy-orange);">${esc(cockpitState.mcpRefreshError)}</div>`;
    } else if (cockpitState.mcpRefreshStatus === "ok") {
      const countSuffix = typeof cockpitState.mcpServerCount === "number" ? ` (${cockpitState.mcpServerCount})` : "";
      descHtml = `<div class="mgy-sc-row-desc" style="color:var(--mgy-green-text);">${esc(refreshedLbl + countSuffix)}</div>`;
    }

    return `
      <div class="mgy-sc-sec-title">${esc(secTitle)}</div>
      <div class="mgy-sc-card">
        <div class="mgy-sc-row" style="flex-wrap:wrap;">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">${esc(title)}</div>
            ${descHtml}
          </div>
          <button data-mcp-refresh type="button" class="mgy-sc-btn sm" ${cockpitState.refreshingMcp ? "disabled" : ""}>${cockpitState.refreshingMcp ? "…" : esc(btnLbl)}</button>
        </div>
      </div>
    `;
  }

  async function loadAutoSwitchConfig() {
    try {
      const res = await fetch("/api/v1/cockpit/auto-switch", { credentials: "same-origin" });
      if (res.ok) {
        cockpitState.autoSwitch = await res.json();
        const modal = getLiveCockpitModal();
        if (modal && cockpitState.tab === "accounts") renderCockpitBody(modal, { resetScroll: false });
      }
    } catch (_) {}
  }

  function formatAutoSwitchState(st) {
    const stateMap = Object.assign(Object.create(null), {
      disabled: pick20("已关闭", "已關閉", "Off", "オフ", "Kapalı", "Tắt", "꺼짐", "Desativado", "Выкл.", "Desactivado", "Aus", "Désactivé", "Nonaktif", "ปิด", "Off", "Wył.", "متوقف", "Вимк.", "כבוי", "Mati"),
      watching: pick20("监控中", "監控中", "Watching", "監視中", "İzleniyor", "Đang theo dõi", "감시 중", "Monitorando", "Наблюдение", "Supervisando", "Überwacht", "Surveillance", "Memantau", "กำลังเฝ้าดู", "Monitoraggio", "Monitorowanie", "قيد المراقبة", "Спостереження", "במעקב", "Memantau"),
      pending_debounce: pick20("等待确认中", "等待確認中", "Confirming...", "確認中...", "Onaylanıyor...", "Đang xác nhận...", "확인 중...", "Confirmando...", "Подтверждение...", "Confirmando...", "Bestätigung...", "Confirmation...", "Mengonfirmasi...", "กำลังยืนยัน...", "Conferma...", "Potwierdzanie...", "جارٍ التأكيد...", "Підтвердження...", "מאמת...", "Mengesahkan..."),
      waiting_idle: pick20("等待空闲", "等待空閒", "Waiting Idle", "完了待ち", "Boşta Bekleniyor", "Chờ rảnh", "유휴 대기 중", "Aguardando ociosidade", "Ожидание простоя", "Esperando inactividad", "Wartet auf Leerlauf", "En attente d'inactivité", "Menunggu Senggang", "รอว่างงาน", "Attesa inattività", "Oczekiwanie na bezczynność", "بانتظار الخمول", "Очікування простою", "ממתין לסיום", "Menunggu Melahu"),
      cooldown: pick20("冷却中", "冷卻中", "Cooldown", "クールダウン", "Bekleme Süresi", "Đang chờ hồi", "재사용 대기", "Aguardando intervalo", "Пауза", "En espera", "Abklingzeit", "Temporisation", "Masa Jeda", "ช่วงพัก", "Pausa", "Odczekiwanie", "فترة تهدئة", "Очікування", "השהיה", "Tempoh Bertenang"),
      no_candidates: pick20("无可用备号", "無可用備號", "No Backups", "候補なし", "Yedek Yok", "Không có tài khoản dự phòng", "대체 계정 없음", "Sem contas reserva", "Нет резервных", "Sin cuentas de respaldo", "Keine Ersatzkonten", "Aucun compte de secours", "Tidak Ada Cadangan", "ไม่มีบัญชีสำรอง", "Nessun account di riserva", "Brak kont zapasowych", "لا توجد حسابات احتياطية", "Немає резервних", "אין חשבונות גיבוי", "Tiada Akaun Sandaran"),
      switched: pick20("已切换", "已切換", "Switched", "切替済み", "Değiştirildi", "Đã chuyển", "전환됨", "Trocado", "Переключено", "Cambiado", "Gewechselt", "Basculé", "Beralih", "สลับแล้ว", "Cambiato", "Przełączono", "تم التبديل", "Перемкнуто", "הוחלף", "Ditukar"),
      error: pick20("异常", "異常", "Error", "エラー", "Hata", "Lỗi", "오류", "Erro", "Ошибка", "Error", "Fehler", "Erreur", "Error", "ผิดพลาด", "Errore", "Błąd", "خطأ", "Помилка", "שגיאה", "Ralat")
    });
    return stateMap[st] || st || "";
  }

  async function saveAutoSwitchPatch(patch) {
    const prev = cockpitState.autoSwitch ? JSON.parse(JSON.stringify(cockpitState.autoSwitch)) : null;
    if (cockpitState.autoSwitch && cockpitState.autoSwitch.config) {
      Object.assign(cockpitState.autoSwitch.config, patch);
    }
    cockpitState.savingAutoSwitch = true;
    try {
      const res = await fetch("/api/v1/cockpit/auto-switch", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(patch)
      });
      if (!res.ok) throw new Error("HTTP " + res.status);
      cockpitState.autoSwitch = await res.json();
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "accounts") {
        const badge = modal.querySelector("[data-as-status-badge]");
        const cfg = cockpitState.autoSwitch && cockpitState.autoSwitch.config;
        const st = cockpitState.autoSwitch && cockpitState.autoSwitch.status;
        if (badge && cfg) {
          badge.textContent = formatAutoSwitchState(st && st.state);
          badge.style.color = cfg.enabled ? "var(--mgy-green-text)" : "var(--mgy-ink-3)";
        }
      }
      flashCockpitSyncPill(pick20("已同步", "已同步", "Synced", "同期済み", "Eşitlendi", "Đã đồng bộ", "동기화됨", "Sincronizado", "Синхронизировано", "Sincronizado", "Synchronisiert", "Synchronisé", "Tersinkron", "ซิงค์แล้ว", "Sincronizzato", "Zsynchronizowano", "تمت المزامنة", "Синхронізовано", "סונכרן", "Disegerakkan"), false);
    } catch (_) {
      if (prev) cockpitState.autoSwitch = prev;
      const modal = getLiveCockpitModal();
      if (modal && cockpitState.tab === "accounts") renderCockpitBody(modal, { resetScroll: false });
      flashCockpitSyncPill(pick20("同步失败", "同步失敗", "Sync failed", "同期失敗", "Eşitleme başarısız", "Đồng bộ thất bại", "동기화 실패", "Falha na sincronização", "Ошибка синхронизации", "Error de sincronización", "Synchronisierung fehlgeschlagen", "Échec de la synchronisation", "Sinkronisasi gagal", "ซิงค์ไม่สำเร็จ", "Sincronizzazione non riuscita", "Synchronizacja nie powiodła się", "فشلت المزامنة", "Помилка синхронізації", "הסנכרון נכשל", "Penyegerakan gagal"), true);
    } finally {
      cockpitState.savingAutoSwitch = false;
    }
  }

  function renderAutoSwitchCardHtml() {
    const as = cockpitState.autoSwitch;
    if (!as || !as.config) return "";
    const cfg = as.config;
    const st = as.status || {};
    const secTitle = pick20("自动化规则", "自動化規則", "Automation", "自動化", "Otomasyon", "Tự động hóa", "자동화", "Automação", "Автоматизация", "Automatización", "Automatisierung", "Automatisation", "Otomatisasi", "การทำงานอัตโนมัติ", "Automazione", "Automatyzacja", "الأتمتة", "Автоматизація", "אוטומציה", "Automasi");
    const title = pick20("低额度自动切号", "低額度自動切號", "Threshold Auto-Switch", "しきい値自動アカウント切替", "Eşik Otomatik Değiştirme", "Tự động đổi tài khoản theo ngưỡng", "임계값 자동 계정 전환", "Troca automática por limite", "Автопереключение по порогу", "Cambio automático por umbral", "Schwellenwert-Autowechsel", "Bascule auto sur seuil", "Pindah Akun Otomatis", "สลับบัญชีอัตโนมัติเมื่อโควตาต่ำ", "Cambio automatico su soglia", "Automatyczne przełączanie konta", "التبديل التلقائي عند انخفاض الحصة", "Автоперемикання за порогом", "החלפה אוטומטית לפי סף", "Tukar Akaun Automatik mengikut Ambang");
    const sub = pick20("当当前账号剩余额度低于阈值时，自动切换至备用账号。", "當目前帳號剩餘額度低於閾值時，自動切換至備用帳號。", "Automatically switch to a backup account when remaining quota drops below threshold.", "残枠がしきい値を下回ると自動で予備アカウントへ切り替えます。", "Kalan kota eşiğin altına düştüğünde otomatik olarak yedek hesaba geçer.", "Tự động chuyển sang tài khoản dự phòng khi hạn mức còn lại giảm xuống dưới ngưỡng.", "남은 할당량이 임계값 미만으로 떨어지면 자동으로 예비 계정으로 전환해요.", "Alterna automaticamente para uma conta reserva quando a cota restante cair abaixo do limite.", "Автоматически переключается на резервный аккаунт, когда остаток квоты падает ниже порога.", "Cambia automáticamente a una cuenta de respaldo cuando la cuota restante baja del umbral.", "Wechselt automatisch zu einem Ersatzkonto, wenn das Restkontingent unter den Schwellenwert fällt.", "Bascule automatiquement vers un compte de secours lorsque le quota restant passe sous le seuil.", "Beralih otomatis ke akun cadangan saat sisa kuota turun di bawah ambang batas.", "สลับไปยังบัญชีสำรองโดยอัตโนมัติเมื่อโควตาคงเหลือต่ำกว่าเกณฑ์ที่ตั้งไว้", "Passa automaticamente a un account di riserva quando la quota rimanente scende sotto la soglia.", "Automatycznie przełącza na konto zapasowe, gdy pozostały limit spadnie poniżej progu.", "التبديل تلقائياً إلى حساب احتياطي عندما تنخفض الحصة المتبقية دون الحد المحدد.", "Автоматично перемикає на резервний акаунт, коли залишок квоти падає нижче порогу.", "מחליף אוטומטית לחשבון גיבוי כאשר המכסה הנותרת יורדת מתחת לסף.", "Bertukar secara automatik ke akaun sandaran apabila baki kuota turun di bawah ambang.");
    const lblBucket = pick20("监控额度池", "監控額度池", "Watch Pool", "監視対象プール", "İzlenen Havuz", "Nhóm theo dõi", "감시 풀", "Pool monitorado", "Отслеживаемый пул", "Grupo vigilado", "Überwachter Pool", "Pool surveillé", "Pool Dipantau", "กลุ่มโควตาที่เฝ้าดู", "Pool monitorato", "Monitorowana pula", "مجموعة المراقبة", "Пул спостереження", "מאגר במעקב", "Kumpulan Dipantau");
    const lblThresh = pick20("触发阈值", "觸發閾值", "Switch Below", "切替しきい値", "Eşik Altı", "Chuyển khi dưới", "전환 기준", "Trocar abaixo de", "Переключать ниже", "Cambiar por debajo de", "Wechseln unter", "Basculer sous", "Beralih di Bawah", "สลับเมื่อต่ำกว่า", "Cambia sotto", "Przełącz poniżej", "التبديل تحت", "Перемикати нижче", "החלף מתחת ל-", "Tukar di Bawah");
    const lblIdle = pick20("等待进行中任务完成后切换", "等待進行中任務完成再切換", "Wait until active tasks finish", "実行中タスク完了後に切替", "Etkin görevlerin bitmesini bekle", "Đợi tác vụ đang chạy hoàn tất", "실행 중인 작업 완료 후 전환", "Aguardar conclusão das tarefas ativas", "Дождаться завершения текущих задач", "Esperar a que terminen las tareas activas", "Warten, bis aktive Aufgaben abgeschlossen sind", "Attendre la fin des tâches en cours", "Tunggu hingga tugas aktif selesai", "รอให้งานที่กำลังทำเสร็จก่อนสลับ", "Attendi il completamento delle attività in corso", "Poczekaj na zakończenie aktywnych zadań", "الانتظار حتى انتهاء المهام النشطة قبل التبديل", "Дочекатися завершення активних завдань", "המתן לסיום משימות פעילות", "Tunggu sehingga tugasan aktif selesai");
    const stText = formatAutoSwitchState(st.state);
    const depStyle = cfg.enabled ? "" : "opacity:0.46;pointer-events:none;";
    return `
      <div class="mgy-sc-sec-title">${esc(secTitle)}</div>
      <div class="mgy-sc-card">
        <div class="mgy-sc-row">
          <div class="mgy-sc-row-main">
            <div class="mgy-sc-row-title">
              <span style="font-weight:600;">${esc(title)}</span>
              ${stText ? `<span data-as-status-badge style="padding:2px 7px;border-radius:6px;font-size:10.5px;font-weight:600;background:var(--mgy-surface-hover);color:${cfg.enabled ? "var(--mgy-green-text)" : "var(--mgy-ink-3)"};">${esc(stText)}</span>` : ""}
            </div>
            <div class="mgy-sc-row-desc">${esc(sub)}</div>
          </div>
          <button type="button" role="switch" aria-checked="${cfg.enabled ? "true" : "false"}" class="mgy-switch" data-as-enabled="1"><span class="mgy-switch-thumb"></span></button>
        </div>
        <div data-as-dep="1" style="display:grid;grid-template-columns:1fr 1fr;gap:10px;padding:11px 15px;border-bottom:0.5px solid var(--mgy-border);${depStyle}">
          <label style="display:flex;flex-direction:column;gap:5px;font-size:11.5px;color:var(--mgy-ink-2);">
            <span>${esc(lblBucket)}</span>
            <select data-as-bucket="1" class="mgy-sc-select">
              <option value="gemini_5h" ${cfg.target_bucket === "gemini_5h" ? "selected" : ""}>Gemini · ${esc(T.w5h)}</option>
              <option value="gemini_weekly" ${cfg.target_bucket === "gemini_weekly" ? "selected" : ""}>Gemini · ${esc(T.wWeek)}</option>
              <option value="claude_5h" ${cfg.target_bucket === "claude_5h" ? "selected" : ""}>Claude · ${esc(T.w5h)}</option>
              <option value="claude_weekly" ${cfg.target_bucket === "claude_weekly" ? "selected" : ""}>Claude · ${esc(T.wWeek)}</option>
            </select>
          </label>
          <label style="display:flex;flex-direction:column;gap:5px;font-size:11.5px;color:var(--mgy-ink-2);">
            <span>${esc(lblThresh)}</span>
            <select data-as-thresh="1" class="mgy-sc-select">
              ${[5, 10, 15, 20, 25, 30].map((v) => `<option value="${v}" ${Math.round(Number(cfg.threshold_percent || 10)) === v ? "selected" : ""}>≤ ${v}%</option>`).join("")}
            </select>
          </label>
        </div>
        <div class="mgy-sc-row" data-as-dep="1" style="${depStyle}">
          <div class="mgy-sc-row-main"><div class="mgy-sc-row-title">${esc(lblIdle)}</div></div>
          <button type="button" role="switch" aria-checked="${cfg.wait_until_idle !== false ? "true" : "false"}" class="mgy-switch" data-as-idle="1"><span class="mgy-switch-thumb"></span></button>
        </div>
      </div>
    `;
  }

  window.__mgyOpenCockpitModal = openCockpitModal;
  window.__mgyOpenSettingsCenter = openCockpitModal;
  window.__mgyOpenNotifSettings = () => openCockpitModal("system");

