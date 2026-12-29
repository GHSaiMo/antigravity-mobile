package com.antigravity.mobile.data.service

import android.util.Log
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import java.net.URLEncoder
import java.time.Instant

data class DelegatedPairSessionResponse(
    val sessionId: String,
    val code: String,
    val uri: String,
    val webUrl: String,
    val hostName: String,
    val expiresAtMs: Long,
    val ttlSeconds: Int
)

data class DelegatedPairDeviceSummary(
    val deviceId: String,
    val deviceName: String,
    val platform: String,
    val e2eeReady: Boolean
)

data class DelegatedPairSessionOutcome(
    val sessionId: String,
    val status: String,
    val device: DelegatedPairDeviceSummary?,
    val revoked: Boolean
)

class DelegatedPairException(
    val errorCode: String,
    override val message: String,
    val retryable: Boolean = true
) : Exception(message)

private fun parseDelegatedError(statusCode: Int, bodyStr: String, isCreate: Boolean): DelegatedPairException {
    var code = ""
    var serverMsg = ""
    try {
        val obj = JSONObject(bodyStr)
        code = obj.optString("code", "").lowercase()
        serverMsg = obj.optString("error", "").ifBlank { obj.optString("message", "") }
    } catch (_: Exception) {
    }
    return when {
        code == "delegation_disabled" -> DelegatedPairException(
            code,
            "当前电脑主机已关闭手机端生成配对码功能（MGY_ALLOW_MOBILE_PAIR_DELEGATION=false）。".loc,
            retryable = false
        )
        code == "delegation_platform_forbidden" -> DelegatedPairException(
            code,
            "仅已配对的 iOS 或 Android 手机 App 支持生成配对码。".loc,
            retryable = false
        )
        code == "delegation_depth_exceeded" -> DelegatedPairException(
            code,
            "仅直接与电脑配对的主手机支持生成配对码。".loc,
            retryable = false
        )
        code == "too_many_pairing_sessions" || statusCode == 429 -> DelegatedPairException(
            "too_many_pairing_sessions",
            "生成配对码过于频繁，请 1 分钟后再试。".loc,
            retryable = true
        )
        code == "revoke_window_expired" -> DelegatedPairException(
            code,
            "已超过 10 分钟即时撤销时限，请在电脑终端运行 mgy devices 管理设备。".loc,
            retryable = false
        )
        statusCode == 404 && isCreate -> DelegatedPairException(
            "unsupported_gateway",
            "当前电脑端网关版本暂不支持手机生成配对码，请先在电脑终端运行 mgy update 升级网关。".loc,
            retryable = false
        )
        code == "session_not_found" || code == "session_not_paired" || statusCode == 404 -> DelegatedPairException(
            "session_not_found",
            "配对会话已失效或不存在。".loc,
            retryable = true
        )
        else -> DelegatedPairException(
            code.ifBlank { "http_$statusCode" },
            serverMsg.ifBlank { "HTTP $statusCode" },
            retryable = true
        )
    }
}

private fun parseIsoTimeMs(raw: String?, fallbackTtlSec: Int): Long {
    if (!raw.isNullOrBlank()) {
        try {
            return Instant.parse(raw.trim()).toEpochMilli()
        } catch (_: Exception) {
        }
    }
    return System.currentTimeMillis() + fallbackTtlSec.coerceAtLeast(30) * 1000L
}

