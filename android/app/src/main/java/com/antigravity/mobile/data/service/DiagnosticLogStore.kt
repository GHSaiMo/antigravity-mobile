package com.antigravity.mobile.data.service

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import android.util.Log
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File
import java.io.PrintWriter
import java.io.StringWriter
import java.text.SimpleDateFormat
import java.util.ArrayDeque
import java.util.Date
import java.util.Locale

data class GatewayDiagnosticLogsResult(
    val ok: Boolean,
    val gatewayVersion: String = "",
    val gatewayOs: String = "",
    val gatewayArch: String = "",
    val uptimeSec: Long = 0L,
    val upstreamConnected: Boolean = false,
    val upstreamReason: String = "",
    val totalBuffered: Int = 0,
    val lines: List<String> = emptyList(),
    val error: String? = null
)

data class FieldLogCopyResult(
    val report: String,
    val hasCrashReport: Boolean,
    val hasGatewayLogs: Boolean
)

/**
 * Process-wide local diagnostic log ring buffer + uncaught crash recorder.
 * Stores recent sanitized events in memory and persists the last 2 uncaught crashes
 * privately under app filesDir so users can long-press Settings to copy complete field logs.
 */
object DiagnosticLogStore {
    private const val TAG = "MgyDiag"
    private const val MAX_RING_ENTRIES = 200
    private const val CRASH_FILE_NAME = "mgy_last_crashes.txt"
    private const val MAX_CRASH_FILE_BYTES = 24 * 1024
    private const val MAX_SINGLE_CRASH_BYTES = 12 * 1024
    private const val CRASH_SEPARATOR = "\n--- CRASH ENTRY ---\n"

    private val lock = Any()
    private val ring = ArrayDeque<String>(MAX_RING_ENTRIES)

    @Volatile
    private var currentScreen: String = "Launch"

    @Volatile
    private var crashHandlerInstalled = false

    private val urlUserInfoRegex = Regex("""([a-zA-Z][a-zA-Z0-9+.\-]*://)([^/\s@:]+:[^/\s@]+@)""")
    private val authHeaderRegex = Regex("""(?i)((?:authorization["']?\s*[:=]\s*["']?\s*)?(?:bearer|basic)\s+)([A-Za-z0-9._\-+/=]{6,})""")
    private val cookieHeaderRegex = Regex("""(?i)(\b(?:set-)?cookie["']?\s*[:=]\s*["']?)([^\r\n"']+)""")
    private val sensitiveKvRegex = Regex(
        """(?i)(["']?\b(?:[a-z0-9_\-]*(?:token|secret|password|passwd)|(?:[a-z0-9_\-]*[_-])?(?:api|private|device|e2ee|shared|signing|session|auth|master)[_-]?key|apikey|csrf|pair_code|pairing_code|invite_code|jwt|sig|signature|x-amz-signature|pk)["']?\s*[:=]\s*["']?)([^\s"&,;'\]\}]+)"""
    )
    private val pairUriRegex = Regex("""(?i)\b(?:agy|multigravity)://pair\?[^\s"']+""")
    private val querySecretRegex = Regex(
        """(?i)([?&](?:[a-z0-9_.\-]*(?:token|secret|key|ticket|signature|jwt)|(?:pair_|pairing_|invite_|auth_)?code|pk|auth|csrf|sig|x-amz-signature)=)([^&\s"']+)"""
    )
    private val cliTokenArgRegex = Regex(
        """(?i)(--[a-z0-9_\-]*(?:token|secret|password|passwd|api[_-]?key|csrf|auth)[a-z0-9_\-]*(?:\s*=\s*|\s+))(?:"[^"]*"|'[^']*'|[^\s"']+)"""
    )
    private val standaloneTokenRegex = Regex(
        """(?:\bmgyr1\.[A-Za-z0-9._\-+/=]{6,}|\btok_[A-Za-z0-9_\-]{8,}|\bya29\.[A-Za-z0-9._\-]{10,}|(?<![A-Za-z0-9._\-/])1//[A-Za-z0-9._\-]{10,}|\beyJ[A-Za-z0-9_\-]{6,}\.[A-Za-z0-9_\-]{6,}\.[A-Za-z0-9_\-]{6,}|\b(?:sk|rk|pk)[-_][A-Za-z0-9_\-]{12,}|\bAIza[0-9A-Za-z_\-]{20,}|\bgh[pousr]_[A-Za-z0-9]{20,})"""
    )
    private val emailRegex = Regex(
        """\b([A-Za-z0-9._%+\-]+)@([A-Za-z0-9.\-]+\.[A-Za-z]{2,})\b"""
    )
    private val retinaAssetSuffixRegex = Regex(
        """(?i)^[1-9]x\.(?:png|jpe?g|webp|gif|svg|avif|ico|heic)$"""
    )

