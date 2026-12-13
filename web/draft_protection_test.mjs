import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import crypto from "node:crypto";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "..");

function goHashDraftText(text) {
  return crypto.createHash("sha256").update(String(text), "utf8").digest("hex").slice(0, 32);
}

function loadDraftsSyncSandbox({ fetchHandler } = {}) {
  const src = fs.readFileSync(path.join(__dirname, "js/shared/drafts_sync.js"), "utf8");
  const localMap = new Map();
  const sessionMap = new Map();
  const scheduled = [];
  const fetchCalls = [];

  const storage = (m) => ({
    getItem: (k) => (m.has(k) ? m.get(k) : null),
    setItem: (k, v) => m.set(k, String(v)),
    removeItem: (k) => m.delete(k),
  });

  const ctx = {
    console,
    Date,
    Math,
    Number,
    String,
    Boolean,
    Array,
    Object,
    Set,
    Map,
    JSON,
    Uint8Array,
    Uint32Array,
    DataView,
    TextEncoder,
    URLSearchParams,
    encodeURIComponent,
    localStorage: storage(localMap),
    sessionStorage: storage(sessionMap),
    setTimeout: (fn, ms) => {
      const id = scheduled.length + 1;
      scheduled.push({ id, fn, ms, cleared: false });
      return id;
    },
    clearTimeout: (id) => {
      const item = scheduled.find((s) => s.id === id);
      if (item) item.cleared = true;
    },
    document: {
      readyState: "complete",
      visibilityState: "visible",
      addEventListener: () => {},
    },
    window: null,
  };
  ctx.window = ctx;
  ctx.crypto = crypto.webcrypto;
  ctx.addEventListener = () => {};
  ctx.fetch = async (url, init = {}) => {
    fetchCalls.push({ url, init, body: init.body ? JSON.parse(init.body) : null });
    if (fetchHandler) {
      return await fetchHandler(url, init, fetchCalls);
    }
    return {
      ok: true,
      status: 200,
      json: async () => ({ globalRev: 1, drafts: {}, cloudDraftSend: true, btwMediaAttachmentIds: true }),
    };
  };

  vm.runInNewContext(src, ctx, { filename: "drafts_sync.js" });
  return {
    api: ctx.window.MgyDraftsSync,
    fetchCalls,
    scheduled,
    flushZeroTimers: async () => {
      for (const item of [...scheduled]) {
        if (!item.cleared && item.ms === 0) {
          item.cleared = true;
          await item.fn();
        }
      }
    },
  };
}

test("actions.js captures cloudDraftDesc BEFORE markSentLocal and never bypasses 409 draft_in_flight", async () => {
  const src = fs.readFileSync(path.join(__dirname, "js/actions.js"), "utf8");
  assert.ok(!src.includes("X-Mgy-Async-Media-Send"), "Block ③ async media header must not be present");

  const idxDesc = src.indexOf("const cloudDraftDesc =");
  const idxMarkSent = src.indexOf("window.MgyDraftsSync.markSentLocal(targetConvScope");
  assert.ok(idxDesc > 0 && idxMarkSent > 0, "expected cloudDraftDesc and markSentLocal in sendMessage");
  assert.ok(idxDesc < idxMarkSent, "cloudDraftDesc must be captured BEFORE markSentLocal clears the draft");

  // Extract sendUserCascadeMessageWithCloudFallback and run behavioral checks.
  const start = src.indexOf("async function sendUserCascadeMessageWithCloudFallback");
  const end = src.indexOf("\nfunction collectDescriptorsFromMediaLists", start);
  assert.ok(start > 0 && end > start, "expected sendUserCascadeMessageWithCloudFallback function boundaries");
  const fnCode = src.slice(start, end);

  const runCase = async (firstErr) => {
    const calls = [];
    const ctx = {
      rpc: async (method, payload) => {
        calls.push({ method, payload });
        if (calls.length === 1 && firstErr) throw firstErr;
        return { ok: true };
      },
    };
    vm.runInNewContext(fnCode, ctx, { filename: "actions_cloud_fallback.js" });
    try {
      await ctx.sendUserCascadeMessageWithCloudFallback(
        { cascadeId: "c1", items: [{ text: "hello" }] },
        { scopeKey: "conv:c1", rev: 3 }
      );
      return { calls, err: null };
    } catch (err) {
      return { calls, err };
    }
  };

  // 409 draft_stale falls back transparently to full payload.
  const staleRes = await runCase(Object.assign(new Error("draft_stale"), { status: 409, mgyError: "draft_stale" }));
  assert.equal(staleRes.err, null);
  assert.equal(staleRes.calls.length, 2);
  assert.equal(staleRes.calls[0].payload.useCloudDraft, true);
  assert.equal(staleRes.calls[1].payload.useCloudDraft, undefined);

  // 409 draft_in_flight MUST throw without bypassing into a duplicate full-payload send.
  const inFlightRes = await runCase(Object.assign(new Error("draft_in_flight"), { status: 409, mgyError: "draft_in_flight" }));
  assert.ok(inFlightRes.err, "409 draft_in_flight must propagate error");
  assert.equal(inFlightRes.calls.length, 1, "409 draft_in_flight must NOT fall back to full payload");
});

