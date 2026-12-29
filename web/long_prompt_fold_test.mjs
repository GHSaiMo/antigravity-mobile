import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";
import { readBundledAsset } from "./test_asset_loader.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const chatJsSource = readBundledAsset("js/chat.js");
const msgmenuSource = fs.readFileSync(path.join(__dirname, "js/msgmenu.js"), "utf8");
const styleCssSource = readBundledAsset("style.css");

function loadChatSandbox() {
  const sandbox = {
    console,
    Date,
    Math,
    RegExp,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Promise,
    JSON,
    encodeURIComponent,
    decodeURIComponent,
    setTimeout,
    clearTimeout,
    t: (s) => s,
    escapeHtml: (s) =>
      String(s ?? "")
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;"),
    setMessageRawMarkdown: () => {},
    buildMessageActionsHtml: () => '<div class="msg-actions" data-msg-kind="user"></div>',
    buildUserDeliveryStatusHtml: () => "",
    buildMessageTimeRailHtml: () => "",
    document: {
      getElementById: () => null,
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener: () => {},
    },
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(chatJsSource, sandbox, { filename: "web/js/chat.js" });
  return sandbox;
}

test("analyzeLongUserPromptWeb matches iOS/Android thresholds and formatting", () => {
  const ctx = loadChatSandbox();
  const analyze = ctx.analyzeLongUserPromptWeb;
  assert.equal(typeof analyze, "function");

  assert.equal(analyze("   \n  ").shouldCollapse, false);
  assert.equal(analyze("帮我看一下这个 PR 怎么改？").shouldCollapse, false);

  const eightLines = Array.from({ length: 8 }, (_, i) => `item ${i + 1}`).join("\n");
  const meta8 = analyze(eightLines);
  assert.equal(meta8.shouldCollapse, false);
  assert.equal(meta8.lineCount, 8);

  const nineLines = Array.from({ length: 9 }, (_, i) => `step ${i + 1}`).join("\n");
  const meta9 = analyze(nineLines);
  assert.equal(meta9.shouldCollapse, true);
  assert.equal(meta9.lineCount, 9);

  const wrappedCjk = "这是一段很长的中文需求描述文本".repeat(11);
  const metaCjk = analyze(wrappedCjk);
  assert.equal(metaCjk.shouldCollapse, true);
  assert.equal(metaCjk.lineCount, 1);
  assert.ok(metaCjk.estimatedVisualLines >= 9);

  const big = "# 🔍 **GitHub PR** `自动只读审阅指令`\n\n" + "fix(ios): prevent mid-batch KaTeX WebView resize clipping.\n".repeat(30);
  const metaBig = analyze(big);
  assert.equal(metaBig.shouldCollapse, true);
  assert.equal(metaBig.formattedCharCount, "1.8k");
  assert.equal(metaBig.stickyTitle, "🔍 GitHub PR 自动只读审阅指令");
});

test("generateItemHtml renders 6-line fold chrome only for long non-scheduled user prompts", () => {
  const ctx = loadChatSandbox();
  const shortHtml = ctx.generateItemHtml({ id: "u-short", type: "user", text: "你好，帮我看看日志" }, false, false);
  assert.equal(shortHtml.includes("long-prompt-bubble"), false);
  assert.equal(shortHtml.includes("toggle-long-prompt"), false);

  const longText = Array.from({ length: 14 }, (_, i) => `Line ${i + 1}: details about PR #199`).join("\n");
  const longHtml = ctx.generateItemHtml({ id: "u-long", type: "user", text: longText }, false, false);
  assert.equal(longHtml.includes('class="bubble long-prompt-bubble"'), true);
  assert.equal(longHtml.includes('data-action="toggle-long-prompt"'), true);
  assert.equal(longHtml.includes("14 行 · "), true);
  assert.equal(longHtml.includes("展开全文"), true);

  // Scheduled tasks keep their dedicated compact bubble and must not double-wrap as long-prompt-bubble.
  const schedHtml = ctx.generateItemHtml(
    { id: "u-sched", type: "user", text: longText, isScheduledTask: true },
    false,
    false
  );
  assert.equal(schedHtml.includes("scheduled-task-bubble"), true);
  assert.equal(schedHtml.includes("long-prompt-bubble"), false);
});

test("msgmenu messageRowText prefers .user-message-text and never leaks fold footer chrome", () => {
  assert.match(
    msgmenuSource,
    /const userText = row\.querySelector\("\.user-message-text"\);/,
    "messageRowText must extract .user-message-text so copy/share/btw never include fold footer labels"
  );
  assert.match(
    msgmenuSource,
    /data-action="toggle-long-prompt"/,
    "msgmenu click handler must toggle long-prompt-bubble expansion"
  );
  assert.match(
    msgmenuSource,
    /if\s*\(bubble\.classList\.contains\("long-prompt-bubble"\)\)\s*\{[\s\S]*toggleLongPromptBubble\(bubble\)/,
    "clicking the long-prompt bubble body or blank area must toggle collapse/expand"
  );
});

test("style.css defines long-prompt-bubble 6-line fade and top-sticky expanded collapse bar", () => {
  assert.match(styleCssSource, /\.message-row\.user \.bubble\.long-prompt-bubble\s*\{/);
  assert.match(styleCssSource, /\.long-prompt-fade\s*\{/);
  assert.match(styleCssSource, /\.long-prompt-bubble\.expanded \.long-prompt-footer\s*\{[\s\S]*position:\s*sticky;[\s\S]*top:\s*0;/);
});
