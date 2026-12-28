const BARE_WEB_URL_STOP_CHARS = new Set([
  "<", ">", "\"", "'", "`",
  "\uE010", "\uE011", "\uE014", "\uE015", "\uE020", "\uE021",
  "（", "）", "【", "】", "「", "」", "『", "』", "《", "》",
  "，", "。", "；", "：", "、", "！", "？", "“", "”", "‘", "’"
]);
const BARE_WEB_URL_TRAILING_PUNCT = new Set([
  ".", ",", ";", ":", "!", "?", "'", "\"", "*", "~",
  "。", "，", "；", "：", "、", "！", "？", "”", "’",
  "）", "】", "」", "』", "》"
]);

const WEB_SENSITIVE_DIR_SUBSTRINGS = [
  "/.ssh/", "/.gnupg/", "/.aws/", "/.docker/", "/library/keychains/",
  "/library/application support/", "/library/cookies/", "/library/safari/",
  "/library/mail/", "/library/messages/", "/library/containers/", "/library/group containers/",
  "/.kube/", "/.config/gcloud/", "/gcloud/",
  "/.multigravity/", "/.antigravity-mobile/",
  "/.antigravity_cockpit/", "/.cockpit-tools/", "/.hal9000/",
  "/.claude/", "/.codex/", "/.cursor/",
  "/.acme.sh/", "/.lego/", "/.certbot/",
  "/.config/gh/", "/.config/hub/", "/.config/rclone/", "/.config/op/", "/.config/doctl/",
  "/.config/google-chrome/", "/.config/chromium/", "/.config/bravesoftware/", "/.mozilla/",
  "/.azure/", "/.oci/", "/.terraform.d/", "/.password-store/", "/.local/share/keyrings/",
  "/.cargo/", "/.gem/", "/.m2/", "/.gradle/", "/.config/pip/",
  "/.gemini/antigravity/daemon/", "/.gemini/antigravity/presence/",
  "/.gemini/antigravity-cli/daemon/", "/.gemini/antigravity-cli/presence/"
];
const WEB_BLOCKED_SYSTEM_PREFIXES = [
  "/etc", "/private/etc", "/proc", "/sys", "/dev", "/system", "/sbin", "/usr/sbin"
];
const WEB_BLOCKED_WIN_PREFIXES = [
  "/windows", "/programdata", "/program files", "/program files (x86)",
  "/$recycle.bin", "/system volume information", "/recovery", "/config.msi",
  "/msocache", "/perflogs", "/$winreagent", "/boot", "/efi"
];
const WEB_SENSITIVE_EXACT_NAMES = new Set([
  "id_rsa", "id_ed25519", "id_ecdsa", "id_dsa",
  ".env", ".envrc", ".git-credentials", ".gitconfig", ".netrc", ".dockercfg", ".npmrc", ".pypirc",
  ".bash_history", ".zsh_history", ".python_history", ".node_repl_history", ".psql_history", ".mysql_history",
  ".zshrc", ".zprofile", ".zshenv", ".bashrc", ".bash_profile", ".profile",
  ".pgpass", ".my.cnf", ".vault-token", ".s3cfg", ".boto", "credentials", "credentials.toml",
  "hosts.yml", "secrets.json", "secrets.yml", "secrets.yaml", "service-account.json",
  "oauth_creds.json", "jetski-standalone-oauth-token", "antigravity-oauth-token",
  "google_accounts.json", "mcp_config.json",
  "auth_store.json", "e2ee_identity.json", "credentials.db", "credentials.json",
  "secure-account-storage.key", "cf_tunnel.json", "admin_token",
  "server.key", "client.key", "ca.key", "tls.key", "ssl.key", "privkey.key",
  "privkey.pem", "domain.key", "host.key", "cert.key", "root.key"
]);
const WEB_SENSITIVE_KEY_KEYWORDS = [
  "id_", "private", "secret", "tls", "ssl", "server", "client",
  "cert", "ca", "rsa", "ecdsa", "ed25519", "dsa", "priv", "domain", "host",
  "storage", "account", "master", "encrypt", "auth", "token", "cred", "api"
];
const WEB_BLOCKED_GEMINI_SUFFIXES = [
  "/.gemini/settings.json", "/.gemini/config/config.json",
  "/.gemini/antigravity/settings.json", "/.gemini/antigravity/mcp_config.json",
  "/.gemini/antigravity/antigravity_state.pbtxt", "/.gemini/antigravity/agyhub_summaries_proto.pb",
  "/.gemini/antigravity-cli/settings.json", "/.gemini/antigravity-cli/mcp_config.json",
  "/.gemini/antigravity-cli/antigravity_state.pbtxt", "/.gemini/antigravity-cli/agyhub_summaries_proto.pb"
];

function isSensitiveLocalPathForWeb(basePath, fileName) {
  const norm = String(basePath || "").replace(/\\/g, "/");
  if (!norm || norm.includes("\u0000") || norm.includes("\r") || norm.includes("\n")) return true;
  if (norm.split("/").some(seg => seg === "..")) return true;
  const lower = norm.toLowerCase();
  for (const p of WEB_BLOCKED_SYSTEM_PREFIXES) {
    if (lower === p || lower.startsWith(p + "/")) return true;
  }
  if (/^[a-z]:\//.test(lower)) {
    const rest = lower.slice(2);
    for (const p of WEB_BLOCKED_WIN_PREFIXES) {
      if (rest === p || rest.startsWith(p + "/")) return true;
    }
  }
  const padded = lower.startsWith("/") ? lower : "/" + lower;
  for (const sd of WEB_SENSITIVE_DIR_SUBSTRINGS) {
    if (padded.includes(sd) || padded.endsWith(sd.slice(0, -1))) return true;
  }
  for (const sfx of WEB_BLOCKED_GEMINI_SUFFIXES) {
    if (padded.endsWith(sfx)) return true;
  }
  const base = String(fileName || norm.split("/").pop() || "").toLowerCase();
  if (WEB_SENSITIVE_EXACT_NAMES.has(base) ||
      base.startsWith(".env.") ||
      base.startsWith("id_rsa") ||
      base.startsWith("id_ed25519") ||
      base.startsWith("mcp_config.json")) {
    return true;
  }
  if (base.endsWith(".key") && WEB_SENSITIVE_KEY_KEYWORDS.some(kw => base.includes(kw))) {
    return true;
  }
  return false;
}

