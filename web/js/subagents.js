// 子代理可见性。
//
// 父会话每次 invoke_subagent 在步骤流里产生一个 INVOKE_SUBAGENT 步骤，其 results[i].conversationId 指向子会话
// （子会话本身就是普通会话）。运行状态不在父会话里，由网关从会话列表快照补全后随流下发（stream 的 subagents[]）。
//
//   - 消息流里：在调用位置为每个子代理显示一张卡片（状态图标 / 角色 / 类型），点击进入子会话（只读）
//   - 底部浮层：只列仍在运行的子代理，可单独关停；结束或被关停后自动收起，不占位
//   - 子会话：只读（隐藏输入栏，换成提示条），返回回到父会话
// 关停走 POST /gateway/subagent/stop，网关只接受子代理会话，不会误停主会话。

const SUBAGENT_INITIAL_PAGE_SIZE = 20;
const SUBAGENT_PAGE_STEP = 30;

function partitionSubagents(list) {
  if (!Array.isArray(list) || list.length === 0) {
    return { running: [], finished: [] };
  }
  const indexed = list.map((item, idx) => ({ item, idx }));
  const cmpNewest = (a, b) => {
    const stepA = typeof a.item?.stepIndex === "number" ? a.item.stepIndex : Number.MIN_SAFE_INTEGER;
    const stepB = typeof b.item?.stepIndex === "number" ? b.item.stepIndex : Number.MIN_SAFE_INTEGER;
    if (stepA !== stepB) return stepB - stepA;
    return b.idx - a.idx;
  };
  const cmpRunning = (a, b) => {
    const wA = a.item?.waiting === true ? 1 : 0;
    const wB = b.item?.waiting === true ? 1 : 0;
    if (wA !== wB) return wB - wA;
    return cmpNewest(a, b);
  };
  const running = indexed.filter((x) => x.item && x.item.status === "running").sort(cmpRunning).map((x) => x.item);
  const finished = indexed.filter((x) => x.item && x.item.status !== "running").sort(cmpNewest).map((x) => x.item);
  return { running, finished };
}

