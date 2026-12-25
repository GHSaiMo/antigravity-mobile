(function () {
  try {
    var t = localStorage.getItem("antigravity_theme") || "system";
    if (t === "nord") {
      t = "dark";
      localStorage.setItem("antigravity_theme", "dark");
    }
    var m = document.querySelector('meta[name="color-scheme"]');
    if (t === "dark" || t === "light") {
      document.documentElement.setAttribute("data-theme", t);
      if (m) m.setAttribute("content", t);
    }
    var b = String(localStorage.getItem("antigravity_user_bubble_style") || "").toLowerCase().trim();
    if (b === "gray" || b === "blue" || b === "iceblue" || b === "sage" || b === "teal" || b === "warm") {
      document.documentElement.setAttribute("data-bubble-style", b);
    }
  } catch (_) {}
  try {
    var classifyTag = function (raw) {
      var s = String(raw || "").toLowerCase().trim().replace(/_/g, "-");
      if (!s) return null;
      if (s === "zh-hant" || s.indexOf("zh-hant-") === 0 || s === "zh-tw" || s.indexOf("zh-tw-") === 0 || s === "zh-hk" || s.indexOf("zh-hk-") === 0 || s === "zh-mo" || s.indexOf("zh-mo-") === 0 || s === "hant" || s === "traditional") {
        return "zh-Hant";
      }
      if (s === "zh" || s.indexOf("zh-") === 0) return "zh-CN";
      if (s === "ja" || s.indexOf("ja-") === 0) return "ja";
      if (s === "tr" || s.indexOf("tr-") === 0) return "tr";
      if (s === "vi" || s.indexOf("vi-") === 0) return "vi";
      if (s === "ko" || s.indexOf("ko-") === 0) return "ko";
      if (s === "pt" || s.indexOf("pt-") === 0) return "pt-BR";
      if (s === "ru" || s.indexOf("ru-") === 0) return "ru";
      if (s === "es" || s.indexOf("es-") === 0) return "es";
      if (s === "de" || s.indexOf("de-") === 0) return "de";
      if (s === "fr" || s.indexOf("fr-") === 0) return "fr";
      if (s === "id" || s.indexOf("id-") === 0 || s === "in" || s.indexOf("in-") === 0) return "id";
      if (s === "th" || s.indexOf("th-") === 0) return "th";
      if (s === "it" || s.indexOf("it-") === 0) return "it";
      if (s === "pl" || s.indexOf("pl-") === 0) return "pl";
      if (s === "ar" || s.indexOf("ar-") === 0 || s === "ara" || s === "arabic") return "ar";
      if (s === "uk" || s.indexOf("uk-") === 0 || s === "ukr" || s === "ukrainian") return "uk";
      if (s === "he" || s.indexOf("he-") === 0 || s === "iw" || s.indexOf("iw-") === 0 || s === "heb" || s === "hebrew") return "he";
      if (s === "ms" || s.indexOf("ms-") === 0 || s === "msa" || s === "may" || s === "malay" || s === "zsm" || s.indexOf("zsm-") === 0) return "ms";
      if (s === "en" || s.indexOf("en-") === 0) return "en";
      return null;
    };
    var savedLang = localStorage.getItem("antigravity_language") || "system";
    var lang = savedLang === "system" ? null : classifyTag(savedLang);
    if (!lang) {
      var navLangs = (navigator.languages && navigator.languages.length)
        ? navigator.languages
        : [navigator.language || navigator.userLanguage || ""];
      for (var i = 0; i < navLangs.length; i++) {
        var hit = classifyTag(navLangs[i]);
        if (hit) { lang = hit; break; }
      }
      if (!lang) lang = "en";
    }
    document.documentElement.setAttribute("lang", lang);
    document.documentElement.setAttribute("data-lang", lang);
    var dir = (lang === "ar" || lang === "he") ? "rtl" : "ltr";
    document.documentElement.dir = dir;
    document.documentElement.setAttribute("dir", dir);
    var manifestLink = document.querySelector('link[rel="manifest"]');
    if (manifestLink) {
      var manifestMap = {
        "zh-Hant": "/manifest-zh-hant.json",
        "zh-CN": "/manifest.json",
        ja: "/manifest-ja.json",
        tr: "/manifest-tr.json",
        vi: "/manifest-vi.json",
        ko: "/manifest-ko.json",
        "pt-BR": "/manifest-pt-br.json",
        ru: "/manifest-ru.json",
        es: "/manifest-es.json",
        de: "/manifest-de.json",
        fr: "/manifest-fr.json",
        id: "/manifest-id.json",
        th: "/manifest-th.json",
        it: "/manifest-it.json",
        pl: "/manifest-pl.json",
        ar: "/manifest-ar.json",
        uk: "/manifest-uk.json",
        he: "/manifest-he.json",
        ms: "/manifest-ms.json",
        en: "/manifest-en.json"
      };
      manifestLink.setAttribute("href", manifestMap[lang] || "/manifest-en.json");
    }
    if (lang !== "zh-CN" && typeof fetch === "function") {
      window.__mgyI18nPreload = window.__mgyI18nPreload || {};
      if (!window.__mgyI18nPreload[lang]) {
        window.__mgyI18nPreload[lang] = fetch("/mgy-i18n/" + encodeURIComponent(lang) + ".json?v=38", { credentials: "same-origin" })
          .then(function (r) { return r && r.ok ? r.json() : null; })
          .catch(function () { return null; });
      }
    }
  } catch (_) {}
})();
