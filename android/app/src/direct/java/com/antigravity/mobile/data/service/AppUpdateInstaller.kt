package com.antigravity.mobile.data.service

import android.content.Context
import android.content.Intent
import android.content.pm.PackageInfo
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.provider.Settings
import android.util.Log
import androidx.core.content.FileProvider
import com.antigravity.mobile.BuildConfig
import com.antigravity.mobile.ui.util.loc
import java.io.BufferedOutputStream
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.io.InputStream
import java.security.MessageDigest
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.job
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import okhttp3.Call
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response

/**
 * Direct-distribution in-app update manager & APK installer (GitHub Releases + multi-mirror racing).
 *
 * Strictly compiled ONLY into the `direct` Gradle flavor. The `play` flavor compiles a zero-permission
 * no-op implementation so Google Play policy scanners never see APK download or installation APIs.
 */
object AppUpdateInstaller {
    private const val TAG = "AppUpdateInstaller"
    private const val USER_AGENT = "Multigravity-Android"
    private const val PREFS_NAME = "agy_standard_prefs"
    private const val KEY_LAST_CHECK_MS = "app_update_last_check_ms"
    private const val KEY_UPDATE_CHANNEL = "app_update_channel"
    private const val BACKGROUND_CHECK_INTERVAL_MS = 6L * 60L * 60L * 1000L // 6 hours
    private const val UPDATES_SUBDIR = "updates"

    // Pinned official Multigravity Android Release signing certificate SHA-256 (AGENTS.md Rule 2).
    internal const val OFFICIAL_RELEASE_CERT_SHA256 =
        "79d815b505c18144ae72e730380243a65bfdc63d5e134e7770eb3d902d355ca9"

    private val SHA256_HEX_REGEX = Regex("^[0-9a-f]{64}$")

    internal data class ArchiveSignatureVerification(
        val isTrusted: Boolean,
        val signatureDiffersFromInstalled: Boolean,
        val reason: String? = null
    )

    internal fun normalizeValidSha256Hex(raw: String?): String? {
        val clean = raw?.trim()?.lowercase() ?: return null
        return clean.takeIf { SHA256_HEX_REGEX.matches(it) }
    }

    /**
     * Fail-closed signing certificate pinning evaluation:
     * - Empty / unreadable archive signers always fail closed.
     * - Release builds strictly require [OFFICIAL_RELEASE_CERT_SHA256].
     * - Debug builds additionally allow matching the currently installed debug cert for local testing.
     * - [ArchiveSignatureVerification.signatureDiffersFromInstalled] is ONLY true when the archive
     *   is verified signed by [OFFICIAL_RELEASE_CERT_SHA256] AND differs from a legacy installed cert.
     */
    internal fun evaluateArchiveSigningCertificates(
        archiveDigests: Set<String>,
        installedDigests: Set<String>,
        isDebugBuild: Boolean
    ): ArchiveSignatureVerification {
        val normalizedArchive = archiveDigests.mapNotNull { normalizeValidSha256Hex(it) }.toSet()
        if (normalizedArchive.isEmpty()) {
            return ArchiveSignatureVerification(
                isTrusted = false,
                signatureDiffersFromInstalled = false,
                reason = "Archive signing certificate missing or unreadable"
            )
        }
        val normalizedInstalled = installedDigests.mapNotNull { normalizeValidSha256Hex(it) }.toSet()
        val signedByOfficial = normalizedArchive.contains(OFFICIAL_RELEASE_CERT_SHA256)
        val allowedDebugMatch = isDebugBuild &&
            normalizedInstalled.isNotEmpty() &&
            normalizedInstalled.intersect(normalizedArchive).isNotEmpty()

        if (!signedByOfficial && !allowedDebugMatch) {
            return ArchiveSignatureVerification(
                isTrusted = false,
                signatureDiffersFromInstalled = false,
                reason = "Archive signing certificate does not match pinned official release key"
            )
        }

        val differsFromInstalled = signedByOfficial &&
            normalizedInstalled.isNotEmpty() &&
            normalizedInstalled.intersect(normalizedArchive).isEmpty()

        return ArchiveSignatureVerification(
            isTrusted = true,
            signatureDiffersFromInstalled = differsFromInstalled
        )
    }

    // Racing & stall-watchdog parameters for smooth downloads across both Mainland China and overseas.
    internal const val MAX_APK_DOWNLOAD_BYTES = 256L * 1024L * 1024L // 256 MiB hard download ceiling
    internal const val MAX_METADATA_BODY_BYTES = 2 * 1024 * 1024 // 2 MiB ceiling for release JSON / checksums / notes
    private const val RACE_PROLOGUE_BYTES = 64 * 1024 // 64 KB real APK bytes proves actual bandwidth
    private const val RACE_TIMEOUT_MS = 10_000L
    private const val RACE_WAVE_SIZE = 4
    private const val DIRECT_HEAD_START_MS = 250L
    private const val MIRROR_HEAD_START_MS = 350L
    private const val STREAM_BUFFER_SIZE = 64 * 1024
    private const val OUTPUT_BUFFER_SIZE = 128 * 1024
    private const val PROGRESS_EMIT_INTERVAL_MS = 150L
    private const val STALL_TIMEOUT_WITH_BACKUP_MS = 6_000L
    private const val STALL_TIMEOUT_LAST_RESORT_MS = 15_000L
    private const val LOW_SPEED_GRACE_MS = 3_500L
    private const val LOW_SPEED_WINDOW_MS = 5_000L
    private const val MIN_ACCEPTABLE_BYTES_PER_SEC = 40L * 1024L
    private const val LOW_SPEED_MIN_REMAINING_BYTES = 512L * 1024L

    const val isSupported: Boolean = true

    private val scope = CoroutineScope(Dispatchers.IO + SupervisorJob())
    private val _state = MutableStateFlow<AppUpdateState>(AppUpdateState.Idle)
    val state: StateFlow<AppUpdateState> = _state.asStateFlow()
    private val _channel = MutableStateFlow(AppUpdateChannel.STABLE)
    val channel: StateFlow<AppUpdateChannel> = _channel.asStateFlow()
    private val channelLock = Any()
    @Volatile
    private var channelLoaded: Boolean = false

    @Volatile
    private var checkJob: Job? = null
    private val checkGenCounter = AtomicLong(0L)
    private val checkCallbacksLock = Any()
    private var checkInFlight: Boolean = false
    private val pendingCheckCallbacks = mutableListOf<(AppUpdateState) -> Unit>()

    @Volatile
    private var downloadJob: Job? = null
    private val downloadGenCounter = AtomicLong(0L)
    private val resumeInstallInFlight = AtomicBoolean(false)

    /**
     * Warms the persisted update channel off the main thread during Application startup.
     */
    fun init(context: Context) {
        val appContext = context.applicationContext
        scope.launch {
            runCatching { ensureChannelLoaded(appContext) }
        }
    }

