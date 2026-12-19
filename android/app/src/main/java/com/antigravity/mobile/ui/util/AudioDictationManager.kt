package com.antigravity.mobile.ui.util

import com.antigravity.mobile.ui.util.loc
import android.annotation.SuppressLint
import android.content.Context
import android.media.AudioAttributes
import android.media.AudioFocusRequest
import android.media.AudioFormat
import android.media.AudioManager
import android.media.AudioRecord
import android.media.MediaPlayer
import android.media.MediaRecorder
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import android.util.Log
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.synthesizeNarrationAudio
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import java.util.concurrent.atomic.AtomicBoolean
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okio.ByteString.Companion.toByteString
import org.json.JSONObject
import java.io.File
import java.net.URLEncoder
import java.util.Locale

enum class DictationTriggerSource {
    NONE,
    VOICE_BUTTON,
    INPUT_BOX,
    INLINE_MIC
}

class AudioDictationManager(private val apiClient: ApiClient) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val mainHandler = Handler(Looper.getMainLooper())
    private val stateLock = Any()
    private var audioRecord: AudioRecord? = null
    private var audioRecordReleased = AtomicBoolean(true)
    private var captureJob: Job? = null
    private var finalizeJob: Job? = null
    private var webSocket: WebSocket? = null
    private var finalizationDeferred: CompletableDeferred<String>? = null
    private var onTranscriptCallback: ((String) -> Unit)? = null
    @Volatile private var sessionGeneration: Long = 0L
    @Volatile private var isDisposed: Boolean = false

    private fun runOnMain(block: () -> Unit) {
        if (Looper.myLooper() == Looper.getMainLooper()) {
            block()
        } else {
            mainHandler.post(block)
        }
    }

    private val _isDictating = MutableStateFlow(false)
    val isDictating: StateFlow<Boolean> = _isDictating.asStateFlow()

    private val _isFinalizing = MutableStateFlow(false)
    val isFinalizing: StateFlow<Boolean> = _isFinalizing.asStateFlow()

    private val _triggerSource = MutableStateFlow(DictationTriggerSource.NONE)
    val triggerSource: StateFlow<DictationTriggerSource> = _triggerSource.asStateFlow()

    private val _isHoldToTalkActive = MutableStateFlow(false)
    val isHoldToTalkActive: StateFlow<Boolean> = _isHoldToTalkActive.asStateFlow()

    private val _isCancellingHold = MutableStateFlow(false)
    val isCancellingHold: StateFlow<Boolean> = _isCancellingHold.asStateFlow()

    fun setCancellingHold(cancelling: Boolean) {
        if (_isCancellingHold.value != cancelling) {
            _isCancellingHold.value = cancelling
        }
    }

    private var initialRawText: String = ""
    private var committedText: String = ""
    private var currentInterim: String = ""
    @Volatile var didReceiveTranscriptInSession: Boolean = false
        private set

    val currentMergedText: String
        get() = synchronized(stateLock) { joinText(committedText, currentInterim) }

    @SuppressLint("MissingPermission")
    fun start(
        cascadeId: String,
        initialText: String = "",
        triggerSource: DictationTriggerSource = DictationTriggerSource.VOICE_BUTTON,
        isHoldToTalk: Boolean = false,
        onTranscriptUpdate: (String) -> Unit,
        onError: (String) -> Unit
    ) {
        if (isDisposed || !scope.isActive) return
        if (_isDictating.value) return
        if (_isFinalizing.value) {
            forceCleanup(flushInterim = true)
        }
        val gen = synchronized(stateLock) {
            sessionGeneration += 1L
            initialRawText = initialText
            committedText = initialText.trim()
            currentInterim = ""
            didReceiveTranscriptInSession = false
            onTranscriptCallback = onTranscriptUpdate
            finalizationDeferred = null
            sessionGeneration
        }
        val base = apiClient.currentBaseUrl ?: run {
            onError("未配置网关地址".loc)
            return
        }
        val wsBase = base.replaceFirst("https://", "wss://").replaceFirst("http://", "ws://").trimEnd('/')
        val wsUrl = "$wsBase/gateway/audio/dictate?cascadeId=${URLEncoder.encode(cascadeId, "UTF-8")}&mimeType=${URLEncoder.encode("audio/pcm;rate=16000", "UTF-8")}&supportsReplace=1"

        val sampleRate = 16000
        val minBuf = AudioRecord.getMinBufferSize(
            sampleRate,
            AudioFormat.CHANNEL_IN_MONO,
            AudioFormat.ENCODING_PCM_16BIT
        ).coerceAtLeast(3200)

        val record = try {
            AudioRecord(
                MediaRecorder.AudioSource.MIC,
                sampleRate,
                AudioFormat.CHANNEL_IN_MONO,
                AudioFormat.ENCODING_PCM_16BIT,
                minBuf * 2
            )
        } catch (e: Exception) {
            onError("无法访问麦克风: %s".loc(e.message.orEmpty()))
            return
        }

        if (record.state != AudioRecord.STATE_INITIALIZED) {
            record.release()
            onError("麦克风初始化失败".loc)
            return
        }

        val releasedFlag = AtomicBoolean(false)
        synchronized(stateLock) {
            audioRecord = record
            audioRecordReleased = releasedFlag
        }
        _triggerSource.value = triggerSource
        _isHoldToTalkActive.value = isHoldToTalk
        _isCancellingHold.value = false
        _isDictating.value = true
        _isFinalizing.value = false

        val req = try {
            apiClient.buildAuthorizedRequest(wsUrl).build()
        } catch (e: Exception) {
            forceCleanup(flushInterim = false, expectedGen = gen)
            onError("无法连接语音听写: %s".loc(e.message.orEmpty()))
            return
        }
        val openedWs = apiClient.openWebSocket(req, object : WebSocketListener() {
            override fun onMessage(webSocket: WebSocket, text: String) {
                if (gen != sessionGeneration) return
                try {
                    val obj = JSONObject(text)
                    val err = obj.optString("error")
                    if (err.isNotBlank()) {
                        runOnMain {
                            if (!isDisposed && gen == sessionGeneration) onError(err)
                        }
                        forceCleanup(flushInterim = true, expectedGen = gen)
                        return
                    }
                    val msgType = obj.optString("type")
                    val t = obj.optString("text")
                        .ifBlank { obj.optString("transcript") }
                        .ifBlank { obj.optJSONObject("transcription")?.optString("text").orEmpty() }
                        .ifBlank { obj.optJSONObject("update")?.optString("text").orEmpty() }
                    val isFinal = obj.optBoolean("isFinal", false) ||
                        (obj.optJSONObject("transcription")?.optBoolean("isFinal", false) ?: false)
                    val isReplace = obj.optBoolean("replace", false) ||
                        (obj.optJSONObject("transcription")?.optBoolean("replace", false) ?: false)
                    if (t.isNotBlank()) {
                        val merged = synchronized(stateLock) {
                            if (gen != sessionGeneration) return
                            didReceiveTranscriptInSession = true
                            when {
                                isReplace -> {
                                    // Whole-utterance refined transcript: keep pre-existing draft, replace only new speech.
                                    committedText = joinText(initialRawText.trim(), t)
                                    currentInterim = ""
                                    committedText
                                }
                                isFinal -> {
                                    committedText = joinText(committedText, t)
                                    currentInterim = ""
                                    committedText
                                }
                                else -> {
                                    currentInterim = t
                                    joinText(committedText, currentInterim)
                                }
                            }
                        }
                        runOnMain {
                            if (!isDisposed && gen == sessionGeneration) onTranscriptUpdate(merged)
                        }
                    }
                    if (msgType.equals("complete", ignoreCase = true)) {
                        forceCleanup(flushInterim = true, expectedGen = gen)
                    }
                } catch (_: Exception) {}
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                if (gen != sessionGeneration) return
                forceCleanup(flushInterim = true, expectedGen = gen)
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                if (gen != sessionGeneration) return
                Log.w("Dictation", "WS failed: ${t.message}")
                val wasDictating = _isDictating.value
                forceCleanup(flushInterim = true, expectedGen = gen)
                if (wasDictating) {
                    runOnMain {
                        if (!isDisposed && gen == sessionGeneration) onError("语音识别连接中断".loc)
                    }
                }
            }
        })
        synchronized(stateLock) {
            if (gen == sessionGeneration) {
                webSocket = openedWs
            } else {
                runCatching { openedWs.close(1000, "stale") }
            }
        }

        try {
            record.startRecording()
        } catch (e: Exception) {
            onError("启动录音失败: %s".loc(e.message.orEmpty()))
            forceCleanup(flushInterim = false, expectedGen = gen)
            return
        }

        val job = scope.launch {
            val buf = ByteArray(3200)
            try {
                while (isActive && _isDictating.value && gen == sessionGeneration) {
                    val read = try {
                        record.read(buf, 0, buf.size)
                    } catch (_: Exception) {
                        break
                    }
                    if (read > 0) {
                        val ws = synchronized(stateLock) { webSocket }
                        ws?.send(buf.toByteString(0, read))
                    } else if (read < 0) {
                        break
                    }
                }
            } finally {
                // Release native AudioRecord only after read() has exited to avoid native read/release races.
                if (releasedFlag.compareAndSet(false, true)) {
                    runCatching { record.stop() }
                    runCatching { record.release() }
                }
            }
        }
        synchronized(stateLock) {
            if (gen == sessionGeneration) {
                captureJob = job
            } else {
                job.cancel()
            }
        }
    }

    private fun stopAudioCaptureOnly() {
        _isDictating.value = false
        _isHoldToTalkActive.value = false
        _isCancellingHold.value = false
        val rec: AudioRecord?
        val releasedFlag: AtomicBoolean
        val job: Job?
        synchronized(stateLock) {
            rec = audioRecord
            audioRecord = null
            releasedFlag = audioRecordReleased
            job = captureJob
            captureJob = null
        }
        job?.cancel()
        // Calling stop() unblocks any in-flight AudioRecord.read(); release() runs once after read exits.
        if (rec != null) {
            runCatching { rec.stop() }
            if (job == null || job.isCompleted) {
                if (releasedFlag.compareAndSet(false, true)) {
                    runCatching { rec.release() }
                }
            }
        }
    }

    private fun forceCleanup(flushInterim: Boolean, expectedGen: Long? = null): String {
        val wsToClose: WebSocket?
        val deferredToComplete: CompletableDeferred<String>?
        val callback: ((String) -> Unit)?
        val finalText: String
        synchronized(stateLock) {
            if (expectedGen != null && expectedGen != sessionGeneration) {
                return joinText(committedText, currentInterim)
            }
            if (flushInterim && currentInterim.isNotBlank()) {
                committedText = joinText(committedText, currentInterim)
                currentInterim = ""
            }
            finalText = joinText(committedText, currentInterim)
            callback = if (flushInterim) onTranscriptCallback else null
            wsToClose = webSocket
            webSocket = null
            deferredToComplete = finalizationDeferred
            finalizationDeferred = null
        }
        stopAudioCaptureOnly()
        finalizeJob?.cancel()
        finalizeJob = null
        _isFinalizing.value = false
        _triggerSource.value = DictationTriggerSource.NONE
        _isHoldToTalkActive.value = false
        _isCancellingHold.value = false
        try {
            wsToClose?.close(1000, "done")
        } catch (_: Exception) {}
        if (flushInterim && finalText.isNotBlank() && callback != null && !isDisposed) {
            runOnMain {
                if (!isDisposed) callback.invoke(finalText)
            }
        }
        deferredToComplete?.complete(finalText)
        return finalText
    }

    fun dispose() {
        isDisposed = true
        forceCleanup(flushInterim = false)
        synchronized(stateLock) {
            onTranscriptCallback = null
        }
        scope.cancel()
    }

    fun cancel() {
        val restoreText: String
        val callback: ((String) -> Unit)?
        val wsToClose: WebSocket?
        val deferredToComplete: CompletableDeferred<String>?
        synchronized(stateLock) {
            sessionGeneration += 1L
            restoreText = initialRawText
            committedText = restoreText.trim()
            currentInterim = ""
            callback = onTranscriptCallback
            wsToClose = webSocket
            webSocket = null
            deferredToComplete = finalizationDeferred
            finalizationDeferred = null
        }
        stopAudioCaptureOnly()
        finalizeJob?.cancel()
        finalizeJob = null
        _isFinalizing.value = false
        _triggerSource.value = DictationTriggerSource.NONE
        _isHoldToTalkActive.value = false
        _isCancellingHold.value = false
        try {
            wsToClose?.close(1000, "cancelled")
        } catch (_: Exception) {}
        if (callback != null && !isDisposed) {
            runOnMain {
                if (!isDisposed) callback.invoke(restoreText)
            }
        }
        deferredToComplete?.complete(restoreText)
    }

    fun stop() {
        if (!_isDictating.value && !_isFinalizing.value && audioRecord == null && webSocket == null) return
        val gen = sessionGeneration
        stopAudioCaptureOnly()
        val ws = synchronized(stateLock) { webSocket }
        if (ws == null) {
            forceCleanup(flushInterim = true, expectedGen = gen)
            return
        }
        _isFinalizing.value = true
        synchronized(stateLock) {
            if (finalizationDeferred == null || finalizationDeferred?.isCompleted == true) {
                finalizationDeferred = CompletableDeferred()
            }
        }
        try {
            ws.send("""{"type":"end"}""")
        } catch (_: Exception) {
            forceCleanup(flushInterim = true, expectedGen = gen)
            return
        }
        finalizeJob?.cancel()
        finalizeJob = scope.launch {
            // Allow up to 12s after `end` for custom OpenAI-compatible STT endpoints (e.g., local SenseVoice / Whisper) to flush the final transcript.
            // Native dictation still closes immediately upon receiving `complete` or `error`.
            delay(12_000L)
            forceCleanup(flushInterim = true, expectedGen = gen)
        }
    }

    suspend fun stopAndFlush(timeoutMs: Long = 12_000L): String {
        if (!_isDictating.value && !_isFinalizing.value && webSocket == null) {
            return currentMergedText
        }
        val gen = sessionGeneration
        if (_isDictating.value) {
            stop()
        }
        val deferred = synchronized(stateLock) { finalizationDeferred }
        if (deferred != null) {
            val res = withTimeoutOrNull(timeoutMs) { deferred.await() }
            if (res != null) return res
        }
        return forceCleanup(flushInterim = true, expectedGen = gen)
    }

    private fun joinText(base: String, append: String): String {
        val b = base.trim()
        val a = append.trim()
        if (b.isEmpty()) return a
        if (a.isEmpty()) return b
        if (base.endsWith(" ") || base.endsWith("\n") || append.startsWith(" ")) return "$base$append"
        val lastB = b.last()
        val firstA = a.first()
        return if (isCJK(lastB) || isCJK(firstA)) "$b$a" else "$b $a"
    }

    private fun isCJK(c: Char): Boolean {
        val code = c.code
        return (code in 0x4E00..0x9FFF) ||
            (code in 0x3400..0x4DBF) ||
            (code in 0x3000..0x303F) ||
            (code in 0x3040..0x309F) ||
            (code in 0x30A0..0x30FF) ||
            (code in 0xFF00..0xFFEF)
    }
}

