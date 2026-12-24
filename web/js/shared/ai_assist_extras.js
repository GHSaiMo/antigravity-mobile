// Shared AI Assist Prefs Fetch Cache & Translation Diagnostic Logs UI for Web PWA
// Calls GET/DELETE /gateway/ai-assist/logs.
(() => {
  if (window.MgyAIAssistExtras) return;

  const _t = (s) => (typeof window.t === "function" ? window.t(s) : s);
  const _esc = (s) =>
    String(s ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");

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
    const gen = window.__MGY_AI_PREFS_GEN__ || 0;
    const p = fetch("/gateway/ai-assist/prefs", {
      credentials: "same-origin",
      headers: { "X-MGY-AI-Assist-Capabilities": "translation-providers-v1,translation-providers-v2,translation-providers-v3" },
    })
      .then(async (res) => {
        if (!res || !res.ok) return null;
        const data = await res.json().catch(() => null);
        if (data && gen === (window.__MGY_AI_PREFS_GEN__ || 0)) {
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
      const closeOverlay = () => {
        overlay._loadSeq = (overlay._loadSeq || 0) + 1;
        if (overlay._loadAbort) {
          try { overlay._loadAbort.abort(); } catch (_) {}
          overlay._loadAbort = null;
        }
        overlay.classList.add("hidden");
      };
      overlay.addEventListener("click", (e) => { if (e.target === overlay) closeOverlay(); });
      overlay.querySelector("#btn-ai-logs-close")?.addEventListener("click", closeOverlay);
    }

    let statusFilter = "";
    let moduleFilter = "";
    const bodyEl = overlay.querySelector("#mgy-ai-logs-body");

    const load = async () => {
      const mySeq = (overlay._loadSeq = (overlay._loadSeq || 0) + 1);
      if (overlay._loadAbort) {
        try { overlay._loadAbort.abort(); } catch (_) {}
      }
      const ctrl = typeof AbortController === "function" ? new AbortController() : null;
      overlay._loadAbort = ctrl;
      bodyEl.innerHTML = `<div class="sheet-state"><div class="ios-spinner"></div><p>${_esc(_t("加载翻译日志…"))}</p></div>`;
      try {
        const qs = new URLSearchParams({ limit: "100" });
        if (statusFilter) qs.set("status", statusFilter);
        if (moduleFilter) qs.set("module", moduleFilter);
        const res = await fetch(`/gateway/ai-assist/logs?${qs.toString()}`, { credentials: "same-origin", signal: ctrl?.signal });
        const d = await res.json().catch(() => ({}));
        if (overlay._loadSeq !== mySeq || overlay.classList?.contains?.("hidden")) return;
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
              const provider = String(e.provider || e.engineMode || "").trim();
              const model = String(e.model || "").trim();
              const engine = provider.toLowerCase() === model.toLowerCase() ? provider : [provider, model].filter(Boolean).join(" / ");
              return `
                <div style="padding:10px 12px;border-radius:12px;background:var(--ios-secondary-bg,#1c1c1e);border:0.5px solid var(--ios-separator-subtle,rgba(128,128,128,0.24));display:flex;flex-direction:column;gap:4px;">
                  <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:12.5px;">
                    <b style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${_esc(e.module || e.category || "translate")} · ${_esc(e.client || "")}</b>
                    <span class="monospaced" style="font-size:11px;color:${col};flex-shrink:0;">${_esc(e.status)} · ${Number(e.durationMs || 0)}ms</span>
                  </div>
                  <div class="monospaced" style="font-size:11px;color:var(--ios-secondary-label,#8e8e93);">
                    ${engine ? _esc(engine) + " · " : ""}${Number(e.translated || 0)}/${Number(e.requested || 0)} (cache ${Number(e.cacheHits || 0)})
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
          if (overlay._loadSeq !== mySeq || overlay.classList?.contains?.("hidden")) return;
          window.showToast?.(_t("已清空翻译日志"));
          load();
        });
      } catch (err) {
        if (err?.name === "AbortError" || overlay._loadSeq !== mySeq || overlay.classList?.contains?.("hidden")) return;
        bodyEl.innerHTML = `<div class="p3-empty" style="color:var(--ios-red,#ff453a);">${_esc(err?.message || _t("加载失败"))}</div>`;
      } finally {
        if (overlay._loadAbort === ctrl) overlay._loadAbort = null;
      }
    };

    overlay.classList.remove("hidden");
    load();
  }

  function init() {
    document.getElementById("btn-open-ai-translation-logs")?.addEventListener("click", openTranslationLogsModal);
  }

  window.MgyAIAssistExtras = { init, openTranslationLogsModal };
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();
