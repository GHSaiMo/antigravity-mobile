package com.antigravity.mobile.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.VoiceDictationMode
import com.antigravity.mobile.data.service.hasExplicitVoiceDictationMode
import com.antigravity.mobile.data.service.voiceDictationMode
import com.antigravity.mobile.data.service.voiceDictationModeFlow
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.VoiceCallManager
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic

/**
 * Standalone voice dictation + real-time voice call settings rows for
 * `Settings -> Input & Interaction` (`InputInteractionSubpageContent` inside the `输入栏` card).
 *
 * Matches iOS `InputInteractionSettingsView`:
 * 1. 3-way segmented picker `语音输入（听写）` (`关闭` / `按住长条` / `常驻麦克风`) with dynamic mode subtitle
 * 2. Conditional `松手后直接发送` toggle shown only under `HOLD_BAR`
 * 3. Independent `实时语音对话` toggle underneath (decoupled from dictation mode)
 */
@Composable
fun VoiceDictationSettingsSection(
    prefs: PreferencesManager,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val haptic = rememberHaptic()

    val voiceDictationMode by prefs.voiceDictationModeFlow.collectAsState()
    val dictationHoldToTalkAutoSend by prefs.dictationHoldToTalkAutoSendFlow.collectAsState()
    val enableVoiceMode by prefs.enableVoiceModeFlow.collectAsState()

    val modeSubtitle = when (voiceDictationMode) {
        VoiceDictationMode.OFF ->
            "默认关闭，不额外占用输入栏空间；仍可通过快捷指令直接开启听写。".loc
        VoiceDictationMode.HOLD_BAR ->
            "在输入框左侧显示语音/键盘切换键，按住长条零延迟说话并记住上次状态。".loc
        VoiceDictationMode.ALWAYS_MIC ->
            "输入框仅用于打字；右侧常驻麦克风支持轻点锁定、按住即发、上滑锁定、左滑删除。".loc
    }

    Column(modifier = modifier.fillMaxWidth()) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(
                    text = "语音输入（听写）".loc,
                    color = colors.textPrimary,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.Medium
                )
                Text(
                    text = modeSubtitle,
                    color = colors.textSecondary,
                    fontSize = 12.sp,
                    lineHeight = 16.sp
                )
            }

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(10.dp))
                    .background(colors.surfaceVariant)
                    .padding(3.dp),
                horizontalArrangement = Arrangement.spacedBy(3.dp)
            ) {
                listOf(
                    VoiceDictationMode.OFF to "关闭".loc,
                    VoiceDictationMode.HOLD_BAR to "按住长条".loc,
                    VoiceDictationMode.ALWAYS_MIC to "常驻麦克风".loc
                ).forEach { (mode, label) ->
                    val selected = voiceDictationMode == mode
                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .clip(RoundedCornerShape(8.dp))
                            .background(
                                if (selected) colors.accentIndigo.copy(alpha = 0.16f)
                                else Color.Transparent
                            )
                            .border(
                                width = if (selected) 1.dp else 0.dp,
                                color = if (selected) colors.accentIndigo.copy(alpha = 0.55f) else Color.Transparent,
                                shape = RoundedCornerShape(8.dp)
                            )
                            .clickable {
                                if (!selected) {
                                    haptic.light()
                                    prefs.voiceDictationMode = mode
                                }
                            }
                            .padding(horizontal = 6.dp, vertical = 8.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        Text(
                            text = label,
                            color = if (selected) colors.accentIndigo else colors.textSecondary,
                            fontSize = 12.5.sp,
                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
            }
        }

        if (voiceDictationMode == VoiceDictationMode.HOLD_BAR) {
            HorizontalDivider(
                color = colors.separator.copy(alpha = 0.35f),
                thickness = 0.5.dp,
                modifier = Modifier.padding(start = 16.dp)
            )
            CompactSubpageToggleRow(
                title = "松手后直接发送".loc,
                subtitle = "默认关闭：松手后将识别文字填入输入框确认后再发；开启后松手定稿将自动发送。".loc,
                checked = dictationHoldToTalkAutoSend,
                enabled = true,
                onCheckedChange = {
                    haptic.light()
                    prefs.dictationHoldToTalkAutoSend = it
                }
            )
        }

        HorizontalDivider(
            color = colors.separator.copy(alpha = 0.35f),
            thickness = 0.5.dp,
            modifier = Modifier.padding(start = 16.dp)
        )

        CompactSubpageToggleRow(
            title = "实时语音对话".loc,
            subtitle = "开启后，输入框为空且空闲时右侧按钮支持实时双工语音通话（与语音输入独立）。".loc,
            checked = enableVoiceMode,
            enabled = true,
            onCheckedChange = { enabled ->
                haptic.light()
                // Persist current dictation mode explicitly before toggling Real-Time Voice Call
                // on a fresh install so legacy migration cannot flip dictation on after restart.
                if (!prefs.hasExplicitVoiceDictationMode()) {
                    prefs.voiceDictationMode = prefs.voiceDictationMode
                }
                prefs.enableVoiceMode = enabled
                if (!enabled && VoiceCallManager.isAnyActiveCall()) {
                    VoiceCallManager.getInstance(context).endCall()
                }
            }
        )
    }
}
