package com.antigravity.mobile.data.model

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import java.text.SimpleDateFormat
import java.time.Instant
import java.time.LocalDateTime
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import java.util.*

@Serializable
data class CockpitQuotaBucket(
    @SerialName("remaining_fraction") val remainingFraction: Double = 0.0,
    @SerialName("remaining_percent") val remainingPercent: Double = 0.0,
    @SerialName("reset_time") val resetTime: String? = null,
    @SerialName("reset_friendly") val resetFriendly: String? = null,
    @SerialName("est_cycle_used_tokens") val estCycleUsedTokens: Long = 0L,
    @SerialName("est_remaining_tokens") val estRemainingTokens: Long = 0L,
    @SerialName("est_total_tokens") val estTotalTokens: Long = 0L,
    @SerialName("est_reliable") val estReliable: Boolean = false,
    @SerialName("is_placeholder") val isPlaceholder: Boolean? = null
) {
    val isSyntheticPlaceholder: Boolean
        get() = isPlaceholder == true

    val resetEpochMs: Long?
        get() = parseResetInstantUtc(resetTime)?.toEpochMilli()

    val formattedResetClockTime: String?
        get() {
            val instant = parseResetInstantUtc(resetTime) ?: return null
            return try {
                val formatted = instant.atZone(ZoneId.systemDefault()).format(RESET_CLOCK_FMT)
                "($formatted)"
            } catch (_: Exception) {
                null
            }
        }

    val resetCountdownDisplay: String?
        get() {
            val friendly = resetFriendly?.takeIf { it.isNotBlank() } ?: return null
            val localizedFriendly = L10n.localizeResetFriendly(friendly)
            if (
                friendly == "已就绪" || friendly == "就绪" || friendly == "已就緒" || friendly == "就緒" || friendly == "未知" ||
                friendly.equals("ready", ignoreCase = true) || friendly.equals("unknown", ignoreCase = true) ||
                localizedFriendly == "已就绪".loc || localizedFriendly == "未知".loc
            ) return localizedFriendly
            val clock = formattedResetClockTime
            return if (clock != null) "$localizedFriendly $clock" else localizedFriendly
        }

    /**
     * Compact countdown for space-constrained single-line bars (e.g. top `QuotaStatusBar`):
     * localizes status keywords (`已就绪` / `未知` / `配额充足`) while keeping numeric durations in
     * universal compact `d / h / m` notation (`1h 36m`, `42m`, `<1m`) so the progress bar stays wide.
     */
    val compactResetCountdownDisplay: String?
        get() {
            val trimmed = resetFriendly?.trim()?.takeIf { it.isNotEmpty() } ?: return null
            val readyLoc = "已就绪".loc
            val unknownLoc = "未知".loc
            val sufficientLoc = "配额充足".loc
            if (
                trimmed == "已就绪" || trimmed == "就绪" || trimmed == "已就緒" || trimmed == "就緒" ||
                trimmed.equals("ready", ignoreCase = true) || trimmed == readyLoc
            ) return readyLoc
            if (trimmed == "未知" || trimmed.equals("unknown", ignoreCase = true) || trimmed == unknownLoc) {
                return unknownLoc
            }
            if (trimmed == "配额充足" || trimmed == "配額充足" || trimmed == sufficientLoc) {
                return sufficientLoc
            }
            val clock = formattedResetClockTime
            return if (clock != null) "$trimmed $clock" else trimmed
        }

    fun calculateWeeklyPace(totalWindowHours: Double = 168.0): WeeklyPaceInfo? {
        return calculatePace(totalWindowHours)
    }

    fun calculatePaceForTitle(title: String, tier: String? = null): WeeklyPaceInfo? {
        val hours = when {
            title.contains("carbon", ignoreCase = true) -> 168.0
            title.contains("argon", ignoreCase = true) -> {
                val isUltra = tier?.trim()?.contains("ULTRA", ignoreCase = true) == true
                if (isUltra) 5.0 else 168.0
            }
            title.contains("5h", ignoreCase = true) -> 5.0
            title.contains("Weekly", ignoreCase = true) -> 168.0
            else -> 168.0
        }
        return calculatePace(hours)
    }

    fun calculatePace(totalWindowHours: Double): WeeklyPaceInfo? {
        val instant = parseResetInstantUtc(resetTime) ?: return null
        return try {
            val remainingMillis = instant.toEpochMilli() - System.currentTimeMillis()
            if (remainingMillis <= 0) return null
            val totalMillis = totalWindowHours * 3600.0 * 1000.0
            val expectedRemaining = ((remainingMillis / totalMillis) * 100.0).coerceIn(0.0, 100.0)
            val actualRemaining = remainingPercent.coerceIn(0.0, 100.0)
            val used = (100.0 - actualRemaining).coerceIn(0.0, 100.0)
            val expectedUsed = (100.0 - expectedRemaining).coerceIn(0.0, 100.0)
            val delta = actualRemaining - expectedRemaining
            val isOver = delta < -1.0 // 实际剩余比理论应剩少 1% 以上判定为超速

            val deltaAbsStr = L10n.formatPercent(Math.abs(delta), decimals = 1)
            val status = if (isOver) {
                "消耗偏快 (-%s)".loc(deltaAbsStr)
            } else if (Math.abs(delta) <= 1.0) {
                "匀速正常 (±%s)".loc(deltaAbsStr)
            } else {
                "节奏充裕 (+%s)".loc(deltaAbsStr)
            }

            WeeklyPaceInfo(
                actualRemainingPercent = actualRemaining,
                expectedRemainingPercent = expectedRemaining,
                usedPercent = used,
                expectedUsedPercent = expectedUsed,
                paceDeltaPercent = delta,
                isOverPacing = isOver,
                statusText = status,
                windowHours = totalWindowHours,
                resetCountdownDisplay = resetCountdownDisplay ?: "计算中".loc
            )
        } catch (_: Exception) {
            null
        }
    }

    companion object {
        private val RESET_CLOCK_FMT: DateTimeFormatter = DateTimeFormatter.ofPattern("MM/dd HH:mm", Locale.US)
        private val RESET_UTC_LOCAL_FMT: DateTimeFormatter = DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ss", Locale.US)

        private fun parseResetInstantUtc(raw: String?): Instant? {
            val rt = raw?.trim()?.takeIf { it.isNotEmpty() } ?: return null
            return try {
                val clean = rt.substringBefore('.').trimEnd('Z', 'z')
                LocalDateTime.parse(clean, RESET_UTC_LOCAL_FMT).toInstant(ZoneOffset.UTC)
            } catch (_: Exception) {
                runCatching { OffsetDateTime.parse(rt).toInstant() }.getOrNull()
                    ?: runCatching { Instant.parse(rt) }.getOrNull()
            }
        }
    }
}