test("drafts_sync.js clears clean synced draft on cross-device sent tombstone (zero resurrection)", async () => {
  const { api, fetchCalls, flushZeroTimers } = loadDraftsSyncSandbox({
    fetchHandler: async (url, init) => {
      if (init.method === "PUT") {
        const body = JSON.parse(init.body);
        return {
          ok: true,
          status: 200,
          json: async () => ({
            status: "ok",
            cloudDraftSend: true,
            btwMediaAttachmentIds: true,
            draft: {
              scopeKey: body.scopeKey,
              rev: 1,
              globalRev: 1,
              text: body.text,
              attachments: [],
              updatedAtMs: Date.now(),
              updatedByDeviceId: body.deviceId,
              deleted: false,
            },
          }),
        };
      }
      return { ok: true, status: 200, json: async () => ({ globalRev: 1, drafts: {} }) };
    },
  });

  assert.equal(typeof api.pullNow, "function", "pullNow must be exported");

  let composerText = "sync me across devices";
  api.setActiveComposerProvider(() => ({
    scopeKey: "conv:c-clean",
    focused: true,
    text: composerText,
  }));

  // Cleanly sync draft at rev=1
  api.updateDraft("conv:c-clean", { text: composerText }, { immediate: true });
  await new Promise((r) => setTimeout(r, 10));
  assert.equal(api.getDraft("conv:c-clean")?.rev, 1);
  assert.equal(api.getDraft("conv:c-clean")?.dirty, false);

  const putsBefore = fetchCalls.filter((c) => c.init.method === "PUT").length;

  // Another device sends the exact synced draft -> WS sent tombstone arrives while composer is focused but CLEAN!
  api.handleWSEvent({
    scopeKey: "conv:c-clean",
    rev: 2,
    globalRev: 2,
    deleted: true,
    deletedReason: "sent",
    updatedByDeviceId: "gateway",
    sentTextHash: goHashDraftText("sync me across devices"),
    sentAttachmentIds: [],
  });
  await flushZeroTimers();

  assert.equal(api.getDraft("conv:c-clean"), null, "clean synced draft must be cleared immediately");
  const putsAfter = fetchCalls.filter((c) => c.init.method === "PUT").length;
  assert.equal(putsAfter, putsBefore, "clean synced draft must NEVER trigger a force re-push resurrection");
});

test("drafts_sync.js protects focused dirty diverged draft (including 4-char shared prefix) and rebases cleanly", async () => {
  const { api, fetchCalls, flushZeroTimers } = loadDraftsSyncSandbox({
    fetchHandler: async (url, init) => {
      if (init.method === "PUT") {
        const body = JSON.parse(init.body);
        return {
          ok: true,
          status: 200,
          json: async () => ({
            status: "ok",
            cloudDraftSend: true,
            btwMediaAttachmentIds: true,
            draft: {
              scopeKey: body.scopeKey,
              rev: body.baseRev + 1,
              globalRev: body.baseRev + 1,
              text: body.text,
              attachments: [],
              updatedAtMs: Date.now(),
              updatedByDeviceId: body.deviceId,
              deleted: false,
            },
          }),
        };
      }
      return { ok: true, status: 200, json: async () => ({ globalRev: 1, drafts: {} }) };
    },
  });

  // User is actively focused and typing "帮我看下B" (shares 4-char prefix with sent "帮我看下A")!
  const newDraftText = "帮我看下B";
  api.setActiveComposerProvider(() => ({
    scopeKey: "conv:c-active",
    focused: true,
    text: newDraftText,
  }));
  api.updateDraft("conv:c-active", { text: newDraftText }, { immediate: false });
  assert.equal(api.getDraft("conv:c-active")?.dirty, true);

  // Delayed WS sent tombstone for "帮我看下A" arrives at rev=5
  api.handleWSEvent({
    scopeKey: "conv:c-active",
    rev: 5,
    globalRev: 5,
    deleted: true,
    deletedReason: "sent",
    updatedByDeviceId: "gateway",
    sentTextHash: goHashDraftText("帮我看下A"),
    sentAttachmentIds: [],
  });

  assert.equal(api.getDraft("conv:c-active")?.text, newDraftText, "diverged active typing must NOT be wiped");
  assert.equal(api.getDraft("conv:c-active")?.rev, 5, "local entry must adopt tombstone rev=5 before rebase");

  await flushZeroTimers();
  const putCalls = fetchCalls.filter((c) => c.init.method === "PUT");
  assert.equal(putCalls.length, 1, "should rebase-push once with baseRev=5");
  assert.equal(putCalls[0].body.baseRev, 5);
  assert.equal(putCalls[0].body.force, false, "rebase onto tombstone rev must not use force:true");
  assert.equal(putCalls[0].body.text, newDraftText);
});

