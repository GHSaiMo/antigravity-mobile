package com.antigravity.mobile.data.model

import androidx.compose.runtime.Immutable
import kotlinx.serialization.Serializable
import java.security.MessageDigest

/**
 * Lightweight content-addressed reference to a file or image uploaded via `POST /api/v1/attachments`.
 * Wire-compatible 1:1 with Go `internal/proxy/drafts.go` (`DraftAttachment`).
 */
@Immutable
@Serializable
data class RoamingDraftAttachment(
    val attachmentId: String,
    val kind: String = "",
    val filename: String = "",
    val mimeType: String = "",
    val sizeBytes: Long = 0L,
    val sha256: String = "",
    val gatewayPath: String = "",
    val estimatedTokens: Int = 0,
    val addedAtMs: Long = 0L,
    val addedByDeviceId: String = ""
) {
    val isImage: Boolean
        get() {
            val baseMime = com.antigravity.mobile.data.service.AttachmentRules.normalizeBaseMime(mimeType)
            val ext = com.antigravity.mobile.data.service.AttachmentRules.extractLowerExtension(filename)
            // Intentionally exclude SVG and non-raster `image/*` formats (e.g. DWG/DXF/PSD) from inline image classification.
            if (ext in com.antigravity.mobile.data.service.AttachmentRules.NON_RASTER_IMAGE_EXTENSIONS) return false
            if (com.antigravity.mobile.data.service.AttachmentRules.isNonRasterImageMime(baseMime, filename)) return false
            return kind.equals("image", ignoreCase = true) ||
                com.antigravity.mobile.data.service.AttachmentRules.isRasterImage(baseMime, filename)
        }

    fun dedupKey(): String {
        val cleanSha = sha256.trim().lowercase()
        return if (cleanSha.isNotEmpty()) "sha:$cleanSha" else "id:${attachmentId.trim().lowercase()}"
    }
}

/**
 * Optional Desktop Web Lexical editor JSON sidecar bound to `baseTextHash`.
 * Wire-compatible with Go `DraftRichText`.
 */
@Immutable
@Serializable
data class RoamingDraftRichText(
    val format: String = "lexical-v1",
    val baseTextHash: String = "",
    val payloadJson: String = ""
)

/**
 * Cross-device roaming draft persisted on the Gateway/Hub (`/gateway/drafts`).
 * Wire-compatible 1:1 with Go `RoamingDraft`.
 */
@Immutable
@Serializable
data class RoamingDraft(
    val scopeKey: String,
    val rev: Long = 0L,
    val globalRev: Long = 0L,
    val text: String = "",
    val textHash: String = "",
    val richText: RoamingDraftRichText? = null,
    val attachments: List<RoamingDraftAttachment> = emptyList(),
    val removedAttachmentIds: List<String> = emptyList(),
    val workspaceUri: String = "",
    val workspaceName: String = "",
    val title: String = "",
    val updatedAtMs: Long = 0L,
    val updatedByDeviceId: String = "",
    val updatedByDeviceLabel: String = "",
    val deleted: Boolean = false,
    val deletedReason: String = "",
    val sentTextHash: String = "",
    val sentAttachmentIds: List<String> = emptyList()
)

/**
 * Real-time change notification carried inside `/gateway/events` WebSocket `type == "drafts_changed"` frames.
 * Wire-compatible 1:1 with Go `DraftChangeEvent`.
 */
@Immutable
@Serializable
data class DraftChangeEvent(
    val scopeKey: String = "",
    val rev: Long = 0L,
    val globalRev: Long = 0L,
    val updatedAtMs: Long = 0L,
    val updatedByDeviceId: String = "",
    val updatedByDeviceLabel: String = "",
    val deleted: Boolean = false,
    val deletedReason: String = "",
    val sentTextHash: String = "",
    val sentAttachmentIds: List<String> = emptyList()
)

/** Response of `GET /gateway/drafts` (full or incremental `?sinceRev=`). */
@Serializable
data class DraftListResponse(
    val globalRev: Long = 0L,
    val serverTimeMs: Long = 0L,
    val cloudDraftSend: Boolean = false,
    val btwMediaAttachmentIds: Boolean = false,
    val drafts: Map<String, RoamingDraft> = emptyMap()
)

/** Response of `GET /gateway/drafts?scopeKey=...`. */
@Serializable
data class DraftSingleResponse(
    val globalRev: Long = 0L,
    val serverTimeMs: Long = 0L,
    val cloudDraftSend: Boolean = false,
    val btwMediaAttachmentIds: Boolean = false,
    val draft: RoamingDraft? = null
)