    /**
     * Loads the persisted direct-update channel (once per process) and auto-pins existing
     * pre-release installs to [AppUpdateChannel.BETA] so they are not silently dropped back to
     * Stable-only checks after upgrading to a Stable release.
     */
    fun ensureChannelLoaded(context: Context): AppUpdateChannel {
        if (channelLoaded) return _channel.value
        val appContext = context.applicationContext
        synchronized(channelLock) {
            if (channelLoaded) return _channel.value
            val prefs = appContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
            val stored = prefs.getString(KEY_UPDATE_CHANNEL, null)
            val installedVersion = getInstalledVersionName(appContext)
            val resolved = AppUpdateParser.resolveEffectiveChannel(stored, installedVersion)
            if (AppUpdateParser.shouldPersistAutoBetaChannel(stored, installedVersion)) {
                prefs.edit().putString(KEY_UPDATE_CHANNEL, AppUpdateChannel.BETA.prefValue).apply()
            }
            _channel.value = resolved
            channelLoaded = true
            return resolved
        }
    }

    /**
     * Persists a new update channel (`stable` or `beta`), clears stale update state from the
     * previous channel, and optionally triggers an immediate unthrottled check.
     * Returns false if an APK download is currently in progress.
     */
    fun setUpdateChannel(
        context: Context,
        target: AppUpdateChannel,
        checkImmediately: Boolean = true,
        onComplete: ((AppUpdateState) -> Unit)? = null
    ): Boolean {
        if (_state.value is AppUpdateState.Downloading) {
            return false
        }
        val appContext = context.applicationContext
        synchronized(channelLock) {
            appContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
                .edit()
                .putString(KEY_UPDATE_CHANNEL, target.prefValue)
                .apply()
            _channel.value = target
            channelLoaded = true
        }
        synchronized(checkCallbacksLock) {
            checkGenCounter.incrementAndGet()
            checkJob?.cancel()
            checkJob = null
            checkInFlight = false
            pendingCheckCallbacks.clear()
            _state.value = AppUpdateState.Idle
        }
        if (checkImmediately) {
            checkNow(appContext, silent = false, forceRestart = true, onComplete = onComplete)
        } else {
            onComplete?.invoke(_state.value)
        }
        return true
    }

    internal fun readBoundedUtf8Body(
        input: InputStream,
        maxBytes: Int = MAX_METADATA_BODY_BYTES
    ): String {
        val limit = maxBytes.coerceAtLeast(1)
        val out = java.io.ByteArrayOutputStream()
        val buf = ByteArray(8192)
        var total = 0
        while (true) {
            val n = input.read(buf)
            if (n < 0) break
            if (n == 0) continue
            total += n
            if (total > limit) {
                throw IOException("Metadata response exceeds $limit bytes")
            }
            out.write(buf, 0, n)
        }
        return out.toString(Charsets.UTF_8.name())
    }

    private fun readBoundedResponseText(
        body: okhttp3.ResponseBody?,
        maxBytes: Int = MAX_METADATA_BODY_BYTES
    ): String? {
        if (body == null) return null
        val declared = body.contentLength()
        if (declared > maxBytes.toLong()) {
            throw IOException("Metadata response Content-Length ($declared) exceeds $maxBytes bytes")
        }
        return body.byteStream().use { readBoundedUtf8Body(it, maxBytes) }
    }

    internal val probeClient: OkHttpClient by lazy {
        SharedOkHttpClient.newBuilder()
            .connectTimeout(4, TimeUnit.SECONDS)
            .readTimeout(6, TimeUnit.SECONDS)
            .callTimeout(10, TimeUnit.SECONDS)
            .followRedirects(true)
            // Never permit HTTPS -> HTTP downgrade redirects from GitHub or third-party mirrors.
            .followSslRedirects(false)
            .build()
    }

    internal val downloadClient: OkHttpClient by lazy {
        SharedOkHttpClient.newBuilder()
            .connectTimeout(5, TimeUnit.SECONDS)
            .readTimeout(10, TimeUnit.SECONDS)
            .retryOnConnectionFailure(true)
            .followRedirects(true)
            // Never permit HTTPS -> HTTP downgrade redirects during APK downloads.
            .followSslRedirects(false)
            .build()
    }

    internal fun resolveSafeUpdateFile(updatesDir: File, rawFileName: String): File? {
        val safeName = AppUpdateParser.sanitizeApkFileName(rawFileName) ?: return null
        val candidate = File(updatesDir, safeName)
        return runCatching {
            if (candidate.canonicalFile.parentFile == updatesDir.canonicalFile) candidate else null
        }.getOrNull()
    }

    private data class DownloadCandidate(
        val url: String,
        val usingMirror: Boolean
    )

    private class RacedStream(
        val candidate: DownloadCandidate,
        val call: Call,
        val response: Response,
        val input: InputStream,
        val prologue: ByteArray,
        val prologueLength: Int,
        val contentLength: Long,
        val prologueElapsedMs: Long
    ) {
        fun closeQuietly() {
            runCatching { input.close() }
            runCatching { response.close() }
            runCatching { call.cancel() }
        }
    }

    fun cleanupOldApks(context: Context) {
        scope.launch {
            runCatching {
                val dir = File(context.applicationContext.cacheDir, UPDATES_SUBDIR)
                if (dir.exists() && dir.isDirectory) {
                    val currentVer = getInstalledVersionName(context.applicationContext)
                    dir.listFiles()?.forEach { file ->
                        val fileVer = AppUpdateParser.extractVersionFromApkFileName(file.name)
                        if (file.name.endsWith(".tmp") ||
                            fileVer == null ||
                            !AppUpdateParser.isNewerVersion(fileVer, currentVer)
                        ) {
                            file.delete()
                        }
                    }
                }
            }
        }
    }

    /**
     * Silent throttled background check (at most once per 6h). Never surfaces errors to the user.
     */
    fun checkInBackgroundIfNeeded(context: Context) {
        val appContext = context.applicationContext
        ensureChannelLoaded(appContext)
        cleanupOldApks(appContext)

        val currentState = _state.value
        if (currentState is AppUpdateState.Checking ||
            currentState is AppUpdateState.Downloading ||
            currentState is AppUpdateState.Available ||
            currentState is AppUpdateState.ReadyToInstall ||
            currentState is AppUpdateState.NeedsInstallPermission
        ) {
            return
        }

        val prefs = appContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
        val lastCheck = prefs.getLong(KEY_LAST_CHECK_MS, 0L)
        val now = System.currentTimeMillis()
        if (now - lastCheck < BACKGROUND_CHECK_INTERVAL_MS) {
            return
        }

        checkNow(appContext, silent = true)
    }

