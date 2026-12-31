  // Interface Display Preferences (independent positive toggles + one-time migration from legacy compact mode)
  try {
    if (localStorage.getItem("mgy_display_options_migrated_v1") !== "1") {
      const legacyCompact = localStorage.getItem("agy_knowledge_mode") === "true";
      const legacyToolsRaw = localStorage.getItem("agy_compact_collapse_tools");
      const legacyCollapseTools = legacyToolsRaw === null ? true : legacyToolsRaw === "true";
      const legacyTasksRaw = localStorage.getItem("agy_compact_collapse_tasks");
      const legacyCollapseTasks = legacyTasksRaw === null ? true : legacyTasksRaw === "true";
      const legacyHideHealthyCtx = localStorage.getItem("agy_compact_hide_healthy_ctx") === "true";
      localStorage.setItem("mgy_show_tool_details", (legacyCompact && legacyCollapseTools) ? "0" : "1");
      localStorage.setItem("mgy_show_running_tasks_expanded", (legacyCompact && legacyCollapseTasks) ? "0" : "1");
      localStorage.setItem("mgy_show_always_context_meter", (legacyCompact && legacyHideHealthyCtx) ? "0" : "1");
      localStorage.setItem("mgy_display_options_migrated_v1", "1");
    }
  } catch (_) {}

  window.WorkbenchPrefs = {
    folderCollapse() {
      try { return localStorage.getItem("mgy_wb_folder_collapse") === "1"; } catch (_) { return false; }
    },
    filterOverflow() {
      try { return localStorage.getItem("mgy_wb_filter_overflow") === "1"; } catch (_) { return false; }
    },
    branchBadge() {
      try { return localStorage.getItem("mgy_wb_branch_badge") === "1"; } catch (_) { return false; }
    },
    isFloatingComposerEnabled() {
      try { return localStorage.getItem("mgy_wb_floating_composer") === "1"; } catch (_) { return false; }
    },
    isEnabled() {
      return this.folderCollapse() || this.filterOverflow() || this.branchBadge() || this.isFloatingComposerEnabled();
    },
    applyDOM() {
      document.documentElement.classList.toggle("mgy-floating-composer", this.isFloatingComposerEnabled());
    },
  };

  window.CompactModePrefs = {
    showToolDetails() {
      try { return localStorage.getItem("mgy_show_tool_details") !== "0"; } catch (_) { return true; }
    },
    showRunningTasksExpanded() {
      return true;
    },
    showAlwaysContextMeter() {
      try { return localStorage.getItem("mgy_show_always_context_meter") !== "0"; } catch (_) { return true; }
    },
    shouldShowNewChatLaunchpad() {
      try { return localStorage.getItem("agy_new_chat_launchpad") === "true"; } catch (_) { return false; }
    },
    shouldShowWeeklyPaceCursor() {
      try { return localStorage.getItem("mgy.weeklyPaceCursorEnabled") !== "0"; } catch (_) { return true; }
    },
    shouldShowModelPickerQuota() {
      try { return localStorage.getItem("mgy.modelPickerQuotaEnabled") !== "0"; } catch (_) { return true; }
    },
    isModelPickerQuotaWeekly() {
      try { return localStorage.getItem("mgy.modelPickerQuotaWeekly") === "1"; } catch (_) { return false; }
    },
    isManagedQueueEnabled() {
      try { return localStorage.getItem("mgy_managed_queue_enabled") === "1"; } catch (_) { return false; }
    },
    setManagedQueueEnabledLocal(enabled) {
      try { localStorage.setItem("mgy_managed_queue_enabled", enabled ? "1" : "0"); } catch (_) {}
      const chk = document.getElementById("settings-display-managed-queue");
      if (chk) chk.checked = Boolean(enabled);
    },
    getMessageDeliveryStrategy() {
      try {
        return localStorage.getItem("mgy_message_delivery_strategy") === "immediate" ? "immediate" : "queue";
      } catch (_) {
        return "queue";
      }
    },
    setMessageDeliveryStrategyLocal(strategy) {
      const norm = strategy === "immediate" ? "immediate" : "queue";
      try { localStorage.setItem("mgy_message_delivery_strategy", norm); } catch (_) {}
      if (typeof LocalQueueManager !== "undefined" && typeof LocalQueueManager.setDeliveryStrategy === "function") {
        LocalQueueManager.setDeliveryStrategy(norm);
      }
      if (typeof window.syncSettingsSummaries === "function") {
        window.syncSettingsSummaries();
      }
    },
    shouldCollapseTools() {
      return !this.showToolDetails();
    },
    shouldCollapseTasks() {
      return false;
    },
    shouldShowContextMeter(meter, isRunning = false, hasPendingInteraction = false) {
      if (!meter) return false;
      if (this.showAlwaysContextMeter()) return true;
      if (Boolean(meter.isOverflow) || (Number(meter.percentage) || 0) >= 70) return true;
      if (meter.cacheStatus === "miss_streak" || (Number(meter.cacheMissStreak) || 0) >= 2) return true;
      if (!isRunning && !hasPendingInteraction && (Number(meter.usedTokens) || 0) >= 40000 && meter.lastActivityAt) {
        const ts = Date.parse(meter.lastActivityAt);
        if (!Number.isNaN(ts) && (Date.now() - ts) / 60000 >= 15) return true;
      }
      return false;
    }
  };

  const toolDetailsCheckbox = document.getElementById("settings-display-tool-details");
  const alwaysCtxCheckbox = document.getElementById("settings-display-always-ctx");
  const launchpadCheckbox = document.getElementById("settings-display-launchpad");
  const managedQueueCheckbox = document.getElementById("settings-display-managed-queue");
  const managedQueueRow = document.getElementById("settings-managed-queue-row");
  const deliveryStrategySeg = document.getElementById("settings-delivery-strategy-seg");
  const deliveryStrategyDesc = document.getElementById("settings-delivery-strategy-desc");
  const deliveryStrategyHint = document.getElementById("settings-delivery-strategy-hint");
  const paceCursorCheckbox = document.getElementById("settings-display-pace-cursor");
  const pickerQuotaCheckbox = document.getElementById("settings-display-picker-quota");
  const pickerQuotaWindowRow = document.getElementById("settings-picker-quota-window-row");
  const pickerQuotaSeg = document.getElementById("settings-picker-quota-seg");

  const wbFolderCollapseCheckbox = document.getElementById("settings-wb-folder-collapse");
  const wbFilterOverflowCheckbox = document.getElementById("settings-wb-filter-overflow");
  const wbBranchBadgeCheckbox = document.getElementById("settings-wb-branch-badge");
  const wbFloatingComposerCheckbox = document.getElementById("settings-wb-floating-composer");

  const homeListSummaryEl = document.getElementById("settings-home-list-summary");
  const chatInterfaceSummaryEl = document.getElementById("settings-chat-interface-summary");
  const inputInteractionSummaryEl = document.getElementById("settings-input-interaction-summary");

  const syncWorkbenchUI = () => {
    const fc = window.WorkbenchPrefs.folderCollapse();
    const fo = window.WorkbenchPrefs.filterOverflow();
    const bb = window.WorkbenchPrefs.branchBadge();
    const fl = window.WorkbenchPrefs.isFloatingComposerEnabled();
    if (wbFolderCollapseCheckbox) wbFolderCollapseCheckbox.checked = fc;
    if (wbFilterOverflowCheckbox) wbFilterOverflowCheckbox.checked = fo;
    if (wbBranchBadgeCheckbox) wbBranchBadgeCheckbox.checked = bb;
    if (wbFloatingComposerCheckbox) wbFloatingComposerCheckbox.checked = fl;
    window.WorkbenchPrefs.applyDOM();
    window.syncHomeQuickViewButtonState?.();
  };

  const applyWorkbenchLiveEffects = () => {
    window.WorkbenchPrefs.applyDOM();
    if (typeof currentTrajectories !== "undefined" && currentTrajectories && typeof renderConversationList === "function") {
      renderConversationList(currentTrajectories, { forceReorder: true });
    }
    if (typeof updateProceedButton === "function" && typeof currentCanProceed !== "undefined") {
      updateProceedButton(Boolean(currentCanProceed));
    }
    if (typeof renderInteractionCard === "function" && typeof currentPendingInteraction !== "undefined" && currentPendingInteraction) {
      renderInteractionCard(false);
    }
  };

  const syncCompactUI = () => {
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    const showTools = window.CompactModePrefs.showToolDetails();
    const showAlwaysCtx = window.CompactModePrefs.showAlwaysContextMeter();
    const showLaunchpad = window.CompactModePrefs.shouldShowNewChatLaunchpad();
    const showManagedQueue = window.CompactModePrefs.isManagedQueueEnabled();
    const deliveryStrategy = window.CompactModePrefs.getMessageDeliveryStrategy();
    const isImmediateStrategy = deliveryStrategy === "immediate";
    const showPace = window.CompactModePrefs.shouldShowWeeklyPaceCursor();
    const showPickerQuota = window.CompactModePrefs.shouldShowModelPickerQuota();
    const weekly = window.CompactModePrefs.isModelPickerQuotaWeekly();
    if (toolDetailsCheckbox) toolDetailsCheckbox.checked = showTools;
    if (alwaysCtxCheckbox) alwaysCtxCheckbox.checked = showAlwaysCtx;
    if (launchpadCheckbox) launchpadCheckbox.checked = showLaunchpad;
    if (managedQueueCheckbox) managedQueueCheckbox.checked = showManagedQueue;
    if (managedQueueRow) managedQueueRow.classList.toggle("hidden", isImmediateStrategy);
    if (deliveryStrategyDesc) {
      const descKey = isImmediateStrategy
        ? "与桌面端同步：在当前工具调用结束后立即发送，不进入队列"
        : "与桌面端同步：等当前回复全部完成后再发送";
      deliveryStrategyDesc.setAttribute("data-i18n", descKey);
      deliveryStrategyDesc.textContent = tr(descKey);
    }
    if (deliveryStrategyHint) {
      const hintKey = "快捷操作：长按或右键发送键可任选立即发送、队列发送或定时发送，Ctrl/⌘+Shift+Enter 快速切换";
      deliveryStrategyHint.setAttribute("data-i18n", hintKey);
      deliveryStrategyHint.textContent = tr(hintKey);
    }
    if (deliveryStrategySeg) {
      deliveryStrategySeg.querySelectorAll(".settings-seg-btn").forEach((btn) => {
        const active = btn.getAttribute("data-delivery-strategy") === deliveryStrategy;
        btn.classList.toggle("active", active);
        btn.setAttribute("aria-pressed", active ? "true" : "false");
      });
    }
    if (paceCursorCheckbox) paceCursorCheckbox.checked = showPace;
    if (pickerQuotaCheckbox) pickerQuotaCheckbox.checked = showPickerQuota;
    syncWorkbenchUI();
    if (pickerQuotaWindowRow) {
      pickerQuotaWindowRow.classList.toggle("compact-subpanel-disabled", !showPickerQuota);
    }
    if (pickerQuotaSeg) {
      pickerQuotaSeg.querySelectorAll(".settings-seg-btn").forEach((btn) => {
        const active = (btn.getAttribute("data-quota-window") === "weekly") === weekly;
        btn.classList.toggle("active", active);
        btn.setAttribute("aria-pressed", active ? "true" : "false");
        btn.disabled = !showPickerQuota;
      });
    }
    if (homeListSummaryEl) {
      let groupByWs = true;
      try { groupByWs = localStorage.getItem("mgy_group_by_workspace") !== "0"; } catch (_) {}
      const isHomeDefault = groupByWs
        && !window.WorkbenchPrefs.folderCollapse()
        && !window.WorkbenchPrefs.filterOverflow()
        && !window.WorkbenchPrefs.branchBadge()
        && showPace;
      homeListSummaryEl.textContent = isHomeDefault ? tr("默认") : tr("自定义");
    }
    if (chatInterfaceSummaryEl) {
      let bubbleStyle = "indigo";
      try {
        bubbleStyle = typeof window.getNormalizedUserBubbleStyle === "function"
          ? window.getNormalizedUserBubbleStyle()
          : (localStorage.getItem("antigravity_user_bubble_style") || "indigo");
      } catch (_) {}
      const isChatDefault = bubbleStyle === "indigo"
        && showTools
        && showAlwaysCtx
        && !showLaunchpad
        && showPickerQuota
        && !weekly;
      chatInterfaceSummaryEl.textContent = isChatDefault ? tr("默认") : tr("自定义");
    }
    if (inputInteractionSummaryEl) {
      let confirmStopOn = false;
      let voiceOn = false;
      try {
        confirmStopOn = localStorage.getItem("agy_confirm_before_stop") === "1";
        voiceOn = typeof WebVoiceCallManager !== "undefined"
          ? Boolean(WebVoiceCallManager.isVoiceModeEnabled())
          : (localStorage.getItem("antigravity_voice_mode") === "1");
      } catch (_) {}
      const anyInputCustomized = window.WorkbenchPrefs.isFloatingComposerEnabled()
        || voiceOn
        || (!isImmediateStrategy && showManagedQueue)
        || confirmStopOn;
      inputInteractionSummaryEl.textContent = anyInputCustomized ? tr("自定义") : tr("默认");
    }
  };
  window.syncSettingsSummaries = syncCompactUI;

  const syncCommunityFeedbackLink = () => {
    const linkEl = document.getElementById("settings-community-link");
    const labelEl = document.getElementById("settings-community-label");
    const isZhHans = Boolean(window.I18n && typeof window.I18n.isZhHans === "function" && window.I18n.isZhHans());
    if (linkEl) {
      linkEl.setAttribute("href", isZhHans ? "https://multigravity.app/wechat" : "https://t.me/mgyapp");
    }
    if (labelEl) {
      labelEl.textContent = isZhHans ? "微信群" : "Telegram";
    }
  };

  window.addEventListener("mgy:languagechange", () => {
    syncCompactUI();
    syncFilesStorageSummary();
    syncCommunityFeedbackLink();
    if (langSelect && window.I18n?.getPreference) {
      langSelect.value = window.I18n.getPreference();
    }
    if (btnNewEl) {
      btnNewEl.title = typeof t === "function" ? t("轻点新建会话，长按或右键直达独立对话") : "轻点新建会话，长按或右键直达独立对话";
    }
    if (typeof syncAlertPrefsUI === "function") {
      syncAlertPrefsUI();
    }
    if (typeof updateModelSwitchUI === "function") {
      updateModelSwitchUI();
    }
    if (typeof currentCockpitQuotas !== "undefined" && currentCockpitQuotas) {
      if (typeof renderQuotaStatusBar === "function") {
        renderQuotaStatusBar(currentCockpitQuotas);
      }
      if (typeof renderQuotaSheet === "function") {
        renderQuotaSheet(currentCockpitQuotas);
      }
    }
    if (typeof currentTokenHistory !== "undefined" && currentTokenHistory && typeof renderTokenHistory === "function") {
      renderTokenHistory(currentTokenHistory);
    }
    if (typeof currentContextMeter !== "undefined" && currentContextMeter && typeof renderAuditSheetContent === "function") {
      const auditSheet = document.getElementById("sheet-audit");
      if (auditSheet && !auditSheet.classList.contains("hidden")) {
        renderAuditSheetContent(currentContextMeter);
      }
    }
    if (window.Phase3) {
      window.Phase3.renderPermissionUI?.();
    }
    if (window.Phase4) {
      window.Phase4.refreshSettingsDesktopUpdateRow?.();
      window.Phase4.rerenderHostUpdatesSubpage?.();
    }
  });

  const applyCompactLiveEffects = () => {
    if (typeof currentContextMeter !== "undefined" && typeof updateContextMeterUI === "function") {
      updateContextMeterUI(currentContextMeter);
    }
    if (typeof RunningTasksManager !== "undefined" && typeof RunningTasksManager.syncCompactDefault === "function") {
      RunningTasksManager.syncCompactDefault();
    }
    if (typeof window.refreshNewChatLaunchpad === "function") {
      window.refreshNewChatLaunchpad();
    }
    if (typeof currentCockpitQuotas !== "undefined" && currentCockpitQuotas) {
      if (typeof renderQuotaStatusBar === "function") {
        renderQuotaStatusBar(currentCockpitQuotas);
      }
      if (typeof renderQuotaSheet === "function") {
        renderQuotaSheet(currentCockpitQuotas);
      }
    }
    if (typeof activeCascadeId !== "undefined" && activeCascadeId && typeof getSessionStepsCache === "function" && typeof renderMessages === "function") {
      const cached = getSessionStepsCache(activeCascadeId);
      if (cached && Array.isArray(cached.steps)) {
        renderMessages(cached.steps, !!cached.isRunning);
      }
    }
  };

  window.syncCompactDisplayUIFromStorage = () => {
    syncCompactUI();
    applyCompactLiveEffects();
  };

  syncCompactUI();
  syncCommunityFeedbackLink();
  if (typeof LocalQueueManager !== "undefined") {
    LocalQueueManager.setManagedQueueEnabled?.(window.CompactModePrefs.isManagedQueueEnabled());
    LocalQueueManager.setDeliveryStrategy?.(window.CompactModePrefs.getMessageDeliveryStrategy());
  }
  let gatewaySupportsDeliveryStrategy = null;
  window.refreshQueueModeFromGateway = () => {
    fetch("/gateway/queue-mode", { credentials: "same-origin" })
      .then((r) => (r.ok ? r.json() : null))
      .then((d) => {
        if (!d) return;
        gatewaySupportsDeliveryStrategy = typeof d.deliveryStrategy === "string" && d.deliveryStrategy.trim().length > 0;
        let changed = false;
        if (typeof d.deliveryStrategy === "string" && d.deliveryStrategy) {
          window.CompactModePrefs.setMessageDeliveryStrategyLocal(d.deliveryStrategy);
          changed = true;
        }
        if (typeof d.enabled === "boolean") {
          window.CompactModePrefs.setManagedQueueEnabledLocal(d.enabled);
          if (typeof LocalQueueManager !== "undefined" && typeof LocalQueueManager.setManagedQueueEnabled === "function") {
            LocalQueueManager.setManagedQueueEnabled(d.enabled);
          }
          changed = true;
        }
        if (changed) syncCompactUI();
      })
      .catch(() => {});
  };
  // Eagerly align with Desktop Antigravity's delivery strategy on startup.
  window.refreshQueueModeFromGateway();

  deliveryStrategySeg?.addEventListener("click", (e) => {
    const btn = e.target?.closest?.(".settings-seg-btn[data-delivery-strategy]");
    if (!btn) return;
    const next = btn.getAttribute("data-delivery-strategy") === "immediate" ? "immediate" : "queue";
    const previous = window.CompactModePrefs.getMessageDeliveryStrategy();
    if (next === previous) return;
    window.CompactModePrefs.setMessageDeliveryStrategyLocal(next);
    fetch("/gateway/queue-mode", {
      method: "PUT",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ deliveryStrategy: next }),
    })
      .then(async (r) => {
        const bodyText = await r.text().catch(() => "");
        if (!r.ok) {
          const lower = bodyText.toLowerCase();
          const legacyUnsupported =
            r.status === 404 ||
            r.status === 405 ||
            r.status === 501 ||
            (r.status === 400 && (lower.includes("cascadeid") || lower.includes("invalid mode") || lower.includes("invalid queue mode")));
          const err = new Error("HTTP " + r.status);
          err.legacyUnsupported = legacyUnsupported;
          throw err;
        }
        let parsed = null;
        try { parsed = bodyText ? JSON.parse(bodyText) : null; } catch (_) {}
        if (!parsed || typeof parsed.deliveryStrategy !== "string" || !parsed.deliveryStrategy.trim()) {
          const err = new Error("deliveryStrategy_unsupported");
          err.legacyUnsupported = true;
          throw err;
        }
        return parsed;
      })
      .then((d) => {
        gatewaySupportsDeliveryStrategy = true;
        if (d && typeof d.deliveryStrategy === "string" && d.deliveryStrategy) {
          window.CompactModePrefs.setMessageDeliveryStrategyLocal(d.deliveryStrategy);
        }
        if (d && typeof d.enabled === "boolean") {
          window.CompactModePrefs.setManagedQueueEnabledLocal(d.enabled);
          LocalQueueManager?.setManagedQueueEnabled?.(d.enabled);
          syncCompactUI();
        }
      })
      .catch((err) => {
        window.CompactModePrefs.setMessageDeliveryStrategyLocal(previous);
        const isUnsupported = Boolean(err?.legacyUnsupported) || gatewaySupportsDeliveryStrategy === false;
        if (isUnsupported) gatewaySupportsDeliveryStrategy = false;
        const msg = isUnsupported
          ? (typeof t === "function" ? t("当前电脑网关版本较旧，不支持切换「运行中发送消息」，请先运行 mgy update 升级网关。") : "当前电脑网关版本较旧，不支持切换「运行中发送消息」，请先运行 mgy update 升级网关。")
          : (typeof t === "function" ? t("同步失败，请检查网关连接") : "同步失败，请检查网关连接");
        if (typeof showToast === "function") {
          showToast(msg, 4500);
        }
      });
  });

  managedQueueCheckbox?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    window.CompactModePrefs.setManagedQueueEnabledLocal(enabled);
    if (typeof LocalQueueManager !== "undefined" && typeof LocalQueueManager.setManagedQueueEnabled === "function") {
      LocalQueueManager.setManagedQueueEnabled(enabled);
    }
    syncCompactUI();
    fetch("/gateway/queue-mode", {
      method: "PUT",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ enabled }),
    })
      .then((r) => (r.ok ? r.json() : null))
      .then((d) => {
        if (d && typeof d.enabled === "boolean") {
          window.CompactModePrefs.setManagedQueueEnabledLocal(d.enabled);
          LocalQueueManager?.setManagedQueueEnabled?.(d.enabled);
          syncCompactUI();
        }
      })
      .catch(() => {});
  });

  window.WorkbenchPrefs.setFilterOverflow = (enabled) => {
    try { localStorage.setItem("mgy_wb_filter_overflow", enabled ? "1" : "0"); } catch (_) {}
    syncCompactUI();
    applyWorkbenchLiveEffects();
  };

  window.WorkbenchPrefs.setBranchBadge = (enabled) => {
    try { localStorage.setItem("mgy_wb_branch_badge", enabled ? "1" : "0"); } catch (_) {}
    syncCompactUI();
    applyWorkbenchLiveEffects();
  };

  wbFolderCollapseCheckbox?.addEventListener("change", (e) => {
    try { localStorage.setItem("mgy_wb_folder_collapse", e.target.checked ? "1" : "0"); } catch (_) {}
    syncCompactUI();
    applyWorkbenchLiveEffects();
  });
  wbFilterOverflowCheckbox?.addEventListener("change", (e) => {
    window.WorkbenchPrefs.setFilterOverflow(Boolean(e.target.checked));
  });
  wbBranchBadgeCheckbox?.addEventListener("change", (e) => {
    window.WorkbenchPrefs.setBranchBadge(Boolean(e.target.checked));
  });
  wbFloatingComposerCheckbox?.addEventListener("change", (e) => {
    try { localStorage.setItem("mgy_wb_floating_composer", e.target.checked ? "1" : "0"); } catch (_) {}
    syncCompactUI();
    applyWorkbenchLiveEffects();
  });
  toolDetailsCheckbox?.addEventListener("change", (e) => {
    try { localStorage.setItem("mgy_show_tool_details", e.target.checked ? "1" : "0"); } catch (_) {}
    syncCompactUI();
    applyCompactLiveEffects();
    window.MgyUIPrefsSync?.patch?.({ showToolDetails: !!e.target.checked });
  });
  alwaysCtxCheckbox?.addEventListener("change", (e) => {
    try { localStorage.setItem("mgy_show_always_context_meter", e.target.checked ? "1" : "0"); } catch (_) {}
    syncCompactUI();
    applyCompactLiveEffects();
    window.MgyUIPrefsSync?.patch?.({ showAlwaysContextMeter: !!e.target.checked });
  });
  launchpadCheckbox?.addEventListener("change", (e) => {
    try { localStorage.setItem("agy_new_chat_launchpad", e.target.checked ? "true" : "false"); } catch (_) {}
    syncCompactUI();
    applyCompactLiveEffects();
    window.MgyUIPrefsSync?.patch?.({ newChatLaunchpadEnabled: !!e.target.checked });
  });
  window.CompactModePrefs.setWeeklyPaceCursor = (enabled) => {
    const next = Boolean(enabled);
    try { localStorage.setItem("mgy.weeklyPaceCursorEnabled", next ? "1" : "0"); } catch (_) {}
    syncCompactUI();
    applyCompactLiveEffects();
    window.MgyUIPrefsSync?.patch?.({ weeklyPaceCursor: next });
  };

  paceCursorCheckbox?.addEventListener("change", (e) => {
    window.CompactModePrefs.setWeeklyPaceCursor(Boolean(e.target.checked));
  });
  pickerQuotaCheckbox?.addEventListener("change", (e) => {
    try { localStorage.setItem("mgy.modelPickerQuotaEnabled", e.target.checked ? "1" : "0"); } catch (_) {}
    syncCompactUI();
    window.MgyUIPrefsSync?.patch?.({ modelPickerQuotaEnabled: !!e.target.checked });
  });
  pickerQuotaSeg?.querySelectorAll(".settings-seg-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      if (!window.CompactModePrefs.shouldShowModelPickerQuota()) return;
      const win = btn.getAttribute("data-quota-window") === "weekly" ? "weekly" : "5h";
      try { localStorage.setItem("mgy.modelPickerQuotaWeekly", win === "weekly" ? "1" : "0"); } catch (_) {}
      syncCompactUI();
      window.MgyUIPrefsSync?.patch?.({ modelPickerQuotaWindow: win });
    });
  });

  // Gateway Smart Alert Preferences (二级页「提醒内容」实时同步)
  const alertKeys = [
    "task_approval",
    "task_completion",
    "task_error",
    "task_stall",
    "cache_miss",
    "quota_low",
    "quota_bonus_reset",
    "quota_anomaly",
  ];
  let currentAlertPrefs = {
    task_approval: true,
    task_completion: true,
    task_error: true,
    task_stall: true,
    cache_miss: true,
    cache_miss_mode: "shadow",
    quota_low: true,
    quota_bonus_reset: true,
    quota_anomaly: true,
    stall_minutes: 8,
    quiet_hours_enabled: false,
    quiet_hours_start: "23:00",
    quiet_hours_end: "08:00",
    quiet_hours_allow: "high_risk_only",
    quiet_hours_tz: "",
  };
  let taskApprovalSupported = true;
  let taskErrorSupported = true;
  let muteAppPushSupported = false;
  let quietHoursSupported = false;

  const detectLocalTimeZone = () => {
    try {
      return Intl.DateTimeFormat().resolvedOptions().timeZone || "";
    } catch (_) {
      return "";
    }
  };

  const syncAlertPrefsUI = (errorText = "") => {
    const p4 = (zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms) => window.I18n?.pick
      ? window.I18n.pick(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms)
      : (window.I18n?.isZhHant?.() ? zhHant : (window.I18n?.isZhHans?.() ? zhHans : (window.I18n?.isJa?.() ? ja : (window.I18n?.isTr?.() ? (tr || en) : (window.I18n?.isVi?.() ? (vi || en) : (window.I18n?.isKo?.() ? (ko || en) : (window.I18n?.isPtBR?.() ? (ptBR || en) : (window.I18n?.isRu?.() ? (ru || en) : (window.I18n?.isEs?.() ? (es || en) : (window.I18n?.isDe?.() ? (de || en) : (window.I18n?.isFr?.() ? (fr || en) : (window.I18n?.isId?.() ? (id || en) : (window.I18n?.isTh?.() ? (th || en) : (window.I18n?.isIt?.() ? (it || en) : (window.I18n?.isPl?.() ? (pl || en) : (window.I18n?.isAr?.() ? (ar || en) : (window.I18n?.isUk?.() ? (uk || en) : (window.I18n?.isHe?.() ? (he || en) : (window.I18n?.isMs?.() ? (ms || en) : en)))))))))))))))))));
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    const isCacheMissLive = String(currentAlertPrefs.cache_miss_mode || "shadow").toLowerCase() === "live";
    const taskApprovalRow = document.getElementById("settings-alert-task-approval-row");
    if (taskApprovalRow) {
      taskApprovalRow.classList.toggle("hidden", !taskApprovalSupported);
    }
    const taskErrorRow = document.getElementById("settings-alert-task-error-row");
    if (taskErrorRow) {
      taskErrorRow.classList.toggle("hidden", !taskErrorSupported);
    }
    const taskCompTitle = document.getElementById("settings-alert-task-completion-title");
    const taskCompDesc = document.getElementById("settings-alert-task-completion-desc");
    if (taskCompTitle) {
      const k = taskErrorSupported ? "任务完成" : "任务完成与失败";
      taskCompTitle.setAttribute("data-i18n", k);
      taskCompTitle.textContent = tr(k);
    }
    if (taskCompDesc) {
      const k = taskErrorSupported ? "任务正常执行完毕时提醒" : "任务执行完毕或异常终止时提醒";
      taskCompDesc.setAttribute("data-i18n", k);
      taskCompDesc.textContent = tr(k);
    }
    const taskFooterEl = document.getElementById("settings-alert-task-footer");
    if (taskFooterEl) {
      let fk = "审批请求与 Agent 提问在推送开启时始终提醒，确保离席不漏批。";
      if (taskApprovalSupported && currentAlertPrefs.task_approval === false) {
        fk = "已关闭审批与提问提醒，Agent 等待授权或提问时不会推送通知，请留意会话进度避免长时间挂起。";
      } else if (taskApprovalSupported && taskErrorSupported) {
        fk = "可按需关闭「任务完成」，仅在需要审批、提问或任务失败时接收推送。";
      }
      taskFooterEl.setAttribute("data-i18n", fk);
      taskFooterEl.textContent = tr(fk);
    }
    const cacheMissRow = document.getElementById("settings-alert-cache-miss-row");
    if (cacheMissRow) {
      cacheMissRow.classList.toggle("hidden", !isCacheMissLive);
    }
    const visibleAlertKeys = alertKeys.filter((k) => {
      if (k === "task_approval" && !taskApprovalSupported) return false;
      if (k === "task_error" && !taskErrorSupported) return false;
      if (k === "cache_miss" && !isCacheMissLive) return false;
      return true;
    });
    let enabled = 0;
    for (const k of alertKeys) {
      const el = document.querySelector(`#settings-sub-alerts input[data-alert-key="${k}"]`);
      if (el) el.checked = currentAlertPrefs[k] !== false;
    }
    const muteAppWrap = document.getElementById("settings-alert-mute-app-external-wrap");
    const muteAppInput = document.getElementById("settings-alert-mute-app-external");
    if (muteAppWrap) {
      muteAppWrap.classList.toggle("hidden", !muteAppPushSupported);
    }
    if (muteAppInput) {
      muteAppInput.checked = currentAlertPrefs.mute_app_push_when_external_active === true;
    }
    const qhWrap = document.getElementById("settings-alert-quiet-hours-wrap");
    const qhChk = document.getElementById("settings-alert-quiet-hours-enabled");
    const qhPanel = document.getElementById("settings-alert-quiet-hours-panel");
    const qhStart = document.getElementById("settings-alert-quiet-hours-start");
    const qhEnd = document.getElementById("settings-alert-quiet-hours-end");
    const qhAllow = document.getElementById("settings-alert-quiet-hours-allow");
    if (qhWrap) {
      qhWrap.classList.toggle("hidden", !quietHoursSupported);
    }
    const qhOn = currentAlertPrefs.quiet_hours_enabled === true;
    if (qhChk) qhChk.checked = qhOn;
    if (qhPanel) qhPanel.classList.toggle("hidden", !qhOn);
    if (qhStart && typeof currentAlertPrefs.quiet_hours_start === "string" && currentAlertPrefs.quiet_hours_start) {
      qhStart.value = currentAlertPrefs.quiet_hours_start;
    }
    if (qhEnd && typeof currentAlertPrefs.quiet_hours_end === "string" && currentAlertPrefs.quiet_hours_end) {
      qhEnd.value = currentAlertPrefs.quiet_hours_end;
    }
    if (qhAllow) {
      const rawAllow = String(currentAlertPrefs.quiet_hours_allow || "high_risk_only").trim().toLowerCase();
      qhAllow.value = (rawAllow === "approvals" || rawAllow === "none") ? rawAllow : "high_risk_only";
    }
    for (const k of visibleAlertKeys) {
      if (currentAlertPrefs[k] !== false) enabled++;
    }
    const summaryEl = document.getElementById("settings-alerts-summary");
    if (summaryEl) {
      if (enabled === visibleAlertKeys.length) {
        summaryEl.textContent = p4("全部开启", "全部開啟", "All On", "すべてオン", "Tümü Açık", "Bật tất cả", "모두 켜짐", "Tudo ativado", "Все вкл.", "Todo activado", "Alle ein", "Tout activé", "Semua aktif", "เปิดทั้งหมด", "Tutti attivi", "Wszystkie wł.", "الكل مفعّل", "Усі увімк.", "הכול פעיל", "Semua Aktif");
      } else if (enabled === 0) {
        summaryEl.textContent = p4("全部关闭", "全部關閉", "All Off", "すべてオフ", "Tümü Kapalı", "Tắt tất cả", "모두 꺼짐", "Tudo desativado", "Все выкл.", "Todo desactivado", "Alle aus", "Tout désactivé", "Semua mati", "ปิดทั้งหมด", "Tutti spenti", "Wszystkie wył.", "الكل متوقف", "Усі вимк.", "הכול כבוי", "Semua Dimatikan");
      } else {
        summaryEl.textContent = p4(`已开 ${enabled}/${visibleAlertKeys.length}`, `已開 ${enabled}/${visibleAlertKeys.length}`, `${enabled}/${visibleAlertKeys.length} On`, `${enabled}/${visibleAlertKeys.length} オン`, `${enabled}/${visibleAlertKeys.length} Açık`, `Bật ${enabled}/${visibleAlertKeys.length}`, `${enabled}/${visibleAlertKeys.length} 켜짐`, `${enabled}/${visibleAlertKeys.length} ativos`, `Вкл. ${enabled}/${visibleAlertKeys.length}`, `${enabled}/${visibleAlertKeys.length} act.`, `${enabled}/${visibleAlertKeys.length} ein`, `${enabled}/${visibleAlertKeys.length} actifs`, `${enabled}/${visibleAlertKeys.length} aktif`, `เปิด ${enabled}/${visibleAlertKeys.length}`, `${enabled}/${visibleAlertKeys.length} attivi`, `Wł. ${enabled}/${visibleAlertKeys.length}`, `مفعّل ${enabled}/${visibleAlertKeys.length}`, `Увімк. ${enabled}/${visibleAlertKeys.length}`, `פעילים ${enabled}/${visibleAlertKeys.length}`, `${enabled}/${visibleAlertKeys.length} aktif`);
      }
    }
    const stallDesc = document.getElementById("settings-alert-stall-desc");
    if (stallDesc) {
      const mins = Number(currentAlertPrefs.stall_minutes) > 0 ? Number(currentAlertPrefs.stall_minutes) : 8;
      stallDesc.textContent = p4(
        `连续 ${mins} 分钟无新输出或步骤推进时提醒`,
        `連續 ${mins} 分鐘無新輸出或步驟推進時提醒`,
        `Notify after ${mins} min with no new output or step progress`,
        `${mins} 分間新しい出力や進行がない場合に通知`,
        `${mins} dk boyunca yeni çıktı veya adım ilerlemesi olmazsa bildir`,
        `Thông báo sau ${mins} phút không có đầu ra mới hoặc tiến triển bước`,
        `${mins}분 동안 새 출력이나 단계 진행이 없으면 알림`,
        `Notificar após ${mins} min sem nova saída ou progresso de etapas`,
        `Уведомлять, если нет вывода или прогресса ${mins} мин`,
        `Notificar tras ${mins} min sin nueva salida ni avance de pasos`,
        `Benachrichtigen nach ${mins} Min. ohne neue Ausgabe oder Fortschritt`,
        `Notifier après ${mins} min sans nouvelle sortie ni progression`,
        `Beri tahu setelah ${mins} mnt tanpa output atau kemajuan langkah`,
        `แจ้งเตือนเมื่อไม่มีผลลัพธ์หรือความคืบหน้าต่อเนื่อง ${mins} นาที`,
        `Avvisa dopo ${mins} min senza nuovo output o avanzamento`,
        `Powiadom po ${mins} min bez nowego wyjścia lub postępu`,
        `التنبيه بعد ${mins} دقيقة دون مخرجات جديدة أو تقدم في الخطوات`,
        `Сповіщати після ${mins} хв без нового виводу або прогресу кроків`,
        `התראה לאחר ${mins} דקות ללא פלט חדש או התקדמות בשלבים`,
        `Maklumkan selepas ${mins} min tanpa output baharu atau kemajuan langkah`
      );
    }
    const cacheMissDesc = document.getElementById("settings-alert-cache-miss-desc");
    if (cacheMissDesc) {
      cacheMissDesc.textContent = p4(
        "长任务连续 3 步大上下文未命中缓存时提醒",
        "長任務連續 3 步大上下文未命中快取時提醒",
        "Notify after 3 consecutive large-context cache misses",
        "大コンテキストで3ステップ連続キャッシュ未命中時に通知",
        "Büyük bağlamda art arda 3 adımda cache isabetsizliği olursa bildir",
        "Thông báo sau 3 bước liên tiếp trượt bộ nhớ đệm với ngữ cảnh lớn",
        "대규모 컨텍스트에서 3단계 연속 캐시 미스 시 알림",
        "Notificar após 3 falhas consecutivas de cache em contexto grande",
        "Уведомлять после 3 промахов кэша подряд при большом контексте",
        "Notificar tras 3 fallos consecutivos de caché en contexto grande",
        "Benachrichtigen nach 3 Cache-Misses in Folge bei großem Kontext",
        "Notifier après 3 défauts de cache consécutifs sur un grand contexte",
        "Beri tahu setelah 3 cache miss berturut-turut pada konteks besar",
        "แจ้งเตือนเมื่อพลาดแคชต่อเนื่อง 3 ขั้นตอนในบริบทขนาดใหญ่",
        "Avvisa dopo 3 cache miss consecutivi con contesto ampio",
        "Powiadom po 3 kolejnych nietrafieniach cache przy dużym kontekście",
        "التنبيه بعد 3 إخفاقات Cache متتالية في سياق كبير",
        "Сповіщати після 3 промахів кешу поспіль у великому контексті",
        "התראה לאחר 3 החטאות Cache רצופות בהקשר גדול",
        "Maklumkan selepas 3 kegagalan cache berturut-turut pada konteks besar"
      );
    }
    const footerEl = document.getElementById("settings-alerts-footer");
    if (footerEl) {
      footerEl.textContent =
        errorText ||
        p4(
          "开关实时同步至本机网关并跨设备生效。",
          "開關即時同步至本機閘道並跨裝置生效。",
          "Toggles sync live to your local gateway across paired devices.",
          "設定はローカルゲートウェイへ即時同期され、全端末に反映されます。",
          "Ayarlar yerel ağ geçidine anında senkronize edilir ve tüm eşleştirilmiş cihazlarda geçerli olur.",
          "Cài đặt đồng bộ trực tiếp tới Gateway cục bộ trên tất cả thiết bị đã ghép nối.",
          "설정은 로컬 게이트웨이에 실시간 동기화되어 연결된 모든 기기에 적용돼요.",
          "As opções sincronizam em tempo real com o gateway local em todos os dispositivos pareados.",
          "Переключатели мгновенно синхронизируются с локальным шлюзом на всех устройствах.",
          "Los ajustes se sincronizan en tiempo real con el gateway local en todos los dispositivos vinculados.",
          "Einstellungen werden live mit dem lokalen Gateway über alle gekoppelten Geräte synchronisiert.",
          "Les réglages se synchronisent en direct avec votre Gateway local sur tous vos appareils jumelés.",
          "Pengaturan disinkronkan langsung ke Gateway lokal di semua perangkat yang dipasangkan.",
          "การตั้งค่าจะซิงก์แบบเรียลไทม์ไปยัง Gateway ในเครื่องและมีผลทุกอุปกรณ์ที่จับคู่ไว้",
          "Le opzioni si sincronizzano in tempo reale con il Gateway locale su tutti i dispositivi abbinati.",
          "Przełączniki synchronizują się na żywo z lokalnym Gateway na wszystkich sparowanych urządzeniach.",
          "تتم مزامنة الإعدادات لحظيًا مع Gateway المحلي عبر جميع الأجهزة المقترنة.",
          "Перемикачі миттєво синхронізуються з локальним шлюзом на всіх пов’язаних пристроях.",
          "המתגים מסתנכרנים בזמן אמת עם ה-Gateway המקומי בכל המכשירים המקושרים.",
          "Tetapan disegerakkan secara langsung ke Gateway tempatan merentas semua peranti berpasangan."
        );
    }
  };

  window.PushAlertPrefs = {
    async refresh() {
      try {
        const resp = await fetch("/api/v1/push/preferences");
        if (resp && resp.ok) {
          const data = await resp.json();
          if (data && typeof data === "object") {
            taskApprovalSupported = typeof data.task_approval === "boolean";
            taskErrorSupported = typeof data.task_error === "boolean";
            muteAppPushSupported = typeof data.mute_app_push_when_external_active === "boolean";
            quietHoursSupported = typeof data.quiet_hours_enabled === "boolean";
            currentAlertPrefs = { ...currentAlertPrefs, ...data };
            if (!taskErrorSupported) {
              currentAlertPrefs.task_error = currentAlertPrefs.task_completion !== false;
            }
            if (!muteAppPushSupported) {
              delete currentAlertPrefs.mute_app_push_when_external_active;
            }
          }
        }
      } catch (_) {}
      syncAlertPrefsUI();
      const alertsSub = document.getElementById("settings-sub-alerts");
      if (alertsSub && !alertsSub.classList.contains("hidden")) {
        window.PushChannels?.refresh?.();
      }
    },
    async updateFields(fields) {
      if (!fields || typeof fields !== "object") return;
      const prev = { ...currentAlertPrefs };
      currentAlertPrefs = { ...currentAlertPrefs, ...fields };
      syncAlertPrefsUI();
      try {
        const resp = await fetch("/api/v1/push/preferences", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(fields),
        });
        if (!resp || !resp.ok) {
          currentAlertPrefs = prev;
          const errMsg = window.I18n?.pick
            ? window.I18n.pick("同步失败，请检查网关连接", "同步失敗，請檢查閘道連線", "Sync failed. Check gateway connection.", "同期に失敗しました。接続を確認してください。", "Senkronizasyon başarısız. Ağ geçidi bağlantısını kontrol edin.", "Đồng bộ thất bại. Hãy kiểm tra kết nối Gateway.", "동기화에 실패했어요. 게이트웨이 연결을 확인해 주세요.", "Falha na sincronização. Verifique a conexão com o gateway.", "Ошибка синхронизации. Проверьте подключение к шлюзу.", "Error de sincronización. Verifica la conexión con el Gateway.", "Synchronisierung fehlgeschlagen. Prüfe die Gateway-Verbindung.", "Échec de la synchronisation. Vérifiez la connexion au Gateway.", "Sinkronisasi gagal. Periksa koneksi Gateway.", "ซิงก์ไม่สำเร็จ โปรดตรวจสอบการเชื่อมต่อ Gateway", "Sincronizzazione non riuscita. Controlla la connessione al Gateway.", "Synchronizacja nie powiodła się. Sprawdź połączenie z Gateway.", "فشلت المزامنة. تحقّق من اتصال Gateway.", "Помилка синхронізації. Перевірте підключення до шлюзу.", "הסנכרון נכשל. בדקו את החיבור ל-Gateway.", "Penyegerakan gagal. Semak sambungan Gateway.")
            : (typeof t === "function" ? t("同步失败，请检查网关连接") : "同步失败，请检查网关连接");
          syncAlertPrefsUI(errMsg);
          return;
        }
        const data = await resp.json();
        if (data && typeof data === "object") {
          if (typeof data.task_approval === "boolean") {
            taskApprovalSupported = true;
          }
          if (typeof data.task_error === "boolean") {
            taskErrorSupported = true;
          }
          if (typeof data.mute_app_push_when_external_active === "boolean") {
            muteAppPushSupported = true;
          }
          if (typeof data.quiet_hours_enabled === "boolean") {
            quietHoursSupported = true;
          }
          currentAlertPrefs = { ...currentAlertPrefs, ...data };
        }
        syncAlertPrefsUI();
      } catch (_) {
        currentAlertPrefs = prev;
        syncAlertPrefsUI(typeof t === "function" ? t("同步失败，请检查网关连接") : "同步失败，请检查网关连接");
      }
    },
    async update(key, value) {
      return this.updateFields({ [key]: Boolean(value) });
    },
  };

  document.querySelectorAll("#settings-sub-alerts input[data-alert-key]").forEach((input) => {
    input.addEventListener("change", (e) => {
      const key = e.target.getAttribute("data-alert-key");
      if (key) window.PushAlertPrefs.update(key, e.target.checked);
    });
  });
  document.getElementById("settings-alert-quiet-hours-enabled")?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    const patch = { quiet_hours_enabled: enabled };
    if (enabled) {
      const tz = detectLocalTimeZone();
      if (tz) patch.quiet_hours_tz = tz;
    }
    window.PushAlertPrefs.updateFields(patch);
  });
  document.getElementById("settings-alert-quiet-hours-start")?.addEventListener("change", (e) => {
    const v = String(e.target.value || "").trim();
    if (/^\d{2}:\d{2}$/.test(v)) {
      const patch = { quiet_hours_start: v };
      const tz = detectLocalTimeZone();
      if (tz) patch.quiet_hours_tz = tz;
      window.PushAlertPrefs.updateFields(patch);
    }
  });
  document.getElementById("settings-alert-quiet-hours-end")?.addEventListener("change", (e) => {
    const v = String(e.target.value || "").trim();
    if (/^\d{2}:\d{2}$/.test(v)) {
      const patch = { quiet_hours_end: v };
      const tz = detectLocalTimeZone();
      if (tz) patch.quiet_hours_tz = tz;
      window.PushAlertPrefs.updateFields(patch);
    }
  });
  document.getElementById("settings-alert-quiet-hours-allow")?.addEventListener("change", (e) => {
    const v = String(e.target.value || "high_risk_only").trim().toLowerCase();
    window.PushAlertPrefs.updateFields({ quiet_hours_allow: v });
  });
  syncAlertPrefsUI();
  // Deferred until Settings opens (openSettingsSheet calls PushAlertPrefs.refresh()) to avoid a cold-boot RTT.
  window.PushChannels?.init?.();
  window.MgyBrowserAlerts?.bindSettingsUI?.();

  // --- AI Assist (Smart Translation, Next-Prompt Suggestions & Custom Inference Engine) ---
  let aiAssistState = {
    prefs: {
      titleTranslateEnabled: false,
      titleTranslateLang: "",
      titleTranslateLangName: "",
      chapterTitleTranslateEnabled: false,
      stepPlanTranslateEnabled: false,
      focusTranslateEnabled: false,
      stepDetailTranslateEnabled: false,
      swarmTranslateEnabled: false,
      voiceSummaryTranslateEnabled: false,
      nextPromptEnabled: false,
      postCompactRehydrateEnabled: false,
      postCompactRehydrateScope: "",
      postCompactRehydratePaths: [],
      autoCompactMode: "off",
      autoCompactThresholdPercent: 75,
      autoCompactThresholdTokens: 200000,
      autoCompactSettleSec: 90,
      autoCompactIdleEnabled: false,
      autoCompactIdleMinutes: 15,
      autoCompactIdleMinTokens: 120000,
      engineMode: "openai",
      customBaseUrl: "",
      customModel: "",
      translateEngineMode: "",
      translateCustomBaseUrl: "",
      translateCustomModel: "",
      dictationEngineMode: "",
      dictationBaseUrl: "",
      dictationModel: "",
      dictationLanguage: "",
      dictationPrompt: "",
      dictationRefineEnabled: false,
      dictationRefineEngineMode: "",
      dictationRefineBaseUrl: "",
      dictationRefineModel: "",
      dictationTrailingPunctuation: false,
    },
    engineSchemaVersion: 2,
    modelName: "",
    resolvedLangName: "",
    available: false,
    translateModelName: "",
    translateAvailable: false,
    translateHasCustomApiKey: false,
    translateMaskedApiKey: "",
    translateUsingCustomEngine: false,
    dictationUsingCustomEngine: false,
    dictationAvailable: true,
    dictationHasCustomApiKey: false,
    dictationMaskedApiKey: "",
    dictationDisplayName: "",
    dictationPresets: [],
    dictationRefineAvailable: false,
    dictationRefineHasCustomApiKey: false,
    dictationRefineMaskedApiKey: "",
    dictationRefineDisplayName: "",
    dictationRefinePresets: [],
    rehydrateHookInstalled: false,
    rehydrateProjectsCache: null,
    rehydrateProjectsLoading: false,
    rehydrateProjectsError: false,
    rehydrateScopeFlushing: false,
    rehydrateScopePending: null,
    rehydrateScopeCommitted: null,
    hasCustomApiKey: false,
    maskedApiKey: "",
    savedKeySlots: {},
    providerProfiles: {},
    translateProviderProfiles: {},
    slotProfiles: {},
    usingCustomEngine: false,
    providers: [],
    remoteModels: [],
    remoteModelsSlotKey: "",
    remoteModelsError: "",
    isFetchingModels: false,
    fetchModelsController: null,
    engineDraft: {
      draftVersion: 0,
      target: "assist", // "assist" | "translate"
      mode: "openai",
      baseUrl: "",
      model: "",
      protocol: "",
      appId: "",
      apiKey: "",
      dirty: false,
      showKey: false,
      busy: false,
      feedbackOk: null,
      feedbackMsg: "",
      feedbackLatencyMs: 0,
    },
    dictationDraft: {
      draftVersion: 0,
      mode: "builtin", // "builtin" | "openai_stt"
      baseUrl: "",
      model: "",
      language: "",
      prompt: "",
      apiKey: "",
      refineEnabled: false,
      refineMode: "", // "" (inherit) | "custom"
      refineBaseUrl: "https://api.deepseek.com/v1",
      refineModel: "deepseek-chat",
      refineApiKey: "",
      showRefineKey: false,
      dirty: false,
      showKey: false,
      busy: false,
      feedbackOk: null,
      feedbackMsg: "",
      feedbackLatencyMs: 0,
    },
  };

  // --- On-demand Step & Thinking Translation (bounded LRU cache + split sealed/tail scheduler) ---
  const STEP_DETAIL_CACHE_MAX = 1200;
  const STEP_DETAIL_CHUNK_MAX_ITEMS = 12;
  const STEP_DETAIL_CHUNK_MAX_CHARS = 6500;
  const STEP_DETAIL_FAIL_BACKOFF_MS = 5 * 60 * 1000;
  const stepDetailCache = new Map();
  const stepDetailFailedUntil = new Map(); // cacheKey -> epoch ms
  const stepDetailInFlightPromises = new Map(); // cacheKey -> Promise<void>
  const stepDetailShowOriginal = new Map(); // blockKey -> bool
  const stepDetailInFlightSealed = new Set(); // cacheKey
  const stepDetailTailTimers = new Map(); // blockKey -> timerId
  const stepDetailActiveOps = new Map(); // blockKey -> count
  let stepDetailTitleDebounceTimer = 0;

  function normalizeStepDetailCacheKindWeb(kind) {
    const clean = String(kind || "").trim().toLowerCase();
    switch (clean) {
      case "":
      case "detail":
      case "prose":
      case "manual_reply":
      case "tool_title":
      case "thought":
      case "artifact":
      case "focus":
      case "subagent":
      case "task":
      case "title":
      case "side_question_title":
        return "text";
      default:
        return clean;
    }
  }

  function stepDetailHashKey(kind, lang, rawText) {
    const s = String(rawText || "").trim();
    let h1 = 0x811c9dc5;
    let h2 = 0x9e3779b1;
    for (let i = 0; i < s.length; i++) {
      const ch = s.charCodeAt(i);
      h1 ^= ch;
      h1 = Math.imul(h1, 0x01000193) >>> 0;
      h2 ^= (ch + (i & 255));
      h2 = Math.imul(h2, 0x85ebca6b) >>> 0;
    }
    return `${normalizeStepDetailCacheKindWeb(kind)}|${String(lang || "").toLowerCase()}|${s.length.toString(36)}|${h1.toString(16)}_${h2.toString(16)}`;
  }

  function stepDetailCacheGet(kind, lang, rawText) {
    const key = stepDetailHashKey(kind, lang, rawText);
    if (!stepDetailCache.has(key)) return null;
    const val = stepDetailCache.get(key);
    stepDetailCache.delete(key);
    stepDetailCache.set(key, val);
    return val;
  }

  function stepDetailCacheSet(key, val) {
    if (stepDetailCache.has(key)) stepDetailCache.delete(key);
    stepDetailCache.set(key, val);
    if (stepDetailCache.size > STEP_DETAIL_CACHE_MAX) {
      let drop = 80;
      for (const k of stepDetailCache.keys()) {
        stepDetailCache.delete(k);
        if (--drop <= 0) break;
      }
    }
  }

  function looksLikeBareCodeTokenWeb(t) {
    if (/\s/.test(t)) return false;
    const lower = t.toLowerCase();
    if (lower.startsWith("http://") || lower.startsWith("https://") || lower.startsWith("file://")) return true;
    if (t.startsWith("/") || t.includes("/Users/") || t.includes("/home/") || t.includes("C:\\")) return true;
    if (/[_./\\:+\-=()[\]{}<>@#$%^&*~]/.test(t)) return true;
    let hasLower = false;
    let hasInternalUpper = false;
    for (let i = 0; i < t.length; i++) {
      const c = t.charCodeAt(i);
      if (c >= 97 && c <= 122) hasLower = true;
      else if (i > 0 && c >= 65 && c <= 90) hasInternalUpper = true;
    }
    return hasLower && hasInternalUpper;
  }

  function stripNonProseTokensWeb(raw) {
    return String(raw || "")
      .replace(/```[\s\S]*?```/g, " ")
      .replace(/`[^`]*`/g, " ")
      .replace(/\]\((?:https?:|file:|\/)[^)\s]*\)/gi, "]")
      .replace(/\b(?:https?|file):\/\/[^\s<>)"']+/gi, " ")
      .replace(/(?:^|[\s(])(?:\/[\w.+\-]+){2,}/g, " ")
      .replace(/\b[\w.+\-]+\.(?:tsx?|jsx?|go|swift|py|rs|md|json|ya?ml|css|scss|html|sh|sql|proto|pb|xcstrings|toml|lock|mjs|cjs|vue|svelte|kt|java|c|cpp|h|hpp)\b/gi, " ")
      .replace(/(?:^|\s)@[a-zA-Z0-9_.-]+/g, " ")
      .replace(/\b(?:[a-z]+[A-Z]\w*|\w+_\w+)\b/g, " ")
      .trim();
  }

  function needsStepDetailTranslationWeb(raw) {
    const dev = resolveWebTitleTargetLanguage();
    if (dev.isEnglish) return false;
    const t = String(raw || "").trim();
    if (!t) return false;
    if ((t.startsWith("{") && t.endsWith("}")) || (t.startsWith("[") && t.endsWith("]"))) return false;
    if (looksLikeBareCodeTokenWeb(t)) return false;

    const prose = stripNonProseTokensWeb(t);
    if (!prose) return false;

    let han = 0, kana = 0, hangul = 0, latin = 0, cyrillic = 0, thai = 0, arabic = 0, hebrew = 0;
    for (let i = 0; i < prose.length; i++) {
      const v = prose.charCodeAt(i);
      if ((v >= 0x4E00 && v <= 0x9FFF) || (v >= 0x3400 && v <= 0x4DBF)) han++;
      else if ((v >= 0x3040 && v <= 0x30FF) || (v >= 0x31F0 && v <= 0x31FF)) kana++;
      else if ((v >= 0xAC00 && v <= 0xD7AF) || (v >= 0x1100 && v <= 0x11FF)) hangul++;
      else if ((v >= 0x41 && v <= 0x5A) || (v >= 0x61 && v <= 0x7A)) latin++;
      else if (v >= 0x0400 && v <= 0x04FF) cyrillic++;
      else if (v >= 0x0E00 && v <= 0x0E7F) thai++;
      else if (v >= 0x0600 && v <= 0x06FF) arabic++;
      else if (v >= 0x0590 && v <= 0x05FF) hebrew++;
    }
    const otherForeign = arabic + hebrew;
    if (dev.kind === "zh-Hans" || dev.kind === "zh-Hant") {
      if (kana >= 2 || hangul >= 2 || cyrillic >= 3 || thai >= 3 || otherForeign >= 3) return true;
      if (han > 0 && han * 3 >= (han + latin)) return false;
      return latin >= 4;
    }
    if (dev.kind === "ja") {
      if (hangul >= 2 || cyrillic >= 3 || thai >= 3 || otherForeign >= 3) return true;
      if (kana >= 2 && (kana + han) * 3 >= (kana + han + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (dev.kind === "ko") {
      if (kana >= 2 || cyrillic >= 3 || thai >= 3 || otherForeign >= 3) return true;
      if (hangul >= 2 && hangul * 3 >= (hangul + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (dev.kind === "ru" || dev.kind === "uk") {
      if (kana >= 2 || hangul >= 2 || thai >= 3 || otherForeign >= 3) return true;
      if (cyrillic >= 2 && cyrillic * 3 >= (cyrillic + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (dev.kind === "th") {
      if (kana >= 2 || hangul >= 2 || cyrillic >= 3 || otherForeign >= 3) return true;
      if (thai >= 2 && thai * 3 >= (thai + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (dev.kind === "ar") {
      if (kana >= 2 || hangul >= 2 || cyrillic >= 3 || thai >= 3 || hebrew >= 3) return true;
      if (arabic >= 2 && arabic * 3 >= (arabic + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (dev.kind === "he") {
      if (kana >= 2 || hangul >= 2 || cyrillic >= 3 || thai >= 3 || arabic >= 3) return true;
      if (hebrew >= 2 && hebrew * 3 >= (hebrew + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    return latin >= 4 || han >= 2 || kana >= 2 || hangul >= 2 || cyrillic >= 3 || thai >= 3 || otherForeign >= 3;
  }

  function isLiveStatusTranslateActiveWeb() {
    const dev = resolveWebTitleTargetLanguage();
    return !dev.isEnglish && Boolean(aiAssistState.translateAvailable) && Boolean(aiAssistState.prefs.focusTranslateEnabled || aiAssistState.prefs.stepPlanTranslateEnabled);
  }

  function isStepDetailTranslateActiveWeb() {
    const dev = resolveWebTitleTargetLanguage();
    return !dev.isEnglish && Boolean(aiAssistState.translateAvailable) && Boolean(aiAssistState.prefs.stepDetailTranslateEnabled);
  }

  function isSubagentTranslateActiveWeb() {
    const dev = resolveWebTitleTargetLanguage();
    return !dev.isEnglish && Boolean(aiAssistState.translateAvailable) && Boolean(aiAssistState.prefs.stepDetailTranslateEnabled || aiAssistState.prefs.focusTranslateEnabled || aiAssistState.prefs.stepPlanTranslateEnabled);
  }

  function isSwarmTranslateActiveWeb() {
    const dev = resolveWebTitleTargetLanguage();
    return !dev.isEnglish && Boolean(aiAssistState.translateAvailable) && Boolean(aiAssistState.prefs.swarmTranslateEnabled);
  }

  function isVoiceSummaryTranslateActiveWeb() {
    const dev = resolveWebTitleTargetLanguage();
    return !dev.isEnglish && Boolean(aiAssistState.translateAvailable) && Boolean(aiAssistState.prefs.voiceSummaryTranslateEnabled);
  }

  function isManualTranslateAvailableWeb() {
    const dev = resolveWebTitleTargetLanguage();
    return !dev.isEnglish && Boolean(aiAssistState.translateAvailable);
  }

  const manualAgentReplyCache = new Map();
  const MANUAL_AGENT_REPLY_CACHE_MAX = 100;

  window.clearInitMemoryCaches = function clearInitMemoryCaches() {
    stepDetailCache.clear();
    stepDetailFailedUntil.clear();
    stepDetailInFlightPromises.clear();
    stepDetailShowOriginal.clear();
    stepDetailInFlightSealed.clear();
    for (const timerId of stepDetailTailTimers.values()) {
      clearTimeout(timerId);
    }
    stepDetailTailTimers.clear();
    stepDetailActiveOps.clear();
    manualAgentReplyCache.clear();
  };

  function manualReplyCacheKeyWeb(msgId, lang, raw) {
    return `${String(msgId || "")}|${String(lang || "").toLowerCase()}|${stepDetailHashKey("manual_reply", lang, raw)}`;
  }

  function splitMarkdownPrefixAndCoreWeb(line) {
    let idx = 0;
    const len = line.length;
    const consumeSpaces = () => {
      while (idx < len && (line[idx] === " " || line[idx] === "\t")) idx++;
    };
    consumeSpaces();
    while (idx < len && line[idx] === ">") {
      idx++;
      consumeSpaces();
    }
    let hashEnd = idx;
    let hashCount = 0;
    while (hashEnd < len && line[hashEnd] === "#" && hashCount < 6) {
      hashEnd++;
      hashCount++;
    }
    if (hashCount > 0 && hashEnd < len && (line[hashEnd] === " " || line[hashEnd] === "\t")) {
      idx = hashEnd;
      consumeSpaces();
      return [line.slice(0, idx), line.slice(idx)];
    }
    if (idx < len && (line[idx] === "-" || line[idx] === "*" || line[idx] === "+")) {
      const next = idx + 1;
      if (next < len && (line[next] === " " || line[next] === "\t")) {
        idx = next;
        consumeSpaces();
        const rem = line.slice(idx);
        if (rem.startsWith("[ ] ") || rem.startsWith("[x] ") || rem.startsWith("[X] ")) {
          idx += 4;
          consumeSpaces();
        }
        return [line.slice(0, idx), line.slice(idx)];
      }
    }
    let numEnd = idx;
    let digits = 0;
    while (numEnd < len && line[numEnd] >= "0" && line[numEnd] <= "9" && digits < 6) {
      numEnd++;
      digits++;
    }
    if (digits > 0 && numEnd < len && (line[numEnd] === "." || line[numEnd] === ")")) {
      const after = numEnd + 1;
      if (after < len && (line[after] === " " || line[after] === "\t")) {
        idx = after;
        consumeSpaces();
        return [line.slice(0, idx), line.slice(idx)];
      }
    }
    return [line.slice(0, idx), line.slice(idx)];
  }

  function buildMarkdownLinePlansWeb(markdown) {
    const rawLines = String(markdown || "").split("\n");
    const plans = [];
    const items = [];
    let inFence = false;
    let activeFence = "";
    for (let i = 0; i < rawLines.length; i++) {
      const line = rawLines[i];
      const trimmed = line.trim();
      if (trimmed.startsWith("```") || trimmed.startsWith("~~~")) {
        const marker = trimmed.startsWith("```") ? "```" : "~~~";
        if (!inFence) {
          inFence = true;
          activeFence = marker;
        } else if (trimmed.startsWith(activeFence)) {
          inFence = false;
          activeFence = "";
        }
        plans.push({ type: "pass", line });
        continue;
      }
      if (inFence || !trimmed || /^[-*_ ]{3,}$/.test(trimmed) || (trimmed.startsWith("![") && trimmed.endsWith(")")) || (trimmed.startsWith("|") && trimmed.endsWith("|") && trimmed.length >= 3)) {
        plans.push({ type: "pass", line });
        continue;
      }
      const [prefix, core] = splitMarkdownPrefixAndCoreWeb(line);
      const cleanCore = core.trim();
      if (cleanCore && needsStepDetailTranslationWeb(cleanCore)) {
        const id = `ln_${i}`;
        plans.push({ type: "prose", prefix, id, original: line });
        items.push({ id, kind: "manual_reply", text: cleanCore });
      } else {
        plans.push({ type: "pass", line });
      }
    }
    return { plans, items };
  }

  function assembleMarkdownPlansWeb(plans, resolved) {
    let anyApplied = false;
    const out = plans.map((p) => {
      if (p.type === "prose") {
        const tr = String(resolved[p.id] || "").trim();
        if (tr) {
          anyApplied = true;
          return p.prefix + tr;
        }
        return p.original;
      }
      return p.line;
    });
    return anyApplied ? out.join("\n") : null;
  }

  function getCachedManualAgentReplyWeb(msgId, raw) {
    if (!raw || !isManualTranslateAvailableWeb()) return null;
    const lang = resolveWebTitleTargetLanguage().bcp47;
    const key = manualReplyCacheKeyWeb(msgId, lang, raw);
    return manualAgentReplyCache.get(key) || null;
  }

  async function translateAgentReplyManuallyWeb(raw, msgId, cascadeId) {
    if (!raw || !isManualTranslateAvailableWeb()) return null;
    const lang = resolveWebTitleTargetLanguage().bcp47;
    const key = manualReplyCacheKeyWeb(msgId, lang, raw);
    if (manualAgentReplyCache.has(key)) {
      return manualAgentReplyCache.get(key);
    }
    const { plans, items } = buildMarkdownLinePlansWeb(raw);
    if (!items.length) return null;
    const resolved = {};
    const chunks = [];
    let cur = [];
    let curChars = 0;
    for (const u of items) {
      if (cur.length > 0 && (cur.length >= STEP_DETAIL_CHUNK_MAX_ITEMS || curChars + u.text.length > STEP_DETAIL_CHUNK_MAX_CHARS)) {
        chunks.push(cur);
        cur = [];
        curChars = 0;
      }
      cur.push(u);
      curChars += u.text.length;
    }
    if (cur.length > 0) chunks.push(cur);

    for (const chunk of chunks) {
      if (!isManualTranslateAvailableWeb()) break;
      try {
        const resp = await fetch("/gateway/ai-assist/translate", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            items: chunk,
            targetLang: lang,
            force: false,
            client: "web",
            sourceModule: "web.agent_reply_manual",
            cascadeId: cascadeId || "",
          }),
        });
        if (!resp || !resp.ok) continue;
        const data = await resp.json();
        const map = data?.translations || {};
        for (const [id, tr] of Object.entries(map)) {
          const cleanTr = String(tr || "").trim();
          if (cleanTr) resolved[id] = cleanTr;
        }
      } catch (_) {}
    }
    const assembled = assembleMarkdownPlansWeb(plans, resolved);
    if (assembled) {
      if (manualAgentReplyCache.has(key)) manualAgentReplyCache.delete(key);
      manualAgentReplyCache.set(key, assembled);
      if (manualAgentReplyCache.size > MANUAL_AGENT_REPLY_CACHE_MAX) {
        const oldest = manualAgentReplyCache.keys().next().value;
        manualAgentReplyCache.delete(oldest);
      }
    }
    return assembled;
  }

  function splitParagraphsWeb(raw) {
    return String(raw || "").split(/\n\n+/).map((s) => s.trim()).filter(Boolean);
  }

  function stepDetailP4(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms) {
    return window.I18n?.pick
      ? window.I18n.pick(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms)
      : (window.I18n?.isZhHant?.() ? zhHant : (window.I18n?.isZhHans?.() ? zhHans : (window.I18n?.isJa?.() ? ja : (window.I18n?.isTr?.() ? (tr || en) : (window.I18n?.isVi?.() ? (vi || en) : (window.I18n?.isKo?.() ? (ko || en) : (window.I18n?.isPtBR?.() ? (ptBR || en) : (window.I18n?.isRu?.() ? (ru || en) : (window.I18n?.isEs?.() ? (es || en) : (window.I18n?.isDe?.() ? (de || en) : (window.I18n?.isFr?.() ? (fr || en) : (window.I18n?.isId?.() ? (id || en) : (window.I18n?.isTh?.() ? (th || en) : (window.I18n?.isIt?.() ? (it || en) : (window.I18n?.isPl?.() ? (pl || en) : (window.I18n?.isAr?.() ? (ar || en) : (window.I18n?.isUk?.() ? (uk || en) : (window.I18n?.isHe?.() ? (he || en) : (window.I18n?.isMs?.() ? (ms || en) : en)))))))))))))))))));
  }

  function buildStepTrPillInnerHtml(isLoading, hasTr, showOrig) {
    if (isLoading) {
      return `<span class="step-tr-spin" aria-hidden="true"></span><span>${stepDetailP4("翻译中", "翻譯中", "Translating", "翻訳中", "Çevriliyor", "Đang dịch", "번역 중", "Traduzindo", "Перевод…", "Traduciendo", "Übersetzt…", "Traduction…", "Menerjemahkan", "กำลังแปล", "Traduzione…", "Tłumaczenie…", "جارٍ الترجمة…", "Переклад…", "מתרגם…", "Menterjemah…")}</span>`;
    }
    const label = hasTr
      ? (showOrig ? stepDetailP4("看译文", "看譯文", "Translated", "翻訳を見る", "Çeviri", "Xem bản dịch", "번역 보기", "Traduzido", "Перевод", "Traducido", "Übersetzt", "Traduit", "Terjemahan", "คำแปล", "Tradotto", "Przetłumaczone", "مترجم", "Переклад", "מתורגם", "Terjemahan") : stepDetailP4("原文", "原文", "Original", "原文", "Orijinal", "Bản gốc", "원문", "Original", "Оригинал", "Original", "Original", "Original", "Asli", "ต้นฉบับ", "Originale", "Oryginał", "الأصلي", "Оригінал", "מקור", "Asal"))
      : stepDetailP4("翻译", "翻譯", "Translate", "翻訳", "Çevir", "Dịch", "번역", "Traduzir", "Перевести", "Traducir", "Übersetzen", "Traduire", "Terjemahkan", "แปล", "Traduci", "Przetłumacz", "ترجمة", "Перекласти", "תרגום", "Terjemah");
    return `<svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m5 8 6 6"/><path d="m4 14 6-6 2-3"/><path d="M2 5h12"/><path d="M7 2h1"/><path d="m22 22-5-10-5 10"/><path d="M14 18h6"/></svg><span>${label}</span>`;
  }

  function renderTranslatedParagraphsWeb(kind, rawText, blockKey) {
    const raw = String(rawText || "");
    if (!isStepDetailTranslateActiveWeb()) {
      return { text: raw, hasTr: false, showingTr: false };
    }
    const lang = resolveWebTitleTargetLanguage().bcp47;
    const parts = splitParagraphsWeb(raw);
    if (parts.length === 0) return { text: raw, hasTr: false, showingTr: false };
    const showOrig = Boolean(stepDetailShowOriginal.get(blockKey));
    let anyTr = false;
    const mapped = parts.map((p) => {
      const tr = stepDetailCacheGet(kind, lang, p);
      if (tr) {
        anyTr = true;
        return tr;
      }
      return p;
    });
    if (!anyTr) return { text: raw, hasTr: false, showingTr: false };
    if (showOrig) return { text: raw, hasTr: true, showingTr: false };
    return { text: mapped.join("\n\n"), hasTr: true, showingTr: true };
  }

  async function translateStepDetailsOnDemandWeb(items, force = false, options = null) {
    const allowSubagentGate = Boolean(options && options.allowSubagentGate);
    const gateActive = () => (allowSubagentGate ? isSubagentTranslateActiveWeb() : isStepDetailTranslateActiveWeb());
    if (!gateActive() || !Array.isArray(items) || items.length === 0) return {};
    const lang = resolveWebTitleTargetLanguage().bcp47;
    const now = Date.now();
    const resolved = {};
    const uncached = [];
    const awaiting = [];
    const seenKeys = new Map(); // cacheKey -> first uncached entry (to dedup within one call)

    for (const entry of items) {
      const clean = String(entry?.text || "").trim();
      if (!needsStepDetailTranslationWeb(clean)) continue;
      const cKey = stepDetailHashKey(entry.kind, lang, clean);
      const hit = stepDetailCache.get(cKey);
      if (hit) {
        resolved[entry.id] = hit;
        continue;
      }
      if (!force) {
        const failUntil = stepDetailFailedUntil.get(cKey) || 0;
        if (now < failUntil) continue;
        const inflight = stepDetailInFlightPromises.get(cKey);
        if (inflight) {
          awaiting.push({ id: entry.id, cacheKey: cKey, promise: inflight });
          continue;
        }
      }
      if (seenKeys.has(cKey)) {
        seenKeys.get(cKey).extraIds.push(entry.id);
        continue;
      }
      const itemRec = { id: entry.id, extraIds: [], kind: entry.kind, text: clean, cacheKey: cKey };
      seenKeys.set(cKey, itemRec);
      uncached.push(itemRec);
    }

    if (uncached.length > 0) {
      const deferredResolvers = new Map();
      for (const u of uncached) {
        let done;
        const p = new Promise((res) => { done = res; });
        stepDetailInFlightPromises.set(u.cacheKey, p);
        deferredResolvers.set(u.cacheKey, done);
      }

      const chunks = [];
      let cur = [];
      let curChars = 0;
      for (const u of uncached) {
        if (cur.length > 0 && (cur.length >= STEP_DETAIL_CHUNK_MAX_ITEMS || curChars + u.text.length > STEP_DETAIL_CHUNK_MAX_CHARS)) {
          chunks.push(cur);
          cur = [];
          curChars = 0;
        }
        cur.push(u);
        curChars += u.text.length;
      }
      if (cur.length > 0) chunks.push(cur);

      try {
        for (const chunk of chunks) {
          if (!gateActive()) break;
          const recById = new Map();
          const reqItems = chunk.map((u) => {
            recById.set(u.id, u);
            return { id: u.id, kind: u.kind, text: u.text };
          });
          let okMap = null;
          try {
            const payload = { items: reqItems, targetLang: lang, force: Boolean(force) };
            if (options && options.sourceModule) {
              payload.client = "web";
              payload.sourceModule = options.sourceModule;
            }
            if (options && options.cascadeId) {
              payload.cascadeId = options.cascadeId;
            }
            const resp = await fetch("/gateway/ai-assist/translate", {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify(payload),
            });
            if (resp && resp.ok) {
              const data = await resp.json();
              okMap = data?.translations || {};
            }
          } catch (_) {}

          const failExp = Date.now() + STEP_DETAIL_FAIL_BACKOFF_MS;
          for (const u of chunk) {
            const tr = okMap ? String(okMap[u.id] || "").trim() : "";
            if (tr) {
              resolved[u.id] = tr;
              for (const eid of u.extraIds) resolved[eid] = tr;
              stepDetailCacheSet(u.cacheKey, tr);
              stepDetailFailedUntil.delete(u.cacheKey);
            } else {
              stepDetailFailedUntil.set(u.cacheKey, failExp);
            }
          }
        }
      } finally {
        for (const [cKey, done] of deferredResolvers.entries()) {
          stepDetailInFlightPromises.delete(cKey);
          try { done(); } catch (_) {}
        }
        if (stepDetailFailedUntil.size > 600) {
          const ts = Date.now();
          for (const [fk, exp] of stepDetailFailedUntil.entries()) {
            if (exp <= ts) stepDetailFailedUntil.delete(fk);
          }
        }
      }
    }

    if (awaiting.length > 0) {
      await Promise.all(awaiting.map((a) => a.promise.catch(() => {})));
      for (const a of awaiting) {
        const tr = stepDetailCache.get(a.cacheKey);
        if (tr) resolved[a.id] = tr;
      }
    }
    return resolved;
  }

  function isDetailsVisiblyExpandedWeb(detailsEl) {
    if (!detailsEl || !detailsEl.open) return false;
    let parent = detailsEl.parentElement?.closest("details");
    while (parent) {
      if (!parent.open) return false;
      parent = parent.parentElement?.closest("details");
    }
    return true;
  }

  function updateStepDetailBlockVisualWeb(detailsEl) {
    if (!detailsEl) return;
    const active = isStepDetailTranslateActiveWeb();
    const isThink = detailsEl.classList.contains("desktop-thinking-row");
    const kind = isThink ? "thought" : "tool_body";
    const blockKey = detailsEl.getAttribute("data-tr-key") || detailsEl.getAttribute("data-step-key") || "";
    const bodyEl = isThink
      ? detailsEl.querySelector(":scope > .desktop-thinking-body")
      : detailsEl.querySelector(":scope > .desktop-step-detail-body .desktop-step-markdown");
    if (!bodyEl) return;
    const raw = window.getStepMarkdownRaw?.(bodyEl) ?? bodyEl.dataset.rawText ?? bodyEl.textContent ?? "";
    if (bodyEl.dataset.rawText === undefined && !bodyEl.getAttribute("data-lazy-md-key")) bodyEl.dataset.rawText = raw;

    const pillHost = isThink
      ? detailsEl.querySelector(":scope > summary.desktop-step-summary")
      : detailsEl.querySelector(":scope > .desktop-step-detail-body");
    let pill = detailsEl.querySelector(isThink ? ":scope > summary .step-tr-pill" : ":scope > .desktop-step-detail-body > .step-tr-bar .step-tr-pill");

    const renderStepBody = (nextText) => {
      if (bodyEl.dataset.renderedText === nextText) return;
      bodyEl.dataset.renderedText = nextText;
      bodyEl.innerHTML = typeof renderMarkdown === "function" ? renderMarkdown(nextText) : escapeHtml(nextText);
      if (typeof window.ensureKatexLoaded === "function" &&
          !(window.katex && typeof window.katex.renderToString === "function") &&
          bodyEl.querySelector(".math-display-block:not(.katex-rendered), .math-inline:not(.katex-inline)")) {
        window.ensureKatexLoaded();
      }
    };

    if (!active || !needsStepDetailTranslationWeb(raw)) {
      renderStepBody(raw);
      bodyEl.classList.remove("is-translated");
      if (isThink) {
        pill?.remove();
      } else {
        detailsEl.querySelector(":scope > .desktop-step-detail-body > .step-tr-bar")?.remove();
      }
      return;
    }

    const { text: renderedText, hasTr, showingTr } = renderTranslatedParagraphsWeb(kind, raw, blockKey);
    renderStepBody(renderedText);
    bodyEl.classList.toggle("is-translated", showingTr);

    const isLoading = (stepDetailActiveOps.get(blockKey) || 0) > 0;
    const showOrig = Boolean(stepDetailShowOriginal.get(blockKey));
    if (!pill && pillHost) {
      pill = document.createElement("button");
      pill.type = "button";
      pill.className = "step-tr-pill";
      pill.setAttribute("data-action", "toggle-step-tr");
      pill.setAttribute("data-tr-kind", kind);
      pill.setAttribute("data-tr-key", blockKey);
      if (isThink) {
        pillHost.appendChild(pill);
      } else {
        const bar = document.createElement("div");
        bar.className = "step-tr-bar";
        bar.appendChild(pill);
        bodyEl.parentElement?.insertBefore(bar, bodyEl);
      }
    }
    if (pill) {
      pill.classList.toggle("is-active", showingTr);
      pill.innerHTML = buildStepTrPillInnerHtml(isLoading, hasTr, showOrig);
    }
  }