function autoLinkBareLocalPathsInHtml(html, stashHtmlBlock, cleanWxText) {
  const matchRootLen = (str, idx) => {
    if (idx > 0) {
      const prev = str[idx - 1];
      if (!/\s/.test(prev) && !BARE_LOCAL_PATH_ALLOWED_BEFORE.has(prev)) {
        return 0;
      }
    }
    const ch = str[idx];
    if (ch === "/" || ch === "~") {
      for (let r = 0; r < BARE_LOCAL_PATH_ROOTS.length; r++) {
        const root = BARE_LOCAL_PATH_ROOTS[r];
        if (idx + root.length < str.length && str.startsWith(root, idx)) {
          return root.length;
        }
      }
      return 0;
    }
    if (((ch >= "A" && ch <= "Z") || (ch >= "a" && ch <= "z")) &&
        idx + 3 < str.length &&
        str[idx + 1] === ":" &&
        (str[idx + 2] === "\\" || str[idx + 2] === "/")) {
      return 3;
    }
    return 0;
  };

  const trimBareWebUrl = (raw) => {
    let end = raw.length;
    while (end > 0) {
      const ch = raw[end - 1];
      if (BARE_WEB_URL_TRAILING_PUNCT.has(ch) || BARE_WEB_URL_STOP_CHARS.has(ch)) {
        end--;
        continue;
      }
      if (ch === ")") {
        const sub = raw.slice(0, end);
        if ((sub.match(/\)/g) || []).length > (sub.match(/\(/g) || []).length) {
          end--;
          continue;
        }
      }
      if (ch === "]") {
        const sub = raw.slice(0, end);
        if ((sub.match(/\]/g) || []).length > (sub.match(/\[/g) || []).length) {
          end--;
          continue;
        }
      }
      if (ch === "}") {
        const sub = raw.slice(0, end);
        if ((sub.match(/\}/g) || []).length > (sub.match(/\{/g) || []).length) {
          end--;
          continue;
        }
      }
      break;
    }
    return { url: raw.slice(0, end), trailing: raw.slice(end) };
  };

  const canonicalWebHref = (url) => {
    const lowerPrefix = url.slice(0, 8).toLowerCase();
    if (lowerPrefix.startsWith("https://")) return "https://" + url.slice(8);
    if (lowerPrefix.startsWith("http://")) return "http://" + url.slice(7);
    return url;
  };

  const hasValidWebHost = (url) => {
    const lowerPrefix = url.slice(0, 8).toLowerCase();
    const schemeLen = lowerPrefix.startsWith("https://") ? 8 : (lowerPrefix.startsWith("http://") ? 7 : 0);
    if (!schemeLen || url.length <= schemeLen) return false;
    const rest = url.slice(schemeLen);
    const slashIdx = rest.search(/[/?#]/);
    const authority = slashIdx >= 0 ? rest.slice(0, slashIdx) : rest;
    const hostPort = authority.includes("@") ? authority.slice(authority.lastIndexOf("@") + 1) : authority;
    if (!hostPort) return false;
    if (hostPort.startsWith("[")) {
      const closeIdx = hostPort.indexOf("]");
      if (closeIdx <= 1) return false;
      const afterClose = hostPort.slice(closeIdx + 1);
      if (afterClose) {
        if (!afterClose.startsWith(":")) return false;
        const portStr = afterClose.slice(1);
        if (!/^\d+$/.test(portStr)) return false;
        const portNum = Number(portStr);
        if (portNum < 1 || portNum > 65535) return false;
      }
      return true;
    }
    const colonIdx = hostPort.indexOf(":");
    const host = colonIdx >= 0 ? hostPort.slice(0, colonIdx) : hostPort;
    if (!host || host.startsWith(".") || host.endsWith(".") || host.includes("..")) return false;
    if (colonIdx >= 0) {
      const portStr = hostPort.slice(colonIdx + 1);
      if (!/^\d+$/.test(portStr)) return false;
      const portNum = Number(portStr);
      if (portNum < 1 || portNum > 65535) return false;
    }
    return true;
  };

  const scanAngleWebUrlEnd = (str, idx) => {
    if (str[idx] !== "<") return 0;
    const prefix = str.slice(idx + 1, idx + 9).toLowerCase();
    if (!prefix.startsWith("https://") && !prefix.startsWith("http://")) return 0;
    let j = idx + 1;
    while (j < str.length) {
      const c = str[j];
      if (/\s/.test(c) || c === "<") return 0;
      if (c === ">") return j + 1;
      j++;
    }
    return 0;
  };

  const scanBareUrlEnd = (str, idx) => {
    if (idx > 0 && /[A-Za-z0-9_]/.test(str[idx - 1])) return 0;
    const prefix = str.slice(idx, idx + 10).toLowerCase();
    let schemeLen = 0;
    let isWeb = false;
    if (prefix.startsWith("sidecar://")) schemeLen = 10;
    else if (prefix.startsWith("https://")) { schemeLen = 8; isWeb = true; }
    else if (prefix.startsWith("http://")) { schemeLen = 7; isWeb = true; }
    else if (prefix.startsWith("file://")) schemeLen = 7;
    if (!schemeLen) return 0;
    let j = idx + schemeLen;
    let parenDepth = 0;
    let bracketDepth = 0;
    while (j < str.length) {
      const c = str[j];
      if (/\s/.test(c) || c === "<" || c === ">" || (isWeb && BARE_WEB_URL_STOP_CHARS.has(c))) break;
      if (c === "(") parenDepth++;
      else if (c === ")") {
        if (parenDepth === 0) break;
        parenDepth--;
      } else if (c === "[") bracketDepth++;
      else if (c === "]") {
        if (bracketDepth === 0) break;
        bracketDepth--;
      }
      j++;
    }
    return j > idx + schemeLen ? j : 0;
  };

  const buildFileUriForWeb = (basePath) => {
    if (basePath.startsWith("~/")) return `file://${basePath}`;
    if (basePath.startsWith("/")) return `file://${basePath}`;
    return `file:///${basePath.replace(/\\/g, "/")}`;
  };

  const processTextNode = (escapedSegment) => {
    if (!escapedSegment.includes("/") && !escapedSegment.includes("\\")) {
      return escapedSegment;
    }
    // Decode HTML entities back to raw text only inside this text node; re-escape non-matched spans.
    const raw = htmlUnescape(escapedSegment);
    let out = "";
    let plainStart = 0;
    let i = 0;

    while (i < raw.length) {
      // Skip stashed placeholders (\uE010CODE...\uE011, \uE014HTML...\uE015) untouched
      if (raw[i] === "\uE010" || raw[i] === "\uE014") {
        const closeChar = raw[i] === "\uE010" ? "\uE011" : "\uE015";
        const closeIdx = raw.indexOf(closeChar, i + 1);
        if (closeIdx !== -1) {
          i = closeIdx + 1;
          continue;
        }
      }
      const angleEnd = scanAngleWebUrlEnd(raw, i);
      if (angleEnd > i) {
        const innerUrl = raw.slice(i + 1, angleEnd - 1);
        const hrefUrl = canonicalWebHref(innerUrl);
        if (hasValidWebHost(innerUrl) && isSafeURL(hrefUrl)) {
          if (i > plainStart) {
            out += escapeHtml(raw.slice(plainStart, i));
          }
          const escHref = escapeHtml(hrefUrl);
          const escDisplay = escapeHtml(innerUrl);
          const anchorHtml = `<a href="${escHref}" class="text-link" target="_blank" rel="noopener noreferrer"><span>${escDisplay}</span></a>`;
          out += stashHtmlBlock(anchorHtml, innerUrl);
          i = angleEnd;
          plainStart = angleEnd;
          continue;
        }
        i = angleEnd;
        continue;
      }
      const bareUrlEnd = scanBareUrlEnd(raw, i);
      if (bareUrlEnd > i) {
        const rawUrlSpan = raw.slice(i, bareUrlEnd);
        const lowerSpanPrefix = rawUrlSpan.slice(0, 8).toLowerCase();
        if (lowerSpanPrefix.startsWith("http://") || lowerSpanPrefix.startsWith("https://")) {
          const { url: urlPart, trailing } = trimBareWebUrl(rawUrlSpan);
          const hrefUrl = canonicalWebHref(urlPart);
          if (hasValidWebHost(urlPart) && isSafeURL(hrefUrl)) {
            if (i > plainStart) {
              out += escapeHtml(raw.slice(plainStart, i));
            }
            const escHref = escapeHtml(hrefUrl);
            const escDisplay = escapeHtml(urlPart);
            const anchorHtml = `<a href="${escHref}" class="text-link" target="_blank" rel="noopener noreferrer"><span>${escDisplay}</span></a>`;
            out += stashHtmlBlock(anchorHtml, urlPart);
            if (trailing) {
              out += escapeHtml(trailing);
            }
            i = bareUrlEnd;
            plainStart = bareUrlEnd;
            continue;
          }
        }
        i = bareUrlEnd;
        continue;
      }
      const rootLen = matchRootLen(raw, i);
      if (rootLen > 0) {
        let j = i + rootLen;
        let parenDepth = 0;
        while (j < raw.length) {
          const c = raw[j];
          if (/\s/.test(c) || BARE_LOCAL_PATH_STOP_CHARS.has(c)) break;
          if (c === "(") parenDepth++;
          else if (c === ")") {
            if (parenDepth === 0) break;
            parenDepth--;
          }
          j++;
        }
        let end = j;
        while (end > i + rootLen && BARE_LOCAL_PATH_TRAILING_PUNCT.has(raw[end - 1])) {
          end--;
        }
        if (end > i + rootLen) {
          const candidate = raw.slice(i, end);
          const basePath = candidate.replace(BARE_LOCAL_PATH_LINE_SUFFIX_RE, "");
          if (basePath.length > rootLen) {
            const lastSep = Math.max(basePath.lastIndexOf("/"), basePath.lastIndexOf("\\"));
            const fileName = lastSep >= 0 ? basePath.slice(lastSep + 1) : basePath;
            const dotIdx = fileName.lastIndexOf(".");
            if (dotIdx > 0 && dotIdx < fileName.length - 1) {
              const ext = fileName.slice(dotIdx + 1).toLowerCase();
              if (BARE_LOCAL_PATH_SAFE_EXTENSIONS.has(ext) && !isSensitiveLocalPathForWeb(basePath, fileName)) {
                if (i > plainStart) {
                  out += escapeHtml(raw.slice(plainStart, i));
                }
                const displayText = cleanWxText(candidate);
                const escapedDisplay = escapeHtml(displayText);
                const fileUri = buildFileUriForWeb(basePath);
                const rawUrl = resolveMediaRawUrl(basePath);
                const icon = resolveFileIcon(fileName) || resolveFileIcon(basePath);
                const iconHtml = icon ? `<img src="/icons/files/${icon}.svg" class="file-icon" alt="" />` : "";
                const linkClass = icon ? "file-link" : "text-link";
                let anchorHtml = "";

                if (BARE_LOCAL_PATH_IMAGE_EXTS.has(ext)) {
                  const previewFull = withImagePreviewUrl(rawUrl, "1");
                  const thumbUrl = withImagePreviewUrl(rawUrl, "thumb");
                  anchorHtml = `<a href="${escapeHtml(rawUrl)}" class="${linkClass}" data-action="open-lightbox" data-original-url="${escapeHtml(previewFull)}" data-thumb-url="${escapeHtml(thumbUrl)}" data-title="${escapeHtml(fileName)}" rel="noopener noreferrer">${iconHtml}<span>${escapedDisplay}</span></a>`;
                } else if (BARE_LOCAL_PATH_MD_VIEWER_EXTS.has(ext)) {
                  const isPlan = basePath.toLowerCase().includes("implementation_plan") || basePath.toLowerCase().includes("walkthrough");
                  const extraClass = isPlan ? " plan-btn-link" : " markdown-file-link";
                  anchorHtml = `<a href="${escapeHtml(rawUrl)}" class="${linkClass}${extraClass}" data-md-url="${escapeHtml(fileUri)}" data-md-title="${escapeHtml(displayText)}" rel="noopener noreferrer">${iconHtml}<span>${escapedDisplay}</span></a>`;
                } else if (!MD_LINK_INLINE_PREVIEW_EXTS.has(ext)) {
                  const sep = rawUrl.includes("?") ? "&" : "?";
                  const dlHref = `${rawUrl}${sep}download=1`;
                  anchorHtml = `<a href="${escapeHtml(dlHref)}" class="${linkClass}" download rel="noopener noreferrer">${iconHtml}<span>${escapedDisplay}</span></a>`;
                } else {
                  anchorHtml = `<a href="${escapeHtml(rawUrl)}" class="${linkClass}" target="_blank" rel="noopener noreferrer">${iconHtml}<span>${escapedDisplay}</span></a>`;
                }

                out += stashHtmlBlock(anchorHtml, displayText);
                i = end;
                plainStart = end;
                continue;
              }
            }
          }
        }
      }
      i++;
    }

    if (plainStart === 0) return escapedSegment;
    if (plainStart < raw.length) {
      out += escapeHtml(raw.slice(plainStart));
    }
    return out;
  };

  // Split around existing HTML tags so we never touch inside <a ...>...</a> or tag attributes
  let insideAnchor = 0;
  return html.split(/(<[^>]+>)/g).map((part, idx) => {
    if (idx % 2 === 1) {
      if (/^<a\b/i.test(part)) insideAnchor++;
      else if (/^<\/a>/i.test(part) && insideAnchor > 0) insideAnchor--;
      return part;
    }
    if (insideAnchor > 0 || !part) return part;
    return processTextNode(part);
  }).join("");
}

const INLINE_HTML_ENTITY_EXACT = Object.assign(Object.create(null), {
  rArr: "⇒",
  lArr: "⇐",
  hArr: "⇔",
});

const INLINE_HTML_ENTITY_MAP = Object.assign(Object.create(null), {
  nbsp: "\u00A0", "#160": "\u00A0", ensp: "\u00A0", emsp: "\u00A0",
  mdash: "—", "#8212": "—",
  ndash: "–", "#8211": "–",
  hellip: "…", "#8230": "…",
  rarr: "→", "#8594": "→",
  larr: "←", "#8592": "←",
  harr: "↔", "#8596": "↔",
  "#8658": "⇒",
  "#8656": "⇐",
  "#8660": "⇔",
  times: "×", "#215": "×",
  divide: "÷", "#247": "÷",
  plusmn: "±", "#177": "±",
  le: "≤", "#8804": "≤",
  ge: "≥", "#8805": "≥",
  ne: "≠", "#8800": "≠",
  approx: "≈", "#8776": "≈",
  equiv: "≡", "#8801": "≡",
  infin: "∞", "#8734": "∞",
  bull: "•", "#8226": "•",
  middot: "·", "#183": "·",
  deg: "°", "#176": "°",
  copy: "©", "#169": "©",
  reg: "®", "#174": "®",
  trade: "™", "#8482": "™",
});

const INLINE_HTML_ENTITY_RE = /&(#?\w+);/g;

const MD_LINK_BLOCKED_LOCAL_EXTS = new Set([
  "go", "py", "pyw", "js", "mjs", "cjs", "ts", "mts", "cts", "jsx", "tsx",
  "kt", "kts", "swift", "java", "c", "h", "cpp", "cc", "cxx", "hpp", "hxx",
  "cs", "rs", "rb", "php", "sh", "bash", "zsh", "fish", "csh", "tcsh", "ksh", "command",
  "bat", "cmd", "ps1", "psm1", "psd1", "vbs", "vbe", "wsf", "wsh", "hta",
  "awk", "sed", "pl", "pm", "scpt", "applescript",
  "dart", "vue", "svelte", "lua", "scala", "clj", "hs", "ex", "exs", "erl", "hrl", "zig", "nim", "sol", "proto", "sql", "gradle", "diff", "patch",
  "msp", "dll", "so", "dylib", "com", "scr", "pif", "lnk", "reg",
  "app", "pem", "p12", "pfx", "jks", "keystore", "kdbx", "ppk"
]);
const MD_LINK_INLINE_PREVIEW_EXTS = new Set([
  "pdf", "mp4", "mov", "m4v", "webm", "avi", "mkv", "3gp",
  "mp3", "m4a", "wav", "aac", "flac", "ogg", "oga", "opus", "amr", "caf", "wma"
]);

function isSafeMarkdownBareImgSrc(rawSrc) {
  const s = String(rawSrc || "").trim();
  if (!s || /[\u0000-\u001F\u007F]/.test(s)) return false;
  if (/^data:/i.test(s)) {
    return typeof isSafeRasterDataImageUrl === "function" ? isSafeRasterDataImageUrl(s) : false;
  }
  if (/^(?:javascript|vbscript|blob):/i.test(s)) return false;
  if (/^https?:\/\//i.test(s)) {
    return typeof isSafeURL === "function" ? isSafeURL(s) : true;
  }
  if (/^\/api\/v1\/(?:files\/raw|attachments\/|files\/zip-entry)/i.test(s)) {
    return !s.includes("..");
  }
  if (typeof isImageResource === "function" && isImageResource(s)) return true;
  if (typeof isRasterImagePath === "function" && isRasterImagePath(s)) return true;
  return false;
}

function parseSafeMarkdownHtmlImgTag(rawTag) {
  const s = String(rawTag || "").trim();
  if (!/^<img\s[\s\S]*>$/i.test(s)) return null;
  const inner = s.slice(4, s.endsWith("/>") ? -2 : -1);
  let src = "";
  let alt = "";
  const attrRe = /(?:^|\s)(src|alt)\s*=\s*(?:"([^"]*)"|'([^']*)')/gi;
  let m;
  while ((m = attrRe.exec(inner)) !== null) {
    const attrName = m[1].toLowerCase();
    const attrVal = m[2] !== undefined ? m[2] : (m[3] || "");
    if (attrName === "src" && !src) src = attrVal.trim();
    else if (attrName === "alt" && !alt) alt = attrVal.trim();
  }
  if (!src || !isSafeMarkdownBareImgSrc(src)) return null;
  if (typeof resolveMediaRawUrl === "function" && !resolveMediaRawUrl(src)) return null;
  return { src, alt };
}

function renderInlineMarkdown(text) {
  if (!text) return "";
  // Strip private-use sentinel characters from untrusted input before stashing placeholders.
  text = String(text).replace(/[\uE010\uE011\uE014\uE015\uE016-\uE01C]/g, "");
  const cleanWxText = (s) => (typeof stripWeChatDisplayPrefix === "function" ? stripWeChatDisplayPrefix(s) : s);

  // Protect inline code spans from the very start so auto-links, HTML normalization,
  // image/link regexes, emphasis/strike/highlight, and <agent-embed> never mutate code contents.
  const renderedCodeSpans = [];
  const stashInlineCode = (rawCode) => {
    const idx = renderedCodeSpans.length;
    renderedCodeSpans.push({
      raw: rawCode,
      html: `<code class="inline-code">${cleanWxText(escapeHtml(rawCode))}</code>`
    });
    return `\uE010CODE${idx}\uE011`;
  };
  text = extractInlineCodeSpans(text, stashInlineCode);

  // Protect rendered component HTML blocks (inline math, image cards, embed cards) so later
  // HTML escaping and markdown emphasis/strike/highlight regexes never mutate their internals.
  const protectedHtmlBlocks = [];
  const stashHtmlBlock = (markup, plainText = "") => {
    const idx = protectedHtmlBlocks.length;
    protectedHtmlBlocks.push({ html: markup, text: plainText });
    return `\uE014HTML${idx}\uE015`;
  };

  if (text.includes("$") || text.includes("\\")) {
    text = extractInlineMathSpans(text, (inner, isDisplay) => {
      return stashHtmlBlock(buildInlineMathHtml(inner, isDisplay), cleanMathExpr(inner));
    });
    if (text.includes("\\")) {
      text = processBareLatexSymbols(text);
    }
  }

  if (text.includes("implementation_plan.md") && !text.includes("[implementation_plan.md]") && !text.includes("](implementation_plan.md)")) {
    text = text.replace(/implementation_plan\.md/g, "[implementation_plan.md](implementation_plan.md)");
  }
  if (text.includes("walkthrough.md") && !text.includes("[walkthrough.md]") && !text.includes("](walkthrough.md)")) {
    text = text.replace(/walkthrough\.md/g, "[walkthrough.md](walkthrough.md)");
  }
  if (text.includes("task.md") && !text.includes("[task.md]") && !text.includes("](task.md)")) {
    text = text.replace(/task\.md/g, "[task.md](task.md)");
  }

  // Normalize HTML whitespace & common named entities outside of inline code spans (single map-backed pass)
  if (text.includes("&")) {
    text = text.replace(INLINE_HTML_ENTITY_RE, (full, key) => {
      const exact = INLINE_HTML_ENTITY_EXACT[key];
      if (exact !== undefined) return exact;
      const mapped = INLINE_HTML_ENTITY_MAP[key.toLowerCase()];
      return mapped !== undefined ? mapped : full;
    });
  }

  // Normalize inline HTML tags outside of inline code spans
  if (text.includes("<")) {
    text = text
      .replace(/[ \t]*<(?:\/br|br\b[^>]*\/?)>[ \t]*\n?/gi, "\uE016")
      .replace(/<(?:b|strong)\b[^>]*>([\s\S]*?)<\/(?:b|strong)>/gi, "**$1**")
      .replace(/<(?:i|em)\b[^>]*>([\s\S]*?)<\/(?:i|em)>/gi, "*$1*")
      .replace(/<(?:s|del|strike)\b[^>]*>([\s\S]*?)<\/(?:s|del|strike)>/gi, "~~$1~~")
      .replace(/<mark\b[^>]*>([\s\S]*?)<\/mark>/gi, "==$1==")
      .replace(/<code\b[^>]*>([\s\S]*?)<\/code>/gi, (_, inner) => stashInlineCode(inner))
      .replace(/<kbd\b[^>]*>([\s\S]*?)<\/kbd>/gi, (_, inner) => stashInlineCode(`[${inner}]`))
      .replace(/<(?:u|ins)\b[^>]*>([\s\S]*?)<\/(?:u|ins)>/gi, "\uE017$1\uE018")
      .replace(/<sup\b[^>]*>([\s\S]*?)<\/sup>/gi, "\uE019$1\uE01A")
      .replace(/<sub\b[^>]*>([\s\S]*?)<\/sub>/gi, "\uE01B$1\uE01C");
  }

  let html = escapeHtml(text);
  if (/[\uE016-\uE01C]/.test(html)) {
    html = html
      .replace(/\uE016/g, "<br/>")
      .replace(/\uE017/g, "<u>")
      .replace(/\uE018/g, "</u>")
      .replace(/\uE019/g, "<sup>")
      .replace(/\uE01A/g, "</sup>")
      .replace(/\uE01B/g, "<sub>")
      .replace(/\uE01C/g, "</sub>");
  }

  // Helper to decode protected inline code and HTML placeholders back to plain text
  const decodeFragmentToRaw = (fragment) => {
    let raw = htmlUnescape(fragment);
    if (renderedCodeSpans.length > 0 && raw.includes("\uE010CODE")) {
      raw = raw.replace(/\uE010CODE(\d+)\uE011/g, (_, idx) => {
        const entry = renderedCodeSpans[Number(idx)];
        return entry ? entry.raw : "";
      });
    }
    if (protectedHtmlBlocks.length > 0 && raw.includes("\uE014HTML")) {
      raw = raw.replace(/\uE014HTML(\d+)\uE015/g, (_, idx) => {
        const entry = protectedHtmlBlocks[Number(idx)];
        return entry ? entry.text : "";
      });
    }
    return raw;
  };

  // 1 & 2. Linked images ([![alt](thumb)](orig)) and standard markdown images (![alt](url))
  if (html.includes("![")) {
    if (html.includes("[![")) {
      html = html.replace(/\[!\[([^\]]*)\]\(([^)]+)\)\]\(([^)]+)\)/g, (_, alt, thumbUrl, origUrl) => {
        const rawAlt = decodeFragmentToRaw(alt);
        return stashHtmlBlock(
          buildImageThumbnailCard(decodeFragmentToRaw(origUrl), decodeFragmentToRaw(thumbUrl), rawAlt),
          rawAlt
        );
      });
    }
    html = html.replace(/!\[([^\]]*)\]\(([^)]+)\)/g, (_, alt, url) => {
      const rawAlt = decodeFragmentToRaw(alt);
      return stashHtmlBlock(
        buildImageThumbnailCard(decodeFragmentToRaw(url), null, rawAlt),
        rawAlt
      );
    });
  }

  // 3. MEDIA: path anywhere in text (preserve leading whitespace or <br/>)
  if (html.includes("MEDIA:")) {
    html = html.replace(/(^|\s|<br\/>)MEDIA:([^\s<"'`\n]+)/g, (_, lead, path) => {
      return lead + stashHtmlBlock(buildImageThumbnailCard(decodeFragmentToRaw(path), null, ""));
    });
  }

  // 4. Markdown links with file icon support (only allow safe URL protocols)
  if (html.includes("[") && html.includes("](")) {
    html = html.replace(/!\[|\[([^\]]+)\]\(([^)]+)\)/g, (match, linkText, url) => {
      if (linkText === undefined) return match;
      const rawUrl = decodeFragmentToRaw(url);
      const rawLinkText = cleanWxText(decodeFragmentToRaw(linkText));
      const displayLinkText = cleanWxText(linkText);
      const isRawFileUri = /^file:\/\//i.test(rawUrl);
      let effectiveHrefUrl = rawUrl;
      if (isRawFileUri) {
        if (/[\u0000-\u001F\u007F]/.test(rawUrl)) return `${displayLinkText}`;
        const afterScheme = rawUrl.slice(7);
        const isSafeLocalFileHost =
          afterScheme.startsWith("/") ||
          afterScheme.startsWith("~/") ||
          /^localhost[/\\]/i.test(afterScheme) ||
          /^[A-Za-z]:[/\\]/.test(afterScheme);
        if (!isSafeLocalFileHost) return `${displayLinkText}`;
        let decodedCheck = afterScheme;
        try { decodedCheck = decodeURIComponent(afterScheme); } catch (_) {}
        if (decodedCheck.split(/[/\\]/).some(seg => seg === "..")) return `${displayLinkText}`;
        const cleanFileTarget = typeof stripTrailingLocalLocationSuffix === "function"
          ? stripTrailingLocalLocationSuffix(rawUrl)
          : rawUrl;
        effectiveHrefUrl = resolveMediaRawUrl(cleanFileTarget);
        if (!isSafeURL(effectiveHrefUrl)) return `${displayLinkText}`;
      } else if (!isSafeURL(rawUrl)) {
        return `${displayLinkText}`;
      }
      const lower = rawUrl.toLowerCase();
      let isExternalOrigin = true;
      if (isRawFileUri) {
        isExternalOrigin = false;
      } else if (typeof location !== "undefined" && location?.host) {
        try {
          const parsedLinkUrl = new URL(rawUrl, location.href);
          isExternalOrigin = parsedLinkUrl.host.toLowerCase() !== location.host.toLowerCase();
        } catch {
          isExternalOrigin = !lower.includes(location.host.toLowerCase());
        }
      }
      const isExternalWeb = !isRawFileUri && /^https?:\/\//i.test(rawUrl) && !lower.includes("/api/v1/files/raw") && !lower.includes("/static/artifacts/") && isExternalOrigin;
      if (isImageResource(rawUrl)) {
        return stashHtmlBlock(buildImageThumbnailCard(rawUrl, null, rawLinkText), rawLinkText);
      }
      const icon = isExternalWeb ? null : (resolveFileIcon(rawLinkText) || resolveFileIcon(rawUrl));
      const cleanLocalLower = (typeof stripTrailingLocalLocationSuffix === "function"
        ? stripTrailingLocalLocationSuffix(lower)
        : lower.split("#")[0].split("?")[0]
      ).replace(/:l?\d+(?:[:-]l?\d+)?$/i, "");
      const localExt = !isExternalWeb && typeof extractLocalFileExtension === "function"
        ? extractLocalFileExtension(rawUrl)
        : "";
      const preHashExt = isRawFileUri && typeof extractLocalFileExtension === "function"
        ? extractLocalFileExtension(rawUrl.split("#")[0])
        : "";
      if (isRawFileUri && ((localExt && MD_LINK_BLOCKED_LOCAL_EXTS.has(localExt)) || (preHashExt && MD_LINK_BLOCKED_LOCAL_EXTS.has(preHashExt)))) {
        return `${displayLinkText}`;
      }
      const isDoc = !isExternalWeb && isPreviewableDocumentResource(rawUrl);
      const isMdExt = cleanLocalLower.endsWith(".md") || cleanLocalLower.endsWith(".markdown") ||
        cleanLocalLower.endsWith(".rmd") || cleanLocalLower.endsWith(".rmarkdown") ||
        cleanLocalLower.endsWith(".tex") || cleanLocalLower.endsWith(".latex") ||
        cleanLocalLower.endsWith(".ipynb") || cleanLocalLower.endsWith(".html") || cleanLocalLower.endsWith(".htm") ||
        cleanLocalLower.endsWith(".r") || cleanLocalLower.endsWith(".rprofile");
      const isArtifactHint = lower.includes("/brain/") || lower.includes("/static/artifacts/") ||
        lower.includes("implementation_plan") || lower.includes("walkthrough");
      const isMd = !isExternalWeb && !isDoc && (isMdExt || (isArtifactHint && !localExt));
      if (isRawFileUri && !isMd && !localExt) {
        return `${displayLinkText}`;
      }
      const isPlan = !isExternalWeb && !isDoc && isMd && (lower.includes("implementation_plan") || rawLinkText.toLowerCase().includes("implementation_plan") || lower.includes("walkthrough") || rawLinkText.toLowerCase().includes("walkthrough"));
      const extraClass = isPlan ? " plan-btn-link" : (isMd ? " markdown-file-link" : "");
      const arrowSvg = isPlan ? '<svg class="plan-btn-arrow" width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"></path><polyline points="15 3 21 3 21 9"></polyline><line x1="10" y1="14" x2="21" y2="3"></line></svg>' : '';
      let finalHrefUrl = effectiveHrefUrl;
      let downloadAttr = "";
      if (isRawFileUri && !isMd && localExt && !MD_LINK_INLINE_PREVIEW_EXTS.has(localExt)) {
        const sep = finalHrefUrl.includes("?") ? "&" : "?";
        finalHrefUrl = `${finalHrefUrl}${sep}download=1`;
        downloadAttr = " download";
      }
      const href = protectMdAttr(escapeHtml(finalHrefUrl));
      const mdTargetUrl = protectMdAttr(escapeHtml(
        isRawFileUri && typeof stripTrailingLocalLocationSuffix === "function"
          ? stripTrailingLocalLocationSuffix(rawUrl)
          : rawUrl
      ));
      const titleAttr = protectMdAttr(escapeHtml(rawLinkText));
      const mdAttrs = isMd ? ` data-md-url="${mdTargetUrl}" data-md-title="${titleAttr}"` : "";
      const isExtHttp = isExternalWeb || (!isRawFileUri && !isMd && !isDoc && /^https?:\/\//i.test(rawUrl) && isExternalOrigin);
      const extAttrs = isExtHttp ? ` target="_blank" rel="noopener noreferrer"` : ` rel="noopener noreferrer"`;
      if (icon) {
        return `<a href="${href}" class="file-link${extraClass}"${mdAttrs}${downloadAttr}${extAttrs}><img src="/icons/files/${icon}.svg" class="file-icon" alt="" /><span>${displayLinkText}</span>${arrowSvg}</a>`;
      }
      return `<a href="${href}" class="text-link${extraClass}"${mdAttrs}${downloadAttr}${extAttrs}><span>${displayLinkText}</span>${arrowSvg}</a>`;
    });
  }

  // 5. Agent embed tag: <agent-embed src="..."></agent-embed> (runs before restoring inline code spans)
  if (html.includes("&lt;") && /agent-embed/i.test(html)) {
    html = html.replace(
      /&lt;agent-embed\b(?:(?!&gt;)[\s\S])*?\bsrc=(&quot;|&#039;)((?:(?!\1|&gt;)[\s\S])+?)\1(?:(?!&gt;)[\s\S])*?&gt;(?:\s*&lt;\/agent-embed&gt;)?/gi,
      (_, _quote, src) => stashHtmlBlock(buildAgentEmbedCard(decodeFragmentToRaw(src)))
    );
  }

  // 5.1 Safe bare HTML <img> tag in Markdown (only whitelist src/alt, drop all other attributes)
  if (html.includes("&lt;") && /&lt;img\s/i.test(html)) {
    html = html.replace(/&lt;img\s(?:(?!&gt;)[\s\S])*?&gt;/gi, (fullMatch) => {
      const parsed = parseSafeMarkdownHtmlImgTag(decodeFragmentToRaw(fullMatch));
      if (!parsed) return fullMatch;
      const cardHtml = buildImageThumbnailCard(parsed.src, null, parsed.alt);
      if (!cardHtml) return fullMatch;
      return stashHtmlBlock(cardHtml, parsed.alt);
    });
  }

  // 5.5 Auto-link bare local previewable file paths (POSIX roots, ~/, Windows drive paths)
  // outside HTML tags, inline code spans, protected blocks, and existing URLs.
  if (html.includes("/") || html.includes("\\")) {
    html = autoLinkBareLocalPathsInHtml(html, stashHtmlBlock, cleanWxText);
  }

  // Strip gateway hash prefix in plain text nodes without touching HTML tag attributes (href, src, data-*)
  if (html.includes("聊天记录") && html.includes("-")) {
    html = html.split(/(<[^>]+>)/g).map((part, idx) => (idx % 2 === 1 ? part : cleanWxText(part))).join("");
  }

  // Bold + Italic, Bold, Italic (preserving exact precedence while skipping absent delimiters)
  const hasStar = html.includes("*");
  const hasUnder = html.includes("_");
  if (hasStar || hasUnder) {
    const hasDoubleStar = hasStar && html.includes("**");
    const hasDoubleUnder = hasUnder && html.includes("__");
    if (hasDoubleStar) {
      html = html.replace(/\*\*\*((?:[^*]|\*(?!\*\*))+?)\*\*\*/g, '<strong><em>$1</em></strong>');
    }
    if (hasDoubleUnder) {
      html = html.replace(/(^|[^A-Za-z0-9_{}])___((?:[^_]|_(?!__))+?)___(?![A-Za-z0-9_{}])/g, '$1<strong><em>$2</em></strong>');
    }
    if (hasDoubleStar) {
      html = html.replace(/\*\*((?:[^*]|\*(?!\*))+?)\*\*/g, '<strong>$1</strong>');
    }
    if (hasDoubleUnder) {
      html = html.replace(/(^|[^A-Za-z0-9_{}])__((?:[^_]|_(?!_))+?)__(?![A-Za-z0-9_{}])/g, '$1<strong>$2</strong>');
    }
    if (hasStar) {
      html = html.replace(/\*{2,}|\*([^*\n]+?)\*(?!\*)/g, (m, inner) => (inner !== undefined ? `<em>${inner}</em>` : m));
    }
    if (hasUnder) {
      html = html.replace(/(^|[^A-Za-z0-9_{}])_([^_\n]+?)_(?![A-Za-z0-9_{}])/g, '$1<em>$2</em>');
    }
  }

  // Strikethrough & Highlight
  if (html.includes("~~")) {
    html = html.replace(/~~((?:[^~]|~(?!~))+?)~~/g, '<del>$1</del>');
  }
  if (html.includes("==")) {
    html = html.replace(/==((?:[^=]|=(?!=))+?)==/g, '<mark class="md-highlight" style="background: rgba(255, 214, 10, 0.28); color: inherit; padding: 0 3px; border-radius: 3px;">$1</mark>');
  }

  // Restore protected component HTML blocks first (only in text segments outside HTML tags),
  // then inline code spans.
  if (protectedHtmlBlocks.length > 0 && html.includes("\uE014HTML")) {
    html = html.split(/(<[^>]+>)/g).map((part, partIdx) => {
      if (partIdx % 2 === 1 || !part || !part.includes("\uE014HTML")) return part;
      return part.replace(/\uE014HTML(\d+)\uE015/g, (_, idx) => {
        const entry = protectedHtmlBlocks[Number(idx)];
        return entry ? entry.html : "";
      });
    }).join("");
  }
  if (renderedCodeSpans.length > 0) {
    const extractStandaloneClickableCodeUrl = (rawCode) => {
      const trimmed = String(rawCode || "").trim();
      if (!trimmed || !/^https?:\/\//i.test(trimmed)) return null;
      if (/[\s{}<>"'`$*\\|;,]/.test(trimmed)) return null;
      let parenDepth = 0;
      let bracketDepth = 0;
      for (let ci = 0; ci < trimmed.length; ci++) {
        const ch = trimmed[ci];
        if (ch === "(") parenDepth++;
        else if (ch === ")") { if (parenDepth === 0) return null; parenDepth--; }
        else if (ch === "[") bracketDepth++;
        else if (ch === "]") { if (bracketDepth === 0) return null; bracketDepth--; }
      }
      if (parenDepth !== 0 || bracketDepth !== 0) return null;
      const lower = trimmed.toLowerCase();
      if (lower.includes("/api/v1/files/raw") || lower.includes("/static/artifacts/")) return null;
      const schemeLen = lower.startsWith("https://") ? 8 : 7;
      if (trimmed.length <= schemeLen) return null;
      const rest = trimmed.slice(schemeLen);
      const slashIdx = rest.search(/[/?#]/);
      const authority = slashIdx >= 0 ? rest.slice(0, slashIdx) : rest;
      const hostPort = authority.includes("@") ? authority.slice(authority.lastIndexOf("@") + 1) : authority;
      if (!hostPort) return null;
      if (hostPort.startsWith("[")) {
        const closeIdx = hostPort.indexOf("]");
        if (closeIdx <= 1) return null;
        const afterClose = hostPort.slice(closeIdx + 1);
        if (afterClose) {
          if (!afterClose.startsWith(":")) return null;
          const portStr = afterClose.slice(1);
          if (!/^\d+$/.test(portStr)) return null;
          const portNum = Number(portStr);
          if (portNum < 1 || portNum > 65535) return null;
        }
      } else {
        const colonIdx = hostPort.indexOf(":");
        const host = colonIdx >= 0 ? hostPort.slice(0, colonIdx) : hostPort;
        if (!host || host.startsWith(".") || host.endsWith(".") || host.includes("..")) return null;
        if (colonIdx >= 0) {
          const portStr = hostPort.slice(colonIdx + 1);
          if (!/^\d+$/.test(portStr)) return null;
          const portNum = Number(portStr);
          if (portNum < 1 || portNum > 65535) return null;
        }
      }
      const href = (schemeLen === 8 ? "https://" : "http://") + trimmed.slice(schemeLen);
      if (!isSafeURL(href)) return null;
      return { display: trimmed, href };
    };
    let insideAnchor = 0;
    html = html.split(/(<[^>]+>)/g).map((part, partIdx) => {
      if (partIdx % 2 === 1) {
        if (/^<a\b/i.test(part)) insideAnchor++;
        else if (/^<\/a>/i.test(part) && insideAnchor > 0) insideAnchor--;
        return part;
      }
      if (!part || !part.includes("\uE010CODE")) return part;
      return part.replace(/\uE010CODE(\d+)\uE011/g, (_, idx) => {
        const entry = renderedCodeSpans[Number(idx)];
        if (!entry) return "";
        if (insideAnchor === 0) {
          const standalone = extractStandaloneClickableCodeUrl(entry.raw);
          if (standalone) {
            const escHref = escapeHtml(standalone.href);
            const escDisplay = escapeHtml(standalone.display);
            return `<a href="${escHref}" class="text-link" target="_blank" rel="noopener noreferrer"><span>${escDisplay}</span></a>`;
          }
        }
        return entry.html;
      });
    }).join("");
  }

  return html;
}

const LANGUAGE_REGISTRY = {
  // JVM & Modern Mobile
  kt: { displayName: "Kotlin", color: "#7F52FF", glyph: "" },
  kts: { displayName: "Kotlin Script", color: "#7F52FF", glyph: "" },
  kotlin: { displayName: "Kotlin", color: "#7F52FF", glyph: "" },
  java: { displayName: "Java", color: "#E76F00", glyph: "" },
  jar: { displayName: "Java Archive", color: "#E76F00", glyph: "" },
  scala: { displayName: "Scala", color: "#DC322F", glyph: "" },
  sc: { displayName: "Scala Script", color: "#DC322F", glyph: "" },
  groovy: { displayName: "Groovy", color: "#4298B8", glyph: "" },
  gvy: { displayName: "Groovy", color: "#4298B8", glyph: "" },
  clj: { displayName: "Clojure", color: "#5881D8", glyph: "" },
  cljs: { displayName: "ClojureScript", color: "#5881D8", glyph: "" },
  cljc: { displayName: "Clojure Common", color: "#5881D8", glyph: "" },
  edn: { displayName: "EDN", color: "#5881D8", glyph: "" },
  swift: { displayName: "Swift", color: "#F05138", glyph: "" },
  dart: { displayName: "Dart", color: "#0175C2", glyph: "" },

  // Python & Data Science
  py: { displayName: "Python", color: "#3776AB", glyph: "" },
  pyw: { displayName: "Python", color: "#3776AB", glyph: "" },
  python: { displayName: "Python", color: "#3776AB", glyph: "" },
  ipynb: { displayName: "Jupyter", color: "#DA5B0B", glyph: "" },
  r: { displayName: "R", color: "#276DC3", glyph: "" },
  rscript: { displayName: "R Script", color: "#276DC3", glyph: "" },
  rmd: { displayName: "R Markdown", color: "#276DC3", glyph: "" },
  rmarkdown: { displayName: "R Markdown", color: "#276DC3", glyph: "" },
  rprofile: { displayName: "R Profile", color: "#276DC3", glyph: "" },
  renviron: { displayName: "R Environ", color: "#276DC3", glyph: "" },
  namespace: { displayName: "R Namespace", color: "#276DC3", glyph: "" },
  julia: { displayName: "Julia", color: "#A270BA", glyph: "" },
  jl: { displayName: "Julia", color: "#A270BA", glyph: "" },

  // JavaScript & TypeScript Ecosystem
  ts: { displayName: "TypeScript", color: "#3178C6", glyph: "" },
  mts: { displayName: "TypeScript Module", color: "#3178C6", glyph: "" },
  cts: { displayName: "TypeScript CommonJS", color: "#3178C6", glyph: "" },
  typescript: { displayName: "TypeScript", color: "#3178C6", glyph: "" },
  tsx: { displayName: "React TSX", color: "#007ACC", glyph: "" },
  js: { displayName: "JavaScript", color: "#F7DF1E", glyph: "" },
  mjs: { displayName: "JavaScript Module", color: "#F7DF1E", glyph: "" },
  cjs: { displayName: "JavaScript CommonJS", color: "#F7DF1E", glyph: "" },
  javascript: { displayName: "JavaScript", color: "#F7DF1E", glyph: "" },
  jsx: { displayName: "React JSX", color: "#61DAFB", glyph: "" },
  vue: { displayName: "Vue", color: "#41B883", glyph: "" },
  svelte: { displayName: "Svelte", color: "#FF3E00", glyph: "" },
  astro: { displayName: "Astro", color: "#FF5D01", glyph: "" },
  mdx: { displayName: "MDX", color: "#1B1F24", glyph: "" },
  marko: { displayName: "Marko", color: "#25D2FF", glyph: "" },
  qml: { displayName: "QML", color: "#41CD52", glyph: "" },

  // Systems & Compiled Languages
  go: { displayName: "Go", color: "#00ADD8", glyph: "" },
  golang: { displayName: "Go", color: "#00ADD8", glyph: "" },
  rs: { displayName: "Rust", color: "#DEA584", glyph: "🦀" },
  rust: { displayName: "Rust", color: "#DEA584", glyph: "🦀" },
  c: { displayName: "C", color: "#555555", glyph: "" },
  h: { displayName: "C Header", color: "#555555", glyph: "" },
  cpp: { displayName: "C++", color: "#00599C", glyph: "" },
  "c++": { displayName: "C++", color: "#00599C", glyph: "" },
  cc: { displayName: "C++", color: "#00599C", glyph: "" },
  cxx: { displayName: "C++", color: "#00599C", glyph: "" },
  hpp: { displayName: "C++ Header", color: "#00599C", glyph: "" },
  hxx: { displayName: "C++ Header", color: "#00599C", glyph: "" },
  cs: { displayName: "C#", color: "#178600", glyph: "" },
  "c#": { displayName: "C#", color: "#178600", glyph: "" },
  csharp: { displayName: "C#", color: "#178600", glyph: "" },
  fs: { displayName: "F#", color: "#B845FC", glyph: "" },
  "f#": { displayName: "F#", color: "#B845FC", glyph: "" },
  fsi: { displayName: "F# Interface", color: "#B845FC", glyph: "" },
  fsx: { displayName: "F# Script", color: "#B845FC", glyph: "" },
  vb: { displayName: "Visual Basic", color: "#945DB7", glyph: "" },
  zig: { displayName: "Zig", color: "#F7A41D", glyph: "" },
  nim: { displayName: "Nim", color: "#FFC200", glyph: "" },
  nims: { displayName: "Nim Script", color: "#FFC200", glyph: "" },
  d: { displayName: "D", color: "#BA595E", glyph: "" },
  di: { displayName: "D Interface", color: "#BA595E", glyph: "" },
  v: { displayName: "V", color: "#4F87C4", glyph: "" },
  vsh: { displayName: "V Script", color: "#4F87C4", glyph: "" },
  odin: { displayName: "Odin", color: "#1389B0", glyph: "" },
  cr: { displayName: "Crystal", color: "#000100", glyph: "" },
  crystal: { displayName: "Crystal", color: "#000100", glyph: "" },
  carbon: { displayName: "Carbon", color: "#117766", glyph: "" },
  m: { displayName: "Objective-C", color: "#438EFF", glyph: "" },
  objc: { displayName: "Objective-C", color: "#438EFF", glyph: "" },
  mm: { displayName: "Objective-C++", color: "#00599C", glyph: "" },
  objcpp: { displayName: "Objective-C++", color: "#00599C", glyph: "" },
  f: { displayName: "Fortran", color: "#4D41B1", glyph: "" },
  for: { displayName: "Fortran", color: "#4D41B1", glyph: "" },
  f90: { displayName: "Fortran 90", color: "#4D41B1", glyph: "" },
  f95: { displayName: "Fortran 95", color: "#4D41B1", glyph: "" },
  fortran: { displayName: "Fortran", color: "#4D41B1", glyph: "" },
  cob: { displayName: "COBOL", color: "#005A9C", glyph: "" },
  cbl: { displayName: "COBOL", color: "#005A9C", glyph: "" },
  cobol: { displayName: "COBOL", color: "#005A9C", glyph: "" },
  pas: { displayName: "Pascal", color: "#E3F171", glyph: "" },
  pp: { displayName: "Pascal", color: "#E3F171", glyph: "" },
  pascal: { displayName: "Pascal", color: "#E3F171", glyph: "" },
  delphi: { displayName: "Delphi", color: "#E3F171", glyph: "" },
  ada: { displayName: "Ada", color: "#02F88C", glyph: "" },
  adb: { displayName: "Ada Body", color: "#02F88C", glyph: "" },
  ads: { displayName: "Ada Spec", color: "#02F88C", glyph: "" },

  // Functional & Scripting Languages
  rb: { displayName: "Ruby", color: "#CC342D", glyph: "💎" },
  ruby: { displayName: "Ruby", color: "#CC342D", glyph: "💎" },
  php: { displayName: "PHP", color: "#4F5D95", glyph: "" },
  lua: { displayName: "Lua", color: "#000080", glyph: "" },
  hs: { displayName: "Haskell", color: "#5E5086", glyph: "" },
  lhs: { displayName: "Haskell", color: "#5E5086", glyph: "" },
  haskell: { displayName: "Haskell", color: "#5E5086", glyph: "" },
  ex: { displayName: "Elixir", color: "#6E4A7E", glyph: "" },
  exs: { displayName: "Elixir Script", color: "#6E4A7E", glyph: "" },
  elixir: { displayName: "Elixir", color: "#6E4A7E", glyph: "" },
  erl: { displayName: "Erlang", color: "#B83998", glyph: "" },
  hrl: { displayName: "Erlang Header", color: "#B83998", glyph: "" },
  erlang: { displayName: "Erlang", color: "#B83998", glyph: "" },
  ocaml: { displayName: "OCaml", color: "#EE6A1A", glyph: "" },
  ml: { displayName: "OCaml", color: "#EE6A1A", glyph: "" },
  mli: { displayName: "OCaml Header", color: "#EE6A1A", glyph: "" },
  elm: { displayName: "Elm", color: "#60B5CC", glyph: "" },
  purs: { displayName: "PureScript", color: "#1D222D", glyph: "" },
  purescript: { displayName: "PureScript", color: "#1D222D", glyph: "" },
  res: { displayName: "ReScript", color: "#E6484F", glyph: "" },
  rescript: { displayName: "ReScript", color: "#E6484F", glyph: "" },
  re: { displayName: "ReasonML", color: "#DB4D3F", glyph: "" },
  sml: { displayName: "Standard ML", color: "#DC5B23", glyph: "" },
  lisp: { displayName: "Lisp", color: "#3FB68B", glyph: "" },
  lsp: { displayName: "Lisp", color: "#3FB68B", glyph: "" },
  el: { displayName: "Emacs Lisp", color: "#7F5AB6", glyph: "" },
  emacs: { displayName: "Emacs Lisp", color: "#7F5AB6", glyph: "" },
  scheme: { displayName: "Scheme", color: "#1E4AEC", glyph: "" },
  scm: { displayName: "Scheme", color: "#1E4AEC", glyph: "" },
  ss: { displayName: "Scheme", color: "#1E4AEC", glyph: "" },
  racket: { displayName: "Racket", color: "#3C5CAA", glyph: "" },
  rkt: { displayName: "Racket", color: "#3C5CAA", glyph: "" },
  pl: { displayName: "Perl", color: "#0298C3", glyph: "" },
  pm: { displayName: "Perl Module", color: "#0298C3", glyph: "" },
  perl: { displayName: "Perl", color: "#0298C3", glyph: "" },
  raku: { displayName: "Raku", color: "#000000", glyph: "" },
  p6: { displayName: "Perl 6", color: "#000000", glyph: "" },

  // Web Styling & Templates
  html: { displayName: "HTML", color: "#E34F26", glyph: "" },
  htm: { displayName: "HTML", color: "#E34F26", glyph: "" },
  css: { displayName: "CSS", color: "#1572B6", glyph: "" },
  scss: { displayName: "SCSS", color: "#CD6799", glyph: "" },
  sass: { displayName: "Sass", color: "#CD6799", glyph: "" },
  less: { displayName: "Less", color: "#1D365D", glyph: "" },
  styl: { displayName: "Stylus", color: "#FF6347", glyph: "" },
  stylus: { displayName: "Stylus", color: "#FF6347", glyph: "" },
  postcss: { displayName: "PostCSS", color: "#DD3A0A", glyph: "" },
  tailwind: { displayName: "Tailwind", color: "#38B2AC", glyph: "" },
  tailwindcss: { displayName: "Tailwind", color: "#38B2AC", glyph: "" },
  pug: { displayName: "Pug", color: "#A86454", glyph: "" },
  jade: { displayName: "Jade", color: "#A86454", glyph: "" },
  hbs: { displayName: "Handlebars", color: "#F7931E", glyph: "" },
  handlebars: { displayName: "Handlebars", color: "#F7931E", glyph: "" },
  mustache: { displayName: "Mustache", color: "#000000", glyph: "" },
  jinja: { displayName: "Jinja", color: "#B41717", glyph: "" },
  jinja2: { displayName: "Jinja2", color: "#B41717", glyph: "" },
  j2: { displayName: "Jinja2", color: "#B41717", glyph: "" },
  twig: { displayName: "Twig", color: "#84B700", glyph: "" },
  liquid: { displayName: "Liquid", color: "#4878FF", glyph: "" },
  blade: { displayName: "Blade", color: "#F05340", glyph: "" },
  erb: { displayName: "ERB", color: "#CC342D", glyph: "" },
  haml: { displayName: "HAML", color: "#ECE2A9", glyph: "" },
  slim: { displayName: "Slim", color: "#2B2B2B", glyph: "" },

  // Shell & System Automation
  sh: { displayName: "Shell", color: "#4EAA25", glyph: "" },
  bash: { displayName: "Bash", color: "#4EAA25", glyph: "" },
  zsh: { displayName: "Zsh", color: "#4EAA25", glyph: "" },
  shell: { displayName: "Shell", color: "#4EAA25", glyph: "" },
  fish: { displayName: "Fish", color: "#D46A4C", glyph: "" },
  ps1: { displayName: "PowerShell", color: "#012456", glyph: "" },
  pwsh: { displayName: "PowerShell", color: "#012456", glyph: "" },
  powershell: { displayName: "PowerShell", color: "#012456", glyph: "" },
  bat: { displayName: "Batch", color: "#C1F12E", glyph: "" },
  cmd: { displayName: "Command", color: "#C1F12E", glyph: "" },
  awk: { displayName: "AWK", color: "#333333", glyph: "" },
  sed: { displayName: "Sed", color: "#4A4A4A", glyph: "" },
  applescript: { displayName: "AppleScript", color: "#1088E0", glyph: "" },
  scpt: { displayName: "AppleScript", color: "#1088E0", glyph: "" },
  ahk: { displayName: "AutoHotkey", color: "#245E1B", glyph: "" },
  autohotkey: { displayName: "AutoHotkey", color: "#245E1B", glyph: "" },
  au3: { displayName: "AutoIt", color: "#0078D7", glyph: "" },
  vim: { displayName: "Vim Script", color: "#019833", glyph: "" },
  viml: { displayName: "Vim Script", color: "#019833", glyph: "" },

  // Shaders, GPU & Hardware
  glsl: { displayName: "GLSL", color: "#5686A5", glyph: "" },
  vert: { displayName: "Vertex Shader", color: "#5686A5", glyph: "" },
  frag: { displayName: "Fragment Shader", color: "#5686A5", glyph: "" },
  geom: { displayName: "Geometry Shader", color: "#5686A5", glyph: "" },
  comp: { displayName: "Compute Shader", color: "#5686A5", glyph: "" },
  hlsl: { displayName: "HLSL", color: "#4382A1", glyph: "" },
  hlsli: { displayName: "HLSL Header", color: "#4382A1", glyph: "" },
  wgsl: { displayName: "WGSL", color: "#4A90E2", glyph: "" },
  metal: { displayName: "Metal Shading", color: "#007AFF", glyph: "" },
  cuda: { displayName: "CUDA", color: "#76B900", glyph: "" },
  cu: { displayName: "CUDA", color: "#76B900", glyph: "" },
  cuh: { displayName: "CUDA Header", color: "#76B900", glyph: "" },
  opencl: { displayName: "OpenCL", color: "#0071C5", glyph: "" },
  verilog: { displayName: "Verilog", color: "#008080", glyph: "" },
  sv: { displayName: "SystemVerilog", color: "#008080", glyph: "" },
  svh: { displayName: "SystemVerilog Header", color: "#008080", glyph: "" },
  systemverilog: { displayName: "SystemVerilog", color: "#008080", glyph: "" },
  vhd: { displayName: "VHDL", color: "#543978", glyph: "" },
  vhdl: { displayName: "VHDL", color: "#543978", glyph: "" },
  bsv: { displayName: "Bluespec", color: "#2980B9", glyph: "" },
  chisel: { displayName: "Chisel", color: "#D32F2F", glyph: "" },
  spice: { displayName: "SPICE", color: "#800080", glyph: "" },
  cir: { displayName: "SPICE Circuit", color: "#800080", glyph: "" },
  gcode: { displayName: "G-Code", color: "#5C6BC0", glyph: "" },

  // Smart Contracts & Web3
  sol: { displayName: "Solidity", color: "#AA6746", glyph: "" },
  solidity: { displayName: "Solidity", color: "#AA6746", glyph: "" },
  vy: { displayName: "Vyper", color: "#2980B9", glyph: "" },
  vyper: { displayName: "Vyper", color: "#2980B9", glyph: "" },
  cairo: { displayName: "Cairo", color: "#E84142", glyph: "" },
  move: { displayName: "Move", color: "#FF5722", glyph: "" },
  clar: { displayName: "Clarity", color: "#5546FF", glyph: "" },
  clarity: { displayName: "Clarity", color: "#5546FF", glyph: "" },
  yul: { displayName: "Yul", color: "#7B1FA2", glyph: "" },
  cdc: { displayName: "Cadence", color: "#00EF8B", glyph: "" },
  cadence: { displayName: "Cadence", color: "#00EF8B", glyph: "" },
  fc: { displayName: "FunC", color: "#0088CC", glyph: "" },
  func: { displayName: "FunC", color: "#0088CC", glyph: "" },
  tact: { displayName: "Tact", color: "#0098EA", glyph: "" },

  // Data, Query & Database
  sql: { displayName: "SQL", color: "#E38C00", glyph: "" },
  mysql: { displayName: "MySQL", color: "#4479A1", glyph: "" },
  pgsql: { displayName: "PostgreSQL", color: "#336791", glyph: "" },
  postgres: { displayName: "PostgreSQL", color: "#336791", glyph: "" },
  postgresql: { displayName: "PostgreSQL", color: "#336791", glyph: "" },
  sqlite: { displayName: "SQLite", color: "#003B57", glyph: "" },
  sqlite3: { displayName: "SQLite", color: "#003B57", glyph: "" },
  tsql: { displayName: "T-SQL", color: "#CC292B", glyph: "" },
  plsql: { displayName: "PL/SQL", color: "#DADADA", glyph: "" },
  redis: { displayName: "Redis", color: "#D82C20", glyph: "" },
  mongo: { displayName: "MongoDB", color: "#13AA52", glyph: "" },
  mongodb: { displayName: "MongoDB", color: "#13AA52", glyph: "" },
  graphql: { displayName: "GraphQL", color: "#E10098", glyph: "" },
  gql: { displayName: "GraphQL", color: "#E10098", glyph: "" },
  sparql: { displayName: "SPARQL", color: "#0C479D", glyph: "" },
  rq: { displayName: "SPARQL", color: "#0C479D", glyph: "" },
  cypher: { displayName: "Cypher", color: "#018BFF", glyph: "" },
  cql: { displayName: "Cypher", color: "#018BFF", glyph: "" },
  prisma: { displayName: "Prisma", color: "#2D3748", glyph: "" },
  promql: { displayName: "PromQL", color: "#E6522C", glyph: "" },
  logql: { displayName: "LogQL", color: "#F46800", glyph: "" },
  kql: { displayName: "Kusto (KQL)", color: "#0078D4", glyph: "" },
  kusto: { displayName: "Kusto", color: "#0078D4", glyph: "" },
  surql: { displayName: "SurrealQL", color: "#FF00A0", glyph: "" },
  edgeql: { displayName: "EdgeQL", color: "#00C853", glyph: "" },

  // Config, Serialization & Declarative Formats
  json: { displayName: "JSON", color: "#CBCB41", glyph: "" },
  jsonc: { displayName: "JSON with Comments", color: "#CBCB41", glyph: "" },
  json5: { displayName: "JSON5", color: "#CBCB41", glyph: "" },
  yaml: { displayName: "YAML", color: "#CB171E", glyph: "" },
  yml: { displayName: "YAML", color: "#CB171E", glyph: "" },
  toml: { displayName: "TOML", color: "#9C4121", glyph: "" },
  xml: { displayName: "XML", color: "#E37933", glyph: "" },
  xsd: { displayName: "XML Schema", color: "#E37933", glyph: "" },
  xsl: { displayName: "XSLT", color: "#E37933", glyph: "" },
  xslt: { displayName: "XSLT", color: "#E37933", glyph: "" },
  ini: { displayName: "INI", color: "#6D8086", glyph: "" },
  cfg: { displayName: "Config", color: "#6D8086", glyph: "" },
  conf: { displayName: "Config", color: "#6D8086", glyph: "" },
  env: { displayName: "ENV", color: "#ECD53F", glyph: "🔑" },
  csv: { displayName: "CSV", color: "#1D6F42", glyph: "" },
  tsv: { displayName: "TSV", color: "#1D6F42", glyph: "" },
  kdl: { displayName: "KDL", color: "#5E81AC", glyph: "" },
  hocon: { displayName: "HOCON", color: "#8F4E8B", glyph: "" },
  ron: { displayName: "RON", color: "#8250DF", glyph: "" },
  dhall: { displayName: "Dhall", color: "#00B4B6", glyph: "" },
  cue: { displayName: "CUE", color: "#00ADD8", glyph: "" },
  jsonnet: { displayName: "Jsonnet", color: "#006494", glyph: "" },
  libsonnet: { displayName: "Jsonnet Lib", color: "#006494", glyph: "" },
  hcl: { displayName: "HCL", color: "#844FBA", glyph: "" },
  tf: { displayName: "Terraform", color: "#844FBA", glyph: "" },
  tfvars: { displayName: "Terraform Vars", color: "#844FBA", glyph: "" },
  terraform: { displayName: "Terraform", color: "#844FBA", glyph: "" },
  bicep: { displayName: "Bicep", color: "#0078D4", glyph: "" },
  nix: { displayName: "Nix", color: "#5277C3", glyph: "" },
  properties: { displayName: "Properties", color: "#2D3748", glyph: "" },

  // DevOps & Build Tooling
  docker: { displayName: "Docker", color: "#2496ED", glyph: "🐳" },
  dockerfile: { displayName: "Dockerfile", color: "#2496ED", glyph: "🐳" },
  cmake: { displayName: "CMake", color: "#064F8C", glyph: "⚙️" },
  meson: { displayName: "Meson", color: "#008B8B", glyph: "" },
  ninja: { displayName: "Ninja", color: "#555555", glyph: "" },
  starlark: { displayName: "Starlark", color: "#43A047", glyph: "" },
  bzl: { displayName: "Bazel Starlark", color: "#43A047", glyph: "" },
  bazel: { displayName: "Bazel", color: "#43A047", glyph: "" },
  just: { displayName: "Justfile", color: "#6C757D", glyph: "⚙️" },
  justfile: { displayName: "Justfile", color: "#6C757D", glyph: "⚙️" },
  earthfile: { displayName: "Earthly", color: "#30B77D", glyph: "🌍" },
  earthly: { displayName: "Earthly", color: "#30B77D", glyph: "🌍" },
  taskfile: { displayName: "Taskfile", color: "#2B5797", glyph: "" },
  vagrant: { displayName: "Vagrantfile", color: "#1563FF", glyph: "📦" },
  procfile: { displayName: "Procfile", color: "#673AB7", glyph: "⚡" },
  bb: { displayName: "BitBake", color: "#2E3440", glyph: "" },
  bbappend: { displayName: "BitBake Append", color: "#2E3440", glyph: "" },

  // Networking, RPC & Protocols
  proto: { displayName: "Protobuf", color: "#4F5D95", glyph: "" },
  protobuf: { displayName: "Protobuf", color: "#4F5D95", glyph: "" },
  capnp: { displayName: "Cap'n Proto", color: "#26A69A", glyph: "" },
  fbs: { displayName: "FlatBuffers", color: "#4DB6AC", glyph: "" },
  flatbuffers: { displayName: "FlatBuffers", color: "#4DB6AC", glyph: "" },
  thrift: { displayName: "Apache Thrift", color: "#F44336", glyph: "" },
  avro: { displayName: "Apache Avro", color: "#00897B", glyph: "" },
  avsc: { displayName: "Avro Schema", color: "#00897B", glyph: "" },
  asn: { displayName: "ASN.1", color: "#78909C", glyph: "" },
  asn1: { displayName: "ASN.1", color: "#78909C", glyph: "" },
  http: { displayName: "HTTP Request", color: "#026E00", glyph: "" },
  rest: { displayName: "REST Client", color: "#026E00", glyph: "" },
  openapi: { displayName: "OpenAPI", color: "#85EA2D", glyph: "" },
  swagger: { displayName: "Swagger", color: "#85EA2D", glyph: "" },
  asyncapi: { displayName: "AsyncAPI", color: "#0885FF", glyph: "" },
  nginx: { displayName: "Nginx", color: "#009639", glyph: "🌐" },
  apache: { displayName: "Apache", color: "#D22128", glyph: "🌐" },
  caddy: { displayName: "Caddyfile", color: "#22B24C", glyph: "🌐" },
  caddyfile: { displayName: "Caddyfile", color: "#22B24C", glyph: "🌐" },
  haproxy: { displayName: "HAProxy", color: "#11557C", glyph: "" },

  // Documentation, Scientific & Markup
  md: { displayName: "Markdown", color: "#4A90E2", glyph: "" },
  markdown: { displayName: "Markdown", color: "#4A90E2", glyph: "" },
  tex: { displayName: "LaTeX", color: "#3D6117", glyph: "" },
  latex: { displayName: "LaTeX", color: "#3D6117", glyph: "" },
  "tex-raw": { displayName: "LaTeX", color: "#3D6117", glyph: "" },
  math: { displayName: "Math", color: "#3D6117", glyph: "" },
  katex: { displayName: "KaTeX", color: "#3D6117", glyph: "" },
  bib: { displayName: "BibTeX", color: "#795548", glyph: "" },
  bibtex: { displayName: "BibTeX", color: "#795548", glyph: "" },
  typ: { displayName: "Typst", color: "#239DAD", glyph: "" },
  typst: { displayName: "Typst", color: "#239DAD", glyph: "" },
  adoc: { displayName: "AsciiDoc", color: "#E40046", glyph: "" },
  asciidoc: { displayName: "AsciiDoc", color: "#E40046", glyph: "" },
  org: { displayName: "Org-mode", color: "#77AA99", glyph: "" },
  rst: { displayName: "reStructuredText", color: "#1480C0", glyph: "" },
  restructuredtext: { displayName: "reStructuredText", color: "#1480C0", glyph: "" },
  textile: { displayName: "Textile", color: "#607D8B", glyph: "" },
  mermaid: { displayName: "Mermaid", color: "#FF3670", glyph: "" },
  puml: { displayName: "PlantUML", color: "#F57C00", glyph: "" },
  plantuml: { displayName: "PlantUML", color: "#F57C00", glyph: "" },
  dot: { displayName: "Graphviz (DOT)", color: "#30638E", glyph: "" },
  gv: { displayName: "Graphviz", color: "#30638E", glyph: "" },

  // Assembly, WebAssembly & Low-Level
  asm: { displayName: "Assembly", color: "#6E4C13", glyph: "" },
  s: { displayName: "Assembly", color: "#6E4C13", glyph: "" },
  assembly: { displayName: "Assembly", color: "#6E4C13", glyph: "" },
  nasm: { displayName: "NASM", color: "#6E4C13", glyph: "" },
  wasm: { displayName: "WebAssembly", color: "#654FF0", glyph: "" },
  wat: { displayName: "WAT", color: "#654FF0", glyph: "" },

  // Diff, Formats, Regex & Grammars
  diff: { displayName: "Diff", color: "#888888", glyph: "" },
  patch: { displayName: "Patch", color: "#888888", glyph: "" },
  txt: { displayName: "Text", color: "#888888", glyph: "" },
  log: { displayName: "Log", color: "#888888", glyph: "" },
  svg: { displayName: "SVG", color: "#FFB13B", glyph: "" },
  regex: { displayName: "RegEx", color: "#009688", glyph: "" },
  regexp: { displayName: "RegEx", color: "#009688", glyph: "" },
  bnf: { displayName: "BNF", color: "#607D8B", glyph: "" },
  ebnf: { displayName: "EBNF", color: "#607D8B", glyph: "" },
  g4: { displayName: "ANTLR", color: "#C0392B", glyph: "" },
  antlr: { displayName: "ANTLR", color: "#C0392B", glyph: "" },
  y: { displayName: "Yacc", color: "#4B6EAF", glyph: "" },
  yacc: { displayName: "Yacc", color: "#4B6EAF", glyph: "" },
  bison: { displayName: "Bison", color: "#4B6EAF", glyph: "" },
  l: { displayName: "Flex", color: "#5C6BC0", glyph: "" },
  flex: { displayName: "Flex", color: "#5C6BC0", glyph: "" },
  lex: { displayName: "Lex", color: "#5C6BC0", glyph: "" },

  // Documents
  pdf: { displayName: "PDF", color: "#F40F02", glyph: "" },
  docx: { displayName: "Word", color: "#185ABD", glyph: "" },
  doc: { displayName: "Word", color: "#185ABD", glyph: "" },
  xlsx: { displayName: "Excel", color: "#1D6F42", glyph: "" },
  xls: { displayName: "Excel", color: "#1D6F42", glyph: "" },
  pptx: { displayName: "PowerPoint", color: "#D24726", glyph: "" },
  ppt: { displayName: "PowerPoint", color: "#D24726", glyph: "" },
  key: { displayName: "Keynote", color: "#007AFF", glyph: "" }
};

function resolveLanguageInfo(lang) {
  if (!lang) return { displayName: "CODE", color: "#9da5b4", glyph: "" };
  const clean = String(lang).trim().toLowerCase().replace(/^`+|`+$/g, "");
  if (!clean) return { displayName: "CODE", color: "#9da5b4", glyph: "" };
  if (hasOwnProp(LANGUAGE_REGISTRY, clean)) return LANGUAGE_REGISTRY[clean];
  const ext = clean.includes(".") ? clean.split(".").pop() : clean;
  if (ext && hasOwnProp(LANGUAGE_REGISTRY, ext)) return LANGUAGE_REGISTRY[ext];
  return { displayName: clean.toUpperCase(), color: "#9da5b4", glyph: "" };
}

// ---------------------------------------------------------------------------
// Zero-Dependency Offline Code Syntax Highlighter (LRU Cached)
// ---------------------------------------------------------------------------
const CODE_HIGHLIGHT_CACHE = new Map();
const MAX_CODE_HIGHLIGHT_CACHE = 160;

const COMMON_CODE_KEYWORDS = new Set([
  "func", "package", "import", "return", "defer", "go", "select", "chan", "map", "range", "fallthrough",
  "type", "struct", "interface", "const", "var", "let", "val", "fun", "class", "object", "companion",
  "data", "sealed", "open", "override", "suspend", "inline", "reified", "internal", "private", "public",
  "protected", "static", "final", "abstract", "enum", "protocol", "extension", "actor", "nonisolated",
  "init", "deinit", "subscript", "guard", "where", "associatedtype", "inout", "mutating", "throws", "rethrows",
  "async", "await", "try", "catch", "finally", "throw", "new", "delete", "typeof", "instanceof", "void",
  "yield", "export", "default", "from", "as", "of", "in", "if", "else", "elif", "switch", "case", "when",
  "for", "while", "do", "break", "continue", "match", "fn", "pub", "impl", "trait", "mod", "use", "crate",
  "mut", "ref", "move", "unsafe", "extern", "dyn", "def", "lambda", "pass", "raise", "with", "global",
  "nonlocal", "assert", "del", "is", "not", "and", "or", "then", "fi", "esac", "done", "local", "readonly",
  "select", "insert", "update", "into", "values", "create", "table", "index", "alter", "drop", "join",
  "left", "right", "inner", "outer", "on", "group", "order", "by", "having", "limit", "offset", "distinct",
  "union", "all", "exists", "between", "like", "null", "nil", "None", "true", "false", "True", "False",
  "self", "Self", "this", "super", "iota"
]);

const COMMON_CODE_TYPES = new Set([
  "string", "String", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64",
  "uintptr", "byte", "rune", "float32", "float64", "complex64", "complex128", "bool", "Boolean", "error", "any",
  "Int", "Int64", "UInt", "UInt64", "Double", "Float", "CGFloat", "Bool", "Data", "Date", "URL", "UUID",
  "Array", "Dictionary", "Set", "Optional", "Result", "Task", "View", " some", "Any", "AnyObject", "Void",
  "Long", "Short", "Byte", "Char", "Unit", "Nothing", "List", "Map", "MutableList", "MutableMap", "Flow",
  "StateFlow", "SharedFlow", "i8", "i16", "i32", "i64", "i128", "isize", "u8", "u16", "u32", "u64", "u128",
  "usize", "f32", "f64", "str", "Vec", "Box", "Rc", "Arc", "Option", "Promise", "Record", "Partial", "Readonly",
  "number", "boolean", "symbol", "bigint", "never", "unknown", "dict", "list", "tuple", "set", "bytes"
]);

const CODE_TOKEN_RE = new RegExp([
  "(\\/\\*[\\s\\S]*?\\*\\/)",                                         // 1: block comment
  "(\\/\\/[^\\n]*)",                                                  // 2: // line comment
  "(#(?!!\\[)[^\\n]*)",                                               // 3: # comment / directive
  "(--[^\\n]*)",                                                      // 4: SQL/Lua -- comment
  "(\"\"\"[\\s\\S]*?\"\"\"|'''[\\s\\S]*?'''|`(?:\\\\[\\s\\S]|[^`\\\\])*`)", // 5: multi-line / template string
  "(\"(?:\\\\.|[^\"\\\\\\n])*\"|'(?:\\\\.|[^'\\\\\\n])*')",           // 6: single-line string
  "(@[A-Za-z_][A-Za-z0-9_]*|#\\[[A-Za-z0-9_:,\\s()=]+\\])",           // 7: decorator / attribute
  "\\b(0[xX][0-9a-fA-F_]+|0[bB][01_]+|0[oO][0-7_]+|\\d[0-9_]*(?:\\.[0-9_]+)?(?:[eE][+-]?\\d+)?)\\b", // 8: number
  "\\b([A-Za-z_$][A-Za-z0-9_$]*)\\b(\\s*\\()?"                        // 9: identifier, 10: call paren
].join("|"), "g");

function wrapTok(cls, text) {
  return `<span class="${cls}">${escapeHtml(text)}</span>`;
}

function highlightCodeHtml(rawCode, langClean, skipCache = false) {
  if (!rawCode) return "";
  if (rawCode.length > 60000) return escapeHtml(rawCode);

  const lang = String(langClean || "").trim().toLowerCase();
  const cacheKey = `${lang}:${fnv1aHash(rawCode)}`;
  if (!skipCache) {
    const cached = CODE_HIGHLIGHT_CACHE.get(cacheKey);
    if (cached !== undefined && cached.code === rawCode) {
      CODE_HIGHLIGHT_CACHE.delete(cacheKey);
      CODE_HIGHLIGHT_CACHE.set(cacheKey, cached);
      return cached.html;
    }
  }

  let html = "";
  if (lang === "text" || lang === "plaintext" || lang === "txt" || lang === "ascii") {
    html = escapeHtml(rawCode);
  } else if (lang === "diff" || lang === "patch") {
    html = rawCode.split("\n").map((ln) => {
      if (ln.startsWith("+++") || ln.startsWith("---") || ln.startsWith("diff ") || ln.startsWith("index ")) {
        return wrapTok("tok-meta", ln);
      }
      if (ln.startsWith("@@")) return wrapTok("tok-fn", ln);
      if (ln.startsWith("+")) return wrapTok("tok-diff-add", ln);
      if (ln.startsWith("-")) return wrapTok("tok-diff-del", ln);
      return escapeHtml(ln);
    }).join("\n");
  } else if (lang === "json" || lang === "jsonc" || lang === "jsonl") {
    const jsonRe = /(\/\/[^\n]*|\/\*[\s\S]*?\*\/)|("(?:\\.|[^"\\\n])*")(\s*:)?|\b(true|false|null)\b|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)/g;
    let last = 0;
    let m;
    while ((m = jsonRe.exec(rawCode)) !== null) {
      if (m.index > last) html += escapeHtml(rawCode.slice(last, m.index));
      if (m[1]) {
        html += wrapTok("tok-cmt", m[1]);
      } else if (m[2]) {
        html += m[3] ? wrapTok("tok-attr", m[2]) + escapeHtml(m[3]) : wrapTok("tok-str", m[2]);
      } else if (m[4]) {
        html += wrapTok("tok-kw", m[4]);
      } else if (m[5]) {
        html += wrapTok("tok-num", m[5]);
      }
      last = jsonRe.lastIndex;
    }
    if (last < rawCode.length) html += escapeHtml(rawCode.slice(last));
  } else if (lang === "html" || lang === "xml" || lang === "svg" || lang === "vue") {
    const xmlRe = /(<!--[\s\S]*?-->)|(<\/?[A-Za-z0-9:_-]+)|(\/?>)|([A-Za-z_:][A-Za-z0-9_.:-]*)(\s*=)|("(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')/g;
    let last = 0;
    let m;
    while ((m = xmlRe.exec(rawCode)) !== null) {
      if (m.index > last) html += escapeHtml(rawCode.slice(last, m.index));
      if (m[1]) html += wrapTok("tok-cmt", m[1]);
      else if (m[2]) html += wrapTok("tok-kw", m[2]);
      else if (m[3]) html += wrapTok("tok-kw", m[3]);
      else if (m[4]) html += wrapTok("tok-attr", m[4]) + escapeHtml(m[5]);
      else if (m[6]) html += wrapTok("tok-str", m[6]);
      last = xmlRe.lastIndex;
    }
    if (last < rawCode.length) html += escapeHtml(rawCode.slice(last));
  } else if (lang === "yaml" || lang === "yml" || lang === "toml" || lang === "ini" || lang === "env") {
    html = rawCode.split("\n").map((ln) => {
      if (/^\s*#/.test(ln)) return wrapTok("tok-cmt", ln);
      const kv = ln.match(/^(\s*-?\s*)([A-Za-z0-9_.-]+)(\s*[:=]\s*)(.*)$/);
      if (!kv) return escapeHtml(ln);
      const [, prefix, key, sep, rest] = kv;
      let valHtml = escapeHtml(rest);
      if (/^("(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')$/.test(rest.trim())) {
        valHtml = wrapTok("tok-str", rest);
      } else if (/^(true|false|null|yes|no|~)$/i.test(rest.trim())) {
        valHtml = wrapTok("tok-kw", rest);
      } else if (/^-?\d+(\.\d+)?$/.test(rest.trim())) {
        valHtml = wrapTok("tok-num", rest);
      }
      return escapeHtml(prefix) + wrapTok("tok-attr", key) + escapeHtml(sep) + valHtml;
    }).join("\n");
  } else {
    const usesHashComments = !["c", "cpp", "c++", "cc", "h", "hpp", "objc", "rust", "rs", "css", "scss", "less", "go", "java", "kotlin", "kt", "kts", "swift", "js", "javascript", "ts", "typescript", "jsx", "tsx", "sql"].includes(lang);
    const usesDashComments = lang === "sql" || lang === "lua" || lang === "haskell";
    const isCLikePreproc = lang === "c" || lang === "cpp" || lang === "c++" || lang === "cc" || lang === "h" || lang === "hpp" || lang === "objc";
    CODE_TOKEN_RE.lastIndex = 0;
    let last = 0;
    let m;
    while ((m = CODE_TOKEN_RE.exec(rawCode)) !== null) {
      if (m.index > last) html += escapeHtml(rawCode.slice(last, m.index));
      if (m[1] || m[2]) {
        html += wrapTok("tok-cmt", m[0]);
      } else if (m[3]) {
        if (usesHashComments) html += wrapTok("tok-cmt", m[3]);
        else if (isCLikePreproc) html += wrapTok("tok-meta", m[3]);
        else html += escapeHtml(m[3]);
      } else if (m[4]) {
        html += usesDashComments ? wrapTok("tok-cmt", m[4]) : escapeHtml(m[4]);
      } else if (m[5] || m[6]) {
        html += wrapTok("tok-str", m[0]);
      } else if (m[7]) {
        html += wrapTok("tok-meta", m[7]);
      } else if (m[8]) {
        html += wrapTok("tok-num", m[8]);
      } else if (m[9]) {
        const word = m[9];
        const callSuffix = m[10] || "";
        if (COMMON_CODE_KEYWORDS.has(word) || (lang === "sql" && COMMON_CODE_KEYWORDS.has(word.toLowerCase()))) {
          html += wrapTok("tok-kw", word) + escapeHtml(callSuffix);
        } else if (COMMON_CODE_TYPES.has(word) || (/^[A-Z][A-Za-z0-9_]*$/.test(word) && !callSuffix && word !== word.toUpperCase())) {
          html += wrapTok("tok-type", word) + escapeHtml(callSuffix);
        } else if (callSuffix) {
          html += wrapTok("tok-fn", word) + escapeHtml(callSuffix);
        } else {
          html += escapeHtml(m[0]);
        }
      } else {
        html += escapeHtml(m[0]);
      }
      last = CODE_TOKEN_RE.lastIndex;
    }
    if (last < rawCode.length) html += escapeHtml(rawCode.slice(last));
  }

  if (!skipCache) {
    if (CODE_HIGHLIGHT_CACHE.size >= MAX_CODE_HIGHLIGHT_CACHE) {
      const oldest = CODE_HIGHLIGHT_CACHE.keys().next().value;
      if (oldest !== undefined) CODE_HIGHLIGHT_CACHE.delete(oldest);
    }
    CODE_HIGHLIGHT_CACHE.set(cacheKey, { code: rawCode, html });
  }
  return html;
}

