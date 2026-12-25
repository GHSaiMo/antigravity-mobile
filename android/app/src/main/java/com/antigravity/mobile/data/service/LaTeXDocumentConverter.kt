package com.antigravity.mobile.data.service

/**
 * Pure offline LaTeX math/document classifier and lightweight `.tex`/`.latex` -> Markdown+KaTeX
 * converter, 1:1 aligned with Web (`web/js/media.js`) and iOS (`LaTeXDocumentConverter.swift`).
 */
object LaTeXDocumentConverter {

    sealed class LatexCodeBlockKind {
        data class PureFormula(val latex: String) : LatexCodeBlockKind()
        data object DocumentWithMath : LatexCodeBlockKind()
        data object PlainCode : LatexCodeBlockKind()
    }

    val TOP_LEVEL_MATH_ENV_NAMES: Set<String> = setOf(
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
    )

    private val latexDocumentSignalRegex = Regex(
        """\\(?:documentclass|usepackage|title|author|date|maketitle|tableofcontents|bibliography|bibliographystyle|addbibresource|input|include|chapter|section|subsection|subsubsection|paragraph|newcommand|renewcommand|DeclareMathOperator|newtheorem|includegraphics|caption|footnote|href|url)\b|\\begin\{(?:document|itemize|enumerate|description|figure|table|tabular\*?|tabularx|longtable|tikzpicture|pgfpicture|circuitikz|algorithm|algorithmic|algorithm2e|lstlisting|minted|verbatim|abstract|theorem|lemma|proposition|corollary|definition|remark|example|proof|frame|center|minipage|quote|quotation|thebibliography)\}"""
    )

    private val renderableMathEnvRegex = Regex(
        """\\begin\{(?:equation|align|aligned|alignat|alignedat|gather|gathered|multline|flalign|eqnarray|subequations|split|cases|dcases|rcases|matrix|pmatrix|bmatrix|Bmatrix|vmatrix|Vmatrix|smallmatrix|displaymath)\*?\}"""
    )

    private val mathSyntaxSignalRegex = Regex("""\\[a-zA-Z]+|[_^{}=<>+\-]""")
    private val anyBeginEnvRegex = Regex("""\\begin\{[a-zA-Z*]+\}""")

    private val rawNonMathEnvRegex = Regex(
        """\\begin\{(tikzpicture|pgfpicture|circuitikz|algorithm|algorithmic|algorithm2e|lstlisting|minted|verbatim|tabular\*?|tabularx|longtable|thebibliography)\}([\s\S]*?)\\end\{\1\}"""
    )

    private val displayMathEnvRegex = Regex("""\\begin\{displaymath\}([\s\S]*?)\\end\{displaymath\}""")

    private val blockMathEnvRegex = Regex(
        """\\begin\{(subequations|equation\*?|align\*?|aligned|alignat\*?|alignedat|gather\*?|gathered|multline\*?|flalign\*?|eqnarray\*?|split)\}([\s\S]*?)\\end\{\1\}"""
    )

    private val doubleDollarBlockRegex = Regex("""\$\$((?:(?!\$\$)[\s\S])+?)\$\$""")
    private val bracketBlockRegex = Regex("""\\\[((?:(?!\\\])[\s\S])+?)\\\]""")

    private val wrapperEnvRegex = Regex(
        """\\(?:begin|end)\{(?:figure\*?|table\*?|center|flushleft|flushright|minipage|document)\}(?:\[[^\]]*\])?(?:\{[^{}]*\})?"""
    )

    private val calloutEnvRegex = Regex(
        """\\begin\{(abstract|theorem|lemma|proposition|corollary|definition|remark|example|assumption|claim|proof|quote|quotation)\}(?:\[([^\]]*)\])?([\s\S]*?)\\end\{\1\}""",
        RegexOption.IGNORE_CASE
    )

    private val calloutTitles: Map<String, String> = mapOf(
        "abstract" to "Abstract",
        "theorem" to "Theorem",
        "lemma" to "Lemma",
        "proposition" to "Proposition",
        "corollary" to "Corollary",
        "definition" to "Definition",
        "remark" to "Remark",
        "example" to "Example",
        "assumption" to "Assumption",
        "claim" to "Claim",
        "proof" to "Proof",
        "quote" to "",
        "quotation" to ""
    )