class NarrationAudioPlayer(private val context: Context, private val apiClient: ApiClient?) {
    private val appContext = context.applicationContext
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private var mediaPlayer: MediaPlayer? = null
    private var currentTempFile: File? = null
    private var tts: TextToSpeech? = null
    private var playJob: Job? = null
    private var duckFocusRequest: AudioFocusRequest? = null
    private var activeOnFinished: (() -> Unit)? = null
    @Volatile private var playGeneration: Long = 0L

    private val assistantAttributes: AudioAttributes by lazy {
        AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_ASSISTANT)
            .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
            .build()
    }

    private val _isPlaying = MutableStateFlow(false)
    val isPlaying: StateFlow<Boolean> = _isPlaying.asStateFlow()

    private val _statusLabel = MutableStateFlow("")
    val statusLabel: StateFlow<String> = _statusLabel.asStateFlow()

    fun play(text: String, duckOthers: Boolean = false, onFinished: (() -> Unit)? = null) {
        val cleaned = text.trim()
        if (cleaned.isEmpty()) {
            onFinished?.invoke()
            return
        }
        stop()
        val gen = ++playGeneration
        activeOnFinished = onFinished
        _isPlaying.value = true
        _statusLabel.value = "正在合成语音…".loc
        if (duckOthers) {
            requestDuckAudioFocus()
        }
        playJob = scope.launch {
            val client = apiClient
            val res = if (client != null) {
                client.synthesizeNarrationAudio(cleaned)
            } else {
                Result.failure(IllegalStateException("No ApiClient"))
            }
            if (gen != playGeneration) return@launch
            res.onSuccess { bytes ->
                var tmpFile: File? = null
                var mp: MediaPlayer? = null
                try {
                    val prepared = withContext(Dispatchers.IO) {
                        val file = File.createTempFile("narration_", ".m4a", appContext.cacheDir)
                        var player: MediaPlayer? = null
                        try {
                            file.writeBytes(bytes)
                            player = MediaPlayer().apply {
                                if (duckOthers) {
                                    setAudioAttributes(assistantAttributes)
                                }
                                setDataSource(file.absolutePath)
                                prepare()
                            }
                            if (gen != playGeneration || !currentCoroutineContext().isActive) {
                                runCatching { player.release() }
                                runCatching { file.delete() }
                                null
                            } else {
                                file to player
                            }
                        } catch (t: Throwable) {
                            runCatching { player?.release() }
                            runCatching { file.delete() }
                            throw t
                        }
                    } ?: return@launch
                    tmpFile = prepared.first
                    mp = prepared.second
                    if (gen != playGeneration) {
                        runCatching { mp.release() }
                        withContext(NonCancellable + Dispatchers.IO) { runCatching { tmpFile.delete() } }
                        return@launch
                    }
                    mp.setOnCompletionListener {
                        if (gen == playGeneration) stop()
                    }
                    mp.setOnErrorListener { _, _, _ ->
                        if (gen == playGeneration) {
                            releaseMediaOnly()
                            speakWithSystemTts(cleaned, gen, duckOthers)
                        }
                        true
                    }
                    currentTempFile = tmpFile
                    mediaPlayer = mp
                    mp.start()
                    _statusLabel.value = "语音播报中".loc
                } catch (ce: CancellationException) {
                    runCatching { mp?.release() }
                    val orphanFile = tmpFile
                    if (orphanFile != null) {
                        withContext(NonCancellable + Dispatchers.IO) { runCatching { orphanFile.delete() } }
                    }
                    throw ce
                } catch (_: Exception) {
                    runCatching { mp?.release() }
                    val orphanFile = tmpFile
                    if (orphanFile != null) {
                        withContext(NonCancellable + Dispatchers.IO) { runCatching { orphanFile.delete() } }
                    }
                    if (gen == playGeneration) {
                        speakWithSystemTts(cleaned, gen, duckOthers)
                    }
                }
            }.onFailure {
                if (gen == playGeneration) {
                    speakWithSystemTts(cleaned, gen, duckOthers)
                }
            }
        }
    }

    private fun requestDuckAudioFocus() {
        val am = appContext.getSystemService(Context.AUDIO_SERVICE) as? AudioManager ?: return
        abandonDuckAudioFocus()
        try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                val req = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN_TRANSIENT_MAY_DUCK)
                    .setAudioAttributes(assistantAttributes)
                    .setAcceptsDelayedFocusGain(false)
                    .setWillPauseWhenDucked(false)
                    .build()
                am.requestAudioFocus(req)
                duckFocusRequest = req
            } else {
                @Suppress("DEPRECATION")
                am.requestAudioFocus(null, AudioManager.STREAM_MUSIC, AudioManager.AUDIOFOCUS_GAIN_TRANSIENT_MAY_DUCK)
            }
        } catch (_: Exception) {}
    }

    private fun abandonDuckAudioFocus() {
        val am = appContext.getSystemService(Context.AUDIO_SERVICE) as? AudioManager ?: return
        try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                duckFocusRequest?.let { am.abandonAudioFocusRequest(it) }
                duckFocusRequest = null
            } else {
                @Suppress("DEPRECATION")
                am.abandonAudioFocus(null)
            }
        } catch (_: Exception) {
            duckFocusRequest = null
        }
    }

    private fun releaseMediaOnly() {
        val mp = mediaPlayer
        mediaPlayer = null
        val tmp = currentTempFile
        currentTempFile = null
        runCatching { mp?.stop() }
        runCatching { mp?.release() }
        if (tmp != null) {
            if (scope.isActive) {
                scope.launch(Dispatchers.IO) { runCatching { tmp.delete() } }
            } else {
                runCatching { tmp.delete() }
            }
        }
    }

    private fun speakWithSystemTts(text: String, expectedGen: Long, duckOthers: Boolean = false) {
        if (expectedGen != playGeneration) return
        _statusLabel.value = "系统朗读中".loc
        var engine: TextToSpeech? = null
        engine = TextToSpeech(appContext) { status ->
            if (expectedGen != playGeneration) {
                runCatching { engine?.stop() }
                runCatching { engine?.shutdown() }
                return@TextToSpeech
            }
            if (status == TextToSpeech.SUCCESS) {
                if (duckOthers) {
                    runCatching { engine?.setAudioAttributes(assistantAttributes) }
                }
                engine?.setOnUtteranceProgressListener(object : UtteranceProgressListener() {
                    override fun onStart(utteranceId: String?) = Unit
                    override fun onDone(utteranceId: String?) {
                        scope.launch {
                            if (expectedGen == playGeneration) stop()
                        }
                    }
                    @Deprecated("Deprecated in Java")
                    override fun onError(utteranceId: String?) {
                        scope.launch {
                            if (expectedGen == playGeneration) stop()
                        }
                    }
                    override fun onError(utteranceId: String?, errorCode: Int) {
                        scope.launch {
                            if (expectedGen == playGeneration) stop()
                        }
                    }
                })
                engine?.language = when (L10n.currentLang) {
                    L10n.AppLang.ZH -> Locale.SIMPLIFIED_CHINESE
                    L10n.AppLang.ZH_HANT -> Locale.TRADITIONAL_CHINESE
                    L10n.AppLang.JA -> Locale.JAPANESE
                    L10n.AppLang.TR -> Locale.forLanguageTag("tr-TR")
                    L10n.AppLang.VI -> Locale.forLanguageTag("vi-VN")
                    L10n.AppLang.KO -> Locale.KOREA
                    L10n.AppLang.PT_BR -> Locale.forLanguageTag("pt-BR")
                    L10n.AppLang.RU -> Locale.forLanguageTag("ru-RU")
                    L10n.AppLang.ES -> Locale.forLanguageTag("es")
                    L10n.AppLang.DE -> Locale.GERMANY
                    L10n.AppLang.FR -> Locale.FRANCE
                    L10n.AppLang.ID -> Locale.forLanguageTag("id-ID")
                    L10n.AppLang.TH -> Locale.forLanguageTag("th-TH")
                    L10n.AppLang.IT -> Locale.ITALY
                    L10n.AppLang.PL -> Locale.forLanguageTag("pl-PL")
                    L10n.AppLang.AR -> Locale.forLanguageTag("ar")
                    L10n.AppLang.UK -> Locale.forLanguageTag("uk-UA")
                    L10n.AppLang.HE -> Locale.forLanguageTag("he-IL")
                    L10n.AppLang.MS -> Locale.forLanguageTag("ms-MY")
                    L10n.AppLang.EN -> Locale.US
                }
                engine?.speak(text, TextToSpeech.QUEUE_FLUSH, null, "narration_$expectedGen")
            } else {
                scope.launch {
                    if (expectedGen == playGeneration) stop()
                }
            }
        }
        tts = engine
    }

    fun stop() {
        playGeneration += 1L
        playJob?.cancel()
        playJob = null
        releaseMediaOnly()
        try {
            tts?.stop()
            tts?.shutdown()
        } catch (_: Exception) {}
        tts = null
        abandonDuckAudioFocus()
        _isPlaying.value = false
        _statusLabel.value = ""
        val cb = activeOnFinished
        activeOnFinished = null
        cb?.invoke()
    }

    fun dispose() {
        stop()
        scope.cancel()
    }
}