internal suspend fun ApiClient.createDelegatedPairSessionImpl(): Result<DelegatedPairSessionResponse> =
    withContext(Dispatchers.IO) {
        val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
            ?: return@withContext Result.failure(
                DelegatedPairException("gateway_unavailable", "当前主机未连接，请待连接恢复后再试。".loc, retryable = true)
            )
        try {
            val endpoint = "$baseUrl/api/v1/auth/device-pair-session"
            val req = buildAuthorizedRequest(endpoint)
                .post("{}".toRequestBody(jsonMediaType))
                .build()
            client.newCall(req).await().use { resp ->
                val bodyStr = resp.body?.string().orEmpty()
                if (!resp.isSuccessful) {
                    return@withContext Result.failure(parseDelegatedError(resp.code, bodyStr, isCreate = true))
                }
                val obj = JSONObject(bodyStr)
                val ttl = obj.optInt("ttl_seconds", 180)
                val parsed = DelegatedPairSessionResponse(
                    sessionId = obj.optString("session_id", ""),
                    code = obj.optString("code", ""),
                    uri = obj.optString("uri", ""),
                    webUrl = obj.optString("web_url", ""),
                    hostName = obj.optString("host_name", ""),
                    expiresAtMs = parseIsoTimeMs(obj.optString("expires_at", ""), ttl),
                    ttlSeconds = ttl
                )
                if (parsed.sessionId.isBlank() || parsed.uri.isBlank()) {
                    return@withContext Result.failure(
                        DelegatedPairException("invalid_response", "网关返回数据异常".loc, retryable = true)
                    )
                }
                Result.success(parsed)
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            Log.w("ApiClient", "createDelegatedPairSession failed: ${e.message}")
            Result.failure(DelegatedPairException("network", e.message ?: "当前主机未连接，请待连接恢复后再试。".loc, retryable = true))
        }
    }

internal suspend fun ApiClient.pollDelegatedPairSessionImpl(sessionId: String): Result<DelegatedPairSessionOutcome> =
    withContext(Dispatchers.IO) {
        val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
            ?: return@withContext Result.failure(
                DelegatedPairException("gateway_unavailable", "当前主机未连接，请待连接恢复后再试。".loc, retryable = true)
            )
        try {
            val encoded = URLEncoder.encode(sessionId, "UTF-8")
            val endpoint = "$baseUrl/api/v1/auth/device-pair-session/$encoded"
            val req = buildAuthorizedRequest(endpoint).get().build()
            client.newCall(req).await().use { resp ->
                val bodyStr = resp.body?.string().orEmpty()
                if (!resp.isSuccessful) {
                    return@withContext Result.failure(parseDelegatedError(resp.code, bodyStr, isCreate = false))
                }
                val obj = JSONObject(bodyStr)
                val devObj = obj.optJSONObject("device")
                val dev = devObj?.let {
                    DelegatedPairDeviceSummary(
                        deviceId = it.optString("device_id", ""),
                        deviceName = it.optString("device_name", ""),
                        platform = it.optString("platform", ""),
                        e2eeReady = it.optBoolean("e2ee_ready", false)
                    )
                }
                Result.success(
                    DelegatedPairSessionOutcome(
                        sessionId = obj.optString("session_id", sessionId),
                        status = obj.optString("status", "pending"),
                        device = dev,
                        revoked = obj.optBoolean("revoked", false)
                    )
                )
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            Result.failure(DelegatedPairException("network", e.message ?: "network error", retryable = true))
        }
    }

internal suspend fun ApiClient.cancelDelegatedPairSessionImpl(sessionId: String) =
    withContext(Dispatchers.IO) {
        val baseUrl = currentBaseUrl?.trim()?.trimEnd('/') ?: return@withContext
        try {
            val encoded = URLEncoder.encode(sessionId, "UTF-8")
            val endpoint = "$baseUrl/api/v1/auth/device-pair-session/$encoded"
            val req = buildAuthorizedRequest(endpoint).delete().build()
            client.newCall(req).await().use { _ -> }
        } catch (_: Exception) {
        }
    }

internal suspend fun ApiClient.revokeDelegatedPairedDeviceImpl(sessionId: String): Result<Unit> =
    withContext(Dispatchers.IO) {
        val baseUrl = currentBaseUrl?.trim()?.trimEnd('/')
            ?: return@withContext Result.failure(
                DelegatedPairException("gateway_unavailable", "当前主机未连接，请待连接恢复后再试。".loc, retryable = true)
            )
        try {
            val encoded = URLEncoder.encode(sessionId, "UTF-8")
            val endpoint = "$baseUrl/api/v1/auth/device-pair-session/$encoded/revoke-device"
            val req = buildAuthorizedRequest(endpoint)
                .post("{}".toRequestBody(jsonMediaType))
                .build()
            client.newCall(req).await().use { resp ->
                val bodyStr = resp.body?.string().orEmpty()
                if (!resp.isSuccessful) {
                    return@withContext Result.failure(parseDelegatedError(resp.code, bodyStr, isCreate = false))
                }
                Result.success(Unit)
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            Result.failure(DelegatedPairException("network", e.message ?: "network error", retryable = true))
        }
    }
