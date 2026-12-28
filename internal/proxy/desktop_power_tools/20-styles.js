  // ---- Native Design-Token Styles (100% bound to Antigravity CSS variables) ----

  function ensureStyles() {
    if (document.getElementById("mgy-power-tools-css")) return;
    const st = document.createElement("style");
    st.id = "mgy-power-tools-css";
    st.textContent = `
      /* Titlebar inline turn controls — matches native HeaderButtonIcon (DY) */
      #mgy-titlebar-turn-group {
        display: none;
        align-items: center;
        gap: 1px;
        height: 28px;
        margin-inline-end: 2px;
        -webkit-app-region: no-drag;
        user-select: none;
      }
      .mgy-tb-btn {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 5px;
        height: 28px;
        padding: 0 7px;
        border-radius: 8px;
        border: none;
        background: transparent;
        color: var(--mgy-ink-2);
        font-size: 12px;
        font-weight: 500;
        font-variant-numeric: tabular-nums;
        line-height: 1;
        cursor: pointer;
        white-space: nowrap;
        transition: background-color 120ms ease, color 120ms ease, opacity 120ms ease;
      }
      .mgy-tb-btn.icon-only {
        width: 26px;
        padding: 0;
      }
      .mgy-tb-btn:hover:not(:disabled),
      .mgy-tb-btn.active {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-tb-btn:disabled {
        opacity: 0.32;
        cursor: default;
      }
      .mgy-tb-sep {
        width: 1px;
        height: 14px;
        background: var(--mgy-line-strong);
        margin: 0 3px;
        flex: 0 0 auto;
      }

      /* Composer footer context indicator — matches native agy-composer-footer controls with zero layout shift */
      @keyframes mgyCtxPulse {
        0%, 100% { opacity: 0.34; }
        50% { opacity: 0.72; }
      }
      #mgy-composer-ctx-btn {
        display: none;
        align-items: center;
        justify-content: center;
        gap: 5px;
        min-width: 82px;
        height: 26px;
        padding: 0 7px;
        margin-inline-end: 2px;
        border-radius: 6px;
        border: none;
        background: transparent;
        color: var(--mgy-ink-2);
        font-size: 11.5px;
        font-weight: 500;
        font-variant-numeric: tabular-nums;
        line-height: 1;
        cursor: pointer;
        white-space: nowrap;
        user-select: none;
        transition: background-color 120ms ease, color 120ms ease;
      }
      #mgy-composer-ctx-btn.mgy-ctx-loading {
        cursor: default;
        pointer-events: none;
      }
      .mgy-ctx-skel-ring {
        width: 12px;
        height: 12px;
        border-radius: 999px;
        border: 1.75px solid var(--mgy-ink-3);
        flex: 0 0 auto;
        animation: mgyCtxPulse 1.35s ease-in-out infinite;
      }
      .mgy-ctx-skel-bar {
        width: 48px;
        height: 9px;
        border-radius: 4px;
        background: var(--mgy-surface-hover);
        flex: 0 0 auto;
        animation: mgyCtxPulse 1.35s ease-in-out infinite;
      }
      :root {
        --mgy-ease: cubic-bezier(0.22, 1, 0.36, 1);
        --mgy-spring: cubic-bezier(0.34, 1.32, 0.64, 1);
        --mgy-ink: #17181a;
        --mgy-ink-2: #4b5563;
        --mgy-ink-3: #64646b;
        --mgy-on-ink: #ffffff;
        --mgy-accent: #2563eb;
        --mgy-accent-soft: rgba(37, 99, 235, 0.09);
        --mgy-green: #15803d;
        --mgy-green-text: #15803d;
        --mgy-green-soft: rgba(21, 128, 61, 0.1);
        --mgy-orange: #b45309;
        --mgy-orange-text: #b45309;
        --mgy-orange-soft: rgba(180, 83, 9, 0.1);
        --mgy-red: #dc2626;
        --mgy-red-text: #c81e1e;
        --mgy-red-soft: rgba(220, 38, 38, 0.11);
        --mgy-link: #1d4ed8;
        --mgy-line: rgba(23, 24, 26, 0.08);
        --mgy-line-strong: rgba(23, 24, 26, 0.15);
        --mgy-border: rgba(23, 24, 26, 0.11);
        --mgy-surface: #ffffff;
        --mgy-surface-sub: #f7f7f6;
        --mgy-surface-card: #fafaf9;
        --mgy-surface-hover: rgba(23, 24, 26, 0.055);
        --mgy-surface-active: #ffffff;
        --mgy-shadow: 0 18px 44px -12px rgba(15, 23, 42, 0.16), 0 0 0 1px rgba(23, 24, 26, 0.07);
        --mgy-modal-shadow: 0 32px 72px -18px rgba(15, 23, 42, 0.24), 0 0 0 1px rgba(23, 24, 26, 0.08);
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
        --mgy-ink: #f4f4f5;
        --mgy-ink-2: #b4b4bd;
        --mgy-ink-3: #9a9aa4;
        --mgy-on-ink: #111214;
        --mgy-accent: #60a5fa;
        --mgy-accent-soft: rgba(59, 130, 246, 0.16);
        --mgy-green: #4ade80;
        --mgy-green-text: #4ade80;
        --mgy-green-soft: rgba(74, 222, 128, 0.14);
        --mgy-orange: #fbbf24;
        --mgy-orange-text: #fbbf24;
        --mgy-orange-soft: rgba(251, 191, 36, 0.14);
        --mgy-red: #f87171;
        --mgy-red-text: #f87171;
        --mgy-red-soft: rgba(248, 113, 113, 0.15);
        --mgy-link: #93c5fd;
        --mgy-line: rgba(255, 255, 255, 0.085);
        --mgy-line-strong: rgba(255, 255, 255, 0.16);
        --mgy-border: rgba(255, 255, 255, 0.10);
        --mgy-surface: #151619;
        --mgy-surface-sub: #101113;
        --mgy-surface-card: rgba(255, 255, 255, 0.036);
        --mgy-surface-hover: rgba(255, 255, 255, 0.075);
        --mgy-surface-active: rgba(255, 255, 255, 0.12);
        --mgy-shadow: 0 20px 48px -12px rgba(0, 0, 0, 0.62), 0 0 0 1px rgba(255, 255, 255, 0.09);
        --mgy-modal-shadow: 0 36px 88px -16px rgba(0, 0, 0, 0.72), 0 0 0 1px rgba(255, 255, 255, 0.09);
      }
      #mgy-composer-ctx-btn:hover,
      #mgy-composer-ctx-btn.active {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      #mgy-desktop-cockpit-btn {
        flex: 0 0 auto;
        width: 22px;
        height: 22px;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        background: transparent;
        border: none;
        color: var(--mgy-ink-3);
        cursor: pointer;
        padding: 0;
        border-radius: 6px;
        line-height: 1;
        transition: background-color 160ms var(--mgy-ease), color 160ms var(--mgy-ease), transform 220ms var(--mgy-spring);
      }
      #mgy-desktop-cockpit-btn:hover {
        color: var(--mgy-ink);
        background: var(--mgy-surface-hover);
      }
      #mgy-desktop-cockpit-btn:active {
        transform: scale(0.92);
      }

      /* Floating popovers (Outline & Context Details) — smooth entrance & exit, zero hard cuts */
      @keyframes mgyPopIn {
        from { opacity: 0; transform: translateY(6px) scale(0.98); }
        to { opacity: 1; transform: translateY(0) scale(1); }
      }
      .mgy-native-popover {
        position: fixed;
        z-index: 8100;
        background: var(--mgy-surface);
        color: var(--mgy-ink);
        border: none;
        border-radius: 13px;
        box-shadow: var(--mgy-shadow);
        display: flex;
        flex-direction: column;
        overflow: hidden;
        opacity: 0;
        visibility: hidden;
        pointer-events: none;
        transform: translateY(6px) scale(0.978);
        transition: opacity 180ms var(--mgy-ease), transform 240ms var(--mgy-ease), visibility 0s linear 180ms;
      }
      .mgy-native-popover.is-open {
        opacity: 1;
        visibility: visible;
        pointer-events: auto;
        transform: translateY(0) scale(1);
        transition: opacity 180ms var(--mgy-ease), transform 240ms var(--mgy-ease), visibility 0s linear 0s;
      }
      #mgy-outline-popover {
        width: 332px;
        max-width: calc(100vw - 24px);
        max-height: min(560px, calc(100vh - 64px));
      }
      #mgy-ctx-popover {
        width: 340px;
        max-width: calc(100vw - 24px);
        max-height: min(560px, calc(100vh - 76px));
        overflow-y: auto;
        overscroll-behavior: contain;
        padding: 12px 13px;
        gap: 10px;
        font-size: 12px;
      }
      .mgy-turn-item {
        padding: 7px 10px;
        border-radius: 8px;
        cursor: pointer;
        border: 1px solid transparent;
        display: flex;
        flex-direction: column;
        gap: 3px;
        transition: background-color 100ms ease, border-color 100ms ease;
      }
      .mgy-turn-item:hover {
        background: var(--mgy-surface-hover);
      }
      .mgy-turn-item.active {
        background: var(--mgy-accent-soft);
        border-color: color-mix(in srgb, var(--mgy-accent) 35%, transparent);
      }
      .mgy-ol-ch-btn {
        width: 100%;
        display: flex;
        align-items: center;
        gap: 6px;
        padding: 5px 8px;
        border: none;
        background: transparent;
        color: var(--mgy-ink-2);
        border-radius: 6px;
        font-size: 11.5px;
        font-weight: 600;
        cursor: pointer;
        text-align: start;
        transition: background-color 110ms ease, color 110ms ease;
      }
      .mgy-ol-ch-btn:hover {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-time-divider {
        display: flex;
        justify-content: center;
        align-items: center;
        padding: 16px 0 18px;
        pointer-events: none;
        user-select: none;
      }
      .mgy-time-divider-pill {
        font-size: 12px;
        font-weight: 400;
        line-height: 1.35;
        font-variant-numeric: tabular-nums;
        color: var(--mgy-ink-3);
        opacity: 0.85;
        letter-spacing: 0.01em;
      }
      [data-mgy-time-host="1"] {
        position: relative;
      }
      .mgy-msg-time-hover {
        position: absolute;
        top: 2px;
        inset-inline-end: 6px;
        z-index: 4;
        display: inline-flex;
        align-items: center;
        gap: 4px;
        padding: 2px 7px;
        border-radius: 999px;
        font-size: 11px;
        line-height: 1.3;
        font-variant-numeric: tabular-nums;
        color: var(--mgy-ink-3);
        background: color-mix(in srgb, var(--mgy-surface, #ffffff) 88%, transparent);
        border: 1px solid var(--mgy-border, rgba(128,128,128,0.18));
        backdrop-filter: blur(6px);
        opacity: 0;
        transform: translateY(2px);
        pointer-events: none;
        transition: opacity 150ms ease, transform 150ms ease;
        white-space: nowrap;
        cursor: pointer;
      }
      [data-mgy-time-host="1"]:hover > .mgy-msg-time-hover,
      .mgy-msg-time-hover:hover {
        opacity: 1;
        transform: translateY(0);
        pointer-events: auto;
      }
      .mgy-turn-time {
        font-variant-numeric: tabular-nums;
        color: var(--mgy-ink-3);
        font-size: 10.5px;
        flex-shrink: 0;
      }
      .mgy-ctx-step-btn {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 6px;
        padding: 5px 8px;
        border-radius: 7px;
        border: 1px solid var(--mgy-border);
        background: transparent;
        color: var(--mgy-ink);
        cursor: pointer;
        font-size: 11px;
        text-align: start;
        transition: background-color 110ms ease, border-color 110ms ease;
      }
      .mgy-ctx-step-btn:hover {
        background: var(--mgy-surface-hover);
        border-color: color-mix(in srgb, var(--mgy-accent) 45%, transparent);
      }
      .mgy-ctx-compact-btn {
        display: flex;
        align-items: center;
        justify-content: center;
        gap: 6px;
        padding: 7px 10px;
        border-radius: 8px;
        border: 1px solid var(--mgy-border);
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
        font-size: 12px;
        font-weight: 500;
        cursor: pointer;
        flex-shrink: 0;
        transition: background-color 120ms ease, border-color 120ms ease, transform 80ms ease;
      }
      .mgy-ctx-compact-btn:hover:not(:disabled) {
        border-color: var(--mgy-accent);
        background: var(--mgy-accent-soft);
        color: var(--mgy-accent);
      }
      .mgy-ctx-compact-btn:active:not(:disabled) {
        transform: scale(0.985);
      }
      .mgy-ghost-sm {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        min-height: 24px;
        padding: 3px 7px;
        border-radius: 6px;
        border: 1px solid var(--mgy-border);
        background: transparent;
        color: var(--mgy-ink-2);
        font-size: 11px;
        line-height: 1.2;
        white-space: nowrap;
        flex-shrink: 0;
        cursor: pointer;
        transition: background-color 110ms ease, color 110ms ease, border-color 110ms ease;
      }
      .mgy-ghost-sm:hover:not(:disabled) {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }

      /* Next-prompt suggestion strip */
      #mgy-next-prompt-bar {
        width: 100%;
        display: none;
        align-items: center;
        gap: 5px;
        flex-wrap: wrap;
        padding: 0 2px 6px 2px;
        user-select: none;
      }
      .mgy-sug-chip {
        display: inline-flex;
        align-items: center;
        max-width: 100%;
        height: 26px;
        border-radius: 8px;
        border: 1px solid var(--mgy-border);
        background: var(--mgy-surface);
        color: var(--mgy-ink-2);
        font-size: 12px;
        overflow: hidden;
        transition: background-color 120ms ease, color 120ms ease, border-color 120ms ease;
      }
      .mgy-sug-chip:hover {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
        border-color: color-mix(in srgb, var(--mgy-accent) 40%, transparent);
      }
      .mgy-sug-send {
        display: inline-flex;
        align-items: center;
        gap: 5px;
        height: 100%;
        padding: 0 9px;
        background: transparent;
        border: none;
        color: inherit;
        font-size: 12px;
        cursor: pointer;
        max-width: 310px;
      }
      .mgy-sug-edit {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        height: 100%;
        padding: 0 7px;
        background: transparent;
        border: none;
        border-inline-start: 1px solid var(--mgy-border);
        color: inherit;
        opacity: 0.65;
        cursor: pointer;
      }
      .mgy-sug-edit:hover {
        opacity: 1;
      }

      /* Unified Multigravity Settings Center — Restrained Architectural Studio Modal */
      #mgy-pt-backdrop {
        position: fixed;
        inset: 0;
        z-index: 99992;
        background: rgba(0, 0, 0, 0.44);
        backdrop-filter: blur(10px);
        -webkit-backdrop-filter: blur(10px);
        display: flex;
        align-items: center;
        justify-content: center;
        padding: 20px;
        opacity: 0;
        transition: opacity 220ms var(--mgy-ease);
      }
      #mgy-pt-backdrop.is-open {
        opacity: 1;
      }
      #mgy-pt-backdrop.is-closing {
        opacity: 0;
        transition: opacity 150ms ease-in;
        pointer-events: none;
      }
      @keyframes mgySkelPulse {
        0%, 100% { opacity: 0.35; }
        50% { opacity: 0.72; }
      }
      @keyframes mgyTabIn {
        from { opacity: 0; transform: translateY(7px); }
        to { opacity: 1; transform: translateY(0); }
      }
      #mgy-pt-modal {
        width: min(900px, 94vw);
        height: min(670px, 86vh);
        background: var(--mgy-surface);
        color: var(--mgy-ink);
        border: none;
        border-radius: 16px;
        display: flex;
        flex-direction: row;
        overflow: hidden;
        box-shadow: var(--mgy-modal-shadow);
        font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Inter", "PingFang SC", sans-serif;
        font-size: 13px;
        -webkit-font-smoothing: antialiased;
        transform: translateY(10px) scale(0.976);
        opacity: 0;
        transition: transform 280ms var(--mgy-ease), opacity 220ms var(--mgy-ease);
      }
      #mgy-pt-backdrop.is-open #mgy-pt-modal {
        transform: translateY(0) scale(1);
        opacity: 1;
      }
      #mgy-pt-backdrop.is-closing #mgy-pt-modal {
        transform: translateY(6px) scale(0.982);
        opacity: 0;
        transition: transform 150ms ease-in, opacity 140ms ease-in;
      }
      .mgy-sc-sidebar {
        width: 232px;
        flex: 0 0 232px;
        min-height: 0;
        overflow-y: auto;
        background: var(--mgy-surface-sub);
        border-inline-end: 1px solid var(--mgy-line);
        display: flex;
        flex-direction: column;
        padding: 16px 10px 12px;
        gap: 2px;
        user-select: none;
      }
      .mgy-sc-brand {
        display: flex;
        align-items: center;
        gap: 10px;
        padding: 2px 8px 14px;
        margin-bottom: 6px;
        border-bottom: 1px solid var(--mgy-line);
      }
      .mgy-sc-brand-badge {
        width: 26px;
        height: 26px;
        border-radius: 7px;
        background: var(--mgy-ink);
        color: var(--mgy-on-ink);
        display: inline-flex;
        align-items: center;
        justify-content: center;
        flex-shrink: 0;
        box-shadow: 0 2px 6px rgba(0, 0, 0, 0.14);
      }
      .mgy-sc-brand-title {
        font-size: 13px;
        font-weight: 640;
        letter-spacing: -0.02em;
        line-height: 1.2;
        color: var(--mgy-ink);
      }
      .mgy-sc-brand-sub {
        font-size: 10.5px;
        color: var(--mgy-ink-3);
        margin-top: 1px;
      }
      .mgy-sc-nav-wrap {
        position: relative;
        display: flex;
        flex-direction: column;
        gap: 2px;
      }
      .mgy-sc-nav-indicator {
        position: absolute;
        left: 0;
        right: 0;
        top: 0;
        height: 32px;
        border-radius: 8px;
        background: var(--mgy-surface-active);
        box-shadow: inset 0 0 0 1px var(--mgy-line), 0 1px 2px rgba(0, 0, 0, 0.06);
        transform: translateY(var(--y, 0px));
        opacity: 0;
        pointer-events: none;
        transition: transform 320ms var(--mgy-spring), height 220ms var(--mgy-ease), opacity 180ms var(--mgy-ease);
      }
      .mgy-sc-nav-indicator.is-ready {
        opacity: 1;
      }
      .mgy-sc-nav-indicator::before {
        content: "";
        position: absolute;
        inset-inline-start: 0;
        top: 8px;
        bottom: 8px;
        width: 2.5px;
        border-start-end-radius: 2px;
        border-end-end-radius: 2px;
        background: var(--mgy-ink);
        opacity: 0.72;
      }
      .mgy-sc-nav-group-lbl {
        font-size: 10px;
        font-weight: 600;
        letter-spacing: 0.06em;
        text-transform: uppercase;
        color: var(--mgy-ink-3);
        padding: 10px 10px 4px;
      }
      .mgy-sc-nav-btn {
        position: relative;
        z-index: 1;
        width: 100%;
        display: flex;
        align-items: center;
        gap: 9px;
        min-height: 33px;
        padding: 6px 10px;
        border-radius: 8px;
        border: none;
        background: transparent;
        color: var(--mgy-ink-2);
        font-size: 12.5px;
        font-weight: 500;
        line-height: 1.28;
        cursor: pointer;
        text-align: start;
        transition: color 180ms var(--mgy-ease), background-color 140ms var(--mgy-ease);
      }
      .mgy-sc-nav-btn > span:not(.mgy-sc-nav-dot) {
        min-width: 0;
        flex: 1 1 auto;
        overflow-wrap: break-word;
      }
      .mgy-sc-nav-btn:hover:not(.active) {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-sc-nav-btn.active {
        color: var(--mgy-ink);
        font-weight: 600;
      }
      .mgy-sc-nav-btn svg {
        flex: 0 0 auto;
        opacity: 0.72;
        transition: opacity 180ms var(--mgy-ease), transform 260ms var(--mgy-spring);
      }
      .mgy-sc-nav-btn.active svg {
        opacity: 1;
      }
      .mgy-sc-nav-dot {
        margin-inline-start: auto;
        width: 5.5px;
        height: 5.5px;
        border-radius: 999px;
        background: var(--mgy-orange);
      }
      .mgy-sc-sidebar-foot {
        margin-top: auto;
        padding: 12px 10px 2px;
        border-top: 1px solid var(--mgy-line);
        font-size: 11px;
        color: var(--mgy-ink-3);
        display: flex;
        align-items: center;
        justify-content: space-between;
        font-variant-numeric: tabular-nums;
      }
      .mgy-sc-main {
        flex: 1 1 auto;
        min-width: 0;
        min-height: 0;
        overflow: hidden;
        display: flex;
        flex-direction: column;
        background: var(--mgy-surface);
      }
      .mgy-sc-header {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 12px;
        padding: 16px 22px 14px;
        border-bottom: 1px solid var(--mgy-line);
        flex-shrink: 0;
      }
      .mgy-sc-header-title {
        font-size: 14.5px;
        font-weight: 640;
        letter-spacing: -0.02em;
        color: var(--mgy-ink);
        transition: opacity 160ms var(--mgy-ease), transform 220ms var(--mgy-ease);
      }
      .mgy-sc-header-sub {
        font-size: 11.5px;
        color: var(--mgy-ink-3);
        margin-top: 2px;
      }
      .mgy-sc-sync-pill {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        padding: 3px 9px;
        border-radius: 999px;
        font-size: 11px;
        font-weight: 600;
        background: var(--mgy-green-soft);
        color: var(--mgy-green);
        opacity: 0;
        transform: translateY(-3px) scale(0.96);
        transition: opacity 180ms var(--mgy-ease), transform 240ms var(--mgy-spring);
        pointer-events: none;
      }
      .mgy-sc-sync-pill.show {
        opacity: 1;
        transform: translateY(0) scale(1);
      }
      .mgy-sc-sync-pill.err {
        background: var(--mgy-red-soft);
        color: var(--mgy-red);
      }
      .mgy-sc-body {
        flex: 1 1 auto;
        min-height: 0;
        overflow-y: auto;
        overscroll-behavior: contain;
        -webkit-overflow-scrolling: touch;
        padding: 18px 22px 28px;
        display: flex;
        flex-direction: column;
        gap: 14px;
      }
      .mgy-sc-body.is-entering > * {
        animation: mgyTabIn 240ms var(--mgy-ease) both;
      }
      .mgy-sc-body > * {
        flex-shrink: 0;
      }
      #mgy-sc-ai-mount {
        display: flex;
        flex-direction: column;
        gap: 12px;
        flex-shrink: 0;
      }
      #mgy-sc-ai-mount > * {
        flex-shrink: 0;
      }
      .mgy-sc-sec-title {
        font-size: 11px;
        font-weight: 600;
        letter-spacing: 0.02em;
        color: var(--mgy-ink-3);
        padding: 0 2px;
        margin-bottom: -6px;
        display: flex;
        align-items: center;
        gap: 8px;
        flex-shrink: 0;
      }
      .mgy-sc-sec-hint {
        font-size: 11.5px;
        color: var(--mgy-ink-3);
        padding: 0 2px;
        margin-top: -2px;
        margin-bottom: -4px;
        line-height: 1.5;
      }
      .mgy-sc-scope {
        display: inline-flex;
        align-items: center;
        padding: 1px 6px;
        border-radius: 4px;
        font-size: 10px;
        font-weight: 500;
        letter-spacing: 0.01em;
        flex-shrink: 0;
      }
      .mgy-sc-scope.global {
        background: var(--mgy-green-soft);
        color: var(--mgy-green);
      }
      .mgy-sc-scope.mobile {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink-3);
      }
      .mgy-sc-card {
        border: 1px solid var(--mgy-line);
        border-radius: 12px;
        background: var(--mgy-surface-card);
        overflow: hidden;
        flex-shrink: 0;
        transition: border-color 180ms var(--mgy-ease);
      }
      .mgy-sc-card-pad {
        padding: 14px 16px;
        display: flex;
        flex-direction: column;
        gap: 10px;
      }
      .mgy-sc-card-accent {
        position: relative;
        padding-block: 10px;
        padding-inline-start: 16px;
        padding-inline-end: 14px;
        font-size: 12.5px;
        font-weight: 500;
      }
      .mgy-sc-card-accent::before {
        content: "";
        position: absolute;
        inset-inline-start: 0;
        top: 0;
        bottom: 0;
        width: 2.5px;
        background: var(--mgy-ink);
        opacity: 0.65;
      }
      .mgy-sc-row {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 16px;
        padding: 12px 16px;
        border-bottom: 1px solid var(--mgy-line);
        transition: background-color 140ms var(--mgy-ease), opacity 200ms var(--mgy-ease);
      }
      .mgy-sc-row:last-child {
        border-bottom: none;
      }
      .mgy-sc-row-main {
        min-width: 0;
        flex: 1 1 auto;
      }
      .mgy-sc-row-title {
        font-size: 13px;
        font-weight: 500;
        color: var(--mgy-ink);
        display: flex;
        align-items: center;
        gap: 6px;
        flex-wrap: wrap;
        letter-spacing: -0.01em;
      }
      .mgy-sc-row-desc {
        font-size: 11.5px;
        color: var(--mgy-ink-3);
        margin-top: 2px;
        line-height: 1.48;
      }
      .mgy-sc-btn {
        height: 30px;
        padding: 0 12px;
        border-radius: 8px;
        border: 1px solid var(--mgy-line-strong);
        background: transparent;
        color: var(--mgy-ink);
        font-size: 12px;
        font-weight: 500;
        cursor: pointer;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 5px;
        flex-shrink: 0;
        transition: background-color 150ms var(--mgy-ease), border-color 150ms var(--mgy-ease), color 150ms var(--mgy-ease), transform 200ms var(--mgy-spring);
      }
      .mgy-sc-btn.sm {
        height: 28px;
        padding: 0 10px;
      }
      .mgy-sc-btn:hover:not(:disabled) {
        background: var(--mgy-surface-hover);
        border-color: var(--mgy-line-strong);
      }
      .mgy-sc-btn:active:not(:disabled) {
        transform: scale(0.97);
      }
      .mgy-sc-btn:disabled {
        opacity: 0.44;
        cursor: not-allowed;
      }
      .mgy-sc-btn.primary {
        border-color: transparent;
        background: var(--mgy-ink);
        color: var(--mgy-on-ink);
        font-weight: 600;
      }
      .mgy-sc-btn.primary:hover:not(:disabled) {
        opacity: 0.88;
        background: var(--mgy-ink);
        color: var(--mgy-on-ink);
      }
      .mgy-sc-btn.active {
        border-color: var(--mgy-line-strong);
        background: var(--mgy-surface-active);
        color: var(--mgy-ink);
      }
      .mgy-sc-btn.danger {
        border-color: transparent;
        background: #dc2626;
        color: #ffffff;
        font-weight: 600;
      }
      .mgy-sc-select {
        height: 30px;
        border-radius: 8px;
        border: 1px solid var(--mgy-line-strong);
        background: var(--mgy-surface);
        color: var(--mgy-ink);
        padding: 0 10px;
        font-size: 12px;
        font-weight: 500;
        cursor: pointer;
        flex-shrink: 0;
        transition: border-color 150ms var(--mgy-ease), background-color 150ms var(--mgy-ease);
      }
      .mgy-sc-select option {
        background: var(--mgy-surface);
        color: var(--mgy-ink);
      }
      .mgy-sc-select:focus {
        border-color: var(--mgy-ink-2);
        outline: none;
      }
      .mgy-sc-seg {
        display: inline-flex;
        padding: 2.5px;
        border-radius: 8px;
        background: var(--mgy-surface-hover);
        box-shadow: inset 0 0 0 1px var(--mgy-line);
        gap: 2px;
        flex-shrink: 0;
      }
      .mgy-sc-seg-btn {
        border: none;
        background: transparent;
        color: var(--mgy-ink-3);
        font-size: 11.5px;
        font-weight: 550;
        padding: 4px 10px;
        border-radius: 6px;
        cursor: pointer;
        transition: background-color 180ms var(--mgy-ease), color 180ms var(--mgy-ease), box-shadow 180ms var(--mgy-ease);
      }
      .mgy-sc-seg-btn:hover:not(.active) {
        color: var(--mgy-ink);
      }
      .mgy-sc-seg-btn.active {
        background: var(--mgy-surface-active);
        color: var(--mgy-ink);
        box-shadow: 0 1px 3px rgba(0, 0, 0, 0.14), inset 0 0 0 1px var(--mgy-line);
      }
      .mgy-sc-skin-grid {
        display: flex;
        flex-wrap: wrap;
        gap: 6px;
        padding: 10px 16px 14px;
      }
      .mgy-sc-skin-chip {
        display: inline-flex;
        align-items: center;
        gap: 6px;
        padding: 5px 10px;
        border-radius: 999px;
        border: 1px solid var(--mgy-line);
        background: transparent;
        color: var(--mgy-ink-2);
        font-size: 11.5px;
        font-weight: 500;
        cursor: pointer;
        transition: border-color 160ms var(--mgy-ease), background-color 160ms var(--mgy-ease), color 160ms var(--mgy-ease), transform 200ms var(--mgy-spring);
      }
      .mgy-sc-skin-chip:hover {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-sc-skin-chip:active {
        transform: scale(0.96);
      }
      .mgy-sc-skin-chip.active {
        border-color: var(--mgy-ink);
        background: var(--mgy-surface-active);
        color: var(--mgy-ink);
        font-weight: 600;
      }
      .mgy-sc-skin-dot {
        width: 11px;
        height: 11px;
        border-radius: 999px;
        border: 1px solid rgba(128, 128, 128, 0.45);
        flex-shrink: 0;
      }
      .mgy-sc-close-btn {
        width: 28px;
        height: 28px;
        border-radius: 8px;
        border: none;
        background: transparent;
        color: var(--mgy-ink-3);
        cursor: pointer;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        transition: background-color 150ms var(--mgy-ease), color 150ms var(--mgy-ease), transform 200ms var(--mgy-spring);
      }
      .mgy-sc-close-btn:hover {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-sc-close-btn:active {
        transform: scale(0.92);
      }
      .mgy-sc-bridge-bar {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 10px;
        padding: 10px 14px;
        margin-bottom: 10px;
        border-radius: 10px;
        border: 1px solid var(--mgy-line-strong);
        background: var(--mgy-surface-card);
        color: var(--mgy-ink);
        font-size: 12.5px;
      }
      .mgy-sc-bridge-btn {
        height: 28px;
        padding: 0 11px;
        border-radius: 7px;
        border: none;
        background: var(--mgy-ink);
        color: var(--mgy-on-ink);
        font-size: 12px;
        font-weight: 600;
        cursor: pointer;
        flex-shrink: 0;
        transition: opacity 150ms var(--mgy-ease), transform 180ms var(--mgy-spring);
      }
      .mgy-sc-bridge-btn:hover { opacity: 0.88; }
      .mgy-sc-bridge-btn:active { transform: scale(0.97); }
      .mgy-sc-skel {
        border-radius: 8px;
        background: var(--mgy-surface-hover);
        animation: mgySkelPulse 1.3s ease-in-out infinite;
      }

      /* Accessible keyboard focus rings & slim scrollbars across all Multigravity overlays */
      #mgy-pt-modal :is(button, select, input, a):focus-visible,
      .mgy-native-popover :is(button, input):focus-visible,
      #mgy-toast-stack button:focus-visible,
      #mgy-desktop-cockpit-btn:focus-visible,
      .mgy-sc-bridge-btn:focus-visible {
        outline: 2px solid var(--mgy-accent);
        outline-offset: 2px;
      }
      .mgy-sc-body, .mgy-sc-sidebar, #mgy-outline-popover [data-ol-list], #mgy-ctx-popover, #mgy-toast-stack {
        scrollbar-width: thin;
        scrollbar-color: rgba(142, 142, 147, 0.36) transparent;
      }
      .mgy-sc-body::-webkit-scrollbar, .mgy-sc-sidebar::-webkit-scrollbar,
      #mgy-outline-popover [data-ol-list]::-webkit-scrollbar, #mgy-ctx-popover::-webkit-scrollbar, #mgy-toast-stack::-webkit-scrollbar {
        width: 6px;
        height: 6px;
      }
      .mgy-sc-body::-webkit-scrollbar-thumb, .mgy-sc-sidebar::-webkit-scrollbar-thumb,
      #mgy-outline-popover [data-ol-list]::-webkit-scrollbar-thumb, #mgy-ctx-popover::-webkit-scrollbar-thumb, #mgy-toast-stack::-webkit-scrollbar-thumb {
        background: rgba(142, 142, 147, 0.34);
        border-radius: 999px;
      }
      .mgy-sc-body::-webkit-scrollbar-thumb:hover, .mgy-sc-sidebar::-webkit-scrollbar-thumb:hover {
        background: rgba(142, 142, 147, 0.56);
      }

      @media (max-width: 720px) {
        #mgy-pt-modal {
          flex-direction: column;
          height: 90vh;
        }
        .mgy-sc-sidebar {
          width: 100%;
          flex: 0 0 auto;
          flex-direction: row;
          overflow-x: auto;
          scrollbar-width: none;
          border-inline-end: none;
          border-bottom: 1px solid var(--mgy-line);
          padding: 8px 10px;
        }
        .mgy-sc-nav-wrap {
          flex-direction: row;
          align-items: center;
        }
        .mgy-sc-nav-indicator {
          display: none;
        }
        .mgy-sc-sidebar::-webkit-scrollbar {
          display: none;
        }
        .mgy-sc-brand, .mgy-sc-nav-group-lbl, .mgy-sc-sidebar-foot {
          display: none;
        }
        .mgy-sc-nav-btn {
          width: auto;
          flex: 0 0 auto;
          white-space: nowrap;
        }
        .mgy-sc-nav-btn.active {
          background: var(--mgy-surface-active);
        }
        .mgy-sc-row {
          flex-wrap: wrap;
        }
      }
      @media (prefers-reduced-motion: reduce) {
        #mgy-pt-backdrop, #mgy-pt-modal, .mgy-native-popover, .mgy-notif-toast, .mgy-sc-skel,
        .mgy-sf-thumb, .mgy-sf-glide-tip, .mgy-sc-nav-indicator, .mgy-switch-thumb,
        .mgy-ico-4dot circle, .mgy-wait-core, .mgy-sc-body > * {
          animation: none !important;
          transition: none !important;
        }
      }

      /* Tactile Stretchy Switch Toggle (Lucian #013/#023 + Bencho liq-toggle discipline) */
      .mgy-switch {
        position: relative;
        width: 38px;
        height: 22px;
        border-radius: 999px;
        background: color-mix(in srgb, var(--mgy-ink) 16%, transparent);
        box-shadow: inset 0 0 0 1px var(--mgy-line);
        border: none;
        cursor: pointer;
        flex: 0 0 auto;
        transition: background-color 240ms var(--mgy-ease), box-shadow 240ms var(--mgy-ease);
        padding: 0;
      }
      .mgy-switch[aria-checked="true"] {
        background: var(--mgy-green);
        box-shadow: inset 0 0 0 1px transparent;
      }
      .mgy-switch:disabled {
        opacity: 0.42;
        cursor: not-allowed;
      }
      .mgy-switch-thumb {
        position: absolute;
        top: 2px;
        inset-inline-start: 2px;
        width: 18px;
        height: 18px;
        border-radius: 999px;
        background: #ffffff;
        box-shadow: 0 1px 3px rgba(0, 0, 0, 0.28), 0 0 0 0.5px rgba(0, 0, 0, 0.05);
        transition: transform 320ms var(--mgy-spring), width 180ms var(--mgy-ease);
        pointer-events: none;
      }
      .mgy-switch:active:not(:disabled) .mgy-switch-thumb {
        width: 22px;
      }
      .mgy-switch[aria-checked="true"] .mgy-switch-thumb {
        transform: translateX(16px);
      }
      .mgy-switch[aria-checked="true"]:active:not(:disabled) .mgy-switch-thumb {
        transform: translateX(12px);
      }
      [dir="rtl"] .mgy-switch[aria-checked="true"] .mgy-switch-thumb {
        transform: translateX(-16px);
      }
      [dir="rtl"] .mgy-switch[aria-checked="true"]:active:not(:disabled) .mgy-switch-thumb {
        transform: translateX(-12px);
      }

      /* Persistent native toast notifications */
      #mgy-toast-stack {
        position: fixed;
        bottom: 4px;
        inset-inline-end: 4px;
        z-index: 99995;
        display: flex;
        flex-direction: column;
        align-items: flex-end;
        gap: 8px;
        padding-block: 12px;
        padding-inline-start: 24px;
        padding-inline-end: 16px;
        max-height: calc(100vh - 56px);
        overflow-y: auto;
        overscroll-behavior: contain;
        pointer-events: none;
      }
      .mgy-notif-clear-bar {
        pointer-events: auto;
        flex-shrink: 0;
        width: 356px;
        max-width: calc(100vw - 36px);
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        padding-block: 5px;
        padding-inline-start: 12px;
        padding-inline-end: 10px;
        border-radius: 10px;
        background: var(--mgy-surface);
        backdrop-filter: blur(12px);
        -webkit-backdrop-filter: blur(12px);
        border: 1px solid var(--mgy-border);
        box-shadow: var(--mgy-shadow);
        font-size: 11.5px;
        color: var(--mgy-ink-2);
      }
      .mgy-notif-clear-btn {
        border: none;
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
        font-size: 11.5px;
        font-weight: 500;
        padding: 3px 9px;
        border-radius: 6px;
        cursor: pointer;
        transition: background-color 120ms ease, color 120ms ease;
      }
      .mgy-notif-clear-btn:hover {
        background: var(--mgy-red-soft);
        color: var(--mgy-red-text);
      }
      .mgy-notif-toast {
        position: relative;
        pointer-events: auto;
        flex-shrink: 0;
        cursor: pointer;
        width: 356px;
        max-width: calc(100vw - 36px);
        padding-block: 11px;
        padding-inline-start: 13px;
        padding-inline-end: 32px;
        border-radius: 12px;
        background: var(--mgy-surface);
        color: var(--mgy-ink);
        border: 1px solid var(--mgy-border);
        box-shadow: var(--mgy-shadow);
        display: flex;
        align-items: flex-start;
        gap: 10px;
        font-size: 12.5px;
        animation: mgyPopIn 160ms cubic-bezier(0.2, 0.8, 0.2, 1);
        transition: border-color 140ms ease, background-color 140ms ease, box-shadow 140ms ease;
      }
      .mgy-notif-toast[data-mgy-copy-toast="1"] {
        width: auto;
        min-width: 180px;
      }
      .mgy-notif-meta {
        display: flex;
        align-items: center;
        gap: 6px;
        flex-wrap: wrap;
        font-size: 11px;
        line-height: 1.3;
      }
      .mgy-notif-status {
        font-weight: 600;
      }
      .mgy-notif-ws-pill {
        display: inline-flex;
        align-items: center;
        max-width: 132px;
        padding: 1px 6px;
        border-radius: 5px;
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink-2);
        font-size: 10.5px;
        font-weight: 500;
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .mgy-notif-steps {
        color: var(--mgy-ink-3);
        font-size: 10.5px;
        font-variant-numeric: tabular-nums;
      }
      .mgy-notif-title {
        font-weight: 600;
        font-size: 13px;
        color: var(--mgy-ink);
        margin-top: 3px;
        line-height: 1.35;
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .mgy-notif-summary {
        color: var(--mgy-ink-2);
        font-size: 12px;
        margin-top: 3px;
        line-height: 1.45;
        display: -webkit-box;
        -webkit-line-clamp: 2;
        -webkit-box-orient: vertical;
        overflow: hidden;
        word-break: break-word;
      }
      .mgy-notif-cta {
        font-size: 11px;
        color: var(--mgy-link);
        margin-top: 5px;
        font-weight: 500;
      }
      .mgy-notif-close {
        position: absolute;
        top: 8px;
        inset-inline-end: 8px;
        width: 22px;
        height: 22px;
        border-radius: 6px;
        border: none;
        background: transparent;
        color: var(--mgy-ink-3);
        display: inline-flex;
        align-items: center;
        justify-content: center;
        cursor: pointer;
        padding: 0;
        transition: background-color 120ms ease, color 120ms ease;
      }
      .mgy-notif-close:hover {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-notif-toast:hover {
        border-color: var(--mgy-accent);
        box-shadow: var(--mgy-shadow), 0 0 0 1px color-mix(in srgb, var(--mgy-accent) 30%, transparent);
      }

      /* Dual-pinned conversation (pinned inside a pinned folder): highlight native pin icon cleanly */
      [data-sidebar-row-folder-id] [data-testid="conversation-pinned-indicator"] {
        color: #f59e0b !important;
        opacity: 0.92;
      }
      :root.light [data-sidebar-row-folder-id] [data-testid="conversation-pinned-indicator"],
      body.light [data-sidebar-row-folder-id] [data-testid="conversation-pinned-indicator"],
      html[style*="color-scheme: light"] [data-sidebar-row-folder-id] [data-testid="conversation-pinned-indicator"],
      [data-theme="light"] [data-sidebar-row-folder-id] [data-testid="conversation-pinned-indicator"] {
        color: #d97706 !important;
      }

      /* Desktop Sidebar Iconographic Status Rail — Official Antigravity 4-Dot Monochrome Language */
      /* Opacity-only animations on SVG circles avoid SVG fill-box layout churn (0.00 layouts/sec). */
      @keyframes mgy4DotOrbit {
        0%, 100% { opacity: 0.24; }
        35% { opacity: 1; }
      }
      @keyframes mgyWaitPulse {
        0%, 100% { opacity: 0.36; }
        50% { opacity: 1; }
      }
      @keyframes mgySfPanelIn {
        from { opacity: 0; transform: translateY(5px); }
        to { opacity: 1; transform: translateY(0); }
      }
      .is-live .mgy-ico-4dot .d1, .mgy-ico-4dot.is-live .d1 { animation: mgy4DotOrbit 1.35s ease-in-out infinite 0s; }
      .is-live .mgy-ico-4dot .d2, .mgy-ico-4dot.is-live .d2 { animation: mgy4DotOrbit 1.35s ease-in-out infinite 0.34s; }
      .is-live .mgy-ico-4dot .d3, .mgy-ico-4dot.is-live .d3 { animation: mgy4DotOrbit 1.35s ease-in-out infinite 0.68s; }
      .is-live .mgy-ico-4dot .d4, .mgy-ico-4dot.is-live .d4 { animation: mgy4DotOrbit 1.35s ease-in-out infinite 1.02s; }
      .is-live .mgy-wait-core, .mgy-ico-wait.is-live .mgy-wait-core {
        animation: mgyWaitPulse 1.9s ease-in-out infinite;
      }

      #mgy-sidebar-status-bar {
        position: relative;
        display: flex;
        flex-direction: column;
        padding: 4px 8px 6px;
        user-select: none;
        flex: 0 0 auto;
        flex-shrink: 0;
        z-index: 4;
      }
      /* Ensure Desktop sidebar scroll list shrinks cleanly between our injected status rail
         and the bottom Quota Dock footer instead of overflowing behind the footer via h-full */
      [data-testid="conversation-list-sidebar"][data-sidebar-scroll-container="true"] {
        flex: 1 1 0% !important;
        min-height: 0 !important;
        height: auto !important;
        box-sizing: border-box !important;
        padding-bottom: 16px !important;
      }
      .mgy-sf-track {
        position: relative;
        display: flex;
        align-items: center;
        width: 100%;
        height: 30px;
        padding: 2.5px;
        border-radius: 9px;
        background: color-mix(in srgb, var(--mgy-ink) 5%, transparent);
        box-shadow: inset 0 0 0 1px var(--mgy-line);
      }
      .mgy-sf-thumb {
        position: absolute;
        top: 2.5px;
        bottom: 2.5px;
        left: 0;
        width: var(--w, 40px);
        border-radius: 6.5px;
        background: var(--mgy-surface-active);
        box-shadow: 0 1px 3px rgba(0, 0, 0, 0.14), inset 0 0 0 1px var(--mgy-line);
        transform: translateX(var(--x, 2.5px));
        opacity: 0;
        pointer-events: none;
        transition: transform 320ms var(--mgy-spring), width 320ms var(--mgy-spring), opacity 160ms var(--mgy-ease);
      }
      .mgy-sf-thumb.is-ready {
        opacity: 1;
      }
      .mgy-sf-btn {
        position: relative;
        z-index: 1;
        flex: 1 1 0;
        min-width: 0;
        height: 100%;
        border: none;
        background: transparent;
        color: var(--mgy-ink-3);
        border-radius: 6.5px;
        padding: 0 3px;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 3px;
        cursor: pointer;
        transition: color 180ms var(--mgy-ease), background-color 160ms var(--mgy-ease), transform 200ms var(--mgy-spring);
      }
      .mgy-sf-btn.has-items {
        color: var(--mgy-ink-2);
      }
      .mgy-sf-btn:hover {
        color: var(--mgy-ink);
      }
      .mgy-sf-btn:hover:not(.active) {
        background: var(--mgy-surface-hover);
      }
      .mgy-sf-btn:active {
        transform: scale(0.93);
      }
      .mgy-sf-btn.active,
      .mgy-sf-btn.has-items.active {
        color: var(--mgy-ink);
      }
      .mgy-sf-btn.sf-waiting.has-items .mgy-wait-core {
        fill: var(--mgy-accent);
      }
      .mgy-sf-btn.sf-running.has-items .mgy-ico-4dot {
        color: var(--mgy-green);
      }
      .mgy-sf-btn.sf-drafts.has-items svg {
        color: var(--mgy-red);
      }
      .mgy-sf-btn .mgy-sf-pin {
        position: absolute;
        top: 4px;
        inset-inline-end: 4px;
        width: 4.5px;
        height: 4.5px;
        border-radius: 999px;
        background: var(--mgy-accent);
        opacity: 0;
        transform: scale(0.4);
        transition: opacity 200ms var(--mgy-ease), transform 260ms var(--mgy-spring);
        pointer-events: none;
      }
      .mgy-sf-btn.sf-running .mgy-sf-pin {
        background: var(--mgy-green);
      }
      .mgy-sf-btn.sf-waiting .mgy-sf-pin {
        background: var(--mgy-accent);
      }
      .mgy-sf-btn.sf-drafts .mgy-sf-pin {
        background: var(--mgy-red);
      }
      .mgy-sf-btn.sf-running.has-items .mgy-sf-pin,
      .mgy-sf-btn.sf-waiting.has-items .mgy-sf-pin,
      .mgy-sf-btn.sf-drafts.has-items .mgy-sf-pin {
        opacity: 1;
        transform: scale(1);
      }
      .mgy-sf-cnt {
        font-size: 10px;
        font-weight: 560;
        font-variant-numeric: tabular-nums;
        line-height: 1;
        opacity: 1;
        transition: opacity 160ms var(--mgy-ease);
      }
      .mgy-sf-cnt:empty {
        display: none;
      }
      .mgy-sf-btn.active .mgy-sf-cnt {
        opacity: 1;
      }

      /* Gliding Liquid Tooltip (Bencho glide-tip pattern) */
      .mgy-sf-glide-tip {
        position: absolute;
        left: 8px;
        top: calc(100% + 1px);
        padding: 4px 8px;
        border-radius: 7px;
        background: var(--mgy-ink);
        color: var(--mgy-on-ink);
        font-size: 11px;
        font-weight: 520;
        line-height: 1.2;
        letter-spacing: -0.01em;
        font-variant-numeric: tabular-nums;
        white-space: nowrap;
        pointer-events: none;
        box-shadow: 0 8px 20px -6px rgba(0, 0, 0, 0.34);
        opacity: 0;
        transform: translate3d(var(--tx, 0px), -3px, 0) scale(0.95);
        transition: transform 220ms var(--mgy-ease), opacity 150ms var(--mgy-ease);
        z-index: 20;
      }
      .mgy-sf-glide-tip.is-visible {
        opacity: 1;
        transform: translate3d(var(--tx, 0px), 0px, 0) scale(1);
      }

      /* Native Sidebar Row Pure Graphic Status Micro-Icons (Zero Colored Text Pills) */
      .mgy-row-badges {
        display: inline-flex;
        align-items: center;
        gap: 5px;
        flex: 0 0 auto;
        margin-inline-end: 2px;
      }
      .mgy-ri {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 15px;
        height: 15px;
        flex: 0 0 auto;
        color: var(--mgy-ink-3);
        transition: color 160ms var(--mgy-ease), opacity 160ms var(--mgy-ease);
      }
      .mgy-ri-waiting {
        color: var(--mgy-orange);
      }
      .mgy-ri-draft {
        color: var(--mgy-ink-3);
        opacity: 0.68;
      }
      [data-testid="conversation-row-sidebar"]:hover .mgy-ri-draft,
      .mgy-sf-item:hover .mgy-ri-draft {
        color: var(--mgy-ink);
        opacity: 1;
      }
      .mgy-ri-error {
        color: var(--mgy-red);
      }
      .mgy-ri-running {
        color: var(--mgy-ink-2);
      }

      /* Native Sidebar Collapsed Project Header Aggregate Unread / Status Indicator */
      .mgy-proj-agg-badge {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 4px;
        flex: 0 0 auto;
        margin-inline-start: 6px;
        border-radius: 999px;
        line-height: 1;
        font-variant-numeric: tabular-nums;
        pointer-events: none;
        user-select: none;
        white-space: nowrap;
      }
      .mgy-proj-agg-badge.is-unread-dot {
        padding: 2px 3px;
        background: transparent;
      }
      .mgy-proj-agg-badge.is-unread-pill {
        padding: 2.5px 6px;
        background: var(--mgy-accent-soft);
        color: var(--mgy-accent);
      }
      .mgy-proj-agg-dot {
        width: 6px;
        height: 6px;
        border-radius: 50%;
        background: var(--mgy-accent);
        flex: 0 0 auto;
      }
      .mgy-proj-agg-count {
        font-size: 10.5px;
        font-weight: 600;
        color: var(--mgy-accent);
        line-height: 1.1;
      }
      .mgy-proj-agg-badge.is-pill-status {
        font-size: 10px;
        font-weight: 700;
        padding: 2px 6px;
        line-height: 1.2;
      }
      .mgy-proj-agg-badge.is-action {
        background: var(--mgy-accent-soft);
        color: var(--mgy-accent);
      }
      .mgy-proj-agg-badge.is-error {
        background: var(--mgy-red-soft);
        color: var(--mgy-red-text);
      }
      .mgy-proj-agg-badge.is-working {
        background: var(--mgy-green-soft);
        color: var(--mgy-green-text);
      }
      .mgy-proj-agg-badge.is-working .mgy-proj-agg-dot {
        width: 5.5px;
        height: 5.5px;
        background: var(--mgy-green);
      }
      .mgy-proj-agg-badge.is-draft {
        background: var(--mgy-orange-soft);
        color: var(--mgy-orange-text);
      }

      /* Filtered Results Panel — Smooth Crossfade Reveal */
      #mgy-sidebar-filtered-view {
        display: none;
        flex-direction: column;
        flex: 1 1 auto;
        min-height: 0;
        overflow-y: auto;
        overscroll-behavior: contain;
        padding: 2px 6px 14px;
        gap: 2px;
      }
      #mgy-sidebar-filtered-view.is-visible {
        display: flex;
        animation: mgySfPanelIn 200ms var(--mgy-ease) both;
      }
      .mgy-sf-subheader {
        display: flex;
        align-items: center;
        justify-content: space-between;
        padding: 3px 6px 6px;
        font-size: 11px;
        font-weight: 500;
        color: var(--mgy-ink-3);
        font-variant-numeric: tabular-nums;
      }
      .mgy-sf-clear-btn {
        border: none;
        background: transparent;
        color: var(--mgy-ink-2);
        font-size: 11px;
        font-weight: 500;
        cursor: pointer;
        padding: 2px 6px;
        border-radius: 5px;
        transition: background-color 140ms var(--mgy-ease), color 140ms var(--mgy-ease);
      }
      .mgy-sf-clear-btn:hover {
        background: var(--mgy-surface-hover);
        color: var(--mgy-ink);
      }
      .mgy-sf-group-hdr {
        display: flex;
        align-items: center;
        gap: 6px;
        padding: 8px 6px 3px;
        font-size: 11px;
        font-weight: 600;
        color: var(--mgy-ink-3);
        user-select: none;
      }
      .mgy-sf-group-cnt {
        font-size: 10px;
        opacity: 0.65;
        font-variant-numeric: tabular-nums;
      }
      .mgy-sf-item {
        position: relative;
        display: flex;
        flex-direction: column;
        gap: 3px;
        padding: 7px 8px;
        border-radius: 8px;
        cursor: pointer;
        border: 1px solid transparent;
        transition: background-color 140ms var(--mgy-ease), border-color 140ms var(--mgy-ease), transform 200ms var(--mgy-spring);
      }
      .mgy-sf-item:hover {
        background: var(--sidebar-muted, var(--mgy-surface-hover));
      }
      .mgy-sf-item:active {
        transform: scale(0.99);
      }
      .mgy-sf-item.is-active {
        background: var(--sidebar-secondary, var(--mgy-surface-active));
        border-color: var(--mgy-line);
      }
      .mgy-sf-item-top {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 6px;
        min-width: 0;
      }
      .mgy-sf-item-title {
        font-size: 12.5px;
        font-weight: 500;
        color: var(--mgy-ink);
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
        min-width: 0;
        flex: 1 1 auto;
      }
      .mgy-sf-item-meta {
        display: flex;
        align-items: center;
        gap: 6px;
        font-size: 10.5px;
        color: var(--mgy-ink-3);
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
        font-variant-numeric: tabular-nums;
      }
      .mgy-sf-draft-preview {
        font-size: 11.5px;
        line-height: 1.42;
        color: var(--mgy-ink-2);
        display: -webkit-box;
        -webkit-line-clamp: 2;
        -webkit-box-orient: vertical;
        overflow: hidden;
        word-break: break-word;
        background: var(--mgy-surface-hover);
        padding: 4px 7px;
        border-radius: 6px;
        margin-top: 1px;
      }
      .mgy-sf-del-btn {
        border: none;
        background: transparent;
        color: var(--mgy-ink-3);
        width: 18px;
        height: 18px;
        border-radius: 5px;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        cursor: pointer;
        opacity: 0;
        flex: 0 0 auto;
        transition: opacity 140ms var(--mgy-ease), background-color 140ms var(--mgy-ease), color 140ms var(--mgy-ease);
      }
      .mgy-sf-item:hover .mgy-sf-del-btn { opacity: 0.85; }
      .mgy-sf-del-btn:hover { background: var(--mgy-red-soft); color: var(--mgy-red); opacity: 1; }
      .mgy-sf-empty {
        padding: 32px 14px;
        text-align: center;
        font-size: 12px;
        color: var(--mgy-ink-3);
        line-height: 1.5;
      }
    `;
    document.head.appendChild(st);
  }

