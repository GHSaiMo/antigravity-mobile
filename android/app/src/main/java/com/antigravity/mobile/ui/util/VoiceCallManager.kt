package com.antigravity.mobile.ui.util

import com.antigravity.mobile.ui.util.loc
import android.annotation.SuppressLint
import android.app.KeyguardManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.media.AudioAttributes
import android.media.AudioDeviceCallback
import android.media.AudioDeviceInfo
import android.media.AudioFocusRequest
import android.media.AudioFormat
import android.media.AudioManager
import android.media.AudioRecord
import android.media.AudioTrack
import android.media.MediaRecorder
import android.media.audiofx.AcousticEchoCanceler
import android.media.audiofx.NoiseSuppressor
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.PowerManager
import android.os.SystemClock
import android.util.Log
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.CloudflareOptimizedDns
import com.antigravity.mobile.data.service.E2eeWebSocketHelper
import com.antigravity.mobile.data.service.LanCleartextSecurityInterceptor
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.VoiceCallForegroundService
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import com.antigravity.mobile.ui.components.VoiceTranscriptCleaner
import okio.ByteString
import okio.ByteString.Companion.toByteString
import java.io.ByteArrayOutputStream
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference
import kotlin.math.sqrt

internal fun shouldReportUnexpectedVoiceWsClose(code: Int): Boolean = code != 1000

internal data class PlaybackQueueItem(
    val pcmBytes: ByteArray,
    val flushGeneration: Long
)

/**
 * Bounded, single-consumer playback queue that decouples OkHttp WebSocket reads from blocking
 * `AudioTrack.write(..., WRITE_BLOCKING)` calls while preserving jitter pre-buffering,
 * monotonic flush-generation cancellation, and accurate active-playback visibility for echo gating.
 */
internal class VoicePlaybackQueue(
    private val flushGenerationCounter: AtomicLong = AtomicLong(0L),
    private val minJitterBytes: Int = 7200,
    private val jitterTimeoutMs: Long = 120L,
    private val maxQueuedBytes: Int = 2 * 1024 * 1024,
    private val idleRebufferMs: Long = 450L,
    private val clockMs: () -> Long = { SystemClock.elapsedRealtime() }
) {
    private val lock = Object()
    private val queue = ArrayDeque<PlaybackQueueItem>()
    private var queuedBytes: Int = 0
    private var isJitterBuffering: Boolean = true
    private var jitterBufferStartMs: Long = 0L
    private var workerActive: Boolean = false
    private var activeWriteGeneration: Long = -1L
    private var lastPlaybackDrainedAtMs: Long = 0L
    private var stopped: Boolean = false

    @Volatile
    private var pendingAudioFlag: Boolean = false

    fun currentFlushGeneration(): Long = flushGenerationCounter.get()

    fun hasPendingAudio(): Boolean = pendingAudioFlag

    internal fun queuedBytesForTest(): Int = synchronized(lock) { queuedBytes }

    internal fun isJitterBufferingForTest(): Boolean = synchronized(lock) { isJitterBuffering }

    private fun refreshPendingFlagLocked() {
        val curGen = flushGenerationCounter.get()
        pendingAudioFlag = queuedBytes > 0 || (workerActive && activeWriteGeneration == curGen)
    }

    fun enqueue(pcmBytes: ByteArray): Long {
        if (pcmBytes.isEmpty()) return -1L
        synchronized(lock) {
            if (stopped) return -1L
            val payload = if (pcmBytes.size > maxQueuedBytes) {
                val alignedCap = maxQueuedBytes and 1.inv()
                if (alignedCap <= 0) return -1L
                pcmBytes.copyOfRange(pcmBytes.size - alignedCap, pcmBytes.size)
            } else {
                pcmBytes
            }
            val now = clockMs()
            val curGen = flushGenerationCounter.get()
            if (!isJitterBuffering &&
                queue.isEmpty() &&
                !(workerActive && activeWriteGeneration == curGen) &&
                lastPlaybackDrainedAtMs > 0L &&
                (now - lastPlaybackDrainedAtMs) >= idleRebufferMs
            ) {
                isJitterBuffering = true
                jitterBufferStartMs = 0L
            }
            while (queuedBytes + payload.size > maxQueuedBytes && queue.isNotEmpty()) {
                val dropped = queue.removeFirst()
                queuedBytes = (queuedBytes - dropped.pcmBytes.size).coerceAtLeast(0)
            }
            queue.addLast(PlaybackQueueItem(payload, curGen))
            queuedBytes += payload.size
            if (isJitterBuffering) {
                if (jitterBufferStartMs == 0L) {
                    jitterBufferStartMs = now
                }
                if (queuedBytes >= minJitterBytes) {
                    isJitterBuffering = false
                    jitterBufferStartMs = 0L
                }
            }
            refreshPendingFlagLocked()
            lock.notifyAll()
            return curGen
        }
    }

    /**
     * Immediately invalidates queued/in-flight audio and re-arms jitter pre-buffering for the
     * next AI utterance. Returns the new monotonic flush generation.
     */
    fun clear(): Long {
        synchronized(lock) {
            val nextGen = flushGenerationCounter.incrementAndGet()
            queue.clear()
            queuedBytes = 0
            isJitterBuffering = true
            jitterBufferStartMs = 0L
            lastPlaybackDrainedAtMs = 0L
            refreshPendingFlagLocked()
            lock.notifyAll()
            return nextGen
        }
    }

    /**
     * Permanently stops this queue instance so its dedicated playback worker thread exits.
     * Returns the new monotonic flush generation.
     */
    fun stop(): Long {
        synchronized(lock) {
            stopped = true
            val nextGen = flushGenerationCounter.incrementAndGet()
            queue.clear()
            queuedBytes = 0
            isJitterBuffering = true
            jitterBufferStartMs = 0L
            lastPlaybackDrainedAtMs = 0L
            refreshPendingFlagLocked()
            lock.notifyAll()
            return nextGen
        }
    }

    /**
     * Non-blocking poll step used by both [takeNextOrWait] and deterministic unit tests.
     * Returns `(item, waitMs)`:
     * - `item != null`: ready to write immediately (marks worker active until [finishWrite]).
     * - `item == null && waitMs == 0L`: queue is stopped, worker should exit.
     * - `item == null && waitMs < 0L`: queue is empty and idle, worker should wait indefinitely.
     * - `item == null && waitMs > 0L`: waiting for jitter pre-buffer timeout (`waitMs` ms).
     */
    internal fun pollStep(): Pair<PlaybackQueueItem?, Long> {
        synchronized(lock) {
            return pollStepLocked()
        }
    }

    private fun pollStepLocked(): Pair<PlaybackQueueItem?, Long> {
        while (true) {
            if (stopped) {
                refreshPendingFlagLocked()
                return null to 0L
            }
            if (queue.isEmpty()) {
                refreshPendingFlagLocked()
                return null to -1L
            }
            val curGen = flushGenerationCounter.get()
            val head = queue.first()
            if (head.flushGeneration != curGen) {
                queue.removeFirst()
                queuedBytes = (queuedBytes - head.pcmBytes.size).coerceAtLeast(0)
                continue
            }
            if (isJitterBuffering) {
                val now = clockMs()
                if (queuedBytes >= minJitterBytes) {
                    isJitterBuffering = false
                    jitterBufferStartMs = 0L
                } else {
                    if (jitterBufferStartMs == 0L) {
                        jitterBufferStartMs = now
                    }
                    val elapsed = (now - jitterBufferStartMs).coerceAtLeast(0L)
                    val remaining = jitterTimeoutMs - elapsed
                    if (remaining > 0L) {
                        refreshPendingFlagLocked()
                        return null to remaining
                    }
                    isJitterBuffering = false
                    jitterBufferStartMs = 0L
                }
            }
            val item = queue.removeFirst()
            queuedBytes = (queuedBytes - item.pcmBytes.size).coerceAtLeast(0)
            workerActive = true
            activeWriteGeneration = item.flushGeneration
            refreshPendingFlagLocked()
            return item to 0L
        }
    }

    fun takeNextOrWait(): PlaybackQueueItem? {
        synchronized(lock) {
            while (true) {
                val (item, waitMs) = pollStepLocked()
                if (item != null) return item
                if (waitMs == 0L) return null
                try {
                    if (waitMs < 0L) {
                        lock.wait()
                    } else {
                        lock.wait(waitMs)
                    }
                } catch (_: InterruptedException) {
                    if (stopped) return null
                }
            }
        }
    }

    fun finishWrite(itemFlushGen: Long, estimatedPlaybackEndAtMs: Long = 0L) {
        synchronized(lock) {
            if (activeWriteGeneration == itemFlushGen) {
                workerActive = false
                activeWriteGeneration = -1L
            }
            val curGen = flushGenerationCounter.get()
            if (queue.isEmpty() && itemFlushGen == curGen) {
                lastPlaybackDrainedAtMs = maxOf(clockMs(), estimatedPlaybackEndAtMs)
            }
            refreshPendingFlagLocked()
            lock.notifyAll()
        }
    }
}

enum class VoiceCallState {
    IDLE,
    CONNECTING,
    LISTENING,
    RECONNECTING,
    FAILED
}

enum class VoiceTranscriptRole {
    USER,
    AI
}

enum class VoiceAudioMode {
    FOREGROUND_CALL,
    BACKGROUND_STANDBY,
    BACKGROUND_SPEAKING
}

enum class VoiceSpeakerAudioMode(val prefValue: String) {
    CALL(PreferencesManager.VOICE_SPEAKER_MODE_CALL),
    MEDIA(PreferencesManager.VOICE_SPEAKER_MODE_MEDIA);

    companion object {
        fun fromPref(raw: String?): VoiceSpeakerAudioMode =
            if (raw.equals(MEDIA.prefValue, ignoreCase = true)) MEDIA else CALL
    }
}

internal enum class TrackAudioProfile {
    VOICE_CALL,
    MEDIA_SPEAKER,
    ASSISTANT_DUCK
}

internal data class EffectiveVoiceAudioProfile(
    val useMediaPlayback: Boolean,
    val enableEchoGate: Boolean
)

data class VoiceTaskReport(
    val eventType: String = "",
    val title: String = "",
    val summary: String = "",
    val stepCount: Int = 0,
    val cascadeId: String = ""
)

data class VoiceFailureEvent(
    val reasonCode: Int = 0,
    val message: String = ""
)

class VoiceCallManager(private val context: Context) {
    private val prefs by lazy { PreferencesManager.shared(context) }

