import assert from "node:assert/strict";
import { readBundledAsset } from "./test_asset_loader.mjs";
import fs from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const require = createRequire(import.meta.url);
const pushChannelsSource = fs.readFileSync(path.join(__dirname, "js/push_channels.js"), "utf8");
const indexHtml = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
const styleCss = readBundledAsset(path.join(__dirname, "style.css"));

function plain(val) {
  return JSON.parse(JSON.stringify(val));
}

function loadPushChannels({ translateFn = (s) => s, fetchMock = null, lang = "en" } = {}) {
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
    Error,
    URL,
    JSON,
    encodeURIComponent,
    setTimeout,
    clearTimeout,
    t: translateFn,
    I18n: { getLanguage: () => lang },
    fetch: fetchMock || (() => Promise.resolve({ ok: true, json: async () => ({ channels: [] }) })),
    document: {
      getElementById: () => null,
      querySelector: () => null,
      querySelectorAll: () => [],
      createDocumentFragment: () => ({ appendChild: () => {} }),
      createElement: () => ({}),
    },
    addEventListener: () => {},
  };
  sandbox.window = sandbox;
  sandbox.globalThis = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(pushChannelsSource, sandbox, { filename: "web/js/push_channels.js" });
  return sandbox.window.PushChannels;
}

function createMockDocument() {
  let innerHtmlWrites = 0;
  function makeNode(tag) {
    const attrs = new Map();
    const listeners = new Map();
    const children = [];
    const node = {
      tagName: tag.toUpperCase(),
      className: "",
      textContent: "",
      type: "",
      checked: false,
      disabled: false,
      title: "",
      children,
      set innerHTML(_v) {
        innerHtmlWrites++;
        throw new Error("innerHTML must never be used in push_channels.js");
      },
      get innerHTML() {
        return "";
      },
      setAttribute(k, v) {
        attrs.set(k, String(v));
      },
      getAttribute(k) {
        return attrs.has(k) ? attrs.get(k) : null;
      },
      appendChild(child) {
        children.push(child);
        return child;
      },
      addEventListener(ev, fn) {
        if (!listeners.has(ev)) listeners.set(ev, []);
        listeners.get(ev).push(fn);
      },
      dispatch(ev, eventObj = {}) {
        const list = listeners.get(ev) || [];
        for (const fn of list) fn(eventObj);
      },
    };
    return node;
  }
  return {
    createElement: makeNode,
    getInnerHtmlWrites: () => innerHtmlWrites,
  };
}

function collectTextNodes(node, out = []) {
  if (!node) return out;
  if (node.textContent) out.push(node.textContent);
  if (Array.isArray(node.children)) {
    for (const child of node.children) collectTextNodes(child, out);
  }
  return out;
}

function findNode(node, predicate) {
  if (!node) return null;
  if (predicate(node)) return node;
  if (Array.isArray(node.children)) {
    for (const child of node.children) {
      const hit = findNode(child, predicate);
      if (hit) return hit;
    }
  }
  return null;
}

test("buildChannelPayload constructs Bark, Feishu, DingTalk, Telegram, and Webhook payloads cleanly", () => {
  const PC = loadPushChannels();

  const barkPayload = PC.buildChannelPayload({
    type: "bark",
    name: "  My iPhone Bark  ",
    enabled: true,
    lang: "zh-CN",
    events: ["action", "proceed", "complete", "stall", "quota", "cockpit"],
    url: "  https://api.day.app/AbCd1234  ",
    encryption_key: "12345678901234567890123456789012",
    group: "Antigravity",
    icon_url: "https://example.com/icon.png",
    auto_recall: true,
    click_mode: "app",
    web_base_url: "https://mgy.example.com",
  });
  assert.deepEqual(plain(barkPayload), {
    type: "bark",
    name: "My iPhone Bark",
    enabled: true,
    lang: "zh",
    events: [],
    web_base_url: "https://mgy.example.com",
    url: "https://api.day.app/AbCd1234",
    encryption_key: "12345678901234567890123456789012",
    clear_encryption_key: false,
    group: "Antigravity",
    icon_url: "https://example.com/icon.png",
    auto_recall: true,
    click_mode: "app",
  });

  const feishuPayload = PC.buildChannelPayload({
    type: "feishu",
    name: "On-call Feishu",
    lang: "en",
    events: ["complete", "action"],
    url: "https://open.feishu.cn/open-apis/bot/v2/hook/abc",
    secret: "sec-123",
    web_base_url: "",
  });
  assert.deepEqual(plain(feishuPayload), {
    type: "feishu",
    name: "On-call Feishu",
    enabled: true,
    lang: "en",
    events: ["action", "complete"],
    web_base_url: "",
    url: "https://open.feishu.cn/open-apis/bot/v2/hook/abc",
    secret: "sec-123",
    clear_secret: false,
  });

  const telegramPayload = PC.buildChannelPayload({
    type: "telegram",
    name: "Ops Bot",
    lang: "ja",
    events: ["quota", "stall"],
    bot_token: "12345:AAABBB",
    chat_id: "-100998877",
    web_base_url: "https://web.example.com",
  });
  assert.deepEqual(plain(telegramPayload), {
    type: "telegram",
    name: "Ops Bot",
    enabled: true,
    lang: "ja",
    events: ["stall", "quota"],
    web_base_url: "https://web.example.com",
    chat_id: "-100998877",
    bot_token: "12345:AAABBB",
    clear_bot_token: false,
  });
});

