package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.GuestShareState
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonNames
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.RequestBody.Companion.toRequestBody
import java.net.URLEncoder
import java.time.Instant
import java.util.UUID

sealed class GuestSharePatchResult {
    data class Updated(val share: GuestShareState) : GuestSharePatchResult()
    data class ElevatedConfirmationRequired(val permissionMode: String) : GuestSharePatchResult()
}

data class GuestShareRenewResult(
    val share: GuestShareState,
    val resetToStrict: Boolean
)

@Serializable
private data class GuestShareLookupEnvelope(
    val share: GuestShareState? = null
)

@OptIn(ExperimentalSerializationApi::class)
@Serializable
private data class GuestShareConflictBody(
    val error: String? = null,
    @JsonNames("permission_mode")
    val permissionMode: String? = null
)

@OptIn(ExperimentalSerializationApi::class)
@Serializable
private data class GuestShareRenewFlagBody(
    @JsonNames("reset_to_strict")
    val resetToStrict: Boolean = false
)

private val guestShareJsonMediaType = "application/json; charset=utf-8".toMediaType()

/**
 * Validates and percent-encodes a single URL path segment ID (rejecting blank, `.`, `..`,
 * path separators, and control characters so untrusted/malformed IDs cannot traverse routes).
 */
internal fun encodeSinglePathSegment(raw: String): String? {
    val clean = raw.trim()
    if (clean.isEmpty() ||
        clean == "." ||
        clean == ".." ||
        clean.contains('/') ||
        clean.contains('\\') ||
        clean.contains("..") ||
        clean.any { it.isISOControl() }
    ) {
        return null
    }
    return URLEncoder.encode(clean, "UTF-8").replace("+", "%20")
}

internal fun encodeGuestShareIdPathSegment(shareId: String): String? =
    encodeSinglePathSegment(shareId)

/**
 * In-memory offline Guest Share store backing Demo Mode (1:1 parity with iOS DemoGuestShareStore).
 */
object DemoGuestShareStore {
    private val lock = Any()
    private val byCascade = HashMap<String, GuestShareState>()

    fun shareFor(cascadeId: String): GuestShareState? = synchronized(lock) {
        byCascade[cascadeId]
    }

    fun create(
        cascadeId: String,
        fromStepIndex: Int,
        fromTurnNumber: Int,
        ttlSeconds: Int
    ): GuestShareState = synchronized(lock) {
        val clamped = ttlSeconds.coerceIn(300, 21600)
        val now = Instant.now()
        val exp = now.plusSeconds(clamped.toLong())
        val grace = exp.plusSeconds(12L * 3600L)
        val sid = "demo_" + UUID.randomUUID().toString().replace("-", "").take(8).lowercase()
        val share = GuestShareState(
            shareId = sid,
            cascadeId = cascadeId,
            fromStepIndex = fromStepIndex.coerceAtLeast(0),
            fromTurnNumber = fromTurnNumber.takeIf { it > 0 },
            mode = "collaborate",
            status = "active",
            permissionMode = "strict",
            shareUrl = "https://relay.multigravity.app/share#g=demo-$sid",
            expiresAt = exp.toString(),
            graceExpiresAt = grace.toString(),
            ttlSeconds = clamped,
            remainingSeconds = clamped,
            guestTurnCount = 0,
            maxGuestTurns = 30,
            activeConns = 1,
            relayWebDisabled = false,
            receivedAtMs = System.currentTimeMillis()
        )
        byCascade[cascadeId] = share
        DemoGateway.setDemoCascadePermission(cascadeId, "strict")
        share
    }

    fun setMode(
        shareId: String,
        mode: String,
        confirmElevated: Boolean,
        fallbackToStrict: Boolean
    ): GuestSharePatchResult = synchronized(lock) {
        val entry = byCascade.entries.firstOrNull { it.value.shareId == shareId }
            ?: return GuestSharePatchResult.Updated(GuestShareState(shareId = shareId, mode = mode))
        val cur = entry.value
        var nextPerm = cur.normalizedPermission
        if (mode == "collaborate" && (nextPerm == "auto" || nextPerm == "turbo")) {
            if (fallbackToStrict) {
                nextPerm = "strict"
                DemoGateway.setDemoCascadePermission(entry.key, "strict")
            } else if (!confirmElevated) {
                return GuestSharePatchResult.ElevatedConfirmationRequired(nextPerm)
            }
        }
        val updated = cur.copy(
            mode = if (mode == "readonly") "readonly" else "collaborate",
            permissionMode = nextPerm,
            receivedAtMs = System.currentTimeMillis()
        )
        byCascade[entry.key] = updated
        GuestSharePatchResult.Updated(updated)
    }

