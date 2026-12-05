// Shared Undo / Revert Confirmation & Diff Preview Sheet for Built-in Web PWA
// Calls POST /gateway/cascade/revert/preview and POST /gateway/cascade/revert/execute.
(() => {
  if (window.MgyRevertSheet) return;

  const _t = (s) => (typeof window.t === "function" ? window.t(s) : s);
  const _esc = (s) =>
    String(s ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");

  function renderUnifiedDiffLines(diffText) {
    return String(diffText || "")
      .split("\n")
      .map((line) => {
        let cls = "";
        if (line.startsWith("+") && !line.startsWith("+++")) cls = "diff-add";
        else if (line.startsWith("-") && !line.startsWith("---")) cls = "diff-del";
        else if (line.startsWith("@@")) cls = "diff-hunk";
        return `<div class="mgy-revert-diff-line ${cls}">${_esc(line)}</div>`;
      })
      .join("");
  }

  async function open(cascadeId, stepIndex, promptPreview = "") {
    if (!cascadeId) return;
    const stepNum = Number(stepIndex);
    if (!Number.isFinite(stepNum) || stepNum < 0) {
      window.showToast?.(_t("无法定位该轮次的撤回步骤索引"));
      return;
    }

    let overlay = document.getElementById("sheet-revert-confirm");
    if (!overlay) {
      overlay = document.createElement("div");
      overlay.id = "sheet-revert-confirm";
      overlay.className = "ios-sheet-overlay hidden";
      overlay.setAttribute("role", "dialog");
      overlay.setAttribute("aria-modal", "true");
      overlay.innerHTML = `
        <div class="ios-sheet-card">
          <div class="sheet-grabber"></div>
          <div class="sheet-header">
            <h3 class="sheet-title">${_esc(_t("撤回并回滚到此轮"))}</h3>
            <button type="button" class="sheet-header-btn" id="btn-revert-close" aria-label="${_esc(_t("关闭"))}">✕</button>
          </div>
          <div id="mgy-revert-body" style="padding:14px 16px calc(18px + env(safe-area-inset-bottom, 0px));display:flex;flex-direction:column;gap:12px;max-height:76dvh;overflow-y:auto;"></div>
        </div>`;
      document.body.appendChild(overlay);
      overlay.addEventListener("click", (e) => { if (e.target === overlay) overlay.classList.add("hidden"); });
      overlay.querySelector("#btn-revert-close")?.addEventListener("click", () => overlay.classList.add("hidden"));
    }

    const bodyEl = overlay.querySelector("#mgy-revert-body");
    overlay.classList.remove("hidden");
    bodyEl.innerHTML = `<div class="sheet-state"><div class="ios-spinner"></div><p>${_esc(_t("正在计算受影响文件差异…"))}</p></div>`;

    let preview = null;
    try {
      const res = await fetch("/gateway/cascade/revert/preview", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ cascadeId, stepIndex: stepNum }),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
      preview = data;
    } catch (err) {
      bodyEl.innerHTML = `
        <div class="sheet-state">
          <p style="color:var(--ios-red,#ff453a);">${_esc(_t("获取回滚预览失败: ") + (err?.message || ""))}</p>
        </div>`;
      return;
    }

    const files = Array.isArray(preview?.files)
      ? preview.files
      : (Array.isArray(preview?.fileDiffs) ? preview.fileDiffs : []);
    const targetStepIndex = Number.isFinite(Number(preview?.targetStepIndex))
      ? Number(preview.targetStepIndex)
      : stepNum;
    const restoredPrompt = String(preview?.promptText || preview?.userPrompt || promptPreview || "").trim();

    bodyEl.innerHTML = `
      ${restoredPrompt ? `
        <div style="padding:10px 12px;border-radius:12px;background:var(--ios-tertiary-bg,#2c2c2e);font-size:13px;line-height:1.45;">
          <div style="font-size:11px;color:var(--ios-secondary-label,#8e8e93);margin-bottom:4px;">${_esc(_t("撤回后将回填到输入框的原提问"))}</div>
          <div style="display:-webkit-box;-webkit-line-clamp:3;-webkit-box-orient:vertical;overflow:hidden;">${_esc(restoredPrompt)}</div>
        </div>` : ""}
      <div style="font-size:12.5px;color:var(--ios-secondary-label,#8e8e93);">
        ${files.length > 0
          ? _esc(`${_t("将回滚以下")} ${files.length} ${_t("个文件的代码改动（点击可展开 Diff）")}`)
          : _esc(_t("此步骤之后没有检测到代码文件改动，仅回滚对话历史。"))}
      </div>
      ${files.length > 0 ? `
        <div style="display:flex;flex-direction:column;gap:6px;">
          ${files.map((f, i) => {
            const fp = f.path || f.relativePath || f.uri || `file-${i + 1}`;
            const add = Number(f.linesAdded || f.additions || 0);
            const del = Number(f.linesRemoved || f.deletions || 0);
            const diffStr = f.diff || f.unifiedDiff || "";
            return `
              <details style="border:0.5px solid var(--ios-separator-subtle,rgba(128,128,128,0.25));border-radius:10px;background:var(--ios-secondary-bg,#1c1c1e);overflow:hidden;">
                <summary style="padding:9px 11px;cursor:pointer;display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:12.5px;font-family:ui-monospace,monospace;">
                  <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${_esc(fp)}</span>
                  <span style="flex-shrink:0;font-size:11.5px;">
                    ${add ? `<span style="color:var(--ios-green,#30d158);margin-right:4px;">+${add}</span>` : ""}
                    ${del ? `<span style="color:var(--ios-red,#ff453a);">-${del}</span>` : ""}
                  </span>
                </summary>
                ${diffStr ? `<pre style="margin:0;padding:10px;overflow-x:auto;font-size:11.5px;line-height:1.45;background:var(--ios-bg,#000);border-top:0.5px solid var(--ios-separator-subtle,rgba(128,128,128,0.2));">${renderUnifiedDiffLines(diffStr)}</pre>` : ""}
              </details>`;
          }).join("")}
        </div>` : ""}
      ${files.length > 0 ? `
        <label style="display:flex;align-items:center;justify-content:space-between;gap:10px;padding:10px 12px;border-radius:12px;background:var(--ios-secondary-bg,#1c1c1e);border:0.5px solid var(--ios-separator-subtle,rgba(128,128,128,0.24));cursor:pointer;">
          <span style="font-size:13.5px;">${_esc(_t("仅回滚对话记录，保留本地代码改动"))}</span>
          <input type="checkbox" id="mgy-revert-conv-only" class="ios-switch-input" />
        </label>` : ""}
      <div style="display:flex;gap:10px;margin-top:4px;">
        <button type="button" id="btn-revert-cancel" class="v233-btn" style="flex:1;padding:11px;">${_esc(_t("取消"))}</button>
        <button type="button" id="btn-revert-confirm" class="v233-btn" style="flex:1.4;padding:11px;background:var(--ios-red,#ff453a);color:#fff;border-color:transparent;font-weight:600;">${_esc(_t("确认撤回"))}</button>
      </div>
    `;

    bodyEl.querySelector("#btn-revert-cancel")?.addEventListener("click", () => overlay.classList.add("hidden"));
    const confirmBtn = bodyEl.querySelector("#btn-revert-confirm");
    confirmBtn?.addEventListener("click", async () => {
      confirmBtn.disabled = true;
      confirmBtn.textContent = _t("正在撤回…");
      const convOnly = Boolean(bodyEl.querySelector("#mgy-revert-conv-only")?.checked);
      try {
        const res = await fetch("/gateway/cascade/revert/execute", {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            cascadeId,
            stepIndex: stepNum,
            targetStepIndex,
            conversationOnly: convOnly,
          }),
        });
        const d = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(d.error || `HTTP ${res.status}`);
        overlay.classList.add("hidden");
        window.showToast?.(_t("已撤回到该轮对话"));
        if (restoredPrompt) {
          const inp = document.getElementById("chat-input");
          const scopeKey = window.MgyDraftsSync?.scopeForConversation?.(cascadeId);
          if (scopeKey) {
            window.MgyDraftsSync?.markRestoredFromUndo?.(scopeKey);
          }
          if (inp && !inp.value.trim()) {
            inp.value = restoredPrompt;
            inp.dispatchEvent(new Event("input", { bubbles: true }));
          }
          if (scopeKey) {
            window.MgyDraftsSync?.forcePushRestoredDraft?.(scopeKey);
          }
        }
        if (typeof window.connectStreamWs === "function") {
          window.connectStreamWs(cascadeId, { forceFresh: true });
        }
      } catch (err) {
        confirmBtn.disabled = false;
        confirmBtn.textContent = _t("确认撤回");
        window.showToast?.(_t("撤回失败: ") + (err?.message || ""), 3200);
      }
    });
  }

  window.MgyRevertSheet = { open };
})();
