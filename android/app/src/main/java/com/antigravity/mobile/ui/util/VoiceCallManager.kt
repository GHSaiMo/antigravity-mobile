package com.antigravity.mobile.ui.util

import com.antigravity.mobile.ui.util.loc
import android.annotation.SuppressLint
import android.content.Context
import android.media.AudioAttributes
import android.media.AudioFormat
import android.media.AudioManager
import android.media.AudioRecord
import android.media.AudioTrack
import android.media.MediaRecorder
import android.media.audiofx.AcousticEchoCanceler
import android.media.audiofx.NoiseSuppressor
import android.net.Uri
import android.util.Log
import com.antigravity.mobile.data.service.CloudflareOptimizedDns
import com.antigravity.mobile.data.service.E2eeWebSocketHelper
import com.antigravity.mobile.data.service.LanCleartextSecurityInterceptor
import com.antigravity.mobile.data.service.PreferencesManager
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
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
import kotlin.math.sqrt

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

data class VoiceFailureEvent(
    val reasonCode: Int = 0,
    val message: String = ""
)

class VoiceCallManager(private val context: Context) {
    private val prefs by lazy { PreferencesManager(context) }

    companion object {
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
        private const val JITTER_TIMEOUT_MS = 120L // 120ms max initial wait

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

    private val client = OkHttpClient.Builder()
        .dns(CloudflareOptimizedDns)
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

    private val _soundLevels = MutableStateFlow(List(18) { 0.12f })
    val soundLevels: StateFlow<List<Float>> = _soundLevels.asStateFlow()

    private val _liveTranscriptText = MutableStateFlow("")
    val liveTranscriptText: StateFlow<String> = _liveTranscriptText.asStateFlow()

    private val _liveTranscriptRole = MutableStateFlow(VoiceTranscriptRole.USER)
    val liveTranscriptRole: StateFlow<VoiceTranscriptRole> = _liveTranscriptRole.asStateFlow()

    var onCascadeBound: ((String) -> Unit)? = null

    private var webSocket: WebSocket? = null
    @Volatile
    private var isSocketReady = false
    @Volatile
    private var isIntentionallyClosed = false
    private var activeCascadeId = ""

    private var audioRecord: AudioRecord? = null
    private var audioTrack: AudioTrack? = null
    private var echoCanceler: AcousticEchoCanceler? = null
    private var noiseSuppressor: NoiseSuppressor? = null
    @Volatile
    private var audioPipelineActive = false

    private var micCaptureJob: Job? = null
    private var durationJob: Job? = null
    private var transcriptClearJob: Job? = null
    private var agentSpeakingDecayJob: Job? = null

    // Jitter Buffer for smooth audio playback against network jitter
    private val jitterBuffer = mutableListOf<ByteArray>()
    private var jitterBufferedBytes = 0
    private var isJitterBuffering = true
    private var jitterFlushJob: Job? = null
    private val jitterLock = Any()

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

        isIntentionallyClosed = false
        isSocketReady = false
        activeCascadeId = cascadeId
        _isInCall.value = true
        _callState.value = VoiceCallState.CONNECTING
        _durationSeconds.value = 0
        _isMicMuted.value = false
        _isSpeakerMuted.value = false
        _isAgentSpeaking.value = false
        _liveTranscriptText.value = ""
        _soundLevels.value = List(18) { 0.12f }

        synchronized(jitterLock) {
            jitterFlushJob?.cancel()
            jitterFlushJob = null
            jitterBuffer.clear()
            jitterBufferedBytes = 0
            isJitterBuffering = true
        }

        if (!setupAudioPipeline()) {
            _callState.value = VoiceCallState.FAILED
            _failureEvents.tryEmit(VoiceFailureEvent())
            endCall()
            return false
        }

        connectWebSocket(baseUrl, cascadeId, modelIdOrEnum, deviceToken)
        startDurationTimer()
        return true
    }

