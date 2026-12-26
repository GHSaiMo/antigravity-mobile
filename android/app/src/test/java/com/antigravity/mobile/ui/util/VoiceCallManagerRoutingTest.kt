package com.antigravity.mobile.ui.util

import android.media.AudioDeviceInfo
import android.media.AudioManager
import com.antigravity.mobile.data.service.PreferencesManager
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class VoiceCallManagerRoutingTest {

    @Test
    fun selectsBuiltinSpeakerOverEarpieceWhenNoHeadsetConnected() {
        val available = listOf(
            AudioDeviceInfo.TYPE_BUILTIN_EARPIECE,
            AudioDeviceInfo.TYPE_BUILTIN_SPEAKER
        )
        assertEquals(
            AudioDeviceInfo.TYPE_BUILTIN_SPEAKER,
            VoiceCallManager.selectPreferredCommunicationDeviceType(available)
        )
        assertTrue(VoiceCallManager.shouldUseSpeakerphoneLegacy(available))
    }

    @Test
    fun ignoresBluetoothA2dpAndGenericUsbAndBleMediaDevices() {
        val outputs = listOf(
            AudioDeviceInfo.TYPE_BUILTIN_EARPIECE,
            AudioDeviceInfo.TYPE_BUILTIN_SPEAKER,
            AudioDeviceInfo.TYPE_BLUETOOTH_A2DP,
            AudioDeviceInfo.TYPE_USB_DEVICE,
            AudioDeviceInfo.TYPE_BLE_SPEAKER,
            AudioDeviceInfo.TYPE_BLE_BROADCAST
        )
        assertFalse(VoiceCallManager.isExternalCommunicationDeviceType(AudioDeviceInfo.TYPE_BLUETOOTH_A2DP))
        assertFalse(VoiceCallManager.isExternalCommunicationDeviceType(AudioDeviceInfo.TYPE_USB_DEVICE))
        assertFalse(VoiceCallManager.isExternalCommunicationDeviceType(AudioDeviceInfo.TYPE_BLE_SPEAKER))
        assertFalse(VoiceCallManager.isExternalCommunicationDeviceType(AudioDeviceInfo.TYPE_BLE_BROADCAST))
        assertEquals(
            AudioDeviceInfo.TYPE_BUILTIN_SPEAKER,
            VoiceCallManager.selectPreferredCommunicationDeviceType(outputs)
        )
        assertTrue(VoiceCallManager.shouldUseSpeakerphoneLegacy(outputs))
    }

    @Test
    fun prefersBluetoothScoAndBleHeadsetOverSpeaker() {
        val withSco = listOf(
            AudioDeviceInfo.TYPE_BUILTIN_EARPIECE,
            AudioDeviceInfo.TYPE_BUILTIN_SPEAKER,
            AudioDeviceInfo.TYPE_BLUETOOTH_SCO
        )
        assertEquals(
            AudioDeviceInfo.TYPE_BLUETOOTH_SCO,
            VoiceCallManager.selectPreferredCommunicationDeviceType(withSco)
        )
        assertFalse(VoiceCallManager.shouldUseSpeakerphoneLegacy(withSco))

        val withBle = listOf(
            AudioDeviceInfo.TYPE_BUILTIN_SPEAKER,
            AudioDeviceInfo.TYPE_BLUETOOTH_SCO,
            AudioDeviceInfo.TYPE_BLE_HEADSET
        )
        assertEquals(
            AudioDeviceInfo.TYPE_BLE_HEADSET,
            VoiceCallManager.selectPreferredCommunicationDeviceType(withBle)
        )
        assertFalse(VoiceCallManager.shouldUseSpeakerphoneLegacy(withBle))
    }

    @Test
    fun prefersWiredAndUsbHeadsetOverBluetoothAndSpeaker() {
        val withWired = listOf(
            AudioDeviceInfo.TYPE_BUILTIN_SPEAKER,
            AudioDeviceInfo.TYPE_BLUETOOTH_SCO,
            AudioDeviceInfo.TYPE_WIRED_HEADSET
        )
        assertEquals(
            AudioDeviceInfo.TYPE_WIRED_HEADSET,
            VoiceCallManager.selectPreferredCommunicationDeviceType(withWired)
        )
        assertFalse(VoiceCallManager.shouldUseSpeakerphoneLegacy(withWired))

        val withUsbHeadset = listOf(
            AudioDeviceInfo.TYPE_BUILTIN_SPEAKER,
            AudioDeviceInfo.TYPE_BLE_HEADSET,
            AudioDeviceInfo.TYPE_USB_HEADSET
        )
        assertEquals(
            AudioDeviceInfo.TYPE_USB_HEADSET,
            VoiceCallManager.selectPreferredCommunicationDeviceType(withUsbHeadset)
        )
        assertFalse(VoiceCallManager.shouldUseSpeakerphoneLegacy(withUsbHeadset))
    }

    @Test
    fun returnsNullWhenOnlyEarpieceOrEmptyList() {
        assertNull(VoiceCallManager.selectPreferredCommunicationDeviceType(emptyList()))
        assertNull(
            VoiceCallManager.selectPreferredCommunicationDeviceType(
                listOf(AudioDeviceInfo.TYPE_BUILTIN_EARPIECE)
            )
        )
    }

    @Test
    fun decodesVoiceTaskReportAndFormatsSpeech() {
        // Encode VoiceTaskReport { event_type="completed"(1), title="Build APK"(2), summary="All tests green"(3), step_count=12(4), cascade_id="cid-1"(5) }
        val payload = byteArrayOf(
            0x0A, 9, *("completed".toByteArray(Charsets.UTF_8)),
            0x12, 9, *("Build APK".toByteArray(Charsets.UTF_8)),
            0x1A, 15, *("All tests green".toByteArray(Charsets.UTF_8)),
            0x20, 12,
            0x2A, 5, *("cid-1".toByteArray(Charsets.UTF_8))
        )
        val report = VoiceCallManager.decodeVoiceTaskReport(payload)
        assertEquals("completed", report.eventType)
        assertEquals("Build APK", report.title)
        assertEquals("All tests green", report.summary)
        assertEquals(12, report.stepCount)
        assertEquals("cid-1", report.cascadeId)

        L10n.setLanguagePreference("zh")
        try {
            val zhSpeech = VoiceCallManager.formatVoiceTaskReportSpeech(report)
            assertTrue("Expected Chinese lead-in, got: $zhSpeech", zhSpeech.startsWith("任务已完成"))
            assertTrue("Expected title in speech, got: $zhSpeech", zhSpeech.contains("Build APK"))
            assertTrue("Expected summary in speech, got: $zhSpeech", zhSpeech.contains("All tests green"))
        } finally {
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun distinguishesScreenOffAndLockFromSwitchingToAnotherApp() {
        assertTrue(VoiceCallManager.shouldKeepFullDuplexOnBackground(isScreenOff = true, isKeyguardLocked = false))
        assertTrue(VoiceCallManager.shouldKeepFullDuplexOnBackground(isScreenOff = false, isKeyguardLocked = true))
        assertTrue(VoiceCallManager.shouldKeepFullDuplexOnBackground(isScreenOff = true, isKeyguardLocked = true))
        assertFalse(VoiceCallManager.shouldKeepFullDuplexOnBackground(isScreenOff = false, isKeyguardLocked = false))
    }

    @Test
    fun normalizesVoiceSpeakerAudioModePreference() {
        assertEquals(PreferencesManager.VOICE_SPEAKER_MODE_CALL, PreferencesManager.normalizeVoiceSpeakerAudioMode(null))
        assertEquals(PreferencesManager.VOICE_SPEAKER_MODE_CALL, PreferencesManager.normalizeVoiceSpeakerAudioMode(""))
        assertEquals(PreferencesManager.VOICE_SPEAKER_MODE_CALL, PreferencesManager.normalizeVoiceSpeakerAudioMode("unknown"))
        assertEquals(PreferencesManager.VOICE_SPEAKER_MODE_MEDIA, PreferencesManager.normalizeVoiceSpeakerAudioMode("media"))
        assertEquals(PreferencesManager.VOICE_SPEAKER_MODE_MEDIA, PreferencesManager.normalizeVoiceSpeakerAudioMode("MEDIA"))
        assertEquals(VoiceSpeakerAudioMode.CALL, VoiceSpeakerAudioMode.fromPref("call"))
        assertEquals(VoiceSpeakerAudioMode.MEDIA, VoiceSpeakerAudioMode.fromPref("media"))
    }

    @Test
    fun resolvesEffectiveAudioProfileAcrossSpeakerWiredAndBluetoothDevices() {
        val speakerOnly = listOf(
            AudioDeviceInfo.TYPE_BUILTIN_EARPIECE,
            AudioDeviceInfo.TYPE_BUILTIN_SPEAKER
        )
        assertEquals(
            EffectiveVoiceAudioProfile(useMediaPlayback = false, enableEchoGate = false),
            VoiceCallManager.resolveEffectiveAudioProfile(VoiceSpeakerAudioMode.CALL, speakerOnly)
        )
        assertEquals(
            EffectiveVoiceAudioProfile(useMediaPlayback = true, enableEchoGate = true),
            VoiceCallManager.resolveEffectiveAudioProfile(VoiceSpeakerAudioMode.MEDIA, speakerOnly)
        )

        val speakerWithA2dp = listOf(
            AudioDeviceInfo.TYPE_BUILTIN_SPEAKER,
            AudioDeviceInfo.TYPE_BLUETOOTH_A2DP
        )
        assertEquals(
            EffectiveVoiceAudioProfile(useMediaPlayback = true, enableEchoGate = true),
            VoiceCallManager.resolveEffectiveAudioProfile(VoiceSpeakerAudioMode.MEDIA, speakerWithA2dp)
        )

        val wiredHeadset = listOf(
            AudioDeviceInfo.TYPE_BUILTIN_SPEAKER,
            AudioDeviceInfo.TYPE_WIRED_HEADSET
        )
        assertEquals(
            EffectiveVoiceAudioProfile(useMediaPlayback = true, enableEchoGate = false),
            VoiceCallManager.resolveEffectiveAudioProfile(VoiceSpeakerAudioMode.MEDIA, wiredHeadset)
        )

        val usbHeadset = listOf(
            AudioDeviceInfo.TYPE_BUILTIN_SPEAKER,
            AudioDeviceInfo.TYPE_USB_HEADSET,
            AudioDeviceInfo.TYPE_BLUETOOTH_SCO
        )
        assertEquals(
            EffectiveVoiceAudioProfile(useMediaPlayback = true, enableEchoGate = false),
            VoiceCallManager.resolveEffectiveAudioProfile(VoiceSpeakerAudioMode.MEDIA, usbHeadset)
        )

        val bluetoothSco = listOf(
            AudioDeviceInfo.TYPE_BUILTIN_SPEAKER,
            AudioDeviceInfo.TYPE_BLUETOOTH_A2DP,
            AudioDeviceInfo.TYPE_BLUETOOTH_SCO
        )
        assertEquals(
            EffectiveVoiceAudioProfile(useMediaPlayback = false, enableEchoGate = false),
            VoiceCallManager.resolveEffectiveAudioProfile(VoiceSpeakerAudioMode.MEDIA, bluetoothSco)
        )

        val bleHeadset = listOf(
            AudioDeviceInfo.TYPE_BUILTIN_SPEAKER,
            AudioDeviceInfo.TYPE_BLE_HEADSET
        )
        assertEquals(
            EffectiveVoiceAudioProfile(useMediaPlayback = false, enableEchoGate = false),
            VoiceCallManager.resolveEffectiveAudioProfile(VoiceSpeakerAudioMode.MEDIA, bleHeadset)
        )
    }

    @Test
    fun speakerEchoGateTracksPlaybackHeadSafetyCapTailHangoverAndMuteBypass() {
        // Active while unplayed frames remain within safety cap
        assertTrue(
            VoiceCallManager.isSpeakerActivelyPlaying(
                isAgentSpeaking = false,
                isFallbackNarrating = false,
                hasJitterBuffered = false,
                unplayedTrackFrames = 2400L,
                nowMs = 1_200L,
                estimatedPlaybackEndAtMs = 1_000L
            )
        )
        // Releases cleanly if playbackHeadPosition stalls beyond safety cap
        assertFalse(
            VoiceCallManager.isSpeakerActivelyPlaying(
                isAgentSpeaking = false,
                isFallbackNarrating = false,
                hasJitterBuffered = false,
                unplayedTrackFrames = 2400L,
                nowMs = 1_500L,
                estimatedPlaybackEndAtMs = 1_000L
            )
        )
        // Gated while active and throughout 280ms tail hangover
        assertTrue(
            VoiceCallManager.shouldGateMicForSpeakerEcho(
                enableEchoGate = true,
                isSpeakerMuted = false,
                speakerActiveNow = true,
                nowMs = 2_000L,
                lastSpeakerActiveAtMs = 2_000L
            )
        )
        assertTrue(
            VoiceCallManager.shouldGateMicForSpeakerEcho(
                enableEchoGate = true,
                isSpeakerMuted = false,
                speakerActiveNow = false,
                nowMs = 2_279L,
                lastSpeakerActiveAtMs = 2_000L
            )
        )
        // Reopens promptly once tail hangover elapses
        assertFalse(
            VoiceCallManager.shouldGateMicForSpeakerEcho(
                enableEchoGate = true,
                isSpeakerMuted = false,
                speakerActiveNow = false,
                nowMs = 2_280L,
                lastSpeakerActiveAtMs = 2_000L
            )
        )
        // Never gates when speaker is muted or gate is disabled
        assertFalse(
            VoiceCallManager.shouldGateMicForSpeakerEcho(
                enableEchoGate = true,
                isSpeakerMuted = true,
                speakerActiveNow = true,
                nowMs = 2_000L,
                lastSpeakerActiveAtMs = 2_000L
            )
        )
        assertFalse(
            VoiceCallManager.shouldGateMicForSpeakerEcho(
                enableEchoGate = false,
                isSpeakerMuted = false,
                speakerActiveNow = true,
                nowMs = 2_000L,
                lastSpeakerActiveAtMs = 2_000L
            )
        )
        // Manual barge-in settles for 80ms after flush then reopens immediately
        val manualTapNow = 5_000L
        val settledLastActive = manualTapNow - (VoiceCallManager.ECHO_GATE_TAIL_MS - VoiceCallManager.MANUAL_BARGE_IN_SETTLE_MS)
        assertTrue(
            VoiceCallManager.shouldGateMicForSpeakerEcho(
                enableEchoGate = true,
                isSpeakerMuted = false,
                speakerActiveNow = false,
                nowMs = manualTapNow + 40L,
                lastSpeakerActiveAtMs = settledLastActive
            )
        )
        assertFalse(
            VoiceCallManager.shouldGateMicForSpeakerEcho(
                enableEchoGate = true,
                isSpeakerMuted = false,
                speakerActiveNow = false,
                nowMs = manualTapNow + VoiceCallManager.MANUAL_BARGE_IN_SETTLE_MS,
                lastSpeakerActiveAtMs = settledLastActive
            )
        )
    }

    @Test
    fun echoGateDoesNotStackExtraTailWhenPlaybackHeadStallsPastSafetyCap() {
        val estEndMs = 1_000L
        val capExceededNowMs = estEndMs + VoiceCallManager.PLAYBACK_HEAD_SAFETY_CAP_MS + 1L
        val speakerActiveNow = VoiceCallManager.isSpeakerActivelyPlaying(
            isAgentSpeaking = false,
            isFallbackNarrating = false,
            hasJitterBuffered = false,
            unplayedTrackFrames = 512L,
            nowMs = capExceededNowMs,
            estimatedPlaybackEndAtMs = estEndMs
        )
        assertFalse(speakerActiveNow)

        val effectiveLastActive = VoiceCallManager.resolveEchoGateLastActiveMs(
            speakerActiveNow = speakerActiveNow,
            unplayedTrackFrames = 512L,
            nowMs = capExceededNowMs,
            estimatedPlaybackEndAtMs = estEndMs,
            lastSpeakerActiveAtMs = capExceededNowMs - 10L
        )
        assertEquals(estEndMs, effectiveLastActive)
        assertFalse(
            VoiceCallManager.shouldGateMicForSpeakerEcho(
                enableEchoGate = true,
                isSpeakerMuted = false,
                speakerActiveNow = false,
                nowMs = capExceededNowMs,
                lastSpeakerActiveAtMs = effectiveLastActive
            )
        )

        // Normal drain (unplayedTrackFrames == 0) preserves the standard 280ms room-echo hangover
        val normalDrainLast = VoiceCallManager.resolveEchoGateLastActiveMs(
            speakerActiveNow = false,
            unplayedTrackFrames = 0L,
            nowMs = 1_100L,
            estimatedPlaybackEndAtMs = estEndMs,
            lastSpeakerActiveAtMs = 1_000L
        )
        assertEquals(1_000L, normalDrainLast)
        assertTrue(
            VoiceCallManager.shouldGateMicForSpeakerEcho(
                enableEchoGate = true,
                isSpeakerMuted = false,
                speakerActiveNow = false,
                nowMs = 1_100L,
                lastSpeakerActiveAtMs = normalDrainLast
            )
        )
    }

    @Test
    fun playbackQueueBuffersUntilJitterThresholdOrTimeoutAndPreservesOrder() {
        var nowMs = 1_000L
        val queue = VoicePlaybackQueue(
            minJitterBytes = 7200,
            jitterTimeoutMs = 120L,
            maxQueuedBytes = 32_768,
            idleRebufferMs = 450L,
            clockMs = { nowMs }
        )
        assertFalse(queue.hasPendingAudio())
        assertEquals(null to -1L, queue.pollStep())

        // Sub-threshold chunk enters jitter wait
        val c1 = ByteArray(3600) { 1 }
        val gen1 = queue.enqueue(c1)
        assertTrue(gen1 >= 0L)
        assertTrue(queue.hasPendingAudio())
        assertTrue(queue.isJitterBufferingForTest())
        assertEquals(null to 120L, queue.pollStep())

        // Still waiting before timeout
        nowMs += 80L
        assertEquals(null to 40L, queue.pollStep())

        // Second chunk reaches 7200B threshold -> releases immediately in FIFO order
        val c2 = ByteArray(3600) { 2 }
        queue.enqueue(c2)
        assertFalse(queue.isJitterBufferingForTest())

        val (first, wait1) = queue.pollStep()
        assertEquals(0L, wait1)
        assertEquals(1.toByte(), first!!.pcmBytes[0])
        assertEquals(gen1, first.flushGeneration)
        assertTrue(queue.hasPendingAudio())
        queue.finishWrite(first.flushGeneration, estimatedPlaybackEndAtMs = nowMs + 75L)

        val (second, wait2) = queue.pollStep()
        assertEquals(0L, wait2)
        assertEquals(2.toByte(), second!!.pcmBytes[0])
        queue.finishWrite(second.flushGeneration, estimatedPlaybackEndAtMs = nowMs + 150L)
        assertFalse(queue.hasPendingAudio())
    }

    @Test
    fun playbackQueueFlushesShortUtteranceAfterJitterTimeout() {
        var nowMs = 5_000L
        val queue = VoicePlaybackQueue(
            minJitterBytes = 7200,
            jitterTimeoutMs = 120L,
            maxQueuedBytes = 32_768,
            idleRebufferMs = 450L,
            clockMs = { nowMs }
        )
        queue.enqueue(ByteArray(1200) { 7 })
        assertEquals(null to 120L, queue.pollStep())

        nowMs += 120L
        val (item, waitMs) = queue.pollStep()
        assertEquals(0L, waitMs)
        assertEquals(1200, item!!.pcmBytes.size)
        assertEquals(7.toByte(), item.pcmBytes[0])
        queue.finishWrite(item.flushGeneration, estimatedPlaybackEndAtMs = nowMs + 25L)
    }

    @Test
    fun playbackQueueAvoidsMidSentenceRebufferingButRearmsAfterRealTurnPause() {
        var nowMs = 10_000L
        val queue = VoicePlaybackQueue(
            minJitterBytes = 7200,
            jitterTimeoutMs = 120L,
            maxQueuedBytes = 65_536,
            idleRebufferMs = 450L,
            clockMs = { nowMs }
        )
        queue.enqueue(ByteArray(7200) { 1 })
        val (first, _) = queue.pollStep()
        // AudioTrack will finish playing at nowMs + 150ms = 10_150ms
        queue.finishWrite(first!!.flushGeneration, estimatedPlaybackEndAtMs = nowMs + 150L)

        // Next mid-sentence chunk arrives 200ms after estimated playback end (< 450ms idle threshold)
        nowMs = 10_350L
        queue.enqueue(ByteArray(2400) { 2 })
        assertFalse("Should not re-enter jitter pre-buffering on brief clause pause", queue.isJitterBufferingForTest())
        val (midChunk, midWait) = queue.pollStep()
        assertEquals(0L, midWait)
        assertEquals(2.toByte(), midChunk!!.pcmBytes[0])
        queue.finishWrite(midChunk.flushGeneration, estimatedPlaybackEndAtMs = nowMs + 50L)

        // After a genuine turn silence (>= 450ms past playback end), jitter pre-buffering re-arms
        nowMs = 10_900L
        queue.enqueue(ByteArray(2400) { 3 })
        assertTrue("Should re-arm jitter pre-buffering after real turn pause", queue.isJitterBufferingForTest())
        assertEquals(null to 120L, queue.pollStep())
    }

    @Test
    fun playbackQueueClearBumpsGenerationInvalidatesInFlightAndBoundsMemory() {
        var nowMs = 20_000L
        val queue = VoicePlaybackQueue(
            minJitterBytes = 4000,
            jitterTimeoutMs = 120L,
            maxQueuedBytes = 8000,
            idleRebufferMs = 450L,
            clockMs = { nowMs }
        )
        // Bounded FIFO eviction keeps newest chunks without blocking
        queue.enqueue(ByteArray(4000) { 1 })
        queue.enqueue(ByteArray(4000) { 2 })
        queue.enqueue(ByteArray(4000) { 3 })
        assertEquals(8000, queue.queuedBytesForTest())
        val (item, _) = queue.pollStep()
        assertEquals(2.toByte(), item!!.pcmBytes[0])
        assertTrue(queue.hasPendingAudio())

        // Interrupt/clear bumps flushGeneration and drops remaining queued chunks + active flag immediately
        val nextGen = queue.clear()
        assertTrue(nextGen > item.flushGeneration)
        assertEquals(0, queue.queuedBytesForTest())
        assertFalse(queue.hasPendingAudio())
        assertTrue(queue.isJitterBufferingForTest())

        // Stale finishWrite must not affect new generation state
        queue.finishWrite(item.flushGeneration, estimatedPlaybackEndAtMs = nowMs + 500L)
        assertFalse(queue.hasPendingAudio())

        // Stop signals worker exit cleanly and rejects subsequent enqueues
        val stopGen = queue.stop()
        assertTrue(stopGen > nextGen)
        assertEquals(-1L, queue.enqueue(ByteArray(1000) { 9 }))
        assertEquals(null to 0L, queue.pollStep())
    }

    @Test
    fun requiresForegroundServiceSupportForScreenOffFullDuplex() {
        assertFalse(
            VoiceCallManager.shouldKeepFullDuplexOnBackground(
                isScreenOff = true,
                isKeyguardLocked = false,
                hasForegroundServiceSupport = false
            )
        )
        assertFalse(
            VoiceCallManager.shouldKeepFullDuplexOnBackground(
                isScreenOff = false,
                isKeyguardLocked = true,
                hasForegroundServiceSupport = false
            )
        )
        assertFalse(
            VoiceCallManager.shouldKeepFullDuplexOnBackground(
                isScreenOff = true,
                isKeyguardLocked = true,
                hasForegroundServiceSupport = false
            )
        )
        assertTrue(
            VoiceCallManager.shouldKeepFullDuplexOnBackground(
                isScreenOff = true,
                isKeyguardLocked = false,
                hasForegroundServiceSupport = true
            )
        )
    }

    @Test
    fun transitionsScreenOffCallToStandbyOnlyWhenUnlockedOutsideApp() {
        // Unlocked into home/other app while Activity stays stopped -> must transition to standby
        assertTrue(
            VoiceCallManager.shouldTransitionScreenOffToStandbyAfterUnlock(
                isInCall = true,
                isScreenOffCall = true,
                isAppBackgrounded = false,
                isActivityForeground = false,
                isScreenInteractive = true,
                isKeyguardLocked = false
            )
        )
        // Merely glancing at lock screen (still locked) -> stay in screen-off full duplex
        assertFalse(
            VoiceCallManager.shouldTransitionScreenOffToStandbyAfterUnlock(
                isInCall = true,
                isScreenOffCall = true,
                isAppBackgrounded = false,
                isActivityForeground = false,
                isScreenInteractive = true,
                isKeyguardLocked = true
            )
        )
        // Screen turned off again before grace expired -> stay in screen-off full duplex
        assertFalse(
            VoiceCallManager.shouldTransitionScreenOffToStandbyAfterUnlock(
                isInCall = true,
                isScreenOffCall = true,
                isAppBackgrounded = false,
                isActivityForeground = false,
                isScreenInteractive = false,
                isKeyguardLocked = false
            )
        )
        // Unlocked back into Multigravity foreground -> stay active
        assertFalse(
            VoiceCallManager.shouldTransitionScreenOffToStandbyAfterUnlock(
                isInCall = true,
                isScreenOffCall = true,
                isAppBackgrounded = false,
                isActivityForeground = true,
                isScreenInteractive = true,
                isKeyguardLocked = false
            )
        )
        // Already in standby or explicitly unmuted while unlocked -> no redundant transition
        assertFalse(
            VoiceCallManager.shouldTransitionScreenOffToStandbyAfterUnlock(
                isInCall = true,
                isScreenOffCall = false,
                isAppBackgrounded = false,
                isActivityForeground = false,
                isScreenInteractive = true,
                isKeyguardLocked = false
            )
        )
        assertFalse(
            VoiceCallManager.shouldTransitionScreenOffToStandbyAfterUnlock(
                isInCall = true,
                isScreenOffCall = true,
                isAppBackgrounded = true,
                isActivityForeground = false,
                isScreenInteractive = true,
                isKeyguardLocked = false
            )
        )
    }

    @Test
    fun marksScreenOffOnNotificationUnmuteAndBindsMatchingVolumeStream() {
        assertTrue(VoiceCallManager.shouldMarkScreenOffOnNotificationUnmute(isScreenOff = true, isKeyguardLocked = false))
        assertTrue(VoiceCallManager.shouldMarkScreenOffOnNotificationUnmute(isScreenOff = false, isKeyguardLocked = true))
        assertFalse(VoiceCallManager.shouldMarkScreenOffOnNotificationUnmute(isScreenOff = false, isKeyguardLocked = false))

        assertEquals(AudioManager.STREAM_VOICE_CALL, VoiceCallManager.resolveVolumeControlStream(useMediaPlayback = false))
        assertEquals(AudioManager.STREAM_MUSIC, VoiceCallManager.resolveVolumeControlStream(useMediaPlayback = true))
    }

    @Test
    fun playbackQueueDecouplesProducerFromBlockedConsumerAndExitsCleanlyOnStop() {
        val queue = VoicePlaybackQueue(
            minJitterBytes = 100,
            jitterTimeoutMs = 50L,
            maxQueuedBytes = 1024,
            idleRebufferMs = 450L,
            clockMs = { System.nanoTime() / 1_000_000L }
        )
        val consumerBlocked = java.util.concurrent.CountDownLatch(1)
        val releaseConsumer = java.util.concurrent.CountDownLatch(1)
        val consumedOrder = java.util.Collections.synchronizedList(mutableListOf<Byte>())
        val worker = Thread {
            while (true) {
                val item = queue.takeNextOrWait() ?: break
                consumedOrder.add(item.pcmBytes[0])
                if (item.pcmBytes[0] == 1.toByte()) {
                    consumerBlocked.countDown()
                    releaseConsumer.await(2, java.util.concurrent.TimeUnit.SECONDS)
                }
                queue.finishWrite(item.flushGeneration)
            }
        }.apply { isDaemon = true; start() }

        // First chunk reaches threshold and blocks inside consumer's simulated AudioTrack.write()
        queue.enqueue(ByteArray(100) { 1 })
        assertTrue("Consumer should pick up first chunk promptly", consumerBlocked.await(2, java.util.concurrent.TimeUnit.SECONDS))

        // Producer (simulated OkHttp reader thread) enqueues additional chunks without blocking
        val startNs = System.nanoTime()
        queue.enqueue(ByteArray(100) { 2 })
        queue.enqueue(ByteArray(100) { 3 })
        val elapsedMs = (System.nanoTime() - startNs) / 1_000_000L
        assertTrue("Enqueue must stay non-blocking while consumer is blocked (took ${elapsedMs}ms)", elapsedMs < 100L)

        // Unblock consumer and confirm FIFO drain + clean thread exit on stop()
        releaseConsumer.countDown()
        val deadline = System.currentTimeMillis() + 2_000L
        while (consumedOrder.size < 3 && System.currentTimeMillis() < deadline) {
            Thread.sleep(10)
        }
        assertEquals(listOf<Byte>(1, 2, 3), consumedOrder)

        queue.stop()
        worker.join(2_000L)
        assertFalse("Playback worker thread must exit cleanly after stop()", worker.isAlive)
    }
}
