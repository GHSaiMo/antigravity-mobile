package com.antigravity.mobile.data.service

enum class RouteSlotKind(val wireName: String) {
    LAN("lan"),
    CUSTOM("custom"),
    CLOUD("cloud")
}

enum class RouteNonSelectionReason(val wireName: String) {
    SLOWER_DIRECT("slower_direct"),
    DIRECT_PREFERRED_OVER_PUBLIC("direct_preferred"),
    STICKY_DIRECT_TIE_KEPT("sticky_direct_tie"),
    STICKY_PUBLIC_KEPT("sticky_public_kept"),
    HIGHER_LATENCY("higher_latency"),
    LOWER_PRIORITY_FALLBACK("lower_priority")
}

data class RouteProbeCandidate(
    val slot: RouteSlotKind,
    val urlString: String,
    val normalizedKey: String,
    val latencyMs: Long,
    val isPrivateDirect: Boolean
) {
    /**
     * Candidates treated as Tier-1 direct routes: the configured LAN slot, or a Custom slot
     * pointing to a private / VPN / Tailscale host.
     */
    val isDirectTier: Boolean
        get() = slot == RouteSlotKind.LAN || (slot == RouteSlotKind.CUSTOM && isPrivateDirect)
}

data class RouteElectionDecision(
    val selectedUrl: String?,
    val selectedKey: String?,
    val selectedSlot: RouteSlotKind?,
    val nonSelectionReasons: Map<String, RouteNonSelectionReason>
)

enum class ProbeLoopAction {
    /** Continue awaiting in-flight probe coroutines. */
    CONTINUE_WAITING,
    /**
     * At least one direct-tier candidate succeeded while another direct-tier candidate is still pending;
     * start a bounded grace timer so an unreachable peer cannot stall election.
     */
    START_DIRECT_PEER_GRACE_TIMER,
    /**
     * All direct-tier candidates have finished and at least one is reachable; cancel remaining
     * public probes and elect immediately.
     */
    STOP_AND_ELECT
}

/**
 * Pure routing, LAN self-heal protection, and multi-direct probe election policy.
 * Mirrors iOS `ConnectionRoutePolicy.swift` for consistent cross-platform behavior.
 */
object ConnectionRoutePolicy {
    /** Timeout for RFC1918 / `.local` LAN-only probes on direct Wi-Fi. */
    const val LAN_PROBE_TIMEOUT_MS: Long = 1_200L
    /** Timeout for RFC1918 / `.local` LAN-only probes over cellular+VPN (e.g. Tailscale Subnet Router / NETMAP). */
    const val VPN_LAN_PROBE_TIMEOUT_MS: Long = 2_500L
    /** Timeout for Tailscale virtual hosts (`100.64/10`, `*.ts.net`) and public endpoints. */
    const val PUBLIC_PROBE_TIMEOUT_MS: Long = 5_500L
    /** Grace window to wait for a second private/VPN direct peer after the first direct peer answers during automatic probes. */
    const val DUAL_DIRECT_PEER_GRACE_MS: Long = 450L
    /** Upper bound to wait for a second private/VPN direct peer during manual forced reprobes. */
    const val DUAL_DIRECT_MANUAL_GRACE_MS: Long = 2_500L
    /** Anti-flap margin (ms) when two reachable direct-tier candidates have virtually identical latency and one is remembered. */
    const val DIRECT_TIE_HYSTERESIS_MS: Long = 15L
    /** Minimum absolute improvement (ms) for a non-remembered public endpoint to override a remembered public endpoint. */
    const val PUBLIC_OVERRIDE_MIN_DELTA_MS: Long = 150L
    /** Maximum relative latency ratio for a non-remembered public endpoint to override a remembered public endpoint. */
    const val PUBLIC_OVERRIDE_MAX_LATENCY_RATIO: Double = 0.60

    fun normalizedKey(raw: String?): String? {
        val trimmed = raw?.trim()?.trimEnd('/')?.lowercase() ?: return null
        return trimmed.takeIf { it.isNotEmpty() }
    }

    /**
     * Returns whether a gateway-advertised LAN URL (`/api/v1/auth/endpoints` or `X-Antigravity-Lan-URL`)
     * may overwrite the currently stored LAN slot.
     * Protects both user-pinned LAN addresses (such as Subnet Router `10.x.x.x`) and Tailscale addresses.
     */
    fun shouldAllowLanAutoOverwrite(
        currentLanUrl: String?,
        advertisedLanUrl: String,
        isUserPinned: Boolean,
        isCurrentTailscale: Boolean
    ): Boolean {
        val advertisedKey = normalizedKey(advertisedLanUrl) ?: return false
        val currentKey = normalizedKey(currentLanUrl) ?: return true
        if (currentKey == advertisedKey) return false
        if (isUserPinned || isCurrentTailscale) return false
        return true
    }