const SubagentManager = {
  list: [], // 网关补全后的子代理（含 status / stepCount）
  byId: new Map(),
  parentId: "", // 非空说明当前会话本身是子代理
  role: "",
  model: "",
  _lastFloatingSig: "",
  _lastReadOnlySig: "",
  _syncGen: 0,
  _floatingLimit: SUBAGENT_INITIAL_PAGE_SIZE,
  _sheetTab: "running",
  _sheetUserSelectedTab: false,
  _sheetLimit: SUBAGENT_INITIAL_PAGE_SIZE,

  // 用 stream / messages 响应里的 subagents、parentConversationId、subagentRole、subagentModel 同步状态
  sync(data) {
    this._syncGen = (this._syncGen || 0) + 1;
    const list = data && Array.isArray(data.subagents) ? data.subagents : [];
    this.list = list;
    this.byId = new Map(list.map((s) => [s.conversationId, s]));
    this.parentId = (data && typeof data.parentConversationId === "string" ? data.parentConversationId : "").trim();
    this.role = (data && data.subagentRole) || "";
    const resolvedModel =
      (data && typeof data.subagentModel === "string" && data.subagentModel.trim()) ||
      (data && data.contextMeter && typeof data.contextMeter.modelName === "string" && data.contextMeter.modelName.trim()) ||
      (data && typeof data.activeModelName === "string" && data.activeModelName.trim()) ||
      "";
    this.model = this.parentId ? resolvedModel : "";
    this.renderFloating();
    this.applyReadOnly(data && data.status === "CASCADE_RUN_STATUS_RUNNING");
    if (document.getElementById("mgy-subagents-sheet-overlay")) {
      this._renderListSheetBody();
    }
  },

  reset() {
    this._floatingLimit = SUBAGENT_INITIAL_PAGE_SIZE;
    this._sheetUserSelectedTab = false;
    this._sheetLimit = SUBAGENT_INITIAL_PAGE_SIZE;
    this.closeListSheet();
    this.sync(null);
  },

  partition() {
    return partitionSubagents(this.list);
  },

  statusOf(conversationId) {
    const s = this.byId.get(conversationId);
    return s ? s.status || "" : "";
  },

  renderFloating() {
    const card = document.getElementById("subagents-card");
    if (!card) return;
    const { running } = this.partition();
    const lang = window.I18n?.getLanguage?.() || "";
    if (running.length === 0 || this.parentId) {
      const emptySig = "empty";
      this._floatingLimit = SUBAGENT_INITIAL_PAGE_SIZE;
      if (this._lastFloatingSig === emptySig && card.classList.contains("hidden")) {
        return;
      }
      this._lastFloatingSig = emptySig;
      card.classList.add("hidden");
      if (card.innerHTML !== "") card.innerHTML = "";
      return;
    }
    const visibleRunning = running.slice(0, Math.max(1, this._floatingLimit));
    const remaining = Math.max(0, running.length - visibleRunning.length);
    const sig = `${lang}|${running.length}|${visibleRunning.length}|` + visibleRunning
      .map((s) => `${s.conversationId || ""}:${s.role || ""}:${s.typeName || ""}:${s.runtimeModel || ""}:${s.modelTier || ""}:${s.stepCount || 0}`)
      .join(";");
    if (this._lastFloatingSig === sig && !card.classList.contains("hidden")) {
      return;
    }
    this._lastFloatingSig = sig;
    card.classList.remove("hidden");
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    const singleHeaderAttrs = running.length === 1
      ? ` data-act="open" data-id="${escapeHtml(running[0].conversationId)}" style="cursor:pointer;"`
      : "";
    const runningHeaderText =
      tr(`${running.length} 个子代理运行中`) + (running.length === 1 ? ` · ${tr("点击查看 ›")}` : "");
    card.innerHTML =
      `<div class="subagents-header"${singleHeaderAttrs}><div class="ios-spinner subagents-spinner"></div><span>${escapeHtml(runningHeaderText)}</span></div>` +
      visibleRunning
        .map((s) => {
          const rawName = subagentDisplayName(s);
          const dispName = window.AIAssist?.getCachedSubagentText?.(rawName) || rawName;
          return `<div class="subagents-row" data-id="${escapeHtml(s.conversationId)}">
            <button type="button" class="subagents-open" data-act="open" data-id="${escapeHtml(s.conversationId)}">
              <span class="subagents-name" data-raw-text="${escapeHtml(rawName)}" data-i18n-skip="1">${escapeHtml(dispName)}</span>
              <span class="subagents-meta">${escapeHtml([s.typeName ? tr(s.typeName) : "", subagentModelBadge(s), s.stepCount ? tr(`${s.stepCount} 步`) : ""].filter(Boolean).join(" · "))}</span>
            </button>
            <button type="button" class="subagents-stop" data-act="stop" data-id="${escapeHtml(s.conversationId)}" data-feature="subagents" aria-label="${escapeHtml(tr("关停子代理"))}" title="${escapeHtml(tr("关停子代理"))}"><i></i></button>
          </div>`;
        })
        .join("") +
      (remaining > 0
        ? `<div class="subagents-more-bar"><button type="button" class="subagents-more-btn" data-act="more-floating">${escapeHtml(tr("加载更多"))} (${remaining})</button></div>`
        : "");
    window.AIAssist?.hydrateSubagentElements?.(card, false);
  },

  closeListSheet() {
    const existing = document.getElementById("mgy-subagents-sheet-overlay");
    if (existing) existing.remove();
    if (this._sheetEscHandler) {
      document.removeEventListener("keydown", this._sheetEscHandler);
      this._sheetEscHandler = null;
    }
  },

  openListSheet(initialTab) {
    this.closeListSheet();
    const { running, finished } = this.partition();
    if (initialTab === "running" || initialTab === "finished") {
      this._sheetTab = initialTab;
      this._sheetUserSelectedTab = true;
    } else {
      this._sheetTab = running.length > 0 ? "running" : "finished";
      this._sheetUserSelectedTab = false;
    }
    this._sheetLimit = SUBAGENT_INITIAL_PAGE_SIZE;

    const overlay = document.createElement("div");
    overlay.id = "mgy-subagents-sheet-overlay";
    overlay.className = "subagents-sheet-overlay";
    overlay.innerHTML = `<div class="subagents-sheet-card" role="dialog" aria-modal="true" aria-label="${escapeHtml(typeof t === "function" ? t("子智能体") : "子智能体")}"></div>`;
    overlay.addEventListener("click", (e) => {
      if (e.target === overlay) {
        this.closeListSheet();
        return;
      }
      const btn = e.target.closest("[data-act]");
      if (!btn) return;
      const act = btn.getAttribute("data-act");
      const id = btn.getAttribute("data-id") || "";
      if (act === "close-sheet") {
        this.closeListSheet();
      } else if (act === "tab-running" || act === "tab-finished") {
        this._sheetUserSelectedTab = true;
        this._sheetTab = act === "tab-running" ? "running" : "finished";
        this._sheetLimit = SUBAGENT_INITIAL_PAGE_SIZE;
        this._renderListSheetBody();
      } else if (act === "more-sheet") {
        this._sheetLimit = Math.max(SUBAGENT_INITIAL_PAGE_SIZE, this._sheetLimit) + SUBAGENT_PAGE_STEP;
        this._renderListSheetBody();
      } else if (act === "collapse-sheet") {
        this._sheetLimit = SUBAGENT_INITIAL_PAGE_SIZE;
        this._renderListSheetBody();
      } else if (act === "open-sheet-item" && id) {
        const live = this.byId.get(id) || { conversationId: id };
        if (live.status === "gone") return;
        this.closeListSheet();
        if (window.Phase3?.openSubagentDetail) window.Phase3.openSubagentDetail(live);
        else navigateTo(`#c=${id}`);
      } else if (act === "stop-sheet-item" && id) {
        this.stop(id);
      }
    });
    document.body.appendChild(overlay);
    this._sheetEscHandler = (e) => {
      if (e.key === "Escape") this.closeListSheet();
    };
    document.addEventListener("keydown", this._sheetEscHandler);
    this._renderListSheetBody();
  },

  _renderListSheetBody() {
    const card = document.querySelector("#mgy-subagents-sheet-overlay .subagents-sheet-card");
    if (!card) return;
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    const { running, finished } = this.partition();
    const total = running.length + finished.length;
    if (!this._sheetUserSelectedTab) {
      this._sheetTab = running.length > 0 ? "running" : "finished";
    } else if (this._sheetTab === "running" && running.length === 0 && finished.length > 0) {
      this._sheetTab = "finished";
    } else if (this._sheetTab === "finished" && finished.length === 0 && running.length > 0) {
      this._sheetTab = "running";
    }
    const items = this._sheetTab === "running" ? running : finished;
    const shown = items.slice(0, Math.max(1, this._sheetLimit));
    const remaining = Math.max(0, items.length - shown.length);

    card.innerHTML = `
      <div class="subagents-sheet-head">
        <div class="subagents-sheet-title-wrap">
          <span class="subagents-sheet-title">${escapeHtml(tr("子智能体"))}</span>
          <span class="subagents-sheet-count">${total}</span>
        </div>
        <button type="button" class="subagents-sheet-close" data-act="close-sheet" aria-label="${escapeHtml(tr("关闭"))}">×</button>
      </div>
      <div class="subagents-sheet-tabs" role="tablist">
        <button type="button" role="tab" class="subagents-tab${this._sheetTab === "running" ? " active" : ""}" data-act="tab-running"${running.length === 0 && this._sheetTab !== "running" ? " disabled" : ""}>
          ${running.length > 0 ? '<span class="subagents-dot running"></span>' : ""}
          <span>${escapeHtml(tr("运行中"))}</span>
          <span class="subagents-tab-count">${running.length}</span>
        </button>
        <button type="button" role="tab" class="subagents-tab${this._sheetTab === "finished" ? " active" : ""}" data-act="tab-finished"${finished.length === 0 && this._sheetTab !== "finished" ? " disabled" : ""}>
          <span>${escapeHtml(tr("已结束"))}</span>
          <span class="subagents-tab-count">${finished.length}</span>
        </button>
      </div>
      <div class="subagents-list-body">
        ${shown.map((s) => {
          const rawName = subagentDisplayName(s);
          const dispName = window.AIAssist?.getCachedSubagentText?.(rawName) || rawName;
          const isRunning = s.status === "running";
          const isGone = s.status === "gone";
          const metaParts = [
            s.typeName && s.typeName !== rawName ? tr(s.typeName) : "",
            subagentModelBadge(s),
            subagentStatusText(s.status || ""),
            s.stepCount ? tr(`${s.stepCount} 步`) : "",
          ].filter(Boolean);
          return `<div class="subagents-row" data-id="${escapeHtml(s.conversationId)}">
            <button type="button" class="subagents-open" data-act="open-sheet-item" data-id="${escapeHtml(s.conversationId)}"${isGone ? " disabled" : ""}>
              <span class="subagents-row-head">
                <span class="subagents-dot ${isRunning ? "running" : "done"}"></span>
                <span class="subagents-name" data-raw-text="${escapeHtml(rawName)}" data-i18n-skip="1">${escapeHtml(dispName)}</span>
              </span>
              ${metaParts.length ? `<span class="subagents-meta">${escapeHtml(metaParts.join(" · "))}</span>` : ""}
            </button>
            ${isRunning ? `<button type="button" class="subagents-stop" data-act="stop-sheet-item" data-id="${escapeHtml(s.conversationId)}" data-feature="subagents" aria-label="${escapeHtml(tr("关停子代理"))}" title="${escapeHtml(tr("关停子代理"))}"><i></i></button>` : ""}
          </div>`;
        }).join("")}
        ${(remaining > 0 || this._sheetLimit > SUBAGENT_INITIAL_PAGE_SIZE) ? `
          <div class="subagents-more-bar">
            ${remaining > 0 ? `<button type="button" class="subagents-more-btn" data-act="more-sheet">${escapeHtml(tr("加载更多"))} (${remaining})</button>` : ""}
            ${this._sheetLimit > SUBAGENT_INITIAL_PAGE_SIZE ? `<button type="button" class="subagents-more-btn secondary" data-act="collapse-sheet">${escapeHtml(tr("收起"))}</button>` : ""}
          </div>
        ` : ""}
      </div>
    `;
    window.AIAssist?.hydrateSubagentElements?.(card, false);
  },

  // 子代理会话只读：隐藏输入栏，显示提示条（运行中可关停）
  applyReadOnly(isRunning) {
    const view = document.getElementById("view-chat");
    const bar = document.getElementById("subagent-bar");
    const readOnly = !!this.parentId;
    if (view && view.classList.contains("subagent-readonly") !== readOnly) {
      view.classList.toggle("subagent-readonly", readOnly);
    }
    // 子会话没有列表标题时，导航栏显示它的角色
    const titleEl = document.getElementById("chat-title-text");
    if (readOnly && this.role && titleEl && (!titleEl.textContent || titleEl.textContent === "会话详情")) {
      titleEl.textContent = this.role;
    }
    if (!bar) return;
    const lang = window.I18n?.getLanguage?.() || "";
    if (!readOnly) {
      const emptySig = "ro-off";
      if (this._lastReadOnlySig === emptySig && bar.classList.contains("hidden")) {
        return;
      }
      this._lastReadOnlySig = emptySig;
      bar.classList.add("hidden");
      if (bar.innerHTML !== "") bar.innerHTML = "";
      return;
    }
    const roSig = `ro-on|${lang}|${this.parentId}|${this.role}|${this.model}|${isRunning ? 1 : 0}`;
    if (this._lastReadOnlySig === roSig && !bar.classList.contains("hidden")) {
      return;
    }
    this._lastReadOnlySig = roSig;
    bar.classList.remove("hidden");
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    const modelText = this.model
      ? (typeof formatFullNameToCompact === "function"
          ? formatFullNameToCompact(this.model).replace("· Orchestrator", "· Orch") || this.model
          : this.model)
      : "";
    bar.innerHTML = `<div class="subagent-bar-text"><div class="subagent-bar-title-row"><div class="subagent-bar-title">${escapeHtml(tr("子代理会话 · 只读"))}</div>${modelText ? `<span class="subagent-bar-model" title="${escapeHtml(this.model)}">${escapeHtml(modelText)}</span>` : ""}</div>${this.role ? `<div class="subagent-bar-role">${escapeHtml(this.role)}</div>` : ""}</div>
      ${isRunning ? `<button type="button" class="subagent-bar-stop" data-act="stop-self" data-feature="subagents">${escapeHtml(tr("关停"))}</button>` : ""}`;
  },

  async stop(conversationId) {
    if (!conversationId) return;
    if (!(await window.MgyDialog.confirm(typeof t === "function" ? t("关停这个子代理？\n它正在进行的工作会被中断，已完成的内容会保留。") : "关停这个子代理？\n它正在进行的工作会被中断，已完成的内容会保留。", { destructive: true }))) return;
    triggerHaptic("medium");
    // 乐观收起：立刻从运行列表里去掉
    const genAtStop = this._syncGen || 0;
    const prev = this.list;
    this.list = this.list.map((s) => (s.conversationId === conversationId ? { ...s, status: "done" } : s));
    this.byId = new Map(this.list.map((s) => [s.conversationId, s]));
    this.renderFloating();
    if (document.getElementById("mgy-subagents-sheet-overlay")) this._renderListSheetBody();
    try {
      await postGatewayJson("/gateway/subagent/stop", { conversationId });
    } catch (err) {
      if ((this._syncGen || 0) === genAtStop) {
        this.list = prev;
        this.byId = new Map(prev.map((s) => [s.conversationId, s]));
        this.renderFloating();
        if (document.getElementById("mgy-subagents-sheet-overlay")) this._renderListSheetBody();
      }
      const tr = (s) => (typeof t === "function" ? t(s) : s);
      showToast(tr("关停子代理失败：") + (err.message || tr("请稍后重试")), 3200);
    }
  },

  // 返回目标：子代理或搜索直达的 /btw 旁路会话回到父会话，其余回到列表
  backHash() {
    if (this.parentId) return `#c=${this.parentId}`;
    const active = typeof activeCascadeId === "string" ? activeCascadeId : "";
    const btwParent = active && window._sideQuestionBackParent && window._sideQuestionBackParent[active];
    if (btwParent && btwParent !== active) return `#c=${btwParent}`;
    return "#";
  },
};

