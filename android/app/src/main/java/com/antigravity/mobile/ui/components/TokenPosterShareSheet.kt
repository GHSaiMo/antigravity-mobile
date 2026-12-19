package com.antigravity.mobile.ui.components

import android.graphics.Bitmap
import android.text.format.DateFormat
import androidx.annotation.DrawableRes
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.FileDownload
import androidx.compose.material.icons.filled.Share
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.rememberGraphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.PlatformTextStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.R
import com.antigravity.mobile.data.model.DisplayCurrencyFormatter
import com.antigravity.mobile.data.model.TokenHistoryResponse
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.ShareImageUtils
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.text.NumberFormat
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale
import kotlin.math.abs
import kotlin.math.min
import kotlin.math.roundToInt

private val TOKEN_POSTER_DESIGN_WIDTH = 380.dp
private val TOKEN_POSTER_DESIGN_HEIGHT = 475.dp

enum class TokenPosterStyle(
    val id: String,
    val titleKey: String,
    val taglineKey: String,
    val badgePrefix: String,
    val codeLabel: String,
    @param:DrawableRes val heroResId: Int,
    val isLightTheme: Boolean,
    val isFullBleedBottomHero: Boolean,
    val bgColor: Color,
    val brandMarkColor: Color,
    val accentColor: Color,
    val footerCodeColor: Color,
    val pillBgColor: Color,
    val pillDotColor: Color
) {
    LUNAR_LEAP(
        id = "lunar_leap",
        titleKey = "月面跃迁",
        taglineKey = "与 MGY 冲破重力极限",
        badgePrefix = "LUNAR",
        codeLabel = "MGY-01",
        heroResId = R.drawable.poster_lunar_leap,
        isLightTheme = false,
        isFullBleedBottomHero = false,
        bgColor = Color(0xFF0C1019),
        brandMarkColor = Color(0xFF00D8F5),
        accentColor = Color(0xFFF6DF18),
        footerCodeColor = Color(0xFFF6DF18),
        pillBgColor = Color(0xFF1D5CE0),
        pillDotColor = Color(0xFFF6DF18)
    ),
    LUNAR_SUNLIGHT(
        id = "lunar_sunlight",
        titleKey = "月面晴光",
        taglineKey = "与 MGY 沐浴月面晴光",
        badgePrefix = "MOONLIGHT",
        codeLabel = "MGY-02",
        heroResId = R.drawable.poster_lunar_sunlight,
        isLightTheme = true,
        isFullBleedBottomHero = true,
        bgColor = Color(0xFFF7F3E7),
        brandMarkColor = Color(0xFF141926),
        accentColor = Color(0xFFE05A1E),
        footerCodeColor = Color(0xFFDC2626),
        pillBgColor = Color(0xFF141926),
        pillDotColor = Color(0xFF22D3EE)
    ),
    EARTHRISE(
        id = "earthrise",
        titleKey = "仰望地球",
        taglineKey = "与 MGY 并肩仰望地球",
        badgePrefix = "EARTHRISE",
        codeLabel = "MGY-03",
        heroResId = R.drawable.poster_lunar_earthrise,
        isLightTheme = false,
        isFullBleedBottomHero = false,
        bgColor = Color(0xFF0C131F),
        brandMarkColor = Color(0xFF38BDF8),
        accentColor = Color(0xFF38BDF8),
        footerCodeColor = Color(0xFF38BDF8),
        pillBgColor = Color(0xFF1D5CE0),
        pillDotColor = Color(0xFFF6DF18)
    );

    val primaryInk: Color
        get() = if (isLightTheme) Color(0xFF141926) else Color.White

    val mutedInk: Color
        get() = if (isLightTheme) Color(0xFF141926).copy(alpha = 0.62f) else Color(0xFFABB9CE)

    val subtleInk: Color
        get() = if (isLightTheme) Color(0xFF141926).copy(alpha = 0.55f) else Color(0xFF8B9BB2)

    val dividerColor: Color
        get() = if (isLightTheme) Color(0xFF141926).copy(alpha = 0.11f) else Color.White.copy(alpha = 0.11f)

    val badgeTextColor: Color
        get() = if (isLightTheme) Color(0xFF141926).copy(alpha = 0.75f) else accentColor

    val badgeBorderColor: Color
        get() = if (isLightTheme) Color(0xFF141926).copy(alpha = 0.16f) else accentColor.copy(alpha = 0.28f)

    val badgeFillColor: Color
        get() = if (isLightTheme) Color(0xFF141926).copy(alpha = 0.04f) else accentColor.copy(alpha = 0.09f)
}

