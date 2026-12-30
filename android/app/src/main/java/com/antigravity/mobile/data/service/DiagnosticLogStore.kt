package com.antigravity.mobile.data.service

import android.accessibilityservice.AccessibilityServiceInfo
import android.app.ActivityManager
import android.app.ApplicationExitInfo
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.Debug
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.provider.Settings
import android.util.Log
import android.view.accessibility.AccessibilityManager
import android.webkit.WebView
import androidx.core.content.FileProvider
import com.antigravity.mobile.ui.components.KaTeXRenderEngine
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.PrintWriter
import java.io.StringWriter
import java.text.SimpleDateFormat
import java.util.ArrayDeque
import java.util.Date
import java.util.Locale
import java.util.UUID
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

data class ClientDiagnosticReport(
    val id: String,
    val receivedAt: String = "",
    val createdAt: String = "",
    val platform: String = "Android",
    val osVersion: String = "",
    val device: String = "",
    val appVersion: String = "",
    val kind: String = "crash",
    val title: String = "",
    val screen: String = "",
    val mainThread: Boolean? = null,
    val summary: String = "",
    val recentLogs: List<String> = emptyList()
)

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
    val clientReports: List<ClientDiagnosticReport> = emptyList(),
    val error: String? = null
)

data class FieldLogCopyResult(
    val report: String,
    val hasCrashReport: Boolean,
    val hasGatewayLogs: Boolean
)

data class FieldLogExportResult(
    val file: File,
    val report: String,
    val hasCrashReport: Boolean,
    val hasGatewayLogs: Boolean,
    val hasRemoteClientReports: Boolean
)

/**
 * Process-wide diagnostic log store:
 * - Disk-persisted rolling logs (current + previous session)
 * - Uncaught exception handler (main & background threads)
 * - Android 11+ ApplicationExitInfo ingestion (Native crashes, ANR, OOM LMK)
 * - Foreground main-thread hang watchdog with live main-thread stack dump
 * - Auto-upload of pending crash/hang reports to the user's own `mgy` gateway
 * - Structured `.md` diagnostic report export + Share sheet & external fallback snapshot
 */
object DiagnosticLogStore {
    private const val TAG = "MgyDiag"
    private const val MAX_RING_ENTRIES = 250
    private const val MAX_SESSION_FILE_BYTES = 96 * 1024
    private const val MAX_STORED_REPORTS = 10
    private const val MAX_PENDING_UPLOADS = 10
    private const val MAX_SINGLE_CRASH_BYTES = 16 * 1024
    private const val LEGACY_CRASH_FILE_NAME = "mgy_last_crashes.txt"
    private const val CRASH_SEPARATOR = "\n--- CRASH ENTRY ---\n"
    private const val WATCHDOG_INTERVAL_MS = 1500L
    private const val WATCHDOG_HANG_THRESHOLD_MS = 3500L
    private const val WATCHDOG_COOLDOWN_MS = 30_000L

    private val lock = Any()
    private val ring = ArrayDeque<String>(MAX_RING_ENTRIES)
    private val pendingDiskLines = ArrayList<String>()
    private val previousSessionTail = ArrayList<String>()
    private val savedReports = ArrayList<ClientDiagnosticReport>()
    private val pendingUploadReports = ArrayList<ClientDiagnosticReport>()
    private val ioExecutor = Executors.newSingleThreadScheduledExecutor { r ->
        Thread(r, "mgy-diag-io").apply { isDaemon = true }
    }
    private val flushingUploads = AtomicBoolean(false)

    @Volatile
    private var appContextRef: Context? = null

    @Volatile
    private var currentScreen: String = "Launch"

    @Volatile
    private var crashHandlerInstalled = false

    @Volatile
    private var diskFlushScheduled = false

    @Volatile
    private var foregroundActive = false

    @Volatile
    private var watchdogPingInFlight = false

    @Volatile
    private var watchdogPingSentElapsedMs = 0L

    @Volatile
    private var watchdogLastHangReportElapsedMs = 0L

    private var lastPersistedCrashRef: java.lang.ref.WeakReference<Throwable>? = null

    private var watchdogFuture: ScheduledFuture<*>? = null
    private val mainHandler = Handler(Looper.getMainLooper())
    private val timeOnlyFormatter: java.time.format.DateTimeFormatter =
        java.time.format.DateTimeFormatter.ofPattern("HH:mm:ss.SSS", Locale.US)
    private val isoTimestampFormatter: java.time.format.DateTimeFormatter =
        java.time.format.DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ssXXX", Locale.US)
    private val currentSessionId = UUID.randomUUID().toString().take(8)
    private val currentSessionStartedAt = formatIsoTimestamp(System.currentTimeMillis())

