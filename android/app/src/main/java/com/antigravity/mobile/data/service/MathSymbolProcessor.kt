package com.antigravity.mobile.data.service

/**
 * 1:1 Kotlin port of iOS MathSymbolProcessor.swift.
 * Comprehensive LaTeX math and mathematical symbol processor.
 * Converts LaTeX formulas, inline/block math, arrows, operators, Greek letters,
 * superscripts, subscripts, and structural commands into clean, native Unicode typography.
 */
object MathSymbolProcessor {

    private val superscriptMap: Map<Char, String> = mapOf(
        '0' to "⁰", '1' to "¹", '2' to "²", '3' to "³", '4' to "⁴",
        '5' to "⁵", '6' to "⁶", '7' to "⁷", '8' to "⁸", '9' to "⁹",
        '+' to "⁺", '-' to "⁻", '=' to "⁼", '(' to "⁽", ')' to "⁾",
        'n' to "ⁿ", 'i' to "ⁱ", 'j' to "ʲ", 'a' to "ᵃ", 'b' to "ᵇ",
        'c' to "ᶜ", 'd' to "ᵈ", 'e' to "ᵉ", 'f' to "ᶠ", 'g' to "ᵍ",
        'h' to "ʰ", 'k' to "ᵏ", 'l' to "ˡ", 'm' to "ᵐ", 'o' to "ᵒ",
        'p' to "ᵖ", 'r' to "ʳ", 's' to "ˢ", 't' to "ᵗ", 'u' to "ᵘ",
        'v' to "ᵛ", 'w' to "ʷ", 'x' to "ˣ", 'y' to "ʸ", 'z' to "ᶻ",
        'A' to "ᴬ", 'B' to "ᴮ", 'D' to "ᴰ", 'E' to "ᴱ", 'G' to "ᴳ",
        'H' to "ᴴ", 'I' to "ᴵ", 'J' to "ᴶ", 'K' to "ᴷ", 'L' to "ᴸ",
        'M' to "ᴹ", 'N' to "ᴺ", 'O' to "ᴼ", 'P' to "ᴾ", 'R' to "ᴿ",
        'T' to "ᵀ", 'U' to "ᵁ", 'V' to "ⱽ", 'W' to "ᵂ",
        '⊤' to "ᵀ", '∘' to "°", '′' to "′", '*' to "*", '∗' to "*"
    )

    private val subscriptMap: Map<Char, String> = mapOf(
        '0' to "₀", '1' to "₁", '2' to "₂", '3' to "₃", '4' to "₄",
        '5' to "₅", '6' to "₆", '7' to "₇", '8' to "₈", '9' to "₉",
        '+' to "₊", '-' to "₋", '=' to "₌", '(' to "₍", ')' to "₎",
        'a' to "ₐ", 'e' to "ₑ", 'h' to "ₕ", 'i' to "ᵢ", 'j' to "ⱼ",
        'k' to "ₖ", 'l' to "ₗ", 'm' to "ₘ", 'n' to "ₙ", 'o' to "ₒ",
        'p' to "ₚ", 'r' to "ᵣ", 's' to "ₛ", 't' to "ₜ", 'u' to "ᵤ",
        'v' to "ᵥ", 'x' to "ₓ",
        'β' to "ᵦ", 'γ' to "ᵧ", 'ρ' to "ᵨ", 'φ' to "ᵩ", 'χ' to "ᵪ"
    )

    // Symbol dictionary (math alphabet commands \mathcal, \mathscr, \mathbb, \mathbbm, \mathds,
    // \mathfrak, \mathbfcal, \cal, \Bbb, \frak are handled by replaceMathFontCommands)
    private val symbols = listOf(
        // Delimiters, Brackets & Norms
        "\\langle" to "⟨",
        "\\rangle" to "⟩",
        "\\lfloor" to "⌊",
        "\\rfloor" to "⌋",
        "\\lceil" to "⌈",
        "\\rceil" to "⌉",
        "\\ulcorner" to "⌜",
        "\\urcorner" to "⌝",
        "\\llcorner" to "⌞",
        "\\lrcorner" to "⌟",
        "\\lVert" to "‖",
        "\\rVert" to "‖",
        "\\Vert" to "‖",
        "\\lvert" to "|",
        "\\rvert" to "|",
        "\\vert" to "|",
        "\\mid" to "∣",
        "\\nmid" to "∤",
        "\\backslash" to "\\",

        // Long & squiggly arrows
        "\\longleftrightarrow" to "⟷",
        "\\Longleftrightarrow" to "⟺",
        "\\leftrightsquigarrow" to "↭",
        "\\rightsquigarrow" to "⇝",
        "\\twoheadrightarrow" to "↠",
        "\\twoheadleftarrow" to "↞",
        "\\longrightarrow" to "⟶",
        "\\longleftarrow" to "⟵",
        "\\Longrightarrow" to "⟹",
        "\\Longleftarrow" to "⟸",
        "\\rightarrowtail" to "↣",
        "\\leftarrowtail" to "↢",
        "\\circlearrowleft" to "↺",
        "\\circlearrowright" to "↻",
        "\\curvearrowleft" to "↶",
        "\\curvearrowright" to "↷",
        "\\longmapsto" to "⟼",
        "\\mapsfrom" to "↤",
        "\\leadsto" to "↝",

        // Harpoons & standard arrows
        "\\rightleftharpoons" to "⇌",
        "\\rightharpoonup" to "⇀",
        "\\rightharpoondown" to "⇁",
        "\\leftharpoonup" to "↼",
        "\\leftharpoondown" to "↽",
        "\\hookrightarrow" to "↪",
        "\\hookleftarrow" to "↩",
        "\\leftrightarrow" to "↔",
        "\\Leftrightarrow" to "⇔",
        "\\rightarrow" to "→",
        "\\leftarrow" to "←",
        "\\Rightarrow" to "⇒",
        "\\Leftarrow" to "⇐",
        "\\updownarrow" to "↕",
        "\\Updownarrow" to "⇕",
        "\\uparrow" to "↑",
        "\\downarrow" to "↓",
        "\\Uparrow" to "⇑",
        "\\Downarrow" to "⇓",
        "\\nearrow" to "↗",
        "\\searrow" to "↘",
        "\\swarrow" to "↙",
        "\\nwarrow" to "↖",
        "\\mapsto" to "↦",
        "\\implies" to "⇒",
        "\\impliedby" to "⇐",
        "\\iff" to "⇔",
        "\\to" to "→",
        "\\gets" to "←",

        // Comparisons & Relations
        "\\fallingdotseq" to "≒",
        "\\risingdotseq" to "≓",
        "\\lessapprox" to "⪅",
        "\\gtrapprox" to "⪆",
        "\\sqsubseteq" to "⊑",
        "\\sqsupseteq" to "⊒",
        "\\sqsubset" to "⊏",
        "\\sqsupset" to "⊐",
        "\\triangleq" to "≜",
        "\\coloneqq" to "≔",
        "\\eqqcolon" to "≕",
        "\\coloneq" to "≔",
        "\\eqcolon" to "≕",
        "\\defeq" to "≔",
        "\\leqslant" to "≤",
        "\\geqslant" to "≥",
        "\\subseteq" to "⊆",
        "\\supseteq" to "⊇",
        "\\subsetneq" to "⊊",
        "\\supsetneq" to "⊋",
        "\\nsubseteq" to "⊈",
        "\\nsupseteq" to "⊉",
        "\\nsubset" to "⊄",
        "\\parallel" to "∥",
        "\\nparallel" to "∦",
        "\\lesssim" to "≲",
        "\\gtrsim" to "≳",
        "\\napprox" to "≉",
        "\\nequiv" to "≢",
        "\\circeq" to "≗",
        "\\preceq" to "⪯",
        "\\succeq" to "⪰",
        "\\approx" to "≈",
        "\\simeq" to "≃",
        "\\ncong" to "≇",
        "\\cong" to "≅",
        "\\equiv" to "≡",
        "\\propto" to "∝",
        "\\asymp" to "≍",
        "\\doteq" to "≐",
        "\\bowtie" to "⋈",
        "\\ltimes" to "⋉",
        "\\rtimes" to "⋊",
        "\\prec" to "≺",
        "\\succ" to "≻",
        "\\nsim" to "≁",
        "\\sim" to "∼",
        "\\perp" to "⊥",
        "\\ll" to "≪",
        "\\gg" to "≫",
        "\\leq" to "≤",
        "\\geq" to "≥",
        "\\neq" to "≠",
        "\\le" to "≤",
        "\\ge" to "≥",
        "\\ne" to "≠",

        // Set & Logic
        "\\smallsetminus" to "∖",
        "\\complement" to "∁",
        "\\varnothing" to "∅",
        "\\emptyset" to "∅",
        "\\empty" to "∅",
        "\\setminus" to "∖",
        "\\therefore" to "∴",
        "\\because" to "∵",
        "\\notin" to "∉",
        "\\subset" to "⊂",
        "\\supset" to "⊃",
        "\\forall" to "∀",
        "\\exists" to "∃",
        "\\nexists" to "∄",
        "\\lnot" to "¬",
        "\\land" to "∧",
        "\\wedge" to "∧",
        "\\lor" to "∨",
        "\\vee" to "∨",
        "\\top" to "⊤",
        "\\bot" to "⊥",
        "\\vdash" to "⊢",
        "\\dashv" to "⊣",
        "\\vDash" to "⊨",
        "\\Vdash" to "⊩",
        "\\models" to "⊨",
        "\\bigcup" to "⋃",
        "\\bigcap" to "⋂",
        "\\bigsqcup" to "⨆",
        "\\biguplus" to "⨄",
        "\\bigvee" to "⋁",
        "\\bigwedge" to "⋀",
        "\\sqcup" to "⊔",
        "\\sqcap" to "⊓",
        "\\uplus" to "⊎",
        "\\cup" to "∪",
        "\\cap" to "∩",
        "\\in" to "∈",
        "\\ni" to "∋",
        "\\owns" to "∋",
        "\\neg" to "¬",

        // Arithmetic & Operators
        "\\bigoplus" to "⨁",
        "\\bigotimes" to "⨂",
        "\\bigodot" to "⨀",
        "\\boxtimes" to "⊠",
        "\\boxplus" to "⊞",
        "\\boxminus" to "⊟",
        "\\boxdot" to "⊡",
        "\\times" to "×",
        "\\div" to "÷",
        "\\pm" to "±",
        "\\mp" to "∓",
        "\\cdot" to "·",
        "\\cdots" to "⋯",
        "\\ldots" to "…",
        "\\dotsc" to "…",
        "\\dotsb" to "⋯",
        "\\dotsm" to "⋯",
        "\\dotsi" to "⋯",
        "\\dots" to "…",
        "\\ddots" to "⋱",
        "\\vdots" to "⋮",
        "\\bullet" to "•",
        "\\circ" to "∘",
        "\\star" to "⋆",
        "\\ast" to "∗",
        "\\oplus" to "⊕",
        "\\ominus" to "⊖",
        "\\otimes" to "⊗",
        "\\oslash" to "⊘",
        "\\odot" to "⊙",
        "\\dagger" to "†",
        "\\ddagger" to "‡",
        "\\wr" to "≀",
        "\\colon" to ":",
        "\\prime" to "′",
        "\\checkmark" to "✓",

        // Calculus, Analysis & Geometry
        "\\oiiint" to "∰",
        "\\oiint" to "∯",
        "\\iiint" to "∭",
        "\\iint" to "∬",
        "\\oint" to "∮",
        "\\int" to "∫",
        "\\sum" to "∑",
        "\\prod" to "∏",
        "\\coprod" to "∐",
        "\\partial" to "∂",
        "\\nabla" to "∇",
        "\\infty" to "∞",
        "\\surd" to "√",
        "\\sqrt" to "√",
        "\\angle" to "∠",
        "\\measuredangle" to "∡",
        "\\sphericalangle" to "∢",
        "\\blacktriangledown" to "▼",
        "\\bigtriangledown" to "▽",
        "\\blacktriangle" to "▲",
        "\\bigtriangleup" to "△",
        "\\triangleleft" to "◁",
        "\\triangleright" to "▷",
        "\\triangle" to "△",
        "\\blacksquare" to "■",
        "\\diamond" to "◇",
        "\\Diamond" to "◇",
        "\\lozenge" to "◊",
        "\\square" to "□",
        "\\Box" to "□",
        "\\degree" to "°",
        "\\hbar" to "ℏ",
        "\\ell" to "ℓ",
        "\\aleph" to "ℵ",
        "\\beth" to "ℶ",
        "\\gimel" to "ℷ",
        "\\daleth" to "ℸ",
        "\\wp" to "℘",
        "\\Re" to "ℜ",
        "\\Im" to "ℑ",
        "\\mho" to "℧",

        // Standard Math Functions
        "\\limsup" to "lim sup",
        "\\liminf" to "lim inf",
        "\\argmax" to "arg max",
        "\\argmin" to "arg min",
        "\\arcsin" to "arcsin",
        "\\arccos" to "arccos",
        "\\arctan" to "arctan",
        "\\sinh" to "sinh",
        "\\cosh" to "cosh",
        "\\tanh" to "tanh",
        "\\coth" to "coth",
        "\\lim" to "lim",
        "\\sup" to "sup",
        "\\inf" to "inf",
        "\\max" to "max",
        "\\min" to "min",
        "\\arg" to "arg",
        "\\det" to "det",
        "\\dim" to "dim",
        "\\ker" to "ker",
        "\\hom" to "hom",
        "\\deg" to "deg",
        "\\gcd" to "gcd",
        "\\lcm" to "lcm",
        "\\exp" to "exp",
        "\\log" to "log",
        "\\ln" to "ln",
        "\\lg" to "lg",
        "\\sin" to "sin",
        "\\cos" to "cos",
        "\\tan" to "tan",
        "\\cot" to "cot",
        "\\sec" to "sec",
        "\\csc" to "csc",
        "\\Pr" to "Pr",
        "\\bmod" to "mod",

        // Layout / Spacing / Style No-ops
        "\\displaystyle" to "",
        "\\scriptscriptstyle" to "",
        "\\scriptstyle" to "",
        "\\textstyle" to "",
        "\\nolimits" to "",
        "\\limits" to "",
        "\\noindent" to "",
        "\\qquad" to "  ",
        "\\quad" to " ",
        "\\enspace" to " ",
        "\\thinspace" to " ",

        // Greek uppercase
        "\\Gamma" to "Γ", "\\Delta" to "Δ", "\\Theta" to "Θ",
        "\\Lambda" to "Λ", "\\Xi" to "Ξ", "\\Pi" to "Π",
        "\\Sigma" to "Σ", "\\Upsilon" to "Υ", "\\Phi" to "Φ",
        "\\Psi" to "Ψ", "\\Omega" to "Ω",

        // Greek lowercase
        "\\varepsilon" to "ε", "\\vartheta" to "ϑ", "\\varpi" to "ϖ",
        "\\varrho" to "ϱ", "\\varsigma" to "ς", "\\varphi" to "φ",
        "\\alpha" to "α", "\\beta" to "β", "\\gamma" to "γ",
        "\\delta" to "δ", "\\epsilon" to "ϵ", "\\zeta" to "ζ",
        "\\eta" to "η", "\\theta" to "θ", "\\iota" to "ι",
        "\\kappa" to "κ", "\\lambda" to "λ", "\\mu" to "μ",
        "\\nu" to "ν", "\\xi" to "ξ", "\\omicron" to "ο",
        "\\pi" to "π", "\\rho" to "ρ", "\\sigma" to "σ",
        "\\tau" to "τ", "\\upsilon" to "υ", "\\phi" to "ϕ",
        "\\chi" to "χ", "\\psi" to "ψ", "\\omega" to "ω"
    )

