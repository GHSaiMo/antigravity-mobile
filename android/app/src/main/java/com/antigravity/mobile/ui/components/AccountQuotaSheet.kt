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
            return@LaunchedEffect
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
                                contentDescription = "Refresh",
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

private val CompactPlatformTextStyle = PlatformTextStyle(includeFontPadding = false)
private val CompactTextStyle = TextStyle(platformStyle = CompactPlatformTextStyle)

@Composable
private fun AccountQuotaCard(
    account: CockpitAccountQuota,
    isCurrent: Boolean,
    isMasked: Boolean,
    showWeeklyPaceCursor: Boolean = true,
    selectedQuotaBucket: QuotaBucketKind = QuotaBucketKind.GEMINI_5H,
    onSelectQuotaBucket: ((QuotaBucketKind) -> Unit)? = null,
    onWeeklyClick: ((String, com.antigravity.mobile.data.model.WeeklyPaceInfo, CockpitQuotaBucket?) -> Unit)? = null,
    isSwitching: Boolean = false,
    switchEnabled: Boolean = true,
    onSwitch: (() -> Unit)?,
    isClaimingBankedReset: Boolean = false,
    onTapUseBankedReset: ((com.antigravity.mobile.data.model.BankedQuotaReset, Int) -> Unit)? = null
) {
    val colors = AntigravityTheme.colors

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(14.dp))
            .background(colors.surface)
            .border(
                if (isCurrent) 1.5.dp else 0.5.dp,
                if (isCurrent) colors.accentBlue.copy(alpha = 0.45f) else colors.border,
                RoundedCornerShape(14.dp)
            )
            .padding(horizontal = 12.dp, vertical = 11.dp),
        verticalArrangement = Arrangement.spacedBy(9.dp)
    ) {
        // Header row: Email + Tier Badge + iOS-style Switch button for non-current accounts
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Row(
                modifier = Modifier.weight(1f),
                verticalAlignment = Alignment.CenterVertically
            ) {
                val displayEmail = if (isMasked) maskEmail(account.email) else account.email
                Text(
                    text = displayEmail,
                    color = colors.textPrimary,
                    fontSize = 15.sp,
                    lineHeight = 18.sp,
                    fontWeight = FontWeight.SemiBold,
                    style = CompactTextStyle,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
                TierBadge(tier = account.subscriptionTier)
            }

            if (!isCurrent && onSwitch != null) {
                Spacer(modifier = Modifier.width(8.dp))
                IosSwitchButton(
                    isLoading = isSwitching,
                    enabled = switchEnabled && !isSwitching,
                    onClick = onSwitch
                )
            }
        }

        HorizontalDivider(color = colors.separator.copy(alpha = 0.25f), thickness = 0.5.dp)

        val isFree = account.isFreeTier
        val resolvedSelectedKind = if (isCurrent) {
            account.resolvedQuotaDisplay(selectedQuotaBucket)?.first
        } else {
            null
        }

        // Metrics Grid: Free accounts show 2 weekly quotas; others show 4 metrics (5h + weekly)
        Column(
            modifier = Modifier.fillMaxWidth(),
            verticalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            if (isFree) {
                // Free 账号仅展示两个 weekly 数值：Row 1: Left Gemini · Weekly, Right Claude · Weekly
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    QuotaMetricCell(
                        title = "Gemini · Weekly",
                        bucket = account.geminiWeekly,
                        tier = account.subscriptionTier,
                        showPaceCursor = showWeeklyPaceCursor,
                        isCurrentAccount = isCurrent,
                        isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.GEMINI_WEEKLY,
                        onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.GEMINI_WEEKLY) } },
                        onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Gemini · Weekly", it, account.geminiWeekly) } },
                        modifier = Modifier.weight(1f)
                    )
                    QuotaMetricCell(
                        title = "Claude · Weekly",
                        bucket = account.claudeWeekly,
                        tier = account.subscriptionTier,
                        showPaceCursor = showWeeklyPaceCursor,
                        isCurrentAccount = isCurrent,
                        isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.CLAUDE_WEEKLY,
                        onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.CLAUDE_WEEKLY) } },
                        onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Claude · Weekly", it, account.claudeWeekly) } },
                        modifier = Modifier.weight(1f)
                    )
                }
            } else {
                // Row 1: Gemini (5h in left, Weekly in right)
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    QuotaMetricCell(
                        title = "Gemini · 5h",
                        bucket = account.gemini5h,
                        tier = account.subscriptionTier,
                        showPaceCursor = showWeeklyPaceCursor,
                        isCurrentAccount = isCurrent,
                        isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.GEMINI_5H,
                        onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.GEMINI_5H) } },
                        onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Gemini · 5h", it, account.gemini5h) } },
                        modifier = Modifier.weight(1f)
                    )
                    QuotaMetricCell(
                        title = "Gemini · Weekly",
                        bucket = account.geminiWeekly,
                        tier = account.subscriptionTier,
                        showPaceCursor = showWeeklyPaceCursor,
                        isCurrentAccount = isCurrent,
                        isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.GEMINI_WEEKLY,
                        onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.GEMINI_WEEKLY) } },
                        onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Gemini · Weekly", it, account.geminiWeekly) } },
                        modifier = Modifier.weight(1f)
                    )
                }

                // Row 2: Claude (5h in left, Weekly in right)
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    QuotaMetricCell(
                        title = "Claude · 5h",
                        bucket = account.claude5h,
                        tier = account.subscriptionTier,
                        showPaceCursor = showWeeklyPaceCursor,
                        isCurrentAccount = isCurrent,
                        isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.CLAUDE_5H,
                        onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.CLAUDE_5H) } },
                        onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Claude · 5h", it, account.claude5h) } },
                        modifier = Modifier.weight(1f)
                    )
                    QuotaMetricCell(
                        title = "Claude · Weekly",
                        bucket = account.claudeWeekly,
                        tier = account.subscriptionTier,
                        showPaceCursor = showWeeklyPaceCursor,
                        isCurrentAccount = isCurrent,
                        isSelected = isCurrent && resolvedSelectedKind == QuotaBucketKind.CLAUDE_WEEKLY,
                        onSelect = onSelectQuotaBucket?.let { cb -> { cb(QuotaBucketKind.CLAUDE_WEEKLY) } },
                        onWeeklyClick = onWeeklyClick?.let { cb -> { cb("Claude · Weekly", it, account.claudeWeekly) } },
                        modifier = Modifier.weight(1f)
                    )
                }
            }
        }

        val activeResets = account.activeBankedResets
        if (activeResets.isNotEmpty()) {
            HorizontalDivider(color = colors.separator.copy(alpha = 0.25f), thickness = 0.5.dp)
            if (isCurrent && onTapUseBankedReset != null) {
                BankedResetsVaultSection(
                    resets = activeResets,
                    isClaiming = isClaimingBankedReset,
                    onTapUseReset = onTapUseBankedReset
                )
            } else {
                BankedResetsReadOnlySection(resets = activeResets)
            }
        }
    }
}

