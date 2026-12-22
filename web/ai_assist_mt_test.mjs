import assert from "node:assert/strict";
import { readBundledAsset } from "./test_asset_loader.mjs";
import { readFileSync, readdirSync } from "node:fs";
import test from "node:test";
import vm from "node:vm";

const read = (file) => readBundledAsset(new URL(file, import.meta.url));
const web = read("js/init.js");
const desktop = read("../internal/proxy/desktop_ai_assist.js");
const header = "X-MGY-AI-Assist-Capabilities";
const capability = "translation-providers-v1,translation-providers-v2,translation-providers-v3";

function section(script, from, until) {
  const start = script.indexOf(from);
  const end = script.indexOf(until, start + from.length);
  assert.ok(start >= 0 && end > start, from);
  return script.slice(start, end);
}

test("all Web and Desktop prefs/models fetches negotiate translation providers and retain JSON headers", () => {
  const files = [
    "../internal/proxy/desktop_ai_assist.js",
    "sw.js",
    "js/chat.js",
    "js/nav.js",
    "js/media.js",
    "js/init.js",
    "js/phase3.js",
    "js/cockpit.js",
    "js/e2ee.js",
    "js/actions.js",
  ];
  for (const dir of ["js", "js/shared"]) {
    for (const name of readdirSync(new URL(`${dir}/`, import.meta.url))) {
      if (name.endsWith(".js")) files.push(`${dir}/${name}`);
    }
  }
  const declaration = `"${header}": "${capability}"`;
  let count = 0;
  for (const file of files) {
    const script = read(file);
    for (const match of script.matchAll(/fetch\s*\(\s*["'`]\/gateway\/ai-assist\/(prefs|models)["'`]/g)) {
      count++;
      const options = script.slice(match.index + match[0].length).split(/\bbody:|\}\s*\)|\);/)[0];
      assert.ok(options.includes("headers:"), file);
      assert.ok(options.includes(declaration) ||
        (options.includes("aiAssistHeaders") && script.includes(`const aiAssistHeaders = { ${declaration} }`)), file);
      if (options.includes("POST")) assert.match(options, /"Content-Type": "application\/json"/, file);
    }
  }
  assert.ok(count >= 7);
  new vm.Script(desktop);
});

const providers = [
  { id: "bing_translate", name: "Bing Translate", category: "machine_free" },
  { id: "google_translate", name: "Google Translate", category: "machine_free" },
  { id: "deepl", name: "DeepL", defaultBaseUrl: "https://api.deepl.com", category: "machine_api" },
  { id: "deeplx", name: "DeepLX", category: "machine_api" },
  { id: "libretranslate", name: "LibreTranslate", defaultBaseUrl: "https://libretranslate.com", category: "machine_api" },
  { id: "youdao", name: "Youdao Translate", defaultBaseUrl: "https://openapi.youdao.com", category: "machine_api", credentialFormat: "app_key_secret" },
].map((spec, index) => ({
  ...spec, translationOnly: true, usesBaseUrl: index >= 2, acceptsApiKey: index >= 2,
  usesModel: false, requiresApiKey: index === 2 || index === 5, supportsModelFetch: true,
  recommendedModels: ["ignored"], notice: index < 2 ? "<b>rate limit</b>" : "",
})).concat([
  {
    id: "openai_mt", name: "OpenAI-Compatible MT Model", category: "dedicated_mt",
    translationOnly: true, usesBaseUrl: true, usesModel: true, acceptsApiKey: true,
    requiresApiKey: false, supportsModelFetch: true, recommendedModels: [],
    notice: "Dedicated MT notice",
  },
  { id: "openai", category: "llm", supportsModelFetch: true },
  { id: "builtin", category: "llm", notice: "quota" },
]);

function fixture() {
  return {
    providers, engineSchemaVersion: 2, available: false, translateAvailable: true,
    prefs: { engineMode: "openai", translateEngineMode: "bing_translate", titleTranslateEnabled: true },
    translateProviderProfiles: {
      deeplx: { baseUrl: "https://mt.example/path" },
      openai_mt: { baseUrl: "http://127.0.0.1:8000/v1", model: "hy-mt2-7b", protocol: "direct_mt" },
    },
    savedKeySlots: { "deepl|https://api-free.deepl.com": "***free", "deeplx|https://mt.example": "***local" },
  };
}