@Serializable
data class WeeklyPaceInfo(
    val actualRemainingPercent: Double,
    val expectedRemainingPercent: Double,
    val usedPercent: Double,
    val expectedUsedPercent: Double,
    val paceDeltaPercent: Double,
    val isOverPacing: Boolean,
    val statusText: String,
    val windowHours: Double = 168.0,
    val resetCountdownDisplay: String
) {
    val windowLabel: String
        get() = if (windowHours <= 5.0) "5小时".loc else "7天".loc
}

enum class QuotaBucketKind(val key: String, val displayTitle: String) {
    AUTO("auto", "自动最紧"),
    GEMINI_5H("gemini_5h", "Gemini · 5h"),
    GEMINI_WEEKLY("gemini_weekly", "Gemini · Weekly"),
    CLAUDE_5H("claude_5h", "Claude · 5h"),
    CLAUDE_WEEKLY("claude_weekly", "Claude · Weekly");

    companion object {
        fun fromKey(key: String?): QuotaBucketKind {
            return entries.firstOrNull { it.key == key } ?: GEMINI_5H
        }
    }
}

@Serializable
data class BankedQuotaReset(
    @SerialName("reset_id") val resetId: String = "",
    @SerialName("display_label") val displayLabel: String? = null,
    @SerialName("expire_time") val expireTime: String? = null,
    val claimable: Boolean = false,
    @SerialName("ineligible_reason") val ineligibleReason: String? = null,
    @SerialName("remaining_count") val remainingCount: Int = 0,
    @SerialName("bucket_ids") val bucketIds: List<String> = emptyList()
) {
    val resolvedTitle: String
        get() = displayLabel?.trim()?.takeIf { it.isNotEmpty() } ?: "重置卡".loc

    val scopePills: List<String>
        get() {
            var hasG5 = false
            var hasGW = false
            var hasC5 = false
            var hasCW = false
            var hasArgon = false
            val extras = LinkedHashSet<String>()

            for (raw in bucketIds) {
                val trimmed = raw.trim()
                if (trimmed.isEmpty()) continue
                val norm = trimmed.lowercase(Locale.US).replace('_', '-')
                when (norm) {
                    "gemini-5h" -> hasG5 = true
                    "gemini-weekly" -> hasGW = true
                    "3p-5h", "claude-5h" -> hasC5 = true
                    "3p-weekly", "claude-weekly" -> hasCW = true
                    else -> {
                        if (norm.contains("argon")) {
                            hasArgon = true
                        } else {
                            extras.add(trimmed)
                        }
                    }
                }
            }

            val hasAnyKnown = hasG5 || hasGW || hasC5 || hasCW || hasArgon
            val pills = ArrayList<String>(4)
            if ((!hasAnyKnown && extras.isEmpty()) || (hasG5 && hasGW && hasC5 && hasCW)) {
                pills.add("全部额度".loc)
                pills.add("5h + 周限".loc)
            } else if (hasG5 && hasC5 && !hasGW && !hasCW) {
                pills.add("全模型".loc)
                pills.add("仅 5h".loc)
            } else if (hasGW && hasCW && !hasG5 && !hasC5) {
                pills.add("全模型".loc)
                pills.add("仅周限".loc)
            } else if (hasG5 && hasGW && !hasC5 && !hasCW) {
                pills.add("Gemini")
                pills.add("5h + 周限".loc)
            } else if (hasC5 && hasCW && !hasG5 && !hasGW) {
                pills.add("Claude")
                pills.add("5h + 周限".loc)
            } else {
                if (hasG5) pills.add(L10n.localizeQuotaTitle("Gemini · 5h"))
                if (hasGW) pills.add(L10n.localizeQuotaTitle("Gemini · Weekly"))
                if (hasC5) pills.add(L10n.localizeQuotaTitle("Claude · 5h"))
                if (hasCW) pills.add(L10n.localizeQuotaTitle("Claude · Weekly"))
            }
            if (hasArgon) pills.add("Argon")
            pills.addAll(extras)
            return pills
        }

    val scopeSortRank: Int
        get() {
            if (bucketIds.isEmpty()) return 0
            var hasG5 = false
            var hasGW = false
            var hasC5 = false
            var hasCW = false
            for (raw in bucketIds) {
                when (raw.trim().lowercase(Locale.US).replace('_', '-')) {
                    "gemini-5h" -> hasG5 = true
                    "gemini-weekly" -> hasGW = true
                    "3p-5h", "claude-5h" -> hasC5 = true
                    "3p-weekly", "claude-weekly" -> hasCW = true
                }
            }
            if (hasG5 && hasGW && hasC5 && hasCW) return 0
            if ((hasG5 && hasC5) || (hasGW && hasCW) || (hasG5 && hasGW) || (hasC5 && hasCW)) return 1
            return 2
        }

    val formattedBuckets: String?
        get() = scopePills.takeIf { it.isNotEmpty() }?.joinToString(" · ")

    internal fun parseExpireInstant(): Instant? {
        val raw = expireTime?.trim()?.takeIf { it.isNotEmpty() } ?: return null
        val normalized = raw.uppercase(Locale.US)
        return try {
            Instant.parse(normalized)
        } catch (_: Exception) {
            try {
                OffsetDateTime.parse(normalized).toInstant()
            } catch (_: Exception) {
                try {
                    LocalDateTime.parse(normalized).toInstant(ZoneOffset.UTC)
                } catch (_: Exception) {
                    null
                }
            }
        }
    }

    val isExpired: Boolean
        get() {
            val expiredByTime = parseExpireInstant()?.let { !it.isAfter(Instant.now()) } == true
            val expiredByReason = ineligibleReason?.uppercase(Locale.US)?.contains("EXPIRED") == true
            return expiredByTime || expiredByReason
        }

    val effectiveClaimable: Boolean
        get() = claimable && !isExpired

    val isExpiringSoon: Boolean
        get() {
            if (isExpired) return false
            val instant = parseExpireInstant() ?: return false
            val remMs = instant.toEpochMilli() - System.currentTimeMillis()
            return remMs in 1L..(48L * 3600L * 1000L)
        }

    val expireDaysLeft: Int?
        get() {
            val instant = parseExpireInstant() ?: return null
            val remMs = instant.toEpochMilli() - System.currentTimeMillis()
            if (remMs <= 0L) return 0
            return kotlin.math.ceil(remMs.toDouble() / 86_400_000.0).toInt().coerceAtLeast(0)
        }

    val formattedExpireMmDd: String?
        get() {
            val instant = parseExpireInstant() ?: return null
            return EXPIRE_MM_DD_FORMATTER.format(instant.atZone(ZoneId.systemDefault()))
        }

    fun hasQuotaToSpare(account: CockpitAccountQuota): Boolean {
        if (bucketIds.isEmpty()) return false
        val values = mutableListOf<Double>()
        for (raw in bucketIds) {
            val bucket = when (raw.trim().lowercase(Locale.US).replace('_', '-')) {
                "gemini-5h" -> account.gemini5h
                "gemini-weekly" -> account.geminiWeekly
                "3p-5h", "claude-5h" -> account.claude5h
                "3p-weekly", "claude-weekly" -> account.claudeWeekly
                else -> null
            }
            if (bucket != null) {
                values.add(bucket.remainingPercent)
            }
        }
        return values.isNotEmpty() && values.all { it >= 20.0 }
    }

    val isUsageBelowThreshold: Boolean
        get() = !effectiveClaimable && !isExpired &&
            (ineligibleReason?.uppercase(Locale.US)?.contains("USAGE_BELOW_THRESHOLD") == true)

    val isPlanManagerOnly: Boolean
        get() = !effectiveClaimable && !isExpired &&
            (ineligibleReason?.uppercase(Locale.US)?.contains("PLAN_MANAGER_ONLY") == true)

    companion object {
        private val EXPIRE_MM_DD_FORMATTER: DateTimeFormatter =
            DateTimeFormatter.ofPattern("MM/dd", Locale.US)

        val DISPLAY_ORDER_COMPARATOR: Comparator<BankedQuotaReset> = Comparator { lhs, rhs ->
            val lTier = if (lhs.effectiveClaimable) 0 else if (lhs.isExpired) 2 else 1
            val rTier = if (rhs.effectiveClaimable) 0 else if (rhs.isExpired) 2 else 1
            if (lTier != rTier) return@Comparator lTier.compareTo(rTier)

            val lExp = lhs.parseExpireInstant()
            val rExp = rhs.parseExpireInstant()
            when {
                lExp != null && rExp != null && lExp != rExp -> return@Comparator lExp.compareTo(rExp)
                lExp != null && rExp == null -> return@Comparator -1
                lExp == null && rExp != null -> return@Comparator 1
            }

            val scopeCmp = lhs.scopeSortRank.compareTo(rhs.scopeSortRank)
            if (scopeCmp != 0) return@Comparator scopeCmp

            lhs.resetId.compareTo(rhs.resetId)
        }
    }
}