internal data class TokenPosterSnapshot(
    val heroNumber: String,
    val heroUnit: String,
    val activeDaysText: String,
    val peakDateText: String,
    val apiCostText: String,
    val topModelName: String,
    val desktopPct: Int,
    val cliPct: Int,
    val dateRangeText: String,
    val badgeYear: String
) {
    companion object {
        private val TRAILING_PARENS_REGEX = Regex("\\s*\\([^)]*\\)\\s*$")

        fun from(history: TokenHistoryResponse, displayCurrency: String): TokenPosterSnapshot {
            val s = history.summary
            val lang = L10n.currentLang
            val (num, unit) = formatHeroTokens(s.totalTokens, lang)

            val days = s.activeDays.coerceAtLeast(0)
            val activeDaysText = sanitizeWesternDigits(
                if (days == 1) "1 天".loc else "%d 天".loc(days)
            )

            val nonZeroDays = history.dailyMatrix.filter { it.total > 0L }
            val peakRecord = nonZeroDays.maxWithOrNull(
                compareBy<com.antigravity.mobile.data.model.DailyTokenRecord> { it.total }
                    .thenBy { it.date }
            ) ?: history.dailyMatrix.lastOrNull()
            val peakDateText = formatPeakDate(peakRecord?.date, lang)

            val costDisplay = DisplayCurrencyFormatter.summaryDisplay(
                history = history,
                preference = displayCurrency,
                lang = lang
            )
            val apiCostText = compactPosterCurrency(costDisplay.primaryText, costDisplay.primaryNum)

            val rawTopModel = history.resolvedModelSummary().firstOrNull()?.model.orEmpty()
            val topModelName = cleanModelTitle(rawTopModel)

            val totalSrc = (s.desktopTokens + s.cliTokens).coerceAtLeast(1L)
            val desktopPct = if (s.desktopTokens + s.cliTokens > 0L) {
                ((s.desktopTokens.toDouble() * 100.0) / totalSrc.toDouble()).roundToInt().coerceIn(0, 100)
            } else {
                100
            }
            val cliPct = if (s.cliTokens > 0L) (100 - desktopPct).coerceAtLeast(0) else 0

            val sortedDates = (if (nonZeroDays.isNotEmpty()) nonZeroDays else history.dailyMatrix)
                .map { it.date }
                .filter { it.length >= 10 }
                .sorted()
            val todayStr = SimpleDateFormat("yyyy-MM-dd", Locale.US).format(Date())
            val startRaw = sortedDates.firstOrNull() ?: todayStr
            val endRaw = sortedDates.lastOrNull() ?: todayStr
            val startDot = startRaw.take(10).replace('-', '.')
            val endDot = endRaw.take(10).replace('-', '.')
            val dateRangeText = if (startDot == endDot) endDot else "$startDot – $endDot"
            val badgeYear = endRaw.take(4).takeIf { it.length == 4 } ?: todayStr.take(4)

            return TokenPosterSnapshot(
                heroNumber = num,
                heroUnit = unit,
                activeDaysText = activeDaysText,
                peakDateText = peakDateText,
                apiCostText = apiCostText,
                topModelName = topModelName,
                desktopPct = desktopPct,
                cliPct = cliPct,
                dateRangeText = dateRangeText,
                badgeYear = badgeYear
            )
        }

        private fun formatHeroTokens(total: Long, lang: L10n.AppLang): Pair<String, String> {
            val v = total.coerceAtLeast(0L)
            val d = v.toDouble()
            return when (lang) {
                L10n.AppLang.ZH -> when {
                    v >= 100_000_000L -> String.format(Locale.US, "%.2f", d / 100_000_000.0) to "亿 tokens"
                    v >= 10_000L -> String.format(Locale.US, "%.1f", d / 10_000.0) to "万 tokens"
                    else -> formatGroupedInt(v) to "tokens"
                }
                L10n.AppLang.ZH_HANT -> when {
                    v >= 100_000_000L -> String.format(Locale.US, "%.2f", d / 100_000_000.0) to "億 tokens"
                    v >= 10_000L -> String.format(Locale.US, "%.1f", d / 10_000.0) to "萬 tokens"
                    else -> formatGroupedInt(v) to "tokens"
                }
                L10n.AppLang.JA -> when {
                    v >= 100_000_000L -> String.format(Locale.US, "%.2f", d / 100_000_000.0) to "億 tokens"
                    v >= 10_000L -> String.format(Locale.US, "%.1f", d / 10_000.0) to "万 tokens"
                    else -> formatGroupedInt(v) to "tokens"
                }
                L10n.AppLang.KO -> when {
                    v >= 100_000_000L -> String.format(Locale.US, "%.2f", d / 100_000_000.0) to "억 tokens"
                    v >= 10_000L -> String.format(Locale.US, "%.1f", d / 10_000.0) to "만 tokens"
                    else -> formatGroupedInt(v) to "tokens"
                }
                else -> when {
                    v >= 1_000_000_000L -> String.format(Locale.US, "%.2fB", d / 1_000_000_000.0) to "tokens"
                    v >= 100_000_000L -> String.format(Locale.US, "%.1fM", d / 1_000_000.0) to "tokens"
                    v >= 1_000_000L -> String.format(Locale.US, "%.2fM", d / 1_000_000.0) to "tokens"
                    v >= 1_000L -> String.format(Locale.US, "%.1fK", d / 1_000.0) to "tokens"
                    else -> formatGroupedInt(v) to "tokens"
                }
            }
        }

        private fun formatGroupedInt(v: Long): String =
            NumberFormat.getIntegerInstance(Locale.US).format(v)

        private fun formatPeakDate(rawDate: String?, lang: L10n.AppLang): String {
            if (rawDate.isNullOrBlank()) return "—"
            val parsed = runCatching {
                SimpleDateFormat("yyyy-MM-dd", Locale.US).parse(rawDate.take(10))
            }.getOrNull() ?: return "—"
            val cal = Calendar.getInstance().apply { time = parsed }
            val month = cal.get(Calendar.MONTH) + 1
            val day = cal.get(Calendar.DAY_OF_MONTH)
            return when (lang) {
                L10n.AppLang.ZH, L10n.AppLang.ZH_HANT, L10n.AppLang.JA -> "${month}月${day}日"
                L10n.AppLang.KO -> "${month}월 ${day}일"
                else -> {
                    val locale = localeForDate(lang)
                    val pattern = runCatching {
                        DateFormat.getBestDateTimePattern(locale, "MMMd")
                    }.getOrNull() ?: "MMM d"
                    val formatted = runCatching {
                        SimpleDateFormat(pattern, locale).format(parsed)
                    }.getOrElse {
                        SimpleDateFormat("MMM d", Locale.US).format(parsed)
                    }
                    sanitizeWesternDigits(formatted)
                }
            }
        }

        private fun localeForDate(lang: L10n.AppLang): Locale = when (lang) {
            L10n.AppLang.TR -> Locale.forLanguageTag("tr-TR")
            L10n.AppLang.VI -> Locale.forLanguageTag("vi-VN")
            L10n.AppLang.TH -> Locale.forLanguageTag("th-TH")
            L10n.AppLang.EN -> Locale.US
            else -> L10n.numberLocale(lang)
        }

        private fun compactPosterCurrency(primaryText: String, numeric: Double): String {
            if (abs(numeric) < 100.0) return primaryText
            val dotIdx = primaryText.lastIndexOf('.')
            if (dotIdx > 0) {
                val frac = primaryText.substring(dotIdx + 1)
                if (frac.length <= 2 && frac.all { it.isDigit() }) {
                    return primaryText.substring(0, dotIdx)
                }
            }
            return primaryText
        }

        private fun cleanModelTitle(raw: String): String {
            val trimmed = raw.trim()
            if (trimmed.isEmpty()) return "Gemini 4 Neon"
            val stripped = TRAILING_PARENS_REGEX.replace(trimmed, "").trim()
            return stripped.ifEmpty { trimmed }
        }

        private fun sanitizeWesternDigits(raw: String): String {
            val sb = StringBuilder(raw.length)
            for (ch in raw) {
                when (ch) {
                    in '\u0660'..'\u0669' -> sb.append(('0'.code + (ch.code - 0x0660)).toChar())
                    in '\u06F0'..'\u06F9' -> sb.append(('0'.code + (ch.code - 0x06F0)).toChar())
                    else -> sb.append(ch)
                }
            }
            return sb.toString()
        }
    }
}

