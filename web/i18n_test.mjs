import assert from "node:assert/strict";
import { readBundledAsset } from "./test_asset_loader.mjs";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import zlib from "node:zlib";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const i18nSource = fs.readFileSync(path.join(__dirname, "js/i18n.js"), "utf8");
const i18nDir = path.join(__dirname, "i18n");
const PACK_LANGS = ["en", "ja", "zh-Hant", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"];

function readPackRaw(lang) {
  return fs.readFileSync(path.join(i18nDir, `${lang}.json`), "utf8");
}

function readPackJson(lang) {
  return JSON.parse(readPackRaw(lang));
}

function loadI18nInBrowserSandbox({ navigatorLanguages = ["en-US"], savedLang = null, preloadLangs = [] } = {}) {
  const storage = new Map();
  if (savedLang) storage.set("antigravity_language", savedLang);
  const attrs = new Map();
  let manifestHref = "/manifest-en.json";
  const manifestLink = {
    setAttribute(k, v) {
      if (k === "href") manifestHref = v;
    },
    getAttribute(k) {
      return k === "href" ? manifestHref : null;
    },
  };
  let cookieStr = "";
  const fetchedUrls = [];
  const fetchMock = async (url) => {
    fetchedUrls.push(String(url));
    const m = String(url).match(/^\/mgy-i18n\/([^/?]+)\.json/);
    if (!m) return { ok: false, status: 404 };
    const code = decodeURIComponent(m[1]);
    const fp = path.join(i18nDir, `${code}.json`);
    if (!fs.existsSync(fp)) return { ok: false, status: 404 };
    const parsed = JSON.parse(fs.readFileSync(fp, "utf8"));
    return { ok: true, status: 200, json: async () => parsed };
  };

  const sandbox = {
    console,
    Date,
    RegExp,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Math,
    Promise,
    encodeURIComponent,
    fetch: fetchMock,
    CustomEvent: function CustomEvent(type, init) {
      this.type = type;
      this.detail = init?.detail;
    },
    Node: { ELEMENT_NODE: 1, TEXT_NODE: 3 },
    NodeFilter: { SHOW_ELEMENT: 1, SHOW_TEXT: 4, FILTER_ACCEPT: 1, FILTER_REJECT: 2 },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    navigator: {
      language: navigatorLanguages[0] || "en-US",
      languages: navigatorLanguages,
    },
    document: {
      readyState: "complete",
      documentElement: {
        lang: "en",
        dir: "ltr",
        setAttribute: (k, v) => attrs.set(k, v),
        getAttribute: (k) => attrs.get(k),
      },
      body: null,
      get cookie() {
        return cookieStr;
      },
      set cookie(v) {
        cookieStr = v;
      },
      querySelector: (sel) => (sel === 'link[rel="manifest"]' ? manifestLink : null),
      querySelectorAll: () => [],
      addEventListener: () => {},
    },
    addEventListener: () => {},
    dispatchEvent: () => {},
  };
  if (preloadLangs.length > 0) {
    sandbox.__mgyI18nPreload = {};
    for (const code of preloadLangs) {
      sandbox.__mgyI18nPreload[code] = Promise.resolve(readPackJson(code));
    }
  }
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(i18nSource, sandbox, { filename: "web/js/i18n.js" });
  return {
    sandbox,
    I18n: sandbox.I18n,
    fetchedUrls,
    getManifestHref: () => manifestHref,
    getCookie: () => cookieStr,
    getDocLang: () => sandbox.document.documentElement.lang,
    getDocDir: () => sandbox.document.documentElement.dir,
    getDirAttr: () => attrs.get("dir"),
    getDataLang: () => attrs.get("data-lang"),
  };
}

test("web/i18n/{tr,vi,ko,pt-BR,ru,es,de,fr,id,th,it,pl,ar,uk,he,ms}.json have 100% key parity with en.json and clean placeholders", () => {
  const enPack = readPackJson("en");
  const enKeys = Object.keys(enPack.dict);

  const CJK_RE = /[\u3040-\u30ff\u3400-\u4dbf\u4e00-\u9fff\uf900-\ufaff]/;
  const EASTERN_ARABIC_DIGITS_RE = /[\u0660-\u0669\u06f0-\u06f9]/;
  const RUSSIAN_ONLY_RE = /[ыэёъЫЭЁЪ]/;
  const FORBIDDEN_RE = /(反代|封号|封號|reverse[\s-]*proxy|ters\s*proxy|proxy\s*ngược|역방향\s*프록시|proxy\s*reverso|обратн(?:ый|ого)\s*прокси|зворотн(?:ій|ього|ім)\s*проксі|פרוקסי\s*הפוך|proksi\s*(?:songsang|terbalik)|proxy\s*inverso|proxy\s*invers|odwrotne\s*proxy|proks[iy]\s*terbalik|proxy\s*terbalik|รีเวิร์สพร็อกซี|พร็อกซีย้อนกลับ|بروكسي\s*عكسي|وكيل\s*عكسي|حظر\s*الحساب|تجميد\s*الحساب|حظر|блокування\s*(?:акаунт|облікового\s*запису)|бан\s*акаунт|חסימת\s*חשבון|השעיית\s*חשבון|נעילת\s*חשבון|הרחקת\s*חשבון|sekatan\s*akaun|akaun\s*(?:disekat|digantung|dibekukan)|penggantungan\s*akaun|hesap\s*ban|banlan|khóa\s*tài\s*khoản|계정\s*정지|계정\s*차단|banimento\s*de\s*conta|блокировк[аиу]\s*аккаунта|бан\s*аккаунта|bloqueo\s*de\s*cuenta|suspensión\s*de\s*cuenta|baneo|kontosperr|account[\s-]*sperr|bannissement\s*de\s*compte|compte\s*banni|suspension\s*de\s*compte|blocage\s*de\s*compte|blocco\s*(?:dell')?account|account\s*bloccato|sospensione\s*(?:dell')?account|blokad[aey]\s*konta|konto\s*zablokowane|zawieszenie\s*konta|banowanie\s*konta|pemblokiran\s*akun|akun\s*diblokir|blokir\s*akun|penangguhan\s*akun|แบนบัญชี|บัญชีถูกแบน|ระงับบัญชี)/i;
  const PLACEHOLDER_RE = /(\{[a-zA-Z0-9_]+\}|%[sdif]|%\d+\$[@sd]|\$\{[^}]+\})/g;

  for (const lang of ["tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"]) {
    const pack = readPackJson(lang);
    const keys = Object.keys(pack.dict);
    assert.equal(keys.length, enKeys.length, `${lang}.json dict key count must equal en.json`);
    assert.deepEqual(keys, enKeys, `${lang}.json dict keys must match en.json exactly`);

    for (const key of enKeys) {
      const enVal = enPack.dict[key];
      const val = pack.dict[key];
      assert.equal(typeof val, "string", `${lang}.json[${key}] must be string`);
      if (enVal.trim() !== "") {
        assert.notEqual(val.trim(), "", `${lang}.json[${key}] must not be empty`);
      }
      assert.equal(CJK_RE.test(val), false, `CJK leak in ${lang}.json[${key}]: ${val}`);
      assert.equal(FORBIDDEN_RE.test(val), false, `Forbidden phrase in ${lang}.json[${key}]: ${val}`);
      if (lang === "ar" || lang === "he") {
        assert.equal(EASTERN_ARABIC_DIGITS_RE.test(val), false, `Eastern Arabic digits forbidden in ${lang}.json[${key}]: ${val}`);
      }
      if (lang === "uk") {
        assert.equal(RUSSIAN_ONLY_RE.test(val), false, `Russian-only letter forbidden in uk.json[${key}]: ${val}`);
      }
      const enPh = (enVal.match(PLACEHOLDER_RE) || []).sort();
      const ph = (val.match(PLACEHOLDER_RE) || []).sort();
      assert.deepEqual(ph, enPh, `Placeholder mismatch in ${lang}.json[${key}]`);
    }
    if (lang === "ar" || lang === "he" || lang === "uk" || lang === "ms") {
      for (let i = 0; i < pack.rules.length; i++) {
        if (lang === "ar" || lang === "he") {
          assert.equal(EASTERN_ARABIC_DIGITS_RE.test(pack.rules[i][1]), false, `Eastern Arabic digits forbidden in ${lang}.json rules[${i}]: ${pack.rules[i][1]}`);
        }
        if (lang === "uk") {
          assert.equal(RUSSIAN_ONLY_RE.test(pack.rules[i][1]), false, `Russian-only letter forbidden in uk.json rules[${i}]: ${pack.rules[i][1]}`);
        }
        assert.equal(FORBIDDEN_RE.test(pack.rules[i][1]), false, `Forbidden phrase in ${lang}.json rules[${i}]: ${pack.rules[i][1]}`);
      }
    }
  }
});

