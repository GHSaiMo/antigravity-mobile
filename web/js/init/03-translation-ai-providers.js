  function scheduleThinkingRowTranslationWeb(detailsEl, forceManual = false) {
    if (!detailsEl || !isStepDetailTranslateActiveWeb() || !isDetailsVisiblyExpandedWeb(detailsEl)) return;
    const bodyEl = detailsEl.querySelector(":scope > .desktop-thinking-body");
    if (!bodyEl) return;
    const raw = window.getStepMarkdownRaw?.(bodyEl) ?? bodyEl.dataset.rawText ?? bodyEl.textContent ?? "";
    const parts = splitParagraphsWeb(raw);
    if (parts.length === 0) return;

    const lang = resolveWebTitleTargetLanguage().bcp47;
    const blockKey = detailsEl.getAttribute("data-tr-key") || detailsEl.getAttribute("data-step-key") || "";
    const isRunning = detailsEl.getAttribute("data-running") === "1";

    const runBatch = async (paras, markSealed, force) => {
      const toSend = [];
      const sealedKeys = [];
      const nowTs = Date.now();
      paras.forEach((p, idx) => {
        if (!needsStepDetailTranslationWeb(p)) return;
        const cKey = stepDetailHashKey("thought", lang, p);
        if (stepDetailCache.has(cKey)) return;
        if (!force && nowTs < (stepDetailFailedUntil.get(cKey) || 0)) return;
        if (stepDetailInFlightSealed.has(cKey)) return;
        if (markSealed) {
          stepDetailInFlightSealed.add(cKey);
          sealedKeys.push(cKey);
        }
        toSend.push({ id: `p_${idx}`, kind: "thought", text: p });
      });
      if (toSend.length === 0) return;
      stepDetailActiveOps.set(blockKey, (stepDetailActiveOps.get(blockKey) || 0) + 1);
      updateStepDetailBlockVisualWeb(detailsEl);
      try {
        const res = await translateStepDetailsOnDemandWeb(toSend, force);
        if (force && Object.keys(res).length > 0) {
          stepDetailShowOriginal.set(blockKey, false);
        }
      } finally {
        sealedKeys.forEach((k) => stepDetailInFlightSealed.delete(k));
        stepDetailActiveOps.set(blockKey, Math.max(0, (stepDetailActiveOps.get(blockKey) || 1) - 1));
        const liveEl = document.querySelector(`.desktop-thinking-row[data-tr-key="${CSS.escape(blockKey)}"]`) || detailsEl;
        updateStepDetailBlockVisualWeb(liveEl);
      }
    };

    if (isRunning && !forceManual) {
      // Sealed paragraphs run independently without ever being cancelled by tail deltas
      if (parts.length > 1) {
        runBatch(parts.slice(0, -1), true, false);
      }
      const prevTimer = stepDetailTailTimers.get(blockKey);
      if (prevTimer) clearTimeout(prevTimer);
      stepDetailTailTimers.set(blockKey, setTimeout(() => {
        stepDetailTailTimers.delete(blockKey);
        const liveEl = document.querySelector(`.desktop-thinking-row[data-tr-key="${CSS.escape(blockKey)}"]`);
        if (!liveEl || !isDetailsVisiblyExpandedWeb(liveEl)) return;
        const liveBody = liveEl.querySelector(":scope > .desktop-thinking-body");
        const liveRaw = (liveBody && window.getStepMarkdownRaw?.(liveBody)) ?? liveBody?.dataset.rawText ?? liveBody?.textContent ?? "";
        runBatch(splitParagraphsWeb(liveRaw), false, false);
      }, 2800));
      return;
    }

    const prevTimer = stepDetailTailTimers.get(blockKey);
    if (prevTimer) {
      clearTimeout(prevTimer);
      stepDetailTailTimers.delete(blockKey);
    }
    runBatch(parts, false, forceManual);
  }

  function scheduleToolMarkdownTranslationWeb(detailsEl, forceManual = false) {
    if (!detailsEl || !isStepDetailTranslateActiveWeb() || !isDetailsVisiblyExpandedWeb(detailsEl)) return;
    const bodyEl = detailsEl.querySelector(":scope > .desktop-step-detail-body .desktop-step-markdown");
    if (!bodyEl) return;
    const raw = window.getStepMarkdownRaw?.(bodyEl) ?? bodyEl.dataset.rawText ?? bodyEl.textContent ?? "";
    const parts = splitParagraphsWeb(raw);
    if (parts.length === 0) return;

    const lang = resolveWebTitleTargetLanguage().bcp47;
    const blockKey = detailsEl.getAttribute("data-tr-key") || detailsEl.getAttribute("data-step-key") || "";
    const toSend = [];
    parts.forEach((p, idx) => {
      if (!needsStepDetailTranslationWeb(p)) return;
      const cKey = stepDetailHashKey("tool_body", lang, p);
      if (stepDetailCache.has(cKey) || stepDetailInFlightSealed.has(cKey)) return;
      stepDetailInFlightSealed.add(cKey);
      toSend.push({ id: `md_${idx}`, kind: "tool_body", text: p, cKey });
    });
    if (toSend.length === 0) return;

    stepDetailActiveOps.set(blockKey, (stepDetailActiveOps.get(blockKey) || 0) + 1);
    updateStepDetailBlockVisualWeb(detailsEl);
    translateStepDetailsOnDemandWeb(toSend.map(({ id, kind, text }) => ({ id, kind, text })), forceManual)
      .then((res) => {
        if (forceManual && Object.keys(res).length > 0) {
          stepDetailShowOriginal.set(blockKey, false);
        }
      })
      .finally(() => {
        toSend.forEach((x) => stepDetailInFlightSealed.delete(x.cKey));
        stepDetailActiveOps.set(blockKey, Math.max(0, (stepDetailActiveOps.get(blockKey) || 1) - 1));
        const liveEl = document.querySelector(`.desktop-step-expandable[data-tr-key="${CSS.escape(blockKey)}"]`) || detailsEl;
        updateStepDetailBlockVisualWeb(liveEl);
      });
  }

  function scheduleOpenToolTitlesTranslationWeb(rootEl) {
    if (!rootEl || !isStepDetailTranslateActiveWeb()) return;
    clearTimeout(stepDetailTitleDebounceTimer);
    stepDetailTitleDebounceTimer = setTimeout(async () => {
      if (!isStepDetailTranslateActiveWeb()) return;
      const lang = resolveWebTitleTargetLanguage().bcp47;
      const nodes = [];
      const seen = new Set();
      rootEl.querySelectorAll(".tool-batch-accordion[open] .desktop-translatable-title, .focus-tool-row[open] .desktop-translatable-title").forEach((el) => {
        const raw = (el.dataset.rawTitle ?? el.textContent ?? "").trim();
        if (!raw) return;
        if (el.dataset.rawTitle === undefined) el.dataset.rawTitle = raw;
        const cached = stepDetailCacheGet("tool_title", lang, raw);
        if (cached) {
          if (el.textContent !== cached) el.textContent = cached;
          return;
        }
        if (!needsStepDetailTranslationWeb(raw) || seen.has(raw)) return;
        seen.add(raw);
        nodes.push(raw);
      });
      if (nodes.length === 0) return;
      const batch = nodes.map((txt, idx) => ({ id: `tt_${idx}`, kind: "tool_title", text: txt }));
      const res = await translateStepDetailsOnDemandWeb(batch, false);
      if (!isStepDetailTranslateActiveWeb() || Object.keys(res).length === 0) return;
      rootEl.querySelectorAll(".desktop-translatable-title").forEach((el) => {
        const raw = (el.dataset.rawTitle ?? "").trim();
        if (!raw) return;
        const tr = stepDetailCacheGet("tool_title", lang, raw);
        if (tr && el.textContent !== tr) el.textContent = tr;
      });
    }, 280);
  }

  function getCachedVoiceSummaryWeb(rawText) {
    if (!isVoiceSummaryTranslateActiveWeb()) return null;
    const clean = String(rawText || "").trim();
    if (!clean) return null;
    return stepDetailCacheGet("voice_summary", resolveWebTitleTargetLanguage().bcp47, clean);
  }

  async function translateVoiceSummaryOnDemandWeb(items, cascadeId = "", force = false) {
    if (!isVoiceSummaryTranslateActiveWeb() || !Array.isArray(items) || items.length === 0) return {};
    const lang = resolveWebTitleTargetLanguage().bcp47;
    const now = Date.now();
    const resolved = {};
    const uncached = [];
    const awaiting = [];
    const seenKeys = new Map();

    for (const entry of items) {
      const clean = String(entry?.text || "").trim();
      if (!needsStepDetailTranslationWeb(clean)) continue;
      const cKey = stepDetailHashKey("voice_summary", lang, clean);
      const hit = stepDetailCache.get(cKey);
      if (hit) {
        resolved[entry.id] = hit;
        continue;
      }
      if (!force) {
        const failUntil = stepDetailFailedUntil.get(cKey) || 0;
        if (now < failUntil) continue;
        const inflight = stepDetailInFlightPromises.get(cKey);
        if (inflight) {
          awaiting.push({ id: entry.id, cacheKey: cKey, promise: inflight });
          continue;
        }
      }
      if (seenKeys.has(cKey)) {
        seenKeys.get(cKey).extraIds.push(entry.id);
        continue;
      }
      const itemRec = { id: entry.id, extraIds: [], kind: "voice_summary", text: clean, cacheKey: cKey };
      seenKeys.set(cKey, itemRec);
      uncached.push(itemRec);
    }

    if (uncached.length > 0) {
      const deferredResolvers = new Map();
      for (const u of uncached) {
        let done;
        const p = new Promise((res) => { done = res; });
        stepDetailInFlightPromises.set(u.cacheKey, p);
        deferredResolvers.set(u.cacheKey, done);
      }

      const chunks = [];
      let cur = [];
      let curChars = 0;
      for (const u of uncached) {
        if (cur.length > 0 && (cur.length >= STEP_DETAIL_CHUNK_MAX_ITEMS || curChars + u.text.length > STEP_DETAIL_CHUNK_MAX_CHARS)) {
          chunks.push(cur);
          cur = [];
          curChars = 0;
        }
        cur.push(u);
        curChars += u.text.length;
      }
      if (cur.length > 0) chunks.push(cur);

      try {
        for (const chunk of chunks) {
          if (!isVoiceSummaryTranslateActiveWeb()) break;
          const reqItems = chunk.map((u) => ({ id: u.id, kind: "voice_summary", text: u.text }));
          let okMap = null;
          try {
            const resp = await fetch("/gateway/ai-assist/translate", {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({
                items: reqItems,
                targetLang: lang,
                force: Boolean(force),
                client: "web",
                sourceModule: "web.voice_summary_expand",
                cascadeId: cascadeId || (typeof activeCascadeId === "string" ? activeCascadeId : ""),
              }),
            });
            if (resp && resp.ok) {
              const data = await resp.json();
              okMap = data?.translations || {};
            }
          } catch (_) {}

          const failExp = Date.now() + STEP_DETAIL_FAIL_BACKOFF_MS;
          for (const u of chunk) {
            const tr = okMap ? String(okMap[u.id] || "").trim() : "";
            if (tr) {
              resolved[u.id] = tr;
              for (const eid of u.extraIds) resolved[eid] = tr;
              stepDetailCacheSet(u.cacheKey, tr);
              stepDetailFailedUntil.delete(u.cacheKey);
            } else {
              stepDetailFailedUntil.set(u.cacheKey, failExp);
            }
          }
        }
      } finally {
        for (const [cKey, done] of deferredResolvers.entries()) {
          stepDetailInFlightPromises.delete(cKey);
          try { done(); } catch (_) {}
        }
        if (stepDetailFailedUntil.size > 600) {
          const ts = Date.now();
          for (const [fk, exp] of stepDetailFailedUntil.entries()) {
            if (exp <= ts) stepDetailFailedUntil.delete(fk);
          }
        }
      }
    }

    if (awaiting.length > 0) {
      await Promise.all(awaiting.map((a) => a.promise.catch(() => {})));
      for (const a of awaiting) {
        const tr = stepDetailCache.get(a.cacheKey);
        if (tr) resolved[a.id] = tr;
      }
    }
    return resolved;
  }

  function applyVoiceBubbleVisualWeb(bubbleEl) {
    if (!bubbleEl) return;
    const active = isVoiceSummaryTranslateActiveWeb();
    const lang = resolveWebTitleTargetLanguage().bcp47;
    bubbleEl.querySelectorAll("[data-raw-summary]").forEach((el) => {
      const raw = el.getAttribute("data-raw-summary") || "";
      if (!raw) return;
      const nextText = (active && stepDetailCacheGet("voice_summary", lang, raw)) || raw;
      if (el.textContent !== nextText) el.textContent = nextText;
    });
  }

  async function hydrateVoiceCallBubbleWeb(bubbleEl) {
    if (!bubbleEl) return;
    applyVoiceBubbleVisualWeb(bubbleEl);
    if (!bubbleEl.classList.contains("expanded") || !isVoiceSummaryTranslateActiveWeb()) return;

    const lang = resolveWebTitleTargetLanguage().bcp47;
    const summaryBox = bubbleEl.querySelector(".voice-call-summary-box");
    if (!summaryBox) return;

    const batch = [];
    const seen = new Set();
    summaryBox.querySelectorAll("[data-raw-summary]").forEach((el, idx) => {
      const raw = (el.getAttribute("data-raw-summary") || "").trim();
      if (!raw || seen.has(raw)) return;
      if (stepDetailCacheGet("voice_summary", lang, raw)) return;
      if (!needsStepDetailTranslationWeb(raw)) return;
      seen.add(raw);
      batch.push({ id: `vs_${idx}`, kind: "voice_summary", text: raw });
    });
    if (batch.length === 0) return;

    const res = await translateVoiceSummaryOnDemandWeb(batch);
    if (!bubbleEl.isConnected || !isVoiceSummaryTranslateActiveWeb() || Object.keys(res).length === 0) return;
    applyVoiceBubbleVisualWeb(bubbleEl);
  }

  function hydrateOpenVoiceSummariesWeb(rootEl, forceVisualRefresh = false) {
    if (!rootEl) return;
    const active = isVoiceSummaryTranslateActiveWeb();
    if (!active) {
      if (forceVisualRefresh) {
        rootEl.querySelectorAll(".voice-call-bubble").forEach((vb) => {
          applyVoiceBubbleVisualWeb(vb);
        });
      }
      return;
    }
    rootEl.querySelectorAll(".voice-call-bubble").forEach((vb) => {
      applyVoiceBubbleVisualWeb(vb);
      if (vb.classList.contains("expanded")) {
        hydrateVoiceCallBubbleWeb(vb);
      }
    });
  }

  let subagentTrDebounceTimer = 0;

  function hydrateWorkflowAndSubagentTextsWeb(rootEl, forceVisualRefresh = false) {
    if (!rootEl) return;
    const active = isSubagentTranslateActiveWeb();
    const lang = resolveWebTitleTargetLanguage().bcp47;
    const selector = ".workflow-translatable, .subagent-card .subagent-name[data-raw-text], .subagents-row .subagents-name[data-raw-text]";
    const targets = rootEl.querySelectorAll(selector);
    if (!targets || targets.length === 0) return;

    if (!active) {
      if (forceVisualRefresh) {
        targets.forEach((el) => {
          const raw = el.dataset.rawText;
          if (raw !== undefined && el.textContent !== raw) {
            el.textContent = raw;
          }
        });
      }
      return;
    }

    const uncached = [];
    const seen = new Set();
    targets.forEach((el) => {
      const raw = (el.dataset.rawText !== undefined ? el.dataset.rawText : (el.textContent || "")).trim();
      if (!raw) return;
      if (el.dataset.rawText === undefined) el.dataset.rawText = raw;
      const cached = stepDetailCacheGet("subagent", lang, raw);
      if (cached) {
        if (el.textContent !== cached) el.textContent = cached;
        return;
      }
      if (!needsStepDetailTranslationWeb(raw) || seen.has(raw)) return;
      seen.add(raw);
      uncached.push(raw);
    });
    if (uncached.length === 0) return;

    clearTimeout(subagentTrDebounceTimer);
    subagentTrDebounceTimer = setTimeout(async () => {
      if (!isSubagentTranslateActiveWeb()) return;
      const curLang = resolveWebTitleTargetLanguage().bcp47;
      const batch = [];
      const dedup = new Set();
      rootEl.querySelectorAll(selector).forEach((el) => {
        const raw = (el.dataset.rawText ?? "").trim();
        if (!raw || dedup.has(raw)) return;
        const cached = stepDetailCacheGet("subagent", curLang, raw);
        if (cached) {
          if (el.textContent !== cached) el.textContent = cached;
          return;
        }
        if (!needsStepDetailTranslationWeb(raw)) return;
        dedup.add(raw);
        batch.push({ id: `sa_${batch.length}`, kind: "subagent", text: raw });
      });
      if (batch.length === 0) return;
      const cid = typeof activeCascadeId === "string" ? activeCascadeId : "";
      const res = await translateStepDetailsOnDemandWeb(batch, false, {
        allowSubagentGate: true,
        sourceModule: "web.subagent_workflow",
        cascadeId: cid,
      });
      if (!isSubagentTranslateActiveWeb() || Object.keys(res).length === 0) return;
      const applyToRoot = (scope) => {
        if (!scope) return;
        scope.querySelectorAll(selector).forEach((el) => {
          const raw = (el.dataset.rawText ?? "").trim();
          if (!raw) return;
          const tr = stepDetailCacheGet("subagent", curLang, raw);
          if (tr && el.textContent !== tr) el.textContent = tr;
        });
      };
      applyToRoot(rootEl);
      applyToRoot(document.getElementById("subagents-card"));
    }, 120);
  }

  function hydrateOpenStepDetailsWeb(rootEl, forceVisualRefresh = false) {
    if (!rootEl) return;
    hydrateOpenVoiceSummariesWeb(rootEl, forceVisualRefresh);
    hydrateWorkflowAndSubagentTextsWeb(rootEl, forceVisualRefresh);
    if (forceVisualRefresh) {
      hydrateWorkflowAndSubagentTextsWeb(document.getElementById("subagents-card"), true);
    }
    const active = isStepDetailTranslateActiveWeb();
    const lang = resolveWebTitleTargetLanguage().bcp47;

    if (!active) {
      if (forceVisualRefresh) {
        rootEl.querySelectorAll(".desktop-translatable-title").forEach((el) => {
          if (el.dataset.rawTitle !== undefined && el.textContent !== el.dataset.rawTitle) {
            el.textContent = el.dataset.rawTitle;
          }
        });
        rootEl.querySelectorAll(".desktop-thinking-row, .desktop-step-expandable").forEach((d) => {
          updateStepDetailBlockVisualWeb(d);
        });
      }
      return;
    }

    // 1. Update visible titles + schedule uncached titles inside open accordions
    let hasOpenGroup = false;
    rootEl.querySelectorAll(".tool-batch-accordion[open], .focus-tool-row[open]").forEach((grp) => {
      hasOpenGroup = true;
      grp.querySelectorAll(".desktop-translatable-title").forEach((el) => {
        const raw = (el.dataset.rawTitle ?? el.textContent ?? "").trim();
        if (el.dataset.rawTitle === undefined) el.dataset.rawTitle = raw;
        const cached = stepDetailCacheGet("tool_title", lang, raw);
        if (cached && el.textContent !== cached) el.textContent = cached;
      });
    });
    if (hasOpenGroup) scheduleOpenToolTitlesTranslationWeb(rootEl);

    // 2. Hydrate & schedule open thinking rows and expandable tool markdown rows
    rootEl.querySelectorAll(".desktop-thinking-row[open]").forEach((d) => {
      if (!isDetailsVisiblyExpandedWeb(d)) return;
      updateStepDetailBlockVisualWeb(d);
      scheduleThinkingRowTranslationWeb(d, false);
    });
    rootEl.querySelectorAll(".desktop-step-expandable[open]").forEach((d) => {
      if (!isDetailsVisiblyExpandedWeb(d)) return;
      updateStepDetailBlockVisualWeb(d);
      scheduleToolMarkdownTranslationWeb(d, false);
    });
  }

  function resolveWebTitleTargetLanguage() {
    let storedLang = "";
    try { storedLang = localStorage.getItem("antigravity_language") || ""; } catch (_) {}
    const pref = window.I18n?.getPreference?.() || storedLang || "system";
    if (pref === "en") return { kind: "en", bcp47: "en", englishName: "English", isEnglish: true };
    if (pref === "zh-Hant") return { kind: "zh-Hant", bcp47: "zh-Hant", englishName: "Traditional Chinese", isEnglish: false };
    if (pref === "zh-CN") return { kind: "zh-Hans", bcp47: "zh-Hans", englishName: "Simplified Chinese", isEnglish: false };
    if (pref === "ja") return { kind: "ja", bcp47: "ja", englishName: "Japanese", isEnglish: false };
    if (pref === "tr") return { kind: "tr", bcp47: "tr", englishName: "Turkish", isEnglish: false };
    if (pref === "vi") return { kind: "vi", bcp47: "vi", englishName: "Vietnamese", isEnglish: false };
    if (pref === "ko") return { kind: "ko", bcp47: "ko", englishName: "Korean", isEnglish: false };
    if (pref === "pt-BR") return { kind: "pt-BR", bcp47: "pt-BR", englishName: "Brazilian Portuguese", isEnglish: false };
    if (pref === "ru") return { kind: "ru", bcp47: "ru", englishName: "Russian", isEnglish: false };
    if (pref === "es") return { kind: "es", bcp47: "es", englishName: "Spanish", isEnglish: false };
    if (pref === "de") return { kind: "de", bcp47: "de", englishName: "German", isEnglish: false };
    if (pref === "fr") return { kind: "fr", bcp47: "fr", englishName: "French", isEnglish: false };
    if (pref === "id" || pref === "in") return { kind: "id", bcp47: "id", englishName: "Indonesian", isEnglish: false };
    if (pref === "th") return { kind: "th", bcp47: "th", englishName: "Thai", isEnglish: false };
    if (pref === "it") return { kind: "it", bcp47: "it", englishName: "Italian", isEnglish: false };
    if (pref === "pl") return { kind: "pl", bcp47: "pl", englishName: "Polish", isEnglish: false };
    if (pref === "ar") return { kind: "ar", bcp47: "ar", englishName: "Arabic", isEnglish: false };
    if (pref === "uk") return { kind: "uk", bcp47: "uk", englishName: "Ukrainian", isEnglish: false };
    if (pref === "he" || pref === "iw") return { kind: "he", bcp47: "he", englishName: "Hebrew", isEnglish: false };
    if (pref === "ms") return { kind: "ms", bcp47: "ms", englishName: "Malay", isEnglish: false };

    const raw = (
      (navigator.languages && navigator.languages[0]) ||
      navigator.language ||
      "en"
    ).replace(/_/g, "-").trim();
    const lower = raw.toLowerCase();
    if (lower === "en" || lower.startsWith("en-")) {
      return { kind: "en", bcp47: "en", englishName: "English", isEnglish: true };
    }
    if (lower.startsWith("zh-hant") || lower.startsWith("zh-tw") || lower.startsWith("zh-hk") || lower.startsWith("zh-mo")) {
      return { kind: "zh-Hant", bcp47: "zh-Hant", englishName: "Traditional Chinese", isEnglish: false };
    }
    if (lower === "zh" || lower.startsWith("zh-")) {
      return { kind: "zh-Hans", bcp47: "zh-Hans", englishName: "Simplified Chinese", isEnglish: false };
    }
    if (lower === "ja" || lower.startsWith("ja-")) {
      return { kind: "ja", bcp47: "ja", englishName: "Japanese", isEnglish: false };
    }
    if (lower === "tr" || lower.startsWith("tr-")) {
      return { kind: "tr", bcp47: "tr", englishName: "Turkish", isEnglish: false };
    }
    if (lower === "vi" || lower.startsWith("vi-")) {
      return { kind: "vi", bcp47: "vi", englishName: "Vietnamese", isEnglish: false };
    }
    if (lower === "ko" || lower.startsWith("ko-")) {
      return { kind: "ko", bcp47: "ko", englishName: "Korean", isEnglish: false };
    }
    if (lower === "pt" || lower.startsWith("pt-")) {
      return { kind: "pt-BR", bcp47: "pt-BR", englishName: "Brazilian Portuguese", isEnglish: false };
    }
    if (lower === "ru" || lower.startsWith("ru-")) {
      return { kind: "ru", bcp47: "ru", englishName: "Russian", isEnglish: false };
    }
    if (lower === "es" || lower.startsWith("es-")) {
      return { kind: "es", bcp47: "es", englishName: "Spanish", isEnglish: false };
    }
    if (lower === "de" || lower.startsWith("de-")) {
      return { kind: "de", bcp47: "de", englishName: "German", isEnglish: false };
    }
    if (lower === "fr" || lower.startsWith("fr-")) {
      return { kind: "fr", bcp47: "fr", englishName: "French", isEnglish: false };
    }
    if (lower === "id" || lower.startsWith("id-") || lower === "in" || lower.startsWith("in-")) {
      return { kind: "id", bcp47: "id", englishName: "Indonesian", isEnglish: false };
    }
    if (lower === "th" || lower.startsWith("th-")) {
      return { kind: "th", bcp47: "th", englishName: "Thai", isEnglish: false };
    }
    if (lower === "it" || lower.startsWith("it-")) {
      return { kind: "it", bcp47: "it", englishName: "Italian", isEnglish: false };
    }
    if (lower === "pl" || lower.startsWith("pl-")) {
      return { kind: "pl", bcp47: "pl", englishName: "Polish", isEnglish: false };
    }
    if (lower === "ar" || lower.startsWith("ar-")) {
      return { kind: "ar", bcp47: "ar", englishName: "Arabic", isEnglish: false };
    }
    if (lower === "uk" || lower.startsWith("uk-")) {
      return { kind: "uk", bcp47: "uk", englishName: "Ukrainian", isEnglish: false };
    }
    if (lower === "he" || lower.startsWith("he-") || lower === "iw" || lower.startsWith("iw-")) {
      return { kind: "he", bcp47: "he", englishName: "Hebrew", isEnglish: false };
    }
    if (lower === "ms" || lower.startsWith("ms-")) {
      return { kind: "ms", bcp47: "ms", englishName: "Malay", isEnglish: false };
    }
    const base = lower.split("-")[0] || lower;
    let displayName = raw;
    try {
      if (typeof Intl !== "undefined" && typeof Intl.DisplayNames === "function") {
        const dn = new Intl.DisplayNames(["en"], { type: "language" });
        displayName = dn.of(base) || dn.of(raw) || raw;
      }
    } catch (_) {}
    if (displayName) {
      displayName = displayName.charAt(0).toUpperCase() + displayName.slice(1);
    }
    return { kind: "other", bcp47: raw || base, englishName: displayName || raw, isEnglish: false };
  }

  function p4AI(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms) {
    return window.I18n?.pick
      ? window.I18n.pick(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms)
      : (window.I18n?.isZhHant?.() ? zhHant : (window.I18n?.isZhHans?.() ? zhHans : (window.I18n?.isJa?.() ? ja : (window.I18n?.isTr?.() ? (tr || en) : (window.I18n?.isVi?.() ? (vi || en) : (window.I18n?.isKo?.() ? (ko || en) : (window.I18n?.isPtBR?.() ? (ptBR || en) : (window.I18n?.isRu?.() ? (ru || en) : (window.I18n?.isEs?.() ? (es || en) : (window.I18n?.isDe?.() ? (de || en) : (window.I18n?.isFr?.() ? (fr || en) : (window.I18n?.isId?.() ? (id || en) : (window.I18n?.isTh?.() ? (th || en) : (window.I18n?.isIt?.() ? (it || en) : (window.I18n?.isPl?.() ? (pl || en) : (window.I18n?.isAr?.() ? (ar || en) : (window.I18n?.isUk?.() ? (uk || en) : (window.I18n?.isHe?.() ? (he || en) : (window.I18n?.isMs?.() ? (ms || en) : en)))))))))))))))))));
  }

  function localizeAIAssistProviderNameWeb(spec) {
    const id = String(spec?.id || "").trim().toLowerCase();
    if (id === "builtin") {
      return p4AI("Antigravity 内置", "Antigravity 內建", "Antigravity Built-in", "Antigravity 内蔵", "Antigravity Yerleşik", "Tích hợp Antigravity", "Antigravity 내장", "Integrado ao Antigravity", "Встроенный Antigravity", "Integrado en Antigravity", "Antigravity integriert", "Antigravity intégré", "Bawaan Antigravity", "Antigravity ในตัว", "Antigravity integrato", "Wbudowany Antigravity", "Antigravity المدمج", "Вбудований Antigravity", "Antigravity מובנה", "Antigravity Terbina Dalam");
    }
    if (id === "gemini") {
      return p4AI("Gemini 官方 API", "Gemini 官方 API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API");
    }
    if (id === "openai") {
      return p4AI("OpenAI 兼容接口", "OpenAI 相容 API", "OpenAI-Compatible API", "OpenAI 互換 API", "OpenAI Uyumlu API", "API tương thích OpenAI", "OpenAI 호환 API", "API compatível com OpenAI", "OpenAI-совместимый API", "API compatible con OpenAI", "OpenAI-kompatible API", "API compatible OpenAI", "API Kompatibel OpenAI", "API ที่รองรับ OpenAI", "API compatibile OpenAI", "API zgodne z OpenAI", "API متوافق مع OpenAI", "OpenAI-сумісний API", "API תואם OpenAI", "API Serasi OpenAI");
    }
    if (id === "anthropic") {
      return "Anthropic Claude API";
    }
    if (id === "youdao") {
      return p4AI("有道智云", "有道智雲", "Youdao Translate", "Youdao 翻訳", "Youdao Çeviri", "Youdao Dịch", "Youdao 번역", "Youdao Tradutor", "Youdao Переводчик", "Traductor Youdao", "Youdao Übersetzer", "Youdao Traduction", "Youdao Terjemahan", "Youdao แปลภาษา", "Youdao Traduttore", "Tłumacz Youdao", "ترجمة Youdao", "Перекладач Youdao", "תרגום Youdao", "Terjemahan Youdao");
    }
    if (id === "openai_mt") {
      return p4AI("OpenAI 兼容翻译模型", "OpenAI 相容翻譯模型", "OpenAI-Compatible MT", "OpenAI 互換翻訳モデル", "OpenAI Uyumlu Çeviri Modeli", "Mô hình dịch tương thích OpenAI", "OpenAI 호환 번역 모델", "MT compatível com OpenAI", "OpenAI-совместимый переводчик", "MT compatible con OpenAI", "OpenAI-kompatibles Übersetzungsmodell", "MT compatible OpenAI", "MT Kompatibel OpenAI", "โมเดลแปลภาษาเข้ากันได้กับ OpenAI", "MT compatibile OpenAI", "MT zgodny z OpenAI", "نموذج ترجمة متوافق مع OpenAI", "OpenAI-сумісний перекладач", "מודל תרגום תואם OpenAI", "Model Terjemahan Serasi OpenAI");
    }
    return spec?.name || id;
  }

  const aiAssistHeaders = { "X-MGY-AI-Assist-Capabilities": "translation-providers-v1,translation-providers-v2,translation-providers-v3" };

  function getAIAssistProvidersWeb(target = "assist") {
    return allAIAssistProvidersWeb().filter((spec) => target === "translate" || !spec.translationOnly);
  }

  function engineSpecWeb(draft) {
    return getAIAssistProvidersWeb(draft.target).find((spec) => spec.id === draft.mode);
  }

  function activeMachineNameWeb() {
    if (!aiAssistState.translateAvailable) return "";
    const spec = aiAssistState.providers.find((item) => item.id === aiAssistState.prefs.translateEngineMode);
    if (!spec?.translationOnly) return "";
    const baseName = localizeAIAssistProviderNameWeb(spec) || aiAssistState.translateModelName || spec.id;
    const mdl = String(aiAssistState.prefs.translateCustomModel || "").trim();
    return spec.usesModel && mdl ? `${baseName} · ${mdl}` : baseName;
  }

  function allAIAssistProvidersWeb() {
    if (Array.isArray(aiAssistState.providers) && aiAssistState.providers.length > 0) {
      return aiAssistState.providers;
    }
    return [
      {
        id: "openai",
        name: p4AI("OpenAI 兼容接口", "OpenAI 相容 API", "OpenAI-Compatible API", "OpenAI 互換 API", "OpenAI Uyumlu API", "API tương thích OpenAI", "OpenAI 호환 API", "API compatível com OpenAI", "OpenAI-совместимый API", "API compatible con OpenAI", "OpenAI-kompatible API", "API compatible OpenAI", "API Kompatibel OpenAI", "API ที่รองรับ OpenAI", "API compatibile OpenAI", "API zgodne z OpenAI", "API متوافق مع OpenAI", "OpenAI-сумісний API", "API תואם OpenAI", "API Serasi OpenAI"),
        defaultBaseUrl: "https://api.openai.com/v1",
        defaultModel: "gpt-6-luna",
        keyPlaceholder: "sk-...",
        recommendedModels: ["gpt-6-luna", "deepseek-flash", "qwen3.8-flash", "glm-5.3-flashx"],
        endpointPresets: [],
        supportsModelFetch: true,
        requiresApiKey: true,
      },
      {
        id: "gemini",
        name: p4AI("Gemini 官方 API", "Gemini 官方 API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API"),
        defaultBaseUrl: "https://generativelanguage.googleapis.com",
        defaultModel: "gemini-flash-lite-latest",
        keyPlaceholder: "AIza...",
        recommendedModels: ["gemini-flash-lite-latest", "gemini-3.8-flash", "gemini-flash-latest"],
        endpointPresets: [],
        supportsModelFetch: true,
        requiresApiKey: true,
      },
      {
        id: "anthropic",
        name: "Anthropic Claude API",
        defaultBaseUrl: "https://api.anthropic.com",
        defaultModel: "claude-haiku-5-5",
        keyPlaceholder: "sk-ant-...",
        recommendedModels: ["claude-haiku-5-5", "claude-sonnet-5-5"],
        endpointPresets: [],
        supportsModelFetch: true,
        requiresApiKey: true,
      },
      {
        id: "builtin",
        name: p4AI("Antigravity 内置", "Antigravity 內建", "Antigravity Built-in", "Antigravity 内蔵", "Antigravity Yerleşik", "Tích hợp Antigravity", "Antigravity 내장", "Integrado ao Antigravity", "Встроенный Antigravity", "Integrado en Antigravity", "Antigravity integriert", "Antigravity intégré", "Bawaan Antigravity", "Antigravity ในตัว", "Antigravity integrato", "Wbudowany Antigravity", "Antigravity المدمج", "Вбудований Antigravity", "Antigravity מובנה", "Antigravity Terbina Dalam"),
        defaultBaseUrl: "",
        defaultModel: "",
        keyPlaceholder: "",
        recommendedModels: [],
        endpointPresets: [],
        supportsModelFetch: false,
        requiresApiKey: false,
      },
    ].map(normalizeProviderWeb);
  }

  function isKeyPairSpecWeb(spec) {
    return Boolean(spec && (spec.credentialFormat === "app_key_secret" || spec.id === "youdao"));
  }

  function normalizeProviderWeb(spec) {
    const custom = spec.id !== "builtin";
    const id = String(spec.id || "").trim().toLowerCase();
    const translationOnly = spec.translationOnly === true;
    const acceptsApiKey = spec.acceptsApiKey ?? custom;
    const category = spec.category || (
      id === "openai_mt"
        ? "dedicated_mt"
        : (translationOnly ? (acceptsApiKey ? "machine_api" : "machine_free") : "llm")
    );
    return {
      ...spec,
      category,
      translationOnly,
      usesModel: spec.usesModel ?? custom,
      usesBaseUrl: spec.usesBaseUrl ?? custom,
      acceptsApiKey,
    };
  }

  function originSlotKeyWeb(mode, baseUrl) {
    const m = String(mode || "").trim().toLowerCase() || "openai";
    if (m === "builtin" || m === "inherit") return "";
    const providers = allAIAssistProvidersWeb();
    const spec = providers.find((item) => item.id === m);
    if (!spec?.acceptsApiKey) return "";
    if (m === "deepl" && !String(baseUrl || "").trim()) {
      const slots = aiAssistState.savedKeySlots;
      const free = "deepl|https://api-free.deepl.com";
      const pro = "deepl|https://api.deepl.com";
      return slots[free] && !slots[pro] ? free : pro;
    }
    const fallbackUrl = spec?.defaultBaseUrl || (
      m === "gemini" ? "https://generativelanguage.googleapis.com"
        : m === "openai" ? "https://api.openai.com/v1"
          : m === "anthropic" ? "https://api.anthropic.com"
            : ""
    );
    const effective = String(baseUrl || "").trim() || fallbackUrl;
    if (!effective) return "";
    try {
      const u = new URL(effective);
      const scheme = u.protocol.replace(":", "").toLowerCase();
      if (scheme !== "http" && scheme !== "https") return "";
      const rawHost = (u.hostname || "").toLowerCase().trim();
      if (!rawHost) return "";
      const host = rawHost.includes(":") && !rawHost.startsWith("[") ? `[${rawHost}]` : rawHost;
      const port = u.port || "";
      const includePort = Boolean(port) && !((scheme === "https" && port === "443") || (scheme === "http" && port === "80"));
      const origin = includePort ? `${scheme}://${host}:${port}` : `${scheme}://${host}`;
      return `${m}|${origin}`;
    } catch (_) {
      return "";
    }
  }

  function clearKeySlotWeb(mode, baseUrl) {
    // 激活的 DeepL 清空地址再删密钥时，网关按原地址删；普通保存仍按 Free/Pro 自动选择。
    if (mode === "deepl" && !String(baseUrl || "").trim() && aiAssistState.prefs.translateEngineMode === mode) {
      baseUrl = aiAssistState.prefs.translateCustomBaseUrl || "https://api.deepl.com";
    }
    return originSlotKeyWeb(mode, baseUrl);
  }

  function getSavedMaskedKeyForSlotWeb(mode, baseUrl, target = "assist", useActiveFallback = true) {
    if (!getAIAssistProvidersWeb(target).some((spec) => spec.id === mode && spec.acceptsApiKey)) return "";
    const slot = useActiveFallback ? clearKeySlotWeb(mode, baseUrl) : originSlotKeyWeb(mode, baseUrl);
    const slots = aiAssistState.savedKeySlots || {};
    if (slot && typeof slots[slot] === "string" && slots[slot].trim()) {
      return slots[slot].trim();
    }
    if (Object.keys(slots).length === 0) {
      if (target === "translate" && aiAssistState.translateHasCustomApiKey) {
        const activeMode = String(aiAssistState.prefs.translateEngineMode || "").trim().toLowerCase();
        const activeSlot = clearKeySlotWeb(activeMode, aiAssistState.prefs.translateCustomBaseUrl);
        if (slot && slot === activeSlot) {
          return aiAssistState.translateMaskedApiKey || "••••••••";
        }
      }
      if (aiAssistState.hasCustomApiKey) {
        const activeMode = String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() || "openai";
        const activeSlot = originSlotKeyWeb(activeMode, aiAssistState.prefs.customBaseUrl);
        if (slot && slot === activeSlot) {
          return aiAssistState.maskedApiKey || "••••••••";
        }
      }
    }
    return "";
  }

  function getSavedProfileWeb(mode, target = "assist") {
    const m = String(mode || "").trim().toLowerCase();
    if (!m || m === "builtin" || m === "inherit") return null;
    if (target === "translate") {
      const savedTrMode = String(aiAssistState.prefs.translateEngineMode || "").trim().toLowerCase();
      if (m === savedTrMode) {
        const u = String(aiAssistState.prefs.translateCustomBaseUrl || "").trim();
        const mod = String(aiAssistState.prefs.translateCustomModel || "").trim();
        const proto = m === "openai_mt" ? String(aiAssistState.prefs.translationProtocol || "").trim() : "";
        if (u || mod || proto) return { baseUrl: u, model: mod, protocol: proto };
      }
      const trProf = aiAssistState.translateProviderProfiles && aiAssistState.translateProviderProfiles[m];
      if (trProf && (String(trProf.baseUrl || "").trim() || String(trProf.model || "").trim() || String(trProf.protocol || "").trim())) {
        return { baseUrl: String(trProf.baseUrl || "").trim(), model: String(trProf.model || "").trim(), protocol: String(trProf.protocol || "").trim() };
      }
    }
    const savedMode = String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() || "openai";
    if (m === savedMode) {
      const u = String(aiAssistState.prefs.customBaseUrl || "").trim();
      const mod = String(aiAssistState.prefs.customModel || "").trim();
      if (u || mod) return { baseUrl: u, model: mod, protocol: "" };
    }
    const prof = aiAssistState.providerProfiles && aiAssistState.providerProfiles[m];
    if (prof && (String(prof.baseUrl || "").trim() || String(prof.model || "").trim())) {
      return { baseUrl: String(prof.baseUrl || "").trim(), model: String(prof.model || "").trim(), protocol: "" };
    }
    return null;
  }

  function getSavedSlotProfileWeb(mode, baseUrl, target = "assist") {
    const m = String(mode || "").trim().toLowerCase();
    if (!m || m === "builtin" || m === "inherit") return null;
    const slot = originSlotKeyWeb(m, baseUrl);
    if (!slot) return null;
    const channelProf = getSavedProfileWeb(m, target);
    if (channelProf && originSlotKeyWeb(m, channelProf.baseUrl) === slot) {
      return channelProf;
    }
    const prof = aiAssistState.slotProfiles && aiAssistState.slotProfiles[slot];
    if (prof && (String(prof.baseUrl || "").trim() || String(prof.model || "").trim() || String(prof.protocol || "").trim())) {
      return { baseUrl: String(prof.baseUrl || "").trim(), model: String(prof.model || "").trim(), protocol: String(prof.protocol || "").trim() };
    }
    return null;
  }

  function getEngineSummaryLabelWeb() {
    if (aiAssistState.usingCustomEngine) {
      const m = String(aiAssistState.prefs.customModel || "").trim();
      if (m) return m;
      return aiAssistState.modelName || p4AI("自有 API", "自訂 API", "Custom API", "カスタム API", "Özel API", "API tùy chỉnh", "사용자 지정 API", "API própria", "Свой API", "API propia", "Eigene API", "API personnalisée", "API Kustom", "API กำหนดเอง", "API personalizzata", "Własne API", "API مخصص", "Власний API", "API מותאם", "API Tersuai");
    }
    if (String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() === "builtin") {
      return p4AI("Antigravity 内置", "Antigravity 內建", "Antigravity Built-in", "Antigravity 内蔵", "Antigravity Yerleşik", "Tích hợp Antigravity", "Antigravity 내장", "Integrado ao Antigravity", "Встроенный Antigravity", "Integrado en Antigravity", "Antigravity integriert", "Antigravity intégré", "Bawaan Antigravity", "Antigravity ในตัว", "Antigravity integrato", "Wbudowany Antigravity", "Antigravity المدمج", "Вбудований Antigravity", "Antigravity מובנה", "Antigravity Terbina Dalam");
    }
    return p4AI("未配置 API", "未設定 API", "API Not Configured", "API 未設定", "API Yapılandırılmadı", "Chưa cấu hình API", "API 미설정", "API não configurada", "API не настроен", "API sin configurar", "API nicht konfiguriert", "API non configurée", "API belum diatur", "ยังไม่ตั้งค่า API", "API non configurata", "API nieskonfigurowane", "API غير مهيأ", "API не налаштовано", "API לא הוגדר", "API Belum Dikonfigurasi");
  }

  function getFollowAssistOptionLabelWeb() {
    return p4AI("跟随智能辅助引擎", "跟隨智慧輔助引擎", "Follow AI Assist Engine", "AI アシストエンジンに追従", "AI Yardım Motorunu İzle", "Theo động cơ Trợ lý AI", "AI 어시스트 엔진 따르기", "Seguir Motor do Assistente de IA", "Как у ИИ-ассистента", "Seguir motor del asistente IA", "KI-Assistent-Engine übernehmen", "Suivre le moteur de l'assistant IA", "Ikuti Mesin Asisten AI", "ใช้ตามเอนจินผู้ช่วย AI", "Segui motore Assistente AI", "Jak silnik Asystenta AI", "متابعة محرك مساعد AI", "Як у ШІ-помічника", "עקוב אחר מנוע עוזר AI", "Ikut Enjin Pembantu AI");
  }

  function getTranslateEngineSummaryLabelWeb(includeResolved = false) {
    const trMode = String(aiAssistState.prefs.translateEngineMode || "").trim().toLowerCase();
    if (!trMode || trMode === "inherit") {
      const followShort = p4AI("跟随智能辅助", "跟隨智慧輔助", "Follow AI Assist", "AI アシストに追従", "AI Yardımı İzle", "Theo Trợ lý AI", "AI 어시스트 따름", "Seguir IA", "Как у ИИ", "Seguir a IA", "Wie KI-Assistent", "Suit Assistant IA", "Ikuti Asisten AI", "ตามผู้ช่วย AI", "Segue AI", "Jak Asystent AI", "يتبع مساعد AI", "Як у ШІ", "עוקב אחר AI", "Ikut Pembantu AI");
      if (!includeResolved) return followShort;
      return `${followShort} · ${getEngineSummaryLabelWeb()}`;
    }
    const machineName = activeMachineNameWeb();
    if (machineName) return machineName;
    if (aiAssistState.translateUsingCustomEngine) {
      const m = String(aiAssistState.prefs.translateCustomModel || "").trim();
      if (m) return m;
      return aiAssistState.translateModelName || p4AI("自有 API", "自訂 API", "Custom API", "カスタム API", "Özel API", "API tùy chỉnh", "사용자 지정 API", "API própria", "Свой API", "API propia", "Eigene API", "API personnalisée", "API Kustom", "API กำหนดเอง", "API personalizzata", "Własne API", "API مخصص", "Власний API", "API מותאם", "API Tersuai");
    }
    if (trMode === "builtin") {
      return p4AI("Antigravity 内置", "Antigravity 內建", "Antigravity Built-in", "Antigravity 内蔵", "Antigravity Yerleşik", "Tích hợp Antigravity", "Antigravity 내장", "Integrado ao Antigravity", "Встроенный Antigravity", "Integrado en Antigravity", "Antigravity integriert", "Antigravity intégré", "Bawaan Antigravity", "Antigravity ในตัว", "Antigravity integrato", "Wbudowany Antigravity", "Antigravity المدمج", "Вбудований Antigravity", "Antigravity מובנה", "Antigravity Terbina Dalam");
    }
    return p4AI("未配置 API", "未設定 API", "API Not Configured", "API 未設定", "API Yapılandırılmadı", "Chưa cấu hình API", "API 미설정", "API não configurada", "API не настроен", "API sin configurar", "API nicht konfiguriert", "API non configurée", "API belum diatur", "ยังไม่ตั้งค่า API", "API non configurata", "API nieskonfigurowane", "API غير مهيأ", "API не налаштовано", "API לא הוגדר", "API Belum Dikonfigurasi");
  }

  function originSlotKeyDictationWeb(baseUrl) {
    const raw = String(baseUrl || "").trim();
    if (!raw) return "";
    try {
      const u = new URL(raw);
      const scheme = u.protocol.replace(":", "").toLowerCase();
      if (scheme !== "http" && scheme !== "https") return "";
      const rawHost = (u.hostname || "").toLowerCase().trim();
      if (!rawHost) return "";
      const host = rawHost.includes(":") && !rawHost.startsWith("[") ? `[${rawHost}]` : rawHost;
      const port = u.port || "";
      const includePort = Boolean(port) && !((scheme === "https" && port === "443") || (scheme === "http" && port === "80"));
      const origin = includePort ? `${scheme}://${host}:${port}` : `${scheme}://${host}`;
      return `openai_stt|${origin}`;
    } catch (_) {
      return "";
    }
  }

  function getSavedDictationMaskedKeyWeb(baseUrl) {
    const slot = originSlotKeyDictationWeb(baseUrl);
    const slots = aiAssistState.savedKeySlots || {};
    if (slot && typeof slots[slot] === "string" && slots[slot].trim()) {
      return slots[slot].trim();
    }
    if (aiAssistState.dictationHasCustomApiKey) {
      const activeSlot = originSlotKeyDictationWeb(aiAssistState.prefs.dictationBaseUrl);
      if (slot && slot === activeSlot) {
        return aiAssistState.dictationMaskedApiKey || "••••••••";
      }
    }
    return "";
  }

  function originSlotKeyDictationRefineWeb(baseUrl) {
    const raw = String(baseUrl || "").trim();
    if (!raw) return "";
    try {
      const u = new URL(raw);
      const scheme = (u.protocol || "").replace(/:$/, "").toLowerCase();
      if (scheme !== "http" && scheme !== "https") return "";
      const rawHost = (u.hostname || "").toLowerCase();
      if (!rawHost) return "";
      const host = rawHost.includes(":") && !rawHost.startsWith("[") ? `[${rawHost}]` : rawHost;
      const port = u.port || "";
      const includePort = Boolean(port) && !((scheme === "https" && port === "443") || (scheme === "http" && port === "80"));
      const origin = includePort ? `${scheme}://${host}:${port}` : `${scheme}://${host}`;
      return `dictation_refine|${origin}`;
    } catch (_) {
      return "";
    }
  }

  function getSavedDictationRefineMaskedKeyWeb(baseUrl) {
    const slot = originSlotKeyDictationRefineWeb(baseUrl);
    const slots = aiAssistState.savedKeySlots || {};
    if (slot && typeof slots[slot] === "string" && slots[slot].trim()) {
      return slots[slot].trim();
    }
    if (aiAssistState.dictationRefineHasCustomApiKey) {
      const activeSlot = originSlotKeyDictationRefineWeb(aiAssistState.prefs.dictationRefineBaseUrl);
      if (slot && slot === activeSlot) {
        return aiAssistState.dictationRefineMaskedApiKey || "••••••••";
      }
    }
    return "";
  }

  function isKeyOptionalSTTEndpointWeb(baseUrl) {
    const raw = String(baseUrl || "").trim();
    if (!raw) return true;
    try {
      const u = new URL(raw);
      const h = (u.hostname || "").toLowerCase().replace(/^\[|\]$/g, "");
      if (!h) return true;
      if (h === "localhost" || h === "127.0.0.1" || h === "::1" || h === "0.0.0.0") return true;
      if (h.endsWith(".local") || h.endsWith(".lan") || h.endsWith(".ts.net")) return true;
      if (h.startsWith("10.") || h.startsWith("192.168.") || h.startsWith("127.")) return true;
      const m172 = h.match(/^172\.(\d+)\./);
      if (m172 && Number(m172[1]) >= 16 && Number(m172[1]) <= 31) return true;
      const m100 = h.match(/^100\.(\d+)\./);
      if (m100 && Number(m100[1]) >= 64 && Number(m100[1]) <= 127) return true;
      return false;
    } catch (_) {
      return true;
    }
  }

  function getDictationSummaryLabelWeb() {
    const mode = String(aiAssistState.prefs.dictationEngineMode || "").trim().toLowerCase();
    if (aiAssistState.dictationUsingCustomEngine) {
      return aiAssistState.dictationDisplayName || String(aiAssistState.prefs.dictationModel || "").trim() || t("自定义 OpenAI 兼容 STT");
    }
    if (mode === "openai_stt") {
      return t("未配置 STT");
    }
    return t("Antigravity 原生");
  }

  function applyAIAssistStatusResponse(data) {
    if (!data || typeof data !== "object") return;
    if (data.prefs && typeof data.prefs === "object") {
      aiAssistState.prefs = {
        ...aiAssistState.prefs,
        ...data.prefs,
        // Explicitly default omitempty scope/paths and translate override fields when absent so cross-device resets always clear stale client state.
        postCompactRehydrateScope: typeof data.prefs.postCompactRehydrateScope === "string"
          ? data.prefs.postCompactRehydrateScope
          : "",
        postCompactRehydratePaths: Array.isArray(data.prefs.postCompactRehydratePaths)
          ? data.prefs.postCompactRehydratePaths
          : [],
        autoCompactMode: typeof data.prefs.autoCompactMode === "string" && data.prefs.autoCompactMode.trim()
          ? data.prefs.autoCompactMode.trim().toLowerCase()
          : "off",
        autoCompactThresholdPercent: Number.isFinite(Number(data.prefs.autoCompactThresholdPercent)) && Number(data.prefs.autoCompactThresholdPercent) > 0
          ? Number(data.prefs.autoCompactThresholdPercent)
          : 75,
        autoCompactThresholdTokens: data.prefs.autoCompactThresholdTokens === 0
          ? 0
          : (Number.isFinite(Number(data.prefs.autoCompactThresholdTokens)) && Number(data.prefs.autoCompactThresholdTokens) > 0
            ? Number(data.prefs.autoCompactThresholdTokens)
            : 200000),
        autoCompactSettleSec: Number.isFinite(Number(data.prefs.autoCompactSettleSec)) && Number(data.prefs.autoCompactSettleSec) > 0
          ? Number(data.prefs.autoCompactSettleSec)
          : 90,
        autoCompactIdleEnabled: Boolean(data.prefs.autoCompactIdleEnabled),
        autoCompactIdleMinutes: Number.isFinite(Number(data.prefs.autoCompactIdleMinutes)) && Number(data.prefs.autoCompactIdleMinutes) > 0
          ? Number(data.prefs.autoCompactIdleMinutes)
          : 15,
        autoCompactIdleMinTokens: Number.isFinite(Number(data.prefs.autoCompactIdleMinTokens)) && Number(data.prefs.autoCompactIdleMinTokens) > 0
          ? Number(data.prefs.autoCompactIdleMinTokens)
          : 120000,
        translateEngineMode: typeof data.prefs.translateEngineMode === "string"
          ? data.prefs.translateEngineMode
          : "",
        translateCustomBaseUrl: typeof data.prefs.translateCustomBaseUrl === "string"
          ? data.prefs.translateCustomBaseUrl
          : "",
        translateCustomModel: typeof data.prefs.translateCustomModel === "string"
          ? data.prefs.translateCustomModel
          : "",
        dictationEngineMode: typeof data.prefs.dictationEngineMode === "string"
          ? data.prefs.dictationEngineMode
          : "",
        dictationBaseUrl: typeof data.prefs.dictationBaseUrl === "string"
          ? data.prefs.dictationBaseUrl
          : "",
        dictationModel: typeof data.prefs.dictationModel === "string"
          ? data.prefs.dictationModel
          : "",
        dictationLanguage: typeof data.prefs.dictationLanguage === "string"
          ? data.prefs.dictationLanguage
          : "",
        dictationPrompt: typeof data.prefs.dictationPrompt === "string"
          ? data.prefs.dictationPrompt
          : "",
        dictationRefineEnabled: Boolean(data.prefs.dictationRefineEnabled),
        dictationRefineEngineMode: typeof data.prefs.dictationRefineEngineMode === "string"
          ? data.prefs.dictationRefineEngineMode
          : "",
        dictationRefineBaseUrl: typeof data.prefs.dictationRefineBaseUrl === "string"
          ? data.prefs.dictationRefineBaseUrl
          : "",
        dictationRefineModel: typeof data.prefs.dictationRefineModel === "string"
          ? data.prefs.dictationRefineModel
          : "",
        dictationTrailingPunctuation: Boolean(data.prefs.dictationTrailingPunctuation),
      };
    }
    aiAssistState.engineSchemaVersion = Number(data.engineSchemaVersion) || 1;
    aiAssistState.modelName = typeof data.modelName === "string" ? data.modelName : "";
    aiAssistState.resolvedLangName = data.resolvedLangName || "";
    aiAssistState.available = data.available !== false;
    aiAssistState.rehydrateHookInstalled = Boolean(data.rehydrateHookInstalled);
    aiAssistState.hasCustomApiKey = Boolean(data.hasCustomApiKey);
    aiAssistState.maskedApiKey = typeof data.maskedApiKey === "string" ? data.maskedApiKey : "";
    aiAssistState.savedKeySlots = (data.savedKeySlots && typeof data.savedKeySlots === "object") ? data.savedKeySlots : {};
    aiAssistState.providerProfiles = (data.providerProfiles && typeof data.providerProfiles === "object") ? data.providerProfiles : {};
    aiAssistState.translateProviderProfiles = (data.translateProviderProfiles && typeof data.translateProviderProfiles === "object") ? data.translateProviderProfiles : {};
    aiAssistState.slotProfiles = (data.slotProfiles && typeof data.slotProfiles === "object") ? data.slotProfiles : {};
    aiAssistState.usingCustomEngine = Boolean(data.usingCustomEngine);
    const hasV2Tr = typeof data.translateAvailable === "boolean";
    aiAssistState.translateAvailable = hasV2Tr ? Boolean(data.translateAvailable) : aiAssistState.available;
    aiAssistState.translateUsingCustomEngine = hasV2Tr ? Boolean(data.translateUsingCustomEngine) : aiAssistState.usingCustomEngine;
    aiAssistState.translateHasCustomApiKey = hasV2Tr ? Boolean(data.translateHasCustomApiKey) : aiAssistState.hasCustomApiKey;
    aiAssistState.translateMaskedApiKey = hasV2Tr ? (typeof data.translateMaskedApiKey === "string" ? data.translateMaskedApiKey : "") : aiAssistState.maskedApiKey;
    aiAssistState.translateModelName = hasV2Tr ? (typeof data.translateModelName === "string" ? data.translateModelName : (typeof data.translateModelId === "string" ? data.translateModelId : "")) : aiAssistState.modelName;
    aiAssistState.dictationUsingCustomEngine = Boolean(data.dictationUsingCustomEngine);
    aiAssistState.dictationAvailable = data.dictationAvailable !== false;
    aiAssistState.dictationHasCustomApiKey = Boolean(data.dictationHasCustomApiKey);
    aiAssistState.dictationMaskedApiKey = typeof data.dictationMaskedApiKey === "string" ? data.dictationMaskedApiKey : "";
    aiAssistState.dictationDisplayName = typeof data.dictationDisplayName === "string" ? data.dictationDisplayName : "";
    if (Array.isArray(data.dictationPresets)) {
      aiAssistState.dictationPresets = data.dictationPresets;
    }
    aiAssistState.dictationRefineAvailable = Boolean(data.dictationRefineAvailable);
    aiAssistState.dictationRefineHasCustomApiKey = Boolean(data.dictationRefineHasCustomApiKey);
    aiAssistState.dictationRefineMaskedApiKey = typeof data.dictationRefineMaskedApiKey === "string" ? data.dictationRefineMaskedApiKey : "";
    aiAssistState.dictationRefineDisplayName = typeof data.dictationRefineDisplayName === "string" ? data.dictationRefineDisplayName : "";
    if (Array.isArray(data.dictationRefinePresets)) {
      aiAssistState.dictationRefinePresets = data.dictationRefinePresets;
    }
    if (Array.isArray(data.providers) && data.providers.length > 0) {
      aiAssistState.providers = data.providers.map(normalizeProviderWeb);
    }
    if (aiAssistState.engineDraft && !aiAssistState.engineDraft.dirty && !aiAssistState.engineDraft.busy) {
      if (aiAssistState.engineDraft.target === "translate") {
        aiAssistState.engineDraft.mode = String(aiAssistState.prefs.translateEngineMode || "").trim().toLowerCase() || "inherit";
        aiAssistState.engineDraft.baseUrl = aiAssistState.prefs.translateCustomBaseUrl || "";
        aiAssistState.engineDraft.model = aiAssistState.prefs.translateCustomModel || "";
        aiAssistState.engineDraft.protocol = String(aiAssistState.prefs.translationProtocol || "").trim();
      } else {
        aiAssistState.engineDraft.mode = String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() || "openai";
        aiAssistState.engineDraft.baseUrl = aiAssistState.prefs.customBaseUrl || "";
        aiAssistState.engineDraft.model = aiAssistState.prefs.customModel || "";
        aiAssistState.engineDraft.protocol = "";
      }
    }
    if (aiAssistState.dictationDraft && !aiAssistState.dictationDraft.dirty && !aiAssistState.dictationDraft.busy) {
      const dm = String(aiAssistState.prefs.dictationEngineMode || "").trim().toLowerCase();
      aiAssistState.dictationDraft.mode = dm === "openai_stt" ? "openai_stt" : "builtin";
      aiAssistState.dictationDraft.baseUrl = aiAssistState.prefs.dictationBaseUrl || "";
      aiAssistState.dictationDraft.model = aiAssistState.prefs.dictationModel || "";
      aiAssistState.dictationDraft.language = aiAssistState.prefs.dictationLanguage || "";
      aiAssistState.dictationDraft.prompt = aiAssistState.prefs.dictationPrompt || "";
      aiAssistState.dictationDraft.refineEnabled = Boolean(aiAssistState.prefs.dictationRefineEnabled);
      const rm = String(aiAssistState.prefs.dictationRefineEngineMode || "").trim().toLowerCase();
      aiAssistState.dictationDraft.refineMode = rm === "custom" ? "custom" : "";
      aiAssistState.dictationDraft.refineBaseUrl = aiAssistState.prefs.dictationRefineBaseUrl || "https://api.deepseek.com/v1";
      aiAssistState.dictationDraft.refineModel = aiAssistState.prefs.dictationRefineModel || "deepseek-chat";
    }
  }

  function syncAIAssistUI(syncErrorText = "") {
    const dev = resolveWebTitleTargetLanguage();
    const p = aiAssistState.prefs;
    const showSmartTranslation = !dev.isEnglish;
    const p4 = p4AI;

    const smartTrBtn = document.getElementById("btn-open-smart-translate-settings");
    if (smartTrBtn) {
      smartTrBtn.classList.toggle("hidden", !showSmartTranslation);
    }

    const extFooter = document.getElementById("settings-extensions-footer");
    if (extFooter) {
      extFooter.textContent = showSmartTranslation
        ? p4(
          "配置 Agent 权限模式、查看 MCP 工具与技能，并按需开启智能辅助（提示词建议、长对话防失忆）与智能翻译。",
          "設定 Agent 權限模式、檢視 MCP 工具與技能，並依需求開啟智慧輔助（提示詞建議、長對話防失憶）與智慧翻譯。",
          "Configure Agent permission modes, browse MCP tools & skills, and customize AI Assist and Smart Translation.",
          "Agent 権限モードや MCP ツールを確認し、AI アシスト（プロンプト提案・文脈復元）やスマート翻訳を設定できます。",
          "Agent izin modlarını, MCP araçlarını, AI Yardım (istem önerileri, bağlam yenileme) ve Akıllı Çeviri ayarlarını yönetin.",
          "Cấu hình quyền Agent, xem công cụ MCP và bật Trợ lý AI (gợi ý lệnh, nạp lại ngữ cảnh) cùng Dịch thông minh.",
          "Agent 권한 모드와 MCP 도구를 확인하고 AI 어시스트 및 스마트 번역 기능을 설정하세요.",
          "Configure permissões do Agent, ferramentas MCP, Assistente de IA e Tradução Inteligente.",
          "Настройте права Agent, инструменты MCP, ИИ-ассистента (подсказки и восстановление контекста) и Умный перевод.",
          "Configura los permisos del Agent, herramientas MCP, Asistente IA y Traducción inteligente.",
          "Konfiguriere Agent-Berechtigungen, MCP-Tools, KI-Assistent und Smarte Übersetzung.",
          "Configurez les permissions Agent, les outils MCP, l'Assistant IA et la Traduction intelligente.",
          "Atur izin Agent, alat MCP, Asisten AI, dan Terjemahan Cerdas sesuai kebutuhan.",
          "ตั้งค่าสิทธิ์ Agent ดูเครื่องมือ MCP และเปิดใช้ผู้ช่วย AI กับการแปลอัจฉริยะ",
          "Configura permessi Agent, strumenti MCP, Assistente AI e Traduzione intelligente.",
          "Skonfiguruj uprawnienia Agent, narzędzia MCP, Asystenta AI i Inteligentne tłumaczenie.",
          "اضبط أذونات Agent وأدوات MCP وخصّص مساعد AI والترجمة الذكية حسب الحاجة.",
          "Налаштуйте права Agent, інструменти MCP, ШІ-помічника та Розумний переклад.",
          "הגדירו הרשאות Agent, כלי MCP, עוזר AI ותרגום חכם לפי הצורך.",
          "Konfigurasikan kebenaran Agent, alat MCP, Pembantu AI dan Terjemahan Pintar."
        )
        : p4(
          "配置 Agent 权限模式、查看 MCP 工具与技能，并按需开启提示词建议与压缩后上下文回灌。",
          "設定 Agent 權限模式、檢視 MCP 工具與技能，並依需求開啟提示詞建議與壓縮後上下文回填。",
          "Configure Agent permission modes, browse MCP tools & skills, and enable prompt suggestions and post-compaction context rehydration.",
          "Agent 権限モードや MCP ツールを確認し、プロンプト提案と圧縮後の文脈復元を設定できます。",
          "Agent izin modlarını, MCP araçlarını, istem önerilerini ve sıkıştırma sonrası bağlam yenilemeyi yapılandırın.",
          "Cấu hình quyền Agent, xem công cụ MCP, gợi ý prompt và nạp lại ngữ cảnh sau khi nén.",
          "Agent 권한 모드, MCP 도구, 프롬프트 제안 및 압축 후 컨텍스트 복원을 설정하세요.",
          "Configure permissões do Agent, ferramentas MCP, sugestões de prompt e restauração de contexto.",
          "Настройте права Agent, инструменты MCP, подсказки промптов и восстановление контекста после сжатия.",
          "Configura permisos del Agent, herramientas MCP, sugerencias de prompt y restauración de contexto.",
          "Konfiguriere Agent-Berechtigungen, MCP-Tools, Prompt-Vorschläge und Kontext-Wiederherstellung.",
          "Configurez les permissions Agent, les outils MCP, les suggestions de prompt et la réhydratation du contexte.",
          "Atur izin Agent, alat MCP, saran prompt, dan pemulihan konteks setelah pemadatan.",
          "ตั้งค่าสิทธิ์ Agent ดูเครื่องมือ MCP แนะนำพรอมต์ และการกู้คืนบริบทหลังบีบอัด",
          "Configura permessi Agent, strumenti MCP, suggerimenti prompt e ripristino del contesto.",
          "Skonfiguruj uprawnienia Agent, narzędzia MCP, podpowiedzi promptów i przywracanie kontekstu.",
          "اضبط أذونات Agent وأدوات MCP وفعّل اقتراحات الأوامر واستعادة السياق بعد الضغط.",
          "Налаштуйте права Agent, інструменти MCP, підказки промптів і відновлення контексту.",
          "הגדירו הרשאות Agent, כלי MCP, הצעות לפרומפטים ושחזור הקשר לאחר דחיסה.",
          "Konfigurasikan kebenaran Agent, alat MCP, cadangan prom dan pemulihan konteks."
        );
    }

    const summaryEl = document.getElementById("settings-ai-assist-summary");
    if (summaryEl) {
      const nextOn = Boolean(p.nextPromptEnabled);
      const rehydrateOn = Boolean(p.postCompactRehydrateEnabled);
      const autoCompactMode = String(p.autoCompactMode || "off").trim().toLowerCase();
      const autoCompactOn = autoCompactMode === "notify" || autoCompactMode === "auto";
      const count = [nextOn, autoCompactOn, rehydrateOn].filter(Boolean).length;
      let label = p4("已关闭", "已關閉", "Off", "オフ", "Kapalı", "Tắt", "꺼짐", "Desativado", "Выкл.", "Desactivado", "Aus", "Désactivé", "Nonaktif", "ปิด", "Spento", "Wył.", "متوقف", "Вимк.", "כבוי", "Dimatikan");
      if (count >= 2) {
        label = p4(`已开启 ${count} 项`, `已開啟 ${count} 項`, `${count} Enabled`, `${count} 件有効`, `${count} Etkin`, `Đã bật ${count} mục`, `${count}개 켜짐`, `${count} ativos`, `Вкл.: ${count}`, `${count} activados`, `${count} aktiv`, `${count} activés`, `${count} aktif`, `เปิด ${count} รายการ`, `${count} attive`, `Wł.: ${count}`, `مفعّل: ${count}`, `Увімк.: ${count}`, `פעילים: ${count}`, `${count} didayakan`);
      } else if (autoCompactOn) {
        label = p4("自动压缩", "自動壓縮", "Auto-Compact", "自動圧縮", "Oto Sıkıştır", "Tự động nén", "자동 압축", "Auto-compactar", "Автосжатие", "Autocompactar", "Auto-Komprim.", "Auto-compacter", "Padat Otomatis", "บีบอัดอัตโนมัติ", "Auto-compatta", "Autokompakt.", "ضغط تلقائي", "Автостискання", "דחיסה אוטומטית", "Auto-Padat");
      } else if (nextOn) {
        label = p4("提示词建议", "提示詞建議", "Prompt Suggestions", "プロンプト提案", "İstem Önerileri", "Gợi ý prompt", "프롬프트 추천", "Sugestões de prompt", "Подсказки промптов", "Sugerencias de prompt", "Prompt-Vorschläge", "Suggestions de prompt", "Saran prompt", "แนะนำพรอมต์", "Suggerimenti prompt", "Podpowiedzi promptów", "اقتراحات الأوامر", "Підказки промптів", "הצעות לפרומפטים", "Cadangan Prom");
      } else if (rehydrateOn) {
        label = p4("压缩后回灌", "壓縮後回填", "Context Rehydration", "圧縮後コンテキスト復元", "Bağlam Yenileme", "Nạp lại ngữ cảnh", "컨텍스트 복원", "Restauração de contexto", "Восстановление контекста", "Restauración de contexto", "Kontext-Wiederherstellung", "Réhydratation du contexte", "Pemulihan konteks", "กู้คืนบริบท", "Ripristino contesto", "Przywracanie kontekstu", "استعادة السياق", "Відновлення контексту", "שחזור הקשר", "Pemulihan Konteks");
      } else if (aiAssistState.usingCustomEngine) {
        label = p4("自有 API", "自訂 API", "Custom API", "カスタム API", "Özel API", "API tùy chỉnh", "사용자 지정 API", "API própria", "Свой API", "API propia", "Eigene API", "API personnalisée", "API Kustom", "API กำหนดเอง", "API personalizzata", "Własne API", "API مخصص", "Власний API", "API מותאם", "API Tersuai");
      }
      summaryEl.textContent = label;
    }

    const smartTrSummaryEl = document.getElementById("settings-smart-translate-summary");
    if (smartTrSummaryEl && showSmartTranslation) {
      const titleOn = Boolean(p.titleTranslateEnabled);
      const chapterOn = Boolean(p.chapterTitleTranslateEnabled);
      const liveStatusOn = Boolean(p.focusTranslateEnabled || p.stepPlanTranslateEnabled);
      const detailOn = Boolean(p.stepDetailTranslateEnabled);
      const swarmOn = Boolean(p.swarmTranslateEnabled);
      const voiceSummaryOn = Boolean(p.voiceSummaryTranslateEnabled);
      const count = [titleOn, chapterOn, liveStatusOn, detailOn, swarmOn, voiceSummaryOn].filter(Boolean).length;
      let label = p4("已关闭", "已關閉", "Off", "オフ", "Kapalı", "Tắt", "꺼짐", "Desativado", "Выкл.", "Desactivado", "Aus", "Désactivé", "Nonaktif", "ปิด", "Spento", "Wył.", "متوقف", "Вимк.", "כבוי", "Dimatikan");
      if (count >= 2) {
        label = p4(`已开启 ${count} 项`, `已開啟 ${count} 項`, `${count} Enabled`, `${count} 件有効`, `${count} Etkin`, `Đã bật ${count} mục`, `${count}개 켜짐`, `${count} ativos`, `Вкл.: ${count}`, `${count} activados`, `${count} aktiv`, `${count} activés`, `${count} aktif`, `เปิด ${count} รายการ`, `${count} attive`, `Wł.: ${count}`, `مفعّل: ${count}`, `Увімк.: ${count}`, `פעילים: ${count}`, `${count} didayakan`);
      } else if (titleOn) {
        label = p4("标题翻译", "標題翻譯", "Title Translation", "タイトル翻訳", "Başlık Çevirisi", "Dịch tiêu đề", "제목 번역", "Tradução de títulos", "Перевод заголовков", "Traducción de títulos", "Titelübersetzung", "Traduction des titres", "Terjemahan judul", "แปลชื่อแชท", "Traduzione titoli", "Tłumaczenie tytułów", "ترجمة العناوين", "Переклад заголовків", "תרגום כותרות", "Terjemahan Tajuk");
      } else if (chapterOn) {
        label = p4("导轨翻译", "大綱翻譯", "Outline Translation", "アウトライン翻訳", "Anahat Çevirisi", "Dịch mục lục", "개요 번역", "Tradução do resumo", "Перевод разделов", "Traducción de esquema", "Gliederung übersetzen", "Traduction du plan", "Terjemahan kerangka", "แปลโครงร่าง", "Traduzione indice", "Tłumaczenie spisu", "ترجمة الفهرس", "Переклад змісту", "תרגום מתווה", "Terjemahan Rangka");
      } else if (liveStatusOn) {
        label = p4("状态翻译", "狀態翻譯", "Status Translation", "ステータス翻訳", "Durum Çevirisi", "Dịch trạng thái", "상태 번역", "Tradução de status", "Перевод статуса", "Traducción de estado", "Statusübersetzung", "Traduction du statut", "Terjemahan status", "แปลสถานะสด", "Traduzione stato", "Tłumaczenie statusu", "ترجمة الحالة", "Переклад статусу", "תרגום סטטוס", "Terjemahan Status");
      } else if (detailOn) {
        label = p4("步骤翻译", "步驟翻譯", "Step Translation", "ステップ翻訳", "Adım Çevirisi", "Dịch bước", "단계 번역", "Tradução de etapas", "Перевод шагов", "Traducción de pasos", "Schrittübersetzung", "Traduction des étapes", "Terjemahan langkah", "แปลขั้นตอน", "Traduzione passaggi", "Tłumaczenie kroków", "ترجمة الخطوات", "Переклад кроків", "תרגום שלבים", "Terjemahan Langkah");
      } else if (swarmOn) {
        label = p4("蜂群翻译", "蜂群翻譯", "Swarm Translation", "スウォーム翻訳", "Swarm Çevirisi", "Dịch Swarm", "Swarm 번역", "Tradução Swarm", "Перевод Swarm", "Traducción de Swarm", "Swarm-Übersetzung", "Traduction Swarm", "Terjemahan Swarm", "แปล Swarm", "Traduzione Swarm", "Tłumaczenie Swarm", "ترجمة Swarm", "Переклад Swarm", "תרגום Swarm", "Terjemahan Swarm");
      } else if (voiceSummaryOn) {
        label = p4("摘要翻译", "摘要翻譯", "Call Summary", "通話要約翻訳", "Arama Özeti", "Dịch tóm tắt", "통화 요약 번역", "Resumo de Chamada", "Сводка звонка", "Resumen de llamada", "Anrufzusammenfassung", "Résumé d'appel", "Ringkasan Panggilan", "แปลสรุปการโทร", "Riepilogo chiamata", "Podsumowanie rozmowy", "ملخص المكالمة", "Підсумок дзвінка", "סיכום שיחה", "Ringkasan Panggilan");
      } else if (aiAssistState.translateUsingCustomEngine && String(p.translateEngineMode || "").trim()) {
        label = p4("自有 API", "自訂 API", "Custom API", "カスタム API", "Özel API", "API tùy chỉnh", "사용자 지정 API", "API própria", "Свой API", "API propia", "Eigene API", "API personnalisée", "API Kustom", "API กำหนดเอง", "API personalizzata", "Własne API", "API مخصص", "Власний API", "API מותאם", "API Tersuai");
      }
      const machineName = activeMachineNameWeb();
      smartTrSummaryEl.textContent = machineName ? (count ? `${machineName} · ${label}` : machineName) : label;
    }

    const translationSection = document.getElementById("ai-assist-translation-section");
    if (translationSection) {
      translationSection.classList.toggle("hidden", !showSmartTranslation);
    }
    if (showSmartTranslation) {
      const hdr = document.getElementById("ai-assist-translation-header");
      const titleLbl = document.getElementById("settings-ai-title-label");
      const titleDesc = document.getElementById("settings-ai-title-desc");
      const chapterLbl = document.getElementById("settings-ai-chapter-title-label");
      const chapterDesc = document.getElementById("settings-ai-chapter-title-desc");
      const liveStatusLbl = document.getElementById("settings-ai-live-status-label");
      const liveStatusDesc = document.getElementById("settings-ai-live-status-desc");
      const detailLbl = document.getElementById("settings-ai-step-detail-label");
      const detailDesc = document.getElementById("settings-ai-step-detail-desc");
      const swarmLbl = document.getElementById("settings-ai-swarm-label");
      const swarmDesc = document.getElementById("settings-ai-swarm-desc");
      const voiceSummaryLbl = document.getElementById("settings-ai-voice-summary-label");
      const voiceSummaryDesc = document.getElementById("settings-ai-voice-summary-desc");
      const footer = document.getElementById("settings-ai-translation-footer");

      if (dev.kind === "zh-Hant") {
        if (hdr) hdr.textContent = "智慧翻譯";
        if (titleLbl) titleLbl.textContent = "對話標題翻譯";
        if (titleDesc) titleDesc.textContent = "新對話產生英文標題後自動翻譯為繁體中文並覆寫";
        if (chapterLbl) chapterLbl.textContent = "大綱標題翻譯";
        if (chapterDesc) chapterDesc.textContent = "開啟對話大綱時將英文章節標題翻譯為繁體中文";
        if (liveStatusLbl) liveStatusLbl.textContent = "即時狀態翻譯";
        if (liveStatusDesc) liveStatusDesc.textContent = "將執行中的英文狀態摘要與步驟清單翻譯為繁體中文";
        if (detailLbl) detailLbl.textContent = "執行步驟翻譯";
        if (detailDesc) detailDesc.textContent = "展開執行步驟與思考過程時將英文內容翻譯為繁體中文";
        if (swarmLbl) swarmLbl.textContent = "蜂群介面翻譯";
        if (swarmDesc) swarmDesc.textContent = "開啟蜂群看板時將英文標題、目標、工作流主題、狀態與協作板訊息翻譯為繁體中文";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "通話摘要翻譯";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "展開語音通話氣泡時將英文通話摘要翻譯為繁體中文";
        if (footer) footer.textContent = "對話標題翻譯僅覆寫開啟後的新對話，不更動既有對話；其餘翻譯僅在用戶端顯示譯文，不修改電腦端原始紀錄。";
      } else if (dev.kind === "zh-Hans") {
        if (hdr) hdr.textContent = "智能翻译";
        if (titleLbl) titleLbl.textContent = "会话标题翻译";
        if (titleDesc) titleDesc.textContent = "新会话生成英文标题后自动翻译为简体中文并覆盖";
        if (chapterLbl) chapterLbl.textContent = "导轨标题翻译";
        if (chapterDesc) chapterDesc.textContent = "打开对话大纲时将英文章节标题翻译为简体中文";
        if (liveStatusLbl) liveStatusLbl.textContent = "实时状态翻译";
        if (liveStatusDesc) liveStatusDesc.textContent = "将执行中的英文状态摘要与步骤清单翻译为简体中文";
        if (detailLbl) detailLbl.textContent = "执行步骤翻译";
        if (detailDesc) detailDesc.textContent = "展开执行步骤与思考过程时将英文内容翻译为简体中文";
        if (swarmLbl) swarmLbl.textContent = "蜂群界面翻译";
        if (swarmDesc) swarmDesc.textContent = "打开蜂群看板时将英文标题、目标、工作流主题、状态与协作板消息翻译为简体中文";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "通话摘要翻译";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "展开语音通话气泡时将英文通话摘要翻译为简体中文";
        if (footer) footer.textContent = "会话标题翻译仅覆盖开启后的新会话，不改动已有会话；其余翻译仅在客户端展示译文，不修改桌面端原始记录。";
      } else if (dev.kind === "ja") {
        if (hdr) hdr.textContent = "スマート翻訳";
        if (titleLbl) titleLbl.textContent = "会話タイトルの翻訳";
        if (titleDesc) titleDesc.textContent = "新しい会話の英語タイトルを日本語に自動翻訳して上書き";
        if (chapterLbl) chapterLbl.textContent = "アウトライン見出しの翻訳";
        if (chapterDesc) chapterDesc.textContent = "会話アウトラインを開いた時に英語の見出しを日本語に翻訳";
        if (liveStatusLbl) liveStatusLbl.textContent = "リアルタイム状況の翻訳";
        if (liveStatusDesc) liveStatusDesc.textContent = "実行中の英語ステータスとステップ一覧を日本語に翻訳";
        if (detailLbl) detailLbl.textContent = "実行ステップの翻訳";
        if (detailDesc) detailDesc.textContent = "実行ステップや思考プロセスを展開した時に英語内容を日本語に翻訳";
        if (swarmLbl) swarmLbl.textContent = "スウォーム画面の翻訳";
        if (swarmDesc) swarmDesc.textContent = "スウォームボードの英語タイトル・目標・スレッド・状況・ボード投稿を日本語に翻訳";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "通話要約の翻訳";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "音声通話バブルを展開した時に英語の通話要約を日本語に翻訳";
        if (footer) footer.textContent = "会話タイトル翻訳はオン後の新しい会話のみ上書き同期されます（既存会話は変更しません）。その他の翻訳は表示のみで、元の記録は保持されます。";
      } else if (dev.kind === "tr") {
        if (hdr) hdr.textContent = "Akıllı Çeviri";
        if (titleLbl) titleLbl.textContent = "Sohbet Başlığı Çevirisi";
        if (titleDesc) titleDesc.textContent = "Yeni sohbetlerin İngilizce başlıklarını otomatik olarak Türkçeye çevirip günceller";
        if (chapterLbl) chapterLbl.textContent = "Anahat Başlığı Çevirisi";
        if (chapterDesc) chapterDesc.textContent = "Sohbet anahattı açıldığında İngilizce bölüm başlıklarını Türkçeye çevirir";
        if (liveStatusLbl) liveStatusLbl.textContent = "Canlı Durum Çevirisi";
        if (liveStatusDesc) liveStatusDesc.textContent = "Çalışma sırasındaki İngilizce durum özetlerini ve adım listelerini Türkçeye çevirir";
        if (detailLbl) detailLbl.textContent = "Yürütme Adımı Çevirisi";
        if (detailDesc) detailDesc.textContent = "Adımlar ve düşünce süreci açıldığında İngilizce ayrıntıları Türkçeye çevirir";
        if (swarmLbl) swarmLbl.textContent = "Swarm Arayüzü Çevirisi";
        if (swarmDesc) swarmDesc.textContent = "Swarm panosundaki İngilizce başlıkları, hedefleri, akışları, durumları ve pano mesajlarını Türkçeye çevirir";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Arama Özeti Çevirisi";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Sesli arama balonu genişletildiğinde İngilizce arama özetini Türkçeye çevirir";
        if (footer) footer.textContent = "Başlık çevirisi yalnızca açıldıktan sonraki yeni sohbetleri günceller, mevcut sohbetlere dokunmaz. Diğer çeviriler yalnızca ekranda gösterilir.";
      } else if (dev.kind === "vi") {
        if (hdr) hdr.textContent = "Dịch thông minh";
        if (titleLbl) titleLbl.textContent = "Dịch tiêu đề cuộc trò chuyện";
        if (titleDesc) titleDesc.textContent = "Tự động dịch và cập nhật tiêu đề tiếng Anh của các cuộc trò chuyện mới sang tiếng Việt";
        if (chapterLbl) chapterLbl.textContent = "Dịch tiêu đề mục lục";
        if (chapterDesc) chapterDesc.textContent = "Dịch tiêu đề chương tiếng Anh sang tiếng Việt khi mở mục lục cuộc trò chuyện";
        if (liveStatusLbl) liveStatusLbl.textContent = "Dịch trạng thái trực tiếp";
        if (liveStatusDesc) liveStatusDesc.textContent = "Dịch tóm tắt trạng thái và danh sách bước tiếng Anh đang chạy sang tiếng Việt";
        if (detailLbl) detailLbl.textContent = "Dịch bước thực thi";
        if (detailDesc) detailDesc.textContent = "Dịch chi tiết bước thực thi và quá trình suy luận tiếng Anh sang tiếng Việt khi mở rộng";
        if (swarmLbl) swarmLbl.textContent = "Dịch giao diện Swarm";
        if (swarmDesc) swarmDesc.textContent = "Dịch tiêu đề, mục tiêu, luồng, trạng thái và bài đăng trên bảng Swarm sang tiếng Việt";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Dịch tóm tắt cuộc gọi";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Dịch tóm tắt cuộc gọi thoại tiếng Anh sang tiếng Việt khi mở rộng bong bóng cuộc gọi";
        if (footer) footer.textContent = "Dịch tiêu đề chỉ áp dụng cho cuộc trò chuyện mới sau khi bật; các bản dịch khác chỉ hiển thị trên thiết bị và không thay đổi dữ liệu gốc.";
      } else if (dev.kind === "ko") {
        if (hdr) hdr.textContent = "스마트 번역";
        if (titleLbl) titleLbl.textContent = "대화 제목 번역";
        if (titleDesc) titleDesc.textContent = "새 대화의 영어 제목을 한국어로 자동 번역해 동기화해요";
        if (chapterLbl) chapterLbl.textContent = "개요 목차 번역";
        if (chapterDesc) chapterDesc.textContent = "대화 개요를 열 때 영어 챕터 제목을 한국어로 번역해요";
        if (liveStatusLbl) liveStatusLbl.textContent = "실시간 상태 번역";
        if (liveStatusDesc) liveStatusDesc.textContent = "실행 중인 영어 상태 요약과 단계 목록을 한국어로 번역해요";
        if (detailLbl) detailLbl.textContent = "실행 단계 번역";
        if (detailDesc) detailDesc.textContent = "실행 단계와 사고 과정을 펼칠 때 영어 내용을 한국어로 번역해요";
        if (swarmLbl) swarmLbl.textContent = "Swarm 화면 번역";
        if (swarmDesc) swarmDesc.textContent = "Swarm 보드의 영어 제목, 목표, 스레드, 상태 및 보드 메시지를 한국어로 번역해요";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "통화 요약 번역";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "음성 통화 말풍선을 펼칠 때 영어 통화 요약을 한국어로 번역해요";
        if (footer) footer.textContent = "제목 번역은 활성화 후 새로 생성된 대화에만 적용돼요. 나머지 번역은 화면 표시 전용이며 원본 기록은 변경하지 않아요.";
      } else if (dev.kind === "pt-BR") {
        if (hdr) hdr.textContent = "Tradução Inteligente";
        if (titleLbl) titleLbl.textContent = "Tradução de Títulos";
        if (titleDesc) titleDesc.textContent = "Traduz automaticamente títulos em inglês de novas conversas para português do Brasil";
        if (chapterLbl) chapterLbl.textContent = "Tradução de Capítulos do Resumo";
        if (chapterDesc) chapterDesc.textContent = "Traduz títulos em inglês ao abrir o resumo da conversa";
        if (liveStatusLbl) liveStatusLbl.textContent = "Tradução de Status ao Vivo";
        if (liveStatusDesc) liveStatusDesc.textContent = "Traduz resumos de status e listas de etapas em andamento para português";
        if (detailLbl) detailLbl.textContent = "Tradução de Etapas de Execução";
        if (detailDesc) detailDesc.textContent = "Traduz etapas de execução e raciocínio ao expandir o bloco";
        if (swarmLbl) swarmLbl.textContent = "Tradução da Interface Swarm";
        if (swarmDesc) swarmDesc.textContent = "Traduz títulos, metas, fluxos, status e mensagens do painel Swarm para português";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Tradução do Resumo da Chamada";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Traduz o resumo em inglês da chamada de voz para português ao expandir o balão";
        if (footer) footer.textContent = "A tradução de títulos afeta apenas novas conversas após ser ativada. As demais traduções são apenas para exibição local.";
      } else if (dev.kind === "ru") {
        if (hdr) hdr.textContent = "Умный перевод";
        if (titleLbl) titleLbl.textContent = "Перевод заголовков чатов";
        if (titleDesc) titleDesc.textContent = "Автоматически переводит английские заголовки новых чатов на русский";
        if (chapterLbl) chapterLbl.textContent = "Перевод разделов оглавления";
        if (chapterDesc) chapterDesc.textContent = "Переводит английские названия разделов на русский при открытии оглавления";
        if (liveStatusLbl) liveStatusLbl.textContent = "Перевод текущего статуса";
        if (liveStatusDesc) liveStatusDesc.textContent = "Переводит сводки статуса и списки шагов во время работы на русский";
        if (detailLbl) detailLbl.textContent = "Перевод шагов выполнения";
        if (detailDesc) detailDesc.textContent = "Переводит детали шагов и ход размышлений при раскрытии блока";
        if (swarmLbl) swarmLbl.textContent = "Перевод интерфейса Swarm";
        if (swarmDesc) swarmDesc.textContent = "Переводит заголовки, цели, потоки, статусы и сообщения доски Swarm на русский";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Перевод сводки звонка";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Переводит английскую сводку голосового звонка на русский при раскрытии карточки";
        if (footer) footer.textContent = "Перевод заголовков применяется только к новым чатам после включения. Остальные переводы отображаются локально без изменения исходных данных.";
      } else if (dev.kind === "es") {
        if (hdr) hdr.textContent = "Traducción inteligente";
        if (titleLbl) titleLbl.textContent = "Traducción de títulos";
        if (titleDesc) titleDesc.textContent = "Traduce automáticamente al español los títulos en inglés de nuevos chats";
        if (chapterLbl) chapterLbl.textContent = "Traducción del esquema";
        if (chapterDesc) chapterDesc.textContent = "Traduce los títulos de capítulos en inglés al abrir el esquema de la conversación";
        if (liveStatusLbl) liveStatusLbl.textContent = "Traducción de estado en vivo";
        if (liveStatusDesc) liveStatusDesc.textContent = "Traduce los resúmenes de estado y listas de pasos en curso al español";
        if (detailLbl) detailLbl.textContent = "Traducción de pasos de ejecución";
        if (detailDesc) detailDesc.textContent = "Traduce los pasos y el razonamiento en inglés al expandir el bloque";
        if (swarmLbl) swarmLbl.textContent = "Traducción de interfaz Swarm";
        if (swarmDesc) swarmDesc.textContent = "Traduce títulos, objetivos, flujos, estados y mensajes del tablero Swarm al español";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Traducción del resumen de llamada";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Traduce al español el resumen en inglés de la llamada de voz al expandir la burbuja";
        if (footer) footer.textContent = "La traducción de títulos solo se aplica a nuevos chats tras activarla. Las demás traducciones son solo visuales y no modifican el registro original.";
      } else if (dev.kind === "de") {
        if (hdr) hdr.textContent = "Smarte Übersetzung";
        if (titleLbl) titleLbl.textContent = "Chat-Titel übersetzen";
        if (titleDesc) titleDesc.textContent = "Übersetzt englische Titel neuer Chats automatisch ins Deutsche";
        if (chapterLbl) chapterLbl.textContent = "Gliederung übersetzen";
        if (chapterDesc) chapterDesc.textContent = "Übersetzt englische Kapiteltitel beim Öffnen der Gliederung ins Deutsche";
        if (liveStatusLbl) liveStatusLbl.textContent = "Live-Status übersetzen";
        if (liveStatusDesc) liveStatusDesc.textContent = "Übersetzt laufende englische Statusmeldungen und Schrittlisten ins Deutsche";
        if (detailLbl) detailLbl.textContent = "Ausführungsschritte übersetzen";
        if (detailDesc) detailDesc.textContent = "Übersetzt englische Schrittdetails und Denkschritte beim Aufklappen ins Deutsche";
        if (swarmLbl) swarmLbl.textContent = "Swarm-Ansicht übersetzen";
        if (swarmDesc) swarmDesc.textContent = "Übersetzt englische Swarm-Titel, Ziele, Stränge, Status und Board-Beiträge ins Deutsche";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Anrufzusammenfassung übersetzen";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Übersetzt die englische Anrufzusammenfassung beim Aufklappen der Sprachblase ins Deutsche";
        if (footer) footer.textContent = "Die Titelübersetzung gilt nur für neue Chats ab Aktivierung. Alle anderen Übersetzungen dienen nur der Anzeige auf dem Gerät.";
      } else if (dev.kind === "fr") {
        if (hdr) hdr.textContent = "Traduction intelligente";
        if (titleLbl) titleLbl.textContent = "Traduction des titres";
        if (titleDesc) titleDesc.textContent = "Traduit automatiquement en français les titres anglais des nouveaux chats";
        if (chapterLbl) chapterLbl.textContent = "Traduction du plan";
        if (chapterDesc) chapterDesc.textContent = "Traduit les titres de chapitres en anglais à l'ouverture du plan de conversation";
        if (liveStatusLbl) liveStatusLbl.textContent = "Traduction du statut en direct";
        if (liveStatusDesc) liveStatusDesc.textContent = "Traduit les résumés d'état et listes d'étapes en cours en français";
        if (detailLbl) detailLbl.textContent = "Traduction des étapes d'exécution";
        if (detailDesc) detailDesc.textContent = "Traduit les détails des étapes et la réflexion lors du dépliage";
        if (swarmLbl) swarmLbl.textContent = "Traduction du tableau Swarm";
        if (swarmDesc) swarmDesc.textContent = "Traduit les titres, objectifs, fils, statuts et messages Swarm en français";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Traduction du résumé d'appel";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Traduit en français le résumé anglais de l'appel vocal lors du dépliage de la bulle";
        if (footer) footer.textContent = "La traduction des titres s'applique uniquement aux nouveaux chats après activation. Les autres traductions sont purement locales à l'affichage.";
      } else if (dev.kind === "id") {
        if (hdr) hdr.textContent = "Terjemahan Cerdas";
        if (titleLbl) titleLbl.textContent = "Terjemahan Judul Chat";
        if (titleDesc) titleDesc.textContent = "Terjemahkan otomatis judul bahasa Inggris pada chat baru ke bahasa Indonesia";
        if (chapterLbl) chapterLbl.textContent = "Terjemahan Kerangka Bab";
        if (chapterDesc) chapterDesc.textContent = "Terjemahkan judul bab bahasa Inggris saat membuka kerangka percakapan";
        if (liveStatusLbl) liveStatusLbl.textContent = "Terjemahan Status Langsung";
        if (liveStatusDesc) liveStatusDesc.textContent = "Terjemahkan ringkasan status aktif dan daftar langkah ke bahasa Indonesia";
        if (detailLbl) detailLbl.textContent = "Terjemahan Langkah Eksekusi";
        if (detailDesc) detailDesc.textContent = "Terjemahkan detail langkah dan proses berpikir saat diperluas";
        if (swarmLbl) swarmLbl.textContent = "Terjemahan Papan Swarm";
        if (swarmDesc) swarmDesc.textContent = "Terjemahkan judul, tujuan, alur, status, dan pesan papan Swarm ke bahasa Indonesia";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Terjemahan Ringkasan Panggilan";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Terjemahkan ringkasan panggilan suara bahasa Inggris ke bahasa Indonesia saat membuka gelembung panggilan";
        if (footer) footer.textContent = "Terjemahan judul hanya berlaku untuk chat baru setelah diaktifkan. Terjemahan lainnya hanya tampil lokal tanpa mengubah data asli.";
      } else if (dev.kind === "th") {
        if (hdr) hdr.textContent = "การแปลอัจฉริยะ";
        if (titleLbl) titleLbl.textContent = "แปลชื่อแชท";
        if (titleDesc) titleDesc.textContent = "แปลชื่อแชทภาษาอังกฤษของแชทใหม่เป็นภาษาไทยโดยอัตโนมัติ";
        if (chapterLbl) chapterLbl.textContent = "แปลหัวข้อโครงร่าง";
        if (chapterDesc) chapterDesc.textContent = "แปลชื่อหัวข้อภาษาอังกฤษเป็นภาษาไทยเมื่อเปิดโครงร่างบทสนทนา";
        if (liveStatusLbl) liveStatusLbl.textContent = "แปลสถานะแบบเรียลไทม์";
        if (liveStatusDesc) liveStatusDesc.textContent = "แปลสรุปสถานะและรายการขั้นตอนที่กำลังทำงานเป็นภาษาไทย";
        if (detailLbl) detailLbl.textContent = "แปลขั้นตอนการทำงาน";
        if (detailDesc) detailDesc.textContent = "แปลรายละเอียดขั้นตอนและกระบวนการคิดภาษาอังกฤษเมื่อขยายดู";
        if (swarmLbl) swarmLbl.textContent = "แปลหน้ากระดาน Swarm";
        if (swarmDesc) swarmDesc.textContent = "แปลชื่อ เป้าหมาย เธรด สถานะ และข้อความบนกระดาน Swarm เป็นภาษาไทย";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "แปลสรุปการโทร";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "แปลสรุปการโทรด้วยเสียงภาษาอังกฤษเป็นภาษาไทยเมื่อกดขยายการ์ดการโทร";
        if (footer) footer.textContent = "การแปลชื่อแชทมีผลเฉพาะแชทใหม่หลังเปิดใช้งาน ส่วนการแปลอื่นแสดงผลบนอุปกรณ์เท่านั้นโดยไม่แก้ข้อมูลต้นฉบับ";
      } else if (dev.kind === "it") {
        if (hdr) hdr.textContent = "Traduzione intelligente";
        if (titleLbl) titleLbl.textContent = "Traduzione titoli chat";
        if (titleDesc) titleDesc.textContent = "Traduce automaticamente in italiano i titoli inglesi delle nuove chat";
        if (chapterLbl) chapterLbl.textContent = "Traduzione indice capitoli";
        if (chapterDesc) chapterDesc.textContent = "Traduce in italiano i titoli dei capitoli inglesi all'apertura dell'indice";
        if (liveStatusLbl) liveStatusLbl.textContent = "Traduzione stato live";
        if (liveStatusDesc) liveStatusDesc.textContent = "Traduce in italiano i riepiloghi di stato e gli elenchi dei passaggi in corso";
        if (detailLbl) detailLbl.textContent = "Traduzione passaggi";
        if (detailDesc) detailDesc.textContent = "Traduce in italiano i dettagli dei passaggi e la riflessione quando espansi";
        if (swarmLbl) swarmLbl.textContent = "Traduzione bacheca Swarm";
        if (swarmDesc) swarmDesc.textContent = "Traduce in italiano titoli, obiettivi, thread, stati e post della bacheca Swarm";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Traduzione riepilogo chiamata";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Traduce in italiano il riepilogo in inglese della chiamata vocale quando espandi la bolla";
        if (footer) footer.textContent = "La traduzione dei titoli riguarda solo le nuove chat dopo l'attivazione. Le altre traduzioni sono solo locali per la visualizzazione.";
      } else if (dev.kind === "pl") {
        if (hdr) hdr.textContent = "Inteligentne tłumaczenie";
        if (titleLbl) titleLbl.textContent = "Tłumaczenie tytułów czatów";
        if (titleDesc) titleDesc.textContent = "Automatycznie tłumaczy angielskie tytuły nowych czatów na język polski";
        if (chapterLbl) chapterLbl.textContent = "Tłumaczenie spisu rozdziałów";
        if (chapterDesc) chapterDesc.textContent = "Tłumaczy angielskie tytuły rozdziałów na polski przy otwieraniu spisu";
        if (liveStatusLbl) liveStatusLbl.textContent = "Tłumaczenie statusu na żywo";
        if (liveStatusDesc) liveStatusDesc.textContent = "Tłumaczy bieżące angielskie podsumowania statusu i listy kroków na polski";
        if (detailLbl) detailLbl.textContent = "Tłumaczenie kroków wykonania";
        if (detailDesc) detailDesc.textContent = "Tłumaczy angielskie szczegóły kroków i proces myślenia po rozwinięciu";
        if (swarmLbl) swarmLbl.textContent = "Tłumaczenie tablicy Swarm";
        if (swarmDesc) swarmDesc.textContent = "Tłumaczy tytuły, cele, wątki, statusy i wpisy tablicy Swarm na język polski";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Tłumaczenie podsumowania rozmowy";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Tłumaczy angielskie podsumowanie rozmowy głosowej na polski po rozwinięciu dymka";
        if (footer) footer.textContent = "Tłumaczenie tytułów obejmuje tylko nowe czaty po włączeniu. Pozostałe tłumaczenia działają wyłącznie lokalnie na ekranie.";
      } else if (dev.kind === "ar") {
        if (hdr) hdr.textContent = "الترجمة الذكية";
        if (titleLbl) titleLbl.textContent = "ترجمة عناوين المحادثات";
        if (titleDesc) titleDesc.textContent = "ترجمة عناوين المحادثات الإنجليزية الجديدة إلى العربية تلقائيًا";
        if (chapterLbl) chapterLbl.textContent = "ترجمة فهرس الفصول";
        if (chapterDesc) chapterDesc.textContent = "ترجمة عناوين الفصول الإنجليزية إلى العربية عند فتح الفهرس";
        if (liveStatusLbl) liveStatusLbl.textContent = "ترجمة الحالة المباشرة";
        if (liveStatusDesc) liveStatusDesc.textContent = "ترجمة ملخصات الحالة الجارية وقوائم الخطوات إلى العربية";
        if (detailLbl) detailLbl.textContent = "ترجمة خطوات التنفيذ";
        if (detailDesc) detailDesc.textContent = "ترجمة تفاصيل الخطوات ومسار التفكير إلى العربية عند توسيعها";
        if (swarmLbl) swarmLbl.textContent = "ترجمة لوحة Swarm";
        if (swarmDesc) swarmDesc.textContent = "ترجمة عناوين Swarm والأهداف والسلاسل والحالات والمنشورات إلى العربية";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "ترجمة ملخص المكالمة";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "ترجمة ملخص المكالمة الصوتية الإنجليزي إلى العربية عند توسيع فقاعة المكالمة";
        if (footer) footer.textContent = "تنطبق ترجمة العناوين على المحادثات الجديدة فقط بعد التفعيل. أما الترجمات الأخرى فتُعرض محليًا دون تعديل الأصل.";
      } else if (dev.kind === "uk") {
        if (hdr) hdr.textContent = "Розумний переклад";
        if (titleLbl) titleLbl.textContent = "Переклад заголовків чатів";
        if (titleDesc) titleDesc.textContent = "Автоматично перекладає англійські заголовки нових чатів українською";
        if (chapterLbl) chapterLbl.textContent = "Переклад розділів змісту";
        if (chapterDesc) chapterDesc.textContent = "Перекладає англійські назви розділів українською під час відкриття змісту";
        if (liveStatusLbl) liveStatusLbl.textContent = "Переклад поточного статусу";
        if (liveStatusDesc) liveStatusDesc.textContent = "Перекладає зведення статусу та списки кроків під час роботи українською";
        if (detailLbl) detailLbl.textContent = "Переклад кроків виконання";
        if (detailDesc) detailDesc.textContent = "Перекладає деталі кроків і перебіг міркувань під час розгортання блоку";
        if (swarmLbl) swarmLbl.textContent = "Переклад дошки Swarm";
        if (swarmDesc) swarmDesc.textContent = "Перекладає заголовки, цілі, гілки, статуси й дописи дошки Swarm українською";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Переклад підсумку дзвінка";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Перекладає англійський підсумок голосового дзвінка українською під час розгортання картки";
        if (footer) footer.textContent = "Переклад заголовків застосовується лише до нових чатів після ввімкнення. Інші переклади відображаються локально без зміни вихідних даних.";
      } else if (dev.kind === "he") {
        if (hdr) hdr.textContent = "תרגום חכם";
        if (titleLbl) titleLbl.textContent = "תרגום כותרות שיחה";
        if (titleDesc) titleDesc.textContent = "מתרגם אוטומטית כותרות באנגלית של שיחות חדשות לעברית";
        if (chapterLbl) chapterLbl.textContent = "תרגום כותרות מתווה";
        if (chapterDesc) chapterDesc.textContent = "מתרגם כותרות פרקים באנגלית לעברית בעת פתיחת המתווה";
        if (liveStatusLbl) liveStatusLbl.textContent = "תרגום סטטוס בזמן אמת";
        if (liveStatusDesc) liveStatusDesc.textContent = "מתרגם תקצירי סטטוס פעילים ורשימות שלבים לעברית";
        if (detailLbl) detailLbl.textContent = "תרגום שלבי ביצוע";
        if (detailDesc) detailDesc.textContent = "מתרגם פרטי שלבים ותהליך חשיבה באנגלית לעברית בעת הרחבה";
        if (swarmLbl) swarmLbl.textContent = "תרגום לוח Swarm";
        if (swarmDesc) swarmDesc.textContent = "מתרגם כותרות, יעדים, שרשורים, סטטוסים והודעות בלוח Swarm לעברית";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "תרגום סיכום שיחה";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "מתרגם סיכום שיחה קולית באנגלית לעברית בעת הרחבת בועת השיחה";
        if (footer) footer.textContent = "תרגום כותרות חל רק על שיחות חדשות לאחר ההפעלה. שאר התרגומים מוצגים מקומית בלבד ואינם משנים את הרשומה המקורית.";
      } else if (dev.kind === "ms") {
        if (hdr) hdr.textContent = "Terjemahan Pintar";
        if (titleLbl) titleLbl.textContent = "Terjemahan Tajuk Sembang";
        if (titleDesc) titleDesc.textContent = "Terjemahkan tajuk bahasa Inggeris sembang baharu ke Bahasa Melayu secara automatik";
        if (chapterLbl) chapterLbl.textContent = "Terjemahan Rangka Bab";
        if (chapterDesc) chapterDesc.textContent = "Terjemahkan tajuk bab bahasa Inggeris ke Bahasa Melayu apabila membuka rangka sembang";
        if (liveStatusLbl) liveStatusLbl.textContent = "Terjemahan Status Langsung";
        if (liveStatusDesc) liveStatusDesc.textContent = "Terjemahkan ringkasan status aktif dan senarai langkah ke Bahasa Melayu";
        if (detailLbl) detailLbl.textContent = "Terjemahan Langkah Pelaksanaan";
        if (detailDesc) detailDesc.textContent = "Terjemahkan butiran langkah dan proses pemikiran bahasa Inggeris apabila dikembangkan";
        if (swarmLbl) swarmLbl.textContent = "Terjemahan Papan Swarm";
        if (swarmDesc) swarmDesc.textContent = "Terjemahkan tajuk, matlamat, bebenang, status dan catatan papan Swarm ke Bahasa Melayu";
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Terjemahan Ringkasan Panggilan";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = "Terjemahkan ringkasan panggilan suara bahasa Inggeris ke Bahasa Melayu apabila mengembangkan gelembung panggilan";
        if (footer) footer.textContent = "Terjemahan tajuk hanya terpakai pada sembang baharu selepas didayakan. Terjemahan lain hanya untuk paparan setempat tanpa mengubah rekod asal.";
      } else {
        const targetName = dev.englishName;
        if (hdr) hdr.textContent = "Smart Translation";
        if (titleLbl) titleLbl.textContent = "Conversation Title Translation";
        if (titleDesc) titleDesc.textContent = `Auto-translate new English titles into ${targetName}`;
        if (chapterLbl) chapterLbl.textContent = "Outline Chapter Translation";
        if (chapterDesc) chapterDesc.textContent = `Translate English chapter titles into ${targetName} when opening the outline`;
        if (liveStatusLbl) liveStatusLbl.textContent = "Live Status Translation";
        if (liveStatusDesc) liveStatusDesc.textContent = `Translate live working status and step checklists into ${targetName}`;
        if (detailLbl) detailLbl.textContent = "Execution Step Translation";
        if (detailDesc) detailDesc.textContent = `Translate English details into ${targetName} when expanding steps and thoughts`;
        if (swarmLbl) swarmLbl.textContent = "Swarm Board Translation";
        if (swarmDesc) swarmDesc.textContent = `Translate English swarm titles, goals, threads, statuses, and board posts into ${targetName}`;
        if (voiceSummaryLbl) voiceSummaryLbl.textContent = "Call Summary Translation";
        if (voiceSummaryDesc) voiceSummaryDesc.textContent = `Translate English voice call summaries into ${targetName} when expanding a voice call bubble`;
        if (footer) footer.textContent = "Title translation overwrites new conversations going forward without modifying existing ones. Other translations are display-only.";
      }
    }

    const trDisabled = !aiAssistState.translateAvailable;
    const chkTitle = document.getElementById("settings-ai-title-translate");
    if (chkTitle) {
      chkTitle.checked = Boolean(p.titleTranslateEnabled);
      chkTitle.disabled = trDisabled;
    }
    const chkChapterTitle = document.getElementById("settings-ai-chapter-title-translate");
    if (chkChapterTitle) {
      chkChapterTitle.checked = Boolean(p.chapterTitleTranslateEnabled);
      chkChapterTitle.disabled = trDisabled;
    }
    const chkLiveStatus = document.getElementById("settings-ai-live-status-translate");
    if (chkLiveStatus) {
      chkLiveStatus.checked = Boolean(p.focusTranslateEnabled || p.stepPlanTranslateEnabled);
      chkLiveStatus.disabled = trDisabled;
    }
    const chkStepDetail = document.getElementById("settings-ai-step-detail-translate");
    if (chkStepDetail) {
      chkStepDetail.checked = Boolean(p.stepDetailTranslateEnabled);
      chkStepDetail.disabled = trDisabled;
    }
    const chkSwarm = document.getElementById("settings-ai-swarm-translate");
    if (chkSwarm) {
      chkSwarm.checked = Boolean(p.swarmTranslateEnabled);
      chkSwarm.disabled = trDisabled;
    }
    const chkVoiceSummary = document.getElementById("settings-ai-voice-summary-translate");
    if (chkVoiceSummary) {
      chkVoiceSummary.checked = Boolean(p.voiceSummaryTranslateEnabled);
      chkVoiceSummary.disabled = trDisabled;
    }
    const chkNext = document.getElementById("settings-ai-next-prompt");
    if (chkNext) {
      chkNext.checked = Boolean(p.nextPromptEnabled);
      chkNext.disabled = !aiAssistState.available;
    }

    const chkRehydrate = document.getElementById("settings-ai-rehydrate");
    if (chkRehydrate) {
      chkRehydrate.checked = Boolean(p.postCompactRehydrateEnabled);
    }
    const rehydrateDesc = document.getElementById("settings-ai-rehydrate-desc");
    if (rehydrateDesc) {
      if (p.postCompactRehydrateEnabled && aiAssistState.rehydrateHookInstalled) {
        rehydrateDesc.textContent = p4(
          "已在本机 hooks.json 注册生效",
          "已在本機 hooks.json 註冊生效",
          "PreInvocation hook installed in hooks.json",
          "hooks.json に登録済み",
          "hooks.json içine PreInvocation kancası kuruldu",
          "Hook PreInvocation đã đăng ký trong hooks.json",
          "로컬 hooks.json에 PreInvocation 훅이 등록되었어요",
          "Hook PreInvocation instalado em hooks.json",
          "Хук PreInvocation установлен в hooks.json",
          "Hook PreInvocation instalado en hooks.json",
          "PreInvocation-Hook in hooks.json installiert",
          "Hook PreInvocation installé dans hooks.json",
          "Hook PreInvocation terpasang di hooks.json",
          "ติดตั้ง Hook PreInvocation ใน hooks.json แล้ว",
          "Hook PreInvocation installato in hooks.json",
          "Hook PreInvocation zainstalowany w hooks.json",
          "تم تثبيت Hook PreInvocation في hooks.json",
          "Хук PreInvocation встановлено в hooks.json",
          "Hook מסוג PreInvocation הותקן בקובץ hooks.json",
          "Hook PreInvocation dipasang dalam hooks.json"
        );
      } else {
        rehydrateDesc.textContent = p4(
          "压缩后保留近期上下文与编辑文件要点",
          "壓縮後保留近期上下文與編輯檔案要點",
          "Preserve recent intent & edited files after compaction",
          "圧縮後の文脈欠落を防ぐネイティブフック",
          "Sıkıştırma sonrası son bağlamı ve düzenlenen dosyaları koru",
          "Giữ lại ngữ cảnh gần đây và các tệp đã sửa sau khi nén",
          "압축 후 최근 컨텍스트와 편집한 파일 요점을 유지해요",
          "Preserva o contexto recente e arquivos editados após compactar",
          "Сохраняет недавний контекст и изменённые файлы после сжатия",
          "Conserva el contexto reciente y los archivos editados tras comprimir",
          "Bewahrt aktuellen Kontext und bearbeitete Dateien nach dem Komprimieren",
          "Préserve le contexte récent et les fichiers modifiés après compactage",
          "Pertahankan konteks terbaru & file yang diedit setelah pemadatan",
          "คงบริบทล่าสุดและไฟล์ที่แก้ไขไว้หลังบีบอัด",
          "Conserva intento recente e file modificati dopo la compattazione",
          "Zachowuje bieżący kontekst i edytowane pliki po kompresji",
          "الاحتفاظ بالسياق الأخير والملفات المعدّلة بعد الضغط",
          "Зберігає недавній контекст і змінені файли після стиснення",
          "שומר על ההקשר האחרון והקבצים שנערכו לאחר הדחיסה",
          "Kekalkan konteks terkini & fail yang disunting selepas pemampatan"
        );
      }
    }

    renderAutoCompactWeb(p);
    renderRehydrateScopeWeb(p);

    const modelEl = document.getElementById("settings-ai-model-name");
    if (modelEl) {
      modelEl.textContent = getEngineSummaryLabelWeb();
      modelEl.classList.toggle("is-custom-engine", Boolean(aiAssistState.usingCustomEngine));
    }

    const engFooter = document.getElementById("settings-ai-engine-footer");
    if (engFooter) {
      if (syncErrorText) {
        engFooter.textContent = syncErrorText;
      } else if (aiAssistState.usingCustomEngine) {
        const activeName = aiAssistState.modelName || p4("自定义引擎", "自訂引擎", "Custom", "カスタム", "Özel", "Tùy chỉnh", "사용자 지정", "Personalizado", "Свой движок", "Personalizado", "Eigene API", "API personnalisée", "Kustom", "กำหนดเอง", "Personalizzata", "Własne API", "مخصص", "Власний API", "מותאם אישית", "Tersuai");
        engFooter.textContent = p4(
          `当前已切换至自有 API 通道（${activeName}），由本机网关直连执行，不占用 Antigravity 额度。`,
          `目前已切換至自訂 API 通道（${activeName}），由本機閘道直連執行，不佔用 Antigravity 額度。`,
          `Using your custom API engine (${activeName}). Runs through your local gateway without consuming Antigravity quota.`,
          `独自の API エンジン（${activeName}）を使用中です。Antigravity のクォータを消費せずローカルゲートウェイ経由で実行されます。`,
          `Özel API motorunuz (${activeName}) kullanılıyor. Antigravity kotasını harcamadan yerel ağ geçidi üzerinden çalışır.`,
          `Đang dùng động cơ API tùy chỉnh (${activeName}) qua Gateway cục bộ, không tiêu tốn hạn mức Antigravity.`,
          `사용자 지정 API 엔진(${activeName})을 사용 중이에요. Antigravity 할당량을 쓰지 않고 로컬 게이트웨이로 실행돼요.`,
          `Usando sua API própria (${activeName}) via gateway local, sem consumir cota do Antigravity.`,
          `Используется ваш API-движок (${activeName}) через локальный шлюз, без расхода квоты Antigravity.`,
          `Usando tu motor de API propia (${activeName}) vía Gateway local, sin consumir cuota de Antigravity.`,
          `Nutzt deine eigene API (${activeName}) über das lokale Gateway, ohne Antigravity-Kontingent zu verbrauchen.`,
          `Utilise votre API personnalisée (${activeName}) via votre Gateway local, sans consommer le quota Antigravity.`,
          `Menggunakan mesin API kustom Anda (${activeName}) melalui Gateway lokal tanpa memakai kuota Antigravity.`,
          `กำลังใช้เอ็นจิน API ที่กำหนดเอง (${activeName}) ผ่าน Gateway ในเครื่องโดยไม่ใช้โควตา Antigravity`,
          `Utilizzi la tua API personalizzata (${activeName}) tramite il Gateway locale, senza consumare quota Antigravity.`,
          `Używasz własnego silnika API (${activeName}) przez lokalny Gateway bez zużywania limitu Antigravity.`,
          `تستخدم محرك API المخصص (${activeName}) عبر Gateway المحلي دون استهلاك حصة Antigravity.`,
          `Використовується ваш власний API-рушій (${activeName}) через локальний шлюз без витрат квоти Antigravity.`,
          `פועל באמצעות מנוע ה-API המותאם שלך (${activeName}) דרך ה-Gateway המקומי ללא צריכת מכסת Antigravity.`,
          `Menggunakan enjin API tersuai anda (${activeName}) melalui Gateway tempatan tanpa menggunakan kuota Antigravity.`
        );
      } else if (!aiAssistState.available) {
        const isBuiltinExplicit = String(aiAssistState.prefs.engineMode || "").trim().toLowerCase() === "builtin";
        engFooter.textContent = isBuiltinExplicit
          ? p4(
            "当前 Antigravity 版本不支持原生 GetModelResponse，可点进上方切换自有 API Key。",
            "目前 Antigravity 版本不支援原生 GetModelResponse，可點進上方切換自訂 API Key。",
            "This Antigravity version does not support native GetModelResponse. Tap above to configure your own API key.",
            "現在の Antigravity バージョンでは GetModelResponse に対応していません。上から独自の API キーを設定できます。",
            "Bu Antigravity sürümü yerleşik GetModelResponse desteklemiyor. Kendi API anahtarınızı yapılandırmak için yukarı dokunun.",
            "Phiên bản Antigravity này không hỗ trợ GetModelResponse gốc. Nhấn ở trên để cấu hình API Key riêng.",
            "현재 Antigravity 버전은 기본 GetModelResponse를 지원하지 않아요. 위에서 직접 API 키를 설정해 보세요.",
            "Esta versão do Antigravity não suporta GetModelResponse nativo. Toque acima para configurar sua própria API Key.",
            "Эта версия Antigravity не поддерживает встроенный GetModelResponse. Нажмите выше, чтобы настроить свой API-ключ.",
            "Esta versión de Antigravity no admite GetModelResponse nativo. Toca arriba para configurar tu propia API Key.",
            "Diese Antigravity-Version unterstützt kein natives GetModelResponse. Tippe oben, um deinen eigenen API-Key einzurichten.",
            "Cette version d'Antigravity ne prend pas en charge GetModelResponse natif. Touchez ci-dessus pour configurer votre propre clé API.",
            "Versi Antigravity ini tidak mendukung GetModelResponse bawaan. Ketuk di atas untuk mengatur API Key Anda sendiri.",
            "Antigravity เวอร์ชันนี้ไม่รองรับ GetModelResponse ในตัว แตะด้านบนเพื่อตั้งค่า API Key ของคุณเอง",
            "Questa versione di Antigravity non supporta GetModelResponse nativo. Tocca sopra per configurare la tua API Key.",
            "Ta wersja Antigravity nie obsługuje natywnego GetModelResponse. Dotknij powyżej, aby skonfigurować własny klucz API.",
            "لا يدعم هذا الإصدار من Antigravity واجهة GetModelResponse المدمجة. اضغط أعلاه لتهيئة مفتاح API الخاص بك.",
            "Ця версія Antigravity не підтримує вбудований GetModelResponse. Натисніть вище, щоб налаштувати власний API-ключ.",
            "גרסה זו של Antigravity אינה תומכת ב-GetModelResponse מובנה. הקישו למעלה כדי להגדיר מפתח API משלכם.",
            "Versi Antigravity ini tidak menyokong GetModelResponse terbina dalam. Ketik di atas untuk mengkonfigurasi API Key anda sendiri."
          )
          : p4(
            "请先点进上方配置自有 API Key 后开启智能辅助（除非手动选择 Antigravity 内置通道，否则不会使用内置接口）。",
            "請先點進上方設定自訂 API Key 後開啟智慧輔助（除非手動選擇 Antigravity 內建通道，否則不會使用內建 API）。",
            "Tap above to configure your own API key first. Antigravity Built-in is never used unless explicitly selected.",
            "先に上から独自の API キーを設定してください（手動で Antigravity 内蔵を選択しない限り内蔵 API は使用されません）。",
            "Önce kendi API anahtarınızı yapılandırmak için yukarı dokunun. Açıkça seçilmedikçe Antigravity Yerleşik kullanılmaz.",
            "Nhấn ở trên để cấu hình API Key riêng trước khi bật Trợ lý AI (không tự dùng kênh tích hợp trừ khi bạn chọn thủ công).",
            "먼저 위에서 직접 API 키를 설정해 주세요. Antigravity 내장은 직접 선택하지 않으면 사용되지 않아요.",
            "Toque acima para configurar sua API Key primeiro. O modo integrado ao Antigravity só é usado se selecionado manualmente.",
            "Сначала нажмите выше и настройте свой API-ключ для ИИ-ассистента (встроенный канал Antigravity не используется без явного выбора).",
            "Toca arriba para configurar tu propia API Key primero. El canal integrado de Antigravity solo se usa si lo seleccionas manualmente.",
            "Tippe zuerst oben, um deinen eigenen API-Key einzurichten. Der integrierte Antigravity-Kanal wird nur bei manueller Auswahl genutzt.",
            "Touchez ci-dessus pour configurer votre clé API d'abord. Le canal intégré Antigravity n'est utilisé que sur choix explicite.",
            "Ketuk di atas untuk mengatur API Key Anda terlebih dahulu. Kanal bawaan Antigravity hanya dipakai jika dipilih manual.",
            "แตะด้านบนเพื่อตั้งค่า API Key ของคุณก่อน ระบบจะไม่ใช้ช่องทางในตัวของ Antigravity เว้นแต่คุณจะเลือกเอง",
            "Tocca sopra per configurare prima la tua API Key. Il canale integrato Antigravity non viene usato se non selezionato manualmente.",
            "Dotknij powyżej, aby najpierw skonfigurować własny klucz API. Wbudowany kanał Antigravity nie jest używany bez ręcznego wyboru.",
            "اضغط أعلاه لتهيئة مفتاح API الخاص بك أولًا. لا تُستخدم قناة Antigravity المدمجة إلا عند اختيارها يدويًا.",
            "Спочатку натисніть вище та налаштуйте власний API-ключ. Вбудований канал Antigravity не використовується без явного вибору.",
            "הקישו למעלה כדי להגדיר תחילה מפתח API משלכם. ערוץ Antigravity המובנה לא ישמש אלא אם ייבחר ידנית.",
            "Ketik di atas untuk mengkonfigurasi API Key anda dahulu. Saluran Antigravity Terbina Dalam tidak akan digunakan kecuali dipilih secara manual."
          );
      } else {
        engFooter.textContent = p4(
          "当前已手动选择 Antigravity 内置通道；如需独立额度或自定义模型，可点进上方切换自有 API Key。",
          "目前已手動選擇 Antigravity 內建通道；如需獨立額度或自訂模型，可點進上方切換自訂 API Key。",
          "Using explicitly selected Antigravity Built-in channel. Tap above to switch to a custom Gemini / OpenAI / Anthropic API key.",
          "手動選択された Antigravity 内蔵チャネルを使用中です。上から独自の API キーに切り替えられます。",
          "Açıkça seçilen Antigravity Yerleşik kanalı kullanılıyor. Özel Gemini / OpenAI / Anthropic API anahtarı için yukarı dokunun.",
          "Đang dùng kênh tích hợp Antigravity bạn đã chọn. Nhấn ở trên để chuyển sang API Key Gemini / OpenAI / Anthropic riêng.",
          "수동으로 선택한 Antigravity 내장 채널을 사용 중이에요. 위에서 Gemini / OpenAI / Anthropic API 키로 전환할 수 있어요.",
          "Usando o canal integrado ao Antigravity selecionado manualmente. Toque acima para mudar para sua API Key Gemini / OpenAI / Anthropic.",
          "Вручную выбран встроенный канал Antigravity. Нажмите выше, чтобы переключиться на свой API-ключ Gemini / OpenAI / Anthropic.",
          "Usando el canal integrado de Antigravity seleccionado manualmente. Toca arriba para cambiar a tu API Key de Gemini / OpenAI / Anthropic.",
          "Der manuell gewählte integrierte Antigravity-Kanal ist aktiv. Tippe oben, um auf deinen eigenen Gemini-, OpenAI- oder Anthropic-API-Key zu wechseln.",
          "Canal intégré Antigravity sélectionné manuellement. Touchez ci-dessus pour passer à votre clé API Gemini / OpenAI / Anthropic.",
          "Menggunakan kanal bawaan Antigravity yang dipilih manual. Ketuk di atas untuk beralih ke API Key Gemini / OpenAI / Anthropic sendiri.",
          "กำลังใช้ช่องทางในตัวของ Antigravity ที่คุณเลือกเอง แตะด้านบนเพื่อเปลี่ยนไปใช้ API Key ของ Gemini / OpenAI / Anthropic",
          "Canale integrato Antigravity selezionato manualmente. Tocca sopra per passare a una API Key Gemini / OpenAI / Anthropic.",
          "Używasz ręcznie wybranego wbudowanego kanału Antigravity. Dotknij powyżej, aby przełączyć się na własny klucz API Gemini / OpenAI / Anthropic.",
          "تستخدم قناة Antigravity المدمجة المختارة يدويًا. اضغط أعلاه للتبديل إلى مفتاح API مخصص من Gemini أو OpenAI أو Anthropic.",
          "Використовується вручну вибраний вбудований канал Antigravity. Натисніть вище, щоб перейти на власний API-ключ Gemini / OpenAI / Anthropic.",
          "נעשה שימוש בערוץ Antigravity המובנה שנבחר ידנית. הקישו למעלה כדי לעבור למפתח API מותאם של Gemini / OpenAI / Anthropic.",
          "Menggunakan saluran Antigravity Terbina Dalam yang dipilih secara manual. Ketik di atas untuk bertukar kepada API Key Gemini / OpenAI / Anthropic tersuai."
        );
      }
    }

    const trEngineEl = document.getElementById("settings-smart-translate-engine-name");
    if (trEngineEl) {
      trEngineEl.textContent = getTranslateEngineSummaryLabelWeb(false);
      trEngineEl.classList.toggle("is-custom-engine", Boolean(aiAssistState.translateUsingCustomEngine && String(p.translateEngineMode || "").trim()));
    }

    const trFooter = document.getElementById("settings-smart-translate-engine-footer");
    if (trFooter) {
      const trMode = String(p.translateEngineMode || "").trim().toLowerCase();
      if (syncErrorText) {
        trFooter.textContent = syncErrorText;
      } else if (!trMode || trMode === "inherit") {
        trFooter.textContent = aiAssistState.available
          ? p4(
            `当前跟随「智能辅助」主引擎（${getEngineSummaryLabelWeb()}），无需重复配置 API Key；也可点进上方单独指定翻译模型。`,
            `目前跟隨「智慧輔助」主引擎（${getEngineSummaryLabelWeb()}），無需重複設定 API Key；亦可點進上方單獨指定翻譯模型。`,
            `Following the primary AI Assist engine (${getEngineSummaryLabelWeb()}). Tap above to override with a dedicated translation model.`,
            `「AI アシスト」のメインエンジン（${getEngineSummaryLabelWeb()}）に追従中です。上から専用モデルを指定することもできます。`,
            `Ana AI Yardım motorunu (${getEngineSummaryLabelWeb()}) izliyor. Ayrı bir çeviri modeli seçmek için yukarı dokunun.`,
            `Đang theo động cơ chính Trợ lý AI (${getEngineSummaryLabelWeb()}). Nhấn ở trên để chỉ định mô hình dịch riêng.`,
            `AI 어시스트 기본 엔진(${getEngineSummaryLabelWeb()})을 따르고 있어요. 위에서 전용 번역 모델을 별도로 지정할 수도 있어요.`,
            `Seguindo o motor principal do Assistente de IA (${getEngineSummaryLabelWeb()}). Toque acima para definir um modelo dedicado.`,
            `Используется основной движок ИИ-ассистента (${getEngineSummaryLabelWeb()}). Нажмите выше, чтобы задать отдельную модель перевода.`,
            `Siguiendo el motor principal del Asistente IA (${getEngineSummaryLabelWeb()}). Toca arriba para elegir un modelo dedicado.`,
            `Folgt der Haupt-KI-Engine (${getEngineSummaryLabelWeb()}). Tippe oben, um ein eigenes Übersetzungsmodell festzulegen.`,
            `Suit le moteur principal de l'Assistant IA (${getEngineSummaryLabelWeb()}). Touchez ci-dessus pour choisir un modèle dédié.`,
            `Mengikuti mesin utama Asisten AI (${getEngineSummaryLabelWeb()}). Ketuk di atas untuk menetapkan model terjemahan khusus.`,
            `กำลังใช้ตามเอนจินหลักผู้ช่วย AI (${getEngineSummaryLabelWeb()}) แตะด้านบนเพื่อกำหนดโมเดลแปลเฉพาะได้`,
            `Segue il motore principale AI (${getEngineSummaryLabelWeb()}). Tocca sopra per impostare un modello di traduzione dedicato.`,
            `Korzysta z głównego silnika Asystenta AI (${getEngineSummaryLabelWeb()}). Dotknij powyżej, aby ustawić osobny model tłumaczenia.`,
            `يتبع المحرك الرئيسي لمساعد AI (${getEngineSummaryLabelWeb()}). اضغط أعلاه لتخصيص نموذج ترجمة منفصل.`,
            `Використовує основний рушій ШІ-помічника (${getEngineSummaryLabelWeb()}). Натисніть вище, щоб задати окрему модель перекладу.`,
            `עוקב אחר המנוע הראשי של עוזר AI (${getEngineSummaryLabelWeb()}). הקישו למעלה כדי לבחור מודל תרגום נפרד.`,
            `Mengikuti enjin utama Pembantu AI (${getEngineSummaryLabelWeb()}). Ketik di atas untuk menetapkan model terjemahan khusus.`
          )
          : p4(
            "当前跟随「智能辅助」主引擎，但主引擎尚未配置；请点进上方前往配置主引擎，或直接选择独立翻译通道。",
            "目前跟隨「智慧輔助」主引擎，但主引擎尚未設定；請點進上方前往設定主引擎，或直接選擇獨立翻譯通道。",
            "Following the primary AI Assist engine, which is not configured yet. Tap above to configure it or choose a dedicated translation provider.",
            "メインの AI アシストエンジンに追従中ですが未設定です。上からメインエンジンを設定するか、専用プロバイダーを選択してください。",
            "Ana AI Yardım motoru henüz yapılandırılmadı. Yapılandırmak veya ayrı bir çeviri kanalı seçmek için yukarı dokunun.",
            "Động cơ chính Trợ lý AI chưa được cấu hình. Nhấn ở trên để cấu hình hoặc chọn kênh dịch độc lập.",
            "AI 어시스트 기본 엔진이 아직 설정되지 않았습니다. 위를 탭해 기본 엔진을 설정하거나 전용 번역 채널을 선택하십시오.",
            "O motor principal do Assistente de IA ainda não está configurado. Toque acima para configurá-lo ou escolher um canal dedicado.",
            "Основной движок ИИ-ассистента ещё не настроен. Нажмите выше, чтобы настроить его или выбрать отдельный канал перевода.",
            "El motor principal del Asistente IA aún no está configurado. Toca arriba para configurarlo o elegir un canal propio.",
            "Die Haupt-KI-Engine ist noch nicht eingerichtet. Tippe oben, um sie einzurichten oder einen eigenen Übersetzungskanal zu wählen.",
            "Le moteur principal de l'Assistant IA n'est pas encore configuré. Touchez ci-dessus pour le configurer ou choisir un canal dédié.",
            "Mesin utama Asisten AI belum dikonfigurasi. Ketuk di atas untuk mengaturnya atau pilih kanal terjemahan mandiri.",
            "เอนจินหลักผู้ช่วย AI ยังไม่ได้ตั้งค่า แตะด้านบนเพื่อไปตั้งค่าหรือเลือกช่องทางแปลอิสระ",
            "Il motore principale AI non è ancora configurato. Tocca sopra per configurarlo o scegliere un canale dedicato.",
            "Główny silnik Asystenta AI nie jest skonfigurowany. Dotknij powyżej, aby go skonfigurować lub wybrać osobny kanał.",
            "المحرك الرئيسي لمساعد AI غير مهيأ بعد. اضغط أعلاه لتهيئته أو اختر قناة ترجمة مستقلة.",
            "Основний рушій ШІ-помічника ще не налаштовано. Натисніть вище, щоб налаштувати його або вибрати окремий канал.",
            "המנוע הראשי של עוזר AI טרם הוגדר. הקישו למעלה כדי להגדיר אותו או לבחור ערוץ תרגום נפרד.",
            "Enjin utama Pembantu AI belum dikonfigurasi. Ketik di atas untuk mengaturnya atau pilih saluran terjemahan berasingan."
          );
      } else if (activeMachineNameWeb()) {
        const spec = aiAssistState.providers.find((item) => item.id === trMode);
        trFooter.textContent = [activeMachineNameWeb(), spec.notice].filter(Boolean).join(" · ");
      } else if (aiAssistState.translateUsingCustomEngine) {
        const activeName = aiAssistState.translateModelName || p4("自定义引擎", "自訂引擎", "Custom", "カスタム", "Özel", "Tùy chỉnh", "사용자 지정", "Personalizado", "Свой движок", "Personalizado", "Eigene API", "API personnalisée", "Kustom", "กำหนดเอง", "Personalizzata", "Własne API", "مخصص", "Власний API", "מותאם אישית", "Tersuai");
        trFooter.textContent = p4(
          `当前智能翻译已独立使用自有 API（${activeName}），不占用 Antigravity 额度。`,
          `目前智慧翻譯已獨立使用自訂 API（${activeName}），不佔用 Antigravity 額度。`,
          `Smart Translation is using a dedicated custom API (${activeName}) without consuming Antigravity quota.`,
          `スマート翻訳は専用の独自 API（${activeName}）で実行中です。`,
          `Akıllı Çeviri ayrı bir özel API (${activeName}) kullanıyor.`,
          `Dịch thông minh đang dùng API tùy chỉnh riêng (${activeName}).`,
          `스마트 번역이 전용 API(${activeName})를 독립 사용 중이에요.`,
          `A Tradução Inteligente está usando uma API própria dedicada (${activeName}).`,
          `Умный перевод использует отдельный собственный API (${activeName}).`,
          `La Traducción inteligente usa una API propia dedicada (${activeName}).`,
          `Smarte Übersetzung nutzt eine eigene API (${activeName}).`,
          `La Traduction intelligente utilise une API personnalisée dédiée (${activeName}).`,
          `Terjemahan Cerdas menggunakan API kustom tersendiri (${activeName}).`,
          `การแปลอัจฉริยะกำลังใช้ API กำหนดเองแยกต่างหาก (${activeName})`,
          `La Traduzione intelligente usa un'API personalizzata dedicata (${activeName}).`,
          `Inteligentne tłumaczenie korzysta z osobnego własnego API (${activeName}).`,
          `تستخدم الترجمة الذكية واجهة API مخصصة مستقلة (${activeName}).`,
          `Розумний переклад використовує окремий власний API (${activeName}).`,
          `תרגום חכם משתמש ב-API מותאם נפרד (${activeName}).`,
          `Terjemahan Pintar menggunakan API tersuai berasingan (${activeName}).`
        );
      } else if (trMode === "builtin") {
        trFooter.textContent = p4(
          "当前智能翻译已独立选择 Antigravity 内置通道；可点进上方切回「跟随智能辅助引擎」或自有 API。",
          "目前智慧翻譯已獨立選擇 Antigravity 內建通道；可點進上方切回「跟隨智慧輔助引擎」或自訂 API。",
          "Smart Translation is using Antigravity Built-in independently. Tap above to follow AI Assist or switch to a custom API.",
          "スマート翻訳は単独で Antigravity 内蔵を使用中です。上から追従または独自 API に切り替えられます。",
          "Akıllı Çeviri bağımsız olarak Antigravity Yerleşik kullanıyor.",
          "Dịch thông minh đang dùng độc lập kênh Antigravity tích hợp.",
          "스마트 번역이 독립적으로 Antigravity 내장 채널을 사용 중이에요.",
          "A Tradução Inteligente está usando o Antigravity Integrado de forma independente.",
          "Умный перевод отдельно использует встроенный канал Antigravity.",
          "La Traducción inteligente usa Antigravity integrado de forma independiente.",
          "Smarte Übersetzung nutzt eigenständig den integrierten Antigravity-Kanal.",
          "La Traduction intelligente utilise indépendamment Antigravity intégré.",
          "Terjemahan Cerdas menggunakan Antigravity Bawaan secara mandiri.",
          "การแปลอัจฉริยะกำลังใช้ช่องทางในตัวของ Antigravity แยกต่างหาก",
          "La Traduzione intelligente usa indipendentemente Antigravity integrato.",
          "Inteligentne tłumaczenie korzysta osobno z wbudowanego kanału Antigravity.",
          "تستخدم الترجمة الذكية قناة Antigravity المدمجة بشكل مستقل.",
          "Розумний переклад окремо використовує вбудований канал Antigravity.",
          "תרגום חכם משתמש באופן עצמאי בערוץ Antigravity המובנה.",
          "Terjemahan Pintar menggunakan Antigravity Terbina Dalam secara berasingan."
        );
      } else {
        trFooter.textContent = p4(
          "当前独立翻译通道尚未配置有效 API Key，请点进上方补全凭据或切换为「跟随智能辅助引擎」。",
          "目前獨立翻譯通道尚未設定有效 API Key，請點進上方補全憑證或切換為「跟隨智慧輔助引擎」。",
          "Dedicated translation channel has no API key configured. Tap above to add credentials or follow AI Assist.",
          "専用の翻訳チャネルに API キーが未設定です。上から設定するかメインエンジン追従に戻してください。",
          "Ayrı çeviri kanalında API anahtarı yok. Eklemek veya ana motoru izlemek için yukarı dokunun.",
          "Kênh dịch độc lập chưa có API Key. Nhấn ở trên để bổ sung hoặc chuyển sang theo Trợ lý AI.",
          "전용 번역 채널에 API 키가 설정되지 않았어요. 위에서 입력하거나 AI 어시스트 따르기로 변경하세요.",
          "O canal dedicado de tradução não tem API Key. Toque acima para adicionar ou seguir o Assistente de IA.",
          "Для отдельного канала перевода не задан API-ключ. Нажмите выше или выберите следование за ИИ-ассистентом.",
          "El canal de traducción dedicado no tiene API Key. Toca arriba para añadirla o seguir al Asistente IA.",
          "Für den eigenen Übersetzungskanal fehlt ein API-Key. Tippe oben, um ihn einzutragen oder der Haupt-Engine zu folgen.",
          "Le canal de traduction dédié n'a pas de clé API. Touchez ci-dessus pour l'ajouter ou suivre l'Assistant IA.",
          "Kanal terjemahan mandiri belum memiliki API Key. Ketuk di atas untuk menambahkan atau ikuti Asisten AI.",
          "ช่องทางแปลอิสระยังไม่มี API Key แตะด้านบนเพื่อเพิ่มหรือสลับกลับไปใช้ตามผู้ช่วย AI",
          "Il canale di traduzione dedicato non ha una API Key. Tocca sopra per aggiungerla o seguire l'Assistente AI.",
          "Osobny kanał tłumaczenia nie ma klucza API. Dotknij powyżej, aby go dodać lub użyć silnika Asystenta AI.",
          "لا تحتوي قناة الترجمة المستقلة على API Key. اضغط أعلاه لإضافته أو لمتابعة مساعد AI.",
          "Для окремого каналу перекладу не вказано API-ключ. Натисніть вище, щоб додати його або наслідувати ШІ-помічника.",
          "לערוץ התרגום הנפרד לא הוגדר מפתח API. הקישו למעלה להוספה או למעקב אחר עוזר AI.",
          "Saluran terjemahan berasingan tiada API Key. Ketik di atas untuk menambah atau ikut Pembantu AI."
        );
      }
    }

    const sttNameEl = document.getElementById("settings-ai-stt-name");
    if (sttNameEl) {
      sttNameEl.textContent = getDictationSummaryLabelWeb();
      sttNameEl.classList.toggle("is-custom-engine", Boolean(aiAssistState.dictationUsingCustomEngine));
    }
    const sttFooter = document.getElementById("settings-ai-stt-footer");
    if (sttFooter) {
      const dm = String(p.dictationEngineMode || "").trim().toLowerCase();
      if (aiAssistState.dictationUsingCustomEngine) {
        const display = aiAssistState.dictationDisplayName || p.dictationModel || p.dictationBaseUrl || t("自定义 OpenAI 兼容 STT");
        sttFooter.textContent = t("当前语音听写已切换为自定义 STT（%@），音频仅发往所配地址，失败时直接报错不回退 Google。").replace("%@", display);
      } else if (dm === "openai_stt") {
        sttFooter.textContent = t("当前已选择自定义 STT，但尚未配置 Base URL；点进上方补全接口地址后生效。");
      } else {
        sttFooter.textContent = t("默认使用 Antigravity 原生语音听写；也可切换为本地 SenseVoice / Whisper 或任意 OpenAI 兼容 STT 接口。");
      }
    }

    renderAIAssistEngineSubpage();
    renderDictationEngineSubpage();
  }

