// Phase 3 Native Feature Pack for Web & PWA
// Coordinates: @ context mentions, streaming dictation, permissions preset & amber badge,
// 5-tab Tools Board (MCP toggles, Skills + Memories CRUD, Plugins, Automations create/delete, Terminals/Tasks),
// Worktree/Clone, Suggested Responses, Fork, Narration playback, <agent-embed>/sidecar:// bridge, Git branch/discard.

(function () {
  const PERM_CHIP_STORAGE_KEY = "agy_show_input_bar_perm_chip";
  const CONFIRM_STOP_STORAGE_KEY = "agy_confirm_before_stop";
  const PERM_WRENCH_SVG = `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round"><path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z"></path></svg>`;
  const PERM_BOLT_SVG = `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"></polygon></svg>`;
  const PERM_CHIP_ICONS = {
    strict: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"></path><path d="m9 12 2 2 4-4"></path></svg>`,
    default: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"></path></svg>`,
    auto: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="m12 3-1.912 5.813a2 2 0 0 1-1.275 1.275L3 12l5.813 1.912a2 2 0 0 1 1.275 1.275L12 21l1.912-5.813a2 2 0 0 1 1.275-1.275L21 12l-5.813-1.912a2 2 0 0 1-1.275-1.275L12 3Z"></path></svg>`,
    turbo: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"></polygon></svg>`,
  };
  const tr = (s) => (typeof t === "function" ? t(s) : s);

  const Phase3 = {
    permissionState: { mode: "strict", preset: "strict", label: "请求审批 (沙箱)", isUnlocked: false, consolidatedPresets: true },
    globalPermissionState: { mode: "strict", preset: "strict", label: "请求审批 (沙箱)", isUnlocked: false, consolidatedPresets: true },
    conversationPermissionState: null,
    localDraftPermissionMode: null,
    showInputBarPermissionChip: (() => {
      try {
        return localStorage.getItem(PERM_CHIP_STORAGE_KEY) === "1";
      } catch (_) {
        return false;
      }
    })(),
    confirmBeforeStop: (() => {
      try {
        return localStorage.getItem(CONFIRM_STOP_STORAGE_KEY) === "1";
      } catch (_) {
        return false;
      }
    })(),
    shouldConfirmBeforeStop() {
      return Boolean(this.confirmBeforeStop);
    },
    permissionRequestGen: 0,
    contextItems: [], // Selected @ mentions for active draft
    mentionItems: [],
    mentionOpen: false,
    suggestedResponses: [],
    suggestedResponseSource: "",
    dismissedPredictedSuggestion: null,
    toolsTab: "mcp",
    memories: [],
    terminals: [],
    activeTerminalWs: null,
    activeTerminalId: "",
    terminalLogs: {},
    narrationAudio: null,
    narrationBlobUrl: "",
    dictateWs: null,
    dictateCtx: null,
    dictateStream: null,
    isDictating: false,
    workspaceNotes: (() => {
      try {
        return JSON.parse(localStorage.getItem("agy_workspace_notes") || "{}");
      } catch (_) {
        return {};
      }
    })(),

    _initialized: false,

    init() {
      if (this._initialized) return;
      this._initialized = true;
      this.ensureOverlays();
      this.bindChatToolsButton();
      this.bindPermissionsSettings();
      this.bindNewSheetExtras();
      this.bindMentionTriggers();
      this.bindSuggestedResponsesVisibility();
      this.bindDictationLongPress();
      this.bindAgentEmbedBridge();
      this.bindSidecarLinks();
      this.renderPermissionUI();
      this.fetchGlobalPermissions();
      if (typeof activeCascadeId === "string" && activeCascadeId) {
        this.fetchConversationPermissions(activeCascadeId);
      }
      this._lastPermVisRefreshAt = Date.now();
      document.addEventListener("visibilitychange", () => {
        if (document.visibilityState !== "visible") return;
        const now = Date.now();
        if (now - (this._lastPermVisRefreshAt || 0) < 30000) return;
        this._lastPermVisRefreshAt = now;
        if (typeof activeCascadeId === "string" && activeCascadeId) {
          this.fetchConversationPermissions(activeCascadeId);
        } else {
          this.fetchGlobalPermissions();
        }
      });
    },

    // --- 1. Permissions (Global Default + Per-Conversation Desktop Sync) ---
    canonicalPermissionMode(raw) {
      const m = String(raw || "").trim().toLowerCase();
      if (m === "strict" || m === "default" || m === "auto" || m === "turbo") return m;
      if (m === "sandbox") return "default";
      if (m === "smart_auto") return "auto";
      return "strict";
    },

    effectivePermissionMode(st) {
      const m = String(st?.mode || "").trim().toLowerCase();
      if (m === "strict" || m === "default" || m === "auto" || m === "turbo") return m;
      const p = String(st?.preset || "strict").trim().toLowerCase();
      if (p === "sandbox") return "default";
      if (p === "smart_auto") return "auto";
      if (p === "auto") return "turbo";
      return "strict";
    },

    isConsolidatedPermissions() {
      for (const st of [this.conversationPermissionState, this.globalPermissionState, this.permissionState]) {
        if (st && typeof st.consolidatedPresets === "boolean") {
          return st.consolidatedPresets;
        }
      }
      return true;
    },

    showSandboxInPermissionLabels() {
      for (const st of [this.conversationPermissionState, this.globalPermissionState, this.permissionState]) {
        if (!st) continue;
        if (String(st.source || "").trim().toLowerCase() === "cli-settings") {
          return st.enableTerminalSandbox !== false;
        }
        if (typeof st.source === "string" && st.source.trim() !== "") {
          return true;
        }
      }
      return true;
    },

    permissionModeLabel(mode) {
      const m = this.canonicalPermissionMode(mode);
      const showSandbox = this.showSandboxInPermissionLabels();
      if (this.isConsolidatedPermissions() && (m === "strict" || m === "default")) {
        return showSandbox ? tr("请求审批 (沙箱)") : tr("请求审批");
      }
      switch (m) {
        case "default": return tr("默认沙箱");
        case "auto": return showSandbox ? tr("智能自动 (沙箱)") : tr("智能自动");
        case "turbo": return tr("Turbo 全自动 (无沙箱)");
        default: return tr("严格审批");
      }
    },

    permissionCompactLabel(mode) {
      const m = this.canonicalPermissionMode(mode);
      if (this.isConsolidatedPermissions() && (m === "strict" || m === "default")) {
        return tr("请求审批");
      }
      switch (m) {
        case "default": return tr("默认沙箱");
        case "auto": return tr("智能自动");
        case "turbo": return "Turbo";
        default: return tr("严格审批");
      }
    },

    isDraftConversation() {
      return (!activeCascadeId || String(activeCascadeId).trim() === "") && Boolean(typeof activeDraftSession !== "undefined" && activeDraftSession);
    },

    currentGlobalMode() {
      const cid = typeof activeCascadeId === "string" ? activeCascadeId : "";
      if (cid && this.conversationPermissionState && this.conversationPermissionState.cascadeId === cid && this.conversationPermissionState.globalMode) {
        return this.canonicalPermissionMode(this.conversationPermissionState.globalMode);
      }
      return this.effectivePermissionMode(this.globalPermissionState);
    },

    currentEffectiveMode() {
      if (this.isDraftConversation() && this.localDraftPermissionMode) {
        return this.canonicalPermissionMode(this.localDraftPermissionMode);
      }
      const cid = typeof activeCascadeId === "string" ? activeCascadeId : "";
      if (cid && this.conversationPermissionState && this.conversationPermissionState.cascadeId === cid) {
        return this.effectivePermissionMode(this.conversationPermissionState);
      }
      return this.currentGlobalMode();
    },

    isCurrentConversationOverridden() {
      if (this.isDraftConversation()) {
        return Boolean(this.localDraftPermissionMode);
      }
      const cid = typeof activeCascadeId === "string" ? activeCascadeId : "";
      if (cid && this.conversationPermissionState && this.conversationPermissionState.cascadeId === cid) {
        return Boolean(this.conversationPermissionState.isCascadeOverride);
      }
      return false;
    },

    async fetchPermissions() {
      if (typeof activeCascadeId === "string" && activeCascadeId) {
        return this.fetchConversationPermissions(activeCascadeId);
      }
      return this.fetchGlobalPermissions();
    },

    async fetchGlobalPermissions() {
      try {
        const res = await fetch("/gateway/permissions");
        if (!res.ok) return;
        const st = await res.json();
        this.globalPermissionState = st;
        this.permissionState = st;
        this.renderPermissionUI();
      } catch (_) {}
    },

    async fetchConversationPermissions(cascadeId) {
      const cid = String(cascadeId || "").trim();
      const gen = ++this.permissionRequestGen;
      if (!cid) {
        await this.fetchGlobalPermissions();
        return;
      }
      try {
        let res = await fetch(`/gateway/cascade/permissions?cascadeId=${encodeURIComponent(cid)}`);
        if (res.status === 404) {
          res = await fetch("/gateway/permissions");
        }
        if (!res.ok) return;
        const st = await res.json();
        if (gen !== this.permissionRequestGen) return;
        if (typeof activeCascadeId === "string" && activeCascadeId !== cid) return;
        const normalizedSt = Object.assign({}, st, { cascadeId: st.cascadeId || cid });
        this.conversationPermissionState = normalizedSt;
        this.permissionState = normalizedSt;
        if (st.globalMode || !st.isCascadeOverride) {
          const gMode = st.globalMode ? this.canonicalPermissionMode(st.globalMode) : this.effectivePermissionMode(st);
          this.globalPermissionState = {
            mode: gMode,
            preset: gMode === "strict" ? "strict" : (gMode === "default" ? "sandbox" : (gMode === "auto" ? "smart_auto" : "auto")),
            label: st.globalLabel || this.permissionModeLabel(gMode),
            isUnlocked: gMode !== "strict",
            consolidatedPresets: typeof st.consolidatedPresets === "boolean" ? st.consolidatedPresets : this.isConsolidatedPermissions(),
            source: st.source || this.globalPermissionState?.source || "",
            enableTerminalSandbox: typeof st.enableTerminalSandbox === "boolean" ? st.enableTerminalSandbox : this.globalPermissionState?.enableTerminalSandbox,
          };
        }
        this.renderPermissionUI();
      } catch (_) {}
    },

    onConversationChanged(cascadeId, isDraft = false) {
      const cid = String(cascadeId || "").trim();
      document.getElementById("phase3-perm-menu")?.classList.add("hidden");
      this.closeExpandedComposer?.();
      this.localDraftPermissionMode = null;
      if (!cid) {
        this.conversationPermissionState = null;
        this.renderPermissionUI();
        if (isDraft) {
          this.fetchGlobalPermissions();
        }
        return;
      }
      if (this.conversationPermissionState && this.conversationPermissionState.cascadeId !== cid) {
        this.conversationPermissionState = null;
      }
      this.renderPermissionUI();
      this.fetchConversationPermissions(cid);
    },

    async setPermissionPreset(modeOrPreset) {
      return this.setGlobalPermissionPreset(modeOrPreset);
    },

    async setGlobalPermissionPreset(modeOrPreset) {
      const normalized = this.canonicalPermissionMode(modeOrPreset);
      if (normalized === "turbo") {
        const msg = tr("开启「全自动 (无沙箱)」后 Agent 将自动执行终端命令并访问工作区外文件（同步作用于桌面端全部会话）。确定开启吗？");
        if (!(await window.MgyDialog.confirm(msg, { destructive: true }))) {
          this.renderPermissionUI();
          return;
        }
      }
      const legacyPreset = normalized === "strict"
        ? "strict"
        : (normalized === "default" ? "sandbox" : (normalized === "auto" ? "smart_auto" : "auto"));
      try {
        const res = await fetch("/gateway/permissions", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ mode: normalized, preset: legacyPreset }),
        });
        const st = await res.json();
        if (!res.ok || st.ok === false) throw new Error(st.error || tr("切换失败"));
        this.globalPermissionState = st;
        this.permissionState = st;
        if (typeof activeCascadeId === "string" && activeCascadeId) {
          if (this.conversationPermissionState && this.conversationPermissionState.cascadeId === activeCascadeId) {
            this.conversationPermissionState.globalMode = this.effectivePermissionMode(st);
            this.conversationPermissionState.globalLabel = st.label || this.permissionModeLabel(normalized);
            if (!this.conversationPermissionState.isCascadeOverride) {
              this.conversationPermissionState.mode = this.effectivePermissionMode(st);
              this.conversationPermissionState.label = st.label || this.permissionModeLabel(normalized);
              this.conversationPermissionState.isUnlocked = Boolean(st.isUnlocked);
            }
          }
        }
        this.renderPermissionUI();
        const label = this.permissionModeLabel(normalized);
        showToast?.(tr("全局默认权限已切换为「%s」").replace("%s", label));
      } catch (err) {
        showToast?.(tr("切换权限失败: ") + err.message, 2800);
      }
    },

    async setConversationPermissionMode(modeOrEmpty) {
      const raw = String(modeOrEmpty || "").trim().toLowerCase();
      const normalized = raw ? this.canonicalPermissionMode(raw) : "";
      const cidForShareCheck = typeof activeCascadeId === "string" ? activeCascadeId.trim() : "";
      const effectiveTarget = normalized || this.currentGlobalMode();
      if (cidForShareCheck && window.GuestShareHost?.hasActiveShare?.(cidForShareCheck) && (effectiveTarget === "auto" || effectiveTarget === "turbo")) {
        const confirmed = await window.GuestShareHost.confirmElevatedPermissionIfShared(cidForShareCheck, effectiveTarget);
        if (!confirmed) return;
      } else if (normalized === "turbo") {
        const msg = tr("开启当前会话的「全自动 (无沙箱)」后，Agent 在本会话中将自动执行终端命令并访问工作区外文件（仅影响当前会话，不影响其他会话）。确定开启吗？");
        if (!(await window.MgyDialog.confirm(msg, { destructive: true }))) return;
      }

      if (this.isDraftConversation()) {
        this.localDraftPermissionMode = normalized || null;
        this.renderPermissionUI();
        if (normalized) {
          showToast?.(tr("当前会话权限已切换为「%s」").replace("%s", this.permissionModeLabel(normalized)));
        } else {
          showToast?.(tr("当前会话已恢复跟随全局默认"));
        }
        return;
      }

      const cid = typeof activeCascadeId === "string" ? activeCascadeId.trim() : "";
      if (!cid) {
        return this.setGlobalPermissionPreset(normalized || "strict");
      }

      const gen = ++this.permissionRequestGen;
      try {
        const res = await fetch("/gateway/cascade/permissions", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ cascadeId: cid, mode: normalized }),
        });
        if (res.status === 404) {
          throw new Error(tr("当前网关版本不支持单会话权限，请先更新本机 mgy 网关"));
        }
        const st = await res.json();
        if (!res.ok || st.ok === false) throw new Error(st.error || tr("切换失败"));
        if (gen !== this.permissionRequestGen || activeCascadeId !== cid) return;
        this.conversationPermissionState = Object.assign({}, st, { cascadeId: st.cascadeId || cid });
        this.permissionState = this.conversationPermissionState;
        if (st.globalMode) {
          const gMode = this.canonicalPermissionMode(st.globalMode);
          this.globalPermissionState = {
            mode: gMode,
            preset: gMode === "strict" ? "strict" : (gMode === "default" ? "sandbox" : (gMode === "auto" ? "smart_auto" : "auto")),
            label: st.globalLabel || this.permissionModeLabel(gMode),
            isUnlocked: gMode !== "strict",
            consolidatedPresets: typeof st.consolidatedPresets === "boolean" ? st.consolidatedPresets : this.isConsolidatedPermissions(),
            source: st.source || this.globalPermissionState?.source || "",
            enableTerminalSandbox: typeof st.enableTerminalSandbox === "boolean" ? st.enableTerminalSandbox : this.globalPermissionState?.enableTerminalSandbox,
          };
        }
        this.renderPermissionUI();
        window.GuestShareHost?.syncLivePermissionMode?.(cid, this.currentEffectiveMode());
        const isRunning = typeof isCascadeRunning === "function" && isCascadeRunning(cid);
        if (!normalized) {
          showToast?.(tr("当前会话已恢复跟随全局默认") + (isRunning ? tr("（下轮生效）") : ""));
        } else {
          const label = this.permissionModeLabel(normalized);
          showToast?.(tr("当前会话权限已切换为「%s」").replace("%s", label) + (isRunning ? tr("（下轮生效）") : ""));
        }
      } catch (err) {
        showToast?.(tr("切换权限失败: ") + err.message, 2800);
      }
    },

    async applyDraftPermissionToCascade(cascadeId, mode) {
      const cid = String(cascadeId || "").trim();
      const normalized = this.canonicalPermissionMode(mode);
      if (!cid || !mode) return;
      const res = await fetch("/gateway/cascade/permissions", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ cascadeId: cid, mode: normalized }),
      });
      if (res.status === 404) {
        throw new Error(tr("当前网关版本不支持单会话权限，请先更新本机 mgy 网关"));
      }
      const st = await res.json();
      if (!res.ok || st.ok === false) {
        throw new Error(st.error || tr("应用会话权限失败"));
      }
      this.conversationPermissionState = Object.assign({}, st, { cascadeId: st.cascadeId || cid });
      this.permissionState = this.conversationPermissionState;
    },

    applyPermissionState(st) {
      if (!st) return;
      this.globalPermissionState = st;
      this.permissionState = st;
      this.renderPermissionUI();
    },

    renderPermissionUI() {
      const globalMode = this.currentGlobalMode();
      const effectiveMode = this.currentEffectiveMode();
      const isOverridden = this.isCurrentConversationOverridden();

      // 1. Settings main page summary
      const summaryEl = document.getElementById("settings-permission-summary");
      if (summaryEl) {
        summaryEl.textContent = this.permissionModeLabel(globalMode);
      }

      // 2. Settings subpage radio rows + chip toggle (Antigravity 2.39.0: hide legacy default row when consolidated)
      const consolidated = this.isConsolidatedPermissions();
      const showSandbox = this.showSandboxInPermissionLabels();
      const effectiveGlobal = consolidated && globalMode === "default" ? "strict" : globalMode;
      document.querySelectorAll("#settings-perm-options-list .perm-option-row").forEach((row) => {
        const permId = row.getAttribute("data-global-perm");
        if (permId === "default") {
          row.classList.toggle("hidden", consolidated);
        }
        if (permId === "strict") {
          const lbl = row.querySelector(".cell-label");
          const desc = row.querySelector(".compact-subdesc");
          if (lbl) lbl.textContent = consolidated ? (showSandbox ? tr("请求审批 (沙箱)") : tr("请求审批")) : tr("严格审批");
          if (desc) desc.textContent = (consolidated && showSandbox) ? tr("沙箱内自动运行命令，敏感操作前询问") : tr("命令与文件修改前均需确认");
        }
        if (permId === "auto") {
          const lbl = row.querySelector(".cell-label");
          const desc = row.querySelector(".compact-subdesc");
          if (lbl) lbl.textContent = showSandbox ? tr("智能自动 (沙箱)") : tr("智能自动");
          if (desc) desc.textContent = showSandbox ? tr("在终端沙箱保护下自动推进") : tr("自动判断并放行常规命令");
        }
        if (permId === "turbo") {
          const lbl = row.querySelector(".cell-label");
          if (lbl) lbl.textContent = tr("Turbo 全自动 (无沙箱)");
        }
        const active = permId === effectiveGlobal;
        row.classList.toggle("active", active);
        row.setAttribute("aria-checked", active ? "true" : "false");
      });
      const chipToggle = document.getElementById("settings-show-input-perm-chip");
      if (chipToggle) {
        chipToggle.checked = Boolean(this.showInputBarPermissionChip);
      }
      const confirmStopToggle = document.getElementById("settings-confirm-before-stop");
      if (confirmStopToggle) {
        confirmStopToggle.checked = Boolean(this.confirmBeforeStop);
      }

      // 3. Chat top-right tools button
      const toolsBtn = document.getElementById("btn-chat-tools");
      if (toolsBtn) {
        const isTurbo = effectiveMode === "turbo";
        toolsBtn.classList.toggle("is-perm-turbo", isTurbo);
        toolsBtn.classList.toggle("is-perm-override", isOverridden && !isTurbo);
        const wantIcon = isTurbo ? "bolt" : "wrench";
        if (toolsBtn.dataset.permIcon !== wantIcon) {
          toolsBtn.dataset.permIcon = wantIcon;
          toolsBtn.innerHTML = isTurbo ? PERM_BOLT_SVG : PERM_WRENCH_SVG;
        }
        const rawTitle = `工具与任务 (${this.permissionModeLabel(effectiveMode)}，长按/右键快切权限)`;
        toolsBtn.title = tr(rawTitle);
      }

      // 4. Optional input-bar single-session permission chip (default OFF)
      const chip = document.getElementById("btn-perm-chip");
      if (chip) {
        const chipMode = consolidated && effectiveMode === "default" ? "strict" : effectiveMode;
        chip.classList.toggle("hidden", !this.showInputBarPermissionChip);
        chip.classList.toggle("is-overridden", isOverridden);
        chip.classList.remove("perm-mode-strict", "perm-mode-default", "perm-mode-auto", "perm-mode-turbo");
        chip.classList.add(`perm-mode-${chipMode}`);
        const iconEl = document.getElementById("perm-chip-icon");
        if (iconEl) iconEl.innerHTML = PERM_CHIP_ICONS[chipMode] || PERM_CHIP_ICONS.strict;
        const textEl = document.getElementById("perm-chip-text");
        if (textEl) textEl.textContent = this.permissionCompactLabel(chipMode);
        const dotEl = document.getElementById("perm-chip-dot");
        if (dotEl) dotEl.classList.toggle("hidden", !isOverridden);
      }
    },

    openPermMenu(anchorRect, preferredPlacement = "below") {
      window.MgyDiscoveryTips?.markChatToolsPermissionSeen?.();
      const menu = document.getElementById("phase3-perm-menu");
      if (!menu) return;
      const cur = this.currentEffectiveMode();
      const globalMode = this.currentGlobalMode();
      const isOverridden = this.isCurrentConversationOverridden();
      const globalCompact = this.permissionCompactLabel(globalMode);

      const consolidated = this.isConsolidatedPermissions();
      const showSandbox = this.showSandboxInPermissionLabels();
      const strictTitle = showSandbox ? tr("请求审批 (沙箱)") : tr("请求审批");
      const strictSub = showSandbox ? tr("沙箱内自动运行命令，敏感操作前询问") : tr("命令与文件修改前均需确认");
      const autoTitle = showSandbox ? tr("智能自动 (沙箱)") : tr("智能自动");
      const autoSub = showSandbox ? tr("在终端沙箱保护下自动推进") : tr("自动判断并放行常规命令");
      const presets = consolidated
        ? [
            { id: "strict", title: strictTitle, sub: strictSub },
            { id: "auto", title: autoTitle, sub: autoSub },
            { id: "turbo", title: tr("Turbo 全自动 (无沙箱)"), sub: tr("关闭终端沙箱并自动放行命令与跨区写入") },
          ]
        : [
            { id: "strict", title: tr("严格审批"), sub: tr("命令与文件修改前均需确认") },
            { id: "default", title: tr("默认沙箱"), sub: tr("安全命令自动执行，其余需确认") },
            { id: "auto", title: autoTitle, sub: autoSub },
            { id: "turbo", title: tr("Turbo 全自动 (无沙箱)"), sub: tr("关闭终端沙箱并自动放行命令与跨区写入") },
          ];
      const isTurnRunning = typeof isCascadeRunning === "function" && activeCascadeId && isCascadeRunning(activeCascadeId);
      const runningHint = isTurnRunning ? `<div style="font-size:11px;color:#f59e0b;margin-top:2px;font-weight:500;">${escapeHtml(tr("运行中 · 切换下轮生效"))}</div>` : "";
      const followTitle = tr("跟随全局默认 (%s)").replace("%s", globalCompact);
      const followSub = tr("同步桌面端全局默认权限");

      const effectiveCur = consolidated && cur === "default" ? "strict" : cur;
      const swarmMgr = window.SwarmManager || (typeof SwarmManager !== "undefined" ? SwarmManager : null);
      const swarmBrief = menu.dataset.anchor === "tools" && swarmMgr?.getBrief ? swarmMgr.getBrief() : null;
      const swarmBannerVisible = Boolean(swarmBrief && swarmMgr?.isBannerVisible?.());
      const swarmStatusTag = swarmBrief
        ? (Number(swarmBrief.attentionCount || 0) > 0
            ? `!${swarmBrief.attentionCount}`
            : (Number(swarmBrief.workingCount || 0) > 0
                ? `${swarmBrief.workingCount}/${swarmBrief.totalMembers}`
                : tr("已静默")))
        : "";
      const swarmSubmenuHtml = swarmBrief
        ? `
          <button type="button" class="p3-pop-item" id="p3-swarm-submenu-toggle" aria-expanded="false" style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
            <span class="p3-pop-label">${escapeHtml(`${tr("蜂群协作")} · ${swarmStatusTag}`)}</span>
            <span id="p3-swarm-submenu-caret" style="font-size:12px;opacity:0.65;">▸</span>
          </button>
          <div id="p3-swarm-submenu-body" class="hidden" style="padding-inline-start:12px;">
            <button type="button" class="p3-pop-item" data-swarm-act="open">
              <div class="p3-pop-label">${escapeHtml(tr("打开蜂群看板"))}</div>
            </button>
            <button type="button" class="p3-pop-item" data-swarm-act="toggle-banner">
              <div class="p3-pop-label">${escapeHtml(swarmBannerVisible ? tr("隐藏顶部蜂群横幅") : tr("显示顶部蜂群横幅"))}</div>
            </button>
          </div>
          <div class="p3-pop-divider"></div>
        `
        : "";
      menu.innerHTML = swarmSubmenuHtml + `
        <div class="p3-pop-title">${escapeHtml(tr("当前对话审核模式"))}${runningHint}</div>
        <button type="button" class="p3-pop-item ${!isOverridden ? "active" : ""}" data-conv-perm="">
          <div>
            <div class="p3-pop-label">${escapeHtml(followTitle)}${!isOverridden ? " ✓" : ""}</div>
            <div class="p3-pop-sub">${escapeHtml(followSub)}</div>
          </div>
        </button>
        <div class="p3-pop-divider"></div>
      ` + presets.map((p) => {
        const selected = isOverridden && effectiveCur === p.id;
        return `
          <button type="button" class="p3-pop-item ${selected ? "active" : ""}" data-conv-perm="${p.id}">
            <div>
              <div class="p3-pop-label">${escapeHtml(p.title)}${selected ? " ✓" : ""}</div>
              <div class="p3-pop-sub">${escapeHtml(p.sub)}</div>
            </div>
          </button>`;
      }).join("");

      menu.classList.remove("hidden");
      if (preferredPlacement === "above" && anchorRect) {
        menu.style.top = "auto";
        menu.style.right = "auto";
        const menuWidth = menu.offsetWidth || Math.min(296, window.innerWidth - 24);
        const bottom = Math.max(12, window.innerHeight - anchorRect.top + 8);
        const left = Math.min(Math.max(12, anchorRect.left), Math.max(12, window.innerWidth - menuWidth - 12));
        menu.style.bottom = `${bottom}px`;
        menu.style.left = `${left}px`;
      } else if (preferredPlacement === "below-left" && anchorRect) {
        menu.style.bottom = "auto";
        menu.style.right = "auto";
        const menuWidth = menu.offsetWidth || Math.min(296, window.innerWidth - 24);
        const top = Math.min((anchorRect.bottom || 56) + 6, Math.max(56, window.innerHeight - 310));
        const isRtl = document.documentElement?.dir === "rtl";
        const idealLeft = isRtl ? ((anchorRect.right ?? anchorRect.left) - menuWidth) : anchorRect.left;
        const left = Math.min(Math.max(12, idealLeft), Math.max(12, window.innerWidth - menuWidth - 12));
        menu.style.top = `${top}px`;
        menu.style.left = `${left}px`;
      } else {
        menu.style.bottom = "auto";
        menu.style.left = "auto";
        const top = Math.min((anchorRect?.bottom || 56) + 8, Math.max(56, window.innerHeight - 310));
        menu.style.top = `${top}px`;
        menu.style.right = "12px";
      }

      menu.querySelector("#p3-swarm-submenu-toggle")?.addEventListener("click", (e) => {
        e.stopPropagation();
        const sub = menu.querySelector("#p3-swarm-submenu-body");
        const caret = menu.querySelector("#p3-swarm-submenu-caret");
        if (!sub) return;
        const expanded = sub.classList.toggle("hidden") === false;
        e.currentTarget.setAttribute("aria-expanded", expanded ? "true" : "false");
        if (caret) caret.textContent = expanded ? "▾" : "▸";
      });
      menu.querySelectorAll("[data-swarm-act]").forEach((el) => {
        el.onclick = () => {
          menu.classList.add("hidden");
          const act = el.getAttribute("data-swarm-act");
          if (act === "open") {
            swarmMgr?.toggleSwarmModal?.(true);
          } else if (act === "toggle-banner") {
            swarmMgr?.toggleBannerVisible?.(false);
          }
        };
      });
      menu.querySelectorAll("[data-conv-perm]").forEach((el) => {
        el.onclick = () => {
          menu.classList.add("hidden");
          this.setConversationPermissionMode(el.getAttribute("data-conv-perm") || "");
        };
      });
    },

    bindPermissionsSettings() {
      document.querySelectorAll("#settings-perm-options-list .perm-option-row").forEach((row) => {
        row.addEventListener("click", () => {
          const mode = row.getAttribute("data-global-perm");
          if (mode) this.setGlobalPermissionPreset(mode);
        });
      });

      const chipToggle = document.getElementById("settings-show-input-perm-chip");
      if (chipToggle) {
        chipToggle.checked = Boolean(this.showInputBarPermissionChip);
        chipToggle.addEventListener("change", () => {
          this.showInputBarPermissionChip = Boolean(chipToggle.checked);
          try {
            localStorage.setItem(PERM_CHIP_STORAGE_KEY, this.showInputBarPermissionChip ? "1" : "0");
          } catch (_) {}
          this.renderPermissionUI();
          window.syncSettingsSummaries?.();
          window.MgyUIPrefsSync?.patch?.({ showInputBarPermissionChip: this.showInputBarPermissionChip });
        });
      }

      const confirmStopToggle = document.getElementById("settings-confirm-before-stop");
      if (confirmStopToggle) {
        confirmStopToggle.checked = Boolean(this.confirmBeforeStop);
        confirmStopToggle.addEventListener("change", () => {
          this.confirmBeforeStop = Boolean(confirmStopToggle.checked);
          try {
            localStorage.setItem(CONFIRM_STOP_STORAGE_KEY, this.confirmBeforeStop ? "1" : "0");
          } catch (_) {}
          window.syncSettingsSummaries?.();
          window.MgyUIPrefsSync?.patch?.({ confirmBeforeStop: this.confirmBeforeStop });
        });
      }

      const permChip = document.getElementById("btn-perm-chip");
      if (permChip) {
        permChip.addEventListener("click", (e) => {
          e.stopPropagation();
          const menu = document.getElementById("phase3-perm-menu");
          if (menu && !menu.classList.contains("hidden") && menu.dataset.anchor === "chip") {
            menu.classList.add("hidden");
            return;
          }
          if (menu) menu.dataset.anchor = "chip";
          this.openPermMenu(permChip.getBoundingClientRect(), "above");
        });
      }
    },

    bindChatToolsButton() {
      const btn = document.getElementById("btn-chat-tools");
      if (!btn) return;
      let lpTimer = 0;
      let longPressed = false;

      const openFromTools = (anchorRect) => {
        const menu = document.getElementById("phase3-perm-menu");
        if (menu) menu.dataset.anchor = "tools";
        this.openPermMenu(anchorRect, "below");
      };

      btn.addEventListener("touchstart", () => {
        longPressed = false;
        lpTimer = setTimeout(() => {
          longPressed = true;
          triggerHaptic?.("medium");
          openFromTools(btn.getBoundingClientRect());
        }, 420);
      }, { passive: true });
      btn.addEventListener("touchend", () => clearTimeout(lpTimer));
      btn.addEventListener("touchcancel", () => clearTimeout(lpTimer));
      btn.addEventListener("contextmenu", (e) => {
        e.preventDefault();
        openFromTools(btn.getBoundingClientRect());
      });
      btn.addEventListener("click", () => {
        if (longPressed) {
          longPressed = false;
          return;
        }
        window.MgyDiscoveryTips?.dismiss?.();
        this.openToolsBoard("mcp");
      });

      document.addEventListener("click", (e) => {
        const menu = document.getElementById("phase3-perm-menu");
        if (
          menu &&
          !menu.classList.contains("hidden") &&
          !e.target.closest("#phase3-perm-menu") &&
          !e.target.closest("#btn-chat-tools") &&
          !e.target.closest("#btn-perm-chip") &&
          !e.target.closest('[data-share-act="mode-collaborate"]')
        ) {
          menu.classList.add("hidden");
        }
      });
    },

    // --- 2. 5-Tab Tools & Tasks Board (`MCP | 技能 | 插件 | 定时 | 任务`) ---
    ensureOverlays() {
      if (!document.getElementById("phase3-perm-menu")) {
        const pm = document.createElement("div");
        pm.id = "phase3-perm-menu";
        pm.className = "p3-popover-menu hidden";
        document.body.appendChild(pm);
      }
      if (!document.getElementById("sheet-tools")) {
        const sheet = document.createElement("div");
        sheet.id = "sheet-tools";
        sheet.className = "ios-sheet-overlay hidden";
        sheet.innerHTML = `
          <div class="ios-sheet-card p3-tools-card">
            <div class="sheet-grabber"></div>
            <div class="sheet-header">
              <button id="btn-tools-refresh" class="sheet-header-btn" type="button">刷新</button>
              <h2 class="sheet-title">工具与任务</h2>
              <button id="btn-tools-close" class="sheet-header-btn primary" type="button">完成</button>
            </div>
            <div class="p3-tab-bar" id="tools-tab-bar">
              <button type="button" class="p3-tab active" data-tab="mcp">MCP</button>
              <button type="button" class="p3-tab" data-tab="skills">技能</button>
              <button type="button" class="p3-tab" data-tab="plugins">插件</button>
              <button type="button" class="p3-tab" data-tab="automations">定时</button>
              <button type="button" class="p3-tab" data-tab="tasks">任务</button>
            </div>
            <div id="tools-tab-body" class="sheet-body p3-tools-body"></div>
          </div>`;
        document.body.appendChild(sheet);
        sheet.addEventListener("click", (e) => {
          if (e.target === sheet) this.closeToolsBoard();
        });
        document.getElementById("btn-tools-close")?.addEventListener("click", () => this.closeToolsBoard());
        document.getElementById("btn-tools-refresh")?.addEventListener("click", () => this.renderToolsTab(true));
        sheet.querySelectorAll("#tools-tab-bar .p3-tab").forEach((t) => {
          t.addEventListener("click", () => {
            const nextTab = t.getAttribute("data-tab") || "mcp";
            if (this.toolsTab === "tasks" && nextTab !== "tasks") {
              this._closeActiveTerminalStream();
            }
            this.toolsTab = nextTab;
            sheet.querySelectorAll("#tools-tab-bar .p3-tab").forEach((x) => x.classList.toggle("active", x === t));
            this.renderToolsTab(false);
          });
        });
      }
      if (!document.getElementById("narration-bar")) {
        const nb = document.createElement("div");
        nb.id = "narration-bar";
        nb.className = "p3-narration-bar hidden";
        const trNarr = (s) => (typeof t === "function" ? t(s) : s);
        nb.innerHTML = `
          <span class="p3-narr-title" id="narration-title">${escapeHtml(trNarr("🔊 正在播报…"))}</span>
          <button type="button" id="btn-narr-toggle" class="p3-narr-btn">${escapeHtml(trNarr("暂停"))}</button>
          <button type="button" id="btn-narr-close" class="p3-narr-btn">✕</button>`;
        document.body.appendChild(nb);
        document.getElementById("btn-narr-close")?.addEventListener("click", () => this.stopNarration());
        document.getElementById("btn-narr-toggle")?.addEventListener("click", () => {
          if (this.narrationAudio) {
            if (this.narrationAudio.paused) {
              this.narrationAudio.play();
              document.getElementById("btn-narr-toggle").textContent = typeof t === "function" ? t("暂停") : "暂停";
            } else {
              this.narrationAudio.pause();
              document.getElementById("btn-narr-toggle").textContent = typeof t === "function" ? t("继续") : "继续";
            }
          }
        });
      }
      if (!document.getElementById("sheet-sidecar-web")) {
        const sc = document.createElement("div");
        sc.id = "sheet-sidecar-web";
        sc.className = "ios-sheet-overlay hidden";
        sc.innerHTML = `
          <div class="ios-sheet-card p3-sidecar-card">
            <div class="sheet-grabber"></div>
            <div class="sheet-header">
              <div class="p3-sidecar-header-left">
                <button id="btn-dev-preview-pick" class="sheet-header-btn p3-el-pick-btn hidden" type="button" title="${escapeHtml(typeof t === "function" ? t("选择网页元素") : "选择网页元素")}" aria-label="${escapeHtml(typeof t === "function" ? t("选择网页元素") : "选择网页元素")}">
                  <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="7"/><line x1="12" y1="2" x2="12" y2="6"/><line x1="12" y1="18" x2="12" y2="22"/><line x1="2" y1="12" x2="6" y2="12"/><line x1="18" y1="12" x2="22" y2="12"/></svg>
                </button>
                <button id="btn-sidecar-web-expand" class="sheet-header-btn p3-el-pick-btn mgy-desktop-expand-btn" type="button" title="${escapeHtml(typeof t === "function" ? t("全屏查看") : "全屏查看")}" aria-label="${escapeHtml(typeof t === "function" ? t("全屏查看") : "全屏查看")}" aria-pressed="false">
                  <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M8 3H5a2 2 0 0 0-2 2v3m18 0V5a2 2 0 0 0-2-2h-3m0 18h3a2 2 0 0 0 2-2v-3M3 16v3a2 2 0 0 0 2 2h3"></path></svg>
                </button>
              </div>
              <h2 class="sheet-title" id="sidecar-web-title">Sidecar 界面</h2>
              <button id="btn-sidecar-web-close" class="sheet-header-btn primary" type="button">关闭</button>
            </div>
            <div class="p3-sidecar-frame-wrap">
              <iframe id="sidecar-web-frame" class="p3-sidecar-frame" src="about:blank"></iframe>
              <div id="p3-el-picker-bar" class="p3-el-picker-bar hidden"></div>
            </div>
          </div>`;
        document.body.appendChild(sc);
        sc.addEventListener("click", (e) => {
          if (e.target === sc) this.closeSidecarSheet();
        });
        document.getElementById("btn-sidecar-web-close")?.addEventListener("click", () => this.closeSidecarSheet());
        document.getElementById("btn-dev-preview-pick")?.addEventListener("click", () => this.toggleDevPreviewElementPicker());
        const toggleSidecarExpand = () => {
          const card = sc.querySelector(".p3-sidecar-card");
          const expBtn = document.getElementById("btn-sidecar-web-expand");
          const next = !card?.classList.contains("is-expanded");
          card?.classList.toggle("is-expanded", next);
          if (expBtn) {
            expBtn.classList.toggle("active", next);
            expBtn.setAttribute("aria-pressed", next ? "true" : "false");
          }
        };
        document.getElementById("btn-sidecar-web-expand")?.addEventListener("click", toggleSidecarExpand);
        sc.querySelector(".sheet-header")?.addEventListener("dblclick", (e) => {
          if (e.target.closest("button")) return;
          toggleSidecarExpand();
        });
        const scFrame = document.getElementById("sidecar-web-frame");
        const scWrap = sc.querySelector(".p3-sidecar-frame-wrap");
        if (scFrame && scWrap && typeof window.MgyPreviewZoom?.attachIframeZoom === "function") {
          this._sidecarZoom = window.MgyPreviewZoom.attachIframeZoom({
            name: "sidecar-web",
            overlayEl: sc,
            wrapEl: scWrap,
            frameEl: scFrame,
            isActiveFn: () => !sc.classList.contains("hidden"),
            bindSameOrigin: true,
          });
        }
        scFrame?.addEventListener("load", () => {
          if (this._elPicker?.active && this._elPicker?.isDevPreview) {
            this._attachDevPreviewPickerToFrame();
          }
        });
      }
      if (!document.getElementById("sheet-subagent-detail")) {
        const sd = document.createElement("div");
        sd.id = "sheet-subagent-detail";
        sd.className = "ios-sheet-overlay hidden";
        sd.innerHTML = `
          <div class="ios-sheet-card p3-subagent-card">
            <div class="sheet-grabber"></div>
            <div class="sheet-header">
              <div style="width:48px"></div>
              <h2 class="sheet-title" id="subagent-detail-title">子代理协作</h2>
              <button id="btn-subagent-detail-close" class="sheet-header-btn primary" type="button">完成</button>
            </div>
            <div id="subagent-detail-body" class="sheet-body p3-tools-body"></div>
          </div>`;
        document.body.appendChild(sd);
        sd.addEventListener("click", (e) => {
          if (e.target === sd) sd.classList.add("hidden");
        });
        document.getElementById("btn-subagent-detail-close")?.addEventListener("click", () => sd.classList.add("hidden"));
      }
    },

    openToolsBoard(tab = "mcp") {
      this.ensureOverlays();
      this.toolsTab = tab || "mcp";
      const sheet = document.getElementById("sheet-tools");
      if (!sheet) return;
      sheet.querySelectorAll("#tools-tab-bar .p3-tab").forEach((t) => {
        t.classList.toggle("active", t.getAttribute("data-tab") === this.toolsTab);
      });
      sheet.classList.remove("hidden");
      this.renderToolsTab(false);
    },

    openAutomationDetail(sidecarId) {
      this._creatingAutomation = false;
      this._selectedAutomationId = String(sidecarId || "").trim() || null;
      this.openToolsBoard("automations");
    },

    _closeActiveTerminalStream() {
      this._termStreamSeq = (this._termStreamSeq || 0) + 1;
      this.activeTerminalId = null;
      if (this.activeTerminalWs) {
        const oldWs = this.activeTerminalWs;
        this.activeTerminalWs = null;
        oldWs.onmessage = null;
        oldWs.onerror = null;
        oldWs.onclose = null;
        try { oldWs.close(); } catch (_) {}
      }
    },

    closeToolsBoard() {
      this._toolsTabSeq = (this._toolsTabSeq || 0) + 1;
      document.getElementById("sheet-tools")?.classList.add("hidden");
      this._closeActiveTerminalStream();
    },

    async renderToolsTab(forceRefresh) {
      const body = document.getElementById("tools-tab-body");
      if (!body) return;
      const tabSeq = (this._toolsTabSeq = (this._toolsTabSeq || 0) + 1);
      const requestedTab = this.toolsTab;
      const isStaleTabRender = () =>
        this._toolsTabSeq !== tabSeq ||
        this.toolsTab !== requestedTab ||
        Boolean(document.getElementById("sheet-tools")?.classList.contains("hidden"));
      body.innerHTML = `<div class="sheet-state"><div class="ios-spinner"></div><p>加载中…</p></div>`;

      try {
        if (requestedTab === "mcp") {
          const tr = (s) => (typeof t === "function" ? t(s) : s);
          if (forceRefresh) {
            await fetch("/gateway/mcp/refresh", { method: "POST" }).catch(() => {});
            if (isStaleTabRender()) return;
          }
          const res = await fetch("/gateway/mcp/states");
          const data = await res.json().catch(() => ({}));
          if (isStaleTabRender()) return;
          if (!res.ok) {
            body.innerHTML = `<div class="sheet-state"><p>${escapeHtml(data.error || tr("加载失败"))}</p></div>`;
            return;
          }
          const rawList = Array.isArray(data.states) ? data.states : (Array.isArray(data.servers) ? data.servers : (Array.isArray(data) ? data : []));
          if (rawList.length === 0) {
            body.innerHTML = `<div class="sheet-state"><p data-i18n="暂无已配置的 MCP 服务器">${escapeHtml(tr("暂无已配置的 MCP 服务器"))}</p></div>`;
            return;
          }
          const formatEndpoint = (spec) => {
            const cmd = (spec?.command || "").trim();
            if (cmd) return cmd.split("/").pop() || cmd;
            const rawUrl = (spec?.serverUrl || "").trim();
            if (!rawUrl) return "";
            try {
              const u = new URL(rawUrl);
              return `${u.host}${u.pathname === "/" ? "" : u.pathname}`;
            } catch (_) {
              return rawUrl.replace(/^https?:\/\//i, "");
            }
          };
          const normalizeServer = (sv) => {
            const spec = sv.spec && typeof sv.spec === "object" ? sv.spec : sv;
            const name = spec.serverName || sv.serverName || sv.name || "";
            const status = String(sv.status || "");
            const upper = status.toUpperCase();
            const pluginName = (spec.pluginName || sv.pluginName || "").trim();
            const isDisabledByAdmin = upper.includes("DISABLED_BY_ADMIN");
            const isDisabled = spec.disabled === true || sv.disabled === true || sv.enabled === false || upper.includes("STOPPED") || upper === "MCP_SERVER_STATUS_DISABLED";
            const isReady = !isDisabledByAdmin && !isDisabled && (upper.includes("READY") || upper.includes("CONNECTED"));
            const isPending = !isDisabledByAdmin && !isDisabled && (upper.includes("PENDING") || upper.includes("STARTING"));
            const needsPluginSignIn = sv.needsPluginSignIn === true;
            const authUrl = typeof sv.authUrl === "string" ? sv.authUrl.trim() : "";
            const needsAuth = !isDisabledByAdmin && !isDisabled && !isReady && (needsPluginSignIn || !!authUrl);
            const primaryError = (typeof sv.error === "string" && sv.error.trim())
              || (Array.isArray(sv.toolErrors) ? (sv.toolErrors.find((e) => typeof e === "string" && e.trim()) || "").trim() : "");
            const isError = !isDisabledByAdmin && !isDisabled && !isReady && !isPending && !needsAuth && (upper.includes("ERROR") || !!primaryError);
            const toolsCount = Array.isArray(sv.tools) ? sv.tools.length : (sv.toolCount || 0);
            const canToggle = !pluginName && !isDisabledByAdmin;
            let statusLabel = tr("连接中");
            let badgeClass = "";
            if (isDisabledByAdmin) { statusLabel = tr("管理员已禁用"); }
            else if (isDisabled) { statusLabel = tr("已停用"); }
            else if (isReady) { statusLabel = tr("就绪"); badgeClass = "ok"; }
            else if (isPending) { statusLabel = tr("连接中"); }
            else if (needsAuth) { statusLabel = tr("待登录"); badgeClass = "warn"; }
            else if (isError) { statusLabel = tr("异常"); badgeClass = "warn"; }
            return {
              name,
              pluginName,
              endpoint: formatEndpoint(spec),
              isDisabledByAdmin,
              isDisabled,
              isReady,
              isPending,
              needsPluginSignIn,
              authUrl,
              needsAuth,
              primaryError,
              toolsCount,
              canToggle,
              statusLabel,
              badgeClass,
            };
          };
          body.innerHTML = `<div class="p3-list">` + rawList.map((raw) => {
            const sv = normalizeServer(raw);
            const metaParts = [];
            if (sv.toolsCount) metaParts.push(tr(`${sv.toolsCount} 个工具`));
            if (sv.pluginName) metaParts.push(`${tr("插件")}: ${sv.pluginName}`);
            else if (sv.endpoint) metaParts.push(sv.endpoint);
            const metaLine = metaParts.join(" · ");
            const errLine = (!sv.isDisabled && !sv.isDisabledByAdmin && (sv.primaryError || sv.needsAuth))
              ? `<div class="p3-sub" style="color:#d97706;margin-top:4px;">${escapeHtml(sv.primaryError || (sv.needsPluginSignIn ? tr("需要插件账号登录后才能加载工具") : tr("需要完成 OAuth 授权后才能加载工具")))}</div>`
              : "";
            const authAction = sv.needsPluginSignIn
              ? `<button type="button" class="p3-mini-btn primary" data-mcp-open-plugins="1">${escapeHtml(tr("前往插件登录"))}</button>`
              : `<button type="button" class="p3-mini-btn${sv.authUrl ? " primary" : ""}" data-mcp-oauth="${escapeHtml(sv.name)}">${escapeHtml(sv.authUrl ? tr("OAuth 授权") : "OAuth")}</button>`;
            return `<div class="p3-row p3-mcp-row" style="flex-direction:column;align-items:stretch;gap:6px;">
              <div class="p3-mcp-head" style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
                <div class="p3-row-main" style="min-width:0;flex:1;">
                  <div class="p3-row-title" style="word-break:break-word;display:flex;align-items:center;flex-wrap:wrap;gap:6px;">
                    <span>${escapeHtml(sv.name)}</span>
                    <span class="p3-badge ${sv.badgeClass}">${escapeHtml(sv.statusLabel)}</span>
                  </div>
                </div>
                <div class="p3-row-actions p3-mcp-actions" style="flex-shrink:0;display:flex;align-items:center;gap:6px;">
                  ${authAction}
                  ${!sv.needsPluginSignIn ? `<button type="button" class="p3-mini-btn danger" data-mcp-oauth-disconnect="${escapeHtml(sv.name)}" title="${escapeHtml(tr("断开 MCP OAuth 授权"))}">${escapeHtml(tr("断开"))}</button>` : ""}
                  ${sv.canToggle ? `<label class="wf-switch"><input type="checkbox" data-mcp-toggle="${escapeHtml(sv.name)}" ${!sv.isDisabled ? "checked" : ""}><span class="wf-switch-slider"></span></label>` : ""}
                </div>
              </div>
              ${metaLine ? `<div class="p3-row-sub p3-mcp-meta">${escapeHtml(metaLine)}</div>` : ""}
              ${errLine}
            </div>`;
          }).join("") + `</div>`;
          body.querySelectorAll("[data-mcp-open-plugins]").forEach((btn) => {
            btn.addEventListener("click", () => {
              this.openToolsBoard("plugins");
            });
          });
          body.querySelectorAll("[data-mcp-oauth]").forEach((btn) => {
            btn.addEventListener("click", async () => {
              const serverName = btn.getAttribute("data-mcp-oauth");
              if (!serverName) return;
              const r = await fetch("/gateway/mcp/oauth/start", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ serverName }),
              });
              const d = await r.json().catch(() => ({}));
              const hasValidUrl = typeof d.authUrl === "string" && /^https?:\/\//i.test(d.authUrl.trim());
              if (r.ok && hasValidUrl) {
                if (!window.Phase4?.openOAuthHybrid && typeof window.ensureLazyFeature === "function") {
                  await window.ensureLazyFeature("phase4");
                }
                window.Phase4?.openOAuthHybrid?.({
                  title: `MCP OAuth · ${serverName}`,
                  startResponse: d,
                  mcpServerName: serverName,
                  onCompleted: () => {
                    window.invalidatePluginCardCache?.();
                    window.hydratePluginCards?.(true);
                    this.renderToolsTab(true);
                  },
                });
              } else {
                showToast?.(d.error || tr("服务器未返回授权链接，请稍后重试"), 2800);
              }
            });
          });
          body.querySelectorAll("[data-mcp-oauth-disconnect]").forEach((btn) => {
            btn.addEventListener("click", async () => {
              const serverName = btn.getAttribute("data-mcp-oauth-disconnect");
              if (!serverName) return;
              const ok = window.MgyDialog
                ? await window.MgyDialog.confirm(tr(`确定断开「${serverName}」的 MCP OAuth 授权吗？`), { title: tr("断开 MCP OAuth"), destructive: true })
                : true;
              if (!ok) return;
              try {
                const r = await fetch("/gateway/mcp/oauth/disconnect", {
                  method: "POST",
                  credentials: "same-origin",
                  headers: { "Content-Type": "application/json" },
                  body: JSON.stringify({ serverName }),
                });
                const d = await r.json().catch(() => ({}));
                if (r.ok && d.ok !== false) {
                  showToast?.(tr(`已断开「${serverName}」的 OAuth 授权`));
                  this.renderToolsTab(true);
                } else {
                  showToast?.(d.error || tr("断开 MCP OAuth 失败"), 2600);
                }
              } catch (err) {
                showToast?.(tr("断开 MCP OAuth 失败: ") + (err?.message || ""), 2600);
              }
            });
          });
          body.querySelectorAll("[data-mcp-toggle]").forEach((cb) => {
            cb.addEventListener("change", async (e) => {
              const serverName = e.target.getAttribute("data-mcp-toggle");
              const enabled = !!e.target.checked;
              const r = await fetch("/gateway/mcp/toggle", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ serverName, enabled }),
              });
              const d = await r.json().catch(() => ({}));
              if (!r.ok || d.ok === false) {
                e.target.checked = !enabled;
                showToast?.(d.error || tr("切换 MCP 失败"), 2800);
              } else {
                showToast?.(tr(`MCP「${serverName}」已${enabled ? "启用" : "停用"}`));
                this.renderToolsTab(false);
              }
            });
          });
          return;
        }

        if (requestedTab === "skills") {
          const wsUri = (typeof currentTrajectories === "object" && activeCascadeId && currentTrajectories[activeCascadeId]?.workspaceUris?.[0]) || "";
          const slashParams = [];
          if (typeof activeCascadeId !== "undefined" && activeCascadeId) slashParams.push(`cascadeId=${encodeURIComponent(activeCascadeId)}`);
          if (wsUri) slashParams.push(`workspaceUri=${encodeURIComponent(wsUri)}`);
          const slashUrl = "/gateway/slash-commands" + (slashParams.length ? `?${slashParams.join("&")}` : "");
          const [scRes, memRes] = await Promise.all([
            fetch(slashUrl),
            fetch("/gateway/memories" + (wsUri ? `?workspaceUri=${encodeURIComponent(wsUri)}` : "")),
          ]);
          const scData = await scRes.json().catch(() => ({}));
          const memData = await memRes.json().catch(() => ({}));
          if (isStaleTabRender()) return;
          const commands = Array.isArray(scData.commands) ? scData.commands : [];
          this.memories = Array.isArray(memData.items) ? memData.items : [];

          const skillsHtml = commands.slice(0, 30).map((c) => `
            <div class="p3-row">
              <div class="p3-row-main">
                <div class="p3-row-title">/${escapeHtml(String(c.name || "").replace(/^\/+/, ""))}</div>
                <div class="p3-row-sub">${escapeHtml(c.description || c.title || c.kind || "")}</div>
              </div>
            </div>`).join("");

          const memHtml = this.memories.map((m, idx) => `
            <div class="p3-row p3-mem-row" data-mem-idx="${idx}">
              <div class="p3-row-main">
                <div class="p3-row-title">${escapeHtml(m.title)} <span class="p3-badge">${escapeHtml(m.scope || "global")}</span></div>
                <div class="p3-row-sub monospaced">${escapeHtml((m.content || "").slice(0, 90).replace(/\n+/g, " "))}</div>
              </div>
              <div class="p3-row-actions">
                <button type="button" class="p3-mini-btn" data-mem-edit="${idx}">编辑</button>
                <button type="button" class="p3-mini-btn danger" data-mem-del="${idx}">删除</button>
              </div>
            </div>`).join("");

          body.innerHTML = `
            <div class="p3-section-header">
              <span>Agent 记忆与规则库 (Memories &amp; Rules)</span>
              <button type="button" class="p3-mini-btn primary" id="btn-mem-add">+ 新增记忆/规则</button>
            </div>
            <div id="p3-mem-editor" class="p3-form-card hidden">
              <input type="text" id="p3-mem-title" class="p3-input" placeholder="规则/记忆标题 (如 coding-style)" />
              <select id="p3-mem-scope" class="p3-input">
                <option value="global">全局规则 (~/.agents/rules)</option>
                <option value="workspace">当前工作区规则 (.agents/rules)</option>
                <option value="memory">持久记忆 (memories)</option>
              </select>
              <textarea id="p3-mem-content" class="p3-textarea" rows="4" placeholder="输入约束或记忆内容…"></textarea>
              <div class="p3-form-actions">
                <button type="button" class="p3-mini-btn" id="btn-mem-cancel">取消</button>
                <button type="button" class="p3-mini-btn primary" id="btn-mem-save">保存</button>
              </div>
            </div>
            <div class="p3-list">${memHtml || '<div class="p3-empty">暂无规则与记忆文件</div>'}</div>
            <div class="p3-section-header" style="margin-top:16px;">可用斜杠命令与技能 (${commands.length})</div>
            <div class="p3-list">${skillsHtml || '<div class="p3-empty">暂无可用技能</div>'}</div>
          `;

          let editingPath = "";
          let editingMemItem = null;
          const editor = document.getElementById("p3-mem-editor");
          document.getElementById("btn-mem-add")?.addEventListener("click", () => {
            editingPath = "";
            editingMemItem = null;
            document.getElementById("p3-mem-title").value = "";
            document.getElementById("p3-mem-content").value = "";
            editor.classList.remove("hidden");
          });
          document.getElementById("btn-mem-cancel")?.addEventListener("click", () => editor.classList.add("hidden"));
          document.getElementById("btn-mem-save")?.addEventListener("click", async () => {
            const title = document.getElementById("p3-mem-title").value.trim();
            const scope = document.getElementById("p3-mem-scope").value;
            const content = document.getElementById("p3-mem-content").value;
            const payload = { action: "upsert", path: editingPath, scope, workspacePath: wsUri, title, content };
            if (editingMemItem && editingMemItem.source === "native") {
              payload.id = editingMemItem.id || "";
              payload.source = "native";
              payload.nativeScope = editingMemItem.nativeScope || "";
              payload.nativePath = editingMemItem.nativePath || "";
              if (editingMemItem.etag) payload.etag = editingMemItem.etag;
              if (editingMemItem.description) payload.description = editingMemItem.description;
            }
            const r = await fetch("/gateway/memories", {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify(payload),
            });
            const resp = await r.json();
            if (!r.ok || resp.ok === false) {
              showToast?.("保存失败: " + (resp.error || r.status));
              return;
            }
            showToast?.("记忆/规则已保存");
            this.renderToolsTab(false);
          });
          body.querySelectorAll("[data-mem-edit]").forEach((btn) => {
            btn.addEventListener("click", () => {
              const item = this.memories[Number(btn.getAttribute("data-mem-edit"))];
              if (!item) return;
              editingPath = item.path || "";
              editingMemItem = item;
              document.getElementById("p3-mem-title").value = item.title || "";
              document.getElementById("p3-mem-scope").value = item.scope || "global";
              document.getElementById("p3-mem-content").value = item.content || "";
              editor.classList.remove("hidden");
            });
          });
          body.querySelectorAll("[data-mem-del]").forEach((btn) => {
            btn.addEventListener("click", async () => {
              const item = this.memories[Number(btn.getAttribute("data-mem-del"))];
              if (!item || !(await window.MgyDialog.confirm(typeof t === "function" ? t(`确定删除「${item.title}」？`) : `确定删除「${item.title}」？`, { destructive: true }))) return;
              const delPayload = { action: "delete", path: item.path, workspacePath: wsUri };
              if (item.source === "native") {
                delPayload.id = item.id || "";
                delPayload.source = "native";
                delPayload.nativeScope = item.nativeScope || "";
                delPayload.nativePath = item.nativePath || "";
                if (item.etag) delPayload.etag = item.etag;
              }
              const r = await fetch("/gateway/memories", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify(delPayload),
              });
              if (r.ok) {
                showToast?.("已删除");
                this.renderToolsTab(false);
              }
            });
          });
          return;
        }

        if (requestedTab === "plugins") {
          const res = await fetch("/gateway/plugins");
          const data = await res.json();
          if (isStaleTabRender()) return;
          const list = Array.isArray(data.plugins) ? data.plugins : (Array.isArray(data) ? data : []);
          const providers = Array.isArray(data.providers) ? data.providers : [];
          const grants = Array.isArray(data.permissionGrants) ? data.permissionGrants : [];
          const updates = Array.isArray(data.updates) ? data.updates : [];
          const updatesHtml = updates.length
            ? `<div class="p3-section-header" style="margin-bottom:6px;"><span>${escapeHtml(tr("可用插件更新"))} (${updates.length})</span></div>
               <div class="p3-list" style="margin-bottom:12px;">` +
              updates.map((u, idx) => {
                const verStr = [u.installedVersion, u.availableVersion].filter(Boolean).join(" → ");
                const meta = [verStr, u.description].filter(Boolean).join(" · ");
                return `<div class="p3-row">
                  <div class="p3-row-main">
                    <div class="p3-row-title">${escapeHtml(u.name || u.pluginId || u.id || "")}</div>
                    ${meta ? `<div class="p3-row-sub">${escapeHtml(meta)}</div>` : ""}
                  </div>
                  <div class="p3-row-actions">
                    <button type="button" class="p3-mini-btn primary" data-plugin-upgrade="${idx}">${escapeHtml(tr("更新"))}</button>
                    <button type="button" class="p3-mini-btn" data-plugin-dismiss-update="${idx}">${escapeHtml(tr("忽略"))}</button>
                  </div>
                </div>`;
              }).join("") +
              `</div>`
            : "";
          const scopeLabel = (g) => {
            if (g.scope === "PLUGIN_PERMISSION_GRANT_SCOPE_GLOBAL") return "全局";
            if (g.scope === "PLUGIN_PERMISSION_GRANT_SCOPE_PROJECT") return g.projectName || "项目";
            if (g.scope === "PLUGIN_PERMISSION_GRANT_SCOPE_DEFAULT") return "默认";
            return "已授权";
          };
          const providersHtml = providers.length
            ? `<div class="p3-section-header" style="margin-bottom:6px;"><span>插件账号与认证 (${providers.length})</span></div>
               <div class="p3-list" style="margin-bottom:12px;">` +
              providers.map((pv, idx) => {
                const label = pv.name || pv.provider || pv.id || "";
                const sub = pv.identity || pv.needsAuthReason || (pv.signedIn ? "已连接" : "未登录");
                const accounts = Array.isArray(pv.accounts) ? pv.accounts : [];
                const accChips = accounts.length > 1
                  ? `<div style="display:flex;gap:6px;flex-wrap:wrap;margin-top:6px;">` +
                    accounts.map((acc) => `<button type="button" class="p3-mini-btn ${acc.isDefault ? "primary" : ""}" data-pv-acc="${idx}" data-acc-id="${escapeHtml(acc.accountId || "")}">${escapeHtml(acc.label || acc.identity || acc.alias || acc.accountId || "")}</button>`).join("") +
                    `</div>`
                  : "";
                return `<div class="p3-row" style="flex-direction:column;align-items:stretch;">
                  <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
                    <div class="p3-row-main">
                      <div class="p3-row-title">${escapeHtml(label)}</div>
                      <div class="p3-row-sub">${escapeHtml(sub)}</div>
                    </div>
                    ${pv.signedIn
                      ? `<button type="button" class="p3-mini-btn danger" data-pv-signout="${idx}">退出登录</button>`
                      : `<button type="button" class="p3-mini-btn primary" data-pv-signin="${idx}">登录</button>`}
                  </div>
                  ${accChips}
                </div>`;
              }).join("") + `</div>`
            : "";
          const grantsHtml = grants.length
            ? `<div class="p3-section-header" style="margin-bottom:6px;"><span>已授权插件权限 (${grants.length})</span></div>
               <div class="p3-list" style="margin-bottom:12px;">` +
              grants.map((g, idx) => {
                const title = g.description || [g.plugin || g.pluginId, g.actionLabel || g.action].filter(Boolean).join(" · ") || g.grant;
                const sub = g.resourceName || (g.anyResource ? "全部资源" : "");
                return `<div class="p3-row">
                  <div class="p3-row-main">
                    <div class="p3-row-title">${escapeHtml(title)} <span class="p3-badge">${escapeHtml(scopeLabel(g))}</span></div>
                    ${sub ? `<div class="p3-row-sub monospaced">${escapeHtml(sub)}</div>` : ""}
                  </div>
                  <button type="button" class="p3-mini-btn" data-revoke-grant="${idx}" style="color:#ef4444;">撤销</button>
                </div>`;
              }).join("") +
              `</div>`
            : "";
          body.innerHTML = updatesHtml + providersHtml + grantsHtml + `<div class="p3-section-header" style="margin-bottom:6px;"><span>已安装插件 (${list.length})</span></div><div class="p3-list">` + (list.map((pl, idx) => {
            const pid = pl.id || pl.name || "";
            const hasUpd = Boolean(pl.updateAvailableVersion);
            const webSidecarId = typeof pl.webUiSidecarId === "string" ? pl.webUiSidecarId.trim() : "";
            const canOpenWebBoard = Boolean(
              webSidecarId &&
              pl.installed !== false &&
              pl.enabled !== false &&
              !pl.needsReview &&
              !pl.blockedByOrgPolicy
            );
            return `
            <div class="p3-row">
              <div class="p3-row-main">
                <div class="p3-row-title">${escapeHtml(pl.name || pl.id || "")}${hasUpd ? ` <span class="p3-badge" style="background:rgba(99,102,241,0.16);color:#6366f1;">${escapeHtml(tr("有更新"))} ${escapeHtml(pl.updateAvailableVersion)}</span>` : ""}</div>
                <div class="p3-row-sub">${escapeHtml(pl.description || pl.version || "")}</div>
              </div>
              <div class="p3-row-actions">
                ${canOpenWebBoard ? `<button type="button" class="p3-mini-btn primary" data-plugin-open-board="${idx}">${escapeHtml(tr("打开看板"))}</button>` : ""}
                ${pl.needsReview
                  ? `<span class="p3-badge" style="background:rgba(245,158,11,0.16);color:#f59e0b;">${escapeHtml(tr("待审核"))}</span>`
                  : pl.blockedByOrgPolicy
                    ? `<span class="p3-badge" style="background:rgba(245,158,11,0.16);color:#f59e0b;">${escapeHtml(tr("组织禁用"))}</span>`
                    : `<span class="p3-badge">${escapeHtml(tr(pl.enabled === false ? "停用" : "启用"))}</span>`}
                ${pl.installed !== false && pid ? `<button type="button" class="p3-mini-btn danger" data-plugin-del="${escapeHtml(pid)}">卸载</button>` : ""}
              </div>
            </div>`;
          }).join("") || `<div class="p3-empty">暂无已安装插件</div>`) + `</div><div id="p4-marketplace-mount"></div>`;

          body.querySelectorAll("[data-plugin-upgrade]").forEach((btn) => {
            btn.addEventListener("click", async () => {
              const u = updates[Number(btn.getAttribute("data-plugin-upgrade"))];
              if (!u) return;
              const targetId = u.catalogId || u.id || u.pluginId || "";
              if (!targetId) return;
              btn.disabled = true;
              btn.textContent = tr("更新中...");
              try {
                const r = await fetch("/gateway/plugins/install", {
                  method: "POST",
                  headers: { "Content-Type": "application/json" },
                  body: JSON.stringify({ pluginId: targetId, isUpgrade: true }),
                });
                const d = await r.json().catch(() => ({}));
                if (!r.ok || d.success === false) {
                  throw new Error(d.error || d.message || `HTTP ${r.status}`);
                }
                showToast?.(tr("插件已更新"));
                window.invalidatePluginCardCache?.();
                window.hydratePluginCards?.(true);
                this.renderToolsTab(false);
              } catch (err) {
                btn.disabled = false;
                btn.textContent = tr("更新");
                showToast?.(`${tr("更新失败")}: ${err.message || err}`, 2800);
              }
            });
          });
          body.querySelectorAll("[data-plugin-dismiss-update]").forEach((btn) => {
            btn.addEventListener("click", async () => {
              const u = updates[Number(btn.getAttribute("data-plugin-dismiss-update"))];
              if (!u) return;
              const dismissId = u.id || u.catalogId || u.pluginId || "";
              if (!dismissId) return;
              btn.disabled = true;
              try {
                const r = await fetch("/gateway/plugins/updates/dismiss", {
                  method: "POST",
                  headers: { "Content-Type": "application/json" },
                  body: JSON.stringify({ ids: [dismissId] }),
                });
                if (!r.ok) throw new Error(`HTTP ${r.status}`);
                showToast?.(tr("已忽略此更新"));
                this.renderToolsTab(false);
              } catch (err) {
                btn.disabled = false;
                showToast?.(`${tr("操作失败")}: ${err.message || err}`, 2600);
              }
            });
          });

          body.querySelectorAll("[data-pv-signin]").forEach((btn) => {
            btn.addEventListener("click", async () => {
              const pv = providers[Number(btn.getAttribute("data-pv-signin"))];
              if (!pv) return;
              const plugin = pv.plugin || (pv.id || "").split(":")[0] || "";
              const provider = pv.provider || ((pv.id || "").includes(":") ? pv.id.split(":").slice(1).join(":") : pv.id || pv.name);
              const r = await fetch("/gateway/plugins/auth/start", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ plugin, provider }),
              });
              const d = await r.json().catch(() => ({}));
              const hasValidUrl = typeof d.authUrl === "string" && /^https?:\/\//i.test(d.authUrl.trim());
              if (r.ok && hasValidUrl) {
                if (!window.Phase4?.openOAuthHybrid && typeof window.ensureLazyFeature === "function") {
                  await window.ensureLazyFeature("phase4");
                }
                window.Phase4?.openOAuthHybrid?.({
                  title: typeof t === "function" ? t(`${pv.name || provider} 登录`) : `${pv.name || provider} 登录`,
                  startResponse: d,
                  onCompleted: () => {
                    window.invalidatePluginCardCache?.();
                    window.hydratePluginCards?.(true);
                    this.renderToolsTab(false);
                  },
                });
              } else {
                showToast?.(d.error || (typeof t === "function" ? t("服务器未返回授权链接，请稍后重试") : "服务器未返回授权链接，请稍后重试"), 2800);
              }
            });
          });
          body.querySelectorAll("[data-pv-signout]").forEach((btn) => {
            btn.addEventListener("click", async () => {
              const pv = providers[Number(btn.getAttribute("data-pv-signout"))];
              if (!pv) return;
              const plugin = pv.plugin || (pv.id || "").split(":")[0] || "";
              const provider = pv.provider || ((pv.id || "").includes(":") ? pv.id.split(":").slice(1).join(":") : pv.id || pv.name);
              const r = await fetch("/gateway/plugins/auth/signout", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ plugin, provider }),
              });
              if (!r.ok) {
                const d = await r.json().catch(() => ({}));
                showToast?.(d.error || (typeof t === "function" ? t("退出登录失败") : "退出登录失败"), 2600);
                return;
              }
              showToast?.(typeof t === "function" ? t("已退出登录") : "已退出登录");
              window.invalidatePluginCardCache?.();
              window.hydratePluginCards?.(true);
              this.renderToolsTab(false);
            });
          });
          body.querySelectorAll("[data-pv-acc]").forEach((btn) => {
            btn.addEventListener("click", async () => {
              const pv = providers[Number(btn.getAttribute("data-pv-acc"))];
              const accountId = btn.getAttribute("data-acc-id");
              if (!pv || !accountId) return;
              const plugin = pv.plugin || (pv.id || "").split(":")[0] || "";
              const provider = pv.provider || ((pv.id || "").includes(":") ? pv.id.split(":").slice(1).join(":") : pv.id || pv.name);
              const r = await fetch("/gateway/plugins/auth/default", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ plugin, provider, accountId }),
              });
              if (!r.ok) {
                const d = await r.json().catch(() => ({}));
                showToast?.(d.error || (typeof t === "function" ? t("切换默认账号失败") : "切换默认账号失败"), 2600);
                return;
              }
              this.renderToolsTab(false);
            });
          });
          body.querySelectorAll("[data-plugin-open-board]").forEach((btn) => {
            btn.addEventListener("click", () => {
              const pl = list[Number(btn.getAttribute("data-plugin-open-board"))];
              const sid = pl && typeof pl.webUiSidecarId === "string" ? pl.webUiSidecarId.trim() : "";
              if (!sid) return;
              this.closeToolsBoard?.();
              this.openSidecarUri(`sidecar://${sid}/`, pl.webUiLabel || pl.name || sid);
            });
          });
          body.querySelectorAll("[data-plugin-del]").forEach((btn) => {
            btn.addEventListener("click", async () => {
              const pluginId = btn.getAttribute("data-plugin-del");
              const confirmMsg = typeof t === "function" ? t(`确定卸载插件「${pluginId}」？`) : `确定卸载插件「${pluginId}」？`;
              if (!pluginId || !(await window.MgyDialog.confirm(confirmMsg, { destructive: true }))) return;
              const r = await fetch("/gateway/plugins/delete", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ pluginId }),
              });
              if (r.ok) {
                showToast?.(typeof t === "function" ? t("插件已卸载") : "插件已卸载");
                window.invalidatePluginCardCache?.();
                window.hydratePluginCards?.(true);
                this.renderToolsTab(false);
              } else {
                showToast?.(typeof t === "function" ? t("卸载失败") : "卸载失败");
              }
            });
          });
          body.querySelectorAll("[data-revoke-grant]").forEach((btn) => {
            btn.addEventListener("click", async () => {
              const g = grants[Number(btn.getAttribute("data-revoke-grant"))];
              if (!g) return;
              btn.disabled = true;
              try {
                const r = await fetch("/gateway/plugins/grants/revoke", {
                  method: "POST",
                  headers: { "Content-Type": "application/json" },
                  body: JSON.stringify({ grant: g.grant, scope: g.scope || "", projectId: g.projectId || "" }),
                });
                if (!r.ok) throw new Error(`HTTP ${r.status}`);
                showToast?.("已撤销插件授权");
                this.renderToolsTab(false);
              } catch (err) {
                btn.disabled = false;
                showToast?.("撤销失败: " + (err.message || err), 2600);
              }
            });
          });
          const installedIds = new Set();
          list.filter((pl) => pl.installed !== false).forEach((pl) => {
            if (pl.id) installedIds.add(pl.id);
            if (pl.catalogId) installedIds.add(pl.catalogId);
            if (pl.name) installedIds.add(pl.name);
          });
          if (!window.Phase4?.renderMarketplaceSection && typeof window.ensureLazyFeature === "function") {
            window.ensureLazyFeature("phase4").then((ok) => {
              if (ok) {
                window.Phase4?.renderMarketplaceSection?.(
                  document.getElementById("p4-marketplace-mount"),
                  installedIds,
                  () => this.renderToolsTab(false),
                  { marketplaceDisabled: Boolean(data.marketplaceDisabled) }
                );
              }
            });
          } else {
            window.Phase4?.renderMarketplaceSection?.(
              document.getElementById("p4-marketplace-mount"),
              installedIds,
              () => this.renderToolsTab(false),
              { marketplaceDisabled: Boolean(data.marketplaceDisabled) }
            );
          }
          return;
        }

        if (requestedTab === "automations") {
          const res = await fetch("/gateway/automations");
          const data = await res.json();
          if (isStaleTabRender()) return;
          const list = Array.isArray(data.schedules) ? data.schedules : (Array.isArray(data.automations) ? data.automations : []);
          const events = Array.isArray(data.events) ? data.events : [];
          this._automationsCache = list;
          this._automationEventsCache = events;

          if (this._creatingAutomation) {
            await this.renderCreateAutomationForm(body, list);
            return;
          }

          if (this._selectedAutomationId) {
            const target = list.find((s) => s.id === this._selectedAutomationId);
            if (target) {
              const openPrompt = !!this._openAutomationPromptEditor;
              this._openAutomationPromptEditor = false;
              await this.renderAutomationDetail(body, target, events, openPrompt);
              return;
            }
            this._selectedAutomationId = null;
            this._openAutomationPromptEditor = false;
          }

          const isAutoRunning = (sc) => !!(sc.enabled || /^(running|ready)$/i.test(sc.status || ""));
          const scheduled = list
            .filter(isAutoRunning)
            .sort((a, b) => {
              const diff = this._parseAutoNextRunMs(a.nextRunAt) - this._parseAutoNextRunMs(b.nextRunAt);
              return diff !== 0 ? diff : String(a.name || a.id).localeCompare(String(b.name || b.id));
            });
          const paused = list
            .filter((sc) => !isAutoRunning(sc))
            .sort((a, b) => String(a.name || a.id).localeCompare(String(b.name || b.id)));

          const renderAutoCard = (sc) => {
            const running = isAutoRunning(sc);
            const hasErr = /^error$/i.test(sc.status || "") || !!sc.lastError;
            const summary = this._humanizeAutoCron(sc.cronExpression || "");
            const preview = (sc.description || sc.prompt || "").replace(/\s+/g, " ").trim().slice(0, 100);
            const nextLbl = typeof t === "function" ? t("下次") : "下次";
            const lastLbl = typeof t === "function" ? t("上次") : "上次";
            const runLineHtml = [
              !hasErr && running && sc.nextRunAt ? `${escapeHtml(nextLbl)} <bdi dir="ltr">${escapeHtml(sc.nextRunAt)}</bdi>` : "",
              sc.lastRunAt ? `${escapeHtml(lastLbl)} <bdi dir="ltr">${escapeHtml(sc.lastRunAt)}</bdi>` : "",
            ].filter(Boolean).join(" · ");
            return `
              <div class="p3-row p3-auto-card" data-auto-open="${escapeHtml(sc.id)}">
                <div class="p3-row-main">
                  <div class="p3-row-title">
                    <span>${escapeHtml(sc.name || sc.id)}</span>
                    ${(sc.starting || (this._startingAutomations && this._startingAutomations[sc.id] > Date.now())) ? `<span class="p3-badge" style="background:rgba(59,130,246,0.14);color:#3b82f6;">⟳ ${escapeHtml(tr("正在启动"))}</span>` : ""}
                    ${hasErr ? `<span class="p3-badge p3-auto-err-badge">异常</span>` : ""}
                  </div>
                  <div class="p3-row-sub p3-auto-meta">
                    ${summary ? `<span>⏱ ${escapeHtml(summary)}</span>` : ""}
                    ${sc.projectName ? `<span>· 📁 ${escapeHtml(sc.projectName)}</span>` : ""}
                  </div>
                  ${sc.lastError ? `<div class="p3-row-sub" style="color:#ef4444;font-size:11px;line-height:1.35;">${escapeHtml(String(sc.lastError).slice(0, 140))}</div>` : ""}
                  ${runLineHtml ? `<div class="p3-row-sub monospaced" style="font-size:11px;opacity:.72;">${runLineHtml}</div>` : ""}
                  ${preview ? `<div class="p3-row-sub p3-auto-preview">${escapeHtml(preview)}</div>` : ""}
                </div>
                <div class="p3-row-actions p3-auto-actions">
                  ${running ? `<button type="button" class="p3-mini-btn p3-auto-icon-btn" data-auto-run="${escapeHtml(sc.id)}" title="立即运行">▶</button>` : ""}
                  <button type="button" class="p3-mini-btn p3-auto-icon-btn" data-auto-edit-prompt="${escapeHtml(sc.id)}" title="编辑执行指令">✎</button>
                  <label class="wf-switch" title="${running ? "暂停" : "启用"}">
                    <input type="checkbox" data-auto-toggle="${escapeHtml(sc.id)}" ${running ? "checked" : ""}>
                    <span class="wf-switch-slider"></span>
                  </label>
                </div>
              </div>`;
          };

          const renderEventsHtml = () => {
            if (!events.length) return "";
            const statusDot = (ev) => {
              const st = ev.runStatus || (ev.status === "error" ? "failed" : "ok");
              return `<span class="p3-auto-status-dot ${escapeHtml(st)}"></span>`;
            };
            return `
              <div class="p3-section-header" style="margin-top:14px;">
                <span>最近触发记录</span>
              </div>
              <div class="p3-list">
                ${events.slice(0, 12).map((ev) => {
                  const title = ev.conversationTitle || ev.scheduleId || "自动化执行";
                  const sub = [ev.conversationTitle && ev.scheduleId && ev.scheduleId !== ev.conversationTitle ? ev.scheduleId : "", ev.message || ""].filter(Boolean).join(" · ").slice(0, 110);
                  return `
                    <div class="p3-row" ${ev.conversationId ? `data-auto-conv="${escapeHtml(ev.conversationId)}" data-auto-conv-exists="${ev.conversationExists === false ? "0" : "1"}" style="cursor:pointer;"` : ""}>
                      <div class="p3-row-main">
                        <div class="p3-row-title" style="font-size:13px;gap:6px;display:flex;align-items:center;">
                          ${statusDot(ev)}
                          <span>${escapeHtml(title)}</span>
                        </div>
                        <div class="p3-row-sub monospaced" style="font-size:11px;opacity:.7;">${escapeHtml(ev.timestamp || "")}</div>
                        ${sub ? `<div class="p3-row-sub">${escapeHtml(sub)}</div>` : ""}
                      </div>
                      ${ev.conversationId ? `<span style="opacity:.45;font-size:14px;">›</span>` : ""}
                    </div>`;
                }).join("")}
              </div>`;
          };

          body.innerHTML = `
            <div class="p3-auto-create-bar">
              <button type="button" class="p3-mini-btn primary p3-auto-prompt-btn" id="btn-auto-create-prompt">✨ 通过提示词创建</button>
              <button type="button" class="p3-mini-btn p3-auto-manual-btn" id="btn-auto-new">+ 手动新建</button>
            </div>
            ${list.length === 0 ? `
              <div class="p3-empty" style="padding:24px 12px;">
                <div style="font-size:14px;font-weight:600;margin-bottom:6px;color:var(--ios-label);">暂无定时自动化任务</div>
                <div style="font-size:12px;opacity:.78;">描述你想自动化的事项让 AI 帮你设计，或手动配置 Cron 计划</div>
              </div>
            ` : `
              ${scheduled.length > 0 ? `
                <div class="p3-section-header"><span>计划运行 (${scheduled.length})</span></div>
                <div class="p3-list">${scheduled.map(renderAutoCard).join("")}</div>
              ` : ""}
              ${paused.length > 0 ? `
                <div class="p3-section-header" style="${scheduled.length > 0 ? "margin-top:14px;" : ""}"><span>已暂停 (${paused.length})</span></div>
                <div class="p3-list">${paused.map(renderAutoCard).join("")}</div>
              ` : ""}
            `}
            ${renderEventsHtml()}`;

          document.getElementById("btn-auto-create-prompt")?.addEventListener("click", () => {
            this.startAutomationWithPrompt();
          });
          document.getElementById("btn-auto-new")?.addEventListener("click", () => {
            this._creatingAutomation = true;
            this.renderToolsTab(false);
          });
          body.querySelectorAll("[data-auto-open]").forEach((row) => {
            row.addEventListener("click", (e) => {
              if (e.target.closest("button, label, input")) return;
              this._selectedAutomationId = row.getAttribute("data-auto-open");
              this._openAutomationPromptEditor = false;
              this.renderToolsTab(false);
            });
          });
          body.querySelectorAll("[data-auto-edit-prompt]").forEach((btn) => {
            btn.addEventListener("click", (e) => {
              e.stopPropagation();
              this._selectedAutomationId = btn.getAttribute("data-auto-edit-prompt");
              this._openAutomationPromptEditor = true;
              this.renderToolsTab(false);
            });
          });
          body.querySelectorAll("[data-auto-toggle]").forEach((cb) => {
            cb.addEventListener("change", async (e) => {
              e.stopPropagation();
              const sidecarId = cb.getAttribute("data-auto-toggle");
              const wantStart = !!cb.checked;
              cb.disabled = true;
              const r = await fetch("/gateway/automations/manage", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ sidecarId, action: wantStart ? "start" : "stop" }),
              });
              const d = await r.json().catch(() => ({}));
              if (!r.ok) {
                cb.checked = !wantStart;
                cb.disabled = false;
                showToast?.("操作失败: " + (d.error || r.status));
                return;
              }
              showToast?.(wantStart ? "已启动定时任务" : "已暂停定时任务");
              this.renderToolsTab(false);
            });
          });
          body.querySelectorAll("[data-auto-run]").forEach((btn) => {
            btn.addEventListener("click", async (e) => {
              e.stopPropagation();
              const sidecarId = btn.getAttribute("data-auto-run");
              btn.disabled = true;
              this._startingAutomations = this._startingAutomations || {};
              this._startingAutomations[sidecarId] = Date.now() + 45000;
              const r = await fetch("/gateway/automations/manage", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ sidecarId, action: "run_now" }),
              });
              const d = await r.json().catch(() => ({}));
              btn.disabled = false;
              if (!r.ok) {
                delete this._startingAutomations[sidecarId];
                showToast?.("立即运行失败: " + (d.error || r.status));
                return;
              }
              showToast?.(tr("已触发立即执行，正在启动…"));
              this.renderToolsTab(false);
            });
          });
          body.querySelectorAll("[data-auto-conv]").forEach((row) => {
            row.addEventListener("click", () => {
              const cid = row.getAttribute("data-auto-conv");
              const exists = row.getAttribute("data-auto-conv-exists") !== "0";
              if (!exists) {
                showToast?.(typeof t === "function" ? t("该触发记录对应的会话已删除") : "该触发记录对应的会话已删除", 2400);
                return;
              }
              const openConv = typeof selectCascadeConversation === "function"
                ? selectCascadeConversation
                : (typeof selectConversation === "function" ? selectConversation : null);
              if (cid && openConv) {
                this.closeToolsBoard();
                openConv(cid);
              }
            });
          });
          return;
        }

        if (requestedTab === "tasks") {
          const tr = (s) => (typeof t === "function" ? t(s) : s);
          const [bgRes, termRes] = await Promise.all([
            fetch("/gateway/tasks/background").catch(() => null),
            fetch("/gateway/terminals").catch(() => null),
          ]);
          const bgData = bgRes ? await bgRes.json().catch(() => ({})) : {};
          const termData = termRes ? await termRes.json().catch(() => ({})) : {};
          if (isStaleTabRender()) return;
          const bgTasks = Array.isArray(bgData.tasks) ? bgData.tasks : [];
          this.terminals = Array.isArray(termData.terminals) ? termData.terminals : [];

          const extraPorts = typeof this.extractDevPortsFromTexts === "function"
            ? this.extractDevPortsFromTexts(bgTasks.map((tk) => `${tk.commandLine || ""} ${tk.title || ""}`))
            : [];
          const devPortsQuery = extraPorts.length > 0
            ? `/gateway/dev-preview/ports?extraPorts=${encodeURIComponent(extraPorts.join(","))}${forceRefresh ? "&refresh=1" : ""}`
            : `/gateway/dev-preview/ports${forceRefresh ? "?refresh=1" : ""}`;
          const devPortsRes = await fetch(devPortsQuery).catch(() => null);
          const devPortsData = devPortsRes ? await devPortsRes.json().catch(() => ({})) : {};
          if (isStaleTabRender()) return;
          const devPorts = Array.isArray(devPortsData.ports) ? devPortsData.ports : [];

          const swarmMgr = window.SwarmManager || (typeof SwarmManager !== "undefined" ? SwarmManager : null);
          const swarmBrief = swarmMgr?.getBrief ? swarmMgr.getBrief() : null;
          const swarmBannerVisible = Boolean(swarmBrief && swarmMgr?.isBannerVisible?.());
          const swarmLive = Boolean(swarmBrief && (Number(swarmBrief.workingCount || 0) > 0 || Number(swarmBrief.attentionCount || 0) > 0));
          const swarmStatusLine = swarmBrief
            ? (swarmLive
                ? `${swarmBrief.workingCount}/${swarmBrief.totalMembers} ${tr("活跃")} · #${swarmBrief.latestSeq || 0}`
                : `${tr("已静默")}${swarmBrief.totalMembers ? ` · ${swarmBrief.totalMembers}` : ""} · #${swarmBrief.latestSeq || 0}`)
            : "";
          const swarmSectionHtml = swarmBrief
            ? `
              <div class="p3-section-header">
                <span>${escapeHtml(tr("当前会话蜂群"))}</span>
              </div>
              <div class="p3-list" style="margin-bottom:14px;">
                <div class="p3-row">
                  <div class="p3-row-main">
                    <div class="p3-row-title">${escapeHtml(swarmBrief.title || tr("蜂群协作"))}</div>
                    <div class="p3-row-sub">${escapeHtml(swarmStatusLine)}</div>
                  </div>
                  <div class="p3-row-actions">
                    <button type="button" class="p3-mini-btn" id="btn-tasks-swarm-toggle-banner">${escapeHtml(swarmBannerVisible ? tr("藏横幅") : tr("显横幅"))}</button>
                    <button type="button" class="p3-mini-btn primary" id="btn-tasks-swarm-open">${escapeHtml(tr("打开看板"))}</button>
                  </div>
                </div>
              </div>
            `
            : "";

          body.innerHTML = swarmSectionHtml + `
            <div class="p3-section-header">
              <span>${escapeHtml(tr("本地预览"))}</span>
              <button type="button" class="p3-mini-btn" id="btn-devprev-refresh">${escapeHtml(tr("刷新"))}</button>
            </div>
            <div class="p3-list">
              ${devPorts.map((dp) => `<div class="p3-row">
                <div class="p3-row-main">
                  <div class="p3-row-title" style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;">
                    <span class="monospaced">localhost:${escapeHtml(String(dp.port))}</span>
                    ${dp.hmrLikely ? `<span class="p3-badge ok">HMR</span>` : ""}
                  </div>
                  <div class="p3-row-sub">${escapeHtml(dp.framework || tr("开发服务器"))} · ${escapeHtml(dp.title || `localhost:${dp.port}`)}</div>
                </div>
                <div class="p3-row-actions">
                  <button type="button" class="p3-mini-btn primary" data-devprev-port="${escapeHtml(String(dp.port))}" data-devprev-title="${escapeHtml(dp.title || "")}">${escapeHtml(tr("预览"))}</button>
                </div>
              </div>`).join("")}
              <div class="p3-row" style="gap:8px;">
                <input type="text" inputmode="numeric" id="p3-devprev-port-input" class="p3-input monospaced" placeholder="${escapeHtml(tr("输入本地端口，如 3000 / 5173"))}" style="flex:1;min-width:0;" />
                <button type="button" id="btn-devprev-port-open" class="p3-mini-btn primary">${escapeHtml(tr("打开"))}</button>
              </div>
            </div>
            <div class="p3-row-sub" style="margin:6px 2px 14px;opacity:0.8;">${escapeHtml(tr("仅代理电脑端白名单 localhost 开发端口（经既有 E2EE 隧道加密）。"))}</div>
            <div class="p3-section-header">
              <span>${escapeHtml(tr("交互式终端"))} (${this.terminals.length})</span>
              <button type="button" class="p3-mini-btn primary" id="btn-term-create">+ ${escapeHtml(tr("新建终端"))}</button>
            </div>
            <div id="p3-terminals-list" class="p3-list">
              ${this.terminals.map((t) => {
                const tid = t.terminalId || t.id || "";
                const title = t.name || t.title || t.command || tid.slice(0, 8);
                return `<div class="p3-row">
                  <div class="p3-row-main">
                    <div class="p3-row-title">${escapeHtml(title)}</div>
                    <div class="p3-row-sub monospaced">${escapeHtml(tid)}</div>
                  </div>
                  <div class="p3-row-actions">
                    <button type="button" class="p3-mini-btn primary" data-term-open="${escapeHtml(tid)}">交互控制台</button>
                    <button type="button" class="p3-mini-btn danger" data-term-close="${escapeHtml(tid)}">关闭</button>
                  </div>
                </div>`;
              }).join("") || `<div class="p3-empty">暂无活跃上游终端</div>`}
            </div>
            <div id="p3-terminal-drawer" class="p3-terminal-drawer ${this.activeTerminalId ? "" : "hidden"}">
              <div class="p3-terminal-head">
                <span id="p3-term-active-label">${escapeHtml(typeof t === "function" ? t("终端") : "终端")}: <span class="monospaced">${escapeHtml(this.activeTerminalId)}</span></span>
                <div class="p3-term-quick">
                  <button type="button" class="p3-mini-btn" data-term-key="y&#10;">y</button>
                  <button type="button" class="p3-mini-btn" data-term-key="n&#10;">n</button>
                  <button type="button" class="p3-mini-btn" data-term-key="&#10;">Enter</button>
                  <button type="button" class="p3-mini-btn danger" data-term-key="&#x03;">Ctrl+C</button>
                </div>
              </div>
              <pre id="p3-term-log" class="p3-term-log">${escapeHtml(this.terminalLogs[this.activeTerminalId] || (typeof t === "function" ? t("等待输出…") : "等待输出…"))}</pre>
              <div class="p3-term-input-row">
                <input type="text" id="p3-term-input" class="p3-input monospaced" placeholder="${escapeHtml(typeof t === "function" ? t("向终端发送输入并回车…") : "向终端发送输入并回车…")}" />
                <button type="button" id="p3-term-send" class="p3-mini-btn primary">发送</button>
              </div>
            </div>
            <div class="p3-section-header" style="margin-top:16px;">全局后台任务 (${bgTasks.length})</div>
            <div class="p3-list">
              ${bgTasks.map((tk, idx) => `<div class="p3-row">
                <div class="p3-row-main">
                  <div class="p3-row-title">${escapeHtml(tk.title || tk.toolName || tk.commandLine || "任务")}</div>
                  <div class="p3-row-sub">${escapeHtml(tk.commandLine || "")}</div>
                </div>
                <div class="p3-row-actions">
                  <button type="button" class="p3-mini-btn" data-bg-log-idx="${idx}">日志</button>
                  ${tk.conversationId ? `<button type="button" class="p3-mini-btn" data-jump-cid="${escapeHtml(tk.conversationId)}">打开</button>` : ""}
                </div>
              </div>`).join("") || `<div class="p3-empty">暂无后台任务</div>`}
            </div>`;

          document.getElementById("btn-tasks-swarm-toggle-banner")?.addEventListener("click", () => {
            swarmMgr?.toggleBannerVisible?.(false);
            this.closeToolsBoard();
          });
          document.getElementById("btn-tasks-swarm-open")?.addEventListener("click", () => {
            this.closeToolsBoard();
            swarmMgr?.toggleSwarmModal?.(true);
          });
          document.getElementById("btn-devprev-refresh")?.addEventListener("click", () => {
            this.renderToolsTab(true);
          });
          body.querySelectorAll("[data-devprev-port]").forEach((btn) => {
            btn.addEventListener("click", () => {
              const port = btn.getAttribute("data-devprev-port");
              const title = btn.getAttribute("data-devprev-title") || "";
              if (!port) return;
              this.closeToolsBoard();
              this.openDevPreviewSheet(port, title);
            });
          });
          const submitManualPort = () => {
            const inp = document.getElementById("p3-devprev-port-input");
            const raw = (inp?.value || "").trim();
            if (!/^\d{4,5}$/.test(raw) || !this.isAllowedDevPreviewPort(Number(raw))) {
              showToast?.(tr("请输入有效的白名单开发端口（如 3000、5173、8080）"), 2600);
              return;
            }
            if (inp) inp.value = "";
            this.closeToolsBoard();
            this.openDevPreviewSheet(raw, `localhost:${raw}`);
          };
          document.getElementById("btn-devprev-port-open")?.addEventListener("click", submitManualPort);
          document.getElementById("p3-devprev-port-input")?.addEventListener("keydown", (e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              submitManualPort();
            }
          });

          document.getElementById("btn-term-create")?.addEventListener("click", async () => {
            try {
              const r = await fetch("/gateway/terminal/create", { method: "POST", headers: { "Content-Type": "application/json" }, body: "{}" });
              const d = await r.json().catch(() => ({}));
              if (d.terminalId) this.openTerminalStream(d.terminalId);
            } catch (err) {
              showToast?.(err?.message || tr("创建终端失败"), 2400);
            }
            this.renderToolsTab(false);
          });
          body.querySelectorAll("[data-term-open]").forEach((b) => {
            b.addEventListener("click", () => this.openTerminalStream(b.getAttribute("data-term-open")));
          });
          body.querySelectorAll("[data-term-close]").forEach((b) => {
            b.addEventListener("click", async () => {
              const tid = b.getAttribute("data-term-close");
              try {
                await fetch("/gateway/terminal/close", {
                  method: "POST",
                  headers: { "Content-Type": "application/json" },
                  body: JSON.stringify({ terminalId: tid }),
                });
                if (tid && this.activeTerminalId === tid) {
                  this._closeActiveTerminalStream();
                }
                if (tid) {
                  delete this.terminalLogs[tid];
                  if (this.terminalTitles) delete this.terminalTitles[tid];
                }
              } catch (err) {
                showToast?.(err?.message || tr("关闭终端失败"), 2400);
              }
              this.renderToolsTab(false);
            });
          });
          body.querySelectorAll("[data-term-key]").forEach((b) => {
            b.addEventListener("click", () => this.sendTerminalInput(b.getAttribute("data-term-key")));
          });
          document.getElementById("p3-term-send")?.addEventListener("click", () => {
            const inp = document.getElementById("p3-term-input");
            if (inp && inp.value !== "") {
              this.sendTerminalInput(inp.value + "\n");
              inp.value = "";
            }
          });
          document.getElementById("p3-term-input")?.addEventListener("keydown", (e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              document.getElementById("p3-term-send")?.click();
            }
          });
          body.querySelectorAll("[data-bg-log-idx]").forEach((b) => {
            b.addEventListener("click", async () => {
              const tk = bgTasks[Number(b.getAttribute("data-bg-log-idx"))];
              if (!tk) return;
              const fetchLog = async () => {
                const res = await fetch("/gateway/tasks/background/log", {
                  method: "POST",
                  credentials: "same-origin",
                  headers: { "Content-Type": "application/json" },
                  body: JSON.stringify({
                    taskId: tk.taskId || tk.id || "",
                    conversationId: tk.conversationId || "",
                    logUri: tk.logUri || "",
                    maxBytes: 32768,
                  }),
                });
                const d = await res.json().catch(() => ({}));
                const tr = (s) => (typeof t === "function" ? t(s) : s);
                if (!res.ok) return d.error || `HTTP ${res.status}`;
                return d.content || d.log || tr("(暂无日志输出)");
              };
              const tr = (s) => (typeof t === "function" ? t(s) : s);
              const viewer = window.MgyDialog?.viewerModal({
                title: `${tr("后台任务日志")} · ${tk.title || tk.toolName || tk.taskId || tr("任务")}`,
                initialText: tr("正在加载日志…"),
                onRefresh: fetchLog,
              });
              const txt = await fetchLog().catch((e) => tr("加载失败: ") + (e?.message || ""));
              viewer?.setText(txt);
            });
          });
          body.querySelectorAll("[data-jump-cid]").forEach((b) => {
            b.addEventListener("click", () => {
              const cid = b.getAttribute("data-jump-cid");
              this.closeToolsBoard();
              navigateTo?.(`#c=${cid}`);
            });
          });
        }
      } catch (err) {
        if (isStaleTabRender()) return;
        body.innerHTML = `<div class="sheet-state warn"><p>加载失败: ${escapeHtml(err.message)}</p></div>`;
      }
    },

    async acquireWsTicketQueryParam(sep = "&") {
      try {
        const doFetch = typeof originalFetch === "function" ? originalFetch : fetch;
        const resp = await doFetch("/api/v1/auth/ws-ticket", { method: "POST" });
        if (resp && resp.ok) {
          const data = await resp.json();
          if (data && data.ticket) {
            return `${sep}ticket=${encodeURIComponent(data.ticket)}`;
          }
        }
      } catch (_) {}
      return "";
    },

    async openTerminalStream(terminalId) {
      if (!terminalId) return;
      this.activeTerminalId = terminalId;
      const mySeq = (this._termStreamSeq = (this._termStreamSeq || 0) + 1);
      document.getElementById("p3-terminal-drawer")?.classList.remove("hidden");
      const label = document.getElementById("p3-term-active-label");
      if (label) {
        const termPrefix = typeof t === "function" ? t("终端") : "终端";
        label.innerHTML = `${escapeHtml(termPrefix)}: <span class="monospaced">${escapeHtml(terminalId)}</span>`;
      }
      if (this.activeTerminalWs) {
        const oldWs = this.activeTerminalWs;
        this.activeTerminalWs = null;
        oldWs.onmessage = null;
        oldWs.onerror = null;
        oldWs.onclose = null;
        try { oldWs.close(); } catch (_) {}
      }
      const ticketParam = await this.acquireWsTicketQueryParam("&");
      if (mySeq !== this._termStreamSeq || this.activeTerminalId !== terminalId) return;
      const proto = location.protocol === "https:" ? "wss:" : "ws:";
      const ws = new WebSocket(`${proto}//${location.host}/gateway/terminal/stream?terminalId=${encodeURIComponent(terminalId)}${ticketParam}`);
      this.activeTerminalWs = ws;
      ws.onclose = () => {
        if (this.activeTerminalWs === ws) this.activeTerminalWs = null;
      };
      ws.onerror = () => {
        if (this.activeTerminalWs === ws) this.activeTerminalWs = null;
      };
      ws.onmessage = (ev) => {
        if (this.activeTerminalWs !== ws) return;
        try {
          const msg = JSON.parse(ev.data);
          // Antigravity 2.39.0: update terminal header dynamically from live program titles.
          const liveTitle = msg.type === "title" ? msg.title : (msg.displayTitle || msg.windowTitle || "");
          if (liveTitle && typeof liveTitle === "string") {
            this.terminalTitles = this.terminalTitles || {};
            const titleKeys = Object.keys(this.terminalTitles);
            if (!(terminalId in this.terminalTitles) && titleKeys.length >= 32) {
              delete this.terminalTitles[titleKeys[0]];
            }
            this.terminalTitles[terminalId] = liveTitle;
            const lbl = document.getElementById("p3-term-active-label");
            if (lbl && this.activeTerminalId === terminalId) {
              lbl.innerHTML = `${escapeHtml(liveTitle)} <span class="monospaced" style="opacity:.55;font-size:11px;">(${escapeHtml(terminalId.slice(0, 8))})</span>`;
            }
            if (msg.type === "title") return;
          }
          const chunk = msg.output || msg.data || msg.chunk || "";
          if (chunk) {
            const logKeys = Object.keys(this.terminalLogs);
            if (!(terminalId in this.terminalLogs) && logKeys.length >= 32) {
              delete this.terminalLogs[logKeys[0]];
            }
            this.terminalLogs[terminalId] = ((this.terminalLogs[terminalId] || "") + chunk).slice(-8000);
            if (this.activeTerminalId === terminalId) {
              const pre = document.getElementById("p3-term-log");
              if (pre) {
                pre.textContent = this.terminalLogs[terminalId];
                pre.scrollTop = pre.scrollHeight;
              }
            }
          }
        } catch (_) {}
      };
    },

    async sendTerminalInput(input) {
      if (!this.activeTerminalId) return;
      try {
        await fetch("/gateway/terminal/input", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            terminalId: this.activeTerminalId,
            input,
            conversationId: activeCascadeId || "",
          }),
        });
      } catch (err) {
        showToast?.(err?.message || "发送终端输入失败");
      }
    },

