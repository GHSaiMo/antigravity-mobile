package com.antigravity.mobile.ui.components

import android.annotation.SuppressLint
import android.app.Activity
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.JavascriptInterface
import android.webkit.RenderProcessGoneDetail
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.filled.AddComment
import androidx.compose.material.icons.filled.ArrowUpward
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.FilterCenterFocus
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.OpenInBrowser
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.WifiOff
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.platform.LocalView
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.antigravity.mobile.data.model.GatewayMessageItem
import com.antigravity.mobile.data.model.RunningTaskItem
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.ConnectionManager
import com.antigravity.mobile.data.service.DesktopWorkbenchLoopbackProxy
import com.antigravity.mobile.data.service.DiagnosticLogStore
import com.antigravity.mobile.data.service.E2eeCrypto
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.InAppBrowserUtils
import com.antigravity.mobile.ui.util.WebViewSafety
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import java.io.ByteArrayInputStream
import java.net.URI
import java.util.Locale

data class SidecarPanelLaunch(
    val scopeSegment: String,
    val title: String,
    val relativeTargetPath: String,
    val rawSidecarUrl: String,
    val allowedPathPrefix: String = "/gateway/sidecar-ui/$scopeSegment",
    val displaySubtitle: String = scopeSegment,
    val isDevPreview: Boolean = false
)

data class OverviewDevPreviewItem(
    val id: String,
    val port: Int,
    val title: String,
    val displayHostPath: String,
    val url: String,
    val hmrLikely: Boolean = true
)

object DevPreviewUrlHelper {
    private val BLOCKED_PORTS = setOf(
        1080, 2375, 2376, 3306, 5432, 6379, 7890, 7891,
        9222, 9229, 10808, 10809, 11211, 11434, 27017, 50051
    )

    private val LOCALHOST_URL_REGEX = Regex(
        """https?://(?:localhost|127\.0\.0\.1|\[::1\]):(\d{4,5})(/[^\s\)\]"'<>`]*)?""",
        RegexOption.IGNORE_CASE
    )

    private val CLI_PORT_REGEX = Regex(
        """(?:--port(?:=|\s+)|-p\s+|PORT=|(?:localhost|127\.0\.0\.1):)(\d{4,5})\b""",
        RegexOption.IGNORE_CASE
    )

    fun isAllowedClientPort(port: Int): Boolean = port in 1024..65535 && port !in BLOCKED_PORTS

    fun isLocalhostDevUrl(rawUrl: String): Boolean {
        val uri = runCatching { URI(rawUrl.trim()) }.getOrNull() ?: return false
        val scheme = uri.scheme?.lowercase(Locale.US) ?: return false
        if (scheme != "http" && scheme != "https") return false
        val host = uri.host?.lowercase(Locale.US)?.trim('[', ']') ?: return false
        if (host != "localhost" && host != "127.0.0.1" && host != "::1") return false
        return isAllowedClientPort(uri.port)
    }

    fun buildLaunch(rawUrl: String, title: String? = null): SidecarPanelLaunch? {
        val clean = rawUrl.trim()
        if (!isLocalhostDevUrl(clean)) return null
        val uri = runCatching { URI(clean) }.getOrNull() ?: return null
        val port = uri.port
        val rawPath = uri.rawPath?.takeIf { it.isNotEmpty() } ?: "/"
        return buildLaunchForPort(
            port = port,
            path = rawPath,
            rawQuery = uri.rawQuery,
            rawFragment = uri.rawFragment,
            title = title
        )
    }

    fun buildLaunchForPort(
        port: Int,
        path: String = "/",
        rawQuery: String? = null,
        rawFragment: String? = null,
        title: String? = null
    ): SidecarPanelLaunch? {
        if (!isAllowedClientPort(port)) return null
        val cleanPath = if (path.startsWith("/")) path else "/$path"
        val lowerPath = cleanPath.lowercase(Locale.US)
        if (cleanPath.contains("..") || cleanPath.contains("//") || cleanPath.contains("\\") ||
            cleanPath.contains("\r") || cleanPath.contains("\n") || cleanPath.contains("\u0000") ||
            lowerPath.contains("%2e") || lowerPath.contains("%2f") ||
            lowerPath.contains("%5c") || lowerPath.contains("%00")
        ) {
            return null
        }
        val scopePrefix = "/gateway/dev-preview/$port"
        val queryPart = rawQuery?.takeIf { it.isNotEmpty() }?.let { "?$it" }.orEmpty()
        val fragmentPart = rawFragment?.takeIf { it.isNotEmpty() }?.let { "#$it" }.orEmpty()
        val relTarget = "$scopePrefix$cleanPath$queryPart$fragmentPart"
        if (!DesktopWorkbenchLoopbackProxy.isPathAllowedByScope(relTarget, scopePrefix)) {
            return null
        }
        val displaySub = if (cleanPath == "/") "" else cleanPath
        val hostPath = "localhost:$port$displaySub"
        val resolvedTitle = title?.trim()?.takeIf { it.isNotEmpty() } ?: hostPath
        return SidecarPanelLaunch(
            scopeSegment = port.toString(),
            title = resolvedTitle,
            relativeTargetPath = relTarget,
            rawSidecarUrl = "http://localhost:$port$cleanPath$queryPart$fragmentPart",
            allowedPathPrefix = scopePrefix,
            displaySubtitle = hostPath,
            isDevPreview = true
        )
    }

    fun extractPorts(texts: List<String>): List<Int> {
        val out = LinkedHashSet<Int>()
        for (text in texts) {
            if (text.isBlank()) continue
            CLI_PORT_REGEX.findAll(text).forEach { m ->
                val p = m.groupValues.getOrNull(1)?.toIntOrNull() ?: return@forEach
                if (isAllowedClientPort(p)) out.add(p)
            }
        }
        return out.sorted()
    }

    fun extractOverviewDevPreviewLinks(
        messages: List<GatewayMessageItem>,
        runningTasks: List<RunningTaskItem>,
        maxCount: Int = 5
    ): List<OverviewDevPreviewItem> {
        if (maxCount <= 0) return emptyList()
        val seenPorts = HashSet<Int>()
        val results = mutableListOf<OverviewDevPreviewItem>()

        for (i in messages.lastIndex downTo 0) {
            val rawText = messages[i].text.ifBlank { messages[i].content }
            if (rawText.isBlank()) continue
            if (!rawText.contains("localhost:", ignoreCase = true) &&
                !rawText.contains("127.0.0.1:") &&
                !rawText.contains("[::1]:")
            ) continue
            val matches = LOCALHOST_URL_REGEX.findAll(rawText).toList()
            for (m in matches.asReversed()) {
                val rawMatch = m.value.trimEnd('.', ',', ';', ':', '!', '?', ')')
                val port = m.groupValues.getOrNull(1)?.toIntOrNull() ?: continue
                if (!isAllowedClientPort(port) || !seenPorts.add(port)) continue
                val launch = buildLaunch(rawMatch) ?: continue
                results.add(
                    OverviewDevPreviewItem(
                        id = "dev-port-$port",
                        port = port,
                        title = "实时预览本地页面".loc,
                        displayHostPath = launch.displaySubtitle,
                        url = launch.rawSidecarUrl,
                        hmrLikely = port in setOf(3000, 3001, 4321, 5173, 5174, 8080)
                    )
                )
                if (results.size >= maxCount) return results
            }
        }

        for (task in runningTasks) {
            val combined = "${task.commandLine.orEmpty()} ${task.toolSummary.orEmpty()}"
            for (port in extractPorts(listOf(combined))) {
                if (!seenPorts.add(port)) continue
                val title = task.toolSummary?.trim()?.takeIf { it.isNotEmpty() } ?: "实时预览本地页面".loc
                results.add(
                    OverviewDevPreviewItem(
                        id = "dev-port-$port",
                        port = port,
                        title = title,
                        displayHostPath = "localhost:$port",
                        url = "http://localhost:$port/",
                        hmrLikely = true
                    )
                )
                if (results.size >= maxCount) return results
            }
        }
        return results
    }
}

data class OverviewSidecarLinkItem(
    val id: String,
    val sidecarId: String,
    val label: String,
    val url: String,
    val displayPath: String
)

object SidecarUrlHelper {
    val RESERVED_BUILTIN_IDS = setOf(
        "swarm", "swarm_board", "dashboard", "automations", "sidecars", "schedule", "schedules"
    )

    private val FENCE_REGEX = Regex("```[\\s\\S]*?```")
    private val INLINE_CODE_REGEX = Regex("`[^`\\n]+`")
    private val MD_LINK_REGEX = Regex("\\[([^\\]\\n]{1,80})\\]\\((sidecar://[^\\s)\\\"'<>]+)\\)")

