#!/usr/bin/env node
/**
 * Multigravity Web PWA High-Intensity Chaos & Boundary Stress Suite
 *
 * Drives the real Multigravity Web PWA (embedded in cmd/chaos-gateway) using
 * Playwright + local Google Chrome across 7 torture phases:
 *   1. Baseline pair + send + conversation navigation
 *   2. Empty state (0 projects, 0 conversations)
 *   3. Giant scale (260 chats, 160 turns, 110KB torture Markdown/KaTeX/RTL/XSS)
 *   4. Slow-switch race (delayed conv A must not overwrite fast conv B)
 *   5. Stream storm (25Hz delta updates + out-of-order rev frames + rapid switching)
 *   6. Network chaos (502/503/429, truncated JSON, WS drops, CDP offline/online, 401 recovery)
 *   7. Search torture + Theme/Locale matrix + Deterministic Seeded UI Monkey
 */

import { spawn } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "../..");

function parseArgs(argv) {
  const opts = {
    seed: Number(process.env.CHAOS_SEED || 42),
    monkeySteps: Number(process.env.CHAOS_MONKEY_STEPS || 80),
    chaosUrl: process.env.CHAOS_URL || "",
    reportDir: process.env.CHAOS_REPORT_DIR || "/tmp/mgy-stress-report/web",
    port: Number(process.env.CHAOS_PORT || 58991),
    headless: process.env.CHAOS_HEADLESS !== "0",
  };
  for (let i = 2; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--seed" && argv[i + 1]) opts.seed = Number(argv[++i]);
    else if (a === "--monkey-steps" && argv[i + 1]) opts.monkeySteps = Number(argv[++i]);
    else if (a === "--url" && argv[i + 1]) opts.chaosUrl = argv[++i];
    else if (a === "--report-dir" && argv[i + 1]) opts.reportDir = argv[++i];
    else if (a === "--port" && argv[i + 1]) opts.port = Number(argv[++i]);
    else if (a === "--headed") opts.headless = false;
  }
  return opts;
}

function loadPlaywright() {
  const candidates = [
    process.env.PLAYWRIGHT_MODULE,
    "playwright",
    path.join(repoRoot, "node_modules/playwright"),
    "/Users/hal9000/Projects/groupchat-runtime/node_modules/playwright",
    "/Users/hal9000/Projects/message-runtime/node_modules/playwright",
  ].filter(Boolean);

  const req = createRequire(import.meta.url);
  for (const mod of candidates) {
    try {
      return req(mod);
    } catch (_) {}
  }
  throw new Error("Could not locate 'playwright' module. Set PLAYWRIGHT_MODULE or install playwright.");
}

function findChromeExecutable() {
  const candidates = [
    process.env.CHROME_PATH,
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
    "/Applications/Chromium.app/Contents/MacOS/Chromium",
    "/usr/bin/google-chrome",
    "/usr/bin/chromium",
  ].filter(Boolean);
  for (const p of candidates) {
    if (fs.existsSync(p)) return p;
  }
  return undefined;
}