    /**
     * Checks GitHub Releases (with automatic China mirror fallback) according to the active
     * [AppUpdateChannel]:
     * - [AppUpdateChannel.STABLE]: checks `/releases/latest` only (even if a pre-release build is
     *   currently installed, stopping further Beta prompts and waiting for the next higher Stable).
     * - [AppUpdateChannel.BETA]: checks both `/releases/tags/beta` and `/releases/latest` in
     *   parallel, tracking newer Betas and seamlessly upgrading when Stable reaches/surpasses Beta
     *   while remaining subscribed to future Beta cycles.
     */
    fun checkNow(
        context: Context,
        silent: Boolean = false,
        forceRestart: Boolean = false,
        onComplete: ((AppUpdateState) -> Unit)? = null
    ) {
        val appContext = context.applicationContext
        val currentState = _state.value
        if (currentState is AppUpdateState.Downloading) {
            onComplete?.invoke(currentState)
            return
        }
        synchronized(checkCallbacksLock) {
            if (forceRestart && checkInFlight) {
                checkGenCounter.incrementAndGet()
                checkJob?.cancel()
                checkJob = null
                checkInFlight = false
                pendingCheckCallbacks.clear()
            }
            if (onComplete != null) {
                pendingCheckCallbacks.add(onComplete)
            }
            if (checkInFlight) {
                if (!silent && _state.value !is AppUpdateState.Checking) {
                    _state.value = AppUpdateState.Checking
                }
                return
            }
            checkInFlight = true
            val checkGen = checkGenCounter.incrementAndGet()
            if (!silent) {
                _state.value = AppUpdateState.Checking
            }
            checkJob = scope.launch {
                var completedState: AppUpdateState? = null
                try {
                    val activeChannel = ensureChannelLoaded(appContext)
                    val installedVersion = getInstalledVersionName(appContext)
                    val result = fetchLatestRelease(installedVersion, activeChannel)
                    if (checkGenCounter.get() != checkGen) return@launch
                    val now = System.currentTimeMillis()
                    appContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
                        .edit()
                        .putLong(KEY_LAST_CHECK_MS, now)
                        .apply()

                    val nextState: AppUpdateState = result.fold(
                        onSuccess = { release ->
                            if (AppUpdateParser.isNewerVersion(release.versionName, installedVersion)) {
                                // Reuse already-downloaded verified APK ONLY if fail-closed SHA-256,
                                // package name, and pinned release signing certificate all verify.
                                val updatesDir = File(appContext.cacheDir, UPDATES_SUBDIR)
                                val cachedApk = resolveSafeUpdateFile(updatesDir, release.apkFileName)
                                if (cachedApk != null && cachedApk.exists()) {
                                    val expectedSha = normalizeValidSha256Hex(release.expectedSha256)
                                    if (expectedSha == null || !verifyApkIntegrity(appContext, cachedApk, expectedSha)) {
                                        Log.e(TAG, "Cached APK failed SHA-256/package verification; deleting ${cachedApk.name}")
                                        cachedApk.delete()
                                        AppUpdateState.Error(
                                            message = "安装包校验未通过，请重试或前往 GitHub 手动下载".loc,
                                            release = release
                                        )
                                    } else {
                                        val sigCheck = verifyArchiveSigningCertificate(appContext, cachedApk)
                                        if (!sigCheck.isTrusted) {
                                            Log.e(TAG, "Cached APK failed signing certificate pinning: ${sigCheck.reason}")
                                            cachedApk.delete()
                                            AppUpdateState.Error(
                                                message = "安装包签名校验未通过，已删除并取消安装，请前往 GitHub 官方发布页下载".loc,
                                                release = release
                                            )
                                        } else {
                                            AppUpdateState.ReadyToInstall(
                                                release = release,
                                                apkFilePath = cachedApk.absolutePath,
                                                signatureDiffers = sigCheck.signatureDiffersFromInstalled
                                            )
                                        }
                                    }
                                } else {
                                    AppUpdateState.Available(release)
                                }
                            } else {
                                AppUpdateState.UpToDate(installedVersion, now, activeChannel)
                            }
                        },
                        onFailure = { err ->
                            Log.w(TAG, "Update check failed (silent=$silent): ${err.message}")
                            if (silent && _state.value !is AppUpdateState.Checking) {
                                _state.value
                            } else {
                                AppUpdateState.Error("检查更新失败，请稍后重试".loc)
                            }
                        }
                    )

                    if (checkGenCounter.get() != checkGen) return@launch
                    _state.value = nextState
                    completedState = nextState
                } finally {
                    val callbacks = synchronized(checkCallbacksLock) {
                        if (checkGenCounter.get() != checkGen) {
                            emptyList()
                        } else {
                            checkInFlight = false
                            val copy = pendingCheckCallbacks.toList()
                            pendingCheckCallbacks.clear()
                            copy
                        }
                    }
                    if (callbacks.isNotEmpty()) {
                        val dispatchState = completedState ?: _state.value
                        withContext(NonCancellable + Dispatchers.Main) {
                            callbacks.forEach { cb -> runCatching { cb(dispatchState) } }
                        }
                    }
                }
            }
        }
    }

