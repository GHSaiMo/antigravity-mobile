package com.antigravity.mobile.ui.components

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.webkit.JavascriptInterface
import android.widget.Toast
import com.antigravity.mobile.ui.util.loc
import org.json.JSONObject

/**
 * Native Android clipboard bridge exposed as `window.MgyAndroidClipboard` to sandboxed `about:blank`
 * WebViews (standalone HTML previews and inline `<agent-embed>` widgets).
 */
internal class AndroidWebViewClipboardBridge(
    private val appContext: Context,
    private val isAllowedOrigin: () -> Boolean,
    private val isReleased: () -> Boolean,
    private val hasRecentUserGesture: () -> Boolean = { true }
) {
    private val mainHandler = Handler(Looper.getMainLooper())
    private val recentWriteTimestamps = ArrayDeque<Long>()
    private var lastCopiedText: String? = null
    private var lastCopiedAtMs: Long = 0L

    @JavascriptInterface
    fun copy(rawText: String?): Boolean {
        if (isReleased() || !isAllowedOrigin() || !hasRecentUserGesture()) return false
        val text = rawText ?: return false
        if (text.isEmpty() || text.length > MAX_CLIPBOARD_LENGTH) return false
        val now = SystemClock.uptimeMillis()
        synchronized(recentWriteTimestamps) {
            while (recentWriteTimestamps.isNotEmpty() && now - recentWriteTimestamps.first() > RATE_LIMIT_WINDOW_MS) {
                recentWriteTimestamps.removeFirst()
            }
            if (recentWriteTimestamps.size >= MAX_WRITES_PER_WINDOW) {
                return false
            }
            recentWriteTimestamps.addLast(now)
        }
        mainHandler.post {
            if (isReleased() || !isAllowedOrigin()) return@post
            val clipboard = appContext.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager ?: return@post
            clipboard.setPrimaryClip(ClipData.newPlainText("Multigravity", text))
            val toastNow = SystemClock.uptimeMillis()
            val duplicate = (lastCopiedText == text && (toastNow - lastCopiedAtMs) < 400L)
            lastCopiedText = text
            lastCopiedAtMs = toastNow
            if (!duplicate) {
                Toast.makeText(appContext, "已复制到剪贴板".loc, Toast.LENGTH_SHORT).show()
            }
        }
        return true
    }

    companion object {
        private const val MAX_CLIPBOARD_LENGTH = 1_048_576
        private const val MAX_WRITES_PER_WINDOW = 8
        private const val RATE_LIMIT_WINDOW_MS = 2_000L
    }
}

/**
 * Shared Antigravity Generative UI HTML theme injector for both inline `<agent-embed>` widgets
 * and standalone `.html` artifact previews (`DocumentPreviewSheet`).
 */
internal object GenerativeUIHtmlHelper {
    const val STYLE_ELEMENT_ID = "antigravity-theme-vars"
    const val CLIPBOARD_BRIDGE_NAME = "MgyAndroidClipboard"
    const val DARK_BG_HEX = "#0f1117"
    const val LIGHT_BG_HEX = "#ffffff"
    const val ALLOWED_TAILWIND_CDN_URL = "https://www.gstatic.com/antigravity/web/dev/tailwindcss.min.js"
    const val STRICT_CSP_META_TAG =
        """<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline' 'wasm-unsafe-eval' https://www.gstatic.com/antigravity/web/dev/tailwindcss.min.js; style-src 'unsafe-inline'; img-src data: blob: https:; font-src data:; media-src data: blob:; connect-src 'none'; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none';">"""

