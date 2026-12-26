import test from "node:test";
import { readBundledAsset } from "./test_asset_loader.mjs";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import vm from "node:vm";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

function createFakeElement(id = "") {
  const classes = new Set();
  const listeners = new Map();
  return {
    id,
    value: "",
    innerHTML: "",
    textContent: "",
    placeholder: "",
    style: {},
    dataset: {},
    scrollTop: 0,
    scrollHeight: 40,
    focused: false,
    selectionRange: null,
    classList: {
      add: (...cs) => cs.forEach((c) => classes.add(c)),
      remove: (...cs) => cs.forEach((c) => classes.delete(c)),
      contains: (c) => classes.has(c),
      toggle: (c, force) => (force === undefined ? (classes.has(c) ? classes.delete(c) : classes.add(c)) : (force ? classes.add(c) : classes.delete(c))),
    },
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    dispatchEvent(evt) {
      const fns = listeners.get(evt?.type) || [];
      fns.forEach((fn) => fn(evt));
    },
    focus() {
      this.focused = true;
    },
    setSelectionRange(start, end) {
      this.selectionRange = [start, end];
    },
    setAttribute() {},
    getAttribute() {
      return null;
    },
    querySelector() {
      return null;
    },
    querySelectorAll() {
      return [];
    },
    getBoundingClientRect() {
      return { top: 0, left: 0, width: 100, height: 32, right: 100, bottom: 32 };
    },
  };
}

function loadWorkflowAndSlashSandbox() {
  const elements = {
    "chat-input": createFakeElement("chat-input"),
    "slash-chip": createFakeElement("slash-chip"),
    "slash-picker": createFakeElement("slash-picker"),
    "sheet-workflows": createFakeElement("sheet-workflows"),
  };
  elements["sheet-workflows"].classList.add("hidden");
  elements["slash-chip"].classList.add("hidden");

  const storage = new Map();
  let updateChatControlsCalls = 0;
  const recordedUsage = [];
  const haptics = [];

  const sandbox = {
    console,
    Date,
    Math,
    JSON,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    RegExp,
    Promise,
    setTimeout,
    clearTimeout,
    Event: class Event {
      constructor(type, opts) {
        this.type = type;
        this.bubbles = Boolean(opts?.bubbles);
      }
    },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    document: {
      getElementById: (id) => elements[id] || null,
      addEventListener() {},
      body: { appendChild() {} },
    },
    window: {
      __mgySkillPillBound: true,
      Phase3: { isComposerExpanded: false, renderSuggestedResponses() {} },
      recordLocalSlashUsage(name) {
        recordedUsage.push(name);
      },
    },
    activeCascadeId: "conv-main-1",
    activeDraftSession: null,
    currentTrajectories: {},
    GATEWAY_FEATURE: { SLASH: "slash" },
    isFeatureAvailable: () => true,
    escapeHtml: (s) =>
      String(s || "")
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;"),
    t: (s) => s,
    triggerHaptic: (level) => haptics.push(level),
    updateChatControls: () => {
      updateChatControlsCalls += 1;
    },
    fetch: async () => ({ ok: true, json: async () => ({ commands: [], templates: [] }) }),
  };
  sandbox.globalThis = sandbox;
  vm.createContext(sandbox);

  const slashSrc = fs.readFileSync(path.join(repoRoot, "web/js/slash.js"), "utf8");
  const workflowsSrc = fs.readFileSync(path.join(repoRoot, "web/js/workflows.js"), "utf8");
  vm.runInContext(slashSrc, sandbox, { filename: "web/js/slash.js" });
  vm.runInContext(workflowsSrc, sandbox, { filename: "web/js/workflows.js" });
  vm.runInContext(
    "globalThis.slashState = slashState; globalThis.WORKFLOW_COLOR_CATALOG = WORKFLOW_COLOR_CATALOG;",
    sandbox
  );

  return {
    sandbox,
    elements,
    recordedUsage,
    haptics,
    getUpdateChatControlsCalls: () => updateChatControlsCalls,
  };
}