class Element {
  constructor(tag = "div") {
    this.tagName = String(tag || "div").toUpperCase();
  }
  children = [];
  dataset = {};
  style = {};
  value = "";
  handlers = {};
  hidden = false;
  classList = {
    toggle: (name, value) => { if (name === "hidden") this.hidden = value; },
    add: (...names) => { if (names.includes("hidden")) this.hidden = true; },
    remove: (...names) => { if (names.includes("hidden")) this.hidden = false; },
  };
  set textContent(text) { this.text = text; this.children = []; }
  get textContent() { return this.text || ""; }
  set innerHTML(html) {
    assert.doesNotMatch(html, /<b>rate limit/);
    this.children = [new Element()];
    this.children[0].children = [new Element()];
  }
  get firstElementChild() { return this.children[0]; }
  get lastElementChild() { return this.children.at(-1); }
  appendChild(child) { this.children.push(child); }
  addEventListener(type, handler) { this.handlers[type] = handler; }
  setAttribute() {}
  querySelectorAll() { return []; }
  emit(type, value) {
    if (value !== undefined) this.value = value;
    return this.handlers[type]({ target: this });
  }
}

function response(data, status = 200) {
  return { ok: status < 400, status, json: async () => data };
}

function webUI(target = "translate", initial = fixture()) {
  const elements = new Map();
  const get = (id) => {
    if (!elements.has(id)) elements.set(id, new Element());
    return elements.get(id);
  };
  const draft = { target, draftVersion: 0, dirty: false, apiKey: "", feedbackMsg: "" };
  const dictationDraft = { draftVersion: 0, mode: "builtin", baseUrl: "", model: "", language: "", apiKey: "", dirty: false, busy: false, feedbackMsg: "" };
  const state = { prefs: {}, engineDraft: draft, dictationDraft, remoteModels: [] };
  const requests = [];
  const context = {
    document: { getElementById: get, createElement: (tag) => new Element(tag) },
    window: {}, hydrateOpenStepDetailsWeb() {},
    syncAIAssistUI: () => context.renderAIAssistEngineSubpage(),
    URL, AbortController, aiAssistState: state, p4AI: (text) => text, t: (text) => text,
    fetch: async (url, options) => {
      requests.push(url.endsWith("models") ? "models" : JSON.parse(options.body));
      return response({ ...initial, testOk: true, testLatencyMs: 31, testMessage: "Bing Translate · 你好世界" });
    },
  };
  vm.runInNewContext([
    section(web, "function localizeAIAssistProviderNameWeb", "function syncAIAssistUI"),
    section(web, "function editEngineDraftWeb", "window.AIAssist = {"),
    `window.AIAssist = { ${section(web, 'mountEngineSubpage(target = "assist")', "\n  };")} };`,
    section(web, 'document.getElementById("settings-ai-engine-mode")?.addEventListener', 'document.getElementById("btn-ai-remote-models-refresh")?.addEventListener'),
  ].join("\n"), context);
  context.applyAIAssistStatusResponse(initial);
  context.renderAIAssistEngineSubpage();
  const select = get("settings-ai-engine-mode");
  return {
    context, state, draft, requests, get, select, change: (mode) => select.emit("change", mode),
    baseInput: get("settings-ai-base-url"), keyInput: get("settings-ai-api-key"), modelInput: get("settings-ai-model-input"),
    submit: (test) => context.submitEnginePatchWeb(context.buildEngineSavePatchWeb(test), test),
    feedback: get("ai-engine-test-banner"),
  };
}

test("PWA primary hides machine engines and saved slots; legacy capabilities default by provider", () => {
  const { context, select, state, get } = webUI("assist");
  assert.deepEqual(select.children.map((item) => item.value), ["openai", "builtin"]);
  assert.equal(context.getSavedMaskedKeyForSlotWeb("deepl", ""), "");
  assert.equal(get("ai-engine-model-field").hidden, false);
  for (const spec of state.providers.slice(-2)) {
    assert.equal(spec.translationOnly, false);
    for (const prop of ["usesBaseUrl", "usesModel", "acceptsApiKey"]) assert.equal(spec[prop], spec.id !== "builtin");
  }
});