    fun endCall() {
        if (!_isInCall.value &&
            _callState.value == VoiceCallState.IDLE &&
            !audioPipelineActive &&
            webSocket == null &&
            audioRecord == null &&
            audioTrack == null &&
            echoCanceler == null &&
            noiseSuppressor == null &&
            durationJob == null &&
            transcriptClearJob == null &&
            agentSpeakingDecayJob == null &&
            micCaptureJob == null
        ) {
            return
        }
        isIntentionallyClosed = true
        isSocketReady = false

        durationJob?.cancel()
        durationJob = null
        transcriptClearJob?.cancel()
        transcriptClearJob = null
        agentSpeakingDecayJob?.cancel()
        agentSpeakingDecayJob = null
        micCaptureJob?.cancel()
        micCaptureJob = null

        try {
            webSocket?.close(1000, "User hang up")
        } catch (_: Exception) {}
        webSocket = null

        teardownAudioPipeline()

        _isInCall.value = false
        _isAgentSpeaking.value = false
        _liveTranscriptText.value = ""
        _soundLevels.value = List(18) { 0.12f }

        synchronized(jitterLock) {
            jitterFlushJob?.cancel()
            jitterFlushJob = null
            jitterBuffer.clear()
            jitterBufferedBytes = 0
            isJitterBuffering = true
        }
        _callState.value = VoiceCallState.IDLE
        activeCascadeId = ""
    }

    fun toggleMicMute() {
        _isMicMuted.value = !_isMicMuted.value
    }