    companion object {
        @Volatile
        private var sharedInstance: VoiceCallManager? = null

        /** Shared app-scoped singleton (matching iOS `VoiceCallManager.shared`) to avoid leaking OkHttpClients/scopes per chat mount. */
        fun getInstance(context: Context): VoiceCallManager {
            return sharedInstance ?: synchronized(this) {
                sharedInstance ?: VoiceCallManager(context.applicationContext).also { sharedInstance = it }
            }
        }

        /** Non-allocating check used by `AppReviewManager` so quiet-state checks never lazily construct a call manager. */
        fun isAnyActiveCall(): Boolean = sharedInstance?.isInCall?.value == true

        internal fun readVarint(bytes: ByteArray, idx: IntArray): Long? {
            var result = 0L
            var shift = 0
            while (idx[0] < bytes.size) {
                val b = bytes[idx[0]].toInt() and 0xFF
                idx[0]++
                result = result or ((b and 0x7F).toLong() shl shift)
                if ((b and 0x80) == 0) return result
                shift += 7
                if (shift >= 64) return null
            }
            return null
        }

        internal fun extractFirstStringField(bytes: ByteArray): String? {
            val idx = intArrayOf(0)
            while (idx[0] < bytes.size) {
                val tag = readVarint(bytes, idx) ?: break
                val field = (tag ushr 3).toInt()
                val wt = (tag and 0x07L).toInt()
                when (wt) {
                    0 -> readVarint(bytes, idx)
                    1 -> idx[0] += 8
                    5 -> idx[0] += 4
                    2 -> {
                        val rawLen = readVarint(bytes, idx) ?: return null
                        if (rawLen < 0L || rawLen > (bytes.size - idx[0]).toLong()) return null
                        val len = rawLen.toInt()
                        if (field == 1) {
                            return bytes.copyOfRange(idx[0], idx[0] + len).toString(Charsets.UTF_8)
                        }
                        idx[0] += len
                    }
                    else -> return null
                }
            }
            return null
        }

        internal fun decodeVoiceTaskReport(bytes: ByteArray): VoiceTaskReport {
            val idx = intArrayOf(0)
            var eventType = ""
            var title = ""
            var summary = ""
            var stepCount = 0
            var cascadeId = ""
            while (idx[0] < bytes.size) {
                val tag = readVarint(bytes, idx) ?: break
                val field = (tag ushr 3).toInt()
                val wt = (tag and 0x07L).toInt()
                when (wt) {
                    0 -> {
                        val v = readVarint(bytes, idx)?.toInt() ?: break
                        if (field == 4) stepCount = v
                    }
                    1 -> idx[0] += 8
                    5 -> idx[0] += 4
                    2 -> {
                        val rawLen = readVarint(bytes, idx) ?: break
                        if (rawLen < 0L || rawLen > (bytes.size - idx[0]).toLong()) break
                        val len = rawLen.toInt()
                        val str = bytes.copyOfRange(idx[0], idx[0] + len).toString(Charsets.UTF_8)
                        idx[0] += len
                        when (field) {
                            1 -> eventType = str
                            2 -> title = str
                            3 -> summary = str
                            5 -> cascadeId = str
                        }
                    }
                    else -> break
                }
            }
            return VoiceTaskReport(
                eventType = eventType,
                title = title,
                summary = summary,
                stepCount = stepCount,
                cascadeId = cascadeId
            )
        }

        internal fun formatVoiceTaskReportSpeech(report: VoiceTaskReport): String {
            val lead = when (report.eventType.lowercase()) {
                "completed" -> "任务已完成".loc
                "failed" -> "执行失败".loc
                "action" -> "需要用户审批".loc
                "proceed" -> "方案已就绪，请审批".loc
                else -> return ""
            }
            val cleanTitle = report.title.trim()
            val cleanSummary = report.summary.trim()
            val sep = if (L10n.isChinese) "，" else ". "
            val parts = mutableListOf(lead)
            if (cleanTitle.isNotEmpty() && !cleanSummary.contains(cleanTitle, ignoreCase = true)) {
                parts.add(cleanTitle)
            }
            if (cleanSummary.isNotEmpty()) {
                parts.add(cleanSummary)
            }
            return parts.joinToString(sep)
        }

        /** 语音连接失败后，用户点「一键排查」时发送给智能体的预设提示词（按当前语言选择 zh / en / ja，三端保持一致）。 */
        val TROUBLESHOOT_PROMPT: String
            get() = troubleshootPrompt(L10n.currentLang)

        fun troubleshootPrompt(lang: L10n.AppLang = L10n.currentLang): String = when (lang) {
            L10n.AppLang.ZH -> """
                |【任务】排查「本机无法使用语音（Gemini Live）功能」的问题。
                |
                |【现象】
                |- 实时语音通话无法建立或意外中断，界面提示无法连接（如 “Couldn't connect / Try again”）
                |
                |【请按顺序排查】
                |1. 登录与授权：
                |   - 检查当前登录态的 OAuth Scope 是否完整；旧登录态可能缺少语音所需权限
                |   - 如需重新授权，先退出 Antigravity，将 jetski-standalone-oauth-token 文件重命名或移走，再重新启动并登录以拉取完整 Scope
                |2. 网络、防火墙与代理长连接：
                |   - 语音依赖对 *.googleapis.com 的双向流式长连接（HTTP/2 / gRPC bidi stream）
                |   - 检查当前网络、VPN 或防火墙是否拦截了该长连接；如本机使用代理工具（如 Clash / Sing-box 等），确认已开启 TUN 模式或支持 HTTP/2 与 gRPC 转发
                |   - 检查日志中是否出现 context canceled while waiting for connections 或连接超时特征
                |3. 系统麦克风：
                |   - 确认系统麦克风权限已授予桌面客户端，且默认输入设备正常、未被其他程序占用
                |4. 网关链路：
                |   - 检查本地网关语音 WebSocket（/voice/ws）链路与日志（mgy 会话输出）
                |   - 若上游 /voice/ws 返回 HTTP 404，说明当前后端未启用实时语音中继（例如 agy CLI 的 remote-control serve 模式）
                |
                |【输出要求】
                |- 先给出根因判断与证据（日志或命令输出），再给修复步骤
                |- 能自动修复的直接修复；涉及改配置、重启服务或重新登录的，先说明再执行
                |- 修复后验证语音是否恢复
            """.trimMargin()

            L10n.AppLang.ZH_HANT -> """
                |【任務】排查「本機無法使用語音（Gemini Live）功能」的問題。
                |
                |【現象】
                |- 即時語音通話無法建立或意外中斷，介面提示無法連線（如「Couldn't connect / Try again」）
                |
                |【請按順序排查】
                |1. 登入與授權：
                |   - 檢查目前登入狀態的 OAuth Scope 是否完整；舊登入狀態可能缺少語音所需權限
                |   - 如需重新授權，先完全結束 Antigravity，將 jetski-standalone-oauth-token 檔案重新命名或移走，再重新啟動並登入以取得完整 Scope
                |2. 網路、防火牆、VPN 與長連線：
                |   - 語音依賴對 *.googleapis.com 的雙向串流長連線（HTTP/2 / gRPC bidi stream）
                |   - 檢查目前網路、VPN、防火牆或代理是否攔截或中斷了 HTTP/2 與 gRPC 轉發
                |   - 檢查日誌中是否出現 context canceled while waiting for connections 或連線逾時特徵
                |3. 系統麥克風：
                |   - 確認系統麥克風權限已授予桌面用戶端，且預設輸入裝置正常、未被其他程式佔用
                |4. 閘道連線：
                |   - 檢查本機閘道語音 WebSocket（/voice/ws）連線與日誌（mgy 輸出）
                |   - 若上游 /voice/ws 回傳 HTTP 404，表示目前後端未開啟即時語音中繼（例如 agy CLI 的 remote-control serve 模式）
                |
                |【輸出要求】
                |- 先給出根因判斷與證據（日誌或指令輸出），再給修復步驟
                |- 能安全自動修復的直接修復；涉及改設定、重啟服務或重新登入的，先說明再執行
                |- 修復後驗證語音是否恢復正常
            """.trimMargin()

            L10n.AppLang.JA -> """
                |【タスク】このPCでリアルタイム音声（Gemini Live）に接続できない・途中で切断される原因を調査してください。
                |
                |【現象】
                |- 音声通話の接続に失敗する、または予期せず切断される（「Couldn't connect / Try again」など）。
                |
                |【確認手順（上から順に）】
                |1. ログイン状態と OAuth 権限：
                |   - 現在の OAuth トークンに音声機能に必要なスコープが揃っているか確認してください（古いセッションでは権限が不足している場合があります）。
                |   - 再認可が必要な場合は、Antigravity を完全に終了し、`jetski-standalone-oauth-token` をリネームまたは移動してから再起動・再ログインして全権限を取得してください。
                |2. ネットワーク・ファイアウォール・VPN（HTTP/2・gRPC 接続）：
                |   - 音声機能は `*.googleapis.com` への双方向ストリーミング通信（HTTP/2 / gRPC）を使用します。
                |   - ネットワーク環境、VPN、ファイアウォール、またはプロキシが HTTP/2・gRPC の常時接続を遮断・切断していないか確認してください。
                |   - ログに `context canceled while waiting for connections` などのタイムアウト・切断エラーが出ていないか確認してください。
                |3. PC のマイク設定：
                |   - OS のマイクアクセス権限がデスクトップアプリに許可されていること、および既定の入力デバイスが正常で他アプリに占有されていないことを確認してください。
                |4. ゲートウェイ接続：
                |   - ローカルゲートウェイの `/voice/ws` WebSocket 経路および `mgy` ログを確認してください。
                |   - 上流の `/voice/ws` が HTTP 404 を返す場合、現在のバックエンド（`agy remote-control serve` など）でリアルタイム音声リレーが無効になっています。
                |
                |【出力要件】
                |- まず原因の特定結果と根拠（ログやコマンド出力）を示し、その後に修復手順を提示してください。
                |- 安全に自動修復できる項目はそのまま対応し、設定変更・サービス再起動・再ログインが必要な場合は事前に説明してから実行してください。
                |- 修復後、音声機能が正常に復旧したか確認してください。
            """.trimMargin()

            L10n.AppLang.TR -> """
                |[Görev] Bu bilgisayarda gerçek zamanlı ses (Gemini Live) bağlantısının neden kurulamadığını veya beklenmedik şekilde kesildiğini teşhis et.
                |
                |[Belirtiler]
                |- Sesli aramalar bağlanamıyor veya beklenmedik şekilde kesiliyor (ör. "Couldn't connect / Try again").
                |
                |[Sırayla Kontrol Adımları]
                |1. Oturum Açma ve OAuth Yetkileri (Scope):
                |   - Mevcut OAuth token'ının ses özelliği için gereken tüm yetkileri (scope) içerip içermediğini kontrol et; eski oturumlarda ses izinleri eksik olabilir.
                |   - Yeniden yetkilendirme gerekiyorsa Antigravity'yi tamamen kapat, `jetski-standalone-oauth-token` dosyasını yeniden adlandır veya taşı, ardından uygulamayı yeniden başlatıp giriş yaparak yetkileri yenile.
                |2. Ağ, Güvenlik Duvarı, VPN ve gRPC Akışı:
                |   - Gerçek zamanlı ses, `*.googleapis.com` adresine kesintisiz çift yönlü HTTP/2 / gRPC akışı gerektirir.
                |   - Ağın, VPN'in, kurumsal güvenlik duvarının veya proxy'nin HTTP/2 / gRPC bağlantılarını kesip kesmediğini veya engelleyip engellemediğini kontrol et.
                |   - Günlüklerde `context canceled while waiting for connections` gibi zaman aşımı veya akış hatalarını incele.
                |3. Sistem Mikrofonu:
                |   - Masaüstü istemcisine mikrofon erişim izninin verildiğini ve varsayılan giriş aygıtının etkin olup başka bir uygulama tarafından kilitlenmediğini doğrula.
                |4. Yerel Gateway Bağlantısı:
                |   - Yerel gateway `/voice/ws` WebSocket aktarımını ve `mgy` günlüklerini üst akış hataları açısından incele.
                |   - Üst akış `/voice/ws` HTTP 404 döndürüyorsa bu arka uçta (ör. `agy remote-control serve`) gerçek zamanlı ses aktarımı devre dışıdır.
                |
                |[Çıktı Gereksinimleri]
                |- Önce kök nedeni somut kanıtlarla (günlük veya komut çıktısı) bildir, ardından çözüm adımlarını ver.
                |- Güvenli düzeltmeleri otomatik uygula; yapılandırma değişikliği, servis yeniden başlatma veya yeniden oturum açma gerekiyorsa önce açıklayıp sonra uygula.
                |- Düzeltme sonrasında ses bağlantısının düzeldiğini doğrula.
            """.trimMargin()

            L10n.AppLang.VI -> """
                |[Nhiệm vụ] Chẩn đoán lý do tính năng thoại thời gian thực (Gemini Live) không thể kết nối hoặc bị ngắt đột ngột trên máy tính này.
                |
                |[Hiện tượng]
                |- Cuộc gọi thoại không thể kết nối hoặc bị ngắt bất ngờ (ví dụ: "Couldn't connect / Try again").
                |
                |[Các bước kiểm tra theo thứ tự]
                |1. Đăng nhập & Quyền OAuth (Scope):
                |   - Kiểm tra xem OAuth token hiện tại có đầy đủ các scope cần thiết cho thoại hay không; phiên đăng nhập cũ có thể thiếu quyền thoại.
                |   - Nếu cần cấp quyền lại, hãy thoát hoàn toàn Antigravity, đổi tên hoặc di chuyển tệp `jetski-standalone-oauth-token`, rồi mở lại và đăng nhập để làm mới scope.
                |2. Mạng, Tường lửa, VPN & Luồng gRPC:
                |   - Thoại thời gian thực yêu cầu kết nối luồng hai chiều bền vững HTTP/2 / gRPC tới `*.googleapis.com`.
                |   - Kiểm tra xem mạng hiện tại, VPN, tường lửa doanh nghiệp hoặc proxy có chặn hoặc làm gián đoạn kết nối HTTP/2 / gRPC hay không.
                |   - Kiểm tra nhật ký xem có lỗi quá thời gian chờ hoặc ngắt luồng như `context canceled while waiting for connections` không.
                |3. Micro hệ thống:
                |   - Xác nhận quyền truy cập micro đã được cấp cho ứng dụng máy tính và thiết bị thu âm mặc định đang hoạt động, không bị ứng dụng khác chiếm độc quyền.
                |4. Liên kết Gateway cục bộ:
                |   - Kiểm tra đường truyền WebSocket `/voice/ws` của Gateway cục bộ và nhật ký `mgy` xem có lỗi từ thượng nguồn không.
                |   - Nếu `/voice/ws` thượng nguồn trả về HTTP 404, tính năng chuyển tiếp thoại thời gian thực đang tắt ở backend này (ví dụ: `agy remote-control serve`).
                |
                |[Yêu cầu đầu ra]
                |- Báo cáo nguyên nhân gốc rễ kèm bằng chứng cụ thể (nhật ký hoặc kết quả lệnh) trước, sau đó nêu các bước khắc phục.
                |- Tự động áp dụng các bản sửa an toàn; giải thích trước khi sửa cấu hình, khởi động lại dịch vụ hoặc yêu cầu đăng nhập lại.
                |- Xác minh kết nối thoại đã khôi phục sau khi sửa.
            """.trimMargin()

            L10n.AppLang.KO -> """
                |[작업] 이 컴퓨터에서 실시간 음성(Gemini Live)이 연결되지 않거나 예기치 않게 끊기는 원인을 진단하세요.
                |
                |[증상]
                |- 음성 통화가 연결되지 않거나 예기치 않게 끊김(예: "Couldn't connect / Try again").
                |
                |[순서대로 점검할 항목]
                |1. 로그인 및 OAuth 권한(Scope):
                |   - 현재 OAuth 토큰에 음성 기능에 필요한 모든 스코프가 포함되어 있는지 확인해 주세요. 이전 로그인 세션에는 음성 권한이 누락되어 있을 수 있어요.
                |   - 재인증이 필요하면 Antigravity를 완전히 종료하고 `jetski-standalone-oauth-token` 파일의 이름을 바꾸거나 이동한 뒤 다시 실행하고 로그인하여 스코프를 갱신해 주세요.
                |2. 네트워크, 방화벽, VPN 및 gRPC 스트리밍:
                |   - 실시간 음성은 `*.googleapis.com`으로의 지속적인 양방향 HTTP/2 / gRPC 스트리밍 연결이 필요해요.
                |   - 네트워크, VPN, 사내 방화벽 또는 프록시가 HTTP/2 / gRPC 연결을 차단하거나 끊고 있는지 확인해 주세요.
                |   - 로그에 `context canceled while waiting for connections` 같은 시간 초과나 스트림 오류가 있는지 확인해 주세요.
                |3. 시스템 마이크:
                |   - 데스크톱 클라이언트에 마이크 접근 권한이 허용되어 있는지, 기본 입력 장치가 정상 작동하며 다른 앱이 독점하고 있지 않은지 확인해 주세요.
                |4. 로컬 게이트웨이 연결:
                |   - 로컬 게이트웨이 `/voice/ws` WebSocket 릴레이와 `mgy` 로그에서 업스트림 오류를 확인해 주세요.
                |   - 업스트림 `/voice/ws`가 HTTP 404를 반환하면 현재 백엔드(예: `agy remote-control serve`)에서 실시간 음성 릴레이가 비활성화된 상태예요.
                |
                |[출력 요구사항]
                |- 먼저 구체적인 근거(로그 또는 명령 출력)와 함께 근본 원인을 보고하고, 이어서 해결 단계를 제시하세요.
                |- 안전한 수정은 자동으로 적용하되, 설정 변경·서비스 재시작·재로그인이 필요한 경우 먼저 설명한 뒤 진행하세요.
                |- 수정 후 음성 연결이 복구되었는지 확인하세요.
            """.trimMargin()

            L10n.AppLang.PT_BR -> """
                |[Tarefa] Diagnosticar por que a voz em tempo real (Gemini Live) não consegue conectar ou foi interrompida inesperadamente neste computador.
                |
                |[Sintomas]
                |- Chamadas de voz falham ao conectar ou caem inesperadamente (ex.: "Couldn't connect / Try again").
                |
                |[Etapas de diagnóstico (em ordem)]
                |1. Login e Escopos OAuth:
                |   - Verifique se o token OAuth atual inclui todos os escopos necessários para voz; sessões antigas podem não ter permissões de voz.
                |   - Se precisar reautorizar, feche o Antigravity completamente, renomeie ou mova o arquivo `jetski-standalone-oauth-token`, depois abra e faça login novamente para atualizar os escopos.
                |2. Rede, Firewall, VPN e Streaming gRPC:
                |   - A voz em tempo real requer streaming bidirecional persistente HTTP/2 / gRPC para `*.googleapis.com`.
                |   - Verifique se a rede, VPN, firewall corporativo ou proxy está bloqueando ou derrubando conexões HTTP/2 / gRPC.
                |   - Inspecione os logs em busca de timeouts ou erros de stream como `context canceled while waiting for connections`.
                |3. Microfone do Sistema:
                |   - Confirme que o acesso ao microfone foi concedido ao cliente desktop e que o dispositivo de entrada padrão está ativo e não bloqueado exclusivamente por outro aplicativo.
                |4. Link do Gateway Local:
                |   - Verifique o relay WebSocket `/voice/ws` do gateway local e os logs do `mgy` quanto a erros de upstream.
                |   - Se o `/voice/ws` upstream retornar HTTP 404, o relay de voz em tempo real está desativado neste backend (ex.: `agy remote-control serve`).
                |
                |[Requisitos de saída]
                |- Relate primeiro a causa raiz com evidências concretas (logs ou saída de comandos), seguido pelas etapas de correção.
                |- Aplique correções seguras automaticamente; explique antes de alterar configurações, reiniciar serviços ou exigir novo login.
                |- Verifique se a conectividade de voz foi restaurada após a correção.
            """.trimMargin()

            L10n.AppLang.RU -> """
                |[Задача] Диагностировать, почему голосовой режим в реальном времени (Gemini Live) не подключается или неожиданно обрывается на этом компьютере.
                |
                |[Симптомы]
                |- Голосовые звонки не подключаются или неожиданно прерываются (например, "Couldn't connect / Try again").
                |
                |[Порядок проверки]
                |1. Вход и права OAuth (Scope):
                |   - Проверьте, содержит ли текущий OAuth-токен все необходимые права для голоса; в старых сессиях их может не быть.
                |   - Если требуется повторная авторизация, полностью закройте Antigravity, переименуйте или переместите файл `jetski-standalone-oauth-token`, затем снова запустите приложение и выполните вход.
                |2. Сеть, брандмауэр, VPN и потоки gRPC:
                |   - Голосовой режим требует постоянного двунаправленного HTTP/2 / gRPC-соединения к `*.googleapis.com`.
                |   - Проверьте, не блокируют и не разрывают ли сеть, VPN, корпоративный брандмауэр или прокси соединения HTTP/2 / gRPC.
                |   - Проверьте журналы на тайм-ауты или ошибки потока, например `context canceled while waiting for connections`.
                |3. Системный микрофон:
                |   - Убедитесь, что настольному клиенту выдан доступ к микрофону, устройство ввода по умолчанию активно и не занято монопольно другим приложением.
                |4. Локальный шлюз:
                |   - Проверьте WebSocket-ретрансляцию `/voice/ws` локального шлюза и журналы `mgy` на ошибки восходящего канала.
                |   - Если восходящий `/voice/ws` возвращает HTTP 404, голосовой режим отключён в этом бэкенде (например, `agy remote-control serve`).
                |
                |[Требования к результату]
                |- Сначала укажите первопричину с конкретными доказательствами (журналы или вывод команд), затем шаги исправления.
                |- Безопасные исправления примените автоматически; перед изменением настроек, перезапуском сервисов или повторным входом сначала объясните действия.
                |- После исправления проверьте, восстановилась ли голосовая связь.
            """.trimMargin()

            L10n.AppLang.ES -> """
                |[Tarea] Diagnosticar por qué la voz en tiempo real (Gemini Live) no logra conectarse o se interrumpe de forma inesperada en esta computadora.
                |
                |[Síntomas]
                |- Las llamadas de voz fallan al conectar o se cortan de forma inesperada (p. ej., "Couldn't connect / Try again").
                |
                |[Pasos de diagnóstico (en orden)]
                |1. Inicio de sesión y permisos OAuth (Scope):
                |   - Verifica si el token OAuth actual incluye todos los permisos necesarios para voz; las sesiones antiguas pueden carecer de ellos.
                |   - Si se requiere reautorizar, cierra Antigravity por completo, renombra o mueve el archivo `jetski-standalone-oauth-token`, vuelve a abrir la aplicación e inicia sesión de nuevo para actualizar los permisos.
                |2. Red, firewall, VPN y streaming gRPC:
                |   - La voz en tiempo real requiere conexiones bidireccionales persistentes HTTP/2 / gRPC hacia `*.googleapis.com`.
                |   - Comprueba si la red, VPN, firewall corporativo o proxy está bloqueando o interrumpiendo conexiones HTTP/2 / gRPC.
                |   - Revisa los registros en busca de tiempos de espera agotados o errores de flujo como `context canceled while waiting for connections`.
                |3. Micrófono del sistema:
                |   - Verifica que el cliente de escritorio tenga permiso de micrófono y que el dispositivo de entrada predeterminado esté activo y no esté bloqueado en exclusiva por otra app.
                |4. Enlace del gateway local:
                |   - Revisa el relay WebSocket `/voice/ws` del gateway local y los registros de `mgy` para detectar errores de upstream.
                |   - Si `/voice/ws` en upstream devuelve HTTP 404, la voz en tiempo real está desactivada en este backend (p. ej., `agy remote-control serve`).
                |
                |[Requisitos de salida]
                |- Informa primero la causa raíz con evidencia concreta (registros o salida de comandos), seguida de los pasos de solución.
                |- Aplica correcciones seguras automáticamente; explica antes de cambiar configuraciones, reiniciar servicios o pedir un nuevo inicio de sesión.
                |- Verifica que la conectividad de voz se haya restablecido tras la corrección.
            """.trimMargin()

            L10n.AppLang.DE -> """
                |[Aufgabe] Diagnostizieren, warum Echtzeit-Sprache (Gemini Live) auf diesem Computer keine Verbindung herstellt oder unerwartet abbricht.
                |
                |[Symptome]
                |- Sprachanrufe verbinden nicht oder brechen unerwartet ab (z. B. "Couldn't connect / Try again").
                |
                |[Prüfschritte (in dieser Reihenfolge)]
                |1. Anmeldung & OAuth-Scopes:
                |   - Prüfe, ob der aktuelle OAuth-Token alle erforderlichen Sprach-Scopes enthält; ältere Sitzungen enthalten diese ggf. nicht.
                |   - Falls eine erneute Autorisierung nötig ist, beende Antigravity vollständig, benenne die Datei `jetski-standalone-oauth-token` um oder verschiebe sie, starte neu und melde dich erneut an.
                |2. Netzwerk, Firewall, VPN & gRPC-Streaming:
                |   - Echtzeit-Sprache benötigt dauerhafte bidirektionale HTTP/2- / gRPC-Streams zu `*.googleapis.com`.
                |   - Prüfe, ob Netzwerk, VPN, Unternehmens-Firewall oder Proxy HTTP/2- / gRPC-Verbindungen blockieren oder trennen.
                |   - Prüfe die Logs auf Timeouts oder Stream-Fehler wie `context canceled while waiting for connections`.
                |3. Systemmikrofon:
                |   - Prüfe, ob dem Desktop-Client der Mikrofonzugriff erteilt wurde und das Standard-Eingabegerät aktiv sowie nicht exklusiv durch eine andere App belegt ist.
                |4. Lokale Gateway-Verbindung:
                |   - Prüfe das lokale `/voice/ws`-WebSocket-Relay und die `mgy`-Logs auf Upstream-Fehler.
                |   - Gibt der Upstream für `/voice/ws` HTTP 404 zurück, ist Echtzeit-Sprache in diesem Backend deaktiviert (z. B. `agy remote-control serve`).
                |
                |[Ausgabeanforderungen]
                |- Nenne zuerst die Ursache mit konkreten Belegen (Logs oder Befehlsausgaben) und danach die Lösungsschritte.
                |- Wende sichere Korrekturen automatisch an; erkläre Änderungen an Einstellungen, Dienst-Neustarts oder erneute Anmeldungen vorher.
                |- Bestätige nach der Behebung, dass die Sprachverbindung wieder funktioniert.
            """.trimMargin()

            L10n.AppLang.FR -> """
                |[Tâche] Diagnostiquer pourquoi la voix en temps réel (Gemini Live) ne se connecte pas ou s'interrompt de façon inattendue sur cet ordinateur.
                |
                |[Symptômes]
                |- Les appels vocaux échouent à se connecter ou coupent brutalement (ex. : "Couldn't connect / Try again").
                |
                |[Étapes de diagnostic (dans l'ordre)]
                |1. Connexion et autorisations OAuth (Scope) :
                |   - Vérifiez si le jeton OAuth actuel inclut toutes les autorisations requises pour la voix ; d'anciennes sessions peuvent en être dépourvues.
                |   - Si une réautorisation est nécessaire, quittez complètement Antigravity, renommez ou déplacez le fichier `jetski-standalone-oauth-token`, puis relancez l'application et reconnectez-vous.
                |2. Réseau, pare-feu, VPN et flux gRPC :
                |   - La voix en temps réel exige un flux bidirectionnel persistant HTTP/2 / gRPC vers `*.googleapis.com`.
                |   - Vérifiez si le réseau, le VPN, un pare-feu d'entreprise ou un proxy bloque ou interrompt les connexions HTTP/2 / gRPC.
                |   - Examinez les journaux à la recherche d'expirations ou d'erreurs de flux telles que `context canceled while waiting for connections`.
                |3. Microphone système :
                |   - Vérifiez que l'accès au microphone est accordé au client de bureau et que le périphérique d'entrée par défaut est actif et non monopolisé par une autre application.
                |4. Liaison de la passerelle locale :
                |   - Vérifiez le relais WebSocket `/voice/ws` de la passerelle locale et les journaux `mgy` pour détecter toute erreur en amont.
                |   - Si `/voice/ws` en amont renvoie HTTP 404, le relais vocal en temps réel est désactivé sur ce backend (ex. : `agy remote-control serve`).
                |
                |[Format attendu]
                |- Indiquez d'abord la cause racine avec des preuves concrètes (journaux ou sorties de commande), puis les étapes de résolution.
                |- Appliquez automatiquement les correctifs sûrs ; expliquez avant de modifier la configuration, de redémarrer un service ou d'exiger une reconnexion.
                |- Vérifiez que la connexion vocale fonctionne à nouveau après correction.
            """.trimMargin()

            L10n.AppLang.ID -> """
                |[Tugas] Diagnosis mengapa fitur suara waktu nyata (Gemini Live) gagal terhubung atau terputus mendadak di komputer ini.
                |
                |[Gejala]
                |- Panggilan suara gagal tersambung atau terputus tiba-tiba (mis. "Couldn't connect / Try again").
                |
                |[Langkah Pemeriksaan (berurutan)]
                |1. Login & Cakupan OAuth (Scope):
                |   - Periksa apakah token OAuth saat ini mencakup semua izin yang diperlukan untuk suara; sesi lama mungkin belum memiliki izin suara.
                |   - Jika perlu otorisasi ulang, tutup Antigravity sepenuhnya, ganti nama atau pindahkan file `jetski-standalone-oauth-token`, lalu buka kembali dan masuk ulang untuk memperbarui scope.
                |2. Jaringan, Firewall, VPN & Streaming gRPC:
                |   - Suara waktu nyata membutuhkan koneksi streaming dua arah HTTP/2 / gRPC yang persisten ke `*.googleapis.com`.
                |   - Periksa apakah jaringan, VPN, firewall kantor, atau proxy memblokir atau memutus koneksi HTTP/2 / gRPC.
                |   - Periksa log untuk error batas waktu atau stream seperti `context canceled while waiting for connections`.
                |3. Mikrofon Sistem:
                |   - Pastikan izin mikrofon sudah diberikan ke aplikasi desktop serta perangkat input default aktif dan tidak dikunci oleh aplikasi lain.
                |4. Koneksi Gateway Lokal:
                |   - Periksa relay WebSocket `/voice/ws` pada gateway lokal dan log `mgy` untuk mendeteksi error upstream.
                |   - Jika `/voice/ws` upstream mengembalikan HTTP 404, relay suara waktu nyata dinonaktifkan di backend ini (mis. `agy remote-control serve`).
                |
                |[Ketentuan Output]
                |- Laporkan akar masalah beserta bukti nyata (log atau output perintah) terlebih dahulu, lalu langkah perbaikannya.
                |- Terapkan perbaikan aman secara otomatis; jelaskan dulu sebelum mengubah konfigurasi, memulai ulang layanan, atau meminta login ulang.
                |- Pastikan koneksi suara sudah kembali normal setelah perbaikan.
            """.trimMargin()

            L10n.AppLang.TH -> """
                |[งาน] วินิจฉัยสาเหตุที่ระบบเสียงแบบเรียลไทม์ (Gemini Live) ไม่สามารถเชื่อมต่อหรือหลุดกะทันหันบนคอมพิวเตอร์เครื่องนี้
                |
                |[อาการ]
                |- การโทรด้วยเสียงเชื่อมต่อไม่สำเร็จหรือตัดการเชื่อมต่อเอง (เช่น "Couldn't connect / Try again")
                |
                |[ขั้นตอนการตรวจสอบตามลำดับ]
                |1. การเข้าสู่ระบบและสิทธิ์ OAuth (Scope):
                |   - ตรวจสอบว่าโทเค็น OAuth ปัจจุบันมีสิทธิ์ที่จำเป็นสำหรับเสียงครบถ้วนหรือไม่ เซสชันเก่าอาจขาดสิทธิ์ด้านเสียง
                |   - หากต้องขอสิทธิ์ใหม่ ให้ปิด Antigravity ให้สนิท เปลี่ยนชื่อหรือย้ายไฟล์ `jetski-standalone-oauth-token` จากนั้นเปิดใหม่และเข้าสู่ระบบอีกครั้ง
                |2. เครือข่าย ไฟร์วอลล์ VPN และสตรีมมิ่ง gRPC:
                |   - ระบบเสียงแบบเรียลไทม์ต้องใช้การเชื่อมต่อสตรีมสองทางแบบต่อเนื่องผ่าน HTTP/2 / gRPC ไปยัง `*.googleapis.com`
                |   - ตรวจสอบว่าเครือข่าย VPN ไฟร์วอลล์ หรือพร็อกซีบล็อกหรือตัดการเชื่อมต่อ HTTP/2 / gRPC หรือไม่
                |   - ตรวจสอบล็อกว่ามีข้อผิดพลาดหมดเวลาหรือสตรีมขาด เช่น `context canceled while waiting for connections` หรือไม่
                |3. ไมโครโฟนของระบบ:
                |   - ยืนยันว่าได้อนุญาตสิทธิ์ไมโครโฟนให้แอปบนเดสก์ท็อปแล้ว และอุปกรณ์รับเสียงเริ่มต้นทำงานปกติโดยไม่ถูกแอปอื่นใช้งานค้างไว้
                |4. การเชื่อมต่อเกตเวย์ในเครื่อง:
                |   - ตรวจสอบ WebSocket `/voice/ws` ของเกตเวย์และล็อก `mgy` ว่ามีข้อผิดพลาดจากต้นทางหรือไม่
                |   - หากต้นทาง `/voice/ws` ตอบกลับ HTTP 404 แสดงว่าแบ็กเอนด์นี้ปิดใช้งานรีเลย์เสียงแบบเรียลไทม์อยู่ (เช่น `agy remote-control serve`)
                |
                |[ข้อกำหนดผลลัพธ์]
                |- ระบุสาเหตุหลักพร้อมหลักฐานชัดเจน (ล็อกหรือผลคำสั่ง) ก่อน แล้วจึงเสนอขั้นตอนแก้ไข
                |- ดำเนินการแก้ไขส่วนที่ปลอดภัยได้โดยอัตโนมัติ หากต้องแก้การตั้งค่า รีสตาร์ตบริการ หรือเข้าสู่ระบบใหม่ ให้อธิบายก่อนทำ
                |- ยืนยันว่าการเชื่อมต่อเสียงกลับมาใช้งานได้ปกติหลังแก้ไขแล้ว
            """.trimMargin()

            L10n.AppLang.IT -> """
                |[Attività] Diagnostica perché la voce in tempo reale (Gemini Live) non riesce a connettersi o si è interrotta inaspettatamente su questo computer.
                |
                |[Sintomi]
                |- Le chiamate vocali non riescono a connettersi o cadono improvvisamente (es. "Couldn't connect / Try again").
                |
                |[Passaggi diagnostici (in ordine)]
                |1. Accesso e autorizzazioni OAuth (Scope):
                |   - Verifica se il token OAuth corrente include tutti gli scope vocali richiesti; le sessioni precedenti potrebbero esserne prive.
                |   - Se serve riautorizzare, chiudi completamente Antigravity, rinomina o sposta il file `jetski-standalone-oauth-token`, poi riavvia e accedi nuovamente per aggiornare gli scope.
                |2. Rete, firewall, VPN e streaming gRPC:
                |   - La voce in tempo reale richiede uno stream bidirezionale persistente HTTP/2 / gRPC verso `*.googleapis.com`.
                |   - Verifica se rete, VPN, firewall aziendale o proxy stanno bloccando o interrompendo le connessioni HTTP/2 / gRPC.
                |   - Controlla i log alla ricerca di timeout o errori di stream come `context canceled while waiting for connections`.
                |3. Microfono di sistema:
                |   - Verifica che l'autorizzazione al microfono sia concessa al client desktop e che il dispositivo di input predefinito sia attivo e non occupato da altre app.
                |4. Collegamento gateway locale:
                |   - Controlla il Relay WebSocket `/voice/ws` del gateway locale e i log di `mgy` per eventuali errori upstream.
                |   - Se `/voice/ws` upstream restituisce HTTP 404, il relay vocale in tempo reale è disabilitato su questo backend (es. `agy remote-control serve`).
                |
                |[Requisiti di output]
                |- Indica prima la causa principale con prove concrete (log o output dei comandi), poi i passaggi di risoluzione.
                |- Applica automaticamente le correzioni sicure; spiega prima di modificare configurazioni, riavviare servizi o richiedere un nuovo accesso.
                |- Verifica che la connessione vocale funzioni di nuovo dopo l'intervento.
            """.trimMargin()

            L10n.AppLang.PL -> """
                |[Zadanie] Zdiagnozuj, dlaczego głos w czasie rzeczywistym (Gemini Live) nie może się połączyć lub niespodziewanie rozłączył się na tym komputerze.
                |
                |[Objawy]
                |- Połączenia głosowe nie mogą się nawiązać lub nagle się zrywają (np. "Couldn't connect / Try again").
                |
                |[Kroki diagnostyczne (po kolei)]
                |1. Logowanie i uprawnienia OAuth (Scope):
                |   - Sprawdź, czy bieżący token OAuth zawiera wszystkie wymagane uprawnienia głosowe; starsze sesje mogą ich nie mieć.
                |   - Jeśli wymagana jest ponowna autoryzacja, całkowicie zamknij Antigravity, zmień nazwę lub przenieś plik `jetski-standalone-oauth-token`, a następnie uruchom ponownie i zaloguj się, aby odświeżyć uprawnienia.
                |2. Sieć, zapora, VPN i strumieniowanie gRPC:
                |   - Głos w czasie rzeczywistym wymaga stałego dwukierunkowego strumienia HTTP/2 / gRPC do `*.googleapis.com`.
                |   - Sprawdź, czy sieć, VPN, zapora firmowa lub proxy nie blokują ani nie zrywają połączeń HTTP/2 / gRPC.
                |   - Sprawdź logi pod kątem przekroczenia limitu czasu lub błędów strumienia, takich jak `context canceled while waiting for connections`.
                |3. Mikrofon systemowy:
                |   - Upewnij się, że aplikacja desktopowa ma uprawnienia do mikrofonu, a domyślne urządzenie wejściowe działa i nie jest zajęte przez inną aplikację.
                |4. Połączenie lokalnej bramy:
                |   - Sprawdź Relay WebSocket `/voice/ws` lokalnej bramy oraz logi `mgy` pod kątem błędów upstream.
                |   - Jeśli upstream `/voice/ws` zwraca HTTP 404, przekaźnik głosowy w czasie rzeczywistym jest wyłączony na tym backendzie (np. `agy remote-control serve`).
                |
                |[Wymagania dotyczące wyniku]
                |- Najpierw podaj przyczynę źródłową wraz z konkretnymi dowodami (logi lub wynik poleceń), a potem kroki naprawcze.
                |- Bezpieczne poprawki stosuj automatycznie; przed zmianą konfiguracji, restartem usług lub wymuszeniem ponownego logowania najpierw to wyjaśnij.
                |- Po naprawie potwierdź, że połączenie głosowe znów działa prawidłowo.
            """.trimMargin()

            L10n.AppLang.AR -> """
                |[المهمة] شخّص سبب تعذّر اتصال الصوت الفوري (Gemini Live) أو انقطاعه بشكل غير متوقع على هذا الحاسوب.
                |
                |[الأعراض]
                |- فشل اتصال المكالمات الصوتية أو انقطاعها فجأة (مثل "Couldn't connect / Try again").
                |
                |[خطوات التشخيص (بالترتيب)]
                |1. تسجيل الدخول وأذونات OAuth (Scope):
                |   - تحقق مما إذا كان رمز OAuth الحالي يتضمن جميع أذونات الصوت المطلوبة؛ قد تفتقر الجلسات القديمة إليها.
                |   - إذا لزمت إعادة التفويض، أغلق Antigravity تماماً وأعد تسمية أو نقل ملف `jetski-standalone-oauth-token`، ثم أعد التشغيل وسجّل الدخول مجدداً لتحديث الأذونات.
                |2. الشبكة وجدار الحماية وVPN وبث gRPC:
                |   - يتطلب الصوت الفوري بثاً ثنائي الاتجاه مستمراً عبر HTTP/2 / gRPC إلى `*.googleapis.com`.
                |   - تحقق مما إذا كانت الشبكة أو VPN أو جدار الحماية أو الوكيل تمنع أو تقطع اتصالات HTTP/2 / gRPC.
                |   - افحص السجلات بحثاً عن انتهاء المهلة أو أخطاء البث مثل `context canceled while waiting for connections`.
                |3. ميكروفون النظام:
                |   - تأكد من منح إذن الميكروفون لتطبيق سطح المكتب، وأن جهاز الإدخال الافتراضي نشط وغير مستخدم حصرياً بواسطة تطبيق آخر.
                |4. رابط البوابة المحلية:
                |   - افحص Relay WebSocket `/voice/ws` في البوابة المحلية وسجلات `mgy` بحثاً عن أخطاء المنبع.
                |   - إذا أعاد `/voice/ws` في المنبع HTTP 404، فهذا يعني أن Relay الصوت الفوري معطّل في هذه الخلفية (مثل `agy remote-control serve`).
                |
                |[متطلبات النتيجة]
                |- اذكر السبب الجذري أولاً بأدلة ملموسة (السجلات أو مخرجات الأوامر)، ثم خطوات الإصلاح.
                |- طبّق الإصلاحات الآمنة تلقائياً؛ واشرح قبل تعديل الإعدادات أو إعادة تشغيل الخدمات أو طلب إعادة تسجيل الدخول.
                |- تحقق بعد الإصلاح من عودة اتصال الصوت للعمل بشكل طبيعي.
            """.trimMargin()

            L10n.AppLang.UK -> """
                |[Завдання] З'ясуй, чому голосовий зв'язок у реальному часі (Gemini Live) не може підключитися або раптово перервався на цьому комп'ютері.
                |
                |[Симптоми]
                |- Голосові дзвінки не підключаються або раптово обриваються (наприклад, "Couldn't connect / Try again").
                |
                |[Кроки діагностики (по черзі)]
                |1. Вхід і дозволи OAuth (Scope):
                |   - Перевір, чи містить поточний OAuth-токен усі потрібні голосові дозволи; у старіших сесіях їх може бракувати.
                |   - Якщо потрібна повторна авторизація, повністю закрий Antigravity, перейменуй або перемісти файл `jetski-standalone-oauth-token`, а потім перезапусти застосунок і увійди знову, щоб оновити дозволи.
                |2. Мережа, брандмауер, VPN і потоки gRPC:
                |   - Голос у реальному часі потребує постійного двостороннього потоку HTTP/2 / gRPC до `*.googleapis.com`.
                |   - Перевір, чи не блокують і не обривають з'єднання HTTP/2 / gRPC мережа, VPN, корпоративний брандмауер або проксі.
                |   - Перевір журнали на наявність перевищення часу очікування або помилок потоку, як-от `context canceled while waiting for connections`.
                |3. Системний мікрофон:
                |   - Переконайся, що настільному клієнту надано доступ до мікрофона, а типовий пристрій введення активний і не зайнятий іншою програмою.
                |4. Канал локального шлюзу:
                |   - Перевір WebSocket-ретранслятор `/voice/ws` локального шлюзу та журнали `mgy` на наявність помилок вищестоящого сервісу.
                |   - Якщо `/voice/ws` повертає HTTP 404, голосовий ретранслятор у реальному часі вимкнено на цьому бекенді (наприклад, `agy remote-control serve`).
                |
                |[Вимоги до результату]
                |- Спершу вкажи першопричину з конкретними доказами (журнали або вивід команд), а потім — кроки виправлення.
                |- Безпечні виправлення застосовуй автоматично; перед зміною конфігурацій, перезапуском служб або повторним входом спершу поясни це.
                |- Після виправлення підтвердь, що голосове з'єднання знову працює стабільно.
            """.trimMargin()

            L10n.AppLang.HE -> """
                |[משימה] אבחן מדוע שיחה קולית בזמן אמת (Gemini Live) אינה מתחברת או התנתקה באופן בלתי צפוי במחשב זה.
                |
                |[תסמינים]
                |- שיחות קוליות נכשלות בהתחברות או מתנתקות בפתאומיות (למשל "Couldn't connect / Try again").
                |
                |[שלבי אבחון (לפי הסדר)]
                |1. התחברות והרשאות OAuth (Scope):
                |   - בדוק אם אסימון ה-OAuth הנוכחי כולל את כל הרשאות הקול הנדרשות; בסשנים ישנים יותר ייתכן שהן חסרות.
                |   - אם נדרש אישור מחדש, סגור את Antigravity לחלוטין, שנה שם או העבר את הקובץ `jetski-standalone-oauth-token`, ואז הפעל מחדש והתחבר כדי לרענן הרשאות.
                |2. רשת, חומת אש, VPN והזרמת gRPC:
                |   - קול בזמן אמת דורש חיבור הזרמה דו-כיווני מתמשך של HTTP/2 / gRPC אל `*.googleapis.com`.
                |   - בדוק אם הרשת, ה-VPN, חומת האש הארגונית או שרת הפרוקסי חוסמים או מנתקים חיבורי HTTP/2 / gRPC.
                |   - בדוק ביומנים שגיאות פסק זמן או הזרמה כגון `context canceled while waiting for connections`.
                |3. מיקרופון המערכת:
                |   - ודא שניתנה גישת מיקרופון ליישום שולחן העבודה ושהתקן הקלט ברירת המחדל פעיל ואינו תפוס בלעדית על ידי יישום אחר.
                |4. חיבור השער המקומי:
                |   - בדוק את ממסר ה-WebSocket `/voice/ws` בשער המקומי ואת יומני `mgy` לאיתור שגיאות upstream.
                |   - אם `/voice/ws` מחזיר HTTP 404, ממסר הקול בזמן אמת מושבת ב-backend זה (למשל `agy remote-control serve`).
                |
                |[דרישות לפלט]
                |- דווח תחילה על סיבת השורש עם ראיות קונקרטיות (יומנים או פלט פקודות), ולאחר מכן את שלבי התיקון.
                |- החל תיקונים בטוחים באופן אוטומטי; הסבר לפני שינוי הגדרות, הפעלה מחדש של שירותים או בקשה להתחברות מחדש.
                |- אמת לאחר התיקון שחיבור הקול חזר לפעול כרגיל.
            """.trimMargin()

            L10n.AppLang.MS -> """
                |[Tugasan] Diagnosis punca suara masa nyata (Gemini Live) gagal disambungkan atau terputus secara tiba-tiba pada komputer ini.
                |
                |[Gejala]
                |- Panggilan suara gagal disambungkan atau terputus secara mengejut (contohnya "Couldn't connect / Try again").
                |
                |[Langkah Diagnostik (mengikut urutan)]
                |1. Log Masuk & Skop OAuth:
                |   - Semak sama ada token OAuth semasa merangkumi semua skop suara yang diperlukan; sesi lama mungkin kekurangan kebenaran suara.
                |   - Jika pengesahan semula diperlukan, tutup Antigravity sepenuhnya, namakan semula atau alihkan fail `jetski-standalone-oauth-token`, kemudian lancarkan semula dan log masuk untuk menyegar semula skop.
                |2. Rangkaian, Tembok Api, VPN & Penstriman gRPC:
                |   - Suara masa nyata memerlukan penstriman dwiarah HTTP/2 / gRPC berterusan ke `*.googleapis.com`.
                |   - Semak sama ada rangkaian, VPN, tembok api korporat atau proksi menyekat atau memutuskan sambungan HTTP/2 / gRPC.
                |   - Periksa log bagi ralat tamat masa atau strim seperti `context canceled while waiting for connections`.
                |3. Mikrofon Sistem:
                |   - Pastikan akses mikrofon diberikan kepada klien desktop dan peranti input lalai aktif serta tidak dikunci secara eksklusif oleh apl lain.
                |4. Pautan Gerbang Tempatan:
                |   - Semak geganti WebSocket `/voice/ws` gerbang tempatan dan log `mgy` untuk ralat huluan.
                |   - Jika huluan `/voice/ws` mengembalikan HTTP 404, geganti suara masa nyata dinyahdayakan pada bahagian belakang ini (contohnya `agy remote-control serve`).
                |
                |[Keperluan Output]
                |- Laporkan punca utama beserta bukti kukuh (log atau output arahan) terlebih dahulu, diikuti langkah pembaikan.
                |- Gunakan pembaikan selamat secara automatik; jelaskan terlebih dahulu sebelum mengubah konfigurasi, memulakan semula perkhidmatan atau meminta log masuk semula.
                |- Sahkan sama ada sambungan suara pulih seperti biasa selepas pembaikan.
            """.trimMargin()

            L10n.AppLang.EN -> """
                |[Task] Diagnose why real-time voice (Gemini Live) cannot connect or was unexpectedly interrupted on this computer.
                |
                |[Symptoms]
                |- Voice calls fail to connect or drop unexpectedly (e.g. "Couldn't connect / Try again").
                |
                |[Troubleshooting Steps (in order)]
                |1. Sign-in & OAuth Scope:
                |   - Check whether the current OAuth token includes all required voice scopes; older sessions may be missing voice permissions.
                |   - If re-authorization is needed, quit Antigravity completely, rename or move the `jetski-standalone-oauth-token` file, then relaunch and sign in again to refresh scopes.
                |2. Network, Firewall, VPN & gRPC Streaming:
                |   - Real-time voice requires persistent bidirectional HTTP/2 / gRPC streaming to `*.googleapis.com`.
                |   - Check whether the network, VPN, corporate firewall, or proxy is dropping or blocking HTTP/2 / gRPC connections.
                |   - Inspect logs for timeout or stream errors such as `context canceled while waiting for connections`.
                |3. System Microphone:
                |   - Verify that microphone access is granted to the desktop client and that the default input device is active and not exclusively held by another app.
                |4. Local Gateway Link:
                |   - Check the local gateway `/voice/ws` WebSocket relay and `mgy` logs for upstream errors.
                |   - If upstream `/voice/ws` returns HTTP 404, real-time voice relay is disabled by this backend (e.g. `agy remote-control serve`).
                |
                |[Output Requirements]
                |- Report the root cause with concrete evidence (logs or command output) first, followed by fix steps.
                |- Apply safe fixes automatically; explain before changing configs, restarting services, or requiring re-login.
                |- Verify whether voice connectivity is restored after the fix.
            """.trimMargin()
        }

        /** 网关检测到上游 /voice/ws 返回 HTTP 404（例如 agy CLI remote-control serve）时下发的失败码。 */
        const val FAILURE_REASON_RELAY_DISABLED = 100

        val SUPPORTED_SPEEDS = listOf(0.75, 1.0, 1.25, 1.5, 1.75, 2.0)
        private const val MIC_SAMPLE_RATE = 16000
        private const val PLAYBACK_SAMPLE_RATE = 24000
        private const val CHUNK_SAMPLES = 640 // 40ms @ 16kHz
        private const val CHUNK_BYTES = CHUNK_SAMPLES * 2 // 1280 bytes
        private const val MIN_JITTER_BYTES = 7200 // ~150ms @ 24kHz 16-bit mono
        private const val MAX_PLAYBACK_QUEUE_BYTES = 2 * 1024 * 1024 // 2 MiB (~43.6s @ 24kHz 16-bit mono) hard cap
        private const val JITTER_TIMEOUT_MS = 120L // 120ms max initial wait
        private const val PLAYBACK_IDLE_REBUFFER_MS = 450L // only re-arm jitter pre-buffering after real turn pause
        private const val AGENT_SPEAKING_DECAY_MS = 250L
        private const val MAX_TRACK_WRITE_BYTES = 4800 // 100ms slice @ 24kHz PCM16 mono for prompt barge-in & head tracking
        internal const val ECHO_GATE_TAIL_MS = 280L
        internal const val MANUAL_BARGE_IN_SETTLE_MS = 80L
        internal const val MANUAL_BARGE_IN_DROP_MS = 1600L
        internal const val PLAYBACK_HEAD_SAFETY_CAP_MS = 450L
        private const val WRITE_OUTCOME_OK = 0
        private const val WRITE_OUTCOME_ABORTED = 1
        private const val WRITE_OUTCOME_RECOVER = 2

        internal fun isWirelessVoiceHeadsetDeviceType(type: Int): Boolean = when (type) {
            AudioDeviceInfo.TYPE_BLUETOOTH_SCO,
            AudioDeviceInfo.TYPE_BLE_HEADSET,
            AudioDeviceInfo.TYPE_HEARING_AID -> true
            else -> false
        }

        internal fun isWiredHeadsetOrHeadphonesDeviceType(type: Int): Boolean = when (type) {
            AudioDeviceInfo.TYPE_WIRED_HEADSET,
            AudioDeviceInfo.TYPE_WIRED_HEADPHONES,
            AudioDeviceInfo.TYPE_USB_HEADSET -> true
            else -> false
        }

        /**
         * 根据用户「外放音频模式」偏好与当前输出设备解析实际音频策略：
         * - 默认 CALL：沿用 MODE_IN_COMMUNICATION + 硬件 AEC 全双工通话；
         * - MEDIA + 有线/USB 耳机：高音质媒体输出且耳机物理隔离，无需回声门控（保留全双工）；
         * - MEDIA + 蓝牙通话耳机（SCO/BLE/助听器）：自动回退通话模式，保障蓝牙耳机麦克风可用；
         * - MEDIA + 机身扬声器（或纯 A2DP 外放）：启用 MODE_NORMAL + USAGE_MEDIA 高音质外放，
         *   并开启基于硬件播放进度的回声门控防止 AI 自激打断。
         */
        internal fun resolveEffectiveAudioProfile(
            preferredMode: VoiceSpeakerAudioMode,
            outputDeviceTypes: List<Int>
        ): EffectiveVoiceAudioProfile {
            if (preferredMode != VoiceSpeakerAudioMode.MEDIA) {
                return EffectiveVoiceAudioProfile(useMediaPlayback = false, enableEchoGate = false)
            }
            if (outputDeviceTypes.any { isWiredHeadsetOrHeadphonesDeviceType(it) }) {
                return EffectiveVoiceAudioProfile(useMediaPlayback = true, enableEchoGate = false)
            }
            if (outputDeviceTypes.any { isWirelessVoiceHeadsetDeviceType(it) }) {
                return EffectiveVoiceAudioProfile(useMediaPlayback = false, enableEchoGate = false)
            }
            return EffectiveVoiceAudioProfile(useMediaPlayback = true, enableEchoGate = true)
        }

        /**
         * 判断当前外放扬声器是否正处于出声状态（含硬件 AudioTrack 缓冲排空，加时间安全上界防异常 ROM 卡死）。
         */
        internal fun isSpeakerActivelyPlaying(
            isAgentSpeaking: Boolean,
            isFallbackNarrating: Boolean,
            hasJitterBuffered: Boolean,
            unplayedTrackFrames: Long,
            nowMs: Long,
            estimatedPlaybackEndAtMs: Long,
            safetyCapMs: Long = PLAYBACK_HEAD_SAFETY_CAP_MS
        ): Boolean {
            val trackLikelyPlaying = unplayedTrackFrames > 0L &&
                estimatedPlaybackEndAtMs > 0L &&
                nowMs <= estimatedPlaybackEndAtMs + safetyCapMs
            return isAgentSpeaking || isFallbackNarrating || hasJitterBuffered || trackLikelyPlaying
        }

        /**
         * 计算媒体外放回声门控拖尾的基准活跃时间戳：
         * - 扬声器正在出声时返回 `nowMs`；
         * - 若硬件 `playbackHeadPosition` 异常卡住、直到超过 `estimatedPlaybackEndAtMs + safetyCapMs` 才退出，
         *   说明已额外等待了完整安全窗（450ms > 280ms 余音窗），不再在此基础上二次叠加 280ms 静音长尾，
         *   避免吞掉用户开口音节。
         */
        internal fun resolveEchoGateLastActiveMs(
            speakerActiveNow: Boolean,
            unplayedTrackFrames: Long,
            nowMs: Long,
            estimatedPlaybackEndAtMs: Long,
            lastSpeakerActiveAtMs: Long,
            safetyCapMs: Long = PLAYBACK_HEAD_SAFETY_CAP_MS
        ): Long {
            if (speakerActiveNow) return nowMs
            val headStalledPastCap = unplayedTrackFrames > 0L &&
                estimatedPlaybackEndAtMs > 0L &&
                nowMs > estimatedPlaybackEndAtMs + safetyCapMs
            if (headStalledPastCap) {
                return minOf(lastSpeakerActiveAtMs, estimatedPlaybackEndAtMs)
            }
            return lastSpeakerActiveAtMs
        }

        /**
         * 媒体外放模式下的确定性回声门控：
         * 扬声器播报期间与播完后约 280ms 房间余音窗内静音上行帧；
         * 外放已静音或未启用门控时直接放行。
         */
        internal fun shouldGateMicForSpeakerEcho(
            enableEchoGate: Boolean,
            isSpeakerMuted: Boolean,
            speakerActiveNow: Boolean,
            nowMs: Long,
            lastSpeakerActiveAtMs: Long,
            tailHangoverMs: Long = ECHO_GATE_TAIL_MS
        ): Boolean {
            if (!enableEchoGate || isSpeakerMuted) return false
            if (speakerActiveNow) return true
            return lastSpeakerActiveAtMs > 0L && (nowMs - lastSpeakerActiveAtMs) in 0L until tailHangoverMs
        }

        /**
         * 判断音频设备类型是否为真正支持语音通话路由的外部耳机/听筒设备。
         * 刻意排除 TYPE_BLUETOOTH_A2DP / TYPE_USB_DEVICE / TYPE_BLE_SPEAKER / TYPE_BLE_BROADCAST，
         * 避免在 MODE_IN_COMMUNICATION 下因误判外设而关闭扬声器并回落到听筒。
         */
        internal fun isExternalCommunicationDeviceType(type: Int): Boolean = when (type) {
            AudioDeviceInfo.TYPE_WIRED_HEADSET,
            AudioDeviceInfo.TYPE_WIRED_HEADPHONES,
            AudioDeviceInfo.TYPE_USB_HEADSET,
            AudioDeviceInfo.TYPE_BLUETOOTH_SCO,
            AudioDeviceInfo.TYPE_HEARING_AID,
            AudioDeviceInfo.TYPE_BLE_HEADSET -> true
            else -> false
        }

        /**
         * 按「有线/USB 耳机 > 蓝牙通话耳机/助听器 > 机身扬声器」优先级选出通信输出设备类型。
         * 避免未显式指定通信设备时 Android 12+ / HyperOS 默认回落到低音量听筒。
         */
        internal fun selectPreferredCommunicationDeviceType(availableTypes: List<Int>): Int? {
            val wiredPriority = listOf(
                AudioDeviceInfo.TYPE_WIRED_HEADSET,
                AudioDeviceInfo.TYPE_WIRED_HEADPHONES,
                AudioDeviceInfo.TYPE_USB_HEADSET
            )
            wiredPriority.firstOrNull { it in availableTypes }?.let { return it }

            val wirelessVoicePriority = listOf(
                AudioDeviceInfo.TYPE_BLE_HEADSET,
                AudioDeviceInfo.TYPE_BLUETOOTH_SCO,
                AudioDeviceInfo.TYPE_HEARING_AID
            )
            wirelessVoicePriority.firstOrNull { it in availableTypes }?.let { return it }

            if (AudioDeviceInfo.TYPE_BUILTIN_SPEAKER in availableTypes) {
                return AudioDeviceInfo.TYPE_BUILTIN_SPEAKER
            }
            return null
        }

        internal fun selectPreferredCommunicationDevice(
            availableDevices: List<AudioDeviceInfo>
        ): AudioDeviceInfo? {
            val preferredType = selectPreferredCommunicationDeviceType(availableDevices.map { it.type })
                ?: return null
            return availableDevices.firstOrNull { it.type == preferredType }
        }

        internal fun shouldUseSpeakerphoneLegacy(outputDeviceTypes: List<Int>): Boolean {
            return outputDeviceTypes.none { isExternalCommunicationDeviceType(it) }
        }

        /**
         * 区分「息屏 / 锁屏揣兜」与「切到其他前台应用（如刷视频）」：
         * 锁屏或息屏时保持全双工语音通话不断流且不覆盖用户手动静音；
         * 切去其他前台应用时进入后台待机防窜音并释放通讯音频焦点。
         */
        internal fun formatIsoUtcMillis(epochMs: Long): String =
            java.time.Instant.ofEpochMilli(epochMs)
                .truncatedTo(java.time.temporal.ChronoUnit.SECONDS)
                .toString()

        internal fun parseIsoEpochMillis(raw: String): Long? {
            val trimmed = raw.trim()
            if (trimmed.isEmpty()) return null
            val parsed = com.antigravity.mobile.data.model.ConversationItem.parseIsoDate(trimmed)
            return if (parsed > 0L) parsed else null
        }

        internal const val UNLOCK_STANDBY_GRACE_MS = 1_200L

        internal fun shouldKeepFullDuplexOnBackground(
            isScreenOff: Boolean,
            isKeyguardLocked: Boolean,
            hasForegroundServiceSupport: Boolean = true
        ): Boolean = hasForegroundServiceSupport && (isScreenOff || isKeyguardLocked)

        /**
         * 息屏全双工通话后用户解锁并直接切入桌面/其他 App（未回到 MainActivity）：
         * 亮屏且已解锁超过短暂宽限仍未回到本应用前台时，自动转入后台静音待机防外放窜音。
         */
        internal fun shouldTransitionScreenOffToStandbyAfterUnlock(
            isInCall: Boolean,
            isScreenOffCall: Boolean,
            isAppBackgrounded: Boolean,
            isActivityForeground: Boolean,
            isScreenInteractive: Boolean,
            isKeyguardLocked: Boolean
        ): Boolean = isInCall &&
            isScreenOffCall &&
            !isAppBackgrounded &&
            !isActivityForeground &&
            isScreenInteractive &&
            !isKeyguardLocked

        /**
         * 用户在后台待机通知栏手动取消静音时，仅在屏幕实际熄灭或锁屏态下才标记为息屏通话。
         */
        internal fun shouldMarkScreenOffOnNotificationUnmute(
            isScreenOff: Boolean,
            isKeyguardLocked: Boolean
        ): Boolean = isScreenOff || isKeyguardLocked

        /**
         * 按当前有效音频路由选择实体音量键绑定流：媒体外放/有线媒体模式绑定 STREAM_MUSIC，
         * 通话/蓝牙 HFP 模式绑定 STREAM_VOICE_CALL。
         */
        internal fun resolveVolumeControlStream(useMediaPlayback: Boolean): Int =
            if (useMediaPlayback) AudioManager.STREAM_MUSIC else AudioManager.STREAM_VOICE_CALL

        fun resolvePlanModelInt(modelIdOrEnum: String?): Int {
            val raw = modelIdOrEnum?.trim().orEmpty()
            if (raw.isEmpty()) return 0
            raw.toIntOrNull()?.let { if (it > 0) return it }
            if (raw.startsWith("MODEL_PLACEHOLDER_M")) {
                val num = raw.removePrefix("MODEL_PLACEHOLDER_M").toIntOrNull()
                if (num != null && num > 0) return 1000 + num
            }
            return when (raw.lowercase()) {
                "gemini-4-carbon-high" -> 1420
                "gemini-4-carbon-medium" -> 1421
                "gemini-4-carbon-low" -> 1422
                "gemini-4-carbon" -> 1420
                "gemini-4-argon-high" -> 1417
                "gemini-4-argon-medium" -> 1418
                "gemini-4-argon-low" -> 1419
                "gemini-3.8-flash-high" -> 1318
                "gemini-3.8-flash-medium" -> 1319
                "gemini-3.8-flash-low" -> 1320
                "gemini-3.1-pro-high" -> 1037
                "gemini-3.1-pro-low" -> 1036
                "claude-opus-5-5-high" -> 1402
                "claude-opus-5-5-medium" -> 1401
                "claude-opus-5-5-low" -> 1400
                "claude-sonnet-5-5-high" -> 1405
                "claude-sonnet-5-5-medium" -> 1404
                "claude-sonnet-5-5-low" -> 1403
                "claude-opus-4-6-thinking" -> 1026
                "claude-sonnet-4-6" -> 1035
                else -> 0
            }
        }
    }