test("drafts_sync.js clears dirty draft when WS sent tombstone hash matches exact content", async () => {
  const { api, fetchCalls, flushZeroTimers } = loadDraftsSyncSandbox();
  const sameText = "exact same message";
  api.setActiveComposerProvider(() => ({
    scopeKey: "conv:c-same",
    focused: true,
    text: sameText,
  }));
  api.updateDraft("conv:c-same", { text: sameText }, { immediate: false });
  assert.equal(api.getDraft("conv:c-same")?.dirty, true);

  api.handleWSEvent({
    scopeKey: "conv:c-same",
    rev: 3,
    globalRev: 3,
    deleted: true,
    deletedReason: "sent",
    updatedByDeviceId: "gateway",
    sentTextHash: goHashDraftText(sameText),
    sentAttachmentIds: [],
  });
  await flushZeroTimers();

  assert.equal(api.getDraft("conv:c-same"), null, "dirty draft matching exact sentTextHash must be cleared");
  assert.equal(fetchCalls.filter((c) => c.init.method === "PUT").length, 0);
});

test("desktop_drafts_sync.js uses exact sentTextHash matching without 4-char prefix or Block ③ headers", () => {
  const src = fs.readFileSync(path.join(repoRoot, "internal/proxy/desktop_drafts_sync.js"), "utf8");
  assert.ok(src.includes("function matchesSentTombstone"), "expected matchesSentTombstone helper");
  assert.ok(src.includes("function shouldPreserveActivelyTypedDraftAgainstSent"), "expected active typing helper");
  assert.ok(src.includes("tombstone.sentTextHash"), "expected exact sentTextHash check");
  assert.ok(!src.includes("sentTextPreview"), "must not use plaintext sentTextPreview");
  assert.ok(!src.includes("X-Mgy-Async-Media-Send"), "must not contain Block ③ async media header");
});