function loadActionsSendBtwSandbox({
  activeCascadeId = "conv-main-1",
  activeDraftSession = null,
  selectedSlashes = [],
  startBtwResult = true,
} = {}) {
  const inputEl = createFakeElement("chat-input");
  const startCalls = [];
  const openModalCalls = [];
  const toasts = [];
  let selected = selectedSlashes.map((c) => ({ ...c }));
  let restoredHistory = [];
  let clearedCount = 0;

  const sandbox = {
    console,
    Date,
    Math,
    JSON,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    RegExp,
    Promise,
    setTimeout,
    clearTimeout,
    document: {
      getElementById: (id) => (id === "chat-input" ? inputEl : null),
      querySelector: () => null,
      querySelectorAll: () => [],
    },
    window: {
      Phase3: {
        consumeContextItems: () => [],
        restoreContextItems: () => {},
        closeExpandedComposer: () => {},
      },
      V233: {
        startBtwAndOpen: async (payload) => {
          startCalls.push(payload);
          return startBtwResult;
        },
        openBtwModal: (payload) => {
          openModalCalls.push(payload);
        },
      },
    },
    activeCascadeId,
    pendingImages: [],
    pendingAttachments: [],
    draftDebounceTimer: null,
    DraftManager: { clear() {} },
    renderImagePreviews: () => {},
    updateChatControls: () => {},
    isCascadeRunning: () => false,
    showToast: (msg) => toasts.push(msg),
    t: (s) => s,
    getSelectedSlashCommands: () => selected,
    clearSelectedSlash: () => {
      clearedCount += 1;
      selected = [];
    },
    restoreSelectedSlashes: (list) => {
      selected = list.map((c) => ({ ...c }));
      restoredHistory.push(selected.map((c) => c.name));
    },
  };
  sandbox.globalThis = sandbox;
  vm.createContext(sandbox);

  const actionsSrc = readBundledAsset(path.join(repoRoot, "web/js/actions.js"));
  vm.runInContext(actionsSrc, sandbox, { filename: "web/js/actions.js" });
  if (activeDraftSession) {
    sandbox.__initialDraftSession = activeDraftSession;
    vm.runInContext("activeDraftSession = __initialDraftSession;", sandbox);
  }

  return {
    sandbox,
    inputEl,
    startCalls,
    openModalCalls,
    toasts,
    getSelected: () => selected,
    getClearedCount: () => clearedCount,
    restoredHistory,
  };
}

