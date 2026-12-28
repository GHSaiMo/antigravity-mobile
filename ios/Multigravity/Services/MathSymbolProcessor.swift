import Foundation

/// Comprehensive LaTeX math and mathematical symbol processor.
/// Converts LaTeX formulas, inline/block math, arrows, operators, Greek letters,
/// superscripts, subscripts, and structural commands into clean, native Unicode typography.
public enum MathSymbolProcessor: Sendable {
    
    // MARK: - Symbol Dictionaries
    
    /// Pre-sorted symbol mappings (longest key first to prevent prefix shadowing).
    /// Math alphabet commands (\mathcal, \mathscr, \mathbb, \mathbbm, \mathds, \mathfrak, \cal, \Bbb, \frak)
    /// are handled by `replaceMathFontCommands` so braced, brace-less, multi-char, lowercase, and nested forms
    /// stay consistent across inline/display/bare fallback paths.
    private static let symbolReplacements: [(pattern: String, replacement: String)] = [
        // Delimiters, Brackets & Norms
        (#"\\langle"#, "⟨"),
        (#"\\rangle"#, "⟩"),
        (#"\\lfloor"#, "⌊"),
        (#"\\rfloor"#, "⌋"),
        (#"\\lceil"#, "⌈"),
        (#"\\rceil"#, "⌉"),
        (#"\\ulcorner"#, "⌜"),
        (#"\\urcorner"#, "⌝"),
        (#"\\llcorner"#, "⌞"),
        (#"\\lrcorner"#, "⌟"),
        (#"\\lVert"#, "‖"),
        (#"\\rVert"#, "‖"),
        (#"\\Vert"#, "‖"),
        (#"\\lvert"#, "|"),
        (#"\\rvert"#, "|"),
        (#"\\vert"#, "|"),
        (#"\\mid\b"#, "∣"),
        (#"\\nmid"#, "∤"),
        (#"\\backslash"#, "\\"),
        
        // Long & squiggly arrows
        (#"\\longleftrightarrow"#, "⟷"),
        (#"\\Longleftrightarrow"#, "⟺"),
        (#"\\leftrightsquigarrow"#, "↭"),
        (#"\\rightsquigarrow"#, "⇝"),
        (#"\\twoheadrightarrow"#, "↠"),
        (#"\\twoheadleftarrow"#, "↞"),
        (#"\\longrightarrow"#, "⟶"),
        (#"\\longleftarrow"#, "⟵"),
        (#"\\Longrightarrow"#, "⟹"),
        (#"\\Longleftarrow"#, "⟸"),
        (#"\\rightarrowtail"#, "↣"),
        (#"\\leftarrowtail"#, "↢"),
        (#"\\circlearrowleft"#, "↺"),
        (#"\\circlearrowright"#, "↻"),
        (#"\\curvearrowleft"#, "↶"),
        (#"\\curvearrowright"#, "↷"),
        (#"\\longmapsto"#, "⟼"),
        (#"\\mapsfrom"#, "↤"),
        (#"\\leadsto"#, "↝"),
        
        // Harpoons & standard arrows
        (#"\\rightleftharpoons"#, "⇌"),
        (#"\\rightharpoonup"#, "⇀"),
        (#"\\rightharpoondown"#, "⇁"),
        (#"\\leftharpoonup"#, "↼"),
        (#"\\leftharpoondown"#, "↽"),
        (#"\\hookrightarrow"#, "↪"),
        (#"\\hookleftarrow"#, "↩"),
        (#"\\leftrightarrow"#, "↔"),
        (#"\\Leftrightarrow"#, "⇔"),
        (#"\\rightarrow"#, "→"),
        (#"\\leftarrow"#, "←"),
        (#"\\Rightarrow"#, "⇒"),
        (#"\\Leftarrow"#, "⇐"),
        (#"\\updownarrow"#, "↕"),
        (#"\\Updownarrow"#, "⇕"),
        (#"\\uparrow"#, "↑"),
        (#"\\downarrow"#, "↓"),
        (#"\\Uparrow"#, "⇑"),
        (#"\\Downarrow"#, "⇓"),
        (#"\\nearrow"#, "↗"),
        (#"\\searrow"#, "↘"),
        (#"\\swarrow"#, "↙"),
        (#"\\nwarrow"#, "↖"),
        (#"\\mapsto"#, "↦"),
        (#"\\implies"#, "⇒"),
        (#"\\impliedby"#, "⇐"),
        (#"\\iff"#, "⇔"),
        (#"\\to\b"#, "→"),
        (#"\\gets\b"#, "←"),
        
        // Comparisons & Relations
        (#"\\fallingdotseq"#, "≒"),
        (#"\\risingdotseq"#, "≓"),
        (#"\\lessapprox"#, "⪅"),
        (#"\\gtrapprox"#, "⪆"),
        (#"\\sqsubseteq"#, "⊑"),
        (#"\\sqsupseteq"#, "⊒"),
        (#"\\sqsubset"#, "⊏"),
        (#"\\sqsupset"#, "⊐"),
        (#"\\triangleq"#, "≜"),
        (#"\\coloneqq"#, "≔"),
        (#"\\eqqcolon"#, "≕"),
        (#"\\coloneq"#, "≔"),
        (#"\\eqcolon"#, "≕"),
        (#"\\defeq"#, "≔"),
        (#"\\leqslant"#, "≤"),
        (#"\\geqslant"#, "≥"),
        (#"\\subseteq"#, "⊆"),
        (#"\\supseteq"#, "⊇"),
        (#"\\subsetneq"#, "⊊"),
        (#"\\supsetneq"#, "⊋"),
        (#"\\nsubseteq"#, "⊈"),
        (#"\\nsupseteq"#, "⊉"),
        (#"\\nsubset"#, "⊄"),
        (#"\\parallel"#, "∥"),
        (#"\\nparallel"#, "∦"),
        (#"\\lesssim"#, "≲"),
        (#"\\gtrsim"#, "≳"),
        (#"\\napprox"#, "≉"),
        (#"\\nequiv"#, "≢"),
        (#"\\circeq"#, "≗"),
        (#"\\preceq"#, "⪯"),
        (#"\\succeq"#, "⪰"),
        (#"\\approx"#, "≈"),
        (#"\\simeq"#, "≃"),
        (#"\\ncong"#, "≇"),
        (#"\\cong"#, "≅"),
        (#"\\equiv"#, "≡"),
        (#"\\propto"#, "∝"),
        (#"\\asymp"#, "≍"),
        (#"\\doteq"#, "≐"),
        (#"\\bowtie"#, "⋈"),
        (#"\\ltimes"#, "⋉"),
        (#"\\rtimes"#, "⋊"),
        (#"\\prec"#, "≺"),
        (#"\\succ"#, "≻"),
        (#"\\nsim"#, "≁"),
        (#"\\sim\b"#, "∼"),
        (#"\\perp"#, "⊥"),
        (#"\\ll\b"#, "≪"),
        (#"\\gg\b"#, "≫"),
        (#"\\leq"#, "≤"),
        (#"\\geq"#, "≥"),
        (#"\\neq"#, "≠"),
        (#"\\le\b"#, "≤"),
        (#"\\ge\b"#, "≥"),
        (#"\\ne\b"#, "≠"),
        
        // Set & Logic
        (#"\\smallsetminus"#, "∖"),
        (#"\\complement"#, "∁"),
        (#"\\varnothing"#, "∅"),
        (#"\\emptyset"#, "∅"),
        (#"\\empty\b"#, "∅"),
        (#"\\setminus"#, "∖"),
        (#"\\therefore"#, "∴"),
        (#"\\because"#, "∵"),
        (#"\\notin"#, "∉"),
        (#"\\subset"#, "⊂"),
        (#"\\supset"#, "⊃"),
        (#"\\forall"#, "∀"),
        (#"\\exists"#, "∃"),
        (#"\\nexists"#, "∄"),
        (#"\\lnot"#, "¬"),
        (#"\\land"#, "∧"),
        (#"\\wedge"#, "∧"),
        (#"\\lor"#, "∨"),
        (#"\\vee\b"#, "∨"),
        (#"\\top\b"#, "⊤"),
        (#"\\bot\b"#, "⊥"),
        (#"\\vdash"#, "⊢"),
        (#"\\dashv"#, "⊣"),
        (#"\\vDash"#, "⊨"),
        (#"\\Vdash"#, "⊩"),
        (#"\\models"#, "⊨"),
        (#"\\bigcup"#, "⋃"),
        (#"\\bigcap"#, "⋂"),
        (#"\\bigsqcup"#, "⨆"),
        (#"\\biguplus"#, "⨄"),
        (#"\\bigvee"#, "⋁"),
        (#"\\bigwedge"#, "⋀"),
        (#"\\sqcup"#, "⊔"),
        (#"\\sqcap"#, "⊓"),
        (#"\\uplus"#, "⊎"),
        (#"\\cup\b"#, "∪"),
        (#"\\cap\b"#, "∩"),
        (#"\\in\b"#, "∈"),
        (#"\\ni\b"#, "∋"),
        (#"\\owns"#, "∋"),
        (#"\\neg\b"#, "¬"),
        
        // Arithmetic & Operators
        (#"\\bigoplus"#, "⨁"),
        (#"\\bigotimes"#, "⨂"),
        (#"\\bigodot"#, "⨀"),
        (#"\\boxtimes"#, "⊠"),
        (#"\\boxplus"#, "⊞"),
        (#"\\boxminus"#, "⊟"),
        (#"\\boxdot"#, "⊡"),
        (#"\\times"#, "×"),
        (#"\\div\b"#, "÷"),
        (#"\\pm\b"#, "±"),
        (#"\\mp\b"#, "∓"),
        (#"\\cdot"#, "·"),
        (#"\\cdots"#, "⋯"),
        (#"\\ldots"#, "…"),
        (#"\\dotsc"#, "…"),
        (#"\\dotsb"#, "⋯"),
        (#"\\dotsm"#, "⋯"),
        (#"\\dotsi"#, "⋯"),
        (#"\\dots\b"#, "…"),
        (#"\\ddots"#, "⋱"),
        (#"\\vdots"#, "⋮"),
        (#"\\bullet"#, "•"),
        (#"\\circ\b"#, "∘"),
        (#"\\star"#, "⋆"),
        (#"\\ast\b"#, "∗"),
        (#"\\oplus"#, "⊕"),
        (#"\\ominus"#, "⊖"),
        (#"\\otimes"#, "⊗"),
        (#"\\oslash"#, "⊘"),
        (#"\\odot"#, "⊙"),
        (#"\\dagger"#, "†"),
        (#"\\ddagger"#, "‡"),
        (#"\\wr\b"#, "≀"),
        (#"\\colon"#, ":"),
        (#"\\prime"#, "′"),
        (#"\\checkmark"#, "✓"),
        
        // Calculus, Analysis & Geometry
        (#"\\oiiint"#, "∰"),
        (#"\\oiint"#, "∯"),
        (#"\\iiint"#, "∭"),
        (#"\\iint"#, "∬"),
        (#"\\oint"#, "∮"),
        (#"\\int\b"#, "∫"),
        (#"\\sum\b"#, "∑"),
        (#"\\prod\b"#, "∏"),
        (#"\\coprod"#, "∐"),
        (#"\\partial"#, "∂"),
        (#"\\nabla"#, "∇"),
        (#"\\infty"#, "∞"),
        (#"\\surd"#, "√"),
        (#"\\sqrt"#, "√"),
        (#"\\angle"#, "∠"),
        (#"\\measuredangle"#, "∡"),
        (#"\\sphericalangle"#, "∢"),
        (#"\\blacktriangledown"#, "▼"),
        (#"\\bigtriangledown"#, "▽"),
        (#"\\blacktriangle"#, "▲"),
        (#"\\bigtriangleup"#, "△"),
        (#"\\triangleleft"#, "◁"),
        (#"\\triangleright"#, "▷"),
        (#"\\triangle"#, "△"),
        (#"\\blacksquare"#, "■"),
        (#"\\diamond"#, "◇"),
        (#"\\Diamond"#, "◇"),
        (#"\\lozenge"#, "◊"),
        (#"\\square"#, "□"),
        (#"\\Box\b"#, "□"),
        (#"\\degree"#, "°"),
        (#"\\hbar"#, "ℏ"),
        (#"\\ell\b"#, "ℓ"),
        (#"\\aleph"#, "ℵ"),
        (#"\\beth"#, "ℶ"),
        (#"\\gimel"#, "ℷ"),
        (#"\\daleth"#, "ℸ"),
        (#"\\wp\b"#, "℘"),
        (#"\\Re\b"#, "ℜ"),
        (#"\\Im\b"#, "ℑ"),
        (#"\\mho"#, "℧"),
        
        // Standard Math Functions
        (#"\\limsup"#, "lim sup"),
        (#"\\liminf"#, "lim inf"),
        (#"\\argmax"#, "arg max"),
        (#"\\argmin"#, "arg min"),
        (#"\\arcsin"#, "arcsin"),
        (#"\\arccos"#, "arccos"),
        (#"\\arctan"#, "arctan"),
        (#"\\sinh"#, "sinh"),
        (#"\\cosh"#, "cosh"),
        (#"\\tanh"#, "tanh"),
        (#"\\coth"#, "coth"),
        (#"\\lim\b"#, "lim"),
        (#"\\sup\b"#, "sup"),
        (#"\\inf\b"#, "inf"),
        (#"\\max\b"#, "max"),
        (#"\\min\b"#, "min"),
        (#"\\arg\b"#, "arg"),
        (#"\\det\b"#, "det"),
        (#"\\dim\b"#, "dim"),
        (#"\\ker\b"#, "ker"),
        (#"\\hom\b"#, "hom"),
        (#"\\deg\b"#, "deg"),
        (#"\\gcd\b"#, "gcd"),
        (#"\\lcm\b"#, "lcm"),
        (#"\\exp\b"#, "exp"),
        (#"\\log\b"#, "log"),
        (#"\\ln\b"#, "ln"),
        (#"\\lg\b"#, "lg"),
        (#"\\sin\b"#, "sin"),
        (#"\\cos\b"#, "cos"),
        (#"\\tan\b"#, "tan"),
        (#"\\cot\b"#, "cot"),
        (#"\\sec\b"#, "sec"),
        (#"\\csc\b"#, "csc"),
        (#"\\Pr\b"#, "Pr"),
        (#"\\bmod"#, "mod"),
        
        // Layout / Spacing / Style No-ops
        (#"\\displaystyle"#, ""),
        (#"\\scriptscriptstyle"#, ""),
        (#"\\scriptstyle"#, ""),
        (#"\\textstyle"#, ""),
        (#"\\nolimits"#, ""),
        (#"\\limits"#, ""),
        (#"\\noindent"#, ""),
        (#"\\qquad"#, "  "),
        (#"\\quad"#, " "),
        (#"\\enspace"#, " "),
        (#"\\thinspace"#, " "),
        
        // Greek Uppercase
        (#"\\Gamma"#, "Γ"),
        (#"\\Delta"#, "Δ"),
        (#"\\Theta"#, "Θ"),
        (#"\\Lambda"#, "Λ"),
        (#"\\Xi"#, "Ξ"),
        (#"\\Pi"#, "Π"),
        (#"\\Sigma"#, "Σ"),
        (#"\\Upsilon"#, "Υ"),
        (#"\\Phi"#, "Φ"),
        (#"\\Psi"#, "Ψ"),
        (#"\\Omega"#, "Ω"),
        
        // Greek Lowercase
        (#"\\varepsilon"#, "ε"),
        (#"\\vartheta"#, "ϑ"),
        (#"\\varrho"#, "ϱ"),
        (#"\\varsigma"#, "ς"),
        (#"\\varphi"#, "φ"),
        (#"\\varpi"#, "ϖ"),
        (#"\\alpha"#, "α"),
        (#"\\beta"#, "β"),
        (#"\\gamma"#, "γ"),
        (#"\\delta"#, "δ"),
        (#"\\epsilon"#, "ϵ"),
        (#"\\zeta"#, "ζ"),
        (#"\\eta"#, "η"),
        (#"\\theta"#, "θ"),
        (#"\\iota"#, "ι"),
        (#"\\kappa"#, "κ"),
        (#"\\lambda"#, "λ"),
        (#"\\mu"#, "μ"),
        (#"\\nu"#, "ν"),
        (#"\\xi"#, "ξ"),
        (#"\\omicron"#, "ο"),
        (#"\\pi"#, "π"),
        (#"\\rho"#, "ρ"),
        (#"\\sigma"#, "σ"),
        (#"\\tau"#, "τ"),
        (#"\\upsilon"#, "υ"),
        (#"\\phi"#, "ϕ"),
        (#"\\chi"#, "χ"),
        (#"\\psi"#, "ψ"),
        (#"\\omega"#, "ω")
    ]
    
    // MARK: - Superscripts and Subscripts Maps
    
    private static let superscriptDict: [Character: Character] = [
        "0": "⁰", "1": "¹", "2": "²", "3": "³", "4": "⁴",
        "5": "⁵", "6": "⁶", "7": "⁷", "8": "⁸", "9": "⁹",
        "+": "⁺", "-": "⁻", "=": "⁼", "(": "⁽", ")": "⁾",
        "n": "ⁿ", "i": "ⁱ", "j": "ʲ", "a": "ᵃ", "b": "ᵇ",
        "c": "ᶜ", "d": "ᵈ", "e": "ᵉ", "f": "ᶠ", "g": "ᵍ",
        "h": "ʰ", "k": "ᵏ", "l": "ˡ", "m": "ᵐ", "o": "ᵒ",
        "p": "ᵖ", "r": "ʳ", "s": "ˢ", "t": "ᵗ", "u": "ᵘ",
        "v": "ᵛ", "w": "ʷ", "x": "ˣ", "y": "ʸ", "z": "ᶻ",
        "A": "ᴬ", "B": "ᴮ", "D": "ᴰ", "E": "ᴱ", "G": "ᴳ",
        "H": "ᴴ", "I": "ᴵ", "J": "ᴶ", "K": "ᴷ", "L": "ᴸ",
        "M": "ᴹ", "N": "ᴺ", "O": "ᴼ", "P": "ᴾ", "R": "ᴿ",
        "T": "ᵀ", "U": "ᵁ", "V": "ⱽ", "W": "ᵂ",
        "⊤": "ᵀ", "∘": "°", "′": "′", "*": "*", "∗": "*"
    ]
    
    private static let subscriptDict: [Character: Character] = [
        "0": "₀", "1": "₁", "2": "₂", "3": "₃", "4": "₄",
        "5": "₅", "6": "₆", "7": "₇", "8": "₈", "9": "₉",
        "+": "₊", "-": "₋", "=": "₌", "(": "₍", ")": "₎",
        "a": "ₐ", "e": "ₑ", "h": "ₕ", "i": "ᵢ", "j": "ⱼ",
        "k": "ₖ", "l": "ₗ", "m": "ₘ", "n": "ₙ", "o": "ₒ",
        "p": "ₚ", "r": "ᵣ", "s": "ₛ", "t": "ₜ", "u": "ᵤ",
        "v": "ᵥ", "x": "ₓ",
        "β": "ᵦ", "γ": "ᵧ", "ρ": "ᵨ", "φ": "ᵩ", "χ": "ᵪ"
    ]
    
    // MARK: - Precompiled Regular Expressions & Cache
    
    private final class ProcessedMathCache: @unchecked Sendable {
        static let shared = ProcessedMathCache()
        private let lock = NSLock()
        private var cache: [Int: String] = [:]
        
        func get(_ hash: Int) -> String? {
            lock.lock()
            defer { lock.unlock() }
            return cache[hash]
        }
        
        func set(_ hash: Int, value: String) {
            lock.lock()
            defer { lock.unlock() }
            if cache.count > 500 {
                cache.removeAll(keepingCapacity: true)
            }
            cache[hash] = value
        }
    }
    
    /// Dictionary mapping LaTeX command names (without leading backslash) to Unicode replacements.
    /// Built once from symbolReplacements for O(1) lookup during single-pass scanning.
    private static let symbolLookup: [String: String] = {
        var dict: [String: String] = [:]
        for (pattern, replacement) in symbolReplacements {
            var cmd = pattern
            while cmd.hasPrefix("\\") {
                cmd = String(cmd.dropFirst())
            }
            if cmd.hasSuffix(#"\b"#) {
                cmd = String(cmd.dropLast(2))
            }
            cmd = cmd.replacingOccurrences(of: #"\\{"#, with: "{")
                     .replacingOccurrences(of: #"\{"#, with: "{")
                     .replacingOccurrences(of: #"\\}"#, with: "}")
                     .replacingOccurrences(of: #"\}"#, with: "}")
            dict[cmd] = replacement
        }
        return dict
    }()
    
    /// Commands that require word-boundary checks
    private static let wordBoundaryCommands: Set<String> = [
        "to", "gets", "le", "ge", "ne", "in", "ni", "empty", "sim",
        "mid", "ll", "gg", "cup", "cap", "neg", "top", "bot", "vee",
        "div", "pm", "mp", "ast", "wr", "int", "sum", "prod", "ell",
        "wp", "Re", "Im", "Box", "lim", "sup", "inf", "max", "min",
        "arg", "det", "dim", "ker", "hom", "deg", "gcd", "lcm", "exp",
        "log", "ln", "lg", "sin", "cos", "tan", "cot", "sec", "csc", "Pr"
    ]
    
    // MARK: - Math Alphabet Unicode Maps (\mathcal, \mathscr, \mathbb, \mathfrak, \cal, \Bbb, \frak)

    private enum MathFontStyle {
        case script
        case blackboard
        case fraktur
    }

    private static let calligraphicCharMap: [Character: String] = [
        "A": "𝒜", "B": "ℬ", "C": "𝒞", "D": "𝒟", "E": "ℰ", "F": "ℱ", "G": "𝒢", "H": "ℋ",
        "I": "ℐ", "J": "𝒥", "K": "𝒦", "L": "ℒ", "M": "ℳ", "N": "𝒩", "O": "𝒪", "P": "𝒫",
        "Q": "𝒬", "R": "ℛ", "S": "𝒮", "T": "𝒯", "U": "𝒰", "V": "𝒱", "W": "𝒲", "X": "𝒳",
        "Y": "𝒴", "Z": "𝒵",
        "a": "𝒶", "b": "𝒷", "c": "𝒸", "d": "𝒹", "e": "ℯ", "f": "𝒻", "g": "ℊ", "h": "𝒽",
        "i": "𝒾", "j": "𝒿", "k": "𝓀", "l": "𝓁", "m": "𝓂", "n": "𝓃", "o": "ℴ", "p": "𝓅",
        "q": "𝓆", "r": "𝓇", "s": "𝓈", "t": "𝓉", "u": "𝓊", "v": "𝓋", "w": "𝓌", "x": "𝓍",
        "y": "𝓎", "z": "𝓏"
    ]

    private static let blackboardCharMap: [Character: String] = [
        "A": "𝔸", "B": "𝔹", "C": "ℂ", "D": "𝔻", "E": "𝔼", "F": "𝔽", "G": "𝔾", "H": "ℍ",
        "I": "𝕀", "J": "𝕁", "K": "𝕂", "L": "𝕃", "M": "𝕄", "N": "ℕ", "O": "𝕆", "P": "ℙ",
        "Q": "ℚ", "R": "ℝ", "S": "𝕊", "T": "𝕋", "U": "𝕌", "V": "𝕍", "W": "𝕎", "X": "𝕏",
        "Y": "𝕐", "Z": "ℤ",
        "a": "𝕒", "b": "𝕓", "c": "𝕔", "d": "𝕕", "e": "𝕖", "f": "𝕗", "g": "𝕘", "h": "𝕙",
        "i": "𝕚", "j": "𝕛", "k": "𝕜", "l": "𝕝", "m": "𝕞", "n": "𝕟", "o": "𝕠", "p": "𝕡",
        "q": "𝕢", "r": "𝕣", "s": "𝕤", "t": "𝕥", "u": "𝕦", "v": "𝕧", "w": "𝕨", "x": "𝕩",
        "y": "𝕪", "z": "𝕫",
        "0": "𝟘", "1": "𝟙", "2": "𝟚", "3": "𝟛", "4": "𝟜", "5": "𝟝", "6": "𝟞", "7": "𝟟",
        "8": "𝟠", "9": "𝟡"
    ]

    private static let frakturCharMap: [Character: String] = [
        "A": "𝔄", "B": "𝔅", "C": "ℭ", "D": "𝔇", "E": "𝔈", "F": "𝔉", "G": "𝔊", "H": "ℌ",
        "I": "ℑ", "J": "𝔍", "K": "𝔎", "L": "𝔏", "M": "𝔐", "N": "𝔑", "O": "𝔒", "P": "𝔓",
        "Q": "𝔔", "R": "ℜ", "S": "𝔖", "T": "𝔗", "U": "𝔘", "V": "𝔙", "W": "𝔚", "X": "𝔛",
        "Y": "𝔜", "Z": "ℨ",
        "a": "𝔞", "b": "𝔟", "c": "𝔠", "d": "𝔡", "e": "𝔢", "f": "𝔣", "g": "𝔤", "h": "𝔥",
        "i": "𝔦", "j": "𝔧", "k": "𝔨", "l": "𝔩", "m": "𝔪", "n": "𝔫", "o": "𝔬", "p": "𝔭",
        "q": "𝔮", "r": "𝔯", "s": "𝔰", "t": "𝔱", "u": "𝔲", "v": "𝔳", "w": "𝔴", "x": "𝔵",
        "y": "𝔶", "z": "𝔷"
    ]

    private static func mathFontStyle(for cmdName: String) -> MathFontStyle? {
        switch cmdName {
        case "mathcal", "mathscr", "mathbfcal", "cal":
            return .script
        case "mathbb", "mathbbm", "mathbbmss", "mathbbmtt", "mathds", "Bbb":
            return .blackboard
        case "mathfrak", "frak":
            return .fraktur
        default:
            return nil
        }
    }

    private static func isGroupSwitchFontCommand(_ cmdName: String) -> Bool {
        cmdName == "cal" || cmdName == "Bbb" || cmdName == "frak"
    }

    private static func isAsciiLetter(_ ch: Character) -> Bool {
        ch.isASCII && ch.isLetter
    }

    private static func isAsciiAlphaNumBase(_ ch: Character) -> Bool {
        guard let first = ch.unicodeScalars.first, first.isASCII else { return false }
        let v = first.value
        return (v >= 0x41 && v <= 0x5A) || (v >= 0x61 && v <= 0x7A) || (v >= 0x30 && v <= 0x39)
    }

    private static func mapCharForMathFont(_ ch: Character, style: MathFontStyle) -> String {
        guard let firstScalar = ch.unicodeScalars.first, firstScalar.isASCII else {
            return String(ch)
        }
        let base = Character(firstScalar)
        let mapped: String?
        switch style {
        case .script: mapped = calligraphicCharMap[base]
        case .blackboard: mapped = blackboardCharMap[base]
        case .fraktur: mapped = frakturCharMap[base]
        }
        guard let mapped else { return String(ch) }
        if ch.unicodeScalars.count == 1 {
            return mapped
        }
        var out = mapped
        for scalar in ch.unicodeScalars.dropFirst() {
            out.unicodeScalars.append(scalar)
        }
        return out
    }

    private static func findMatchingCloseBrace(in chars: [Character], openIdx: Int) -> Int? {
        guard openIdx >= 0, openIdx < chars.count, chars[openIdx] == "{" else { return nil }
        var depth = 0
        var k = openIdx
        while k < chars.count {
            if chars[k] == "\\" && k + 1 < chars.count {
                k += 2
                continue
            }
            if chars[k] == "{" {
                depth += 1
            } else if chars[k] == "}" {
                depth -= 1
                if depth == 0 { return k }
            }
            k += 1
        }
        return nil
    }

    private static func styleMathFontText(_ inner: String, style: MathFontStyle) -> String {
        guard !inner.isEmpty else { return "" }
        let chars = Array(inner)
        let n = chars.count
        var out = ""
        out.reserveCapacity(inner.count * 2)
        var k = 0
        while k < n {
            let ch = chars[k]
            if ch == "\\" {
                if k + 1 < n && isAsciiLetter(chars[k + 1]) {
                    var end = k + 1
                    while end < n && isAsciiLetter(chars[end]) { end += 1 }
                    out.append(contentsOf: chars[k..<end])
                    k = end
                } else if k + 1 < n {
                    out.append(chars[k])
                    out.append(chars[k + 1])
                    k += 2
                } else {
                    out.append(ch)
                    k += 1
                }
                continue
            }
            if ch == "_" || ch == "^" {
                out.append(ch)
                k += 1
                while k < n && (chars[k] == " " || chars[k] == "\t") {
                    out.append(chars[k])
                    k += 1
                }
                if k < n && chars[k] == "{" {
                    if let closeIdx = findMatchingCloseBrace(in: chars, openIdx: k) {
                        out.append(contentsOf: chars[k...closeIdx])
                        k = closeIdx + 1
                        continue
                    }
                } else if k < n {
                    if chars[k] == "\\" && k + 1 < n && isAsciiLetter(chars[k + 1]) {
                        var end = k + 1
                        while end < n && isAsciiLetter(chars[end]) { end += 1 }
                        out.append(contentsOf: chars[k..<end])
                        k = end
                    } else {
                        out.append(chars[k])
                        k += 1
                    }
                    continue
                }
                continue
            }
            out.append(contentsOf: mapCharForMathFont(ch, style: style))
            k += 1
        }
        return out
    }

    /// Transforms math alphabet commands (`\mathcal`, `\mathscr`, `\mathbb`, `\mathbbm`, `\mathds`,
    /// `\mathfrak`, `\mathbfcal`, `\cal`, `\Bbb`, `\frak`) into Unicode mathematical glyphs,
    /// supporting braced (`\mathcal{L}`, `\mathcal {L}`), brace-less (`\mathcal L`), multi-char (`\mathcal{AB}`),
    /// lowercase (`\mathcal{a}`), nested braces (`\mathcal{L_{total}}`), and group-switch (`{\cal L}`) forms.
    private static func replaceMathFontCommands(_ input: String, isMathMode: Bool, depth: Int = 0) -> String {
        guard input.contains("\\"), depth < 8 else { return input }
        let chars = Array(input)
        let n = chars.count
        var out = ""
        out.reserveCapacity(input.count)
        var i = 0

        while i < n {
            // Group-switch form: {\cal L}, {\Bbb R}, {\frak g}
            if chars[i] == "{" {
                var p = i + 1
                while p < n && (chars[p] == " " || chars[p] == "\t") { p += 1 }
                if p < n && chars[p] == "\\" && p + 1 < n && isAsciiLetter(chars[p + 1]) {
                    var cmdEnd = p + 1
                    while cmdEnd < n && isAsciiLetter(chars[cmdEnd]) { cmdEnd += 1 }
                    let switchCmd = String(chars[(p + 1)..<cmdEnd])
                    if isGroupSwitchFontCommand(switchCmd),
                       let style = mathFontStyle(for: switchCmd),
                       (cmdEnd >= n || chars[cmdEnd] != "{"),
                       let closeIdx = findMatchingCloseBrace(in: chars, openIdx: i) {
                        var contentStart = cmdEnd
                        while contentStart < closeIdx && (chars[contentStart] == " " || chars[contentStart] == "\t") {
                            contentStart += 1
                        }
                        var contentEnd = closeIdx
                        while contentEnd > contentStart && (chars[contentEnd - 1] == " " || chars[contentEnd - 1] == "\t") {
                            contentEnd -= 1
                        }
                        let rawInner = contentStart < contentEnd ? String(chars[contentStart..<contentEnd]) : ""
                        let resolvedInner = rawInner.contains("\\")
                            ? replaceMathFontCommands(rawInner, isMathMode: isMathMode, depth: depth + 1)
                            : rawInner
                        let styled = styleMathFontText(resolvedInner, style: style)
                        if isMathMode && i > 0 && (chars[i - 1] == "_" || chars[i - 1] == "^") {
                            out.append("{")
                            out.append(contentsOf: styled)
                            out.append("}")
                        } else {
                            out.append(contentsOf: styled)
                        }
                        i = closeIdx + 1
                        continue
                    }
                }
                out.append(chars[i])
                i += 1
                continue
            }

            if chars[i] == "\\" && i + 1 < n {
                if !isAsciiLetter(chars[i + 1]) {
                    out.append(chars[i])
                    out.append(chars[i + 1])
                    i += 2
                    continue
                }
                var j = i + 1
                while j < n && isAsciiLetter(chars[j]) { j += 1 }
                let cmdName = String(chars[(i + 1)..<j])
                guard let style = mathFontStyle(for: cmdName) else {
                    out.append(contentsOf: chars[i..<j])
                    i = j
                    continue
                }

                var argStart = j
                while argStart < n && (chars[argStart] == " " || chars[argStart] == "\t") {
                    argStart += 1
                }
                guard argStart < n else {
                    out.append(contentsOf: chars[i..<j])
                    i = j
                    continue
                }

                if chars[argStart] == "{" {
                    if let closeIdx = findMatchingCloseBrace(in: chars, openIdx: argStart) {
                        var contentStart = argStart + 1
                        while contentStart < closeIdx && (chars[contentStart] == " " || chars[contentStart] == "\t") {
                            contentStart += 1
                        }
                        var contentEnd = closeIdx
                        while contentEnd > contentStart && (chars[contentEnd - 1] == " " || chars[contentEnd - 1] == "\t") {
                            contentEnd -= 1
                        }
                        let rawInner = contentStart < contentEnd ? String(chars[contentStart..<contentEnd]) : ""
                        let resolvedInner = rawInner.contains("\\")
                            ? replaceMathFontCommands(rawInner, isMathMode: isMathMode, depth: depth + 1)
                            : rawInner
                        let styled = styleMathFontText(resolvedInner, style: style)
                        if isMathMode && i > 0 && (chars[i - 1] == "_" || chars[i - 1] == "^") {
                            out.append("{")
                            out.append(contentsOf: styled)
                            out.append("}")
                        } else {
                            out.append(contentsOf: styled)
                        }
                        i = closeIdx + 1
                        continue
                    }
                    out.append(contentsOf: chars[i..<j])
                    i = j
                    continue
                }

                let argChar = chars[argStart]
                if argChar == "\\" || argChar == "}" || argChar == "\n" || argChar == "\r" {
                    out.append(contentsOf: chars[i..<j])
                    i = j
                    continue
                }

                if isAsciiAlphaNumBase(argChar) {
                    if !isMathMode {
                        let nextIsAsciiLetter = (argStart + 1 < n) && isAsciiLetter(chars[argStart + 1])
                        if nextIsAsciiLetter {
                            out.append(contentsOf: chars[i..<j])
                            i = j
                            continue
                        }
                    }
                    let styled = mapCharForMathFont(argChar, style: style)
                    if isMathMode && i > 0 && (chars[i - 1] == "_" || chars[i - 1] == "^") {
                        out.append("{")
                        out.append(contentsOf: styled)
                        out.append("}")
                    } else {
                        out.append(contentsOf: styled)
                    }
                    i = argStart + 1
                    continue
                }

                if isMathMode && !argChar.isWhitespace && argChar != "_" && argChar != "^" {
                    let styled = mapCharForMathFont(argChar, style: style)
                    if i > 0 && (chars[i - 1] == "_" || chars[i - 1] == "^") {
                        out.append("{")
                        out.append(contentsOf: styled)
                        out.append("}")
                    } else {
                        out.append(contentsOf: styled)
                    }
                    i = argStart + 1
                    continue
                }

                out.append(contentsOf: chars[i..<j])
                i = j
                continue
            }

            out.append(chars[i])
            i += 1
        }
        return out
    }

    /// Performs a single-pass scan replacing LaTeX \commands with Unicode symbols.
    private static func replaceSymbolsSinglePass(_ input: String) -> String {
        guard input.contains("\\") else { return input }
        
        var result = ""
        result.reserveCapacity(input.count)
        let chars = Array(input)
        var i = 0
        
        while i < chars.count {
            if chars[i] == "\\" && i + 1 < chars.count && chars[i + 1].isASCII && chars[i + 1].isLetter {
                var j = i + 1
                while j < chars.count && chars[j].isASCII && chars[j].isLetter { j += 1 }
                let cmdName = String(chars[(i + 1)..<j])
                
                var fullKey = cmdName
                if j < chars.count && chars[j] == "{" {
                    if let closeBrace = chars[(j+1)...].firstIndex(of: "}") {
                        let paramKey = cmdName + String(chars[j...closeBrace])
                        if symbolLookup[paramKey] != nil {
                            fullKey = paramKey
                            j = closeBrace + 1
                        }
                    }
                }
                
                if let replacement = symbolLookup[fullKey] {
                    if wordBoundaryCommands.contains(fullKey) && j < chars.count && chars[j].isASCII && chars[j].isLetter {
                        result.append(chars[i])
                        i += 1
                    } else {
                        // Consume single trailing space after parameterless LaTeX command if followed by word/symbol
                        result.append(contentsOf: replacement)
                        i = j
                    }
                } else {
                    result.append(chars[i])
                    i += 1
                }
            } else {
                result.append(chars[i])
                i += 1
            }
        }
        return result
    }
    
    private static let blockRegex = try? NSRegularExpression(pattern: #"```[a-zA-Z0-9_\-]*\n[\s\S]*?```"#)
    private static let inlineRegex = try? NSRegularExpression(pattern: #"`[^`\n]+`"#)
    private static let displayBlockRegex = try? NSRegularExpression(pattern: #"\$\$(.*?)\$\$|\\\[(.*?)\\\]"#, options: [.dotMatchesLineSeparators])
    private static let inlineMathRegex = try? NSRegularExpression(pattern: #"(?<!\\)\$(?!\s)([^$\n]+?)(?<!\s)(?<!\\)\$|\\\((.*?)\\\)"#)
    
    // Preserves grouping braces when \text{...} is directly attached to _ or ^ without outer braces (e.g., _\text{主语} -> _{主语})
    private static let subSupTextWrapperRegex = try? NSRegularExpression(
        pattern: #"([_^])\\(?:text|textbf|textit|textrm|textsf|texttt|textsc|mathrm|mathbf|mathit|mathsf|mathtt|operatorname\*?|pmb|boldsymbol|bm|bold|emph|mbox|hbox)\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}"#
    )
    private static let textWrapperRegex = try? NSRegularExpression(
        pattern: #"\\(?:text|textbf|textit|textrm|textsf|texttt|textsc|mathrm|mathbf|mathit|mathsf|mathtt|operatorname\*?|pmb|boldsymbol|bm|bold|emph|mbox|hbox|ce|pu)\{([^{}]*)\}"#
    )
    private static let colorWrapperRegex = try? NSRegularExpression(
        pattern: #"\\(?:textcolor|color)\{[^{}]*\}\{([^{}]*)\}|\\color\{[^{}]*\}"#
    )
    private static let cancelRegex = try? NSRegularExpression(
        pattern: #"\\(?:cancel|bcancel|xcancel|sout)\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}"#
    )
    private static let pmodRegex = try? NSRegularExpression(
        pattern: #"\\pmod\{([^{}]*)\}"#
    )
    private static let binomRegex = try? NSRegularExpression(
        pattern: #"\\(?:d|t)?binom\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}"#
    )
    private static let underbraceRegex = try? NSRegularExpression(
        pattern: #"\\underbrace\s*\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\s*(?:_\s*\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}|_\s*([a-zA-Z0-9])|\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\})?"#
    )
    private static let overbraceRegex = try? NSRegularExpression(
        pattern: #"\\overbrace\s*\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\s*(?:\^\s*\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}|\^\s*([a-zA-Z0-9])|\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\})?"#
    )
    private static let fracRegex = try? NSRegularExpression(
        pattern: #"\\(?:d|t|c)?frac\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}"#
    )
    private static let sqrtNRegex = try? NSRegularExpression(
        pattern: #"\\sqrt\[([^\]]*)\]\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}"#
    )
    private static let sqrtRegex = try? NSRegularExpression(
        pattern: #"\\sqrt\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}"#
    )
    private static let accentRegex = try? NSRegularExpression(
        pattern: #"\\(widehat|hat|widetilde|tilde|overline|bar|overrightarrow|vec|ddot|dot|underline)\{([^{}]*)\}"#
    )
    private static let sizingPrefixRegex = try? NSRegularExpression(
        pattern: #"\\(?:left|right|middle|bigl|bigr|Bigl|Bigr|biggl|biggr|Biggl|Biggr|big|Big|bigg|Bigg)\s*(?=[(\[\{|⟨⟩⌊⌋⌈⌉‖/\\])"#
    )
    private static let supGroupRegex = try? NSRegularExpression(pattern: #"\^\{([^{}]+)\}"#)
    private static let supSingleRegex = try? NSRegularExpression(pattern: #"\^([0-9a-zA-Z\+\-\*⊤∘′∗])"#)
    private static let subGroupRegex = try? NSRegularExpression(pattern: #"_\{([^{}]+)\}"#)
    private static let subSingleRegex = try? NSRegularExpression(pattern: #"_([0-9a-zA-Zβγρφχ])"#)
    private static let extensibleArrowRegex = try? NSRegularExpression(
        pattern: #"\\x(rightarrow|leftarrow|Rightarrow|Leftarrow|leftrightarrow|Leftrightarrow|mapsto)(?:\[([^\]]*)\])?\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}"#
    )
    private static let oversetRegex = try? NSRegularExpression(
        pattern: #"\\overset\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}"#
    )
    private static let undersetRegex = try? NSRegularExpression(
        pattern: #"\\underset\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}"#
    )
    private static let boxedRegex = try? NSRegularExpression(
        pattern: #"\\boxed\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}"#
    )
    private static let mathEnvRegex = try? NSRegularExpression(
        pattern: #"\\(?:begin|end)\{(?:aligned|align\*?|matrix|bmatrix|pmatrix|vmatrix|Vmatrix|Bmatrix|cases|split|gather\*?|multline\*?|array|equation\*?|subequations)\}(?:\{[^{}]*\})?"#
    )
    private static let mathTagRegex = try? NSRegularExpression(pattern: #"\\tag\*?\{([^{}]*)\}"#)
    private static let mathLabelRegex = try? NSRegularExpression(pattern: #"[ \t]*\\label\s*\{([^{}]*)\}"#)

    private static let subequationsEnvRegex = try? NSRegularExpression(pattern: #"\\(?:begin|end)\{subequations\}"#)
    private static let eqrefRegex = try? NSRegularExpression(pattern: #"\\eqref\{([^{}]*)\}"#)
    private static let mathbbAliasRegex = try? NSRegularExpression(pattern: #"\\(?:mathbbm(?:ss|tt)?|mathds)(?![A-Za-z])"#)
    private static let mathbfcalAliasRegex = try? NSRegularExpression(pattern: #"\\mathbfcal(?![A-Za-z])"#)

    /// Strips KaTeX-unsupported equation metadata and normalizes common AMS environments before passing LaTeX to KaTeX.
    public static func sanitizeForKaTeX(_ latex: String) -> String {
        var s = LaTeXDocumentConverter.stripSingleOuterMathDelimiter(latex, allowSingleDollar: false)
        guard !s.isEmpty else { return "" }
        if s.contains("\\label"), let regex = mathLabelRegex {
            s = regex.stringByReplacingMatches(in: s, range: NSRange(location: 0, length: (s as NSString).length), withTemplate: "")
        }
        if s.contains("subequations"), let regex = subequationsEnvRegex {
            s = regex.stringByReplacingMatches(in: s, range: NSRange(location: 0, length: (s as NSString).length), withTemplate: "")
        }
        if s.contains("multline") {
            s = s.replacingOccurrences(of: #"\begin{multline}"#, with: #"\begin{gather}"#)
                .replacingOccurrences(of: #"\end{multline}"#, with: #"\end{gather}"#)
                .replacingOccurrences(of: #"\begin{multline*}"#, with: #"\begin{gather*}"#)
                .replacingOccurrences(of: #"\end{multline*}"#, with: #"\end{gather*}"#)
        }
        if s.contains("flalign") {
            s = s.replacingOccurrences(of: #"\begin{flalign}"#, with: #"\begin{align}"#)
                .replacingOccurrences(of: #"\end{flalign}"#, with: #"\end{align}"#)
                .replacingOccurrences(of: #"\begin{flalign*}"#, with: #"\begin{align*}"#)
                .replacingOccurrences(of: #"\end{flalign*}"#, with: #"\end{align*}"#)
        }
        if s.contains("eqnarray") {
            s = s.replacingOccurrences(of: #"\begin{eqnarray*}"#, with: #"\begin{aligned}"#)
                .replacingOccurrences(of: #"\end{eqnarray*}"#, with: #"\end{aligned}"#)
                .replacingOccurrences(of: #"\begin{eqnarray}"#, with: #"\begin{aligned}"#)
                .replacingOccurrences(of: #"\end{eqnarray}"#, with: #"\end{aligned}"#)
        }
        if (s.contains(#"\mathbbm"#) || s.contains(#"\mathds"#)), let regex = mathbbAliasRegex {
            s = regex.stringByReplacingMatches(in: s, range: NSRange(location: 0, length: (s as NSString).length), withTemplate: #"\\mathbb"#)
        }
        if s.contains(#"\mathbfcal"#), let regex = mathbfcalAliasRegex {
            s = regex.stringByReplacingMatches(in: s, range: NSRange(location: 0, length: (s as NSString).length), withTemplate: #"\\mathcal"#)
        }
        if s.contains(#"\eqref"#), let regex = eqrefRegex {
            s = regex.stringByReplacingMatches(in: s, range: NSRange(location: 0, length: (s as NSString).length), withTemplate: #"(\\text{$1})"#)
        }
        return s.trimmingCharacters(in: .whitespacesAndNewlines)
    }
    private static let negatedOpRegex = try? NSRegularExpression(
        pattern: #"\\not\s*(\\(?:in|equiv|sim|approx|cong|subset|subseteq|supset|supseteq|parallel|mid)\b|=)"#
    )
    private static let bareOperatorLimitsRegex = try? NSRegularExpression(
        pattern: #"(\b(?:lim sup|lim inf|arg max|arg min|lim|max|min|sup|inf)|[∑∏∐∫∬∭∮∯∰⋃⋂⨁⨂⨀⨆⨄⋁⋀])\s*(?:_\{([^{}]+)\}|_([0-9a-zA-Z]))?(?:\s*(?:\^\{([^{}]+)\}|\^([0-9a-zA-Z\+\-\*⊤∘′∗])))?"#
    )
    
    // MARK: - Main Processing Entry Point
    
    /// Processes Markdown text to replace all LaTeX math symbols with native Unicode characters,
    /// safely preserving fenced code blocks and inline code spans.
    public static func process(_ text: String) -> String {
        guard !text.isEmpty else { return text }
        guard text.contains("\\") || text.contains("$") else { return text }
        
        let hash = text.hashValue
        if let cached = ProcessedMathCache.shared.get(hash) {
            return cached
        }
        
        var protectedText = text
        
        // 1. Protect fenced code blocks ```...```
        var codeBlocks: [String] = []
        if let blockRegex = Self.blockRegex {
            let nsText = protectedText as NSString
            let matches = blockRegex.matches(in: protectedText, range: NSRange(location: 0, length: nsText.length))
            for match in matches.reversed() {
                let block = nsText.substring(with: match.range)
                let token = "XXAGYBLOCKTOKEN\(codeBlocks.count)XX"
                codeBlocks.append(block)
                protectedText = (protectedText as NSString).replacingCharacters(in: match.range, with: token)
            }
        }
        
        // 2. Protect inline code spans `code`
        var inlineCodeSpans: [String] = []
        if let inlineRegex = Self.inlineRegex {
            let nsText = protectedText as NSString
            let matches = inlineRegex.matches(in: protectedText, range: NSRange(location: 0, length: nsText.length))
            for match in matches.reversed() {
                let codeSpan = nsText.substring(with: match.range)
                let token = "XXAGYINLINETOKEN\(inlineCodeSpans.count)XX"
                inlineCodeSpans.append(codeSpan)
                protectedText = (protectedText as NSString).replacingCharacters(in: match.range, with: token)
            }
        }
        
        // 3. Process inline & display math spans with currency-safe single-pass scanner
        protectedText = replaceInlineMathSpans(in: protectedText) { inner, _ in
            cleanMathExpression(inner)
        }
        
        // 5. Transform standalone LaTeX constructs & symbol commands in bare prose
        // CRITICAL: Never run bare _ or ^ subscript/superscript replacements on prose outside math blocks!
        if protectedText.contains("\\") {
            protectedText = processBareLatex(protectedText)
        }
        
        // 6. Restore inline code spans
        for (idx, span) in inlineCodeSpans.enumerated() {
            let token = "XXAGYINLINETOKEN\(idx)XX"
            protectedText = protectedText.replacingOccurrences(of: token, with: span)
        }
        
        // 7. Restore fenced code blocks
        for (idx, block) in codeBlocks.enumerated() {
            let token = "XXAGYBLOCKTOKEN\(idx)XX"
            protectedText = protectedText.replacingOccurrences(of: token, with: block)
        }
        
        ProcessedMathCache.shared.set(hash, value: protectedText)
        return protectedText
    }
    
    // MARK: - Shared Construct Processors
    
    /// Unwraps \text{...}, \mathrm{...}, \mathbf{...}, \textcolor{...}{...} iteratively while preserving _\text{...} braces.
    private static func unwrapTextAndFontCommands(_ input: String) -> String {
        guard input.contains("\\") else { return input }
        var str = input
        if let subSupTextWrapperRegex = Self.subSupTextWrapperRegex {
            str = subSupTextWrapperRegex.stringByReplacingMatches(
                in: str,
                range: NSRange(location: 0, length: (str as NSString).length),
                withTemplate: "$1{$2}"
            )
        }
        if let colorWrapperRegex = Self.colorWrapperRegex {
            str = colorWrapperRegex.stringByReplacingMatches(
                in: str,
                range: NSRange(location: 0, length: (str as NSString).length),
                withTemplate: "$1"
            )
        }
        if let textWrapperRegex = Self.textWrapperRegex {
            for _ in 0..<4 {
                let nsLen = (str as NSString).length
                let next = textWrapperRegex.stringByReplacingMatches(in: str, range: NSRange(location: 0, length: nsLen), withTemplate: "$1")
                if next == str { break }
                str = next
            }
        }
        return str
    }
    
    /// Converts \underbrace{A}_{B}, \underbrace{A}{B}, \underbrace{A}_B, \underbrace{A} and \overbrace equivalents into A〔B〕.
    public static func replaceUnderOverBraces(_ input: String) -> String {
        guard input.contains("brace") else { return input }
        var str = input
        
        func applyBraceRegex(_ regex: NSRegularExpression?) {
            guard let regex = regex else { return }
            for _ in 0..<4 {
                let nsStr = str as NSString
                let matches = regex.matches(in: str, range: NSRange(location: 0, length: nsStr.length))
                guard !matches.isEmpty else { break }
                for match in matches.reversed() {
                    let base = nsStr.substring(with: match.range(at: 1))
                        .trimmingCharacters(in: .whitespacesAndNewlines)
                        .replacingOccurrences(of: "[ \\t]+", with: " ", options: .regularExpression)
                    var note = ""
                    for groupIdx in [2, 3, 4] {
                        if match.numberOfRanges > groupIdx {
                            let r = match.range(at: groupIdx)
                            if r.location != NSNotFound {
                                note = nsStr.substring(with: r)
                                    .trimmingCharacters(in: .whitespacesAndNewlines)
                                    .replacingOccurrences(of: "[ \\t]+", with: " ", options: .regularExpression)
                                break
                            }
                        }
                    }
                    let replacement = note.isEmpty ? base : "\(base)〔\(note)〕"
                    str = (str as NSString).replacingCharacters(in: match.range, with: replacement)
                }
            }
        }
        
        applyBraceRegex(underbraceRegex)
        applyBraceRegex(overbraceRegex)
        return str
    }
    
    /// Converts subscript/superscript limits directly attached to math operators (lim, max, min, ∑, ∏, ∫, etc.) in bare prose.
    private static func replaceBareOperatorLimits(_ input: String) -> String {
        guard (input.contains("_") || input.contains("^")), let regex = bareOperatorLimitsRegex else { return input }
        let nsStr = input as NSString
        let matches = regex.matches(in: input, range: NSRange(location: 0, length: nsStr.length))
        guard !matches.isEmpty else { return input }
        var str = input
        for match in matches.reversed() {
            let subGroupRange = match.range(at: 2)
            let subSingleRange = match.range(at: 3)
            let supGroupRange = match.range(at: 4)
            let supSingleRange = match.range(at: 5)
            guard subGroupRange.location != NSNotFound || subSingleRange.location != NSNotFound || supGroupRange.location != NSNotFound || supSingleRange.location != NSNotFound else {
                continue
            }
            let op = nsStr.substring(with: match.range(at: 1))
            var subPart = ""
            if subGroupRange.location != NSNotFound {
                let inner = nsStr.substring(with: subGroupRange).trimmingCharacters(in: .whitespaces)
                let canMapAll = !inner.isEmpty && inner.allSatisfy { subscriptDict[$0] != nil || $0 == " " || $0 == "," }
                subPart = canMapAll ? String(inner.map { subscriptDict[$0] ?? $0 }) : "₍\(inner)₎"
            } else if subSingleRange.location != NSNotFound {
                let inner = nsStr.substring(with: subSingleRange)
                if let first = inner.first, let sub = subscriptDict[first] {
                    subPart = String(sub)
                } else {
                    subPart = "₍\(inner)₎"
                }
            }
            var supPart = ""
            if supGroupRange.location != NSNotFound {
                let inner = nsStr.substring(with: supGroupRange).trimmingCharacters(in: .whitespaces)
                let canMapAll = !inner.isEmpty && inner.allSatisfy { superscriptDict[$0] != nil || $0 == " " || $0 == "," }
                supPart = canMapAll ? String(inner.map { superscriptDict[$0] ?? $0 }) : "⁽\(inner)⁾"
            } else if supSingleRange.location != NSNotFound {
                let inner = nsStr.substring(with: supSingleRange)
                if let first = inner.first, let sup = superscriptDict[first] {
                    supPart = String(sup)
                } else {
                    supPart = "⁽\(inner)⁾"
                }
            }
            str = (str as NSString).replacingCharacters(in: match.range, with: "\(op)\(subPart)\(supPart)")
        }
        return str
    }
    
    /// Replaces \boxed, \overset, \underset, \binom, \frac, \sqrt, \cancel, \pmod, and math accents.
    private static func replaceStructuralMathCommands(_ input: String) -> String {
        guard input.contains("\\") else { return input }
        var str = input
        
        // Negated operators: \not\in -> ∉, \not= -> ≠, \not\equiv -> ≢, etc.
        if str.contains(#"\not"#), let negatedOpRegex = Self.negatedOpRegex {
            let nsStr = str as NSString
            let matches = negatedOpRegex.matches(in: str, range: NSRange(location: 0, length: nsStr.length))
            for match in matches.reversed() {
                let op = nsStr.substring(with: match.range(at: 1))
                let rep: String
                switch op {
                case #"\in"#: rep = "∉"
                case "=": rep = "≠"
                case #"\equiv"#: rep = "≢"
                case #"\sim"#: rep = "≁"
                case #"\approx"#: rep = "≉"
                case #"\cong"#: rep = "≇"
                case #"\subset"#: rep = "⊄"
                case #"\subseteq"#: rep = "⊈"
                case #"\supset"#: rep = "⊅"
                case #"\supseteq"#: rep = "⊉"
                case #"\parallel"#: rep = "∦"
                case #"\mid"#: rep = "∤"
                default: rep = op
                }
                str = (str as NSString).replacingCharacters(in: match.range, with: rep)
            }
        }
        
        if let boxedRegex = Self.boxedRegex {
            str = boxedRegex.stringByReplacingMatches(in: str, range: NSRange(location: 0, length: (str as NSString).length), withTemplate: "[$1]")
        }
        if let cancelRegex = Self.cancelRegex {
            str = cancelRegex.stringByReplacingMatches(in: str, range: NSRange(location: 0, length: (str as NSString).length), withTemplate: "~~$1~~")
        }
        if let pmodRegex = Self.pmodRegex {
            str = pmodRegex.stringByReplacingMatches(in: str, range: NSRange(location: 0, length: (str as NSString).length), withTemplate: "(mod $1)")
        }
        if let oversetRegex = Self.oversetRegex {
            str = oversetRegex.stringByReplacingMatches(in: str, range: NSRange(location: 0, length: (str as NSString).length), withTemplate: "$2 ($1)")
        }
        if let undersetRegex = Self.undersetRegex {
            str = undersetRegex.stringByReplacingMatches(in: str, range: NSRange(location: 0, length: (str as NSString).length), withTemplate: "$2 ($1)")
        }
        if let binomRegex = Self.binomRegex {
            str = binomRegex.stringByReplacingMatches(in: str, range: NSRange(location: 0, length: (str as NSString).length), withTemplate: "C($1, $2)")
        }
        if let sqrtNRegex = Self.sqrtNRegex {
            let nsStr = str as NSString
            let matches = sqrtNRegex.matches(in: str, range: NSRange(location: 0, length: nsStr.length))
            for match in matches.reversed() {
                let nRaw = nsStr.substring(with: match.range(at: 1))
                let nSup = String(nRaw.map { superscriptDict[$0] ?? $0 })
                let rad = nsStr.substring(with: match.range(at: 2))
                str = (str as NSString).replacingCharacters(in: match.range, with: "\(nSup)√(\(rad))")
            }
        }
        if let sqrtRegex = Self.sqrtRegex {
            for _ in 0..<2 {
                let next = sqrtRegex.stringByReplacingMatches(in: str, range: NSRange(location: 0, length: (str as NSString).length), withTemplate: "√($1)")
                if next == str { break }
                str = next
            }
        }
        if let fracRegex = Self.fracRegex {
            for _ in 0..<3 {
                let nsStr = str as NSString
                let matches = fracRegex.matches(in: str, range: NSRange(location: 0, length: nsStr.length))
                guard !matches.isEmpty else { break }
                var next = str
                for match in matches.reversed() {
                    let num = nsStr.substring(with: match.range(at: 1))
                    let den = nsStr.substring(with: match.range(at: 2))
                    let rep = "\(formatFractionPart(num)) / \(formatFractionPart(den))"
                    next = (next as NSString).replacingCharacters(in: match.range, with: rep)
                }
                if next == str { break }
                str = next
            }
        }
        if let accentRegex = Self.accentRegex {
            let nsStr = str as NSString
            let matches = accentRegex.matches(in: str, range: NSRange(location: 0, length: nsStr.length))
            for match in matches.reversed() {
                let cmd = nsStr.substring(with: match.range(at: 1))
                let base = nsStr.substring(with: match.range(at: 2)).trimmingCharacters(in: .whitespaces)
                let combining: String = {
                    switch cmd {
                    case "hat", "widehat": return "\u{0302}"
                    case "tilde", "widetilde": return "\u{0303}"
                    case "bar", "overline": return "\u{0304}"
                    case "vec", "overrightarrow": return "\u{20D7}"
                    case "dot": return "\u{0307}"
                    case "ddot": return "\u{0308}"
                    case "underline": return "\u{0332}"
                    default: return ""
                    }
                }()
                let rep: String
                if base.isEmpty {
                    rep = ""
                } else if base.count == 1 || cmd == "overline" || cmd == "underline" {
                    rep = base.map { "\($0)\(combining)" }.joined()
                } else {
                    rep = base + combining
                }
                str = (str as NSString).replacingCharacters(in: match.range, with: rep)
            }
        }
        return str
    }
    
    private static func cleanSizingAndDelimiters(_ input: String, isMathMode: Bool) -> String {
        var str = input
            .replacingOccurrences(of: #"\left."#, with: "")
            .replacingOccurrences(of: #"\right."#, with: "")
            .replacingOccurrences(of: #"\left\|"#, with: "‖")
            .replacingOccurrences(of: #"\right\|"#, with: "‖")
            .replacingOccurrences(of: #"\left|"#, with: "|")
            .replacingOccurrences(of: #"\right|"#, with: "|")
            .replacingOccurrences(of: #"\left("#, with: "(")
            .replacingOccurrences(of: #"\right)"#, with: ")")
            .replacingOccurrences(of: #"\left["#, with: "[")
            .replacingOccurrences(of: #"\right]"#, with: "]")
            .replacingOccurrences(of: #"\left\{"#, with: "{")
            .replacingOccurrences(of: #"\right\}"#, with: "}")
        if let sizingPrefixRegex = Self.sizingPrefixRegex {
            str = sizingPrefixRegex.stringByReplacingMatches(
                in: str,
                range: NSRange(location: 0, length: (str as NSString).length),
                withTemplate: ""
            )
        }
        if isMathMode {
            str = str
                .replacingOccurrences(of: #"\|"#, with: "‖")
                .replacingOccurrences(of: #"\{"#, with: "{")
                .replacingOccurrences(of: #"\}"#, with: "}")
                .replacingOccurrences(of: #"\%"#, with: "%")
                .replacingOccurrences(of: #"\_"#, with: "_")
                .replacingOccurrences(of: #"\,"#, with: " ")
                .replacingOccurrences(of: #"\;"#, with: " ")
                .replacingOccurrences(of: #"\:"# , with: " ")
                .replacingOccurrences(of: #"\!"#, with: "")
                .replacingOccurrences(of: #"\quad"#, with: " ")
                .replacingOccurrences(of: #"\qquad"#, with: "  ")
        }
        return str
    }
    
    // MARK: - Extensible Arrows Processor
    
    /// Translates dynamic extensible arrows like \xrightarrow{text} into clean native Unicode typography.
    public static func replaceExtensibleArrows(_ input: String) -> String {
        guard input.contains(#"\x"#), let regex = extensibleArrowRegex else { return input }
        let nsText = input as NSString
        let matches = regex.matches(in: input, range: NSRange(location: 0, length: nsText.length))
        guard !matches.isEmpty else { return input }
        
        var result = input
        for match in matches.reversed() {
            let arrowType = nsText.substring(with: match.range(at: 1))
            let subRange = match.range(at: 2)
            let rawSub = subRange.location != NSNotFound ? nsText.substring(with: subRange) : nil
            let rawSup = nsText.substring(with: match.range(at: 3))
            
            let sup = cleanArrowLabel(rawSup)
            let sub = rawSub != nil ? cleanArrowLabel(rawSub!) : ""
            
            let replacement: String
            switch arrowType {
            case "rightarrow":
                if !sup.isEmpty && !sub.isEmpty {
                    replacement = "──(\(sup) / \(sub))──>"
                } else if !sup.isEmpty {
                    replacement = "──(\(sup))──>"
                } else if !sub.isEmpty {
                    replacement = "──(\(sub))──>"
                } else {
                    replacement = "⟶"
                }
            case "leftarrow":
                if !sup.isEmpty && !sub.isEmpty {
                    replacement = "<──(\(sup) / \(sub))──"
                } else if !sup.isEmpty {
                    replacement = "<──(\(sup))──"
                } else if !sub.isEmpty {
                    replacement = "<──(\(sub))──"
                } else {
                    replacement = "⟵"
                }
            case "Rightarrow":
                if !sup.isEmpty && !sub.isEmpty {
                    replacement = "══(\(sup) / \(sub))══>"
                } else if !sup.isEmpty {
                    replacement = "══(\(sup))══>"
                } else if !sub.isEmpty {
                    replacement = "══(\(sub))══>"
                } else {
                    replacement = "⟹"
                }
            case "Leftarrow":
                if !sup.isEmpty && !sub.isEmpty {
                    replacement = "<══(\(sup) / \(sub))══"
                } else if !sup.isEmpty {
                    replacement = "<══(\(sup))══"
                } else if !sub.isEmpty {
                    replacement = "<══(\(sub))══"
                } else {
                    replacement = "⟸"
                }
            case "leftrightarrow":
                if !sup.isEmpty && !sub.isEmpty {
                    replacement = "<──(\(sup) / \(sub))──>"
                } else if !sup.isEmpty {
                    replacement = "<──(\(sup))──>"
                } else if !sub.isEmpty {
                    replacement = "<──(\(sub))──>"
                } else {
                    replacement = "⟷"
                }
            case "Leftrightarrow":
                if !sup.isEmpty && !sub.isEmpty {
                    replacement = "<══(\(sup) / \(sub))══>"
                } else if !sup.isEmpty {
                    replacement = "<══(\(sup))══>"
                } else if !sub.isEmpty {
                    replacement = "<══(\(sub))══>"
                } else {
                    replacement = "⟺"
                }
            case "mapsto":
                if !sup.isEmpty && !sub.isEmpty {
                    replacement = "|──(\(sup) / \(sub))──>"
                } else if !sup.isEmpty {
                    replacement = "|──(\(sup))──>"
                } else if !sub.isEmpty {
                    replacement = "|──(\(sub))──>"
                } else {
                    replacement = "⟼"
                }
            default:
                replacement = "⟶"
            }
            
            result = (result as NSString).replacingCharacters(in: match.range, with: replacement)
        }
        return result
    }
    
    private static func cleanArrowLabel(_ label: String) -> String {
        var s = unwrapTextAndFontCommands(label.trimmingCharacters(in: .whitespacesAndNewlines))
        s = replaceMathFontCommands(s, isMathMode: true)
        if s.contains("\\") { s = unwrapTextAndFontCommands(s) }
        s = replaceSymbolsSinglePass(s)
        if s.contains("\\") { s = replaceMathFontCommands(s, isMathMode: true) }
        s = s.replacingOccurrences(of: "{", with: "").replacingOccurrences(of: "}", with: "")
        s = s.replacingOccurrences(of: "[ \\t]+", with: " ", options: .regularExpression)
        return s.trimmingCharacters(in: .whitespacesAndNewlines)
    }
    
    private static let matrixCasesEnvRegex: NSRegularExpression? = try? NSRegularExpression(
        pattern: #"\\begin\{(cases|pmatrix|bmatrix|Bmatrix|vmatrix|Vmatrix|matrix)\}([\s\S]*?)\\end\{\1\}"#,
        options: []
    )

    private static func formatMatrixAndCasesEnvs(_ input: String) -> String {
        guard input.contains(#"\begin{"#), let regex = matrixCasesEnvRegex else { return input }
        let nsText = input as NSString
        let matches = regex.matches(in: input, range: NSRange(location: 0, length: nsText.length))
        guard !matches.isEmpty else { return input }

        var result = input
        for match in matches.reversed() {
            let env = nsText.substring(with: match.range(at: 1))
            let body = nsText.substring(with: match.range(at: 2))
            let rawRows = body.components(separatedBy: #"\\"#)
                .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
                .filter { !$0.isEmpty }
            guard !rawRows.isEmpty else {
                result = (result as NSString).replacingCharacters(in: match.range, with: "")
                continue
            }

            let formatted: String
            if env == "cases" {
                let rows = rawRows.map { row -> String in
                    let cols = row.components(separatedBy: "&").map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
                    if cols.count >= 2 && !cols[1].isEmpty {
                        return "\(cols[0])  (\(cols.dropFirst().joined(separator: ", ")))"
                    }
                    return cols.first ?? row
                }
                if rows.count == 1 {
                    formatted = "{ \(rows[0])"
                } else {
                    formatted = rows.enumerated().map { idx, r in
                        let glyph = idx == 0 ? "⎧" : (idx == rows.count - 1 ? "⎩" : "⎨")
                        return "\(glyph) \(r)"
                    }.joined(separator: "\n")
                }
            } else {
                let (openB, closeB): (String, String) = {
                    switch env {
                    case "pmatrix": return ("(", ")")
                    case "bmatrix": return ("[", "]")
                    case "Bmatrix": return ("{", "}")
                    case "vmatrix": return ("|", "|")
                    case "Vmatrix": return ("‖", "‖")
                    default: return ("[", "]")
                    }
                }()
                let rows = rawRows.map { row -> String in
                    let cols = row.components(separatedBy: "&").map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
                    return "\(openB) \(cols.joined(separator: ", ")) \(closeB)"
                }
                formatted = rows.count > 1 ? "[\(rows.joined(separator: "; "))]" : rows[0]
            }
            result = (result as NSString).replacingCharacters(in: match.range, with: formatted)
        }
        return result
    }

    // MARK: - Math Expression Cleaner
    
    /// Cleans a math expression, stripping wrappers and translating LaTeX symbols
    public static func cleanMathExpression(_ input: String) -> String {
        var str = input
        
        // 1. Unwrap \text{...}, \mathrm{...}, \mathbf{...}, \textcolor{...}{...} and resolve math alphabet commands
        str = unwrapTextAndFontCommands(str)
        str = replaceMathFontCommands(str, isMathMode: true)
        if str.contains("\\") {
            str = unwrapTextAndFontCommands(str)
        }
        
        // 2. Underbrace & Overbrace: \underbrace{a}_{b} -> a〔b〕
        str = replaceUnderOverBraces(str)
        
        // 3. Extensible arrows: \xrightarrow{训练} -> ──(训练)──>
        str = replaceExtensibleArrows(str)
        
        // 3b. Piecewise cases & matrix environments (\begin{cases}, \begin{pmatrix}, \begin{bmatrix}, etc.)
        str = formatMatrixAndCasesEnvs(str)
        
        // 4. Math tag, label, and environments (\begin{aligned}...\end{aligned})
        if let mathTagRegex = Self.mathTagRegex {
            str = mathTagRegex.stringByReplacingMatches(in: str, range: NSRange(location: 0, length: (str as NSString).length), withTemplate: " ($1)")
        }
        if let mathLabelRegex = Self.mathLabelRegex {
            str = mathLabelRegex.stringByReplacingMatches(in: str, range: NSRange(location: 0, length: (str as NSString).length), withTemplate: "")
        }
        if let mathEnvRegex = Self.mathEnvRegex {
            str = mathEnvRegex.stringByReplacingMatches(in: str, range: NSRange(location: 0, length: (str as NSString).length), withTemplate: "")
        }
        
        // Clean alignment tabs (&) while preserving escaped \&
        let escapedAmpPlaceholder = "\u{E001}"
        str = str.replacingOccurrences(of: #"\&"#, with: escapedAmpPlaceholder)
        str = str.replacingOccurrences(of: "&=", with: "=")
                 .replacingOccurrences(of: "& =", with: "=")
                 .replacingOccurrences(of: "&", with: " ")
        str = str.replacingOccurrences(of: escapedAmpPlaceholder, with: "&")
        
        // 5. Structural commands: \boxed, \overset, \underset, \binom, \sqrt, \frac, accents
        str = replaceStructuralMathCommands(str)
        
        // 6. Bracket & sizing cleanups
        str = cleanSizingAndDelimiters(str, isMathMode: true)
        
        // 7. Replace LaTeX symbols using single-pass scanner, then clean any remaining math font commands (e.g. \mathcal \alpha, \mathcal \hat{L})
        str = replaceSymbolsSinglePass(str)
        if str.contains("\\") {
            str = replaceMathFontCommands(str, isMathMode: true)
        }
        
        // 8. Convert superscripts: ^{...} and ^x
        if str.contains("^") {
            if let supGroupRegex = Self.supGroupRegex {
                let nsStr = str as NSString
                let matches = supGroupRegex.matches(in: str, range: NSRange(location: 0, length: nsStr.length))
                for match in matches.reversed() {
                    let inner = nsStr.substring(with: match.range(at: 1)).trimmingCharacters(in: .whitespaces)
                    let canMapAll = !inner.isEmpty && inner.allSatisfy { superscriptDict[$0] != nil || $0 == " " || $0 == "," }
                    let converted: String
                    if canMapAll {
                        converted = String(inner.map { superscriptDict[$0] ?? $0 })
                    } else {
                        converted = "⁽\(inner)⁾"
                    }
                    str = (str as NSString).replacingCharacters(in: match.range, with: converted)
                }
            }
            if let supSingleRegex = Self.supSingleRegex {
                let nsStr = str as NSString
                let matches = supSingleRegex.matches(in: str, range: NSRange(location: 0, length: nsStr.length))
                for match in matches.reversed() {
                    let inner = nsStr.substring(with: match.range(at: 1))
                    if let firstChar = inner.first, let sup = superscriptDict[firstChar] {
                        str = (str as NSString).replacingCharacters(in: match.range, with: String(sup))
                    } else {
                        str = (str as NSString).replacingCharacters(in: match.range, with: "⁽\(inner)⁾")
                    }
                }
            }
        }
        
        // 9. Convert subscripts: _{...} and _x
        if str.contains("_") {
            if let subGroupRegex = Self.subGroupRegex {
                let nsStr = str as NSString
                let matches = subGroupRegex.matches(in: str, range: NSRange(location: 0, length: nsStr.length))
                for match in matches.reversed() {
                    let inner = nsStr.substring(with: match.range(at: 1)).trimmingCharacters(in: .whitespaces)
                    let canMapAll = !inner.isEmpty && inner.allSatisfy { subscriptDict[$0] != nil || $0 == " " || $0 == "," }
                    let converted: String
                    if canMapAll {
                        converted = String(inner.map { subscriptDict[$0] ?? $0 })
                    } else {
                        converted = "₍\(inner)₎"
                    }
                    str = (str as NSString).replacingCharacters(in: match.range, with: converted)
                }
            }
            if let subSingleRegex = Self.subSingleRegex {
                let nsStr = str as NSString
                let matches = subSingleRegex.matches(in: str, range: NSRange(location: 0, length: nsStr.length))
                for match in matches.reversed() {
                    let inner = nsStr.substring(with: match.range(at: 1))
                    if let firstChar = inner.first, let sub = subscriptDict[firstChar] {
                        str = (str as NSString).replacingCharacters(in: match.range, with: String(sub))
                    } else {
                        str = (str as NSString).replacingCharacters(in: match.range, with: "₍\(inner)₎")
                    }
                }
            }
        }
        
        return str.trimmingCharacters(in: .whitespaces)
    }
    
    // MARK: - Inline Math Segmentation & Complexity Detection
    
    public enum InlineMathSegment: Equatable, Sendable {
        case text(String)
        case math(latex: String, isDisplay: Bool)
    }
    
    private static let complexMathCommands: [String] = [
        #"\frac"#, #"\dfrac"#, #"\tfrac"#, #"\cfrac"#, #"\over"#,
        #"\binom"#, #"\dbinom"#, #"\tbinom"#, #"\choose"#,
        #"\sqrt"#, #"\begin{"#, #"\underbrace"#, #"\overbrace"#,
        #"\overset"#, #"\underset"#, #"\stackrel"#, #"\substack"#,
        #"\xrightarrow"#, #"\xleftarrow"#, #"\xRightarrow"#, #"\xLeftarrow"#,
        #"\xleftrightarrow"#, #"\xLeftrightarrow"#, #"\xmapsto"#,
        #"\boxed"#, #"\cancel"#, #"\bcancel"#, #"\xcancel"#,
        #"\ce{"#, #"\pu{"#, #"\widehat"#, #"\widetilde"#,
        #"\overrightarrow"#, #"\overline"#, #"\underline"#,
        #"\hat{"#, #"\vec{"#, #"\bar{"#, #"\tilde{"#, #"\dot{"#, #"\ddot{"#,
        #"\color{"#, #"\textcolor{"#, #"\colorbox{"#,
        #"\sum_"#, #"\sum^"#, #"\prod_"#, #"\prod^"#, #"\int_"#, #"\int^"#,
        #"\iint"#, #"\iiint"#, #"\oint"#, #"\lim_"#, #"\limsup_"#, #"\liminf_"#,
        #"\argmax_"#, #"\argmin_"#, #"\bigcup_"#, #"\bigcap_"#, #"\bigoplus_"#, #"\bigotimes_"#
    ]
    
    private static let richMathFontCommandRegex = try? NSRegularExpression(
        pattern: #"\\(?:mathcal|mathscr|mathbbm?(?:ss|tt)?|mathds|mathfrak|mathbfcal|cal|Bbb|frak)(?![A-Za-z])"#
    )

    /// Determines whether an inline LaTeX expression benefits from full KaTeX 2D typesetting
    /// instead of lightweight inline Unicode text.
    public static func needsRichMathRendering(_ latex: String) -> Bool {
        let trimmed = latex.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return false }
        for cmd in complexMathCommands {
            if trimmed.contains(cmd) { return true }
        }
        if trimmed.contains("\\"), let fontRegex = Self.richMathFontCommandRegex {
            let ns = trimmed as NSString
            if fontRegex.firstMatch(in: trimmed, range: NSRange(location: 0, length: ns.length)) != nil {
                return true
            }
        }
        // Combined sub + sup on the same expression (e.g. x_i^2, A_{ij}^{(k)}, \sum_{i} x_i^2)
        if trimmed.contains("_") && trimmed.contains("^") {
            return true
        }
        // Subscripts/superscripts wrapping \text/\mathrm (e.g. \theta_{\text{max}}, L_\text{loss}) look much cleaner via KaTeX
        if trimmed.contains(#"_\text"#) || trimmed.contains(#"_{\text"#) || trimmed.contains(#"^\text"#) || trimmed.contains(#"^{\text"#) ||
           trimmed.contains(#"_\mathrm"#) || trimmed.contains(#"_{\mathrm"#) || trimmed.contains(#"^\mathrm"#) || trimmed.contains(#"^{\mathrm"#) {
            return true
        }
        // Check for unmappable multi-character sub/superscript groups (e.g., x_{i,j}, \theta_{\text{max}}, \mathbb{R}^{d \times d})
        if trimmed.contains("^{") || trimmed.contains("_{") {
            let cleaned = unwrapTextAndFontCommands(trimmed)
            if let supGroupRegex = Self.supGroupRegex {
                let ns = cleaned as NSString
                for m in supGroupRegex.matches(in: cleaned, range: NSRange(location: 0, length: ns.length)) {
                    let inner = ns.substring(with: m.range(at: 1)).trimmingCharacters(in: .whitespaces)
                    if inner.contains("\\") || inner.contains("{") || !inner.allSatisfy({ superscriptDict[$0] != nil || $0 == " " || $0 == "," }) {
                        return true
                    }
                }
            }
            if let subGroupRegex = Self.subGroupRegex {
                let ns = cleaned as NSString
                for m in subGroupRegex.matches(in: cleaned, range: NSRange(location: 0, length: ns.length)) {
                    let inner = ns.substring(with: m.range(at: 1)).trimmingCharacters(in: .whitespaces)
                    if inner.contains("\\") || inner.contains("{") || !inner.allSatisfy({ subscriptDict[$0] != nil || $0 == " " || $0 == "," }) {
                        return true
                    }
                }
            }
        }
        return false
    }
    
    /// Returns true if the expression contains explicit color directives that should preserve original colors.
    public static func hasExplicitColor(_ latex: String) -> Bool {
        latex.contains(#"\color"#) || latex.contains(#"\textcolor"#) || latex.contains(#"\colorbox"#) || latex.contains(#"\fcolorbox"#)
    }

    /// A single KaTeX-renderable chunk of an inline or display formula.
    /// Long inline formulas are split at safe top-level binary/relation/comma boundaries so narrow
    /// mobile viewports wrap naturally instead of clipping off the right edge.
    public struct InlineMathChunk: Equatable {
        public let renderLatex: String
        public let rawSlice: String
        public let fallbackText: String
        public let isDisplay: Bool
    }

    /// All valid inline math segments extracted by `splitInlineMathPreservingCodeSpans` (which
    /// already filters out currency, shell variables, and code spans) should render through KaTeX
    /// for uniform Computer Modern typography; syntax errors fall back cleanly to Unicode.
    public static func shouldRenderInlineKaTeX(_ latex: String) -> Bool {
        !latex.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private static let breakableBinRelCommands: Set<String> = [
        "pm", "mp", "times", "cdot", "oplus", "otimes", "cup", "cap",
        "le", "leq", "leqslant", "ge", "geq", "geqslant", "ne", "neq",
        "approx", "equiv", "sim", "simeq", "cong", "propto", "triangleq", "coloneqq",
        "to", "rightarrow", "Rightarrow", "leftrightarrow", "Leftrightarrow",
        "implies", "iff", "mapsto", "in", "notin", "subset", "subseteq", "supset", "supseteq",
        "land", "lor", "wedge", "vee",
        "longrightarrow", "Longrightarrow", "longleftrightarrow", "Longleftrightarrow"
    ]

    private static let nonSplittableTopLevelCommands: Set<String> = [
        "over", "choose", "atop",
        "displaystyle", "textstyle", "scriptstyle", "scriptscriptstyle",
        "bf", "it", "rm", "sf", "tt", "cal", "Bbb", "frak", "boldmath",
        "color", "textcolor", "colorbox", "fcolorbox"
    ]

    /// Splits a long inline LaTeX expression at safe depth-0 binary operators, relations, or commas
    /// (never inside `{...}`, `(...)`, `[...]`, `\{...\}`, `\left...\right`, or `\begin...\end`).
    /// Non-final chunks ending in a binary/relation operator receive a trailing empty group `{}`
    /// for KaTeX rendering so TeX preserves natural binary/relation spacing on both sides.
    public static func splitBreakableInlineLatex(
        _ latex: String,
        minTotalLen: Int = 22,
        minChunkLen: Int = 10,
        minTailLen: Int = 5
    ) -> [InlineMathChunk] {
        let trimmed = latex.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return [] }
        func singleChunk() -> [InlineMathChunk] {
            [InlineMathChunk(renderLatex: trimmed, rawSlice: trimmed, fallbackText: cleanMathExpression(trimmed), isDisplay: false)]
        }
        let chars = Array(trimmed)
        let n = chars.count
        if n < minTotalLen || hasExplicitColor(trimmed) {
            return singleChunk()
        }

        var prevWasOperand = false
        var braceDepth = 0
        var escapedBraceDepth = 0
        var parenDepth = 0
        var bracketDepth = 0
        var leftRightDepth = 0
        var envDepth = 0

        var candidates: [(endIdx: Int, needsEmptyGroup: Bool)] = []

        func atTopLevel() -> Bool {
            braceDepth == 0 && escapedBraceDepth == 0 && parenDepth == 0
                && bracketDepth == 0 && leftRightDepth == 0 && envDepth == 0
        }

        func consumeLeftRightDelim(from startIdx: Int) -> Int {
            var j = startIdx
            while j < n && chars[j].isWhitespace { j += 1 }
            guard j < n else { return j }
            if chars[j] == "\\" {
                guard j + 1 < n else { return n }
                if chars[j + 1].isLetter {
                    var k = j + 2
                    while k < n && chars[k].isLetter { k += 1 }
                    return k
                }
                return j + 2
            }
            return j + 1
        }

        var i = 0
        while i < n {
            let ch = chars[i]
            if ch.isWhitespace {
                i += 1
                continue
            }
            if ch == "\\" {
                guard i + 1 < n else { break }
                let next = chars[i + 1]
                if !next.isLetter {
                    switch next {
                    case "{":
                        escapedBraceDepth += 1
                        prevWasOperand = false
                    case "}":
                        escapedBraceDepth -= 1
                        if escapedBraceDepth < 0 { return singleChunk() }
                        prevWasOperand = true
                    default:
                        prevWasOperand = (next != "," && next != ";" && next != ":")
                    }
                    i += 2
                    continue
                }
                var k = i + 2
                while k < n && chars[k].isLetter { k += 1 }
                let cmd = String(chars[(i + 1)..<k])
                switch cmd {
                case "left":
                    leftRightDepth += 1
                    i = consumeLeftRightDelim(from: k)
                    prevWasOperand = false
                    continue
                case "right":
                    leftRightDepth -= 1
                    if leftRightDepth < 0 { return singleChunk() }
                    i = consumeLeftRightDelim(from: k)
                    prevWasOperand = true
                    continue
                case "begin":
                    envDepth += 1
                    prevWasOperand = false
                    i = k
                    continue
                case "end":
                    envDepth -= 1
                    if envDepth < 0 { return singleChunk() }
                    prevWasOperand = true
                    i = k
                    continue
                default:
                    break
                }
                if atTopLevel() && nonSplittableTopLevelCommands.contains(cmd) {
                    return singleChunk()
                }
                if atTopLevel() && breakableBinRelCommands.contains(cmd) && prevWasOperand {
                    var afterWs = k
                    while afterWs < n && chars[afterWs].isWhitespace { afterWs += 1 }
                    let hasScript = afterWs < n && (chars[afterWs] == "_" || chars[afterWs] == "^")
                    if !hasScript {
                        candidates.append((endIdx: k, needsEmptyGroup: true))
                    }
                    prevWasOperand = false
                } else {
                    prevWasOperand = true
                }
                i = k
                continue
            }

            switch ch {
            case "{":
                braceDepth += 1
                prevWasOperand = false
            case "}":
                braceDepth -= 1
                if braceDepth < 0 { return singleChunk() }
                prevWasOperand = true
            case "(":
                parenDepth += 1
                prevWasOperand = false
            case ")":
                parenDepth -= 1
                if parenDepth < 0 { return singleChunk() }
                prevWasOperand = true
            case "[":
                bracketDepth += 1
                prevWasOperand = false
            case "]":
                bracketDepth -= 1
                if bracketDepth < 0 { return singleChunk() }
                prevWasOperand = true
            case "+", "-":
                if atTopLevel() && prevWasOperand {
                    candidates.append((endIdx: i + 1, needsEmptyGroup: true))
                }
                prevWasOperand = false
            case "=", "<", ">":
                if atTopLevel() && prevWasOperand {
                    let nextCh: Character? = (i + 1 < n) ? chars[i + 1] : nil
                    if nextCh != "=" && nextCh != "<" && nextCh != ">" {
                        candidates.append((endIdx: i + 1, needsEmptyGroup: true))
                    }
                }
                prevWasOperand = false
            case ",", ";":
                if atTopLevel() && prevWasOperand {
                    candidates.append((endIdx: i + 1, needsEmptyGroup: false))
                }
                prevWasOperand = false
            case ":":
                let nextCh: Character? = (i + 1 < n) ? chars[i + 1] : nil
                prevWasOperand = (nextCh == "=")
            default:
                prevWasOperand = true
            }
            i += 1
        }

        if !atTopLevel() || candidates.isEmpty {
            return singleChunk()
        }

        var chunks: [InlineMathChunk] = []
        var chunkStart = 0
        for cand in candidates {
            guard cand.endIdx > chunkStart else { continue }
            let rawSlice = String(chars[chunkStart..<cand.endIdx]).trimmingCharacters(in: .whitespacesAndNewlines)
            let remaining = String(chars[cand.endIdx..<n]).trimmingCharacters(in: .whitespacesAndNewlines)
            if rawSlice.count >= minChunkLen && remaining.count >= minTailLen {
                let renderLatex = cand.needsEmptyGroup ? "\(rawSlice) {}" : rawSlice
                let cleaned = cleanMathExpression(rawSlice)
                let fb = cleaned.isEmpty ? "" : "\(cleaned) "
                chunks.append(InlineMathChunk(renderLatex: renderLatex, rawSlice: rawSlice, fallbackText: fb, isDisplay: false))
                chunkStart = cand.endIdx
            }
        }
        if chunks.isEmpty {
            return singleChunk()
        }
        let tail = String(chars[chunkStart..<n]).trimmingCharacters(in: .whitespacesAndNewlines)
        if !tail.isEmpty {
            chunks.append(InlineMathChunk(renderLatex: tail, rawSlice: tail, fallbackText: cleanMathExpression(tail), isDisplay: false))
        }
        return chunks.count <= 1 ? singleChunk() : chunks
    }

    public static func inlineKaTeXChunks(_ latex: String, isDisplay: Bool) -> [InlineMathChunk] {
        let trimmed = latex.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return [] }
        if isDisplay {
            let normalized = trimmed.replacingOccurrences(of: #"\\\\"#, with: "\n")
            return [InlineMathChunk(renderLatex: trimmed, rawSlice: trimmed, fallbackText: cleanMathExpression(normalized), isDisplay: true)]
        }
        return splitBreakableInlineLatex(trimmed)
    }

    /// Quick check returning all inline KaTeX formula chunks to prefetch/render for a Markdown string.
    public static func complexInlineFormulas(in text: String) -> [(latex: String, isDisplay: Bool)] {
        guard text.contains("$") || text.contains(#"\("#) || text.contains(#"\["#) else { return [] }
        let segments = splitInlineMathPreservingCodeSpans(in: text)
        var seen = Set<String>()
        var result: [(latex: String, isDisplay: Bool)] = []
        for seg in segments {
            if case .math(let latex, let isDisplay) = seg {
                let trimmed = latex.trimmingCharacters(in: .whitespacesAndNewlines)
                guard !trimmed.isEmpty else { continue }
                if isDisplay || shouldRenderInlineKaTeX(trimmed) {
                    for chunk in inlineKaTeXChunks(trimmed, isDisplay: isDisplay) {
                        let key = "\(chunk.isDisplay ? "D" : "I"):\(chunk.renderLatex)"
                        if seen.insert(key).inserted {
                            result.append((chunk.renderLatex, chunk.isDisplay))
                        }
                    }
                }
            }
        }
        return result
    }
    
    /// Transforms bare LaTeX commands outside math delimiters without touching `$` or `_`/`^` prose.
    public static func processBareLatex(_ text: String) -> String {
        guard text.contains("\\") else { return text }
        var out = unwrapTextAndFontCommands(text)
        out = replaceMathFontCommands(out, isMathMode: false)
        if out.contains("\\") {
            out = unwrapTextAndFontCommands(out)
        }
        out = replaceUnderOverBraces(out)
        out = replaceExtensibleArrows(out)
        out = replaceStructuralMathCommands(out)
        out = cleanSizingAndDelimiters(out, isMathMode: false)
        out = replaceSymbolsSinglePass(out)
        if out.contains("\\") {
            out = replaceMathFontCommands(out, isMathMode: false)
        }
        out = replaceBareOperatorLimits(out)
        return out
    }
    
    /// Splits inline text into alternating text and math segments while leaving inline code spans untouched.
    public static func splitInlineMathPreservingCodeSpans(in text: String) -> [InlineMathSegment] {
        guard text.contains("$") || text.contains(#"\("#) || text.contains(#"\["#) else {
            return text.isEmpty ? [] : [.text(text)]
        }
        let chars = Array(text)
        let n = chars.count
        var segments: [InlineMathSegment] = []
        var buffer = ""
        var i = 0
        
        func flushBuffer() {
            if !buffer.isEmpty {
                segments.append(.text(buffer))
                buffer = ""
            }
        }
        
        func isEscaped(_ idx: Int) -> Bool {
            var count = 0
            var k = idx - 1
            while k >= 0 && chars[k] == "\\" {
                count += 1
                k -= 1
            }
            return (count % 2) == 1
        }
        
        func isLikelyCurrencyOrShellVar(_ inner: String, afterCloseIdx: Int) -> Bool {
            let nextChar: Character? = (afterCloseIdx < n) ? chars[afterCloseIdx] : nil
            if let nc = nextChar, nc.isASCII && nc.isNumber { return true }
            if let first = inner.first, first.isASCII && first.isNumber {
                let hasSpace = inner.contains(" ") || inner.contains("\t")
                let hasMathSignal = inner.contains { ch in
                    ch == "\\" || ch == "^" || ch == "_" || ch == "{" || ch == "}" ||
                    ch == "=" || ch == "<" || ch == ">" || ch == "+" || ch == "-" ||
                    ch == "*" || ch == "/" || ch == "×" || ch == "÷" || ch == "±"
                }
                if hasSpace && !hasMathSignal { return true }
            }
            if nextChar == "{" || nextChar == "_" { return true }
            let hasLatexCommand = inner.contains("\\")
            if let nc = nextChar, nc.isASCII && nc.isLetter {
                var k = afterCloseIdx
                while k < n && chars[k].isASCII && (chars[k].isLetter || chars[k].isNumber || chars[k] == "_") {
                    k += 1
                }
                let token = String(chars[afterCloseIdx..<k])
                let lowerToken = token.lowercased()
                let isEnglishMathSuffix = lowerToken == "s" || lowerToken == "th" || lowerToken == "st" || lowerToken == "nd" || lowerToken == "rd"
                if !hasLatexCommand && !isEnglishMathSuffix {
                    return true
                }
            }
            if !hasLatexCommand {
                if let last = inner.last, last == "/" || last == ":" || last == "=" || last == "\"" || last == "'" {
                    return true
                }
                // ${VAR}/... parameter expansion form
                if inner.hasPrefix("{"), let closeBrace = inner.firstIndex(of: "}") {
                    let afterBrace = inner.index(after: closeBrace)
                    if afterBrace < inner.endIndex {
                        let namePart = String(inner[inner.index(after: inner.startIndex)..<closeBrace])
                        if let first = namePart.first, first.isASCII && (first.isLetter || first == "_") {
                            return true
                        }
                    }
                }
                // Leading uppercase env var (e.g. $HOME/bin or $HOME与$PATH) without math operators
                let innerChars = Array(inner)
                var envEnd = 0
                while envEnd < innerChars.count {
                    let c = innerChars[envEnd]
                    let valid = envEnd == 0
                        ? (c.isASCII && (c.isUppercase || c == "_"))
                        : (c.isASCII && (c.isUppercase || c.isNumber || c == "_"))
                    if !valid { break }
                    envEnd += 1
                }
                if envEnd >= 2 && envEnd < innerChars.count {
                    let sep = innerChars[envEnd]
                    let isEnvSep = sep.isWhitespace || sep == "/" || sep == ":" || sep == "," || sep == ";" || sep == "=" || sep == "\"" || sep == "'" || !sep.isASCII
                    let hasMathOp = inner.contains { $0 == "^" || $0 == "<" || $0 == ">" || $0 == "+" || $0 == "×" || $0 == "÷" || $0 == "±" }
                    if isEnvSep && !hasMathOp {
                        return true
                    }
                }
            }
            return false
        }
        
        while i < n {
            let ch = chars[i]
            
            // Preserve inline code spans `...` or ``...``
            if ch == "`" {
                var tickCount = 0
                while i + tickCount < n && chars[i + tickCount] == "`" { tickCount += 1 }
                var closeIdx = -1
                var j = i + tickCount
                while j < n {
                    if chars[j] == "`" {
                        var run = 0
                        while j + run < n && chars[j + run] == "`" { run += 1 }
                        if run == tickCount {
                            closeIdx = j + run
                            break
                        }
                        j += run
                    } else {
                        j += 1
                    }
                }
                if closeIdx != -1 {
                    buffer.append(contentsOf: chars[i..<closeIdx])
                    i = closeIdx
                    continue
                }
                buffer.append(contentsOf: chars[i..<(i + tickCount)])
                i += tickCount
                continue
            }
            
            // Escaped dollar \$
            if ch == "\\" && i + 1 < n && chars[i + 1] == "$" {
                buffer.append("\\$")
                i += 2
                continue
            }
            
            // \( ... \) inline math
            if ch == "\\" && i + 1 < n && chars[i + 1] == "(" && !isEscaped(i) {
                var closeIdx = -1
                var j = i + 2
                while j < n - 1 {
                    if chars[j] == "\\" && chars[j + 1] == ")" && !isEscaped(j) {
                        closeIdx = j
                        break
                    }
                    j += 1
                }
                if closeIdx > i + 2 {
                    let inner = String(chars[(i + 2)..<closeIdx])
                    if !inner.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        flushBuffer()
                        segments.append(.math(latex: inner, isDisplay: false))
                        i = closeIdx + 2
                        continue
                    }
                }
            }
            
            // \[ ... \] display math inside paragraph/blockquote
            if ch == "\\" && i + 1 < n && chars[i + 1] == "[" && !isEscaped(i) {
                var closeIdx = -1
                var j = i + 2
                while j < n - 1 {
                    if chars[j] == "\\" && chars[j + 1] == "]" && !isEscaped(j) {
                        closeIdx = j
                        break
                    }
                    j += 1
                }
                if closeIdx > i + 2 {
                    let inner = String(chars[(i + 2)..<closeIdx])
                    if !inner.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        flushBuffer()
                        segments.append(.math(latex: inner, isDisplay: true))
                        i = closeIdx + 2
                        continue
                    }
                }
            }
            
            // $$ ... $$ display math inside paragraph/blockquote
            if ch == "$" && i + 1 < n && chars[i + 1] == "$" && !isEscaped(i) {
                var closeIdx = -1
                var j = i + 2
                while j < n - 1 {
                    if chars[j] == "$" && chars[j + 1] == "$" && !isEscaped(j) {
                        closeIdx = j
                        break
                    }
                    j += 1
                }
                if closeIdx > i + 2 {
                    let inner = String(chars[(i + 2)..<closeIdx])
                    if !inner.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        flushBuffer()
                        segments.append(.math(latex: inner, isDisplay: true))
                        i = closeIdx + 2
                        continue
                    }
                }
            }
            
            // $ ... $ single-line inline math
            if ch == "$" && !isEscaped(i) && (i + 1 < n && chars[i + 1] != "$") {
                let prevIsAlphaNum: Bool = {
                    guard i > 0 else { return false }
                    let p = chars[i - 1]
                    return p.isASCII && (p.isLetter || p.isNumber)
                }()
                let next = chars[i + 1]
                if !prevIsAlphaNum && !next.isWhitespace {
                    var closeIdx = -1
                    var j = i + 1
                    while j < n {
                        if chars[j] == "\n" { break }
                        if chars[j] == "$" && !isEscaped(j) {
                            if j + 1 < n && chars[j + 1] == "$" { break }
                            if j > i + 1 && !chars[j - 1].isWhitespace {
                                let candidate = String(chars[(i + 1)..<j])
                                if !isLikelyCurrencyOrShellVar(candidate, afterCloseIdx: j + 1) {
                                    closeIdx = j
                                }
                            }
                            break
                        }
                        j += 1
                    }
                    if closeIdx > i + 1 {
                        let inner = String(chars[(i + 1)..<closeIdx])
                        if !inner.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                            flushBuffer()
                            segments.append(.math(latex: inner, isDisplay: false))
                            i = closeIdx + 1
                            continue
                        }
                    }
                }
            }
            
            buffer.append(ch)
            i += 1
        }
        flushBuffer()
        return segments
    }
    
    private static func replaceInlineMathSpans(in text: String, transform: (String, Bool) -> String) -> String {
        let segments = splitInlineMathPreservingCodeSpans(in: text)
        var out = ""
        out.reserveCapacity(text.count)
        for seg in segments {
            switch seg {
            case .text(let s):
                out.append(s)
            case .math(let latex, let isDisplay):
                let normalized = isDisplay ? latex.replacingOccurrences(of: #"\\\\"#, with: "\n") : latex
                out.append(transform(normalized, isDisplay))
            }
        }
        return out
    }
    
    private static func formatFractionPart(_ raw: String) -> String {
        let t = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !t.isEmpty else { return "" }
        if t.count <= 2 { return t }
        let needsParen = t.contains { ch in
            ch == "+" || ch == "-" || ch == "=" || ch == "/" || ch.isWhitespace
        }
        guard needsParen else { return t }
        if t.hasPrefix("(") && t.hasSuffix(")") {
            var depth = 0
            var wrapped = true
            for (idx, ch) in t.enumerated() {
                if ch == "(" { depth += 1 }
                else if ch == ")" { depth -= 1 }
                if depth == 0 && idx < t.count - 1 {
                    wrapped = false
                    break
                }
            }
            if wrapped && depth == 0 { return t }
        }
        return "(\(t))"
    }
    
    // MARK: - Regex Helper
    
    private static func replaceRegexMatches(in text: String, regex: NSRegularExpression, transform: (String) -> String) -> String {
        let nsText = text as NSString
        let matches = regex.matches(in: text, range: NSRange(location: 0, length: nsText.length))
        guard !matches.isEmpty else { return text }
        
        var result = text
        for match in matches.reversed() {
            let matchText = nsText.substring(with: match.range)
            let transformed = transform(matchText)
            result = (result as NSString).replacingCharacters(in: match.range, with: transformed)
        }
        return result
    }
}
