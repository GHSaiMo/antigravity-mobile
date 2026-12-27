package com.antigravity.mobile.ui.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AlarmOn
import androidx.compose.material.icons.filled.AttachFile
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material.icons.filled.CalendarToday
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.ErrorOutline
import androidx.compose.material.icons.filled.Info
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Schedule
import androidx.compose.material.icons.filled.WbTwilight
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DatePicker
import androidx.compose.material3.DatePickerDefaults
import androidx.compose.material3.DatePickerDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.SelectableDates
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TimePicker
import androidx.compose.material3.TimePickerDefaults
import androidx.compose.material3.rememberDatePickerState
import androidx.compose.material3.rememberTimePickerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.antigravity.mobile.data.model.ModelDefaults
import com.antigravity.mobile.data.model.ModelOption
import com.antigravity.mobile.data.model.ScheduledPromptItem
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.modelProviderAccent
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import com.antigravity.mobile.ui.viewmodel.QuotaResetPresetInfo
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.time.Instant
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.ZoneId
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit
import java.util.Locale

private val SCHED_CLOCK_FMT: DateTimeFormatter = DateTimeFormatter.ofPattern("HH:mm", Locale.US)
private val SCHED_DATE_FMT: DateTimeFormatter = DateTimeFormatter.ofPattern("yyyy-MM-dd", Locale.US)
private val SCHED_MMDD_HHMM_FMT: DateTimeFormatter = DateTimeFormatter.ofPattern("MM/dd HH:mm", Locale.US)

private val TEAL_ACCENT_DARK = Color(0xFF2DD4BF)
private val TEAL_ACCENT_LIGHT = Color(0xFF0D9488)

private fun computeRelativeFutureMs(minutesAhead: Long, nowMs: Long = System.currentTimeMillis()): Long {
    val raw = Instant.ofEpochMilli(nowMs).plus(minutesAhead, ChronoUnit.MINUTES)
    val rounded = raw.truncatedTo(ChronoUnit.MINUTES)
    val finalInstant = if (rounded.toEpochMilli() < nowMs + (minutesAhead * 60_000L) - 20_000L) {
        rounded.plus(1, ChronoUnit.MINUTES)
    } else {
        rounded
    }
    return finalInstant.toEpochMilli()
}

private fun computeTomorrowMorningMs(nowMs: Long = System.currentTimeMillis(), zoneId: ZoneId = ZoneId.systemDefault()): Long {
    val tomorrow = Instant.ofEpochMilli(nowMs).atZone(zoneId).toLocalDate().plusDays(1)
    return tomorrow.atTime(9, 0).atZone(zoneId).toInstant().toEpochMilli()
}

internal fun formatRelativeCountdownLabel(targetMs: Long, nowMs: Long = System.currentTimeMillis()): Pair<String, Boolean> {
    val diffMs = targetMs - nowMs
    if (diffMs < 30_000L) {
        return "需晚于当前至少 30 秒".loc to true
    }
    if (diffMs > 30L * 24L * 3600L * 1000L) {
        return "最多支持提前 30 天预约".loc to true
    }
    val totalMinutes = ((diffMs + 30_000L) / 60_000L).coerceAtLeast(1L)
    if (diffMs < 60_000L) {
        return "不足 1 分钟".loc to false
    }
    val days = totalMinutes / (24L * 60L)
    val hours = (totalMinutes % (24L * 60L)) / 60L
    val mins = totalMinutes % 60L
    val text = when {
        days >= 1L -> "约 %d 天后".loc(days.toInt())
        hours >= 1L && mins > 0L -> "约 %1\$d 小时 %2\$d 分钟后".loc(hours.toInt(), mins.toInt())
        hours >= 1L -> "约 %d 小时后".loc(hours.toInt())
        else -> "约 %d 分钟后".loc(totalMinutes.toInt())
    }
    return text to false
}