@Serializable
data class CockpitAccountQuota(
    val id: String,
    val email: String = "",
    val name: String = "",
    @SerialName("subscription_tier") val subscriptionTier: String? = null,
    @SerialName("organization_name") val organizationName: String? = null,
    @SerialName("license_type") val licenseType: String? = null,
    @SerialName("is_current") val isCurrent: Boolean = false,
    @SerialName("claude_5h") val claude5h: CockpitQuotaBucket? = null,
    @SerialName("claude_weekly") val claudeWeekly: CockpitQuotaBucket? = null,
    @SerialName("gemini_5h") val gemini5h: CockpitQuotaBucket? = null,
    @SerialName("gemini_weekly") val geminiWeekly: CockpitQuotaBucket? = null,
    @SerialName("gemini_4_argon") val gemini4Argon: CockpitQuotaBucket? = null,
    @SerialName("banked_resets") val bankedResets: List<BankedQuotaReset> = emptyList(),
    @SerialName("updated_at") val updatedAt: Long = 0
) {
    val activeBankedResets: List<BankedQuotaReset>
        get() = bankedResets
            .filter { it.remainingCount > 0 }
            .sortedWith(BankedQuotaReset.DISPLAY_ORDER_COMPARATOR)
    val displayName: String
        get() = if (name.isNotBlank()) "$name ($email)" else email

    val maskedEmail: String
        get() {
            val atIdx = email.indexOf('@')
            if (atIdx <= 1) return email
            val prefix = email.substring(0, 1)
            val domain = email.substring(atIdx)
            return "$prefix***$domain"
        }

    /** True when the account has at least one non-placeholder quota bucket across Gemini or Claude. */
    val hasNonPlaceholderQuota: Boolean
        get() = listOf(gemini5h, geminiWeekly, claude5h, claudeWeekly).any { bucket ->
            bucket != null && !bucket.isSyntheticPlaceholder
        }

    val isFreeTier: Boolean
        get() = subscriptionTier?.trim()?.equals("FREE", ignoreCase = true) == true ||
            (gemini5h == null && claude5h == null)

    /** True when the account has at least one quota bucket that can be displayed in the quota bar. */
    val hasDisplayableQuota: Boolean
        get() = resolvedQuotaDisplay(QuotaBucketKind.AUTO) != null

    fun bucket(kind: QuotaBucketKind): CockpitQuotaBucket? = when (kind) {
        QuotaBucketKind.AUTO -> null
        QuotaBucketKind.GEMINI_5H -> gemini5h
        QuotaBucketKind.GEMINI_WEEKLY -> geminiWeekly
        QuotaBucketKind.CLAUDE_5H -> claude5h
        QuotaBucketKind.CLAUDE_WEEKLY -> claudeWeekly
    }

    fun resolvedQuotaDisplay(preferred: QuotaBucketKind): Pair<QuotaBucketKind, CockpitQuotaBucket>? {
        val candidatesOrder = if (isFreeTier) {
            listOf(QuotaBucketKind.GEMINI_WEEKLY)
        } else {
            listOf(
                QuotaBucketKind.GEMINI_5H,
                QuotaBucketKind.GEMINI_WEEKLY,
                QuotaBucketKind.CLAUDE_5H,
                QuotaBucketKind.CLAUDE_WEEKLY
            )
        }
        if (preferred == QuotaBucketKind.AUTO) {
            var tightest: Pair<QuotaBucketKind, CockpitQuotaBucket>? = null
            for (kind in candidatesOrder) {
                val b = bucket(kind) ?: continue
                if (tightest == null || b.remainingPercent < tightest.second.remainingPercent) {
                    tightest = kind to b
                }
            }
            return tightest
        }
        if (preferred in candidatesOrder) {
            bucket(preferred)?.let { return preferred to it }
        }
        for (kind in candidatesOrder) {
            bucket(kind)?.let { return kind to it }
        }
        return null
    }
}

