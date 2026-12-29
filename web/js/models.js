// 动态模型目录与常用模型（常用模型 1 / 常用模型 2 + 长按全模型二级选单）。
//
// 网关 GET /gateway/models 返回 language_server 当前可用的模型（含内部枚举）和建议默认模型；
// 设置页配置两个常用模型（均支持全部模型与全部思考强度），新会话首选常用模型 1；
// 单击模型胶囊在两个常用模型间快速切换；长按/右键列出全部模型（Gemini 蓝 / Claude 橙 / Orchestrator 钛灰）及二级思考强度（Low -> Medium -> High -> Extra，默认 Medium）。

const MODEL_FALLBACK = {
  gemini: "gemini-4-neon-high",
  claude: "claude-opus-4-6-thinking",
  orchestrator: "gemini-pro-orchestrator-neon"
};
const MODEL_ENUM_FALLBACK = {
  gemini: "MODEL_PLACEHOLDER_M532",
  claude: "MODEL_PLACEHOLDER_M26",
  orchestrator: "MODEL_PLACEHOLDER_M537"
};
const MODEL_CATALOG_KEY = "agy_model_catalog";
const MODEL_DEFAULT_KEY = (provider) => `agy_default_${provider}_model`;
const FAVORITE_MODEL_KEY = (slot) => `agy_favorite_model_${slot}`;
const IGNORED_PICKER_TAGS = new Set(["new", "fast", "notice", "提示"]);
const CLAUDE_ENUM_TOKENS = ["m26", "m35", "m400", "m401", "m402", "m403", "m404", "m405"];
const ORCHESTRATOR_ENUM_TOKENS = ["m537", "m667", "m681"];
const MODEL_FALLBACK_ORDER = [
  "gemini-4-neon-low", "gemini-4-neon-medium", "gemini-4-neon-high", "gemini-4-neon-xhigh",
  "gemini-helium-low", "gemini-helium-medium", "gemini-helium-high", "gemini-helium-xhigh",
  "gemini-4-carbon-low", "gemini-4-carbon-medium", "gemini-4-carbon-high",
  "gemini-4-argon-low", "gemini-4-argon-medium", "gemini-4-argon-high",
  "gemini-4-hydrogen-low", "gemini-4-hydrogen-medium", "gemini-4-hydrogen-high", "gemini-4-hydrogen-xhigh",
  "gemini-3.8-flash-low", "gemini-3.8-flash-medium", "gemini-3.8-flash-high",
  "claude-opus-5-5-low", "claude-opus-5-5-medium", "claude-opus-5-5-high",
  "claude-sonnet-5-5-low", "claude-sonnet-5-5-medium", "claude-sonnet-5-5-high",
  "claude-opus-4-6-thinking", "claude-sonnet-4-6",
  "gemini-pro-orchestrator-neon", "gemini-pro-orchestrator", "gemini-pro-orchestrator-argon"
];
const MODEL_STATIC_NAMES = {
  "gemini-4-neon-xhigh": "Gemini 4 Neon (XHigh)",
  "gemini-4-neon-high": "Gemini 4 Neon (High)",
  "gemini-4-neon-medium": "Gemini 4 Neon (Medium)",
  "gemini-4-neon-low": "Gemini 4 Neon (Low)",
  "gemini-4-neon": "Gemini 4 Neon",
  "gemini-helium-xhigh": "Gemini Helium (XHigh)",
  "gemini-helium-high": "Gemini Helium (High)",
  "gemini-helium-medium": "Gemini Helium (Medium)",
  "gemini-helium-low": "Gemini Helium (Low)",
  "gemini-helium": "Gemini Helium",
  "gemini-4-hydrogen-xhigh": "Gemini 4 Hydrogen (XHigh)",
  "gemini-4-hydrogen-high": "Gemini 4 Hydrogen (High)",
  "gemini-4-hydrogen-medium": "Gemini 4 Hydrogen (Medium)",
  "gemini-4-hydrogen-low": "Gemini 4 Hydrogen (Low)",
  "gemini-4-carbon-high": "Gemini 4 Carbon (High)",
  "gemini-4-carbon-medium": "Gemini 4 Carbon (Medium)",
  "gemini-4-carbon-low": "Gemini 4 Carbon (Low)",
  "gemini-4-carbon": "Gemini 4 Carbon",
  "gemini-4-argon-high": "Gemini 4 Argon (High)",
  "gemini-4-argon-medium": "Gemini 4 Argon (Medium)",
  "gemini-4-argon-low": "Gemini 4 Argon (Low)",
  "gemini-3.8-flash-high": "Gemini 3.8 Flash (High)",
  "gemini-3.8-flash-medium": "Gemini 3.8 Flash (Medium)",
  "gemini-3.8-flash-low": "Gemini 3.8 Flash (Low)",
  "gemini-3.1-pro-high": "Gemini 3.1 Pro (High)",
  "gemini-3.1-pro-low": "Gemini 3.1 Pro (Low)",
  "claude-opus-5-5-high": "Claude Opus 5.5 (High)",
  "claude-opus-5-5-medium": "Claude Opus 5.5 (Medium)",
  "claude-opus-5-5-low": "Claude Opus 5.5 (Low)",
  "claude-sonnet-5-5-high": "Claude Sonnet 5.5 (High)",
  "claude-sonnet-5-5-medium": "Claude Sonnet 5.5 (Medium)",
  "claude-sonnet-5-5-low": "Claude Sonnet 5.5 (Low)",
  "claude-opus-4-6-thinking": "Claude Opus 4.6 (Thinking)",
  "claude-sonnet-4-6": "Claude Sonnet 4.6 (Thinking)",
  "gemini-pro-orchestrator-neon": "Orchestrator (Neon)",
  "orchestrator-neon": "Orchestrator (Neon)",
  "gemini-pro-orchestrator": "Orchestrator (Carbon)",
  "gemini-pro-coordinator": "Orchestrator",
  "gemini-pro-orchestrator-argon": "Orchestrator (Argon)",
  "gemini-pro-orchestrator-helium": "Orchestrator (Helium)",
  "orchestrator-carbon": "Orchestrator (Carbon)",
  "orchestrator-argon": "Orchestrator (Argon)",
  "orchestrator-helium": "Orchestrator (Helium)",
  "gemini-flash-worker-agy": "Gemini 4 Hydrogen (Orchestrator)",
  "gpt-oss-120b-medium": "GPT-OSS 120B (Medium)",
};

let modelCatalog = {
  models: [],
  defaults: {},
  live: false,
  orchestratorExecutorModel: "",
  orchestratorExecutorOptions: []
};
let modelPrefsMutationGen = 0;
let lastWebModelCatalogSyncAt = 0;

function isClaudeModel(id) {
  const lower = String(id || "").toLowerCase();
  if (lower.includes("claude")) return true;
  return CLAUDE_ENUM_TOKENS.some((tok) => lower.includes(tok));
}

function modelProviderKind(id) {
  const lower = String(id || "").trim().toLowerCase();
  if (isClaudeModel(lower)) return "claude";
  if (lower === "gemini-pro-coordinator" || lower.includes("orch") || ORCHESTRATOR_ENUM_TOKENS.some((tok) => lower.includes(tok))) return "orchestrator";
  if (lower.includes("gpt")) return "other";
  return "gemini";
}

// 输入框上方胶囊的厂商名
function modelProviderLabel(id) {
  switch (modelProviderKind(id)) {
    case "claude": return "Claude";
    case "orchestrator": return "Orchestrator";
    case "other": return "GPT";
    default: return "Gemini";
  }
}

function normalizeDisplayName(raw) {
  return String(raw || "")
    .trim()
    .replace(/(\(|[\s,\-·/|:]\s*)(xhigh|extra(?:[\s\-]+high)?)\)/gi, "$1XHigh)");
}

const EFFORT_RANK_NONE = 0;
const EFFORT_RANK_MINIMAL = 1;
const EFFORT_RANK_LOW = 2;
const EFFORT_RANK_MEDIUM = 3;
const EFFORT_RANK_HIGH = 4;
const EFFORT_RANK_XHIGH = 5;
const EFFORT_RANK_MAX = 6;
const EFFORT_RANK_ULTRA = 7;
const EFFORT_DISPLAY_LABELS = ["None", "Minimal", "Low", "Medium", "High", "XHigh", "Max", "Ultra"];
const EFFORT_SHORT_LABELS = ["None", "Min", "Low", "Med", "High", "XHigh", "Max", "Ultra"];