/** Request body for `PUT /gateway/drafts`. */
@Serializable
data class DraftPutRequest(
    val scopeKey: String,
    val baseRev: Long = 0L,
    val deviceId: String = "",
    val deviceLabel: String = "",
    val text: String = "",
    val richText: RoamingDraftRichText? = null,
    val attachments: List<RoamingDraftAttachment> = emptyList(),
    val removedAttachmentIds: List<String> = emptyList(),
    val workspaceUri: String = "",
    val workspaceName: String = "",
    val title: String = "",
    val force: Boolean = false,
    val clear: Boolean = false,
    val reason: String = ""
)

/**
 * Response of `PUT /gateway/drafts` and `DELETE /gateway/drafts`.
 * Handles both HTTP 200 (`ok` | `merged` | `superseded_by_sent`) and HTTP 409 (`conflict` with `serverDraft` + `mergedAttachments`).
 */
@Serializable
data class DraftPutResponse(
    val status: String = "",
    val error: String? = null,
    val globalRev: Long = 0L,
    val cloudDraftSend: Boolean = false,
    val btwMediaAttachmentIds: Boolean = false,
    val draft: RoamingDraft? = null,
    val serverDraft: RoamingDraft? = null,
    val mergedAttachments: List<RoamingDraftAttachment> = emptyList()
) {
    val isConflict: Boolean get() = status.equals("conflict", ignoreCase = true) || error == "draft_conflict"
    val isSupersededBySent: Boolean get() = status.equals("superseded_by_sent", ignoreCase = true)
    val isMerged: Boolean get() = status.equals("merged", ignoreCase = true)
}

/**
 * Persisted roaming metadata aligned by index/sha256 with locally stored `draft_images`.
 */
@Serializable
data class PersistedDraftImageMeta(
    val attachmentId: String? = null,
    val sha256: String = "",
    val filename: String = "",
    val mimeType: String = "image/jpeg",
    val sizeBytes: Long = 0L,
    val gatewayPath: String = "",
    val estimatedTokens: Int = 0,
    val isThumbOnly: Boolean = false
)

/**
 * Non-blocking conflict state surfaced to `ChatScreen` when concurrent cross-device edits diverge
 * or a remote update arrives while the user is actively typing in a dirty composer.
 */
@Immutable
data class DraftConflictState(
    val scopeKey: String,
    val localCascadeId: String,
    val localText: String,
    val localAttachments: List<RoamingDraftAttachment> = emptyList(),
    val serverDraft: RoamingDraft,
    val mergedAttachments: List<RoamingDraftAttachment> = emptyList(),
    val sourceDeviceLabel: String = serverDraft.updatedByDeviceLabel.trim()
)

object DraftSyncHelpers {
    const val HOME_DRAFT_LOCAL_ID = "local_draft_new_home"
    const val MAX_DRAFT_ATTACHMENTS = 24
    /** Mirrors Go Gateway `maxDraftTextBytes` (`internal/proxy/drafts.go`: 512 KB UTF-8). */
    const val MAX_ROAMING_DRAFT_TEXT_BYTES = 512 * 1024

    fun isWithinRoamingDraftTextLimit(text: String): Boolean =
        text.toByteArray(Charsets.UTF_8).size <= MAX_ROAMING_DRAFT_TEXT_BYTES
    private val SAFE_LOCAL_DRAFT_REGEX = Regex("^local_draft_[A-Za-z0-9_-]{1,120}$")
    private val SAFE_PROJECT_SUFFIX_REGEX = Regex("^[A-Za-z0-9_-]{1,100}$")