test("PWA translation form uses capabilities, ignores stale fields and never fetches MT models", async () => {
  const { context, get, select, change, requests, draft } = webUI();
  assert.equal(select.children[0].value, "inherit");
  assert.equal(context.getTranslateEngineSummaryLabelWeb(), "Bing Translate");
  for (const spec of providers.slice(0, 5)) {
    change(spec.id);
    assert.equal(get("ai-engine-key-field").hidden, !spec.acceptsApiKey);
    assert.equal(get("ai-engine-url-field").hidden, !spec.usesBaseUrl);
    assert.equal(get("ai-engine-model-field").hidden, true);
    assert.equal(get("btn-ai-fetch-models").hidden, true);
    assert.equal(get("ai-engine-rec-models").children.length, 0);
    await context.fetchRemoteModelsWeb();
    Object.assign(draft, { model: "ignored", apiKey: "", baseUrl: "" });
    const patch = context.buildEngineSavePatchWeb(true);
    assert.equal("translateCustomModel" in patch, false);
    if (!spec.acceptsApiKey) {
      assert.equal(get("ai-engine-builtin-notice").textContent, spec.notice);
      assert.deepEqual({ ...patch }, { translateEngineMode: spec.id, testConnection: true, testTarget: "translate" });
    }
  }
  assert.deepEqual(requests, []);
  change("bing_translate");
  await context.submitEnginePatchWeb(context.buildEngineSavePatchWeb(true), true);
  assert.match(get("ai-engine-test-banner").textContent, /Bing Translate · 你好世界 \(31 ms\)/);
  change("builtin");
  assert.equal(get("ai-engine-builtin-notice").textContent, "quota");
});

test("PWA restores translation profiles, validates DeepLX, and clears precisely the DeepL Free slot", async () => {
  const { context, get, change, requests, draft, state } = webUI();
  change("deeplx");
  assert.equal(draft.baseUrl, "https://mt.example/path");
  assert.match(get("ai-engine-key-badge").textContent, /local/);
  get("settings-ai-base-url").emit("input", "");
  await context.submitEnginePatchWeb(context.buildEngineSavePatchWeb(false));
  assert.equal(requests.length, 0);
  assert.match(get("ai-engine-test-banner").textContent, /DeepLX.*Base URL.*必填/);
  change("deepl");
  assert.equal(draft.baseUrl, "");
  assert.match(get("ai-engine-builtin-notice").textContent, /:fx/);
  assert.match(get("ai-engine-key-badge").textContent, /free/);
  get("btn-ai-engine-key-clear").emit("click");
  assert.deepEqual({ ...requests[0] }, { translateEngineMode: "deepl", translateCustomBaseUrl: "https://api-free.deepl.com", translateCustomApiKey: "" });
  state.savedKeySlots["deepl|https://api.deepl.com"] = "***pro";
  assert.equal(context.getSavedMaskedKeyForSlotWeb("deepl", "", "translate"), "***pro");
});