function subagentDisplayName(s) {
  const role = (s.role || "").trim();
  if (role) return role;
  const type = (s.typeName || "").trim();
  if (type) return type;
  return String(s.conversationId || "").slice(0, 8);
}

function subagentStatusText(status) {
  const tr = (s) => (typeof t === "function" ? t(s) : s);
  return status === "running" ? tr("运行中") : status === "gone" ? tr("已清理") : status === "done" ? tr("已结束") : "";
}

function subagentRequestedTier(s) {
  const raw = (s && s.modelTier ? String(s.modelTier) : "").trim();
  if (!raw) return "";
  return raw.replace(/^MODEL_TIER_/i, "").replace(/_/g, " ").trim().toLowerCase();
}

function subagentModelBadge(s) {
  const rt = (s && s.runtimeModel ? String(s.runtimeModel) : "").trim();
  if (rt) {
    const compact = typeof formatFullNameToCompact === "function" ? formatFullNameToCompact(rt) : rt;
    return compact.replace("· Orchestrator", "· Orch") || rt;
  }
  const tier = subagentRequestedTier(s);
  if (!tier) return "";
  return tier.split(/\s+/).map((w) => w.charAt(0).toUpperCase() + w.slice(1)).join(" ");
}

function subagentGroupModelSummary(subs) {
  if (!Array.isArray(subs) || subs.length === 0) return "";
  const seen = [];
  for (const sub of subs) {
    const live = SubagentManager.byId.get(sub.conversationId) || {};
    const merged = { ...sub, ...live, runtimeModel: live.runtimeModel || sub.runtimeModel };
    const badge = subagentModelBadge(merged);
    if (badge && !seen.includes(badge)) seen.push(badge);
  }
  if (seen.length === 0) return "";
  if (seen.length <= 2) return seen.join(" / ");
  return `${seen[0]} +${seen.length - 1}`;
}