@Serializable
data class AutoSwitchConfig(
    val enabled: Boolean = false,
    @SerialName("target_bucket") val targetBucket: String = "gemini_5h",
    @SerialName("threshold_percent") val thresholdPercent: Double = 10.0,
    @SerialName("wait_until_idle") val waitUntilIdle: Boolean = true,
    val strategy: String = "highest_quota",
    val candidates: List<String> = emptyList(),
    @SerialName("debounce_sec") val debounceSec: Int = 15,
    @SerialName("cooldown_sec") val cooldownSec: Int = 180
)

@Serializable
data class AutoSwitchStatus(
    val state: String = "disabled",
    val reason: String? = null,
    @SerialName("last_check_at") val lastCheckAt: Long = 0L,
    @SerialName("last_switch_at") val lastSwitchAt: Long = 0L,
    @SerialName("last_from_email") val lastFromEmail: String? = null,
    @SerialName("last_to_email") val lastToEmail: String? = null,
    @SerialName("last_to_remaining_pct") val lastToRemainingPct: Double = 0.0,
    @SerialName("last_switch_notice_id") val lastSwitchNoticeId: String? = null
)

@Serializable
data class AutoSwitchResponse(
    val config: AutoSwitchConfig = AutoSwitchConfig(),
    val status: AutoSwitchStatus = AutoSwitchStatus(),
    @SerialName("cockpit_installed") val cockpitInstalled: Boolean = false
)