test("v233.js insertBranchConclusionToParent preserves full long text (>1600 chars) and syncs roaming draft", async () => {
  const { api: draftsSync, fetchCalls, scheduled } = loadDraftsSyncSandbox({
    fetchHandler: async (url, init) => {
      if (init.method === "PUT") {
        const body = JSON.parse(init.body);
        return {
          ok: true,
          status: 200,
          json: async () => ({
            status: "ok",
            globalRev: 2,
            draft: {
              scopeKey: body.scopeKey,
              rev: 1,
              globalRev: 2,
              text: body.text,
              attachments: [],
              removedAttachmentIds: [],
              updatedAtMs: Date.now(),
              updatedByDeviceId: body.deviceId,
              deleted: false,
            },
          }),
        };
      }
      return { ok: true, status: 200, json: async () => ({ globalRev: 1, drafts: {} }) };
    },
  });

  const v233Src = fs.readFileSync(path.join(__dirname, "js/v233.js"), "utf8");
  const navigated = [];
  const v233Timers = [];
  let focusCount = 0;
  let expandSyncCount = 0;
  const fakeChatInput = {
    value: "",
    style: { height: "" },
    scrollHeight: 240,
    focus: () => { focusCount++; },
  };
  const DraftManager = {
    get: (cid) => {
      const d = draftsSync.getConversationDraft(cid);
      return d && typeof d.text === "string" ? d.text : "";
    },
    set: (cid, text, options = {}) => {
      draftsSync.updateText(draftsSync.scopeForConversation(cid), text, null, options);
    },
  };

  const ctx = {
    console,
    Date,
    Math,
    Number,
    String,
    Boolean,
    Array,
    Object,
    Set,
    Map,
    JSON,
    URL,
    URLSearchParams,
    encodeURIComponent,
    decodeURIComponent,
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    setTimeout: (fn, ms) => { v233Timers.push({ fn, ms }); return v233Timers.length; },
    clearTimeout: () => {},
    DraftManager,
    navigateTo: (hash) => { navigated.push(hash); },
    Phase3: { syncExpandInputButton: () => { expandSyncCount++; } },
    document: {
      readyState: "complete",
      documentElement: { setAttribute: () => {}, removeAttribute: () => {} },
      querySelector: () => null,
      querySelectorAll: () => [],
      getElementById: (id) => (id === "chat-input" ? fakeChatInput : null),
      addEventListener: () => {},
    },
    addEventListener: () => {},
    window: null,
  };
  ctx.window = ctx;
  ctx.MgyDraftsSync = draftsSync;
  vm.runInNewContext(v233Src, ctx, { filename: "web/js/v233.js#insert-long" });

  // 1. Long conclusion (> 1600 chars) into empty parent draft must NOT be truncated.
  const longConclusion = "旁路详细结论：" + "甲乙丙丁戊己庚辛壬癸".repeat(420) + "【末尾校验标记-END】";
  assert.ok(longConclusion.length > 4200, "test conclusion should exceed 1600 chars");
  ctx.window.V233.insertBranchConclusionToParent("parent-long-1", `  ${longConclusion}  `);

  assert.equal(DraftManager.get("parent-long-1"), longConclusion, "full conclusion beyond 1600 chars must be preserved");
  assert.deepEqual(navigated, ["#c=parent-long-1"]);

  // Fire focus/resize timer and verify composer height + expand button sync.
  for (const t of v233Timers) t.fn();
  assert.equal(focusCount, 1);
  assert.equal(fakeChatInput.style.height, "120px");
  assert.equal(expandSyncCount, 1);

  // 2. Appending a second long conclusion preserves existing draft + "\n\n" + second conclusion in full.
  const secondConclusion = "补充细节：" + "子丑寅卯辰巳午未申酉".repeat(250) + "【二段结尾】";
  ctx.window.V233.insertBranchConclusionToParent("parent-long-1", secondConclusion);
  const expectedMerged = `${longConclusion}\n\n${secondConclusion}`;
  assert.equal(DraftManager.get("parent-long-1"), expectedMerged);
  assert.ok(expectedMerged.length > 6700);

  // 3. Flush debounced remote push and verify PUT /gateway/drafts carries the full untruncated text.
  for (const item of [...scheduled]) {
    if (!item.cleared && item.ms === 800) {
      item.cleared = true;
      await item.fn();
    }
  }
  const putCalls = fetchCalls.filter((c) => c.init.method === "PUT");
  assert.equal(putCalls.length, 1);
  assert.equal(putCalls[0].body.scopeKey, "conv:parent-long-1");
  assert.equal(putCalls[0].body.text, expectedMerged);
});