    /**
     * Parses and validates a `sidecar://` URI into a scoped `/gateway/sidecar-ui/<scopeSegment>...`
     * launch spec, delegating traversal and query-parameter sanitization to [buildSafeSidecarGatewayUrl].
     */
    fun buildLaunch(
        rawSidecarUrl: String,
        title: String? = null,
        cascadeId: String? = null,
        isDraft: Boolean = false,
        isDarkTheme: Boolean = true
    ): SidecarPanelLaunch? {
        val cleanRaw = rawSidecarUrl.trim()
        if (!cleanRaw.startsWith("sidecar://", ignoreCase = true)) return null
        val cleanCascade = cascadeId?.trim()
            ?.takeIf { !isDraft && it.isNotEmpty() && !it.startsWith("local_draft_") && !it.startsWith("draft_") }
        val safeAbsolute = buildSafeSidecarGatewayUrl(
            baseUrl = "https://sidecar.invalid",
            rawSidecarUrl = cleanRaw,
            ticket = null,
            mgyCascade = cleanCascade,
            mgyTheme = if (isDarkTheme) "dark" else "light"
        ) ?: return null

        val parsed = runCatching { URI(safeAbsolute) }.getOrNull() ?: return null
        val rawPath = parsed.rawPath?.takeIf { it.startsWith("/gateway/sidecar-ui/") } ?: return null
        val afterPrefix = rawPath.removePrefix("/gateway/sidecar-ui/")
        val scopeSegment = afterPrefix.substringBefore('/').trim()
        if (scopeSegment.isEmpty()) return null

        val normalizedPath = if (afterPrefix == scopeSegment) "$rawPath/" else rawPath
        val queryPart = parsed.rawQuery?.takeIf { it.isNotEmpty() }?.let { "?$it" }.orEmpty()
        val fragmentPart = parsed.rawFragment?.takeIf { it.isNotEmpty() }?.let { "#$it" }.orEmpty()
        val relativeTarget = "$normalizedPath$queryPart$fragmentPart"

        if (!DesktopWorkbenchLoopbackProxy.isPathAllowedByScope(relativeTarget, "/gateway/sidecar-ui/$scopeSegment")) {
            return null
        }

        val displayFallback = afterPrefix.trim('/').ifBlank { scopeSegment }
        val resolvedTitle = title?.trim()?.takeIf { it.isNotEmpty() } ?: displayFallback
        return SidecarPanelLaunch(
            scopeSegment = scopeSegment,
            title = resolvedTitle,
            relativeTargetPath = relativeTarget,
            rawSidecarUrl = cleanRaw
        )
    }

    fun buildLaunchForSidecarId(
        sidecarId: String,
        title: String? = null,
        cascadeId: String? = null,
        isDraft: Boolean = false,
        isDarkTheme: Boolean = true
    ): SidecarPanelLaunch? {
        val cleanId = sidecarId.trim().trim('/')
        if (cleanId.isEmpty()) return null
        return buildLaunch(
            rawSidecarUrl = "sidecar://$cleanId/",
            title = title,
            cascadeId = cascadeId,
            isDraft = isDraft,
            isDarkTheme = isDarkTheme
        )
    }

    /**
     * Scans in-memory Agent messages in reverse chronological order for valid non-builtin `sidecar://` links.
     * Skips fenced code blocks and inline code spans, deduplicates by `scopeSegment` (latest wins), and caps at [maxCount].
     */
    fun extractOverviewSidecarLinks(
        messages: List<GatewayMessageItem>,
        maxCount: Int = 5
    ): List<OverviewSidecarLinkItem> {
        if (messages.isEmpty() || maxCount <= 0) return emptyList()
        val seenIds = HashSet<String>()
        val results = mutableListOf<OverviewSidecarLinkItem>()
        for (i in messages.lastIndex downTo 0) {
            val msg = messages[i]
            if (!msg.isAgent) continue
            val rawText = msg.text.ifBlank { msg.content }
            if (rawText.isBlank() || !rawText.contains("sidecar://", ignoreCase = true)) continue
            val cleaned = INLINE_CODE_REGEX.replace(FENCE_REGEX.replace(rawText, ""), "")
            val matches = MD_LINK_REGEX.findAll(cleaned).toList()
            for (m in matches.asReversed()) {
                val rawLabel = m.groupValues[1].trim()
                val rawUrl = m.groupValues[2].trim()
                val launch = buildLaunch(rawSidecarUrl = rawUrl, title = rawLabel) ?: continue
                val lowerScope = launch.scopeSegment.lowercase(Locale.US)
                if (lowerScope in RESERVED_BUILTIN_IDS || !seenIds.add(lowerScope)) continue
                val displayPath = displayPathSummary(rawUrl, launch.scopeSegment)
                results.add(
                    OverviewSidecarLinkItem(
                        id = lowerScope,
                        sidecarId = launch.scopeSegment,
                        label = rawLabel.ifBlank { launch.scopeSegment },
                        url = rawUrl,
                        displayPath = displayPath
                    )
                )
                if (results.size >= maxCount) return results
            }
        }
        return results
    }

    private fun displayPathSummary(rawUrl: String, fallback: String): String {
        val stripped = rawUrl.substring("sidecar://".length)
        val noFrag = stripped.substringBefore('#')
        val noQuery = noFrag.substringBefore('?').trim('/')
        return noQuery.ifBlank { fallback }
    }

    /**
     * Appends a query parameter to `baseUrl + relativeTarget` while placing it strictly before
     * any `#fragment`, so authentication tickets reach the gateway instead of being trapped in
     * a client-only URL hash.
     */
    internal fun appendQueryParamPreservingFragment(
        baseUrl: String,
        relativeTarget: String,
        key: String,
        value: String?
    ): String {
        val cleanBase = baseUrl.trim().trimEnd('/')
        val cleanTarget = relativeTarget.trim()
        val cleanVal = value?.trim().orEmpty()
        if (cleanVal.isEmpty()) return "$cleanBase$cleanTarget"
        val hashIdx = cleanTarget.indexOf('#')
        val pathAndQuery = if (hashIdx >= 0) cleanTarget.substring(0, hashIdx) else cleanTarget
        val fragment = if (hashIdx >= 0) cleanTarget.substring(hashIdx) else ""
        val sep = if (pathAndQuery.contains('?')) "&" else "?"
        val encodedVal = java.net.URLEncoder.encode(cleanVal, "UTF-8").replace("+", "%20")
        return "$cleanBase$pathAndQuery$sep$key=$encodedVal$fragment"
    }
}

private fun isSidecarSubresourceAllowed(scheme: String?): Boolean {
    return when (scheme?.lowercase(Locale.US)) {
        "http", "https", "about", "blob", "data" -> true
        else -> false
    }
}

data class DevPreviewSelectedElement(
    val summary: String,
    val tag: String,
    val selector: String,
    val domPath: String,
    val component: String,
    val pagePath: String,
    val width: Int,
    val height: Int,
    val viewportWidth: Int,
    val viewportHeight: Int,
    val text: String,
    val styles: String,
    val html: String,
    val canSelectParent: Boolean
) {
    fun formattedQuote(portLabel: String): String {
        val cleanPath = pagePath.ifBlank { "/" }
        val hostLine = if (cleanPath == "/") "localhost:$portLabel" else "localhost:$portLabel$cleanPath"
        val headerTag = "[网页元素]".loc
        val lines = mutableListOf<String>()
        if (viewportWidth > 0 && viewportHeight > 0) {
            lines.add("$headerTag $hostLine (${viewportWidth}×${viewportHeight})")
        } else {
            lines.add("$headerTag $hostLine")
        }
        val sizePart = if (width > 0 || height > 0) " (${width}×${height})" else ""
        lines.add("${"元素:".loc} $summary$sizePart")
        if (component.isNotBlank()) lines.add("${"组件:".loc} $component")
        if (selector.isNotBlank()) lines.add("${"选择器:".loc} $selector")
        if (domPath.isNotBlank() && domPath != selector) lines.add("${"路径:".loc} $domPath")
        if (text.isNotBlank()) lines.add("${"文本:".loc} $text")
        if (styles.isNotBlank()) lines.add("${"样式:".loc} $styles")
        if (html.isNotBlank()) lines.add("HTML: $html")
        return lines.joinToString("\n")
    }
}

internal object DevPreviewElementPickerJs {
    const val BRIDGE_NAME = "MgyDevPreviewPicker"
    internal const val MAX_BRIDGE_PAYLOAD_CHARS = 16_384

    internal sealed interface ParsedElementEvent {
        data object Cleared : ParsedElementEvent
        data class Selected(val element: DevPreviewSelectedElement) : ParsedElementEvent
    }

