package com.antigravity.mobile.data.service

import android.content.Context
import android.content.SharedPreferences
import com.antigravity.mobile.BuildConfig
import com.antigravity.mobile.data.model.GatewayRuntimeState
import com.antigravity.mobile.data.model.GatewaySelfUpdateStatus
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.longOrNull
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean

data class GatewayVersionMismatch(
    val gatewayId: String,
    val gatewayName: String,
    val gatewayVersion: String,
    val clientVersion: String,
    val isClientBeta: Boolean,
    val gatewayOS: String? = null,
    val gatewayArch: String? = null
) {
    val pairKey: String
        get() = "$gatewayId|$clientVersion|$gatewayVersion"
}

/**
 * Checks whether the paired desktop `mgy` gateway matches the running mobile app version
 * (covering both Stable and Beta builds), handles 24h snooze & per-version mute,
 * and constructs structured Agent handoff prompts when remote one-tap update cannot complete.
 */
object GatewayVersionGuard {
    private const val PREFS_NAME = "mgy_gateway_version_guard"
    private const val KEY_SNOOZE_JSON = "snooze_map_v1"
    private const val KEY_MUTED_JSON = "muted_set_v1"
    private const val MAX_MUTED_ENTRIES = 32
    private const val CHECK_THROTTLE_MS = 15L * 60L * 1000L
    private const val SNOOZE_INTERVAL_MS = 24L * 60L * 60L * 1000L

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private val lastFetchMsByGateway = ConcurrentHashMap<String, Long>()

    // Single-threaded daemon executor keeps all SharedPreferences opens, reads, and writes off
    // the UI thread in strict FIFO order (preventing StrictMode DiskRead/DiskWrite violations
    // and Activity.onStop() QueuedWork stalls).
    private val diskExecutor = Executors.newSingleThreadExecutor { runnable ->
        Thread(runnable, "mgy-gw-ver-guard-io").apply { isDaemon = true }
    }
    private val persistenceLock = Any()
    private val preloadStarted = AtomicBoolean(false)
    @Volatile
    private var appContext: Context? = null
    @Volatile
    private var appPrefs: SharedPreferences? = null
    @Volatile
    private var persistenceLoaded: Boolean = false
    @Volatile
    private var preloadDoneSignal = CompletableDeferred<Unit>()
    private val memSnoozeMap = mutableMapOf<String, Long>()
    private val memMutedSet = linkedSetOf<String>()

    private val _activeMismatch = MutableStateFlow<GatewayVersionMismatch?>(null)
    val activeMismatch: StateFlow<GatewayVersionMismatch?> = _activeMismatch.asStateFlow()

    private val _shouldPresentAlert = MutableStateFlow(false)
    val shouldPresentAlert: StateFlow<Boolean> = _shouldPresentAlert.asStateFlow()

    private val _lastKnownGatewayVersion = MutableStateFlow<String?>(null)
    val lastKnownGatewayVersion: StateFlow<String?> = _lastKnownGatewayVersion.asStateFlow()

    @Volatile
    var lastKnownGatewayOS: String? = null
        private set

    @Volatile
    var lastKnownGatewayArch: String? = null
        private set

    @Volatile
    var canPresentAlertProvider: (() -> Boolean)? = null

    private var checkJob: Job? = null
    private var pendingAlertJob: Job? = null

    /**
     * Captures the ApplicationContext and kicks off a non-blocking background preload of
     * persisted snooze/mute state so UI lifecycle hooks never perform main-thread disk I/O.
     */
    fun init(context: Context) {
        ensurePreloadStarted(context)
    }

    private fun resolveContext(context: Context?): Context? {
        val candidate = context?.applicationContext ?: context
        if (candidate != null && appContext == null) {
            appContext = candidate
        }
        return appContext ?: candidate
    }

    private fun ensurePreloadStarted(context: Context?) {
        val ctx = resolveContext(context) ?: return
        if (persistenceLoaded) return
        if (preloadStarted.compareAndSet(false, true)) {
            val signal = preloadDoneSignal
            diskExecutor.execute {
                loadFromDiskOnIoThread(ctx, signal)
            }
        }
    }

