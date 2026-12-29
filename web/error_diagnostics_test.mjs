import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const diagSource = fs.readFileSync(path.join(__dirname, "js/error_diagnostics.js"), "utf8");

function loadErrorDiagnostics() {
  const sandbox = {
    console,
    Date,
    RegExp,
    Set,
    Map,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Math,
    Promise,
    Error,
    URL,
    setTimeout,
    clearTimeout,
    window: {},
    navigator: { onLine: true },
    location: { origin: "https://example.invalid" },
    document: {
      getElementById: () => null,
      createElement: () => ({}),
      body: { appendChild: () => {} },
    },
  };
  sandbox.window = sandbox;
  sandbox.t = (s) => s;
  vm.runInNewContext(diagSource, sandbox, { filename: "web/js/error_diagnostics.js" });
  return sandbox.window.ErrorDiagnostics;
}

test("formatReport wraps diagnostic as safe Agent self-heal prompt with category checks", () => {
  const ED = loadErrorDiagnostics();
  const guide = ED.diagnose({
    statusCode: 503,
    mgyError: "gateway_offline",
    rawMessage: "Gateway offline",
  });
  const report = ED.formatReport(guide, [
    { id: "net", title: "1. Network", status: "ok", detail: "Online" },
    { id: "gateway", title: "2. Gateway", status: "failed", detail: "HTTP 503", latencyMs: 142 },
  ]);

  assert.match(report, /Help me diagnose and fix this Multigravity issue/);
  assert.match(report, /never run `mgy clear`/);
  assert.match(report, /\[Multigravity Diagnostic\]/);
  assert.match(report, /Category: gateway_offline/);
  assert.match(report, /- \[FAIL\] 2\. Gateway \(142ms\): HTTP 503/);
  assert.match(report, /Suggested Agent Checks:/);
  assert.match(report, /mgy service status/);
  assert.match(report, /mgy service install/);
});

test("formatReport includes upstreamReason-specific checks for cli_missing_csrf and ls_access_denied", () => {
  const ED = loadErrorDiagnostics();

  const csrfGuide = ED.diagnose({
    statusCode: 503,
    mgyError: "upstream_not_connected",
    rawMessage: "cli_missing_csrf",
    upstreamReason: "cli_missing_csrf",
  });
  const csrfReport = ED.formatReport(csrfGuide, []);
  assert.match(csrfReport, /Upstream-Reason: cli_missing_csrf/);
  assert.match(csrfReport, /mgy -cli/);

  const deniedGuide = ED.diagnose({
    statusCode: 503,
    mgyError: "upstream_not_connected",
    rawMessage: "ls_access_denied",
    upstreamReason: "ls_access_denied",
  });
  const deniedReport = ED.formatReport(deniedGuide, []);
  assert.match(deniedReport, /Upstream-Reason: ls_access_denied/);
  assert.match(deniedReport, /mismatched privileges/);
});

test("formatReport redacts bearer tokens, query secrets, headers, and relay SIDs", () => {
  const ED = loadErrorDiagnostics();
  const guide = ED.diagnose({
    statusCode: 401,
    mgyError: "auth_expired",
    rawMessage:
      "GET https://r-a1b2c3d4.tw2.multigravity.app/api?token=supersecret123&pk=pubval999 Authorization: Bearer eyJhbGciOiJIUzI1NiJ9",
  });
  const report = ED.formatReport(guide, [
    {
      id: "gateway",
      title: "2. Gateway",
      status: "failed",
      detail: "Host https://r-deadbeef.hk1.multigravity.app X-Mgy-Token: leakedtok",
    },
  ]);

  assert.doesNotMatch(report, /supersecret123/);
  assert.doesNotMatch(report, /pubval999/);
  assert.doesNotMatch(report, /eyJhbGciOiJIUzI1NiJ9/);
  assert.doesNotMatch(report, /r-a1b2c3d4\./);
  assert.doesNotMatch(report, /r-deadbeef\./);
  assert.doesNotMatch(report, /leakedtok/);
  assert.match(report, /r-\[REDACTED\]\.tw2\.multigravity\.app/);
  assert.match(report, /r-\[REDACTED\]\.hk1\.multigravity\.app/);
  assert.match(report, /token=\[REDACTED\]/);
  assert.match(report, /pk=\[REDACTED\]/);
  assert.match(report, /mgy pair/);
});

