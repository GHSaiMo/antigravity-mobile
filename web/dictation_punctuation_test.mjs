import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";

const repoRoot = path.resolve(path.dirname(new URL(import.meta.url).pathname), "..");

function loadDictationHelpers() {
  const src = fs.readFileSync(path.join(repoRoot, "web/js/phase3/03-suggestions-dictation-fork.js"), "utf8");
  const startIdx = src.indexOf("_isDictationTrailingPunctuationEnabled()");
  const endIdx = src.indexOf("_resampleTo16kInt16(");
  assert.ok(startIdx > 0 && endIdx > startIdx, "failed to locate dictation helper block");
  const snippet = `({ ${src.slice(startIdx, endIdx)} })`;
  const ctx = {
    window: {
      AIAssist: {
        _keep: false,
        isDictationTrailingPunctuationEnabled() {
          return this._keep;
        },
      },
    },
  };
  const helpers = vm.runInNewContext(snippet, ctx);
  return { helpers, ctx };
}

test("Web dictation trailing punctuation stripping & continuation auto-punctuation", () => {
  const { helpers, ctx } = loadDictationHelpers();

  // 1. Default strips trailing punctuation, keeps internal punctuation & ellipses.
  assert.deepEqual({ ...helpers._stripDictationTrailingPunctuation("帮我看一下，顺便修好。") }, {
    body: "帮我看一下，顺便修好",
    stripped: "。",
  });
  assert.deepEqual({ ...helpers._stripDictationTrailingPunctuation("为什么这样？") }, {
    body: "为什么这样",
    stripped: "？",
  });
  assert.deepEqual({ ...helpers._stripDictationTrailingPunctuation("等等...") }, {
    body: "等等...",
    stripped: "",
  });
  assert.deepEqual({ ...helpers._stripDictationTrailingPunctuation("看看 main.go.") }, {
    body: "看看 main.go",
    stripped: ".",
  });

  // 2. Continuing speech on unpunctuated draft automatically inserts punctuation.
  assert.equal(helpers._joinDictationText("帮我检查日志", "顺便重启一下"), "帮我检查日志。顺便重启一下");
  assert.equal(helpers._joinDictationText("看看 MGY", "为什么末尾有标点"), "看看 MGY。为什么末尾有标点");
  assert.equal(helpers._joinDictationText("Check logs", "restart gateway"), "Check logs. restart gateway");

  // 3. Restores exact stripped `?` from previous turn when continuing speech.
  assert.equal(helpers._joinDictationText("这个怎么改", "顺便测一下", "？"), "这个怎么改？顺便测一下");
  assert.equal(helpers._joinDictationText("How is it", "let me know", "?"), "How is it? let me know");

  // 4. Does not duplicate existing punctuation or break slash commands / newlines / incoming leading comma.
  assert.equal(helpers._joinDictationText("先检查配置。", "再重启"), "先检查配置。再重启");
  assert.equal(helpers._joinDictationText("先检查配置", "，再重启"), "先检查配置，再重启");
  assert.equal(helpers._joinDictationText("/plan", "帮我重构模块"), "/plan 帮我重构模块");
  assert.equal(helpers._joinDictationText("第一行\n", "第二行"), "第一行\n第二行");

  // 5. Output formatter respects toggle & updates cross-session memory.
  ctx.window.AIAssist._keep = false;
  assert.equal(helpers._formatDictationOutput("这样对吗？", false, true), "这样对吗");
  assert.equal(helpers._dictateLastStrippedDisplay, "这样对吗");
  assert.equal(helpers._dictateLastStrippedPunct, "？");

  ctx.window.AIAssist._keep = true;
  assert.equal(helpers._formatDictationOutput("这样对吗？", true, true), "这样对吗？");
  assert.equal(helpers._dictateLastStrippedDisplay, "");
  assert.equal(helpers._dictateLastStrippedPunct, "");
});

test("Web STT settings UI wires dictationTrailingPunctuation toggle", () => {
  const html = fs.readFileSync(path.join(repoRoot, "web/index.html"), "utf8");
  const init4 = fs.readFileSync(path.join(repoRoot, "web/js/init/04-ai-engine-and-rehydrate.js"), "utf8");
  const init5 = fs.readFileSync(path.join(repoRoot, "web/js/init/05-hooks-search-composer.js"), "utf8");
  assert.match(html, /id="settings-ai-stt-trailing-punctuation"/);
  assert.match(init4, /isDictationTrailingPunctuationEnabled/);
  assert.match(init5, /settings-ai-stt-trailing-punctuation/);
});

