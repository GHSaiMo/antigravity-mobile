package com.antigravity.mobile.data.service

import android.util.Base64
import com.antigravity.mobile.data.model.*
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.addJsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.encodeToJsonElement
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonArray
import okhttp3.Call
import okhttp3.Callback
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import java.io.IOException
import java.net.URLEncoder
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

private val p3JsonMediaType = "application/json; charset=utf-8".toMediaType()

@OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)
private suspend fun Call.awaitP3(): Response = suspendCancellableCoroutine { cont ->
    cont.invokeOnCancellation {
        try { cancel() } catch (_: Throwable) {}
    }
    enqueue(object : Callback {
        override fun onResponse(call: Call, response: Response) {
            if (cont.isCancelled) {
                response.close()
            } else {
                cont.resume(response) { response.close() }
            }
        }
        override fun onFailure(call: Call, e: IOException) {
            if (!cont.isCancelled) {
                cont.resumeWithException(e)
            }
        }
    })
}

internal suspend fun ApiClient.resolveVerifiedContextBaseUrl(
    context: GatewayRequestContext,
    preferredBaseUrl: String? = null,
    connectionManager: ConnectionManager? = null,
    requireIdentityCheck: Boolean = true
): Pair<String?, String?> = withContext(Dispatchers.IO) {
    val primaryContextUrls = candidateUrlsFor(context)
    val effectiveContextUrls = if (primaryContextUrls.isNotEmpty()) {
        primaryContextUrls
    } else {
        // LAN/EasyTier-only profiles have no cloud endpoint; fall back to probing their configured
        // private endpoints (still guarded by origin ownership + /healthz gateway_id verification).
        context.candidateUrls(isCellular = false, allowVpnLan = true)
    }
    val rawOrdered = buildList {
        preferredBaseUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() }?.let { add(it) }
        addAll(effectiveContextUrls)
    }
    val seen = HashSet<String>()
    val candidates = mutableListOf<String>()
    var sawForeignOrigin = false
    for (raw in rawOrdered) {
        val clean = raw.trim().trimEnd('/')
        if (clean.isEmpty()) continue
        if (!seen.add(clean.lowercase())) continue
        if (GatewayRuntimeState.isOriginOwnedByOtherProfile(clean, excludingProfileId = context.profileId)) {
            sawForeignOrigin = true
            continue
        }
        candidates.add(clean)
    }
    if (candidates.isEmpty()) {
        val err = if (sawForeignOrigin) {
            "目标主机地址与网关身份不匹配，已阻止误发升级指令".loc
        } else {
            "未配置网关地址".loc
        }
        return@withContext null to err
    }
    if (!requireIdentityCheck) {
        return@withContext candidates.first() to null
    }
    val cm = connectionManager
        ?: boundConnectionManager
        ?: GatewayProfileStore.sharedOrNull()?.runtimeConnectionManager()
    if (cm == null) {
        return@withContext candidates.first() to null
    }
    var sawIdentityMismatch = sawForeignOrigin
    var lastError: String? = null
    val mismatchMsg = "网关身份不匹配".loc
    for (cand in candidates) {
        val status = cm.testSingleEndpoint(
            urlString = cand,
            expectedGatewayId = context.gatewayId,
            excludingProfileId = context.profileId
        )
        if (status.isReachable) {
            return@withContext cand to null
        }
        if (status.errorMessage == mismatchMsg) {
            sawIdentityMismatch = true
        } else if (!status.errorMessage.isNullOrBlank()) {
            lastError = status.errorMessage
        }
    }
    val err = if (sawIdentityMismatch) {
        "目标主机地址与网关身份不匹配，已阻止误发升级指令".loc
    } else {
        lastError ?: "连接超时".loc
    }
    null to err
}