    internal fun parseElementEvent(jsonStr: String?): ParsedElementEvent? {
        if (jsonStr.isNullOrBlank() || jsonStr.length > MAX_BRIDGE_PAYLOAD_CHARS) return null
        return runCatching {
            val obj = Json.parseToJsonElement(jsonStr).jsonObject
            fun str(key: String, default: String = ""): String =
                obj[key]?.jsonPrimitive?.contentOrNull ?: default
            fun int(key: String, default: Int = 0): Int =
                obj[key]?.jsonPrimitive?.intOrNull ?: default
            fun bool(key: String, default: Boolean = false): Boolean =
                obj[key]?.jsonPrimitive?.booleanOrNull ?: default

            when (str("event")) {
                "cleared" -> ParsedElementEvent.Cleared
                "selected" -> {
                    val summary = str("summary").trim().take(80)
                    if (summary.isEmpty()) {
                        null
                    } else {
                        ParsedElementEvent.Selected(
                            DevPreviewSelectedElement(
                                summary = summary,
                                tag = str("tag").take(32),
                                selector = str("selector").take(240),
                                domPath = str("domPath").take(240),
                                component = str("component").take(140),
                                pagePath = str("pagePath", "/").take(160),
                                width = int("width", 0),
                                height = int("height", 0),
                                viewportWidth = int("viewportWidth", 0),
                                viewportHeight = int("viewportHeight", 0),
                                text = str("text").take(160),
                                styles = str("styles").take(320),
                                html = str("html").take(540),
                                canSelectParent = bool("canSelectParent", false)
                            )
                        )
                    }
                }
                else -> null
            }
        }.getOrNull()
    }