// 消息流里的内联卡片（由 chat.js generateItemHtml 调用）
function buildSubagentCardHtml(sub) {
  const status = SubagentManager.statusOf(sub.conversationId) || "";
  const live = SubagentManager.byId.get(sub.conversationId) || {};
  const merged = { ...sub, ...live, runtimeModel: live.runtimeModel || sub.runtimeModel };
  const tr = (s) => (typeof t === "function" ? t(s) : s);
  const name = subagentDisplayName(merged);
  const dispName = window.AIAssist?.getCachedSubagentText?.(name) || name;
  const metaParts = [];
  if (merged.typeName && merged.typeName !== name) metaParts.push(tr(merged.typeName));
  const modelBadge = subagentModelBadge(merged);
  if (modelBadge) metaParts.push(modelBadge);
  if (status && status !== "done") metaParts.push(subagentStatusText(status));
  if (status === "running" && live.stepCount) metaParts.push(tr(`${live.stepCount} 步`));
  const icon =
    status === "running"
      ? '<div class="ios-spinner subagent-icon-spin"></div>'
      : status === "gone"
      ? '<span class="subagent-icon gone">?</span>'
      : '<span class="subagent-icon done">✓</span>';
  const clickable = status !== "gone";
  return `<button type="button" class="subagent-card" data-id="${escapeHtml(sub.conversationId)}" ${clickable ? "" : "disabled"}>
    ${icon}
    <span class="subagent-main"><span class="subagent-name" data-raw-text="${escapeHtml(name)}" data-i18n-skip="1">${escapeHtml(dispName)}</span>${metaParts.length ? `<span class="subagent-meta">${escapeHtml(metaParts.join(" · "))}</span>` : ""}</span>
    ${clickable ? '<svg width="8" height="14" viewBox="0 0 8 14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="1 1 7 7 1 13"></polyline></svg>' : ""}
  </button>`;
}