function parsePureEffortRank(raw) {
  const s = String(raw || "").trim().toLowerCase();
  if (s === "ultra") return EFFORT_RANK_ULTRA;
  if (s === "max") return EFFORT_RANK_MAX;
  if (s === "xhigh" || s === "extra" || s === "extra high" || s === "extra-high") return EFFORT_RANK_XHIGH;
  if (s === "high") return EFFORT_RANK_HIGH;
  if (s === "medium" || s === "med") return EFFORT_RANK_MEDIUM;
  if (s === "low") return EFFORT_RANK_LOW;
  if (s === "minimal" || s === "min") return EFFORT_RANK_MINIMAL;
  if (s === "none") return EFFORT_RANK_NONE;
  return -1;
}

function extractTrailingEffort(raw) {
  const trimmed = String(raw || "").trim();
  if (!trimmed) return null;
  const pure = parsePureEffortRank(trimmed);
  if (pure >= 0) return { base: "", rank: pure };
  const m = trimmed.match(/^(.*?)[\s,\-·/|:–—]+(extra[\s\-]+high|xhigh|extra|ultra|max|medium|med|high|low|minimal|min|none)$/i);
  if (!m) return null;
  const rank = parsePureEffortRank(m[2]);
  if (rank < 0) return null;
  return { base: m[1].trim(), rank };
}

function cleanOrchestratorModelPart(raw) {
  let s = String(raw || "").trim().replace(/^[\s\-·,/:|–—()]+|[\s\-·,/:|–—()]+$/g, "");
  const lower = s.toLowerCase();
  if (lower.startsWith("gemini 4 ")) s = s.slice("gemini 4 ".length);
  else if (lower.startsWith("gemini ")) s = s.slice("gemini ".length);
  else if (lower.startsWith("claude ")) s = s.slice("claude ".length);
  return s.replace(/^[\s\-·,/:|–—()]+|[\s\-·,/:|–—()]+$/g, "");
}

function parseOrchestratorName(fullName, id = "") {
  const normalized = normalizeDisplayName(fullName);
  const stripOrch = (text) => {
    let s = String(text || "").trim();
    if (/^orchestrator\b/i.test(s)) s = s.slice("orchestrator".length).trim();
    if (/\(orchestrator\)$/i.test(s)) s = s.slice(0, -"(orchestrator)".length).trim();
    else if (/\borchestrator$/i.test(s)) s = s.slice(0, -"orchestrator".length).trim();
    return cleanOrchestratorModelPart(s);
  };
  if (!normalized) {
    return { modelName: "", effortRank: parseEffortRank(id) };
  }
  const m = normalized.match(/^(.+?)\s*\(([^()]+)\)$/);
  if (m) {
    const prefix = m[1].trim();
    const inside = m[2].trim();
    const pureEffort = parsePureEffortRank(inside);
    if (pureEffort >= 0) {
      const pm = prefix.match(/^(.+?)\s*\(([^()]+)\)$/);
      if (pm) {
        const pBefore = pm[1].trim();
        const pInner = pm[2].trim();
        if (/^orchestrator\b/i.test(pBefore)) {
          return { modelName: cleanOrchestratorModelPart(pInner), effortRank: pureEffort };
        }
        if (/^orchestrator$/i.test(pInner)) {
          return { modelName: cleanOrchestratorModelPart(pBefore), effortRank: pureEffort };
        }
      }
      return { modelName: stripOrch(prefix), effortRank: pureEffort };
    }
    const split = extractTrailingEffort(inside);
    if (split) {
      if (/^orchestrator\b/i.test(prefix)) {
        return { modelName: cleanOrchestratorModelPart(split.base), effortRank: split.rank };
      }
      if (/^orchestrator$/i.test(split.base)) {
        return { modelName: cleanOrchestratorModelPart(prefix), effortRank: split.rank };
      }
      return { modelName: cleanOrchestratorModelPart(split.base), effortRank: split.rank };
    }
    const idRank = parseEffortRank(id);
    if (/^orchestrator\b/i.test(prefix)) {
      return { modelName: cleanOrchestratorModelPart(inside), effortRank: idRank };
    }
    if (/^orchestrator$/i.test(inside)) {
      return { modelName: cleanOrchestratorModelPart(prefix), effortRank: idRank };
    }
    return { modelName: stripOrch(normalized), effortRank: idRank };
  }
  const split = extractTrailingEffort(normalized);
  if (split) {
    return { modelName: stripOrch(split.base), effortRank: split.rank };
  }
  return { modelName: stripOrch(normalized), effortRank: parseEffortRank(id) };
}

function formatOrchestratorSlidePickerTitle(rawTitle) {
  const { modelName } = parseOrchestratorName(rawTitle);
  return modelName ? `Orch ${modelName}` : "Orch";
}

function formatModelIDAsDisplayName(id) {
  const trimmed = String(id || "").trim();
  if (!trimmed) return "";
  const staticHit = MODEL_STATIC_NAMES[trimmed.toLowerCase()];
  if (staticHit) return staticHit;
  const tokens = trimmed.split("-").filter(Boolean);
  if (!tokens.length) return trimmed;
  let qualifier = null;
  if (tokens.length >= 2 && tokens[tokens.length - 2].toLowerCase() === "extra" && tokens[tokens.length - 1].toLowerCase() === "high") {
    tokens.pop();
    tokens.pop();
    qualifier = "XHigh";
  } else {
    const qualifiers = new Set(["ultra", "max", "xhigh", "extra", "high", "medium", "low", "minimal", "none", "thinking"]);
    if (tokens.length > 1 && qualifiers.has(tokens[tokens.length - 1].toLowerCase())) {
      const q = tokens.pop().toLowerCase();
      qualifier = (q === "xhigh" || q === "extra") ? "XHigh" : (q.charAt(0).toUpperCase() + q.slice(1));
    }
  }
  const lowerTokens = tokens.map((t) => t.toLowerCase());
  const isGeminiProOrch = lowerTokens.length >= 3 && lowerTokens[0] === "gemini" && lowerTokens[1] === "pro" && lowerTokens[2] === "orchestrator";
  if (isGeminiProOrch || lowerTokens[0] === "orchestrator") {
    const rest = isGeminiProOrch ? tokens.slice(3) : tokens.slice(1);
    const modelName = rest.length
      ? rest.map((tok) => (/^[a-z]/i.test(tok) ? tok.charAt(0).toUpperCase() + tok.slice(1) : tok)).join(" ")
      : (isGeminiProOrch ? "Carbon" : "");
    const base = modelName ? `Orchestrator (${modelName})` : "Orchestrator";
    return qualifier ? `${base} (${qualifier})` : base;
  }
  const parts = [];
  for (const tok of tokens) {
    if (/^\d+$/.test(tok) && parts.length && /^[\d.]+$/.test(parts[parts.length - 1])) {
      parts[parts.length - 1] += `.${tok}`;
    } else if (/^(gpt|oss)$/i.test(tok)) {
      parts.push(tok.toUpperCase());
    } else if (/^[a-z]/i.test(tok)) {
      parts.push(tok.charAt(0).toUpperCase() + tok.slice(1));
    } else {
      parts.push(tok);
    }
  }
  const base = parts.join(" ");
  return qualifier ? `${base} (${qualifier})` : base;
}

function formatPickerLabel(name, tag) {
  const cleanName = normalizeDisplayName(name);
  const cleanTag = String(tag || "").trim();
  if (cleanTag && !IGNORED_PICKER_TAGS.has(cleanTag.toLowerCase())) {
    return `${cleanName} · ${cleanTag}`;
  }
  return cleanName;
}

function modelDisplayName(id) {
  const m = modelCatalog.models.find((x) => x.id === id);
  return (m && m.name) ? normalizeDisplayName(m.name) : formatModelIDAsDisplayName(id);
}

