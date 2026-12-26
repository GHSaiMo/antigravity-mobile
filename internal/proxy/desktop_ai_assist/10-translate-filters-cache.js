  const state = {
    loaded: false,
    status: null,
    engineSchemaVersion: 2,
    prefs: {
      titleTranslateEnabled: false,
      titleTranslateLang: "",
      stepPlanTranslateEnabled: false,
      focusTranslateEnabled: false,
      stepDetailTranslateEnabled: false,
      chapterTitleTranslateEnabled: false,
      swarmTranslateEnabled: false,
      voiceSummaryTranslateEnabled: false,
      nextPromptEnabled: false,
      postCompactRehydrateEnabled: false,
      engineMode: "",
      customBaseUrl: "",
      customModel: "",
      translateEngineMode: "",
      translateCustomBaseUrl: "",
      translateCustomModel: ""
    },
    resolvedLang: UI_LANG === "zh" ? "zh-Hans" : UI_LANG,
    providers: [],
    available: false,
    usingCustomEngine: false,
    hasCustomApiKey: false,
    maskedApiKey: "",
    savedKeySlots: {},
    providerProfiles: {},
    translateProviderProfiles: {},
    slotProfiles: {},
    modelName: "",
    translateAvailable: false,
    translateUsingCustomEngine: false,
    translateHasCustomApiKey: false,
    translateMaskedApiKey: "",
    translateModelName: "",
    engineTarget: "assist",
    translateSubtab: "settings",
    cache: new Map(), // key = normKind + "|" + lang + "|" + orig -> translated
    inFlight: new Set(),
    failedUntil: new Map(),
    inlineQueues: new Map(), // bucketKey = module|kind -> Map(orig -> Set(entry))
    blockQueues: new Map(),  // bucketKey = module|kind -> Map(origSerialized -> Set(blockEntry))
    inlineTimer: null,
    thoughtStates: new WeakMap(), // containerEl -> { origSig, showingTr, ... }
    thoughtPanels: new Set(),     // iterable Set of active thought panels for instant restore on toggle OFF
    textOrigMap: new WeakMap(),   // TextNode -> { orig, origRaw, tr, kind, hadTitle, prevTitle }
    translatedTextNodes: new Set(), // iterable Set of translated text nodes for instant restore on toggle OFF
    blockOrigMap: new WeakMap(),  // Element -> { origNodes, origSerialized, tr, kind, hadTitle, prevTitle, origPlainText, appliedTextContent }
    translatedBlocks: new Set(),  // iterable Set of placeholder-translated prose blocks
    userExpandedTriggers: new WeakSet(), // thinking triggers explicitly clicked by the user
    lastUserActivityAt: Date.now(),
    modalOpen: false,
    activeTab: "settings",
    logModuleFilter: "",
    logStatusFilter: "",
    remoteModels: []
  };

  function getActiveCascadeId() {
    const m = location.pathname.match(/\/c\/([0-9a-fA-F-]{8,64})/);
    return m ? m[1] : "";
  }

  function effectiveTargetLang() {
    const explicit = (state.prefs.titleTranslateLang || "").trim();
    if (explicit) return explicit;
    if (state.resolvedLang) return state.resolvedLang;
    if (UI_LANG === "zh") return "zh-Hans";
    return UI_LANG;
  }

  function isEnglishTarget(lang) {
    const l = String(lang || "").toLowerCase();
    return l === "en" || l.startsWith("en-");
  }

  const RE_GLUE_WORDS = /\b(?:the|and|for|with|from|into|that|this|when|while|after|before|should|would|could|have|has|had|been|being|are|was|were|will|check|verify|update|fix|build|test|read|write|create|delete|remove|add|run|running|waiting|completed|failed|analyzing|inspecting|searching|loading|fetching|generating|configuring|deploying|refactoring|implementing|comprehensive|summary|guide|report|plan)\b/i;
  const RE_SHELL_QUOTED = /"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'/g;
  const RE_SHELL_ENV = /^[A-Za-z_][A-Za-z0-9_]*=\S*$/;
  const RE_SHELL_FLAG = /(?:^|\s)--?[A-Za-z0-9][A-Za-z0-9_-]*(?:=\S*)?/;
  const RE_SHELL_CHAIN = /(?:\s\|\s|\s&&\s|\s\|\|\s|;\s|\s2>&1|\s>>?\s|\$\(|\$\{)/;
  const RE_SHELL_PATH_URL = /(?:^|\s)(?:\.\.?\/|~\/|\/[A-Za-z0-9_.\-/]+|[A-Za-z]:\\[^\s<>)"']+|https?:\/\/\S+|:[0-9]{2,5}\b)/;
  const RE_PS_PROMPT = /^(?:PS(?:\s+[A-Za-z]:\\[^>\s]*)?>|\$|%)\s+/;
  const RE_PS_CMDLET = /^(?:Get|Set|New|Remove|Add|Clear|Copy|Move|Rename|Select|Where|Sort|Group|Measure|Format|Out|ConvertTo|ConvertFrom|Import|Export|Invoke|Start|Stop|Restart|Test|Resolve|Join|Split|Write|Read|ForEach|Compare|Tee|Update|Enable|Disable|Register|Unregister|Wait|Watch|Show|Hide|Push|Pop|Enter|Exit|Expand|Compress|Send|Receive|Resume|Suspend|Find|Install|Uninstall|Save|Publish|Trace|Debug|Use)-[A-Z][A-Za-z0-9]+$/;
  const RE_PS_CMDLET_INLINE = /\b(?:Get|Set|New|Remove|Add|Clear|Copy|Move|Rename|Select|Where|Sort|Group|Measure|Format|Out|ConvertTo|ConvertFrom|Import|Export|Invoke|Start|Stop|Restart|Test|Resolve|Join|Split|Write|Read|ForEach|Compare|Tee|Update|Enable|Disable|Register|Unregister|Wait|Watch|Show|Hide|Push|Pop|Enter|Exit|Expand|Compress|Send|Receive|Resume|Suspend|Find|Install|Uninstall|Save|Publish|Trace|Debug|Use)-[A-Z][A-Za-z0-9]+\b/g;
  const RE_PS_VAR = /\$(?:_|[A-Za-z_][A-Za-z0-9_]*(?::[A-Za-z0-9_]+)?)\b/;
  const RE_PROSE_GLUE_TOKEN = /^(?:the|and|is|are|was|were|that|this|should|would|could|will|into|from|with|for|before|after|when|while|your|our|their|about|because|please|ensure|make|sure)$/;
  const WINDOWS_SHELL_CMDS = new Set([
    "powershell", "powershell.exe", "pwsh", "pwsh.exe", "cmd", "cmd.exe",
    "winget", "choco", "scoop", "wmic", "netsh", "reg", "reg.exe", "sc.exe",
    "tasklist", "taskkill", "findstr", "robocopy", "xcopy", "icacls", "takeown",
    "schtasks", "certutil", "wsl", "wsl.exe", "where.exe"
  ]);
  const UNAMBIGUOUS_SHELL_CMDS = new Set([
    "git", "gh", "curl", "wget", "npm", "npx", "pnpm", "yarn", "bun", "node", "deno",
    "gofmt", "golangci-lint", "cargo", "rustc", "rustup", "python", "python3", "pip", "pip3", "uv", "pytest", "poetry",
    "docker", "docker-compose", "podman", "kubectl", "helm", "terraform", "aws", "gcloud", "az",
    "brew", "apt", "apt-get", "yum", "dnf", "pacman", "systemctl", "launchctl", "journalctl",
    "ssh", "scp", "rsync", "sftp", "lsof", "netstat", "ss", "ps", "pgrep", "pkill", "killall",
    "rg", "grep", "egrep", "fgrep", "ag", "fd", "ls", "ll", "cd", "pwd", "cp", "mv", "rm",
    "mkdir", "rmdir", "chmod", "chown", "ln", "wc", "uniq", "tr", "sed", "awk", "xargs", "tee", "jq", "yq",
    "tar", "gzip", "gunzip", "unzip", "zip", "sh", "bash", "zsh", "fish", "sudo", "nohup",
    "cmake", "ninja", "bazel", "gradle", "mvn", "xcodebuild", "swift", "swiftc", "xcrun", "simctl", "adb", "fastlane",
    "sqlite3", "psql", "mysql", "redis-cli", "mongosh", "openssl", "ssh-keygen", "base64", "shasum", "sha256sum", "md5",
    "printf", "uname", "whoami", "whereis", "hostname", "ifconfig", "dig", "nslookup", "nc", "ncat", "socat", "httpie",
    "tsc", "eslint", "prettier", "vite", "webpack", "esbuild", "playwright", "vitest", "jest", "mocha", "cypress", "mgy"
  ]);
  const AMBIGUOUS_SHELL_CMDS = new Set([
    "go", "swarm", "make", "find", "open", "cat", "head", "tail", "sort", "cut", "diff", "kill", "time", "watch", "test",
    "set", "echo", "export", "source", "patch", "date", "touch", "less", "more", "read", "wait", "sleep", "which", "ping", "env"
  ]);
  const GO_SUBCMDS = new Set([
    "build", "test", "run", "mod", "get", "vet", "fmt", "install", "tool", "env", "version", "generate", "work", "clean", "doc", "list"
  ]);
  const SWARM_SUBCMDS = new Set([
    "status", "models", "add", "model", "kill", "title"
  ]);

  function looksLikeShellCommand(raw) {
    let s = String(raw || "").trim();
    if (!s || !/[ \t]/.test(s) || s.includes("\n\n") || /\[\[MGY_\d+\]\]/.test(s)) return false;
    s = s.replace(RE_PS_PROMPT, "").trim();
    if (!s) return false;
    const unquoted = s.replace(RE_SHELL_QUOTED, " ");
    const fields = unquoted.trim().split(/\s+/).filter(Boolean);
    if (fields.length < 2) return false;
    let glueCount = 0;
    let hasPsCmdlet = false;
    for (let i = 0; i < fields.length; i++) {
      const cleanTok = fields[i].replace(/^[.,;:!?()[\]{}|&]+|[.,;:!?()[\]{}|&]+$/g, "");
      if (RE_PS_CMDLET.test(cleanTok)) hasPsCmdlet = true;
      const tok = cleanTok.toLowerCase();
      if (RE_PROSE_GLUE_TOKEN.test(tok)) glueCount++;
    }
    const hasFlag = RE_SHELL_FLAG.test(unquoted);
    const hasChain = RE_SHELL_CHAIN.test(unquoted);
    const hasPath = RE_SHELL_PATH_URL.test(unquoted);
    const hasPsVar = RE_PS_VAR.test(unquoted);
    if ((unquoted.includes(". ") || (unquoted.trim().endsWith(".") && !hasChain && !hasFlag && !hasPsCmdlet)) && glueCount >= 2) {
      return false;
    }
    let idx = 0;
    let hadEnv = false;
    while (idx < fields.length && RE_SHELL_ENV.test(fields[idx])) {
      hadEnv = true;
      idx++;
    }
    if (idx >= fields.length) return hadEnv;
    const cmd = fields[idx];
    const cmdClean = cmd.replace(/^[(&|]+|[;,)]+$/g, "");
    const cmdLower = cmdClean.toLowerCase();
    if (cmdClean.startsWith("./") || cmdClean.startsWith("../") || cmdClean.startsWith("/") || cmdClean.startsWith("~/") || /^[A-Za-z]:\\/.test(cmdClean) || cmdClean.startsWith(".\\")) {
      return glueCount <= 1;
    }
    if (RE_PS_CMDLET.test(cmdClean)) {
      return glueCount <= 2 || hasFlag || hasChain || hasPsVar;
    }
    if (WINDOWS_SHELL_CMDS.has(cmdLower)) {
      if (glueCount >= 3 && !hasFlag && !hasChain && !hasPath && !hasPsCmdlet) return false;
      return true;
    }
    if (UNAMBIGUOUS_SHELL_CMDS.has(cmd)) {
      if (glueCount >= 3 && !hasFlag && !hasChain && !hasPath) return false;
      return true;
    }
    if (AMBIGUOUS_SHELL_CMDS.has(cmd)) {
      if (cmd === "go" && idx + 1 < fields.length && GO_SUBCMDS.has(fields[idx + 1]) && glueCount <= 1) return true;
      if (cmd === "swarm" && idx + 1 < fields.length && SWARM_SUBCMDS.has(fields[idx + 1]) && glueCount <= 1) return true;
      if ((hasFlag || hasChain || hasPath || hadEnv || hasPsCmdlet || (cmd === "export" && idx + 1 < fields.length && fields[idx + 1].includes("="))) && glueCount <= 1) {
        return true;
      }
      return false;
    }
    if (hasPsCmdlet && hasChain && glueCount <= 1) return true;
    if (hasChain && (hasFlag || hasPath || hadEnv || hasPsVar) && glueCount <= 1) return true;
    return false;
  }

  function stripNonProseTokens(raw) {
    return String(raw || "")
      .replace(/\[\[MGY_\d+\]\]/g, " ")
      .replace(/`[^`]*`/g, " ")
      .replace(/\]\((?:https?:|file:|\/)[^)\s]*\)/gi, "]")
      .replace(/\b(?:https?|file):\/\/[^\s<>)"']+/gi, " ")
      .replace(/(?:^|[\s(])(?:\/[\w.+\-]+){2,}/g, " ")
      .replace(/(?:^|[\s(])[A-Za-z]:\\[^\s<>)"']+/g, " ")
      .replace(RE_PS_CMDLET_INLINE, " ")
      .replace(/\$(?:_|[A-Za-z_][A-Za-z0-9_]*(?::[A-Za-z0-9_]+)?)\b/g, " ")
      .replace(/\b[\w.+\-]+\.(?:tsx?|jsx?|go|swift|py|rs|md|json|ya?ml|css|scss|html|sh|ps1|psm1|bat|cmd|exe|sql|proto|pb|xcstrings|toml|lock|mjs|cjs|vue|svelte|kt|java|c|cpp|h|hpp)\b/gi, " ")
      .replace(/\b(?:[a-z]+[A-Z]\w*|\w+_\w+)\b/g, " ")
      .trim();
  }

  function needsTranslation(raw, targetLang) {
    const t = String(raw || "").trim();
    if (!t || t.length < 4 || t.length > 2400) return false;
    if (isEnglishTarget(targetLang)) return false;
    if ((t.startsWith("{") && t.endsWith("}")) || (t.startsWith("[") && t.endsWith("]"))) return false;
    if (!t.includes(" ") && (t.startsWith("/") || t.includes("/Users/") || t.includes("C:\\") || /[._/:\\]/.test(t) || /^[a-z][a-z0-9_-]*$/.test(t))) return false;
    if (looksLikeShellCommand(t)) return false;

    const prose = stripNonProseTokens(t);
    if (!prose) return false;

    let han = 0, kana = 0, hangul = 0, cyrillic = 0, thai = 0, arabic = 0, hebrew = 0, latin = 0;
    for (let i = 0; i < prose.length; i++) {
      const c = prose.charCodeAt(i);
      if ((c >= 0x4e00 && c <= 0x9fff) || (c >= 0x3400 && c <= 0x4dbf)) han++;
      else if (c >= 0x3040 && c <= 0x30ff) kana++;
      else if ((c >= 0xac00 && c <= 0xd7a3) || (c >= 0x1100 && c <= 0x11ff) || (c >= 0x3130 && c <= 0x318f)) hangul++;
      else if (c >= 0x0400 && c <= 0x04ff) cyrillic++;
      else if (c >= 0x0e00 && c <= 0x0e7f) thai++;
      else if (c >= 0x0600 && c <= 0x06ff) arabic++;
      else if (c >= 0x0590 && c <= 0x05ff) hebrew++;
      else if ((c >= 65 && c <= 90) || (c >= 97 && c <= 122)) latin++;
    }
    const base = String(targetLang || "").toLowerCase().replace(/_/g, "-").split("-")[0];
    if (base === "zh") {
      if (kana >= 2 || hangul >= 2 || cyrillic >= 2 || thai >= 2 || arabic >= 2 || hebrew >= 2) return true;
      if (han > 0 && han * 3 >= (han + latin)) return false;
      if (han >= 2 && !RE_GLUE_WORDS.test(prose)) return false;
      return latin >= 4;
    }
    if (base === "ja") {
      if (hangul >= 2 || cyrillic >= 2 || thai >= 2 || arabic >= 2 || hebrew >= 2) return true;
      if (kana >= 2 && (kana + han) * 3 >= (kana + han + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (base === "ko") {
      if (kana >= 2 || cyrillic >= 2 || thai >= 2 || arabic >= 2 || hebrew >= 2) return true;
      if (hangul >= 2 && hangul * 3 >= (hangul + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (base === "ru" || base === "uk") {
      if (kana >= 2 || hangul >= 2 || thai >= 2 || arabic >= 2 || hebrew >= 2) return true;
      if (cyrillic >= 2 && cyrillic * 3 >= (cyrillic + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (base === "th") {
      if (kana >= 2 || hangul >= 2 || cyrillic >= 2 || arabic >= 2 || hebrew >= 2) return true;
      if (thai >= 2 && thai * 3 >= (thai + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (base === "ar") {
      if (kana >= 2 || hangul >= 2 || cyrillic >= 2 || thai >= 2 || hebrew >= 2) return true;
      if (arabic >= 2 && arabic * 3 >= (arabic + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (base === "he" || base === "iw") {
      if (kana >= 2 || hangul >= 2 || cyrillic >= 2 || thai >= 2 || arabic >= 2) return true;
      if (hebrew >= 2 && hebrew * 3 >= (hebrew + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    return latin >= 4 || han >= 2 || kana >= 2 || hangul >= 2 || cyrillic >= 2 || thai >= 2 || arabic >= 2 || hebrew >= 2;
  }

  function isInsideProtectedTag(node) {
    let el = node && node.nodeType === 1 ? node : (node ? node.parentElement : null);
    while (el) {
      const tag = el.tagName;
      if (tag === "PRE" || tag === "CODE" || tag === "TEXTAREA" || tag === "INPUT" || tag === "SCRIPT" || tag === "STYLE") {
        return true;
      }
      if (el.isContentEditable || el.getAttribute("data-mgy-ai-ui") === "1") return true;
      el = el.parentElement;
    }
    return false;
  }

  const MAX_CACHE_ENTRIES = 3000;
  const FAIL_BACKOFF_MS = 10 * 60 * 1000;
  const NETWORK_FAIL_BACKOFF_MS = 5 * 60 * 1000;
  const RATE_LIMIT_BACKOFF_MS = 35 * 1000;

  function pruneFailedUntil(now) {
    const tsNow = typeof now === "number" ? now : Date.now();
    for (const [fk, ts] of state.failedUntil.entries()) {
      if (ts <= tsNow) state.failedUntil.delete(fk);
    }
    while (state.failedUntil.size > 500) {
      const oldest = state.failedUntil.keys().next().value;
      if (oldest === undefined) break;
      state.failedUntil.delete(oldest);
    }
  }

  function recordFailedUntil(ck, ttlMs) {
    if (!ck) return;
    const now = Date.now();
    if (state.failedUntil.has(ck)) state.failedUntil.delete(ck);
    state.failedUntil.set(ck, now + ttlMs);
    if (state.failedUntil.size > 500) {
      pruneFailedUntil(now);
    }
  }

  function pruneDetachedDomTracking() {
    for (const node of Array.from(state.translatedTextNodes)) {
      if (!node || !node.isConnected) {
        state.translatedTextNodes.delete(node);
      }
    }
    for (const blk of Array.from(state.translatedBlocks)) {
      if (!blk || !blk.isConnected) {
        state.translatedBlocks.delete(blk);
      }
    }
    for (const panelEl of Array.from(state.thoughtPanels)) {
      if (!panelEl || !panelEl.isConnected) {
        const st = state.thoughtStates.get(panelEl);
        if (st) {
          if (st.sealedTimer) { clearTimeout(st.sealedTimer); st.sealedTimer = null; }
          if (st.tailTimer) { clearTimeout(st.tailTimer); st.tailTimer = null; }
        }
        state.thoughtPanels.delete(panelEl);
      }
    }
    if (state.failedUntil.size > 0) {
      pruneFailedUntil(Date.now());
    }
  }

  function setCache(key, val) {
    if (state.cache.has(key)) state.cache.delete(key);
    state.cache.set(key, val);
    while (state.cache.size > MAX_CACHE_ENTRIES) {
      const oldest = state.cache.keys().next().value;
      state.cache.delete(oldest);
    }
    if (state.failedUntil.size > 500) {
      pruneFailedUntil(Date.now());
    }
  }

  function normalizeCacheKind(kind) {
    const k = String(kind || "").toLowerCase().trim();
    if (!k || k === "detail" || k === "prose" || k === "manual_reply" || k === "tool_title" || k === "thought" || k === "artifact" || k === "focus" || k === "subagent" || k === "task" || k === "title" || k === "side_question_title") {
      return "text";
    }
    return k;
  }

  function getCacheKey(kind, lang, text) {
    return normalizeCacheKind(kind) + "|" + String(lang || "").toLowerCase() + "|" + text;
  }

  function isDomTranslationActive() {
    if (!state.loaded || IS_EN || !state.translateAvailable) return false;
    if (isEnglishTarget(effectiveTargetLang())) return false;
    return !!(state.prefs.stepDetailTranslateEnabled || state.prefs.focusTranslateEnabled || state.prefs.stepPlanTranslateEnabled || state.prefs.titleTranslateEnabled);
  }

  function isKindEnabled(kind) {
    if (!state.loaded || IS_EN || !state.translateAvailable || isEnglishTarget(effectiveTargetLang())) return false;
    const k = String(kind || "").toLowerCase().trim();
    if (k === "step_plan") return !!state.prefs.stepPlanTranslateEnabled;
    if (k === "focus") return !!(state.prefs.focusTranslateEnabled || state.prefs.stepDetailTranslateEnabled);
    if (k === "tool_title") return !!(state.prefs.stepDetailTranslateEnabled || state.prefs.focusTranslateEnabled);
    if (k === "thought" || k === "artifact") return !!state.prefs.stepDetailTranslateEnabled;
    if (k === "voice_summary") return !!state.prefs.voiceSummaryTranslateEnabled;
    if (k === "title" || k === "task") return !!(state.prefs.focusTranslateEnabled || state.prefs.stepPlanTranslateEnabled);
    if (k === "side_question_title") return !!(state.prefs.titleTranslateEnabled || state.prefs.focusTranslateEnabled || state.prefs.stepPlanTranslateEnabled);
    if (k === "subagent") {
      return !!(state.prefs.stepDetailTranslateEnabled || state.prefs.focusTranslateEnabled || state.prefs.stepPlanTranslateEnabled);
    }
    // Agent reply final prose is never auto-translated.
    return false;
  }

  function restoreDisabledTranslations(forceAll) {
    // 1. Restore plain inline text nodes whose translation category is now disabled
    for (const node of Array.from(state.translatedTextNodes)) {
      if (!node || !node.isConnected) {
        state.translatedTextNodes.delete(node);
        continue;
      }
      const rec = state.textOrigMap.get(node);
      if (!rec) {
        state.translatedTextNodes.delete(node);
        continue;
      }
      if (forceAll || !isKindEnabled(rec.kind)) {
        if (node.nodeValue === rec.tr) {
          node.nodeValue = rec.origRaw;
        }
        const parent = node.parentElement;
        if (parent && !rec.hadTitle && parent.title === rec.orig) {
          parent.removeAttribute("title");
        }
        state.textOrigMap.delete(node);
        state.translatedTextNodes.delete(node);
      }
    }

    // 2. Restore placeholder-serialized prose blocks losslessly to their exact original DOM childNodes
    for (const blk of Array.from(state.translatedBlocks)) {
      if (!blk || !blk.isConnected) {
        state.translatedBlocks.delete(blk);
        continue;
      }
      const rec = state.blockOrigMap.get(blk);
      if (!rec) {
        state.translatedBlocks.delete(blk);
        continue;
      }
      if (forceAll || !isKindEnabled(rec.kind)) {
        if (blk.textContent === rec.appliedTextContent && Array.isArray(rec.origNodes) && rec.origNodes.length) {
          const frag = document.createDocumentFragment();
          for (let i = 0; i < rec.origNodes.length; i++) {
            frag.appendChild(rec.origNodes[i]);
          }
          while (blk.firstChild) blk.removeChild(blk.firstChild);
          blk.appendChild(frag);
        }
        if (!rec.hadTitle && blk.title === rec.origPlainText) {
          blk.removeAttribute("title");
        } else if (rec.hadTitle) {
          blk.title = rec.prevTitle || "";
        }
        state.blockOrigMap.delete(blk);
        state.translatedBlocks.delete(blk);
      }
    }

    // 3. Restore expanded thought panels immediately when stepDetailTranslateEnabled turns off
    for (const panelEl of Array.from(state.thoughtPanels)) {
      if (!panelEl || !panelEl.isConnected) {
        state.thoughtPanels.delete(panelEl);
        continue;
      }
      const st = state.thoughtStates.get(panelEl);
      if (!st) {
        state.thoughtPanels.delete(panelEl);
        continue;
      }
      if (forceAll || !isKindEnabled("thought")) {
        if (st.sealedTimer) { clearTimeout(st.sealedTimer); st.sealedTimer = null; }
        if (st.tailTimer) { clearTimeout(st.tailTimer); st.tailTimer = null; }
        st.showingTr = false;
        for (let i = 0; i < panelEl.children.length; i++) {
          const ch = panelEl.children[i];
          if (ch && ch.getAttribute("data-mgy-ai-ui") !== "1") {
            ch.style.display = "";
          }
        }
        const trBody = panelEl.querySelector(':scope > [data-mgy-thought-body="1"]');
        if (trBody) {
          trBody.style.display = "none";
        }
      }
    }

    // 4. Prune pending queued batches for disabled kinds
    if (forceAll) {
      state.inlineQueues.clear();
      state.blockQueues.clear();
      if (state.inlineTimer) { clearTimeout(state.inlineTimer); state.inlineTimer = null; }
    } else {
      for (const bucketKey of Array.from(state.inlineQueues.keys())) {
        const k = bucketKey.split("|")[1];
        if (!isKindEnabled(k)) state.inlineQueues.delete(bucketKey);
      }
      for (const bucketKey of Array.from(state.blockQueues.keys())) {
        const k = bucketKey.split("|")[1];
        if (!isKindEnabled(k)) state.blockQueues.delete(bucketKey);
      }
    }
  }

  let syncTranslationObserver = () => {};

  async function loadPrefs() {
    try {
      const t0 = Date.now();
      const res = await fetch("/gateway/ai-assist/prefs", { credentials: "same-origin", headers: aiAssistHeaders });
      if (!res.ok) return;
      const dateHdr = res.headers.get("Date");
      if (dateHdr) {
        const srvMs = Date.parse(dateHdr);
        const now = Date.now();
        if (Number.isFinite(srvMs)) {
          const halfRtt = Math.min(2000, Math.max(0, (now - t0) / 2));
          const diff = (srvMs + halfRtt) - now;
          window.__MGY_CLOCK_OFFSET_MS__ = Math.abs(diff) > 1500 ? Math.round(diff) : 0;
        }
      }
      const data = await res.json();
      const prevLang = effectiveTargetLang();
      applyStatusPayload(data);
      state.loaded = true;
      updateFooterButtonDot();
      restoreDisabledTranslations(prevLang !== effectiveTargetLang());
      syncTranslationObserver();
      if (isDomTranslationActive()) {
        scheduleDomScan();
      }
      maybeKickTitleSync();
    } catch (_) {}
  }

  const aiAssistHeaders = { "X-MGY-AI-Assist-Capabilities": "translation-providers-v1,translation-providers-v2,translation-providers-v3" };

  function applyStatusPayload(data) {
    if (!data || typeof data !== "object") return;
    state.status = data;
    state.engineSchemaVersion = Number(data.engineSchemaVersion || 1);
    if (data.prefs && typeof data.prefs === "object") {
      state.prefs = Object.assign({}, state.prefs, {
        translateEngineMode: "", translateCustomBaseUrl: "", translateCustomModel: "", translationProtocol: "",
        dictationEngineMode: "", dictationBaseUrl: "", dictationModel: "", dictationLanguage: ""
      }, data.prefs);
    }
    state.resolvedLang = data.resolvedLang || state.resolvedLang;
    state.providers = Array.isArray(data.providers) ? data.providers : state.providers;
    state.dictationUsingCustomEngine = !!data.dictationUsingCustomEngine;
    state.dictationAvailable = data.dictationAvailable !== false;
    state.dictationHasCustomApiKey = !!data.dictationHasCustomApiKey;
    state.dictationMaskedApiKey = data.dictationMaskedApiKey || "";
    state.dictationDisplayName = data.dictationDisplayName || "";
    state.dictationPresets = Array.isArray(data.dictationPresets) ? data.dictationPresets : (state.dictationPresets || []);
    state.available = Boolean(data.available);
    state.usingCustomEngine = !!data.usingCustomEngine;
    state.hasCustomApiKey = !!data.hasCustomApiKey;
    state.maskedApiKey = data.maskedApiKey || "";
    state.savedKeySlots = (data.savedKeySlots && typeof data.savedKeySlots === "object") ? data.savedKeySlots : {};
    state.providerProfiles = (data.providerProfiles && typeof data.providerProfiles === "object") ? data.providerProfiles : {};
    state.translateProviderProfiles = (data.translateProviderProfiles && typeof data.translateProviderProfiles === "object") ? data.translateProviderProfiles : {};
    state.slotProfiles = (data.slotProfiles && typeof data.slotProfiles === "object") ? data.slotProfiles : {};
    state.modelName = data.modelName || data.modelId || "";
    const hasV2Tr = typeof data.translateAvailable === "boolean";
    state.translateAvailable = hasV2Tr ? !!data.translateAvailable : state.available;
    state.translateUsingCustomEngine = hasV2Tr ? !!data.translateUsingCustomEngine : state.usingCustomEngine;
    state.translateHasCustomApiKey = hasV2Tr ? !!data.translateHasCustomApiKey : state.hasCustomApiKey;
    state.translateMaskedApiKey = hasV2Tr ? (data.translateMaskedApiKey || "") : state.maskedApiKey;
    state.translateModelName = hasV2Tr ? (data.translateModelName || data.translateModelId || state.modelName) : state.modelName;
  }

  let lastTitleKickAt = 0;
  let lastSeenCascadeId = "";
  let newConvoKickTimers = [];

  function maybeKickTitleSync(force) {
    if (IS_EN || !state.translateAvailable || !state.prefs.titleTranslateEnabled) return;
    const now = Date.now();
    if (!force && now - lastTitleKickAt < 45000) return;
    lastTitleKickAt = now;
    // Desktop Web receives updates via gRPC-Web / StreamAgentStateUpdates instead of polling
    // GetAllCascadeTrajectories JSON; trigger the gateway RPC directly so gateway.title_auto
    // picks up newly created Desktop conversations promptly.
    fetch("/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", {
      method: "POST",
      credentials: "same-origin",
      headers: {
        "Content-Type": "application/json",
        "Connect-Protocol-Version": "1"
      },
      body: "{}"
    }).catch(() => {});
  }

  function checkCascadeNavigationForTitleSync() {
    const cid = getActiveCascadeId();
    if (!cid || cid === lastSeenCascadeId) return;
    lastSeenCascadeId = cid;
    pruneDetachedDomTracking();
    newConvoKickTimers.forEach((t) => clearTimeout(t));
    newConvoKickTimers = [];
    if (IS_EN || !state.translateAvailable || !state.prefs.titleTranslateEnabled) return;
    // Antigravity generates the initial English title a few seconds after the first message;
    // kick title sync shortly after entering a conversation so new titles translate promptly.
    newConvoKickTimers.push(setTimeout(() => maybeKickTitleSync(true), 4500));
    newConvoKickTimers.push(setTimeout(() => maybeKickTitleSync(true), 14000));
  }

  async function callTranslateAPI(sourceModule, kind, items, force, cascadeIdOverride) {
    const lang = effectiveTargetLang();
    if (!items || !items.length) return {};
    const payload = {
      client: "desktop",
      sourceModule: sourceModule,
      cascadeId: (cascadeIdOverride && String(cascadeIdOverride).trim()) || getActiveCascadeId(),
      targetLang: lang,
      force: !!force,
      items: items.map((it) => ({ id: it.id, kind: kind, text: it.text }))
    };
    const res = await fetch("/gateway/ai-assist/translate", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload)
    });
    if (!res.ok) {
      const err = new Error("HTTP " + res.status);
      err.status = res.status;
      throw err;
    }
    const data = await res.json();
    return (data && data.translations) ? data.translations : {};
  }

  function applyTranslatedTextNode(node, orig, tr, kind) {
    if (!node || !node.isConnected) return;
    if (kind && !isKindEnabled(kind)) return;
    const raw = node.nodeValue || "";
    const leading = raw.match(/^\s*/)[0] || "";
    const trailing = raw.match(/\s*$/)[0] || "";
    const finalVal = leading + tr + trailing;
    const prevRec = state.textOrigMap.get(node);
    const parent = node.parentElement;
    const hadTitle = prevRec ? prevRec.hadTitle : !!(parent && parent.hasAttribute("title"));
    const prevTitle = prevRec ? prevRec.prevTitle : (parent ? parent.title : "");
    const origRaw = prevRec ? prevRec.origRaw : raw;
    state.textOrigMap.set(node, {
      orig: orig,
      origRaw: origRaw,
      tr: finalVal,
      kind: kind || (prevRec && prevRec.kind) || "prose",
      hadTitle: hadTitle,
      prevTitle: prevTitle
    });
    state.translatedTextNodes.add(node);
    if (node.nodeValue !== finalVal) {
      node.nodeValue = finalVal;
    }
    if (parent && !hadTitle && !parent.title) {
      parent.title = orig;
    }
  }

  const BLOCK_CHILD_SELECTOR = "p, div, ul, ol, li, pre, blockquote, table, thead, tbody, tr, h1, h2, h3, h4, h5, h6, hr, section, article, form, button";
  const RE_PLACEHOLDER_TOKEN = /\[\[MGY_(\d+)\]\]/g;
  const RE_PLACEHOLDER_SPLIT = /(\[\[MGY_\d+\]\])/g;

  function applyTranslatedProseBlock(entry, tr) {
    const blk = entry && entry.blk;
    if (!blk || !blk.isConnected || !isKindEnabled(entry.kind)) return false;
    if (!entry.origNodes || !entry.origNodes.length) return false;
    // Ensure React has not already replaced children while request was in flight
    for (let i = 0; i < entry.origNodes.length; i++) {
      if (entry.origNodes[i].parentNode !== blk) return false;
    }
    const expectedCount = entry.inlineNodes.length;
    const seen = new Set();
    let totalMatches = 0;
    let m;
    RE_PLACEHOLDER_TOKEN.lastIndex = 0;
    while ((m = RE_PLACEHOLDER_TOKEN.exec(tr)) !== null) {
      const idx = Number(m[1]);
      if (!Number.isInteger(idx) || idx < 0 || idx >= expectedCount || seen.has(idx)) {
        return false;
      }
      seen.add(idx);
      totalMatches++;
    }
    if (totalMatches !== expectedCount) return false;

    const hadTitle = blk.hasAttribute("title");
    const prevTitle = blk.title || "";
    const origPlainText = (blk.textContent || "").trim();

    const frag = document.createDocumentFragment();
    if (entry.leading) frag.appendChild(document.createTextNode(entry.leading));
    const parts = tr.split(RE_PLACEHOLDER_SPLIT);
    for (let i = 0; i < parts.length; i++) {
      const part = parts[i];
      if (!part) continue;
      const pm = /^\[\[MGY_(\d+)\]\]$/.exec(part);
      if (pm) {
        const inlineNode = entry.inlineNodes[Number(pm[1])];
        if (inlineNode) frag.appendChild(inlineNode);
      } else {
        frag.appendChild(document.createTextNode(part));
      }
    }
    if (entry.trailing) frag.appendChild(document.createTextNode(entry.trailing));

    while (blk.firstChild) blk.removeChild(blk.firstChild);
    blk.appendChild(frag);
    if (!hadTitle && origPlainText) {
      blk.title = origPlainText;
    }
    state.blockOrigMap.set(blk, {
      origNodes: entry.origNodes,
      origSerialized: entry.origSerialized,
      tr: tr,
      kind: entry.kind,
      sourceModule: entry.sourceModule,
      hadTitle: hadTitle,
      prevTitle: prevTitle,
      origPlainText: origPlainText,
      appliedTextContent: blk.textContent
    });
    state.translatedBlocks.add(blk);
    return true;
  }

  function queueProseBlock(blk, sourceModule, kind) {
    if (!blk || !blk.isConnected || isInsideProtectedTag(blk)) return;
    if (!isKindEnabled(kind)) return;
    if (blk.classList && (blk.classList.contains("sr-only") || blk.getAttribute("aria-hidden") === "true")) return;

    const prevRec = state.blockOrigMap.get(blk);
    if (prevRec && blk.textContent === prevRec.appliedTextContent) {
      return; // Already showing our placeholder-rehydrated translation
    }

    // If block wraps nested block children (e.g. <li><p>...</p><ul>...</ul></li>):
    // skip <li> wrapping <p> (child <p> is scanned directly); otherwise only scan direct non-block text nodes.
    if (blk.querySelector && blk.querySelector(BLOCK_CHILD_SELECTOR)) {
      if (blk.tagName === "LI" && blk.querySelector("p")) return;
      for (let i = 0; i < blk.childNodes.length; i++) {
        const ch = blk.childNodes[i];
        if (ch.nodeType === 3 && ch.nodeValue && ch.nodeValue.trim()) {
          queueInlineTextNode(ch, sourceModule, kind);
        }
      }
      return;
    }

    const origNodes = Array.from(blk.childNodes);
    const inlineNodes = [];
    let serialized = "";
    let directText = "";
    for (let i = 0; i < origNodes.length; i++) {
      const ch = origNodes[i];
      if (ch.nodeType === 3) {
        const v = ch.nodeValue || "";
        serialized += v;
        directText += v;
      } else if (ch.nodeType === 1) {
        if (ch.getAttribute && ch.getAttribute("data-mgy-ai-ui") === "1") return;
        serialized += "[[MGY_" + inlineNodes.length + "]]";
        inlineNodes.push(ch);
      }
    }

    // Pure text block with no inline elements -> simple fast path
    if (inlineNodes.length === 0) {
      collectLeafTextNodes(blk).forEach((tn) => queueInlineTextNode(tn, sourceModule, kind));
      return;
    }

    const leading = serialized.match(/^\s*/)[0] || "";
    const trailing = serialized.match(/\s*$/)[0] || "";
    const serializedTrimmed = serialized.trim();
    const lang = effectiveTargetLang();

    // If there is no translatable prose outside inline nodes (e.g. <p><strong>Heading</strong></p>),
    // fall back to leaf text nodes (which still skips <code>/<kbd> via isInsideProtectedTag).
    if (!directText.trim() || !needsTranslation(serializedTrimmed, lang)) {
      collectLeafTextNodes(blk).forEach((tn) => queueInlineTextNode(tn, sourceModule, kind));
      return;
    }

    const entry = {
      blk: blk,
      origNodes: origNodes,
      inlineNodes: inlineNodes,
      origSerialized: serializedTrimmed,
      leading: leading,
      trailing: trailing,
      sourceModule: sourceModule,
      kind: kind
    };

    const ck = getCacheKey(kind, lang, serializedTrimmed);
    if (state.cache.has(ck)) {
      applyTranslatedProseBlock(entry, state.cache.get(ck));
      return;
    }
    const failUntil = state.failedUntil.get(ck) || 0;
    if (Date.now() < failUntil) return;

    const bucketKey = sourceModule + "|" + kind;
    let bucket = state.blockQueues.get(bucketKey);
    if (!bucket) {
      bucket = new Map();
      state.blockQueues.set(bucketKey, bucket);
    }
    let set = bucket.get(serializedTrimmed);
    if (!set) {
      set = new Set();
      bucket.set(serializedTrimmed, set);
    }
    set.add(entry);

    if (!state.inlineTimer) {
      state.inlineTimer = setTimeout(flushInlineQueues, 140);
    }
  }