test("workflows.js quick-slash extraction, ranking, and draft auto-fill work across edge cases", () => {
  const { sandbox } = loadWorkflowAndSlashSandbox();
  const sample = [
    { name: "plan", title: "制定计划", description: "先规划后执行", kind: "system", usageCount: 10 },
    { name: "boost", title: "深度思考", description: "多角度深度推理", kind: "system", usageCount: 8 },
    { name: "goal", title: "目标推进", description: "持续执行到完成", kind: "system", usageCount: 5 },
    { name: "workflow", title: "Workflow", description: "打开模板", kind: "system", definitionPath: "", usageCount: 99 },
    { name: "ppt-master", title: "PPT Master", description: "制作演示文稿", kind: "skill", definitionPath: "/skills/ppt-master/SKILL.md", usageCount: 6 },
    { name: "compact", title: "压缩上下文", description: "压缩对话", kind: "system", usageCount: 3 },
    { name: "learn", title: "沉淀技能", description: "固化经验", kind: "system", usageCount: 1 },
  ];

  // 1. /btw 兜底识别 + 换行兼容 + 合成 /workflow 跳过
  const bareBtw = sandbox.extractLeadingSlashCommandsFromWorkflow("/btw", []);
  assert.deepEqual(Array.from(bareBtw.commands, (c) => c.name), ["btw"]);
  assert.equal(bareBtw.remainingPrompt, "");

  const btwNewline = sandbox.extractLeadingSlashCommandsFromWorkflow("/BTW\n顺便查一下", []);
  assert.deepEqual(Array.from(btwNewline.commands, (c) => c.name), ["btw"]);
  assert.equal(btwNewline.remainingPrompt, "顺便查一下");

  const multi = sandbox.extractLeadingSlashCommandsFromWorkflow("/plan /boost 审查 [模块]", sample);
  assert.deepEqual(Array.from(multi.commands, (c) => c.name), ["plan", "boost"]);
  assert.equal(multi.remainingPrompt, "审查 [模块]");

  assert.equal(
    sandbox.extractLeadingSlashCommandsFromWorkflow("/workflow 请使用 run_workflow 并发审计 [模块]", sample),
    null
  );
  assert.equal(sandbox.extractLeadingSlashCommandsFromWorkflow("/Users/hal9000/app.js", sample), null);
  assert.equal(sandbox.extractLeadingSlashCommandsFromWorkflow("/unknown test", sample), null);

  // 2. Top-6 候选排序：/btw 固定首位，合成 /workflow 排除，本地频次权重 *3 生效
  const quick = sandbox.getWorkflowQuickSlashCandidates(sample, { "ppt-master": 5 }, 6);
  assert.deepEqual(
    Array.from(quick, (c) => c.name),
    ["btw", "ppt-master", "plan", "boost", "goal", "compact"]
  );
  assert.ok(!quick.some((c) => c.name === "workflow"));

  // 3. 空白新建表单一键自动填充并默认开启长按快捷菜单，且图标直接采用斜杠命令对应图标
  const validColors = new Set(sandbox.WORKFLOW_COLOR_CATALOG.map((c) => c.key));
  const autoBtw = sandbox.applyQuickSlashToWorkflowDraft(
    sandbox.getWorkflowFallbackBtwCommand(),
    { id: "wf-1", title: "", subtitle: "", icon: "workflow", color: "indigo", templatePrompt: "", inQuickMenu: false },
    true
  );
  assert.equal(autoBtw.title, "旁路提问");
  assert.equal(autoBtw.templatePrompt, "/btw");
  assert.equal(autoBtw.icon, "slash:chat_add_on");
  assert.equal(autoBtw.inQuickMenu, true);
  assert.ok(validColors.has(autoBtw.color));

  // 3b. /swarm 直接采用蜜蜂图标与暖橙色主题（含先填标题再点 /swarm 场景）
  const swarmCmd = { name: "swarm", title: "swarm", description: "Run a swarm", icon: "hub", kind: "system" };
  const autoSwarm = sandbox.applyQuickSlashToWorkflowDraft(
    swarmCmd,
    { id: "wf-swarm", title: "", subtitle: "", icon: "workflow", color: "indigo", templatePrompt: "", inQuickMenu: false },
    true
  );
  assert.equal(autoSwarm.title, "swarm");
  assert.equal(autoSwarm.templatePrompt, "/swarm");
  assert.equal(autoSwarm.icon, "slash:swarm_bee");
  assert.equal(autoSwarm.color, "orange");
  assert.equal(autoSwarm.inQuickMenu, true);

  const titledSwarm = sandbox.applyQuickSlashToWorkflowDraft(
    swarmCmd,
    { id: "wf-swarm-2", title: "蜂群并发", subtitle: "", icon: "workflow", color: "indigo", templatePrompt: "", inQuickMenu: false },
    true
  );
  assert.equal(titledSwarm.title, "蜂群并发");
  assert.equal(titledSwarm.templatePrompt, "/swarm");
  assert.equal(titledSwarm.icon, "slash:swarm_bee");
  assert.equal(titledSwarm.color, "orange");

  // 3c. slash:* 图标归一化、蜜蜂图标渲染与离线前导斜杠推导
  assert.equal(sandbox.normalizeWorkflowIconKey("slash:swarm_bee"), "slash:swarm_bee");
  assert.equal(sandbox.normalizeWorkflowIconKey("slash:hub"), "slash:swarm_bee");
  assert.equal(sandbox.normalizeWorkflowIconKey("slash:forum"), "slash:forum");
  assert.equal(sandbox.normalizeWorkflowIconKey("slash:invalid_nope"), "workflow");
  assert.equal(sandbox.leadingSlashIconKeyFromPrompt("/swarm 并行重构", []), "slash:swarm_bee");
  assert.equal(sandbox.leadingSlashIconKeyFromPrompt("/ppt-master 做复盘", sample), "slash:code_blocks");
  assert.equal(sandbox.leadingSlashIconKeyFromPrompt("/workflow 请使用 run_workflow", sample), null);
  assert.ok(sandbox.workflowIconSvg("slash:swarm_bee", 18).includes('data-slash-icon="swarm_bee"'));
  assert.ok(sandbox.workflowIconSvg("slash:chat_add_on", 18).includes('data-slash-icon="chat_add_on"'));

  // 4. 已有内容或编辑已有模板时保留原元信息，仅前置插入且防重复
  const preserved = sandbox.applyQuickSlashToWorkflowDraft(
    sample[0],
    { id: "wf-2", title: "自定义", subtitle: "原简介", icon: "bug", color: "orange", templatePrompt: "分析 [文件]", inQuickMenu: false },
    false
  );
  assert.equal(preserved.title, "自定义");
  assert.equal(preserved.subtitle, "原简介");
  assert.equal(preserved.icon, "bug");
  assert.equal(preserved.color, "orange");
  assert.equal(preserved.inQuickMenu, false);
  assert.equal(preserved.templatePrompt, "/plan 分析 [文件]");

  const noDup = sandbox.applyQuickSlashToWorkflowDraft(
    sample[0],
    { ...preserved, templatePrompt: "/PLAN 分析 [文件]" },
    false
  );
  assert.equal(noDup.templatePrompt, "/PLAN 分析 [文件]");

  // 5. 所有推荐色都在 WORKFLOW_COLOR_CATALOG 内且严禁洋红，且图标直接对齐斜杠真实图标
  const expectedIcons = {
    btw: "slash:chat_add_on",
    plan: "slash:ballot",
    "grill-me": "slash:forum",
    goal: "slash:timer",
    boost: "slash:bolt",
    compact: "slash:collapse_all",
    schedule: "slash:schedule",
    automation: "slash:schedule",
    browser: "slash:language",
    learn: "slash:lightbulb_2",
    swarm: "slash:swarm_bee",
    teamwork: "slash:graph_2",
    other: "slash:code",
  };
  for (const [name, wantIcon] of Object.entries(expectedIcons)) {
    const style = sandbox.recommendedWorkflowStyleForSlash({ name, kind: "system" });
    assert.equal(style.icon, wantIcon, `unexpected icon for ${name}`);
    assert.ok(validColors.has(style.color), `invalid color ${style.color} for ${name}`);
    assert.notEqual(style.color, "purple");
  }
  const skillStyle = sandbox.recommendedWorkflowStyleForSlash({ name: "ppt-master", kind: "skill" });
  assert.equal(skillStyle.icon, "slash:code_blocks");
  assert.equal(skillStyle.color, "teal");
});