internal suspend fun ApiClient.p3Get(
    path: String,
    baseUrlOverride: String? = null,
    context: GatewayRequestContext? = null
): Result<String> = withContext(Dispatchers.IO) {
    val base = if (context != null) {
        val explicit = baseUrlOverride?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() }
        if (explicit != null) {
            explicit
        } else {
            val (verified, err) = resolveVerifiedContextBaseUrl(context = context, requireIdentityCheck = true)
            verified ?: return@withContext Result.failure(IllegalStateException(err ?: "未配置网关地址".loc))
        }
    } else {
        baseUrlOverride?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() }
            ?: currentBaseUrl
            ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    }
    try {
        val req = if (context != null) {
            buildContextRequest("$base$path", context).get().build()
        } else {
            buildAuthorizedRequest("$base$path").get().build()
        }
        okHttpClient.newCall(req).awaitP3().use { resp ->
            val mgyCode = if (!resp.isSuccessful) ErrorDiagnostics.extractResponseSummary(resp).first else null
            val body = resp.body?.string().orEmpty()
            if (resp.isSuccessful) Result.success(body)
            else {
                val friendly = ApiClient.formatCloudflareTunnelOfflineError(resp.code, body)
                val msg = friendly ?: "HTTP ${resp.code}: ${body.take(180)}"
                val err = if (ErrorDiagnostics.isTimeoutStatusCode(resp.code)) {
                    GatewayTimeoutException(statusCode = resp.code, message = msg)
                } else {
                    HttpStatusException(statusCode = resp.code, message = msg, mgyErrorCode = mgyCode)
                }
                Result.failure(err)
            }
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}

internal suspend fun ApiClient.p3PostJson(
    path: String,
    payload: JsonObject,
    timeoutSeconds: Long? = null,
    extraHeaders: Map<String, String> = emptyMap(),
    baseUrlOverride: String? = null,
    context: GatewayRequestContext? = null
): Result<String> = withContext(Dispatchers.IO) {
    val base = if (context != null) {
        val explicit = baseUrlOverride?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() }
        if (explicit != null) {
            explicit
        } else {
            val (verified, err) = resolveVerifiedContextBaseUrl(context = context, requireIdentityCheck = true)
            verified ?: return@withContext Result.failure(IllegalStateException(err ?: "未配置网关地址".loc))
        }
    } else {
        baseUrlOverride?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() }
            ?: currentBaseUrl
            ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    }
    try {
        val bodyBytes = payload.toString().toByteArray(Charsets.UTF_8)
        val effectiveTimeout = timeoutSeconds ?: if (bodyBytes.size >= ApiClient.LARGE_PAYLOAD_TIMEOUT_BYTE_THRESHOLD) {
            ApiClient.SEND_MESSAGE_MEDIA_TIMEOUT_SECONDS
        } else {
            ApiClient.SEND_MESSAGE_DEFAULT_TIMEOUT_SECONDS
        }
        val reqBuilder = (if (context != null) {
            buildContextRequest("$base$path", context)
        } else {
            buildAuthorizedRequest("$base$path")
        }).post(bodyBytes.toRequestBody(p3JsonMediaType))
        extraHeaders.forEach { (k, v) ->
            if (k.isNotBlank() && v.isNotBlank()) {
                reqBuilder.header(k, v)
            }
        }
        val req = reqBuilder.build()
        clientWithTimeoutSeconds(effectiveTimeout).newCall(req).awaitP3().use { resp ->
            val mgyCode = if (!resp.isSuccessful) ErrorDiagnostics.extractResponseSummary(resp).first else null
            val body = resp.body?.string().orEmpty()
            if (resp.isSuccessful) Result.success(body)
            else {
                val friendly = ApiClient.formatCloudflareTunnelOfflineError(resp.code, body)
                val msg = friendly ?: "HTTP ${resp.code}: ${body.take(180)}"
                val err = if (ErrorDiagnostics.isTimeoutStatusCode(resp.code)) {
                    GatewayTimeoutException(statusCode = resp.code, message = msg)
                } else {
                    HttpStatusException(statusCode = resp.code, message = msg, mgyErrorCode = mgyCode)
                }
                Result.failure(err)
            }
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}

internal suspend fun ApiClient.p3Delete(path: String): Result<String> = withContext(Dispatchers.IO) {
    val base = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    try {
        val req = buildAuthorizedRequest("$base$path").delete().build()
        okHttpClient.newCall(req).awaitP3().use { resp ->
            val body = resp.body?.string().orEmpty()
            if (resp.isSuccessful) Result.success(body)
            else Result.failure(RuntimeException("HTTP ${resp.code}: ${body.take(180)}"))
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}

suspend fun ApiClient.fetchContextMentions(query: String, cascadeId: String, workspaceUri: String?): Result<List<ContextMentionItem>> {
    val payload = buildJsonObject {
        put("query", query)
        put("cascadeId", cascadeId)
        if (!workspaceUri.isNullOrBlank()) put("workspaceUri", workspaceUri)
        put("limit", 25)
    }
    return p3PostJson("/gateway/context/mentions", payload).mapCatching { body ->
        json.decodeFromString<ContextMentionsResponse>(body).items
    }
}

suspend fun ApiClient.forkConversation(cascadeId: String, stepIndex: Int, createWorktree: Boolean): Result<ForkConversationResponse> {
    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        put("stepIndex", stepIndex)
        put("createWorktree", createWorktree)
    }
    return p3PostJson("/gateway/cascade/fork", payload).mapCatching { body ->
        json.decodeFromString<ForkConversationResponse>(body)
    }
}

suspend fun ApiClient.promoteBtwSideQuestion(
    cascadeId: String,
    parentCascadeId: String? = null,
    createWorktree: Boolean = false
): Result<BtwPromoteResponse> {
    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        if (!parentCascadeId.isNullOrBlank()) {
            put("parentCascadeId", parentCascadeId.trim())
        }
        put("createWorktree", createWorktree)
    }
    return p3PostJson("/gateway/btw/promote", payload, timeoutSeconds = 45L).mapCatching { body ->
        json.decodeFromString<BtwPromoteResponse>(body)
    }
}

suspend fun ApiClient.createWorktreeSession(repoUri: String, workspacePath: String, startSession: Boolean = true): Result<WorktreeCreateResponse> {
    val payload = buildJsonObject {
        put("repoUri", repoUri)
        put("workspacePath", workspacePath)
        put("startSession", startSession)
    }
    return p3PostJson("/gateway/worktree/create", payload).mapCatching { body ->
        json.decodeFromString<WorktreeCreateResponse>(body)
    }
}

suspend fun ApiClient.cloneGitHubRepo(
    repoSlug: String,
    parentDir: String? = null,
    folderName: String? = null,
    startSession: Boolean = true
): Result<CloneRepoResponse> = startCloneGitHubRepo(
    repoSlug = repoSlug,
    parentDir = parentDir,
    folderName = folderName,
    asyncMode = false,
    importExisting = false,
    startSession = startSession
)

suspend fun ApiClient.fetchLocalDirs(
    path: String? = null,
    showHidden: Boolean = false
): Result<LocalDirsResponse> = withContext(Dispatchers.IO) {
    val base = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val params = mutableListOf<String>()
    if (!path.isNullOrBlank()) {
        params.add("path=${URLEncoder.encode(path.trim(), "UTF-8")}")
    }
    if (showHidden) {
        params.add("showHidden=true")
    }
    val query = if (params.isEmpty()) "" else "?" + params.joinToString("&")
    try {
        val req = buildAuthorizedRequest("$base/gateway/fs/dirs$query").get().build()
        okHttpClient.newCall(req).awaitP3().use { resp ->
            val body = resp.body?.string().orEmpty()
            val parsed = runCatching {
                if (body.trimStart().startsWith("{")) json.decodeFromString<LocalDirsResponse>(body) else null
            }.getOrNull()
            if (resp.isSuccessful && parsed != null && parsed.ok) {
                Result.success(parsed)
            } else {
                val errMsg = parsed?.error?.takeIf { it.isNotBlank() }
                    ?: "HTTP ${resp.code}: ${body.take(180)}"
                Result.failure(RuntimeException(errMsg))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

suspend fun ApiClient.createLocalDir(
    parentPath: String? = null,
    name: String? = null,
    path: String? = null
): Result<CreateLocalDirResponse> = withContext(Dispatchers.IO) {
    val base = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val payload = buildJsonObject {
        if (!parentPath.isNullOrBlank()) put("parentPath", parentPath.trim())
        if (!name.isNullOrBlank()) put("name", name.trim())
        if (!path.isNullOrBlank()) put("path", path.trim())
    }
    try {
        val req = buildAuthorizedRequest("$base/gateway/fs/mkdir")
            .post(payload.toString().toRequestBody(p3JsonMediaType))
            .build()
        okHttpClient.newCall(req).awaitP3().use { resp ->
            val body = resp.body?.string().orEmpty()
            val parsed = runCatching {
                if (body.trimStart().startsWith("{")) json.decodeFromString<CreateLocalDirResponse>(body) else null
            }.getOrNull()
            if (resp.isSuccessful && parsed != null && parsed.ok) {
                Result.success(parsed)
            } else {
                val errMsg = parsed?.error?.takeIf { it.isNotBlank() }
                    ?: "HTTP ${resp.code}: ${body.take(180)}"
                Result.failure(RuntimeException(errMsg))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

suspend fun ApiClient.startCloneGitHubRepo(
    repoSlug: String,
    parentDir: String? = null,
    folderName: String? = null,
    asyncMode: Boolean = true,
    importExisting: Boolean = false,
    startSession: Boolean = false
): Result<CloneRepoResponse> = withContext(Dispatchers.IO) {
    val base = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val payload = buildJsonObject {
        put("repoSlug", repoSlug.trim())
        if (!parentDir.isNullOrBlank()) put("parentDir", parentDir.trim())
        if (!folderName.isNullOrBlank()) put("folderName", folderName.trim())
        put("async", asyncMode)
        put("importExisting", importExisting)
        put("startSession", startSession)
    }
    try {
        val req = buildAuthorizedRequest("$base/gateway/projects/clone")
            .post(payload.toString().toRequestBody(p3JsonMediaType))
            .build()
        okHttpClient.newCall(req).awaitP3().use { resp ->
            val body = resp.body?.string().orEmpty()
            val parsed = runCatching {
                if (body.trimStart().startsWith("{")) json.decodeFromString<CloneRepoResponse>(body) else null
            }.getOrNull()
            if (resp.code == 409 && parsed != null) {
                return@withContext Result.success(parsed)
            }
            if (resp.isSuccessful && parsed != null) {
                Result.success(parsed)
            } else {
                val errMsg = parsed?.error?.takeIf { it.isNotBlank() }
                    ?: "HTTP ${resp.code}: ${body.take(180)}"
                Result.failure(RuntimeException(errMsg))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

suspend fun ApiClient.fetchCloneGitHubRepoStatus(jobId: String): Result<CloneRepoResponse> = withContext(Dispatchers.IO) {
    val base = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val encoded = URLEncoder.encode(jobId.trim(), "UTF-8")
    try {
        val req = buildAuthorizedRequest("$base/gateway/projects/clone/status?jobId=$encoded").get().build()
        okHttpClient.newCall(req).awaitP3().use { resp ->
            val body = resp.body?.string().orEmpty()
            val parsed = runCatching {
                if (body.trimStart().startsWith("{")) json.decodeFromString<CloneRepoResponse>(body) else null
            }.getOrNull()
            if (resp.isSuccessful && parsed != null) {
                Result.success(parsed)
            } else {
                val errMsg = parsed?.error?.takeIf { it.isNotBlank() }
                    ?: "HTTP ${resp.code}: ${body.take(180)}"
                Result.failure(RuntimeException(errMsg))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

suspend fun ApiClient.cancelCloneGitHubRepo(jobId: String): Result<CloneRepoResponse> {
    val payload = buildJsonObject {
        put("jobId", jobId.trim())
    }
    return p3PostJson("/gateway/projects/clone/cancel", payload).mapCatching { body ->
        json.decodeFromString<CloneRepoResponse>(body)
    }
}

suspend fun ApiClient.createProjectWorkspace(
    path: String,
    name: String? = null,
    startSession: Boolean = false
): Result<CreateProjectResponse> = withContext(Dispatchers.IO) {
    val base = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    val payload = buildJsonObject {
        put("path", path)
        if (!name.isNullOrBlank()) put("name", name)
        put("startSession", startSession)
    }
    try {
        val req = buildAuthorizedRequest("$base/gateway/projects/create")
            .post(payload.toString().toRequestBody(p3JsonMediaType))
            .build()
        okHttpClient.newCall(req).awaitP3().use { resp ->
            val body = resp.body?.string().orEmpty()
            val parsed = runCatching {
                if (body.trimStart().startsWith("{")) json.decodeFromString<CreateProjectResponse>(body) else null
            }.getOrNull()
            if (resp.isSuccessful && parsed != null && parsed.ok) {
                Result.success(parsed)
            } else {
                val errMsg = parsed?.error?.takeIf { it.isNotBlank() }
                    ?: "HTTP ${resp.code}: ${body.take(180)}"
                Result.failure(RuntimeException(errMsg))
            }
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: Exception) {
        Result.failure(e)
    }
}

suspend fun ApiClient.fetchPermissionSettings(cascadeId: String? = null): Result<PermissionStateResponse> {
    val cid = cascadeId?.trim().orEmpty()
    if (cid.isNotEmpty() && !cid.startsWith("local_draft_") && !cid.startsWith("draft_")) {
        val q = URLEncoder.encode(cid, "UTF-8")
        val cascadeRes = p3Get("/gateway/cascade/permissions?cascadeId=$q").mapCatching { body ->
            json.decodeFromString<PermissionStateResponse>(body)
        }
        if (cascadeRes.isSuccess) return cascadeRes
        val msg = cascadeRes.exceptionOrNull()?.message.orEmpty()
        if (!msg.contains("404") && !msg.lowercase().contains("not found")) {
            return cascadeRes
        }
    }
    return p3Get("/gateway/permissions").mapCatching { body ->
        json.decodeFromString<PermissionStateResponse>(body)
    }
}

suspend fun ApiClient.updateCascadePermissionPreset(cascadeId: String, mode: String): Result<PermissionStateResponse> {
    val normalized = mode.trim().lowercase()
    val res = p3PostJson("/gateway/cascade/permissions", buildJsonObject {
        put("cascadeId", cascadeId.trim())
        put("mode", normalized)
    }).mapCatching { body ->
        json.decodeFromString<PermissionStateResponse>(body)
    }
    if (res.isFailure) {
        val msg = res.exceptionOrNull()?.message.orEmpty()
        if (msg.contains("404") || msg.lowercase().contains("not found")) {
            return Result.failure(IllegalStateException("当前电脑端网关版本暂不支持单会话权限，请升级 mgy 网关".loc))
        }
    }
    return res
}

suspend fun ApiClient.updatePermissionPreset(modeOrPreset: String): Result<PermissionStateResponse> {
    val normalized = modeOrPreset.trim().lowercase()
    val legacyPreset = when (normalized) {
        "strict" -> "strict"
        "default", "sandbox" -> "sandbox"
        "auto" -> "smart_auto"
        "turbo" -> "auto"
        else -> normalized
    }
    return p3PostJson("/gateway/permissions", buildJsonObject {
        put("mode", normalized)
        put("preset", legacyPreset)
    }).mapCatching { body ->
        json.decodeFromString<PermissionStateResponse>(body)
    }
}

suspend fun ApiClient.fetchMemories(workspacePath: String? = null): Result<List<MemoryRuleItem>> {
    val q = if (!workspacePath.isNullOrBlank()) "?workspacePath=${URLEncoder.encode(workspacePath, "UTF-8")}" else ""
    return p3Get("/gateway/memories$q").mapCatching { body ->
        json.decodeFromString<MemoriesResponse>(body).items
    }
}

suspend fun ApiClient.upsertMemory(
    scope: String,
    title: String,
    content: String,
    path: String? = null,
    workspacePath: String? = null,
    existingItem: MemoryRuleItem? = null
): Result<List<MemoryRuleItem>> {
    val payload = buildJsonObject {
        put("action", "upsert")
        put("scope", scope)
        put("title", title)
        put("content", content)
        if (!path.isNullOrBlank()) put("path", path)
        if (!workspacePath.isNullOrBlank()) put("workspacePath", workspacePath)
        existingItem?.let { item ->
            if (item.id.isNotBlank()) put("id", item.id)
            if (!item.source.isNullOrBlank()) put("source", item.source)
            if (!item.nativeScope.isNullOrBlank()) put("nativeScope", item.nativeScope)
            if (!item.nativePath.isNullOrBlank()) put("nativePath", item.nativePath)
            if (!item.etag.isNullOrBlank()) put("etag", item.etag)
        }
    }
    return p3PostJson("/gateway/memories", payload).mapCatching { body ->
        json.decodeFromString<MemoriesResponse>(body).items
    }
}

suspend fun ApiClient.deleteMemory(path: String, item: MemoryRuleItem? = null): Result<List<MemoryRuleItem>> {
    val payload = buildJsonObject {
        put("action", "delete")
        put("path", path)
        item?.let { m ->
            if (m.id.isNotBlank()) put("id", m.id)
            if (!m.source.isNullOrBlank()) put("source", m.source)
            if (!m.nativeScope.isNullOrBlank()) put("nativeScope", m.nativeScope)
            if (!m.nativePath.isNullOrBlank()) put("nativePath", m.nativePath)
            if (!m.etag.isNullOrBlank()) put("etag", m.etag)
        }
    }
    return p3PostJson("/gateway/memories", payload).mapCatching { body ->
        json.decodeFromString<MemoriesResponse>(body).items
    }
}

suspend fun ApiClient.listTerminals(): Result<List<TerminalItem>> {
    return p3Get("/gateway/terminals").mapCatching { body ->
        json.decodeFromString<TerminalsResponse>(body).terminals
    }
}

suspend fun ApiClient.createTerminal(): Result<TerminalItem> {
    return p3PostJson("/gateway/terminal/create", buildJsonObject {}).mapCatching { body ->
        val obj = json.parseToJsonElement(body) as? JsonObject
        val tid = obj?.get("terminalId")?.let { (it as? JsonPrimitive)?.content }.orEmpty()
        TerminalItem(terminalId = tid, id = tid, name = "Terminal")
    }
}

suspend fun ApiClient.sendTerminalInput(terminalId: String, input: String, conversationId: String = ""): Result<Unit> {
    val payload = buildJsonObject {
        put("terminalId", terminalId)
        put("input", input)
        if (conversationId.isNotBlank()) put("conversationId", conversationId)
    }
    return p3PostJson("/gateway/terminal/input", payload).map { }
}

suspend fun ApiClient.closeTerminal(terminalId: String): Result<Unit> {
    return p3PostJson("/gateway/terminal/close", buildJsonObject { put("terminalId", terminalId) }).map { }
}

fun ApiClient.openTerminalWebSocket(terminalId: String, listener: WebSocketListener): WebSocket? {
    val base = currentBaseUrl ?: return null
    val wsBase = base.replaceFirst("https://", "wss://").replaceFirst("http://", "ws://").trimEnd('/')
    val req = buildAuthorizedRequest("$wsBase/gateway/terminal/stream?terminalId=${URLEncoder.encode(terminalId, "UTF-8")}").build()
    return openWebSocket(req, listener)
}

suspend fun ApiClient.sendStepsToBackground(cascadeId: String, stepIndices: List<Int>): Result<Boolean> {
    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        putJsonArray("stepIndices") { stepIndices.forEach { add(JsonPrimitive(it)) } }
    }
    return p3PostJson("/gateway/cascade/task/background", payload).mapCatching { body ->
        val obj = json.parseToJsonElement(body) as? JsonObject
        (obj?.get("ok") as? JsonPrimitive)?.content == "true"
    }
}

suspend fun ApiClient.sendSubagentMessage(recipient: String, content: String): Result<Unit> {
    val payload = buildJsonObject {
        put("recipient", recipient)
        put("content", content)
    }
    return p3PostJson("/gateway/subagent/message", payload).map { }
}

suspend fun ApiClient.fetchBrowserSubagent(cascadeId: String): Result<BrowserSubagentResponse> {
    return p3Get("/gateway/subagent/browser?cascadeId=${URLEncoder.encode(cascadeId, "UTF-8")}").mapCatching { body ->
        json.decodeFromString<BrowserSubagentResponse>(body)
    }
}

suspend fun ApiClient.skipBrowserSubagent(cascadeId: String): Result<Unit> {
    return p3PostJson("/gateway/subagent/browser/skip", buildJsonObject { put("cascadeId", cascadeId) }).map { }
}

suspend fun ApiClient.whitelistBrowserUrl(url: String): Result<Unit> {
    return p3PostJson("/gateway/subagent/browser/whitelist", buildJsonObject { put("url", url) }).map { }
}

suspend fun ApiClient.toggleMcpServer(serverName: String, enabled: Boolean): Result<Unit> {
    return p3PostJson("/gateway/mcp/toggle", buildJsonObject {
        put("serverName", serverName)
        put("enabled", enabled)
    }).map { }
}

suspend fun ApiClient.refreshMcpServers(): Result<Unit> {
    return p3PostJson("/gateway/mcp/refresh", buildJsonObject {}).map { }
}

suspend fun ApiClient.launchMcpApp(
    serverName: String,
    toolName: String,
    arguments: Map<String, JsonElement> = emptyMap(),
    cascadeId: String = ""
): Result<String> {
    val payload = buildJsonObject {
        put("serverName", serverName)
        put("toolName", toolName)
        put("arguments", JsonObject(arguments))
        if (cascadeId.isNotBlank()) put("cascadeId", cascadeId)
    }
    return p3PostJson("/gateway/mcp/app/launch", payload, timeoutSeconds = 20L)
}

suspend fun ApiClient.callMcpAppTool(
    toolName: String,
    arguments: JsonElement?,
    appUri: String = "",
    serverName: String = "",
    cascadeId: String = ""
): Result<String> {
    val payload = buildJsonObject {
        put("toolName", toolName)
        if (arguments != null) put("arguments", arguments) else putJsonObject("arguments") {}
        if (appUri.isNotBlank()) put("appUri", appUri)
        if (serverName.isNotBlank()) put("serverName", serverName)
        if (cascadeId.isNotBlank()) put("cascadeId", cascadeId)
    }
    return p3PostJson("/gateway/mcp/app/call", payload)
}

suspend fun ApiClient.getMcpAppResource(uri: String, serverName: String = ""): Result<String> {
    val payload = buildJsonObject {
        put("uri", uri)
        if (serverName.isNotBlank()) put("serverName", serverName)
    }
    return p3PostJson("/gateway/mcp/app/resource", payload)
}

suspend fun ApiClient.createAutomation(
    name: String,
    schedule: String,
    prompt: String,
    model: String = "",
    projectId: String = "",
    workspace: String = "",
    reuseConversation: Boolean? = null
): Result<Unit> {
    val payload = buildJsonObject {
        put("name", name)
        put("cron", schedule)
        put("schedule", schedule)
        put("prompt", prompt)
        if (model.isNotBlank()) put("model", model)
        if (projectId.isNotBlank()) put("projectId", projectId)
        if (workspace.isNotBlank()) put("workspace", workspace)
        if (reuseConversation != null) put("reuseConversation", reuseConversation)
    }
    return p3PostJson("/gateway/automations/create", payload).map { }
}

suspend fun ApiClient.updateAutomation(
    sidecarId: String,
    name: String? = null,
    description: String? = null,
    cron: String? = null,
    model: String? = null,
    prompt: String? = null,
    projectId: String? = null,
    reuseConversation: Boolean? = null
): Result<Unit> {
    val payload = buildJsonObject {
        put("sidecarId", sidecarId)
        if (name != null) put("name", name)
        if (description != null) put("description", description)
        if (cron != null) put("cron", cron)
        if (model != null) put("model", model)
        if (prompt != null) put("prompt", prompt)
        if (projectId != null) put("projectId", projectId)
        if (reuseConversation != null) put("reuseConversation", reuseConversation)
    }
    return p3PostJson("/gateway/automations/update", payload).map { }
}

suspend fun ApiClient.fetchAutomationLogs(
    sidecarId: String,
    tail: Int = 200,
    file: String? = null
): Result<AutomationLogsResponse> {
    val encodedId = URLEncoder.encode(sidecarId, "UTF-8")
    val fileQuery = if (!file.isNullOrBlank()) "&file=${URLEncoder.encode(file, "UTF-8")}" else ""
    return p3Get("/gateway/automations/logs?sidecarId=$encodedId&tail=$tail$fileQuery").mapCatching { body ->
        json.decodeFromString<AutomationLogsResponse>(body)
    }
}

suspend fun ApiClient.deleteAutomation(sidecarId: String): Result<Unit> {
    return p3PostJson("/gateway/automations/delete", buildJsonObject { put("sidecarId", sidecarId) }).map { }
}

suspend fun ApiClient.gitListBranches(cascadeId: String): Result<GitBranchesResponse> {
    return p3PostJson("/gateway/git/branches", buildJsonObject { put("cascadeId", cascadeId) }).mapCatching { body ->
        json.decodeFromString<GitBranchesResponse>(body)
    }
}

suspend fun ApiClient.gitCheckoutBranch(cascadeId: String, branch: String, create: Boolean = false): Result<GitBranchesResponse> {
    return p3PostJson("/gateway/git/checkout", buildJsonObject {
        put("cascadeId", cascadeId)
        put("branch", branch)
        put("create", create)
    }).mapCatching { body ->
        json.decodeFromString<GitBranchesResponse>(body)
    }
}

suspend fun ApiClient.gitDiscardFile(cascadeId: String, path: String): Result<Unit> {
    return p3PostJson("/gateway/git/discard", buildJsonObject {
        put("cascadeId", cascadeId)
        put("path", path)
    }).map { }
}

suspend fun ApiClient.synthesizeNarrationAudio(text: String): Result<ByteArray> = withContext(Dispatchers.IO) {
    val base = currentBaseUrl ?: return@withContext Result.failure(IllegalStateException("未配置网关地址".loc))
    try {
        val req = buildAuthorizedRequest("$base/gateway/narration")
            .post(buildJsonObject { put("text", text) }.toString().toRequestBody(p3JsonMediaType))
            .build()
        okHttpClient.newCall(req).awaitP3().use { resp ->
            val bytes = resp.body?.bytes()
            if (resp.isSuccessful && bytes != null && bytes.isNotEmpty()) Result.success(bytes)
            else Result.failure(RuntimeException("语音合成失败: HTTP %d".loc(resp.code)))
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Result.failure(e)
    }
}

private inline fun kotlinx.serialization.json.JsonObjectBuilder.putJsonObject(
    key: String,
    builderAction: kotlinx.serialization.json.JsonObjectBuilder.() -> Unit
) {
    put(key, buildJsonObject(builderAction))
}

suspend fun ApiClient.fetchProjectTrustStatus(cascadeId: String? = null, projectId: String? = null): Result<ProjectTrustStatusResponse> {
    val params = mutableListOf<String>()
    if (!projectId.isNullOrBlank()) params.add("projectId=${URLEncoder.encode(projectId, "UTF-8")}")
    if (!cascadeId.isNullOrBlank()) params.add("cascadeId=${URLEncoder.encode(cascadeId, "UTF-8")}")
    val path = if (params.isEmpty()) "/gateway/projects/trust" else "/gateway/projects/trust?${params.joinToString("&")}"
    return p3Get(path).mapCatching { body ->
        json.decodeFromString<ProjectTrustStatusResponse>(body)
    }
}

suspend fun ApiClient.setWorkspaceTrust(cascadeId: String? = null, projectId: String? = null, trusted: Boolean = true): Result<ProjectTrustStatusResponse> {
    val payload = buildJsonObject {
        put("trusted", trusted)
        if (!projectId.isNullOrBlank()) put("projectId", projectId)
        if (!cascadeId.isNullOrBlank()) put("cascadeId", cascadeId)
    }
    return p3PostJson("/gateway/projects/trust", payload).mapCatching { body ->
        json.decodeFromString<ProjectTrustStatusResponse>(body)
    }
}

suspend fun ApiClient.fetchGitHubPullRequests(urls: List<String>): Result<List<GitPullRequestItem>> {
    if (urls.isEmpty()) return Result.success(emptyList())
    val payload = buildJsonObject {
        putJsonArray("urls") { urls.forEach { add(JsonPrimitive(it)) } }
    }
    return p3PostJson("/gateway/github/pull-requests", payload).mapCatching { body ->
        json.decodeFromString<GitHubPullRequestsBatchResponse>(body).pullRequests
    }
}

suspend fun ApiClient.fetchGitHubActionsRuns(
    cascadeId: String,
    urls: List<String> = emptyList(),
    refresh: Boolean = false
): Result<List<CIRunItem>> {
    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        put("refresh", refresh)
        if (urls.isNotEmpty()) {
            putJsonArray("urls") { urls.forEach { add(JsonPrimitive(it)) } }
        }
    }
    return p3PostJson("/gateway/github/actions/runs", payload).mapCatching { body ->
        json.decodeFromString<GitHubActionsRunsResponse>(body).runs
    }
}

suspend fun ApiClient.toggleGitHubActionsWatch(
    run: CIRunItem,
    cascadeId: String,
    enabled: Boolean? = null,
    autoWatchRepo: Boolean? = null
): Result<GitHubActionsWatchResponse> {
    val payload = buildJsonObject {
        put("host", run.normalizedHost)
        put("owner", run.owner)
        put("repo", run.repo)
        put("runId", run.runId)
        put("cascadeId", cascadeId)
        if (enabled != null) put("enabled", enabled)
        if (autoWatchRepo != null) put("autoWatchRepo", autoWatchRepo)
    }
    return p3PostJson("/gateway/github/actions/watch", payload).mapCatching { body ->
        json.decodeFromString<GitHubActionsWatchResponse>(body)
    }
}

suspend fun ApiClient.startBtwSideQuestion(
    parentCascadeId: String,
    question: String,
    quote: String? = null,
    stepIndex: Int? = null,
    model: String? = null,
    images: List<Pair<ByteArray, String>> = emptyList(),
    mediaAttachmentIds: List<String> = emptyList(),
    attachmentIds: List<String> = emptyList(),
    contextItems: List<ContextMentionItem> = emptyList(),
    clientMessageId: String = java.util.UUID.randomUUID().toString()
): Result<BtwStartResponse> {
    val payload = buildJsonObject {
        put("parentCascadeId", parentCascadeId)
        put("question", question)
        if (!quote.isNullOrBlank()) put("quote", quote)
        if (stepIndex != null && stepIndex >= 0) put("stepIndex", stepIndex)
        if (!model.isNullOrBlank()) put("model", model)
        if (images.isNotEmpty()) {
            putJsonArray("media") {
                images.forEach { (bytes, mime) ->
                    addJsonObject {
                        put("inlineData", Base64.encodeToString(bytes, Base64.NO_WRAP))
                        put("mimeType", mime)
                    }
                }
            }
        }
        if (mediaAttachmentIds.isNotEmpty()) {
            putJsonArray("mediaAttachmentIds") {
                mediaAttachmentIds.forEach { id -> add(JsonPrimitive(id)) }
            }
        }
        if (attachmentIds.isNotEmpty()) {
            putJsonArray("attachments") {
                attachmentIds.forEach { id -> addJsonObject { put("id", id) } }
            }
        }
        if (contextItems.isNotEmpty()) {
            put("contextItems", json.encodeToJsonElement(contextItems))
        }
    }
    val timeoutSeconds = ApiClient.resolveSendMessageTimeoutSeconds(
        text = question,
        hasImages = images.isNotEmpty() || mediaAttachmentIds.isNotEmpty(),
        hasAttachments = attachmentIds.isNotEmpty()
    )
    return p3PostJson(
        path = "/gateway/btw/start",
        payload = payload,
        timeoutSeconds = timeoutSeconds,
        extraHeaders = mapOf("X-Client-Message-Id" to clientMessageId)
    ).mapCatching { body ->
        json.decodeFromString<BtwStartResponse>(body)
    }
}

suspend fun ApiClient.replyBtwSideQuestion(
    cascadeId: String,
    message: String,
    model: String? = null,
    images: List<Pair<ByteArray, String>> = emptyList(),
    mediaAttachmentIds: List<String> = emptyList(),
    attachmentIds: List<String> = emptyList(),
    contextItems: List<ContextMentionItem> = emptyList(),
    clientMessageId: String = java.util.UUID.randomUUID().toString()
): Result<Unit> {
    val payload = buildJsonObject {
        put("cascadeId", cascadeId)
        put("message", message)
        if (!model.isNullOrBlank()) put("model", model)
        if (images.isNotEmpty()) {
            putJsonArray("media") {
                images.forEach { (bytes, mime) ->
                    addJsonObject {
                        put("inlineData", Base64.encodeToString(bytes, Base64.NO_WRAP))
                        put("mimeType", mime)
                    }
                }
            }
        }
        if (mediaAttachmentIds.isNotEmpty()) {
            putJsonArray("mediaAttachmentIds") {
                mediaAttachmentIds.forEach { id -> add(JsonPrimitive(id)) }
            }
        }
        if (attachmentIds.isNotEmpty()) {
            putJsonArray("attachments") {
                attachmentIds.forEach { id -> addJsonObject { put("id", id) } }
            }
        }
        if (contextItems.isNotEmpty()) {
            put("contextItems", json.encodeToJsonElement(contextItems))
        }
    }
    val timeoutSeconds = ApiClient.resolveSendMessageTimeoutSeconds(
        text = message,
        hasImages = images.isNotEmpty() || mediaAttachmentIds.isNotEmpty(),
        hasAttachments = attachmentIds.isNotEmpty()
    )
    return p3PostJson(
        path = "/gateway/btw/reply",
        payload = payload,
        timeoutSeconds = timeoutSeconds,
        extraHeaders = mapOf("X-Client-Message-Id" to clientMessageId)
    ).map { }
}

suspend fun ApiClient.listBtwSideQuestions(cascadeId: String): Result<List<BtwSideQuestionEntry>> {
    val q = URLEncoder.encode(cascadeId, "UTF-8")
    return p3Get("/gateway/btw/list?cascadeId=$q").mapCatching { body ->
        json.decodeFromString<BtwListResponse>(body).items
    }
}

suspend fun ApiClient.fetchBtwStatus(cascadeId: String): Result<BtwStatusResponse> {
    val q = URLEncoder.encode(cascadeId, "UTF-8")
    return p3Get("/gateway/btw/status?cascadeId=$q").mapCatching { body ->
        json.decodeFromString<BtwStatusResponse>(body)
    }
}
