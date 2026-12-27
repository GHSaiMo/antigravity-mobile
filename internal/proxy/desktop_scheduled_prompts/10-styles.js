
  // ---- Native Design-Token Styles (zero magenta; dark/light & RTL adaptive) ----

  function ensureStyles() {
    if (document.getElementById("mgy-scheduled-prompts-css")) return;
    const st = document.createElement("style");
    st.id = "mgy-scheduled-prompts-css";
    st.textContent = `
      :root {
        --mgy-sched-ink: var(--mgy-ink, #17181a);
        --mgy-sched-ink-2: var(--mgy-ink-2, #4b5563);
        --mgy-sched-ink-3: var(--mgy-ink-3, #64646b);
        --mgy-sched-accent: var(--mgy-accent, #2563eb);
        --mgy-sched-accent-soft: var(--mgy-accent-soft, rgba(37, 99, 235, 0.1));
        --mgy-sched-orange: var(--mgy-orange, #b45309);
        --mgy-sched-orange-soft: var(--mgy-orange-soft, rgba(180, 83, 9, 0.11));
        --mgy-sched-red: var(--mgy-red, #dc2626);
        --mgy-sched-red-soft: var(--mgy-red-soft, rgba(220, 38, 38, 0.12));
        --mgy-sched-border: var(--mgy-border, rgba(23, 24, 26, 0.11));
        --mgy-sched-line: var(--mgy-line, rgba(23, 24, 26, 0.08));
        --mgy-sched-surface: var(--mgy-surface, #ffffff);
        --mgy-sched-surface-sub: var(--mgy-surface-sub, #f7f7f6);
        --mgy-sched-surface-card: var(--mgy-surface-card, #fafaf9);
        --mgy-sched-hover: var(--mgy-surface-hover, rgba(23, 24, 26, 0.06));
        --mgy-sched-shadow: var(--mgy-modal-shadow, 0 28px 68px -18px rgba(15, 23, 42, 0.24), 0 0 0 1px rgba(23, 24, 26, 0.08));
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
        --mgy-sched-ink: var(--mgy-ink, #f4f4f5);
        --mgy-sched-ink-2: var(--mgy-ink-2, #b4b4bd);
        --mgy-sched-ink-3: var(--mgy-ink-3, #9a9aa4);
        --mgy-sched-accent: var(--mgy-accent, #60a5fa);
        --mgy-sched-accent-soft: var(--mgy-accent-soft, rgba(59, 130, 246, 0.16));
        --mgy-sched-orange: var(--mgy-orange, #fbbf24);
        --mgy-sched-orange-soft: var(--mgy-orange-soft, rgba(251, 191, 36, 0.14));
        --mgy-sched-red: var(--mgy-red, #f87171);
        --mgy-sched-red-soft: var(--mgy-red-soft, rgba(248, 113, 113, 0.16));
        --mgy-sched-border: var(--mgy-border, rgba(255, 255, 255, 0.1));
        --mgy-sched-line: var(--mgy-line, rgba(255, 255, 255, 0.08));
        --mgy-sched-surface: var(--mgy-surface, #151619);
        --mgy-sched-surface-sub: var(--mgy-surface-sub, #101113);
        --mgy-sched-surface-card: var(--mgy-surface-card, rgba(255, 255, 255, 0.04));
        --mgy-sched-hover: var(--mgy-surface-hover, rgba(255, 255, 255, 0.08));
        --mgy-sched-shadow: var(--mgy-modal-shadow, 0 36px 88px -16px rgba(0, 0, 0, 0.72), 0 0 0 1px rgba(255, 255, 255, 0.09));
      }

      /* Composer footer trigger button — aligns cleanly with #mgy-composer-ctx-btn */
      #mgy-composer-sched-btn {
        display: none;
        align-items: center;
        justify-content: center;
        gap: 4px;
        height: 26px;
        min-width: 26px;
        padding: 0 6px;
        margin-inline-end: 2px;
        border-radius: 6px;
        border: none;
        background: transparent;
        color: var(--mgy-sched-ink-2);
        font-size: 11.5px;
        font-weight: 500;
        font-variant-numeric: tabular-nums;
        line-height: 1;
        cursor: pointer;
        white-space: nowrap;
        user-select: none;
        transition: background-color 120ms ease, color 120ms ease;
      }
      #mgy-composer-sched-btn:hover,
      #mgy-composer-sched-btn.active {
        background: var(--mgy-sched-hover);
        color: var(--mgy-sched-ink);
      }
      #mgy-composer-sched-btn.has-items {
        color: var(--mgy-sched-accent);
        background: var(--mgy-sched-accent-soft);
      }
      #mgy-composer-sched-btn.has-items:hover {
        filter: brightness(1.06);
      }
      #mgy-composer-sched-btn.has-error {
        color: var(--mgy-sched-red);
        background: var(--mgy-sched-red-soft);
      }
      .mgy-sched-btn-badge {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        min-width: 15px;
        height: 15px;
        padding: 0 4px;
        border-radius: 999px;
        font-size: 10.5px;
        font-weight: 600;
        line-height: 1;
        background: currentColor;
      }
      .mgy-sched-btn-badge > span {
        color: var(--mgy-sched-surface);
      }

      /* Upward-expanding Scheduled Messages Card above Composer */
      #mgy-scheduled-card {
        display: none;
        flex-direction: column;
        width: 100%;
        box-sizing: border-box;
        margin: 0 0 8px 0;
        border-radius: 12px;
        border: 1px solid var(--mgy-sched-border);
        background: var(--mgy-sched-surface);
        color: var(--mgy-sched-ink);
        overflow: hidden;
        font-family: inherit;
        box-shadow: 0 4px 16px -6px rgba(15, 23, 42, 0.12);
      }
      #mgy-scheduled-card.has-error {
        border-color: rgba(220, 38, 38, 0.32);
      }
      .mgy-sched-card-body {
        display: flex;
        flex-direction: column;
        max-height: 252px;
        overflow-y: auto;
        border-bottom: 1px solid var(--mgy-sched-line);
      }
      #mgy-scheduled-card.is-collapsed .mgy-sched-card-body {
        display: none;
      }
      .mgy-sched-err-banner {
        display: flex;
        align-items: center;
        gap: 6px;
        padding: 7px 11px;
        font-size: 11.5px;
        font-weight: 500;
        color: var(--mgy-sched-red);
        background: var(--mgy-sched-red-soft);
        border-bottom: 1px solid var(--mgy-sched-line);
      }
      .mgy-sched-list {
        display: flex;
        flex-direction: column;
      }
      .mgy-sched-item {
        display: flex;
        align-items: flex-start;
        justify-content: space-between;
        gap: 10px;
        padding: 8px 11px;
        border-bottom: 1px solid var(--mgy-sched-line);
        transition: background-color 120ms ease;
      }
      .mgy-sched-item:last-child {
        border-bottom: none;
      }
      .mgy-sched-item:hover {
        background: var(--mgy-sched-surface-card);
      }
      .mgy-sched-item.is-error {
        background: rgba(220, 38, 38, 0.045);
      }
      .mgy-sched-item-main {
        flex: 1 1 auto;
        min-width: 0;
        display: flex;
        flex-direction: column;
        gap: 4px;
      }
      .mgy-sched-item-meta {
        display: flex;
        align-items: center;
        flex-wrap: wrap;
        gap: 6px;
        font-size: 11px;
        line-height: 1.25;
      }
      .mgy-sched-status {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        padding: 1.5px 6px;
        border-radius: 999px;
        font-size: 10.5px;
        font-weight: 600;
        white-space: nowrap;
      }
      .mgy-sched-status.is-scheduled {
        color: var(--mgy-sched-accent);
        background: var(--mgy-sched-accent-soft);
      }
      .mgy-sched-status.is-dispatching {
        color: var(--mgy-sched-orange);
        background: var(--mgy-sched-orange-soft);
      }
      .mgy-sched-status.is-missed,
      .mgy-sched-status.is-failed {
        color: var(--mgy-sched-red);
        background: var(--mgy-sched-red-soft);
      }
      .mgy-sched-time {
        color: var(--mgy-sched-ink-2);
        font-variant-numeric: tabular-nums;
        font-weight: 500;
      }
      .mgy-sched-countdown {
        color: var(--mgy-sched-ink-3);
        font-variant-numeric: tabular-nums;
      }
      .mgy-sched-chip {
        display: inline-flex;
        align-items: center;
        gap: 3px;
        padding: 1px 6px;
        border-radius: 5px;
        font-size: 10.5px;
        color: var(--mgy-sched-ink-2);
        background: var(--mgy-sched-hover);
        max-width: 190px;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
      }
      .mgy-sched-text {
        font-size: 12.5px;
        line-height: 1.42;
        color: var(--mgy-sched-ink);
        white-space: pre-wrap;
        word-break: break-word;
        display: -webkit-box;
        -webkit-line-clamp: 2;
        -webkit-box-orient: vertical;
        overflow: hidden;
        cursor: pointer;
      }
      .mgy-sched-text.is-expanded {
        display: block;
        -webkit-line-clamp: unset;
        max-height: 160px;
        overflow-y: auto;
      }
      .mgy-sched-err-reason {
        font-size: 11px;
        line-height: 1.35;
        color: var(--mgy-sched-red);
      }
      .mgy-sched-item-actions {
        flex: 0 0 auto;
        display: inline-flex;
        align-items: center;
        gap: 4px;
        padding-top: 1px;
      }
      .mgy-sched-act-btn {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 4px;
        height: 25px;
        padding: 0 7px;
        border-radius: 6px;
        border: 1px solid var(--mgy-sched-border);
        background: transparent;
        color: var(--mgy-sched-ink-2);
        font-size: 11px;
        font-weight: 500;
        cursor: pointer;
        white-space: nowrap;
        transition: background-color 120ms ease, color 120ms ease, border-color 120ms ease;
      }
      .mgy-sched-act-btn:hover:not(:disabled) {
        background: var(--mgy-sched-hover);
        color: var(--mgy-sched-ink);
      }
      .mgy-sched-act-btn.primary {
        color: var(--mgy-sched-accent);
        border-color: rgba(37, 99, 235, 0.28);
        background: var(--mgy-sched-accent-soft);
      }
      .mgy-sched-act-btn.danger:hover:not(:disabled) {
        color: var(--mgy-sched-red);
        border-color: rgba(220, 38, 38, 0.35);
        background: var(--mgy-sched-red-soft);
      }
      .mgy-sched-act-btn:disabled {
        opacity: 0.45;
        cursor: default;
      }

      /* Card footer bar (bottom header matching upward-expanding queue/scheduled UX) */
      .mgy-sched-card-footer {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        padding: 6px 11px;
        min-height: 32px;
        background: var(--mgy-sched-surface-card);
        user-select: none;
      }
      .mgy-sched-footer-left {
        display: flex;
        align-items: center;
        gap: 6px;
        min-width: 0;
        flex: 1 1 auto;
      }
      .mgy-sched-footer-title {
        display: inline-flex;
        align-items: center;
        gap: 5px;
        font-size: 11.5px;
        font-weight: 600;
        color: var(--mgy-sched-ink);
        white-space: nowrap;
      }
      .mgy-sched-count-pill {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        min-width: 18px;
        height: 17px;
        padding: 0 5px;
        border-radius: 999px;
        font-size: 10.5px;
        font-weight: 600;
        font-variant-numeric: tabular-nums;
        color: var(--mgy-sched-accent);
        background: var(--mgy-sched-accent-soft);
      }
      .mgy-sched-err-pill {
        display: inline-flex;
        align-items: center;
        height: 17px;
        padding: 0 6px;
        border-radius: 999px;
        font-size: 10.5px;
        font-weight: 600;
        color: var(--mgy-sched-red);
        background: var(--mgy-sched-red-soft);
        white-space: nowrap;
      }
      .mgy-sched-next-pill {
        font-size: 11px;
        color: var(--mgy-sched-ink-3);
        font-variant-numeric: tabular-nums;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
      }
      .mgy-sched-footer-right {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        flex: 0 0 auto;
      }
      .mgy-sched-footer-btn {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        height: 22px;
        padding: 0 7px;
        border-radius: 6px;
        border: 1px solid var(--mgy-sched-border);
        background: transparent;
        color: var(--mgy-sched-ink-2);
        font-size: 11px;
        font-weight: 500;
        cursor: pointer;
        white-space: nowrap;
      }
      .mgy-sched-footer-btn:hover {
        background: var(--mgy-sched-hover);
        color: var(--mgy-sched-ink);
      }

      /* Schedule / Edit Modal */
      #mgy-sched-modal-backdrop {
        position: fixed;
        inset: 0;
        z-index: 2147483000;
        display: none;
        align-items: center;
        justify-content: center;
        padding: 16px;
        background: rgba(15, 23, 42, 0.46);
        backdrop-filter: blur(4px);
      }
      #mgy-sched-modal-backdrop.is-open {
        display: flex;
      }
      #mgy-sched-modal {
        width: 100%;
        max-width: 520px;
        max-height: min(88vh, 720px);
        display: flex;
        flex-direction: column;
        border-radius: 14px;
        background: var(--mgy-sched-surface);
        color: var(--mgy-sched-ink);
        border: 1px solid var(--mgy-sched-border);
        box-shadow: var(--mgy-sched-shadow);
        overflow: hidden;
        font-family: inherit;
      }
      .mgy-sched-modal-hd {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 10px;
        padding: 13px 16px;
        border-bottom: 1px solid var(--mgy-sched-line);
      }
      .mgy-sched-modal-title {
        display: inline-flex;
        align-items: center;
        gap: 7px;
        font-size: 14px;
        font-weight: 600;
        color: var(--mgy-sched-ink);
      }
      .mgy-sched-modal-close {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 28px;
        height: 28px;
        border-radius: 7px;
        border: none;
        background: transparent;
        color: var(--mgy-sched-ink-3);
        cursor: pointer;
      }
      .mgy-sched-modal-close:hover {
        background: var(--mgy-sched-hover);
        color: var(--mgy-sched-ink);
      }
      .mgy-sched-modal-body {
        flex: 1 1 auto;
        min-height: 0;
        overflow-y: auto;
        padding: 14px 16px;
        display: flex;
        flex-direction: column;
        gap: 12px;
      }
      .mgy-sched-field {
        display: flex;
        flex-direction: column;
        gap: 6px;
      }
      .mgy-sched-label {
        font-size: 12px;
        font-weight: 600;
        color: var(--mgy-sched-ink-2);
      }
      .mgy-sched-textarea {
        width: 100%;
        box-sizing: border-box;
        min-height: 92px;
        max-height: 220px;
        resize: vertical;
        padding: 9px 11px;
        border-radius: 9px;
        border: 1px solid var(--mgy-sched-border);
        background: var(--mgy-sched-surface-sub);
        color: var(--mgy-sched-ink);
        font-family: inherit;
        font-size: 13px;
        line-height: 1.48;
        outline: none;
      }
      .mgy-sched-textarea:focus,
      .mgy-sched-input:focus,
      .mgy-sched-select:focus {
        border-color: var(--mgy-sched-accent);
        box-shadow: 0 0 0 2px var(--mgy-sched-accent-soft);
      }
      .mgy-sched-warn-box {
        display: flex;
        align-items: flex-start;
        gap: 7px;
        padding: 8px 10px;
        border-radius: 8px;
        font-size: 11.5px;
        line-height: 1.42;
        color: var(--mgy-sched-orange);
        background: var(--mgy-sched-orange-soft);
      }
      .mgy-sched-err-box {
        display: flex;
        align-items: flex-start;
        gap: 7px;
        padding: 8px 10px;
        border-radius: 8px;
        font-size: 11.5px;
        line-height: 1.42;
        color: var(--mgy-sched-red);
        background: var(--mgy-sched-red-soft);
      }
      .mgy-sched-att-strip {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: 6px;
      }
      .mgy-sched-att-pill {
        display: inline-flex;
        align-items: center;
        gap: 5px;
        max-width: 220px;
        padding: 3px 8px;
        border-radius: 999px;
        border: 1px solid var(--mgy-sched-border);
        background: var(--mgy-sched-surface-card);
        color: var(--mgy-sched-ink-2);
        font-size: 11px;
      }
      .mgy-sched-att-pill span {
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
      }
      .mgy-sched-att-remove {
        border: none;
        background: transparent;
        color: var(--mgy-sched-ink-3);
        cursor: pointer;
        padding: 0 2px;
        font-size: 13px;
        line-height: 1;
      }
      .mgy-sched-att-remove:hover {
        color: var(--mgy-sched-red);
      }
      .mgy-sched-presets {
        display: flex;
        flex-wrap: wrap;
        gap: 6px;
      }
      .mgy-sched-preset-btn {
        display: inline-flex;
        align-items: center;
        gap: 5px;
        height: 29px;
        padding: 0 10px;
        border-radius: 8px;
        border: 1px solid var(--mgy-sched-border);
        background: var(--mgy-sched-surface-card);
        color: var(--mgy-sched-ink-2);
        font-size: 12px;
        font-weight: 500;
        cursor: pointer;
        transition: background-color 120ms ease, border-color 120ms ease, color 120ms ease;
      }
      .mgy-sched-preset-btn:hover:not(:disabled) {
        background: var(--mgy-sched-hover);
        color: var(--mgy-sched-ink);
      }
      .mgy-sched-preset-btn.is-active {
        border-color: var(--mgy-sched-accent);
        background: var(--mgy-sched-accent-soft);
        color: var(--mgy-sched-accent);
      }
      .mgy-sched-preset-btn:disabled {
        opacity: 0.45;
        cursor: default;
      }
      .mgy-sched-preset-sub {
        font-size: 10.5px;
        opacity: 0.82;
        font-variant-numeric: tabular-nums;
      }
      .mgy-sched-dt-row {
        display: grid;
        grid-template-columns: 1fr 1fr;
        gap: 8px;
      }
      .mgy-sched-input,
      .mgy-sched-select {
        width: 100%;
        box-sizing: border-box;
        height: 34px;
        padding: 0 10px;
        border-radius: 8px;
        border: 1px solid var(--mgy-sched-border);
        background: var(--mgy-sched-surface-sub);
        color: var(--mgy-sched-ink);
        font-family: inherit;
        font-size: 12.5px;
        outline: none;
      }
      .mgy-sched-preview-line {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        font-size: 12px;
        color: var(--mgy-sched-accent);
        font-weight: 500;
        font-variant-numeric: tabular-nums;
      }
      .mgy-sched-preview-line.is-invalid {
        color: var(--mgy-sched-red);
      }
      .mgy-sched-policy {
        font-size: 11px;
        line-height: 1.45;
        color: var(--mgy-sched-ink-3);
        padding: 8px 10px;
        border-radius: 8px;
        background: var(--mgy-sched-surface-card);
        border: 1px solid var(--mgy-sched-line);
      }
      .mgy-sched-modal-ft {
        display: flex;
        align-items: center;
        justify-content: flex-end;
        gap: 8px;
        padding: 12px 16px;
        border-top: 1px solid var(--mgy-sched-line);
        background: var(--mgy-sched-surface-card);
      }
      .mgy-sched-ft-btn {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 5px;
        height: 32px;
        padding: 0 14px;
        border-radius: 8px;
        border: 1px solid var(--mgy-sched-border);
        background: transparent;
        color: var(--mgy-sched-ink-2);
        font-size: 12.5px;
        font-weight: 500;
        cursor: pointer;
      }
      .mgy-sched-ft-btn:hover:not(:disabled) {
        background: var(--mgy-sched-hover);
        color: var(--mgy-sched-ink);
      }
      .mgy-sched-ft-btn.primary {
        border-color: transparent;
        background: var(--mgy-sched-accent);
        color: #ffffff;
      }
      .mgy-sched-ft-btn.primary:hover:not(:disabled) {
        filter: brightness(1.06);
      }
      .mgy-sched-ft-btn:disabled {
        opacity: 0.48;
        cursor: default;
      }

      /* Lightweight Toast */
      #mgy-sched-toast {
        position: fixed;
        bottom: 24px;
        left: 50%;
        transform: translateX(-50%) translateY(10px);
        z-index: 2147483100;
        padding: 8px 14px;
        border-radius: 999px;
        font-size: 12.5px;
        font-weight: 500;
        color: #f8fafc;
        background: rgba(15, 23, 42, 0.92);
        border: 1px solid rgba(148, 163, 184, 0.28);
        box-shadow: 0 10px 28px rgba(0, 0, 0, 0.3);
        opacity: 0;
        pointer-events: none;
        transition: opacity 160ms ease, transform 160ms ease;
        white-space: nowrap;
        max-width: calc(100vw - 32px);
        overflow: hidden;
        text-overflow: ellipsis;
      }
      #mgy-sched-toast.is-open {
        opacity: 1;
        transform: translateX(-50%) translateY(0);
      }
      #mgy-sched-toast.is-error {
        background: rgba(153, 27, 27, 0.94);
        border-color: rgba(248, 113, 113, 0.4);
      }
    `;
    (document.head || document.documentElement).appendChild(st);
  }