test("drafts_sync.js handles long UTF-8 keepalive byte threshold, quota fallback, and >512KB local preservation", async () => {
  const src = fs.readFileSync(path.join(__dirname, "js/shared/drafts_sync.js"), "utf8");
  const localMap = new Map();
  let failPrimaryOnceWhenLegacyPresent = true;
  const fetchCalls = [];
  const storage = {
    getItem: (k) => (localMap.has(k) ? localMap.get(k) : null),
    setItem: (k, v) => {
      if (k === "mgy_roaming_drafts_v1" && failPrimaryOnceWhenLegacyPresent && localMap.has("agy_session_drafts")) {
        failPrimaryOnceWhenLegacyPresent = false;
        const err = new Error("QuotaExceededError");
        err.name = "QuotaExceededError";
        throw err;
      }
      localMap.set(k, String(v));
    },
    removeItem: (k) => localMap.delete(k),
  };
  localMap.set("agy_session_drafts", JSON.stringify({ old: "x".repeat(1000) }));

  const ctx = {
    console, Date, Math, Number, String, Boolean, Array, Object, Set, Map, JSON,
    Uint8Array, Uint32Array, DataView, TextEncoder, URLSearchParams, encodeURIComponent,
    localStorage: storage,
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    setTimeout: () => 1,
    clearTimeout: () => {},
    document: { readyState: "complete", visibilityState: "visible", addEventListener: () => {} },
    addEventListener: () => {},
    window: null,
  };
  ctx.window = ctx;
  ctx.crypto = crypto.webcrypto;
  ctx.fetch = async (url, init = {}) => {
    fetchCalls.push({ url, init, body: init.body ? JSON.parse(init.body) : null });
    return { ok: true, status: 200, json: async () => ({ status: "ok", globalRev: 1, draft: { scopeKey: "conv:cjk-long", rev: 1, globalRev: 1, text: JSON.parse(init.body).text, deleted: false } }) };
  };
  vm.runInNewContext(src, ctx, { filename: "drafts_sync.js#long-drafts" });
  const api = ctx.window.MgyDraftsSync;

  // 1. 24,000 CJK chars = 24,000 UTF-16 code units (< 58KB) BUT 72,000 UTF-8 bytes (> 58KB keepalive cap).
  const cjkLong = "中".repeat(24000);
  api.updateText("conv:cjk-long", cjkLong, null, { immediate: true, keepalive: true });
  await Promise.resolve();
  assert.equal(fetchCalls.length, 1);
  assert.equal(fetchCalls[0].init.keepalive, false, "keepalive must be disabled when UTF-8 bytes exceed 58KB");
  assert.equal(fetchCalls[0].body.text, cjkLong);
  // Quota fallback should have cleared legacy mirror and persisted canonical store cleanly.
  const persisted = JSON.parse(localMap.get("mgy_roaming_drafts_v1") || "{}");
  assert.equal(persisted.drafts?.["conv:cjk-long"]?.text, cjkLong);

  // 2. Oversized (> 512KB UTF-8) draft stays preserved locally & dirty without sending guaranteed-413 PUTs.
  const oversized = "汉".repeat(180000); // 540,000 UTF-8 bytes > 512 KB
  api.updateText("conv:oversized", oversized, null, { immediate: true });
  await Promise.resolve();
  assert.equal(fetchCalls.length, 1, "oversized >512KB draft must not trigger futile PUT /gateway/drafts");
  assert.equal(api.getDraft("conv:oversized")?.text, oversized);
  assert.equal(api.getDraft("conv:oversized")?.dirty, true);
});

test("iOS, Android, and Web side-branch insert paths remove 1600-char cap and sync roaming drafts safely", () => {
  const iosPhase3 = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/ViewModels/ChatViewModel+Phase3.swift"), "utf8");
  const iosSync = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/Services/RoamingDraftSyncManager.swift"), "utf8");
  const androidPhase3 = fs.readFileSync(path.join(repoRoot, "android/app/src/main/java/com/antigravity/mobile/ui/viewmodel/ChatViewModelPhase3.kt"), "utf8");
  const androidSync = fs.readFileSync(path.join(repoRoot, "android/app/src/main/java/com/antigravity/mobile/data/service/DraftSyncManager.kt"), "utf8");
  const webV233 = fs.readFileSync(path.join(repoRoot, "web/js/v233.js"), "utf8");

  assert.ok(!iosPhase3.includes("prefix(1600)"), "iOS insertConclusionIntoParent must not truncate at 1600");
  assert.ok(iosPhase3.includes("RoamingDraftSyncManager.shared.noteLocalTextChanged(localKey: parentId, text: merged)"), "iOS insertConclusionIntoParent must notify RoamingDraftSyncManager");
  assert.ok(iosSync.includes("maxRoamingDraftTextBytes"), "iOS RoamingDraftSyncManager must guard >512KB UTF-8 puts");

  assert.ok(!androidPhase3.includes("take(1600)"), "Android insertConclusionIntoParent must not truncate at 1600");
  assert.ok(androidPhase3.includes("draftSyncManager?.onLocalTextEdited(parentId)"), "Android insertConclusionIntoParent must notify DraftSyncManager");
  assert.ok(androidSync.includes("isWithinRoamingDraftTextLimit"), "Android DraftSyncManager must guard >512KB UTF-8 puts");

  assert.ok(!webV233.includes("slice(0, 1600)"), "Web insertBranchConclusionToParent must not truncate at 1600");
});