    val CLIPBOARD_BRIDGE_SCRIPT_TAG: String = """
        <script id="mgy-android-clipboard-bridge">
          (function() {
            if (window !== window.top) return;
            if (window.__MGY_NATIVE_CLIPBOARD_BRIDGE__) return;
            window.__MGY_NATIVE_CLIPBOARD_BRIDGE__ = true;

            function hasUserGesture() {
              try {
                if (window.navigator && window.navigator.userActivation && typeof window.navigator.userActivation.isActive === 'boolean') {
                  return window.navigator.userActivation.isActive;
                }
              } catch (_) {}
              return true;
            }

            function postNativeCopy(rawText) {
              if (!hasUserGesture()) return false;
              var text = String(rawText == null ? '' : rawText);
              if (!text) return false;
              try {
                if (window.MgyAndroidClipboard && typeof window.MgyAndroidClipboard.copy === 'function') {
                  return !!window.MgyAndroidClipboard.copy(text);
                }
              } catch (_) {}
              return false;
            }

            function bridgeWriteText(rawText) {
              var text = String(rawText == null ? '' : rawText);
              if (!text) {
                return Promise.reject(new Error('Empty clipboard payload'));
              }
              if (postNativeCopy(text)) {
                return Promise.resolve();
              }
              return Promise.reject(new Error('Native clipboard bridge unavailable'));
            }

            function bridgeWrite(items) {
              if (Array.isArray(items) && items.length > 0 && items[0] && typeof items[0].getType === 'function') {
                return items[0].getType('text/plain')
                  .then(function(blob) { return blob.text(); })
                  .then(function(txt) { return bridgeWriteText(txt); });
              }
              return Promise.reject(new Error('ClipboardItem write unavailable'));
            }

            try {
              var nav = window.navigator;
              if (nav) {
                var origClipboard = null;
                try { origClipboard = nav.clipboard || null; } catch (_) {}
                var installed = false;
                if (origClipboard) {
                  try {
                    Object.defineProperty(origClipboard, 'writeText', { configurable: true, writable: true, value: bridgeWriteText });
                    Object.defineProperty(origClipboard, 'write', { configurable: true, writable: true, value: bridgeWrite });
                    installed = true;
                  } catch (_) {}
                  if (!installed && typeof Clipboard !== 'undefined' && Clipboard.prototype) {
                    try {
                      Object.defineProperty(Clipboard.prototype, 'writeText', { configurable: true, writable: true, value: bridgeWriteText });
                      Object.defineProperty(Clipboard.prototype, 'write', { configurable: true, writable: true, value: bridgeWrite });
                      installed = true;
                    } catch (_) {}
                  }
                }
                if (!installed) {
                  var shim = { writeText: bridgeWriteText, write: bridgeWrite };
                  try {
                    Object.defineProperty(nav, 'clipboard', { configurable: true, get: function() { return shim; } });
                    installed = true;
                  } catch (_) {}
                  if (!installed && typeof Navigator !== 'undefined' && Navigator.prototype) {
                    try {
                      Object.defineProperty(Navigator.prototype, 'clipboard', { configurable: true, get: function() { return shim; } });
                    } catch (_) {}
                  }
                }
              }
            } catch (_) {}

            try {
              var origExecCommand = typeof document.execCommand === 'function' ? document.execCommand.bind(document) : null;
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
                    if (selected && postNativeCopy(selected)) {
                      return true;
                    }
                  }
                  return origExecCommand(commandId, showUI, value);
                };
              }
            } catch (_) {}
          })();
        </script>
    """.trimIndent()

    enum class RenderMode {
        INLINE_EMBED,
        STANDALONE
    }

    data class PreparedHtml(
        val html: String,
        val isGenerativeUi: Boolean
    )

    private val selfDefinesBackgroundRegex = Regex("""--background\s*:""", RegexOption.IGNORE_CASE)
    private val selfDefinesForegroundRegex = Regex("""--foreground\s*:""", RegexOption.IGNORE_CASE)
    private val viewportMetaRegex = Regex("""<meta\s+[^>]*?name\s*=\s*["']viewport["'][^>]*>""", RegexOption.IGNORE_CASE)
    private val classAttrRegex = Regex("""(\bclass\s*=\s*)(["'])([^"']*)\2""", RegexOption.IGNORE_CASE)

    /**
     * Defense-in-depth subresource allowlist for sandboxed `about:blank` WebViews
     * (`AgentEmbedView` and `DocumentPreviewSheet`). Allows only `about:`, `data:`, `blob:`,
     * and the exact Tailwind CDN script explicitly allowlisted in [STRICT_CSP_META_TAG].
     */
    fun isAllowedSandboxedSubresource(url: String?, scheme: String?): Boolean {
        val cleanScheme = scheme?.trim()?.lowercase().orEmpty()
        if (cleanScheme == "about" || cleanScheme == "data" || cleanScheme == "blob") {
            return true
        }
        if (cleanScheme == "https") {
            val cleanUrl = url?.trim().orEmpty()
            if (cleanUrl == ALLOWED_TAILWIND_CDN_URL) {
                return true
            }
        }
        return false
    }

