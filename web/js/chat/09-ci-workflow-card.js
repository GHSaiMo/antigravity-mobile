// ============================================================================
// GitHub Actions CI Live Progress Card Manager (Web PWA)
// ============================================================================
(function () {
  const tr = (zh) => (typeof t === "function" ? t(zh) : zh);

  function escHtml(raw) {
    return String(raw == null ? "" : raw)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function safeExternalUrl(raw) {
    const s = String(raw || "").trim();
    if (!s) return "";
    try {
      const u = new URL(s);
      if (u.protocol === "https:" || u.protocol === "http:") return u.href;
    } catch (_) {}
    return "";
  }

  function isActiveStatus(status) {
    const s = String(status || "").toLowerCase();
    return s === "queued" || s === "in_progress" || s === "waiting" || s === "requested" || s === "pending";
  }

  function formatElapsedMs(ms) {
    const totalSec = Math.max(0, Math.floor(ms / 1000));
    if (totalSec < 60) {
      return tr("{n} 秒").replace("{n}", String(totalSec));
    }
    const mins = Math.floor(totalSec / 60);
    const secs = totalSec % 60;
    if (mins < 60) {
      return secs > 0
        ? tr("{m} 分 {s} 秒").replace("{m}", String(mins)).replace("{s}", String(secs))
        : tr("{m} 分").replace("{m}", String(mins));
    }
    const hrs = Math.floor(mins / 60);
    const remM = mins % 60;
    return tr("{h} 小时 {m} 分").replace("{h}", String(hrs)).replace("{m}", String(remM));
  }

  function formatShortStepDur(startedAt, completedAt, status) {
    if (String(status || "").toLowerCase() === "in_progress") {
      return tr("运行中");
    }
    const s = Date.parse(startedAt || "");
    const e = Date.parse(completedAt || "");
    if (!Number.isFinite(s) || !Number.isFinite(e) || e < s) return "";
    const sec = Math.max(0, Math.round((e - s) / 1000));
    if (sec < 60) return tr("{n} 秒").replace("{n}", String(sec));
    const m = Math.floor(sec / 60);
    const rem = sec % 60;
    return rem > 0
      ? tr("{m} 分 {s} 秒").replace("{m}", String(m)).replace("{s}", String(rem))
      : tr("{m} 分").replace("{m}", String(m));
  }

  function computeJobElapsed(job, run) {
    const startRaw = job?.startedAt || run?.startedAt || "";
    const s = Date.parse(startRaw);
    if (!Number.isFinite(s)) return "";
    if (isActiveStatus(job?.status || run?.status)) {
      return formatElapsedMs(Date.now() - s);
    }
    const endRaw = job?.completedAt || run?.updatedAt || "";
    const e = Date.parse(endRaw);
    if (Number.isFinite(e) && e >= s) {
      return formatElapsedMs(e - s);
    }
    return formatElapsedMs(Date.now() - s);
  }

  function runKey(run) {
    return `${(run.host || "github.com").toLowerCase()}/${(run.owner || "").toLowerCase()}/${(run.repo || "").toLowerCase()}#${run.runId}`;
  }

  const state = {
    cascadeId: "",
    runs: [],
    expandedKeys: new Set(),
    selectedJobByKey: new Map(),
    hiddenKeys: new Set(),
    refreshingKeys: new Set(),
    firstSeenAnchorByKey: new Map(),
    openMenuKey: "",
    timerId: null,
    reqSeq: 0,
  };

  function statusGlyphSvg(status, conclusion, size = 19) {
    const st = String(status || "").toLowerCase();
    const conc = String(conclusion || "").toLowerCase();
    if (st === "in_progress") {
      return `<svg class="ci-spinner-svg" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" aria-hidden="true">
        <circle cx="12" cy="12" r="9.2" stroke="rgba(234,88,12,0.22)" stroke-width="2.6"/>
        <path d="M12 2.8a9.2 9.2 0 1 1-7.8 4.3" stroke="#ea580c" stroke-width="2.6" stroke-linecap="round"/>
      </svg>`;
    }
    if (st === "queued" || st === "waiting") {
      return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" aria-hidden="true">
        <circle cx="12" cy="12" r="9" stroke="#d97706" stroke-width="2.3" stroke-dasharray="4 3"/>
      </svg>`;
    }
    if (conc === "success") {
      return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" aria-hidden="true">
        <circle cx="12" cy="12" r="10" fill="#16a34a"/>
        <path d="M7.5 12.4l3 3 6-6.2" stroke="#ffffff" stroke-width="2.3" stroke-linecap="round" stroke-linejoin="round"/>
      </svg>`;
    }
    if (conc === "failure" || conc === "timed_out") {
      return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" aria-hidden="true">
        <circle cx="12" cy="12" r="10" fill="#dc2626"/>
        <path d="M8.8 8.8l6.4 6.4M15.2 8.8l-6.4 6.4" stroke="#ffffff" stroke-width="2.3" stroke-linecap="round"/>
      </svg>`;
    }
    return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <circle cx="12" cy="12" r="10" fill="#94a3b8"/>
      <path d="M8 12h8" stroke="#ffffff" stroke-width="2.3" stroke-linecap="round"/>
    </svg>`;
  }

  function localizedJobStatus(job) {
    const st = String(job?.status || "").toLowerCase();
    const conc = String(job?.conclusion || "").toLowerCase();
    if (st === "in_progress") return { text: tr("运行中"), cls: "" };
    if (st === "queued" || st === "waiting") return { text: tr("排队中"), cls: "" };
    if (conc === "success") return { text: tr("已通过"), cls: "ci-status-text-success" };
    if (conc === "failure" || conc === "timed_out") return { text: tr("失败"), cls: "ci-status-text-failure" };
    if (conc === "cancelled") return { text: tr("已取消"), cls: "" };
    return { text: tr("已结束"), cls: "" };
  }

  function renderCardHtml(run) {
    const key = runKey(run);
    const jobs = Array.isArray(run.jobs) ? run.jobs : [];
    let selIdx = state.selectedJobByKey.has(key) ? state.selectedJobByKey.get(key) : (run.primaryJobIndex || 0);
    if (selIdx < 0 || selIdx >= jobs.length) selIdx = 0;
    const job = jobs[selIdx] || null;
    const expanded = state.expandedKeys.has(key);
    const menuOpen = state.openMenuKey === key;
    const refreshing = state.refreshingKeys.has(key);
    const terminal = !isActiveStatus(run.status);
    const conc = String(run.conclusion || "").toLowerCase();
    const isFailed = terminal && (conc === "failure" || conc === "timed_out");
    const safeUrl = safeExternalUrl(run.url);

    // Segmented step bar
    let segmentsHtml = "";
    const steps = job && Array.isArray(job.steps) ? job.steps : [];
    if (steps.length > 0) {
      const capped = steps.length > 28 ? steps.slice(0, 28) : steps;
      segmentsHtml = `<div class="ci-progress-segments">${capped.map((s) => {
        const st = String(s.status || "").toLowerCase();
        const sc = String(s.conclusion || "").toLowerCase();
        let cls = "";
        if (st === "in_progress") cls = "is-running";
        else if (st === "completed") {
          if (sc === "success") cls = "is-success";
          else if (sc === "failure" || sc === "timed_out") cls = "is-failure";
          else cls = "is-skipped";
        }
        return `<span class="ci-segment ${cls}" title="${escHtml(s.name || "")}"></span>`;
      }).join("")}</div>`;
    }

    // Summary row
    let summaryHtml = "";
    if (job) {
      const stInfo = localizedJobStatus(job);
      const elapsed = computeJobElapsed(job, run);
      const stepCountLabel = tr("已结束 {done}/{total} 个步骤")
        .replace("{done}", String(job.completedSteps || 0))
        .replace("{total}", String(job.totalSteps || steps.length || 0));
      const curStep = (job.currentStep || "").trim();
      const leftParts = [
        escHtml(job.name || ""),
        `<span class="${stInfo.cls}">${escHtml(stInfo.text)}</span>`,
      ];
      if (curStep) leftParts.push(escHtml(curStep));

      summaryHtml = `<div class="ci-summary-row">
        <div class="ci-summary-left">${leftParts.join(" · ")}</div>
        <button type="button" class="ci-expand-btn" data-ci-action="toggle-expand" data-ci-key="${escHtml(key)}">
          <span class="ci-elapsed-wrap" data-ci-start="${escHtml(job.startedAt || run.startedAt || "")}" data-ci-end="${escHtml(isActiveStatus(job.status || run.status) ? "" : (job.completedAt || run.updatedAt || ""))}" data-ci-prefix="${escHtml(stepCountLabel)}">${escHtml(elapsed ? `${stepCountLabel} · ${elapsed}` : stepCountLabel)}</span>
          <svg class="ci-chevron ${expanded ? "is-open" : ""}" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M6 9l6 6 6-6"/></svg>
        </button>
      </div>`;
    }

    // Expanded drawer
    let drawerHtml = "";
    if (expanded && job) {
      const jobsStrip = jobs.length > 1
        ? `<div class="ci-jobs-strip">${jobs.map((j, idx) => {
            const jst = String(j.status || "").toLowerCase();
            const jc = String(j.conclusion || "").toLowerCase();
            let dotCls = "is-queued";
            if (jst === "in_progress") dotCls = "is-running";
            else if (jst === "completed" && jc === "success") dotCls = "is-success";
            else if (jst === "completed" && (jc === "failure" || jc === "timed_out")) dotCls = "is-failure";
            return `<button type="button" class="ci-job-pill ${idx === selIdx ? "is-selected" : ""}" data-ci-action="select-job" data-ci-key="${escHtml(key)}" data-ci-job-idx="${idx}">
              <span class="ci-job-dot ${dotCls}"></span>
              <span>${escHtml(j.name || "")}</span>
              <span>${Number(j.completedSteps || 0)}/${Number(j.totalSteps || 0)}</span>
            </button>`;
          }).join("")}</div>`
        : "";

      const stepsHtml = steps.length > 0
        ? `<div class="ci-steps-list">${steps.map((s) => {
            const sst = String(s.status || "").toLowerCase();
            const scc = String(s.conclusion || "").toLowerCase();
            let rowCls = "is-queued";
            if (sst === "in_progress") rowCls = "is-running";
            else if (sst === "completed" && (scc === "failure" || scc === "timed_out")) rowCls = "is-failure";
            else if (sst === "completed") rowCls = "is-done";
            const dur = formatShortStepDur(s.startedAt, s.completedAt, sst);
            return `<div class="ci-step-row ${rowCls}">
              <span class="ci-step-icon">${statusGlyphSvg(sst, scc, 13)}</span>
              <span class="ci-step-name">${escHtml(s.name || "")}</span>
              ${dur ? `<span class="ci-step-dur">${escHtml(dur)}</span>` : ""}
            </div>`;
          }).join("")}</div>`
        : "";

      drawerHtml = `<div class="ci-drawer">${jobsStrip}${stepsHtml}</div>`;
    }

    // Gear popover menu
    const menuHtml = menuOpen
      ? `<div class="ci-gear-menu" role="menu">
          <button type="button" class="ci-gear-menu-item" data-ci-action="toggle-auto-watch" data-ci-key="${escHtml(key)}">
            <span>${escHtml(tr("本仓库新 CI 自动通知"))}</span>
            <span>${run.autoWatchRepo ? "✓" : ""}</span>
          </button>
          ${safeUrl ? `<a class="ci-gear-menu-item" href="${escHtml(safeUrl)}" target="_blank" rel="noopener noreferrer" style="text-decoration:none;"><span>${escHtml(tr("在 GitHub 打开"))}</span><span>↗</span></a>` : ""}
          <div class="ci-gear-menu-sep"></div>
          <button type="button" class="ci-gear-menu-item" data-ci-action="hide-card" data-ci-key="${escHtml(key)}">
            <span>${escHtml(tr("隐藏此卡片"))}</span>
          </button>
        </div>`
      : "";

    // Bottom CTA button
    let ctaHtml = "";
    if (terminal) {
      const label = isFailed ? tr("查看失败日志") : tr("查看详情");
      const cls = isFailed ? "ci-cta-btn is-failed" : "ci-cta-btn is-completed";
      ctaHtml = safeUrl
        ? `<a class="${cls}" href="${escHtml(safeUrl)}" target="_blank" rel="noopener noreferrer">${escHtml(label)} ↗</a>`
        : `<span class="${cls}">${escHtml(label)}</span>`;
    } else {
      const watching = Boolean(run.watching);
      const bellIcon = `<svg width="14" height="14" viewBox="0 0 24 24" fill="${watching ? "currentColor" : "none"}" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round"><path d="M18 8a6 6 0 0 0-12 0c0 7-3 9-3 9h18s-3-2-3-9"/><path d="M13.73 21a2 2 0 0 1-3.46 0"/></svg>`;
      ctaHtml = `<button type="button" class="ci-cta-btn ${watching ? "is-watching" : ""}" data-ci-action="toggle-watch" data-ci-key="${escHtml(key)}">${bellIcon}<span>${escHtml(watching ? tr("已开启通知") : tr("开启通知"))}</span></button>`;
    }

    const jobsBadge = Number(run.totalJobs) > 1
      ? `<span class="ci-jobs-count-pill">${Number(run.completedJobs || 0)}/${Number(run.totalJobs)}</span>`
      : "";

    return `<div class="ci-card" data-ci-key="${escHtml(key)}">
      <div class="ci-card-header">
        <span class="ci-status-glyph">${statusGlyphSvg(run.status, run.conclusion, 19)}</span>
        <div class="ci-header-text">
          <div class="ci-title-row">
            <span class="ci-workflow-title">${escHtml(run.workflowName || "GitHub Actions")}</span>
            ${safeUrl ? `<a class="ci-ext-link" href="${escHtml(safeUrl)}" target="_blank" rel="noopener noreferrer" title="GitHub Actions" aria-label="GitHub Actions"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/><polyline points="15 3 21 3 21 9"/><line x1="10" y1="14" x2="21" y2="3"/></svg></a>` : ""}
          </div>
          <div class="ci-subtitle-row">
            <span class="ci-repo-slug">${escHtml(`${run.owner || ""}/${run.repo || ""}`)}</span>
            <span>·</span>
            <span class="ci-branch-name">${escHtml(run.headBranch || "")}</span>
            ${jobsBadge}
          </div>
        </div>
        <div class="ci-gear-wrap">
          <button type="button" class="ci-gear-btn" data-ci-action="toggle-menu" data-ci-key="${escHtml(key)}" aria-label="${escHtml(tr("CI 设置"))}">
            <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>
          </button>
          ${menuHtml}
        </div>
      </div>
      ${segmentsHtml}
      ${summaryHtml}
      ${drawerHtml}
      <div class="ci-action-row">
        <button type="button" class="ci-refresh-btn ${refreshing ? "is-spinning" : ""}" data-ci-action="refresh" data-ci-key="${escHtml(key)}" title="${escHtml(tr("刷新"))}" aria-label="${escHtml(tr("刷新"))}">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="23 4 23 10 17 10"/><polyline points="1 20 1 14 7 14"/><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15"/></svg>
        </button>
        ${ctaHtml}
      </div>
    </div>`;
  }

  function isCascadeMismatch() {
    if (typeof activeCascadeId === "undefined") return false;
    const activeCid = typeof activeCascadeId === "string" ? activeCascadeId : "";
    return Boolean(state.cascadeId && state.cascadeId !== activeCid);
  }

  function ensureLiveTimer() {
    const hasRunning = !isCascadeMismatch() && state.runs.some((r) => isActiveStatus(r.status));
    if (hasRunning && !state.timerId) {
      state.timerId = setInterval(() => {
        if (typeof document !== "undefined" && document.visibilityState === "hidden") return;
        if (isCascadeMismatch() || !state.runs.some((r) => isActiveStatus(r.status))) {
          clearInterval(state.timerId);
          state.timerId = null;
          return;
        }
        const streamEl = document.getElementById("messages-stream");
        if (!streamEl) return;
        streamEl.querySelectorAll(".ci-elapsed-wrap[data-ci-start]").forEach((el) => {
          const endRaw = el.getAttribute("data-ci-end");
          if (endRaw) return;
          const startRaw = el.getAttribute("data-ci-start");
          const s = Date.parse(startRaw || "");
          if (!Number.isFinite(s)) return;
          const prefix = el.getAttribute("data-ci-prefix") || "";
          const elapsed = formatElapsedMs(Date.now() - s);
          el.textContent = elapsed ? `${prefix} · ${elapsed}` : prefix;
        });
      }, 1000);
    } else if (!hasRunning && state.timerId) {
      clearInterval(state.timerId);
      state.timerId = null;
    }
  }

  function findRunByKey(key) {
    return state.runs.find((r) => runKey(r) === key) || null;
  }

  async function refreshRun(key) {
    const run = findRunByKey(key);
    if (!run || state.refreshingKeys.has(key)) return;
    const reqCid = state.cascadeId;
    const reqSeq = state.reqSeq;
    state.refreshingKeys.add(key);
    mountInStream();
    try {
      const res = await fetch("/gateway/github/actions/runs", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          cascadeId: reqCid || "",
          urls: run.url ? [run.url] : [],
          refresh: true,
        }),
      });
      if (reqSeq !== state.reqSeq || reqCid !== state.cascadeId || isCascadeMismatch()) return;
      if (res.ok) {
        const data = await res.json();
        if (reqSeq !== state.reqSeq || reqCid !== state.cascadeId || isCascadeMismatch()) return;
        if (Array.isArray(data.runs)) {
          state.runs = data.runs;
        }
      }
    } catch (_) {
    } finally {
      if (reqSeq === state.reqSeq && reqCid === state.cascadeId) {
        state.refreshingKeys.delete(key);
        if (!isCascadeMismatch()) {
          mountInStream();
          ensureLiveTimer();
        }
      }
    }
  }

  async function toggleWatch(key, toggleAutoRepo) {
    const run = findRunByKey(key);
    if (!run) return;
    const reqCid = state.cascadeId;
    const reqSeq = state.reqSeq;
    const payload = {
      host: run.host || "github.com",
      owner: run.owner,
      repo: run.repo,
      runId: run.runId,
      cascadeId: reqCid || "",
    };
    if (toggleAutoRepo) {
      payload.autoWatchRepo = !run.autoWatchRepo;
    } else {
      payload.enabled = !run.watching;
    }
    try {
      const res = await fetch("/gateway/github/actions/watch", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });
      if (reqSeq !== state.reqSeq || reqCid !== state.cascadeId || isCascadeMismatch()) return;
      if (res.ok) {
        const data = await res.json();
        if (reqSeq !== state.reqSeq || reqCid !== state.cascadeId || isCascadeMismatch()) return;
        if (typeof data.watching === "boolean") run.watching = data.watching;
        if (typeof data.autoWatchRepo === "boolean") run.autoWatchRepo = data.autoWatchRepo;
        state.openMenuKey = "";
        mountInStream();
      }
    } catch (_) {}
  }

  function bindEvents(container) {
    if (!container || container.__ciEventsBound) return;
    container.__ciEventsBound = true;
    container.addEventListener("click", (ev) => {
      const btn = ev.target.closest("[data-ci-action]");
      if (!btn) return;
      const action = btn.getAttribute("data-ci-action");
      const key = btn.getAttribute("data-ci-key") || "";
      if (!key) return;
      if (action === "toggle-expand") {
        if (state.expandedKeys.has(key)) state.expandedKeys.delete(key);
        else state.expandedKeys.add(key);
        mountInStream();
      } else if (action === "select-job") {
        const idx = Number(btn.getAttribute("data-ci-job-idx"));
        if (Number.isFinite(idx)) {
          state.selectedJobByKey.set(key, idx);
          mountInStream();
        }
      } else if (action === "toggle-menu") {
        ev.stopPropagation();
        state.openMenuKey = state.openMenuKey === key ? "" : key;
        mountInStream();
      } else if (action === "refresh") {
        refreshRun(key);
      } else if (action === "toggle-watch") {
        toggleWatch(key, false);
      } else if (action === "toggle-auto-watch") {
        toggleWatch(key, true);
      } else if (action === "hide-card") {
        state.hiddenKeys.add(key);
        state.openMenuKey = "";
        mountInStream();
      }
    });
  }

  function compareRunsChronologically(a, b) {
    const ta = Date.parse(a?.startedAt || a?.updatedAt || "");
    const tb = Date.parse(b?.startedAt || b?.updatedAt || "");
    if (Number.isFinite(ta) && Number.isFinite(tb) && ta !== tb) {
      return ta - tb;
    }
    return Number(a?.runId || 0) - Number(b?.runId || 0);
  }

  function buildRunsRenderSig(runs) {
    const activeLang = (typeof I18n !== "undefined" && typeof I18n.getLang === "function")
      ? I18n.getLang()
      : (typeof document !== "undefined" ? (document.documentElement?.getAttribute("data-lang") || document.documentElement?.lang || "") : "");
    return activeLang + "::" + runs.map((r) => {
      const key = runKey(r);
      const selIdx = state.selectedJobByKey.has(key) ? state.selectedJobByKey.get(key) : (r.primaryJobIndex || 0);
      const jobsSig = Array.isArray(r.jobs)
        ? r.jobs.map((j) => `${j.id}:${j.status}:${j.conclusion || ""}:${j.completedSteps || 0}/${j.totalSteps || 0}:${j.currentStep || ""}`).join(",")
        : "";
      return [
        key,
        r.status || "",
        r.conclusion || "",
        r.updatedAt || "",
        r.completedJobs || 0,
        r.totalJobs || 0,
        r.watching ? 1 : 0,
        r.autoWatchRepo ? 1 : 0,
        selIdx,
        state.expandedKeys.has(key) ? 1 : 0,
        state.openMenuKey === key ? 1 : 0,
        state.refreshingKeys.has(key) ? 1 : 0,
        jobsSig,
      ].join("|");
    }).join("||");
  }

  function syncContainerRuns(container, runs) {
    bindEvents(container);
    const sig = buildRunsRenderSig(runs);
    if (container.getAttribute("data-ci-sig") === sig) {
      return;
    }
    container.setAttribute("data-ci-sig", sig);
    container.innerHTML = runs.map(renderCardHtml).join("");
    // Center selected job pill smoothly when expanded
    container.querySelectorAll(".ci-jobs-strip .ci-job-pill.is-selected").forEach((pill) => {
      if (typeof pill.scrollIntoView === "function") {
        try { pill.scrollIntoView({ inline: "center", block: "nearest" }); } catch (_) {}
      }
    });
  }

  function removeAllCIContainers(streamEl) {
    if (!streamEl) return;
    const legacy = document.getElementById("mgy-ci-runs-container");
    if (legacy) legacy.remove();
    const leading = document.getElementById("mgy-ci-runs-leading");
    if (leading) leading.remove();
    streamEl.querySelectorAll(":scope > .message-row").forEach((row) => {
      const inline = row.querySelector(":scope > .ci-runs-inline");
      if (inline) inline.remove();
      row.classList.remove("has-ci-inline", "has-ci-menu-open");
    });
  }

  function mountInStream(streamElOverride) {
    const streamEl = streamElOverride || document.getElementById("messages-stream");
    if (!streamEl) return;
    if (isCascadeMismatch()) {
      removeAllCIContainers(streamEl);
      ensureLiveTimer();
      return;
    }
    const visibleRuns = state.runs.filter((r) => !state.hiddenKeys.has(runKey(r)));
    if (visibleRuns.length === 0) {
      removeAllCIContainers(streamEl);
      return;
    }

    const rows = Array.from(streamEl.children).filter(
      (el) => el.classList && el.classList.contains("message-row") && el.id !== "agent-thinking-indicator"
    );

    // Fallback when no message rows exist yet (e.g., empty/loading stream).
    if (rows.length === 0) {
      const leading = document.getElementById("mgy-ci-runs-leading");
      if (leading) leading.remove();
      let container = document.getElementById("mgy-ci-runs-container");
      if (!container) {
        container = document.createElement("div");
        container.id = "mgy-ci-runs-container";
        container.className = "ci-runs-section";
      }
      const sorted = [...visibleRuns].sort(compareRunsChronologically);
      syncContainerRuns(container, sorted);
      const indicator = document.getElementById("agent-thinking-indicator");
      if (indicator && indicator.parentNode === streamEl) {
        streamEl.insertBefore(container, indicator);
      } else if (container.parentNode !== streamEl || streamEl.lastElementChild !== container) {
        streamEl.appendChild(container);
      }
      return;
    }

    const legacy = document.getElementById("mgy-ci-runs-container");
    if (legacy) legacy.remove();

    const hasMore = Boolean(streamEl.querySelector(":scope > #load-earlier-steps-banner"));
    const rowById = new Map();
    const rowSteps = [];
    const rowTimes = [];
    let firstLoadedStep = Infinity;
    let hasAnyRowTime = false;

    for (let i = 0; i < rows.length; i++) {
      const row = rows[i];
      if (row.id) rowById.set(row.id, row);
      const rawStep = row.getAttribute("data-step-index");
      const stepNum = rawStep !== null && rawStep !== "" && Number.isFinite(Number(rawStep)) ? Number(rawStep) : null;
      rowSteps.push(stepNum);
      if (stepNum !== null && stepNum < firstLoadedStep) firstLoadedStep = stepNum;
      const rawTs = row.getAttribute("data-ts");
      const tsMs = rawTs ? Date.parse(rawTs) : NaN;
      if (Number.isFinite(tsMs)) {
        rowTimes.push(tsMs);
        hasAnyRowTime = true;
      } else {
        rowTimes.push(NaN);
      }
    }
    if (!Number.isFinite(firstLoadedStep)) firstLoadedStep = 0;

    const resolveRowByStep = (targetStep) => {
      let fallback = null;
      for (let i = 0; i < rows.length; i++) {
        const rs = rowSteps[i];
        if (rs === null) continue;
        if (rs === targetStep) return rows[i];
        if (rs < targetStep) fallback = rows[i];
      }
      return fallback;
    };

    const leadingRuns = [];
    const byRowId = new Map();
    const pushToRow = (row, run) => {
      if (!row || !row.id) return;
      if (!byRowId.has(row.id)) byRowId.set(row.id, []);
      byRowId.get(row.id).push(run);
    };

    for (const run of visibleRuns) {
      const key = runKey(run);
      const anchorId = String(run.anchorMessageId || "").trim();
      if (anchorId) {
        if (rowById.has(anchorId)) {
          pushToRow(rowById.get(anchorId), run);
          continue;
        }
        if (anchorId.startsWith("step-")) {
          const parsedStep = Number(anchorId.slice(5));
          if (Number.isFinite(parsedStep)) {
            if (parsedStep >= firstLoadedStep) {
              const matched = resolveRowByStep(parsedStep);
              if (matched) {
                pushToRow(matched, run);
                continue;
              }
            } else {
              if (!hasMore || isActiveStatus(run.status)) leadingRuns.push(run);
              continue;
            }
          }
        }
      }

      if (run.anchorStepIndex !== undefined && run.anchorStepIndex !== null && Number.isFinite(Number(run.anchorStepIndex))) {
        const anchorStep = Number(run.anchorStepIndex);
        if (anchorStep >= firstLoadedStep) {
          const matched = resolveRowByStep(anchorStep);
          if (matched) {
            pushToRow(matched, run);
            continue;
          }
        } else {
          if (!hasMore || isActiveStatus(run.status)) leadingRuns.push(run);
          continue;
        }
      }

      const runMs = Date.parse(run.startedAt || run.updatedAt || "");
      if (hasAnyRowTime && Number.isFinite(runMs)) {
        let matched = null;
        for (let i = 0; i < rows.length; i++) {
          if (Number.isFinite(rowTimes[i]) && rowTimes[i] <= runMs) {
            matched = rows[i];
          }
        }
        if (matched) {
          pushToRow(matched, run);
          continue;
        }
        if (!hasMore || isActiveStatus(run.status)) {
          leadingRuns.push(run);
        }
        continue;
      }

      // Sticky first-seen fallback when neither anchor nor timestamps are available.
      const stickyId = state.firstSeenAnchorByKey.get(key);
      if (stickyId && rowById.has(stickyId)) {
        pushToRow(rowById.get(stickyId), run);
      } else {
        const lastRow = rows[rows.length - 1];
        if (lastRow && lastRow.id) {
          state.firstSeenAnchorByKey.set(key, lastRow.id);
          pushToRow(lastRow, run);
        }
      }
    }

    // Leading CI runs (chronologically before the first loaded message).
    let leadingEl = document.getElementById("mgy-ci-runs-leading");
    if (leadingRuns.length > 0) {
      leadingRuns.sort(compareRunsChronologically);
      if (!leadingEl) {
        leadingEl = document.createElement("div");
        leadingEl.id = "mgy-ci-runs-leading";
        leadingEl.className = "ci-runs-section";
      }
      syncContainerRuns(leadingEl, leadingRuns);
      const firstRow = rows[0];
      if (leadingEl.parentNode !== streamEl || leadingEl.nextElementSibling !== firstRow) {
        streamEl.insertBefore(leadingEl, firstRow);
      }
    } else if (leadingEl) {
      leadingEl.remove();
    }

    // Inline CI runs anchored inside each message row.
    for (const row of rows) {
      const attached = byRowId.get(row.id) || [];
      let inline = row.querySelector(":scope > .ci-runs-inline");
      if (attached.length === 0) {
        if (inline) inline.remove();
        row.classList.remove("has-ci-inline", "has-ci-menu-open");
        continue;
      }
      attached.sort(compareRunsChronologically);
      if (!inline) {
        inline = document.createElement("div");
        inline.className = "ci-runs-section ci-runs-inline";
        const btwCards = row.querySelector(":scope > .btw-inline-cards");
        if (btwCards) row.insertBefore(inline, btwCards);
        else row.appendChild(inline);
      }
      row.classList.add("has-ci-inline");
      const hasOpenMenu = attached.some((r) => runKey(r) === state.openMenuKey);
      row.classList.toggle("has-ci-menu-open", hasOpenMenu);
      syncContainerRuns(inline, attached);
    }
  }

  function syncFromServer(cascadeId, ciRuns) {
    const cid = String(cascadeId || "");
    if (cid !== state.cascadeId) {
      state.reqSeq++;
      state.cascadeId = cid;
      state.openMenuKey = "";
      state.refreshingKeys.clear();
      state.firstSeenAnchorByKey.clear();
    }
    if (Array.isArray(ciRuns)) {
      state.runs = ciRuns;
    } else if (ciRuns === null) {
      state.runs = [];
    } else {
      return;
    }
    mountInStream();
    ensureLiveTimer();
  }

  document.addEventListener("click", (ev) => {
    if (state.openMenuKey && !ev.target.closest?.(".ci-gear-wrap")) {
      state.openMenuKey = "";
      mountInStream();
    }
  });

  if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
    window.addEventListener("mgy:languagechange", () => {
      if (state.runs.length > 0) {
        mountInStream();
      }
    });
  }

  window.CIRunsManager = {
    syncFromServer,
    mountInStream,
    reset() {
      state.reqSeq++;
      state.cascadeId = "";
      state.runs = [];
      state.openMenuKey = "";
      state.refreshingKeys.clear();
      state.firstSeenAnchorByKey.clear();
      ensureLiveTimer();
      removeAllCIContainers(document.getElementById("messages-stream"));
    },
  };
})();
