// Shared Undo / Revert & In-Sheet Edit-Resend Confirmation Sheet for Built-in Web PWA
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

  function renderStructuredDiffLines(diffLines) {
    return diffLines
      .map((line) => {
        const typ = String(line?.type || "").toUpperCase();
        const text = String(line?.text ?? "");
        let cls = "";
        let prefix = " ";
        if (typ === "INSERT" || typ === "ADD" || typ === "1") {
          cls = "diff-add";
          prefix = "+";
        } else if (typ === "DELETE" || typ === "DEL" || typ === "2") {
          cls = "diff-del";
          prefix = "-";
        }
        return `<div class="mgy-revert-diff-line ${cls}">${_esc(prefix + text)}</div>`;
      })
      .join("");
  }

  function restorePromptToComposer(cascadeId, promptText, { overwrite = false, focus = true } = {}) {
    if (!promptText) return;
    const inp = document.getElementById("chat-input");
    const scopeKey = window.MgyDraftsSync?.scopeForConversation?.(cascadeId);
    if (scopeKey) {
      window.MgyDraftsSync?.markRestoredFromUndo?.(scopeKey);
    }
    if (inp && (overwrite || !inp.value.trim())) {
      inp.value = promptText;
      inp.dispatchEvent(new Event("input", { bubbles: true }));
      if (focus) {
        try {
          inp.focus();
          const len = inp.value.length;
          inp.setSelectionRange?.(len, len);
        } catch (_) {}
      }
    }
    if (scopeKey) {
      window.MgyDraftsSync?.forcePushRestoredDraft?.(scopeKey);
    }
  }

  function pruneRevertedDomRows(stepNum) {
    const stream = document.getElementById("messages-stream");
    if (!stream || !Number.isFinite(stepNum)) return;
    stream.querySelectorAll(".message-row[data-step-index]").forEach((row) => {
      const idx = Number(row.getAttribute("data-step-index"));
      if (Number.isFinite(idx) && idx >= stepNum) {
        row.remove();
      }
    });
  }

  let openSeq = 0;

  async function open(cascadeId, stepIndex, promptPreview = "", opts = {}) {
    if (!cascadeId) return;
    const stepNum = Number(stepIndex);
    if (!Number.isFinite(stepNum) || stepNum < 0) {
      window.showToast?.(_t("无法定位该轮次的撤回步骤索引"));
      return;
    }
    const reqSeq = ++openSeq;
    const isUserMsg = (opts?.kind || "user") === "user";
    const hasMediaOrFiles = Boolean(opts?.hasMediaOrFiles);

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
      overlay.addEventListener("click", (e) => { if (e.target === overlay) { openSeq++; overlay.classList.add("hidden"); } });
      overlay.querySelector("#btn-revert-close")?.addEventListener("click", () => { openSeq++; overlay.classList.add("hidden"); });
    }

    const titleEl = overlay.querySelector(".sheet-title");
    if (titleEl) {
      titleEl.textContent = isUserMsg ? _t("撤回或编辑重发") : _t("撤回并回滚到此轮");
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
      if (reqSeq !== openSeq || overlay.classList.contains("hidden")) return;
      if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
      preview = data;
    } catch (err) {
      if (reqSeq !== openSeq || overlay.classList.contains("hidden")) return;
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
      ${isUserMsg ? `
        <div style="padding:10px 12px;border-radius:12px;background:var(--ios-tertiary-bg,#2c2c2e);display:flex;flex-direction:column;gap:6px;">
          <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
            <span style="font-size:11.5px;font-weight:600;color:var(--ios-secondary-label,#8e8e93);">${_esc(_t("原提问内容（可直接编辑并重发）"))}</span>
            <span id="mgy-revert-edit-hint" style="font-size:11px;color:var(--ios-blue,#0a84ff);display:none;">${_esc(_t("已修改"))}</span>
          </div>
          <textarea id="mgy-revert-edit-input" rows="3" placeholder="${_esc(_t("修改后将撤回此轮并直接重发；不改则撤回至输入框"))}" style="width:100%;box-sizing:border-box;resize:vertical;min-height:66px;max-height:200px;padding:9px 10px;border-radius:10px;border:0.5px solid var(--ios-separator-subtle,rgba(128,128,128,0.32));background:var(--ios-secondary-bg,#1c1c1e);color:var(--ios-label,#fff);font:inherit;font-size:13.5px;line-height:1.45;outline:none;">${_esc(restoredPrompt)}</textarea>
          ${hasMediaOrFiles ? `<div id="mgy-revert-media-note" style="font-size:11.5px;color:var(--ios-orange,#ff9f0a);display:none;">${_esc(_t("原消息含图片或附件，撤回并重发仅发送文本"))}</div>` : ""}
        </div>` : (restoredPrompt ? `
        <div style="padding:10px 12px;border-radius:12px;background:var(--ios-tertiary-bg,#2c2c2e);font-size:13px;line-height:1.45;">
          <div style="font-size:11px;color:var(--ios-secondary-label,#8e8e93);margin-bottom:4px;">${_esc(_t("将回滚到此轮回复之前"))}</div>
          <div style="display:-webkit-box;-webkit-line-clamp:3;-webkit-box-orient:vertical;overflow:hidden;">${_esc(restoredPrompt)}</div>
        </div>` : "")}
      <div style="font-size:12.5px;color:var(--ios-secondary-label,#8e8e93);">
        ${files.length > 0
          ? _esc(`${_t("将回滚以下")} ${files.length} ${_t("个文件的代码改动（点击可展开 Diff）")}`)
          : _esc(_t("此步骤之后没有检测到代码文件改动，仅回滚对话历史。"))}
      </div>
      ${files.length > 0 ? `
        <div style="display:flex;flex-direction:column;gap:6px;">
          ${files.map((f, i) => {
            const fp = f.fileName || f.path || f.relativePath || f.fileUri || f.uri || `file-${i + 1}`;
            const add = Number(f.additions || f.linesAdded || 0);
            const del = Number(f.deletions || f.linesRemoved || 0);
            const structuredLines = Array.isArray(f.diffLines) ? f.diffLines : [];
            const diffStr = f.diff || f.unifiedDiff || "";
            const renderedDiff = structuredLines.length > 0
              ? renderStructuredDiffLines(structuredLines)
              : (diffStr ? renderUnifiedDiffLines(diffStr) : "");
            return `
              <details style="border:0.5px solid var(--ios-separator-subtle,rgba(128,128,128,0.25));border-radius:10px;background:var(--ios-secondary-bg,#1c1c1e);overflow:hidden;">
                <summary style="padding:9px 11px;cursor:pointer;display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:12.5px;font-family:ui-monospace,monospace;">
                  <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;" title="${_esc(f.fileUri || fp)}">${_esc(fp)}</span>
                  <span style="flex-shrink:0;font-size:11.5px;">
                    ${add ? `<span style="color:var(--ios-green,#30d158);margin-right:4px;">+${add}</span>` : ""}
                    ${del ? `<span style="color:var(--ios-red,#ff453a);">-${del}</span>` : ""}
                  </span>
                </summary>
                ${renderedDiff ? `<pre style="margin:0;padding:10px;overflow-x:auto;font-size:11.5px;line-height:1.45;background:var(--ios-bg,#000);border-top:0.5px solid var(--ios-separator-subtle,rgba(128,128,128,0.2));">${renderedDiff}</pre>` : ""}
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

    const editInput = bodyEl.querySelector("#mgy-revert-edit-input");
    const editHint = bodyEl.querySelector("#mgy-revert-edit-hint");
    const mediaNote = bodyEl.querySelector("#mgy-revert-media-note");
    const confirmBtn = bodyEl.querySelector("#btn-revert-confirm");

    const isEditedResend = () => {
      if (!isUserMsg || !editInput) return false;
      const cur = editInput.value.trim();
      return cur.length > 0 && cur !== restoredPrompt;
    };

    const syncConfirmButton = () => {
      if (!confirmBtn) return;
      const resend = isEditedResend();
      confirmBtn.textContent = resend ? _t("撤回并重发") : _t("确认撤回");
      confirmBtn.style.background = resend ? "var(--ios-blue,#0a84ff)" : "var(--ios-red,#ff453a)";
      if (editHint) editHint.style.display = resend ? "inline" : "none";
      if (mediaNote) mediaNote.style.display = resend ? "block" : "none";
    };

    if (editInput) {
      editInput.addEventListener("input", syncConfirmButton);
      editInput.addEventListener("keydown", (ev) => {
        if ((ev.metaKey || ev.ctrlKey) && ev.key === "Enter" && confirmBtn && !confirmBtn.disabled) {
          ev.preventDefault();
          confirmBtn.click();
        }
      });
    }

    bodyEl.querySelector("#btn-revert-cancel")?.addEventListener("click", () => { openSeq++; overlay.classList.add("hidden"); });
    confirmBtn?.addEventListener("click", async () => {
      const resend = isEditedResend();
      const editedText = editInput ? editInput.value.trim() : "";
      confirmBtn.disabled = true;
      confirmBtn.textContent = resend ? _t("正在撤回并重发…") : _t("正在撤回…");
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

        if (typeof currentTrajectories !== "undefined" && currentTrajectories?.[cascadeId]) {
          currentTrajectories[cascadeId].status = "CASCADE_RUN_STATUS_IDLE";
          currentTrajectories[cascadeId].needsInput = false;
        }
        const stillSameChat = typeof activeCascadeId === "undefined" || activeCascadeId === cascadeId;
        if (!stillSameChat) {
          window.showToast?.(_t("已撤回到该轮对话"));
          return;
        }
        pruneRevertedDomRows(stepNum);

        if (resend && editedText && typeof window.sendMessage === "function") {
          const sent = await window.sendMessage({
            overrideText: editedText,
            overrideSlashes: [],
            preserveDraft: true,
            forceImmediate: true,
          });
          if (sent) {
            window.showToast?.(_t("已撤回并重发"));
            return;
          }
          if (typeof activeCascadeId === "undefined" || activeCascadeId === cascadeId) {
            // Revert succeeded but resend failed: preserve edited text safely in composer + roaming draft
            restorePromptToComposer(cascadeId, editedText, { overwrite: true, focus: true });
            window.showToast?.(_t("已撤回但重发失败，新内容已保留在输入框"), 3200);
            if (typeof window.connectStreamWs === "function") {
              window.connectStreamWs(cascadeId, { forceFresh: true });
            }
          }
          return;
        }

        window.showToast?.(_t("已撤回到该轮对话"));
        if (isUserMsg && restoredPrompt) {
          restorePromptToComposer(cascadeId, restoredPrompt, { overwrite: false, focus: true });
        }
        if (typeof window.connectStreamWs === "function") {
          window.connectStreamWs(cascadeId, { forceFresh: true });
        }
      } catch (err) {
        confirmBtn.disabled = false;
        syncConfirmButton();
        window.showToast?.(_t("撤回失败: ") + (err?.message || ""), 3200);
      }
    });
  }

  window.MgyRevertSheet = { open };
})();