    /**
     * Detects whether an HTML document relies on Antigravity Generative UI host-injected theme variables
     * (excluding self-styled Marp decks or documents that already define their own :root palette).
     */
    fun usesAntigravityTheme(html: String): Boolean {
        val lower = html.lowercase()
        if (lower.contains("data-marpit-svg") || lower.contains("bespoke-marp") || lower.contains("marpit")) {
            return false
        }
        if (lower.contains("gstatic.com/antigravity")) {
            return true
        }
        if (lower.contains("themechange") && lower.contains("addeventlistener")) {
            return true
        }
        if (lower.contains("classlist.contains('light')") || lower.contains("classlist.contains(\"light\")")) {
            return true
        }
        val semanticRefs = listOf(
            "var(--background)",
            "var(--foreground)",
            "var(--card)",
            "var(--card-border)",
            "var(--content)",
            "var(--muted-foreground)",
            "var(--chart-1)",
            "var(--chart-2)",
            "var(--chart-3)",
            "var(--code-foreground)"
        )
        if (semanticRefs.none { lower.contains(it) }) {
            return false
        }
        val selfDefinesBg = selfDefinesBackgroundRegex.containsMatchIn(html)
        val selfDefinesFg = selfDefinesForegroundRegex.containsMatchIn(html)
        return !(selfDefinesBg && selfDefinesFg)
    }

    fun themeCssBody(isDark: Boolean, mode: RenderMode, includeContainerTheme: Boolean): String {
        val paletteDark = if (includeContainerTheme) isDark else false
        val colorSchemeLine = if (includeContainerTheme) {
            "\n  color-scheme: ${if (isDark) "dark" else "light"};"
        } else {
            ""
        }
        val vars = """
            :root {
              --background: ${if (paletteDark) DARK_BG_HEX else LIGHT_BG_HEX};
              --content: ${if (paletteDark) "#13161f" else "#f8fafc"};
              --card: ${if (paletteDark) "#181c26" else "#f4f4f5"};
              --sidebar: ${if (paletteDark) "#141720" else "#fafafa"};
              --card-border: ${if (paletteDark) "rgba(255, 255, 255, 0.10)" else "rgba(15, 23, 42, 0.10)"};
              --border: ${if (paletteDark) "rgba(255, 255, 255, 0.14)" else "rgba(15, 23, 42, 0.13)"};
              --foreground: ${if (paletteDark) "#f4f4f5" else "#18181b"};
              --muted-foreground: ${if (paletteDark) "#a1a1aa" else "#64748b"};
              --placeholder: ${if (paletteDark) "#71717a" else "#94a3b8"};
              --code-foreground: ${if (paletteDark) "#e4e4e7" else "#1e293b"};
              --primary: ${if (paletteDark) "#6e7bf2" else "#4f46e5"};
              --primary-foreground: #ffffff;
              --secondary: ${if (paletteDark) "#27272a" else "#e4e4e7"};
              --secondary-foreground: ${if (paletteDark) "#f4f4f5" else "#18181b"};
              --accent: ${if (paletteDark) "rgba(255, 255, 255, 0.08)" else "rgba(15, 23, 42, 0.06)"};
              --accent-foreground: ${if (paletteDark) "#f4f4f5" else "#18181b"};
              --muted: ${if (paletteDark) "#27272a" else "#f4f4f5"};
              --link: ${if (paletteDark) "#60a5fa" else "#2563eb"};
              --success: ${if (paletteDark) "#34d399" else "#16a34a"};
              --warning: ${if (paletteDark) "#fbbf24" else "#d97706"};
              --error: ${if (paletteDark) "#f87171" else "#dc2626"};
              --destructive: ${if (paletteDark) "#f87171" else "#dc2626"};
              --destructive-foreground: #ffffff;
              --chart-1: ${if (paletteDark) "#60a5fa" else "#2563eb"};
              --chart-2: ${if (paletteDark) "#818cf8" else "#4f46e5"};
              --chart-3: ${if (paletteDark) "#2dd4bf" else "#0d9488"};
              --chart-4: ${if (paletteDark) "#fb923c" else "#ea580c"};
              --chart-5: ${if (paletteDark) "#38bdf8" else "#0284c7"};
              --chart-6: ${if (paletteDark) "#facc15" else "#ca8a04"};$colorSchemeLine
            }
        """.trimIndent()

        return when (mode) {
            RenderMode.INLINE_EMBED -> """
                $vars
                :where(*) {
                  box-sizing: border-box;
                }
                :where(html, body) {
                  margin: 0;
                  padding: 8px;
                  background: transparent;
                  color: var(--foreground);
                  font-size: 14px;
                  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
                  -webkit-text-size-adjust: 100%;
                  -webkit-tap-highlight-color: transparent;
                  touch-action: pan-x pan-y;
                  overscroll-behavior: none;
                }
                :where(img, svg, video) {
                  max-width: 100%;
                }
            """.trimIndent()

            RenderMode.STANDALONE -> {
                if (!includeContainerTheme) {
                    vars
                } else {
                    """
                        $vars
                        :where(*) {
                          box-sizing: border-box;
                        }
                        :where(html, body) {
                          margin: 0;
                          background-color: var(--background);
                          color: var(--foreground);
                          font-size: 14px;
                          font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
                          -webkit-text-size-adjust: 100%;
                          -webkit-tap-highlight-color: transparent;
                        }
                    """.trimIndent()
                }
            }
        }
    }

