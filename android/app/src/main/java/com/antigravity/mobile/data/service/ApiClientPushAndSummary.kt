package com.antigravity.mobile.data.service

import com.antigravity.mobile.ui.util.loc
import android.content.Context
import android.os.Build
import android.util.Base64
import android.util.Log
import com.antigravity.mobile.data.model.*
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.*
import okhttp3.Cache
import okhttp3.CacheControl
import okhttp3.Call
import okhttp3.Callback
import okhttp3.ConnectionPool
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okio.source
import java.io.File
import java.io.IOException
import java.net.URLDecoder
import java.net.URLEncoder
import java.time.Instant
import java.util.concurrent.TimeUnit
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

import com.antigravity.mobile.data.service.ApiClient.*
import com.antigravity.mobile.data.service.ApiClient.Companion.IMAGE_PREVIEW_FULL
import com.antigravity.mobile.data.service.ApiClient.Companion.IMAGE_PREVIEW_THUMB
import com.antigravity.mobile.data.service.ApiClient.Companion.LARGE_PAYLOAD_TIMEOUT_BYTE_THRESHOLD
import com.antigravity.mobile.data.service.ApiClient.Companion.MAX_MESSAGES_ETAG_ENTRIES
import com.antigravity.mobile.data.service.ApiClient.Companion.SEND_MESSAGE_DEFAULT_TIMEOUT_SECONDS
import com.antigravity.mobile.data.service.ApiClient.Companion.SEND_MESSAGE_MEDIA_TIMEOUT_SECONDS
import com.antigravity.mobile.data.service.ApiClient.Companion.buildMediaRawUrl
import com.antigravity.mobile.data.service.ApiClient.Companion.formatCloudflareTunnelOfflineError
import com.antigravity.mobile.data.service.ApiClient.Companion.getOrCreateSharedHttpCache
import com.antigravity.mobile.data.service.ApiClient.Companion.isConfiguredGatewayOrigin
import com.antigravity.mobile.data.service.ApiClient.Companion.isLegacyDeliveryStrategyUnsupportedError
import com.antigravity.mobile.data.service.ApiClient.Companion.mediaCacheKey
import com.antigravity.mobile.data.service.ApiClient.Companion.normalizeMediaCascadeId
import com.antigravity.mobile.data.service.ApiClient.Companion.resolveSendMessageTimeoutSeconds
import com.antigravity.mobile.data.service.ApiClient.Companion.stripFileSchemeForGateway
import com.antigravity.mobile.data.service.ApiClient.Companion.stripImagePreview
import com.antigravity.mobile.data.service.ApiClient.Companion.withImagePreview

internal fun ApiClient.buildContextRequestImpl(
    url: String,
    context: GatewayRequestContext
) : Request.Builder {
    val builder = Request.Builder()
        .url(url)
        .header("Accept-Language", DeviceTitleTargetLanguage.current().bcp47Tag)
        .tag(E2eeContextTag::class.java, E2eeContextTag(context))
    context.deviceToken?.trim()?.takeIf { it.isNotEmpty() }?.let { tok ->
        builder.header("Authorization", "Bearer $tok")
        builder.header("x-device-token", tok)
    }
    return builder
}


internal fun ApiClient.candidateUrlsForImpl(
    context: GatewayRequestContext
) : List<String> =
    context.candidateUrls(
        isCellular = isAvoidLanNow(),
        allowVpnLan = connectionManager?.isVpnActive == true,
        verifiedLanCheck = { url -> connectionManager?.isVerifiedLanEndpoint(url) == true }
    )

/**
 * Registers the device push token (FCM / remote push) with the active gateway (or fans out across all paired gateways).
 */