test("403 file access restricted maps to file_access_restricted instead of auth_expired", () => {
  const ED = loadErrorDiagnostics();
  const legacyGuide = ED.diagnose({
    statusCode: 403,
    rawMessage: "access to file is restricted",
  });
  assert.equal(legacyGuide.category, "file_access_restricted");
  assert.equal(legacyGuide.severity, "warning");
  assert.equal(legacyGuide.showsLinkDiagnostics, false);

  const structuredGuide = ED.diagnose({
    statusCode: 403,
    mgyError: "file_access_restricted",
    rawMessage: "HTTP 403",
  });
  assert.equal(structuredGuide.category, "file_access_restricted");

  const report = ED.formatReport(legacyGuide, []);
  assert.match(report, /Category: file_access_restricted/);
  assert.match(report, /do NOT re-pair/);
  assert.doesNotMatch(report, /mgy pair/);
});

test("413 relay_response_too_large shows dedicated shared-bandwidth relay limit guide", () => {
  const ED = loadErrorDiagnostics();
  const guide = ED.diagnose({
    statusCode: 413,
    mgyError: "relay_response_too_large",
    rawMessage: "文件超过中继 64MB 限制",
  });
  assert.equal(guide.category, "payload_too_large");
  assert.equal(guide.severity, "warning");
  assert.equal(guide.title, "文件超过中继 64MB 限制");
  assert.match(guide.summary, /免费中继节点带宽资源有限/);
  assert.ok(Array.isArray(guide.checks) && guide.checks.length === 3);
  assert.match(guide.checks[0], /局域网直连/);
  assert.match(guide.checks[1], /Tailscale/);
  assert.doesNotMatch(guide.checks[0], /图片数量/);

  // Generic LAN 413 payload_too_large keeps standard upload hint.
  const genericGuide = ED.diagnose({
    statusCode: 413,
    mgyError: "payload_too_large",
    rawMessage: "request body too large",
  });
  assert.equal(genericGuide.category, "payload_too_large");
  assert.equal(genericGuide.title, "文件或请求体积超出上限");

  // Localized string-only fallbacks for ru/es/de/fr/id/th/it/pl/ar 64MB relay limit & network_unavailable
  for (const msg of [
    "Файл превышает лимит Relay 64 МБ.",
    "Файл превышает лимит релея 64 МБ.",
    "Файл превышает лимит ретрансляции 64 МБ.",
    "El archivo supera el límite de 64 MB del relay.",
    "Die Datei überschreitet das 64-MB-Relay-Limit.",
    "Le fichier dépasse la limite Relay de 64 Mo.",
    "File melebihi batas relay 64 MB.",
    "File melebihi batas transfer relay 64 MB.",
    "ไฟล์มีขนาดเกินขีดจำกัด Relay 64 MB",
    "Il file supera il limite Relay di 64 MB.",
    "Plik przekracza limit Relay 64 MB.",
    "يتجاوز الملف حد Relay البالغ 64 MB.",
    "Файл перевищує ліміт Relay 64 МБ.",
    "Файл перевищує ліміт Relay у 64 МБ.",
    "הקובץ חורג ממגבלת ה-Relay של 64 MB.",
    "הקובץ חורג ממגבלת 64 MB של ה-Relay.",
    "Fail melebihi had Relay 64 MB.",
  ]) {
    const g = ED.diagnose({ statusCode: 413, rawMessage: msg });
    assert.equal(g.category, "payload_too_large", `Expected payload_too_large for: ${msg}`);
    assert.equal(g.title, "文件超过中继 64MB 限制", `Expected 64MB relay guide for: ${msg}`);
  }
  for (const msg of [
    "Не удалось подключиться к шлюзу",
    "Сетевое соединение прервано",
    "Sin conexión a la red",
    "No se puede conectar con el Gateway",
    "Keine Verbindung zum Gateway",
    "Netzwerkverbindung unterbrochen",
    "Impossible de se connecter au Gateway",
    "Connexion réseau interrompue",
    "Tidak dapat terhubung ke gateway",
    "Koneksi jaringan terputus",
    "ไม่สามารถเชื่อมต่อกับ Gateway ได้",
    "การเชื่อมต่อเครือข่ายขาดหาย",
    "Impossibile connettersi al Gateway",
    "Connessione di rete interrotta",
    "Nie można połączyć z Gateway",
    "Połączenie sieciowe zostało przerwane",
    "تعذر الاتصال بـ Gateway",
    "انقطع اتصال الشبكة",
    "Не вдалося підключитися до шлюзу",
    "Мережеве з’єднання перервано",
    "לא ניתן להתחבר ל-Gateway",
    "חיבור הרשת נותק",
    "Tidak dapat menyambung ke Gateway",
    "Sambungan rangkaian terputus",
  ]) {
    const g = ED.diagnose({ rawMessage: msg });
    assert.equal(g.category, "network_unavailable", `Expected network_unavailable for: ${msg}`);
  }
});