@Serializable
data class QuotaWarmupConfig(
    val enabled: Boolean = false,
    val mode: String = "smart",
    @SerialName("active_start") val activeStart: String = "07:30",
    @SerialName("active_end") val activeEnd: String = "20:00",
    @SerialName("scheduled_times") val scheduledTimes: List<String> = listOf("07:30", "12:35", "17:40"),
    @SerialName("max_triggers_per_day") val maxTriggersPerDay: Int = 2,
    @SerialName("min_weekly_remaining_pct") val minWeeklyRemainingPct: Double = 5.0,
    @SerialName("model_id") val modelId: String = "gemini-4-hydrogen-low"
)

@Serializable
data class QuotaWarmupStatus(
    val state: String = "disabled",
    val reason: String? = null,
    @SerialName("last_check_at") val lastCheckAt: Long = 0L,
    @SerialName("last_trigger_at") val lastTriggerAt: Long = 0L,
    @SerialName("last_trigger_duration_ms") val lastTriggerDurationMs: Long = 0L,
    @SerialName("last_trigger_model") val lastTriggerModel: String? = null,
    @SerialName("last_trigger_error") val lastTriggerError: String? = null,
    @SerialName("last_cleanup_ok") val lastCleanupOk: Boolean = false,
    @SerialName("last_manual") val lastManual: Boolean = false,
    @SerialName("triggers_today") val triggersToday: Int = 0,
    @SerialName("triggers_today_date") val triggersTodayDate: String? = null,
    @SerialName("next_check_hint") val nextCheckHint: String? = null
)

