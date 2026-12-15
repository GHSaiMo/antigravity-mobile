// --- Helpers ---

function _mdT(str) {
  return typeof t === "function" ? t(str) : str;
}

/** Validates that a URL uses a safe protocol scheme. Blocks javascript:, data:, vbscript:, and protocol-relative bypasses. */
function isSafeURL(url) {
  if (!url) return false;
  const trimmed = String(url).replace(/^[\s\u00A0]+|[\s\u00A0]+$/g, "");
  if (!trimmed) return false;
  // Block ASCII control characters (including embedded \t, \r, \n) which browsers strip before URL parsing
  // (e.g. `/\t/evil.com` would otherwise parse as protocol-relative `//evil.com`).
  if (/[\u0000-\u001F\u007F]/.test(trimmed)) return false;
  if (/^(?:\/\/|\\\\|\/\\|\\\/)/.test(trimmed)) return false;
  if (trimmed.startsWith("/") || trimmed.startsWith("#") || trimmed.startsWith("./")) {
    try {
      const rel = new URL(trimmed, "https://mgy.invalid");
      return rel.origin === "https://mgy.invalid";
    } catch (_) {
      return false;
    }
  }
  try {
    const parsed = new URL(trimmed);
    const proto = parsed.protocol.toLowerCase();
    return proto === "http:" || proto === "https:";
  } catch (_) {
    return false;
  }
}

function escapeHtml(str) {
  if (!str) return "";
  return String(str)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#039;");
}

function htmlUnescape(str) {
  if (!str) return "";
  return String(str)
    .replace(/&quot;/g, '"')
    .replace(/&#039;/g, "'")
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&amp;/g, "&");
}

function formatRelativeTime(dateStr) {
  if (window.I18n && typeof window.I18n.formatRelativeTime === "function") {
    return window.I18n.formatRelativeTime(dateStr);
  }
  if (!dateStr) return "";
  const diff = (Date.now() - new Date(dateStr).getTime()) / 1000;
  if (diff < 60) return "刚刚";
  if (diff < 3600) return `${Math.floor(diff / 60)}分钟前`;
  if (diff < 86400) return `${Math.floor(diff / 3600)}小时前`;
  return `${Math.floor(diff / 86400)}天前`;
}

let fileIconTheme = null;
let fileIconThemePromise = null;

function loadFileIconThemeIfNeeded() {
  if (fileIconTheme || fileIconThemePromise) return fileIconThemePromise;
  fileIconThemePromise = fetch("/icons/symbol-icon-theme.json")
    .then(res => res.json())
    .then(data => { fileIconTheme = data; return data; })
    .catch(err => {
      console.warn("Failed to load file icon theme:", err);
      return null;
    });
  return fileIconThemePromise;
}

if (typeof window !== "undefined") {
  if ("requestIdleCallback" in window) {
    window.requestIdleCallback(() => { loadFileIconThemeIfNeeded(); }, { timeout: 3000 });
  } else {
    setTimeout(() => { loadFileIconThemeIfNeeded(); }, 1500);
  }
}

const fileIconFallback = {
  "go.mod": "go-mod", "go.sum": "go-mod", "package.json": "node",
  "package-lock.json": "node", "dockerfile": "docker", "makefile": "shell",
  "info.plist": "xml", "readme.md": "markdown",
  "go": "go", "swift": "swift", "html": "code-orange", "htm": "code-orange",
  "json": "brackets-yellow", "md": "markdown", "plist": "xml", "xml": "xml",
  "py": "python", "js": "js", "ts": "ts", "jsx": "react", "tsx": "react",
  "css": "sass", "scss": "sass", "sh": "shell", "bash": "shell", "zsh": "shell",
  "yaml": "yaml", "yml": "yaml", "sql": "database", "rs": "rust", "c": "c",
  "cpp": "cplus", "java": "java", "kt": "kotlin", "png": "image", "jpg": "image"
};

const hasOwnProp = Object.hasOwn || ((obj, key) => Object.prototype.hasOwnProperty.call(obj, key));

function resolveFileIcon(nameOrUrl) {
  if (!nameOrUrl) return null;
  if (typeof isWeChatChatArchiveName === "function" && isWeChatChatArchiveName(nameOrUrl)) {
    return "wechat";
  }
  let clean = nameOrUrl.trim().replace(/^file:\/\//, "");
  let filename = clean.split("/").pop().toLowerCase();

  // Fast path: common extensions from synchronous fallback table
  if (hasOwnProp(fileIconFallback, filename)) return fileIconFallback[filename];
  let ext = filename.split(".").pop();
  if (ext && hasOwnProp(fileIconFallback, ext)) return fileIconFallback[ext];

  // Secondary path: full icon theme
  if (fileIconTheme) {
    let themed = null;
    if (fileIconTheme.fileNames && hasOwnProp(fileIconTheme.fileNames, filename)) {
      themed = fileIconTheme.fileNames[filename];
    } else if (ext && fileIconTheme.fileExtensions && hasOwnProp(fileIconTheme.fileExtensions, ext)) {
      themed = fileIconTheme.fileExtensions[ext];
    }
    if (typeof themed === "string" && /^[A-Za-z0-9_-]+$/.test(themed)) {
      return themed;
    }
  } else {
    loadFileIconThemeIfNeeded();
  }
  return null;
}

const latexSymbolLookup = {
  // Math alphabet commands (\mathcal, \mathscr, \mathbb, \mathbbm, \mathds, \mathfrak, \mathbfcal,
  // \cal, \Bbb, \frak) are handled by replaceMathFontCommands.

  // Delimiters, Brackets & Norms
  "langle": "⟨", "rangle": "⟩",
  "lfloor": "⌊", "rfloor": "⌋",
  "lceil": "⌈", "rceil": "⌉",
  "ulcorner": "⌜", "urcorner": "⌝", "llcorner": "⌞", "lrcorner": "⌟",
  "lVert": "‖", "rVert": "‖", "Vert": "‖",
  "lvert": "|", "rvert": "|", "vert": "|",
  "mid": "∣", "nmid": "∤", "backslash": "\\",

  // Long & squiggly arrows
  "longleftrightarrow": "⟷", "Longleftrightarrow": "⟺",
  "leftrightsquigarrow": "↭", "rightsquigarrow": "⇝",
  "twoheadrightarrow": "↠", "twoheadleftarrow": "↞",
  "longrightarrow": "⟶", "longleftarrow": "⟵",
  "Longrightarrow": "⟹", "Longleftarrow": "⟸",
  "rightarrowtail": "↣", "leftarrowtail": "↢",
  "circlearrowleft": "↺", "circlearrowright": "↻",
  "curvearrowleft": "↶", "curvearrowright": "↷",
  "longmapsto": "⟼", "mapsfrom": "↤", "leadsto": "↝",

  // Standard arrows & harpoons
  "rightleftharpoons": "⇌", "rightharpoonup": "⇀", "rightharpoondown": "⇁",
  "leftharpoonup": "↼", "leftharpoondown": "↽",
  "hookrightarrow": "↪", "hookleftarrow": "↩",
  "rightarrow": "→", "leftarrow": "←",
  "leftrightarrow": "↔", "Rightarrow": "⇒", "Leftarrow": "⇐", "Leftrightarrow": "⇔",
  "to": "→", "gets": "←", "implies": "⇒", "impliedby": "⇐", "iff": "⇔",
  "uparrow": "↑", "downarrow": "↓", "updownarrow": "↕",
  "Uparrow": "⇑", "Downarrow": "⇓", "Updownarrow": "⇕",
  "nearrow": "↗", "searrow": "↘", "swarrow": "↙", "nwarrow": "↖",
  "mapsto": "↦",

  // Comparisons & Relations
  "fallingdotseq": "≒", "risingdotseq": "≓",
  "lessapprox": "⪅", "gtrapprox": "⪆",
  "sqsubseteq": "⊑", "sqsupseteq": "⊒", "sqsubset": "⊏", "sqsupset": "⊐",
  "triangleq": "≜", "coloneqq": "≔", "eqqcolon": "≕", "coloneq": "≔", "eqcolon": "≕", "defeq": "≔",
  "leqslant": "≤", "geqslant": "≥", "leq": "≤", "geq": "≥",
  "le": "≤", "ge": "≥", "neq": "≠", "ne": "≠",
  "approx": "≈", "simeq": "≃", "ncong": "≇", "cong": "≅", "equiv": "≡", "nequiv": "≢",
  "propto": "∝", "asymp": "≍", "doteq": "≐", "circeq": "≗",
  "bowtie": "⋈", "ltimes": "⋉", "rtimes": "⋊",
  "preceq": "⪯", "succeq": "⪰", "prec": "≺", "succ": "≻",
  "lesssim": "≲", "gtrsim": "≳", "napprox": "≉", "nsim": "≁", "sim": "∼",
  "ll": "≪", "gg": "≫", "parallel": "∥", "nparallel": "∦", "perp": "⊥",
  "subset": "⊂", "supset": "⊃", "nsubset": "⊄",
  "subseteq": "⊆", "supseteq": "⊇", "nsubseteq": "⊈", "nsupseteq": "⊉",
  "subsetneq": "⊊", "supsetneq": "⊋",

  // Set & Logic
  "smallsetminus": "∖", "complement": "∁", "varnothing": "∅",
  "emptyset": "∅", "empty": "∅", "setminus": "∖",
  "therefore": "∴", "because": "∵",
  "notin": "∉", "in": "∈", "ni": "∋", "owns": "∋",
  "forall": "∀", "exists": "∃", "nexists": "∄",
  "lnot": "¬", "neg": "¬", "land": "∧", "wedge": "∧", "lor": "∨", "vee": "∨",
  "top": "⊤", "bot": "⊥", "vdash": "⊢", "dashv": "⊣", "vDash": "⊨", "Vdash": "⊩", "models": "⊨",
  "bigcup": "⋃", "bigcap": "⋂", "bigsqcup": "⨆", "biguplus": "⨄", "bigvee": "⋁", "bigwedge": "⋀",
  "sqcup": "⊔", "sqcap": "⊓", "uplus": "⊎", "cup": "∪", "cap": "∩",

  // Operators & Calculus
  "bigoplus": "⨁", "bigotimes": "⨂", "bigodot": "⨀",
  "boxtimes": "⊠", "boxplus": "⊞", "boxminus": "⊟", "boxdot": "⊡",
  "times": "×", "div": "÷", "pm": "±", "mp": "∓",
  "cdot": "·", "cdots": "⋯", "ldots": "…", "dotsc": "…", "dotsb": "⋯", "dotsm": "⋯", "dotsi": "⋯", "dots": "…",
  "vdots": "⋮", "ddots": "⋱",
  "bullet": "•", "circ": "∘", "star": "⋆", "ast": "∗",
  "oplus": "⊕", "ominus": "⊖", "otimes": "⊗", "oslash": "⊘", "odot": "⊙",
  "dagger": "†", "ddagger": "‡", "wr": "≀", "colon": ":", "prime": "′", "checkmark": "✓",
  "oiiint": "∰", "oiint": "∯", "iiint": "∭", "iint": "∬", "oint": "∮", "int": "∫",
  "sum": "∑", "prod": "∏", "coprod": "∐",
  "partial": "∂", "nabla": "∇", "infty": "∞", "surd": "√", "sqrt": "√",
  "angle": "∠", "measuredangle": "∡", "sphericalangle": "∢",
  "blacktriangledown": "▼", "bigtriangledown": "▽", "blacktriangle": "▲", "bigtriangleup": "△",
  "triangleleft": "◁", "triangleright": "▷", "triangle": "△",
  "blacksquare": "■", "diamond": "◇", "Diamond": "◇", "lozenge": "◊", "square": "□", "Box": "□",
  "degree": "°", "hbar": "ℏ", "ell": "ℓ", "aleph": "ℵ", "beth": "ℶ", "gimel": "ℷ", "daleth": "ℸ",
  "wp": "℘", "Re": "ℜ", "Im": "ℑ", "mho": "℧",

  // Standard Math Functions
  "limsup": "lim sup", "liminf": "lim inf", "argmax": "arg max", "argmin": "arg min",
  "arcsin": "arcsin", "arccos": "arccos", "arctan": "arctan",
  "sinh": "sinh", "cosh": "cosh", "tanh": "tanh", "coth": "coth",
  "lim": "lim", "sup": "sup", "inf": "inf", "max": "max", "min": "min",
  "arg": "arg", "det": "det", "dim": "dim", "ker": "ker", "hom": "hom",
  "deg": "deg", "gcd": "gcd", "lcm": "lcm",
  "exp": "exp", "log": "log", "ln": "ln", "lg": "lg",
  "sin": "sin", "cos": "cos", "tan": "tan", "cot": "cot", "sec": "sec", "csc": "csc",
  "Pr": "Pr", "bmod": "mod",

  // Layout / Spacing / Style No-ops
  "displaystyle": "", "scriptscriptstyle": "", "scriptstyle": "", "textstyle": "",
  "nolimits": "", "limits": "", "noindent": "",
  "qquad": "  ", "quad": " ", "enspace": " ", "thinspace": " ",

  // Greek capital letters
  "Gamma": "Γ", "Delta": "Δ", "Theta": "Θ", "Lambda": "Λ", "Xi": "Ξ",
  "Pi": "Π", "Sigma": "Σ", "Upsilon": "Υ", "Phi": "Φ", "Psi": "Ψ", "Omega": "Ω",

  // Greek lowercase letters
  "alpha": "α", "beta": "β", "gamma": "γ", "delta": "δ",
  "varepsilon": "ε", "epsilon": "ϵ", "zeta": "ζ", "eta": "η",
  "vartheta": "ϑ", "theta": "θ", "iota": "ι", "kappa": "κ",
  "lambda": "λ", "mu": "μ", "nu": "ν", "xi": "ξ", "omicron": "ο", "pi": "π",
  "varpi": "ϖ", "varrho": "ϱ", "rho": "ρ", "varsigma": "ς", "sigma": "σ",
  "tau": "τ", "upsilon": "υ", "varphi": "φ", "phi": "ϕ",
  "chi": "χ", "psi": "ψ", "omega": "ω"
};

const wordBoundaryCommands = new Set([
  "to", "in", "ni", "le", "ge", "ne", "empty", "gets", "sim",
  "mid", "ll", "gg", "cup", "cap", "neg", "top", "bot", "vee",
  "div", "pm", "mp", "ast", "wr", "int", "sum", "prod", "ell",
  "wp", "Re", "Im", "Box", "lim", "sup", "inf", "max", "min",
  "arg", "det", "dim", "ker", "hom", "deg", "gcd", "lcm", "exp",
  "log", "ln", "lg", "sin", "cos", "tan", "cot", "sec", "csc", "Pr"
]);

const MATH_FONT_MAPS = {
  script: {
    A: "𝒜", B: "ℬ", C: "𝒞", D: "𝒟", E: "ℰ", F: "ℱ", G: "𝒢", H: "ℋ",
    I: "ℐ", J: "𝒥", K: "𝒦", L: "ℒ", M: "ℳ", N: "𝒩", O: "𝒪", P: "𝒫",
    Q: "𝒬", R: "ℛ", S: "𝒮", T: "𝒯", U: "𝒰", V: "𝒱", W: "𝒲", X: "𝒳",
    Y: "𝒴", Z: "𝒵",
    a: "𝒶", b: "𝒷", c: "𝒸", d: "𝒹", e: "ℯ", f: "𝒻", g: "ℊ", h: "𝒽",
    i: "𝒾", j: "𝒿", k: "𝓀", l: "𝓁", m: "𝓂", n: "𝓃", o: "ℴ", p: "𝓅",
    q: "𝓆", r: "𝓇", s: "𝓈", t: "𝓉", u: "𝓊", v: "𝓋", w: "𝓌", x: "𝓍",
    y: "𝓎", z: "𝓏"
  },
  blackboard: {
    A: "𝔸", B: "𝔹", C: "ℂ", D: "𝔻", E: "𝔼", F: "𝔽", G: "𝔾", H: "ℍ",
    I: "𝕀", J: "𝕁", K: "𝕂", L: "𝕃", M: "𝕄", N: "ℕ", O: "𝕆", P: "ℙ",
    Q: "ℚ", R: "ℝ", S: "𝕊", T: "𝕋", U: "𝕌", V: "𝕍", W: "𝕎", X: "𝕏",
    Y: "𝕐", Z: "ℤ",
    a: "𝕒", b: "𝕓", c: "𝕔", d: "𝕕", e: "𝕖", f: "𝕗", g: "𝕘", h: "𝕙",
    i: "𝕚", j: "𝕛", k: "𝕜", l: "𝕝", m: "𝕞", n: "𝕟", o: "𝕠", p: "𝕡",
    q: "𝕢", r: "𝕣", s: "𝕤", t: "𝕥", u: "𝕦", v: "𝕧", w: "𝕨", x: "𝕩",
    y: "𝕪", z: "𝕫",
    "0": "𝟘", "1": "𝟙", "2": "𝟚", "3": "𝟛", "4": "𝟜", "5": "𝟝", "6": "𝟞", "7": "𝟟",
    "8": "𝟠", "9": "𝟡"
  },
  fraktur: {
    A: "𝔄", B: "𝔅", C: "ℭ", D: "𝔇", E: "𝔈", F: "𝔉", G: "𝔊", H: "ℌ",
    I: "ℑ", J: "𝔍", K: "𝔎", L: "𝔏", M: "𝔐", N: "𝔑", O: "𝔒", P: "𝔓",
    Q: "𝔔", R: "ℜ", S: "𝔖", T: "𝔗", U: "𝔘", V: "𝔙", W: "𝔚", X: "𝔛",
    Y: "𝔜", Z: "ℨ",
    a: "𝔞", b: "𝔟", c: "𝔠", d: "𝔡", e: "𝔢", f: "𝔣", g: "𝔤", h: "𝔥",
    i: "𝔦", j: "𝔧", k: "𝔨", l: "𝔩", m: "𝔪", n: "𝔫", o: "𝔬", p: "𝔭",
    q: "𝔮", r: "𝔯", s: "𝔰", t: "𝔱", u: "𝔲", v: "𝔳", w: "𝔴", x: "𝔵",
    y: "𝔶", z: "𝔷"
  }
};

function getMathFontStyle(cmdName) {
  switch (cmdName) {
    case "mathcal":
    case "mathscr":
    case "mathbfcal":
    case "cal":
      return "script";
    case "mathbb":
    case "mathbbm":
    case "mathbbmss":
    case "mathbbmtt":
    case "mathds":
    case "Bbb":
      return "blackboard";
    case "mathfrak":
    case "frak":
      return "fraktur";
    default:
      return null;
  }
}

function isGroupSwitchFontCmd(cmdName) {
  return cmdName === "cal" || cmdName === "Bbb" || cmdName === "frak";
}

function isMathAsciiLetterCode(c) {
  return (c >= 65 && c <= 90) || (c >= 97 && c <= 122);
}

function isMathAsciiAlphaNumCode(c) {
  return isMathAsciiLetterCode(c) || (c >= 48 && c <= 57);
}

function isMathCombiningMarkCode(c) {
  return (c >= 0x0300 && c <= 0x036F) ||
    (c >= 0x1AB0 && c <= 0x1AFF) ||
    (c >= 0x1DC0 && c <= 0x1DFF) ||
    (c >= 0x20D0 && c <= 0x20FF) ||
    (c >= 0xFE20 && c <= 0xFE2F);
}

function nextMathGraphemeEnd(str, start) {
  const n = str.length;
  if (start >= n) return n;
  const cp = str.codePointAt(start);
  let end = start + (cp > 0xFFFF ? 2 : 1);
  while (end < n && isMathCombiningMarkCode(str.charCodeAt(end))) {
    end++;
  }
  return end;
}

function findMathCloseBrace(str, openIdx) {
  const n = str.length;
  if (openIdx < 0 || openIdx >= n || str[openIdx] !== "{") return -1;
  let depth = 0;
  for (let k = openIdx; k < n; k++) {
    const ch = str[k];
    if (ch === "\\" && k + 1 < n) {
      k++;
      continue;
    }
    if (ch === "{") depth++;
    else if (ch === "}") {
      depth--;
      if (depth === 0) return k;
    }
  }
  return -1;
}

function styleMathFontText(inner, style) {
  if (!inner) return "";
  const map = hasOwnProp(MATH_FONT_MAPS, style) ? MATH_FONT_MAPS[style] : null;
  if (!map) return inner;
  const n = inner.length;
  let out = "";
  let k = 0;
  while (k < n) {
    const ch = inner[k];
    if (ch === "\\") {
      if (k + 1 < n && isMathAsciiLetterCode(inner.charCodeAt(k + 1))) {
        let end = k + 1;
        while (end < n && isMathAsciiLetterCode(inner.charCodeAt(end))) end++;
        out += inner.slice(k, end);
        k = end;
      } else if (k + 1 < n) {
        out += ch + inner[k + 1];
        k += 2;
      } else {
        out += ch;
        k++;
      }
      continue;
    }
    if (ch === "_" || ch === "^") {
      out += ch;
      k++;
      while (k < n && (inner[k] === " " || inner[k] === "\t")) {
        out += inner[k];
        k++;
      }
      if (k < n && inner[k] === "{") {
        const closeIdx = findMathCloseBrace(inner, k);
        if (closeIdx !== -1) {
          out += inner.slice(k, closeIdx + 1);
          k = closeIdx + 1;
          continue;
        }
      } else if (k < n) {
        if (inner[k] === "\\" && k + 1 < n && isMathAsciiLetterCode(inner.charCodeAt(k + 1))) {
          let end = k + 1;
          while (end < n && isMathAsciiLetterCode(inner.charCodeAt(end))) end++;
          out += inner.slice(k, end);
          k = end;
        } else {
          const nextK = nextMathGraphemeEnd(inner, k);
          out += inner.slice(k, nextK);
          k = nextK;
        }
        continue;
      }
      continue;
    }
    out += Object.prototype.hasOwnProperty.call(map, ch) ? map[ch] : ch;
    k++;
  }
  return out;
}

function replaceMathFontCommands(str, isMathMode, depth = 0) {
  if (!str || !str.includes("\\") || depth >= 8) return str;
  const n = str.length;
  let out = "";
  let i = 0;

  while (i < n) {
    const ch = str[i];
    // Group-switch form: {\cal L}, {\Bbb R}, {\frak g}
    if (ch === "{") {
      let p = i + 1;
      while (p < n && (str[p] === " " || str[p] === "\t")) p++;
      if (p < n && str[p] === "\\" && p + 1 < n && isMathAsciiLetterCode(str.charCodeAt(p + 1))) {
        let cmdEnd = p + 1;
        while (cmdEnd < n && isMathAsciiLetterCode(str.charCodeAt(cmdEnd))) cmdEnd++;
        const switchCmd = str.slice(p + 1, cmdEnd);
        const style = isGroupSwitchFontCmd(switchCmd) ? getMathFontStyle(switchCmd) : null;
        if (style && (cmdEnd >= n || str[cmdEnd] !== "{")) {
          const closeIdx = findMathCloseBrace(str, i);
          if (closeIdx !== -1) {
            let contentStart = cmdEnd;
            while (contentStart < closeIdx && (str[contentStart] === " " || str[contentStart] === "\t")) {
              contentStart++;
            }
            let contentEnd = closeIdx;
            while (contentEnd > contentStart && (str[contentEnd - 1] === " " || str[contentEnd - 1] === "\t")) {
              contentEnd--;
            }
            const rawInner = contentStart < contentEnd ? str.slice(contentStart, contentEnd) : "";
            const resolvedInner = rawInner.includes("\\")
              ? replaceMathFontCommands(rawInner, isMathMode, depth + 1)
              : rawInner;
            const styled = styleMathFontText(resolvedInner, style);
            if (isMathMode && i > 0 && (str[i - 1] === "_" || str[i - 1] === "^")) {
              out += "{" + styled + "}";
            } else {
              out += styled;
            }
            i = closeIdx + 1;
            continue;
          }
        }
      }
      out += ch;
      i++;
      continue;
    }

    if (ch === "\\" && i + 1 < n) {
      if (!isMathAsciiLetterCode(str.charCodeAt(i + 1))) {
        out += ch + str[i + 1];
        i += 2;
        continue;
      }
      let j = i + 1;
      while (j < n && isMathAsciiLetterCode(str.charCodeAt(j))) j++;
      const cmdName = str.slice(i + 1, j);
      const style = getMathFontStyle(cmdName);
      if (!style) {
        out += str.slice(i, j);
        i = j;
        continue;
      }

      let argStart = j;
      while (argStart < n && (str[argStart] === " " || str[argStart] === "\t")) argStart++;
      if (argStart >= n) {
        out += str.slice(i, j);
        i = j;
        continue;
      }

      if (str[argStart] === "{") {
        const closeIdx = findMathCloseBrace(str, argStart);
        if (closeIdx !== -1) {
          let contentStart = argStart + 1;
          while (contentStart < closeIdx && (str[contentStart] === " " || str[contentStart] === "\t")) {
            contentStart++;
          }
          let contentEnd = closeIdx;
          while (contentEnd > contentStart && (str[contentEnd - 1] === " " || str[contentEnd - 1] === "\t")) {
            contentEnd--;
          }
          const rawInner = contentStart < contentEnd ? str.slice(contentStart, contentEnd) : "";
          const resolvedInner = rawInner.includes("\\")
            ? replaceMathFontCommands(rawInner, isMathMode, depth + 1)
            : rawInner;
          const styled = styleMathFontText(resolvedInner, style);
          if (isMathMode && i > 0 && (str[i - 1] === "_" || str[i - 1] === "^")) {
            out += "{" + styled + "}";
          } else {
            out += styled;
          }
          i = closeIdx + 1;
          continue;
        }
        out += str.slice(i, j);
        i = j;
        continue;
      }

      const argChar = str[argStart];
      if (argChar === "\\" || argChar === "}" || argChar === "\n" || argChar === "\r") {
        out += str.slice(i, j);
        i = j;
        continue;
      }

      if (isMathAsciiAlphaNumCode(str.charCodeAt(argStart))) {
        const tokenEnd = nextMathGraphemeEnd(str, argStart);
        if (!isMathMode && tokenEnd < n && isMathAsciiLetterCode(str.charCodeAt(tokenEnd))) {
          out += str.slice(i, j);
          i = j;
          continue;
        }
        const map = MATH_FONT_MAPS[style];
        const mapped = Object.prototype.hasOwnProperty.call(map, argChar) ? map[argChar] : argChar;
        const trailingMarks = tokenEnd > argStart + 1 ? str.slice(argStart + 1, tokenEnd) : "";
        const styled = mapped + trailingMarks;
        if (isMathMode && i > 0 && (str[i - 1] === "_" || str[i - 1] === "^")) {
          out += "{" + styled + "}";
        } else {
          out += styled;
        }
        i = tokenEnd;
        continue;
      }

      if (isMathMode && !/\s/.test(argChar) && argChar !== "_" && argChar !== "^") {
        const tokenEnd = nextMathGraphemeEnd(str, argStart);
        const styled = str.slice(argStart, tokenEnd);
        if (i > 0 && (str[i - 1] === "_" || str[i - 1] === "^")) {
          out += "{" + styled + "}";
        } else {
          out += styled;
        }
        i = tokenEnd;
        continue;
      }

      out += str.slice(i, j);
      i = j;
      continue;
    }

    out += ch;
    i++;
  }
  return out;
}

function replaceSymbolsSinglePass(str) {
  if (!str || !str.includes("\\")) return str;
  let out = "";
  let i = 0;
  const len = str.length;

  while (i < len) {
    if (str[i] === "\\") {
      let j = i + 1;
      while (j < len && ((str.charCodeAt(j) >= 65 && str.charCodeAt(j) <= 90) || (str.charCodeAt(j) >= 97 && str.charCodeAt(j) <= 122))) {
        j++;
      }
      const cmd = str.slice(i + 1, j);
      let fullKey = cmd;
      let nextJ = j;

      if (j < len && str[j] === "{") {
        const closeIdx = str.indexOf("}", j + 1);
        if (closeIdx !== -1 && closeIdx - j <= 12) {
          const paramCandidate = cmd + "{" + str.slice(j + 1, closeIdx) + "}";
          if (Object.prototype.hasOwnProperty.call(latexSymbolLookup, paramCandidate)) {
            fullKey = paramCandidate;
            nextJ = closeIdx + 1;
          }
        }
      }

      if (fullKey && Object.prototype.hasOwnProperty.call(latexSymbolLookup, fullKey)) {
        if (wordBoundaryCommands.has(fullKey) && nextJ < len &&
            ((str.charCodeAt(nextJ) >= 65 && str.charCodeAt(nextJ) <= 90) || (str.charCodeAt(nextJ) >= 97 && str.charCodeAt(nextJ) <= 122))) {
          out += str[i];
          i++;
        } else {
          out += latexSymbolLookup[fullKey];
          i = nextJ;
        }
      } else {
        out += str[i];
        i++;
      }
    } else {
      out += str[i];
      i++;
    }
  }
  return out;
}

const supMap = {
  "0": "⁰", "1": "¹", "2": "²", "3": "³", "4": "⁴", "5": "⁵", "6": "⁶", "7": "⁷", "8": "⁸", "9": "⁹",
  "+": "⁺", "-": "⁻", "=": "⁼", "(": "⁽", ")": "⁾",
  "n": "ⁿ", "i": "ⁱ", "j": "ʲ", "a": "ᵃ", "b": "ᵇ", "c": "ᶜ", "d": "ᵈ", "e": "ᵉ", "f": "ᶠ", "g": "ᵍ",
  "h": "ʰ", "k": "ᵏ", "l": "ˡ", "m": "ᵐ", "o": "ᵒ", "p": "ᵖ", "r": "ʳ", "s": "ˢ", "t": "ᵗ", "u": "ᵘ",
  "v": "ᵛ", "w": "ʷ", "x": "ˣ", "y": "ʸ", "z": "ᶻ",
  "A": "ᴬ", "B": "ᴮ", "D": "ᴰ", "E": "ᴱ", "G": "ᴳ", "H": "ᴴ", "I": "ᴵ", "J": "ᴶ", "K": "ᴷ", "L": "ᴸ",
  "M": "ᴹ", "N": "ᴺ", "O": "ᴼ", "P": "ᴾ", "R": "ᴿ", "T": "ᵀ", "U": "ᵁ", "V": "ⱽ", "W": "ᵂ",
  "⊤": "ᵀ", "∘": "°", "′": "′", "*": "*", "∗": "*"
};
const subMap = {
  "0": "₀", "1": "₁", "2": "₂", "3": "₃", "4": "₄", "5": "₅", "6": "₆", "7": "₇", "8": "₈", "9": "₉",
  "+": "₊", "-": "₋", "=": "₌", "(": "₍", ")": "₎",
  "a": "ₐ", "e": "ₑ", "h": "ₕ", "i": "ᵢ", "j": "ⱼ", "k": "ₖ", "l": "ₗ", "m": "ₘ", "n": "ₙ", "o": "ₒ",
  "p": "ₚ", "r": "ᵣ", "s": "ₛ", "t": "ₜ", "u": "ᵤ", "v": "ᵥ", "x": "ₓ",
  "β": "ᵦ", "γ": "ᵧ", "ρ": "ᵨ", "φ": "ᵩ", "χ": "ᵪ"
};

function unwrapTextAndFontCommands(str) {
  if (!str || !str.includes("\\")) return str;
  str = str.replace(/([_^])\\(?:text|textbf|textit|textrm|textsf|texttt|textsc|mathrm|mathbf|mathit|mathsf|mathtt|operatorname\*?|pmb|boldsymbol|bm|bold|emph|mbox|hbox)\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}/g, "$1{$2}");
  str = str.replace(/\\(?:textcolor|color)\{[^{}]*\}\{([^{}]*)\}|\\color\{[^{}]*\}/g, "$1");
  for (let pass = 0; pass < 4; pass++) {
    const next = str.replace(/\\(?:text|textbf|textit|textrm|textsf|texttt|textsc|mathrm|mathbf|mathit|mathsf|mathtt|operatorname\*?|pmb|boldsymbol|bm|bold|emph|mbox|hbox|ce|pu)\{([^{}]*)\}/g, "$1");
    if (next === str) break;
    str = next;
  }
  return str;
}