function desktopUI(target = "translate", initial = fixture()) {
  const state = { ...initial, cache: new Map(), loaded: true };
  const requests = [];
  const card = new Element();
  const footer = new Map(["dot", "btn", "tag", "status"].map((name) => [`mgy-desktop-ai-${name}`, new Element()]));
  const context = {
    state, URL, performance, window: {}, IS_EN: false, QL: {}, L: { modalTitle: "AI Assist" },
    L2: {
      required: "Required", mtDeepL: ":fx", noProvider: "Unavailable",
      secAssistEngine: "Primary", secTranslateEngine: "Translation",
      catMachineFree: "Free Machine Translation", catMachineApi: "Machine Translation API",
      catDedicatedMt: "Dedicated Translation Model", catLlm: "General-Purpose LLM",
      protoLabel: "Translation Protocol", protoAuto: "Auto", protoMinimal: "Minimal Prompt",
      protoDirect: "Bare Text (direct_mt)", protoHintAuto: "hint-auto",
      protoHintMinimal: "hint-minimal", protoHintDirect: "hint-direct",
      appIdLabel: "App ID (AppKey)", appSecretLabel: "App Secret (AppSecret)",
      appIdPlaceholder: "e.g. 0a1b2c3d4e5f6789", appSecretPlaceholder: "Enter App Secret",
      pairRequired: "Both App ID and App Secret are required",
    },
    document: { createElement: (tag) => new Element(tag), getElementById: (id) => footer.get(id) },
    scheduleDomScan() {}, effectiveTargetLang: () => "zh", restoreDisabledTranslations() {},
    syncTranslationObserver() {}, isDomTranslationActive: () => false,
    fetch: async (url, options) => {
      requests.push(url.endsWith("models") ? "models" : JSON.parse(options.body));
      return response({ ...initial, testOk: true, testMessage: "Bing Translate · 你好世界", testLatencyMs: 23 });
    },
  };
  vm.runInNewContext([
    section(desktop, "const aiAssistHeaders =", "let lastTitleKickAt"),
    section(desktop, "function activeMachineName()", "function shortGroupName"),
    section(desktop, "function escHtml(", "function renderModalBody"),
    section(desktop, "function renderEngineCardInto", "function renderLogsTab"),
  ].join("\n"), context);
  function render(current) {
    context.renderEngineCardInto(card, current);
    const [, row, follow, notice, form, actions, feedback] = card.children;
    const select = row.lastElementChild;
    const [, base, appId, key, model, proto] = form.children;
    return {
      context, state, select, follow, notice, base, appId, key, model, proto, actions, feedback, requests, footer, render,
      baseInput: base.lastElementChild, appIdInput: appId.children[1], keyInput: key.children[1], modelInput: model.children[1],
      protoSelect: proto ? proto.children[1] : null,
      change: (mode) => select.emit("change", mode),
      clear: () => key.lastElementChild.lastElementChild.emit("click"),
      submit: (test) => (test ? actions.lastElementChild : actions.firstElementChild).emit("click"),
    };
  }
  return render(target);
}

test("Desktop provider isolation, saved credentials, field visibility and translated connection preview", async () => {
  const primary = desktopUI("assist");
  assert.deepEqual(primary.select.children.map((option) => option.value), ["openai", "builtin"]);
  assert.equal(primary.model.style.display, "block");
  const { context, select, follow, notice, base, key, model, actions, feedback, requests } = desktopUI();
  assert.equal(context.shortEngineTag(), "Bing Translate");
  assert.equal(context.effectiveEngineDisplayLabel(true), "Bing Translate");
  assert.equal(follow.style.display, "none");
  for (const spec of providers.slice(0, 5)) {
    select.emit("change", spec.id);
    assert.equal(base.style.display, spec.usesBaseUrl ? "block" : "none");
    assert.equal(key.style.display, spec.acceptsApiKey ? "block" : "none");
    assert.equal(model.style.display, "none");
    await model.firstElementChild.lastElementChild.emit("click");
    if (spec.id === "deepl") {
      assert.match(notice.textContent, /:fx/);
      assert.match(key.children[1].placeholder, /free/);
    }
    if (spec.id === "deeplx") {
      assert.equal(base.lastElementChild.value, "https://mt.example/path");
      base.lastElementChild.value = "";
      await actions.lastElementChild.emit("click");
      assert.match(feedback.textContent, /DeepLX.*Base URL.*Required/);
    }
  }
  assert.equal(requests.length, 0);
  select.emit("change", "bing_translate");
  await actions.lastElementChild.emit("click");
  assert.deepEqual({ ...requests[0] }, { translateEngineMode: "bing_translate", testConnection: true, testTarget: "translate" });
  assert.match(feedback.textContent, /23 ms.*Bing Translate · 你好世界/);
});

const freeUrl = "https://api-free.deepl.com";
const proUrl = "https://api.deepl.com";

function dualSlots(active = freeUrl) {
  const initial = fixture();
  initial.savedKeySlots[`deepl|${proUrl}`] = "***pro";
  Object.assign(initial.prefs, { translateEngineMode: "deepl", translateCustomBaseUrl: active });
  return initial;
}

const clearActive = { translateEngineMode: "deepl", translateCustomBaseUrl: "", translateCustomApiKey: "" };