test("lazy loading fetches ONLY the active locale pack and translates dynamic rules cleanly", async () => {
  const env = loadI18nInBrowserSandbox({ navigatorLanguages: ["tr-TR"] });
  const { I18n } = env;
  await I18n.ready();

  assert.deepEqual(env.fetchedUrls, [`/mgy-i18n/tr.json?v=${I18n.PACK_VERSION}`]);
  assert.equal(I18n.isPackLoaded("tr"), true);
  assert.equal(I18n.isPackLoaded("ja"), false);
  assert.equal(I18n.isPackLoaded("zh-Hant"), false);
  assert.equal(I18n.isPackLoaded("en"), false);

  assert.equal(I18n.getLanguage(), "tr");
  assert.equal(I18n.isTr(), true);
  assert.equal(env.sandbox.isTr(), true);
  assert.equal(env.getDocLang(), "tr");
  assert.equal(env.getDataLang(), "tr");
  assert.equal(env.getManifestHref(), "/manifest-tr.json");

  assert.equal(I18n.t("3 个附件"), "3 ek");
  assert.equal(I18n.t("阶段 2"), "Aşama 2");
  assert.equal(I18n.t("备用账号 (4)"), "Yedek Hesaplar (4)");
  assert.equal(I18n.t("已切换至分支 feat/tr"), "feat/tr branch'ine geçildi");
  assert.equal(I18n.t("子代理「worker」(running)"), 'Subagent "worker" (running)');
  assert.equal(I18n.pick("简", "繁", "EN", "JA", "TR"), "TR");
  assert.equal(I18n.pick("简", "繁", "EN", "JA"), "EN");

  const now = Date.now();
  assert.equal(I18n.formatRelativeTime(new Date(now - 10_000).toISOString()), "Az önce");
  assert.equal(I18n.formatRelativeTime(new Date(now - 5 * 60_000).toISOString()), "5 dk önce");
  assert.equal(I18n.formatRelativeTime(new Date(now - 2 * 3600_000).toISOString()), "2 sa önce");
  assert.equal(I18n.formatRelativeTime(new Date(now - 3 * 86400_000).toISOString()), "3 gün önce");

  // zh-CN startup fetches zero locale packs
  const zhEnv = loadI18nInBrowserSandbox({ navigatorLanguages: ["zh-CN"] });
  await zhEnv.I18n.ready();
  assert.deepEqual(zhEnv.fetchedUrls, []);
  assert.equal(zhEnv.I18n.t("安全确认"), "安全确认");

  // vi / ko / pt-BR / ru / es / de / fr / id (incl. legacy in-ID) / th / it / pl / ar / uk / he (incl. legacy iw-IL) / ms lazy-load ONLY their active locale pack, set manifests/cookies/dir, and format relative time
  for (const tc of [
    { nav: ["vi-VN"], lang: "vi", manifest: "/manifest-vi.json", flag: "isVi", dir: "ltr", pickVal: "VI", justNow: "Vừa xong", min5: "5 phút trước", hr2: "2 giờ trước", day3: "3 ngày trước" },
    { nav: ["ko-KR"], lang: "ko", manifest: "/manifest-ko.json", flag: "isKo", dir: "ltr", pickVal: "KO", justNow: "방금", min5: "5분 전", hr2: "2시간 전", day3: "3일 전" },
    { nav: ["pt-PT"], lang: "pt-BR", manifest: "/manifest-pt-br.json", flag: "isPtBR", dir: "ltr", pickVal: "PT", justNow: "Agora", min5: "há 5 min", hr2: "há 2h", day3: "há 3d" },
    { nav: ["ru-RU"], lang: "ru", manifest: "/manifest-ru.json", flag: "isRu", dir: "ltr", pickVal: "RU", justNow: "Только что", min5: "5 мин назад", hr2: "2 ч назад", day3: "3 дн назад" },
    { nav: ["es-MX"], lang: "es", manifest: "/manifest-es.json", flag: "isEs", dir: "ltr", pickVal: "ES", justNow: "Ahora mismo", min5: "hace 5 min", hr2: "hace 2 h", day3: "hace 3 d" },
    { nav: ["de-DE"], lang: "de", manifest: "/manifest-de.json", flag: "isDe", dir: "ltr", pickVal: "DE", justNow: "Gerade eben", min5: "vor 5 Min.", hr2: "vor 2 Std.", day3: "vor 3 T." },
    { nav: ["fr-FR"], lang: "fr", manifest: "/manifest-fr.json", flag: "isFr", dir: "ltr", pickVal: "FR", justNow: "À l'instant", min5: "il y a 5 min", hr2: "il y a 2 h", day3: "il y a 3 j" },
    { nav: ["id-ID"], lang: "id", manifest: "/manifest-id.json", flag: "isId", dir: "ltr", pickVal: "ID", justNow: "Baru saja", min5: "5 mnt lalu", hr2: "2 jam lalu", day3: "3 hari lalu" },
    { nav: ["in-ID"], lang: "id", manifest: "/manifest-id.json", flag: "isId", dir: "ltr", pickVal: "ID", justNow: "Baru saja", min5: "5 mnt lalu", hr2: "2 jam lalu", day3: "3 hari lalu" },
    { nav: ["th-TH"], lang: "th", manifest: "/manifest-th.json", flag: "isTh", dir: "ltr", pickVal: "TH", justNow: "เมื่อสักครู่", min5: "5 นาทีที่แล้ว", hr2: "2 ชม.ที่แล้ว", day3: "3 วันที่แล้ว" },
    { nav: ["it-IT"], lang: "it", manifest: "/manifest-it.json", flag: "isIt", dir: "ltr", pickVal: "IT", justNow: "Poco fa", min5: "5 min fa", hr2: "2 ore fa", day3: "3 giorni fa" },
    { nav: ["pl-PL"], lang: "pl", manifest: "/manifest-pl.json", flag: "isPl", dir: "ltr", pickVal: "PL", justNow: "Przed chwilą", min5: "5 minut temu", hr2: "2 godziny temu", day3: "3 dni temu" },
    { nav: ["ar-SA"], lang: "ar", manifest: "/manifest-ar.json", flag: "isAr", dir: "rtl", pickVal: "AR", justNow: "الآن", min5: "منذ 5 دقائق", hr2: "منذ ساعتين", day3: "منذ 3 أيام" },
    { nav: ["uk-UA"], lang: "uk", manifest: "/manifest-uk.json", flag: "isUk", dir: "ltr", pickVal: "UK", justNow: "Щойно", min5: "5 хвилин тому", hr2: "2 години тому", day3: "3 дні тому" },
    { nav: ["he-IL"], lang: "he", manifest: "/manifest-he.json", flag: "isHe", dir: "rtl", pickVal: "HE", justNow: "עכשיו", min5: "לפני 5 דקות", hr2: "לפני שעתיים", day3: "לפני 3 ימים" },
    { nav: ["iw-IL"], lang: "he", manifest: "/manifest-he.json", flag: "isHe", dir: "rtl", pickVal: "HE", justNow: "עכשיו", min5: "לפני 5 דקות", hr2: "לפני שעתיים", day3: "לפני 3 ימים" },
    { nav: ["ms-MY"], lang: "ms", manifest: "/manifest-ms.json", flag: "isMs", dir: "ltr", pickVal: "MS", justNow: "Sebentar tadi", min5: "5 min lalu", hr2: "2 jam lalu", day3: "3 hari lalu" },
  ]) {
    const lenv = loadI18nInBrowserSandbox({ navigatorLanguages: tc.nav });
    await lenv.I18n.ready();
    assert.deepEqual(lenv.fetchedUrls, [`/mgy-i18n/${tc.lang}.json?v=${lenv.I18n.PACK_VERSION}`]);
    assert.equal(lenv.I18n.getLanguage(), tc.lang);
    assert.equal(lenv.I18n[tc.flag](), true);
    assert.equal(lenv.sandbox[tc.flag](), true);
    assert.equal(lenv.getDocLang(), tc.lang);
    assert.equal(lenv.getDocDir(), tc.dir, `${tc.lang} documentElement.dir must be ${tc.dir}`);
    assert.equal(lenv.getDirAttr(), tc.dir, `${tc.lang} dir attribute must be ${tc.dir}`);
    assert.equal(lenv.I18n.isRTL(), tc.dir === "rtl", `${tc.lang} I18n.isRTL() mismatch`);
    assert.equal(lenv.getDataLang(), tc.lang);
    assert.equal(lenv.getManifestHref(), tc.manifest);
    assert.equal(lenv.I18n.isPackLoaded(tc.lang), true);
    assert.equal(lenv.I18n.isPackLoaded("en"), false);
    assert.equal(lenv.I18n.pick("简", "繁", "EN", "JA", "TR", "VI", "KO", "PT", "RU", "ES", "DE", "FR", "ID", "TH", "IT", "PL", "AR", "UK", "HE", "MS"), tc.pickVal);
    assert.equal(lenv.I18n.pick("简", "繁", "EN", "JA"), "EN");
    assert.equal(lenv.I18n.formatRelativeTime(new Date(now - 10_000).toISOString()), tc.justNow);
    assert.equal(lenv.I18n.formatRelativeTime(new Date(now - 5 * 60_000).toISOString()), tc.min5);
    assert.equal(lenv.I18n.formatRelativeTime(new Date(now - 2 * 3600_000).toISOString()), tc.hr2);
    assert.equal(lenv.I18n.formatRelativeTime(new Date(now - 3 * 86400_000).toISOString()), tc.day3);
    assert.notEqual(lenv.I18n.t("安全确认"), "安全确认", `${tc.lang} should translate 安全确认`);
    assert.notEqual(lenv.I18n.t("3 个附件"), "3 个附件", `${tc.lang} dynamic rules should translate 3 个附件`);
  }

  // Arabic 6-form plural grammar & Western 0-9 digit guard + RTL/LTR dynamic switching across all 17 locales
  const arEnv = loadI18nInBrowserSandbox({ navigatorLanguages: ["ar-EG"] });
  await arEnv.I18n.ready();
  assert.equal(arEnv.getDocDir(), "rtl");
  assert.equal(arEnv.getDirAttr(), "rtl");
  assert.equal(arEnv.I18n.arabicPlural(0, "zero", "one", "two", "few", "many", "other"), "zero");
  assert.equal(arEnv.I18n.arabicPlural(1, "zero", "one", "two", "few", "many", "other"), "one");
  assert.equal(arEnv.I18n.arabicPlural(2, "zero", "one", "two", "few", "many", "other"), "two");
  assert.equal(arEnv.I18n.arabicPlural(3, "zero", "one", "two", "few", "many", "other"), "few");
  assert.equal(arEnv.I18n.arabicPlural(10, "zero", "one", "two", "few", "many", "other"), "few");
  assert.equal(arEnv.I18n.arabicPlural(11, "zero", "one", "two", "few", "many", "other"), "many");
  assert.equal(arEnv.I18n.arabicPlural(99, "zero", "one", "two", "few", "many", "other"), "many");
  assert.equal(arEnv.I18n.arabicPlural(100, "zero", "one", "two", "few", "many", "other"), "other");
  assert.equal(arEnv.I18n.arabicPlural(102, "zero", "one", "two", "few", "many", "other"), "other");
  assert.equal(arEnv.I18n.arabicPlural(103, "zero", "one", "two", "few", "many", "other"), "few");
  assert.equal(arEnv.I18n.arabicPlural(111, "zero", "one", "two", "few", "many", "other"), "many");
  assert.equal(arEnv.I18n.formatRelativeTime(new Date(now - 1 * 60_000).toISOString()), "منذ دقيقة");
  assert.equal(arEnv.I18n.formatRelativeTime(new Date(now - 2 * 60_000).toISOString()), "منذ دقيقتين");
  assert.equal(arEnv.I18n.formatRelativeTime(new Date(now - 5 * 60_000).toISOString()), "منذ 5 دقائق");
  assert.equal(arEnv.I18n.formatRelativeTime(new Date(now - 11 * 60_000).toISOString()), "منذ 11 دقيقة");
  assert.equal(arEnv.I18n.formatRelativeTime(new Date(now - 1 * 3600_000).toISOString()), "منذ ساعة");
  assert.equal(arEnv.I18n.formatRelativeTime(new Date(now - 2 * 3600_000).toISOString()), "منذ ساعتين");
  assert.equal(arEnv.I18n.formatRelativeTime(new Date(now - 5 * 3600_000).toISOString()), "منذ 5 ساعات");
  assert.equal(arEnv.I18n.formatRelativeTime(new Date(now - 11 * 3600_000).toISOString()), "منذ 11 ساعة");
  assert.equal(arEnv.I18n.formatRelativeTime(new Date(now - 1 * 86400_000).toISOString()), "منذ يوم");
  assert.equal(arEnv.I18n.formatRelativeTime(new Date(now - 2 * 86400_000).toISOString()), "منذ يومين");
  assert.equal(arEnv.I18n.formatRelativeTime(new Date(now - 3 * 86400_000).toISOString()), "منذ 3 أيام");
  const arOlder = arEnv.I18n.formatRelativeTime(new Date(now - 20 * 86400_000).toISOString());
  assert.equal(/[\u0660-\u0669\u06f0-\u06f9]/.test(arOlder), false, `Arabic older relative date must use Western 0-9 digits: ${arOlder}`);
  assert.match(arOlder, /[0-9]/);

  // Verify dir="ltr" strictly for all 18 LTR languages and dir="rtl" strictly for ar & he on runtime language switch
  for (const ltrLang of ["zh-CN", "zh-Hant", "en", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "uk", "ms"]) {
    await arEnv.I18n.setLanguage(ltrLang);
    assert.equal(arEnv.getDocDir(), "ltr", `${ltrLang} must set documentElement.dir = ltr`);
    assert.equal(arEnv.getDirAttr(), "ltr", `${ltrLang} must set dir="ltr" attribute`);
    assert.equal(arEnv.I18n.isRTL(), false, `${ltrLang} must have isRTL() === false`);
  }
  for (const rtlLang of ["ar", "he"]) {
    await arEnv.I18n.setLanguage(rtlLang);
    assert.equal(arEnv.getDocDir(), "rtl", `switching to ${rtlLang} must set documentElement.dir = rtl`);
    assert.equal(arEnv.getDirAttr(), "rtl", `switching to ${rtlLang} must set dir="rtl" attribute`);
    assert.equal(arEnv.I18n.isRTL(), true, `${rtlLang} must have isRTL() === true`);
  }

  // Ukrainian 3-form Slavic plural & Hebrew dual/plural + Western digits checks
  const ukEnv = loadI18nInBrowserSandbox({ navigatorLanguages: ["uk-UA"] });
  await ukEnv.I18n.ready();
  assert.equal(ukEnv.I18n.ukrainianPlural(1, "one", "few", "many"), "one");
  assert.equal(ukEnv.I18n.ukrainianPlural(2, "one", "few", "many"), "few");
  assert.equal(ukEnv.I18n.ukrainianPlural(5, "one", "few", "many"), "many");
  assert.equal(ukEnv.I18n.ukrainianPlural(11, "one", "few", "many"), "many");
  assert.equal(ukEnv.I18n.ukrainianPlural(21, "one", "few", "many"), "one");
  assert.equal(ukEnv.I18n.ukrainianPlural(22, "one", "few", "many"), "few");
  assert.equal(ukEnv.I18n.formatRelativeTime(new Date(now - 1 * 60_000).toISOString()), "1 хвилину тому");
  assert.equal(ukEnv.I18n.formatRelativeTime(new Date(now - 2 * 60_000).toISOString()), "2 хвилини тому");
  assert.equal(ukEnv.I18n.formatRelativeTime(new Date(now - 5 * 60_000).toISOString()), "5 хвилин тому");
  assert.equal(ukEnv.I18n.formatRelativeTime(new Date(now - 21 * 60_000).toISOString()), "21 хвилину тому");
  assert.equal(ukEnv.I18n.formatRelativeTime(new Date(now - 1 * 3600_000).toISOString()), "1 годину тому");
  assert.equal(ukEnv.I18n.formatRelativeTime(new Date(now - 5 * 3600_000).toISOString()), "5 годин тому");
  assert.equal(ukEnv.I18n.formatRelativeTime(new Date(now - 1 * 86400_000).toISOString()), "1 день тому");
  assert.equal(ukEnv.I18n.formatRelativeTime(new Date(now - 5 * 86400_000).toISOString()), "5 днів тому");

  const heEnv = loadI18nInBrowserSandbox({ navigatorLanguages: ["he-IL"] });
  await heEnv.I18n.ready();
  assert.equal(heEnv.getDocDir(), "rtl");
  assert.equal(heEnv.getDirAttr(), "rtl");
  assert.equal(heEnv.I18n.hebrewPlural(1, "one", "two", "other"), "one");
  assert.equal(heEnv.I18n.hebrewPlural(2, "one", "two", "other"), "two");
  assert.equal(heEnv.I18n.hebrewPlural(5, "one", "two", "other"), "other");
  assert.equal(heEnv.I18n.formatRelativeTime(new Date(now - 1 * 60_000).toISOString()), "לפני דקה");
  assert.equal(heEnv.I18n.formatRelativeTime(new Date(now - 2 * 60_000).toISOString()), "לפני שתי דקות");
  assert.equal(heEnv.I18n.formatRelativeTime(new Date(now - 5 * 60_000).toISOString()), "לפני 5 דקות");
  assert.equal(heEnv.I18n.formatRelativeTime(new Date(now - 1 * 3600_000).toISOString()), "לפני שעה");
  assert.equal(heEnv.I18n.formatRelativeTime(new Date(now - 2 * 3600_000).toISOString()), "לפני שעתיים");
  assert.equal(heEnv.I18n.formatRelativeTime(new Date(now - 5 * 3600_000).toISOString()), "לפני 5 שעות");
  assert.equal(heEnv.I18n.formatRelativeTime(new Date(now - 1 * 86400_000).toISOString()), "לפני יום");
  assert.equal(heEnv.I18n.formatRelativeTime(new Date(now - 2 * 86400_000).toISOString()), "לפני יומיים");
  assert.equal(heEnv.I18n.formatRelativeTime(new Date(now - 3 * 86400_000).toISOString()), "לפני 3 ימים");
  const heOlder = heEnv.I18n.formatRelativeTime(new Date(now - 20 * 86400_000).toISOString());
  assert.equal(/[\u0660-\u0669\u06f0-\u06f9]/.test(heOlder), false, `Hebrew older relative date must use Western 0-9 digits: ${heOlder}`);
  assert.match(heOlder, /[0-9]/);

  // Italian singular & Polish 3-form plural relative-time grammar checks (1 / 2-4 excl. 12-14 / 0, 5+)
  const itEnv = loadI18nInBrowserSandbox({ navigatorLanguages: ["it-CH"] });
  await itEnv.I18n.ready();
  assert.equal(itEnv.I18n.formatRelativeTime(new Date(now - 3600_000).toISOString()), "1 ora fa");
  assert.equal(itEnv.I18n.formatRelativeTime(new Date(now - 86400_000).toISOString()), "1 giorno fa");

  const plEnv = loadI18nInBrowserSandbox({ navigatorLanguages: ["pl"] });
  await plEnv.I18n.ready();
  assert.equal(plEnv.I18n.formatRelativeTime(new Date(now - 1 * 60_000).toISOString()), "1 minutę temu");
  assert.equal(plEnv.I18n.formatRelativeTime(new Date(now - 2 * 60_000).toISOString()), "2 minuty temu");
  assert.equal(plEnv.I18n.formatRelativeTime(new Date(now - 5 * 60_000).toISOString()), "5 minut temu");
  assert.equal(plEnv.I18n.formatRelativeTime(new Date(now - 12 * 60_000).toISOString()), "12 minut temu");
  assert.equal(plEnv.I18n.formatRelativeTime(new Date(now - 22 * 60_000).toISOString()), "22 minuty temu");
  assert.equal(plEnv.I18n.formatRelativeTime(new Date(now - 1 * 3600_000).toISOString()), "1 godzinę temu");
  assert.equal(plEnv.I18n.formatRelativeTime(new Date(now - 5 * 3600_000).toISOString()), "5 godzin temu");
  assert.equal(plEnv.I18n.formatRelativeTime(new Date(now - 1 * 86400_000).toISOString()), "1 dzień temu");
  assert.equal(plEnv.I18n.formatRelativeTime(new Date(now - 3 * 86400_000).toISOString()), "3 dni temu");
});