    private val urlUserInfoRegex = Regex("""([a-zA-Z][a-zA-Z0-9+.\-]*://)([^/\s@:]+:[^/\s@]+@)""")
    private val authHeaderRegex = Regex("""(?i)((?:authorization["']?\s*[:=]\s*["']?\s*)?(?:bearer|basic)\s+)([A-Za-z0-9._\-+/=]{6,})""")
    private val cookieHeaderRegex = Regex("""(?i)(\b(?:set-)?cookie["']?\s*[:=]\s*["']?)([^\r\n"']+)""")
    private val sensitiveKvRegex = Regex(
        """(?i)(["']?\b(?:[a-z0-9_\-]*(?:token|secret|password|passwd)|(?:[a-z0-9_\-]*[_-])?(?:api|private|device|e2ee|shared|signing|session|auth|master)[_-]?key|apikey|csrf|cf-access-client-id|pair_code|pairing_code|invite_code|jwt|sig|signature|x-amz-signature|pk)["']?\s*[:=]\s*["']?)([^\s"&,;'\]\}]+)"""
    )
    private val pairUriRegex = Regex("""(?i)\b(?:agy|antigravity|multigravity)://pair\?[^\s"']+""")
    private val querySecretRegex = Regex(
        """(?i)([?&](?:[a-z0-9_.\-]*(?:token|secret|key|ticket|signature|jwt)|(?:pair_|pairing_|invite_|auth_)?code|pk|auth|csrf|sig|x-amz-signature|g)=)([^&#\s"']+)"""
    )
    private val urlFragmentRegex = Regex("""#[^\s"']+""")
    private val fragmentSecretParamRegex = Regex(
        """(?i)((?:[#&])(?:[a-z0-9_.\-]*(?:token|secret|key|ticket|signature|jwt)|(?:pair_|pairing_|invite_|auth_)?code|pk|auth|csrf|sig|x-amz-signature|g|t|k)=)([^&#\s"']+)"""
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

    private fun diagDir(context: Context): File =
        File(context.applicationContext.filesDir, "diagnostics").apply { mkdirs() }

    private fun currentSessionLogFile(context: Context): File = File(diagDir(context), "session_current.log")
    private fun prevSessionLogFile(context: Context): File = File(diagDir(context), "session_prev.log")
    private fun savedReportsFile(context: Context): File = File(diagDir(context), "mgy_crash_reports.json")
    private fun pendingUploadsFile(context: Context): File = File(diagDir(context), "pending_uploads.json")
    private fun lastExitInfoTimestampFile(context: Context): File = File(diagDir(context), "last_exit_info_ts.txt")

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
        var shouldSchedule = false
        val urgent = (level == "ERROR" || level == "CRASH" || tag == "Hang")
        synchronized(lock) {
            if (ring.size >= MAX_RING_ENTRIES) {
                ring.removeFirst()
            }
            ring.addLast(line)
            if (appContextRef != null) {
                pendingDiskLines.add(line)
                if (!diskFlushScheduled) {
                    diskFlushScheduled = true
                    shouldSchedule = true
                }
            }
        }
        if (shouldSchedule) {
            val delayMs = if (urgent) 100L else 800L
            ioExecutor.schedule({ flushPendingDiskLinesSync() }, delayMs, TimeUnit.MILLISECONDS)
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

    fun recentEntries(limit: Int = 120): List<String> {
        synchronized(lock) {
            if (ring.isEmpty()) return emptyList()
            val list = ring.toList()
            return if (list.size > limit) list.takeLast(limit) else list
        }
    }

    fun previousSessionEntries(limit: Int = 60): List<String> {
        synchronized(lock) {
            if (previousSessionTail.isEmpty()) return emptyList()
            return if (previousSessionTail.size > limit) previousSessionTail.takeLast(limit) else previousSessionTail.toList()
        }
    }

    fun sanitize(raw: String): String {
        var s = pairUriRegex.replace(raw, "<redacted-pair-uri>")
        s = urlUserInfoRegex.replace(s, "$1<redacted>@")
        s = authHeaderRegex.replace(s, "$1<redacted>")
        s = cookieHeaderRegex.replace(s, "$1<redacted>")
        s = querySecretRegex.replace(s, "$1<redacted>")
        s = urlFragmentRegex.replace(s) { frag ->
            fragmentSecretParamRegex.replace(frag.value, "$1<redacted>")
        }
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

    /**
     * Guards against the same fatal [Throwable] instance being delivered twice to the default
     * `UncaughtExceptionHandler` (e.g., coroutine uncaught dispatch + main Looper on OEM ROMs).
     */
    internal fun shouldPersistCrashThrowable(throwable: Throwable): Boolean {
        synchronized(lock) {
            if (lastPersistedCrashRef?.get() === throwable) {
                return false
            }
            lastPersistedCrashRef = java.lang.ref.WeakReference(throwable)
            return true
        }
    }

    internal fun resetCrashDeduplicationForTest() {
        synchronized(lock) {
            lastPersistedCrashRef = null
        }
    }

    fun installCrashHandler(context: Context) {
        if (crashHandlerInstalled) return
        val appCtx = context.applicationContext
        synchronized(lock) {
            if (crashHandlerInstalled) return
            crashHandlerInstalled = true
            appContextRef = appCtx
        }

        val previous = Thread.getDefaultUncaughtExceptionHandler()
        Thread.setDefaultUncaughtExceptionHandler { thread, throwable ->
            try {
                if (shouldPersistCrashThrowable(throwable)) {
                    persistCrashSync(appCtx, thread, throwable)
                }
            } catch (e: Throwable) {
                Log.e(TAG, "Failed to persist crash report", e)
            } finally {
                previous?.uncaughtException(thread, throwable)
            }
        }

        ioExecutor.execute {
            loadPersistedStateAtLaunch(appCtx)
        }
        record("Lifecycle", "Diagnostic store initialized (app=${resolveAppVersion(appCtx)}, session=$currentSessionId)")
    }

    fun markForegroundActive(context: Context, active: Boolean) {
        appContextRef = context.applicationContext
        foregroundActive = active
        if (active) {
            watchdogPingInFlight = false
            startMainThreadWatchdogIfNeeded(context.applicationContext)
        } else {
            watchdogPingInFlight = false
            synchronized(lock) {
                watchdogFuture?.cancel(false)
                watchdogFuture = null
            }
            ioExecutor.execute { flushPendingDiskLinesSync() }
        }
    }

    private fun startMainThreadWatchdogIfNeeded(appCtx: Context) {
        if (Debug.isDebuggerConnected()) return
        synchronized(lock) {
            if (watchdogFuture != null && watchdogFuture?.isCancelled == false) return
            watchdogFuture = ioExecutor.scheduleAtFixedRate(
                { tickMainThreadWatchdog(appCtx) },
                WATCHDOG_INTERVAL_MS,
                WATCHDOG_INTERVAL_MS,
                TimeUnit.MILLISECONDS
            )
        }
    }

    private fun tickMainThreadWatchdog(appCtx: Context) {
        if (!foregroundActive || Debug.isDebuggerConnected()) return
        val now = SystemClock.elapsedRealtime()
        if (!watchdogPingInFlight) {
            watchdogPingInFlight = true
            watchdogPingSentElapsedMs = now
            mainHandler.post {
                watchdogPingInFlight = false
            }
            return
        }
        val blockedMs = now - watchdogPingSentElapsedMs
        if (blockedMs >= WATCHDOG_HANG_THRESHOLD_MS && (now - watchdogLastHangReportElapsedMs) >= WATCHDOG_COOLDOWN_MS) {
            watchdogLastHangReportElapsedMs = now
            val screen = currentScreen
            val mainStack = runCatching {
                Looper.getMainLooper().thread.stackTrace
                    .take(40)
                    .joinToString("\n") { "    at $it" }
            }.getOrDefault("(main stack unavailable)")
            record("Hang", "Main thread unresponsive for ${blockedMs}ms on screen=$screen", level = "ERROR")
            val report = ClientDiagnosticReport(
                id = "and-hang-${UUID.randomUUID().toString().take(8)}",
                createdAt = formatIsoTimestamp(System.currentTimeMillis()),
                platform = "Android",
                osVersion = "Android ${Build.VERSION.RELEASE} (API ${Build.VERSION.SDK_INT})",
                device = "${Build.MANUFACTURER} ${Build.MODEL}",
                appVersion = resolveAppVersion(appCtx),
                kind = "hang",
                title = "Main thread stall ${blockedMs}ms (screen=$screen)",
                screen = screen,
                mainThread = true,
                summary = sanitize("Main thread unresponsive for ${blockedMs}ms on screen=$screen\n$mainStack").take(MAX_SINGLE_CRASH_BYTES),
                recentLogs = recentEntries(40)
            )
            appendCrashReport(appCtx, report, refreshOfflineMirror = true)
        }
    }

    private fun loadPersistedStateAtLaunch(appCtx: Context) {
        runCatching {
            val loadedSaved = readReportsJsonFile(savedReportsFile(appCtx))
            val loadedPending = readReportsJsonFile(pendingUploadsFile(appCtx))

            val curLog = currentSessionLogFile(appCtx)
            val prevLog = prevSessionLogFile(appCtx)
            if (curLog.exists()) {
                prevLog.delete()
                curLog.renameTo(prevLog)
            }
            val prevLines = if (prevLog.exists()) {
                prevLog.readLines(Charsets.UTF_8)
                    .map { it.trim() }
                    .filter { it.isNotEmpty() }
                    .takeLast(60)
            } else {
                emptyList()
            }

            synchronized(lock) {
                savedReports.clear()
                savedReports.addAll(loadedSaved.take(MAX_STORED_REPORTS))
                pendingUploadReports.clear()
                pendingUploadReports.addAll(loadedPending.take(MAX_PENDING_UPLOADS))
                previousSessionTail.clear()
                previousSessionTail.addAll(prevLines)
            }

            ingestHistoricalExitReasons(appCtx, prevLines)

            if (snapshotSavedReports().isNotEmpty()) {
                writeOfflineSnapshotMirror(appCtx)
            }
        }
    }

    /**
     * Maps an Android ApplicationExitInfo (reason, importance) pair to our diagnostic crash kind,
     * or null when the exit is routine OS lifecycle noise (such as LMK reclaiming a cached
     * background process with importance >= IMPORTANCE_CACHED).
     */
    internal fun classifyApplicationExitReason(reason: Int, importance: Int): String? = when (reason) {
        ApplicationExitInfo.REASON_CRASH -> "exit_crash"
        ApplicationExitInfo.REASON_CRASH_NATIVE -> "native_crash"
        ApplicationExitInfo.REASON_ANR -> "anr"
        ApplicationExitInfo.REASON_LOW_MEMORY -> {
            if (importance >= ActivityManager.RunningAppProcessInfo.IMPORTANCE_CACHED) null else "oom"
        }
        else -> null
    }

    private fun ingestHistoricalExitReasons(appCtx: Context, prevTail: List<String>) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) return
        val am = appCtx.getSystemService(Context.ACTIVITY_SERVICE) as? ActivityManager ?: return
        val lastSeenTs = runCatching {
            lastExitInfoTimestampFile(appCtx).takeIf { it.exists() }?.readText(Charsets.UTF_8)?.trim()?.toLongOrNull() ?: 0L
        }.getOrDefault(0L)

        val reasons = runCatching {
            am.getHistoricalProcessExitReasons(appCtx.packageName, 0, 5)
        }.getOrDefault(emptyList())
        if (reasons.isEmpty()) return

        var newestTs = lastSeenTs
        var ingestedAny = false
        for (info in reasons.sortedBy { it.timestamp }) {
            if (info.timestamp <= lastSeenTs) continue
            if (info.timestamp > newestTs) newestTs = info.timestamp
            val kind = classifyApplicationExitReason(info.reason, info.importance) ?: continue
            val traceText = runCatching {
                info.traceInputStream?.bufferedReader(Charsets.UTF_8)?.use { reader ->
                    val buf = CharArray(10_000)
                    val n = reader.read(buf)
                    if (n > 0) String(buf, 0, n) else ""
                }.orEmpty()
            }.getOrDefault("")
            val summary = buildString {
                appendLine("source=ApplicationExitInfo reason=${info.reason} ($kind) status=${info.status}")
                appendLine("importance=${info.importance} pss=${info.pss}KB rss=${info.rss}KB")
                if (!info.description.isNullOrBlank()) {
                    appendLine("description=${info.description}")
                }
                if (traceText.isNotBlank()) {
                    appendLine("-- trace --")
                    append(traceText)
                }
            }
            val report = ClientDiagnosticReport(
                id = "and-exit-${info.timestamp}",
                createdAt = formatIsoTimestamp(info.timestamp),
                platform = "Android",
                osVersion = "Android ${Build.VERSION.RELEASE} (API ${Build.VERSION.SDK_INT})",
                device = "${Build.MANUFACTURER} ${Build.MODEL}",
                appVersion = resolveAppVersion(appCtx),
                kind = kind,
                title = "System Exit ($kind): ${info.description.orEmpty().take(100)}".trimEnd(':', ' '),
                screen = "",
                mainThread = if (kind == "anr") true else null,
                summary = sanitize(summary).take(MAX_SINGLE_CRASH_BYTES),
                recentLogs = prevTail.takeLast(50)
            )
            appendCrashReport(appCtx, report, refreshOfflineMirror = false)
            ingestedAny = true
        }
        if (newestTs > lastSeenTs) {
            runCatching { lastExitInfoTimestampFile(appCtx).writeText(newestTs.toString(), Charsets.UTF_8) }
        }
        if (ingestedAny) {
            record("ExitInfo", "Ingested Android ApplicationExitInfo crash/ANR/OOM record(s)", level = "WARN")
            writeOfflineSnapshotMirror(appCtx)
        }
    }

    private fun persistCrashSync(context: Context, thread: Thread, throwable: Throwable) {
        flushPendingDiskLinesSync()
        val isMain = thread == Looper.getMainLooper().thread
        val sw = StringWriter()
        throwable.printStackTrace(PrintWriter(sw))
        val stack = sanitize(sw.toString()).take(MAX_SINGLE_CRASH_BYTES)
        val ts = formatIsoTimestamp(System.currentTimeMillis())
        val tail = recentEntries(40)

        val report = ClientDiagnosticReport(
            id = "and-crash-${UUID.randomUUID().toString().take(8)}",
            createdAt = ts,
            platform = "Android",
            osVersion = "Android ${Build.VERSION.RELEASE} (API ${Build.VERSION.SDK_INT})",
            device = "${Build.MANUFACTURER} ${Build.MODEL}",
            appVersion = resolveAppVersion(context),
            kind = "crash",
            title = sanitize("${throwable.javaClass.simpleName}: ${throwable.message.orEmpty()}").take(160),
            screen = currentScreen,
            mainThread = isMain,
            summary = "thread=${thread.name} (main=$isMain) | screen=$currentScreen\n$stack",
            recentLogs = tail
        )
        appendCrashReport(context, report, refreshOfflineMirror = true)
    }

    private fun appendCrashReport(context: Context, report: ClientDiagnosticReport, refreshOfflineMirror: Boolean) {
        val savedSnapshot: List<ClientDiagnosticReport>
        val pendingSnapshot: List<ClientDiagnosticReport>
        synchronized(lock) {
            savedReports.removeAll { it.id == report.id }
            savedReports.add(0, report)
            while (savedReports.size > MAX_STORED_REPORTS) {
                savedReports.removeAt(savedReports.lastIndex)
            }
            pendingUploadReports.removeAll { it.id == report.id }
            pendingUploadReports.add(0, report)
            while (pendingUploadReports.size > MAX_PENDING_UPLOADS) {
                pendingUploadReports.removeAt(pendingUploadReports.lastIndex)
            }
            savedSnapshot = savedReports.toList()
            pendingSnapshot = pendingUploadReports.toList()
        }
        runCatching { writeReportsJsonFile(savedReportsFile(context), savedSnapshot) }
        runCatching { writeReportsJsonFile(pendingUploadsFile(context), pendingSnapshot) }
        if (refreshOfflineMirror) {
            runCatching { writeOfflineSnapshotMirror(context) }
        }
    }

    private fun snapshotSavedReports(): List<ClientDiagnosticReport> = synchronized(lock) { savedReports.toList() }

    private fun flushPendingDiskLinesSync() {
        val appCtx = appContextRef ?: return
        val batch: List<String>
        synchronized(lock) {
            if (pendingDiskLines.isEmpty()) {
                diskFlushScheduled = false
                return
            }
            batch = pendingDiskLines.toList()
            pendingDiskLines.clear()
            diskFlushScheduled = false
        }
        runCatching {
            val file = currentSessionLogFile(appCtx)
            val chunk = batch.joinToString("\n") + "\n"
            if (file.exists() && file.length() > MAX_SESSION_FILE_BYTES) {
                val existing = file.readText(Charsets.UTF_8)
                file.writeText(existing.takeLast(MAX_SESSION_FILE_BYTES / 2) + chunk, Charsets.UTF_8)
            } else {
                file.appendText(chunk, Charsets.UTF_8)
            }
        }
    }

    fun readSavedCrashes(context: Context): String? {
        val reports = snapshotSavedReports()
        val blocks = ArrayList<String>()
        for (rep in reports.take(5)) {
            val mt = when (rep.mainThread) {
                true -> "main_thread=true"
                false -> "main_thread=false"
                null -> "main_thread=unknown"
            }
            val block = buildString {
                appendLine("[${rep.kind}] ${rep.createdAt} | $mt | screen=${rep.screen.ifBlank { "?" }}")
                if (rep.title.isNotBlank()) appendLine(rep.title)
                appendLine(rep.summary)
                if (rep.recentLogs.isNotEmpty()) {
                    appendLine("-- breadcrumbs (${rep.recentLogs.size}) --")
                    rep.recentLogs.takeLast(20).forEach { appendLine(it) }
                }
            }.trimEnd()
            blocks.add(sanitize(block))
        }
        val legacyFile = File(context.applicationContext.filesDir, LEGACY_CRASH_FILE_NAME)
        if (legacyFile.exists()) {
            runCatching { legacyFile.readText(Charsets.UTF_8).trim() }
                .getOrNull()
                ?.takeIf { it.isNotBlank() }
                ?.let { blocks.add(sanitize(it)) }
        }
        val joined = blocks.joinToString(CRASH_SEPARATOR).trim()
        return joined.ifBlank { null }
    }

    suspend fun flushPendingReportsToGatewayIfNeeded(
        context: Context,
        prefs: PreferencesManager,
        apiClient: ApiClient?
    ) {
        if (apiClient == null || !prefs.isPaired() || prefs.isDemoMode) return
        if (!flushingUploads.compareAndSet(false, true)) return
        try {
            val batch = synchronized(lock) { pendingUploadReports.take(5) }
            if (batch.isEmpty()) return
            val ok = apiClient.uploadClientDiagnosticReports(batch)
            if (ok) {
                val sentIds = batch.map { it.id }.toSet()
                val remaining = synchronized(lock) {
                    pendingUploadReports.removeAll { it.id in sentIds }
                    pendingUploadReports.toList()
                }
                withContext(Dispatchers.IO) {
                    runCatching { writeReportsJsonFile(pendingUploadsFile(context.applicationContext), remaining) }
                }
                record("DiagSync", "Uploaded ${batch.size} crash/hang report(s) to gateway")
            }
        } finally {
            flushingUploads.set(false)
        }
    }

    private fun writeOfflineSnapshotMirror(context: Context, markdownOverride: String? = null) {
        val extDir = context.applicationContext.getExternalFilesDir("Diagnostics") ?: return
        extDir.mkdirs()
        val md = markdownOverride ?: buildOfflineLocalMarkdown(context)
        File(extDir, "latest-diagnostic.md").writeText(md, Charsets.UTF_8)
    }

    private fun buildOfflineLocalMarkdown(context: Context): String {
        val nowStr = formatIsoTimestamp(System.currentTimeMillis())
        val appVersion = resolveAppVersion(context)
        val localReports = snapshotSavedReports()
        val currentLogs = recentEntries(120)
        val prevLogs = previousSessionEntries(60)
        return buildString {
            appendLine("# Multigravity 本地现场诊断快照")
            appendLine()
            appendLine("| 项目 | 值 |")
            appendLine("| --- | --- |")
            appendLine("| 生成时间 | `$nowStr` |")
            appendLine("| 平台 / 机型 | `Android ${Build.VERSION.RELEASE} (API ${Build.VERSION.SDK_INT})` · `${Build.MANUFACTURER} ${Build.MODEL}` |")
            appendLine("| App 版本 | `$appVersion` |")
            appendLine("| 当前页面 | `$currentScreen` |")
            appendLine()
            appendLocalCrashSection(this, localReports)
            appendFileTransferSection(this, currentLogs, prevLogs)
            appendLogBlock(this, "客户端近期日志（当前会话 · ${currentLogs.size} 条）", currentLogs)
            if (prevLogs.isNotEmpty()) {
                appendLogBlock(this, "上次会话尾部日志（${prevLogs.size} 条）", prevLogs)
            }
        }.trimEnd()
    }

    private fun appendLocalCrashSection(sb: StringBuilder, reports: List<ClientDiagnosticReport>) {
        sb.appendLine("## 崩溃与主线程卡死记录（本机 · ${reports.size} 条）")
        sb.appendLine()
        if (reports.isEmpty()) {
            sb.appendLine("_本机近期无未处理崩溃、ANR 或主线程卡死记录。_")
            sb.appendLine()
            return
        }
        reports.take(8).forEachIndexed { idx, rep ->
            val mtLabel = when (rep.mainThread) {
                true -> "主线程"
                false -> "后台线程"
                null -> "未知线程"
            }
            sb.appendLine("### ${idx + 1}. [${rep.kind}] ${sanitize(rep.title.ifBlank { rep.kind })}")
            sb.appendLine()
            sb.appendLine("- 时间：`${rep.createdAt.ifBlank { "-" }}` | 线程：`$mtLabel` | 页面：`${rep.screen.ifBlank { "-" }}` | 版本：`${rep.appVersion.ifBlank { "-" }}` | ID：`${rep.id}`")
            sb.appendLine()
            sb.appendLine("```text")
            sb.appendLine(sanitize(rep.summary))
            sb.appendLine("```")
            if (rep.recentLogs.isNotEmpty()) {
                sb.appendLine()
                sb.appendLine("**崩前操作/网络日志（最近 ${rep.recentLogs.size} 条）**")
                sb.appendLine("```text")
                rep.recentLogs.forEach { sb.appendLine(sanitize(it)) }
                sb.appendLine("```")
            }
            sb.appendLine()
        }
    }

    private fun appendFileTransferSection(sb: StringBuilder, currentLogs: List<String>, prevLogs: List<String>) {
        val fileLines = (prevLogs + currentLogs).filter {
            it.contains("[File]") || it.contains("[Attachment]") || it.contains("/api/v1/files/") || it.contains("/api/v1/attachments")
        }
        sb.appendLine("## 文件传输与文档加载记录（${fileLines.size} 条）")
        sb.appendLine()
        if (fileLines.isEmpty()) {
            sb.appendLine("_近期无文件传输异常或慢请求记录。_")
            sb.appendLine()
            return
        }
        sb.appendLine("```text")
        fileLines.takeLast(50).forEach { sb.appendLine(it) }
        sb.appendLine("```")
        sb.appendLine()
    }

    private fun appendLogBlock(sb: StringBuilder, title: String, lines: List<String>) {
        sb.appendLine("## $title")
        sb.appendLine()
        if (lines.isEmpty()) {
            sb.appendLine("_(empty)_")
            sb.appendLine()
            return
        }
        sb.appendLine("```text")
        lines.forEach { sb.appendLine(it) }
        sb.appendLine("```")
        sb.appendLine()
    }

    suspend fun buildFieldDiagnosticMarkdown(
        context: Context,
        prefs: PreferencesManager,
        connectionManager: ConnectionManager?,
        apiClient: ApiClient?,
        probeReportMarkdown: String? = null,
        gatewayLines: Int = 120
    ): QuadrupleDiagMarkdown {
        val appCtx = context.applicationContext
        flushPendingReportsToGatewayIfNeeded(appCtx, prefs, apiClient)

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

        val localReports = snapshotSavedReports()
        val gwResult = if (apiClient != null && !baseUrl.isNullOrBlank()) {
            apiClient.fetchGatewayDiagnosticLogs(lines = gatewayLines)
        } else {
            GatewayDiagnosticLogsResult(ok = false, error = "gateway not paired")
        }
        val clientLogs = recentEntries(120)
        val prevLogs = previousSessionEntries(60)
        val gwStatusText = if (gwResult.ok) {
            "v${gwResult.gatewayVersion.ifBlank { "?" }} (${gwResult.gatewayOs}/${gwResult.gatewayArch}) · " +
                "uptime=${gwResult.uptimeSec}s · upstream=${if (gwResult.upstreamConnected) "connected" else "disconnected"}" +
                if (gwResult.upstreamReason.isNotBlank()) " (${sanitize(gwResult.upstreamReason)})" else ""
        } else {
            "unavailable (${sanitize(gwResult.error ?: "unknown")})"
        }

        val localIds = localReports.map { it.id }.toSet()
        val remoteReports = gwResult.clientReports.filter { it.id !in localIds }

        val md = buildString {
            appendLine("# Multigravity 现场诊断报告")
            appendLine()
            appendLine("> 已自动脱敏 Token、Cookie、配对链接、私钥与邮箱，可直接转发排障。")
            appendLine()
            appendLine("## 环境与链路概览")
            appendLine()
            appendLine("| 项目 | 值 |")
            appendLine("| --- | --- |")
            appendLine("| 导出时间 | `$nowStr` |")
            appendLine("| 平台 / 机型 | `Android ${Build.VERSION.RELEASE} (API ${Build.VERSION.SDK_INT})` · `${Build.MANUFACTURER} ${Build.MODEL}` |")
            appendLine("| App 版本 | `$appVersion` |")
            appendLine("| 当前页面 | `$currentScreen` |")
            appendLine("| 网络与路由 | `$netType` · `${sanitize(routeSummary)}` |")
            appendLine("| 电脑端网关 | `$gwStatusText` |")
            appendLine("| 实时活动 (Live Updates) | `${LiveUpdateSupport.formatDiagnosticSummary(context)}` |")
            appendLine("| 无障碍服务 | `${formatAccessibilitySummary(context)}` |")
            appendLine("| 系统 WebView | `${formatWebViewSummary()}` |")
            appendLine("| 离线公式渲染 (KaTeX) | `${KaTeXRenderEngine.formatDiagnosticSummary()}` |")
            appendLine()

            if (!probeReportMarkdown.isNullOrBlank()) {
                appendLine("## 四步链路自检")
                appendLine()
                appendLine("```text")
                appendLine(sanitize(probeReportMarkdown.trim()))
                appendLine("```")
                appendLine()
            }

            appendLocalCrashSection(this, localReports)

            if (remoteReports.isNotEmpty()) {
                appendLine("## 网关留存的其他端近期崩溃记录（${remoteReports.size} 条）")
                appendLine()
                remoteReports.take(8).forEachIndexed { idx, rep ->
                    val mtLabel = when (rep.mainThread) {
                        true -> "主线程"
                        false -> "后台线程"
                        null -> "未知线程"
                    }
                    appendLine("### ${idx + 1}. [${rep.platform}/${rep.kind}] ${sanitize(rep.title.ifBlank { rep.kind })}")
                    appendLine()
                    appendLine("- 时间：`${rep.createdAt.ifBlank { rep.receivedAt }.ifBlank { "-" }}` | 设备：`${rep.device.ifBlank { "-" }}` | 系统：`${rep.osVersion.ifBlank { "-" }}` | 线程：`$mtLabel` | 页面：`${rep.screen.ifBlank { "-" }}`")
                    appendLine()
                    appendLine("```text")
                    appendLine(sanitize(rep.summary))
                    appendLine("```")
                    if (rep.recentLogs.isNotEmpty()) {
                        appendLine("```text")
                        rep.recentLogs.forEach { appendLine(sanitize(it)) }
                        appendLine("```")
                    }
                    appendLine()
                }
            }

            appendFileTransferSection(this, clientLogs, prevLogs)
            appendLogBlock(this, "客户端近期日志（当前会话 · ${clientLogs.size} 条）", clientLogs)
            if (prevLogs.isNotEmpty()) {
                appendLogBlock(this, "上次会话尾部日志（${prevLogs.size} 条）", prevLogs)
            }

            if (gwResult.ok) {
                appendLogBlock(
                    this,
                    "电脑端网关近期日志（${gwResult.lines.size}/${gwResult.totalBuffered} 条）",
                    gwResult.lines.map { sanitize(it) }
                )
            } else {
                appendLine("## 电脑端网关近期日志")
                appendLine()
                appendLine("_拉取失败：${sanitize(gwResult.error ?: "unreachable")}_")
                appendLine()
            }
        }.trimEnd()

        return QuadrupleDiagMarkdown(
            markdown = md,
            hasCrashReport = localReports.isNotEmpty() || readSavedCrashes(appCtx) != null,
            hasGatewayLogs = gwResult.ok && gwResult.lines.isNotEmpty(),
            hasRemoteClientReports = remoteReports.isNotEmpty()
        )
    }

    data class QuadrupleDiagMarkdown(
        val markdown: String,
        val hasCrashReport: Boolean,
        val hasGatewayLogs: Boolean,
        val hasRemoteClientReports: Boolean
    )

    suspend fun exportFieldDiagnosticMarkdownFile(
        context: Context,
        prefs: PreferencesManager,
        connectionManager: ConnectionManager?,
        apiClient: ApiClient?,
        probeReportMarkdown: String? = null,
        gatewayLines: Int = 120
    ): FieldLogExportResult {
        val appCtx = context.applicationContext
        val built = buildFieldDiagnosticMarkdown(
            context = appCtx,
            prefs = prefs,
            connectionManager = connectionManager,
            apiClient = apiClient,
            probeReportMarkdown = probeReportMarkdown,
            gatewayLines = gatewayLines
        )
        val file = withContext(Dispatchers.IO) {
            val exportDir = File(appCtx.cacheDir, "exports").apply { mkdirs() }
            exportDir.listFiles()
                ?.filter { it.isFile && it.name.startsWith("multigravity-diag-") }
                ?.sortedByDescending { it.lastModified() }
                ?.drop(4)
                ?.forEach { it.delete() }
            val stamp = SimpleDateFormat("yyyyMMdd-HHmmss", Locale.US).format(Date())
            val outFile = File(exportDir, "multigravity-diag-$stamp.md")
            outFile.writeText(built.markdown, Charsets.UTF_8)
            runCatching { writeOfflineSnapshotMirror(appCtx, built.markdown) }
            outFile
        }
        return FieldLogExportResult(
            file = file,
            report = built.markdown,
            hasCrashReport = built.hasCrashReport,
            hasGatewayLogs = built.hasGatewayLogs,
            hasRemoteClientReports = built.hasRemoteClientReports
        )
    }

    suspend fun shareDiagnosticMarkdownFile(context: Context, file: File, chooserTitle: String) {
        val uri = withContext(Dispatchers.IO) {
            FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", file)
        }
        withContext(Dispatchers.Main) {
            val intent = Intent(Intent.ACTION_SEND).apply {
                type = "text/markdown"
                putExtra(Intent.EXTRA_STREAM, uri)
                putExtra(Intent.EXTRA_SUBJECT, file.name)
                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            }
            context.startActivity(
                Intent.createChooser(intent, chooserTitle).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            )
        }
    }

    suspend fun buildFieldDiagnosticReport(
        context: Context,
        prefs: PreferencesManager,
        connectionManager: ConnectionManager?,
        apiClient: ApiClient?,
        gatewayLines: Int = 120
    ): FieldLogCopyResult {
        val built = buildFieldDiagnosticMarkdown(context, prefs, connectionManager, apiClient, null, gatewayLines)
        return FieldLogCopyResult(
            report = built.markdown,
            hasCrashReport = built.hasCrashReport,
            hasGatewayLogs = built.hasGatewayLogs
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

    private fun readReportsJsonFile(file: File): List<ClientDiagnosticReport> {
        if (!file.exists()) return emptyList()
        return runCatching {
            val arr = JSONArray(file.readText(Charsets.UTF_8))
            buildList {
                for (i in 0 until arr.length()) {
                    val obj = arr.optJSONObject(i) ?: continue
                    add(parseClientReportJson(obj))
                }
            }
        }.getOrDefault(emptyList())
    }

    private fun writeReportsJsonFile(file: File, reports: List<ClientDiagnosticReport>) {
        val arr = JSONArray()
        reports.forEach { arr.put(toClientReportJson(it)) }
        file.parentFile?.mkdirs()
        val tmp = File(file.parentFile, "${file.name}.tmp")
        tmp.writeText(arr.toString(), Charsets.UTF_8)
        if (!tmp.renameTo(file)) {
            file.writeText(arr.toString(), Charsets.UTF_8)
            tmp.delete()
        }
    }

    internal fun toClientReportJson(rep: ClientDiagnosticReport): JSONObject = JSONObject().apply {
        put("id", rep.id)
        if (rep.receivedAt.isNotBlank()) put("received_at", rep.receivedAt)
        if (rep.createdAt.isNotBlank()) put("created_at", rep.createdAt)
        put("platform", rep.platform)
        if (rep.osVersion.isNotBlank()) put("os_version", rep.osVersion)
        if (rep.device.isNotBlank()) put("device", rep.device)
        if (rep.appVersion.isNotBlank()) put("app_version", rep.appVersion)
        put("kind", rep.kind)
        if (rep.title.isNotBlank()) put("title", rep.title)
        if (rep.screen.isNotBlank()) put("screen", rep.screen)
        if (rep.mainThread != null) put("main_thread", rep.mainThread)
        put("summary", rep.summary)
        if (rep.recentLogs.isNotEmpty()) {
            val arr = JSONArray()
            rep.recentLogs.forEach { arr.put(it) }
            put("recent_logs", arr)
        }
    }

    internal fun parseClientReportJson(obj: JSONObject): ClientDiagnosticReport {
        val logsArr = obj.optJSONArray("recent_logs")
        val logs = buildList {
            if (logsArr != null) {
                for (i in 0 until logsArr.length()) {
                    val line = logsArr.optString(i, "")
                    if (line.isNotBlank()) add(line)
                }
            }
        }
        val mt: Boolean? = if (obj.has("main_thread") && !obj.isNull("main_thread")) {
            obj.optBoolean("main_thread")
        } else {
            null
        }
        return ClientDiagnosticReport(
            id = obj.optString("id", ""),
            receivedAt = obj.optString("received_at", ""),
            createdAt = obj.optString("created_at", ""),
            platform = obj.optString("platform", "unknown"),
            osVersion = obj.optString("os_version", ""),
            device = obj.optString("device", ""),
            appVersion = obj.optString("app_version", ""),
            kind = obj.optString("kind", "crash"),
            title = obj.optString("title", ""),
            screen = obj.optString("screen", ""),
            mainThread = mt,
            summary = obj.optString("summary", ""),
            recentLogs = logs
        )
    }

    internal fun formatAccessibilitySummary(context: Context): String {
        val am = context.getSystemService(Context.ACCESSIBILITY_SERVICE) as? AccessibilityManager
        val enabled = runCatching { am?.isEnabled == true }.getOrDefault(false)
        val touchExploration = runCatching { am?.isTouchExplorationEnabled == true }.getOrDefault(false)
        val services = linkedSetOf<String>()
        runCatching {
            val list = am?.getEnabledAccessibilityServiceList(AccessibilityServiceInfo.FEEDBACK_ALL_MASK).orEmpty()
            for (info in list) {
                val id = info.id?.trim().orEmpty()
                if (id.isNotEmpty()) {
                    services.add(id)
                } else {
                    val pkg = info.resolveInfo?.serviceInfo?.packageName.orEmpty()
                    val cls = info.resolveInfo?.serviceInfo?.name.orEmpty()
                    if (pkg.isNotEmpty()) services.add("$pkg/$cls")
                }
            }
        }
        runCatching {
            val raw = Settings.Secure.getString(
                context.contentResolver,
                Settings.Secure.ENABLED_ACCESSIBILITY_SERVICES
            ).orEmpty()
            raw.split(':').map { it.trim() }.filter { it.isNotEmpty() }.forEach { services.add(it) }
        }
        return formatAccessibilitySummaryParts(
            enabled = enabled,
            touchExploration = touchExploration,
            serviceIds = services.toList()
        )
    }

    internal fun formatAccessibilitySummaryParts(
        enabled: Boolean,
        touchExploration: Boolean,
        serviceIds: List<String>
    ): String {
        val cleaned = serviceIds.map { it.trim() }.filter { it.isNotEmpty() }.distinct()
        val listSummary = if (cleaned.isEmpty()) {
            "none"
        } else {
            val shown = cleaned.take(6).joinToString(", ") { sanitize(it) }
            if (cleaned.size > 6) "$shown (+${cleaned.size - 6} more)" else shown
        }
        return "enabled=$enabled · touchExploration=$touchExploration · services(${cleaned.size})=$listSummary"
    }

    private fun formatWebViewSummary(): String {
        val pkg = runCatching { WebView.getCurrentWebViewPackage() }.getOrNull()
        val versionCode = pkg?.let {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) it.longVersionCode
            else @Suppress("DEPRECATION") it.versionCode.toLong()
        }
        return formatWebViewPackageSummary(
            packageName = pkg?.packageName,
            versionName = pkg?.versionName,
            versionCode = versionCode
        )
    }

    internal fun formatWebViewPackageSummary(
        packageName: String?,
        versionName: String?,
        versionCode: Long?
    ): String {
        val pkg = packageName?.trim().orEmpty()
        val ver = versionName?.trim().orEmpty()
        if (pkg.isEmpty() && ver.isEmpty()) return "unavailable"
        val codeSuffix = if (versionCode != null && versionCode > 0L) " ($versionCode)" else ""
        return listOf(pkg, ver).filter { it.isNotEmpty() }.joinToString(" ") + codeSuffix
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

    private fun formatTimeOnly(epochMs: Long): String =
        java.time.Instant.ofEpochMilli(epochMs)
            .atZone(java.time.ZoneId.systemDefault())
            .format(timeOnlyFormatter)

    private fun formatIsoTimestamp(epochMs: Long): String =
        java.time.Instant.ofEpochMilli(epochMs)
            .atZone(java.time.ZoneId.systemDefault())
            .format(isoTimestampFormatter)
}
