// Shared AI Assist Dual-Channel Next-Prompt Engine & Translation Diagnostic Logs UI for Web PWA
// Calls GET/POST /gateway/ai-assist/prefs (nextPromptEngineMode + testTarget:"next_prompt")
// and GET/DELETE /gateway/ai-assist/logs.
(() => {
  if (window.MgyAIAssistExtras) return;

  const _t = (s) => (typeof window.t === "function" ? window.t(s) : s);
  const _esc = (s) =>
    String(s ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");

  let lastStatus = null;

  function fetchSharedAIAssistPrefs(force = false) {
    const now = Date.now();
    if (!force) {
      if (window.__MGY_AI_PREFS_CACHE__ && (now - window.__MGY_AI_PREFS_CACHE__.at) < 5000) {
        return Promise.resolve(window.__MGY_AI_PREFS_CACHE__.data);
      }
      if (window.__MGY_AI_PREFS_PROMISE__) {
        return window.__MGY_AI_PREFS_PROMISE__;
      }
    }
    const p = fetch("/gateway/ai-assist/prefs", { credentials: "same-origin" })
      .then(async (res) => {
        if (!res || !res.ok) return null;
        const data = await res.json().catch(() => null);
        if (data) {
          window.__MGY_AI_PREFS_CACHE__ = { data, at: Date.now() };
        }
        return data;
      })
      .catch(() => null)
      .finally(() => {
        if (window.__MGY_AI_PREFS_PROMISE__ === p) {
          window.__MGY_AI_PREFS_PROMISE__ = null;
        }
      });
    window.__MGY_AI_PREFS_PROMISE__ = p;
    return p;
  }

  window.__MGY_FETCH_AI_PREFS__ = fetchSharedAIAssistPrefs;

  function summarizeNextPromptEngine(data) {
    const mode = String(data?.prefs?.nextPromptEngineMode || "").trim().toLowerCase();
    if (!mode || mode === "inherit") return _t("跟随翻译通道");
    if (mode === "builtin") return _t("Antigravity 内置");
    return data?.prefs?.nextPromptCustomModel || data?.nextPromptModelName || mode;
  }

  async function refreshSummary(force = false) {
    try {
      const data = await fetchSharedAIAssistPrefs(force);
      if (!data) return;
      lastStatus = data;
      const lbl = document.getElementById("settings-ai-next-prompt-engine-name");
      if (lbl) lbl.textContent = summarizeNextPromptEngine(data);
    } catch (_) {}
  }

  async function openNextPromptEngineModal() {
    await refreshSummary(true);
    const data = lastStatus || {};
    const prefs = data.prefs || {};
    const providers = Array.isArray(data.providers) && data.providers.length
      ? data.providers
      : [
          { id: "builtin", name: "Antigravity 内置", defaultBaseUrl: "", defaultModel: "" },
          { id: "openai", name: "OpenAI 兼容", defaultBaseUrl: "https://api.openai.com/v1", defaultModel: "gpt-4o-mini" },
          { id: "gemini", name: "Gemini API", defaultBaseUrl: "https://generativelanguage.googleapis.com", defaultModel: "gemini-2.5-flash" },
          { id: "anthropic", name: "Anthropic", defaultBaseUrl: "https://api.anthropic.com", defaultModel: "claude-haiku-4-5" },
        ];

    let overlay = document.getElementById("sheet-ai-next-prompt-engine");
    if (!overlay) {
      overlay = document.createElement("div");
      overlay.id = "sheet-ai-next-prompt-engine";
      overlay.className = "ios-sheet-overlay hidden";
      overlay.setAttribute("role", "dialog");
      overlay.setAttribute("aria-modal", "true");
      overlay.innerHTML = `
        <div class="ios-sheet-card">
          <div class="sheet-grabber"></div>
          <div class="sheet-header">
            <h3 class="sheet-title">${_esc(_t("提示词建议通道"))}</h3>
            <button type="button" class="sheet-header-btn" id="btn-np-eng-close" aria-label="${_esc(_t("关闭"))}">✕</button>
          </div>
          <div id="mgy-np-eng-body" style="padding:14px 16px calc(18px + env(safe-area-inset-bottom, 0px));display:flex;flex-direction:column;gap:12px;max-height:76dvh;overflow-y:auto;"></div>
        </div>`;
      document.body.appendChild(overlay);
      overlay.addEventListener("click", (e) => { if (e.target === overlay) overlay.classList.add("hidden"); });
      overlay.querySelector("#btn-np-eng-close")?.addEventListener("click", () => overlay.classList.add("hidden"));
    }

    let mode = String(prefs.nextPromptEngineMode || "").trim().toLowerCase() || "inherit";
    let baseUrl = String(prefs.nextPromptCustomBaseUrl || "");
    let model = String(prefs.nextPromptCustomModel || "");
    let apiKey = "";
    let feedback = "";
    let feedbackOk = true;

    const originSlotKey = (m, rawUrl) => {
      const mm = String(m || "").trim().toLowerCase();
      if (!mm || mm === "inherit" || mm === "builtin") return "";
      const sp = providers.find((p) => p.id === mm);
      const eff = String(rawUrl || "").trim() || (sp && sp.defaultBaseUrl) || "";
      if (!eff) return "";
      try {
        const u = new URL(eff);
        const scheme = u.protocol.replace(":", "").toLowerCase();
        if (scheme !== "http" && scheme !== "https") return "";
        const rawHost = (u.hostname || "").toLowerCase().trim();
        if (!rawHost) return "";
        const host = rawHost.includes(":") && !rawHost.startsWith("[") ? `[${rawHost}]` : rawHost;
        const port = u.port || "";
        const includePort = Boolean(port) && !((scheme === "https" && port === "443") || (scheme === "http" && port === "80"));
        const origin = includePort ? `${scheme}://${host}:${port}` : `${scheme}://${host}`;
        return `${mm}|${origin}`;
      } catch (_) {
        return "";
      }
    };

    const savedProfileForMode = (m) => {
      const mm = String(m || "").trim().toLowerCase();
      if (!mm || mm === "inherit" || mm === "builtin") return null;
      const curData = lastStatus || data || {};
      const curPrefs = curData.prefs || {};
      const activeNP = String(curPrefs.nextPromptEngineMode || "").trim().toLowerCase();
      if (activeNP === mm) {
        const u = String(curPrefs.nextPromptCustomBaseUrl || "").trim();
        const mod = String(curPrefs.nextPromptCustomModel || "").trim();
        if (u || mod) return { baseUrl: u, model: mod };
      }
      const npp = curData.nextPromptProviderProfiles && curData.nextPromptProviderProfiles[mm];
      if (npp && (String(npp.baseUrl || "").trim() || String(npp.model || "").trim())) {
        return { baseUrl: String(npp.baseUrl || "").trim(), model: String(npp.model || "").trim() };
      }
      const pp = curData.providerProfiles && curData.providerProfiles[mm];
      if (pp && (String(pp.baseUrl || "").trim() || String(pp.model || "").trim())) {
        return { baseUrl: String(pp.baseUrl || "").trim(), model: String(pp.model || "").trim() };
      }
      return null;
    };

    const savedMaskedKeyFor = (m, rawUrl) => {
      const curData = lastStatus || data || {};
      const slot = originSlotKey(m, rawUrl);
      const slots = curData.savedKeySlots || {};
      if (slot && typeof slots[slot] === "string" && slots[slot].trim()) {
        return slots[slot].trim();
      }
      if (Object.keys(slots).length === 0 && curData.nextPromptHasCustomApiKey) {
        const activeNP = String(curData.prefs?.nextPromptEngineMode || "").trim().toLowerCase();
        if (activeNP === m && slot && slot === originSlotKey(activeNP, curData.prefs?.nextPromptCustomBaseUrl || "")) {
          return curData.nextPromptMaskedApiKey || "••••";
        }
      }
      return "";
    };

    const bodyEl = overlay.querySelector("#mgy-np-eng-body");
    const render = () => {
      const isCustom = mode !== "inherit" && mode !== "builtin";
      const curSpec = providers.find((p) => p.id === mode) || {};
      const slotMasked = isCustom ? savedMaskedKeyFor(mode, baseUrl) : "";
      const builtinNotice = mode === "builtin"
        ? (curSpec.notice || _t("说明：Antigravity 内置引擎通过本地 language_server 的 GetModelResponse RPC 调用轻量模型执行翻译/推理，会消耗少量 Antigravity 订阅额度。如果您担心额度或账号风控风险，建议选择 OpenAI 兼容、Gemini 或 Anthropic 等自定义推理/翻译引擎。"))
        : "";
      bodyEl.innerHTML = `
        <div style="font-size:12.5px;color:var(--ios-secondary-label,#8e8e93);line-height:1.45;">
          ${_esc(_t("可为「下一步提示词建议」单独指定更快的模型通道；选择「跟随翻译通道」则与智能翻译共用同一引擎。"))}
        </div>
        <div style="display:flex;flex-direction:column;gap:6px;">
          <label style="font-size:12px;color:var(--ios-secondary-label,#8e8e93);">${_esc(_t("通道模式"))}</label>
          <select id="np-eng-mode" class="p3-input">
            <option value="inherit"${mode === "inherit" ? " selected" : ""}>${_esc(_t("跟随翻译通道"))}</option>
            ${providers.map((p) => `<option value="${_esc(p.id)}"${mode === p.id ? " selected" : ""}>${_esc(_t(p.name || p.id))}</option>`).join("")}
          </select>
        </div>
        ${builtinNotice ? `<div class="ai-engine-builtin-notice" style="margin:2px 0;">${_esc(builtinNotice)}</div>` : ""}
        ${isCustom ? `
          <div style="display:flex;flex-direction:column;gap:6px;">
            <label style="font-size:12px;color:var(--ios-secondary-label,#8e8e93);">Base URL</label>
            <input id="np-eng-url" type="url" class="p3-input monospaced" value="${_esc(baseUrl)}" placeholder="${_esc(curSpec.defaultBaseUrl || "https://api.openai.com/v1")}" />
          </div>
          <div style="display:flex;flex-direction:column;gap:6px;">
            <label id="np-eng-key-lbl" style="font-size:12px;color:var(--ios-secondary-label,#8e8e93);">API Key ${slotMasked ? `(${_esc(_t("已保存: ") + slotMasked)})` : ""}</label>
            <input id="np-eng-key" type="password" class="p3-input monospaced" value="${_esc(apiKey)}" placeholder="${_esc(_t("留空保持现有密钥"))}" autocomplete="off" />
          </div>
          <div style="display:flex;flex-direction:column;gap:6px;">
            <label style="font-size:12px;color:var(--ios-secondary-label,#8e8e93);">Model ID</label>
            <input id="np-eng-model" type="text" class="p3-input monospaced" value="${_esc(model)}" placeholder="${_esc(curSpec.defaultModel || "model-id")}" />
          </div>
        ` : ""}
        ${feedback ? `<div style="font-size:12.5px;padding:9px 11px;border-radius:10px;background:${feedbackOk ? "rgba(48,209,88,0.14)" : "rgba(255,69,58,0.14)"};color:${feedbackOk ? "var(--ios-green,#30d158)" : "var(--ios-red,#ff453a)"};">${_esc(feedback)}</div>` : ""}
        <div style="display:flex;gap:10px;margin-top:4px;">
          <button type="button" id="btn-np-eng-save" class="v233-btn" style="flex:1;padding:10px;">${_esc(_t("仅保存"))}</button>
          <button type="button" id="btn-np-eng-test" class="v233-btn primary" style="flex:1.3;padding:10px;">${_esc(_t("保存并测试"))}</button>
        </div>
      `;

      bodyEl.querySelector("#np-eng-mode")?.addEventListener("change", (e) => {
        mode = e.target.value;
        apiKey = "";
        if (mode === "inherit" || mode === "builtin") {
          baseUrl = "";
          model = "";
        } else {
          const sp = providers.find((p) => p.id === mode);
          const saved = savedProfileForMode(mode);
          baseUrl = (saved && saved.baseUrl) ? saved.baseUrl : (sp?.defaultBaseUrl || "");
          model = (saved && saved.model) ? saved.model : (sp?.defaultModel || "");
        }
        feedback = "";
        render();
      });
      bodyEl.querySelector("#np-eng-url")?.addEventListener("input", (e) => {
        baseUrl = e.target.value;
        const keyLbl = bodyEl.querySelector("#np-eng-key-lbl");
        if (keyLbl) {
          const masked = savedMaskedKeyFor(mode, baseUrl);
          keyLbl.textContent = masked ? `API Key (${_t("已保存: ") + masked})` : "API Key";
        }
      });
      bodyEl.querySelector("#np-eng-key")?.addEventListener("input", (e) => { apiKey = e.target.value; });
      bodyEl.querySelector("#np-eng-model")?.addEventListener("input", (e) => { model = e.target.value; });

      const submit = async (withTest) => {
        const isNonCustom = mode === "inherit" || mode === "builtin";
        const patch = {
          nextPromptEngineMode: mode === "inherit" ? "" : mode,
        };
        if (!isNonCustom) {
          patch.nextPromptCustomBaseUrl = baseUrl.trim();
          patch.nextPromptCustomModel = model.trim();
          if (apiKey.trim()) patch.nextPromptCustomApiKey = apiKey.trim();
        }
        if (withTest) {
          patch.testConnection = true;
          patch.testTarget = "next_prompt";
        }
        const saveBtn = bodyEl.querySelector("#btn-np-eng-save");
        const testBtn = bodyEl.querySelector("#btn-np-eng-test");
        if (saveBtn) saveBtn.disabled = true;
        if (testBtn) testBtn.disabled = true;
        try {
          const res = await fetch("/gateway/ai-assist/prefs", {
            method: "POST",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(patch),
          });
          const resp = await res.json().catch(() => ({}));
          if (!res.ok) throw new Error(resp.error || `HTTP ${res.status}`);
          lastStatus = resp;
          window.__MGY_AI_PREFS_CACHE__ = { data: resp, at: Date.now() };
          window.__MGY_AI_PREFS_PROMISE__ = null;
          apiKey = "";
          const lbl = document.getElementById("settings-ai-next-prompt-engine-name");
          if (lbl) lbl.textContent = summarizeNextPromptEngine(resp);
          if (withTest && typeof resp.testOk === "boolean") {
            feedbackOk = resp.testOk;
            feedback = resp.testMessage || (resp.testOk ? _t("建议通道测试成功") : _t("建议通道测试失败"));
            if (resp.testLatencyMs > 0) feedback += ` (${resp.testLatencyMs}ms)`;
          } else {
            feedbackOk = true;
            feedback = _t("配置已保存并立即生效");
          }
          render();
        } catch (err) {
          feedbackOk = false;
          feedback = err?.message || _t("保存失败");
          render();
        }
      };

      bodyEl.querySelector("#btn-np-eng-save")?.addEventListener("click", () => submit(false));
      bodyEl.querySelector("#btn-np-eng-test")?.addEventListener("click", () => submit(true));
    };

    overlay.classList.remove("hidden");
    render();
  }

  async function openTranslationLogsModal() {
    let overlay = document.getElementById("sheet-ai-translation-logs");
    if (!overlay) {
      overlay = document.createElement("div");
      overlay.id = "sheet-ai-translation-logs";
      overlay.className = "ios-sheet-overlay hidden";
      overlay.setAttribute("role", "dialog");
      overlay.setAttribute("aria-modal", "true");
      overlay.innerHTML = `
        <div class="ios-sheet-card">
          <div class="sheet-grabber"></div>
          <div class="sheet-header">
            <h3 class="sheet-title">${_esc(_t("翻译日志与模块诊断"))}</h3>
            <button type="button" class="sheet-header-btn" id="btn-ai-logs-close" aria-label="${_esc(_t("关闭"))}">✕</button>
          </div>
          <div id="mgy-ai-logs-body" style="padding:12px 16px calc(18px + env(safe-area-inset-bottom, 0px));display:flex;flex-direction:column;gap:10px;max-height:78dvh;overflow-y:auto;"></div>
        </div>`;
      document.body.appendChild(overlay);
      overlay.addEventListener("click", (e) => { if (e.target === overlay) overlay.classList.add("hidden"); });
      overlay.querySelector("#btn-ai-logs-close")?.addEventListener("click", () => overlay.classList.add("hidden"));
    }

    let statusFilter = "";
    let moduleFilter = "";
    const bodyEl = overlay.querySelector("#mgy-ai-logs-body");

    const load = async () => {
      bodyEl.innerHTML = `<div class="sheet-state"><div class="ios-spinner"></div><p>${_esc(_t("加载翻译日志…"))}</p></div>`;
      try {
        const qs = new URLSearchParams({ limit: "100" });
        if (statusFilter) qs.set("status", statusFilter);
        if (moduleFilter) qs.set("module", moduleFilter);
        const res = await fetch(`/gateway/ai-assist/logs?${qs.toString()}`, { credentials: "same-origin" });
        const d = await res.json().catch(() => ({}));
        const entries = Array.isArray(d.entries) ? d.entries : [];
        const byMod = d.byModule && typeof d.byModule === "object" ? Object.entries(d.byModule) : [];
        bodyEl.innerHTML = `
          <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;">
            <div style="display:flex;gap:6px;flex-wrap:wrap;">
              ${[["", _t("全部")], ["error", _t("仅错误")], ["cache_hit", _t("缓存命中")]].map(([k, lbl]) => `
                <button type="button" class="conv-filter-pill${statusFilter === k ? " active" : ""}" data-log-st="${_esc(k)}">${_esc(lbl)}</button>
              `).join("")}
            </div>
            <div style="display:flex;gap:6px;">
              <button type="button" class="p3-mini-btn" id="btn-ai-logs-refresh">${_esc(_t("刷新"))}</button>
              <button type="button" class="p3-mini-btn danger" id="btn-ai-logs-clear">${_esc(_t("清空"))}</button>
            </div>
          </div>
          ${byMod.length ? `
            <div style="display:flex;gap:6px;flex-wrap:wrap;">
              <button type="button" class="conv-filter-pill${!moduleFilter ? " active" : ""}" data-log-mod="">${_esc(_t("全部模块"))} (${d.total || entries.length})</button>
              ${byMod.slice(0, 8).map(([m, c]) => `
                <button type="button" class="conv-filter-pill${moduleFilter === m ? " active" : ""}" data-log-mod="${_esc(m)}">${_esc(m)} (${c})</button>
              `).join("")}
            </div>` : ""}
          <div style="display:flex;flex-direction:column;gap:8px;">
            ${entries.length ? entries.map((e) => {
              const col = e.status === "error" ? "var(--ios-red,#ff453a)" : (e.status === "cache_hit" ? "var(--ios-blue,#0a84ff)" : "var(--ios-green,#30d158)");
              const samples = Array.isArray(e.samples) ? e.samples.slice(0, 2) : [];
              return `
                <div style="padding:10px 12px;border-radius:12px;background:var(--ios-secondary-bg,#1c1c1e);border:0.5px solid var(--ios-separator-subtle,rgba(128,128,128,0.24));display:flex;flex-direction:column;gap:4px;">
                  <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:12.5px;">
                    <b style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${_esc(e.module || e.category || "translate")} · ${_esc(e.client || "")}</b>
                    <span class="monospaced" style="font-size:11px;color:${col};flex-shrink:0;">${_esc(e.status)} · ${Number(e.durationMs || 0)}ms</span>
                  </div>
                  <div class="monospaced" style="font-size:11px;color:var(--ios-secondary-label,#8e8e93);">
                    ${_esc(e.provider || e.engineMode || "")} / ${_esc(e.model || "")} · ${Number(e.translated || 0)}/${Number(e.requested || 0)} (cache ${Number(e.cacheHits || 0)})
                  </div>
                  ${e.error ? `<div style="font-size:11.5px;color:var(--ios-red,#ff453a);">${_esc(e.error)}</div>` : ""}
                  ${samples.map((s) => `<div style="font-size:11.5px;color:var(--ios-tertiary-label,#8e8e93);word-break:break-word;">${_esc(s.source)} → ${_esc(s.translated || "")}</div>`).join("")}
                </div>`;
            }).join("") : `<div class="p3-empty">${_esc(_t("暂无翻译日志记录"))}</div>`}
          </div>
        `;
        bodyEl.querySelectorAll("[data-log-st]").forEach((b) => {
          b.addEventListener("click", () => { statusFilter = b.getAttribute("data-log-st") || ""; load(); });
        });
        bodyEl.querySelectorAll("[data-log-mod]").forEach((b) => {
          b.addEventListener("click", () => { moduleFilter = b.getAttribute("data-log-mod") || ""; load(); });
        });
        bodyEl.querySelector("#btn-ai-logs-refresh")?.addEventListener("click", load);
        bodyEl.querySelector("#btn-ai-logs-clear")?.addEventListener("click", async () => {
          await fetch("/gateway/ai-assist/logs", { method: "DELETE", credentials: "same-origin" });
          window.showToast?.(_t("已清空翻译日志"));
          load();
        });
      } catch (err) {
        bodyEl.innerHTML = `<div class="p3-empty" style="color:var(--ios-red,#ff453a);">${_esc(err?.message || _t("加载失败"))}</div>`;
      }
    };

    overlay.classList.remove("hidden");
    load();
  }

  function init() {
    document.getElementById("btn-open-ai-next-prompt-engine")?.addEventListener("click", openNextPromptEngineModal);
    document.getElementById("btn-open-ai-translation-logs")?.addEventListener("click", openTranslationLogsModal);
    refreshSummary();
  }

  window.MgyAIAssistExtras = { init, refreshSummary, openNextPromptEngineModal, openTranslationLogsModal };
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();
