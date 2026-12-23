// Antigravity Mobile PWA - Native Internationalization (i18n) Engine
// Follows Browser Language automatically: zh-Hant/TW/HK/MO -> zh-Hant, other zh* -> zh-CN, ja* -> ja, tr* -> tr, vi* -> vi, ko* -> ko, pt* -> pt-BR, ru* -> ru, es* -> es, de* -> de, fr* -> fr, id*/in* -> id, th* -> th, it* -> it, pl* -> pl, ar* -> ar, uk* -> uk, he*/iw* -> he, ms* -> ms, all others -> en.
// Locale dictionaries & dynamic regex rules are split into lazy-loaded JSON packs under /mgy-i18n/<lang>.json
// (embedded pre-compressed as .json.gz in Go) so browsers only download the active language pack.
(function (root, factory) {
  if (typeof module === "object" && module.exports) {
    module.exports = factory();
  } else {
    root.I18n = factory();
    root.t = root.I18n.t;
    root.isEn = root.I18n.isEn;
    root.isZh = root.I18n.isZh;
    root.isZhHans = root.I18n.isZhHans;
    root.isZhHant = root.I18n.isZhHant;
    root.isJa = root.I18n.isJa;
    root.isTr = root.I18n.isTr;
    root.isVi = root.I18n.isVi;
    root.isKo = root.I18n.isKo;
    root.isPtBR = root.I18n.isPtBR;
    root.isRu = root.I18n.isRu;
    root.isEs = root.I18n.isEs;
    root.isDe = root.I18n.isDe;
    root.isFr = root.I18n.isFr;
    root.isId = root.I18n.isId;
    root.isTh = root.I18n.isTh;
    root.isIt = root.I18n.isIt;
    root.isPl = root.I18n.isPl;
    root.isAr = root.I18n.isAr;
    root.isUk = root.I18n.isUk;
    root.isHe = root.I18n.isHe;
    root.isMs = root.I18n.isMs;
    root.isChinese = root.I18n.isZh;
  }
})(typeof window !== "undefined" ? window : this, function () {
  const STORAGE_KEY = "antigravity_language";
  const PACK_VERSION = "35";

  const LOCALE_CONFIG = {
    "zh-CN": { manifest: "/manifest.json", cookie: "zh", hasPack: false },
    "zh-Hant": { manifest: "/manifest-zh-hant.json", cookie: "zh-Hant", hasPack: true },
    en: { manifest: "/manifest-en.json", cookie: "en", hasPack: true },
    ja: { manifest: "/manifest-ja.json", cookie: "ja", hasPack: true },
    tr: { manifest: "/manifest-tr.json", cookie: "tr", hasPack: true },
    vi: { manifest: "/manifest-vi.json", cookie: "vi", hasPack: true },
    ko: { manifest: "/manifest-ko.json", cookie: "ko", hasPack: true },
    "pt-BR": { manifest: "/manifest-pt-br.json", cookie: "pt-BR", hasPack: true },
    ru: { manifest: "/manifest-ru.json", cookie: "ru", hasPack: true },
    es: { manifest: "/manifest-es.json", cookie: "es", hasPack: true },
    de: { manifest: "/manifest-de.json", cookie: "de", hasPack: true },
    fr: { manifest: "/manifest-fr.json", cookie: "fr", hasPack: true },
    id: { manifest: "/manifest-id.json", cookie: "id", hasPack: true },
    th: { manifest: "/manifest-th.json", cookie: "th", hasPack: true },
    it: { manifest: "/manifest-it.json", cookie: "it", hasPack: true },
    pl: { manifest: "/manifest-pl.json", cookie: "pl", hasPack: true },
    ar: { manifest: "/manifest-ar.json", cookie: "ar", hasPack: true },
    uk: { manifest: "/manifest-uk.json", cookie: "uk", hasPack: true },
    he: { manifest: "/manifest-he.json", cookie: "he", hasPack: true },
    ms: { manifest: "/manifest-ms.json", cookie: "ms", hasPack: true }
  };

  const DICTS = {
    en: Object.create(null),
    ja: Object.create(null),
    "zh-Hant": Object.create(null),
    tr: Object.create(null),
    vi: Object.create(null),
    ko: Object.create(null),
    "pt-BR": Object.create(null),
    ru: Object.create(null),
    es: Object.create(null),
    de: Object.create(null),
    fr: Object.create(null),
    id: Object.create(null),
    th: Object.create(null),
    it: Object.create(null),
    pl: Object.create(null),
    ar: Object.create(null),
    uk: Object.create(null),
    he: Object.create(null),
    ms: Object.create(null)
  };

  const DYNAMIC_RULES_BY_LANG = {
    en: [],
    ja: [],
    "zh-Hant": [],
    tr: [],
    vi: [],
    ko: [],
    "pt-BR": [],
    ru: [],
    es: [],
    de: [],
    fr: [],
    id: [],
    th: [],
    it: [],
    pl: [],
    ar: [],
    uk: [],
    he: [],
    ms: []
  };

  // Partitioned rule subset that can match strings without CJK characters (e.g. MB/GB or alternations).
  // Non-CJK strings test only this tiny list instead of scanning all 211+ CJK-anchored regex rules.
  const DYNAMIC_NON_CJK_RULES_BY_LANG = {
    en: [],
    ja: [],
    "zh-Hant": [],
    tr: [],
    vi: [],
    ko: [],
    "pt-BR": [],
    ru: [],
    es: [],
    de: [],
    fr: [],
    id: [],
    th: [],
    it: [],
    pl: [],
    ar: [],
    uk: [],
    he: [],
    ms: []
  };

  const DYNAMIC_CJK_RULES_BY_LANG = {
    en: [],
    ja: [],
    "zh-Hant": [],
    tr: [],
    vi: [],
    ko: [],
    "pt-BR": [],
    ru: [],
    es: [],
    de: [],
    fr: [],
    id: [],
    th: [],
    it: [],
    pl: [],
    ar: [],
    uk: [],
    he: [],
    ms: []
  };

  const TRANSLATE_CACHE_MAX = 2048;
  const TRANSLATE_CACHE_MAX_TEXT_LEN = 512;
  const translateCache = new Map();
  let translateCacheLang = "";

  const loadedPacks = new Set(["zh-CN"]);
  const pendingLoads = new Map();
  let enFallbackRequested = false;

  const CJK_CHAR_RE = /[\u3400-\u4dbf\u4e00-\u9fff\uf900-\ufaff]/;

  let currentPreference = "system";
  let activeLang = "en";
  let switchSeq = 0;

  function clearTranslateCache() {
    translateCache.clear();
    translateCacheLang = "";
  }

  function canRuleMatchWithoutCjk(re) {
    if (!re || typeof re.source !== "string") return true;
    const src = re.source;
    if (!CJK_CHAR_RE.test(src)) return true;
    // Defensive: rules with top-level alternations or Unicode escapes may match non-CJK input.
    if (src.includes("|") || /\\u[0-9a-f]{4}/i.test(src)) return true;
    return false;
  }

  function partitionCompiledRules(compiled) {
    const cjkRules = [];
    const nonCjkRules = [];
    for (let i = 0; i < compiled.length; i++) {
      const rule = compiled[i];
      const re = Array.isArray(rule) ? rule[0] : rule?.regex;
      if (canRuleMatchWithoutCjk(re)) {
        nonCjkRules.push(rule);
      } else {
        cjkRules.push(rule);
      }
    }
    return { cjkRules, nonCjkRules };
  }

  function packUrlForLang(lang) {
    return `/mgy-i18n/${encodeURIComponent(lang)}.json?v=${PACK_VERSION}`;
  }

  function compileRules(rawRules) {
    if (!Array.isArray(rawRules)) return [];
    const compiled = [];
    for (let i = 0; i < rawRules.length; i++) {
      const entry = rawRules[i];
      if (!Array.isArray(entry) || entry.length < 2) continue;
      const pattern = entry[0];
      const replacement = entry[1];
      if (pattern instanceof RegExp) {
        compiled.push([pattern, replacement]);
      } else if (typeof pattern === "string") {
        try {
          compiled.push([new RegExp(pattern), replacement]);
        } catch (_) {}
      }
    }
    return compiled;
  }

  function registerPack(lang, pack) {
    if (!lang || lang === "zh-CN" || !pack || typeof pack !== "object") return false;
    const dictObj = pack.dict && typeof pack.dict === "object" ? pack.dict : pack;
    const compiled = compileRules(pack.rules);
    const { cjkRules, nonCjkRules } = partitionCompiledRules(compiled);
    DICTS[lang] = dictObj;
    DYNAMIC_RULES_BY_LANG[lang] = compiled;
    DYNAMIC_CJK_RULES_BY_LANG[lang] = cjkRules;
    DYNAMIC_NON_CJK_RULES_BY_LANG[lang] = nonCjkRules;
    loadedPacks.add(lang);
    clearTranslateCache();
    return true;
  }

  function isPackLoaded(lang) {
    return !lang || lang === "zh-CN" || loadedPacks.has(lang);
  }

  function ensureLocaleLoaded(lang) {
    if (!lang || lang === "zh-CN" || loadedPacks.has(lang)) {
      return Promise.resolve(true);
    }
    if (!LOCALE_CONFIG[lang] || !LOCALE_CONFIG[lang].hasPack) {
      return Promise.resolve(false);
    }
    if (pendingLoads.has(lang)) {
      return pendingLoads.get(lang);
    }

    let fetchPromise = null;
    try {
      const preloads = typeof window !== "undefined" ? window.__mgyI18nPreload : null;
      if (preloads && preloads[lang]) {
        fetchPromise = Promise.resolve(preloads[lang]);
        delete preloads[lang];
      }
    } catch (_) {}

    if (!fetchPromise) {
      if (typeof fetch !== "function") {
        return Promise.resolve(false);
      }
      fetchPromise = fetch(packUrlForLang(lang), { credentials: "same-origin" })
        .then((res) => (res && res.ok ? res.json() : null))
        .catch(() => null);
    }

    const p = fetchPromise
      .then((data) => {
        if (data && registerPack(lang, data)) {
          return true;
        }
        return false;
      })
      .catch(() => false)
      .finally(() => {
        pendingLoads.delete(lang);
      });

    pendingLoads.set(lang, p);
    return p;
  }

  function triggerEnFallbackLoad() {
    if (enFallbackRequested || loadedPacks.has("en") || typeof fetch !== "function") return;
    enFallbackRequested = true;
    ensureLocaleLoaded("en").then((ok) => {
      if (ok && activeLang !== "zh-CN" && activeLang !== "zh-Hant" && typeof document !== "undefined") {
        translateDOM(document, true);
      }
    });
  }

  function classifyLocaleTag(tag) {
    const lower = String(tag || "").trim().replace(/_/g, "-").toLowerCase();
    if (!lower) return "";
    if (
      lower === "zh-hant" ||
      lower.startsWith("zh-hant-") ||
      lower === "zh-tw" ||
      lower.startsWith("zh-tw-") ||
      lower === "zh-hk" ||
      lower.startsWith("zh-hk-") ||
      lower === "zh-mo" ||
      lower.startsWith("zh-mo-") ||
      lower === "hant" ||
      lower === "traditional" ||
      lower === "tw" ||
      lower === "hk"
    ) {
      return "zh-Hant";
    }
    if (lower === "zh" || lower.startsWith("zh-") || lower === "cn" || lower === "hans" || lower === "simplified") {
      return "zh-CN";
    }
    if (lower === "ja" || lower.startsWith("ja-") || lower === "jp") {
      return "ja";
    }
    if (lower === "tr" || lower.startsWith("tr-")) {
      return "tr";
    }
    if (lower === "vi" || lower.startsWith("vi-") || lower === "vn") {
      return "vi";
    }
    if (lower === "ko" || lower.startsWith("ko-") || lower === "kr") {
      return "ko";
    }
    if (lower === "pt" || lower.startsWith("pt-")) {
      return "pt-BR";
    }
    if (lower === "ru" || lower.startsWith("ru-")) {
      return "ru";
    }
    if (lower === "es" || lower.startsWith("es-")) {
      return "es";
    }
    if (lower === "de" || lower.startsWith("de-")) {
      return "de";
    }
    if (lower === "fr" || lower.startsWith("fr-")) {
      return "fr";
    }
    if (lower === "id" || lower.startsWith("id-") || lower === "in" || lower.startsWith("in-")) {
      return "id";
    }
    if (lower === "th" || lower.startsWith("th-")) {
      return "th";
    }
    if (lower === "it" || lower.startsWith("it-")) {
      return "it";
    }
    if (lower === "pl" || lower.startsWith("pl-")) {
      return "pl";
    }
    if (lower === "ar" || lower.startsWith("ar-") || lower === "ara" || lower === "arabic") {
      return "ar";
    }
    if (lower === "uk" || lower.startsWith("uk-") || lower === "ukr" || lower === "ukrainian") {
      return "uk";
    }
    if (lower === "he" || lower.startsWith("he-") || lower === "iw" || lower.startsWith("iw-") || lower === "heb" || lower === "hebrew") {
      return "he";
    }
    if (lower === "ms" || lower.startsWith("ms-") || lower === "msa" || lower === "may" || lower === "malay" || lower === "zsm" || lower.startsWith("zsm-")) {
      return "ms";
    }
    if (lower === "en" || lower.startsWith("en-")) {
      return "en";
    }
    return "";
  }

  // Browser language detection:
  // zh-Hant/TW/HK/MO -> zh-Hant, other zh* -> zh-CN, ja* -> ja, tr* -> tr, vi* -> vi, ko* -> ko, pt* -> pt-BR, ru* -> ru, es* -> es, de* -> de, fr* -> fr, id*/in* -> id, th* -> th, it* -> it, pl* -> pl, ar* -> ar, uk* -> uk, he*/iw* -> he, ms* -> ms, en* or any other language -> en.
  function detectSystemLanguage() {
    try {
      const navLangs = (typeof navigator !== "undefined" && navigator.languages && navigator.languages.length)
        ? navigator.languages
        : [(typeof navigator !== "undefined" && (navigator.language || navigator.userLanguage)) || ""];
      for (let i = 0; i < navLangs.length; i++) {
        const hit = classifyLocaleTag(navLangs[i]);
        if (hit) return hit;
      }
      return "en";
    } catch (_) {
      return "en";
    }
  }

  function manifestHrefForLang(lang) {
    return (LOCALE_CONFIG[lang] && LOCALE_CONFIG[lang].manifest) || "/manifest-en.json";
  }

  function polishPlural(n, one, few, many) {
    const abs = Math.abs(Math.floor(Number(n) || 0));
    if (abs === 1) return one;
    const mod10 = abs % 10;
    const mod100 = abs % 100;
    if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return few;
    return many;
  }

  function arabicPlural(n, zero, one, two, few, many, other) {
    const abs = Math.abs(Math.floor(Number(n) || 0));
    if (abs === 0) return zero;
    if (abs === 1) return one;
    if (abs === 2) return two;
    const mod100 = abs % 100;
    if (mod100 >= 3 && mod100 <= 10) return few;
    if (mod100 >= 11 && mod100 <= 99) return many;
    return other;
  }

  function ukrainianPlural(n, one, few, many) {
    const abs = Math.abs(Math.floor(Number(n) || 0));
    const mod10 = abs % 10;
    const mod100 = abs % 100;
    if (mod10 === 1 && mod100 !== 11) return one;
    if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return few;
    return many;
  }

  function hebrewPlural(n, one, two, other) {
    const abs = Math.abs(Math.floor(Number(n) || 0));
    if (abs === 1) return one;
    if (abs === 2) return two;
    return other;
  }

  function formatRelativeTime(dateStr) {
    if (!dateStr) return "";
    const diff = (Date.now() - new Date(dateStr).getTime()) / 1000;
    if (diff < 60) {
      if (activeLang === "zh-CN") return "刚刚";
      if (activeLang === "zh-Hant") return "剛剛";
      if (activeLang === "ja") return "たった今";
      if (activeLang === "tr") return "Az önce";
      if (activeLang === "vi") return "Vừa xong";
      if (activeLang === "ko") return "방금";
      if (activeLang === "pt-BR") return "Agora";
      if (activeLang === "ru") return "Только что";
      if (activeLang === "es") return "Ahora mismo";
      if (activeLang === "de") return "Gerade eben";
      if (activeLang === "fr") return "À l'instant";
      if (activeLang === "id") return "Baru saja";
      if (activeLang === "th") return "เมื่อสักครู่";
      if (activeLang === "it") return "Poco fa";
      if (activeLang === "pl") return "Przed chwilą";
      if (activeLang === "ar") return "الآن";
      if (activeLang === "uk") return "Щойно";
      if (activeLang === "he") return "עכשיו";
      if (activeLang === "ms") return "Sebentar tadi";
      return "Just now";
    }
    if (diff < 3600) {
      const m = Math.floor(diff / 60);
      if (activeLang === "zh-CN") return `${m}分钟前`;
      if (activeLang === "zh-Hant") return `${m}分鐘前`;
      if (activeLang === "ja") return `${m}分前`;
      if (activeLang === "tr") return `${m} dk önce`;
      if (activeLang === "vi") return `${m} phút trước`;
      if (activeLang === "ko") return `${m}분 전`;
      if (activeLang === "pt-BR") return `há ${m} min`;
      if (activeLang === "ru") return `${m} мин назад`;
      if (activeLang === "es") return `hace ${m} min`;
      if (activeLang === "de") return `vor ${m} Min.`;
      if (activeLang === "fr") return `il y a ${m} min`;
      if (activeLang === "id") return `${m} mnt lalu`;
      if (activeLang === "th") return `${m} นาทีที่แล้ว`;
      if (activeLang === "it") return `${m} min fa`;
      if (activeLang === "pl") return `${m} ${polishPlural(m, "minutę", "minuty", "minut")} temu`;
      if (activeLang === "ar") {
        return arabicPlural(m, "الآن", "منذ دقيقة", "منذ دقيقتين", `منذ ${m} دقائق`, `منذ ${m} دقيقة`, `منذ ${m} دقيقة`);
      }
      if (activeLang === "uk") return `${m} ${ukrainianPlural(m, "хвилину", "хвилини", "хвилин")} тому`;
      if (activeLang === "he") return hebrewPlural(m, "לפני דקה", "לפני שתי דקות", `לפני ${m} דקות`);
      if (activeLang === "ms") return `${m} min lalu`;
      return `${m}m ago`;
    }
    if (diff < 86400) {
      const h = Math.floor(diff / 3600);
      if (activeLang === "zh-CN") return `${h}小时前`;
      if (activeLang === "zh-Hant") return `${h}小時前`;
      if (activeLang === "ja") return `${h}時間前`;
      if (activeLang === "tr") return `${h} sa önce`;
      if (activeLang === "vi") return `${h} giờ trước`;
      if (activeLang === "ko") return `${h}시간 전`;
      if (activeLang === "pt-BR") return `há ${h}h`;
      if (activeLang === "ru") return `${h} ч назад`;
      if (activeLang === "es") return `hace ${h} h`;
      if (activeLang === "de") return `vor ${h} Std.`;
      if (activeLang === "fr") return `il y a ${h} h`;
      if (activeLang === "id") return `${h} jam lalu`;
      if (activeLang === "th") return `${h} ชม.ที่แล้ว`;
      if (activeLang === "it") return h === 1 ? "1 ora fa" : `${h} ore fa`;
      if (activeLang === "pl") return `${h} ${polishPlural(h, "godzinę", "godziny", "godzin")} temu`;
      if (activeLang === "ar") {
        return arabicPlural(h, "منذ 0 ساعة", "منذ ساعة", "منذ ساعتين", `منذ ${h} ساعات`, `منذ ${h} ساعة`, `منذ ${h} ساعة`);
      }
      if (activeLang === "uk") return `${h} ${ukrainianPlural(h, "годину", "години", "годин")} тому`;
      if (activeLang === "he") return hebrewPlural(h, "לפני שעה", "לפני שעתיים", `לפני ${h} שעות`);
      if (activeLang === "ms") return `${h} jam lalu`;
      return `${h}h ago`;
    }
    if (diff < 604800) {
      const d = Math.floor(diff / 86400);
      if (activeLang === "zh-CN" || activeLang === "zh-Hant") return `${d}天前`;
      if (activeLang === "ja") return `${d}日前`;
      if (activeLang === "tr") return `${d} gün önce`;
      if (activeLang === "vi") return `${d} ngày trước`;
      if (activeLang === "ko") return `${d}일 전`;
      if (activeLang === "pt-BR") return `há ${d}d`;
      if (activeLang === "ru") return `${d} дн назад`;
      if (activeLang === "es") return `hace ${d} d`;
      if (activeLang === "de") return `vor ${d} T.`;
      if (activeLang === "fr") return `il y a ${d} j`;
      if (activeLang === "id") return `${d} hari lalu`;
      if (activeLang === "th") return `${d} วันที่แล้ว`;
      if (activeLang === "it") return d === 1 ? "1 giorno fa" : `${d} giorni fa`;
      if (activeLang === "pl") return `${d} ${polishPlural(d, "dzień", "dni", "dni")} temu`;
      if (activeLang === "ar") {
        return arabicPlural(d, "منذ 0 يوم", "منذ يوم", "منذ يومين", `منذ ${d} أيام`, `منذ ${d} يومًا`, `منذ ${d} يوم`);
      }
      if (activeLang === "uk") return `${d} ${ukrainianPlural(d, "день", "дні", "днів")} тому`;
      if (activeLang === "he") return hebrewPlural(d, "לפני יום", "לפני יומיים", `לפני ${d} ימים`);
      if (activeLang === "ms") return `${d} hari lalu`;
      return `${d}d ago`;
    }
    const dt = new Date(dateStr);
    if (activeLang === "zh-CN" || activeLang === "zh-Hant" || activeLang === "ja") {
      return `${dt.getMonth() + 1}月${dt.getDate()}日`;
    }
    if (activeLang === "ko") {
      return `${dt.getMonth() + 1}월 ${dt.getDate()}일`;
    }
    if (activeLang === "vi") {
      return `${dt.getDate()} thg ${dt.getMonth() + 1}`;
    }
    if (activeLang === "pt-BR") {
      const monthsPt = ["jan", "fev", "mar", "abr", "mai", "jun", "jul", "ago", "set", "out", "nov", "dez"];
      return `${dt.getDate()} de ${monthsPt[dt.getMonth()]}`;
    }
    if (activeLang === "ru") {
      const monthsRu = ["янв", "фев", "мар", "апр", "мая", "июн", "июл", "авг", "сен", "окт", "ноя", "дек"];
      return `${dt.getDate()} ${monthsRu[dt.getMonth()]}`;
    }
    if (activeLang === "es") {
      const monthsEs = ["ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sep", "oct", "nov", "dic"];
      return `${dt.getDate()} ${monthsEs[dt.getMonth()]}`;
    }
    if (activeLang === "de") {
      const monthsDe = ["Jan", "Feb", "Mär", "Apr", "Mai", "Jun", "Jul", "Aug", "Sep", "Okt", "Nov", "Dez"];
      return `${dt.getDate()}. ${monthsDe[dt.getMonth()]}`;
    }
    if (activeLang === "fr") {
      const monthsFr = ["janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."];
      return `${dt.getDate()} ${monthsFr[dt.getMonth()]}`;
    }
    if (activeLang === "id") {
      const monthsId = ["Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"];
      return `${dt.getDate()} ${monthsId[dt.getMonth()]}`;
    }
    if (activeLang === "th") {
      const monthsTh = ["ม.ค.", "ก.พ.", "มี.ค.", "เม.ย.", "พ.ค.", "มิ.ย.", "ก.ค.", "ส.ค.", "ก.ย.", "ต.ค.", "พ.ย.", "ธ.ค."];
      return `${dt.getDate()} ${monthsTh[dt.getMonth()]}`;
    }
    if (activeLang === "it") {
      const monthsIt = ["gen", "feb", "mar", "apr", "mag", "giu", "lug", "ago", "set", "ott", "nov", "dic"];
      return `${dt.getDate()} ${monthsIt[dt.getMonth()]}`;
    }
    if (activeLang === "pl") {
      const monthsPl = ["sty", "lut", "mar", "kwi", "maj", "cze", "lip", "sie", "wrz", "paź", "lis", "gru"];
      return `${dt.getDate()} ${monthsPl[dt.getMonth()]}`;
    }
    if (activeLang === "ar") {
      const monthsAr = ["يناير", "فبراير", "مارس", "أبريل", "مايو", "يونيو", "يوليو", "أغسطس", "سبتمبر", "أكتوبر", "نوفمبر", "ديسمبر"];
      return `${dt.getDate()} ${monthsAr[dt.getMonth()]}`;
    }
    if (activeLang === "uk") {
      const monthsUk = ["січ", "лют", "бер", "кві", "тра", "чер", "лип", "сер", "вер", "жов", "лис", "гру"];
      return `${dt.getDate()} ${monthsUk[dt.getMonth()]}`;
    }
    if (activeLang === "he") {
      const monthsHe = ["בינו׳", "בפבר׳", "במרץ", "באפר׳", "במאי", "ביוני", "ביולי", "באוג׳", "בספט׳", "באוק׳", "בנוב׳", "בדצמ׳"];
      return `${dt.getDate()} ${monthsHe[dt.getMonth()]}`;
    }
    if (activeLang === "ms") {
      const monthsMs = ["Jan", "Feb", "Mac", "Apr", "Mei", "Jun", "Jul", "Ogo", "Sep", "Okt", "Nov", "Dis"];
      return `${dt.getDate()} ${monthsMs[dt.getMonth()]}`;
    }
    if (activeLang === "tr") {
      const monthsTr = ["Oca", "Şub", "Mar", "Nis", "May", "Haz", "Tem", "Ağu", "Eyl", "Eki", "Kas", "Ara"];
      return `${dt.getDate()} ${monthsTr[dt.getMonth()]}`;
    }
    const months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
    return `${months[dt.getMonth()]} ${dt.getDate()}`;
  }

  function isEn() {
    return activeLang === "en";
  }

  function isZhHans() {
    return activeLang === "zh-CN";
  }

  function isZhHant() {
    return activeLang === "zh-Hant";
  }

  function isZh() {
    return activeLang === "zh-CN" || activeLang === "zh-Hant";
  }

  function isJa() {
    return activeLang === "ja";
  }

  function isTr() {
    return activeLang === "tr";
  }

  function isVi() {
    return activeLang === "vi";
  }

  function isKo() {
    return activeLang === "ko";
  }

  function isPtBR() {
    return activeLang === "pt-BR";
  }

  function isRu() {
    return activeLang === "ru";
  }

  function isEs() {
    return activeLang === "es";
  }

  function isDe() {
    return activeLang === "de";
  }

  function isFr() {
    return activeLang === "fr";
  }

  function isId() {
    return activeLang === "id";
  }

  function isTh() {
    return activeLang === "th";
  }

  function isIt() {
    return activeLang === "it";
  }

  function isPl() {
    return activeLang === "pl";
  }

  function isAr() {
    return activeLang === "ar";
  }

  function isUk() {
    return activeLang === "uk";
  }

  function isHe() {
    return activeLang === "he";
  }

  function isMs() {
    return activeLang === "ms";
  }

  function isRTL() {
    return activeLang === "ar" || activeLang === "he";
  }

  function pick(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms) {
    if (activeLang === "zh-Hant") return zhHant;
    if (activeLang === "zh-CN") return zhHans;
    if (activeLang === "ja") return ja;
    if (activeLang === "tr") return tr !== undefined ? tr : en;
    if (activeLang === "vi") return vi !== undefined ? vi : en;
    if (activeLang === "ko") return ko !== undefined ? ko : en;
    if (activeLang === "pt-BR") return ptBR !== undefined ? ptBR : en;
    if (activeLang === "ru") return ru !== undefined ? ru : en;
    if (activeLang === "es") return es !== undefined ? es : en;
    if (activeLang === "de") return de !== undefined ? de : en;
    if (activeLang === "fr") return fr !== undefined ? fr : en;
    if (activeLang === "id") return id !== undefined ? id : en;
    if (activeLang === "th") return th !== undefined ? th : en;
    if (activeLang === "it") return it !== undefined ? it : en;
    if (activeLang === "pl") return pl !== undefined ? pl : en;
    if (activeLang === "ar") return ar !== undefined ? ar : en;
    if (activeLang === "uk") return uk !== undefined ? uk : en;
    if (activeLang === "he") return he !== undefined ? he : en;
    if (activeLang === "ms") return ms !== undefined ? ms : en;
    return en;
  }

  function applyDictAndRules(text, trimmed, dict, rules, nonCjkRules, hasCjk) {
    if (dict && Object.prototype.hasOwnProperty.call(dict, text)) {
      return dict[text];
    }
    if (trimmed !== text && dict && Object.prototype.hasOwnProperty.call(dict, trimmed)) {
      const repl = dict[trimmed];
      return text.replace(trimmed, () => repl);
    }
    const candidateRules = hasCjk ? rules : nonCjkRules;
    if (candidateRules && candidateRules.length > 0) {
      for (let i = 0; i < candidateRules.length; i++) {
        const rule = candidateRules[i];
        const re = Array.isArray(rule) ? rule[0] : rule?.regex;
        const repl = Array.isArray(rule) ? rule[1] : rule?.replace;
        if (re && re.test(trimmed)) {
          const rendered = trimmed.replace(re, repl);
          return text.replace(trimmed, () => rendered);
        }
      }
    }
    return null;
  }

  function translateText(text) {
    if (typeof text !== "string" || activeLang === "zh-CN") return text;
    if (translateCacheLang !== activeLang) {
      translateCache.clear();
      translateCacheLang = activeLang;
    }
    const canCache = text.length <= TRANSLATE_CACHE_MAX_TEXT_LEN && loadedPacks.has(activeLang);
    if (canCache && translateCache.has(text)) {
      const cached = translateCache.get(text);
      translateCache.delete(text);
      translateCache.set(text, cached);
      return cached;
    }

    const trimmed = text.trim();
    const hasCjk = trimmed.length > 0 && CJK_CHAR_RE.test(trimmed);
    const dict = DICTS[activeLang] || DICTS.en;
    const rules = DYNAMIC_RULES_BY_LANG[activeLang] || DYNAMIC_RULES_BY_LANG.en;
    const nonCjkRules = DYNAMIC_NON_CJK_RULES_BY_LANG[activeLang] || DYNAMIC_NON_CJK_RULES_BY_LANG.en;
    let result = applyDictAndRules(text, trimmed, dict, rules, nonCjkRules, hasCjk);
    let skipCacheWrite = false;

    if (result === null) {
      // English-first fallback: if a non-Chinese language (e.g. Japanese/Turkish) misses a key/pattern,
      // fall back to English rather than leaking the Chinese source key.
      // Traditional Chinese stays Chinese rather than leaking English on unmatched runtime strings.
      if (activeLang !== "zh-Hant" && activeLang !== "en") {
        if (loadedPacks.has("en")) {
          const enFallback = applyDictAndRules(
            text,
            trimmed,
            DICTS.en,
            DYNAMIC_RULES_BY_LANG.en,
            DYNAMIC_NON_CJK_RULES_BY_LANG.en,
            hasCjk
          );
          if (enFallback !== null) {
            result = enFallback;
          }
        } else if (loadedPacks.has(activeLang) && hasCjk) {
          triggerEnFallbackLoad();
          skipCacheWrite = true;
        }
      }
      if (result === null) {
        result = text;
      }
    }

    if (canCache && !skipCacheWrite) {
      if (translateCache.size >= TRANSLATE_CACHE_MAX) {
        const oldestKey = translateCache.keys().next().value;
        translateCache.delete(oldestKey);
      }
      translateCache.set(text, result);
    }
    return result;
  }

  function t(text, params) {
    if (typeof text !== "string") return text;
    let res = translateText(text);
    if (params && typeof params === "object") {
      for (const k of Object.keys(params)) {
        const escapedKey = k.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
        const val = params[k] === undefined || params[k] === null ? "" : String(params[k]);
        res = res.replace(new RegExp(`\\{${escapedKey}\\}`, "g"), () => val);
      }
    }
    return res;
  }

  let hasTranslatedNonZhHans = false;
  let initialDomPassDone = false;
  let isMutatingDOM = false;
  let mutationObserver = null;
  let pendingMutationNodes = new Set();
  let mutationFlushScheduled = false;

  const SKIP_TAGS = new Set(["script", "style", "code", "pre", "svg", "noscript"]);
  const SKIP_TEXT_ONLY_TAGS = new Set(["textarea", "input"]);
  const SKIP_SELECTOR = [
    "[data-i18n-skip]",
    ".monospaced",
    ".agent-message-body",
    ".user-message-text",
    ".thought-content",
    ".p3-thinking-detail",
    ".artifact-card-title",
    ".artifact-card-summary",
    ".diff-view",
    ".v233-pr-body-pre",
    ".p3-term-log",
    ".wx-msg-text",
    ".wx-msg-sender",
    ".dir-item-name",
    ".dir-current-path",
    ".dir-preview-path",
    ".project-card-name",
    ".project-card-path",
    ".swarm-msg-text",
    ".swarm-member-name",
    ".swarm-member-activity",
    ".subagent-card-role",
    ".suggest-chip-main",
    ".p3-auto-prompt-md",
    ".p3-auto-preview",
    ".step-plan-title",
    ".content-hit-title",
    ".content-hit-snippet",
    ".btw-inline-card-title",
    ".btw-branch-list-item-title"
  ].join(", ");

  function isSkippedElement(el) {
    if (!el || el.nodeType !== Node.ELEMENT_NODE) return false;
    const tag = el.tagName ? el.tagName.toLowerCase() : "";
    if (SKIP_TAGS.has(tag)) return true;
    try {
      if (typeof el.matches === "function" && el.matches(SKIP_SELECTOR)) return true;
    } catch (_) {}
    return false;
  }

  function isInsideSkippedSubtree(node) {
    let cur = node && node.nodeType === Node.TEXT_NODE ? node.parentElement : node;
    while (cur && cur.nodeType === Node.ELEMENT_NODE) {
      if (isSkippedElement(cur)) return true;
      cur = cur.parentElement;
    }
    return false;
  }

  function isInsideExplicitSkip(node) {
    let cur = node && node.nodeType === Node.TEXT_NODE ? node.parentElement : node;
    while (cur && cur.nodeType === Node.ELEMENT_NODE) {
      const tag = cur.tagName ? cur.tagName.toLowerCase() : "";
      if (SKIP_TAGS.has(tag)) return true;
      if (typeof cur.hasAttribute === "function" && cur.hasAttribute("data-i18n-skip")) return true;
      cur = cur.parentElement;
    }
    return false;
  }

  function translateTextNode(node, isSourceLang, skipAncestorCheck = false) {
    if (!node || node.nodeType !== Node.TEXT_NODE) return;
    const val = node.nodeValue;
    if (!val || !val.trim()) return;
    const pTag = node.parentElement && node.parentElement.tagName ? node.parentElement.tagName.toLowerCase() : "";
    if (SKIP_TEXT_ONLY_TAGS.has(pTag)) return;
    if (!skipAncestorCheck && isInsideSkippedSubtree(node)) return;
    if (!node._i18nRawText || (node._i18nLastOut !== undefined && val !== node._i18nLastOut)) {
      node._i18nRawText = val;
    }
    const next = isSourceLang ? node._i18nRawText : translateText(node._i18nRawText);
    node._i18nLastOut = next;
    if (val !== next) {
      node.nodeValue = next;
    }
  }

  const TRANSLATABLE_ATTRS = ["placeholder", "title", "aria-label"];

  function translateElementAttrs(el, isSourceLang, skipAncestorCheck = false) {
    if (!el || el.nodeType !== Node.ELEMENT_NODE) return;
    if (!skipAncestorCheck && isInsideSkippedSubtree(el)) return;
    for (let i = 0; i < TRANSLATABLE_ATTRS.length; i++) {
      const attr = TRANSLATABLE_ATTRS[i];
      const currentVal = el.getAttribute(attr);
      if (currentVal) {
        const rawKey = "_i18nRaw_" + attr;
        const lastKey = "_i18nLast_" + attr;
        if (!el[rawKey] || (el[lastKey] !== undefined && currentVal !== el[lastKey])) {
          el[rawKey] = currentVal;
        }
        const next = isSourceLang ? el[rawKey] : translateText(el[rawKey]);
        el[lastKey] = next;
        if (currentVal !== next) {
          el.setAttribute(attr, next);
        }
      }
    }
  }

  function translateDOM(root, force = false) {
    if (!root || typeof document === "undefined") return;
    const isSourceLang = isZhHans();
    if (!isSourceLang && !loadedPacks.has(activeLang)) {
      return;
    }
    if (root === document) {
      // index.html is authored in zh-CN: skip full-document TreeWalker on initial zh-CN startup,
      // and avoid running duplicate startup passes across i18n.init() and initApp().
      if (isSourceLang && !hasTranslatedNonZhHans) {
        initialDomPassDone = true;
        return;
      }
      if (!force && initialDomPassDone) {
        return;
      }
      initialDomPassDone = true;
    }
    if (!isSourceLang) {
      hasTranslatedNonZhHans = true;
    }
    const dict = DICTS[activeLang] || DICTS.en;
    const enDict = DICTS.en;

    const prevMutating = isMutatingDOM;
    isMutatingDOM = true;
    try {
      if (root.nodeType === Node.TEXT_NODE) {
        translateTextNode(root, isSourceLang);
        return;
      }
      // 1. Explicit data-i18n attributes (honor explicit opt-in even on .monospaced inputs unless data-i18n-skip is set)
      const dictLookup = (d, k) => (d && Object.prototype.hasOwnProperty.call(d, k) ? d[k] : undefined);
      const applyExplicitAttrs = (el) => {
        if (!el || isInsideExplicitSkip(el)) return;
        const key = el.getAttribute("data-i18n");
        if (key) {
          if (!el._i18nRawText) el._i18nRawText = key;
          el.textContent = isSourceLang ? el._i18nRawText : (dictLookup(dict, key) || (activeLang === "zh-Hant" ? translateText(el._i18nRawText) : (dictLookup(enDict, key) || translateText(el._i18nRawText))));
        }
        const phKey = el.getAttribute("data-i18n-placeholder");
        if (phKey) {
          if (!el._i18nRawPh) el._i18nRawPh = el.placeholder || phKey;
          const nextPh = isSourceLang ? el._i18nRawPh : (dictLookup(dict, phKey) || (activeLang === "zh-Hant" ? translateText(el._i18nRawPh) : (dictLookup(enDict, phKey) || translateText(el._i18nRawPh))));
          el.placeholder = nextPh;
          if (typeof el.setAttribute === "function") el.setAttribute("placeholder", nextPh);
        }
        const titleKey = el.getAttribute("data-i18n-title");
        if (titleKey) {
          if (!el._i18nRawTitle) el._i18nRawTitle = el.title || titleKey;
          el.title = isSourceLang ? el._i18nRawTitle : (dictLookup(dict, titleKey) || (activeLang === "zh-Hant" ? translateText(el._i18nRawTitle) : (dictLookup(enDict, titleKey) || translateText(el._i18nRawTitle))));
        }
        const ariaKey = el.getAttribute("data-i18n-aria");
        if (ariaKey) {
          if (!el._i18nRawAria) el._i18nRawAria = el.getAttribute("aria-label") || ariaKey;
          el.setAttribute("aria-label", isSourceLang ? el._i18nRawAria : (dictLookup(dict, ariaKey) || (activeLang === "zh-Hant" ? translateText(el._i18nRawAria) : (dictLookup(enDict, ariaKey) || translateText(el._i18nRawAria)))));
        }
      };
      if (root !== document && root.nodeType === Node.ELEMENT_NODE) {
        applyExplicitAttrs(root);
      }
      const elements = root.querySelectorAll ? root.querySelectorAll("[data-i18n], [data-i18n-placeholder], [data-i18n-title], [data-i18n-aria]") : [];
      elements.forEach(applyExplicitAttrs);

      if (root !== document && isInsideSkippedSubtree(root)) {
        return;
      }

      // 2. Scan text nodes & common attributes
      const targetRoot = root === document ? document.body : root;
      if (!targetRoot || typeof document.createTreeWalker !== "function") return;
      if (targetRoot === document.body && isSkippedElement(targetRoot)) return;
      if (targetRoot.nodeType === Node.ELEMENT_NODE) {
        // targetRoot was already verified outside skipped subtrees above.
        translateElementAttrs(targetRoot, isSourceLang, true);
      }

      const walk = document.createTreeWalker(
        targetRoot,
        NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT,
        {
          acceptNode(node) {
            if (node.nodeType === Node.ELEMENT_NODE && isSkippedElement(node)) {
              return NodeFilter.FILTER_REJECT;
            }
            return NodeFilter.FILTER_ACCEPT;
          }
        }
      );

      // TreeWalker FILTER_REJECT guarantees no yielded node lies inside a skipped subtree,
      // so skip redundant O(depth) ancestor selector checks per node.
      let node;
      while ((node = walk.nextNode())) {
        if (node.nodeType === Node.TEXT_NODE) {
          translateTextNode(node, isSourceLang, true);
        } else if (node.nodeType === Node.ELEMENT_NODE) {
          translateElementAttrs(node, isSourceLang, true);
        }
      }
    } finally {
      isMutatingDOM = prevMutating;
    }
  }

  function flushPendingMutations() {
    mutationFlushScheduled = false;
    if (isZhHans() || pendingMutationNodes.size === 0) {
      pendingMutationNodes.clear();
      return;
    }
    const batch = Array.from(pendingMutationNodes);
    pendingMutationNodes.clear();
    for (let i = 0; i < batch.length; i++) {
      const n = batch[i];
      if (!n || !n.isConnected) continue;
      translateDOM(n, true);
    }
  }

  function stopDOMObserver() {
    if (mutationObserver) {
      try { mutationObserver.disconnect(); } catch (_) {}
      mutationObserver = null;
    }
    pendingMutationNodes.clear();
    mutationFlushScheduled = false;
  }

  function startDOMObserver() {
    if (isZhHans()) {
      stopDOMObserver();
      return;
    }
    if (mutationObserver || typeof MutationObserver !== "function" || typeof document === "undefined" || !document.body) {
      return;
    }
    mutationObserver = new MutationObserver((records) => {
      if (isMutatingDOM || isZhHans()) return;
      const targetSkipCache = new Map();
      const isTargetSkipped = (node) => {
        if (!node) return true;
        if (targetSkipCache.has(node)) return targetSkipCache.get(node);
        const skipped = isInsideSkippedSubtree(node);
        targetSkipCache.set(node, skipped);
        return skipped;
      };
      for (let i = 0; i < records.length; i++) {
        const rec = records[i];
        if (rec.type === "characterData") {
          if (rec.target && !isTargetSkipped(rec.target)) {
            pendingMutationNodes.add(rec.target);
          }
        } else if (rec.type === "childList" && rec.addedNodes && rec.addedNodes.length > 0) {
          if (rec.target && isTargetSkipped(rec.target)) {
            continue;
          }
          for (let j = 0; j < rec.addedNodes.length; j++) {
            const added = rec.addedNodes[j];
            if (!added) continue;
            if (added.nodeType === Node.ELEMENT_NODE && !isSkippedElement(added)) {
              pendingMutationNodes.add(added);
            } else if (added.nodeType === Node.TEXT_NODE) {
              pendingMutationNodes.add(added);
            }
          }
        }
      }
      if (pendingMutationNodes.size > 0 && !mutationFlushScheduled) {
        mutationFlushScheduled = true;
        Promise.resolve().then(flushPendingMutations);
      }
    });
    mutationObserver.observe(document.body, {
      childList: true,
      subtree: true,
      characterData: true
    });
  }

  function normalizePreference(pref) {
    const raw = String(pref || "system").trim().replace(/_/g, "-").toLowerCase();
    if (!raw || raw === "system" || raw === "auto") return "system";
    const classified = classifyLocaleTag(raw);
    return classified || "system";
  }

  function resolveActiveLanguage(pref) {
    if (LOCALE_CONFIG[pref]) return pref;
    return detectSystemLanguage();
  }

  function refreshUIForActiveLang(opts) {
    if (typeof document === "undefined") return;
    if (!opts || !opts.skipDomIfDone || !initialDomPassDone) {
      translateDOM(document, true);
    }
    startDOMObserver();

    // Re-render live JS-driven views so dynamic templates update immediately on language switch
    try {
      if (typeof renderConversationList === "function" && typeof currentTrajectories !== "undefined" && currentTrajectories) {
        renderConversationList(currentTrajectories);
      }
    } catch (_) {}
    try {
      if (typeof window.updateChatControls === "function" && typeof window.activeCascadeId !== "undefined") {
        const isRunning = typeof window.isCascadeRunning === "function" ? window.isCascadeRunning(window.activeCascadeId) : false;
        window.updateChatControls(isRunning, null, false);
      }
    } catch (_) {}
    try {
      if (typeof activeCascadeId !== "undefined" && activeCascadeId && typeof getSessionStepsCache === "function" && typeof renderMessages === "function") {
        const cached = getSessionStepsCache(activeCascadeId);
        if (cached && Array.isArray(cached.steps)) {
          renderMessages(cached.steps, !!cached.isRunning);
        }
      }
    } catch (_) {}

    if (typeof window !== "undefined" && typeof window.dispatchEvent === "function") {
      try {
        const evt = typeof CustomEvent === "function"
          ? new CustomEvent("mgy:languagechange", { detail: { lang: activeLang, preference: currentPreference } })
          : { type: "mgy:languagechange", detail: { lang: activeLang, preference: currentPreference } };
        window.dispatchEvent(evt);
      } catch (_) {}
    }
  }

  function applyLanguageState(pref, persist, opts) {
    currentPreference = normalizePreference(pref);
    const skipCookie = Boolean(opts && (opts.skipCookie || (opts.fromRemoteSync && currentPreference === "system")));
    if (persist) {
      try {
        if (currentPreference === "system") {
          localStorage.removeItem(STORAGE_KEY);
        } else {
          localStorage.setItem(STORAGE_KEY, currentPreference);
        }
      } catch (_) {}
      if (!skipCookie) {
        try {
          if (typeof document !== "undefined") {
            const cookieVal = (LOCALE_CONFIG[currentPreference] && LOCALE_CONFIG[currentPreference].cookie) || "";
            const secureAttr = typeof location !== "undefined" && location.protocol === "https:" ? "; Secure" : "";
            if (cookieVal) {
              document.cookie = `mgy_lang=${cookieVal}; Path=/; Max-Age=31536000; SameSite=Lax${secureAttr}`;
            } else {
              document.cookie = `mgy_lang=; Path=/; Max-Age=0; SameSite=Lax${secureAttr}`;
            }
          }
        } catch (_) {}
      }
    }
    activeLang = resolveActiveLanguage(currentPreference);
    clearTranslateCache();
    const seq = ++switchSeq;

    if (typeof document !== "undefined") {
      const docDir = isRTL() ? "rtl" : "ltr";
      document.documentElement.lang = activeLang;
      document.documentElement.dir = docDir;
      document.documentElement.setAttribute("data-lang", activeLang);
      document.documentElement.setAttribute("dir", docDir);

      const manifestLink = typeof document.querySelector === "function" ? document.querySelector('link[rel="manifest"]') : null;
      if (manifestLink) {
        manifestLink.setAttribute("href", manifestHrefForLang(activeLang));
      }
    }

    if (isPackLoaded(activeLang)) {
      refreshUIForActiveLang();
      return Promise.resolve(activeLang);
    }

    const targetLang = activeLang;
    return ensureLocaleLoaded(targetLang).then(() => {
      if (seq !== switchSeq || activeLang !== targetLang) return activeLang;
      refreshUIForActiveLang();
      return activeLang;
    });
  }

  // Persists explicit language selection ("system" | "zh-CN" | "zh-Hant" | "en" | "ja" | "tr" | "vi" | "ko" | "pt-BR" | "ru" | "es" | "de" | "fr" | "id" | "th" | "it" | "pl" | "ar" | "uk" | "he" | "ms") and re-renders the UI live.
  function setLanguage(pref, opts) {
    return applyLanguageState(pref, true, opts);
  }

  let readyPromise = Promise.resolve();

  function ready() {
    if (isPackLoaded(activeLang)) {
      return Promise.resolve(activeLang);
    }
    return readyPromise.then(() => ensureLocaleLoaded(activeLang)).then(() => activeLang);
  }

  function init() {
    let saved = "system";
    try {
      saved = localStorage.getItem(STORAGE_KEY) || "system";
    } catch (_) {}
    currentPreference = normalizePreference(saved);
    activeLang = resolveActiveLanguage(currentPreference);
    clearTranslateCache();

    if (typeof document !== "undefined") {
      const docDir = isRTL() ? "rtl" : "ltr";
      document.documentElement.lang = activeLang;
      document.documentElement.dir = docDir;
      document.documentElement.setAttribute("data-lang", activeLang);
      document.documentElement.setAttribute("dir", docDir);

      const manifestLink = typeof document.querySelector === "function" ? document.querySelector('link[rel="manifest"]') : null;
      if (manifestLink) {
        manifestLink.setAttribute("href", manifestHrefForLang(activeLang));
      }

      const bootDom = () => {
        if (isPackLoaded(activeLang)) {
          translateDOM(document);
          startDOMObserver();
        }
      };

      const bootLang = activeLang;
      readyPromise = ensureLocaleLoaded(bootLang).then(() => {
        if (activeLang !== bootLang) return;
        if (document.readyState !== "loading") {
          translateDOM(document);
          startDOMObserver();
        }
      });

      if (document.readyState === "loading") {
        document.addEventListener("DOMContentLoaded", bootDom);
      } else {
        bootDom();
      }

      if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
        window.addEventListener("languagechange", () => {
          if (currentPreference === "system") {
            applyLanguageState("system", false);
          }
        });
      }
    } else {
      readyPromise = ensureLocaleLoaded(activeLang);
    }
    return readyPromise;
  }

  init();

  return {
    PACK_VERSION,
    get dict() { return DICTS.en; },
    get dictEn() { return DICTS.en; },
    get dictJa() { return DICTS.ja; },
    get dictZhHant() { return DICTS["zh-Hant"]; },
    get dictTr() { return DICTS.tr; },
    get dictVi() { return DICTS.vi; },
    get dictKo() { return DICTS.ko; },
    get dictPtBR() { return DICTS["pt-BR"]; },
    get dictRu() { return DICTS.ru; },
    get dictEs() { return DICTS.es; },
    get dictDe() { return DICTS.de; },
    get dictFr() { return DICTS.fr; },
    get dictId() { return DICTS.id; },
    get dictTh() { return DICTS.th; },
    get dictIt() { return DICTS.it; },
    get dictPl() { return DICTS.pl; },
    get dictAr() { return DICTS.ar; },
    get dictUk() { return DICTS.uk; },
    get dictHe() { return DICTS.he; },
    get dictMs() { return DICTS.ms; },
    get dynamicRulesEn() { return DYNAMIC_RULES_BY_LANG.en; },
    get dynamicRulesJa() { return DYNAMIC_RULES_BY_LANG.ja; },
    get dynamicRulesZhHant() { return DYNAMIC_RULES_BY_LANG["zh-Hant"]; },
    get dynamicRulesTr() { return DYNAMIC_RULES_BY_LANG.tr; },
    get dynamicRulesVi() { return DYNAMIC_RULES_BY_LANG.vi; },
    get dynamicRulesKo() { return DYNAMIC_RULES_BY_LANG.ko; },
    get dynamicRulesPtBR() { return DYNAMIC_RULES_BY_LANG["pt-BR"]; },
    get dynamicRulesRu() { return DYNAMIC_RULES_BY_LANG.ru; },
    get dynamicRulesEs() { return DYNAMIC_RULES_BY_LANG.es; },
    get dynamicRulesDe() { return DYNAMIC_RULES_BY_LANG.de; },
    get dynamicRulesFr() { return DYNAMIC_RULES_BY_LANG.fr; },
    get dynamicRulesId() { return DYNAMIC_RULES_BY_LANG.id; },
    get dynamicRulesTh() { return DYNAMIC_RULES_BY_LANG.th; },
    get dynamicRulesIt() { return DYNAMIC_RULES_BY_LANG.it; },
    get dynamicRulesPl() { return DYNAMIC_RULES_BY_LANG.pl; },
    get dynamicRulesAr() { return DYNAMIC_RULES_BY_LANG.ar; },
    get dynamicRulesUk() { return DYNAMIC_RULES_BY_LANG.uk; },
    get dynamicRulesHe() { return DYNAMIC_RULES_BY_LANG.he; },
    get dynamicRulesMs() { return DYNAMIC_RULES_BY_LANG.ms; },
    init,
    ready,
    loadLanguage: ensureLocaleLoaded,
    registerPack,
    isPackLoaded,
    packUrlForLang,
    t,
    pick,
    arabicPlural,
    ukrainianPlural,
    hebrewPlural,
    setLanguage,
    getLanguage: () => activeLang,
    getLang: () => activeLang,
    getPreference: () => currentPreference,
    isEn,
    isZh,
    isZhHans,
    isZhHant,
    isJa,
    isTr,
    isVi,
    isKo,
    isPtBR,
    isRu,
    isEs,
    isDe,
    isFr,
    isId,
    isTh,
    isIt,
    isPl,
    isAr,
    isUk,
    isHe,
    isMs,
    isRTL,
    translateDOM,
    refreshUI: refreshUIForActiveLang,
    formatRelativeTime,
  };
});