    private val subSupTextWrapperRegex = Regex("""([_^])\\(?:text|textbf|textit|textrm|textsf|texttt|textsc|mathrm|mathbf|mathit|mathsf|mathtt|operatorname\*?|pmb|boldsymbol|bm|bold|emph|mbox|hbox)\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}""")
    private val textWrapperRegex = Regex("""\\(?:text|textbf|textit|textrm|textsf|texttt|textsc|mathrm|mathbf|mathit|mathsf|mathtt|operatorname\*?|pmb|boldsymbol|bm|bold|emph|mbox|hbox|ce|pu)\{([^{}]*)\}""")
    private val colorWrapperRegex = Regex("""\\(?:textcolor|color)\{[^{}]*\}\{([^{}]*)\}|\\color\{[^{}]*\}""")
    private val cancelRegex = Regex("""\\(?:cancel|bcancel|xcancel|sout)\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}""")
    private val pmodRegex = Regex("""\\pmod\{([^{}]*)\}""")
    private val binomRegex = Regex("""\\(?:d|t)?binom\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}""")
    private val underbraceRegex = Regex("""\\underbrace\s*\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\s*(?:_\s*\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}|_\s*([a-zA-Z0-9])|\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\})?""")
    private val overbraceRegex = Regex("""\\overbrace\s*\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\s*(?:\^\s*\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}|\^\s*([a-zA-Z0-9])|\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\})?""")
    private val fracRegex = Regex("""\\(?:d|t|c)?frac\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}""")
    private val sqrtNRegex = Regex("""\\sqrt\[([^\]]*)\]\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}""")
    private val sqrtRegex = Regex("""\\sqrt\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}""")
    private val accentRegex = Regex("""\\(widehat|hat|widetilde|tilde|overline|bar|overrightarrow|vec|ddot|dot|underline)\{([^{}]*)\}""")
    private val sizingPrefixRegex = Regex("""\\(?:left|right|middle|bigl|bigr|Bigl|Bigr|biggl|biggr|Biggl|Biggr|big|Big|bigg|Bigg)\s*(?=[(\[{|⟨⟩⌊⌋⌈⌉‖/\\])""")
    private val supGroupRegex = Regex("""\^\{([^{}]+)\}""")
    private val supSingleRegex = Regex("""\^([0-9a-zA-Z+\-*⊤∘′∗])""")
    private val subGroupRegex = Regex("""_\{([^{}]+)\}""")
    private val subSingleRegex = Regex("""_([0-9a-zA-Zβγρφχ])""")
    private val extensibleArrowRegex = Regex("""\\x(rightarrow|leftarrow|Rightarrow|Leftarrow|leftrightarrow|Leftrightarrow|mapsto)(?:\[([^\]]*)\])?\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}""")
    private val oversetRegex = Regex("""\\overset\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}""")
    private val undersetRegex = Regex("""\\underset\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}""")
    private val boxedRegex = Regex("""\\boxed\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}""")
    private val mathEnvRegex = Regex("""\\(?:begin|end)\{(?:aligned|align\*?|matrix|bmatrix|pmatrix|vmatrix|Vmatrix|Bmatrix|cases|split|gather\*?|multline\*?|array|equation\*?|subequations)\}(?:\{[^{}]*\})?""")
    private val mathTagRegex = Regex("""\\tag\*?\{([^{}]*)\}""")
    private val mathLabelRegex = Regex("""[ \t]*\\label\s*\{([^{}]*)\}""")

    private val subequationsEnvRegex = Regex("""\\(?:begin|end)\{subequations\}""")
    private val eqrefRegex = Regex("""\\eqref\{([^{}]*)\}""")
    private val mathbbAliasRegex = Regex("""\\(?:mathbbm(?:ss|tt)?|mathds)(?![A-Za-z])""")
    private val mathbfcalAliasRegex = Regex("""\\mathbfcal(?![A-Za-z])""")

