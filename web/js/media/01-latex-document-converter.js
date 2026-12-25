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
  if (fileIconTheme) return Promise.resolve(fileIconTheme);
  if (fileIconThemePromise) return fileIconThemePromise;
  fileIconThemePromise = fetch("/icons/symbol-icon-theme.json")
    .then(res => {
      if (res && res.ok === false) throw new Error(`HTTP ${res.status}`);
      return res.json();
    })
    .then(data => { fileIconTheme = data; return data; })
    .catch(err => {
      fileIconThemePromise = null;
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
  "cpp": "cplus", "java": "java", "kt": "kotlin", "png": "image", "jpg": "image",
  // Unified 64x64 downloadable file icon family
  "dwg": "cad-dwg", "dxf": "cad-dxf",
  "apk": "pkg-apk", "xapk": "pkg-apk", "apks": "pkg-apk", "apkm": "pkg-apk", "aab": "pkg-apk",
  "ipa": "pkg-ipa",
  "dmg": "pkg-mac", "pkg": "pkg-mac",
  "exe": "pkg-win", "msi": "pkg-win",
  "deb": "pkg-linux", "rpm": "pkg-linux", "appimage": "pkg-linux",
  "jar": "pkg-java", "war": "pkg-java",
  "vsix": "pkg-plugin", "crx": "pkg-plugin", "xpi": "pkg-plugin",
  "iso": "disk-iso", "img": "disk-iso",
  "zip": "archive", "7z": "archive", "rar": "archive", "tar": "archive", "gz": "archive",
  "tgz": "archive", "bz2": "archive", "xz": "archive", "zst": "archive", "lz4": "archive", "cab": "archive",
  "pdf": "doc-pdf",
  "doc": "office-word", "docx": "office-word", "odt": "office-word", "rtf": "office-word", "pages": "office-word", "wps": "office-word",
  "xls": "office-excel", "xlsx": "office-excel", "ods": "office-excel", "numbers": "office-excel", "et": "office-excel",
  "ppt": "office-ppt", "pptx": "office-ppt", "odp": "office-ppt", "key": "office-ppt", "dps": "office-ppt",
  "epub": "ebook", "mobi": "ebook", "azw3": "ebook", "fb2": "ebook", "djvu": "ebook", "cbz": "ebook", "cbr": "ebook",
  "stl": "model-3d", "step": "model-3d", "stp": "model-3d", "iges": "model-3d", "igs": "model-3d",
  "fbx": "model-3d", "glb": "model-3d", "gltf": "model-3d", "obj": "model-3d", "blend": "model-3d", "3mf": "model-3d", "usdz": "model-3d",
  "psd": "design", "ai": "design", "eps": "design", "sketch": "design", "fig": "design", "xd": "design", "indd": "design",
  "mrs": "net-capture", "srs": "net-capture", "har": "net-capture", "pcap": "net-capture", "pcapng": "net-capture",
  "cer": "cert-pub", "crt": "cert-pub",
  "db": "data-db", "sqlite": "data-db", "sqlite3": "data-db", "parquet": "data-db",
  "ttf": "media-font", "otf": "media-font", "woff": "media-font", "woff2": "media-font"
};

const hasOwnProp = Object.hasOwn || ((obj, key) => Object.prototype.hasOwnProperty.call(obj, key));

function resolveFileIcon(nameOrUrl) {
  if (!nameOrUrl) return null;
  if (typeof isWeChatChatArchiveName === "function" && isWeChatChatArchiveName(nameOrUrl)) {
    return "wechat";
  }
  let clean = nameOrUrl.trim().replace(/^file:\/\//i, "");
  if (typeof stripTrailingLocalLocationSuffix === "function") {
    clean = stripTrailingLocalLocationSuffix(clean);
  }
  clean = clean.replace(/:L?\d+(?:[:-]L?\d+)?$/i, "");
  let filename = clean.split("/").pop().split("\\").pop().toLowerCase();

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