test("buildHttpError sets structured isTimeout/code on 502/504/524 and isTimeoutError covers all 20 locales", () => {
  const ED = loadErrorDiagnostics();

  for (const status of [502, 504, 522, 524]) {
    const err = ED.buildHttpError({ status, statusText: "Timeout", headers: new Map() }, { error: "upstream wait" }, "SendUserCascadeMessage");
    assert.equal(err.isTimeout, true, `HTTP ${status} must set err.isTimeout = true`);
    assert.equal(err.code, "gateway_timeout", `HTTP ${status} must set err.code = gateway_timeout`);
    assert.equal(ED.isTimeoutError(err), true);
  }

  const err500 = ED.buildHttpError({ status: 500, statusText: "Internal Server Error", headers: new Map() }, { error: "db failure" }, "SendUserCascadeMessage");
  assert.notEqual(err500.isTimeout, true);
  assert.equal(ED.isTimeoutError(err500), false);

  const abortErr = new Error("The operation was aborted");
  abortErr.name = "AbortError";
  assert.equal(ED.isTimeoutError(abortErr), true);

  const localizedSamples = [
    "Command reached the server, but response timed out",
    "网关响应超时或链路波动",
    "閘道回應逾時或連線波動",
    "ゲートウェイ応答タイムアウト・回線不安定",
    "게이트웨이 시간 초과 또는 불안정한 연결",
    "Tempo limite do gateway ou conexão instável",
    "Ağ geçidi zaman aşımı veya kararsız bağlantı",
    "Gateway quá thời gian chờ hoặc kết nối không ổn định",
    "Превышено время ожидания шлюза или нестабильное соединение",
    "Tiempo de espera agotado del gateway o conexión inestable",
    "Gateway-Zeitüberschreitung oder instabile Verbindung",
    "Délai d'attente du Gateway expiré ou liaison instable",
    "Gateway habis waktu atau tautan tidak stabil",
    "Gateway หมดเวลาตอบกลับหรือการเชื่อมต่อไม่เสถียร",
    "Timeout del Gateway o connessione instabile",
    "Przekroczono limit czasu Gateway lub niestabilne połączenie",
    "انتهت مهلة Gateway أو الاتصال غير مستقر",
    "Перевищено час очікування шлюзу або нестабільне з’єднання",
    "Час очікування шлюзу вичерпано або нестабільне з'єднання",
    "פג זמן ההמתנה של ה-Gateway או שהחיבור אינו יציב",
    "תם הזמן לתגובת ה-Gateway או שהחיבור אינו יציב",
    "Masa menunggu Gateway tamat atau sambungan tidak stabil",
    "Gateway tamat masa atau pautan tidak stabil",
  ];
  for (const sample of localizedSamples) {
    assert.equal(ED.isTimeoutError(sample), true, `Expected timeout match for: ${sample}`);
    const g = ED.diagnose({ rawMessage: sample });
    assert.equal(g.category, "network_unavailable", `Expected network_unavailable for localized timeout: ${sample}`);
  }
});