test("Web dictation late transcript never clobbers manual edit or switched conversation draft", async () => {
  const src = fs.readFileSync(path.join(repoRoot, "web/js/phase3/03-suggestions-dictation-fork.js"), "utf8");
  const startIdx = src.indexOf("_isDictationTrailingPunctuationEnabled()");
  const endIdx = src.indexOf("// --- 7. Fork & Narration ---");
  assert.ok(startIdx > 0 && endIdx > startIdx, "failed to locate dictation lifecycle block");

  async function runScenario(afterStop) {
    const sockets = [];
    const inputEvents = [];
    const chatInput = {
      value: "",
      dispatchEvent(ev) {
        inputEvents.push({ type: ev.type, value: this.value });
      },
    };
    let currentScope = "conv:session-a";
    let activeCascadeId = "session-a";

    class FakeWS {
      constructor(url) {
        this.url = url;
        this.readyState = 1;
        this.sent = [];
        this.closed = false;
        sockets.push(this);
      }
      send(msg) {
        this.sent.push(msg);
      }
      close() {
        this.closed = true;
        this.readyState = 3;
      }
    }

    const ctx = {
      window: {
        AIAssist: { isDictationTrailingPunctuationEnabled: () => false },
        AudioContext: class {
          constructor() { this.sampleRate = 16000; this.destination = {}; }
          createMediaStreamSource() { return { connect() {} }; }
          createScriptProcessor() { return { connect() {} }; }
          close() {}
        },
      },
      navigator: {
        mediaDevices: {
          getUserMedia: async () => ({ getTracks: () => [{ stop() {} }] }),
        },
      },
      location: { protocol: "https:", host: "127.0.0.1:58900" },
      document: {
        getElementById: (id) => (id === "chat-input" ? chatInput : null),
      },
      Event: class { constructor(type) { this.type = type; } },
      WebSocket: FakeWS,
      setTimeout,
      clearTimeout,
      triggerHaptic: () => {},
      showToast: () => {},
      getActiveDraftScopeKey: () => currentScope,
      get activeCascadeId() { return activeCascadeId; },
    };

    const obj = vm.runInNewContext(`({
      isDictating: false,
      dictateWs: null,
      dictateStream: null,
      dictateCtx: null,
      syncHoldVoiceUi() {},
      async acquireWsTicketQueryParam() { return ""; },
      ${src.slice(startIdx, endIdx)}
    })`, ctx);

    await obj.startDictation({ source: "voice_btn", isHold: false });
    assert.equal(sockets.length, 1);
    const ws = sockets[0];
    ws.onmessage({ data: JSON.stringify({ text: "周一上线", isFinal: false }) });
    assert.equal(chatInput.value, "周一上线");

    obj.stopDictation();
    const eventsBeforeLate = inputEvents.length;
    afterStop({
      chatInput,
      obj,
      switchToB: () => {
        currentScope = "conv:session-b";
        activeCascadeId = "session-b";
        chatInput.value = "B 的待办";
      },
    });

    ws.onmessage({ data: JSON.stringify({ text: "周一上线。先暂停发布", isFinal: true }) });
    ws.onmessage({ data: JSON.stringify({ type: "complete" }) });
    return { value: chatInput.value, extraInputEvents: inputEvents.length - eventsBeforeLate, closed: ws.closed };
  }

  const manualEdit = await runScenario(({ chatInput }) => {
    chatInput.value = "周二上线，等确认";
  });
  assert.equal(manualEdit.value, "周二上线，等确认");
  assert.equal(manualEdit.extraInputEvents, 0);
  assert.equal(manualEdit.closed, true);

  const switchedConv = await runScenario(({ switchToB }) => {
    switchToB();
  });
  assert.equal(switchedConv.value, "B 的待办");
  assert.equal(switchedConv.extraInputEvents, 0);
  assert.equal(switchedConv.closed, true);
});

