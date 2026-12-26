import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const desktopAssistDir = path.join(__dirname, "..", "internal", "proxy", "desktop_ai_assist");

function loadDesktopAssistSource() {
  const parts = ["00-i18n-locales.js", "10-translate-filters-cache.js", "20-local-verbs-and-dom-scan.js"];
  let code = parts.map((f) => fs.readFileSync(path.join(desktopAssistDir, f), "utf8")).join("\n");
  // Expose internal helpers from the IIFE for deterministic white-box verification.
  code += `
  window.__TEST_HOOKS__ = {
    state,
    looksLikeShellCommand,
    needsTranslation,
    tryLocalToolLabelTranslate,
    queueInlineTextNode,
    flushInlineQueues,
    resolveNodeCascadeId,
    runDomScan,
  };
})();
`;
  return code;
}

function createFakeDOM() {
  class FakeClassList {
    constructor(el) { this.el = el; }
    _tokens() { return String(this.el.className || "").trim().split(/\s+/).filter(Boolean); }
    contains(c) { return this._tokens().includes(c); }
  }

  class FakeNode {
    constructor(nodeType) {
      this.nodeType = nodeType;
      this.parentElement = null;
      this.parentNode = null;
      this.childNodes = [];
      this.isConnected = true;
    }
  }

  class FakeText extends FakeNode {
    constructor(val) {
      super(3);
      this.nodeValue = String(val);
    }
  }

  class FakeElement extends FakeNode {
    constructor(tagName, attrs = {}) {
      super(1);
      this.tagName = String(tagName || "DIV").toUpperCase();
      this.attrs = new Map();
      this.className = "";
      this.title = "";
      this.style = {};
      this.isContentEditable = false;
      this.classList = new FakeClassList(this);
      for (const [k, v] of Object.entries(attrs)) {
        if (k === "class" || k === "className") this.className = String(v);
        else if (k === "title") { this.title = String(v); this.attrs.set("title", String(v)); }
        else this.attrs.set(k, String(v));
      }
    }
    get children() { return this.childNodes.filter((n) => n.nodeType === 1); }
    get textContent() {
      return this.childNodes.map((n) => (n.nodeType === 3 ? n.nodeValue : n.textContent)).join("");
    }
    appendChild(child) {
      child.parentNode = this;
      child.parentElement = this;
      this.childNodes.push(child);
      return child;
    }
    getAttribute(k) {
      if (k === "class") return this.className;
      if (k === "title") return this.attrs.has("title") ? this.title : null;
      return this.attrs.has(k) ? this.attrs.get(k) : null;
    }
    hasAttribute(k) { return this.attrs.has(k) || (k === "title" && !!this.title); }
    setAttribute(k, v) {
      if (k === "title") this.title = String(v);
      this.attrs.set(k, String(v));
    }
    removeAttribute(k) {
      if (k === "title") this.title = "";
      this.attrs.delete(k);
    }
    getBoundingClientRect() { return { top: 40, bottom: 80, width: 320, height: 32 }; }
    matches(selectorList) {
      return selectorList.split(",").some((raw) => matchesSelector(this, raw.trim(), null));
    }
    closest(selectorList) {
      let cur = this;
      while (cur) {
        if (cur.matches(selectorList)) return cur;
        cur = cur.parentElement;
      }
      return null;
    }
    querySelectorAll(selectorList) {
      const sels = selectorList.split(",").map((s) => s.trim()).filter(Boolean);
      const out = [];
      const seen = new Set();
      const visit = (el) => {
        for (const ch of el.children) {
          for (const sel of sels) {
            if (!seen.has(ch) && matchesSelector(ch, sel, this)) {
              seen.add(ch);
              out.push(ch);
            }
          }
          visit(ch);
        }
      };
      visit(this);
      return out;
    }
    querySelector(selectorList) {
      return this.querySelectorAll(selectorList)[0] || null;
    }
  }

  function matchSimple(el, simple, scopeEl) {
    if (!el || el.nodeType !== 1) return false;
    if (simple === ":scope") return el === scopeEl;
    let rest = simple;
    const tagMatch = /^[a-zA-Z][a-zA-Z0-9-]*/.exec(rest);
    if (tagMatch) {
      if (el.tagName !== tagMatch[0].toUpperCase()) return false;
      rest = rest.slice(tagMatch[0].length);
    }
    while (rest.length > 0) {
      if (rest[0] === ".") {
        const m = /^\.([a-zA-Z0-9_-]+)/.exec(rest);
        if (!m || !el.classList.contains(m[1])) return false;
        rest = rest.slice(m[0].length);
      } else if (rest[0] === "[") {
        const end = rest.indexOf("]");
        if (end < 0) return false;
        const inner = rest.slice(1, end);
        const eqIdx = inner.indexOf("=");
        if (eqIdx < 0) {
          if (!el.hasAttribute(inner)) return false;
        } else {
          let attrName = inner.slice(0, eqIdx);
          let op = "=";
          if (attrName.endsWith("^")) {
            op = "^=";
            attrName = attrName.slice(0, -1);
          }
          const wantVal = inner.slice(eqIdx + 1).replace(/^["']|["']$/g, "");
          const gotVal = el.getAttribute(attrName);
          if (gotVal === null) return false;
          if (op === "=" && gotVal !== wantVal) return false;
          if (op === "^=" && !gotVal.startsWith(wantVal)) return false;
        }
        rest = rest.slice(end + 1);
      } else {
        return false;
      }
    }
    return true;
  }

  function matchesSelector(el, selector, scopeEl) {
    // Parse descendant (' ') and direct child ('>') combinators right-to-left.
    const tokens = selector.replace(/\s*>\s*/g, " > ").trim().split(/\s+/);
    let idx = tokens.length - 1;
    if (!matchSimple(el, tokens[idx], scopeEl)) return false;
    idx--;
    let cur = el;
    while (idx >= 0) {
      if (tokens[idx] === ">") {
        idx--;
        cur = cur.parentElement;
        if (!cur || !matchSimple(cur, tokens[idx], scopeEl)) return false;
        idx--;
      } else {
        let p = cur.parentElement;
        let matched = null;
        while (p) {
          if (matchSimple(p, tokens[idx], scopeEl)) {
            matched = p;
            break;
          }
          p = p.parentElement;
        }
        if (!matched) return false;
        cur = matched;
        idx--;
      }
    }
    return true;
  }

  const root = new FakeElement("HTML");
  const document = {
    documentElement: Object.assign(root, { clientHeight: 900 }),
    visibilityState: "visible",
    cookie: "mgy_lang=zh",
    querySelectorAll: (s) => root.querySelectorAll(s),
    querySelector: (s) => root.querySelector(s),
    createElement: (tag) => new FakeElement(tag),
    createTextNode: (v) => new FakeText(v),
    createTreeWalker: (node) => {
      const list = [];
      const walk = (cur) => {
        for (const ch of cur.childNodes) {
          if (ch.nodeType === 3) list.push(ch);
          else walk(ch);
        }
      };
      walk(node);
      let pos = 0;
      return { nextNode: () => (pos < list.length ? list[pos++] : null) };
    },
  };
  return { FakeElement, FakeText, root, document };
}

function bootAssistHarness(fetchImpl) {
  const dom = createFakeDOM();
  const timers = [];
  const win = {
    __MGY_DESKTOP_AI_ASSIST_INIT__: false,
    __APP_CONFIG__: { locale: "zh-CN" },
    innerHeight: 900,
    location: { pathname: "/c/main-cascade-1111", search: "", origin: "http://127.0.0.1:58900" },
  };
  const ctx = {
    window: win,
    document: dom.document,
    location: win.location,
    navigator: { language: "zh-CN" },
    NodeFilter: { SHOW_TEXT: 4 },
    fetch: fetchImpl,
    setTimeout: (fn, ms) => {
      const handle = { fn, ms, cleared: false };
      timers.push(handle);
      return handle;
    },
    clearTimeout: (handle) => { if (handle) handle.cleared = true; },
    requestAnimationFrame: (fn) => fn(),
    URL, URLSearchParams, console, Map, Set, WeakMap, WeakSet, Array, Object, String, Number, Boolean, RegExp, Math, Date, Promise, Error,
  };
  vm.createContext(ctx);
  vm.runInContext(loadDesktopAssistSource(), ctx, { filename: "desktop_ai_assist#test" });
  const hooks = win.__TEST_HOOKS__;
  hooks.state.loaded = true;
  hooks.state.translateAvailable = true;
  hooks.state.resolvedLang = "zh-Hans";
  hooks.state.prefs.titleTranslateEnabled = true;
  hooks.state.prefs.stepPlanTranslateEnabled = true;
  hooks.state.prefs.focusTranslateEnabled = true;
  hooks.state.prefs.stepDetailTranslateEnabled = true;
  return { dom, hooks, timers };
}

test("Issue #223 retest: local zero-token tool-group summaries, expanded step verbs, finished banners, and PowerShell shell detection", () => {
  const { hooks } = bootAssistHarness(async () => ({ ok: true, json: async () => ({ translations: {} }) }));

  // 1. Upstream ctd() tool-group summaries translate locally with 0 remote calls
  assert.equal(hooks.tryLocalToolLabelTranslate("Explored file", "zh-Hans"), "浏览文件");
  assert.equal(hooks.tryLocalToolLabelTranslate("Explored files, ran commands", "zh-Hans"), "浏览文件，运行命令");
  assert.equal(hooks.tryLocalToolLabelTranslate("Explored files, ran commands, edited files", "zh-Hans"), "浏览文件，运行命令，编辑文件");
  assert.equal(hooks.tryLocalToolLabelTranslate("Checked memory, updated memories", "zh-Hans"), "检查记忆，更新记忆");

  // 2. Single-step verbs, Killed task, Ran <shell>, and completion banners
  assert.equal(hooks.tryLocalToolLabelTranslate("Ran", "zh-Hans"), "已运行");
  assert.equal(hooks.tryLocalToolLabelTranslate("Analyzed", "zh-Hans"), "已分析");
  assert.equal(hooks.tryLocalToolLabelTranslate("Edited", "zh-Hans"), "已编辑");
  assert.equal(hooks.tryLocalToolLabelTranslate("Edited internal/proxy/btw.go:12-30", "zh-Hans"), "已编辑 internal/proxy/btw.go:12-30");
  assert.equal(hooks.tryLocalToolLabelTranslate("Killed task dev-server", "zh-Hans"), "已终止任务 dev-server");
  assert.equal(hooks.tryLocalToolLabelTranslate("Background command finished", "zh-Hans"), "后台命令已完成");
  assert.equal(
    hooks.tryLocalToolLabelTranslate("Ran Get-ChildItem -Recurse | Select-Object Name, LastWriteTime", "zh-Hans"),
    "已运行 Get-ChildItem -Recurse | Select-Object Name, LastWriteTime"
  );
  // Natural-language English banner should NOT be locally half-translated
  assert.equal(hooks.tryLocalToolLabelTranslate("Verify side question title sync finished", "zh-Hans"), null);

  // 3. PowerShell commands are rejected by looksLikeShellCommand / needsTranslation
  assert.equal(hooks.looksLikeShellCommand("Select-Object Name, Length, LastWriteTime"), true);
  assert.equal(hooks.looksLikeShellCommand("Get-ChildItem -Recurse | Where-Object { $_.Length -gt 0 }"), true);
  assert.equal(hooks.looksLikeShellCommand(`PS C:\\repo> pwsh -NoProfile -Command "Get-Process"`), true);
  assert.equal(hooks.needsTranslation("Select-Object Name, Length, LastWriteTime", "zh-Hans"), false);
  assert.equal(hooks.looksLikeShellCommand("Verify side-question translation on Windows."), false);
});

test("Issue #223 retest: DOM scan covers top side-question tabs, nested expanded steps, collapsible finished banner, and skips raw tool output & non-SQ tabs", async () => {
  const apiCalls = [];
  const { dom, hooks, timers } = bootAssistHarness(async (_url, opts) => {
    const body = JSON.parse(opts.body);
    apiCalls.push(body);
    const translations = {};
    for (const it of body.items) {
      translations[it.id] = "译:" + it.text;
    }
    return { ok: true, json: async () => ({ translations }) };
  });

  const { FakeElement: El, FakeText: Txt, root } = dom;

  // 1. Side Panel top tab strip: 1 historical side-question tab + 1 draft tab + 1 file tab
  const strip = root.appendChild(new El("div", { "data-testid": "side-panel-tab-strip-scroller" }));
  const sqTabWrap = strip.appendChild(new El("div", { class: "agy-aux-tab" }));
  const sqTabBtn = sqTabWrap.appendChild(new El("button", { "data-tab-id": "side_question__sq-hist-42" }));
  const sqTabTitle = sqTabBtn.appendChild(new El("div", { class: "agy-aux-tab-title" }));
  const sqTabText = sqTabTitle.appendChild(new Txt("Legacy Side Question Title"));

  const draftTabBtn = strip.appendChild(new El("div", { class: "agy-aux-tab" }))
    .appendChild(new El("button", { "data-tab-id": "side_question__draft" }));
  const draftTabText = draftTabBtn.appendChild(new El("div", { class: "agy-aux-tab-title" }))
    .appendChild(new Txt("New Side Question"));

  const fileTabBtn = strip.appendChild(new El("div", { class: "agy-aux-tab" }))
    .appendChild(new El("button", { "data-tab-id": "file__/repo/README.md" }));
  const fileTabText = fileTabBtn.appendChild(new El("div", { class: "agy-aux-tab-title" }))
    .appendChild(new Txt("Release Notes Overview"));

  // 2. Side-question tab conversation body with expanded tool group + nested step items + collapsible system-message-row
  const sqConv = root.appendChild(new El("div", {
    "data-testid": "side-question-tab-conversation",
    "data-cascade-id": "sq-hist-42",
  }));
  const stepRows = sqConv.appendChild(new El("div", { "data-step-rows": "true" }));
  const groupWrap = stepRows.appendChild(new El("div", { class: "relative" }));
  const groupBtn = groupWrap.appendChild(new El("button", { "data-testid": "tool-group-collapsible", "aria-expanded": "true" }));
  const groupLabelText = groupBtn.appendChild(new El("span")).appendChild(new Txt("Explored files, ran commands"));

  // Nested 6 levels deep inside expanded J0 -> flex-col -> [data-step-index] -> grow -> L0 -> row
  const stepList = groupWrap.appendChild(new El("div", { class: "overflow-y-auto" }))
    .appendChild(new El("div", { class: "flex flex-col gap-0.5" }));
  const stepItem = stepList.appendChild(new El("div", { "data-step-index": "7" }))
    .appendChild(new El("div", { class: "min-w-0 grow" }))
    .appendChild(new El("div", { class: "flex flex-col" }))
    .appendChild(new El("div", { class: "group flex w-full min-w-0 items-center min-h-8 py-1 px-2" }));
  const ranPrefixText = stepItem.appendChild(new El("span")).appendChild(new Txt("Ran"));
  const monoCmdText = stepItem.appendChild(new El("span", { class: "truncate font-mono text-sm" }))
    .appendChild(new Txt("Select-Object Name, Length, LastWriteTime"));

  const killedItem = stepList.appendChild(new El("div", { "data-step-index": "8" }))
    .appendChild(new El("div", { class: "min-w-0 grow" }))
    .appendChild(new El("div", { class: "flex flex-col" }))
    .appendChild(new El("div", { class: "group flex w-full min-w-0 items-center min-h-8 py-1 px-2" }));
  const killedText = killedItem.appendChild(new El("span")).appendChild(new Txt("Killed task background-watcher"));

  // Collapsible system-message-row: banner inside button[aria-expanded], raw PowerShell output underneath
  const sysRow = sqConv.appendChild(new El("div", { "data-testid": "system-message-row" }));
  const sysJ0 = sysRow.appendChild(new El("div", { class: "relative" }));
  const sysTrigger = sysJ0.appendChild(new El("button", { "aria-expanded": "true" }));
  const sysBannerText = sysTrigger.appendChild(new El("span")).appendChild(new Txt("Background command finished"));
  const sysRawOutput = sysJ0.appendChild(new El("div", { class: "overflow-y-auto" }))
    .appendChild(new El("div", { class: "text-secondary-foreground pl-2" }))
    .appendChild(new El("p"))
    .appendChild(new Txt("PowerShell command output line: Select-Object Name, Length"));

  hooks.runDomScan();
  // Drain scheduled inline flush timers and async fetch/json microtasks
  for (const t of timers.slice()) {
    if (!t.cleared) {
      t.cleared = true;
      t.fn();
    }
  }
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));

  // Zero-token local translations applied immediately
  assert.equal(groupLabelText.nodeValue, "浏览文件，运行命令");
  assert.equal(ranPrefixText.nodeValue, "已运行");
  assert.equal(killedText.nodeValue, "已终止任务 background-watcher");
  assert.equal(sysBannerText.nodeValue, "后台命令已完成");

  // Protected command spans & expanded raw system output stayed untouched
  assert.equal(monoCmdText.nodeValue, "Select-Object Name, Length, LastWriteTime");
  assert.equal(sysRawOutput.nodeValue, "PowerShell command output line: Select-Object Name, Length");

  // Historical side-question top tab translated with extracted cascadeId; draft & file tabs untouched
  assert.equal(sqTabText.nodeValue, "译:Legacy Side Question Title");
  assert.equal(draftTabText.nodeValue, "New Side Question");
  assert.equal(fileTabText.nodeValue, "Release Notes Overview");

  assert.equal(apiCalls.length, 1, "only historical side-question tab title should trigger remote translate");
  assert.equal(apiCalls[0].cascadeId, "sq-hist-42");
  assert.equal(apiCalls[0].sourceModule, "desktop.side_question_title");
});

