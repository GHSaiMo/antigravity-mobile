import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { readBundledAsset } from "./test_asset_loader.mjs";

const webDir = path.dirname(new URL(import.meta.url).pathname);

test("Web send transition CSS uses compositor-only @starting-style, linear() spring fallback, separate opacity easing, and reduced-motion override", () => {
  const tokensCss = fs.readFileSync(path.join(webDir, "css", "01-tokens-and-list.css"), "utf8");
  const composerCss = fs.readFileSync(path.join(webDir, "css", "02-embed-and-composer.css"), "utf8");

  assert.match(tokensCss, /\.message-row\.user\.message-send-entering\s+\.bubble-col\s*\{/);
  assert.match(tokensCss, /transform-origin:\s*right bottom;/);
  assert.match(tokensCss, /transition-property:\s*opacity,\s*translate,\s*scale;/);
  assert.match(tokensCss, /transition-timing-function:\s*ease-out,\s*cubic-bezier\(0\.22,\s*1,\s*0\.36,\s*1\),\s*cubic-bezier\(0\.22,\s*1,\s*0\.36,\s*1\);/);
  assert.match(tokensCss, /transition-timing-function:\s*ease-out,\s*var\(--mgy-send-spring\),\s*var\(--mgy-send-spring\);/);
  assert.match(tokensCss, /--mgy-send-spring:\s*linear\(/);
  assert.match(tokensCss, /@starting-style\s*\{\s*\.message-row\.user\.message-send-entering\s+\.bubble-col\s*\{[\s\S]*opacity:\s*0;[\s\S]*translate:\s*0 20px;[\s\S]*scale:\s*0\.94;/);
  assert.match(tokensCss, /@media\s*\(prefers-reduced-motion:\s*reduce\)\s*\{[\s\S]*\.message-row\.user\.message-send-entering\s+\.bubble-col\s*\{[\s\S]*translate:\s*none;[\s\S]*scale:\s*none;[\s\S]*transition-property:\s*opacity;/);

  assert.match(composerCss, /\.textfield-wrapper\s+textarea\.is-collapsing\s*\{\s*overflow-y:\s*hidden;\s*\}/);
  assert.match(composerCss, /@media\s*\(prefers-reduced-motion:\s*no-preference\)\s*\{\s*\.textfield-wrapper\s+textarea\.is-collapsing\s*\{\s*transition:\s*height 0\.15s ease-out;\s*\}\s*\}/);
});

test("Web optimistic send and queue dispatch arm .message-send-entering and confirmation skips duplicate fadeIn", () => {
  const actionsSrc = readBundledAsset("js/actions.js");
  const chatSrc = readBundledAsset("js/chat.js");

  assert.match(actionsSrc, /class="message-row user message-send-entering"/);
  assert.match(actionsSrc, /armUserSendEntranceElement\(document\.getElementById\(tempId\)\)/);
  assert.match(actionsSrc, /markNewlyCreatedCascadeForSendAnim\(newCascadeId\)/);

  const queueMatches = chatSrc.match(/class="message-row user message-send-entering"/g) || [];
  assert.ok(queueMatches.length >= 2, "Expected both single-item and merged queue dispatches to use message-send-entering");
  assert.match(chatSrc, /let promotedFromOptimisticItemId = null;/);
  assert.match(chatSrc, /promotedFromOptimisticItemId = items\[idx\]\.id;/);
  assert.match(chatSrc, /const isOptimisticPromotion = \(promotedFromOptimisticItemId && item\.id === promotedFromOptimisticItemId\)/);
  assert.match(chatSrc, /newEl\.className = \(skipEntranceAnim \|\| isOptimisticPromotion\) \? rowClass : \(rowClass \+ " message-entering"\);/);
});

test("clearAndCollapseComposerInput, armUserSendEntranceElement, and newlyCreatedCascadeSendAnim behave safely across reduced-motion and rapid re-typing", async () => {
  const actionsRaw = fs.readFileSync(path.join(webDir, "js", "actions", "01-send-and-task-controls.js"), "utf8");
  const startIdx = actionsRaw.indexOf("function prefersReducedMotionWeb()");
  const endIdx = actionsRaw.indexOf("async function sendMessage(");
  assert.ok(startIdx >= 0 && endIdx > startIdx, "Helper block not found in 01-send-and-task-controls.js");
  const helperCode = actionsRaw.slice(startIdx, endIdx);

  let reducedMotion = false;
  const rafQueue = [];
  const sandbox = {
    window: {
      matchMedia: () => ({ matches: reducedMotion }),
    },
    Date,
    Map,
    Promise,
    setTimeout,
    clearTimeout,
    requestAnimationFrame: (cb) => { rafQueue.push(cb); return rafQueue.length; },
  };
  vm.createContext(sandbox);
  vm.runInContext(helperCode, sandbox);

  // 1. Newly-created cascade marker is one-shot
  sandbox.markNewlyCreatedCascadeForSendAnim("cid-new-1");
  assert.equal(sandbox.consumeNewlyCreatedCascadeForSendAnim("cid-new-1"), true);
  assert.equal(sandbox.consumeNewlyCreatedCascadeForSendAnim("cid-new-1"), false);

  // 2. Multiline composer collapses smoothly and cancels cleanly if user starts typing again
  function makeMockInput(initialHeight, singleLineHeight) {
    const classes = new Set();
    const listeners = new Map();
    const el = {
      value: "line1\nline2\nline3",
      style: { height: `${initialHeight}px` },
      classList: {
        add: (c) => classes.add(c),
        remove: (c) => classes.delete(c),
        contains: (c) => classes.has(c),
      },
      addEventListener: (ev, fn) => {
        if (!listeners.has(ev)) listeners.set(ev, new Set());
        listeners.get(ev).add(fn);
      },
      removeEventListener: (ev, fn) => {
        listeners.get(ev)?.delete(fn);
      },
      emit: (ev, payload) => {
        for (const fn of Array.from(listeners.get(ev) || [])) fn(payload);
      },
      get offsetHeight() {
        if (this.style.height === "auto") return this.value ? initialHeight : singleLineHeight;
        return parseInt(this.style.height, 10) || singleLineHeight;
      },
    };
    return el;
  }

  const input1 = makeMockInput(96, 24);
  sandbox.clearAndCollapseComposerInput(input1);
  assert.equal(input1.value, "");
  assert.equal(input1.classList.contains("is-collapsing"), true);
  assert.equal(input1.style.height, "24px");
  input1.value = "x";
  input1.emit("input");
  assert.equal(input1.classList.contains("is-collapsing"), false);

  // 3. Reduced motion skips height transition immediately
  reducedMotion = true;
  const input2 = makeMockInput(96, 24);
  sandbox.clearAndCollapseComposerInput(input2);
  assert.equal(input2.value, "");
  assert.equal(input2.classList.contains("is-collapsing"), false);
  assert.equal(input2.style.height, "auto");

  // 4. armUserSendEntranceElement removes class cleanly when animations finish or none run
  const rowClasses = new Set(["message-row", "user", "message-send-entering"]);
  const mockBubble = { getAnimations: () => [] };
  const mockRow = {
    classList: {
      add: (c) => rowClasses.add(c),
      remove: (c) => rowClasses.delete(c),
      contains: (c) => rowClasses.has(c),
    },
    querySelector: (sel) => (sel === ".bubble-col" ? mockBubble : null),
  };
  sandbox.armUserSendEntranceElement(mockRow);
  assert.equal(rowClasses.has("message-send-entering"), true);
  while (rafQueue.length) rafQueue.shift()();
  assert.equal(rowClasses.has("message-send-entering"), false);
});