    /** Strips KaTeX-unsupported equation metadata and normalizes common AMS environments before KaTeX rendering. */
    fun sanitizeForKaTeX(latex: String): String {
        var s = LaTeXDocumentConverter.stripSingleOuterMathDelimiter(latex, allowSingleDollar = false)
        if (s.isEmpty()) return ""
        if (s.contains("\\label")) {
            s = mathLabelRegex.replace(s, "")
        }
        if (s.contains("subequations")) {
            s = subequationsEnvRegex.replace(s, "")
        }
        if (s.contains("multline")) {
            s = s.replace("\\begin{multline}", "\\begin{gather}")
                .replace("\\end{multline}", "\\end{gather}")
                .replace("\\begin{multline*}", "\\begin{gather*}")
                .replace("\\end{multline*}", "\\end{gather*}")
        }
        if (s.contains("flalign")) {
            s = s.replace("\\begin{flalign}", "\\begin{align}")
                .replace("\\end{flalign}", "\\end{align}")
                .replace("\\begin{flalign*}", "\\begin{align*}")
                .replace("\\end{flalign*}", "\\end{align*}")
        }
        if (s.contains("eqnarray")) {
            s = s.replace("\\begin{eqnarray*}", "\\begin{aligned}")
                .replace("\\end{eqnarray*}", "\\end{aligned}")
                .replace("\\begin{eqnarray}", "\\begin{aligned}")
                .replace("\\end{eqnarray}", "\\end{aligned}")
        }
        if (s.contains("\\mathbbm") || s.contains("\\mathds")) {
            s = mathbbAliasRegex.replace(s, "\\\\mathbb")
        }
        if (s.contains("\\mathbfcal")) {
            s = mathbfcalAliasRegex.replace(s, "\\\\mathcal")
        }
        if (s.contains("\\eqref")) {
            s = eqrefRegex.replace(s, "(\\\\text{$1})")
        }
        return s.trim()
    }
    private val negatedOpRegex = Regex("""\\not\s*(\\(?:in|equiv|sim|approx|cong|subset|subseteq|supset|supseteq|parallel|mid)\b|=)""")
    private val bareOperatorLimitsRegex = Regex("""(\b(?:lim sup|lim inf|arg max|arg min|lim|max|min|sup|inf)|[∑∏∐∫∬∭∮∯∰⋃⋂⨁⨂⨀⨆⨄⋁⋀])\s*(?:_\{([^{}]+)\}|_([0-9a-zA-Z]))?(?:\s*(?:\^\{([^{}]+)\}|\^([0-9a-zA-Z+\-*⊤∘′∗])))?""")

    private val blockRegex = Regex("""```[a-zA-Z0-9_\-]*\n[\s\S]*?```""")
    private val inlineRegex = Regex("""`[^`\n]+`""")
    private val blockMathRegex = Regex("""\$\$([\s\S]+?)\$\$|\\\[([\s\S]+?)\\\]""")
    private val inlineMathRegex = Regex("""(?<!\\)\$(?!\s)([^$\n]+?)(?<!\s)(?<!\\)\$|\\\(([\s\S]+?)\\\)""")

    private val symbolLookup: Map<String, String> by lazy {
        val map = mutableMapOf<String, String>()
        for ((pattern, replacement) in symbols) {
            val cmd = pattern.removePrefix("\\")
            map[cmd] = replacement
        }
        map
    }

    private val wordBoundaryCommands = setOf(
        "to", "gets", "le", "ge", "ne", "in", "ni", "empty", "sim",
        "mid", "ll", "gg", "cup", "cap", "neg", "top", "bot", "vee",
        "div", "pm", "mp", "ast", "wr", "int", "sum", "prod", "ell",
        "wp", "Re", "Im", "Box", "lim", "sup", "inf", "max", "min",
        "arg", "det", "dim", "ker", "hom", "deg", "gcd", "lcm", "exp",
        "log", "ln", "lg", "sin", "cos", "tan", "cot", "sec", "csc", "Pr"
    )

    private enum class MathFontStyle {
        SCRIPT,
        BLACKBOARD,
        FRAKTUR
    }

    private val calligraphicCharMap: Map<Char, String> = mapOf(
        'A' to "𝒜", 'B' to "ℬ", 'C' to "𝒞", 'D' to "𝒟", 'E' to "ℰ", 'F' to "ℱ", 'G' to "𝒢", 'H' to "ℋ",
        'I' to "ℐ", 'J' to "𝒥", 'K' to "𝒦", 'L' to "ℒ", 'M' to "ℳ", 'N' to "𝒩", 'O' to "𝒪", 'P' to "𝒫",
        'Q' to "𝒬", 'R' to "ℛ", 'S' to "𝒮", 'T' to "𝒯", 'U' to "𝒰", 'V' to "𝒱", 'W' to "𝒲", 'X' to "𝒳",
        'Y' to "𝒴", 'Z' to "𝒵",
        'a' to "𝒶", 'b' to "𝒷", 'c' to "𝒸", 'd' to "𝒹", 'e' to "ℯ", 'f' to "𝒻", 'g' to "ℊ", 'h' to "𝒽",
        'i' to "𝒾", 'j' to "𝒿", 'k' to "𝓀", 'l' to "𝓁", 'm' to "𝓂", 'n' to "𝓃", 'o' to "ℴ", 'p' to "𝓅",
        'q' to "𝓆", 'r' to "𝓇", 's' to "𝓈", 't' to "𝓉", 'u' to "𝓊", 'v' to "𝓋", 'w' to "𝓌", 'x' to "𝓍",
        'y' to "𝓎", 'z' to "𝓏"
    )

    private val blackboardCharMap: Map<Char, String> = mapOf(
        'A' to "𝔸", 'B' to "𝔹", 'C' to "ℂ", 'D' to "𝔻", 'E' to "𝔼", 'F' to "𝔽", 'G' to "𝔾", 'H' to "ℍ",
        'I' to "𝕀", 'J' to "𝕁", 'K' to "𝕂", 'L' to "𝕃", 'M' to "𝕄", 'N' to "ℕ", 'O' to "𝕆", 'P' to "ℙ",
        'Q' to "ℚ", 'R' to "ℝ", 'S' to "𝕊", 'T' to "𝕋", 'U' to "𝕌", 'V' to "𝕍", 'W' to "𝕎", 'X' to "𝕏",
        'Y' to "𝕐", 'Z' to "ℤ",
        'a' to "𝕒", 'b' to "𝕓", 'c' to "𝕔", 'd' to "𝕕", 'e' to "𝕖", 'f' to "𝕗", 'g' to "𝕘", 'h' to "𝕙",
        'i' to "𝕚", 'j' to "𝕛", 'k' to "𝕜", 'l' to "𝕝", 'm' to "𝕞", 'n' to "𝕟", 'o' to "𝕠", 'p' to "𝕡",
        'q' to "𝕢", 'r' to "𝕣", 's' to "𝕤", 't' to "𝕥", 'u' to "𝕦", 'v' to "𝕧", 'w' to "𝕨", 'x' to "𝕩",
        'y' to "𝕪", 'z' to "𝕫",
        '0' to "𝟘", '1' to "𝟙", '2' to "𝟚", '3' to "𝟛", '4' to "𝟜", '5' to "𝟝", '6' to "𝟞", '7' to "𝟟",
        '8' to "𝟠", '9' to "𝟡"
    )

    private val frakturCharMap: Map<Char, String> = mapOf(
        'A' to "𝔄", 'B' to "𝔅", 'C' to "ℭ", 'D' to "𝔇", 'E' to "𝔈", 'F' to "𝔉", 'G' to "𝔊", 'H' to "ℌ",
        'I' to "ℑ", 'J' to "𝔍", 'K' to "𝔎", 'L' to "𝔏", 'M' to "𝔐", 'N' to "𝔑", 'O' to "𝔒", 'P' to "𝔓",
        'Q' to "𝔔", 'R' to "ℜ", 'S' to "𝔖", 'T' to "𝔗", 'U' to "𝔘", 'V' to "𝔙", 'W' to "𝔚", 'X' to "𝔛",
        'Y' to "𝔜", 'Z' to "ℨ",
        'a' to "𝔞", 'b' to "𝔟", 'c' to "𝔠", 'd' to "𝔡", 'e' to "𝔢", 'f' to "𝔣", 'g' to "𝔤", 'h' to "𝔥",
        'i' to "𝔦", 'j' to "𝔧", 'k' to "𝔨", 'l' to "𝔩", 'm' to "𝔪", 'n' to "𝔫", 'o' to "𝔬", 'p' to "𝔭",
        'q' to "𝔮", 'r' to "𝔯", 's' to "𝔰", 't' to "𝔱", 'u' to "𝔲", 'v' to "𝔳", 'w' to "𝔴", 'x' to "𝔵",
        'y' to "𝔶", 'z' to "𝔷"
    )

    private fun mathFontStyle(cmdName: String): MathFontStyle? = when (cmdName) {
        "mathcal", "mathscr", "mathbfcal", "cal" -> MathFontStyle.SCRIPT
        "mathbb", "mathbbm", "mathbbmss", "mathbbmtt", "mathds", "Bbb" -> MathFontStyle.BLACKBOARD
        "mathfrak", "frak" -> MathFontStyle.FRAKTUR
        else -> null
    }

    private fun isGroupSwitchFontCommand(cmdName: String): Boolean =
        cmdName == "cal" || cmdName == "Bbb" || cmdName == "frak"

    private fun isAsciiLetter(ch: Char): Boolean = (ch in 'a'..'z') || (ch in 'A'..'Z')

    private fun isAsciiAlphaNum(ch: Char): Boolean = isAsciiLetter(ch) || (ch in '0'..'9')

    private fun isCombiningMark(ch: Char): Boolean {
        val t = Character.getType(ch)
        return t == Character.NON_SPACING_MARK.toInt() ||
            t == Character.COMBINING_SPACING_MARK.toInt() ||
            t == Character.ENCLOSING_MARK.toInt()
    }

    private fun nextGraphemeEnd(input: String, start: Int): Int {
        val n = input.length
        if (start >= n) return n
        val cp = Character.codePointAt(input, start)
        var end = start + Character.charCount(cp)
        while (end < n && isCombiningMark(input[end])) {
            end++
        }
        return end
    }

    private fun mapAsciiCharForMathFont(ch: Char, style: MathFontStyle): String = when (style) {
        MathFontStyle.SCRIPT -> calligraphicCharMap[ch] ?: ch.toString()
        MathFontStyle.BLACKBOARD -> blackboardCharMap[ch] ?: ch.toString()
        MathFontStyle.FRAKTUR -> frakturCharMap[ch] ?: ch.toString()
    }

    private fun findMatchingCloseBrace(input: String, openIdx: Int): Int {
        val n = input.length
        if (openIdx < 0 || openIdx >= n || input[openIdx] != '{') return -1
        var depth = 0
        var k = openIdx
        while (k < n) {
            val ch = input[k]
            if (ch == '\\' && k + 1 < n) {
                k += 2
                continue
            }
            if (ch == '{') {
                depth++
            } else if (ch == '}') {
                depth--
                if (depth == 0) return k
            }
            k++
        }
        return -1
    }