function formatFullNameToCompact(full) {
  const trimmed = normalizeDisplayName(full);
  if (!trimmed) return "";
  if (/^orchestrator\b/i.test(trimmed)) {
    const { modelName, effortRank } = parseOrchestratorName(trimmed);
    const base = modelName ? `Orch ${modelName}` : "Orch";
    if (effortRank >= 0 && EFFORT_SHORT_LABELS[effortRank]) {
      return `${base} · ${EFFORT_SHORT_LABELS[effortRank]}`;
    }
    return base;
  }
  const match = trimmed.match(/^(.+?)\s*\(([^)]+)\)$/);
  if (match) {
    let base = match[1].trim();
    let variant = match[2].trim();
    const bl = base.toLowerCase();
    if (bl.startsWith("gemini 4 ")) base = base.slice("gemini 4 ".length);
    else if (bl.startsWith("gemini ")) base = base.slice("gemini ".length);
    else if (bl.startsWith("claude ")) base = base.slice("claude ".length);
    else if (bl.startsWith("orchestrator")) base = "Orch";
    const vl = variant.toLowerCase();
    if (vl === "medium") variant = "Med";
    else if (vl === "minimal" || vl === "min") variant = "Min";
    else if (vl === "none") variant = "None";
    else if (vl === "thinking") variant = "Think";
    else if (vl === "xhigh" || vl === "extra" || vl === "extra high" || vl === "extra-high") variant = "XHigh";
    else if (vl === "max") variant = "Max";
    else if (vl === "ultra") variant = "Ultra";
    return `${base} · ${variant}`;
  }
  let base = trimmed;
  const bl = base.toLowerCase();
  if (bl.startsWith("gemini 4 ")) base = base.slice("gemini 4 ".length);
  else if (bl.startsWith("gemini ")) base = base.slice("gemini ".length);
  else if (bl.startsWith("claude ")) base = base.slice("claude ".length);
  else if (bl.startsWith("orchestrator")) base = "Orch";
  return base;
}

function compactModelDisplayName(id) {
  return formatFullNameToCompact(modelDisplayName(id));
}

function providerSortRank(p) {
  switch (String(p || "").toLowerCase()) {
    case "gemini": return 0;
    case "claude": return 1;
    case "orchestrator": return 2;
    default: return 3;
  }
}

function isExcludedPickerModelId(id) {
  const lower = String(id || "").trim().toLowerCase();
  return lower.includes("gpt-oss") || lower.endsWith("-disabled");
}

function rawProviderSortedModelOptions() {
  const filtered = (modelCatalog.models || []).filter((m) => !isExcludedPickerModelId(m.id));
  const raw = filtered.length > 0
    ? filtered
    : MODEL_FALLBACK_ORDER.map((id) => ({ id, name: MODEL_STATIC_NAMES[id], provider: modelProviderKind(id) }));
  return raw.map((opt, index) => ({ opt, index })).sort((a, b) => {
    const ka = modelProviderKind(a.opt.id);
    const kb = modelProviderKind(b.opt.id);
    const pa = (ka === "orchestrator" || !a.opt.provider) ? ka : a.opt.provider.toLowerCase();
    const pb = (kb === "orchestrator" || !b.opt.provider) ? kb : b.opt.provider.toLowerCase();
    const ra = providerSortRank(pa);
    const rb = providerSortRank(pb);
    if (ra !== rb) return ra - rb;
    return a.index - b.index;
  }).map((x) => x.opt);
}

// 与长按模型胶囊上滑菜单严格对齐的扁平列表：
// 厂商顺序 Gemini -> Claude -> Orchestrator -> Other，家族顺序一致，同家族内按 Low -> Medium -> High -> XHigh 排列。
function allSortedModelOptions() {
  const raw = rawProviderSortedModelOptions();
  const byId = new Map();
  for (const opt of raw) {
    if (!byId.has(opt.id)) byId.set(opt.id, opt);
  }
  const families = buildModelFamilies();
  const ordered = [];
  const seen = new Set();
  for (const fam of families) {
    for (const v of (fam.variantsTopToBottom || fam.variants || [])) {
      if (seen.has(v.id)) continue;
      seen.add(v.id);
      const opt = byId.get(v.id);
      if (opt) ordered.push(opt);
    }
  }
  for (const opt of raw) {
    if (seen.has(opt.id)) continue;
    seen.add(opt.id);
    ordered.push(opt);
  }
  return ordered;
}

function btwLightweightModelRank(idLower, nameLower) {
  const s = `${idLower} ${nameLower}`;
  const isLow = idLower.endsWith("-low") || idLower.endsWith("-minimal") || idLower.endsWith("-none")
    || nameLower.includes("(low)") || nameLower.includes("(minimal)") || nameLower.includes("(none)");
  const isMedium = idLower.endsWith("-medium") || nameLower.includes("(medium)");
  const isHigh = idLower.endsWith("-high") || idLower.endsWith("-xhigh")
    || idLower.endsWith("-max") || idLower.endsWith("-ultra")
    || nameLower.includes("(high)") || nameLower.includes("(extra")
    || nameLower.includes("(max)") || nameLower.includes("(ultra)");
  const isFlash = s.includes("flash");
  const isCarbon = s.includes("carbon");
  const isHelium = s.includes("helium");
  const isNeon = s.includes("neon");
  const isSonnet = s.includes("sonnet");
  const isOpus = s.includes("opus");
  const isHydrogen = s.includes("hydrogen");

  if (s.includes("flash-lite") || s.includes("haiku") || (isFlash && isLow) || (isCarbon && isLow) || (isHelium && isLow)) {
    return 0;
  }
  if ((isFlash && !isHigh) || (isNeon && isLow) || (isSonnet && isLow)) {
    return 1;
  }
  if ((isCarbon && isMedium) || (isHelium && isMedium) || isFlash || (isLow && !isOpus && !isHydrogen)) {
    return 2;
  }
  if ((isNeon && isMedium) || (isSonnet && isMedium) || (isOpus && isLow) || (isHydrogen && isLow)) {
    return 3;
  }
  return 99;
}

function btwBaseModelFamilyKey(opt) {
  const full = String(modelDisplayName(opt.id) || opt.name || opt.id).trim();
  const openParen = full.lastIndexOf("(");
  if (openParen > 0 && full.endsWith(")")) {
    return full.slice(0, openParen).trim().toLowerCase();
  }
  return String(opt.id || "")
    .trim()
    .toLowerCase()
    .replace(/-(ultra|max|xhigh|extra-high|high|medium|low|minimal|none)$/, "");
}

function btwQuickLightModelOptions(excludingModelId, limit = 3) {
  if (limit <= 0) return [];
  const sorted = allSortedModelOptions();
  const activeKey = String(excludingModelId || "").trim().toLowerCase();
  const scored = [];
  sorted.forEach((opt, idx) => {
    const idLower = String(opt?.id || "").trim().toLowerCase();
    if (!idLower || idLower === activeKey) return;
    if (modelProviderKind(opt.id) === "orchestrator"
      || String(opt.provider || "").toLowerCase() === "orchestrator"
      || idLower.includes("orchestrator")
      || idLower.includes("coordinator")) {
      return;
    }
    const rank = btwLightweightModelRank(idLower, String(opt.name || "").toLowerCase());
    if (rank < 99) scored.push({ rank, idx, opt });
  });
  scored.sort((a, b) => (a.rank !== b.rank ? a.rank - b.rank : a.idx - b.idx));

  const out = [];
  const seenFamilies = new Set();
  for (const item of scored) {
    const famKey = btwBaseModelFamilyKey(item.opt);
    if (seenFamilies.has(famKey)) continue;
    seenFamilies.add(famKey);
    out.push(item.opt);
    if (out.length >= limit) break;
  }
  return out;
}

function parseEffortRank(labelOrId) {
  const pure = parsePureEffortRank(labelOrId);
  if (pure >= 0) return pure;
  const s = String(labelOrId || "").trim().toLowerCase();
  if (s.endsWith("-ultra")) return EFFORT_RANK_ULTRA;
  if (s.endsWith("-max")) return EFFORT_RANK_MAX;
  if (s.endsWith("-xhigh") || s.endsWith("-extra-high") || s.endsWith("-extra")) return EFFORT_RANK_XHIGH;
  if (s.endsWith("-high")) return EFFORT_RANK_HIGH;
  if (s.endsWith("-medium")) return EFFORT_RANK_MEDIUM;
  if (s.endsWith("-low")) return EFFORT_RANK_LOW;
  if (s.endsWith("-minimal")) return EFFORT_RANK_MINIMAL;
  if (s.endsWith("-none")) return EFFORT_RANK_NONE;
  return -1;
}

function effortDisplayLabel(label, id) {
  const r = parseEffortRank(label) >= 0 ? parseEffortRank(label) : parseEffortRank(id);
  return EFFORT_DISPLAY_LABELS[r] || label;
}