    fun toggleSpeakerMute() {
        val next = !_isSpeakerMuted.value
        _isSpeakerMuted.value = next
        try {
            audioTrack?.setVolume(if (next) 0f else 1f)
        } catch (_: Exception) {}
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

    private fun hasExternalAudioOutput(audioManager: AudioManager): Boolean {
        val devices = audioManager.getDevices(AudioManager.GET_DEVICES_OUTPUTS)
        return devices.any { dev ->
            when (dev.type) {
                android.media.AudioDeviceInfo.TYPE_WIRED_HEADSET,
                android.media.AudioDeviceInfo.TYPE_WIRED_HEADPHONES,
                android.media.AudioDeviceInfo.TYPE_BLUETOOTH_SCO,
                android.media.AudioDeviceInfo.TYPE_BLUETOOTH_A2DP,
                android.media.AudioDeviceInfo.TYPE_USB_HEADSET,
                android.media.AudioDeviceInfo.TYPE_USB_DEVICE -> true
                else -> {
                    val isHearingAid = android.os.Build.VERSION.SDK_INT >= android.os.Build.VERSION_CODES.P &&
                        dev.type == android.media.AudioDeviceInfo.TYPE_HEARING_AID
                    val isBleAudio = android.os.Build.VERSION.SDK_INT >= android.os.Build.VERSION_CODES.S && (
                        dev.type == android.media.AudioDeviceInfo.TYPE_BLE_HEADSET ||
                            dev.type == android.media.AudioDeviceInfo.TYPE_BLE_SPEAKER ||
                            dev.type == android.media.AudioDeviceInfo.TYPE_BLE_BROADCAST
                        )
                    isHearingAid || isBleAudio
                }
            }
        }
    }

    @SuppressLint("MissingPermission")
    private fun setupAudioPipeline(): Boolean {
        return try {
            audioPipelineActive = true
            val audioManager = context.getSystemService(Context.AUDIO_SERVICE) as? AudioManager
            audioManager?.mode = AudioManager.MODE_IN_COMMUNICATION
            val externalConnected = audioManager?.let { hasExternalAudioOutput(it) } == true
            @Suppress("DEPRECATION")
            audioManager?.isSpeakerphoneOn = !externalConnected

            val minInBuf = AudioRecord.getMinBufferSize(
                MIC_SAMPLE_RATE,
                AudioFormat.CHANNEL_IN_MONO,
                AudioFormat.ENCODING_PCM_16BIT
            ).coerceAtLeast(CHUNK_BYTES * 4)

            val record = AudioRecord(
                MediaRecorder.AudioSource.VOICE_COMMUNICATION,
                MIC_SAMPLE_RATE,
                AudioFormat.CHANNEL_IN_MONO,
                AudioFormat.ENCODING_PCM_16BIT,
                minInBuf
            )
            if (record.state != AudioRecord.STATE_INITIALIZED) {
                record.release()
                return false
            }

            if (AcousticEchoCanceler.isAvailable()) {
                echoCanceler = AcousticEchoCanceler.create(record.audioSessionId)?.apply { enabled = true }
            }
            if (NoiseSuppressor.isAvailable()) {
                noiseSuppressor = NoiseSuppressor.create(record.audioSessionId)?.apply { enabled = true }
            }

            val minOutBuf = AudioTrack.getMinBufferSize(
                PLAYBACK_SAMPLE_RATE,
                AudioFormat.CHANNEL_OUT_MONO,
                AudioFormat.ENCODING_PCM_16BIT
            ).coerceAtLeast(PLAYBACK_SAMPLE_RATE * 2 / 2) // 500ms headroom for jitter tolerance

            val track = AudioTrack.Builder()
                .setAudioAttributes(
                    AudioAttributes.Builder()
                        .setUsage(AudioAttributes.USAGE_VOICE_COMMUNICATION)
                        .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
                        .build()
                )
                .setAudioFormat(
                    AudioFormat.Builder()
                        .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
                        .setSampleRate(PLAYBACK_SAMPLE_RATE)
                        .setChannelMask(AudioFormat.CHANNEL_OUT_MONO)
                        .build()
                )
                .setBufferSizeInBytes(minOutBuf)
                .setTransferMode(AudioTrack.MODE_STREAM)
                .build()

            track.setVolume(if (_isSpeakerMuted.value) 0f else 1f)
            track.play()
            record.startRecording()

            audioRecord = record
            audioTrack = track

            startMicCaptureLoop(record)
            true
        } catch (e: Exception) {
            Log.e("VoiceCallManager", "Audio pipeline setup failed", e)
            teardownAudioPipeline()
            false
        }
    }

    private fun startMicCaptureLoop(record: AudioRecord) {
        micCaptureJob?.cancel()
        micCaptureJob = ioScope.launch {
            val frameBuf = ByteArray(CHUNK_BYTES)
            val silenceBuf = ByteArray(CHUNK_BYTES)
            while (isActive && _isInCall.value) {
                var offset = 0
                while (offset < CHUNK_BYTES && isActive && _isInCall.value) {
                    val read = record.read(frameBuf, offset, CHUNK_BYTES - offset)
                    if (read <= 0) break
                    offset += read
                }
                if (offset < CHUNK_BYTES || !_isInCall.value) continue

                val muted = _isMicMuted.value
                if (!_isAgentSpeaking.value) {
                    val level = if (muted) 0.10f else computePcm16Rms(frameBuf).coerceIn(0.12f, 1.0f)
                    pushSoundLevel(level)
                }

                if (isSocketReady) {
                    val payload = if (muted) silenceBuf else frameBuf
                    val protoFrame = encodeMicAudioFrame(payload)
                    webSocket?.send(protoFrame.toByteString())
                }
            }
        }
    }

    private fun teardownAudioPipeline() {
        try {
            echoCanceler?.release()
        } catch (_: Exception) {}
        echoCanceler = null

        try {
            noiseSuppressor?.release()
        } catch (_: Exception) {}
        noiseSuppressor = null

        try {
            audioRecord?.stop()
        } catch (_: Exception) {}
        try {
            audioRecord?.release()
        } catch (_: Exception) {}
        audioRecord = null

        try {
            audioTrack?.pause()
            audioTrack?.flush()
            audioTrack?.release()
        } catch (_: Exception) {}
        audioTrack = null

        if (audioPipelineActive) {
            audioPipelineActive = false
            try {
                val audioManager = context.getSystemService(Context.AUDIO_SERVICE) as? AudioManager
                audioManager?.mode = AudioManager.MODE_NORMAL
            } catch (_: Exception) {}
        }
    }

    private fun connectWebSocket(
        baseUrl: String,
        cascadeId: String,
        modelIdOrEnum: String?,
        deviceToken: String?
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

        val reqBuilder = Request.Builder()
            .url(wsUrl)
            .header("Sec-WebSocket-Protocol", "jetski-voice-proto")

        val token = deviceToken?.takeIf { it.isNotBlank() }
        if (token != null) {
            reqBuilder.header("Authorization", "Bearer $token")
            reqBuilder.header("x-device-token", token)
        }

        webSocket = E2eeWebSocketHelper.openWebSocket(client, reqBuilder.build(), prefs, object : WebSocketListener() {
            override fun onOpen(webSocket: WebSocket, response: Response) {
                isSocketReady = true
                if (_callState.value == VoiceCallState.CONNECTING) {
                    _callState.value = VoiceCallState.LISTENING
                }
                if (_playbackSpeed.value != 1.0) {
                    sendSettingsUpdate(planModel = null, playbackSpeed = _playbackSpeed.value)
                }
            }

            override fun onMessage(webSocket: WebSocket, bytes: ByteString) {
                handleServerProtobufFrame(bytes.toByteArray())
            }

            override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                webSocket.close(1000, null)
                if (!isIntentionallyClosed) {
                    scope.launch {
                        _failureEvents.tryEmit(VoiceFailureEvent())
                        endCall()
                    }
                }
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                Log.w("VoiceCallManager", "Voice WS failure: ${t.message}")
                if (!isIntentionallyClosed) {
                    scope.launch {
                        _callState.value = VoiceCallState.FAILED
                        _failureEvents.tryEmit(VoiceFailureEvent())
                        endCall()
                    }
                }
            }
        })
    }