test("buildChannelPayload preserves secrets when left blank and honors explicit clear_* flags + draft test id", () => {
  const PC = loadPushChannels();
  const existingBark = {
    id: "ch-bark-1",
    type: "bark",
    name: "iPhone",
    enabled: false,
    has_url: true,
    has_encryption_key: true,
  };

  // Blank url & blank encryption_key without clear flag -> neither sent (gateway preserves stored secrets)
  const preserved = PC.buildChannelPayload(
    {
      type: "bark",
      name: "iPhone Renamed",
      url: "",
      encryption_key: "",
      clear_encryption_key: false,
      events: ["action"],
      group: "Work",
      auto_recall: false,
      click_mode: "web",
      web_base_url: "https://mgy.example.com",
    },
    existingBark,
    { includeId: true }
  );
  assert.equal(preserved.id, "ch-bark-1");
  assert.equal(preserved.enabled, false);
  assert.equal("url" in preserved, false);
  assert.equal("encryption_key" in preserved, false);
  assert.equal("clear_encryption_key" in preserved, false);

  // Explicit clear_encryption_key when input is empty
  const clearedEnc = PC.buildChannelPayload(
    {
      type: "bark",
      name: "iPhone",
      url: "",
      encryption_key: "",
      clear_encryption_key: true,
      events: [],
    },
    existingBark
  );
  assert.equal(clearedEnc.clear_encryption_key, true);
  assert.equal("encryption_key" in clearedEnc, false);

  // Explicit clear_secret for webhook & clear_bot_token for telegram
  const clearedSecret = PC.buildChannelPayload({
    type: "webhook",
    name: "Custom Hook",
    url: "",
    secret: "",
    clear_secret: true,
  });
  assert.equal(clearedSecret.clear_secret, true);
  assert.equal("secret" in clearedSecret, false);

  const clearedBot = PC.buildChannelPayload({
    type: "telegram",
    name: "TG",
    chat_id: "12345",
    bot_token: "",
    clear_bot_token: true,
  });
  assert.equal(clearedBot.clear_bot_token, true);
  assert.equal("bot_token" in clearedBot, false);

  // buildTogglePayload sends minimal { enabled } so gateway uses isToggleOnlyInput fast path
  const togglePayload = PC.buildTogglePayload(
    {
      id: "ch-1",
      type: "bark",
      name: "My Bark",
      enabled: true,
      has_url: true,
      has_encryption_key: true,
      group: "Antigravity",
      auto_recall: true,
      click_mode: "auto",
      events: ["action", "complete"],
      web_base_url: "https://mgy.example.com",
    },
    false
  );
  assert.deepEqual(plain(togglePayload), { enabled: false });
});

test("validateChannelDraft enforces required fields, valid URLs, and edit-time secret preservation", () => {
  const PC = loadPushChannels();

  assert.deepEqual(plain(PC.validateChannelDraft({ type: "bark", name: "  ", url: "https://api.day.app/k" })), {
    ok: false,
    errorKey: "请填写渠道名称",
  });
  assert.deepEqual(plain(PC.validateChannelDraft({ type: "bark", name: "Bark", url: "" })), {
    ok: false,
    errorKey: "请填写有效的推送地址",
  });
  assert.deepEqual(plain(PC.validateChannelDraft({ type: "bark", name: "Bark", url: "javascript:alert(1)" })), {
    ok: false,
    errorKey: "请填写有效的推送地址",
  });
  assert.deepEqual(
    plain(
      PC.validateChannelDraft({ type: "bark", name: "Bark", url: "https://api.day.app/abc", web_base_url: "not-a-url" })
    ),
    { ok: false, errorKey: "请填写有效的推送地址" }
  );

  // Bark accepts bare device keys and comma-separated multi-device targets (aligned with backend)
  assert.deepEqual(plain(PC.validateChannelDraft({ type: "bark", name: "Bark Key", url: "MyDeviceKey_12345" })), { ok: true });
  assert.deepEqual(plain(PC.validateChannelDraft({ type: "bark", name: "Bark Multi", url: "KeyOne,KeyTwo" })), { ok: true });
  assert.deepEqual(
    plain(PC.validateChannelDraft({ type: "bark", name: "Bark Multi URL", url: "https://api.day.app/K1,https://bark.example.com/K2" })),
    { ok: true }
  );
  assert.deepEqual(plain(PC.validateChannelDraft({ type: "bark", name: "Bark Bad", url: "bad key with spaces" })), {
    ok: false,
    errorKey: "请填写有效的推送地址",
  });

  // Editing existing Bark with stored URL allows blank URL
  assert.deepEqual(
    plain(
      PC.validateChannelDraft(
        { type: "bark", name: "Bark", url: "" },
        { id: "c1", type: "bark", has_url: true }
      )
    ),
    { ok: true }
  );

  // Switching provider type while editing requires entering a new URL
  assert.deepEqual(
    plain(
      PC.validateChannelDraft(
        { type: "feishu", name: "Switched", url: "" },
        { id: "c1", type: "bark", has_url: true }
      )
    ),
    { ok: false, errorKey: "请填写有效的推送地址" }
  );

  // Telegram validation
  assert.deepEqual(plain(PC.validateChannelDraft({ type: "telegram", name: "TG", bot_token: "", chat_id: "-1001" })), {
    ok: false,
    errorKey: "请填写 Bot Token 与 Chat ID",
  });
  assert.deepEqual(plain(PC.validateChannelDraft({ type: "telegram", name: "TG", bot_token: "tok", chat_id: "" })), {
    ok: false,
    errorKey: "请填写 Bot Token 与 Chat ID",
  });
  assert.deepEqual(
    plain(
      PC.validateChannelDraft(
        { type: "telegram", name: "TG", bot_token: "", chat_id: "-1001", clear_bot_token: false },
        { id: "tg1", type: "telegram", has_bot_token: true }
      )
    ),
    { ok: true }
  );
  assert.deepEqual(
    plain(
      PC.validateChannelDraft(
        { type: "telegram", name: "TG", bot_token: "", chat_id: "-1001", clear_bot_token: true },
        { id: "tg1", type: "telegram", has_bot_token: true }
      )
    ),
    { ok: false, errorKey: "请填写 Bot Token 与 Chat ID" }
  );
});