    fun renew(shareId: String, ttlSeconds: Int): GuestShareRenewResult = synchronized(lock) {
        val entry = byCascade.entries.firstOrNull { it.value.shareId == shareId }
            ?: return GuestShareRenewResult(GuestShareState(shareId = shareId), false)
        val cur = entry.value
        val wasElevated = cur.normalizedPermission == "auto" || cur.normalizedPermission == "turbo"
        val clamped = ttlSeconds.coerceIn(300, 21600)
        val now = Instant.now()
        val exp = now.plusSeconds(clamped.toLong())
        val grace = exp.plusSeconds(12L * 3600L)
        val updated = cur.copy(
            status = "active",
            permissionMode = "strict",
            expiresAt = exp.toString(),
            graceExpiresAt = grace.toString(),
            ttlSeconds = clamped,
            remainingSeconds = clamped,
            receivedAtMs = System.currentTimeMillis()
        )
        byCascade[entry.key] = updated
        DemoGateway.setDemoCascadePermission(entry.key, "strict")
        GuestShareRenewResult(updated, resetToStrict = wasElevated)
    }

    fun revoke(shareId: String) = synchronized(lock) {
        val entry = byCascade.entries.firstOrNull { it.value.shareId == shareId }
        if (entry != null) {
            byCascade.remove(entry.key)
        }
    }

    fun syncPermission(cascadeId: String, permissionMode: String) = synchronized(lock) {
        val cur = byCascade[cascadeId] ?: return
        byCascade[cascadeId] = cur.copy(
            permissionMode = permissionMode,
            receivedAtMs = System.currentTimeMillis()
        )
    }

    fun forceExpireForPreview(cascadeId: String): GuestShareState? = synchronized(lock) {
        val cur = byCascade[cascadeId] ?: return null
        val now = Instant.now()
        val expired = cur.copy(
            status = "expired",
            expiresAt = now.minusSeconds(10).toString(),
            graceExpiresAt = now.plusSeconds(12L * 3600L).toString(),
            remainingSeconds = 0,
            receivedAtMs = System.currentTimeMillis()
        )
        byCascade[cascadeId] = expired
        expired
    }
}