    fun setCurrentScreen(name: String) {
        val clean = name.trim().ifBlank { "Unknown" }
        if (currentScreen != clean) {
            currentScreen = clean
            record("Nav", "screen=$clean")
        }
    }

    fun record(tag: String, message: String, level: String = "INFO") {
        val ts = formatTimeOnly(System.currentTimeMillis())
        val safeMsg = sanitize(message).replace('\n', ' ').take(400)
        val line = "$ts [$level][$tag] $safeMsg"
        synchronized(lock) {
            if (ring.size >= MAX_RING_ENTRIES) {
                ring.removeFirst()
            }
            ring.addLast(line)
        }
    }

    fun recordError(tag: String, message: String, throwable: Throwable? = null) {
        val suffix = if (throwable != null) {
            " | ${throwable.javaClass.simpleName}: ${throwable.message.orEmpty()}"
        } else {
            ""
        }
        record(tag, "$message$suffix", level = "ERROR")
    }

    fun recentEntries(limit: Int = 100): List<String> {
        synchronized(lock) {
            if (ring.isEmpty()) return emptyList()
            val list = ring.toList()
            return if (list.size > limit) list.takeLast(limit) else list
        }
    }

    fun sanitize(raw: String): String {
        var s = pairUriRegex.replace(raw, "<redacted-pair-uri>")
        s = urlUserInfoRegex.replace(s, "$1<redacted>@")
        s = authHeaderRegex.replace(s, "$1<redacted>")
        s = cookieHeaderRegex.replace(s, "$1<redacted>")
        s = querySecretRegex.replace(s, "$1<redacted>")
        s = cliTokenArgRegex.replace(s, "$1<redacted>")
        s = sensitiveKvRegex.replace(s, "$1<redacted>")
        s = standaloneTokenRegex.replace(s, "<redacted>")
        s = emailRegex.replace(s) { m ->
            val user = m.groupValues[1]
            val domain = m.groupValues[2]
            val lowerUser = user.lowercase(Locale.ROOT)
            val lowerDomain = domain.lowercase(Locale.ROOT)
            if ((lowerUser == "git" && (lowerDomain == "github.com" || lowerDomain == "gitlab.com" || lowerDomain == "bitbucket.org")) ||
                retinaAssetSuffixRegex.matches(domain)
            ) {
                m.value
            } else {
                "${user.first()}***@$domain"
            }
        }
        return s
    }

    fun installCrashHandler(context: Context) {
        if (crashHandlerInstalled) return
        synchronized(lock) {
            if (crashHandlerInstalled) return
            crashHandlerInstalled = true
            val appCtx = context.applicationContext
            val previous = Thread.getDefaultUncaughtExceptionHandler()
            Thread.setDefaultUncaughtExceptionHandler { thread, throwable ->
                try {
                    persistCrashSync(appCtx, thread, throwable)
                } catch (e: Throwable) {
                    Log.e(TAG, "Failed to persist crash report", e)
                } finally {
                    previous?.uncaughtException(thread, throwable)
                }
            }
            record("Lifecycle", "Crash handler installed (app=${resolveAppVersion(appCtx)})")
        }
    }

