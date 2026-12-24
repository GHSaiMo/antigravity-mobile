package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import android.widget.Toast
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.VolumeOff
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.MicOff
import androidx.compose.material.icons.filled.Stop
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.VoiceCallManager
import com.antigravity.mobile.ui.util.VoiceCallState
import com.antigravity.mobile.ui.util.VoiceTranscriptRole
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.launch
import java.util.Locale

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun VoiceCallCard(
    voiceCall: VoiceCallManager,
    isAgentRunning: Boolean,
    onStopAgentTask: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val context = LocalContext.current
    val prefs = remember(context) { PreferencesManager.shared(context.applicationContext) }
    val voiceScope = rememberCoroutineScope()
    val currentVoiceName by prefs.voiceNameFlow.collectAsState()
    val availableVoices by prefs.availableVoicesFlow.collectAsState()
    var voiceSettingsSupported by remember { mutableStateOf<Boolean?>(null) }
    var showVoiceMenu by remember { mutableStateOf(false) }

    LaunchedEffect(Unit) {
        if (prefs.isPaired() && !prefs.isDemoMode) {
            ApiClient.defaultInstance?.fetchVoiceSettings()?.onSuccess { vState ->
                voiceSettingsSupported = vState.supported
                prefs.voiceName = vState.voiceName
                prefs.updateAvailableVoices(vState.availableVoices)
            }?.onFailure { err ->
                if (err is ApiClient.VoiceSettingsUnsupportedException) {
                    voiceSettingsSupported = false
                }
            }
        }
    }

    // 语音通话期间保持屏幕常亮活跃，避免手机自动休眠/熄屏断流
    val currentView = LocalView.current
    DisposableEffect(currentView) {
        val previous = currentView.keepScreenOn
        currentView.keepScreenOn = true
        onDispose {
            currentView.keepScreenOn = previous
        }
    }

    val callState by voiceCall.callState.collectAsState()
    val durationSeconds by voiceCall.durationSeconds.collectAsState()
    val isMicMuted by voiceCall.isMicMuted.collectAsState()
    val isSpeakerMuted by voiceCall.isSpeakerMuted.collectAsState()
    val playbackSpeed by voiceCall.playbackSpeed.collectAsState()
    val isAgentSpeaking by voiceCall.isAgentSpeaking.collectAsState()
    val isMediaEchoGateActive by voiceCall.isMediaEchoGateActive.collectAsState()
    val soundLevels by voiceCall.soundLevels.collectAsState()
    val liveTranscriptText by voiceCall.liveTranscriptText.collectAsState()
    val liveTranscriptRole by voiceCall.liveTranscriptRole.collectAsState()

    val cyanColor = Color(0xFF06B6D4)
    val greenColor = Color(0xFF10B981)
    val orangeColor = Color(0xFFF59E0B)
    val redColor = Color(0xFFEF4444)

    val statusDotColor = when (callState) {
        VoiceCallState.CONNECTING, VoiceCallState.RECONNECTING -> orangeColor
        VoiceCallState.LISTENING -> if (isAgentSpeaking) cyanColor else greenColor
        VoiceCallState.FAILED -> redColor
        VoiceCallState.IDLE -> colors.textMuted
    }

    val statusTimerLabel = when (callState) {
        VoiceCallState.CONNECTING -> "连接中".loc
        VoiceCallState.RECONNECTING -> "重连中".loc
        else -> {
            val minutes = durationSeconds / 60
            val seconds = durationSeconds % 60
            String.format(Locale.US, "%02d:%02d", minutes, seconds)
        }
    }

    val speedLabel = if ((playbackSpeed * 10.0) % 1.0 == 0.0) {
        String.format(Locale.US, "%.1fx", playbackSpeed)
    } else {
        String.format(Locale.US, "%.2fx", playbackSpeed)
    }

    val effectiveTranscript = when {
        liveTranscriptText.isNotBlank() -> liveTranscriptText
        callState == VoiceCallState.CONNECTING -> "正在准备麦克风与连接语音服务...".loc
        callState == VoiceCallState.RECONNECTING -> "语音服务重连中...".loc
        else -> ""
    }
    val effectiveRole = when {
        liveTranscriptText.isNotBlank() -> liveTranscriptRole
        else -> VoiceTranscriptRole.AI
    }

    Column(
        modifier = modifier
            .fillMaxWidth()
            .background(colors.surfaceVariant, RoundedCornerShape(14.dp))
            .border(
                width = 0.75.dp,
                color = if (isAgentSpeaking) cyanColor.copy(alpha = 0.4f) else colors.accentIndigo.copy(alpha = 0.28f),
                shape = RoundedCornerShape(16.dp)
            )
            .padding(horizontal = 14.dp, vertical = 11.dp),
        verticalArrangement = Arrangement.spacedBy(7.dp)
    ) {
        AnimatedVisibility(
            visible = effectiveTranscript.isNotBlank(),
            enter = expandVertically() + fadeIn(),
            exit = shrinkVertically() + fadeOut()
        ) {
            Row(
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 2.dp, bottom = 2.dp)
            ) {
                Box(
                    modifier = Modifier
                        .padding(top = 1.5.dp)
                        .clip(RoundedCornerShape(50))
                        .background(if (effectiveRole == VoiceTranscriptRole.AI) cyanColor else colors.accentIndigo)
                        .padding(horizontal = 6.dp, vertical = 1.5.dp),
                    contentAlignment = Alignment.Center
                ) {
                    Text(
                        text = if (effectiveRole == VoiceTranscriptRole.AI) "AI" else "我".loc,
                        color = Color.White,
                        fontSize = 10.sp,
                        fontWeight = FontWeight.Bold
                    )
                }

                Text(
                    text = effectiveTranscript,
                    color = colors.textPrimary.copy(alpha = 0.92f),
                    fontSize = 13.sp,
                    lineHeight = 18.sp,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier
                        .weight(1f)
                        .heightIn(min = 36.dp)
                )
            }
        }

        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            // Status dot + MM:SS timer
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                modifier = Modifier.widthIn(min = 58.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(8.dp)
                        .clip(CircleShape)
                        .background(statusDotColor)
                )
                Text(
                    text = statusTimerLabel,
                    color = colors.textPrimary,
                    fontSize = 12.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    fontFamily = FontFamily.Monospace
                )
            }

            // Wide dual-color dynamic waveform (tap while AI speaks in media speaker mode to interrupt)
            Row(
                modifier = Modifier
                    .weight(1f)
                    .height(26.dp)
                    .then(
                        if (isMediaEchoGateActive && isAgentSpeaking) {
                            Modifier
                                .clip(RoundedCornerShape(6.dp))
                                .clickable {
                                    haptic.light()
                                    voiceCall.interruptAgentPlayback()
                                }
                        } else {
                            Modifier
                        }
                    ),
                horizontalArrangement = Arrangement.spacedBy(2.5.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                soundLevels.forEach { level ->
                    val barHeight by animateDpAsState(
                        targetValue = (level * 24).coerceIn(4f, 24f).dp,
                        animationSpec = tween(durationMillis = 80),
                        label = "voiceWaveform"
                    )
                    val barColor = when {
                        isMicMuted && !isAgentSpeaking -> colors.textMuted.copy(alpha = 0.35f)
                        isAgentSpeaking -> cyanColor
                        else -> colors.accentIndigo
                    }
                    Box(
                        modifier = Modifier
                            .width(3.dp)
                            .height(barHeight)
                            .clip(RoundedCornerShape(1.5.dp))
                            .background(barColor)
                    )
                }
            }

            // Controls: Speed pill, Mic Mute, Speaker Mute, optional Stop Agent Task
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(7.dp)
            ) {
                Box {
                    val voicePickerLabel = "下次会话音色".loc
                    val canPickVoice = prefs.isPaired() && !prefs.isDemoMode && voiceSettingsSupported != false
                    Box(
                        modifier = Modifier
                            .height(28.dp)
                            .clip(RoundedCornerShape(50))
                            .background(colors.surface)
                            .combinedClickable(
                                role = Role.Button,
                                onLongClickLabel = if (canPickVoice) voicePickerLabel else null,
                                onClick = {
                                    haptic.light()
                                    voiceCall.cyclePlaybackSpeed()
                                },
                                onLongClick = if (canPickVoice) {
                                    {
                                        haptic.medium()
                                        showVoiceMenu = true
                                    }
                                } else null
                            )
                            .padding(horizontal = 8.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        Text(
                            text = speedLabel,
                            color = colors.textPrimary,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.Bold
                        )
                    }
                    DropdownMenu(
                        expanded = showVoiceMenu,
                        onDismissRequest = { showVoiceMenu = false }
                    ) {
                        DropdownMenuItem(
                            text = {
                                Text(
                                    text = "下次会话音色".loc,
                                    color = colors.textMuted,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.SemiBold
                                )
                            },
                            enabled = false,
                            onClick = {}
                        )
                        HorizontalDivider(color = colors.separator.copy(alpha = 0.35f), thickness = 0.5.dp)
                        availableVoices.forEach { option ->
                            val selected = option.equals(currentVoiceName, ignoreCase = true)
                            DropdownMenuItem(
                                text = {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.SpaceBetween,
                                        modifier = Modifier.fillMaxWidth()
                                    ) {
                                        Text(
                                            text = option,
                                            color = if (selected) colors.accentIndigo else colors.textPrimary,
                                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal
                                        )
                                        if (selected) {
                                            Spacer(modifier = Modifier.width(12.dp))
                                            Icon(
                                                imageVector = Icons.Default.Check,
                                                contentDescription = null,
                                                tint = colors.accentIndigo,
                                                modifier = Modifier.size(16.dp)
                                            )
                                        }
                                    }
                                },
                                onClick = {
                                    showVoiceMenu = false
                                    if (selected) return@DropdownMenuItem
                                    haptic.light()
                                    val previous = currentVoiceName
                                    prefs.voiceName = option
                                    voiceScope.launch {
                                        val res = ApiClient.defaultInstance?.setVoiceName(option)
                                        if (res == null) {
                                            prefs.voiceName = previous
                                            Toast.makeText(context, "同步失败，请检查网关连接".loc, Toast.LENGTH_SHORT).show()
                                        } else {
                                            res.onSuccess { confirmed ->
                                                voiceSettingsSupported = confirmed.supported
                                                prefs.voiceName = confirmed.voiceName
                                                prefs.updateAvailableVoices(confirmed.availableVoices)
                                                Toast.makeText(
                                                    context,
                                                    "${confirmed.voiceName} · ${"下次实时语音会话生效".loc}",
                                                    Toast.LENGTH_SHORT
                                                ).show()
                                            }.onFailure { err ->
                                                prefs.voiceName = previous
                                                val msg = if (err is ApiClient.VoiceSettingsUnsupportedException) {
                                                    voiceSettingsSupported = false
                                                    "当前电脑网关版本较旧，不支持切换「语音音色」，请先运行 mgy update 升级网关。".loc
                                                } else {
                                                    "同步失败，请检查网关连接".loc
                                                }
                                                Toast.makeText(context, msg, Toast.LENGTH_LONG).show()
                                            }
                                        }
                                    }
                                }
                            )
                        }
                    }
                }

                Box(
                    modifier = Modifier
                        .size(28.dp)
                        .clip(CircleShape)
                        .background(if (isMicMuted) redColor else colors.surface)
                        .clickable(role = Role.Button) {
                            haptic.light()
                            voiceCall.toggleMicMute()
                        },
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = if (isMicMuted) Icons.Default.MicOff else Icons.Default.Mic,
                        contentDescription = if (isMicMuted) "取消静音麦克风".loc else "静音麦克风".loc,
                        tint = if (isMicMuted) Color.White else colors.textPrimary,
                        modifier = Modifier.size(14.dp)
                    )
                }

                Box(
                    modifier = Modifier
                        .size(28.dp)
                        .clip(CircleShape)
                        .background(if (isSpeakerMuted) orangeColor else colors.surface)
                        .clickable(role = Role.Button) {
                            haptic.light()
                            voiceCall.toggleSpeakerMute()
                        },
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = if (isSpeakerMuted) Icons.AutoMirrored.Filled.VolumeOff else Icons.AutoMirrored.Filled.VolumeUp,
                        contentDescription = if (isSpeakerMuted) "开启AI外放".loc else "静音AI外放".loc,
                        tint = if (isSpeakerMuted) Color.White else colors.textPrimary,
                        modifier = Modifier.size(14.dp)
                    )
                }

                if (isAgentRunning) {
                    Box(
                        modifier = Modifier
                            .size(28.dp)
                            .clip(CircleShape)
                            .background(redColor.copy(alpha = 0.88f))
                            .clickable(role = Role.Button) {
                                haptic.medium()
                                onStopAgentTask()
                            },
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Default.Stop,
                            contentDescription = "停止当前任务".loc,
                            tint = Color.White,
                            modifier = Modifier.size(14.dp)
                        )
                    }
                }
            }
        }
    }
}
