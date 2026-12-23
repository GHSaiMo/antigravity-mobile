import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { fileURLToPath } from "node:url";
import { readBundledAsset } from "./test_asset_loader.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "..");

test("Web updatePendingInteraction renders card even when isRunning is false (WAITING_FOR_USER / non-RUNNING)", () => {
  const src = fs.readFileSync(path.join(repoRoot, "web/js/chat/01-stream-and-interactions.js"), "utf8");
  const start = src.indexOf("// --- Floating Interaction Card Management ---");
  const end = src.indexOf("let singleMultiSelections = [];");
  assert.ok(start >= 0 && end > start, "could not locate updatePendingInteraction slice");

  let renderedCount = 0;
  let hidden = true;
  const fakeContainer = {
    innerHTML: "",
    firstElementChild: null,
    classList: {
      add(c) { if (c === "hidden") hidden = true; },
      remove(c) { if (c === "hidden") hidden = false; },
      contains(c) { return c === "hidden" ? hidden : false; },
    },
  };

  const sandbox = {
    document: {
      getElementById(id) {
        return id === "interaction-card-container" ? fakeContainer : null;
      },
    },
    window: { Phase3: { closeExpandedComposer() {}, renderSuggestedResponses() {} } },
    singleMultiSelections: [],
    singleWriteInActive: false,
    singleWriteInText: "",
    multiQuestionSelections: {},
    multiQuestionMultiSelections: {},
    multiQuestionWriteInActives: {},
    multiQuestionWriteIns: {},
    renderInteractionCard() {
      renderedCount++;
      hidden = false;
      fakeContainer.firstElementChild = {};
    },
  };
  vm.createContext(sandbox);
  vm.runInContext(src.slice(start, end), sandbox);

  // 1. Interaction arrives while status is WAITING_FOR_USER (isRunning = false) -> MUST render.
  sandbox.updatePendingInteraction({
    type: "permission",
    trajectoryId: "traj-sub-1",
    sourceCascadeId: "cid-sub-1",
    stepIndex: 2,
    title: "Allow executing this command?",
    options: [
      { id: "1", text: "Yes, allow this time", scope: 1 },
      { id: "2", text: "No", isDeny: true },
    ],
  }, false);
  assert.equal(renderedCount, 1, "card should render when isRunning is false");
  assert.equal(hidden, false, "container should not stay hidden");

  // 2. Empty options without write-in / questions -> safely hidden.
  sandbox.updatePendingInteraction({ type: "", stepIndex: 3, options: [] }, true);
  assert.equal(hidden, true, "zero-option shell should remain hidden");

  // 3. Clearing interaction -> hidden.
  sandbox.updatePendingInteraction(null, false);
  assert.equal(hidden, true);
});

test("Web and iOS decouple pendingInteraction from isRunning and recognize CASCADE_RUN_STATUS_BUSY", () => {
  const webChat = readBundledAsset(path.join(repoRoot, "web/js/chat.js"));
  const webCore = fs.readFileSync(path.join(repoRoot, "web/js/core.js"), "utf8");
  assert.match(webCore, /CASCADE_RUN_STATUS_BUSY/);
  assert.match(webChat, /CASCADE_RUN_STATUS_BUSY/);
  assert.match(webChat, /sourceCascadeId/);
  assert.doesNotMatch(webChat, /if\s*\(\s*!isRunning\s*\|\|\s*!interaction\s*\|\|\s*!hasOptionsOrQuestions\s*\)/);

  const iosLoading = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/ViewModels/ChatViewModel+Loading.swift"), "utf8");
  const iosStream = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/ViewModels/ChatViewModel+Stream.swift"), "utf8");
  assert.match(iosStream, /CASCADE_RUN_STATUS_BUSY/);
  assert.doesNotMatch(iosLoading, /if\s+self\.isRunning\s*&&\s*!self\.interactionDismissed/);
  assert.doesNotMatch(iosStream, /if\s+self\.isRunning\s*&&\s*!self\.interactionDismissed/);
  assert.match(iosLoading, /if\s+!self\.interactionDismissed\s*&&\s*!isTrajectoryError/);
  assert.match(iosStream, /if\s+!self\.interactionDismissed\s*&&\s*!isStreamError/);
});