@Composable
internal fun TokenPosterCard(
    snapshot: TokenPosterSnapshot,
    style: TokenPosterStyle,
    modifier: Modifier = Modifier
) {
    val noPad = TextStyle(platformStyle = PlatformTextStyle(includeFontPadding = false))
    val contentLayoutDir = if (L10n.isRtl) LayoutDirection.Rtl else LayoutDirection.Ltr

    CompositionLocalProvider(LocalLayoutDirection provides contentLayoutDir) {
        Box(
            modifier = modifier
                .size(width = TOKEN_POSTER_DESIGN_WIDTH, height = TOKEN_POSTER_DESIGN_HEIGHT)
                .background(style.bgColor)
        ) {
            // Full-bleed bottom lunar horizon illustration for Style 02 (月面晴光)
            if (style.isFullBleedBottomHero) {
                Image(
                    painter = painterResource(id = style.heroResId),
                    contentDescription = null,
                    contentScale = ContentScale.FillWidth,
                    modifier = Modifier
                        .align(Alignment.BottomCenter)
                        .fillMaxWidth()
                )
            }

            Column(
                modifier = Modifier.fillMaxSize(),
                horizontalAlignment = Alignment.CenterHorizontally
            ) {
                // Header Row (always LTR for brand mark + technical year badge)
                CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(start = 22.dp, end = 22.dp, top = 20.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Icon(
                            painter = painterResource(id = R.drawable.ic_poster_mgy_mark),
                            contentDescription = null,
                            tint = style.brandMarkColor,
                            modifier = Modifier.size(width = 21.dp, height = 14.dp)
                        )
                        Spacer(Modifier.width(6.dp))
                        Row(verticalAlignment = Alignment.Bottom) {
                            Text(
                                text = "Multigravity",
                                color = style.primaryInk,
                                fontSize = 16.5.sp,
                                fontWeight = FontWeight.ExtraBold,
                                letterSpacing = (-0.3).sp,
                                fontFamily = FontFamily.Default,
                                style = noPad,
                                maxLines = 1
                            )
                            Text(
                                text = ".",
                                color = style.accentColor,
                                fontSize = 18.sp,
                                fontWeight = FontWeight.Black,
                                fontFamily = FontFamily.Default,
                                style = noPad,
                                maxLines = 1
                            )
                        }
                        Spacer(Modifier.weight(1f))
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp),
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(style.badgeFillColor)
                                .border(1.dp, style.badgeBorderColor, CircleShape)
                                .padding(horizontal = 10.dp, vertical = 4.dp)
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(4.5.dp)
                                    .clip(CircleShape)
                                    .background(style.accentColor)
                            )
                            Text(
                                text = "${style.badgePrefix} · ${snapshot.badgeYear}",
                                color = style.badgeTextColor,
                                fontSize = 9.5.sp,
                                fontWeight = FontWeight.Bold,
                                letterSpacing = 0.8.sp,
                                fontFamily = FontFamily.Monospace,
                                style = noPad,
                                maxLines = 1
                            )
                        }
                    }
                }

                // Tagline
                Text(
                    text = style.taglineKey.loc,
                    color = style.mutedInk,
                    fontSize = 13.5.sp,
                    fontWeight = FontWeight.Medium,
                    letterSpacing = 0.3.sp,
                    fontFamily = FontFamily.Default,
                    style = noPad,
                    textAlign = TextAlign.Center,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier
                        .padding(top = 12.dp, start = 22.dp, end = 22.dp)
                )

                // Hero Token Number (always LTR so number + unit stay crisp)
                CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                    Row(
                        verticalAlignment = Alignment.Bottom,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        modifier = Modifier.padding(top = 4.dp, start = 22.dp, end = 22.dp)
                    ) {
                        val heroFontSize = when {
                            snapshot.heroNumber.length >= 8 -> 36.sp
                            snapshot.heroNumber.length >= 7 -> 40.sp
                            else -> 46.sp
                        }
                        Text(
                            text = snapshot.heroNumber,
                            color = style.primaryInk,
                            fontSize = heroFontSize,
                            fontWeight = FontWeight.Black,
                            letterSpacing = (-1.4).sp,
                            fontFamily = FontFamily.Default,
                            style = noPad,
                            maxLines = 1,
                            modifier = Modifier.alignByBaseline()
                        )
                        Text(
                            text = snapshot.heroUnit,
                            color = style.accentColor,
                            fontSize = 16.sp,
                            fontWeight = FontWeight.Bold,
                            fontFamily = FontFamily.Default,
                            style = noPad,
                            maxLines = 1,
                            modifier = Modifier.alignByBaseline()
                        )
                    }
                }

                // Hairline Divider
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(start = 22.dp, end = 22.dp, top = 11.dp)
                        .height(1.dp)
                        .background(style.dividerColor)
                )

                // 3-Column Metrics Row
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(start = 16.dp, end = 16.dp, top = 10.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    PosterStatCell(
                        value = snapshot.activeDaysText,
                        label = "活跃天数".loc,
                        style = style,
                        noPad = noPad,
                        modifier = Modifier.weight(1f)
                    )
                    Box(
                        modifier = Modifier
                            .width(1.dp)
                            .height(24.dp)
                            .background(style.dividerColor)
                    )
                    PosterStatCell(
                        value = snapshot.peakDateText,
                        label = "用量峰值".loc,
                        style = style,
                        noPad = noPad,
                        modifier = Modifier.weight(1f)
                    )
                    Box(
                        modifier = Modifier
                            .width(1.dp)
                            .height(24.dp)
                            .background(style.dividerColor)
                    )
                    PosterStatCell(
                        value = snapshot.apiCostText,
                        label = "API 折算".loc,
                        style = style,
                        noPad = noPad,
                        modifier = Modifier.weight(1f)
                    )
                }

                // Model Pill (Middle Dot `·`)
                CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(7.dp),
                        modifier = Modifier
                            .padding(top = 11.dp, start = 20.dp, end = 20.dp)
                            .shadow(
                                elevation = if (style.isLightTheme) 5.dp else 8.dp,
                                shape = CircleShape,
                                ambientColor = if (style.isLightTheme) Color.Black else style.pillBgColor,
                                spotColor = if (style.isLightTheme) Color.Black else style.pillBgColor
                            )
                            .clip(CircleShape)
                            .background(style.pillBgColor)
                            .padding(horizontal = 14.dp, vertical = 6.dp)
                    ) {
                        Box(
                            modifier = Modifier
                                .size(5.5.dp)
                                .clip(CircleShape)
                                .background(style.pillDotColor)
                        )
                        Text(
                            text = "${snapshot.topModelName} · Antigravity",
                            color = Color.White,
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            fontFamily = FontFamily.Default,
                            style = noPad,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }

                // Centered Hero Illustration for Style 01 & Style 03
                if (!style.isFullBleedBottomHero) {
                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .fillMaxWidth()
                            .padding(horizontal = 24.dp, vertical = 4.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        Image(
                            painter = painterResource(id = style.heroResId),
                            contentDescription = null,
                            contentScale = ContentScale.Fit,
                            modifier = Modifier.sizeIn(maxWidth = 270.dp, maxHeight = 204.dp)
                        )
                    }
                } else {
                    Spacer(Modifier.weight(1f))
                }

                // Footer Metadata Row (always LTR)
                CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(start = 22.dp, end = 22.dp, bottom = 14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Text(
                            text = "IDE ${snapshot.desktopPct}% · CLI ${snapshot.cliPct}%  /  ${snapshot.dateRangeText}  /  multigravity.app",
                            color = style.subtleInk,
                            fontSize = 8.5.sp,
                            fontWeight = FontWeight.Medium,
                            fontFamily = FontFamily.Monospace,
                            style = noPad,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )
                        Text(
                            text = style.codeLabel,
                            color = style.footerCodeColor,
                            fontSize = 9.5.sp,
                            fontWeight = FontWeight.ExtraBold,
                            fontFamily = FontFamily.Monospace,
                            style = noPad,
                            maxLines = 1
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun PosterStatCell(
    value: String,
    label: String,
    style: TokenPosterStyle,
    noPad: TextStyle,
    modifier: Modifier = Modifier
) {
    val valFontSize = when {
        value.length >= 11 -> 13.5.sp
        value.length >= 9 -> 15.sp
        else -> 16.5.sp
    }
    Column(
        modifier = modifier.padding(horizontal = 4.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(3.dp)
    ) {
        Text(
            text = value,
            color = style.primaryInk,
            fontSize = valFontSize,
            fontWeight = FontWeight.Bold,
            fontFamily = FontFamily.Default,
            style = noPad,
            textAlign = TextAlign.Center,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )
        Text(
            text = label,
            color = style.mutedInk,
            fontSize = 10.sp,
            fontWeight = FontWeight.Medium,
            fontFamily = FontFamily.Default,
            style = noPad,
            textAlign = TextAlign.Center,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
fun TokenPosterShareSheet(
    tokenHistory: TokenHistoryResponse,
    onDismiss: () -> Unit
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val colors = AntigravityTheme.colors
    val prefs = remember(context) { PreferencesManager.shared(context) }
    val styles = remember { TokenPosterStyle.entries }
    val pagerState = rememberPagerState(initialPage = 0, pageCount = { styles.size })
    val selectedStyle = styles[pagerState.currentPage.coerceIn(0, styles.lastIndex)]
    val snapshot = remember(tokenHistory, prefs.displayCurrency, L10n.currentLang) {
        TokenPosterSnapshot.from(tokenHistory, prefs.displayCurrency)
    }

    var busy by remember { mutableStateOf(false) }
    var captureStyle by remember { mutableStateOf<TokenPosterStyle?>(null) }
    val exportLayer = rememberGraphicsLayer()

    suspend fun captureSelectedPoster(style: TokenPosterStyle): Bitmap? {
        captureStyle = style
        return try {
            withFrameNanos {}
            withFrameNanos {}
            var attempts = 0
            while ((exportLayer.size.width <= 0 || exportLayer.size.height <= 0) && attempts < 20) {
                withFrameNanos {}
                attempts++
            }
            if (exportLayer.size.width <= 0 || exportLayer.size.height <= 0) {
                delay(100)
            }
            if (exportLayer.size.width <= 0 || exportLayer.size.height <= 0) {
                null
            } else {
                exportLayer.toImageBitmap().asAndroidBitmap()
            }
        } catch (t: Throwable) {
            android.util.Log.e("TokenPosterShareSheet", "capture poster bitmap failed", t)
            null
        } finally {
            captureStyle = null
        }
    }

    ModalBottomSheet(
        onDismissRequest = {
            onDismiss()
            com.antigravity.mobile.data.service.AppReviewManager.flushPendingPromptIfReady()
        },
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        sheetMaxWidth = Dp.Unspecified,
        containerColor = colors.background,
        shape = RoundedCornerShape(topStart = 20.dp, topEnd = 20.dp)
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .fillMaxHeight(0.92f)
                .navigationBarsPadding()
        ) {
            Column(modifier = Modifier.fillMaxSize()) {
                // Header: Save (top-left), Centered Title ("分享 Token 海报"), Share (top-right)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 8.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    IconButton(
                        onClick = {
                            scope.launch {
                                busy = true
                                val bmp = captureSelectedPoster(selectedStyle)
                                ShareImageUtils.saveBitmapToGallery(context, bmp)
                                if (bmp != null) {
                                    com.antigravity.mobile.data.service.AppReviewManager.recordHighValueDelight(
                                        com.antigravity.mobile.data.service.ReviewHighValueMoment.SHARE_CARD_EXPORTED,
                                        deferUntilDismiss = true
                                    )
                                }
                                busy = false
                            }
                        },
                        enabled = !busy
                    ) {
                        if (busy) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(18.dp),
                                strokeWidth = 2.dp,
                                color = colors.accentBlue
                            )
                        } else {
                            Icon(
                                imageVector = Icons.Default.FileDownload,
                                contentDescription = "保存到相册".loc,
                                tint = colors.accentBlue
                            )
                        }
                    }

                    Text(
                        text = "分享 Token 海报".loc,
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textPrimary,
                        modifier = Modifier.weight(1f),
                        textAlign = TextAlign.Center,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )

                    IconButton(
                        onClick = {
                            scope.launch {
                                busy = true
                                val bmp = captureSelectedPoster(selectedStyle)
                                ShareImageUtils.shareBitmap(context, bmp)
                                if (bmp != null) {
                                    com.antigravity.mobile.data.service.AppReviewManager.recordHighValueDelight(
                                        com.antigravity.mobile.data.service.ReviewHighValueMoment.SHARE_CARD_EXPORTED,
                                        deferUntilDismiss = true
                                    )
                                }
                                busy = false
                            }
                        },
                        enabled = !busy
                    ) {
                        Icon(
                            imageVector = Icons.Default.Share,
                            contentDescription = "分享".loc,
                            tint = colors.accentBlue
                        )
                    }
                }

                // Swipeable 3-Style 4:5 Poster Pager
                BoxWithConstraints(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                        .padding(vertical = 8.dp),
                    contentAlignment = Alignment.Center
                ) {
                    val availW = (maxWidth - 32.dp).coerceAtLeast(220.dp)
                    val availH = (maxHeight - 16.dp).coerceAtLeast(275.dp)
                    val scale = min(
                        availW.value / TOKEN_POSTER_DESIGN_WIDTH.value,
                        min(availH.value / TOKEN_POSTER_DESIGN_HEIGHT.value, 1.08f)
                    )
                    val renderedW = TOKEN_POSTER_DESIGN_WIDTH * scale
                    val renderedH = TOKEN_POSTER_DESIGN_HEIGHT * scale

                    HorizontalPager(
                        state = pagerState,
                        modifier = Modifier.fillMaxSize()
                    ) { page ->
                        val style = styles[page]
                        Box(
                            modifier = Modifier.fillMaxSize(),
                            contentAlignment = Alignment.Center
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(width = renderedW, height = renderedH)
                                    .shadow(
                                        elevation = 16.dp,
                                        shape = RoundedCornerShape(20.dp),
                                        ambientColor = Color.Black.copy(alpha = 0.45f),
                                        spotColor = Color.Black.copy(alpha = 0.45f)
                                    )
                                    .clip(RoundedCornerShape(20.dp))
                                    .border(
                                        width = 0.75.dp,
                                        color = if (style.isLightTheme) Color.Black.copy(alpha = 0.08f) else Color.White.copy(alpha = 0.10f),
                                        shape = RoundedCornerShape(20.dp)
                                    ),
                                contentAlignment = Alignment.Center
                            ) {
                                Box(
                                    modifier = Modifier.graphicsLayer {
                                        scaleX = scale
                                        scaleY = scale
                                    }
                                ) {
                                    TokenPosterCard(snapshot = snapshot, style = style)
                                }
                            }
                        }
                    }
                }

                // Bottom Floating 3-Style Switcher Pill (synced with HorizontalPager)
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 12.dp),
                    contentAlignment = Alignment.Center
                ) {
                    Surface(
                        shape = CircleShape,
                        color = colors.surface,
                        tonalElevation = 3.dp,
                        shadowElevation = 6.dp,
                        modifier = Modifier.border(
                            width = 0.75.dp,
                            color = colors.border,
                            shape = CircleShape
                        )
                    ) {
                        Row(
                            modifier = Modifier.padding(4.dp),
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            styles.forEachIndexed { idx, style ->
                                val isSelected = pagerState.currentPage == idx
                                Row(
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .background(
                                            if (isSelected) colors.textPrimary.copy(alpha = 0.11f)
                                            else Color.Transparent
                                        )
                                        .clickable {
                                            scope.launch { pagerState.animateScrollToPage(idx) }
                                        }
                                        .padding(horizontal = 12.dp, vertical = 8.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(7.dp)
                                            .clip(CircleShape)
                                            .background(style.accentColor)
                                    )
                                    Text(
                                        text = style.titleKey.loc,
                                        color = if (isSelected) colors.textPrimary else colors.textSecondary,
                                        fontSize = 13.sp,
                                        fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
                        }
                    }
                }
            }

            // On-demand unscaled offscreen 4:5 poster capture container (zero rounded clip, crisp native DPI)
            captureStyle?.let { targetStyle ->
                Box(
                    modifier = Modifier
                        .layout { measurable, _ ->
                            val wPx = TOKEN_POSTER_DESIGN_WIDTH.toPx().roundToInt()
                            val hPx = TOKEN_POSTER_DESIGN_HEIGHT.toPx().roundToInt()
                            val placeable = measurable.measure(Constraints.fixed(wPx, hPx))
                            layout(0, 0) {
                                placeable.place(-10000, -10000)
                            }
                        }
                        .drawWithContent {
                            exportLayer.record {
                                this@drawWithContent.drawContent()
                            }
                        }
                ) {
                    TokenPosterCard(snapshot = snapshot, style = targetStyle)
                }
            }
        }
    }
}