test("head preload promise is consumed without duplicate fetch, and setLanguage lazy-loads new locale", async () => {
  const env = loadI18nInBrowserSandbox({ navigatorLanguages: ["en-US"], preloadLangs: ["en"] });
  await env.I18n.ready();
  assert.deepEqual(env.fetchedUrls, [], "should consume window.__mgyI18nPreload['en'] without extra fetch");
  assert.equal(env.I18n.getLanguage(), "en");
  assert.equal(env.I18n.t("安全确认"), "Safety Confirmation");

  await env.I18n.setLanguage("tr");
  assert.deepEqual(env.fetchedUrls, [`/mgy-i18n/tr.json?v=${env.I18n.PACK_VERSION}`]);
  assert.equal(env.I18n.getLanguage(), "tr");
  assert.equal(env.I18n.getPreference(), "tr");
  assert.equal(env.getDocLang(), "tr");
  assert.equal(env.getManifestHref(), "/manifest-tr.json");
  assert.match(env.getCookie(), /^mgy_lang=tr;/);
  assert.equal(env.I18n.t("安全确认"), "Güvenlik Onayı");
});

test("manifests (tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms) are valid JSON and sw.js / index.html asset versions match", () => {
  for (const [file, lang, dir] of [
    ["manifest-tr.json", "tr", undefined],
    ["manifest-vi.json", "vi", undefined],
    ["manifest-ko.json", "ko", undefined],
    ["manifest-pt-br.json", "pt-BR", undefined],
    ["manifest-ru.json", "ru", undefined],
    ["manifest-es.json", "es", undefined],
    ["manifest-de.json", "de", undefined],
    ["manifest-fr.json", "fr", undefined],
    ["manifest-id.json", "id", undefined],
    ["manifest-th.json", "th", undefined],
    ["manifest-it.json", "it", undefined],
    ["manifest-pl.json", "pl", undefined],
    ["manifest-ar.json", "ar", "rtl"],
    ["manifest-uk.json", "uk", undefined],
    ["manifest-he.json", "he", "rtl"],
    ["manifest-ms.json", "ms", undefined],
  ]) {
    const manifest = JSON.parse(fs.readFileSync(path.join(__dirname, file), "utf8"));
    assert.equal(manifest.lang, lang, `${file} lang mismatch`);
    assert.equal(manifest.name, "Multigravity", `${file} name mismatch`);
    if (dir) {
      assert.equal(manifest.dir, dir, `${file} dir mismatch`);
    }
  }

  const html = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const sw = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");
  assert.match(html, /<option value="tr" data-i18n-skip="1">Türkçe<\/option>/);
  assert.match(html, /<option value="vi" data-i18n-skip="1">Tiếng Việt<\/option>/);
  assert.match(html, /<option value="ko" data-i18n-skip="1">한국어<\/option>/);
  assert.match(html, /<option value="pt-BR" data-i18n-skip="1">Português \(Brasil\)<\/option>/);
  assert.match(html, /<option value="ru" data-i18n-skip="1">Русский<\/option>/);
  assert.match(html, /<option value="es" data-i18n-skip="1">Español<\/option>/);
  assert.match(html, /<option value="de" data-i18n-skip="1">Deutsch<\/option>/);
  assert.match(html, /<option value="fr" data-i18n-skip="1">Français<\/option>/);
  assert.match(html, /<option value="id" data-i18n-skip="1">Bahasa Indonesia<\/option>/);
  assert.match(html, /<option value="th" data-i18n-skip="1">ภาษาไทย<\/option>/);
  assert.match(html, /<option value="it" data-i18n-skip="1">Italiano<\/option>/);
  assert.match(html, /<option value="pl" data-i18n-skip="1">Polski<\/option>/);
  assert.match(html, /<option value="ar" data-i18n-skip="1">العربية<\/option>/);
  assert.match(html, /<option value="uk" data-i18n-skip="1">Українська<\/option>/);
  assert.match(html, /<option value="he" data-i18n-skip="1">עברית<\/option>/);
  assert.match(html, /<option value="ms" data-i18n-skip="1">Bahasa Melayu<\/option>/);
  // sw.js must NOT eagerly precache duplicate "/" or all 19 locale manifests / /mgy-i18n/ packs
  // (active manifest lazy-caches via SWR on first fetch; /mgy-i18n/ packs lazy-cache via ?v=...; upstream /i18n/ stays network-only)
  const swAssetsBlock = (sw.match(/const ASSETS = \[[\s\S]*?\];/) || [""])[0];
  assert.equal(swAssetsBlock.includes('  "/",\n'), false, 'sw.js ASSETS must not duplicate "/" alongside "/index.html"');
  assert.equal(swAssetsBlock.includes('"/manifest-'), false, "sw.js ASSETS must not eagerly precache non-active manifest-*.json files");
  assert.equal(swAssetsBlock.includes('"/i18n/'), false, "sw.js ASSETS must not eagerly precache /i18n/ packs");
  assert.equal(swAssetsBlock.includes('"/mgy-i18n/'), false, "sw.js ASSETS must not eagerly precache all /mgy-i18n/ packs");
  assert.equal(sw.includes('url.pathname.startsWith("/i18n/")'), true, "sw.js must keep upstream Desktop /i18n/ network-only");

  const htmlAssets = [...html.matchAll(/(?:href|src)="(\/(?:style\.css|js\/[^"]+)\?v=\d+)"/g)].map((m) => m[1]);
  assert.ok(htmlAssets.length > 20, "expected versioned CSS/JS assets in index.html");
  for (const asset of htmlAssets) {
    assert.ok(sw.includes(`"${asset}"`), `sw.js ASSETS missing exact versioned entry: ${asset}`);
  }
});