test("formatReport redacts relay tokens, OAuth tokens, JWTs, API keys, CLI token flags, and email local-parts", () => {
  const ED = loadErrorDiagnostics();
  const guide = ED.diagnose({
    statusCode: 401,
    mgyError: "auth_expired",
    rawMessage: "relay=mgyr1.abcdef123456.sig999 tok_live_secret987654 ya29.a0AfH6SM_REAL_ACCESS_TOKEN 1//04abcDEF_REAL_REFRESH_TOKEN",
  });
  const report = ED.formatReport(guide, [
    {
      id: "h1",
      title: "1. JWT & API Keys",
      status: "failed",
      detail: "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV sk-proj-secret123456789 rk-live-secret123456789 pk-live-secret123456789 AIzaSyDummyKey1234567890abcd",
    },
    {
      id: "h2",
      title: "2. GitHub, CLI & Email",
      status: "failed",
      detail: "ghp_secretGitHubToken123456 gho_oauthGitHubToken123456 --csrf_token cliSecretVal123 --relay-token=cliEqSecret456 account alice.smith@example.com failed",
    },
  ]);

  for (const secret of [
    "mgyr1.abcdef123456",
    "tok_live_secret987654",
    "ya29.a0AfH6SM_REAL_ACCESS_TOKEN",
    "1//04abcDEF_REAL_REFRESH_TOKEN",
    "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9",
    "sk-proj-secret123456789",
    "rk-live-secret123456789",
    "pk-live-secret123456789",
    "AIzaSyDummyKey1234567890abcd",
    "ghp_secretGitHubToken123456",
    "gho_oauthGitHubToken123456",
    "cliSecretVal123",
    "cliEqSecret456",
    "alice.smith@example.com",
  ]) {
    assert.equal(report.includes(secret), false, `formatReport leaked secret: ${secret}`);
  }
  assert.match(report, /a\*\*\*@example\.com/);

  const safeGuide = ED.diagnoseError(
    "load icon@2x.png git@github.com:org/repo --api-key secKey999 --password 'space pass' --csrf csrfVal888",
    "check"
  );
  const safeReport = ED.formatReport(safeGuide, []);
  assert.ok(safeReport.includes("icon@2x.png"), "Retina filename must remain intact");
  assert.ok(safeReport.includes("git@github.com"), "git SSH address must remain intact");
  assert.equal(safeReport.includes("secKey999"), false, "--api-key must be redacted");
  assert.equal(safeReport.includes("space pass"), false, "quoted --password must be redacted");
  assert.equal(safeReport.includes("csrfVal888"), false, "--csrf must be redacted");
});

test("429 tunnel_quota_exceeded returns dedicated 24h public relay traffic cap guide and tunnel_ip_busy/tunnel_rate_limited stay rate_limited", () => {
  const ED = loadErrorDiagnostics();

  const quotaGuide = ED.diagnose({
    statusCode: 429,
    mgyError: "tunnel_quota_exceeded",
    rawMessage: "HTTP 429 tunnel_quota_exceeded",
  });
  assert.equal(quotaGuide.category, "rate_limited");
  assert.equal(quotaGuide.severity, "warning");
  assert.equal(quotaGuide.title, "公网中继 24 小时流量已达上限");
  assert.match(quotaGuide.summary, /防滥用硬顶/);
  assert.equal(quotaGuide.primaryAction, "dismiss");
  assert.equal(quotaGuide.showsLinkDiagnostics, true);
  assert.ok(Array.isArray(quotaGuide.checks) && quotaGuide.checks.length === 2);
  assert.match(quotaGuide.checks[0], /局域网 Wi-Fi 直连/);
  assert.match(quotaGuide.checks[1], /自建中继/);

  for (const code of ["tunnel_ip_busy", "tunnel_rate_limited"]) {
    const busyGuide = ED.diagnose({ statusCode: 429, mgyError: code, rawMessage: `HTTP 429 ${code}` });
    assert.equal(busyGuide.category, "rate_limited");
    assert.equal(busyGuide.severity, "warning");
    assert.notEqual(busyGuide.title, "公网中继 24 小时流量已达上限");
  }
});

