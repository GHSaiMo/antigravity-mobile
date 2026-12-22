package com.antigravity.mobile.ui.theme

import android.app.Activity
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalTextToolbar
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.unit.Density
import androidx.core.view.WindowCompat
import com.antigravity.mobile.ui.components.CoordinatedTextToolbar

val LocalAppColors = staticCompositionLocalOf<AppColors> {
    error("No AppColors provided")
}

object AntigravityTheme {
    val colors: AppColors
        @Composable
        @ReadOnlyComposable
        get() = LocalAppColors.current
}

private val LightMaterialColorScheme = lightColorScheme(
    primary = LightAppleIndigo,
    onPrimary = LightSecondarySystemGroupedBackground,
    secondary = LightAppleGreen,
    error = LightAppleRed,
    background = LightSystemGroupedBackground,
    onBackground = LightLabel,
    surface = LightSecondarySystemGroupedBackground,
    onSurface = LightLabel,
    surfaceVariant = LightSecondarySystemBackground,
    onSurfaceVariant = LightSecondaryLabel,
    surfaceContainer = LightSecondarySystemGroupedBackground,
    surfaceContainerLow = LightSystemGroupedBackground,
    surfaceContainerHigh = LightSecondarySystemGroupedBackground,
    outline = LightBorder
)

private val DarkMaterialColorScheme = darkColorScheme(
    primary = DarkAppleIndigo,
    onPrimary = DarkLabel,
    secondary = DarkAppleGreen,
    error = DarkAppleRed,
    background = DarkSystemGroupedBackground,
    onBackground = DarkLabel,
    surface = DarkSecondarySystemGroupedBackground,
    onSurface = DarkLabel,
    surfaceVariant = DarkSecondarySystemBackground,
    onSurfaceVariant = DarkSecondaryLabel,
    surfaceContainer = DarkSecondarySystemBackground,
    surfaceContainerLow = DarkSecondarySystemGroupedBackground,
    surfaceContainerHigh = DarkSecondarySystemBackground,
    outline = DarkBorder
)

private val NordMaterialColorScheme = darkColorScheme(
    primary = NordFrostAccent,
    onPrimary = NordBackground,
    secondary = Color(0xFFA3BE8C),
    error = Color(0xFFBF616A),
    background = NordBackground,
    onBackground = NordForeground,
    surface = NordSurface,
    onSurface = NordForeground,
    surfaceVariant = NordSurfaceVariant,
    onSurfaceVariant = NordSecondaryForeground,
    surfaceContainer = NordSurfaceVariant,
    surfaceContainerLow = NordBackground,
    surfaceContainerHigh = NordSurface,
    outline = NordBorder
)

private fun buildMaterialScheme(appColors: AppColors): androidx.compose.material3.ColorScheme {
    return if (appColors.isDark) {
        darkColorScheme(
            primary = appColors.accentIndigo,
            onPrimary = appColors.userBubbleText,
            secondary = appColors.accentGreen,
            error = appColors.accentRed,
            background = appColors.background,
            onBackground = appColors.textPrimary,
            surface = appColors.surface,
            onSurface = appColors.textPrimary,
            surfaceVariant = appColors.surfaceVariant,
            onSurfaceVariant = appColors.textSecondary,
            surfaceContainer = appColors.surfaceVariant,
            surfaceContainerLow = appColors.background,
            surfaceContainerHigh = appColors.surface,
            outline = appColors.border
        )
    } else {
        lightColorScheme(
            primary = appColors.accentIndigo,
            onPrimary = appColors.userBubbleText,
            secondary = appColors.accentGreen,
            error = appColors.accentRed,
            background = appColors.background,
            onBackground = appColors.textPrimary,
            surface = appColors.surface,
            onSurface = appColors.textPrimary,
            surfaceVariant = appColors.surfaceVariant,
            onSurfaceVariant = appColors.textSecondary,
            surfaceContainer = appColors.surface,
            surfaceContainerLow = appColors.background,
            surfaceContainerHigh = appColors.surface,
            outline = appColors.border
        )
    }
}

@Composable
fun AntigravityTheme(
    themeMode: String = "system",
    userBubbleStyle: String = "indigo",
    content: @Composable () -> Unit
) {
    val isSystemDark = isSystemInDarkTheme()
    val isDark = when (themeMode.lowercase()) {
        "light" -> false
        "dark", "nord" -> true
        else -> isSystemDark
    }

    val resolvedBubbleStyle = UserBubbleStyle.fromId(userBubbleStyle)
    val bubblePalette = resolvedBubbleStyle.resolve(isDark)
    val baseColors = if (isDark) DarkAppColors else LightAppColors
    val appColors = if (resolvedBubbleStyle == UserBubbleStyle.INDIGO) {
        baseColors
    } else {
        baseColors.copy(
            userBubbleBg = bubblePalette.bg,
            userBubbleText = bubblePalette.fg,
            userBubbleBorder = bubblePalette.border,
            userBubbleStyle = resolvedBubbleStyle.id
        )
    }
    val materialColors = if (isDark) DarkMaterialColorScheme else LightMaterialColorScheme

    val view = LocalView.current
    if (!view.isInEditMode) {
        SideEffect {
            val window = (view.context as? Activity)?.window ?: return@SideEffect
            val insetsController = WindowCompat.getInsetsController(window, view)
            insetsController.isAppearanceLightStatusBars = !isDark
            insetsController.isAppearanceLightNavigationBars = !isDark
        }
    }

    val baseTextToolbar = LocalTextToolbar.current
    val coordinatedTextToolbar = remember(baseTextToolbar, view) {
        if (baseTextToolbar is CoordinatedTextToolbar) {
            baseTextToolbar
        } else {
            CoordinatedTextToolbar(base = baseTextToolbar, view = view)
        }
    }

    CompositionLocalProvider(
        LocalAppColors provides appColors,
        LocalTextToolbar provides coordinatedTextToolbar
    ) {
        MaterialTheme(
            colorScheme = materialColors,
            typography = Typography,
            content = content
        )
    }
}

/**
 * Caps system [Density.fontScale] for compact chrome elements (top-bar micro-badges, gesture
 * overlays, watermarks) so 170%–200% OS font scales never clip or break touch hit-testing, while
 * remaining a zero-overhead pass-through at standard font scales.
 */
@Composable
fun ProvideCappedFontScale(
    maxFontScale: Float,
    content: @Composable () -> Unit
) {
    val current = LocalDensity.current
    if (current.fontScale <= maxFontScale) {
        content()
    } else {
        CompositionLocalProvider(
            LocalDensity provides Density(
                density = current.density,
                fontScale = maxFontScale
            ),
            content = content
        )
    }
}
