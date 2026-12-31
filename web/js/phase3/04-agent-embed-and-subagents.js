    // --- 8. <agent-embed> postMessage Bridge & sidecar:// links ---
    bindAgentEmbedBridge() {
      const parseEmbedNs = (rawUri) => {
        if (typeof window.parseMcpEmbedNamespace === "function") {
          return window.parseMcpEmbedNamespace(rawUri);
        }
        const s = String(rawUri || "").trim();
        const m = s.match(/^(ui|mcp):\/\/([^/?#]*)([^?#]*)(\?[^#]*)?/i);
        if (!m) return null;
        const host = (m[2] || "").trim();
        const q = m[4] ? new URLSearchParams(m[4].slice(1)) : null;
        const explicitServerName = (q && (q.get("serverName") || q.get("server") || "").trim()) || "";
        const serverName = explicitServerName || host;
        return { scheme: m[1].toLowerCase(), explicitServerName, serverName, host, appUri: s };
      };

      const buildHostContext = () => {
        const isDark = typeof window.isWebDarkTheme === "function" ? window.isWebDarkTheme() : true;
        return {
          theme: isDark ? "dark" : "light",
          platform: "web",
          displayMode: "inline",
          locale: navigator.language || "en-US",
          timeZone: (Intl && Intl.DateTimeFormat ? Intl.DateTimeFormat().resolvedOptions().timeZone : "") || "UTC",
          containerDimensions: { maxHeight: 520 },
          styles: {
            variables: isDark
              ? {
                  "--color-background-primary": "#0c0d10",
                  "--color-background-secondary": "#16181e",
                  "--color-background-tertiary": "#1f222a",
                  "--color-text-primary": "#f3f4f6",
                  "--color-text-secondary": "#9ca3af",
                  "--color-text-tertiary": "#6b7280",
                  "--color-border-primary": "rgba(255,255,255,0.12)",
                  "--color-border-secondary": "rgba(255,255,255,0.08)",
                  "--color-ring-primary": "#6366f1",
                  "--font-sans": "system-ui, -apple-system, BlinkMacSystemFont, sans-serif",
                }
              : {
                  "--color-background-primary": "#ffffff",
                  "--color-background-secondary": "#f8fafc",
                  "--color-background-tertiary": "#f1f5f9",
                  "--color-text-primary": "#111827",
                  "--color-text-secondary": "#4b5563",
                  "--color-text-tertiary": "#6b7280",
                  "--color-border-primary": "rgba(15,23,42,0.12)",
                  "--color-border-secondary": "rgba(15,23,42,0.08)",
                  "--color-ring-primary": "#4f46e5",
                  "--font-sans": "system-ui, -apple-system, BlinkMacSystemFont, sans-serif",
                },
          },
        };
      };

      const extractMessageText = (p) => {
        if (!p || typeof p !== "object") return "";
        if (typeof p.text === "string" && p.text.trim()) return p.text.trim();
        if (typeof p.message === "string" && p.message.trim()) return p.message.trim();
        if (Array.isArray(p.content)) {
          const texts = p.content
            .map((b) => (b && typeof b.text === "string" ? b.text.trim() : ""))
            .filter(Boolean);
          if (texts.length) return texts.join("\n");
        }
        return "";
      };

      const embedRateBuckets = typeof WeakMap === "function" ? new WeakMap() : null;
      const allowEmbedAction = (frame, bucketKey, maxHits, windowMs) => {
        if (!embedRateBuckets || !frame) return true;
        const now = Date.now();
        let perFrame = embedRateBuckets.get(frame);
        if (!perFrame) {
          perFrame = new Map();
          embedRateBuckets.set(frame, perFrame);
        }
        const stamps = (perFrame.get(bucketKey) || []).filter((ts) => now - ts < windowMs);
        if (stamps.length >= maxHits) return false;
        stamps.push(now);
        perFrame.set(bucketKey, stamps);
        return true;
      };

      window.addEventListener("message", async (e) => {
        if (!e.source) return;
        if (e.origin && e.origin !== "null" && e.origin !== location.origin) return;

        // CRIT-03: Strictly verify e.source belongs to a mounted controlled iframe.agent-embed-frame
        let sourceCard = null;
        let sourceFrame = null;
        const frames = document.querySelectorAll("iframe.agent-embed-frame");
        for (const f of frames) {
          if (f.isConnected && f.contentWindow === e.source) {
            sourceFrame = f;
            sourceCard = f.closest(".agent-embed-card");
            break;
          }
        }
        if (!sourceCard || !sourceFrame) return;

        const d = e.data;
        if (!d || typeof d !== "object") return;
        const action = d.method || d.type;
        if (!action) return;
        const params = (d.params && typeof d.params === "object") ? d.params : d;
        const reply = (ok, result, error) => {
          if (!sourceFrame.isConnected) return;
          const msg = d.jsonrpc
            ? { jsonrpc: d.jsonrpc, id: d.id }
            : { id: d.id, ok };
          if (ok) msg.result = result !== undefined ? result : {};
          else msg.error = d.jsonrpc ? { code: -32000, message: String(error || "request failed") } : error;
          sourceFrame.contentWindow?.postMessage?.(msg, "*");
        };
        const notify = (method, notifParams) => {
          if (!sourceFrame.isConnected) return;
          sourceFrame.contentWindow?.postMessage?.({
            jsonrpc: "2.0",
            method,
            params: notifParams,
          }, "*");
        };

        const cardSrc = sourceCard.getAttribute("data-src") || "";
        const cardCascadeId = sourceCard.getAttribute("data-cascade-id") || activeCascadeId || "";
        const embedNs = parseEmbedNs(cardSrc);
        const mcpCtx = sourceCard.__mgyMcpContext || null;
        const boundServer = (mcpCtx && mcpCtx.serverName) || sourceCard.getAttribute("data-mcp-server") || (embedNs ? embedNs.serverName : "");

        if (action === "ui/initialize") {
          const reqProto = typeof params.protocolVersion === "string" && params.protocolVersion.trim()
            ? params.protocolVersion.trim()
            : "2026-01-26";
          const initRes = {
            protocolVersion: reqProto,
            hostInfo: { name: "Multigravity", version: "1.0" },
            hostCapabilities: {
              openLinks: {},
              serverTools: {},
              serverResources: {},
              message: { text: {} },
            },
            hostContext: buildHostContext(),
          };
          sourceFrame.contentWindow?.postMessage?.({
            jsonrpc: d.jsonrpc || "2.0",
            id: d.id,
            result: initRes,
          }, "*");
        } else if (action === "ui/notifications/initialized") {
          if (mcpCtx) {
            if (mcpCtx.toolInput) {
              try {
                notify("ui/notifications/tool-input", { arguments: JSON.parse(mcpCtx.toolInput) });
              } catch (_) {}
            }
            if (mcpCtx.toolResult) {
              try {
                notify("ui/notifications/tool-result", JSON.parse(mcpCtx.toolResult));
              } catch (_) {}
            }
          }
        } else if (action === "ui/notifications/size-changed") {
          const h = Number(params.height);
          if (Number.isFinite(h) && h > 0 && !sourceCard.classList.contains("fullscreen")) {
            sourceFrame.style.height = `${Math.max(160, Math.min(Math.ceil(h), 520))}px`;
          }
        } else if (action === "ui/open-link") {
          if (typeof navigator !== "undefined" && navigator.userActivation && !navigator.userActivation.isActive) {
            reply(false, null, "User activation required to open links");
            return;
          }
          if (!allowEmbedAction(sourceFrame, "open-link", 5, 10000)) {
            reply(false, null, "Too many open-link requests");
            return;
          }
          const rawUrl = typeof params.url === "string" ? params.url.trim() : "";
          try {
            const parsedUrl = new URL(rawUrl);
            if (parsedUrl.protocol === "http:" || parsedUrl.protocol === "https:") {
              window.open(parsedUrl.toString(), "_blank", "noopener,noreferrer");
              reply(true, {});
            } else {
              reply(false, null, "Unsupported link URL");
            }
          } catch (_) {
            reply(false, null, "Invalid link URL");
          }
        } else if (action === "ping") {
          reply(true, {});
        } else if ((action === "sendMessage" || action === "ui/message") && extractMessageText(params)) {
          if (typeof navigator !== "undefined" && navigator.userActivation && !navigator.userActivation.isActive) {
            reply(false, null, "User activation required to send messages");
            return;
          }
          // Ignore any iframe-supplied cascadeId; lock strictly to the embed's bound active conversation.
          if (!cardCascadeId || cardCascadeId !== activeCascadeId) {
            reply(false, null, "Cross-session message denied");
            return;
          }
          if (!allowEmbedAction(sourceFrame, "send-message", 8, 15000)) {
            reply(false, null, "Too many message requests");
            return;
          }
          try {
            await rpc?.("SendUserCascadeMessage", {
              cascadeId: cardCascadeId,
              items: [{ text: extractMessageText(params) }],
              model: activeModel || undefined,
            });
            reply(true, d.jsonrpc ? {} : { ok: true });
          } catch (err) {
            reply(false, null, err.message);
          }
        } else if (action === "updateModelContext" && params.context) {
          if (typeof navigator !== "undefined" && navigator.userActivation && !navigator.userActivation.isActive) {
            reply(false, null, "User activation required to update context");
            return;
          }
          if (!cardCascadeId || cardCascadeId !== activeCascadeId) {
            reply(false, null, "Cross-session context update denied");
            return;
          }
          if (!allowEmbedAction(sourceFrame, "update-context", 32, 15000)) {
            reply(false, null, "Too many context update requests");
            return;
          }
          if (this.contextItems.length >= 32) {
            reply(false, null, "Context item limit reached");
            return;
          }
          this.contextItems.push({
            id: "embed-" + Date.now(),
            type: "file",
            label: String(params.label || "交互上下文").slice(0, 120),
            scopeItem: { codeContext: params.context },
          });
          this.renderContextChips();
          reply(true, { ok: true });
        } else if ((action === "callServerTool" || action === "tools/call") && (params.toolName || params.name)) {
          // Lock MCP tool invocation strictly to this embed's bound MCP App server namespace.
          if (!embedNs || !boundServer) {
            reply(false, null, "MCP tool bridge denied: embed is not bound to an MCP server");
            return;
          }
          if (!allowEmbedAction(sourceFrame, "tools-call", 30, 15000)) {
            reply(false, null, "Too many MCP tool requests");
            return;
          }
          const reqServer = params.serverName ? String(params.serverName).trim() : "";
          if (reqServer && reqServer.toLowerCase() !== boundServer.toLowerCase()) {
            reply(false, null, "Cross-server MCP tool call denied");
            return;
          }
          const reqUri = params.appUri || params.uri ? String(params.appUri || params.uri).trim() : "";
          if (reqUri) {
            const reqNs = parseEmbedNs(reqUri);
            const reqNsServer = (reqNs && (reqNs.explicitServerName || reqNs.serverName)) || "";
            if (!reqNs || (reqNsServer && reqNsServer.toLowerCase() !== boundServer.toLowerCase())) {
              reply(false, null, "Cross-app MCP URI denied");
              return;
            }
          }
          try {
            const toolName = String(params.toolName || params.name);
            const res = await fetch("/gateway/mcp/app/call", {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({
                toolName,
                arguments: (params.arguments && typeof params.arguments === "object") ? params.arguments : {},
                appUri: cardSrc,
                serverName: boundServer,
                cascadeId: cardCascadeId,
              }),
            });
            const payload = await res.json().catch(() => ({}));
            let resultPayload = payload;
            if (res.ok && d.jsonrpc && payload && typeof payload === "object") {
              if (payload.toolResult && typeof payload.toolResult === "object") {
                resultPayload = payload.toolResult;
              } else if (typeof payload.callToolResultJson === "string" && payload.callToolResultJson.trim()) {
                try { resultPayload = JSON.parse(payload.callToolResultJson); } catch (_) {}
              }
            }
            reply(res.ok, resultPayload, res.ok ? undefined : (payload.error || `HTTP ${res.status}`));
          } catch (err) {
            reply(false, null, err.message);
          }
        } else if (action === "resources/read" && params.uri) {
          if (!embedNs || !boundServer) {
            reply(false, null, "MCP resource bridge denied: embed is not bound to an MCP server");
            return;
          }
          if (!allowEmbedAction(sourceFrame, "resources-read", 60, 15000)) {
            reply(false, null, "Too many MCP resource requests");
            return;
          }
          const reqServer = params.serverName ? String(params.serverName).trim() : "";
          if (reqServer && reqServer.toLowerCase() !== boundServer.toLowerCase()) {
            reply(false, null, "Cross-server MCP resource read denied");
            return;
          }
          const reqUri = String(params.uri).trim();
          const reqNs = parseEmbedNs(reqUri);
          const reqNsServer = (reqNs && (reqNs.explicitServerName || reqNs.serverName)) || "";
          if (!reqNs || (reqNsServer && reqNsServer.toLowerCase() !== boundServer.toLowerCase())) {
            reply(false, null, "Invalid or cross-server MCP resource URI");
            return;
          }
          try {
            const res = await fetch("/gateway/mcp/app/resource", {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ uri: reqUri, serverName: boundServer }),
            });
            const payload = await res.json().catch(() => ({}));
            reply(res.ok, payload, res.ok ? undefined : (payload.error || `HTTP ${res.status}`));
          } catch (err) {
            reply(false, null, err.message);
          }
        }
      });
    },

    openSidecarUri(rawUri, displayTitle) {
      const raw = String(rawUri || "").trim();
      if (!/^sidecar:\/\//i.test(raw)) return false;
      const rest = raw.replace(/^sidecar:\/\//i, "").replace(/^\/+/, "");
      const sepIdx = rest.search(/[/?#]/);
      const sid = sepIdx >= 0 ? rest.slice(0, sepIdx) : rest;
      const sub = sepIdx >= 0 ? (rest[sepIdx] === "/" ? rest.slice(sepIdx) : "/" + rest.slice(sepIdx)) : "/";
      if (!sid || sid === "." || sid === ".." || !/^[A-Za-z0-9_.-]+$/.test(sid)) return false;
      const lowerSid = sid.toLowerCase();
      if (lowerSid === "swarm" || lowerSid === "swarm_board") {
        if (typeof SwarmManager !== "undefined" && SwarmManager.toggleSwarmModal) {
          SwarmManager.toggleSwarmModal(true);
          return true;
        }
      }
      if (/^(dashboard|automations|sidecars|schedule|schedules)$/i.test(sid)) {
        this._selectedAutomationId = null;
        this.openToolsBoard("automations");
        return true;
      }
      // Normalize subpath and block any '..' path traversal escaping /gateway/sidecar-ui/<sid>/
      let decodedSub = sub;
      try { decodedSub = decodeURIComponent(sub); } catch (_) {}
      if (/(?:^|[\\/])\.\.(?:[\\/]|$|[?#])/.test(sub) || /(?:^|[\\/])\.\.(?:[\\/]|$|[?#])/.test(decodedSub)) {
        return false;
      }
      let normSub;
      try {
        normSub = new URL(sub.startsWith("/") ? sub : "/" + sub, "https://sidecar.invalid");
      } catch (_) {
        return false;
      }
      for (const k of Array.from(normSub.searchParams.keys())) {
        const lk = k.toLowerCase();
        if (lk === "mgy_cascade" || lk === "mgy_theme" || lk === "ticket") {
          normSub.searchParams.delete(k);
        }
      }
      const rawCid = typeof activeCascadeId === "string" ? activeCascadeId.trim() : "";
      const isDraftCid = !rawCid || rawCid.startsWith("local_draft_") || rawCid.startsWith("draft_");
      const cid = !isDraftCid &&
        !(typeof this.isDraftConversation === "function" && this.isDraftConversation()) &&
        !(typeof this.isDraftSession === "function" && this.isDraftSession())
        ? rawCid
        : "";
      if (cid) {
        normSub.searchParams.set("mgy_cascade", cid);
      }
      const themeAttr = document.documentElement && typeof document.documentElement.getAttribute === "function"
        ? document.documentElement.getAttribute("data-theme")
        : null;
      const isLight = themeAttr === "light" || (!themeAttr && typeof window !== "undefined" && typeof window.matchMedia === "function" && window.matchMedia("(prefers-color-scheme: light)").matches);
      normSub.searchParams.set("mgy_theme", isLight ? "light" : "dark");
      const basePrefix = `/gateway/sidecar-ui/${encodeURIComponent(sid)}/`;
      const targetUrl = `/gateway/sidecar-ui/${encodeURIComponent(sid)}${normSub.pathname}${normSub.search}${normSub.hash}`;
      try {
        const checkUrl = new URL(targetUrl, location.origin);
        if (!checkUrl.pathname.startsWith(basePrefix)) return false;
      } catch (_) {
        return false;
      }
      const sheetTitle = typeof displayTitle === "string" && displayTitle.trim() ? displayTitle.trim() : sid;
      this.openSidecarSheet(sheetTitle, targetUrl);
      return true;
    },

    bindSidecarLinks() {
      document.addEventListener("click", (e) => {
        const link = e.target.closest('a[href^="sidecar://"]');
        if (!link) return;
        e.preventDefault();
        const raw = link.getAttribute("href") || "";
        this.openSidecarUri(raw);
      });
    },

    startAutomationWithPrompt() {
      this._selectedAutomationId = null;
      this._creatingAutomation = false;
      this._openAutomationPromptEditor = false;
      this.closeToolsBoard();
      const promptText = typeof t === "function" ? t("引导我创建一个定时自动化任务") : "引导我创建一个定时自动化任务";
      if (typeof ensureSlashCommands === "function") ensureSlashCommands();
      if (typeof startDraftSession === "function") {
        startDraftSession({
          isPure: true,
          name: "新对话",
          path: "",
          uri: "",
          rawId: "outside-of-project",
          prefillSlashCommands: [{ name: "automation", title: "automation", kind: "skill", icon: "schedule" }],
          prefillText: promptText,
        });
      }
    },

    _autoSlugify(name) {
      return String(name || "")
        .toLowerCase()
        .trim()
        .replace(/[^a-z0-9]+/g, "-")
        .replace(/^-+|-+$/g, "");
    },

    _parseAutoNextRunMs(str) {
      if (!str) return Number.MAX_SAFE_INTEGER;
      const ms = Date.parse(String(str).replace(" ", "T"));
      return Number.isFinite(ms) ? ms : Number.MAX_SAFE_INTEGER;
    },

    _extractAutoDataSources(prompt) {
      const text = String(prompt || "");
      if (!text) return [];
      const found = [];
      const pushUnique = (label) => {
        const clean = String(label || "").trim();
        if (!clean || found.includes(clean)) return;
        found.push(clean);
      };
      const known = [
        [/\bgithub\b|github\.com/i, "GitHub"],
        [/\bslack\b/i, "Slack"],
        [/\bgmail\b|google mail/i, "Gmail"],
        [/google calendar|\bcalendar\b/i, "Calendar"],
        [/\blinear\b/i, "Linear"],
        [/\bnotion\b/i, "Notion"],
        [/\bjira\b/i, "Jira"],
        [/\bdiscord\b/i, "Discord"],
        [/\btelegram\b/i, "Telegram"],
        [/\bwechat\b|微信/i, "WeChat"],
        [/\bsubstack\b/i, "Substack"],
        [/hacker\s*news|news\.ycombinator/i, "Hacker News"],
        [/\breddit\b/i, "Reddit"],
        [/\btwi(?:tter)?\b|x\.com/i, "X / Twitter"],
      ];
      for (const [re, label] of known) {
        if (re.test(text)) pushUnique(label);
      }
      const urls = text.match(/https?:\/\/([a-z0-9.-]+\.[a-z]{2,})/gi) || [];
      for (const u of urls.slice(0, 4)) {
        try {
          const host = new URL(u).hostname.replace(/^www\./, "");
          if (host) pushUnique(host);
        } catch (_) {}
      }
      return found.slice(0, 5);
    },

    _defaultAutoTimeZone() {
      try {
        return Intl.DateTimeFormat().resolvedOptions().timeZone || "";
      } catch (_) {
        return "";
      }
    },

    _parseAutoCron(rawExpr, fallbackTz) {
      let expr = String(rawExpr || "").trim();
      let timeZone = String(fallbackTz || "").trim();
      const tzMatch = expr.match(/^(?:CRON_TZ|TZ)=([^\s]+)\s+(.+)$/);
      if (tzMatch) {
        timeZone = tzMatch[1];
        expr = tzMatch[2].trim();
      }
      const base = {
        preset: "daily", // hourly | daily | weekdays | weekly | custom
        customKind: "every_hours", // every_hours | multi_days | monthly | raw
        hour: 9,
        minute: 0,
        weekday: 1,
        weekdays: [1, 3, 5],
        everyHours: 2,
        dayOfMonth: 1,
        timeZone: timeZone || this._defaultAutoTimeZone(),
        rawCron: expr || "0 9 * * *",
      };
      const parts = expr.split(/\s+/);
      if (parts.length !== 5) {
        return { ...base, preset: "custom", customKind: "raw", rawCron: expr || "0 9 * * *" };
      }
      const [minS, hourS, domS, monS, dowS] = parts;
      const minNum = /^\d+$/.test(minS) ? Number(minS) : NaN;
      const hourNum = /^\d+$/.test(hourS) ? Number(hourS) : NaN;

      if (minS === "0" && hourS === "*" && domS === "*" && monS === "*" && dowS === "*") {
        return { ...base, preset: "hourly", minute: 0 };
      }
      const everyHMatch = hourS.match(/^\*\/(\d+)$/);
      if (minS === "0" && everyHMatch && domS === "*" && monS === "*" && dowS === "*") {
        const n = Number(everyHMatch[1]);
        if ([2, 3, 4, 6, 8, 12].includes(n)) {
          return { ...base, preset: "custom", customKind: "every_hours", everyHours: n };
        }
      }
      if (Number.isFinite(minNum) && Number.isFinite(hourNum) && monS === "*") {
        if (domS === "*" && dowS === "*") {
          return { ...base, preset: "daily", hour: hourNum, minute: minNum };
        }
        if (domS === "*" && dowS === "1-5") {
          return { ...base, preset: "weekdays", hour: hourNum, minute: minNum };
        }
        if (domS === "*" && /^[0-7]$/.test(dowS)) {
          return { ...base, preset: "weekly", hour: hourNum, minute: minNum, weekday: Number(dowS) % 7 };
        }
        if (domS === "*" && /^[0-7](,[0-7])+$/.test(dowS)) {
          const days = Array.from(new Set(dowS.split(",").map((d) => Number(d) % 7))).sort((a, b) => a - b);
          return { ...base, preset: "custom", customKind: "multi_days", hour: hourNum, minute: minNum, weekdays: days };
        }
        if (/^\d+$/.test(domS) && dowS === "*") {
          const dom = Math.min(28, Math.max(1, Number(domS)));
          return { ...base, preset: "custom", customKind: "monthly", hour: hourNum, minute: minNum, dayOfMonth: dom };
        }
      }
      return { ...base, preset: "custom", customKind: "raw", rawCron: expr };
    },

    _buildAutoCron(draft) {
      const m = Math.min(59, Math.max(0, Number(draft.minute) || 0));
      const h = Math.min(23, Math.max(0, Number(draft.hour) || 0));
      let core = "";
      if (draft.preset === "hourly") {
        core = "0 * * * *";
      } else if (draft.preset === "daily") {
        core = `${m} ${h} * * *`;
      } else if (draft.preset === "weekdays") {
        core = `${m} ${h} * * 1-5`;
      } else if (draft.preset === "weekly") {
        core = `${m} ${h} * * ${Number(draft.weekday) % 7}`;
      } else if (draft.customKind === "every_hours") {
        core = `0 */${draft.everyHours || 2} * * *`;
      } else if (draft.customKind === "multi_days") {
        const days = (draft.weekdays && draft.weekdays.length ? draft.weekdays : [1]).slice().sort((a, b) => a - b);
        core = `${m} ${h} * * ${days.join(",")}`;
      } else if (draft.customKind === "monthly") {
        const dom = Math.min(28, Math.max(1, Number(draft.dayOfMonth) || 1));
        core = `${m} ${h} ${dom} * *`;
      } else {
        core = String(draft.rawCron || "").trim();
        if (/^(?:CRON_TZ|TZ)=/.test(core)) return core;
      }
      if (!core) return "";
      const tz = String(draft.timeZone || "").trim();
      return tz ? `CRON_TZ=${tz} ${core}` : core;
    },

    _humanizeAutoCron(rawExpr) {
      const expr = String(rawExpr || "").trim();
      if (!expr) return "";
      const d = this._parseAutoCron(expr, "");
      const pad = (n) => String(n).padStart(2, "0");
      const timeStr = `${pad(d.hour)}:${pad(d.minute)}`;
      const isZhHantLang = window.I18n?.isZhHant?.();
      const isZhHansLang = window.I18n?.isZhHans?.();
      const isJapanese = window.I18n?.isJa?.();
      const isTurkish = window.I18n?.isTr?.();
      const isVietnamese = window.I18n?.isVi?.();
      const isKorean = window.I18n?.isKo?.();
      const isPtBR = window.I18n?.isPtBR?.();
      const isRu = window.I18n?.isRu?.();
      const isEs = window.I18n?.isEs?.();
      const isDe = window.I18n?.isDe?.();
      const isFr = window.I18n?.isFr?.();
      const isId = window.I18n?.isId?.();
      const isTh = window.I18n?.isTh?.();
      const isIt = window.I18n?.isIt?.();
      const isPl = window.I18n?.isPl?.();
      const isAr = window.I18n?.isAr?.();
      const isUk = window.I18n?.isUk?.();
      const isHe = window.I18n?.isHe?.();
      const isMs = window.I18n?.isMs?.();
      const dayNames = isZhHantLang
        ? ["週日", "週一", "週二", "週三", "週四", "週五", "週六"]
        : (isZhHansLang
          ? ["周日", "周一", "周二", "周三", "周四", "周五", "周六"]
          : (isJapanese
            ? ["日曜", "月曜", "火曜", "水曜", "木曜", "金曜", "土曜"]
            : (isTurkish
              ? ["Paz", "Pzt", "Sal", "Çar", "Per", "Cum", "Cmt"]
              : (isVietnamese
                ? ["CN", "T2", "T3", "T4", "T5", "T6", "T7"]
                : (isKorean
                  ? ["일", "월", "화", "수", "목", "금", "토"]
                  : (isPtBR
                    ? ["Dom", "Seg", "Ter", "Qua", "Qui", "Sex", "Sáb"]
                    : (isRu
                      ? ["Вс", "Пн", "Вт", "Ср", "Чт", "Пт", "Сб"]
                      : (isEs
                        ? ["Dom", "Lun", "Mar", "Mié", "Jue", "Vie", "Sáb"]
                        : (isDe
                          ? ["So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"]
                          : (isFr
                            ? ["Dim", "Lun", "Mar", "Mer", "Jeu", "Ven", "Sam"]
                            : (isId
                              ? ["Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"]
                              : (isTh
                                ? ["อา.", "จ.", "อ.", "พ.", "พฤ.", "ศ.", "ส."]
                                : (isIt
                                  ? ["Dom", "Lun", "Mar", "Mer", "Gio", "Ven", "Sab"]
                                  : (isPl
                                    ? ["Nd", "Pn", "Wt", "Śr", "Cz", "Pt", "Sb"]
                                    : (isAr
                                      ? ["الأحد", "الإثنين", "الثلاثاء", "الأربعاء", "الخميس", "الجمعة", "السبت"]
                                      : (isUk
                                        ? ["Нд", "Пн", "Вт", "Ср", "Чт", "Пт", "Сб"]
                                        : (isHe
                                          ? ["יום א׳", "יום ב׳", "יום ג׳", "יום ד׳", "יום ה׳", "יום ו׳", "שבת"]
                                          : (isMs
                                            ? ["Ahd", "Isn", "Sel", "Rab", "Kha", "Jum", "Sab"]
                                            : ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"]))))))))))))))))));
      let label = expr;
      if (d.preset === "hourly") {
        label = isZhHantLang ? "每小時" : (isZhHansLang ? "每小时" : (isJapanese ? "毎時" : (isTurkish ? "Saatlik" : (isVietnamese ? "Mỗi giờ" : (isKorean ? "매시간" : (isPtBR ? "A cada hora" : (isRu ? "Каждый час" : (isEs ? "Cada hora" : (isDe ? "Stündlich" : (isFr ? "Toutes les heures" : (isId ? "Setiap jam" : (isTh ? "ทุกชั่วโมง" : (isIt ? "Ogni ora" : (isPl ? "Co godzinę" : (isAr ? "كل ساعة" : (isUk ? "Щогодини" : (isHe ? "מדי שעה" : (isMs ? "Setiap jam" : "Hourly"))))))))))))))))));
      } else if (d.preset === "daily") {
        label = (isZhHantLang || isZhHansLang) ? `每天 ${timeStr}` : (isJapanese ? `毎日 ${timeStr}` : (isTurkish ? `Her gün ${timeStr}` : (isVietnamese ? `Hằng ngày ${timeStr}` : (isKorean ? `매일 ${timeStr}` : (isPtBR ? `Diariamente ${timeStr}` : (isRu ? `Ежедневно ${timeStr}` : (isEs ? `Diariamente ${timeStr}` : (isDe ? `Täglich ${timeStr}` : (isFr ? `Tous les jours ${timeStr}` : (isId ? `Setiap hari ${timeStr}` : (isTh ? `ทุกวัน ${timeStr}` : (isIt ? `Ogni giorno ${timeStr}` : (isPl ? `Codziennie ${timeStr}` : (isAr ? `يوميًا ${timeStr}` : (isUk ? `Щодня ${timeStr}` : (isHe ? `מדי יום ${timeStr}` : (isMs ? `Setiap hari ${timeStr}` : `Daily ${timeStr}`)))))))))))))))));
      } else if (d.preset === "weekdays") {
        label = (isZhHantLang || isZhHansLang) ? `工作日 ${timeStr}` : (isJapanese ? `平日 ${timeStr}` : (isTurkish ? `Hafta içi ${timeStr}` : (isVietnamese ? `Ngày làm việc ${timeStr}` : (isKorean ? `평일 ${timeStr}` : (isPtBR ? `Dias úteis ${timeStr}` : (isRu ? `По будням ${timeStr}` : (isEs ? `Días laborables ${timeStr}` : (isDe ? `Werktags ${timeStr}` : (isFr ? `Jours ouvrés ${timeStr}` : (isId ? `Hari kerja ${timeStr}` : (isTh ? `วันทำงาน ${timeStr}` : (isIt ? `Giorni feriali ${timeStr}` : (isPl ? `Dni robocze ${timeStr}` : (isAr ? `أيام العمل ${timeStr}` : (isUk ? `У будні ${timeStr}` : (isHe ? `בימי חול ${timeStr}` : (isMs ? `Hari bekerja ${timeStr}` : `Weekdays ${timeStr}`)))))))))))))))));
      } else if (d.preset === "weekly") {
        const wDay = d.weekday % 7;
        label = (isZhHantLang || isZhHansLang)
          ? `每${dayNames[wDay]} ${timeStr}`
          : (isJapanese ? `毎週${dayNames[wDay]} ${timeStr}` : (isTurkish ? `Her ${dayNames[wDay]} ${timeStr}` : (isVietnamese ? `Mỗi ${dayNames[wDay]} ${timeStr}` : (isKorean ? `매주 ${dayNames[wDay]} ${timeStr}` : (isPtBR ? `${(wDay === 0 || wDay === 6) ? "Todo" : "Toda"} ${dayNames[wDay]} ${timeStr}` : (isRu ? `По ${dayNames[wDay]} ${timeStr}` : (isEs ? `Cada ${dayNames[wDay].toLowerCase()} ${timeStr}` : (isDe ? `Jeden ${dayNames[wDay]} ${timeStr}` : (isFr ? `Chaque ${dayNames[wDay].toLowerCase()} ${timeStr}` : (isId ? `Setiap ${dayNames[wDay]} ${timeStr}` : (isTh ? `ทุกวัน${dayNames[wDay]} ${timeStr}` : (isIt ? `Ogni ${dayNames[wDay].toLowerCase()} ${timeStr}` : (isPl ? `Co ${dayNames[wDay]} ${timeStr}` : (isAr ? `كل ${dayNames[wDay]} ${timeStr}` : (isUk ? `Що${dayNames[wDay].toLowerCase()} ${timeStr}` : (isHe ? `כל ${dayNames[wDay]} ${timeStr}` : (isMs ? `Setiap ${dayNames[wDay]} ${timeStr}` : `Every ${dayNames[wDay]} ${timeStr}`)))))))))))))))));
      } else if (d.customKind === "every_hours") {
        const arEveryHours = d.everyHours === 1 ? "كل ساعة" : (d.everyHours === 2 ? "كل ساعتين" : (d.everyHours >= 3 && d.everyHours <= 10 ? `كل ${d.everyHours} ساعات` : `كل ${d.everyHours} ساعة`));
        const heEveryHours = d.everyHours === 1 ? "מדי שעה" : (d.everyHours === 2 ? "כל שעתיים" : `כל ${d.everyHours} שעות`);
        label = isZhHantLang ? `每 ${d.everyHours} 小時` : (isZhHansLang ? `每 ${d.everyHours} 小时` : (isJapanese ? `${d.everyHours} 時間ごと` : (isTurkish ? `Her ${d.everyHours} sa` : (isVietnamese ? `Mỗi ${d.everyHours} giờ` : (isKorean ? `${d.everyHours}시간마다` : (isPtBR ? `A cada ${d.everyHours}h` : (isRu ? `Каждые ${d.everyHours} ч` : (isEs ? `Cada ${d.everyHours} h` : (isDe ? `Alle ${d.everyHours} Std.` : (isFr ? `Toutes les ${d.everyHours} h` : (isId ? `Setiap ${d.everyHours} jam` : (isTh ? `ทุก ${d.everyHours} ชม.` : (isIt ? `Ogni ${d.everyHours} h` : (isPl ? `Co ${d.everyHours} godz.` : (isAr ? arEveryHours : (isUk ? `Кожні ${d.everyHours} год` : (isHe ? heEveryHours : (isMs ? `Setiap ${d.everyHours} jam` : `Every ${d.everyHours}h`))))))))))))))))));
      } else if (d.customKind === "multi_days") {
        const sep = (isZhHantLang || isZhHansLang) ? "、" : (isJapanese ? "・" : (isAr ? "، " : ", "));
        const days = d.weekdays.map((x) => dayNames[x % 7]).join(sep);
        label = (isZhHantLang || isZhHansLang) ? `每${days} ${timeStr}` : (isJapanese ? `毎週${days} ${timeStr}` : (isKorean ? `매주 ${days} ${timeStr}` : `${days} ${timeStr}`));
      } else if (d.customKind === "monthly") {
        label = (isZhHantLang || isZhHansLang) ? `每月 ${d.dayOfMonth} 日 ${timeStr}` : (isJapanese ? `毎月 ${d.dayOfMonth} 日 ${timeStr}` : (isTurkish ? `Her ayın ${d.dayOfMonth}. günü ${timeStr}` : (isVietnamese ? `Ngày ${d.dayOfMonth} hằng tháng ${timeStr}` : (isKorean ? `매월 ${d.dayOfMonth}일 ${timeStr}` : (isPtBR ? `Todo dia ${d.dayOfMonth} ${timeStr}` : (isRu ? `${d.dayOfMonth}-го числа ${timeStr}` : (isEs ? `Día ${d.dayOfMonth} cada mes ${timeStr}` : (isDe ? `Monatlich am ${d.dayOfMonth}. ${timeStr}` : (isFr ? `Le ${d.dayOfMonth} du mois ${timeStr}` : (isId ? `Tgl ${d.dayOfMonth} tiap bulan ${timeStr}` : (isTh ? `ทุกวันที่ ${d.dayOfMonth} ${timeStr}` : (isIt ? `Il ${d.dayOfMonth} del mese ${timeStr}` : (isPl ? `${d.dayOfMonth}. dnia mies. ${timeStr}` : (isAr ? `اليوم ${d.dayOfMonth} شهريًا ${timeStr}` : (isUk ? `${d.dayOfMonth}-го числа ${timeStr}` : (isHe ? `ב-${d.dayOfMonth} לחודש ${timeStr}` : (isMs ? `Setiap ${d.dayOfMonth} haribulan ${timeStr}` : `Monthly day ${d.dayOfMonth} ${timeStr}`)))))))))))))))));
      } else {
        label = d.rawCron || expr;
      }
      const hasExplicitTz = /^(?:CRON_TZ|TZ)=([^\s]+)\s+/.exec(expr);
      return hasExplicitTz ? `${label} (${hasExplicitTz[1]})` : label;
    },

    _renderAutoScheduleEditorHtml(prefix, draft) {
      const pad = (n) => String(n).padStart(2, "0");
      const timeVal = `${pad(draft.hour)}:${pad(draft.minute)}`;
      const presets = [
        ["hourly", "每小时"],
        ["daily", "每天"],
        ["weekdays", "工作日"],
        ["weekly", "每周"],
        ["custom", "自定义"],
      ];
      const isChinese = window.I18n?.isZh?.();
      const isJapanese = window.I18n?.isJa?.();
      const isTurkish = window.I18n?.isTr?.();
      const isVietnamese = window.I18n?.isVi?.();
      const isKorean = window.I18n?.isKo?.();
      const isPtBR = window.I18n?.isPtBR?.();
      const isRu = window.I18n?.isRu?.();
      const isEs = window.I18n?.isEs?.();
      const isDe = window.I18n?.isDe?.();
      const isFr = window.I18n?.isFr?.();
      const isId = window.I18n?.isId?.();
      const isTh = window.I18n?.isTh?.();
      const isIt = window.I18n?.isIt?.();
      const isPl = window.I18n?.isPl?.();
      const isAr = window.I18n?.isAr?.();
      const isUk = window.I18n?.isUk?.();
      const isHe = window.I18n?.isHe?.();
      const isMs = window.I18n?.isMs?.();
      const dayLabels = isChinese
        ? ["日", "一", "二", "三", "四", "五", "六"]
        : (isJapanese
          ? ["日", "月", "火", "水", "木", "金", "土"]
          : (isTurkish
            ? ["Pz", "Pt", "Sa", "Ça", "Pe", "Cu", "Ct"]
            : (isVietnamese
              ? ["CN", "T2", "T3", "T4", "T5", "T6", "T7"]
              : (isKorean
                ? ["일", "월", "화", "수", "목", "금", "토"]
                : (isPtBR
                  ? ["Do", "Se", "Te", "Qa", "Qi", "Sx", "Sá"]
                  : (isRu
                    ? ["Вс", "Пн", "Вт", "Ср", "Чт", "Пт", "Сб"]
                    : (isEs
                      ? ["Do", "Lu", "Ma", "Mi", "Ju", "Vi", "Sá"]
                      : (isDe
                        ? ["So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"]
                        : (isFr
                          ? ["Di", "Lu", "Ma", "Me", "Je", "Ve", "Sa"]
                          : (isId
                            ? ["Mi", "Sn", "Sl", "Rb", "Km", "Jm", "Sb"]
                            : (isTh
                              ? ["อา", "จ", "อ", "พ", "พฤ", "ศ", "ส"]
                              : (isIt
                                ? ["Do", "Lu", "Ma", "Me", "Gi", "Ve", "Sa"]
                                : (isPl
                                  ? ["Nd", "Pn", "Wt", "Śr", "Cz", "Pt", "Sb"]
                                  : (isAr
                                    ? ["أح", "إث", "ثل", "أر", "خم", "جم", "سب"]
                                    : (isUk
                                      ? ["Нд", "Пн", "Вт", "Ср", "Чт", "Пт", "Сб"]
                                      : (isHe
                                        ? ["א׳", "ב׳", "ג׳", "ד׳", "ה׳", "ו׳", "ש׳"]
                                        : (isMs
                                          ? ["Ah", "Is", "Se", "Ra", "Kh", "Ju", "Sa"]
                                          : ["Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"])))))))))))))))));
      const rawCronPh = typeof t === "function" ? t("如 0 9 * * 1-5") : "如 0 9 * * 1-5";
      const tzPh = typeof t === "function" ? t("如 Asia/Shanghai") : "如 Asia/Shanghai";
      const needTime = draft.preset === "daily" || draft.preset === "weekdays" || draft.preset === "weekly" || (draft.preset === "custom" && (draft.customKind === "multi_days" || draft.customKind === "monthly"));
      const builtCron = this._buildAutoCron(draft);
      return `
        <div class="p3-auto-sched" data-sched-prefix="${prefix}">
          <div class="p3-auto-pill-row">
            ${presets.map(([k, lbl]) => `<button type="button" class="p3-auto-pill ${draft.preset === k ? "active" : ""}" data-sched-preset="${k}">${lbl}</button>`).join("")}
          </div>
          ${draft.preset === "weekly" ? `
            <div class="p3-auto-pill-row" style="margin-top:6px;">
              ${dayLabels.map((lbl, idx) => `<button type="button" class="p3-auto-day-chip ${draft.weekday === idx ? "active" : ""}" data-sched-weekday="${idx}">${lbl}</button>`).join("")}
            </div>
          ` : ""}
          ${draft.preset === "custom" ? `
            <div class="p3-auto-pill-row" style="margin-top:6px;">
              <button type="button" class="p3-auto-pill ${draft.customKind === "every_hours" ? "active" : ""}" data-sched-custom="every_hours">每隔数小时</button>
              <button type="button" class="p3-auto-pill ${draft.customKind === "multi_days" ? "active" : ""}" data-sched-custom="multi_days">每周多日</button>
              <button type="button" class="p3-auto-pill ${draft.customKind === "monthly" ? "active" : ""}" data-sched-custom="monthly">每月</button>
              <button type="button" class="p3-auto-pill ${draft.customKind === "raw" ? "active" : ""}" data-sched-custom="raw">原始 Cron</button>
            </div>
            ${draft.customKind === "every_hours" ? `
              <div class="p3-auto-pill-row" style="margin-top:6px;">
                ${[2, 3, 4, 6, 8, 12].map((n) => `<button type="button" class="p3-auto-pill ${draft.everyHours === n ? "active" : ""}" data-sched-every-h="${n}">每 ${n} 小时</button>`).join("")}
              </div>
            ` : ""}
            ${draft.customKind === "multi_days" ? `
              <div class="p3-auto-pill-row" style="margin-top:6px;">
                ${dayLabels.map((lbl, idx) => `<button type="button" class="p3-auto-day-chip ${(draft.weekdays || []).includes(idx) ? "active" : ""}" data-sched-multiday="${idx}">${lbl}</button>`).join("")}
              </div>
            ` : ""}
            ${draft.customKind === "monthly" ? `
              <div class="p3-auto-inline-row" style="margin-top:6px;">
                <span class="p3-auto-field-label">每月几日 (1-28)</span>
                <input type="number" min="1" max="28" class="p3-input p3-auto-compact-input" data-sched-dom value="${draft.dayOfMonth || 1}" />
              </div>
            ` : ""}
            ${draft.customKind === "raw" ? `
              <input type="text" class="p3-input monospaced" style="margin-top:6px;" data-sched-raw value="${escapeHtml(draft.rawCron || "")}" placeholder="${escapeHtml(rawCronPh)}" />
            ` : ""}
          ` : ""}
          <div class="p3-auto-inline-grid" style="margin-top:8px;">
            ${needTime ? `
              <div>
                <span class="p3-auto-field-label">执行时间</span>
                <input type="time" class="p3-input" data-sched-time value="${timeVal}" />
              </div>
            ` : ""}
            <div style="flex:1;">
              <span class="p3-auto-field-label">时区（IANA，可选）</span>
              <input type="text" class="p3-input monospaced" data-sched-tz value="${escapeHtml(draft.timeZone || "")}" placeholder="${escapeHtml(tzPh)}" />
            </div>
          </div>
          <div class="p3-auto-cron-preview monospaced" data-sched-preview>
            <span>${escapeHtml(this._humanizeAutoCron(builtCron) || builtCron)}</span>
            <span style="opacity:.65;">${escapeHtml(builtCron)}</span>
          </div>
        </div>`;
    },

    _mountAutoScheduleEditor(container, prefix, draft, onChange) {
      if (!container) return;
      const render = () => {
        container.innerHTML = this._renderAutoScheduleEditorHtml(prefix, draft);
        const notify = () => {
          const built = this._buildAutoCron(draft);
          const prev = container.querySelector("[data-sched-preview]");
          if (prev) {
            prev.innerHTML = `<span>${escapeHtml(this._humanizeAutoCron(built) || built)}</span><span style="opacity:.65;">${escapeHtml(built)}</span>`;
          }
          onChange?.(built);
        };
        container.querySelectorAll("[data-sched-preset]").forEach((btn) => {
          btn.addEventListener("click", () => {
            draft.preset = btn.getAttribute("data-sched-preset");
            render();
            onChange?.(this._buildAutoCron(draft));
          });
        });
        container.querySelectorAll("[data-sched-custom]").forEach((btn) => {
          btn.addEventListener("click", () => {
            draft.customKind = btn.getAttribute("data-sched-custom");
            render();
            onChange?.(this._buildAutoCron(draft));
          });
        });
        container.querySelectorAll("[data-sched-weekday]").forEach((btn) => {
          btn.addEventListener("click", () => {
            draft.weekday = Number(btn.getAttribute("data-sched-weekday"));
            render();
            onChange?.(this._buildAutoCron(draft));
          });
        });
        container.querySelectorAll("[data-sched-multiday]").forEach((btn) => {
          btn.addEventListener("click", () => {
            const d = Number(btn.getAttribute("data-sched-multiday"));
            const set = new Set(draft.weekdays || []);
            if (set.has(d)) {
              if (set.size > 1) set.delete(d);
            } else {
              set.add(d);
            }
            draft.weekdays = Array.from(set).sort((a, b) => a - b);
            render();
            onChange?.(this._buildAutoCron(draft));
          });
        });
        container.querySelectorAll("[data-sched-every-h]").forEach((btn) => {
          btn.addEventListener("click", () => {
            draft.everyHours = Number(btn.getAttribute("data-sched-every-h"));
            render();
            onChange?.(this._buildAutoCron(draft));
          });
        });
        container.querySelector("[data-sched-dom]")?.addEventListener("input", (e) => {
          draft.dayOfMonth = Math.min(28, Math.max(1, Number(e.target.value) || 1));
          notify();
        });
        container.querySelector("[data-sched-raw]")?.addEventListener("input", (e) => {
          draft.rawCron = e.target.value;
          notify();
        });
        container.querySelector("[data-sched-time]")?.addEventListener("input", (e) => {
          const [hh, mm] = String(e.target.value || "09:00").split(":").map(Number);
          if (Number.isFinite(hh)) draft.hour = hh;
          if (Number.isFinite(mm)) draft.minute = mm;
          notify();
        });
        container.querySelector("[data-sched-tz]")?.addEventListener("input", (e) => {
          draft.timeZone = e.target.value.trim();
          notify();
        });
      };
      render();
    },

    async _fetchAutoPickerDeps() {
      const [mRes, pRes] = await Promise.all([
        fetch("/gateway/models").catch(() => null),
        fetch("/gateway/projects").catch(() => null),
      ]);
      const mData = mRes ? await mRes.json().catch(() => ({})) : {};
      const pData = pRes ? await pRes.json().catch(() => ({})) : {};
      const models = Array.isArray(mData.models) ? mData.models : [];
      const rawProjects = Array.isArray(pData.projects) ? pData.projects : (Array.isArray(pData) ? pData : []);
      const seen = new Set();
      const projects = [];
      for (const p of rawProjects) {
        const pid = String(p.projectId || p.id || "").trim();
        if (!pid || pid === "outside-of-project" || seen.has(pid)) continue;
        seen.add(pid);
        const label = p.name || (p.path ? p.path.split("/").filter(Boolean).pop() : "") || pid;
        projects.push({ id: pid, name: label });
      }
      return { models, projects };
    },

    async renderCreateAutomationForm(body, existingList) {
      const { models, projects } = await this._fetchAutoPickerDeps();
      const existingIds = new Set((existingList || []).map((x) => String(x.id || "").toLowerCase()));
      const draft = this._parseAutoCron("0 9 * * *", this._defaultAutoTimeZone());

      const modelOptionsHtml = [
        `<option value="">默认模型</option>`,
        ...models.map((m) => `<option value="${escapeHtml(m.id)}">${escapeHtml(m.name || m.id)}</option>`),
      ].join("");
      const projectOptionsHtml = [
        `<option value="">不绑定项目（独立运行）</option>`,
        ...projects.map((p) => `<option value="${escapeHtml(p.id)}">${escapeHtml(p.name)}</option>`),
      ].join("");

      body.innerHTML = `
        <div class="p3-section-header" style="margin-bottom:10px;">
          <button type="button" class="p3-mini-btn" id="btn-auto-create-back">← 返回列表</button>
          <span style="font-weight:600;">手动新建定时任务</span>
        </div>
        <div class="p3-form-card">
          <label class="p3-auto-field-label">任务名称</label>
          <input type="text" id="p3-create-auto-name" class="p3-input" placeholder="任务名称 (如 晨间代码巡检)" />
          <div id="p3-create-auto-slug-hint" class="p3-auto-slug-hint hidden"></div>

          <label class="p3-auto-field-label" style="margin-top:10px;">触发计划</label>
          <div id="p3-create-auto-sched-mount"></div>

          <div class="p3-auto-inline-grid" style="margin-top:10px;">
            <div style="flex:1;">
              <label class="p3-auto-field-label">执行模型</label>
              <select id="p3-create-auto-model" class="p3-input">${modelOptionsHtml}</select>
            </div>
            <div style="flex:1;">
              <label class="p3-auto-field-label">所属项目</label>
              <select id="p3-create-auto-project" class="p3-input">${projectOptionsHtml}</select>
            </div>
          </div>

          <label class="p3-auto-field-label" style="margin-top:10px;">执行指令（Prompt）</label>
          <textarea id="p3-create-auto-prompt" class="p3-textarea" rows="6" placeholder="描述任务触发时 Agent 需要完成的具体工作与输出格式…"></textarea>

          <div class="p3-row" style="margin-top:10px;">
            <span style="font-size:12.5px;opacity:.85;">每次运行复用同一会话</span>
            <label class="wf-switch"><input type="checkbox" id="p3-create-auto-reuse"><span class="wf-switch-slider"></span></label>
          </div>

          <div class="p3-row" style="margin-top:8px;">
            <span style="font-size:12.5px;opacity:.85;">创建后立即启用</span>
            <label class="wf-switch"><input type="checkbox" id="p3-create-auto-enabled" checked><span class="wf-switch-slider"></span></label>
          </div>

          <div class="p3-form-actions" style="margin-top:12px;">
            <button type="button" class="p3-mini-btn" id="btn-auto-create-cancel">取消</button>
            <button type="button" class="p3-mini-btn primary" id="btn-auto-create-submit">创建任务</button>
          </div>
        </div>`;

      this._mountAutoScheduleEditor(document.getElementById("p3-create-auto-sched-mount"), "create", draft);

      const nameInput = document.getElementById("p3-create-auto-name");
      const slugHint = document.getElementById("p3-create-auto-slug-hint");
      const updateSlugHint = () => {
        const slug = this._autoSlugify(nameInput?.value || "");
        if (!slugHint) return false;
        if (!slug) {
          slugHint.classList.add("hidden");
          slugHint.textContent = "";
          return false;
        }
        const dup = existingIds.has(slug);
        slugHint.classList.remove("hidden");
        slugHint.classList.toggle("error", dup);
        slugHint.textContent = dup ? `ID「${slug}」已存在，请换一个任务名称` : `ID: ${slug}`;
        return dup;
      };
      nameInput?.addEventListener("input", updateSlugHint);

      const leaveCreate = () => {
        this._creatingAutomation = false;
        this.renderToolsTab(false);
      };
      document.getElementById("btn-auto-create-back")?.addEventListener("click", leaveCreate);
      document.getElementById("btn-auto-create-cancel")?.addEventListener("click", leaveCreate);
      document.getElementById("btn-auto-create-submit")?.addEventListener("click", async () => {
        const name = nameInput?.value.trim() || "";
        const cron = this._buildAutoCron(draft).trim();
        const model = document.getElementById("p3-create-auto-model")?.value || "";
        const projectId = document.getElementById("p3-create-auto-project")?.value || "";
        const prompt = document.getElementById("p3-create-auto-prompt")?.value.trim() || "";
        const enabled = !!document.getElementById("p3-create-auto-enabled")?.checked;
        const reuseConversation = !!document.getElementById("p3-create-auto-reuse")?.checked;
        if (!name || !cron || !prompt) {
          showToast?.("请填写任务名称、触发计划和执行指令");
          return;
        }
        if (updateSlugHint()) {
          showToast?.("已存在同 ID 的定时任务");
          return;
        }
        const btn = document.getElementById("btn-auto-create-submit");
        if (btn) btn.disabled = true;
        const r = await fetch("/gateway/automations/create", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ name, cron, model, projectId, prompt, enabled, reuseConversation }),
        });
        const d = await r.json().catch(() => ({}));
        if (!r.ok || d.ok === false) {
          if (btn) btn.disabled = false;
          showToast?.("创建失败: " + (d.error || r.status));
          return;
        }
        this._creatingAutomation = false;
        showToast?.("已创建定时任务");
        this.renderToolsTab(false);
      });
    },

    async renderAutomationDetail(body, sc, allEvents, openPromptImmediately = false) {
      const running = !!(sc.enabled || /^(running|ready)$/i.test(sc.status || ""));
      const taskEvents = (allEvents || []).filter((ev) =>
        (ev.sidecarId && ev.sidecarId === sc.id) || ev.scheduleId === sc.id || ev.scheduleId === sc.name
      );
      const { models, projects } = await this._fetchAutoPickerDeps();

      const modelLabel = (models.find((m) => m.id === sc.model)?.name) || sc.model || "默认模型";
      const wsName = sc.projectName || (sc.workspaceUri ? sc.workspaceUri.replace(/^file:\/\//, "").split("/").filter(Boolean).pop() : "") || "不绑定项目";
      const scheduleLabel = this._humanizeAutoCron(sc.cronExpression || "") || sc.cronExpression || "未设置";
      const dataSources = this._extractAutoDataSources(sc.prompt || "");
      const promptRaw = String(sc.prompt || "");
      const isLongPrompt = promptRaw.length > 480;
      const promptRenderedHtml = promptRaw
        ? (typeof renderMarkdown === "function" ? renderMarkdown(promptRaw) : `<div style="white-space:pre-wrap;">${escapeHtml(promptRaw)}</div>`)
        : `<div style="opacity:.6;">${escapeHtml(typeof t === "function" ? t("暂无执行指令") : "暂无执行指令")}</div>`;

      const modelOptionsHtml = [
        `<option value="">默认模型</option>`,
        ...models.map((m) => `<option value="${escapeHtml(m.id)}" ${sc.model === m.id ? "selected" : ""}>${escapeHtml(m.name || m.id)}</option>`),
        ...(sc.model && !models.some((m) => m.id === sc.model) ? [`<option value="${escapeHtml(sc.model)}" selected>${escapeHtml(sc.model)}</option>`] : []),
      ].join("");

      const projectOptionsHtml = [
        `<option value="">不绑定项目（独立运行）</option>`,
        ...projects.map((p) => `<option value="${escapeHtml(p.id)}" ${sc.projectId === p.id ? "selected" : ""}>${escapeHtml(p.name)}</option>`),
        ...(sc.projectId && !projects.some((p) => p.id === sc.projectId) ? [`<option value="${escapeHtml(sc.projectId)}" selected>${escapeHtml(sc.projectName || sc.projectId)}</option>`] : []),
      ].join("");

      const statusLabelMap = {
        running: "运行中",
        needs_input: "等待确认",
        failed: "失败",
        ok: "已完成",
      };

      body.innerHTML = `
        <div class="p3-section-header" style="margin-bottom:10px;">
          <button type="button" class="p3-mini-btn" id="btn-auto-back">← 返回列表</button>
          <div style="display:flex;gap:6px;align-items:center;">
            <button type="button" class="p3-mini-btn" id="btn-auto-detail-logs">日志</button>
            ${running ? `<button type="button" class="p3-mini-btn" id="btn-auto-detail-restart">重启</button>` : ""}
            <button type="button" class="p3-mini-btn danger" id="btn-auto-detail-del">删除</button>
          </div>
        </div>

        <div class="p3-form-card" style="margin-bottom:10px;">
          <div style="display:flex;align-items:flex-start;justify-content:space-between;gap:10px;">
            <div style="flex:1;min-width:0;">
              <div id="p3-auto-title-view" style="display:flex;align-items:center;gap:6px;">
                <span style="font-size:16px;font-weight:700;word-break:break-word;">${escapeHtml(sc.name || sc.id)}</span>
                <button type="button" class="p3-mini-btn p3-auto-icon-btn" id="btn-auto-title-edit" title="修改名称">✎</button>
              </div>
              <div id="p3-auto-title-editor" class="hidden" style="display:flex;gap:6px;align-items:center;">
                <input type="text" id="p3-edit-auto-name" class="p3-input" value="${escapeHtml(sc.name || "")}" style="margin:0;flex:1;" />
                <button type="button" class="p3-mini-btn primary" id="btn-auto-title-save">保存</button>
                <button type="button" class="p3-mini-btn" id="btn-auto-title-cancel">取消</button>
              </div>
              <div style="font-size:11.5px;opacity:.75;margin-top:4px;">
                <span class="p3-badge ${running ? "ok" : ""}">${running ? "计划运行" : "已暂停"}</span>
                ${running && sc.nextRunAt ? ` · ${escapeHtml(typeof t === "function" ? t("下次") : "下次")} ${escapeHtml(sc.nextRunAt)}` : ""}
                ${sc.lastRunAt ? ` · ${escapeHtml(typeof t === "function" ? t("上次") : "上次")} ${escapeHtml(sc.lastRunAt)}` : ""}
              </div>
            </div>
            <div style="display:flex;gap:8px;align-items:center;flex-shrink:0;">
              <button type="button" class="p3-mini-btn" id="btn-auto-detail-run" ${running ? "" : "disabled"} title="${running ? "立即运行" : "请先启动任务"}">▶ 运行</button>
              <label class="wf-switch" title="${running ? "暂停" : "启用"}">
                <input type="checkbox" id="p3-auto-detail-switch" ${running ? "checked" : ""}>
                <span class="wf-switch-slider"></span>
              </label>
            </div>
          </div>
          ${sc.lastError ? `<div style="color:#ef4444;font-size:12px;padding:6px 8px;border-radius:8px;background:rgba(239,68,68,.1);margin-top:8px;">${escapeHtml(sc.lastError)}</div>` : ""}
        </div>

        <div class="p3-form-card" style="margin-bottom:10px;">
          <div class="p3-auto-config-summary" id="btn-auto-config-toggle" role="button" tabindex="0">
            <div style="flex:1;min-width:0;">
              <div style="font-size:12px;font-weight:600;opacity:.7;margin-bottom:4px;">运行配置（点击编辑）</div>
              <div class="p3-auto-config-chips">
                <span class="p3-auto-chip">⏱ ${escapeHtml(scheduleLabel)}</span>
                <span class="p3-auto-chip">🤖 ${escapeHtml(modelLabel)}</span>
                <span class="p3-auto-chip">📁 ${escapeHtml(wsName)}</span>
                ${sc.reuseConversation ? `<span class="p3-auto-chip">🔁 ${escapeHtml(typeof t === "function" ? t("复用同一会话") : "复用同一会话")}</span>` : ""}
              </div>
            </div>
            <span id="p3-auto-config-chevron" style="opacity:.55;font-size:13px;">✎</span>
          </div>
          <div id="p3-auto-config-editor" class="hidden" style="margin-top:10px;padding-top:10px;border-top:1px solid rgba(120,120,128,.2);">
            <label class="p3-auto-field-label">触发计划</label>
            <div id="p3-edit-auto-sched-mount"></div>
            <div class="p3-auto-inline-grid" style="margin-top:10px;">
              <div style="flex:1;">
                <label class="p3-auto-field-label">执行模型</label>
                <select id="p3-edit-auto-model" class="p3-input">${modelOptionsHtml}</select>
              </div>
              <div style="flex:1;">
                <label class="p3-auto-field-label">所属项目</label>
                <select id="p3-edit-auto-project" class="p3-input">${projectOptionsHtml}</select>
              </div>
            </div>
            <div class="p3-row" style="margin-top:10px;">
              <span style="font-size:12.5px;opacity:.85;">每次运行复用同一会话</span>
              <label class="wf-switch"><input type="checkbox" id="p3-edit-auto-reuse" ${sc.reuseConversation ? "checked" : ""}><span class="wf-switch-slider"></span></label>
            </div>
            <div class="p3-form-actions" style="margin-top:10px;">
              <button type="button" class="p3-mini-btn" id="btn-auto-config-cancel">取消</button>
              <button type="button" class="p3-mini-btn primary" id="btn-auto-config-save">保存配置</button>
            </div>
          </div>
        </div>

        <div class="p3-form-card" style="margin-bottom:10px;">
          <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;margin-bottom:8px;">
            <span style="font-size:13px;font-weight:600;">执行指令（Prompt）</span>
            <button type="button" class="p3-mini-btn primary" id="btn-auto-prompt-edit">✎ 编辑指令</button>
          </div>
          <div id="p3-auto-prompt-view">
            <div id="p3-auto-prompt-md" class="p3-auto-prompt-md ${isLongPrompt ? "collapsed" : ""}" data-i18n-skip="1">${promptRenderedHtml}</div>
            ${isLongPrompt ? `<button type="button" class="p3-mini-btn" id="btn-auto-prompt-expand" style="margin-top:6px;">展开完整指令</button>` : ""}
            ${dataSources.length > 0 ? `
              <div class="p3-auto-sources">
                <span style="opacity:.65;">读取：</span>
                ${dataSources.map((src) => `<span class="p3-auto-chip">${escapeHtml(src)}</span>`).join("")}
              </div>
            ` : ""}
          </div>
          <div id="p3-auto-prompt-editor" class="hidden">
            <textarea id="p3-edit-auto-prompt" class="p3-textarea" rows="10" placeholder="输入定时任务触发时交给 Agent 的完整指令…">${escapeHtml(promptRaw)}</textarea>
            <div class="p3-form-actions" style="margin-top:8px;">
              <button type="button" class="p3-mini-btn" id="btn-auto-prompt-cancel">取消</button>
              <button type="button" class="p3-mini-btn primary" id="btn-auto-prompt-save">保存指令</button>
            </div>
          </div>
        </div>

        <div id="p3-auto-logs-box" class="p3-form-card hidden" style="margin-bottom:10px;">
          <div style="display:flex;justify-content:space-between;align-items:center;gap:6px;margin-bottom:6px;flex-wrap:wrap;">
            <span style="font-size:12px;font-weight:600;">运行日志</span>
            <div style="display:flex;gap:6px;align-items:center;">
              <select id="p3-auto-logs-file" class="p3-input hidden" style="width:auto;margin:0;padding:3px 6px;font-size:11.5px;"></select>
              <button type="button" class="p3-mini-btn" id="btn-auto-logs-refresh">刷新</button>
            </div>
          </div>
          <pre id="p3-auto-logs-pre" style="margin:0;max-height:240px;overflow:auto;font-size:11px;line-height:1.45;white-space:pre-wrap;word-break:break-all;opacity:.9;"></pre>
        </div>

        <div class="p3-section-header" style="margin-top:6px;">
          <span>运行历史 (${taskEvents.length})</span>
        </div>
        <div class="p3-list">` + (taskEvents.slice(0, 15).map((ev) => {
          const st = ev.runStatus || (ev.status === "error" ? "failed" : "ok");
          const stLabel = statusLabelMap[st] || statusLabelMap.ok;
          const title = ev.conversationTitle || ev.timestamp || "自动化执行";
          return `
          <div class="p3-row" ${ev.conversationId ? `data-auto-conv="${escapeHtml(ev.conversationId)}" data-auto-conv-exists="${ev.conversationExists === false ? "0" : "1"}" style="cursor:pointer;"` : ""}>
            <div class="p3-row-main">
              <div class="p3-row-title" style="font-size:13px;display:flex;align-items:center;gap:6px;">
                <span class="p3-auto-status-dot ${escapeHtml(st)}"></span>
                <span>${escapeHtml(title)}</span>
                <span class="p3-badge p3-auto-st-badge ${escapeHtml(st)}">${escapeHtml(stLabel)}</span>
              </div>
              <div class="p3-row-sub monospaced" style="font-size:11px;opacity:.7;">${escapeHtml(ev.timestamp || "")}</div>
              ${ev.message ? `<div class="p3-row-sub">${escapeHtml(ev.message.slice(0, 120))}</div>` : ""}
            </div>
            ${ev.conversationId ? `<span style="opacity:.5;font-size:13px;">›</span>` : ""}
          </div>`;
        }).join("") || `<div class="p3-empty">${running ? "暂无运行记录" : "任务已暂停"}</div>`) + `</div>`;

      const schedDraft = this._parseAutoCron(sc.cronExpression || "", sc.timeZone || "");
      let schedMounted = false;
      let promptEditing = false;

      const isPromptDirty = () => {
        if (!promptEditing) return false;
        const cur = document.getElementById("p3-edit-auto-prompt")?.value ?? promptRaw;
        return cur !== promptRaw;
      };

      const setPromptEditing = (editing) => {
        promptEditing = editing;
        document.getElementById("p3-auto-prompt-view")?.classList.toggle("hidden", editing);
        document.getElementById("p3-auto-prompt-editor")?.classList.toggle("hidden", !editing);
        document.getElementById("btn-auto-prompt-edit")?.classList.toggle("hidden", editing);
        if (editing) {
          const ta = document.getElementById("p3-edit-auto-prompt");
          if (ta) {
            ta.value = promptRaw;
            setTimeout(() => ta.focus(), 60);
          }
        }
      };

      if (openPromptImmediately) {
        setPromptEditing(true);
      }

      document.getElementById("btn-auto-back")?.addEventListener("click", async () => {
        if (isPromptDirty()) {
          const msg = typeof t === "function" ? t("有未保存的指令修改，确定放弃并返回吗？") : "有未保存的指令修改，确定放弃并返回吗？";
          if (!(await window.MgyDialog.confirm(msg, { destructive: true }))) return;
        }
        this._selectedAutomationId = null;
        this.renderToolsTab(false);
      });

      // Inline Title Editor
      const titleView = document.getElementById("p3-auto-title-view");
      const titleEditor = document.getElementById("p3-auto-title-editor");
      document.getElementById("btn-auto-title-edit")?.addEventListener("click", () => {
        titleView?.classList.add("hidden");
        titleEditor?.classList.remove("hidden");
        document.getElementById("p3-edit-auto-name")?.focus();
      });
      document.getElementById("btn-auto-title-cancel")?.addEventListener("click", () => {
        titleEditor?.classList.add("hidden");
        titleView?.classList.remove("hidden");
      });
      document.getElementById("btn-auto-title-save")?.addEventListener("click", async () => {
        const name = document.getElementById("p3-edit-auto-name")?.value.trim() || "";
        if (!name) return;
        const r = await fetch("/gateway/automations/update", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ sidecarId: sc.id, name }),
        });
        const d = await r.json().catch(() => ({}));
        if (!r.ok || d.ok === false) {
          showToast?.("保存失败: " + (d.error || r.status));
          return;
        }
        showToast?.("已更新任务名称");
        this.renderToolsTab(false);
      });

      // Config Summary Card Toggle & Save
      const configEditor = document.getElementById("p3-auto-config-editor");
      const toggleConfigEditor = (open) => {
        const nextOpen = typeof open === "boolean" ? open : configEditor?.classList.contains("hidden");
        configEditor?.classList.toggle("hidden", !nextOpen);
        if (nextOpen && !schedMounted) {
          schedMounted = true;
          this._mountAutoScheduleEditor(document.getElementById("p3-edit-auto-sched-mount"), "edit", schedDraft);
        }
      };
      document.getElementById("btn-auto-config-toggle")?.addEventListener("click", () => toggleConfigEditor());
      document.getElementById("btn-auto-config-cancel")?.addEventListener("click", () => toggleConfigEditor(false));
      document.getElementById("btn-auto-config-save")?.addEventListener("click", async () => {
        const cron = this._buildAutoCron(schedDraft).trim();
        const model = document.getElementById("p3-edit-auto-model")?.value || "";
        const projectId = document.getElementById("p3-edit-auto-project")?.value || "";
        const reuseConversation = !!document.getElementById("p3-edit-auto-reuse")?.checked;
        if (!cron) {
          showToast?.("请填写有效的 Cron 表达式");
          return;
        }
        const r = await fetch("/gateway/automations/update", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ sidecarId: sc.id, cron, model, projectId, reuseConversation }),
        });
        const d = await r.json().catch(() => ({}));
        if (!r.ok || d.ok === false) {
          showToast?.("保存失败: " + (d.error || r.status));
          return;
        }
        showToast?.("已保存配置");
        this.renderToolsTab(false);
      });

      // Prompt Markdown Expand & Edit
      document.getElementById("btn-auto-prompt-expand")?.addEventListener("click", (e) => {
        const mdEl = document.getElementById("p3-auto-prompt-md");
        if (!mdEl) return;
        const expanded = !mdEl.classList.toggle("collapsed");
        e.target.textContent = expanded ? (typeof t === "function" ? t("收起指令") : "收起指令") : (typeof t === "function" ? t("展开完整指令") : "展开完整指令");
      });
      document.getElementById("btn-auto-prompt-edit")?.addEventListener("click", () => setPromptEditing(true));
      document.getElementById("btn-auto-prompt-cancel")?.addEventListener("click", async () => {
        if (isPromptDirty()) {
          const msg = typeof t === "function" ? t("有未保存的指令修改，确定放弃吗？") : "有未保存的指令修改，确定放弃吗？";
          if (!(await window.MgyDialog.confirm(msg, { destructive: true }))) return;
        }
        setPromptEditing(false);
      });
      document.getElementById("btn-auto-prompt-save")?.addEventListener("click", async () => {
        const prompt = document.getElementById("p3-edit-auto-prompt")?.value.trim() || "";
        if (!prompt) {
          showToast?.("执行指令不能为空");
          return;
        }
        const btn = document.getElementById("btn-auto-prompt-save");
        if (btn) btn.disabled = true;
        const r = await fetch("/gateway/automations/update", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ sidecarId: sc.id, prompt }),
        });
        const d = await r.json().catch(() => ({}));
        if (!r.ok || d.ok === false) {
          if (btn) btn.disabled = false;
          showToast?.("保存失败: " + (d.error || r.status));
          return;
        }
        showToast?.("已保存执行指令");
        this.renderToolsTab(false);
      });

      // Lifecycle controls
      document.getElementById("p3-auto-detail-switch")?.addEventListener("change", async (e) => {
        const wantStart = !!e.target.checked;
        e.target.disabled = true;
        const r = await fetch("/gateway/automations/manage", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ sidecarId: sc.id, action: wantStart ? "start" : "stop" }),
        });
        const d = await r.json().catch(() => ({}));
        if (!r.ok) {
          e.target.checked = !wantStart;
          e.target.disabled = false;
          showToast?.("操作失败: " + (d.error || r.status));
          return;
        }
        showToast?.(wantStart ? "已启动定时任务" : "已暂停定时任务");
        this.renderToolsTab(false);
      });
      document.getElementById("btn-auto-detail-run")?.addEventListener("click", async () => {
        if (!running) return;
        const r = await fetch("/gateway/automations/manage", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ sidecarId: sc.id, action: "run_now" }),
        });
        const d = await r.json().catch(() => ({}));
        if (!r.ok) {
          showToast?.("立即运行失败: " + (d.error || r.status));
          return;
        }
        showToast?.("已触发立即执行");
        this.renderToolsTab(false);
      });
      document.getElementById("btn-auto-detail-restart")?.addEventListener("click", async () => {
        const r = await fetch("/gateway/automations/manage", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ sidecarId: sc.id, action: "restart" }),
        });
        const d = await r.json().catch(() => ({}));
        if (!r.ok) {
          showToast?.("重启失败: " + (d.error || r.status));
          return;
        }
        showToast?.("已重启任务");
        this.renderToolsTab(false);
      });
      document.getElementById("btn-auto-detail-del")?.addEventListener("click", async () => {
        if (!(await window.MgyDialog.confirm(typeof t === "function" ? t(`确定删除定时任务「${sc.name || sc.id}」？`) : `确定删除定时任务「${sc.name || sc.id}」？`, { destructive: true }))) return;
        const r = await fetch("/gateway/automations/delete", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ sidecarId: sc.id }),
        });
        if (r.ok) {
          this._selectedAutomationId = null;
          showToast?.("已删除");
          this.renderToolsTab(false);
        }
      });

      // Multi-file Logs Viewer
      let selectedLogFile = "";
      const loadLogs = async (fileOverride) => {
        const box = document.getElementById("p3-auto-logs-box");
        const pre = document.getElementById("p3-auto-logs-pre");
        const sel = document.getElementById("p3-auto-logs-file");
        if (!box || !pre) return;
        if (typeof fileOverride === "string") selectedLogFile = fileOverride;
        box.classList.remove("hidden");
        pre.textContent = "加载中…";
        try {
          const qs = new URLSearchParams({ sidecarId: sc.id, tail: "200" });
          if (selectedLogFile) qs.set("file", selectedLogFile);
          const r = await fetch(`/gateway/automations/logs?${qs.toString()}`);
          const d = await r.json();
          const files = Array.isArray(d.files) ? d.files : [];
          if (sel && files.length > 1) {
            const activeFile = d.file || selectedLogFile || files[0];
            selectedLogFile = activeFile;
            sel.innerHTML = files.map((f) => `<option value="${escapeHtml(f)}" ${f === activeFile ? "selected" : ""}>${escapeHtml(f)}</option>`).join("");
            sel.classList.remove("hidden");
          }
          pre.textContent = (d.logs && d.logs.trim()) ? d.logs : "暂无日志输出";
        } catch (err) {
          pre.textContent = "加载日志失败: " + err.message;
        }
      };
      document.getElementById("btn-auto-detail-logs")?.addEventListener("click", () => loadLogs());
      document.getElementById("btn-auto-logs-refresh")?.addEventListener("click", () => loadLogs());
      document.getElementById("p3-auto-logs-file")?.addEventListener("change", (e) => loadLogs(e.target.value));

      body.querySelectorAll("[data-auto-conv]").forEach((row) => {
        row.addEventListener("click", () => {
          const cid = row.getAttribute("data-auto-conv");
          const exists = row.getAttribute("data-auto-conv-exists") !== "0";
          if (!exists) {
            showToast?.(typeof t === "function" ? t("该触发记录对应的会话已删除") : "该触发记录对应的会话已删除", 2400);
            return;
          }
          const openConv = typeof selectCascadeConversation === "function"
            ? selectCascadeConversation
            : (typeof selectConversation === "function" ? selectConversation : null);
          if (cid && openConv) {
            this.closeToolsBoard();
            openConv(cid);
          }
        });
      });
    },

    _devPreviewBlockedPorts: new Set([1080, 2375, 2376, 3306, 5432, 6379, 7890, 7891, 9222, 9229, 10808, 10809, 11211, 11434, 27017, 50051]),

    isAllowedDevPreviewPort(port) {
      const n = Number(port);
      return Number.isInteger(n) && n >= 1024 && n <= 65535 && !this._devPreviewBlockedPorts.has(n);
    },

    isLocalhostDevUrl(rawUrl) {
      try {
        const u = new URL(String(rawUrl || "").trim());
        if (u.protocol !== "http:" && u.protocol !== "https:") return false;
        const h = u.hostname.toLowerCase().replace(/^\[|\]$/g, "");
        if (h !== "localhost" && h !== "127.0.0.1" && h !== "::1") return false;
        return u.port !== "" && this.isAllowedDevPreviewPort(Number(u.port));
      } catch (_) {
        return false;
      }
    },

    parseDevPreviewTarget(rawUrlOrPort, title) {
      const raw = String(rawUrlOrPort ?? "").trim();
      if (!raw) return null;
      let port = 0;
      let subPath = "/";
      let search = "";
      let hash = "";
      if (/^\d{4,5}$/.test(raw)) {
        port = Number(raw);
      } else {
        if (!this.isLocalhostDevUrl(raw)) return null;
        try {
          const u = new URL(raw);
          port = Number(u.port);
          subPath = u.pathname || "/";
          search = u.search || "";
          hash = u.hash || "";
        } catch (_) {
          return null;
        }
      }
      if (!this.isAllowedDevPreviewPort(port)) return null;
      let decodedSub = subPath;
      try { decodedSub = decodeURIComponent(subPath); } catch (_) {}
      if (
        subPath.includes("..") || decodedSub.includes("..") ||
        subPath.includes("//") || subPath.includes("\\") ||
        /%2e|%2f|%5c|%00/i.test(subPath)
      ) {
        return null;
      }
      if (!subPath.startsWith("/")) subPath = "/" + subPath;
      const previewUrl = `/gateway/dev-preview/${port}${subPath}${search}${hash}`;
      const displaySub = subPath === "/" ? "" : subPath;
      const hostPath = `localhost:${port}${displaySub}`;
      const cleanTitle = typeof title === "string" && title.trim() ? title.trim() : hostPath;
      return { port, subPath, hostPath, previewUrl, title: cleanTitle, rawLocalUrl: `http://localhost:${port}${subPath}${search}${hash}` };
    },

    extractDevPortsFromTexts(texts) {
      const ports = new Set();
      const re = /(?:--port(?:=|\s+)|-p\s+|PORT=|(?:localhost|127\.0\.0\.1|\[::1\]):)(\d{4,5})\b/gi;
      for (const txt of (texts || [])) {
        const s = String(txt || "");
        if (!s) continue;
        let m;
        re.lastIndex = 0;
        while ((m = re.exec(s)) !== null) {
          const p = Number(m[1]);
          if (this.isAllowedDevPreviewPort(p)) ports.add(p);
        }
      }
      return Array.from(ports).sort((a, b) => a - b);
    },

    extractActiveDevPreviewLinks(maxCount = 4) {
      const seen = new Set();
      const out = [];
      const addTarget = (raw, label) => {
        if (out.length >= maxCount) return;
        const parsed = this.parseDevPreviewTarget(raw, label);
        if (!parsed || seen.has(parsed.port)) return;
        seen.add(parsed.port);
        out.push(parsed);
      };
      const anchors = Array.from(document.querySelectorAll("#chat-messages a[href]")).reverse();
      for (const a of anchors) {
        const href = a.getAttribute("href") || "";
        if (this.isLocalhostDevUrl(href)) {
          addTarget(href, "");
        }
      }
      if (out.length < maxCount) {
        const taskTexts = Array.from(document.querySelectorAll("#tasks-items-list > *")).map((el) => el.textContent || "");
        for (const p of this.extractDevPortsFromTexts(taskTexts)) {
          addTarget(String(p), `localhost:${p}`);
        }
      }
      return out;
    },

    openDevPreviewSheet(rawUrlOrPort, title) {
      const target = this.parseDevPreviewTarget(rawUrlOrPort, title);
      if (!target) return false;
      this.openSidecarSheet(`${target.title} · ${target.hostPath}`, target.previewUrl);
      return true;
    },

    _elPicker: {
      active: false,
      isDevPreview: false,
      port: 0,
      selectedEl: null,
      selectedInfo: null,
      cleanup: null,
    },

    _formatDevPreviewElementQuote(info) {
      if (!info) return "";
      const _t = (s) => (typeof t === "function" ? t(s) : s);
      const port = this._elPicker.port || info.port || "";
      const cleanPath = info.pagePath && info.pagePath !== "" ? info.pagePath : "/";
      const hostLine = cleanPath === "/" ? `localhost:${port}` : `localhost:${port}${cleanPath}`;
      const lines = [];
      const tag = _t("[网页元素]");
      if (info.viewportWidth > 0 && info.viewportHeight > 0) {
        lines.push(`${tag} ${hostLine} (${info.viewportWidth}×${info.viewportHeight})`);
      } else {
        lines.push(`${tag} ${hostLine}`);
      }
      const sizePart = info.width > 0 || info.height > 0 ? ` (${info.width}×${info.height})` : "";
      lines.push(`${_t("元素:")} ${info.summary}${sizePart}`);
      if (info.component) lines.push(`${_t("组件:")} ${info.component}`);
      if (info.selector) lines.push(`${_t("选择器:")} ${info.selector}`);
      if (info.domPath && info.domPath !== info.selector) lines.push(`${_t("路径:")} ${info.domPath}`);
      if (info.text) lines.push(`${_t("文本:")} ${info.text}`);
      if (info.styles) lines.push(`${_t("样式:")} ${info.styles}`);
      if (info.html) lines.push(`HTML: ${info.html}`);
      return lines.join("\n");
    },

    _renderDevPreviewPickerBar() {
      const bar = document.getElementById("p3-el-picker-bar");
      const btn = document.getElementById("btn-dev-preview-pick");
      const _t = (s) => (typeof t === "function" ? t(s) : s);
      if (btn) {
        btn.classList?.toggle("hidden", !this._elPicker.isDevPreview);
        btn.classList?.toggle("active", Boolean(this._elPicker.active));
      }
      if (!bar) return;
      if (!this._elPicker.isDevPreview || !this._elPicker.active) {
        bar.classList?.add("hidden");
        bar.innerHTML = "";
        return;
      }
      bar.classList?.remove("hidden");
      const info = this._elPicker.selectedInfo;
      if (!info) {
        bar.innerHTML = `
          <div class="p3-el-picker-idle">
            <span class="p3-el-picker-dot"></span>
            <span class="p3-el-picker-hint">${escapeHtml(_t("轻点网页任意元素选中，仍可正常滑动"))}</span>
            <button type="button" class="p3-el-picker-exit" id="p3-el-picker-exit">${escapeHtml(_t("退出"))}</button>
          </div>`;
        document.getElementById("p3-el-picker-exit")?.addEventListener("click", () => this.setDevPreviewElementPickerActive(false));
        return;
      }
      const canQuote = typeof this.addQuote === "function";
      const sizeText = info.width > 0 || info.height > 0 ? `${info.width}×${info.height}` : "";
      bar.innerHTML = `
        <div class="p3-el-picker-head">
          <span class="p3-el-picker-dot"></span>
          <span class="p3-el-picker-summary monospaced">${escapeHtml(info.summary)}</span>
          ${sizeText ? `<span class="p3-el-picker-size monospaced">${escapeHtml(sizeText)}</span>` : ""}
          ${info.component ? `<span class="p3-el-picker-comp monospaced">${escapeHtml(info.component)}</span>` : ""}
          <button type="button" class="p3-el-picker-clear" id="p3-el-picker-clear" aria-label="${escapeHtml(_t("关闭"))}">✕</button>
        </div>
        ${info.selector ? `<div class="p3-el-picker-selector monospaced">${escapeHtml(info.selector)}</div>` : ""}
        <div class="p3-el-picker-actions">
          <button type="button" class="p3-el-picker-parent" id="p3-el-picker-parent" ${info.canSelectParent ? "" : "disabled"}>↑ ${escapeHtml(_t("父级"))}</button>
          <button type="button" class="p3-el-picker-add" id="p3-el-picker-add">${escapeHtml(_t(canQuote ? "添加到对话" : "复制元素"))}</button>
        </div>`;
      document.getElementById("p3-el-picker-clear")?.addEventListener("click", () => {
        this._elPicker.selectedEl = null;
        this._elPicker.selectedInfo = null;
        this._elPicker.hideOverlay?.();
        this._renderDevPreviewPickerBar();
      });
      document.getElementById("p3-el-picker-parent")?.addEventListener("click", () => {
        this._elPicker.selectParent?.();
      });
      document.getElementById("p3-el-picker-add")?.addEventListener("click", () => {
        const quote = this._formatDevPreviewElementQuote(info);
        if (!quote) return;
        if (typeof this.addQuote === "function") {
          this.addQuote(quote);
          this.closeSidecarSheet();
          if (typeof this.closeToolsBoard === "function") this.closeToolsBoard();
          document.getElementById("chat-input")?.focus?.();
          showToast?.(_t("已添加网页元素到对话"));
        } else if (navigator.clipboard?.writeText) {
          navigator.clipboard.writeText(quote).catch(() => {});
          showToast?.(_t("已复制网页元素信息"));
          this.setDevPreviewElementPickerActive(false);
        }
      });
    },

    _detachDevPreviewPickerFromFrame() {
      if (typeof this._elPicker.cleanup === "function") {
        try { this._elPicker.cleanup(); } catch (_) {}
      }
      this._elPicker.cleanup = null;
      this._elPicker.selectParent = null;
      this._elPicker.hideOverlay = null;
      this._elPicker.selectedEl = null;
      this._elPicker.selectedInfo = null;
    },

    _attachDevPreviewPickerToFrame() {
      this._detachDevPreviewPickerFromFrame();
      const frame = document.getElementById("sidecar-web-frame");
      if (!frame) return;
      let doc, win;
      try {
        doc = frame.contentDocument;
        win = frame.contentWindow;
      } catch (_) {
        return;
      }
      if (!doc || !win) return;

      const OVERLAY_ATTR = "data-mgy-el-picker";
      const SENSITIVE_RE = /pass(word|wd)|secret|token|otp|cvv|cvc|credit|card/i;
      let boxEl = null;
      let labelEl = null;
      let touchStartX = 0;
      let touchStartY = 0;
      let touchMoved = false;
      let suppressClickUntil = 0;

      const ensureOverlay = () => {
        const host = doc.documentElement || doc.body;
        if (!host) return;
        if (!boxEl || !boxEl.isConnected) {
          boxEl = doc.createElement("div");
          boxEl.setAttribute(OVERLAY_ATTR, "1");
          boxEl.style.cssText = "position:fixed;pointer-events:none;z-index:2147483647;border:2px solid #6366F1;background:rgba(99,102,241,0.14);border-radius:4px;box-sizing:border-box;display:none;transition:all 80ms ease-out;";
          host.appendChild(boxEl);
        }
        if (!labelEl || !labelEl.isConnected) {
          labelEl = doc.createElement("div");
          labelEl.setAttribute(OVERLAY_ATTR, "1");
          labelEl.style.cssText = "position:fixed;pointer-events:none;z-index:2147483647;background:#4F46E5;color:#FFFFFF;font:600 11px/1.3 ui-monospace,SFMono-Regular,Menlo,monospace;padding:3px 7px;border-radius:6px;white-space:nowrap;max-width:85vw;overflow:hidden;text-overflow:ellipsis;box-shadow:0 4px 12px rgba(0,0,0,0.28);display:none;";
          host.appendChild(labelEl);
        }
      };

      const hideOverlay = () => {
        if (boxEl) boxEl.style.display = "none";
        if (labelEl) labelEl.style.display = "none";
      };

      const isOwnOverlay = (el) => Boolean(el && el.nodeType === 1 && (el.getAttribute(OVERLAY_ATTR) === "1" || el.closest?.(`[${OVERLAY_ATTR}="1"]`)));

      const deepElementFromPoint = (x, y) => {
        let root = doc;
        let el = null;
        for (let depth = 0; depth < 12; depth++) {
          const hit = root.elementFromPoint ? root.elementFromPoint(x, y) : null;
          if (!hit || hit === el || isOwnOverlay(hit)) break;
          el = hit;
          if (el.shadowRoot && el.shadowRoot.elementFromPoint) root = el.shadowRoot;
          else break;
        }
        return el;
      };

      const cleanClasses = (el) => {
        const out = [];
        if (!el || !el.classList) return out;
        for (let i = 0; i < el.classList.length && out.length < 3; i++) {
          const c = el.classList[i];
          if (c && c.length <= 40 && !/^mgy-/.test(c)) out.push(c);
        }
        return out;
      };

      const shortLabel = (el) => {
        if (!el || el.nodeType !== 1) return "";
        const tag = el.tagName.toLowerCase();
        if (el.id) return `${tag}#${el.id.slice(0, 32)}`;
        const cls = cleanClasses(el);
        return cls.length ? `${tag}.${cls.slice(0, 2).join(".")}` : tag;
      };

      const cssEsc = (v) => (typeof win.CSS !== "undefined" && typeof win.CSS.escape === "function" ? win.CSS.escape(v) : String(v).replace(/([^a-zA-Z0-9_-])/g, "\\$1"));

      const buildSelector = (el) => {
        if (!el || el.nodeType !== 1) return "";
        if (el.id) {
          const idSel = "#" + cssEsc(el.id);
          try { if (doc.querySelectorAll(idSel).length === 1) return idSel; } catch (_) {}
        }
        const testId = el.getAttribute?.("data-testid") || el.getAttribute?.("data-test-id");
        if (testId) {
          const tSel = `[data-testid="${String(testId).replace(/"/g, '\\"')}"]`;
          try { if (doc.querySelectorAll(tSel).length === 1) return tSel; } catch (_) {}
        }
        const parts = [];
        let cur = el;
        let steps = 0;
        while (cur && cur.nodeType === 1 && cur !== doc.body && cur !== doc.documentElement && steps < 5) {
          const tag = cur.tagName.toLowerCase();
          if (cur.id) {
            parts.unshift(`${tag}#${cssEsc(cur.id)}`);
            break;
          }
          let seg = tag;
          const cls = cleanClasses(cur);
          if (cls.length) seg += "." + cls.slice(0, 2).map(cssEsc).join(".");
          const parent = cur.parentElement;
          if (parent) {
            let same = 0;
            let idx = 0;
            for (let i = 0; i < parent.children.length; i++) {
              if (parent.children[i].tagName === cur.tagName) {
                same++;
                if (parent.children[i] === cur) idx = same;
              }
            }
            if (same > 1 && idx > 0) seg += `:nth-of-type(${idx})`;
          }
          parts.unshift(seg);
          cur = parent;
          steps++;
        }
        return parts.join(" > ");
      };

      const buildDomPath = (el) => {
        const parts = [];
        let cur = el;
        let steps = 0;
        while (cur && cur.nodeType === 1 && cur !== doc.documentElement && steps < 5) {
          parts.unshift(shortLabel(cur));
          cur = cur.parentElement;
          steps++;
        }
        return parts.join(" > ");
      };

      const detectComponent = (el) => {
        try {
          const astroFile = el.getAttribute?.("data-astro-source-file") || el.getAttribute?.("data-source") || el.getAttribute?.("data-component");
          if (astroFile) {
            const loc = el.getAttribute?.("data-astro-source-loc") || "";
            return loc ? `${astroFile}:${loc}` : astroFile;
          }
          if (el.__svelte_meta?.loc) {
            const sl = el.__svelte_meta.loc;
            return `${sl.file || "Svelte"}${sl.line ? `:${sl.line}` : ""}`;
          }
          const vc = el.__vueParentComponent;
          if (vc?.type) {
            const vn = vc.type.name || vc.type.__name || "";
            const vf = vc.type.__file || "";
            if (vn && vf) return `${vn} (${vf})`;
            if (vf || vn) return vf || vn;
          }
          for (const k of Object.keys(el)) {
            if (k.startsWith("__reactFiber$") || k.startsWith("__reactInternalInstance$")) {
              let fiber = el[k];
              let guard = 0;
              let name = "";
              let src = null;
              while (fiber && guard < 20) {
                if (!src && fiber._debugSource?.fileName) src = fiber._debugSource;
                if (!name && fiber.type && typeof fiber.type !== "string") {
                  const fn = fiber.type.displayName || fiber.type.name || "";
                  if (fn && !/^(Fragment|Provider|Consumer|Suspense|ForwardRef|Memo)$/i.test(fn)) name = fn;
                }
                if (name && src) break;
                fiber = fiber._debugOwner || fiber.return;
                guard++;
              }
              if (src) {
                const shortFile = String(src.fileName).replace(/^.*?\/(src|app|pages|components)\//, "$1/");
                const locStr = `${shortFile}${src.lineNumber ? `:${src.lineNumber}` : ""}`;
                return name ? `${name} (${locStr})` : locStr;
              }
              if (name) return name;
              break;
            }
          }
        } catch (_) {}
        return "";
      };

      const isSensitive = (el) => {
        if (!el || el.nodeType !== 1) return false;
        const tag = el.tagName.toLowerCase();
        if (tag === "input" || tag === "textarea") {
          if (String(el.getAttribute("type") || "").toLowerCase() === "password") return true;
          const meta = [el.getAttribute("name"), el.id, el.getAttribute("autocomplete"), el.getAttribute("aria-label")].join(" ");
          if (SENSITIVE_RE.test(meta)) return true;
        }
        return false;
      };

      const extractText = (el) => {
        if (!el || el.nodeType !== 1) return "";
        if (isSensitive(el)) return "[redacted]";
        const raw = String(el.innerText || el.textContent || el.getAttribute("aria-label") || el.getAttribute("placeholder") || el.getAttribute("alt") || "").replace(/\s+/g, " ").trim();
        return raw.length > 140 ? raw.slice(0, 140) + "…" : raw;
      };

      const extractHtml = (el) => {
        if (!el || el.nodeType !== 1) return "";
        try {
          const clone = el.cloneNode(true);
          if (isSensitive(clone)) {
            clone.removeAttribute("value");
            if ("value" in clone) clone.value = "";
          }
          const inputs = clone.querySelectorAll ? clone.querySelectorAll("input,textarea") : [];
          for (const inp of inputs) {
            if (isSensitive(inp)) {
              inp.removeAttribute("value");
              inp.setAttribute("value", "[redacted]");
            }
          }
          const s = String(clone.outerHTML || "").replace(/\s+/g, " ").trim();
          return s.length > 500 ? s.slice(0, 500) + "…" : s;
        } catch (_) {
          return "";
        }
      };

      const extractStyles = (el) => {
        try {
          const cs = win.getComputedStyle(el);
          if (!cs) return "";
          const pairs = [];
          if (cs.display) pairs.push(`display: ${cs.display}`);
          if (cs.fontSize) pairs.push(`font-size: ${cs.fontSize}`);
          if (cs.color) pairs.push(`color: ${cs.color}`);
          if (cs.backgroundColor && cs.backgroundColor !== "rgba(0, 0, 0, 0)" && cs.backgroundColor !== "transparent") {
            pairs.push(`background: ${cs.backgroundColor}`);
          }
          if (cs.padding && cs.padding !== "0px") pairs.push(`padding: ${cs.padding}`);
          if (cs.borderRadius && cs.borderRadius !== "0px") pairs.push(`border-radius: ${cs.borderRadius}`);
          return pairs.join("; ");
        } catch (_) {
          return "";
        }
      };

      const virtualPagePath = () => {
        try {
          const lp = win.location?.pathname || "/";
          const m = lp.match(/^\/gateway\/dev-preview\/\d+(\/.*)?$/);
          const vp = m ? (m[1] || "/") : (lp === "srcdoc" ? "/" : lp);
          return vp + (win.location?.search || "");
        } catch (_) {
          return "/";
        }
      };

      const getParentCandidate = (el) => {
        if (!el) return null;
        if (el.parentElement && el.parentElement !== doc.body && el.parentElement !== doc.documentElement) {
          return el.parentElement;
        }
        const rn = el.getRootNode?.();
        if (rn?.host && rn.host !== doc.body && rn.host !== doc.documentElement) return rn.host;
        return null;
      };

      const updateOverlay = () => {
        const el = this._elPicker.selectedEl;
        if (!this._elPicker.active || !el || !el.isConnected) {
          hideOverlay();
          return;
        }
        ensureOverlay();
        const r = el.getBoundingClientRect();
        boxEl.style.display = "block";
        boxEl.style.left = `${Math.max(0, r.left)}px`;
        boxEl.style.top = `${Math.max(0, r.top)}px`;
        boxEl.style.width = `${Math.max(4, r.width)}px`;
        boxEl.style.height = `${Math.max(4, r.height)}px`;
        labelEl.textContent = `${shortLabel(el)} · ${Math.round(r.width)}×${Math.round(r.height)}`;
        labelEl.style.display = "block";
        let topPos = r.top - 26;
        if (topPos < 6) topPos = Math.min((win.innerHeight || 600) - 28, r.bottom + 6);
        labelEl.style.left = `${Math.max(6, Math.min((win.innerWidth || 360) - 160, r.left))}px`;
        labelEl.style.top = `${Math.max(6, topPos)}px`;
      };

      const selectElement = (el) => {
        if (!el || !el.isConnected || el === doc.body || el === doc.documentElement) {
          this._elPicker.selectedEl = null;
          this._elPicker.selectedInfo = null;
          hideOverlay();
          this._renderDevPreviewPickerBar();
          return;
        }
        this._elPicker.selectedEl = el;
        updateOverlay();
        const r = el.getBoundingClientRect();
        this._elPicker.selectedInfo = {
          summary: shortLabel(el),
          tag: el.tagName.toLowerCase(),
          selector: buildSelector(el),
          domPath: buildDomPath(el),
          component: detectComponent(el),
          pagePath: virtualPagePath(),
          width: Math.round(r.width),
          height: Math.round(r.height),
          viewportWidth: Math.round(win.innerWidth || 0),
          viewportHeight: Math.round(win.innerHeight || 0),
          text: extractText(el),
          styles: extractStyles(el),
          html: extractHtml(el),
          canSelectParent: Boolean(getParentCandidate(el)),
        };
        this._renderDevPreviewPickerBar();
      };

      const onTouchStart = (e) => {
        if (!this._elPicker.active || !e.touches || e.touches.length !== 1) return;
        touchStartX = e.touches[0].clientX;
        touchStartY = e.touches[0].clientY;
        touchMoved = false;
      };
      const onTouchMove = (e) => {
        if (!this._elPicker.active || !e.touches || e.touches.length !== 1) return;
        if (Math.abs(e.touches[0].clientX - touchStartX) > 8 || Math.abs(e.touches[0].clientY - touchStartY) > 8) {
          touchMoved = true;
        }
      };
      const onTouchEnd = (e) => {
        if (!this._elPicker.active || touchMoved || !e.changedTouches || e.changedTouches.length !== 1) return;
        const tp = e.changedTouches[0];
        if (Math.abs(tp.clientX - touchStartX) > 8 || Math.abs(tp.clientY - touchStartY) > 8) return;
        e.preventDefault();
        e.stopPropagation();
        e.stopImmediatePropagation?.();
        suppressClickUntil = Date.now() + 450;
        const hit = deepElementFromPoint(tp.clientX, tp.clientY);
        if (hit) selectElement(hit);
      };
      const onClickCapture = (e) => {
        if (!this._elPicker.active) return;
        e.preventDefault();
        e.stopPropagation();
        e.stopImmediatePropagation?.();
        if (Date.now() < suppressClickUntil) return;
        const hit = deepElementFromPoint(e.clientX, e.clientY);
        if (hit) selectElement(hit);
      };
      let overlayRaf = 0;
      const onScrollOrResize = () => {
        if (!this._elPicker.active || !this._elPicker.selectedEl) return;
        if (overlayRaf) return;
        const raf = typeof win.requestAnimationFrame === "function"
          ? win.requestAnimationFrame.bind(win)
          : (typeof requestAnimationFrame === "function" ? requestAnimationFrame : null);
        if (raf) {
          overlayRaf = raf(() => {
            overlayRaf = 0;
            if (this._elPicker.active && this._elPicker.selectedEl) updateOverlay();
          });
        } else {
          updateOverlay();
        }
      };

      ensureOverlay();
      doc.addEventListener("touchstart", onTouchStart, { capture: true, passive: true });
      doc.addEventListener("touchmove", onTouchMove, { capture: true, passive: true });
      doc.addEventListener("touchend", onTouchEnd, { capture: true, passive: false });
      doc.addEventListener("click", onClickCapture, true);
      win.addEventListener("scroll", onScrollOrResize, true);
      win.addEventListener("resize", onScrollOrResize, true);

      this._elPicker.hideOverlay = hideOverlay;
      this._elPicker.selectParent = () => {
        const parent = getParentCandidate(this._elPicker.selectedEl);
        if (parent) selectElement(parent);
      };
      this._elPicker.cleanup = () => {
        try {
          if (overlayRaf) {
            const caf = typeof win.cancelAnimationFrame === "function"
              ? win.cancelAnimationFrame.bind(win)
              : (typeof cancelAnimationFrame === "function" ? cancelAnimationFrame : null);
            caf?.(overlayRaf);
            overlayRaf = 0;
          }
          doc.removeEventListener("touchstart", onTouchStart, true);
          doc.removeEventListener("touchmove", onTouchMove, true);
          doc.removeEventListener("touchend", onTouchEnd, true);
          doc.removeEventListener("click", onClickCapture, true);
          win.removeEventListener("scroll", onScrollOrResize, true);
          win.removeEventListener("resize", onScrollOrResize, true);
          boxEl?.remove?.();
          labelEl?.remove?.();
        } catch (_) {}
      };
    },

    setDevPreviewElementPickerActive(active) {
      const next = Boolean(active) && Boolean(this._elPicker.isDevPreview);
      this._elPicker.active = next;
      if (next) {
        this._attachDevPreviewPickerToFrame();
      } else {
        this._detachDevPreviewPickerFromFrame();
      }
      this._renderDevPreviewPickerBar();
    },

    toggleDevPreviewElementPicker() {
      this.setDevPreviewElementPickerActive(!this._elPicker.active);
    },

    openSidecarSheet(title, url) {
      const rawUrl = String(url || "").trim();
      const rawPathPart = rawUrl.split(/[?#]/)[0];
      if (!rawUrl || /(?:^|\/)\.\.(?:\/|$)|%2e|%5c|%00|\\/i.test(rawPathPart)) return;
      let safeUrl = "";
      try {
        const parsed = new URL(rawUrl, location.origin);
        if (
          parsed.origin === location.origin &&
          (parsed.pathname.startsWith("/gateway/sidecar-ui/") || parsed.pathname.startsWith("/gateway/dev-preview/")) &&
          !parsed.pathname.includes("..") &&
          !/%2e|%5c|%00/i.test(parsed.pathname)
        ) {
          safeUrl = parsed.pathname + parsed.search + parsed.hash;
        }
      } catch (_) {}
      if (!safeUrl) return;
      this.ensureOverlays();
      const isDevPreview = safeUrl.startsWith("/gateway/dev-preview/");
      const portMatch = safeUrl.match(/^\/gateway\/dev-preview\/(\d+)/);
      this._detachDevPreviewPickerFromFrame();
      this._elPicker.active = false;
      this._elPicker.isDevPreview = isDevPreview;
      this._elPicker.port = portMatch ? Number(portMatch[1]) : 0;
      this._renderDevPreviewPickerBar();

      const _t = (s) => (typeof t === "function" ? t(s) : s);
      const docDir = (typeof document !== "undefined" && document.documentElement?.dir === "rtl") ? "rtl" : "ltr";
      const sc = document.getElementById("sheet-sidecar-web");
      const ttl = document.getElementById("sidecar-web-title");
      const frame = document.getElementById("sidecar-web-frame");
      this._sidecarZoom?.reset?.({ silent: true });
      sc?.querySelector?.(".p3-sidecar-card")?.classList?.remove("is-expanded");
      const expBtn = document.getElementById("btn-sidecar-web-expand");
      if (expBtn) {
        expBtn.classList?.remove("active");
        expBtn.setAttribute?.("aria-pressed", "false");
      }
      if (ttl) ttl.textContent = title || _t("Sidecar 界面");
      sc?.classList.remove("hidden");
      if (frame) {
        const openSeq = (this._sidecarOpenSeq = (this._sidecarOpenSeq || 0) + 1);
        if (this._sidecarFetchCtrl) {
          try { this._sidecarFetchCtrl.abort(); } catch (_) {}
          this._sidecarFetchCtrl = null;
        }
        const isRelay = Boolean(window.__MGY_E2EE__ && typeof window.__MGY_E2EE__.isRelayOrigin === "function" && window.__MGY_E2EE__.isRelayOrigin());
        if (isRelay && isDevPreview) {
          if (typeof frame.removeAttribute === "function") frame.removeAttribute("src");
          frame.srcdoc = `<!doctype html><html dir="${docDir}"><body style="margin:0;background:#0b0e14;color:#94a3b8;font-family:-apple-system,sans-serif;display:flex;align-items:center;justify-content:center;height:100vh;">${escapeHtml(_t("加载中…"))}</body></html>`;
          const ctrl = typeof AbortController === "function" ? new AbortController() : null;
          this._sidecarFetchCtrl = ctrl;
          fetch(safeUrl, { headers: { Accept: "text/html,*/*;q=0.8" }, signal: ctrl?.signal })
            .then(async (res) => {
              const txt = await res.text();
              if (this._sidecarOpenSeq !== openSeq || sc?.classList.contains("hidden")) return;
              if (!res.ok) {
                frame.srcdoc = `<!doctype html><html dir="${docDir}"><body style="margin:0;padding:24px;background:#0b0e14;color:#f8fafc;font-family:-apple-system,sans-serif;"><h3>HTTP ${res.status}</h3><p style="color:#94a3b8;">${escapeHtml(txt.slice(0, 400))}</p></body></html>`;
                return;
              }
              const ct = String(res.headers?.get?.("content-type") || "").split(";")[0].trim().toLowerCase();
              if (ct && ct !== "text/html" && ct !== "application/xhtml+xml") {
                frame.srcdoc = `<!doctype html><html dir="${docDir}"><body style="margin:0;padding:16px;background:#0b0e14;color:#e2e8f0;font:13px/1.5 ui-monospace,SFMono-Regular,Menlo,monospace;"><pre style="margin:0;white-space:pre-wrap;word-break:break-word;">${escapeHtml(txt)}</pre></body></html>`;
                return;
              }
              frame.srcdoc = txt;
            })
            .catch((err) => {
              if (err?.name === "AbortError" || this._sidecarOpenSeq !== openSeq || sc?.classList.contains("hidden")) return;
              frame.srcdoc = `<!doctype html><html dir="${docDir}"><body style="margin:0;padding:24px;background:#0b0e14;color:#f8fafc;font-family:-apple-system,sans-serif;"><h3>${escapeHtml(_t("预览失败"))}</h3><p style="color:#94a3b8;">${escapeHtml(err?.message || _t("加载失败"))}</p></body></html>`;
            })
            .finally(() => {
              if (this._sidecarFetchCtrl === ctrl) this._sidecarFetchCtrl = null;
            });
        } else {
          if (typeof frame.removeAttribute === "function") frame.removeAttribute("srcdoc");
          frame.src = safeUrl;
        }
      }
    },

    closeSidecarSheet() {
      this._sidecarOpenSeq = (this._sidecarOpenSeq || 0) + 1;
      if (this._sidecarFetchCtrl) {
        try { this._sidecarFetchCtrl.abort(); } catch (_) {}
        this._sidecarFetchCtrl = null;
      }
      this._detachDevPreviewPickerFromFrame();
      this._elPicker.active = false;
      this._elPicker.isDevPreview = false;
      this._elPicker.port = 0;
      this._renderDevPreviewPickerBar();
      this._sidecarZoom?.reset?.({ silent: true });
      const sc = document.getElementById("sheet-sidecar-web");
      const frame = document.getElementById("sidecar-web-frame");
      sc?.querySelector?.(".p3-sidecar-card")?.classList?.remove("is-expanded");
      const expBtn = document.getElementById("btn-sidecar-web-expand");
      if (expBtn) {
        expBtn.classList?.remove("active");
        expBtn.setAttribute?.("aria-pressed", "false");
      }
      if (frame) {
        if (typeof frame.removeAttribute === "function") frame.removeAttribute("srcdoc");
        frame.src = "about:blank";
      }
      sc?.classList.add("hidden");
    },

    // --- 9. Subagent Interactive Modal & Browser Screenshot/Skip/Whitelist ---
    async openSubagentDetail(sub) {
      this.ensureOverlays();
      const sd = document.getElementById("sheet-subagent-detail");
      const ttl = document.getElementById("subagent-detail-title");
      const body = document.getElementById("subagent-detail-body");
      if (!sd || !body || !sub?.conversationId) return;

      const openSeq = (this._subagentDetailSeq = (this._subagentDetailSeq || 0) + 1);
      const cid = sub.conversationId;
      const isBrowser = (sub.typeName || "").toLowerCase().includes("browser");
      const rawTitle = (subagentDisplayName?.(sub) || "").trim();
      const cachedTitle = rawTitle ? window.AIAssist?.getCachedSubagentText?.(rawTitle) : null;
      if (ttl) ttl.textContent = cachedTitle || rawTitle || (typeof t === "function" ? t("子智能体详情") : "子智能体详情");
      sd.classList.remove("hidden");

      const rawPrompt = String(sub.prompt || "").trim();
      const cachedPrompt = rawPrompt ? window.AIAssist?.getCachedSubagentText?.(rawPrompt) : null;

      if (window.AIAssist?.isSubagentTranslateActive?.()) {
        const pendingItems = [];
        if (rawTitle && !cachedTitle && window.AIAssist?.needsStepDetailTranslation?.(rawTitle)) {
          pendingItems.push({ id: "title", kind: "subagent", text: rawTitle });
        }
        if (rawPrompt && !cachedPrompt && window.AIAssist?.needsStepDetailTranslation?.(rawPrompt)) {
          pendingItems.push({ id: "prompt", kind: "subagent", text: rawPrompt });
        }
        if (pendingItems.length > 0 && typeof window.AIAssist?.translateSubagentTexts === "function") {
          window.AIAssist.translateSubagentTexts(pendingItems, activeCascadeId || cid).then((trMap) => {
            if (this._subagentDetailSeq !== openSeq || sd.classList.contains("hidden") || !trMap) return;
            if (trMap.title && ttl) ttl.textContent = trMap.title;
            const promptEl = document.getElementById("p3-sa-prompt-text");
            if (trMap.prompt && promptEl) promptEl.textContent = trMap.prompt;
          }).catch(() => {});
        }
      }

      let browserHtml = "";
      let browserUrlForLive = "";
      if (isBrowser) {
        let bData = {};
        try {
          const bRes = await fetch(`/gateway/subagent/browser?cascadeId=${encodeURIComponent(cid)}`);
          bData = await bRes.json().catch(() => ({}));
        } catch (_) {}
        if (this._subagentDetailSeq !== openSeq || sd.classList.contains("hidden")) return;
        browserUrlForLive = bData.url || "";
        const rawImg = typeof bData.imageBase64 === "string" ? bData.imageBase64.trim() : "";
        const imgSrc = rawImg
          ? (typeof sanitizeRasterDataImageUrl === "function"
            ? sanitizeRasterDataImageUrl(rawImg, "image/png")
            : (rawImg.startsWith("data:")
              ? (/^data:image\/(?:png|jpeg|jpg|gif|webp|bmp|x-icon|vnd\.microsoft\.icon);base64,[A-Za-z0-9+/=\s]+$/i.test(rawImg) ? rawImg : "")
              : (/^[A-Za-z0-9+/=\s]+$/.test(rawImg) ? `data:image/png;base64,${rawImg}` : "")))
          : (bData.screenshotUri
            ? (typeof resolveMediaRawUrl === "function"
              ? resolveMediaRawUrl(bData.screenshotUri, cid)
              : `/api/v1/files/raw?uri=${encodeURIComponent(bData.screenshotUri)}&cascade_id=${encodeURIComponent(cid)}`)
            : "");
        const shotTitle = bData.url || (typeof _t === "function" ? _t("浏览器实时画面") : "浏览器实时画面");
        browserHtml = `
          <div class="p3-browser-box">
            ${bData.url ? `<div class="p3-row-sub monospaced">🌐 ${escapeHtml(bData.url)}</div>` : ""}
            ${imgSrc ? `<img src="${escapeHtml(imgSrc)}" class="p3-browser-shot" data-action="open-image" data-original-url="${escapeHtml(imgSrc)}" data-thumb-url="${escapeHtml(imgSrc)}" data-title="${escapeHtml(shotTitle)}" alt="浏览器实时画面" />` : `<div class="p3-empty">暂无浏览器截图</div>`}
            <div class="p3-form-actions">
              <button type="button" class="p3-mini-btn primary" id="btn-sa-live-browser">实时接管浏览器</button>
              ${bData.url ? `<button type="button" class="p3-mini-btn" id="btn-sa-whitelist" data-url="${escapeHtml(bData.url)}">加白名单</button>` : ""}
              <button type="button" class="p3-mini-btn danger" id="btn-sa-skip">跳过此步</button>
            </div>
          </div>`;
      }

      const rtModel = (sub.runtimeModel || "").trim();
      const reqTier = typeof subagentRequestedTier === "function" ? subagentRequestedTier(sub) : (sub.modelTier || "");
      const modelMetaHtml = rtModel
        ? ` · 实际模型: <span class="monospaced">${escapeHtml(rtModel)}</span>${reqTier ? ` (请求: ${escapeHtml(reqTier)})` : ""}`
        : (reqTier ? ` · 模型档位: <span class="monospaced">${escapeHtml(reqTier)}</span>` : "");

      const promptCardHtml = rawPrompt
        ? `<div class="p3-form-card"><div class="p3-row-title">${escapeHtml(typeof t === "function" ? t("分配指令") : "分配指令")}</div><div id="p3-sa-prompt-text" class="p3-row-sub" data-i18n-skip="1" style="white-space:pre-wrap;word-break:break-word;margin-top:4px;">${escapeHtml(cachedPrompt || rawPrompt)}</div></div>`
        : "";

      body.innerHTML = `
        <div class="p3-row-sub">会话 ID: <span class="monospaced">${escapeHtml(cid)}</span> · 状态: ${escapeHtml(sub.status || "")}${modelMetaHtml}</div>
        ${promptCardHtml}
        ${browserHtml}
        <div class="p3-form-card">
          <div class="p3-row-title">向子代理中途插话 / 指示</div>
          <textarea id="p3-sa-msg" class="p3-textarea" rows="3" placeholder="向正在运行的子代理发送补充指令…"></textarea>
          <div class="p3-form-actions">
            <button type="button" class="p3-mini-btn p3-mini-btn-btw" id="btn-sa-btw">${typeof window.renderSideQuestionIconHtml === "function" ? window.renderSideQuestionIconHtml(12) : ""}<span>${typeof t === "function" ? t("/btw 旁问") : "/btw 旁问"}</span></button>
            <button type="button" class="p3-mini-btn" id="btn-sa-jump">只读查看完整对话</button>
            <button type="button" class="p3-mini-btn primary" id="btn-sa-send">发送消息</button>
          </div>
        </div>`;

      document.getElementById("btn-sa-btw")?.addEventListener("click", () => {
        sd.classList.add("hidden");
        const quote = `子代理「${subagentDisplayName?.(sub) || cid.slice(0, 8)}」(${sub.status || "running"})`;
        window.V233?.openBtwModal?.({ parentCascadeId: activeCascadeId, quote });
      });
      document.getElementById("btn-sa-jump")?.addEventListener("click", () => {
        sd.classList.add("hidden");
        navigateTo?.(`#c=${cid}`);
      });
      document.getElementById("btn-sa-send")?.addEventListener("click", async () => {
        const msgInput = document.getElementById("p3-sa-msg");
        const content = msgInput?.value.trim();
        if (!content) return;
        try {
          const r = await fetch("/gateway/subagent/message", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ recipient: cid, content }),
          });
          if (r.ok) {
            if (msgInput) msgInput.value = "";
            showToast?.("已向子代理发送指示");
          } else {
            showToast?.("发送失败");
          }
        } catch (err) {
          showToast?.(err?.message || "发送失败");
        }
      });
      document.getElementById("btn-sa-live-browser")?.addEventListener("click", async () => {
        sd.classList.add("hidden");
        if (!window.Phase4?.openBrowserViewer && typeof window.ensureLazyFeature === "function") {
          await window.ensureLazyFeature("phase4");
        }
        const rootCid = typeof activeCascadeId === "string" && activeCascadeId.trim() ? activeCascadeId.trim() : cid;
        window.Phase4?.openBrowserViewer?.({ initialUrl: browserUrlForLive, cascadeId: rootCid });
      });
      document.getElementById("btn-sa-skip")?.addEventListener("click", async () => {
        try {
          const r = await fetch("/gateway/subagent/browser/skip", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ cascadeId: cid }),
          });
          showToast?.(r.ok ? "已请求跳过当前浏览器步骤" : "跳过操作失败");
        } catch (err) {
          showToast?.(err?.message || "跳过操作失败");
        }
      });
      document.getElementById("btn-sa-whitelist")?.addEventListener("click", async (e) => {
        const url = (e.currentTarget || e.target)?.getAttribute?.("data-url");
        if (!url) return;
        try {
          const r = await fetch("/gateway/subagent/browser/whitelist", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ url }),
          });
          showToast?.(r.ok ? "已添加到浏览器允许名单" : "添加白名单失败");
        } catch (err) {
          showToast?.(err?.message || "添加白名单失败");
        }
      });
    },

    // --- 10. Running Task: Send to Background ---
    async sendTaskToBackground(stepIndex) {
      if (!activeCascadeId) return;
      try {
        const res = await fetch("/gateway/cascade/task/background", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ cascadeId: activeCascadeId, stepIndices: [Number(stepIndex)] }),
        });
        const d = await res.json().catch(() => ({}));
        if (d.ok) showToast?.("已转入后台执行");
        else showToast?.(d.unsupported ? "当前上游版本暂不支持步骤级转后台" : (d.message || "转后台失败"), 2600);
      } catch (err) {
        showToast?.(err?.message || "转后台失败", 2600);
      }
    },
  };

  window.Phase3 = Phase3;
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => Phase3.init());
  } else {
    Phase3.init();
  }
})();
