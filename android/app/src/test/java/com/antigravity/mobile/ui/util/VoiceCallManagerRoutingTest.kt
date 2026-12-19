package com.antigravity.mobile.ui.util

import android.media.AudioDeviceInfo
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
}