for (const create of [webUI, desktopUI]) {
  test(`${create.name}: blank DeepL URL clears explicit active slot safely across devices, regular save leaves key selection to gateway`, async () => {
    for (const active of [freeUrl, proUrl]) {
      const panel = create("translate", dualSlots(active));
      panel.baseInput.emit("input", "");
      const badge = panel.get ? panel.get("ai-engine-key-badge").textContent : panel.keyInput.placeholder;
      assert.match(badge, active === freeUrl ? /free/ : /pro/);
      if (panel.get) panel.get("btn-ai-engine-key-clear").emit("click");
      else {
        panel.clear();
        await panel.submit(false);
      }
      assert.deepEqual(panel.requests, [{ ...clearActive, translateCustomBaseUrl: active }]);
    }
    const regular = create("translate", dualSlots());
    regular.baseInput.emit("input", "");
    await regular.submit(false);
    assert.deepEqual(regular.requests, [{ translateEngineMode: "deepl", translateCustomBaseUrl: "" }]);
  });

  test(`${create.name}: clearing inactive DeepL sends the explicit Free or Pro origin`, async () => {
    for (const selected of [freeUrl, proUrl]) {
      const initial = fixture();
      if (selected === proUrl) initial.savedKeySlots[`deepl|${proUrl}`] = "***pro";
      const panel = create("translate", initial);
      panel.change("deepl");
      if (panel.get) panel.get("btn-ai-engine-key-clear").emit("click");
      else {
        panel.clear();
        await panel.submit(false);
      }
      assert.deepEqual(panel.requests, [{ ...clearActive, translateCustomBaseUrl: selected }]);
    }
  });

  test(`${create.name}: MT-only catalog disables primary actions and leaves translation usable`, async () => {
    const initial = { ...fixture(), providers: providers.filter((spec) => spec.translationOnly) };
    const panel = create("assist", initial);
    assert.equal(panel.select.children.length, 0);
    assert.equal(panel.select.disabled, true);
    const notice = panel.get ? panel.get("ai-engine-builtin-notice") : panel.notice;
    assert.match(notice.textContent, /不可用|Unavailable/);
    assert.notEqual(notice.style.display, "none");
    assert.equal(notice.hidden, false);
    const buttons = panel.get
      ? ["btn-ai-engine-save", "btn-ai-engine-save-test", "btn-ai-fetch-models"].map(panel.get)
      : [...panel.actions.children, panel.model.firstElementChild.lastElementChild];
    for (const button of buttons) {
      assert.equal(button.disabled, true);
      await button.emit("click");
    }
    assert.deepEqual(panel.requests, []);
    const translation = create("translate", initial);
    await translation.submit(true);
    assert.equal(translation.requests[0].translateEngineMode, "bing_translate");
  });

  test(`${create.name}: late save and test responses update status without replacing newer edits`, async () => {
    for (const testing of [true, false]) {
      const initial = fixture();
      Object.assign(initial.prefs, { translateEngineMode: "openai", translateCustomBaseUrl: "https://old.example", translateCustomModel: "old" });
      const panel = create("translate", initial);
      let finish;
      panel.context.fetch = () => new Promise((resolve) => { finish = resolve; });
      const pending = panel.submit(testing);
      panel.baseInput.emit("input", "https://new.example");
      panel.modelInput.emit("input", "new");
      panel.keyInput.emit("input", "new-draft");
      finish(response({ ...initial, translateModelName: "saved-model", testOk: true, testMessage: "old-result" }));
      await pending;
      assert.equal(panel.state.translateModelName, "saved-model");
      assert.equal(panel.baseInput.value, "https://new.example");
      assert.equal(panel.modelInput.value, "new");
      assert.equal(panel.keyInput.value, "new-draft");
      assert.doesNotMatch(panel.feedback.textContent, /old-result/);
      let submitted;
      panel.context.fetch = async (_, options) => {
        submitted = JSON.parse(options.body);
        return response(initial);
      };
      await panel.submit(false);
      assert.deepEqual(submitted, {
        translateEngineMode: "openai", translateCustomBaseUrl: "https://new.example",
        translateCustomModel: "new", translateCustomApiKey: "new-draft",
      });
    }
  });

  test(`${create.name}: HTTP 400/409 and LibreTranslate test errors reach the panel`, async () => {
    const panel = create();
    panel.change("libretranslate");
    panel.keyInput.emit("input", "draft");
    for (const [status, error] of [[400, "Invalid Base URL"], [409, "Configuration changed"]]) {
      panel.context.fetch = async () => response({ error }, status);
      await panel.submit(true);
      assert.ok(panel.feedback.textContent.includes(`HTTP ${status} · ${error}`), panel.feedback.textContent);
      assert.equal(panel.keyInput.value, "draft");
    }
    const initial = fixture();
    initial.prefs.translateEngineMode = "libretranslate";
    panel.context.fetch = async () => response({ ...initial, testOk: false, testMessage: "LibreTranslate: API key required" });
    await panel.submit(true);
    assert.match(panel.feedback.textContent, /LibreTranslate: API key required/);
  });
}