test("stale Web dictation ticket callback must not clear newer session dictateStream or stop its tracks", async () => {
  const src = fs.readFileSync(new URL("./js/phase3/03-suggestions-dictation-fork.js", import.meta.url), "utf8");
  const startIdx = src.indexOf("_isDictationTrailingPunctuationEnabled()");
  const endIdx = src.indexOf("// --- 7. Fork & Narration ---");
  assert.ok(startIdx >= 0 && endIdx > startIdx, "dictation lifecycle methods must exist");

  async function runLateTicketScenario(rejectStaleTicket) {
    let currentScope = "conv:session-a";
    let activeCascadeId = "session-a";
    const chatInput = { value: "", dispatchEvent() {} };
    const trackStates = [];
    const ticketResolvers = [];

    class FakeWS {
      constructor(url) {
        this.url = url;
        this.readyState = 1;
        this.closed = false;
      }
      send() {}
      close() {
        this.closed = true;
        this.readyState = 3;
      }
    }

    const ctx = {
      window: {
        AIAssist: { isDictationTrailingPunctuationEnabled: () => false },
        AudioContext: class {
          constructor() { this.sampleRate = 16000; this.destination = {}; }
          createMediaStreamSource() { return { connect() {} }; }
          createScriptProcessor() { return { connect() {} }; }
          close() {}
        },
      },
      navigator: {
        mediaDevices: {
          getUserMedia: async () => {
            const state = { stopped: 0 };
            trackStates.push(state);
            return { getTracks: () => [{ stop() { state.stopped += 1; } }] };
          },
        },
      },
      location: { protocol: "https:", host: "127.0.0.1:58900" },
      document: {
        getElementById: (id) => (id === "chat-input" ? chatInput : null),
      },
      Event: class { constructor(type) { this.type = type; } },
      WebSocket: FakeWS,
      setTimeout,
      clearTimeout,
      triggerHaptic: () => {},
      showToast: () => {},
      getActiveDraftScopeKey: () => currentScope,
      get activeCascadeId() { return activeCascadeId; },
    };

    const obj = vm.runInNewContext(`({
      isDictating: false,
      dictateWs: null,
      dictateStream: null,
      dictateCtx: null,
      syncHoldVoiceUi() {},
      acquireWsTicketQueryParam() {
        return new Promise((resolve, reject) => {
          __ticketResolvers.push({ resolve, reject });
        });
      },
      ${src.slice(startIdx, endIdx)}
    })`, { ...ctx, __ticketResolvers: ticketResolvers });

    const flushMicrotasks = () => new Promise((r) => setTimeout(r, 0));

    const startA = obj.startDictation({ source: "voice_btn", isHold: false });
    await flushMicrotasks();
    assert.equal(ticketResolvers.length, 1);

    // Switch conversation & start B before A's ticket resolves
    currentScope = "conv:session-b";
    activeCascadeId = "session-b";
    obj.abortDictationOnScopeChange();
    const startB = obj.startDictation({ source: "voice_btn", isHold: false });
    await flushMicrotasks();
    assert.equal(ticketResolvers.length, 2);

    const streamB = obj.dictateStream;
    assert.ok(streamB, "session B must hold active dictateStream");

    if (rejectStaleTicket) {
      ticketResolvers[0].reject(new Error("stale ticket timeout"));
    } else {
      ticketResolvers[0].resolve("&ticket=stale-a");
    }
    await startA;

    assert.equal(obj.isDictating, true, "session B must stay dictating after stale A finishes");
    assert.equal(obj.dictateStream, streamB, "stale A must not clear session B dictateStream");

    ticketResolvers[1].resolve("&ticket=fresh-b");
    await startB;

    obj.stopDictation({ immediate: true });
    assert.equal(trackStates.length, 2);
    assert.ok(trackStates[0].stopped >= 1, "session A track must be stopped");
    assert.equal(trackStates[1].stopped, 1, "session B track must be stopped on stopDictation");
  }

  await runLateTicketScenario(false);
  await runLateTicketScenario(true);
});

