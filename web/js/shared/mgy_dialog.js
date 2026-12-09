// Shared Apple-HIG native-feeling modal / confirm / prompt / action-sheet / log-viewer component
// Used by Built-in Web PWA (web/) and reusable by Desktop Web injections.
(() => {
  if (window.MgyDialog) return;

  const _t = (s) => (typeof window.t === "function" ? window.t(s) : s);
  const _esc = (s) =>
    String(s ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");

  let styleInjected = false;
  function ensureStyles() {
    if (styleInjected || document.getElementById("mgy-shared-dialog-style")) {
      styleInjected = true;
      return;
    }
    const st = document.createElement("style");
    st.id = "mgy-shared-dialog-style";
    st.textContent = `
      .mgy-dlg-overlay {
        position: fixed; inset: 0; z-index: 10500;
        display: flex; align-items: center; justify-content: center;
        padding: 20px; background: rgba(0, 0, 0, 0.56);
        animation: mgyDlgFade .16s ease-out;
      }
      .mgy-dlg-overlay.sheet-mode { align-items: flex-end; padding: 0; }
      @keyframes mgyDlgFade { from { opacity: 0; } to { opacity: 1; } }
      @keyframes mgyDlgPop { from { opacity: 0; transform: scale(.96); } to { opacity: 1; transform: scale(1); } }
      @keyframes mgyDlgSlide { from { transform: translateY(24px); opacity: .7; } to { transform: translateY(0); opacity: 1; } }
      .mgy-dlg-card {
        width: min(360px, 100%);
        background: var(--ios-secondary-bg, var(--card, #1c1c1e));
        color: var(--ios-label, var(--foreground, #fff));
        border: 0.5px solid var(--ios-separator, var(--border, rgba(128,128,128,0.28)));
        border-radius: 16px; overflow: hidden;
        box-shadow: 0 20px 60px rgba(0,0,0,0.42);
        animation: mgyDlgPop .18s cubic-bezier(.2,.8,.2,1);
        font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", sans-serif;
      }
      .mgy-dlg-card.wide { width: min(640px, 96vw); max-height: 82dvh; display: flex; flex-direction: column; }
      .mgy-dlg-body { padding: 18px 18px 14px; }
      .mgy-dlg-title { font-size: 16px; font-weight: 600; margin: 0 0 6px; line-height: 1.35; }
      .mgy-dlg-msg { font-size: 13.5px; color: var(--ios-secondary-label, var(--muted-foreground, #8e8e93)); line-height: 1.5; white-space: pre-wrap; word-break: break-word; margin: 0; }
      .mgy-dlg-input {
        width: 100%; box-sizing: border-box; margin-top: 12px;
        padding: 10px 12px; border-radius: 10px; font-size: 14px;
        background: var(--ios-tertiary-bg, var(--secondary, #2c2c2e));
        color: var(--ios-label, var(--foreground, #fff));
        border: 1px solid var(--ios-separator, var(--border, rgba(128,128,128,0.3)));
        outline: none;
      }
      .mgy-dlg-input:focus { border-color: var(--ios-blue, var(--primary, #0a84ff)); }
      .mgy-dlg-actions {
        display: flex; border-top: 0.5px solid var(--ios-separator, var(--border, rgba(128,128,128,0.25)));
      }
      .mgy-dlg-btn {
        flex: 1; padding: 12px 10px; border: none; background: transparent;
        color: var(--ios-blue, var(--primary, #0a84ff));
        font-size: 15px; font-weight: 500; cursor: pointer; text-align: center;
      }
      .mgy-dlg-btn + .mgy-dlg-btn { border-left: 0.5px solid var(--ios-separator, var(--border, rgba(128,128,128,0.25))); }
      .mgy-dlg-btn:active { background: var(--ios-fill, rgba(120,120,128,0.18)); }
      .mgy-dlg-btn.primary { font-weight: 600; }
      .mgy-dlg-btn.danger { color: var(--ios-red, #ff453a); font-weight: 600; }
      .mgy-dlg-btn.muted { color: var(--ios-secondary-label, #8e8e93); }
      .mgy-dlg-sheet {
        width: min(460px, 100%); margin: 0 auto calc(12px + env(safe-area-inset-bottom, 0px));
        padding: 0 10px; animation: mgyDlgSlide .18s cubic-bezier(.2,.8,.2,1);
      }
      .mgy-dlg-sheet-group {
        background: var(--ios-secondary-bg, #1c1c1e);
        border: 0.5px solid var(--ios-separator, rgba(128,128,128,0.26));
        border-radius: 14px; overflow: hidden; margin-bottom: 8px;
      }
      .mgy-dlg-sheet-head {
        padding: 12px 16px; text-align: center;
        border-bottom: 0.5px solid var(--ios-separator, rgba(128,128,128,0.22));
      }
      .mgy-dlg-sheet-head-title { font-size: 13px; font-weight: 600; color: var(--ios-secondary-label, #8e8e93); }
      .mgy-dlg-sheet-head-sub { font-size: 12px; color: var(--ios-tertiary-label, #636366); margin-top: 2px; word-break: break-all; }
      .mgy-dlg-sheet-btn {
        display: flex; align-items: center; justify-content: center; gap: 8px;
        width: 100%; padding: 14px 16px; border: none; background: transparent;
        color: var(--ios-blue, #0a84ff); font-size: 16px; font-weight: 500; cursor: pointer;
      }
      .mgy-dlg-sheet-btn + .mgy-dlg-sheet-btn { border-top: 0.5px solid var(--ios-separator, rgba(128,128,128,0.22)); }
      .mgy-dlg-sheet-btn:active { background: var(--ios-fill, rgba(120,120,128,0.18)); }
      .mgy-dlg-sheet-btn.danger { color: var(--ios-red, #ff453a); }
      .mgy-dlg-sheet-btn.cancel { font-weight: 600; }
      .mgy-dlg-viewer-head {
        display: flex; align-items: center; justify-content: space-between; gap: 10px;
        padding: 13px 16px; border-bottom: 0.5px solid var(--ios-separator, rgba(128,128,128,0.25));
      }
      .mgy-dlg-viewer-title { font-size: 15px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
      .mgy-dlg-viewer-head-actions { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
      .mgy-dlg-viewer-pre {
        margin: 0; padding: 14px 16px; overflow: auto; flex: 1; min-height: 180px;
        font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
        font-size: 12px; line-height: 1.5; white-space: pre-wrap; word-break: break-word;
        background: var(--ios-bg, #000); color: var(--ios-label, #fff);
      }
    `;
    document.head.appendChild(st);
    styleInjected = true;
  }

  function alertBox(message, title = "") {
    ensureStyles();
    return new Promise((resolve) => {
      const ov = document.createElement("div");
      ov.className = "mgy-dlg-overlay";
      ov.setAttribute("data-mgy-ai-ui", "1");
      ov.innerHTML = `
        <div class="mgy-dlg-card" role="alertdialog" aria-modal="true">
          <div class="mgy-dlg-body">
            ${title ? `<h3 class="mgy-dlg-title">${_esc(title)}</h3>` : ""}
            <p class="mgy-dlg-msg">${_esc(message)}</p>
          </div>
          <div class="mgy-dlg-actions">
            <button type="button" class="mgy-dlg-btn primary" data-ok="1">${_esc(_t("确定"))}</button>
          </div>
        </div>`;
      const done = () => {
        window.removeEventListener("keydown", onKey);
        ov.remove();
        resolve();
      };
      const onKey = (e) => {
        if (e.key === "Escape" || e.key === "Enter") { e.preventDefault(); done(); }
      };
      ov.addEventListener("click", (e) => { if (e.target === ov) done(); });
      ov.querySelector("[data-ok]")?.addEventListener("click", done);
      window.addEventListener("keydown", onKey);
      document.body.appendChild(ov);
      ov.querySelector("[data-ok]")?.focus();
    });
  }

  function confirmBox(message, options = {}) {
    ensureStyles();
    const opts = typeof options === "string" ? { title: options } : (options || {});
    const title = opts.title || "";
    const confirmText = opts.confirmText || opts.confirmLabel || _t("确定");
    const cancelText = opts.cancelText || opts.cancelLabel || _t("取消");
    const destructive = Boolean(opts.destructive);
    return new Promise((resolve) => {
      const ov = document.createElement("div");
      ov.className = "mgy-dlg-overlay";
      ov.setAttribute("data-mgy-ai-ui", "1");
      ov.innerHTML = `
        <div class="mgy-dlg-card" role="alertdialog" aria-modal="true">
          <div class="mgy-dlg-body">
            ${title ? `<h3 class="mgy-dlg-title">${_esc(title)}</h3>` : ""}
            <p class="mgy-dlg-msg">${_esc(message)}</p>
          </div>
          <div class="mgy-dlg-actions">
            <button type="button" class="mgy-dlg-btn muted" data-cancel="1">${_esc(cancelText)}</button>
            <button type="button" class="mgy-dlg-btn ${destructive ? "danger" : "primary"}" data-ok="1">${_esc(confirmText)}</button>
          </div>
        </div>`;
      const done = (val) => {
        window.removeEventListener("keydown", onKey);
        ov.remove();
        resolve(val);
      };
      const onKey = (e) => {
        if (e.key === "Escape") { e.preventDefault(); done(false); }
        else if (e.key === "Enter" && !destructive) { e.preventDefault(); done(true); }
      };
      ov.addEventListener("click", (e) => { if (e.target === ov) done(false); });
      ov.querySelector("[data-cancel]")?.addEventListener("click", () => done(false));
      ov.querySelector("[data-ok]")?.addEventListener("click", () => done(true));
      window.addEventListener("keydown", onKey);
      document.body.appendChild(ov);
      ov.querySelector(destructive ? "[data-cancel]" : "[data-ok]")?.focus();
    });
  }

  function promptBox(message, defaultValue = "", options = {}) {
    ensureStyles();
    if (defaultValue && typeof defaultValue === "object" && (!options || Object.keys(options).length === 0)) {
      options = defaultValue;
      defaultValue = options.defaultValue ?? "";
    }
    const {
      title = "",
      placeholder = "",
      confirmText = _t("确定"),
      cancelText = _t("取消"),
      inputType = "text",
    } = typeof options === "string" ? { title: options } : (options || {});
    return new Promise((resolve) => {
      const ov = document.createElement("div");
      ov.className = "mgy-dlg-overlay";
      ov.setAttribute("data-mgy-ai-ui", "1");
      ov.innerHTML = `
        <div class="mgy-dlg-card" role="dialog" aria-modal="true">
          <div class="mgy-dlg-body">
            ${title ? `<h3 class="mgy-dlg-title">${_esc(title)}</h3>` : ""}
            ${message ? `<p class="mgy-dlg-msg">${_esc(message)}</p>` : ""}
            <input type="${_esc(inputType)}" class="mgy-dlg-input" value="${_esc(defaultValue)}" placeholder="${_esc(placeholder)}" autocomplete="off" />
          </div>
          <div class="mgy-dlg-actions">
            <button type="button" class="mgy-dlg-btn muted" data-cancel="1">${_esc(cancelText)}</button>
            <button type="button" class="mgy-dlg-btn primary" data-ok="1">${_esc(confirmText)}</button>
          </div>
        </div>`;
      const inp = ov.querySelector(".mgy-dlg-input");
      const done = (val) => {
        window.removeEventListener("keydown", onKey);
        ov.remove();
        resolve(val);
      };
      const onKey = (e) => {
        if (e.key === "Escape") { e.preventDefault(); done(null); }
        else if (e.key === "Enter" && !e.isComposing) { e.preventDefault(); done(inp ? inp.value : ""); }
      };
      ov.addEventListener("click", (e) => { if (e.target === ov) done(null); });
      ov.querySelector("[data-cancel]")?.addEventListener("click", () => done(null));
      ov.querySelector("[data-ok]")?.addEventListener("click", () => done(inp ? inp.value : ""));
      window.addEventListener("keydown", onKey);
      document.body.appendChild(ov);
      if (inp) {
        inp.focus();
        inp.select();
      }
    });
  }

  function actionSheet({ title = "", subtitle = "", actions = [], cancelText = _t("取消"), hostParent = null } = {}) {
    ensureStyles();
    return new Promise((resolve) => {
      const ov = document.createElement("div");
      ov.className = "mgy-dlg-overlay sheet-mode";
      ov.setAttribute("data-mgy-ai-ui", "1");
      ov.innerHTML = `
        <div class="mgy-dlg-sheet" role="dialog" aria-modal="true">
          <div class="mgy-dlg-sheet-group">
            ${title || subtitle ? `<div class="mgy-dlg-sheet-head">${title ? `<div class="mgy-dlg-sheet-head-title">${_esc(title)}</div>` : ""}${subtitle ? `<div class="mgy-dlg-sheet-head-sub">${_esc(subtitle)}</div>` : ""}</div>` : ""}
            ${actions.map((a, idx) => `<button type="button" class="mgy-dlg-sheet-btn${a.destructive ? " danger" : ""}" data-idx="${idx}">${_esc(a.label)}</button>`).join("")}
          </div>
          <div class="mgy-dlg-sheet-group">
            <button type="button" class="mgy-dlg-sheet-btn cancel" data-cancel="1">${_esc(cancelText)}</button>
          </div>
        </div>`;
      const done = (val) => {
        window.removeEventListener("keydown", onKey);
        ov.remove();
        resolve(val);
      };
      const onKey = (e) => { if (e.key === "Escape") { e.preventDefault(); done(null); } };
      ov.addEventListener("click", (e) => { if (e.target === ov) done(null); });
      ov.querySelector("[data-cancel]")?.addEventListener("click", () => done(null));
      ov.querySelectorAll("[data-idx]").forEach((btn) => {
        btn.addEventListener("click", (e) => {
          const item = actions[Number(btn.getAttribute("data-idx"))];
          // 在同步点击手势栈内执行 onSelect，保留 iOS Safari / WebKit 的 window.open 与剪贴板用户激活上下文
          if (item && typeof item.onSelect === "function") {
            try { item.onSelect(e); } catch (_) {}
          }
          done(item ? item.id : null);
        });
      });
      window.addEventListener("keydown", onKey);
      const mountTarget = hostParent && typeof hostParent.appendChild === "function" ? hostParent : document.body;
      mountTarget.appendChild(ov);
    });
  }

  function viewerModal({ title = "", initialText = "", content = "", onRefresh = null } = {}) {
    ensureStyles();
    const bodyText = initialText || content || "";
    const ov = document.createElement("div");
    ov.className = "mgy-dlg-overlay";
    ov.setAttribute("data-mgy-ai-ui", "1");
    ov.innerHTML = `
      <div class="mgy-dlg-card wide" role="dialog" aria-modal="true">
        <div class="mgy-dlg-viewer-head">
          <div class="mgy-dlg-viewer-title">${_esc(title)}</div>
          <div class="mgy-dlg-viewer-head-actions">
            ${typeof onRefresh === "function" ? `<button type="button" class="p3-mini-btn" data-refresh="1">${_esc(_t("刷新"))}</button>` : ""}
            <button type="button" class="p3-mini-btn" data-copy="1">${_esc(_t("复制"))}</button>
            <button type="button" class="p3-mini-btn" data-close="1">${_esc(_t("关闭"))}</button>
          </div>
        </div>
        <pre class="mgy-dlg-viewer-pre">${_esc(bodyText)}</pre>
      </div>`;
    const pre = ov.querySelector(".mgy-dlg-viewer-pre");
    const close = () => {
      window.removeEventListener("keydown", onKey);
      ov.remove();
    };
    const onKey = (e) => { if (e.key === "Escape") close(); };
    ov.addEventListener("click", (e) => { if (e.target === ov) close(); });
    ov.querySelector("[data-close]")?.addEventListener("click", close);
    ov.querySelector("[data-copy]")?.addEventListener("click", () => {
      const txt = pre?.textContent || "";
      if (typeof window.copyTextToClipboard === "function") window.copyTextToClipboard(txt);
      else navigator.clipboard?.writeText?.(txt).catch(() => {});
      window.showToast?.(_t("已复制"));
    });
    const refreshBtn = ov.querySelector("[data-refresh]");
    if (refreshBtn && typeof onRefresh === "function") {
      refreshBtn.addEventListener("click", async () => {
        refreshBtn.disabled = true;
        try {
          const next = await onRefresh();
          if (typeof next === "string" && pre) {
            pre.textContent = next;
            pre.scrollTop = pre.scrollHeight;
          }
        } finally {
          refreshBtn.disabled = false;
        }
      });
    }
    window.addEventListener("keydown", onKey);
    document.body.appendChild(ov);
    return {
      setText(txt) {
        if (pre) {
          pre.textContent = String(txt ?? "");
          pre.scrollTop = pre.scrollHeight;
        }
      },
      close,
    };
  }

  window.MgyDialog = {
    alert: alertBox,
    confirm: confirmBox,
    prompt: promptBox,
    actionSheet,
    viewerModal,
  };
})();