    fun liveThemeUpdateJs(isDark: Boolean, mode: RenderMode): String {
        val cssBody = themeCssBody(isDark = isDark, mode = mode, includeContainerTheme = true)
        val encodedCss = JSONObject.quote(cssBody)
        val addClass = if (isDark) "dark" else "light"
        val removeClass = if (isDark) "light" else "dark"
        return """
            (function() {
              try {
                var styleEl = document.getElementById('$STYLE_ELEMENT_ID');
                if (!styleEl) {
                  styleEl = document.createElement('style');
                  styleEl.id = '$STYLE_ELEMENT_ID';
                  var head = document.head || document.documentElement;
                  head.insertBefore(styleEl, head.firstChild);
                }
                styleEl.textContent = $encodedCss;
                var root = document.documentElement;
                if (root) {
                  root.classList.remove('$removeClass');
                  root.classList.add('$addClass');
                }
                window.dispatchEvent(new Event('themechange'));
              } catch (e) {}
            })();
        """.trimIndent()
    }

    fun prepareStandaloneHtml(html: String, isDark: Boolean): PreparedHtml {
        val isGenUi = usesAntigravityTheme(html)
        val styleTag = "<style id=\"$STYLE_ELEMENT_ID\">\n${themeCssBody(isDark, RenderMode.STANDALONE, includeContainerTheme = isGenUi)}\n</style>"
        val viewportTag = if (viewportMetaRegex.containsMatchIn(html)) {
            ""
        } else {
            """<meta name="viewport" content="width=device-width, initial-scale=1.0, viewport-fit=cover">"""
        }
        var modified = if (isGenUi) applyHtmlRootThemeClass(html, isDark) else html
        val injection = listOf(STRICT_CSP_META_TAG, viewportTag, styleTag, CLIPBOARD_BRIDGE_SCRIPT_TAG).filter { it.isNotEmpty() }.joinToString("\n")
        val rootClass = if (isGenUi) (if (isDark) "dark" else "light") else null
        modified = injectIntoHead(modified, injection, rootClass)
        return PreparedHtml(html = modified, isGenerativeUi = isGenUi)
    }

    fun prepareInlineEmbedHtml(
        html: String,
        isDark: Boolean,
        viewportMeta: String,
        reporterScript: String
    ): String {
        val darkClass = if (isDark) "dark" else "light"
        val themeStyle = "<style id=\"$STYLE_ELEMENT_ID\">\n${themeCssBody(isDark, RenderMode.INLINE_EMBED, includeContainerTheme = true)}\n</style>"
        var modified = viewportMetaRegex.replace(html, "")
        modified = applyHtmlRootThemeClass(modified, isDark)
        val injection = listOf(STRICT_CSP_META_TAG, viewportMeta, themeStyle, CLIPBOARD_BRIDGE_SCRIPT_TAG, reporterScript).joinToString("\n")
        return injectIntoHead(modified, injection, darkClass)
    }

    private data class DocumentPrologueScan(
        val doctypeEnd: Int?,
        val htmlTagRange: IntRange?,
        val headTagRange: IntRange?
    )

    private fun isAsciiLetter(ch: Char): Boolean = ch in 'a'..'z' || ch in 'A'..'Z'
    private fun isTagNameBoundary(ch: Char): Boolean = ch.isWhitespace() || ch == '>' || ch == '/'

    private fun findTagEnd(html: String, startAfterName: Int): Int {
        var i = startAfterName
        val len = html.length
        var quote = '\u0000'
        while (i < len) {
            val ch = html[i]
            if (quote != '\u0000') {
                if (ch == quote) quote = '\u0000'
            } else {
                when (ch) {
                    '"', '\'' -> quote = ch
                    '>' -> return i
                }
            }
            i++
        }
        return -1
    }