    private val noopCommandsRegex = Regex(
        """\\(?:maketitle|tableofcontents|listoffigures|listoftables|newpage|clearpage|cleardoublepage|pagebreak|noindent|smallskip|medskip|bigskip|hfill|vfill|centering|raggedright|raggedleft|appendix|frontmatter|mainmatter|backmatter)\b"""
    )

    private val stripArgCommandsRegex = Regex(
        """\\(?:label|vspace\*?|hspace\*?|phantom|thispagestyle|pagestyle|bibliographystyle|bibliography|addbibresource|setcounter|addtocounter|setlength|newtheorem)\s*(?:\[[^\]]*\])?(?:\{[^{}]*\})+"""
    )

    private val includeGraphicsRegex = Regex("""\\includegraphics(?:\[[^\]]*\])?\{([^{}]*)\}""")
    private val escapedPunctRegex = Regex("""\\([%&_#{}])""")
    private val textBackslashRegex = Regex("""\\textbackslash\b""")
    private val lineBreakRegex = Regex("""\\\\(?:\[[^\]]*\])?""")
    private val itemSplitRegex = Regex("""\\item(?:\[([^\]]*)\])?\s*""")
    private val multiNewlineRegex = Regex("""\n{3,}""")
    private val backtickRunRegex = Regex("""`+""")
    private val hrefCmdRegex = Regex("""\\href\s*\{""")
    private val headerFormatCmdRegex = Regex("""\\(?:textbf|textit|emph|texttt|textsc|Large|large|huge|bf|it)\b""")
    private val whitespaceRunRegex = Regex("""\s+""")
    private val newlineRunRegex = Regex("""\n+""")
    private val stashedInlineRestoreRegex = Regex("""\uE032TEXINL(\d+)\uE033""")
    private val stashedBlockRestoreRegex = Regex("""\uE030TEXBLK(\d+)\uE031""")
    private val oneArgCmdRegexCache = java.util.concurrent.ConcurrentHashMap<String, Regex>()
    private val headerFieldRegexCache = java.util.concurrent.ConcurrentHashMap<String, Regex>()
    private val listEnvRegexCache = java.util.concurrent.ConcurrentHashMap<String, Regex>()

    fun isLatexDocumentPath(pathOrName: String): Boolean {
        val clean = pathOrName.trim().substringBefore('#').substringBefore('?').lowercase()
        return clean.endsWith(".tex") || clean.endsWith(".latex")
    }

    fun matchTopLevelMathEnvOpen(trimmed: String): String? {
        if (!trimmed.startsWith("\\begin{")) return null
        val closeBrace = trimmed.indexOf('}', 7)
        if (closeBrace <= 7) return null
        val envName = trimmed.substring(7, closeBrace).trim()
        return if (TOP_LEVEL_MATH_ENV_NAMES.contains(envName)) envName else null
    }

    fun countMathEnvDelta(line: String, envName: String): Int {
        if (line.isEmpty() || envName.isEmpty() || !line.contains(envName)) return 0
        val openToken = "\\begin{$envName}"
        val closeToken = "\\end{$envName}"
        var delta = 0
        var idx = line.indexOf(openToken)
        while (idx != -1) {
            delta++
            idx = line.indexOf(openToken, idx + openToken.length)
        }
        idx = line.indexOf(closeToken)
        while (idx != -1) {
            delta--
            idx = line.indexOf(closeToken, idx + closeToken.length)
        }
        return delta
    }

    private fun isEscapedAt(str: String, idx: Int): Boolean {
        var count = 0
        var k = idx - 1
        while (k >= 0 && str[k] == '\\') {
            count++
            k--
        }
        return (count % 2) == 1
    }

    private fun containsUnescapedDollar(str: String): Boolean {
        for (i in str.indices) {
            if (str[i] == '$' && !isEscapedAt(str, i)) return true
        }
        return false
    }

    fun stripSingleOuterMathDelimiter(raw: String, allowSingleDollar: Boolean = false): String {
        val s = raw.trim()
        if (s.isEmpty()) return ""
        if (s.startsWith("$$") && s.endsWith("$$") && s.length > 4 && !s.substring(2, s.length - 2).contains("$$")) {
            return s.substring(2, s.length - 2).trim()
        }
        if (s.startsWith("\\[") && s.endsWith("\\]") && s.length > 4 && !s.substring(2, s.length - 2).contains("\\]")) {
            return s.substring(2, s.length - 2).trim()
        }
        if (s.startsWith("\\(") && s.endsWith("\\)") && s.length > 4 && !s.substring(2, s.length - 2).contains("\\)")) {
            return s.substring(2, s.length - 2).trim()
        }
        if (allowSingleDollar && s.startsWith("$") && s.endsWith("$") && !s.startsWith("$$") && s.length > 2) {
            val inner = s.substring(1, s.length - 1)
            if (!containsUnescapedDollar(inner)) {
                return inner.trim()
            }
        }
        return s
    }