    private fun styleMathFontText(inner: String, style: MathFontStyle): String {
        if (inner.isEmpty()) return ""
        val n = inner.length
        val sb = StringBuilder(n * 2)
        var k = 0
        while (k < n) {
            val ch = inner[k]
            if (ch == '\\') {
                if (k + 1 < n && isAsciiLetter(inner[k + 1])) {
                    var end = k + 1
                    while (end < n && isAsciiLetter(inner[end])) end++
                    sb.append(inner, k, end)
                    k = end
                } else if (k + 1 < n) {
                    sb.append(ch)
                    sb.append(inner[k + 1])
                    k += 2
                } else {
                    sb.append(ch)
                    k++
                }
                continue
            }
            if (ch == '_' || ch == '^') {
                sb.append(ch)
                k++
                while (k < n && (inner[k] == ' ' || inner[k] == '\t')) {
                    sb.append(inner[k])
                    k++
                }
                if (k < n && inner[k] == '{') {
                    val closeIdx = findMatchingCloseBrace(inner, k)
                    if (closeIdx != -1) {
                        sb.append(inner, k, closeIdx + 1)
                        k = closeIdx + 1
                        continue
                    }
                } else if (k < n) {
                    if (inner[k] == '\\' && k + 1 < n && isAsciiLetter(inner[k + 1])) {
                        var end = k + 1
                        while (end < n && isAsciiLetter(inner[end])) end++
                        sb.append(inner, k, end)
                        k = end
                    } else {
                        val nextK = nextGraphemeEnd(inner, k)
                        sb.append(inner, k, nextK)
                        k = nextK
                    }
                    continue
                }
                continue
            }
            if (isAsciiAlphaNum(ch)) {
                sb.append(mapAsciiCharForMathFont(ch, style))
            } else {
                sb.append(ch)
            }
            k++
        }
        return sb.toString()
    }

    private fun replaceMathFontCommands(input: String, isMathMode: Boolean, depth: Int = 0): String {
        if (!input.contains('\\') || depth >= 8) return input
        val n = input.length
        val sb = StringBuilder(n)
        var i = 0

        while (i < n) {
            val ch = input[i]
            // Group-switch form: {\cal L}, {\Bbb R}, {\frak g}
            if (ch == '{') {
                var p = i + 1
                while (p < n && (input[p] == ' ' || input[p] == '\t')) p++
                if (p < n && input[p] == '\\' && p + 1 < n && isAsciiLetter(input[p + 1])) {
                    var cmdEnd = p + 1
                    while (cmdEnd < n && isAsciiLetter(input[cmdEnd])) cmdEnd++
                    val switchCmd = input.substring(p + 1, cmdEnd)
                    val style = if (isGroupSwitchFontCommand(switchCmd)) mathFontStyle(switchCmd) else null
                    if (style != null && (cmdEnd >= n || input[cmdEnd] != '{')) {
                        val closeIdx = findMatchingCloseBrace(input, i)
                        if (closeIdx != -1) {
                            var contentStart = cmdEnd
                            while (contentStart < closeIdx && (input[contentStart] == ' ' || input[contentStart] == '\t')) {
                                contentStart++
                            }
                            var contentEnd = closeIdx
                            while (contentEnd > contentStart && (input[contentEnd - 1] == ' ' || input[contentEnd - 1] == '\t')) {
                                contentEnd--
                            }
                            val rawInner = if (contentStart < contentEnd) input.substring(contentStart, contentEnd) else ""
                            val resolvedInner = if (rawInner.contains('\\')) {
                                replaceMathFontCommands(rawInner, isMathMode, depth + 1)
                            } else {
                                rawInner
                            }
                            val styled = styleMathFontText(resolvedInner, style)
                            if (isMathMode && i > 0 && (input[i - 1] == '_' || input[i - 1] == '^')) {
                                sb.append('{').append(styled).append('}')
                            } else {
                                sb.append(styled)
                            }
                            i = closeIdx + 1
                            continue
                        }
                    }
                }
                sb.append(ch)
                i++
                continue
            }

            if (ch == '\\' && i + 1 < n) {
                if (!isAsciiLetter(input[i + 1])) {
                    sb.append(ch)
                    sb.append(input[i + 1])
                    i += 2
                    continue
                }
                var j = i + 1
                while (j < n && isAsciiLetter(input[j])) j++
                val cmdName = input.substring(i + 1, j)
                val style = mathFontStyle(cmdName)
                if (style == null) {
                    sb.append(input, i, j)
                    i = j
                    continue
                }

                var argStart = j
                while (argStart < n && (input[argStart] == ' ' || input[argStart] == '\t')) argStart++
                if (argStart >= n) {
                    sb.append(input, i, j)
                    i = j
                    continue
                }

                if (input[argStart] == '{') {
                    val closeIdx = findMatchingCloseBrace(input, argStart)
                    if (closeIdx != -1) {
                        var contentStart = argStart + 1
                        while (contentStart < closeIdx && (input[contentStart] == ' ' || input[contentStart] == '\t')) {
                            contentStart++
                        }
                        var contentEnd = closeIdx
                        while (contentEnd > contentStart && (input[contentEnd - 1] == ' ' || input[contentEnd - 1] == '\t')) {
                            contentEnd--
                        }
                        val rawInner = if (contentStart < contentEnd) input.substring(contentStart, contentEnd) else ""
                        val resolvedInner = if (rawInner.contains('\\')) {
                            replaceMathFontCommands(rawInner, isMathMode, depth + 1)
                        } else {
                            rawInner
                        }
                        val styled = styleMathFontText(resolvedInner, style)
                        if (isMathMode && i > 0 && (input[i - 1] == '_' || input[i - 1] == '^')) {
                            sb.append('{').append(styled).append('}')
                        } else {
                            sb.append(styled)
                        }
                        i = closeIdx + 1
                        continue
                    }
                    sb.append(input, i, j)
                    i = j
                    continue
                }

                val argChar = input[argStart]
                if (argChar == '\\' || argChar == '}' || argChar == '\n' || argChar == '\r') {
                    sb.append(input, i, j)
                    i = j
                    continue
                }

                if (isAsciiAlphaNum(argChar)) {
                    val tokenEnd = nextGraphemeEnd(input, argStart)
                    if (!isMathMode && tokenEnd < n && isAsciiLetter(input[tokenEnd])) {
                        sb.append(input, i, j)
                        i = j
                        continue
                    }
                    val mapped = mapAsciiCharForMathFont(argChar, style)
                    val trailingMarks = if (tokenEnd > argStart + 1) input.substring(argStart + 1, tokenEnd) else ""
                    val styled = mapped + trailingMarks
                    if (isMathMode && i > 0 && (input[i - 1] == '_' || input[i - 1] == '^')) {
                        sb.append('{').append(styled).append('}')
                    } else {
                        sb.append(styled)
                    }
                    i = tokenEnd
                    continue
                }

                if (isMathMode && !argChar.isWhitespace() && argChar != '_' && argChar != '^') {
                    val tokenEnd = nextGraphemeEnd(input, argStart)
                    val styled = input.substring(argStart, tokenEnd)
                    if (i > 0 && (input[i - 1] == '_' || input[i - 1] == '^')) {
                        sb.append('{').append(styled).append('}')
                    } else {
                        sb.append(styled)
                    }
                    i = tokenEnd
                    continue
                }

                sb.append(input, i, j)
                i = j
                continue
            }

            sb.append(ch)
            i++
        }
        return sb.toString()
    }

    private fun replaceSymbolsSinglePass(input: String): String {
        if (!input.contains('\\')) return input
        val sb = StringBuilder(input.length)
        var i = 0
        val n = input.length
        while (i < n) {
            val ch = input[i]
            if (ch == '\\' && i + 1 < n && ((input[i + 1] in 'a'..'z') || (input[i + 1] in 'A'..'Z'))) {
                var j = i + 1
                while (j < n && ((input[j] in 'a'..'z') || (input[j] in 'A'..'Z'))) j++
                val cmdName = input.substring(i + 1, j)
                var fullKey = cmdName
                if (j < n && input[j] == '{') {
                    val closeBrace = input.indexOf('}', j + 1)
                    if (closeBrace != -1) {
                        val paramKey = cmdName + input.substring(j, closeBrace + 1)
                        if (symbolLookup.containsKey(paramKey)) {
                            fullKey = paramKey
                            j = closeBrace + 1
                        }
                    }
                }
                val replacement = symbolLookup[fullKey]
                if (replacement != null) {
                    if (wordBoundaryCommands.contains(fullKey) && j < n && ((input[j] in 'a'..'z') || (input[j] in 'A'..'Z'))) {
                        sb.append(ch)
                        i++
                    } else {
                        sb.append(replacement)
                        i = j
                    }
                } else {
                    sb.append(ch)
                    i++
                }
            } else {
                sb.append(ch)
                i++
            }
        }
        return sb.toString()
    }

    private fun unwrapTextAndFontCommands(input: String): String {
        if (!input.contains('\\')) return input
        var str = subSupTextWrapperRegex.replace(input, "$1{$2}")
        str = colorWrapperRegex.replace(str, "$1")
        for (pass in 0 until 4) {
            val next = textWrapperRegex.replace(str, "$1")
            if (next == str) break
            str = next
        }
        return str
    }

    /**
     * Converts \underbrace{A}_{B}, \underbrace{A}{B}, \underbrace{A}_B, \underbrace{A} and \overbrace equivalents into A〔B〕.
     */
    fun replaceUnderOverBraces(input: String): String {
        if (!input.contains("brace")) return input
        var str = input

        fun applyBraceRegex(regex: Regex) {
            for (pass in 0 until 4) {
                if (!regex.containsMatchIn(str)) break
                str = regex.replace(str) { match ->
                    val base = match.groupValues[1].trim().replace(Regex("[ \\t]+"), " ")
                    val note = listOf(2, 3, 4)
                        .mapNotNull { idx -> match.groups[idx]?.value?.trim() }
                        .firstOrNull { it.isNotEmpty() }
                        .orEmpty()
                        .replace(Regex("[ \\t]+"), " ")
                    if (note.isEmpty()) base else "$base〔$note〕"
                }
            }
        }

        applyBraceRegex(underbraceRegex)
        applyBraceRegex(overbraceRegex)
        return str
    }