test("Web dictation replace:true preserves restored cross-turn punctuation and respects trailing punctuation toggle", async () => {
  const src = fs.readFileSync(new URL("./js/phase3/03-suggestions-dictation-fork.js", import.meta.url), "utf8");
  const startIdx = src.indexOf("_isDictationTrailingPunctuationEnabled()");
  const endIdx = src.indexOf("// --- 7. Fork & Narration ---");
  assert.ok(startIdx >= 0 && endIdx > startIdx);

  const sockets = [];
  const chatInput = { value: "", dispatchEvent() {} };
  let keepTrailing = false;

  class FakeWS {
    constructor(url) {
      this.url = url;
      this.readyState = 1;
      this.closed = false;
      sockets.push(this);
    }
    send() {}
    close() {
      this.closed = true;
      this.readyState = 3;
    }
  }

  const ctx = {
    window: {
      AIAssist: { isDictationTrailingPunctuationEnabled: () => keepTrailing },
      AudioContext: class {
        constructor() { this.sampleRate = 16000; this.destination = {}; }
        createMediaStreamSource() { return { connect() {} }; }
        createScriptProcessor() { return { connect() {} }; }
        close() {}
      },
    },
    navigator: {
      mediaDevices: {
        getUserMedia: async () => ({ getTracks: () => [{ stop() {} }] }),
      },
    },
    location: { protocol: "https:", host: "127.0.0.1:58900" },
    document: { getElementById: (id) => (id === "chat-input" ? chatInput : null) },
    Event: class { constructor(type) { this.type = type; } },
    WebSocket: FakeWS,
    setTimeout,
    clearTimeout,
    triggerHaptic: () => {},
    showToast: () => {},
    getActiveDraftScopeKey: () => "conv:session-a",
    activeCascadeId: "session-a",
  };

  const obj = vm.runInNewContext(`({
    isDictating: false,
    dictateWs: null,
    dictateStream: null,
    dictateCtx: null,
    syncHoldVoiceUi() {},
    async acquireWsTicketQueryParam() { return ""; },
    ${src.slice(startIdx, endIdx)}
  })`, ctx);

  // Turn 1 strips trailing `?` and remembers it.
  await obj.startDictation({ source: "voice_btn", isHold: false });
  assert.match(sockets[0].url, /supportsReplace=1/);
  sockets[0].onmessage({ data: JSON.stringify({ text: "这样对吗？", isFinal: true }) });
  assert.equal(chatInput.value, "这样对吗");
  sockets[0].onmessage({ data: JSON.stringify({ type: "complete" }) });
  obj.stopDictation({ immediate: true });

  // Turn 2: streaming final followed by end-of-utterance LLM refine replace:true.
  await obj.startDictation({ source: "voice_btn", isHold: false });
  sockets[1].onmessage({ data: JSON.stringify({ text: "嗯那个帮我改一下。", isFinal: true }) });
  assert.equal(chatInput.value, "这样对吗？嗯那个帮我改一下");
  sockets[1].onmessage({ data: JSON.stringify({ text: "帮我改一下。", isFinal: true, replace: true }) });
  assert.equal(chatInput.value, "这样对吗？帮我改一下");

  keepTrailing = true;
  sockets[1].onmessage({ data: JSON.stringify({ text: "帮我改一下。", isFinal: true, replace: true }) });
  assert.equal(chatInput.value, "这样对吗？帮我改一下。");
  sockets[1].onmessage({ data: JSON.stringify({ type: "complete" }) });
  obj.stopDictation({ immediate: true });
});