    fun downloadAndInstall(context: Context, release: AppReleaseInfo) {
        val appContext = context.applicationContext
        val gen = downloadGenCounter.incrementAndGet()
        downloadJob?.cancel()
        downloadJob = scope.launch {
            val updatesDir = File(appContext.cacheDir, UPDATES_SUBDIR).apply { mkdirs() }
            val targetFile = resolveSafeUpdateFile(updatesDir, release.apkFileName)
            if (targetFile == null) {
                Log.e(TAG, "Refusing APK download: unsafe apkFileName=${release.apkFileName}")
                if (downloadGenCounter.get() == gen) {
                    _state.value = AppUpdateState.Error(
                        message = "安装包校验未通过，请重试或前往 GitHub 手动下载".loc,
                        release = release
                    )
                }
                return@launch
            }
            val tempFile = File(updatesDir, "${targetFile.name}.$gen.tmp")
            try {
                // Clear stale completed APKs (leave active generation's temp file untouched).
                updatesDir.listFiles()?.forEach { file ->
                    if (file.name != tempFile.name && !file.name.endsWith(".tmp")) {
                        runCatching { file.delete() }
                    }
                }

                val allCandidates = buildDownloadCandidates(release)
                val failedUrls = LinkedHashSet<String>()

                var lastError: Throwable? = null
                var checksumMismatchCount = 0
                var downloadedSha256: String? = null
                val expectedHash = normalizeValidSha256Hex(release.expectedSha256)
                if (expectedHash == null) {
                    Log.e(TAG, "Refusing APK download: release ${release.versionName} missing valid 64-char SHA-256")
                    if (downloadGenCounter.get() == gen) {
                        _state.value = AppUpdateState.Error(
                            message = "安装包校验未通过，请重试或前往 GitHub 手动下载".loc,
                            release = release
                        )
                    }
                    return@launch
                }

                while (failedUrls.size < allCandidates.size) {
                    if (downloadGenCounter.get() != gen) return@launch
                    val remaining = allCandidates.filter { it.url !in failedUrls }
                    if (remaining.isEmpty()) break
                    val wave = remaining.take(RACE_WAVE_SIZE)

                    if (downloadGenCounter.get() == gen) {
                        _state.value = AppUpdateState.Downloading(
                            release = release,
                            downloadedBytes = 0L,
                            totalBytes = release.sizeBytes,
                            usingMirror = release.usedMirrorForCheck,
                            speedBytesPerSec = 0L,
                            selectingChannel = true
                        )
                    }

                    val raced = raceForFastestStream(wave, preferMirror = release.usedMirrorForCheck)

                    if (raced == null) {
                        wave.forEach { failedUrls.add(it.url) }
                        lastError = IOException("All candidates in wave failed or timed out")
                        continue
                    }

                    val hasBackupCandidates = allCandidates.any {
                        it.url != raced.candidate.url && it.url !in failedUrls
                    }

                    try {
                        val sha256 = streamFromRacedWithWatchdog(
                            raced = raced,
                            tempFile = tempFile,
                            release = release,
                            hasBackupCandidates = hasBackupCandidates,
                            expectedGen = gen
                        )
                        if (!sha256.equals(expectedHash, ignoreCase = true)) {
                            Log.e(
                                TAG,
                                "APK SHA-256 mismatch from ${raced.candidate.url}! expected=$expectedHash actual=$sha256"
                            )
                            checksumMismatchCount++
                            runCatching { tempFile.delete() }
                            failedUrls.add(raced.candidate.url)
                            lastError = IOException("SHA-256 mismatch")
                            continue
                        }
                        downloadedSha256 = sha256
                        lastError = null
                        break
                    } catch (ce: CancellationException) {
                        throw ce
                    } catch (e: Exception) {
                        Log.w(
                            TAG,
                            "APK stream failed (mirror=${raced.candidate.usingMirror}, url=${raced.candidate.url}): ${e.message}"
                        )
                        runCatching { tempFile.delete() }
                        failedUrls.add(raced.candidate.url)
                        lastError = e
                    } finally {
                        raced.closeQuietly()
                    }
                }

                if (downloadGenCounter.get() != gen) return@launch

                if (lastError != null || downloadedSha256 == null || !tempFile.exists()) {
                    val errMsg = if (checksumMismatchCount > 0 && checksumMismatchCount == failedUrls.size) {
                        "安装包校验未通过，请重试或前往 GitHub 手动下载".loc
                    } else {
                        "下载安装包失败，请检查网络或前往浏览器下载".loc
                    }
                    if (downloadGenCounter.get() == gen) {
                        _state.value = AppUpdateState.Error(
                            message = errMsg,
                            release = release
                        )
                    }
                    return@launch
                }

                if (!tempFile.renameTo(targetFile)) {
                    tempFile.copyTo(targetFile, overwrite = true)
                    runCatching { tempFile.delete() }
                }

                if (downloadGenCounter.get() != gen) return@launch

                // 2. Verify APK package name matches this app.
                if (!verifyApkPackageMatches(appContext, targetFile)) {
                    runCatching { targetFile.delete() }
                    if (downloadGenCounter.get() == gen) {
                        _state.value = AppUpdateState.Error(
                            message = "安装包结构异常，已取消安装".loc,
                            release = release
                        )
                    }
                    return@launch
                }

                // 3. Fail-closed signing certificate pinning verification.
                val sigVerification = verifyArchiveSigningCertificate(appContext, targetFile)
                if (!sigVerification.isTrusted) {
                    Log.e(TAG, "Downloaded APK failed signing certificate pinning: ${sigVerification.reason}")
                    runCatching { targetFile.delete() }
                    if (downloadGenCounter.get() == gen) {
                        _state.value = AppUpdateState.Error(
                            message = "安装包签名校验未通过，已删除并取消安装，请前往 GitHub 官方发布页下载".loc,
                            release = release
                        )
                    }
                    return@launch
                }
                val signatureDiffers = sigVerification.signatureDiffersFromInstalled

                // 4. Check Android unknown-sources permission before triggering system installer.
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O &&
                    !appContext.packageManager.canRequestPackageInstalls()
                ) {
                    if (downloadGenCounter.get() == gen) {
                        _state.value = AppUpdateState.NeedsInstallPermission(
                            release = release,
                            apkFilePath = targetFile.absolutePath,
                            signatureDiffers = signatureDiffers
                        )
                    }
                    return@launch
                }

                if (downloadGenCounter.get() != gen) return@launch

                _state.value = AppUpdateState.ReadyToInstall(
                    release = release,
                    apkFilePath = targetFile.absolutePath,
                    signatureDiffers = signatureDiffers
                )
                withContext(Dispatchers.Main) {
                    launchSystemInstaller(appContext, targetFile)
                }
            } catch (ce: CancellationException) {
                runCatching { tempFile.delete() }
                if (downloadGenCounter.get() == gen) {
                    _state.value = AppUpdateState.Available(release)
                }
                throw ce
            } catch (e: Exception) {
                Log.w(TAG, "Unexpected APK download/install failure: ${e.message}")
                runCatching { tempFile.delete() }
                if (downloadGenCounter.get() == gen) {
                    _state.value = AppUpdateState.Error(
                        message = "下载安装包失败，请检查网络或前往浏览器下载".loc,
                        release = release
                    )
                }
            }
        }
    }

    fun cancelDownload() {
        downloadGenCounter.incrementAndGet()
        downloadJob?.cancel()
        downloadJob = null
        val cur = _state.value
        if (cur is AppUpdateState.Downloading) {
            _state.value = AppUpdateState.Available(cur.release)
        }
    }

    fun openInstallPermissionSettings(context: Context) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val intent = Intent(
                Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                Uri.parse("package:${context.packageName}")
            ).apply {
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            }
            runCatching { context.startActivity(intent) }
        }
    }

    fun resumePendingInstall(context: Context): Boolean {
        val appContext = context.applicationContext
        val cur = _state.value
        val (release, path, _) = when (cur) {
            is AppUpdateState.ReadyToInstall -> Triple(cur.release, cur.apkFilePath, cur.signatureDiffers)
            is AppUpdateState.NeedsInstallPermission -> Triple(cur.release, cur.apkFilePath, cur.signatureDiffers)
            else -> return false
        }
        if (!resumeInstallInFlight.compareAndSet(false, true)) {
            return true
        }
        scope.launch {
            try {
                val apkFile = File(path)
                if (!apkFile.exists()) {
                    _state.value = AppUpdateState.Available(release)
                    return@launch
                }
                if (!verifyApkIntegrity(appContext, apkFile, release.expectedSha256)) {
                    Log.e(TAG, "Pending APK failed fail-closed integrity verification before install; deleting ${apkFile.name}")
                    apkFile.delete()
                    _state.value = AppUpdateState.Error(
                        message = "安装包校验未通过，请重试或前往 GitHub 手动下载".loc,
                        release = release
                    )
                    return@launch
                }
                val sigCheck = verifyArchiveSigningCertificate(appContext, apkFile)
                if (!sigCheck.isTrusted) {
                    Log.e(TAG, "Pending APK failed signing certificate pinning before install: ${sigCheck.reason}")
                    apkFile.delete()
                    _state.value = AppUpdateState.Error(
                        message = "安装包签名校验未通过，已删除并取消安装，请前往 GitHub 官方发布页下载".loc,
                        release = release
                    )
                    return@launch
                }
                withContext(Dispatchers.Main.immediate) {
                    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O &&
                        !appContext.packageManager.canRequestPackageInstalls()
                    ) {
                        openInstallPermissionSettings(appContext)
                    } else {
                        _state.value = AppUpdateState.ReadyToInstall(release, path, sigCheck.signatureDiffersFromInstalled)
                        launchSystemInstaller(appContext, apkFile)
                    }
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                Log.e(TAG, "Failed to verify/resume pending APK install: ${e.message}")
                _state.value = AppUpdateState.Error(
                    message = "安装包校验未通过，请重试或前往 GitHub 手动下载".loc,
                    release = release
                )
            } finally {
                resumeInstallInFlight.set(false)
            }
        }
        return true
    }

    fun dismissError() {
        val cur = _state.value
        if (cur is AppUpdateState.Error) {
            _state.value = if (cur.release != null) {
                AppUpdateState.Available(cur.release)
            } else {
                AppUpdateState.Idle
            }
        }
    }

    private fun launchSystemInstaller(context: Context, apkFile: File): Boolean {
        return runCatching {
            val contentUri = FileProvider.getUriForFile(
                context,
                "${context.packageName}.fileprovider",
                apkFile
            )
            val intent = Intent(Intent.ACTION_VIEW).apply {
                setDataAndType(contentUri, "application/vnd.android.package-archive")
                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            }
            context.startActivity(intent)
            true
        }.onFailure { e ->
            Log.e(TAG, "Failed to start system APK installer: ${e.message}")
        }.getOrDefault(false)
    }

    private fun buildDownloadCandidates(release: AppReleaseInfo): List<DownloadCandidate> {
        val direct = DownloadCandidate(release.directDownloadUrl, usingMirror = false)
        val mirrorUrls = release.mirrorDownloadUrls
            .ifEmpty { AppUpdateParser.buildMirrorUrls(release.directDownloadUrl) }
            .ifEmpty { listOf(release.mirrorDownloadUrl) }
            .filter { it.isNotBlank() && it != release.directDownloadUrl }
            .distinct()
        val mirrors = mirrorUrls.map { DownloadCandidate(it, usingMirror = true) }
        return if (release.usedMirrorForCheck) {
            mirrors + direct
        } else {
            listOf(direct) + mirrors
        }
    }

    internal fun resolveEffectiveBetaRelease(
        installedVersion: String,
        stableResult: Result<AppReleaseInfo>,
        betaResult: Result<AppReleaseInfo>
    ): Result<AppReleaseInfo> {
        val stable = stableResult.getOrNull()
        val beta = betaResult.getOrNull()
        if (stable != null && beta != null) {
            val preferred = AppUpdateParser.selectPreferredRelease(stable, beta)
                ?: return Result.failure(IllegalStateException("No candidate release available"))
            return Result.success(preferred)
        }
        if (stable != null) {
            if (AppUpdateParser.isNewerVersion(stable.versionName, installedVersion)) {
                return Result.success(stable)
            }
            return Result.failure(
                betaResult.exceptionOrNull() ?: IllegalStateException("Beta channel check failed")
            )
        }
        if (beta != null) {
            if (AppUpdateParser.isNewerVersion(beta.versionName, installedVersion)) {
                return Result.success(beta)
            }
            return Result.failure(
                stableResult.exceptionOrNull() ?: IllegalStateException("Stable channel check failed")
            )
        }
        return Result.failure(
            betaResult.exceptionOrNull()
                ?: stableResult.exceptionOrNull()
                ?: IllegalStateException("Update check failed")
        )
    }

    private suspend fun fetchLatestRelease(
        installedVersion: String,
        channel: AppUpdateChannel
    ): Result<AppReleaseInfo> {
        if (channel != AppUpdateChannel.BETA) {
            return fetchStableRelease()
        }
        return coroutineScope {
            val stableDeferred = async { fetchStableRelease() }
            val betaDeferred = async { fetchBetaRelease() }
            resolveEffectiveBetaRelease(
                installedVersion = installedVersion,
                stableResult = stableDeferred.await(),
                betaResult = betaDeferred.await()
            )
        }
    }

    private suspend fun fetchStableRelease(): Result<AppReleaseInfo> {
        return fetchChannelRelease(
            apiUrl = AppUpdateParser.GITHUB_LATEST_API_URL,
            checksumsMirrorUrls = AppUpdateParser.buildLatestChecksumsMirrorUrls(),
            releaseTagOverride = null,
            allowPrerelease = false,
            notesMirrorUrlsForVersion = { versionName ->
                AppUpdateParser.buildReleaseNotesMirrorUrls("v$versionName")
            }
        )
    }

    private suspend fun fetchBetaRelease(): Result<AppReleaseInfo> {
        return fetchChannelRelease(
            apiUrl = AppUpdateParser.GITHUB_BETA_API_URL,
            checksumsMirrorUrls = AppUpdateParser.buildBetaChecksumsMirrorUrls(),
            releaseTagOverride = AppUpdateParser.BETA_RELEASE_TAG,
            allowPrerelease = true,
            notesMirrorUrlsForVersion = { versionName ->
                AppUpdateParser.buildBetaReleaseNotesMirrorUrls("v$versionName")
            }
        )
    }

    private suspend fun fetchChannelRelease(
        apiUrl: String,
        checksumsMirrorUrls: List<String>,
        releaseTagOverride: String?,
        allowPrerelease: Boolean,
        notesMirrorUrlsForVersion: (String) -> List<String>
    ): Result<AppReleaseInfo> {
        // 1. Primary: Official GitHub Releases API (already carries official asset SHA-256 `digest`).
        val directResult = runCatching {
            val req = Request.Builder()
                .url(apiUrl)
                .header("Accept", "application/vnd.github+json")
                .header("User-Agent", USER_AGENT)
                .build()
            probeClient.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) error("HTTP ${resp.code}")
                val body = readBoundedResponseText(resp.body).orEmpty()
                val (release, checksumsUrl) = AppUpdateParser.parseGitHubRelease(
                    jsonBody = body,
                    allowPrerelease = allowPrerelease
                ) ?: error("No APK asset in release ($apiUrl)")
                val resolved = if (normalizeValidSha256Hex(release.expectedSha256) != null) {
                    release
                } else {
                    val sha256 = checksumsUrl?.let { fetchTextOrNull(it) }
                        ?.let {
                            AppUpdateParser.parseApkChecksum(
                                checksumsText = it,
                                preferredFileName = release.apkFileName
                            )?.second
                        }
                    release.copy(expectedSha256 = sha256)
                }
                if (normalizeValidSha256Hex(resolved.expectedSha256) == null) {
                    error("GitHub release missing valid SHA-256 checksum")
                }
                resolved
            }
        }
        if (directResult.isSuccess) return directResult

        // 2. Fallback: Race China mirrors for `checksums.txt` (+ release notes).
        return runCatching {
            val checksumsText = fetchFirstText(checksumsMirrorUrls) { text ->
                AppUpdateParser.buildReleaseFromChecksums(
                    checksumsText = text,
                    releaseTagOverride = releaseTagOverride,
                    allowPrerelease = allowPrerelease
                ) != null
            } ?: error("Mirror checksums unavailable")
            val parsedBase = AppUpdateParser.buildReleaseFromChecksums(
                checksumsText = checksumsText,
                releaseTagOverride = releaseTagOverride,
                allowPrerelease = allowPrerelease
            ) ?: error("Could not parse APK release from mirror checksums")
            if (normalizeValidSha256Hex(parsedBase.expectedSha256) == null) {
                error("Mirror checksums missing valid SHA-256")
            }
            val notesText = fetchFirstText(notesMirrorUrlsForVersion(parsedBase.versionName)) { text ->
                text.isNotBlank() && !text.trimStart().startsWith("<!DOCTYPE", ignoreCase = true)
            }.orEmpty()
            parsedBase.copy(releaseNotes = notesText.trim())
        }
    }

    private fun fetchTextOrNull(url: String): String? {
        return runCatching {
            val req = Request.Builder()
                .url(url)
                .header("User-Agent", USER_AGENT)
                .build()
            probeClient.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) return@use null
                readBoundedResponseText(resp.body)
            }
        }.getOrNull()
    }

    private suspend fun fetchFirstText(
        urls: List<String>,
        validator: (String) -> Boolean
    ): String? = coroutineScope {
        if (urls.isEmpty()) return@coroutineScope null
        val resultDeferred = CompletableDeferred<String?>()
        val activeCalls = CopyOnWriteArrayList<Call>()
        val remaining = AtomicInteger(urls.size)

        val jobs = urls.map { url ->
            launch(Dispatchers.IO) {
                var call: Call? = null
                try {
                    if (resultDeferred.isCompleted) return@launch
                    val req = Request.Builder()
                        .url(url)
                        .header("User-Agent", USER_AGENT)
                        .build()
                    val createdCall = probeClient.newCall(req)
                    call = createdCall
                    activeCalls.add(createdCall)
                    if (resultDeferred.isCompleted) {
                        createdCall.cancel()
                        return@launch
                    }
                    createdCall.execute().use { resp ->
                        if (!resp.isSuccessful) return@launch
                        val text = readBoundedResponseText(resp.body) ?: return@launch
                        if (validator(text)) {
                            resultDeferred.complete(text)
                        }
                    }
                } catch (ce: CancellationException) {
                    throw ce
                } catch (_: Exception) {
                    // Try other mirrors
                } finally {
                    if (remaining.decrementAndGet() == 0 && !resultDeferred.isCompleted) {
                        resultDeferred.complete(null)
                    }
                }
            }
        }

        try {
            withTimeoutOrNull(8_000L) { resultDeferred.await() }
        } finally {
            resultDeferred.complete(null)
            jobs.forEach { it.cancel() }
            activeCalls.forEach { runCatching { it.cancel() } }
        }
    }

    private fun hasApkZipMagic(bytes: ByteArray, length: Int): Boolean {
        return length >= 4 &&
            bytes[0] == 0x50.toByte() &&
            bytes[1] == 0x4B.toByte() &&
            bytes[2] == 0x03.toByte() &&
            bytes[3] == 0x04.toByte()
    }

    /**
     * Races candidate channels in parallel and picks the first one that delivers a real 64 KB
     * APK/ZIP prologue (`PK\x03\x04`). Winning connection stays open so zero bytes or RTT are wasted.
     */
    private suspend fun raceForFastestStream(
        candidates: List<DownloadCandidate>,
        preferMirror: Boolean
    ): RacedStream? = coroutineScope {
        if (candidates.isEmpty()) return@coroutineScope null
        val winnerDeferred = CompletableDeferred<RacedStream?>()
        val winningStream = AtomicReference<RacedStream?>(null)
        val raceClosed = AtomicBoolean(false)
        val activeCalls = CopyOnWriteArrayList<Call>()
        val remaining = AtomicInteger(candidates.size)
        val hasDirect = candidates.any { !it.usingMirror }
        val hasMirror = candidates.any { it.usingMirror }

        val racerJobs = candidates.map { candidate ->
            launch(Dispatchers.IO) {
                var resp: Response? = null
                var call: Call? = null
                var ownershipTransferred = false
                try {
                    if (!preferMirror && candidate.usingMirror && hasDirect) {
                        delay(DIRECT_HEAD_START_MS)
                    } else if (preferMirror && !candidate.usingMirror && hasMirror) {
                        delay(MIRROR_HEAD_START_MS)
                    }
                    if (winnerDeferred.isCompleted || raceClosed.get()) return@launch

                    val req = Request.Builder()
                        .url(candidate.url)
                        .header("User-Agent", USER_AGENT)
                        .build()
                    val createdCall = downloadClient.newCall(req)
                    call = createdCall
                    activeCalls.add(createdCall)
                    if (winnerDeferred.isCompleted || raceClosed.get()) {
                        createdCall.cancel()
                        return@launch
                    }

                    val startMs = System.currentTimeMillis()
                    val response = createdCall.execute()
                    resp = response
                    if (!response.isSuccessful) {
                        return@launch
                    }
                    val contentType = response.header("Content-Type").orEmpty()
                    if (contentType.contains("text/html", ignoreCase = true)) {
                        return@launch
                    }
                    val body = response.body ?: return@launch
                    val declaredLen = body.contentLength()
                    if (declaredLen > MAX_APK_DOWNLOAD_BYTES) {
                        return@launch
                    }
                    val input = body.byteStream()
                    val prologue = ByteArray(RACE_PROLOGUE_BYTES)
                    var readTotal = 0
                    while (readTotal < RACE_PROLOGUE_BYTES) {
                        if (winnerDeferred.isCompleted || raceClosed.get() || !isActive) return@launch
                        val n = input.read(prologue, readTotal, RACE_PROLOGUE_BYTES - readTotal)
                        if (n < 0) break
                        if (n > 0) {
                            readTotal += n
                            if (readTotal >= 4 && !hasApkZipMagic(prologue, readTotal)) {
                                return@launch
                            }
                        }
                    }
                    if (readTotal < 4 || !hasApkZipMagic(prologue, readTotal)) {
                        return@launch
                    }

                    val elapsedMs = (System.currentTimeMillis() - startMs).coerceAtLeast(1L)
                    val stream = RacedStream(
                        candidate = candidate,
                        call = createdCall,
                        response = response,
                        input = input,
                        prologue = prologue,
                        prologueLength = readTotal,
                        contentLength = body.contentLength(),
                        prologueElapsedMs = elapsedMs
                    )
                    if (!raceClosed.get() && winningStream.compareAndSet(null, stream)) {
                        ownershipTransferred = true
                        if (raceClosed.get()) {
                            if (winningStream.compareAndSet(stream, null)) {
                                stream.closeQuietly()
                            }
                        } else {
                            winnerDeferred.complete(stream)
                        }
                    } else {
                        ownershipTransferred = true
                        stream.closeQuietly()
                    }
                } catch (ce: CancellationException) {
                    throw ce
                } catch (e: Exception) {
                    Log.d(TAG, "Race candidate failed (${candidate.url}): ${e.message}")
                } finally {
                    if (!ownershipTransferred) {
                        runCatching { resp?.close() }
                        runCatching { call?.cancel() }
                    }
                    if (remaining.decrementAndGet() == 0 && !winnerDeferred.isCompleted) {
                        winnerDeferred.complete(null)
                    }
                }
            }
        }

        var handedOff = false
        try {
            val winner = withTimeoutOrNull(RACE_TIMEOUT_MS) {
                winnerDeferred.await()
            }
            raceClosed.set(true)
            winnerDeferred.complete(null)
            val claimed = if (winner != null && winningStream.compareAndSet(winner, null)) {
                handedOff = true
                winner
            } else {
                null
            }
            val keepCall = claimed?.call
            racerJobs.forEach { it.cancel() }
            activeCalls.forEach { c ->
                if (c !== keepCall) runCatching { c.cancel() }
            }
            claimed
        } finally {
            raceClosed.set(true)
            winnerDeferred.complete(null)
            racerJobs.forEach { it.cancel() }
            val leftover = winningStream.getAndSet(null)
            if (!handedOff) {
                activeCalls.forEach { runCatching { it.cancel() } }
                leftover?.closeQuietly()
            } else if (leftover != null) {
                leftover.closeQuietly()
            }
        }
    }

    private suspend fun streamFromRacedWithWatchdog(
        raced: RacedStream,
        tempFile: File,
        release: AppReleaseInfo,
        hasBackupCandidates: Boolean,
        expectedGen: Long
    ): String = coroutineScope {
        val total = raced.contentLength.takeIf { it > 0L } ?: release.sizeBytes
        if (raced.contentLength > MAX_APK_DOWNLOAD_BYTES) {
            throw IOException("APK Content-Length (${raced.contentLength}) exceeds limit ($MAX_APK_DOWNLOAD_BYTES)")
        }
        val digest = MessageDigest.getInstance("SHA-256")
        val streamStartMs = System.currentTimeMillis()
        val downloadedRef = AtomicLong(0L)
        val lastReadMsRef = AtomicLong(streamStartMs)
        val abortReason = AtomicReference<String?>(null)
        val stallTimeoutMs = if (hasBackupCandidates) {
            STALL_TIMEOUT_WITH_BACKUP_MS
        } else {
            STALL_TIMEOUT_LAST_RESORT_MS
        }

        val cancelHandle = currentCoroutineContext().job.invokeOnCompletion {
            runCatching { raced.call.cancel() }
        }

        val watchdogJob = launch(Dispatchers.Default) {
            val samples = ArrayDeque<Pair<Long, Long>>()
            samples.addLast(streamStartMs to 0L)
            while (isActive) {
                delay(1_000L)
                val now = System.currentTimeMillis()
                val curBytes = downloadedRef.get()
                if (now - lastReadMsRef.get() >= stallTimeoutMs) {
                    abortReason.compareAndSet(null, "Stream stalled for ${stallTimeoutMs / 1000}s")
                    runCatching { raced.call.cancel() }
                    return@launch
                }
                samples.addLast(now to curBytes)
                while (samples.size > 6) {
                    samples.removeFirst()
                }
                if (hasBackupCandidates && now - streamStartMs >= LOW_SPEED_GRACE_MS) {
                    val oldest = samples.first()
                    val windowMs = now - oldest.first
                    if (windowMs >= LOW_SPEED_WINDOW_MS) {
                        val windowSpeed = ((curBytes - oldest.second) * 1000L) / windowMs
                        val remainingBytes = if (total > 0L) (total - curBytes) else Long.MAX_VALUE
                        if (windowSpeed < MIN_ACCEPTABLE_BYTES_PER_SEC &&
                            remainingBytes > LOW_SPEED_MIN_REMAINING_BYTES
                        ) {
                            abortReason.compareAndSet(
                                null,
                                "Channel too slow (${windowSpeed / 1024} KB/s)"
                            )
                            runCatching { raced.call.cancel() }
                            return@launch
                        }
                    }
                }
            }
        }

        try {
            var downloaded = 0L
            val initialSpeed = (raced.prologueLength.toLong() * 1000L) / raced.prologueElapsedMs
            var smoothedSpeed = initialSpeed
            var speedWindowStartMs = streamStartMs
            var speedWindowStartBytes = 0L
            var lastEmitMs = 0L

            BufferedOutputStream(FileOutputStream(tempFile), OUTPUT_BUFFER_SIZE).use { output ->
                // 1. Flush the already-downloaded 64 KB prologue immediately.
                output.write(raced.prologue, 0, raced.prologueLength)
                digest.update(raced.prologue, 0, raced.prologueLength)
                downloaded = raced.prologueLength.toLong()
                downloadedRef.set(downloaded)
                speedWindowStartBytes = downloaded
                val afterPrologueMs = System.currentTimeMillis()
                lastReadMsRef.set(afterPrologueMs)
                lastEmitMs = afterPrologueMs

                if (downloadGenCounter.get() == expectedGen) {
                    _state.value = AppUpdateState.Downloading(
                        release = release,
                        downloadedBytes = downloaded,
                        totalBytes = total,
                        usingMirror = raced.candidate.usingMirror,
                        speedBytesPerSec = smoothedSpeed,
                        selectingChannel = false
                    )
                }

                // 2. Continue streaming from the exact same open socket.
                val buffer = ByteArray(STREAM_BUFFER_SIZE)
                while (true) {
                    if (!currentCoroutineContext().isActive) {
                        throw CancellationException("Download cancelled")
                    }
                    val read = raced.input.read(buffer)
                    if (read < 0) break
                    if (read == 0) continue

                    if (downloaded + read > MAX_APK_DOWNLOAD_BYTES) {
                        throw IOException("APK download exceeded maximum allowed size ($MAX_APK_DOWNLOAD_BYTES bytes)")
                    }
                    output.write(buffer, 0, read)
                    digest.update(buffer, 0, read)
                    downloaded += read
                    val now = System.currentTimeMillis()
                    downloadedRef.set(downloaded)
                    lastReadMsRef.set(now)

                    val windowElapsed = now - speedWindowStartMs
                    if (windowElapsed >= 1_000L) {
                        val instantSpeed = ((downloaded - speedWindowStartBytes) * 1000L) / windowElapsed
                        smoothedSpeed = if (smoothedSpeed <= 0L) {
                            instantSpeed
                        } else {
                            (smoothedSpeed * 4L + instantSpeed * 6L) / 10L
                        }
                        speedWindowStartMs = now
                        speedWindowStartBytes = downloaded
                    }

                    if (now - lastEmitMs >= PROGRESS_EMIT_INTERVAL_MS) {
                        lastEmitMs = now
                        if (downloadGenCounter.get() == expectedGen) {
                            _state.value = AppUpdateState.Downloading(
                                release = release,
                                downloadedBytes = downloaded,
                                totalBytes = total,
                                usingMirror = raced.candidate.usingMirror,
                                speedBytesPerSec = smoothedSpeed,
                                selectingChannel = false
                            )
                        }
                    }
                }
                output.flush()
            }

            if (downloaded < 1024L) {
                throw IOException("Downloaded file too small ($downloaded bytes)")
            }
            if (raced.contentLength > 0L && downloaded < raced.contentLength) {
                throw IOException("Truncated APK download ($downloaded / ${raced.contentLength})")
            }

            if (downloadGenCounter.get() == expectedGen) {
                _state.value = AppUpdateState.Downloading(
                    release = release,
                    downloadedBytes = downloaded,
                    totalBytes = if (total > 0L) total else downloaded,
                    usingMirror = raced.candidate.usingMirror,
                    speedBytesPerSec = smoothedSpeed,
                    selectingChannel = false
                )
            }
            digest.digest().joinToString("") { "%02x".format(it) }
        } catch (e: IOException) {
            if (!currentCoroutineContext().isActive) {
                throw CancellationException("Download cancelled", e)
            }
            val reason = abortReason.get()
            if (reason != null) {
                throw IOException(reason, e)
            }
            throw e
        } finally {
            watchdogJob.cancel()
            cancelHandle.dispose()
        }
    }

    private fun verifyApkIntegrity(context: Context, apkFile: File, expectedSha256: String?): Boolean {
        if (!apkFile.exists() || apkFile.length() < 1024L) return false
        val expectedHex = normalizeValidSha256Hex(expectedSha256) ?: return false
        val actual = runCatching {
            val digest = MessageDigest.getInstance("SHA-256")
            apkFile.inputStream().use { input ->
                val buf = ByteArray(16 * 1024)
                while (true) {
                    val r = input.read(buf)
                    if (r < 0) break
                    if (r > 0) digest.update(buf, 0, r)
                }
            }
            digest.digest().joinToString("") { "%02x".format(it) }
        }.getOrNull() ?: return false
        if (!actual.equals(expectedHex, ignoreCase = true)) return false
        return verifyApkPackageMatches(context, apkFile)
    }

    private fun verifyApkPackageMatches(context: Context, apkFile: File): Boolean {
        val archiveInfo = getArchivePackageInfo(context, apkFile, withSignatures = false) ?: return false
        return archiveInfo.packageName == context.packageName
    }

    private fun verifyArchiveSigningCertificate(context: Context, apkFile: File): ArchiveSignatureVerification {
        return runCatching {
            val archiveDigests = getArchiveCertSha256Set(context, apkFile)
            val installedDigests = runCatching { getInstalledCertSha256Set(context) }.getOrDefault(emptySet())
            evaluateArchiveSigningCertificates(
                archiveDigests = archiveDigests,
                installedDigests = installedDigests,
                isDebugBuild = BuildConfig.DEBUG
            )
        }.getOrElse { err ->
            ArchiveSignatureVerification(
                isTrusted = false,
                signatureDiffersFromInstalled = false,
                reason = "Failed to extract archive signing certificate: ${err.message}"
            )
        }
    }

    @Suppress("DEPRECATION")
    private fun getInstalledCertSha256Set(context: Context): Set<String> {
        val pm = context.packageManager
        val info: PackageInfo = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            pm.getPackageInfo(
                context.packageName,
                PackageManager.PackageInfoFlags.of(PackageManager.GET_SIGNING_CERTIFICATES.toLong())
            )
        } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            pm.getPackageInfo(context.packageName, PackageManager.GET_SIGNING_CERTIFICATES)
        } else {
            pm.getPackageInfo(context.packageName, PackageManager.GET_SIGNATURES)
        }
        return extractCertSha256Set(info)
    }

    private fun getArchiveCertSha256Set(context: Context, apkFile: File): Set<String> {
        val info = getArchivePackageInfo(context, apkFile, withSignatures = true) ?: return emptySet()
        return extractCertSha256Set(info)
    }

    @Suppress("DEPRECATION")
    private fun getArchivePackageInfo(
        context: Context,
        apkFile: File,
        withSignatures: Boolean
    ): PackageInfo? {
        val pm = context.packageManager
        val flags = if (!withSignatures) {
            0
        } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            PackageManager.GET_SIGNING_CERTIFICATES
        } else {
            PackageManager.GET_SIGNATURES
        }
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            pm.getPackageArchiveInfo(
                apkFile.absolutePath,
                PackageManager.PackageInfoFlags.of(flags.toLong())
            )
        } else {
            pm.getPackageArchiveInfo(apkFile.absolutePath, flags)
        }
    }

    @Suppress("DEPRECATION")
    private fun extractCertSha256Set(info: PackageInfo): Set<String> {
        val sigs = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            val signingInfo = info.signingInfo
            val currentSigners = signingInfo?.apkContentsSigners?.takeIf { it.isNotEmpty() }
            val historySigners = signingInfo?.signingCertificateHistory?.takeIf { it.isNotEmpty() }
            currentSigners ?: historySigners ?: emptyArray()
        } else {
            info.signatures ?: emptyArray()
        }
        return sigs.map { sig ->
            MessageDigest.getInstance("SHA-256")
                .digest(sig.toByteArray())
                .joinToString("") { "%02x".format(it) }
        }.toSet()
    }

    private fun getInstalledVersionName(context: Context): String {
        return runCatching {
            val info = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                context.packageManager.getPackageInfo(
                    context.packageName,
                    PackageManager.PackageInfoFlags.of(0)
                )
            } else {
                @Suppress("DEPRECATION")
                context.packageManager.getPackageInfo(context.packageName, 0)
            }
            info.versionName ?: "1.0.0"
        }.getOrDefault("1.0.0")
    }
}