    private fun trimMutedEntries(entries: Collection<String>): List<String> {
        val list = entries.toList()
        return if (list.size > MAX_MUTED_ENTRIES) {
            list.takeLast(MAX_MUTED_ENTRIES)
        } else {
            list
        }
    }

    private fun loadFromDiskOnIoThread(ctx: Context, signal: CompletableDeferred<Unit>) {
        try {
            val sp = appPrefs ?: ctx.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE).also {
                appPrefs = it
            }
            val diskSnooze = readSnoozeMap(sp)
            val diskMuted = readMutedSet(sp)
            synchronized(persistenceLock) {
                for ((k, v) in diskSnooze) {
                    val existing = memSnoozeMap[k] ?: 0L
                    if (v > existing) {
                        memSnoozeMap[k] = v
                    }
                }
                if (diskMuted.isNotEmpty()) {
                    // Place newer in-memory entries at the tail so trimming preserves recent mutes.
                    val merged = linkedSetOf<String>()
                    merged.addAll(diskMuted)
                    merged.addAll(memMutedSet)
                    memMutedSet.clear()
                    memMutedSet.addAll(trimMutedEntries(merged))
                }
                persistenceLoaded = true
            }
        } catch (_: Throwable) {
            synchronized(persistenceLock) {
                persistenceLoaded = true
            }
        } finally {
            signal.complete(Unit)
        }
    }

    private suspend fun ensureLoadedAsync(context: Context?) {
        if (persistenceLoaded) return
        val ctx = resolveContext(context) ?: return
        ensurePreloadStarted(ctx)
        preloadDoneSignal.await()
    }

    // MARK: - Client Version & Channel

    val clientReleaseVersion: String
        get() = normalizeVersion(BuildConfig.VERSION_NAME)

    val isClientBeta: Boolean
        get() = clientReleaseVersion.contains("-")

    val preferredGatewayChannel: String
        get() = if (isClientBeta) "beta" else "stable"

    val clientVersionDisplay: String
        get() = "v$clientReleaseVersion"

    // MARK: - SemVer Comparison (aligned with Go internal/updater.CompareVersions)

    fun normalizeVersion(raw: String): String {
        var s = raw.trim()
        if (s.startsWith("v") || s.startsWith("V")) {
            s = s.substring(1)
        }
        val plusIdx = s.indexOf('+')
        if (plusIdx >= 0) {
            s = s.substring(0, plusIdx)
        }
        return s.trim()
    }

    fun isSemVerLike(raw: String): Boolean {
        val norm = normalizeVersion(raw)
        if (norm.isEmpty()) return false
        val core = norm.substringBefore('-')
        val parts = core.split('.')
        if (parts.isEmpty()) return false
        return parts.all { it.isNotEmpty() && it.all { ch -> ch.isDigit() } }
    }

    fun compareVersions(a: String, b: String): Int {
        val na = normalizeVersion(a)
        val nb = normalizeVersion(b)
        val coreA = na.substringBefore('-')
        val preA = na.substringAfter('-', "")
        val coreB = nb.substringBefore('-')
        val preB = nb.substringAfter('-', "")

        val partsA = coreA.split('.').map { it.toIntOrNull() ?: 0 }
        val partsB = coreB.split('.').map { it.toIntOrNull() ?: 0 }
        val count = maxOf(partsA.size, partsB.size)
        for (i in 0 until count) {
            val va = if (i < partsA.size) partsA[i] else 0
            val vb = if (i < partsB.size) partsB[i] else 0
            if (va != vb) return if (va < vb) -1 else 1
        }
        if (preA.isEmpty() && preB.isEmpty()) return 0
        if (preA.isEmpty()) return 1 // stable > prerelease
        if (preB.isEmpty()) return -1

        val idsA = preA.split('.')
        val idsB = preB.split('.')
        val preCount = maxOf(idsA.size, idsB.size)
        for (i in 0 until preCount) {
            if (i >= idsA.size) return -1
            if (i >= idsB.size) return 1
            val ia = idsA[i]
            val ib = idsB[i]
            if (ia == ib) continue
            val numA = ia.toIntOrNull()
            val numB = ib.toIntOrNull()
            if (numA != null && numB != null) {
                return if (numA < numB) -1 else 1
            }
            return ia.compareTo(ib).coerceIn(-1, 1)
        }
        return 0
    }

    fun isGatewayBehindClient(gatewayVersion: String, clientVersion: String): Boolean {
        val gw = normalizeVersion(gatewayVersion)
        val cli = normalizeVersion(clientVersion)
        if (gw.isEmpty() || cli.isEmpty()) return false
        val lower = gw.lowercase()
        if (lower == "dev" || lower == "unknown" || lower == "nightly") return false
        if (!isSemVerLike(gw) || !isSemVerLike(cli)) return false
        return compareVersions(gw, cli) < 0
    }

    // MARK: - Snooze & Mute Persistence

    private fun readSnoozeMap(sp: SharedPreferences?): MutableMap<String, Long> {
        val out = mutableMapOf<String, Long>()
        val raw = sp?.getString(KEY_SNOOZE_JSON, null) ?: return out
        runCatching {
            val obj = JsonConfig.instance.parseToJsonElement(raw).jsonObject
            for ((k, element) in obj) {
                val v = element.jsonPrimitive.longOrNull ?: 0L
                if (v > 0L) out[k] = v
            }
        }
        return out
    }

    private fun readMutedSet(sp: SharedPreferences?): LinkedHashSet<String> {
        val out = linkedSetOf<String>()
        val raw = sp?.getString(KEY_MUTED_JSON, null) ?: return out
        runCatching {
            val arr = JsonConfig.instance.parseToJsonElement(raw).jsonArray
            for (element in arr) {
                val item = element.jsonPrimitive.contentOrNull.orEmpty()
                if (item.isNotEmpty()) out.add(item)
            }
        }
        return out
    }

    private fun persistSnoozeOnIoThread(ctx: Context, nowMs: Long) {
        try {
            val sp = appPrefs ?: ctx.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE).also {
                appPrefs = it
            }
            val snapshot = synchronized(persistenceLock) {
                memSnoozeMap.entries.removeAll { it.value <= nowMs }
                HashMap(memSnoozeMap)
            }
            val encoded = JsonConfig.instance.encodeToString(snapshot)
            sp.edit().putString(KEY_SNOOZE_JSON, encoded).commit()
        } catch (_: Throwable) {
            // Preserve in-memory suppression even if disk persistence fails.
        }
    }

    private fun persistMutedOnIoThread(ctx: Context) {
        try {
            val sp = appPrefs ?: ctx.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE).also {
                appPrefs = it
            }
            val snapshot = synchronized(persistenceLock) {
                memMutedSet.toList()
            }
            val encoded = JsonConfig.instance.encodeToString(snapshot)
            sp.edit().putString(KEY_MUTED_JSON, encoded).commit()
        } catch (_: Throwable) {
            // Preserve in-memory suppression even if disk persistence fails.
        }
    }

    fun isSuppressed(mismatch: GatewayVersionMismatch, context: Context? = null, nowMs: Long = System.currentTimeMillis()): Boolean {
        ensurePreloadStarted(context)
        val key = mismatch.pairKey
        synchronized(persistenceLock) {
            if (memMutedSet.contains(key)) return true
            val until = memSnoozeMap[key] ?: 0L
            return until > nowMs
        }
    }

    fun snooze24Hours(context: Context? = null, nowMs: Long = System.currentTimeMillis()) {
        _shouldPresentAlert.value = false
        pendingAlertJob?.cancel()
        val mismatch = _activeMismatch.value ?: return
        val ctx = resolveContext(context)
        ensurePreloadStarted(ctx)
        synchronized(persistenceLock) {
            memSnoozeMap.entries.removeAll { it.value <= nowMs }
            memSnoozeMap[mismatch.pairKey] = nowMs + SNOOZE_INTERVAL_MS
        }
        if (ctx != null) {
            diskExecutor.execute {
                persistSnoozeOnIoThread(ctx, nowMs)
            }
        }
    }

    fun muteCurrentMismatch(context: Context? = null) {
        _shouldPresentAlert.value = false
        pendingAlertJob?.cancel()
        val mismatch = _activeMismatch.value ?: return
        val ctx = resolveContext(context)
        ensurePreloadStarted(ctx)
        synchronized(persistenceLock) {
            memMutedSet.remove(mismatch.pairKey)
            memMutedSet.add(mismatch.pairKey)
            val trimmed = trimMutedEntries(memMutedSet)
            memMutedSet.clear()
            memMutedSet.addAll(trimmed)
        }
        if (ctx != null) {
            diskExecutor.execute {
                persistMutedOnIoThread(ctx)
            }
        }
    }

    internal fun flushDiskForTest() {
        diskExecutor.submit {}.get()
    }

    internal fun setActiveMismatchForTest(mismatch: GatewayVersionMismatch?) {
        _activeMismatch.value = mismatch
    }

    internal fun resetForTest() {
        checkJob?.cancel()
        checkJob = null
        pendingAlertJob?.cancel()
        pendingAlertJob = null
        _shouldPresentAlert.value = false
        _activeMismatch.value = null
        _lastKnownGatewayVersion.value = null
        lastKnownGatewayOS = null
        lastKnownGatewayArch = null
        canPresentAlertProvider = null
        lastFetchMsByGateway.clear()
        flushDiskForTest()
        synchronized(persistenceLock) {
            memSnoozeMap.clear()
            memMutedSet.clear()
            persistenceLoaded = false
            preloadStarted.set(false)
            preloadDoneSignal = CompletableDeferred()
            appPrefs = null
            appContext = null
        }
    }

    fun dismissAlertForNavigation() {
        _shouldPresentAlert.value = false
        pendingAlertJob?.cancel()
    }

    fun resetForGatewaySwitch() {
        checkJob?.cancel()
        checkJob = null
        pendingAlertJob?.cancel()
        pendingAlertJob = null
        _shouldPresentAlert.value = false
        _activeMismatch.value = null
        _lastKnownGatewayVersion.value = null
        lastKnownGatewayOS = null
        lastKnownGatewayArch = null
    }

    private fun currentGatewayIdentity(prefs: PreferencesManager?): Pair<String, String> {
        val store = GatewayProfileStore.sharedOrNull()
        val active = store?.activeProfile
        val id = active?.id?.takeIf { it.isNotBlank() }
            ?: prefs?.gatewayBaseUrl?.takeIf { it.isNotBlank() }
            ?: "default"
        val name = active?.resolvedDisplayName?.takeIf { it.isNotBlank() }
            ?: prefs?.gatewayPlatformDisplayName?.takeIf { it.isNotBlank() }
            ?: ""
        return id to name
    }

    fun observeSelfUpdateStatus(status: GatewaySelfUpdateStatus, context: Context? = null, prefs: PreferencesManager? = null) {
        if (prefs?.isDemoMode == true) return
        val ver = normalizeVersion(status.currentVersion.orEmpty())
        if (ver.isEmpty()) return
        ensurePreloadStarted(context)
        val (gwId, gwName) = currentGatewayIdentity(prefs)
        lastFetchMsByGateway[gwId] = System.currentTimeMillis()
        evaluate(
            gatewayId = gwId,
            gatewayName = gwName,
            gatewayVersion = ver,
            gatewayOS = status.os,
            gatewayArch = status.arch,
            allowAlert = false,
            context = context
        )
    }

    fun checkIfNeeded(
        context: Context,
        prefs: PreferencesManager,
        force: Boolean = false,
        allowAlert: Boolean = true
    ) {
        if (!prefs.isPaired() || prefs.isDemoMode) return
        ensurePreloadStarted(context)
        val api = ApiClient.defaultInstance ?: return
        val (gwId, gwName) = currentGatewayIdentity(prefs)
        val now = System.currentTimeMillis()
        val lastMs = lastFetchMsByGateway[gwId] ?: 0L
        if (!force && lastMs > 0L && now - lastMs < CHECK_THROTTLE_MS) {
            val cur = _activeMismatch.value
            if (cur != null && cur.gatewayId == gwId && allowAlert) {
                scheduleAlertIfEligible(cur, context)
            }
            return
        }
        checkJob?.cancel()
        val expectedEpoch = GatewayRuntimeState.epoch
        checkJob = scope.launch {
            val res = api.fetchGatewayVersion()
            if (GatewayRuntimeState.epoch != expectedEpoch) return@launch
            val info = res.getOrNull() ?: return@launch
            val ver = normalizeVersion(info.version.orEmpty())
            if (ver.isEmpty()) return@launch
            lastFetchMsByGateway[gwId] = System.currentTimeMillis()
            evaluate(
                gatewayId = gwId,
                gatewayName = gwName,
                gatewayVersion = ver,
                gatewayOS = info.os,
                gatewayArch = null,
                allowAlert = allowAlert,
                context = context
            )
        }
    }

    private fun evaluate(
        gatewayId: String,
        gatewayName: String,
        gatewayVersion: String,
        gatewayOS: String?,
        gatewayArch: String?,
        allowAlert: Boolean,
        context: Context?
    ) {
        val normGw = normalizeVersion(gatewayVersion)
        _lastKnownGatewayVersion.value = normGw
        if (!gatewayOS.isNullOrBlank()) lastKnownGatewayOS = gatewayOS
        if (!gatewayArch.isNullOrBlank()) lastKnownGatewayArch = gatewayArch

        val clientVer = clientReleaseVersion
        if (!isGatewayBehindClient(normGw, clientVer)) {
            _activeMismatch.value = null
            _shouldPresentAlert.value = false
            pendingAlertJob?.cancel()
            return
        }

        val mismatch = GatewayVersionMismatch(
            gatewayId = gatewayId,
            gatewayName = gatewayName,
            gatewayVersion = normGw,
            clientVersion = clientVer,
            isClientBeta = isClientBeta,
            gatewayOS = gatewayOS ?: lastKnownGatewayOS,
            gatewayArch = gatewayArch ?: lastKnownGatewayArch
        )
        _activeMismatch.value = mismatch
        if (allowAlert) {
            scheduleAlertIfEligible(mismatch, context)
        }
    }

    private fun scheduleAlertIfEligible(mismatch: GatewayVersionMismatch, context: Context?) {
        ensurePreloadStarted(context)
        if (isSuppressed(mismatch, context)) return
        if (_shouldPresentAlert.value) return
        pendingAlertJob?.cancel()
        val expectedKey = mismatch.pairKey
        pendingAlertJob = scope.launch {
            ensureLoadedAsync(context)
            if (isSuppressed(mismatch, context)) return@launch
            delay(900L)
            val cur = _activeMismatch.value ?: return@launch
            if (cur.pairKey != expectedKey) return@launch
            if (isSuppressed(cur, context)) return@launch
            val canPresent = canPresentAlertProvider?.invoke() ?: true
            if (!canPresent) return@launch
            _shouldPresentAlert.value = true
        }
    }

    // MARK: - Upgrade Command & Agent Handoff Prompt Builder

    fun recommendedUpgradeCommand(
        gatewayStatus: GatewaySelfUpdateStatus?,
        isBeta: Boolean,
        prefs: PreferencesManager? = null
    ): String {
        val method = gatewayStatus?.installMethod.orEmpty().lowercase()
        val reason = gatewayStatus?.cannotUpdateReason.orEmpty().lowercase()
        val os = (gatewayStatus?.os ?: lastKnownGatewayOS ?: prefs?.gatewayPlatform.orEmpty()).lowercase()
        val isBrew = method == "homebrew" || reason.contains("homebrew") || reason.contains("brew upgrade")
        val isWinGet = method == "winget" || reason.contains("winget")
        val isReadonly = method == "readonly" || reason.contains("sudo mgy update")
        val isWindows = os.contains("win")

        if (isBeta) {
            if (isBrew || isWinGet) return "mgy update --beta -force"
            if (isReadonly && !isWindows) return "sudo mgy update --beta"
            return "mgy update --beta"
        }
        if (isBrew) return "brew upgrade mgy"
        if (isWinGet) return "winget upgrade GHSaiMo.Multigravity"
        if (isReadonly && !isWindows) return "sudo mgy update"
        return "mgy update"
    }

    fun buildAgentUpgradePrompt(
        gatewayStatus: GatewaySelfUpdateStatus?,
        errorMessage: String?,
        unsupported: Boolean,
        isBeta: Boolean,
        prefs: PreferencesManager? = null
    ): String {
        val curGwNorm = normalizeVersion(gatewayStatus?.currentVersion ?: _lastKnownGatewayVersion.value.orEmpty())
        val curGwDisp = if (curGwNorm.isEmpty()) "未知".loc else "v$curGwNorm"
        val targetChannel = if (isBeta) "测试版 (Beta)".loc else "正式版".loc
        val latestNorm = normalizeVersion(gatewayStatus?.latestVersion.orEmpty())
        val targetLine = if (latestNorm.isEmpty()) targetChannel else "$targetChannel (v$latestNorm)"
        val osStr = gatewayStatus?.os ?: lastKnownGatewayOS ?: prefs?.gatewayPlatform.orEmpty()
        val archStr = gatewayStatus?.arch ?: lastKnownGatewayArch.orEmpty()
        val hostEnv = listOf(osStr, archStr).filter { it.isNotBlank() }.joinToString("/").ifBlank { "未知".loc }

        val detailRaw = when {
            unsupported -> "当前网关版本较旧，不支持远程自更新接口 (HTTP 404)".loc
            !errorMessage.isNullOrBlank() -> errorMessage.trim().take(300)
            !gatewayStatus?.checkError.isNullOrBlank() -> gatewayStatus?.checkError.orEmpty().trim().take(300)
            !gatewayStatus?.cannotUpdateReason.isNullOrBlank() -> gatewayStatus?.cannotUpdateReason.orEmpty().trim().take(300)
            isBeta && gatewayStatus?.channel != "beta" && curGwNorm.isNotEmpty() && isGatewayBehindClient(curGwNorm, clientReleaseVersion) ->
                "当前网关暂不支持远程直切 Beta 通道，需通过终端命令升级至匹配版本".loc
            else -> ""
        }

        val cmd = recommendedUpgradeCommand(gatewayStatus, isBeta, prefs)
        val rollbackCmd = if (curGwNorm.isEmpty()) {
            "mgy update -version <previous-version>"
        } else {
            "mgy update -version v$curGwNorm"
        }

        val lines = mutableListOf(
            "请帮我排查并升级本机的 Multigravity (mgy) 网关。".loc,
            "",
            "${"当前环境".loc}：",
            "- ${"当前手机端版本".loc}：$clientVersionDisplay",
            "- ${"当前网关版本".loc}：$curGwDisp",
            "- ${"目标通道".loc}：$targetLine",
            "- ${"宿主机环境".loc}：$hostEnv"
        )
        if (detailRaw.isNotEmpty()) {
            lines.add("- ${"错误或限制".loc}：$detailRaw")
        }
        lines.add("- ${"建议升级命令".loc}：`$cmd`")
        lines.add("")
        lines.add("${"执行要求".loc}：")
        lines.add("1. ${"先检查 mgy 当前安装路径与运行托管方式（mgy service status、launchd / systemd / Windows 服务 / tmux 或前台终端），并定位上述报错或无法一键更新的原因。".loc}")
        lines.add("2. ${"执行合适的升级命令升级 mgy；若需要管理员/sudo 密码或交互确认，请先暂停并告知我，不要卡死在终端提示。".loc}")
        lines.add("3. ${"升级完成后，请以原本的托管方式通过异步延迟 1-2 秒的方式重启 mgy（切勿直接杀掉进程后不拉起），重启期间手机会短暂断连数秒后自动重连。".loc}")
        lines.add("4. ${"若升级失败或新版本启动异常，请先排查根因；必要时协助回滚至原版本".loc}（`$rollbackCmd`）。")
        return lines.joinToString("\n")
    }
}