test("all 19 Web i18n JSON packs have zero duplicate keys, 100% parity, synced .json.gz, and clean labels", async () => {
  const enPack = readPackJson("en");
  const enKeys = Object.keys(enPack.dict);

  for (const lang of PACK_LANGS) {
    const raw = readPackRaw(lang);
    // Detect duplicate keys inside the "dict" object before JSON.parse overwrites them
    const lines = raw.split("\n");
    const dictStart = lines.findIndex((l) => l.includes('"dict": {'));
    const rulesStart = lines.findIndex((l) => l.includes('"rules": ['));
    assert.ok(dictStart >= 0 && rulesStart > dictStart, `${lang}.json must have dict and rules sections`);
    const seen = new Set();
    const dups = [];
    for (let i = dictStart + 1; i < rulesStart; i++) {
      const m = lines[i].match(/^\s*("(?:[^"\\]|\\.)*")\s*:/);
      if (!m) continue;
      const k = JSON.parse(m[1]);
      if (seen.has(k)) dups.push(k);
      seen.add(k);
    }
    assert.deepEqual(dups, [], `Duplicate keys found in web/i18n/${lang}.json`);

    // Verify pre-compressed .json.gz matches .json byte-for-byte
    const gzBytes = fs.readFileSync(path.join(i18nDir, `${lang}.json.gz`));
    assert.equal(zlib.gunzipSync(gzBytes).toString("utf8"), raw, `web/i18n/${lang}.json.gz is out of sync with ${lang}.json`);

    const pack = JSON.parse(raw);
    assert.deepEqual(
      Object.keys(pack).sort(),
      ["dict", "rules"],
      `web/i18n/${lang}.json must only have top-level "dict" and "rules" keys (no misplaced root translations)`
    );
    assert.deepEqual(Object.keys(pack.dict), enKeys, `${lang}.json dict keys must match en.json`);
    for (const [k, v] of Object.entries(pack.dict)) {
      assert.equal(
        typeof v === "string" && /\\n/.test(v),
        false,
        `Literal double-escaped \\\\n found in web/i18n/${lang}.json[${k}]: ${v}`,
      );
    }
    assert.equal(pack.rules.length, enPack.rules.length, `${lang}.json rules length must match en.json`);
    for (let i = 0; i < enPack.rules.length; i++) {
      assert.equal(pack.rules[i][0], enPack.rules[i][0], `Regex mismatch at ${lang}.json rules[${i}]`);
      assert.equal(
        typeof pack.rules[i][1] === "string" && /\\n/.test(pack.rules[i][1]),
        false,
        `Literal double-escaped \\\\n found in web/i18n/${lang}.json rules[${i}]`,
      );
    }
  }

  const env = loadI18nInBrowserSandbox({ navigatorLanguages: ["tr-TR"] });
  const { I18n } = env;
  await I18n.ready();

  // Cross-client banked quota, safety confirmation, Swarm Graph, Worktree, and Drafts parity
  assert.equal(I18n.t("重置卡"), "Sıfırlama Hakkı");
  assert.equal(I18n.t("暂不可用"), "Hazır değil");
  assert.equal(I18n.t("可核销"), "Hazır");
  assert.equal(I18n.t("安全确认"), "Güvenlik Onayı");
  assert.equal(I18n.t("蜂巢总控"), "Kovan Merkezi");
  assert.equal(I18n.t("[2 图 · 3 附件]"), "[2 görsel · 3 ek]");
  assert.equal(I18n.t("4 节点 · 6 链路"), "4 düğüm · 6 bağlantı");
  assert.equal(I18n.t("分叉自第 3 轮"), "3. turdan çatallandı");

  await I18n.setLanguage("zh-Hant");
  assert.equal(I18n.dictZhHant["新建对话"], "新增對話");
  assert.equal(I18n.dictZhHant["创建会话失败"], "建立對話失敗");

  // Canonical 17-language Scheme A phrasing/casing parity across all 16 Web packs
  const canonicalSchemeA = {
    "zh-Hant": { dur: "耗時 %s", copy: "複製時間", copied: "已複製時間" },
    en: { dur: "took %s", copy: "Copy time", copied: "Time copied" },
    ja: { dur: "所要 %s", copy: "時刻をコピー", copied: "時刻をコピーしました" },
    tr: { dur: "%s sürdü", copy: "Zamanı kopyala", copied: "Zaman kopyalandı" },
    vi: { dur: "mất %s", copy: "Sao chép thời gian", copied: "Đã sao chép thời gian" },
    ko: { dur: "소요 %s", copy: "시간 복사", copied: "시간을 복사했습니다" },
    "pt-BR": { dur: "levou %s", copy: "Copiar horário", copied: "Horário copiado" },
    ru: { dur: "заняло %s", copy: "Копировать время", copied: "Время скопировано" },
    es: { dur: "tardó %s", copy: "Copiar hora", copied: "Hora copiada" },
    de: { dur: "dauerte %s", copy: "Zeit kopieren", copied: "Zeit kopiert" },
    fr: { dur: "durée %s", copy: "Copier l'heure", copied: "Heure copiée" },
    id: { dur: "durasi %s", copy: "Salin waktu", copied: "Waktu disalin" },
    th: { dur: "ใช้เวลา %s", copy: "คัดลอกเวลา", copied: "คัดลอกเวลาแล้ว" },
    it: { dur: "durata %s", copy: "Copia ora", copied: "Ora copiata" },
    pl: { dur: "zajęło %s", copy: "Kopiuj czas", copied: "Skopiowano czas" },
    ar: { dur: "استغرق %s", copy: "نسخ الوقت", copied: "تم نسخ الوقت" },
    uk: { dur: "зайняло %s", copy: "Копіювати час", copied: "Час скопійовано" },
    he: { dur: "ארך %s", copy: "העתקת זמן", copied: "הזמן הועתק" },
    ms: { dur: "tempoh %s", copy: "Salin masa", copied: "Masa disalin" },
  };
  for (const [lang, expected] of Object.entries(canonicalSchemeA)) {
    const pack = readPackJson(lang);
    assert.equal(pack.dict["用时 %s"], expected.dur, `${lang}.json["用时 %s"] must match canonical table`);
    assert.equal(pack.dict["复制时间"], expected.copy, `${lang}.json["复制时间"] must match canonical table`);
    assert.equal(pack.dict["已复制时间"], expected.copied, `${lang}.json["已复制时间"] must match canonical table`);
  }

  // boot.js head preload query version must match I18n.PACK_VERSION, and index.html must load boot.js synchronously in <head>
  const indexHtml = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const bootJs = fs.readFileSync(path.join(__dirname, "js", "boot.js"), "utf8");
  assert.ok(
    bootJs.includes(`.json?v=${I18n.PACK_VERSION}"`),
    `web/js/boot.js i18n preload ?v= must match I18n.PACK_VERSION (${I18n.PACK_VERSION})`
  );
  assert.match(
    indexHtml,
    /<head>[\s\S]*?<script src="\/js\/boot\.js\?v=\d+"><\/script>[\s\S]*?<\/head>/,
    "web/index.html must load /js/boot.js synchronously in <head>"
  );

  // Round-2 ru/es/de singular rules, expiry future-tense, archived plural, and MB/GB unit parity
  await I18n.setLanguage("ru");
  assert.equal(I18n.t("已归档会话 (3)"), "Архивные чаты (3)");
  assert.equal(I18n.t("需要确认规格 (1 个问题)"), "Уточнение (1 вопр.)");
  assert.equal(I18n.t("1 次协作"), "1 взаимодействие");
  assert.equal(I18n.t("1 次协作交流"), "1 взаимодействие");
  assert.equal(I18n.t("12/20 过期"), "До 12/20");
  assert.equal(I18n.t("20 MB"), "20 МБ");
  assert.equal(I18n.t("1 GB"), "1 ГБ");
  assert.equal(I18n.t("仅方案管理员"), "Только админ");

  await I18n.setLanguage("es");
  assert.equal(I18n.t("已归档会话 (3)"), "Chats archivados (3)");
  assert.equal(I18n.t("1 次协作"), "1 interacción");
  assert.equal(I18n.t("1 次协作交流"), "1 interacción");
  assert.equal(I18n.t("需要确认规格 (1 个问题)"), "Aclaración (1 preg.)");

  await I18n.setLanguage("de");
  assert.equal(I18n.t("已归档会话 (3)"), "Archivierte Chats (3)");
  assert.equal(I18n.t("1 次协作"), "1 Interaktion");
  assert.equal(I18n.t("1 次协作交流"), "1 Interaktion");
  assert.equal(I18n.t("需要确认规格 (1 个问题)"), "Spezifikation (1 Frage)");
  assert.equal(I18n.t("蜂巢总控"), "Zentrale");

  // Round-3 fr/id/th singular rules, expiry future-tense, archived plural, and MB/GB unit parity
  await I18n.setLanguage("fr");
  assert.equal(I18n.t("已归档会话 (3)"), "Chats archivés (3)");
  assert.equal(I18n.t("需要确认规格 (1 个问题)"), "Précision requise (1 question)");
  assert.equal(I18n.t("1 次协作"), "1 interaction");
  assert.equal(I18n.t("1 次协作交流"), "1 interaction");
  assert.equal(I18n.t("12/20 过期"), "Expire le 12/20");
  assert.equal(I18n.t("20 MB"), "20 Mo");
  assert.equal(I18n.t("1 GB"), "1 Go");
  assert.equal(I18n.t("仅方案管理员"), "Admin du plan");
  assert.equal(I18n.t("蜂巢总控"), "Centre Swarm");

  await I18n.setLanguage("id");
  assert.equal(I18n.t("已归档会话 (3)"), "Chat Diarsipkan (3)");
  assert.equal(I18n.t("需要确认规格 (1 个问题)"), "Klarifikasi (1 pertanyaan)");
  assert.equal(I18n.t("1 次协作"), "1 interaksi");
  assert.equal(I18n.t("1 次协作交流"), "1 interaksi");
  assert.equal(I18n.t("12/20 过期"), "Berakhir 12/20");
  assert.equal(I18n.t("20 MB"), "20 MB");
  assert.equal(I18n.t("1 GB"), "1 GB");

  await I18n.setLanguage("th");
  assert.equal(I18n.t("已归档会话 (3)"), "แชทที่จัดเก็บ (3)");
  assert.equal(I18n.t("需要确认规格 (1 个问题)"), "ต้องยืนยันรายละเอียด (1 คำถาม)");
  assert.equal(I18n.t("1 次协作"), "1 การโต้ตอบ");
  assert.equal(I18n.t("1 次协作交流"), "1 การโต้ตอบ");
  assert.equal(I18n.t("12/20 过期"), "หมดอายุ 12/20");
  assert.equal(I18n.t("20 MB"), "20 MB");
  assert.equal(I18n.t("1 GB"), "1 GB");

  // Round-4 it/pl singular rules, expiry future-tense, archived plural, and MB/GB unit parity
  await I18n.setLanguage("it");
  assert.equal(I18n.t("已归档会话 (3)"), "Chat archiviate (3)");
  assert.equal(I18n.t("需要确认规格 (1 个问题)"), "Chiarimento richiesto (1 domanda)");
  assert.equal(I18n.t("1 次协作"), "1 interazione");
  assert.equal(I18n.t("1 次协作交流"), "1 interazione");
  assert.equal(I18n.t("12/20 过期"), "Scade il 12/20");
  assert.equal(I18n.t("20 MB"), "20 MB");
  assert.equal(I18n.t("1 GB"), "1 GB");
  assert.equal(I18n.t("仅方案管理员"), "Admin piano");
  assert.equal(I18n.t("蜂巢总控"), "Centro Swarm");

  await I18n.setLanguage("pl");
  assert.equal(I18n.t("已归档会话 (3)"), "Archiwalne czaty (3)");
  assert.equal(I18n.t("需要确认规格 (1 个问题)"), "Doprecyzowanie (1 pytanie)");
  assert.equal(I18n.t("1 次协作"), "1 interakcja");
  assert.equal(I18n.t("1 次协作交流"), "1 interakcja");
  assert.equal(I18n.t("12/20 过期"), "Wygasa 12/20");
  assert.equal(I18n.t("20 MB"), "20 MB");
  assert.equal(I18n.t("1 GB"), "1 GB");
  assert.equal(I18n.t("仅方案管理员"), "Tylko admin");
  assert.equal(I18n.t("蜂巢总控"), "Centrum Swarm");

  // Round-5 ar (Arabic) rules, expiry future-tense, archived plural, and MB/GB unit parity
  await I18n.setLanguage("ar");
  assert.equal(I18n.t("已归档会话 (3)"), "محادثات مؤرشفة (3)");
  assert.equal(I18n.t("需要确认规格 (1 个问题)"), "يلزم التوضيح (1 سؤال)");
  assert.equal(I18n.t("1 次协作"), "1 تفاعل");
  assert.equal(I18n.t("1 次协作交流"), "1 تفاعل");
  assert.equal(I18n.t("12/20 过期"), "تنتهي في 12/20");
  assert.equal(I18n.t("20 MB"), "20 MB");
  assert.equal(I18n.t("1 GB"), "1 GB");
  assert.equal(I18n.t("仅方案管理员"), "مشرف الخطة فقط");
  assert.equal(I18n.t("蜂巢总控"), "مركز Swarm");

  // Round-6 uk (Ukrainian), he (Hebrew RTL), and ms (Malay) rules, expiry future-tense, archived plural, and MB/GB unit parity
  await I18n.setLanguage("uk");
  assert.equal(I18n.t("已归档会话 (3)"), "Архівні чати (3)");
  assert.equal(I18n.t("需要确认规格 (1 个问题)"), "Потрібне уточнення (1 питання)");
  assert.equal(I18n.t("1 次协作"), "1 взаємодія");
  assert.equal(I18n.t("1 次协作交流"), "1 взаємодія");
  assert.equal(I18n.t("12/20 过期"), "До 12/20");
  assert.equal(I18n.t("20 MB"), "20 МБ");
  assert.equal(I18n.t("1 GB"), "1 ГБ");
  assert.equal(I18n.t("仅方案管理员"), "Лише адмін");
  assert.equal(I18n.t("蜂巢总控"), "Центр Swarm");

  await I18n.setLanguage("he");
  assert.equal(I18n.t("已归档会话 (3)"), "שיחות בארכיון (3)");
  assert.equal(I18n.t("需要确认规格 (1 个问题)"), "נדרשת הבהרה (שאלה 1)");
  assert.equal(I18n.t("1 次协作"), "אינטראקציה 1");
  assert.equal(I18n.t("1 次协作交流"), "אינטראקציה 1");
  assert.equal(I18n.t("12/20 过期"), "פג ב-12/20");
  assert.equal(I18n.t("20 MB"), "20 MB");
  assert.equal(I18n.t("1 GB"), "1 GB");
  assert.equal(I18n.t("仅方案管理员"), "מנהל תוכנית בלבד");
  assert.equal(I18n.t("蜂巢总控"), "מרכז Swarm");

  await I18n.setLanguage("ms");
  assert.equal(I18n.t("已归档会话 (3)"), "Sembang Diarkibkan (3)");
  assert.equal(I18n.t("需要确认规格 (1 个问题)"), "Penjelasan diperlukan (1 soalan)");
  assert.equal(I18n.t("1 次协作"), "1 interaksi");
  assert.equal(I18n.t("1 次协作交流"), "1 interaksi");
  assert.equal(I18n.t("12/20 过期"), "Tamat 12/20");
  assert.equal(I18n.t("20 MB"), "20 MB");
  assert.equal(I18n.t("1 GB"), "1 GB");
  assert.equal(I18n.t("仅方案管理员"), "Pentadbir Pelan Sahaja");
  assert.equal(I18n.t("蜂巢总控"), "Pusat Swarm");

  // Post-compact rehydration scope picker keys must resolve inside pack.dict across locales
  await I18n.setLanguage("en");
  assert.equal(I18n.t("生效范围"), "Project Scope");
  assert.equal(I18n.t("全部项目"), "All Projects");
  assert.equal(I18n.t("仅选中项目"), "Selected Only");
  assert.equal(I18n.t("排除选中项目"), "Exclude Selected");
  assert.equal(I18n.t("重试加载"), "Retry");

  await I18n.setLanguage("ja");
  assert.equal(I18n.t("生效范围"), "対象範囲");
  assert.equal(I18n.t("仅选中项目"), "選択したプロジェクトのみ");

  await I18n.setLanguage("de");
  assert.equal(I18n.t("生效范围"), "Projektbereich");
  assert.equal(I18n.t("排除选中项目"), "Ausgewählte ausschließen");

  // Read-only lifecycle hooks viewer keys must resolve inside pack.dict across locales
  await I18n.setLanguage("en");
  assert.equal(I18n.t("生命周期 Hooks"), "Lifecycle Hooks");
  assert.equal(I18n.t("查看与启停"), "Inspect & toggle");
  assert.equal(I18n.t("工作区筛选"), "Workspace Filter");
  assert.equal(I18n.t("仅全局"), "Global Only");
  assert.equal(I18n.t("扫描告警"), "Warnings");

  await I18n.setLanguage("ja");
  assert.equal(I18n.t("生命周期 Hooks"), "ライフサイクル Hooks");
  assert.equal(I18n.t("扫描告警"), "スキャン警告");

  await I18n.setLanguage("de");
  assert.equal(I18n.t("生命周期 Hooks"), "Lifecycle-Hooks");
  assert.equal(I18n.t("仅全局"), "Nur global");

  // 14-language visual polish & newly added runtime string/rule regressions
  await I18n.setLanguage("fr");
  assert.equal(I18n.t("命令运行中"), "Cmd en cours");
  assert.equal(I18n.t("定时"), "Plannings");
  assert.equal(I18n.t("图片上传失败"), "Échec de l'envoi de l'image");
  assert.equal(I18n.t("来自 MacBook 的草稿更新"), "Brouillon mis à jour depuis MacBook");
  assert.equal(I18n.t("直接下载原文件 (25 MB)"), "Télécharger le fichier d'origine (25 Mo)");
  assert.match(I18n.t("文件大小（25 MB）超过当前在线预览上限（20 MB），已禁止在线预览，请直接下载查看。"), /25 Mo.*20 Mo/);

  await I18n.setLanguage("ru");
  assert.equal(I18n.t("命令运行中"), "Команда");
  assert.equal(I18n.t("查看与启停"), "Управление");
  assert.equal(I18n.t("工作区技能"), "Проект");
  assert.equal(I18n.t("直接下载原文件 (25 MB)"), "Скачать оригинал (25 МБ)");

  await I18n.setLanguage("de");
  assert.equal(I18n.t("确认执行 (Proceed)"), "Fortfahren");
  assert.equal(I18n.t("命令运行中"), "Befehl läuft");

  await I18n.setLanguage("id");
  assert.equal(I18n.t("命令运行中"), "Perintah aktif");
  assert.equal(I18n.t("：确保"), ": Pastikan koneksi persisten (HTTP/2, gRPC) ke ");

  await I18n.setLanguage("th");
  assert.equal(I18n.t("界面语言"), "ภาษา");
  assert.equal(I18n.t("Linux 网关"), "เกตเวย์ Linux");
  assert.equal(I18n.t("命令运行中"), "กำลังรันคำสั่ง");

  await I18n.setLanguage("it");
  assert.equal(I18n.t("界面语言"), "Lingua");
  assert.equal(I18n.t("命令运行中"), "Cmd in corso");
  assert.equal(I18n.t("定时"), "Pianifica");
  assert.equal(I18n.t("确认执行 (Proceed)"), "Procedi");
  assert.equal(I18n.t("查看与启停"), "Gestisci");
  assert.equal(I18n.t("Agent 权限模式"), "Permessi agente");
  assert.equal(I18n.t("Token 历史看板"), "Cronologia Token");
  assert.equal(I18n.t("下一步提示词建议"), "Suggerimento successivo");
  assert.equal(I18n.t("提示词建议通道"), "Motore suggerimenti");
  assert.equal(I18n.t("跟随翻译通道"), "Come traduzione");
  assert.equal(I18n.t("来自 MacBook 的草稿更新"), "Bozza aggiornata da MacBook");
  assert.equal(I18n.t("直接下载原文件 (25 MB)"), "Scarica file originale (25 MB)");

  await I18n.setLanguage("pl");
  assert.equal(I18n.t("界面语言"), "Język");
  assert.equal(I18n.t("命令运行中"), "Polecenie");
  assert.equal(I18n.t("定时"), "Plan");
  assert.equal(I18n.t("确认执行 (Proceed)"), "Kontynuuj");
  assert.equal(I18n.t("查看与启停"), "Zarządzaj");
  assert.equal(I18n.t("工作区技能"), "Projekt");
  assert.equal(I18n.t("Agent 权限模式"), "Uprawnienia agenta");
  assert.equal(I18n.t("Token 历史看板"), "Historia tokenów");
  assert.equal(I18n.t("发送测试推送"), "Wyślij test push");
  assert.equal(I18n.t("搜索会话或工作区..."), "Szukaj czatów i projektów…");
  assert.equal(I18n.t("智能自动 (沙箱)"), "Inteligentny auto (sandbox)");
  assert.equal(I18n.t("跟随网关默认"), "Domyślny (Gateway)");
  assert.equal(I18n.t("跟随翻译通道"), "Jak silnik tłumaczeń");
  assert.equal(I18n.t("来自 MacBook 的草稿更新"), "Aktualizacja szkicu z: MacBook");
  assert.equal(I18n.t("直接下载原文件 (25 MB)"), "Pobierz oryginalny plik (25 MB)");

  await I18n.setLanguage("ar");
  assert.equal(I18n.t("界面语言"), "اللغة");
  assert.equal(I18n.t("命令运行中"), "أمر قيد التشغيل");
  assert.equal(I18n.t("定时"), "المجدولة");
  assert.equal(I18n.t("确认执行 (Proceed)"), "متابعة");
  assert.equal(I18n.t("查看与启停"), "إدارة");
  assert.equal(I18n.t("工作区技能"), "مساحة العمل");
  assert.equal(I18n.t("Agent 权限模式"), "وضع أذونات الوكيل");
  assert.equal(I18n.t("Token 历史看板"), "لوحة سجل Token");
  assert.equal(I18n.t("发送测试推送"), "إرسال إشعار تجريبي");
  assert.equal(I18n.t("搜索会话或工作区..."), "البحث في المحادثات أو مساحات العمل...");
  assert.equal(I18n.t("智能自动 (沙箱)"), "تلقائي ذكي (معزول)");
  assert.equal(I18n.t("跟随网关默认"), "افتراضي Gateway");
  assert.equal(I18n.t("跟随翻译通道"), "اتباع محرك الترجمة");
  assert.equal(I18n.t("来自 MacBook 的草稿更新"), "تحديث مسودة من MacBook");
  assert.equal(I18n.t("直接下载原文件 (25 MB)"), "تنزيل الملف الأصلي (25 MB)");

  await I18n.setLanguage("uk");
  assert.equal(I18n.t("界面语言"), "Мова");
  assert.equal(I18n.t("命令运行中"), "Команда");
  assert.equal(I18n.t("定时"), "Розклад");
  assert.equal(I18n.t("确认执行 (Proceed)"), "Продовжити");
  assert.equal(I18n.t("查看与启停"), "Керування");
  assert.equal(I18n.t("工作区技能"), "Простір");
  assert.equal(I18n.t("Agent 权限模式"), "Права агента");
  assert.equal(I18n.t("Token 历史看板"), "Історія токенів");
  assert.equal(I18n.t("发送测试推送"), "Тестовий push");
  assert.equal(I18n.t("搜索会话或工作区..."), "Пошук чатів або просторів...");
  assert.equal(I18n.t("智能自动 (沙箱)"), "Розумне авто (пісочниця)");
  assert.equal(I18n.t("跟随网关默认"), "Типово (Gateway)");
  assert.equal(I18n.t("跟随翻译通道"), "Як перекладач");
  assert.equal(I18n.t("来自 MacBook 的草稿更新"), "Оновлення чернетки з MacBook");
  assert.equal(I18n.t("直接下载原文件 (25 MB)"), "Завантажити оригінал (25 МБ)");

  await I18n.setLanguage("he");
  assert.equal(I18n.t("界面语言"), "שפה");
  assert.equal(I18n.t("命令运行中"), "פקודה פועלת");
  assert.equal(I18n.t("定时"), "תזמונים");
  assert.equal(I18n.t("确认执行 (Proceed)"), "המשך");
  assert.equal(I18n.t("查看与启停"), "ניהול");
  assert.equal(I18n.t("工作区技能"), "סביבת עבודה");
  assert.equal(I18n.t("Agent 权限模式"), "מצב הרשאות סוכן");
  assert.equal(I18n.t("Token 历史看板"), "לוח היסטוריית Token");
  assert.equal(I18n.t("发送测试推送"), "שליחת התראת בדיקה");
  assert.equal(I18n.t("搜索会话或工作区..."), "חיפוש שיחות או סביבות עבודה...");
  assert.equal(I18n.t("智能自动 (沙箱)"), "אוטומטי חכם (ארגז חול)");
  assert.equal(I18n.t("跟随网关默认"), "ברירת מחדל של Gateway");
  assert.equal(I18n.t("跟随翻译通道"), "לפי מנוע התרגום");
  assert.equal(I18n.t("来自 MacBook 的草稿更新"), "עדכון טיוטה מ-MacBook");
  assert.equal(I18n.t("直接下载原文件 (25 MB)"), "הורדת קובץ מקורי (25 MB)");

  await I18n.setLanguage("ms");
  assert.equal(I18n.t("界面语言"), "Bahasa");
  assert.equal(I18n.t("命令运行中"), "Perintah aktif");
  assert.equal(I18n.t("定时"), "Jadual");
  assert.equal(I18n.t("确认执行 (Proceed)"), "Teruskan");
  assert.equal(I18n.t("查看与启停"), "Urus");
  assert.equal(I18n.t("工作区技能"), "Ruang Kerja");
  assert.equal(I18n.t("Agent 权限模式"), "Mod Kebenaran Ejen");
  assert.equal(I18n.t("Token 历史看板"), "Sejarah Token");
  assert.equal(I18n.t("发送测试推送"), "Hantar Push Ujian");
  assert.equal(I18n.t("搜索会话或工作区..."), "Cari sembang atau ruang kerja...");
  assert.equal(I18n.t("智能自动 (沙箱)"), "Auto Pintar (Kotak Pasir)");
  assert.equal(I18n.t("跟随网关默认"), "Lalai Gateway");
  assert.equal(I18n.t("跟随翻译通道"), "Ikut Enjin Terjemahan");
  assert.equal(I18n.t("来自 MacBook 的草稿更新"), "Kemaskini draf daripada MacBook");
  assert.equal(I18n.t("直接下载原文件 (25 MB)"), "Muat turun fail asal (25 MB)");

  // External push mute-app opt-in toggle strings resolve across locales
  await I18n.setLanguage("en");
  assert.equal(I18n.t("外部渠道启用时关闭 App 通知"), "Mute App Push When External Active");
  await I18n.setLanguage("ja");
  assert.equal(I18n.t("外部渠道启用时关闭 App 通知"), "外部チャネル有効時はアプリ通知を停止");
  await I18n.setLanguage("zh-Hant");
  assert.equal(I18n.t("外部渠道启用时关闭 App 通知"), "外部管道啟用時關閉 App 通知");

  // Regression guard: zero medical pill/capsule calques and zero forbidden reverse-proxy wording across packs
  const medicalCalques = {
    en: /\bcapsules?\b/i,
    ja: /(カプセル|ピル)/,
    ko: /캡슐/,
    tr: /\bkapsül\w*/i,
    "pt-BR": /\b(pílula|pílulas|cápsula|cápsulas)\b/i,
    de: /\b\w*-?Pill\b/i,
    it: /\b(pillol[ae]|capsul[ae])\b/i,
    pl: /\b(pigułk\w*|pigułek|kapsułk\w*|kapsułek)\b/i,
    ar: /(كبسول|حبة\s*دواء|أقراص)/,
    uk: /(капсул|таблетк|пігулк)/i,
    he: /(כמוס|גלול|קפסול|כדורי\s*תרופה)/,
    ms: /\b(kapsul|pil)\b/i,
  };
  for (const [lang, re] of Object.entries(medicalCalques)) {
    const pack = readPackJson(lang);
    for (const [k, v] of Object.entries(pack.dict)) {
      assert.equal(re.test(v), false, `Medical pill/capsule calque in ${lang}.json[${k}]: ${v}`);
    }
  }
  const ALL_FORBIDDEN_RE = /(反代|反向代理|封号|封號|reverse[\s-]*proxy|proxy\s*inverso|odwrotne\s*proxy|リバースプロキシ|بروكسي\s*عكسي|وكيل\s*عكسي|حظر\s*الحساب|تجميد\s*الحساب|حظر|зворотн(?:ій|ього|ім)\s*проксі|блокування\s*(?:акаунт|облікового\s*запису)|бан\s*акаунт|פרוקסי\s*הפוך|חסימת\s*חשבון|השעיית\s*חשבון|נעילת\s*חשבון|הרחקת\s*חשבון|proksi\s*(?:songsang|terbalik)|sekatan\s*akaun|akaun\s*(?:disekat|digantung|dibekukan)|penggantungan\s*akaun)/i;
  for (const lang of PACK_LANGS) {
    const pack = readPackJson(lang);
    for (const [k, v] of Object.entries(pack.dict)) {
      assert.equal(ALL_FORBIDDEN_RE.test(v), false, `Forbidden phrase in ${lang}.json[${k}]: ${v}`);
    }
  }
});