internal fun formatScheduleDateTimeShort(epochMs: Long, nowMs: Long = System.currentTimeMillis(), zoneId: ZoneId = ZoneId.systemDefault()): String {
    if (epochMs <= 0L) return "--:--"
    return runCatching {
        val target = Instant.ofEpochMilli(epochMs).atZone(zoneId)
        val today = Instant.ofEpochMilli(nowMs).atZone(zoneId).toLocalDate()
        val clock = target.format(SCHED_CLOCK_FMT)
        when (target.toLocalDate()) {
            today -> "今天 %s".loc(clock)
            today.plusDays(1) -> "明天 %s".loc(clock)
            else -> target.format(SCHED_MMDD_HHMM_FMT)
        }
    }.getOrDefault("--:--")
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun SchedulePromptDialog(
    initialText: String,
    initialModelId: String,
    availableModels: List<ModelOption>,
    editingItem: ScheduledPromptItem? = null,
    lockedAttachmentCount: Int = 0,
    existingSchedules: List<ScheduledPromptItem> = emptyList(),
    graceWindowSec: Int = 1200,
    resolveQuotaReset5h: suspend (modelId: String) -> QuotaResetPresetInfo?,
    onDismiss: () -> Unit,
    onSubmit: suspend (
        text: String,
        deliverAtMs: Long,
        triggerKind: String,
        modelId: String?,
        modelName: String?
    ) -> Result<ScheduledPromptItem>
) {
    val colors = AntigravityTheme.colors
    val tealAccent = if (colors.isDark) TEAL_ACCENT_DARK else TEAL_ACCENT_LIGHT
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()
    val zoneId = remember { ZoneId.systemDefault() }
    val isEditMode = editingItem != null

    val initialNowMs = remember { System.currentTimeMillis() }
    var nowTickMs by remember { mutableLongStateOf(initialNowMs) }
    LaunchedEffect(Unit) {
        while (true) {
            delay(15_000L)
            nowTickMs = System.currentTimeMillis()
        }
    }

    var promptText by remember(editingItem?.id) {
        mutableStateOf(editingItem?.text ?: initialText)
    }
    var selectedModelId by remember(editingItem?.id) {
        mutableStateOf(
            editingItem?.targetModel?.trim()?.takeIf { it.isNotEmpty() }
                ?: initialModelId
        )
    }
    var selectedDeliverAtMs by remember(editingItem?.id) {
        val defaultMs = if (editingItem != null && !editingItem.isError && editingItem.deliverAtMs > initialNowMs + 60_000L) {
            editingItem.deliverAtMs
        } else {
            computeRelativeFutureMs(15L, initialNowMs)
        }
        mutableLongStateOf(defaultMs)
    }
    var selectedTriggerKind by remember(editingItem?.id) {
        val initialKind = if (editingItem != null && !editingItem.isError && editingItem.deliverAtMs > initialNowMs + 60_000L) {
            editingItem.triggerKind.ifBlank { ScheduledPromptItem.TRIGGER_CUSTOM }
        } else {
            ScheduledPromptItem.TRIGGER_PRESET_15M
        }
        mutableStateOf(initialKind)
    }

    var quotaReset5h by remember { mutableStateOf<QuotaResetPresetInfo?>(null) }
    LaunchedEffect(selectedModelId) {
        quotaReset5h = resolveQuotaReset5h(selectedModelId)
    }

    var showModelPicker by remember { mutableStateOf(false) }
    var showDatePicker by remember { mutableStateOf(false) }
    var showTimePicker by remember { mutableStateOf(false) }
    var isSubmitting by remember { mutableStateOf(false) }
    var submitError by remember { mutableStateOf<String?>(null) }

    val sortedModels = remember(availableModels) {
        ModelDefaults.allSortedOptions(availableModels)
    }
    val selectedModelCompact = remember(selectedModelId, sortedModels, L10n.currentLang) {
        if (selectedModelId.isBlank()) "默认模型".loc
        else ModelDefaults.compactDisplayName(selectedModelId, sortedModels, L10n.currentLang)
    }
    val selectedModelFullName = remember(selectedModelId, sortedModels) {
        selectedModelId.takeIf { it.isNotBlank() }?.let { ModelDefaults.displayName(it, sortedModels) }
    }
    val selectedProviderColor = colors.modelProviderAccent(ModelDefaults.providerKind(selectedModelId))

    val effectiveAttachmentCount = if (editingItem != null) editingItem.effectiveAttachmentCount else lockedAttachmentCount
    val hasContent = promptText.trim().isNotEmpty() || effectiveAttachmentCount > 0
    val (countdownLabel, isTimeInvalid) = remember(selectedDeliverAtMs, nowTickMs, L10n.currentLang) {
        formatRelativeCountdownLabel(selectedDeliverAtMs, nowTickMs)
    }
    val canSubmit = hasContent && !isTimeInvalid && !isSubmitting
    val graceWindowMinutes = (graceWindowSec / 60).coerceAtLeast(1)

    val selectedZdt = remember(selectedDeliverAtMs, zoneId) {
        Instant.ofEpochMilli(selectedDeliverAtMs).atZone(zoneId)
    }
    val todayDate = remember(nowTickMs, zoneId) {
        Instant.ofEpochMilli(nowTickMs).atZone(zoneId).toLocalDate()
    }
    val selectedDateDayTag = when (selectedZdt.toLocalDate()) {
        todayDate -> "今天".loc
        todayDate.plusDays(1) -> "明天".loc
        else -> null
    }

    val preset15mMs = remember(nowTickMs) { computeRelativeFutureMs(15L, nowTickMs) }
    val preset1hMs = remember(nowTickMs) { computeRelativeFutureMs(60L, nowTickMs) }
    val preset3hMs = remember(nowTickMs) { computeRelativeFutureMs(180L, nowTickMs) }
    val presetTomorrowMs = remember(nowTickMs, zoneId) { computeTomorrowMorningMs(nowTickMs, zoneId) }

    val otherSchedules = remember(existingSchedules, editingItem?.id) {
        existingSchedules.filter { it.id != editingItem?.id }
    }

    Dialog(
        onDismissRequest = { if (!isSubmitting) onDismiss() },
        properties = DialogProperties(
            usePlatformDefaultWidth = false,
            dismissOnBackPress = !isSubmitting,
            dismissOnClickOutside = false
        )
    ) {
        Surface(
            modifier = Modifier.fillMaxSize(),
            color = colors.background
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .statusBarsPadding()
                    .navigationBarsPadding()
                    .imePadding()
            ) {
                // 1. Top Bar: Cancel | Title | Indigo Schedule/Save pill
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 14.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    TextButton(
                        enabled = !isSubmitting,
                        onClick = {
                            haptic.light()
                            onDismiss()
                        },
                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 4.dp)
                    ) {
                        Text(
                            text = "取消".loc,
                            color = colors.textSecondary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium
                        )
                    }

                    Text(
                        text = if (isEditMode) "编辑定时发送".loc else "定时发送".loc,
                        color = colors.textPrimary,
                        fontSize = 16.5.sp,
                        fontWeight = FontWeight.Bold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )

                    Button(
                        enabled = canSubmit,
                        onClick = {
                            if (!canSubmit) return@Button
                            haptic.medium()
                            isSubmitting = true
                            submitError = null
                            scope.launch {
                                val res = onSubmit(
                                    promptText.trim(),
                                    selectedDeliverAtMs,
                                    selectedTriggerKind,
                                    selectedModelId.takeIf { it.isNotBlank() },
                                    selectedModelFullName
                                )
                                isSubmitting = false
                                res.onSuccess {
                                    onDismiss()
                                }.onFailure { err ->
                                    submitError = err.message?.takeIf { it.isNotBlank() }
                                        ?: if (isEditMode) "更新定时发送失败".loc else "定时发送预约失败".loc
                                }
                            }
                        },
                        shape = CircleShape,
                        colors = ButtonDefaults.buttonColors(
                            containerColor = colors.accentIndigo,
                            contentColor = Color.White,
                            disabledContainerColor = colors.accentIndigo.copy(alpha = 0.35f),
                            disabledContentColor = Color.White.copy(alpha = 0.72f)
                        ),
                        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 7.dp),
                        modifier = Modifier.height(34.dp)
                    ) {
                        if (isSubmitting) {
                            CircularProgressIndicator(
                                color = Color.White,
                                strokeWidth = 2.dp,
                                modifier = Modifier.size(14.dp)
                            )
                        } else {
                            Text(
                                text = if (isEditMode) "保存".loc else "预约".loc,
                                fontSize = 13.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1
                            )
                        }
                    }
                }

                HorizontalDivider(thickness = 0.5.dp, color = colors.separator.copy(alpha = 0.5f))

                // Scrollable Body
                Column(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                        .verticalScroll(rememberScrollState())
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalArrangement = Arrangement.spacedBy(16.dp)
                ) {
                    // 2. Editable Multi-line Prompt Card + Char Count + Metadata Pills
                    Surface(
                        shape = RoundedCornerShape(16.dp),
                        color = colors.surface,
                        border = BorderStroke(0.8.dp, colors.border),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 14.dp, vertical = 12.dp),
                            verticalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            val editorScroll = rememberScrollState()
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .heightIn(min = 112.dp, max = 210.dp)
                                    .verticalScroll(editorScroll)
                            ) {
                                BasicTextField(
                                    value = promptText,
                                    onValueChange = {
                                        promptText = it
                                        if (submitError != null) submitError = null
                                    },
                                    textStyle = TextStyle(
                                        color = colors.textPrimary,
                                        fontSize = 15.5.sp,
                                        lineHeight = 22.sp
                                    ),
                                    cursorBrush = SolidColor(colors.accentIndigo),
                                    modifier = Modifier.fillMaxWidth(),
                                    decorationBox = { innerTextField ->
                                        Box(modifier = Modifier.fillMaxWidth()) {
                                            if (promptText.isEmpty()) {
                                                Text(
                                                    text = "输入到点自动发送的提示词…".loc,
                                                    color = colors.textMuted,
                                                    fontSize = 15.sp,
                                                    lineHeight = 22.sp
                                                )
                                            }
                                            innerTextField()
                                        }
                                    }
                                )
                            }

                            HorizontalDivider(thickness = 0.5.dp, color = colors.separator.copy(alpha = 0.45f))

                            FlowRow(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                                verticalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                // Single-shot scope pill
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .background(tealAccent.copy(alpha = if (colors.isDark) 0.16f else 0.11f))
                                        .padding(horizontal = 9.dp, vertical = 4.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.AlarmOn,
                                        contentDescription = null,
                                        tint = tealAccent,
                                        modifier = Modifier.size(13.dp)
                                    )
                                    Text(
                                        text = "当前对话单次定时".loc,
                                        color = tealAccent,
                                        fontSize = 11.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1
                                    )
                                }

                                // Selectable model pill
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(5.dp),
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .background(colors.surfaceVariant)
                                        .border(0.6.dp, colors.border, CircleShape)
                                        .clickable {
                                            haptic.light()
                                            showModelPicker = true
                                        }
                                        .padding(horizontal = 9.dp, vertical = 4.dp)
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(6.5.dp)
                                            .clip(CircleShape)
                                            .background(selectedProviderColor)
                                    )
                                    Text(
                                        text = selectedModelCompact,
                                        color = colors.textPrimary,
                                        fontSize = 11.5.sp,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                    Icon(
                                        imageVector = Icons.Default.KeyboardArrowDown,
                                        contentDescription = "选择模型".loc,
                                        tint = colors.textSecondary,
                                        modifier = Modifier.size(14.dp)
                                    )
                                }

                                // Locked attachments badge
                                if (effectiveAttachmentCount > 0) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                                        modifier = Modifier
                                            .clip(CircleShape)
                                            .background(colors.accentIndigo.copy(alpha = if (colors.isDark) 0.16f else 0.10f))
                                            .padding(horizontal = 9.dp, vertical = 4.dp)
                                    ) {
                                        Icon(
                                            imageVector = Icons.Default.AttachFile,
                                            contentDescription = null,
                                            tint = colors.accentIndigo,
                                            modifier = Modifier.size(12.5.dp)
                                        )
                                        Text(
                                            text = "已锁定 %d 个附件".loc(effectiveAttachmentCount),
                                            color = colors.accentIndigo,
                                            fontSize = 11.5.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            maxLines = 1
                                        )
                                    }
                                }

                                // Character count pill
                                Text(
                                    text = "%d 字".loc(promptText.length),
                                    color = colors.textMuted,
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.Medium,
                                    modifier = Modifier.padding(horizontal = 4.dp, vertical = 4.dp)
                                )
                            }
                        }
                    }

                    // 3. Quick Presets (2x2 Grid)
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text(
                            text = "快捷时间".loc,
                            color = colors.textSecondary,
                            fontSize = 12.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            modifier = Modifier.padding(horizontal = 2.dp)
                        )

                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            SchedulePresetTile(
                                title = "15 分钟后".loc,
                                subtitle = Instant.ofEpochMilli(preset15mMs).atZone(zoneId).format(SCHED_CLOCK_FMT),
                                icon = Icons.Default.Schedule,
                                selected = selectedTriggerKind == ScheduledPromptItem.TRIGGER_PRESET_15M,
                                accentColor = colors.accentIndigo,
                                onClick = {
                                    haptic.light()
                                    val now = System.currentTimeMillis()
                                    nowTickMs = now
                                    selectedDeliverAtMs = computeRelativeFutureMs(15L, now)
                                    selectedTriggerKind = ScheduledPromptItem.TRIGGER_PRESET_15M
                                    submitError = null
                                },
                                modifier = Modifier.weight(1f)
                            )
                            SchedulePresetTile(
                                title = "1 小时后".loc,
                                subtitle = Instant.ofEpochMilli(preset1hMs).atZone(zoneId).format(SCHED_CLOCK_FMT),
                                icon = Icons.Default.Schedule,
                                selected = selectedTriggerKind == ScheduledPromptItem.TRIGGER_PRESET_1H,
                                accentColor = colors.accentIndigo,
                                onClick = {
                                    haptic.light()
                                    val now = System.currentTimeMillis()
                                    nowTickMs = now
                                    selectedDeliverAtMs = computeRelativeFutureMs(60L, now)
                                    selectedTriggerKind = ScheduledPromptItem.TRIGGER_PRESET_1H
                                    submitError = null
                                },
                                modifier = Modifier.weight(1f)
                            )
                        }

                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            val activeReset = quotaReset5h
                            if (activeReset != null) {
                                SchedulePresetTile(
                                    title = "下次 5h 重置 +1m".loc,
                                    subtitle = "${activeReset.bucketLabel} · ${activeReset.resetClockLabel}",
                                    icon = Icons.Default.Bolt,
                                    selected = selectedTriggerKind == ScheduledPromptItem.TRIGGER_QUOTA_RESET_5H,
                                    accentColor = tealAccent,
                                    onClick = {
                                        haptic.light()
                                        nowTickMs = System.currentTimeMillis()
                                        selectedDeliverAtMs = activeReset.deliverAtMs
                                        selectedTriggerKind = ScheduledPromptItem.TRIGGER_QUOTA_RESET_5H
                                        submitError = null
                                    },
                                    modifier = Modifier.weight(1f)
                                )
                            } else {
                                SchedulePresetTile(
                                    title = "3 小时后".loc,
                                    subtitle = Instant.ofEpochMilli(preset3hMs).atZone(zoneId).format(SCHED_CLOCK_FMT),
                                    icon = Icons.Default.Schedule,
                                    selected = selectedTriggerKind == ScheduledPromptItem.TRIGGER_PRESET_3H,
                                    accentColor = colors.accentIndigo,
                                    onClick = {
                                        haptic.light()
                                        val now = System.currentTimeMillis()
                                        nowTickMs = now
                                        selectedDeliverAtMs = computeRelativeFutureMs(180L, now)
                                        selectedTriggerKind = ScheduledPromptItem.TRIGGER_PRESET_3H
                                        submitError = null
                                    },
                                    modifier = Modifier.weight(1f)
                                )
                            }

                            SchedulePresetTile(
                                title = "明早 09:00".loc,
                                subtitle = Instant.ofEpochMilli(presetTomorrowMs).atZone(zoneId).format(SCHED_MMDD_HHMM_FMT),
                                icon = Icons.Default.WbTwilight,
                                selected = selectedTriggerKind == ScheduledPromptItem.TRIGGER_TOMORROW_MORNING,
                                accentColor = colors.accentOrange,
                                onClick = {
                                    haptic.light()
                                    val now = System.currentTimeMillis()
                                    nowTickMs = now
                                    selectedDeliverAtMs = computeTomorrowMorningMs(now, zoneId)
                                    selectedTriggerKind = ScheduledPromptItem.TRIGGER_TOMORROW_MORNING
                                    submitError = null
                                },
                                modifier = Modifier.weight(1f)
                            )
                        }
                    }

                    // 4. Custom Date + Time Pickers + Live Relative Countdown Pill
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 2.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = "自定义时间".loc,
                                color = colors.textSecondary,
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.SemiBold
                            )

                            Box(
                                modifier = Modifier
                                    .clip(CircleShape)
                                    .background(
                                        if (isTimeInvalid) colors.accentRed.copy(alpha = 0.14f)
                                        else colors.accentIndigo.copy(alpha = if (colors.isDark) 0.18f else 0.11f)
                                    )
                                    .padding(horizontal = 9.dp, vertical = 3.dp)
                            ) {
                                Text(
                                    text = countdownLabel,
                                    color = if (isTimeInvalid) colors.accentRed else colors.accentIndigo,
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1
                                )
                            }
                        }

                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            // Date Picker Trigger
                            Surface(
                                shape = RoundedCornerShape(13.dp),
                                color = colors.surface,
                                border = BorderStroke(
                                    width = if (selectedTriggerKind == ScheduledPromptItem.TRIGGER_CUSTOM) 1.dp else 0.8.dp,
                                    color = if (selectedTriggerKind == ScheduledPromptItem.TRIGGER_CUSTOM) {
                                        colors.accentIndigo.copy(alpha = 0.45f)
                                    } else {
                                        colors.border
                                    }
                                ),
                                modifier = Modifier
                                    .weight(1.2f)
                                    .clip(RoundedCornerShape(13.dp))
                                    .clickable {
                                        haptic.light()
                                        showDatePicker = true
                                    }
                            ) {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(horizontal = 12.dp, vertical = 12.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.CalendarToday,
                                        contentDescription = "选择日期".loc,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(16.dp)
                                    )
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(
                                            text = selectedZdt.format(SCHED_DATE_FMT),
                                            color = colors.textPrimary,
                                            fontSize = 14.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            maxLines = 1
                                        )
                                        if (selectedDateDayTag != null) {
                                            Text(
                                                text = selectedDateDayTag,
                                                color = colors.textSecondary,
                                                fontSize = 11.sp,
                                                maxLines = 1
                                            )
                                        }
                                    }
                                }
                            }

                            // Time Picker Trigger
                            Surface(
                                shape = RoundedCornerShape(13.dp),
                                color = colors.surface,
                                border = BorderStroke(
                                    width = if (selectedTriggerKind == ScheduledPromptItem.TRIGGER_CUSTOM) 1.dp else 0.8.dp,
                                    color = if (selectedTriggerKind == ScheduledPromptItem.TRIGGER_CUSTOM) {
                                        colors.accentIndigo.copy(alpha = 0.45f)
                                    } else {
                                        colors.border
                                    }
                                ),
                                modifier = Modifier
                                    .weight(0.85f)
                                    .clip(RoundedCornerShape(13.dp))
                                    .clickable {
                                        haptic.light()
                                        showTimePicker = true
                                    }
                            ) {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(horizontal = 12.dp, vertical = 12.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.Schedule,
                                        contentDescription = "选择时间".loc,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(17.dp)
                                    )
                                    Text(
                                        text = selectedZdt.format(SCHED_CLOCK_FMT),
                                        color = colors.textPrimary,
                                        fontSize = 15.sp,
                                        fontWeight = FontWeight.Bold,
                                        maxLines = 1
                                    )
                                }
                            }
                        }
                    }

                    // 5. Existing Schedules Hint for this chat
                    if (otherSchedules.isNotEmpty()) {
                        val nextUpcoming = otherSchedules
                            .filter { !it.isError && it.deliverAtMs > 0L }
                            .minByOrNull { it.deliverAtMs }
                        val errCount = otherSchedules.count { it.isError }
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.surface)
                                .border(0.7.dp, colors.border, RoundedCornerShape(12.dp))
                                .padding(horizontal = 12.dp, vertical = 9.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.AlarmOn,
                                contentDescription = null,
                                tint = if (errCount > 0) colors.accentOrange else colors.accentIndigo,
                                modifier = Modifier.size(15.dp)
                            )
                            Text(
                                text = "当前对话已有 %d 条定时发送".loc(otherSchedules.size),
                                color = colors.textPrimary,
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.Medium,
                                modifier = Modifier.weight(1f),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                            if (nextUpcoming != null) {
                                Text(
                                    text = "下次 %s".loc(formatScheduleDateTimeShort(nextUpcoming.deliverAtMs, nowTickMs, zoneId)),
                                    color = colors.textSecondary,
                                    fontSize = 11.5.sp,
                                    maxLines = 1
                                )
                            } else if (errCount > 0) {
                                Text(
                                    text = "%d 已错过".loc(errCount),
                                    color = colors.accentOrange,
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1
                                )
                            }
                        }
                    }

                    // Inline Submit Error Banner
                    submitError?.let { err ->
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.accentRed.copy(alpha = 0.12f))
                                .border(0.8.dp, colors.accentRed.copy(alpha = 0.35f), RoundedCornerShape(12.dp))
                                .padding(horizontal = 12.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.ErrorOutline,
                                contentDescription = null,
                                tint = colors.accentRed,
                                modifier = Modifier.size(16.dp)
                            )
                            Text(
                                text = err,
                                color = colors.accentRed,
                                fontSize = 12.5.sp,
                                lineHeight = 18.sp,
                                modifier = Modifier.weight(1f)
                            )
                        }
                    }

                    // 6. Bottom 20-Minute Host-Sleep Grace Window Info Card
                    Surface(
                        shape = RoundedCornerShape(13.dp),
                        color = colors.surfaceVariant.copy(alpha = if (colors.isDark) 0.55f else 0.72f),
                        border = BorderStroke(0.6.dp, colors.border.copy(alpha = 0.75f)),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 12.dp, vertical = 11.dp),
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                            verticalAlignment = Alignment.Top
                        ) {
                            Icon(
                                imageVector = Icons.Default.Info,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier
                                    .padding(top = 1.dp)
                                    .size(16.dp)
                            )
                            Column(
                                modifier = Modifier.weight(1f),
                                verticalArrangement = Arrangement.spacedBy(3.dp)
                            ) {
                                Text(
                                    text = "电脑休眠与延迟容错".loc,
                                    color = colors.textPrimary,
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.SemiBold
                                )
                                Text(
                                    text = "到点时若电脑离线、休眠或对话忙碌，网关会在 %d 分钟宽限期内自动补发；超时未发出将标为已错过并推送提醒，不会静默丢弃。".loc(graceWindowMinutes),
                                    color = colors.textSecondary,
                                    fontSize = 12.sp,
                                    lineHeight = 17.5.sp
                                )
                            }
                        }
                    }

                    Spacer(modifier = Modifier.height(8.dp))
                }
            }
        }
    }

    // Date Picker Dialog (Material 3 DatePicker uses UTC midnight millis for LocalDate)
    if (showDatePicker) {
        val initialDateUtcMs = remember(selectedDeliverAtMs, zoneId) {
            Instant.ofEpochMilli(selectedDeliverAtMs)
                .atZone(zoneId)
                .toLocalDate()
                .atStartOfDay(ZoneOffset.UTC)
                .toInstant()
                .toEpochMilli()
        }
        val minUtcMs = remember(todayDate) {
            todayDate.atStartOfDay(ZoneOffset.UTC).toInstant().toEpochMilli()
        }
        val maxUtcMs = remember(todayDate) {
            todayDate.plusDays(30).atStartOfDay(ZoneOffset.UTC).toInstant().toEpochMilli()
        }
        val datePickerState = rememberDatePickerState(
            initialSelectedDateMillis = initialDateUtcMs,
            selectableDates = object : SelectableDates {
                override fun isSelectableDate(utcTimeMillis: Long): Boolean {
                    return utcTimeMillis in minUtcMs..maxUtcMs
                }
            }
        )
        DatePickerDialog(
            onDismissRequest = { showDatePicker = false },
            colors = DatePickerDefaults.colors(containerColor = colors.surface),
            confirmButton = {
                TextButton(
                    onClick = {
                        val pickedUtc = datePickerState.selectedDateMillis
                        if (pickedUtc != null) {
                            val pickedDate = Instant.ofEpochMilli(pickedUtc).atZone(ZoneOffset.UTC).toLocalDate()
                            val currentTime = Instant.ofEpochMilli(selectedDeliverAtMs).atZone(zoneId).toLocalTime()
                            val merged = LocalDateTime.of(pickedDate, LocalTime.of(currentTime.hour, currentTime.minute))
                                .atZone(zoneId)
                                .toInstant()
                                .toEpochMilli()
                            selectedDeliverAtMs = merged
                            selectedTriggerKind = ScheduledPromptItem.TRIGGER_CUSTOM
                            nowTickMs = System.currentTimeMillis()
                            submitError = null
                        }
                        showDatePicker = false
                    }
                ) {
                    Text("确定".loc, color = colors.accentIndigo, fontWeight = FontWeight.SemiBold)
                }
            },
            dismissButton = {
                TextButton(onClick = { showDatePicker = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        ) {
            DatePicker(
                state = datePickerState,
                colors = DatePickerDefaults.colors(
                    containerColor = colors.surface,
                    selectedDayContainerColor = colors.accentIndigo,
                    selectedDayContentColor = Color.White,
                    todayContentColor = colors.accentIndigo,
                    todayDateBorderColor = colors.accentIndigo
                )
            )
        }
    }

    // Time Picker Dialog
    if (showTimePicker) {
        val currentLocalTime = remember(selectedDeliverAtMs, zoneId) {
            Instant.ofEpochMilli(selectedDeliverAtMs).atZone(zoneId).toLocalTime()
        }
        val timePickerState = rememberTimePickerState(
            initialHour = currentLocalTime.hour,
            initialMinute = currentLocalTime.minute,
            is24Hour = true
        )
        AlertDialog(
            onDismissRequest = { showTimePicker = false },
            containerColor = colors.surface,
            title = {
                Text(
                    text = "选择时间".loc,
                    color = colors.textPrimary,
                    fontSize = 16.sp,
                    fontWeight = FontWeight.SemiBold
                )
            },
            text = {
                Box(
                    modifier = Modifier.fillMaxWidth(),
                    contentAlignment = Alignment.Center
                ) {
                    TimePicker(
                        state = timePickerState,
                        colors = TimePickerDefaults.colors(
                            clockDialColor = colors.surfaceVariant,
                            selectorColor = colors.accentIndigo,
                            timeSelectorSelectedContainerColor = colors.accentIndigo.copy(alpha = 0.18f),
                            timeSelectorSelectedContentColor = colors.accentIndigo,
                            timeSelectorUnselectedContainerColor = colors.surfaceVariant,
                            timeSelectorUnselectedContentColor = colors.textPrimary
                        )
                    )
                }
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        val currentDate = Instant.ofEpochMilli(selectedDeliverAtMs).atZone(zoneId).toLocalDate()
                        val merged = LocalDateTime.of(
                            currentDate,
                            LocalTime.of(timePickerState.hour, timePickerState.minute)
                        ).atZone(zoneId).toInstant().toEpochMilli()
                        selectedDeliverAtMs = merged
                        selectedTriggerKind = ScheduledPromptItem.TRIGGER_CUSTOM
                        nowTickMs = System.currentTimeMillis()
                        submitError = null
                        showTimePicker = false
                    }
                ) {
                    Text("确定".loc, color = colors.accentIndigo, fontWeight = FontWeight.SemiBold)
                }
            },
            dismissButton = {
                TextButton(onClick = { showTimePicker = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    // Model Picker Dialog
    if (showModelPicker) {
        AlertDialog(
            onDismissRequest = { showModelPicker = false },
            containerColor = colors.surface,
            title = {
                Text(
                    text = "选择执行模型".loc,
                    color = colors.textPrimary,
                    fontSize = 16.sp,
                    fontWeight = FontWeight.SemiBold
                )
            },
            text = {
                LazyColumn(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 360.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    items(sortedModels, key = { it.id }) { opt ->
                        val isSelected = opt.id.equals(selectedModelId, ignoreCase = true)
                        val dotColor = colors.modelProviderAccent(ModelDefaults.providerKind(opt.id))
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(10.dp))
                                .background(
                                    if (isSelected) colors.accentIndigo.copy(alpha = if (colors.isDark) 0.18f else 0.10f)
                                    else Color.Transparent
                                )
                                .clickable {
                                    haptic.light()
                                    selectedModelId = opt.id
                                    showModelPicker = false
                                }
                                .padding(horizontal = 10.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(7.dp)
                                    .clip(CircleShape)
                                    .background(dotColor)
                            )
                            Text(
                                text = ModelDefaults.formatPickerLabel(opt.name.ifBlank { ModelDefaults.displayName(opt.id) }, opt.tag),
                                color = if (isSelected) colors.accentIndigo else colors.textPrimary,
                                fontSize = 13.5.sp,
                                fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Normal,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f)
                            )
                            if (isSelected) {
                                Icon(
                                    imageVector = Icons.Default.Check,
                                    contentDescription = null,
                                    tint = colors.accentIndigo,
                                    modifier = Modifier.size(16.dp)
                                )
                            }
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { showModelPicker = false }) {
                    Text("关闭".loc, color = colors.textSecondary)
                }
            }
        )
    }
}

@Composable
private fun SchedulePresetTile(
    title: String,
    subtitle: String,
    icon: ImageVector,
    selected: Boolean,
    accentColor: Color,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val containerBg = if (selected) {
        accentColor.copy(alpha = if (colors.isDark) 0.18f else 0.11f)
    } else {
        colors.surface
    }
    val borderColor = if (selected) {
        accentColor.copy(alpha = if (colors.isDark) 0.65f else 0.55f)
    } else {
        colors.border
    }

    Surface(
        shape = RoundedCornerShape(14.dp),
        color = containerBg,
        border = BorderStroke(if (selected) 1.3.dp else 0.75.dp, borderColor),
        modifier = modifier
            .clip(RoundedCornerShape(14.dp))
            .clickable(onClick = onClick)
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 12.dp, vertical = 11.dp),
            verticalArrangement = Arrangement.spacedBy(5.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Icon(
                    imageVector = icon,
                    contentDescription = null,
                    tint = if (selected) accentColor else colors.textSecondary,
                    modifier = Modifier.size(16.dp)
                )
                if (selected) {
                    Icon(
                        imageVector = Icons.Default.Check,
                        contentDescription = null,
                        tint = accentColor,
                        modifier = Modifier.size(14.dp)
                    )
                }
            }
            Text(
                text = title,
                color = if (selected) accentColor else colors.textPrimary,
                fontSize = 13.5.sp,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
            Text(
                text = subtitle,
                color = colors.textSecondary,
                fontSize = 11.5.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}