function modelEffortRank(id) {
  const direct = parseEffortRank(id);
  if (direct >= 0) return direct;
  const full = modelDisplayName(id);
  const m = full.match(/\(([^()]+)\)$/);
  if (m) {
    const pure = parsePureEffortRank(m[1]);
    if (pure >= 0) return pure;
    const split = extractTrailingEffort(m[1]);
    if (split) return split.rank;
  }
  return -1;
}

function buildModelFamilies() {
  const opts = rawProviderSortedModelOptions();
  const map = new Map();
  const order = [];
  for (const opt of opts) {
    const fullName = opt.name ? normalizeDisplayName(opt.name) : modelDisplayName(opt.id);
    const kind = modelProviderKind(opt.id);
    const optProv = String(opt.provider || "").toLowerCase();
    const prov = (kind === "orchestrator" || optProv === "orchestrator" || /^orchestrator\b/i.test(fullName))
      ? "orchestrator"
      : (optProv || kind);

    let familyName = fullName;
    let variantLabel = "默认";
    if (prov === "orchestrator") {
      const { modelName, effortRank } = parseOrchestratorName(fullName, opt.id);
      familyName = modelName ? `Orchestrator (${modelName})` : "Orchestrator";
      if (effortRank >= 0 && EFFORT_DISPLAY_LABELS[effortRank]) {
        variantLabel = EFFORT_DISPLAY_LABELS[effortRank];
      }
    } else {
      const m = fullName.match(/^(.+?)\s*\(([^)]+)\)$/);
      if (m) {
        familyName = m[1].trim();
        variantLabel = m[2].trim();
      }
    }
    const variant = { id: opt.id, label: variantLabel, rawName: fullName, tag: opt.tag || null, quotaPool: opt.quotaPool || null };
    if (!map.has(familyName)) {
      order.push(familyName);
      map.set(familyName, { id: familyName, name: familyName, provider: prov, variants: [variant] });
    } else {
      map.get(familyName).variants.push(variant);
    }
  }
  const families = order.map((k) => {
    const fam = map.get(k);
    const variantRank = (v) => (parseEffortRank(v.label) >= 0 ? parseEffortRank(v.label) : parseEffortRank(v.id));
    const recognizedEffortCount = fam.variants.filter((v) => variantRank(v) >= 0).length;
    const hasEffort = fam.variants.length > 1 && recognizedEffortCount >= 2;
    const hasAnyEffort = fam.variants.length > 1 && recognizedEffortCount > 0;
    const ordered = hasAnyEffort
      ? [...fam.variants].sort((a, b) => {
          const ra = variantRank(a) >= 0 ? variantRank(a) : Number.MAX_SAFE_INTEGER;
          const rb = variantRank(b) >= 0 ? variantRank(b) : Number.MAX_SAFE_INTEGER;
          return ra - rb; // None -> Minimal -> Low -> Medium -> High -> XHigh -> Max -> Ultra
        })
      : fam.variants;
    const medIdx = ordered.findIndex((v) => variantRank(v) === EFFORT_RANK_MEDIUM);
    const highIdx = ordered.findIndex((v) => variantRank(v) === EFFORT_RANK_HIGH);
    const extraIdx = ordered.findIndex((v) => variantRank(v) === EFFORT_RANK_XHIGH);
    const maxIdx = ordered.findIndex((v) => variantRank(v) === EFFORT_RANK_MAX);
    const ultraIdx = ordered.findIndex((v) => variantRank(v) === EFFORT_RANK_ULTRA);
    const defaultIdx = fam.provider === "orchestrator"
      ? (highIdx >= 0 ? highIdx : (medIdx >= 0 ? medIdx : (extraIdx >= 0 ? extraIdx : (maxIdx >= 0 ? maxIdx : (ultraIdx >= 0 ? ultraIdx : 0)))))
      : (medIdx >= 0 ? medIdx : (highIdx >= 0 ? highIdx : 0));
    return {
      ...fam,
      hasEffortVariants: hasEffort,
      hasAnyEffortVariants: hasAnyEffort,
      variantsTopToBottom: ordered,
      defaultVariantIndex: defaultIdx
    };
  });
  return families.map((f, idx) => ({ f, idx })).sort((a, b) => {
    const r = providerSortRank(a.f.provider) - providerSortRank(b.f.provider);
    return r !== 0 ? r : a.idx - b.idx;
  }).map((x) => x.f);
}

// 常用模型读写（自动从旧版 default_gemini / default_claude 迁移）
function getFavoriteModel(slot) {
  let saved = "";
  try {
    saved = localStorage.getItem(FAVORITE_MODEL_KEY(slot)) || "";
    if (!saved) {
      const legacyKey = slot === 1 ? MODEL_DEFAULT_KEY("gemini") : MODEL_DEFAULT_KEY("claude");
      saved = localStorage.getItem(legacyKey) || "";
    }
  } catch (_) {}
  const fallback = slot === 1 ? MODEL_FALLBACK.gemini : MODEL_FALLBACK.claude;
  const resolved = saved || fallback;
  return validatedFavoriteModel(resolved, fallback, slot === 2 ? getFavoriteModelSafeRaw(1) : null);
}

function getFavoriteModelSafeRaw(slot) {
  try {
    return localStorage.getItem(FAVORITE_MODEL_KEY(slot)) || (slot === 1 ? localStorage.getItem(MODEL_DEFAULT_KEY("gemini")) : localStorage.getItem(MODEL_DEFAULT_KEY("claude"))) || (slot === 1 ? MODEL_FALLBACK.gemini : MODEL_FALLBACK.claude);
  } catch (_) {
    return slot === 1 ? MODEL_FALLBACK.gemini : MODEL_FALLBACK.claude;
  }
}

function setFavoriteModel(slot, id) {
  try {
    localStorage.setItem(FAVORITE_MODEL_KEY(slot), id);
  } catch (_) {}
}

function validatedFavoriteModel(saved, fallback, avoid = null) {
  const selectable = (modelCatalog.models || []).filter((m) => !isExcludedPickerModelId(m.id));
  if (!modelCatalog.live || !selectable.length) return saved;
  if (selectable.some((m) => m.id === saved)) return saved;
  const differs = (id) => !avoid || id.toLowerCase() !== avoid.toLowerCase();
  const savedKind = modelProviderKind(saved);
  const provDefault = modelCatalog.defaults[savedKind];
  if (provDefault && selectable.some((m) => m.id === provDefault) && differs(provDefault)) return provDefault;
  if (selectable.some((m) => m.id === fallback) && differs(fallback)) return fallback;
  const other = selectable.find((m) => differs(m.id));
  return other ? other.id : (selectable[0]?.id || saved);
}

function getDefaultModel(provider) {
  return provider === "claude" ? getFavoriteModel(2) : getFavoriteModel(1);
}

// 单击胶囊在两个常用模型间快切（当前是第 3 个模型时回切常用模型 1）
function modelToggleTarget(current) {
  const fav1 = getFavoriteModel(1);
  const fav2 = getFavoriteModel(2);
  if (!fav1) return fav2 || current;
  if (!fav2) return fav1;
  return String(current || "").toLowerCase() === fav1.toLowerCase() ? fav2 : fav1;
}

// language_server 里切换默认模型用的内部枚举
function modelEnumFor(id) {
  const m = modelCatalog.models.find((x) => x.id === id);
  if (m && m.enum) return m.enum;
  const kind = modelProviderKind(id);
  return MODEL_ENUM_FALLBACK[kind] || MODEL_ENUM_FALLBACK.gemini;
}

// Value sent to gateway JetboxWriteState: real MODEL_* enum when present, or the synthetic
// Orchestrator+effort ID so the gateway caches planExecuteConfig and normalizes upstream.
function modelWriteStateValueFor(id) {
  const trimmed = String(id || "").trim();
  if (!trimmed) return modelEnumFor(id);
  const m = modelCatalog.models.find((x) => x.id === trimmed);
  if (m && m.enum) return m.enum;
  if (m && !m.enum && (m.provider === "orchestrator" || modelProviderKind(trimmed) === "orchestrator")) {
    return m.id;
  }
  if (/^gemini-pro-orchestrator-.+-(none|minimal|low|medium|high|xhigh|extra-high|max|ultra)$/i.test(trimmed)) {
    return trimmed;
  }
  return modelEnumFor(trimmed);
}