    val INSTALL_SCRIPT: String = """
        (function(){
          if (window.__MGY_EL_PICKER__) return;
          var OVERLAY_ATTR = 'data-mgy-el-picker';
          var SENSITIVE_RE = /pass(word|wd)|secret|token|otp|cvv|cvc|credit|card/i;
          var active = false;
          var selectedEl = null;
          var boxEl = null;
          var labelEl = null;
          var touchStartX = 0, touchStartY = 0, touchMoved = false, suppressClickUntil = 0;

          function ensureOverlay() {
            if (!boxEl || !boxEl.isConnected) {
              boxEl = document.createElement('div');
              boxEl.setAttribute(OVERLAY_ATTR, '1');
              boxEl.style.cssText = 'position:fixed;pointer-events:none;z-index:2147483647;border:2px solid #6366F1;background:rgba(99,102,241,0.14);border-radius:4px;box-sizing:border-box;display:none;transition:all 80ms ease-out;';
              (document.documentElement || document.body).appendChild(boxEl);
            }
            if (!labelEl || !labelEl.isConnected) {
              labelEl = document.createElement('div');
              labelEl.setAttribute(OVERLAY_ATTR, '1');
              labelEl.style.cssText = 'position:fixed;pointer-events:none;z-index:2147483647;background:#4F46E5;color:#FFFFFF;font:600 11px/1.3 ui-monospace,SFMono-Regular,Menlo,monospace;padding:3px 7px;border-radius:6px;white-space:nowrap;max-width:85vw;overflow:hidden;text-overflow:ellipsis;box-shadow:0 4px 12px rgba(0,0,0,0.28);display:none;';
              (document.documentElement || document.body).appendChild(labelEl);
            }
          }

          function hideOverlay() {
            if (boxEl) boxEl.style.display = 'none';
            if (labelEl) labelEl.style.display = 'none';
          }

          function isOwnOverlay(el) {
            return !!(el && el.nodeType === 1 && (el.getAttribute(OVERLAY_ATTR) === '1' || (el.closest && el.closest('[' + OVERLAY_ATTR + '="1"]'))));
          }

          function deepElementFromPoint(x, y) {
            var root = document;
            var el = null;
            for (var depth = 0; depth < 12; depth++) {
              var hit = root.elementFromPoint ? root.elementFromPoint(x, y) : null;
              if (!hit || hit === el) break;
              if (isOwnOverlay(hit)) break;
              el = hit;
              if (el.shadowRoot && el.shadowRoot.elementFromPoint) {
                root = el.shadowRoot;
              } else {
                break;
              }
            }
            return el;
          }

          function cleanClassList(el) {
            if (!el || !el.classList) return [];
            var out = [];
            for (var i = 0; i < el.classList.length && out.length < 3; i++) {
              var c = el.classList[i];
              if (c && c.length <= 40 && !/^mgy-/.test(c)) out.push(c);
            }
            return out;
          }

          function shortLabel(el) {
            if (!el || el.nodeType !== 1) return '';
            var tag = el.tagName.toLowerCase();
            if (el.id) return tag + '#' + el.id.slice(0, 32);
            var cls = cleanClassList(el);
            if (cls.length) return tag + '.' + cls.slice(0, 2).join('.');
            return tag;
          }

          function cssEscapeSafe(v) {
            if (typeof CSS !== 'undefined' && typeof CSS.escape === 'function') return CSS.escape(v);
            return String(v).replace(/([^a-zA-Z0-9_-])/g, '\\' + '$1');
          }

          function buildSelector(el) {
            if (!el || el.nodeType !== 1) return '';
            if (el.id) {
              var idSel = '#' + cssEscapeSafe(el.id);
              try { if (document.querySelectorAll(idSel).length === 1) return idSel; } catch (_) {}
            }
            var testId = el.getAttribute && (el.getAttribute('data-testid') || el.getAttribute('data-test-id'));
            if (testId) {
              var tSel = '[data-testid="' + String(testId).replace(/"/g, '\\"') + '"]';
              try { if (document.querySelectorAll(tSel).length === 1) return tSel; } catch (_) {}
            }
            var parts = [];
            var cur = el;
            var steps = 0;
            while (cur && cur.nodeType === 1 && cur !== document.body && cur !== document.documentElement && steps < 5) {
              var tag = cur.tagName.toLowerCase();
              if (cur.id) {
                parts.unshift(tag + '#' + cssEscapeSafe(cur.id));
                break;
              }
              var seg = tag;
              var cls = cleanClassList(cur);
              if (cls.length) seg += '.' + cls.slice(0, 2).map(cssEscapeSafe).join('.');
              var parent = cur.parentElement;
              if (parent) {
                var same = 0, idx = 0;
                for (var i = 0; i < parent.children.length; i++) {
                  if (parent.children[i].tagName === cur.tagName) {
                    same++;
                    if (parent.children[i] === cur) idx = same;
                  }
                }
                if (same > 1 && idx > 0) seg += ':nth-of-type(' + idx + ')';
              }
              parts.unshift(seg);
              cur = parent;
              steps++;
            }
            return parts.join(' > ');
          }

          function buildDomPath(el) {
            var parts = [];
            var cur = el;
            var steps = 0;
            while (cur && cur.nodeType === 1 && cur !== document.documentElement && steps < 5) {
              parts.unshift(shortLabel(cur));
              cur = cur.parentElement;
              steps++;
            }
            return parts.join(' > ');
          }

          function detectComponentHint(el) {
            try {
              var astroFile = el.getAttribute && (el.getAttribute('data-astro-source-file') || el.getAttribute('data-source') || el.getAttribute('data-component'));
              if (astroFile) {
                var loc = el.getAttribute('data-astro-source-loc') || '';
                return loc ? (astroFile + ':' + loc) : astroFile;
              }
              if (el.__svelte_meta && el.__svelte_meta.loc) {
                var sl = el.__svelte_meta.loc;
                return (sl.file || 'Svelte') + (sl.line ? (':' + sl.line) : '');
              }
              var vueComp = el.__vueParentComponent;
              if (vueComp && vueComp.type) {
                var vName = vueComp.type.name || vueComp.type.__name || '';
                var vFile = vueComp.type.__file || '';
                if (vName && vFile) return vName + ' (' + vFile + ')';
                if (vFile) return vFile;
                if (vName) return vName;
              }
              var keys = Object.keys(el);
              for (var i = 0; i < keys.length; i++) {
                var k = keys[i];
                if (k.indexOf('__reactFiber') === 0 || k.indexOf('__reactInternalInstance') === 0) {
                  var fiber = el[k];
                  var guard = 0, name = '', src = null;
                  while (fiber && guard < 20) {
                    if (!src && fiber._debugSource && fiber._debugSource.fileName) src = fiber._debugSource;
                    if (!name && fiber.type && typeof fiber.type !== 'string') {
                      var fn = fiber.type.displayName || fiber.type.name || '';
                      if (fn && !/^(Fragment|Provider|Consumer|Suspense|ForwardRef|Memo)$/i.test(fn)) name = fn;
                    }
                    if (name && src) break;
                    fiber = fiber._debugOwner || fiber.return;
                    guard++;
                  }
                  if (src) {
                    var shortFile = String(src.fileName).replace(/^.*?\/(src|app|pages|components)\//, '$1/');
                    var locStr = shortFile + (src.lineNumber ? (':' + src.lineNumber) : '');
                    return name ? (name + ' (' + locStr + ')') : locStr;
                  }
                  if (name) return name;
                  break;
                }
              }
            } catch (_) {}
            return '';
          }

          function isSensitiveInput(el) {
            if (!el || el.nodeType !== 1) return false;
            var tag = el.tagName.toLowerCase();
            if (tag === 'input' || tag === 'textarea') {
              var typ = String(el.getAttribute('type') || '').toLowerCase();
              if (typ === 'password') return true;
              var meta = [el.getAttribute('name'), el.id, el.getAttribute('autocomplete'), el.getAttribute('aria-label')].join(' ');
              if (SENSITIVE_RE.test(meta)) return true;
            }
            return false;
          }

          function extractText(el) {
            if (!el || el.nodeType !== 1) return '';
            if (isSensitiveInput(el)) return '[redacted]';
            var raw = (el.innerText || el.textContent || el.getAttribute('aria-label') || el.getAttribute('placeholder') || el.getAttribute('alt') || '').replace(/\s+/g, ' ').trim();
            return raw.length > 140 ? (raw.slice(0, 140) + '…') : raw;
          }

          function extractOuterHTML(el) {
            if (!el || el.nodeType !== 1) return '';
            try {
              var clone = el.cloneNode(true);
              var inputs = clone.querySelectorAll ? clone.querySelectorAll('input,textarea') : [];
              if (isSensitiveInput(clone)) {
                clone.removeAttribute('value');
                if ('value' in clone) clone.value = '';
              }
              for (var i = 0; i < inputs.length; i++) {
                if (isSensitiveInput(inputs[i])) {
                  inputs[i].removeAttribute('value');
                  inputs[i].setAttribute('value', '[redacted]');
                }
              }
              var s = String(clone.outerHTML || '').replace(/\s+/g, ' ').trim();
              return s.length > 500 ? (s.slice(0, 500) + '…') : s;
            } catch (_) {
              return '';
            }
          }

          function extractStyles(el) {
            try {
              var cs = window.getComputedStyle(el);
              if (!cs) return '';
              var pairs = [];
              if (cs.display) pairs.push('display: ' + cs.display);
              if (cs.fontSize) pairs.push('font-size: ' + cs.fontSize);
              if (cs.color) pairs.push('color: ' + cs.color);
              if (cs.backgroundColor && cs.backgroundColor !== 'rgba(0, 0, 0, 0)' && cs.backgroundColor !== 'transparent') {
                pairs.push('background: ' + cs.backgroundColor);
              }
              if (cs.padding && cs.padding !== '0px') pairs.push('padding: ' + cs.padding);
              if (cs.borderRadius && cs.borderRadius !== '0px') pairs.push('border-radius: ' + cs.borderRadius);
              return pairs.join('; ');
            } catch (_) {
              return '';
            }
          }

          function virtualPagePath() {
            var lp = location.pathname || '/';
            var m = lp.match(/^\/gateway\/dev-preview\/\d+(\/.*)?$/);
            var vp = m ? (m[1] || '/') : lp;
            return vp + (location.search || '');
          }

          function getParentCandidate(el) {
            if (!el) return null;
            if (el.parentElement && el.parentElement !== document.body && el.parentElement !== document.documentElement) {
              return el.parentElement;
            }
            var rn = el.getRootNode ? el.getRootNode() : null;
            if (rn && rn.host && rn.host !== document.body && rn.host !== document.documentElement) {
              return rn.host;
            }
            return null;
          }

          function updateOverlayPosition() {
            if (!active || !selectedEl || !selectedEl.isConnected) {
              hideOverlay();
              return;
            }
            ensureOverlay();
            var r = selectedEl.getBoundingClientRect();
            boxEl.style.display = 'block';
            boxEl.style.left = Math.max(0, r.left) + 'px';
            boxEl.style.top = Math.max(0, r.top) + 'px';
            boxEl.style.width = Math.max(4, r.width) + 'px';
            boxEl.style.height = Math.max(4, r.height) + 'px';

            labelEl.textContent = shortLabel(selectedEl) + ' · ' + Math.round(r.width) + '×' + Math.round(r.height);
            labelEl.style.display = 'block';
            var topPos = r.top - 26;
            if (topPos < 6) topPos = Math.min(window.innerHeight - 28, r.bottom + 6);
            labelEl.style.left = Math.max(6, Math.min(window.innerWidth - 160, r.left)) + 'px';
            labelEl.style.top = Math.max(6, topPos) + 'px';
          }

          function postToHost(payload) {
            try {
              if (window.MgyDevPreviewPicker && typeof window.MgyDevPreviewPicker.onElementEvent === 'function') {
                window.MgyDevPreviewPicker.onElementEvent(JSON.stringify(payload));
              }
            } catch (_) {}
          }

          function emitSelection(el) {
            if (!el || !el.isConnected || el === document.body || el === document.documentElement) {
              selectedEl = null;
              hideOverlay();
              postToHost({ event: 'cleared' });
              return;
            }
            selectedEl = el;
            updateOverlayPosition();
            var r = el.getBoundingClientRect();
            postToHost({
              event: 'selected',
              summary: shortLabel(el),
              tag: el.tagName.toLowerCase(),
              selector: buildSelector(el),
              domPath: buildDomPath(el),
              component: detectComponentHint(el),
              pagePath: virtualPagePath(),
              width: Math.round(r.width),
              height: Math.round(r.height),
              viewportWidth: Math.round(window.innerWidth || 0),
              viewportHeight: Math.round(window.innerHeight || 0),
              text: extractText(el),
              styles: extractStyles(el),
              html: extractOuterHTML(el),
              canSelectParent: !!getParentCandidate(el)
            });
          }

          function onTouchStart(e) {
            if (!active || !e.touches || e.touches.length !== 1) return;
            touchStartX = e.touches[0].clientX;
            touchStartY = e.touches[0].clientY;
            touchMoved = false;
          }

          function onTouchMove(e) {
            if (!active || !e.touches || e.touches.length !== 1) return;
            if (Math.abs(e.touches[0].clientX - touchStartX) > 8 || Math.abs(e.touches[0].clientY - touchStartY) > 8) {
              touchMoved = true;
            }
          }

          function onTouchEnd(e) {
            if (!active || touchMoved) return;
            if (!e.changedTouches || e.changedTouches.length !== 1) return;
            var t = e.changedTouches[0];
            if (Math.abs(t.clientX - touchStartX) > 8 || Math.abs(t.clientY - touchStartY) > 8) return;
            e.preventDefault();
            e.stopPropagation();
            e.stopImmediatePropagation();
            suppressClickUntil = Date.now() + 450;
            var hit = deepElementFromPoint(t.clientX, t.clientY);
            if (hit) emitSelection(hit);
          }

          function onClickCapture(e) {
            if (!active) return;
            e.preventDefault();
            e.stopPropagation();
            e.stopImmediatePropagation();
            if (Date.now() < suppressClickUntil) return;
            var hit = deepElementFromPoint(e.clientX, e.clientY);
            if (hit) emitSelection(hit);
          }

          function onScrollOrResize() {
            if (active && selectedEl) updateOverlayPosition();
          }

          function attachListeners() {
            document.addEventListener('touchstart', onTouchStart, { capture: true, passive: true });
            document.addEventListener('touchmove', onTouchMove, { capture: true, passive: true });
            document.addEventListener('touchend', onTouchEnd, { capture: true, passive: false });
            document.addEventListener('click', onClickCapture, true);
            window.addEventListener('scroll', onScrollOrResize, true);
            window.addEventListener('resize', onScrollOrResize, true);
          }

          function detachListeners() {
            document.removeEventListener('touchstart', onTouchStart, true);
            document.removeEventListener('touchmove', onTouchMove, true);
            document.removeEventListener('touchend', onTouchEnd, true);
            document.removeEventListener('click', onClickCapture, true);
            window.removeEventListener('scroll', onScrollOrResize, true);
            window.removeEventListener('resize', onScrollOrResize, true);
          }

          window.__MGY_EL_PICKER__ = {
            setActive: function(flag) {
              var next = !!flag;
              if (next === active) return;
              active = next;
              if (active) {
                ensureOverlay();
                attachListeners();
              } else {
                detachListeners();
                selectedEl = null;
                hideOverlay();
              }
            },
            selectParent: function() {
              if (!active || !selectedEl) return;
              var parent = getParentCandidate(selectedEl);
              if (parent) emitSelection(parent);
            },
            clearSelection: function() {
              selectedEl = null;
              hideOverlay();
            }
          };
        })();
    """.trimIndent()
}

