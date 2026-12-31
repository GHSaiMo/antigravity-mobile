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

enum class ControlNewChatAction(val rawValue: String) {
    DICTATE("dictate");

    fun toChatLaunchAction(): HomeScreenQuickAction.ChatLaunchAction = when (this) {
        DICTATE -> HomeScreenQuickAction.ChatLaunchAction.DICTATE
    }

    companion object {
        fun parse(raw: String?): ControlNewChatAction? {
            val norm = raw?.trim()?.lowercase()?.takeIf { it.isNotEmpty() } ?: return null
            return when (norm) {
                "dictate", "dictation", "voice" -> DICTATE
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
        newChatTarget: ControlNewChatTarget? = null,
        newChatAction: ControlNewChatAction? = null
    ): Uri {
        val builder = Uri.Builder()
            .scheme("multigravity")
            .authority(action.host)
        if (action == ControlRouteAction.NEW_CHAT && newChatTarget != null) {
            builder.appendQueryParameter("target", newChatTarget.rawValue)
        }
        if (action == ControlRouteAction.NEW_CHAT && newChatAction != null) {
            builder.appendQueryParameter("action", newChatAction.rawValue)
        }
        normalizeGatewayId(gatewayId)?.let { gw ->
            builder.appendQueryParameter("gw", gw)
        }
        return builder.build()
    }

    /** Pure-JVM canonical deep-link URL builder matching [deepLinkUri] (also usable in unit tests). */
    fun deepLinkUrlString(
        action: ControlRouteAction,
        gatewayId: String? = null,
        newChatTarget: ControlNewChatTarget? = null,
        newChatAction: ControlNewChatAction? = null
    ): String {
        val params = mutableListOf<String>()
        if (action == ControlRouteAction.NEW_CHAT && newChatTarget != null) {
            params.add("target=${java.net.URLEncoder.encode(newChatTarget.rawValue, "UTF-8")}")
        }
        if (action == ControlRouteAction.NEW_CHAT && newChatAction != null) {
            params.add("action=${java.net.URLEncoder.encode(newChatAction.rawValue, "UTF-8")}")
        }
        normalizeGatewayId(gatewayId)?.let { gw ->
            params.add("gw=${java.net.URLEncoder.encode(gw, "UTF-8")}")
        }
        return if (params.isEmpty()) {
            "multigravity://${action.host}"
        } else {
            "multigravity://${action.host}?${params.joinToString("&")}"
        }
    }

    fun parseNewChatAction(rawAction: String?): ControlNewChatAction? =
        ControlNewChatAction.parse(rawAction)

    fun parseNewChatAction(uri: Uri?): ControlNewChatAction? =
        ControlNewChatAction.parse(uri?.getQueryParameter("action"))

    /** Pure-JVM parser for `multigravity://new-chat?action=dictate|dictation|voice` links. */
    fun parseNewChatActionFromUrlString(rawUrl: String?): ControlNewChatAction? {
        val url = rawUrl?.trim()?.takeIf { it.isNotEmpty() } ?: return null
        val schemeIdx = url.indexOf("://")
        if (schemeIdx <= 0) return null
        val scheme = url.substring(0, schemeIdx).lowercase()
        if (scheme !in supportedSchemes) return null
        val afterScheme = url.substring(schemeIdx + 3)
        val queryIdx = afterScheme.indexOf('?')
        if (queryIdx < 0) return null
        val hostPart = afterScheme.substring(0, queryIdx).substringBefore('/').trim().lowercase()
        if (hostPart != "new-chat" && hostPart != "newchat" && hostPart != "chat") return null
        val queryPart = afterScheme.substring(queryIdx + 1).substringBefore('#')
        for (pair in queryPart.split('&')) {
            val eq = pair.indexOf('=')
            if (eq <= 0) continue
            val key = pair.substring(0, eq).trim().lowercase()
            if (key == "action") {
                val decoded = runCatching {
                    java.net.URLDecoder.decode(pair.substring(eq + 1), "UTF-8")
                }.getOrDefault(pair.substring(eq + 1))
                return ControlNewChatAction.parse(decoded)
            }
        }
        return null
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