    fun sha256Hex(bytes: ByteArray): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(bytes)
        val sb = StringBuilder(digest.size * 2)
        for (b in digest) {
            val v = b.toInt() and 0xFF
            sb.append(Character.forDigit(v ushr 4, 16))
            sb.append(Character.forDigit(v and 0x0F, 16))
        }
        return sb.toString()
    }

    /** Mirrors `hashDraftText` in `internal/proxy/drafts.go` (first 16 bytes of SHA-256 as 32 lowercase hex chars). */
    fun textHash(text: String): String =
        sha256Hex(text.toByteArray(Charsets.UTF_8)).take(32)

    fun shortStableHash(raw: String): String =
        sha256Hex(raw.toByteArray(Charsets.UTF_8)).take(16)

    /**
     * Maps a Gateway roaming `scopeKey` to a Navigation-safe local Android cascadeId / draft ID.
     */
    fun localIdForScopeKey(scopeKey: String): String? {
        val k = scopeKey.trim()
        if (k.isEmpty()) return null
        return when {
            k.startsWith("conv:") && k.length > 5 -> k.removePrefix("conv:")
            k == "new:home" -> HOME_DRAFT_LOCAL_ID
            k.startsWith("session:") && k.length > 8 -> {
                val raw = k.removePrefix("session:")
                if (SAFE_LOCAL_DRAFT_REGEX.matches(raw)) raw else "local_draft_s_${shortStableHash(raw)}"
            }
            k.startsWith("new:project:") && k.length > 12 -> {
                val raw = k.removePrefix("new:project:")
                if (SAFE_PROJECT_SUFFIX_REGEX.matches(raw)) "local_draft_p_$raw" else "local_draft_p_${shortStableHash(raw)}"
            }
            else -> null
        }
    }

    /**
     * Maps an Android local cascadeId (or `LocalDraftSession.id`) to a Gateway `scopeKey`.
     */
    fun scopeKeyForLocalId(localId: String, remoteScopeKey: String? = null): String? {
        val id = localId.trim()
        if (id.isEmpty()) return null
        val explicit = remoteScopeKey?.trim().orEmpty()
        if (explicit.isNotEmpty() && isValidScopeKey(explicit)) {
            return explicit
        }
        return when {
            id == "new:home" || id == HOME_DRAFT_LOCAL_ID -> "new:home"
            id.startsWith("local_draft_p_") -> {
                val suffix = id.removePrefix("local_draft_p_")
                if (suffix.isNotEmpty()) "new:project:$suffix" else null
            }
            id.startsWith("draft_project_") -> {
                val suffix = id.removePrefix("draft_project_")
                if (suffix.isNotEmpty()) "new:project:$suffix" else null
            }
            id.startsWith("local_draft_s_") -> {
                val suffix = id.removePrefix("local_draft_s_")
                if (suffix.isNotEmpty()) "session:$suffix" else null
            }
            id.startsWith("local_draft_") || id.startsWith("draft_") -> "session:$id"
            else -> "conv:$id"
        }
    }

    fun isValidScopeKey(raw: String): Boolean {
        val k = raw.trim()
        if (k.isEmpty() || k.length > 256) return false
        if (k.any { it.code < 0x20 || it.code == 0x7F }) return false
        return (k.startsWith("conv:") && k.length > 5) ||
            k == "new:home" ||
            (k.startsWith("new:project:") && k.length > 12) ||
            (k.startsWith("session:") && k.length > 8)
    }

    /**
     * Deterministic OR-Set union of attachments matching Go `mergeDraftAttachmentsORSet`:
     * keeps server attachments not explicitly removed by client, adds client attachments not
     * explicitly removed on server, deduplicated by content sha256 or attachmentId.
     */
    fun mergeAttachmentsORSet(
        serverAtts: List<RoamingDraftAttachment>,
        serverRemoved: List<String>,
        clientAtts: List<RoamingDraftAttachment>,
        clientRemoved: List<String>
    ): List<RoamingDraftAttachment> {
        val clientRemSet = clientRemoved.map { it.trim().lowercase() }.toSet()
        val serverRemSet = serverRemoved.map { it.trim().lowercase() }.toSet()
        val seen = LinkedHashSet<String>()
        val merged = mutableListOf<RoamingDraftAttachment>()

        fun addIfAllowed(att: RoamingDraftAttachment, blocked: Set<String>) {
            val id = att.attachmentId.trim().lowercase()
            if (id.isEmpty() || id in blocked) return
            val key = att.dedupKey()
            if (seen.add(key) && merged.size < MAX_DRAFT_ATTACHMENTS) {
                merged.add(att)
            }
        }

        for (a in serverAtts) addIfAllowed(a, clientRemSet)
        for (a in clientAtts) addIfAllowed(a, serverRemSet)
        return merged
    }

    /**
     * Combines diverging local and remote draft text with the canonical `\n\n---\n\n` divider
     * (matching Gateway / Desktop Web / Web PWA / iOS conflict merge behavior).
     */
    fun mergeConflictText(localText: String, remoteText: String): String {
        val localTrim = localText.trim()
        val remoteTrim = remoteText.trim()
        return when {
            localTrim.isEmpty() -> remoteText
            remoteTrim.isEmpty() -> localText
            localText == remoteText || localTrim == remoteTrim -> localText
            localText.startsWith(remoteText) -> localText
            remoteText.startsWith(localText) -> remoteText
            else -> "${localText.trimEnd()}\n\n---\n\n${remoteText.trimStart()}"
        }
    }

    fun formatAttachmentLine(att: RoamingDraftAttachment): String? {
        val path = att.gatewayPath.trim()
        if (path.isEmpty()) return null
        val ext = att.filename.substringAfterLast('.', "").lowercase().ifBlank {
            att.kind.lowercase().ifBlank { "file" }
        }
        val size = formatHumanSize(att.sizeBytes)
        return "- $path ($ext, $size)"
    }

    private fun formatHumanSize(bytes: Long): String = when {
        bytes >= 1L shl 20 -> String.format(java.util.Locale.US, "%.1f MB", bytes.toDouble() / (1L shl 20))
        bytes >= 1L shl 10 -> String.format(java.util.Locale.US, "%.0f KB", bytes.toDouble() / (1L shl 10))
        else -> "$bytes B"
    }
}
