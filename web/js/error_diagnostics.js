// Unified client-side error diagnostics, troubleshooting UI, and 4-hop link probe.
// Parity with iOS (ErrorDiagnostics.swift) and Android (ErrorDiagnostics.kt).
(function () {
  "use strict";

  const KNOWN_CODES = [
    "upstream_not_connected",
    "gateway_offline",
    "relay_capacity_full",
    "gateway_unreachable",
    "tunnel_busy",
    "tunnel_ip_busy",
    "tunnel_rate_limited",
    "tunnel_quota_exceeded",
    "upstream_context_overflow",
    "upstream_five_hour_limit",
    "upstream_rate_limited",
    "gemini_api_key_error",
    "upstream_auth_expired",
    "upstream_invalid_argument",
    "upstream_failed_precondition",
    "upstream_not_found",
    "upstream_proxy_error",
    "upstream_stream_timeout",
    "upstream_model_network",
    "invalid_attachments",
    "invalid_image",
    "invalid_slash_command",
    "invalid_cascade_id",
    "invalid_inner_request",
    "e2ee_replay_required",
    "e2ee_replay_invalid_id",
    "e2ee_replay_clock_skew",
    "e2ee_decrypt_failed",
    "e2ee_open_decrypt_failed",
    "e2ee_decrypt_rate_limited",
    "e2ee_rpc_busy",
    "ws_handshake_busy",
    "pair_rate_limited",
    "unknown_e2ee_device",
    "e2ee_required",
    "payload_too_large",
    "too_large",
    "relay_response_too_large",
    "preview_limit_exceeded",
    "download_limit_exceeded",
    "marketplace_disabled",
    "marketplace_disabled_by_admin",
    "admin_policy_blocked",
    "file_access_restricted",
    "file_not_found",
    "hub_file_not_found_nodes",
    "unknown_host"
  ];

  const GATEWAY_VALIDATION_CODES = new Set([
    "invalid_sidecar_id",
    "sidecar_id_required",
    "invalid_log_filename",
    "invalid_json",
    "invalid_request",
    "missing_body",
    "read_body_failed",
    "unsupported_action",
    "cron_empty",
    "cron_malformed",
    "prompt_empty",
    "plugin_id_required",
    "grant_empty",
    "ids_empty",
    "cascade_id_required",
    "invalid_scope_key",
    "invalid_coordinator_id",
    "worker_name_required",
    "invalid_worker_name",
    "invalid_target_conv",
    "feedback_empty",
    "uri_or_cascade_required",
    "invalid_attachment_id",
    "invalid_artifact_path",
    "invalid_voice_path",
    "templates_required"
  ]);

  const TIMEOUT_HTTP_STATUSES = new Set([502, 504, 522, 524]);
  const TIMEOUT_PHRASES = [
    // en
    "timeout", "timed out", "deadline exceeded", "context deadline", "reached the server",
    // zh-Hans
    "超时", "送达服务器",
    // zh-Hant
    "逾時", "送達伺服器",
    // ja
    "タイムアウト", "サーバーに届き",
    // ko
    "시간 초과", "시간이 초과", "서버에 도달",
    // pt-BR
    "tempo limite", "tempo esgotado", "expirou", "chegou ao servidor",
    // tr
    "zaman aşım", "sunucuya ulaştı",
    // vi
    "quá thời gian", "hết thời gian", "đã tới máy chủ",
    // ru
    "время ожидания", "таймаут", "истекло время", "дошла до сервера", "доставлена на сервер",
    // es
    "tiempo de espera", "tiempo agotado", "expiró", "llegó al servidor",
    // de
    "zeitüberschreitung", "abgelaufen", "server erreicht",
    // fr
    "délai dépassé", "délai d'attente", "délai expiré", "expiré", "atteint le serveur",
    // id
    "batas waktu", "waktu habis", "habis waktu", "mencapai server", "sampai di server",
    // th
    "หมดเวลา", "เกินกำหนดเวลา", "ถึงเซิร์ฟเวอร์แล้ว",
    // it
    "tempo scaduto", "scaduto", "raggiunto il server",
    // pl
    "przekroczono limit czasu", "upłynął limit czasu", "limit czasu", "dotarło do serwera", "dotarła do serwera", "dotarł do serwera",
    // ar
    "انتهت المهلة", "انتهت مهلة", "نفدت المهلة", "وصل الأمر إلى الخادم", "وصلت الرسالة إلى الخادم", "وصل الطلب إلى الخادم",
    // uk
    "час очікування", "вийшов час", "дійшла до сервера", "доставлено на сервер", "команда надійшла на сервер", "запит надійшов на сервер",
    // he
    "תם הזמן", "פג הזמן", "פג זמן", "זמן קצוב", "פג תוקף הזמן", "הגיעה לשרת", "הגיע לשרת", "הפקודה הגיעה לשרת", "הבקשה הגיעה לשרת",
    // ms
    "tamat masa", "masa tamat", "masa menunggu", "had masa tamat", "sampai ke pelayan", "mencapai pelayan"
  ];

  function isTimeoutMessage(raw) {
    const lower = String(raw || "").toLowerCase();
    if (!lower) return false;
    for (const phrase of TIMEOUT_PHRASES) {
      if (lower.includes(phrase)) return true;
    }
    return false;
  }

  function isTimeoutError(errOrMsg) {
    if (!errOrMsg) return false;
    if (typeof errOrMsg === "object") {
      if (errOrMsg.isTimeout === true) return true;
      const code = String(errOrMsg.code || errOrMsg.mgyError || "").trim().toLowerCase();
      if (code === "gateway_timeout" || code === "timeout") return true;
      const sc = Number(errOrMsg.statusCode || errOrMsg.status || 0);
      if (TIMEOUT_HTTP_STATUSES.has(sc)) return true;
      const name = String(errOrMsg.name || "");
      if (name === "TimeoutError" || name === "AbortError") return true;
      return isTimeoutMessage(errOrMsg.rawMessage || errOrMsg.message || "");
    }
    return isTimeoutMessage(errOrMsg);
  }

  function tr(key) {
    return typeof window.t === "function" ? window.t(key) : key;
  }

  function esc(str) {
    if (typeof window.escapeHtml === "function") return window.escapeHtml(String(str ?? ""));
    return String(str ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function sanitizeSnippet(raw) {
    const clean = String(raw || "")
      .replace(/\r?\n/g, " ")
      .replace(/\s+/g, " ")
      .trim();
    return clean.length > 260 ? clean.slice(0, 260) + "…" : clean;
  }

  function extractHttpStatus(text) {
    const s = String(text || "");
    const patterns = [/\bHTTP\s+(\d{3})\b/i, /\((\d{3})\)/, /status(?:Code)?[=:\s]+(\d{3})/i];
    for (const re of patterns) {
      const m = re.exec(s);
      if (m && m[1]) {
        const n = parseInt(m[1], 10);
        if (n >= 400 && n <= 599) return n;
      }
    }
    return null;
  }

  function hasWordToken(lower, token) {
    let idx = lower.indexOf(token);
    while (idx !== -1) {
      const before = idx > 0 ? lower[idx - 1] : "";
      const after = idx + token.length < lower.length ? lower[idx + token.length] : "";
      const beforeOk = !before || !/[a-z0-9_]/.test(before);
      const afterOk = !after || !/[a-z0-9_]/.test(after);
      if (beforeOk && afterOk) return true;
      idx = lower.indexOf(token, idx + 1);
    }
    return false;
  }

  function extractKnownCode(text) {
    const trimmed = String(text || "").trim();
    if (trimmed.startsWith("[")) {
      const closeIdx = trimmed.indexOf("]");
      if (closeIdx > 1) {
        const tag = trimmed.slice(1, closeIdx).trim().toLowerCase();
        if (GATEWAY_VALIDATION_CODES.has(tag)) return tag;
      }
    }
    const lower = trimmed.toLowerCase();
    for (const c of KNOWN_CODES) {
      if (lower.includes(c)) return c;
    }
    for (const c of GATEWAY_VALIDATION_CODES) {
      if (hasWordToken(lower, c)) return c;
    }
    return "";
  }

  function isLegacyGatewayValidationMessage(lower, code) {
    if (code.startsWith("upstream_") || code === "invalid_argument" || code === "failed_precondition" || lower.includes("upstream error")) {
      return false;
    }
    return (
      lower.includes("invalid sidecarid") ||
      lower.includes("无效的 sidecarid") ||
      lower.includes("無效的 sidecarid") ||
      lower.includes("sidecarid が無効") ||
      lower.includes("sidecarid cannot be empty") ||
      lower.includes("sidecarid 不能为空") ||
      lower.includes("sidecarid 不能為空") ||
      lower.includes("invalid log filename") ||
      lower.includes("无效的日志文件名") ||
      lower.includes("無效的日誌檔案名稱") ||
      lower.includes("unsupported action:") ||
      lower.includes("cron expression cannot be empty") ||
      lower.includes("prompt cannot be empty")
    );
  }

  function extractGatewayValidationDetail(cleanRaw, code, title) {
    let s = String(cleanRaw || "").trim();
    if (!s) return "";
    if (s.startsWith("[")) {
      const closeIdx = s.indexOf("]");
      if (closeIdx > 0) {
        s = s.slice(closeIdx + 1).trim();
      }
    }
    if (title && s.startsWith(title)) {
      const colonIdx = s.search(/[：:]\s*/);
      if (colonIdx > 0) {
        s = s.slice(colonIdx + 1).trim();
      }
    }
    const jsonStart = s.indexOf("{");
    if (jsonStart >= 0 && s.endsWith("}")) {
      try {
        const obj = JSON.parse(s.slice(jsonStart));
        const extracted = String(obj?.message || obj?.error || "").trim();
        if (extracted) s = extracted;
      } catch (_) {}
    }
    if (!s || /^http\s+\d+/i.test(s) || (code && s.toLowerCase() === code)) {
      return "";
    }
    return s;
  }

  function buildTechnicalDetail(statusCode, code, action, raw) {
    const parts = [];
    if (statusCode) parts.push(`HTTP ${statusCode}`);
    if (code) parts.push(code);
    if (action) parts.push(action);
    parts.push("Web");
    const head = parts.join(" · ");
    if (!raw) return head;
    return head ? `${head}\n${raw}` : raw;
  }

  function diagnose({ statusCode = null, mgyError = "", rawMessage = "", action = "", upstreamReason = "", canLaunchUpstream = false, launchTarget = "" } = {}) {
    const rawStr = String(rawMessage || "");
    const sc = statusCode || extractHttpStatus(rawStr);
    const code = String(mgyError || extractKnownCode(rawStr) || "").trim().toLowerCase();
    const reason = String(upstreamReason || "").trim().toLowerCase();
    const target = String(launchTarget || "").trim().toLowerCase();
    const lower = rawStr.toLowerCase();
    const cleanRaw = sanitizeSnippet(rawStr);
    const techDetail = buildTechnicalDetail(sc, code, action, cleanRaw);

    if (sc === 530 || lower.includes("cloudflare 1033") || lower.includes("error code: 1033") || lower.includes("argo tunnel")) {
      return {
        category: "tunnel_offline",
        severity: "critical",
        title: tr("电脑端隧道未连接"),
        summary: tr("当前使用的旧版远程隧道已断开，手机暂时无法抵达电脑端网关。"),
        checks: [
          tr("确认电脑处于开机联网状态，且 mgy 网关进程仍在运行"),
          tr("在电脑终端执行 mgy update 升级至最新版并重启，自动切换到多节点加密中继"),
          tr("若与电脑在同一 Wi-Fi，可点击重试自动切回局域网直连")
        ],
        primaryAction: "retry",
        technicalDetail: techDetail,
        showsLinkDiagnostics: true
      };
    }

    if (
      code === "upstream_not_connected" ||
      reason ||
      lower.includes("cli_missing_csrf") ||
      lower.includes("antigravity 未打开") ||
      lower.includes("权限隔离") ||
      lower.includes("等待服务就绪") ||
      lower.includes("antigravity upstream not connected") ||
      lower.includes("language_server is not connected") ||
      lower.includes("language_server not connected")
    ) {
      let checks;
      let resolvedReason;
      if (reason === "ls_access_denied" || lower.includes("ls_access_denied") || lower.includes("权限隔离")) {
        resolvedReason = "ls_access_denied";
        checks = [
          tr("检测到电脑端 Antigravity 与 mgy 运行权限不一致（如管理员权限启动）"),
          tr("请用普通权限重启 Antigravity，或以相同权限重新启动 mgy 网关"),
          tr("重启完成后点击下方「重试」即可恢复")
        ];
      } else if (reason === "ls_not_ready" || lower.includes("ls_not_ready") || lower.includes("等待服务就绪")) {
        resolvedReason = "ls_not_ready";
        checks = [
          tr("已检测到电脑端 Antigravity 进程，服务仍在初始化中"),
          tr("请确认电脑端 Antigravity 已登录账号并进入主工作区"),
          tr("等待几秒后点击「重试」")
        ];
      } else if (reason === "cli_missing_csrf" || lower.includes("cli_missing_csrf") || lower.includes("--csrf_token")) {
        resolvedReason = "cli_missing_csrf";
        checks = [
          tr("检测到电脑端手动启动了 agy，但未传入 --csrf_token 参数"),
          tr("推荐改用 mgy -cli 或在 .env 中配置 MGY_AUTO_START_CLI=1 由网关自动托管"),
          tr("启动完成后点击下方「重试」即可连接")
        ];
      } else {
        resolvedReason = "antigravity_not_running";
        checks = [
          tr("电脑端 mgy 网关在线，但尚未检测到运行中的 Antigravity"),
          tr("请先在电脑上打开 Antigravity 并确认已登录进入主界面"),
          tr("如使用无头模式，请确认电脑端 agy 守护进程正在运行")
        ];
      }
      const allowLaunch = Boolean(canLaunchUpstream) && resolvedReason === "antigravity_not_running";
      return {
        category: "upstream_not_connected",
        severity: "warning",
        title: tr("电脑端 Antigravity 未就绪"),
        summary: tr("手机已连上电脑网关，但网关暂未连上电脑上的 Antigravity 服务。"),
        checks,
        primaryAction: allowLaunch ? "launch_upstream" : "retry",
        technicalDetail: techDetail,
        showsLinkDiagnostics: true,
        canLaunchUpstream: allowLaunch,
        launchTarget: target,
        upstreamReason: resolvedReason
      };
    }

    if (code === "gateway_offline" || code === "relay_capacity_full" || sc === 503) {
      const isCap = code === "relay_capacity_full";
      return {
        category: "gateway_offline",
        severity: "critical",
        title: isCap ? tr("中继节点当前繁忙") : tr("电脑端 mgy 网关当前离线"),
        summary: isCap
          ? tr("当前远程中继节点连接数已满，请稍候重试或切换连接节点。")
          : tr("中继服务器未能联系到你电脑上运行的 mgy 网关进程。"),
        checks: isCap
          ? [
              tr("稍等 10 秒后点击重试，客户端会自动尝试切换到空闲节点"),
              tr("如在同一 Wi-Fi 下，可直接访问电脑局域网地址")
            ]
          : [
              tr("检查电脑是否已休眠、关机或断网"),
              tr("检查电脑上运行 mgy 的终端窗口是否被关掉了，重新执行 mgy 即可"),
              tr("建议在电脑上配置 mgy service 后台常驻，避免误关终端断连")
            ],
        primaryAction: "retry",
        technicalDetail: techDetail,
        showsLinkDiagnostics: true
      };
    }

    if (
      code === "upstream_context_overflow" ||
      code === "context_overflow" ||
      lower.includes("context length") ||
      lower.includes("maximum context") ||
      lower.includes("context window") ||
      lower.includes("prompt is too long") ||
      lower.includes("token limit exceeded")
    ) {
      return {
        category: "context_overflow",
        severity: "warning",
        title: tr("当前对话上下文已超出上限"),
        summary: tr("历史消息和工具输出累积过长，模型无法继续接收新内容。"),
        checks: [
          tr("在当前对话发送 /compact 压缩历史上下文后继续"),
          tr("或者直接开启一个新会话继续任务，响应会更快更稳定")
        ],
        primaryAction: "new_session",
        technicalDetail: techDetail,
        showsLinkDiagnostics: false
      };
    }

    if (
      code === "invalid_attachments" ||
      code === "invalid_image" ||
      code === "invalid_slash_command" ||
      (lower.includes("图片") && (lower.includes("损坏") || lower.includes("截断")))
    ) {
      return {
        category: "attachment_invalid",
        severity: "warning",
        title: tr("消息附件或格式未通过校验"),
        summary: cleanRaw && !/^http\s+\d+/i.test(cleanRaw)
          ? cleanRaw
          : tr("本条消息附带的图片、文件或斜杠命令未通过网关校验。"),
        checks: [
          tr("移除刚添加的图片或文件后，先发一句纯文本验证"),
          tr("如图片来自相册压缩或云端未下载完成，请重新选择原图再发"),
          tr("若使用了 /斜杠命令，请确认命令名称拼写正确")
        ],
        primaryAction: "dismiss",
        technicalDetail: techDetail,
        showsLinkDiagnostics: false
      };
    }

    if (
      code === "invalid_inner_request" ||
      code === "e2ee_replay_required" ||
      code === "e2ee_replay_invalid_id" ||
      code === "e2ee_required" ||
      sc === 426
    ) {
      return {
        category: "protocol_mismatch",
        severity: "warning",
        title: tr("客户端与网关版本不匹配"),
        summary: tr("两端加密传输协议或字段版本存在差异，导致请求被网关拒绝。"),
        checks: [
          tr("在电脑终端运行 mgy update 将网关升级至最新版本并重启"),
          tr("刷新当前网页（清除旧版缓存）后重试"),
          tr("如升级后仍报错，可尝试重新扫码配对")
        ],
        primaryAction: "retry",
        technicalDetail: techDetail,
        showsLinkDiagnostics: true
      };
    }

    if (
      GATEWAY_VALIDATION_CODES.has(code) ||
      ((sc === 400 || !sc) && isLegacyGatewayValidationMessage(lower, code))
    ) {
      const gwTitle = tr("请求参数未通过网关校验");
      const detail = extractGatewayValidationDetail(cleanRaw, code, gwTitle);
      return {
        category: "gateway_validation",
        severity: "warning",
        title: gwTitle,
        summary: detail || tr("已连上电脑端 mgy 网关，但本次请求参数未通过网关本地校验（非 Antigravity 上游拒绝）。"),
        checks: [
          tr("该错误由电脑端 mgy 网关本地参数校验拦截，并非 Antigravity 服务端拒绝"),
          tr("请检查当前操作的参数、名称或表单内容是否合法，或在电脑端运行 mgy update 升级网关后重试"),
          tr("可展开下方技术详情查看网关返回的具体错误码与说明")
        ],
        primaryAction: "dismiss",
        technicalDetail: techDetail,
        showsLinkDiagnostics: false
      };
    }

    if (
      sc === 400 ||
      code === "upstream_invalid_argument" ||
      code === "upstream_failed_precondition" ||
      code === "invalid_cascade_id" ||
      lower.includes("invalid_argument") ||
      lower.includes("failed_precondition") ||
      lower.includes("bad request")
    ) {
      return {
        category: "request_rejected",
        severity: "warning",
        title: tr("当前请求被 Antigravity 拒绝"),
        summary: tr("已连上电脑网关，但本次请求参数或当前对话状态未通过上游校验。"),
        checks: [
          tr("先「新建对话」发送一句纯文字测试（原对话上下文可能异常或超限）"),
          tr("检查是否切换了当前账号暂不支持的模型，可切回默认模型重试"),
          tr("若新建会话即报错，请检查对应工作区目录是否被移动/删除，或运行 mgy update 升级网关")
        ],
        primaryAction: "new_session",
        technicalDetail: techDetail,
        showsLinkDiagnostics: false
      };
    }

    if (
      code === "marketplace_disabled" ||
      code === "marketplace_disabled_by_admin" ||
      code === "admin_policy_blocked" ||
      lower.includes("marketplace_disabled") ||
      lower.includes("admin_policy_blocked") ||
      lower.includes("disabled by admin") ||
      lower.includes("组织管理员已禁用")
    ) {
      const isMkt = code.includes("marketplace") || lower.includes("marketplace") || lower.includes("插件市场");
      return {
        category: "policy_blocked",
        severity: "warning",
        title: isMkt ? tr("该组织管理员已禁用插件市场") : tr("该操作被组织策略限制"),
        summary: cleanRaw && !/^http\s+\d+/i.test(cleanRaw)
          ? cleanRaw
          : (isMkt
            ? tr("当前账号所属组织策略已禁用插件市场，并非设备配对失效。")
            : tr("当前账号所属组织策略限制了此功能，并非设备配对失效。")),
        checks: [
          tr("请联系组织管理员确认对应功能策略权限"),
          tr("如需使用个人工作区功能，可切换至个人账号后重试")
        ],
        primaryAction: "dismiss",
        technicalDetail: techDetail,
        showsLinkDiagnostics: false
      };
    }

    if (
      code === "file_access_restricted" ||
      lower.includes("access to file is restricted") ||
      lower.includes("forbidden log path") ||
      (sc === 403 && (
        lower.includes("file_access_restricted") ||
        lower.includes("不在允许访问的目录") ||
        lower.includes("不在允許存取的目錄") ||
        lower.includes("path escapes allowlisted")
      ))
    ) {
      return {
        category: "file_access_restricted",
        severity: "warning",
        title: tr("文件访问受限"),
        summary: tr("电脑端网关基于安全目录限制拒绝访问该文件（并非设备配对失效）。"),
        checks: [
          tr("确认该文件位于当前项目工作区、用户主目录或临时目录内，且不属于敏感密钥/配置文件"),
          tr("若电脑为 Windows 且文件路径含盘符（如 D:\\），请在电脑终端运行 mgy update 升级网关并重启"),
          tr("如在环境变量中配置了 ALLOWED_WORKSPACE_ROOTS，请确认目标目录已加入白名单")
        ],
        primaryAction: "dismiss",
        technicalDetail: techDetail,
        showsLinkDiagnostics: false
      };
    }

    if (
      sc === 401 ||
      sc === 403 ||
      code === "upstream_auth_expired" ||
      code === "e2ee_decrypt_failed" ||
      code === "e2ee_open_decrypt_failed" ||
      code === "unknown_e2ee_device" ||
      code === "invalid_auth" ||
      lower.includes("unauthorized") ||
      lower.includes("unauthenticated") ||
      lower.includes("invalid_grant")
    ) {
      const isUpstream = code === "upstream_auth_expired" || lower.includes("invalid_grant") || lower.includes("unauthenticated");
      return {
        category: "auth_expired",
        severity: "critical",
        title: isUpstream ? tr("电脑端 Antigravity 登录状态已失效") : tr("设备连接凭证已失效"),
        summary: isUpstream
          ? tr("电脑端 Antigravity 账号授权已过期，上游模型接口拒绝访问。")
          : tr("当前浏览器的配对凭证已被撤销，或与电脑端加密密钥不一致。"),
        checks: isUpstream
          ? [
              tr("请在电脑上打开 Antigravity 重新登录或刷新账号授权"),
              tr("确认电脑系统时间准确，随后刷新重试")
            ]
          : [
              tr("检查是否在电脑端移除了当前设备，或重置过网关配置"),
              tr("在电脑终端运行 mgy pair 生成新二维码并重新扫码配对"),
              tr("确认手机/浏览器与电脑的系统时间误差不超过 5 分钟")
            ],
        primaryAction: "retry",
        technicalDetail: techDetail,
        showsLinkDiagnostics: true
      };
    }

    if (
      code === "file_not_found" ||
      code === "hub_file_not_found_nodes" ||
      (sc === 404 && (
        lower.includes("file_not_found") ||
        lower.includes("hub_file_not_found_nodes") ||
        lower.includes("file not found") ||
        lower.includes("找不到该文件") ||
        lower.includes("找不到該檔案") ||
        lower.includes("文件不存在") ||
        lower.includes("檔案不存在")
      ))
    ) {
      return {
        category: "file_not_found",
        severity: "warning",
        title: tr("未找到目标文件"),
        summary: tr("目标文件在电脑端不存在，可能已被移动、清理，或属于其他会话/离线设备。"),
        checks: [
          tr("确认该文件在电脑原路径下仍然存在，未被删除、重命名或清理"),
          tr("若跨会话或多设备 Hub 访问其他电脑上的文件，请确认目标设备在线并运行 mgy update 升级网关")
        ],
        primaryAction: "retry",
        technicalDetail: techDetail,
        showsLinkDiagnostics: false
      };
    }

    if (sc === 404 || code === "upstream_not_found" || code === "unknown_host" || lower.includes("trajectory has been deleted")) {
      return {
        category: "not_found",
        severity: "warning",
        title: tr("未找到目标会话或接口"),
        summary: tr("该对话可能已在电脑端被删除，或电脑端网关版本较旧暂不支持此接口。"),
        checks: [
          tr("返回会话列表刷新，确认该对话是否仍存在"),
          tr("若使用新功能时报错，请在电脑运行 mgy update 升级网关")
        ],
        primaryAction: "retry",
        technicalDetail: techDetail,
        showsLinkDiagnostics: false
      };
    }

    const isRelay64Limit =
      code === "relay_response_too_large" ||
      lower.includes("relay_response_too_large") ||
      lower.includes("超过中继 64mb") ||
      lower.includes("超过中继 64 mb") ||
      lower.includes("超過中繼 64mb") ||
      lower.includes("超過中繼 64 mb") ||
      lower.includes("64mb relay") ||
      lower.includes("64 mb relay") ||
      lower.includes("当前通过中继连接，单文件上限 64mb") ||
      lower.includes("giới hạn 64mb") ||
      lower.includes("giới hạn 64 mb") ||
      lower.includes("릴레이 64mb") ||
      lower.includes("릴레이 64 mb") ||
      lower.includes("64mb 제한") ||
      lower.includes("limite de 64mb") ||
      lower.includes("limite de 64 mb") ||
      lower.includes("64mbの中継") ||
      lower.includes("64mb aktarım") ||
      lower.includes("лимит relay 64") ||
      lower.includes("лимит релея 64") ||
      lower.includes("лимит ретрансляции 64") ||
      lower.includes("лимит ретранслятора 64") ||
      lower.includes("лимит 64 мб") ||
      lower.includes("límite de 64 mb") ||
      lower.includes("límite de 64mb") ||
      lower.includes("límite relay de 64") ||
      lower.includes("64-mb-relay-limit") ||
      lower.includes("64 mb-relay-limit") ||
      lower.includes("64mb-relay-limit") ||
      lower.includes("64-mb-limit") ||
      lower.includes("limite de 64 mo") ||
      lower.includes("limite de 64mo") ||
      lower.includes("limite relay de 64") ||
      lower.includes("limite du relay de 64") ||
      lower.includes("limite du relais de 64") ||
      lower.includes("batas 64 mb") ||
      lower.includes("batas 64mb") ||
      lower.includes("batas relay 64") ||
      lower.includes("batas transfer relay 64") ||
      lower.includes("batas transfer 64") ||
      lower.includes("ขีดจำกัด relay 64") ||
      lower.includes("ขีดจำกัด 64 mb") ||
      lower.includes("ขีดจำกัด 64mb") ||
      lower.includes("เกิน 64 mb") ||
      lower.includes("เกิน 64mb") ||
      lower.includes("limite di 64 mb") ||
      lower.includes("limite di 64mb") ||
      lower.includes("limite relay di 64") ||
      lower.includes("limite del relay di 64") ||
      lower.includes("limit relay 64") ||
      lower.includes("limit 64 mb") ||
      lower.includes("limit 64mb") ||
      lower.includes("przekracza limit 64") ||
      lower.includes("حد relay البالغ 64") ||
      lower.includes("حد relay 64") ||
      lower.includes("حد 64 mb") ||
      lower.includes("حد 64mb") ||
      lower.includes("الحد الأقصى 64") ||
      lower.includes("ліміт relay 64") ||
      lower.includes("ліміт relay у 64") ||
      lower.includes("ліміт 64 мб") ||
      lower.includes("ліміт 64 mb") ||
      lower.includes("ліміт 64mb") ||
      lower.includes("перевищує ліміт relay 64") ||
      lower.includes("перевищує 64 мб") ||
      lower.includes("обмеження relay 64") ||
      lower.includes("מגבלת ה-relay של 64") ||
      lower.includes("מגבלת ה-relay 64") ||
      lower.includes("מגבלת relay של 64") ||
      lower.includes("מגבלת relay 64") ||
      lower.includes("מגבלת 64 mb") ||
      lower.includes("מגבלת 64mb") ||
      lower.includes("ממגבלת 64 mb") ||
      lower.includes("חורג ממגבלת 64") ||
      lower.includes("had relay 64") ||
      lower.includes("had 64 mb") ||
      lower.includes("had 64mb") ||
      lower.includes("melebihi had relay 64") ||
      lower.includes("melebihi had 64");

    if (isRelay64Limit) {
      return {
        category: "payload_too_large",
        severity: "warning",
        title: tr("文件超过中继 64MB 限制"),
        summary: tr("Multigravity 的免费中继节点带宽资源有限，由全体用户共同使用。为了避免大视频或大压缩包把中继通道打满、拖慢其他用户的消息响应，中继单文件上限设为 64 MB，感谢理解。"),
        checks: [
          tr("免费中继带宽由大家共享，超 64MB 文件请走局域网直连"),
          tr("外出需频繁传大文件时，可通过 Tailscale / ZeroTier 等方式直连电脑网关"),
          tr("也可直接在电脑端本地查看该文件，或让 Agent 压缩后再下载")
        ],
        primaryAction: "dismiss",
        technicalDetail: techDetail,
        showsLinkDiagnostics: false
      };
    }

    if (
      sc === 413 ||
      code === "payload_too_large" ||
      code === "too_large" ||
      code === "preview_limit_exceeded" ||
      code === "download_limit_exceeded" ||
      lower.includes("too large")
    ) {
      let customSummary = "";
      if (code === "preview_limit_exceeded" || code === "download_limit_exceeded") {
        try {
          if (cleanRaw.startsWith("{")) {
            const parsed = JSON.parse(cleanRaw);
            if (parsed && typeof parsed.message === "string" && parsed.message.trim()) {
              customSummary = parsed.message.trim();
            }
          } else if (cleanRaw && !/^(preview|download)_limit_exceeded$/i.test(cleanRaw)) {
            customSummary = cleanRaw;
          }
        } catch (_) {}
      }
      return {
        category: "payload_too_large",
        severity: "warning",
        title: tr("文件或请求体积超出上限"),
        summary: customSummary || tr("远程加密中继单次传输上限 64MB，局域网直连最高支持 200MB。"),
        checks: customSummary
          ? []
          : [
              tr("请压缩文件、分批发送，或减少单条消息携带的图片数量"),
              tr("如在电脑同一 Wi-Fi 下，切换为局域网直连后再传输大文件")
            ],
        primaryAction: "dismiss",
        technicalDetail: techDetail,
        showsLinkDiagnostics: false
      };
    }

    if (
      code === "gemini_api_key_error" ||
      lower.includes("api_key_invalid") ||
      lower.includes("api key not valid") ||
      lower.includes("invalid api key") ||
      lower.includes("generativelanguage.googleapis.com")
    ) {
      return {
        category: "api_key_error",
        severity: "error",
        title: tr("Gemini API 密钥请求失败"),
        summary: cleanRaw || tr("个人 Gemini API Key 调用失败，请检查密钥有效性与计费配额。"),
        checks: [
          tr("前往 Antigravity 桌面端设置检查或重新填写个人密钥"),
          tr("确认对应 Google AI Studio 项目的计费与配额状态正常")
        ],
        primaryAction: "dismiss",
        technicalDetail: techDetail,
        showsLinkDiagnostics: false
      };
    }

    if (
      code === "upstream_five_hour_limit" ||
      lower.includes("5-hour") ||
      lower.includes("5 hour") ||
      lower.includes("five-hour")
    ) {
      return {
        category: "rolling_limit_5h",
        severity: "warning",
        title: tr("已达 5 小时滚动使用上限"),
        summary: tr("当前模型组已触及 5 小时滚动额度上限，等待窗口重置或切换其他可用模型即可继续。"),
        checks: [
          tr("前往额度面板查看 5 小时窗口重置倒计时"),
          tr("临时切换其他模型分组或启用个人 Gemini API Key")
        ],
        primaryAction: "dismiss",
        technicalDetail: techDetail,
        showsLinkDiagnostics: false
      };
    }

    if (
      lower.includes("daily voice dictation limit") ||
      lower.includes("dictation limit")
    ) {
      return {
        category: "rate_limited",
        severity: "warning",
        title: tr("今日语音听写额度已达上限"),
        summary: tr("Antigravity 语音听写今日使用量已达到上限，请稍后再试或切换文字输入。"),
        checks: [
          tr("等待每日听写配额重置后再使用语音听写"),
          tr("可暂时改用系统键盘语音输入或文字输入继续对话")
        ],
        primaryAction: "dismiss",
        technicalDetail: techDetail,
        showsLinkDiagnostics: false
      };
    }

    // E2EE decrypt failure temporary protection (HTTP 429 e2ee_decrypt_rate_limited):
    // must precede the generic HTTP 429 model rate-limit branch.
    if (
      code === "e2ee_decrypt_rate_limited" ||
      lower.includes("e2ee_decrypt_rate_limited")
    ) {
      return {
        category: "rate_limited",
        severity: "warning",
        title: tr("端到端加密触发临时保护"),
        summary: tr("电脑端网关在 1 分钟内收到过多无法解密的加密请求，已临时暂停该链路约 60 秒（非模型额度受限）。"),
        checks: [
          tr("先暂停手动重试，等待约 60 秒冷却窗口自动解除后再试"),
          tr("检查电脑端是否重置过网关配置、移除了当前设备，或存在旧密钥未同步"),
          tr("若冷却后仍持续报错，请在电脑终端运行 mgy pair 生成新二维码并重新扫码配对")
        ],
        primaryAction: "dismiss",
        technicalDetail: techDetail,
        showsLinkDiagnostics: true
      };
    }

    if (
      sc === 429 ||
      code === "upstream_rate_limited" ||
      code === "tunnel_busy" ||
      code === "tunnel_ip_busy" ||
      code === "tunnel_rate_limited" ||
      code === "tunnel_quota_exceeded" ||
      code === "e2ee_rpc_busy" ||
      code === "ws_handshake_busy" ||
      lower.includes("resource has been exhausted") ||
      lower.includes("rate limit") ||
      lower.includes("quota exceeded")
    ) {
      if (code === "tunnel_quota_exceeded") {
        return {
          category: "rate_limited",
          severity: "warning",
          title: tr("公网中继 24 小时流量已达上限"),
          summary: tr("当前隧道或所在出口 IP 在过去 24 小时内通过免费公网中继传输的数据已触及防滥用硬顶，系统已临时限流保护节点。"),
          checks: [
            tr("手机与电脑连入同一局域网 Wi-Fi 直连，完全不走公网中继流量"),
            tr("等待滚动 24 小时窗口自动释放后重试，或参考文档部署自建中继")
          ],
          primaryAction: "dismiss",
          technicalDetail: techDetail,
          showsLinkDiagnostics: true
        };
      }
      const isBusy =
        code === "tunnel_busy" ||
        code === "tunnel_ip_busy" ||
        code === "tunnel_rate_limited" ||
        code === "e2ee_rpc_busy" ||
        code === "ws_handshake_busy";
      return {
        category: "rate_limited",
        severity: "warning",
        title: isBusy ? tr("中继通道并发已满") : tr("请求过于频繁或模型额度受限"),
        summary: isBusy
          ? tr("当前中继链路瞬时并发请求过多，请稍后再试。")
          : tr("当前模型的调用频率或配额已触及限制。"),
        checks: isBusy
          ? [tr("等待 3~5 秒后点击重试即可恢复")]
          : [
              tr("稍等片刻后重新发送"),
              tr("切换其他可用模型，或前往额度面板检查当前账号余量")
            ],
        primaryAction: "retry",
        technicalDetail: techDetail,
        showsLinkDiagnostics: false
      };
    }

    // Upstream model stream idle timeout / upstream model API network errors:
    // must precede HTTP 5xx gateway_timeout and local network_unavailable so
    // desktop Antigravity <-> cloud model failures never blame local port 58900 / LAN reachability.
    if (hasUpstreamStreamTimeoutSignal(lower, sc, code)) {
      return upstreamStreamTimeoutGuide(techDetail);
    }
    if (hasUpstreamModelNetworkSignal(lower, sc, code)) {
      return upstreamModelNetworkGuide(techDetail);
    }

    if (
      sc === 500 ||
      sc === 502 ||
      sc === 504 ||
      (sc >= 520 && sc <= 524) ||
      code === "gateway_unreachable" ||
      code === "upstream_proxy_error"
    ) {
      return {
        category: "gateway_timeout",
        severity: "warning",
        title: tr("网关响应超时或链路波动"),
        summary: tr("请求已发出，但电脑端网关或 Antigravity 未能在限定时间内返回正常响应。"),
        checks: [
          tr("先点击「重试」，网络瞬断或节点切换通常可立即恢复"),
          tr("检查电脑上 Antigravity 是否处于卡死、更新重启或高负载状态"),
          tr("可使用下方「一键链路自检」快速定位具体中断环节")
        ],
        primaryAction: "retry",
        technicalDetail: techDetail,
        showsLinkDiagnostics: true
      };
    }

    if (
      lower.includes("failed to fetch") ||
      lower.includes("networkerror") ||
      lower.includes("load failed") ||
      lower.includes("timeout") ||
      lower.includes("timed out") ||
      lower.includes("offline") ||
      lower.includes("网络连接失败") ||
      lower.includes("无法连接") ||
      lower.includes("網路連線失敗") ||
      lower.includes("無法連線") ||
      lower.includes("オフライン") ||
      lower.includes("接続できません") ||
      lower.includes("çevrimdışı") ||
      lower.includes("bağlanılamadı") ||
      lower.includes("ngoại tuyến") ||
      lower.includes("không thể kết nối") ||
      lower.includes("오프라인") ||
      lower.includes("연결할 수 없") ||
      lower.includes("sem conexão") ||
      lower.includes("não foi possível conectar") ||
      lower.includes("не в сети") ||
      lower.includes("нет сети") ||
      lower.includes("ошибка сети") ||
      lower.includes("не удалось подключиться") ||
      lower.includes("сетевое соединение прервано") ||
      lower.includes("sin conexión") ||
      lower.includes("sin red") ||
      lower.includes("error de red") ||
      lower.includes("no se puede conectar") ||
      lower.includes("conexión de red interrumpida") ||
      lower.includes("kein netzwerk") ||
      lower.includes("netzwerkfehler") ||
      lower.includes("keine verbindung") ||
      lower.includes("netzwerkverbindung unterbrochen") ||
      lower.includes("hors ligne") ||
      lower.includes("erreur réseau") ||
      lower.includes("impossible de se connecter") ||
      lower.includes("connexion réseau interrompue") ||
      lower.includes("pas de connexion") ||
      lower.includes("tidak dapat terhubung") ||
      lower.includes("gagal terhubung") ||
      lower.includes("koneksi jaringan terputus") ||
      lower.includes("kesalahan jaringan") ||
      lower.includes("luring") ||
      lower.includes("ออฟไลน์") ||
      lower.includes("ไม่สามารถเชื่อมต่อ") ||
      lower.includes("เชื่อมต่อไม่ได้") ||
      lower.includes("การเชื่อมต่อเครือข่ายขัดข้อง") ||
      lower.includes("การเชื่อมต่อเครือข่ายขาดหาย") ||
      lower.includes("เครือข่ายขัดข้อง") ||
      lower.includes("non in linea") ||
      lower.includes("errore di rete") ||
      lower.includes("impossibile connettersi") ||
      lower.includes("connessione di rete interrotta") ||
      lower.includes("nessuna connessione") ||
      lower.includes("brak sieci") ||
      lower.includes("błąd sieci") ||
      lower.includes("nie można połączyć") ||
      lower.includes("połączenie sieciowe przerwane") ||
      lower.includes("połączenie sieciowe zostało przerwane") ||
      lower.includes("połączenie zostało przerwane") ||
      lower.includes("brak połączenia") ||
      lower.includes("tryb offline") ||
      lower.includes("تعذر الاتصال") ||
      lower.includes("انقطع اتصال الشبكة") ||
      lower.includes("خطأ في الشبكة") ||
      lower.includes("لا يوجد اتصال") ||
      lower.includes("غير متصل") ||
      lower.includes("не вдається підключитися") ||
      lower.includes("не вдалося підключитися") ||
      lower.includes("немає з'єднання") ||
      lower.includes("немає з’єднання") ||
      lower.includes("немає підключення") ||
      lower.includes("помилка мережі") ||
      lower.includes("з'єднання перервано") ||
      lower.includes("з’єднання перервано") ||
      lower.includes("мережеве з'єднання перервано") ||
      lower.includes("мережеве з’єднання перервано") ||
      lower.includes("поза мережею") ||
      lower.includes("офлайн") ||
      lower.includes("לא ניתן להתחבר") ||
      lower.includes("אין חיבור") ||
      lower.includes("שגיאת רשת") ||
      lower.includes("חיבור הרשת נותק") ||
      lower.includes("חיבור הרשת נקטע") ||
      lower.includes("אינו מקוון") ||
      lower.includes("מנותק") ||
      lower.includes("אופליין") ||
      lower.includes("tidak dapat menyambung") ||
      lower.includes("sambungan rangkaian terputus") ||
      lower.includes("sambungan rangkaian terganggu") ||
      lower.includes("ralat rangkaian") ||
      lower.includes("tiada sambungan") ||
      lower.includes("luar talian") ||
      isTimeoutMessage(lower)
    ) {
      return {
        category: "network_unavailable",
        severity: "critical",
        title: tr("网络连接中断或超时"),
        summary: tr("当前未能连通目标网关，可能是本地网络切换、代理规则或电脑端不可达。"),
        checks: [
          tr("确认设备网络正常；如访问局域网 IP，需确保与电脑在同一 Wi-Fi"),
          tr("检查浏览器/系统代理或 VPN 是否拦截了局域网或中继域名"),
          tr("点击下方「一键链路自检」查看断在哪一跳")
        ],
        primaryAction: "retry",
        technicalDetail: techDetail,
        showsLinkDiagnostics: true
      };
    }

    return {
      category: "generic",
      severity: "warning",
      title: tr("操作未能完成"),
      summary: cleanRaw || tr("发生了未知异常，请稍后重试。"),
      checks: [
        tr("先点击重试确认是否为偶发波动"),
        tr("如问题持续出现，可展开下方技术详情并复制反馈")
      ],
      primaryAction: "retry",
      technicalDetail: techDetail,
      showsLinkDiagnostics: Boolean(sc)
    };
  }

  function diagnoseError(errOrMsg, action = "") {
    if (errOrMsg && typeof errOrMsg === "object" && errOrMsg.guide) {
      return errOrMsg.guide;
    }
    if (errOrMsg instanceof Error || (errOrMsg && typeof errOrMsg === "object")) {
      return diagnose({
        statusCode: errOrMsg.statusCode || null,
        mgyError: errOrMsg.mgyError || "",
        rawMessage: errOrMsg.rawMessage || errOrMsg.message || String(errOrMsg),
        action: action || errOrMsg.action || "",
        upstreamReason: errOrMsg.upstreamReason || "",
        canLaunchUpstream: Boolean(errOrMsg.canLaunchUpstream),
        launchTarget: errOrMsg.launchTarget || ""
      });
    }
    return diagnose({ rawMessage: String(errOrMsg || ""), action });
  }

  function buildHttpError(resp, errBody, action = "") {
    const statusCode = resp?.status || 0;
    const headerCode = (resp?.headers?.get?.("X-Mgy-Error") || "").trim().toLowerCase();
    const jsonCode = String(errBody?.code || "").trim().toLowerCase();
    const jsonErr = String(errBody?.error || "").trim();
    const jsonMsg = String(errBody?.message || "").trim();
    const jsonReason = String(errBody?.reason || "").trim().toLowerCase();
    const canLaunch = Boolean(errBody?.can_launch_upstream);
    const launchTarget = String(errBody?.launch_target || "").trim().toLowerCase();
    let mgyError = headerCode || jsonCode;
    if (!mgyError && jsonErr && jsonErr.length <= 48 && !jsonErr.includes(" ")) {
      mgyError = jsonErr.toLowerCase();
    }
    let rawMsg = jsonMsg || jsonErr || resp?.statusText || `HTTP ${statusCode}`;
    if (jsonReason && !rawMsg.toLowerCase().includes(jsonReason)) {
      rawMsg = `${rawMsg} (${jsonReason})`;
    }
    const guide = diagnose({
      statusCode,
      mgyError,
      rawMessage: rawMsg,
      action,
      upstreamReason: jsonReason,
      canLaunchUpstream: canLaunch,
      launchTarget
    });
    const cleanDetail = guide.category === "gateway_validation"
      ? extractGatewayValidationDetail(sanitizeSnippet(rawMsg), mgyError, guide.title)
      : "";
    const display = guide.category === "generic"
      ? `${sanitizeSnippet(rawMsg)} (HTTP ${statusCode})`
      : (guide.category === "gateway_validation" && cleanDetail
        ? `${guide.title}：${cleanDetail} (HTTP ${statusCode})`
        : `${guide.title} (HTTP ${statusCode})`);
    const err = new Error(display);
    err.statusCode = statusCode;
    err.mgyError = mgyError;
    err.upstreamReason = jsonReason;
    err.canLaunchUpstream = canLaunch;
    err.launchTarget = launchTarget;
    err.rawMessage = rawMsg;
    err.action = action;
    err.guide = guide;
    if (
      TIMEOUT_HTTP_STATUSES.has(statusCode) ||
      mgyError === "gateway_timeout" ||
      isTimeoutMessage(rawMsg)
    ) {
      err.isTimeout = true;
      err.code = "gateway_timeout";
    } else if (mgyError) {
      err.code = mgyError;
    }
    return err;
  }

  function diagnoseChatBubbleError(errorKind, content) {
    const kind = String(errorKind || "").trim().toLowerCase();
    const lower = String(content || "").toLowerCase();
    const tech = sanitizeSnippet(content);

    if (
      kind === "rate_limited" ||
      lower.includes("429") ||
      lower.includes("resource has been exhausted") ||
      lower.includes("resource_exhausted") ||
      lower.includes("rate limit") ||
      lower.includes("quota exceeded")
    ) {
      return {
        category: "rate_limited",
        severity: "warning",
        title: tr("模型触发限流或配额不足"),
        summary: tr("当前模型调用频率受限或额度已耗尽。"),
        checks: [
          tr("稍等片刻后重试，或切换其他可用模型继续"),
          tr("可在配额面板查看当前账号剩余额度与重置时间")
        ],
        primaryAction: "dismiss",
        technicalDetail: tech
      };
    }

    if (
      kind === "auth_expired" ||
      lower.includes("unauthenticated") ||
      lower.includes("invalid_grant") ||
      lower.includes("token expired") ||
      lower.includes("401 unauthorized") ||
      lower.includes("http 401")
    ) {
      return {
        category: "auth_expired",
        severity: "critical",
        title: tr("电脑端模型账号授权已失效"),
        summary: tr("上游模型返回未认证错误，需要在电脑端刷新登录状态。"),
        checks: [
          tr("在电脑上打开 Antigravity 检查账号登录状态或重新登录"),
          tr("确认电脑网络代理可正常访问上游服务后重试")
        ],
        primaryAction: "dismiss",
        technicalDetail: tech
      };
    }

    if (
      kind === "invalid_request" ||
      lower.includes("http 400") ||
      lower.includes("status 400") ||
      lower.includes("400 bad request") ||
      lower.includes("invalid_argument") ||
      lower.includes("failed_precondition") ||
      lower.includes("thought_signature") ||
      lower.includes("unsupported model")
    ) {
      return {
        category: "request_rejected",
        severity: "warning",
        title: tr("上游模型拒绝了本次请求（HTTP 400）"),
        summary: tr("常见于中途切换了不兼容模型、对话历史包含异常工具块/图片或上下文损坏。"),
        checks: [
          tr("建议「开启新会话」继续，或撤销上一条消息后重试"),
          tr("若刚切换过模型，请切回原模型或默认模型再试"),
          tr("若刚发送过图片/附件，请去掉后发纯文字测试")
        ],
        primaryAction: "new_session",
        technicalDetail: tech
      };
    }

    if (
      kind === "upstream_overloaded" ||
      lower.includes("529") ||
      lower.includes("overloaded") ||
      lower.includes("service unavailable") ||
      lower.includes("http 503") ||
      lower.includes("http 502") ||
      lower.includes("http 500")
    ) {
      return {
        category: "upstream_overloaded",
        severity: "warning",
        title: tr("上游模型服务暂时拥堵或异常"),
        summary: tr("云端模型接口当前繁忙，并非手机端配置问题。"),
        checks: [
          tr("稍等 10~30 秒后重新发送即可"),
          tr("如果持续报错，可临时切换到其他模型继续工作")
        ],
        primaryAction: "dismiss",
        technicalDetail: tech
      };
    }

    if (
      kind === "upstream_stream_timeout" ||
      lower.includes("stream idle timeout") ||
      lower.includes("context deadline exceeded")
    ) {
      return upstreamStreamTimeoutGuide(tech);
    }

    if (
      kind === "network_error" ||
      kind === "upstream_model_network" ||
      lower.includes("connection refused") ||
      lower.includes("dial tcp") ||
      lower.includes("tls handshake timeout") ||
      lower.includes("connection reset") ||
      lower.includes(": eof") ||
      lower.endsWith(" eof") ||
      lower.includes("unexpected eof") ||
      lower.includes("no such host") ||
      lower.includes("network error")
    ) {
      return upstreamModelNetworkGuide(tech);
    }

    return null;
  }

  function isUpstreamModelApiError(lower) {
    return (
      lower.includes("api error (attempt") ||
      lower.includes("api error:") ||
      lower.includes("api error：") ||
      lower.includes("streamgeneratecontent") ||
      lower.includes("cloudcode-pa.googleapis.com") ||
      lower.includes("oauth2.googleapis.com") ||
      lower.includes("generativelanguage.googleapis.com")
    );
  }

  function hasUpstreamStreamTimeoutSignal(lower, sc, code) {
    if (code === "upstream_stream_timeout") return true;
    if (code === "gateway_unreachable" || code === "upstream_proxy_error") return false;
    if (lower.includes("stream idle timeout")) return true;
    if (lower.includes("上游模型流式响应超时")) return true;
    if (
      isUpstreamModelApiError(lower) &&
      (lower.includes("context deadline exceeded") ||
        lower.includes("deadline exceeded") ||
        lower.includes("stream idle") ||
        lower.includes("stream timeout"))
    ) {
      return true;
    }
    if (!sc && !code && lower.includes("request failed:") && lower.includes("context deadline exceeded")) {
      return true;
    }
    return false;
  }

  function hasUpstreamModelNetworkSignal(lower, sc, code) {
    if (code === "upstream_model_network") return true;
    if (code === "gateway_unreachable" || code === "upstream_proxy_error") return false;
    if (lower.includes("电脑端访问模型网络异常")) return true;
    if (!isUpstreamModelApiError(lower)) return false;
    return (
      lower.includes("timeout") ||
      lower.includes("timed out") ||
      lower.includes("connection refused") ||
      lower.includes("dial tcp") ||
      lower.includes("tls handshake") ||
      lower.includes("connection reset") ||
      lower.includes(": eof") ||
      lower.endsWith(" eof") ||
      lower.includes("unexpected eof") ||
      lower.includes("no such host") ||
      lower.includes("network error") ||
      lower.includes("broken pipe")
    );
  }

  function upstreamStreamTimeoutGuide(techDetail) {
    return {
      category: "upstream_stream_timeout",
      severity: "warning",
      title: tr("上游模型流式响应超时"),
      summary: tr("设备与电脑端网关连接正常，但电脑端 Antigravity 等待云端模型流式输出超时。"),
      checks: [
        tr("检查电脑端网络与代理设置（使用代理时建议开启 TUN 模式或切换更稳定节点后重试）"),
        tr("若当前对话较长或推理档位较高，建议发送 /compact、拆小上下文、降低推理档位或开启新会话"),
        tr("确认电脑未进入休眠或网络切换状态")
      ],
      primaryAction: "retry",
      technicalDetail: techDetail,
      showsLinkDiagnostics: false
    };
  }

  function upstreamModelNetworkGuide(techDetail) {
    return {
      category: "upstream_model_network",
      severity: "warning",
      title: tr("电脑端访问模型网络异常"),
      summary: tr("电脑上的 Antigravity 连接云端模型接口超时或被中断。"),
      checks: [
        tr("检查电脑端网络与代理节点是否可用（如切换节点后重试）"),
        tr("确认电脑未进入休眠或网络切换状态")
      ],
      primaryAction: "retry",
      technicalDetail: techDetail,
      showsLinkDiagnostics: false
    };
  }

  function diagnoseChatError(errOrMsg, opts = {}) {
    const isTrajectory = Boolean(opts?.isTrajectoryError);
    const kind = String(opts?.errorKind || "").trim().toLowerCase();
    const action = String(opts?.action || "");
    if (isTrajectory || kind) {
      const rawStr = errOrMsg instanceof Error || (errOrMsg && typeof errOrMsg === "object")
        ? String(errOrMsg.rawMessage || errOrMsg.message || errOrMsg)
        : String(errOrMsg || "");
      const bubbleGuide = diagnoseChatBubbleError(kind, rawStr);
      if (bubbleGuide) {
        return {
          ...bubbleGuide,
          showsLinkDiagnostics: false,
          technicalDetail: buildTechnicalDetail(
            extractHttpStatus(rawStr),
            kind,
            action,
            sanitizeSnippet(rawStr)
          )
        };
      }
    }
    return diagnoseError(errOrMsg, action);
  }

  async function runLinkDiagnosticProbe() {
    const hops = [];
    const online = navigator.onLine !== false;
    hops.push({
      id: "net",
      title: tr("1. 浏览器网络状态"),
      status: online ? "ok" : "failed",
      detail: online ? `${tr("网络已连接")} · ${window.location.host}` : tr("当前浏览器处于离线状态，请检查网络连接")
    });
    if (!online) return hops;

    // Hop 2: /healthz
    const hStart = performance.now();
    try {
      const resp = await fetch("/healthz", { cache: "no-store" });
      const ms = Math.max(1, Math.round(performance.now() - hStart));
      if (resp.ok) {
        hops.push({
          id: "gateway",
          title: tr("2. 电脑端 mgy 网关连通性"),
          status: "ok",
          detail: tr("网关在线并正常响应"),
          latencyMs: ms
        });
      } else {
        const body = await resp.json().catch(() => ({}));
        const g = buildHttpError(resp, body, "healthz").guide;
        hops.push({
          id: "gateway",
          title: tr("2. 电脑端 mgy 网关连通性"),
          status: "failed",
          detail: `${g.title} (HTTP ${resp.status})`,
          latencyMs: ms
        });
        hops.push({ id: "auth", title: tr("3. 身份凭证与加密通道"), status: "pending", detail: tr("前置网关未连通，跳过检测") });
        hops.push({ id: "upstream", title: tr("4. 电脑端 Antigravity 服务"), status: "pending", detail: tr("前置网关未连通，跳过检测") });
        return hops;
      }
    } catch (e) {
      const ms = Math.max(1, Math.round(performance.now() - hStart));
      hops.push({
        id: "gateway",
        title: tr("2. 电脑端 mgy 网关连通性"),
        status: "failed",
        detail: diagnoseError(e, "healthz").title,
        latencyMs: ms
      });
      hops.push({ id: "auth", title: tr("3. 身份凭证与加密通道"), status: "pending", detail: tr("前置网关未连通，跳过检测") });
      hops.push({ id: "upstream", title: tr("4. 电脑端 Antigravity 服务"), status: "pending", detail: tr("前置网关未连通，跳过检测") });
      return hops;
    }

    // Hop 3 & 4: /gateway/status (skip global 401 pairing redirect so probe never opens #sheet-pairing behind a top-layer <dialog>)
    const sStart = performance.now();
    try {
      const resp = await fetch("/gateway/status", { cache: "no-store", _mgySkipGlobal401: true });
      const ms = Math.max(1, Math.round(performance.now() - sStart));
      if (resp.ok) {
        const data = await resp.json().catch(() => ({}));
        hops.push({
          id: "auth",
          title: tr("3. 身份凭证与加密通道"),
          status: "ok",
          detail: tr("配对凭证有效，状态接口正常"),
          latencyMs: ms
        });
        if (data?.upstream?.is_healthy) {
          const portSuffix = data.upstream.port ? `:${data.upstream.port}` : "";
          hops.push({
            id: "upstream",
            title: tr("4. 电脑端 Antigravity 服务"),
            status: "ok",
            detail: `${tr("已连接本地 Antigravity 服务")}${portSuffix}`
          });
        } else {
          const reason = String(data?.upstream_reason || "").toLowerCase();
          let detail = tr("未检测到运行中的 Antigravity，请先在电脑上打开并登录");
          if (reason === "ls_access_denied") {
            detail = tr("权限隔离：Antigravity 与 mgy 权限不一致，请统一用普通权限运行");
          } else if (reason === "ls_not_ready") {
            detail = tr("已检测到 Antigravity，正在等待登录与主界面就绪");
          } else if (reason === "cli_missing_csrf") {
            detail = tr("手动启动的 agy 缺少 --csrf_token，请改用 mgy -cli");
          }
          hops.push({
            id: "upstream",
            title: tr("4. 电脑端 Antigravity 服务"),
            status: "failed",
            detail
          });
        }
      } else {
        const body = await resp.json().catch(() => ({}));
        const g = buildHttpError(resp, body, "status").guide;
        hops.push({
          id: "auth",
          title: tr("3. 身份凭证与加密通道"),
          status: "failed",
          detail: `${g.title} (HTTP ${resp.status})`,
          latencyMs: ms
        });
        hops.push({ id: "upstream", title: tr("4. 电脑端 Antigravity 服务"), status: "pending", detail: tr("状态鉴权未通过，无法获取上游状态") });
      }
    } catch (e) {
      const ms = Math.max(1, Math.round(performance.now() - sStart));
      hops.push({
        id: "auth",
        title: tr("3. 身份凭证与加密通道"),
        status: "failed",
        detail: diagnoseError(e, "status").title,
        latencyMs: ms
      });
      hops.push({ id: "upstream", title: tr("4. 电脑端 Antigravity 服务"), status: "pending", detail: tr("状态鉴权未通过，无法获取上游状态") });
    }
    return hops;
  }

  function sanitizeForReport(input) {
    const str = String(input || "");
    if (!str) return "";
    return str
      .replace(/(Bearer\s+)[A-Za-z0-9._~+/=-]+/gi, "$1[REDACTED]")
      .replace(/((?:Authorization|X-Mgy-Token|X-Mgy-E2EE-Device)\s*:\s*)[^\r\n]+/gi, "$1[REDACTED]")
      .replace(/([?&]|\b)(token|t|pk|secret|key|auth|csrf|password|authorization)=([^&\s,;]+)/gi, "$1$2=[REDACTED]")
      .replace(/(--[a-z0-9_-]*(?:token|secret|password|passwd|api[_-]?key|csrf|auth)[a-z0-9_-]*(?:\s*=\s*|\s+))(?:"[^"]*"|'[^']*'|[^\s"',;\]\)\}]+)/gi, "$1[REDACTED]")
      .replace(/\bmgyr1\.[A-Za-z0-9._~+/=-]{6,}/g, "[REDACTED]")
      .replace(/\btok_[A-Za-z0-9._-]{6,}/g, "[REDACTED]")
      .replace(/\bya29\.[A-Za-z0-9._-]{6,}/g, "[REDACTED]")
      .replace(/\b1\/\/[A-Za-z0-9._-]{6,}/g, "[REDACTED]")
      .replace(/\beyJ[A-Za-z0-9_-]{4,}\.[A-Za-z0-9_-]{4,}\.[A-Za-z0-9._-]{4,}/g, "[REDACTED]")
      .replace(/\b(?:sk|rk|pk)[-_][A-Za-z0-9_-]{8,}/g, "[REDACTED]")
      .replace(/\bAIza[0-9A-Za-z_-]{12,}/g, "[REDACTED]")
      .replace(/\bgh[pousr]_[A-Za-z0-9_]{8,}/g, "[REDACTED]")
      .replace(/\b([A-Za-z0-9._%+-]+)@([A-Za-z0-9.-]+\.[A-Za-z]{2,})\b/g, (full, user, domain) => {
        const lowerUser = user.toLowerCase();
        const lowerDomain = domain.toLowerCase();
        if (lowerUser === "git" && (lowerDomain === "github.com" || lowerDomain === "gitlab.com" || lowerDomain === "bitbucket.org")) {
          return full;
        }
        if (/^[1-9]x\.(?:png|jpe?g|webp|gif|svg|avif|ico|heic)$/i.test(domain)) {
          return full;
        }
        return `${user[0]}***@${domain}`;
      })
      .replace(/\br-[a-f0-9]{6,}\./gi, "r-[REDACTED].");
  }

  function suggestedAgentChecks(guide) {
    const cat = String(guide?.category || "generic");
    if (cat === "gateway_offline" || cat === "tunnel_offline") {
      return [
        "Check if the local `mgy` gateway is running: `mgy service status` and `curl -s http://127.0.0.1:58900/healthz`.",
        "If stopped, start it with `mgy service start` (or `mgy`); recommend `mgy service install` so closing the terminal will not stop the gateway.",
        "If local `/healthz` succeeds but remote access still fails (503), inspect `mgy service logs` and verify outbound TCP 443 to `*.multigravity.app`."
      ];
    }
    if (cat === "upstream_not_connected") {
      const reason = String(guide?.upstreamReason || "").trim().toLowerCase();
      if (reason === "ls_access_denied") {
        return [
          "Antigravity and `mgy` are running with mismatched privileges (e.g. Administrator vs normal user). Check process owners for both.",
          "Restart Antigravity and `mgy` under the same standard user account, then verify `mgy service status` and `mgy service logs`."
        ];
      }
      if (reason === "cli_missing_csrf") {
        return [
          "A manually started `agy` process is missing `--csrf_token`, so `mgy` cannot attach to it.",
          "Stop the manual `agy` process and start via `mgy -cli` (or set `MGY_AUTO_START_CLI=1` in `~/.multigravity/.env`), then verify `mgy service logs`."
        ];
      }
      if (reason === "ls_not_ready") {
        return [
          "Antigravity was detected but is still initializing or waiting on sign-in / a startup prompt.",
          "Wait for the Antigravity main window to finish loading, then check `curl -s http://127.0.0.1:58900/healthz` and `mgy service logs`."
        ];
      }
      return [
        "Check whether Antigravity desktop app or `agy` CLI is running and signed in on this computer.",
        "Verify gateway connectivity with `mgy service status`, `curl -s http://127.0.0.1:58900/healthz`, and `mgy service logs` (for headless CLI mode, run `mgy -cli`)."
      ];
    }
    if (cat === "auth_expired" || cat === "protocol_mismatch") {
      return [
        "Check `mgy version` (update via `mgy update` if outdated) and `mgy list` to inspect paired devices and E2EE status.",
        "Inspect `mgy service logs` for 401/426/E2EE errors. Do NOT run `mgy clear` without confirmation; if keys are out of sync, guide re-pairing via `mgy pair`."
      ];
    }
    if (cat === "network_unavailable" || cat === "gateway_timeout") {
      return [
        "Check `mgy service status`, `curl -s http://127.0.0.1:58900/healthz`, and `mgy lan status` to confirm local reachability and firewall rules for port 58900.",
        "Inspect `mgy service logs` for relay disconnects, proxy/VPN interference, or computer sleep interruptions."
      ];
    }
    if (cat === "upstream_stream_timeout") {
      return [
        "This is an upstream model stream timeout between desktop Antigravity and the cloud model API (e.g. `stream idle timeout` / `context deadline exceeded`), NOT a local `mgy` gateway connectivity or pairing failure (no need to troubleshoot local gateway reachability, firewall ports, or re-pair).",
        "Check the computer's network and proxy/VPN setup: if using a local proxy, enable TUN mode or switch to a more stable node that supports long-lived HTTP/2 and SSE streams to `*.googleapis.com`, and verify the computer did not sleep or switch networks mid-response.",
        "Long stream idle timeouts (such as 5m0s) also occur with very large contexts or high reasoning effort; advise running `/compact`, splitting the context/task smaller, lowering reasoning effort, or starting a new conversation."
      ];
    }
    if (cat === "upstream_model_network") {
      return [
        "This is an upstream network error between desktop Antigravity and the cloud model API, NOT a local `mgy` gateway connectivity or pairing failure (no need to troubleshoot local gateway reachability, firewall ports, or re-pair).",
        "Check the computer's internet connection and proxy/VPN setup: if using a local proxy, enable TUN mode or switch to a healthier node that can reach `*.googleapis.com` and `oauth2.googleapis.com`, and verify the computer did not sleep or drop its network.",
        "If the error persists across nodes, inspect desktop Antigravity logs to verify whether upstream TLS/DNS/proxy requests are failing."
      ];
    }
    if (cat === "gateway_validation") {
      return [
        "This HTTP 400 was rejected by the local `mgy` gateway's parameter validation (NOT upstream Antigravity). Do NOT run `mgy clear` or re-pair.",
        "Inspect the exact error code and message in Detail (and check `mgy version` / `mgy service logs`), then fix the rejected parameter or update the gateway via `mgy update` if the validation rule is outdated."
      ];
    }
    if (
      cat === "context_overflow" ||
      cat === "request_rejected" ||
      cat === "attachment_invalid" ||
      cat === "payload_too_large" ||
      cat === "not_found"
    ) {
      return [
        "Check `mgy version` and `mgy service logs` to confirm whether this error came from upstream Antigravity or a local payload/size limit.",
        "If it is a conversation/payload issue (e.g. context overflow, stale session, or oversized/corrupted attachment), explain the cause and recommend starting a new conversation or resending a smaller attachment."
      ];
    }
    if (cat === "file_access_restricted") {
      return [
        "Device pairing is valid (do NOT re-pair or run `mgy clear`). Check `mgy version` and update via `mgy update` (fixes Windows `file:///X:/` drive path handling).",
        "Inspect `mgy service logs` for `[Files] denied` to see the exact blocked path, and confirm it sits inside `$HOME`, a registered workspace, temp dir, or `ALLOWED_WORKSPACE_ROOTS` (and is not a sensitive secret/config path)."
      ];
    }
    if (cat === "file_not_found") {
      return [
        "The requested file returned HTTP 404 (not a missing conversation or auth error — do NOT re-pair or run `mgy clear`). Check `mgy version` and update via `mgy update` (fixes cross-session / multi-node Hub and cloud-to-local file routing).",
        "Inspect `mgy service logs` for `[Files] raw open failed` or `[Hub][Files]` to see which node/path missed, and verify the target file still exists on disk or that the owning Hub node is online."
      ];
    }
    if (cat === "rate_limited" || cat === "upstream_overloaded" || cat === "policy_blocked") {
      if (cat === "rate_limited" && String(guide?.technicalDetail || "").toLowerCase().includes("e2ee_decrypt_rate_limited")) {
        return [
          "This HTTP 429 is the gateway's E2EE decryption failure protection (`e2ee_decrypt_rate_limited`, triggered after repeated undecryptable requests within 1 minute), NOT an upstream model quota or rate limit.",
          "Pause retries for ~60 seconds until the cooldown window clears, then inspect `mgy list` and `mgy service logs` for E2EE decrypt errors. Do NOT run `mgy clear` without confirmation; if the gateway was reset or keys are out of sync, guide re-pairing via `mgy pair`."
        ];
      }
      return [
        "Inspect `mgy service logs` to distinguish upstream model quota/rate-limit, enterprise policy block, or relay anti-abuse throttling.",
        "Advise waiting, switching model/account, or checking upstream policy instead of changing gateway pairing config."
      ];
    }
    return [
      "Run read-only checks first: `mgy version`, `mgy service status`, `curl -s http://127.0.0.1:58900/healthz`, and `mgy service logs`.",
      "Identify the failing hop (phone/browser -> relay/LAN -> mgy -> Antigravity) and propose the minimal safe fix."
    ];
  }

  function formatReport(guide, hops = []) {
    const lines = [
      "Help me diagnose and fix this Multigravity issue on my computer (Multigravity connects my phone/browser to the local `mgy` gateway and Antigravity).",
      "Start with read-only checks, explain the likely root cause, and ask before running any destructive command (never run `mgy clear` or reveal tokens/secrets in `~/.multigravity`).",
      "",
      "[Multigravity Diagnostic]",
      `Category: ${guide.category}`
    ];
    const reason = String(guide.upstreamReason || "").trim();
    if (reason) lines.push(`Upstream-Reason: ${sanitizeForReport(reason)}`);
    lines.push(`Summary: ${sanitizeForReport(guide.title)}`);
    if (guide.technicalDetail) lines.push(`Detail: ${sanitizeForReport(guide.technicalDetail)}`);
    if (hops && hops.length) {
      lines.push("Link Probe:");
      for (const h of hops) {
        const mark = h.status === "ok" ? "OK" : h.status === "failed" ? "FAIL" : h.status === "warning" ? "WARN" : "SKIP";
        const lat = h.latencyMs ? ` (${h.latencyMs}ms)` : "";
        lines.push(`- [${mark}] ${h.title}${lat}: ${sanitizeForReport(h.detail)}`);
      }
    }
    const agentChecks = suggestedAgentChecks(guide);
    if (agentChecks.length) {
      lines.push("");
      lines.push("Suggested Agent Checks:");
      agentChecks.forEach((step, idx) => {
        lines.push(`${idx + 1}. ${step}`);
      });
    }
    return lines.join("\n");
  }

  function renderProbeHopsHtml(hops) {
    return hops.map((h) => {
      const cls = `err-hop-dot ${h.status}`;
      const lat = h.latencyMs ? `<span class="err-hop-ms">${h.latencyMs}ms</span>` : "";
      return `
        <div class="err-hop-row">
          <span class="${cls}" aria-hidden="true"></span>
          <div class="err-hop-body">
            <div class="err-hop-title">${esc(h.title)}${lat}</div>
            <div class="err-hop-detail">${esc(h.detail)}</div>
          </div>
        </div>
      `;
    }).join("");
  }

  async function copyText(text, btnEl) {
    try {
      await navigator.clipboard.writeText(text);
    } catch (_) {
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.style.position = "fixed";
      ta.style.opacity = "0";
      document.body.appendChild(ta);
      ta.select();
      try { document.execCommand("copy"); } catch (_) {}
      ta.remove();
    }
    if (btnEl) {
      const prev = btnEl.textContent;
      btnEl.textContent = tr("已复制");
      btnEl.classList.add("copied");
      setTimeout(() => {
        btnEl.textContent = prev;
        btnEl.classList.remove("copied");
      }, 1600);
    }
  }

  let _stateCounter = 0;
  const _stateStore = new Map();

  function launchLabelForTarget(target) {
    return target === "cli" ? tr("启动电脑端 Antigravity CLI") : tr("启动电脑端 Antigravity");
  }

  function isLaunchableUpstreamGuide(guide) {
    if (!guide || guide.category !== "upstream_not_connected") return false;
    const reason = String(guide.upstreamReason || "").toLowerCase();
    return !reason || reason === "antigravity_not_running";
  }

  function resolveRetryCallback(opts) {
    if (!opts) return null;
    if (typeof opts.onRetry === "function") return opts.onRetry;
    if (typeof opts.retryFn === "function") return opts.retryFn;
    const key = String(opts.retryFn || opts.onRetryCode || "").trim();
    if (!key) return null;
    if (key === "loadConversations(false)" || key === "loadConversations") {
      return () => { if (typeof window.loadConversations === "function") window.loadConversations(false); };
    }
    if (key === "loadChat(activeCascadeId, false)" || key === "loadChat") {
      return () => {
        if (typeof window.loadChat === "function") {
          window.loadChat(typeof activeCascadeId !== "undefined" ? activeCascadeId : null, false);
        }
      };
    }
    return null;
  }

  function renderErrorStateHtml(errOrMsg, opts = {}) {
    const guide = diagnoseChatError(errOrMsg, opts);
    const uid = `errdiag-${++_stateCounter}`;
    const retryCallback = resolveRetryCallback(opts);
    _stateStore.set(uid, { guide, hops: [], opts, retryCallback, isDialog: false });
    if (_stateStore.size > 24) {
      const firstKey = _stateStore.keys().next().value;
      _stateStore.delete(firstKey);
    }

    const sevClass = guide.severity === "critical" ? "critical" : "warning";
    const checksHtml = (guide.checks || []).map((step, i) => `
      <div class="err-diag-check-item">
        <span class="err-diag-check-num">${i + 1}</span>
        <span>${esc(step)}</span>
      </div>
    `).join("");

    const showLaunch = isLaunchableUpstreamGuide(guide) && Boolean(guide.canLaunchUpstream);
    const hasRetry = Boolean(retryCallback);
    const buttons = [];
    if (showLaunch) {
      buttons.push(`<button type="button" class="err-diag-btn primary" id="${uid}-launch" data-err-action="launch-upstream" data-err-uid="${uid}">${esc(launchLabelForTarget(guide.launchTarget))}</button>`);
      if (hasRetry) {
        buttons.push(`<button type="button" class="err-diag-btn secondary" id="${uid}-retry" data-err-action="retry" data-err-uid="${uid}">${esc(tr("重试"))}</button>`);
      }
    } else if (guide.primaryAction === "new_session" && opts.showNewSession) {
      buttons.push(`<button type="button" class="err-diag-btn primary" data-err-action="new-session" data-err-uid="${uid}">${esc(tr("新建对话测试"))}</button>`);
      if (hasRetry) {
        buttons.push(`<button type="button" class="err-diag-btn secondary" id="${uid}-retry" data-err-action="retry" data-err-uid="${uid}">${esc(tr("重试"))}</button>`);
      }
    } else if (hasRetry) {
      buttons.push(`<button type="button" class="err-diag-btn primary" id="${uid}-retry" data-err-action="retry" data-err-uid="${uid}">${esc(tr("重试"))}</button>`);
      if (opts.showNewSession && (guide.category === "request_rejected" || guide.category === "context_overflow" || guide.category === "not_found" || guide.category === "upstream_stream_timeout")) {
        buttons.push(`<button type="button" class="err-diag-btn secondary" data-err-action="new-session" data-err-uid="${uid}">${esc(tr("新建对话"))}</button>`);
      }
    }
    if (guide.showsLinkDiagnostics) {
      buttons.push(`<button type="button" class="err-diag-btn ghost" data-err-action="run-probe" data-err-uid="${uid}">${esc(tr("一键链路自检"))}</button>`);
    }

    if (isLaunchableUpstreamGuide(guide) && !showLaunch) {
      setTimeout(() => probeAndUpgradeLaunchButton(uid), 0);
    }

    return `
      <div class="err-diag-state ${sevClass}" id="${uid}">
        <div class="err-diag-icon">
          <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/>
            <line x1="12" y1="9" x2="12" y2="13"/>
            <line x1="12" y1="17" x2="12.01" y2="17"/>
          </svg>
        </div>
        <div class="err-diag-title">${esc(guide.title)}</div>
        <div class="err-diag-summary">${esc(guide.summary)}</div>
        ${checksHtml ? `<div class="err-diag-checklist"><div class="err-diag-checklist-label">${esc(tr("建议排查步骤"))}</div>${checksHtml}</div>` : ""}
        <div class="err-diag-probe hidden" id="${uid}-probe"></div>
        <div class="err-diag-launch-feedback hidden" id="${uid}-launch-feedback"></div>
        <div class="err-diag-actions" id="${uid}-actions">${buttons.join("")}</div>
        <div class="err-diag-tech-bar">
          <button type="button" class="err-diag-link" data-err-action="toggle-tech" data-err-uid="${uid}">${esc(tr("查看技术详情"))}</button>
          <button type="button" class="err-diag-link primary" data-err-action="copy-state-report" data-err-uid="${uid}">${esc(tr("复制诊断信息"))}</button>
        </div>
        <pre class="err-diag-tech hidden" id="${uid}-tech">${esc(guide.technicalDetail)}</pre>
      </div>
    `;
  }

  async function probeUpstreamLaunchCapability() {
    try {
      const resp = await fetch("/gateway/status", { cache: "no-store", _mgySkipGlobal401: true });
      if (!resp.ok) {
        return { canLaunch: false, target: "", alreadyConnected: false, reason: "" };
      }
      const data = await resp.json();
      if (data?.status === "connected" || data?.upstream?.is_healthy) {
        return { canLaunch: false, target: "", alreadyConnected: true, reason: "" };
      }
      const reason = String(data?.upstream_reason || "").trim().toLowerCase();
      const canLaunch = Boolean(data?.can_launch_upstream) && (!reason || reason === "antigravity_not_running");
      const target = String(data?.launch_target || "").trim().toLowerCase();
      return { canLaunch, target, alreadyConnected: false, reason };
    } catch (_) {
      return { canLaunch: false, target: "", alreadyConnected: false, reason: "" };
    }
  }

  async function launchUpstreamAndWait(opts = {}) {
    const target = String(opts?.targetHint || "").trim().toLowerCase();
    const onStatus = typeof opts?.onStatus === "function" ? opts.onStatus : () => {};
    const isCancelled = typeof opts?.isCancelled === "function" ? opts.isCancelled : () => false;

    onStatus(target === "cli" ? tr("正在唤醒电脑端 Antigravity CLI...") : tr("正在启动电脑端 Antigravity..."));

    try {
      const resp = await fetch("/gateway/upstream/launch", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: "{}",
        _mgySkipGlobal401: true
      });
      if (isCancelled()) return { ok: false, cancelled: true };
      const data = await resp.json().catch(() => ({}));
      const ok = typeof data?.ok === "boolean" ? data.ok : resp.ok;
      if (!ok) {
        return {
          ok: false,
          message: data?.message || tr("启动电脑端 Antigravity 失败，请检查电脑状态后重试")
        };
      }
      if (data?.status === "already_running") {
        return { ok: true, status: "already_running" };
      }
      if (data?.status === "already_starting") {
        onStatus(tr("已启动，等待服务就绪..."));
      }
    } catch (e) {
      if (isCancelled()) return { ok: false, cancelled: true };
      return {
        ok: false,
        message: e?.message || tr("启动电脑端 Antigravity 失败，请检查电脑状态后重试")
      };
    }

    const deadline = Date.now() + 25000;
    let lastReason = "";
    while (Date.now() < deadline) {
      await new Promise((r) => setTimeout(r, 1500));
      if (isCancelled()) return { ok: false, cancelled: true };
      try {
        const stResp = await fetch("/gateway/status", { cache: "no-store", _mgySkipGlobal401: true });
        if (!stResp.ok) continue;
        const st = await stResp.json();
        if (isCancelled()) return { ok: false, cancelled: true };
        if (st?.status === "connected" || st?.upstream?.is_healthy) {
          return { ok: true, status: "connected" };
        }
        const reason = String(st?.upstream_reason || "").trim().toLowerCase();
        if (reason) lastReason = reason;
        if (reason === "ls_not_ready") {
          onStatus(tr("已启动，等待服务就绪..."));
        } else if (reason === "ls_access_denied") {
          return {
            ok: false,
            message: tr("检测到电脑端 Antigravity 权限隔离（如管理员权限启动），请以相同权限运行 mgy 或用普通权限重启 Antigravity 后重试")
          };
        } else if (reason === "cli_missing_csrf") {
          return {
            ok: false,
            message: tr("检测到手动启动的 agy 缺少 --csrf_token，请改用 mgy -cli 或在 .env 中配置 MGY_AUTO_START_CLI=1")
          };
        }
      } catch (_) {}
    }

    if (isCancelled()) return { ok: false, cancelled: true };
    return {
      ok: false,
      timedOut: true,
      message: lastReason === "ls_not_ready"
        ? tr("电脑端可能停留在登录页或弹窗确认，请在电脑确认后点击重试")
        : tr("等待电脑端启动超时，请确认电脑端已打开 Antigravity 后点击重试")
    };
  }

  async function stopUpstreamAndWait(opts = {}) {
    const target = String(opts?.targetHint || "").trim().toLowerCase();
    const onStatus = typeof opts?.onStatus === "function" ? opts.onStatus : () => {};
    const isCancelled = typeof opts?.isCancelled === "function" ? opts.isCancelled : () => false;

    onStatus(target === "cli" ? tr("正在退出电脑端 Antigravity CLI...") : tr("正在退出电脑端 Antigravity..."));

    try {
      const resp = await fetch("/gateway/upstream/stop", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: "{}",
        _mgySkipGlobal401: true
      });
      if (isCancelled()) return { ok: false, cancelled: true };
      const data = await resp.json().catch(() => ({}));
      const ok = typeof data?.ok === "boolean" ? data.ok : resp.ok;
      if (!ok) {
        return {
          ok: false,
          code: data?.code || "",
          timedOut: data?.code === "stop_timed_out",
          message: data?.message || tr("退出电脑端 Antigravity 失败，请检查电脑状态后重试")
        };
      }
      if (data?.status === "stopped" || data?.status === "already_stopped") {
        return { ok: true, status: data.status, message: data?.message || "" };
      }
    } catch (e) {
      if (isCancelled()) return { ok: false, cancelled: true };
      return {
        ok: false,
        message: e?.message || tr("退出电脑端 Antigravity 失败，请检查电脑状态后重试")
      };
    }

    // Singleflight 202 "stopping": poll /gateway/status until disconnected.
    const deadline = Date.now() + 12000;
    while (Date.now() < deadline) {
      await new Promise((r) => setTimeout(r, 1200));
      if (isCancelled()) return { ok: false, cancelled: true };
      try {
        const stResp = await fetch("/gateway/status", { cache: "no-store", _mgySkipGlobal401: true });
        if (!stResp.ok) continue;
        const st = await stResp.json();
        if (isCancelled()) return { ok: false, cancelled: true };
        if (st?.status !== "connected" && !st?.upstream?.is_healthy) {
          return { ok: true, status: "stopped" };
        }
      } catch (_) {}
    }

    if (isCancelled()) return { ok: false, cancelled: true };
    return {
      ok: false,
      timedOut: true,
      message: tr("等待电脑端退出超时，请检查电脑端是否有未保存文件或确认弹窗")
    };
  }

  async function probeAndUpgradeLaunchButton(uid) {
    const entry = _stateStore.get(uid);
    const actionsEl = document.getElementById(`${uid}-actions`);
    if (!entry || !actionsEl || !actionsEl.isConnected) return;
    if (document.getElementById(`${uid}-launch`)) return;
    const cap = await probeUpstreamLaunchCapability();
    if (!actionsEl.isConnected) return;
    if (cap.alreadyConnected) {
      const retryBtn = document.getElementById(`${uid}-retry`);
      if (retryBtn) retryBtn.click();
      return;
    }
    if (!cap.canLaunch) return;
    const target = cap.target;
    entry.guide = { ...entry.guide, canLaunchUpstream: true, launchTarget: target };
    const retryBtn = document.getElementById(`${uid}-retry`);
    if (retryBtn) {
      retryBtn.classList.remove("primary");
      retryBtn.classList.add("secondary");
    }
    const launchBtn = document.createElement("button");
    launchBtn.type = "button";
    launchBtn.id = `${uid}-launch`;
    launchBtn.className = "err-diag-btn primary";
    launchBtn.textContent = launchLabelForTarget(target);
    launchBtn.addEventListener("click", () => launchUpstreamFromState(uid, launchBtn));
    actionsEl.insertBefore(launchBtn, actionsEl.firstChild);
  }

  async function launchUpstreamFromState(uid, btnEl) {
    const entry = _stateStore.get(uid);
    if (!entry || !btnEl || btnEl.disabled) return;
    const target = entry.guide?.launchTarget || "";
    const feedbackEl = document.getElementById(`${uid}-launch-feedback`);
    const retryBtn = document.getElementById(`${uid}-retry`);
    const origLabel = launchLabelForTarget(target);

    const setFeedback = (msg) => {
      if (!feedbackEl) return;
      if (msg) {
        feedbackEl.textContent = msg;
        feedbackEl.classList.remove("hidden");
      } else {
        feedbackEl.textContent = "";
        feedbackEl.classList.add("hidden");
      }
    };

    btnEl.disabled = true;
    if (retryBtn) retryBtn.disabled = true;
    setFeedback("");

    const triggerRecoveredRetry = () => {
      if (retryBtn) {
        retryBtn.disabled = false;
        retryBtn.click();
      } else if (entry.isDialog) {
        document.getElementById("dialog-error-troubleshoot")?.close();
        hideChatErrorBanner();
        if (typeof window.checkGatewayStatus === "function") window.checkGatewayStatus();
      }
    };

    const result = await launchUpstreamAndWait({
      targetHint: target,
      onStatus: (msg) => {
        if (btnEl.isConnected) btnEl.textContent = msg;
      },
      isCancelled: () => {
        if (!btnEl.isConnected) return true;
        if (entry.isDialog) {
          const dlg = document.getElementById("dialog-error-troubleshoot");
          if (!dlg || !dlg.open) return true;
        }
        return false;
      }
    });

    if (result.cancelled || !btnEl.isConnected) return;
    if (result.ok) {
      triggerRecoveredRetry();
      return;
    }
    setFeedback(result.message || tr("启动电脑端 Antigravity 失败，请检查电脑状态后重试"));
    btnEl.disabled = false;
    if (retryBtn) retryBtn.disabled = false;
    btnEl.textContent = origLabel;
  }

  async function runStateProbe(uid, btnEl) {
    const entry = _stateStore.get(uid);
    const box = document.getElementById(`${uid}-probe`);
    if (!entry || !box) return;
    if (btnEl) {
      btnEl.disabled = true;
      btnEl.textContent = tr("检测中...");
    }
    box.classList.remove("hidden");
    box.innerHTML = `<div class="err-diag-checklist-label">${esc(tr("链路自检结果"))}</div><div class="err-hop-detail">${esc(tr("正在探测网关与上游链路..."))}</div>`;
    const hops = await runLinkDiagnosticProbe();
    entry.hops = hops;
    box.innerHTML = `<div class="err-diag-checklist-label">${esc(tr("链路自检结果"))}</div>${renderProbeHopsHtml(hops)}`;
    if (btnEl) {
      btnEl.disabled = false;
      btnEl.textContent = tr("一键链路自检");
    }
  }

  function toggleTech(uid, btnEl) {
    const el = document.getElementById(`${uid}-tech`);
    if (!el) return;
    const isHidden = el.classList.toggle("hidden");
    if (btnEl) btnEl.textContent = isHidden ? tr("查看技术详情") : tr("收起技术详情");
  }

  function copyStateReport(uid, btnEl) {
    const entry = _stateStore.get(uid);
    if (!entry) return;
    copyText(formatReport(entry.guide, entry.hops), btnEl);
  }

  function renderGuidedBubbleCardHtml(guide, badgeText, rawText) {
    const uid = `bubbleerr-${++_stateCounter}`;
    _stateStore.set(uid, { guide, rawText });
    if (_stateStore.size > 48) {
      const firstKey = _stateStore.keys().next().value;
      _stateStore.delete(firstKey);
    }
    const sevClass = guide.severity === "critical" ? "critical" : "warning";
    const checksHtml = (guide.checks || []).map((c, idx) => `
      <div class="guided-err-check"><span class="guided-err-num">${idx + 1}.</span><span>${esc(c)}</span></div>
    `).join("");
    const newBtn = guide.primaryAction === "new_session"
      ? `<button type="button" class="err-diag-btn primary compact" data-err-action="new-session" data-err-uid="${uid}">${esc(tr("开启新会话"))}</button>`
      : "";
    return `
      <div class="guided-error-card ${sevClass}" id="${uid}">
        <div class="guided-err-head">
          <div class="guided-err-icon">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
              <path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"></path>
              <line x1="12" y1="9" x2="12" y2="13"></line>
              <line x1="12" y1="17" x2="12.01" y2="17"></line>
            </svg>
          </div>
          <div class="guided-err-titles">
            <span class="guided-err-badge">${esc(badgeText)}</span>
            <div class="guided-err-title">${esc(guide.title)}</div>
            <div class="guided-err-summary">${esc(guide.summary)}</div>
          </div>
        </div>
        ${checksHtml ? `<div class="guided-err-checks">${checksHtml}</div>` : ""}
        <div class="guided-err-foot">
          ${newBtn}
          <button type="button" class="err-diag-link" data-err-action="toggle-tech" data-err-uid="${uid}">${esc(tr("查看原始报错"))}</button>
          <button type="button" class="err-diag-link" data-err-action="copy-raw" data-err-uid="${uid}">${esc(tr("复制"))}</button>
        </div>
        <pre class="err-diag-tech hidden" id="${uid}-tech">${esc(rawText)}</pre>
      </div>
    `;
  }

  function copyRaw(uid, btnEl) {
    const entry = _stateStore.get(uid);
    if (!entry) return;
    copyText(entry.rawText || entry.guide?.technicalDetail || "", btnEl);
  }

  let _activeBannerState = null;

  function hideChatErrorBanner() {
    const el = document.getElementById("chat-error-banner");
    if (el) {
      el.classList.add("hidden");
      el.innerHTML = "";
    }
    _activeBannerState = null;
  }

  function showChatErrorBanner(errOrMsg, opts = {}) {
    const guide = diagnoseChatError(errOrMsg, opts);
    const el = document.getElementById("chat-error-banner");
    _activeBannerState = { guide, opts, hops: [] };
    if (!el) {
      if (typeof window.showToast === "function") {
        window.showToast(`${guide.title}${guide.checks?.[0] ? "：" + guide.checks[0] : ""}`, 4500);
      }
      return;
    }
    const sevClass = guide.severity === "critical" ? "critical" : "warning";
    const subHint = guide.checks?.[0] || guide.summary;
    el.className = `chat-error-banner ${sevClass}`;
    el.innerHTML = `
      <div class="ceb-main" role="button" tabindex="0" data-err-action="open-troubleshoot">
        <span class="ceb-icon" aria-hidden="true">⚠</span>
        <div class="ceb-text">
          <div class="ceb-title">${esc(guide.title)}</div>
          <div class="ceb-sub">${esc(subHint)}</div>
        </div>
        <span class="ceb-action">${esc(tr("排查 ›"))}</span>
      </div>
      <button type="button" class="ceb-close" aria-label="${esc(tr("关闭"))}" data-err-action="hide-banner">✕</button>
    `;
  }

  function openTroubleshootDialog() {
    const state = _activeBannerState;
    const dlg = document.getElementById("dialog-error-troubleshoot");
    const bodyEl = document.getElementById("err-troubleshoot-body");
    if (!state || !dlg || !bodyEl) return;

    const { guide, opts } = state;
    const checksHtml = (guide.checks || []).map((step, i) => `
      <div class="err-diag-check-item">
        <span class="err-diag-check-num">${i + 1}</span>
        <span>${esc(step)}</span>
      </div>
    `).join("");

    const uid = `dlgerr-${++_stateCounter}`;
    const retryCallback = resolveRetryCallback(opts);
    _stateStore.set(uid, { ...state, retryCallback, isDialog: true });

    const showLaunch = isLaunchableUpstreamGuide(guide) && Boolean(guide.canLaunchUpstream);
    const hasRetry = Boolean(retryCallback);
    const actions = [];
    if (showLaunch) {
      actions.push(`<button type="button" class="err-diag-btn primary" id="${uid}-launch" data-err-action="launch-upstream" data-err-uid="${uid}">${esc(launchLabelForTarget(guide.launchTarget))}</button>`);
      if (hasRetry) {
        actions.push(`<button type="button" class="err-diag-btn secondary" id="${uid}-retry" data-err-action="retry" data-err-uid="${uid}">${esc(tr("重试"))}</button>`);
      }
    } else if (guide.primaryAction === "new_session") {
      actions.push(`<button type="button" class="err-diag-btn primary" data-err-action="new-session" data-err-uid="${uid}">${esc(tr("新建对话测试"))}</button>`);
    } else if (hasRetry) {
      actions.push(`<button type="button" class="err-diag-btn primary" id="${uid}-retry" data-err-action="retry" data-err-uid="${uid}">${esc(tr("重试"))}</button>`);
    }
    if (guide.showsLinkDiagnostics) {
      actions.push(`<button type="button" class="err-diag-btn secondary" data-err-action="run-probe" data-err-uid="${uid}">${esc(tr("一键链路自检"))}</button>`);
    }

    bodyEl.innerHTML = `
      <div class="err-dlg-head ${guide.severity === "critical" ? "critical" : "warning"}">
        <div class="err-dlg-title">${esc(guide.title)}</div>
        <div class="err-dlg-summary">${esc(guide.summary)}</div>
      </div>
      ${checksHtml ? `<div class="err-diag-checklist"><div class="err-diag-checklist-label">${esc(tr("建议排查步骤"))}</div>${checksHtml}</div>` : ""}
      <div class="err-diag-probe hidden" id="${uid}-probe"></div>
      <div class="err-diag-launch-feedback hidden" id="${uid}-launch-feedback"></div>
      ${actions.length ? `<div class="err-diag-actions" id="${uid}-actions">${actions.join("")}</div>` : ""}
      <div class="err-diag-tech-bar">
        <button type="button" class="err-diag-link" data-err-action="toggle-tech" data-err-uid="${uid}">${esc(tr("查看技术详情"))}</button>
        <button type="button" class="err-diag-link primary" data-err-action="copy-state-report" data-err-uid="${uid}">${esc(tr("复制诊断信息"))}</button>
      </div>
      <pre class="err-diag-tech hidden" id="${uid}-tech">${esc(guide.technicalDetail)}</pre>
    `;

    const closeBtn = document.getElementById("btn-err-troubleshoot-close");
    if (closeBtn && !closeBtn.__bound) {
      closeBtn.__bound = true;
      closeBtn.addEventListener("click", () => dlg.close());
    }
    if (!dlg.open) {
      try { dlg.showModal(); } catch (_) { dlg.setAttribute("open", ""); }
    }
    if (isLaunchableUpstreamGuide(guide) && !showLaunch) {
      probeAndUpgradeLaunchButton(uid);
    }
  }

  function handleErrorDiagAction(btn) {
    if (!btn) return;
    const action = btn.getAttribute("data-err-action") || "";
    const uid = btn.getAttribute("data-err-uid") || "";
    const entry = uid ? _stateStore.get(uid) : null;
    switch (action) {
      case "launch-upstream":
        if (uid) launchUpstreamFromState(uid, btn);
        break;
      case "retry":
        if (entry?.isDialog) {
          document.getElementById("dialog-error-troubleshoot")?.close();
          hideChatErrorBanner();
        }
        if (typeof entry?.retryCallback === "function") {
          entry.retryCallback();
        }
        break;
      case "new-session":
        if (entry?.isDialog) {
          document.getElementById("dialog-error-troubleshoot")?.close();
          hideChatErrorBanner();
        }
        document.getElementById("btn-new")?.click();
        break;
      case "run-probe":
        if (uid) runStateProbe(uid, btn);
        break;
      case "toggle-tech":
        if (uid) toggleTech(uid, btn);
        break;
      case "copy-state-report":
        if (uid) copyStateReport(uid, btn);
        break;
      case "copy-raw":
        if (uid) copyRaw(uid, btn);
        break;
      case "open-troubleshoot":
        openTroubleshootDialog();
        break;
      case "hide-banner":
        hideChatErrorBanner();
        break;
    }
  }

  if (typeof document !== "undefined" && typeof document.addEventListener === "function") {
    document.addEventListener("click", (e) => {
      const target = e.target;
      if (!target || typeof target.closest !== "function") return;
      const btn = target.closest("[data-err-action]");
      if (!btn) return;
      handleErrorDiagAction(btn);
    });
    document.addEventListener("keydown", (e) => {
      if (e.key !== "Enter" && e.key !== " ") return;
      const target = e.target;
      if (!target || typeof target.closest !== "function") return;
      const btn = target.closest('[data-err-action="open-troubleshoot"]');
      if (!btn) return;
      e.preventDefault();
      openTroubleshootDialog();
    });
  }

  window.ErrorDiagnostics = {
    diagnose,
    diagnoseError,
    diagnoseChatError,
    buildHttpError,
    isTimeoutError,
    diagnoseChatBubbleError,
    runLinkDiagnosticProbe,
    formatReport,
    renderErrorStateHtml,
    renderGuidedBubbleCardHtml,
    showChatErrorBanner,
    hideChatErrorBanner,
    openTroubleshootDialog,
    runStateProbe,
    launchUpstreamFromState,
    probeUpstreamLaunchCapability,
    launchUpstreamAndWait,
    stopUpstreamAndWait,
    launchLabelForTarget,
    toggleTech,
    copyStateReport,
    copyRaw
  };
})();