function replaceUnderOverBraces(str) {
  if (!str || !str.includes("brace")) return str;
  const underRe = /\\underbrace\s*\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\s*(?:_\s*\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}|_\s*([a-zA-Z0-9])|\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\})?/g;
  const overRe = /\\overbrace\s*\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\s*(?:\^\s*\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}|\^\s*([a-zA-Z0-9])|\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\})?/g;
  for (let pass = 0; pass < 4; pass++) {
    const next = str
      .replace(underRe, (_, base, g2, g3, g4) => {
        const b = (base || "").trim().replace(/[ \t]+/g, " ");
        const note = (g2 || g3 || g4 || "").trim().replace(/[ \t]+/g, " ");
        return note ? `${b}〔${note}〕` : b;
      })
      .replace(overRe, (_, base, g2, g3, g4) => {
        const b = (base || "").trim().replace(/[ \t]+/g, " ");
        const note = (g2 || g3 || g4 || "").trim().replace(/[ \t]+/g, " ");
        return note ? `${b}〔${note}〕` : b;
      });
    if (next === str) break;
    str = next;
  }
  return str;
}

function cleanArrowLabel(label) {
  let s = unwrapTextAndFontCommands((label || "").trim());
  s = replaceMathFontCommands(s, true);
  if (s.includes("\\")) s = unwrapTextAndFontCommands(s);
  s = replaceSymbolsSinglePass(s);
  if (s.includes("\\")) s = replaceMathFontCommands(s, true);
  return s.replace(/[{}]/g, "").replace(/[ \t]+/g, " ").trim();
}

function replaceExtensibleArrows(str) {
  if (!str || !str.includes("\\x")) return str;
  return str.replace(/\\x(rightarrow|leftarrow|Rightarrow|Leftarrow|leftrightarrow|Leftrightarrow|mapsto)(?:\[([^\]]*)\])?\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}/g, (_, arrowType, rawSub, rawSup) => {
    const sup = cleanArrowLabel(rawSup);
    const sub = rawSub ? cleanArrowLabel(rawSub) : "";
    const label = (sup && sub) ? `${sup} / ${sub}` : (sup || sub);
    switch (arrowType) {
      case "rightarrow": return label ? `──(${label})──>` : "⟶";
      case "leftarrow": return label ? `<──(${label})──` : "⟵";
      case "Rightarrow": return label ? `══(${label})══>` : "⟹";
      case "Leftarrow": return label ? `<══(${label})══` : "⟸";
      case "leftrightarrow": return label ? `<──(${label})──>` : "⟷";
      case "Leftrightarrow": return label ? `<══(${label})══>` : "⟺";
      case "mapsto": return label ? `|──(${label})──>` : "⟼";
      default: return "⟶";
    }
  });
}

function formatFractionPart(raw) {
  const t = String(raw || "").trim();
  if (!t) return "";
  if (t.length <= 2) return t;
  if (!(/[+\-=\/]/.test(t) || /\s/.test(t))) return t;
  if (t.startsWith("(") && t.endsWith(")")) {
    let depth = 0;
    let wrapped = true;
    for (let i = 0; i < t.length; i++) {
      if (t[i] === "(") depth++;
      else if (t[i] === ")") depth--;
      if (depth === 0 && i < t.length - 1) {
        wrapped = false;
        break;
      }
    }
    if (wrapped && depth === 0) return t;
  }
  return `(${t})`;
}

function replaceStructuralMathCommands(str) {
  if (!str || !str.includes("\\")) return str;
  if (str.includes("\\not")) {
    str = str.replace(/\\not\s*(\\(?:in|equiv|sim|approx|cong|subset|subseteq|supset|supseteq|parallel|mid)\b|=)/g, (_, op) => {
      switch (op) {
        case "\\in": return "∉";
        case "=": return "≠";
        case "\\equiv": return "≢";
        case "\\sim": return "≁";
        case "\\approx": return "≉";
        case "\\cong": return "≇";
        case "\\subset": return "⊄";
        case "\\subseteq": return "⊈";
        case "\\supset": return "⊅";
        case "\\supseteq": return "⊉";
        case "\\parallel": return "∦";
        case "\\mid": return "∤";
        default: return op;
      }
    });
  }
  str = str.replace(/\\boxed\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}/g, "[$1]");
  str = str.replace(/\\(?:cancel|bcancel|xcancel|sout)\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}/g, "~~$1~~");
  str = str.replace(/\\pmod\{([^{}]*)\}/g, "(mod $1)");
  str = str.replace(/\\overset\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}/g, "$2 ($1)");
  str = str.replace(/\\underset\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}/g, "$2 ($1)");
  str = str.replace(/\\(?:d|t)?binom\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}/g, "C($1, $2)");
  str = str.replace(/\\sqrt\[([^\]]*)\]\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}/g, (_, nRaw, rad) => {
    const nSup = String(nRaw).split("").map(c => supMap[c] || c).join("");
    return `${nSup}√(${rad})`;
  });
  for (let pass = 0; pass < 2; pass++) {
    const next = str.replace(/\\sqrt\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}/g, "√($1)");
    if (next === str) break;
    str = next;
  }
  for (let pass = 0; pass < 3; pass++) {
    const next = str.replace(/\\(?:d|t|c)?frac\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}/g, (_, num, den) => {
      return `${formatFractionPart(num)} / ${formatFractionPart(den)}`;
    });
    if (next === str) break;
    str = next;
  }
  str = str.replace(/\\(widehat|hat|widetilde|tilde|overline|bar|overrightarrow|vec|ddot|dot|underline)\{([^{}]*)\}/g, (_, cmd, rawBase) => {
    const base = (rawBase || "").trim();
    if (!base) return "";
    const map = {
      hat: "\u0302", widehat: "\u0302",
      tilde: "\u0303", widetilde: "\u0303",
      bar: "\u0304", overline: "\u0304",
      vec: "\u20D7", overrightarrow: "\u20D7",
      dot: "\u0307", ddot: "\u0308", underline: "\u0332"
    };
    const comb = map[cmd] || "";
    if (Array.from(base).length === 1 || cmd === "overline" || cmd === "underline") {
      return Array.from(base).map(c => c + comb).join("");
    }
    return base + comb;
  });
  return str;
}