    private fun replaceBareOperatorLimits(input: String): String {
        if (!input.contains('_') && !input.contains('^')) return input
        return bareOperatorLimitsRegex.replace(input) { match ->
            val op = match.groupValues[1]
            val subGroup = match.groups[2]?.value
            val subSingle = match.groups[3]?.value
            val supGroup = match.groups[4]?.value
            val supSingle = match.groups[5]?.value
            if (subGroup == null && subSingle == null && supGroup == null && supSingle == null) {
                match.value
            } else {
                val subPart = when {
                    subGroup != null -> {
                        val inner = subGroup.trim()
                        val canMapAll = inner.isNotEmpty() && inner.all { subscriptMap.containsKey(it) || it == ' ' || it == ',' }
                        if (canMapAll) inner.map { subscriptMap[it] ?: it.toString() }.joinToString("") else "₍$inner₎"
                    }
                    subSingle != null -> {
                        val c = subSingle.firstOrNull()
                        if (c != null && subscriptMap.containsKey(c)) subscriptMap[c]!! else "₍$subSingle₎"
                    }
                    else -> ""
                }
                val supPart = when {
                    supGroup != null -> {
                        val inner = supGroup.trim()
                        val canMapAll = inner.isNotEmpty() && inner.all { superscriptMap.containsKey(it) || it == ' ' || it == ',' }
                        if (canMapAll) inner.map { superscriptMap[it] ?: it.toString() }.joinToString("") else "⁽$inner⁾"
                    }
                    supSingle != null -> {
                        val c = supSingle.firstOrNull()
                        if (c != null && superscriptMap.containsKey(c)) superscriptMap[c]!! else "⁽$supSingle⁾"
                    }
                    else -> ""
                }
                "$op$subPart$supPart"
            }
        }
    }

    private fun replaceStructuralMathCommands(input: String): String {
        if (!input.contains('\\')) return input
        var str = input

        if (str.contains("\\not")) {
            str = negatedOpRegex.replace(str) { match ->
                when (val op = match.groupValues[1]) {
                    "\\in" -> "∉"
                    "=" -> "≠"
                    "\\equiv" -> "≢"
                    "\\sim" -> "≁"
                    "\\approx" -> "≉"
                    "\\cong" -> "≇"
                    "\\subset" -> "⊄"
                    "\\subseteq" -> "⊈"
                    "\\supset" -> "⊅"
                    "\\supseteq" -> "⊉"
                    "\\parallel" -> "∦"
                    "\\mid" -> "∤"
                    else -> op
                }
            }
        }

        str = boxedRegex.replace(str, "[$1]")
        str = cancelRegex.replace(str, "~~$1~~")
        str = pmodRegex.replace(str, "(mod $1)")
        str = oversetRegex.replace(str, "$2 ($1)")
        str = undersetRegex.replace(str, "$2 ($1)")
        str = binomRegex.replace(str, "C($1, $2)")

        str = sqrtNRegex.replace(str) { match ->
            val n = match.groupValues[1].map { superscriptMap[it] ?: it.toString() }.joinToString("")
            val inner = match.groupValues[2]
            "${n}√($inner)"
        }
        for (pass in 0 until 2) {
            val next = sqrtRegex.replace(str, "√($1)")
            if (next == str) break
            str = next
        }
        for (pass in 0 until 3) {
            val next = fracRegex.replace(str) { match ->
                val num = formatFractionPart(match.groupValues[1])
                val den = formatFractionPart(match.groupValues[2])
                "$num / $den"
            }
            if (next == str) break
            str = next
        }

        str = accentRegex.replace(str) { match ->
            val cmd = match.groupValues[1]
            val base = match.groupValues[2].trim()
            val combining = when (cmd) {
                "hat", "widehat" -> "\u0302"
                "tilde", "widetilde" -> "\u0303"
                "bar", "overline" -> "\u0304"
                "vec", "overrightarrow" -> "\u20D7"
                "dot" -> "\u0307"
                "ddot" -> "\u0308"
                "underline" -> "\u0332"
                else -> ""
            }
            when {
                base.isEmpty() -> ""
                base.length == 1 || cmd == "overline" || cmd == "underline" ->
                    base.map { "$it$combining" }.joinToString("")
                else -> base + combining
            }
        }

        return str
    }

    private fun cleanSizingAndDelimiters(input: String, isMathMode: Boolean): String {
        var str = input
            .replace("\\left.", "")
            .replace("\\right.", "")
            .replace("\\left\\|", "‖")
            .replace("\\right\\|", "‖")
            .replace("\\left|", "|")
            .replace("\\right|", "|")
            .replace("\\left(", "(")
            .replace("\\right)", ")")
            .replace("\\left[", "[")
            .replace("\\right]", "]")
            .replace("\\left\\{", "{")
            .replace("\\right\\}", "}")
        str = sizingPrefixRegex.replace(str, "")
        if (isMathMode) {
            str = str
                .replace("\\|", "‖")
                .replace("\\{", "{")
                .replace("\\}", "}")
                .replace("\\%", "%")
                .replace("\\_", "_")
                .replace("\\,", " ")
                .replace("\\;", " ")
                .replace("\\:", " ")
                .replace("\\!", "")
                .replace("\\quad", " ")
                .replace("\\qquad", "  ")
        }
        return str
    }

    /**
     * Translates dynamic extensible arrows like \xrightarrow{text} into clean native Unicode typography.
     */
    fun replaceExtensibleArrows(input: String): String {
        if (!input.contains("\\x")) return input
        return extensibleArrowRegex.replace(input) { match ->
            val arrowType = match.groupValues[1]
            val rawSub = match.groups[2]?.value
            val rawSup = match.groupValues[3]
            val sup = cleanArrowLabel(rawSup)
            val sub = if (rawSub != null) cleanArrowLabel(rawSub) else ""

            when (arrowType) {
                "rightarrow" -> when {
                    sup.isNotEmpty() && sub.isNotEmpty() -> "──($sup / $sub)──>"
                    sup.isNotEmpty() -> "──($sup)──>"
                    sub.isNotEmpty() -> "──($sub)──>"
                    else -> "⟶"
                }
                "leftarrow" -> when {
                    sup.isNotEmpty() && sub.isNotEmpty() -> "<──($sup / $sub)──"
                    sup.isNotEmpty() -> "<──($sup)──"
                    sub.isNotEmpty() -> "<──($sub)──"
                    else -> "⟵"
                }
                "Rightarrow" -> when {
                    sup.isNotEmpty() && sub.isNotEmpty() -> "══($sup / $sub)══>"
                    sup.isNotEmpty() -> "══($sup)══>"
                    sub.isNotEmpty() -> "══($sub)══>"
                    else -> "⟹"
                }
                "Leftarrow" -> when {
                    sup.isNotEmpty() && sub.isNotEmpty() -> "<══($sup / $sub)══"
                    sup.isNotEmpty() -> "<══($sup)══"
                    sub.isNotEmpty() -> "<══($sub)══"
                    else -> "⟸"
                }
                "leftrightarrow" -> when {
                    sup.isNotEmpty() && sub.isNotEmpty() -> "<──($sup / $sub)──>"
                    sup.isNotEmpty() -> "<──($sup)──>"
                    sub.isNotEmpty() -> "<──($sub)──>"
                    else -> "⟷"
                }
                "Leftrightarrow" -> when {
                    sup.isNotEmpty() && sub.isNotEmpty() -> "<══($sup / $sub)══>"
                    sup.isNotEmpty() -> "<══($sup)══>"
                    sub.isNotEmpty() -> "<══($sub)══>"
                    else -> "⟺"
                }
                "mapsto" -> when {
                    sup.isNotEmpty() && sub.isNotEmpty() -> "|──($sup / $sub)──>"
                    sup.isNotEmpty() -> "|──($sup)──>"
                    sub.isNotEmpty() -> "|──($sub)──>"
                    else -> "⟼"
                }
                else -> "⟶"
            }
        }
    }

    private fun cleanArrowLabel(label: String): String {
        var s = unwrapTextAndFontCommands(label.trim())
        s = replaceMathFontCommands(s, isMathMode = true)
        if (s.contains('\\')) s = unwrapTextAndFontCommands(s)
        s = replaceSymbolsSinglePass(s)
        if (s.contains('\\')) s = replaceMathFontCommands(s, isMathMode = true)
        s = s.replace("{", "").replace("}", "").replace(Regex("[ \\t]+"), " ")
        return s.trim()
    }

    private val matrixCasesEnvRegex = Regex("""\\begin\{(cases|pmatrix|bmatrix|Bmatrix|vmatrix|Vmatrix|matrix)\}([\s\S]*?)\\end\{\1\}""")

    private fun formatMatrixAndCasesEnvs(input: String): String {
        if (!input.contains("\\begin{")) return input
        return matrixCasesEnvRegex.replace(input) { match ->
            val env = match.groupValues[1]
            val body = match.groupValues[2]
            val rawRows = body.split("\\\\")
                .map { it.trim() }
                .filter { it.isNotEmpty() }
            if (rawRows.isEmpty()) return@replace ""

            if (env == "cases") {
                val rows = rawRows.map { row ->
                    val cols = row.split("&").map { it.trim() }
                    if (cols.size >= 2 && cols[1].isNotEmpty()) {
                        "${cols[0]}  (${cols.drop(1).joinToString(", ")})"
                    } else {
                        cols.firstOrNull() ?: row
                    }
                }
                if (rows.size == 1) {
                    "{ ${rows[0]}"
                } else {
                    rows.mapIndexed { idx, r ->
                        val glyph = when (idx) {
                            0 -> "⎧"
                            rows.lastIndex -> "⎩"
                            else -> "⎨"
                        }
                        "$glyph $r"
                    }.joinToString("\n")
                }
            } else {
                val (openB, closeB) = when (env) {
                    "pmatrix" -> "(" to ")"
                    "bmatrix" -> "[" to "]"
                    "Bmatrix" -> "{" to "}"
                    "vmatrix" -> "|" to "|"
                    "Vmatrix" -> "‖" to "‖"
                    else -> "[" to "]"
                }
                val rows = rawRows.map { row ->
                    val cols = row.split("&").map { it.trim() }
                    "$openB ${cols.joinToString(", ")} $closeB"
                }
                if (rows.size > 1) "[${rows.joinToString("; ")}]" else rows[0]
            }
        }
    }