@Serializable
data class QuotaWarmupTriggerResult(
    val ok: Boolean = false,
    @SerialName("model_id") val modelId: String? = null,
    @SerialName("model_enum") val modelEnum: String? = null,
    @SerialName("duration_ms") val durationMs: Long = 0L,
    @SerialName("cleanup_ok") val cleanupOk: Boolean = false,
    val error: String? = null
)

@Serializable
data class QuotaWarmupResponse(
    val config: QuotaWarmupConfig = QuotaWarmupConfig(),
    val status: QuotaWarmupStatus = QuotaWarmupStatus(),
    @SerialName("trigger_result") val triggerResult: QuotaWarmupTriggerResult? = null
)

@Serializable
data class CockpitQuotaResponse(
    @SerialName("current_account") val currentAccount: CockpitAccountQuota? = null,
    val accounts: List<CockpitAccountQuota> = emptyList(),
    @SerialName("updated_at") val updatedAt: Long = 0,
    val source: String? = null,
    // null from older gateways (treated as installed)
    @SerialName("cockpit_installed") val cockpitInstalled: Boolean? = null,
    @SerialName("cockpit_hint") val cockpitHint: String? = null,
    @SerialName("refresh_status") val refreshStatus: String? = null,
    @SerialName("cooldown_remaining_sec") val cooldownRemainingSec: Int? = null,
    @SerialName("account_epoch") val accountEpoch: Long? = null
) {
    /** 网关未配置 Cockpit 时为 true,此时只有当前账号的实时额度。 */
    val needsCockpitInstall: Boolean get() = cockpitInstalled == false

    /** True when currentAccount is present and carries at least one displayable quota bucket. */
    val hasDisplayableCurrentAccountQuota: Boolean
        get() = currentAccount?.hasDisplayableQuota == true

    fun tierQuotaSummaries(family: QuotaSummaryFamily): List<TierQuotaSummary> =
        TierQuotaSummary.summarize(accounts = allAccountsForSummary, family = family)

    /**
     * Deduplicates [currentAccount] and [accounts], preferring [currentAccount] when the same
     * id or email appears in both so live readings always take precedence over cached snapshots.
     */
    val allAccountsForSummary: List<CockpitAccountQuota>
        get() {
            val result = ArrayList<CockpitAccountQuota>(accounts.size + 1)
            val seenIds = HashSet<String>()
            val seenEmails = HashSet<String>()

            fun appendUnique(acc: CockpitAccountQuota) {
                val emailKey = acc.email.trim().lowercase(Locale.ROOT)
                if (acc.id in seenIds || (emailKey.isNotEmpty() && emailKey in seenEmails)) {
                    return
                }
                seenIds.add(acc.id)
                if (emailKey.isNotEmpty()) {
                    seenEmails.add(emailKey)
                }
                result.add(acc)
            }

            currentAccount?.let(::appendUnique)
            for (acc in accounts) {
                appendUnique(acc)
            }
            return result
        }

    /**
     * Progressive multi-account gate: single-account users (or 1 paid + FREE setups where only
     * a single paid account would be summarized) remain 100% untouched with zero UI intrusion.
     */
    val hasMultiAccountTierSummary: Boolean
        get() {
            val all = allAccountsForSummary
            if (all.size < 2) return false
            val paidCount = all.count { acc ->
                acc.hasNonPlaceholderQuota &&
                    TierQuotaSummary.TierGroup.classify(acc.subscriptionTier) != null
            }
            return paidCount >= 2
        }

    val excludedFreeAccountCount: Int
        get() = allAccountsForSummary.count { it.isFreeTier }

    data class MergeOutcome(
        val response: CockpitQuotaResponse,
        val accepted: Boolean,
        val preservedExistingCurrentAccount: Boolean
    )

    companion object {
        /**
         * Merges an incoming quota snapshot against the currently displayed one:
         * - Drops overlapping out-of-order snapshots from an older account epoch unless
         *   [allowEpochReset] is true (the request started strictly after [existing] was already
         *   applied, so a smaller epoch proves the gateway restarted and reset its counter).
         * - Preserves existing displayable currentAccount when the incoming snapshot has nil/empty
         *   currentAccount under the same epoch (or transiently after a gateway restart) while
         *   re-baselining [accountEpoch] to the incoming value.
         * - Allows clearing stale prior-account data when accountEpoch advances (switch or sign-out).
         */
        fun mergeIncoming(
            existing: CockpitQuotaResponse?,
            incoming: CockpitQuotaResponse,
            allowEpochReset: Boolean = false
        ): MergeOutcome {
            val existingEpoch = existing?.accountEpoch ?: 0L
            val incomingEpoch = incoming.accountEpoch ?: 0L
            val isEpochRegression = existingEpoch > 0L && incomingEpoch > 0L && incomingEpoch < existingEpoch

            if (existing != null && isEpochRegression && !allowEpochReset) {
                return MergeOutcome(
                    response = existing,
                    accepted = false,
                    preservedExistingCurrentAccount = false
                )
            }

            if (incoming.hasDisplayableCurrentAccountQuota) {
                return MergeOutcome(
                    response = incoming,
                    accepted = true,
                    preservedExistingCurrentAccount = false
                )
            }

            val isNewerEpoch = existingEpoch > 0L && incomingEpoch > existingEpoch
            if (existing != null && existing.hasDisplayableCurrentAccountQuota && !isNewerEpoch) {
                val merged = incoming.copy(
                    currentAccount = existing.currentAccount,
                    accounts = if (incoming.accounts.isEmpty()) existing.accounts else incoming.accounts,
                    updatedAt = existing.updatedAt,
                    source = incoming.source ?: existing.source,
                    cockpitInstalled = incoming.cockpitInstalled ?: existing.cockpitInstalled,
                    cockpitHint = incoming.cockpitHint ?: existing.cockpitHint,
                    accountEpoch = if (incomingEpoch > 0L) incoming.accountEpoch else existing.accountEpoch
                )
                return MergeOutcome(
                    response = merged,
                    accepted = true,
                    preservedExistingCurrentAccount = true
                )
            }

            return MergeOutcome(
                response = incoming,
                accepted = true,
                preservedExistingCurrentAccount = false
            )
        }
    }
}