@SuppressLint("SetJavaScriptEnabled")
@Composable
fun SidecarBrowserDialog(
    launch: SidecarPanelLaunch,
    apiClient: ApiClient,
    onDismiss: () -> Unit,
    onAddElementQuote: ((String) -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val prefs = remember { PreferencesManager.shared(context.applicationContext) }

    val isRelayMode = remember(apiClient.currentBaseUrl) {
        val host = ConnectionManager.extractHost(apiClient.currentBaseUrl.orEmpty())
        host.isNotEmpty() && E2eeCrypto.isRelayHost(host)
    }

    val proxy = remember(launch.allowedPathPrefix, launch.isDevPreview) {
        DesktopWorkbenchLoopbackProxy(
            apiClient = apiClient,
            prefs = prefs,
            connectionManager = apiClient.connectionManager,
            allowedPathPrefix = if (launch.isDevPreview) null else launch.allowedPathPrefix,
            upstreamMountPrefix = if (launch.isDevPreview) launch.allowedPathPrefix else null,
            injectDesktopCookies = false,
            onDiagnosticEvent = if (launch.isDevPreview) {
                { level, msg ->
                    DiagnosticLogStore.record(
                        tag = "DevPreview",
                        message = "port=${launch.scopeSegment} $msg",
                        level = level
                    )
                }
            } else {
                null
            }
        )
    }

    val initialLoadTarget = remember(launch) {
        if (launch.isDevPreview) {
            DesktopWorkbenchLoopbackProxy.stripMountPrefixFromLocation(
                launch.relativeTargetPath,
                launch.allowedPathPrefix
            ).let { if (it.startsWith("/")) it else "/" }
        } else {
            launch.relativeTargetPath
        }
    }

    var pageTitle by remember(launch) { mutableStateOf(launch.title) }
    var canGoBack by remember { mutableStateOf(false) }
    var canGoForward by remember { mutableStateOf(false) }
    var isLoading by remember { mutableStateOf(true) }
    var progress by remember { mutableStateOf(0.1f) }
    var errorMessage by remember { mutableStateOf<String?>(null) }
    var lastRelativeTarget by remember(launch) { mutableStateOf(initialLoadTarget) }
    val consoleErrorCount = remember(launch) { java.util.concurrent.atomic.AtomicInteger(0) }
    val emptyDomCheckCount = remember(launch) { java.util.concurrent.atomic.AtomicInteger(0) }
    var emptyDomProbeRunnable by remember(launch) { mutableStateOf<Runnable?>(null) }
    var bootstrapUrlToLoad by remember(launch) { mutableStateOf<String?>(null) }
    var webViewRef by remember { mutableStateOf<WebView?>(null) }
    var webViewGeneration by remember(launch) { mutableIntStateOf(0) }
    val isDialogDisposed = remember(proxy) { java.util.concurrent.atomic.AtomicBoolean(false) }
    var pendingFileCallback by remember { mutableStateOf<ValueCallback<Array<Uri>>?>(null) }
    var isElementPickerActive by remember(launch) { mutableStateOf(false) }
    var selectedElement by remember(launch) { mutableStateOf<DevPreviewSelectedElement?>(null) }
    val isPickerActiveRef = rememberUpdatedState(isElementPickerActive)
    val mainHandler = remember { Handler(Looper.getMainLooper()) }

    fun releaseCurrentWebView(target: WebView? = webViewRef) {
        val wv = target ?: return
        if (webViewRef === wv) {
            webViewRef = null
        }
        val bridgeNames = if (launch.isDevPreview) listOf(DevPreviewElementPickerJs.BRIDGE_NAME) else emptyList()
        WebViewSafety.releaseSafeWebView(wv, bridgeNames)
    }

    fun syncPickerToWebView(active: Boolean, targetWv: WebView? = webViewRef) {
        if (!launch.isDevPreview || targetWv == null || isDialogDisposed.get()) return
        val script = "${DevPreviewElementPickerJs.INSTALL_SCRIPT}\nwindow.__MGY_EL_PICKER__ && window.__MGY_EL_PICKER__.setActive(${if (active) "true" else "false"});"
        targetWv.evaluateJavascript(script, null)
    }

    val pickerBridge = remember(launch, proxy) {
        object {
            @JavascriptInterface
            fun onElementEvent(jsonStr: String?) {
                if (isDialogDisposed.get()) return
                val parsed = DevPreviewElementPickerJs.parseElementEvent(jsonStr) ?: return
                mainHandler.post {
                    if (isDialogDisposed.get() || !isPickerActiveRef.value) return@post
                    if (!proxy.isOwnOrigin(webViewRef?.url)) return@post
                    when (parsed) {
                        DevPreviewElementPickerJs.ParsedElementEvent.Cleared -> selectedElement = null
                        is DevPreviewElementPickerJs.ParsedElementEvent.Selected -> selectedElement = parsed.element
                    }
                }
            }
        }
    }

    val filePickerLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.StartActivityForResult()
    ) { result ->
        val cb = pendingFileCallback
        pendingFileCallback = null
        if (cb == null) return@rememberLauncherForActivityResult
        if (result.resultCode != Activity.RESULT_OK || result.data == null) {
            cb.onReceiveValue(null)
            return@rememberLauncherForActivityResult
        }
        val uris = extractSidecarFilePickerUris(result.data)
        cb.onReceiveValue(uris)
    }

    fun startProxyAndLoad(targetPath: String) {
        errorMessage = null
        isLoading = true
        scope.launch {
            if (apiClient.connectionManager?.isDirectWifi == true) {
                runCatching {
                    withTimeoutOrNull(450L) {
                        apiClient.connectionManager.probeLanFastIfNeeded(prefs, force = false)
                    }
                }
            }
            val bootUrl = withContext(Dispatchers.IO) {
                runCatching {
                    if (isDialogDisposed.get() || proxy.isDisposed) return@runCatching null
                    proxy.ensureStarted()
                    proxy.bootstrapUrl(targetPath = targetPath)
                }.getOrNull()
            }
            if (isDialogDisposed.get()) return@launch
            if (bootUrl == null) {
                errorMessage = "无法启动本地通道".loc
                isLoading = false
            } else {
                bootstrapUrlToLoad = bootUrl
                webViewRef?.loadUrl(bootUrl)
            }
        }
    }

    LaunchedEffect(launch) {
        startProxyAndLoad(initialLoadTarget)
    }

    DisposableEffect(proxy) {
        onDispose {
            isDialogDisposed.set(true)
            emptyDomProbeRunnable?.let { mainHandler.removeCallbacks(it) }
            emptyDomProbeRunnable = null
            pendingFileCallback?.onReceiveValue(null)
            pendingFileCallback = null
            releaseCurrentWebView()
            proxy.dispose()
        }
    }

    val layoutDirection = LocalLayoutDirection.current
    val sheetBackgroundColor = colors.background

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(
            // Keep usePlatformDefaultWidth = true so Compose 1.7.0 DialogLayout does not clamp
            // height to configuration.screenHeightDp or overwrite MATCH_PARENT on layout passes;
            // ConfigureFullScreenDarkDialogWindow explicitly sets MATCH_PARENT + Gravity.FILL.
            usePlatformDefaultWidth = true,
            decorFitsSystemWindows = false,
            dismissOnBackPress = true,
            dismissOnClickOutside = false
        )
    ) {
        ConfigureFullScreenDarkDialogWindow(
            opaqueBlackBackground = true,
            lightSystemBars = !colors.isDark,
            opaqueBackgroundColor = sheetBackgroundColor.toArgb()
        )
        val rootView = LocalView.current
        val screenLocScratch = remember(rootView) { IntArray(2) }
        var rootPositionKey by remember { mutableStateOf(0L) }
        val safeSystemPadding = rememberDialogSafeSystemBarsPadding(positionKey = rootPositionKey)
        val safeTop = safeSystemPadding.calculateTopPadding()
        val safeBottom = safeSystemPadding.calculateBottomPadding()
        val safeStart = safeSystemPadding.calculateStartPadding(layoutDirection)
        val safeEnd = safeSystemPadding.calculateEndPadding(layoutDirection)
        val imeBottom = WindowInsets.ime.asPaddingValues().calculateBottomPadding()
        val effectiveBottom = maxOf(safeBottom, imeBottom)

        Surface(
            modifier = Modifier
                .fillMaxSize()
                .onGloballyPositioned { coords ->
                    rootView.getLocationOnScreen(screenLocScratch)
                    val size = coords.size
                    val key = ((screenLocScratch[0].toLong() and 0xFFFFL) shl 48) or
                        ((screenLocScratch[1].toLong() and 0xFFFFL) shl 32) or
                        ((size.width.toLong() and 0xFFFFL) shl 16) or
                        (size.height.toLong() and 0xFFFFL)
                    if (key != rootPositionKey) {
                        rootPositionKey = key
                    }
                },
            color = sheetBackgroundColor
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(bottom = effectiveBottom)
            ) {
                // Top toolbar (extends surface background seamlessly behind status bar)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(colors.surface)
                        .padding(
                            start = safeStart + 6.dp,
                            end = safeEnd + 6.dp,
                            top = safeTop + 6.dp,
                            bottom = 6.dp
                        ),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(2.dp)
                ) {
                    IconButton(
                        onClick = { webViewRef?.goBack() },
                        enabled = canGoBack,
                        modifier = Modifier.size(36.dp)
                    ) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                            contentDescription = "后退".loc,
                            tint = if (canGoBack) colors.textPrimary else colors.textMuted.copy(alpha = 0.45f),
                            modifier = Modifier.size(19.dp)
                        )
                    }
                    IconButton(
                        onClick = { webViewRef?.goForward() },
                        enabled = canGoForward,
                        modifier = Modifier.size(36.dp)
                    ) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.ArrowForward,
                            contentDescription = "前进".loc,
                            tint = if (canGoForward) colors.textPrimary else colors.textMuted.copy(alpha = 0.45f),
                            modifier = Modifier.size(19.dp)
                        )
                    }

                    Column(
                        modifier = Modifier
                            .weight(1f)
                            .padding(horizontal = 6.dp),
                        horizontalAlignment = Alignment.CenterHorizontally
                    ) {
                        Text(
                            text = pageTitle,
                            color = colors.textPrimary,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            if (isRelayMode) {
                                Icon(
                                    imageVector = Icons.Default.Lock,
                                    contentDescription = null,
                                    tint = colors.accentIndigo,
                                    modifier = Modifier.size(10.dp)
                                )
                            }
                            Text(
                                text = launch.displaySubtitle,
                                color = colors.textSecondary,
                                fontSize = 10.5.sp,
                                fontFamily = FontFamily.Monospace,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }

                    if (launch.isDevPreview) {
                        IconButton(
                            onClick = {
                                val next = !isElementPickerActive
                                isElementPickerActive = next
                                if (!next) selectedElement = null
                                syncPickerToWebView(next)
                            },
                            modifier = Modifier
                                .size(36.dp)
                                .clip(CircleShape)
                                .background(
                                    if (isElementPickerActive) colors.accentIndigo.copy(alpha = 0.18f)
                                    else Color.Transparent
                                )
                        ) {
                            Icon(
                                imageVector = Icons.Default.FilterCenterFocus,
                                contentDescription = "选择网页元素".loc,
                                tint = if (isElementPickerActive) colors.accentIndigo else colors.textPrimary,
                                modifier = Modifier.size(19.dp)
                            )
                        }
                    }

                    IconButton(
                        onClick = {
                            val wv = webViewRef
                            if (wv != null && proxy.isOwnOrigin(wv.url)) {
                                errorMessage = null
                                wv.reload()
                            } else {
                                startProxyAndLoad(lastRelativeTarget)
                            }
                        },
                        modifier = Modifier.size(36.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Refresh,
                            contentDescription = "刷新".loc,
                            tint = colors.textPrimary,
                            modifier = Modifier.size(19.dp)
                        )
                    }

                    if (!isRelayMode) {
                        IconButton(
                            onClick = {
                                val base = apiClient.currentBaseUrl?.trimEnd('/').orEmpty()
                                if (base.isEmpty()) return@IconButton
                                scope.launch {
                                    val ticket = apiClient.getWsTicket().getOrNull()
                                    val full = if (launch.isDevPreview) {
                                        val cleanSub = if (lastRelativeTarget.startsWith("/")) lastRelativeTarget else "/$lastRelativeTarget"
                                        val externalTarget = if (cleanSub == launch.allowedPathPrefix || cleanSub.startsWith("${launch.allowedPathPrefix}/")) {
                                            cleanSub
                                        } else {
                                            "${launch.allowedPathPrefix}$cleanSub"
                                        }
                                        SidecarUrlHelper.appendQueryParamPreservingFragment(
                                            baseUrl = base,
                                            relativeTarget = externalTarget,
                                            key = "ticket",
                                            value = ticket
                                        )
                                    } else {
                                        buildSafeSidecarGatewayUrl(
                                            baseUrl = base,
                                            rawSidecarUrl = launch.rawSidecarUrl,
                                            ticket = ticket,
                                            mgyTheme = if (colors.isDark) "dark" else "light"
                                        )
                                    }
                                    if (full != null) {
                                        InAppBrowserUtils.openUrl(context, full)
                                    }
                                }
                            },
                            modifier = Modifier.size(36.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.OpenInBrowser,
                                contentDescription = "在浏览器中打开".loc,
                                tint = colors.textPrimary,
                                modifier = Modifier.size(19.dp)
                            )
                        }
                    }

                    IconButton(
                        onClick = onDismiss,
                        modifier = Modifier.size(36.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Close,
                            contentDescription = "关闭".loc,
                            tint = colors.textPrimary,
                            modifier = Modifier.size(20.dp)
                        )
                    }
                }

                if (isLoading && progress < 0.99f) {
                    LinearProgressIndicator(
                        progress = { progress.coerceIn(0.08f, 1f) },
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(2.dp),
                        color = colors.accentIndigo,
                        trackColor = Color.Transparent
                    )
                } else {
                    HorizontalDivider(thickness = 0.5.dp, color = colors.border)
                }

                Box(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                        .padding(start = safeStart, end = safeEnd)
                ) {
                    key(webViewGeneration) {
                    AndroidView(
                        modifier = Modifier.fillMaxSize(),
                        factory = { ctx ->
                            val container = android.widget.FrameLayout(ctx).apply {
                                layoutParams = ViewGroup.LayoutParams(
                                    ViewGroup.LayoutParams.MATCH_PARENT,
                                    ViewGroup.LayoutParams.MATCH_PARENT
                                )
                            }
                            val wv = WebViewSafety.createSafeWebView(ctx, "SidecarBrowser")
                            if (wv == null) {
                                isLoading = false
                                errorMessage = "系统 WebView 组件不可用或正在更新".loc
                                return@AndroidView container
                            }
                            try {
                                wv.layoutParams = ViewGroup.LayoutParams(
                                    ViewGroup.LayoutParams.MATCH_PARENT,
                                    ViewGroup.LayoutParams.MATCH_PARENT
                                )
                                if (!launch.isDevPreview) {
                                    wv.setBackgroundColor(android.graphics.Color.TRANSPARENT)
                                }
                                runCatching {
                                    CookieManager.getInstance().setAcceptCookie(true)
                                    CookieManager.getInstance().setAcceptThirdPartyCookies(wv, false)
                                }
                                wv.settings.apply {
                                    javaScriptEnabled = true
                                    domStorageEnabled = true
                                    useWideViewPort = true
                                    loadWithOverviewMode = true
                                    setSupportZoom(true)
                                    builtInZoomControls = false
                                    displayZoomControls = false
                                    mediaPlaybackRequiresUserGesture = false
                                    allowFileAccess = false
                                    allowContentAccess = false
                                    @Suppress("DEPRECATION")
                                    allowFileAccessFromFileURLs = false
                                    @Suppress("DEPRECATION")
                                    allowUniversalAccessFromFileURLs = false
                                    mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
                                    cacheMode = WebSettings.LOAD_DEFAULT
                                }

                                if (launch.isDevPreview) {
                                    wv.addJavascriptInterface(pickerBridge, DevPreviewElementPickerJs.BRIDGE_NAME)
                                }
                                wv.webChromeClient = object : WebChromeClient() {
                                    override fun onProgressChanged(view: WebView?, newProgress: Int) {
                                        progress = newProgress / 100f
                                        if (newProgress >= 100) isLoading = false
                                    }

                                    override fun onReceivedTitle(view: WebView?, title: String?) {
                                        val clean = title?.trim().orEmpty()
                                        if (clean.isNotEmpty() && !clean.startsWith("127.0.0.1")) {
                                            pageTitle = clean
                                        }
                                    }

                                    override fun onConsoleMessage(consoleMessage: android.webkit.ConsoleMessage?): Boolean {
                                        if (launch.isDevPreview &&
                                            consoleMessage?.messageLevel() == android.webkit.ConsoleMessage.MessageLevel.ERROR &&
                                            consoleErrorCount.incrementAndGet() <= 8
                                        ) {
                                            val msg = consoleMessage.message().orEmpty().trim().take(200)
                                            if (msg.isNotEmpty()) {
                                                DiagnosticLogStore.record(
                                                    tag = "DevPreview",
                                                    message = "port=${launch.scopeSegment} console_error: $msg",
                                                    level = "WARN"
                                                )
                                            }
                                        }
                                        return super.onConsoleMessage(consoleMessage)
                                    }

                                    override fun onShowFileChooser(
                                        webView: WebView?,
                                        filePathCallback: ValueCallback<Array<Uri>>?,
                                        fileChooserParams: FileChooserParams?
                                    ): Boolean {
                                        val cb = filePathCallback ?: return false
                                        pendingFileCallback?.onReceiveValue(null)
                                        pendingFileCallback = cb
                                        val intent = runCatching {
                                            fileChooserParams?.createIntent()
                                        }.getOrNull() ?: Intent(Intent.ACTION_GET_CONTENT).apply {
                                            addCategory(Intent.CATEGORY_OPENABLE)
                                            type = "*/*"
                                        }
                                        runCatching { filePickerLauncher.launch(intent) }
                                            .onFailure {
                                                pendingFileCallback = null
                                                cb.onReceiveValue(null)
                                            }
                                        return true
                                    }
                                }

                                wv.webViewClient = object : WebViewClient() {
                                    override fun shouldOverrideUrlLoading(
                                        view: WebView?,
                                        request: WebResourceRequest?
                                    ): Boolean {
                                        val uri = request?.url ?: return true
                                        val raw = uri.toString()
                                        if (proxy.isOwnOrigin(raw)) return false
                                        if (request.isForMainFrame && request.hasGesture() && InAppBrowserUtils.isSafeBrowserUrl(raw)) {
                                            InAppBrowserUtils.openUrl(ctx, raw)
                                        }
                                        return true
                                    }

                                    override fun shouldInterceptRequest(
                                        view: WebView?,
                                        request: WebResourceRequest?
                                    ): WebResourceResponse? {
                                        val scheme = request?.url?.scheme?.lowercase(Locale.US)
                                        if (!isSidecarSubresourceAllowed(scheme)) {
                                            return WebResourceResponse(
                                                "text/plain",
                                                "UTF-8",
                                                403,
                                                "Forbidden",
                                                emptyMap(),
                                                ByteArrayInputStream(ByteArray(0))
                                            )
                                        }
                                        return super.shouldInterceptRequest(view, request)
                                    }

                                    override fun onPageStarted(view: WebView?, url: String?, favicon: Bitmap?) {
                                        super.onPageStarted(view, url, favicon)
                                        emptyDomProbeRunnable?.let { mainHandler.removeCallbacks(it) }
                                        emptyDomProbeRunnable = null
                                        isLoading = true
                                        errorMessage = null
                                        selectedElement = null
                                        canGoBack = view?.canGoBack() == true
                                        canGoForward = view?.canGoForward() == true
                                    }

                                    override fun onPageFinished(view: WebView?, url: String?) {
                                        super.onPageFinished(view, url)
                                        isLoading = false
                                        canGoBack = view?.canGoBack() == true
                                        canGoForward = view?.canGoForward() == true
                                        var loadedPathForDiag: String? = null
                                        if (url != null && proxy.isOwnOrigin(url) && !url.contains(DesktopWorkbenchLoopbackProxy.BOOTSTRAP_PATH)) {
                                            runCatching {
                                                val u = URI(url)
                                                val p = u.rawPath?.takeIf { it.isNotEmpty() } ?: "/"
                                                loadedPathForDiag = p.take(120)
                                                val q = u.rawQuery?.let { "?$it" }.orEmpty()
                                                val f = u.rawFragment?.let { "#$it" }.orEmpty()
                                                val rel = "$p$q$f"
                                                if (launch.isDevPreview) {
                                                    val stripped = DesktopWorkbenchLoopbackProxy.stripMountPrefixFromLocation(
                                                        rel,
                                                        launch.allowedPathPrefix
                                                    )
                                                    if (DesktopWorkbenchLoopbackProxy.isSafeRootMountedPath(stripped)) {
                                                        lastRelativeTarget = stripped
                                                    }
                                                } else if (DesktopWorkbenchLoopbackProxy.isPathAllowedByScope(rel, launch.allowedPathPrefix)) {
                                                    lastRelativeTarget = rel
                                                }
                                            }
                                        }
                                        if (launch.isDevPreview &&
                                            view != null &&
                                            loadedPathForDiag != null &&
                                            errorMessage == null &&
                                            emptyDomCheckCount.get() < 4
                                        ) {
                                            emptyDomProbeRunnable?.let { mainHandler.removeCallbacks(it) }
                                            val diagPath = loadedPathForDiag!!
                                            val probe = Runnable {
                                                if (isDialogDisposed.get() || errorMessage != null || webViewRef !== view) return@Runnable
                                                if (!proxy.isOwnOrigin(view.url)) return@Runnable
                                                view.evaluateJavascript(
                                                    """
                                                    (function(){
                                                      try {
                                                        var b = document.body;
                                                        if (!b) return 'no body readyState=' + document.readyState;
                                                        if ((b.innerText || '').trim().length > 0) return '';
                                                        if (b.querySelector && b.querySelector('canvas,svg,img,video,iframe,input,button,textarea')) return '';
                                                        var m = document.getElementById('app') || document.getElementById('root') || document.getElementById('__nuxt') || document.getElementById('__next');
                                                        var ms = m ? ('#' + m.id + '(children=' + m.childNodes.length + ')') : 'none';
                                                        var mods = document.querySelectorAll ? document.querySelectorAll('script[type="module"]').length : 0;
                                                        return 'body_empty mount=' + ms + ' module_scripts=' + mods + ' readyState=' + document.readyState;
                                                      } catch (_) { return ''; }
                                                    })();
                                                    """.trimIndent()
                                                ) { rawResult ->
                                                    val clean = rawResult
                                                        ?.trim()
                                                        ?.removeSurrounding("\"")
                                                        ?.replace("\\\"", "\"")
                                                        ?.trim()
                                                        .orEmpty()
                                                    if (clean.isNotEmpty() && clean != "null" && emptyDomCheckCount.incrementAndGet() <= 4) {
                                                        DiagnosticLogStore.record(
                                                            tag = "DevPreview",
                                                            message = "port=${launch.scopeSegment} empty_dom path=$diagPath: ${clean.take(200)}",
                                                            level = "WARN"
                                                        )
                                                    }
                                                }
                                            }
                                            emptyDomProbeRunnable = probe
                                            mainHandler.postDelayed(probe, 1800L)
                                        }
                                        if (launch.isDevPreview && isPickerActiveRef.value) {
                                            syncPickerToWebView(true, view)
                                        }
                                    }

                                    override fun onReceivedError(
                                        view: WebView?,
                                        request: WebResourceRequest?,
                                        error: WebResourceError?
                                    ) {
                                        if (request?.isForMainFrame == true) {
                                            isLoading = false
                                            errorMessage = error?.description?.toString()?.takeIf { it.isNotBlank() }
                                                ?: if (launch.isDevPreview) "本地预览连接失败".loc else "插件面板加载失败".loc
                                        }
                                    }

                                    override fun onRenderProcessGone(
                                        view: WebView?,
                                        detail: RenderProcessGoneDetail?
                                    ): Boolean {
                                        DiagnosticLogStore.recordError(
                                            "SidecarBrowser",
                                            "Sidecar WebView render process gone (didCrash=${detail?.didCrash()})",
                                            null
                                        )
                                        releaseCurrentWebView(view ?: webViewRef)
                                        selectedElement = null
                                        bootstrapUrlToLoad = null
                                        webViewGeneration += 1
                                        startProxyAndLoad(lastRelativeTarget)
                                        return true
                                    }
                                }

                                container.addView(wv)
                                webViewRef = wv
                                bootstrapUrlToLoad?.let { wv.loadUrl(it) }
                            } catch (t: Throwable) {
                                DiagnosticLogStore.recordError("SidecarBrowser", "Failed to initialize Sidecar WebView", t)
                                releaseCurrentWebView(wv)
                                isLoading = false
                                errorMessage = "系统 WebView 组件不可用或正在更新".loc
                            }
                            container
                        }
                    )
                    }

                    androidx.compose.animation.AnimatedVisibility(
                        visible = launch.isDevPreview && isElementPickerActive && errorMessage == null,
                        enter = slideInVertically { it } + fadeIn(),
                        exit = slideOutVertically { it } + fadeOut(),
                        modifier = Modifier
                            .align(Alignment.BottomCenter)
                            .fillMaxWidth()
                            .padding(horizontal = 12.dp, vertical = 12.dp)
                    ) {
                        Surface(
                            shape = RoundedCornerShape(16.dp),
                            color = colors.surface.copy(alpha = 0.96f),
                            border = BorderStroke(1.dp, colors.accentIndigo.copy(alpha = 0.32f)),
                            shadowElevation = 8.dp
                        ) {
                            val el = selectedElement
                            if (el != null) {
                                Column(
                                    modifier = Modifier.padding(horizontal = 14.dp, vertical = 11.dp),
                                    verticalArrangement = Arrangement.spacedBy(7.dp)
                                ) {
                                    Row(
                                        modifier = Modifier.fillMaxWidth(),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                                    ) {
                                        Row(
                                            modifier = Modifier.weight(1f),
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                                        ) {
                                            Box(
                                                modifier = Modifier
                                                    .size(7.dp)
                                                    .clip(CircleShape)
                                                    .background(colors.accentIndigo)
                                            )
                                            Text(
                                                text = el.summary,
                                                color = colors.textPrimary,
                                                fontSize = 12.5.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                fontFamily = FontFamily.Monospace,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                                modifier = Modifier.weight(1f, fill = false)
                                            )
                                            if (el.width > 0 || el.height > 0) {
                                                Text(
                                                    text = "${el.width}×${el.height}",
                                                    color = colors.textSecondary,
                                                    fontSize = 10.5.sp,
                                                    fontFamily = FontFamily.Monospace,
                                                    maxLines = 1,
                                                    softWrap = false
                                                )
                                            }
                                            if (el.component.isNotBlank()) {
                                                Surface(
                                                    shape = CircleShape,
                                                    color = Color(0xFF14B8A6).copy(alpha = 0.14f),
                                                    modifier = Modifier.widthIn(max = 120.dp)
                                                ) {
                                                    Text(
                                                        text = el.component,
                                                        color = Color(0xFF14B8A6),
                                                        fontSize = 10.5.sp,
                                                        fontFamily = FontFamily.Monospace,
                                                        maxLines = 1,
                                                        overflow = TextOverflow.Ellipsis,
                                                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 1.5.dp)
                                                    )
                                                }
                                            }
                                        }
                                        Icon(
                                            imageVector = Icons.Default.Close,
                                            contentDescription = "关闭".loc,
                                            tint = colors.textSecondary,
                                            modifier = Modifier
                                                .size(18.dp)
                                                .clickable {
                                                    selectedElement = null
                                                    webViewRef?.evaluateJavascript("window.__MGY_EL_PICKER__ && window.__MGY_EL_PICKER__.clearSelection();", null)
                                                }
                                        )
                                    }
                                    if (el.selector.isNotBlank()) {
                                        Text(
                                            text = el.selector,
                                            color = colors.textSecondary,
                                            fontSize = 11.sp,
                                            fontFamily = FontFamily.Monospace,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                    Row(
                                        modifier = Modifier.fillMaxWidth(),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                                    ) {
                                        Surface(
                                            shape = CircleShape,
                                            color = colors.surfaceVariant,
                                            modifier = Modifier
                                                .clip(CircleShape)
                                                .clickable(enabled = el.canSelectParent) {
                                                    webViewRef?.evaluateJavascript("window.__MGY_EL_PICKER__ && window.__MGY_EL_PICKER__.selectParent();", null)
                                                }
                                        ) {
                                            Row(
                                                modifier = Modifier.padding(horizontal = 11.dp, vertical = 7.dp),
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                                            ) {
                                                Icon(
                                                    imageVector = Icons.Default.ArrowUpward,
                                                    contentDescription = null,
                                                    tint = if (el.canSelectParent) colors.textPrimary else colors.textMuted.copy(alpha = 0.5f),
                                                    modifier = Modifier.size(13.dp)
                                                )
                                                Text(
                                                    text = "父级".loc,
                                                    color = if (el.canSelectParent) colors.textPrimary else colors.textMuted.copy(alpha = 0.5f),
                                                    fontSize = 12.5.sp,
                                                    fontWeight = FontWeight.SemiBold,
                                                    maxLines = 1,
                                                    softWrap = false
                                                )
                                            }
                                        }
                                        Spacer(modifier = Modifier.weight(1f))
                                        Surface(
                                            shape = CircleShape,
                                            color = colors.accentIndigo,
                                            modifier = Modifier
                                                .clip(CircleShape)
                                                .clickable {
                                                    val quote = el.formattedQuote(launch.scopeSegment)
                                                    if (onAddElementQuote != null) {
                                                        onAddElementQuote(quote)
                                                        Toast.makeText(context, "已添加网页元素到对话".loc, Toast.LENGTH_SHORT).show()
                                                        onDismiss()
                                                    } else {
                                                        val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                                                        cm?.setPrimaryClip(ClipData.newPlainText("Web Element", quote))
                                                        Toast.makeText(context, "已复制网页元素信息".loc, Toast.LENGTH_SHORT).show()
                                                        isElementPickerActive = false
                                                        selectedElement = null
                                                        syncPickerToWebView(false)
                                                    }
                                                }
                                        ) {
                                            Row(
                                                modifier = Modifier.padding(horizontal = 14.dp, vertical = 7.5.dp),
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(5.dp)
                                            ) {
                                                Icon(
                                                    imageVector = if (onAddElementQuote != null) Icons.Default.AddComment else Icons.Default.ContentCopy,
                                                    contentDescription = null,
                                                    tint = Color.White,
                                                    modifier = Modifier.size(14.dp)
                                                )
                                                Text(
                                                    text = if (onAddElementQuote != null) "添加到对话".loc else "复制元素".loc,
                                                    color = Color.White,
                                                    fontSize = 13.sp,
                                                    fontWeight = FontWeight.SemiBold,
                                                    maxLines = 1,
                                                    overflow = TextOverflow.Ellipsis
                                                )
                                            }
                                        }
                                    }
                                }
                            } else {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(horizontal = 14.dp, vertical = 11.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.FilterCenterFocus,
                                        contentDescription = null,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(16.dp)
                                    )
                                    Text(
                                        text = "轻点网页任意元素选中，仍可正常滑动".loc,
                                        color = colors.textPrimary,
                                        fontSize = 12.5.sp,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 2,
                                        lineHeight = 16.sp,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f)
                                    )
                                    Text(
                                        text = "退出".loc,
                                        color = colors.textSecondary,
                                        fontSize = 12.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        modifier = Modifier
                                            .clickable {
                                                isElementPickerActive = false
                                                selectedElement = null
                                                syncPickerToWebView(false)
                                            }
                                            .padding(horizontal = 4.dp, vertical = 2.dp)
                                    )
                                }
                            }
                        }
                    }

                    errorMessage?.let { err ->
                        Column(
                            modifier = Modifier
                                .fillMaxSize()
                                .background(colors.background.copy(alpha = 0.94f))
                                .padding(24.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.Center
                        ) {
                            Icon(
                                imageVector = Icons.Default.WifiOff,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(34.dp)
                            )
                            Spacer(modifier = Modifier.height(10.dp))
                            Text(
                                text = if (launch.isDevPreview) "本地预览连接失败".loc else "插件面板加载失败".loc,
                                color = colors.textPrimary,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.SemiBold
                            )
                            Spacer(modifier = Modifier.height(6.dp))
                            Text(
                                text = err,
                                color = colors.textSecondary,
                                fontSize = 12.5.sp,
                                textAlign = TextAlign.Center
                            )
                            Spacer(modifier = Modifier.height(14.dp))
                            Button(
                                onClick = { startProxyAndLoad(lastRelativeTarget) },
                                shape = RoundedCornerShape(10.dp)
                            ) {
                                Text("重试".loc, fontSize = 13.5.sp, fontWeight = FontWeight.SemiBold)
                            }
                        }
                    }
                }
            }
        }
    }
}

internal fun <T : Any> extractNonNullClipItems(clipItems: List<T?>, fallbackItem: T?): List<T>? {
    if (clipItems.isNotEmpty()) {
        val list = ArrayList<T>(clipItems.size)
        for (item in clipItems) {
            if (item != null) list.add(item)
        }
        return list.takeIf { it.isNotEmpty() }
    }
    return fallbackItem?.let { listOf(it) }
}

internal fun extractSidecarFilePickerUris(data: Intent?): Array<Uri>? {
    if (data == null) return null
    val clip = data.clipData
    if (clip != null && clip.itemCount > 0) {
        val clipUris = ArrayList<Uri?>(clip.itemCount)
        for (i in 0 until clip.itemCount) {
            clipUris.add(clip.getItemAt(i)?.uri)
        }
        return extractNonNullClipItems(clipUris, fallbackItem = null)?.toTypedArray()
    }
    return extractNonNullClipItems(emptyList(), fallbackItem = data.data)?.toTypedArray()
}
