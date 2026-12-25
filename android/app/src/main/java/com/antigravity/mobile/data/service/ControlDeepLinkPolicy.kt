package com.antigravity.mobile.data.service

import android.net.Uri
import com.antigravity.mobile.data.model.ConversationItem

/**
 * Canonical semantic deep-link routing & target-selection policy aligned with iOS
 * `ControlDeepLinkPolicy.swift` (`#232`), shared by Quick Settings Tiles, App Shortcuts,
 * and external `multigravity://` / `antigravity://` / `agy://` links.
 */
enum class ControlRouteAction(val host: String) {
    PENDING_APPROVAL("pending-approval"),
    NEW_CHAT("new-chat"),
    ACTIVE_SESSION("active-session"),
    QUOTA_OVERVIEW("quota")
}

enum class ControlNewChatTarget(val rawValue: String) {
    DEFAULT_WORKSPACE("default"),
    PURE_CHAT("pure-chat"),
    PICKER("picker");

    companion object {
        fun parse(raw: String?): ControlNewChatTarget? {
            val norm = raw?.trim()?.lowercase()?.takeIf { it.isNotEmpty() } ?: return null
            return when (norm) {
                "default", "workspace", "default-workspace" -> DEFAULT_WORKSPACE
                "pure-chat", "purechat", "chat" -> PURE_CHAT
                "picker", "choose", "select" -> PICKER
                else -> null
            }
        }
    }
}

sealed class ParsedControlRoute {
    abstract val gatewayId: String?

    data class PendingApproval(override val gatewayId: String?) : ParsedControlRoute()
    data class ActiveSession(override val gatewayId: String?) : ParsedControlRoute()
}

data class ControlSessionCandidate(
    val id: String,
    val needsAction: Boolean,
    val isWorking: Boolean,
    val isArchived: Boolean = false,
    val isSubagent: Boolean = false,
    val isSideQuestion: Boolean = false,
    val isDraft: Boolean = false,
    val lastModifiedEpochMs: Long = 0L
) {
    val isRoutable: Boolean
        get() = id.trim().isNotEmpty() && !isArchived && !isSubagent && !isSideQuestion && !isDraft

    companion object {
        fun fromConversation(item: ConversationItem): ControlSessionCandidate = ControlSessionCandidate(
            id = item.id,
            needsAction = item.status.needsAction,
            isWorking = item.isWorking,
            isArchived = item.isArchived,
            isSubagent = item.isSubagent,
            isSideQuestion = item.isSideQuestion,
            isDraft = item.isDraft,
            lastModifiedEpochMs = item.lastModifiedEpochMs
        )
    }
}

object ControlDeepLinkPolicy {
    val supportedSchemes: Set<String> = setOf("multigravity", "antigravity", "agy")

    fun normalizeGatewayId(raw: String?): String? = raw?.trim()?.takeIf { it.isNotEmpty() }

    fun deepLinkUri(
        action: ControlRouteAction,
        gatewayId: String? = null,
        newChatTarget: ControlNewChatTarget? = null
    ): Uri {
        val builder = Uri.Builder()
            .scheme("multigravity")
            .authority(action.host)
        if (action == ControlRouteAction.NEW_CHAT && newChatTarget != null) {
            builder.appendQueryParameter("target", newChatTarget.rawValue)
        }
        normalizeGatewayId(gatewayId)?.let { gw ->
            builder.appendQueryParameter("gw", gw)
        }
        return builder.build()
    }

    fun parseControlRoute(scheme: String?, host: String?, gatewayId: String?): ParsedControlRoute? {
        val cleanScheme = scheme?.trim()?.lowercase() ?: return null
        if (cleanScheme !in supportedSchemes) return null
        val cleanHost = host?.trim()?.lowercase()?.takeIf { it.isNotEmpty() } ?: return null
        val gw = normalizeGatewayId(gatewayId)
        return when (cleanHost) {
            "pending-approval", "pending-approvals", "approvals", "approval", "next-approval" ->
                ParsedControlRoute.PendingApproval(gw)
            "active-session", "active", "latest-session", "current-session" ->
                ParsedControlRoute.ActiveSession(gw)
            else -> null
        }
    }

    fun selectNextPendingApprovalId(candidates: List<ControlSessionCandidate>): String? =
        candidates
            .asSequence()
            .filter { it.isRoutable && it.needsAction }
            .sortedWith(
                compareByDescending<ControlSessionCandidate> { it.lastModifiedEpochMs }
                    .thenBy { it.id }
            )
            .firstOrNull()
            ?.id

    fun selectActiveSessionId(candidates: List<ControlSessionCandidate>): String? =
        candidates
            .asSequence()
            .filter { it.isRoutable }
            .sortedWith(
                compareBy<ControlSessionCandidate> { activeSessionRank(it) }
                    .thenByDescending { it.lastModifiedEpochMs }
                    .thenBy { it.id }
            )
            .firstOrNull()
            ?.id

    fun hasLiveActiveSession(candidates: List<ControlSessionCandidate>): Boolean =
        candidates.any { it.isRoutable && (it.isWorking || it.needsAction) }

    private fun activeSessionRank(item: ControlSessionCandidate): Int = when {
        item.isWorking -> 0
        item.needsAction -> 1
        else -> 2
    }
}