function isViewingExistingConversation() {
  return typeof activeCascadeId !== "undefined" &&
    Boolean(activeCascadeId) &&
    !String(activeCascadeId).startsWith("draft_") &&
    (typeof activeDraftSession === "undefined" || !activeDraftSession);
}

function resolvedPlannerModelIdFromOrchestrator(id) {
  const lower = String(id || "").trim().toLowerCase();
  if (!lower) return "";
  if (lower === "gemini-pro-orchestrator-neon" || lower === "orchestrator-neon") return "gemini-4-neon-high";
  if (lower === "gemini-pro-orchestrator" || lower === "gemini-pro-coordinator" || lower === "orchestrator-carbon") return "gemini-4-carbon-high";
  if (lower === "gemini-pro-orchestrator-argon" || lower === "orchestrator-argon") return "gemini-4-argon-high";
  if (lower === "gemini-pro-orchestrator-helium" || lower === "orchestrator-helium") return "gemini-helium-high";
  const prefix = "gemini-pro-orchestrator-";
  if (!lower.startsWith(prefix)) return "";
  const rest = lower.slice(prefix.length);
  const suffixes = [
    ["-ultra", "ultra"],
    ["-max", "max"],
    ["-extra-high", "xhigh"],
    ["-xhigh", "xhigh"],
    ["-high", "high"],
    ["-medium", "medium"],
    ["-low", "low"],
    ["-minimal", "minimal"],
    ["-none", "none"]
  ];
  for (const [suffix, norm] of suffixes) {
    if (rest.endsWith(suffix) && rest.length > suffix.length) {
      const basePart = rest.slice(0, -suffix.length);
      if (["neon", "carbon", "argon", "hydrogen"].includes(basePart)) {
        return `gemini-4-${basePart}-${norm}`;
      }
      if (basePart === "helium") {
        return `gemini-helium-${norm}`;
      }
      if (["opus-5-5", "sonnet-5-5"].includes(basePart)) {
        return `claude-${basePart}-${norm}`;
      }
      return "";
    }
  }
  return "";
}

function splitModelBaseAndEffortWeb(id) {
  const lower = String(id || "").trim().toLowerCase();
  const suffixes = [
    ["-ultra", "ultra"],
    ["-max", "max"],
    ["-extra-high", "xhigh"],
    ["-xhigh", "xhigh"],
    ["-high", "high"],
    ["-medium", "medium"],
    ["-low", "low"],
    ["-minimal", "minimal"],
    ["-none", "none"]
  ];
  for (const [suffix, norm] of suffixes) {
    if (lower.endsWith(suffix) && lower.length > suffix.length) {
      return { base: lower.slice(0, -suffix.length), effort: norm };
    }
  }
  return { base: lower, effort: "" };
}

function effortFallbackOrderWeb(effort) {
  switch (String(effort || "").toLowerCase()) {
    case "ultra": return ["max", "xhigh", "high", "medium", "low", "minimal", "none"];
    case "max": return ["xhigh", "high", "ultra", "medium", "low", "minimal", "none"];
    case "xhigh": return ["high", "max", "medium", "ultra", "low", "minimal", "none"];
    case "high": return ["medium", "xhigh", "max", "low", "ultra", "minimal", "none"];
    case "medium": return ["high", "low", "xhigh", "minimal", "max", "ultra", "none"];
    case "low": return ["medium", "minimal", "high", "none", "xhigh", "max", "ultra"];
    case "minimal": return ["low", "none", "medium", "high", "xhigh", "max", "ultra"];
    case "none": return ["minimal", "low", "medium", "high", "xhigh", "max", "ultra"];
    default: return ["high", "medium", "xhigh", "max", "ultra", "low", "minimal", "none"];
  }
}

// 校验会话当前模型是否仍在实时可选目录中；账号降级（如 Pro -> Free）或切号后若已不可用，
// 按「同家族就近档位 -> 同厂商实时默认 -> 首选常用模型 -> 网关全局默认」自动回落。
function validatedActiveModel(modelId, fallbackFavorite = getFavoriteModel(1)) {
  const trimmed = String(modelId || "").trim();
  const selectable = (modelCatalog.models || []).filter((m) => !isExcludedPickerModelId(m.id));
  if (!trimmed || !modelCatalog.live || !selectable.length) return modelId;

  const exact = selectable.find((m) => m.id.toLowerCase() === trimmed.toLowerCase());
  if (exact) return exact.id;

  const hint = resolvedPlannerModelIdFromOrchestrator(trimmed) || trimmed;
  const exactHint = selectable.find((m) => m.id.toLowerCase() === hint.toLowerCase());
  if (exactHint) return exactHint.id;

  const { base, effort } = splitModelBaseAndEffortWeb(hint);
  if (base) {
    for (const wantEffort of effortFallbackOrderWeb(effort)) {
      const m = selectable.find((opt) => {
        const parsed = splitModelBaseAndEffortWeb(opt.id);
        return parsed.base === base && parsed.effort === wantEffort;
      });
      if (m) return m.id;
    }
    const sameFam = selectable.find((opt) => splitModelBaseAndEffortWeb(opt.id).base === base);
    if (sameFam) return sameFam.id;
  }

  const targetProv = modelProviderKind(hint);
  if (targetProv !== "orchestrator" && targetProv !== "other") {
    const provDef = modelCatalog.defaults[targetProv];
    if (provDef) {
      const m = selectable.find((opt) => opt.id.toLowerCase() === String(provDef).toLowerCase());
      if (m) return m.id;
    }
    const sameProv = selectable.find((opt) => {
      const k = modelProviderKind(opt.id);
      return k !== "orchestrator" && ((opt.provider || "").toLowerCase() === targetProv || k === targetProv);
    });
    if (sameProv) return sameProv.id;
  }

  const fav1 = String(fallbackFavorite || "").trim();
  if (fav1) {
    const m = selectable.find((opt) => opt.id.toLowerCase() === fav1.toLowerCase());
    if (m) return m.id;
  }
  for (const prov of ["gemini", "claude"]) {
    const def = modelCatalog.defaults[prov];
    if (def) {
      const m = selectable.find((opt) => opt.id.toLowerCase() === String(def).toLowerCase());
      if (m) return m.id;
    }
  }
  return selectable[0]?.id || modelId;
}

function resolveActiveModel(raw, current) {
  const value = String(raw || "").trim();
  if (!value) return validatedActiveModel(current);
  let resolved = value;
  if (value.toUpperCase().startsWith("MODEL_")) {
    const m = modelCatalog.models.find((x) => x.enum === value);
    if (m) {
      resolved = m.id;
    } else {
      resolved = modelProviderKind(value) === "claude" ? getFavoriteModel(2) : getFavoriteModel(1);
    }
  }
  return validatedActiveModel(resolved);
}

async function saveFavoriteModelsToGateway(fav1, fav2, ifUnset = false) {
  try {
    const resp = await fetch("/gateway/model-preferences", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        favoriteModel1: String(fav1 || "").trim(),
        favoriteModel2: String(fav2 || "").trim(),
        ifUnset: Boolean(ifUnset)
      })
    });
    if (!resp.ok) return null;
    return await resp.json().catch(() => null);
  } catch (_) {
    return null;
  }
}

async function saveOrchestratorExecutorToGateway(modelId) {
  try {
    const resp = await fetch("/gateway/model-preferences", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        orchestratorExecutorModel: String(modelId || "").trim()
      })
    });
    if (!resp.ok) return null;
    return await resp.json().catch(() => null);
  } catch (_) {
    return null;
  }
}

function shouldSeedWebModelPreferences(fav1, fav2, data) {
  if (!data || data.live !== true || !data.modelPreferences || data.modelPreferences.customized) {
    return false;
  }
  const def1 = (data.defaults && data.defaults.gemini) || MODEL_FALLBACK.gemini;
  const def2 = (data.defaults && data.defaults.claude) || MODEL_FALLBACK.claude;
  const norm = (s) => String(s || "").trim().toLowerCase();
  const isCustom1 = norm(fav1) !== norm(MODEL_FALLBACK.gemini) && norm(fav1) !== norm(def1);
  const isCustom2 = norm(fav2) !== norm(MODEL_FALLBACK.claude) && norm(fav2) !== norm(def2);
  return isCustom1 || isCustom2;
}