test("Desktop: pending deletion stays in one form and never crosses tabs or providers", async () => {
  const initial = dualSlots();
  initial.prefs.customBaseUrl = "https://primary.example";
  initial.savedKeySlots["openai|https://primary.example"] = "***primary";
  const translation = desktopUI("translate", initial);
  translation.clear();
  const primary = translation.render("assist");
  assert.match(primary.keyInput.placeholder, /primary/);
  await primary.submit(false);
  assert.equal("customApiKey" in primary.requests[0], false);
  primary.clear();
  const rebuilt = primary.render("translate");
  assert.match(rebuilt.keyInput.placeholder, /free/);
  rebuilt.clear();
  rebuilt.change("deeplx");
  await rebuilt.submit(false);
  assert.equal("translateCustomApiKey" in rebuilt.requests[1], false);
  assert.equal(rebuilt.requests[1].translateEngineMode, "deeplx");
});

test("Desktop: pending clear survives same-origin edits and blanking, but never follows a different origin", async () => {
  const panel = desktopUI("translate", dualSlots());
  panel.clear();
  panel.baseInput.emit("input", `${freeUrl}:443/path`);
  panel.baseInput.emit("input", "");
  await panel.submit(false);
  assert.deepEqual(panel.requests, [{ ...clearActive, translateCustomBaseUrl: freeUrl }]);
  for (const notify of [true, false]) {
    const changed = desktopUI("translate", dualSlots());
    changed.clear();
    if (notify) changed.baseInput.emit("input", proUrl);
    else changed.baseInput.value = proUrl;
    await changed.submit(false);
    assert.deepEqual(changed.requests, [{ translateEngineMode: "deepl", translateCustomBaseUrl: proUrl }]);
  }
});

test("Desktop: footer names the primary model first and distinguishes a separate translation engine", () => {
  const { context, state, footer } = desktopUI();
  Object.assign(state, { usingCustomEngine: true, modelName: "primary-llm" });
  state.prefs.nextPromptEnabled = true;
  context.updateFooterButtonDot();
  assert.equal(footer.get("mgy-desktop-ai-tag").textContent, "AI · primary-llm");
  assert.match(footer.get("mgy-desktop-ai-btn").title, /Primary: primary-llm\nTranslation: Bing Translate/);
  state.prefs.nextPromptEnabled = false;
  context.updateFooterButtonDot();
  assert.equal(footer.get("mgy-desktop-ai-tag").textContent, "AI · Bing Translate");
  assert.doesNotMatch(footer.get("mgy-desktop-ai-btn").title, /primary-llm/);
});

test("PWA: credentials heading and form hide and reappear together", () => {
  assert.match(read("index.html"), /id="ai-engine-form-title"[^>]*>凭据与接口</);
  const { change, get } = webUI();
  for (const mode of ["bing_translate", "deepl", "google_translate", "openai"]) {
    change(mode);
    assert.equal(get("ai-engine-form-title").hidden, mode.endsWith("_translate"));
    assert.equal(get("ai-engine-form").hidden, get("ai-engine-form-title").hidden);
  }
});

test("PWA: rendered log labels omit empty and duplicate names, keeping distinct models escaped", async () => {
  const entries = [
    { provider: "Bing Translate", model: "Bing Translate" },
    { provider: "Bing Translate", model: " bing translate " },
    { provider: "Bing Translate", model: "" },
    { model: "OnlyModel" },
    { engineMode: "openai", model: "<custom>" },
  ];
  const body = { querySelectorAll: () => [], querySelector: () => null };
  const overlay = new Element();
  overlay.querySelector = () => body;
  const context = {
    window: {}, URLSearchParams, document: { getElementById: () => overlay },
    fetch: async () => response({ entries }),
  };
  vm.runInNewContext(read("js/shared/ai_assist_extras.js"), context);
  await context.window.MgyAIAssistExtras.openTranslationLogsModal();
  await new Promise((resolve) => setImmediate(resolve));
  const rows = body.innerHTML.split("\n").filter((line) => line.includes("(cache ")).map((line) => line.trim().split(" · ")[0]);
  assert.deepEqual(rows, ["Bing Translate", "Bing Translate", "Bing Translate", "OnlyModel", "openai / &lt;custom&gt;"]);
});