test("i18n partitions CJK vs non-CJK rules, caches translations in a 2048-entry LRU, and skips redundant TreeWalker ancestor scans", async () => {
  const env = loadI18nInBrowserSandbox({ navigatorLanguages: ["en-US"] });
  await env.I18n.ready();
  let cjkTests = 0;
  let nonCjkTests = 0;

  const spyCjkRe = new RegExp("^测试任务\\s*(\\d+)$");
  const origCjkTest = spyCjkRe.test.bind(spyCjkRe);
  spyCjkRe.test = (s) => {
    cjkTests++;
    return origCjkTest(s);
  };

  const spyNonCjkRe = new RegExp("^(\\d+)\\s*MB$");
  const origNonCjkTest = spyNonCjkRe.test.bind(spyNonCjkRe);
  spyNonCjkRe.test = (s) => {
    nonCjkTests++;
    return origNonCjkTest(s);
  };

  env.I18n.registerPack("en", {
    dict: { "发送": "Send", "Chat": "Chat" },
    rules: [
      [spyCjkRe, "Test Task $1"],
      [spyNonCjkRe, "$1 MiB"],
    ],
  });

  // 1. Non-CJK strings bypass CJK-anchored regex rules completely while still matching non-CJK rules
  assert.equal(env.I18n.t("src/main.go:42"), "src/main.go:42");
  assert.equal(env.I18n.t("hello world"), "hello world");
  assert.equal(env.I18n.t("64 MB"), "64 MiB");
  assert.equal(cjkTests, 0, "non-CJK inputs must never execute CJK-anchored regex rules");
  assert.equal(nonCjkTests, 3, "non-CJK rules should run once per unique non-CJK miss");

  // 2. LRU cache serves repeat lookups with 0 regex calls
  assert.equal(env.I18n.t("64 MB"), "64 MiB");
  assert.equal(env.I18n.t("src/main.go:42"), "src/main.go:42");
  assert.equal(nonCjkTests, 3, "cached non-CJK lookups must not re-run regex rules");

  assert.equal(env.I18n.t("测试任务 7"), "Test Task 7");
  assert.equal(cjkTests, 1);
  for (let i = 0; i < 10; i++) {
    assert.equal(env.I18n.t("测试任务 7"), "Test Task 7");
  }
  assert.equal(cjkTests, 1, "repeated CJK lookup must hit LRU cache");

  // 3. Bounded 2048-entry LRU evicts oldest entries while retaining hot entries
  for (let i = 0; i < 2100; i++) {
    env.I18n.t(`unique-ascii-token-${i}`);
  }
  const beforeHot = nonCjkTests;
  env.I18n.t("unique-ascii-token-2099");
  assert.equal(nonCjkTests, beforeHot, "most-recent entry must stay cached");
  env.I18n.t("unique-ascii-token-0");
  assert.equal(nonCjkTests, beforeHot + 1, "oldest entry beyond 2048 cap must have been evicted");

  // 4. registerPack() clears LRU cache immediately
  env.I18n.registerPack("en", {
    dict: { "发送": "Dispatch" },
    rules: [[spyCjkRe, "Task #$1"]],
  });
  assert.equal(env.I18n.t("发送"), "Dispatch");
  assert.equal(env.I18n.t("测试任务 7"), "Task #7");

  // 5. TreeWalker loop skips redundant isInsideSkippedSubtree ancestor climbs
  const i18nSrc = fs.readFileSync(path.join(__dirname, "js", "i18n.js"), "utf8");
  assert.match(i18nSrc, /translateTextNode\(node,\s*isSourceLang,\s*true\)/);
  assert.match(i18nSrc, /translateElementAttrs\(node,\s*isSourceLang,\s*true\)/);
});