internal suspend fun ApiClient.registerPushTokenImpl(
    token: String,
    platform: String
) : Result<Unit> = withContext(Dispatchers.IO) {
    val store = GatewayProfileStore.sharedOrNull()
    if (store != null && store.profiles.isNotEmpty()) {
        syncPushTokenToAllGateways(token, platform)
        return@withContext Result.success(Unit)
    }
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val url = "$baseUrl/api/v1/device/push-token"
    val systemNotifEnabled = PushPermissionSyncPolicy.isSystemNotificationsEnabled(context)
    val effectiveNotifEnabled = PushPermissionSyncPolicy.effectiveNotificationsEnabled(
        userPreference = prefs.enablePushNotifications,
        systemNotificationsEnabled = systemNotifEnabled
    )
    val effectiveLiveEnabled = PushPermissionSyncPolicy.effectiveLiveActivitiesEnabled(
        userPreference = prefs.enableLiveActivities,
        systemNotificationsEnabled = systemNotifEnabled
    )
    val payload = buildJsonObject {
        put("platform", platform)
        put("token", token)
        put("fcm_token", token)
        put("lang", currentPushLangCode())
        put("notifications_enabled", effectiveNotifEnabled)
        put("live_activities_enabled", effectiveLiveEnabled)
        put("sound_complete", NotificationSoundOption.wireSoundId(AlertSoundCategory.COMPLETE, prefs.notificationCompleteSound))
        put("sound_action", NotificationSoundOption.wireSoundId(AlertSoundCategory.ACTION, prefs.notificationActionSound))
        put("sound_error", NotificationSoundOption.wireSoundId(AlertSoundCategory.ERROR, prefs.notificationErrorSound))
        prefs.deviceId?.let { put("device_id", it) }
    }

    try {
        val req = buildAuthorizedRequest(url)
            .post(payload.toString().toRequestBody(jsonMediaType))
            .build()

        client.newCall(req).await().use { response ->
            if (!response.isSuccessful) {
                return@withContext Result.failure(RuntimeException("注册推送 Token 失败 (%d)".loc(response.code)))
            }
            Result.success(Unit)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Log.w("ApiClient", "registerPushToken error: ${e.message}")
        Result.failure(e)
    }
}


internal suspend fun ApiClient.syncPushTokenToAllGatewaysImpl(
    fcmToken: String,
    platform: String
) = withContext(Dispatchers.IO) {
    val cleanToken = fcmToken.trim()
    if (cleanToken.isEmpty()) return@withContext
    val store = GatewayProfileStore.getOrCreate(context, prefs)
    val contexts = store.allRequestContexts()
    if (contexts.isEmpty()) return@withContext
    val showLabel = contexts.size > 1
    for (ctx in contexts) {
        registerPushTokenForContext(
            fcmToken = cleanToken,
            context = ctx,
            showGatewayLabel = showLabel,
            gatewayLabel = ctx.displayName,
            platform = platform
        )
    }
}


internal suspend fun ApiClient.registerPushTokenForContextImpl(
    fcmToken: String,
    context: GatewayRequestContext,
    showGatewayLabel: Boolean,
    gatewayLabel: String,
    platform: String
) : Result<Unit> = withContext(Dispatchers.IO) {
    val candidates = candidateUrlsFor(context)
    if (candidates.isEmpty()) return@withContext Result.failure(IllegalStateException("No gateway URL"))
    val systemNotifEnabled = PushPermissionSyncPolicy.isSystemNotificationsEnabled(this@registerPushTokenForContextImpl.context)
    val effectiveNotifEnabled = PushPermissionSyncPolicy.effectiveNotificationsEnabled(
        userPreference = prefs.enablePushNotifications,
        systemNotificationsEnabled = systemNotifEnabled
    )
    val effectiveLiveEnabled = PushPermissionSyncPolicy.effectiveLiveActivitiesEnabled(
        userPreference = prefs.enableLiveActivities,
        systemNotificationsEnabled = systemNotifEnabled
    )
    val payload = buildJsonObject {
        put("platform", platform)
        put("token", fcmToken)
        put("fcm_token", fcmToken)
        put("lang", currentPushLangCode())
        put("show_gateway_label", showGatewayLabel)
        put("gateway_label", gatewayLabel)
        put("notifications_enabled", effectiveNotifEnabled)
        put("live_activities_enabled", effectiveLiveEnabled)
        put("sound_complete", NotificationSoundOption.wireSoundId(AlertSoundCategory.COMPLETE, prefs.notificationCompleteSound))
        put("sound_action", NotificationSoundOption.wireSoundId(AlertSoundCategory.ACTION, prefs.notificationActionSound))
        put("sound_error", NotificationSoundOption.wireSoundId(AlertSoundCategory.ERROR, prefs.notificationErrorSound))
        context.deviceId?.takeIf { it.isNotBlank() }?.let { put("device_id", it) }
    }.toString()

    var lastErr: Exception? = null
    for (base in candidates) {
        try {
            val req = buildContextRequest("$base/api/v1/device/push-token", context)
                .post(payload.toRequestBody(jsonMediaType))
                .build()
            val callClient = if (ConnectionManager.isLanHost(ConnectionManager.extractHost(base))) {
                fastLanPushClient
            } else {
                client
            }
            callClient.newCall(req).await().use { resp ->
                if (resp.isSuccessful) {
                    return@withContext Result.success(Unit)
                }
                lastErr = RuntimeException("HTTP ${resp.code}")
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            lastErr = e
        }
    }
    Result.failure(lastErr ?: RuntimeException("registerPushTokenForContext failed"))
}

/**
 * Syncs notification enabled flag and per-category ringtone preferences across all paired gateways
 * without requiring a new FCM token.
 */

internal suspend fun ApiClient.syncPushPreferencesToAllGatewaysImpl(
    prefs: PreferencesManager
) = withContext(Dispatchers.IO) {
    val systemNotifEnabled = PushPermissionSyncPolicy.isSystemNotificationsEnabled(context)
    val effectiveNotifEnabled = PushPermissionSyncPolicy.effectiveNotificationsEnabled(
        userPreference = prefs.enablePushNotifications,
        systemNotificationsEnabled = systemNotifEnabled
    )
    val effectiveLiveEnabled = PushPermissionSyncPolicy.effectiveLiveActivitiesEnabled(
        userPreference = prefs.enableLiveActivities,
        systemNotificationsEnabled = systemNotifEnabled
    )
    val store = GatewayProfileStore.getOrCreate(context, prefs)
    val contexts = store.allRequestContexts()
    if (contexts.isNotEmpty()) {
        val showLabel = contexts.size > 1
        for (ctx in contexts) {
            val candidates = candidateUrlsFor(ctx)
            if (candidates.isEmpty()) continue
            val payload = buildJsonObject {
                put("token_type", "preferences")
                put("platform", "android")
                put("lang", currentPushLangCode())
                put("notifications_enabled", effectiveNotifEnabled)
                put("live_activities_enabled", effectiveLiveEnabled)
                put("sound_complete", NotificationSoundOption.wireSoundId(AlertSoundCategory.COMPLETE, prefs.notificationCompleteSound))
                put("sound_action", NotificationSoundOption.wireSoundId(AlertSoundCategory.ACTION, prefs.notificationActionSound))
                put("sound_error", NotificationSoundOption.wireSoundId(AlertSoundCategory.ERROR, prefs.notificationErrorSound))
                put("show_gateway_label", showLabel)
                put("gateway_label", ctx.displayName)
                val resolvedDeviceId = ctx.deviceId?.takeIf { it.isNotBlank() }
                    ?: prefs.deviceId?.takeIf { it.isNotBlank() }
                resolvedDeviceId?.let { put("device_id", it) }
            }.toString()
            for (base in candidates) {
                try {
                    val req = buildContextRequest("$base/api/v1/device/push-token", ctx)
                        .post(payload.toRequestBody(jsonMediaType))
                        .build()
                    val callClient = if (ConnectionManager.isLanHost(ConnectionManager.extractHost(base))) {
                        fastLanPushClient
                    } else {
                        client
                    }
                    callClient.newCall(req).await().use { resp ->
                        if (resp.isSuccessful) break
                    }
                } catch (ce: CancellationException) {
                    throw ce
                } catch (e: Exception) {
                    Log.d("ApiClient", "syncPushPreferencesToAllGateways($base) error: ${e.message}")
                }
            }
        }
        return@withContext
    }

    val baseUrl = currentBaseUrl ?: return@withContext
    val payload = buildJsonObject {
        put("token_type", "preferences")
        put("platform", "android")
        put("lang", currentPushLangCode())
        put("notifications_enabled", effectiveNotifEnabled)
        put("live_activities_enabled", effectiveLiveEnabled)
        put("sound_complete", NotificationSoundOption.wireSoundId(AlertSoundCategory.COMPLETE, prefs.notificationCompleteSound))
        put("sound_action", NotificationSoundOption.wireSoundId(AlertSoundCategory.ACTION, prefs.notificationActionSound))
        put("sound_error", NotificationSoundOption.wireSoundId(AlertSoundCategory.ERROR, prefs.notificationErrorSound))
        prefs.deviceId?.takeIf { it.isNotBlank() }?.let { put("device_id", it) }
    }.toString()
    try {
        val req = buildAuthorizedRequest("$baseUrl/api/v1/device/push-token")
            .post(payload.toRequestBody(jsonMediaType))
            .build()
        client.newCall(req).await().use { _ -> }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Log.d("ApiClient", "syncPushPreferencesToAllGateways fallback error: ${e.message}")
    }
}


internal suspend fun ApiClient.unregisterPushTokenForContextImpl(
    context: GatewayRequestContext
) : Result<Unit> = withContext(Dispatchers.IO) {
    val candidates = candidateUrlsFor(context)
    if (candidates.isEmpty()) return@withContext Result.success(Unit)
    val payload = buildJsonObject {
        put("platform", "android")
        context.deviceId?.takeIf { it.isNotBlank() }?.let { put("device_id", it) }
    }.toString()
    for (base in candidates) {
        try {
            val req = buildContextRequest("$base/api/v1/device/push-token", context)
                .delete(payload.toRequestBody(jsonMediaType))
                .build()
            client.newCall(req).await().use { resp ->
                if (resp.isSuccessful) return@withContext Result.success(Unit)
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (_: Exception) {}
    }
    Result.success(Unit)
}


internal suspend fun ApiClient.unpairContextImpl(
    context: GatewayRequestContext
) : Result<Unit> = withContext(Dispatchers.IO) {
    val candidates = candidateUrlsFor(context)
    for (base in candidates) {
        try {
            val req = buildContextRequest("$base/api/v1/auth/unpair", context)
                .post("{}".toRequestBody(jsonMediaType))
                .build()
            client.newCall(req).await().use { resp ->
                if (resp.isSuccessful) return@withContext Result.success(Unit)
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (_: Exception) {}
    }
    Result.success(Unit)
}


internal suspend fun ApiClient.fetchGatewaySummaryImpl(
    context: GatewayRequestContext
) : Pair<GatewaySummarySnapshot, GatewayStatusMeta?> = withContext(Dispatchers.IO) {
    val candidates = candidateUrlsFor(context)
    for (base in candidates) {
        val isLan = ConnectionManager.isLanHost(ConnectionManager.extractHost(base))
        val summaryClient = if (isLan) summaryLanClient else summaryCloudClient
        try {
            val req = buildContextRequest("$base/gateway/status?summary=1", context).get().build()
            summaryClient.newCall(req).await().use { resp ->
                if (resp.isSuccessful) {
                    val text = resp.body?.string().orEmpty()
                    val obj = runCatching { org.json.JSONObject(text) }.getOrNull()
                    val gwId = obj?.optString("gateway_id")?.takeIf { it.isNotBlank() }
                    val gwName = obj?.optString("gateway_name")?.takeIf { it.isNotBlank() }
                    val plat = obj?.optString("platform")?.takeIf { it.isNotBlank() }
                    val canDelegatePair = obj?.optBoolean("can_delegate_pair", false) ?: false
                    val meta = GatewayStatusMeta(gwId, gwName, plat, canDelegatePair)
                    val sumObj = obj?.optJSONObject("summary")
                    if (sumObj != null) {
                        return@withContext GatewaySummarySnapshot(
                            profileId = context.profileId,
                            runningCount = sumObj.optInt("running_count", 0),
                            actionCount = sumObj.optInt("action_count", 0),
                            unreadCount = sumObj.optInt("unread_count", 0),
                            totalActive = sumObj.optInt("total_active", 0),
                            isReachable = true,
                            isRefreshing = false,
                            gatewayName = gwName ?: context.displayName,
                            updatedAtMs = System.currentTimeMillis()
                        ) to meta
                    }
                    // Fallback for older gateways without `summary`: fetch trajectory list once.
                    val fallbackSnap = fetchLegacySummarySnapshot(base, context, summaryClient, gwName)
                    if (fallbackSnap != null) {
                        return@withContext fallbackSnap to meta
                    }
                    return@withContext GatewaySummarySnapshot(
                        profileId = context.profileId,
                        isReachable = true,
                        isRefreshing = false,
                        gatewayName = gwName ?: context.displayName,
                        updatedAtMs = System.currentTimeMillis()
                    ) to meta
                }
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (_: Exception) {}
    }
    GatewaySummarySnapshot(
        profileId = context.profileId,
        isReachable = false,
        isRefreshing = false,
        gatewayName = context.displayName,
        updatedAtMs = System.currentTimeMillis()
    ) to null
}


internal suspend fun ApiClient.fetchLegacySummarySnapshotImpl(
    base: String,
    context: GatewayRequestContext,
    summaryClient: OkHttpClient,
    gwName: String?
) : GatewaySummarySnapshot? {
    return try {
        val req = buildContextRequest(
            "$base/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories",
            context
        ).post("{}".toRequestBody(jsonMediaType)).build()
        summaryClient.newCall(req).await().use { resp ->
            if (!resp.isSuccessful) return null
            val body = resp.body?.string().orEmpty()
            val parsed = json.decodeFromString<GetAllCascadeTrajectoriesResponse>(body)
            val map = parsed.trajectorySummaries ?: emptyMap()
            var actionCount = 0
            var runningCount = 0
            var totalActive = 0
            for ((_, s) in map) {
                if (s.isSubagent || s.isSideQuestion == true || s.annotations?.archived == true) continue
                totalActive++
                val st = s.status?.uppercase().orEmpty()
                if (st.contains("WAITING") || st.contains("ACTION")) {
                    actionCount++
                } else if (st.contains("RUNNING")) {
                    runningCount++
                }
            }
            GatewaySummarySnapshot(
                profileId = context.profileId,
                runningCount = runningCount,
                actionCount = actionCount,
                unreadCount = 0,
                totalActive = totalActive,
                isReachable = true,
                isRefreshing = false,
                gatewayName = gwName ?: context.displayName,
                updatedAtMs = System.currentTimeMillis()
            )
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (_: Exception) {
        null
    }
}


internal suspend fun ApiClient.fetchMessagesImpl(
    cascadeId: String,
    limit: Int,
    context: GatewayRequestContext
) : Result<StreamUpdatePayload> = withContext(Dispatchers.IO) {
    if (!CacheManager.isValidCascadeId(cascadeId)) {
        return@withContext Result.failure(IllegalArgumentException("无效的会话 ID".loc))
    }
    val candidates = candidateUrlsFor(context)
    if (candidates.isEmpty()) return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val encodedCid = URLEncoder.encode(cascadeId, "UTF-8")
    var lastErr: Exception? = null
    for (base in candidates) {
        try {
            val req = buildContextRequest("$base/gateway/cascade/messages?cascadeId=$encodedCid&limit=$limit", context)
                .get()
                .build()
            client.newCall(req).await().use { resp ->
                if (resp.isSuccessful) {
                    val body = resp.body?.string() ?: "{}"
                    return@withContext Result.success(json.decodeFromString<StreamUpdatePayload>(body))
                }
                lastErr = RuntimeException("HTTP ${resp.code}")
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            lastErr = e
        }
    }
    Result.failure(lastErr ?: RuntimeException("fetchMessages failed"))
}


internal suspend fun ApiClient.submitInteractionImpl(
    cascadeId: String,
    sourceCascadeId: String? = null,
    trajectoryId: String,
    stepIndex: Int,
    type: String,
    optionId: String?,
    scope: Int,
    allow: Boolean,
    writeInResponse: String,
    skipped: Boolean,
    target: String?,
    questionResponses: List<QuestionResponse>?,
    expectedStepIndex: Int?,
    source: String?,
    context: GatewayRequestContext
) : Result<Unit> = withContext(Dispatchers.IO) {
    val candidates = candidateUrlsFor(context)
    if (candidates.isEmpty()) return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val bodyStr = InteractionSubmitRequest(
        cascadeId = cascadeId,
        sourceCascadeId = sourceCascadeId?.trim()?.takeIf { it.isNotEmpty() },
        trajectoryId = trajectoryId,
        stepIndex = stepIndex,
        expectedStepIndex = expectedStepIndex,
        type = type,
        optionId = optionId,
        scope = scope,
        allow = allow,
        writeInResponse = writeInResponse,
        skipped = skipped,
        target = target,
        questionResponses = questionResponses
    ).toWireJson(json)
    var lastErr: Exception? = null
    for (base in candidates) {
        try {
            val reqBuilder = buildContextRequest("$base/gateway/cascade/interaction", context)
                .post(bodyStr.toRequestBody(jsonMediaType))
            source?.trim()?.takeIf { it.isNotEmpty() }?.let {
                reqBuilder.header("X-Mgy-Interaction-Source", it)
            }
            val req = reqBuilder.build()
            client.newCall(req).await().use { resp ->
                if (resp.isSuccessful) return@withContext Result.success(Unit)
                lastErr = RuntimeException("HTTP ${resp.code}")
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            lastErr = e
        }
    }
    Result.failure(lastErr ?: RuntimeException("submitInteraction failed"))
}


internal suspend fun ApiClient.proceedArtifactImpl(
    cascadeId: String,
    artifactUri: String,
    model: String?,
    context: GatewayRequestContext
) : Result<Unit> = withContext(Dispatchers.IO) {
    val candidates = candidateUrlsFor(context)
    if (candidates.isEmpty()) return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val comment = buildJsonObject {
        put("artifactUri", artifactUri)
        put("scope", buildJsonObject {
            put("case", "fullFile")
            put("value", buildJsonObject {})
        })
        put("approvalStatus", 1)
        put("comment", "")
    }
    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        put("items", JsonArray(emptyList()))
        put("artifactComments", buildJsonArray { add(comment) })
        if (!model.isNullOrBlank()) put("model", model)
    }.toString()
    var lastErr: Exception? = null
    for (base in candidates) {
        try {
            val reqBuilder = buildContextRequest("$base/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", context)
                .post(payload.toRequestBody(jsonMediaType))
            if (!model.isNullOrBlank()) reqBuilder.addHeader("X-Antigravity-Model", model)
            client.newCall(reqBuilder.build()).await().use { resp ->
                if (resp.isSuccessful) return@withContext Result.success(Unit)
                lastErr = RuntimeException("HTTP ${resp.code}")
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            lastErr = e
        }
    }
    Result.failure(lastErr ?: RuntimeException("proceedArtifact failed"))
}


internal suspend fun ApiClient.dismissProceedImpl(
    cascadeId: String,
    totalSteps: Int
) : Result<Unit> = withContext(Dispatchers.IO) {
    val baseUrl = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        if (totalSteps > 0) put("totalSteps", totalSteps)
    }.toString()
    try {
        val req = buildAuthorizedRequest("$baseUrl/gateway/cascade/proceed/dismiss")
            .post(payload.toRequestBody(jsonMediaType))
            .build()
        client.newCall(req).await().use { resp ->
            if (resp.isSuccessful) Result.success(Unit) else Result.failure(RuntimeException("HTTP ${resp.code}"))
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}


internal suspend fun ApiClient.dismissProceedImpl(
    cascadeId: String,
    totalSteps: Int,
    context: GatewayRequestContext
) : Result<Unit> = withContext(Dispatchers.IO) {
    val candidates = candidateUrlsFor(context)
    if (candidates.isEmpty()) return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        if (totalSteps > 0) put("totalSteps", totalSteps)
    }.toString()
    var lastErr: Exception? = null
    for (base in candidates) {
        try {
            val req = buildContextRequest("$base/gateway/cascade/proceed/dismiss", context)
                .post(payload.toRequestBody(jsonMediaType))
                .build()
            client.newCall(req).await().use { resp ->
                if (resp.isSuccessful) return@withContext Result.success(Unit)
                lastErr = RuntimeException("HTTP ${resp.code}")
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            lastErr = e
        }
    }
    Result.failure(lastErr ?: RuntimeException("dismissProceed failed"))
}


internal suspend fun ApiClient.cancelInvocationImpl(
    cascadeId: String,
    killBackgroundTasks: Boolean?,
    context: GatewayRequestContext
) : Result<Unit> = withContext(Dispatchers.IO) {
    val candidates = candidateUrlsFor(context)
    if (candidates.isEmpty()) return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        if (killBackgroundTasks != null) put("killBackgroundTasks", killBackgroundTasks)
    }.toString()
    var lastErr: Exception? = null
    for (base in candidates) {
        try {
            val req = buildContextRequest("$base/api/exa.language_server_pb.LanguageServerService/CancelCascadeInvocation", context)
                .post(payload.toRequestBody(jsonMediaType))
                .build()
            client.newCall(req).await().use { resp ->
                if (resp.isSuccessful) return@withContext Result.success(Unit)
                lastErr = RuntimeException("HTTP ${resp.code}")
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            lastErr = e
        }
    }
    Result.failure(lastErr ?: RuntimeException("cancelInvocation failed"))
}

internal suspend fun ApiClient.triggerAutoCompactImpl(
    cascadeId: String,
    source: String = "android_notif_compact",
    context: GatewayRequestContext
) : Result<Unit> = withContext(Dispatchers.IO) {
    val candidates = candidateUrlsFor(context)
    if (candidates.isEmpty()) return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        if (source.isNotBlank()) put("source", source)
    }.toString()
    var lastErr: Exception? = null
    for (base in candidates) {
        try {
            val req = buildContextRequest("$base/gateway/auto-compact/trigger", context)
                .post(payload.toRequestBody(jsonMediaType))
                .build()
            client.newCall(req).await().use { resp ->
                if (resp.isSuccessful) return@withContext Result.success(Unit)
                val err = RuntimeException("HTTP ${resp.code}")
                lastErr = err
                if (resp.code in 400..499) return@withContext Result.failure(err)
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            lastErr = e
        }
    }
    Result.failure(lastErr ?: RuntimeException("triggerAutoCompact failed"))
}

/**
 * Exchanges the device token for a short-lived one-time ticket via POST /api/v1/auth/ws-ticket.
 */
