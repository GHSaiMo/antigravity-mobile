// Antigravity Mobile PWA - External Push Channels Settings UI
// Supports Bark, Feishu, DingTalk, Telegram, Discord, Slack, and Generic Webhook persisted on gateway (0600).
// Strictly vanilla zero-bundler JS; all dynamic DOM rendering uses textContent (never innerHTML).
(function (root, factory) {
  const api = factory(root);
  if (typeof module === "object" && module.exports) module.exports = api;
  if (root) root.PushChannels = api;
})(
  typeof window !== "undefined" ? window : typeof globalThis !== "undefined" ? globalThis : this,
  function (root) {
    const API_BASE = "/api/v1/push/channels";

    const PROVIDERS = {
      bark: { type: "bark", badge: "B", labelKey: "Bark", skipI18n: true, urlPlaceholder: "https://api.day.app/your_device_key" },
      feishu: { type: "feishu", badge: "飞", labelKey: "飞书", skipI18n: false, secretLabelKey: "加签密钥", urlPlaceholder: "https://open.feishu.cn/open-apis/bot/v2/hook/..." },
      dingtalk: { type: "dingtalk", badge: "钉", labelKey: "钉钉", skipI18n: false, secretLabelKey: "加签密钥", urlPlaceholder: "https://oapi.dingtalk.com/robot/send?access_token=..." },
      telegram: { type: "telegram", badge: "TG", labelKey: "Telegram", skipI18n: true, urlPlaceholder: "" },
      discord: { type: "discord", badge: "DC", labelKey: "Discord", skipI18n: true, urlPlaceholder: "https://discord.com/api/webhooks/..." },
      slack: { type: "slack", badge: "SL", labelKey: "Slack", skipI18n: true, urlPlaceholder: "https://hooks.slack.com/services/..." },
      webhook: { type: "webhook", badge: "WH", labelKey: "通用 Webhook", skipI18n: false, secretLabelKey: "签名密钥", urlPlaceholder: "https://example.com/webhook" },
    };

    const DOMESTIC_CREATE_TYPES = ["bark", "feishu", "dingtalk", "webhook"];
    const INTERNATIONAL_CREATE_TYPES = ["telegram", "discord", "slack", "webhook"];
    const EMPTY_DESC_ZH_HANS = "支持 Bark、飞书、钉钉与通用 Webhook，配置以 0600 权限保存于本机网关";
    const EMPTY_DESC_INTL = "支持 Telegram、Discord、Slack 与通用 Webhook，配置以 0600 权限保存于本机网关";
    const PROVIDERS_SUBTITLE_ZH_HANS = "支持 Bark、飞书、钉钉与 Webhook";
    const PROVIDERS_SUBTITLE_INTL = "支持 Telegram、Discord、Slack 与 Webhook";
    const ALERTS_KEYWORDS_ZH_HANS = "alerts push notification bark feishu dingtalk webhook 推送 提醒 通知 外部推送 渠道 飞书 钉钉 额度";
    const ALERTS_KEYWORDS_INTL = "alerts push notification telegram discord slack webhook 推送 提醒 通知 外部推送 管道";

    const EVENT_KEYS = ["action", "proceed", "complete", "stall", "quota", "cockpit"];
    const EVENT_LABEL_KEYS = {
      action: "审批 / 提问",
      proceed: "方案确认",
      complete: "完成 / 失败",
      stall: "任务卡死",
      quota: "低额度预警",
      cockpit: "座舱离线",
    };
    const CLICK_MODES = ["auto", "app", "web", "none"];
    const ALLOWED_LANGS = new Set(["", "zh", "zh-Hant", "en", "ja", "ko", "tr", "vi", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"]);

    function tr(key) {
      if (typeof key !== "string") return "";
      if (root && typeof root.t === "function") return root.t(key);
      if (typeof t === "function") return t(key);
      return key;
    }

    function applyI18n(target) {
      try {
        if (!root || !root.I18n) return;
        if (typeof root.I18n.apply === "function") root.I18n.apply(target);
        else if (typeof root.I18n.translateDOM === "function") {
          root.I18n.translateDOM(target || (typeof document !== "undefined" ? document : null), true);
        }
      } catch (_) {}
    }

    function normalizeChannelType(type) {
      const key = String(type || "bark").trim().toLowerCase();
      return Object.prototype.hasOwnProperty.call(PROVIDERS, key) ? key : "bark";
    }

    function activeUiLang(langOverride) {
      if (typeof langOverride === "string" && langOverride.trim()) return langOverride.trim();
      try {
        if (root && root.I18n && typeof root.I18n.getLanguage === "function") {
          return String(root.I18n.getLanguage() || "");
        }
        if (typeof document !== "undefined" && document.documentElement) {
          return String(document.documentElement.getAttribute("data-lang") || document.documentElement.lang || "");
        }
      } catch (_) {}
      return "";
    }

    function isZhHansLocale(langOverride) {
      const lang = activeUiLang(langOverride).toLowerCase().replace(/_/g, "-");
      if (!lang) return false;
      if (lang === "zh-hant" || lang.startsWith("zh-hant-") || lang === "zh-tw" || lang === "zh-hk" || lang === "zh-mo") {
        return false;
      }
      return lang === "zh-cn" || lang === "zh" || lang === "zh-hans" || lang.startsWith("zh-hans-");
    }

    function getDefaultCreateType(langOverride) {
      return isZhHansLocale(langOverride) ? "bark" : "telegram";
    }

    function getSelectableProviderTypes(editingType, langOverride) {
      const base = isZhHansLocale(langOverride) ? DOMESTIC_CREATE_TYPES.slice() : INTERNATIONAL_CREATE_TYPES.slice();
      if (editingType) {
        const normalized = normalizeChannelType(editingType);
        if (!base.includes(normalized)) {
          const webhookIdx = base.indexOf("webhook");
          if (webhookIdx >= 0) base.splice(webhookIdx, 0, normalized);
          else base.push(normalized);
        }
      }
      return base;
    }

    function getEmptyStateDescKey(langOverride) {
      return isZhHansLocale(langOverride) ? EMPTY_DESC_ZH_HANS : EMPTY_DESC_INTL;
    }

    function getProvidersSubtitleKey(langOverride) {
      return isZhHansLocale(langOverride) ? PROVIDERS_SUBTITLE_ZH_HANS : PROVIDERS_SUBTITLE_INTL;
    }

    function getProviderBadge(type, langOverride) {
      const key = normalizeChannelType(type);
      const provider = PROVIDERS[key] || PROVIDERS.bark;
      if (key !== "feishu" && key !== "dingtalk") return provider.badge;
      const lang = activeUiLang(langOverride).toLowerCase().replace(/_/g, "-");
      if (lang === "zh-hant" || lang.startsWith("zh-hant-") || lang === "zh-tw" || lang === "zh-hk" || lang === "zh-mo") {
        return key === "feishu" ? "飛" : "釘";
      }
      if (lang === "zh-cn" || lang === "zh" || lang === "zh-hans" || lang.startsWith("zh-hans-")) {
        return key === "feishu" ? "飞" : "钉";
      }
      return key === "feishu" ? "FS" : "DT";
    }

    function normalizeChannelLang(lang) {
      const raw = String(lang || "").trim().replace(/_/g, "-");
      if (!raw) return "";
      const lower = raw.toLowerCase();
      if (lower === "zh-cn" || lower === "zh-hans" || lower === "zh") return "zh";
      if (lower === "zh-hant" || lower === "zh-tw" || lower === "zh-hk" || lower === "zh-mo") return "zh-Hant";
      if (lower === "pt-br" || lower === "pt") return "pt-BR";
      if (lower === "it" || lower.startsWith("it-")) return "it";
      if (lower === "pl" || lower.startsWith("pl-")) return "pl";
      if (lower === "ar" || lower.startsWith("ar-") || lower === "ara" || lower === "arabic") return "ar";
      if (lower === "uk" || lower.startsWith("uk-") || lower === "ukr" || lower === "ukrainian") return "uk";
      if (lower === "he" || lower.startsWith("he-") || lower === "iw" || lower.startsWith("iw-") || lower === "heb" || lower === "hebrew") return "he";
      if (lower === "ms" || lower.startsWith("ms-") || lower === "msa" || lower === "may" || lower === "malay" || lower === "zsm" || lower.startsWith("zsm-")) return "ms";
      if (ALLOWED_LANGS.has(raw)) return raw;
      return ALLOWED_LANGS.has(lower) ? lower : "";
    }

    function normalizeClickMode(mode) {
      const m = String(mode || "auto").trim().toLowerCase();
      return CLICK_MODES.includes(m) ? m : "auto";
    }

    // Backend stores empty array to mean "all events"; editor shows all 6 chips selected.
    function normalizeSelectedEvents(events) {
      if (!Array.isArray(events) || events.length === 0) return EVENT_KEYS.slice();
      const set = new Set();
      for (let i = 0; i < events.length; i++) {
        const k = String(events[i] || "").trim().toLowerCase();
        if (EVENT_KEYS.includes(k)) set.add(k);
      }
      return set.size === 0 ? EVENT_KEYS.slice() : EVENT_KEYS.filter((k) => set.has(k));
    }

    function toggleEventSelection(currentSelected, eventKey) {
      const k = String(eventKey || "").trim().toLowerCase();
      const base = normalizeSelectedEvents(currentSelected);
      if (!EVENT_KEYS.includes(k)) return base;
      const set = new Set(base);
      if (set.has(k)) {
        if (set.size <= 1) return base;
        set.delete(k);
      } else {
        set.add(k);
      }
      return EVENT_KEYS.filter((ev) => set.has(ev));
    }

    function isValidHttpUrl(raw) {
      const s = String(raw || "").trim();
      if (!s) return false;
      try {
        const u = new URL(s);
        return (u.protocol === "http:" || u.protocol === "https:") && Boolean(u.hostname);
      } catch (_) {
        return false;
      }
    }

    // Matches backend parseBarkEndpoints: accepts full http(s) URL, comma-separated http(s) URLs,
    // or bare Bark device key(s) without scheme/whitespace/path delimiters.
    function isValidBarkTarget(raw) {
      const s = String(raw || "").trim();
      if (!s) return false;
      if (!s.includes("://")) {
        const parts = s.split(",").map((p) => p.trim()).filter(Boolean);
        return parts.length > 0 && parts.every((k) => !/[\s/?#:]/.test(k));
      }
      if (s.includes(",")) {
        const parts = s.split(",").map((p) => p.trim()).filter(Boolean);
        if (parts.length > 1 && parts[1].includes("://")) {
          return parts.every((p) => isValidHttpUrl(p));
        }
      }
      return isValidHttpUrl(s);
    }

    function getChannelBadges(channel) {
      if (!channel || typeof channel !== "object") return [];
      const type = normalizeChannelType(channel.type);
      const badges = [];
      if (channel.source === "env") badges.push({ key: "环境变量", tone: "env", skipI18n: false });
      if (type === "bark") {
        if (channel.has_encryption_key) badges.push({ key: "E2EE", tone: "e2ee", skipI18n: true });
        if (channel.auto_recall !== false) badges.push({ key: "自动撤回", tone: "recall", skipI18n: false });
      } else if ((type === "feishu" || type === "dingtalk" || type === "webhook") && channel.has_secret) {
        badges.push({ key: "已加签", tone: "signed", skipI18n: false });
      }
      if ((channel.web_base_url && String(channel.web_base_url).trim()) || (type === "bark" && channel.click_mode === "web")) {
        badges.push({ key: "Web 跳转", tone: "web", skipI18n: false });
      }
      return badges;
    }

    function formatChannelSummary(channel, translateFn) {
      const tFn = typeof translateFn === "function" ? translateFn : tr;
      if (!channel || typeof channel !== "object") return "";
      const type = normalizeChannelType(channel.type);
      const parts = [];
      if (type === "telegram") {
        const chatId = String(channel.chat_id || "").trim();
        parts.push(chatId ? `chat: ${chatId}` : "Telegram");
      } else if (channel.url_masked) {
        parts.push(String(channel.url_masked).replace(/^https:\/\//i, ""));
      }
      const rawEvents = Array.isArray(channel.events) ? channel.events : [];
      const validEvents = EVENT_KEYS.filter((k) => rawEvents.includes(k));
      if (validEvents.length === 0 || validEvents.length === EVENT_KEYS.length) {
        parts.push(tFn("全部事件"));
      } else {
        parts.push(validEvents.map((k) => tFn(EVENT_LABEL_KEYS[k])).join(" · "));
      }
      return parts.filter(Boolean).join(" · ");
    }

    function formatEnabledCount(channels, translateFn) {
      const tFn = typeof translateFn === "function" ? translateFn : tr;
      const list = Array.isArray(channels) ? channels : [];
      let enabled = 0;
      for (let i = 0; i < list.length; i++) {
        if (list[i] && list[i].enabled !== false) enabled++;
      }
      return { enabled, total: list.length, text: list.length > 0 ? `${tFn("已启用")} ${enabled} / ${list.length}` : "" };
    }

    function validateChannelDraft(draft, existingChannel) {
      const d = draft && typeof draft === "object" ? draft : {};
      const type = normalizeChannelType(d.type);
      if (!String(d.name || "").trim()) return { ok: false, errorKey: "请填写渠道名称" };
      const isSameTypeEdit = Boolean(existingChannel && existingChannel.id && normalizeChannelType(existingChannel.type) === type);

      if (type === "telegram") {
        const chatId = String(d.chat_id || "").trim();
        const botToken = String(d.bot_token || "").trim();
        const hasStoredToken = Boolean(isSameTypeEdit && existingChannel.has_bot_token && !d.clear_bot_token);
        if (!chatId || (!botToken && !hasStoredToken)) return { ok: false, errorKey: "请填写 Bot Token 与 Chat ID" };
      } else {
        const rawUrl = String(d.url || "").trim();
        const hasStoredUrl = Boolean(isSameTypeEdit && existingChannel.has_url);
        const urlOk = type === "bark" ? isValidBarkTarget(rawUrl) : isValidHttpUrl(rawUrl);
        if ((!rawUrl && !hasStoredUrl) || (rawUrl && !urlOk)) {
          return { ok: false, errorKey: "请填写有效的推送地址" };
        }
      }

      const webBaseUrl = String(d.web_base_url || "").trim();
      if (webBaseUrl && !isValidHttpUrl(webBaseUrl)) return { ok: false, errorKey: "请填写有效的推送地址" };
      if (type === "bark") {
        const iconUrl = String(d.icon_url || "").trim();
        if (iconUrl && !isValidHttpUrl(iconUrl)) return { ok: false, errorKey: "请填写有效的推送地址" };
      }
      return { ok: true };
    }

    function applySecretField(payload, valueKey, clearKey, rawVal, clearFlag) {
      const v = String(rawVal || "").trim();
      if (v) {
        payload[valueKey] = v;
        payload[clearKey] = false;
      } else if (clearFlag === true) {
        payload[clearKey] = true;
      }
    }

    function buildChannelPayload(draft, existingChannel, opts) {
      const d = draft && typeof draft === "object" ? draft : {};
      const type = normalizeChannelType(d.type);
      const selected = normalizeSelectedEvents(d.events);
      const payload = {
        type,
        name: String(d.name || "").trim(),
        enabled: typeof d.enabled === "boolean" ? d.enabled : existingChannel ? existingChannel.enabled !== false : true,
        lang: normalizeChannelLang(d.lang),
        events: selected.length === EVENT_KEYS.length ? [] : selected,
        web_base_url: String(d.web_base_url || "").trim(),
      };
      if (opts && opts.includeId && existingChannel && existingChannel.id) payload.id = String(existingChannel.id);

      if (type === "bark") {
        const url = String(d.url || "").trim();
        if (url) payload.url = url;
        applySecretField(payload, "encryption_key", "clear_encryption_key", d.encryption_key, d.clear_encryption_key);
        payload.group = String(d.group || "").trim();
        payload.icon_url = String(d.icon_url || "").trim();
        payload.auto_recall = d.auto_recall !== false;
        payload.click_mode = normalizeClickMode(d.click_mode);
      } else if (type === "telegram") {
        payload.chat_id = String(d.chat_id || "").trim();
        applySecretField(payload, "bot_token", "clear_bot_token", d.bot_token, d.clear_bot_token);
      } else if (type === "discord" || type === "slack") {
        const url = String(d.url || "").trim();
        if (url) payload.url = url;
      } else {
        const url = String(d.url || "").trim();
        if (url) payload.url = url;
        applySecretField(payload, "secret", "clear_secret", d.secret, d.clear_secret);
      }
      return payload;
    }

    function buildTogglePayload(_channel, enabled) {
      return { enabled: Boolean(enabled) };
    }

    // XSS-safe DOM builder for a single channel row (never uses innerHTML).
    function buildChannelRowElement(channel, handlers, docObj, translateFn) {
      const doc = docObj || (typeof document !== "undefined" ? document : null);
      if (!doc) return null;
      const tFn = typeof translateFn === "function" ? translateFn : tr;
      const type = normalizeChannelType(channel.type);
      const provider = PROVIDERS[type] || PROVIDERS.bark;

      const row = doc.createElement("div");
      row.className = "push-ch-row";
      row.setAttribute("data-channel-id", String(channel.id || ""));

      const displayName = String(
        channel.name || (provider.skipI18n ? provider.labelKey : tFn(provider.labelKey))
      );

      const mainBtn = doc.createElement("button");
      mainBtn.type = "button";
      mainBtn.className = "push-ch-row-main";
      mainBtn.setAttribute("aria-label", `${tFn("编辑")} ${displayName}`.trim());
      if (handlers && typeof handlers.onEdit === "function") {
        mainBtn.addEventListener("click", () => handlers.onEdit(channel));
      }

      const avatar = doc.createElement("span");
      avatar.className = `push-ch-avatar provider-${provider.type}`;
      avatar.setAttribute("data-i18n-skip", "1");
      avatar.setAttribute("aria-hidden", "true");
      avatar.textContent = getProviderBadge(provider.type);

      const info = doc.createElement("div");
      info.className = "push-ch-info";
      const titleRow = doc.createElement("div");
      titleRow.className = "push-ch-title-row";

      const nameEl = doc.createElement("span");
      nameEl.className = "push-ch-name";
      nameEl.setAttribute("data-i18n-skip", "1");
      nameEl.textContent = displayName;
      titleRow.appendChild(nameEl);

      const badges = getChannelBadges(channel);
      for (let i = 0; i < badges.length; i++) {
        const b = badges[i];
        const tag = doc.createElement("span");
        tag.className = `push-ch-tag tone-${b.tone}`;
        if (b.skipI18n) {
          tag.setAttribute("data-i18n-skip", "1");
          tag.textContent = b.key;
        } else {
          tag.setAttribute("data-i18n", b.key);
          tag.textContent = tFn(b.key);
        }
        titleRow.appendChild(tag);
      }

      const subEl = doc.createElement("div");
      subEl.className = "push-ch-sub";
      subEl.setAttribute("data-i18n-skip", "1");
      subEl.textContent = formatChannelSummary(channel, tFn);
      info.appendChild(titleRow);
      info.appendChild(subEl);
      mainBtn.appendChild(avatar);
      mainBtn.appendChild(info);

      const actions = doc.createElement("div");
      actions.className = "push-ch-actions";

      const testBtn = doc.createElement("button");
      testBtn.type = "button";
      testBtn.className = "push-ch-test-btn";
      testBtn.setAttribute("data-i18n", "测试");
      testBtn.textContent = tFn("测试");
      if (handlers && typeof handlers.onTest === "function") {
        testBtn.addEventListener("click", (e) => {
          if (e && typeof e.stopPropagation === "function") e.stopPropagation();
          handlers.onTest(channel, testBtn);
        });
      }

      const toggle = doc.createElement("input");
      toggle.type = "checkbox";
      toggle.className = "ios-switch-input";
      toggle.checked = channel.enabled !== false;
      toggle.setAttribute("aria-label", displayName);
      if (handlers && typeof handlers.onToggle === "function") {
        toggle.addEventListener("change", (e) => {
          if (e && typeof e.stopPropagation === "function") e.stopPropagation();
          handlers.onToggle(channel, Boolean(toggle.checked), toggle);
        });
      }

      actions.appendChild(testBtn);
      actions.appendChild(toggle);
      row.appendChild(mainBtn);
      row.appendChild(actions);
      return row;
    }

    // --- Runtime UI State ---
    let channelsState = [];
    let initialized = false;
    let inflightRefresh = null;
    let editingChannel = null;
    let activeType = getDefaultCreateType();
    let selectedEvents = EVENT_KEYS.slice();
    let isBusy = false;
    const testTimers = new Map();

    const getEl = (id) => (typeof document !== "undefined" ? document.getElementById(id) : null);

    function setListError(msg) {
      const errEl = getEl("push-channels-list-error");
      if (!errEl) return;
      const text = String(msg || "").trim();
      errEl.textContent = text;
      errEl.classList.toggle("hidden", !text);
    }

    function setFormStatus(msg, tone) {
      const el = getEl("push-ch-form-status");
      if (!el) return;
      const text = String(msg || "").trim();
      el.textContent = text;
      el.classList.remove("is-error", "is-ok", "is-info");
      el.classList.toggle("hidden", !text);
      if (text) el.classList.add(tone === "ok" ? "is-ok" : tone === "info" ? "is-info" : "is-error");
    }

    function setI18nText(el, key) {
      if (!el) return;
      el.setAttribute("data-i18n", key);
      el._i18nRawText = key;
      el.textContent = tr(key);
    }

    function syncLocaleAwareCopy() {
      const providersNoteEl = getEl("push-channels-providers-note");
      if (providersNoteEl) {
        const showProvidersNote = channelsState.length > 0;
        setI18nText(providersNoteEl, getProvidersSubtitleKey());
        providersNoteEl.classList.toggle("hidden", !showProvidersNote);
        applyI18n(providersNoteEl);
      }
      const alertsEntryBtn = getEl("btn-open-alerts-settings");
      if (alertsEntryBtn && typeof alertsEntryBtn.setAttribute === "function") {
        alertsEntryBtn.setAttribute(
          "data-search-keywords",
          isZhHansLocale() ? ALERTS_KEYWORDS_ZH_HANS : ALERTS_KEYWORDS_INTL
        );
      }
    }

    function renderList() {
      const listEl = getEl("push-channels-list");
      const badgeEl = getEl("push-channels-enabled-badge");
      syncLocaleAwareCopy();
      if (!listEl) return;

      const countInfo = formatEnabledCount(channelsState, tr);
      if (badgeEl) {
        badgeEl.textContent = countInfo.text;
        badgeEl.classList.toggle("hidden", countInfo.total === 0);
      }
      while (listEl.firstChild) listEl.removeChild(listEl.firstChild);

      if (channelsState.length === 0) {
        const empty = document.createElement("div");
        empty.className = "push-ch-empty";
        const title = document.createElement("div");
        title.className = "push-ch-empty-title";
        setI18nText(title, "暂未配置外部推送渠道");
        const desc = document.createElement("div");
        desc.className = "push-ch-empty-desc";
        setI18nText(desc, getEmptyStateDescKey());
        empty.appendChild(title);
        empty.appendChild(desc);
        listEl.appendChild(empty);
        applyI18n(listEl);
        return;
      }

      const frag = document.createDocumentFragment();
      for (let i = 0; i < channelsState.length; i++) {
        const row = buildChannelRowElement(
          channelsState[i],
          {
            onEdit: (ch) => openEditDialog(ch),
            onTest: (ch, btn) => testChannelById(ch.id, btn),
            onToggle: (ch, nextEnabled, inputEl) => toggleChannelEnabled(ch.id, nextEnabled, inputEl),
          },
          document,
          tr
        );
        if (row) frag.appendChild(row);
      }
      listEl.appendChild(frag);
      applyI18n(listEl);
    }

    async function extractErrorText(resp, fallbackKey) {
      try {
        const data = await resp.json();
        if (data && typeof data === "object" && (data.error || data.message)) {
          return String(data.error || data.message);
        }
      } catch (_) {}
      return tr(fallbackKey);
    }

    async function refresh() {
      if (inflightRefresh) return inflightRefresh;
      inflightRefresh = (async () => {
        try {
          const resp = await fetch(API_BASE, { credentials: "same-origin" });
          if (resp && resp.ok) {
            const data = await resp.json();
            channelsState = Array.isArray(data?.channels) ? data.channels : [];
            setListError("");
          } else if (resp && resp.status === 404) {
            channelsState = [];
            setListError("");
          } else {
            setListError(tr("推送渠道同步失败"));
          }
        } catch (_) {
          setListError(tr("推送渠道同步失败"));
        }
        renderList();
        return channelsState.slice();
      })().finally(() => {
        inflightRefresh = null;
      });
      return inflightRefresh;
    }

    function updateLastVisibleCardRows(dialogEl) {
      if (!dialogEl) return;
      dialogEl.querySelectorAll(".push-ch-card").forEach((card) => {
        const rows = Array.from(card.querySelectorAll(".push-ch-field-row"));
        let lastVisible = null;
        for (let i = 0; i < rows.length; i++) {
          rows[i].classList.remove("is-last-visible");
          if (!rows[i].classList.contains("hidden")) lastVisible = rows[i];
        }
        if (lastVisible) lastVisible.classList.add("is-last-visible");
      });
    }

    function syncEventChipsUI() {
      const container = getEl("push-ch-events-chips");
      if (!container) return;
      const set = new Set(selectedEvents);
      container.querySelectorAll(".push-ch-event-chip").forEach((btn) => {
        const active = set.has(btn.getAttribute("data-event-key"));
        btn.classList.toggle("is-selected", active);
        btn.setAttribute("aria-pressed", active ? "true" : "false");
      });
    }

    function syncSecretFieldUI(inputId, wrapId, hasStored, isEnv, emptyPlaceholder) {
      const input = getEl(inputId);
      if (input) {
        input.placeholder = hasStored ? tr("已配置（留空不变）") : emptyPlaceholder;
        input.classList.toggle("is-configured", hasStored);
      }
      getEl(wrapId)?.classList.toggle("hidden", !hasStored || isEnv);
    }

    function syncProviderFieldsUI() {
      const editingOrigType = editingChannel ? normalizeChannelType(editingChannel.type) : null;
      const visibleTypes = getSelectableProviderTypes(editingOrigType);
      if (!editingChannel && !visibleTypes.includes(normalizeChannelType(activeType))) {
        activeType = getDefaultCreateType();
      }
      const type = normalizeChannelType(activeType);
      const provider = PROVIDERS[type] || PROVIDERS.bark;
      const isBark = type === "bark";
      const isTelegram = type === "telegram";
      const isSecretProvider = type === "feishu" || type === "dingtalk" || type === "webhook";
      const isEnv = Boolean(editingChannel && editingChannel.source === "env");
      const isSameTypeEdit = Boolean(editingChannel && editingChannel.id && normalizeChannelType(editingChannel.type) === type);

      const segEl = getEl("push-ch-type-seg");
      if (segEl) {
        const btnByType = new Map();
        segEl.querySelectorAll(".push-ch-seg-btn").forEach((btn) => {
          const btnType = normalizeChannelType(btn.getAttribute("data-channel-type"));
          btnByType.set(btnType, btn);
          const visible = visibleTypes.includes(btnType);
          btn.classList.toggle("hidden", !visible);
          btn.hidden = !visible;
          const on = visible && btnType === type;
          btn.classList.toggle("is-active", on);
          btn.setAttribute("aria-selected", on ? "true" : "false");
          btn.disabled = isEnv || isBusy;
        });
        visibleTypes.forEach((vt) => {
          const btn = btnByType.get(vt);
          if (btn && typeof segEl.appendChild === "function") segEl.appendChild(btn);
        });
      }

      const vis = [
        ["push-ch-url-row", !isTelegram],
        ["push-ch-bot-token-row", isTelegram],
        ["push-ch-chat-id-row", isTelegram],
        ["push-ch-enc-key-row", isBark],
        ["push-ch-group-row", isBark],
        ["push-ch-icons-row", isBark],
        ["push-ch-icon-url-row", isBark],
        ["push-ch-auto-recall-row", isBark],
        ["push-ch-click-mode-row", isBark],
        ["push-ch-secret-row", isSecretProvider],
      ];
      for (let i = 0; i < vis.length; i++) getEl(vis[i][0])?.classList.toggle("hidden", !vis[i][1]);

      const nameInput = getEl("push-ch-name");
      if (nameInput) nameInput.placeholder = provider.skipI18n ? provider.labelKey : tr(provider.labelKey);

      const urlInput = getEl("push-ch-url");
      const urlHint = getEl("push-ch-url-hint");
      if (urlInput) {
        const hasUrl = Boolean(isSameTypeEdit && editingChannel.has_url);
        urlInput.placeholder = hasUrl ? editingChannel.url_masked || tr("已配置（留空不变）") : provider.urlPlaceholder || "";
        urlInput.classList.toggle("is-configured", hasUrl && !editingChannel.url_masked);
        if (urlHint) {
          urlHint.textContent = hasUrl ? tr("已配置（留空不变）") : "";
          urlHint.classList.toggle("hidden", !hasUrl);
        }
      }

      if (provider.secretLabelKey) setI18nText(getEl("push-ch-secret-label"), provider.secretLabelKey);
      syncSecretFieldUI("push-ch-enc-key", "push-ch-clear-enc-key-wrap", Boolean(isSameTypeEdit && editingChannel.has_encryption_key), isEnv, tr("可选，32 字节 AES-256-GCM 密钥"));
      syncSecretFieldUI("push-ch-secret", "push-ch-clear-secret-wrap", Boolean(isSameTypeEdit && editingChannel.has_secret), isEnv, "");
      syncSecretFieldUI("push-ch-bot-token", "push-ch-clear-bot-token-wrap", Boolean(isSameTypeEdit && editingChannel.has_bot_token), isEnv, "123456:ABC-DEF...");

      const form = getEl("push-ch-form");
      if (form) {
        form.querySelectorAll("input, select, .push-ch-event-chip").forEach((ctrl) => {
          ctrl.disabled = isEnv || isBusy;
        });
      }

      getEl("push-ch-env-banner")?.classList.toggle("hidden", !isEnv);
      getEl("btn-push-ch-delete")?.classList.toggle("hidden", !editingChannel || isEnv);
      const saveBtn = getEl("btn-push-ch-save");
      if (saveBtn) {
        saveBtn.classList.toggle("hidden", isEnv);
        saveBtn.disabled = isBusy;
      }
      const testBtn = getEl("btn-push-ch-test");
      if (testBtn) testBtn.disabled = isBusy;

      const dlg = getEl("push-channel-dialog");
      updateLastVisibleCardRows(dlg);
      applyI18n(dlg);
    }

    function readDraftFromForm() {
      return {
        type: activeType,
        name: getEl("push-ch-name")?.value || "",
        enabled: editingChannel ? editingChannel.enabled !== false : true,
        lang: getEl("push-ch-lang")?.value || "",
        events: selectedEvents.slice(),
        url: getEl("push-ch-url")?.value || "",
        secret: getEl("push-ch-secret")?.value || "",
        clear_secret: Boolean(getEl("push-ch-clear-secret")?.checked),
        bot_token: getEl("push-ch-bot-token")?.value || "",
        clear_bot_token: Boolean(getEl("push-ch-clear-bot-token")?.checked),
        chat_id: getEl("push-ch-chat-id")?.value || "",
        encryption_key: getEl("push-ch-enc-key")?.value || "",
        clear_encryption_key: Boolean(getEl("push-ch-clear-enc-key")?.checked),
        group: getEl("push-ch-group")?.value || "",
        icon_url: getEl("push-ch-icon-url")?.value || "",
        auto_recall: Boolean(getEl("push-ch-auto-recall")?.checked),
        click_mode: getEl("push-ch-click-mode")?.value || "auto",
        web_base_url: getEl("push-ch-web-base-url")?.value || "",
      };
    }

    function openDialogInternal(channel, defaultType) {
      const dlg = getEl("push-channel-dialog");
      if (!dlg) return;

      editingChannel = channel && channel.id ? { ...channel } : null;
      activeType = editingChannel ? normalizeChannelType(editingChannel.type) : normalizeChannelType(defaultType || getDefaultCreateType());
      selectedEvents = editingChannel ? normalizeSelectedEvents(editingChannel.events) : EVENT_KEYS.slice();
      isBusy = false;

      setI18nText(getEl("push-ch-dialog-title"), editingChannel ? "编辑推送渠道" : "添加外部推送渠道");

      const setVal = (id, val) => { const el = getEl(id); if (el) el.value = val; };
      const setChecked = (id, val) => { const el = getEl(id); if (el) el.checked = Boolean(val); };

      setVal("push-ch-name", editingChannel ? String(editingChannel.name || "") : "");
      setVal("push-ch-url", "");
      setVal("push-ch-secret", "");
      setVal("push-ch-bot-token", "");
      setVal("push-ch-enc-key", "");
      setVal("push-ch-chat-id", editingChannel ? String(editingChannel.chat_id || "") : "");
      setVal("push-ch-group", editingChannel ? String(editingChannel.group || "") : activeType === "bark" ? "Antigravity" : "");
      setVal("push-ch-icon-url", editingChannel ? String(editingChannel.icon_url || "") : "");
      setVal("push-ch-web-base-url", editingChannel ? String(editingChannel.web_base_url || "") : "");
      setVal("push-ch-lang", editingChannel ? normalizeChannelLang(editingChannel.lang) : "");
      setVal("push-ch-click-mode", editingChannel ? normalizeClickMode(editingChannel.click_mode) : "auto");
      setChecked("push-ch-auto-recall", editingChannel ? editingChannel.auto_recall !== false : true);
      setChecked("push-ch-clear-secret", false);
      setChecked("push-ch-clear-bot-token", false);
      setChecked("push-ch-clear-enc-key", false);

      getEl("push-ch-delete-confirm")?.classList.add("hidden");
      setFormStatus("", "");
      syncEventChipsUI();
      syncProviderFieldsUI();

      if (typeof dlg.showModal === "function") {
        if (!dlg.open) {
          try { dlg.showModal(); } catch (_) { dlg.setAttribute("open", ""); }
        }
      } else {
        dlg.setAttribute("open", "");
      }
      if (!editingChannel) setTimeout(() => getEl("push-ch-name")?.focus?.(), 20);
    }

    function openCreateDialog(defaultType) { openDialogInternal(null, defaultType || getDefaultCreateType()); }

    function openEditDialog(channelOrId) {
      const ch = typeof channelOrId === "string" ? channelsState.find((it) => it && it.id === channelOrId) : channelOrId;
      if (ch) openDialogInternal(ch, ch.type);
    }

    function closeDialog() {
      const dlg = getEl("push-channel-dialog");
      if (!dlg) return;
      getEl("push-ch-delete-confirm")?.classList.add("hidden");
      if (typeof dlg.close === "function" && dlg.open) dlg.close();
      else dlg.removeAttribute("open");
    }

    async function testChannelById(id, btnEl) {
      if (!id) return { ok: false };
      if (btnEl) {
        const prevTimer = testTimers.get(id);
        if (prevTimer) { clearTimeout(prevTimer); testTimers.delete(id); }
        btnEl.disabled = true;
        btnEl.classList.remove("is-ok", "is-err");
        btnEl.textContent = "…";
      }

      let ok = false;
      let errMsg = "";
      try {
        const resp = await fetch(`${API_BASE}/${encodeURIComponent(id)}/test`, { method: "POST", credentials: "same-origin" });
        if (resp && resp.ok) {
          ok = true;
          setListError("");
        } else {
          errMsg = await extractErrorText(resp, "发送失败");
          setListError(errMsg);
        }
      } catch (_) {
        errMsg = tr("发送失败");
        setListError(errMsg);
      }

      if (btnEl) {
        btnEl.disabled = false;
        btnEl.classList.add(ok ? "is-ok" : "is-err");
        btnEl.textContent = ok ? `✓ ${tr("已送达")}` : tr("发送失败");
        testTimers.set(
          id,
          setTimeout(() => {
            btnEl.classList.remove("is-ok", "is-err");
            btnEl.textContent = tr("测试");
            testTimers.delete(id);
          }, 3500)
        );
      }
      if (ok && root && typeof root.showToast === "function") root.showToast(tr("测试推送已发送"));
      return { ok, error: errMsg };
    }

    async function toggleChannelEnabled(id, enabled, inputEl) {
      const idx = channelsState.findIndex((it) => it && it.id === id);
      if (idx < 0) return false;
      const target = channelsState[idx];

      const prevEnabled = target.enabled !== false;
      const nextEnabled = Boolean(enabled);
      channelsState[idx] = { ...target, enabled: nextEnabled };
      const badgeEl = getEl("push-channels-enabled-badge");
      if (badgeEl) badgeEl.textContent = formatEnabledCount(channelsState, tr).text;
      if (inputEl) inputEl.disabled = true;

      try {
        const resp = await fetch(`${API_BASE}/${encodeURIComponent(id)}`, {
          method: "PUT",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(buildTogglePayload(target, nextEnabled)),
        });
        if (!resp || !resp.ok) {
          channelsState[idx] = { ...target, enabled: prevEnabled };
          if (inputEl) inputEl.checked = prevEnabled;
          setListError(await extractErrorText(resp, "推送渠道同步失败"));
          renderList();
          return false;
        }
        const data = await resp.json();
        if (data && data.channel) channelsState[idx] = data.channel;
        setListError("");
        renderList();
        return true;
      } catch (_) {
        channelsState[idx] = { ...target, enabled: prevEnabled };
        if (inputEl) inputEl.checked = prevEnabled;
        setListError(tr("推送渠道同步失败"));
        renderList();
        return false;
      } finally {
        if (inputEl) inputEl.disabled = false;
      }
    }

    async function runModalRequest(url, fetchOpts, failKey) {
      isBusy = true;
      setFormStatus("", "");
      syncProviderFieldsUI();
      try {
        const resp = await fetch(url, fetchOpts);
        if (!resp || !resp.ok) {
          const errMsg = await extractErrorText(resp, failKey);
          const base = tr(failKey);
          setFormStatus(`${base}${errMsg && errMsg !== base ? `: ${errMsg}` : ""}`, "error");
          return { ok: false };
        }
        return { ok: true, data: await resp.json().catch(() => null) };
      } catch (_) {
        setFormStatus(tr(failKey), "error");
        return { ok: false };
      } finally {
        isBusy = false;
        syncProviderFieldsUI();
      }
    }

    async function saveCurrentDialog() {
      if (isBusy) return false;
      if (editingChannel && editingChannel.source === "env") {
        setFormStatus(tr("环境变量渠道不可在界面删除，可点击测试验证连通性"), "info");
        return false;
      }
      const draft = readDraftFromForm();
      const validation = validateChannelDraft(draft, editingChannel);
      if (!validation.ok) {
        setFormStatus(tr(validation.errorKey), "error");
        return false;
      }
      const isEdit = Boolean(editingChannel && editingChannel.id);
      const url = isEdit ? `${API_BASE}/${encodeURIComponent(editingChannel.id)}` : API_BASE;
      const res = await runModalRequest(
        url,
        {
          method: isEdit ? "PUT" : "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(buildChannelPayload(draft, editingChannel, { includeId: false })),
        },
        "保存失败"
      );
      if (!res.ok) return false;

      if (res.data && res.data.channel) {
        if (isEdit) {
          const idx = channelsState.findIndex((it) => it && it.id === editingChannel.id);
          if (idx >= 0) channelsState[idx] = res.data.channel;
          else channelsState.push(res.data.channel);
        } else {
          channelsState.push(res.data.channel);
        }
        renderList();
      } else {
        await refresh();
      }
      closeDialog();
      if (root && typeof root.showToast === "function") root.showToast(tr("保存成功"));
      return true;
    }

    async function testCurrentDraft() {
      if (isBusy) return false;
      let url = `${API_BASE}/test`;
      let fetchOpts = { method: "POST", credentials: "same-origin" };

      if (editingChannel && editingChannel.source === "env" && editingChannel.id) {
        url = `${API_BASE}/${encodeURIComponent(editingChannel.id)}/test`;
      } else {
        const draft = readDraftFromForm();
        const validation = validateChannelDraft(draft, editingChannel);
        if (!validation.ok) {
          setFormStatus(tr(validation.errorKey), "error");
          return false;
        }
        fetchOpts.headers = { "Content-Type": "application/json" };
        fetchOpts.body = JSON.stringify(buildChannelPayload(draft, editingChannel, { includeId: true }));
      }

      const res = await runModalRequest(url, fetchOpts, "发送失败");
      if (!res.ok) return false;
      setFormStatus(tr("测试推送已发送"), "ok");
      return true;
    }

    async function deleteCurrentDialog() {
      if (isBusy || !editingChannel || !editingChannel.id) return false;
      if (editingChannel.source === "env") {
        setFormStatus(tr("环境变量渠道不可在界面删除，可点击测试验证连通性"), "info");
        return false;
      }
      getEl("push-ch-delete-confirm")?.classList.add("hidden");
      const res = await runModalRequest(
        `${API_BASE}/${encodeURIComponent(editingChannel.id)}`,
        { method: "DELETE", credentials: "same-origin" },
        "删除失败"
      );
      if (!res.ok) return false;
      channelsState = channelsState.filter((it) => it && it.id !== editingChannel.id);
      renderList();
      closeDialog();
      return true;
    }

    function bindIconPreviewFallbacks(dlg) {
      dlg?.querySelectorAll(".push-ch-icon-img").forEach((img) => {
        const markLoaded = () => { if (img.naturalWidth > 0) img.classList.add("is-loaded"); };
        const markError = () => { img.classList.remove("is-loaded"); img.style.display = "none"; };
        img.addEventListener("load", markLoaded);
        img.addEventListener("error", markError);
        if (img.complete) {
          if (img.naturalWidth > 0) markLoaded();
          else markError();
        }
      });
    }

    function bindSecretClearPair(inputId, checkboxId) {
      const input = getEl(inputId);
      const cb = getEl(checkboxId);
      if (!input || !cb) return;
      input.addEventListener("input", () => { if (input.value.trim()) cb.checked = false; });
      cb.addEventListener("change", () => { if (cb.checked) input.value = ""; });
    }

    function init() {
      if (initialized) return refresh();
      initialized = true;

      getEl("btn-add-push-channel")?.addEventListener("click", () => openCreateDialog());

      const dlg = getEl("push-channel-dialog");
      if (dlg) {
        bindIconPreviewFallbacks(dlg);
        dlg.addEventListener("click", (e) => { if (e.target === dlg && !isBusy) closeDialog(); });
        getEl("btn-push-ch-cancel")?.addEventListener("click", () => { if (!isBusy) closeDialog(); });
        getEl("btn-push-ch-delete")?.addEventListener("click", () => {
          if (!isBusy && editingChannel && editingChannel.source !== "env") {
            getEl("push-ch-delete-confirm")?.classList.remove("hidden");
          }
        });
        getEl("btn-push-ch-delete-cancel")?.addEventListener("click", () => {
          getEl("push-ch-delete-confirm")?.classList.add("hidden");
        });
        getEl("btn-push-ch-delete-confirm")?.addEventListener("click", () => deleteCurrentDialog());

        getEl("push-ch-type-seg")?.querySelectorAll(".push-ch-seg-btn").forEach((btn) => {
          btn.addEventListener("click", () => {
            if (isBusy || (editingChannel && editingChannel.source === "env")) return;
            const nextType = normalizeChannelType(btn.getAttribute("data-channel-type"));
            if (nextType === activeType) return;
            activeType = nextType;
            if (activeType === "bark") {
              const groupInput = getEl("push-ch-group");
              if (groupInput && !groupInput.value.trim() && !editingChannel) groupInput.value = "Antigravity";
            }
            setFormStatus("", "");
            syncProviderFieldsUI();
          });
        });

        getEl("push-ch-events-chips")?.querySelectorAll(".push-ch-event-chip").forEach((chip) => {
          chip.addEventListener("click", () => {
            if (isBusy || (editingChannel && editingChannel.source === "env")) return;
            selectedEvents = toggleEventSelection(selectedEvents, chip.getAttribute("data-event-key"));
            syncEventChipsUI();
          });
        });

        bindSecretClearPair("push-ch-secret", "push-ch-clear-secret");
        bindSecretClearPair("push-ch-enc-key", "push-ch-clear-enc-key");
        bindSecretClearPair("push-ch-bot-token", "push-ch-clear-bot-token");

        getEl("btn-push-ch-test")?.addEventListener("click", () => testCurrentDraft());
        getEl("push-ch-form")?.addEventListener("submit", (e) => {
          e.preventDefault();
          saveCurrentDialog();
        });
      }

      if (root && typeof root.addEventListener === "function") {
        root.addEventListener("mgy:languagechange", () => {
          renderList();
          const dialogEl = getEl("push-channel-dialog");
          if (dialogEl && dialogEl.open) {
            syncProviderFieldsUI();
          } else if (!editingChannel) {
            activeType = getDefaultCreateType();
          }
        });
      }

      renderList();
      const alertsSub = getEl("settings-sub-alerts");
      if (alertsSub && alertsSub.classList && !alertsSub.classList.contains("hidden")) {
        return refresh();
      }
      return Promise.resolve(channelsState.slice());
    }

    return {
      PROVIDERS,
      DOMESTIC_CREATE_TYPES,
      INTERNATIONAL_CREATE_TYPES,
      EVENT_KEYS,
      EVENT_LABEL_KEYS,
      CLICK_MODES,
      isZhHansLocale,
      getDefaultCreateType,
      getSelectableProviderTypes,
      getEmptyStateDescKey,
      getProvidersSubtitleKey,
      normalizeChannelType,
      getProviderBadge,
      normalizeChannelLang,
      normalizeClickMode,
      normalizeSelectedEvents,
      toggleEventSelection,
      isValidHttpUrl,
      isValidBarkTarget,
      getChannelBadges,
      formatChannelSummary,
      formatEnabledCount,
      validateChannelDraft,
      buildChannelPayload,
      buildTogglePayload,
      buildChannelRowElement,
      init,
      refresh,
      getChannels: () => channelsState.slice(),
      openCreateDialog,
      openEditDialog,
      closeDialog,
      testChannelById,
      toggleChannelEnabled,
      saveCurrentDialog,
      testCurrentDraft,
      deleteCurrentDialog,
    };
  }
);