    private val client = com.antigravity.mobile.data.service.SharedOkHttpClient.newBuilder()
        .pingInterval(15, TimeUnit.SECONDS)
        .readTimeout(0, TimeUnit.MILLISECONDS)
        .addInterceptor(LanCleartextSecurityInterceptor())
        .build()

    private val scope = CoroutineScope(Dispatchers.Main + SupervisorJob())
    private val ioScope = CoroutineScope(Dispatchers.IO + SupervisorJob())

    private val _isInCall = MutableStateFlow(false)
    val isInCall: StateFlow<Boolean> = _isInCall.asStateFlow()

    /** 连接明确失败（endCall 会把状态复位为 IDLE，因此单独用事件通知 UI 弹出排查气泡或精准提示）。 */
    private val _failureEvents = MutableSharedFlow<VoiceFailureEvent>(extraBufferCapacity = 1)
    val failureEvents: SharedFlow<VoiceFailureEvent> = _failureEvents.asSharedFlow()

    private val _callState = MutableStateFlow(VoiceCallState.IDLE)
    val callState: StateFlow<VoiceCallState> = _callState.asStateFlow()

    private val _durationSeconds = MutableStateFlow(0)
    val durationSeconds: StateFlow<Int> = _durationSeconds.asStateFlow()

    private val _isMicMuted = MutableStateFlow(false)
    val isMicMuted: StateFlow<Boolean> = _isMicMuted.asStateFlow()