    /**
     * Translates an isolated math expression into Unicode.
     */
    fun cleanMathExpression(input: String): String {
        var str = input

        // 1. Unwrap \text{...}, \mathrm{...}, \mathbf{...}, \textcolor{...}{...} and resolve math alphabet commands
        str = unwrapTextAndFontCommands(str)
        str = replaceMathFontCommands(str, isMathMode = true)
        if (str.contains('\\')) {
            str = unwrapTextAndFontCommands(str)
        }

        // 2. Underbrace & Overbrace: \underbrace{a}_{b} -> a〔b〕
        str = replaceUnderOverBraces(str)

        // 3. Extensible arrows: \xrightarrow{训练} -> ──(训练)──>
        str = replaceExtensibleArrows(str)

        // 3b. Piecewise cases & matrix environments (\begin{cases}, \begin{pmatrix}, \begin{bmatrix}, etc.)
        str = formatMatrixAndCasesEnvs(str)

        // 4. Math tag, label, and environments
        str = mathTagRegex.replace(str, " ($1)")
        str = mathLabelRegex.replace(str, "")
        str = mathEnvRegex.replace(str, "")

        val escapedAmpPlaceholder = "\uE001"
        str = str.replace("\\&", escapedAmpPlaceholder)
            .replace("&=", "=")
            .replace("& =", "=")
            .replace("&", " ")
            .replace(escapedAmpPlaceholder, "&")

        // 5. Structural commands: \boxed, \overset, \underset, \binom, \sqrt, \frac, accents
        str = replaceStructuralMathCommands(str)

        // 6. Bracket & sizing cleanups
        str = cleanSizingAndDelimiters(str, isMathMode = true)

        // 7. Replace LaTeX symbols (single-pass scanner), then clean any remaining math font commands
        str = replaceSymbolsSinglePass(str)
        if (str.contains('\\')) {
            str = replaceMathFontCommands(str, isMathMode = true)
        }

        // 8. Convert superscripts
        if (str.contains("^")) {
            str = supGroupRegex.replace(str) { match ->
                val inner = match.groupValues[1].trim()
                val canMapAll = inner.isNotEmpty() && inner.all { superscriptMap.containsKey(it) || it == ' ' || it == ',' }
                if (canMapAll) {
                    inner.map { superscriptMap[it] ?: it.toString() }.joinToString("")
                } else {
                    "⁽$inner⁾"
                }
            }
            str = supSingleRegex.replace(str) { match ->
                val inner = match.groupValues[1]
                val char = inner.firstOrNull()
                if (char != null && superscriptMap.containsKey(char)) {
                    superscriptMap[char]!!
                } else {
                    "⁽$inner⁾"
                }
            }
        }

        // 9. Convert subscripts
        if (str.contains("_")) {
            str = subGroupRegex.replace(str) { match ->
                val inner = match.groupValues[1].trim()
                val canMapAll = inner.isNotEmpty() && inner.all { subscriptMap.containsKey(it) || it == ' ' || it == ',' }
                if (canMapAll) {
                    inner.map { subscriptMap[it] ?: it.toString() }.joinToString("")
                } else {
                    "₍$inner₎"
                }
            }
            str = subSingleRegex.replace(str) { match ->
                val inner = match.groupValues[1]
                val char = inner.firstOrNull()
                if (char != null && subscriptMap.containsKey(char)) {
                    subscriptMap[char]!!
                } else {
                    "₍$inner₎"
                }
            }
        }

        return str.trim()
    }

    private final class ProcessedMathCache {
        private data class Entry(val source: String, val processed: String)

        private val lock = Any()
        private val cache = LinkedHashMap<Int, Entry>(100, 0.75f, true)

        fun get(hash: Int, source: String): String? {
            synchronized(lock) {
                val entry = cache[hash] ?: return null
                return if (entry.source == source) entry.processed else null
            }
        }

        fun set(hash: Int, source: String, value: String) {
            synchronized(lock) {
                if (cache.size > 500) {
                    val it = cache.iterator()
                    if (it.hasNext()) {
                        it.next()
                        it.remove()
                    }
                }
                cache[hash] = Entry(source = source, processed = value)
            }
        }
    }

    private val cache = ProcessedMathCache()

    /**
     * Processes full document or paragraph text:
     * Replaces $$...$$, \[...\], $...$, and \(...\) blocks with clean Unicode math.
     * Also replaces common standalone LaTeX arrows and symbols outside formulas,
     * safely protecting code blocks and inline code spans.
     */
    fun process(text: String): String {
        if (!text.contains("$") && !text.contains("\\")) return text

        val hash = text.hashCode()
        cache.get(hash, text)?.let { return it }

        var protectedText = text

        // 1. Protect fenced code blocks ```...```
        val codeBlocks = mutableListOf<String>()
        protectedText = blockRegex.replace(protectedText) { match ->
            val token = "XXAGYBLOCKTOKEN${codeBlocks.size}XX"
            codeBlocks.add(match.value)
            token
        }

        // 2. Protect inline code spans `code`
        val inlineSpans = mutableListOf<String>()
        protectedText = inlineRegex.replace(protectedText) { match ->
            val token = "XXAGYINLINETOKEN${inlineSpans.size}XX"
            inlineSpans.add(match.value)
            token
        }

        // 3. Process display & inline math spans with currency-safe single-pass scanner
        protectedText = replaceInlineMathSpans(protectedText) { inner, _ ->
            cleanMathExpression(inner)
        }

        // 4. Transform standalone LaTeX constructs & symbols in bare prose
        if (protectedText.contains('\\')) {
            protectedText = processBareLatex(protectedText)
        }

        // 5. Restore inline code spans
        for (idx in inlineSpans.indices) {
            val token = "XXAGYINLINETOKEN${idx}XX"
            protectedText = protectedText.replace(token, inlineSpans[idx])
        }

        // 6. Restore fenced code blocks
        for (idx in codeBlocks.indices) {
            val token = "XXAGYBLOCKTOKEN${idx}XX"
            protectedText = protectedText.replace(token, codeBlocks[idx])
        }

        cache.set(hash, text, protectedText)
        return protectedText
    }

    sealed class InlineMathSegment {
        data class Text(val value: String) : InlineMathSegment()
        data class Math(val latex: String, val isDisplay: Boolean) : InlineMathSegment()
    }

    private val complexMathCommands = listOf(
        "\\frac", "\\dfrac", "\\tfrac", "\\cfrac", "\\over",
        "\\binom", "\\dbinom", "\\tbinom", "\\choose",
        "\\sqrt", "\\begin{", "\\underbrace", "\\overbrace",
        "\\overset", "\\underset", "\\stackrel", "\\substack",
        "\\xrightarrow", "\\xleftarrow", "\\xRightarrow", "\\xLeftarrow",
        "\\xleftrightarrow", "\\xLeftrightarrow", "\\xmapsto",
        "\\boxed", "\\cancel", "\\bcancel", "\\xcancel",
        "\\ce{", "\\pu{", "\\widehat", "\\widetilde",
        "\\overrightarrow", "\\overline", "\\underline",
        "\\hat{", "\\vec{", "\\bar{", "\\tilde{", "\\dot{", "\\ddot{",
        "\\color{", "\\textcolor{", "\\colorbox{",
        "\\sum_", "\\sum^", "\\prod_", "\\prod^", "\\int_", "\\int^",
        "\\iint", "\\iiint", "\\oint", "\\lim_", "\\limsup_", "\\liminf_",
        "\\argmax_", "\\argmin_", "\\bigcup_", "\\bigcap_", "\\bigoplus_", "\\bigotimes_"
    )

    private val richMathFontCommandRegex = Regex("""\\(?:mathcal|mathscr|mathbbm?(?:ss|tt)?|mathds|mathfrak|mathbfcal|cal|Bbb|frak)(?![A-Za-z])""")

    fun needsRichMathRendering(latex: String): Boolean {
        val trimmed = latex.trim()
        if (trimmed.isEmpty()) return false
        for (cmd in complexMathCommands) {
            if (trimmed.contains(cmd)) return true
        }
        if (trimmed.contains('\\') && richMathFontCommandRegex.containsMatchIn(trimmed)) {
            return true
        }
        if (trimmed.contains('_') && trimmed.contains('^')) return true
        if (trimmed.contains("_\\text") || trimmed.contains("_{\\text") || trimmed.contains("^\\text") || trimmed.contains("^{\\text") ||
            trimmed.contains("_\\mathrm") || trimmed.contains("_{\\mathrm") || trimmed.contains("^\\mathrm") || trimmed.contains("^{\\mathrm")
        ) {
            return true
        }
        if (trimmed.contains("^{") || trimmed.contains("_{")) {
            val cleaned = unwrapTextAndFontCommands(trimmed)
            for (m in supGroupRegex.findAll(cleaned)) {
                val inner = m.groupValues[1].trim()
                if (inner.contains('\\') || inner.contains('{') || !inner.all { superscriptMap.containsKey(it) || it == ' ' || it == ',' }) {
                    return true
                }
            }
            for (m in subGroupRegex.findAll(cleaned)) {
                val inner = m.groupValues[1].trim()
                if (inner.contains('\\') || inner.contains('{') || !inner.all { subscriptMap.containsKey(it) || it == ' ' || it == ',' }) {
                    return true
                }
            }
        }
        return false
    }

    fun hasExplicitColor(latex: String): Boolean {
        return latex.contains("\\color") || latex.contains("\\textcolor") || latex.contains("\\colorbox") || latex.contains("\\fcolorbox")
    }

    /**
     * A single KaTeX-renderable chunk of an inline or display formula.
     * Long inline formulas are split at safe top-level binary/relation/comma boundaries so narrow
     * mobile viewports wrap naturally instead of clipping off the right edge.
     */
    data class InlineMathChunk(
        val renderLatex: String,
        val rawSlice: String = renderLatex,
        val fallbackText: String,
        val isDisplay: Boolean
    )

    fun formatLatexWithDelimiters(rawLatex: String, isDisplay: Boolean): String {
        val trimmed = rawLatex.replace("\r\n", "\n").replace('\r', '\n').trim()
        if (trimmed.isEmpty()) return ""
        return if (isDisplay) "\$\$\n$trimmed\n\$\$" else "\$$trimmed\$"
    }

