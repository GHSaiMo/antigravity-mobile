import assert from "node:assert/strict";
import { readBundledAsset } from "./test_asset_loader.mjs";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { webcrypto } from "node:crypto";
import { performance } from "node:perf_hooks";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

function readWebFile(relPath) {
  return readBundledAsset(path.join(__dirname, relPath));
}

function buildStreamingCorpus() {
  const chunks = [];
  const thinkingChunks = [];
  const totalChunks = 60;
  for (let i = 0; i < totalChunks; i++) {
    const emoji = i % 4 === 0 ? "🚀" : i % 4 === 1 ? "🔥" : i % 4 === 2 ? "🧪" : "👨‍👩‍👧‍👦";
    if (i % 6 === 0) {
      chunks.push(
        `\n\n### Section ${i + 1} ${emoji} Architecture Notes\n\n` +
        `Streaming paragraph ${i + 1} validates UTF-16 code-unit offsets across ASCII, CJK (性能优化阶段 ${i + 1}), and surrogate pairs ${emoji}. ` +
        `This block intentionally carries ~460 bytes of prose and inline \`code_token_${i}\` so 60 chunks accumulate to >=25 KB. ` +
        `Zero duplicate allocations, deterministic prefix sealing, and strict wire parity across Go, Web, iOS, and Android clients.\n\n`
      );
    } else if (i % 6 === 3) {
      chunks.push(
        `\`\`\`go\nfunc step${i}(n int) int {\n\t// benchmark ${emoji}\n\treturn n*2 + ${i}\n}\n\`\`\`\n\n` +
        `Follow-up explanation for step ${i}: zero prefix demolition, deterministic O(tail) rendering, and exact byte-level verification ${emoji}. ` +
        `Additional context tokens keep each chunk realistic for 20 Hz LLM streaming telemetry across local LAN and encrypted E2EE relay links.\n\n`
      );
    } else {
      chunks.push(
        `Chunk ${i + 1} ${emoji} continues the technical analysis with latency metrics, cache hit rates, and connection reuse details across mobile networks. ` +
        `Ensuring append-only DOM patching avoids re-parsing sealed Markdown blocks while keeping scroll position stable across high-frequency token updates. ` +
        `Multi-byte verification marker: ${emoji} 阶段三回归基准测试 #${i + 1} — verifying exact UTF-16 code unit baseLen alignment without drift.\n`
      );
    }
    thinkingChunks.push(
      `[think-${i + 1}] Checking invariant ${emoji} offset parity & cache bounds for chunk ${i + 1}.\n`
    );
  }
  return { chunks, thinkingChunks };
}

