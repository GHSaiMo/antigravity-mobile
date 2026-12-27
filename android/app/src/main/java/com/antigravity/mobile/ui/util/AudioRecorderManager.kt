package com.antigravity.mobile.ui.util

import android.content.Context
import android.media.MediaRecorder
import android.net.Uri
import android.os.Build
import android.util.Log
import androidx.core.content.FileProvider
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.concurrent.atomic.AtomicInteger

class AudioRecorderManager(private val context: Context) {
    companion object {
        private val activeRecordingCount = AtomicInteger(0)

        /** Non-allocating process-wide recording check for `AppReviewManager` quiet-state gating. */
        fun isAnyRecording(): Boolean = activeRecordingCount.get() > 0
    }

    private val appContext = context.applicationContext
    private val stateLock = Any()
    private var mediaRecorder: MediaRecorder? = null
    private var currentFile: File? = null
    private var timerJob: Job? = null
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    @Volatile private var sessionGeneration: Long = 0L
    @Volatile private var isStarting: Boolean = false
    @Volatile private var isDisposed: Boolean = false
    private var isCountedAsRecording: Boolean = false

    private val _isRecording = MutableStateFlow(false)
    val isRecording: StateFlow<Boolean> = _isRecording.asStateFlow()

    private fun setRecordingState(active: Boolean) {
        val delta = synchronized(stateLock) {
            if (isCountedAsRecording == active) {
                0
            } else {
                isCountedAsRecording = active
                if (active) 1 else -1
            }
        }
        if (delta != 0) {
            activeRecordingCount.addAndGet(delta)
        }
        _isRecording.value = active
    }

    private val _isPaused = MutableStateFlow(false)
    val isPaused: StateFlow<Boolean> = _isPaused.asStateFlow()

    private val _durationSeconds = MutableStateFlow(0)
    val durationSeconds: StateFlow<Int> = _durationSeconds.asStateFlow()

    private val _soundLevels = MutableStateFlow(List(16) { 0.12f })
    val soundLevels: StateFlow<List<Float>> = _soundLevels.asStateFlow()

