import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const i18nSource = fs.readFileSync(path.join(__dirname, "js/i18n.js"), "utf8");

function loadI18nInBrowserSandbox({ navigatorLanguages = ["en-US"], savedLang = null } = {}) {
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
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(i18nSource, sandbox, { filename: "web/js/i18n.js" });
  return {
    sandbox,
    I18n: sandbox.I18n,
    getManifestHref: () => manifestHref,
    getCookie: () => cookieStr,
    getDocLang: () => sandbox.document.documentElement.lang,
    getDataLang: () => attrs.get("data-lang"),
  };
}

test("DICT_TR has 100% key parity with DICT_EN and clean Turkish placeholders", () => {
  const { I18n } = loadI18nInBrowserSandbox();
  const enKeys = Object.keys(I18n.dictEn);
  const trKeys = Object.keys(I18n.dictTr);
  assert.equal(trKeys.length, enKeys.length, "DICT_TR key count must equal DICT_EN");
  assert.deepEqual(trKeys, enKeys, "DICT_TR keys must match DICT_EN exactly");

  const CJK_RE = /[\u3040-\u30ff\u3400-\u4dbf\u4e00-\u9fff\uf900-\ufaff]/;
  const FORBIDDEN_RE = /(反代|封号|封號|reverse\s*proxy|ters\s*proxy|hesap\s*ban|banlan)/i;
  const PLACEHOLDER_RE = /(\{[a-zA-Z0-9_]+\}|%[sdif]|%\d+\$[@sd]|\$\{[^}]+\})/g;

  for (const key of enKeys) {
    const enVal = I18n.dictEn[key];
    const trVal = I18n.dictTr[key];
    assert.equal(typeof trVal, "string", `DICT_TR[${key}] must be string`);
    if (enVal.trim() !== "") {
      assert.notEqual(trVal.trim(), "", `DICT_TR[${key}] must not be empty`);
    }
    assert.equal(CJK_RE.test(trVal), false, `CJK leak in DICT_TR[${key}]: ${trVal}`);
    assert.equal(FORBIDDEN_RE.test(trVal), false, `Forbidden phrase in DICT_TR[${key}]: ${trVal}`);
    const enPh = (enVal.match(PLACEHOLDER_RE) || []).sort();
    const trPh = (trVal.match(PLACEHOLDER_RE) || []).sort();
    assert.deepEqual(trPh, enPh, `Placeholder mismatch in DICT_TR[${key}]`);
  }
});

test("DYNAMIC_RULES_TR has 100% parity with DYNAMIC_RULES_EN and translates sample strings", () => {
  const env = loadI18nInBrowserSandbox({ navigatorLanguages: ["tr-TR"] });
  const { I18n } = env;
  assert.equal(I18n.dynamicRulesTr.length, I18n.dynamicRulesEn.length);
  for (let i = 0; i < I18n.dynamicRulesEn.length; i++) {
    assert.equal(
      I18n.dynamicRulesTr[i][0].toString(),
      I18n.dynamicRulesEn[i][0].toString(),
      `Regex mismatch at dynamic rule index ${i}`
    );
  }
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
});

test("setLanguage('tr') persists preference, sets cookie, and updates manifest/lang", () => {
  const env = loadI18nInBrowserSandbox({ navigatorLanguages: ["en-US"] });
  assert.equal(env.I18n.getLanguage(), "en");
  env.I18n.setLanguage("tr");
  assert.equal(env.I18n.getLanguage(), "tr");
  assert.equal(env.I18n.getPreference(), "tr");
  assert.equal(env.getDocLang(), "tr");
  assert.equal(env.getManifestHref(), "/manifest-tr.json");
  assert.match(env.getCookie(), /^mgy_lang=tr;/);
});

test("manifest-tr.json is valid JSON and sw.js / index.html asset versions match", () => {
  const manifestTr = JSON.parse(fs.readFileSync(path.join(__dirname, "manifest-tr.json"), "utf8"));
  assert.equal(manifestTr.lang, "tr");
  assert.equal(manifestTr.name, "Multigravity");

  const html = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const sw = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");
  assert.match(html, /<option value="tr" data-i18n-skip="1">Türkçe<\/option>/);
  assert.match(sw, /"\/manifest-tr\.json"/);

  const htmlAssets = [...html.matchAll(/(?:href|src)="(\/(?:style\.css|js\/[^"]+)\?v=\d+)"/g)].map((m) => m[1]);
  assert.ok(htmlAssets.length > 20, "expected versioned CSS/JS assets in index.html");
  for (const asset of htmlAssets) {
    assert.ok(sw.includes(`"${asset}"`), `sw.js ASSETS missing exact versioned entry: ${asset}`);
  }
});

test("all 4 Web i18n dictionaries have zero duplicate keys, 100% parity, and clean cross-client labels", () => {
  const lines = i18nSource.split("\n");
  for (const name of ["DICT_EN", "DICT_JA", "DICT_ZH_HANT", "DICT_TR"]) {
    const start = lines.findIndex((l) => l.includes(`const ${name} = {`));
    assert.ok(start >= 0, `${name} must exist in web/js/i18n.js`);
    let end = start + 1;
    while (end < lines.length && !/^\s*\};/.test(lines[end])) end++;
    const seen = new Set();
    const dups = [];
    for (let i = start + 1; i < end; i++) {
      const m = lines[i].match(/^\s*("(?:[^"\\]|\\.)*")\s*:/);
      if (!m) continue;
      const k = JSON.parse(m[1]);
      if (seen.has(k)) dups.push(k);
      seen.add(k);
    }
    assert.deepEqual(dups, [], `Duplicate keys found in ${name}`);
  }

  const { I18n } = loadI18nInBrowserSandbox({ navigatorLanguages: ["tr-TR"] });
  const enKeys = Object.keys(I18n.dictEn);
  assert.deepEqual(Object.keys(I18n.dictJa), enKeys, "DICT_JA keys must match DICT_EN");
  assert.deepEqual(Object.keys(I18n.dictZhHant), enKeys, "DICT_ZH_HANT keys must match DICT_EN");
  assert.deepEqual(Object.keys(I18n.dictTr), enKeys, "DICT_TR keys must match DICT_EN");
  assert.equal(I18n.dynamicRulesJa.length, I18n.dynamicRulesEn.length);
  assert.equal(I18n.dynamicRulesZhHant.length, I18n.dynamicRulesEn.length);
  assert.equal(I18n.dynamicRulesTr.length, I18n.dynamicRulesEn.length);

  // Cross-client banked quota, safety confirmation, Swarm Graph, Worktree, and Drafts parity
  assert.equal(I18n.t("重置卡"), "Sıfırlama Hakkı");
  assert.equal(I18n.t("暂不可用"), "Hazır değil");
  assert.equal(I18n.t("可核销"), "Hazır");
  assert.equal(I18n.t("安全确认"), "Güvenlik Onayı");
  assert.equal(I18n.t("蜂巢总控"), "Kovan Merkezi");
  assert.equal(I18n.t("[2 图 · 3 附件]"), "[2 görsel · 3 ek]");
  assert.equal(I18n.t("4 节点 · 6 链路"), "4 düğüm · 6 bağlantı");
  assert.equal(I18n.t("分叉自第 3 轮"), "3. turdan çatallandı");
  assert.equal(I18n.dictZhHant["新建对话"], "新增對話");
  assert.equal(I18n.dictZhHant["创建会话失败"], "建立對話失敗");
});
