  // ---- Feature 1: Native Titlebar Turn Navigator + Dropdown Outline ----

  let boundViewport = null;
  let boundViewportCleanup = null;
  let vpScrollRaf = false;

  function ensureScrollListener() {
    const vp = findChatScrollViewport();
    if (vp && vp !== boundViewport) {
      if (typeof boundViewportCleanup === "function") {
        try { boundViewportCleanup(); } catch (_) {}
        boundViewportCleanup = null;
      }
      boundViewport = vp;
      const clearManualNav = () => {
        sessionState.manualNavTurn = 0;
        sessionState.manualNavUntil = 0;
      };
      const onScroll = () => {
        if (vpScrollRaf) return;
        vpScrollRaf = true;
        requestAnimationFrame(() => {
          vpScrollRaf = false;
          updateVisibleTurnFromDOM();
          renderTitlebarTurnNav();
        });
      };
      vp.addEventListener("wheel", clearManualNav, { passive: true });
      vp.addEventListener("touchmove", clearManualNav, { passive: true });
      vp.addEventListener("pointerdown", clearManualNav, { passive: true });
      vp.addEventListener("scroll", onScroll, { passive: true });
      boundViewportCleanup = () => {
        vp.removeEventListener("wheel", clearManualNav);
        vp.removeEventListener("touchmove", clearManualNav);
        vp.removeEventListener("pointerdown", clearManualNav);
        vp.removeEventListener("scroll", onScroll);
      };
    }
  }

  function findTitlebarActionRow() {
    const host = findChatOverlayHost();
    if (host) {
      let anc = host.parentElement;
      while (anc && anc !== document.body) {
        const tb = anc.querySelector('[data-testid="pane-titlebar-toolbar"]');
        if (tb) {
          return tb.querySelector("div.flex.items-center") || tb;
        }
        anc = anc.parentElement;
      }
    }
    const tb = document.querySelector('[data-testid="pane-titlebar-toolbar"]');
    return tb ? (tb.querySelector("div.flex.items-center") || tb) : null;
  }

  function renderTitlebarTurnNav() {
    ensureStyles();
    ensureScrollListener();

    // Clean up any legacy overlay elements if present
    const legacyHud = document.getElementById("mgy-chat-top-hud");
    if (legacyHud) legacyHud.remove();
    const legacyStep = document.getElementById("mgy-jump-stepper");
    if (legacyStep) legacyStep.remove();

    const row = findTitlebarActionRow();
    if (!row) return;

    let group = document.getElementById("mgy-titlebar-turn-group");
    if (!group) {
      group = document.createElement("div");
      group.id = "mgy-titlebar-turn-group";
      group.setAttribute("data-mgy-ai-ui", "1");

      const prevBtn = document.createElement("button");
      prevBtn.type = "button";
      prevBtn.id = "mgy-tb-prev";
      prevBtn.className = "mgy-tb-btn icon-only";
      prevBtn.title = T.prevTurn;
      prevBtn.innerHTML = ICONS.up;
      prevBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        if (sessionState.currentTurnIdx > 1) jumpToTurn(sessionState.currentTurnIdx - 1);
        else jumpToTop();
      });

      const outlineBtn = document.createElement("button");
      outlineBtn.type = "button";
      outlineBtn.id = "mgy-tb-outline";
      outlineBtn.className = "mgy-tb-btn";
      outlineBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        sessionState.outlineOpen = !sessionState.outlineOpen;
        if (sessionState.outlineOpen) {
          sessionState.outlineSnapBottom = true;
          sessionState.ctxPopoverOpen = false;
          fetchActiveSessionMeta(true);
          maybeFetchChapters();
        }
        renderTitlebarTurnNav();
        renderOutlinePopover();
        renderContextPopover();
      });

      const nextBtn = document.createElement("button");
      nextBtn.type = "button";
      nextBtn.id = "mgy-tb-next";
      nextBtn.className = "mgy-tb-btn icon-only";
      nextBtn.title = T.nextTurn;
      nextBtn.innerHTML = ICONS.down;
      nextBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        if (sessionState.currentTurnIdx < sessionState.totalTurns) jumpToTurn(sessionState.currentTurnIdx + 1);
        else jumpToBottom();
      });

      const sep = document.createElement("span");
      sep.className = "mgy-tb-sep";

      group.appendChild(prevBtn);
      group.appendChild(outlineBtn);
      group.appendChild(nextBtn);
      group.appendChild(sep);
    }

    if (group.parentElement !== row || row.firstElementChild !== group) {
      row.insertBefore(group, row.firstElementChild);
    }

    const cid = getActiveCascadeId();
    if (!cid || sessionState.totalTurns <= 0) {
      group.style.display = "none";
      return;
    }

    group.style.display = "inline-flex";
    const cur = Math.max(1, Math.min(sessionState.totalTurns, sessionState.currentTurnIdx || sessionState.totalTurns));
    const navSig = `${cur}:${sessionState.totalTurns}:${sessionState.atTop ? 1 : 0}:${sessionState.atBottom ? 1 : 0}:${sessionState.outlineOpen ? 1 : 0}`;
    if (group.dataset.navSig === navSig) return;
    group.dataset.navSig = navSig;

    const prevBtn = group.querySelector("#mgy-tb-prev");
    const outlineBtn = group.querySelector("#mgy-tb-outline");
    const nextBtn = group.querySelector("#mgy-tb-next");

    if (prevBtn) {
      prevBtn.style.display = sessionState.totalTurns >= 2 ? "inline-flex" : "none";
      prevBtn.disabled = cur <= 1 && sessionState.atTop;
    }
    if (outlineBtn) {
      outlineBtn.classList.toggle("active", !!sessionState.outlineOpen);
      outlineBtn.title = T.turnTip(cur, sessionState.totalTurns);
      outlineBtn.innerHTML = `${ICONS.toc}<span>${esc(T.turnFmt(cur, sessionState.totalTurns))}</span>`;
    }
    if (nextBtn) {
      const onLast = cur >= sessionState.totalTurns;
      nextBtn.style.display = (sessionState.totalTurns >= 2 || !sessionState.atBottom) ? "inline-flex" : "none";
      nextBtn.disabled = onLast && sessionState.atBottom;
      nextBtn.innerHTML = onLast ? ICONS.arrowDown : ICONS.down;
    }
  }

  function ensureBodyPopover(id) {
    let el = document.getElementById(id);
    if (!el) {
      el = document.createElement("div");
      el.id = id;
      el.className = "mgy-native-popover";
      el.setAttribute("data-mgy-ai-ui", "1");
      if (IS_RTL) el.setAttribute("dir", "rtl");
      el.addEventListener("click", (ev) => ev.stopPropagation());
      document.body.appendChild(el);
    } else if (el.parentElement !== document.body) {
      document.body.appendChild(el);
    }
    return el;
  }

  function renderOutlinePopover() {
    ensureStyles();
    const pop = ensureBodyPopover("mgy-outline-popover");
    const anchor = document.getElementById("mgy-tb-outline");

    if (!sessionState.outlineOpen || !anchor || !anchor.isConnected) {
      pop.classList.remove("is-open");
      return;
    }

    const r = anchor.getBoundingClientRect();
    const popW = Math.min(332, window.innerWidth - 24);
    const leftPos = Math.max(12, Math.min(window.innerWidth - popW - 12, r.right - popW + 28));
    const maxH = Math.min(560, Math.max(220, window.innerHeight - r.bottom - 18));
    pop.style.top = `${Math.round(r.bottom + 6)}px`;
    pop.style.left = `${Math.round(leftPos)}px`;
    pop.style.right = "auto";
    pop.style.bottom = "auto";
    pop.style.maxHeight = `${Math.round(maxH)}px`;
    if (!pop.classList.contains("is-open")) {
      requestAnimationFrame(() => { if (sessionState.outlineOpen) pop.classList.add("is-open"); });
    }

    let turns = sessionState.turnOutline.slice();
    if (!turns.length) {
      const domMsgs = getDomUserMessages();
      turns = domMsgs.map((el, i) => ({
        turnIndex: i + 1,
        startStepIndex: Number(el.getAttribute("data-step-index") || i),
        promptSummary: (el.textContent || "").replace(/^You said\s*/i, "").trim().slice(0, 100)
      }));
    }

    // Build header + search input ONCE so CJK IME composition & input focus never break
    if (!pop.querySelector("[data-ol-list]")) {
      pop.innerHTML = `
        <div style="padding:10px 12px;border-bottom:1px solid var(--mgy-border);display:flex;flex-direction:column;gap:8px;flex-shrink:0;">
          <div style="display:flex;align-items:center;justify-content:space-between;gap:6px 8px;flex-wrap:wrap;">
            <span style="font-weight:600;font-size:12.5px;color:var(--mgy-ink);min-width:0;white-space:nowrap;">${esc(T.outlineTitle)} <span data-ol-count style="color:var(--mgy-ink-3);font-weight:400;"></span></span>
            <div style="display:inline-flex;align-items:center;gap:4px;flex-shrink:0;">
              <button data-ol-top type="button" class="mgy-ghost-sm">${ICONS.toTop}<span>${esc(T.jumpTop)}</span></button>
              <button data-ol-bot type="button" class="mgy-ghost-sm">${ICONS.toBottom}<span>${esc(T.jumpBottom)}</span></button>
            </div>
          </div>
          <div style="position:relative;display:flex;align-items:center;">
            <span style="position:absolute;inset-inline-start:8px;display:inline-flex;color:var(--mgy-ink-3);pointer-events:none;">${ICONS.search}</span>
            <input data-ol-filter type="text" placeholder="${esc(T.filterPh)}" style="width:100%;box-sizing:border-box;padding-block:5px;padding-inline-start:26px;padding-inline-end:8px;border-radius:7px;border:1px solid var(--mgy-border);background:var(--mgy-surface-sub);color:var(--mgy-ink);font-size:12px;" />
          </div>
        </div>
        <div data-ol-list style="flex:1 1 auto;min-height:0;overflow-y:auto;padding:8px;display:flex;flex-direction:column;gap:2px;"></div>
      `;
      pop.querySelector("[data-ol-top]").addEventListener("click", () => jumpToTop());
      pop.querySelector("[data-ol-bot]").addEventListener("click", () => jumpToBottom());
      const filterInp = pop.querySelector("[data-ol-filter]");
      filterInp.value = sessionState.outlineFilter || "";
      filterInp.addEventListener("input", () => {
        sessionState.outlineFilter = filterInp.value;
        sessionState.outlineSnapBottom = false;
        renderOutlinePopover();
      });
      const initListEl = pop.querySelector("[data-ol-list]");
      if (initListEl) {
        initListEl.addEventListener("wheel", () => { sessionState.outlineSnapBottom = false; }, { passive: true });
        initListEl.addEventListener("pointerdown", () => { sessionState.outlineSnapBottom = false; }, { passive: true });
      }
      filterInp.addEventListener("keydown", (ev) => {
        if (ev.key === "Escape") {
          sessionState.outlineOpen = false;
          renderTitlebarTurnNav();
          renderOutlinePopover();
          return;
        }
        ev.stopPropagation();
      });
    }

    const countEl = pop.querySelector("[data-ol-count]");
    if (countEl) countEl.textContent = `(${turns.length})`;
    const filterInp = pop.querySelector("[data-ol-filter]");
    if (filterInp && document.activeElement !== filterInp && filterInp.value !== (sessionState.outlineFilter || "")) {
      filterInp.value = sessionState.outlineFilter || "";
    }

    const q = (sessionState.outlineFilter || "").trim().toLowerCase();
    const filtered = q
      ? turns.filter((t) => String(t.promptSummary || "").toLowerCase().includes(q) || String(t.turnIndex) === q)
      : turns;

    const chapters = Array.isArray(sessionState.chapters) && !q ? sessionState.chapters : null;

    let listHtml = "";
    if (!filtered.length) {
      listHtml = `<div style="color:var(--mgy-ink-3);font-size:12px;padding:18px;text-align:center;">${esc(T.noTurns)}</div>`;
    } else if (chapters && chapters.length > 1) {
      chapters.forEach((ch, ci) => {
        const sIdx = ch.startStepIndex != null ? ch.startStepIndex : 0;
        const eIdx = ch.endStepIndex != null ? ch.endStepIndex : 999999;
        const chTurns = filtered.filter((t) => {
          const ts = t.startStepIndex != null ? t.startStepIndex : 0;
          return ts >= sIdx && ts <= eIdx;
        });
        if (!chTurns.length) return;
        const chKey = `ch-${ci}-${sIdx}`;
        const isCol = sessionState.collapsedChapters.has(chKey);
        const sectionLbl = pick20("章节", "章節", "Section", "セクション", "Bölüm", "Phần", "섹션", "Seção", "Раздел", "Sección", "Abschnitt", "Section", "Bagian", "ส่วน", "Sezione", "Sekcja", "القسم", "Розділ", "סעיף", "Bahagian");
        listHtml += `
          <div style="margin-bottom:4px;">
            <button data-ch-toggle="${esc(chKey)}" type="button" class="mgy-ol-ch-btn">
              <span style="display:inline-flex;opacity:0.75;${isCol && IS_RTL ? "transform:scaleX(-1);" : ""}">${isCol ? ICONS.chevronRight : ICONS.chevronDownSm}</span>
              <span style="flex:1 1 auto;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;color:var(--mgy-ink);">${esc(ch.title || (`${sectionLbl} ${ci + 1}`))}</span>
              <span style="font-size:10.5px;color:var(--mgy-ink-3);">${chTurns.length}</span>
            </button>
            ${isCol ? "" : `<div style="display:flex;flex-direction:column;gap:2px;margin-top:2px;padding-inline-start:6px;">${chTurns.map(renderTurnRowHtml).join("")}</div>`}
          </div>
        `;
      });
    } else {
      listHtml = filtered.map(renderTurnRowHtml).join("");
    }

    const listEl = pop.querySelector("[data-ol-list]");
    const prevScroll = listEl ? listEl.scrollTop : 0;
    if (listEl) {
      listEl.innerHTML = listHtml;
      if (sessionState.outlineSnapBottom && !q) {
        listEl.scrollTop = listEl.scrollHeight;
        requestAnimationFrame(() => {
          if (sessionState.outlineOpen && sessionState.outlineSnapBottom && !sessionState.outlineFilter) {
            listEl.scrollTop = listEl.scrollHeight;
          }
        });
      } else {
        listEl.scrollTop = prevScroll;
      }
      listEl.querySelectorAll("[data-ch-toggle]").forEach((b) => {
        b.addEventListener("click", () => {
          const k = b.getAttribute("data-ch-toggle");
          if (sessionState.collapsedChapters.has(k)) sessionState.collapsedChapters.delete(k);
          else sessionState.collapsedChapters.add(k);
          renderOutlinePopover();
        });
      });
      listEl.querySelectorAll("[data-turn-jump]").forEach((row) => {
        row.addEventListener("click", () => {
          const tn = Number(row.getAttribute("data-turn-jump"));
          sessionState.outlineOpen = false;
          renderTitlebarTurnNav();
          renderOutlinePopover();
          jumpToTurn(tn);
        });
      });
    }
  }

  const MGY_TIME_I18N = {
    today: pick20("今天", "今天", "Today", "今日", "Bugün", "Hôm nay", "오늘", "Hoje", "Сегодня", "Hoy", "Heute", "Aujourd'hui", "Hari ini", "วันนี้", "Oggi", "Dzisiaj", "اليوم", "Сьогодні", "היום", "Hari ini"),
    yesterday: pick20("昨天", "昨天", "Yesterday", "昨日", "Dün", "Hôm qua", "어제", "Ontem", "Вчера", "Ayer", "Gestern", "Hier", "Kemarin", "เมื่อวาน", "Ieri", "Wczoraj", "أمس", "Вчора", "אתמול", "Semalam"),
    tookFmt: pick20("用时 %s", "耗時 %s", "took %s", "所要 %s", "%s sürdü", "mất %s", "소요 %s", "levou %s", "заняло %s", "tardó %s", "dauerte %s", "durée %s", "durasi %s", "ใช้เวลา %s", "durata %s", "zajęło %s", "استغرق %s", "зайняло %s", "ארך %s", "tempoh %s"),
    copied: pick20("已复制时间", "已複製時間", "Time copied", "時刻をコピーしました", "Zaman kopyalandı", "Đã sao chép thời gian", "시간을 복사했습니다", "Horário copiado", "Время скопировано", "Hora copiada", "Zeit kopiert", "Heure copiée", "Waktu disalin", "คัดลอกเวลาแล้ว", "Ora copiata", "Skopiowano czas", "تم نسخ الوقت", "Час скопійовано", "הזמן הועתק", "Masa disalin")
  };

  function fmtTookDuration(durStr) {
    if (!durStr) return "";
    return MGY_TIME_I18N.tookFmt.includes("%s")
      ? MGY_TIME_I18N.tookFmt.replace("%s", durStr)
      : `${MGY_TIME_I18N.tookFmt} ${durStr}`;
  }

  function pad2(n) { return n < 10 ? "0" + n : String(n); }
  function parseIsoDate(raw) {
    if (!raw) return null;
    const d = new Date(raw);
    return Number.isNaN(d.getTime()) ? null : d;
  }
  function sameDay(a, b) {
    return a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
  }
  function isYesterday(d, now) {
    const y = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
    return sameDay(d, y);
  }
  function fmtHM(d) { return `${pad2(d.getHours())}:${pad2(d.getMinutes())}`; }
  function fmtHMS(d) { return `${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`; }
  function fmtFullDateTime(d) {
    return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${fmtHMS(d)}`;
  }
  function fmtDurationMs(ms) {
    const n = Number(ms || 0);
    if (!Number.isFinite(n) || n <= 0 || n >= 24 * 60 * 60 * 1000) return "";
    if (n < 1000) return "<1s";
    const totalSec = Math.floor(n / 1000);
    if (totalSec < 60) return `${totalSec}s`;
    const mins = Math.floor(totalSec / 60);
    const secs = totalSec % 60;
    if (mins < 60) return secs > 0 ? `${mins}m${secs}s` : `${mins}m`;
    const hrs = Math.floor(mins / 60);
    const remM = mins % 60;
    return remM > 0 ? `${hrs}h${remM}m` : `${hrs}h`;
  }
  function fmtSmartDivider(d, prevDate) {
    const now = new Date();
    const hm = fmtHM(d);
    if (sameDay(d, now)) {
      return hm;
    }
    if (isYesterday(d, now)) return `${MGY_TIME_I18N.yesterday} ${hm}`;
    if (d.getFullYear() === now.getFullYear()) return `${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${hm}`;
    return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${hm}`;
  }
  function fmtOutlineTimestamp(raw) {
    const d = parseIsoDate(raw);
    if (!d) return "";
    const now = new Date();
    if (sameDay(d, now)) return fmtHM(d);
    if (isYesterday(d, now)) return `${MGY_TIME_I18N.yesterday} ${fmtHM(d)}`;
    if (d.getFullYear() === now.getFullYear()) return `${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${fmtHM(d)}`;
    return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
  }

  function syncMessageTimestampsInDOM() {
    const host = findChatOverlayHost();
    if (!host) return;
    const stepList = host.querySelector("[data-step-list]") || host;
    const list = Array.isArray(sessionState.messageTimestamps) ? sessionState.messageTimestamps : [];
    const byStep = new Map();
    for (let i = 0; i < list.length; i++) {
      const item = list[i];
      if (item && item.stepIndex != null && item.timestamp) {
        byStep.set(Number(item.stepIndex), item);
      }
    }
    if (byStep.size === 0) {
      stepList.querySelectorAll(".mgy-time-divider[data-mgy-divider-step]").forEach((n) => n.remove());
      stepList.querySelectorAll(".mgy-msg-time-hover").forEach((n) => n.remove());
      stepList.querySelectorAll('[data-mgy-time-host="1"]').forEach((n) => n.removeAttribute("data-mgy-time-host"));
      return;
    }

    const stepEls = stepList.querySelectorAll("[data-step-index]");
    let prevDate = null;
    const activeDividerSteps = new Set();
    for (let i = 0; i < stepEls.length; i++) {
      const el = stepEls[i];
      const sIdx = parseStepIndex(el);
      if (sIdx < 0) continue;
      const meta = byStep.get(sIdx);
      if (!meta) {
        const staleChip = el.querySelector(":scope > .mgy-msg-time-hover");
        if (staleChip) staleChip.remove();
        if (el.getAttribute("data-mgy-time-host") === "1") el.removeAttribute("data-mgy-time-host");
        continue;
      }
      const d = parseIsoDate(meta.timestamp);
      if (!d) continue;

      const isCrossDay = !prevDate || !sameDay(prevDate, d);
      const gapMs = prevDate ? Math.abs(d.getTime() - prevDate.getTime()) : Infinity;
      const showDivider = isCrossDay || gapMs >= 5 * 60 * 1000;
      const dividerKey = String(sIdx);
      let existingDiv = el.previousElementSibling;
      if (!existingDiv || !existingDiv.classList || !existingDiv.classList.contains("mgy-time-divider") || existingDiv.getAttribute("data-mgy-divider-step") !== dividerKey) {
        existingDiv = null;
      }
      if (showDivider) {
        activeDividerSteps.add(dividerKey);
        const label = fmtSmartDivider(d, prevDate);
        if (!existingDiv) {
          existingDiv = document.createElement("div");
          existingDiv.className = "mgy-time-divider";
          existingDiv.setAttribute("data-mgy-ai-ui", "1");
          existingDiv.setAttribute("data-mgy-divider-step", dividerKey);
          existingDiv.innerHTML = `<span class="mgy-time-divider-pill"></span>`;
          if (el.parentElement) el.parentElement.insertBefore(existingDiv, el);
        }
        const pill = existingDiv.querySelector(".mgy-time-divider-pill");
        if (pill && pill.textContent !== label) pill.textContent = label;
      } else if (existingDiv) {
        existingDiv.remove();
      }

      if (el.getAttribute("data-mgy-time-host") !== "1") {
        el.setAttribute("data-mgy-time-host", "1");
      }
      const durStr = meta.role === "assistant" ? fmtDurationMs(meta.durationMs) : "";
      const durLabel = fmtTookDuration(durStr);
      const hoverLabel = durLabel ? `${fmtHMS(d)} · ${durLabel}` : fmtHMS(d);
      const fullLabel = durLabel ? `${fmtFullDateTime(d)} · ${durLabel}` : fmtFullDateTime(d);
      let chip = el.querySelector(":scope > .mgy-msg-time-hover");
      if (!chip) {
        chip = document.createElement("span");
        chip.className = "mgy-msg-time-hover";
        chip.setAttribute("data-mgy-ai-ui", "1");
        chip.addEventListener("click", (ev) => {
          ev.stopPropagation();
          const txt = chip.getAttribute("data-full-time") || chip.textContent || "";
          if (txt && navigator.clipboard && navigator.clipboard.writeText) {
            navigator.clipboard.writeText(txt).catch(() => {});
            const orig = chip.textContent;
            chip.textContent = MGY_TIME_I18N.copied;
            setTimeout(() => { if (chip.isConnected) chip.textContent = orig; }, 1200);
          }
        });
        el.appendChild(chip);
      }
      if (chip.textContent !== hoverLabel && chip.textContent !== MGY_TIME_I18N.copied) {
        chip.textContent = hoverLabel;
      }
      if (chip.getAttribute("title") !== fullLabel) {
        chip.setAttribute("title", fullLabel);
        chip.setAttribute("data-full-time", fullLabel);
      }
      prevDate = d;
    }

    // Prune any orphaned dividers for step indices no longer present
    const allDivs = stepList.querySelectorAll(".mgy-time-divider[data-mgy-divider-step]");
    for (let i = 0; i < allDivs.length; i++) {
      const k = allDivs[i].getAttribute("data-mgy-divider-step");
      if (!activeDividerSteps.has(k)) allDivs[i].remove();
    }
  }

  function renderTurnRowHtml(t) {
    const idx = Number(t.turnIndex || 1);
    const active = idx === sessionState.currentTurnIdx;
    const turnFallback = pick20("第 %d 轮", "第 %d 輪", "Turn #%d", "ターン #%d", "Tur #%d", "Lượt #%d", "턴 #%d", "Turno #%d", "Ход #%d", "Turno #%d", "Zug #%d", "Tour #%d", "Giliran #%d", "รอบ #%d", "Turno #%d", "Tura #%d", "الدور #%d", "Хід #%d", "תור #%d", "Giliran #%d").replace("%d", String(idx));
    const summary = (t.promptSummary || "").trim() || turnFallback;
    const metaParts = [];
    if (t.modelName) metaParts.push(t.modelName.replace(/\s*\([^)]*\)/g, ""));
    if (t.totalTools > 0) metaParts.push(T.toolsUnit(t.totalTools));
    const timeLabel = fmtOutlineTimestamp(t.timestamp);
    return `
      <div data-turn-jump="${idx}" class="mgy-turn-item${active ? " active" : ""}">
        <div style="display:flex;align-items:center;justify-content:space-between;gap:6px;font-size:11px;">
          <span style="font-weight:600;color:${active ? "var(--mgy-accent)" : "var(--mgy-ink-2)"};">#${idx}</span>
          <div style="display:flex;align-items:center;gap:6px;min-width:0;">
            ${metaParts.length ? `<span style="color:var(--mgy-ink-3);font-size:10.5px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${metaParts.map((p) => `<bdi>${esc(p)}</bdi>`).join(" · ")}</span>` : ""}
            ${timeLabel ? `<span class="mgy-turn-time">${esc(timeLabel)}</span>` : ""}
          </div>
        </div>
        <div dir="auto" style="font-size:12px;line-height:1.38;color:var(--mgy-ink);display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden;word-break:break-word;">${esc(summary)}</div>
      </div>
    `;
  }

  // ---- Feature 2: Native Composer Footer Context Window Ring + Popover ----

  function findComposerRightSlot() {
    const box = document.querySelector('[data-testid="agent-input-box"]') || document.querySelector('[data-testid="chat-composer"]');
    if (!box) return null;
    const footer = box.querySelector(".agy-composer-footer");
    if (!footer || !footer.lastElementChild) return null;
    return footer.lastElementChild;
  }

  function renderComposerContextButton() {
    ensureStyles();
    const rightSlot = findComposerRightSlot();
    if (!rightSlot) return;

    let btn = document.getElementById("mgy-composer-ctx-btn");
    if (!btn) {
      btn = document.createElement("button");
      btn.type = "button";
      btn.id = "mgy-composer-ctx-btn";
      btn.setAttribute("data-mgy-ai-ui", "1");
      btn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        sessionState.ctxPopoverOpen = !sessionState.ctxPopoverOpen;
        if (sessionState.ctxPopoverOpen) {
          sessionState.outlineOpen = false;
          fetchActiveSessionMeta(true);
        }
        renderComposerContextButton();
        renderContextPopover();
        renderTitlebarTurnNav();
        renderOutlinePopover();
      });
    }

    // Insert right before the Send/Mic button (last child of rightSlot)
    const sendTarget = rightSlot.lastElementChild;
    if (btn.parentElement !== rightSlot || (sendTarget && btn.nextElementSibling !== sendTarget)) {
      rightSlot.insertBefore(btn, sendTarget || null);
    }

    const cid = getActiveCascadeId();
    if (!cid) {
      btn.style.display = "none";
      btn.classList.remove("mgy-ctx-loading", "active");
      btn.removeAttribute("data-ctx-state");
      return;
    }

    const isLoaded = sessionState.loadedForCid === cid;
    if (!isLoaded) {
      btn.classList.add("mgy-ctx-loading");
      btn.classList.remove("active");
      btn.title = T.ctxLoadingTip;
      if (btn.getAttribute("data-ctx-state") !== "loading") {
        btn.setAttribute("data-ctx-state", "loading");
        btn.innerHTML = `<span class="mgy-ctx-skel-ring"></span><span class="mgy-ctx-skel-bar"></span>`;
      }
      btn.style.display = "inline-flex";
      return;
    }

    btn.classList.remove("mgy-ctx-loading");
    const cm = sessionState.contextMeter;
    const usedTok = cm ? Number(cm.usedTokens || 0) : 0;
    const sessTok = cm ? Number(cm.sessionTotalTokens || 0) : 0;
    const maxTok = cm ? Number(cm.maxTokens || 0) : 0;
    const pct = cm ? Math.max(0, Math.min(100, Number(cm.percentage || 0))) : 0;
    const col = pctColor(pct, true);
    const shortLabel = (usedTok <= 0 && sessTok <= 0)
      ? "0% · 0"
      : (maxTok > 0
          ? `${pct.toFixed(pct >= 10 ? 0 : 1)}% · ${fmtTok(usedTok)}`
          : `${fmtTok(sessTok || usedTok)}`);
    const fullTip = maxTok > 0
      ? `${T.ctxUsed}: ${pct.toFixed(1)}% (${fmtNum(usedTok)} / ${fmtNum(maxTok)})`
      : T.ctxTitle;

    btn.classList.toggle("active", !!sessionState.ctxPopoverOpen);
    btn.title = fullTip;
    const stateKey = `ready:${pct.toFixed(1)}:${shortLabel}`;
    if (btn.getAttribute("data-ctx-state") !== stateKey) {
      btn.setAttribute("data-ctx-state", stateKey);
      btn.innerHTML = `${contextRingSvg(pct, col)}<span>${esc(shortLabel)}</span>`;
    }
    btn.style.display = "inline-flex";
  }

  function renderContextPopover() {
    ensureStyles();
    const pop = ensureBodyPopover("mgy-ctx-popover");
    const btn = document.getElementById("mgy-composer-ctx-btn");
    const cm = sessionState.contextMeter || {
      percentage: 0,
      usedTokens: 0,
      maxTokens: 0,
      inputTokens: 0,
      outputTokens: 0,
      cacheReadTokens: 0,
      thinkingTokens: 0,
      sessionTotalTokens: 0
    };

    if (!sessionState.ctxPopoverOpen || !getActiveCascadeId() || !btn || !btn.isConnected) {
      pop.classList.remove("is-open");
      return;
    }

    const r = btn.getBoundingClientRect();
    const popW = Math.min(340, window.innerWidth - 24);
    const leftPos = Math.max(12, Math.min(window.innerWidth - popW - 12, r.right - popW));
    const bottomGap = Math.max(12, window.innerHeight - r.top + 8);
    const maxH = Math.min(560, Math.max(220, r.top - 20));
    const prevScroll = pop.scrollTop;
    pop.style.bottom = `${Math.round(bottomGap)}px`;
    pop.style.left = `${Math.round(leftPos)}px`;
    pop.style.right = "auto";
    pop.style.top = "auto";
    pop.style.maxHeight = `${Math.round(maxH)}px`;
    if (!pop.classList.contains("is-open")) {
      requestAnimationFrame(() => { if (sessionState.ctxPopoverOpen) pop.classList.add("is-open"); });
    }

    const pct = Math.max(0, Math.min(100, Number(cm.percentage || 0)));
    const col = pctColor(pct, true);
    const hitRate = cm.cacheHitRate != null
      ? (cm.cacheHitRate * (cm.cacheHitRate <= 1 ? 100 : 1)).toFixed(1) + "%"
      : (cm.sessionCacheHitRate != null ? (cm.sessionCacheHitRate * (cm.sessionCacheHitRate <= 1 ? 100 : 1)).toFixed(1) + "%" : "—");
    const speed = cm.tokensPerSecond ? `${Number(cm.tokensPerSecond).toFixed(1)} tok/s` : "—";
    const cost = cm.sessionCostUsd > 0 ? `$${Number(cm.sessionCostUsd).toFixed(3)}` : "—";

    const cats = cm.breakdown && Array.isArray(cm.breakdown.categories) ? cm.breakdown.categories : [];
    const topSteps = cm.breakdown && Array.isArray(cm.breakdown.topConsumers) ? cm.breakdown.topConsumers.slice(0, 3) : [];
    const subCount = Number(cm.subagentCount || 0);
    const subTok = Number(cm.subagentTotalTokens || 0);
    const hasSubSplit = subCount > 0 || subTok > 0;
    const mainTok = Number(cm.mainSessionTotalTokens != null ? cm.mainSessionTotalTokens : Math.max(0, Number(cm.sessionTotalTokens || 0) - subTok));
    const mainSteps = Number(cm.mainSessionSteps || 0);
    const subSteps = Number(cm.subagentSteps || 0);
    const mainCostStr = cm.mainSessionCostUsd > 0 ? ` · $${Number(cm.mainSessionCostUsd).toFixed(3)}` : "";
    const subCostStr = cm.subagentCostUsd > 0 ? ` · $${Number(cm.subagentCostUsd).toFixed(3)}` : "";
    const isCompacting = sessionState.compactingCid && sessionState.compactingCid === getActiveCascadeId();

    pop.innerHTML = `
      <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-shrink:0;">
        <span style="font-weight:600;font-size:12.5px;color:var(--mgy-ink);">${esc(T.ctxTitle)}</span>
        <button data-ctx-close type="button" class="mgy-sc-close-btn" style="width:24px;height:24px;" aria-label="${esc(T.dismissTip)}">${ICONS.closeSm}</button>
      </div>
      <div style="display:flex;flex-direction:column;gap:5px;padding:8px 10px;border-radius:8px;background:var(--mgy-surface-card);border:1px solid var(--mgy-border);flex-shrink:0;">
        <div style="display:flex;align-items:center;justify-content:space-between;gap:6px;font-size:11.5px;">
          <span style="color:var(--mgy-ink-2);">${esc(T.ctxUsed)}</span>
          <span style="font-weight:600;color:${col};font-variant-numeric:tabular-nums;white-space:nowrap;">${pct.toFixed(1)}% (${fmtTok(cm.usedTokens)} / ${fmtTok(cm.maxTokens)})</span>
        </div>
        <div style="height:5px;border-radius:999px;background:var(--mgy-surface-hover);overflow:hidden;">
          <div style="height:100%;width:${pct}%;background:${col};border-radius:999px;"></div>
        </div>
        ${cm.compacted ? `<div style="font-size:11px;color:var(--mgy-link);">${esc(T.ctxCompacted(cm.checkpointCount || 1))}</div>` : ""}
      </div>
      <div style="display:grid;grid-template-columns:1fr 1fr;gap:5px;font-size:11.5px;font-variant-numeric:tabular-nums;flex-shrink:0;">
        <div style="padding:5px 8px;border-radius:6px;border:1px solid var(--mgy-border);display:flex;justify-content:space-between;gap:6px;"><span style="color:var(--mgy-ink-2);">${esc(T.turnIn)}</span><b style="color:var(--mgy-ink);white-space:nowrap;">${fmtTok(cm.inputTokens)}</b></div>
        <div style="padding:5px 8px;border-radius:6px;border:1px solid var(--mgy-border);display:flex;justify-content:space-between;gap:6px;"><span style="color:var(--mgy-ink-2);">${esc(T.turnOut)}</span><b style="color:var(--mgy-ink);white-space:nowrap;">${fmtTok(cm.outputTokens)}</b></div>
        <div style="padding:5px 8px;border-radius:6px;border:1px solid var(--mgy-border);display:flex;justify-content:space-between;gap:6px;"><span style="color:var(--mgy-ink-2);">${esc(T.turnCache)}</span><b style="color:var(--mgy-ink);white-space:nowrap;">${fmtTok(cm.cacheReadTokens)}</b></div>
        <div style="padding:5px 8px;border-radius:6px;border:1px solid var(--mgy-border);display:flex;justify-content:space-between;gap:6px;"><span style="color:var(--mgy-ink-2);">${esc(T.turnThink)}</span><b style="color:var(--mgy-ink);white-space:nowrap;">${fmtTok(cm.thinkingTokens)}</b></div>
        <div style="padding:5px 8px;border-radius:6px;border:1px solid var(--mgy-border);display:flex;justify-content:space-between;gap:6px;"><span style="color:var(--mgy-ink-2);">${esc(T.cacheHit)}</span><b style="color:var(--mgy-ink);white-space:nowrap;">${esc(hitRate)}</b></div>
        <div style="padding:5px 8px;border-radius:6px;border:1px solid var(--mgy-border);display:flex;justify-content:space-between;gap:6px;"><span style="color:var(--mgy-ink-2);">${esc(T.genSpeed)}</span><b style="color:var(--mgy-ink);white-space:nowrap;">${esc(speed)}</b></div>
        <div style="padding:5px 8px;border-radius:6px;border:1px solid var(--mgy-border);display:flex;justify-content:space-between;gap:6px;"><span style="color:var(--mgy-ink-2);">${esc(T.sessTotal)}</span><b style="color:var(--mgy-ink);white-space:nowrap;">${fmtTok(cm.sessionTotalTokens)}</b></div>
        <div style="padding:5px 8px;border-radius:6px;border:1px solid var(--mgy-border);display:flex;justify-content:space-between;gap:6px;"><span style="color:var(--mgy-ink-2);">${esc(T.estCost)}</span><b style="color:var(--mgy-ink);white-space:nowrap;">${esc(cost)}</b></div>
      </div>
      ${hasSubSplit ? `
        <div style="display:flex;flex-direction:column;gap:4px;padding:7px 9px;border-radius:7px;border:1px solid var(--mgy-border);background:var(--mgy-surface-card);font-size:11.5px;font-variant-numeric:tabular-nums;flex-shrink:0;">
          <div style="font-size:11px;color:var(--mgy-ink-3);">${esc(T.sessSplitTitle)}</div>
          <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
            <span style="color:var(--mgy-ink-2);">${esc(T.sessMainLabel(mainSteps))}</span>
            <b style="color:var(--mgy-ink);white-space:nowrap;">${fmtTok(mainTok)}<span style="font-weight:400;color:var(--mgy-ink-3);">${esc(mainCostStr)}</span></b>
          </div>
          <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
            <span style="color:var(--mgy-ink-2);">${esc(T.sessSubLabel(Math.max(1, subCount), subSteps))}</span>
            <b style="color:var(--mgy-ink);white-space:nowrap;">${fmtTok(subTok)}<span style="font-weight:400;color:var(--mgy-ink-3);">${esc(subCostStr)}</span></b>
          </div>
        </div>
      ` : ""}
      ${cats.length ? `
        <div style="display:flex;flex-direction:column;gap:4px;flex-shrink:0;">
          <div style="font-size:11px;color:var(--mgy-ink-3);">${esc(T.composition)}</div>
          <div style="display:flex;flex-wrap:wrap;gap:5px;font-size:11px;">
            ${cats.map((c) => `<span style="padding:2px 7px;border-radius:6px;background:var(--mgy-surface-hover);color:var(--mgy-ink-2);">${esc(c.key || c.label || "")}: <b style="color:var(--mgy-ink);">${fmtTok(c.tokens)}</b> (${Number(c.percent || 0).toFixed(0)}%)</span>`).join("")}
          </div>
        </div>
      ` : ""}
      ${topSteps.length ? `
        <div style="display:flex;flex-direction:column;gap:4px;flex-shrink:0;">
          <div style="font-size:11px;color:var(--mgy-ink-3);">${esc(T.topSteps)}</div>
          ${topSteps.map((s) => `
            <button data-jump-step="${Number(s.stepIndex || 0)}" type="button" class="mgy-ctx-step-btn">
              <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">#${Number(s.stepIndex || 0)} · ${esc(s.label || s.kind || pick20("步骤", "步驟", "step", "ステップ", "adım", "bước", "단계", "etapa", "шаг", "paso", "Schritt", "étape", "langkah", "ขั้นตอน", "passaggio", "krok", "خطوة", "крок", "שלב", "langkah"))}</span>
              <b style="flex:0 0 auto;color:var(--mgy-ink-2);">${fmtTok(s.tokens)}</b>
            </button>
          `).join("")}
        </div>
      ` : ""}
      <button data-ctx-compact type="button" class="mgy-ctx-compact-btn" ${isCompacting ? "disabled" : ""}>
        ${ICONS.compress}<span>${esc(isCompacting ? T.compactSending : T.compactBtn)}</span>
      </button>
    `;
    pop.scrollTop = prevScroll;

    pop.querySelector("[data-ctx-close]").addEventListener("click", () => {
      sessionState.ctxPopoverOpen = false;
      renderComposerContextButton();
      renderContextPopover();
    });
    pop.querySelector("[data-ctx-compact]").addEventListener("click", async (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      const cid = getActiveCascadeId();
      if (!cid || sessionState.compactingCid === cid) return;
      sessionState.compactingCid = cid;
      const compactBtn = ev.currentTarget;
      compactBtn.disabled = true;
      compactBtn.innerHTML = `${ICONS.compress}<span>${esc(T.compactSending)}</span>`;
      const ok = await sendCascadeDirectText(cid, "/compact");
      if (sessionState.compactingCid === cid) sessionState.compactingCid = "";
      sessionState.ctxPopoverOpen = false;
      renderComposerContextButton();
      renderContextPopover();
      if (ok) {
        showInAppToast("done", T.compactSentTitle, { summary: T.compactSentBody }, cid);
        setTimeout(() => fetchActiveSessionMeta(true), 450);
      } else {
        showInAppToast("error", T.notifErrorTitle, { summary: T.compactFailBody }, cid);
      }
    });
    pop.querySelectorAll("[data-jump-step]").forEach((b) => {
      b.addEventListener("click", () => {
        const targetStep = Number(b.getAttribute("data-jump-step"));
        const turns = sessionState.turnOutline;
        let tNum = 1;
        for (let i = 0; i < turns.length; i++) {
          if ((turns[i].startStepIndex || 0) <= targetStep) tNum = turns[i].turnIndex || (i + 1);
        }
        sessionState.ctxPopoverOpen = false;
        renderComposerContextButton();
        renderContextPopover();
        jumpToTurn(tNum);
      });
    });
  }

  // ---- Feature 4: Next-Prompt Suggestions Strip Above Input Card ----

  function renderNextPromptBar() {
    const inputBox = document.querySelector('[data-testid="agent-input-box"]');
    const cardOuter = document.getElementById("antigravity.agentSidePanelInputBox") || document.querySelector('[data-testid="chat-composer"]');
    if (!cardOuter || !cardOuter.parentElement) return;
    ensureStyles();

    const mountParent = (inputBox && cardOuter.parentElement === inputBox) ? inputBox : cardOuter.parentElement;

    let bar = document.getElementById("mgy-next-prompt-bar");
    if (!bar) {
      bar = document.createElement("div");
      bar.id = "mgy-next-prompt-bar";
      bar.setAttribute("data-mgy-ai-ui", "1");
      if (IS_RTL) bar.setAttribute("dir", "rtl");
      mountParent.insertBefore(bar, cardOuter);
    } else if (bar.parentElement !== mountParent || bar.nextElementSibling !== cardOuter) {
      mountParent.insertBefore(bar, cardOuter);
    }

    const sugs = Array.isArray(sessionState.suggestedResponses)
      ? sessionState.suggestedResponses.map((s) => String(s || "").trim()).filter(Boolean)
      : [];
    const isIdle = !sessionState.status || sessionState.status.includes("IDLE");
    const sugKey = sessionState.cascadeId + "::" + sugs.join("|");

    if (!sugs.length || !isIdle || sessionState.dismissedSugKey === sugKey) {
      if (bar.style.display !== "none" || bar.dataset.sugKey) {
        bar.style.display = "none";
        bar.textContent = "";
        bar.dataset.sugKey = "";
      }
      return;
    }

    if (bar.dataset.sugKey === sugKey && bar.style.display === "flex") return;
    bar.dataset.sugKey = sugKey;
    bar.style.display = "flex";
    bar.innerHTML = `
      <span style="font-size:11px;color:var(--mgy-ink-3);margin-inline-end:2px;">${esc(T.nextSugLabel)}</span>
      ${sugs.slice(0, 3).map((s, idx) => `
        <span class="mgy-sug-chip">
          <button data-sug-send="${idx}" type="button" class="mgy-sug-send" title="${esc(s)}">
            ${ICONS.reply}
            <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(s)}</span>
          </button>
          <button data-sug-edit="${idx}" type="button" class="mgy-sug-edit" title="${esc(T.editTip)}">${ICONS.edit}</button>
        </span>
      `).join("")}
      <button data-sug-dismiss type="button" title="${esc(T.dismissTip)}" style="margin-inline-start:auto;background:transparent;border:none;color:var(--mgy-ink-3);cursor:pointer;padding:3px;display:inline-flex;">${ICONS.closeSm}</button>
    `;

    bar.querySelectorAll("[data-sug-send]").forEach((b) => {
      b.addEventListener("click", (ev) => {
        ev.preventDefault();
        const s = sugs[Number(b.getAttribute("data-sug-send"))];
        if (s) {
          sessionState.dismissedSugKey = sugKey;
          renderNextPromptBar();
          fillComposerText(s, true);
        }
      });
    });
    bar.querySelectorAll("[data-sug-edit]").forEach((b) => {
      b.addEventListener("click", (ev) => {
        ev.preventDefault();
        const s = sugs[Number(b.getAttribute("data-sug-edit"))];
        if (s) fillComposerText(s, false);
      });
    });
    const dis = bar.querySelector("[data-sug-dismiss]");
    if (dis) {
      dis.addEventListener("click", () => {
        sessionState.dismissedSugKey = sugKey;
        renderNextPromptBar();
      });
    }
  }

  function syncConversationWidgets() {
    renderTitlebarTurnNav();
    renderComposerContextButton();
    renderNextPromptBar();
    syncMessageTimestampsInDOM();
  }