test("applyWorkflowTemplate mounts leading slashes idempotently and preserves existing composer text", () => {
  const { sandbox, elements, getUpdateChatControlsCalls } = loadWorkflowAndSlashSandbox();
  sandbox.slashState.commands = [
    { name: "btw", title: "旁路提问", kind: "system", icon: "chat_add_on" },
    { name: "plan", title: "计划", kind: "system", icon: "checklist" },
    { name: "boost", title: "增强", kind: "system", icon: "bolt" },
    { name: "workflow", title: "Workflow", kind: "system", definitionPath: "" },
  ];

  // 先打问题，再上滑选中 /btw 模板：正文完整保留，挂载 /btw 胶囊
  elements["chat-input"].value = "帮我顺便查一下这个超时原因";
  sandbox.applyWorkflowTemplate("/btw");
  assert.equal(elements["chat-input"].value, "帮我顺便查一下这个超时原因");
  assert.deepEqual(Array.from(sandbox.slashState.selected, (c) => c.name), ["btw"]);
  assert.equal(elements["slash-chip"].classList.contains("hidden"), false);
  assert.ok(getUpdateChatControlsCalls() > 0);

  // 再次应用 /btw 幂等不反选取消
  sandbox.applyWorkflowTemplate("/btw");
  assert.deepEqual(Array.from(sandbox.slashState.selected, (c) => c.name), ["btw"]);

  // 应用带剩余提示词和占位符的 /plan 模板：替换 /btw 为 /plan，追加正文并选中 [模块]
  sandbox.applyWorkflowTemplate("/plan 审查 [模块]");
  assert.deepEqual(Array.from(sandbox.slashState.selected, (c) => c.name), ["plan"]);
  assert.equal(elements["chat-input"].value, "帮我顺便查一下这个超时原因\n审查 [模块]");
  assert.deepEqual(Array.from(elements["chat-input"].selectionRange), [
    "帮我顺便查一下这个超时原因\n审查 ".length,
    "帮我顺便查一下这个超时原因\n审查 [模块]".length,
  ]);

  // 内置 /workflow 模板退回纯文本追加，不影响已挂斜杠
  elements["chat-input"].value = "";
  sandbox.clearSelectedSlash();
  sandbox.applyWorkflowTemplate("/workflow 请使用 run_workflow 审计 [路径]");
  assert.deepEqual(Array.from(sandbox.slashState.selected), []);
  assert.equal(elements["chat-input"].value, "/workflow 请使用 run_workflow 审计 [路径]");
});