function applyModelCatalog(data, opts = {}) {
  if (!data || !Array.isArray(data.models) || data.models.length === 0) return;
  const fromCache = Boolean(opts.fromCache);
  const adoptRemote = opts.adoptRemote !== false;
  modelCatalog = {
    models: data.models,
    defaults: data.defaults || {},
    live: data.live === true,
    accountEmail: data.accountEmail || "",
    modelPreferences: data.modelPreferences || null,
    orchestratorExecutorModel: String(
      data.orchestratorExecutorModel ||
      (data.modelPreferences && data.modelPreferences.orchestratorExecutorModel) ||
      ""
    ).trim(),
    orchestratorExecutorOptions: Array.isArray(data.orchestratorExecutorOptions)
      ? data.orchestratorExecutorOptions
      : []
  };
  if (adoptRemote) {
    const oldFav1 = getFavoriteModelSafeRaw(1);
    const remote = !fromCache ? data.modelPreferences : null;
    const raw1 = (remote && remote.customized && remote.favoriteModel1) ? remote.favoriteModel1 : oldFav1;
    const raw2 = (remote && remote.customized && remote.favoriteModel2) ? remote.favoriteModel2 : getFavoriteModelSafeRaw(2);
    const f1 = modelCatalog.live ? validatedFavoriteModel(raw1, MODEL_FALLBACK.gemini, null) : raw1;
    setFavoriteModel(1, f1);
    const f2 = modelCatalog.live ? validatedFavoriteModel(raw2, MODEL_FALLBACK.claude, f1) : raw2;
    setFavoriteModel(2, f2);
    const inExistingSession = isViewingExistingConversation();
    const lockedSessionModel = inExistingSession ||
      (typeof hasUserManuallySelectedModel !== "undefined" && hasUserManuallySelectedModel) ||
      (typeof hasResolvedSessionModel !== "undefined" && hasResolvedSessionModel);
    if (typeof activeModel !== "undefined" && (!activeModel || (!lockedSessionModel && activeModel === oldFav1))) {
      activeModel = f1;
    }
    if (typeof activeModel !== "undefined" && activeModel && modelCatalog.live) {
      const validated = validatedActiveModel(activeModel, f1);
      if (validated && validated !== activeModel) {
        activeModel = validated;
        if (typeof hasUserManuallySelectedModel !== "undefined") {
          hasUserManuallySelectedModel = false;
        }
        try { localStorage.setItem("agy_active_model", activeModel); } catch (_) {}
        const newModelSelect = document.getElementById("new-model");
        if (newModelSelect) newModelSelect.value = activeModel;
      }
    }
    if (!fromCache && remote && remote.customized) {
      window.MgyDiscoveryTips?.markFavoriteModelsSeen?.();
    }
    if (!fromCache && shouldSeedWebModelPreferences(f1, f2, data)) {
      window.MgyDiscoveryTips?.markFavoriteModelsSeen?.();
      saveFavoriteModelsToGateway(f1, f2, true);
    }
    if (!fromCache) {
      window.MgyDiscoveryTips?.onModelCatalogUpdated?.(data);
    }
  }
  if (typeof updateModelSwitchUI === "function") updateModelSwitchUI();
  renderFavoriteModelSettings();
}

async function loadModelCatalog(force = false) {
  if (!force) {
    try {
      const cached = JSON.parse(localStorage.getItem(MODEL_CATALOG_KEY) || "null");
      if (cached) applyModelCatalog(cached, { fromCache: true, adoptRemote: false });
    } catch (_) {}
  }
  const startGen = modelPrefsMutationGen;
  try {
    let data = null;
    if (!force && typeof window.fetchGatewayBootstrap === "function") {
      const boot = await window.fetchGatewayBootstrap(false);
      if (boot && boot.models && typeof boot.models === "object") {
        data = boot.models;
      }
    }
    if (!data) {
      const resp = await fetch(force ? "/gateway/models?refresh=1" : "/gateway/models");
      if (!resp.ok) return;
      data = await resp.json();
    }
    lastWebModelCatalogSyncAt = Date.now();
    applyModelCatalog(data, { fromCache: false, adoptRemote: startGen === modelPrefsMutationGen });
    try {
      localStorage.setItem(MODEL_CATALOG_KEY, JSON.stringify(data));
    } catch (_) {}
  } catch (_) {}
}

function renderFavoriteModelSettings() {
  const options = allSortedModelOptions();
  const groupDefs = [
    { key: "gemini", title: "Gemini" },
    { key: "claude", title: "Claude" },
    { key: "orchestrator", title: "Orchestrator" },
    { key: "other", title: "其他模型" }
  ];
  for (const slot of [1, 2]) {
    const select = document.getElementById(`settings-favorite-${slot}`);
    if (!select) continue;
    const current = getFavoriteModel(slot);
    const hasCurrent = options.some((m) => m.id === current);
    const parts = [];
    if (!hasCurrent && current) {
      parts.push(`<option value="${escapeHtml(current)}">${escapeHtml(modelDisplayName(current))}</option>`);
    }
    for (const grp of groupDefs) {
      const items = options.filter((m) => {
        const k = modelProviderKind(m.id);
        const resolved = (k === "orchestrator" || !m.provider) ? k : m.provider.toLowerCase();
        return grp.key === "other" ? !["gemini", "claude", "orchestrator"].includes(resolved) : resolved === grp.key;
      });
      if (!items.length) continue;
      const optsHtml = items.map((m) => {
        const label = formatPickerLabel(m.name || modelDisplayName(m.id), m.tag);
        return `<option value="${escapeHtml(m.id)}">${escapeHtml(label)}</option>`;
      }).join("");
      parts.push(`<optgroup label="${escapeHtml(grp.title)}">${optsHtml}</optgroup>`);
    }
    select.innerHTML = parts.join("");
    select.value = current;
  }
  const orchRow = document.getElementById("settings-orch-executor-row");
  const orchSelect = document.getElementById("settings-orch-executor");
  const execOpts = Array.isArray(modelCatalog.orchestratorExecutorOptions)
    ? modelCatalog.orchestratorExecutorOptions
    : [];
  const hasOrchExecutor = execOpts.length > 0;
  if (orchRow) {
    orchRow.classList.toggle("hidden", !hasOrchExecutor);
  }
  if (orchSelect && hasOrchExecutor) {
    const currentExec = String(modelCatalog.orchestratorExecutorModel || "").trim();
    const autoLabel = (typeof t === "function") ? t("自动（默认）") : "自动（默认）";
    const parts = [`<option value="">${escapeHtml(autoLabel)}</option>`];
    const hasCurrentExec = !currentExec || execOpts.some((m) => m.id === currentExec);
    if (!hasCurrentExec && currentExec) {
      parts.push(`<option value="${escapeHtml(currentExec)}">${escapeHtml(modelDisplayName(currentExec))}</option>`);
    }
    const execGroupOrder = [];
    const execBuckets = {};
    for (const m of execOpts) {
      const k = modelProviderKind(m.id);
      const rawProv = (m.provider || k || "other").toLowerCase();
      const gKey = (rawProv === "gemini" || rawProv === "claude") ? rawProv : "other";
      if (!execBuckets[gKey]) {
        execGroupOrder.push(gKey);
        execBuckets[gKey] = [];
      }
      execBuckets[gKey].push(m);
    }
    for (const gKey of execGroupOrder) {
      const items = execBuckets[gKey] || [];
      if (!items.length) continue;
      const gTitle = gKey === "gemini" ? "Gemini"
        : gKey === "claude" ? "Claude"
        : ((typeof t === "function") ? t("其他模型") : "其他模型");
      const optsHtml = items.map((m) => {
        const label = formatPickerLabel(m.name || modelDisplayName(m.id), m.tag);
        return `<option value="${escapeHtml(m.id)}">${escapeHtml(label)}</option>`;
      }).join("");
      parts.push(`<optgroup label="${escapeHtml(gTitle)}">${optsHtml}</optgroup>`);
    }
    orchSelect.innerHTML = parts.join("");
    orchSelect.value = currentExec;
  }
  const note = document.getElementById("settings-models-note");
  if (note) {
    const baseNote = modelCatalog.live
      ? "新会话默认使用首选模型，已有会话自动同步电脑端最新模型；短按模型胶囊切换首选与次选，长按可任选模型。"
      : "当前显示内置模型列表；新会话默认使用首选模型，已有会话自动同步电脑端最新模型；短按模型胶囊切换首选与次选，长按可任选模型。";
    const orchNote = hasOrchExecutor
      ? "\n编排执行模型与电脑端 Antigravity 全局同步，若与当前编排模型相同将自动顺延。"
      : "";
    note.textContent = (typeof t === "function")
      ? (t(baseNote) + (hasOrchExecutor ? "\n" + t("编排执行模型与电脑端 Antigravity 全局同步，若与当前编排模型相同将自动顺延。") : ""))
      : (baseNote + orchNote);
  }
}