test("Issue #173: probeUpstreamLaunchCapability and launchUpstreamAndWait handle connected, desktop/cli launch, and failure reasons", async () => {
  const fetchCalls = [];
  let mockFetchImpl = async () => ({ ok: false, status: 500, json: async () => ({}) });

  const sandbox = {
    window: { location: { href: "https://example.test/" } },
    document: {
      addEventListener() {},
      getElementById() { return null; }
    },
    navigator: { onLine: true },
    fetch: (url, init) => {
      fetchCalls.push({ url, method: init?.method || "GET" });
      return mockFetchImpl(url, init);
    },
    setTimeout: (fn) => { fn(); return 0; },
    clearTimeout() {},
    Date,
    console,
    URL,
    Promise,
  };
  sandbox.window.document = sandbox.document;
  sandbox.t = (s) => s;
  vm.createContext(sandbox);
  vm.runInContext(diagSource, sandbox, { filename: "web/js/error_diagnostics.js" });
  const ED = sandbox.window.ErrorDiagnostics;

  // 1. Connected -> alreadyConnected=true, canLaunch=false
  mockFetchImpl = async () => ({
    ok: true,
    json: async () => ({ status: "connected", upstream: { is_healthy: true, port: 54321 }, can_launch_upstream: true }),
  });
  let cap = await ED.probeUpstreamLaunchCapability();
  assert.deepEqual({ ...cap }, { canLaunch: false, target: "", alreadyConnected: true, reason: "" });

  // 2. Disconnected + antigravity_not_running + can_launch_upstream -> canLaunch=true, target=cli
  mockFetchImpl = async () => ({
    ok: true,
    json: async () => ({ status: "disconnected", upstream_reason: "antigravity_not_running", can_launch_upstream: true, launch_target: "cli" }),
  });
  cap = await ED.probeUpstreamLaunchCapability();
  assert.deepEqual({ ...cap }, { canLaunch: true, target: "cli", alreadyConnected: false, reason: "antigravity_not_running" });

  // 3. Disconnected + ls_access_denied -> never offers launch
  mockFetchImpl = async () => ({
    ok: true,
    json: async () => ({ status: "disconnected", upstream_reason: "ls_access_denied", can_launch_upstream: true, launch_target: "desktop" }),
  });
  cap = await ED.probeUpstreamLaunchCapability();
  assert.equal(cap.canLaunch, false);
  assert.equal(cap.reason, "ls_access_denied");

  // 4. launchUpstreamAndWait: launching -> ls_not_ready -> connected
  const statuses = [];
  let statusPollCount = 0;
  mockFetchImpl = async (url, init) => {
    if (url === "/gateway/upstream/launch" && init?.method === "POST") {
      return { ok: true, json: async () => ({ ok: true, status: "launching", target: "desktop" }) };
    }
    statusPollCount += 1;
    if (statusPollCount === 1) {
      return { ok: true, json: async () => ({ status: "disconnected", upstream_reason: "ls_not_ready" }) };
    }
    return { ok: true, json: async () => ({ status: "connected", upstream: { is_healthy: true } }) };
  };
  const resOk = await ED.launchUpstreamAndWait({
    targetHint: "desktop",
    onStatus: (s) => statuses.push(s),
  });
  assert.equal(resOk.ok, true);
  assert.equal(resOk.status, "connected");
  assert.equal(statuses[0], "正在启动电脑端 Antigravity...");
  assert.equal(statuses[1], "已启动，等待服务就绪...");

  // 5. launchUpstreamAndWait: permission isolation detected during poll aborts promptly
  mockFetchImpl = async (url, init) => {
    if (url === "/gateway/upstream/launch" && init?.method === "POST") {
      return { ok: true, json: async () => ({ ok: true, status: "launching", target: "desktop" }) };
    }
    return { ok: true, json: async () => ({ status: "disconnected", upstream_reason: "ls_access_denied" }) };
  };
  const resDenied = await ED.launchUpstreamAndWait({ targetHint: "desktop" });
  assert.equal(resDenied.ok, false);
  assert.match(resDenied.message, /权限隔离/);

  // 6. stopUpstreamAndWait: graceful stop success
  const stopStatuses = [];
  mockFetchImpl = async (url, init) => {
    if (url === "/gateway/upstream/stop" && init?.method === "POST") {
      return { ok: true, json: async () => ({ ok: true, status: "stopped", target: "desktop", message: "Antigravity quit cleanly" }) };
    }
    throw new Error(`unexpected fetch ${url}`);
  };
  const stopOk = await ED.stopUpstreamAndWait({
    targetHint: "desktop",
    onStatus: (s) => stopStatuses.push(s),
  });
  assert.equal(stopOk.ok, true);
  assert.equal(stopOk.status, "stopped");
  assert.equal(stopStatuses[0], "正在退出电脑端 Antigravity...");

  // 7. stopUpstreamAndWait: blocked by active tasks (409)
  mockFetchImpl = async (url, init) => {
    if (url === "/gateway/upstream/stop" && init?.method === "POST") {
      return { ok: false, json: async () => ({ ok: false, code: "active_tasks_running", message: "Blocked quitting because 1 task is running" }) };
    }
    throw new Error(`unexpected fetch ${url}`);
  };
  const stopBusy = await ED.stopUpstreamAndWait({ targetHint: "desktop" });
  assert.equal(stopBusy.ok, false);
  assert.equal(stopBusy.code, "active_tasks_running");
  assert.match(stopBusy.message, /1 task/);

  // 8. stopUpstreamAndWait: singleflight 202 stopping polls until disconnected
  let stopPolls = 0;
  mockFetchImpl = async (url, init) => {
    if (url === "/gateway/upstream/stop" && init?.method === "POST") {
      return { ok: true, json: async () => ({ ok: true, status: "stopping", target: "cli" }) };
    }
    stopPolls += 1;
    if (stopPolls === 1) {
      return { ok: true, json: async () => ({ status: "connected", upstream: { is_healthy: true } }) };
    }
    return { ok: true, json: async () => ({ status: "disconnected", upstream_reason: "antigravity_not_running" }) };
  };
  const stopPolled = await ED.stopUpstreamAndWait({ targetHint: "cli" });
  assert.equal(stopPolled.ok, true);
  assert.equal(stopPolled.status, "stopped");
  assert.equal(stopPolls, 2);
});