    private val _isSpeakerMuted = MutableStateFlow(false)
    val isSpeakerMuted: StateFlow<Boolean> = _isSpeakerMuted.asStateFlow()

    private val _playbackSpeed = MutableStateFlow(1.0)
    val playbackSpeed: StateFlow<Double> = _playbackSpeed.asStateFlow()

    private val _isAgentSpeaking = MutableStateFlow(false)
    val isAgentSpeaking: StateFlow<Boolean> = _isAgentSpeaking.asStateFlow()

    private val _isMediaEchoGateActive = MutableStateFlow(false)
    val isMediaEchoGateActive: StateFlow<Boolean> = _isMediaEchoGateActive.asStateFlow()

    private val _preferredVolumeControlStream = MutableStateFlow(AudioManager.STREAM_VOICE_CALL)
    val preferredVolumeControlStream: StateFlow<Int> = _preferredVolumeControlStream.asStateFlow()

    private val _soundLevels = MutableStateFlow(List(18) { 0.12f })
    val soundLevels: StateFlow<List<Float>> = _soundLevels.asStateFlow()

    private val _liveTranscriptText = MutableStateFlow("")
    val liveTranscriptText: StateFlow<String> = _liveTranscriptText.asStateFlow()

    private val _liveTranscriptRole = MutableStateFlow(VoiceTranscriptRole.USER)
    val liveTranscriptRole: StateFlow<VoiceTranscriptRole> = _liveTranscriptRole.asStateFlow()

    private val _liveSessionLines = MutableStateFlow<List<com.antigravity.mobile.data.model.VoiceChatLineItem>>(emptyList())
    val liveSessionLines: StateFlow<List<com.antigravity.mobile.data.model.VoiceChatLineItem>> = _liveSessionLines.asStateFlow()

    private val _activeCallCascadeId = MutableStateFlow("")
    val activeCallCascadeId: StateFlow<String> = _activeCallCascadeId.asStateFlow()

    private val _lastEndedCascadeId = MutableStateFlow("")
    val lastEndedCascadeId: StateFlow<String> = _lastEndedCascadeId.asStateFlow()

    private val _lastEndedVoiceChat = MutableStateFlow<com.antigravity.mobile.data.model.VoiceChatItem?>(null)
    val lastEndedVoiceChat: StateFlow<com.antigravity.mobile.data.model.VoiceChatItem?> = _lastEndedVoiceChat.asStateFlow()

    private val liveLinesLock = Any()
    private var callStartedAtMs: Long = 0L
    private var lastTranscriptLineAtMs: Long = 0L
    private var lastEndedClearJob: Job? = null

    var onCascadeBound: ((String) -> Unit)? = null

    @Volatile
    private var webSocket: WebSocket? = null
    @Volatile
    private var callGeneration: Long = 0L
    @Volatile
    private var isSocketReady = false
    @Volatile
    private var isIntentionallyClosed = false
    private var activeCascadeId = ""

    private class ManagedAudioRecord(
        val record: AudioRecord,
        val echoCanceler: AcousticEchoCanceler?,
        val noiseSuppressor: NoiseSuppressor?
    ) {
        var reading: Boolean = false
        var releasePending: Boolean = false
        var released: Boolean = false
    }

    private class ManagedAudioTrack(
        val track: AudioTrack,
        val profile: TrackAudioProfile
    ) {
        var writing: Boolean = false
        var flushPending: Boolean = false
        var releasePending: Boolean = false
        var released: Boolean = false
    }

    private data class TrackWriteResult(
        val outcome: Int,
        val writtenBytes: Int
    )