@Composable
private fun BankedResetsVaultSection(
    resets: List<com.antigravity.mobile.data.model.BankedQuotaReset>,
    isClaiming: Boolean,
    onTapUseReset: (com.antigravity.mobile.data.model.BankedQuotaReset, Int) -> Unit
) {
    val colors = AntigravityTheme.colors
    val isDark = colors.isDark
    val density = LocalDensity.current.density
    val totalCount = remember(resets) { resets.sumOf { it.remainingCount.coerceAtLeast(0) } }
    val nextClaimable = remember(resets) { resets.firstOrNull { it.effectiveClaimable } }
    val highlightId = nextClaimable?.resetId ?: resets.firstOrNull()?.resetId.orEmpty()
    val vaultKey = if (nextClaimable != null) "claim:${nextClaimable.resetId}" else "__locked__"
    val isSoonAccent = nextClaimable?.isExpiringSoon == true

    val accentColor = when {
        isSoonAccent -> if (isDark) Color(0xFFF59E0B) else Color(0xFFD97706)
        else -> if (isDark) Color(0xFF14B8A6) else Color(0xFF0D9488)
    }
    val amberWarn = if (isDark) Color(0xFFF59E0B) else Color(0xFFD97706)

    val ineligibleNote = remember(resets, nextClaimable) {
        if (nextClaimable != null) null
        else {
            val first = resets.firstOrNull()
            when {
                first?.isUsageBelowThreshold == true -> "当前覆盖额度已满 100%，暂无需重置".loc
                first?.isPlanManagerOnly == true -> "仅 Google One 家庭组管理员可核销重置券".loc
                else -> "当前暂不可使用重置券".loc
            }
        }
    }

    var isOpen by remember(vaultKey) { mutableStateOf(false) }
    var handleSpun by remember(vaultKey) { mutableStateOf(false) }
    var coinPopped by remember(vaultKey) { mutableStateOf(false) }

    LaunchedEffect(vaultKey, nextClaimable != null) {
        if (nextClaimable != null) {
            kotlinx.coroutines.delay(420L)
            handleSpun = true
            kotlinx.coroutines.delay(220L)
            isOpen = true
            kotlinx.coroutines.delay(280L)
            coinPopped = true
        } else {
            coinPopped = false
            isOpen = false
            handleSpun = false
        }
    }

    val handleDeg by animateFloatAsState(
        targetValue = if (handleSpun) -210f else 0f,
        animationSpec = tween(durationMillis = 520, easing = FastOutSlowInEasing),
        label = "vaultHandleDeg"
    )
    val doorDeg by animateFloatAsState(
        targetValue = if (isOpen) -112f else 0f,
        animationSpec = spring(dampingRatio = 0.72f, stiffness = Spring.StiffnessLow),
        label = "vaultDoorDeg"
    )
    val stageShiftX by animateFloatAsState(
        targetValue = if (isOpen) 10f else 0f,
        animationSpec = spring(dampingRatio = 0.76f, stiffness = Spring.StiffnessLow),
        label = "vaultStageShiftX"
    )
    val coinScale by animateFloatAsState(
        targetValue = if (coinPopped) 1.08f else 0.54f,
        animationSpec = spring(dampingRatio = 0.62f, stiffness = Spring.StiffnessMediumLow),
        label = "vaultCoinScale"
    )
    val coin2Scale by animateFloatAsState(
        targetValue = if (coinPopped) 0.56f else 0.42f,
        animationSpec = spring(dampingRatio = 0.70f, stiffness = Spring.StiffnessMediumLow),
        label = "vaultCoin2Scale"
    )
    val glowAlpha by animateFloatAsState(
        targetValue = if (isOpen) 0.28f else 0f,
        animationSpec = tween(durationMillis = 480),
        label = "vaultGlowAlpha"
    )
    val infiniteTransition = rememberInfiniteTransition(label = "vaultFloat")
    val floatOffset by infiniteTransition.animateFloat(
        initialValue = 0f,
        targetValue = -3.2f,
        animationSpec = infiniteRepeatable(
            animation = tween(1700, easing = FastOutSlowInEasing),
            repeatMode = RepeatMode.Reverse
        ),
        label = "vaultCoinFloat"
    )
    val starPulse by infiniteTransition.animateFloat(
        initialValue = 0.25f,
        targetValue = 1.0f,
        animationSpec = infiniteRepeatable(
            animation = tween(1700, easing = FastOutSlowInEasing),
            repeatMode = RepeatMode.Reverse
        ),
        label = "vaultStarPulse"
    )

    val doorFill = if (isDark) Color(0xFF242730) else Color(0xFFECEFF4)
    val doorStroke = colors.textPrimary.copy(alpha = if (isDark) 0.24f else 0.22f)
    val insideFill = if (isDark) Color(0xFF12151C) else Color(0xFFD2DAE2)
    val deepFill = if (isDark) Color(0xFF0C0F16) else Color(0xFFC2CCD7)
    val plateFill = colors.surface
    val cardBorder = if (nextClaimable != null) {
        accentColor.copy(alpha = if (isDark) 0.36f else 0.30f)
    } else {
        colors.border
    }

    Column(
        modifier = Modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(7.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Text(
                text = "额度重置保险库".loc,
                color = colors.textPrimary,
                fontSize = 12.5.sp,
                fontWeight = FontWeight.SemiBold,
                style = CompactTextStyle
            )
            Text(
                text = "优先消耗最早过期".loc,
                color = colors.textMuted,
                fontSize = 11.sp,
                style = CompactTextStyle
            )
        }

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .background(colors.surfaceVariant.copy(alpha = if (isDark) 0.88f else 0.62f))
                .border(0.8.dp, cardBorder, RoundedCornerShape(12.dp))
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(14.dp)
            ) {
                // Interactive 3D Vault Stage (144x128 dp)
                Box(
                    modifier = Modifier
                        .width(144.dp)
                        .height(128.dp)
                        .clip(RoundedCornerShape(10.dp))
                        .background(accentColor.copy(alpha = if (isDark) 0.16f else 0.12f))
                        .clickable {
                            val next = !isOpen
                            isOpen = next
                            handleSpun = next
                            coinPopped = next
                        },
                    contentAlignment = Alignment.Center
                ) {
                    Box(
                        modifier = Modifier
                            .size(116.dp)
                            .graphicsLayer { translationX = stageShiftX * density },
                        contentAlignment = Alignment.Center
                    ) {
                        // Vault body, hinges, depth, interior & glow
                        Canvas(modifier = Modifier.fillMaxSize()) {
                            val cx = size.width / 2f
                            val cy = size.height / 2f
                            val r = size.minDimension * 0.415f

                            // Hinges
                            val hingeW = 11.dp.toPx()
                            val hingeH = 14.dp.toPx()
                            drawRoundRect(
                                color = doorFill,
                                topLeft = Offset(cx - r - hingeW * 0.62f, cy - r * 0.46f - hingeH / 2f),
                                size = Size(hingeW, hingeH),
                                cornerRadius = androidx.compose.ui.geometry.CornerRadius(3.dp.toPx())
                            )
                            drawRoundRect(
                                color = doorFill,
                                topLeft = Offset(cx - r - hingeW * 0.62f, cy + r * 0.46f - hingeH / 2f),
                                size = Size(hingeW, hingeH),
                                cornerRadius = androidx.compose.ui.geometry.CornerRadius(3.dp.toPx())
                            )

                            // Shadow depth + outer frame + chamber interior + glow
                            drawCircle(color = Color.Black.copy(alpha = if (isDark) 0.45f else 0.14f), radius = r, center = Offset(cx + 3.dp.toPx(), cy + 3.dp.toPx()))
                            drawCircle(color = doorFill, radius = r, center = Offset(cx, cy))
                            drawCircle(color = doorStroke, radius = r, center = Offset(cx, cy), style = Stroke(width = 1.4.dp.toPx()))
                            drawCircle(color = insideFill, radius = r * 0.80f, center = Offset(cx, cy))
                            drawCircle(color = deepFill, radius = r * 0.60f, center = Offset(cx, cy))
                            if (glowAlpha > 0.01f) {
                                drawCircle(color = accentColor.copy(alpha = glowAlpha), radius = r * 0.78f, center = Offset(cx, cy))
                            }
                        }

                        // Secondary coin when count > 1
                        if (totalCount > 1) {
                            Box(
                                modifier = Modifier
                                    .size(50.dp)
                                    .graphicsLayer {
                                        scaleX = coin2Scale
                                        scaleY = coin2Scale
                                        translationX = (if (coinPopped) 16f else 8f) * density
                                        translationY = (if (coinPopped) -14f else -8f) * density
                                        alpha = if (coinPopped) 0.72f else 0.45f
                                    }
                                    .clip(CircleShape)
                                    .background(accentColor.copy(alpha = 0.85f))
                                    .border(1.5.dp, Color.White.copy(alpha = 0.35f), CircleShape)
                            )
                        }

                        // Primary floating 100% coin
                        Box(
                            modifier = Modifier
                                .size(50.dp)
                                .graphicsLayer {
                                    scaleX = coinScale
                                    scaleY = coinScale
                                    translationY = (if (coinPopped) floatOffset else 3f) * density
                                    alpha = if (coinPopped) 1f else 0.58f
                                }
                                .clip(CircleShape)
                                .background(accentColor)
                                .border(2.dp, Color.White.copy(alpha = 0.42f), CircleShape),
                            contentAlignment = Alignment.Center
                        ) {
                            Row(verticalAlignment = Alignment.Bottom) {
                                Text(
                                    text = "100",
                                    color = Color.White,
                                    fontSize = 13.sp,
                                    fontWeight = FontWeight.Bold,
                                    style = CompactTextStyle
                                )
                                Text(
                                    text = "%",
                                    color = Color.White,
                                    fontSize = 8.5.sp,
                                    fontWeight = FontWeight.Bold,
                                    style = CompactTextStyle,
                                    modifier = Modifier.padding(bottom = 1.dp)
                                )
                            }
                        }

                        // 3D swinging door layer
                        Canvas(
                            modifier = Modifier
                                .fillMaxSize()
                                .graphicsLayer {
                                    rotationY = doorDeg
                                    cameraDistance = 12f * density
                                    transformOrigin = TransformOrigin(0.09f, 0.5f)
                                }
                        ) {
                            val cx = size.width / 2f
                            val cy = size.height / 2f
                            val r = size.minDimension * 0.415f

                            // 3D door rim shadow + front face
                            drawCircle(color = colors.textPrimary.copy(alpha = if (isDark) 0.10f else 0.16f), radius = r, center = Offset(cx + 2.dp.toPx(), cy + 1.5.dp.toPx()))
                            drawCircle(color = doorFill, radius = r, center = Offset(cx, cy))
                            drawCircle(color = doorStroke, radius = r, center = Offset(cx, cy), style = Stroke(width = 1.4.dp.toPx()))

                            // 8 bolts
                            val boltR = r * 0.86f
                            for (i in 0 until 8) {
                                val rad = Math.toRadians(i * 45.0)
                                val bx = cx + (kotlin.math.cos(rad) * boltR).toFloat()
                                val by = cy + (kotlin.math.sin(rad) * boltR).toFloat()
                                drawCircle(color = colors.textPrimary.copy(alpha = 0.30f), radius = 2.2.dp.toPx(), center = Offset(bx, by))
                            }

                            // Inner plate + dial ticks + accent meter ring
                            drawCircle(color = plateFill, radius = r * 0.71f, center = Offset(cx, cy))
                            drawCircle(color = colors.textPrimary.copy(alpha = 0.14f), radius = r * 0.71f, center = Offset(cx, cy), style = Stroke(width = 1.dp.toPx()))
                            drawCircle(
                                color = colors.textPrimary.copy(alpha = 0.32f),
                                radius = r * 0.62f,
                                center = Offset(cx, cy),
                                style = Stroke(
                                    width = 3.dp.toPx(),
                                    pathEffect = PathEffect.dashPathEffect(floatArrayOf(1.4.dp.toPx(), 7.8.dp.toPx()), 0f)
                                )
                            )
                            drawCircle(color = accentColor, radius = r * 0.45f, center = Offset(cx, cy), style = Stroke(width = 6.dp.toPx()))

                            // 3-spoke rotating handle wheel
                            rotate(degrees = handleDeg, pivot = Offset(cx, cy)) {
                                val spokeLen = r * 0.28f
                                for (s in 0 until 3) {
                                    val rad = Math.toRadians(-90.0 + s * 120.0)
                                    val sx = cx + (kotlin.math.cos(rad) * spokeLen).toFloat()
                                    val sy = cy + (kotlin.math.sin(rad) * spokeLen).toFloat()
                                    drawLine(
                                        color = colors.textPrimary.copy(alpha = 0.82f),
                                        start = Offset(cx, cy),
                                        end = Offset(sx, sy),
                                        strokeWidth = 3.dp.toPx(),
                                        cap = StrokeCap.Round
                                    )
                                }
                                drawCircle(color = colors.textPrimary.copy(alpha = 0.86f), radius = 4.5.dp.toPx(), center = Offset(cx, cy))
                            }
                        }

                        // Twinkling 4-point sparkles when opened
                        if (coinPopped) {
                            Canvas(modifier = Modifier.fillMaxSize()) {
                                fun drawSparkle(center: Offset, rad: Float, a: Float) {
                                    val p = Path().apply {
                                        moveTo(center.x, center.y - rad)
                                        lineTo(center.x + rad * 0.28f, center.y - rad * 0.28f)
                                        lineTo(center.x + rad, center.y)
                                        lineTo(center.x + rad * 0.28f, center.y + rad * 0.28f)
                                        lineTo(center.x, center.y + rad)
                                        lineTo(center.x - rad * 0.28f, center.y + rad * 0.28f)
                                        lineTo(center.x - rad, center.y)
                                        lineTo(center.x - rad * 0.28f, center.y - rad * 0.28f)
                                        close()
                                    }
                                    drawPath(p, color = accentColor.copy(alpha = a))
                                }
                                drawSparkle(Offset(size.width * 0.86f, size.height * 0.16f), 5.dp.toPx(), starPulse)
                                drawSparkle(Offset(size.width * 0.92f, size.height * 0.74f), 3.8.dp.toPx(), 1.2f - starPulse)
                                drawSparkle(Offset(size.width * 0.16f, size.height * 0.84f), 4.2.dp.toPx(), starPulse * 0.9f)
                            }
                        }
                    }
                }

                // Right column: Big tabular count + primary Use reset button
                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.Center,
                    horizontalAlignment = Alignment.Start
                ) {
                    Text(
                        text = "$totalCount",
                        color = colors.textPrimary,
                        fontSize = 38.sp,
                        lineHeight = 40.sp,
                        fontWeight = FontWeight.SemiBold,
                        style = CompactTextStyle.copy(fontFeatureSettings = "tnum")
                    )
                    Text(
                        text = "可用".loc,
                        color = colors.textMuted,
                        fontSize = 12.sp,
                        style = CompactTextStyle,
                        modifier = Modifier.padding(top = 2.dp, bottom = 12.dp)
                    )
                    Button(
                        onClick = {
                            nextClaimable?.let { onTapUseReset(it, totalCount) }
                        },
                        enabled = nextClaimable != null && !isClaiming,
                        colors = ButtonDefaults.buttonColors(
                            containerColor = accentColor,
                            contentColor = Color.White,
                            disabledContainerColor = accentColor.copy(alpha = 0.42f),
                            disabledContentColor = Color.White.copy(alpha = 0.85f)
                        ),
                        shape = RoundedCornerShape(8.dp),
                        contentPadding = PaddingValues(horizontal = 14.dp, vertical = 6.dp),
                        modifier = Modifier.height(34.dp)
                    ) {
                        if (isClaiming) {
                            CircularProgressIndicator(
                                color = Color.White,
                                strokeWidth = 1.8.dp,
                                modifier = Modifier.size(13.dp)
                            )
                            Spacer(modifier = Modifier.width(5.dp))
                        }
                        Text(
                            text = if (isClaiming) "重置中...".loc else "使用重置".loc,
                            fontSize = 12.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1
                        )
                    }
                }
            }

            if (ineligibleNote != null) {
                HorizontalDivider(color = colors.separator.copy(alpha = 0.25f), thickness = 0.5.dp)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 11.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.Info,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(14.dp)
                    )
                    Text(
                        text = ineligibleNote,
                        color = colors.textMuted,
                        fontSize = 12.sp,
                        lineHeight = 16.sp
                    )
                }
            }

            HorizontalDivider(color = colors.separator.copy(alpha = 0.25f), thickness = 0.5.dp)

            resets.forEachIndexed { idx, card ->
                if (idx > 0) {
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.20f), thickness = 0.5.dp)
                }
                val isNext = card.resetId == highlightId
                val longExp = card.formattedExpireMmDd?.let { mmdd ->
                    if (card.isExpired) "已过期".loc
                    else "%1\$s 过期（剩 %2\$d 天）".loc(mmdd, card.expireDaysLeft ?: 0)
                }
                val descParts = listOfNotNull(card.formattedBuckets, longExp)
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(
                            if (isNext && coinPopped) accentColor.copy(alpha = 0.05f) else Color.Transparent
                        )
                        .padding(horizontal = 11.dp, vertical = 8.dp),
                    verticalArrangement = Arrangement.spacedBy(2.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = card.resolvedTitle,
                            color = colors.textPrimary,
                            fontSize = 12.5.sp,
                            lineHeight = 16.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )
                        if (card.remainingCount > 1) {
                            Spacer(modifier = Modifier.width(6.dp))
                            Text(
                                text = "剩 %d 张".loc(card.remainingCount),
                                color = colors.textPrimary,
                                fontSize = 10.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                style = CompactTextStyle,
                                modifier = Modifier
                                    .clip(RoundedCornerShape(999.dp))
                                    .background(colors.textSecondary.copy(alpha = if (isDark) 0.18f else 0.12f))
                                    .padding(horizontal = 7.dp, vertical = 2.dp)
                            )
                        }
                    }
                    if (descParts.isNotEmpty()) {
                        Text(
                            text = descParts.joinToString(" · "),
                            color = if (card.isExpiringSoon) amberWarn else colors.textMuted,
                            fontSize = 11.5.sp,
                            lineHeight = 15.sp,
                            fontWeight = if (card.isExpiringSoon) FontWeight.SemiBold else FontWeight.Normal,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
            }
        }
    }
}