test("429 e2ee_decrypt_rate_limited returns dedicated E2EE protection guide (never model quota), e2ee_open_decrypt_failed maps to auth_expired, and e2ee_rpc_busy/ws_handshake_busy map to channel busy", () => {
  const ED = loadErrorDiagnostics();

  const decryptRlGuide = ED.diagnose({
    statusCode: 429,
    mgyError: "e2ee_decrypt_rate_limited",
    rawMessage: "HTTP 429 [e2ee_decrypt_rate_limited]",
  });
  assert.equal(decryptRlGuide.category, "rate_limited");
  assert.equal(decryptRlGuide.severity, "warning");
  assert.equal(decryptRlGuide.title, "端到端加密触发临时保护");
  assert.match(decryptRlGuide.summary, /非模型额度受限/);
  assert.equal(decryptRlGuide.primaryAction, "dismiss");
  assert.equal(decryptRlGuide.showsLinkDiagnostics, true);
  assert.ok(Array.isArray(decryptRlGuide.checks) && decryptRlGuide.checks.length === 3);
  assert.match(decryptRlGuide.checks[0], /60 秒/);
  assert.match(decryptRlGuide.checks[2], /mgy pair/);

  // Also works when passed only via raw string containing [e2ee_decrypt_rate_limited]
  const fromRaw = ED.diagnoseError("列表同步失败：HTTP 429 [e2ee_decrypt_rate_limited]");
  assert.equal(fromRaw.title, "端到端加密触发临时保护");

  // Agent diagnostic report must NOT tell agent "instead of changing gateway pairing config"
  const report = ED.formatReport(decryptRlGuide, []);
  assert.match(report, /NOT an upstream model quota/i);
  assert.match(report, /mgy pair/);
  assert.equal(report.includes("instead of changing gateway pairing config"), false);

  // e2ee_open_decrypt_failed maps to auth_expired
  const openFailGuide = ED.diagnose({
    statusCode: 1008,
    mgyError: "e2ee_open_decrypt_failed",
    rawMessage: "e2ee_open_decrypt_failed",
  });
  assert.equal(openFailGuide.category, "auth_expired");

  // e2ee_rpc_busy & ws_handshake_busy map to transient channel busy, NOT model quota
  for (const code of ["e2ee_rpc_busy", "ws_handshake_busy"]) {
    const busyGuide = ED.diagnose({ statusCode: 429, mgyError: code, rawMessage: `HTTP 429 ${code}` });
    assert.equal(busyGuide.category, "rate_limited");
    assert.equal(busyGuide.title, "中继通道并发已满");
  }
});