function initModelSettings() {
  for (const slot of [1, 2]) {
    const selEl = document.getElementById(`settings-favorite-${slot}`);
    if (!selEl) continue;
    const markTouched = () => window.MgyDiscoveryTips?.markFavoriteModelsSeen?.();
    selEl.addEventListener("pointerdown", markTouched);
    selEl.addEventListener("focus", markTouched);
    selEl.addEventListener("change", (e) => {
      markTouched();
      const prevFav1 = getFavoriteModel(1);
      modelPrefsMutationGen += 1;
      setFavoriteModel(slot, e.target.value);
      const nextFav1 = getFavoriteModel(1);
      const nextFav2 = getFavoriteModel(2);
      const lockedSessionModel = isViewingExistingConversation() ||
        (typeof hasResolvedSessionModel !== "undefined" && hasResolvedSessionModel);
      if (slot === 1 && typeof activeModel !== "undefined" && (!activeModel || (!lockedSessionModel && activeModel === prevFav1))) {
        activeModel = nextFav1;
      }
      saveFavoriteModelsToGateway(nextFav1, nextFav2, false);
      if (typeof updateModelSwitchUI === "function") updateModelSwitchUI();
    });
  }
  const orchSelEl = document.getElementById("settings-orch-executor");
  if (orchSelEl) {
    orchSelEl.addEventListener("change", async (e) => {
      const nextExec = String(e.target.value || "").trim();
      const myGen = ++modelPrefsMutationGen;
      modelCatalog.orchestratorExecutorModel = nextExec;
      if (modelCatalog.modelPreferences) {
        modelCatalog.modelPreferences.orchestratorExecutorModel = nextExec;
      }
      try {
        localStorage.setItem(MODEL_CATALOG_KEY, JSON.stringify(modelCatalog));
      } catch (_) {}
      const saved = await saveOrchestratorExecutorToGateway(nextExec);
      if (myGen !== modelPrefsMutationGen || !saved) return;
      const resolved = String(saved.orchestratorExecutorModel || "").trim();
      modelCatalog.orchestratorExecutorModel = resolved;
      if (modelCatalog.modelPreferences) {
        modelCatalog.modelPreferences.orchestratorExecutorModel = resolved;
      }
      orchSelEl.value = resolved;
      try {
        localStorage.setItem(MODEL_CATALOG_KEY, JSON.stringify(modelCatalog));
      } catch (_) {}
    });
  }
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible" && Date.now() - lastWebModelCatalogSyncAt >= 30000) {
      loadModelCatalog(false);
    }
  });
  document.getElementById("btn-refresh-models")?.addEventListener("click", async (e) => {
    const btn = e.currentTarget;
    const label = btn.querySelector("span");
    const origText = label ? label.textContent : "";
    btn.disabled = true;
    if (label) label.textContent = "正在刷新...";
    try {
      await loadModelCatalog(true);
      if (label) label.textContent = modelCatalog.live ? "已刷新" : "刷新失败，仍为内置列表";
    } finally {
      setTimeout(() => {
        btn.disabled = false;
        if (label) label.textContent = origText || "刷新模型列表";
      }, 1200);
    }
  });
  renderFavoriteModelSettings();
  loadModelCatalog();
}

// Web 端长按 / 右键全模型二级菜单（蓝色 Gemini / 橙色 Claude / 石墨钛灰 Orchestrator；二级菜单 Low -> Medium -> High -> Extra，默认 Medium）
let webPickerState = null;
let _webModelPickerQuotaTimer = null;

function stopWebModelPickerQuotaTimer() {
  if (_webModelPickerQuotaTimer) {
    clearInterval(_webModelPickerQuotaTimer);
    _webModelPickerQuotaTimer = null;
  }
}

function dismissWebModelPicker() {
  stopWebModelPickerQuotaTimer();
  const overlay = document.getElementById("model-picker-overlay");
  if (overlay) {
    overlay.classList.add("hidden");
    overlay.innerHTML = "";
  }
  webPickerState = null;
}

// --- 模型选择器行内额度余量（复用行色胶囊，默认 5h，可在 设置 → 外观与主题 → 界面显示 中切换） ---
const MODEL_PICKER_QUOTA_ENABLED_KEY = "mgy.modelPickerQuotaEnabled";
const MODEL_PICKER_QUOTA_WEEKLY_KEY = "mgy.modelPickerQuotaWeekly";

function isModelPickerQuotaEnabled() {
  if (window.CompactModePrefs && typeof window.CompactModePrefs.shouldShowModelPickerQuota === "function") {
    return window.CompactModePrefs.shouldShowModelPickerQuota();
  }
  try { return localStorage.getItem(MODEL_PICKER_QUOTA_ENABLED_KEY) !== "0"; } catch (_) { return true; }
}

function isModelPickerQuotaWeekly() {
  try { return localStorage.getItem(MODEL_PICKER_QUOTA_WEEKLY_KEY) === "1"; } catch (_) { return false; }
}

const CLAUDE_ORCHESTRATOR_TOKENS = ["claude", "opus", "sonnet", "haiku", "anthropic"];

function orchestratorUsesClaudeQuotaPool(row) {
  const variants = row.variants || [];
  const explicit = variants
    .map((v) => String(v.quotaPool || "").trim().toLowerCase())
    .find(Boolean);
  if (explicit === "claude") return true;
  if (explicit === "gemini") return false;
  const titleLower = String(row.title || "").toLowerCase();
  if (CLAUDE_ORCHESTRATOR_TOKENS.some((tok) => titleLower.includes(tok))) return true;
  return variants.some((v) => {
    const idLower = String(v.id || "").toLowerCase();
    const rawLower = String(v.rawName || "").toLowerCase();
    return isClaudeModel(idLower) || CLAUDE_ORCHESTRATOR_TOKENS.some((tok) => idLower.includes(tok) || rawLower.includes(tok));
  });
}

function modelPickerQuotaPercent(row) {
  if (!isModelPickerQuotaEnabled()) return null;
  const data = typeof currentCockpitQuotas !== "undefined" ? currentCockpitQuotas : null;
  const acc = data && (data.current_account || (data.accounts && data.accounts[0]));
  if (!acc) return null;
  const weekly = isModelPickerQuotaWeekly();
  const provider = String(row.provider || "");
  let bucket = null;
  if (provider === "claude" || (provider === "orchestrator" && orchestratorUsesClaudeQuotaPool(row))) {
    bucket = weekly ? acc.claude_weekly : (acc.claude_5h || acc.claude_weekly);
  } else if (provider === "gemini" || provider === "orchestrator") {
    const haystack = [row.title, ...(row.variants || []).map((v) => `${v.id || ""} ${v.rawName || ""}`)].join(" ").toLowerCase();
    if (haystack.includes("argon") && acc.gemini_4_argon) {
      bucket = acc.gemini_4_argon;
    } else {
      bucket = weekly ? acc.gemini_weekly : (acc.gemini_5h || acc.gemini_weekly);
    }
  }
  if (!bucket || typeof bucket.remaining_percent !== "number") return null;
  return Math.round(Math.min(100, Math.max(0, bucket.remaining_percent)));
}

function activeModelQuotaPercent(modelId) {
  const id = String(modelId || "").trim();
  if (!id) return null;
  const list = Array.isArray(modelCatalog?.models) ? modelCatalog.models : [];
  const lower = id.toLowerCase();
  const matched = list.find((m) => String(m.id || "").toLowerCase() === lower || String(m.enum || "").toLowerCase() === lower);
  const provider = matched?.provider && matched.provider !== "other"
    ? matched.provider
    : modelProviderKind(id);
  const row = {
    provider,
    title: matched?.name || id,
    variants: [{ id: matched?.id || id, rawName: matched?.name || id, quotaPool: matched?.quotaPool || "" }],
  };
  return modelPickerQuotaPercent(row);
}