test("Issue #223 retest: flushInlineQueues requeues overflow beyond 16 items instead of dropping them", async () => {
  const sentBatches = [];
  const { dom, hooks, timers } = bootAssistHarness(async (_url, opts) => {
    const body = JSON.parse(opts.body);
    sentBatches.push(body.items.length);
    const translations = {};
    for (const it of body.items) {
      translations[it.id] = "译:" + it.text;
    }
    return { ok: true, json: async () => ({ translations }) };
  });

  const { FakeElement: El, FakeText: Txt, root } = dom;
  const host = root.appendChild(new El("div"));
  const textNodes = [];
  for (let i = 1; i <= 25; i++) {
    const tn = host.appendChild(new El("span")).appendChild(new Txt(`Unique step summary number ${i} for side question`));
    textNodes.push(tn);
    hooks.queueInlineTextNode(tn, "desktop.step_header", "tool_title");
  }

  // Drain all chained flush timers (batch 1 = 16, batch 2 = 9)
  let guard = 0;
  while (guard++ < 10) {
    const pending = timers.filter((t) => !t.cleared);
    if (!pending.length) break;
    for (const t of pending) {
      t.cleared = true;
      t.fn();
    }
    await new Promise((r) => setImmediate(r));
  }

  assert.deepEqual(sentBatches, [16, 9]);
  for (let i = 0; i < textNodes.length; i++) {
    assert.equal(textNodes[i].nodeValue, `译:Unique step summary number ${i + 1} for side question`);
  }
});