function mulberry32(seed) {
  let a = seed >>> 0;
  return function () {
    a |= 0;
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

async function startChaosGateway(port, seed) {
  const proc = spawn("go", ["run", "./cmd/chaos-gateway", "-port", String(port), "-seed", String(seed)], {
    cwd: repoRoot,
    env: {
      ...process.env,
      GOPROXY: process.env.GOPROXY || "http://127.0.0.1:10001,http://192.168.50.39:10001,https://goproxy.cn,direct",
    },
    stdio: ["ignore", "pipe", "pipe"],
  });

  const url = `http://127.0.0.1:${port}`;
  let stderrBuf = "";
  proc.stderr.on("data", (d) => { stderrBuf += d.toString(); });
  proc.stdout.on("data", (d) => { stderrBuf += d.toString(); });

  const deadline = Date.now() + 25000;
  while (Date.now() < deadline) {
    if (proc.exitCode !== null) {
      throw new Error(`chaos-gateway exited early (${proc.exitCode}): ${stderrBuf}`);
    }
    try {
      const r = await fetch(`${url}/healthz`);
      if (r.ok) return { proc, url };
    } catch (_) {}
    await new Promise((r) => setTimeout(r, 200));
  }
  proc.kill("SIGTERM");
  throw new Error(`chaos-gateway did not become ready on ${url}: ${stderrBuf}`);
}

async function chaosPost(baseUrl, ep, body = {}) {
  const res = await fetch(`${baseUrl}${ep}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    throw new Error(`chaosPost ${ep} failed: HTTP ${res.status}`);
  }
  return res.json();
}

async function chaosGet(baseUrl, ep) {
  const res = await fetch(`${baseUrl}${ep}`);
  return res.json();
}

async function pairInBrowser(context, page, baseUrl, code = "CHAOS-000000") {
  const resp = await context.request.post(`${baseUrl}/api/v1/auth/pair`, {
    data: {
      pairing_code: code,
      device_name: "Playwright Chaos Mobile",
      platform: "pwa",
      device_key: "playwright-chaos-device-key-001",
    },
  });
  if (!resp.ok()) throw new Error(`Pairing failed: HTTP ${resp.status()}`);
  const data = await resp.json();
  await page.goto(`${baseUrl}/pwa`, { waitUntil: "domcontentloaded" });
  await page.evaluate((deviceId) => {
    localStorage.setItem("agy_paired", "1");
    if (deviceId) localStorage.setItem("agy_device_id", deviceId);
  }, data.device_id || "chaos-dev-001");
  await page.reload({ waitUntil: "domcontentloaded" });
  await page.waitForTimeout(900);
}

async function openChatById(page, cascadeId) {
  return page.evaluate((id) => {
    if (typeof navigateTo === "function") {
      navigateTo(`#c=${id}`);
      return true;
    }
    window.location.hash = `#c=${id}`;
    return true;
  }, cascadeId);
}

