import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const nav04Path = path.join(__dirname, "js", "nav", "04-delegation-drag-gestures.js");
const nav04Src = fs.readFileSync(nav04Path, "utf8");
const i18nSrc = fs.readFileSync(path.join(__dirname, "js", "i18n.js"), "utf8");
const i18nDir = path.join(__dirname, "i18n");
const PACK_LANGS = ["en", "ja", "zh-Hant", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"];

function extractDeleteSlice() {
  const startMarker = "// --- Delete Conversation ActionSheet ---";
  const endMarker = "// --- Rename Conversation Alert Dialog ---";
  const start = nav04Src.indexOf(startMarker);
  const end = nav04Src.indexOf(endMarker);
  assert.ok(start >= 0 && end > start, "Expected delete section markers in 04-delegation-drag-gestures.js");
  return nav04Src.slice(start, end);
}

function makeSandbox({ trajectories = {}, langPack = null, langCode = "zh-CN" } = {}) {
  const subtitleEl = { textContent: "此操作将永久删除会话记录且无法撤销。" };
  const sheetClasses = new Set(["hidden"]);
  const sheetEl = {
    classList: {
      add(c) { sheetClasses.add(c); },
      remove(c) { sheetClasses.delete(c); },
      contains(c) { return sheetClasses.has(c); },
    },
  };
  const rpcCalls = [];
  const clearedDrafts = [];
  const deletedPersistent = [];
  let syncReturnedCalls = 0;

  let translator = (s) => s;
  if (langPack) {
    const i18nCtx = {
      console, Date, RegExp, Set, Map, Array, Object, String, Number, Boolean, Math, Promise,
      encodeURIComponent,
      CustomEvent: function CustomEvent(type, init) { this.type = type; this.detail = init?.detail; },
      Node: { ELEMENT_NODE: 1, TEXT_NODE: 3 },
      NodeFilter: { SHOW_ELEMENT: 1, SHOW_TEXT: 4, FILTER_ACCEPT: 1, FILTER_REJECT: 2 },
      localStorage: { getItem: () => langCode, setItem() {}, removeItem() {} },
      navigator: { language: langCode, languages: [langCode] },
      document: {
        readyState: "complete",
        documentElement: { lang: langCode, dir: "ltr", setAttribute() {}, getAttribute: () => null },
        body: null,
        cookie: "",
        querySelector: () => null,
        querySelectorAll: () => [],
        addEventListener() {},
      },
      __mgyI18nPreload: { [langCode]: Promise.resolve(langPack) },
      fetch: async () => ({ ok: true, status: 200, json: async () => langPack }),
      addEventListener() {},
      dispatchEvent() {},
    };
    i18nCtx.window = i18nCtx;
    vm.createContext(i18nCtx);
    vm.runInContext(i18nSrc, i18nCtx, { filename: "web/js/i18n.js" });
    translator = (s) => i18nCtx.I18n.t(s);
    i18nCtx.I18n._ready = i18nCtx.I18n.setLanguage(langCode);
    return { ready: i18nCtx.I18n._ready, translator };
  }

  const ctx = {
    console, Set, Map, Array, Object, String, Number, Boolean,
    setTimeout(fn) { fn(); },
    CSS: { escape: (s) => String(s) },
    escapeHtml: (s) => String(s ?? ""),
    t: translator,
    currentTrajectories: trajectories,
    sessionStepsCache: Object.fromEntries(Object.keys(trajectories).map((k) => [k, []])),
    sessionStepsLRU: Object.keys(trajectories),
    PersistentStepsCache: { delete(id) { deletedPersistent.push(id); } },
    DraftManager: { clear(id) { clearedDrafts.push(id); } },
    lastReturnedCascadeId: "",
    syncReturnedConversationCard() { syncReturnedCalls += 1; },
    triggerHaptic() {},
    loadConversations() {},
    rpc: async (method, payload) => {
      rpcCalls.push({ method, payload });
      return { ok: true };
    },
    document: {
      getElementById(id) {
        if (id === "actionsheet-delete") return sheetEl;
        if (id === "actionsheet-delete-subtitle") return subtitleEl;
        return null;
      },
      querySelector() { return null; },
    },
  };
  vm.createContext(ctx);
  vm.runInContext(extractDeleteSlice(), ctx, { filename: "web/js/nav/04-delegation-drag-gestures.js#delete" });
  return {
    ctx,
    subtitleEl,
    sheetEl,
    rpcCalls,
    clearedDrafts,
    deletedPersistent,
    getSyncReturnedCalls: () => syncReturnedCalls,
  };
}

test("Web delete ActionSheet warns on direct + nested /btw branches, ignores promoted forks, and cascades cleanup", async () => {
  const trajectories = {
    "parent-1": { status: "CASCADE_RUN_STATUS_IDLE", isSideQuestion: false },
    "side-1": { status: "CASCADE_RUN_STATUS_RUNNING", isWorking: true, isSideQuestion: true, branchParentId: "parent-1" },
    "side-2": { status: "CASCADE_RUN_STATUS_IDLE", isWorking: false, isSideQuestion: true, branchParentId: "parent-1" },
    "nested-3": { status: "CASCADE_RUN_STATUS_RUNNING", resolvedStatus: "RUNNING", isSideQuestion: true, branchParentId: "side-1" },
    "promoted-fork": { status: "CASCADE_RUN_STATUS_RUNNING", isWorking: true, isSideQuestion: false, branchParentId: "parent-1" },
    "unrelated-side": { status: "CASCADE_RUN_STATUS_IDLE", isSideQuestion: true, branchParentId: "parent-2" },
  };
  const env = makeSandbox({ trajectories });

  // 1. Leaf side branch -> default subtitle
  env.ctx.openDeleteActionSheet("side-2");
  assert.equal(env.sheetEl.classList.contains("hidden"), false);
  assert.equal(env.subtitleEl.textContent, "此操作将永久删除会话记录且无法撤销。");
  env.ctx.closeDeleteActionSheet();

  // 2. side-1 has 1 running nested branch (nested-3)
  env.ctx.openDeleteActionSheet("side-1");
  assert.equal(env.subtitleEl.textContent, "该会话下有 1 个正在运行的 /btw 旁路分支将被一并永久删除，且无法撤销。");
  env.ctx.closeDeleteActionSheet();
  assert.equal(env.subtitleEl.textContent, "此操作将永久删除会话记录且无法撤销。");

  // 3. parent-1 has 3 descendant side branches (2 running), excluding promoted-fork
  env.ctx.openDeleteActionSheet("parent-1");
  assert.equal(env.subtitleEl.textContent, "该会话下有 3 个 /btw 旁路分支（含 2 个运行中）将被一并永久删除，且无法撤销。");

  // 4. Confirm delete cleans parent-1 + side-1 + side-2 + nested-3 optimistically, leaves promoted-fork intact
  env.ctx.lastReturnedCascadeId = "nested-3";
  await env.ctx.confirmDeleteConversation();
  assert.equal(env.rpcCalls.length, 1);
  assert.equal(env.rpcCalls[0].method, "DeleteCascadeTrajectory");
  assert.equal(env.rpcCalls[0].payload.cascadeId, "parent-1");
  assert.equal(env.ctx.currentTrajectories["parent-1"], undefined);
  assert.equal(env.ctx.currentTrajectories["side-1"], undefined);
  assert.equal(env.ctx.currentTrajectories["side-2"], undefined);
  assert.equal(env.ctx.currentTrajectories["nested-3"], undefined);
  assert.ok(env.ctx.currentTrajectories["promoted-fork"], "promoted standalone fork must stay in currentTrajectories");
  assert.ok(env.ctx.currentTrajectories["unrelated-side"], "unrelated side branch must stay in currentTrajectories");
  assert.equal(env.ctx.lastReturnedCascadeId, "");
  assert.equal(env.getSyncReturnedCalls(), 1);
  assert.deepEqual(env.clearedDrafts.sort(), ["nested-3", "parent-1", "side-1", "side-2"]);
  assert.deepEqual(env.deletedPersistent.sort(), ["nested-3", "parent-1", "side-1", "side-2"]);
});

test("all 19 Web i18n packs translate all 4 cascade-delete warning variants cleanly", async () => {
  const inputs = [
    "该会话下有 1 个 /btw 旁路分支将被一并永久删除，且无法撤销。",
    "该会话下有 1 个正在运行的 /btw 旁路分支将被一并永久删除，且无法撤销。",
    "该会话下有 3 个 /btw 旁路分支将被一并永久删除，且无法撤销。",
    "该会话下有 3 个 /btw 旁路分支（含 2 个运行中）将被一并永久删除，且无法撤销。",
  ];
  for (const lang of PACK_LANGS) {
    const pack = JSON.parse(fs.readFileSync(path.join(i18nDir, `${lang}.json`), "utf8"));
    const { ready, translator } = makeSandbox({ langPack: pack, langCode: lang });
    await ready;
    for (const src of inputs) {
      const out = translator(src);
      assert.notEqual(out, src, `${lang} must translate ${src}`);
      if (lang !== "zh-Hant" && lang !== "ja") {
        assert.equal(/[\u4e00-\u9fff]/.test(out), false, `${lang} leaked CJK in "${out}"`);
      }
      assert.equal(out.includes("/btw"), true, `${lang} should preserve /btw marker in "${out}"`);
    }
    assert.equal(translator(inputs[2]).includes("3"), true, `${lang} must interpolate totalCount=3`);
    assert.equal(translator(inputs[3]).includes("3") && translator(inputs[3]).includes("2"), true, `${lang} must interpolate totalCount=3 & runningCount=2`);
  }
});