private fun buildBankedResetTicketPath(
    size: Size,
    cornerRadiusPx: Float,
    stubWidthPx: Float,
    notchRadiusPx: Float,
    layoutDirection: LayoutDirection = LayoutDirection.Ltr
): Pair<Path, Float> {
    val w = size.width
    val h = size.height
    val r = minOf(cornerRadiusPx, w / 2f, h / 2f)
    val nr = minOf(notchRadiusPx, h / 3f)
    val minCutX = r + nr + 2f
    val maxCutX = (w - r - nr - 2f).coerceAtLeast(minCutX)
    val rawCutX = if (layoutDirection == LayoutDirection.Rtl) stubWidthPx else (w - stubWidthPx)
    val cutX = rawCutX.coerceIn(minCutX, maxCutX)

    val path = Path().apply {
        moveTo(r, 0f)
        lineTo(cutX - nr, 0f)
        arcTo(
            rect = Rect(cutX - nr, -nr, cutX + nr, nr),
            startAngleDegrees = 180f,
            sweepAngleDegrees = -180f,
            forceMoveTo = false
        )
        lineTo(w - r, 0f)
        arcTo(
            rect = Rect(w - 2f * r, 0f, w, 2f * r),
            startAngleDegrees = -90f,
            sweepAngleDegrees = 90f,
            forceMoveTo = false
        )
        lineTo(w, h - r)
        arcTo(
            rect = Rect(w - 2f * r, h - 2f * r, w, h),
            startAngleDegrees = 0f,
            sweepAngleDegrees = 90f,
            forceMoveTo = false
        )
        lineTo(cutX + nr, h)
        arcTo(
            rect = Rect(cutX - nr, h - nr, cutX + nr, h + nr),
            startAngleDegrees = 0f,
            sweepAngleDegrees = -180f,
            forceMoveTo = false
        )
        lineTo(r, h)
        arcTo(
            rect = Rect(0f, h - 2f * r, 2f * r, h),
            startAngleDegrees = 90f,
            sweepAngleDegrees = 90f,
            forceMoveTo = false
        )
        lineTo(0f, r)
        arcTo(
            rect = Rect(0f, 0f, 2f * r, 2f * r),
            startAngleDegrees = 180f,
            sweepAngleDegrees = 90f,
            forceMoveTo = false
        )
        close()
    }
    return path to cutX
}