    private var managedAudioRecord: ManagedAudioRecord? = null
    private var audioRecord: AudioRecord? = null
    private var managedAudioTrack: ManagedAudioTrack? = null
    @Volatile
    private var audioTrack: AudioTrack? = null
    private val playbackFlushGeneration = AtomicLong(0L)
    @Volatile
    private var playbackQueue = VoicePlaybackQueue(
        flushGenerationCounter = playbackFlushGeneration,
        minJitterBytes = MIN_JITTER_BYTES,
        jitterTimeoutMs = JITTER_TIMEOUT_MS,
        maxQueuedBytes = MAX_PLAYBACK_QUEUE_BYTES,
        idleRebufferMs = PLAYBACK_IDLE_REBUFFER_MS
    )
    private var echoCanceler: AcousticEchoCanceler? = null
    private var noiseSuppressor: NoiseSuppressor? = null
    @Volatile
    private var audioPipelineActive = false
    @Volatile
    private var hasAudioFocus = false
    @Volatile
    private var hasDuckAudioFocus = false
    @Volatile
    private var isAppBackgrounded = false
    @Volatile
    private var isScreenOffCall = false
    @Volatile
    private var isActivityForeground = true
    @Volatile
    private var audioMode = VoiceAudioMode.FOREGROUND_CALL
    @Volatile
    private var activeAudioProfile = EffectiveVoiceAudioProfile(useMediaPlayback = false, enableEchoGate = false)
    @Volatile
    private var autoMutedForBackground = false
    @Volatile
    private var preBackgroundMicMuted = false
    @Volatile
    private var audioTrackProfile = TrackAudioProfile.VOICE_CALL
    @Volatile
    private var audioRecordUsesMediaProfile = false
    @Volatile
    private var trackWrittenFrames: Long = 0L
    @Volatile
    private var estimatedPlaybackEndAtMs: Long = 0L
    @Volatile
    private var lastSpeakerActiveAtMs: Long = 0L
    @Volatile
    private var manualBargeInUntilMs: Long = 0L
    private var audioFocusRequest: AudioFocusRequest? = null
    private var duckAudioFocusRequest: AudioFocusRequest? = null
    private var duckReleaseJob: Job? = null
    private var unlockStandbyCheckJob: Job? = null
    private val screenUnlockReceiverLock = Any()
    private var screenUnlockReceiver: BroadcastReceiver? = null
    private var fallbackNarrationPlayer: NarrationAudioPlayer? = null
    private var audioDeviceCallback: AudioDeviceCallback? = null
    private val mainHandler = Handler(Looper.getMainLooper())
    // Lock hierarchy (strictly acyclic): audioTrackLock -> playbackQueue.lock (leaf).
    // audioTrackLock is a short state lock NEVER held across blocking AudioTrack.write() calls;
    // all AudioTrack writes are serialized on the dedicated VoiceCallPlayback worker thread.
    private val audioTrackLock = Any()
    private val audioRecordLock = Any()