    private fun persistCrashSync(context: Context, thread: Thread, throwable: Throwable) {
        val sw = StringWriter()
        throwable.printStackTrace(PrintWriter(sw))
        val stack = sanitize(sw.toString()).take(MAX_SINGLE_CRASH_BYTES)
        val ts = formatIsoTimestamp(System.currentTimeMillis())
        val entry = buildString {
            appendLine("time=$ts")
            appendLine("app=${resolveAppVersion(context)} | device=${Build.MANUFACTURER} ${Build.MODEL} | android=${Build.VERSION.RELEASE} (API ${Build.VERSION.SDK_INT})")
            appendLine("screen=$currentScreen | thread=${thread.name}")
            appendLine(stack.trimEnd())
            val tail = recentEntries(15)
            if (tail.isNotEmpty()) {
                appendLine("-- pre-crash breadcrumbs --")
                tail.forEach { appendLine(it) }
            }
        }.trimEnd()

        val file = File(context.filesDir, CRASH_FILE_NAME)
        val existingEntries = if (file.exists()) {
            try {
                file.readText(Charsets.UTF_8)
                    .split(CRASH_SEPARATOR)
                    .map { it.trim() }
                    .filter { it.isNotEmpty() }
            } catch (_: Throwable) {
                emptyList()
            }
        } else {
            emptyList()
        }

        // Keep at most the 2 most recent crashes so the file stays compact.
        val combined = (existingEntries.takeLast(1) + entry).joinToString(CRASH_SEPARATOR)
        val trimmed = if (combined.length > MAX_CRASH_FILE_BYTES) {
            combined.takeLast(MAX_CRASH_FILE_BYTES)
        } else {
            combined
        }
        file.writeText(trimmed, Charsets.UTF_8)
    }

    fun readSavedCrashes(context: Context): String? {
        return try {
            val file = File(context.applicationContext.filesDir, CRASH_FILE_NAME)
            if (!file.exists()) return null
            val text = file.readText(Charsets.UTF_8).trim()
            if (text.isBlank()) null else text
        } catch (_: Throwable) {
            null
        }
    }