test("PWA: remounting translation panel during in-flight save syncs newly saved mode when draft is clean", async () => {
  const initial = fixture();
  initial.prefs.translateEngineMode = "bing_translate";
  const panel = webUI("translate", initial);
  panel.change("google_translate");

  let finishPatch;
  const saved = fixture();
  saved.prefs.translateEngineMode = "google_translate";
  saved.translateModelName = "Google Translate";
  panel.context.fetch = (_, options) => {
    if (options && options.method === "POST") {
      return new Promise((resolve) => { finishPatch = resolve; });
    }
    return Promise.resolve(response(initial));
  };

  const pending = panel.submit(true);
  panel.context.window.AIAssist.unmountEngineSubpage();
  panel.context.window.AIAssist.mountEngineSubpage("translate");
  finishPatch(response({ ...saved, testOk: true, testMessage: "Google Translate · 你好世界" }));
  await pending;

  assert.equal(panel.select.value, "google_translate");
  assert.equal(panel.get("settings-ai-engine-draft-note").hidden, false);
});

test("PWA: MT-only catalog hides primary draft note", () => {
  const initial = { ...fixture(), providers: providers.filter((spec) => spec.translationOnly) };
  const panel = webUI("assist", initial);
  assert.equal(panel.get("settings-ai-engine-draft-note").hidden, true);
});

test("PWA: late prefs GET cannot poison shared cache after a newer POST save", async () => {
  let resolveSlowGet;
  const stale = fixture();
  stale.prefs.translateEngineMode = "bing_translate";
  const fresh = fixture();
  fresh.prefs.translateEngineMode = "deepl";
  const context = {
    window: {},
    document: { readyState: "complete", getElementById: () => null },
    Date,
    fetch: () => new Promise((resolve) => { resolveSlowGet = resolve; }),
  };
  vm.runInNewContext(read("js/shared/ai_assist_extras.js"), context);
  const slowGet = context.window.__MGY_FETCH_AI_PREFS__(true);
  context.window.__MGY_AI_PREFS_GEN__ = (context.window.__MGY_AI_PREFS_GEN__ || 0) + 1;
  context.window.__MGY_AI_PREFS_CACHE__ = { data: fresh, at: Date.now() };
  context.window.__MGY_AI_PREFS_PROMISE__ = null;
  resolveSlowGet(response(stale));
  await slowGet;
  const cached = await context.window.__MGY_FETCH_AI_PREFS__(false);
  assert.equal(cached.prefs.translateEngineMode, "deepl");
});

