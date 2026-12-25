package com.antigravity.mobile.data.model

import com.antigravity.mobile.data.service.JsonConfig
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject

@Serializable
data class InteractionOption(
    val id: String = "",
    val text: String = "",
    val scope: Int? = null,
    val isDeny: Boolean = false,
    @SerialName("is_default") val isDefault: Boolean = false
)

@Serializable
data class InteractionQuestion(
    val question: String = "",
    val isMultiSelect: Boolean = false,
    val options: List<InteractionOption> = emptyList(),
    val defaultOptionId: String? = null,
    val hasWriteIn: Boolean = false,
    val writeInLabel: String? = null,
    val writeInPlaceholder: String? = null
)

@Serializable
data class QuestionResponse(
    val questionIndex: Int = 0,
    val selectedOptionIds: List<String> = emptyList(),
    val writeInResponse: String? = null,
    val skipped: Boolean = false
)

@Serializable
data class PermissionGrantDetails(
    val protocol: String = "PERMISSION_GRANTS_V2",
    val binary: String = "",
    val action: String = "",
    val org: String? = null,
    val repo: String? = null,
    val branch: String? = null,
    val pr: String? = null,
    val path: String? = null,
    val ref: String? = null,
    val rawScope: String? = null
)

@Serializable
data class WorkflowApprovalDetails(
    val description: String? = null,
    val script: String? = null,
    val scriptPath: String? = null,
    val estimatedPhases: List<String>? = null,
    val maxConcurrency: Int? = null
)

@Serializable
data class ApprovalPreviewDetails(
    val riskLevel: String = "low",
    val riskReasons: List<String> = emptyList(),
    val displayPath: String? = null,
    val cwd: String? = null,
    val addedLines: Int = 0,
    val removedLines: Int = 0,
    val isNewFile: Boolean = false,
    val diffPreview: String? = null,
    val diffTruncated: Boolean = false
)

@Serializable
data class PendingInteraction(
    val type: String = "", // "permission", "ask_question", "file_permission", "run_command", "send_command_input", ...
    val trajectoryId: String = "",
    val sourceCascadeId: String? = null,
    val sourceRole: String? = null,
    val stepIndex: Int = 0,
    val title: String = "",
    val target: String? = null,
    val toolArguments: String? = null,
    val action: String? = null,
    val description: String? = null,
    val permissionGrant: PermissionGrantDetails? = null,
    val workflowApproval: WorkflowApprovalDetails? = null,
    val approvalPreview: ApprovalPreviewDetails? = null,
    val options: List<InteractionOption> = emptyList(),
    val isMultiSelect: Boolean = false,
    val defaultOptionId: String? = null,
    val hasWriteIn: Boolean = false,
    val writeInLabel: String? = null,
    val writeInPlaceholder: String? = null,
    val questions: List<InteractionQuestion>? = null,
    // Backward compatibility aliases
    val prompt: String? = null,
    val command: String? = null,
    val reason: String? = null
) {
    /**
     * True for interactive steps that require answering questions, reviewing workflow scripts,
     * or filling forms inside the app — never safe for lock-screen quick Allow/Deny buttons.
     */
    val requiresInAppReview: Boolean
        get() = when (type.trim().lowercase()) {
            "ask_question", "workflow_approval", "elicitation" -> true
            else -> !questions.isNullOrEmpty()
        }

    /** True for genuine high-risk approval previews (ask_question never escalates to high-risk). */
    val isHighRiskApproval: Boolean
        get() = approvalPreview?.riskLevel.equals("high", ignoreCase = true) &&
            !type.equals("ask_question", ignoreCase = true)

    /** Best concise text for notification/Live Activity subtitle fallback. */
    val notificationSummaryText: String?
        get() = title.trim().takeIf { it.isNotEmpty() }
            ?: prompt?.trim()?.takeIf { it.isNotEmpty() }
            ?: target?.trim()?.takeIf { it.isNotEmpty() }
}

@Serializable
data class InteractionSubmitRequest(
    val cascadeId: String,
    val sourceCascadeId: String? = null,
    val trajectoryId: String = "",
    val stepIndex: Int = 0,
    val expectedStepIndex: Int? = null,
    val type: String = "",
    val optionId: String? = null,
    val scope: Int = 1,
    val allow: Boolean = true,
    val writeInResponse: String = "",
    val skipped: Boolean = false,
    val target: String? = null,
    val questionResponses: List<QuestionResponse>? = null
) {
    /**
     * Encodes to JSON while omitting `"expectedStepIndex"` / `"sourceCascadeId"` whenever null/blank
     * (even under [JsonConfig.instance] with `encodeDefaults = true`), keeping 100% wire compatibility
     * with older gateways.
     */
    internal fun toWireJson(json: Json = JsonConfig.instance): String {
        val obj = json.encodeToJsonElement(serializer(), this).jsonObject
        val omitExpected = expectedStepIndex == null
        val omitSource = sourceCascadeId.isNullOrBlank()
        val wireObj = if (!omitExpected && !omitSource) {
            obj
        } else {
            JsonObject(
                obj.filterKeys { key ->
                    !(omitExpected && key == "expectedStepIndex") &&
                        !(omitSource && key == "sourceCascadeId")
                }
            )
        }
        return json.encodeToString(JsonObject.serializer(), wireObj)
    }
}

@Deprecated("Use InteractionSubmitRequest instead")
@Serializable
data class InteractionRespondRequest(
    @SerialName("cascade_id") val cascadeId: String,
    @SerialName("step_index") val stepIndex: Int = 0,
    @SerialName("response_type") val responseType: String = "",
    @SerialName("selected_option_id") val selectedOptionId: String? = null,
    @SerialName("confirmed") val confirmed: Boolean? = null,
    @SerialName("custom_text") val customText: String? = null
)
