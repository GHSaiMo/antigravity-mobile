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
import kotlinx.coroutines.CoroutineStart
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
    INLINE_MIC,
    ALWAYS_MIC
}

data class DictationFlushResult(
    val text: String,
    val recognizedNewSpeech: Boolean,
    val failed: Boolean,
    val completedCleanly: Boolean,
    val userEditedManually: Boolean = false
) {
    val canAutoSend: Boolean
        get() = recognizedNewSpeech && !failed && completedCleanly && !userEditedManually && text.trim().isNotEmpty()
}

class AudioDictationManager(
    private val apiClient: ApiClient,
    private val keepTrailingPunctuationProvider: () -> Boolean = {
        com.antigravity.mobile.data.service.AIAssistCache.statusFlow.value.prefs.dictationTrailingPunctuation
    }
) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val mainHandler = Handler(Looper.getMainLooper())
    private val stateLock = Any()
    private var audioRecord: AudioRecord? = null
    private var audioRecordReleased = AtomicBoolean(true)
    private var captureJob: Job? = null
    private var finalizeJob: Job? = null
    private var webSocket: WebSocket? = null
    private var finalizationDeferred: CompletableDeferred<DictationFlushResult>? = null
    private var onTranscriptCallback: ((String) -> Unit)? = null
    @Volatile private var sessionGeneration: Long = 0L
    @Volatile private var isDisposed: Boolean = false

    // Main-thread-only manual-edit tracking (avoids background OkHttp vs Main thread races).
    private var mainReadCurrentText: (() -> String)? = null
    private var mainLastWrittenText: String? = null
    @Volatile private var mainUserEditedManually: Boolean = false

    private fun runOnMain(block: () -> Unit) {
        if (Looper.myLooper() == Looper.getMainLooper()) {
            block()
        } else {
            mainHandler.post(block)
        }
    }

    private fun keepTrailingPunctuation(): Boolean =
        runCatching { keepTrailingPunctuationProvider() }.getOrDefault(false)

    private fun checkAndMarkManualEditOnMain(): Boolean {
        if (mainUserEditedManually) return true
        val reader = mainReadCurrentText ?: return false
        val expected = mainLastWrittenText ?: return false
        val current = runCatching { reader() }.getOrNull() ?: return false
        if (current != expected) {
            mainUserEditedManually = true
            return true
        }
        return false
    }

    private val _isDictating = MutableStateFlow(false)
    val isDictating: StateFlow<Boolean> = _isDictating.asStateFlow()

    private val _isFinalizing = MutableStateFlow(false)
    val isFinalizing: StateFlow<Boolean> = _isFinalizing.asStateFlow()

    /** Rolling 16-bar normalized RMS waveform levels (0f..1f) sampled at ~18 Hz during active dictation. */
    private val _soundLevels = MutableStateFlow(List(16) { 0f })
    val soundLevels: StateFlow<List<Float>> = _soundLevels.asStateFlow()

    private var lastMeterUpdateMs: Long = 0L

    private fun resetSoundLevels() {
        lastMeterUpdateMs = 0L
        _soundLevels.value = List(16) { 0f }
    }

    private fun pushPcmMeterSample(buf: ByteArray, length: Int) {
        val now = android.os.SystemClock.elapsedRealtime()
        if (now - lastMeterUpdateMs < 55L) return
        lastMeterUpdateMs = now
        val samples = length / 2
        if (samples <= 0) return
        var sumSq = 0.0
        var i = 0
        while (i + 1 < length) {
            val lo = buf[i].toInt() and 0xFF
            val hi = buf[i + 1].toInt()
            val sample = ((hi shl 8) or lo).toDouble() / 32768.0
            sumSq += sample * sample
            i += 2
        }
        val rms = kotlin.math.sqrt(sumSq / samples.toDouble()).toFloat()
        // Perceptual boost so conversational speech fills ~0.25..0.95 cleanly without flat-lining.
        val boosted = (kotlin.math.sqrt((rms * 4.5f).coerceIn(0f, 1f).toDouble()).toFloat()).coerceIn(0.08f, 1f)
        val prev = _soundLevels.value
        val next = ArrayList<Float>(prev.size)
        for (idx in 1 until prev.size) next.add(prev[idx])
        next.add(boosted)
        _soundLevels.value = next
    }

    private val _triggerSource = MutableStateFlow(DictationTriggerSource.NONE)
    val triggerSource: StateFlow<DictationTriggerSource> = _triggerSource.asStateFlow()

    private val _isHoldToTalkActive = MutableStateFlow(false)
    val isHoldToTalkActive: StateFlow<Boolean> = _isHoldToTalkActive.asStateFlow()

    private val _isCancellingHold = MutableStateFlow(false)
    val isCancellingHold: StateFlow<Boolean> = _isCancellingHold.asStateFlow()

    private val _isHoldLocked = MutableStateFlow(false)
    val isHoldLocked: StateFlow<Boolean> = _isHoldLocked.asStateFlow()

    private val _holdDragOffsetX = MutableStateFlow(0f)
    val holdDragOffsetX: StateFlow<Float> = _holdDragOffsetX.asStateFlow()

    private val _holdDragOffsetY = MutableStateFlow(0f)
    val holdDragOffsetY: StateFlow<Float> = _holdDragOffsetY.asStateFlow()

    private val _isAutoSendingHoldResult = MutableStateFlow(false)
    val isAutoSendingHoldResult: StateFlow<Boolean> = _isAutoSendingHoldResult.asStateFlow()

    private val _sessionInitialText = MutableStateFlow("")
    val sessionInitialText: StateFlow<String> = _sessionInitialText.asStateFlow()

    private val _liveCommittedText = MutableStateFlow("")
    val liveCommittedText: StateFlow<String> = _liveCommittedText.asStateFlow()

    private val _liveInterimText = MutableStateFlow("")
    val liveInterimText: StateFlow<String> = _liveInterimText.asStateFlow()

    private val _isAlwaysMicCardActive = MutableStateFlow(false)
    val isAlwaysMicCardActiveFlow: StateFlow<Boolean> = _isAlwaysMicCardActive.asStateFlow()

    val isAlwaysMicCardActive: Boolean
        get() = _isAlwaysMicCardActive.value

    private fun refreshAlwaysMicCardActive() {
        val active = _triggerSource.value == DictationTriggerSource.ALWAYS_MIC &&
            (_isDictating.value || _isAutoSendingHoldResult.value || (_isHoldLocked.value && _isFinalizing.value))
        if (_isAlwaysMicCardActive.value != active) {
            _isAlwaysMicCardActive.value = active
        }
    }

    fun setCancellingHold(cancelling: Boolean) {
        if (_isCancellingHold.value != cancelling) {
            _isCancellingHold.value = cancelling
        }
    }

    fun setHoldLocked(locked: Boolean) {
        if (_isHoldLocked.value != locked) {
            _isHoldLocked.value = locked
            refreshAlwaysMicCardActive()
        }
    }

    fun setHoldDragOffset(xDp: Float, yDp: Float) {
        if (_holdDragOffsetX.value != xDp) _holdDragOffsetX.value = xDp
        if (_holdDragOffsetY.value != yDp) _holdDragOffsetY.value = yDp
    }

    fun setHoldDragOffsetX(xDp: Float) {
        if (_holdDragOffsetX.value != xDp) _holdDragOffsetX.value = xDp
    }

    fun setHoldDragOffsetY(yDp: Float) {
        if (_holdDragOffsetY.value != yDp) _holdDragOffsetY.value = yDp
    }

    fun setAutoSendingHoldResult(autoSending: Boolean) {
        if (_isAutoSendingHoldResult.value != autoSending) {
            _isAutoSendingHoldResult.value = autoSending
            refreshAlwaysMicCardActive()
        }
    }

    fun lockHoldDictation() {
        if (!_isDictating.value) return
        _isHoldLocked.value = true
        _isHoldToTalkActive.value = false
        _isCancellingHold.value = false
        _holdDragOffsetX.value = 0f
        _holdDragOffsetY.value = 0f
        refreshAlwaysMicCardActive()
    }

    private val transcriptAssembler = DictationTranscriptAssembler()
    private var receivedServerComplete: Boolean = false
    private var hadTransportDisconnectInSession: Boolean = false
    private var failedInSession: Boolean = false

    val didReceiveTranscriptInSession: Boolean
        get() = synchronized(stateLock) { transcriptAssembler.recognizedNewSpeech }

    val currentMergedText: String
        get() = synchronized(stateLock) {
            transcriptAssembler.currentDisplayText(keepTrailingPunctuation = keepTrailingPunctuation())
        }

    private fun syncLivePreviewLocked(keepTrailing: Boolean) {
        val parts = transcriptAssembler.livePreviewParts(keepTrailingPunctuation = keepTrailing)
        _liveCommittedText.value = parts.committed
        _liveInterimText.value = parts.interim
    }

    private fun clearLivePreview() {
        _liveCommittedText.value = ""
        _liveInterimText.value = ""
    }

    @SuppressLint("MissingPermission")
    fun start(
        cascadeId: String,
        initialText: String = "",
        triggerSource: DictationTriggerSource = DictationTriggerSource.VOICE_BUTTON,
        isHoldToTalk: Boolean = false,
        startLocked: Boolean = false,
        readCurrentText: (() -> String)? = null,
        onTranscriptUpdate: (String) -> Unit,
        onError: (String) -> Unit
    ) {
        if (isDisposed || !scope.isActive) return
        if (_isDictating.value) return
        if (_isFinalizing.value) {
            forceCleanup(flushInterim = true)
        }
        val effectiveInitialText = runCatching { readCurrentText?.invoke() }.getOrNull() ?: initialText
        val gen = synchronized(stateLock) {
            sessionGeneration += 1L
            transcriptAssembler.beginSession(effectiveInitialText)
            receivedServerComplete = false
            hadTransportDisconnectInSession = false
            failedInSession = false
            onTranscriptCallback = onTranscriptUpdate
            finalizationDeferred = null
            sessionGeneration
        }
        _sessionInitialText.value = effectiveInitialText
        runOnMain {
            if (gen == sessionGeneration) {
                mainReadCurrentText = readCurrentText
                mainLastWrittenText = effectiveInitialText
                mainUserEditedManually = false
            }
        }
        clearLivePreview()
        val base = apiClient.currentBaseUrl ?: run {
            _sessionInitialText.value = ""
            onError("未配置网关地址".loc)
            return
        }
        val wsBase = toDictationWsBaseUrl(base)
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
            _sessionInitialText.value = ""
            onError("无法访问麦克风: %s".loc(e.message.orEmpty()))
            return
        }

        if (record.state != AudioRecord.STATE_INITIALIZED) {
            record.release()
            _sessionInitialText.value = ""
            onError("麦克风初始化失败".loc)
            return
        }

        val releasedFlag = AtomicBoolean(false)
        synchronized(stateLock) {
            audioRecord = record
            audioRecordReleased = releasedFlag
        }
        _triggerSource.value = triggerSource
        _isHoldToTalkActive.value = !startLocked && isHoldToTalk
        _isCancellingHold.value = false
        _isHoldLocked.value = startLocked
        _holdDragOffsetX.value = 0f
        _holdDragOffsetY.value = 0f
        _isAutoSendingHoldResult.value = false
        _isDictating.value = true
        _isFinalizing.value = false
        refreshAlwaysMicCardActive()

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
                        synchronized(stateLock) {
                            if (gen == sessionGeneration) {
                                failedInSession = true
                            }
                        }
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
                        val keepTrailing = keepTrailingPunctuation()
                        val merged = synchronized(stateLock) {
                            if (gen != sessionGeneration) return
                            val updated = when {
                                isReplace -> transcriptAssembler.applyReplace(t, keepTrailingPunctuation = keepTrailing)
                                isFinal -> transcriptAssembler.applyFinal(t, keepTrailingPunctuation = keepTrailing)
                                else -> transcriptAssembler.applyInterim(t, keepTrailingPunctuation = keepTrailing)
                            }
                            if (updated != null) {
                                syncLivePreviewLocked(keepTrailing)
                            }
                            updated
                        }
                        if (merged != null) {
                            runOnMain {
                                if (!isDisposed && gen == sessionGeneration) {
                                    if (!checkAndMarkManualEditOnMain()) {
                                        mainLastWrittenText = merged
                                        onTranscriptUpdate(merged)
                                    }
                                }
                            }
                        }
                    }
                    if (msgType.equals("complete", ignoreCase = true)) {
                        synchronized(stateLock) {
                            if (gen == sessionGeneration) {
                                receivedServerComplete = true
                            }
                        }
                        forceCleanup(flushInterim = true, expectedGen = gen)
                    }
                } catch (_: Exception) {}
            }

            override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                runCatching { webSocket.close(1000, null) }
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                if (gen != sessionGeneration) return
                synchronized(stateLock) {
                    if (gen == sessionGeneration && !receivedServerComplete) {
                        hadTransportDisconnectInSession = true
                    }
                }
                forceCleanup(flushInterim = true, expectedGen = gen)
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                if (gen != sessionGeneration) return
                Log.w("Dictation", "WS failed: ${t.message}")
                val wasDictating = _isDictating.value
                synchronized(stateLock) {
                    if (gen == sessionGeneration) {
                        failedInSession = true
                        hadTransportDisconnectInSession = true
                    }
                }
                forceCleanup(flushInterim = true, expectedGen = gen)
                if (wasDictating) {
                    runOnMain {
                        if (!isDisposed && gen == sessionGeneration) onError("语音识别连接中断".loc)
                    }
                }
            }
        })
        val stillActiveForCapture = synchronized(stateLock) {
            if (gen == sessionGeneration && !isDisposed && !releasedFlag.get() && audioRecord === record) {
                webSocket = openedWs
                true
            } else {
                runCatching { openedWs.close(1000, "stale") }
                false
            }
        }
        if (!stillActiveForCapture) {
            return
        }

        try {
            record.startRecording()
        } catch (e: Exception) {
            onError("启动录音失败: %s".loc(e.message.orEmpty()))
            forceCleanup(flushInterim = false, expectedGen = gen)
            return
        }

        val releaseRecordOnce = {
            if (releasedFlag.compareAndSet(false, true)) {
                runCatching { record.stop() }
                runCatching { record.release() }
            }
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
                        pushPcmMeterSample(buf, read)
                        val ws = synchronized(stateLock) { webSocket }
                        ws?.send(buf.toByteString(0, read))
                    } else if (read < 0) {
                        break
                    }
                }
            } finally {
                // Release native AudioRecord only after read() has exited to avoid native read/release races.
                releaseRecordOnce()
            }
        }
        // Guarantees native AudioRecord release even if stop()/cancel()/dispose() cancels the job
        // before Dispatchers.IO enters the coroutine's try/finally block.
        job.invokeOnCompletion {
            releaseRecordOnce()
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
        _holdDragOffsetX.value = 0f
        _holdDragOffsetY.value = 0f
        refreshAlwaysMicCardActive()
        resetSoundLevels()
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

    private fun forceCleanup(flushInterim: Boolean, expectedGen: Long? = null): DictationFlushResult {
        val wsToClose: WebSocket?
        val deferredToComplete: CompletableDeferred<DictationFlushResult>?
        val finalizeJobToCancel: Job?
        val callback: ((String) -> Unit)?
        val flushGen: Long
        val committedPending: String?
        val result: DictationFlushResult
        val keepTrailing = keepTrailingPunctuation()
        synchronized(stateLock) {
            if (expectedGen != null && expectedGen != sessionGeneration) {
                val text = transcriptAssembler.currentDisplayText(keepTrailingPunctuation = keepTrailing)
                return DictationFlushResult(
                    text = text,
                    recognizedNewSpeech = transcriptAssembler.recognizedNewSpeech,
                    failed = failedInSession,
                    completedCleanly = receivedServerComplete && !hadTransportDisconnectInSession && !failedInSession,
                    userEditedManually = mainUserEditedManually
                )
            }
            flushGen = sessionGeneration
            committedPending = if (flushInterim) {
                transcriptAssembler.commitPendingInterim(keepTrailingPunctuation = keepTrailing)
            } else {
                null
            }
            val finalText = committedPending
                ?: transcriptAssembler.currentDisplayText(keepTrailingPunctuation = keepTrailing)
            val recognized = transcriptAssembler.recognizedNewSpeech
            val failed = failedInSession
            val completedCleanly = receivedServerComplete && !hadTransportDisconnectInSession && !failed
            result = DictationFlushResult(
                text = finalText,
                recognizedNewSpeech = recognized,
                failed = failed,
                completedCleanly = completedCleanly,
                userEditedManually = mainUserEditedManually
            )
            callback = if (flushInterim && recognized) onTranscriptCallback else null
            wsToClose = webSocket
            webSocket = null
            deferredToComplete = finalizationDeferred
            finalizationDeferred = null
            finalizeJobToCancel = finalizeJob
            finalizeJob = null
        }
        stopAudioCaptureOnly()
        finalizeJobToCancel?.cancel()
        _isFinalizing.value = false
        _triggerSource.value = DictationTriggerSource.NONE
        _isHoldToTalkActive.value = false
        _isCancellingHold.value = false
        _isHoldLocked.value = false
        _holdDragOffsetX.value = 0f
        _holdDragOffsetY.value = 0f
        _isAutoSendingHoldResult.value = false
        _sessionInitialText.value = ""
        clearLivePreview()
        refreshAlwaysMicCardActive()
        try {
            wsToClose?.close(1000, "done")
        } catch (_: Exception) {}
        if (flushInterim && result.recognizedNewSpeech && result.text.isNotBlank() && callback != null && !isDisposed) {
            runOnMain {
                if (!isDisposed && flushGen == sessionGeneration) {
                    if (!checkAndMarkManualEditOnMain()) {
                        mainLastWrittenText = result.text
                        callback.invoke(result.text)
                    }
                }
            }
        }
        deferredToComplete?.complete(result)
        return result
    }

    fun dispose() {
        isDisposed = true
        forceCleanup(flushInterim = false)
        synchronized(stateLock) {
            onTranscriptCallback = null
        }
        runOnMain {
            mainReadCurrentText = null
            mainLastWrittenText = null
            mainUserEditedManually = false
        }
        scope.cancel()
    }

    fun cancel() {
        val restoreText: String
        val callback: ((String) -> Unit)?
        val wsToClose: WebSocket?
        val deferredToComplete: CompletableDeferred<DictationFlushResult>?
        val finalizeJobToCancel: Job?
        synchronized(stateLock) {
            sessionGeneration += 1L
            restoreText = transcriptAssembler.cancelSession()
            receivedServerComplete = false
            hadTransportDisconnectInSession = false
            failedInSession = false
            callback = onTranscriptCallback
            wsToClose = webSocket
            webSocket = null
            deferredToComplete = finalizationDeferred
            finalizationDeferred = null
            finalizeJobToCancel = finalizeJob
            finalizeJob = null
        }
        stopAudioCaptureOnly()
        finalizeJobToCancel?.cancel()
        _isFinalizing.value = false
        _triggerSource.value = DictationTriggerSource.NONE
        _isHoldToTalkActive.value = false
        _isCancellingHold.value = false
        _isHoldLocked.value = false
        _holdDragOffsetX.value = 0f
        _holdDragOffsetY.value = 0f
        _isAutoSendingHoldResult.value = false
        _sessionInitialText.value = ""
        clearLivePreview()
        refreshAlwaysMicCardActive()
        try {
            wsToClose?.close(1000, "cancelled")
        } catch (_: Exception) {}
        val cancelResult = DictationFlushResult(
            text = restoreText,
            recognizedNewSpeech = false,
            failed = false,
            completedCleanly = false,
            userEditedManually = mainUserEditedManually
        )
        if (callback != null && !isDisposed) {
            runOnMain {
                if (!isDisposed) {
                    if (!checkAndMarkManualEditOnMain()) {
                        mainLastWrittenText = restoreText
                        callback.invoke(restoreText)
                    }
                }
            }
        }
        deferredToComplete?.complete(cancelResult)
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
        refreshAlwaysMicCardActive()
        synchronized(stateLock) {
            if (finalizationDeferred == null || finalizationDeferred?.isCompleted == true) {
                finalizationDeferred = CompletableDeferred()
            }
        }
        val sentEnd = try {
            ws.send("""{"type":"end"}""")
        } catch (_: Exception) {
            false
        }
        if (!sentEnd) {
            synchronized(stateLock) {
                if (gen == sessionGeneration) {
                    hadTransportDisconnectInSession = true
                }
            }
            forceCleanup(flushInterim = true, expectedGen = gen)
            return
        }
        // Schedule fallback finalization timer under stateLock only if the session is still open;
        // if server `complete` already arrived between ws.send("end") and here, webSocket is null
        // and we must not arm an orphan 15s timer that would double-flush later.
        val (prevFinalizeJob, nextFinalizeJob) = synchronized(stateLock) {
            val prev = finalizeJob
            if (gen == sessionGeneration && webSocket != null) {
                val created = scope.launch(start = CoroutineStart.LAZY) {
                    // Allow up to 15s after `end` for custom OpenAI-compatible STT + optional LLM refine to flush final transcript.
                    // Native dictation still closes immediately upon receiving `complete` or `error`.
                    delay(15_000L)
                    forceCleanup(flushInterim = true, expectedGen = gen)
                }
                finalizeJob = created
                prev to created
            } else {
                finalizeJob = null
                prev to null
            }
        }
        prevFinalizeJob?.cancel()
        nextFinalizeJob?.start()
    }

    suspend fun stopAndFlushResult(timeoutMs: Long = 15_000L): DictationFlushResult {
        val rawResult = if (!_isDictating.value && !_isFinalizing.value && webSocket == null) {
            synchronized(stateLock) {
                DictationFlushResult(
                    text = transcriptAssembler.currentDisplayText(keepTrailingPunctuation = keepTrailingPunctuation()),
                    recognizedNewSpeech = transcriptAssembler.recognizedNewSpeech,
                    failed = failedInSession,
                    completedCleanly = receivedServerComplete && !hadTransportDisconnectInSession && !failedInSession,
                    userEditedManually = mainUserEditedManually
                )
            }
        } else {
            val gen = sessionGeneration
            if (_isDictating.value) {
                stop()
            }
            val deferred = synchronized(stateLock) { finalizationDeferred }
            val awaited = if (deferred != null) {
                withTimeoutOrNull(timeoutMs) { deferred.await() }
            } else {
                null
            }
            awaited ?: forceCleanup(flushInterim = true, expectedGen = gen)
        }
        val editedOnMain = withContext(Dispatchers.Main.immediate) {
            checkAndMarkManualEditOnMain()
        }
        return if (editedOnMain && !rawResult.userEditedManually) {
            rawResult.copy(userEditedManually = true)
        } else {
            rawResult
        }
    }

    suspend fun stopAndFlush(timeoutMs: Long = 15_000L): String =
        stopAndFlushResult(timeoutMs = timeoutMs).text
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
        val previousTts = tts
        tts = null
        if (previousTts != null) {
            runCatching { previousTts.stop() }
            runCatching { previousTts.shutdown() }
        }

        val engineRef = java.util.concurrent.atomic.AtomicReference<TextToSpeech?>(null)
        val earlyInitStatus = java.util.concurrent.atomic.AtomicInteger(Int.MIN_VALUE)
        val initHandled = AtomicBoolean(false)

        fun onEngineReady(engine: TextToSpeech, status: Int) {
            if (!initHandled.compareAndSet(false, true)) return
            if (expectedGen != playGeneration) {
                runCatching { engine.stop() }
                runCatching { engine.shutdown() }
                return
            }
            if (status != TextToSpeech.SUCCESS) {
                scope.launch {
                    if (expectedGen == playGeneration) stop()
                }
                return
            }
            if (duckOthers) {
                runCatching { engine.setAudioAttributes(assistantAttributes) }
            }
            engine.setOnUtteranceProgressListener(object : UtteranceProgressListener() {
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
            engine.language = when (L10n.currentLang) {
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
            val speakResult = runCatching {
                engine.speak(text, TextToSpeech.QUEUE_FLUSH, null, "narration_$expectedGen")
            }.getOrDefault(TextToSpeech.ERROR)
            if (speakResult == TextToSpeech.ERROR) {
                scope.launch {
                    if (expectedGen == playGeneration) stop()
                }
            }
        }

        val created = try {
            TextToSpeech(appContext) { status ->
                val resolved = engineRef.get()
                if (resolved != null) {
                    onEngineReady(resolved, status)
                } else {
                    // Handle engines that invoke OnInitListener synchronously before constructor returns.
                    earlyInitStatus.set(status)
                    engineRef.get()?.let { onEngineReady(it, status) }
                }
            }
        } catch (_: Exception) {
            scope.launch {
                if (expectedGen == playGeneration) stop()
            }
            return
        }
        engineRef.set(created)
        if (expectedGen != playGeneration) {
            runCatching { created.stop() }
            runCatching { created.shutdown() }
            return
        }
        tts = created
        val earlyStatus = earlyInitStatus.get()
        if (earlyStatus != Int.MIN_VALUE) {
            onEngineReady(created, earlyStatus)
        }
    }

    fun stop(notifyFinished: Boolean = true) {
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
        if (notifyFinished) {
            cb?.invoke()
        }
    }

    fun dispose() {
        stop()
        scope.cancel()
    }
}

internal fun toDictationWsBaseUrl(baseUrl: String): String =
    baseUrl
        .replaceFirst("https://", "wss://", ignoreCase = true)
        .replaceFirst("http://", "ws://", ignoreCase = true)
        .trimEnd('/')