    fun hasRenderableLatexMath(code: String): Boolean {
        if (code.isEmpty()) return false
        if (code.contains("$$") || code.contains("\\[") || code.contains("\\(")) return true
        if (renderableMathEnvRegex.containsMatchIn(code)) return true
        return MathSymbolProcessor.splitInlineMathPreservingCodeSpans(code)
            .any { it is MathSymbolProcessor.InlineMathSegment.Math }
    }

    fun classifyLatexCodeBlock(rawCode: String): LatexCodeBlockKind {
        val trimmed = rawCode.trim()
        if (trimmed.isEmpty()) return LatexCodeBlockKind.PlainCode

        if (latexDocumentSignalRegex.containsMatchIn(trimmed)) {
            return if (hasRenderableLatexMath(trimmed)) {
                LatexCodeBlockKind.DocumentWithMath
            } else {
                LatexCodeBlockKind.PlainCode
            }
        }

        val body = trimmed.lines().filterNot { it.trim().startsWith("%") }.joinToString("\n").trim()
        if (body.isEmpty()) return LatexCodeBlockKind.PlainCode

        val strippedOuter = stripSingleOuterMathDelimiter(body, allowSingleDollar = true)
        if (strippedOuter != body) {
            if (!containsUnescapedDollar(strippedOuter) && strippedOuter.isNotEmpty()) {
                return LatexCodeBlockKind.PureFormula(strippedOuter)
            }
            return if (hasRenderableLatexMath(trimmed)) {
                LatexCodeBlockKind.DocumentWithMath
            } else {
                LatexCodeBlockKind.PlainCode
            }
        }

        if (containsUnescapedDollar(body) || body.contains("\\(") || body.contains("\\[")) {
            return if (hasRenderableLatexMath(trimmed)) {
                LatexCodeBlockKind.DocumentWithMath
            } else {
                LatexCodeBlockKind.PlainCode
            }
        }

        val firstLine = body.substringBefore('\n').trim()
        if (matchTopLevelMathEnvOpen(firstLine) != null) {
            return LatexCodeBlockKind.PureFormula(body)
        }

        if (mathSyntaxSignalRegex.containsMatchIn(body) && !anyBeginEnvRegex.containsMatchIn(body)) {
            return LatexCodeBlockKind.PureFormula(body)
        }

        return if (hasRenderableLatexMath(trimmed)) {
            LatexCodeBlockKind.DocumentWithMath
        } else {
            LatexCodeBlockKind.PlainCode
        }
    }

    private fun stripLatexLineComments(str: String): String {
        if (!str.contains('%')) return str
        return str.lines().joinToString("\n") { line ->
            var cut = -1
            for (i in line.indices) {
                if (line[i] == '%' && !isEscapedAt(line, i)) {
                    cut = i
                    break
                }
            }
            if (cut >= 0) line.substring(0, cut) else line
        }
    }

    private data class BraceRead(val content: String, val endIdx: Int)

    private fun readBalancedBraces(str: String, openIdx: Int): BraceRead? {
        if (openIdx < 0 || openIdx >= str.length || str[openIdx] != '{') return null
        var depth = 0
        var i = openIdx
        while (i < str.length) {
            val ch = str[i]
            if (ch == '\\' && i + 1 < str.length) {
                i += 2
                continue
            }
            if (ch == '{') {
                depth++
            } else if (ch == '}') {
                depth--
                if (depth == 0) {
                    return BraceRead(str.substring(openIdx + 1, i), i + 1)
                }
            }
            i++
        }
        return null
    }