test("[bench] #11.3 i18n.js 1,000 non-CJK lookups prune CJK rules and hit 2048 LRU deterministically", async () => {
  const i18nSource = readWebFile("js/i18n.js");
  const enPack = JSON.parse(readWebFile("i18n/en.json"));
  const storage = new Map([["antigravity_language", "en"]]);

  const sandbox = {
    console,
    Date,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Math,
    Promise,
    encodeURIComponent,
    fetch: async () => ({ ok: true, status: 200, json: async () => enPack }),
    CustomEvent: function CustomEvent(type, init) {
      this.type = type;
      this.detail = init?.detail;
    },
    Node: { ELEMENT_NODE: 1, TEXT_NODE: 3 },
    NodeFilter: { SHOW_ELEMENT: 1, SHOW_TEXT: 4, FILTER_ACCEPT: 1, FILTER_REJECT: 2 },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    navigator: { language: "en-US", languages: ["en-US"] },
    document: {
      readyState: "complete",
      documentElement: { lang: "en", setAttribute() {}, getAttribute: () => "en" },
      body: null,
      cookie: "",
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener() {},
    },
    addEventListener() {},
    dispatchEvent() {},
    __mgyI18nPreload: { en: Promise.resolve(enPack) },
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(i18nSource, sandbox, { filename: "web/js/i18n.js" });
  await sandbox.I18n.ready();

  // Functional sanity check on real en.json pack
  assert.equal(sandbox.I18n.t("发送"), enPack.dict["发送"]);
  assert.equal(sandbox.I18n.t("internal/proxy/stream_delta.go:42"), "internal/proxy/stream_delta.go:42");

  // Prepare 1,000 distinct realistic non-CJK DOM text strings (file paths, code tokens, metrics, timestamps)
  const distinctNonCjk = Array.from({ length: 1000 }, (_, i) =>
    i % 3 === 0
      ? `internal/proxy/handler_${i}.go:${100 + i}`
      : i % 3 === 1
        ? `Response 200 OK in ${(i % 50) + 1}.${i % 10}ms (cache-hit-${i})`
        : `feature/phase3-bench-token-${i} @ 12:34:${String(i % 60).padStart(2, "0")}`
  );

  // Warm up V8 JIT with a separate batch so distinctNonCjk stays cold for pass 1
  for (let i = 0; i < 200; i++) {
    sandbox.I18n.t(`warmup-ascii-key-${i}`);
  }

  // Pass 1: 1,000 distinct non-CJK strings (cold LRU — exercises CJK_CHAR_RE gate + nonCjkRules only)
  const tCold0 = performance.now();
  let unchangedCount = 0;
  for (let i = 0; i < distinctNonCjk.length; i++) {
    if (sandbox.I18n.t(distinctNonCjk[i]) === distinctNonCjk[i]) unchangedCount++;
  }
  const coldMs = performance.now() - tCold0;
  assert.equal(unchangedCount, 1000, "all 1,000 distinct non-CJK strings must pass through unchanged");

  // Pass 2: 1,000 warm LRU lookups on the exact same strings
  const tWarm0 = performance.now();
  for (let i = 0; i < distinctNonCjk.length; i++) {
    const out = sandbox.I18n.t(distinctNonCjk[i]);
    if (out !== distinctNonCjk[i]) throw new Error("unexpected translation mutation");
  }
  const warmMs = performance.now() - tWarm0;

  // Baseline comparison: scanning all en.json regex rules naively without CJK-gate or LRU
  const allCompiledRules = enPack.rules.map(([pat, rep]) => [new RegExp(pat), rep]);
  const tNaive0 = performance.now();
  for (let i = 0; i < distinctNonCjk.length; i++) {
    let s = distinctNonCjk[i];
    for (let r = 0; r < allCompiledRules.length; r++) {
      if (allCompiledRules[r][0].test(s)) {
        s = s.replace(allCompiledRules[r][0], allCompiledRules[r][1]);
      }
    }
    if (!s) throw new Error("unreachable");
  }
  const naiveMs = performance.now() - tNaive0;
  const coldSpeedup = naiveMs / Math.max(coldMs, 0.001);
  const warmSpeedup = naiveMs / Math.max(warmMs, 0.001);

  // Deterministic workload-reduction invariants (100% immune to shared CI runner CPU jitter).
  // Instrument sandbox RegExp.prototype.test on a fresh 1,000-string batch to prove CJK-gate
  // pruning, zero-regex warm LRU hits, and bounded 2048-entry LRU eviction.
  const regexStats = vm.runInContext(`(() => {
    const cjkCharRe = /[\\u3400-\\u4dbf\\u4e00-\\u9fff\\uf900-\\ufaff]/;
    const unicodeEscRe = /\\\\u[0-9a-f]{4}/i;
    const origTest = RegExp.prototype.test;
    const stats = { total: 0, cjkGate: 0, cjkRules: 0, nonCjkRules: 0 };
    RegExp.prototype.test = function (str) {
      stats.total++;
      const src = this.source;
      if (src === "[\\\\u3400-\\\\u4dbf\\\\u4e00-\\\\u9fff\\\\uf900-\\\\ufaff]") {
        stats.cjkGate++;
      } else if (origTest.call(cjkCharRe, src) && !src.includes("|") && !origTest.call(unicodeEscRe, src)) {
        stats.cjkRules++;
      } else {
        stats.nonCjkRules++;
      }
      return origTest.call(this, str);
    };
    const reset = () => { stats.total = 0; stats.cjkGate = 0; stats.cjkRules = 0; stats.nonCjkRules = 0; };
    const snap = () => ({ ...stats });
    const restore = () => { RegExp.prototype.test = origTest; };
    return { reset, snap, restore };
  })()`, sandbox);

  let coldStats;
  let warmStats;
  let evictedStats;
  try {
    const freshNonCjk = Array.from({ length: 1000 }, (_, i) => `deterministic/non_cjk_probe_${i}.ts:${200 + i}`);
    regexStats.reset();
    for (let i = 0; i < freshNonCjk.length; i++) {
      assert.equal(sandbox.I18n.t(freshNonCjk[i]), freshNonCjk[i]);
    }
    coldStats = regexStats.snap();

    regexStats.reset();
    for (let i = 0; i < freshNonCjk.length; i++) {
      assert.equal(sandbox.I18n.t(freshNonCjk[i]), freshNonCjk[i]);
    }
    warmStats = regexStats.snap();

    // Fill >2048 distinct keys to force LRU eviction of freshNonCjk[0]
    for (let i = 0; i < 2100; i++) {
      sandbox.I18n.t(`lru-evict-filler-${i}`);
    }
    regexStats.reset();
    assert.equal(sandbox.I18n.t(freshNonCjk[0]), freshNonCjk[0]);
    evictedStats = regexStats.snap();
  } finally {
    regexStats.restore();
  }

  const naiveRuleTests = 1000 * allCompiledRules.length;
  const workReduction = naiveRuleTests / Math.max(coldStats.nonCjkRules, 1);

  console.log(
    `[bench] #11.3 i18n 1000 non-CJK lookups: cold=${coldMs.toFixed(3)}ms (${coldSpeedup.toFixed(1)}x wall), ` +
    `warmLRU=${warmMs.toFixed(3)}ms (${warmSpeedup.toFixed(1)}x wall), ` +
    `naiveAllRules=${naiveMs.toFixed(3)}ms (${allCompiledRules.length} rules), ` +
    `regexWork=${coldStats.nonCjkRules}/${naiveRuleTests} (${workReduction.toFixed(1)}x deterministic reduction, warmRegex=${warmStats.total})`
  );

  // Deterministic algorithmic invariants (never flake on noisy CI runners)
  assert.equal(coldStats.cjkRules, 0, `CJK-only regex rules must never run for non-CJK inputs (ran ${coldStats.cjkRules} times)`);
  assert.equal(coldStats.cjkGate, 1000, `CJK gate must run once per cold non-CJK string (got ${coldStats.cjkGate})`);
  assert.ok(
    workReduction >= 20,
    `CJK-gate rule partitioning must cut rule regex evaluations by >=20x (got ${workReduction.toFixed(1)}x: ${coldStats.nonCjkRules} vs ${naiveRuleTests})`
  );
  assert.equal(warmStats.total, 0, `warm 1,000 LRU lookups must execute zero regex tests (got ${warmStats.total})`);
  assert.equal(evictedStats.cjkGate, 1, "entries evicted past 2048-item LRU cap must re-run CJK gate on re-lookup");
  assert.equal(evictedStats.cjkRules, 0, "re-lookup after LRU eviction must still skip all CJK-only regex rules");

  // Generous catastrophe guards only (catch accidental O(N^2) hangs without CI timing flakes)
  assert.ok(warmMs < 500, `warm 1,000 LRU lookups hit catastrophic slowdown (${warmMs.toFixed(3)}ms)`);
  assert.ok(coldMs < 2000, `cold 1,000 CJK-gated lookups hit catastrophic slowdown (${coldMs.toFixed(3)}ms)`);
});

test("[bench] #11.1/#39 delta=2 wire payload reduction across 60-chunk / 25KB stream (messages + steps.plannerResponse + UTF-16 emoji)", () => {
  const chatSrc = readWebFile("js/chat.js");
  const start = chatSrc.indexOf("const delta2FallbackCascades = new Set();");
  const end = chatSrc.indexOf("let streamWsSeq = 0;", start);
  assert.ok(start > 0 && end > start, "expected delta=2 helpers and applyStreamDelta in chat.js");
  const slice = chatSrc.slice(start, end);

  const ctx = {
    setStepsWindowState() {},
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Math,
  };
  vm.createContext(ctx);
  vm.runInNewContext(slice, ctx, { filename: "web/js/chat.js#delta2-bench" });

  const { chunks, thinkingChunks } = buildStreamingCorpus();
  const fullExpectedText = chunks.join("");
  const fullExpectedThinking = thinkingChunks.join("");
  const finalUtf8Bytes = Buffer.byteLength(fullExpectedText, "utf8");
  assert.ok(finalUtf8Bytes >= 24000, `expected >=24KB streaming corpus, got ${finalUtf8Bytes}B`);
  assert.ok(fullExpectedText.includes("🚀") && fullExpectedText.includes("👨‍👩‍👧‍👦"), "corpus must contain UTF-16 surrogate pairs");

  // --- Mode A: CascadeMessageItem (messages mode) ---
  let msgDelta1Bytes = 0;
  let msgDelta2Bytes = 0;
  let accText = "";
  let accThink = "";
  const wsMsg = { __cascadeId: "bench-msg-d2" };

  const tMsg0 = performance.now();
  for (let i = 0; i < chunks.length; i++) {
    const prevTextLen = accText.length; // exact UTF-16 code units
    const prevThinkLen = accThink.length;
    accText += chunks[i];
    accThink += thinkingChunks[i];

    const d1Frame = i === 0
      ? { type: "init", messages: [{ id: "m1", role: "agent", text: accText, thinking: accThink }] }
      : { type: "update", delta: true, messageIds: ["m1"], messages: [{ id: "m1", role: "agent", text: accText, thinking: accThink }] };
    const d2Frame = i === 0
      ? { type: "init", messages: [{ id: "m1", role: "agent", text: accText, thinking: accThink }] }
      : {
          type: "update",
          delta: true,
          messageIds: ["m1"],
          messages: [{
            id: "m1",
            role: "agent",
            textAppend: chunks[i],
            textBaseLen: prevTextLen,
            thinkingAppend: thinkingChunks[i],
            thinkingBaseLen: prevThinkLen,
          }],
        };

    msgDelta1Bytes += Buffer.byteLength(JSON.stringify(d1Frame), "utf8");
    msgDelta2Bytes += Buffer.byteLength(JSON.stringify(d2Frame), "utf8");

    const ok = ctx.applyStreamDelta(wsMsg, d2Frame);
    assert.equal(ok, true, `messages mode frame ${i} must reconstruct cleanly`);
    if (i === chunks.length - 1) {
      assert.equal(d2Frame.messages[0].text, fullExpectedText, "messages mode final text must match ground truth byte-for-byte");
      assert.equal(d2Frame.messages[0].thinking, fullExpectedThinking, "messages mode final thinking must match ground truth byte-for-byte");
    }
  }
  const msgMs = performance.now() - tMsg0;

  // --- Mode B: TrajectoryStep.plannerResponse (Web messages=0 mode per #39) ---
  let stepDelta1Bytes = 0;
  let stepDelta2Bytes = 0;
  let stepAccResp = "";
  let stepAccThink = "";
  let stepAccRaw = "";
  const wsStep = { __cascadeId: "bench-step-d2" };

  const tStep0 = performance.now();
  for (let i = 0; i < chunks.length; i++) {
    const prevRespLen = stepAccResp.length;
    const prevThinkLen = stepAccThink.length;
    const prevRawLen = stepAccRaw.length;
    stepAccResp += chunks[i];
    stepAccThink += thinkingChunks[i];
    stepAccRaw += thinkingChunks[i];

    const d1Frame = i === 0
      ? {
          type: "init",
          stepsOffset: 0,
          totalSteps: 2,
          steps: [
            { type: "CORTEX_STEP_TYPE_USER_INPUT", content: "benchmark prompt" },
            { type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE", plannerResponse: { response: stepAccResp, thinking: stepAccThink, rawThinking: stepAccRaw } },
          ],
        }
      : {
          type: "update",
          delta: true,
          stepsFrom: 1,
          totalSteps: 2,
          steps: [
            { type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE", plannerResponse: { response: stepAccResp, thinking: stepAccThink, rawThinking: stepAccRaw } },
          ],
        };

    const d2Frame = i === 0
      ? {
          type: "init",
          stepsOffset: 0,
          totalSteps: 2,
          steps: [
            { type: "CORTEX_STEP_TYPE_USER_INPUT", content: "benchmark prompt" },
            { type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE", plannerResponse: { response: stepAccResp, thinking: stepAccThink, rawThinking: stepAccRaw } },
          ],
        }
      : {
          type: "update",
          delta: true,
          stepsFrom: 1,
          totalSteps: 2,
          steps: [
            {
              type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
              plannerResponse: {
                responseAppend: chunks[i],
                responseBaseLen: prevRespLen,
                thinkingAppend: thinkingChunks[i],
                thinkingBaseLen: prevThinkLen,
                rawThinkingAppend: thinkingChunks[i],
                rawThinkingBaseLen: prevRawLen,
              },
            },
          ],
        };

    stepDelta1Bytes += Buffer.byteLength(JSON.stringify(d1Frame), "utf8");
    stepDelta2Bytes += Buffer.byteLength(JSON.stringify(d2Frame), "utf8");

    const ok = ctx.applyStreamDelta(wsStep, d2Frame);
    assert.equal(ok, true, `steps.plannerResponse frame ${i} must reconstruct cleanly`);
    if (i === chunks.length - 1) {
      const pr = d2Frame.steps[1].plannerResponse;
      assert.equal(pr.response, fullExpectedText, "steps mode final response must match ground truth byte-for-byte");
      assert.equal(pr.thinking, fullExpectedThinking, "steps mode final thinking must match ground truth byte-for-byte");
      assert.equal(pr.rawThinking, fullExpectedThinking, "steps mode final rawThinking must match ground truth byte-for-byte");
    }
  }
  const stepMs = performance.now() - tStep0;

  // Mismatch fallback invariant on both modes
  assert.equal(ctx.applyStreamDelta(wsMsg, {
    type: "update", delta: true, messageIds: ["m1"],
    messages: [{ id: "m1", role: "agent", textAppend: "!", textBaseLen: fullExpectedText.length + 7 }],
  }), false);
  assert.equal(wsMsg.__delta2Mismatch, true);

  assert.equal(ctx.applyStreamDelta(wsStep, {
    type: "update", delta: true, stepsFrom: 1, totalSteps: 2,
    steps: [{ type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE", plannerResponse: { responseAppend: "!", responseBaseLen: 42 } }],
  }), false);
  assert.equal(wsStep.__delta2Mismatch, true);

  const msgRatio = msgDelta1Bytes / msgDelta2Bytes;
  const msgSavePct = (1 - msgDelta2Bytes / msgDelta1Bytes) * 100;
  const stepRatio = stepDelta1Bytes / stepDelta2Bytes;
  const stepSavePct = (1 - stepDelta2Bytes / stepDelta1Bytes) * 100;

  console.log(
    `[bench] #11.1 delta=2 (60 chunks, ${(finalUtf8Bytes / 1024).toFixed(1)}KB text + ${(Buffer.byteLength(fullExpectedThinking, "utf8") / 1024).toFixed(1)}KB thinking): ` +
    `messages=${(msgDelta1Bytes / 1024).toFixed(1)}KB->${(msgDelta2Bytes / 1024).toFixed(1)}KB (${msgSavePct.toFixed(1)}% saved, ${msgRatio.toFixed(1)}x smaller, ${msgMs.toFixed(2)}ms) | ` +
    `steps.plannerResponse=${(stepDelta1Bytes / 1024).toFixed(1)}KB->${(stepDelta2Bytes / 1024).toFixed(1)}KB (${stepSavePct.toFixed(1)}% saved, ${stepRatio.toFixed(1)}x smaller, ${stepMs.toFixed(2)}ms)`
  );

  assert.ok(msgRatio >= 15, `messages delta=2 must shrink wire bytes by >=15x (got ${msgRatio.toFixed(1)}x)`);
  assert.ok(stepRatio >= 15, `steps.plannerResponse delta=2 must shrink wire bytes by >=15x (got ${stepRatio.toFixed(1)}x)`);
});

test("[bench] #11.1 append-only .agent-md-prefix streaming patch preserves existing DOM nodes across 60 chunks (zero prefix demolition)", () => {
  const mediaSrc = readWebFile("js/media.js");
  const mediaCtx = {
    window: { location: { origin: "http://localhost:8080" }, matchMedia: () => ({ matches: false }) },
    location: { origin: "http://localhost:8080", host: "localhost:8080" },
    document: {},
    fetch: () => Promise.resolve({ json: () => Promise.resolve({}) }),
    URL,
    URLSearchParams,
    console,
    setTimeout: () => 0,
    Map,
    Set,
    Object,
    Array,
    String,
    Number,
    Boolean,
    RegExp,
    Math,
    Date,
    decodeURIComponent,
    encodeURIComponent,
  };
  vm.runInNewContext(mediaSrc, mediaCtx, { filename: "web/js/media.js#phase3-stream" });

  const chatSrc = readWebFile("js/chat.js");
  const patchStart = chatSrc.indexOf("function patchAgentBodyHtml(");
  const patchEnd = chatSrc.indexOf("\nfunction scheduleRenderMessages(", patchStart);
  assert.ok(patchStart > 0 && patchEnd > patchStart, "failed to slice patchAgentBodyHtml");
  const patchCtx = {
    document: { createElement: () => ({ innerHTML: "", querySelectorAll: () => [], childNodes: [] }) },
    Number,
    String,
    Array,
  };
  vm.runInNewContext(chatSrc.slice(patchStart, patchEnd), patchCtx, { filename: "web/js/chat.js#patch-bench" });

  // Track DOM node identity across every chunk to prove existing prefix nodes are NEVER torn down
  let bodyFullWrites = 0;
  let prefixDemolitions = 0;
  let prefixInsertCalls = 0;
  let tailUpdates = 0;
  let nextNodeId = 1;

  const prefixNode = {
    childNodes: [],
    _html: "",
    get innerHTML() {
      return this._html;
    },
    set innerHTML(v) {
      prefixDemolitions++;
      this._html = v;
      this.childNodes = v ? [{ id: nextNodeId++, html: v }] : [];
    },
    insertAdjacentHTML(pos, html) {
      assert.equal(pos, "beforeend", "prefix append must strictly use beforeend");
      prefixInsertCalls++;
      this._html += html;
      this.childNodes.push({ id: nextNodeId++, html });
    },
  };
  const tailNode = {
    _html: "",
    get innerHTML() {
      return this._html;
    },
    set innerHTML(v) {
      tailUpdates++;
      this._html = v;
    },
  };

  let mountedDual = false;
  const attrs = new Map();
  const bodyEl = {
    _html: "",
    get innerHTML() {
      return this._html;
    },
    set innerHTML(v) {
      bodyFullWrites++;
      this._html = v;
      mountedDual = v.includes("agent-md-prefix");
      if (mountedDual) {
        const prefixMatch = v.match(/<div class="agent-md-prefix">([\s\S]*?)<\/div><div class="agent-md-tail">([\s\S]*?)<\/div>/);
        prefixNode._html = prefixMatch ? prefixMatch[1] : "";
        prefixNode.childNodes = prefixNode._html ? [{ id: nextNodeId++, html: prefixNode._html }] : [];
        tailNode._html = prefixMatch ? prefixMatch[2] : "";
      }
    },
    getAttribute: (k) => attrs.get(k) || null,
    setAttribute: (k, v) => attrs.set(k, String(v)),
    removeAttribute: (k) => attrs.delete(k),
    querySelector: (sel) => {
      if (!mountedDual) return null;
      if (sel === ":scope > .agent-md-prefix") return prefixNode;
      if (sel === ":scope > .agent-md-tail") return tailNode;
      return null;
    },
    querySelectorAll: () => [],
  };

  const { chunks } = buildStreamingCorpus();
  let acc = "";
  const seenPrefixRefs = [];

  const t0 = performance.now();
  for (let i = 0; i < chunks.length; i++) {
    acc += chunks[i];
    const parts = mediaCtx.getStreamingMarkdownParts(acc);
    patchCtx.patchAgentBodyHtml(bodyEl, parts.fullHtml, parts);

    // Every previously mounted/appended prefix DOM node must keep strict object identity (===)
    for (let j = 0; j < seenPrefixRefs.length; j++) {
      assert.equal(
        prefixNode.childNodes[j],
        seenPrefixRefs[j],
        `chunk ${i}: existing prefix DOM node #${j} was demolished/replaced!`
      );
    }
    while (seenPrefixRefs.length < prefixNode.childNodes.length) {
      seenPrefixRefs.push(prefixNode.childNodes[seenPrefixRefs.length]);
    }
  }
  const elapsedMs = performance.now() - t0;

  assert.equal(bodyFullWrites, 1, "bodyEl.innerHTML must be mounted once for dual-zone streaming");
  assert.equal(prefixDemolitions, 0, ".agent-md-prefix innerHTML must NEVER be overwritten/demolished across chunks");
  assert.ok(prefixInsertCalls >= 10, `expected >=10 incremental insertAdjacentHTML appends, got ${prefixInsertCalls}`);
  assert.ok(seenPrefixRefs.length >= 10, "expected >=10 preserved prefix DOM nodes");
  const finalCombined = prefixNode._html + tailNode._html;
  assert.ok(finalCombined.includes("Section 1"), "final combined HTML must preserve earliest sealed section");
  assert.ok(finalCombined.includes("阶段三回归基准测试 #60"), "final combined HTML must contain final chunk");

  console.log(
    `[bench] #11.1 append-only streaming DOM (60 chunks / ${(Buffer.byteLength(acc, "utf8") / 1024).toFixed(1)}KB): ` +
    `total=${elapsedMs.toFixed(2)}ms (${(elapsedMs / chunks.length).toFixed(3)}ms/chunk), ` +
    `bodyMounts=${bodyFullWrites}, prefixDemolitions=${prefixDemolitions}, prefixAppends=${prefixInsertCalls}, preservedNodes=${seenPrefixRefs.length}, tailUpdates=${tailUpdates}`
  );
});

test("[bench] #11.12 renderInlineMarkdown fast-path skips heavy link/entity/emphasis work on 5,000 plain cells", () => {
  const mediaSrc = readWebFile("js/media.js");
  let setAllocations = 0;
  class CountingSet extends Set {
    constructor(...args) {
      super(...args);
      setAllocations++;
    }
  }
  const mediaCtx = {
    window: { location: { origin: "http://localhost:8080" }, matchMedia: () => ({ matches: false }) },
    location: { origin: "http://localhost:8080", host: "localhost:8080" },
    document: {},
    fetch: () => Promise.resolve({ json: () => Promise.resolve({}) }),
    URL,
    URLSearchParams,
    console,
    setTimeout: () => 0,
    Map,
    Set: CountingSet,
    Object,
    Array,
    String,
    Number,
    Boolean,
    RegExp,
    Math,
    Date,
    decodeURIComponent,
    encodeURIComponent,
  };
  vm.createContext(mediaCtx);
  vm.runInContext(mediaSrc, mediaCtx, { filename: "web/js/media.js#inline-bench" });

  // Functional parity check before benchmarking
  assert.equal(mediaCtx.renderInlineMarkdown("Plain prose latency 12.4ms"), "Plain prose latency 12.4ms");
  assert.equal(mediaCtx.renderInlineMarkdown("A & B &mdash; &copy; 2026"), "A &amp; B — © 2026");
  assert.match(mediaCtx.renderInlineMarkdown("Check **bold** and `code`"), /<strong>bold<\/strong>.*<code[^>]*>code<\/code>/);

  const cells = [
    "internal/proxy/stream_delta.go",
    "12.4 ms (p99)",
    "Zero allocations on steady-state hit",
    "Delta v2 append-only UTF-16 protocol",
    "Cache hit rate 99.4 percent across 60 chunks",
    "Phase 3 regression baseline verified",
    "Antigravity Gateway HTTP/2 connection pool",
    "312 KB compressed transfer payload",
    "Mobile Safari 120Hz compositor path",
    "Bounded 2048-entry LRU eviction guard",
  ];

  // Warm up V8
  for (let i = 0; i < 500; i++) {
    mediaCtx.renderInlineMarkdown(cells[i % cells.length]);
  }

  const N = 5000;
  setAllocations = 0;
  const t0 = performance.now();
  for (let i = 0; i < N; i++) {
    const inp = cells[i % cells.length];
    const out = mediaCtx.renderInlineMarkdown(inp);
    if (out !== inp) throw new Error(`unexpected inline mutation: ${out}`);
  }
  const elapsedMs = performance.now() - t0;
  const usPerOp = (elapsedMs * 1000) / N;

  // Deterministic fast-path check: plain prose cell without markdown syntax must skip
  // markdown emphasis/entity/link regex passes and allocate zero per-call Sets.
  const replaceCount = vm.runInContext(`(() => {
    const origReplace = String.prototype.replace;
    let count = 0;
    String.prototype.replace = function (...args) {
      count++;
      return origReplace.apply(this, args);
    };
    try {
      const out = renderInlineMarkdown("Zero allocations on steady-state hit");
      if (out !== "Zero allocations on steady-state hit") throw new Error("unexpected mutation: " + out);
      return count;
    } finally {
      String.prototype.replace = origReplace;
    }
  })()`, mediaCtx);

  console.log(
    `[bench] #11.12 renderInlineMarkdown fast-path (${N} plain prose/table cells): ` +
    `total=${elapsedMs.toFixed(2)}ms (${usPerOp.toFixed(2)}µs/cell), setAllocs=${setAllocations}, plainCellReplaces=${replaceCount}`
  );

  // Deterministic structural/fast-path invariants (immune to CI CPU noise)
  assert.equal(setAllocations, 0, `renderInlineMarkdown must not allocate per-call Sets on plain cells (got ${setAllocations})`);
  assert.ok(replaceCount <= 5, `plain prose cell should stay on fast path with <=5 String.replace calls (got ${replaceCount})`);
  // Generous catastrophe guard only
  assert.ok(elapsedMs < 2000, `5,000 plain renderInlineMarkdown calls hit catastrophic slowdown (${elapsedMs.toFixed(2)}ms)`);
});

test("[bench] #11.2/#11.6 sw.js incremental precache & mgy-media-cache-v1 preservation + clearWebCache() E2EE/draft protection", async () => {
  // 1. Service Worker incremental ?v=N copy + mgy-media-cache-v1 preservation
  const swSource = readWebFile("sw.js");
  const versionedAssets = [...swSource.matchAll(/["'](\/[^"']+\?v=\d+)["']/g)].map((m) => m[1]);
  assert.ok(versionedAssets.length >= 40, `expected >=40 versioned assets in sw.js, got ${versionedAssets.length}`);

  // Seed prior cache with all versioned assets EXCEPT the last 2 (simulating a typical 2-file upgrade)
  const unchangedAssets = versionedAssets.slice(0, -2);
  const changedAssets = versionedAssets.slice(-2);
  const priorCacheMap = new Map(unchangedAssets.map((u) => [u, new Response(`cached:${u}`, { status: 200 })]));

  const cacheStore = new Map([
    ["antigravity-mobile-v168", priorCacheMap],
    ["mgy-media-cache-v1", new Map([
      ["/api/v1/files/raw?uri=clip.mp4", new Response("media-bytes", { status: 200 })],
    ])],
  ]);
  const deletedCaches = [];
  const fetchedUrls = [];
  const listeners = new Map();

  const makeCacheApi = (name) => {
    if (!cacheStore.has(name)) cacheStore.set(name, new Map());
    const map = cacheStore.get(name);
    return {
      async match(req) {
        const key = typeof req === "string" ? req : req.url.replace(/^https:\/\/relay\.example\.com/, "");
        return map.get(key) || null;
      },
      async put(req, resp) {
        const key = typeof req === "string" ? req : req.url.replace(/^https:\/\/relay\.example\.com/, "");
        map.set(key, resp);
      },
      async add(req) {
        const key = typeof req === "string" ? req : req.url.replace(/^https:\/\/relay\.example\.com/, "");
        map.set(key, new Response("added", { status: 200 }));
      },
    };
  };

  const SwRequest = class extends Request {
    constructor(input, init) {
      const resolved = typeof input === "string" && input.startsWith("/")
        ? "https://relay.example.com" + input
        : input;
      super(resolved, init);
    }
  };

  const swSandbox = {
    console,
    URL,
    Request: SwRequest,
    Response,
    Headers,
    TextEncoder,
    TextDecoder,
    Uint8Array,
    DataView,
    Promise,
    Set,
    Map,
    crypto: webcrypto,
    location: { protocol: "https:", hostname: "relay.example.com", origin: "https://relay.example.com" },
    addEventListener: (type, fn) => listeners.set(type, fn),
    skipWaiting: () => {},
    clients: { claim: () => {} },
    caches: {
      async open(name) { return makeCacheApi(name); },
      async keys() { return Array.from(cacheStore.keys()); },
      async delete(name) { deletedCaches.push(name); return cacheStore.delete(name); },
    },
    fetch: async (req) => {
      const u = typeof req === "string" ? req : req.url;
      fetchedUrls.push(u);
      return new Response("net-ok", { status: 200 });
    },
  };
  swSandbox.self = swSandbox;
  vm.createContext(swSandbox);
  vm.runInContext(swSource, swSandbox, { filename: "web/sw.js#phase3-bench" });

  let installDone = null;
  listeners.get("install")({ waitUntil: (p) => { installDone = p; } });
  await installDone;

  const newCacheName = vm.runInContext("CACHE_NAME", swSandbox);
  const newCache = cacheStore.get(newCacheName);
  let copiedHits = 0;
  for (const u of unchangedAssets) {
    assert.ok(newCache.has(u), `unchanged ${u} must be copied into ${newCacheName}`);
    assert.equal(fetchedUrls.some((f) => f.includes(u)), false, `unchanged ${u} must NOT hit network`);
    copiedHits++;
  }
  for (const u of changedAssets) {
    assert.ok(newCache.has(u), `updated ${u} must be populated in ${newCacheName}`);
    assert.equal(fetchedUrls.some((f) => f.includes(u)), true, `updated ${u} must be fetched over network`);
  }

  let activateDone = null;
  listeners.get("activate")({ waitUntil: (p) => { activateDone = p; } });
  await activateDone;

  assert.deepEqual(deletedCaches, ["antigravity-mobile-v168"], "activate must only delete obsolete antigravity-mobile-* caches");
  assert.ok(cacheStore.has("mgy-media-cache-v1"), "activate must preserve mgy-media-cache-v1");

  console.log(
    `[bench] #11.2 sw.js incremental precache: copied=${copiedHits}/${versionedAssets.length} versioned assets locally ` +
    `(network fetches=${fetchedUrls.length}, saved ${((copiedHits / versionedAssets.length) * 100).toFixed(1)}% versioned downloads), mgy-media-cache-v1 preserved`
  );

  // 2. clearWebCache() preserves E2EE credentials + dirty offline drafts without localStorage.clear()
  const actionsSrc = readWebFile("js/actions.js");
  const cStart = actionsSrc.indexOf("const CACHE_CLEAR_PRESERVE_EXACT_KEYS = new Set([");
  const cEnd = actionsSrc.indexOf("\nasync function clearWebCache(", cStart);
  assert.ok(cStart > 0 && cEnd > cStart, "expected clearNonCriticalLocalStorage in actions.js");
  const clearCtx = { Object, Set, Array, JSON, Number, String, Boolean };
  vm.runInNewContext(actionsSrc.slice(cStart, cEnd), clearCtx, { filename: "web/js/actions.js#clear-bench" });

  let clearCalled = false;
  const store = new Map([
    ["agy_e2ee_key", "secret-aes-256"],
    ["agy_e2ee_device_id", "dev-01"],
    ["mgy_e2ee_force", "1"],
    ["mgy_roaming_drafts_v1", JSON.stringify({
      globalRev: 9,
      drafts: {
        "conv:dirty-1": { text: "unsent offline draft", dirty: true, rev: 4, updatedAt: 100 },
        "conv:clean-2": { text: "already synced", dirty: false, rev: 5, updatedAt: 90 },
      },
    })],
    ["agy_session_drafts", JSON.stringify({ "dirty-1": "unsent offline draft", "clean-2": "already synced" })],
    ["agy_stale_cache_blob", "x".repeat(4096)],
    ["mgy_temp_ui_cache", "ephemeral"],
  ]);
  const mockStorage = {
    get length() { return store.size; },
    key: (i) => Array.from(store.keys())[i] ?? null,
    getItem: (k) => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => store.set(k, String(v)),
    removeItem: (k) => store.delete(k),
    clear: () => { clearCalled = true; store.clear(); },
  };
  clearCtx.clearNonCriticalLocalStorage(mockStorage);

  assert.equal(clearCalled, false, "clearNonCriticalLocalStorage must never call localStorage.clear()");
  assert.equal(store.get("agy_e2ee_key"), "secret-aes-256");
  assert.equal(store.get("agy_e2ee_device_id"), "dev-01");
  assert.equal(store.get("mgy_e2ee_force"), "1");
  assert.equal(store.has("agy_stale_cache_blob"), false);
  assert.equal(store.has("mgy_temp_ui_cache"), false);
  const keptRoaming = JSON.parse(store.get("mgy_roaming_drafts_v1"));
  assert.equal(keptRoaming.drafts["conv:dirty-1"]?.text, "unsent offline draft");
  assert.equal(keptRoaming.drafts["conv:clean-2"], undefined, "clean synced draft should be pruned");
  const keptLegacy = JSON.parse(store.get("agy_session_drafts"));
  assert.equal(keptLegacy["dirty-1"], "unsent offline draft");
  assert.equal(keptLegacy["clean-2"], undefined, "clean synced legacy mirror should be pruned");
});

test("[regression] cd454245 + Phase 2 merge parity (asset versions, lazy loader, edit-and-resend & 16-currency FX)", () => {
  const indexHtml = readWebFile("index.html");
  const swJs = readWebFile("sw.js");
  const coreJs = readWebFile("js/core.js");
  const actionsJs = readWebFile("js/actions.js");
  const msgmenuJs = readWebFile("js/msgmenu.js");
  const uiPrefsJs = readWebFile("js/shared/ui_prefs_sync.js");
  const cockpitJs = readWebFile("js/cockpit.js");

  const swVersioned = new Set([...swJs.matchAll(/["'](\/[^"']+\?v=\d+)["']/g)].map((m) => m[1]));
  const idxVersioned = [...indexHtml.matchAll(/(?:src|href)=["'](\/[^"']+\?v=\d+)["']/g)].map((m) => m[1]);
  const lazyVersioned = [...coreJs.matchAll(/:\s*["'](\/js\/[^"']+\?v=\d+)["']/g)].map((m) => m[1]);

  assert.equal(lazyVersioned.length, 10, "LAZY_SCRIPT_URLS must declare all 10 deferred feature scripts");
  assert.deepEqual(idxVersioned.filter((u) => !swVersioned.has(u)), [], "every index.html versioned asset must be in sw.js ASSETS");
  assert.deepEqual(lazyVersioned.filter((u) => !swVersioned.has(u)), [], "every lazy script URL must be in sw.js ASSETS");
  assert.deepEqual(lazyVersioned.filter((u) => idxVersioned.includes(u)), [], "lazy scripts must stay off index.html cold-start critical path");

  // Verify cd454245 in-sheet edit-and-resend + 16-currency FX coexist cleanly with lazy loading
  assert.match(actionsJs, /const deliveryOverride = opts\?\.forceImmediate/);
  assert.match(msgmenuJs, /await window\.ensureLazyFeature\("revert_sheet"\);/);
  assert.match(msgmenuJs, /userRowEditableText\(row\)/);
  assert.match(msgmenuJs, /kind:\s*msgKind,\s*hasMediaOrFiles/);
  assert.match(uiPrefsJs, /displayCurrency:/);
  assert.match(uiPrefsJs, /localStorage\.removeItem\("mgy_display_currency"\)/);
  assert.match(cockpitJs, /window\.MgyCurrency\s*=/);
  assert.match(cockpitJs, /await window\.ensureLazyFeature\("share_card"\);/);
});
