package com.antigravity.mobile.data.model

import com.antigravity.mobile.ui.util.loc
import kotlinx.serialization.Serializable
import org.json.JSONObject

@Serializable
data class McpServerSpec(
    val serverName: String = "",
    val command: String? = null,
    val args: List<String>? = null,
    val env: Map<String, String>? = null,
    val serverUrl: String? = null,
    val disabled: Boolean = false,
    val pluginName: String? = null,
    val pluginAuthProvider: String? = null,
    val originalServerName: String? = null
) {
    val isPluginManaged: Boolean
        get() = !pluginName.isNullOrBlank()

    val displayEndpoint: String?
        get() {
            val cmd = command?.trim().orEmpty()
            if (cmd.isNotEmpty()) {
                return cmd.substringAfterLast('/').ifEmpty { cmd }
            }
            val rawUrl = serverUrl?.trim().orEmpty()
            if (rawUrl.isNotEmpty()) {
                return try {
                    val uri = java.net.URI(rawUrl)
                    val host = uri.host.orEmpty()
                    if (host.isNotEmpty()) {
                        val path = uri.path.orEmpty().let { if (it == "/") "" else it }
                        host + path
                    } else {
                        rawUrl.removePrefix("https://").removePrefix("http://")
                    }
                } catch (_: Exception) {
                    rawUrl.removePrefix("https://").removePrefix("http://")
                }
            }
            return null
        }
}

@Serializable
data class McpServerInfoDetail(
    val name: String? = null,
    val version: String? = null
)

data class McpToolParamInfo(
    val name: String,
    val type: String,
    val description: String,
    val isRequired: Boolean,
    val defaultValue: String?
)

@Serializable
data class McpToolDefinition(
    val name: String = "",
    val description: String? = null,
    val serverName: String? = null,
    val jsonSchemaString: String? = null
) {
    val id: String get() = "${serverName.orEmpty()}_$name"

    fun parseParameters(): List<McpToolParamInfo> {
        val schemaStr = jsonSchemaString ?: return emptyList()
        return try {
            val json = JSONObject(schemaStr)
            val reqArray = json.optJSONArray("required")
            val requiredSet = mutableSetOf<String>()
            if (reqArray != null) {
                for (i in 0 until reqArray.length()) {
                    requiredSet.add(reqArray.optString(i))
                }
            }
            val propsObj = json.optJSONObject("properties") ?: return emptyList()
            val list = mutableListOf<McpToolParamInfo>()
            val keys = propsObj.keys()
            while (keys.hasNext()) {
                val key = keys.next()
                val prop = propsObj.optJSONObject(key)
                if (prop != null) {
                    val type = prop.optString("type", "any")
                    val desc = prop.optString("description", "")
                    val defVal = if (prop.has("default") && !prop.isNull("default")) prop.opt("default")?.toString() else null
                    list.add(
                        McpToolParamInfo(
                            name = key,
                            type = type,
                            description = desc,
                            isRequired = requiredSet.contains(key),
                            defaultValue = defVal
                        )
                    )
                }
            }
            list.sortedWith(compareBy({ !it.isRequired }, { it.name }))
        } catch (_: Exception) {
            emptyList()
        }
    }
}

enum class McpServerHealthKind {
    READY,
    PENDING,
    NEEDS_AUTH,
    DISABLED,
    DISABLED_BY_ADMIN,
    ERROR
}

@Serializable
data class McpServerState(
    val spec: McpServerSpec = McpServerSpec(),
    val status: String = "",
    val error: String? = null,
    val tools: List<McpToolDefinition>? = null,
    val serverInfo: McpServerInfoDetail? = null,
    val instructions: String? = null,
    val toolErrors: List<String>? = null,
    val authUrl: String? = null,
    val hasAuthToken: Boolean? = null,
    val needsPluginSignIn: Boolean? = null
) {
    val isDisabledByAdmin: Boolean
        get() = status.uppercase().contains("DISABLED_BY_ADMIN")

    val isDisabled: Boolean
        get() {
            val upper = status.uppercase()
            return spec.disabled || upper.contains("STOPPED") || upper == "MCP_SERVER_STATUS_DISABLED"
        }

    val isPending: Boolean
        get() {
            val upper = status.uppercase()
            return upper.contains("PENDING") || upper.contains("STARTING")
        }

    val needsAuthentication: Boolean
        get() = needsPluginSignIn == true || !authUrl.isNullOrBlank()

    val canToggle: Boolean
        get() = !spec.isPluginManaged && !isDisabledByAdmin

    val primaryErrorText: String?
        get() {
            val direct = error?.trim().orEmpty()
            if (direct.isNotEmpty()) return direct
            return toolErrors?.firstOrNull { it.isNotBlank() }?.trim()
        }

    val healthKind: McpServerHealthKind
        get() {
            if (isDisabledByAdmin) return McpServerHealthKind.DISABLED_BY_ADMIN
            if (isDisabled) return McpServerHealthKind.DISABLED
            val upper = status.uppercase()
            if (upper.contains("READY") || upper.contains("CONNECTED")) return McpServerHealthKind.READY
            if (isPending) return McpServerHealthKind.PENDING
            if (needsAuthentication) return McpServerHealthKind.NEEDS_AUTH
            if (upper.contains("ERROR") || primaryErrorText != null) return McpServerHealthKind.ERROR
            return McpServerHealthKind.PENDING
        }

    val isReady: Boolean get() = healthKind == McpServerHealthKind.READY

    val statusTitle: String get() = when (healthKind) {
        McpServerHealthKind.READY -> "就绪".loc
        McpServerHealthKind.PENDING -> "连接中".loc
        McpServerHealthKind.NEEDS_AUTH -> "待登录".loc
        McpServerHealthKind.DISABLED -> "已停用".loc
        McpServerHealthKind.DISABLED_BY_ADMIN -> "管理员已禁用".loc
        McpServerHealthKind.ERROR -> "异常".loc
    }
    val toolCount: Int get() = tools?.size ?: 0
}

@Serializable
data class GetMcpServerStatesResponse(
    val states: List<McpServerState>? = null
)

@Serializable
data class SkillInfo(
    val name: String = "",
    val description: String? = null,
    val path: String? = null,
    val content: String? = null
) {
    val isBuiltin: Boolean get() = path?.contains("builtin") == true
    val locationCategory: String get() = when {
        isBuiltin -> "内置技能".loc
        path?.contains(".gemini/config") == true -> "用户技能".loc
        else -> "工作区技能".loc
    }
}

@Serializable
data class GetAllSkillsResponse(
    val skills: List<SkillInfo>? = null
)