    /**
     * All valid inline math segments extracted by [splitInlineMathPreservingCodeSpans] (which
     * already filters out currency, shell variables, and code spans) should render through KaTeX
     * for uniform Computer Modern typography; KaTeX syntax failures fall back cleanly to Unicode.
     */
    fun shouldRenderInlineKaTeX(latex: String): Boolean {
        return latex.trim().isNotEmpty()
    }

    private val breakableBinRelCommands = setOf(
        "pm", "mp", "times", "cdot", "oplus", "otimes", "cup", "cap",
        "le", "leq", "leqslant", "ge", "geq", "geqslant", "ne", "neq",
        "approx", "equiv", "sim", "simeq", "cong", "propto", "triangleq", "coloneqq",
        "to", "rightarrow", "Rightarrow", "leftrightarrow", "Leftrightarrow",
        "implies", "iff", "mapsto", "in", "notin", "subset", "subseteq", "supset", "supseteq",
        "land", "lor", "wedge", "vee",
        "longrightarrow", "Longrightarrow", "longleftrightarrow", "Longleftrightarrow"
    )

    private val nonSplittableTopLevelCommands = setOf(
        "over", "choose", "atop",
        "displaystyle", "textstyle", "scriptstyle", "scriptscriptstyle",
        "bf", "it", "rm", "sf", "tt", "cal", "Bbb", "frak", "boldmath",
        "color", "textcolor", "colorbox", "fcolorbox"
    )

    /**
     * Splits a long inline LaTeX expression at safe depth-0 binary operators, relations, or commas
     * (never inside `{...}`, `(...)`, `[...]`, `\{...\}`, `\left...\right`, or `\begin...\end`).
     * Non-final chunks ending in a binary/relation operator receive a trailing empty group `{}`
     * for KaTeX rendering so TeX preserves natural binary/relation spacing on both sides.
     */
    fun splitBreakableInlineLatex(
        latex: String,
        minTotalLen: Int = 22,
        minChunkLen: Int = 10,
        minTailLen: Int = 5
    ): List<InlineMathChunk> {
        val trimmed = latex.trim()
        if (trimmed.isEmpty()) return emptyList()
        fun singleChunk() = listOf(
            InlineMathChunk(
                renderLatex = trimmed,
                rawSlice = trimmed,
                fallbackText = cleanMathExpression(trimmed),
                isDisplay = false
            )
        )
        if (trimmed.length < minTotalLen || hasExplicitColor(trimmed)) {
            return singleChunk()
        }

        // Token kind before current position:
        // 0 = start/open/op/punct (next +/- is unary), 1 = operand (next +/- is binary)
        var prevWasOperand = false
        var braceDepth = 0
        var escapedBraceDepth = 0
        var parenDepth = 0
        var bracketDepth = 0
        var leftRightDepth = 0
        var envDepth = 0

        data class BreakCandidate(val endIdx: Int, val needsEmptyGroup: Boolean)
        val candidates = ArrayList<BreakCandidate>()

        val n = trimmed.length
        var i = 0
        fun atTopLevel(): Boolean =
            braceDepth == 0 && escapedBraceDepth == 0 && parenDepth == 0 &&
                bracketDepth == 0 && leftRightDepth == 0 && envDepth == 0

        fun consumeLeftRightDelim(startIdx: Int): Int {
            var j = startIdx
            while (j < n && trimmed[j].isWhitespace()) j++
            if (j >= n) return j
            if (trimmed[j] == '\\') {
                if (j + 1 >= n) return n
                val next = trimmed[j + 1]
                if (next.isLetter()) {
                    var k = j + 2
                    while (k < n && trimmed[k].isLetter()) k++
                    return k
                }
                return j + 2
            }
            return j + 1
        }

        while (i < n) {
            val ch = trimmed[i]
            if (ch.isWhitespace()) {
                i++
                continue
            }
            if (ch == '\\') {
                if (i + 1 >= n) break
                val next = trimmed[i + 1]
                if (!next.isLetter()) {
                    when (next) {
                        '{' -> {
                            escapedBraceDepth++
                            prevWasOperand = false
                        }
                        '}' -> {
                            escapedBraceDepth--
                            if (escapedBraceDepth < 0) return singleChunk()
                            prevWasOperand = true
                        }
                        else -> {
                            // Spacing commands like \, \; \: \! or escaped punctuation
                            prevWasOperand = (next != ',' && next != ';' && next != ':')
                        }
                    }
                    i += 2
                    continue
                }
                var k = i + 2
                while (k < n && trimmed[k].isLetter()) k++
                val cmd = trimmed.substring(i + 1, k)
                when (cmd) {
                    "left" -> {
                        leftRightDepth++
                        i = consumeLeftRightDelim(k)
                        prevWasOperand = false
                        continue
                    }
                    "right" -> {
                        leftRightDepth--
                        if (leftRightDepth < 0) return singleChunk()
                        i = consumeLeftRightDelim(k)
                        prevWasOperand = true
                        continue
                    }
                    "begin" -> {
                        envDepth++
                        prevWasOperand = false
                        i = k
                        continue
                    }
                    "end" -> {
                        envDepth--
                        if (envDepth < 0) return singleChunk()
                        prevWasOperand = true
                        i = k
                        continue
                    }
                }
                if (atTopLevel() && cmd in nonSplittableTopLevelCommands) {
                    return singleChunk()
                }
                if (atTopLevel() && cmd in breakableBinRelCommands && prevWasOperand) {
                    var afterWs = k
                    while (afterWs < n && trimmed[afterWs].isWhitespace()) afterWs++
                    val hasScript = afterWs < n && (trimmed[afterWs] == '_' || trimmed[afterWs] == '^')
                    if (!hasScript) {
                        candidates.add(BreakCandidate(k, needsEmptyGroup = true))
                    }
                    prevWasOperand = false
                } else {
                    prevWasOperand = true
                }
                i = k
                continue
            }

            when (ch) {
                '{' -> {
                    braceDepth++
                    prevWasOperand = false
                }
                '}' -> {
                    braceDepth--
                    if (braceDepth < 0) return singleChunk()
                    prevWasOperand = true
                }
                '(' -> {
                    parenDepth++
                    prevWasOperand = false
                }
                ')' -> {
                    parenDepth--
                    if (parenDepth < 0) return singleChunk()
                    prevWasOperand = true
                }
                '[' -> {
                    bracketDepth++
                    prevWasOperand = false
                }
                ']' -> {
                    bracketDepth--
                    if (bracketDepth < 0) return singleChunk()
                    prevWasOperand = true
                }
                '+', '-' -> {
                    if (atTopLevel() && prevWasOperand) {
                        candidates.add(BreakCandidate(i + 1, needsEmptyGroup = true))
                    }
                    prevWasOperand = false
                }
                '=', '<', '>' -> {
                    if (atTopLevel() && prevWasOperand) {
                        // Keep compound ASCII relations like <=, >=, == intact
                        val nextCh = if (i + 1 < n) trimmed[i + 1] else '\u0000'
                        if (nextCh != '=' && nextCh != '<' && nextCh != '>') {
                            candidates.add(BreakCandidate(i + 1, needsEmptyGroup = true))
                        }
                    }
                    prevWasOperand = false
                }
                ',', ';' -> {
                    if (atTopLevel() && prevWasOperand) {
                        candidates.add(BreakCandidate(i + 1, needsEmptyGroup = false))
                    }
                    prevWasOperand = false
                }
                ':' -> {
                    // Keep ':=' together so the break lands after '='
                    val nextCh = if (i + 1 < n) trimmed[i + 1] else '\u0000'
                    prevWasOperand = (nextCh == '=')
                }
                else -> {
                    prevWasOperand = true
                }
            }
            i++
        }

        if (!atTopLevel() || candidates.isEmpty()) {
            return singleChunk()
        }

        val chunks = ArrayList<InlineMathChunk>()
        var chunkStart = 0
        for (cand in candidates) {
            if (cand.endIdx <= chunkStart) continue
            val rawSlice = trimmed.substring(chunkStart, cand.endIdx).trim()
            val remaining = trimmed.substring(cand.endIdx).trim()
            if (rawSlice.length >= minChunkLen && remaining.length >= minTailLen) {
                val renderLatex = if (cand.needsEmptyGroup) "$rawSlice {}" else rawSlice
                val fb = cleanMathExpression(rawSlice).let { if (it.isEmpty()) "" else "$it " }
                chunks.add(
                    InlineMathChunk(
                        renderLatex = renderLatex,
                        rawSlice = rawSlice,
                        fallbackText = fb,
                        isDisplay = false
                    )
                )
                chunkStart = cand.endIdx
            }
        }
        if (chunks.isEmpty()) {
            return singleChunk()
        }
        val tail = trimmed.substring(chunkStart).trim()
        if (tail.isNotEmpty()) {
            chunks.add(
                InlineMathChunk(
                    renderLatex = tail,
                    rawSlice = tail,
                    fallbackText = cleanMathExpression(tail),
                    isDisplay = false
                )
            )
        }
        return if (chunks.size <= 1) singleChunk() else chunks
    }

    fun inlineKaTeXChunks(latex: String, isDisplay: Boolean): List<InlineMathChunk> {
        val trimmed = latex.trim()
        if (trimmed.isEmpty()) return emptyList()
        if (isDisplay) {
            return listOf(
                InlineMathChunk(
                    renderLatex = trimmed,
                    rawSlice = trimmed,
                    fallbackText = cleanMathExpression(trimmed.replace("\\\\", "\n")),
                    isDisplay = true
                )
            )
        }
        return splitBreakableInlineLatex(trimmed)
    }

    fun complexInlineFormulas(text: String): List<Pair<String, Boolean>> {
        if (!text.contains('$') && !text.contains("\\(") && !text.contains("\\[")) return emptyList()
        val segments = splitInlineMathPreservingCodeSpans(text)
        val seen = HashSet<String>()
        val result = ArrayList<Pair<String, Boolean>>()
        for (seg in segments) {
            if (seg is InlineMathSegment.Math) {
                val trimmed = seg.latex.trim()
                if (trimmed.isEmpty()) continue
                if (seg.isDisplay || shouldRenderInlineKaTeX(trimmed)) {
                    for (chunk in inlineKaTeXChunks(trimmed, seg.isDisplay)) {
                        val key = "${if (chunk.isDisplay) "D" else "I"}:${chunk.renderLatex}"
                        if (seen.add(key)) {
                            result.add(chunk.renderLatex to chunk.isDisplay)
                        }
                    }
                }
            }
        }
        return result
    }

