  // ---- Desktop Sidebar Footer Widgets (Quota Card + Dedicated AI Translate Row) & Modal UI ----

  const QUOTA_COLLAPSE_KEY = "mgy_desktop_quota_collapsed";
  const quotaState = {
    groups: [],
    loading: false,
    error: "",
    lastFetchedAt: 0,
    collapsed: (() => {
      try { return localStorage.getItem(QUOTA_COLLAPSE_KEY) === "1"; } catch (_) { return false; }
    })()
  };

  const QL = IS_EN ? {
    title: "Model Quota",
    titleShort: "Quota",
    refresh: "Refresh quota",
    loading: "Loading quota...",
    unavailable: "Quota unavailable",
    w5h: "5h",
    wWeek: "Week",
    engineOff: "Off",
    engineUnset: "Unset",
    engineBuiltin: "Built-in",
    engineCustom: "Custom"
  } : IS_TR ? {
    title: "Model Kotası",
    titleShort: "Kota",
    refresh: "Kotayı yenile",
    loading: "Kota yükleniyor...",
    unavailable: "Kota alınamıyor",
    w5h: "5sa",
    wWeek: "Hafta",
    engineOff: "Kapalı",
    engineUnset: "Ayarlı değil",
    engineBuiltin: "Dahili",
    engineCustom: "Özel"
  } : IS_VI ? {
    title: "Hạn mức mô hình",
    titleShort: "Hạn mức",
    refresh: "Làm mới hạn mức",
    loading: "Đang tải hạn mức...",
    unavailable: "Không có dữ liệu hạn mức",
    w5h: "5g",
    wWeek: "Tuần",
    engineOff: "Tắt",
    engineUnset: "Chưa cấu hình",
    engineBuiltin: "Tích hợp",
    engineCustom: "Tùy chỉnh"
  } : IS_KO ? {
    title: "모델 할당량",
    titleShort: "할당량",
    refresh: "할당량 새로고침",
    loading: "할당량 불러오는 중...",
    unavailable: "할당량 정보 없음",
    w5h: "5시간",
    wWeek: "주간",
    engineOff: "꺼짐",
    engineUnset: "미설정",
    engineBuiltin: "내장",
    engineCustom: "사용자 지정"
  } : IS_PT_BR ? {
    title: "Cota de modelos",
    titleShort: "Cota",
    refresh: "Atualizar cota",
    loading: "Carregando cota...",
    unavailable: "Cota indisponível",
    w5h: "5h",
    wWeek: "Sem.",
    engineOff: "Desativado",
    engineUnset: "Não definido",
    engineBuiltin: "Integrado",
    engineCustom: "Personalizado"
  } : IS_RU ? {
    title: "Квота моделей",
    titleShort: "Квота",
    refresh: "Обновить квоту",
    loading: "Загрузка квоты...",
    unavailable: "Квота недоступна",
    w5h: "5ч",
    wWeek: "Нед.",
    engineOff: "Выкл.",
    engineUnset: "Не задан",
    engineBuiltin: "Встроен.",
    engineCustom: "Свой"
  } : IS_ES ? {
    title: "Cuota de modelos",
    titleShort: "Cuota",
    refresh: "Actualizar cuota",
    loading: "Cargando cuota...",
    unavailable: "Cuota no disponible",
    w5h: "5h",
    wWeek: "Sem.",
    engineOff: "Desact.",
    engineUnset: "Sin config.",
    engineBuiltin: "Integrado",
    engineCustom: "Personalizado"
  } : IS_DE ? {
    title: "Modellkontingent",
    titleShort: "Kontingent",
    refresh: "Kontingent aktualisieren",
    loading: "Kontingent wird geladen...",
    unavailable: "Kontingent nicht verfügbar",
    w5h: "5 Std.",
    wWeek: "Woche",
    engineOff: "Aus",
    engineUnset: "Nicht konfig.",
    engineBuiltin: "Integriert",
    engineCustom: "Benutzerdef."
  } : IS_FR ? {
    title: "Quota des modèles",
    titleShort: "Quota",
    refresh: "Actualiser le quota",
    loading: "Chargement du quota...",
    unavailable: "Quota indisponible",
    w5h: "5 h",
    wWeek: "Sem.",
    engineOff: "Désact.",
    engineUnset: "Non défini",
    engineBuiltin: "Intégré",
    engineCustom: "Personnalisé"
  } : IS_ID ? {
    title: "Kuota Model",
    titleShort: "Kuota",
    refresh: "Muat ulang kuota",
    loading: "Memuat kuota...",
    unavailable: "Kuota tidak tersedia",
    w5h: "5j",
    wWeek: "Minggu",
    engineOff: "Nonaktif",
    engineUnset: "Belum diatur",
    engineBuiltin: "Bawaan",
    engineCustom: "Kustom"
  } : IS_TH ? {
    title: "โควตาโมเดล",
    titleShort: "โควตา",
    refresh: "รีเฟรชโควตา",
    loading: "กำลังโหลดโควตา...",
    unavailable: "ไม่มีข้อมูลโควตา",
    w5h: "5 ชม.",
    wWeek: "สัปดาห์",
    engineOff: "ปิด",
    engineUnset: "ยังไม่ตั้งค่า",
    engineBuiltin: "ในตัว",
    engineCustom: "กำหนดเอง"
  } : IS_IT ? {
    title: "Quota modelli",
    titleShort: "Quota",
    refresh: "Aggiorna quota",
    loading: "Caricamento quota...",
    unavailable: "Quota non disponibile",
    w5h: "5h",
    wWeek: "Sett.",
    engineOff: "Off",
    engineUnset: "Non imp.",
    engineBuiltin: "Integrato",
    engineCustom: "Personalizzato"
  } : IS_PL ? {
    title: "Limit modeli",
    titleShort: "Limit",
    refresh: "Odśwież limit",
    loading: "Ładowanie limitu...",
    unavailable: "Limit niedostępny",
    w5h: "5h",
    wWeek: "Tydz.",
    engineOff: "Wył.",
    engineUnset: "Nieust.",
    engineBuiltin: "Wbud.",
    engineCustom: "Własny"
  } : IS_AR ? {
    title: "حصة النماذج",
    titleShort: "الحصة",
    refresh: "تحديث الحصة",
    loading: "جارٍ تحميل الحصة...",
    unavailable: "الحصة غير متاحة",
    w5h: "5س",
    wWeek: "أسبوعي",
    engineOff: "متوقف",
    engineUnset: "غير مضبوط",
    engineBuiltin: "مدمج",
    engineCustom: "مخصص"
  } : IS_UK ? {
    title: "Квота моделей",
    titleShort: "Квота",
    refresh: "Оновити квоту",
    loading: "Завантаження квоти...",
    unavailable: "Квота недоступна",
    w5h: "5год",
    wWeek: "Тижд.",
    engineOff: "Вимк.",
    engineUnset: "Не задано",
    engineBuiltin: "Вбуд.",
    engineCustom: "Власний"
  } : IS_HE ? {
    title: "מכסת מודלים",
    titleShort: "מכסה",
    refresh: "רענן מכסה",
    loading: "טוען מכסה...",
    unavailable: "מכסה לא זמינה",
    w5h: "5ש׳",
    wWeek: "שבועי",
    engineOff: "כבוי",
    engineUnset: "לא הוגדר",
    engineBuiltin: "מובנה",
    engineCustom: "מותאם"
  } : IS_MS ? {
    title: "Kuota Model",
    titleShort: "Kuota",
    refresh: "Muat semula kuota",
    loading: "Memuatkan kuota...",
    unavailable: "Kuota tidak tersedia",
    w5h: "5j",
    wWeek: "Minggu",
    engineOff: "Mati",
    engineUnset: "Belum ditetapkan",
    engineBuiltin: "Terbina dalam",
    engineCustom: "Tersuai"
  } : IS_JA ? {
    title: "残りクォータ",
    titleShort: "残枠",
    refresh: "クォータを更新",
    loading: "読み込み中...",
    unavailable: "取得できません",
    w5h: "5h",
    wWeek: "週",
    engineOff: "オフ",
    engineUnset: "未設定",
    engineBuiltin: "内蔵",
    engineCustom: "カスタム"
  } : IS_ZH_HANT ? {
    title: "模型剩餘額度",
    titleShort: "額度",
    refresh: "重新整理額度",
    loading: "載入額度中...",
    unavailable: "暫無額度資料",
    w5h: "5時",
    wWeek: "每週",
    engineOff: "已關閉",
    engineUnset: "未設定",
    engineBuiltin: "內建",
    engineCustom: "自訂"
  } : {
    title: "模型剩余额度",
    titleShort: "额度",
    refresh: "刷新配额",
    loading: "加载额度中...",
    unavailable: "暂无额度数据",
    w5h: "5小时",
    wWeek: "每周",
    engineOff: "已关闭",
    engineUnset: "未配置",
    engineBuiltin: "内置",
    engineCustom: "自定义"
  };

  function activeMachineName() {
    if (!state.translateAvailable) return "";
    const spec = state.providers.find((provider) => provider.id === state.prefs.translateEngineMode);
    if (!spec?.translationOnly) return "";
    const baseName = spec.name || state.translateModelName || spec.id;
    const mdl = String(state.prefs.translateCustomModel || "").trim();
    return spec.usesModel && mdl ? `${baseName} · ${mdl}` : baseName;
  }

  function footerEngines() {
    const translate = !IS_EN && !!(state.prefs.titleTranslateEnabled || state.prefs.stepPlanTranslateEnabled || state.prefs.focusTranslateEnabled || state.prefs.stepDetailTranslateEnabled || state.prefs.chapterTitleTranslateEnabled || state.prefs.swarmTranslateEnabled || state.prefs.voiceSummaryTranslateEnabled);
    const primary = !!state.prefs.nextPromptEnabled || (translate && !state.prefs.translateEngineMode);
    return { primary, translate };
  }

  function shortEngineTag({ primary, translate } = footerEngines()) {
    if (!translate && !primary) return QL.engineOff;
    const useTr = translate && !primary;
    if (useTr && activeMachineName()) return activeMachineName();
    const isCustom = useTr ? state.translateUsingCustomEngine : state.usingCustomEngine;
    const modeStr = String(useTr ? (state.prefs.translateEngineMode || "") : (state.prefs.engineMode || "")).toLowerCase();
    if (!isCustom) {
      return modeStr === "builtin" ? QL.engineBuiltin : QL.engineUnset;
    }
    const base = String(useTr ? (state.prefs.translateCustomBaseUrl || "") : (state.prefs.customBaseUrl || "")).toLowerCase();
    const mdl = String(useTr ? (state.prefs.translateCustomModel || state.translateModelName || "") : (state.prefs.customModel || state.modelName || ""));
    if (base.includes("deepseek") || mdl.toLowerCase().includes("deepseek")) return "DeepSeek";
    if (base.includes("openrouter")) return "OpenRouter";
    if (base.includes("dashscope") || mdl.toLowerCase().includes("qwen")) return "Qwen";
    if (base.includes("siliconflow")) return "SiliconFlow";
    if (base.includes("127.0.0.1") || base.includes("localhost")) return "Ollama";
    if (modeStr === "anthropic") return "Claude";
    if (modeStr === "gemini") return "Gemini";
    return mdl ? mdl.slice(0, 12) : QL.engineCustom;
  }

  function updateFooterButtonDot() {
    const dot = document.getElementById("mgy-desktop-ai-dot");
    const btn = document.getElementById("mgy-desktop-ai-btn");
    const tag = document.getElementById("mgy-desktop-ai-tag");
    const rightWrap = document.getElementById("mgy-desktop-ai-status");
    if (!dot || !btn) return;
    // T5-014: Never flash "AI · 未配置" before /gateway/ai-assist/prefs resolves
    if (!state.loaded) {
      if (rightWrap) rightWrap.style.display = "none";
      if (tag) tag.textContent = "";
      return;
    }
    const engines = footerEngines();
    const anyOn = engines.translate || engines.primary;
    const isBuiltin = (engines.primary ? state.prefs.engineMode : state.prefs.translateEngineMode) === "builtin";
    const anyCustom = engines.primary ? state.usingCustomEngine : engines.translate && (state.translateUsingCustomEngine || activeMachineName());
    if (rightWrap) {
      rightWrap.style.display = anyOn ? "inline-flex" : "none";
    }
    dot.style.background = !anyOn ? "#64748b" : (anyCustom ? "#22c55e" : (isBuiltin ? "#38bdf8" : "#f59e0b"));
    if (tag) tag.textContent = anyOn ? ("AI · " + shortEngineTag(engines)) : "";
    const labels = [L.modalTitle];
    if (engines.primary) labels.push(`${L2.secAssistEngine}: ${effectiveEngineDisplayLabel(false)}`);
    if (engines.translate) labels.push(`${L2.secTranslateEngine}: ${effectiveEngineDisplayLabel(true)}`);
    btn.title = labels.join("\n");
  }

  function shortGroupName(rawName) {
    const s = String(rawName || "").trim();
    if (/gemini/i.test(s)) return "Gemini";
    if (/claude/i.test(s) && /gpt/i.test(s)) return "Claude / GPT";
    if (/claude/i.test(s)) return "Claude";
    if (/gpt/i.test(s)) return "GPT";
    return s.replace(/模型群$/, "").trim() || s;
  }

  function formatShortCountdown(resetTimeIso) {
    if (!resetTimeIso) return "";
    const ts = Date.parse(resetTimeIso);
    if (!Number.isFinite(ts)) return "";
    const nowMs = window.__mgyServerNow ? window.__mgyServerNow() : Date.now();
    const diffSec = Math.max(0, Math.floor((ts - nowMs) / 1000));
    if (diffSec < 60) return "";
    const days = Math.floor(diffSec / 86400);
    const hours = Math.floor((diffSec % 86400) / 3600);
    const mins = Math.floor((diffSec % 3600) / 60);
    const uDay = (IS_EN || IS_PT_BR || IS_ES || IS_PL) ? "d" : (IS_AR ? "ي" : (IS_HE ? "י׳" : (IS_FR ? "j" : ((IS_ID || IS_MS) ? "hr" : (IS_TH ? "วัน" : ((IS_RU || IS_UK) ? "д" : (IS_DE ? "T" : ((IS_TR || IS_IT) ? "g" : (IS_VI ? "ng" : (IS_KO ? "일" : (IS_JA ? "日" : "天")))))))))));
    const uHour = (IS_EN || IS_PT_BR || IS_ES || IS_DE || IS_FR || IS_IT) ? "h" : (IS_AR ? "س" : (IS_HE ? "ש׳" : ((IS_ID || IS_MS) ? "j" : (IS_TH ? "ชม." : (IS_RU ? "ч" : (IS_UK ? "год" : (IS_TR ? "sa" : ((IS_VI || IS_PL) ? "g" : (IS_KO ? "시간" : (IS_JA ? "時間" : (IS_ZH_HANT ? "時" : "时")))))))))));
    const uMin = (IS_EN || IS_DE || IS_PL) ? "m" : (IS_AR ? "د" : (IS_HE ? "ד׳" : ((IS_PT_BR || IS_ES || IS_FR || IS_IT || IS_MS) ? "min" : (IS_ID ? "mnt" : (IS_TH ? "น." : (IS_RU ? "м" : (IS_UK ? "хв" : (IS_TR ? "dk" : (IS_VI ? "p" : (IS_KO ? "분" : "分"))))))))));
    if (days > 0) return days + uDay + (hours > 0 ? (hours + uHour) : "");
    if (hours > 0) return hours + uHour + (mins > 0 ? (mins + uMin) : "");
    return mins + uMin;
  }

  function quotaBarColor(pct) {
    if (pct <= 15) return "var(--mgy-dock-red, #dc2626)";
    if (pct < 40) return "var(--mgy-dock-orange, #b45309)";
    return "var(--mgy-dock-green, #15803d)";
  }

  function ensureDockStyles() {
    if (document.getElementById("mgy-desktop-dock-css")) return;
    const st = document.createElement("style");
    st.id = "mgy-desktop-dock-css";
    st.textContent = `
      @keyframes mgyQuotaSpin {
        from { transform: rotate(0deg); }
        to { transform: rotate(360deg); }
      }
      #mgy-desktop-sidebar-extras {
        --mgy-dock-ink: #18181b;
        --mgy-dock-ink-2: #3f3f46;
        --mgy-dock-ink-3: #52525b;
        --mgy-dock-line: rgba(24, 24, 27, 0.10);
        --mgy-dock-hover-bg: rgba(24, 24, 27, 0.06);
        --mgy-dock-hover-ink: #09090b;
        --mgy-dock-track: rgba(24, 24, 27, 0.11);
        --mgy-dock-red: #dc2626;
        --mgy-dock-orange: #b45309;
        --mgy-dock-green: #15803d;
        display: flex;
        flex-direction: column;
        gap: 2px;
        width: 100%;
        padding-top: 8px;
        margin-top: 4px;
        margin-bottom: 2px;
        border-top: 1px solid var(--mgy-dock-line);
        user-select: none;
      }
      body.dark #mgy-desktop-sidebar-extras,
      body.dark-theme #mgy-desktop-sidebar-extras,
      body.theme-dark #mgy-desktop-sidebar-extras,
      html.dark #mgy-desktop-sidebar-extras,
      html.dark-theme #mgy-desktop-sidebar-extras,
      html.theme-dark #mgy-desktop-sidebar-extras,
      html[style*="color-scheme: dark"] #mgy-desktop-sidebar-extras,
      html[style*="color-scheme:dark"] #mgy-desktop-sidebar-extras,
      [data-theme="dark"] #mgy-desktop-sidebar-extras {
        --mgy-dock-ink: #f4f4f5;
        --mgy-dock-ink-2: #d4d4d8;
        --mgy-dock-ink-3: #a1a1aa;
        --mgy-dock-line: rgba(255, 255, 255, 0.09);
        --mgy-dock-hover-bg: rgba(255, 255, 255, 0.08);
        --mgy-dock-hover-ink: #ffffff;
        --mgy-dock-track: rgba(255, 255, 255, 0.12);
        --mgy-dock-red: #fb7185;
        --mgy-dock-orange: #fbbf24;
        --mgy-dock-green: #4ade80;
      }
      #mgy-desktop-quota-card {
        display: flex;
        flex-direction: column;
        border-radius: 9px;
        padding: 5px 8px 6px;
        background: transparent;
        transition: background-color 180ms cubic-bezier(0.22, 1, 0.36, 1);
      }
      #mgy-desktop-quota-card:hover {
        background: var(--mgy-dock-hover-bg);
      }
      .mgy-dock-qhdr {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 4px;
        min-height: 22px;
        flex-wrap: nowrap;
      }
      .mgy-dock-qtitle-btn {
        display: flex;
        align-items: center;
        gap: 5px;
        min-width: 0;
        flex: 1 1 auto;
        background: transparent;
        border: none;
        padding: 0;
        color: var(--mgy-dock-ink);
        cursor: pointer;
        text-align: start;
        font-size: 11.5px;
        font-weight: 560;
        letter-spacing: -0.01em;
        white-space: nowrap;
        overflow: hidden;
        transition: color 160ms cubic-bezier(0.22, 1, 0.36, 1);
      }
      .mgy-dock-qtitle-btn:hover {
        color: var(--mgy-dock-hover-ink);
      }
      #mgy-desktop-quota-chevron {
        flex: 0 0 auto;
        opacity: 0.78;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        transition: transform 280ms cubic-bezier(0.34, 1.32, 0.64, 1), opacity 160ms ease;
      }
      #mgy-desktop-quota-card.is-collapsed #mgy-desktop-quota-chevron {
        transform: rotate(-90deg);
      }
      [dir="rtl"] #mgy-desktop-quota-card.is-collapsed #mgy-desktop-quota-chevron {
        transform: rotate(90deg);
      }
      #mgy-desktop-quota-title {
        flex: 0 0 auto;
        white-space: nowrap;
      }
      #mgy-desktop-quota-summary {
        display: inline-flex;
        align-items: center;
        margin-inline-start: auto;
        min-width: 0;
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
        font-size: 10.5px;
        font-weight: 500;
        font-variant-numeric: tabular-nums;
        color: var(--mgy-dock-ink-3);
        opacity: 0;
        transform: translateX(4px);
        pointer-events: none;
        transition: opacity 200ms cubic-bezier(0.22, 1, 0.36, 1), transform 240ms cubic-bezier(0.22, 1, 0.36, 1);
      }
      [dir="rtl"] #mgy-desktop-quota-summary {
        transform: translateX(-4px);
      }
      #mgy-desktop-quota-card.is-collapsed #mgy-desktop-quota-summary.has-data,
      [dir="rtl"] #mgy-desktop-quota-card.is-collapsed #mgy-desktop-quota-summary.has-data {
        opacity: 1;
        transform: translateX(0);
      }
      #mgy-desktop-quota-refresh {
        flex: 0 0 auto;
        width: 22px;
        height: 22px;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        background: transparent;
        border: none;
        color: var(--mgy-dock-ink-3);
        cursor: pointer;
        padding: 0;
        border-radius: 6px;
        line-height: 1;
        transition: background-color 160ms cubic-bezier(0.22, 1, 0.36, 1), color 160ms cubic-bezier(0.22, 1, 0.36, 1), transform 200ms cubic-bezier(0.34, 1.32, 0.64, 1);
      }
      #mgy-desktop-quota-refresh:hover {
        color: var(--mgy-dock-hover-ink);
        background: var(--mgy-dock-hover-bg);
      }
      #mgy-desktop-quota-refresh:active {
        transform: scale(0.92);
      }
      #mgy-desktop-quota-refresh.is-spinning svg {
        animation: mgyQuotaSpin 760ms linear infinite;
      }
      /* Zero-cut Grid Accordion Collapse (Lucian #023/#044) */
      #mgy-desktop-quota-collapse {
        display: grid;
        grid-template-rows: 1fr;
        transition: grid-template-rows 280ms cubic-bezier(0.22, 1, 0.36, 1);
      }
      #mgy-desktop-quota-card.is-collapsed #mgy-desktop-quota-collapse {
        grid-template-rows: 0fr;
      }
      #mgy-desktop-quota-collapse > div {
        overflow: hidden;
        min-height: 0;
      }
      #mgy-desktop-quota-body {
        display: flex;
        flex-direction: column;
        gap: 8px;
        padding-top: 7px;
        padding-bottom: 2px;
        opacity: 1;
        transform: translateY(0);
        transition: opacity 220ms cubic-bezier(0.22, 1, 0.36, 1) 40ms, transform 260ms cubic-bezier(0.22, 1, 0.36, 1) 40ms;
      }
      #mgy-desktop-quota-card.is-collapsed #mgy-desktop-quota-body {
        opacity: 0;
        transform: translateY(-4px);
        transition: opacity 120ms ease, transform 160ms ease;
      }
      .mgy-dock-qgroup {
        display: flex;
        flex-direction: column;
        gap: 4px;
      }
      .mgy-dock-qgroup-name {
        font-size: 10.5px;
        font-weight: 560;
        letter-spacing: 0.01em;
        color: var(--mgy-dock-ink-2);
        display: flex;
        align-items: center;
        justify-content: space-between;
      }
      .mgy-dock-qrow {
        display: flex;
        align-items: center;
        gap: 7px;
        font-size: 11px;
        line-height: 1.2;
      }
      .mgy-dock-qwin {
        flex: 0 0 32px;
        color: var(--mgy-dock-ink-3);
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .mgy-dock-qtrack {
        flex: 1 1 auto;
        height: 3px;
        border-radius: 999px;
        background: var(--mgy-dock-track);
        overflow: hidden;
      }
      .mgy-dock-qfill {
        height: 100%;
        border-radius: 999px;
        transition: width 420ms cubic-bezier(0.22, 1, 0.36, 1), background-color 240ms ease;
      }
      .mgy-dock-qval {
        flex: 0 0 auto;
        min-width: 28px;
        text-align: end;
        font-variant-numeric: tabular-nums;
        font-size: 10.5px;
        font-weight: 580;
        color: var(--mgy-dock-ink-2);
      }
      .mgy-dock-qval.is-low {
        color: var(--mgy-dock-red);
      }
      .mgy-dock-qcd {
        flex: 0 0 auto;
        font-size: 10px;
        color: var(--mgy-dock-ink-3);
        font-variant-numeric: tabular-nums;
      }
      /* Native-weight Settings Center Row — matches Antigravity footer buttons seamlessly */
      #mgy-desktop-ai-btn {
        width: 100%;
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        background: transparent;
        color: var(--mgy-dock-ink);
        border: none;
        border-radius: 8px;
        padding: 6px 8px;
        font-size: 12.5px;
        font-weight: 500;
        line-height: 1.25;
        cursor: pointer;
        text-align: start;
        transition: background-color 160ms cubic-bezier(0.22, 1, 0.36, 1), color 160ms cubic-bezier(0.22, 1, 0.36, 1), transform 200ms cubic-bezier(0.34, 1.32, 0.64, 1);
      }
      #mgy-desktop-ai-btn:hover {
        background: var(--mgy-dock-hover-bg);
        color: var(--mgy-dock-hover-ink);
      }
      #mgy-desktop-ai-btn:active {
        transform: scale(0.985);
      }
      #mgy-desktop-ai-status {
        display: inline-flex;
        align-items: center;
        gap: 5px;
        flex: 0 0 auto;
        font-size: 10.5px;
        color: var(--mgy-dock-ink-3);
      }
      #mgy-desktop-ai-dot {
        width: 5px;
        height: 5px;
        border-radius: 999px;
        background: var(--mgy-dock-ink-3);
        display: inline-block;
        transition: background-color 200ms ease;
      }
      @media (prefers-reduced-motion: reduce) {
        #mgy-desktop-quota-collapse, #mgy-desktop-quota-body, #mgy-desktop-quota-chevron,
        #mgy-desktop-quota-summary, #mgy-desktop-quota-refresh svg, .mgy-dock-qfill {
          animation: none !important;
          transition: none !important;
        }
      }
    `;
    document.head.appendChild(st);
  }

  function renderQuotaCard() {
    const card = document.getElementById("mgy-desktop-quota-card");
    const body = document.getElementById("mgy-desktop-quota-body");
    const summary = document.getElementById("mgy-desktop-quota-summary");
    const titleEl = document.getElementById("mgy-desktop-quota-title");
    const refreshBtn = document.getElementById("mgy-desktop-quota-refresh");
    if (!body) return;

    if (card) {
      card.classList.toggle("is-collapsed", !!quotaState.collapsed);
    }

    if (titleEl) {
      titleEl.textContent = quotaState.collapsed ? QL.titleShort : QL.title;
      titleEl.title = QL.title;
    }

    if (refreshBtn) {
      refreshBtn.classList.toggle("is-spinning", !!quotaState.loading);
      refreshBtn.disabled = !!quotaState.loading;
    }

    const groups = Array.isArray(quotaState.groups) ? quotaState.groups : [];

    // Compact single-line summary in header (crossfades smoothly when collapsed)
    if (summary) {
      summary.textContent = "";
      const items = [];
      groups.forEach((g) => {
        const buckets = Array.isArray(g.buckets) ? g.buckets : [];
        const weekly = buckets.find((b) => String(b.window || b.bucketId || "").toLowerCase().includes("week"));
        const fiveH = buckets.find((b) => String(b.window || b.bucketId || "").toLowerCase().includes("5h"));
        const pick = weekly || fiveH || buckets[0];
        if (pick && typeof pick.remainingFraction === "number") {
          const pct = Math.max(0, Math.min(100, Math.round(pick.remainingFraction * 100)));
          const baseName = shortGroupName(g.displayName).split(" ")[0];
          const compactLabel = groups.length >= 2
            ? (baseName.toLowerCase().startsWith("gem") ? "Gem" : (baseName.toLowerCase().startsWith("cla") ? "Cld" : baseName.slice(0, 4)))
            : baseName;
          items.push({ label: compactLabel, full: baseName, pct: pct });
        }
      });
      items.forEach((it, idx) => {
        if (idx > 0) {
          const sep = document.createElement("span");
          sep.style.cssText = "opacity:0.4;margin:0 3px;";
          sep.textContent = "·";
          summary.appendChild(sep);
        }
        const grpSpan = document.createElement("span");
        grpSpan.style.cssText = "display:inline-flex;align-items:center;gap:2.5px;white-space:nowrap;";
        const nameEl = document.createElement("span");
        nameEl.style.cssText = "color:var(--mgy-dock-ink-3);";
        nameEl.textContent = it.label;
        const pctEl = document.createElement("span");
        pctEl.style.cssText = `font-weight:580;color:${it.pct <= 15 ? "var(--mgy-dock-red)" : (it.pct < 40 ? "var(--mgy-dock-orange)" : "var(--mgy-dock-ink-2)")};`;
        pctEl.textContent = it.pct + "%";
        grpSpan.appendChild(nameEl);
        grpSpan.appendChild(pctEl);
        summary.appendChild(grpSpan);
      });
      summary.classList.toggle("has-data", items.length > 0);
    }

    body.textContent = "";

    if (!groups.length) {
      const empty = document.createElement("div");
      empty.style.cssText = "font-size:11px;color:var(--mgy-dock-ink-3);padding:2px 0;";
      empty.textContent = quotaState.loading ? QL.loading : (quotaState.error || QL.unavailable);
      body.appendChild(empty);
      return;
    }

    groups.forEach((g) => {
      const buckets = Array.isArray(g.buckets) ? g.buckets : [];
      if (!buckets.length) return;

      const grpWrap = document.createElement("div");
      grpWrap.className = "mgy-dock-qgroup";
      if (g.description) grpWrap.title = g.description;

      const gTitle = document.createElement("div");
      gTitle.className = "mgy-dock-qgroup-name";
      gTitle.textContent = shortGroupName(g.displayName);
      grpWrap.appendChild(gTitle);

      // Show 5h first then weekly (or preserve order if custom)
      const ordered = buckets.slice().sort((a, b) => {
        const aw = String(a.window || a.bucketId || "").toLowerCase();
        const bw = String(b.window || b.bucketId || "").toLowerCase();
        const ar = aw.includes("5h") ? 0 : (aw.includes("week") ? 1 : 2);
        const br = bw.includes("5h") ? 0 : (bw.includes("week") ? 1 : 2);
        return ar - br;
      });

      ordered.forEach((bk) => {
        const frac = typeof bk.remainingFraction === "number" ? bk.remainingFraction : 0;
        const pct = Math.max(0, Math.min(100, Math.round(frac * 100)));
        const win = String(bk.window || bk.bucketId || "").toLowerCase();
        const winLabel = win.includes("5h") ? QL.w5h : (win.includes("week") ? QL.wWeek : (bk.displayName || win));
        const cd = pct < 100 ? formatShortCountdown(bk.resetTime) : "";
        const color = quotaBarColor(pct);

        const row = document.createElement("div");
        row.className = "mgy-dock-qrow";
        if (bk.description) row.title = (g.description ? g.description + "\n" : "") + bk.description;

        const lbl = document.createElement("span");
        lbl.className = "mgy-dock-qwin";
        lbl.textContent = winLabel;

        const track = document.createElement("div");
        track.className = "mgy-dock-qtrack";
        const fill = document.createElement("div");
        fill.className = "mgy-dock-qfill";
        fill.style.width = `${pct}%`;
        fill.style.background = color;
        track.appendChild(fill);

        const val = document.createElement("span");
        val.className = "mgy-dock-qval" + (pct <= 15 ? " is-low" : "");
        val.textContent = pct + "%";

        row.appendChild(lbl);
        row.appendChild(track);
        row.appendChild(val);

        if (cd) {
          const cdEl = document.createElement("span");
          cdEl.className = "mgy-dock-qcd";
          cdEl.textContent = cd;
          row.appendChild(cdEl);
        }

        grpWrap.appendChild(row);
      });

      body.appendChild(grpWrap);
    });
  }

  async function fetchQuotaSummary(forceRefresh) {
    if (quotaState.loading) return;
    quotaState.loading = true;
    quotaState.error = "";
    renderQuotaCard();
    try {
      const res = await fetch("/exa.language_server_pb.LanguageServerService/RetrieveUserQuotaSummary", {
        method: "POST",
        credentials: "same-origin",
        headers: {
          "Content-Type": "application/json",
          "Connect-Protocol-Version": "1"
        },
        body: JSON.stringify({ forceRefresh: !!forceRefresh })
      });
      if (!res.ok) throw new Error("HTTP " + res.status);
      const data = await res.json();
      const groups = data && data.response && Array.isArray(data.response.groups) ? data.response.groups : [];
      quotaState.groups = groups;
      quotaState.lastFetchedAt = Date.now();
    } catch (_) {
      if (!quotaState.groups.length) quotaState.error = QL.unavailable;
    } finally {
      quotaState.loading = false;
      renderQuotaCard();
    }
  }
  window.__mgyRefreshSidebarQuota = () => fetchQuotaSummary(true);

  function mountFooterButton() {
    if (document.getElementById("mgy-desktop-sidebar-extras")) return true;
    let row = document.getElementById("mgy-desktop-footer-row");
    if (!row && typeof window.__mgyMountLangControl === "function") {
      try { window.__mgyMountLangControl(); } catch (_) {}
      row = document.getElementById("mgy-desktop-footer-row");
    }
    if (!row || !row.parentElement) return false;
    ensureDockStyles();

    const extras = document.createElement("div");
    extras.id = "mgy-desktop-sidebar-extras";
    extras.setAttribute("data-mgy-ai-ui", "1");
    if (IS_RTL) extras.setAttribute("dir", "rtl");

    // 1. Minimalist Architectural Quota Dock (smooth grid-template-rows collapse, zero boxy border)
    const quotaCard = document.createElement("div");
    quotaCard.id = "mgy-desktop-quota-card";
    if (quotaState.collapsed) quotaCard.classList.add("is-collapsed");

    const qHdr = document.createElement("div");
    qHdr.className = "mgy-dock-qhdr";

    const qTitleBtn = document.createElement("button");
    qTitleBtn.type = "button";
    qTitleBtn.className = "mgy-dock-qtitle-btn";
    const qChevron = document.createElement("span");
    qChevron.id = "mgy-desktop-quota-chevron";
    qChevron.innerHTML = `<svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`;
    const qTitleTxt = document.createElement("span");
    qTitleTxt.id = "mgy-desktop-quota-title";
    qTitleTxt.textContent = quotaState.collapsed ? QL.titleShort : QL.title;
    const qSummary = document.createElement("span");
    qSummary.id = "mgy-desktop-quota-summary";
    qTitleBtn.appendChild(qChevron);
    qTitleBtn.appendChild(qTitleTxt);
    qTitleBtn.appendChild(qSummary);
    qTitleBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      quotaState.collapsed = !quotaState.collapsed;
      try { localStorage.setItem(QUOTA_COLLAPSE_KEY, quotaState.collapsed ? "1" : "0"); } catch (_) {}
      renderQuotaCard();
    });

    const qRefresh = document.createElement("button");
    qRefresh.id = "mgy-desktop-quota-refresh";
    qRefresh.type = "button";
    qRefresh.title = QL.refresh;
    qRefresh.innerHTML = `<svg width="12.5" height="12.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/></svg>`;
    qRefresh.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      fetchQuotaSummary(true);
    });

    qHdr.appendChild(qTitleBtn);
    qHdr.appendChild(qRefresh);

    const qCollapse = document.createElement("div");
    qCollapse.id = "mgy-desktop-quota-collapse";
    const qCollapseInner = document.createElement("div");
    const qBody = document.createElement("div");
    qBody.id = "mgy-desktop-quota-body";
    qCollapseInner.appendChild(qBody);
    qCollapse.appendChild(qCollapseInner);

    quotaCard.appendChild(qHdr);
    quotaCard.appendChild(qCollapse);

    // 2. Native-Weight Settings Center Entry Row (clean hover row matching sidebar footer)
    const btn = document.createElement("button");
    btn.id = "mgy-desktop-ai-btn";
    btn.type = "button";

    const settingsCenterLabel = IS_EN ? "Multigravity Center" : (IS_TR ? "Multigravity Merkezi" : (IS_VI ? "Trung tâm Multigravity" : (IS_KO ? "Multigravity 센터" : (IS_PT_BR ? "Central Multigravity" : (IS_RU ? "Центр Multigravity" : (IS_ES ? "Centro Multigravity" : (IS_DE ? "Multigravity-Zentrale" : (IS_FR ? "Centre Multigravity" : (IS_ID ? "Pusat Multigravity" : (IS_TH ? "ศูนย์ควบคุม Multigravity" : (IS_IT ? "Centro Multigravity" : (IS_PL ? "Centrum Multigravity" : (IS_AR ? "مركز Multigravity" : (IS_UK ? "Центр Multigravity" : (IS_HE ? "מרכז Multigravity" : (IS_MS ? "Pusat Multigravity" : (IS_JA ? "Multigravity 設定" : (IS_ZH_HANT ? "Multigravity 設定中心" : "Multigravity 设置中心"))))))))))))))))));
    const leftWrap = document.createElement("span");
    leftWrap.style.cssText = "display:inline-flex;align-items:center;gap:8px;min-width:0;";
    leftWrap.innerHTML = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" style="flex:0 0 auto;opacity:0.78;"><line x1="4" y1="21" x2="4" y2="14"></line><line x1="4" y1="10" x2="4" y2="3"></line><line x1="12" y1="21" x2="12" y2="12"></line><line x1="12" y1="8" x2="12" y2="3"></line><line x1="20" y1="21" x2="20" y2="16"></line><line x1="20" y1="12" x2="20" y2="3"></line><line x1="1" y1="14" x2="7" y2="14"></line><line x1="9" y1="8" x2="15" y2="8"></line><line x1="17" y1="16" x2="23" y2="16"></line></svg>`;
    const txt = document.createElement("span");
    txt.style.cssText = "white-space:nowrap;overflow:hidden;text-overflow:ellipsis;";
    txt.textContent = settingsCenterLabel;
    leftWrap.appendChild(txt);

    const rightWrap = document.createElement("span");
    rightWrap.id = "mgy-desktop-ai-status";
    rightWrap.style.display = "none";
    const dot = document.createElement("span");
    dot.id = "mgy-desktop-ai-dot";
    const tag = document.createElement("span");
    tag.id = "mgy-desktop-ai-tag";
    tag.textContent = "";
    rightWrap.appendChild(dot);
    rightWrap.appendChild(tag);

    btn.appendChild(leftWrap);
    btn.appendChild(rightWrap);
    btn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      if (typeof window.__mgyOpenSettingsCenter === "function") {
        window.__mgyOpenSettingsCenter("ai");
      } else {
        openModal();
      }
    });

    extras.appendChild(quotaCard);
    extras.appendChild(btn);
    row.parentElement.insertBefore(extras, row);

    updateFooterButtonDot();
    renderQuotaCard();
    if (!quotaState.lastFetchedAt || Date.now() - quotaState.lastFetchedAt > 180000) {
      fetchQuotaSummary(false);
    }
    return true;
  }