    private fun createAndStartRecorder(): Pair<MediaRecorder, File> {
        val dir = File(appContext.cacheDir, "audio_records").apply { mkdirs() }
        val timeStamp = SimpleDateFormat("yyyyMMdd_HHmmss", Locale.US).format(Date())
        val prefix = "录音_".loc
        val file = File(dir, "${prefix}${timeStamp}.m4a")
        val recorder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            MediaRecorder(appContext)
        } else {
            @Suppress("DEPRECATION")
            MediaRecorder()
        }
        try {
            recorder.apply {
                setAudioSource(MediaRecorder.AudioSource.MIC)
                setOutputFormat(MediaRecorder.OutputFormat.MPEG_4)
                setAudioEncoder(MediaRecorder.AudioEncoder.AAC)
                setAudioSamplingRate(44100)
                setAudioEncodingBitRate(64000)
                setAudioChannels(1)
                setOutputFile(file.absolutePath)
                prepare()
                start()
            }
            return recorder to file
        } catch (e: Exception) {
            runCatching { recorder.reset() }
            runCatching { recorder.release() }
            runCatching { file.delete() }
            throw e
        }
    }

    private fun stopAndReleaseRecorder(recorder: MediaRecorder?): Boolean {
        if (recorder == null) return false
        var stoppedCleanly = false
        try {
            recorder.stop()
            stoppedCleanly = true
        } catch (e: Exception) {
            Log.e("AudioRecorderManager", "Error stopping recorder", e)
        } finally {
            runCatching { recorder.reset() }
            runCatching { recorder.release() }
        }
        return stoppedCleanly
    }

    fun startRecording(): Boolean {
        if (isDisposed) return false
        synchronized(stateLock) {
            if (_isRecording.value || mediaRecorder != null || isStarting) return true
            sessionGeneration += 1L
        }
        return try {
            val (recorder, file) = createAndStartRecorder()
            val cancelled = synchronized(stateLock) {
                if (isDisposed) {
                    true
                } else {
                    mediaRecorder = recorder
                    currentFile = file
                    false
                }
            }
            if (cancelled) {
                stopAndReleaseRecorder(recorder)
                runCatching { file.delete() }
                return false
            }
            setRecordingState(true)
            _isPaused.value = false
            _durationSeconds.value = 0
            _soundLevels.value = List(16) { 0.12f }
            startMonitoring()
            true
        } catch (e: Exception) {
            Log.e("AudioRecorderManager", "Failed to start recording", e)
            cleanup()
            false
        }
    }

    /** Starts audio recording on Dispatchers.IO to avoid blocking the main thread with disk/hardware I/O. */
    suspend fun startRecordingAsync(): Boolean {
        if (isDisposed) return false
        val gen = synchronized(stateLock) {
            if (_isRecording.value || mediaRecorder != null || isStarting) return true
            isStarting = true
            sessionGeneration += 1L
            sessionGeneration
        }
        return try {
            val started = withContext(Dispatchers.IO) {
                val (recorder, file) = createAndStartRecorder()
                val stillValid = synchronized(stateLock) {
                    isStarting = false
                    if (isDisposed || gen != sessionGeneration || !isActive) {
                        false
                    } else {
                        mediaRecorder = recorder
                        currentFile = file
                        true
                    }
                }
                if (!stillValid) {
                    stopAndReleaseRecorder(recorder)
                    runCatching { file.delete() }
                    false
                } else {
                    true
                }
            }
            if (!started) {
                return false
            }
            val stillCurrent = synchronized(stateLock) {
                !isDisposed && gen == sessionGeneration && mediaRecorder != null
            }
            if (!stillCurrent) {
                return false
            }
            setRecordingState(true)
            _isPaused.value = false
            _durationSeconds.value = 0
            _soundLevels.value = List(16) { 0.12f }
            startMonitoring()
            true
        } catch (ce: CancellationException) {
            val orphan = synchronized(stateLock) {
                if (gen == sessionGeneration) {
                    isStarting = false
                    val rec = mediaRecorder
                    val file = currentFile
                    mediaRecorder = null
                    currentFile = null
                    rec to file
                } else {
                    null
                }
            }
            if (orphan != null && (orphan.first != null || orphan.second != null)) {
                withContext(NonCancellable + Dispatchers.IO) {
                    stopAndReleaseRecorder(orphan.first)
                    runCatching { orphan.second?.delete() }
                }
            }
            throw ce
        } catch (e: Exception) {
            synchronized(stateLock) {
                if (gen == sessionGeneration) isStarting = false
            }
            Log.e("AudioRecorderManager", "Failed to start recording", e)
            cleanup()
            false
        }
    }

    private fun startMonitoring() {
        timerJob?.cancel()
        timerJob = scope.launch {
            var counter = 0
            while (isActive && _isRecording.value) {
                delay(50)
                if (!_isPaused.value) {
                    counter++
                    if (counter % 20 == 0) {
                        _durationSeconds.value += 1
                    }
                    val recorder = synchronized(stateLock) { mediaRecorder }
                    val amp = try {
                        recorder?.maxAmplitude ?: 0
                    } catch (_: Exception) { 0 }
                    val normalized = (amp / 25000f).coerceIn(0.12f, 1.0f)
                    val currentList = _soundLevels.value.toMutableList()
                    if (currentList.isNotEmpty()) {
                        currentList.removeAt(0)
                        currentList.add(normalized)
                        _soundLevels.value = currentList
                    }
                }
            }
        }
    }

    fun togglePause() {
        val recorder = synchronized(stateLock) { mediaRecorder } ?: return
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.N) {
            try {
                if (_isPaused.value) {
                    recorder.resume()
                    _isPaused.value = false
                } else {
                    recorder.pause()
                    _isPaused.value = true
                }
            } catch (e: Exception) {
                Log.e("AudioRecorderManager", "Failed to toggle pause", e)
            }
        }
    }

    private fun resolveRecordedUri(file: File?, stoppedCleanly: Boolean): Uri? {
        if (file == null) return null
        if (!stoppedCleanly || !file.isFile || file.length() <= 0L) {
            runCatching { file.delete() }
            return null
        }
        return try {
            FileProvider.getUriForFile(
                appContext,
                "${appContext.packageName}.fileprovider",
                file
            )
        } catch (e: Exception) {
            Log.e("AudioRecorderManager", "Failed to get URI for recorded file", e)
            Uri.fromFile(file)
        }
    }

    fun stopRecording(): Uri? {
        timerJob?.cancel()
        timerJob = null
        val recorder: MediaRecorder?
        val file: File?
        synchronized(stateLock) {
            sessionGeneration += 1L
            isStarting = false
            recorder = mediaRecorder
            mediaRecorder = null
            file = currentFile
            currentFile = null
        }
        setRecordingState(false)
        _isPaused.value = false

        val stoppedCleanly = stopAndReleaseRecorder(recorder)
        return resolveRecordedUri(file, stoppedCleanly)
    }

    /** Stops and finalizes audio recording on Dispatchers.IO without blocking the main thread. */
    suspend fun stopRecordingAsync(): Uri? {
        timerJob?.cancel()
        timerJob = null
        val recorder: MediaRecorder?
        val file: File?
        synchronized(stateLock) {
            sessionGeneration += 1L
            isStarting = false
            recorder = mediaRecorder
            mediaRecorder = null
            file = currentFile
            currentFile = null
        }
        setRecordingState(false)
        _isPaused.value = false

        return withContext(Dispatchers.IO) {
            val stoppedCleanly = stopAndReleaseRecorder(recorder)
            resolveRecordedUri(file, stoppedCleanly)
        }
    }

    fun cancelRecording() {
        cleanup()
    }

    fun dispose() {
        isDisposed = true
        cleanup()
        scope.cancel()
    }

    private fun cleanup() {
        timerJob?.cancel()
        timerJob = null
        val recorder: MediaRecorder?
        val file: File?
        synchronized(stateLock) {
            sessionGeneration += 1L
            isStarting = false
            recorder = mediaRecorder
            mediaRecorder = null
            file = currentFile
            currentFile = null
        }
        setRecordingState(false)
        _isPaused.value = false
        if (recorder != null || file != null) {
            if (android.os.Looper.myLooper() == android.os.Looper.getMainLooper()) {
                // Offload blocking native MediaRecorder.stop()/release() & file deletion from main thread.
                com.antigravity.mobile.MultigravityApplication.appScope.launch {
                    stopAndReleaseRecorder(recorder)
                    runCatching { file?.delete() }
                }
            } else {
                stopAndReleaseRecorder(recorder)
                runCatching { file?.delete() }
            }
        }
    }
}