    private fun enqueuePcm24k(pcmBytes: ByteArray) {
        if (pcmBytes.isEmpty()) return
        val level = computePcm16Rms(pcmBytes, gain = 4.5f).coerceIn(0.16f, 1.0f)
        _isAgentSpeaking.value = true
        pushSoundLevel(level)

        synchronized(jitterLock) {
            if (isJitterBuffering) {
                jitterBuffer.add(pcmBytes)
                jitterBufferedBytes += pcmBytes.size

                if (jitterFlushJob == null) {
                    jitterFlushJob = scope.launch {
                        delay(JITTER_TIMEOUT_MS)
                        synchronized(jitterLock) {
                            flushJitterBufferLocked()
                        }
                    }
                }

                if (jitterBufferedBytes >= MIN_JITTER_BYTES) {
                    jitterFlushJob?.cancel()
                    jitterFlushJob = null
                    flushJitterBufferLocked()
                }
            } else {
                try {
                    audioTrack?.write(pcmBytes, 0, pcmBytes.size)
                } catch (_: Exception) {}
            }
        }

        agentSpeakingDecayJob?.cancel()
        agentSpeakingDecayJob = scope.launch {
            delay(320)
            synchronized(jitterLock) {
                isJitterBuffering = true
            }
            _isAgentSpeaking.value = false
        }
    }

    private fun flushJitterBufferLocked() {
        jitterFlushJob?.cancel()
        jitterFlushJob = null
        isJitterBuffering = false

        for (chunk in jitterBuffer) {
            try {
                audioTrack?.write(chunk, 0, chunk.size)
            } catch (_: Exception) {}
        }
        jitterBuffer.clear()
        jitterBufferedBytes = 0
    }