    /**
     * Returns whether `probeEndpoints` should request `/api/v1/auth/endpoints` to self-heal `lanServerUrl`.
     */
    fun shouldAttemptLanSelfHeal(
        isPaired: Boolean,
        canProbeLanOnlyHost: Boolean,
        lanUrl: String?,
        isLanUserPinned: Boolean,
        isLanTailscale: Boolean,
        lanProbeCompletedAndFailed: Boolean,
        lanIdentityMismatch: Boolean,
        forceLanProbe: Boolean,
        healCooldownElapsed: Boolean
    ): Boolean {
        if (!isPaired || !canProbeLanOnlyHost) return false
        val lanMissing = normalizedKey(lanUrl) == null
        if (lanMissing) return true
        if (isLanUserPinned || isLanTailscale) return false
        return lanProbeCompletedAndFailed && (lanIdentityMismatch || forceLanProbe || healCooldownElapsed)
    }

    /**
     * Builds the set of direct-tier candidate keys that the concurrent probe loop should compare
     * before short-circuiting slower public endpoints.
     */
    fun directPeerKeysForProbe(
        lanKey: String?,
        customKey: String?,
        customIsPrivateDirect: Boolean
    ): Set<String> {
        val keys = linkedSetOf<String>()
        if (!lanKey.isNullOrEmpty()) keys.add(lanKey)
        if (!customKey.isNullOrEmpty() && customIsPrivateDirect) keys.add(customKey)
        return keys
    }

    /**
     * Decides whether the concurrent probe loop should keep waiting, start a bounded peer grace timer,
     * or short-circuit immediately to election.
     */
    fun probeLoopAction(
        directPeerKeys: Set<String>,
        completedKeys: Set<String>,
        reachableKeys: Set<String>,
        hasStartedGraceTimer: Boolean
    ): ProbeLoopAction {
        if (directPeerKeys.isEmpty()) return ProbeLoopAction.CONTINUE_WAITING
        val hasReachableDirect = directPeerKeys.any { it in reachableKeys }
        if (!hasReachableDirect) return ProbeLoopAction.CONTINUE_WAITING
        if (completedKeys.containsAll(directPeerKeys)) {
            return ProbeLoopAction.STOP_AND_ELECT
        }
        return if (hasStartedGraceTimer) {
            ProbeLoopAction.CONTINUE_WAITING
        } else {
            ProbeLoopAction.START_DIRECT_PEER_GRACE_TIMER
        }
    }

