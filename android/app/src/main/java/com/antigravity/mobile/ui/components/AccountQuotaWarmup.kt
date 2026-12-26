package com.antigravity.mobile.ui.components

import android.app.TimePickerDialog
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.DeleteOutline
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.LocalFireDepartment
import androidx.compose.material.icons.filled.Memory
import androidx.compose.material.icons.filled.Shield
import androidx.compose.material.icons.filled.WarningAmber
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.QuotaWarmupConfig
import com.antigravity.mobile.data.model.QuotaWarmupResponse
import com.antigravity.mobile.data.model.QuotaWarmupStatus
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

private fun parseWarmupHHMM(raw: String): Pair<Int, Int> {
    val parts = raw.trim().split(":")
    val h = parts.getOrNull(0)?.toIntOrNull()?.coerceIn(0, 23) ?: 7
    val m = parts.getOrNull(1)?.toIntOrNull()?.coerceIn(0, 59) ?: 30
    return h to m
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun QuotaWarmupCollapsibleCard(
    isFreeTier: Boolean,
    onWarmupTriggered: () -> Unit = {}
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var expanded by remember { mutableStateOf(false) }
    var state by remember { mutableStateOf<QuotaWarmupResponse?>(null) }
    var isSaving by remember { mutableStateOf(false) }
    var isTriggering by remember { mutableStateOf(false) }
    var manualFeedback by remember { mutableStateOf<String?>(null) }
    var errorMsg by remember { mutableStateOf<String?>(null) }

    val tealAccent = if (colors.isDark) Color(0xFF14B8A6) else Color(0xFF0D9488)
    val amberAccent = if (colors.isDark) Color(0xFFF59E0B) else Color(0xFFD97706)
    val greenAccent = if (colors.isDark) Color(0xFF4ADE80) else Color(0xFF16A34A)

    LaunchedEffect(Unit) {
        ApiClient.defaultInstance?.fetchQuotaWarmupConfig()?.onSuccess { state = it }
    }

    fun updatePatch(patch: JsonObject) {
        scope.launch {
            isSaving = true
            errorMsg = null
            ApiClient.defaultInstance?.updateQuotaWarmupConfig(patch)
                ?.onSuccess { state = it }
                ?.onFailure { errorMsg = it.message ?: "操作失败".loc }
            isSaving = false
        }
    }

    fun showTimePicker(initial: String, onPicked: (String) -> Unit) {
        val (h, m) = parseWarmupHHMM(initial)
        TimePickerDialog(
            context,
            { _, pickedH, pickedM ->
                onPicked(String.format(Locale.US, "%02d:%02d", pickedH, pickedM))
            },
            h,
            m,
            true
        ).show()
    }

    val cfg = state?.config ?: QuotaWarmupConfig()
    val st = state?.status ?: QuotaWarmupStatus()
    val isEnabled = cfg.enabled

    val (statusLabel, statusTint) = when {
        !isEnabled -> "未开启".loc to colors.textMuted
        st.state == "running" -> "预热中…".loc to amberAccent
        st.state == "window_active" -> "窗口运行中".loc to tealAccent
        st.state == "triggered" -> "已触发 %d/%d".loc(st.triggersToday, cfg.maxTriggersPerDay) to greenAccent
        st.state == "outside_window" -> "时段外".loc to colors.textMuted
        st.state == "daily_cap_reached" -> "今日达上限".loc to amberAccent
        st.state == "weekly_low" -> "周额度偏低".loc to amberAccent
        st.state == "free_tier" -> "无 5h 窗口".loc to colors.textMuted
        st.state == "cooldown" -> "冷却中".loc to tealAccent
        st.state == "error" -> "预热异常".loc to colors.accentRed
        else -> (if (cfg.mode == "scheduled") "定时守候".loc else "智能守候".loc) to tealAccent
    }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(14.dp))
            .background(colors.surface)
            .border(
                width = if (isEnabled) 0.8.dp else 0.5.dp,
                color = if (isEnabled) tealAccent.copy(alpha = if (colors.isDark) 0.32f else 0.26f) else colors.border,
                shape = RoundedCornerShape(14.dp)
            )
    ) {
        // Level 0: Compact collapsed header row
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable {
                    val willExpand = !expanded
                    expanded = willExpand
                    if (willExpand && state == null) {
                        scope.launch { ApiClient.defaultInstance?.fetchQuotaWarmupConfig()?.onSuccess { state = it } }
                    }
                }
                .padding(horizontal = 13.dp, vertical = 11.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Row(
                modifier = Modifier
                    .weight(1f)
                    .padding(end = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(7.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.LocalFireDepartment,
                    contentDescription = null,
                    tint = if (isEnabled) amberAccent else colors.textMuted,
                    modifier = Modifier.size(16.dp)
                )
                Text(
                    text = "5h 额度自动预热".loc,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.textPrimary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
                Box(
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(statusTint.copy(alpha = 0.14f))
                        .padding(horizontal = 7.dp, vertical = 2.dp)
                ) {
                    Text(
                        text = statusLabel,
                        fontSize = 10.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = statusTint,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }
            Icon(
                imageVector = if (expanded) Icons.Default.ExpandLess else Icons.Default.ExpandMore,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier.size(18.dp)
            )
        }

        // Level 1: Progressive disclosure — master switch + concise description
        AnimatedVisibility(
            visible = expanded,
            enter = fadeIn() + expandVertically(),
            exit = fadeOut() + shrinkVertically()
        ) {
            Column(modifier = Modifier.fillMaxWidth()) {
                HorizontalDivider(color = colors.border, thickness = 0.5.dp)
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(13.dp),
                    verticalArrangement = Arrangement.spacedBy(11.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column(
                            modifier = Modifier
                                .weight(1f)
                                .padding(end = 10.dp),
                            verticalArrangement = Arrangement.spacedBy(2.dp)
                        ) {
                            Text(
                                text = "开启 5h 额度自动预热".loc,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.textPrimary
                            )
                            Text(
                                text = "5h 倒计时未启动时，自动发 1 条极轻请求开表并立即清理临时会话".loc,
                                fontSize = 11.sp,
                                lineHeight = 15.sp,
                                color = colors.textSecondary
                            )
                        }
                        Switch(
                            checked = isEnabled,
                            enabled = !isSaving && !isFreeTier,
                            onCheckedChange = { checked ->
                                updatePatch(buildJsonObject { put("enabled", checked) })
                            }
                        )
                    }

                    if (isFreeTier) {
                        Text(
                            text = "当前免费版账号无 5h 滚动窗口，暂不适用".loc,
                            fontSize = 11.sp,
                            color = colors.textMuted
                        )
                    } else if (!isEnabled) {
                        Text(
                            text = "默认关闭 · 开启后可配置智能接续时段、定时打卡与每日上限".loc,
                            fontSize = 11.sp,
                            lineHeight = 15.sp,
                            color = colors.textMuted
                        )
                    }

                    // Level 2: Progressively revealed full config when enabled
                    AnimatedVisibility(
                        visible = isEnabled && !isFreeTier,
                        enter = fadeIn() + expandVertically(),
                        exit = fadeOut() + shrinkVertically()
                    ) {
                        Column(
                            modifier = Modifier.fillMaxWidth(),
                            verticalArrangement = Arrangement.spacedBy(11.dp)
                        ) {
                            HorizontalDivider(color = colors.border, thickness = 0.5.dp)

                            // 1. Trigger Mode
                            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                Text(
                                    text = "触发模式".loc,
                                    fontSize = 11.5.sp,
                                    color = colors.textSecondary
                                )
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(9.dp))
                                        .background(colors.textMuted.copy(alpha = 0.12f))
                                        .padding(3.dp),
                                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    listOf("smart" to "智能接续".loc, "scheduled" to "定时打卡".loc).forEach { (key, label) ->
                                        val active = cfg.mode == key
                                        Box(
                                            modifier = Modifier
                                                .weight(1f)
                                                .clip(RoundedCornerShape(7.dp))
                                                .background(if (active) colors.surface else Color.Transparent)
                                                .clickable(enabled = !isSaving) {
                                                    updatePatch(buildJsonObject { put("mode", key) })
                                                }
                                                .padding(horizontal = 6.dp, vertical = 6.dp),
                                            contentAlignment = Alignment.Center
                                        ) {
                                            Text(
                                                text = label,
                                                fontSize = 12.sp,
                                                fontWeight = if (active) FontWeight.SemiBold else FontWeight.Medium,
                                                color = if (active) colors.textPrimary else colors.textSecondary,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                        }
                                    }
                                }
                                Text(
                                    text = if (cfg.mode == "scheduled") {
                                        "到点时若 Gemini 5h 尚未激活则自动开表；已在倒计时中则自动跳过".loc
                                    } else {
                                        "在生效时段内，只要 Gemini 5h 满额且未倒计时即自动开表；运行中自动跳过".loc
                                    },
                                    fontSize = 11.sp,
                                    lineHeight = 15.sp,
                                    color = colors.textMuted
                                )
                            }

                            // 2. Schedule / Active Window
                            if (cfg.mode == "smart") {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Text(
                                        text = "生效时段".loc,
                                        fontSize = 12.sp,
                                        color = colors.textSecondary,
                                        maxLines = 2,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier
                                            .weight(1f)
                                            .padding(end = 8.dp)
                                    )
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                                    ) {
                                        WarmupTimeChip(
                                            text = cfg.activeStart,
                                            accent = tealAccent,
                                            enabled = !isSaving,
                                            onClick = {
                                                showTimePicker(cfg.activeStart) { picked ->
                                                    updatePatch(buildJsonObject { put("active_start", picked) })
                                                }
                                            }
                                        )
                                        Text(text = "–", fontSize = 12.sp, color = colors.textMuted)
                                        WarmupTimeChip(
                                            text = cfg.activeEnd,
                                            accent = tealAccent,
                                            enabled = !isSaving,
                                            onClick = {
                                                showTimePicker(cfg.activeEnd) { picked ->
                                                    updatePatch(buildJsonObject { put("active_end", picked) })
                                                }
                                            }
                                        )
                                    }
                                }
                            } else {
                                Column(verticalArrangement = Arrangement.spacedBy(7.dp)) {
                                    Row(
                                        modifier = Modifier.fillMaxWidth(),
                                        horizontalArrangement = Arrangement.SpaceBetween,
                                        verticalAlignment = Alignment.CenterVertically
                                    ) {
                                        Text(
                                            text = "打卡时间点".loc,
                                            fontSize = 12.sp,
                                            color = colors.textSecondary,
                                            maxLines = 2,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier
                                                .weight(1f)
                                                .padding(end = 8.dp)
                                        )
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                                        ) {
                                            Text(
                                                text = "${cfg.scheduledTimes.size}/4",
                                                fontSize = 11.sp,
                                                fontFamily = FontFamily.Monospace,
                                                color = colors.textMuted
                                            )
                                            if (cfg.scheduledTimes.size < 4) {
                                                Row(
                                                    modifier = Modifier
                                                        .clip(CircleShape)
                                                        .background(tealAccent.copy(alpha = 0.14f))
                                                        .clickable(enabled = !isSaving) {
                                                            showTimePicker("09:00") { picked ->
                                                                val next = (cfg.scheduledTimes + picked).distinct().sorted().take(4)
                                                                updatePatch(buildJsonObject {
                                                                    put("scheduled_times", JsonArray(next.map { JsonPrimitive(it) }))
                                                                })
                                                            }
                                                        }
                                                        .padding(horizontal = 8.dp, vertical = 3.dp),
                                                    verticalAlignment = Alignment.CenterVertically,
                                                    horizontalArrangement = Arrangement.spacedBy(3.dp)
                                                ) {
                                                    Icon(
                                                        imageVector = Icons.Default.Add,
                                                        contentDescription = null,
                                                        tint = tealAccent,
                                                        modifier = Modifier.size(12.dp)
                                                    )
                                                    Text(
                                                        text = "添加".loc,
                                                        fontSize = 11.sp,
                                                        fontWeight = FontWeight.SemiBold,
                                                        color = tealAccent
                                                    )
                                                }
                                            }
                                        }
                                    }
                                    FlowRow(
                                        horizontalArrangement = Arrangement.spacedBy(7.dp),
                                        verticalArrangement = Arrangement.spacedBy(7.dp)
                                    ) {
                                        cfg.scheduledTimes.forEach { slot ->
                                            Row(
                                                modifier = Modifier
                                                    .clip(RoundedCornerShape(8.dp))
                                                    .background(colors.surfaceVariant.copy(alpha = 0.65f))
                                                    .border(0.7.dp, tealAccent.copy(alpha = 0.30f), RoundedCornerShape(8.dp))
                                                    .padding(horizontal = 9.dp, vertical = 5.dp),
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(5.dp)
                                            ) {
                                                Text(
                                                    text = slot,
                                                    fontSize = 12.sp,
                                                    fontFamily = FontFamily.Monospace,
                                                    fontWeight = FontWeight.SemiBold,
                                                    color = colors.textPrimary
                                                )
                                                if (cfg.scheduledTimes.size > 1) {
                                                    Icon(
                                                        imageVector = Icons.Default.Close,
                                                        contentDescription = "删除".loc,
                                                        tint = colors.textMuted,
                                                        modifier = Modifier
                                                            .size(13.dp)
                                                            .clickable(enabled = !isSaving) {
                                                                val next = cfg.scheduledTimes.filter { it != slot }
                                                                updatePatch(buildJsonObject {
                                                                    put("scheduled_times", JsonArray(next.map { JsonPrimitive(it) }))
                                                                })
                                                            }
                                                    )
                                                }
                                            }
                                        }
                                    }
                                }
                            }

                            // 3. Daily cap selector
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text(
                                    text = "每日最多触发".loc,
                                    fontSize = 12.sp,
                                    color = colors.textSecondary,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier
                                        .weight(1f)
                                        .padding(end = 8.dp)
                                )
                                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                    listOf(1, 2, 3).forEach { count ->
                                        val selected = cfg.maxTriggersPerDay == count
                                        Box(
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(7.dp))
                                                .background(if (selected) tealAccent.copy(alpha = 0.14f) else colors.surfaceVariant.copy(alpha = 0.55f))
                                                .border(0.8.dp, if (selected) tealAccent.copy(alpha = 0.6f) else colors.border, RoundedCornerShape(7.dp))
                                                .clickable(enabled = !isSaving) {
                                                    updatePatch(buildJsonObject { put("max_triggers_per_day", count) })
                                                }
                                                .padding(horizontal = 9.dp, vertical = 4.5.dp)
                                        ) {
                                            Text(
                                                text = "%d 次".loc(count),
                                                fontSize = 11.sp,
                                                fontFamily = FontFamily.Monospace,
                                                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                                color = if (selected) tealAccent else colors.textSecondary
                                            )
                                        }
                                    }
                                }
                            }

                            // 4. Built-in guardrails card
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(9.dp))
                                    .background(colors.surfaceVariant.copy(alpha = 0.55f))
                                    .padding(10.dp),
                                verticalArrangement = Arrangement.spacedBy(5.dp)
                            ) {
                                WarmupGuardrailItem(
                                    icon = Icons.Default.Memory,
                                    tint = tealAccent,
                                    text = "轻量模型：Gemini 4 Hydrogen (Low) · 精准命中 5h 池".loc
                                )
                                WarmupGuardrailItem(
                                    icon = Icons.Default.DeleteOutline,
                                    tint = tealAccent,
                                    text = "无痕清理：收到回复后即删临时会话，零历史残留".loc
                                )
                                WarmupGuardrailItem(
                                    icon = Icons.Default.Shield,
                                    tint = tealAccent,
                                    text = "安全护栏：周额度 ≤5% 或任务运行中自动跳过".loc
                                )
                            }

                            // 5. Status & Manual Test row
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Column(
                                    modifier = Modifier
                                        .weight(1f)
                                        .padding(end = 8.dp),
                                    verticalArrangement = Arrangement.spacedBy(2.dp)
                                ) {
                                    when {
                                        manualFeedback != null -> {
                                            Text(
                                                text = manualFeedback!!,
                                                fontSize = 11.sp,
                                                fontWeight = FontWeight.Medium,
                                                color = greenAccent
                                            )
                                        }
                                        st.lastTriggerAt > 0L -> {
                                            val timeStr = SimpleDateFormat("HH:mm", L10n.numberLocale()).format(Date(st.lastTriggerAt))
                                            val durStr = if (st.lastTriggerDurationMs > 0L) {
                                                String.format(Locale.US, "%.1fs", st.lastTriggerDurationMs / 1000.0)
                                            } else ""
                                            Text(
                                                text = if (durStr.isNotEmpty()) {
                                                    "上次预热：%s（%s）· 今日 %d/%d".loc(timeStr, durStr, st.triggersToday, cfg.maxTriggersPerDay)
                                                } else {
                                                    "上次预热：%s · 今日 %d/%d".loc(timeStr, st.triggersToday, cfg.maxTriggersPerDay)
                                                },
                                                fontSize = 11.sp,
                                                color = colors.textMuted
                                            )
                                        }
                                        else -> {
                                            Text(
                                                text = st.nextCheckHint?.takeIf { it.isNotBlank() }?.let {
                                                    "今日 %d/%d · 下次检查 %s".loc(st.triggersToday, cfg.maxTriggersPerDay, it)
                                                } ?: "今日已触发 %d/%d".loc(st.triggersToday, cfg.maxTriggersPerDay),
                                                fontSize = 11.sp,
                                                color = colors.textMuted
                                            )
                                        }
                                    }
                                    st.lastTriggerError?.takeIf { it.isNotBlank() }?.let { err ->
                                        Text(text = err, fontSize = 10.5.sp, color = colors.accentRed, maxLines = 2, overflow = TextOverflow.Ellipsis)
                                    }
                                }

                                Row(
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .background(tealAccent.copy(alpha = 0.12f))
                                        .border(0.7.dp, tealAccent.copy(alpha = 0.34f), CircleShape)
                                        .clickable(enabled = !isTriggering && !isSaving) {
                                            scope.launch {
                                                isTriggering = true
                                                manualFeedback = null
                                                errorMsg = null
                                                ApiClient.defaultInstance?.triggerQuotaWarmupNow()
                                                    ?.onSuccess { resp ->
                                                        state = resp
                                                        val dur = resp.triggerResult?.durationMs ?: 0L
                                                        manualFeedback = if (dur > 0L) {
                                                            val sec = String.format(Locale.US, "%.1fs", dur / 1000.0)
                                                            if (resp.triggerResult?.cleanupOk == true) {
                                                                "预热成功（%s）· 临时会话已清理".loc(sec)
                                                            } else {
                                                                "预热已发送（%s）".loc(sec)
                                                            }
                                                        } else {
                                                            "预热成功 · 临时会话已清理".loc
                                                        }
                                                        onWarmupTriggered()
                                                    }
                                                    ?.onFailure { err ->
                                                        errorMsg = err.message ?: "预热失败".loc
                                                        ApiClient.defaultInstance?.fetchQuotaWarmupConfig()?.onSuccess { state = it }
                                                    }
                                                isTriggering = false
                                            }
                                        }
                                        .padding(horizontal = 10.dp, vertical = 6.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    if (isTriggering) {
                                        CircularProgressIndicator(
                                            modifier = Modifier.size(12.dp),
                                            strokeWidth = 1.8.dp,
                                            color = tealAccent
                                        )
                                    } else {
                                        Icon(
                                            imageVector = Icons.Default.Bolt,
                                            contentDescription = null,
                                            tint = tealAccent,
                                            modifier = Modifier.size(13.dp)
                                        )
                                    }
                                    Text(
                                        text = if (isTriggering) "预热中…".loc else "立即测试".loc,
                                        fontSize = 11.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = tealAccent,
                                        maxLines = 1,
                                        softWrap = false
                                    )
                                }
                            }

                            // 6. Subtle amber risk notice
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(9.dp))
                                    .background(amberAccent.copy(alpha = if (colors.isDark) 0.11f else 0.08f))
                                    .border(0.7.dp, amberAccent.copy(alpha = 0.28f), RoundedCornerShape(9.dp))
                                    .padding(horizontal = 10.dp, vertical = 8.dp),
                                horizontalArrangement = Arrangement.spacedBy(7.dp),
                                verticalAlignment = Alignment.Top
                            ) {
                                Icon(
                                    imageVector = Icons.Default.WarningAmber,
                                    contentDescription = null,
                                    tint = amberAccent,
                                    modifier = Modifier
                                        .size(14.dp)
                                        .padding(top = 1.dp)
                                )
                                Text(
                                    text = "主动向模型发请求会消耗极少量周额度；电脑休眠或退出 Antigravity 时不会触发。请按需开启并自行评估上游策略风险。".loc,
                                    fontSize = 11.sp,
                                    lineHeight = 15.sp,
                                    color = colors.textSecondary
                                )
                            }
                        }
                    }

                    errorMsg?.let { err ->
                        Text(
                            text = err,
                            fontSize = 11.sp,
                            color = colors.accentRed
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun WarmupTimeChip(
    text: String,
    accent: Color,
    enabled: Boolean,
    onClick: () -> Unit
) {
    val colors = AntigravityTheme.colors
    Box(
        modifier = Modifier
            .clip(RoundedCornerShape(8.dp))
            .background(colors.surfaceVariant.copy(alpha = 0.65f))
            .border(0.7.dp, accent.copy(alpha = 0.34f), RoundedCornerShape(8.dp))
            .clickable(enabled = enabled, onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 5.dp)
    ) {
        Text(
            text = text,
            fontSize = 12.sp,
            fontFamily = FontFamily.Monospace,
            fontWeight = FontWeight.SemiBold,
            color = colors.textPrimary
        )
    }
}

@Composable
private fun WarmupGuardrailItem(
    icon: ImageVector,
    tint: Color,
    text: String
) {
    val colors = AntigravityTheme.colors
    Row(
        horizontalArrangement = Arrangement.spacedBy(7.dp),
        verticalAlignment = Alignment.Top
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = tint,
            modifier = Modifier
                .size(13.dp)
                .padding(top = 1.dp)
        )
        Text(
            text = text,
            fontSize = 11.sp,
            lineHeight = 15.sp,
            color = colors.textSecondary
        )
    }
}