    private fun replaceLatexCommandOneArg(
        str: String,
        cmdPattern: String,
        formatter: (String) -> String
    ): String {
        val re = oneArgCmdRegexCache.computeIfAbsent(cmdPattern) {
            Regex("""\\(?:$it)\*?(?:\[[^\]]*\])?\s*\{""")
        }
        val sb = StringBuilder(str.length)
        var cursor = 0
        while (cursor < str.length) {
            val m = re.find(str, cursor) ?: break
            if (m.range.first > cursor) {
                sb.append(str, cursor, m.range.first)
            }
            val braceStart = m.range.last
            val parsed = readBalancedBraces(str, braceStart)
            if (parsed == null) {
                sb.append(m.value)
                cursor = m.range.last + 1
            } else {
                sb.append(formatter(parsed.content))
                cursor = parsed.endIdx
            }
        }
        if (cursor < str.length) {
            sb.append(str, cursor, str.length)
        }
        return sb.toString()
    }

    private fun isSafeWebUrl(url: String): Boolean {
        val lower = url.trim().lowercase()
        return lower.startsWith("https://") || lower.startsWith("http://")
    }

    private fun replaceLatexHrefCommand(str: String): String {
        if (!str.contains("\\href")) return str
        val re = hrefCmdRegex
        val sb = StringBuilder(str.length)
        var cursor = 0
        while (cursor < str.length) {
            val m = re.find(str, cursor) ?: break
            if (m.range.first > cursor) {
                sb.append(str, cursor, m.range.first)
            }
            val first = readBalancedBraces(str, m.range.last)
            if (first == null) {
                sb.append(m.value)
                cursor = m.range.last + 1
                continue
            }
            var nextPos = first.endIdx
            while (nextPos < str.length && str[nextPos].isWhitespace()) nextPos++
            val second = readBalancedBraces(str, nextPos)
            if (second == null) {
                sb.append(str, m.range.first, first.endIdx)
                cursor = first.endIdx
                continue
            }
            val url = first.content.trim()
            val label = second.content.trim().ifEmpty { url }
            sb.append(if (isSafeWebUrl(url)) "[$label]($url)" else label)
            cursor = second.endIdx
        }
        if (cursor < str.length) {
            sb.append(str, cursor, str.length)
        }
        return sb.toString()
    }

    private fun extractLatexHeaderField(preamble: String, cmdName: String): String {
        val re = headerFieldRegexCache.computeIfAbsent(cmdName) {
            Regex("""\\$it(?:\[[^\]]*\])?\s*\{""")
        }
        val m = re.find(preamble) ?: return ""
        val parsed = readBalancedBraces(preamble, m.range.last) ?: return ""
        return parsed.content
            .replace("\\\\", " ")
            .replace(headerFormatCmdRegex, "")
            .replace("{", "")
            .replace("}", "")
            .replace(whitespaceRunRegex, " ")
            .trim()
    }

    private fun safeBacktickFenceFor(content: String): String {
        var maxRun = 2
        for (m in backtickRunRegex.findAll(content)) {
            if (m.value.length > maxRun) maxRun = m.value.length
        }
        return "`".repeat(maxRun + 1)
    }

    private fun convertListEnv(src: String, envName: String): String {
        val re = listEnvRegexCache.computeIfAbsent(envName) {
            Regex("""\\begin\{$it\}(?:\[[^\]]*\])?([\s\S]*?)\\end\{$it\}""")
        }
        return re.replace(src) { match ->
            val inner = match.groupValues[1]
            val itemMatches = itemSplitRegex.findAll(inner).toList()
            if (itemMatches.isEmpty()) return@replace inner
            val lines = mutableListOf<String>()
            var itemNum = 1
            for (i in itemMatches.indices) {
                val label = itemMatches[i].groupValues[1].trim()
                val bodyStart = itemMatches[i].range.last + 1
                val bodyEnd = if (i + 1 < itemMatches.size) itemMatches[i + 1].range.first else inner.length
                val itemBody = inner.substring(bodyStart, bodyEnd).trim().replace(newlineRunRegex, " ")
                if (itemBody.isEmpty() && label.isEmpty()) continue
                val prefix = if (envName == "enumerate") "${itemNum++}. " else "- "
                val labelMd = if (label.isNotEmpty()) "**$label** " else ""
                lines.add("$prefix$labelMd$itemBody")
            }
            if (lines.isNotEmpty()) "\n\n${lines.joinToString("\n")}\n\n" else ""
        }
    }