test("actions.js sendMessage handles mounted /btw chip, newline /btw, empty-session guard, and failure rollback", async () => {
  // 1. 挂载 /btw 胶囊 + 先打的问题 -> 直接发起旁路并清空输入与胶囊
  {
    const env = loadActionsSendBtwSandbox({
      activeCascadeId: "conv-parent-1",
      selectedSlashes: [{ name: "btw", title: "旁路提问", kind: "system" }],
      startBtwResult: true,
    });
    env.inputEl.value = "这个接口会阻塞吗？";
    await env.sandbox.sendMessage();
    assert.equal(env.startCalls.length, 1);
    assert.equal(env.startCalls[0].parentCascadeId, "conv-parent-1");
    assert.equal(env.startCalls[0].question, "这个接口会阻塞吗？");
    assert.equal(env.inputEl.value, "");
    assert.equal(env.getClearedCount(), 1);
    assert.deepEqual(env.getSelected(), []);
  }

  // 2. 失败时回滚正文与 /btw 胶囊
  {
    const env = loadActionsSendBtwSandbox({
      activeCascadeId: "conv-parent-2",
      selectedSlashes: [{ name: "btw", title: "旁路提问", kind: "system" }],
      startBtwResult: false,
    });
    env.inputEl.value = "失败回滚测试";
    await env.sandbox.sendMessage();
    assert.equal(env.startCalls.length, 1);
    assert.equal(env.inputEl.value, "失败回滚测试");
    assert.deepEqual(Array.from(env.getSelected(), (c) => c.name), ["btw"]);
    assert.deepEqual(env.restoredHistory.map((arr) => Array.from(arr)), [["btw"]]);
  }

  // 3. 挂载 /btw 胶囊但正文为空 -> 打开旁路弹窗并清胶囊
  {
    const env = loadActionsSendBtwSandbox({
      activeCascadeId: "conv-parent-3",
      selectedSlashes: [{ name: "btw", title: "旁路提问", kind: "system" }],
    });
    env.inputEl.value = "   ";
    await env.sandbox.sendMessage();
    assert.equal(env.startCalls.length, 0);
    assert.equal(env.openModalCalls.length, 1);
    assert.equal(env.openModalCalls[0].parentCascadeId, "conv-parent-3");
    assert.deepEqual(env.getSelected(), []);
  }

  // 4. 空白新会话（draft session，无 activeCascadeId）未发消息时，挂载 /btw 胶囊拦截并提示（沿用已本地化的 20 语文案）
  {
    const env = loadActionsSendBtwSandbox({
      activeCascadeId: "",
      activeDraftSession: { isPure: true },
      selectedSlashes: [{ name: "btw", title: "旁路提问", kind: "system" }],
    });
    env.inputEl.value = "空会话旁路";
    await env.sandbox.sendMessage();
    assert.equal(env.startCalls.length, 0);
    assert.equal(env.openModalCalls.length, 0);
    assert.deepEqual(env.toasts, ["请先进入一个会话后再使用 /btw"]);
    assert.equal(env.inputEl.value, "空会话旁路");
  }

  // 5. 手打 /btw 换行与大写 /BTW 同样识别
  {
    const env = loadActionsSendBtwSandbox({
      activeCascadeId: "conv-parent-5",
      selectedSlashes: [],
      startBtwResult: true,
    });
    env.inputEl.value = "/BTW\n这样行吗";
    await env.sandbox.sendMessage();
    assert.equal(env.startCalls.length, 1);
    assert.equal(env.startCalls[0].question, "这样行吗");
  }
});