    suspend fun buildFieldDiagnosticReport(
        context: Context,
        prefs: PreferencesManager,
        connectionManager: ConnectionManager?,
        apiClient: ApiClient?,
        gatewayLines: Int = 120
    ): FieldLogCopyResult {
        val appCtx = context.applicationContext
        val nowStr = formatIsoTimestamp(System.currentTimeMillis())
        val appVersion = resolveAppVersion(appCtx)
        val baseUrl = apiClient?.currentBaseUrl?.trim()?.trimEnd('/')
        val routeSummary = if (!baseUrl.isNullOrBlank()) {
            val route = ConnectionManager.classifyRoute(
                urlString = baseUrl,
                lanUrl = prefs.lanServerUrl,
                customUrl = prefs.customServerUrl,
                isE2eeReady = E2eeCrypto.isReady(prefs)
            )
            "${route.shortLabel} (${route.hostDisplay}) · ${route.securityLabel}"
        } else {
            "unpaired"
        }
        val isVpn = connectionManager?.isVpnActive == true
        val netType = when {
            connectionManager?.isWifi == true -> if (isVpn) "Wi-Fi (VPN)" else "Wi-Fi"
            connectionManager?.isCellular == true -> if (isVpn) "Cellular (VPN)" else "Cellular"
            isVpn -> "VPN"
            else -> "Unknown"
        }

        val crashText = withContext(Dispatchers.IO) { readSavedCrashes(appCtx) }
        val gwResult = if (apiClient != null && !baseUrl.isNullOrBlank()) {
            apiClient.fetchGatewayDiagnosticLogs(lines = gatewayLines)
        } else {
            GatewayDiagnosticLogsResult(ok = false, error = "gateway not paired")
        }
        val clientLogs = recentEntries(100)

        val report = buildString {
            appendLine("=== Multigravity Field Diagnostic Logs ===")
            appendLine("Time: $nowStr")
            appendLine("Platform: Android ${Build.VERSION.RELEASE} (API ${Build.VERSION.SDK_INT})")
            appendLine("Device: ${Build.MANUFACTURER} ${Build.MODEL}")
            appendLine("App: $appVersion")
            appendLine("Screen: $currentScreen")
            appendLine("Network: $netType | Route: $routeSummary")
            if (gwResult.ok) {
                appendLine(
                    "Gateway: v${gwResult.gatewayVersion.ifBlank { "?" }} (${gwResult.gatewayOs}/${gwResult.gatewayArch}) | " +
                        "uptime=${gwResult.uptimeSec}s | upstream=${if (gwResult.upstreamConnected) "connected" else "disconnected"}" +
                        if (gwResult.upstreamReason.isNotBlank()) " (${gwResult.upstreamReason})" else ""
                )
            } else {
                appendLine("Gateway: unavailable (${sanitize(gwResult.error ?: "unknown")})")
            }

            if (!crashText.isNullOrBlank()) {
                appendLine()
                appendLine("[Last Crash Reports]")
                appendLine(crashText)
            }

            appendLine()
            appendLine("[Client Recent Logs (${clientLogs.size})]")
            if (clientLogs.isEmpty()) {
                appendLine("(empty)")
            } else {
                clientLogs.forEach { appendLine(it) }
            }

            appendLine()
            appendLine("[Gateway Recent Logs (${gwResult.lines.size}/${gwResult.totalBuffered})]")
            if (gwResult.ok) {
                if (gwResult.lines.isEmpty()) {
                    appendLine("(empty)")
                } else {
                    gwResult.lines.forEach { appendLine(sanitize(it)) }
                }
            } else {
                appendLine("(unavailable: ${sanitize(gwResult.error ?: "unreachable")})")
            }
        }.trimEnd()

        return FieldLogCopyResult(
            report = report,
            hasCrashReport = !crashText.isNullOrBlank(),
            hasGatewayLogs = gwResult.ok && gwResult.lines.isNotEmpty()
        )
    }

    suspend fun copyFieldLogsToClipboard(
        context: Context,
        prefs: PreferencesManager,
        connectionManager: ConnectionManager?,
        apiClient: ApiClient?,
        gatewayLines: Int = 120
    ): FieldLogCopyResult {
        val result = buildFieldDiagnosticReport(context, prefs, connectionManager, apiClient, gatewayLines)
        withContext(Dispatchers.Main) {
            val clipboard = context.applicationContext.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
            clipboard?.setPrimaryClip(ClipData.newPlainText("Multigravity Diagnostic Logs", result.report))
        }
        return result
    }

    private fun resolveAppVersion(context: Context): String {
        return try {
            val pkgInfo = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                context.packageManager.getPackageInfo(context.packageName, PackageManager.PackageInfoFlags.of(0))
            } else {
                @Suppress("DEPRECATION")
                context.packageManager.getPackageInfo(context.packageName, 0)
            }
            val versionName = pkgInfo.versionName ?: "?"
            val versionCode = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                pkgInfo.longVersionCode
            } else {
                @Suppress("DEPRECATION")
                pkgInfo.versionCode.toLong()
            }
            "$versionName ($versionCode)"
        } catch (_: Throwable) {
            "?"
        }
    }

    private fun formatTimeOnly(epochMs: Long): String {
        return SimpleDateFormat("HH:mm:ss.SSS", Locale.US).format(Date(epochMs))
    }

    private fun formatIsoTimestamp(epochMs: Long): String {
        return SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ssXXX", Locale.US).format(Date(epochMs))
    }
}