    /**
     * Converts a `.tex`/`.latex` document or snippet into clean Markdown with preserved KaTeX math.
     */
    fun toMarkdown(rawTex: String): String {
        val normalized = rawTex.replace("\r\n", "\n").replace('\r', '\n')
        if (normalized.isBlank()) return ""

        var preamble = ""
        var body = normalized
        val docStartIdx = normalized.indexOf("\\begin{document}")
        if (docStartIdx >= 0) {
            preamble = normalized.substring(0, docStartIdx).trim()
            val afterStart = normalized.substring(docStartIdx + "\\begin{document}".length)
            val docEndIdx = afterStart.indexOf("\\end{document}")
            body = if (docEndIdx >= 0) afterStart.substring(0, docEndIdx) else afterStart
        }

        val outParts = mutableListOf<String>()
        if (preamble.isNotEmpty()) {
            val safePreamble = preamble.lines().joinToString("\n") { ln ->
                val t = ln.trim()
                if (t == "---" || t == "...") "% $t" else ln
            }
            outParts.add("---\n$safePreamble\n---")

            val title = extractLatexHeaderField(preamble, "title")
            val author = extractLatexHeaderField(preamble, "author")
            val date = extractLatexHeaderField(preamble, "date")
            if (title.isNotEmpty()) outParts.add("# $title")
            val meta = buildList {
                if (author.isNotEmpty()) add(author)
                if (date.isNotEmpty() && date != "\\today") add(date)
            }
            if (meta.isNotEmpty()) outParts.add("*${meta.joinToString(" · ")}*")
        }

        val stashedBlocks = mutableListOf<String>()
        fun stashBlock(mdBlock: String): String {
            val idx = stashedBlocks.size
            stashedBlocks.add(mdBlock)
            return "\n\n\uE030TEXBLK$idx\uE031\n\n"
        }

        // 1. Protect non-KaTeX raw environments
        body = rawNonMathEnvRegex.replace(body) { m ->
            val envName = m.groupValues[1]
            val full = m.value.trim()
            val fence = safeBacktickFenceFor(full)
            val lang = if (envName == "verbatim" || envName == "lstlisting" || envName == "minted") "text" else "tex-raw"
            stashBlock("$fence$lang\n$full\n$fence")
        }

        // 2. Strip unescaped % comments
        body = stripLatexLineComments(body)

        // 3. Protect display math environments & $$...$$ / \[...\]
        body = displayMathEnvRegex.replace(body) { m ->
            val inner = m.groupValues[1].trim()
            if (inner.isNotEmpty()) stashBlock("$$\n$inner\n$$") else ""
        }
        body = blockMathEnvRegex.replace(body) { m ->
            val full = m.value.trim()
            if (full.isNotEmpty()) stashBlock("$$\n$full\n$$") else ""
        }
        body = doubleDollarBlockRegex.replace(body) { m ->
            val inner = m.groupValues[1].trim()
            if (inner.isNotEmpty()) stashBlock("$$\n$inner\n$$") else ""
        }
        body = bracketBlockRegex.replace(body) { m ->
            val inner = m.groupValues[1].trim()
            if (inner.isNotEmpty()) stashBlock("$$\n$inner\n$$") else ""
        }

        // 4. Protect inline math before prose transforms
        val stashedInline = mutableListOf<String>()
        fun stashInline(raw: String): String {
            val idx = stashedInline.size
            stashedInline.add(raw)
            return "\uE032TEXINL$idx\uE033"
        }
        val segs = MathSymbolProcessor.splitInlineMathPreservingCodeSpans(body)
        if (segs.any { it is MathSymbolProcessor.InlineMathSegment.Math }) {
            val sb = StringBuilder(body.length)
            for (seg in segs) {
                when (seg) {
                    is MathSymbolProcessor.InlineMathSegment.Text -> sb.append(seg.value)
                    is MathSymbolProcessor.InlineMathSegment.Math -> {
                        val t = seg.latex.trim()
                        if (t.isNotEmpty()) {
                            sb.append(if (seg.isDisplay) stashBlock("$$\n$t\n$$") else stashInline("$$t$"))
                        }
                    }
                }
            }
            body = sb.toString()
        }

        // 5. Prose structure conversion
        body = wrapperEnvRegex.replace(body, "\n")

        body = calloutEnvRegex.replace(body) { m ->
            val envRaw = m.groupValues[1]
            val optTitle = m.groupValues[2].trim()
            val inner = m.groupValues[3].trim()
            val baseTitle = calloutTitles[envRaw.lowercase()] ?: envRaw
            val heading = when {
                baseTitle.isEmpty() -> ""
                optTitle.isNotEmpty() -> "**$baseTitle ($optTitle)**"
                else -> "**$baseTitle**"
            }
            val quoted = mutableListOf<String>()
            if (heading.isNotEmpty()) quoted.add("> $heading")
            for (ln in inner.lines()) {
                val t = ln.trim()
                when {
                    t.startsWith("\uE030TEXBLK") -> {
                        while (quoted.isNotEmpty() && (quoted.last() == ">" || quoted.last().isEmpty())) {
                            quoted.removeAt(quoted.lastIndex)
                        }
                        if (quoted.isNotEmpty()) quoted.add("")
                        quoted.add(t)
                        quoted.add("")
                    }
                    t.isNotEmpty() -> quoted.add("> $t")
                    quoted.isNotEmpty() && quoted.last().startsWith("> ") -> quoted.add(">")
                }
            }
            while (quoted.isNotEmpty() && (quoted.last() == ">" || quoted.last().isEmpty())) {
                quoted.removeAt(quoted.lastIndex)
            }
            "\n\n${quoted.joinToString("\n")}\n\n"
        }

        repeat(3) {
            val prev = body
            body = convertListEnv(body, "itemize")
            body = convertListEnv(body, "enumerate")
            body = convertListEnv(body, "description")
            if (body == prev) return@repeat
        }

        body = noopCommandsRegex.replace(body, "")
        body = stripArgCommandsRegex.replace(body, "")
        body = includeGraphicsRegex.replace(body) { m -> "`[Image: ${m.groupValues[1].trim()}]`" }

        body = replaceLatexCommandOneArg(body, "part|chapter") { "\n\n# ${it.trim()}\n\n" }
        body = replaceLatexCommandOneArg(body, "section") { "\n\n## ${it.trim()}\n\n" }
        body = replaceLatexCommandOneArg(body, "subsection") { "\n\n### ${it.trim()}\n\n" }
        body = replaceLatexCommandOneArg(body, "subsubsection") { "\n\n#### ${it.trim()}\n\n" }
        body = replaceLatexCommandOneArg(body, "paragraph|subparagraph") { "\n\n**${it.trim()}**\n\n" }

        body = replaceLatexHrefCommand(body)
        repeat(2) {
            body = replaceLatexCommandOneArg(body, "textbf|bf") { "**$it**" }
            body = replaceLatexCommandOneArg(body, "textit|emph|it") { "*$it*" }
            body = replaceLatexCommandOneArg(body, "texttt") { "`$it`" }
            body = replaceLatexCommandOneArg(body, "underline") { "<u>$it</u>" }
            body = replaceLatexCommandOneArg(body, "caption") { "\n\n*${it.trim()}*\n\n" }
            body = replaceLatexCommandOneArg(body, "url") {
                val u = it.trim()
                if (isSafeWebUrl(u)) "[$u]($u)" else "`$u`"
            }
            body = replaceLatexCommandOneArg(body, "cite[pt]?|textcite|parencite|autocite") { "[${it.trim()}]" }
            body = replaceLatexCommandOneArg(body, "eqref") { "(${it.trim()})" }
            body = replaceLatexCommandOneArg(body, "ref|pageref|autoref|cref|Cref") { "[${it.trim()}]" }
            body = replaceLatexCommandOneArg(body, "footnote") { " (${it.trim()})" }
        }

        body = escapedPunctRegex.replace(body, "$1")
        body = textBackslashRegex.replace(body, "\\\\")
        body = body.replace("\\~", "~")
            .replace("~", " ")
            .replace("---", "—")
            .replace("--", "–")
            .replace("``", "“")
            .replace("''", "”")
        body = lineBreakRegex.replace(body, "\n")

        // Restore stashed inline math & blocks
        if (stashedInline.isNotEmpty()) {
            body = stashedInlineRestoreRegex.replace(body) { m ->
                val idx = m.groupValues[1].toIntOrNull() ?: -1
                stashedInline.getOrNull(idx) ?: ""
            }
        }
        if (stashedBlocks.isNotEmpty()) {
            body = stashedBlockRestoreRegex.replace(body) { m ->
                val idx = m.groupValues[1].toIntOrNull() ?: -1
                stashedBlocks.getOrNull(idx) ?: ""
            }
        }

        body = multiNewlineRegex.replace(body, "\n\n").trim()
        if (body.isNotEmpty()) outParts.add(body)
        return outParts.joinToString("\n\n").trim()
    }
}
