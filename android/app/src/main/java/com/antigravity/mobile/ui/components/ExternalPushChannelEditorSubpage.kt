package com.antigravity.mobile.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.ExternalPushChannel
import com.antigravity.mobile.data.model.ExternalPushChannelDraft
import com.antigravity.mobile.data.model.ExternalPushChannelType
import com.antigravity.mobile.data.model.ExternalPushEventKey
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.launch

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun ExternalPushChannelEditorSubpageContent(
    initialChannel: ExternalPushChannel?,
    deleteConfirmSignal: Int,
    onSaveRequest: suspend (ExternalPushChannelDraft) -> Result<ExternalPushChannel>,
    onTestRequest: suspend (ExternalPushChannelDraft) -> Result<Unit>,
    onDeleteRequest: suspend (String) -> Result<Unit>,
    onSaveSuccess: (ExternalPushChannel, Boolean) -> Unit,
    onDeleteSuccess: (String) -> Unit,
    onBusyChange: (Boolean) -> Unit
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val focusManager = LocalFocusManager.current
    val scope = rememberCoroutineScope()

    val currentLang = L10n.currentLang
    var draft by remember(initialChannel) {
        mutableStateOf(
            if (initialChannel != null) {
                ExternalPushChannelDraft.fromChannel(initialChannel)
            } else {
                ExternalPushChannelDraft.forCreate(ExternalPushChannelType.defaultTypeFor(currentLang))
            }
        )
    }
    val availableTypes = remember(currentLang, draft.originalType, draft.type) {
        ExternalPushChannelType.selectableTypes(
            lang = currentLang,
            editingType = draft.originalType ?: draft.type.takeIf { draft.isEditing }
        )
    }
    var isSaving by remember { mutableStateOf(false) }
    var isTesting by remember { mutableStateOf(false) }
    var isDeleting by remember { mutableStateOf(false) }
    val isBusy = isSaving || isTesting || isDeleting
    val controlsEnabled = !draft.isEnv && !isBusy

    var showDeleteConfirm by remember(initialChannel?.id) { mutableStateOf(false) }
    var showSecretPlaintext by remember(initialChannel?.id) { mutableStateOf(false) }
    var formStatusMessage by remember(initialChannel?.id) { mutableStateOf<String?>(null) }
    var formStatusIsError by remember(initialChannel?.id) { mutableStateOf(false) }

    LaunchedEffect(isBusy) {
        onBusyChange(isBusy)
    }

    DisposableEffect(Unit) {
        onDispose {
            onBusyChange(false)
        }
    }

    LaunchedEffect(deleteConfirmSignal) {
        if (deleteConfirmSignal > 0 && draft.isEditing && !draft.isEnv && !isBusy) {
            showDeleteConfirm = true
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .imePadding()
    ) {
        Column(
            modifier = Modifier
                .weight(1f)
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp)
        ) {
            // 1. 环境变量只读提示横幅
            if (draft.isEnv) {
                EnvReadOnlyBanner(colors = colors)
            }

            // 2. 删除二次确认内联卡片（避免嵌套弹窗）
            if (showDeleteConfirm && draft.isEditing && !draft.isEnv) {
                InlineDeleteConfirmCard(
                    colors = colors,
                    isDeleting = isDeleting,
                    onCancel = { showDeleteConfirm = false },
                    onConfirm = {
                        val targetId = draft.editingChannelId
                        if (!targetId.isNullOrBlank() && !isBusy) {
                            haptic.light()
                            focusManager.clearFocus()
                            isDeleting = true
                            formStatusMessage = null
                            scope.launch {
                                val res = onDeleteRequest(targetId)
                                isDeleting = false
                                res.onSuccess {
                                    showDeleteConfirm = false
                                    onDeleteSuccess(targetId)
                                }.onFailure { err ->
                                    showDeleteConfirm = false
                                    formStatusIsError = true
                                    val detail = err.message?.takeIf { it.isNotBlank() }
                                    formStatusMessage = if (detail != null && detail != "删除失败".loc) {
                                        "${"删除失败".loc}: $detail"
                                    } else {
                                        "删除失败".loc
                                    }
                                }
                            }
                        }
                    }
                )
            }

            // 3. 语种自适应服务商圆角胶囊分段切换器（4 项；编辑跨语种旧渠道时保留原类型）
            ProviderTypeSegmentedBar(
                types = availableTypes,
                selected = draft.type,
                enabled = controlsEnabled,
                colors = colors,
                onSelect = { nextType ->
                    if (nextType != draft.type) {
                        haptic.light()
                        draft = draft.switchType(nextType)
                        showSecretPlaintext = false
                        formStatusMessage = null
                    }
                }
            )

            // 4. 基础配置与凭据卡片
            EditorCard(colors = colors) {
                EditorTextFieldRow(
                    label = "渠道名称".loc,
                    value = draft.name,
                    placeholder = draft.type.localizedLabel(),
                    enabled = controlsEnabled,
                    colors = colors,
                    onValueChange = { draft = draft.copy(name = it.take(64)) }
                )

                if (draft.type.usesUrl) {
                    EditorRowDivider(colors)
                    val urlPlaceholder = if (draft.effectiveHasStoredUrl && draft.urlMasked.isNotBlank()) {
                        draft.urlMasked
                    } else {
                        draft.type.urlPlaceholder
                    }
                    EditorTextFieldRow(
                        label = "推送地址".loc,
                        value = draft.url,
                        placeholder = urlPlaceholder,
                        enabled = controlsEnabled,
                        monospace = true,
                        keyboardType = KeyboardType.Uri,
                        colors = colors,
                        onValueChange = { draft = draft.copy(url = it) },
                        belowField = {
                            val needsSecretReentry = draft.willClearStoredSecretOnUrlChange && (
                                (draft.type == ExternalPushChannelType.BARK && draft.encryptionKey.isBlank()) ||
                                    (draft.type.usesSecret && draft.secret.isBlank())
                                )
                            if (needsSecretReentry) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                                    modifier = Modifier.padding(top = 4.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.Warning,
                                        contentDescription = null,
                                        tint = colors.accentOrange,
                                        modifier = Modifier.size(13.dp)
                                    )
                                    Text(
                                        text = "检测到地址已变更，为防密钥外泄请重新填写密钥".loc,
                                        color = colors.accentOrange,
                                        fontSize = 11.5.sp,
                                        lineHeight = 15.sp
                                    )
                                }
                            } else if (draft.effectiveHasStoredUrl && !draft.isEnv) {
                                val hasAnySecret = (draft.type == ExternalPushChannelType.BARK && draft.effectiveHasStoredEncryptionKey) ||
                                    (draft.type.usesSecret && draft.effectiveHasStoredSecret)
                                Text(
                                    text = if (hasAnySecret) {
                                        "已配置（留空不变）；更换地址将清空已存密钥".loc
                                    } else {
                                        "已配置（留空不变）".loc
                                    },
                                    color = colors.textMuted,
                                    fontSize = 11.5.sp,
                                    lineHeight = 15.sp,
                                    modifier = Modifier.padding(top = 4.dp)
                                )
                            }
                        }
                    )
                }

                if (draft.type == ExternalPushChannelType.TELEGRAM) {
                    EditorRowDivider(colors)
                    EditorSecretFieldRow(
                        label = "Bot Token",
                        value = draft.botToken,
                        emptyPlaceholder = "123456:ABC-DEF...",
                        hasPreservableStored = draft.hasPreservableBotToken,
                        clearChecked = draft.clearBotToken,
                        showPlaintext = showSecretPlaintext,
                        enabled = controlsEnabled,
                        isEnv = draft.isEnv,
                        colors = colors,
                        onValueChange = { draft = draft.withBotToken(it) },
                        onClearChange = { draft = draft.withClearBotToken(it) },
                        onToggleVisibility = { showSecretPlaintext = !showSecretPlaintext }
                    )
                    EditorRowDivider(colors)
                    EditorTextFieldRow(
                        label = "Chat ID",
                        value = draft.chatId,
                        placeholder = "-1001234567890",
                        enabled = controlsEnabled,
                        monospace = true,
                        colors = colors,
                        onValueChange = { draft = draft.copy(chatId = it) }
                    )
                }

                if (draft.type == ExternalPushChannelType.BARK) {
                    EditorRowDivider(colors)
                    EditorSecretFieldRow(
                        label = "加密密钥".loc,
                        value = draft.encryptionKey,
                        emptyPlaceholder = "可选，32 字节 AES-256-GCM 密钥".loc,
                        hasPreservableStored = draft.hasPreservableEncryptionKey,
                        clearChecked = draft.clearEncryptionKey,
                        showPlaintext = showSecretPlaintext,
                        enabled = controlsEnabled,
                        isEnv = draft.isEnv,
                        colors = colors,
                        onValueChange = { draft = draft.withEncryptionKey(it) },
                        onClearChange = { draft = draft.withClearEncryptionKey(it) },
                        onToggleVisibility = { showSecretPlaintext = !showSecretPlaintext }
                    )
                    EditorRowDivider(colors)
                    EditorTextFieldRow(
                        label = "通知分组".loc,
                        value = draft.group,
                        placeholder = "Antigravity",
                        enabled = controlsEnabled,
                        colors = colors,
                        onValueChange = { draft = draft.copy(group = it.take(64)) }
                    )
                }

                if (draft.type.usesSecret) {
                    EditorRowDivider(colors)
                    val secretLabel = (draft.type.secretLabelKey ?: "加签密钥").loc
                    EditorSecretFieldRow(
                        label = secretLabel,
                        value = draft.secret,
                        emptyPlaceholder = "可选，留空不启用加签".loc,
                        hasPreservableStored = draft.hasPreservableSecret,
                        clearChecked = draft.clearSecret,
                        showPlaintext = showSecretPlaintext,
                        enabled = controlsEnabled,
                        isEnv = draft.isEnv,
                        colors = colors,
                        onValueChange = { draft = draft.withSecret(it) },
                        onClearChange = { draft = draft.withClearSecret(it) },
                        onToggleVisibility = { showSecretPlaintext = !showSecretPlaintext }
                    )
                }

                EditorRowDivider(colors)
                EditorLanguagePickerRow(
                    selectedCode = draft.lang,
                    enabled = controlsEnabled,
                    colors = colors,
                    onSelect = { code ->
                        haptic.light()
                        draft = draft.copy(lang = code)
                    }
                )
            }

            // 5. 推送外观与跳转卡片
            EditorCard(colors = colors) {
                if (draft.type == ExternalPushChannelType.BARK) {
                    BarkStatusIconsPreviewRow(colors = colors)
                    EditorRowDivider(colors)
                    EditorTextFieldRow(
                        label = "自定义图标地址".loc,
                        value = draft.iconUrl,
                        placeholder = "可选，留空默认使用内置 4 色状态图标".loc,
                        enabled = controlsEnabled,
                        monospace = true,
                        keyboardType = KeyboardType.Uri,
                        colors = colors,
                        onValueChange = { draft = draft.copy(iconUrl = it) }
                    )
                    EditorRowDivider(colors)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 14.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp)
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = "审批自动撤回".loc,
                                color = colors.textPrimary,
                                fontSize = 14.5.sp,
                                fontWeight = FontWeight.Medium
                            )
                            Text(
                                text = "电脑处理后自动清除过期横幅".loc,
                                color = colors.textSecondary,
                                fontSize = 12.sp,
                                lineHeight = 16.sp
                            )
                        }
                        Switch(
                            checked = draft.autoRecall,
                            onCheckedChange = if (controlsEnabled) {
                                { checked ->
                                    haptic.light()
                                    draft = draft.copy(autoRecall = checked)
                                }
                            } else null,
                            enabled = controlsEnabled,
                            colors = SwitchDefaults.colors(
                                checkedThumbColor = Color.White,
                                checkedTrackColor = colors.accentIndigo
                            )
                        )
                    }
                    EditorRowDivider(colors)
                    EditorClickModePickerRow(
                        selected = draft.clickMode,
                        enabled = controlsEnabled,
                        colors = colors,
                        onSelect = { mode ->
                            haptic.light()
                            draft = draft.copy(clickMode = mode)
                        }
                    )
                    EditorRowDivider(colors)
                }

                EditorTextFieldRow(
                    label = "Web 基址".loc,
                    value = draft.webBaseUrl,
                    placeholder = "可选，填写后支持卡片按钮直达 /#c=<id>".loc,
                    enabled = controlsEnabled,
                    monospace = true,
                    keyboardType = KeyboardType.Uri,
                    colors = colors,
                    onValueChange = { draft = draft.copy(webBaseUrl = it) }
                )
            }

            // 6. 订阅事件过滤（6 项流式胶囊，最少保留 1 项）
            val totalEvents = ExternalPushEventKey.entries.size
            val selectedCount = draft.selectedEvents.size
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 4.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = "订阅事件过滤".loc,
                        color = colors.textSecondary,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier
                            .weight(1f)
                            .padding(end = 8.dp)
                    )
                    Text(
                        text = if (selectedCount >= totalEvents) {
                            "已选 %1\$d/%2\$d（全部）".loc(selectedCount, totalEvents)
                        } else {
                            "已选 %1\$d/%2\$d".loc(selectedCount, totalEvents)
                        },
                        color = colors.textMuted,
                        fontSize = 12.sp,
                        maxLines = 1,
                        softWrap = false
                    )
                }

                EditorCard(colors = colors) {
                    FlowRow(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(12.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        ExternalPushEventKey.entries.forEach { ev ->
                            val isSelected = ev in draft.selectedEvents
                            val chipBg = if (isSelected) {
                                colors.accentIndigo.copy(alpha = if (colors.isDark) 0.22f else 0.12f)
                            } else {
                                colors.surfaceVariant
                            }
                            val chipBorder = if (isSelected) colors.accentIndigo else colors.border
                            val chipText = if (isSelected) colors.accentIndigo else colors.textSecondary
                            Row(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(999.dp))
                                    .background(chipBg)
                                    .border(if (isSelected) 1.dp else 0.5.dp, chipBorder, RoundedCornerShape(999.dp))
                                    .alpha(if (controlsEnabled) 1f else 0.6f)
                                    .clickable(enabled = controlsEnabled) {
                                        haptic.light()
                                        draft = draft.withToggledEvent(ev)
                                    }
                                    .padding(horizontal = 11.dp, vertical = 7.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                if (isSelected) {
                                    Text(
                                        text = "✓",
                                        color = chipText,
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.Bold
                                    )
                                }
                                Text(
                                    text = ev.labelKey.loc,
                                    color = chipText,
                                    fontSize = 12.5.sp,
                                    fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
                                    maxLines = 1,
                                    softWrap = false
                                )
                            }
                        }
                    }
                }
            }

            // 7. 表单内联状态反馈条
            formStatusMessage?.takeIf { it.isNotBlank() }?.let { statusMsg ->
                PushFeedbackBanner(
                    text = statusMsg,
                    isError = formStatusIsError,
                    colors = colors
                )
            }

            Spacer(modifier = Modifier.height(6.dp))
        }

        // 8. 底部固定操作栏
        Surface(
            color = colors.background,
            modifier = Modifier.fillMaxWidth()
        ) {
            Column(modifier = Modifier.navigationBarsPadding()) {
                HorizontalDivider(thickness = 0.5.dp, color = colors.border)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 10.dp),
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    val runTestAction: () -> Unit = {
                        if (!isBusy) {
                            haptic.light()
                            focusManager.clearFocus()
                            val validationErr = if (draft.isEnv) null else draft.validate()
                            if (validationErr != null) {
                                formStatusIsError = true
                                formStatusMessage = validationErr.loc
                            } else {
                                isTesting = true
                                formStatusMessage = null
                                scope.launch {
                                    val res = onTestRequest(draft)
                                    isTesting = false
                                    res.onSuccess {
                                        formStatusIsError = false
                                        formStatusMessage = "✓ ${"测试推送已发送".loc}"
                                    }.onFailure { err ->
                                        formStatusIsError = true
                                        val detail = err.message?.takeIf { it.isNotBlank() }
                                        formStatusMessage = if (detail != null && detail != "发送失败".loc) {
                                            "${"发送失败".loc}: $detail"
                                        } else {
                                            "发送失败".loc
                                        }
                                    }
                                }
                            }
                        }
                    }

                    // 测试按钮（env 只读态占满整行；正常态占左侧一半）
                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .clip(RoundedCornerShape(11.dp))
                            .background(if (draft.isEnv) colors.accentIndigo else colors.surfaceVariant)
                            .alpha(if (isBusy) 0.65f else 1f)
                            .clickable(enabled = !isBusy, onClick = runTestAction)
                            .padding(horizontal = 8.dp, vertical = 12.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        if (isTesting) {
                            CircularProgressIndicator(
                                color = if (draft.isEnv) Color.White else colors.accentIndigo,
                                strokeWidth = 2.dp,
                                modifier = Modifier.size(18.dp)
                            )
                        } else {
                            Text(
                                text = "发送测试推送".loc,
                                color = if (draft.isEnv) Color.White else colors.textPrimary,
                                fontSize = 14.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                softWrap = false,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }

                    if (!draft.isEnv) {
                        Box(
                            modifier = Modifier
                                .weight(1f)
                                .clip(RoundedCornerShape(11.dp))
                                .background(colors.accentIndigo)
                                .alpha(if (isBusy) 0.65f else 1f)
                                .clickable(enabled = !isBusy) {
                                    haptic.light()
                                    focusManager.clearFocus()
                                    val validationErr = draft.validate()
                                    if (validationErr != null) {
                                        formStatusIsError = true
                                        formStatusMessage = validationErr.loc
                                        return@clickable
                                    }
                                    isSaving = true
                                    formStatusMessage = null
                                    val wasEdit = draft.isEditing
                                    scope.launch {
                                        val res = onSaveRequest(draft)
                                        isSaving = false
                                        res.onSuccess { saved ->
                                            onSaveSuccess(saved, wasEdit)
                                        }.onFailure { err ->
                                            formStatusIsError = true
                                            val detail = err.message?.takeIf { it.isNotBlank() }
                                            formStatusMessage = if (detail != null && detail != "保存失败".loc) {
                                                "${"保存失败".loc}: $detail"
                                            } else {
                                                "保存失败".loc
                                            }
                                        }
                                    }
                                }
                                .padding(horizontal = 8.dp, vertical = 12.dp),
                            contentAlignment = Alignment.Center
                        ) {
                            if (isSaving) {
                                CircularProgressIndicator(
                                    color = Color.White,
                                    strokeWidth = 2.dp,
                                    modifier = Modifier.size(18.dp)
                                )
                            } else {
                                Text(
                                    text = "保存渠道".loc,
                                    color = Color.White,
                                    fontSize = 14.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1,
                                    softWrap = false,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}