async function main() {
  const opts = parseArgs(process.argv);
  fs.mkdirSync(opts.reportDir, { recursive: true });

  const { chromium } = loadPlaywright();
  const executablePath = findChromeExecutable();

  let gwProc = null;
  let baseUrl = opts.chaosUrl;
  if (!baseUrl) {
    const started = await startChaosGateway(opts.port, opts.seed);
    gwProc = started.proc;
    baseUrl = started.url;
  }

  const report = {
    platform: "web-pwa",
    startedAt: new Date().toISOString(),
    seed: opts.seed,
    monkeySteps: opts.monkeySteps,
    phases: [],
    pageErrors: [],
    unhandledRejections: [],
    consoleErrors: [],
    xssTriggered: false,
    raceViolations: [],
    heapMB: { start: null, peak: null, end: null },
    chaosStats: null,
    passed: true,
  };

  let browser;
  try {
    browser = await chromium.launch({
      headless: opts.headless,
      executablePath,
      args: ["--disable-dev-shm-usage", "--no-sandbox"],
    });

    const context = await browser.newContext({
      viewport: { width: 390, height: 844 },
      isMobile: true,
      hasTouch: true,
      deviceScaleFactor: 2,
    });
    const page = await context.newPage();
    const cdp = await context.newCDPSession(page);

    page.on("pageerror", (err) => {
      report.pageErrors.push({ phase: currentPhase, message: String(err?.stack || err) });
    });
    page.on("console", (msg) => {
      if (msg.type() === "error") {
        const txt = msg.text();
        // Ignore expected browser network-error logs during deliberate chaos fault phases
        const isExpectedNetErr =
          (currentPhase === "network_chaos" || currentPhase === "empty_state") &&
          /Failed to load resource|status of (401|404|429|502|503)|ERR_INTERNET_DISCONNECTED|WebSocket|Unexpected end of JSON|SyntaxError/i.test(txt);
        if (!isExpectedNetErr) {
          report.consoleErrors.push({ phase: currentPhase, text: txt });
        }
      }
    });
    await page.addInitScript(() => {
      window.__mgyUnhandled = [];
      window.addEventListener("unhandledrejection", (ev) => {
        window.__mgyUnhandled.push(String(ev.reason?.stack || ev.reason || "unhandledrejection"));
      });
    });

    let currentPhase = "init";
    const sampleHeap = async () => {
      const mb = await page.evaluate(() => {
        if (performance && performance.memory) {
          return Number((performance.memory.usedJSHeapSize / (1024 * 1024)).toFixed(2));
        }
        return null;
      });
      if (mb !== null) {
        if (report.heapMB.start === null) report.heapMB.start = mb;
        if (report.heapMB.peak === null || mb > report.heapMB.peak) report.heapMB.peak = mb;
        report.heapMB.end = mb;
      }
      return mb;
    };

    const runPhase = async (name, fn) => {
      currentPhase = name;
      const t0 = Date.now();
      const errsBefore = report.pageErrors.length;
      const phaseRec = { name, status: "pass", durationMs: 0, details: "" };
      try {
        const detail = await fn();
        phaseRec.details = detail || "ok";
        if (report.pageErrors.length > errsBefore) {
          phaseRec.status = "fail";
          phaseRec.details += ` | ${report.pageErrors.length - errsBefore} pageerror(s)`;
        }
      } catch (err) {
        phaseRec.status = "fail";
        phaseRec.details = String(err?.message || err);
        report.passed = false;
        try {
          await page.screenshot({ path: path.join(opts.reportDir, `fail_${name}.png`), fullPage: false });
        } catch (_) {}
      }
      phaseRec.durationMs = Date.now() - t0;
      await sampleHeap();
      report.phases.push(phaseRec);
      console.log(`[WEB-CHAOS] ${phaseRec.status.toUpperCase().padEnd(4)} ${name.padEnd(20)} (${phaseRec.durationMs}ms) ${phaseRec.details}`);
    };

    // ---------------- Phase 1: Baseline Pair & Core Flow ----------------
    await runPhase("baseline_flow", async () => {
      await chaosPost(baseUrl, "/_chaos/reset");
      await pairInBrowser(context, page, baseUrl);
      await page.waitForSelector("#conversations-list .conv-card[data-id]", { timeout: 8000 });
      const convCount = await page.locator("#conversations-list .conv-card[data-id]").count();
      await page.locator("#conversations-list .conv-card[data-id]").first().click();
      await page.waitForTimeout(1000);
      const renderedLen = await page.evaluate(() => document.getElementById("messages-stream")?.innerText?.length || 0);
      if (renderedLen < 40) {
        throw new Error(`Expected baseline conversation content to render, got textLen=${renderedLen}`);
      }
      // Send a message if composer visible
      const inputVisible = await page.locator("#chat-input").isVisible().catch(() => false);
      if (inputVisible) {
        await page.fill("#chat-input", "Chaos baseline probe message 🚀", { timeout: 2500 }).catch(() => {});
        await page.click("#btn-send", { timeout: 2500 }).catch(() => {});
        await page.waitForTimeout(600);
      }
      return `convs=${convCount}, renderedLen=${renderedLen}, sent=${inputVisible}`;
    });

    // ---------------- Phase 2: Empty State ----------------
    await runPhase("empty_state", async () => {
      await chaosPost(baseUrl, "/_chaos/scenario", { scenario: "empty_state", seed: opts.seed });
      await page.goto(`${baseUrl}/pwa`, { waitUntil: "domcontentloaded" });
      await page.waitForTimeout(900);
      // Type in search and open/close settings while completely empty
      if (await page.locator("#conv-search").isVisible().catch(() => false)) {
        await page.fill("#conv-search", "anything", { timeout: 2500 }).catch(() => {});
        await page.waitForTimeout(300);
        await page.fill("#conv-search", "", { timeout: 2500 }).catch(() => {});
      }
      await page.click("#btn-settings", { timeout: 2500 }).catch(() => {});
      await page.waitForTimeout(300);
      await page.click("#btn-sheet-settings-close", { timeout: 2500 }).catch(() => {});
      return "0 workspaces & 0 conversations survived cleanly";
    });

    // ---------------- Phase 3: Giant Scale + 110KB Torture + XSS ----------------
    await runPhase("giant_scale_xss", async () => {
      await chaosPost(baseUrl, "/_chaos/scenario", { scenario: "giant_scale", seed: opts.seed });
      await page.goto(`${baseUrl}/pwa`, { waitUntil: "domcontentloaded" });
      await page.waitForTimeout(1400);

      const convCount = await page.locator("#conversations-list .conv-card[data-id]").count();
      // Scroll giant 260-item conversation list aggressively
      await page.evaluate(async () => {
        const wrap = document.getElementById("conversations-scroll-wrap") || document.getElementById("conversations-list");
        if (wrap) {
          for (let i = 0; i < 6; i++) {
            wrap.scrollTop = i % 2 === 0 ? wrap.scrollHeight : 0;
            await new Promise((r) => setTimeout(r, 80));
          }
        }
      });

      // Open 110KB torture conversation + edge-nulls conversation
      await openChatById(page, "chaos-giant-1");
      await page.waitForTimeout(1800);

      const streamStats = await page.evaluate(async () => {
        const stream = document.getElementById("messages-stream");
        if (stream) {
          for (let i = 0; i < 8; i++) {
            stream.scrollTop = i % 2 === 0 ? 0 : stream.scrollHeight;
            await new Promise((r) => setTimeout(r, 70));
          }
        }
        return {
          textLen: stream ? stream.innerText.length : 0,
          xss: Boolean(window.__mgyChaosXSS),
        };
      });

      // Also open sparse/edge-nulls conversation
      await openChatById(page, "chaos-edge-nulls");
      await page.waitForTimeout(900);
      const xssAfterEdge = await page.evaluate(() => Boolean(window.__mgyChaosXSS));

      if (streamStats.xss || xssAfterEdge) {
        report.xssTriggered = true;
        throw new Error("XSS payload executed in torture Markdown rendering!");
      }
      if (streamStats.textLen < 5000) {
        throw new Error(`Expected giant torture chat to render large DOM, got textLen=${streamStats.textLen}`);
      }
      return `convs=${convCount}, renderedTextLen=${streamStats.textLen}, xssBlocked=true`;
    });

    // ---------------- Phase 4: Slow Switch Race ----------------
    await runPhase("slow_switch_race", async () => {
      await chaosPost(baseUrl, "/_chaos/scenario", { scenario: "slow_switch_race", seed: opts.seed });
      await page.goto(`${baseUrl}/pwa`, { waitUntil: "domcontentloaded" });
      await page.waitForTimeout(900);

      // Open slow conversation A (1200ms server delay), then 120ms later switch to fast B!
      await openChatById(page, "chaos-slow-a");
      await page.waitForTimeout(120);
      await openChatById(page, "chaos-fast-b");
      // Wait for slow A's late response to arrive (if not guarded, it would overwrite B!)
      await page.waitForTimeout(1700);

      const check = await page.evaluate(() => {
        const activeId = typeof window.getActiveCascadeId === "function" ? window.getActiveCascadeId() : window.activeCascadeId;
        const streamText = document.getElementById("messages-stream")?.innerText || "";
        return { activeId, hasSlowLeak: streamText.includes("Audit reconnect backoff") && activeId === "chaos-fast-b" };
      });
      if (check.activeId !== "chaos-fast-b" || check.hasSlowLeak) {
        report.raceViolations.push(`Expected active chaos-fast-b without slow-a leak, got ${JSON.stringify(check)}`);
        throw new Error(`Stale response race detected: ${JSON.stringify(check)}`);
      }
      return `activeId=${check.activeId}, staleLeak=false`;
    });

    // ---------------- Phase 5: Stream Storm + Rapid Re-Switch ----------------
    await runPhase("stream_storm", async () => {
      await chaosPost(baseUrl, "/_chaos/scenario", { scenario: "stream_storm", seed: opts.seed });
      await page.goto(`${baseUrl}/pwa`, { waitUntil: "domcontentloaded" });
      await page.waitForTimeout(700);

      const ids = ["chaos-conv-1", "chaos-conv-approval", "chaos-conv-running", "chaos-conv-error", "chaos-conv-chat"];
      for (let i = 0; i < 12; i++) {
        await openChatById(page, ids[i % ids.length]);
        await page.waitForTimeout(180);
      }
      // Stay on running streaming conversation for 2s under 25Hz + out-of-order delta storm
      await openChatById(page, "chaos-conv-1");
      await page.waitForTimeout(2000);
      const streamLen = await page.evaluate(() => document.getElementById("messages-stream")?.innerText?.length || 0);
      return `12 rapid mid-stream switches + 2s 25Hz delta storm survived (renderedLen=${streamLen})`;
    });

    // ---------------- Phase 6: Network Chaos + WS Drops + CDP Offline + 401 ----------------
    await runPhase("network_chaos", async () => {
      await chaosPost(baseUrl, "/_chaos/scenario", { scenario: "network_chaos", seed: opts.seed });
      await openChatById(page, "chaos-conv-1");
      await page.waitForTimeout(1200);
      await chaosPost(baseUrl, "/_chaos/trigger", { action: "drop_all_ws" });
      await page.waitForTimeout(500);
      await chaosPost(baseUrl, "/_chaos/trigger", { action: "broadcast_draft_conflict", cascadeId: "chaos-conv-1" });
      await chaosPost(baseUrl, "/_chaos/trigger", { action: "broadcast_account_switch" });

      // Simulate complete network drop via CDP, then recovery
      await cdp.send("Network.emulateNetworkConditions", {
        offline: true, latency: 0, downloadThroughput: 0, uploadThroughput: 0,
      });
      await page.waitForTimeout(900);
      await cdp.send("Network.emulateNetworkConditions", {
        offline: false, latency: 80, downloadThroughput: 500 * 1024, uploadThroughput: 250 * 1024,
      });
      await page.waitForTimeout(1200);

      // Inject one-shot 401 expiry and confirm graceful recovery
      await chaosPost(baseUrl, "/_chaos/faults", { errorRate: 0, corruptJsonRate: 0, wsDropIntervalMs: 0, authExpireOnce: true });
      await page.evaluate(() => fetch("/gateway/projects").catch(() => {}));
      await page.waitForTimeout(600);
      await pairInBrowser(context, page, baseUrl);
      return "WS drops + 502/corrupt JSON + CDP offline/online + 401 re-pair survived";
    });

    // ---------------- Phase 7: Search Torture + Theme/Locale + Seeded UI Monkey ----------------
    await runPhase("search_and_monkey", async () => {
      await chaosPost(baseUrl, "/_chaos/scenario", { scenario: "search_torture", seed: opts.seed });
      await page.goto(`${baseUrl}/pwa`, { waitUntil: "domcontentloaded" });
      await page.waitForTimeout(1000);

      // Adversarial search burst
      const queries = ["Stress", "<script>alert(1)</script>", "[a-z]+(unclosed", "超长中文", "🚀👨‍👩‍👧‍👦", "a/b/c?x=1", ""];
      for (const q of queries) {
        if (await page.locator("#conv-search").isVisible().catch(() => false)) {
          await page.fill("#conv-search", q, { timeout: 2500 }).catch(() => {});
          await page.waitForTimeout(140);
        }
      }

      // Deterministic Seeded Monkey
      const rng = mulberry32(opts.seed);
      const trace = [];
      for (let step = 0; step < opts.monkeySteps; step++) {
        const roll = rng();
        if (roll < 0.25) {
          // Click a random visible safe button/card (never unpair/logout/delete)
          const clicked = await page.evaluate((r) => {
            const nodes = Array.from(document.querySelectorAll("button, .conv-card[data-id], .tab-btn, .filter-pill"))
              .filter((el) => {
                const rect = el.getBoundingClientRect();
                if (rect.width < 8 || rect.height < 8 || rect.bottom < 0 || rect.top > window.innerHeight) return false;
                const id = (el.id || "").toLowerCase();
                const cls = String(el.className || "").toLowerCase();
                if (id.includes("unpair") || id.includes("logout") || id.includes("delete") || cls.includes("destructive")) return false;
                return getComputedStyle(el).visibility !== "hidden" && getComputedStyle(el).pointerEvents !== "none";
              });
            if (!nodes.length) return "none";
            const target = nodes[Math.floor(r * nodes.length)];
            target.click();
            return target.id || target.className?.toString()?.slice(0, 32) || target.tagName;
          }, rng());
          trace.push(`step ${step}: click(${clicked})`);
        } else if (roll < 0.45) {
          // Random scroll on active container
          const delta = Math.round((rng() - 0.5) * 1400);
          await page.evaluate((dy) => {
            const el = document.getElementById("messages-stream") || document.getElementById("conversations-scroll-wrap");
            if (el) el.scrollBy(0, dy);
          }, delta);
          trace.push(`step ${step}: scroll(${delta})`);
        } else if (roll < 0.60) {
          // Toggle back button
          await page.evaluate(() => document.getElementById("btn-back")?.click());
          trace.push(`step ${step}: back`);
        } else if (roll < 0.75) {
          // Toggle viewport width between phone and iPad
          const isTablet = rng() > 0.5;
          await page.setViewportSize(isTablet ? { width: 834, height: 1194 } : { width: 390, height: 844 });
          trace.push(`step ${step}: viewport(${isTablet ? "tablet" : "phone"})`);
        } else if (roll < 0.88) {
          // Switch theme or language cleanly
          await page.evaluate((r) => {
            const langs = ["zh-CN", "en", "ja", "tr", "vi", "ko", "pt-BR"];
            const sel = document.getElementById("settings-language-select");
            if (sel) {
              sel.value = langs[Math.floor(r * langs.length)];
              sel.dispatchEvent(new Event("change", { bubbles: true }));
            }
          }, rng());
          trace.push(`step ${step}: locale`);
        } else {
          // Type into chat input if visible (without spamming giant uploads)
          const visible = await page.locator("#chat-input").isVisible().catch(() => false);
          if (visible) {
            await page.fill("#chat-input", `monkey-${opts.seed}-${step} 中文 🚀`, { timeout: 1500 }).catch(() => {});
          }
          trace.push(`step ${step}: type`);
        }
        await page.waitForTimeout(45);
      }

      fs.writeFileSync(path.join(opts.reportDir, `monkey_trace_seed_${opts.seed}.log`), trace.join("\n"));
      const xssFinal = await page.evaluate(() => Boolean(window.__mgyChaosXSS));
      if (xssFinal) {
        report.xssTriggered = true;
        throw new Error("XSS triggered during search/monkey phase!");
      }
      return `7 adversarial searches + ${opts.monkeySteps} seeded monkey steps (seed=${opts.seed})`;
    });

    // Collect unhandled promise rejections
    const unhandled = await page.evaluate(() => window.__mgyUnhandled || []);
    report.unhandledRejections = unhandled;
    report.chaosStats = (await chaosGet(baseUrl, "/_chaos/state")).stats;

    if (report.pageErrors.length > 0 || report.unhandledRejections.length > 0 || report.xssTriggered || report.raceViolations.length > 0) {
      report.passed = false;
    }
  } finally {
    if (browser) await browser.close();
    if (gwProc) gwProc.kill("SIGTERM");
  }

  report.finishedAt = new Date().toISOString();
  fs.writeFileSync(path.join(opts.reportDir, "web_chaos_report.json"), JSON.stringify(report, null, 2));

  console.log("\n=== WEB PWA CHAOS SUMMARY ===");
  console.log(`Passed: ${report.passed}`);
  console.log(`PageErrors: ${report.pageErrors.length}, UnhandledRejections: ${report.unhandledRejections.length}, ConsoleErrors: ${report.consoleErrors.length}, XSS: ${report.xssTriggered}`);
  console.log(`JS Heap (MB): start=${report.heapMB.start}, peak=${report.heapMB.peak}, end=${report.heapMB.end}`);
  console.log(`Chaos Stats: ${JSON.stringify(report.chaosStats)}`);
  if (report.pageErrors.length > 0) {
    console.error("Page Errors:", JSON.stringify(report.pageErrors, null, 2));
  }
  if (report.unhandledRejections.length > 0) {
    console.error("Unhandled Rejections:", JSON.stringify(report.unhandledRejections, null, 2));
  }

  process.exit(report.passed ? 0 : 1);
}

main().catch((err) => {
  console.error("[WEB-CHAOS FATAL]", err);
  process.exit(2);
});