test("fork/alias dynamic rules, context-overflow notice, and .monospaced explicit data-i18n-placeholder work across locales", async () => {
  const env = loadI18nInBrowserSandbox({ navigatorLanguages: ["en-US"] });
  const { I18n } = env;
  await I18n.ready();

  // 1. Newly added dynamic rules & context-overflow key across representative locales
  assert.equal(I18n.t("分叉自「API Redesign」第 4 轮"), 'Forked from "API Redesign" · Turn 4');
  assert.equal(I18n.t("分叉自「API Redesign」"), 'Forked from "API Redesign"');
  assert.equal(I18n.t("分叉自主会话第 2 轮"), "Forked from main session · Turn 2");
  assert.equal(I18n.t("为「antigravity-mobile」设置备注"), 'Set Alias for "antigravity-mobile"');
  assert.notEqual(
    I18n.t("当前会话历史累计已达模型物理窗口上限，无法继续接收新的上下文。建议立即压缩或新开对话。"),
    "当前会话历史累计已达模型物理窗口上限，无法继续接收新的上下文。建议立即压缩或新开对话。"
  );

  for (const [lang, forkExp, aliasExp] of [
    ["zh-Hant", "分岔自「API Redesign」第 4 輪", "為「antigravity-mobile」設定備註"],
    ["ja", "「API Redesign」ターン 4 からフォーク", "「antigravity-mobile」に別名を設定"],
    ["de", 'Abgezweigt von "API Redesign" · Runde 4', 'Alias für "antigravity-mobile" festlegen'],
    ["fr", 'Bifurqué depuis "API Redesign" · Tour 4', 'Définir un alias pour "antigravity-mobile"'],
    ["ru", "Ответвлено от «API Redesign» · Ход 4", "Задать заметку для «antigravity-mobile»"],
    ["th", 'แยกจาก "API Redesign" · รอบที่ 4', 'ตั้งชื่อเรียกให้ "antigravity-mobile"'],
    ["vi", 'Rẽ nhánh từ "API Redesign" · Lượt 4', 'Đặt bí danh cho "antigravity-mobile"'],
    ["it", 'Diramato da "API Redesign" · Turno 4', 'Imposta alias per "antigravity-mobile"'],
    ["pl", 'Rozgałęziono z "API Redesign" · Tura 4', 'Ustaw alias dla "antigravity-mobile"'],
    ["ar", 'متفرع من "API Redesign" · الجولة 4', 'تعيين اسم مستعار لـ "antigravity-mobile"'],
    ["uk", "Відгалужено від «API Redesign» · Хід 4", "Задати примітку для «antigravity-mobile»"],
    ["he", 'פוצל מ-"API Redesign" · סבב 4', 'הגדרת כינוי עבור "antigravity-mobile"'],
    ["ms", 'Dicabang daripada "API Redesign" · Giliran 4', 'Tetapkan alias untuk "antigravity-mobile"'],
  ]) {
    await I18n.setLanguage(lang);
    assert.equal(I18n.t("分叉自「API Redesign」第 4 轮"), forkExp, `${lang} fork rule mismatch`);
    assert.equal(I18n.t("为「antigravity-mobile」设置备注"), aliasExp, `${lang} alias rule mismatch`);
    assert.notEqual(
      I18n.t("当前会话历史累计已达模型物理窗口上限，无法继续接收新的上下文。建议立即压缩或新开对话。"),
      "当前会话历史累计已达模型物理窗口上限，无法继续接收新的上下文。建议立即压缩或新开对话。",
      `${lang} context-overflow message must be translated`
    );
  }

  // 2. Explicit data-i18n-placeholder on .monospaced <input> must translate (not blocked by .monospaced in SKIP_SELECTOR),
  //    while data-i18n-skip still blocks translation.
  await I18n.setLanguage("fr");
  const makeInput = (attrs, isMonospaced = true) => {
    const map = new Map(Object.entries(attrs));
    return {
      nodeType: 1,
      tagName: "INPUT",
      placeholder: map.get("placeholder") || "",
      parentElement: null,
      matches: (sel) => isMonospaced && sel.includes(".monospaced"),
      hasAttribute: (k) => map.has(k),
      getAttribute: (k) => (map.has(k) ? map.get(k) : null),
      setAttribute: (k, v) => {
        map.set(k, String(v));
        if (k === "placeholder") attrs.placeholder = String(v);
      },
    };
  };
  const iconInput = makeInput({
    "data-i18n-placeholder": "可选，留空默认使用内置 4 色状态图标",
    placeholder: "可选，留空默认使用内置 4 色状态图标",
  });
  const skippedInput = makeInput({
    "data-i18n-placeholder": "可选，留空默认使用内置 4 色状态图标",
    "data-i18n-skip": "1",
    placeholder: "可选，留空默认使用内置 4 色状态图标",
  });
  const fakeRoot = {
    nodeType: 1,
    tagName: "DIV",
    parentElement: null,
    matches: () => false,
    hasAttribute: () => false,
    getAttribute: () => null,
    querySelectorAll: () => [iconInput, skippedInput],
  };
  I18n.translateDOM(fakeRoot, true);
  assert.notEqual(iconInput.placeholder, "可选，留空默认使用内置 4 色状态图标", ".monospaced input with explicit data-i18n-placeholder must translate");
  assert.equal(/[\u4e00-\u9fff]/.test(iconInput.placeholder), false, "translated fr placeholder must not leak CJK");
  assert.equal(skippedInput.placeholder, "可选，留空默认使用内置 4 色状态图标", "data-i18n-skip must still block explicit data-i18n-placeholder");

  // 3. Plan A dual-track external push copy & softened non-zh-CN TUN troubleshooting copy across all 13 packs
  const intlEmptyKey = "支持 Telegram、Discord、Slack 与通用 Webhook，配置以 0600 权限保存于本机网关";
  const intlSubKey = "支持 Telegram、Discord、Slack 与 Webhook";
  const domesticMentionRe = /(Bark|Feishu|Lark|DingTalk|飞书|飛書|钉钉|釘釘)/i;
  for (const lang of PACK_LANGS) {
    const pack = readPackJson(lang);
    const emptyVal = pack.dict[intlEmptyKey];
    const subVal = pack.dict[intlSubKey];
    assert.equal(typeof emptyVal, "string", `${lang}.json missing ${intlEmptyKey}`);
    assert.equal(typeof subVal, "string", `${lang}.json missing ${intlSubKey}`);
    for (const providerName of ["Telegram", "Discord", "Slack", "Webhook"]) {
      assert.ok(emptyVal.includes(providerName), `${lang}.json empty push desc must mention ${providerName}`);
      assert.ok(subVal.includes(providerName), `${lang}.json push subtitle must mention ${providerName}`);
    }
    assert.equal(domesticMentionRe.test(emptyVal), false, `${lang}.json empty push desc must not mention domestic providers: ${emptyVal}`);
    assert.equal(domesticMentionRe.test(subVal), false, `${lang}.json push subtitle must not mention domestic providers: ${subVal}`);
    for (const [k, v] of Object.entries(pack.dict)) {
      assert.equal(/\bTUN\b/.test(v), false, `${lang}.json[${k}] must not require TUN mode in non-zh-CN locale: ${v}`);
    }
  }
  const htmlSource = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  assert.ok(htmlSource.includes("使用代理时请开启 TUN 模式"), "zh-CN index.html troubleshooting tip must stay intact");

  // 4. Zero-LTR-regression Arabic RTL & Bidi technical isolation CSS contract
  const cssSource = readBundledAsset(path.join(__dirname, "style.css"));
  const rtlSectionIdx = cssSource.indexOf("Arabic RTL Layout Mirroring & Mandatory Bidi Technical Isolation");
  assert.ok(rtlSectionIdx > 0, "web/style.css must include scoped Arabic RTL section");
  const rtlTail = cssSource.slice(rtlSectionIdx);
  for (const requiredSel of [
    'html[dir="rtl"] pre',
    'html[dir="rtl"] code',
    'html[dir="rtl"] .diff-view',
    'html[dir="rtl"] .p3-terminal-pre',
    'html[dir="rtl"] .quota-status-capsule',
    'html[dir="rtl"] .slash-item-name',
    'html[dir="rtl"] #input-pairing-code',
    'html[dir="rtl"] .model-switch-text',
    'html[dir="rtl"] .settings-select',
    'html[dir="rtl"] .swarm-msg-agent',
    'html[dir="rtl"] .swarm-msg-arrow',
    'html[dir="rtl"] .settings-sub-back-btn svg',
    'html[dir="rtl"] .focus-tool-chevron',
    'html[dir="rtl"] .wf-switch-slider::before',
    'html[dir="rtl"] .quota-banked-reset-stub::before',
    'html[dir="rtl"] #global-tasks-bar',
    'html[dir="rtl"] #settings-search-input',
    'html[dir="rtl"][lang="he"]',
    'html[dir="rtl"] .interaction-target-box',
    'html[dir="rtl"] .interaction-option-badge',
    'html[dir="rtl"] .token-14d-bars',
    'html[dir="rtl"] .desktop-thinking-body',
    'html[dir="rtl"] .swarm-msg-text p',
    'html[dir="rtl"] .ios-navbar.has-activity-hub .nav-inline-title .subtitle-text',
  ]) {
    assert.ok(rtlTail.includes(requiredSel), `RTL CSS missing mandatory selector: ${requiredSel}`);
  }
  assert.ok(!rtlTail.includes("box-shadow: 6px 0 28px"), "RTL #view-chat must not bleed offscreen shadow in light mode");
  assert.ok(!rtlTail.includes(".mp-arrow"), "Unicode › .mp-arrow must not be double-mirrored with scaleX(-1)");
  assert.ok(!rtlTail.includes(".btw-inline-card-arrow"), "Unicode › .btw-inline-card-arrow must not be double-mirrored with scaleX(-1)");
  assert.match(rtlTail, /direction:\s*ltr;\s*unicode-bidi:\s*isolate;\s*text-align:\s*left;/);
  const swarmSrc = fs.readFileSync(path.join(__dirname, "js", "swarm.js"), "utf8");
  assert.ok(!swarmSrc.includes('">动态:'), "swarm.js must not leak raw Chinese 动态: label in member cards");
  assert.ok(swarmSrc.includes("const phaseText = swarmBrief.phase ? tr(swarmBrief.phase)"), "swarm.js must translate swarmBrief.phase before joining title");
  const navSrc = readBundledAsset(path.join(__dirname, "js", "nav.js"));
  assert.ok(navSrc.includes('<bdi dir="ltr">${escapeHtml(m[1])}</bdi>'), "nav.js launchpad must Bidi-isolate leading /command prefixes");

  // 5. Built-in Workflow Templates canonical localization (Issue #182) & Voice-call bubble duration rules
  const wfSrc = fs.readFileSync(path.join(__dirname, "js", "workflows.js"), "utf8");
  assert.ok(wfSrc.includes("function localizeWorkflowTemplateField("), "workflows.js must expose localizeWorkflowTemplateField");
  assert.ok(wfSrc.includes("function canonicalizeWorkflowTemplateForSave("), "workflows.js must expose canonicalizeWorkflowTemplateForSave");
  const chatSrc = readBundledAsset(path.join(__dirname, "js", "chat.js"));
  assert.ok(chatSrc.includes("function formatWebVoiceDuration("), "chat.js must localize voice-call durations via formatWebVoiceDuration");
  assert.ok(chatSrc.includes('tr("通话摘要")'), "chat.js voice bubble must translate 通话摘要 inside data-i18n-skip");

  const ruEnv = loadI18nInBrowserSandbox({ navigatorLanguages: ["ru-RU"] });
  await ruEnv.I18n.ready();
  for (const key of [
    "并发代码审查",
    "并行启动安全、性能、类型规范多角度 Sub-Agents 进行深度审计",
    "并发单测与故障修复",
    "并行运行各模块单元测试，定位失败用例并尝试由子代理生成补丁",
    "多维度综合调研",
    "分派多个子代理从技术实现、竞品方案、生产实践分头研究并归纳",
    "自定义动态工作流",
    "自由描述任务，让 Agent 依据依赖自主规划 parallel / pipeline 阶段",
    "语音通话中",
    "语音通话",
    "语音交互",
    "通话摘要",
    "正在生成通话摘要…",
    "我",
    "用户",
    "智能体",
  ]) {
    const val = ruEnv.I18n.t(key);
    assert.notEqual(val, key, `ru pack must translate ${key}`);
    assert.equal(/[\u4e00-\u9fff]/.test(val), false, `ru translation must not leak CJK for ${key}: ${val}`);
  }
  assert.equal(/[\u4e00-\u9fff]/.test(ruEnv.I18n.t("2分15秒")), false, "ru duration rule must translate 2分15秒");
  assert.equal(/[\u4e00-\u9fff]/.test(ruEnv.I18n.t("45秒")), false, "ru duration rule must translate 45秒");
  assert.equal(/[\u4e00-\u9fff]/.test(ruEnv.I18n.t("1小时2分")), false, "ru duration rule must translate 1小时2分");

  // 6. Localized attachment block header (Issue #182 voice follow-up) & remaining Web JS i18n fixes
  const attHeaderKey = "📎 附件（已上传到本机，可直接读取）：";
  const ruAttHeader = ruEnv.I18n.t(attHeaderKey);
  assert.notEqual(ruAttHeader, attHeaderKey, "ru pack must translate attachment header");
  assert.equal(/[\u4e00-\u9fff]/.test(ruAttHeader), false, `ru attachment header must not leak CJK: ${ruAttHeader}`);

  for (const loc of ["en", "ja", "ko", "vi", "ru", "ar", "he", "de", "fr", "es", "pt-BR"]) {
    const env = loadI18nInBrowserSandbox({ navigatorLanguages: [loc] });
    await env.I18n.ready();
    const translated = env.I18n.t(attHeaderKey);
    assert.notEqual(translated, attHeaderKey, `${loc} pack must translate attachment header`);
    if (loc !== "ja") {
      assert.equal(/[\u4e00-\u9fff]/.test(translated), false, `${loc} attachment header must not leak CJK: ${translated}`);
    }
    const hm = env.I18n.t("2小时15分");
    assert.notEqual(hm, "2小时15分", `${loc} pack must translate 小时/分 duration rule`);
    if (loc !== "ja") {
      assert.equal(/[\u4e00-\u9fff]/.test(hm), false, `${loc} 小时/分 duration must not leak CJK: ${hm}`);
    }
  }

  const wechatArchiveSrc = fs.readFileSync(path.join(__dirname, "js", "wechat_archive.js"), "utf8");
  assert.ok(wechatArchiveSrc.includes("function findLastAttachmentHeaderRange("), "wechat_archive.js must parse multi-locale attachment headers");
  assert.ok(wechatArchiveSrc.includes("function findFirstAttachmentHeaderRange("), "wechat_archive.js must export findFirstAttachmentHeaderRange for queue merging");
  assert.ok(wechatArchiveSrc.includes('rawSize === "已上传" && typeof t === "function" ? t("已上传") : rawSize'), "wechat_archive.js must localize 已上传 size fallback");
  assert.ok(wechatArchiveSrc.includes('toast.textContent = typeof t === "function" ? t(msg) : msg;'), "wechat_archive.js showMiniToast must translate toast messages");
  assert.ok(chatSrc.includes("getLocalizedAttachmentHeader()"), "chat.js merged queue dispatch must emit localized attachment header");
  assert.ok(chatSrc.includes("findFirstAttachmentHeaderRange(rawText)"), "chat.js merged queue dispatch must split multi-locale attachment headers");
  const subagentsSrc = fs.readFileSync(path.join(__dirname, "js", "subagents.js"), "utf8");
  assert.ok(subagentsSrc.includes('tr("关停子代理失败：")'), "subagents.js must localize kill error prefix");
  const phase3Src = readBundledAsset(path.join(__dirname, "js", "phase3.js"));
  assert.ok(phase3Src.includes('trNarr("🔊 正在播报…")'), "phase3.js narration bar must localize speaking label");
  assert.ok(phase3Src.includes('t("🔊 正在合成语音…")'), "phase3.js narration bar must localize synthesizing label");
});