test("400 gateway local validation codes map to gateway_validation instead of upstream request_rejected", () => {
  const ED = loadErrorDiagnostics();

  const err = ED.buildHttpError(
    { status: 400, statusText: "Bad Request", headers: new Map() },
    { code: "invalid_sidecar_id", error: "无效的 sidecarId" },
    "/gateway/automations/manage"
  );
  assert.equal(err.guide.category, "gateway_validation");
  assert.equal(err.guide.title, "请求参数未通过网关校验");
  assert.equal(err.guide.summary, "无效的 sidecarId");
  assert.equal(err.guide.primaryAction, "dismiss");
  assert.equal(err.guide.showsLinkDiagnostics, false);
  assert.match(err.message, /请求参数未通过网关校验/);
  assert.match(err.message, /无效的 sidecarId/);
  assert.doesNotMatch(err.message, /Antigravity 拒绝/);

  // Re-diagnosing bracketed or raw coded errors stays gateway_validation
  for (const code of ["invalid_sidecar_id", "invalid_log_filename", "cron_malformed", "unsupported_action", "invalid_request"]) {
    const g = ED.diagnose({ statusCode: 400, mgyError: code, rawMessage: `HTTP 400 [${code}]` });
    assert.equal(g.category, "gateway_validation", `Expected gateway_validation for ${code}`);
    assert.equal(g.title, "请求参数未通过网关校验");
  }

  // Legacy gateway 400 without structured code
  const legacyGuide = ED.diagnose({ statusCode: 400, rawMessage: "invalid sidecarId" });
  assert.equal(legacyGuide.category, "gateway_validation");

  // Upstream 400 and invalid_request_error must still map to request_rejected
  const upstreamGuide = ED.diagnose({
    statusCode: 400,
    mgyError: "upstream_invalid_argument",
    rawMessage: "upstream error (HTTP 400): invalid sidecarId",
  });
  assert.equal(upstreamGuide.category, "request_rejected");
  assert.equal(upstreamGuide.title, "当前请求被 Antigravity 拒绝");

  const tokenBoundaryGuide = ED.diagnose({
    statusCode: 400,
    rawMessage: "upstream provider returned invalid_request_error: bad param",
  });
  assert.equal(tokenBoundaryGuide.category, "request_rejected");

  const report = ED.formatReport(err.guide, []);
  assert.match(report, /Category: gateway_validation/);
  assert.match(report, /NOT upstream Antigravity/);
});