test("toggleEventSelection toggles chips in canonical order and keeps at least one event active", () => {
  const PC = loadPushChannels();

  assert.deepEqual(plain(PC.normalizeSelectedEvents([])), ["action", "proceed", "complete", "stall", "quota", "cockpit"]);
  const afterRemove = PC.toggleEventSelection([], "cockpit");
  assert.deepEqual(plain(afterRemove), ["action", "proceed", "complete", "stall", "quota"]);

  const afterAdd = PC.toggleEventSelection(afterRemove, "cockpit");
  assert.deepEqual(plain(afterAdd), ["action", "proceed", "complete", "stall", "quota", "cockpit"]);

  // Cannot remove the last remaining event
  const single = PC.toggleEventSelection(["action"], "action");
  assert.deepEqual(plain(single), ["action"]);
});

test("getChannelBadges, formatChannelSummary, and formatEnabledCount cover all provider combinations", () => {
  const PC = loadPushChannels();

  const barkBadges = PC.getChannelBadges({
    type: "bark",
    source: "store",
    has_encryption_key: true,
    auto_recall: true,
    click_mode: "web",
    web_base_url: "https://mgy.example.com",
  });
  assert.deepEqual(
    Array.from(barkBadges, (b) => b.key),
    ["E2EE", "自动撤回", "Web 跳转"]
  );

  const envDingBadges = PC.getChannelBadges({
    type: "dingtalk",
    source: "env",
    has_secret: true,
  });
  assert.deepEqual(
    Array.from(envDingBadges, (b) => b.key),
    ["环境变量", "已加签"]
  );

  assert.equal(
    PC.formatChannelSummary({
      type: "bark",
      url_masked: "https://api.day.app/****9xYz",
      events: [],
    }),
    "api.day.app/****9xYz · 全部事件"
  );

  assert.equal(
    PC.formatChannelSummary({
      type: "telegram",
      chat_id: "-100****89",
      events: ["action", "quota"],
    }),
    "chat: -100****89 · 审批 / 提问 · 低额度预警"
  );

  const countEn = PC.formatEnabledCount(
    [{ enabled: true }, { enabled: true }, { enabled: false }, { enabled: true }],
    (k) => (k === "已启用" ? "Enabled" : k)
  );
  assert.deepEqual(plain(countEn), { enabled: 3, total: 4, text: "Enabled 3 / 4" });
  assert.equal(PC.normalizeChannelLang("zh-CN"), "zh");
  assert.equal(PC.normalizeChannelLang("zh-TW"), "zh-Hant");
  assert.equal(PC.normalizeChannelLang("pt"), "pt-BR");
  assert.equal(PC.normalizeChannelLang("it-IT"), "it");
  assert.equal(PC.normalizeChannelLang("pl-PL"), "pl");
  assert.equal(PC.normalizeChannelLang("ar-SA"), "ar");
  assert.equal(PC.normalizeChannelLang("ar"), "ar");
  assert.equal(PC.normalizeChannelLang("uk-UA"), "uk");
  assert.equal(PC.normalizeChannelLang("uk"), "uk");
  assert.equal(PC.normalizeChannelLang("he-IL"), "he");
  assert.equal(PC.normalizeChannelLang("he"), "he");
  assert.equal(PC.normalizeChannelLang("iw-IL"), "he");
  assert.equal(PC.normalizeChannelLang("iw"), "he");
  assert.equal(PC.normalizeChannelLang("ms-MY"), "ms");
  assert.equal(PC.normalizeChannelLang("ms"), "ms");
});