private class BankedResetTicketShape(
    private val cornerRadius: Dp,
    private val stubWidth: Dp,
    private val notchRadius: Dp
) : Shape {
    override fun createOutline(
        size: Size,
        layoutDirection: LayoutDirection,
        density: Density
    ): Outline = with(density) {
        val (path, _) = buildBankedResetTicketPath(
            size = size,
            cornerRadiusPx = cornerRadius.toPx(),
            stubWidthPx = stubWidth.toPx(),
            notchRadiusPx = notchRadius.toPx(),
            layoutDirection = layoutDirection
        )
        Outline.Generic(path)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun BankedResetsReadOnlySection(
    resets: List<com.antigravity.mobile.data.model.BankedQuotaReset>
) {
    val colors = AntigravityTheme.colors
    val isDark = colors.isDark
    val tealAccent = if (isDark) Color(0xFF14B8A6) else Color(0xFF0D9488)
    val amberWarn = if (isDark) Color(0xFFF59E0B) else Color(0xFFD97706)
    val pillBg = colors.textSecondary.copy(alpha = if (isDark) 0.16f else 0.12f)
    val stubWidth = 80.dp
    val cornerRadius = 10.dp
    val notchRadius = 5.dp
    val ticketShape = remember(cornerRadius, stubWidth, notchRadius) {
        BankedResetTicketShape(cornerRadius, stubWidth, notchRadius)
    }

    Column(
        modifier = Modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        resets.forEach { card ->
            val isReady = card.effectiveClaimable
            val isReadySoon = isReady && card.isExpiringSoon
            val stubAccent = when {
                isReadySoon -> amberWarn
                isReady -> tealAccent
                else -> colors.textSecondary
            }
            val stubFill = when {
                isReadySoon -> amberWarn.copy(alpha = if (isDark) 0.15f else 0.12f)
                isReady -> tealAccent.copy(alpha = if (isDark) 0.15f else 0.11f)
                else -> Color.Transparent
            }
            val borderColor = when {
                isReadySoon -> amberWarn.copy(alpha = if (isDark) 0.44f else 0.40f)
                isReady -> tealAccent.copy(alpha = if (isDark) 0.38f else 0.34f)
                else -> colors.border
            }
            val dashColor = when {
                isReadySoon -> amberWarn.copy(alpha = 0.45f)
                isReady -> tealAccent.copy(alpha = if (isDark) 0.42f else 0.36f)
                else -> colors.textSecondary.copy(alpha = 0.24f)
            }
            val borderWidthDp = if (isReady) 0.9.dp else 0.6.dp
            val pills = card.scopePills
            val expireText = card.formattedExpireMmDd?.let { mmdd ->
                if (card.isExpiringSoon) "%s 临期".loc(mmdd) else "%s 过期".loc(mmdd)
            }
            val statusText = when {
                card.isExpired -> "已过期".loc
                isReady -> "可核销".loc
                card.isUsageBelowThreshold -> "未达阈值".loc
                card.isPlanManagerOnly -> "仅方案管理员".loc
                else -> "暂不可用".loc
            }

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(IntrinsicSize.Min)
                    .clip(ticketShape)
                    .background(colors.surfaceVariant.copy(alpha = if (isDark) 0.85f else 0.58f))
                    .drawWithContent {
                        drawContent()
                        val nrPx = minOf(notchRadius.toPx(), size.height / 3f)
                        val (borderPath, cutX) = buildBankedResetTicketPath(
                            size = size,
                            cornerRadiusPx = cornerRadius.toPx(),
                            stubWidthPx = stubWidth.toPx(),
                            notchRadiusPx = notchRadius.toPx(),
                            layoutDirection = layoutDirection
                        )
                        val dashStartY = nrPx + 1.dp.toPx()
                        val dashEndY = (size.height - nrPx - 1.dp.toPx()).coerceAtLeast(dashStartY)
                        drawLine(
                            color = dashColor,
                            start = Offset(cutX, dashStartY),
                            end = Offset(cutX, dashEndY),
                            strokeWidth = 1.dp.toPx(),
                            pathEffect = PathEffect.dashPathEffect(
                                floatArrayOf(3.dp.toPx(), 2.5.dp.toPx()),
                                0f
                            )
                        )
                        drawPath(
                            path = borderPath,
                            color = borderColor,
                            style = Stroke(width = borderWidthDp.toPx())
                        )
                    },
                verticalAlignment = Alignment.CenterVertically
            ) {
                Column(
                    modifier = Modifier
                        .weight(1f)
                        .padding(start = 11.dp, end = 10.dp, top = 8.dp, bottom = 8.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Text(
                            text = card.resolvedTitle,
                            color = colors.textPrimary,
                            fontSize = 12.5.sp,
                            lineHeight = 15.sp,
                            fontWeight = FontWeight.SemiBold,
                            style = CompactTextStyle,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )
                        if (expireText != null) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(2.5.dp)
                            ) {
                                if (card.isExpiringSoon) {
                                    Icon(
                                        imageVector = Icons.Default.Schedule,
                                        contentDescription = null,
                                        tint = amberWarn,
                                        modifier = Modifier.size(10.dp)
                                    )
                                }
                                Text(
                                    text = expireText,
                                    color = if (card.isExpiringSoon) amberWarn else colors.textSecondary,
                                    fontSize = 10.sp,
                                    lineHeight = 12.sp,
                                    fontWeight = if (card.isExpiringSoon) FontWeight.Bold else FontWeight.Medium,
                                    style = CompactTextStyle,
                                    maxLines = 1,
                                    softWrap = false
                                )
                            }
                        }
                    }

                    if (pills.isNotEmpty()) {
                        FlowRow(
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                            verticalArrangement = Arrangement.spacedBy(3.dp)
                        ) {
                            pills.forEachIndexed { idx, pill ->
                                Box(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(4.dp))
                                        .background(pillBg)
                                        .padding(horizontal = 6.dp, vertical = 1.5.dp)
                                ) {
                                    val pillIsRtlScript = androidx.compose.ui.platform.LocalLayoutDirection.current == LayoutDirection.Rtl &&
                                        pill.any { it in '\u0590'..'\u05FF' || it in '\u0600'..'\u06FF' }
                                    Text(
                                        text = if (pillIsRtlScript) "\u200F$pill" else pill,
                                        color = if (idx == 0) colors.textPrimary.copy(alpha = 0.86f) else colors.textSecondary,
                                        fontSize = 10.sp,
                                        lineHeight = 12.sp,
                                        fontWeight = if (idx == 0) FontWeight.SemiBold else FontWeight.Medium,
                                        style = if (pillIsRtlScript) {
                                            CompactTextStyle.copy(textDirection = androidx.compose.ui.text.style.TextDirection.Rtl)
                                        } else {
                                            CompactTextStyle
                                        },
                                        maxLines = 1,
                                        softWrap = false
                                    )
                                }
                            }
                        }
                    }
                }

                Column(
                    modifier = Modifier
                        .width(stubWidth)
                        .fillMaxHeight()
                        .background(stubFill)
                        .padding(horizontal = 4.dp, vertical = 7.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.Center
                ) {
                    androidx.compose.runtime.CompositionLocalProvider(
                        androidx.compose.ui.platform.LocalLayoutDirection provides LayoutDirection.Ltr
                    ) {
                        Text(
                            text = "×${card.remainingCount}",
                            color = stubAccent,
                            fontSize = 15.5.sp,
                            lineHeight = 17.sp,
                            fontWeight = FontWeight.ExtraBold,
                            style = CompactTextStyle,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                    Spacer(modifier = Modifier.height(2.dp))
                    val isLongStubLabel = statusText.length >= 11
                    Text(
                        text = statusText,
                        color = stubAccent,
                        fontSize = if (isLongStubLabel) 8.5.sp else 9.5.sp,
                        lineHeight = if (isLongStubLabel) 10.sp else 11.sp,
                        fontWeight = FontWeight.SemiBold,
                        style = CompactTextStyle,
                        textAlign = TextAlign.Center,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }
    }
}

private fun carbonAuroraColors(isDark: Boolean): List<Color> = if (isDark) {
    listOf(Color(0xFF38BDF8), Color(0xFF6366F1), Color(0xFF2DD4BF))
} else {
    listOf(Color(0xFF0284C7), Color(0xFF4F46E5), Color(0xFF0D9488))
}

@Composable
private fun TierBadge(tier: String?) {
    val norm = tier?.trim()?.uppercase(Locale.US) ?: return
    val colors = AntigravityTheme.colors
    when (norm) {
        "ULTRA" -> {
            Spacer(modifier = Modifier.width(6.dp))
            Box(
                modifier = Modifier
                    .clip(RoundedCornerShape(5.dp))
                    .background(
                        Brush.linearGradient(
                            colors = listOf(
                                Color(0xFFD97706),
                                Color(0xFFF59E0B),
                                Color(0xFFEA580C)
                            )
                        )
                    )
                    .padding(horizontal = 6.dp, vertical = 2.dp),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = "ULTRA",
                    color = Color.White,
                    fontSize = 9.5.sp,
                    lineHeight = 11.sp,
                    fontWeight = FontWeight.ExtraBold,
                    letterSpacing = 0.5.sp,
                    style = TextStyle(
                        platformStyle = CompactPlatformTextStyle,
                        shadow = Shadow(
                            color = Color(0x557C2D12),
                            offset = Offset(0f, 1f),
                            blurRadius = 1.5f
                        )
                    )
                )
            }
        }
        "PRO" -> {
            Spacer(modifier = Modifier.width(6.dp))
            Box(
                modifier = Modifier
                    .clip(RoundedCornerShape(5.dp))
                    .background(
                        Brush.linearGradient(
                            colors = listOf(Color(0xFF1D4ED8), Color(0xFF0EA5A5))
                        )
                    )
                    .padding(horizontal = 6.dp, vertical = 2.dp),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = "PRO",
                    color = Color.White,
                    fontSize = 9.5.sp,
                    lineHeight = 11.sp,
                    fontWeight = FontWeight.Bold,
                    letterSpacing = 0.4.sp,
                    style = CompactTextStyle
                )
            }
        }
        "FREE" -> {
            Spacer(modifier = Modifier.width(6.dp))
            Box(
                modifier = Modifier
                    .clip(RoundedCornerShape(5.dp))
                    .background(colors.textSecondary.copy(alpha = 0.16f))
                    .border(0.5.dp, colors.textSecondary.copy(alpha = 0.32f), RoundedCornerShape(5.dp))
                    .padding(horizontal = 6.dp, vertical = 2.dp),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = "FREE",
                    color = colors.textSecondary,
                    fontSize = 9.5.sp,
                    lineHeight = 11.sp,
                    fontWeight = FontWeight.Bold,
                    letterSpacing = 0.4.sp,
                    style = CompactTextStyle
                )
            }
        }
    }
}

@Composable
private fun QuotaMetricCell(
    title: String,
    bucket: CockpitQuotaBucket?,
    isArgon: Boolean = false,
    isCarbon: Boolean = false,
    tier: String? = null,
    showPaceCursor: Boolean = true,
    isCurrentAccount: Boolean = false,
    isSelected: Boolean = false,
    onSelect: (() -> Unit)? = null,
    onWeeklyClick: ((com.antigravity.mobile.data.model.WeeklyPaceInfo) -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val percent = bucket?.remainingPercent?.coerceIn(0.0, 100.0) ?: 0.0
    val isPaceSupported = title.contains("Weekly", ignoreCase = true) ||
        title.contains("5h", ignoreCase = true) ||
        isArgon ||
        isCarbon ||
        title.contains("Argon", ignoreCase = true) ||
        title.contains("Carbon", ignoreCase = true)
    val paceInfo = remember(bucket, title, tier) {
        if (isPaceSupported) bucket?.calculatePaceForTitle(title, tier) else null
    }
    val argonAccent = if (colors.isDark) Color(0xFFFF9F0A) else Color(0xFFD97706)
    val carbonAccent = if (colors.isDark) Color(0xFF818CF8) else Color(0xFF4F46E5)
    val carbonAuroraColors = carbonAuroraColors(colors.isDark)
    val carbonTitleColors = if (colors.isDark) {
        listOf(Color(0xFF60A5FA), Color(0xFF818CF8), Color(0xFF2DD4BF))
    } else {
        listOf(Color(0xFF2563EB), Color(0xFF4F46E5), Color(0xFF0D9488))
    }
    val isDanger = percent <= 20.0
    val color = when {
        isCarbon -> if (isDanger) colors.accentRed else carbonAccent
        isArgon -> if (isDanger) colors.accentRed else argonAccent
        percent >= 50 -> colors.accentGreen
        percent > 20 -> colors.accentOrange
        else -> colors.accentRed
    }
    val isSpecial = isArgon || isCarbon
    val cellShape = RoundedCornerShape(if (isSpecial) 10.dp else 8.dp)
    var baseModifier = when {
        isCarbon -> {
            modifier
                .clip(cellShape)
                .background(
                    Brush.linearGradient(
                        colors = listOf(
                            Color(0xFF2563EB).copy(alpha = if (colors.isDark) 0.12f else 0.08f),
                            Color(0xFF4F46E5).copy(alpha = if (colors.isDark) 0.10f else 0.07f),
                            Color(0xFF0D9488).copy(alpha = if (colors.isDark) 0.08f else 0.06f)
                        )
                    )
                )
                .border(
                    1.dp,
                    Brush.linearGradient(
                        colors = listOf(
                            Color(0xFF3B82F6).copy(alpha = if (colors.isDark) 0.45f else 0.42f),
                            Color(0xFF6366F1).copy(alpha = if (colors.isDark) 0.42f else 0.38f),
                            Color(0xFF14B8A6).copy(alpha = if (colors.isDark) 0.38f else 0.36f)
                        )
                    ),
                    cellShape
                )
                .padding(horizontal = 11.dp, vertical = 10.dp)
        }
        isArgon -> {
            modifier
                .clip(cellShape)
                .background(
                    Brush.linearGradient(
                        colors = listOf(
                            Color(0xFFFF9F0A).copy(alpha = if (colors.isDark) 0.13f else 0.11f),
                            Color(0xFFF97316).copy(alpha = if (colors.isDark) 0.06f else 0.05f)
                        )
                    )
                )
                .border(
                    1.dp,
                    Brush.linearGradient(
                        colors = listOf(
                            Color(0xFFFFCA28).copy(alpha = if (colors.isDark) 0.42f else 0.48f),
                            Color(0xFFFF9F0A).copy(alpha = if (colors.isDark) 0.22f else 0.28f)
                        )
                    ),
                    cellShape
                )
                .padding(horizontal = 11.dp, vertical = 10.dp)
        }
        else -> {
            val cellMod = modifier
                .clip(cellShape)
                .background(colors.surfaceVariant.copy(alpha = if (colors.isDark) 0.85f else 0.55f))
                .let { mod ->
                    if (isSelected) {
                        mod.border(1.5.dp, colors.accentBlue.copy(alpha = if (colors.isDark) 0.85f else 0.75f), cellShape)
                    } else {
                        mod
                    }
                }
            cellMod.padding(horizontal = 9.dp, vertical = 9.5.dp)
        }
    }

    if (isCurrentAccount && !isSelected && onSelect != null) {
        baseModifier = baseModifier.clickable { onSelect() }
    } else if (isPaceSupported && paceInfo != null && onWeeklyClick != null) {
        baseModifier = baseModifier.clickable { onWeeklyClick(paceInfo) }
    }

    val cardDensity = LocalDensity.current
    val isLargeFontCard = cardDensity.fontScale >= 1.35f

    Column(
        modifier = baseModifier,
        verticalArrangement = Arrangement.spacedBy(if (isSpecial) 5.5.dp else 5.dp)
    ) {
        val displayTitle = L10n.localizeQuotaTitle(title)
        val renderTitle: @Composable () -> Unit = {
            if (isCarbon) {
                Text(
                    text = buildAnnotatedString {
                        withStyle(SpanStyle(brush = Brush.horizontalGradient(carbonTitleColors))) {
                            append(displayTitle)
                        }
                    },
                    fontSize = 11.5.sp,
                    lineHeight = 13.sp,
                    fontWeight = FontWeight.SemiBold,
                    style = CompactTextStyle,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            } else {
                Text(
                    text = displayTitle,
                    color = if (isArgon) argonAccent else colors.textSecondary,
                    fontSize = if (isSpecial) 11.5.sp else 11.sp,
                    lineHeight = 13.sp,
                    fontWeight = if (isSpecial) FontWeight.SemiBold else FontWeight.Medium,
                    style = CompactTextStyle,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
        if (isLargeFontCard) {
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(2.dp)
            ) {
                renderTitle()
                Text(
                    text = L10n.formatPercent(percent, decimals = 1),
                    color = color,
                    fontSize = 12.sp,
                    lineHeight = 14.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                    style = CompactTextStyle,
                    maxLines = 1,
                    softWrap = false
                )
            }
        } else {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp),
                    modifier = Modifier.weight(1f, fill = false)
                ) {
                    renderTitle()
                }
                Spacer(modifier = Modifier.width(6.dp))
                Text(
                    text = L10n.formatPercent(percent, decimals = 1),
                    color = color,
                    fontSize = 12.sp,
                    lineHeight = 13.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                    style = CompactTextStyle,
                    maxLines = 1,
                    softWrap = false
                )
            }
        }

        // Mini progress bar with quota pace cursor (strict LTR fill & pace needle)
        val hasCursor = isPaceSupported && showPaceCursor && paceInfo != null
        androidx.compose.runtime.CompositionLocalProvider(
            androidx.compose.ui.platform.LocalLayoutDirection provides LayoutDirection.Ltr
        ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .height(if (hasCursor) 7.5.dp else 4.5.dp),
            contentAlignment = Alignment.CenterStart
        ) {
            // Track base
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(4.5.dp)
                    .clip(CircleShape)
                    .background(
                        when {
                            isCarbon -> Color(0xFF6366F1).copy(alpha = if (colors.isDark) 0.18f else 0.14f)
                            isArgon -> Color(0xFFFF9F0A).copy(alpha = if (colors.isDark) 0.16f else 0.18f)
                            else -> colors.border.copy(alpha = 0.5f)
                        }
                    )
            ) {
                val fillModifier = Modifier
                    .fillMaxWidth(fraction = (percent / 100.0).toFloat().coerceIn(0f, 1f))
                    .fillMaxHeight()
                    .clip(CircleShape)
                Box(
                    modifier = when {
                        isCarbon && !isDanger -> {
                            fillModifier.background(Brush.horizontalGradient(colors = carbonAuroraColors))
                        }
                        isArgon && !isDanger -> {
                            fillModifier.background(
                                Brush.horizontalGradient(
                                    colors = listOf(Color(0xFFFF9F0A), Color(0xFFFFD60A))
                                )
                            )
                        }
                        else -> {
                            fillModifier.background(color)
                        }
                    }
                )
            }

            // Vertical Pace Cursor Needle (drawn directly on Canvas to avoid per-cell BoxWithConstraints subcomposition)
            if (hasCursor) {
                val expectedFrac = (paceInfo.expectedRemainingPercent / 100.0).toFloat().coerceIn(0f, 1f)
                val needleColor = if (paceInfo.isOverPacing) Color(0xFFFF9F0A) else Color.White.copy(alpha = 0.92f)
                androidx.compose.foundation.Canvas(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(7.5.dp)
                ) {
                    val needleW = 1.5.dp.toPx()
                    val needleH = 7.5.dp.toPx()
                    val radius = 0.75.dp.toPx()
                    val x = (size.width * expectedFrac - needleW / 2f)
                        .coerceIn(0f, (size.width - needleW).coerceAtLeast(0f))
                    drawRoundRect(
                        color = needleColor,
                        topLeft = Offset(x, 0f),
                        size = Size(needleW, needleH),
                        cornerRadius = androidx.compose.ui.geometry.CornerRadius(radius, radius)
                    )
                }
            }
        }
        }

        // Countdown & reset description
        val rawDisplayText = bucket?.resetCountdownDisplay?.takeIf { it.isNotBlank() } ?: "配额充足".loc
        val isRtlCountdown = androidx.compose.ui.platform.LocalLayoutDirection.current == LayoutDirection.Rtl
        val displayText = if (isRtlCountdown && rawDisplayText.contains("(")) {
            rawDisplayText.replace(Regex("""\((\d{2}/\d{2}\s+\d{2}:\d{2})\)"""), "(\u2066$1\u2069)")
        } else {
            rawDisplayText
        }
        com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.45f) {
            Text(
                text = displayText,
                color = if (rawDisplayText == "配额充足".loc) colors.textMuted.copy(alpha = 0.7f) else colors.textSecondary,
                fontSize = 9.5.sp,
                lineHeight = 11.5.sp,
                style = CompactTextStyle,
                maxLines = if (isLargeFontCard) 2 else 1,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}

@Composable
private fun WeeklyPaceDetailDialog(
    title: String,
    info: com.antigravity.mobile.data.model.WeeklyPaceInfo,
    bucket: CockpitQuotaBucket? = null,
    onDismiss: () -> Unit
) {
    val colors = AntigravityTheme.colors
    AlertDialog(
        onDismissRequest = onDismiss,
        title = {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(10.dp)
                        .clip(CircleShape)
                        .background(if (info.isOverPacing) Color(0xFFFF9F0A) else colors.accentGreen)
                )
                Text(
                    text = "${L10n.localizeQuotaTitle(title)} 消耗节奏分析".loc,
                    fontSize = 17.sp,
                    fontWeight = FontWeight.Bold,
                    color = colors.textPrimary
                )
            }
        },
        text = {
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                // 状态卡片
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(
                            if (info.isOverPacing) Color(0xFFFF9F0A).copy(alpha = 0.12f)
                            else colors.accentGreen.copy(alpha = 0.12f)
                        )
                        .border(
                            1.dp,
                            if (info.isOverPacing) Color(0xFFFF9F0A).copy(alpha = 0.35f)
                            else colors.accentGreen.copy(alpha = 0.35f),
                            RoundedCornerShape(10.dp)
                        )
                        .padding(12.dp)
                ) {
                    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Text(
                            text = if (info.isOverPacing) "⚠️ 消耗偏快 (超速透支)".loc else "✅ 节奏健康 (额度充裕)".loc,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.Bold,
                            color = if (info.isOverPacing) Color(0xFFFF9F0A) else colors.accentGreen
                        )
                        Text(
                            text = if (info.isOverPacing) {
                                "当前额度已消耗 ${L10n.formatPercent(info.usedPercent, decimals = 1)}，快于 ${info.windowLabel}时间匀速基准线 (${L10n.formatPercent(info.expectedUsedPercent, decimals = 1)})。若保持此速率可能在周期结束前提前耗尽。".loc
                            } else {
                                "当前额度已消耗 ${L10n.formatPercent(info.usedPercent, decimals = 1)}，低于或符合 ${info.windowLabel}时间匀速基准线 (${L10n.formatPercent(info.expectedUsedPercent, decimals = 1)})。剩余额度充足，无需担心断粮。".loc
                            },
                            fontSize = 12.sp,
                            lineHeight = 16.sp,
                            color = colors.textSecondary
                        )
                    }
                }

                // 数值对比明细表
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(colors.surfaceVariant.copy(alpha = 0.6f))
                        .padding(12.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    PaceDetailRow("当前实际剩余".loc, L10n.formatPercent(info.actualRemainingPercent, decimals = 1), colors.textPrimary)
                    PaceDetailRow("当前实际已用".loc, L10n.formatPercent(info.usedPercent, decimals = 1), colors.textPrimary)
                    HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.4f))
                    PaceDetailRow("${info.windowLabel}匀速应剩 (游标位)".loc, L10n.formatPercent(info.expectedRemainingPercent, decimals = 1), colors.textSecondary)
                    PaceDetailRow("${info.windowLabel}匀速应耗基准".loc, L10n.formatPercent(info.expectedUsedPercent, decimals = 1), colors.textSecondary)
                    HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.4f))
                    PaceDetailRow(
                        label = "节奏差值 (实际 - 理论)".loc,
                        value = (if (info.paceDeltaPercent >= 0) "+" else "-") + L10n.formatPercent(Math.abs(info.paceDeltaPercent), decimals = 1),
                        color = if (info.isOverPacing) Color(0xFFFF9F0A) else colors.accentGreen
                    )
                    PaceDetailRow("重置倒计时".loc, info.resetCountdownDisplay, colors.textSecondary)
                    if (bucket != null && (bucket.estCycleUsedTokens > 0L || bucket.estReliable)) {
                        HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.4f))
                        if (bucket.estCycleUsedTokens > 0L) {
                            PaceDetailRow(
                                label = when (L10n.currentLang) {
                                    L10n.AppLang.EN -> "Observed Cycle Used"
                                    L10n.AppLang.JA -> "今周期の観測消費量"
                                    L10n.AppLang.TR -> "Dönemde Gözlenen Kullanım"
                                    L10n.AppLang.VI -> "Đã dùng ghi nhận kỳ này"
                                    L10n.AppLang.KO -> "이번 주기 관측 사용량"
                                    L10n.AppLang.PT_BR -> "Uso Observado no Ciclo"
                                    L10n.AppLang.RU -> "Наблюдаемый расход за цикл"
                                    L10n.AppLang.ES -> "Uso observado en el ciclo"
                                    L10n.AppLang.DE -> "Beobachteter Zyklusverbrauch"
                                    L10n.AppLang.FR -> "Usage observé du cycle"
                                    L10n.AppLang.ID -> "Penggunaan siklus terpantau"
                                    L10n.AppLang.TH -> "การใช้งานที่ตรวจพบในรอบนี้"
                                    L10n.AppLang.IT -> "Consumo osservato nel ciclo"
                                    L10n.AppLang.PL -> "Zaobserwowane zużycie cyklu"
                                    L10n.AppLang.AR -> "الاستهلاك المرصود في الدورة"
                                    L10n.AppLang.UK -> "Спостережувані витрати циклу"
                                    L10n.AppLang.HE -> "שימוש שנצפה במחזור"
                                    L10n.AppLang.MS -> "Penggunaan kitaran dicerap"
                                    L10n.AppLang.ZH_HANT -> "本週期觀測已耗"
                                    L10n.AppLang.ZH -> "本周期观测已耗"
                                },
                                value = "~${formatTokensCompact(bucket.estCycleUsedTokens)}",
                                color = colors.textPrimary
                            )
                        }
                        if (bucket.estReliable && bucket.estRemainingTokens > 0L) {
                            PaceDetailRow(
                                label = when (L10n.currentLang) {
                                    L10n.AppLang.EN -> "Estimated Remaining"
                                    L10n.AppLang.JA -> "残り推定トークン"
                                    L10n.AppLang.TR -> "Tahmini Kalan"
                                    L10n.AppLang.VI -> "Ước tính còn lại"
                                    L10n.AppLang.KO -> "예상 잔여 토큰"
                                    L10n.AppLang.PT_BR -> "Restante Estimado"
                                    L10n.AppLang.RU -> "Оценка остатка"
                                    L10n.AppLang.ES -> "Restante estimado"
                                    L10n.AppLang.DE -> "Geschätzter Rest"
                                    L10n.AppLang.FR -> "Restant estimé"
                                    L10n.AppLang.ID -> "Perkiraan sisa"
                                    L10n.AppLang.TH -> "คงเหลือโดยประมาณ"
                                    L10n.AppLang.IT -> "Residuo stimato"
                                    L10n.AppLang.PL -> "Szacowany zapas"
                                    L10n.AppLang.AR -> "المتبقي التقديري"
                                    L10n.AppLang.UK -> "Орієнтовний залишок"
                                    L10n.AppLang.HE -> "יתרה משוערת"
                                    L10n.AppLang.MS -> "Anggaran baki"
                                    L10n.AppLang.ZH_HANT -> "本週期估算約剩"
                                    L10n.AppLang.ZH -> "本周期估算约剩"
                                },
                                value = "~${formatTokensCompact(bucket.estRemainingTokens)}",
                                color = colors.accentBlue
                            )
                        }
                    }
                }
            }
        },
        confirmButton = {
            TextButton(onClick = onDismiss) {
                Text("知道了".loc, fontWeight = FontWeight.SemiBold, color = colors.accentBlue)
            }
        },
        containerColor = colors.surface
    )
}