function initSubagents() {
  document.getElementById("messages-stream")?.addEventListener("click", (e) => {
    const card = e.target.closest(".subagent-card");
    if (!card || card.disabled) return;
    const id = card.getAttribute("data-id");
    if (!id) return;
    const live = SubagentManager.byId.get(id);
    if (live && (live.status === "running" || (live.typeName || "").toLowerCase().includes("browser")) && window.Phase3?.openSubagentDetail) {
      window.Phase3.openSubagentDetail(live);
    } else {
      navigateTo(`#c=${id}`);
    }
  });
  document.getElementById("subagents-card")?.addEventListener("click", (e) => {
    const btn = e.target.closest("[data-act]");
    if (!btn) return;
    const id = btn.getAttribute("data-id");
    if (btn.getAttribute("data-act") === "open" && id) {
      const live = SubagentManager.byId.get(id) || { conversationId: id, status: "running" };
      if (window.Phase3?.openSubagentDetail) window.Phase3.openSubagentDetail(live);
      else navigateTo(`#c=${id}`);
    } else if (btn.getAttribute("data-act") === "stop") {
      SubagentManager.stop(id);
    } else if (btn.getAttribute("data-act") === "more-floating") {
      SubagentManager._floatingLimit = Math.max(SUBAGENT_INITIAL_PAGE_SIZE, SubagentManager._floatingLimit) + SUBAGENT_PAGE_STEP;
      SubagentManager.renderFloating();
    }
  });
  document.getElementById("subagent-bar")?.addEventListener("click", (e) => {
    if (e.target.closest('[data-act="stop-self"]')) SubagentManager.stop(activeCascadeId);
  });
}