    /**
     * Elects the optimal endpoint from reachable probe results.
     */
    fun electBestRoute(
        candidates: List<RouteProbeCandidate>,
        rememberedKey: String?,
        fallbackCloudUrl: String?
    ): RouteElectionDecision {
        val normalizedRemembered = normalizedKey(rememberedKey)
        val directCandidates = candidates.filter { it.isDirectTier }
        val publicCandidates = candidates.filter { !it.isDirectTier }

        if (directCandidates.isNotEmpty()) {
            val sortedDirect = directCandidates.sortedWith(
                compareBy<RouteProbeCandidate>(
                    { if (it.latencyMs > 0L) it.latencyMs else Long.MAX_VALUE },
                    { if (it.slot == RouteSlotKind.LAN) 0 else 1 },
                    { it.normalizedKey }
                )
            )
            val fastest = sortedDirect.first()
            var winner = fastest
            var keptRememberedTie = false

            if (sortedDirect.size >= 2 && normalizedRemembered != null) {
                val rememberedDirect = sortedDirect.firstOrNull { it.normalizedKey == normalizedRemembered }
                if (rememberedDirect != null &&
                    rememberedDirect.normalizedKey != fastest.normalizedKey &&
                    rememberedDirect.latencyMs > 0L &&
                    fastest.latencyMs > 0L &&
                    (rememberedDirect.latencyMs - fastest.latencyMs) < DIRECT_TIE_HYSTERESIS_MS
                ) {
                    winner = rememberedDirect
                    keptRememberedTie = true
                }
            }

            val reasons = linkedMapOf<String, RouteNonSelectionReason>()
            for (cand in directCandidates) {
                if (cand.normalizedKey == winner.normalizedKey) continue
                reasons[cand.normalizedKey] = if (keptRememberedTie && cand.normalizedKey == fastest.normalizedKey) {
                    RouteNonSelectionReason.STICKY_DIRECT_TIE_KEPT
                } else {
                    RouteNonSelectionReason.SLOWER_DIRECT
                }
            }
            for (pub in publicCandidates) {
                reasons[pub.normalizedKey] = RouteNonSelectionReason.DIRECT_PREFERRED_OVER_PUBLIC
            }

            return RouteElectionDecision(
                selectedUrl = winner.urlString,
                selectedKey = winner.normalizedKey,
                selectedSlot = winner.slot,
                nonSelectionReasons = reasons
            )
        }

        val reachableCustom = publicCandidates.firstOrNull { it.slot == RouteSlotKind.CUSTOM }
        val reachableCloud = publicCandidates.firstOrNull { it.slot == RouteSlotKind.CLOUD }

        if (reachableCustom != null && reachableCloud != null) {
            val prefersCloud = normalizedRemembered != null && normalizedRemembered == reachableCloud.normalizedKey
            val prefersCustomByMemory = normalizedRemembered != null && normalizedRemembered == reachableCustom.normalizedKey
            val baseChoice = if (prefersCloud) reachableCloud else reachableCustom
            val altChoice = if (prefersCloud) reachableCustom else reachableCloud
            val altDramaticallyFaster = altChoice.latencyMs > 0L &&
                (baseChoice.latencyMs - altChoice.latencyMs) >= PUBLIC_OVERRIDE_MIN_DELTA_MS &&
                altChoice.latencyMs.toDouble() < baseChoice.latencyMs.toDouble() * PUBLIC_OVERRIDE_MAX_LATENCY_RATIO
            val winner = if (altDramaticallyFaster) altChoice else baseChoice
            val loser = if (altDramaticallyFaster) baseChoice else altChoice
            val loserReason = when {
                altDramaticallyFaster -> RouteNonSelectionReason.HIGHER_LATENCY
                prefersCloud || prefersCustomByMemory -> RouteNonSelectionReason.STICKY_PUBLIC_KEPT
                else -> RouteNonSelectionReason.LOWER_PRIORITY_FALLBACK
            }
            return RouteElectionDecision(
                selectedUrl = winner.urlString,
                selectedKey = winner.normalizedKey,
                selectedSlot = winner.slot,
                nonSelectionReasons = mapOf(loser.normalizedKey to loserReason)
            )
        }

        if (reachableCustom != null) {
            return RouteElectionDecision(
                selectedUrl = reachableCustom.urlString,
                selectedKey = reachableCustom.normalizedKey,
                selectedSlot = reachableCustom.slot,
                nonSelectionReasons = emptyMap()
            )
        }

        if (reachableCloud != null) {
            return RouteElectionDecision(
                selectedUrl = reachableCloud.urlString,
                selectedKey = reachableCloud.normalizedKey,
                selectedSlot = reachableCloud.slot,
                nonSelectionReasons = emptyMap()
            )
        }

        val fallback = fallbackCloudUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() }
        if (fallback != null) {
            return RouteElectionDecision(
                selectedUrl = fallback,
                selectedKey = normalizedKey(fallback),
                selectedSlot = RouteSlotKind.CLOUD,
                nonSelectionReasons = emptyMap()
            )
        }

        return RouteElectionDecision(
            selectedUrl = null,
            selectedKey = null,
            selectedSlot = null,
            nonSelectionReasons = emptyMap()
        )
    }

    /**
     * Returns whether fast Wi-Fi LAN promotion (`probeLanFastIfNeeded`) should decline to overwrite
     * an already-active private/VPN direct custom route that is measurably faster than the LAN probe.
     */
    fun shouldKeepFasterActivePrivateCustomOverLan(
        activeKey: String?,
        customKey: String?,
        customIsPrivateDirect: Boolean,
        activeReachableLatencyMs: Long?,
        lanLatencyMs: Long
    ): Boolean {
        if (!customIsPrivateDirect) return false
        val cleanActive = normalizedKey(activeKey) ?: return false
        val cleanCustom = normalizedKey(customKey) ?: return false
        if (cleanActive != cleanCustom) return false
        if (activeReachableLatencyMs == null || activeReachableLatencyMs <= 0L || lanLatencyMs <= 0L) return false
        return (activeReachableLatencyMs + DIRECT_TIE_HYSTERESIS_MS) <= lanLatencyMs
    }
}