function modelPickerQuotaPillHtml(row) {
  const pct = modelPickerQuotaPercent(row);
  if (pct === null) return "";
  return `<span class="mp-quota${pct <= 20 ? " is-low" : ""}">${pct}%</span>`;
}

function openWebModelPicker(anchorEl) {
  window.MgyDiscoveryTips?.dismiss?.();
  if (typeof dismissWebWorkflowPicker === "function") dismissWebWorkflowPicker();
  const overlay = document.getElementById("model-picker-overlay");
  if (!overlay || !anchorEl) return;
  const families = buildModelFamilies();
  const rows = [];
  let prevProv = null;
  for (const fam of families) {
    const isGroupStart = prevProv !== null && prevProv !== fam.provider;
    if (!fam.hasEffortVariants && fam.variantsTopToBottom.length > 1 && fam.provider !== "orchestrator") {
      fam.variantsTopToBottom.forEach((v, idx) => {
        rows.push({
          id: v.id,
          title: v.rawName,
          compactTitle: null,
          provider: fam.provider,
          isGroupStart: idx === 0 ? isGroupStart : false,
          variants: [v],
          defaultVariantIndex: 0,
          hasSubmenu: false,
          usesEffortLabels: false
        });
      });
    } else {
      let fullTitle = fam.name;
      if (fam.provider === "orchestrator") {
        const source = fam.name || fam.variantsTopToBottom[0]?.rawName || "Orchestrator";
        fullTitle = formatOrchestratorSlidePickerTitle(source);
      }
      rows.push({
        id: fam.id,
        title: fullTitle,
        compactTitle: null,
        provider: fam.provider,
        isGroupStart,
        variants: fam.variantsTopToBottom,
        defaultVariantIndex: fam.defaultVariantIndex,
        hasSubmenu: fam.variantsTopToBottom.length > 1,
        usesEffortLabels: fam.hasEffortVariants || fam.hasAnyEffortVariants
      });
    }
    prevProv = fam.provider;
  }
  if (!rows.length) return;

  const anchor = anchorEl.getBoundingClientRect();
  const activeIdx = rows.findIndex((r) => r.variants.some((v) => v.id === activeModel));
  const hoveredIdx = activeIdx >= 0 && rows[activeIdx].hasSubmenu ? activeIdx : null;
  webPickerState = { rows, anchor, hoveredIdx };
  renderWebModelPicker();
  overlay.classList.remove("hidden");
  stopWebModelPickerQuotaTimer();
  if (typeof fetchCockpitQuotas === "function") {
    Promise.resolve(fetchCockpitQuotas(false)).then(() => {
      if (webPickerState) renderWebModelPicker();
    }).catch(() => {});
    _webModelPickerQuotaTimer = setInterval(() => {
      if (!webPickerState) {
        stopWebModelPickerQuotaTimer();
        return;
      }
      if (typeof document !== "undefined" && document.visibilityState === "hidden") return;
      Promise.resolve(fetchCockpitQuotas(false)).then(() => {
        if (webPickerState) renderWebModelPicker();
      }).catch(() => {});
    }, 5000);
  }
}

function renderWebModelPicker() {
  const overlay = document.getElementById("model-picker-overlay");
  if (!overlay || !webPickerState) return;
  const { rows, anchor, hoveredIdx } = webPickerState;
  const isCompactWidth = window.innerWidth < 420;
  const rightW = 108;
  const colGap = 8;
  const hMargin = 12;
  const maxLeft = Math.max(148, window.innerWidth - rightW - colGap - hMargin * 2);
  const leftW = Math.min(210, maxLeft);
  const leftX = Math.max(hMargin, Math.min(anchor.left, window.innerWidth - leftW - rightW - colGap - hMargin));
  const bottomY = Math.max(16, window.innerHeight - anchor.top + 8);
  const maxHeight = Math.max(160, anchor.top - 20);

  const leftRowsHtml = rows.map((row, idx) => {
    const isActive = row.variants.some((v) => v.id === activeModel);
    const isHovered = hoveredIdx === idx;
    const provSafe = String(row.provider || "").replace(/[^a-zA-Z0-9_-]/g, "");
    const displayTitle = isCompactWidth && row.compactTitle ? row.compactTitle : row.title;
    const classes = [
      "mp-row",
      `mp-prov-${provSafe}`,
      isActive ? "is-active" : "",
      isHovered ? "is-hovered" : "",
      row.isGroupStart ? "mp-group-start" : ""
    ].filter(Boolean).join(" ");
    return `
      <button type="button" class="${classes}" data-row-idx="${idx}">
        <span class="mp-check">${isActive ? "✓" : ""}</span>
        <span class="mp-title">${escapeHtml(displayTitle)}</span>
        ${modelPickerQuotaPillHtml(row)}
        ${row.hasSubmenu ? '<span class="mp-arrow">›</span>' : ""}
      </button>
    `;
  }).join("");

  let rightCardHtml = "";
  if (hoveredIdx !== null && rows[hoveredIdx]?.hasSubmenu) {
    const row = rows[hoveredIdx];
    const provSafe = String(row.provider || "").replace(/[^a-zA-Z0-9_-]/g, "");
    const rightVariantsHtml = row.variants.map((v, vIdx) => {
      const isActive = v.id === activeModel;
      const isDefault = vIdx === row.defaultVariantIndex;
      const label = row.usesEffortLabels ? effortDisplayLabel(v.label, v.id) : v.label;
      const classes = [
        "mp-row",
        `mp-prov-${provSafe}`,
        isActive ? "is-active" : "",
        isDefault ? "is-default" : ""
      ].filter(Boolean).join(" ");
      return `
        <button type="button" class="${classes}" data-variant-id="${escapeHtml(v.id)}">
          <span class="mp-title">${escapeHtml(label)}</span>
          <span class="mp-check">${isActive ? "✓" : ""}</span>
        </button>
      `;
    }).join("");
    const rightLeft = Math.min(leftX + leftW + colGap, window.innerWidth - rightW - hMargin);
    rightCardHtml = `
      <div class="mp-card mp-right mp-card-prov-${provSafe}" style="left:${rightLeft}px; bottom:${bottomY}px; max-height:${maxHeight}px;">
        ${rightVariantsHtml}
      </div>
    `;
  }

  const isActiveTurnRunning = typeof isCascadeRunning === "function" && activeCascadeId && isCascadeRunning(activeCascadeId);
  const runningHintHtml = isActiveTurnRunning
    ? `<div class="mp-running-hint" style="font-size:11px;color:#f59e0b;padding:4px 10px 3px;font-weight:500;border-bottom:1px solid rgba(245,158,11,0.18);margin-bottom:2px;">运行中 · 切换下轮生效</div>`
    : "";

  overlay.innerHTML = `
    <div class="mp-backdrop"></div>
    <div class="mp-card mp-left" style="left:${leftX}px; bottom:${bottomY}px; width:${leftW}px; max-height:${maxHeight}px;">
      ${runningHintHtml}${leftRowsHtml}
    </div>
    ${rightCardHtml}
  `;

  overlay.querySelector(".mp-backdrop")?.addEventListener("click", dismissWebModelPicker);
  overlay.querySelectorAll(".mp-left .mp-row").forEach((btn) => {
    const idx = parseInt(btn.getAttribute("data-row-idx"), 10);
    const row = rows[idx];
    btn.addEventListener("mouseenter", () => {
      if (row.hasSubmenu && webPickerState && webPickerState.hoveredIdx !== idx) {
        webPickerState.hoveredIdx = idx;
        renderWebModelPicker();
      }
    });
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      if (!row.hasSubmenu && row.variants[0]) {
        selectModel(row.variants[0].id);
        dismissWebModelPicker();
      } else if (webPickerState.hoveredIdx === idx) {
        const isCurrentActive = row.variants.some((v) => v.id === activeModel);
        if (isCurrentActive) {
          dismissWebModelPicker();
          return;
        }
        const chosen = row.variants[row.defaultVariantIndex] || row.variants[0];
        if (chosen) selectModel(chosen.id);
        dismissWebModelPicker();
      } else {
        webPickerState.hoveredIdx = idx;
        renderWebModelPicker();
      }
    });
  });
  overlay.querySelectorAll(".mp-right .mp-row").forEach((btn) => {
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      const id = btn.getAttribute("data-variant-id");
      if (id) selectModel(id);
      dismissWebModelPicker();
    });
  });
}