test("Web PWA i18n QA regression: missing error toasts, workflows aria-labels, and non-CJK punctuation hygiene across all 19 packs", async () => {
  const missingKeys = [
    "断开 SSH 连接失败",
    "跳过操作失败",
    "添加白名单失败",
    "发送终端输入失败",
  ];
  for (const lang of PACK_LANGS) {
    const pack = readPackJson(lang);
    for (const key of missingKeys) {
      const val = pack.dict[key];
      assert.equal(typeof val, "string", `${lang}.json must define ${key}`);
      assert.notEqual(val.trim(), "", `${lang}.json[${key}] must not be empty`);
      if (lang !== "zh-Hant" && lang !== "ja") {
        assert.equal(/[\u4e00-\u9fff]/.test(val), false, `${lang}.json[${key}] must not leak CJK: ${val}`);
      }
    }
  }

  // Verify Korean pack no longer leaks CJK corner brackets in Gemini API key hint
  const koPack = readPackJson("ko");
  assert.equal(/[「」]/.test(koPack.dict["前往「设置 → Gemini API 密钥」检查或重新填写个人密钥"] || ""), false);

  // Verify workflows.js translates dynamic aria-label attributes on header buttons
  const wfSrc = fs.readFileSync(path.join(__dirname, "js", "workflows.js"), "utf8");
  assert.ok(wfSrc.includes('leftBtn.setAttribute("aria-label", tr("返回"))'), "workflows.js must translate back aria-label");
  assert.ok(wfSrc.includes('rightBtn.setAttribute("aria-label", tr("保存"))'), "workflows.js must translate save aria-label");
  assert.ok(wfSrc.includes('rightBtn.setAttribute("aria-label", tr("新增 Workflow 模板"))'), "workflows.js must translate add workflow aria-label");

  // Verify core.js avoids fullwidth CJK parentheses in non-CJK compat banner and translates media fallbacks
  const coreSrc = fs.readFileSync(path.join(__dirname, "js", "core.js"), "utf8");
  assert.ok(coreSrc.includes('isCjk ? `（${gatewayCompat.version}）` : ` (${gatewayCompat.version})`'), "core.js compat banner must use ASCII parens for non-CJK locales");
  assert.ok(coreSrc.includes('t("图片")'), "core.js image preview alt fallback must be localized");

  // Verify nav/03 avoids CJK corner brackets around /btw parent title for non-CJK locales
  const navSrc = readBundledAsset(path.join(__dirname, "js", "nav.js"));
  assert.ok(navSrc.includes("isCjkQuoteLocale"), "nav.js must localize /btw parent quotes for non-CJK locales");

  // Commit 3 RTL, i18n, and version formatting guards
  const esPack = readPackJson("es");
  assert.equal(esPack.dict["桌面端:"], "Escritorio:", "es.json 桌面端: must match Escritorio:");
  assert.ok(navSrc.includes('data-i18n="独立对话"'), "nav.js standalone folder header must remain translatable");
  assert.ok(!navSrc.includes('conv-pin-icon" title=' ) || navSrc.includes('conv-pin-icon') && !navSrc.includes('margin-right: 4px; flex-shrink: 0;"><path d="M16 12V4'), "conv-pin-icon must use logical margin-inline-end");
  const rtlCss = readBundledAsset(path.join(__dirname, "style.css"));
  for (const sel of [
    'html[dir="rtl"] .katex',
    'html[dir="rtl"] .math-display-block',
    'html[dir="rtl"] .project-card-chevron',
    'html[dir="rtl"] .step-plan-chip-chevron',
    'html[dir="rtl"] .conv-pr-pill',
    'html[dir="rtl"] .conv-rc-host-pill',
    'html[dir="rtl"] .quota-vault-coin-stamp',
    'html[dir="rtl"] .wf-swipe-actions',
  ]) {
    assert.ok(rtlCss.includes(sel), `style.css must include RTL rule ${sel}`);
  }
  const phase4Src = fs.readFileSync(path.join(__dirname, "js", "phase4.js"), "utf8");
  assert.ok(phase4Src.includes('String(v).replace(/^v/i, "")'), "phase4.js host updates must strip leading v before formatting version");
});