test("buildChannelRowElement is strictly XSS-safe (never uses innerHTML) and isolates env/action controls", () => {
  const PC = loadPushChannels();
  const mockDoc = createMockDocument();

  const xssName = '<img src=x onerror="alert(1)"><script>boom()</script>';
  const xssUrl = 'https://evil.test/"><svg onload=alert(2)>';
  let edited = null;
  let tested = null;
  let toggled = null;

  const storeRow = PC.buildChannelRowElement(
    {
      id: "ch-xss",
      type: "feishu",
      name: xssName,
      enabled: true,
      source: "store",
      has_secret: true,
      url_masked: xssUrl,
      events: ["action"],
    },
    {
      onEdit: (ch) => { edited = ch.id; },
      onTest: (ch) => { tested = ch.id; },
      onToggle: (ch, val) => { toggled = [ch.id, val]; },
    },
    mockDoc
  );

  assert.equal(mockDoc.getInnerHtmlWrites(), 0);
  const texts = collectTextNodes(storeRow);
  assert.ok(texts.includes(xssName), "XSS payload must be stored verbatim in textContent");
  assert.ok(texts.some((t) => t.includes(xssUrl.replace(/^https:\/\//, ""))), "URL must be plain textContent");

  const mainBtn = findNode(storeRow, (n) => n.className === "push-ch-row-main");
  const testBtn = findNode(storeRow, (n) => n.className === "push-ch-test-btn");
  const toggleEl = findNode(storeRow, (n) => n.className === "ios-switch-input");
  assert.ok(mainBtn && testBtn && toggleEl);
  assert.equal(toggleEl.disabled, false);

  mainBtn.dispatch("click");
  testBtn.dispatch("click", { stopPropagation: () => {} });
  toggleEl.checked = false;
  toggleEl.dispatch("change", { stopPropagation: () => {} });

  assert.equal(edited, "ch-xss");
  assert.equal(tested, "ch-xss");
  assert.deepEqual(toggled, ["ch-xss", false]);

  // Env channel switch is toggleable while config/delete remain read-only
  let envToggled = null;
  const envRow = PC.buildChannelRowElement(
    {
      id: "env-bark",
      type: "bark",
      name: "Env Bark",
      enabled: true,
      source: "env",
      url_masked: "https://api.day.app/****",
    },
    {
      onToggle: (ch, val) => { envToggled = [ch.id, val]; },
    },
    mockDoc
  );
  const envToggle = findNode(envRow, (n) => n.className === "ios-switch-input");
  assert.equal(envToggle.disabled, false);
  envToggle.checked = false;
  envToggle.dispatch("change", { stopPropagation: () => {} });
  assert.deepEqual(envToggled, ["env-bark", false]);
});

test("static contract guards: zero innerHTML in push_channels.js, zero magenta hex in .push-ch-* CSS, script order in index.html", () => {
  assert.equal(
    /\.innerHTML\b/.test(pushChannelsSource),
    false,
    "web/js/push_channels.js must never use innerHTML"
  );

  const cssStart = styleCss.indexOf(".push-ch-section-header");
  assert.ok(cssStart > 0, "web/style.css must define .push-ch-* styles");
  const pushChCss = styleCss.slice(cssStart);
  assert.equal(
    /#(?:BF5AF2|9333EA|A855F7|C026D3|D946EF|EC4899|FF00FF)\b/i.test(pushChCss),
    false,
    "push-ch CSS must never contain magenta/fuchsia/neon-purple colors"
  );
  assert.ok(pushChCss.includes(".push-ch-avatar.provider-discord"), "CSS must define Discord avatar style");
  assert.ok(pushChCss.includes("#5865f2"), "Discord avatar must use Indigo #5865f2");
  assert.ok(pushChCss.includes(".push-ch-avatar.provider-slack"), "CSS must define Slack avatar style");
  assert.ok(pushChCss.includes("#2eb67d"), "Slack avatar must use Emerald #2eb67d");

  assert.ok(indexHtml.includes('id="push-channels-list"'));
  assert.ok(indexHtml.includes('id="btn-add-push-channel"'));
  assert.ok(indexHtml.includes('id="push-channel-dialog"'));
  for (const chType of ["bark", "feishu", "dingtalk", "telegram", "discord", "slack", "webhook"]) {
    assert.ok(indexHtml.includes(`data-channel-type="${chType}"`), `index.html missing tab for ${chType}`);
  }
  assert.ok(indexHtml.includes('data-channel-type="webhook" data-i18n-skip="1">Webhook</button>'));
  assert.ok(indexHtml.includes('<option value="ar" data-i18n-skip="1">العربية</option>'));
  assert.ok(indexHtml.includes('<option value="uk" data-i18n-skip="1">Українська</option>'));
  assert.ok(indexHtml.includes('<option value="he" data-i18n-skip="1">עברית</option>'));
  assert.ok(indexHtml.includes('<option value="ms" data-i18n-skip="1">Bahasa Melayu</option>'));
  const pushScriptIdx = indexHtml.indexOf('<script defer src="/js/push_channels.js?v=8"></script>');
  const initScriptIdx = indexHtml.indexOf('<script defer src="/js/init.js?');
  assert.ok(pushScriptIdx > 0 && initScriptIdx > pushScriptIdx, "push_channels.js must load right before init.js");

  // CommonJS export works seamlessly in Node environments too
  const cjsApi = require(path.join(__dirname, "js/push_channels.js"));
  assert.equal(typeof cjsApi.buildChannelPayload, "function");
  assert.equal(typeof cjsApi.validateChannelDraft, "function");
});

test("REST refresh, inline toggleChannelEnabled, and testChannelById wire correct endpoints and rollback on failure", async () => {
  const calls = [];
  let putShouldFail = false;
  const PC = loadPushChannels({
    fetchMock: async (url, opts = {}) => {
      calls.push({ url: String(url), method: opts.method || "GET", body: opts.body ? JSON.parse(opts.body) : null });
      if (String(url) === "/api/v1/push/channels" && (!opts.method || opts.method === "GET")) {
        return {
          ok: true,
          status: 200,
          json: async () => ({
            channels: [
              { id: "c1", type: "bark", name: "Bark 1", enabled: true, source: "store", has_url: true },
              { id: "env1", type: "feishu", name: "Env Feishu", enabled: true, source: "env", has_url: true },
            ],
          }),
        };
      }
      if (String(url) === "/api/v1/push/channels/env1" && opts.method === "PUT") {
        const parsed = JSON.parse(opts.body);
        return { ok: true, status: 200, json: async () => ({ channel: { id: "env1", type: "feishu", name: "Env Feishu", source: "env", has_url: true, ...parsed } }) };
      }
      if (String(url) === "/api/v1/push/channels/c1" && opts.method === "PUT") {
        if (putShouldFail) {
          return { ok: false, status: 403, json: async () => ({ error: "forbidden on lan" }) };
        }
        const parsed = JSON.parse(opts.body);
        return { ok: true, status: 200, json: async () => ({ channel: { id: "c1", source: "store", ...parsed } }) };
      }
      if (String(url) === "/api/v1/push/channels/c1/test" && opts.method === "POST") {
        return { ok: true, status: 200, json: async () => ({ status: "ok", message: "sent" }) };
      }
      return { ok: false, status: 404, json: async () => ({ error: "not found" }) };
    },
  });

  const loaded = await PC.refresh();
  assert.equal(loaded.length, 2);

  // Toggling an env channel sends minimal toggle-only PUT {enabled}
  const envToggleRes = await PC.toggleChannelEnabled("env1", false);
  assert.equal(envToggleRes, true);
  assert.equal(calls.length, 2);
  assert.equal(calls[1].method, "PUT");
  assert.equal(calls[1].url, "/api/v1/push/channels/env1");
  assert.deepEqual(calls[1].body, { enabled: false });

  // Toggling a store channel calls PUT without secret fields
  const okToggle = await PC.toggleChannelEnabled("c1", false);
  assert.equal(okToggle, true);
  assert.equal(calls[2].method, "PUT");
  assert.equal(calls[2].url, "/api/v1/push/channels/c1");
  assert.equal(calls[2].body.enabled, false);
  assert.equal("url" in calls[2].body, false);

  // Failed PUT rolls back cached enabled state
  putShouldFail = true;
  const fakeCheckbox = { checked: true, disabled: false };
  const failToggle = await PC.toggleChannelEnabled("c1", true, fakeCheckbox);
  assert.equal(failToggle, false);
  assert.equal(fakeCheckbox.checked, false);
  assert.equal(fakeCheckbox.disabled, false);

  // Test push endpoint
  const testRes = await PC.testChannelById("c1");
  assert.equal(testRes.ok, true);
  assert.equal(calls[calls.length - 1].url, "/api/v1/push/channels/c1/test");
  assert.equal(calls[calls.length - 1].method, "POST");
});

test("init() defers network fetch when Alerts subpage is hidden on boot", async () => {
  let fetchCount = 0;
  const PC = loadPushChannels({
    fetchMock: async () => {
      fetchCount++;
      return { ok: true, status: 200, json: async () => ({ channels: [] }) };
    },
  });
  await PC.init();
  assert.equal(fetchCount, 0, "init() should not fetch channels while Alerts subpage is hidden");
});

test("mute_app_push_when_external_active toggle is opt-in, hidden by default for legacy gateways, and wired via PushAlertPrefs", () => {
  const initSource = readBundledAsset(path.join(__dirname, "js/init.js"));

  // HTML structure inside #settings-sub-alerts
  const alertsStart = indexHtml.indexOf('id="settings-sub-alerts"');
  const alertsEnd = indexHtml.indexOf('id="settings-sub-ai-assist"');
  assert.ok(alertsStart > 0 && alertsEnd > alertsStart, "expected #settings-sub-alerts section");
  const alertsHtml = indexHtml.slice(alertsStart, alertsEnd);
  assert.ok(
    alertsHtml.includes('id="settings-alert-mute-app-external-wrap" class="ios-grouped-section compact-subpanel hidden"'),
    "mute toggle wrapper must start hidden for backward compatibility with older gateways"
  );
  assert.ok(
    alertsHtml.includes('id="settings-alert-mute-app-external" data-alert-key="mute_app_push_when_external_active"'),
    "mute toggle checkbox must use data-alert-key=mute_app_push_when_external_active"
  );
  assert.ok(alertsHtml.includes('data-i18n="外部渠道启用时关闭 App 通知"'));
  assert.ok(
    alertsHtml.includes('data-i18n="有匹配当前事件的已启用外部渠道时暂停 APNs / FCM 推送，避免重复提醒；外部渠道关闭或未订阅该事件时自动恢复"')
  );

  // init.js keeps alertKeys count pure (does not mix opt-in mute switch into category summary count)
  const alertKeysMatch = initSource.match(/const alertKeys = \[([\s\S]*?)\];/);
  assert.ok(alertKeysMatch, "expected alertKeys array in web/js/init.js");
  assert.equal(
    alertKeysMatch[1].includes("mute_app_push_when_external_active"),
    false,
    "mute_app_push_when_external_active must not be included in alertKeys summary list"
  );
  // Backward-compat presence check and default-false checkbox sync
  assert.match(initSource, /muteAppPushSupported\s*=\s*typeof data\.mute_app_push_when_external_active === "boolean"/);
  assert.match(initSource, /muteAppWrap\.classList\.toggle\("hidden",\s*!muteAppPushSupported\)/);
  assert.match(initSource, /muteAppInput\.checked\s*=\s*currentAlertPrefs\.mute_app_push_when_external_active === true/);
});

test("provider avatar badges and empty-name fallback localize across zh-CN, zh-Hant, and non-ZH locales", () => {
  const dict = { "飞书": "Feishu / Lark", "钉钉": "DingTalk", "通用 Webhook": "Generic Webhook", "编辑": "Edit", "测试": "Test", "全部事件": "All events" };
  const enPC = loadPushChannels({ lang: "en", translateFn: (k) => dict[k] || k });
  assert.equal(enPC.getProviderBadge("feishu"), "FS");
  assert.equal(enPC.getProviderBadge("dingtalk"), "DT");
  assert.equal(enPC.getProviderBadge("bark"), "B");
  assert.equal(enPC.getProviderBadge("telegram"), "TG");
  assert.equal(enPC.getProviderBadge("webhook"), "WH");

  const zhHansPC = loadPushChannels({ lang: "zh-CN" });
  assert.equal(zhHansPC.getProviderBadge("feishu"), "飞");
  assert.equal(zhHansPC.getProviderBadge("dingtalk"), "钉");

  const zhHantPC = loadPushChannels({ lang: "zh-Hant" });
  assert.equal(zhHantPC.getProviderBadge("feishu"), "飛");
  assert.equal(zhHantPC.getProviderBadge("dingtalk"), "釘");

  // Empty channel name falls back to translated provider label, never raw Chinese
  const mockDoc = createMockDocument();
  const feishuRow = enPC.buildChannelRowElement(
    { id: "f1", type: "feishu", name: "", enabled: true, source: "store", url_masked: "https://open.feishu.cn/***" },
    {},
    mockDoc
  );
  const avatarNode = findNode(feishuRow, (n) => n.className === "push-ch-avatar provider-feishu");
  const nameNode = findNode(feishuRow, (n) => n.className === "push-ch-name");
  const toggleNode = findNode(feishuRow, (n) => n.className === "ios-switch-input");
  assert.equal(avatarNode.textContent, "FS");
  assert.equal(nameNode.textContent, "Feishu / Lark");
  assert.equal(toggleNode.getAttribute("aria-label"), "Feishu / Lark");

  const dingRow = enPC.buildChannelRowElement(
    { id: "d1", type: "dingtalk", name: "", enabled: true, source: "store", url_masked: "https://oapi.dingtalk.com/***" },
    {},
    mockDoc
  );
  const dingAvatar = findNode(dingRow, (n) => n.className === "push-ch-avatar provider-dingtalk");
  const dingName = findNode(dingRow, (n) => n.className === "push-ch-name");
  assert.equal(dingAvatar.textContent, "DT");
  assert.equal(dingName.textContent, "DingTalk");

  // Discord & Slack badges and fallback names across all locales
  assert.equal(enPC.getProviderBadge("discord"), "DC");
  assert.equal(enPC.getProviderBadge("slack"), "SL");
  assert.equal(zhHansPC.getProviderBadge("discord"), "DC");
  assert.equal(zhHansPC.getProviderBadge("slack"), "SL");
  assert.equal(zhHantPC.getProviderBadge("discord"), "DC");
  assert.equal(zhHantPC.getProviderBadge("slack"), "SL");
});

test("discord & slack payloads, validation, 4-vs-4 locale create split, cross-locale edit fallback, and languagechange sync", () => {
  const PC = loadPushChannels({ lang: "en" });

  // Discord & Slack payloads omit secret, bot_token, chat_id, and Bark-only fields even if present on draft
  const discordPayload = PC.buildChannelPayload({
    type: "discord",
    name: "  Release Discord  ",
    url: "  https://discord.com/api/webhooks/12345/abcdef  ",
    secret: "should-be-ignored",
    clear_secret: true,
    bot_token: "ignored",
    chat_id: "ignored",
    encryption_key: "ignored",
    group: "ignored",
    events: ["action", "complete"],
    lang: "en",
    web_base_url: "https://mgy.example.com",
  });
  assert.deepEqual(plain(discordPayload), {
    type: "discord",
    name: "Release Discord",
    enabled: true,
    lang: "en",
    events: ["action", "complete"],
    web_base_url: "https://mgy.example.com",
    url: "https://discord.com/api/webhooks/12345/abcdef",
  });

  const slackPayload = PC.buildChannelPayload({
    type: "slack",
    name: "Ops Slack",
    url: "https://hooks.slack.com/services/T000/B000/XXXX",
    secret: "ignored",
    events: [],
  });
  assert.deepEqual(plain(slackPayload), {
    type: "slack",
    name: "Ops Slack",
    enabled: true,
    lang: "",
    events: [],
    web_base_url: "",
    url: "https://hooks.slack.com/services/T000/B000/XXXX",
  });

  // Validation for discord & slack: requires valid http(s) URL (not bare key like Bark)
  assert.deepEqual(
    plain(PC.validateChannelDraft({ type: "discord", name: "Discord", url: "https://discord.com/api/webhooks/1/a" })),
    { ok: true }
  );
  assert.deepEqual(
    plain(PC.validateChannelDraft({ type: "slack", name: "Slack", url: "https://hooks.slack.com/services/T/B/X" })),
    { ok: true }
  );
  assert.deepEqual(
    plain(PC.validateChannelDraft({ type: "discord", name: "Discord", url: "bare_key_only" })),
    { ok: false, errorKey: "请填写有效的推送地址" }
  );
  assert.deepEqual(
    plain(
      PC.validateChannelDraft(
        { type: "slack", name: "Slack", url: "" },
        { id: "s1", type: "slack", has_url: true }
      )
    ),
    { ok: true }
  );

  // 4-vs-4 locale split: zh-CN gets domestic 4 (default bark), all 13 non-zh-CN (incl. zh-Hant) get intl 4 (default telegram)
  const zhPC = loadPushChannels({ lang: "zh-CN" });
  assert.equal(zhPC.isZhHansLocale(), true);
  assert.equal(zhPC.getDefaultCreateType(), "bark");
  assert.deepEqual(plain(zhPC.getSelectableProviderTypes(null)), ["bark", "feishu", "dingtalk", "webhook"]);
  assert.ok(zhPC.getEmptyStateDescKey().includes("Bark、飞书、钉钉"));
  assert.ok(zhPC.getProvidersSubtitleKey().includes("Bark、飞书、钉钉"));
  // Cross-locale edit in zh-CN preserves discord / slack / telegram tab
  assert.deepEqual(plain(zhPC.getSelectableProviderTypes("discord")), ["bark", "feishu", "dingtalk", "discord", "webhook"]);
  assert.deepEqual(plain(zhPC.getSelectableProviderTypes("slack")), ["bark", "feishu", "dingtalk", "slack", "webhook"]);
  assert.deepEqual(plain(zhPC.getSelectableProviderTypes("telegram")), ["bark", "feishu", "dingtalk", "telegram", "webhook"]);
  assert.deepEqual(plain(zhPC.getSelectableProviderTypes("bark")), ["bark", "feishu", "dingtalk", "webhook"]);

  for (const intlLang of ["zh-Hant", "en", "ja", "ko", "de", "es", "fr", "id", "pt-BR", "ru", "th", "tr", "vi", "it", "pl", "ar", "uk", "he", "ms"]) {
    const intlPC = loadPushChannels({ lang: intlLang });
    assert.equal(intlPC.isZhHansLocale(), false, `${intlLang} must not be treated as zh-Hans`);
    assert.equal(intlPC.getDefaultCreateType(), "telegram", `${intlLang} default create type must be telegram`);
    assert.deepEqual(
      plain(intlPC.getSelectableProviderTypes(null)),
      ["telegram", "discord", "slack", "webhook"],
      `${intlLang} must expose 4 international create tabs`
    );
    assert.ok(intlPC.getEmptyStateDescKey().includes("Telegram、Discord、Slack"), `${intlLang} empty desc must use intl copy`);
    assert.ok(intlPC.getProvidersSubtitleKey().includes("Telegram、Discord、Slack"), `${intlLang} footer must use intl copy`);
    // Cross-locale edit keeps existing domestic channel editable without data loss
    assert.deepEqual(
      plain(intlPC.getSelectableProviderTypes("feishu")),
      ["telegram", "discord", "slack", "feishu", "webhook"],
      `${intlLang} cross-locale edit must keep feishu tab visible`
    );
    assert.deepEqual(
      plain(intlPC.getSelectableProviderTypes("bark")),
      ["telegram", "discord", "slack", "bark", "webhook"],
      `${intlLang} cross-locale edit must keep bark tab visible`
    );
    assert.deepEqual(
      plain(intlPC.getSelectableProviderTypes("discord")),
      ["telegram", "discord", "slack", "webhook"],
      `${intlLang} in-locale edit stays at 4 tabs`
    );
  }

  // Live DOM + mgy:languagechange re-syncs visible tabs, default create type, footer copy, and search keywords
  let currentLang = "zh-CN";
  const windowListeners = new Map();
  const makeClassList = (initial = []) => {
    const set = new Set(initial);
    return {
      add: (c) => set.add(c),
      remove: (c) => set.delete(c),
      contains: (c) => set.has(c),
      toggle: (c, force) => {
        if (force === undefined) {
          if (set.has(c)) set.delete(c);
          else set.add(c);
        } else if (force) set.add(c);
        else set.delete(c);
      },
    };
  };
  const makeEl = (id, attrs = {}) => {
    const attrMap = new Map(Object.entries(attrs));
    const el = {
      id,
      value: "",
      checked: false,
      disabled: false,
      hidden: false,
      open: false,
      placeholder: "",
      textContent: "",
      children: [],
      classList: makeClassList(id === "push-channels-providers-note" ? ["hidden"] : []),
      setAttribute: (k, v) => attrMap.set(k, String(v)),
      getAttribute: (k) => (attrMap.has(k) ? attrMap.get(k) : null),
      removeAttribute: (k) => attrMap.delete(k),
      appendChild: (child) => {
        const idx = el.children.indexOf(child);
        if (idx >= 0) el.children.splice(idx, 1);
        el.children.push(child);
        return child;
      },
      removeChild: (child) => {
        const idx = el.children.indexOf(child);
        if (idx >= 0) el.children.splice(idx, 1);
      },
      get firstChild() {
        return el.children[0] || null;
      },
      querySelectorAll: (sel) => (sel === ".push-ch-seg-btn" ? el.children.slice() : []),
      addEventListener: () => {},
      showModal() {
        el.open = true;
      },
      close() {
        el.open = false;
      },
    };
    return el;
  };

  const segEl = makeEl("push-ch-type-seg");
  for (const tKey of ["bark", "feishu", "dingtalk", "telegram", "discord", "slack", "webhook"]) {
    segEl.appendChild(makeEl(`seg-${tKey}`, { "data-channel-type": tKey }));
  }
  const elements = new Map([
    ["push-channel-dialog", makeEl("push-channel-dialog")],
    ["push-ch-type-seg", segEl],
    ["push-ch-name", makeEl("push-ch-name")],
    ["push-ch-url", makeEl("push-ch-url")],
    ["push-ch-url-row", makeEl("push-ch-url-row")],
    ["push-ch-bot-token-row", makeEl("push-ch-bot-token-row")],
    ["push-ch-chat-id-row", makeEl("push-ch-chat-id-row")],
    ["push-ch-secret-row", makeEl("push-ch-secret-row")],
    ["push-ch-enc-key-row", makeEl("push-ch-enc-key-row")],
    ["push-channels-providers-note", makeEl("push-channels-providers-note")],
    ["btn-open-alerts-settings", makeEl("btn-open-alerts-settings")],
  ]);

  const liveSandbox = {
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
    Error,
    URL,
    JSON,
    encodeURIComponent,
    setTimeout: () => 0,
    clearTimeout: () => {},
    t: (s) => s,
    I18n: { getLanguage: () => currentLang },
    fetch: async () => ({ ok: true, status: 200, json: async () => ({ channels: [] }) }),
    document: {
      getElementById: (id) => elements.get(id) || null,
      querySelector: () => null,
      querySelectorAll: () => [],
      createDocumentFragment: () => makeEl("frag"),
      createElement: (tag) => makeEl(tag),
    },
    addEventListener: (ev, fn) => {
      if (!windowListeners.has(ev)) windowListeners.set(ev, []);
      windowListeners.get(ev).push(fn);
    },
  };
  liveSandbox.window = liveSandbox;
  liveSandbox.globalThis = liveSandbox;
  vm.createContext(liveSandbox);
  vm.runInContext(pushChannelsSource, liveSandbox, { filename: "web/js/push_channels.js" });
  const livePC = liveSandbox.window.PushChannels;
  livePC.init();

  const visibleSegTypes = () =>
    segEl.children.filter((b) => !b.classList.contains("hidden")).map((b) => b.getAttribute("data-channel-type"));
  const activeSegType = () =>
    segEl.children.find((b) => b.classList.contains("is-active"))?.getAttribute("data-channel-type");

  // 1. Create dialog in zh-CN -> 4 domestic tabs, default bark
  livePC.openCreateDialog();
  assert.deepEqual(visibleSegTypes(), ["bark", "feishu", "dingtalk", "webhook"]);
  assert.equal(activeSegType(), "bark");
  assert.ok(elements.get("btn-open-alerts-settings").getAttribute("data-search-keywords").includes("feishu"));

  // 2. Switch language to en while create dialog is open -> re-syncs to 4 intl tabs, default telegram
  currentLang = "en";
  for (const fn of windowListeners.get("mgy:languagechange") || []) fn();
  assert.deepEqual(visibleSegTypes(), ["telegram", "discord", "slack", "webhook"]);
  assert.equal(activeSegType(), "telegram");
  assert.equal(elements.get("btn-open-alerts-settings").getAttribute("data-search-keywords").includes("feishu"), false);
  assert.ok(elements.get("btn-open-alerts-settings").getAttribute("data-search-keywords").includes("discord"));

  // 3. Edit an existing feishu channel in en -> keeps feishu visible & active (zero data loss)
  livePC.openEditDialog({ id: "old-fs", type: "feishu", name: "Legacy Feishu", enabled: true, has_url: true });
  assert.deepEqual(visibleSegTypes(), ["telegram", "discord", "slack", "feishu", "webhook"]);
  assert.equal(activeSegType(), "feishu");
  assert.equal(elements.get("push-ch-secret-row").classList.contains("hidden"), false);

  // 4. Edit an existing discord channel in en -> clean 4 intl tabs, URL row visible, secret/telegram/bark rows hidden
  livePC.openEditDialog({ id: "dc-1", type: "discord", name: "Team Discord", enabled: true, has_url: true });
  assert.deepEqual(visibleSegTypes(), ["telegram", "discord", "slack", "webhook"]);
  assert.equal(activeSegType(), "discord");
  assert.equal(elements.get("push-ch-url-row").classList.contains("hidden"), false);
  assert.equal(elements.get("push-ch-secret-row").classList.contains("hidden"), true);
  assert.equal(elements.get("push-ch-bot-token-row").classList.contains("hidden"), true);
  assert.equal(elements.get("push-ch-enc-key-row").classList.contains("hidden"), true);
});