for (const create of [webUI, desktopUI]) {
  test(`${create.name}: active path-based DeepL proxy preserves path on clear and validates target slot on blank save`, async () => {
    const proxyUrl = "https://proxy.example/deepl/v2";
    const initial = fixture();
    initial.savedKeySlots = { "deepl|https://proxy.example": "***proxy" };
    Object.assign(initial.prefs, { translateEngineMode: "deepl", translateCustomBaseUrl: proxyUrl });
    const panel = create("translate", initial);
    panel.baseInput.emit("input", "");
    await panel.submit(false);
    assert.equal(panel.requests.length, 0);
    assert.match(panel.feedback.textContent, /DeepL.*API Key.*(必填|Required)/);
    if (panel.get) panel.get("btn-ai-engine-key-clear").emit("click");
    else {
      panel.clear();
      await panel.submit(false);
    }
    assert.deepEqual(panel.requests, [{ translateEngineMode: "deepl", translateCustomBaseUrl: proxyUrl, translateCustomApiKey: "" }]);
  });

  test(`${create.name}: translation providers are grouped into 4 categories and openai_mt shows progressive protocol with Base URL & Model ID validation`, async () => {
    const panel = create("translate", fixture());
    // Inherit option + 4 categorized optgroups
    const groups = panel.select.children.filter((el) => el.tagName === "OPTGROUP");
    assert.equal(groups.length, 4);
    assert.deepEqual(
      groups.map((g) => g.children.map((o) => o.value)),
      [
        ["bing_translate", "google_translate"],
        ["deepl", "deeplx", "libretranslate", "youdao"],
        ["openai_mt"],
        ["openai", "builtin"],
      ],
    );
    const isProtoHidden = () => (panel.get ? panel.get("ai-engine-protocol-field").hidden : panel.proto.style.display === "none");
    // Hidden by default on bing_translate and openai
    assert.equal(isProtoHidden(), true);
    panel.change("openai");
    assert.equal(isProtoHidden(), true);
    // Switching to openai_mt restores profile (baseUrl, model, protocol) and reveals progressive protocol field
    panel.change("openai_mt");
    assert.equal(isProtoHidden(), false);
    assert.equal(panel.baseInput.value, "http://127.0.0.1:8000/v1");
    assert.equal(panel.modelInput.value, "hy-mt2-7b");
    const protoSel = panel.get ? panel.get("settings-ai-protocol-select") : panel.protoSelect;
    assert.equal(protoSel.value, "direct_mt");
    // Model fetch IS allowed for openai_mt without API key
    if (panel.get) {
      assert.equal(panel.get("btn-ai-fetch-models").hidden, false);
      await panel.context.fetchRemoteModelsWeb();
    } else {
      assert.equal(panel.model.style.display, "block");
      await panel.model.firstElementChild.lastElementChild.emit("click");
    }
    assert.equal(panel.requests.pop(), "models");
    // Missing Model ID blocks save
    panel.modelInput.emit("input", "");
    await panel.submit(false);
    assert.equal(panel.requests.length, 0);
    assert.match(panel.feedback.textContent, /Model ID.*(必填|Required)/);
    // Missing Base URL blocks save
    panel.modelInput.emit("input", "hy-mt2-7b");
    panel.baseInput.emit("input", "");
    await panel.submit(false);
    assert.equal(panel.requests.length, 0);
    assert.match(panel.feedback.textContent, /Base URL.*(必填|Required)/);
    // Valid Base URL + Model ID + protocol without API key succeeds and sends translationProtocol
    panel.baseInput.emit("input", "http://127.0.0.1:8000/v1");
    protoSel.emit("change", "minimal_prompt");
    await panel.submit(true);
    assert.deepEqual(panel.requests[0], {
      translateEngineMode: "openai_mt",
      translateCustomBaseUrl: "http://127.0.0.1:8000/v1",
      translateCustomModel: "hy-mt2-7b",
      translationProtocol: "minimal_prompt",
      testConnection: true,
      testTarget: "translate",
    });
    // Switching back to openai hides protocol field and omits translationProtocol from patch
    panel.change("openai");
    assert.equal(isProtoHidden(), true);
    await panel.submit(false);
    assert.equal("translationProtocol" in panel.requests[1], false);
  });

  test(`${create.name}: Youdao shows dual AppKey/AppSecret inputs, validates partial pairs, and packs credentials`, async () => {
    const panel = create("translate", fixture());
    const isAppIdHidden = () => (panel.get ? panel.get("ai-engine-appid-field").hidden : panel.appId.style.display === "none");
    const appIdEl = panel.get ? panel.get("settings-ai-app-id") : panel.appIdInput;
    assert.equal(isAppIdHidden(), true);
    panel.change("youdao");
    assert.equal(isAppIdHidden(), false);
    assert.equal(panel.baseInput.value, "https://openapi.youdao.com");
    // Missing both blocks save
    await panel.submit(false);
    assert.equal(panel.requests.length, 0);
    assert.match(panel.feedback.textContent, /(应用 ID|App ID)/);
    // Partial (only AppKey) blocks save
    appIdEl.emit("input", "4f8c1d9e2a7b3056");
    await panel.submit(false);
    assert.equal(panel.requests.length, 0);
    // Both filled packs into appKey:appSecret
    panel.keyInput.emit("input", "K9pQx7mR2vL8nT4w");
    await panel.submit(true);
    assert.deepEqual(panel.requests[0], {
      translateEngineMode: "youdao",
      translateCustomBaseUrl: "https://openapi.youdao.com",
      translateCustomApiKey: "4f8c1d9e2a7b3056:K9pQx7mR2vL8nT4w",
      testConnection: true,
      testTarget: "translate",
    });
    // Switching away hides AppKey input
    panel.change("deepl");
    assert.equal(isAppIdHidden(), true);
  });
}