    private fun clearPlaybackQueue() {
        synchronized(jitterLock) {
            jitterFlushJob?.cancel()
            jitterFlushJob = null
            jitterBuffer.clear()
            jitterBufferedBytes = 0
            isJitterBuffering = true
        }
        try {
            audioTrack?.pause()
            audioTrack?.flush()
            audioTrack?.play()
        } catch (_: Exception) {}
        _isAgentSpeaking.value = false
    }

    private fun pushSoundLevel(level: Float) {
        val next = _soundLevels.value.toMutableList()
        if (next.isNotEmpty()) {
            next.removeAt(0)
        }
        next.add(level)
        _soundLevels.value = next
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

    private fun updateLiveTranscript(text: String, role: VoiceTranscriptRole) {
        val trimmed = text.trim()
        if (trimmed.isEmpty()) return
        val normalized = VoiceTranscriptCleaner.normalizeCJKSpacing(trimmed)
        _liveTranscriptRole.value = role
        _liveTranscriptText.value = normalized
        transcriptClearJob?.cancel()
        transcriptClearJob = scope.launch {
            delay(3200)
            _liveTranscriptText.value = ""
        }
    }

    // Protobuf wire helpers

    private fun encodeMicAudioFrame(pcmBytes: ByteArray): ByteArray {
        val out = ByteArrayOutputStream(pcmBytes.size + 5)
        out.write(0x12) // field 2, length-delimited
        writeVarint(pcmBytes.size.toLong(), out)
        out.write(pcmBytes)
        return out.toByteArray()
    }

    private fun sendSettingsUpdate(planModel: Int?, playbackSpeed: Double?) {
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
        webSocket?.send(outer.toByteArray().toByteString())
    }

    private fun writeVarint(value: Long, out: ByteArrayOutputStream) {
        var v = value
        while ((v and -0x80L) != 0L) {
            out.write(((v.toInt() and 0x7F) or 0x80))
            v = v ushr 7
        }
        out.write(v.toInt() and 0x7F)
    }

    private fun handleServerProtobufFrame(bytes: ByteArray) {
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
                    val len = readVarint(bytes, idx)?.toInt() ?: return
                    if (len < 0 || idx[0] + len > bytes.size) return
                    val slice = bytes.copyOfRange(idx[0], idx[0] + len)
                    idx[0] += len

                    when (fieldNumber) {
                        1 -> enqueuePcm24k(slice)
                        2 -> handleSessionStatus(slice)
                        7 -> extractFirstStringField(slice)?.let {
                            updateLiveTranscript(it, VoiceTranscriptRole.AI)
                        }
                        8 -> extractFirstStringField(slice)?.let {
                            updateLiveTranscript(it, VoiceTranscriptRole.USER)
                        }
                        9 -> clearPlaybackQueue()
                        11 -> extractFirstStringField(slice)?.let {
                            Log.d("VoiceCallManager", "AskQuestion progress: $it")
                        }
                    }
                }
                else -> return
            }
        }
    }

    private fun handleSessionStatus(bytes: ByteArray) {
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
                    val len = readVarint(bytes, idx)?.toInt() ?: return
                    if (len < 0 || idx[0] + len > bytes.size) return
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

        if (returnedCascadeId.isNotEmpty() && returnedCascadeId != activeCascadeId) {
            activeCascadeId = returnedCascadeId
            scope.launch { onCascadeBound?.invoke(returnedCascadeId) }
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
                scope.launch { endCall() }
            }
            5 -> {
                // Prevent a trailing WebSocket close frame from emitting a second generic failure event.
                isIntentionallyClosed = true
                scope.launch {
                    _callState.value = VoiceCallState.FAILED
                    _failureEvents.tryEmit(VoiceFailureEvent(reasonCode = failureReason, message = messageText))
                    endCall()
                }
            }
        }
    }

    private fun extractFirstStringField(bytes: ByteArray): String? {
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
                    val len = readVarint(bytes, idx)?.toInt() ?: return null
                    if (len < 0 || idx[0] + len > bytes.size) return null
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

    private fun readVarint(bytes: ByteArray, idx: IntArray): Long? {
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
}