test("Hold-to-talk cancel threshold (-96) and voice-mode gating stay aligned across Web, iOS, and Android", () => {
  const webPhase3 = fs.readFileSync(new URL("./js/phase3/03-suggestions-dictation-fork.js", import.meta.url), "utf8");
  const webHtml = fs.readFileSync(new URL("./index.html", import.meta.url), "utf8");
  const webSw = fs.readFileSync(new URL("./sw.js", import.meta.url), "utf8");
  const iosRows = fs.readFileSync(new URL("../ios/Multigravity/Views/ChatInputBar+ExpandedAndRows.swift", import.meta.url), "utf8");
  const iosVoice = fs.readFileSync(new URL("../ios/Multigravity/Views/ChatInputBar+VoiceAndChips.swift", import.meta.url), "utf8");
  const androidControls = fs.readFileSync(
    new URL("../android/app/src/main/java/com/antigravity/mobile/ui/screen/ChatScreenBottomControls.kt", import.meta.url),
    "utf8",
  );

  // Web: both overlay and inline mic use -96px threshold and preserve voiceEnabled gating
  assert.match(webPhase3, /const shouldCancel = dy < -96;/);
  assert.match(webPhase3, /const shouldCancel = \(e\.clientY - startY\) < -96;/);
  assert.doesNotMatch(webPhase3, /dy < -44|\(e\.clientY - startY\) < -44/);
  assert.match(webPhase3, /const isHoldReady = voiceEnabled && !inVoiceCall && !isFocused && isEmpty;/);

  // Web SW immutable version parity for phase3.js
  const htmlVer = webHtml.match(/\/js\/phase3\.js\?v=(\d+)/);
  const swVer = webSw.match(/\/js\/phase3\.js\?v=(\d+)/);
  assert.ok(htmlVer && swVer, "index.html and sw.js must both reference versioned /js/phase3.js");
  assert.equal(htmlVer[1], swVer[1], "index.html and sw.js phase3.js version must match");
  assert.ok(Number(htmlVer[1]) >= 54, "phase3.js version must be bumped to >= 54");

  // iOS (#304): dictation is decoupled into 3-way voiceDictationMode (off / holdBar / alwaysMic);
  // blank-box isHoldVoiceReady stays disabled (false) in both Classic and Floating rows while
  // inline/always-on mic buttons stay gated by isDictationEnabled / isAlwaysVisibleMicEnabled and !voiceCall.isInCall.
  const iosSettings = fs.readFileSync(new URL("../ios/Multigravity/Models/AppSettings.swift", import.meta.url), "utf8");
  assert.match(iosSettings, /public var isWeChatHoldToTalkEnabled: Bool \{\s*voiceDictationMode == \.holdBar\s*\}/);
  assert.match(iosSettings, /public var isAlwaysVisibleMicEnabled: Bool \{\s*voiceDictationMode == \.alwaysMic\s*\}/);
  assert.match(iosSettings, /public var isDictationEnabled: Bool \{\s*voiceDictationMode != \.off\s*\}/);
  const holdReadyMatches = iosRows.match(/private var isHoldVoiceReady: Bool \{[\s\S]*?\n    \}/g) || [];
  assert.equal(holdReadyMatches.length, 2, "expected Classic and Floating isHoldVoiceReady properties");
  for (const block of holdReadyMatches) {
    assert.match(block, /\bfalse\b/, "blank-box isHoldVoiceReady must stay disabled under #304 3-way dictation mode");
  }
  assert.match(iosRows, /isAlwaysVisibleMicEnabled && !voiceCall\.isInCall/);
  assert.match(iosRows, /isDictationEnabled[\s\S]*?!voiceCall\.isInCall/);

  // iOS: all 3 hold-to-talk surfaces use -96pt and TouchCatcher cancels on system interruption
  const iosThresholds = iosVoice.match(/private let cancelDragThreshold: CGFloat = -96/g) || [];
  assert.equal(iosThresholds.length, 3, "expected -96pt cancelDragThreshold across overlay, inline mic, and WeChat bar");
  assert.doesNotMatch(iosVoice, /cancelDragThreshold: CGFloat = -44/);
  assert.match(iosVoice, /cancelledBySystem\s*\|\|\s*\(dictationManager\?\.isCancellingHold == true\)/);
  assert.match(iosVoice, /cancelActiveGestureIfNeeded\(cancelDictation: true, deferStateReset: true\)/);

  // Android: cancelDragThresholdPx aligned to 96.dp
  assert.match(androidControls, /val cancelDragThresholdPx = with\(holdDensity\) \{ 96\.dp\.toPx\(\) \}/);
});

test("Native dictation language hint is shared outside custom-only blocks across Web, Desktop, iOS, and Android", () => {
  const html = fs.readFileSync(path.join(repoRoot, "web/index.html"), "utf8");
  const init4 = fs.readFileSync(path.join(repoRoot, "web/js/init/04-ai-engine-and-rehydrate.js"), "utf8");
  const init5 = fs.readFileSync(path.join(repoRoot, "web/js/init/05-hooks-search-composer.js"), "utf8");
  const desktopUI = fs.readFileSync(path.join(repoRoot, "internal/proxy/desktop_ai_assist/40-settings-modal-ui.js"), "utf8");

  const sharedLangIdx = html.indexOf('id="settings-ai-stt-lang-input"');
  const customFieldsIdx = html.indexOf('id="ai-stt-custom-fields"');
  assert.ok(sharedLangIdx > 0 && customFieldsIdx > 0, "expected settings-ai-stt-lang-input and ai-stt-custom-fields");
  assert.ok(sharedLangIdx < customFieldsIdx, "settings-ai-stt-lang-input must appear outside ai-stt-custom-fields so Native mode can edit it");
  assert.match(html, /id="btn-ai-stt-native-lang-save"/);
  assert.match(init4, /btn-ai-stt-native-lang-save/);
  assert.match(init5, /dictationEngineMode:\s*isCustom\s*\?\s*"openai_stt"\s*:\s*"builtin",\s*\n\s*dictationLanguage:/);
  assert.match(init5, /btn-ai-stt-native-lang-save/);

  assert.match(desktopUI, /card\.appendChild\(langGroup\)/);
  assert.doesNotMatch(desktopUI, /customWrap\.appendChild\(langGroup\)/);
  assert.match(desktopUI, /dictationEngineMode:\s*modeSel\.value,\s*\n\s*dictationLanguage:\s*langInput\.value\.trim\(\)/);
});