    private val voiceAudioAttributes: AudioAttributes by lazy {
        AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_VOICE_COMMUNICATION)
            .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
            .build()
    }

    private val mediaAudioAttributes: AudioAttributes by lazy {
        AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_MEDIA)
            .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
            .build()
    }

    private val assistantAudioAttributes: AudioAttributes by lazy {
        AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_ASSISTANT)
            .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
            .build()
    }

    private val audioFocusChangeListener = AudioManager.OnAudioFocusChangeListener { focusChange ->
        when (focusChange) {
            AudioManager.AUDIOFOCUS_GAIN -> {
                hasAudioFocus = true
                if (audioPipelineActive && _isInCall.value && !isAppBackgrounded) {
                    ioScope.launch { restoreActiveAudioState() }
                }
            }
            AudioManager.AUDIOFOCUS_LOSS_TRANSIENT_CAN_DUCK -> {
                synchronized(audioTrackLock) {
                    val m = managedAudioTrack
                    if (m != null && !m.releasePending && !m.released) {
                        try {
                            m.track.setVolume(if (_isSpeakerMuted.value) 0f else 0.25f)
                        } catch (_: Exception) {}
                    }
                }
            }
            AudioManager.AUDIOFOCUS_LOSS,
            AudioManager.AUDIOFOCUS_LOSS_TRANSIENT -> {
                hasAudioFocus = false
            }
        }
    }

    private var micCaptureJob: Job? = null
    private var durationJob: Job? = null
    private var transcriptClearJob: Job? = null
    private val agentSpeakingDecayJobRef = AtomicReference<Job?>(null)

    @SuppressLint("MissingPermission")
    fun startCall(
        cascadeId: String,
        modelIdOrEnum: String?,
        baseUrl: String?,
        deviceToken: String?
    ): Boolean {
        if (_isInCall.value) {
            endCall()
        }
        if (baseUrl.isNullOrBlank()) {
            _callState.value = VoiceCallState.FAILED
            return false
        }

        val gen = synchronized(liveLinesLock) {
            val nextGen = ++callGeneration
            isIntentionallyClosed = false
            lastTranscriptLineAtMs = 0L
            _liveSessionLines.value = emptyList()
            _liveTranscriptText.value = ""
            nextGen
        }
        isSocketReady = false
        activeCascadeId = cascadeId
        _activeCallCascadeId.value = cascadeId
        callStartedAtMs = System.currentTimeMillis()
        lastEndedClearJob?.cancel()
        lastEndedClearJob = null
        _lastEndedCascadeId.value = ""
        _lastEndedVoiceChat.value = null
        _isInCall.value = true
        _callState.value = VoiceCallState.CONNECTING
        _durationSeconds.value = 0
        _isMicMuted.value = false
        _isSpeakerMuted.value = false
        _isAgentSpeaking.value = false
        _soundLevels.value = List(18) { 0.12f }
        isAppBackgrounded = false
        isScreenOffCall = false
        isActivityForeground = true
        audioMode = VoiceAudioMode.FOREGROUND_CALL
        activeAudioProfile = EffectiveVoiceAudioProfile(useMediaPlayback = false, enableEchoGate = false)
        _isMediaEchoGateActive.value = false
        _preferredVolumeControlStream.value = AudioManager.STREAM_VOICE_CALL
        trackWrittenFrames = 0L
        estimatedPlaybackEndAtMs = 0L
        lastSpeakerActiveAtMs = 0L
        manualBargeInUntilMs = 0L
        autoMutedForBackground = false
        preBackgroundMicMuted = false
        duckReleaseJob?.cancel()
        duckReleaseJob = null
        unlockStandbyCheckJob?.cancel()
        unlockStandbyCheckJob = null
        unregisterScreenUnlockReceiver()
        agentSpeakingDecayJobRef.getAndSet(null)?.cancel()
        fallbackNarrationPlayer?.stop()

        if (!setupAudioPipeline()) {
            _callState.value = VoiceCallState.FAILED
            _failureEvents.tryEmit(VoiceFailureEvent())
            endCall()
            return false
        }

        syncForegroundServiceNotification()
        connectWebSocket(baseUrl, cascadeId, modelIdOrEnum, deviceToken, callGen = gen)
        startDurationTimer()
        return true
    }

    fun endCall() {
        if (!_isInCall.value &&
            _callState.value == VoiceCallState.IDLE &&
            !audioPipelineActive &&
            webSocket == null &&
            audioRecord == null &&
            managedAudioRecord == null &&
            audioTrack == null &&
            managedAudioTrack == null &&
            echoCanceler == null &&
            noiseSuppressor == null &&
            durationJob == null &&
            transcriptClearJob == null &&
            agentSpeakingDecayJobRef.get() == null &&
            !playbackQueue.hasPendingAudio() &&
            micCaptureJob == null
        ) {
            return
        }
        val endedLines = synchronized(liveLinesLock) {
            callGeneration++
            isIntentionallyClosed = true
            val snapshot = _liveSessionLines.value
            _liveSessionLines.value = emptyList()
            _liveTranscriptText.value = ""
            lastTranscriptLineAtMs = 0L
            snapshot
        }
        isSocketReady = false

        durationJob?.cancel()
        durationJob = null
        transcriptClearJob?.cancel()
        transcriptClearJob = null
        agentSpeakingDecayJobRef.getAndSet(null)?.cancel()
        duckReleaseJob?.cancel()
        duckReleaseJob = null
        unlockStandbyCheckJob?.cancel()
        unlockStandbyCheckJob = null
        unregisterScreenUnlockReceiver()
        micCaptureJob?.cancel()
        micCaptureJob = null
        fallbackNarrationPlayer?.stop()
        isAppBackgrounded = false
        isScreenOffCall = false
        audioMode = VoiceAudioMode.FOREGROUND_CALL
        activeAudioProfile = EffectiveVoiceAudioProfile(useMediaPlayback = false, enableEchoGate = false)
        _isMediaEchoGateActive.value = false
        _preferredVolumeControlStream.value = AudioManager.STREAM_VOICE_CALL
        trackWrittenFrames = 0L
        estimatedPlaybackEndAtMs = 0L
        lastSpeakerActiveAtMs = 0L
        manualBargeInUntilMs = 0L
        autoMutedForBackground = false
        preBackgroundMicMuted = false

        try {
            webSocket?.close(1000, "User hang up")
        } catch (_: Exception) {}
        webSocket = null

        val wasInCall = _isInCall.value
        val endedCascadeId = activeCascadeId
        val endedStartMs = callStartedAtMs
        val endedDurSec = _durationSeconds.value.coerceAtLeast(1)

        teardownAudioPipeline()
        VoiceCallForegroundService.stop(context)

        _isInCall.value = false
        _isAgentSpeaking.value = false
        _soundLevels.value = List(18) { 0.12f }

        if (wasInCall && endedCascadeId.isNotBlank() && endedLines.isNotEmpty()) {
            val startedIso = if (endedStartMs > 0L) formatIsoUtc(endedStartMs) else null
            val stoppedIso = formatIsoUtc(System.currentTimeMillis())
            _lastEndedCascadeId.value = endedCascadeId
            _lastEndedVoiceChat.value = com.antigravity.mobile.data.model.VoiceChatItem(
                startedAt = startedIso,
                stoppedAt = stoppedIso,
                durationSec = endedDurSec,
                summaryPending = true,
                lines = endedLines
            )
            lastEndedClearJob?.cancel()
            lastEndedClearJob = scope.launch {
                delay(25_000L)
                _lastEndedCascadeId.value = ""
                _lastEndedVoiceChat.value = null
            }
        }

        _callState.value = VoiceCallState.IDLE
        activeCascadeId = ""
        _activeCallCascadeId.value = ""
    }

    /** Releases owned coroutines and active call resources for non-singleton instances. */
    fun release() {
        endCall()
        fallbackNarrationPlayer?.dispose()
        fallbackNarrationPlayer = null
        onCascadeBound = null
        scope.cancel()
        ioScope.cancel()
        // Never shut down `client.dispatcher` or evict `client.connectionPool` here:
        // `client` is derived from SharedOkHttpClient and shares its process-wide pool & executor.
    }

    fun toggleMicMute() {
        val nextMuted = !_isMicMuted.value
        _isMicMuted.value = nextMuted
        autoMutedForBackground = false
        if (isAppBackgrounded && audioPipelineActive && _isInCall.value) {
            if (nextMuted) {
                ioScope.launch {
                    synchronized(audioRecordLock) { releaseAudioRecordLocked() }
                }
            } else {
                // User explicitly unmuted from notification controls while in background standby:
                // promote back into active full-duplex audio so mic capture & speaker routing work immediately.
                val powerManager = context.getSystemService(Context.POWER_SERVICE) as? PowerManager
                val keyguardManager = context.getSystemService(Context.KEYGUARD_SERVICE) as? KeyguardManager
                val screenOffOrLocked = shouldMarkScreenOffOnNotificationUnmute(
                    isScreenOff = powerManager != null && !powerManager.isInteractive,
                    isKeyguardLocked = keyguardManager?.isKeyguardLocked == true
                )
                isAppBackgrounded = false
                isScreenOffCall = screenOffOrLocked
                if (screenOffOrLocked) {
                    registerScreenUnlockReceiverIfNeeded()
                } else {
                    unlockStandbyCheckJob?.cancel()
                    unlockStandbyCheckJob = null
                    unregisterScreenUnlockReceiver()
                }
                duckReleaseJob?.cancel()
                duckReleaseJob = null
                ioScope.launch {
                    restoreActiveAudioState()
                }
            }
        }
        syncForegroundServiceNotification()
    }

    fun toggleSpeakerMute() {
        val next = !_isSpeakerMuted.value
        _isSpeakerMuted.value = next
        synchronized(audioTrackLock) {
            val m = managedAudioTrack
            if (m != null && !m.releasePending && !m.released) {
                try {
                    m.track.setVolume(if (next) 0f else 1f)
                } catch (_: Exception) {}
            }
        }
        if (next) {
            fallbackNarrationPlayer?.stop()
        }
    }

    /**
     * 媒体外放模式下用户轻点波形主动打断 AI 播报：
     * 立即清空本地播放队列与抖动缓冲，并在短窗内忽略该轮残余尾帧，
     * 约 80ms 硬件消声后立刻开放麦克风供用户接话触发服务端打断。
     */
    fun interruptAgentPlayback() {
        if (!_isInCall.value || !audioPipelineActive) return
        val nowMs = SystemClock.elapsedRealtime()
        manualBargeInUntilMs = nowMs + MANUAL_BARGE_IN_DROP_MS
        lastSpeakerActiveAtMs = (nowMs - (ECHO_GATE_TAIL_MS - MANUAL_BARGE_IN_SETTLE_MS)).coerceAtLeast(1L)
        fallbackNarrationPlayer?.stop()
        clearPlaybackQueue(fromServerInterrupt = false)
        syncForegroundServiceNotification()
    }

    /**
     * 用户在设置中切换「外放音频模式」后通知运行中的通话实时平滑切换音频链路。
     */
    fun onSpeakerAudioModeChanged() {
        if (!_isInCall.value || !audioPipelineActive || isAppBackgrounded) return
        ioScope.launch {
            restoreActiveAudioState()
        }
    }

    fun isBackgroundStandbyActive(): Boolean = isAppBackgrounded && _isInCall.value

    fun isScreenOffActiveCall(): Boolean = isScreenOffCall && !isAppBackgrounded && _isInCall.value

    /**
     * Activity 进入 onStop 时调用：
     * - 息屏/锁屏（isScreenOff=true，且已由调用方确认具备前台服务保活能力）且当前并非已处于后台待机：
     *   保持全双工通话不断流，严格尊重用户手动静音状态，不销毁 AudioRecord/AudioTrack，
     *   通过前台服务 + PARTIAL_WAKE_LOCK 兜底保活，并监听解锁广播防止解锁后直切其他 App 窜音；
     * - 切入其他前台 App（isScreenOff=false，如抖音/YouTube）或当前变体无 FGS 保活能力：
     *   1. 自动静音麦克风（记住用户原静音态），物理停采 AudioRecord 彻底防外放窜音与无 FGS 静默黑洞；
     *   2. 释放通讯音频焦点并切回 MODE_NORMAL，让视频/蓝牙 A2DP 恢复完整音质；
     *   3. 在 direct 变体下通过前台服务保持 /voice/ws 长连，待 AI 汇报时再短时压低混音播报。
     */
    fun onAppBackgrounded(isScreenOff: Boolean = false) {
        isActivityForeground = false
        if (!_isInCall.value || !audioPipelineActive) return
        if (isScreenOff) {
            if (isAppBackgrounded) {
                // Already switched to another app and muted in standby; stay in standby after screen turns off.
                return
            }
            isScreenOffCall = true
            registerScreenUnlockReceiverIfNeeded()
            syncForegroundServiceNotification()
            return
        }
        enterStandbyFromBackground()
    }

    /**
     * 当系统超时或外部原因强制终止语音前台服务时调用：若当前仍处于息屏全双工且未回到前台，
     * 立即切入后台静音待机释放 AudioRecord，避免失去 FGS 后陷入无声采集僵尸态。
     */
    fun onForegroundServiceStopped() {
        if (!_isInCall.value || !audioPipelineActive) return
        if (isScreenOffCall && !isAppBackgrounded && !isActivityForeground) {
            enterStandbyFromBackground()
        }
    }

    private fun enterStandbyFromBackground() {
        if (isAppBackgrounded) return
        unlockStandbyCheckJob?.cancel()
        unlockStandbyCheckJob = null
        unregisterScreenUnlockReceiver()
        isScreenOffCall = false
        isAppBackgrounded = true
        preBackgroundMicMuted = _isMicMuted.value
        if (!_isMicMuted.value) {
            autoMutedForBackground = true
            _isMicMuted.value = true
        } else {
            autoMutedForBackground = false
        }
        ioScope.launch {
            enterBackgroundStandbyAudio()
        }
        syncForegroundServiceNotification()
    }

    private fun registerScreenUnlockReceiverIfNeeded() {
        synchronized(screenUnlockReceiverLock) {
            if (screenUnlockReceiver != null) return
            val receiver = object : BroadcastReceiver() {
                override fun onReceive(ctx: Context?, intent: Intent?) {
                    val action = intent?.action ?: return
                    if (!_isInCall.value || !isScreenOffCall || isAppBackgrounded || isActivityForeground) return
                    if (action == Intent.ACTION_SCREEN_ON) {
                        val km = context.getSystemService(Context.KEYGUARD_SERVICE) as? KeyguardManager
                        if (km?.isKeyguardLocked == true) {
                            // User merely lit the lock screen to glance at notifications; stay in screen-off call.
                            return
                        }
                    }
                    if (action == Intent.ACTION_USER_PRESENT || action == Intent.ACTION_SCREEN_ON) {
                        scheduleUnlockStandbyCheck()
                    }
                }
            }
            val filter = IntentFilter().apply {
                addAction(Intent.ACTION_USER_PRESENT)
                addAction(Intent.ACTION_SCREEN_ON)
            }
            try {
                // Per Android 14+ official guidance, receivers listening exclusively to protected
                // system broadcasts (ACTION_USER_PRESENT / ACTION_SCREEN_ON) omit export flags.
                context.applicationContext.registerReceiver(receiver, filter)
                screenUnlockReceiver = receiver
            } catch (e: Exception) {
                Log.w("VoiceCallManager", "Failed to register screen unlock receiver: ${e.message}")
            }
        }
    }

    private fun unregisterScreenUnlockReceiver() {
        val receiver = synchronized(screenUnlockReceiverLock) {
            val current = screenUnlockReceiver
            screenUnlockReceiver = null
            current
        } ?: return
        try {
            context.applicationContext.unregisterReceiver(receiver)
        } catch (_: Exception) {}
    }

    private fun scheduleUnlockStandbyCheck() {
        val gen = callGeneration
        unlockStandbyCheckJob?.cancel()
        unlockStandbyCheckJob = scope.launch {
            delay(UNLOCK_STANDBY_GRACE_MS)
            if (gen != callGeneration) return@launch
            val pm = context.getSystemService(Context.POWER_SERVICE) as? PowerManager
            val km = context.getSystemService(Context.KEYGUARD_SERVICE) as? KeyguardManager
            val shouldStandby = shouldTransitionScreenOffToStandbyAfterUnlock(
                isInCall = _isInCall.value && audioPipelineActive,
                isScreenOffCall = isScreenOffCall,
                isAppBackgrounded = isAppBackgrounded,
                isActivityForeground = isActivityForeground,
                isScreenInteractive = pm == null || pm.isInteractive,
                isKeyguardLocked = km?.isKeyguardLocked == true
            )
            if (shouldStandby) {
                enterStandbyFromBackground()
            }
        }
    }

    /**
     * 应用从后台/其他媒体 App（如抖音、YouTube）或锁屏亮屏切回前台时调用：
     * - 从其他 App 切回：恢复退后台前麦克风状态、重新申请语音焦点与首选路由；
     * - 从息屏通话亮屏回到前台：仅清除息屏标记并做轻量健康校验，不打断正在进行的通话音频。
     */
    fun onAppForegrounded() {
        isActivityForeground = true
        unlockStandbyCheckJob?.cancel()
        unlockStandbyCheckJob = null
        unregisterScreenUnlockReceiver()
        if (!_isInCall.value || !audioPipelineActive) return
        val wasBg = isAppBackgrounded
        isAppBackgrounded = false
        isScreenOffCall = false
        if (wasBg && autoMutedForBackground) {
            _isMicMuted.value = preBackgroundMicMuted
            autoMutedForBackground = false
        }
        duckReleaseJob?.cancel()
        duckReleaseJob = null
        if (wasBg) {
            ioScope.launch {
                restoreActiveAudioState()
            }
        } else {
            // Returning from screen-off active call or transient pause: keep live track/record intact
            // unless the OS reclaimed audio focus, audio device routing changed, or hardware capture/playback stopped.
            ioScope.launch {
                val audioManager = context.getSystemService(Context.AUDIO_SERVICE) as? AudioManager
                val desiredProfile = resolveCurrentAudioProfile(audioManager)
                val desiredTrackProfile = if (desiredProfile.useMediaPlayback) {
                    TrackAudioProfile.MEDIA_SPEAKER
                } else {
                    TrackAudioProfile.VOICE_CALL
                }
                val trackHealthy = synchronized(audioTrackLock) {
                    val m = managedAudioTrack
                    m != null && !m.releasePending && !m.released &&
                        m.track.state == AudioTrack.STATE_INITIALIZED &&
                        m.profile == desiredTrackProfile
                }
                val recordHealthy = synchronized(audioRecordLock) {
                    val r = audioRecord
                    r != null &&
                        r.state == AudioRecord.STATE_INITIALIZED &&
                        r.recordingState == AudioRecord.RECORDSTATE_RECORDING &&
                        audioRecordUsesMediaProfile == desiredProfile.useMediaPlayback
                }
                if (!hasAudioFocus || desiredProfile != activeAudioProfile || !trackHealthy || !recordHealthy) {
                    restoreActiveAudioState()
                }
            }
        }
        syncForegroundServiceNotification()
    }

    /** Alias preserved for legacy callers (e.g. ChatScreen lifecycle observer). */
    fun onForegroundResumed() {
        onAppForegrounded()
    }

    private fun syncForegroundServiceNotification() {
        if (!_isInCall.value) return
        VoiceCallForegroundService.startOrUpdate(
            context = context,
            cascadeId = activeCascadeId,
            isMicMuted = _isMicMuted.value,
            isBackgroundStandby = isAppBackgrounded,
            isAgentSpeaking = _isAgentSpeaking.value,
            isScreenOffActive = isScreenOffCall && !isAppBackgrounded
        )
    }

    fun cyclePlaybackSpeed() {
        val idx = SUPPORTED_SPEEDS.indexOf(_playbackSpeed.value)
        val next = if (idx >= 0) SUPPORTED_SPEEDS[(idx + 1) % SUPPORTED_SPEEDS.size] else 1.0
        _playbackSpeed.value = next
        sendSettingsUpdate(planModel = null, playbackSpeed = next)
    }

    fun updatePlanModel(modelIdOrEnum: String?) {
        if (!_isInCall.value) return
        val modelInt = resolvePlanModelInt(modelIdOrEnum)
        if (modelInt > 0) {
            sendSettingsUpdate(planModel = modelInt, playbackSpeed = null)
        }
    }

    private fun resolveCurrentAudioProfile(audioManager: AudioManager?): EffectiveVoiceAudioProfile {
        val preferredMode = VoiceSpeakerAudioMode.fromPref(prefs.voiceSpeakerAudioMode)
        val outputTypes = try {
            audioManager?.getDevices(AudioManager.GET_DEVICES_OUTPUTS)?.map { it.type }.orEmpty()
        } catch (_: Exception) {
            emptyList()
        }
        return resolveEffectiveAudioProfile(preferredMode, outputTypes)
    }

    private fun requestVoiceAudioFocus(audioManager: AudioManager, useMediaAttributes: Boolean = false) {
        try {
            audioFocusRequest?.let { existing ->
                try {
                    audioManager.abandonAudioFocusRequest(existing)
                } catch (_: Exception) {}
            }
            val attrs = if (useMediaAttributes) mediaAudioAttributes else voiceAudioAttributes
            val request = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN_TRANSIENT)
                .setAudioAttributes(attrs)
                .setAcceptsDelayedFocusGain(false)
                .setWillPauseWhenDucked(false)
                .setOnAudioFocusChangeListener(audioFocusChangeListener, mainHandler)
                .build()
            val result = audioManager.requestAudioFocus(request)
            audioFocusRequest = request
            hasAudioFocus = (result == AudioManager.AUDIOFOCUS_REQUEST_GRANTED)
        } catch (e: Exception) {
            Log.w("VoiceCallManager", "AudioFocus request failed: ${e.message}")
        }
    }

    private fun abandonVoiceAudioFocus(audioManager: AudioManager) {
        val req = audioFocusRequest ?: return
        audioFocusRequest = null
        hasAudioFocus = false
        try {
            audioManager.abandonAudioFocusRequest(req)
        } catch (_: Exception) {}
    }

    private fun requestDuckAudioFocus(audioManager: AudioManager) {
        if (hasDuckAudioFocus && duckAudioFocusRequest != null) return
        try {
            duckAudioFocusRequest?.let { existing ->
                try {
                    audioManager.abandonAudioFocusRequest(existing)
                } catch (_: Exception) {}
            }
            val req = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN_TRANSIENT_MAY_DUCK)
                .setAudioAttributes(assistantAudioAttributes)
                .setAcceptsDelayedFocusGain(false)
                .setWillPauseWhenDucked(false)
                .build()
            val result = audioManager.requestAudioFocus(req)
            duckAudioFocusRequest = req
            hasDuckAudioFocus = (result == AudioManager.AUDIOFOCUS_REQUEST_GRANTED)
        } catch (e: Exception) {
            Log.w("VoiceCallManager", "Duck AudioFocus request failed: ${e.message}")
        }
    }

    private fun abandonDuckAudioFocus(audioManager: AudioManager) {
        val req = duckAudioFocusRequest ?: return
        duckAudioFocusRequest = null
        hasDuckAudioFocus = false
        try {
            audioManager.abandonAudioFocusRequest(req)
        } catch (_: Exception) {}
    }

    private fun enterBackgroundStandbyAudio() {
        if (!audioPipelineActive || !_isInCall.value || !isAppBackgrounded) return
        audioMode = VoiceAudioMode.BACKGROUND_STANDBY
        synchronized(audioRecordLock) {
            releaseAudioRecordLocked()
        }
        val detachedTrack = synchronized(audioTrackLock) {
            detachAudioTrackLocked()
        }
        if (detachedTrack != null) {
            releaseManagedAudioTrackResources(detachedTrack)
        }
        val audioManager = context.getSystemService(Context.AUDIO_SERVICE) as? AudioManager ?: return
        try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                audioManager.clearCommunicationDevice()
            } else {
                @Suppress("DEPRECATION")
                audioManager.isSpeakerphoneOn = false
            }
        } catch (_: Exception) {}
        try {
            audioManager.mode = AudioManager.MODE_NORMAL
        } catch (_: Exception) {}
        abandonVoiceAudioFocus(audioManager)
        abandonDuckAudioFocus(audioManager)
    }

    private fun scheduleDuckRelease(callGen: Long) {
        duckReleaseJob?.cancel()
        duckReleaseJob = ioScope.launch {
            delay(1_500L)
            if (callGen != callGeneration || !audioPipelineActive || !_isInCall.value || !isAppBackgrounded) return@launch
            if (fallbackNarrationPlayer?.isPlaying?.value == true) return@launch
            audioMode = VoiceAudioMode.BACKGROUND_STANDBY
            val detachedDuckTrack = synchronized(audioTrackLock) {
                if (audioTrackProfile == TrackAudioProfile.ASSISTANT_DUCK) {
                    detachAudioTrackLocked()
                } else {
                    null
                }
            }
            if (detachedDuckTrack != null) {
                releaseManagedAudioTrackResources(detachedDuckTrack)
            }
            val am = context.getSystemService(Context.AUDIO_SERVICE) as? AudioManager
            if (am != null) {
                abandonDuckAudioFocus(am)
            }
            syncForegroundServiceNotification()
        }
    }

    private fun applyPreferredAudioRoute(audioManager: AudioManager, track: AudioTrack?) {
        try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                val available = audioManager.availableCommunicationDevices
                val target = selectPreferredCommunicationDevice(available)
                if (target != null) {
                    val ok = audioManager.setCommunicationDevice(target)
                    if (!ok) {
                        Log.w("VoiceCallManager", "setCommunicationDevice(type=${target.type}) returned false")
                    }
                    track?.preferredDevice = if (target.type == AudioDeviceInfo.TYPE_BUILTIN_SPEAKER) {
                        target
                    } else {
                        null
                    }
                    return
                }
            }
            val outputs = audioManager.getDevices(AudioManager.GET_DEVICES_OUTPUTS)
            val useSpeaker = shouldUseSpeakerphoneLegacy(outputs.map { it.type })
            @Suppress("DEPRECATION")
            audioManager.isSpeakerphoneOn = useSpeaker
            track?.preferredDevice = if (useSpeaker) {
                outputs.firstOrNull { it.type == AudioDeviceInfo.TYPE_BUILTIN_SPEAKER }
            } else {
                null
            }
        } catch (e: Exception) {
            Log.w("VoiceCallManager", "Failed to apply preferred audio route: ${e.message}")
        }
    }

    private fun applyActiveAudioRouting(
        audioManager: AudioManager,
        profile: EffectiveVoiceAudioProfile,
        track: AudioTrack?
    ) {
        if (profile.useMediaPlayback) {
            try {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                    audioManager.clearCommunicationDevice()
                } else {
                    @Suppress("DEPRECATION")
                    audioManager.isSpeakerphoneOn = false
                }
            } catch (_: Exception) {}
            try {
                audioManager.mode = AudioManager.MODE_NORMAL
            } catch (e: Exception) {
                Log.w("VoiceCallManager", "Failed to switch to MODE_NORMAL for media playback: ${e.message}")
            }
            try {
                track?.preferredDevice = null
            } catch (_: Exception) {}
        } else {
            try {
                audioManager.mode = AudioManager.MODE_IN_COMMUNICATION
            } catch (e: Exception) {
                Log.w("VoiceCallManager", "Failed to restore MODE_IN_COMMUNICATION: ${e.message}")
            }
            applyPreferredAudioRoute(audioManager, track)
        }
    }

    private fun registerAudioDeviceObserver(audioManager: AudioManager) {
        audioDeviceCallback?.let { prev ->
            try {
                audioManager.unregisterAudioDeviceCallback(prev)
            } catch (_: Exception) {}
        }
        val callback = object : AudioDeviceCallback() {
            override fun onAudioDevicesAdded(addedDevices: Array<out AudioDeviceInfo>) {
                if (!audioPipelineActive || !_isInCall.value || !hasAudioFocus || isAppBackgrounded) return
                if (addedDevices.any { it.isSink }) {
                    val desired = resolveCurrentAudioProfile(audioManager)
                    if (desired != activeAudioProfile) {
                        ioScope.launch { restoreActiveAudioState() }
                    } else if (!activeAudioProfile.useMediaPlayback) {
                        ioScope.launch {
                            if (!audioPipelineActive || !_isInCall.value || !hasAudioFocus || isAppBackgrounded || activeAudioProfile.useMediaPlayback) {
                                return@launch
                            }
                            synchronized(audioTrackLock) {
                                val activeTrack = managedAudioTrack?.takeIf { !it.releasePending && !it.released }?.track
                                applyPreferredAudioRoute(audioManager, activeTrack)
                            }
                        }
                    }
                }
            }

            override fun onAudioDevicesRemoved(removedDevices: Array<out AudioDeviceInfo>) {
                if (!audioPipelineActive || !_isInCall.value || !hasAudioFocus || isAppBackgrounded) return
                if (removedDevices.any { it.isSink }) {
                    val desired = resolveCurrentAudioProfile(audioManager)
                    if (desired != activeAudioProfile) {
                        ioScope.launch { restoreActiveAudioState() }
                    } else if (!activeAudioProfile.useMediaPlayback) {
                        ioScope.launch {
                            if (!audioPipelineActive || !_isInCall.value || !hasAudioFocus || isAppBackgrounded || activeAudioProfile.useMediaPlayback) {
                                return@launch
                            }
                            synchronized(audioTrackLock) {
                                val activeTrack = managedAudioTrack?.takeIf { !it.releasePending && !it.released }?.track
                                applyPreferredAudioRoute(audioManager, activeTrack)
                            }
                        }
                    }
                }
            }
        }
        audioDeviceCallback = callback
        try {
            audioManager.registerAudioDeviceCallback(callback, mainHandler)
        } catch (e: Exception) {
            Log.w("VoiceCallManager", "Failed to register AudioDeviceCallback: ${e.message}")
        }
    }

    @SuppressLint("MissingPermission")
    private fun createAndStartAudioRecordLocked(useMediaProfile: Boolean = activeAudioProfile.useMediaPlayback): AudioRecord? {
        releaseAudioRecordLocked()
        val minInBuf = AudioRecord.getMinBufferSize(
            MIC_SAMPLE_RATE,
            AudioFormat.CHANNEL_IN_MONO,
            AudioFormat.ENCODING_PCM_16BIT
        ).coerceAtLeast(CHUNK_BYTES * 4)

        val candidateSources = if (useMediaProfile) {
            // Avoid AudioSource.VOICE_COMMUNICATION in media speaker mode: Samsung / Qualcomm HALs
            // often force narrowband telephony speaker EQ whenever VOICE_COMMUNICATION capture is open.
            listOf(MediaRecorder.AudioSource.VOICE_RECOGNITION, MediaRecorder.AudioSource.MIC)
        } else {
            listOf(MediaRecorder.AudioSource.VOICE_COMMUNICATION)
        }

        var record: AudioRecord? = null
        for (source in candidateSources) {
            val candidate = try {
                AudioRecord(
                    source,
                    MIC_SAMPLE_RATE,
                    AudioFormat.CHANNEL_IN_MONO,
                    AudioFormat.ENCODING_PCM_16BIT,
                    minInBuf
                )
            } catch (_: Exception) {
                null
            }
            if (candidate != null && candidate.state == AudioRecord.STATE_INITIALIZED) {
                record = candidate
                break
            } else {
                try {
                    candidate?.release()
                } catch (_: Exception) {}
            }
        }
        if (record == null) {
            return null
        }

        val aec = if (!useMediaProfile && AcousticEchoCanceler.isAvailable()) {
            AcousticEchoCanceler.create(record.audioSessionId)?.apply { enabled = true }
        } else null
        val ns = if (NoiseSuppressor.isAvailable()) {
            NoiseSuppressor.create(record.audioSessionId)?.apply { enabled = true }
        } else null

        record.startRecording()
        echoCanceler = aec
        noiseSuppressor = ns
        audioRecord = record
        audioRecordUsesMediaProfile = useMediaProfile
        managedAudioRecord = ManagedAudioRecord(record, aec, ns)
        return record
    }

    private fun releaseManagedAudioRecordResources(managed: ManagedAudioRecord) {
        try {
            managed.echoCanceler?.release()
        } catch (_: Exception) {}
        try {
            managed.noiseSuppressor?.release()
        } catch (_: Exception) {}
        try {
            managed.record.stop()
        } catch (_: Exception) {}
        try {
            managed.record.release()
        } catch (_: Exception) {}
    }

    private fun releaseAudioRecordLocked() {
        val managed = managedAudioRecord
        managedAudioRecord = null
        audioRecord = null
        echoCanceler = null
        noiseSuppressor = null
        if (managed != null && !managed.released) {
            // Stop unblocks any in-flight AudioRecord.read(); defer release() if capture thread is reading.
            try {
                managed.record.stop()
            } catch (_: Exception) {}
            if (managed.reading) {
                managed.releasePending = true
            } else {
                managed.released = true
                releaseManagedAudioRecordResources(managed)
            }
        }
    }

    private fun createAndStartAudioTrackLocked(
        audioManager: AudioManager?,
        profile: TrackAudioProfile = TrackAudioProfile.VOICE_CALL
    ): ManagedAudioTrack {
        detachAudioTrackLocked()?.let { previous ->
            releaseManagedAudioTrackResources(previous)
        }
        val headroomBytes = if (profile == TrackAudioProfile.MEDIA_SPEAKER) {
            PLAYBACK_SAMPLE_RATE * 2 / 4 // ~250ms headroom in low-latency media mode for crisp echo-gate drain
        } else {
            PLAYBACK_SAMPLE_RATE * 2 / 2 // 500ms headroom for jitter tolerance
        }
        val minOutBuf = AudioTrack.getMinBufferSize(
            PLAYBACK_SAMPLE_RATE,
            AudioFormat.CHANNEL_OUT_MONO,
            AudioFormat.ENCODING_PCM_16BIT
        ).coerceAtLeast(headroomBytes)

        val attrs = when (profile) {
            TrackAudioProfile.ASSISTANT_DUCK -> assistantAudioAttributes
            TrackAudioProfile.MEDIA_SPEAKER -> mediaAudioAttributes
            TrackAudioProfile.VOICE_CALL -> voiceAudioAttributes
        }
        val builder = AudioTrack.Builder()
            .setAudioAttributes(attrs)
            .setAudioFormat(
                AudioFormat.Builder()
                    .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
                    .setSampleRate(PLAYBACK_SAMPLE_RATE)
                    .setChannelMask(AudioFormat.CHANNEL_OUT_MONO)
                    .build()
            )
            .setBufferSizeInBytes(minOutBuf)
            .setTransferMode(AudioTrack.MODE_STREAM)
        if (profile == TrackAudioProfile.MEDIA_SPEAKER) {
            builder.setPerformanceMode(AudioTrack.PERFORMANCE_MODE_LOW_LATENCY)
        }
        val track = builder.build()

        when (profile) {
            TrackAudioProfile.VOICE_CALL -> {
                if (audioManager != null) {
                    applyPreferredAudioRoute(audioManager, track)
                }
            }
            TrackAudioProfile.MEDIA_SPEAKER -> {
                try {
                    track.preferredDevice = null
                } catch (_: Exception) {}
            }
            TrackAudioProfile.ASSISTANT_DUCK -> Unit
        }
        track.setVolume(if (_isSpeakerMuted.value) 0f else 1f)
        track.play()
        val managed = ManagedAudioTrack(track, profile)
        managedAudioTrack = managed
        audioTrack = track
        audioTrackProfile = profile
        trackWrittenFrames = 0L
        estimatedPlaybackEndAtMs = 0L
        return managed
    }

    private fun releaseManagedAudioTrackResources(managed: ManagedAudioTrack) {
        try {
            managed.track.pause()
        } catch (_: Exception) {}
        try {
            managed.track.flush()
        } catch (_: Exception) {}
        try {
            managed.track.release()
        } catch (_: Exception) {}
    }

    /**
     * Detaches the active AudioTrack under [audioTrackLock] without blocking on in-flight
     * `WRITE_BLOCKING` calls. Returns the track to release immediately if no writer holds it,
     * or `null` when deferred release has been handed off to the active writer's `finally` block.
     */
    private fun detachAudioTrackLocked(): ManagedAudioTrack? {
        val managed = managedAudioTrack
        managedAudioTrack = null
        audioTrack = null
        audioTrackProfile = TrackAudioProfile.VOICE_CALL
        trackWrittenFrames = 0L
        estimatedPlaybackEndAtMs = 0L
        if (managed != null && !managed.released) {
            // Pause immediately silences playback and unblocks any in-flight WRITE_BLOCKING call.
            try {
                managed.track.pause()
            } catch (_: Exception) {}
            if (managed.writing) {
                managed.releasePending = true
                return null
            }
            managed.released = true
            return managed
        }
        return null
    }

    private fun recreateAudioRecord() {
        if (!audioPipelineActive || !_isInCall.value) return
        synchronized(audioRecordLock) {
            if (!audioPipelineActive || !_isInCall.value) return
            try {
                createAndStartAudioRecordLocked(useMediaProfile = activeAudioProfile.useMediaPlayback)
            } catch (e: Exception) {
                Log.w("VoiceCallManager", "AudioRecord recovery failed: ${e.message}")
            }
        }
    }

    private fun restoreActiveAudioState() {
        if (!audioPipelineActive || !_isInCall.value || isAppBackgrounded) return
        val audioManager = context.getSystemService(Context.AUDIO_SERVICE) as? AudioManager ?: return
        val desiredProfile = resolveCurrentAudioProfile(audioManager)
        val desiredTrackProfile = if (desiredProfile.useMediaPlayback) {
            TrackAudioProfile.MEDIA_SPEAKER
        } else {
            TrackAudioProfile.VOICE_CALL
        }
        activeAudioProfile = desiredProfile
        _isMediaEchoGateActive.value = desiredProfile.enableEchoGate
        _preferredVolumeControlStream.value = resolveVolumeControlStream(desiredProfile.useMediaPlayback)
        audioMode = VoiceAudioMode.FOREGROUND_CALL
        abandonDuckAudioFocus(audioManager)
        requestVoiceAudioFocus(audioManager, useMediaAttributes = desiredProfile.useMediaPlayback)
        applyActiveAudioRouting(audioManager, desiredProfile, null)
        synchronized(audioTrackLock) {
            if (!audioPipelineActive || !_isInCall.value || isAppBackgrounded) return@synchronized
            val m = managedAudioTrack
            if (m == null || m.releasePending || m.released || m.track.state != AudioTrack.STATE_INITIALIZED || m.profile != desiredTrackProfile) {
                try {
                    createAndStartAudioTrackLocked(audioManager, profile = desiredTrackProfile)
                } catch (e: Exception) {
                    Log.w("VoiceCallManager", "AudioTrack restore failed: ${e.message}")
                }
            } else {
                try {
                    applyActiveAudioRouting(audioManager, desiredProfile, m.track)
                    m.track.setVolume(if (_isSpeakerMuted.value) 0f else 1f)
                    if (m.track.playState != AudioTrack.PLAYSTATE_PLAYING) {
                        m.track.play()
                    }
                } catch (e: Exception) {
                    Log.w("VoiceCallManager", "AudioTrack resume failed, recreating: ${e.message}")
                    try {
                        createAndStartAudioTrackLocked(audioManager, profile = desiredTrackProfile)
                    } catch (_: Exception) {}
                }
            }
        }
        val needRecordRecovery = synchronized(audioRecordLock) {
            val rec = audioRecord
            rec == null ||
                rec.state != AudioRecord.STATE_INITIALIZED ||
                rec.recordingState != AudioRecord.RECORDSTATE_RECORDING ||
                audioRecordUsesMediaProfile != desiredProfile.useMediaPlayback
        }
        if (needRecordRecovery && !isAppBackgrounded) {
            recreateAudioRecord()
        }
    }

    @SuppressLint("MissingPermission")
    private fun setupAudioPipeline(): Boolean {
        return try {
            audioPipelineActive = true
            val audioManager = context.getSystemService(Context.AUDIO_SERVICE) as? AudioManager
            val desiredProfile = resolveCurrentAudioProfile(audioManager)
            val desiredTrackProfile = if (desiredProfile.useMediaPlayback) {
                TrackAudioProfile.MEDIA_SPEAKER
            } else {
                TrackAudioProfile.VOICE_CALL
            }
            activeAudioProfile = desiredProfile
            _isMediaEchoGateActive.value = desiredProfile.enableEchoGate
            _preferredVolumeControlStream.value = resolveVolumeControlStream(desiredProfile.useMediaPlayback)
            if (audioManager != null) {
                requestVoiceAudioFocus(audioManager, useMediaAttributes = desiredProfile.useMediaPlayback)
                applyActiveAudioRouting(audioManager, desiredProfile, null)
            }

            val record = synchronized(audioRecordLock) {
                createAndStartAudioRecordLocked(useMediaProfile = desiredProfile.useMediaPlayback)
            }
            if (record == null) {
                teardownAudioPipeline()
                return false
            }

            synchronized(audioTrackLock) {
                createAndStartAudioTrackLocked(audioManager, profile = desiredTrackProfile)
            }

            startPlaybackWorker()

            if (audioManager != null) {
                registerAudioDeviceObserver(audioManager)
            }

            startMicCaptureLoop()
            true
        } catch (e: Exception) {
            Log.e("VoiceCallManager", "Audio pipeline setup failed", e)
            teardownAudioPipeline()
            false
        }
    }

    private fun startPlaybackWorker() {
        val previous = playbackQueue
        previous.stop()
        val nextQueue = VoicePlaybackQueue(
            flushGenerationCounter = playbackFlushGeneration,
            minJitterBytes = MIN_JITTER_BYTES,
            jitterTimeoutMs = JITTER_TIMEOUT_MS,
            maxQueuedBytes = MAX_PLAYBACK_QUEUE_BYTES,
            idleRebufferMs = PLAYBACK_IDLE_REBUFFER_MS
        )
        playbackQueue = nextQueue
        Thread({ runPlaybackWorkerLoop(nextQueue) }, "VoiceCallPlayback").apply {
            isDaemon = true
            start()
        }
    }

    private fun runPlaybackWorkerLoop(queue: VoicePlaybackQueue) {
        try {
            android.os.Process.setThreadPriority(android.os.Process.THREAD_PRIORITY_AUDIO)
        } catch (_: Throwable) {}
        while (true) {
            val item = queue.takeNextOrWait() ?: break
            var writeCompleted = false
            try {
                if (audioPipelineActive && _isInCall.value && playbackFlushGeneration.get() == item.flushGeneration) {
                    writePcmToTrack(item.pcmBytes, item.flushGeneration)
                    writeCompleted = true
                }
            } catch (t: Throwable) {
                Log.w("VoiceCallManager", "Playback worker error: ${t.message}")
            } finally {
                val estEnd = if (writeCompleted) estimatedPlaybackEndAtMs else 0L
                queue.finishWrite(item.flushGeneration, estEnd)
                if (writeCompleted && !queue.hasPendingAudio() && audioPipelineActive && _isInCall.value) {
                    scheduleAgentSpeakingDecay(callGeneration, queue)
                }
            }
        }
    }

    private fun scheduleAgentSpeakingDecay(callGen: Long, queue: VoicePlaybackQueue) {
        val remainingPlaybackMs = (estimatedPlaybackEndAtMs - SystemClock.elapsedRealtime())
            .coerceIn(0L, 2_000L)
        val decayDelayMs = remainingPlaybackMs + AGENT_SPEAKING_DECAY_MS
        val nextJob = scope.launch {
            delay(decayDelayMs)
            if (callGen != callGeneration || !audioPipelineActive || !_isInCall.value) return@launch
            if (queue.hasPendingAudio()) return@launch
            _isAgentSpeaking.value = false
            syncForegroundServiceNotification()
        }
        agentSpeakingDecayJobRef.getAndSet(nextJob)?.cancel()
    }

    private fun startMicCaptureLoop() {
        micCaptureJob?.cancel()
        micCaptureJob = ioScope.launch {
            val frameBuf = ByteArray(CHUNK_BYTES)
            val silenceBuf = ByteArray(CHUNK_BYTES)
            var consecutiveErrors = 0
            while (isActive && _isInCall.value && audioPipelineActive) {
                // In background standby with mic muted, keep hardware AudioRecord released so external
                // video/media playback never bleeds into the microphone or drops Bluetooth A2DP, while
                // keeping the upstream /voice/ws cadence alive with 40ms zero PCM frames.
                if (isAppBackgrounded && _isMicMuted.value) {
                    if (!_isAgentSpeaking.value) {
                        pushSoundLevel(0.10f)
                    }
                    if (isSocketReady) {
                        val protoFrame = encodeMicAudioFrame(silenceBuf)
                        webSocket?.send(protoFrame.toByteString())
                    }
                    delay(40)
                    continue
                }

                val managed = synchronized(audioRecordLock) {
                    val m = managedAudioRecord
                    if (m != null && !m.releasePending && !m.released && m.record.state == AudioRecord.STATE_INITIALIZED) {
                        m.reading = true
                        m
                    } else {
                        null
                    }
                }
                if (managed == null) {
                    delay(150)
                    if (isActive && _isInCall.value && audioPipelineActive && (!isAppBackgrounded || !_isMicMuted.value)) {
                        recreateAudioRecord()
                    }
                    continue
                }
                var offset = 0
                var fatalReadError = false
                try {
                    while (offset < CHUNK_BYTES && isActive && _isInCall.value && audioPipelineActive) {
                        val shouldStopRead = synchronized(audioRecordLock) {
                            managed.releasePending || managed.released
                        }
                        if (shouldStopRead) break
                        val read = try {
                            managed.record.read(frameBuf, offset, CHUNK_BYTES - offset)
                        } catch (_: Exception) {
                            AudioRecord.ERROR_INVALID_OPERATION
                        }
                        if (read <= 0) {
                            if (read == AudioRecord.ERROR_DEAD_OBJECT || read == AudioRecord.ERROR_INVALID_OPERATION) {
                                fatalReadError = true
                            }
                            break
                        }
                        offset += read
                    }
                } finally {
                    val deferredRelease = synchronized(audioRecordLock) {
                        managed.reading = false
                        if (managed.releasePending && !managed.released) {
                            managed.released = true
                            managed
                        } else {
                            null
                        }
                    }
                    if (deferredRelease != null) {
                        releaseManagedAudioRecordResources(deferredRelease)
                    }
                }
                if (fatalReadError) {
                    consecutiveErrors++
                    delay((150L * consecutiveErrors).coerceAtMost(1000L))
                    if (isActive && _isInCall.value && audioPipelineActive && (!isAppBackgrounded || !_isMicMuted.value)) {
                        recreateAudioRecord()
                    }
                    continue
                }
                if (offset < CHUNK_BYTES || !_isInCall.value || !audioPipelineActive) {
                    delay(15)
                    continue
                }
                consecutiveErrors = 0

                val muted = _isMicMuted.value
                val nowMs = SystemClock.elapsedRealtime()
                val echoGateEnabled = activeAudioProfile.enableEchoGate && !isAppBackgrounded
                val unplayedFrames = if (echoGateEnabled) {
                    synchronized(audioTrackLock) {
                        val m = managedAudioTrack
                        if (m != null && !m.releasePending && !m.released && m.track.state == AudioTrack.STATE_INITIALIZED) {
                            runCatching {
                                val head = m.track.playbackHeadPosition.toLong() and 0xFFFFFFFFL
                                (trackWrittenFrames - head).coerceAtLeast(0L)
                            }.getOrDefault(0L)
                        } else {
                            0L
                        }
                    }
                } else {
                    0L
                }
                val speakerActiveNow = if (echoGateEnabled) {
                    isSpeakerActivelyPlaying(
                        // Gate strictly on real queued/in-flight/hardware-unplayed audio rather than
                        // UI waveform decay (_isAgentSpeaking), preventing 250-320ms UI decay from
                        // stacking on top of ECHO_GATE_TAIL_MS (280ms) and clipping opening syllables.
                        isAgentSpeaking = false,
                        isFallbackNarrating = fallbackNarrationPlayer?.isPlaying?.value == true,
                        hasJitterBuffered = playbackQueue.hasPendingAudio(),
                        unplayedTrackFrames = unplayedFrames,
                        nowMs = nowMs,
                        estimatedPlaybackEndAtMs = estimatedPlaybackEndAtMs
                    )
                } else {
                    false
                }
                if (speakerActiveNow) {
                    lastSpeakerActiveAtMs = nowMs
                }
                val effectiveLastSpeakerActiveAtMs = resolveEchoGateLastActiveMs(
                    speakerActiveNow = speakerActiveNow,
                    unplayedTrackFrames = unplayedFrames,
                    nowMs = nowMs,
                    estimatedPlaybackEndAtMs = estimatedPlaybackEndAtMs,
                    lastSpeakerActiveAtMs = lastSpeakerActiveAtMs
                )
                val echoGated = shouldGateMicForSpeakerEcho(
                    enableEchoGate = echoGateEnabled,
                    isSpeakerMuted = _isSpeakerMuted.value,
                    speakerActiveNow = speakerActiveNow,
                    nowMs = nowMs,
                    lastSpeakerActiveAtMs = effectiveLastSpeakerActiveAtMs
                )
                val suppressUplink = muted || echoGated

                if (!_isAgentSpeaking.value) {
                    val level = if (suppressUplink) 0.10f else computePcm16Rms(frameBuf).coerceIn(0.12f, 1.0f)
                    pushSoundLevel(level)
                }

                if (isSocketReady) {
                    val payload = if (suppressUplink) silenceBuf else frameBuf
                    val protoFrame = encodeMicAudioFrame(payload)
                    webSocket?.send(protoFrame.toByteString())
                }
            }
        }
    }

    private fun teardownAudioPipeline() {
        val wasActive = audioPipelineActive
        audioPipelineActive = false

        val audioManager = context.getSystemService(Context.AUDIO_SERVICE) as? AudioManager
        audioDeviceCallback?.let { cb ->
            try {
                audioManager?.unregisterAudioDeviceCallback(cb)
            } catch (_: Exception) {}
        }
        audioDeviceCallback = null

        synchronized(audioRecordLock) {
            releaseAudioRecordLocked()
        }

        val detachedTrack = synchronized(audioTrackLock) {
            playbackQueue.stop()
            detachAudioTrackLocked()
        }
        if (detachedTrack != null) {
            releaseManagedAudioTrackResources(detachedTrack)
        }

        if (wasActive && audioManager != null) {
            try {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                    audioManager.clearCommunicationDevice()
                } else {
                    @Suppress("DEPRECATION")
                    audioManager.isSpeakerphoneOn = false
                }
            } catch (_: Exception) {}
            try {
                audioManager.mode = AudioManager.MODE_NORMAL
            } catch (_: Exception) {}
            abandonVoiceAudioFocus(audioManager)
            abandonDuckAudioFocus(audioManager)
        }
    }

    private fun connectWebSocket(
        baseUrl: String,
        cascadeId: String,
        modelIdOrEnum: String?,
        deviceToken: String?,
        callGen: Long
    ) {
        val cleanBase = baseUrl.trimEnd('/')
        val wsBase = when {
            cleanBase.startsWith("https://", ignoreCase = true) -> "wss://" + cleanBase.substring(8)
            cleanBase.startsWith("http://", ignoreCase = true) -> "ws://" + cleanBase.substring(7)
            else -> "ws://$cleanBase"
        }
        val planModelInt = resolvePlanModelInt(modelIdOrEnum)
        val uriBuilder = Uri.parse("$wsBase/voice/ws").buildUpon()
            .appendQueryParameter("conversation_id", cascadeId)
            .appendQueryParameter("sample_rate", MIC_SAMPLE_RATE.toString())

        if (planModelInt > 0) {
            uriBuilder.appendQueryParameter("plan_model", planModelInt.toString())
        } else if (!modelIdOrEnum.isNullOrBlank()) {
            uriBuilder.appendQueryParameter("plan_model", modelIdOrEnum)
        }
        val wsUrl = uriBuilder.build().toString()

        val request = try {
            val reqBuilder = Request.Builder()
                .url(wsUrl)
                .header("Sec-WebSocket-Protocol", "jetski-voice-proto")

            val token = deviceToken?.takeIf { it.isNotBlank() }
            if (token != null) {
                reqBuilder.header("Authorization", "Bearer $token")
                reqBuilder.header("x-device-token", token)
            }
            reqBuilder.build()
        } catch (e: Exception) {
            Log.w("VoiceCallManager", "Invalid voice WS URL: ${e.message}")
            if (callGen == callGeneration) {
                _callState.value = VoiceCallState.FAILED
                _failureEvents.tryEmit(VoiceFailureEvent())
                endCall()
            }
            return
        }

        val openedWs = try {
            val closeHandled = AtomicBoolean(false)
            E2eeWebSocketHelper.openWebSocket(client, request, prefs, object : WebSocketListener() {
                override fun onOpen(webSocket: WebSocket, response: Response) {
                    if (callGen != callGeneration) {
                        runCatching { webSocket.close(1000, "stale") }
                        return
                    }
                    this@VoiceCallManager.webSocket = webSocket
                    isSocketReady = true
                    if (_callState.value == VoiceCallState.CONNECTING) {
                        _callState.value = VoiceCallState.LISTENING
                    }
                    if (_playbackSpeed.value != 1.0) {
                        sendSettingsUpdate(
                            planModel = null,
                            playbackSpeed = _playbackSpeed.value,
                            targetWebSocket = webSocket
                        )
                    }
                }

                override fun onMessage(webSocket: WebSocket, bytes: ByteString) {
                    if (callGen != callGeneration) return
                    handleServerProtobufFrame(bytes.toByteArray(), callGen)
                }

                override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                    webSocket.close(1000, null)
                    if (callGen != callGeneration) return
                    if (!isIntentionallyClosed && closeHandled.compareAndSet(false, true)) {
                        scope.launch {
                            if (callGen != callGeneration) return@launch
                            _failureEvents.tryEmit(VoiceFailureEvent())
                            endCall()
                        }
                    }
                }

                override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                    if (callGen != callGeneration) return
                    // Covers client-initiated closes (e.g., E2EE frame decrypt failure closing with 1008)
                    // where OkHttp invokes onClosed directly without onClosing.
                    if (!isIntentionallyClosed && closeHandled.compareAndSet(false, true)) {
                        Log.w("VoiceCallManager", "Voice WS closed unexpectedly (code=$code, reason=$reason)")
                        scope.launch {
                            if (callGen != callGeneration) return@launch
                            if (shouldReportUnexpectedVoiceWsClose(code)) {
                                _callState.value = VoiceCallState.FAILED
                                _failureEvents.tryEmit(VoiceFailureEvent())
                            }
                            endCall()
                        }
                    }
                }

                override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                    Log.w("VoiceCallManager", "Voice WS failure: ${t.message}")
                    if (callGen != callGeneration) return
                    if (!isIntentionallyClosed && closeHandled.compareAndSet(false, true)) {
                        scope.launch {
                            if (callGen != callGeneration) return@launch
                            _callState.value = VoiceCallState.FAILED
                            _failureEvents.tryEmit(VoiceFailureEvent())
                            endCall()
                        }
                    }
                }
            })
        } catch (e: Exception) {
            Log.w("VoiceCallManager", "Failed to open voice WS: ${e.message}")
            if (callGen == callGeneration) {
                _callState.value = VoiceCallState.FAILED
                _failureEvents.tryEmit(VoiceFailureEvent())
                endCall()
            }
            return
        }
        if (callGen == callGeneration) {
            webSocket = openedWs
        } else {
            runCatching { openedWs.close(1000, "stale") }
        }
    }

    private fun enqueuePcm24k(pcmBytes: ByteArray) {
        if (pcmBytes.isEmpty()) return
        val nowMs = SystemClock.elapsedRealtime()
        if (manualBargeInUntilMs > 0L) {
            if (nowMs < manualBargeInUntilMs) {
                return
            }
            manualBargeInUntilMs = 0L
        }
        if (!audioPipelineActive || !_isInCall.value) return
        if (fallbackNarrationPlayer?.isPlaying?.value == true) {
            scope.launch { fallbackNarrationPlayer?.stop(notifyFinished = false) }
        }
        val level = computePcm16Rms(pcmBytes, gain = 4.5f).coerceIn(0.16f, 1.0f)
        val wasSpeaking = _isAgentSpeaking.value
        _isAgentSpeaking.value = true
        lastSpeakerActiveAtMs = nowMs
        if (!wasSpeaking) {
            syncForegroundServiceNotification()
        }
        pushSoundLevel(level)

        // Cancel any pending UI speaking-decay timer immediately on the non-blocking WS reader
        // thread before handing the PCM frame off to the bounded serial playback worker.
        agentSpeakingDecayJobRef.getAndSet(null)?.cancel()
        playbackQueue.enqueue(pcmBytes)
    }

    private fun recordTrackWriteTimingLocked(track: AudioTrack, writtenBytes: Int) {
        if (writtenBytes <= 0) return
        val writtenFrames = (writtenBytes / 2).toLong()
        val headNow = runCatching { track.playbackHeadPosition.toLong() and 0xFFFFFFFFL }.getOrDefault(0L)
        if (trackWrittenFrames < headNow) {
            trackWrittenFrames = headNow
        }
        trackWrittenFrames += writtenFrames
        val nowMs = SystemClock.elapsedRealtime()
        val chunkDurationMs = (writtenFrames * 1000L) / PLAYBACK_SAMPLE_RATE
        estimatedPlaybackEndAtMs = maxOf(estimatedPlaybackEndAtMs, nowMs) + chunkDurationMs
        lastSpeakerActiveAtMs = nowMs
    }

    private fun writePcmToTrack(pcmBytes: ByteArray, startFlushGen: Long) {
        val alignedSize = pcmBytes.size and 1.inv()
        if (!audioPipelineActive || !_isInCall.value || alignedSize <= 0) return
        if (playbackFlushGeneration.get() != startFlushGen) return
        val payload = if (alignedSize == pcmBytes.size) pcmBytes else pcmBytes.copyOf(alignedSize)
        val audioManager = context.getSystemService(Context.AUDIO_SERVICE) as? AudioManager
        val wantAssistant = isAppBackgrounded
        val desiredProfile = when {
            wantAssistant -> TrackAudioProfile.ASSISTANT_DUCK
            activeAudioProfile.useMediaPlayback -> TrackAudioProfile.MEDIA_SPEAKER
            else -> TrackAudioProfile.VOICE_CALL
        }
        if (wantAssistant) {
            if (audioMode != VoiceAudioMode.BACKGROUND_SPEAKING) {
                audioMode = VoiceAudioMode.BACKGROUND_SPEAKING
                if (audioManager != null) {
                    requestDuckAudioFocus(audioManager)
                }
                syncForegroundServiceNotification()
            }
            scheduleDuckRelease(callGeneration)
        }
        val first = writePcmAttempt(payload, audioManager, desiredProfile, startFlushGen)
        if (first.outcome == WRITE_OUTCOME_RECOVER &&
            first.writtenBytes < payload.size &&
            audioPipelineActive &&
            _isInCall.value &&
            playbackFlushGeneration.get() == startFlushGen
        ) {
            synchronized(audioTrackLock) {
                if (!audioPipelineActive || !_isInCall.value || playbackFlushGeneration.get() != startFlushGen) return
                try {
                    createAndStartAudioTrackLocked(audioManager, profile = desiredProfile)
                } catch (_: Exception) {
                    return
                }
            }
            val remaining = if (first.writtenBytes > 0) {
                payload.copyOfRange(first.writtenBytes, payload.size)
            } else {
                payload
            }
            writePcmAttempt(remaining, audioManager, desiredProfile, startFlushGen)
        }
    }

    private fun writePcmAttempt(
        pcmBytes: ByteArray,
        audioManager: AudioManager?,
        desiredProfile: TrackAudioProfile,
        startFlushGen: Long
    ): TrackWriteResult {
        val managed = synchronized(audioTrackLock) {
            if (!audioPipelineActive || !_isInCall.value || playbackFlushGeneration.get() != startFlushGen) {
                return TrackWriteResult(WRITE_OUTCOME_ABORTED, 0)
            }
            var current = managedAudioTrack
            if (current == null ||
                current.releasePending ||
                current.released ||
                current.track.state != AudioTrack.STATE_INITIALIZED ||
                current.profile != desiredProfile
            ) {
                current = try {
                    createAndStartAudioTrackLocked(audioManager, profile = desiredProfile)
                } catch (e: Exception) {
                    Log.w("VoiceCallManager", "AudioTrack lazy init failed: ${e.message}")
                    return TrackWriteResult(WRITE_OUTCOME_ABORTED, 0)
                }
            }
            try {
                if (current.track.playState != AudioTrack.PLAYSTATE_PLAYING) {
                    current.track.play()
                }
            } catch (e: Exception) {
                Log.w("VoiceCallManager", "AudioTrack play failed: ${e.message}")
                return TrackWriteResult(WRITE_OUTCOME_RECOVER, 0)
            }
            current.writing = true
            current
        }

        var offset = 0
        var writeThrew = false
        var fatalWriteCode = 0
        var aborted = false
        try {
            while (offset < pcmBytes.size) {
                val shouldAbort = synchronized(audioTrackLock) {
                    managed.releasePending ||
                        managed.released ||
                        managed.flushPending ||
                        playbackFlushGeneration.get() != startFlushGen ||
                        !audioPipelineActive ||
                        !_isInCall.value
                }
                if (shouldAbort) {
                    aborted = true
                    break
                }
                val sliceLen = (pcmBytes.size - offset).coerceAtMost(MAX_TRACK_WRITE_BYTES)
                val written = managed.track.write(pcmBytes, offset, sliceLen, AudioTrack.WRITE_BLOCKING)
                if (written < 0) {
                    fatalWriteCode = written
                    break
                }
                if (written == 0) {
                    break
                }
                offset += written
                synchronized(audioTrackLock) {
                    if (!managed.releasePending &&
                        !managed.released &&
                        !managed.flushPending &&
                        playbackFlushGeneration.get() == startFlushGen &&
                        audioPipelineActive &&
                        _isInCall.value &&
                        managed === managedAudioTrack
                    ) {
                        recordTrackWriteTimingLocked(managed.track, written)
                    } else {
                        aborted = true
                    }
                }
                if (aborted) break
            }
        } catch (e: Exception) {
            writeThrew = true
            Log.w("VoiceCallManager", "AudioTrack write exception: ${e.message}")
        } finally {
            var deferredRelease: ManagedAudioTrack? = null
            synchronized(audioTrackLock) {
                managed.writing = false
                if (managed.releasePending && !managed.released) {
                    managed.released = true
                    deferredRelease = managed
                    aborted = true
                } else if (managed.flushPending && !managed.released) {
                    managed.flushPending = false
                    aborted = true
                    try {
                        managed.track.flush()
                        if (audioPipelineActive && _isInCall.value) {
                            managed.track.play()
                        }
                        val postFlushHead = managed.track.playbackHeadPosition.toLong() and 0xFFFFFFFFL
                        trackWrittenFrames = postFlushHead
                        estimatedPlaybackEndAtMs = 0L
                    } catch (_: Exception) {}
                } else if (playbackFlushGeneration.get() != startFlushGen || !audioPipelineActive || !_isInCall.value) {
                    aborted = true
                }
            }
            if (deferredRelease != null) {
                releaseManagedAudioTrackResources(deferredRelease!!)
            }
        }

        if (aborted) {
            return TrackWriteResult(WRITE_OUTCOME_ABORTED, offset)
        }
        if (writeThrew || fatalWriteCode == AudioTrack.ERROR_DEAD_OBJECT || fatalWriteCode == AudioTrack.ERROR_INVALID_OPERATION) {
            if (!writeThrew) {
                Log.w("VoiceCallManager", "AudioTrack write error ($fatalWriteCode), recreating playback track")
            }
            return TrackWriteResult(WRITE_OUTCOME_RECOVER, offset)
        }
        if (offset < pcmBytes.size && managed.track.playState != AudioTrack.PLAYSTATE_PLAYING) {
            return TrackWriteResult(WRITE_OUTCOME_RECOVER, offset)
        }
        return TrackWriteResult(WRITE_OUTCOME_OK, offset)
    }

    private fun clearPlaybackQueue(fromServerInterrupt: Boolean = true) {
        if (fromServerInterrupt) {
            manualBargeInUntilMs = 0L
        }
        agentSpeakingDecayJobRef.getAndSet(null)?.cancel()
        synchronized(audioTrackLock) {
            playbackQueue.clear()
            val managed = managedAudioTrack
            if (managed != null && !managed.releasePending && !managed.released) {
                try {
                    managed.track.pause()
                    if (managed.writing) {
                        // Writer will unblock from pause(), flush & restart inside its finally block.
                        managed.flushPending = true
                        estimatedPlaybackEndAtMs = 0L
                    } else {
                        managed.track.flush()
                        managed.track.play()
                        val postFlushHead = managed.track.playbackHeadPosition.toLong() and 0xFFFFFFFFL
                        trackWrittenFrames = postFlushHead
                        estimatedPlaybackEndAtMs = 0L
                    }
                } catch (_: Exception) {}
            }
        }
        _isAgentSpeaking.value = false
    }

    private fun pushSoundLevel(level: Float) {
        _soundLevels.update { cur ->
            val next = ArrayList<Float>(cur.size.coerceAtLeast(1))
            if (cur.size > 1) {
                for (i in 1 until cur.size) {
                    next.add(cur[i])
                }
            }
            next.add(level)
            next
        }
    }

    private fun computePcm16Rms(bytes: ByteArray, gain: Float = 5.2f): Float {
        val sampleCount = bytes.size / 2
        if (sampleCount <= 0) return 0.12f
        var sumSq = 0f
        var i = 0
        while (i + 1 < bytes.size) {
            val lo = bytes[i].toInt() and 0xFF
            val hi = bytes[i + 1].toInt()
            val sample = ((hi shl 8) or lo).toShort()
            val norm = sample / 32768f
            sumSq += norm * norm
            i += 2
        }
        val rms = sqrt(sumSq / sampleCount)
        return rms * gain
    }

    private fun startDurationTimer() {
        durationJob?.cancel()
        durationJob = scope.launch {
            val startMs = System.currentTimeMillis()
            while (isActive && _isInCall.value) {
                delay(500)
                _durationSeconds.value = ((System.currentTimeMillis() - startMs) / 1000L).toInt()
            }
        }
    }

    private fun updateLiveTranscript(text: String, role: VoiceTranscriptRole, callGen: Long) {
        val trimmed = text.trim()
        if (trimmed.isEmpty()) return
        val normalized = VoiceTranscriptCleaner.normalizeCJKSpacing(trimmed)
        if (!appendLiveSessionLine(normalized, role, callGen)) return
        transcriptClearJob?.cancel()
        transcriptClearJob = scope.launch {
            delay(3200)
            if (callGen == callGeneration) {
                _liveTranscriptText.value = ""
            }
        }
    }

    private fun formatIsoUtc(epochMs: Long): String = formatIsoUtcMillis(epochMs)

    private fun appendLiveSessionLine(
        text: String,
        role: VoiceTranscriptRole,
        expectedCallGen: Long
    ): Boolean {
        val roleKey = if (role == VoiceTranscriptRole.USER) "user" else "ai"
        val now = System.currentTimeMillis()
        val ts = formatIsoUtc(now)
        synchronized(liveLinesLock) {
            if (expectedCallGen != callGeneration || isIntentionallyClosed) return false
            _liveTranscriptRole.value = role
            _liveTranscriptText.value = text
            val cur = _liveSessionLines.value.toMutableList()
            val last = cur.lastOrNull()
            if (last != null && last.role == roleKey) {
                if (text == last.text) {
                    lastTranscriptLineAtMs = now
                    return true
                }
                if (text.startsWith(last.text) || last.text.startsWith(text)) {
                    val merged = if (text.length >= last.text.length) text else last.text
                    cur[cur.lastIndex] = last.copy(text = merged)
                    _liveSessionLines.value = cur
                    lastTranscriptLineAtMs = now
                    return true
                }
                if (lastTranscriptLineAtMs > 0L && (now - lastTranscriptLineAtMs) < 4000L && (last.text.length + text.length) < 420) {
                    val joined = VoiceTranscriptCleaner.normalizeCJKSpacing("${last.text} $text")
                    cur[cur.lastIndex] = last.copy(text = joined)
                    _liveSessionLines.value = cur
                    lastTranscriptLineAtMs = now
                    return true
                }
            }
            cur.add(com.antigravity.mobile.data.model.VoiceChatLineItem(role = roleKey, text = text, time = ts))
            if (cur.size > 120) {
                _liveSessionLines.value = cur.takeLast(120)
            } else {
                _liveSessionLines.value = cur
            }
            lastTranscriptLineAtMs = now
            return true
        }
    }

    fun pendingVoiceBubbleItem(
        cascadeId: String,
        existingMessages: List<com.antigravity.mobile.data.model.GatewayMessageItem>
    ): Pair<com.antigravity.mobile.data.model.VoiceChatItem, Boolean>? {
        if (cascadeId.isBlank()) return null
        val liveLines = _liveSessionLines.value
        if (_isInCall.value && _activeCallCascadeId.value == cascadeId && liveLines.isNotEmpty()) {
            val vc = com.antigravity.mobile.data.model.VoiceChatItem(
                startedAt = if (callStartedAtMs > 0L) formatIsoUtc(callStartedAtMs) else null,
                stoppedAt = null,
                durationSec = _durationSeconds.value.coerceAtLeast(0),
                summaryPending = false,
                lines = liveLines
            )
            return vc to true
        }
        val ended = _lastEndedVoiceChat.value
        if (!_isInCall.value && _lastEndedCascadeId.value == cascadeId && ended != null) {
            val endedStartMs = ended.startedAt?.let { parseIsoEpochMs(it) }
            val alreadyPersisted = existingMessages.any { msg ->
                val serverVc = msg.voiceChat ?: return@any false
                val sStartMs = serverVc.startedAt?.let { parseIsoEpochMs(it) }
                if (sStartMs != null && endedStartMs != null) {
                    kotlin.math.abs(sStartMs - endedStartMs) <= 45_000L
                } else {
                    true
                }
            }
            if (alreadyPersisted) return null
            return ended to false
        }
        return null
    }

    private fun parseIsoEpochMs(raw: String): Long? = parseIsoEpochMillis(raw)

    // Protobuf wire helpers

    private fun encodeMicAudioFrame(pcmBytes: ByteArray): ByteArray {
        val out = ByteArrayOutputStream(pcmBytes.size + 5)
        out.write(0x12) // field 2, length-delimited
        writeVarint(pcmBytes.size.toLong(), out)
        out.write(pcmBytes)
        return out.toByteArray()
    }

    private fun sendSettingsUpdate(
        planModel: Int?,
        playbackSpeed: Double?,
        targetWebSocket: WebSocket? = this.webSocket
    ) {
        if (!isSocketReady) return
        val inner = ByteArrayOutputStream()
        if (planModel != null && planModel > 0) {
            inner.write(0x08) // field 1, varint
            writeVarint(planModel.toLong(), inner)
        }
        if (playbackSpeed != null) {
            inner.write(0x11) // field 2, 64-bit double
            val buf = ByteBuffer.allocate(8).order(ByteOrder.LITTLE_ENDIAN)
            buf.putDouble(playbackSpeed)
            inner.write(buf.array())
        }
        val innerBytes = inner.toByteArray()
        if (innerBytes.isEmpty()) return

        val outer = ByteArrayOutputStream(innerBytes.size + 4)
        outer.write(0x1A) // field 3, length-delimited
        writeVarint(innerBytes.size.toLong(), outer)
        outer.write(innerBytes)
        targetWebSocket?.send(outer.toByteArray().toByteString())
    }

    private fun writeVarint(value: Long, out: ByteArrayOutputStream) {
        var v = value
        while ((v and -0x80L) != 0L) {
            out.write(((v.toInt() and 0x7F) or 0x80))
            v = v ushr 7
        }
        out.write(v.toInt() and 0x7F)
    }

    private fun handleServerProtobufFrame(bytes: ByteArray, callGen: Long) {
        val idx = intArrayOf(0)
        while (idx[0] < bytes.size) {
            val tag = readVarint(bytes, idx) ?: break
            val fieldNumber = (tag ushr 3).toInt()
            val wireType = (tag and 0x07L).toInt()

            when (wireType) {
                0 -> readVarint(bytes, idx)
                1 -> idx[0] += 8
                5 -> idx[0] += 4
                2 -> {
                    val rawLen = readVarint(bytes, idx) ?: return
                    if (rawLen < 0L || rawLen > (bytes.size - idx[0]).toLong()) return
                    val len = rawLen.toInt()
                    val slice = bytes.copyOfRange(idx[0], idx[0] + len)
                    idx[0] += len

                    when (fieldNumber) {
                        1 -> enqueuePcm24k(slice)
                        2 -> handleSessionStatus(slice, callGen)
                        7 -> extractFirstStringField(slice)?.let {
                            updateLiveTranscript(it, VoiceTranscriptRole.AI, callGen)
                        }
                        8 -> extractFirstStringField(slice)?.let {
                            manualBargeInUntilMs = 0L
                            updateLiveTranscript(it, VoiceTranscriptRole.USER, callGen)
                        }
                        9 -> clearPlaybackQueue(fromServerInterrupt = true)
                        11 -> extractFirstStringField(slice)?.let {
                            Log.d("VoiceCallManager", "AskQuestion progress: $it")
                        }
                        15 -> handleVoiceTaskReport(slice, callGen)
                    }
                }
                else -> return
            }
        }
    }

    private fun handleVoiceTaskReport(bytes: ByteArray, callGen: Long) {
        val report = decodeVoiceTaskReport(bytes)
        val spoken = formatVoiceTaskReportSpeech(report)
        if (spoken.isBlank()) return
        scope.launch {
            if (callGen != callGeneration || !_isInCall.value || _isSpeakerMuted.value || _isAgentSpeaking.value) {
                return@launch
            }
            updateLiveTranscript(spoken, VoiceTranscriptRole.AI, callGen)
            _isAgentSpeaking.value = true
            syncForegroundServiceNotification()
            val player = fallbackNarrationPlayer ?: NarrationAudioPlayer(
                context = context.applicationContext,
                apiClient = ApiClient.defaultInstance
            ).also { fallbackNarrationPlayer = it }
            player.play(spoken, duckOthers = true) {
                if (callGen == callGeneration) {
                    _isAgentSpeaking.value = false
                    syncForegroundServiceNotification()
                    if (!isAppBackgrounded && audioPipelineActive && _isInCall.value) {
                        ioScope.launch { restoreActiveAudioState() }
                    }
                }
            }
        }
    }

    private fun handleSessionStatus(bytes: ByteArray, callGen: Long) {
        val idx = intArrayOf(0)
        var stateVal = 0
        var failureReason = 0
        var messageText = ""
        var returnedCascadeId = ""

        while (idx[0] < bytes.size) {
            val tag = readVarint(bytes, idx) ?: break
            val field = (tag ushr 3).toInt()
            val wt = (tag and 0x07L).toInt()
            when (wt) {
                0 -> {
                    val v = readVarint(bytes, idx)?.toInt() ?: return
                    if (field == 1) stateVal = v
                    if (field == 2) failureReason = v
                }
                1 -> idx[0] += 8
                5 -> idx[0] += 4
                2 -> {
                    val rawLen = readVarint(bytes, idx) ?: return
                    if (rawLen < 0L || rawLen > (bytes.size - idx[0]).toLong()) return
                    val len = rawLen.toInt()
                    val slice = bytes.copyOfRange(idx[0], idx[0] + len)
                    idx[0] += len
                    if (field == 3) {
                        messageText = slice.toString(Charsets.UTF_8)
                    } else if (field == 6) {
                        returnedCascadeId = slice.toString(Charsets.UTF_8)
                    }
                }
                else -> return
            }
        }

        if (callGen != callGeneration) return

        if (returnedCascadeId.isNotEmpty() && returnedCascadeId != activeCascadeId) {
            activeCascadeId = returnedCascadeId
            _activeCallCascadeId.value = returnedCascadeId
            syncForegroundServiceNotification()
            scope.launch {
                if (callGen != callGeneration) return@launch
                onCascadeBound?.invoke(returnedCascadeId)
            }
        }

        if (failureReason == 5) {
            Log.w("VoiceCallManager", "Voice session access denied: OAuth token may be expired (reason 5)")
        } else if (failureReason == FAILURE_REASON_RELAY_DISABLED) {
            Log.w("VoiceCallManager", "Voice relay disabled by backend (reason $FAILURE_REASON_RELAY_DISABLED): $messageText")
            com.antigravity.mobile.data.model.GatewayCompatStore.markUnavailable(
                com.antigravity.mobile.data.model.GatewayFeature.VOICE_CALL
            )
        }

        when (stateVal) {
            1, 2 -> _callState.value = VoiceCallState.LISTENING
            3 -> _callState.value = VoiceCallState.RECONNECTING
            4 -> {
                isIntentionallyClosed = true
                scope.launch {
                    if (callGen != callGeneration) return@launch
                    endCall()
                }
            }
            5 -> {
                // Prevent a trailing WebSocket close frame from emitting a second generic failure event.
                isIntentionallyClosed = true
                scope.launch {
                    if (callGen != callGeneration) return@launch
                    _callState.value = VoiceCallState.FAILED
                    _failureEvents.tryEmit(VoiceFailureEvent(reasonCode = failureReason, message = messageText))
                    endCall()
                }
            }
        }
    }
}