@Composable
private fun PaceDetailRow(label: String, value: String, color: Color) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(
            text = label,
            fontSize = 12.sp,
            color = AntigravityTheme.colors.textSecondary,
            modifier = Modifier.weight(1f).padding(end = 8.dp)
        )
        Text(
            text = value,
            fontSize = 12.sp,
            fontWeight = FontWeight.SemiBold,
            color = color,
            maxLines = 1,
            softWrap = false
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun AutoSwitchCollapsibleCard() {
    val colors = AntigravityTheme.colors
    val scope = rememberCoroutineScope()
    var expanded by remember { mutableStateOf(false) }
    var state by remember { mutableStateOf<AutoSwitchResponse?>(null) }
    var isSaving by remember { mutableStateOf(false) }
    var errorMsg by remember { mutableStateOf<String?>(null) }

    LaunchedEffect(Unit) {
        ApiClient.defaultInstance?.fetchAutoSwitchConfig()?.onSuccess {
            state = it
        }
    }

    fun updatePatch(patch: kotlinx.serialization.json.JsonObject) {
        scope.launch {
            isSaving = true
            errorMsg = null
            val res = ApiClient.defaultInstance?.updateAutoSwitchConfig(patch)
            res?.onSuccess { state = it }?.onFailure { errorMsg = it.message }
            isSaving = false
        }
    }

    val cfg = state?.config ?: AutoSwitchConfig()
    val statusText = when (state?.status?.state) {
        "watching" -> when (L10n.currentLang) {
            L10n.AppLang.EN -> "Watching"
            L10n.AppLang.JA -> "監視中"
            L10n.AppLang.TR -> "İzleniyor"
            L10n.AppLang.VI -> "Đang theo dõi"
            L10n.AppLang.KO -> "모니터링 중"
            L10n.AppLang.PT_BR -> "Monitorando"
            L10n.AppLang.RU -> "Наблюдение"
            L10n.AppLang.ES -> "Supervisando"
            L10n.AppLang.DE -> "Aktiv"
            L10n.AppLang.FR -> "Surveillance"
            L10n.AppLang.ID -> "Memantau"
            L10n.AppLang.TH -> "กำลังเฝ้าดู"
            L10n.AppLang.IT -> "Monitoraggio"
            L10n.AppLang.PL -> "Monitorowanie"
            L10n.AppLang.AR -> "قيد المراقبة"
            L10n.AppLang.UK -> "Моніторинг"
            L10n.AppLang.HE -> "בניטור"
            L10n.AppLang.MS -> "Memantau"
            L10n.AppLang.ZH_HANT -> "監控中"
            L10n.AppLang.ZH -> "监控中"
        }
        "pending_debounce" -> when (L10n.currentLang) {
            L10n.AppLang.EN -> "Pending"
            L10n.AppLang.JA -> "確認中"
            L10n.AppLang.TR -> "Bekliyor"
            L10n.AppLang.VI -> "Đang chờ xác nhận"
            L10n.AppLang.KO -> "확인 대기"
            L10n.AppLang.PT_BR -> "Pendente"
            L10n.AppLang.RU -> "Ожидание"
            L10n.AppLang.ES -> "Pendiente"
            L10n.AppLang.DE -> "Ausstehend"
            L10n.AppLang.FR -> "En attente"
            L10n.AppLang.ID -> "Menunggu"
            L10n.AppLang.TH -> "รอยืนยัน"
            L10n.AppLang.IT -> "In attesa"
            L10n.AppLang.PL -> "Oczekuje"
            L10n.AppLang.AR -> "قيد التحقق"
            L10n.AppLang.UK -> "Очікування"
            L10n.AppLang.HE -> "ממתין"
            L10n.AppLang.MS -> "Menunggu"
            L10n.AppLang.ZH_HANT -> "防抖確認"
            L10n.AppLang.ZH -> "防抖确认"
        }
        "cooldown" -> when (L10n.currentLang) {
            L10n.AppLang.EN -> "Cooldown"
            L10n.AppLang.JA -> "クールダウン"
            L10n.AppLang.TR -> "Bekleme Süresi"
            L10n.AppLang.VI -> "Đang hồi chiêu"
            L10n.AppLang.KO -> "대기 시간"
            L10n.AppLang.PT_BR -> "Aguardando"
            L10n.AppLang.RU -> "Пауза"
            L10n.AppLang.ES -> "En pausa"
            L10n.AppLang.DE -> "Abklingzeit"
            L10n.AppLang.FR -> "En pause"
            L10n.AppLang.ID -> "Jeda"
            L10n.AppLang.TH -> "พักรอ"
            L10n.AppLang.IT -> "In pausa"
            L10n.AppLang.PL -> "Wstrzymano"
            L10n.AppLang.AR -> "فترة تهدئة"
            L10n.AppLang.UK -> "Пауза"
            L10n.AppLang.HE -> "השהיה"
            L10n.AppLang.MS -> "Tempoh bertenang"
            L10n.AppLang.ZH_HANT -> "冷卻中"
            L10n.AppLang.ZH -> "冷却中"
        }
        "waiting_idle" -> when (L10n.currentLang) {
            L10n.AppLang.EN -> "Waiting Idle"
            L10n.AppLang.JA -> "待機中"
            L10n.AppLang.TR -> "Boşta Bekliyor"
            L10n.AppLang.VI -> "Chờ rảnh"
            L10n.AppLang.KO -> "유휴 대기"
            L10n.AppLang.PT_BR -> "Aguardando ociosidade"
            L10n.AppLang.RU -> "Ждёт простоя"
            L10n.AppLang.ES -> "Esperando inactividad"
            L10n.AppLang.DE -> "Wartet auf Leerlauf"
            L10n.AppLang.FR -> "Attente d'inactivité"
            L10n.AppLang.ID -> "Menunggu idle"
            L10n.AppLang.TH -> "รอเครื่องว่าง"
            L10n.AppLang.IT -> "Attesa inattività"
            L10n.AppLang.PL -> "Czeka na bezczynność"
            L10n.AppLang.AR -> "بانتظار الخمول"
            L10n.AppLang.UK -> "Очікує простою"
            L10n.AppLang.HE -> "ממתין לחוסר פעילות"
            L10n.AppLang.MS -> "Menunggu melahu"
            L10n.AppLang.ZH_HANT -> "等待閒置"
            L10n.AppLang.ZH -> "等待空闲"
        }
        "no_candidates" -> when (L10n.currentLang) {
            L10n.AppLang.EN -> "No Backup"
            L10n.AppLang.JA -> "候補なし"
            L10n.AppLang.TR -> "Yedek Yok"
            L10n.AppLang.VI -> "Không có tài khoản dự phòng"
            L10n.AppLang.KO -> "예비 계정 없음"
            L10n.AppLang.PT_BR -> "Sem Backup"
            L10n.AppLang.RU -> "Нет резерва"
            L10n.AppLang.ES -> "Sin respaldo"
            L10n.AppLang.DE -> "Kein Ersatz"
            L10n.AppLang.FR -> "Aucun secours"
            L10n.AppLang.ID -> "Tanpa cadangan"
            L10n.AppLang.TH -> "ไม่มีบัญชีสำรอง"
            L10n.AppLang.IT -> "Nessuna riserva"
            L10n.AppLang.PL -> "Brak zapasowego"
            L10n.AppLang.AR -> "لا يوجد بديل"
            L10n.AppLang.UK -> "Немає резервного"
            L10n.AppLang.HE -> "אין גיבוי"
            L10n.AppLang.MS -> "Tiada sandaran"
            L10n.AppLang.ZH_HANT -> "無可用備號"
            L10n.AppLang.ZH -> "无可用备号"
        }
        "switched" -> when (L10n.currentLang) {
            L10n.AppLang.EN -> "Switched"
            L10n.AppLang.JA -> "切替済"
            L10n.AppLang.TR -> "Değiştirildi"
            L10n.AppLang.VI -> "Đã chuyển"
            L10n.AppLang.KO -> "전환됨"
            L10n.AppLang.PT_BR -> "Alternado"
            L10n.AppLang.RU -> "Переключён"
            L10n.AppLang.ES -> "Cambiado"
            L10n.AppLang.DE -> "Gewechselt"
            L10n.AppLang.FR -> "Basculé"
            L10n.AppLang.ID -> "Dialihkan"
            L10n.AppLang.TH -> "สลับแล้ว"
            L10n.AppLang.IT -> "Cambiato"
            L10n.AppLang.PL -> "Przełączono"
            L10n.AppLang.AR -> "تم التبديل"
            L10n.AppLang.UK -> "Перемкнуто"
            L10n.AppLang.HE -> "הוחלף"
            L10n.AppLang.MS -> "Ditukar"
            L10n.AppLang.ZH_HANT -> "已切換"
            L10n.AppLang.ZH -> "已切换"
        }
        "error" -> when (L10n.currentLang) {
            L10n.AppLang.EN -> "Error"
            L10n.AppLang.JA -> "エラー"
            L10n.AppLang.TR -> "Hata"
            L10n.AppLang.VI -> "Lỗi"
            L10n.AppLang.KO -> "오류"
            L10n.AppLang.PT_BR -> "Erro"
            L10n.AppLang.RU -> "Ошибка"
            L10n.AppLang.ES -> "Error"
            L10n.AppLang.DE -> "Fehler"
            L10n.AppLang.FR -> "Erreur"
            L10n.AppLang.ID -> "Error"
            L10n.AppLang.TH -> "ผิดพลาด"
            L10n.AppLang.IT -> "Errore"
            L10n.AppLang.PL -> "Błąd"
            L10n.AppLang.AR -> "خطأ"
            L10n.AppLang.UK -> "Помилка"
            L10n.AppLang.HE -> "שגיאה"
            L10n.AppLang.MS -> "Ralat"
            L10n.AppLang.ZH_HANT -> "切換異常"
            L10n.AppLang.ZH -> "切换异常"
        }
        else -> when (L10n.currentLang) {
            L10n.AppLang.EN -> "Off"
            L10n.AppLang.JA -> "オフ"
            L10n.AppLang.TR -> "Kapalı"
            L10n.AppLang.VI -> "Tắt"
            L10n.AppLang.KO -> "꺼짐"
            L10n.AppLang.PT_BR -> "Desativado"
            L10n.AppLang.RU -> "Выкл."
            L10n.AppLang.ES -> "Desactivado"
            L10n.AppLang.DE -> "Aus"
            L10n.AppLang.FR -> "Désactivé"
            L10n.AppLang.ID -> "Nonaktif"
            L10n.AppLang.TH -> "ปิดอยู่"
            L10n.AppLang.IT -> "Disattivo"
            L10n.AppLang.PL -> "Wył."
            L10n.AppLang.AR -> "متوقف"
            L10n.AppLang.UK -> "Вимк."
            L10n.AppLang.HE -> "כבוי"
            L10n.AppLang.MS -> "Mati"
            L10n.AppLang.ZH_HANT -> "已關閉"
            L10n.AppLang.ZH -> "已关闭"
        }
    }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(14.dp))
            .background(colors.surface)
            .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable { expanded = !expanded }
                .padding(horizontal = 13.dp, vertical = 11.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Row(
                modifier = Modifier
                    .weight(1f)
                    .padding(end = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Text(
                    text = when (L10n.currentLang) {
                        L10n.AppLang.EN -> "Threshold Auto-Switch"
                        L10n.AppLang.JA -> "しきい値自動アカウント切替"
                        L10n.AppLang.TR -> "Eşikli Otomatik Geçiş"
                        L10n.AppLang.VI -> "Tự động chuyển theo ngưỡng"
                        L10n.AppLang.KO -> "임계값 자동 계정 전환"
                        L10n.AppLang.PT_BR -> "Troca Automática por Limite"
                        L10n.AppLang.RU -> "Автопереключение по порогу"
                        L10n.AppLang.ES -> "Cambio automático por umbral"
                        L10n.AppLang.DE -> "Auto-Wechsel bei Schwellenwert"
                        L10n.AppLang.FR -> "Bascule auto par seuil"
                        L10n.AppLang.ID -> "Pindah Otomatis Berdasarkan Ambang"
                        L10n.AppLang.TH -> "สลับบัญชีอัตโนมัติตามเกณฑ์"
                        L10n.AppLang.IT -> "Cambio automatico per soglia"
                        L10n.AppLang.PL -> "Auto-przełączanie wg progu"
                        L10n.AppLang.AR -> "التبديل التلقائي حسب الحد"
                        L10n.AppLang.UK -> "Автоперемикання за порогом"
                        L10n.AppLang.HE -> "החלפה אוטומטית לפי סף"
                        L10n.AppLang.MS -> "Tukar automatik mengikut ambang"
                        L10n.AppLang.ZH_HANT -> "閾值自動切換帳號"
                        L10n.AppLang.ZH -> "阈值自动切号"
                    },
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
                        .background(
                            if (cfg.enabled) colors.accentGreen.copy(alpha = 0.14f)
                            else colors.textMuted.copy(alpha = 0.14f)
                        )
                        .padding(horizontal = 7.dp, vertical = 2.dp)
                ) {
                    Text(
                        text = statusText,
                        fontSize = 10.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = if (cfg.enabled) colors.accentGreen else colors.textMuted,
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

        if (expanded) {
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
                    Text(
                        text = when (L10n.currentLang) {
                            L10n.AppLang.EN -> "Enable Auto-Switch"
                            L10n.AppLang.JA -> "自動切替を有効にする"
                            L10n.AppLang.TR -> "Otomatik Geçişi Etkinleştir"
                            L10n.AppLang.VI -> "Bật tự động chuyển"
                            L10n.AppLang.KO -> "자동 전환 활성화"
                            L10n.AppLang.PT_BR -> "Ativar Troca Automática"
                            L10n.AppLang.RU -> "Включить автопереключение"
                            L10n.AppLang.ES -> "Activar cambio automático"
                            L10n.AppLang.DE -> "Auto-Wechsel aktivieren"
                            L10n.AppLang.FR -> "Activer la bascule auto"
                            L10n.AppLang.ID -> "Aktifkan Pindah Otomatis"
                            L10n.AppLang.TH -> "เปิดการสลับบัญชีอัตโนมัติ"
                            L10n.AppLang.IT -> "Attiva cambio automatico"
                            L10n.AppLang.PL -> "Włącz auto-przełączanie"
                            L10n.AppLang.AR -> "تفعيل التبديل التلقائي"
                            L10n.AppLang.UK -> "Увімкнути автоперемикання"
                            L10n.AppLang.HE -> "הפעלת החלפה אוטומטית"
                            L10n.AppLang.MS -> "Dayakan penukaran automatik"
                            L10n.AppLang.ZH_HANT -> "啟用閾值自動切換"
                            L10n.AppLang.ZH -> "启用阈值自动切换"
                        },
                        fontSize = 13.sp,
                        color = colors.textPrimary,
                        modifier = Modifier
                            .weight(1f)
                            .padding(end = 8.dp)
                    )
                    Switch(
                        checked = cfg.enabled,
                        enabled = !isSaving,
                        onCheckedChange = { checked ->
                            updatePatch(buildJsonObject { put("enabled", checked) })
                        }
                    )
                }

                // Target bucket chips
                Text(
                    text = when (L10n.currentLang) {
                        L10n.AppLang.EN -> "Monitored Bucket"
                        L10n.AppLang.JA -> "監視バケット"
                        L10n.AppLang.TR -> "İzlenen Kota Havuzu"
                        L10n.AppLang.VI -> "Nhóm hạn mức theo dõi"
                        L10n.AppLang.KO -> "모니터링 할당량 풀"
                        L10n.AppLang.PT_BR -> "Cota Monitorada"
                        L10n.AppLang.RU -> "Отслеживаемая квота"
                        L10n.AppLang.ES -> "Cuota supervisada"
                        L10n.AppLang.DE -> "Überwachtes Kontingent"
                        L10n.AppLang.FR -> "Quota surveillé"
                        L10n.AppLang.ID -> "Kuota yang Dipantau"
                        L10n.AppLang.TH -> "โควตาที่ติดตาม"
                        L10n.AppLang.IT -> "Quota monitorata"
                        L10n.AppLang.PL -> "Monitorowany limit"
                        L10n.AppLang.AR -> "الحصة المراقَبة"
                        L10n.AppLang.UK -> "Відстежувана квота"
                        L10n.AppLang.HE -> "מכסה מנוטרת"
                        L10n.AppLang.MS -> "Kuota dipantau"
                        L10n.AppLang.ZH_HANT -> "監控額度維度"
                        L10n.AppLang.ZH -> "监控额度维度"
                    },
                    fontSize = 11.5.sp,
                    color = colors.textSecondary
                )
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    listOf(
                        "gemini_5h" to "Gemini · 5h",
                        "gemini_weekly" to "Gemini · Weekly",
                        "claude_5h" to "Claude · 5h",
                        "claude_weekly" to "Claude · Weekly"
                    ).forEach { (key, label) ->
                        val active = cfg.targetBucket == key
                        Box(
                            modifier = Modifier
                                .clip(RoundedCornerShape(8.dp))
                                .background(if (active) colors.accentBlue.copy(alpha = 0.15f) else colors.surfaceVariant.copy(alpha = 0.55f))
                                .border(0.8.dp, if (active) colors.accentBlue else colors.border, RoundedCornerShape(8.dp))
                                .clickable(enabled = !isSaving) {
                                    updatePatch(buildJsonObject { put("target_bucket", key) })
                                }
                                .padding(horizontal = 9.dp, vertical = 5.dp)
                        ) {
                            Text(
                                text = L10n.localizeQuotaTitle(label),
                                fontSize = 11.sp,
                                fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                                color = if (active) colors.accentBlue else colors.textSecondary
                            )
                        }
                    }
                }

                // Threshold chips
                Text(
                    text = when (L10n.currentLang) {
                        L10n.AppLang.EN -> "Switch Below Remaining (%)"
                        L10n.AppLang.JA -> "残量しきい値 (%)"
                        L10n.AppLang.TR -> "Kalan Şunun Altına Düşünce Geç (%)"
                        L10n.AppLang.VI -> "Chuyển khi còn dưới (%)"
                        L10n.AppLang.KO -> "잔여 임계값 미만 시 전환 (%)"
                        L10n.AppLang.PT_BR -> "Alternar Abaixo de (%)"
                        L10n.AppLang.RU -> "Переключать ниже (%)"
                        L10n.AppLang.ES -> "Cambiar por debajo de (%)"
                        L10n.AppLang.DE -> "Wechseln unter (%)"
                        L10n.AppLang.FR -> "Basculer sous (%)"
                        L10n.AppLang.ID -> "Pindah di bawah (%)"
                        L10n.AppLang.TH -> "สลับเมื่อต่ำกว่า (%)"
                        L10n.AppLang.IT -> "Cambia sotto (%)"
                        L10n.AppLang.PL -> "Przełącz poniżej (%)"
                        L10n.AppLang.AR -> "التبديل دون (%)"
                        L10n.AppLang.UK -> "Перемикати нижче (%)"
                        L10n.AppLang.HE -> "החלפה מתחת ל-(%)"
                        L10n.AppLang.MS -> "Tukar di bawah (%)"
                        L10n.AppLang.ZH_HANT -> "剩餘低於閾值時切換"
                        L10n.AppLang.ZH -> "剩余低于阈值时切换"
                    },
                    fontSize = 11.5.sp,
                    color = colors.textSecondary
                )
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    listOf(5, 10, 15, 20, 30).forEach { pct ->
                        val active = cfg.thresholdPercent.roundToInt() == pct
                        Box(
                            modifier = Modifier
                                .clip(RoundedCornerShape(8.dp))
                                .background(if (active) colors.accentOrange.copy(alpha = 0.16f) else colors.surfaceVariant.copy(alpha = 0.55f))
                                .border(0.8.dp, if (active) colors.accentOrange else colors.border, RoundedCornerShape(8.dp))
                                .clickable(enabled = !isSaving) {
                                    updatePatch(buildJsonObject { put("threshold_percent", pct.toDouble()) })
                                }
                                .padding(horizontal = 10.dp, vertical = 5.dp)
                        ) {
                            Text(
                                text = "≤$pct%",
                                fontSize = 11.sp,
                                fontFamily = FontFamily.Monospace,
                                fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                                color = if (active) colors.accentOrange else colors.textSecondary
                            )
                        }
                    }
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
                        Text(
                            text = when (L10n.currentLang) {
                                L10n.AppLang.EN -> "Wait Until Idle"
                                L10n.AppLang.JA -> "実行完了まで待機"
                                L10n.AppLang.TR -> "Boşta Olana Kadar Bekle"
                                L10n.AppLang.VI -> "Chờ đến khi rảnh"
                                L10n.AppLang.KO -> "유휴 상태까지 대기"
                                L10n.AppLang.PT_BR -> "Aguardar Ociosidade"
                                L10n.AppLang.RU -> "Ждать простоя"
                                L10n.AppLang.ES -> "Esperar inactividad"
                                L10n.AppLang.DE -> "Auf Leerlauf warten"
                                L10n.AppLang.FR -> "Attendre l'inactivité"
                                L10n.AppLang.ID -> "Tunggu hingga idle"
                                L10n.AppLang.TH -> "รอจนเครื่องว่าง"
                                L10n.AppLang.IT -> "Attendi inattività"
                                L10n.AppLang.PL -> "Czekaj na bezczynność"
                                L10n.AppLang.AR -> "الانتظار حتى الخمول"
                                L10n.AppLang.UK -> "Чекати простою"
                                L10n.AppLang.HE -> "המתנה לחוסר פעילות"
                                L10n.AppLang.MS -> "Tunggu sehingga melahu"
                                L10n.AppLang.ZH_HANT -> "僅在閒置時切換"
                                L10n.AppLang.ZH -> "仅在空闲时切换"
                            },
                            fontSize = 12.5.sp,
                            color = colors.textPrimary
                        )
                        Text(
                            text = when (L10n.currentLang) {
                                L10n.AppLang.EN -> "Avoid restarting IDE while a task is running"
                                L10n.AppLang.JA -> "タスク実行中の IDE 再起動を防止します"
                                L10n.AppLang.TR -> "Görev çalışırken IDE'nin yeniden başlatılmasını önler"
                                L10n.AppLang.VI -> "Tránh khởi động lại IDE khi tác vụ đang chạy"
                                L10n.AppLang.KO -> "작업 실행 중 IDE 재시작을 방지해요"
                                L10n.AppLang.PT_BR -> "Evita reiniciar o IDE enquanto uma tarefa está em execução"
                                L10n.AppLang.RU -> "Не перезапускать IDE во время выполнения задачи"
                                L10n.AppLang.ES -> "Evita reiniciar el IDE mientras hay una tarea en ejecución"
                                L10n.AppLang.DE -> "Verhindert einen IDE-Neustart während laufender Aufgaben"
                                L10n.AppLang.FR -> "Évite de redémarrer l'IDE pendant qu'une tâche est en cours"
                                L10n.AppLang.ID -> "Hindari memulai ulang IDE saat tugas sedang berjalan"
                                L10n.AppLang.TH -> "หลีกเลี่ยงการรีสตาร์ต IDE ขณะที่มีงานกำลังทำงานอยู่"
                                L10n.AppLang.IT -> "Evita di riavviare l'IDE mentre è in corso un'attività"
                                L10n.AppLang.PL -> "Unika restartu IDE podczas wykonywania zadania"
                                L10n.AppLang.AR -> "تجنّب إعادة تشغيل IDE أثناء تنفيذ أي مهمة"
                                L10n.AppLang.UK -> "Уникає перезапуску IDE під час виконання завдання"
                                L10n.AppLang.HE -> "מונע הפעלה מחדש של ה-IDE בזמן שמשימה רצה"
                                L10n.AppLang.MS -> "Elakkan mula semula IDE semasa tugasan sedang berjalan"
                                L10n.AppLang.ZH_HANT -> "避免在任務執行中重新啟動 Antigravity"
                                L10n.AppLang.ZH -> "避免在任务执行中重启 Antigravity"
                            },
                            fontSize = 11.sp,
                            color = colors.textMuted
                        )
                    }
                    Switch(
                        checked = cfg.waitUntilIdle,
                        enabled = !isSaving,
                        onCheckedChange = { checked ->
                            updatePatch(buildJsonObject { put("wait_until_idle", checked) })
                        }
                    )
                }

                state?.status?.reason?.takeIf { it.isNotBlank() }?.let { reason ->
                    Text(
                        text = reason,
                        fontSize = 11.sp,
                        color = colors.textMuted
                    )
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

@Composable
private fun IosSwitchButton(
    onClick: () -> Unit,
    isLoading: Boolean = false,
    enabled: Boolean = true,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val interactionSource = remember { MutableInteractionSource() }
    val isPressed by interactionSource.collectIsPressedAsState()
    val animatedAlpha by animateFloatAsState(
        targetValue = when {
            isLoading -> 0.85f
            !enabled -> 0.45f
            isPressed -> 0.65f
            else -> 1f
        },
        label = "iosSwitchButtonAlpha"
    )

    Box(
        modifier = modifier
            .graphicsLayer { alpha = animatedAlpha }
            .clip(CircleShape)
            .background(colors.accentBlue)
            .clickable(
                enabled = enabled && !isLoading,
                interactionSource = interactionSource,
                indication = null, // Authentic iOS touch feedback: smooth opacity fade, no Android ink ripple
                onClick = onClick
            )
            .defaultMinSize(minWidth = 42.dp, minHeight = 20.dp)
            .padding(horizontal = 10.dp, vertical = 3.5.dp),
        contentAlignment = Alignment.Center
    ) {
        if (isLoading) {
            CircularProgressIndicator(
                modifier = Modifier.size(13.dp),
                strokeWidth = 1.8.dp,
                color = Color.White
            )
        } else {
            Text(
                text = "切换".loc,
                color = Color.White,
                fontSize = 11.sp,
                lineHeight = 13.sp,
                fontWeight = FontWeight.SemiBold,
                letterSpacing = (-0.2).sp,
                style = CompactTextStyle,
                maxLines = 1,
                softWrap = false
            )
        }
    }
}

private fun maskEmail(email: String): String {
    val parts = email.split("@")
    if (parts.size != 2) return email
    val local = parts[0]
    val domain = parts[1]

    val maskedLocal = if (local.length <= 2) {
        "${local.first()}*"
    } else {
        "${local.first()}${local.drop(1).dropLast(1).map { '*' }.joinToString("")}${local.last()}"
    }

    val dotIdx = domain.lastIndexOf('.')
    if (dotIdx > 0) {
        val domainName = domain.substring(0, dotIdx)
        val domainExt = domain.substring(dotIdx)
        val maskedDomain = if (domainName.length <= 2) {
            "${domainName.first()}*"
        } else {
            "${domainName.first()}${domainName.drop(1).dropLast(1).map { '*' }.joinToString("")}${domainName.last()}"
        }
        return "$maskedLocal@$maskedDomain$domainExt"
    }
    return "$maskedLocal@$domain"
}