enum class QuotaSummaryFamily(val rawValue: String) {
    GEMINI("Gemini"),
    CLAUDE("Claude");

    companion object {
        fun fromRawValue(raw: String?): QuotaSummaryFamily = when (raw?.trim()?.lowercase(Locale.ROOT)) {
            "claude" -> CLAUDE
            "gemini" -> GEMINI
            else -> GEMINI
        }
    }
}

enum class TierQuotaSummaryDisplayMode(val rawValue: String) {
    OFF("off"),
    COMPACT("compact"),
    EXPANDED("expanded");

    val shortTitle: String
        get() = when (this) {
            OFF -> "关闭".loc
            COMPACT -> "摘要条".loc
            EXPANDED -> "展开卡片".loc
        }

    companion object {
        fun fromRawValue(raw: String?): TierQuotaSummaryDisplayMode = when (raw?.trim()?.lowercase(Locale.ROOT)) {
            OFF.rawValue -> OFF
            COMPACT.rawValue -> COMPACT
            EXPANDED.rawValue -> EXPANDED
            else -> COMPACT
        }
    }
}

/** Aggregated remaining-quota summary grouped by canonical gateway subscription tier. */
data class TierQuotaSummary(
    val tier: TierGroup,
    val accountCount: Int,
    val shortValues: List<Double>,
    val weekValues: List<Double>
) {
    enum class TierGroup(val rawValue: String) {
        ULTRA("ULTRA"),
        PRO("PRO");

        val displayName: String get() = rawValue

        companion object {
            fun classify(subscriptionTier: String?): TierGroup? {
                val upper = subscriptionTier?.trim()?.uppercase(Locale.ROOT).orEmpty()
                if (upper.isEmpty()) return null
                if (upper.contains("ULTRA")) return ULTRA
                if (upper == "PRO" || upper.contains(" PRO") || upper.startsWith("PRO ")) return PRO
                return null
            }
        }
    }

    val id: String get() = tier.rawValue
    val shortCount: Int get() = shortValues.size
    val weekCount: Int get() = weekValues.size
    val shortTotal: Double get() = shortValues.sum()
    val weekTotal: Double get() = weekValues.sum()

    val shortAverage: Double?
        get() = if (shortCount > 0) shortTotal / shortCount.toDouble() else null

    val weekAverage: Double?
        get() = if (weekCount > 0) weekTotal / weekCount.toDouble() else null

    val shortText: String
        get() = formatTotal(shortTotal, shortCount)

    val weekText: String
        get() = formatTotal(weekTotal, weekCount)

    val shortCompactText: String
        get() = formatCompactTotal(shortTotal, shortCount)

    companion object {
        internal fun roundHalfAwayFromZero(value: Double): Double {
            if (!value.isFinite()) return 0.0
            return if (value >= 0.0) kotlin.math.floor(value + 0.5) else kotlin.math.ceil(value - 0.5)
        }

        fun formatTotal(value: Double, count: Int): String {
            if (count <= 0) return "--"
            val rounded = roundHalfAwayFromZero(value * 10.0) / 10.0
            val nearestInt = roundHalfAwayFromZero(rounded)
            return if (kotlin.math.abs(nearestInt - rounded) < 0.001) {
                L10n.formatPercent(nearestInt, decimals = 0)
            } else {
                L10n.formatPercent(rounded, decimals = 1)
            }
        }

        fun formatCompactTotal(value: Double, count: Int): String {
            if (count <= 0) return "--"
            return L10n.formatPercent(roundHalfAwayFromZero(value), decimals = 0)
        }

        fun summarize(
            accounts: List<CockpitAccountQuota>,
            family: QuotaSummaryFamily
        ): List<TierQuotaSummary> {
            class Accumulator {
                var accountCount = 0
                val shortValues = ArrayList<Double>()
                val weekValues = ArrayList<Double>()
            }

            val bucketsByTier = EnumMap<TierGroup, Accumulator>(TierGroup::class.java)
            for (acc in accounts) {
                if (!acc.hasNonPlaceholderQuota) continue
                val group = TierGroup.classify(acc.subscriptionTier) ?: continue
                val accTotals = bucketsByTier.getOrPut(group) { Accumulator() }
                accTotals.accountCount += 1

                val shortBucket = if (family == QuotaSummaryFamily.GEMINI) acc.gemini5h else acc.claude5h
                if (shortBucket != null && !shortBucket.isSyntheticPlaceholder) {
                    accTotals.shortValues.add(shortBucket.remainingPercent)
                }

                val weekBucket = if (family == QuotaSummaryFamily.GEMINI) acc.geminiWeekly else acc.claudeWeekly
                if (weekBucket != null && !weekBucket.isSyntheticPlaceholder) {
                    accTotals.weekValues.add(weekBucket.remainingPercent)
                }
            }

            return TierGroup.entries.mapNotNull { group ->
                val acc = bucketsByTier[group] ?: return@mapNotNull null
                if (acc.accountCount <= 0) return@mapNotNull null
                TierQuotaSummary(
                    tier = group,
                    accountCount = acc.accountCount,
                    shortValues = acc.shortValues.toList(),
                    weekValues = acc.weekValues.toList()
                )
            }
        }
    }
}