    /**
     * Scans only the HTML5 document prologue (before `<head>`), skipping comments (`<!-- ... -->`),
     * CDATA sections, and declarations, and stopping as soon as any non-`<html>`/`<head>` element
     * (including raw-text tags `<script>`, `<style>`, `<title>`, `<textarea>`, or `<body>`/flow tags)
     * appears so fake `<head>` tags inside comments or raw-text tags can never trap CSP injection.
     */
    private fun scanDocumentPrologue(html: String): DocumentPrologueScan {
        val len = html.length
        var i = 0
        var doctypeEnd: Int? = null
        var htmlTagRange: IntRange? = null
        var headTagRange: IntRange? = null

        while (i < len) {
            val lt = html.indexOf('<', i)
            if (lt < 0 || lt + 1 >= len) break

            // Non-whitespace text before <head> implicitly opens <body> in HTML5; stop scanning so
            // CSP is prepended ahead of the text rather than injected into a later ignored <head>.
            var textPos = i
            while (textPos < lt) {
                val ch = html[textPos]
                if (!ch.isWhitespace() && !(textPos == 0 && ch == '\uFEFF')) {
                    return DocumentPrologueScan(
                        doctypeEnd = doctypeEnd,
                        htmlTagRange = htmlTagRange,
                        headTagRange = null
                    )
                }
                textPos++
            }

            // 1. HTML comment: <!-- ... --> or HTML5 bang-close <!-- ... --!> (plus abrupt <!--> / <!--->)
            if (html.startsWith("<!--", lt)) {
                if (lt + 4 < len && html[lt + 4] == '>') {
                    i = lt + 5
                    continue
                }
                if (lt + 5 < len && html[lt + 4] == '-' && html[lt + 5] == '>') {
                    i = lt + 6
                    continue
                }
                val closeStd = html.indexOf("-->", lt + 4)
                val closeBang = html.indexOf("--!>", lt + 4)
                val nextPos = when {
                    closeStd >= 0 && closeBang >= 0 -> if (closeBang < closeStd) closeBang + 4 else closeStd + 3
                    closeStd >= 0 -> closeStd + 3
                    closeBang >= 0 -> closeBang + 4
                    else -> len
                }
                i = nextPos
                continue
            }

            // 2. DOCTYPE declaration: <!DOCTYPE ...>
            // Per WHATWG HTML5 §13.2.5.58, '>' terminates DOCTYPE immediately even inside quotes.
            if (html.regionMatches(lt, "<!DOCTYPE", 0, 9, ignoreCase = true) &&
                (lt + 9 == len || isTagNameBoundary(html[lt + 9]))
            ) {
                val gt = html.indexOf('>', lt + 9)
                if (gt < 0) break
                if (doctypeEnd == null && htmlTagRange == null) {
                    doctypeEnd = gt + 1
                }
                i = gt + 1
                continue
            }

            // 3. Other declarations / bogus comments (<!..., <?..., including HTML5 non-foreign <![CDATA[...>)
            // In HTML5 prologue outside foreign content (SVG/MathML), bogus comments terminate at the FIRST '>'.
            val nextCh = html[lt + 1]
            if (nextCh == '!' || nextCh == '?') {
                val gt = html.indexOf('>', lt + 2)
                i = if (gt >= 0) gt + 1 else len
                continue
            }

            // 4. Stray closing tags </...> (e.g. `</head>` closes implicit <head> in HTML5 `before head` mode,
            // causing any later `<head>` to be ignored and its CSP `<meta>` dropped; stop scanning immediately).
            if (nextCh == '/') {
                break
            }

            // 6. Opening tag <tagName ...>
            // In HTML5, a `<` not followed by an ASCII letter, `!`, `?`, or `/` emits a literal `<`
            // character token that implicitly opens `<body>`, causing any later `<head>` and CSP `<meta>`
            // to be ignored. Stop scanning immediately so CSP is prepended before the token.
            if (!isAsciiLetter(nextCh)) {
                break
            }
            var nameEnd = lt + 1
            while (nameEnd < len &&
                (isAsciiLetter(html[nameEnd]) || html[nameEnd] in '0'..'9' || html[nameEnd] == '-' || html[nameEnd] == ':')
            ) {
                nameEnd++
            }
            if (nameEnd < len && !isTagNameBoundary(html[nameEnd])) {
                break
            }
            val tagName = html.substring(lt + 1, nameEnd).lowercase()
            val gt = findTagEnd(html, nameEnd)
            if (gt < 0) break

            when (tagName) {
                "html" -> {
                    if (htmlTagRange == null) {
                        htmlTagRange = lt..gt
                    }
                    i = gt + 1
                }
                "head" -> {
                    headTagRange = lt..gt
                    break
                }
                else -> {
                    // Any other tag (including <script>, <style>, <title>, <textarea>, <body>,
                    // <div>, etc.) implicitly opens head/body in HTML5; stop scanning so we inject
                    // <head> BEFORE this tag rather than matching anything inside or after it.
                    break
                }
            }
        }

        return DocumentPrologueScan(
            doctypeEnd = doctypeEnd,
            htmlTagRange = htmlTagRange,
            headTagRange = headTagRange
        )
    }

