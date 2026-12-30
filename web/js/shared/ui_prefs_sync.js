// web/js/shared/ui_prefs_sync.js — Cross-Device Roaming UI Preferences Sync (/gateway/ui-preferences)
// Syncs recommended display, quota dashboard, share-card skin, and app language preferences
// via Gateway while keeping device-specific settings (font scale, dark/light mode, audio/notif perms, voice) local.

(function () {
  "use strict";

  const ENDPOINT = "/gateway/ui-preferences";
  let applyingRemote = false;
  let lastUpdatedAtMs = 0;
  let lastPullAt = 0;
  let pendingPatch = null;
  let patchTimer = 0;

  const GATEWAY_DEFAULTS = Object.freeze({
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
    cockpitEmailMasked: false,
    shareCardSkinId: "auto",
    displayCurrency: "auto",
    appLanguage: "system",
  });

  function normalizeQuotaWindow(v) {
    return String(v || "").trim().toLowerCase() === "weekly" ? "weekly" : "5h";
  }

  function normalizeQuotaBucket(v) {
    const low = String(v || "").trim().toLowerCase();
    if (["auto", "gemini_5h", "gemini_weekly", "claude_5h", "claude_weekly"].includes(low)) return low;
    return GATEWAY_DEFAULTS.selectedQuotaBucket;
  }

  function normalizeShareCardSkin(v) {
    const low = String(v || "").trim().toLowerCase();
    if ([
      "auto", "default-dark", "default-light", "solarized-light",
      "nord", "tokyo-night", "catppuccin-dark", "everforest-dark",
    ].includes(low)) return low;
    return GATEWAY_DEFAULTS.shareCardSkinId;
  }

  function normalizeDisplayCurrency(v) {
    const raw = String(v || "").trim();
    if (!raw || raw.toLowerCase() === "auto" || raw.toLowerCase() === "system") return "auto";
    const upper = raw.toUpperCase();
    if ([
      "USD", "CNY", "JPY", "EUR", "HKD", "TWD", "KRW", "GBP",
      "SGD", "THB", "VND", "TRY", "BRL", "IDR", "RUB", "CAD",
    ].includes(upper)) return upper;
    return GATEWAY_DEFAULTS.displayCurrency;
  }

  function normalizeAppLanguage(v) {
    const low = String(v || "").trim().replace(/_/g, "-").toLowerCase();
    if (!low || low === "system" || low === "auto") return "system";
    if (low === "zh-hant" || low.startsWith("zh-hant-") || low === "zh-tw" || low === "zh-hk" || low === "zh-mo") return "zh-Hant";
    if (low === "zh" || low === "zh-cn" || low.startsWith("zh-hans")) return "zh-CN";
    if (low === "en" || low.startsWith("en-")) return "en";
    if (low === "ja" || low.startsWith("ja-")) return "ja";
    if (low === "tr" || low.startsWith("tr-")) return "tr";
    if (low === "vi" || low.startsWith("vi-")) return "vi";
    if (low === "ko" || low.startsWith("ko-")) return "ko";
    if (low === "pt" || low.startsWith("pt-")) return "pt-BR";
    if (low === "ru" || low.startsWith("ru-")) return "ru";
    if (low === "es" || low.startsWith("es-")) return "es";
    if (low === "de" || low.startsWith("de-")) return "de";
    if (low === "fr" || low.startsWith("fr-")) return "fr";
    if (low === "id" || low.startsWith("id-") || low === "in" || low.startsWith("in-")) return "id";
    if (low === "th" || low.startsWith("th-")) return "th";
    if (low === "it" || low.startsWith("it-")) return "it";
    if (low === "pl" || low.startsWith("pl-")) return "pl";
    if (low === "ar" || low.startsWith("ar-") || low === "ara" || low === "arabic") return "ar";
    if (low === "uk" || low.startsWith("uk-") || low === "ukr" || low === "ukrainian") return "uk";
    if (low === "he" || low.startsWith("he-") || low === "iw" || low.startsWith("iw-") || low === "heb" || low === "hebrew") return "he";
    if (low === "ms" || low.startsWith("ms-") || low === "msa" || low === "may" || low === "malay" || low === "zsm" || low.startsWith("zsm-")) return "ms";
    return "system";
  }

  function remoteDiffersFromLocal(remote, local) {
    if (!remote || typeof remote !== "object" || !local) return false;
    const keys = Object.keys(GATEWAY_DEFAULTS);
    for (const k of keys) {
      if (k in remote && remote[k] !== local[k]) return true;
    }
    return false;
  }

  function readLocalSnapshot() {
    const get = (k, def = null) => {
      try {
        const v = localStorage.getItem(k);
        return v === null ? def : v;
      } catch (_) {
        return def;
      }
    };
    return {
      showToolDetails: get("mgy_show_tool_details") !== "0",
      showRunningTasksExpanded: true,
      showAlwaysContextMeter: get("mgy_show_always_context_meter") !== "0",
      newChatLaunchpadEnabled: get("agy_new_chat_launchpad") === "true",
      weeklyPaceCursor: get("mgy.weeklyPaceCursorEnabled") !== "0",
      modelPickerQuotaEnabled: get("mgy.modelPickerQuotaEnabled") !== "0",
      modelPickerQuotaWindow: normalizeQuotaWindow(get("mgy.modelPickerQuotaWeekly") === "1" ? "weekly" : "5h"),
      showInputBarPermissionChip: get("agy_show_input_bar_perm_chip") === "1",
      confirmBeforeStop: get("agy_confirm_before_stop") === "1",
      groupByWorkspace: get("mgy_group_by_workspace") !== "0",
      selectedQuotaBucket: normalizeQuotaBucket(get("cockpit_selected_quota_bucket", GATEWAY_DEFAULTS.selectedQuotaBucket)),
      cockpitEmailMasked: get("cockpit_email_masked") === "true",
      shareCardSkinId: normalizeShareCardSkin(get("mgy_share_card_skin", GATEWAY_DEFAULTS.shareCardSkinId)),
      displayCurrency: normalizeDisplayCurrency(get("mgy_display_currency", GATEWAY_DEFAULTS.displayCurrency)),
      appLanguage: normalizeAppLanguage(get("antigravity_language", GATEWAY_DEFAULTS.appLanguage)),
    };
  }

  function applyRemote(remote) {
    if (!remote || typeof remote !== "object") return;
    applyingRemote = true;
    try {
      const set = (k, v) => {
        try { localStorage.setItem(k, String(v)); } catch (_) {}
      };
      if (typeof remote.showToolDetails === "boolean") set("mgy_show_tool_details", remote.showToolDetails ? "1" : "0");
      // Retired single-line collapse preference: always keep running tasks expanded.
      set("mgy_show_running_tasks_expanded", "1");
      if (typeof remote.showAlwaysContextMeter === "boolean") set("mgy_show_always_context_meter", remote.showAlwaysContextMeter ? "1" : "0");
      if (typeof remote.newChatLaunchpadEnabled === "boolean") set("agy_new_chat_launchpad", remote.newChatLaunchpadEnabled ? "true" : "false");
      if (typeof remote.weeklyPaceCursor === "boolean") set("mgy.weeklyPaceCursorEnabled", remote.weeklyPaceCursor ? "1" : "0");
      if (typeof remote.modelPickerQuotaEnabled === "boolean") set("mgy.modelPickerQuotaEnabled", remote.modelPickerQuotaEnabled ? "1" : "0");
      if (typeof remote.modelPickerQuotaWindow === "string") set("mgy.modelPickerQuotaWeekly", remote.modelPickerQuotaWindow === "weekly" ? "1" : "0");
      if (typeof remote.showInputBarPermissionChip === "boolean") {
        set("agy_show_input_bar_perm_chip", remote.showInputBarPermissionChip ? "1" : "0");
        if (window.Phase3) {
          window.Phase3.showInputBarPermissionChip = remote.showInputBarPermissionChip;
          window.Phase3.renderPermissionUI?.();
        }
      }
      if (typeof remote.confirmBeforeStop === "boolean") {
        set("agy_confirm_before_stop", remote.confirmBeforeStop ? "1" : "0");
        if (window.Phase3) {
          window.Phase3.confirmBeforeStop = remote.confirmBeforeStop;
          window.Phase3.renderPermissionUI?.();
        } else {
          const chk = document.getElementById("settings-confirm-before-stop");
          if (chk) chk.checked = remote.confirmBeforeStop;
        }
      }
      if (typeof remote.groupByWorkspace === "boolean") {
        let curGrp = true;
        try { curGrp = (localStorage.getItem("mgy_group_by_workspace") !== "0"); } catch (_) {}
        if (curGrp !== remote.groupByWorkspace && typeof window.setGroupByWorkspace === "function") {
          window.setGroupByWorkspace(remote.groupByWorkspace, { skipGatewaySync: true });
        } else {
          set("mgy_group_by_workspace", remote.groupByWorkspace ? "1" : "0");
          const chk = document.getElementById("settings-group-by-workspace");
          if (chk) chk.checked = remote.groupByWorkspace;
        }
      }
      if (typeof remote.selectedQuotaBucket === "string" && remote.selectedQuotaBucket) {
        if (typeof window.applyRemoteCockpitPrefs === "function") {
          window.applyRemoteCockpitPrefs({
            selectedQuotaBucket: remote.selectedQuotaBucket,
            cockpitEmailMasked: typeof remote.cockpitEmailMasked === "boolean" ? remote.cockpitEmailMasked : undefined,
          });
        } else {
          set("cockpit_selected_quota_bucket", remote.selectedQuotaBucket);
          if (typeof remote.cockpitEmailMasked === "boolean") {
            set("cockpit_email_masked", remote.cockpitEmailMasked ? "true" : "false");
          }
        }
      } else if (typeof remote.cockpitEmailMasked === "boolean") {
        if (typeof window.applyRemoteCockpitPrefs === "function") {
          window.applyRemoteCockpitPrefs({ cockpitEmailMasked: remote.cockpitEmailMasked });
        } else {
          set("cockpit_email_masked", remote.cockpitEmailMasked ? "true" : "false");
        }
      }
      if (typeof remote.shareCardSkinId === "string" && remote.shareCardSkinId) {
        if (remote.shareCardSkinId === "auto") {
          try { localStorage.removeItem("mgy_share_card_skin"); } catch (_) {}
        } else {
          set("mgy_share_card_skin", remote.shareCardSkinId);
        }
      }
      if (typeof remote.displayCurrency === "string" && remote.displayCurrency) {
        const nextCur = normalizeDisplayCurrency(remote.displayCurrency);
        if (typeof window.applyRemoteCockpitPrefs === "function") {
          window.applyRemoteCockpitPrefs({ displayCurrency: nextCur });
        } else if (nextCur === "auto") {
          try { localStorage.removeItem("mgy_display_currency"); } catch (_) {}
        } else {
          set("mgy_display_currency", nextCur);
        }
      }
      if (typeof remote.appLanguage === "string" && remote.appLanguage) {
        const nextLang = normalizeAppLanguage(remote.appLanguage);
        let storedLang = "system";
        try { storedLang = localStorage.getItem("antigravity_language") || "system"; } catch (_) {}
        const curLang = normalizeAppLanguage(window.I18n?.getPreference?.() || storedLang);
        // Never asymmetrically wipe Desktop Web's shared mgy_lang cookie when remote appLanguage is "system".
        if (curLang !== nextLang && typeof window.I18n?.setLanguage === "function") {
          window.I18n.setLanguage(nextLang, { fromRemoteSync: true, skipCookie: nextLang === "system" });
        }
        const langSel = document.getElementById("settings-language-select");
        if (langSel) langSel.value = nextLang;
      }

      window.syncCompactDisplayUIFromStorage?.();
    } finally {
      applyingRemote = false;
    }
  }

  let pullSeq = 0;

  async function pull(force = false) {
    const now = Date.now();
    if (!force && now - lastPullAt < 1500) return null;
    lastPullAt = now;
    const reqSeq = ++pullSeq;
    try {
      const res = await fetch(ENDPOINT, { credentials: "same-origin" });
      if (reqSeq !== pullSeq) return null;
      if (!res.ok) return null;
      const remote = await res.json();
      if (reqSeq !== pullSeq) return null;
      if (!remote || typeof remote !== "object") return null;
      const remoteTs = Number(remote.updatedAtMs) || 0;
      if (remoteTs === 0) {
        // First device to talk to a fresh gateway seeds existing local preferences once.
        const localSnap = readLocalSnapshot();
        const seed = Object.assign({ ifUnsetOnly: true }, localSnap);
        const seedRes = await fetch(ENDPOINT, {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(seed),
        });
        if (reqSeq !== pullSeq) return null;
        if (seedRes.ok) {
          const seeded = await seedRes.json().catch(() => null);
          if (reqSeq !== pullSeq) return null;
          if (seeded && typeof seeded === "object") {
            const seededTs = Number(seeded.updatedAtMs) || 0;
            if (seededTs > 0) {
              lastUpdatedAtMs = Math.max(lastUpdatedAtMs, seededTs);
            }
            if (seeded.seeded === false || remoteDiffersFromLocal(seeded, localSnap)) {
              applyRemote(seeded);
            }
            return seeded;
          }
        }
        return remote;
      }
      if (remoteTs > lastUpdatedAtMs || (remoteTs > 0 && lastUpdatedAtMs === 0 && remoteDiffersFromLocal(remote, readLocalSnapshot()))) {
        lastUpdatedAtMs = Math.max(lastUpdatedAtMs, remoteTs);
        applyRemote(remote);
      }
      return remote;
    } catch (_) {
      return null;
    }
  }

  async function flushPendingPatch() {
    if (patchTimer) {
      clearTimeout(patchTimer);
      patchTimer = 0;
    }
    if (!pendingPatch) return;
    const payload = pendingPatch;
    pendingPatch = null;
    try {
      const res = await fetch(ENDPOINT, {
        method: "POST",
        credentials: "same-origin",
        keepalive: true,
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });
      if (!res.ok) {
        throw new Error(`HTTP ${res.status}`);
      }
      const updated = await res.json().catch(() => null);
      if (updated && Number(updated.updatedAtMs) > lastUpdatedAtMs) {
        lastUpdatedAtMs = Number(updated.updatedAtMs);
      }
    } catch (_) {
      const msg = typeof window.t === "function" ? window.t("偏好同步失败，已仅保存在本机") : "偏好同步失败，已仅保存在本机";
      window.showToast?.(msg, 2200);
    }
  }

  function patch(partial) {
    if (applyingRemote || !partial || typeof partial !== "object") return;
    pendingPatch = Object.assign(pendingPatch || {}, partial);
    if (patchTimer) clearTimeout(patchTimer);
    patchTimer = setTimeout(flushPendingPatch, 150);
  }

  function handleWSEvent(frame) {
    const ts = Number(frame?.ts || 0);
    if (ts > 0 && ts <= lastUpdatedAtMs) return;
    pull(true);
  }

  function init() {
    setTimeout(() => pull(true), 250);
    window.addEventListener("focus", () => pull(false));
    window.addEventListener("mgy:ui-prefs-changed", (e) => handleWSEvent(e?.detail));
    window.addEventListener("pagehide", () => {
      if (pendingPatch) flushPendingPatch();
    });
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "visible") pull(false);
      else if (pendingPatch) flushPendingPatch();
    });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }

  window.MgyUIPrefsSync = {
    pull,
    patch,
    handleWSEvent,
    readLocalSnapshot,
    defaults: GATEWAY_DEFAULTS,
    isApplyingRemote: () => applyingRemote,
  };
})();