suspend fun ApiClient.fetchGuestShare(cascadeId: String): Result<GuestShareState?> = withContext(Dispatchers.IO) {
    if (DemoGateway.isEnabled || prefs.isDemoMode) {
        return@withContext Result.success(DemoGuestShareStore.shareFor(cascadeId))
    }
    val base = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val q = URLEncoder.encode(cascadeId.trim(), "UTF-8")
    try {
        val req = buildAuthorizedRequest("$base/api/v1/shares?cascade_id=$q").get().build()
        clientWithTimeoutSeconds(15L).newCall(req).await().use { resp ->
            val body = resp.body?.string().orEmpty()
            if (resp.code == 404) return@withContext Result.success(null)
            if (resp.isSuccessful) {
                val env = json.decodeFromString<GuestShareLookupEnvelope>(body)
                Result.success(env.share)
            } else {
                Result.failure(HttpStatusException(resp.code, "HTTP ${resp.code}: ${body.take(180)}"))
            }
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}

suspend fun ApiClient.createGuestShare(
    cascadeId: String,
    fromStepIndex: Int,
    fromTurnNumber: Int,
    ttlSeconds: Int
): Result<GuestShareState> = withContext(Dispatchers.IO) {
    if (DemoGateway.isEnabled || prefs.isDemoMode) {
        return@withContext Result.success(
            DemoGuestShareStore.create(cascadeId, fromStepIndex, fromTurnNumber, ttlSeconds)
        )
    }
    val base = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val payload = buildJsonObject {
        put("cascade_id", cascadeId.trim())
        put("from_step_index", fromStepIndex.coerceAtLeast(0))
        put("from_turn_number", fromTurnNumber.coerceAtLeast(0))
        put("ttl_seconds", ttlSeconds)
    }
    try {
        val req = buildAuthorizedRequest("$base/api/v1/shares")
            .post(payload.toString().toRequestBody(guestShareJsonMediaType))
            .build()
        clientWithTimeoutSeconds(20L).newCall(req).await().use { resp ->
            val body = resp.body?.string().orEmpty()
            if (resp.isSuccessful) {
                Result.success(json.decodeFromString<GuestShareState>(body))
            } else if (resp.code == 404) {
                Result.failure(IllegalStateException("当前电脑端网关版本暂不支持单对话分享，请升级 mgy 网关".loc))
            } else {
                val friendly = ApiClient.formatCloudflareTunnelOfflineError(resp.code, body)
                Result.failure(HttpStatusException(resp.code, friendly ?: "HTTP ${resp.code}: ${body.take(180)}"))
            }
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}

suspend fun ApiClient.updateGuestShareMode(
    shareId: String,
    mode: String,
    confirmElevatedPermission: Boolean = false,
    fallbackToStrict: Boolean = false
): Result<GuestSharePatchResult> = withContext(Dispatchers.IO) {
    if (DemoGateway.isEnabled || prefs.isDemoMode) {
        return@withContext Result.success(
            DemoGuestShareStore.setMode(shareId, mode, confirmElevatedPermission, fallbackToStrict)
        )
    }
    val base = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val encodedId = encodeGuestShareIdPathSegment(shareId)
        ?: return@withContext Result.failure(IllegalArgumentException("无效的分享 ID".loc))
    val payload = buildJsonObject {
        put("mode", mode)
        put("confirm_elevated_permission", confirmElevatedPermission)
        put("fallback_to_strict", fallbackToStrict)
    }
    try {
        val req = buildAuthorizedRequest("$base/api/v1/shares/$encodedId")
            .patch(payload.toString().toRequestBody(guestShareJsonMediaType))
            .build()
        clientWithTimeoutSeconds(15L).newCall(req).await().use { resp ->
            val body = resp.body?.string().orEmpty()
            if (resp.code == 409) {
                val conflict = runCatching { json.decodeFromString<GuestShareConflictBody>(body) }.getOrNull()
                if (conflict?.error == "elevated_permission_confirmation_required") {
                    return@withContext Result.success(
                        GuestSharePatchResult.ElevatedConfirmationRequired(conflict.permissionMode ?: "auto")
                    )
                }
            }
            if (resp.isSuccessful) {
                Result.success(GuestSharePatchResult.Updated(json.decodeFromString<GuestShareState>(body)))
            } else {
                val friendly = ApiClient.formatCloudflareTunnelOfflineError(resp.code, body)
                Result.failure(HttpStatusException(resp.code, friendly ?: "HTTP ${resp.code}: ${body.take(180)}"))
            }
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}

suspend fun ApiClient.renewGuestShare(
    shareId: String,
    ttlSeconds: Int = 7200
): Result<GuestShareRenewResult> = withContext(Dispatchers.IO) {
    if (DemoGateway.isEnabled || prefs.isDemoMode) {
        return@withContext Result.success(DemoGuestShareStore.renew(shareId, ttlSeconds))
    }
    val base = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val encodedId = encodeGuestShareIdPathSegment(shareId)
        ?: return@withContext Result.failure(IllegalArgumentException("无效的分享 ID".loc))
    val payload = buildJsonObject {
        put("ttl_seconds", ttlSeconds)
    }
    try {
        val req = buildAuthorizedRequest("$base/api/v1/shares/$encodedId/renew")
            .post(payload.toString().toRequestBody(guestShareJsonMediaType))
            .build()
        clientWithTimeoutSeconds(15L).newCall(req).await().use { resp ->
            val body = resp.body?.string().orEmpty()
            if (resp.isSuccessful) {
                val share = json.decodeFromString<GuestShareState>(body)
                val flag = runCatching { json.decodeFromString<GuestShareRenewFlagBody>(body) }.getOrNull()
                Result.success(GuestShareRenewResult(share = share, resetToStrict = flag?.resetToStrict == true))
            } else {
                val friendly = ApiClient.formatCloudflareTunnelOfflineError(resp.code, body)
                Result.failure(HttpStatusException(resp.code, friendly ?: "HTTP ${resp.code}: ${body.take(180)}"))
            }
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}

suspend fun ApiClient.revokeGuestShare(shareId: String): Result<Unit> = withContext(Dispatchers.IO) {
    if (DemoGateway.isEnabled || prefs.isDemoMode) {
        DemoGuestShareStore.revoke(shareId)
        return@withContext Result.success(Unit)
    }
    val base = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val encodedId = encodeGuestShareIdPathSegment(shareId)
        ?: return@withContext Result.failure(IllegalArgumentException("无效的分享 ID".loc))
    try {
        val req = buildAuthorizedRequest("$base/api/v1/shares/$encodedId")
            .delete()
            .build()
        clientWithTimeoutSeconds(15L).newCall(req).await().use { resp ->
            val body = resp.body?.string().orEmpty()
            if (resp.isSuccessful || resp.code == 404) {
                Result.success(Unit)
            } else {
                val friendly = ApiClient.formatCloudflareTunnelOfflineError(resp.code, body)
                Result.failure(HttpStatusException(resp.code, friendly ?: "HTTP ${resp.code}: ${body.take(180)}"))
            }
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}