    private fun findImmediateCharsetMetaEnd(html: String, startPos: Int): Int? {
        var i = startPos
        val len = html.length
        while (i < len && html[i].isWhitespace()) i++
        if (!html.regionMatches(i, "<meta", 0, 5, ignoreCase = true)) return null
        if (i + 5 >= len || !html[i + 5].isWhitespace()) return null
        val gt = findTagEnd(html, i + 5)
        if (gt < 0) return null
        val tagText = html.substring(i, gt + 1)
        if (tagText.contains("http-equiv", ignoreCase = true)) return null
        return if (tagText.contains("charset", ignoreCase = true)) gt + 1 else null
    }

    /**
     * Safely sets `dark` or `light` ONLY on the real opening `<html ...>` tag (ignoring comments
     * and raw-text tags) without altering descendant `class="..."` attributes.
     */
    fun applyHtmlRootThemeClass(html: String, isDark: Boolean): String {
        val darkClass = if (isDark) "dark" else "light"
        val oppositeClass = if (isDark) "light" else "dark"
        val range = scanDocumentPrologue(html).htmlTagRange ?: return html
        val rawTag = html.substring(range.first, range.last + 1)
        if (rawTag.length < 6 || !rawTag.startsWith("<html", ignoreCase = true) || !rawTag.endsWith(">")) {
            return html
        }
        val attrs = rawTag.substring(5, rawTag.length - 1)
        val classMatch = classAttrRegex.find(attrs)
        val updatedTag = if (classMatch != null) {
            val prefix = classMatch.groupValues[1]
            val quote = classMatch.groupValues[2]
            val existing = classMatch.groupValues[3]
            val tokens = existing.split(Regex("\\s+")).filter { it.isNotEmpty() && it != oppositeClass && it != darkClass }
            val merged = (listOf(darkClass) + tokens).joinToString(" ")
            val newAttrs = attrs.replaceRange(classMatch.range, "$prefix$quote$merged$quote")
            "<html$newAttrs>"
        } else {
            "<html class=\"$darkClass\"$attrs>"
        }
        return html.replaceRange(range, updatedTag)
    }

    /**
     * Inserts [injection] at the beginning of the real `<head>` (after an immediate `<meta charset=...>`
     * tag if present, preserving HTML5 1024-byte charset prescan while remaining ahead of page
     * `<style>`/`<script>` tags). Skips HTML comments and stops before raw-text/body tags so
     * `<!-- <head> -->` or `<title><head></title>` cannot trap CSP injection.
     */
    fun injectIntoHead(html: String, injection: String, rootThemeClass: String?): String {
        val block = "\n$injection\n"
        val scan = scanDocumentPrologue(html)
        val headRange = scan.headTagRange
        if (headRange != null) {
            val headEnd = headRange.last + 1
            val insertPos = findImmediateCharsetMetaEnd(html, headEnd) ?: headEnd
            return html.substring(0, insertPos) + block + html.substring(insertPos)
        }
        val htmlRange = scan.htmlTagRange
        if (htmlRange != null) {
            val insertPos = htmlRange.last + 1
            return html.substring(0, insertPos) + "<head><meta charset=\"UTF-8\">$block</head>" + html.substring(insertPos)
        }
        val doctypeEnd = scan.doctypeEnd
        if (doctypeEnd != null) {
            return html.substring(0, doctypeEnd) + "<head>$block</head>" + html.substring(doctypeEnd)
        }
        val classAttr = if (!rootThemeClass.isNullOrBlank()) " class=\"$rootThemeClass\"" else ""
        return if (classAttr.isNotEmpty()) {
            "<!DOCTYPE html><html$classAttr><head><meta charset=\"UTF-8\">$block</head><body>$html</body></html>"
        } else {
            "<head>$block</head>$html"
        }
    }
}
