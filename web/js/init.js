// --- Initialization ---

function initApp() {
  if (window.I18n) {
    window.I18n.translateDOM(document);
  }

  // Initialize Image Viewer Modal
  ImageViewerManager.init();

  // === Security: Event delegation for dynamic UI actions (replaces inline onclick) ===
  document.addEventListener("click", function(e) {
    // 1. Click on thumbnail card anywhere opens the lightbox
    const thumbCard = e.target.closest(".image-thumb-card");
    if (thumbCard) {
      const origUrl = thumbCard.dataset.originalUrl;
      const thumbUrl = thumbCard.dataset.thumbUrl;
      const fallbackUrl = thumbCard.dataset.fallbackUrl;
      const title = thumbCard.dataset.title;
      if (origUrl) {
        ImageViewerManager.open(origUrl, title, thumbUrl, fallbackUrl);
      }
      return;
    }

    const btn = e.target.closest("[data-action]");
    if (!btn) return;
    const action = btn.dataset.action;
    if (action === "open-image") {
      const img = btn.tagName === "IMG" ? btn : btn.querySelector("img");
      if (img && img.src) {
        ImageViewerManager.open(img.src, "上传图片", img.src);
      }
    } else if (action === "open-lightbox") {
      if (btn.tagName === "A") e.preventDefault();
      const origUrl = btn.dataset.originalUrl;
      const thumbUrl = btn.dataset.thumbUrl;
      const fallbackUrl = btn.dataset.fallbackUrl;
      const title = btn.dataset.title;
      if (origUrl) {
        ImageViewerManager.open(origUrl, title, thumbUrl, fallbackUrl);
      }
    } else if (action === "open-attachment-file") {
      const uri = btn.dataset.uri;
      const name = btn.dataset.name || "";
      if (uri) {
        if (typeof isWeChatChatArchiveName === "function" && isWeChatChatArchiveName(name) && typeof WeChatArchiveModal !== "undefined") {
          WeChatArchiveModal.open(uri, name);
        } else if (typeof resolveMediaRawUrl === "function") {
          window.open(resolveMediaRawUrl(uri), "_blank", "noopener");
        }
      }
    } else if (action === "stop-task") {
      e.stopPropagation();
      RunningTasksManager.stopTask(Number(btn.dataset.step) || 0, btn.dataset.id);
    } else if (action === "install-plugin") {
      const pluginId = btn.dataset.pluginId || btn.closest(".plugin-card-view")?.dataset.pluginId;
      if (pluginId && typeof window.installPluginFromCard === "function") {
        window.installPluginFromCard(pluginId);
      }
    } else if (action === "remove-pending-image") {
      if (btn.dataset.id && typeof removePendingImage === "function") {
        removePendingImage(btn.dataset.id);
      }
    } else if (action === "remove-pending-attachment") {
      if (btn.dataset.id && typeof removePendingAttachment === "function") {
        removePendingAttachment(btn.dataset.id);
      }
    } else if (action === "queue-send") {
      LocalQueueManager.sendNow(btn.dataset.id);
    } else if (action === "queue-edit") {
      LocalQueueManager.edit(btn.dataset.id);
    } else if (action === "queue-remove") {
      LocalQueueManager.remove(btn.dataset.id);
    }
  });

  if ("serviceWorker" in navigator) {
    navigator.serviceWorker.register("/sw.js").then((reg) => {
      reg.update().catch(() => {});
    }).catch(() => {});
  }

  window.addEventListener("hashchange", renderRoute);

  // The status pill / upstream port live in the settings sheet, so only poll while it is open
  // (openSettingsSheet refreshes it immediately).
  const isSettingsOpen = () => {
    const sheet = document.getElementById("sheet-settings");
    return !!sheet && !sheet.classList.contains("hidden");
  };
  setInterval(() => {
    if (document.visibilityState === "visible" && isSettingsOpen()) {
      checkGatewayStatus();
    }
  }, 6000);

  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") {
      if (isSettingsOpen()) checkGatewayStatus();
      if (activeCascadeId) {
        if (!activeWs || activeWs.readyState !== WebSocket.OPEN) {
          connectStreamWs(activeCascadeId);
        }
      }
      if (typeof fetchCockpitQuotas === "function") {
        fetchCockpitQuotas();
      }
    }
  });

  // Navigation & Sheets
  document.getElementById("btn-back")?.addEventListener("click", () => {
    triggerHaptic("selection");
    navigateTo(SubagentManager.backHash());
  });
  const btnNewEl = document.getElementById("btn-new");
  if (btnNewEl) {
    let newBtnLpTimer = null;
    let newBtnLpFired = false;
    let newBtnStartX = 0;
    let newBtnStartY = 0;

    const triggerDirectPureChat = () => {
      if (typeof triggerHaptic === "function") triggerHaptic("medium");
      if (typeof startDraftSession === "function") {
        startDraftSession({ isPure: true, name: "新对话", path: "", uri: "", rawId: "outside-of-project" });
      }
    };

    btnNewEl.title = typeof t === "function" ? t("轻点新建会话，长按或右键直达纯对话") : "轻点新建会话，长按或右键直达纯对话";
    btnNewEl.addEventListener("pointerdown", (e) => {
      if (e.button && e.button !== 0) return;
      newBtnLpFired = false;
      newBtnStartX = e.clientX;
      newBtnStartY = e.clientY;
      clearTimeout(newBtnLpTimer);
      newBtnLpTimer = setTimeout(() => {
        newBtnLpFired = true;
        triggerDirectPureChat();
      }, 380);
    });
    btnNewEl.addEventListener("pointermove", (e) => {
      if (!newBtnLpTimer) return;
      if (Math.hypot(e.clientX - newBtnStartX, e.clientY - newBtnStartY) > 10) {
        clearTimeout(newBtnLpTimer);
        newBtnLpTimer = null;
      }
    });
    const clearNewBtnLp = () => {
      if (newBtnLpTimer) {
        clearTimeout(newBtnLpTimer);
        newBtnLpTimer = null;
      }
    };
    btnNewEl.addEventListener("pointerup", clearNewBtnLp);
    btnNewEl.addEventListener("pointercancel", clearNewBtnLp);
    btnNewEl.addEventListener("pointerleave", clearNewBtnLp);
    btnNewEl.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      clearNewBtnLp();
      triggerDirectPureChat();
    });
    btnNewEl.addEventListener("click", (e) => {
      if (newBtnLpFired) {
        newBtnLpFired = false;
        e.preventDefault();
        e.stopPropagation();
        return;
      }
      openNewSheet();
    });
  }
  const settingsBtnEl = document.getElementById("btn-settings");
  if (settingsBtnEl) {
    let settingsLpTimer = null;
    let settingsLpFired = false;
    let settingsStartX = 0;
    let settingsStartY = 0;
    const ensureSettingsSortMenu = () => {
      let menu = document.getElementById("mgy-settings-sort-menu");
      if (!menu) {
        menu = document.createElement("div");
        menu.id = "mgy-settings-sort-menu";
        menu.className = "p3-popover-menu hidden";
        document.body.appendChild(menu);
        document.addEventListener("click", (ev) => {
          if (!menu.classList.contains("hidden") && !ev.target.closest("#mgy-settings-sort-menu") && !ev.target.closest("#btn-settings")) {
            menu.classList.add("hidden");
          }
        });
      }
      return menu;
    };
    const openSettingsSortMenu = () => {
      window.MgyDiscoveryTips?.dismiss?.();
      const menu = ensureSettingsSortMenu();
      const cur = typeof getConversationSortOrder === "function" ? getConversationSortOrder() : "recent";
      const tr = (s) => (typeof t === "function" ? t(s) : s);
      const rect = settingsBtnEl.getBoundingClientRect();
      menu.innerHTML = `
        <div class="p3-pop-title">${escapeHtml(tr("会话排序"))}</div>
        <button type="button" class="p3-pop-item ${cur === "recent" ? "active" : ""}" data-sort-order="recent">
          <div class="p3-pop-label">${escapeHtml(tr("最近活跃"))}${cur === "recent" ? " ✓" : ""}</div>
        </button>
        <button type="button" class="p3-pop-item ${cur === "created" ? "active" : ""}" data-sort-order="created">
          <div class="p3-pop-label">${escapeHtml(tr("创建时间"))}${cur === "created" ? " ✓" : ""}</div>
        </button>
        <div style="height:0.5px;background:var(--ios-separator,rgba(128,128,128,0.28));margin:4px 8px;"></div>
        <button type="button" class="p3-pop-item" data-open-settings="1">
          <div class="p3-pop-label">${escapeHtml(tr("打开设置"))}</div>
        </button>
      `;
      menu.style.left = `${Math.max(12, rect.left)}px`;
      menu.style.right = "auto";
      menu.style.top = `${Math.min(rect.bottom + 8, window.innerHeight - 190)}px`;
      menu.classList.remove("hidden");
      menu.querySelectorAll("[data-sort-order]").forEach((el) => {
        el.onclick = () => {
          menu.classList.add("hidden");
          triggerHaptic("light");
          window.setConversationSortOrder?.(el.getAttribute("data-sort-order"));
        };
      });
      const openBtn = menu.querySelector("[data-open-settings]");
      if (openBtn) {
        openBtn.onclick = () => {
          menu.classList.add("hidden");
          openSettingsSheet();
        };
      }
    };
    const clearSettingsLp = () => {
      if (settingsLpTimer) {
        clearTimeout(settingsLpTimer);
        settingsLpTimer = null;
      }
    };
    settingsBtnEl.addEventListener("pointerdown", (e) => {
      if (e.button === 2) return;
      settingsLpFired = false;
      settingsStartX = e.clientX;
      settingsStartY = e.clientY;
      clearSettingsLp();
      settingsLpTimer = setTimeout(() => {
        settingsLpFired = true;
        triggerHaptic("medium");
        openSettingsSortMenu();
      }, 280);
    });
    settingsBtnEl.addEventListener("pointermove", (e) => {
      if (!settingsLpTimer) return;
      if (Math.hypot(e.clientX - settingsStartX, e.clientY - settingsStartY) > 10) {
        clearSettingsLp();
      }
    });
    settingsBtnEl.addEventListener("pointerup", clearSettingsLp);
    settingsBtnEl.addEventListener("pointercancel", clearSettingsLp);
    settingsBtnEl.addEventListener("pointerleave", clearSettingsLp);
    settingsBtnEl.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      clearSettingsLp();
      openSettingsSortMenu();
    });
    settingsBtnEl.addEventListener("click", (e) => {
      if (settingsLpFired) {
        settingsLpFired = false;
        e.preventDefault();
        e.stopPropagation();
        return;
      }
      window.MgyDiscoveryTips?.dismiss?.();
      openSettingsSheet();
    });
  }

  // New Conversation Sheet
  document.getElementById("btn-sheet-new-close")?.addEventListener("click", () => {
    triggerHaptic("light");
    closeNewSheet();
  });
  const sheetNew = document.getElementById("sheet-new");
  sheetNew?.addEventListener("click", (e) => {
    if (e.target === sheetNew) closeNewSheet();
  });
  enableSheetPullToDismiss(sheetNew, closeNewSheet);

  // Settings Sheet
  document.getElementById("btn-sheet-settings-close")?.addEventListener("click", () => {
    triggerHaptic("light");
    closeSettingsSheet();
  });
  document.getElementById("btn-rescan-gateway")?.addEventListener("click", rescanGateway);
  document.getElementById("btn-open-pairing")?.addEventListener("click", () => {
    closeSettingsSheet();
    openPairingSheet();
  });
  document.getElementById("btn-unpair-device")?.addEventListener("click", unpairDevice);
  document.getElementById("btn-clear-web-cache")?.addEventListener("click", clearWebCache);
  const sheetSettings = document.getElementById("sheet-settings");
  sheetSettings?.addEventListener("click", (e) => {
    if (e.target === sheetSettings) closeSettingsSheet();
  });
  enableSheetPullToDismiss(sheetSettings, closeSettingsSheet);

  // Pairing Sheet
  document.getElementById("btn-sheet-pairing-cancel")?.addEventListener("click", closePairingSheet);
  document.getElementById("btn-sheet-pairing-submit")?.addEventListener("click", submitPairing);
  const sheetPairing = document.getElementById("sheet-pairing");
  sheetPairing?.addEventListener("click", (e) => {
    if (e.target === sheetPairing) closePairingSheet();
  });

  if (typeof initPairingScan === "function") initPairingScan();
  initContentSearch();
  initMessageActions();
  initSlashCommands();
  if (typeof initWorkflowTemplates === "function") initWorkflowTemplates();
  initChangesSheet();
  initGitSheet();
  initModelSettings();
  initSubagents();
  initBottomStackObserver();

  // iOS Alert Dialog: Rename Conversation
  document.getElementById("btn-alert-rename-cancel")?.addEventListener("click", closeRenameAlert);
  document.getElementById("btn-alert-rename-save")?.addEventListener("click", submitRenameConversation);
  document.getElementById("input-rename-title")?.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      submitRenameConversation();
    }
  });
  const alertRename = document.getElementById("alert-rename");
  alertRename?.addEventListener("click", (e) => {
    if (e.target === alertRename) closeRenameAlert();
  });

  // iOS ActionSheet: Delete Conversation Confirmation
  document.getElementById("btn-actionsheet-delete-cancel")?.addEventListener("click", closeDeleteActionSheet);
  document.getElementById("actionsheet-delete-backdrop")?.addEventListener("click", closeDeleteActionSheet);
  document.getElementById("btn-actionsheet-delete-confirm")?.addEventListener("click", confirmDeleteConversation);

  // iOS ActionSheet: Archive / Unarchive Conversation Confirmation
  document.getElementById("btn-actionsheet-archive-cancel")?.addEventListener("click", closeArchiveActionSheet);
  document.getElementById("actionsheet-archive-backdrop")?.addEventListener("click", closeArchiveActionSheet);
  document.getElementById("btn-actionsheet-archive-confirm")?.addEventListener("click", confirmArchiveConversation);

  // Initialize iOS Gestures & Viewport Handling
  initPullToRefresh();
  initEdgeSwipeBack();
  initVisualViewportHandling();

  // Pairing codes in the URL must never silently replace an existing device token.
  const urlParams = new URLSearchParams(window.location.search);
  const autoPairCode = urlParams.get("pair_code") || urlParams.get("code");
  if (autoPairCode) {
    window.history.replaceState({}, document.title, window.location.pathname + window.location.hash);
    const alreadyPaired = isDevicePaired();
    const hint = alreadyPaired
      ? "链接包含配对码。当前设备已配对，确认后才会替换现有凭据。"
      : "链接包含配对码，请确认后再配对。";
    openPairingSheet(hint);
    const inputEl = document.getElementById("input-pairing-code");
    if (inputEl) inputEl.value = autoPairCode;
  }

  updateAuthUI();

  // Action Button (Send / Stop / Voice Mode / Hangup)
  const sendBtn = document.getElementById("btn-send");
  sendBtn?.addEventListener("click", () => {
    const isRunning = isCascadeRunning(activeCascadeId);
    const hasContextItems = !!(window.Phase3?.contextItems?.length);
    const hasContent = (document.getElementById("chat-input")?.value.trim().length > 0) || (pendingImages && pendingImages.length > 0) || (typeof pendingAttachments !== "undefined" && pendingAttachments.length > 0) || !!getSelectedSlashCommand() || hasContextItems;
    const inVoiceCall = typeof WebVoiceCallManager !== "undefined" && WebVoiceCallManager.isInCall;
    const voiceEnabled = typeof WebVoiceCallManager !== "undefined" && WebVoiceCallManager.isVoiceModeEnabled();

    if (inVoiceCall && !hasContent) {
      WebVoiceCallManager.endCall();
    } else if (hasContent) {
      sendMessage();
    } else if (isRunning) {
      if (typeof isPostSendStopGuarded === "function" && isPostSendStopGuarded()) return;
      cancelCurrentTask();
    } else if (voiceEnabled) {
      WebVoiceCallManager.startCall();
    }
  });

  // Voice Mode Toggle in Settings
  const voiceModeCheckbox = document.getElementById("settings-enable-voice-mode");
  if (voiceModeCheckbox && typeof WebVoiceCallManager !== "undefined") {
    voiceModeCheckbox.checked = WebVoiceCallManager.isVoiceModeEnabled();
    voiceModeCheckbox.addEventListener("change", (e) => {
      WebVoiceCallManager.setVoiceModeEnabled(!!e.target.checked);
    });
  }

  // Language Selector in Settings (supports system / zh-CN / zh-Hant / en / ja)
  const langSelect = document.getElementById("settings-language-select");
  if (langSelect && window.I18n) {
    langSelect.value = window.I18n.getPreference ? window.I18n.getPreference() : "system";
    langSelect.addEventListener("change", (e) => {
      window.I18n.setLanguage(e.target.value);
    });
  }

  // Font Size Scale in Settings (Antigravity 2.31+)
  const fontSelect = document.getElementById("settings-font-size-scale");
  const savedFontScale = localStorage.getItem("antigravity_font_scale") || "default";
  if (savedFontScale === "compact") {
    document.body.classList.add("font-compact");
  } else if (savedFontScale === "comfortable") {
    document.body.classList.add("font-comfortable");
  }
  if (fontSelect) {
    fontSelect.value = savedFontScale;
    fontSelect.addEventListener("change", (e) => {
      const val = e.target.value;
      localStorage.setItem("antigravity_font_scale", val);
      document.body.classList.remove("font-compact", "font-comfortable");
      if (val === "compact") document.body.classList.add("font-compact");
      if (val === "comfortable") document.body.classList.add("font-comfortable");
    });
  }

  // Conversation Sort Order in Settings (recent / created)
  const sortOrderSelect = document.getElementById("settings-conv-sort-order");
  if (sortOrderSelect) {
    sortOrderSelect.value = typeof getConversationSortOrder === "function" ? getConversationSortOrder() : "recent";
    sortOrderSelect.addEventListener("change", (e) => {
      window.setConversationSortOrder?.(e.target.value);
    });
  }

  // Compact Mode & Progressive Disclosure Sub-options
  window.CompactModePrefs = {
    isEnabled() {
      return localStorage.getItem("agy_knowledge_mode") === "true";
    },
    collapseTools() {
      const v = localStorage.getItem("agy_compact_collapse_tools");
      return v === null ? true : v === "true";
    },
    collapseTasks() {
      const v = localStorage.getItem("agy_compact_collapse_tasks");
      return v === null ? true : v === "true";
    },
    hideHealthyContext() {
      return localStorage.getItem("agy_compact_hide_healthy_ctx") === "true";
    },
    shouldCollapseTools() {
      return this.isEnabled() && this.collapseTools();
    },
    shouldCollapseTasks() {
      return this.isEnabled() && this.collapseTasks();
    },
    shouldShowContextMeter(meter, isRunning = false, hasPendingInteraction = false) {
      if (!meter) return false;
      if (!(this.isEnabled() && this.hideHealthyContext())) return true;
      if (Boolean(meter.isOverflow) || (Number(meter.percentage) || 0) >= 70) return true;
      if (meter.cacheStatus === "miss_streak" || (Number(meter.cacheMissStreak) || 0) >= 2) return true;
      if (!isRunning && !hasPendingInteraction && (Number(meter.usedTokens) || 0) >= 40000 && meter.lastActivityAt) {
        const ts = Date.parse(meter.lastActivityAt);
        if (!Number.isNaN(ts) && (Date.now() - ts) / 60000 >= 15) return true;
      }
      return false;
    }
  };

  const kmCheckbox = document.getElementById("settings-knowledge-mode");
  const kmSubpanel = document.getElementById("settings-compact-subpanel");
  const toolsCheckbox = document.getElementById("settings-compact-collapse-tools");
  const tasksCheckbox = document.getElementById("settings-compact-collapse-tasks");
  const ctxCheckbox = document.getElementById("settings-compact-hide-healthy-ctx");
  const launchpadCheckbox = document.getElementById("settings-new-chat-launchpad");

  const kmSummary = document.getElementById("settings-compact-summary");

  if (launchpadCheckbox) {
    launchpadCheckbox.checked = localStorage.getItem("agy_new_chat_launchpad") !== "false";
    launchpadCheckbox.addEventListener("change", () => {
      localStorage.setItem("agy_new_chat_launchpad", launchpadCheckbox.checked ? "true" : "false");
      if (typeof window.refreshNewChatLaunchpad === "function") {
        window.refreshNewChatLaunchpad();
      }
    });
  }

  const syncCompactUI = () => {
    const enabled = window.CompactModePrefs.isEnabled();
    const tools = window.CompactModePrefs.collapseTools();
    const tasks = window.CompactModePrefs.collapseTasks();
    const hideCtx = window.CompactModePrefs.hideHealthyContext();
    if (kmCheckbox) kmCheckbox.checked = enabled;
    if (kmSubpanel) kmSubpanel.classList.toggle("compact-subpanel-disabled", !enabled);
    if (toolsCheckbox) {
      toolsCheckbox.checked = tools;
      toolsCheckbox.disabled = !enabled;
    }
    if (tasksCheckbox) {
      tasksCheckbox.checked = tasks;
      tasksCheckbox.disabled = !enabled;
    }
    if (ctxCheckbox) {
      ctxCheckbox.checked = hideCtx;
      ctxCheckbox.disabled = !enabled;
    }
    if (kmSummary) {
      if (!enabled) {
        kmSummary.textContent = typeof t === "function" ? t("已关闭") : "已关闭";
      } else {
        const count = [tools, tasks, hideCtx].filter(Boolean).length;
        kmSummary.textContent = typeof t === "function" ? `${t("已开启")} (${count}/3)` : `已开启 (${count}/3)`;
      }
    }
  };

  window.addEventListener("mgy:languagechange", () => {
    syncCompactUI();
    if (langSelect && window.I18n?.getPreference) {
      langSelect.value = window.I18n.getPreference();
    }
    if (btnNewEl) {
      btnNewEl.title = typeof t === "function" ? t("轻点新建会话，长按或右键直达纯对话") : "轻点新建会话，长按或右键直达纯对话";
    }
    if (typeof syncAlertPrefsUI === "function") {
      syncAlertPrefsUI();
    }
    if (typeof updateModelSwitchUI === "function") {
      updateModelSwitchUI();
    }
    if (typeof updateQuotaDisplaySummary === "function") {
      updateQuotaDisplaySummary();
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
    if (typeof activeCascadeId !== "undefined" && activeCascadeId && typeof getSessionStepsCache === "function" && typeof renderMessages === "function") {
      const cached = getSessionStepsCache(activeCascadeId);
      if (cached && Array.isArray(cached.steps)) {
        renderMessages(cached.steps, !!cached.isRunning);
      }
    }
  };

  syncCompactUI();
  kmCheckbox?.addEventListener("change", (e) => {
    localStorage.setItem("agy_knowledge_mode", e.target.checked ? "true" : "false");
    syncCompactUI();
    applyCompactLiveEffects();
  });
  toolsCheckbox?.addEventListener("change", (e) => {
    localStorage.setItem("agy_compact_collapse_tools", e.target.checked ? "true" : "false");
    applyCompactLiveEffects();
  });
  tasksCheckbox?.addEventListener("change", (e) => {
    localStorage.setItem("agy_compact_collapse_tasks", e.target.checked ? "true" : "false");
    applyCompactLiveEffects();
  });
  ctxCheckbox?.addEventListener("change", (e) => {
    localStorage.setItem("agy_compact_hide_healthy_ctx", e.target.checked ? "true" : "false");
    applyCompactLiveEffects();
  });

  // Gateway Smart Alert Preferences (二级页「提醒内容」实时同步)
  const alertKeys = [
    "task_completion",
    "task_stall",
    "cache_miss",
    "quota_low",
    "quota_bonus_reset",
    "quota_anomaly",
  ];
  let currentAlertPrefs = {
    task_completion: true,
    task_stall: true,
    cache_miss: true,
    cache_miss_mode: "shadow",
    quota_low: true,
    quota_bonus_reset: true,
    quota_anomaly: true,
    stall_minutes: 8,
  };

  const syncAlertPrefsUI = (errorText = "") => {
    const p4 = (zhHans, zhHant, en, ja) => window.I18n?.pick
      ? window.I18n.pick(zhHans, zhHant, en, ja)
      : (window.I18n?.isZhHant?.() ? zhHant : (window.I18n?.isZhHans?.() ? zhHans : (window.I18n?.isJa?.() ? ja : en)));
    const isCacheMissLive = String(currentAlertPrefs.cache_miss_mode || "shadow").toLowerCase() === "live";
    const cacheMissRow = document.getElementById("settings-alert-cache-miss-row");
    if (cacheMissRow) {
      cacheMissRow.classList.toggle("hidden", !isCacheMissLive);
    }
    const visibleAlertKeys = isCacheMissLive
      ? alertKeys
      : alertKeys.filter((k) => k !== "cache_miss");
    let enabled = 0;
    for (const k of alertKeys) {
      const el = document.querySelector(`#settings-sub-alerts input[data-alert-key="${k}"]`);
      if (el) el.checked = currentAlertPrefs[k] !== false;
    }
    for (const k of visibleAlertKeys) {
      if (currentAlertPrefs[k] !== false) enabled++;
    }
    const summaryEl = document.getElementById("settings-alerts-summary");
    if (summaryEl) {
      if (enabled === visibleAlertKeys.length) {
        summaryEl.textContent = p4("全部开启", "全部開啟", "All On", "すべてオン");
      } else if (enabled === 0) {
        summaryEl.textContent = p4("全部关闭", "全部關閉", "All Off", "すべてオフ");
      } else {
        summaryEl.textContent = p4(`已开 ${enabled}/${visibleAlertKeys.length}`, `已開 ${enabled}/${visibleAlertKeys.length}`, `${enabled}/${visibleAlertKeys.length} On`, `${enabled}/${visibleAlertKeys.length} オン`);
      }
    }
    const stallDesc = document.getElementById("settings-alert-stall-desc");
    if (stallDesc) {
      const mins = Number(currentAlertPrefs.stall_minutes) > 0 ? Number(currentAlertPrefs.stall_minutes) : 8;
      stallDesc.textContent = p4(
        `连续 ${mins} 分钟无新输出或步骤推进时提醒`,
        `連續 ${mins} 分鐘無新輸出或步驟推進時提醒`,
        `Notify after ${mins} min with no new output or step progress`,
        `${mins} 分間新しい出力や進行がない場合に通知`
      );
    }
    const cacheMissDesc = document.getElementById("settings-alert-cache-miss-desc");
    if (cacheMissDesc) {
      cacheMissDesc.textContent = p4(
        "长任务连续 3 步大上下文未命中缓存时提醒",
        "長任務連續 3 步大上下文未命中快取時提醒",
        "Notify after 3 consecutive large-context cache misses",
        "大コンテキストで3ステップ連続キャッシュ未命中時に通知"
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
          "設定はローカルゲートウェイへ即時同期され、全端末に反映されます。"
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
            currentAlertPrefs = { ...currentAlertPrefs, ...data };
          }
        }
      } catch (_) {}
      syncAlertPrefsUI();
    },
    async update(key, value) {
      const prev = { ...currentAlertPrefs };
      currentAlertPrefs[key] = Boolean(value);
      syncAlertPrefsUI();
      try {
        const resp = await fetch("/api/v1/push/preferences", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ [key]: Boolean(value) }),
        });
        if (!resp || !resp.ok) {
          currentAlertPrefs = prev;
          const errMsg = window.I18n?.pick
            ? window.I18n.pick("同步失败，请检查网关连接", "同步失敗，請檢查閘道連線", "Sync failed. Check gateway connection.", "同期に失敗しました。接続を確認してください。")
            : (typeof t === "function" ? t("同步失败，请检查网关连接") : "同步失败，请检查网关连接");
          syncAlertPrefsUI(errMsg);
          return;
        }
        const data = await resp.json();
        if (data && typeof data === "object") {
          currentAlertPrefs = { ...currentAlertPrefs, ...data };
        }
        syncAlertPrefsUI();
      } catch (_) {
        currentAlertPrefs = prev;
        syncAlertPrefsUI(typeof t === "function" ? t("同步失败，请检查网关连接") : "同步失败，请检查网关连接");
      }
    },
  };

  document.querySelectorAll("#settings-sub-alerts input[data-alert-key]").forEach((input) => {
    input.addEventListener("change", (e) => {
      const key = e.target.getAttribute("data-alert-key");
      if (key) window.PushAlertPrefs.update(key, e.target.checked);
    });
  });
  syncAlertPrefsUI();
  window.PushAlertPrefs.refresh();

  // --- AI Assist (Smart Translation & Next-Prompt Suggestions) ---
  let aiAssistState = {
    prefs: {
      titleTranslateEnabled: false,
      titleTranslateLang: "",
      titleTranslateLangName: "",
      stepPlanTranslateEnabled: false,
      focusTranslateEnabled: false,
      stepDetailTranslateEnabled: false,
      nextPromptEnabled: false,
      postCompactRehydrateEnabled: false,
    },
    modelName: "Gemini 3.5 Flash Lite",
    resolvedLangName: "",
    available: true,
    rehydrateHookInstalled: false,
  };

  // --- On-demand Step & Thinking Translation (bounded LRU cache + split sealed/tail scheduler) ---
  const STEP_DETAIL_CACHE_MAX = 400;
  const STEP_DETAIL_CHUNK_MAX_ITEMS = 12;
  const STEP_DETAIL_CHUNK_MAX_CHARS = 6500;
  const stepDetailCache = new Map();
  const stepDetailShowOriginal = new Map(); // blockKey -> bool
  const stepDetailInFlightSealed = new Set(); // cacheKey
  const stepDetailTailTimers = new Map(); // blockKey -> timerId
  const stepDetailActiveOps = new Map(); // blockKey -> count
  let stepDetailTitleDebounceTimer = 0;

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
    return `${kind}|${String(lang || "").toLowerCase()}|${s.length.toString(36)}|${h1.toString(16)}_${h2.toString(16)}`;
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

  function needsStepDetailTranslationWeb(raw) {
    const dev = resolveWebTitleTargetLanguage();
    if (dev.isEnglish) return false;
    const t = String(raw || "").trim();
    if (!t) return false;
    if ((t.startsWith("{") && t.endsWith("}")) || (t.startsWith("[") && t.endsWith("]"))) return false;
    if (looksLikeBareCodeTokenWeb(t)) return false;

    let han = 0, kana = 0, hangul = 0, latin = 0, otherForeign = 0;
    for (let i = 0; i < t.length; i++) {
      const v = t.charCodeAt(i);
      if ((v >= 0x4E00 && v <= 0x9FFF) || (v >= 0x3400 && v <= 0x4DBF)) han++;
      else if ((v >= 0x3040 && v <= 0x30FF) || (v >= 0x31F0 && v <= 0x31FF)) kana++;
      else if ((v >= 0xAC00 && v <= 0xD7AF) || (v >= 0x1100 && v <= 0x11FF)) hangul++;
      else if ((v >= 0x41 && v <= 0x5A) || (v >= 0x61 && v <= 0x7A)) latin++;
      else if ((v >= 0x0400 && v <= 0x04FF) || (v >= 0x0600 && v <= 0x06FF) || (v >= 0x0E00 && v <= 0x0E7F) || (v >= 0x0590 && v <= 0x05FF)) otherForeign++;
    }
    if (dev.kind === "zh-Hans" || dev.kind === "zh-Hant") {
      if (kana >= 2 || hangul >= 2 || otherForeign >= 3) return true;
      if (han > 0 && han * 3 >= (han + latin)) return false;
      return latin >= 4;
    }
    if (dev.kind === "ja") {
      if (hangul >= 2 || otherForeign >= 3) return true;
      if (kana >= 2 && (kana + han) * 3 >= (kana + han + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    return latin >= 4 || han >= 2 || kana >= 2 || hangul >= 2 || otherForeign >= 3;
  }

  function isStepDetailTranslateActiveWeb() {
    const dev = resolveWebTitleTargetLanguage();
    return !dev.isEnglish && Boolean(aiAssistState.available) && Boolean(aiAssistState.prefs.stepDetailTranslateEnabled);
  }

  function splitParagraphsWeb(raw) {
    return String(raw || "").split(/\n\n+/).map((s) => s.trim()).filter(Boolean);
  }

  function stepDetailP4(zhHans, zhHant, en, ja) {
    return window.I18n?.pick
      ? window.I18n.pick(zhHans, zhHant, en, ja)
      : (window.I18n?.isZhHant?.() ? zhHant : (window.I18n?.isZhHans?.() ? zhHans : (window.I18n?.isJa?.() ? ja : en)));
  }

  function buildStepTrPillInnerHtml(isLoading, hasTr, showOrig) {
    if (isLoading) {
      return `<span class="step-tr-spin" aria-hidden="true"></span><span>${stepDetailP4("翻译中", "翻譯中", "Translating", "翻訳中")}</span>`;
    }
    const label = hasTr
      ? (showOrig ? stepDetailP4("看译文", "看譯文", "Translated", "翻訳を見る") : stepDetailP4("原文", "原文", "Original", "原文"))
      : stepDetailP4("翻译", "翻譯", "Translate", "翻訳");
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

  async function translateStepDetailsOnDemandWeb(items, force = false) {
    if (!isStepDetailTranslateActiveWeb() || !Array.isArray(items) || items.length === 0) return {};
    const lang = resolveWebTitleTargetLanguage().bcp47;
    const resolved = {};
    const uncached = [];
    for (const entry of items) {
      const clean = String(entry?.text || "").trim();
      if (!needsStepDetailTranslationWeb(clean)) continue;
      const cKey = stepDetailHashKey(entry.kind, lang, clean);
      const hit = stepDetailCache.get(cKey);
      if (hit) {
        resolved[entry.id] = hit;
      } else {
        uncached.push({ id: entry.id, kind: entry.kind, text: clean, cacheKey: cKey });
      }
    }
    if (uncached.length === 0) return resolved;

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

    for (const chunk of chunks) {
      if (!isStepDetailTranslateActiveWeb()) break;
      const keyById = new Map();
      const reqItems = chunk.map((u) => {
        keyById.set(u.id, u.cacheKey);
        return { id: u.id, kind: u.kind, text: u.text };
      });
      try {
        const resp = await fetch("/gateway/ai-assist/translate", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ items: reqItems, targetLang: lang, force: Boolean(force) }),
        });
        if (!resp || !resp.ok) continue;
        const data = await resp.json();
        const map = data?.translations || {};
        for (const [id, tr] of Object.entries(map)) {
          const cleanTr = String(tr || "").trim();
          if (!cleanTr) continue;
          resolved[id] = cleanTr;
          const cKey = keyById.get(id);
          if (cKey) stepDetailCacheSet(cKey, cleanTr);
        }
      } catch (_) {}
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
    const raw = bodyEl.dataset.rawText ?? bodyEl.textContent ?? "";
    if (bodyEl.dataset.rawText === undefined) bodyEl.dataset.rawText = raw;

    const pillHost = isThink
      ? detailsEl.querySelector(":scope > summary.desktop-step-summary")
      : detailsEl.querySelector(":scope > .desktop-step-detail-body");
    let pill = detailsEl.querySelector(isThink ? ":scope > summary .step-tr-pill" : ":scope > .desktop-step-detail-body > .step-tr-bar .step-tr-pill");

    if (!active || !needsStepDetailTranslationWeb(raw)) {
      if (bodyEl.textContent !== raw) bodyEl.textContent = raw;
      bodyEl.classList.remove("is-translated");
      if (isThink) {
        pill?.remove();
      } else {
        detailsEl.querySelector(":scope > .desktop-step-detail-body > .step-tr-bar")?.remove();
      }
      return;
    }

    const { text: renderedText, hasTr, showingTr } = renderTranslatedParagraphsWeb(kind, raw, blockKey);
    if (bodyEl.textContent !== renderedText) bodyEl.textContent = renderedText;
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

  function scheduleThinkingRowTranslationWeb(detailsEl, forceManual = false) {
    if (!detailsEl || !isStepDetailTranslateActiveWeb() || !isDetailsVisiblyExpandedWeb(detailsEl)) return;
    const bodyEl = detailsEl.querySelector(":scope > .desktop-thinking-body");
    if (!bodyEl) return;
    const raw = bodyEl.dataset.rawText ?? bodyEl.textContent ?? "";
    const parts = splitParagraphsWeb(raw);
    if (parts.length === 0) return;

    const lang = resolveWebTitleTargetLanguage().bcp47;
    const blockKey = detailsEl.getAttribute("data-tr-key") || detailsEl.getAttribute("data-step-key") || "";
    const isRunning = detailsEl.getAttribute("data-running") === "1";

    const runBatch = async (paras, markSealed, force) => {
      const toSend = [];
      const sealedKeys = [];
      paras.forEach((p, idx) => {
        if (!needsStepDetailTranslationWeb(p)) return;
        const cKey = stepDetailHashKey("thought", lang, p);
        if (stepDetailCache.has(cKey)) return;
        if (stepDetailInFlightSealed.has(cKey)) return;
        if (markSealed) {
          stepDetailInFlightSealed.add(cKey);
          sealedKeys.push(cKey);
        }
        toSend.push({ id: `p_${idx}`, kind: "thought", text: p });
      });
      if (toSend.length === 0) return;
      stepDetailActiveOps.set(blockKey, (stepDetailActiveOps.get(blockKey) || 0) + 1);
      updateStepDetailBlockVisualWeb(detailsEl);
      try {
        const res = await translateStepDetailsOnDemandWeb(toSend, force);
        if (force && Object.keys(res).length > 0) {
          stepDetailShowOriginal.set(blockKey, false);
        }
      } finally {
        sealedKeys.forEach((k) => stepDetailInFlightSealed.delete(k));
        stepDetailActiveOps.set(blockKey, Math.max(0, (stepDetailActiveOps.get(blockKey) || 1) - 1));
        const liveEl = document.querySelector(`.desktop-thinking-row[data-tr-key="${CSS.escape(blockKey)}"]`) || detailsEl;
        updateStepDetailBlockVisualWeb(liveEl);
      }
    };

    if (isRunning && !forceManual) {
      // Sealed paragraphs run independently without ever being cancelled by tail deltas
      if (parts.length > 1) {
        runBatch(parts.slice(0, -1), true, false);
      }
      const prevTimer = stepDetailTailTimers.get(blockKey);
      if (prevTimer) clearTimeout(prevTimer);
      stepDetailTailTimers.set(blockKey, setTimeout(() => {
        stepDetailTailTimers.delete(blockKey);
        const liveEl = document.querySelector(`.desktop-thinking-row[data-tr-key="${CSS.escape(blockKey)}"]`);
        if (!liveEl || !isDetailsVisiblyExpandedWeb(liveEl)) return;
        const liveBody = liveEl.querySelector(":scope > .desktop-thinking-body");
        const liveRaw = liveBody?.dataset.rawText ?? liveBody?.textContent ?? "";
        runBatch(splitParagraphsWeb(liveRaw), false, false);
      }, 1800));
      return;
    }

    const prevTimer = stepDetailTailTimers.get(blockKey);
    if (prevTimer) {
      clearTimeout(prevTimer);
      stepDetailTailTimers.delete(blockKey);
    }
    runBatch(parts, false, forceManual);
  }

  function scheduleToolMarkdownTranslationWeb(detailsEl, forceManual = false) {
    if (!detailsEl || !isStepDetailTranslateActiveWeb() || !isDetailsVisiblyExpandedWeb(detailsEl)) return;
    const bodyEl = detailsEl.querySelector(":scope > .desktop-step-detail-body .desktop-step-markdown");
    if (!bodyEl) return;
    const raw = bodyEl.dataset.rawText ?? bodyEl.textContent ?? "";
    const parts = splitParagraphsWeb(raw);
    if (parts.length === 0) return;

    const lang = resolveWebTitleTargetLanguage().bcp47;
    const blockKey = detailsEl.getAttribute("data-tr-key") || detailsEl.getAttribute("data-step-key") || "";
    const toSend = [];
    parts.forEach((p, idx) => {
      if (!needsStepDetailTranslationWeb(p)) return;
      const cKey = stepDetailHashKey("tool_body", lang, p);
      if (stepDetailCache.has(cKey) || stepDetailInFlightSealed.has(cKey)) return;
      stepDetailInFlightSealed.add(cKey);
      toSend.push({ id: `md_${idx}`, kind: "tool_body", text: p, cKey });
    });
    if (toSend.length === 0) return;

    stepDetailActiveOps.set(blockKey, (stepDetailActiveOps.get(blockKey) || 0) + 1);
    updateStepDetailBlockVisualWeb(detailsEl);
    translateStepDetailsOnDemandWeb(toSend.map(({ id, kind, text }) => ({ id, kind, text })), forceManual)
      .then((res) => {
        if (forceManual && Object.keys(res).length > 0) {
          stepDetailShowOriginal.set(blockKey, false);
        }
      })
      .finally(() => {
        toSend.forEach((x) => stepDetailInFlightSealed.delete(x.cKey));
        stepDetailActiveOps.set(blockKey, Math.max(0, (stepDetailActiveOps.get(blockKey) || 1) - 1));
        const liveEl = document.querySelector(`.desktop-step-expandable[data-tr-key="${CSS.escape(blockKey)}"]`) || detailsEl;
        updateStepDetailBlockVisualWeb(liveEl);
      });
  }

  function scheduleOpenToolTitlesTranslationWeb(rootEl) {
    if (!rootEl || !isStepDetailTranslateActiveWeb()) return;
    clearTimeout(stepDetailTitleDebounceTimer);
    stepDetailTitleDebounceTimer = setTimeout(async () => {
      if (!isStepDetailTranslateActiveWeb()) return;
      const lang = resolveWebTitleTargetLanguage().bcp47;
      const nodes = [];
      const seen = new Set();
      rootEl.querySelectorAll(".tool-batch-accordion[open] .desktop-translatable-title, .focus-tool-row[open] .desktop-translatable-title").forEach((el) => {
        const raw = (el.dataset.rawTitle ?? el.textContent ?? "").trim();
        if (!raw) return;
        if (el.dataset.rawTitle === undefined) el.dataset.rawTitle = raw;
        const cached = stepDetailCacheGet("tool_title", lang, raw);
        if (cached) {
          if (el.textContent !== cached) el.textContent = cached;
          return;
        }
        if (!needsStepDetailTranslationWeb(raw) || seen.has(raw)) return;
        seen.add(raw);
        nodes.push(raw);
      });
      if (nodes.length === 0) return;
      const batch = nodes.map((txt, idx) => ({ id: `tt_${idx}`, kind: "tool_title", text: txt }));
      const res = await translateStepDetailsOnDemandWeb(batch, false);
      if (!isStepDetailTranslateActiveWeb() || Object.keys(res).length === 0) return;
      rootEl.querySelectorAll(".desktop-translatable-title").forEach((el) => {
        const raw = (el.dataset.rawTitle ?? "").trim();
        if (!raw) return;
        const tr = stepDetailCacheGet("tool_title", lang, raw);
        if (tr && el.textContent !== tr) el.textContent = tr;
      });
    }, 280);
  }

  function hydrateOpenStepDetailsWeb(rootEl, forceVisualRefresh = false) {
    if (!rootEl) return;
    const active = isStepDetailTranslateActiveWeb();
    const lang = resolveWebTitleTargetLanguage().bcp47;

    if (!active) {
      if (forceVisualRefresh) {
        rootEl.querySelectorAll(".desktop-translatable-title").forEach((el) => {
          if (el.dataset.rawTitle !== undefined && el.textContent !== el.dataset.rawTitle) {
            el.textContent = el.dataset.rawTitle;
          }
        });
        rootEl.querySelectorAll(".desktop-thinking-row, .desktop-step-expandable").forEach((d) => {
          updateStepDetailBlockVisualWeb(d);
        });
      }
      return;
    }

    // 1. Update visible titles + schedule uncached titles inside open accordions
    let hasOpenGroup = false;
    rootEl.querySelectorAll(".tool-batch-accordion[open], .focus-tool-row[open]").forEach((grp) => {
      hasOpenGroup = true;
      grp.querySelectorAll(".desktop-translatable-title").forEach((el) => {
        const raw = (el.dataset.rawTitle ?? el.textContent ?? "").trim();
        if (el.dataset.rawTitle === undefined) el.dataset.rawTitle = raw;
        const cached = stepDetailCacheGet("tool_title", lang, raw);
        if (cached && el.textContent !== cached) el.textContent = cached;
      });
    });
    if (hasOpenGroup) scheduleOpenToolTitlesTranslationWeb(rootEl);

    // 2. Hydrate & schedule open thinking rows and expandable tool markdown rows
    rootEl.querySelectorAll(".desktop-thinking-row[open]").forEach((d) => {
      if (!isDetailsVisiblyExpandedWeb(d)) return;
      updateStepDetailBlockVisualWeb(d);
      scheduleThinkingRowTranslationWeb(d, false);
    });
    rootEl.querySelectorAll(".desktop-step-expandable[open]").forEach((d) => {
      if (!isDetailsVisiblyExpandedWeb(d)) return;
      updateStepDetailBlockVisualWeb(d);
      scheduleToolMarkdownTranslationWeb(d, false);
    });
  }

  function resolveWebTitleTargetLanguage() {
    const pref = window.I18n?.getPreference?.() || localStorage.getItem("antigravity_language") || "system";
    if (pref === "en") return { kind: "en", bcp47: "en", englishName: "English", isEnglish: true };
    if (pref === "zh-Hant") return { kind: "zh-Hant", bcp47: "zh-Hant", englishName: "Traditional Chinese", isEnglish: false };
    if (pref === "zh-CN") return { kind: "zh-Hans", bcp47: "zh-Hans", englishName: "Simplified Chinese", isEnglish: false };
    if (pref === "ja") return { kind: "ja", bcp47: "ja", englishName: "Japanese", isEnglish: false };

    const raw = (
      (navigator.languages && navigator.languages[0]) ||
      navigator.language ||
      "en"
    ).replace(/_/g, "-").trim();
    const lower = raw.toLowerCase();
    if (lower === "en" || lower.startsWith("en-")) {
      return { kind: "en", bcp47: "en", englishName: "English", isEnglish: true };
    }
    if (lower.startsWith("zh-hant") || lower.startsWith("zh-tw") || lower.startsWith("zh-hk") || lower.startsWith("zh-mo")) {
      return { kind: "zh-Hant", bcp47: "zh-Hant", englishName: "Traditional Chinese", isEnglish: false };
    }
    if (lower === "zh" || lower.startsWith("zh-")) {
      return { kind: "zh-Hans", bcp47: "zh-Hans", englishName: "Simplified Chinese", isEnglish: false };
    }
    if (lower === "ja" || lower.startsWith("ja-")) {
      return { kind: "ja", bcp47: "ja", englishName: "Japanese", isEnglish: false };
    }
    const base = lower.split("-")[0] || lower;
    let displayName = raw;
    try {
      if (typeof Intl !== "undefined" && typeof Intl.DisplayNames === "function") {
        const dn = new Intl.DisplayNames(["en"], { type: "language" });
        displayName = dn.of(base) || dn.of(raw) || raw;
      }
    } catch (_) {}
    if (displayName) {
      displayName = displayName.charAt(0).toUpperCase() + displayName.slice(1);
    }
    return { kind: "other", bcp47: raw || base, englishName: displayName || raw, isEnglish: false };
  }

  function syncAIAssistUI(syncErrorText = "") {
    const dev = resolveWebTitleTargetLanguage();
    const p = aiAssistState.prefs;
    const showSmartTranslation = !dev.isEnglish;

    const p4 = (zhHans, zhHant, en, ja) => window.I18n?.pick
      ? window.I18n.pick(zhHans, zhHant, en, ja)
      : (window.I18n?.isZhHant?.() ? zhHant : (window.I18n?.isZhHans?.() ? zhHans : (window.I18n?.isJa?.() ? ja : en)));
    const summaryEl = document.getElementById("settings-ai-assist-summary");
    if (summaryEl) {
      const titleOn = showSmartTranslation && Boolean(p.titleTranslateEnabled);
      const stepOn = showSmartTranslation && Boolean(p.stepPlanTranslateEnabled);
      const focusOn = showSmartTranslation && Boolean(p.focusTranslateEnabled);
      const detailOn = showSmartTranslation && Boolean(p.stepDetailTranslateEnabled);
      const nextOn = Boolean(p.nextPromptEnabled);
      const rehydrateOn = Boolean(p.postCompactRehydrateEnabled);
      const count = [titleOn, stepOn, focusOn, detailOn, nextOn, rehydrateOn].filter(Boolean).length;
      let label = p4("已关闭", "已關閉", "Off", "オフ");
      if (count >= 2) {
        label = p4(`已开启 ${count} 项`, `已開啟 ${count} 項`, `${count} Enabled`, `${count} 件有効`);
      } else if (titleOn) {
        label = p4("标题翻译", "標題翻譯", "Title Translation", "タイトル翻訳");
      } else if (stepOn) {
        label = p4("步骤翻译", "步驟翻譯", "Step Translation", "ステップ翻訳");
      } else if (focusOn) {
        label = p4("状态翻译", "狀態翻譯", "Status Translation", "ステータス翻訳");
      } else if (detailOn) {
        label = p4("展开翻译", "展開翻譯", "On-Expand Translate", "展開時翻訳");
      } else if (nextOn) {
        label = p4("提示词建议", "提示詞建議", "Prompt Suggestions", "プロンプト提案");
      } else if (rehydrateOn) {
        label = p4("压缩后回灌", "壓縮後回填", "Context Rehydration", "圧縮後コンテキスト復元");
      }
      summaryEl.textContent = label;
    }

    const translationSection = document.getElementById("ai-assist-translation-section");
    if (translationSection) {
      translationSection.classList.toggle("hidden", !showSmartTranslation);
    }
    if (showSmartTranslation) {
      const hdr = document.getElementById("ai-assist-translation-header");
      const titleLbl = document.getElementById("settings-ai-title-label");
      const titleDesc = document.getElementById("settings-ai-title-desc");
      const stepLbl = document.getElementById("settings-ai-step-plan-label");
      const stepDesc = document.getElementById("settings-ai-step-plan-desc");
      const focusLbl = document.getElementById("settings-ai-focus-label");
      const focusDesc = document.getElementById("settings-ai-focus-desc");
      const detailLbl = document.getElementById("settings-ai-step-detail-label");
      const detailDesc = document.getElementById("settings-ai-step-detail-desc");
      const footer = document.getElementById("settings-ai-translation-footer");

      if (dev.kind === "zh-Hant") {
        if (hdr) hdr.textContent = "智慧翻譯";
        if (titleLbl) titleLbl.textContent = "對話標題翻譯";
        if (titleDesc) titleDesc.textContent = "新對話產生英文標題後自動翻譯為繁體中文並覆蓋";
        if (stepLbl) stepLbl.textContent = "步驟清單即時翻譯";
        if (stepDesc) stepDesc.textContent = "將英文待辦步驟翻譯為繁體中文（含動態島）";
        if (focusLbl) focusLbl.textContent = "即時狀態列翻譯";
        if (focusDesc) focusDesc.textContent = "將執行中的英文狀態摘要翻譯為繁體中文（含動態島）";
        if (detailLbl) detailLbl.textContent = "展開步驟與思考時按需翻譯";
        if (detailDesc) detailDesc.textContent = "僅在您手動展開執行步驟或思考過程時才觸發翻譯，避免背景 Token 爆炸";
        if (footer) footer.textContent = "標題翻譯僅覆蓋開啟後的新對話，不更動既有對話；步驟與狀態僅在用戶端與動態島顯示譯文，不修改電腦端原始紀錄。";
      } else if (dev.kind === "zh-Hans") {
        if (hdr) hdr.textContent = "智能翻译";
        if (titleLbl) titleLbl.textContent = "会话标题翻译";
        if (titleDesc) titleDesc.textContent = "新会话生成英文标题后自动翻译为简体中文并覆盖";
        if (stepLbl) stepLbl.textContent = "步骤清单实时翻译";
        if (stepDesc) stepDesc.textContent = "将英文待办步骤翻译为简体中文（含灵动岛）";
        if (focusLbl) focusLbl.textContent = "实时状态行翻译";
        if (focusDesc) focusDesc.textContent = "将执行中的英文状态摘要翻译为简体中文（含灵动岛）";
        if (detailLbl) detailLbl.textContent = "展开步骤与思考时按需翻译";
        if (detailDesc) detailDesc.textContent = "仅在您手动展开执行步骤或思考过程时才触发翻译，避免后台 Token 爆炸";
        if (footer) footer.textContent = "标题翻译仅覆盖开启后的新会话，不改动已有会话；步骤与状态仅在客户端与灵动岛展示译文，不修改桌面端原始记录。";
      } else if (dev.kind === "ja") {
        if (hdr) hdr.textContent = "スマート翻訳";
        if (titleLbl) titleLbl.textContent = "会話タイトルの翻訳";
        if (titleDesc) titleDesc.textContent = "新しい会話の英語タイトルを日本語に自動翻訳して上書き";
        if (stepLbl) stepLbl.textContent = "ステップ一覧を自動翻訳";
        if (stepDesc) stepDesc.textContent = "英語のタスクリストを日本語に翻訳（Dynamic Island 含む）";
        if (focusLbl) focusLbl.textContent = "リアルタイム状況を自動翻訳";
        if (focusDesc) focusDesc.textContent = "実行中の英語ステータスを日本語に翻訳（Dynamic Island 含む）";
        if (detailLbl) detailLbl.textContent = "展開した思考・ステップをオンデマンド翻訳";
        if (detailDesc) detailDesc.textContent = "ステップや思考プロセスを手動で展開した時のみ翻訳を実行し、トークン浪費を防止";
        if (footer) footer.textContent = "タイトル翻訳はオン後の新しい会話のみ上書き同期されます（既存会話は変更しません）。ステップ・状況は表示のみ翻訳され、元の記録は保持されます。";
      } else {
        const targetName = dev.englishName;
        if (hdr) hdr.textContent = "Smart Translation";
        if (titleLbl) titleLbl.textContent = "Conversation Title Translation";
        if (titleDesc) titleDesc.textContent = `Auto-translate new English titles into ${targetName}`;
        if (stepLbl) stepLbl.textContent = "Translate Step Checklist";
        if (stepDesc) stepDesc.textContent = `Translate English checklist steps into ${targetName} (incl. Live Activity)`;
        if (focusLbl) focusLbl.textContent = "Translate Live Status Line";
        if (focusDesc) focusDesc.textContent = `Translate live working status into ${targetName} (incl. Live Activity)`;
        if (detailLbl) detailLbl.textContent = "Translate Expanded Thoughts & Steps";
        if (detailDesc) detailDesc.textContent = "Only translates when you actively expand a step or thought block to prevent token waste";
        if (footer) footer.textContent = "Title translation overwrites new conversations going forward without modifying existing ones. Step and status translations are display-only.";
      }
    }

    const chkTitle = document.getElementById("settings-ai-title-translate");
    if (chkTitle) {
      chkTitle.checked = Boolean(p.titleTranslateEnabled);
      chkTitle.disabled = !aiAssistState.available;
    }
    const chkStepPlan = document.getElementById("settings-ai-step-plan-translate");
    if (chkStepPlan) {
      chkStepPlan.checked = Boolean(p.stepPlanTranslateEnabled);
      chkStepPlan.disabled = !aiAssistState.available;
    }
    const chkFocus = document.getElementById("settings-ai-focus-translate");
    if (chkFocus) {
      chkFocus.checked = Boolean(p.focusTranslateEnabled);
      chkFocus.disabled = !aiAssistState.available;
    }
    const chkStepDetail = document.getElementById("settings-ai-step-detail-translate");
    if (chkStepDetail) {
      chkStepDetail.checked = Boolean(p.stepDetailTranslateEnabled);
      chkStepDetail.disabled = !aiAssistState.available;
    }
    const chkNext = document.getElementById("settings-ai-next-prompt");
    if (chkNext) {
      chkNext.checked = Boolean(p.nextPromptEnabled);
      chkNext.disabled = !aiAssistState.available;
    }

    const chkRehydrate = document.getElementById("settings-ai-rehydrate");
    if (chkRehydrate) {
      chkRehydrate.checked = Boolean(p.postCompactRehydrateEnabled);
    }
    const rehydrateDesc = document.getElementById("settings-ai-rehydrate-desc");
    if (rehydrateDesc) {
      if (p.postCompactRehydrateEnabled && aiAssistState.rehydrateHookInstalled) {
        rehydrateDesc.textContent = p4(
          "已在本机 hooks.json 注册生效",
          "已在本機 hooks.json 註冊生效",
          "PreInvocation hook installed in hooks.json",
          "hooks.json に登録済み"
        );
      } else {
        rehydrateDesc.textContent = p4(
          "压缩后保留近期上下文与编辑文件要点",
          "壓縮後保留近期上下文與編輯檔案要點",
          "Preserve recent intent & edited files after compaction",
          "圧縮後の文脈欠落を防ぐネイティブフック"
        );
      }
    }

    const modelEl = document.getElementById("settings-ai-model-name");
    if (modelEl) modelEl.textContent = aiAssistState.modelName || "Gemini 3.5 Flash Lite";

    const engFooter = document.getElementById("settings-ai-engine-footer");
    if (engFooter) {
      if (syncErrorText) {
        engFooter.textContent = syncErrorText;
      } else if (!aiAssistState.available) {
        engFooter.textContent = p4(
          "当前 Antigravity 版本不支持原生 GetModelResponse 接口。",
          "目前 Antigravity 版本不支援原生 GetModelResponse 介面。",
          "This Antigravity version does not support native GetModelResponse.",
          "現在の Antigravity バージョンでは GetModelResponse に対応していません。"
        );
      } else {
        engFooter.textContent = p4(
          "通过本机 Antigravity 原生接口无状态执行，不产生额外会话，微量共享当前账号 Gemini 额度，开关跨设备同步至网关。",
          "透過本機 Antigravity 原生介面無狀態執行，不產生額外對話，微量共享目前帳號 Gemini 額度，開關跨裝置同步至閘道。",
          "Runs statelessly via local Antigravity native RPC without creating extra sessions. Syncs across devices.",
          "ローカルの Antigravity ネイティブ API でステートレス実行され、追加会話は作成されません。設定は全端末に同期されます。"
        );
      }
    }
  }

  window.AIAssist = {
    getTargetLangTag() {
      return resolveWebTitleTargetLanguage().bcp47;
    },
    isStepDetailTranslateActive() {
      return isStepDetailTranslateActiveWeb();
    },
    needsStepDetailTranslation(raw) {
      return needsStepDetailTranslationWeb(raw);
    },
    getCachedStepDetail(kind, rawText) {
      if (!isStepDetailTranslateActiveWeb()) return null;
      return stepDetailCacheGet(kind, resolveWebTitleTargetLanguage().bcp47, rawText);
    },
    renderTranslatedParagraphs(kind, rawText, blockKey) {
      return renderTranslatedParagraphsWeb(kind, rawText, blockKey);
    },
    buildPillHtml(blockKey, kind, hasTr) {
      const isLoading = (stepDetailActiveOps.get(blockKey) || 0) > 0;
      const showOrig = Boolean(stepDetailShowOriginal.get(blockKey));
      const activeCls = hasTr && !showOrig ? " is-active" : "";
      return `<button type="button" class="step-tr-pill${activeCls}" data-action="toggle-step-tr" data-tr-kind="${kind}" data-tr-key="${blockKey}">${buildStepTrPillInnerHtml(isLoading, hasTr, showOrig)}</button>`;
    },
    hydrateOpenStepDetails(rootEl, forceVisualRefresh = false) {
      hydrateOpenStepDetailsWeb(rootEl, forceVisualRefresh);
    },
    async refresh() {
      try {
        const resp = await fetch("/gateway/ai-assist/prefs");
        if (resp && resp.ok) {
          const data = await resp.json();
          if (data && data.prefs) {
            aiAssistState.prefs = { ...aiAssistState.prefs, ...data.prefs };
            if (data.modelName) aiAssistState.modelName = data.modelName;
            aiAssistState.resolvedLangName = data.resolvedLangName || "";
            aiAssistState.available = data.available !== false;
            aiAssistState.rehydrateHookInstalled = Boolean(data.rehydrateHookInstalled);
          }
        }
      } catch (_) {}
      syncAIAssistUI();
      hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
    },
    async patch(patchObj) {
      const prev = { ...aiAssistState.prefs };
      aiAssistState.prefs = { ...aiAssistState.prefs, ...patchObj };
      syncAIAssistUI();
      hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
      try {
        const resp = await fetch("/gateway/ai-assist/prefs", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(patchObj),
        });
        if (!resp || !resp.ok) {
          aiAssistState.prefs = prev;
          syncAIAssistUI(typeof t === "function" ? t("同步失败，请稍后重试") : "同步失败，请稍后重试");
          hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
          return;
        }
        const data = await resp.json();
        if (data && data.prefs) {
          aiAssistState.prefs = { ...aiAssistState.prefs, ...data.prefs };
          if (data.modelName) aiAssistState.modelName = data.modelName;
          aiAssistState.resolvedLangName = data.resolvedLangName || "";
          aiAssistState.available = data.available !== false;
          aiAssistState.rehydrateHookInstalled = Boolean(data.rehydrateHookInstalled);
        }
        syncAIAssistUI();
        hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
      } catch (_) {
        aiAssistState.prefs = prev;
        syncAIAssistUI(typeof t === "function" ? t("同步失败，请检查网关连接") : "同步失败，请检查网关连接");
        hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
      }
    },
  };

  // Delegated capture-phase toggle & pill click listeners on #messages-stream for lazy on-expand translation
  const streamElForStepTr = document.getElementById("messages-stream");
  if (streamElForStepTr && streamElForStepTr.dataset.stepTrBound !== "1") {
    streamElForStepTr.dataset.stepTrBound = "1";
    streamElForStepTr.addEventListener("toggle", (e) => {
      const el = e.target;
      if (!(el instanceof HTMLDetailsElement)) return;
      if (!isStepDetailTranslateActiveWeb()) return;
      if (!el.open) {
        const key = el.getAttribute("data-tr-key") || el.getAttribute("data-step-key") || "";
        const tid = stepDetailTailTimers.get(key);
        if (tid) {
          clearTimeout(tid);
          stepDetailTailTimers.delete(key);
        }
        return;
      }
      if (el.classList.contains("tool-batch-accordion") || el.classList.contains("focus-tool-row")) {
        hydrateOpenStepDetailsWeb(el, false);
      } else if (el.classList.contains("desktop-thinking-row")) {
        updateStepDetailBlockVisualWeb(el);
        scheduleThinkingRowTranslationWeb(el, false);
      } else if (el.classList.contains("desktop-step-expandable")) {
        updateStepDetailBlockVisualWeb(el);
        scheduleToolMarkdownTranslationWeb(el, false);
      }
    }, true);

    streamElForStepTr.addEventListener("click", (e) => {
      const pill = e.target?.closest?.(".step-tr-pill");
      if (!pill) return;
      e.preventDefault();
      e.stopPropagation();
      const detailsEl = pill.closest("details.desktop-thinking-row, details.desktop-step-expandable");
      if (!detailsEl || !isStepDetailTranslateActiveWeb()) return;
      const isThink = detailsEl.classList.contains("desktop-thinking-row");
      const kind = isThink ? "thought" : "tool_body";
      const blockKey = detailsEl.getAttribute("data-tr-key") || detailsEl.getAttribute("data-step-key") || "";
      const bodyEl = isThink
        ? detailsEl.querySelector(":scope > .desktop-thinking-body")
        : detailsEl.querySelector(":scope > .desktop-step-detail-body .desktop-step-markdown");
      const raw = bodyEl?.dataset.rawText ?? bodyEl?.textContent ?? "";
      const { hasTr } = renderTranslatedParagraphsWeb(kind, raw, blockKey);
      if (hasTr) {
        stepDetailShowOriginal.set(blockKey, !Boolean(stepDetailShowOriginal.get(blockKey)));
        updateStepDetailBlockVisualWeb(detailsEl);
      } else if ((stepDetailActiveOps.get(blockKey) || 0) === 0) {
        if (isThink) scheduleThinkingRowTranslationWeb(detailsEl, true);
        else scheduleToolMarkdownTranslationWeb(detailsEl, true);
      }
    });
  }

  document.getElementById("settings-ai-title-translate")?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    const dev = resolveWebTitleTargetLanguage();
    const patch = { titleTranslateEnabled: enabled };
    if (enabled && !dev.isEnglish) {
      patch.titleTranslateLang = dev.bcp47;
      patch.titleTranslateLangName = dev.englishName;
    }
    window.AIAssist.patch(patch);
  });
  document.getElementById("settings-ai-step-plan-translate")?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    const dev = resolveWebTitleTargetLanguage();
    const patch = { stepPlanTranslateEnabled: enabled };
    if (enabled && !dev.isEnglish) {
      patch.titleTranslateLang = dev.bcp47;
      patch.titleTranslateLangName = dev.englishName;
    }
    window.AIAssist.patch(patch);
  });
  document.getElementById("settings-ai-focus-translate")?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    const dev = resolveWebTitleTargetLanguage();
    const patch = { focusTranslateEnabled: enabled };
    if (enabled && !dev.isEnglish) {
      patch.titleTranslateLang = dev.bcp47;
      patch.titleTranslateLangName = dev.englishName;
    }
    window.AIAssist.patch(patch);
  });
  document.getElementById("settings-ai-step-detail-translate")?.addEventListener("change", (e) => {
    const enabled = Boolean(e.target.checked);
    const dev = resolveWebTitleTargetLanguage();
    const patch = { stepDetailTranslateEnabled: enabled };
    if (enabled && !dev.isEnglish) {
      patch.titleTranslateLang = dev.bcp47;
      patch.titleTranslateLangName = dev.englishName;
    }
    window.AIAssist.patch(patch);
  });
  document.getElementById("settings-ai-next-prompt")?.addEventListener("change", (e) => {
    window.AIAssist.patch({ nextPromptEnabled: Boolean(e.target.checked) });
  });
  document.getElementById("settings-ai-rehydrate")?.addEventListener("change", (e) => {
    window.AIAssist.patch({ postCompactRehydrateEnabled: Boolean(e.target.checked) });
  });
  window.addEventListener("mgy:languagechange", () => {
    syncAIAssistUI();
    hydrateOpenStepDetailsWeb(document.getElementById("messages-stream"), true);
  });
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") {
      window.AIAssist.refresh();
    }
  });
  syncAIAssistUI();
  window.AIAssist.refresh();

  // Expand / Collapse Running Tasks Card
  document.getElementById("btn-tasks-expand")?.addEventListener("click", () => {
    RunningTasksManager.toggleExpand();
  });

  // Expand / Collapse Queued Messages Card
  document.getElementById("btn-queued-expand")?.addEventListener("click", () => {
    LocalQueueManager.toggleExpand();
  });

  // Add Image (+) Chip & File Input
  const addImgBtn = document.getElementById("btn-add-image");
  const imgFileInput = document.getElementById("image-file-input");
  addImgBtn?.addEventListener("click", () => {
    imgFileInput?.click();
  });
  imgFileInput?.addEventListener("change", (e) => {
    if (e.target.files && e.target.files.length) {
      handleFilesSelected(e.target.files);
      e.target.value = "";
    }
  });

  // Model Switch Chip (click to toggle favorites; long-press or right-click for full 2-level model menu)
  const modelSwitchBtn = document.getElementById("btn-model-switch");
  if (modelSwitchBtn) {
    let modelLongPressTimer = null;
    let suppressNextClick = false;
    let modelStartX = 0;
    let modelStartY = 0;
    modelSwitchBtn.addEventListener("pointerdown", (e) => {
      if (e.button === 2) return;
      suppressNextClick = false;
      modelStartX = e.clientX;
      modelStartY = e.clientY;
      clearTimeout(modelLongPressTimer);
      modelLongPressTimer = setTimeout(() => {
        suppressNextClick = true;
        triggerHaptic("medium");
        if (typeof openWebModelPicker === "function") openWebModelPicker(modelSwitchBtn);
      }, 220);
    });
    const cancelPress = () => {
      clearTimeout(modelLongPressTimer);
      modelLongPressTimer = null;
    };
    modelSwitchBtn.addEventListener("pointermove", (e) => {
      if (!modelLongPressTimer) return;
      if (Math.hypot(e.clientX - modelStartX, e.clientY - modelStartY) > 10) {
        cancelPress();
      }
    });
    modelSwitchBtn.addEventListener("pointerup", cancelPress);
    modelSwitchBtn.addEventListener("pointercancel", cancelPress);
    modelSwitchBtn.addEventListener("pointerleave", cancelPress);
    modelSwitchBtn.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      cancelPress();
      if (typeof openWebModelPicker === "function") openWebModelPicker(modelSwitchBtn);
    });
    modelSwitchBtn.addEventListener("click", () => {
      if (suppressNextClick) {
        suppressNextClick = false;
        return;
      }
      if (typeof webPickerState !== "undefined" && webPickerState) {
        dismissWebModelPicker();
        return;
      }
      toggleModel();
    });
  }
  updateModelSwitchUI();

  // Chips

  document.getElementById("btn-continue")?.addEventListener("click", handleContinue);
  document.getElementById("btn-proceed")?.addEventListener("click", handleProceed);

  // Search Filter with iOS Clear Button
  const searchInput = document.getElementById("conv-search");
  const searchClearBtn = document.getElementById("btn-search-clear");
  let convSearchDebounceTimer = 0;
  if (searchInput) {
    searchInput.closest(".search-capsule")?.addEventListener("click", (e) => {
      if (e.target !== searchInput && !e.target.closest("button")) {
        searchInput.focus();
      }
    });
    searchInput.addEventListener("input", () => {
      if (searchClearBtn) {
        if (searchInput.value.trim().length > 0) {
          searchClearBtn.classList.remove("hidden");
        } else {
          searchClearBtn.classList.add("hidden");
        }
      }
      clearTimeout(convSearchDebounceTimer);
      convSearchDebounceTimer = setTimeout(() => {
        renderConversationList(currentTrajectories);
      }, 120);
      scheduleContentSearch();
    });
  }
  if (searchClearBtn) {
    searchClearBtn.addEventListener("click", () => {
      clearTimeout(convSearchDebounceTimer);
      if (searchInput) {
        searchInput.value = "";
        searchInput.focus();
      }
      searchClearBtn.classList.add("hidden");
      renderConversationList(currentTrajectories);
      scheduleContentSearch();
    });
  }

  // Chat Input Auto-grow, Keyboard Dismissal Recovery & Dynamic Queue / Stop Controls
  const chatInput = document.getElementById("chat-input");
  const messagesStream = document.getElementById("messages-stream");

  // Tap conversation view to dismiss keyboard smoothly (parity with iOS)
  if (messagesStream) {
    messagesStream.addEventListener("pointerdown", (e) => {
      // Don't blur if tapping inside an input, button, or interactive control
      if (e.target.closest("button, a, input, select, textarea, summary, .chip-pill")) return;
      if (document.activeElement === chatInput) {
        chatInput.blur();
      }
    });
  }

  if (chatInput) {
    // Forward taps anywhere inside the 48px capsule padding synchronously to textarea
    // so iOS WebKit treats the user gesture as direct input focus and summons the keyboard.
    chatInput.closest(".textfield-wrapper")?.addEventListener("click", (e) => {
      if (e.target !== chatInput && !e.target.closest("#btn-expand-input")) {
        chatInput.focus();
      }
    });

    chatInput.addEventListener("input", () => {
      chatInput.style.height = "auto";
      chatInput.style.height = Math.min(chatInput.scrollHeight, 120) + "px";
      if (activeCascadeId) {
        clearTimeout(draftDebounceTimer);
        const textToSave = chatInput.value;
        const targetId = activeCascadeId;
        draftDebounceTimer = setTimeout(() => {
          DraftManager.set(targetId, textToSave);
        }, 300);
      }
      const isRunning = isCascadeRunning(activeCascadeId);
      updateChatControls(isRunning, null, false);
      window.Phase3?.syncExpandInputButton?.();
    });

    chatInput.addEventListener("focus", () => {
      // Keep messages pinned to bottom if already near bottom; avoid unconditional
      // window.scrollTo(0, 0) here so iOS Standalone WebClips that lift the scroll view
      // instead of shrinking visualViewport.height never yank the input back behind the keyboard.
      setTimeout(() => {
        if (messagesStream && userIsNearBottom) {
          messagesStream.scrollTop = messagesStream.scrollHeight;
        }
      }, 100);
      setTimeout(() => {
        if (messagesStream && userIsNearBottom) {
          messagesStream.scrollTop = messagesStream.scrollHeight;
        }
      }, 320);
    });

    chatInput.addEventListener("blur", () => {
      // Ensure window is not displaced when keyboard retracts without jerking messagesStream
      window.scrollTo(0, 0);
      document.body.scrollTop = 0;
      document.documentElement.scrollTop = 0;
    });

    chatInput.addEventListener("keydown", (e) => {
      if (e.isComposing || e.keyCode === 229) return; // Ignore IME composition (Chinese, Japanese, Korean)
      if (e.key === "Enter" && !e.shiftKey) {
        e.preventDefault();
        sendMessage();
      }
    });

    // Support pasting image screenshots directly into chat input
    chatInput.addEventListener("paste", (e) => {
      const items = e.clipboardData?.items;
      if (!items) return;
      const files = [];
      for (let i = 0; i < items.length; i++) {
        if (items[i].type.startsWith("image/")) {
          const file = items[i].getAsFile();
          if (file) files.push(file);
        }
      }
      if (files.length > 0) {
        handleFilesSelected(files);
      }
    });
  }

  renderRoute();
  initQuotaModule();
  initMarkdownViewer();
  if (window.Phase3 && typeof window.Phase3.init === "function") {
    window.Phase3.init();
  }

  // Handle PWA shortcut action query params e.g. /?action=new (reuses urlParams declared above)
  if (urlParams.get("action") === "new") {
    window.history.replaceState({}, document.title, window.location.pathname + window.location.hash);
    setTimeout(() => {
      openNewSheet();
    }, 150);
  }
}

if (document.readyState === "loading") {
  window.addEventListener("DOMContentLoaded", initApp);
} else {
  initApp();
}
