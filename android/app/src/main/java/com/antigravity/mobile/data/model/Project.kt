package com.antigravity.mobile.data.model

import com.antigravity.mobile.ui.util.loc
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class ProjectItem(
    @SerialName("id") val rawId: String? = null,
    val name: String,
    val alias: String? = null,
    val uri: String = "",
    val path: String = "",
    val isWorkspace: Boolean = true,
    val isVirtual: Boolean = false,
    val sessionCount: Int = 0,
    val lastActive: String? = null,
    val isCloud: Boolean = false,
    val archived: Boolean = false,
    val backend: String? = null
) {
    val id: String
        get() = rawId?.takeIf { it.isNotBlank() } ?: uri

    val displayName: String
        get() = alias?.takeIf { it.isNotBlank() } ?: name

    val hasCustomAlias: Boolean
        get() = !alias.isNullOrBlank() && alias != name

    val isVirtualProject: Boolean
        get() = isVirtual || (!isCloud && uri.isBlank() && path.isBlank() && !rawId.isNullOrBlank() && rawId != "outside-of-project")

    /** Stable key used for persisting and matching custom workspace/project aliases. */
    val aliasKey: String
        get() = path.ifBlank { uri }.ifBlank {
            rawId?.trim()?.takeIf { it.isNotEmpty() && it != "outside-of-project" }?.let { "project:$it" } ?: ""
        }

    val isPureChat: Boolean
        get() = if (!rawId.isNullOrBlank() && rawId != "outside-of-project") {
            false
        } else {
            rawId == "outside-of-project" || name == "Chat" || (uri.isEmpty() && path.contains("不关联任何工作区".loc))
        }

    companion object {
        val PURE_CHAT: ProjectItem
            get() = ProjectItem(
                rawId = "outside-of-project",
                name = "Chat",
                alias = null,
                uri = "",
                path = "新对话 · 不关联任何工作区".loc,
                isWorkspace = false
            )

        fun cloudChat(backend: String? = null) = ProjectItem(
            rawId = "outside-of-project",
            name = "Chat",
            alias = null,
            uri = "",
            path = "在云端环境运行".loc,
            isWorkspace = false,
            isCloud = true,
            backend = backend
        )
    }
}