    fun processBareLatex(text: String): String {
        if (!text.contains('\\')) return text
        var out = unwrapTextAndFontCommands(text)
        out = replaceMathFontCommands(out, isMathMode = false)
        if (out.contains('\\')) {
            out = unwrapTextAndFontCommands(out)
        }
        out = replaceUnderOverBraces(out)
        out = replaceExtensibleArrows(out)
        out = replaceStructuralMathCommands(out)
        out = cleanSizingAndDelimiters(out, isMathMode = false)
        out = replaceSymbolsSinglePass(out)
        if (out.contains('\\')) {
            out = replaceMathFontCommands(out, isMathMode = false)
        }
        out = replaceBareOperatorLimits(out)
        return out
    }

    fun splitInlineMathPreservingCodeSpans(text: String): List<InlineMathSegment> {
        if (!text.contains('$') && !text.contains("\\(") && !text.contains("\\[")) {
            return if (text.isEmpty()) emptyList() else listOf(InlineMathSegment.Text(text))
        }
        val n = text.length
        val segments = ArrayList<InlineMathSegment>()
        val buffer = StringBuilder()
        var i = 0

        fun flushBuffer() {
            if (buffer.isNotEmpty()) {
                segments.add(InlineMathSegment.Text(buffer.toString()))
                buffer.setLength(0)
            }
        }

        fun isEscaped(idx: Int): Boolean {
            var count = 0
            var k = idx - 1
            while (k >= 0 && text[k] == '\\') {
                count++
                k--
            }
            return (count % 2) == 1
        }

        fun isLikelyCurrencyOrShellVar(inner: String, afterCloseIdx: Int): Boolean {
            val nextChar = if (afterCloseIdx < n) text[afterCloseIdx] else null
            if (nextChar != null && nextChar in '0'..'9') return true
            if (inner.isNotEmpty() && inner[0] in '0'..'9') {
                val hasSpace = inner.contains(' ') || inner.contains('\t')
                val hasMathSignal = inner.any { ch ->
                    ch == '\\' || ch == '^' || ch == '_' || ch == '{' || ch == '}' ||
                        ch == '=' || ch == '<' || ch == '>' || ch == '+' || ch == '-' ||
                        ch == '*' || ch == '/' || ch == '×' || ch == '÷' || ch == '±'
                }
                if (hasSpace && !hasMathSignal) return true
            }
            if (nextChar == '{' || nextChar == '_') return true
            val hasLatexCommand = inner.contains('\\')
            if (nextChar != null && ((nextChar in 'a'..'z') || (nextChar in 'A'..'Z'))) {
                var k = afterCloseIdx
                while (k < n) {
                    val c = text[k]
                    if ((c in 'a'..'z') || (c in 'A'..'Z') || (c in '0'..'9') || c == '_') {
                        k++
                    } else {
                        break
                    }
                }
                val lowerToken = text.substring(afterCloseIdx, k).lowercase()
                val isEnglishMathSuffix = lowerToken == "s" || lowerToken == "th" || lowerToken == "st" || lowerToken == "nd" || lowerToken == "rd"
                if (!hasLatexCommand && !isEnglishMathSuffix) return true
            }
            if (!hasLatexCommand) {
                val last = inner.lastOrNull()
                if (last == '/' || last == ':' || last == '=' || last == '"' || last == '\'') return true
                // ${VAR}/... parameter expansion form
                if (inner.startsWith("{")) {
                    val closeBrace = inner.indexOf('}')
                    if (closeBrace > 1 && closeBrace + 1 < inner.length) {
                        val first = inner[1]
                        if ((first in 'a'..'z') || (first in 'A'..'Z') || first == '_') return true
                    }
                }
                // Leading uppercase env var (e.g. $HOME/bin or $HOME与$PATH) without math operators
                var envEnd = 0
                while (envEnd < inner.length) {
                    val c = inner[envEnd]
                    val valid = if (envEnd == 0) {
                        (c in 'A'..'Z') || c == '_'
                    } else {
                        (c in 'A'..'Z') || (c in '0'..'9') || c == '_'
                    }
                    if (!valid) break
                    envEnd++
                }
                if (envEnd >= 2 && envEnd < inner.length) {
                    val sep = inner[envEnd]
                    val isEnvSep = sep.isWhitespace() || sep == '/' || sep == ':' || sep == ',' || sep == ';' || sep == '=' || sep == '"' || sep == '\'' || sep.code > 127
                    val hasMathOp = inner.any { it == '^' || it == '<' || it == '>' || it == '+' || it == '×' || it == '÷' || it == '±' }
                    if (isEnvSep && !hasMathOp) return true
                }
            }
            return false
        }

        while (i < n) {
            val ch = text[i]

            if (ch == '`') {
                var tickCount = 0
                while (i + tickCount < n && text[i + tickCount] == '`') tickCount++
                var closeIdx = -1
                var j = i + tickCount
                while (j < n) {
                    if (text[j] == '`') {
                        var run = 0
                        while (j + run < n && text[j + run] == '`') run++
                        if (run == tickCount) {
                            closeIdx = j + run
                            break
                        }
                        j += run
                    } else {
                        j++
                    }
                }
                if (closeIdx != -1) {
                    buffer.append(text, i, closeIdx)
                    i = closeIdx
                    continue
                }
                buffer.append(text, i, i + tickCount)
                i += tickCount
                continue
            }

            if (ch == '\\' && i + 1 < n && text[i + 1] == '$') {
                buffer.append("\\$")
                i += 2
                continue
            }

            if (ch == '\\' && i + 1 < n && text[i + 1] == '(' && !isEscaped(i)) {
                var closeIdx = -1
                var j = i + 2
                while (j < n - 1) {
                    if (text[j] == '\\' && text[j + 1] == ')' && !isEscaped(j)) {
                        closeIdx = j
                        break
                    }
                    j++
                }
                if (closeIdx > i + 2) {
                    val inner = text.substring(i + 2, closeIdx)
                    if (inner.trim().isNotEmpty()) {
                        flushBuffer()
                        segments.add(InlineMathSegment.Math(inner, isDisplay = false))
                        i = closeIdx + 2
                        continue
                    }
                }
            }

            if (ch == '\\' && i + 1 < n && text[i + 1] == '[' && !isEscaped(i)) {
                var closeIdx = -1
                var j = i + 2
                while (j < n - 1) {
                    if (text[j] == '\\' && text[j + 1] == ']' && !isEscaped(j)) {
                        closeIdx = j
                        break
                    }
                    j++
                }
                if (closeIdx > i + 2) {
                    val inner = text.substring(i + 2, closeIdx)
                    if (inner.trim().isNotEmpty()) {
                        flushBuffer()
                        segments.add(InlineMathSegment.Math(inner, isDisplay = true))
                        i = closeIdx + 2
                        continue
                    }
                }
            }

            if (ch == '$' && i + 1 < n && text[i + 1] == '$' && !isEscaped(i)) {
                var closeIdx = -1
                var j = i + 2
                while (j < n - 1) {
                    if (text[j] == '$' && text[j + 1] == '$' && !isEscaped(j)) {
                        closeIdx = j
                        break
                    }
                    j++
                }
                if (closeIdx > i + 2) {
                    val inner = text.substring(i + 2, closeIdx)
                    if (inner.trim().isNotEmpty()) {
                        flushBuffer()
                        segments.add(InlineMathSegment.Math(inner, isDisplay = true))
                        i = closeIdx + 2
                        continue
                    }
                }
            }

            if (ch == '$' && !isEscaped(i) && (i + 1 < n && text[i + 1] != '$')) {
                val prevIsAlphaNum = i > 0 && text[i - 1].let { (it in 'a'..'z') || (it in 'A'..'Z') || (it in '0'..'9') }
                val next = text[i + 1]
                if (!prevIsAlphaNum && !next.isWhitespace()) {
                    var closeIdx = -1
                    var j = i + 1
                    while (j < n) {
                        if (text[j] == '\n') break
                        if (text[j] == '$' && !isEscaped(j)) {
                            if (j + 1 < n && text[j + 1] == '$') break
                            if (j > i + 1 && !text[j - 1].isWhitespace()) {
                                val candidate = text.substring(i + 1, j)
                                if (!isLikelyCurrencyOrShellVar(candidate, j + 1)) {
                                    closeIdx = j
                                }
                            }
                            break
                        }
                        j++
                    }
                    if (closeIdx > i + 1) {
                        val inner = text.substring(i + 1, closeIdx)
                        if (inner.trim().isNotEmpty()) {
                            flushBuffer()
                            segments.add(InlineMathSegment.Math(inner, isDisplay = false))
                            i = closeIdx + 1
                            continue
                        }
                    }
                }
            }

            buffer.append(ch)
            i++
        }
        flushBuffer()
        return segments
    }

    private fun replaceInlineMathSpans(text: String, transform: (String, Boolean) -> String): String {
        val segments = splitInlineMathPreservingCodeSpans(text)
        val sb = StringBuilder(text.length)
        for (seg in segments) {
            when (seg) {
                is InlineMathSegment.Text -> sb.append(seg.value)
                is InlineMathSegment.Math -> {
                    val normalized = if (seg.isDisplay) seg.latex.replace("\\\\", "\n") else seg.latex
                    sb.append(transform(normalized, seg.isDisplay))
                }
            }
        }
        return sb.toString()
    }

    private fun formatFractionPart(raw: String): String {
        val t = raw.trim()
        if (t.isEmpty()) return ""
        if (t.length <= 2) return t
        val needsParen = t.any { ch -> ch == '+' || ch == '-' || ch == '=' || ch == '/' || ch.isWhitespace() }
        if (!needsParen) return t
        if (t.startsWith("(") && t.endsWith(")")) {
            var depth = 0
            var wrapped = true
            for (idx in t.indices) {
                when (t[idx]) {
                    '(' -> depth++
                    ')' -> depth--
                }
                if (depth == 0 && idx < t.lastIndex) {
                    wrapped = false
                    break
                }
            }
            if (wrapped && depth == 0) return t
        }
        return "($t)"
    }
}
