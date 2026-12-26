  // ---- Styles (Apple HIG / Native Antigravity Dark + Light Tokens) ----

  function ensureStyles() {
    if (document.getElementById("mgy-drafts-sync-css")) return;
    const st = document.createElement("style");
    st.id = "mgy-drafts-sync-css";
    st.textContent = `
      :root {
        --mgy-dr-accent: #0066d6;
        --mgy-dr-accent-text: #005bb5;
        --mgy-dr-accent-btn: #0066d6;
        --mgy-dr-accent-soft: rgba(0, 102, 214, 0.10);
        --mgy-dr-warn: #b45309;
        --mgy-dr-warn-bg: rgba(245, 158, 11, 0.10);
        --mgy-dr-warn-border: rgba(217, 119, 6, 0.34);
        --mgy-dr-danger: #c81e1e;
        --mgy-dr-danger-soft: rgba(220, 38, 38, 0.11);
        --mgy-dr-surface: #ffffff;
        --mgy-dr-surface-sub: #f4f4f6;
        --mgy-dr-border: rgba(15, 23, 42, 0.12);
        --mgy-dr-fg: #18181b;
        --mgy-dr-muted: #52525b;
        --mgy-dr-ws-bg: rgba(15, 23, 42, 0.055);
        --mgy-dr-ws-border: rgba(15, 23, 42, 0.11);
        --mgy-dr-ws-fg: #1e293b;
        --mgy-dr-ws-ico: #005bb5;
        --mgy-dr-shadow: 0 18px 44px -10px rgba(15, 23, 42, 0.22), 0 2px 8px -2px rgba(15, 23, 42, 0.10);
      }
      :root:has(> body.dark),
      :root:has(> body.dark-theme),
      :root:has(> body.theme-dark),
      body.dark,
      body.dark-theme,
      body.theme-dark,
      html.dark,
      html.dark-theme,
      html.theme-dark,
      html[style*="color-scheme: dark"],
      html[style*="color-scheme:dark"],
      [data-theme="dark"] {
        --mgy-dr-accent: #1d4ed8;
        --mgy-dr-accent-text: #60a5fa;
        --mgy-dr-accent-btn: #1d4ed8;
        --mgy-dr-accent-soft: rgba(59, 130, 246, 0.18);
        --mgy-dr-warn: #fbbf24;
        --mgy-dr-warn-bg: rgba(251, 191, 36, 0.12);
        --mgy-dr-warn-border: rgba(251, 191, 36, 0.35);
        --mgy-dr-danger: #f87171;
        --mgy-dr-danger-soft: rgba(248, 113, 113, 0.16);
        --mgy-dr-surface: #151619;
        --mgy-dr-surface-sub: #222327;
        --mgy-dr-border: rgba(255, 255, 255, 0.12);
        --mgy-dr-fg: #f4f4f5;
        --mgy-dr-muted: #a8a8b2;
        --mgy-dr-ws-bg: rgba(148, 163, 184, 0.11);
        --mgy-dr-ws-border: rgba(148, 163, 184, 0.18);
        --mgy-dr-ws-fg: #e4e4e7;
        --mgy-dr-ws-ico: #60a5fa;
        --mgy-dr-shadow: 0 18px 44px -10px rgba(0, 0, 0, 0.58), 0 2px 8px -2px rgba(0, 0, 0, 0.36);
      }

      @keyframes mgyDraftSlideIn {
        from { opacity: 0; transform: translateY(4px); }
        to { opacity: 1; transform: translateY(0); }
      }
      @keyframes mgyDraftPopIn {
        from { opacity: 0; transform: translateY(5px) scale(0.985); }
        to { opacity: 1; transform: translateY(0) scale(1); }
      }

      /* Toolbar / Floating Cross-Device Drafts Trigger */
      #mgy-drafts-inbox-btn {
        display: none;
        align-items: center;
        justify-content: center;
        gap: 5px;
        height: 28px;
        padding: 0 8px;
        border-radius: 8px;
        border: 1px solid transparent;
        background: transparent;
        color: var(--mgy-dr-muted);
        font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", sans-serif;
        font-size: 12px;
        font-weight: 500;
        line-height: 1;
        cursor: pointer;
        white-space: nowrap;
        user-select: none;
        -webkit-app-region: no-drag;
        transition: background-color 120ms ease, color 120ms ease, border-color 120ms ease;
      }
      #mgy-drafts-inbox-btn:hover,
      #mgy-drafts-inbox-btn.active {
        background: var(--mgy-dr-surface-sub);
        color: var(--mgy-dr-fg);
      }
      #mgy-drafts-inbox-btn.floating {
        position: fixed;
        top: 10px;
        inset-inline-end: 16px;
        z-index: 8050;
        background: var(--mgy-dr-surface);
        border-color: var(--mgy-dr-border);
        box-shadow: 0 4px 14px rgba(0, 0, 0, 0.14);
        backdrop-filter: blur(10px);
        -webkit-backdrop-filter: blur(10px);
      }
      .mgy-dr-badge {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        min-width: 16px;
        height: 16px;
        padding: 0 4.5px;
        border-radius: 999px;
        background: var(--mgy-dr-accent-btn);
        color: #ffffff;
        font-size: 10.5px;
        font-weight: 600;
        font-variant-numeric: tabular-nums;
      }

      /* Cross-Device Drafts Inbox Popover */
      #mgy-drafts-popover {
        position: fixed;
        z-index: 8120;
        width: 368px;
        max-width: calc(100vw - 24px);
        max-height: min(520px, calc(100vh - 76px));
        background: var(--mgy-dr-surface);
        color: var(--mgy-dr-fg);
        border: 1px solid var(--mgy-dr-border);
        border-radius: 13px;
        box-shadow: var(--mgy-dr-shadow);
        display: none;
        flex-direction: column;
        overflow: hidden;
        font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", sans-serif;
        animation: mgyDraftPopIn 140ms cubic-bezier(0.2, 0.8, 0.2, 1);
      }
      .mgy-dr-pop-hdr {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        padding: 10px 12px;
        border-bottom: 1px solid var(--mgy-dr-border);
        flex-shrink: 0;
      }
      .mgy-dr-pop-title {
        display: inline-flex;
        align-items: center;
        gap: 6px;
        font-size: 12.5px;
        font-weight: 600;
        color: var(--mgy-dr-fg);
      }
      .mgy-dr-pop-list {
        flex: 1 1 auto;
        min-height: 0;
        overflow-y: auto;
        overscroll-behavior: contain;
        padding: 8px;
        display: flex;
        flex-direction: column;
        gap: 7px;
      }
      .mgy-dr-card {
        border: 1px solid var(--mgy-dr-border);
        border-radius: 10px;
        background: color-mix(in srgb, var(--mgy-dr-surface-sub) 46%, var(--mgy-dr-surface));
        padding: 9px 10px;
        display: flex;
        flex-direction: column;
        gap: 6px;
        transition: border-color 120ms ease, background-color 120ms ease;
      }
      .mgy-dr-card:hover {
        border-color: color-mix(in srgb, var(--mgy-dr-accent) 45%, var(--mgy-dr-border));
      }
      .mgy-dr-card-top {
        display: flex;
        align-items: center;
        gap: 6px;
        font-size: 11px;
        color: var(--mgy-dr-muted);
      }
      .mgy-dr-card-time {
        margin-inline-start: auto;
        flex-shrink: 0;
        font-variant-numeric: tabular-nums;
      }
      .mgy-dr-card-ctx {
        display: flex;
        align-items: center;
        gap: 6px;
        min-width: 0;
      }
      .mgy-dr-ws-pill {
        display: inline-flex;
        align-items: center;
        gap: 4.5px;
        max-width: 100%;
        min-width: 0;
        min-height: 21px;
        padding: 2px 7px;
        border-radius: 6px;
        border: 1px solid var(--mgy-dr-ws-border);
        background: var(--mgy-dr-ws-bg);
        color: var(--mgy-dr-ws-fg);
        font-size: 11px;
        font-weight: 500;
        line-height: 1.35;
        flex: 0 1 auto;
      }
      .mgy-dr-ws-pill:has(+ .mgy-dr-conv-title) {
        max-width: 62%;
      }
      .mgy-dr-ws-pill.is-individual {
        background: transparent;
        border-style: dashed;
        border-color: var(--mgy-dr-border);
        color: var(--mgy-dr-muted);
      }
      .mgy-dr-ws-ico {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        flex-shrink: 0;
        color: var(--mgy-dr-ws-ico);
      }
      .mgy-dr-ws-pill.is-individual .mgy-dr-ws-ico {
        color: var(--mgy-dr-muted);
      }
      .mgy-dr-ws-name {
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        min-width: 0;
      }
      .mgy-dr-conv-title {
        font-size: 11px;
        color: var(--mgy-dr-muted);
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        min-width: 0;
        flex: 1 1 80px;
      }
      .mgy-dr-pill {
        display: inline-flex;
        align-items: center;
        padding: 1.5px 6px;
        border-radius: 5px;
        font-size: 10px;
        font-weight: 600;
        background: var(--mgy-dr-accent-soft);
        color: var(--mgy-dr-accent-text);
        flex-shrink: 0;
      }
      .mgy-dr-pill.neutral {
        background: var(--mgy-dr-surface-sub);
        color: var(--mgy-dr-muted);
      }
      .mgy-dr-card-text {
        font-size: 12.5px;
        line-height: 1.45;
        color: var(--mgy-dr-fg);
        display: -webkit-box;
        -webkit-line-clamp: 2;
        -webkit-box-orient: vertical;
        overflow: hidden;
        word-break: break-word;
        white-space: pre-wrap;
      }
      .mgy-dr-card-atts {
        display: flex;
        align-items: center;
        gap: 5px;
        flex-wrap: wrap;
      }
      .mgy-dr-mini-thumb {
        width: 28px;
        height: 28px;
        border-radius: 6px;
        object-fit: cover;
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface-sub);
      }
      .mgy-dr-mini-file {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        height: 22px;
        max-width: 140px;
        padding: 0 6px;
        border-radius: 6px;
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface);
        color: var(--mgy-dr-muted);
        font-size: 10.5px;
      }
      .mgy-dr-card-actions {
        display: flex;
        align-items: center;
        flex-wrap: wrap;
        gap: 6px;
        margin-top: 2px;
      }
      .mgy-dr-btn {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 4px;
        height: 25px;
        padding: 0 9px;
        border-radius: 7px;
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface);
        color: var(--mgy-dr-fg);
        font-size: 11.5px;
        font-weight: 500;
        cursor: pointer;
        white-space: nowrap;
        transition: background-color 110ms ease, border-color 110ms ease, color 110ms ease;
      }
      .mgy-dr-btn:hover {
        background: var(--mgy-dr-surface-sub);
        border-color: color-mix(in srgb, var(--mgy-dr-fg) 24%, transparent);
      }
      .mgy-dr-btn.primary {
        border-color: transparent;
        background: var(--mgy-dr-accent-btn);
        color: #ffffff;
        font-weight: 600;
      }
      .mgy-dr-btn.primary:hover {
        filter: brightness(1.08);
        background: var(--mgy-dr-accent-btn);
        color: #ffffff;
      }
      .mgy-dr-btn.danger-ghost {
        border-color: transparent;
        background: transparent;
        color: var(--mgy-dr-muted);
        padding: 0 6px;
        margin-inline-start: auto;
      }
      .mgy-dr-btn.danger-ghost:hover {
        background: var(--mgy-dr-danger-soft);
        color: var(--mgy-dr-danger);
      }
      .mgy-dr-icon-btn {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 24px;
        height: 24px;
        border-radius: 6px;
        border: none;
        background: transparent;
        color: var(--mgy-dr-muted);
        cursor: pointer;
        transition: background-color 110ms ease, color 110ms ease;
      }
      .mgy-dr-icon-btn:hover {
        background: var(--mgy-dr-surface-sub);
        color: var(--mgy-dr-fg);
      }

      /* Roaming Draft Attachments Bar Above Composer */
      #mgy-draft-attachments-bar {
        width: 100%;
        display: none;
        flex-direction: column;
        gap: 6px;
        padding: 7px 10px;
        margin-bottom: 6px;
        border-radius: 10px;
        border: 1px solid var(--mgy-dr-border);
        background: color-mix(in srgb, var(--mgy-dr-surface) 92%, var(--mgy-dr-surface-sub));
        color: var(--mgy-dr-fg);
        font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", sans-serif;
        user-select: none;
        animation: mgyDraftSlideIn 140ms ease-out;
      }
      .mgy-dr-att-hdr {
        display: flex;
        align-items: center;
        gap: 6px;
        font-size: 11px;
        color: var(--mgy-dr-muted);
      }
      .mgy-dr-att-strip {
        display: flex;
        align-items: center;
        gap: 7px;
        flex-wrap: wrap;
      }
      .mgy-dr-att-img-chip {
        position: relative;
        width: 44px;
        height: 44px;
        border-radius: 8px;
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface-sub);
        overflow: visible;
        flex: 0 0 auto;
      }
      .mgy-dr-att-img-chip img {
        width: 100%;
        height: 100%;
        border-radius: 7px;
        object-fit: cover;
        cursor: zoom-in;
        display: block;
      }
      .mgy-dr-att-img-rm {
        position: absolute;
        top: -5px;
        inset-inline-end: -5px;
        width: 17px;
        height: 17px;
        border-radius: 999px;
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface);
        color: var(--mgy-dr-fg);
        display: inline-flex;
        align-items: center;
        justify-content: center;
        cursor: pointer;
        padding: 0;
        box-shadow: 0 1px 4px rgba(0, 0, 0, 0.2);
      }
      .mgy-dr-att-img-rm:hover {
        background: var(--mgy-dr-danger);
        border-color: var(--mgy-dr-danger);
        color: #ffffff;
      }
      .mgy-dr-att-file-chip {
        display: inline-flex;
        align-items: center;
        gap: 6px;
        height: 30px;
        max-width: 220px;
        padding-block: 0;
        padding-inline-start: 8px;
        padding-inline-end: 6px;
        border-radius: 8px;
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface-sub);
        color: var(--mgy-dr-fg);
        font-size: 11.5px;
      }
      .mgy-dr-att-file-name {
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        min-width: 0;
      }
      .mgy-dr-att-file-size {
        font-size: 10.5px;
        color: var(--mgy-dr-muted);
        flex-shrink: 0;
      }
      .mgy-dr-att-file-rm {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 18px;
        height: 18px;
        border-radius: 5px;
        border: none;
        background: transparent;
        color: var(--mgy-dr-muted);
        cursor: pointer;
        padding: 0;
        flex-shrink: 0;
      }
      .mgy-dr-att-file-rm:hover {
        background: var(--mgy-dr-danger-soft);
        color: var(--mgy-dr-danger);
      }

      /* Non-Blocking Conflict Resolution Banner Above Composer */
      #mgy-draft-conflict-bar {
        width: 100%;
        display: none;
        flex-direction: column;
        gap: 7px;
        padding: 9px 11px;
        margin-bottom: 6px;
        border-radius: 10px;
        border: 1px solid var(--mgy-dr-warn-border);
        background: var(--mgy-dr-warn-bg);
        color: var(--mgy-dr-fg);
        font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", sans-serif;
        animation: mgyDraftSlideIn 150ms ease-out;
      }
      .mgy-dr-cf-top {
        display: flex;
        align-items: center;
        gap: 7px;
        font-size: 12px;
        font-weight: 600;
      }
      .mgy-dr-cf-preview {
        font-size: 11.5px;
        color: var(--mgy-dr-muted);
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
      }
      .mgy-dr-cf-actions {
        display: flex;
        align-items: center;
        gap: 6px;
        flex-wrap: wrap;
      }

      /* Upload Error Banner */
      #mgy-draft-upload-err {
        width: 100%;
        display: none;
        align-items: center;
        gap: 8px;
        padding: 8px 10px;
        margin-bottom: 6px;
        border-radius: 10px;
        border: 1px solid var(--mgy-dr-danger);
        background: var(--mgy-dr-danger-soft);
        color: var(--mgy-dr-fg);
        font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", sans-serif;
        font-size: 12px;
        line-height: 1.4;
        animation: mgyDraftSlideIn 140ms ease-out;
      }
      #mgy-draft-upload-err.floating {
        position: fixed;
        bottom: 18px;
        inset-inline-end: 18px;
        z-index: 99994;
        width: auto;
        max-width: min(380px, calc(100vw - 36px));
        background: var(--mgy-dr-surface);
        box-shadow: var(--mgy-dr-shadow);
      }

      /* Lightbox Modal for Full Image Preview */
      #mgy-draft-lightbox {
        position: fixed;
        inset: 0;
        z-index: 99996;
        background: rgba(0, 0, 0, 0.76);
        backdrop-filter: blur(8px);
        -webkit-backdrop-filter: blur(8px);
        display: flex;
        flex-direction: column;
        align-items: center;
        justify-content: center;
        padding: 24px;
        gap: 10px;
      }
      #mgy-draft-lightbox img {
        max-width: min(92vw, 1100px);
        max-height: 82vh;
        border-radius: 10px;
        box-shadow: 0 20px 60px rgba(0, 0, 0, 0.55);
      }
    `;
    document.head.appendChild(st);
  }