test("post-v1.3.7 20-language localization, Guest Share RTL/i18n, Token Poster canvas RTL/plurals, and linguistic fixes", () => {
  const shareHtml = fs.readFileSync(path.join(__dirname, "share.html"), "utf8");
  const indexHtml = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const shareGuestSrc = fs.readFileSync(path.join(__dirname, "js", "share_guest.js"), "utf8");
  const guestHostSrc = fs.readFileSync(path.join(__dirname, "js", "guest_share_host.js"), "utf8");
  const shareCardSrc = fs.readFileSync(path.join(__dirname, "js", "shared", "share_card.js"), "utf8");
  const rtlCss = readBundledAsset(path.join(__dirname, "style.css"));

  // 1. share.html loads boot.js & i18n.js matching index.html versions and uses logical CSS for RTL
  const indexBootVer = (indexHtml.match(/\/js\/boot\.js\?v=(\d+)/) || [])[1];
  const indexI18nVer = (indexHtml.match(/\/js\/i18n\.js\?v=(\d+)/) || [])[1];
  assert.ok(shareHtml.includes(`/js/boot.js?v=${indexBootVer}`), "share.html must load matching boot.js version");
  assert.ok(shareHtml.includes(`/js/i18n.js?v=${indexI18nVer}`), "share.html must load matching i18n.js version");
  assert.ok(shareHtml.includes("border-start-end-radius: 6px;"), "share.html user bubble must use logical border-start-end-radius");
  assert.ok(shareHtml.includes("border-start-start-radius: 6px;"), "share.html agent bubble must use logical border-start-start-radius");
  assert.ok(shareHtml.includes('html[dir="rtl"]'), "share.html must include RTL font & line-height rules");
  assert.equal(/border-top-(?:left|right)-radius/.test(shareHtml), false, "share.html must not use physical bubble corner radius");

  // 2. share_guest.js awaits I18n.ready() and translates dynamic UI strings
  assert.ok(shareGuestSrc.includes("window.I18n.ready"), "share_guest.js must await I18n.ready()");
  assert.ok(shareGuestSrc.includes('tr("Turbo 协作")'), "share_guest.js must localize Turbo 协作");
  assert.ok(shareGuestSrc.includes('tr("审批协作")'), "share_guest.js must localize 审批协作");
  assert.ok(shareGuestSrc.includes('tr("已撤销")'), "share_guest.js must localize 已撤销");

  // 3. guest_share_host.js fixes Turbo/Auto concatenation, navbar offset, languagechange listener, inline perm menu trigger
  assert.ok(guestHostSrc.includes('"⚡ " + tr("Turbo 协作")'), "guest_share_host.js must not concatenate Turbo without space");
  assert.ok(guestHostSrc.includes('var(--navbar-height'), "guest_share_host.js share bar must offset below navbar");
  assert.ok(guestHostSrc.includes('mgy:languagechange'), "guest_share_host.js must re-render share bar on language switch");
  assert.ok(guestHostSrc.includes('mgy-share-seg-caret'), "guest_share_host.js must show caret affordance on active collaborate pill");
  assert.ok(guestHostSrc.includes('"below-left"'), "guest_share_host.js must anchor inline permission menu below-left");

  // 4. share_card.js handles Hebrew plural, Arabic tanwin before alef, and RTL ctx.direction
  assert.ok(shareCardSrc.includes("hebrewPlural"), "share_card.js must handle Hebrew dual/plural active days");
  assert.ok(shareCardSrc.includes("يومًا"), "share_card.js must use standard Arabic tanwin before alef (يومًا)");
  assert.ok(shareCardSrc.includes('ctx.direction = isRTL'), "share_card.js must set ctx.direction for RTL canvas text");

  // 5. All Guest Share Host & Guest keys exist across all 19 packs with zero CJK leaks
  const requiredGuestShareKeys = [
    "从此分享",
    "从此处分享对话",
    "仅对外展示第 %d 轮及后续内容",
    "30 分钟",
    "1 小时",
    "2 小时 · 默认",
    "6 小时",
    "本会话工具与终端操作将强制推到你的 App 确认；分享期间可点击顶部「审批协作」调整权限，或切「仅围观」「撤销」。",
    "审批协作",
    "Turbo 协作",
    "Auto 协作",
    "仅围观",
    "围观",
    "一键延续 +2h",
    "创建并复制链接",
    "Multigravity · 共享对话",
    "已撤销",
    "此对话从机主选定的第 %d 轮起共享 · 更早历史已在服务端隐藏",
    "执行了 %d 项工具步骤",
    "%d 条",
    "提交回答",
  ];
  for (const lang of PACK_LANGS) {
    const pack = readPackJson(lang);
    for (const k of requiredGuestShareKeys) {
      const v = pack.dict[k];
      assert.equal(typeof v, "string", `${lang}.json must define ${k}`);
      assert.notEqual(v.trim(), "", `${lang}.json[${k}] must not be empty`);
      if (lang !== "zh-Hant" && lang !== "ja") {
        assert.equal(/[\u4e00-\u9fff]/.test(v), false, `${lang}.json[${k}] must not leak CJK: ${v}`);
      }
    }
  }

  // 6. Linguistic & RTL regression checks from 20-lang audit
  assert.equal(readPackJson("ms").dict["LLM 口语精修（可选）"], "Penghalusan Pertuturan LLM (Pilihan)");
  assert.equal(readPackJson("ms").dict["收起"], "Kuncupkan");
  assert.equal(readPackJson("vi").dict["月面晴光"], "Ánh Trăng");
  assert.equal(readPackJson("he").dict["短按编辑 · 左滑删除"], "הקשה לעריכה · החלקה למחיקה");
  assert.equal(readPackJson("ja").dict["语音音色"], "ボイス");
  assert.equal(readPackJson("ko").dict["语音音色"], "음성");
  assert.ok(rtlCss.includes('html[dir="rtl"] select.ai-engine-input'), "style.css must restore RTL direction for localized select.ai-engine-input");
  assert.ok(rtlCss.includes("inset-inline-end: 0;"), "voice-name-popover must use logical inset-inline-end");
});

test("post-v1.3.9 20-locale visual/RTL/i18n audit regressions: missing keys, plurals, warmup crash/contrast, Bidi isolation, and responsive layouts", () => {
  const newKeys = [
    "冷却中",
    "缩小字号",
    "放大字号",
    "扫描失败：",
    "创建终端失败",
    "关闭终端失败",
    "1 次",
    "2 次",
    "3 次",
  ];
  for (const lang of PACK_LANGS) {
    const pack = readPackJson(lang);
    for (const k of newKeys) {
      const v = pack.dict[k];
      assert.equal(typeof v, "string", `${lang}.json must define ${k}`);
      assert.notEqual(v.trim(), "", `${lang}.json[${k}] must not be empty`);
      if (lang !== "zh-Hant" && lang !== "ja") {
        assert.equal(/[\u4e00-\u9fff]/.test(v), false, `${lang}.json[${k}] must not leak CJK: ${v}`);
      }
    }
  }

  // Pluralized daily cap chips & linguistic consistency fixes
  assert.deepEqual([readPackJson("ru").dict["1 次"], readPackJson("ru").dict["2 次"], readPackJson("ru").dict["3 次"]], ["1 раз", "2 раза", "3 раза"]);
  assert.deepEqual([readPackJson("uk").dict["1 次"], readPackJson("uk").dict["2 次"], readPackJson("uk").dict["3 次"]], ["1 раз", "2 рази", "3 рази"]);
  assert.deepEqual([readPackJson("ar").dict["1 次"], readPackJson("ar").dict["2 次"], readPackJson("ar").dict["3 次"]], ["مرة", "مرتان", "3 مرات"]);
  assert.deepEqual([readPackJson("en").dict["1 次"], readPackJson("en").dict["2 次"], readPackJson("en").dict["3 次"]], ["1×", "2×", "3×"]);
  assert.equal(readPackJson("zh-Hant").dict["撤销"], "撤銷");
  assert.equal(readPackJson("pt-BR").dict["已归档"], "Arquivadas");
  assert.equal(readPackJson("uk").dict["周额度偏低"], "Мало на тиждень");
  assert.ok(!readPackJson("de").dict["实时预览 · 当前设备气泡行宽"].includes("Blasenbreite"), "de.json must use Chatblasen-Breite, not Blasenbreite");
  assert.ok(!readPackJson("ru").dict["实时预览 · 当前设备气泡行宽"].includes("пузыре"), "ru.json must avoid literal пузыре calque");
  assert.equal(readPackJson("ar").dict["分支标签"], "شارة الفرع");

  // RTL Bidi LRI/PDI isolation for ≤5% and trailing-paren English model names in ar & he
  for (const rtlLang of ["ar", "he"]) {
    const d = readPackJson(rtlLang).dict;
    assert.ok(d["安全护栏：周额度 ≤5% 或任务运行中自动跳过"].includes("\u2066≤5%\u2069"), `${rtlLang}.json must isolate ≤5% with LRI/PDI`);
    assert.ok(d["轻量模型：Gemini 4 Hydrogen (Low) · 精准命中 5h 池"].includes("\u2066Gemini 4 Hydrogen (Low)\u2069"), `${rtlLang}.json must isolate Gemini 4 Hydrogen (Low) with LRI/PDI`);
    assert.ok(d["占用 < 70% 时隐藏顶栏胶囊，≥ 70% 自动恢复预警"].includes("\u2066≥ 70%\u2069"), `${rtlLang}.json must isolate ≥ 70% with LRI/PDI`);
  }

  // Quota warmup P0 crash fix (`data.current_account`, never undefined `currentAcc`), daily cap wiring, and dark-mode contrast fix
  const cockpitSrc = readBundledAsset(path.join(__dirname, "js", "cockpit.js"));
  assert.equal(/\bcurrentAcc\b/.test(cockpitSrc), false, "cockpit.js must not reference undefined currentAcc");
  assert.ok(cockpitSrc.includes("data.current_account?.subscription_tier"), "renderQuotaSheet must read data.current_account?.subscription_tier");
  assert.ok(cockpitSrc.includes("tr(`${n} 次`)"), "quota warmup daily cap chips must localize `${n} 次`");

  const cssSrc = readBundledAsset(path.join(__dirname, "style.css"));
  assert.equal(cssSrc.includes("--ios-system-background"), false, "style.css must not use nonexistent --ios-system-background token");
  assert.ok(cssSrc.includes(".alert-auto-compact-head"), "style.css must style responsive Auto-Compact alert row header");

  const indexHtml = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  assert.ok(indexHtml.includes('id="btn-font-scale-dec"') && indexHtml.includes('data-i18n-aria="缩小字号"'), "index.html must localize decrease font size aria-label");
  assert.ok(indexHtml.includes('id="btn-font-scale-inc"') && indexHtml.includes('data-i18n-aria="放大字号"'), "index.html must localize increase font size aria-label");
});

test("issue #270 20-locale permission labels: Follow Global cue, Turbo anchor, cross-platform parity, and CLI sandbox awareness", () => {
  const bareGlobalRe = /^(Global|Globale|Globalny|Глобально)\s*\(%s\)$/i;
  for (const lang of PACK_LANGS) {
    const d = readPackJson(lang).dict;
    const follow = d["跟随全局默认 (%s)"];
    assert.equal(typeof follow, "string", `${lang}: missing 跟随全局默认 (%s)`);
    assert.ok(follow.includes("%s"), `${lang}: 跟随全局默认 (%s) must preserve %s placeholder`);
    assert.equal(bareGlobalRe.test(follow.trim()), false, `${lang}: must include Follow/Inherit cue, not bare ${follow}`);

    const turbo = d["Turbo 全自动 (无沙箱)"];
    assert.equal(typeof turbo, "string", `${lang}: missing Turbo 全自动 (无沙箱)`);
    assert.ok(turbo.includes("Turbo"), `${lang}: Turbo label must include Turbo anchor: ${turbo}`);
    assert.equal(d["全自动 (无沙箱)"], turbo, `${lang}: legacy 全自动 (无沙箱) alias must match Turbo 全自动 (无沙箱)`);

    for (const k of ["请求审批", "请求审批 (沙箱)", "智能自动", "智能自动 (沙箱)"]) {
      assert.equal(typeof d[k], "string", `${lang}: missing ${k}`);
      assert.notEqual(d[k].trim(), "", `${lang}: empty ${k}`);
    }
  }

  assert.equal(readPackJson("de").dict["跟随全局默认 (%s)"], "Global folgen (%s)");
  assert.equal(readPackJson("de").dict["智能自动 (沙箱)"], "Smart Auto (Sandbox)");
  assert.equal(readPackJson("de").dict["Turbo 全自动 (无沙箱)"], "Turbo (ohne Sandbox)");
  assert.equal(readPackJson("en").dict["Turbo 全自动 (无沙箱)"], "Turbo (No Sandbox)");
  assert.equal(readPackJson("ru").dict["Turbo 全自动 (无沙箱)"], "Turbo (без песочницы)");
  assert.equal(readPackJson("it").dict["Turbo 全自动 (无沙箱)"], "Turbo (Senza sandbox)");

  // Cross-platform parity: verify Android assets/i18n/<lang>.json and iOS Localizable.xcstrings match Web exactly
  const iosCatalog = JSON.parse(fs.readFileSync(path.join(__dirname, "..", "ios", "Multigravity", "Localizable.xcstrings"), "utf8")).strings;
  for (const lang of PACK_LANGS) {
    const webDict = readPackJson(lang).dict;
    const andDict = JSON.parse(fs.readFileSync(path.join(__dirname, "..", "android", "app", "src", "main", "assets", "i18n", `${lang}.json`), "utf8"));
    for (const k of ["跟随全局默认 (%s)", "请求审批", "请求审批 (沙箱)", "智能自动", "智能自动 (沙箱)", "Turbo 全自动 (无沙箱)"]) {
      assert.equal(andDict[k], webDict[k], `Android ${lang}[${k}] drifted from Web`);
      const iosKey = k.replace("%s", "%@");
      const iosVal = iosCatalog[iosKey]?.localizations?.[lang]?.stringUnit?.value;
      assert.equal(iosVal, webDict[k].replace("%s", "%@"), `iOS ${lang}[${iosKey}] drifted from Web`);
    }
  }

  // CLI unsandboxed awareness in phase3 permissions module
  const p3Src = fs.readFileSync(path.join(__dirname, "js", "phase3", "01-permissions-tools-board.js"), "utf8");
  assert.ok(p3Src.includes("showSandboxInPermissionLabels"), "phase3 permissions must respect CLI enableTerminalSandbox=false");
});