test("iOS and Android wire parseTypedBtw, leading-slash workflow mounting, and editor quick-slash picker consistently", () => {
  const iosModels = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/Models/GatewayExtras.swift"), "utf8");
  const iosExtras = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/ViewModels/ChatViewModel+Extras.swift"), "utf8");
  const iosActions = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/Views/ChatView+Actions.swift"), "utf8");
  const iosSheet = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/Views/WorkflowTemplateSheet.swift"), "utf8");

  assert.ok(iosModels.includes("public static func parseTypedBtw("), "iOS must define parseTypedBtw");
  assert.ok(iosModels.includes("public static func extractLeadingSlashCommands("), "iOS must define extractLeadingSlashCommands");
  assert.ok(iosModels.includes("public static func applyQuickSlashToDraft("), "iOS must define applyQuickSlashToDraft");
  assert.ok(iosModels.includes("public static func slashWorkflowIconKey("), "iOS must define slashWorkflowIconKey");
  assert.ok(iosExtras.includes("mountSlashCommandsFromWorkflow("), "iOS must mount workflow leading slashes");
  assert.ok(iosActions.includes("SlashCommandFilter.parseTypedBtw("), "iOS send path must use parseTypedBtw");
  assert.ok(iosSheet.includes("WorkflowAllSlashPickerSheet"), "iOS WorkflowTemplateSheet must provide All-Slash search sheet");
  assert.ok(iosSheet.includes("SwarmPixelBeeSpriteView"), "iOS WorkflowVectorIconView must render swarm bee icon");
  assert.ok(iosSheet.includes("WorkflowScrollSwipeBridge"), "iOS WorkflowTemplateSheet must use a single UIScrollView-attached pan bridge");
  assert.ok(!iosSheet.includes("func gestureRecognizer(\n            _ gestureRecognizer: UIGestureRecognizer,\n            shouldBeRequiredToFailBy"), "iOS WorkflowTemplateSheet must never require UIScrollView pan to fail");
  assert.ok(!iosSheet.includes("UIGestureRecognizerRepresentable"), "iOS WorkflowTemplateSheet must not attach per-row UIGestureRecognizerRepresentable inside ScrollView");

  const andModels = fs.readFileSync(
    path.join(repoRoot, "android/app/src/main/java/com/antigravity/mobile/data/model/GatewayExtras.kt"),
    "utf8"
  );
  const andExtras = fs.readFileSync(
    path.join(repoRoot, "android/app/src/main/java/com/antigravity/mobile/ui/viewmodel/ChatViewModelExtras.kt"),
    "utf8"
  );
  const andScreen = readBundledAsset(path.join(repoRoot, "android/app/src/main/java/com/antigravity/mobile/ui/screen/ChatScreen.kt"));
  const andSheet = fs.readFileSync(
    path.join(repoRoot, "android/app/src/main/java/com/antigravity/mobile/ui/components/WorkflowTemplateSheet.kt"),
    "utf8"
  );

  assert.ok(andModels.includes("fun parseTypedBtw("), "Android must define parseTypedBtw");
  assert.ok(andModels.includes("fun extractLeadingSlashCommands("), "Android must define extractLeadingSlashCommands");
  assert.ok(andModels.includes("fun applyQuickSlashToDraft("), "Android must define applyQuickSlashToDraft");
  assert.ok(andModels.includes("fun slashWorkflowIconKey("), "Android must define slashWorkflowIconKey");
  assert.ok(andExtras.includes("mountSlashCommandsFromWorkflow("), "Android must mount workflow leading slashes");
  const parseMatches = andScreen.match(/SlashCommandFilter\.parseTypedBtw\(/g) || [];
  assert.ok(parseMatches.length >= 2, "Android main and expanded composer send paths must both use parseTypedBtw");
  assert.ok(andSheet.includes("WorkflowAllSlashPickerSheet"), "Android WorkflowTemplateSheet must provide All-Slash search sheet");
  assert.ok(andSheet.includes("SlashCommandIcon("), "Android WorkflowVectorIcon must delegate slash:* icons to SlashCommandIcon");
});