function cleanSizingAndDelimiters(str, isMathMode) {
  if (!str) return "";
  str = str
    .replace(/\\left\./g, "")
    .replace(/\\right\./g, "")
    .replace(/\\left\\\|/g, "‖")
    .replace(/\\right\\\|/g, "‖")
    .replace(/\\left\|/g, "|")
    .replace(/\\right\|/g, "|")
    .replace(/\\left\(/g, "(")
    .replace(/\\right\)/g, ")")
    .replace(/\\left\[/g, "[")
    .replace(/\\right\]/g, "]")
    .replace(/\\left\\\{/g, "{")
    .replace(/\\right\\\}/g, "}");
  str = str.replace(/\\(?:left|right|middle|bigl|bigr|Bigl|Bigr|biggl|biggr|Biggl|Biggr|big|Big|bigg|Bigg)\s*(?=[(\[{|⟨⟩⌊⌋⌈⌉‖/\\])/g, "");
  if (isMathMode) {
    str = str
      .replace(/\\\|/g, "‖")
      .replace(/\\\{/g, "{")
      .replace(/\\\}/g, "}")
      .replace(/\\%/g, "%")
      .replace(/\\_/g, "_")
      .replace(/\\,/g, " ")
      .replace(/\\;/g, " ")
      .replace(/\\:/g, " ")
      .replace(/\\!/g, "")
      .replace(/\\quad/g, " ")
      .replace(/\\qquad/g, "  ");
  }
  return str;
}

function convertSupGroup(inner) {
  const trimmed = (inner || "").trim();
  if (!trimmed) return "";
  const chars = Array.from(trimmed);
  const canMapAll = chars.every(c => supMap[c] !== undefined || c === " " || c === ",");
  return canMapAll ? chars.map(c => supMap[c] || c).join("") : `⁽${trimmed}⁾`;
}

function convertSubGroup(inner) {
  const trimmed = (inner || "").trim();
  if (!trimmed) return "";
  const chars = Array.from(trimmed);
  const canMapAll = chars.every(c => subMap[c] !== undefined || c === " " || c === ",");
  return canMapAll ? chars.map(c => subMap[c] || c).join("") : `₍${trimmed}₎`;
}

function replaceBareOperatorLimits(str) {
  if (!str || (!str.includes("_") && !str.includes("^"))) return str;
  return str.replace(/(\b(?:lim sup|lim inf|arg max|arg min|lim|max|min|sup|inf)|[∑∏∐∫∬∭∮∯∰⋃⋂⨁⨂⨀⨆⨄⋁⋀])\s*(?:_\{([^{}]+)\}|_([0-9a-zA-Z]))?(?:\s*(?:\^\{([^{}]+)\}|\^([0-9a-zA-Z+\-*⊤∘′∗])))?/g, (match, op, subG, subS, supG, supS) => {
    if (!subG && !subS && !supG && !supS) return match;
    const subPart = subG ? convertSubGroup(subG) : (subS ? (subMap[subS] || `₍${subS}₎`) : "");
    const supPart = supG ? convertSupGroup(supG) : (supS ? (supMap[supS] || `⁽${supS}⁾`) : "");
    return `${op}${subPart}${supPart}`;
  });
}

function formatMatrixAndCasesEnvs(str) {
  if (!str || !str.includes("\\begin{")) return str;
  str = str.replace(/\\begin\{cases\}([\s\S]*?)\\end\{cases\}/g, (_, body) => {
    const rows = body.split(/\n|\\\\/).map(r => r.trim()).filter(Boolean).map(r =>
      r.replace(/\\&/g, "\uE001").replace(/&/g, "   ").replace(/\uE001/g, "&").trim()
    );
    if (rows.length === 0) return "";
    if (rows.length === 1) return `{ ${rows[0]}`;
    return rows.map((r, idx) => {
      if (idx === 0) return `⎧ ${r}`;
      if (idx === rows.length - 1) return `⎩ ${r}`;
      return `⎨ ${r}`;
    }).join("\n");
  });

  const bracketPairs = {
    pmatrix: { single: ["(", ")"], top: ["⎛", "⎞"], mid: ["⎜", "⎟"], bot: ["⎝", "⎠"] },
    bmatrix: { single: ["[", "]"], top: ["⎡", "⎤"], mid: ["⎢", "⎥"], bot: ["⎣", "⎦"] },
    Bmatrix: { single: ["{", "}"], top: ["⎧", "⎫"], mid: ["⎨", "⎬"], bot: ["⎩", "⎭"] },
    vmatrix: { single: ["|", "|"], top: ["|", "|"], mid: ["|", "|"], bot: ["|", "|"] },
    Vmatrix: { single: ["‖", "‖"], top: ["‖", "‖"], mid: ["‖", "‖"], bot: ["‖", "‖"] },
    matrix:  { single: ["", ""],   top: ["", ""],   mid: ["", ""],   bot: ["", ""] },
  };
  return str.replace(/\\begin\{(pmatrix|bmatrix|Bmatrix|vmatrix|Vmatrix|matrix)\}([\s\S]*?)\\end\{\1\}/g, (_, kind, body) => {
    const br = hasOwnProp(bracketPairs, kind) ? bracketPairs[kind] : bracketPairs.bmatrix;
    const rows = body.split(/\n|\\\\/).map(r => r.trim()).filter(Boolean).map(r =>
      r.replace(/\\&/g, "\uE001").split("&").map(c => c.replace(/\uE001/g, "&").trim()).join("   ")
    );
    if (rows.length === 0) return "";
    if (rows.length === 1) {
      return br.single[0] ? `${br.single[0]} ${rows[0]} ${br.single[1]}` : rows[0];
    }
    return rows.map((r, idx) => {
      const pair = idx === 0 ? br.top : (idx === rows.length - 1 ? br.bot : br.mid);
      return pair[0] ? `${pair[0]} ${r} ${pair[1]}` : r;
    }).join("\n");
  });
}

function cleanMathExpr(str) {
  if (!str) return "";
  str = formatMatrixAndCasesEnvs(str);
  str = str.replace(/\\\\/g, "\n");
  str = unwrapTextAndFontCommands(str);
  str = replaceMathFontCommands(str, true);
  if (str.includes("\\")) {
    str = unwrapTextAndFontCommands(str);
  }
  str = replaceUnderOverBraces(str);
  str = replaceExtensibleArrows(str);
  str = str.replace(/\\tag\*?\{([^{}]*)\}/g, " ($1)");
  str = str.replace(/[ \t]*\\label\s*\{([^{}]*)\}/g, "");
  str = str.replace(/\\(?:begin|end)\{(?:aligned|align\*?|matrix|bmatrix|pmatrix|vmatrix|Vmatrix|Bmatrix|cases|split|gather\*?|multline\*?|array|equation\*?|subequations)\}(?:\{[^{}]*\})?/g, "");
  str = str.replace(/\\&/g, "\uE001").replace(/&\s*=/g, "=").replace(/&/g, " ").replace(/\uE001/g, "&");
  str = replaceStructuralMathCommands(str);
  str = cleanSizingAndDelimiters(str, true);
  str = replaceSymbolsSinglePass(str);
  if (str.includes("\\")) {
    str = replaceMathFontCommands(str, true);
  }
  str = str.replace(/\^\{([^{}]+)\}/g, (_, chars) => convertSupGroup(chars));
  str = str.replace(/\^([0-9a-zA-Z+\-*⊤∘′∗])/g, (_, c) => supMap[c] || `⁽${c}⁾`);
  str = str.replace(/_\{([^{}]+)\}/g, (_, chars) => convertSubGroup(chars));
  str = str.replace(/_([0-9a-zA-Zβγρφχ])/g, (_, c) => subMap[c] || `₍${c}₎`);
  return str.trim();
}

function processBareLatexSymbols(text) {
  if (!text || !text.includes("\\")) return text;
  text = unwrapTextAndFontCommands(text);
  text = replaceMathFontCommands(text, false);
  if (text.includes("\\")) {
    text = unwrapTextAndFontCommands(text);
  }
  text = replaceUnderOverBraces(text);
  text = replaceExtensibleArrows(text);
  text = replaceStructuralMathCommands(text);
  text = cleanSizingAndDelimiters(text, false);
  text = replaceSymbolsSinglePass(text);
  if (text.includes("\\")) {
    text = replaceMathFontCommands(text, false);
  }
  text = replaceBareOperatorLimits(text);
  return text;
}

const katexRenderCache = new Map();
const KATEX_CACHE_LIMIT = 1200;

const TOP_LEVEL_MATH_ENV_NAMES = new Set([
  "equation", "equation*",
  "align", "align*", "aligned",
  "alignat", "alignat*", "alignedat",
  "gather", "gather*", "gathered",
  "multline", "multline*",
  "flalign", "flalign*",
  "eqnarray", "eqnarray*",
  "subequations", "split",
  "cases", "dcases", "rcases",
  "matrix", "pmatrix", "bmatrix", "Bmatrix", "vmatrix", "Vmatrix", "smallmatrix"
]);

function matchTopLevelMathEnvOpen(trimmed) {
  if (!trimmed || !trimmed.startsWith("\\begin{")) return null;
  const closeBrace = trimmed.indexOf("}", 7);
  if (closeBrace <= 7) return null;
  const envName = trimmed.slice(7, closeBrace).trim();
  return TOP_LEVEL_MATH_ENV_NAMES.has(envName) ? envName : null;
}

function countMathEnvDelta(line, envName) {
  if (!line || !envName || !line.includes(envName)) return 0;
  const openToken = `\\begin{${envName}}`;
  const closeToken = `\\end{${envName}}`;
  let delta = 0;
  let idx = 0;
  while ((idx = line.indexOf(openToken, idx)) !== -1) {
    delta++;
    idx += openToken.length;
  }
  idx = 0;
  while ((idx = line.indexOf(closeToken, idx)) !== -1) {
    delta--;
    idx += closeToken.length;
  }
  return delta;
}

function stripSingleOuterMathDelimiter(raw, allowSingleDollar = false) {
  let s = String(raw || "").trim();
  if (!s) return "";
  if (s.startsWith("$$") && s.endsWith("$$") && s.length > 4 && !s.slice(2, -2).includes("$$")) {
    return s.slice(2, -2).trim();
  }
  if (s.startsWith("\\[") && s.endsWith("\\]") && s.length > 4 && !s.slice(2, -2).includes("\\]")) {
    return s.slice(2, -2).trim();
  }
  if (s.startsWith("\\(") && s.endsWith("\\)") && s.length > 4 && !s.slice(2, -2).includes("\\)")) {
    return s.slice(2, -2).trim();
  }
  if (allowSingleDollar && s.startsWith("$") && s.endsWith("$") && !s.startsWith("$$") && s.length > 2) {
    const inner = s.slice(1, -1);
    let hasUnescapedDollar = false;
    for (let i = 0; i < inner.length; i++) {
      if (inner[i] === "$" && !isEscapedAt(inner, i)) {
        hasUnescapedDollar = true;
        break;
      }
    }
    if (!hasUnescapedDollar) {
      return inner.trim();
    }
  }
  return s;
}

function sanitizeLatexForKatex(latex) {
  let s = stripSingleOuterMathDelimiter(latex, false);
  if (!s) return "";
  if (s.includes("\\label")) {
    s = s.replace(/[ \t]*\\label\s*\{[^{}]*\}/g, "");
  }
  if (s.includes("subequations")) {
    s = s.replace(/\\(?:begin|end)\{subequations\}/g, "");
  }
  if (s.includes("multline")) {
    s = s.replace(/\\begin\{multline\}/g, "\\begin{gather}")
      .replace(/\\end\{multline\}/g, "\\end{gather}")
      .replace(/\\begin\{multline\*\}/g, "\\begin{gather*}")
      .replace(/\\end\{multline\*\}/g, "\\end{gather*}");
  }
  if (s.includes("flalign")) {
    s = s.replace(/\\begin\{flalign\}/g, "\\begin{align}")
      .replace(/\\end\{flalign\}/g, "\\end{align}")
      .replace(/\\begin\{flalign\*\}/g, "\\begin{align*}")
      .replace(/\\end\{flalign\*\}/g, "\\end{align*}");
  }
  if (s.includes("eqnarray")) {
    s = s.replace(/\\begin\{eqnarray\*?\}/g, "\\begin{aligned}")
      .replace(/\\end\{eqnarray\*?\}/g, "\\end{aligned}");
  }
  if (s.includes("\\mathbbm") || s.includes("\\mathds")) {
    s = s.replace(/\\(?:mathbbm(?:ss|tt)?|mathds)(?![A-Za-z])/g, "\\mathbb");
  }
  if (s.includes("\\mathbfcal")) {
    s = s.replace(/\\mathbfcal(?![A-Za-z])/g, "\\mathcal");
  }
  if (s.includes("\\eqref")) {
    s = s.replace(/\\eqref\{([^{}]*)\}/g, "(\\text{$1})");
  }
  return s.trim();
}

const LATEX_DOCUMENT_SIGNAL_RE = /\\(?:documentclass|usepackage|title|author|date|maketitle|tableofcontents|bibliography|bibliographystyle|addbibresource|input|include|chapter|section|subsection|subsubsection|paragraph|newcommand|renewcommand|DeclareMathOperator|newtheorem|includegraphics|caption|footnote|href|url)\b|\\begin\{(?:document|itemize|enumerate|description|figure|table|tabular\*?|tabularx|longtable|tikzpicture|pgfpicture|circuitikz|algorithm|algorithmic|algorithm2e|lstlisting|minted|verbatim|abstract|theorem|lemma|proposition|corollary|definition|remark|example|proof|frame|center|minipage|quote|quotation|thebibliography)\}/;

const LATEX_RAW_NON_MATH_ENV_NAMES = new Set([
  "tikzpicture", "pgfpicture", "circuitikz",
  "algorithm", "algorithmic", "algorithm2e",
  "lstlisting", "minted", "verbatim",
  "tabular", "tabular*", "tabularx", "longtable",
  "thebibliography"
]);

const LATEX_CALLOUT_ENV_TITLES = {
  abstract: "Abstract",
  theorem: "Theorem",
  lemma: "Lemma",
  proposition: "Proposition",
  corollary: "Corollary",
  definition: "Definition",
  remark: "Remark",
  example: "Example",
  assumption: "Assumption",
  claim: "Claim",
  proof: "Proof",
  quote: "",
  quotation: ""
};

function hasRenderableLatexMath(code) {
  if (!code) return false;
  if (code.includes("$$") || code.includes("\\[") || code.includes("\\(")) return true;
  if (/\\begin\{(?:equation|align|aligned|alignat|alignedat|gather|gathered|multline|flalign|eqnarray|subequations|split|cases|dcases|rcases|matrix|pmatrix|bmatrix|Bmatrix|vmatrix|Vmatrix|smallmatrix|displaymath)\*?\}/.test(code)) {
    return true;
  }
  let foundInline = false;
  extractInlineMathSpans(code, () => {
    foundInline = true;
    return "";
  });
  return foundInline;
}

function classifyLatexCodeBlock(rawCode) {
  const trimmed = String(rawCode || "").trim();
  if (!trimmed) return { kind: "plainCode", latex: "" };

  const hasDocSignals = LATEX_DOCUMENT_SIGNAL_RE.test(trimmed);
  if (hasDocSignals) {
    return hasRenderableLatexMath(trimmed)
      ? { kind: "documentWithMath", latex: "" }
      : { kind: "plainCode", latex: "" };
  }

  // Strip leading/trailing pure comment lines for pure-formula detection
  const nonCommentLines = trimmed.split("\n").filter((ln) => !ln.trim().startsWith("%"));
  const body = nonCommentLines.join("\n").trim();
  if (!body) return { kind: "plainCode", latex: "" };

  // Wrapped by a single outer display/inline delimiter (e.g. $$...$$ or \[...\])
  const strippedOuter = stripSingleOuterMathDelimiter(body, true);
  if (strippedOuter !== body) {
    // Ensure there are no remaining unescaped $ signs inside (which would indicate prose + multiple $...$ spans)
    let hasInnerDollar = false;
    for (let i = 0; i < strippedOuter.length; i++) {
      if (strippedOuter[i] === "$" && !isEscapedAt(strippedOuter, i)) {
        hasInnerDollar = true;
        break;
      }
    }
    if (!hasInnerDollar && strippedOuter.trim()) {
      return { kind: "pureFormula", latex: strippedOuter.trim() };
    }
    return hasRenderableLatexMath(trimmed)
      ? { kind: "documentWithMath", latex: "" }
      : { kind: "plainCode", latex: "" };
  }

  // Contains unescaped $ or \( or \[ inside (prose + inline/display math mix, or multiple $$ blocks)
  let hasUnescapedDollar = false;
  for (let i = 0; i < body.length; i++) {
    if (body[i] === "$" && !isEscapedAt(body, i)) {
      hasUnescapedDollar = true;
      break;
    }
  }
  if (hasUnescapedDollar || body.includes("\\(") || body.includes("\\[")) {
    return hasRenderableLatexMath(trimmed)
      ? { kind: "documentWithMath", latex: "" }
      : { kind: "plainCode", latex: "" };
  }

  // Starts with a top-level math environment or contains pure LaTeX math expressions
  const firstEnv = matchTopLevelMathEnvOpen(body.split("\n")[0].trim());
  if (firstEnv) {
    return { kind: "pureFormula", latex: body };
  }

  // Standalone LaTeX math snippet (no $ delimiters, no doc structure, has LaTeX/math syntax)
  const hasMathSyntax = /\\[a-zA-Z]+|[_^{}=<>+\-]/.test(body);
  if (hasMathSyntax && !/\\begin\{[a-zA-Z*]+\}/.test(body)) {
    return { kind: "pureFormula", latex: body };
  }

  return hasRenderableLatexMath(trimmed)
    ? { kind: "documentWithMath", latex: "" }
    : { kind: "plainCode", latex: "" };
}

function stripLatexLineComments(str) {
  if (!str || !str.includes("%")) return str;
  const lines = str.split("\n");
  return lines.map((line) => {
    for (let i = 0; i < line.length; i++) {
      if (line[i] === "%" && !isEscapedAt(line, i)) {
        return line.slice(0, i);
      }
    }
    return line;
  }).join("\n");
}

function readBalancedBraces(str, openIdx) {
  if (openIdx < 0 || openIdx >= str.length || str[openIdx] !== "{") return null;
  let depth = 0;
  for (let i = openIdx; i < str.length; i++) {
    const ch = str[i];
    if (ch === "\\" && i + 1 < str.length) {
      i++;
      continue;
    }
    if (ch === "{") depth++;
    else if (ch === "}") {
      depth--;
      if (depth === 0) {
        return { content: str.slice(openIdx + 1, i), endIdx: i + 1 };
      }
    }
  }
  return null;
}

function replaceLatexCommandOneArg(str, cmdPattern, formatter) {
  const re = new RegExp(`\\\\(?:${cmdPattern})\\*?(?:\\[[^\\]]*\\])?\\s*\\{`, "g");
  let out = "";
  let cursor = 0;
  let m;
  while ((m = re.exec(str)) !== null) {
    if (m.index > cursor) out += str.slice(cursor, m.index);
    const braceStart = re.lastIndex - 1;
    const parsed = readBalancedBraces(str, braceStart);
    if (!parsed) {
      out += m[0];
      cursor = re.lastIndex;
      continue;
    }
    out += formatter(parsed.content, m[0]);
    cursor = parsed.endIdx;
    re.lastIndex = parsed.endIdx;
  }
  if (cursor < str.length) out += str.slice(cursor);
  return out;
}

function replaceLatexHrefCommand(str) {
  const re = /\\href\s*\{/g;
  let out = "";
  let cursor = 0;
  let m;
  while ((m = re.exec(str)) !== null) {
    if (m.index > cursor) out += str.slice(cursor, m.index);
    const first = readBalancedBraces(str, re.lastIndex - 1);
    if (!first) {
      out += m[0];
      cursor = re.lastIndex;
      continue;
    }
    let nextPos = first.endIdx;
    while (nextPos < str.length && /\s/.test(str[nextPos])) nextPos++;
    const second = readBalancedBraces(str, nextPos);
    if (!second) {
      out += str.slice(m.index, first.endIdx);
      cursor = first.endIdx;
      re.lastIndex = first.endIdx;
      continue;
    }
    const url = first.content.trim();
    const label = second.content.trim() || url;
    out += isSafeURL(url) ? `[${label}](${url})` : label;
    cursor = second.endIdx;
    re.lastIndex = second.endIdx;
  }
  if (cursor < str.length) out += str.slice(cursor);
  return out;
}

function extractLatexHeaderField(preamble, cmdName) {
  const re = new RegExp(`\\\\${cmdName}(?:\\[[^\\]]*\\])?\\s*\\{`);
  const m = preamble.match(re);
  if (!m) return "";
  const openIdx = m.index + m[0].length - 1;
  const parsed = readBalancedBraces(preamble, openIdx);
  if (!parsed) return "";
  return parsed.content
    .replace(/\\\\/g, " ")
    .replace(/\\(?:textbf|textit|emph|texttt|textsc|Large|large|huge|bf|it)\b/g, "")
    .replace(/[{}]/g, "")
    .replace(/\s+/g, " ")
    .trim();
}

function safeBacktickFenceFor(content) {
  let maxRun = 2;
  const matches = String(content || "").match(/`+/g);
  if (matches) {
    for (const run of matches) {
      if (run.length > maxRun) maxRun = run.length;
    }
  }
  return "`".repeat(maxRun + 1);
}

function convertLatexDocumentToMarkdown(rawTex) {
  const normalized = String(rawTex || "").replace(/\r\n/g, "\n").replace(/\r/g, "\n");
  if (!normalized.trim()) return "";

  let preamble = "";
  let body = normalized;
  const docStartMatch = normalized.match(/\\begin\{document\}/);
  if (docStartMatch) {
    preamble = normalized.slice(0, docStartMatch.index).trim();
    const afterStart = normalized.slice(docStartMatch.index + docStartMatch[0].length);
    const docEndMatch = afterStart.match(/\\end\{document\}/);
    body = docEndMatch ? afterStart.slice(0, docEndMatch.index) : afterStart;
  }

  const outParts = [];
  if (preamble) {
    const safePreamble = preamble
      .split("\n")
      .map((ln) => {
        const t = ln.trim();
        return (t === "---" || t === "...") ? `% ${t}` : ln;
      })
      .join("\n");
    outParts.push(`---\n${safePreamble}\n---`);

    const title = extractLatexHeaderField(preamble, "title");
    const author = extractLatexHeaderField(preamble, "author");
    const date = extractLatexHeaderField(preamble, "date");
    if (title) outParts.push(`# ${title}`);
    const metaParts = [];
    if (author) metaParts.push(author);
    if (date && date !== "\\today") metaParts.push(date);
    if (metaParts.length) outParts.push(`*${metaParts.join(" · ")}*`);
  }

  // 1. Protect raw non-KaTeX environments (tikz, tabular, verbatim, algorithm, etc.)
  const stashedBlocks = [];
  const stashBlock = (mdBlock) => {
    const idx = stashedBlocks.length;
    stashedBlocks.push(mdBlock);
    return `\n\n\uE030TEXBLK${idx}\uE031\n\n`;
  };

  body = body.replace(
    /\\begin\{(tikzpicture|pgfpicture|circuitikz|algorithm|algorithmic|algorithm2e|lstlisting|minted|verbatim|tabular\*?|tabularx|longtable|thebibliography)\}([\s\S]*?)\\end\{\1\}/g,
    (fullMatch, envName) => {
      const fence = safeBacktickFenceFor(fullMatch);
      const lang = (envName === "verbatim" || envName === "lstlisting" || envName === "minted") ? "text" : "tex-raw";
      return stashBlock(`${fence}${lang}\n${fullMatch.trim()}\n${fence}`);
    }
  );

  // 2. Strip unescaped % comments from non-verbatim body
  body = stripLatexLineComments(body);

  // 3. Protect display math environments and $$...$$ / \[...\]
  body = body.replace(/\\begin\{displaymath\}([\s\S]*?)\\end\{displaymath\}/g, (_, inner) => {
    const t = String(inner || "").trim();
    return t ? stashBlock(`$$\n${t}\n$$`) : "";
  });

  body = body.replace(
    /\\begin\{(subequations|equation\*?|align\*?|aligned|alignat\*?|alignedat|gather\*?|gathered|multline\*?|flalign\*?|eqnarray\*?|split)\}([\s\S]*?)\\end\{\1\}/g,
    (fullMatch) => {
      const t = fullMatch.trim();
      return t ? stashBlock(`$$\n${t}\n$$`) : "";
    }
  );

  body = body.replace(/\$\$((?:(?!\$\$)[\s\S])+?)\$\$/g, (_, inner) => {
    const t = String(inner || "").trim();
    return t ? stashBlock(`$$\n${t}\n$$`) : "";
  });

  body = body.replace(/\\\[((?:(?!\\\])[\s\S])+?)\\\]/g, (_, inner) => {
    const t = String(inner || "").trim();
    return t ? stashBlock(`$$\n${t}\n$$`) : "";
  });

  // 4. Protect inline math ($...$ and \(...\)) before prose conversions
  const stashedInline = [];
  const stashInline = (raw) => {
    const idx = stashedInline.length;
    stashedInline.push(raw);
    return `\uE032TEXINL${idx}\uE033`;
  };
  body = extractInlineMathSpans(body, (inner, isDisplay) => {
    const t = String(inner || "").trim();
    if (!t) return "";
    return isDisplay ? stashBlock(`$$\n${t}\n$$`) : stashInline(`$${t}$`);
  });

  // 5. Convert LaTeX prose structures to clean Markdown
  // Unwrap figure/table/center/minipage wrappers while keeping captions and body
  body = body.replace(/\\(?:begin|end)\{(?:figure\*?|table\*?|center|flushleft|flushright|minipage|document)\}(?:\[[^\]]*\])?(?:\{[^{}]*\})?/g, "\n");

  // Semantic callout/quote environments -> Markdown blockquotes
  body = body.replace(
    /\\begin\{(abstract|theorem|lemma|proposition|corollary|definition|remark|example|assumption|claim|proof|quote|quotation)\}(?:\[([^\]]*)\])?([\s\S]*?)\\end\{\1\}/gi,
    (_, envRaw, optTitle, inner) => {
      const key = String(envRaw || "").toLowerCase();
      const baseTitle = LATEX_CALLOUT_ENV_TITLES[key] || envRaw;
      const heading = baseTitle
        ? (optTitle && optTitle.trim() ? `**${baseTitle} (${optTitle.trim()})**` : `**${baseTitle}**`)
        : "";
      const innerLines = String(inner || "").trim().split("\n");
      const quoted = [];
      if (heading) quoted.push(`> ${heading}`);
      for (const ln of innerLines) {
        const t = ln.trim();
        if (t.startsWith("\uE030TEXBLK")) {
          while (quoted.length && (quoted[quoted.length - 1] === ">" || quoted[quoted.length - 1] === "")) {
            quoted.pop();
          }
          if (quoted.length) quoted.push("");
          quoted.push(t);
          quoted.push("");
        } else if (t) {
          quoted.push(`> ${t}`);
        } else if (quoted.length && quoted[quoted.length - 1].startsWith("> ")) {
          quoted.push(">");
        }
      }
      while (quoted.length && (quoted[quoted.length - 1] === ">" || quoted[quoted.length - 1] === "")) {
        quoted.pop();
      }
      return `\n\n${quoted.join("\n")}\n\n`;
    }
  );

  // Lists (itemize / enumerate / description)
  const convertListEnv = (src, envName) => {
    const re = new RegExp(`\\\\begin\\{${envName}\\}(?:\\[[^\\]]*\\])?([\\s\\S]*?)\\\\end\\{${envName}\\}`, "g");
    return src.replace(re, (_, inner) => {
      const chunks = String(inner || "").split(/\\item(?:\[([^\]]*)\])?\s*/);
      if (chunks.length <= 1) return inner;
      const lines = [];
      let itemNum = 1;
      for (let idx = 1; idx < chunks.length; idx += 2) {
        const label = (chunks[idx] || "").trim();
        const itemBody = (chunks[idx + 1] || "").trim().replace(/\n+/g, " ");
        if (!itemBody && !label) continue;
        if (envName === "enumerate") {
          lines.push(`${itemNum++}. ${label ? `**${label}** ` : ""}${itemBody}`);
        } else {
          lines.push(`- ${label ? `**${label}** ` : ""}${itemBody}`);
        }
      }
      return lines.length ? `\n\n${lines.join("\n")}\n\n` : "";
    });
  };
  for (let pass = 0; pass < 3; pass++) {
    const prev = body;
    body = convertListEnv(body, "itemize");
    body = convertListEnv(body, "enumerate");
    body = convertListEnv(body, "description");
    if (body === prev) break;
  }

  // Strip no-op layout commands
  body = body
    .replace(/\\(?:maketitle|tableofcontents|listoffigures|listoftables|newpage|clearpage|cleardoublepage|pagebreak|noindent|smallskip|medskip|bigskip|hfill|vfill|centering|raggedright|raggedleft|appendix|frontmatter|mainmatter|backmatter)\b/g, "")
    .replace(/\\(?:label|vspace\*?|hspace\*?|phantom|thispagestyle|pagestyle|bibliographystyle|bibliography|addbibresource|setcounter|addtocounter|setlength|newtheorem)\s*(?:\[[^\]]*\])?(?:\{[^{}]*\})+/g, "")
    .replace(/\\includegraphics(?:\[[^\]]*\])?\{([^{}]*)\}/g, (_, imgPath) => `\`[Image: ${String(imgPath || "").trim()}]\``);

  // Headings
  body = replaceLatexCommandOneArg(body, "part|chapter", (t) => `\n\n# ${t.trim()}\n\n`);
  body = replaceLatexCommandOneArg(body, "section", (t) => `\n\n## ${t.trim()}\n\n`);
  body = replaceLatexCommandOneArg(body, "subsection", (t) => `\n\n### ${t.trim()}\n\n`);
  body = replaceLatexCommandOneArg(body, "subsubsection", (t) => `\n\n#### ${t.trim()}\n\n`);
  body = replaceLatexCommandOneArg(body, "paragraph|subparagraph", (t) => `\n\n**${t.trim()}**\n\n`);

  // Inline formatting & links (2 passes for simple nesting like \textbf{\emph{x}})
  body = replaceLatexHrefCommand(body);
  for (let pass = 0; pass < 2; pass++) {
    body = replaceLatexCommandOneArg(body, "textbf|bf", (t) => `**${t}**`);
    body = replaceLatexCommandOneArg(body, "textit|emph|it", (t) => `*${t}*`);
    body = replaceLatexCommandOneArg(body, "texttt", (t) => `\`${t}\``);
    body = replaceLatexCommandOneArg(body, "underline", (t) => `<u>${t}</u>`);
    body = replaceLatexCommandOneArg(body, "caption", (t) => `\n\n*${t.trim()}*\n\n`);
    body = replaceLatexCommandOneArg(body, "url", (t) => {
      const u = t.trim();
      return isSafeURL(u) ? `[${u}](${u})` : `\`${u}\``;
    });
    body = replaceLatexCommandOneArg(body, "cite[pt]?|textcite|parencite|autocite", (t) => `[${t.trim()}]`);
    body = replaceLatexCommandOneArg(body, "eqref", (t) => `(${t.trim()})`);
    body = replaceLatexCommandOneArg(body, "ref|pageref|autoref|cref|Cref", (t) => `[${t.trim()}]`);
    body = replaceLatexCommandOneArg(body, "footnote", (t) => ` (${t.trim()})`);
  }

  // Escaped LaTeX prose punctuation & typography
  body = body
    .replace(/\\([%&_#{}])/g, "$1")
    .replace(/\\textbackslash\b/g, "\\")
    .replace(/\\~/g, "~")
    .replace(/~/g, " ")
    .replace(/---/g, "—")
    .replace(/--/g, "–")
    .replace(/``/g, "“")
    .replace(/''/g, "”")
    .replace(/\\\\(?:\[[^\]]*\])?/g, "\n");

  // Restore inline math and block placeholders
  body = body.replace(/\uE032TEXINL(\d+)\uE033/g, (_, idxStr) => stashedInline[Number(idxStr)] || "");
  body = body.replace(/\uE030TEXBLK(\d+)\uE031/g, (_, idxStr) => stashedBlocks[Number(idxStr)] || "");

  body = body.replace(/\n{3,}/g, "\n\n").trim();
  if (body) outParts.push(body);
  return outParts.join("\n\n").trim();
}

if (typeof window !== "undefined") {
  window.convertLatexDocumentToMarkdown = convertLatexDocumentToMarkdown;
  window.classifyLatexCodeBlock = classifyLatexCodeBlock;
}

function renderKatexMarkup(latex, displayMode) {
  const raw = sanitizeLatexForKatex(latex);
  if (!raw) return null;
  const katexObj = typeof katex !== "undefined"
    ? katex
    : (typeof window !== "undefined" ? window.katex : null);
  if (!katexObj || typeof katexObj.renderToString !== "function") return null;
  const cacheKey = (displayMode ? "D:" : "I:") + raw;
  if (katexRenderCache.has(cacheKey)) {
    const hit = katexRenderCache.get(cacheKey);
    // Refresh LRU order so active conversations stay hot across tab/session switches.
    katexRenderCache.delete(cacheKey);
    katexRenderCache.set(cacheKey, hit);
    return hit;
  }
  try {
    const rendered = katexObj.renderToString(raw, {
      displayMode: !!displayMode,
      throwOnError: true,
      strict: "ignore",
      trust: false,
      output: "htmlAndMathml",
      maxSize: 50,
      maxExpand: 300
    }).replace(/\r?\n/g, " ");
    if (katexRenderCache.size >= KATEX_CACHE_LIMIT) {
      const oldestKey = katexRenderCache.keys().next().value;
      katexRenderCache.delete(oldestKey);
    }
    katexRenderCache.set(cacheKey, rendered);
    return rendered;
  } catch (_) {
    return null;
  }
}

function buildDisplayMathBlockHtml(rawLatex) {
  const trimmed = String(rawLatex || "").trim();
  if (!trimmed) return "";
  const katexHtml = renderKatexMarkup(trimmed, true);
  if (katexHtml) {
    return `<div class="math-display-block katex-rendered">${katexHtml}</div>`;
  }
  const fallback = cleanMathExpr(trimmed);
  return fallback ? `<div class="math-display-block">${escapeHtml(fallback)}</div>` : "";
}

function buildInlineMathHtml(rawLatex, displayMode) {
  const trimmed = String(rawLatex || "").trim();
  if (!trimmed) return "";
  const katexHtml = renderKatexMarkup(trimmed, !!displayMode);
  if (katexHtml) {
    if (displayMode) {
      return `<div class="math-display-block katex-rendered">${katexHtml}</div>`;
    }
    return `<span class="math-inline katex-inline">${katexHtml}</span>`;
  }
  const fallback = cleanMathExpr(trimmed);
  if (displayMode) {
    return fallback ? `<div class="math-display-block">${escapeHtml(fallback)}</div>` : "";
  }
  return `<span class="math-inline">${escapeHtml(fallback)}</span>`;
}

function isEscapedAt(str, idx) {
  let backslashes = 0;
  for (let k = idx - 1; k >= 0 && str[k] === "\\"; k--) {
    backslashes++;
  }
  return (backslashes % 2) === 1;
}

function isLikelyCurrencyOrShellMath(inner, text, afterCloseIdx) {
  const nextChar = afterCloseIdx < text.length ? text[afterCloseIdx] : "";
  if (nextChar && nextChar >= "0" && nextChar <= "9") return true;
  if (/^\d[\d,.]*\s+/.test(inner) && !/[\\^_{}=<>+\-*/×÷±∑∫]/.test(inner)) {
    return true;
  }
  if (nextChar === "{" || nextChar === "_") return true;
  const hasLatexCommand = inner.includes("\\");
  if (nextChar && /[A-Za-z]/.test(nextChar)) {
    let k = afterCloseIdx;
    while (k < text.length && /[A-Za-z0-9_]/.test(text[k])) k++;
    const lowerToken = text.slice(afterCloseIdx, k).toLowerCase();
    const isEnglishMathSuffix = lowerToken === "s" || lowerToken === "th" || lowerToken === "st" || lowerToken === "nd" || lowerToken === "rd";
    if (!hasLatexCommand && !isEnglishMathSuffix) return true;
  }
  if (!hasLatexCommand) {
    if (/[/:="']$/.test(inner)) return true;
    if (/^\{[A-Za-z_][A-Za-z0-9_]*[^}]*\}.+/.test(inner)) return true;
    if (/^[A-Z_][A-Z0-9_]{1,}(?:[\s/:,;="']|[^\x00-\x7F])/.test(inner) && !/[\^<>+×÷±]/.test(inner)) {
      return true;
    }
  }
  return false;
}

function extractInlineMathSpans(text, onMath) {
  if (!text || (!text.includes("$") && !text.includes("\\(") && !text.includes("\\["))) {
    return text;
  }
  let out = "";
  let i = 0;
  const len = text.length;

  while (i < len) {
    // 1. Escaped delimiter \$
    if (text[i] === "\\" && i + 1 < len && text[i + 1] === "$") {
      out += "\\$";
      i += 2;
      continue;
    }

    // 2. \( ... \) inline math
    if (text[i] === "\\" && i + 1 < len && text[i + 1] === "(" && !isEscapedAt(text, i)) {
      let closeIdx = -1;
      for (let j = i + 2; j < len - 1; j++) {
        if (text[j] === "\\" && text[j + 1] === ")" && !isEscapedAt(text, j)) {
          closeIdx = j;
          break;
        }
      }
      if (closeIdx > i + 2) {
        const inner = text.slice(i + 2, closeIdx);
        if (inner.trim()) {
          out += onMath(inner, false);
          i = closeIdx + 2;
          continue;
        }
      }
    }

    // 3. \[ ... \] display math inside inline/blockquote context
    if (text[i] === "\\" && i + 1 < len && text[i + 1] === "[" && !isEscapedAt(text, i)) {
      let closeIdx = -1;
      for (let j = i + 2; j < len - 1; j++) {
        if (text[j] === "\\" && text[j + 1] === "]" && !isEscapedAt(text, j)) {
          closeIdx = j;
          break;
        }
      }
      if (closeIdx > i + 2) {
        const inner = text.slice(i + 2, closeIdx);
        if (inner.trim()) {
          out += onMath(inner, true);
          i = closeIdx + 2;
          continue;
        }
      }
    }

    // 4. $$ ... $$ display math inside inline/blockquote context
    if (text[i] === "$" && i + 1 < len && text[i + 1] === "$" && !isEscapedAt(text, i)) {
      let closeIdx = -1;
      for (let j = i + 2; j < len - 1; j++) {
        if (text[j] === "$" && text[j + 1] === "$" && !isEscapedAt(text, j)) {
          closeIdx = j;
          break;
        }
      }
      if (closeIdx > i + 2) {
        const inner = text.slice(i + 2, closeIdx);
        if (inner.trim()) {
          out += onMath(inner, true);
          i = closeIdx + 2;
          continue;
        }
      }
    }

    // 5. $ ... $ inline math (single-line, currency-safe)
    if (text[i] === "$" && !isEscapedAt(text, i) && (i + 1 < len && text[i + 1] !== "$")) {
      const prev = i > 0 ? text[i - 1] : "";
      const next = text[i + 1];
      const prevIsAlphaNum = prev && /[A-Za-z0-9]/.test(prev);
      if (!prevIsAlphaNum && !/\s/.test(next)) {
        let closeIdx = -1;
        for (let j = i + 1; j < len; j++) {
          if (text[j] === "\n") break;
          if (text[j] === "$" && !isEscapedAt(text, j)) {
            if (j + 1 < len && text[j + 1] === "$") break;
            if (j > i + 1 && !/\s/.test(text[j - 1])) {
              const candidate = text.slice(i + 1, j);
              if (!isLikelyCurrencyOrShellMath(candidate, text, j + 1)) {
                closeIdx = j;
              }
            }
            break;
          }
        }
        if (closeIdx > i + 1) {
          const inner = text.slice(i + 1, closeIdx);
          if (inner.trim()) {
            out += onMath(inner, false);
            i = closeIdx + 1;
            continue;
          }
        }
      }
    }

    out += text[i];
    i++;
  }
  return out;
}

function processMathSymbols(text) {
  if (!text) return "";
  if (!text.includes("\\") && !text.includes("$")) return text;

  const codeBlocks = [];
  text = text.replace(/```[a-zA-Z0-9_-]*\n[\s\S]*?```/g, m => {
    codeBlocks.push(m);
    return `XXAGYBLOCKTOKEN${codeBlocks.length - 1}XX`;
  });
  const inlineCodes = [];
  text = text.replace(/`[^`\n]+`/g, m => {
    inlineCodes.push(m);
    return `XXAGYINLINETOKEN${inlineCodes.length - 1}XX`;
  });

  text = extractInlineMathSpans(text, (inner) => cleanMathExpr(inner));
  text = processBareLatexSymbols(text);

  inlineCodes.forEach((c, idx) => {
    text = text.replace(`XXAGYINLINETOKEN${idx}XX`, c);
  });
  codeBlocks.forEach((c, idx) => {
    text = text.replace(`XXAGYBLOCKTOKEN${idx}XX`, c);
  });
  return text;
}

// --- Media & Image Handling ---

/**
 * Strips leading "file://" while normalizing RFC 8089 Windows drive URIs
 * ("file:///D:/a.png" -> "D:/a.png") instead of leaving a leading slash ("/D:/a.png").
 */
function stripFileSchemeForGateway(raw) {
  if (!raw || !/^file:\/\//i.test(raw)) return raw || "";
  let dropped = raw.slice(7);
  if (/^localhost[/\\]/i.test(dropped)) {
    dropped = dropped.slice(9);
  }
  if (/^[/\\][A-Za-z](?::|%3[Aa])/.test(dropped)) {
    return dropped.slice(1);
  }
  return dropped;
}

function normalizeMediaCascadeId(rawCascadeId) {
  const cid = String(rawCascadeId || "").trim();
  if (!cid || cid.startsWith("local_draft_") || cid.startsWith("draft_")) return "";
  return cid;
}

/**
 * Normalizes raw image paths/URIs into a URL loadable by the browser.
 * Converts local filesystem paths (/Users/..., file:///..., etc.) and workspace-relative paths
 * (images/foo.png) into /api/v1/files/raw, forwarding cascade_id when inside an active session.
 */
function resolveMediaRawUrl(rawPath, cascadeId) {
  if (!rawPath) return "";
  let clean = String(rawPath).trim();
  if (clean.startsWith("MEDIA:")) {
    clean = clean.slice(6).trim();
  }
  // Strip enclosing quotes, backticks, or brackets
  clean = clean.replace(/^[`"'<(\[]+|[`>"')\]]+$/g, "");
  
  if (clean.startsWith("data:image/") || clean.startsWith("blob:")) {
    return clean;
  }
  if (clean.startsWith("http://") || clean.startsWith("https://")) {
    return clean;
  }
  const resolvedCid = normalizeMediaCascadeId(
    cascadeId !== undefined
      ? cascadeId
      : (typeof activeCascadeId !== "undefined" ? activeCascadeId : "")
  );
  if (clean.startsWith("/api/v1/files/raw")) {
    if (!resolvedCid) return clean;
    try {
      const parsed = new URL(clean, "https://mgy.invalid");
      if (!parsed.searchParams.get("cascade_id")) {
        parsed.searchParams.set("cascade_id", resolvedCid);
        return `${parsed.pathname}?${parsed.searchParams.toString()}${parsed.hash || ""}`;
      }
    } catch (_) {}
    return clean;
  }
  clean = stripFileSchemeForGateway(clean);
  
  // C-1: Same-origin requests automatically transmit the HttpOnly session cookie (agy_dt).
  // Long-lived tokens are never appended to URL query parameters.
  const params = new URLSearchParams();
  params.set("uri", clean);
  if (resolvedCid) {
    params.set("cascade_id", resolvedCid);
  }
  return `/api/v1/files/raw?${params.toString()}`;
}

/**
 * Appends or replaces `?preview=<mode>` on gateway `/api/v1/files/raw` URLs.
 * Non-gateway, data:, blob:, or external URLs are returned unchanged.
 */
function withImagePreviewUrl(rawUrl, mode) {
  if (!rawUrl || !mode) return rawUrl || "";
  if (rawUrl.startsWith("data:") || rawUrl.startsWith("blob:")) return rawUrl;
  try {
    const parsed = new URL(rawUrl, window.location.origin);
    if (!parsed.pathname.endsWith("/api/v1/files/raw")) return rawUrl;
    parsed.searchParams.set("preview", mode);
    if (rawUrl.startsWith("/")) {
      return `${parsed.pathname}?${parsed.searchParams.toString()}${parsed.hash || ""}`;
    }
    return parsed.toString();
  } catch (_) {
    return rawUrl;
  }
}
window.withImagePreviewUrl = withImagePreviewUrl;

/**
 * Returns gateway chat-bubble thumbnail URL (`?preview=thumb`) for local files.
 */
function resolveThumbnailRawUrl(originalPath, cascadeId) {
  if (!originalPath) return "";
  const rawUrl = resolveMediaRawUrl(originalPath, cascadeId);
  return withImagePreviewUrl(rawUrl, "thumb");
}

/**
 * Extracts a readable filename from an image path/URI.
 */
function extractImageFileName(rawPath) {
  if (!rawPath) return _mdT("图片");
  let clean = String(rawPath).trim();
  if (clean.startsWith("MEDIA:")) clean = clean.slice(6).trim();
  clean = clean.replace(/^[`"'<(\[]+|[`>"')\]]+$/g, "");
  clean = stripFileSchemeForGateway(clean);
  if (clean.includes("#")) clean = clean.split("#")[0];
  if (clean.includes("?")) clean = clean.split("?")[0];
  const parts = clean.split(/[/\\]/);
  const last = parts.pop() || "";
  return last || _mdT("图片");
}

/**
 * Checks if a URL or filename points to an image.
 */
function isImageResource(url) {
  if (!url) return false;
  const clean = url.split("#")[0].split("?")[0].toLowerCase();
  return clean.endsWith(".png") || clean.endsWith(".jpg") || clean.endsWith(".jpeg") ||
         clean.endsWith(".webp") || clean.endsWith(".gif") || clean.endsWith(".svg") ||
         clean.endsWith(".bmp") || clean.endsWith(".ico") || clean.startsWith("data:image/");
}
window.isImageResource = isImageResource;

function isPreviewableDocumentResource(url) {
  if (!url) return false;
  const clean = url.split("?")[0].split("#")[0].toLowerCase();
  const docExts = [
    ".pdf", ".pptx", ".ppt", ".key", ".docx", ".doc", ".xlsx", ".xls",
    ".numbers", ".pages", ".mp4", ".mov", ".m4v", ".webm", ".avi", ".mkv", ".3gp",
    ".mp3", ".m4a", ".wav", ".aac", ".flac", ".ogg", ".oga", ".opus", ".amr", ".caf", ".wma",
    ".zip", ".tar", ".gz"
  ];
  return docExts.some(ext => clean.endsWith(ext));
}

function compactHtmlTemplate(html) {
  return String(html || "")
    .replace(/>\s+</g, "><")
    .replace(/\s*\n\s*/g, " ")
    .trim();
}

/**
 * Generates the HTML for an image thumbnail card.
 */
function buildImageThumbnailCard(originalPath, thumbPath, altText) {
  if (!originalPath) return "";
  const origRawUrl = resolveMediaRawUrl(originalPath);
  const isGatewayRaw = origRawUrl.includes("/api/v1/files/raw");
  const previewFullUrl = isGatewayRaw ? withImagePreviewUrl(origRawUrl, "1") : origRawUrl;
  const fallbackThumbUrl = thumbPath ? resolveMediaRawUrl(thumbPath) : "";
  const bubbleThumbUrl = isGatewayRaw
    ? withImagePreviewUrl(origRawUrl, "thumb")
    : (fallbackThumbUrl || origRawUrl);
  const fileName = extractImageFileName(originalPath);
  const alt = altText ? altText.trim() : fileName;
  const origAttr = protectMdAttr(escapeHtml(previewFullUrl));
  const thumbAttr = protectMdAttr(escapeHtml(bubbleThumbUrl));
  const fallbackAttr = protectMdAttr(escapeHtml(fallbackThumbUrl));
  const titleAttr = protectMdAttr(escapeHtml(fileName));
  const altAttr = protectMdAttr(escapeHtml(alt));
  const viewImgAria = protectMdAttr(escapeHtml(_mdT(`查看图片 ${fileName}`)));

  return compactHtmlTemplate(`
    <div class="image-thumb-card" 
         data-action="open-lightbox" 
         data-original-url="${origAttr}" 
         data-thumb-url="${thumbAttr}" 
         data-fallback-url="${fallbackAttr}"
         data-title="${titleAttr}" 
         data-alt="${altAttr}"
         tabindex="0"
         role="button"
         aria-label="${viewImgAria}">
      <div class="image-thumb-media">
        <img src="${thumbAttr}" 
             data-fallback-src="${fallbackAttr}"
             data-original-src="${origAttr}" 
             alt="${altAttr}" 
             class="image-thumb-img" 
             loading="lazy" />
        <div class="image-thumb-spinner">
          <div class="ios-spinner small"></div>
        </div>
        <div class="image-thumb-error">
          <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <rect x="3" y="3" width="18" height="18" rx="2" ry="2"></rect>
            <circle cx="8.5" cy="8.5" r="1.5"></circle>
            <polyline points="21 15 16 10 5 21"></polyline>
          </svg>
          <span>${escapeHtml(_mdT("无法加载图片"))}</span>
        </div>
      </div>
      <div class="image-thumb-bar">
        <div class="image-thumb-meta">
          <span class="image-thumb-name" title="${titleAttr}">${escapeHtml(fileName)}</span>
          <span class="image-thumb-dimensions"></span>
          <span class="image-thumb-badge hidden">${escapeHtml(_mdT("长图"))}</span>
        </div>
        <div class="image-thumb-zoom-pill">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="11" cy="11" r="8"></circle>
            <line x1="21" y1="21" x2="16.65" y2="16.65"></line>
            <line x1="11" y1="8" x2="11" y2="14"></line>
            <line x1="8" y1="11" x2="14" y2="11"></line>
          </svg>
          <span>${escapeHtml(_mdT("放大查看"))}</span>
        </div>
      </div>
    </div>
  `);
}

let agentEmbedSeq = 0;
const agentEmbedContentCache = new Map();
const AGENT_EMBED_CACHE_TTL_MS = 30000;

function parseMcpEmbedNamespace(rawSrc) {
  const s = String(rawSrc || "").trim();
  const m = s.match(/^(ui|mcp):\/\/([^/?#]*)([^?#]*)(\?[^#]*)?/i);
  if (!m) return null;
  const host = (m[2] || "").trim();
  const query = m[4] ? new URLSearchParams(m[4].slice(1)) : null;
  const explicitServerName = (query && (query.get("serverName") || query.get("server") || "").trim()) || "";
  const serverName = explicitServerName || host;
  return { scheme: m[1].toLowerCase(), explicitServerName, serverName, host, appUri: s };
}
window.parseMcpEmbedNamespace = parseMcpEmbedNamespace;

function resolveAgentEmbedCard(cardOrTrigger) {
  if (!cardOrTrigger) return null;
  if (typeof cardOrTrigger === "string") {
    return document.getElementById(cardOrTrigger);
  }
  if (cardOrTrigger.classList && cardOrTrigger.classList.contains("agent-embed-card")) {
    return cardOrTrigger;
  }
  if (typeof cardOrTrigger.closest === "function") {
    return cardOrTrigger.closest(".agent-embed-card");
  }
  return null;
}

function buildAgentEmbedCard(src) {
  if (!src) return "";
  let clean = String(src).trim().replace(/^[`"'<(\[]+|[`>"')\]]+$/g, "");
  const fileName = extractImageFileName(clean);
  const title = (fileName && fileName !== "interactive_preview.html" && fileName !== "widget.html") ? fileName : _mdT("交互预览");
  const ns = parseMcpEmbedNamespace(clean);
  const boundServer = ns && ns.serverName ? ns.serverName : "";
  const boundCascade = (typeof activeCascadeId !== "undefined" && activeCascadeId) ? activeCascadeId : "";

  return compactHtmlTemplate(`
    <div class="agent-embed-card" data-src="${protectMdAttr(escapeHtml(clean))}" data-cascade-id="${protectMdAttr(escapeHtml(boundCascade))}" data-mcp-server="${protectMdAttr(escapeHtml(boundServer))}" data-hydrated="false">
      <div class="agent-embed-header">
        <div class="agent-embed-title-wrap">
          <svg class="agent-embed-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
            <line x1="4" y1="21" x2="4" y2="14"></line>
            <line x1="4" y1="10" x2="4" y2="3"></line>
            <line x1="12" y1="21" x2="12" y2="12"></line>
            <line x1="12" y1="8" x2="12" y2="3"></line>
            <line x1="20" y1="21" x2="20" y2="16"></line>
            <line x1="20" y1="12" x2="20" y2="3"></line>
            <line x1="1" y1="14" x2="7" y2="14"></line>
            <line x1="9" y1="8" x2="15" y2="8"></line>
            <line x1="17" y1="16" x2="23" y2="16"></line>
          </svg>
          <span class="agent-embed-title">${escapeHtml(title)}</span>
          <span class="agent-embed-badge">INTERACTIVE</span>
        </div>
        <div class="agent-embed-actions">
          <button class="agent-embed-action-btn" data-embed-action="refresh" title="${protectMdAttr(escapeHtml(_mdT("刷新交互组件")))}" type="button">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M23 4v6h-6"></path>
              <path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"></path>
            </svg>
          </button>
          <button class="agent-embed-action-btn" data-embed-action="fullscreen" title="${protectMdAttr(escapeHtml(_mdT("全屏查看")))}" type="button">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M8 3H5a2 2 0 0 0-2 2v3m18 0V5a2 2 0 0 0-2-2h-3m0 18h3a2 2 0 0 0 2-2v-3M3 16v3a2 2 0 0 0 2 2h3"></path>
            </svg>
          </button>
        </div>
      </div>
      <div class="agent-embed-viewport">
        <iframe class="agent-embed-frame" sandbox="allow-scripts" allow="clipboard-write" src="about:blank"></iframe>
      </div>
    </div>
  `);
}

function hydrateAllAgentEmbeds(root = document) {
  if (!root || typeof root.querySelectorAll !== "function") return;
  const cards = root.querySelectorAll('.agent-embed-card[data-hydrated="false"]');
  if (!cards || cards.length === 0) return;
  cards.forEach(card => {
    card.setAttribute("data-hydrated", "true");
    if (!card.id) {
      card.id = `agent_embed_${++agentEmbedSeq}`;
    }
    if (!card.getAttribute("data-cascade-id") && typeof activeCascadeId !== "undefined" && activeCascadeId) {
      card.setAttribute("data-cascade-id", activeCascadeId);
    }
    const src = card.getAttribute("data-src");
    if (src && !card.getAttribute("data-mcp-server")) {
      const ns = parseMcpEmbedNamespace(src);
      if (ns && ns.serverName) card.setAttribute("data-mcp-server", ns.serverName);
    }
    if (src && typeof window.loadAgentEmbedContent === "function") {
      window.loadAgentEmbedContent(card, src, false);
    }
  });
}
window.hydrateAllAgentEmbeds = hydrateAllAgentEmbeds;

window.isWebDarkTheme = function() {
  const attr = document.documentElement.getAttribute("data-theme");
  if (attr === "light") return false;
  if (attr === "dark") return true;
  if (document.documentElement.classList.contains("dark")) return true;
  if (document.documentElement.classList.contains("light")) return false;
  return !(window.matchMedia && window.matchMedia("(prefers-color-scheme: light)").matches);
};

window.usesAntigravityTheme = function(html) {
  const lower = String(html || "").toLowerCase();
  if (lower.includes("data-marpit-svg") || lower.includes("bespoke-marp") || lower.includes("marpit")) {
    return false;
  }
  if (lower.includes("gstatic.com/antigravity")) return true;
  if (lower.includes("themechange") && lower.includes("addeventlistener")) return true;
  if (lower.includes("classlist.contains('light')") || lower.includes('classlist.contains("light")')) return true;
  const semanticRefs = [
    "var(--background)", "var(--foreground)", "var(--card)", "var(--card-border)",
    "var(--content)", "var(--muted-foreground)", "var(--chart-1)", "var(--chart-2)",
    "var(--chart-3)", "var(--code-foreground)"
  ];
  if (!semanticRefs.some(ref => lower.includes(ref))) return false;
  const selfDefinesBg = /--background\s*:/i.test(html);
  const selfDefinesFg = /--foreground\s*:/i.test(html);
  return !(selfDefinesBg && selfDefinesFg);
};

window.buildAntigravityThemeCss = function(isDark, mode = "inline", includeContainerTheme = true) {
  const paletteDark = includeContainerTheme ? !!isDark : false;
  const vars = `:root {
  --background: ${paletteDark ? "#0f1117" : "#ffffff"};
  --content: ${paletteDark ? "#13161f" : "#f8fafc"};
  --card: ${paletteDark ? "#181c26" : "#f4f4f5"};
  --sidebar: ${paletteDark ? "#141720" : "#fafafa"};
  --card-border: ${paletteDark ? "rgba(255, 255, 255, 0.10)" : "rgba(15, 23, 42, 0.10)"};
  --border: ${paletteDark ? "rgba(255, 255, 255, 0.14)" : "rgba(15, 23, 42, 0.13)"};
  --foreground: ${paletteDark ? "#f4f4f5" : "#18181b"};
  --muted-foreground: ${paletteDark ? "#a1a1aa" : "#64748b"};
  --placeholder: ${paletteDark ? "#71717a" : "#94a3b8"};
  --code-foreground: ${paletteDark ? "#e4e4e7" : "#1e293b"};
  --primary: ${paletteDark ? "#6e7bf2" : "#4f46e5"};
  --primary-foreground: #ffffff;
  --secondary: ${paletteDark ? "#27272a" : "#e4e4e7"};
  --secondary-foreground: ${paletteDark ? "#f4f4f5" : "#18181b"};
  --accent: ${paletteDark ? "rgba(255, 255, 255, 0.08)" : "rgba(15, 23, 42, 0.06)"};
  --accent-foreground: ${paletteDark ? "#f4f4f5" : "#18181b"};
  --muted: ${paletteDark ? "#27272a" : "#f4f4f5"};
  --link: ${paletteDark ? "#60a5fa" : "#2563eb"};
  --success: ${paletteDark ? "#34d399" : "#16a34a"};
  --warning: ${paletteDark ? "#fbbf24" : "#d97706"};
  --error: ${paletteDark ? "#f87171" : "#dc2626"};
  --destructive: ${paletteDark ? "#f87171" : "#dc2626"};
  --destructive-foreground: #ffffff;
  --chart-1: ${paletteDark ? "#60a5fa" : "#2563eb"};
  --chart-2: ${paletteDark ? "#818cf8" : "#4f46e5"};
  --chart-3: ${paletteDark ? "#2dd4bf" : "#0d9488"};
  --chart-4: ${paletteDark ? "#fb923c" : "#ea580c"};
  --chart-5: ${paletteDark ? "#38bdf8" : "#0284c7"};
  --chart-6: ${paletteDark ? "#facc15" : "#ca8a04"};${includeContainerTheme ? `\n  color-scheme: ${isDark ? "dark" : "light"};` : ""}
}`;
  if (mode === "standalone") {
    if (!includeContainerTheme) return vars;
    return `${vars}
:where(*) { box-sizing: border-box; }
:where(html, body) {
  margin: 0;
  background-color: var(--background);
  color: var(--foreground);
  font-size: 14px;
  font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", Roboto, sans-serif;
  -webkit-text-size-adjust: 100%;
  -webkit-tap-highlight-color: transparent;
}`;
  }
  return `${vars}
:where(*) { box-sizing: border-box; }
:where(html, body) {
  margin: 0; padding: 8px; background: transparent;
  color: var(--foreground);
  font-size: 14px;
  font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", Roboto, sans-serif;
  -webkit-text-size-adjust: 100%;
  touch-action: pan-x pan-y;
  overscroll-behavior: none;
}
:where(img, svg, video) { max-width: 100%; }`;
};

function applyHtmlRootThemeClass(html, isDark) {
  const darkClass = isDark ? "dark" : "light";
  const oppositeClass = isDark ? "light" : "dark";
  return html.replace(/<html\b([^>]*)>/i, (_, attrs) => {
    if (/\bclass\s*=\s*(["'])([^"']*)\1/i.test(attrs)) {
      const updatedAttrs = attrs.replace(/(\bclass\s*=\s*)(["'])([^"']*)\2/i, (__, prefix, quote, existing) => {
        const tokens = existing.split(/\s+/).filter(t => t && t !== oppositeClass && t !== darkClass);
        return `${prefix}${quote}${[darkClass, ...tokens].join(" ")}${quote}`;
      });
      return `<html${updatedAttrs}>`;
    }
    return `<html class="${darkClass}"${attrs}>`;
  });
}

const SANDBOX_IFRAME_CLIPBOARD_BRIDGE_JS = `(function() {
  if (window.__MGY_IFRAME_CLIPBOARD_BRIDGE__) return;
  window.__MGY_IFRAME_CLIPBOARD_BRIDGE__ = true;
  var seq = 0;
  var pending = Object.create(null);
  window.addEventListener('message', function(e) {
    if (!e || e.source !== window.parent || !e.data || e.data.type !== 'mgy:clipboard-write:ack') return;
    var entry = pending[e.data.id];
    if (!entry) return;
    delete pending[e.data.id];
    clearTimeout(entry.timer);
    if (e.data.ok !== false) entry.resolve();
    else entry.reject(new Error(e.data.error || 'Clipboard write failed'));
  });
  var origExecCommand = typeof document.execCommand === 'function' ? document.execCommand.bind(document) : null;
  function execCopySync(text) {
    try {
      var host = document.body || document.documentElement;
      if (!host) return false;
      var ta = document.createElement('textarea');
      ta.value = text;
      ta.setAttribute('readonly', '');
      ta.setAttribute('aria-hidden', 'true');
      ta.style.cssText = 'position:fixed;top:-9999px;left:-9999px;width:1px;height:1px;opacity:0;pointer-events:none;';
      var prev = document.activeElement;
      host.appendChild(ta);
      try { ta.focus({ preventScroll: true }); } catch (_) { try { ta.focus(); } catch (__) {} }
      ta.select();
      try { ta.setSelectionRange(0, text.length); } catch (_) {}
      var ok = false;
      try { ok = origExecCommand ? !!origExecCommand('copy') : false; } catch (_) {}
      ta.remove();
      if (prev && prev !== ta && typeof prev.focus === 'function') {
        try { prev.focus({ preventScroll: true }); } catch (_) {}
      }
      return ok;
    } catch (_) {
      return false;
    }
  }
  var nav = window.navigator;
  if (!nav) return;
  var origClipboard = null;
  try { origClipboard = nav.clipboard || null; } catch (_) {}
  var origWriteText = origClipboard && typeof origClipboard.writeText === 'function'
    ? origClipboard.writeText.bind(origClipboard)
    : null;
  function hasUserGesture() {
    try {
      if (nav && nav.userActivation && typeof nav.userActivation.isActive === 'boolean') {
        return nav.userActivation.isActive;
      }
    } catch (_) {}
    return true;
  }
  function bridgeWriteText(rawText) {
    if (!hasUserGesture()) {
      return Promise.reject(new Error('Clipboard write requires user gesture'));
    }
    var text = String(rawText == null ? '' : rawText);
    var syncOk = execCopySync(text);
    var nativePromise = null;
    if (origWriteText) {
      try { nativePromise = origWriteText(text); } catch (_) { nativePromise = null; }
    }
    function postToHost(alreadyCopied) {
      if (!window.parent || window.parent === window || typeof window.parent.postMessage !== 'function') {
        return alreadyCopied ? Promise.resolve() : Promise.reject(new Error('Clipboard unavailable'));
      }
      return new Promise(function(resolve, reject) {
        var id = 'mgy_cb_' + (++seq) + '_' + Date.now();
        var timer = setTimeout(function() {
          if (!pending[id]) return;
          delete pending[id];
          resolve();
        }, 300);
        pending[id] = { resolve: resolve, reject: reject, timer: timer };
        try {
          window.parent.postMessage({
            type: 'mgy:clipboard-write',
            id: id,
            text: text,
            syncCopied: !!alreadyCopied
          }, '*');
        } catch (err) {
          delete pending[id];
          clearTimeout(timer);
          if (alreadyCopied) resolve();
          else reject(err);
        }
      });
    }
    if (nativePromise && typeof nativePromise.then === 'function') {
      return nativePromise.then(
        function() {
          try {
            if (window.parent && window.parent !== window) {
              window.parent.postMessage({
                type: 'mgy:clipboard-write',
                id: 'mgy_cb_native_' + (++seq),
                text: text,
                syncCopied: true
              }, '*');
            }
          } catch (_) {}
        },
        function() { return postToHost(syncOk); }
      );
    }
    return postToHost(syncOk);
  }
  function fallbackWriteItems(items, fallbackErr) {
    if (Array.isArray(items) && items.length > 0 && items[0] && typeof items[0].getType === 'function') {
      return items[0].getType('text/plain')
        .then(function(blob) { return blob.text(); })
        .then(function(txt) { return bridgeWriteText(txt); });
    }
    return Promise.reject(fallbackErr);
  }
  function bridgeWrite(items) {
    if (origClipboard && typeof origClipboard.write === 'function') {
      try {
        return origClipboard.write(items).catch(function(err) { return fallbackWriteItems(items, err); });
      } catch (_) {}
    }
    return fallbackWriteItems(items, new Error('ClipboardItem write unavailable'));
  }
  try {
    if (origClipboard) {
      try {
        Object.defineProperty(origClipboard, 'writeText', { configurable: true, writable: true, value: bridgeWriteText });
        return;
      } catch (_) {}
      if (typeof Clipboard !== 'undefined' && Clipboard.prototype) {
        try {
          Object.defineProperty(Clipboard.prototype, 'writeText', { configurable: true, writable: true, value: bridgeWriteText });
          return;
        } catch (_) {}
      }
    }
    var shim = { writeText: bridgeWriteText, write: bridgeWrite };
    try {
      Object.defineProperty(nav, 'clipboard', { configurable: true, get: function() { return shim; } });
      return;
    } catch (_) {}
    if (typeof Navigator !== 'undefined' && Navigator.prototype) {
      Object.defineProperty(Navigator.prototype, 'clipboard', { configurable: true, get: function() { return shim; } });
    }
  } catch (_) {}
  try {
    if (origExecCommand) {
      document.execCommand = function(commandId, showUI, value) {
        if (String(commandId || '').toLowerCase() === 'copy') {
          var selected = '';
          try {
            var el = document.activeElement;
            if (el && (el.tagName === 'TEXTAREA' || el.tagName === 'INPUT') && typeof el.value === 'string') {
              var start = typeof el.selectionStart === 'number' ? el.selectionStart : 0;
              var end = typeof el.selectionEnd === 'number' ? el.selectionEnd : el.value.length;
              selected = end > start ? el.value.slice(start, end) : el.value;
            }
            if (!selected && window.getSelection) {
              selected = String(window.getSelection() || '');
            }
          } catch (_) {}
          var ok = false;
          try { ok = !!origExecCommand(commandId, showUI, value); } catch (_) {}
          if (selected && !ok && hasUserGesture() && window.parent && window.parent !== window && typeof window.parent.postMessage === 'function') {
            try {
              window.parent.postMessage({
                type: 'mgy:clipboard-write',
                id: 'mgy_cb_exec_' + (++seq) + '_' + Date.now(),
                text: selected,
                syncCopied: false
              }, '*');
              return true;
            } catch (_) {}
          }
          return ok;
        }
        return origExecCommand(commandId, showUI, value);
      };
    }
  } catch (_) {}
})();`;

if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
  const _embedClipboardTimestamps = [];
  window.addEventListener("message", async (e) => {
    if (!e || !e.data || typeof e.data !== "object" || e.data.type !== "mgy:clipboard-write") return;
    if (e.origin && e.origin !== "null" && typeof location !== "undefined" && location?.origin && e.origin !== location.origin) return;
    if (!e.source || typeof document === "undefined" || typeof document.querySelectorAll !== "function") return;

    let sourceFrame = null;
    const frames = document.querySelectorAll("iframe.html-artifact-preview-frame, iframe.agent-embed-frame");
    for (const f of frames) {
      if (f.isConnected && f.contentWindow === e.source) {
        sourceFrame = f;
        break;
      }
    }
    if (!sourceFrame) return;

    const text = typeof e.data.text === "string" ? e.data.text : "";
    const reqId = e.data.id;
    const reply = (ok, error) => {
      try {
        sourceFrame.contentWindow?.postMessage({
          type: "mgy:clipboard-write:ack",
          id: reqId,
          ok: !!ok,
          error: error || undefined
        }, "*");
      } catch (_) {}
    };

    if (!text || text.length > 1048576) {
      reply(false, "Invalid clipboard payload");
      return;
    }

    if (typeof navigator !== "undefined" && navigator.userActivation && typeof navigator.userActivation.isActive === "boolean" && !navigator.userActivation.isActive) {
      reply(false, "User gesture required");
      return;
    }

    const now = Date.now();
    while (_embedClipboardTimestamps.length > 0 && now - _embedClipboardTimestamps[0] > 2000) {
      _embedClipboardTimestamps.shift();
    }
    if (_embedClipboardTimestamps.length >= 8) {
      reply(false, "Rate limited");
      return;
    }
    _embedClipboardTimestamps.push(now);

    let copied = !!e.data.syncCopied;
    if (window.isSecureContext && navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
      try {
        await navigator.clipboard.writeText(text);
        copied = true;
      } catch (_) {}
    }
    if (!copied && typeof window.copyTextToClipboard === "function") {
      try {
        copied = !!(await window.copyTextToClipboard(text));
        try { sourceFrame.focus({ preventScroll: true }); } catch (_) {}
      } catch (_) {}
    }

    reply(copied, copied ? undefined : "Clipboard write blocked");
    if (copied && typeof window.showToast === "function") {
      window.showToast(_mdT("已复制到剪贴板"));
    }
  });

  // Antigravity 2.41 parity: accept text selection "Add to Chat" quotes from inline interactive widgets.
  const _embedQuoteTimestamps = [];
  window.addEventListener("message", (e) => {
    if (!e || !e.data || typeof e.data !== "object" || e.data.type !== "mgy:embed-quote-add") return;
    if (e.origin && e.origin !== "null" && typeof location !== "undefined" && location?.origin && e.origin !== location.origin) return;
    if (!e.source || typeof document === "undefined" || typeof document.querySelectorAll !== "function") return;

    let sourceFrame = null;
    const frames = document.querySelectorAll("iframe.agent-embed-frame");
    for (const f of frames) {
      if (f.isConnected && f.contentWindow === e.source) {
        sourceFrame = f;
        break;
      }
    }
    if (!sourceFrame) return;

    if (typeof navigator !== "undefined" && navigator.userActivation && typeof navigator.userActivation.isActive === "boolean" && !navigator.userActivation.isActive) {
      return;
    }

    const parentCard = typeof sourceFrame.closest === "function" ? sourceFrame.closest(".agent-embed-card") : null;
    const cardCascadeId = parentCard ? String(parentCard.getAttribute("data-cascade-id") || "").trim() : "";
    const curCascadeId = typeof activeCascadeId !== "undefined" ? String(activeCascadeId || "").trim() : "";
    if (cardCascadeId && curCascadeId && cardCascadeId !== curCascadeId) {
      return;
    }

    const raw = typeof e.data.text === "string" ? e.data.text : "";
    const text = raw.replace(/\r\n/g, "\n").trim();
    if (!text || text.length > 4000) return;

    const now = Date.now();
    while (_embedQuoteTimestamps.length > 0 && now - _embedQuoteTimestamps[0] > 2000) {
      _embedQuoteTimestamps.shift();
    }
    if (_embedQuoteTimestamps.length >= 6) return;
    _embedQuoteTimestamps.push(now);

    if (window.Phase3 && typeof window.Phase3.addQuote === "function") {
      window.Phase3.addQuote(text);
      if (typeof window.showToast === "function") {
        window.showToast(_mdT("已引用到输入框"));
      }
    }
  });
}

function buildSandboxIframeQuoteBridgeJs(labelText) {
  const safeLabel = JSON.stringify(String(labelText || "引用到对话"));
  return `(function() {
  if (window.__mgyQuoteBridgeInstalled) return;
  window.__mgyQuoteBridgeInstalled = true;
  var LABEL = ${safeLabel};
  var btn = null;
  var lastText = '';
  var rafId = 0;

  function ensureBtn() {
    if (btn && btn.isConnected) return btn;
    btn = document.createElement('button');
    btn.type = 'button';
    btn.textContent = LABEL;
    btn.setAttribute('aria-label', LABEL);
    btn.style.cssText = 'position:fixed;z-index:2147483647;display:none;align-items:center;gap:4px;padding:5px 10px;border:none;border-radius:999px;background:#4F46E5;color:#fff;font-size:12px;font-weight:600;line-height:1.2;font-family:-apple-system,BlinkMacSystemFont,sans-serif;box-shadow:0 4px 14px rgba(15,23,42,0.28);cursor:pointer;user-select:none;-webkit-user-select:none;white-space:nowrap;';
    var onPick = function(ev) {
      ev.preventDefault();
      ev.stopPropagation();
      var txt = lastText;
      hideBtn();
      try {
        var sel = window.getSelection && window.getSelection();
        if (sel && sel.removeAllRanges) sel.removeAllRanges();
      } catch (_) {}
      if (txt && window.parent && window.parent !== window && typeof window.parent.postMessage === 'function') {
        try { window.parent.postMessage({ type: 'mgy:embed-quote-add', text: txt }, '*'); } catch (_) {}
      }
    };
    btn.addEventListener('pointerdown', onPick, true);
    btn.addEventListener('mousedown', onPick, true);
    (document.body || document.documentElement).appendChild(btn);
    return btn;
  }

  function hideBtn() {
    lastText = '';
    if (btn) btn.style.display = 'none';
  }

  function updatePos() {
    rafId = 0;
    try {
      var sel = window.getSelection && window.getSelection();
      if (!sel || sel.isCollapsed || sel.rangeCount === 0) { hideBtn(); return; }
      var raw = String(sel.toString() || '').replace(/\\r\\n/g, '\\n').trim();
      if (!raw || raw.length > 4000) { hideBtn(); return; }
      var range = sel.getRangeAt(0);
      var rect = range.getBoundingClientRect();
      if (!rect || (rect.width === 0 && rect.height === 0)) { hideBtn(); return; }
      lastText = raw;
      var el = ensureBtn();
      el.style.display = 'inline-flex';
      var bw = el.offsetWidth || 88;
      var bh = el.offsetHeight || 28;
      var vw = window.innerWidth || document.documentElement.clientWidth || 320;
      var vh = window.innerHeight || document.documentElement.clientHeight || 320;
      var left = Math.max(8, Math.min(vw - bw - 8, rect.left + rect.width / 2 - bw / 2));
      var top = rect.top - bh - 8;
      if (top < 6) top = Math.min(vh - bh - 6, rect.bottom + 8);
      el.style.left = Math.round(left) + 'px';
      el.style.top = Math.round(Math.max(6, top)) + 'px';
    } catch (_) {
      hideBtn();
    }
  }

  function scheduleUpdate() {
    if (rafId) return;
    rafId = requestAnimationFrame(updatePos);
  }

  document.addEventListener('selectionchange', scheduleUpdate, true);
  document.addEventListener('mouseup', scheduleUpdate, true);
  document.addEventListener('touchend', function() { setTimeout(scheduleUpdate, 60); }, true);
  document.addEventListener('keyup', scheduleUpdate, true);
  window.addEventListener('scroll', hideBtn, true);
})();`;
}

window.buildAntigravityThemedHtml = function(rawContent, isDark, options = {}) {
  const mode = options.mode === "standalone" ? "standalone" : "inline";
  let rawHtml = String(rawContent || "");
  const isGenUi = mode === "inline" ? true : window.usesAntigravityTheme(rawHtml);

  if (mode === "inline") {
    rawHtml = rawHtml.replace(/<meta\s+[^>]*?name\s*=\s*["']viewport["'][^>]*>/gi, "");
  }
  if (isGenUi) {
    rawHtml = applyHtmlRootThemeClass(rawHtml, isDark);
  }

  const cspMeta = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline' 'wasm-unsafe-eval' https://www.gstatic.com/antigravity/web/dev/tailwindcss.min.js; style-src 'unsafe-inline'; img-src data: blob: https:; font-src data:; media-src data: blob:; connect-src 'none'; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none';">`;
  const hasViewport = /<meta\s+[^>]*?name\s*=\s*["']viewport["'][^>]*>/i.test(rawHtml);
  const viewportMeta = mode === "inline"
    ? `<meta name="viewport" content="width=device-width, initial-scale=1.0, maximum-scale=1.0, minimum-scale=1.0, user-scalable=no, viewport-fit=cover">`
    : (hasViewport ? "" : `<meta name="viewport" content="width=device-width, initial-scale=1.0, viewport-fit=cover">`);
  const themeStyle = `<style id="antigravity-theme-vars">\n${window.buildAntigravityThemeCss(isDark, mode, isGenUi)}\n</style>`;
  const clipboardBridgeScript = `<script id="mgy-iframe-clipboard-bridge">\n${SANDBOX_IFRAME_CLIPBOARD_BRIDGE_JS}\n</script>`;
  const quoteBridgeScript = mode === "inline"
    ? `<script id="mgy-iframe-quote-bridge">\n${buildSandboxIframeQuoteBridgeJs(_mdT("引用到对话"))}\n</script>`
    : "";

  const liveSyncScript = isGenUi ? `<script id="antigravity-theme-sync">
    (function() {
      ${mode === "inline" ? `
      document.addEventListener('gesturestart', function(e) { e.preventDefault(); }, { passive: false });
      document.addEventListener('gesturechange', function(e) { e.preventDefault(); }, { passive: false });
      document.addEventListener('gestureend', function(e) { e.preventDefault(); });
      ` : ""}
      window.addEventListener('message', function(e) {
        if (!e || e.source !== window.parent) return;
        var d = e.data;
        if (!d || d.type !== 'antigravity:themechange') return;
        try {
          var css = ${mode === "standalone" ? "d.cssStandalone" : "d.cssInline"};
          if (typeof css === 'string') {
            var styleEl = document.getElementById('antigravity-theme-vars');
            if (styleEl) styleEl.textContent = css;
          }
          var root = document.documentElement;
          if (root) {
            root.classList.remove(d.isDark ? 'light' : 'dark');
            root.classList.add(d.isDark ? 'dark' : 'light');
          }
          window.dispatchEvent(new Event('themechange'));
        } catch (_) {}
      });
    })();
  </script>` : "";

  const injections = "\n" + [cspMeta, viewportMeta, themeStyle, clipboardBridgeScript, quoteBridgeScript, liveSyncScript].filter(Boolean).join("\n") + "\n";
  if (/<head\b[^>]*>(?:\s*<meta\s+[^>]*charset[^>]*>)?/i.test(rawHtml)) {
    return rawHtml.replace(/<head\b[^>]*>(?:\s*<meta\s+[^>]*charset[^>]*>)?/i, (m) => m + injections);
  }
  if (/<html\b[^>]*>/i.test(rawHtml)) {
    return rawHtml.replace(/<html\b[^>]*>/i, (m) => m + `<head><meta charset="UTF-8">${injections}</head>`);
  }
  const classAttr = isGenUi ? ` class="${isDark ? "dark" : "light"}"` : "";
  return `<!DOCTYPE html><html${classAttr}><head><meta charset="UTF-8">${injections}</head><body>${rawHtml}</body></html>`;
};

const _sandboxPendingFrames = new Map();
let _sandboxBridgeInstalled = false;
let _sandboxTokenSeq = 0;

function _generateSandboxToken() {
  if (typeof crypto !== "undefined" && typeof crypto.getRandomValues === "function") {
    const bytes = new Uint8Array(12);
    crypto.getRandomValues(bytes);
    let hex = "";
    for (let i = 0; i < bytes.length; i++) hex += bytes[i].toString(16).padStart(2, "0");
    return `sb_${++_sandboxTokenSeq}_${hex}`;
  }
  return `sb_${++_sandboxTokenSeq}_${Math.random().toString(36).slice(2, 10)}`;
}

function _ensureSandboxHostBridge() {
  if (_sandboxBridgeInstalled || typeof window === "undefined" || typeof window.addEventListener !== "function") return;
  _sandboxBridgeInstalled = true;
  window.addEventListener("message", (e) => {
    if (e && e.origin && e.origin !== "null" && typeof location !== "undefined" && location?.origin && e.origin !== location.origin) return;
    const data = e && e.data;
    if (!data || data.type !== "mgy:embed-sandbox-ready" || typeof data.token !== "string") return;
    const entry = _sandboxPendingFrames.get(data.token);
    if (!entry) return;
    if (!entry.frame || entry.frame.contentWindow !== e.source) return;
    _sandboxPendingFrames.delete(data.token);
    if (entry.timer) clearTimeout(entry.timer);
    try {
      entry.frame.contentWindow.postMessage({
        type: "mgy:embed-sandbox-render",
        token: data.token,
        html: entry.html,
      }, "*");
    } catch (_) {}
  });
}

window.renderSandboxedHtmlInFrame = function(frame, html) {
  if (!frame) return;
  const payload = String(html || "");
  if (typeof window === "undefined" || typeof window.addEventListener !== "function") {
    frame.srcdoc = payload;
    return;
  }
  _ensureSandboxHostBridge();
  const prevToken = frame.dataset ? frame.dataset.sandboxToken : "";
  if (prevToken && _sandboxPendingFrames.has(prevToken)) {
    const prev = _sandboxPendingFrames.get(prevToken);
    if (prev && prev.timer) clearTimeout(prev.timer);
    _sandboxPendingFrames.delete(prevToken);
  }
  const token = _generateSandboxToken();
  const timer = setTimeout(() => {
    _sandboxPendingFrames.delete(token);
  }, 15000);
  _sandboxPendingFrames.set(token, { frame, html: payload, timer });

  const alreadyLoaded = frame.dataset && frame.dataset.sandboxLoaded === "1";
  if (frame.dataset) {
    frame.dataset.sandboxToken = token;
    frame.dataset.sandboxLoaded = "1";
  }
  const targetUrl = `/js/embed_sandbox.html?v=3#t=${encodeURIComponent(token)}`;
  if (alreadyLoaded) {
    frame.src = "about:blank";
    setTimeout(() => {
      if (frame.dataset && frame.dataset.sandboxToken !== token) return;
      frame.src = targetUrl;
    }, 0);
  } else {
    frame.src = targetUrl;
  }
};

window.loadAgentEmbedContent = function(cardOrId, src, forceRefresh = false) {
  const card = resolveAgentEmbedCard(cardOrId);
  if (!card) return;
  const frame = card.querySelector(".agent-embed-frame");
  if (!frame) return;

  const applyRawHtml = (rawContent, mcpCtx) => {
    if (mcpCtx && (mcpCtx.serverName || mcpCtx.toolName || mcpCtx.toolInput || mcpCtx.toolResult)) {
      card.__mgyMcpContext = mcpCtx;
      if (mcpCtx.serverName && !card.getAttribute("data-mcp-server")) {
        card.setAttribute("data-mcp-server", mcpCtx.serverName);
      }
    } else {
      delete card.__mgyMcpContext;
    }
    const isDark = window.isWebDarkTheme();
    const themedHtml = window.buildAntigravityThemedHtml(rawContent || "", isDark, { mode: "inline" });
    window.renderSandboxedHtmlInFrame(frame, themedHtml);
  };

  const loadSeq = (card.__mgyEmbedLoadSeq = (card.__mgyEmbedLoadSeq || 0) + 1);
  const cascadeId = card.getAttribute("data-cascade-id") || (typeof activeCascadeId !== "undefined" && activeCascadeId ? activeCascadeId : "");
  const cacheKey = `${cascadeId}|${src}`;

  if (!forceRefresh && agentEmbedContentCache.has(cacheKey)) {
    const cached = agentEmbedContentCache.get(cacheKey);
    if (cached && (Date.now() - cached.ts) < AGENT_EMBED_CACHE_TTL_MS) {
      applyRawHtml(cached.content, cached.mcpCtx || null);
      return;
    }
    agentEmbedContentCache.delete(cacheKey);
  }

  const params = new URLSearchParams();
  params.set("uri", src);
  if (cascadeId) {
    params.set("cascade_id", cascadeId);
  }
  fetch(`/api/v1/files/content?${params.toString()}`)
    .then(async res => {
      if (!res.ok) {
        let errObj = null;
        try { errObj = await res.json(); } catch (_) {}
        const mgyErr = (res.headers && typeof res.headers.get === "function") ? (res.headers.get("X-Mgy-Error") || "") : "";
        if (mgyErr === "mcp_app_resource_failed" && errObj && (errObj.error || errObj.message)) {
          throw new Error(String(errObj.error || errObj.message));
        }
        if (window.ErrorDiagnostics && typeof window.ErrorDiagnostics.buildHttpError === "function") {
          throw window.ErrorDiagnostics.buildHttpError(res, errObj || {}, "/api/v1/files/content");
        }
        throw new Error((errObj && (errObj.message || errObj.error)) || ("HTTP " + res.status));
      }
      return res.json();
    })
    .then(data => {
      const content = data.content || "";
      const mcpCtx = (data.mcp_server_name || data.mcp_tool_name || data.mcp_tool_input || data.mcp_tool_result)
        ? {
            serverName: data.mcp_server_name || "",
            toolName: data.mcp_tool_name || "",
            toolInput: data.mcp_tool_input || "",
            toolResult: data.mcp_tool_result || "",
          }
        : null;
      if (agentEmbedContentCache.size >= 32) {
        const oldestKey = agentEmbedContentCache.keys().next().value;
        if (oldestKey !== undefined) agentEmbedContentCache.delete(oldestKey);
      }
      agentEmbedContentCache.set(cacheKey, { content, mcpCtx, ts: Date.now() });
      if (!card.isConnected || card.__mgyEmbedLoadSeq !== loadSeq) return;
      applyRawHtml(content, mcpCtx);
    })
    .catch(err => {
      if (!card.isConnected || card.__mgyEmbedLoadSeq !== loadSeq) return;
      window.renderSandboxedHtmlInFrame(frame, `<!DOCTYPE html><html><head><meta charset="UTF-8"></head><body><div style="padding:20px;color:#ef4444;font-family:sans-serif;font-size:12px;">${escapeHtml(_mdT(`加载交互组件失败: ${err.message}`))}</div></body></html>`);
    });
};

window.refreshAgentEmbedCard = function(cardOrTrigger) {
  const card = resolveAgentEmbedCard(cardOrTrigger);
  if (!card) return;
  const src = card.dataset.src;
  if (src && window.loadAgentEmbedContent) {
    window.loadAgentEmbedContent(card, src, true);
  }
};

window.toggleFullscreenAgentEmbed = function(cardOrTrigger) {
  const card = resolveAgentEmbedCard(cardOrTrigger);
  if (!card) return;
  card.classList.toggle("fullscreen");
};

window.handleThumbnailLoad = function(img) {
  if (!img) return;
  img.classList.add("loaded");
  const card = img.closest(".image-thumb-card");
  if (!card) return;
  card.classList.add("loaded");

  const nw = img.naturalWidth || 0;
  const nh = img.naturalHeight || 0;
  if (nw > 0 && nh > 0) {
    const dimEl = card.querySelector(".image-thumb-dimensions");
    if (dimEl) dimEl.textContent = `${nw}×${nh}`;
    if (nh / nw >= 1.8) {
      const badgeEl = card.querySelector(".image-thumb-badge");
      if (badgeEl) badgeEl.classList.remove("hidden");
    }
  }
};

window.handleThumbnailError = function(img) {
  if (!img) return;
  // 1. Prefer inline L0 fallback thumbnail if gateway preview failed (e.g. source deleted on desktop)
  if (!img.dataset.triedFallback && img.dataset.fallbackSrc && img.src !== img.dataset.fallbackSrc) {
    img.dataset.triedFallback = "1";
    img.src = img.dataset.fallbackSrc;
    return;
  }
  // 2. Otherwise fall back to the full preview URL
  if (!img.dataset.fallback && img.dataset.originalSrc && img.src !== img.dataset.originalSrc) {
    img.dataset.fallback = "1";
    img.src = img.dataset.originalSrc;
    return;
  }
  const card = img.closest(".image-thumb-card");
  if (card) {
    card.classList.remove("loaded");
    card.classList.add("load-error");
  }
};

// 属性值里的 ` * _ ~ = 会被后面的行内代码 / 粗斜体 / 删除线 / 高亮正则当成标记，把标签切坏
// （例如链接文字是 `abc` 时 data-md-title 里的反引号会吞掉 ">"，查询串里的 = 会被 ==...== 误伤）。转成实体后浏览器解码结果不变。
function protectMdAttr(v) {
  return String(v).replace(/[`*_~=]/g, (c) => `&#${c.charCodeAt(0)};`);
}

function extractInlineCodeSpans(text, onCode) {
  if (!text || !text.includes("`")) return text;
  let out = "";
  let i = 0;
  const len = text.length;
  while (i < len) {
    if (text[i] === "`") {
      let ticks = 0;
      while (i + ticks < len && text[i + ticks] === "`") ticks++;
      let j = i + ticks;
      let closeIdx = -1;
      while (j < len) {
        if (text[j] === "`") {
          let run = 0;
          while (j + run < len && text[j + run] === "`") run++;
          if (run === ticks) {
            closeIdx = j;
            break;
          }
          j += run;
        } else {
          j++;
        }
      }
      if (closeIdx !== -1) {
        let inner = text.slice(i + ticks, closeIdx);
        // CommonMark: strip one leading and one trailing space if both present and not all spaces
        if (inner.length >= 2 && inner.startsWith(" ") && inner.endsWith(" ") && /[^ ]/.test(inner)) {
          inner = inner.slice(1, -1);
        }
        if (inner.length > 0) {
          out += onCode(inner);
          i = closeIdx + ticks;
          continue;
        }
      }
      out += text.slice(i, i + ticks);
      i += ticks;
    } else {
      const nextTick = text.indexOf("`", i);
      if (nextTick === -1) {
        out += text.slice(i);
        break;
      }
      out += text.slice(i, nextTick);
      i = nextTick;
    }
  }
  return out;
}

const BARE_LOCAL_PATH_ROOTS = [
  "/Users/", "/home/", "/tmp/", "/var/", "/private/tmp/", "/private/var/",
  "/Volumes/", "/opt/", "/mnt/", "/root/", "/vol1/", "~/"
];

const BARE_LOCAL_PATH_SAFE_EXTENSIONS = new Set([
  "md", "markdown",
  "pdf", "pptx", "ppt", "key", "docx", "doc", "xlsx", "xls",
  "numbers", "pages", "ipynb", "html", "htm", "txt", "csv", "json", "log",
  "rmd", "rmarkdown", "tex", "latex",
  "png", "jpg", "jpeg", "webp", "gif", "heic", "heif", "bmp", "svg", "ico", "tiff", "tif",
  "mp4", "mov", "m4v", "webm", "avi", "mkv", "3gp", "flv",
  "m4a", "mp3", "wav", "aac", "caf", "flac", "ogg", "oga", "opus", "amr", "wma",
  "zip"
]);

const BARE_LOCAL_PATH_MD_VIEWER_EXTS = new Set([
  "md", "markdown", "html", "htm", "rmd", "rmarkdown", "tex", "latex"
]);

const BARE_LOCAL_PATH_IMAGE_EXTS = new Set([
  "png", "jpg", "jpeg", "webp", "gif", "heic", "heif", "bmp", "svg", "ico", "tiff", "tif"
]);

const BARE_LOCAL_PATH_ALLOWED_BEFORE = new Set([
  "(", "[", "{", "（", "【", "「", "『", "《",
  ":", "：", ",", "，", "、", ";", "；",
  "—", "–", "=", ">", "\"", "'", "“", "‘", "*", "~"
]);

const BARE_LOCAL_PATH_STOP_CHARS = new Set([
  "<", ">", "\"", "'", "`", "]", "}",
  "\uE010", "\uE011", "\uE014", "\uE015", "\uE020", "\uE021",
  "（", "）", "【", "】", "「", "」", "『", "』", "《", "》",
  "，", "。", "；", "：", "、", "！", "？", "“", "”", "‘", "’"
]);

const BARE_LOCAL_PATH_TRAILING_PUNCT = new Set([
  ".", ",", ";", ":", "!", "?", ")", "]", "}", "'", "\"", "*", "~"
]);

const BARE_LOCAL_PATH_LINE_SUFFIX_RE = /(?:#L?\d+(?:-L?\d+)?|:\d+(?::\d+)?)$/i;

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
              if (BARE_LOCAL_PATH_SAFE_EXTENSIONS.has(ext)) {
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

function renderInlineMarkdown(text) {
  if (!text) return "";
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
      .replace(/[ \t]*<(?:\/br|br\b[^>]*\/?)>[ \t]*\n?/gi, "___HTML_BR___")
      .replace(/<(?:b|strong)\b[^>]*>([\s\S]*?)<\/(?:b|strong)>/gi, "**$1**")
      .replace(/<(?:i|em)\b[^>]*>([\s\S]*?)<\/(?:i|em)>/gi, "*$1*")
      .replace(/<(?:s|del|strike)\b[^>]*>([\s\S]*?)<\/(?:s|del|strike)>/gi, "~~$1~~")
      .replace(/<mark\b[^>]*>([\s\S]*?)<\/mark>/gi, "==$1==")
      .replace(/<code\b[^>]*>([\s\S]*?)<\/code>/gi, (_, inner) => stashInlineCode(inner))
      .replace(/<kbd\b[^>]*>([\s\S]*?)<\/kbd>/gi, (_, inner) => stashInlineCode(`[${inner}]`))
      .replace(/<(?:u|ins)\b[^>]*>([\s\S]*?)<\/(?:u|ins)>/gi, "___HTML_U_OPEN___$1___HTML_U_CLOSE___")
      .replace(/<sup\b[^>]*>([\s\S]*?)<\/sup>/gi, "___HTML_SUP_OPEN___$1___HTML_SUP_CLOSE___")
      .replace(/<sub\b[^>]*>([\s\S]*?)<\/sub>/gi, "___HTML_SUB_OPEN___$1___HTML_SUB_CLOSE___");
  }

  let html = escapeHtml(text);
  if (html.includes("___HTML_")) {
    html = html
      .replace(/___HTML_BR___/g, "<br/>")
      .replace(/___HTML_U_OPEN___/g, "<u>")
      .replace(/___HTML_U_CLOSE___/g, "</u>")
      .replace(/___HTML_SUP_OPEN___/g, "<sup>")
      .replace(/___HTML_SUP_CLOSE___/g, "</sup>")
      .replace(/___HTML_SUB_OPEN___/g, "<sub>")
      .replace(/___HTML_SUB_CLOSE___/g, "</sub>");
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
      if (!isSafeURL(rawUrl)) return `${displayLinkText}`;
      const lower = rawUrl.toLowerCase();
      let isExternalOrigin = true;
      if (typeof location !== "undefined" && location?.host) {
        try {
          const parsedLinkUrl = new URL(rawUrl, location.href);
          isExternalOrigin = parsedLinkUrl.host.toLowerCase() !== location.host.toLowerCase();
        } catch {
          isExternalOrigin = !lower.includes(location.host.toLowerCase());
        }
      }
      const isExternalWeb = /^https?:\/\//i.test(rawUrl) && !lower.includes("/api/v1/files/raw") && !lower.includes("/static/artifacts/") && isExternalOrigin;
      if (isImageResource(rawUrl)) {
        return stashHtmlBlock(buildImageThumbnailCard(rawUrl, null, rawLinkText), rawLinkText);
      }
      const icon = isExternalWeb ? null : (resolveFileIcon(rawLinkText) || resolveFileIcon(rawUrl));
      const lowerPath = lower.split("#")[0].split("?")[0].replace(/:l?\d+(?:[:-]l?\d+)?$/i, "");
      const isDoc = !isExternalWeb && isPreviewableDocumentResource(rawUrl);
      const isMd = !isExternalWeb && !isDoc && (lowerPath.endsWith(".md") || lowerPath.endsWith(".markdown") || lower.includes("/brain/") || lower.includes("implementation_plan") || lower.includes("walkthrough"));
      const isPlan = !isExternalWeb && !isDoc && (lower.includes("implementation_plan") || rawLinkText.toLowerCase().includes("implementation_plan") || lower.includes("walkthrough") || rawLinkText.toLowerCase().includes("walkthrough"));
      const extraClass = isPlan ? " plan-btn-link" : (isMd ? " markdown-file-link" : "");
      const arrowSvg = isPlan ? '<svg class="plan-btn-arrow" width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"></path><polyline points="15 3 21 3 21 9"></polyline><line x1="10" y1="14" x2="21" y2="3"></line></svg>' : '';
      const href = protectMdAttr(escapeHtml(rawUrl));
      const titleAttr = protectMdAttr(escapeHtml(rawLinkText));
      const mdAttrs = isMd ? ` data-md-url="${href}" data-md-title="${titleAttr}"` : "";
      const isExtHttp = isExternalWeb || (!isMd && !isDoc && /^https?:\/\//i.test(rawUrl) && isExternalOrigin);
      const extAttrs = isExtHttp ? ` target="_blank" rel="noopener noreferrer"` : ` rel="noopener noreferrer"`;
      if (icon) {
        return `<a href="${href}" class="file-link${extraClass}"${mdAttrs}${extAttrs}><img src="/icons/files/${icon}.svg" class="file-icon" alt="" /><span>${displayLinkText}</span>${arrowSvg}</a>`;
      }
      return `<a href="${href}" class="text-link${extraClass}"${mdAttrs}${extAttrs}><span>${displayLinkText}</span>${arrowSvg}</a>`;
    });
  }

  // 5. Agent embed tag: <agent-embed src="..."></agent-embed> (runs before restoring inline code spans)
  if (html.includes("&lt;") && /agent-embed/i.test(html)) {
    html = html.replace(
      /&lt;agent-embed\b(?:(?!&gt;)[\s\S])*?\bsrc=(&quot;|&#039;)((?:(?!\1|&gt;)[\s\S])+?)\1(?:(?!&gt;)[\s\S])*?&gt;(?:\s*&lt;\/agent-embed&gt;)?/gi,
      (_, _quote, src) => stashHtmlBlock(buildAgentEmbedCard(decodeFragmentToRaw(src)))
    );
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

  // Restore protected component HTML blocks first, then inline code spans
  if (protectedHtmlBlocks.length > 0) {
    html = html.replace(/\uE014HTML(\d+)\uE015/g, (_, idx) => {
      const entry = protectedHtmlBlocks[Number(idx)];
      return entry ? entry.html : "";
    });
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
  "(\"\"\"[\\s\\S]*?\"\"\"|'''[\\s\\S]*?'''|`(?:\\\\[\\s\\S]|[^`])*`)", // 5: multi-line / template string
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
    if (cached !== undefined) {
      CODE_HIGHLIGHT_CACHE.delete(cacheKey);
      CODE_HIGHLIGHT_CACHE.set(cacheKey, cached);
      return cached;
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
      if (/^("(?:\\.|[^"])*"|'(?:\\.|[^'])*')$/.test(rest.trim())) {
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
    CODE_HIGHLIGHT_CACHE.set(cacheKey, html);
  }
  return html;
}

function extractDisplayMathBlocks(md) {
  if (!md) return md;
  if (md.includes("\r")) md = md.replace(/\r\n?/g, "\n");
  if (!md.includes("$$") && !md.includes("\\[") && !md.includes("\\begin{")) return md;
  const fences = [];
  let masked = md.replace(/```[\s\S]*?```|~~~[\s\S]*?~~~/g, (m) => {
    fences.push(m);
    return `XXAGYMATHFENCE${fences.length - 1}XX`;
  });
  const inlineCodes = [];
  masked = masked.replace(/(`+)([^\n]*?)\1/g, (m) => {
    inlineCodes.push(m);
    return `XXAGYMATHCODE${inlineCodes.length - 1}XX`;
  });
  // 1. Standalone single-line or multi-line $$ ... $$ and \[ ... \] blocks
  masked = masked.replace(/(?:^|\n)[ \t]*\$\$((?:(?!\$\$)[\s\S])+?)\$\$[ \t]*(?=\n|$)/g, (_, inner) => {
    const raw = String(inner || "").trim();
    return raw ? `\n\n:::math-block ${encodeURIComponent(raw)}:::\n\n` : "";
  });
  masked = masked.replace(/(?:^|\n)[ \t]*\\\[((?:(?!\\\])[\s\S])+?)\\\][ \t]*(?=\n|$)/g, (_, inner) => {
    const raw = String(inner || "").trim();
    return raw ? `\n\n:::math-block ${encodeURIComponent(raw)}:::\n\n` : "";
  });
  // 2. Multi-line $$ ... $$ or \[ ... \] embedded with leading/trailing text on boundary lines
  //    (uses isEscapedAt so escaped \$ / \\$$ are handled accurately without regex lookbehind)
  if (masked.includes("$$") || masked.includes("\\[")) {
    let out = "";
    let i = 0;
    const len = masked.length;
    while (i < len) {
      let closeTok = null;
      if (masked[i] === "$" && i + 1 < len && masked[i + 1] === "$" && !isEscapedAt(masked, i)) {
        closeTok = "$$";
      } else if (masked[i] === "\\" && i + 1 < len && masked[i + 1] === "[" && !isEscapedAt(masked, i)) {
        closeTok = "\\]";
      }
      if (closeTok) {
        let closeIdx = -1;
        for (let j = i + 2; j < len - 1; j++) {
          if (masked[j] === closeTok[0] && masked[j + 1] === closeTok[1] && !isEscapedAt(masked, j)) {
            closeIdx = j;
            break;
          }
        }
        if (closeIdx > i + 2) {
          const inner = masked.slice(i + 2, closeIdx);
          const trimmed = inner.trim();
          if (inner.includes("\n") && trimmed) {
            out += `\n\n:::math-block ${encodeURIComponent(trimmed)}:::\n\n`;
          } else {
            out += masked.slice(i, closeIdx + 2);
          }
          i = closeIdx + 2;
          continue;
        }
      }
      out += masked[i];
      i++;
    }
    masked = out;
  }
  // 3. Bare top-level LaTeX math environments (e.g. \begin{equation}...\end{equation})
  if (masked.includes("\\begin{")) {
    const lines = masked.split("\n");
    const outLines = [];
    let idx = 0;
    while (idx < lines.length) {
      const trimmed = lines[idx].trim();
      const envName = matchTopLevelMathEnvOpen(trimmed);
      if (envName) {
        let depth = countMathEnvDelta(lines[idx], envName);
        const envLines = [lines[idx]];
        idx++;
        while (idx < lines.length && depth > 0) {
          envLines.push(lines[idx]);
          depth += countMathEnvDelta(lines[idx], envName);
          idx++;
        }
        const raw = envLines.join("\n").trim();
        if (raw) {
          outLines.push("");
          outLines.push(`:::math-block ${encodeURIComponent(raw)}:::`);
          outLines.push("");
        }
        continue;
      }
      outLines.push(lines[idx]);
      idx++;
    }
    masked = outLines.join("\n");
  }
  inlineCodes.forEach((c, idx) => {
    masked = masked.split(`XXAGYMATHCODE${idx}XX`).join(c);
  });
  fences.forEach((f, idx) => {
    masked = masked.split(`XXAGYMATHFENCE${idx}XX`).join(f);
  });
  return masked;
}

function buildCodeBlockCardHtml(rawCode, langClean, skipHighlightCache = false) {
  const langInfo = resolveLanguageInfo(langClean);
  const safeLangClass = String(langClean || "").replace(/[^a-zA-Z0-9_-]/g, "");
  const codeHighlighted = highlightCodeHtml(rawCode, langClean, !!skipHighlightCache);
  return `
        <div class="code-block-card">
          <div class="code-block-header">
            <span class="code-block-lang" style="color: ${escapeHtml(langInfo.color)};">
              <span class="code-block-dot" style="background-color: ${escapeHtml(langInfo.color)};"></span>
              ${langInfo.glyph ? `<span class="code-block-glyph">${langInfo.glyph}</span>` : ""}
              <span>${escapeHtml(langInfo.displayName)}</span>
            </span>
            <button class="code-copy-btn" data-media-action="copy-code" type="button" aria-label="${escapeHtml(_mdT("复制代码"))}">
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <rect x="9" y="9" width="13" height="13" rx="2" ry="2"></rect>
                <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path>
              </svg>
              <span>${escapeHtml(_mdT("复制"))}</span>
            </button>
          </div>
          <pre class="code-block-pre"><code class="lang-${escapeHtml(safeLangClass)}">${codeHighlighted}</code></pre>
        </div>
      `;
}
if (typeof window !== "undefined") {
  window.buildCodeBlockCardHtml = buildCodeBlockCardHtml;
}

function buildLatexCodeCardHtml(rawCode, langClean, cls, skipHighlightCache, depth = 0) {
  const langInfo = resolveLanguageInfo(langClean || "latex");
  const safeLangClass = String(langClean || "latex").replace(/[^a-zA-Z0-9_-]/g, "");
  const codeHighlighted = highlightCodeHtml(rawCode, langClean || "latex", !!skipHighlightCache);

  if (cls.kind === "pureFormula") {
    const katexAvailable = (typeof katex !== "undefined" && typeof katex.renderToString === "function") ||
      (typeof window !== "undefined" && window.katex && typeof window.katex.renderToString === "function");
    let formulaBodyHtml = "";
    if (katexAvailable) {
      const katexHtml = renderKatexMarkup(cls.latex, true);
      if (!katexHtml) {
        // Silent graceful fallback to highlighted code card when KaTeX cannot parse
        return buildCodeBlockCardHtml(rawCode, langClean, skipHighlightCache);
      }
      formulaBodyHtml = `<div class="math-display-block katex-rendered latex-card-math">${katexHtml}</div>`;
    } else {
      const fallback = cleanMathExpr(cls.latex);
      formulaBodyHtml = `<div class="math-display-block latex-card-math latex-formula-pending">${escapeHtml(fallback || cls.latex)}</div>`;
    }

    return `
        <div class="code-block-card latex-card" data-latex-kind="formula">
          <div class="code-block-header">
            <span class="code-block-lang" style="color: ${escapeHtml(langInfo.color)};">
              <span class="code-block-dot" style="background-color: ${escapeHtml(langInfo.color)};"></span>
              <span>${escapeHtml(langInfo.displayName)}</span>
            </span>
            <div class="mermaid-actions">
              <div class="mermaid-toggle-group">
                <button class="mermaid-toggle-btn latex-toggle-btn active" data-mode="formula" data-media-action="toggle-latex" type="button">${escapeHtml(_mdT("公式"))}</button>
                <button class="mermaid-toggle-btn latex-toggle-btn" data-mode="code" data-media-action="toggle-latex" type="button">${escapeHtml(_mdT("代码"))}</button>
              </div>
              <button class="code-copy-btn" data-media-action="copy-latex-code" type="button" aria-label="${escapeHtml(_mdT("复制代码"))}">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <rect x="9" y="9" width="13" height="13" rx="2" ry="2"></rect>
                  <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path>
                </svg>
                <span>${escapeHtml(_mdT("复制"))}</span>
              </button>
            </div>
          </div>
          <div class="latex-formula-wrap">${formulaBodyHtml}</div>
          <pre class="code-block-pre latex-code-wrap" style="display: none;"><code class="lang-${escapeHtml(safeLangClass)}">${codeHighlighted}</code></pre>
        </div>
      `;
  }

  // documentWithMath: default to syntax-highlighted code to avoid breaking template copy workflows
  const previewMd = convertLatexDocumentToMarkdown(rawCode);
  const previewHtml = previewMd ? renderMarkdown(previewMd, { isContinuation: true, _depth: depth + 1 }) : "";
  if (!previewHtml) {
    return buildCodeBlockCardHtml(rawCode, langClean, skipHighlightCache);
  }
  return `
        <div class="code-block-card latex-card" data-latex-kind="document">
          <div class="code-block-header">
            <span class="code-block-lang" style="color: ${escapeHtml(langInfo.color)};">
              <span class="code-block-dot" style="background-color: ${escapeHtml(langInfo.color)};"></span>
              <span>${escapeHtml(langInfo.displayName)}</span>
            </span>
            <div class="mermaid-actions">
              <div class="mermaid-toggle-group">
                <button class="mermaid-toggle-btn latex-toggle-btn active" data-mode="code" data-media-action="toggle-latex" type="button">${escapeHtml(_mdT("代码"))}</button>
                <button class="mermaid-toggle-btn latex-toggle-btn" data-mode="preview" data-media-action="toggle-latex" type="button">${escapeHtml(_mdT("预览"))}</button>
              </div>
              <button class="code-copy-btn" data-media-action="copy-latex-code" type="button" aria-label="${escapeHtml(_mdT("复制代码"))}">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <rect x="9" y="9" width="13" height="13" rx="2" ry="2"></rect>
                  <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path>
                </svg>
                <span>${escapeHtml(_mdT("复制"))}</span>
              </button>
            </div>
          </div>
          <pre class="code-block-pre latex-code-wrap"><code class="lang-${escapeHtml(safeLangClass)}">${codeHighlighted}</code></pre>
          <div class="latex-preview-wrap" style="display: none;">${previewHtml}</div>
        </div>
      `;
}

function matchStandaloneImageLine(trimmed) {
  if (!trimmed) return null;
  if (trimmed.startsWith("MEDIA:")) {
    return { origUrl: trimmed.slice(6).trim(), thumbUrl: null, alt: "" };
  }
  const linkedImg = trimmed.match(/^\[!\[([^\]]*)\]\(([^)]+)\)\]\(([^)]+)\)$/);
  if (linkedImg) {
    return { origUrl: linkedImg[3], thumbUrl: linkedImg[2], alt: linkedImg[1] };
  }
  const stdImg = trimmed.match(/^!\[([^\]]*)\]\(([^)]+)\)$/);
  if (stdImg) {
    return { origUrl: stdImg[2], thumbUrl: null, alt: stdImg[1] };
  }
  if (/^(?:https?:\/\/[^\s]+\.(?:png|jpe?g|webp|gif|svg|bmp)|(?:\/|[a-zA-Z]:\\|file:\/\/)[^\s<"']+\.(?:png|jpe?g|webp|gif|svg|bmp))$/i.test(trimmed)) {
    return { origUrl: trimmed, thumbUrl: null, alt: "" };
  }
  return null;
}

function isHtmlBlockTagStart(trimmed, tagName) {
  const lower = trimmed.toLowerCase();
  const prefix = "<" + tagName;
  if (!lower.startsWith(prefix)) return false;
  if (lower.length === prefix.length) return true;
  const next = lower[prefix.length];
  return next === ">" || /\s/.test(next);
}

function replacePluginCardsOutsideCode(md) {
  if (!md || !/<plugin-card\b/i.test(md)) return md;
  const lines = md.split("\n");
  let fenceChar = "";
  let fenceLen = 0;
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const trimmed = line.trim();
    if (!fenceChar) {
      const openMatch = trimmed.match(/^(`{3,}|~{3,})/);
      if (openMatch) {
        fenceChar = openMatch[1][0];
        fenceLen = openMatch[1].length;
        continue;
      }
      if (/<plugin-card\b/i.test(line)) {
        // Skip inline backtick spans while replacing standalone <plugin-card ...> tags
        lines[i] = line.replace(
          /(`+)[^`]*\1|<plugin-card\s+catalog-id=["']([^"']+)["'][^>]*>(?:<\/plugin-card>)?/gi,
          (match, ticks, id) => {
            if (ticks) return match;
            return `\n\n:::plugin-card ${id}:::\n\n`;
          }
        );
      }
    } else {
      const closeRe = new RegExp(`^${fenceChar}{${fenceLen},}\\s*$`);
      if (closeRe.test(trimmed)) {
        fenceChar = "";
        fenceLen = 0;
      }
    }
  }
  return lines.join("\n");
}

function renderMarkdown(md, options = {}) {
  if (!md) return "";
  const depth = Number(options._depth || 0);
  if (depth >= 8) {
    return `<p>${escapeHtml(String(md))}</p>`;
  }
  if (md.includes("\r")) md = md.replace(/\r\n?/g, "\n");
  const isContinuation = !!options.isContinuation;
  const skipUnclosedCodeCache = !!options.skipUnclosedCodeCache;
  md = extractDisplayMathBlocks(md);

  // Plugin card custom tag support (Antigravity 2.31+) — skip fenced code blocks & inline code spans
  md = replacePluginCardsOutsideCode(md);

  const lines = md.split("\n");
  const blocks = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i];
    const trimmed = line.trim();

    if (!trimmed) {
      i++;
      continue;
    }

    // 0. YAML Frontmatter / Style Block detection at beginning of document
    if (!isContinuation && blocks.length === 0) {
      if (trimmed === "---") {
        let endIdx = i + 1;
        let foundEnd = false;
        while (endIdx < lines.length) {
          const t = lines[endIdx].trim();
          if (t === "---" || t === "...") {
            foundEnd = true;
            break;
          }
          endIdx++;
        }
        if (foundEnd && endIdx > i + 1) {
          const fmLines = lines.slice(i + 1, endIdx);
          const lineCount = endIdx - i + 1;
          const codeEscaped = escapeHtml(fmLines.join("\n"));
          blocks.push(`
            <details class="frontmatter-details" style="margin-bottom: 14px; background: rgba(120,120,128,0.08); border-radius: 8px; padding: 7px 12px; font-size: 12px; color: var(--color-text-secondary, #8e8e93);">
              <summary style="cursor: pointer; font-weight: 500; user-select: none; outline: none;">${escapeHtml(_mdT(`⚙️ 已自动隐藏文档配置与样式 (${lineCount}行)`))}</summary>
              <pre style="margin-top: 8px; font-size: 11px; overflow-x: auto; font-family: ui-monospace, monospace; line-height: 1.4; color: var(--color-text-primary, #1c1c1e); background: rgba(0,0,0,0.03); padding: 8px; border-radius: 6px;"><code>${codeEscaped}</code></pre>
            </details>
          `);
          i = endIdx + 1;
          continue;
        }
      } else if (trimmed.startsWith("marp:") || (trimmed.includes(":") && (trimmed.startsWith("theme:") || trimmed.startsWith("style:")))) {
        let endIdx = i + 1;
        let foundEnd = false;
        while (endIdx < Math.min(lines.length, i + 100)) {
          const t = lines[endIdx].trim();
          if (t === "---") {
            foundEnd = true;
            break;
          }
          if (t.startsWith("# ") || t.startsWith("## ")) {
            break;
          }
          endIdx++;
        }
        if (foundEnd) {
          const fmLines = lines.slice(i, endIdx);
          const lineCount = endIdx - i + 1;
          const codeEscaped = escapeHtml(fmLines.join("\n"));
          blocks.push(`
            <details class="frontmatter-details" style="margin-bottom: 14px; background: rgba(120,120,128,0.08); border-radius: 8px; padding: 7px 12px; font-size: 12px; color: var(--color-text-secondary, #8e8e93);">
              <summary style="cursor: pointer; font-weight: 500; user-select: none; outline: none;">${escapeHtml(_mdT(`⚙️ 已自动隐藏 Marp 演示配置与样式 (${lineCount}行)`))}</summary>
              <pre style="margin-top: 8px; font-size: 11px; overflow-x: auto; font-family: ui-monospace, monospace; line-height: 1.4; color: var(--color-text-primary, #1c1c1e); background: rgba(0,0,0,0.03); padding: 8px; border-radius: 6px;"><code>${codeEscaped}</code></pre>
            </details>
          `);
          i = endIdx + 1;
          continue;
        }
      }
    }

    if (trimmed.startsWith(":::math-block ")) {
      const m = trimmed.match(/^:::math-block\s+([^:\s]+):::$/);
      if (m && m[1]) {
        let decoded = "";
        try { decoded = decodeURIComponent(m[1]); } catch (_) { decoded = m[1]; }
        const blockHtml = buildDisplayMathBlockHtml(decoded);
        if (blockHtml) blocks.push(blockHtml);
        i++;
        continue;
      }
    }

    // HTML <style>...</style> Block detection
    if (trimmed.startsWith(":::plugin-card")) {
      const match = trimmed.match(/:::plugin-card\s+([^\s:]+)/);
      const pluginId = match ? match[1] : "";
      blocks.push(`
        <div class="plugin-card-view" data-plugin-id="${escapeHtml(pluginId)}">
          <div class="plugin-card-header">
            <span class="plugin-card-title">${escapeHtml(_mdT(`🧩 推荐插件：${pluginId}`))}</span>
            <button class="plugin-card-install-btn" type="button" data-action="install-plugin" data-plugin-id="${escapeHtml(pluginId)}">${escapeHtml(_mdT("一键安装"))}</button>
          </div>
          <div class="plugin-card-desc">${escapeHtml(_mdT("来自 Antigravity 官方 / 社区插件市场。安装后自动为您续接对话。"))}</div>
        </div>
      `);
      if (typeof scheduleHydratePluginCards === "function") {
        scheduleHydratePluginCards();
      }
      i++;
      continue;
    }

    if (isHtmlBlockTagStart(trimmed, "style")) {
      const startIndex = i;
      const styleLines = [];
      let foundEnd = false;
      while (i < lines.length) {
        styleLines.push(lines[i]);
        if (lines[i].toLowerCase().includes("</style>")) {
          foundEnd = true;
          i++;
          break;
        }
        i++;
      }
      if (foundEnd) {
        const codeEscaped = escapeHtml(styleLines.join("\n"));
        blocks.push(`
          <details class="frontmatter-details" style="margin-bottom: 14px; background: rgba(120,120,128,0.08); border-radius: 8px; padding: 7px 12px; font-size: 12px; color: var(--color-text-secondary, #8e8e93);">
            <summary style="cursor: pointer; font-weight: 500; user-select: none; outline: none;">${escapeHtml(_mdT(`⚙️ 已自动隐藏样式代码 (${styleLines.length}行)`))}</summary>
            <pre style="margin-top: 8px; font-size: 11px; overflow-x: auto; font-family: ui-monospace, monospace; line-height: 1.4; color: var(--color-text-primary, #1c1c1e); background: rgba(0,0,0,0.03); padding: 8px; border-radius: 6px;"><code>${codeEscaped}</code></pre>
          </details>
        `);
        continue;
      }
      i = startIndex;
    }

    // 1. Fenced Code Block or Carousel
    if (trimmed.startsWith("```") || trimmed.startsWith("~~~")) {
      const fenceChar = trimmed[0];
      let fenceCount = 0;
      while (fenceCount < trimmed.length && trimmed[fenceCount] === fenceChar) {
        fenceCount++;
      }
      const fence = fenceChar.repeat(fenceCount);
      const lang = trimmed.slice(fenceCount).trim();
      const codeLines = [];
      let closedFence = false;
      i++;
      while (i < lines.length) {
        if (lines[i].trim().startsWith(fence)) {
          closedFence = true;
          i++;
          break;
        }
        codeLines.push(lines[i]);
        i++;
      }
      const rawCode = codeLines.join("\n");
      const langClean = (lang || "").trim().split(/\s+/)[0].toLowerCase();
      const displayLang = langClean ? langClean.toUpperCase() : "CODE";
      const codeEscaped = escapeHtml(rawCode);

      if (langClean === "carousel") {
        const carouselHtml = renderCarouselBlock(codeLines, depth + 1);
        if (carouselHtml) {
          blocks.push(carouselHtml);
          continue;
        }
      }

      if (langClean === "mermaid") {
        const isStreamingUnclosed = Boolean(skipUnclosedCodeCache && !closedFence);
        if (isStreamingUnclosed) {
          blocks.push(`
            <div class="mermaid-card mermaid-streaming-pending">
              <div class="mermaid-header">
                <span class="mermaid-title">
                  <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <rect x="3" y="3" width="7" height="7"></rect>
                    <rect x="14" y="3" width="7" height="7"></rect>
                    <rect x="14" y="14" width="7" height="7"></rect>
                    <rect x="3" y="14" width="7" height="7"></rect>
                  </svg>
                  MERMAID
                </span>
              </div>
              <div class="mermaid-viewport">
                <div class="mermaid-render-target" data-processed="streaming" data-raw-code="${encodeURIComponent(rawCode)}" style="display: none;"></div>
                <pre class="mermaid-code-wrap"><code>${codeEscaped}</code></pre>
              </div>
            </div>
          `);
          continue;
        }
        blocks.push(`
          <div class="mermaid-card">
            <div class="mermaid-header">
              <span class="mermaid-title">
                <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <rect x="3" y="3" width="7" height="7"></rect>
                  <rect x="14" y="3" width="7" height="7"></rect>
                  <rect x="14" y="14" width="7" height="7"></rect>
                  <rect x="3" y="14" width="7" height="7"></rect>
                </svg>
                MERMAID
              </span>
              <div class="mermaid-actions">
                <div class="mermaid-toggle-group">
                  <button class="mermaid-toggle-btn active" data-mode="diagram" data-media-action="toggle-mermaid" type="button">${escapeHtml(_mdT("图表"))}</button>
                  <button class="mermaid-toggle-btn" data-mode="code" data-media-action="toggle-mermaid" type="button">${escapeHtml(_mdT("代码"))}</button>
                </div>
                <button class="code-copy-btn" data-media-action="copy-mermaid-code" type="button" aria-label="${escapeHtml(_mdT("复制代码"))}">
                  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <rect x="9" y="9" width="13" height="13" rx="2" ry="2"></rect>
                    <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path>
                  </svg>
                  <span>${escapeHtml(_mdT("复制"))}</span>
                </button>
              </div>
            </div>
            <div class="mermaid-viewport">
              <div class="mermaid-diagram-wrap">
                <div class="mermaid-render-target" data-processed="false" data-raw-code="${encodeURIComponent(rawCode)}">
                  <span style="font-size:12px;color:var(--ios-tertiary-label);">${escapeHtml(_mdT("正在渲染图表..."))}</span>
                </div>
              </div>
              <pre class="mermaid-code-wrap" style="display: none;"><code>${codeEscaped}</code></pre>
            </div>
          </div>
        `);
        continue;
      }

      if (langClean === "math" || langClean === "katex") {
        const cls = classifyLatexCodeBlock(rawCode);
        if (cls.kind === "pureFormula" && cls.latex) {
          const mathHtml = buildDisplayMathBlockHtml(cls.latex);
          if (mathHtml) {
            blocks.push(mathHtml);
            continue;
          }
        }
        if (cls.kind === "documentWithMath") {
          blocks.push(buildLatexCodeCardHtml(rawCode, langClean, cls, skipUnclosedCodeCache && !closedFence, depth));
          continue;
        }
      }

      if (langClean === "latex" || langClean === "tex") {
        const cls = classifyLatexCodeBlock(rawCode);
        if (cls.kind === "pureFormula" || cls.kind === "documentWithMath") {
          blocks.push(buildLatexCodeCardHtml(rawCode, langClean, cls, skipUnclosedCodeCache && !closedFence, depth));
          continue;
        }
      }

      blocks.push(buildCodeBlockCardHtml(rawCode, langClean, skipUnclosedCodeCache && !closedFence));
      continue;
    }

    // 2. Horizontal Divider
    if (trimmed === "---" || trimmed === "***" || trimmed === "___") {
      blocks.push(`<hr class="ios-divider" />`);
      i++;
      continue;
    }

    // 3. Headings (# H1..H6)
    if (trimmed.startsWith("#")) {
      let level = 0;
      while (level < trimmed.length && trimmed[level] === "#") {
        level++;
      }
      if (level <= 6 && trimmed.length > level && trimmed[level] === " ") {
        const hText = trimmed.slice(level + 1).trim();
        blocks.push(`<h${level}>${renderInlineMarkdown(hText)}</h${level}>`);
        i++;
        continue;
      }
    }

    // 3.5 HTML <details>...</details> Block
    if (isHtmlBlockTagStart(trimmed, "details")) {
      const startIndex = i;
      const detailLines = [];
      let foundEnd = false;
      while (i < lines.length) {
        detailLines.push(lines[i]);
        if (lines[i].toLowerCase().includes("</details>")) {
          foundEnd = true;
          i++;
          break;
        }
        i++;
      }
      if (foundEnd) {
        const rawDetails = detailLines.join("\n");
        const summaryMatch = rawDetails.match(/<summary\b[^>]*>([\s\S]*?)<\/summary>/i);
        const summaryText = summaryMatch ? summaryMatch[1].trim() : _mdT("详情");
        const bodyRaw = rawDetails
          .replace(/^[\s\S]*?<details\b[^>]*>/i, "")
          .replace(/<summary\b[^>]*>[\s\S]*?<\/summary>/i, "")
          .replace(/<\/details>[\s\S]*$/i, "")
          .trim();
        blocks.push(`
          <details class="md-details" style="margin: 10px 0; background: rgba(120,120,128,0.06); border-radius: 8px; padding: 8px 12px;">
            <summary style="cursor: pointer; font-weight: 600; user-select: none; outline: none;">${renderInlineMarkdown(summaryText)}</summary>
            <div class="md-details-body" style="margin-top: 8px;">${renderMarkdown(bodyRaw, { _depth: depth + 1 })}</div>
          </details>
        `);
        continue;
      }
      i = startIndex;
    }

    // 4. Tables (| Header | Header | or pipe-less GFM Header 1 | Header 2)
    const parseTableRow = (rowStr) => {
      const placeholder = "\uE000";
      const sanitized = rowStr.trim().replace(/\\\|/g, placeholder);
      if (!sanitized.includes("|")) return [];
      let parts = sanitized.split("|");
      if (sanitized.startsWith("|") && parts.length > 0) parts = parts.slice(1);
      if (sanitized.endsWith("|") && parts.length > 0) parts = parts.slice(0, parts.length - 1);
      return parts.map(c => c.replace(/\uE000/g, "|").trim());
    };
    const isTableSepRow = (cells) => cells.length >= 2 && cells.every(cell => /^[\s\-:]+$/.test(cell) && cell.includes("-"));
    const isPipeTableLine = (s) => (s.startsWith("|") && s.endsWith("|") && s.includes("|"));
    const isPipelessTableStart = !isPipeTableLine(trimmed) && trimmed.includes("|") && (i + 1 < lines.length) && isTableSepRow(parseTableRow(lines[i + 1].trim()));

    if (isPipeTableLine(trimmed) || isPipelessTableStart) {
      const startIndex = i;
      const tableLines = [];
      while (i < lines.length) {
        const tLine = lines[i].trim();
        if (isPipeTableLine(tLine) || (isPipelessTableStart && tLine.includes("|") && !tLine.startsWith("#") && !tLine.startsWith("```") && !tLine.startsWith(">"))) {
          tableLines.push(tLine);
          i++;
        } else {
          break;
        }
      }
      if (tableLines.length >= 2) {
        const headers = parseTableRow(tableLines[0]);
        let alignments = [];
        const rows = [];
        for (let rIdx = 1; rIdx < tableLines.length; rIdx++) {
          const r = parseTableRow(tableLines[rIdx]);
          // Skip separator row (| --- | :--- |)
          const isSep = r.length > 0 && r.every(cell => /^[\s\-:]+$/.test(cell) && cell.includes("-"));
          if (isSep) {
            if (alignments.length === 0) {
              alignments = r.map(c => {
                const tr = c.trim();
                const left = tr.startsWith(":");
                const right = tr.endsWith(":");
                if (left && right) return "center";
                if (right) return "right";
                return "left";
              });
            }
            continue;
          }
          rows.push(r);
        }

        const maxCols = Math.max(headers.length, ...rows.map(r => r.length));
        if (maxCols > 0) {
          let tableHtml = `<div class="table-wrapper"><table class="ios-markdown-table"><thead><tr>`;
          for (let colIdx = 0; colIdx < maxCols; colIdx++) {
            const h = colIdx < headers.length ? headers[colIdx] : "";
            const align = colIdx < alignments.length ? alignments[colIdx] : "left";
            const alignStyle = align !== "left" ? ` style="text-align:${align};"` : "";
            tableHtml += `<th${alignStyle}>${renderInlineMarkdown(h)}</th>`;
          }
          tableHtml += `</tr></thead><tbody>`;
          for (const row of rows) {
            tableHtml += `<tr>`;
            for (let colIdx = 0; colIdx < maxCols; colIdx++) {
              const cellVal = colIdx < row.length ? row[colIdx] : "";
              const align = colIdx < alignments.length ? alignments[colIdx] : "left";
              const alignStyle = align !== "left" ? ` style="text-align:${align};"` : "";
              tableHtml += `<td${alignStyle}>${renderInlineMarkdown(cellVal)}</td>`;
            }
            tableHtml += `</tr>`;
          }
          tableHtml += `</tbody></table></div>`;
          blocks.push(tableHtml);
          continue;
        }
      }
      i = startIndex;
    }

    // 5. Blockquotes & GitHub Alerts
    if (trimmed.startsWith(">")) {
      const quoteLines = [];
      while (i < lines.length) {
        const qLine = lines[i].trim();
        if (qLine.startsWith(">")) {
          quoteLines.push(qLine.replace(/^>\s?/, ""));
          i++;
        } else {
          break;
        }
      }
      const quoteText = quoteLines.join("\n");
      const alertMatch = quoteText.match(/^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]\s*([\s\S]*)$/i);
      if (alertMatch) {
        const alertType = alertMatch[1].toLowerCase();
        const alertContent = alertMatch[2].trim();
        blocks.push(`
          <div class="ios-alert alert-${alertType}">
            <div class="alert-title">${alertMatch[1].toUpperCase()}</div>
            <div class="alert-content">${renderInlineMarkdown(alertContent).replace(/\n/g, "<br/>")}</div>
          </div>
        `);
      } else {
        blocks.push(`<blockquote class="ios-blockquote">${renderInlineMarkdown(quoteText).replace(/\n/g, "<br/>")}</blockquote>`);
      }
      continue;
    }

    // 6. Lists (Unordered & Ordered, with Task List checkbox & nested indent support)
    const isUnordered = trimmed.startsWith("- ") || trimmed.startsWith("* ") || trimmed.startsWith("+ ") || trimmed.startsWith("• ");
    const orderedMatch = trimmed.match(/^(\d+)[.)]\s+/);
    const isOrdered = Boolean(orderedMatch);
    if (isUnordered || isOrdered) {
      const listItems = [];
      const tag = isOrdered ? "ol" : "ul";
      const startNum = orderedMatch ? parseInt(orderedMatch[1], 10) : 1;
      while (i < lines.length) {
        const rawLine = lines[i];
        const lLine = rawLine.trim();
        if (isOrdered && /^\d+[.)]\s+/.test(lLine)) {
          listItems.push({ text: lLine.replace(/^\d+[.)]\s+/, ""), indent: 0 });
          i++;
        } else if (!isOrdered && (lLine.startsWith("- ") || lLine.startsWith("* ") || lLine.startsWith("+ ") || lLine.startsWith("• "))) {
          const leading = (rawLine.match(/^[ \t]*/) || [""])[0].replace(/\t/g, "  ").length;
          const indent = Math.min(4, Math.floor(leading / 2));
          listItems.push({ text: lLine.replace(/^[-*+•]\s+/, ""), indent });
          i++;
        } else if (lLine === "") {
          // Antigravity 2.39.0: preserve loose Markdown lists separated by blank lines so [/] task checkboxes render consistently.
          let look = i + 1;
          while (look < lines.length && lines[look].trim() === "") look++;
          const nextTrim = look < lines.length ? lines[look].trim() : "";
          const continues = isOrdered
            ? /^\d+[.)]\s+/.test(nextTrim)
            : (nextTrim.startsWith("- ") || nextTrim.startsWith("* ") || nextTrim.startsWith("+ ") || nextTrim.startsWith("• "));
          if (continues) {
            i = look;
            continue;
          }
          break;
        } else {
          break;
        }
      }
      const renderListItem = (it) => {
        let prefix = "";
        let rest = it.text;
        if (/^\[ \]\s+/.test(rest)) {
          prefix = `<span class="md-task-checkbox" style="margin-right: 6px; user-select: none;">☐</span>`;
          rest = rest.replace(/^\[ \]\s+/, "");
        } else if (/^\[[xX]\]\s+/.test(rest)) {
          prefix = `<span class="md-task-checkbox checked" style="margin-right: 6px; user-select: none;">☑</span>`;
          rest = rest.replace(/^\[[xX]\]\s+/, "");
        } else if (/^\[[\/\-]\]\s+/.test(rest)) {
          prefix = `<span class="md-task-checkbox partial" style="margin-right: 6px; user-select: none;">◐</span>`;
          rest = rest.replace(/^\[[\/\-]\]\s+/, "");
        }
        const clsAttr = it.indent > 0 ? ` class="ios-list-sub level-${it.indent}"` : "";
        return `<li${clsAttr}>${prefix}${renderInlineMarkdown(rest)}</li>`;
      };
      const itemsHtml = listItems.map(renderListItem).join("");
      const startAttr = (isOrdered && startNum > 1) ? ` start="${startNum}"` : "";
      blocks.push(`<${tag} class="ios-list"${startAttr}>${itemsHtml}</${tag}>`);
      continue;
    }

    // 6.5 Standalone MEDIA:, Markdown Image, or Bare Image Block
    const standaloneImg = matchStandaloneImageLine(trimmed);
    if (standaloneImg) {
      blocks.push(buildImageThumbnailCard(standaloneImg.origUrl, standaloneImg.thumbUrl, standaloneImg.alt));
      i++;
      continue;
    }

    // 6.6 Standalone Agent Embed Block
    const standaloneEmbedMatch = trimmed.match(/^<agent-embed\b[^>]*?\bsrc=["']([^"']+)["'][^>]*>(?:\s*<\/agent-embed>)?$/i);
    if (standaloneEmbedMatch) {
      blocks.push(buildAgentEmbedCard(htmlUnescape(standaloneEmbedMatch[1])));
      i++;
      continue;
    }

    // 7. Paragraph
    const paraLines = [line];
    i++;
    while (i < lines.length) {
      const nextLine = lines[i];
      const nTrimmed = nextLine.trim();
      const nPipelessTable = !isPipeTableLine(nTrimmed) && nTrimmed.includes("|") && (i + 1 < lines.length) && isTableSepRow(parseTableRow(lines[i + 1].trim()));
      if (!nTrimmed ||
          matchStandaloneImageLine(nTrimmed) ||
          /^<agent-embed\b/i.test(nTrimmed) ||
          isHtmlBlockTagStart(nTrimmed, "details") ||
          nTrimmed.startsWith(":::math-block ") ||
          nTrimmed.startsWith(":::plugin-card") ||
          matchTopLevelMathEnvOpen(nTrimmed) ||
          nTrimmed.startsWith("```") ||
          nTrimmed.startsWith("~~~") ||
          nTrimmed.startsWith("#") ||
          nTrimmed === "---" || nTrimmed === "***" || nTrimmed === "___" ||
          (nTrimmed.startsWith("|") && nTrimmed.endsWith("|")) ||
          nPipelessTable ||
          nTrimmed.startsWith(">") ||
          nTrimmed.startsWith("- ") || nTrimmed.startsWith("* ") || nTrimmed.startsWith("+ ") || nTrimmed.startsWith("• ") ||
          /^\d+[.)]\s/.test(nTrimmed)) {
        break;
      }
      paraLines.push(nextLine);
      i++;
    }
    const paraHtml = renderInlineMarkdown(paraLines.join("\n")).replace(/\n/g, "<br/>");
    blocks.push(`<p>${paraHtml}</p>`);
  }

  return blocks.join("");
}

window.copyCode = function(btn) {
  const card = btn.closest(".code-block-card");
  if (!card) return;
  const codeEl = card.querySelector("code");
  if (!codeEl) return;
  const text = codeEl.textContent || codeEl.innerText;
  const doCopy = typeof window.copyTextToClipboard === "function"
    ? window.copyTextToClipboard(text)
    : (navigator.clipboard?.writeText ? navigator.clipboard.writeText(text).then(() => true, () => false) : Promise.resolve(false));
  Promise.resolve(doCopy).then((ok) => {
    if (!ok) return;
    const span = btn.querySelector("span");
    if (span) {
      const orig = span.textContent;
      span.textContent = _mdT("已复制");
      btn.classList.add("copied");
      setTimeout(() => {
        span.textContent = orig;
        btn.classList.remove("copied");
      }, 1500);
    }
  });
};

window.copyMermaidCode = function(btn) {
  const card = btn.closest(".mermaid-card");
  if (!card) return;
  const codeEl = card.querySelector(".mermaid-code-wrap code");
  if (!codeEl) return;
  const text = codeEl.textContent || codeEl.innerText;
  const doCopy = typeof window.copyTextToClipboard === "function"
    ? window.copyTextToClipboard(text)
    : (navigator.clipboard?.writeText ? navigator.clipboard.writeText(text).then(() => true, () => false) : Promise.resolve(false));
  Promise.resolve(doCopy).then((ok) => {
    if (!ok) return;
    const span = btn.querySelector("span");
    if (span) {
      const orig = span.textContent;
      span.textContent = _mdT("已复制");
      btn.classList.add("copied");
      setTimeout(() => {
        span.textContent = orig;
        btn.classList.remove("copied");
      }, 1500);
    }
  });
};

window.toggleMermaidCard = function(btn, mode) {
  const card = btn.closest(".mermaid-card");
  if (!card) return;
  const toggleBtns = card.querySelectorAll(".mermaid-toggle-btn");
  toggleBtns.forEach(b => b.classList.remove("active"));
  btn.classList.add("active");

  const diagWrap = card.querySelector(".mermaid-diagram-wrap");
  const codeWrap = card.querySelector(".mermaid-code-wrap");

  if (mode === "code") {
    if (diagWrap) diagWrap.style.display = "none";
    if (codeWrap) codeWrap.style.display = "block";
  } else {
    if (diagWrap) diagWrap.style.display = "flex";
    if (codeWrap) codeWrap.style.display = "none";
  }
};

window.toggleLatexCard = function(btn, mode) {
  const card = btn.closest(".latex-card");
  if (!card) return;
  const toggleBtns = card.querySelectorAll(".latex-toggle-btn");
  toggleBtns.forEach(b => b.classList.remove("active"));
  btn.classList.add("active");

  const formulaWrap = card.querySelector(".latex-formula-wrap");
  const previewWrap = card.querySelector(".latex-preview-wrap");
  const codeWrap = card.querySelector(".latex-code-wrap");

  if (mode === "code") {
    if (formulaWrap) formulaWrap.style.display = "none";
    if (previewWrap) previewWrap.style.display = "none";
    if (codeWrap) codeWrap.style.display = "block";
  } else if (mode === "preview") {
    if (formulaWrap) formulaWrap.style.display = "none";
    if (codeWrap) codeWrap.style.display = "none";
    if (previewWrap) previewWrap.style.display = "block";
  } else {
    if (codeWrap) codeWrap.style.display = "none";
    if (previewWrap) previewWrap.style.display = "none";
    if (formulaWrap) formulaWrap.style.display = "block";
  }
};

window.copyLatexCode = function(btn) {
  const card = btn.closest(".latex-card");
  if (!card) return;
  const codeEl = card.querySelector(".latex-code-wrap code");
  if (!codeEl) return;
  const text = codeEl.textContent || codeEl.innerText || "";
  const doCopy = typeof window.copyTextToClipboard === "function"
    ? window.copyTextToClipboard(text)
    : (navigator.clipboard?.writeText ? navigator.clipboard.writeText(text).then(() => true, () => false) : Promise.resolve(false));
  Promise.resolve(doCopy).then((ok) => {
    if (!ok) return;
    const span = btn.querySelector("span");
    if (span) {
      const orig = span.textContent;
      span.textContent = _mdT("已复制");
      btn.classList.add("copied");
      setTimeout(() => {
        span.textContent = orig;
        btn.classList.remove("copied");
      }, 1500);
    }
  });
};

// --- Interactive Photo Carousel Helpers ---
function renderCarouselBlock(lines, depth = 1) {
  const slides = [];
  let curLines = [];
  let curTitle = null;
  const slideRegex = /^<!--\s*slide(?::\s*([^>]*))?\s*-->$/i;

  for (const line of lines) {
    const trimmed = line.trim();
    const match = trimmed.match(slideRegex);
    if (match) {
      const joined = curLines.join("\n").trim();
      if (joined) {
        slides.push({ title: curTitle, content: joined });
      }
      curLines = [];
      curTitle = match[1] ? match[1].trim() : null;
    } else {
      curLines.push(line);
    }
  }
  const lastJoined = curLines.join("\n").trim();
  if (lastJoined) {
    slides.push({ title: curTitle, content: lastJoined });
  }

  if (slides.length === 0) return "";

  const carouselId = "carousel-" + Math.random().toString(36).slice(2, 9);
  const total = slides.length;

  const slidesHtml = slides.map((s, idx) => {
    return `<div class="carousel-slide-pane ${idx === 0 ? "active" : ""}" data-index="${idx}">
      ${renderMarkdown(s.content, { _depth: depth })}
    </div>`;
  }).join("");

  const dotsHtml = total > 1 ? `
    <div class="carousel-dots-row">
      ${slides.map((_, idx) => `
        <span class="carousel-dot ${idx === 0 ? "active" : ""}" data-index="${idx}" data-media-action="carousel-dot" role="button" tabindex="0"></span>
      `).join("")}
    </div>
  ` : "";

  return `
    <div class="carousel-card" id="${carouselId}" data-current="0" data-total="${total}">
      <div class="carousel-header">
        <div class="carousel-title-group">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="carousel-icon">
            <rect x="3" y="3" width="18" height="18" rx="2" ry="2"></rect>
            <circle cx="8.5" cy="8.5" r="1.5"></circle>
            <polyline points="21 15 16 10 5 21"></polyline>
          </svg>
          <span class="carousel-title">${escapeHtml(_mdT("照片轮播"))}</span>
          <span class="carousel-counter-badge"><span class="carousel-current-num">1</span> / ${total}</span>
        </div>
        <div class="carousel-nav-buttons">
          <button class="carousel-nav-btn btn-prev" disabled data-media-action="carousel-nav" data-dir="-1" type="button" aria-label="${escapeHtml(_mdT("上一张"))}">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
              <polyline points="15 18 9 12 15 6"></polyline>
            </svg>
            <span>${escapeHtml(_mdT("上一张"))}</span>
          </button>
          <button class="carousel-nav-btn btn-next" ${total <= 1 ? "disabled" : ""} data-media-action="carousel-nav" data-dir="1" type="button" aria-label="${escapeHtml(_mdT("下一张"))}">
            <span>${escapeHtml(_mdT("下一张"))}</span>
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
              <polyline points="9 18 15 12 9 6"></polyline>
            </svg>
          </button>
        </div>
      </div>
      <div class="carousel-viewport">
        ${slidesHtml}
      </div>
      ${dotsHtml}
    </div>
  `;
}

window.navigateCarousel = function(btn, dir) {
  const card = btn.closest(".carousel-card");
  if (!card) return;
  const current = parseInt(card.getAttribute("data-current") || "0", 10);
  const total = parseInt(card.getAttribute("data-total") || "1", 10);
  const next = current + dir;
  if (next < 0 || next >= total) return;
  setCarouselIndex(card, next);
};

window.jumpCarouselDot = function(dot, targetIdx) {
  const card = dot.closest(".carousel-card");
  if (!card) return;
  setCarouselIndex(card, targetIdx);
};

function setCarouselIndex(card, targetIdx) {
  const total = parseInt(card.getAttribute("data-total") || "1", 10);
  if (targetIdx < 0 || targetIdx >= total) return;
  card.setAttribute("data-current", targetIdx.toString());

  const counterEl = card.querySelector(".carousel-current-num");
  if (counterEl) counterEl.textContent = (targetIdx + 1).toString();

  const prevBtn = card.querySelector(".carousel-nav-btn.btn-prev");
  const nextBtn = card.querySelector(".carousel-nav-btn.btn-next");
  if (prevBtn) prevBtn.disabled = (targetIdx === 0);
  if (nextBtn) nextBtn.disabled = (targetIdx >= total - 1);

  const slides = card.querySelectorAll(".carousel-slide-pane");
  slides.forEach((s, idx) => {
    if (idx === targetIdx) {
      s.classList.add("active");
    } else {
      s.classList.remove("active");
    }
  });

  const dots = card.querySelectorAll(".carousel-dot");
  dots.forEach((d, idx) => {
    if (idx === targetIdx) {
      d.classList.add("active");
    } else {
      d.classList.remove("active");
    }
  });
}
window.setCarouselIndex = setCarouselIndex;

let mermaidInitialized = false;
let mermaidThemeInitialized = "";

function getMermaidThemeKey() {
  try {
    if (typeof window !== "undefined" && typeof window.isWebDarkTheme === "function") {
      return window.isWebDarkTheme() ? "dark" : "default";
    }
    if (typeof document !== "undefined" && document.documentElement) {
      const attr = document.documentElement.getAttribute("data-theme");
      if (attr === "light") return "default";
      if (attr === "dark") return "dark";
    }
    return !(typeof window !== "undefined" && window.matchMedia && window.matchMedia("(prefers-color-scheme: light)").matches) ? "dark" : "default";
  } catch (_) {
    return "dark";
  }
}

function initMermaidIfNeeded() {
  if (typeof mermaid === "undefined") return false;
  const theme = getMermaidThemeKey();
  if (!mermaidInitialized || mermaidThemeInitialized !== theme) {
    try {
      mermaid.initialize({
        startOnLoad: false,
        theme,
        securityLevel: "strict",
        fontFamily: "-apple-system, BlinkMacSystemFont, 'SF Pro Display', 'SF Pro Text', 'PingFang SC', sans-serif"
      });
      mermaidInitialized = true;
      mermaidThemeInitialized = theme;
    } catch (e) {
      console.warn("Failed to initialize mermaid:", e);
    }
  }
  return mermaidInitialized;
}

const SVG_ALLOWED_TAGS = new Set([
  "svg", "g", "path", "rect", "circle", "ellipse", "line", "polyline", "polygon",
  "text", "tspan", "textpath", "defs", "marker", "clippath", "mask", "pattern",
  "lineargradient", "radialgradient", "stop", "use", "symbol", "title", "desc",
  "metadata", "style", "foreignobject", "switch", "image",
  // Safe HTML label tags rendered inside Mermaid <foreignObject>
  "div", "span", "p", "br", "b", "strong", "i", "em", "u", "s", "code", "pre",
  "sub", "sup", "ul", "ol", "li", "table", "thead", "tbody", "tr", "th", "td",
  "hr", "blockquote", "h1", "h2", "h3", "h4", "h5", "h6", "a"
]);

let sanitizeSvgScopeSeq = 0;

const SVG_SAFE_SCOPE_ID_RE = /^(?:mermaid|mgy-svg)-[A-Za-z0-9_-]{1,56}$/;
const SVG_URL_PRESENTATION_ATTRS = new Set([
  "fill", "stroke", "filter", "mask", "clip-path",
  "marker-start", "marker-mid", "marker-end", "cursor", "shape-inside"
]);

function decodeCssEscapesForSanitizer(cssText) {
  return String(cssText || "")
    .replace(/\u0000/g, "")
    .replace(/\\([0-9a-fA-F]{1,6})\s?/g, (_, hex) => {
      const cp = parseInt(hex, 16);
      if (!Number.isFinite(cp) || cp <= 0 || cp > 0x10ffff) return "";
      try { return String.fromCodePoint(cp); } catch (_) { return ""; }
    })
    .replace(/\\([^\r\n\f0-9a-fA-F])/g, "$1");
}

function sanitizeSvgStyleDeclarations(cssText) {
  return decodeCssEscapesForSanitizer(cssText)
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/@import\b[^;]*;?/gi, "")
    .replace(/expression\s*\([^)]*\)/gi, "")
    .replace(/(?:behavior|-moz-binding)\s*:[^;"]*;?/gi, "")
    .replace(/(?:-webkit-)?image-set\s*\([^)]*\)/gi, "none")
    .replace(/url\s*\(\s*(['"]?)\s*(?!#)[^)]*\)/gi, "url($1about:invalid#$1)")
    .replace(/</g, "\\3c ");
}

function scopeSvgCssBlock(cssText, scopeId, _depth = 0) {
  if (_depth > 12) return "";
  const cleaned = sanitizeSvgStyleDeclarations(cssText);
  if (!scopeId) return cleaned;
  const prefix = `#${scopeId}`;
  const isAlreadyScopedToPrefix = (sel) => {
    if (!sel.startsWith(prefix)) return false;
    let idx = prefix.length;
    if (idx === sel.length) return true;
    const first = sel[idx];
    if (first === "+" || first === "~") return false;
    if (first === ">") return true;
    if (/\s/.test(first)) {
      while (idx < sel.length && /\s/.test(sel[idx])) idx++;
      return idx < sel.length && sel[idx] !== "+" && sel[idx] !== "~";
    }
    if (first !== "." && first !== ":" && first !== "[") return false;
    let parenDepth = 0;
    let bracketDepth = 0;
    let quote = "";
    while (idx < sel.length) {
      const c = sel[idx];
      if (quote) {
        if (c === "\\") idx++;
        else if (c === quote) quote = "";
      } else if (c === '"' || c === "'") {
        quote = c;
      } else if (c === "[") {
        bracketDepth++;
      } else if (c === "]") {
        if (bracketDepth > 0) bracketDepth--;
      } else if (c === "(") {
        parenDepth++;
      } else if (c === ")") {
        if (parenDepth > 0) parenDepth--;
      } else if (bracketDepth === 0 && parenDepth === 0) {
        if (c === "+" || c === "~") return false;
        if (c === ">") return true;
        if (/\s/.test(c)) {
          let k = idx;
          while (k < sel.length && /\s/.test(sel[k])) k++;
          return k >= sel.length || (sel[k] !== "+" && sel[k] !== "~");
        }
      }
      idx++;
    }
    return true;
  };
  const scopeSelectorList = (selText) =>
    selText
      .split(",")
      .map((raw) => raw.trim())
      .filter(Boolean)
      .map((sel) => (isAlreadyScopedToPrefix(sel) ? sel : `${prefix} ${sel}`))
      .join(", ");

  let out = "";
  let i = 0;
  const n = cleaned.length;
  while (i < n) {
    while (i < n && /\s/.test(cleaned[i])) {
      out += cleaned[i++];
    }
    if (i >= n) break;
    let headStart = i;
    let headQuote = "";
    while (i < n) {
      const ch = cleaned[i];
      if (headQuote) {
        if (ch === "\\" && i + 1 < n) { i += 2; continue; }
        if (ch === headQuote || ch === "\n" || ch === "\r" || ch === "\f") headQuote = "";
        i++;
        continue;
      }
      if (ch === '"' || ch === "'") { headQuote = ch; i++; continue; }
      if (ch === "{" || ch === ";") break;
      i++;
    }
    if (i >= n) break;
    if (cleaned[i] === ";") {
      // Drop standalone at-rules such as @charset/@namespace/@import
      i++;
      continue;
    }
    const header = cleaned.slice(headStart, i).trim();
    i++; // consume '{'
    const bodyStart = i;
    let depth = 1;
    let bodyQuote = "";
    while (i < n && depth > 0) {
      const ch = cleaned[i];
      if (bodyQuote) {
        if (ch === "\\" && i + 1 < n) { i += 2; continue; }
        if (ch === bodyQuote || ch === "\n" || ch === "\r" || ch === "\f") bodyQuote = "";
        i++;
        continue;
      }
      if (ch === '"' || ch === "'") { bodyQuote = ch; i++; continue; }
      if (ch === "{") depth++;
      else if (ch === "}") depth--;
      i++;
    }
    const body = cleaned.slice(bodyStart, depth === 0 ? i - 1 : i);
    const lowerHeader = header.toLowerCase();
    if (lowerHeader.startsWith("@font-face")) {
      continue;
    }
    if (lowerHeader.startsWith("@keyframes") || lowerHeader.startsWith("@-webkit-keyframes")) {
      out += `${header}{${body}}`;
    } else if (lowerHeader.startsWith("@media") || lowerHeader.startsWith("@supports")) {
      out += `${header}{${scopeSvgCssBlock(body, scopeId, _depth + 1)}}`;
    } else if (lowerHeader.startsWith("@")) {
      continue;
    } else {
      const scopedSel = scopeSelectorList(header);
      if (scopedSel) out += `${scopedSel}{${body}}`;
    }
  }
  return out;
}

function sanitizeSVG(svgStr) {
  if (!svgStr) return "";
  if (typeof DOMParser === "undefined") {
    return "";
  }
  try {
    const parser = new DOMParser();
    const doc = parser.parseFromString(String(svgStr), "text/html");
    const svgEl = doc.querySelector("svg");
    if (!svgEl) return "";

    const elements = [svgEl, ...Array.from(svgEl.querySelectorAll("*"))];
    const hasStyleTag = elements.some((el) => (el.tagName || "").toLowerCase() === "style");
    let scopeId = typeof svgEl.getAttribute === "function" ? (svgEl.getAttribute("id") || "").trim() : "";
    if (!SVG_SAFE_SCOPE_ID_RE.test(scopeId)) {
      if (hasStyleTag && typeof svgEl.setAttribute === "function") {
        scopeId = `mgy-svg-${++sanitizeSvgScopeSeq}`;
        svgEl.setAttribute("id", scopeId);
      } else {
        scopeId = "";
      }
    }

    for (const el of elements) {
      if (!el.parentNode && el !== svgEl) continue;
      const tag = (el.tagName || "").toLowerCase();
      if (!SVG_ALLOWED_TAGS.has(tag)) {
        el.remove();
        continue;
      }
      if (tag === "style") {
        el.textContent = scopeSvgCssBlock(el.textContent, scopeId);
      }
      const attrs = Array.from(el.attributes || []);
      for (const attr of attrs) {
        const name = attr.name.toLowerCase();
        const val = (attr.value || "").trim();
        if (name.startsWith("on") || name === "srcdoc" || name === "formaction") {
          el.removeAttribute(attr.name);
          continue;
        }
        if (name === "style") {
          el.setAttribute("style", sanitizeSvgStyleDeclarations(val));
          continue;
        }
        if (name === "href" || name === "xlink:href" || name === "src") {
          if (val.startsWith("#")) continue;
          if (tag === "use") {
            el.removeAttribute(attr.name);
            continue;
          }
          if (tag === "image" && /^data:image\/(?:png|jpeg|jpg|gif|webp);base64,[A-Za-z0-9+/=\s]+$/i.test(val)) {
            continue;
          }
          if (typeof isSafeURL === "function" && isSafeURL(val)) {
            if (tag === "a") {
              el.setAttribute("rel", "noopener noreferrer");
              el.setAttribute("target", "_blank");
            }
            continue;
          }
          el.removeAttribute(attr.name);
          continue;
        }
        if (SVG_URL_PRESENTATION_ATTRS.has(name) || /(?:url|image-set)\s*\(/i.test(val)) {
          const safeVal = sanitizeSvgStyleDeclarations(val);
          if (safeVal !== val) {
            el.setAttribute(attr.name, safeVal);
          }
        }
      }
    }
    return svgEl.outerHTML;
  } catch (_) {
    return "";
  }
}

let mermaidLoadPromise = null;
function loadMermaidScript() {
  if (typeof mermaid !== "undefined") return Promise.resolve();
  if (mermaidLoadPromise) return mermaidLoadPromise;
  mermaidLoadPromise = new Promise((resolve, reject) => {
    const script = document.createElement("script");
    script.src = "/mermaid.min.js?v=1";
    script.async = true;
    script.onload = () => resolve();
    script.onerror = (e) => {
      mermaidLoadPromise = null;
      reject(e);
    };
    document.head.appendChild(script);
  });
  return mermaidLoadPromise;
}

function repairMermaid(code) {
  if (!code || typeof code !== 'string') return code;
  try {
    const lines = code.split('\n');
    const repairedLines = lines.map(function(line) {
      let l = line;
      const trimmed = l.trim();
      if (trimmed.indexOf('%%') === 0 || trimmed.indexOf('graph ') === 0 || trimmed.indexOf('flowchart ') === 0 || trimmed.indexOf('sequenceDiagram') === 0 || trimmed.indexOf('classDiagram') === 0 || trimmed.indexOf('stateDiagram') === 0 || trimmed.indexOf('erDiagram') === 0) {
        return l;
      }

      const stashedStrings = [];
      l = l.replace(/"([^"\\]*(?:\\.[^"\\]*)*)"/g, function(match) {
        const token = '___STR_' + stashedStrings.length + '___';
        stashedStrings.push(match);
        return token;
      });

      // Subgraph with unquoted sensitive characters: subgraph ID[content]
      l = l.replace(/^(\s*subgraph\s+)([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\[([^\[\]\r\n]+)\](?=[^\]]|$)/g, function(match, prefix, id, content) {
        const cTrim = content.trim();
        if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
        if (/[()[\]{}+*#;:]/.test(cTrim)) {
          const safe = cTrim.replace(/"/g, "'");
          const token = '___STR_' + stashedStrings.length + '___';
          stashedStrings.push('"' + safe + '"');
          return prefix + id + '[' + token + ']';
        }
        return match;
      });

      // Bare subgraph title without brackets containing sensitive characters (e.g. subgraph Container 1: 40ft FCL (4,000 Gallons))
      l = l.replace(/^(\s*subgraph\s+)([^\r\n]+)$/g, function(match, prefix, rest) {
        const rTrim = rest.trim();
        if (!rTrim || rTrim.indexOf('[') !== -1) return match;
        if (rTrim.indexOf('___STR_') === 0 && rTrim.slice(-3) === '___') return match;
        if (/[()[\]{}+*#;:,]/.test(rTrim)) {
          const safe = rTrim.replace(/"/g, "'");
          const token = '___STR_' + stashedStrings.length + '___';
          stashedStrings.push('"' + safe + '"');
          return prefix + token;
        }
        return match;
      });

      // Double curly braces (Hexagon): ID{{content}}
      l = l.replace(/(^|[>\s\-|&,;])([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\{\{([^{}\r\n]+)\}\}(?=[^}]|$)/g, function(match, prefix, id, content) {
        const cTrim = content.trim();
        if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
        if (/[()[\]{}+*#;:]/.test(cTrim)) {
          const safe = cTrim.replace(/"/g, "'");
          const token = '___STR_' + stashedStrings.length + '___';
          stashedStrings.push('"' + safe + '"');
          return prefix + id + '{{' + token + '}}';
        }
        return match;
      });

      // Single curly braces (Rhombus/Diamond): ID{content}
      l = l.replace(/(^|[>\s\-|&,;])([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\{([^{}\r\n]+)\}(?=[^}]|$)/g, function(match, prefix, id, content) {
        const cTrim = content.trim();
        if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
        if (/[()[\]{}+*#;:]/.test(cTrim)) {
          const safe = cTrim.replace(/"/g, "'");
          const token = '___STR_' + stashedStrings.length + '___';
          stashedStrings.push('"' + safe + '"');
          return prefix + id + '{' + token + '}';
        }
        return match;
      });

      // Square brackets: ID[content]
      l = l.replace(/(^|[>\s\-|&,;])([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\[([^\[\]\r\n]+)\](?=[^\]]|$)/g, function(match, prefix, id, content) {
        const cTrim = content.trim();
        if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
        if (cTrim.indexOf('(') === 0 && cTrim.slice(-1) === ')') return match;
        if (/[()[\]{}+*#;:]/.test(cTrim)) {
          const safe = cTrim.replace(/"/g, "'");
          const token = '___STR_' + stashedStrings.length + '___';
          stashedStrings.push('"' + safe + '"');
          return prefix + id + '[' + token + ']';
        }
        return match;
      });

      // Round parentheses with nested parentheses: ID(outer (inner) tail)
      l = l.replace(/(^|[>\s\-|&,;])([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\((?![(\[])([^()\r\n]*\([^()\r\n]*\)[^()\r\n]*)\)/g, function(match, prefix, id, content) {
        const cTrim = content.trim();
        if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
        const safe = cTrim.replace(/"/g, "'");
        const token = '___STR_' + stashedStrings.length + '___';
        stashedStrings.push('"' + safe + '"');
        return prefix + id + '(' + token + ')';
      });

      // Round parentheses: ID(content)
      l = l.replace(/(^|[>\s\-|&,;])([A-Za-z0-9_\-\u4e00-\u9fa5]+)\s*\(([^()\r\n]+)\)(?=[^)]|$)/g, function(match, prefix, id, content) {
        const cTrim = content.trim();
        if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
        if (cTrim.indexOf('[') === 0 && cTrim.slice(-1) === ']') return match;
        if (/[()[\]{}+*#;:]/.test(cTrim)) {
          const safe = cTrim.replace(/"/g, "'");
          const token = '___STR_' + stashedStrings.length + '___';
          stashedStrings.push('"' + safe + '"');
          return prefix + id + '(' + token + ')';
        }
        return match;
      });

      // Restore stashed strings
      for (let i = 0; i < stashedStrings.length; i++) {
        l = l.split('___STR_' + i + '___').join(stashedStrings[i]);
      }

      return l;
    });

    return repairedLines.join('\n');
  } catch (e) {
    return code;
  }
}

function cleanupMermaidTemp(id) {
  if (!id || typeof document === "undefined") return;
  ["d" + id, id, "i" + id].forEach((elId) => {
    const el = typeof document.getElementById === "function" ? document.getElementById(elId) : null;
    if (el && typeof el.remove === "function") el.remove();
  });
}

const MERMAID_SVG_CACHE = new Map();
const MAX_MERMAID_SVG_CACHE = 64;

function setMermaidSvgCache(key, svg) {
  if (!key || !svg) return;
  if (MERMAID_SVG_CACHE.has(key)) {
    MERMAID_SVG_CACHE.delete(key);
  }
  while (MERMAID_SVG_CACHE.size >= MAX_MERMAID_SVG_CACHE) {
    const oldest = MERMAID_SVG_CACHE.keys().next().value;
    if (oldest !== undefined) MERMAID_SVG_CACHE.delete(oldest);
    else break;
  }
  MERMAID_SVG_CACHE.set(key, svg);
}

let mermaidRenderCounter = 0;
async function renderAllMermaidDiagrams(root = document) {
  const targets = (root && root.querySelectorAll) ? root.querySelectorAll('.mermaid-render-target[data-processed="false"]') : [];
  if (!targets || targets.length === 0) return;

  const themeKey = getMermaidThemeKey();
  const uncached = [];
  for (const target of targets) {
    const rawEncoded = target.getAttribute("data-raw-code") || "";
    let code = "";
    try {
      code = decodeURIComponent(rawEncoded);
    } catch {
      code = rawEncoded;
    }
    const cacheKey = `${themeKey}:${fnv1aHash(code)}`;
    if (MERMAID_SVG_CACHE.has(cacheKey)) {
      const cachedSvg = MERMAID_SVG_CACHE.get(cacheKey);
      MERMAID_SVG_CACHE.delete(cacheKey);
      MERMAID_SVG_CACHE.set(cacheKey, cachedSvg);
      target.setAttribute("data-processed", "true");
      if (target.isConnected !== false) {
        target.innerHTML = cachedSvg;
      }
      continue;
    }
    target.setAttribute("data-processed", "pending");
    uncached.push({ target, code, cacheKey });
  }

  if (uncached.length === 0) return;

  if (typeof mermaid === "undefined") {
    try {
      await loadMermaidScript();
    } catch (e) {
      for (const { target } of uncached) {
        if (target.getAttribute("data-processed") === "pending") {
          target.setAttribute("data-processed", "false");
        }
      }
      console.warn("Failed to load mermaid.min.js on demand:", e);
      return;
    }
  }
  initMermaidIfNeeded();

  for (const { target, code, cacheKey } of uncached) {
    target.setAttribute("data-processed", "true");

    const uniqueId = `mermaid-svg-${Date.now()}-${++mermaidRenderCounter}`;
    let retryId = null;
    try {
      let codeToRender = code;
      let repairedUsed = false;
      if (typeof mermaid.parse === "function") {
        try {
          const parsed = await mermaid.parse(code);
          if (parsed === false) throw new Error("Mermaid syntax error");
        } catch (parseErr) {
          const repaired = repairMermaid(code);
          if (repaired && repaired !== code) {
            const retryParsed = await mermaid.parse(repaired);
            if (retryParsed === false) throw parseErr;
            codeToRender = repaired;
            repairedUsed = true;
          } else {
            throw parseErr;
          }
        }
      }

      let result;
      try {
        result = await mermaid.render(uniqueId, codeToRender);
      } catch (renderErr) {
        cleanupMermaidTemp(uniqueId);
        if (!repairedUsed) {
          const repaired = repairMermaid(codeToRender);
          if (repaired && repaired !== codeToRender) {
            retryId = `mermaid-svg-${Date.now()}-${++mermaidRenderCounter}`;
            result = await mermaid.render(retryId, repaired);
          } else {
            throw renderErr;
          }
        } else {
          throw renderErr;
        }
      }
      cleanupMermaidTemp(uniqueId);
      if (retryId) cleanupMermaidTemp(retryId);

      const cleanSvg = sanitizeSVG(result.svg);
      if (cleanSvg) {
        setMermaidSvgCache(cacheKey, cleanSvg);
      }
      if (!target.isConnected) continue;
      target.innerHTML = cleanSvg;
      if (typeof result.bindFunctions === "function") {
        result.bindFunctions(target);
      }
    } catch (err) {
      cleanupMermaidTemp(uniqueId);
      if (retryId) cleanupMermaidTemp(retryId);
      if (!target.isConnected) continue;
      console.warn("Mermaid render error:", err);

      target.innerHTML = `
        <div class="mermaid-error">
          <div style="font-weight:600;margin-bottom:4px;">${escapeHtml(_mdT("图表解析错误"))}</div>
          <div style="font-size:11px;opacity:0.85;">${escapeHtml(err.message || String(err))}</div>
        </div>
      `;
    }
  }
}
window.renderAllMermaidDiagrams = renderAllMermaidDiagrams;

// Markdown & LaTeX Parsing Memory Cache (LRU with ~8 MiB byte budget)
const markdownCache = new Map();
const MAX_MARKDOWN_CACHE_ENTRIES = 1000;
const MAX_MARKDOWN_CACHE_BYTES = 8 * 1024 * 1024;
const MAX_MARKDOWN_CACHE_SINGLE_BYTES = 2 * 1024 * 1024;
let markdownCacheBytes = 0;

function clearMarkdownCache() {
  markdownCache.clear();
  markdownCacheBytes = 0;
}

function clearMediaCaches() {
  clearMarkdownCache();
  if (typeof MERMAID_SVG_CACHE !== "undefined" && MERMAID_SVG_CACHE?.clear) MERMAID_SVG_CACHE.clear();
  if (typeof CODE_HIGHLIGHT_CACHE !== "undefined" && CODE_HIGHLIGHT_CACHE?.clear) CODE_HIGHLIGHT_CACHE.clear();
  if (typeof katexRenderCache !== "undefined" && katexRenderCache?.clear) katexRenderCache.clear();
  if (typeof agentEmbedContentCache !== "undefined" && agentEmbedContentCache?.clear) agentEmbedContentCache.clear();
  if (typeof streamingMdMemo !== "undefined" && streamingMdMemo) {
    streamingMdMemo.sessionId = (streamingMdMemo.sessionId || 0) + 1;
    streamingMdMemo.fullPrefix = "";
    streamingMdMemo.prefixHtml = "";
  }
}
if (typeof window !== "undefined") {
  window.clearMarkdownCache = clearMarkdownCache;
  window.clearMediaCaches = clearMediaCaches;
}

function setMarkdownCacheEntry(key, html) {
  const bytes = typeof html === "string" ? html.length * 2 : 0;
  if (bytes > MAX_MARKDOWN_CACHE_SINGLE_BYTES) return;
  if (markdownCache.has(key)) {
    const prev = markdownCache.get(key);
    markdownCacheBytes = Math.max(0, markdownCacheBytes - (typeof prev === "string" ? prev.length * 2 : 0));
    markdownCache.delete(key);
  }
  while (
    markdownCache.size > 0 &&
    (markdownCache.size >= MAX_MARKDOWN_CACHE_ENTRIES || markdownCacheBytes + bytes > MAX_MARKDOWN_CACHE_BYTES)
  ) {
    const oldestKey = markdownCache.keys().next().value;
    if (oldestKey === undefined) break;
    const oldestVal = markdownCache.get(oldestKey);
    markdownCacheBytes = Math.max(0, markdownCacheBytes - (typeof oldestVal === "string" ? oldestVal.length * 2 : 0));
    markdownCache.delete(oldestKey);
  }
  markdownCache.set(key, html);
  markdownCacheBytes += bytes;
}

/** FNV-1a hash combined with length and tail slice to prevent 32-bit collisions */
function fnv1aHash(str) {
  let hash = 0x811c9dc5;
  for (let i = 0; i < str.length; i++) {
    hash ^= str.charCodeAt(i);
    hash = (hash * 0x01000193) >>> 0;
  }
  return `${str.length}:${hash.toString(36)}:${str.slice(-16)}`;
}

// Streaming O(delta) block-level memo: caches already-closed leading blocks of the active
// streaming message without polluting global markdownCache with partial prefixes.
let streamingMdMemo = { sessionId: 0, fullPrefix: "", prefixHtml: "" };

if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
  window.addEventListener("mgy:languagechange", () => {
    clearMarkdownCache();
    streamingMdMemo = { sessionId: streamingMdMemo.sessionId + 1, fullPrefix: "", prefixHtml: "" };
    if (typeof document === "undefined") return;
    document.querySelectorAll('.mermaid-toggle-btn[data-mode="diagram"]').forEach((el) => { el.textContent = _mdT("图表"); });
    document.querySelectorAll('.mermaid-toggle-btn[data-mode="code"]').forEach((el) => { el.textContent = _mdT("代码"); });
    document.querySelectorAll('.latex-toggle-btn[data-mode="formula"]').forEach((el) => { el.textContent = _mdT("公式"); });
    document.querySelectorAll('.latex-toggle-btn[data-mode="preview"]').forEach((el) => { el.textContent = _mdT("预览"); });
    document.querySelectorAll(".code-copy-btn").forEach((btn) => {
      btn.setAttribute("aria-label", _mdT("复制代码"));
      const sp = btn.querySelector("span");
      if (sp) sp.textContent = btn.classList.contains("copied") ? _mdT("已复制") : _mdT("复制");
    });
    document.querySelectorAll(".image-thumb-error span").forEach((el) => { el.textContent = _mdT("无法加载图片"); });
    document.querySelectorAll(".image-thumb-badge").forEach((el) => { el.textContent = _mdT("长图"); });
    document.querySelectorAll(".image-thumb-zoom-pill span").forEach((el) => { el.textContent = _mdT("放大查看"); });
    if (typeof window.hydratePluginCards === "function") {
      window.hydratePluginCards(false);
    } else {
      document.querySelectorAll(".plugin-card-install-btn").forEach((el) => { el.textContent = _mdT("一键安装"); });
      document.querySelectorAll(".plugin-card-desc").forEach((el) => { el.textContent = _mdT("来自 Antigravity 官方 / 社区插件市场。安装后自动为您续接对话。"); });
    }
    document.querySelectorAll(".carousel-title").forEach((el) => { el.textContent = _mdT("照片轮播"); });
    document.querySelectorAll(".carousel-nav-btn.btn-prev").forEach((btn) => {
      btn.setAttribute("aria-label", _mdT("上一张"));
      const sp = btn.querySelector("span");
      if (sp) sp.textContent = _mdT("上一张");
    });
    document.querySelectorAll(".carousel-nav-btn.btn-next").forEach((btn) => {
      btn.setAttribute("aria-label", _mdT("下一张"));
      const sp = btn.querySelector("span");
      if (sp) sp.textContent = _mdT("下一张");
    });
    document.querySelectorAll('.agent-embed-action-btn[data-embed-action="refresh"]').forEach((btn) => { btn.title = _mdT("刷新交互组件"); });
    document.querySelectorAll('.agent-embed-action-btn[data-embed-action="fullscreen"]').forEach((btn) => { btn.title = _mdT("全屏查看"); });
    document.querySelectorAll(".mermaid-error > div:first-child").forEach((el) => { el.textContent = _mdT("图表解析错误"); });
  });
}

function findLastSafeMarkdownSplit(chunk, isDocStart) {
  let pos = 0;
  const len = chunk.length;
  let inFence = false;
  let fenceStr = "";
  let inStyle = false;
  let detailsDepth = 0;
  let inFrontmatter = false;
  let fmLinesSeen = 0;
  let dollarParity = 0;
  let mathBracketDepth = 0;
  let mathParenDepth = 0;
  let openMathEnvName = "";
  let openMathEnvDepth = 0;
  let sawNonEmpty = false;
  let candidateBlankEnd = -1;
  let confirmedSplit = -1;

  while (pos < len) {
    const nl = chunk.indexOf("\n", pos);
    const line = nl === -1 ? chunk.slice(pos) : chunk.slice(pos, nl);
    const lineEnd = nl === -1 ? len : nl + 1;
    const trimmed = line.trim();

    if (inFence) {
      if (trimmed.startsWith(fenceStr)) {
        inFence = false;
        fenceStr = "";
      }
      sawNonEmpty = true;
      candidateBlankEnd = -1;
    } else if (openMathEnvName) {
      openMathEnvDepth += countMathEnvDelta(line, openMathEnvName);
      if (openMathEnvDepth <= 0) {
        openMathEnvName = "";
        openMathEnvDepth = 0;
      }
      sawNonEmpty = true;
      candidateBlankEnd = -1;
    } else if (isDocStart && !sawNonEmpty && (trimmed === "---" || trimmed.startsWith("marp:") || (trimmed.includes(":") && (trimmed.startsWith("theme:") || trimmed.startsWith("style:"))))) {
      inFrontmatter = true;
      fmLinesSeen = 1;
      sawNonEmpty = true;
    } else if (inFrontmatter) {
      fmLinesSeen++;
      if (trimmed === "---" || trimmed === "..." || fmLinesSeen > 100 || trimmed.startsWith("# ") || trimmed.startsWith("## ")) {
        inFrontmatter = false;
      }
      candidateBlankEnd = -1;
    } else if (!trimmed) {
      if (
        nl !== -1 &&
        sawNonEmpty &&
        !inFence &&
        !inStyle &&
        !openMathEnvName &&
        detailsDepth === 0 &&
        dollarParity === 0 &&
        mathBracketDepth === 0 &&
        mathParenDepth === 0
      ) {
        candidateBlankEnd = lineEnd;
      }
    } else {
      if (candidateBlankEnd > 0) {
        confirmedSplit = candidateBlankEnd;
        candidateBlankEnd = -1;
      }
      sawNonEmpty = true;
      if (trimmed.startsWith("```") || trimmed.startsWith("~~~")) {
        const fc = trimmed[0];
        let cnt = 0;
        while (cnt < trimmed.length && trimmed[cnt] === fc) cnt++;
        inFence = true;
        fenceStr = fc.repeat(cnt);
      } else {
        const openedEnv = matchTopLevelMathEnvOpen(trimmed);
        if (openedEnv) {
          const delta = countMathEnvDelta(line, openedEnv);
          if (delta > 0) {
            openMathEnvName = openedEnv;
            openMathEnvDepth = delta;
          }
          pos = lineEnd;
          continue;
        }
        const lower = trimmed.toLowerCase();
        if (!inStyle && isHtmlBlockTagStart(trimmed, "style")) inStyle = true;
        if (inStyle && lower.includes("</style>")) inStyle = false;
        if (line.includes("<")) {
          const opens = (line.match(/<details(?=$|[\s>])/gi) || []).length;
          const closes = (line.match(/<\/details>/gi) || []).length;
          detailsDepth = Math.max(0, detailsDepth + opens - closes);
        }
        if (line.includes("$") || line.includes("\\")) {
          const noInline = line.replace(/`[^`]*`/g, "");
          let dblCount = 0;
          for (let k = noInline.indexOf("$$"); k !== -1; ) {
            if (k === 0 || noInline[k - 1] !== "\\") {
              dblCount++;
              k = noInline.indexOf("$$", k + 2);
            } else {
              k = noInline.indexOf("$$", k + 1);
            }
          }
          if (dblCount) dollarParity = (dollarParity + dblCount) & 1;
          const bOpen = (noInline.match(/\\\[/g) || []).length;
          const bClose = (noInline.match(/\\\]/g) || []).length;
          mathBracketDepth = Math.max(0, mathBracketDepth + bOpen - bClose);
          const pOpen = (noInline.match(/\\\(/g) || []).length;
          const pClose = (noInline.match(/\\\)/g) || []).length;
          mathParenDepth = Math.max(0, mathParenDepth + pOpen - pClose);
        }
      }
    }
    pos = lineEnd;
  }
  return confirmedSplit;
}

function getStreamingMarkdownParts(md) {
  if (!md) {
    return {
      sessionId: streamingMdMemo.sessionId,
      reset: false,
      prefixLen: 0,
      prefixHtml: "",
      newlySealedHtml: "",
      tailHtml: "",
      fullHtml: "",
    };
  }
  let reset = false;
  if (!streamingMdMemo.fullPrefix || !md.startsWith(streamingMdMemo.fullPrefix)) {
    streamingMdMemo = {
      sessionId: streamingMdMemo.sessionId + 1,
      fullPrefix: "",
      prefixHtml: "",
    };
    reset = true;
  }
  let rest = md.slice(streamingMdMemo.fullPrefix.length);
  let newlySealedHtml = "";
  const splitAt = findLastSafeMarkdownSplit(rest, streamingMdMemo.fullPrefix.length === 0);
  if (splitAt > 0) {
    const newlySealed = rest.slice(0, splitAt);
    newlySealedHtml = renderMarkdown(newlySealed, {
      isContinuation: streamingMdMemo.fullPrefix.length > 0,
      skipUnclosedCodeCache: false,
    });
    streamingMdMemo.fullPrefix += newlySealed;
    streamingMdMemo.prefixHtml += newlySealedHtml;
    rest = rest.slice(splitAt);
  }
  const tailHtml = rest
    ? renderMarkdown(rest, {
        isContinuation: streamingMdMemo.fullPrefix.length > 0,
        skipUnclosedCodeCache: true,
      })
    : "";
  return {
    sessionId: streamingMdMemo.sessionId,
    reset,
    prefixLen: streamingMdMemo.fullPrefix.length,
    prefixHtml: streamingMdMemo.prefixHtml,
    newlySealedHtml,
    tailHtml,
    fullHtml: streamingMdMemo.prefixHtml + tailHtml,
  };
}
if (typeof window !== "undefined") {
  window.getStreamingMarkdownParts = getStreamingMarkdownParts;
  window.clearMarkdownCache = clearMarkdownCache;
}

function getCachedMarkdown(md, options) {
  if (!md) return "";
  if (options && options.streaming) {
    return getStreamingMarkdownParts(md).fullHtml;
  }

  const key = fnv1aHash(md);
  if (markdownCache.has(key)) {
    const val = markdownCache.get(key);
    markdownCache.delete(key);
    markdownCache.set(key, val);
    return val;
  }
  const html = renderMarkdown(md);
  setMarkdownCacheEntry(key, html);
  return html;
}

// --- Full-Screen Image Lightbox Viewer Manager ---
const ImageViewerManager = {
  currentUrl: "",
  currentTitle: "",
  currentScale: 1.0,
  minScale: 0.3,
  maxScale: 6.0,
  isDragging: false,
  dragStartX: 0,
  dragStartY: 0,
  translateX: 0,
  translateY: 0,
  initialPinchDist: null,
  initialPinchScale: 1.0,
  isLongScreenshot: false,
  naturalWidth: 0,
  naturalHeight: 0,

  init() {
    const modal = document.getElementById("image-viewer-modal");
    if (!modal || modal.dataset.initialized) return;
    modal.dataset.initialized = "true";

    // Close button & backdrop
    document.getElementById("btn-image-viewer-close")?.addEventListener("click", () => this.close());
    document.getElementById("image-viewer-backdrop")?.addEventListener("click", (e) => {
      if (e.target === e.currentTarget) this.close();
    });

    // Action buttons
    document.getElementById("btn-image-viewer-download")?.addEventListener("click", () => this.downloadImage());
    document.getElementById("btn-image-viewer-external")?.addEventListener("click", () => this.openExternal());

    // Zoom buttons
    document.getElementById("btn-image-zoom-in")?.addEventListener("click", () => this.zoom(0.3));
    document.getElementById("btn-image-zoom-out")?.addEventListener("click", () => this.zoom(-0.3));
    document.getElementById("btn-image-zoom-fit")?.addEventListener("click", () => this.zoomFit());
    document.getElementById("btn-image-zoom-actual")?.addEventListener("click", () => this.zoomActual());

    // Keyboard navigation (Esc to close)
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape" && !modal.classList.contains("hidden")) {
        this.close();
      }
    });

    // Viewport mouse wheel zoom & drag
    const viewport = document.getElementById("image-viewer-viewport");
    const img = document.getElementById("image-viewer-img");

    if (viewport && img) {
      viewport.addEventListener("wheel", (e) => {
        if (modal.classList.contains("hidden")) return;
        e.preventDefault();
        const delta = e.deltaY < 0 ? 0.2 : -0.2;
        this.zoom(delta);
      }, { passive: false });

      // Double-click to toggle fit / 2.5x
      img.addEventListener("dblclick", (e) => {
        e.preventDefault();
        if (this.currentScale > 1.1) {
          this.zoomFit();
        } else {
          this.zoomTo(2.5);
        }
      });

      // Mouse drag panning
      viewport.addEventListener("mousedown", (e) => {
        if (modal.classList.contains("hidden") || e.button !== 0) return;
        if (this.currentScale <= 1.05 && !this.isLongScreenshot) return;
        this.isDragging = true;
        this.dragStartX = e.clientX - this.translateX;
        this.dragStartY = e.clientY - this.translateY;
        viewport.style.cursor = "grabbing";
      });

      window.addEventListener("mousemove", (e) => {
        if (!this.isDragging) return;
        this.translateX = e.clientX - this.dragStartX;
        this.translateY = e.clientY - this.dragStartY;
        this.applyTransform();
      });

      window.addEventListener("mouseup", () => {
        if (this.isDragging) {
          this.isDragging = false;
          if (viewport) viewport.style.cursor = "";
        }
      });

      // Touch gestures: Pinch-to-zoom & Double-tap
      let lastTapTime = 0;
      viewport.addEventListener("touchstart", (e) => {
        if (modal.classList.contains("hidden")) return;
        if (e.touches.length === 2) {
          this.initialPinchDist = Math.hypot(
            e.touches[0].clientX - e.touches[1].clientX,
            e.touches[0].clientY - e.touches[1].clientY
          );
          this.initialPinchScale = this.currentScale;
        } else if (e.touches.length === 1) {
          const now = Date.now();
          if (now - lastTapTime < 300) {
            // Double-tap
            e.preventDefault();
            if (this.currentScale > 1.1) {
              this.zoomFit();
            } else {
              this.zoomTo(2.5);
            }
          }
          lastTapTime = now;
          if (this.currentScale > 1.05) {
            this.isDragging = true;
            this.dragStartX = e.touches[0].clientX - this.translateX;
            this.dragStartY = e.touches[0].clientY - this.translateY;
          }
        }
      }, { passive: false });

      viewport.addEventListener("touchmove", (e) => {
        if (modal.classList.contains("hidden")) return;
        if (e.touches.length === 2 && this.initialPinchDist) {
          e.preventDefault();
          const dist = Math.hypot(
            e.touches[0].clientX - e.touches[1].clientX,
            e.touches[0].clientY - e.touches[1].clientY
          );
          const ratio = dist / this.initialPinchDist;
          this.zoomTo(this.initialPinchScale * ratio);
        } else if (e.touches.length === 1 && this.isDragging) {
          e.preventDefault();
          this.translateX = e.touches[0].clientX - this.dragStartX;
          this.translateY = e.touches[0].clientY - this.dragStartY;
          this.applyTransform();
        }
      }, { passive: false });

      viewport.addEventListener("touchend", (e) => {
        if (e.touches.length < 2) {
          this.initialPinchDist = null;
        }
        if (e.touches.length === 0) {
          this.isDragging = false;
        }
      });
    }
  },

  open(originalUrl, title, thumbUrl, fallbackUrl) {
    this.init();
    const modal = document.getElementById("image-viewer-modal");
    if (!modal) return;

    this.currentUrl = originalUrl;
    this.currentTitle = title || "图片预览";
    this.currentScale = 1.0;
    this.translateX = 0;
    this.translateY = 0;

    const titleEl = document.getElementById("image-viewer-filename");
    const metaEl = document.getElementById("image-viewer-meta");
    const loadingEl = document.getElementById("image-viewer-loading");
    const img = document.getElementById("image-viewer-img");
    const viewport = document.getElementById("image-viewer-viewport");

    if (titleEl) titleEl.textContent = this.currentTitle;
    if (metaEl) metaEl.textContent = "正在载入清晰预览...";
    if (loadingEl) loadingEl.classList.remove("hidden");
    if (viewport) viewport.scrollTop = 0;

    if (img) {
      img.classList.remove("is-long-screenshot");
      img.style.transform = "";
      img.src = "";

      const expectedUrl = this.currentUrl;
      const tempImg = new Image();
      tempImg.onload = () => {
        if (this.currentUrl !== expectedUrl) return;
        this.naturalWidth = tempImg.naturalWidth;
        this.naturalHeight = tempImg.naturalHeight;
        this.isLongScreenshot = (this.naturalHeight / this.naturalWidth) >= 1.8;

        img.src = expectedUrl;
        if (this.isLongScreenshot) {
          img.classList.add("is-long-screenshot");
        }
        if (loadingEl) loadingEl.classList.add("hidden");
        if (metaEl) {
          metaEl.textContent = `${this.naturalWidth} × ${this.naturalHeight} px${this.isLongScreenshot ? " · 高清长图" : ""}`;
        }
        this.zoomFit();
      };
      tempImg.onerror = () => {
        if (this.currentUrl !== expectedUrl) return;
        if (loadingEl) loadingEl.classList.add("hidden");
        const backup = (fallbackUrl && fallbackUrl !== expectedUrl)
          ? fallbackUrl
          : ((thumbUrl && thumbUrl !== expectedUrl) ? thumbUrl : "");
        if (backup) {
          img.src = backup;
          if (metaEl) metaEl.textContent = "已回退显示缩略图";
        } else if (metaEl) {
          metaEl.textContent = "图片加载失败";
        }
      };
      tempImg.src = expectedUrl;
    }

    modal.classList.remove("hidden");
    triggerHaptic("selection");
  },

  close() {
    const modal = document.getElementById("image-viewer-modal");
    if (modal) modal.classList.add("hidden");
    const img = document.getElementById("image-viewer-img");
    if (img) {
      img.src = "";
      img.style.transform = "";
    }
  },

  zoom(delta) {
    this.zoomTo(this.currentScale + delta);
  },

  zoomTo(scale) {
    this.currentScale = Math.max(this.minScale, Math.min(this.maxScale, scale));
    this.applyTransform();
  },

  zoomFit() {
    this.currentScale = 1.0;
    this.translateX = 0;
    this.translateY = 0;
    this.applyTransform();
    const viewport = document.getElementById("image-viewer-viewport");
    if (viewport) viewport.scrollTop = 0;
  },

  zoomActual() {
    this.currentScale = 1.0;
    this.translateX = 0;
    this.translateY = 0;
    const img = document.getElementById("image-viewer-img");
    if (img && this.naturalWidth > 0) {
      const containerWidth = img.parentElement?.clientWidth || window.innerWidth;
      this.currentScale = Math.max(1.0, this.naturalWidth / containerWidth);
    }
    this.applyTransform();
  },

  applyTransform() {
    const img = document.getElementById("image-viewer-img");
    const label = document.getElementById("image-viewer-zoom-label");
    if (img) {
      img.style.transform = `translate(${this.translateX}px, ${this.translateY}px) scale(${this.currentScale})`;
    }
    if (label) {
      label.textContent = `${Math.round(this.currentScale * 100)}%`;
    }
  },

  isSafeNavigableMediaUrl(rawUrl, { allowRasterData = false } = {}) {
    const trimmed = String(rawUrl || "").replace(/^[\s\u00A0]+/, "");
    if (!trimmed) return false;
    if (allowRasterData && /^data:image\/(?:png|jpeg|jpg|gif|webp|bmp|x-icon|vnd\.microsoft\.icon);base64,[A-Za-z0-9+/=\s]+$/i.test(trimmed)) {
      return true;
    }
    if (/^blob:/i.test(trimmed)) {
      try {
        const parsed = new URL(trimmed);
        return parsed.protocol === "blob:";
      } catch (_) {
        return false;
      }
    }
    return isSafeURL(trimmed);
  },

  downloadImage() {
    if (!this.isSafeNavigableMediaUrl(this.currentUrl, { allowRasterData: true })) return;
    const a = document.createElement("a");
    a.href = this.currentUrl;
    a.download = this.currentTitle || "image.png";
    a.target = "_blank";
    a.rel = "noopener noreferrer";
    document.body.appendChild(a);
    a.click();
    a.remove();
  },

  openExternal() {
    if (this.isSafeNavigableMediaUrl(this.currentUrl, { allowRasterData: false })) {
      window.open(this.currentUrl, "_blank", "noopener,noreferrer");
    }
  }
};

// --- Antigravity 2.31+ Plugin Card Status Cache, Hydration & OAuth Handlers ---
const _pluginCardCache = {
  fetchedAt: 0,
  ttlMs: 20000,
  data: null,
  inFlight: null,
  hydrateScheduled: false,
};

function _pluginCardLastSegment(raw) {
  const trimmed = String(raw || "").trim().replace(/[/\\]+$/, "");
  if (!trimmed) return "";
  const idx = Math.max(trimmed.lastIndexOf("/"), trimmed.lastIndexOf("\\"));
  return idx >= 0 ? trimmed.slice(idx + 1).trim() : trimmed;
}

function resolvePluginCardState(catalogId, data) {
  const normalizedTarget = String(catalogId || "").trim().toLowerCase();
  if (!normalizedTarget || !data || !Array.isArray(data.plugins)) {
    return { kind: "not_installed" };
  }
  const targetSlug = _pluginCardLastSegment(normalizedTarget);
  const targetIsSkill = normalizedTarget.includes("/skill/");
  const targetIsPlugin = normalizedTarget.includes("/plugin/");

  let matched = data.plugins.find((item) => {
    const itemCatalog = String(item?.catalogId || "").trim().toLowerCase();
    const itemId = String(item?.id || "").trim().toLowerCase();
    return (itemCatalog && itemCatalog === normalizedTarget) || itemId === normalizedTarget;
  });
  if (!matched && targetSlug) {
    matched = data.plugins.find((item) => {
      const kindLower = String(item?.kind || "").trim().toLowerCase();
      if (targetIsSkill && kindLower !== "skill") return false;
      if (targetIsPlugin && kindLower === "skill") return false;
      const itemCatalogSlug = _pluginCardLastSegment(String(item?.catalogId || "").toLowerCase());
      const itemIdSlug = _pluginCardLastSegment(String(item?.id || "").toLowerCase());
      const itemNameLower = String(item?.name || "").trim().toLowerCase();
      return itemCatalogSlug === targetSlug || itemIdSlug === targetSlug || itemNameLower === targetSlug;
    });
  }
  if (!matched || matched.installed === false) {
    return { kind: "not_installed" };
  }

  const displayName = String(matched.name || "").trim() || targetSlug || catalogId;
  if (matched.blockedByOrgPolicy) {
    return { kind: "installed_disabled", blockedByOrg: true, displayName };
  }
  if (matched.enabled === false) {
    return { kind: "installed_disabled", blockedByOrg: false, displayName };
  }

  const authStatus = String(matched.authStatus || "").trim().toLowerCase();
  if (authStatus === "needs_auth") {
    const authAction = String(matched.authAction || "").trim().toLowerCase();
    let action = null;
    if (authAction === "mcp_oauth" && String(matched.authMcpServer || "").trim()) {
      action = {
        type: "mcp_oauth",
        serverName: String(matched.authMcpServer).trim(),
        label: displayName,
      };
    } else if (authAction === "plugin_auth") {
      const pKey = String(matched.authPlugin || matched.id || "").trim();
      const provKey = String(matched.authProvider || pKey).trim();
      if (pKey || provKey) {
        action = {
          type: "plugin_auth",
          plugin: pKey,
          provider: provKey,
          label: displayName,
        };
      }
    }
    return {
      kind: "installed_needs_auth",
      displayName,
      action,
      reason: String(matched.authReason || "").trim(),
    };
  }

  // Backward-compatible fallback for older gateways (<= v1.3.5) that omit plugin.authStatus.
  const pluginKeys = new Set(
    [
      String(matched.id || "").trim().toLowerCase(),
      _pluginCardLastSegment(String(matched.id || "").toLowerCase()),
      String(matched.catalogId || "").trim().toLowerCase(),
      _pluginCardLastSegment(String(matched.catalogId || "").toLowerCase()),
      String(matched.name || "").trim().toLowerCase(),
      targetSlug,
    ].filter(Boolean)
  );
  const providers = Array.isArray(data.providers) ? data.providers : [];
  const unauthed = providers.find((pv) => {
    const pvPlugin = String(pv?.plugin || "").trim().toLowerCase();
    const pvPrefix = String(pv?.id || "").split(":")[0].trim().toLowerCase();
    const hit = (pvPlugin && pluginKeys.has(pvPlugin)) || (pvPrefix && pluginKeys.has(pvPrefix));
    return hit && (pv.needsAuth || !pv.signedIn);
  });
  if (unauthed) {
    const pKey = String(unauthed.plugin || matched.id || "").trim();
    const provKey = String(unauthed.provider || (String(unauthed.id || "").includes(":") ? String(unauthed.id).split(":").slice(1).join(":") : unauthed.id || pKey)).trim();
    return {
      kind: "installed_needs_auth",
      displayName,
      action: {
        type: "plugin_auth",
        plugin: pKey,
        provider: provKey,
        label: String(unauthed.name || "").trim() || displayName,
      },
      reason: String(unauthed.needsAuthReason || unauthed.lastSignInError || "").trim(),
    };
  }

  return { kind: "installed_ready", displayName };
}

function applyPluginCardStateToElement(card, state) {
  if (!card || !state) return;
  const pluginId = card.dataset.pluginId || "";
  card.classList.remove("plugin-card-installed", "plugin-card-needs-auth", "plugin-card-disabled", "plugin-card-blocked");
  const titleEl = card.querySelector(".plugin-card-title");
  if (titleEl) {
    titleEl.textContent = _mdT(`🧩 推荐插件：${pluginId}`);
  }
  const headerEl = card.querySelector(".plugin-card-header");
  const descEl = card.querySelector(".plugin-card-desc");
  const oldCtrl = headerEl?.querySelector(".plugin-card-install-btn, .plugin-card-auth-btn, .plugin-card-badge");

  const setControl = (el) => {
    if (!headerEl) return;
    if (oldCtrl) {
      oldCtrl.replaceWith(el);
    } else {
      headerEl.appendChild(el);
    }
  };

  if (state.kind === "installed_ready") {
    card.classList.add("plugin-card-installed");
    const badge = document.createElement("span");
    badge.className = "plugin-card-badge plugin-card-badge-ready";
    badge.textContent = _mdT("已安装");
    setControl(badge);
    if (descEl) descEl.textContent = _mdT("插件已安装并就绪。");
  } else if (state.kind === "installed_disabled") {
    card.classList.add(state.blockedByOrg ? "plugin-card-blocked" : "plugin-card-disabled");
    const badge = document.createElement("span");
    badge.className = state.blockedByOrg ? "plugin-card-badge plugin-card-badge-warn" : "plugin-card-badge plugin-card-badge-muted";
    badge.textContent = state.blockedByOrg ? _mdT("组织禁用") : _mdT("已禁用");
    setControl(badge);
    if (descEl) {
      descEl.textContent = state.blockedByOrg
        ? _mdT("该插件已被组织策略禁用。")
        : _mdT("插件已安装但已禁用，请前往插件管理启用。");
    }
  } else if (state.kind === "installed_needs_auth") {
    card.classList.add("plugin-card-needs-auth");
    if (state.action) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "plugin-card-auth-btn";
      btn.dataset.action = "auth-plugin-card";
      btn.dataset.pluginId = pluginId;
      btn.dataset.authAction = state.action.type;
      btn.dataset.authLabel = state.action.label || pluginId;
      if (state.action.type === "mcp_oauth") {
        btn.dataset.authMcpServer = state.action.serverName || "";
      } else {
        btn.dataset.authPlugin = state.action.plugin || "";
        btn.dataset.authProvider = state.action.provider || "";
      }
      btn.textContent = _mdT("去授权登录");
      setControl(btn);
    } else {
      const badge = document.createElement("span");
      badge.className = "plugin-card-badge plugin-card-badge-warn";
      badge.textContent = _mdT("待登录");
      setControl(badge);
    }
    if (descEl) {
      descEl.textContent = state.reason || _mdT("插件已安装，需完成账号授权后方可使用。");
    }
  } else {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "plugin-card-install-btn";
    btn.dataset.action = "install-plugin";
    btn.dataset.pluginId = pluginId;
    btn.textContent = _mdT("一键安装");
    setControl(btn);
    if (descEl) {
      descEl.textContent = _mdT("来自 Antigravity 官方 / 社区插件市场。安装后自动为您续接对话。");
    }
  }
}

async function fetchPluginCardCatalog(forceRefresh = false) {
  const now = Date.now();
  if (!forceRefresh && _pluginCardCache.data && (now - _pluginCardCache.fetchedAt) < _pluginCardCache.ttlMs) {
    return _pluginCardCache.data;
  }
  if (!forceRefresh && _pluginCardCache.inFlight) {
    return _pluginCardCache.inFlight;
  }
  const req = fetch("/gateway/plugins")
    .then(async (res) => {
      if (!res.ok) return null;
      const json = await res.json().catch(() => null);
      if (json && Array.isArray(json.plugins)) {
        _pluginCardCache.data = json;
        _pluginCardCache.fetchedAt = Date.now();
        return json;
      }
      return null;
    })
    .catch(() => null)
    .finally(() => {
      if (_pluginCardCache.inFlight === req) {
        _pluginCardCache.inFlight = null;
      }
    });
  _pluginCardCache.inFlight = req;
  return req;
}

function scheduleHydratePluginCards() {
  if (typeof document === "undefined" || typeof document.querySelectorAll !== "function" || typeof fetch !== "function") return;
  if (_pluginCardCache.hydrateScheduled) return;
  _pluginCardCache.hydrateScheduled = true;
  const run = () => {
    _pluginCardCache.hydrateScheduled = false;
    if (typeof window !== "undefined" && typeof window.hydratePluginCards === "function") {
      window.hydratePluginCards(false);
    }
  };
  if (typeof requestAnimationFrame === "function") {
    requestAnimationFrame(run);
  } else {
    setTimeout(run, 16);
  }
}

if (typeof window !== "undefined") {
  window.invalidatePluginCardCache = function() {
    _pluginCardCache.data = null;
    _pluginCardCache.fetchedAt = 0;
  };

  window.hydratePluginCards = async function(forceRefresh = false) {
    if (typeof document === "undefined" || typeof document.querySelectorAll !== "function") return;
    const cards = Array.from(document.querySelectorAll(".plugin-card-view"));
    if (cards.length === 0) return;
    const data = await fetchPluginCardCatalog(forceRefresh);
    if (!data) return;
    cards.forEach((card) => {
      const pluginId = card.dataset.pluginId || "";
      const state = resolvePluginCardState(pluginId, data);
      applyPluginCardStateToElement(card, state);
    });
  };

  window.authPluginFromCard = async function(btn) {
    if (!btn || btn.disabled) return;
    const actionType = btn.dataset.authAction || "";
    const label = btn.dataset.authLabel || btn.dataset.pluginId || "";
    const card = btn.closest(".plugin-card-view");
    const descEl = card?.querySelector(".plugin-card-desc");
    btn.disabled = true;
    try {
      let res;
      let mcpServerName = "";
      if (actionType === "mcp_oauth") {
        mcpServerName = btn.dataset.authMcpServer || "";
        res = await fetch("/gateway/mcp/oauth/start", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ serverName: mcpServerName }),
        });
      } else {
        res = await fetch("/gateway/plugins/auth/start", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            plugin: btn.dataset.authPlugin || "",
            provider: btn.dataset.authProvider || "",
          }),
        });
      }
      const d = await res.json().catch(() => ({}));
      const hasValidUrl = typeof d.authUrl === "string" && /^https?:\/\//i.test(d.authUrl.trim());
      if (res.ok && hasValidUrl) {
        if (!window.Phase4?.openOAuthHybrid && typeof window.ensureLazyFeature === "function") {
          await window.ensureLazyFeature("phase4");
        }
        if (window.Phase4?.openOAuthHybrid) {
          window.Phase4.openOAuthHybrid({
            title: label,
            startResponse: d,
            mcpServerName,
            onCompleted: () => {
              window.invalidatePluginCardCache?.();
              window.hydratePluginCards?.(true);
            },
          });
        } else {
          window.open(d.authUrl.trim(), "_blank", "noopener,noreferrer");
        }
      } else {
        const msg = d.error || _mdT("未获取到授权链接，请前往插件管理或电脑端完成登录。");
        if (descEl) descEl.textContent = msg;
        if (typeof showToast === "function") showToast(msg, 3000);
      }
    } catch (e) {
      const msg = e?.message || _mdT("未获取到授权链接，请前往插件管理或电脑端完成登录。");
      if (descEl) descEl.textContent = msg;
      if (typeof showToast === "function") showToast(msg, 3000);
    } finally {
      btn.disabled = false;
    }
  };

  window.installPluginFromCard = async function(pluginId) {
    const cascadeId = (typeof activeCascadeId !== "undefined" && activeCascadeId) ||
                      (typeof currentCascadeId !== "undefined" && currentCascadeId) || "";
    try {
      const res = await fetch("/gateway/plugins/install", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ pluginId, cascadeId, autoResume: true })
      });
      if (res.ok) {
        window.invalidatePluginCardCache?.();
        await window.hydratePluginCards?.(true);
        window.MgyDialog?.alert(typeof t === "function" ? t("插件已成功安装！已自动为您继续对话。") : "插件已成功安装！已自动为您继续对话。");
      } else {
        const err = await res.json().catch(() => ({}));
        window.MgyDialog?.alert(typeof t === "function" ? t("安装失败: " + (err.error || t("未知错误"))) : "安装失败: " + (err.error || "未知错误"));
      }
    } catch (e) {
      window.MgyDialog?.alert(typeof t === "function" ? t("请求出错: " + e.message) : "请求出错: " + e.message);
    }
  };
}

window.renderJupyterNotebook = function(jsonStr) {
  try {
    const nb = typeof jsonStr === "string" ? JSON.parse(jsonStr) : jsonStr;
    if (!nb || !Array.isArray(nb.cells)) return null;
    let html = '<div class="ipynb-notebook">';
    nb.cells.forEach((cell) => {
      const cellType = cell.cell_type;
      const src = Array.isArray(cell.source) ? cell.source.join("") : (cell.source || "");
      if (cellType === "markdown") {
        html += `<div class="ipynb-cell ipynb-markdown-cell"><div class="ipynb-cell-prompt">Markdown</div><div class="markdown-content" style="padding:10px;">${renderMarkdown(src)}</div></div>`;
      } else if (cellType === "code") {
        const count = cell.execution_count != null ? escapeHtml(String(cell.execution_count)) : " ";
        html += `<div class="ipynb-cell ipynb-code-cell"><div class="ipynb-cell-prompt">In [${count}]:</div><pre class="ipynb-code-area"><code>${escapeHtml(src)}</code></pre>`;
        if (Array.isArray(cell.outputs) && cell.outputs.length > 0) {
          html += '<div class="ipynb-output-area">';
          cell.outputs.forEach(out => {
            if (out.text) {
              const outText = Array.isArray(out.text) ? out.text.join("") : String(out.text);
              html += `<pre style="margin:0; font-family:ui-monospace, monospace; color:#a1a1aa;">${escapeHtml(outText)}</pre>`;
            } else if (out.data && out.data["image/png"]) {
              const rawPng = Array.isArray(out.data["image/png"]) ? out.data["image/png"].join("") : String(out.data["image/png"]);
              const cleanPng = rawPng.replace(/\s+/g, "");
              if (cleanPng && /^[A-Za-z0-9+/=]+$/.test(cleanPng)) {
                html += `<img src="data:image/png;base64,${cleanPng}" alt="Cell Output Image" />`;
              }
            }
          });
          html += '</div>';
        }
        html += '</div>';
      }
    });
    html += '</div>';
    return html;
  } catch (e) {
    return null;
  }
};

// Delegated event listeners for media cards, thumbnails, mermaid blocks, code copy, and carousels (strict CSP compliant)
if (typeof document !== "undefined" && typeof document.addEventListener === "function") {
  document.addEventListener("load", (e) => {
    const target = e.target;
    if (target && target.tagName === "IMG" && target.classList && target.classList.contains("image-thumb-img")) {
      window.handleThumbnailLoad(target);
    }
  }, true);

  document.addEventListener("error", (e) => {
    const target = e.target;
    if (target && target.tagName === "IMG" && target.classList && target.classList.contains("image-thumb-img")) {
      window.handleThumbnailError(target);
    }
  }, true);

  document.addEventListener("click", (e) => {
    const target = e.target;
    if (!target || typeof target.closest !== "function") return;
    const embedBtn = target.closest("[data-embed-action]");
    if (embedBtn) {
      const act = embedBtn.getAttribute("data-embed-action");
      if (act === "refresh") window.refreshAgentEmbedCard(embedBtn);
      else if (act === "fullscreen") window.toggleFullscreenAgentEmbed(embedBtn);
      return;
    }
    const mediaBtn = target.closest("[data-media-action]");
    if (!mediaBtn) return;
    const act = mediaBtn.getAttribute("data-media-action");
    if (act === "toggle-mermaid") {
      window.toggleMermaidCard(mediaBtn, mediaBtn.getAttribute("data-mode") || "diagram");
    } else if (act === "copy-mermaid-code") {
      window.copyMermaidCode(mediaBtn);
    } else if (act === "toggle-latex") {
      window.toggleLatexCard(mediaBtn, mediaBtn.getAttribute("data-mode") || "formula");
    } else if (act === "copy-latex-code") {
      window.copyLatexCode(mediaBtn);
    } else if (act === "copy-code") {
      window.copyCode(mediaBtn);
    } else if (act === "carousel-dot") {
      window.jumpCarouselDot(mediaBtn, parseInt(mediaBtn.getAttribute("data-index") || "0", 10));
    } else if (act === "carousel-nav") {
      window.navigateCarousel(mediaBtn, parseInt(mediaBtn.getAttribute("data-dir") || "0", 10));
    }
  });

  document.addEventListener("keydown", (e) => {
    if (e.key !== "Enter" && e.key !== " ") return;
    const target = e.target;
    if (!target || typeof target.closest !== "function") return;
    const dot = target.closest('[data-media-action="carousel-dot"]');
    if (!dot) return;
    e.preventDefault();
    window.jumpCarouselDot(dot, parseInt(dot.getAttribute("data-index") || "0", 10));
  });
}
