package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import android.widget.Toast
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.FileDownload
import androidx.compose.material.icons.filled.Info
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Schedule
import androidx.compose.material.icons.filled.Share
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.layer.drawLayer
import androidx.compose.ui.graphics.rememberGraphicsLayer
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.PlatformTextStyle
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.AutoSwitchConfig
import com.antigravity.mobile.data.model.AutoSwitchResponse
import com.antigravity.mobile.data.model.CockpitAccountQuota
import com.antigravity.mobile.data.model.QuotaBucketKind
import com.antigravity.mobile.data.model.CockpitQuotaBucket
import com.antigravity.mobile.data.model.CockpitQuotaResponse
import com.antigravity.mobile.data.model.DailyTokenRecord
import com.antigravity.mobile.data.model.TokenHistoryResponse
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.ShareImageUtils
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import java.text.SimpleDateFormat
import java.util.*
import kotlin.math.roundToInt
import kotlinx.coroutines.launch

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun AccountQuotaSheet(
    quotaData: CockpitQuotaResponse?,
    isRefreshing: Boolean,
    showWeeklyPaceCursor: Boolean = true,
    selectedQuotaBucket: QuotaBucketKind = QuotaBucketKind.GEMINI_5H,
    onSelectQuotaBucket: ((QuotaBucketKind) -> Unit)? = null,
    isMasked: Boolean = false,
    onToggleMask: () -> Unit = {},
    tokenHistory: TokenHistoryResponse? = null,
    isLoadingTokenHistory: Boolean = false,
    onLoadTokenHistory: (Boolean) -> Unit = {},
    onLazyRefresh: () -> Unit = {},
    onRefresh: () -> Unit,
    onSwitchAccount: (String) -> Unit,
    onClaimBankedReset: (suspend (String, String) -> Result<CockpitQuotaResponse>)? = null,
    switchingAccountId: String? = null,
    switchAccountError: String? = null,
    onDismissSwitchError: () -> Unit = {},
    onDismiss: () -> Unit,
    initialTab: Int = 0,
    modifier: Modifier = Modifier
) {
    var selectedTab by remember(initialTab) { mutableIntStateOf(initialTab) }
    var isSavingTokenHistory by remember { mutableStateOf(false) }
    var isSharingTokenHistory by remember { mutableStateOf(false) }
    var showTokenHistoryShareSheet by remember { mutableStateOf(false) }
    var selectedHeatmapDate by remember { mutableStateOf<String?>(null) }
    var pendingSwitchAccount by remember { mutableStateOf<CockpitAccountQuota?>(null) }
    var pendingBankedResetAccount by remember { mutableStateOf<CockpitAccountQuota?>(null) }
    var pendingBankedReset by remember { mutableStateOf<com.antigravity.mobile.data.model.BankedQuotaReset?>(null) }
    var pendingBankedResetTotalCount by remember { mutableIntStateOf(0) }
    var pendingBankedResetRequestId by remember { mutableStateOf("") }
    var isClaimingBankedReset by remember { mutableStateOf(false) }
    var bankedResetClaimError by remember { mutableStateOf<String?>(null) }
    var bankedResetRedeemedMessage by remember { mutableStateOf<String?>(null) }
    var paceDetailTitleAndInfo by remember { mutableStateOf<Triple<String, com.antigravity.mobile.data.model.WeeklyPaceInfo, CockpitQuotaBucket?>?>(null) }
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    val lifecycleOwner = androidx.lifecycle.compose.LocalLifecycleOwner.current
    val currentSelectedTab by rememberUpdatedState(selectedTab)
    val currentOnLoadTokenHistory by rememberUpdatedState(onLoadTokenHistory)
    val currentOnLazyRefresh by rememberUpdatedState(onLazyRefresh)
    val prefs = remember(context) { com.antigravity.mobile.data.service.PreferencesManager.shared(context) }
    val displayCurrency by prefs.displayCurrencyFlow.collectAsState()

    LaunchedEffect(selectedTab) {
        if (selectedTab == 0) {
            currentOnLazyRefresh()
            while (true) {
                kotlinx.coroutines.delay(5_000L)
                if (lifecycleOwner.lifecycle.currentState.isAtLeast(androidx.lifecycle.Lifecycle.State.RESUMED)) {
                    currentOnLazyRefresh()
                }
            }
        }
        if (selectedTab != 1) return@LaunchedEffect
        currentOnLoadTokenHistory(false)
        while (true) {
            kotlinx.coroutines.delay(60_000L)
            if (lifecycleOwner.lifecycle.currentState.isAtLeast(androidx.lifecycle.Lifecycle.State.RESUMED)) {
                currentOnLoadTokenHistory(false)
            }
        }
    }

    DisposableEffect(lifecycleOwner) {
        val observer = androidx.lifecycle.LifecycleEventObserver { _, event ->
            if (event == androidx.lifecycle.Lifecycle.Event.ON_RESUME && currentSelectedTab == 1) {
                currentOnLoadTokenHistory(false)
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose {
            lifecycleOwner.lifecycle.removeObserver(observer)
        }
    }
    var hasInitializedChartType by remember { mutableStateOf(tokenHistory != null) }
    var selectedChartType by remember {
        mutableStateOf(
            if (tokenHistory != null) {
                TokenHistoryChartType.resolveDefault(prefs.tokenHistoryChartType, tokenHistory.summary.activeDays)
            } else {
                TokenHistoryChartType.fromStorageKey(prefs.tokenHistoryChartType) ?: TokenHistoryChartType.DAILY_BARS
            }
        )
    }
    LaunchedEffect(tokenHistory) {
        if (!hasInitializedChartType && tokenHistory != null) {
            selectedChartType = TokenHistoryChartType.resolveDefault(
                prefs.tokenHistoryChartType,
                tokenHistory.summary.activeDays
            )
            hasInitializedChartType = true
        }
    }
    val isSystemDark = androidx.compose.foundation.isSystemInDarkTheme()
    val density = LocalDensity.current
    val cardGraphicsLayer = rememberGraphicsLayer()
    val scaledCardLayer = rememberGraphicsLayer()

    val current = quotaData?.currentAccount
    val otherAccounts = remember(quotaData, current) {
        val all = quotaData?.accounts ?: emptyList()
        if (current != null) {
            all.filter { it.id != current.id }
        } else {
            all
        }
    }
    val selectedRecord = remember(tokenHistory?.dailyMatrix, selectedHeatmapDate) {
        val matrix = tokenHistory?.dailyMatrix ?: emptyList()
        val activeDate = selectedHeatmapDate
            ?: matrix.lastOrNull { it.total > 0 }?.date
            ?: matrix.lastOrNull()?.date
        matrix.firstOrNull { it.date == activeDate }
    }
    val colors = AntigravityTheme.colors
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val tightTextStyle = TextStyle(platformStyle = PlatformTextStyle(includeFontPadding = false))

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        sheetMaxWidth = Dp.Unspecified,
        containerColor = Color.Transparent,
        shape = RectangleShape,
        tonalElevation = 0.dp,
        dragHandle = null,
        contentWindowInsets = { WindowInsets(0, 0, 0, 0) },
        modifier = modifier
            .fillMaxWidth()
            .fillMaxHeight()
    ) {
        TallSheetBody(containerColor = colors.background, onDismiss = onDismiss) {
        Column(
            modifier = Modifier.fillMaxSize()
        ) {
            // Floating grab handle hinting pull-down dismissal (matching iOS Capsule 38x5)
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 8.dp, bottom = 10.dp),
                contentAlignment = Alignment.Center
            ) {
                Box(
                    modifier = Modifier
                        .size(width = 38.dp, height = 5.dp)
                        .clip(CircleShape)
                        .background(colors.textMuted.copy(alpha = 0.35f))
                )
            }

            suspend fun captureTokenHistoryBitmap(): android.graphics.Bitmap {
                // Allow Compose to mount, measure, and record the on-demand offscreen TokenHistoryShareCard.
                androidx.compose.runtime.withFrameNanos {}
                androidx.compose.runtime.withFrameNanos {}
                var attempts = 0
                while ((cardGraphicsLayer.size.width <= 0 || cardGraphicsLayer.size.height <= 0) && attempts < 20) {
                    androidx.compose.runtime.withFrameNanos {}
                    attempts++
                }
                if (cardGraphicsLayer.size.width <= 0 || cardGraphicsLayer.size.height <= 0) {
                    kotlinx.coroutines.delay(120)
                }
                val size = cardGraphicsLayer.size
                val maxPixelHeight = 8192
                return if (size.height > maxPixelHeight) {
                    val ratio = maxPixelHeight.toFloat() / size.height
                    val target = androidx.compose.ui.unit.IntSize(
                        (size.width * ratio).roundToInt().coerceAtLeast(1),
                        maxPixelHeight
                    )
                    scaledCardLayer.record(
                        density,
                        if (L10n.isRtl) androidx.compose.ui.unit.LayoutDirection.Rtl else androidx.compose.ui.unit.LayoutDirection.Ltr,
                        target
                    ) {
                        scale(ratio, pivot = Offset.Zero) {
                            drawLayer(cardGraphicsLayer)
                        }
                    }
                    scaledCardLayer.toImageBitmap().asAndroidBitmap()
                } else {
                    cardGraphicsLayer.toImageBitmap().asAndroidBitmap()
                }
            }

            // Header title row: Mask/Save (Left), Centered Title, Refresh/Share (Right)
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(bottom = 10.dp),
                contentAlignment = Alignment.Center
            ) {
                if (selectedTab == 0) {
                    IconButton(
                        onClick = onToggleMask,
                        modifier = Modifier
                            .align(Alignment.CenterStart)
                            .padding(start = 8.dp)
                            .size(34.dp)
                    ) {
                        Icon(
                            imageVector = if (isMasked) Icons.Default.VisibilityOff else Icons.Default.Visibility,
                            contentDescription = "Toggle Mask",
                            tint = if (isMasked) colors.accentBlue else colors.textSecondary,
                            modifier = Modifier.size(19.dp)
                        )
                    }
                } else {
                    IconButton(
                        onClick = {
                            if (tokenHistory == null || isSavingTokenHistory || isSharingTokenHistory) return@IconButton
                            scope.launch {
                                isSavingTokenHistory = true
                                try {
                                    ShareImageUtils.saveBitmapToGallery(context, captureTokenHistoryBitmap())
                                } catch (e: Throwable) {
                                    android.util.Log.e("AccountQuotaSheet", "Save token history failed", e)
                                    Toast.makeText(context, "长图保存失败: %s".loc(e.localizedMessage ?: e.message.orEmpty()), Toast.LENGTH_SHORT).show()
                                } finally {
                                    isSavingTokenHistory = false
                                }
                            }
                        },
                        enabled = tokenHistory != null && !isLoadingTokenHistory && !isSavingTokenHistory && !isSharingTokenHistory,
                        modifier = Modifier
                            .align(Alignment.CenterStart)
                            .padding(start = 8.dp)
                            .size(34.dp)
                    ) {
                        if (isSavingTokenHistory) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(18.dp),
                                strokeWidth = 2.dp,
                                color = colors.accentBlue
                            )
                        } else {
                            Icon(
                                imageVector = Icons.Default.FileDownload,
                                contentDescription = "保存到相册".loc,
                                tint = if (tokenHistory == null) colors.textMuted else colors.accentBlue,
                                modifier = Modifier.size(19.dp)
                            )
                        }
                    }
                }

                Text(
                    text = "账户与配额".loc,
                    fontWeight = FontWeight.Bold,
                    fontSize = 17.sp,
                    lineHeight = 20.sp,
                    style = tightTextStyle,
                    color = colors.textPrimary,
                    textAlign = TextAlign.Center,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 48.dp)
                        .align(Alignment.Center)
                )

                if (selectedTab == 0) {
                    IconButton(
                        onClick = onRefresh,
                        enabled = !isRefreshing,
                        modifier = Modifier
                            .align(Alignment.CenterEnd)
                            .padding(end = 8.dp)
                            .size(34.dp)
                    ) {
                        if (isRefreshing) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(18.dp),
                                strokeWidth = 2.dp,
                                color = colors.accentBlue
                            )
                        } else {
                            Icon(
                                imageVector = Icons.Default.Refresh,
                                contentDescription = "刷新".loc,
                                tint = colors.accentBlue,
                                modifier = Modifier.size(19.dp)
                            )
                        }
                    }
                } else {
                    IconButton(
                        onClick = {
                            if (tokenHistory == null || isSavingTokenHistory || isSharingTokenHistory) return@IconButton
                            showTokenHistoryShareSheet = true
                        },
                        enabled = tokenHistory != null && !isLoadingTokenHistory && !isSavingTokenHistory && !isSharingTokenHistory,
                        modifier = Modifier
                            .align(Alignment.CenterEnd)
                            .padding(end = 8.dp)
                            .size(34.dp)
                    ) {
                        if (isLoadingTokenHistory || isSharingTokenHistory) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(18.dp),
                                strokeWidth = 2.dp,
                                color = colors.accentBlue
                            )
                        } else {
                            Icon(
                                imageVector = Icons.Default.Share,
                                contentDescription = "分享".loc,
                                tint = if (tokenHistory == null) colors.textMuted else colors.accentBlue,
                                modifier = Modifier.size(19.dp)
                            )
                        }
                    }
                }
            }

            // Segmented tabs: 实时配额 | Token 历史
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp)
                    .padding(bottom = 10.dp)
                    .clip(RoundedCornerShape(10.dp))
                    .background(colors.textMuted.copy(alpha = 0.12f))
                    .padding(3.dp),
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                listOf("实时配额".loc, "Token 历史".loc).forEachIndexed { idx, label ->
                    val active = selectedTab == idx
                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .clip(RoundedCornerShape(8.dp))
                            .background(if (active) colors.surface else Color.Transparent)
                            .clickable {
                                selectedTab = idx
                            }
                            .padding(vertical = 6.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        Text(
                            text = label,
                            fontSize = 13.sp,
                            fontWeight = if (active) FontWeight.SemiBold else FontWeight.Medium,
                            color = if (active) colors.textPrimary else colors.textSecondary,
                            style = tightTextStyle,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
            }

            HorizontalDivider(thickness = 0.5.dp, color = colors.border)

            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f, fill = false)
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 16.dp, vertical = 12.dp)
                    .navigationBarsPadding(),
                verticalArrangement = Arrangement.spacedBy(16.dp)
            ) {
                if (selectedTab == 1) {
                    TokenHistoryTabContent(
                        tokenHistory = tokenHistory,
                        isLoading = isLoadingTokenHistory,
                        onRetry = { onLoadTokenHistory(true) },
                        selectedDate = selectedHeatmapDate,
                        onSelectDate = { selectedHeatmapDate = it },
                        selectedChart = selectedChartType,
                        onSelectChart = { chart ->
                            selectedChartType = chart
                            hasInitializedChartType = true
                            prefs.tokenHistoryChartType = chart.storageKey
                        },
                        displayCurrency = displayCurrency,
                        onSelectDisplayCurrency = { code ->
                            prefs.displayCurrency = code
                        }
                    )
                } else {
                // Section 1: 当前使用账号
                if (current != null) {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = "当前使用账号".loc,
                                color = colors.textSecondary,
                                fontSize = 13.sp,
                                lineHeight = 16.sp,
                                fontWeight = FontWeight.SemiBold,
                                style = tightTextStyle,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier
                                    .weight(1f)
                                    .padding(end = 8.dp)
                            )
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                if (onSelectQuotaBucket != null) {
                                    val isAuto = selectedQuotaBucket == QuotaBucketKind.AUTO
                                    Row(
                                        modifier = Modifier
                                            .clip(CircleShape)
                                            .background(if (isAuto) colors.accentBlue.copy(alpha = 0.14f) else colors.textMuted.copy(alpha = 0.12f))
                                            .border(
                                                0.5.dp,
                                                if (isAuto) colors.accentBlue.copy(alpha = 0.45f) else colors.border,
                                                CircleShape
                                            )
                                            .clickable {
                                                val next = if (isAuto) {
                                                    if (current.isFreeTier) QuotaBucketKind.GEMINI_WEEKLY else QuotaBucketKind.GEMINI_5H
                                                } else {
                                                    QuotaBucketKind.AUTO
                                                }
                                                onSelectQuotaBucket(next)
                                            }
                                            .padding(horizontal = 8.dp, vertical = 2.5.dp),
                                        verticalAlignment = Alignment.CenterVertically
                                    ) {
                                        Text(
                                            text = when (L10n.currentLang) {
                                                L10n.AppLang.EN -> "Auto Tightest"
                                                L10n.AppLang.JA -> "自動最小"
                                                L10n.AppLang.TR -> "Oto En Az"
                                                L10n.AppLang.VI -> "Tự động thấp nhất"
                                                L10n.AppLang.KO -> "자동 최소"
                                                L10n.AppLang.PT_BR -> "Auto Menor"
                                                L10n.AppLang.RU -> "Авто (мин.)"
                                                L10n.AppLang.ES -> "Auto menor"
                                                L10n.AppLang.DE -> "Auto (Min.)"
                                                L10n.AppLang.FR -> "Auto (plus bas)"
                                                L10n.AppLang.ID -> "Otomatis (terkecil)"
                                                L10n.AppLang.TH -> "อัตโนมัติ (ต่ำสุด)"
                                                L10n.AppLang.IT -> "Auto (min.)"
                                                L10n.AppLang.PL -> "Auto (min.)"
                                                L10n.AppLang.AR -> "تلقائي (الأدنى)"
                                                L10n.AppLang.UK -> "Авто (мін.)"
                                                L10n.AppLang.HE -> "אוטומטי (נמוך)"
                                                L10n.AppLang.MS -> "Auto (min.)"
                                                L10n.AppLang.ZH_HANT -> "自動最緊"
                                                L10n.AppLang.ZH -> "自动最紧"
                                            },
                                            color = if (isAuto) colors.accentBlue else colors.textSecondary,
                                            fontSize = 11.sp,
                                            lineHeight = 13.sp,
                                            fontWeight = if (isAuto) FontWeight.SemiBold else FontWeight.Medium,
                                            style = tightTextStyle,
                                            maxLines = 1,
                                            softWrap = false
                                        )
                                    }
                                }
                                Row(
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .background(colors.accentBlue.copy(alpha = 0.12f))
                                        .padding(horizontal = 8.dp, vertical = 2.5.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(6.dp)
                                            .clip(CircleShape)
                                            .background(colors.accentBlue)
                                    )
                                    Text(
                                        text = "使用中".loc,
                                        color = colors.accentBlue,
                                        fontSize = 11.sp,
                                        lineHeight = 13.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        style = tightTextStyle,
                                        maxLines = 1,
                                        softWrap = false
                                    )
                                }
                            }
                        }

                        bankedResetRedeemedMessage?.let { redeemedMsg ->
                            val okGreen = if (colors.isDark) Color(0xFF4ADE80) else Color(0xFF16A34A)
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(10.dp))
                                    .background(okGreen.copy(alpha = if (colors.isDark) 0.14f else 0.10f))
                                    .border(0.8.dp, okGreen.copy(alpha = 0.34f), RoundedCornerShape(10.dp))
                                    .padding(horizontal = 11.dp, vertical = 8.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Default.CheckCircle,
                                    contentDescription = null,
                                    tint = okGreen,
                                    modifier = Modifier.size(16.dp)
                                )
                                Text(
                                    text = redeemedMsg,
                                    color = okGreen,
                                    fontSize = 12.sp,
                                    lineHeight = 16.sp,
                                    fontWeight = FontWeight.Medium,
                                    modifier = Modifier.weight(1f)
                                )
                                IconButton(
                                    onClick = { bankedResetRedeemedMessage = null },
                                    modifier = Modifier.size(22.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.Close,
                                        contentDescription = "关闭".loc,
                                        tint = okGreen,
                                        modifier = Modifier.size(14.dp)
                                    )
                                }
                            }
                        }

                        AccountQuotaCard(
                            account = current,
                            isCurrent = true,
                            isMasked = isMasked,
                            showWeeklyPaceCursor = showWeeklyPaceCursor,
                            selectedQuotaBucket = selectedQuotaBucket,
                            onSelectQuotaBucket = onSelectQuotaBucket,
                            onWeeklyClick = { title, info, b -> paceDetailTitleAndInfo = Triple(title, info, b) },
                            onSwitch = null,
                            isClaimingBankedReset = isClaimingBankedReset,
                            onTapUseBankedReset = if (onClaimBankedReset != null) {
                                { target, totalCount ->
                                    pendingBankedResetAccount = current
                                    pendingBankedReset = target
                                    pendingBankedResetTotalCount = totalCount
                                    pendingBankedResetRequestId = UUID.randomUUID().toString()
                                    bankedResetClaimError = null
                                }
                            } else null
                        )
                    }
                }

                // Section 2: Cockpit 未配置时给出安装提示与配置指引
                if (quotaData?.needsCockpitInstall == true) {
                    val clipboard = androidx.compose.ui.platform.LocalClipboardManager.current
                    val context = LocalContext.current
                    var isGuideExpanded by remember { mutableStateOf(false) }

                    Column(verticalArrangement = Arrangement.spacedBy(9.dp)) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                            modifier = Modifier.padding(horizontal = 4.dp)
                        ) {
                            Text(
                                text = "备用账号".loc,
                                color = colors.textSecondary,
                                fontSize = 13.sp,
                                lineHeight = 16.sp,
                                fontWeight = FontWeight.SemiBold,
                                style = tightTextStyle
                            )
                            Text(
                                text = "多账号联动".loc,
                                color = colors.textMuted,
                                fontSize = 11.sp,
                                fontWeight = FontWeight.Normal
                            )
                        }
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(14.dp))
                                .background(colors.textMuted.copy(alpha = 0.12f))
                                .padding(14.dp),
                            verticalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text(
                                    text = "未检测到 Cockpit Tools".loc,
                                    color = colors.textSecondary,
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                                )
                                Box(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(4.dp))
                                        .background(colors.textMuted.copy(alpha = 0.2f))
                                        .padding(horizontal = 6.dp, vertical = 2.dp)
                                ) {
                                    Text(
                                        text = "可选功能".loc,
                                        color = colors.textSecondary,
                                        fontSize = 10.sp,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 1,
                                        softWrap = false
                                    )
                                }
                            }

                            Text(
                                text = "• 单账号用户无需配置，当前额度已正常监控。\n• 若需管理多个 Antigravity 账号并在手机上一键切号，可配合开源工具 Cockpit Tools 与网关联动。".loc,
                                color = colors.textMuted,
                                fontSize = 12.sp,
                                lineHeight = 17.sp
                            )

                            FlowRow(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(14.dp),
                                verticalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Text(
                                    text = "复制 GitHub 链接".loc,
                                    color = colors.accentBlue,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Medium,
                                    modifier = Modifier.clickable {
                                        clipboard.setText(androidx.compose.ui.text.AnnotatedString("https://github.com/jlcodes99/cockpit-tools"))
                                        Toast.makeText(context, "GitHub 链接已复制".loc, Toast.LENGTH_SHORT).show()
                                    }
                                )
                                Text(
                                    text = "复制 mgy cockpit 命令".loc,
                                    color = colors.textSecondary,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Medium,
                                    modifier = Modifier.clickable {
                                        clipboard.setText(androidx.compose.ui.text.AnnotatedString("mgy cockpit"))
                                        Toast.makeText(context, "命令已复制: mgy cockpit".loc, Toast.LENGTH_SHORT).show()
                                    }
                                )
                            }

                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp),
                                modifier = Modifier
                                    .clickable { isGuideExpanded = !isGuideExpanded }
                                    .padding(vertical = 2.dp)
                            ) {
                                Text(
                                    text = if (isGuideExpanded) "收起配置步骤 ▲".loc else "查看详细配置步骤 ▼".loc,
                                    color = colors.textMuted,
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.Medium
                                )
                            }

                            if (isGuideExpanded) {
                                Column(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(8.dp))
                                        .background(colors.surface.copy(alpha = 0.5f))
                                        .padding(10.dp),
                                    verticalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    Text(
                                        text = "1. 下载安装：从 GitHub Releases 下载 Cockpit Tools 桌面端，在应用中添加/登录备用账号；".loc,
                                        color = colors.textMuted,
                                        fontSize = 11.sp,
                                        lineHeight = 16.sp
                                    )
                                    Text(
                                        text = "2. 网关联动：在网关电脑终端运行 mgy cockpit，按回车一键开启 HTTP 报表服务与 Token 并重启；".loc,
                                        color = colors.textMuted,
                                        fontSize = 11.sp,
                                        lineHeight = 16.sp
                                    )
                                    Text(
                                        text = "3. 手机刷新：在手机端下拉刷新，即可查看到所有备用账号的实时额度并自由切换。".loc,
                                        color = colors.textMuted,
                                        fontSize = 11.sp,
                                        lineHeight = 16.sp
                                    )
                                }
                            }
                        }
                    }
                } else if (otherAccounts.isNotEmpty()) {
                    Column(verticalArrangement = Arrangement.spacedBy(9.dp)) {
                        Text(
                            text = "备用账号 (%d)".loc(otherAccounts.size),
                            color = colors.textSecondary,
                            fontSize = 13.sp,
                            lineHeight = 16.sp,
                            fontWeight = FontWeight.SemiBold,
                            style = tightTextStyle,
                            modifier = Modifier.padding(horizontal = 4.dp)
                        )

                        otherAccounts.forEach { acc ->
                            key(acc.id) {
                                AccountQuotaCard(
                                    account = acc,
                                    isCurrent = false,
                                    isMasked = isMasked,
                                    showWeeklyPaceCursor = showWeeklyPaceCursor,
                                    onWeeklyClick = { title, info, b -> paceDetailTitleAndInfo = Triple(title, info, b) },
                                    isSwitching = switchingAccountId == acc.id,
                                    switchEnabled = switchingAccountId == null,
                                    onSwitch = { pendingSwitchAccount = acc }
                                )
                            }
                        }

                        AutoSwitchCollapsibleCard()
                    }
                }

                // Footer: Updated at time
                quotaData?.updatedAt?.takeIf { it > 0 }?.let { timestamp ->
                    val date = Date(timestamp)
                    val timeFmt = SimpleDateFormat("HH:mm:ss", L10n.numberLocale())
                    Text(
                        text = "配额数据更新于 %s".loc(timeFmt.format(date)),
                        color = colors.textMuted,
                        fontSize = 11.sp,
                        lineHeight = 14.sp,
                        style = tightTextStyle,
                        modifier = Modifier
                            .fillMaxWidth()
                            .wrapContentWidth(Alignment.CenterHorizontally)
                            .padding(top = 2.dp, bottom = 20.dp)
                    )
                }
                }
            }

            // 离屏高清长图海报录制容器：仅在「Token 历史」页点击保存时按需挂载，避免在账户切换页持续录制硬件 GraphicsLayer 引发 RenderThread 卡顿
            if (selectedTab == 1 && isSavingTokenHistory && tokenHistory != null) {
                Box(
                    modifier = Modifier
                        .layout { measurable, _ ->
                            val widthPx = (TOKEN_HISTORY_SHARE_CARD_WIDTH.toPx()).roundToInt()
                            val placeable = measurable.measure(
                                Constraints(
                                    minWidth = widthPx,
                                    maxWidth = widthPx,
                                    minHeight = 0,
                                    maxHeight = Constraints.Infinity
                                )
                            )
                            layout(0, 0) {
                                placeable.place(-10000, -10000)
                            }
                        }
                        .drawWithContent {
                            cardGraphicsLayer.record {
                                this@drawWithContent.drawContent()
                            }
                        }
                ) {
                    TokenHistoryShareCard(
                        tokenHistory = tokenHistory,
                        selectedRecord = selectedRecord,
                        chartType = selectedChartType,
                        skin = prefs.resolvedShareCardSkin(isSystemDark),
                        displayCurrency = displayCurrency
                    )
                }
            }
        }
            }
    }

    // Switch account confirmation dialog
    pendingSwitchAccount?.let { acc ->
        AlertDialog(
            onDismissRequest = { pendingSwitchAccount = null },
            title = {
                Text(
                    text = "确认切换账号".loc,
                    color = colors.textPrimary,
                    fontWeight = FontWeight.Bold
                )
            },
            text = {
                Text(
                    text = "切换到 %s 将关闭并重启电脑上的 Antigravity。".loc(if (isMasked) maskEmail(acc.email) else acc.email),
                    color = colors.textSecondary,
                    fontSize = 14.sp
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        val targetId = acc.id
                        pendingSwitchAccount = null
                        onSwitchAccount(targetId)
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentBlue),
                    shape = RoundedCornerShape(10.dp)
                ) {
                    Text("切换并重启 Antigravity".loc, fontWeight = FontWeight.SemiBold)
                }
            },
            dismissButton = {
                TextButton(onClick = { pendingSwitchAccount = null }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            },
            containerColor = colors.surface
        )
    }

    switchAccountError?.takeIf { it.isNotBlank() }?.let { rawErrMsg ->
        val switchErrorTitle = "切换账号失败".loc
        val errMsg = com.antigravity.mobile.data.service.ErrorDiagnostics.stripDuplicateActionPrefix(
            rawErrMsg,
            switchErrorTitle
        )
        AlertDialog(
            onDismissRequest = onDismissSwitchError,
            title = {
                Text(
                    text = switchErrorTitle,
                    color = colors.textPrimary,
                    fontWeight = FontWeight.Bold
                )
            },
            text = {
                Text(
                    text = errMsg,
                    color = colors.textSecondary,
                    fontSize = 14.sp
                )
            },
            confirmButton = {
                TextButton(onClick = onDismissSwitchError) {
                    Text(
                        text = "知道了".loc,
                        color = colors.accentBlue,
                        fontWeight = FontWeight.SemiBold
                    )
                }
            },
            containerColor = colors.surface
        )
    }

    paceDetailTitleAndInfo?.let { (title, info, bucket) ->
        WeeklyPaceDetailDialog(
            title = title,
            info = info,
            bucket = bucket,
            onDismiss = { paceDetailTitleAndInfo = null }
        )
    }

    if (showTokenHistoryShareSheet && tokenHistory != null) {
        TokenHistoryShareCardSheet(
            tokenHistory = tokenHistory,
            selectedRecord = selectedRecord,
            chartType = selectedChartType,
            onDismiss = { showTokenHistoryShareSheet = false }
        )
    }

    val claimReset = pendingBankedReset
    val claimAccount = pendingBankedResetAccount
    if (claimReset != null && claimAccount != null && onClaimBankedReset != null) {
        val isDark = colors.isDark
        val tealAccent = if (isDark) Color(0xFF14B8A6) else Color(0xFF0D9488)
        val amberWarn = if (isDark) Color(0xFFF59E0B) else Color(0xFFD97706)
        val scopeLabel = claimReset.formattedBuckets ?: "全部额度".loc
        val remAfter = (pendingBankedResetTotalCount - 1).coerceAtLeast(0)
        val hasSpare = claimReset.hasQuotaToSpare(claimAccount)
        val expClause = claimReset.formattedExpireMmDd?.let { "，%s 过期".loc(it) } ?: ""
        val remText = if (remAfter > 0) "剩余 %d 张".loc(remAfter) else "无剩余重置券".loc

        AlertDialog(
            onDismissRequest = {
                if (!isClaimingBankedReset) {
                    pendingBankedReset = null
                    pendingBankedResetAccount = null
                    bankedResetClaimError = null
                }
            },
            title = {
                Text(
                    text = "使用 1 张额度重置券？".loc,
                    color = colors.textPrimary,
                    fontWeight = FontWeight.Bold,
                    fontSize = 16.sp
                )
            },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text(
                        text = "将消耗最早过期的「%1\$s」%2\$s，把 %3\$s 立即恢复至 100%%。核销后%4\$s。".loc(
                            claimReset.resolvedTitle,
                            expClause,
                            scopeLabel,
                            remText
                        ),
                        color = colors.textSecondary,
                        fontSize = 13.5.sp,
                        lineHeight = 19.sp
                    )
                    if (hasSpare) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(9.dp))
                                .background(amberWarn.copy(alpha = if (isDark) 0.14f else 0.10f))
                                .border(0.8.dp, amberWarn.copy(alpha = 0.36f), RoundedCornerShape(9.dp))
                                .padding(horizontal = 10.dp, vertical = 8.dp),
                            horizontalArrangement = Arrangement.spacedBy(7.dp),
                            verticalAlignment = Alignment.Top
                        ) {
                            Icon(
                                imageVector = Icons.Default.Warning,
                                contentDescription = null,
                                tint = amberWarn,
                                modifier = Modifier.padding(top = 1.dp).size(15.dp)
                            )
                            Text(
                                text = "当前仍有 ≥20% 剩余额度，核销后未用完的额度不会结转。".loc,
                                color = amberWarn,
                                fontSize = 12.sp,
                                lineHeight = 16.5.sp,
                                fontWeight = FontWeight.Medium
                            )
                        }
                    }
                    bankedResetClaimError?.let { errMsg ->
                        Text(
                            text = errMsg,
                            color = colors.accentRed,
                            fontSize = 12.sp,
                            lineHeight = 16.sp,
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(9.dp))
                                .background(colors.accentRed.copy(alpha = 0.10f))
                                .border(0.8.dp, colors.accentRed.copy(alpha = 0.30f), RoundedCornerShape(9.dp))
                                .padding(horizontal = 10.dp, vertical = 8.dp)
                        )
                    }
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        if (isClaimingBankedReset) return@Button
                        isClaimingBankedReset = true
                        bankedResetClaimError = null
                        scope.launch {
                            try {
                                val res = onClaimBankedReset(claimReset.resetId, pendingBankedResetRequestId)
                                res.onSuccess {
                                    pendingBankedReset = null
                                    pendingBankedResetAccount = null
                                    bankedResetClaimError = null
                                    bankedResetRedeemedMessage = "已核销「%1\$s」，%2\$s 已恢复至 100%%".loc(
                                        claimReset.resolvedTitle,
                                        scopeLabel
                                    )
                                }.onFailure { err ->
                                    bankedResetClaimError = err.message
                                        ?.takeIf { it.isNotBlank() }
                                        ?: "暂时无法重置额度，请稍后重试。".loc
                                    onRefresh()
                                }
                            } finally {
                                isClaimingBankedReset = false
                            }
                        }
                    },
                    enabled = !isClaimingBankedReset,
                    colors = ButtonDefaults.buttonColors(
                        containerColor = tealAccent,
                        contentColor = Color.White
                    ),
                    shape = RoundedCornerShape(9.dp)
                ) {
                    if (isClaimingBankedReset) {
                        CircularProgressIndicator(
                            color = Color.White,
                            strokeWidth = 2.dp,
                            modifier = Modifier.size(14.dp)
                        )
                        Spacer(modifier = Modifier.width(6.dp))
                    }
                    Text(
                        text = if (isClaimingBankedReset) "重置中...".loc else "确认重置".loc,
                        fontWeight = FontWeight.SemiBold,
                        fontSize = 13.5.sp
                    )
                }
            },
            dismissButton = {
                TextButton(
                    onClick = {
                        if (!isClaimingBankedReset) {
                            pendingBankedReset = null
                            pendingBankedResetAccount = null
                            bankedResetClaimError = null
                        }
                    },
                    enabled = !isClaimingBankedReset
                ) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            },
            containerColor = colors.surface
        )
    }
}