test("upstream model stream idle timeout and network errors separate from local gateway network_unavailable", () => {
  const ED = loadErrorDiagnostics();
  const rawStreamTimeout =
    "API error (attempt 1/9): request failed: stream idle timeout (5m0s): context deadline exceeded";

  // 1. Direct diagnose() and diagnoseChatError() classify stream idle timeout as upstream_stream_timeout
  const directGuide = ED.diagnose({ rawMessage: rawStreamTimeout });
  assert.equal(directGuide.category, "upstream_stream_timeout");
  assert.equal(directGuide.severity, "warning");
  assert.equal(directGuide.title, "上游模型流式响应超时");
  assert.equal(directGuide.showsLinkDiagnostics, false);
  assert.ok(directGuide.checks.some((c) => c.includes("TUN")));
  assert.ok(directGuide.checks.some((c) => c.includes("/compact")));

  const streamReport = ED.formatReport(directGuide, []);
  assert.match(streamReport, /Category: upstream_stream_timeout/);
  assert.match(streamReport, /TUN/);
  assert.match(streamReport, /\/compact/);
  assert.match(streamReport, /reasoning effort/);
  assert.equal(streamReport.includes("58900"), false, "Upstream stream timeout report must not blame port 58900");
  assert.equal(streamReport.includes("mgy lan status"), false, "Upstream stream timeout report must not ask for mgy lan status");
  assert.equal(streamReport.includes("/healthz"), false, "Upstream stream timeout report must not ask for local healthz");

  // 2. diagnoseChatBubbleError handles both new upstream_stream_timeout and legacy network_error kind
  const bubbleNew = ED.diagnoseChatBubbleError("upstream_stream_timeout", rawStreamTimeout);
  assert.equal(bubbleNew.category, "upstream_stream_timeout");
  assert.equal(bubbleNew.showsLinkDiagnostics, false);

  const bubbleLegacy = ED.diagnoseChatBubbleError("network_error", rawStreamTimeout);
  assert.equal(bubbleLegacy.category, "upstream_stream_timeout");

  const chatBannerGuide = ED.diagnoseChatError(rawStreamTimeout, {
    isTrajectoryError: true,
    errorKind: "network_error",
  });
  assert.equal(chatBannerGuide.category, "upstream_stream_timeout");
  assert.match(chatBannerGuide.technicalDetail, /Web/);

  // 3. Upstream model API EOF / TLS / dial tcp errors classify as upstream_model_network
  const upstreamEof =
    'API error (attempt 1/9): request failed: Post "https://daily-cloudcode-pa.googleapis.com/v1internal:streamGenerateContent?alt=sse": Post "https://oauth2.googleapis.com/token": EOF';
  const eofGuide = ED.diagnose({ rawMessage: upstreamEof });
  assert.equal(eofGuide.category, "upstream_model_network");
  assert.equal(eofGuide.title, "电脑端访问模型网络异常");
  assert.equal(eofGuide.showsLinkDiagnostics, false);

  const bubbleNet = ED.diagnoseChatBubbleError("network_error", "dial tcp 142.250.1.1:443: connection refused");
  assert.equal(bubbleNet.category, "upstream_model_network");
  assert.equal(bubbleNet.showsLinkDiagnostics, false);
  const netReport = ED.formatReport(bubbleNet, []);
  assert.match(netReport, /Category: upstream_model_network/);
  assert.equal(netReport.includes("58900"), false);
  assert.equal(netReport.includes("mgy lan status"), false);

  // 4. Genuine browser -> local gateway errors still classify as network_unavailable / gateway_timeout with 58900 checks
  const localFetchErr = ED.diagnose({ rawMessage: "TypeError: Failed to fetch" });
  assert.equal(localFetchErr.category, "network_unavailable");
  assert.equal(localFetchErr.showsLinkDiagnostics, true);
  const localReport = ED.formatReport(localFetchErr, []);
  assert.match(localReport, /58900/);
  assert.match(localReport, /mgy lan status/);

  const gateway502 = ED.diagnose({
    statusCode: 502,
    mgyError: "upstream_proxy_error",
    rawMessage: "context deadline exceeded",
  });
  assert.equal(gateway502.category, "gateway_timeout");
  assert.equal(gateway502.showsLinkDiagnostics, true);
});

test("404 file_not_found and hub_file_not_found_nodes map to file_not_found instead of conversation not_found", () => {
  const ED = loadErrorDiagnostics();

  const fileGuide = ED.diagnose({
    statusCode: 404,
    mgyError: "file_not_found",
    rawMessage: "file not found",
  });
  assert.equal(fileGuide.category, "file_not_found");
  assert.equal(fileGuide.severity, "warning");
  assert.equal(fileGuide.title, "未找到目标文件");
  assert.equal(fileGuide.showsLinkDiagnostics, false);

  const hubGuide = ED.diagnose({
    statusCode: 404,
    mgyError: "hub_file_not_found_nodes",
    rawMessage: "file not found on any online node",
  });
  assert.equal(hubGuide.category, "file_not_found");

  const legacyGuide = ED.diagnose({
    statusCode: 404,
    rawMessage: "file not found",
  });
  assert.equal(legacyGuide.category, "file_not_found");

  const report = ED.formatReport(fileGuide, []);
  assert.match(report, /Category: file_not_found/);
  assert.match(report, /do NOT re-pair/);

  const conv404 = ED.diagnose({
    statusCode: 404,
    mgyError: "upstream_not_found",
    rawMessage: "trajectory has been deleted",
  });
  assert.equal(conv404.category, "not_found");
  assert.equal(conv404.title, "未找到目标会话或接口");
});
