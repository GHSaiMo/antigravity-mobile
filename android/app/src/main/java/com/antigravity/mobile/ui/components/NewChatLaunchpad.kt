package com.antigravity.mobile.ui.components

import android.content.Context
import android.widget.Toast
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.NavigateNext
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material.icons.filled.ChatBubble
import androidx.compose.material.icons.filled.Explore
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.GridView
import androidx.compose.material.icons.filled.PushPin
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.LaunchpadShortcutItem
import com.antigravity.mobile.data.model.SlashCommandOption
import com.antigravity.mobile.data.model.WorkflowTemplateRecord
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.launch
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Executors
import kotlin.random.Random

/** 本地轻量斜杠调用频次记录（作为网关全端历史统计的即时叠加与离线兜底）。 */
object SlashUsageLocalStore {
    private const val PREF_NAME = "mgy_local_slash_usage_v1"

    private val lock = Any()
    private val ioExecutor = Executors.newSingleThreadExecutor { runnable ->
        Thread(runnable, "mgy-slash-usage-io").apply { isDaemon = true }
    }
    private val diskCounts = HashMap<String, Int>()
    private val pendingDeltas = HashMap<String, Int>()

    @Volatile
    private var loadedFromDisk: Boolean = false

    @Volatile
    private var snapshot: Map<String, Int> = emptyMap()

    private fun resolveAppContext(context: Context): Context =
        context.applicationContext ?: context

    private fun rebuildSnapshotLocked(): Map<String, Int> {
        val merged = HashMap<String, Int>(diskCounts.size + pendingDeltas.size)
        merged.putAll(diskCounts)
        for ((k, delta) in pendingDeltas) {
            if (delta > 0) merged[k] = (merged[k] ?: 0) + delta
        }
        snapshot = merged
        return merged
    }

    private fun ensureLoadedOnIo(appCtx: Context): Map<String, Int> {
        if (loadedFromDisk) return snapshot
        val prefs = appCtx.getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE)
        val fromDisk = HashMap<String, Int>()
        for ((k, v) in prefs.all) {
            if (v is Int && v > 0) fromDisk[k] = v
        }
        return synchronized(lock) {
            if (!loadedFromDisk) {
                diskCounts.clear()
                diskCounts.putAll(fromDisk)
                loadedFromDisk = true
            }
            rebuildSnapshotLocked()
        }
    }

    /** 零磁盘 I/O：返回当前内存快照，可安全用于 Compose 首帧组合。 */
    fun peekCounts(): Map<String, Int> = snapshot

    /** 在后台单线程 IO 队列水合本地频次并返回最新不可变快照；已水合时零 I/O 直返。 */
    suspend fun loadCounts(context: Context): Map<String, Int> {
        if (loadedFromDisk) return snapshot
        val appCtx = resolveAppContext(context)
        val deferred = CompletableDeferred<Map<String, Int>>()
        ioExecutor.execute {
            try {
                deferred.complete(ensureLoadedOnIo(appCtx))
            } catch (t: Throwable) {
                deferred.completeExceptionally(t)
            }
        }
        return deferred.await()
    }

    /** 兼容同步调用方（后台线程或单测）；UI 组合阶段请改用 peekCounts() + loadCounts()。 */
    fun counts(context: Context): Map<String, Int> {
        if (loadedFromDisk) return snapshot
        val appCtx = resolveAppContext(context)
        return ioExecutor.submit<Map<String, Int>> { ensureLoadedOnIo(appCtx) }.get()
    }

    /** 立即更新内存计数并将持久化投递至后台单线程 IO 队列，避免主线程磁盘读/写触发 StrictMode。 */
    fun record(context: Context, name: String) {
        val clean = name.trim().trimStart('/').lowercase()
        if (clean.isEmpty()) return
        val appCtx = resolveAppContext(context)
        synchronized(lock) {
            pendingDeltas[clean] = (pendingDeltas[clean] ?: 0) + 1
            rebuildSnapshotLocked()
        }
        ioExecutor.execute {
            ensureLoadedOnIo(appCtx)
            val toPersist: Map<String, Int> = synchronized(lock) {
                if (pendingDeltas.isEmpty()) {
                    emptyMap()
                } else {
                    val changed = HashMap<String, Int>(pendingDeltas.size)
                    for ((k, delta) in pendingDeltas) {
                        if (delta > 0) {
                            val next = (diskCounts[k] ?: 0) + delta
                            diskCounts[k] = next
                            changed[k] = next
                        }
                    }
                    pendingDeltas.clear()
                    rebuildSnapshotLocked()
                    changed
                }
            }
            if (toPersist.isNotEmpty()) {
                val prefs = appCtx.getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE)
                val editor = prefs.edit()
                for ((k, value) in toPersist) {
                    editor.putInt(k, value)
                }
                editor.apply()
            }
        }
    }

    internal fun flushPendingIoForTest() {
        ioExecutor.submit {}.get()
    }

    internal fun resetForTest() {
        flushPendingIoForTest()
        synchronized(lock) {
            diskCounts.clear()
            pendingDeltas.clear()
            loadedFromDisk = false
            snapshot = emptyMap()
        }
    }
}

/** 启动台专属 24×24 矢量 SVG 图标目录（与 iOS / Web 端共享同一套路径与非洋红克制色系）。 */
internal object LaunchpadSvgCatalog {
    private val cache = ConcurrentHashMap<String, Path>()

    val paths: Map<String, String> = mapOf(
        // 9 大系统核心斜杠命令
        "slash_plan" to "M 8 4.5 L 16 4.5 C 17.1 4.5 18 5.4 18 6.5 L 18 19 C 18 20.1 17.1 21 16 21 L 8 21 C 6.9 21 6 20.1 6 19 L 6 6.5 C 6 5.4 6.9 4.5 8 4.5 Z M 9.5 3 L 14.5 3 L 14.5 6 L 9.5 6 Z M 9 11 L 10.6 12.6 L 13.5 9.7 M 9 16 L 15 16",
        "slash_grill" to "M 4 6.5 C 4 5.1 5.1 4 6.5 4 L 14.5 4 C 15.9 4 17 5.1 17 6.5 L 17 11.5 C 17 12.9 15.9 14 14.5 14 L 9 14 L 5.5 16.8 L 5.5 14 C 4.6 13.5 4 12.6 4 11.5 Z M 17 9.5 L 18 9.5 C 19.1 9.5 20 10.4 20 11.5 L 20 16 C 20 17.1 19.1 18 18 18 L 17.5 18 L 17.5 20.5 L 14.3 18 L 11 18",
        "slash_boost" to "M 13.2 2.5 L 5.2 13 L 11.6 13 L 10.4 21.5 L 18.8 11 L 12.4 11 Z",
        "slash_goal" to "M 12 3.5 C 16.7 3.5 20.5 7.3 20.5 12 C 20.5 16.7 16.7 20.5 12 20.5 C 7.3 20.5 3.5 16.7 3.5 12 C 3.5 7.3 7.3 3.5 12 3.5 Z M 12 7.5 C 14.5 7.5 16.5 9.5 16.5 12 C 16.5 14.5 14.5 16.5 12 16.5 C 9.5 16.5 7.5 14.5 7.5 12 C 7.5 9.5 9.5 7.5 12 7.5 Z M 12 10.8 C 12.7 10.8 13.2 11.3 13.2 12 C 13.2 12.7 12.7 13.2 12 13.2 C 11.3 13.2 10.8 12.7 10.8 12 C 10.8 11.3 11.3 10.8 12 10.8 Z",
        "slash_teamwork" to "M 12 3.5 C 13.6 3.5 14.8 4.7 14.8 6.3 C 14.8 7.9 13.6 9.1 12 9.1 C 10.4 9.1 9.2 7.9 9.2 6.3 C 9.2 4.7 10.4 3.5 12 3.5 Z M 5.8 15 C 7.2 15 8.3 16.1 8.3 17.5 C 8.3 18.9 7.2 20 5.8 20 C 4.4 20 3.3 18.9 3.3 17.5 C 3.3 16.1 4.4 15 5.8 15 Z M 18.2 15 C 19.6 15 20.7 16.1 20.7 17.5 C 20.7 18.9 19.6 20 18.2 20 C 16.8 20 15.7 18.9 15.7 17.5 C 15.7 16.1 16.8 15 18.2 15 Z M 10.4 8.8 L 7.2 15.2 M 13.6 8.8 L 16.8 15.2 M 8.3 17.5 L 15.7 17.5",
        "slash_swarm" to "M 12 3 L 16.2 5.4 L 16.2 10.2 L 12 12.6 L 7.8 10.2 L 7.8 5.4 Z M 7.8 10.2 L 12 12.6 L 12 17.4 L 7.8 19.8 L 3.6 17.4 L 3.6 12.6 Z M 16.2 10.2 L 20.4 12.6 L 20.4 17.4 L 16.2 19.8 L 12 17.4 L 12 12.6 Z",
        "slash_workflow" to "M 4 5.5 C 4 4.7 4.7 4 5.5 4 L 9.5 4 C 10.3 4 11 4.7 11 5.5 L 11 8.5 C 11 9.3 10.3 10 9.5 10 L 5.5 10 C 4.7 10 4 9.3 4 8.5 Z M 13 15.5 C 13 14.7 13.7 14 14.5 14 L 18.5 14 C 19.3 14 20 14.7 20 15.5 L 20 18.5 C 20 19.3 19.3 20 18.5 20 L 14.5 20 C 13.7 20 13 19.3 13 18.5 Z M 11 7 L 15.5 7 C 16.3 7 16.5 7.5 16.5 8.5 L 16.5 14 M 7.5 10 L 7.5 15.5 C 7.5 16.5 8.2 17 9 17 L 13 17",
        "slash_learn" to "M 9 17.5 L 15 17.5 M 9.8 20.5 L 14.2 20.5 M 9.5 14.5 C 7.2 13.2 6 11 6 8.8 C 6 5.5 8.7 3 12 3 C 15.3 3 18 5.5 18 8.8 C 18 11 16.8 13.2 14.5 14.5 L 14.5 15.5 L 9.5 15.5 Z",
        "slash_automation" to "M 12 4 C 16.4 4 20 7.6 20 12 C 20 16.4 16.4 20 12 20 C 7.6 20 4 16.4 4 12 C 4 9.4 5.2 7.1 7.2 5.6 M 4.2 5.2 L 7.6 5.2 L 7.6 8.6 M 12 7.5 L 12 12 L 15.2 13.8",
        // 技能专属图标：模块化拼图徽章（替代旧 </> 代码括号）
        "slash_skill" to "M 6.2 7.2 L 9.2 7.2 C 7.6 3.4 14.0 3.4 12.4 7.2 L 15.4 7.2 C 16.2 7.2 16.8 7.8 16.8 8.6 L 16.8 11.6 C 20.6 10.0 20.6 16.4 16.8 14.8 L 16.8 17.8 C 16.8 18.6 16.2 19.2 15.4 19.2 L 6.2 19.2 C 5.4 19.2 4.8 18.6 4.8 17.8 L 4.8 8.6 C 4.8 7.8 5.4 7.2 6.2 7.2 Z",
        "custom_pin" to "M 9 4 L 15 4 L 14.2 10 L 17.2 12.8 L 17.2 14.5 L 6.8 14.5 L 6.8 12.8 L 9.8 10 Z M 12 14.5 L 12 20.5",
        "shuffle_refresh" to "M 4 7.5 L 8.2 7.5 C 10.2 7.5 11.4 9.2 12.4 11.2 L 13.2 12.8 C 14.2 14.8 15.4 16.5 17.4 16.5 L 20 16.5 M 17.5 14 L 20 16.5 L 17.5 19 M 4 16.5 L 8.2 16.5 C 9.6 16.5 10.6 15.6 11.4 14.3 M 13.8 9.7 C 14.6 8.4 15.6 7.5 17.4 7.5 L 20 7.5 M 17.5 5 L 20 7.5 L 17.5 10",

        // 8 项纯对话场景指令
        "prompt_fact_check" to "M 12 3.5 C 16.7 3.5 20.5 7.3 20.5 12 C 20.5 16.7 16.7 20.5 12 20.5 C 7.3 20.5 3.5 16.7 3.5 12 C 3.5 7.3 7.3 3.5 12 3.5 Z M 3.8 12 L 20.2 12 M 12 3.5 C 14.4 6 15.6 8.8 15.6 12 C 15.6 15.2 14.4 18 12 20.5 C 9.6 18 8.4 15.2 8.4 12 C 8.4 8.8 9.6 6 12 3.5 Z",
        "prompt_draft" to "M 15.8 4.2 L 19.8 8.2 L 9.2 18.8 L 4.5 19.5 L 5.2 14.8 Z M 13.4 6.6 L 17.4 10.6 M 13.5 19.5 L 20 19.5",
        "prompt_compare" to "M 12 4 L 12 19.5 M 8 19.5 L 16 19.5 M 5 7.5 L 19 7.5 M 6.2 7.5 L 3.8 13.2 C 4.5 14.4 7.9 14.4 8.6 13.2 Z M 17.8 7.5 L 15.4 13.2 C 16.1 14.4 19.5 14.4 20.2 13.2 Z",
        "prompt_digest" to "M 5.5 3.5 L 14.5 3.5 L 18.5 7.5 L 18.5 20.5 L 5.5 20.5 Z M 14.5 3.5 L 14.5 7.5 L 18.5 7.5 M 8.5 11.5 L 15.5 11.5 M 8.5 15 L 15.5 15 M 8.5 18 L 12.2 18",
        "prompt_research" to "M 12 3.5 C 16.7 3.5 20.5 7.3 20.5 12 C 20.5 16.7 16.7 20.5 12 20.5 C 7.3 20.5 3.5 16.7 3.5 12 C 3.5 7.3 7.3 3.5 12 3.5 Z M 15.6 8.4 L 13.6 13.6 L 8.4 15.6 L 10.4 10.4 Z",
        "prompt_brainstorm" to "M 4.5 6.5 L 6.3 8.3 L 9.5 5.1 M 12 7 L 19.5 7 M 4.5 12 L 6.3 13.8 L 9.5 10.6 M 12 12.5 L 19.5 12.5 M 4.5 17.5 L 6.3 19.3 L 9.5 16.1 M 12 18 L 17 18",
        "prompt_translate" to "M 4 6.5 L 11.5 6.5 M 7.8 4.2 L 7.8 6.5 M 9.8 6.5 C 9.2 9.8 7.2 12.4 4.5 14 M 6.2 9.2 C 7.5 11 9.3 12.6 11.2 13.6 M 13.2 19.5 L 16.4 11 L 19.6 19.5 M 14.3 16.8 L 18.5 16.8",
        "prompt_notes" to "M 4.5 5.5 L 19.5 5.5 L 19.5 9.5 L 4.5 9.5 Z M 6.5 9.5 L 6.5 18.5 C 6.5 19.3 7.2 20 8 20 L 16 20 C 16.8 20 17.5 19.3 17.5 18.5 L 17.5 9.5 M 9.5 13.5 L 14.5 13.5 M 9.5 16.5 L 13 16.5",

        // 8 项代码工作区场景指令
        "prompt_git_diff" to "M 10.5 4.2 C 14 4.2 16.8 7 16.8 10.5 C 16.8 14 14 16.8 10.5 16.8 C 7 16.8 4.2 14 4.2 10.5 C 4.2 7 7 4.2 10.5 4.2 Z M 15.2 15.2 L 20 20 M 8.3 10.5 L 12.7 10.5 M 10.5 8.3 L 10.5 12.7",
        "prompt_arch" to "M 12 3.8 L 20 8 L 12 12.2 L 4 8 Z M 4 12.2 L 12 16.4 L 20 12.2 M 4 16.2 L 12 20.4 L 20 16.2",
        "prompt_bug" to "M 9 7.5 L 9 6.5 C 9 4.8 10.3 3.5 12 3.5 C 13.7 3.5 15 4.8 15 6.5 L 15 7.5 M 8.5 7.5 L 15.5 7.5 C 16.9 7.5 18 8.6 18 10 L 18 14 C 18 17.3 15.3 20 12 20 C 8.7 20 6 17.3 6 14 L 6 10 C 6 8.6 7.1 7.5 8.5 7.5 Z M 12 10.8 L 12 20 M 6 10.5 L 3 9 M 6 14 L 2.8 14 M 18 10.5 L 21 9 M 18 14 L 21.2 14",
        "prompt_refactor" to "M 4.5 19.5 L 15.5 8.5 M 14.2 6.8 L 17.2 9.8 M 12 3.2 L 12 5.5 M 18.5 12 L 20.8 12 M 17.5 4.5 L 19 3 M 18.5 6.5 L 19.8 5.2 M 7 5 L 7.7 7.1 L 9.8 7.8 L 7.7 8.5 L 7 10.6 L 6.3 8.5 L 4.2 7.8 L 6.3 7.1 Z",
        "prompt_tests" to "M 9.2 3.5 L 14.8 3.5 M 10.2 3.5 L 10.2 9.2 L 5.4 17.8 C 4.8 18.9 5.6 20.2 6.8 20.2 L 17.2 20.2 C 18.4 20.2 19.2 18.9 18.6 17.8 L 13.8 9.2 L 13.8 3.5 M 7.6 15.2 L 16.4 15.2",
        "prompt_git_log" to "M 7 4 C 8.4 4 9.5 5.1 9.5 6.5 C 9.5 7.9 8.4 9 7 9 C 5.6 9 4.5 7.9 4.5 6.5 C 4.5 5.1 5.6 4 7 4 Z M 7 15 C 8.4 15 9.5 16.1 9.5 17.5 C 9.5 18.9 8.4 20 7 20 C 5.6 20 4.5 18.9 4.5 17.5 C 4.5 16.1 5.6 15 7 15 Z M 17.5 7 C 18.9 7 20 8.1 20 9.5 C 20 10.9 18.9 12 17.5 12 C 16.1 12 15 10.9 15 9.5 C 15 8.1 16.1 7 17.5 7 Z M 7 9 L 7 15 M 17.5 12 C 17.5 15.2 14.2 17.5 9.5 17.5",
        "prompt_security" to "M 12 3 L 19 6 L 19 11.8 C 19 16.4 15.9 19.7 12 21 C 8.1 19.7 5 16.4 5 11.8 L 5 6 Z M 9.2 12.2 L 11.2 14.2 L 15.2 10",
        "prompt_changelog" to "M 4.5 12.4 L 12.4 4.5 L 19.5 4.5 L 19.5 11.6 L 11.6 19.5 Z M 15.2 8.2 C 15.8 8.2 16.3 8.7 16.3 9.3 C 16.3 9.9 15.8 10.4 15.2 10.4 C 14.6 10.4 14.1 9.9 14.1 9.3 C 14.1 8.7 14.6 8.2 15.2 8.2 Z"
    )

    fun getPath(key: String): Path {
        if (key.startsWith("wf:")) {
            return WorkflowStyleCatalog.getPath(key.removePrefix("wf:"))
        }
        val resolved = if (paths.containsKey(key)) key else "slash_skill"
        return cache.computeIfAbsent(resolved) { k ->
            val d = paths[k] ?: paths["slash_skill"]!!
            PathParser().parsePathString(d).toPath()
        }
    }
}

@Composable
internal fun LaunchpadSvgIcon(
    svgKey: String,
    tint: Color,
    size: Dp = 14.dp,
    modifier: Modifier = Modifier
) {
    if (svgKey.startsWith("wf:slash:")) {
        WorkflowVectorIcon(
            iconKey = svgKey.removePrefix("wf:"),
            tint = tint,
            size = size,
            modifier = modifier
        )
        return
    }
    val path = remember(svgKey) { LaunchpadSvgCatalog.getPath(svgKey) }
    Canvas(modifier = modifier.size(size)) {
        val s = this.size.minDimension / 24f
        scale(scaleX = s, scaleY = s, pivot = Offset.Zero) {
            drawPath(
                path = path,
                color = tint,
                style = Stroke(
                    width = 1.95f,
                    cap = StrokeCap.Round,
                    join = StrokeJoin.Round
                )
            )
        }
    }
}

private sealed class LaunchCardAction {
    data class FillPrompt(val prompt: String) : LaunchCardAction()
    data class ApplyWorkflow(val prompt: String) : LaunchCardAction()
    data class SelectSlash(val option: SlashCommandOption) : LaunchCardAction()
}

private data class LaunchCardItem(
    val id: String,
    val svgKey: String,
    val tint: Color,
    val title: String,
    val subtitle: String,
    val action: LaunchCardAction,
    val shortcutItem: LaunchpadShortcutItem? = null
)

internal data class LaunchpadCoreSlashSpec(
    val name: String,
    val svgKey: String,
    val tintName: String,
    val tint: Color,
    val titleZh: String,
    val titleZhHant: String,
    val titleEn: String,
    val titleJa: String,
    val titleTr: String,
    val titleVi: String,
    val titleKo: String,
    val titlePtBR: String,
    val titleRu: String,
    val titleEs: String,
    val titleDe: String,
    val titleFr: String,
    val titleId: String,
    val titleTh: String,
    val titleIt: String,
    val titlePl: String,
    val titleAr: String,
    val titleUk: String,
    val titleHe: String,
    val titleMs: String,
    val subZh: String,
    val subZhHant: String,
    val subEn: String,
    val subJa: String,
    val subTr: String,
    val subVi: String,
    val subKo: String,
    val subPtBR: String,
    val subRu: String,
    val subEs: String,
    val subDe: String,
    val subFr: String,
    val subId: String,
    val subTh: String,
    val subIt: String,
    val subPl: String,
    val subAr: String,
    val subUk: String,
    val subHe: String,
    val subMs: String,
    val fallbackIcon: String
)

internal data class LaunchpadPromptSpec(
    val id: String,
    val svgKey: String,
    val tintName: String,
    val tint: Color,
    val titleZh: String,
    val titleZhHant: String,
    val titleEn: String,
    val titleJa: String,
    val titleTr: String,
    val titleVi: String,
    val titleKo: String,
    val titlePtBR: String,
    val titleRu: String,
    val titleEs: String,
    val titleDe: String,
    val titleFr: String,
    val titleId: String,
    val titleTh: String,
    val titleIt: String,
    val titlePl: String,
    val titleAr: String,
    val titleUk: String,
    val titleHe: String,
    val titleMs: String,
    val subZh: String,
    val subZhHant: String,
    val subEn: String,
    val subJa: String,
    val subTr: String,
    val subVi: String,
    val subKo: String,
    val subPtBR: String,
    val subRu: String,
    val subEs: String,
    val subDe: String,
    val subFr: String,
    val subId: String,
    val subTh: String,
    val subIt: String,
    val subPl: String,
    val subAr: String,
    val subUk: String,
    val subHe: String,
    val subMs: String,
    val promptZh: String,
    val promptZhHant: String,
    val promptEn: String,
    val promptJa: String,
    val promptTr: String,
    val promptVi: String,
    val promptKo: String,
    val promptPtBR: String,
    val promptRu: String,
    val promptEs: String,
    val promptDe: String,
    val promptFr: String,
    val promptId: String,
    val promptTh: String,
    val promptIt: String,
    val promptPl: String,
    val promptAr: String,
    val promptUk: String,
    val promptHe: String,
    val promptMs: String,
    val requiresDirtyFiles: Boolean = false
)

// 严禁洋红：统一 Indigo / Blue / Teal / Cyan / Amber / Emerald / Coral
internal val LP_INDIGO = Color(0xFF6366F1)
internal val LP_BLUE = Color(0xFF3B82F6)
internal val LP_TEAL = Color(0xFF14B8A6)
internal val LP_CYAN = Color(0xFF06B6D4)
internal val LP_AMBER = Color(0xFFF59E0B)
internal val LP_EMERALD = Color(0xFF22C55E)
internal val LP_CORAL = Color(0xFFEF4444)

internal val LAUNCHPAD_MID_CHAT_EXCLUDED = setOf("compact", "btw", "schedule", "browser")

internal val LAUNCHPAD_CORE_SLASH_POOL = listOf(
    LaunchpadCoreSlashSpec("plan", "slash_plan", "blue", LP_BLUE, "/plan 方案规划", "/plan 方案規劃", "/plan Architect", "/plan 実装計画", "/plan Mimari Plan", "/plan Lập kế hoạch", "/plan 설계 계획", "/plan Planejar", "/plan План", "/plan Planificar", "/plan Planen", "/plan Planifier", "/plan Rencana", "/plan วางแผน", "/plan Pianifica", "/plan Zaplanuj", "/plan تخطيط", "/plan План", "/plan תכנון", "/plan Rancang", "先出步骤与风险，确认再动手", "先出步驟與風險，確認再動手", "Align steps & risks before editing", "手順とリスクを固めてから着手", "Önce adımları ve riskleri netleştir", "Chốt các bước & rủi ro trước khi sửa", "수정 전 단계와 리스크를 먼저 합의", "Alinhe etapas e riscos antes de editar", "Согласуйте шаги и риски до правок", "Alinea pasos y riesgos antes de editar", "Schritte & Risiken vorab klären", "Définir étapes et risques avant d'éditer", "Susun langkah & risiko sebelum ubah", "วางขั้นตอนและความเสี่ยงก่อนลงมือ", "Definisci passi e rischi prima di agire", "Ustal kroki i ryzyka przed edycją", "حدّد الخطوات والمخاطر قبل التعديل", "Узгодьте кроки й ризики перед правками", "יישור קו על שלבים וסיכונים לפני עריכה", "Selaraskan langkah & risiko sebelum menyunting", "ballot"),
    LaunchpadCoreSlashSpec("grill-me", "slash_grill", "indigo", LP_INDIGO, "/grill-me 追问对齐", "/grill-me 追問對齊", "/grill-me Clarify", "/grill-me 深掘り", "/grill-me Netleştir", "/grill-me Hỏi ngược", "/grill-me 요구사항 정리", "/grill-me Esclarecer", "/grill-me Уточнить", "/grill-me Aclarar", "/grill-me Klären", "/grill-me Clarifier", "/grill-me Klarifikasi", "/grill-me ซักถาม", "/grill-me Chiarisci", "/grill-me Doprecyzuj", "/grill-me توضيح", "/grill-me Уточнити", "/grill-me חידוד", "/grill-me Perjelas", "逐轮反向提问，拆清模糊想法", "逐輪反向提問，拆清模糊想法", "Interactive Q&A to sharpen ideas", "逆質問で曖昧な要件を明確化", "Etkileşimli sorularla fikri keskinleştir", "Hỏi đáp từng bước để làm rõ ý tưởng", "역질문으로 모호한 아이디어를 명확히", "Perguntas interativas para refinar ideias", "Диалог с вопросами для уточнения идей", "Preguntas interactivas para afinar ideas", "Interaktives Q&A für klare Anforderungen", "Questions guidées pour affiner vos idées", "Tanya jawab interaktif perjelas ide", "ถาม-ตอบเจาะลึกเพื่อเคลียร์ไอเดีย", "Domande guidate per affinare l'idea", "Pytania doprecyzowujące pomysł", "أسئلة تفاعلية لبلورة الفكرة بوضوح", "Інтерактивні питання для уточнення ідей", "שאלות ותשובות אינטראקטיביות לחידוד רעיונות", "Soal jawab interaktif untuk menajamkan idea", "forum"),
    LaunchpadCoreSlashSpec("boost", "slash_boost", "amber", LP_AMBER, "/boost 深度攻坚", "/boost 深度攻堅", "/boost Deep Think", "/boost 徹底推論", "/boost Derin Analiz", "/boost Suy luận sâu", "/boost 심층 추론", "/boost Raciocínio", "/boost Анализ", "/boost Análisis", "/boost Analyse", "/boost Analyse", "/boost Analisis", "/boost คิดลึก", "/boost Analisi", "/boost Analiza", "/boost تفكير عميق", "/boost Аналіз", "/boost חשיבה עמוקה", "/boost Fikir Mendalam", "多视角深度推理与严格验证", "多視角深度推理與嚴格驗證", "Deep multi-angle reasoning & checks", "多角的な深い推論と厳格検証", "Çok açılı derin muhakeme ve kontrol", "Phân tích đa chiều & kiểm chứng chặt", "다각도 심층 추론과 엄격한 검증", "Raciocínio profundo e verificação rigorosa", "Глубокий анализ и строгие проверки", "Razonamiento profundo y validación", "Tiefes mehrstufiges Prüfen & Denken", "Raisonnement approfondi et contrôles stricts", "Penalaran mendalam & cek ketat", "วิเคราะห์หลายมุมและตรวจละเอียด", "Ragionamento approfondito e controlli", "Głębokie rozumowanie i ścisła kontrola", "استدلال عميق متعدد الزوايا وفحص دقيق", "Глибоке міркування та суворі перевірки", "חשיבה מעמיקה מזוויות שונות ובדיקות קפדניות", "Penaakulan pelbagai sudut & semakan ketat", "bolt"),
    LaunchpadCoreSlashSpec("goal", "slash_goal", "emerald", LP_EMERALD, "/goal 自律闭环", "/goal 自律閉環", "/goal Autonomous", "/goal 自律達成", "/goal Otonom", "/goal Tự chủ", "/goal 자율 완결", "/goal Autônomo", "/goal Автономно", "/goal Autónomo", "/goal Autonom", "/goal Autonome", "/goal Otonom", "/goal อัตโนมัติ", "/goal Autonomo", "/goal Autonomicznie", "/goal تلقائي", "/goal Автономно", "/goal אוטונומי", "/goal Autonomi", "持续迭代自检，达标才收工", "持續迭代自檢，達標才收工", "Iterate & self-verify until done", "目標達成まで自律検証を継続", "Bitene kadar yinele ve kendi doğrula", "Lặp lại & tự kiểm tra cho đến khi đạt", "목표 달성까지 반복·자가 검증", "Itere e verifique até concluir", "Итерации и самопроверка до результата", "Itera y autoverifica hasta completar", "Iteriert & prüft selbstständig bis fertig", "Itère et s'auto-vérifie jusqu'au bout", "Ulangi & cek mandiri hingga tuntas", "ทำซ้ำและตรวจเองจนกว่าจะสำเร็จ", "Itera e verifica finché è completo", "Iteruj i weryfikuj aż do ukończenia", "تكرار وتحقق ذاتي حتى الإنجاز التام", "Ітерації та самоперевірка до результату", "איטרציות ואימות עצמי עד להשלמה", "Ulang & sahkan sendiri hingga selesai", "timer"),
    LaunchpadCoreSlashSpec("teamwork", "slash_teamwork", "cyan", LP_CYAN, "/teamwork 团队协作", "/teamwork 團隊協作", "/teamwork Agents", "/teamwork 連携", "/teamwork Ekip", "/teamwork Phối hợp", "/teamwork 팀 협업", "/teamwork Equipe", "/teamwork Команда", "/teamwork Equipo", "/teamwork Team", "/teamwork Équipe", "/teamwork Tim", "/teamwork ทีม", "/teamwork Team", "/teamwork Zespół", "/teamwork فريق", "/teamwork Команда", "/teamwork סוכנים", "/teamwork Ejen", "多角色子 Agent 分工推进大任务", "多角色子 Agent 分工推進大任務", "Coordinate specialist subagents", "複数エージェントで分担推進", "Uzman subagent'larla görev bölüşümü", "Điều phối nhiều Subagent chuyên biệt", "전문 서브에이전트 협업 분담", "Coordene subagentes especialistas", "Координация профильных субагентов", "Coordina subagentes especialistas", "Spezialisierte Subagenten koordinieren", "Coordonner des sous-agents spécialisés", "Koordinasi subagen spesialis", "ประสานซับเอเจนต์เฉพาะทางช่วยกันทำ", "Coordina sub-agenti specializzati", "Koordynuj wyspecjalizowanych subagentów", "تنسيق وكلاء فرعيين متخصصين معاً", "Координація профільних субагентів", "תיאום תת-סוכנים מתמחים", "Selaraskan subejen pakar", "graph_2"),
    LaunchpadCoreSlashSpec("swarm", "slash_swarm", "amber", LP_AMBER, "/swarm 蜂群并发", "/swarm 蜂群並行", "/swarm Parallel", "/swarm 並列群", "/swarm Paralel", "/swarm Song song", "/swarm 병렬 스웜", "/swarm Paralelo", "/swarm Swarm", "/swarm Paralelo", "/swarm Parallel", "/swarm Parallèle", "/swarm Paralel", "/swarm ขนาน", "/swarm Parallelo", "/swarm Równolegle", "/swarm بالتوازي", "/swarm Паралельно", "/swarm במקביל", "/swarm Selari", "共享消息板多 Agent 协同攻坚", "共享訊息板多 Agent 協同攻堅", "Shared board for parallel workers", "共有ボードで並列エージェント実行", "Ortak panoda paralel Swarm çalışması", "Bảng chung cho nhiều tác nhân chạy song song", "공유 보드 기반 다중 에이전트 병렬 작업", "Quadro compartilhado para agentes paralelos", "Общая доска для параллельных агентов", "Tablero compartido para agentes paralelos", "Gemeinsames Board für parallele Agenten", "Tableau partagé pour agents en parallèle", "Papan bersama untuk agen paralel", "บอร์ดกลางให้หลายเอเจนต์ทำขนานกัน", "Bacheca condivisa per agenti paralleli", "Wspólna tablica dla równoległych agentów", "لوحة مشتركة للوكلاء المتوازيين", "Спільна дошка для паралельних агентів", "לוח משותף לעובדים מקביליים", "Papan kongsi untuk ejen selari", "swarm_bee"),
    LaunchpadCoreSlashSpec("workflow", "slash_workflow", "teal", LP_TEAL, "/workflow 编排流程", "/workflow 編排流程", "/workflow Pipeline", "/workflow 編成", "/workflow Akış", "/workflow Quy trình", "/workflow 파이프라인", "/workflow Pipeline", "/workflow Конвейер", "/workflow Flujo", "/workflow Pipeline", "/workflow Pipeline", "/workflow Pipeline", "/workflow ไปป์ไลน์", "/workflow Pipeline", "/workflow Potok", "/workflow مسار عمل", "/workflow Конвеєр", "/workflow צינור עבודה", "/workflow Aliran", "并行或流水线批量执行多阶段任务", "並行或流水線批次執行多階段任務", "Orchestrate staged agent pipelines", "多段階ワークフローを一括編成", "Aşamalı agent iş akışlarını orkestre et", "Điều phối chuỗi tác vụ nhiều giai đoạn", "다단계 에이전트 파이프라인 일괄 실행", "Orquestre pipelines de agentes por etapas", "Оркестрация поэтапных конвейеров агентов", "Orquesta flujos de agentes por etapas", "Mehrstufige Agenten-Pipelines steuern", "Orchestrer des pipelines multi-étapes", "Atur pipeline agen bertahap", "จัดลำดับไปป์ไลน์เอเจนต์หลายขั้น", "Orchestra pipeline multi-fase", "Orkiestruj wieloetapowe potoki agentów", "تنسيق مسارات وكلاء متعددة المراحل", "Оркестрація поетапних конвеєрів агентів", "תזמור צינורות עבודה רב-שלביים של סוכנים", "Atur saluran paip ejen berperingkat", "graph_2"),
    LaunchpadCoreSlashSpec("learn", "slash_learn", "amber", LP_AMBER, "/learn 沉淀经验", "/learn 沉澱經驗", "/learn Persist", "/learn 知見定着", "/learn Kalıcı Bilgi", "/learn Lưu kinh nghiệm", "/learn 규칙 저장", "/learn Persistir", "/learn Запомнить", "/learn Guardar", "/learn Merken", "/learn Mémoriser", "/learn Simpan", "/learn บันทึกกฎ", "/learn Salva regole", "/learn Zapamiętaj", "/learn حفظ القواعد", "/learn Зберегти", "/learn שמירה", "/learn Simpan", "将踩坑与规范固化，后续自动生效", "將踩坑與規範固化，後續自動生效", "Save lessons & rules for future chats", "学びやルールを今後の会話に定着", "Kuralları sonraki sohbetlere kaydet", "Lưu bài học & quy tắc cho phiên sau", "교훈과 규칙을 향후 대화에 자동 반영", "Salve lições e regras para futuras conversas", "Сохраните правила для будущих чатов", "Guarda lecciones y reglas para futuros chats", "Regeln & Erkenntnisse dauerhaft speichern", "Enregistrer règles et leçons durables", "Simpan aturan untuk obrolan nanti", "จำบทเรียนและกฎไว้ใช้ในแชทถัดไป", "Salva lezioni e regole per chat future", "Zapisz wnioski i zasady na przyszłość", "احفظ الدروس والقواعد للمحادثات القادمة", "Збережіть висновки й правила на майбутнє", "שמירת תובנות וכללים לשיחות הבאות", "Simpan pengajaran & peraturan untuk sembang akan datang", "lightbulb_2"),
    LaunchpadCoreSlashSpec("automation", "slash_automation", "blue", LP_BLUE, "/automation 定时任务", "/automation 定時任務", "/automation Cron", "/automation 定期", "/automation Cron", "/automation Lịch định kỳ", "/automation 정기 작업", "/automation Cron", "/automation Cron", "/automation Cron", "/automation Cron", "/automation Cron", "/automation Cron", "/automation ตั้งเวลา", "/automation Cron", "/automation Cron", "/automation جدولة", "/automation Розклад", "/automation תזמון", "/automation Jadual", "创建周期巡检或定时提醒任务", "建立週期巡檢或定時提醒任務", "Create recurring background schedules", "定期巡回やリマインドを自動化", "Yinelenen arka plan görevleri oluştur", "Tạo tác vụ nền định kỳ hoặc nhắc lịch", "반복 백그라운드 점검·알림 예약", "Crie agendamentos recorrentes em segundo plano", "Настройте регулярные фоновые задачи", "Crea tareas recurrentes en segundo plano", "Wiederkehrende Hintergrund-Tasks anlegen", "Créer des tâches récurrentes en fond", "Buat jadwal rutin di latar belakang", "สร้างงานเบื้องหลังตามรอบเวลา", "Crea pianificazioni ricorrenti in background", "Twórz cykliczne zadania w tle", "أنشئ مهام خلفية مجدولة متكررة", "Створення регулярних фонових завдань", "יצירת משימות רקע מתוזמנות החוזרות על עצמן", "Cipta jadual latar belakang berulang", "schedule")
)

internal val LAUNCHPAD_PURE_CHAT_PROMPT_POOL = listOf(
    LaunchpadPromptSpec("pure_fact_check", "prompt_fact_check", "blue", LP_BLUE, "联网核查资讯", "聯網核查資訊", "Web Fact-Check", "最新情報を検証", "Doğrulama & Kaynak", "Kiểm chứng tin tức", "웹 팩트체크", "Checagem na Web", "Проверка фактов", "Verificar datos", "Faktencheck", "Vérifier l'info", "Cek Fakta Web", "เช็กข้อเท็จจริง", "Verifica fatti web", "Weryfikacja faktów", "التحقق من الأخبار", "Перевірка фактів", "בדיקת עובדות", "Semak Fakta Web", "交叉验证最新进展与来源", "交叉驗證最新進展與來源", "Verify latest updates & sources", "信頼できる情報源で事実確認", "Son gelişmeleri kaynaklarla doğrula", "Đối chiếu cập nhật mới nhất & nguồn tin", "최신 소식과 신뢰 출처 교차 검증", "Verifique fontes e novidades recentes", "Сверка новостей и источников", "Verifica novedades y fuentes", "Aktuelle Fakten & Quellen prüfen", "Recouper les sources et faits récents", "Verifikasi info terbaru & sumber", "ตรวจสอบความคืบหน้าและแหล่งอ้างอิง", "Controlla ultimi aggiornamenti e fonti", "Sprawdź najnowsze informacje i źródła", "تحقق من آخر المستجدات والمصادر", "Перевірка останніх новин і джерел", "אימות עדכונים אחרונים ומקורות", "Sahkan perkembangan terkini & sumber", "请帮我联网核查以下消息的最新进展，并附上权威来源交叉印证：", "請幫我聯網核查以下訊息的最新進展，並附上權威來源交叉印證：", "Please verify the latest updates and cross-check reliable sources for: ", "以下の件の最新状況と信頼できる情報源を突き合わせて確認してください：", "Lütfen şu konuyla ilgili son gelişmeleri güvenilir kaynaklarla çapraz doğrulayarak kontrol et: ", "Hãy tìm kiếm trực tuyến để xác minh diễn biến mới nhất và đối chiếu các nguồn đáng tin cậy về: ", "다음 내용의 최신 동향을 웹에서 확인하고 신뢰할 수 있는 출처로 교차 검증해 주세요: ", "Por favor, verifique as atualizações mais recentes e cruze fontes confiáveis sobre: ", "Проверьте последние обновления в сети и сверьте надёжные источники по теме: ", "Por favor, verifica las últimas novedades y contrasta fuentes confiables sobre: ", "Bitte prüfe die neuesten Entwicklungen online und vergleiche verlässliche Quellen zu: ", "Veuillez vérifier les dernières informations en ligne et recouper des sources fiables sur : ", "Tolong verifikasi perkembangan terbaru dan cek silang dari sumber tepercaya mengenai: ", "ช่วยค้นหาและตรวจสอบความคืบหน้าล่าสุด พร้อมเทียบเคียงแหล่งข้อมูลที่น่าเชื่อถือเกี่ยวกับ: ", "Verifica online gli ultimi aggiornamenti e confronta fonti affidabili su: ", "Sprawdź w sieci najnowsze informacje i zweryfikuj wiarygodne źródła na temat: ", "يرجى التحقق عبر الإنترنت من أحدث المستجدات ومقاطعة المصادر الموثوقة حول: ", "Перевірте в мережі останні оновлення та звірте надійні джерела щодо: ", "אנא אמת את העדכונים האחרונים והצלב מול מקורות אמינים בנושא: ", "Sila sahkan perkembangan terkini dalam talian dan semak silang sumber yang boleh dipercayai bagi: "),
    LaunchpadPromptSpec("pure_draft", "prompt_draft", "teal", LP_TEAL, "起草与润色", "起草與潤飾", "Draft & Polish", "下書き・推敲", "Taslak & Düzenle", "Soạn & trau chuốt", "초안 작성·다듬기", "Redigir e Revisar", "Черновик и правка", "Redactar y pulir", "Entwerfen & Feinschliff", "Rédiger et polir", "Tulis & Poles", "ร่างและเกลาเนื้อหา", "Scrivi e rifinisci", "Szkic i redakcja", "صياغة وتحسين", "Чернетка й правка", "טיוטה וליטוש", "Draf & Kemaskan", "文章 / 公告 / 邮件 / 提纲", "文章 / 公告 / 郵件 / 大綱", "Articles, notes, emails & outlines", "記事・お知らせ・メール・構成案", "Yazı, duyuru, e-posta ve taslaklar", "Bài viết, thông báo, email & dàn ý", "글·공지·이메일·개요 작성", "Artigos, avisos, e-mails e tópicos", "Статьи, письма, анонсы и планы", "Artículos, notas, correos y esquemas", "Texte, Notizen, E-Mails & Gliederungen", "Articles, notes, e-mails et plans", "Artikel, catatan, email & kerangka", "บทความ โน้ต อีเมล และโครงเรื่อง", "Articoli, note, email e scalette", "Artykuły, notatki, e-maile i konspekty", "مقالات وملاحظات ورسائل بريدية وخطوط عريضة", "Статті, нотатки, листи та плани", "מאמרים, הערות, אימיילים וראשי פרקים", "Artikel, nota, e-mel & rangka", "帮我起草并润色一段清晰自然的内容，主题是：", "幫我起草並潤飾一段清晰自然的內容，主題是：", "Help me draft and polish a clear, natural piece about: ", "次のテーマについて自然で分かりやすい文章を作成・推敲してください：", "Şu konuda akıcı ve doğal bir metin taslağı oluşturup düzenlememe yardım et: ", "Hãy giúp tôi soạn thảo và trau chuốt một nội dung rõ ràng, tự nhiên về chủ đề: ", "다음 주제로 명확하고 자연스러운 글을 초안 작성하고 다듬어 주세요: ", "Ajude-me a redigir e aprimorar um texto claro e natural sobre: ", "Помогите написать и отредактировать ясный, естественный текст на тему: ", "Ayúdame a redactar y pulir un texto claro y natural sobre: ", "Hilf mir, einen klaren, natürlichen Text zu entwerfen und zu verfeinern über: ", "Aide-moi à rédiger et peaufiner un texte clair et naturel sur : ", "Bantu saya menyusun dan memoles tulisan yang jelas dan alami tentang: ", "ช่วยร่างและเกลาข้อความให้ชัดเจนและเป็นธรรมชาติเกี่ยวกับหัวข้อ: ", "Aiutami a scrivere e rifinire un testo chiaro e naturale su: ", "Pomóż mi napisać i dopracować przejrzysty, naturalny tekst na temat: ", "ساعدني في صياغة وتحسين نص واضح وطبيعي حول الموضوع التالي: ", "Допоможіть написати й відредагувати чіткий, природний текст на тему: ", "עזור לי לנסח וללטש טקסט ברור וטבעי בנושא: ", "Bantu saya mendraf dan mengemaskan tulisan yang jelas serta semula jadi mengenai: "),
    LaunchpadPromptSpec("pure_compare", "prompt_compare", "amber", LP_AMBER, "多维方案对比", "多維方案比較", "Compare Options", "多角的に比較", "Seçenekleri Karşılaştır", "So sánh phương án", "옵션 다각도 비교", "Comparar Opções", "Сравнить варианты", "Comparar opciones", "Optionen vergleichen", "Comparer", "Bandingkan Opsi", "เทียบทางเลือก", "Confronta opzioni", "Porównaj opcje", "مقارنة الخيارات", "Порівняти варіанти", "השוואת אפשרויות", "Bandingkan Pilihan", "权衡利弊、成本与风险", "權衡利弊、成本與風險", "Weigh pros, cons, cost & risk", "利点・コスト・リスクを比較整理", "Artı, eksi, maliyet ve risk analizi", "Cân nhắc ưu nhược, chi phí & rủi ro", "장단점·비용·리스크 비교 정리", "Avalie prós, contras, custo e risco", "Плюсы, минусы, затраты и риски", "Evalúa pros, contras, costo y riesgo", "Vor-/Nachteile, Kosten & Risiken abwägen", "Peser pour, contre, coût et risque", "Timbang pro, kontra, biaya & risiko", "ชั่งข้อดี ข้อเสีย ต้นทุน และความเสี่ยง", "Valuta pro, contro, costi e rischi", "Oceń zalety, wady, koszty i ryzyka", "وازن بين المزايا والعيوب والتكلفة والمخاطر", "Зважте плюси, мінуси, витрати й ризики", "שקילת יתרונות, חסרונות, עלות וסיכון", "Timbang kebaikan, keburukan, kos & risiko", "请从利弊、成本与风险角度对比以下方案，并给出建议：", "請從利弊、成本與風險角度比較以下方案，並給出建議：", "Please compare these options across pros, cons, cost, and risk, then recommend one: ", "以下の案をメリット・コスト・リスクの観点で比較し、推奨案を示してください：", "Lütfen şu seçenekleri artı, eksi, maliyet ve risk açısından karşılaştırıp önerini paylaş: ", "Hãy so sánh các phương án sau theo ưu/nhược điểm, chi phí và rủi ro, sau đó đề xuất lựa chọn tốt nhất: ", "다음 선택지들을 장단점, 비용, 리스크 관점에서 비교하고 추천안을 제시해 주세요: ", "Compare estas opções em prós, contras, custo e risco, e recomende a melhor: ", "Сравните эти варианты по плюсам, минусам, затратам и рискам и дайте рекомендацию: ", "Compara estas opciones según pros, contras, costo y riesgo, y recomienda la mejor: ", "Bitte vergleiche diese Optionen nach Vor-/Nachteilen, Kosten und Risiken und gib eine Empfehlung: ", "Compare ces options selon les avantages, inconvénients, coûts et risques, puis recommande la meilleure : ", "Bandingkan opsi berikut dari sisi pro, kontra, biaya, dan risiko, lalu berikan rekomendasi: ", "ช่วยเปรียบเทียบทางเลือกเหล่านี้ทั้งข้อดี ข้อเสีย ต้นทุน และความเสี่ยง พร้อมแนะนำทางที่เหมาะสมที่สุด: ", "Confronta queste opzioni per pro, contro, costi e rischi, poi consiglia la migliore: ", "Porównaj te opcje pod kątem zalet, wad, kosztów i ryzyka, a następnie wskaż najlepszą: ", "قارن بين الخيارات التالية من حيث المزايا والعيوب والتكلفة والمخاطر ثم أوصِ بأفضلها: ", "Порівняйте ці варіанти за перевагами, недоліками, витратами й ризиками та порадьте найкращий: ", "אנא השווה בין האפשרויות הבאות לפי יתרונות, חסרונות, עלות וסיכון והמלץ על אחת: ", "Sila bandingkan pilihan berikut dari segi kebaikan, keburukan, kos dan risiko, kemudian cadangkan yang terbaik: "),
    LaunchpadPromptSpec("pure_digest", "prompt_digest", "indigo", LP_INDIGO, "长文精读提炼", "長文精讀提煉", "Distill Long Text", "長文の要点抽出", "Uzun Metin Özeti", "Tóm lược bài dài", "긴 글 핵심 요약", "Resumir Texto Longo", "Выжимка текста", "Resumir texto", "Text verdichten", "Résumer un texte", "Ringkas Teks", "สรุปบทความยาว", "Sintetizza testo", "Streść długi tekst", "تلخيص النصوص الطويلة", "Вижимка тексту", "זיקוק טקסט ארוך", "Ringkas Teks Panjang", "抓核心结论与关键数据", "抓核心結論與關鍵資料", "Extract key takeaways & figures", "核心結論と重要データを整理", "Temel çıkarımlar ve kritik veriler", "Rút ra kết luận chính & số liệu quan trọng", "핵심 결론과 주요 수치 추출", "Extraia conclusões e dados-chave", "Главные выводы и ключевые цифры", "Extrae conclusiones y cifras clave", "Kernaussagen & Kennzahlen extrahieren", "Extraire points clés et chiffres", "Ambil poin utama & angka penting", "ดึงข้อสรุปหลักและตัวเลขสำคัญ", "Estrai conclusioni chiave e dati", "Wyciągnij kluczowe wnioski i dane", "استخلص الاستنتاجات والأرقام الأساسية", "Виділіть головні висновки й ключові цифри", "חילוץ מסקנות מפתח ונתונים עיקריים", "Ekstrak kesimpulan utama & angka penting", "请帮我精读下面内容，提炼核心结论、关键数据与潜在漏洞：", "請幫我精讀下面內容，提煉核心結論、關鍵資料與潛在漏洞：", "Please read the following closely and extract key conclusions, data, and blind spots: ", "以下の内容を精読し、核心結論・主要データ・見落としを抽出してください：", "Lütfen aşağıdaki metni dikkatlice inceleyip ana sonuçları, önemli verileri ve kör noktaları çıkar: ", "Hãy đọc kỹ nội dung sau và rút ra kết luận chính, số liệu quan trọng cùng những điểm còn thiếu sót: ", "아래 내용을 정독하고 핵심 결론, 주요 데이터, 놓치기 쉬운 맹점을 정리해 주세요: ", "Leia o conteúdo abaixo com atenção e extraia as conclusões principais, dados e pontos cegos: ", "Внимательно прочтите текст ниже и выделите главные выводы, ключевые данные и слепые зоны: ", "Lee el siguiente texto con atención y extrae conclusiones clave, datos y puntos ciegos: ", "Bitte lies den folgenden Text genau und extrahiere Kernaussagen, Daten und blinde Flecken: ", "Lis attentivement le contenu suivant et extrais les conclusions clés, les chiffres et les angles morts : ", "Baca konten berikut secara saksama lalu sarikan kesimpulan utama, data penting, dan celah yang terlewat: ", "ช่วยอ่านเนื้อหาด้านล่างอย่างละเอียด แล้วสรุปประเด็นหลัก ตัวเลขสำคัญ และจุดที่อาจมองข้าม: ", "Leggi attentamente il testo seguente ed estrai conclusioni chiave, dati e punti ciechi: ", "Przeczytaj uważnie poniższy tekst i wyciągnij kluczowe wnioski, dane oraz luki: ", "اقرأ النص التالي بعناية واستخلص الاستنتاجات الرئيسية والأرقام المهمة والنقاط المغفلة: ", "Уважно прочитайте наведений нижче текст і виділіть головні висновки, ключові дані та прогалини: ", "אנא קרא בעיון את התוכן הבא וחלץ מסקנות מרכזיות, נתונים ונקודות עיוורון: ", "Sila baca kandungan berikut dengan teliti dan ekstrak kesimpulan utama, data penting serta titik buta: "),
    LaunchpadPromptSpec("pure_research", "prompt_research", "cyan", LP_CYAN, "深度专题调研", "深度專題調研", "Topic Deep Dive", "テーマ徹底調査", "Derin Araştırma", "Nghiên cứu chuyên sâu", "주제 심층 조사", "Pesquisa Profunda", "Разбор темы", "Análisis a fondo", "Themen-Deep-Dive", "Étude de fond", "Riset Mendalam", "เจาะลึกหัวข้อ", "Approfondimento", "Analiza tematu", "بحث معمّق", "Глибокий розбір", "מחקר מעמיק", "Kajian Mendalam", "梳理来龙去脉与现状趋势", "梳理來龍去脈與現況趨勢", "Map background, status & trends", "背景・現状・今後の動向を整理", "Arka plan, mevcut durum ve trendler", "Hệ thống bối cảnh, hiện trạng & xu hướng", "배경·현황·핵심 트렌드 체계 정리", "Mapeie contexto, cenário e tendências", "Контекст, текущее состояние и тренды", "Mapea contexto, estado y tendencias", "Hintergrund, Status & Trends analysieren", "Contexte, état actuel et tendances", "Petakan latar, status & tren", "เรียงลำดับที่มา สถานะ และแนวโน้ม", "Mappa contesto, stato e trend", "Zmapuj tło, stan obecny i trendy", "ارسم الخلفية والوضع الراهن والاتجاهات", "Окресліть контекст, поточний стан і тренди", "מיפוי רקע, מצב נוכחי ומגמות", "Petakan latar belakang, status & trend", "请帮我做一次系统的专题调研，梳理背景、现状与关键趋势：", "請幫我做一次系統的專題調研，梳理背景、現況與關鍵趨勢：", "Please run a structured deep dive covering background, current state, and key trends on: ", "次のテーマについて背景・現状・主要トレンドを体系的に調査してください：", "Lütfen şu konuda arka planı, güncel durumu ve temel trendleri kapsayan yapılandırılmış bir araştırma yap: ", "Hãy thực hiện nghiên cứu có hệ thống về bối cảnh, hiện trạng và xu hướng chính của chủ đề: ", "다음 주제에 대해 배경, 현황, 핵심 트렌드를 체계적으로 심층 조사해 주세요: ", "Faça uma análise estruturada cobrindo contexto, estado atual e tendências sobre: ", "Проведите структурированный разбор темы (контекст, текущее состояние и ключевые тренды): ", "Realiza un análisis estructurado sobre contexto, estado actual y tendencias clave de: ", "Bitte erstelle eine strukturierte Tiefenanalyse zu Hintergrund, aktuellem Stand und Trends von: ", "Réalise une analyse structurée couvrant le contexte, l'état actuel et les grandes tendances de : ", "Lakukan riset terstruktur yang mencakup latar belakang, kondisi terkini, dan tren utama tentang: ", "ช่วยทำการศึกษาเชิงลึกอย่างเป็นระบบ ครอบคลุมที่มา สถานะปัจจุบัน และแนวโน้มสำคัญของ: ", "Svolgi un approfondimento strutturato su contesto, stato attuale e trend chiave di: ", "Przeprowadź uporządkowaną analizę tła, obecnego stanu i kluczowych trendów dla: ", "أجرِ دراسة معمّقة ومنظمة تغطي الخلفية والوضع الحالي وأهم الاتجاهات حول: ", "Проведіть структурований аналіз контексту, поточного стану та ключових трендів щодо: ", "אנא בצע סקירה מעמיקה ומסודרת הכוללת רקע, מצב נוכחי ומגמות מרכזיות בנושא: ", "Sila jalankan kajian mendalam berstruktur yang merangkumi latar belakang, keadaan semasa dan trend utama mengenai: "),
    LaunchpadPromptSpec("pure_brainstorm", "prompt_brainstorm", "emerald", LP_EMERALD, "拆解模糊想法", "拆解模糊想法", "Shape Rough Ideas", "アイデア具体化", "Fikri Şekillendir", "Cụ thể hóa ý tưởng", "아이디어 구체화", "Estruturar Ideias", "Оформить идею", "Estructurar ideas", "Ideen schärfen", "Structurer l'idée", "Urai Ide Awal", "แตกไอเดียให้ชัด", "Struttura idee", "Uporządkuj pomysł", "بلورة الأفكار", "Оформити ідею", "גיבוש רעיונות", "Susun Idea Awal", "把灵感变成可执行清单", "把靈感變成可執行清單", "Turn sparks into action checklists", "着想を実行可能な手順へ分解", "Ham fikirleri aksiyon listesine çevir", "Biến ý tưởng sơ khởi thành danh sách hành động", "막연한 착상을 실행 체크리스트로", "Transforme rascunhos em planos de ação", "Превратить задумку в план действий", "Convierte ideas en listas accionables", "Aus ersten Ideen klare Checklisten machen", "Transformer une idée en plan d'action", "Ubah ide jadi daftar aksi nyata", "เปลี่ยนไอเดียเป็นรายการลงมือทำ", "Trasforma spunti in checklist operative", "Zamień szkic w listę działań", "حوّل الأفكار الأولية إلى خطوات عملية", "Перетворіть задум на план дій", "הפיכת ניצוצות לרשימת פעולות ישימה", "Tukarkan idea awal kepada senarai tindakan", "我有一个初步想法，请帮我拆解关键问题并整理成行动清单：", "我有一個初步想法，請幫我拆解關鍵問題並整理成行動清單：", "I have a rough idea—help me break down the key questions into an actionable checklist: ", "まだ曖昧なアイデアがあります。論点を分解し実行リストに整理してください：", "Aklımda taslak bir fikir var; kritik soruları ayrıştırıp uygulanabilir bir kontrol listesine dönüştürmeme yardım et: ", "Tôi có một ý tưởng sơ khởi—hãy giúp tôi tách các câu hỏi then chốt thành danh sách hành động cụ thể: ", "초기 아이디어가 있어요. 핵심 쟁점을 분해해 실행 가능한 체크리스트로 정리해 주세요: ", "Tenho uma ideia inicial — ajude-me a quebrar as questões-chave em uma lista prática de ações: ", "У меня есть черновая идея — помогите разобрать ключевые вопросы и составить план действий: ", "Tengo una idea inicial; ayúdame a desglosar las preguntas clave en una lista de acciones: ", "Ich habe eine grobe Idee — hilf mir, die Kernfragen in eine umsetzbare Checkliste zu gliedern: ", "J'ai une première idée — aide-moi à décomposer les questions clés en liste d'actions concrètes : ", "Saya punya ide awal — bantu pecah pertanyaan kuncinya menjadi daftar tindakan yang bisa dijalankan: ", "ฉันมีไอเดียเบื้องต้น ช่วยแยกประเด็นสำคัญและจัดเป็นเช็กลิสต์ที่ลงมือทำได้จริง: ", "Ho un'idea iniziale — aiutami a scomporre le domande chiave in una checklist operativa: ", "Mam wstępny pomysł — pomóż rozbić kluczowe kwestie na konkretną listę działań: ", "لديّ فكرة أولية؛ ساعدني في تفكيك الأسئلة المحورية وتحويلها إلى قائمة مهام عملية: ", "У мене є попередня ідея — допоможіть розкласти ключові питання на практичний план дій: ", "יש לי רעיון ראשוני — עזור לי לפרק את השאלות המרכזיות לרשימת משימות ישימה: ", "Saya ada idea awal — bantu saya pecahkan soalan utama kepada senarai semak tindakan: "),
    LaunchpadPromptSpec("pure_translate", "prompt_translate", "blue", LP_BLUE, "地道翻译润色", "道地翻譯潤飾", "Natural Translation", "自然な翻訳推敲", "Doğal Çeviri", "Dịch tự nhiên", "자연스러운 번역", "Tradução Natural", "Живой перевод", "Traducir y pulir", "Text übersetzen", "Traduire et polir", "Terjemah Alami", "แปลและเกลาภาษา", "Traduci e rifinisci", "Naturalne tłumaczenie", "ترجمة طبيعية", "Природний переклад", "תרגום טבעי", "Terjemahan Semula Jadi", "保留原意与语境的自然表达", "保留原意與語境的自然表達", "Idiomatic phrasing with exact nuance", "ニュアンスを保った自然な表現", "Anlam ve tonu koruyan akıcı çeviri", "Diễn đạt tự nhiên, giữ đúng sắc thái", "원래 뉘앙스와 어조를 살린 번역", "Fluência idiomática mantendo o tom", "Живой слог с сохранением оттенков", "Fraseo idiomático con el matiz exacto", "Idiomatisch präzise mit richtigem Ton", "Formulation naturelle et nuancée", "Bahasa luwes dengan nuansa tepat", "สำนวนเป็นธรรมชาติ คงความหมายเดิม", "Resa idiomatica con tono e sfumature", "Idiomatyczny styl i wierny ton", "صياغة سلسة تحفظ المعنى والدقة", "Живий стиль із точними нюансами", "ניסוח קולח תוך שמירה על הדקויות", "Gaya bahasa semula jadi mengekalkan nuansa", "请将下面内容地道地翻译并润色，保持自然专业语气：", "請將下面內容道地地翻譯並潤飾，保持自然專業語氣：", "Please translate and polish the following naturally while preserving nuance and tone: ", "以下の内容を元の意図と専門的なトーンを保って自然に翻訳・推敲してください：", "Lütfen aşağıdaki metni anlam inceliğini ve profesyonel tonunu koruyarak doğal bir dille çevir ve düzenle: ", "Hãy dịch tự nhiên và trau chuốt nội dung sau, giữ nguyên sắc thái và văn phong chuyên nghiệp: ", "아래 내용을 원래 뉘앙스와 전문적인 어조를 유지하면서 자연스럽게 번역하고 다듬어 주세요: ", "Traduza e refine o texto abaixo de forma natural, preservando nuances e o tom profissional: ", "Переведите и отшлифуйте текст ниже естественно, сохранив смысл и профессиональный тон: ", "Traduce y pule el siguiente texto de forma natural, conservando los matices y el tono profesional: ", "Bitte übersetze und verfeinere den folgenden Text natürlich unter Wahrung von Nuancen und Ton: ", "Traduis et peaufine naturellement le texte suivant en préservant le ton et les nuances : ", "Terjemahkan dan poles teks berikut secara alami dengan tetap menjaga nuansa dan nada profesional: ", "ช่วยแปลและเกลาข้อความต่อไปนี้ให้เป็นธรรมชาติ โดยคงความหมายเดิมและน้ำเสียงที่เป็นมืออาชีพ: ", "Traduci e rifinisci in modo naturale questo testo preservando sfumature e tono professionale: ", "Przetłumacz i wygładź poniższy tekst naturalnie, zachowując niuanse i profesjonalny ton: ", "ترجم النص التالي وحسّن صياغته بأسلوب طبيعي واحترافي مع الحفاظ على دقة المعنى: ", "Перекладіть і відшліфуйте наведений нижче текст природно, зберігши нюанси та професійний тон: ", "אנא תרגם ולטש את הטקסט הבא באופן טבעי תוך שמירה על הניואנסים והטון המקצועי: ", "Sila terjemah dan kemaskan teks berikut secara semula jadi sambil mengekalkan nuansa dan nada profesional: "),
    LaunchpadPromptSpec("pure_notes", "prompt_notes", "teal", LP_TEAL, "零散记录整理", "零散記錄整理", "Organize Notes", "メモを構造化", "Notları Düzenle", "Sắp xếp ghi chú", "메모 구조화", "Organizar Notas", "Разобрать заметки", "Organizar notas", "Notizen ordnen", "Trier des notes", "Rapikan Catatan", "จัดระเบียบบันทึก", "Ordina note", "Uporządkuj notatki", "تنظيم الملاحظات", "Впорядкувати нотатки", "ארגון הערות", "Susun Nota", "转成结构化纪要与待办", "轉成結構化紀要與待辦", "Structure minutes, decisions & TODOs", "議事録・決定事項・TODO化", "Kararlar ve yapılacaklar listesi çıkar", "Chuyển thành biên bản, quyết định & việc cần làm", "결정 사항과 할 일 목록으로 정리", "Estruture atas, decisões e tarefas", "Превратить в протокол, решения и задачи", "Estructura actas, decisiones y tareas", "Protokolle, Beschlüsse & To-dos ordnen", "Structurer décisions et tâches", "Susun ringkasan, keputusan & tugas", "จัดเป็นสรุป ข้อตกลง และรายการงาน", "Struttura verbali, decisioni e TODO", "Zamień w podsumowanie, decyzje i TODO", "نظّمها في ملخص وقرارات ومهام", "Структуруйте підсумки, рішення й TODO", "ארגון סיכומים, החלטות ומשימות", "Susun minit, keputusan & tugasan", "请把以下零散记录整理成结构化纪要，列出结论与下一步待办：", "請把以下零散記錄整理成結構化紀要，列出結論與下一步待辦：", "Please turn these rough notes into structured minutes with decisions and next actions: ", "以下の断片メモを構造化し、結論と次のアクション一覧にまとめてください：", "Lütfen bu dağınık notları kararları ve sonraki adımları içeren düzenli bir özet haline getir: ", "Hãy sắp xếp các ghi chú rời rạc sau thành biên bản có cấu trúc kèm kết luận và việc cần làm tiếp theo: ", "아래 단편 메모들을 결정 사항과 다음 할 일이 담긴 구조화된 회의록으로 정리해 주세요: ", "Organize estas anotações soltas em uma ata estruturada com decisões e próximos passos: ", "Превратите эти разрозненные заметки в структурированное резюме с решениями и следующими шагами: ", "Convierte estas notas sueltas en un resumen estructurado con decisiones y próximos pasos: ", "Bitte strukturiere diese losen Notizen in ein klares Protokoll mit Beschlüssen und nächsten Schritten: ", "Transforme ces notes brutes en compte rendu structuré avec les décisions et prochaines actions : ", "Ubah catatan acak ini menjadi notulen terstruktur lengkap dengan keputusan dan tindak lanjut: ", "ช่วยจัดระเบียบบันทึกเหล่านี้ให้เป็นรายงานสรุปที่มีโครงสร้าง พร้อมข้อสรุปและงานขั้นถัดไป: ", "Trasforma questi appunti sparsi in un verbale strutturato con decisioni e prossime azioni: ", "Zamień te luźne notatki w uporządkowane podsumowanie z decyzjami i kolejnymi krokami: ", "حوّل هذه الملاحظات المتفرقة إلى ملخص منظم يتضمن القرارات والخطوات التالية: ", "Перетворіть ці розрізнені нотатки на структурований підсумок із рішеннями та подальшими діями: ", "אנא הפוך את ההערות הגולמיות האלו לסיכום מסודר עם החלטות וצעדים הבאים: ", "Sila susun nota kasar ini menjadi minit berstruktur lengkap dengan keputusan dan tindakan seterusnya: ")
)

internal val LAUNCHPAD_WORKSPACE_PROMPT_POOL = listOf(
    LaunchpadPromptSpec("ws_git_diff", "prompt_git_diff", "amber", LP_AMBER, "审查未提交改动", "審查未提交變更", "Review Dirty Diff", "未コミット変更確認", "Diff İncele", "Xem diff chưa commit", "미커밋 변경 검토", "Revisar Diff Local", "Ревью git diff", "Revisar diff local", "Git-Diff prüfen", "Revoir git diff", "Cek Git Diff", "ตรวจ Git Diff", "Verifica Git Diff", "Sprawdź Git Diff", "مراجعة Git Diff", "Перегляд Git Diff", "סקירת Git Diff", "Semak Git Diff", "检查 git diff 风险与优化", "檢查 git diff 風險與最佳化", "Inspect git diff risks & fixes", "git diff のリスクと改善確認", "git diff riskleri ve iyileştirmeler", "Kiểm tra rủi ro & tối ưu git diff", "git diff 리스크 및 개선점 점검", "Verifique riscos e melhorias no git diff", "Проверить риски и правки в git diff", "Revisa riesgos y mejoras en git diff", "Risiken & Fixes im git diff prüfen", "Vérifier risques et correctifs du diff", "Periksa risiko & perbaikan git diff", "ตรวจความเสี่ยงและจุดแก้ใน git diff", "Controlla rischi e migliorie nel git diff", "Sprawdź ryzyka i poprawki w git diff", "افحص مخاطر git diff واقتراحات التحسين", "Перевірте ризики та покращення в git diff", "בדיקת סיכונים ותיקונים ב-git diff", "Semak risiko & penambahbaikan git diff", "请先检查当前未提交的改动，指出潜在风险并给出优化建议", "請先檢查目前未提交的變更，指出潛在風險並給出最佳化建議", "Please review the current uncommitted changes, highlight potential risks, and suggest improvements", "現在の未コミット変更を確認し、潜在リスクと改善案を教えてください", "Lütfen mevcut commit edilmemiş değişiklikleri incele, olası riskleri belirt ve iyileştirme önerileri sun", "Hãy kiểm tra các thay đổi chưa commit hiện tại, chỉ ra rủi ro tiềm ẩn và đề xuất cải thiện", "현재 커밋되지 않은 변경 사항을 검토하고 잠재적 리스크와 개선 방안을 알려 주세요", "Revise as alterações locais não commitadas, destaque possíveis riscos e sugira melhorias", "Проверьте текущие незафиксированные изменения, укажите возможные риски и предложите улучшения", "Revisa los cambios locales sin confirmar, señala posibles riesgos y sugiere mejoras", "Bitte prüfe die aktuellen uncommitteten Änderungen, nenne mögliche Risiken und schlage Verbesserungen vor", "Examine les modifications locales non commitées, signale les risques potentiels et propose des améliorations", "Tinjau perubahan lokal yang belum di-commit, soroti potensi risiko, dan sarankan perbaikan", "ช่วยตรวจสอบการแก้ไขที่ยังไม่ commit ชี้จุดเสี่ยงที่อาจเกิดขึ้น และเสนอแนวทางปรับปรุง", "Esamina le modifiche locali non ancora committate, evidenzia i possibili rischi e suggerisci miglioramenti", "Przejrzyj bieżące niezatwierdzone zmiany, wskaż potencjalne ryzyka i zaproponuj ulepszenia", "راجع التغييرات المحلية غير المعتمدة حالياً، وحدّد المخاطر المحتملة واقترح التحسينات", "Перегляньте поточні незбережені в git зміни, зазначте потенційні ризики та запропонуйте покращення", "אנא סקור את השינויים המקומיים שטרם בוצע להם commit, הדגש סיכונים אפשריים והצע שיפורים", "Sila semak perubahan tempatan yang belum dikomit, serlahkan potensi risiko dan cadangkan penambahbaikan", requiresDirtyFiles = true),
    LaunchpadPromptSpec("ws_arch", "prompt_arch", "indigo", LP_INDIGO, "梳理项目架构", "梳理專案架構", "Map Architecture", "構成を把握", "Mimariyi Çıkar", "Phác họa kiến trúc", "아키텍처 파악", "Mapear Arquitetura", "Карта архитектуры", "Mapear arquitectura", "Architektur erfassen", "Architecture", "Peta Arsitektur", "สรุปสถาปัตยกรรม", "Mappa architettura", "Mapa architektury", "خريطة البنية", "Карта архітектури", "מיפוי ארכיטקטורה", "Peta Seni Bina", "快速定位核心模块与入口", "快速定位核心模組與入口", "Find core modules & entry points", "主要モジュールと入口を整理", "Ana modüller ve giriş noktaları", "Xác định mô-đun lõi & điểm vào chính", "핵심 모듈과 진입점 빠르게 파악", "Encontre módulos centrais e entradas", "Ключевые модули и точки входа", "Ubica módulos clave y puntos de entrada", "Kernmodule & Einstiegspunkte finden", "Repérer modules clés et points d'entrée", "Temukan modul inti & titik masuk", "ชี้โมดูลหลักและจุดเริ่มต้นของโปรเจกต์", "Trova moduli chiave e punti di ingresso", "Znajdź główne moduły i punkty wejścia", "حدّد الوحدات الأساسية ونقاط الدخول", "Знайдіть ключові модулі й точки входу", "איתור מודולי ליבה ונקודות כניסה", "Cari modul teras & titik masuk utama", "请先梳理这个工作区的整体架构、核心模块分工与关键入口文件", "請先梳理這個工作區的整體架構、核心模組分工與關鍵入口檔案", "Please map out the overall architecture, core modules, and key entry points of this workspace", "このワークスペースの全体構造、主要モジュール、エントリポイントを整理してください", "Lütfen bu çalışma alanının genel mimarisini, temel modüllerini ve ana giriş dosyalarını çıkar", "Hãy phân tích kiến trúc tổng thể, các mô-đun cốt lõi và tệp điểm vào chính của Workspace này", "이 워크스페이스의 전체 아키텍처, 핵심 모듈 구조, 주요 진입점 파일을 정리해 주세요", "Mapeie a arquitetura geral, os módulos centrais e os principais pontos de entrada deste workspace", "Опишите общую архитектуру этой рабочей области, ключевые модули и главные точки входа", "Mapea la arquitectura general, los módulos principales y los puntos de entrada de este espacio de trabajo", "Bitte verschaffe dir einen Überblick über Gesamtarchitektur, Kernmodule und Einstiegspunkte dieses Workspaces", "Présente l'architecture globale, les modules principaux et les points d'entrée clés de cet espace de travail", "Petakan arsitektur keseluruhan, modul inti, dan titik masuk utama di workspace ini", "ช่วยสรุปสถาปัตยกรรมโดยรวม โมดูลหลัก และไฟล์จุดเริ่มต้นสำคัญของเวิร์กสเปซนี้", "Descrivi l'architettura generale, i moduli principali e i file di ingresso chiave di questo spazio di lavoro", "Opisz ogólną architekturę, kluczowe moduły i główne punkty wejścia tej przestrzeni roboczej", "ارسم البنية العامة لمساحة العمل هذه مع الوحدات الأساسية وملفات الدخول الرئيسية", "Опишіть загальну архітектуру, ключові модулі та головні точки входу цього робочого простору", "אנא מפה את הארכיטקטורה הכוללת, מודולי הליבה ונקודות הכניסה המרכזיות של סביבת העבודה הזו", "Sila petakan keseluruhan seni bina, modul teras dan fail titik masuk utama ruang kerja ini"),
    LaunchpadPromptSpec("ws_bug", "prompt_bug", "coral", LP_CORAL, "定位排查 Bug", "定位排查 Bug", "Debug Root Cause", "バグ原因調査", "Bug Kök Neden", "Tìm nguyên nhân lỗi", "버그 원인 추적", "Depurar Causa Raiz", "Найти причину бага", "Depurar causa raíz", "Bug-Ursache finden", "Trouver un bug", "Lacak Akar Bug", "หาต้นตอบั๊ก", "Trova causa bug", "Znajdź przyczynę błędu", "تشخيص سبب العطل", "Знайти причину бага", "איתור שורש באג", "Nyahpepijat Punca", "结合代码与日志追查根因", "結合程式碼與日誌追查根因", "Trace root cause from code & logs", "コードとログから根本原因特定", "Kod ve günlüklerden kök neden bul", "Truy tìm gốc rễ từ mã nguồn & nhật ký", "코드와 로그로 근본 원인 추적", "Investigue a causa raiz no código e logs", "Поиск первопричины по коду и логам", "Rastrea la causa raíz en código y logs", "Ursache anhand von Code & Logs finden", "Remonter la cause via code et logs", "Telusuri penyebab dari kode & log", "ไล่หาสาเหตุจากโค้ดและล็อก", "Individua la causa da codice e log", "Znajdź źródło w kodzie i logach", "تتبّع السبب الجذري من الكود والسجلات", "Пошук першопричини за кодом і логами", "איתור גורם השורש מקוד ומלוגים", "Jejak punca masalah daripada kod & log", "请帮我排查并定位以下问题的根因，先分析再给修复方案：", "請幫我排查並定位以下問題的根因，先分析再給修復方案：", "Please investigate and find the root cause of this issue before proposing a fix: ", "以下の問題の根本原因を分析し、修正案を提示してください：", "Lütfen şu sorunun kök nedenini kod ve günlükler üzerinden incele, çözüm önermeden önce analizini paylaş: ", "Hãy điều tra và tìm nguyên nhân gốc rễ của sự cố sau trước khi đề xuất bản sửa: ", "다음 문제의 근본 원인을 코드와 로그로 먼저 분석한 뒤 수정 방안을 제시해 주세요: ", "Investigue e encontre a causa raiz deste problema antes de propor uma correção: ", "Исследуйте и найдите первопричину этой проблемы перед тем, как предложить исправление: ", "Investiga y encuentra la causa raíz de este problema antes de proponer una solución: ", "Bitte untersuche dieses Problem und finde die Ursache, bevor du eine Lösung vorschlägst: ", "Analyse et identifie la cause racine de ce problème avant de proposer un correctif : ", "Selidiki dan temukan akar penyebab masalah ini sebelum mengusulkan perbaikannya: ", "ช่วยตรวจสอบและหาสาเหตุหลักของปัญหานี้ก่อนเสนอแนวทางแก้ไข: ", "Indaga e trova la causa principale di questo problema prima di proporre una correzione: ", "Zbadaj i znajdź przyczynę źródłową tego problemu, zanim zaproponujesz poprawkę: ", "افحص هذه المشكلة وحدّد سببها الجذري من الكود والسجلات قبل اقتراح الإصلاح: ", "Дослідіть і знайдіть першопричину цієї проблеми, перш ніж пропонувати виправлення: ", "אנא חקור ומצא את גורם השורש של התקלה הזו לפני שתציע תיקון: ", "Sila siasat dan kenal pasti punca utama masalah ini sebelum mencadangkan pembetulan: "),
    LaunchpadPromptSpec("ws_refactor", "prompt_refactor", "teal", LP_TEAL, "代码优化重构", "程式碼最佳化重構", "Refactor & Polish", "最適化・改善", "Refaktör & İyileştir", "Tái cấu trúc mã", "코드 리팩터링", "Refatorar Código", "Рефакторинг кода", "Refactorizar código", "Code refaktorieren", "Refactoriser", "Refaktor Kode", "รีแฟกเตอร์โค้ด", "Refactoring codice", "Refaktoryzuj kod", "تحسين وإعادة هيكلة", "Рефакторинг коду", "רפקטורינג וליטוש", "Refaktor Kod", "提升可读性、性能与稳定性", "提升可讀性、效能與穩定性", "Improve clarity, speed & stability", "可読性・性能・安定性を改善", "Okunabilirlik, hız ve kararlılık", "Tăng độ rõ ràng, hiệu năng & ổn định", "가독성·성능·안정성 개선", "Melhore clareza, velocidade e estabilidade", "Читаемость, скорость и надёжность", "Mejora claridad, velocidad y estabilidad", "Klarheit, Tempo & Stabilität steigern", "Gagner en clarté, vitesse et fiabilité", "Tingkatkan kejelasan & performa", "ปรับโค้ดให้อ่านง่าย เร็ว และเสถียรขึ้น", "Migliora chiarezza, velocità e stabilità", "Popraw czytelność, szybkość i stabilność", "ارفع الوضوح والسرعة والاستقرار", "Покращіть читабельність, швидкість і стабільність", "שיפור בהירות, מהירות ויציבות", "Tingkatkan kejelasan, kelajuan & kestabilan", "请分析当前模块可优化的设计点，给出轻量低侵入的重构方案：", "請分析目前模組可最佳化的設計點，給出輕量低侵入的重構方案：", "Please identify improvements in the current module and propose a low-impact refactor: ", "現在のモジュールの改善点を分析し、低侵襲なリファクタ案を提案してください：", "Lütfen mevcut modüldeki iyileştirme noktalarını analiz et ve düşük etkili bir refaktör planı öner: ", "Hãy phân tích điểm có thể cải thiện trong mô-đun hiện tại và đề xuất phương án tái cấu trúc nhẹ nhàng: ", "현재 모듈에서 개선할 설계 지점을 분석하고 영향이 적은 리팩터링 방안을 제안해 주세요: ", "Identifique pontos de melhoria no módulo atual e proponha uma refatoração de baixo impacto: ", "Проанализируйте точки улучшения в текущем модуле и предложите аккуратный рефакторинг: ", "Identifica mejoras en el módulo actual y propón una refactorización de bajo impacto: ", "Bitte analysiere Verbesserungen im aktuellen Modul und schlage ein schonendes Refactoring vor: ", "Repère les points améliorables du module actuel et propose une refactorisation légère et peu invasive : ", "Identifikasi bagian yang bisa ditingkatkan di modul saat ini dan usulkan refaktor berdampak ringan: ", "ช่วยวิเคราะห์จุดที่ปรับปรุงได้ในโมดูลนี้ และเสนอแนวทางรีแฟกเตอร์ที่กระทบน้อยที่สุด: ", "Individua i miglioramenti possibili nel modulo corrente e proponi un refactoring a basso impatto: ", "Wskaż obszary do poprawy w bieżącym module i zaproponuj lekki refaktoring o niskim ryzyku: ", "حدّد نقاط التحسين في الوحدة الحالية واقترح إعادة هيكلة خفيفة ومنخفضة الأثر: ", "Проаналізуйте точки покращення в поточному модулі та запропонуйте акуратний рефакторинг із мінімальним впливом: ", "אנא זהה נקודות לשיפור במודול הנוכחי והצע רפקטורינג ממוקד ובעל השפעה מינימלית: ", "Sila kenal pasti penambahbaikan dalam modul semasa dan cadangkan refaktor berimpak rendah: "),
    LaunchpadPromptSpec("ws_tests", "prompt_tests", "emerald", LP_EMERALD, "补全单元测试", "補全單元測試", "Add Unit Tests", "単体テスト追加", "Birim Testi Ekle", "Bổ sung Unit Test", "단위 테스트 추가", "Criar Testes Unitários", "Добавить тесты", "Agregar pruebas", "Unit-Tests ergänzen", "Ajouter des tests", "Tambah Unit Test", "เพิ่มยูนิตเทสต์", "Aggiungi test", "Dodaj testy", "إضافة اختبارات وحدة", "Додати тести", "הוספת בדיקות יחידה", "Tambah Ujian Unit", "覆盖核心路径与边界条件", "涵蓋核心路徑與邊界條件", "Cover core flows & edge cases", "主要経路と境界ケースを網羅", "Ana akışlar ve uç durum kapsamı", "Bao phủ luồng chính & trường hợp biên", "핵심 경로와 경계 조건 검증", "Cubra fluxos centrais e casos extremos", "Покрыть основные и граничные случаи", "Cubre flujos clave y casos límite", "Kernpfade & Grenzfälle abdecken", "Couvrir flux clés et cas limites", "Cakup alur inti & kasus batas", "ครอบคลุมเคสหลักและกรณีขอบเขต", "Copri flussi principali e casi limite", "Pokryj główne ścieżki i przypadki brzegowe", "غطِّ المسارات الأساسية والحالات الحدية", "Покрийте ключові потоки й крайові випадки", "כיסוי זרימות ליבה ומקרי קצה", "Liputi aliran teras & kes sempadan", "请为以下模块补充单元测试，重点覆盖异常分支与边界情况：", "請為以下模組補充單元測試，重點涵蓋異常分支與邊界情況：", "Please add high-value unit tests focusing on edge cases and error paths for: ", "以下のモジュールに異常系・境界条件を重視した単体テストを追加してください：", "Lütfen şu modül için özellikle hata yollarını ve sınır durumlarını kapsayan birim testleri ekle: ", "Hãy bổ sung unit test chất lượng cao tập trung vào trường hợp biên và luồng lỗi cho: ", "다음 모듈에 예외 분기와 경계 조건을 중점적으로 다루는 단위 테스트를 추가해 주세요: ", "Adicione testes unitários focados em casos extremos e caminhos de erro para: ", "Добавьте полезные модульные тесты с акцентом на граничные случаи и ветки ошибок для: ", "Agrega pruebas unitarias de alto valor enfocadas en casos límite y rutas de error para: ", "Bitte ergänze hochwertige Unit-Tests mit Fokus auf Grenzfälle und Fehlerpfade für: ", "Ajoute des tests unitaires ciblés sur les cas limites et les chemins d'erreur pour : ", "Tambahkan unit test bernilai tinggi yang berfokus pada kasus batas dan jalur error untuk: ", "ช่วยเพิ่มยูนิตเทสต์ที่เน้นกรณีขอบเขตและเส้นทางข้อผิดพลาดสำหรับโมดูล: ", "Aggiungi test unitari mirati concentrandoti su casi limite e percorsi di errore per: ", "Dodaj wartościowe testy jednostkowe skupione na przypadkach brzegowych i ścieżkach błędów dla: ", "أضف اختبارات وحدة عالية القيمة تركز على الحالات الحدية ومسارات الأخطاء لـ: ", "Додайте корисні модульні тести з фокусом на крайові випадки та гілки помилок для: ", "אנא הוסף בדיקות יחידה איכותיות המתמקדות במקרי קצה ונתיבי שגיאה עבור: ", "Sila tambah ujian unit bernilai tinggi yang memfokuskan kes sempadan dan laluan ralat bagi: "),
    LaunchpadPromptSpec("ws_git_log", "prompt_git_log", "cyan", LP_CYAN, "速览近期提交", "速覽近期提交", "Summarize Commits", "直近コミット要約", "Commit Özeti", "Tóm tắt commit", "최근 커밋 요약", "Resumir Commits", "Сводка коммитов", "Resumir commits", "Commit-Übersicht", "Résumer commits", "Ringkas Commit", "สรุปคอมมิตล่าสุด", "Riassumi commit", "Podsumuj commity", "ملخص Commits", "Огляд комітів", "סיכום Commits", "Ringkas Komit", "总结最近变更与影响范围", "總結最近變更與影響範圍", "Recap recent git log & blast radius", "最近の変更点と影響範囲を把握", "Son git log ve etki alanı özeti", "Tổng hợp git log gần đây & phạm vi ảnh hưởng", "최근 git log 및 영향 범위 요약", "Resuma o git log recente e seu impacto", "Обзор недавних изменений и влияния", "Resume el git log reciente y su impacto", "Letzte Commits & Auswirkungen erfassen", "Synthèse git log et zone d'impact", "Rekap git log & dampak perubahan", "สรุป git log และขอบเขตผลกระทบ", "Sintesi del git log e area di impatto", "Przegląd ostatnich commitów i wpływu", "لخّص سجل git log الأخير ونطاق تأثيره", "Підсумок останніх змін і зони впливу", "סיכום git log אחרון והיקף ההשפעה", "Rumusan git log terkini & skop kesan", "请结合最近的 git log 梳理近期核心改动，并评估影响范围：", "請結合最近的 git log 梳理近期核心變更，並評估影響範圍：", "Please summarize recent key commits from git log and assess their impact area: ", "最近の git log から主な変更点を要約し、影響範囲を評価してください：", "Lütfen son git log kayıtlarından temel değişiklikleri özetle ve etki alanını değerlendir: ", "Hãy tóm tắt các commit quan trọng gần đây từ git log và đánh giá phạm vi ảnh hưởng: ", "최근 git log를 바탕으로 주요 변경 사항을 요약하고 영향 범위를 평가해 주세요: ", "Resuma os principais commits recentes do git log e avalie sua área de impacto: ", "Обобщите ключевые недавние коммиты из git log и оцените область их влияния: ", "Resume los commits clave recientes del git log y evalúa su área de impacto: ", "Bitte fasse die wichtigsten letzten Commits aus dem git log zusammen und bewerte ihre Auswirkungen: ", "Résume les commits récents importants du git log et évalue leur zone d'impact : ", "Ringkas commit penting terbaru dari git log dan evaluasi area dampaknya: ", "ช่วยสรุปคอมมิตสำคัญล่าสุดจาก git log และประเมินขอบเขตผลกระทบ: ", "Riassumi i principali commit recenti dal git log e valuta la loro area di impatto: ", "Podsumuj najważniejsze ostatnie commity z git log i oceń zakres ich wpływu: ", "لخّص أهم التغييرات الأخيرة من git log وقيّم نطاق تأثيرها: ", "Узагальніть ключові останні коміти з git log та оцініть зону їхнього впливу: ", "אנא סכם את ה-commits המרכזיים האחרונים מ-git log והערך את אזור ההשפעה שלהם: ", "Sila ringkaskan komit utama terkini daripada git log dan nilai skop kesannya: "),
    LaunchpadPromptSpec("ws_security", "prompt_security", "amber", LP_AMBER, "安全隐患体检", "安全隱患健檢", "Security Checkup", "セキュリティ点検", "Güvenlik Kontrolü", "Kiểm tra bảo mật", "보안 점검", "Auditoria de Segurança", "Аудит защиты", "Revisión de seguridad", "Sicherheits-Check", "Audit sécurité", "Cek Keamanan", "ตรวจความปลอดภัย", "Check sicurezza", "Audyt bezpieczeństwa", "فحص الأمان", "Аудит безпеки", "בדיקת אבטחה", "Semakan Keselamatan", "排查权限、输入与异常兜底", "排查權限、輸入與異常兜底", "Audit auth, inputs & error handling", "権限・入力検証・例外処理を確認", "Yetki, girdi ve hata yönetimi denetimi", "Rà soát phân quyền, đầu vào & xử lý lỗi", "권한·입력 검증·예외 처리 점검", "Revise permissões, entradas e exceções", "Аудит доступа, ввода и ошибок", "Audita permisos, entradas y errores", "Rechte, Eingaben & Fehlerbehandlung prüfen", "Vérifier droits, entrées et erreurs", "Audit izin, input & penanganan error", "เช็กสิทธิ์ อินพุต และการจัดการข้อผิดพลาด", "Verifica permessi, input ed errori", "Sprawdź uprawnienia, wejścia i błędy", "دقّق الصلاحيات والمدخلات ومعالجة الأخطاء", "Перевірка доступу, введення та обробки помилок", "בדיקת הרשאות, קלטים וטיפול בשגיאות", "Audit kebenaran, input & pengendalian ralat", "请对当前工作区关键链路做一次轻量安全与健壮性检查：", "請對目前工作區關鍵鏈路做一次輕量安全性與穩健性檢查：", "Please perform a lightweight security and resilience audit on the critical paths here: ", "このワークスペースの重要経路について軽量なセキュリティ・堅牢性チェックを行ってください：", "Lütfen bu çalışma alanındaki kritik yollar için hızlı bir güvenlik ve dayanıklılık denetimi yap: ", "Hãy thực hiện rà soát nhanh về bảo mật và độ ổn định trên các luồng trọng yếu tại đây: ", "이 워크스페이스의 핵심 경로에 대해 가벼운 보안 및 안정성 점검을 수행해 주세요: ", "Faça uma auditoria leve de segurança e resiliência nos fluxos críticos deste workspace: ", "Проведите быстрый аудит безопасности и отказоустойчивости критических путей в этой рабочей области: ", "Realiza una auditoría ligera de seguridad y resiliencia en las rutas críticas de este espacio de trabajo: ", "Bitte führe einen kompakten Sicherheits- und Robustheits-Check der kritischen Pfade hier durch: ", "Effectue un audit léger de sécurité et de robustesse sur les parcours critiques de cet espace : ", "Lakukan audit ringan keamanan dan ketangguhan pada jalur kritis di workspace ini: ", "ช่วยตรวจความปลอดภัยและความทนทานเบื้องต้นในเส้นทางสำคัญของเวิร์กสเปซนี้: ", "Esegui un rapido audit di sicurezza e robustezza sui percorsi critici di questo spazio di lavoro: ", "Przeprowadź szybki audyt bezpieczeństwa i odporności na kluczowych ścieżkach tego projektu: ", "أجرِ فحصاً سريعاً للأمان والمتانة في المسارات الحرجة بمساحة العمل هذه: ", "Проведіть швидкий аудит безпеки й відмовостійкості критичних шляхів у цьому робочому просторі: ", "אנא בצע בדיקת אבטחה ועמידות מהירה לנתיבים הקריטיים בסביבת העבודה הזו: ", "Sila jalankan audit keselamatan dan ketahanan ringkas ke atas laluan kritikal di ruang kerja ini: "),
    LaunchpadPromptSpec("ws_changelog", "prompt_changelog", "blue", LP_BLUE, "生成变更说明", "產生變更說明", "Draft Changelog", "変更履歴を作成", "Değişiklik Notu", "Soạn ghi chú phát hành", "변경 이력 작성", "Gerar Changelog", "Список изменений", "Crear changelog", "Changelog erstellen", "Notes de version", "Buat Changelog", "ร่างบันทึกการเปลี่ยน", "Scrivi changelog", "Przygotuj changelog", "صياغة سجل التغييرات", "Опис змін", "ניסוח Changelog", "Draf Changelog", "整理发版日志或 PR 描述", "整理發版日誌或 PR 描述", "Write release notes or PR summary", "リリースノートや PR 概要を整形", "Sürüm notları veya PR özeti yaz", "Soạn ghi chú phát hành hoặc tóm tắt PR", "릴리스 노트 또는 PR 요약 작성", "Escreva notas de versão ou resumo de PR", "Заметки о релизе или описание PR", "Redacta notas de versión o resumen de PR", "Release Notes oder PR-Zusammenfassung", "Rédiger un changelog ou résumé PR", "Tulis catatan rilis atau ringkas PR", "เขียนบันทึกเวอร์ชันหรือสรุป PR", "Scrivi note di rilascio o riepilogo PR", "Napisz opis wydania lub podsumowanie PR", "اكتب ملاحظات الإصدار أو ملخص PR", "Напишіть нотатки до релізу або опис PR", "כתיבת הערות שחרור או סיכום PR", "Tulis nota keluaran atau ringkasan PR", "请基于当前分支近期改动，整理一份简洁清晰的变更说明：", "請基於目前分支近期變更，整理一份簡潔清晰的變更說明：", "Please draft clear, concise release notes or a PR summary from recent branch changes: ", "現在のブランチの直近変更から簡潔な変更履歴・PR説明を作成してください：", "Lütfen mevcut branch'teki son değişikliklerden net ve özlü sürüm notları veya PR özeti hazırla: ", "Hãy soạn ghi chú phát hành hoặc tóm tắt PR ngắn gọn, rõ ràng từ các thay đổi gần đây trên nhánh này: ", "현재 브랜치의 최근 변경 사항을 바탕으로 간결하고 명확한 릴리스 노트 또는 PR 요약을 작성해 주세요: ", "Redija notas de versão ou um resumo de PR claro e conciso a partir das alterações recentes desta branch: ", "Составьте краткий и понятный список изменений или описание PR на основе последних правок ветки: ", "Redacta notas de versión o un resumen de PR claro y conciso con los cambios recientes de esta rama: ", "Bitte erstelle klare, prägnante Release Notes oder eine PR-Zusammenfassung aus den letzten Branch-Änderungen: ", "Rédige des notes de version ou un résumé de PR clair et concis à partir des changements récents de cette branche : ", "Buat catatan rilis atau ringkasan PR yang jelas dan ringkas dari perubahan terbaru di branch ini: ", "ช่วยร่างบันทึกการเปลี่ยนแปลงหรือสรุป PR ให้กระชับชัดเจนจากความเปลี่ยนแปลงล่าสุดในแบรนช์นี้: ", "Scrivi note di rilascio chiare e concise o un riepilogo PR dalle modifiche recenti di questo Branch: ", "Przygotuj zwięzłe informacje o wydaniu lub opis PR na podstawie ostatnich zmian w tym Branch: ", "أعدّ ملاحظات إصدار واضحة وموجزة أو ملخص PR بناءً على التغييرات الأخيرة في هذا Branch: ", "Підготуйте стислі нотатки до релізу або опис PR на основі останніх змін у цій гілці: ", "אנא נסח הערות שחרור ברורות ותמציתיות או סיכום PR מהשינויים האחרונים ב-Branch הזה: ", "Sila draf nota keluaran yang jelas dan ringkas atau ringkasan PR daripada perubahan terkini cawangan ini: ")
)

internal val LAUNCHPAD_ALL_PROMPT_POOL: List<LaunchpadPromptSpec> =
    LAUNCHPAD_PURE_CHAT_PROMPT_POOL + LAUNCHPAD_WORKSPACE_PROMPT_POOL

internal fun launchpadTintByName(name: String): Color = when (name.lowercase()) {
    "indigo" -> LP_INDIGO
    "blue" -> LP_BLUE
    "teal" -> LP_TEAL
    "cyan" -> LP_CYAN
    "amber", "orange" -> LP_AMBER
    "emerald", "green" -> LP_EMERALD
    "coral", "red" -> LP_CORAL
    else -> LP_INDIGO
}

internal fun launchpadSafeTemplateTint(colorKey: String): Color = when (colorKey.lowercase()) {
    "indigo", "purple" -> LP_INDIGO
    "green", "emerald" -> LP_EMERALD
    "blue" -> LP_BLUE
    "teal" -> Color(0xFF30B0C7)
    "cyan" -> LP_CYAN
    "red", "coral" -> LP_CORAL
    "orange", "amber" -> LP_AMBER
    else -> LP_INDIGO
}

internal fun launchpadSafeTintName(colorKey: String): String = when (colorKey.lowercase()) {
    "indigo", "purple" -> "indigo"
    "green", "emerald" -> "green"
    "blue" -> "blue"
    "teal" -> "teal"
    "cyan" -> "cyan"
    "red", "coral" -> "red"
    "orange", "amber" -> "orange"
    else -> "indigo"
}

private fun t20(
    lang: L10n.AppLang,
    zh: String,
    zhHant: String,
    en: String,
    ja: String,
    tr: String,
    vi: String,
    ko: String,
    ptBR: String,
    ru: String,
    es: String,
    de: String,
    fr: String,
    id: String,
    th: String,
    it: String,
    pl: String,
    ar: String,
    uk: String,
    he: String,
    ms: String
): String = when (lang) {
    L10n.AppLang.EN -> en
    L10n.AppLang.JA -> ja
    L10n.AppLang.TR -> tr
    L10n.AppLang.VI -> vi
    L10n.AppLang.KO -> ko
    L10n.AppLang.PT_BR -> ptBR
    L10n.AppLang.RU -> ru
    L10n.AppLang.ES -> es
    L10n.AppLang.DE -> de
    L10n.AppLang.FR -> fr
    L10n.AppLang.ID -> id
    L10n.AppLang.TH -> th
    L10n.AppLang.IT -> it
    L10n.AppLang.PL -> pl
    L10n.AppLang.AR -> ar
    L10n.AppLang.UK -> uk
    L10n.AppLang.HE -> he
    L10n.AppLang.MS -> ms
    L10n.AppLang.ZH_HANT -> zhHant
    L10n.AppLang.ZH -> zh
}

private fun <T> deterministicShuffle(items: List<T>, seed: Int): List<T> {
    if (items.size <= 1) return items
    val list = items.toMutableList()
    var state = (if (seed == 0) 1L else seed.toLong()) * 6364136223846793005L + 1442695040888963407L
    for (i in list.size - 1 downTo 1) {
        state = state * 6364136223846793005L + 1442695040888963407L
        val j = (((state ushr 33) % (i + 1).toLong()).toInt()).coerceIn(0, i)
        if (i != j) {
            val tmp = list[i]
            list[i] = list[j]
            list[j] = tmp
        }
    }
    return list
}

/**
 * 双态新建对话启动台：
 * - 状态一（默认 · 速发聚焦态，键盘展开）：单行工作区/Git 条 + 2×2 用户自定义快捷起手网格（无问候语、无 7 日 Token 彩蛋）
 * - 状态二（全屏 · 探索与配置态，收起键盘）：单行工作区/Git 条 + 自定义 2×2 配置入口 + 2×4 学习区（长按一键固定到 2×2）
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun NewChatLaunchpadView(
    cascadeId: String,
    title: String,
    workspaceName: String,
    isPureChat: Boolean,
    isDraftConversation: Boolean,
    gitBranch: String?,
    uncommittedFileCount: Int,
    workflowTemplates: List<WorkflowTemplateRecord>,
    slashCommands: List<SlashCommandOption>,
    isImeVisible: Boolean,
    isInputFocused: Boolean,
    isAwaitingInitialAutoFocus: Boolean,
    onFillPrompt: (String) -> Unit,
    onSelectWorkflowTemplate: ((String) -> Unit)? = null,
    onSelectSlashCommand: (SlashCommandOption) -> Unit,
    onSwitchWorkspace: () -> Unit,
    onTapDirtyFiles: () -> Unit,
    onDismissKeyboard: () -> Unit,
    onOpenWorkflowTemplates: () -> Unit,
    onPrefetchSlashCommands: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()
    val config = LocalConfiguration.current
    val currentLangCode by L10n.currentLangFlow.collectAsState()
    val currentLang = remember(currentLangCode) { L10n.currentLang }
    val shortcutState by LaunchpadShortcutsStore.state.collectAsState()

    var shuffleSeed by remember(cascadeId) { mutableIntStateOf(Random.nextInt(1, 999_999)) }
    var wideScreenExploreMode by remember(cascadeId) { mutableStateOf(false) }
    var showConfiguratorSheet by remember { mutableStateOf(false) }
    var pendingPinItem by remember { mutableStateOf<LaunchpadShortcutItem?>(null) }

    LaunchedEffect(cascadeId) {
        LaunchpadShortcutsStore.ensureLoaded(context)
        onPrefetchSlashCommands()
        LaunchpadShortcutsStore.refresh(context)
    }

    val isWideHardwareMode = config.screenWidthDp >= 700 && !isImeVisible
    val isShowingFocusState = if (isWideHardwareMode) {
        !wideScreenExploreMode
    } else {
        isImeVisible || isInputFocused || isAwaitingInitialAutoFocus
    }

    val workspaceDisplayName = remember(workspaceName, title) {
        workspaceName.trim().takeIf { it.isNotEmpty() && it != "Chat" } ?: title
    }

    val gatewayByName = remember(slashCommands) { slashCommands.associateBy { it.name.lowercase() } }
    val coreByName = remember { LAUNCHPAD_CORE_SLASH_POOL.associateBy { it.name } }

    fun makeCoreCard(spec: LaunchpadCoreSlashSpec, prefix: String): LaunchCardItem {
        val localizedTitle = t20(currentLang, spec.titleZh, spec.titleZhHant, spec.titleEn, spec.titleJa, spec.titleTr, spec.titleVi, spec.titleKo, spec.titlePtBR, spec.titleRu, spec.titleEs, spec.titleDe, spec.titleFr, spec.titleId, spec.titleTh, spec.titleIt, spec.titlePl, spec.titleAr, spec.titleUk, spec.titleHe, spec.titleMs)
        val localizedSub = t20(currentLang, spec.subZh, spec.subZhHant, spec.subEn, spec.subJa, spec.subTr, spec.subVi, spec.subKo, spec.subPtBR, spec.subRu, spec.subEs, spec.subDe, spec.subFr, spec.subId, spec.subTh, spec.subIt, spec.subPl, spec.subAr, spec.subUk, spec.subHe, spec.subMs)
        val opt = gatewayByName[spec.name] ?: SlashCommandOption(
            name = spec.name,
            title = localizedTitle,
            description = localizedSub,
            icon = spec.fallbackIcon,
            kind = "system"
        )
        return LaunchCardItem(
            id = "${prefix}_${spec.name}",
            svgKey = spec.svgKey,
            tint = spec.tint,
            title = localizedTitle,
            subtitle = localizedSub,
            action = LaunchCardAction.SelectSlash(opt),
            shortcutItem = LaunchpadShortcutItem("slash", spec.name, localizedTitle, localizedSub, spec.svgKey, spec.tintName)
        )
    }

    fun makeDynamicSlashCard(opt: SlashCommandOption, prefix: String): LaunchCardItem {
        val lower = opt.name.lowercase()
        coreByName[lower]?.let { spec ->
            val localizedTitle = t20(currentLang, spec.titleZh, spec.titleZhHant, spec.titleEn, spec.titleJa, spec.titleTr, spec.titleVi, spec.titleKo, spec.titlePtBR, spec.titleRu, spec.titleEs, spec.titleDe, spec.titleFr, spec.titleId, spec.titleTh, spec.titleIt, spec.titlePl, spec.titleAr, spec.titleUk, spec.titleHe, spec.titleMs)
            val localizedSub = t20(currentLang, spec.subZh, spec.subZhHant, spec.subEn, spec.subJa, spec.subTr, spec.subVi, spec.subKo, spec.subPtBR, spec.subRu, spec.subEs, spec.subDe, spec.subFr, spec.subId, spec.subTh, spec.subIt, spec.subPl, spec.subAr, spec.subUk, spec.subHe, spec.subMs)
            return LaunchCardItem(
                id = "${prefix}_${opt.name}",
                svgKey = spec.svgKey,
                tint = spec.tint,
                title = localizedTitle,
                subtitle = localizedSub,
                action = LaunchCardAction.SelectSlash(opt),
                shortcutItem = LaunchpadShortcutItem("slash", spec.name, localizedTitle, localizedSub, spec.svgKey, spec.tintName)
            )
        }
        val sub = opt.description.trim()
        val kind = if (opt.kind.equals("system", ignoreCase = true)) "slash" else "skill"
        return LaunchCardItem(
            id = "${prefix}_${opt.name}",
            svgKey = "slash_skill",
            tint = LP_TEAL,
            title = "/${opt.name}",
            subtitle = sub.ifEmpty { t20(currentLang, "高频常用技能指令", "高頻常用技能指令", "Frequently used skill", "よく使うスキルコマンド", "Sık kullanılan Skill komutu", "Kỹ năng thường dùng", "자주 사용하는 스킬", "Skill frequente", "Частый навык", "Skill frecuente", "Häufiger Skill", "Skill fréquent", "Skill sering dipakai", "สกิลที่ใช้บ่อย", "Skill frequente", "Często używany skill", "مهارة شائعة الاستخدام", "Часто використовуваний скіл", "מיומנות נפוצה", "Kemahiran kerap digunakan") },
            action = LaunchCardAction.SelectSlash(opt),
            shortcutItem = LaunchpadShortcutItem(kind, opt.name, "/${opt.name}", sub, "slash_skill", "teal")
        )
    }

    fun makePromptCard(spec: LaunchpadPromptSpec, prefix: String): LaunchCardItem {
        val localizedTitle = if (spec.id == "ws_git_diff" && uncommittedFileCount > 0) {
            t20(currentLang, "审查 $uncommittedFileCount 个改动", "審查 $uncommittedFileCount 個變更", "Review $uncommittedFileCount changes", "変更 $uncommittedFileCount 件を確認", "$uncommittedFileCount değişikliği incele", "Xem $uncommittedFileCount thay đổi", "변경 ${uncommittedFileCount}건 검토", "Revisar $uncommittedFileCount alterações", "Ревью ($uncommittedFileCount изм.)", "Revisar $uncommittedFileCount cambios", "$uncommittedFileCount Änderungen prüfen", if (uncommittedFileCount <= 1) "Revoir $uncommittedFileCount modif." else "Revoir $uncommittedFileCount modifs", "Cek $uncommittedFileCount perubahan", "ตรวจ $uncommittedFileCount รายการ", if (uncommittedFileCount == 1) "Rivedi 1 modifica" else "Rivedi $uncommittedFileCount modifiche", "Przejrzyj ${L10n.plPlural(uncommittedFileCount, "zmianę", "zmiany", "zmian")}", "مراجعة ${L10n.arPlural(uncommittedFileCount, "0 تغييرات", "تغيير واحد", "تغييرين", "$uncommittedFileCount تغييرات", "$uncommittedFileCount تغييراً", "$uncommittedFileCount تغيير")}", "Переглянути ${L10n.ukPlural(uncommittedFileCount, "зміну", "зміни", "змін")}", "סקירת ${L10n.hePlural(uncommittedFileCount, "שינוי אחד", "2 שינויים", "$uncommittedFileCount שינויים")}", "Semak $uncommittedFileCount perubahan")
        } else {
            t20(currentLang, spec.titleZh, spec.titleZhHant, spec.titleEn, spec.titleJa, spec.titleTr, spec.titleVi, spec.titleKo, spec.titlePtBR, spec.titleRu, spec.titleEs, spec.titleDe, spec.titleFr, spec.titleId, spec.titleTh, spec.titleIt, spec.titlePl, spec.titleAr, spec.titleUk, spec.titleHe, spec.titleMs)
        }
        val localizedSub = t20(currentLang, spec.subZh, spec.subZhHant, spec.subEn, spec.subJa, spec.subTr, spec.subVi, spec.subKo, spec.subPtBR, spec.subRu, spec.subEs, spec.subDe, spec.subFr, spec.subId, spec.subTh, spec.subIt, spec.subPl, spec.subAr, spec.subUk, spec.subHe, spec.subMs)
        return LaunchCardItem(
            id = "${prefix}_${spec.id}",
            svgKey = spec.svgKey,
            tint = spec.tint,
            title = localizedTitle,
            subtitle = localizedSub,
            action = LaunchCardAction.FillPrompt(t20(currentLang, spec.promptZh, spec.promptZhHant, spec.promptEn, spec.promptJa, spec.promptTr, spec.promptVi, spec.promptKo, spec.promptPtBR, spec.promptRu, spec.promptEs, spec.promptDe, spec.promptFr, spec.promptId, spec.promptTh, spec.promptIt, spec.promptPl, spec.promptAr, spec.promptUk, spec.promptHe, spec.promptMs)),
            shortcutItem = LaunchpadShortcutItem(
                "prompt", spec.id,
                t20(currentLang, spec.titleZh, spec.titleZhHant, spec.titleEn, spec.titleJa, spec.titleTr, spec.titleVi, spec.titleKo, spec.titlePtBR, spec.titleRu, spec.titleEs, spec.titleDe, spec.titleFr, spec.titleId, spec.titleTh, spec.titleIt, spec.titlePl, spec.titleAr, spec.titleUk, spec.titleHe, spec.titleMs),
                localizedSub, spec.svgKey, spec.tintName
            )
        )
    }

    // 状态一：2×2 快捷起手（未自定义时不套用用户 Workflow：上排 2 随机核心斜杠 + 下排 2 按模式随机模板）
    val quickFocusCards = remember(
        shortcutState,
        isPureChat,
        uncommittedFileCount,
        workflowTemplates,
        slashCommands,
        shuffleSeed,
        currentLang
    ) {
        val availableCore = if (slashCommands.isNotEmpty()) {
            val hit = LAUNCHPAD_CORE_SLASH_POOL.filter { gatewayByName.containsKey(it.name) }
            if (hit.size >= 2) hit else LAUNCHPAD_CORE_SLASH_POOL
        } else {
            LAUNCHPAD_CORE_SLASH_POOL
        }

        val cards = mutableListOf<LaunchCardItem>()
        val usedSlashNames = mutableSetOf<String>()
        val usedPromptIds = mutableSetOf<String>()

        if (shortcutState.customized) {
            for (raw in shortcutState.items.take(4)) {
                val item = raw.normalized()
                when (item.kind) {
                    "workflow" -> {
                        val tpl = workflowTemplates.firstOrNull { it.id == item.ref } ?: continue
                        val wfIconKey = "wf:${WorkflowStyleCatalog.normalizeIconKey(tpl.icon)}"
                        val locSub = tpl.localizedSubtitle()
                        cards.add(
                            LaunchCardItem(
                                id = "pin_wf_${tpl.id}",
                                svgKey = wfIconKey,
                                tint = launchpadSafeTemplateTint(tpl.color),
                                title = tpl.localizedTitle(),
                                subtitle = locSub.ifBlank { t20(currentLang, "自定义快捷模板", "自訂快捷範本", "Custom quick template", "カスタムショートカット", "Özel hızlı şablon", "Mẫu nhanh tùy chỉnh", "사용자 지정 빠른 템플릿", "Modelo rápido personalizado", "Свой быстрый шаблон", "Plantilla rápida personalizada", "Eigene Schnellvorlage", "Modèle rapide perso", "Templat cepat kustom", "เทมเพลตด่วนกำหนดเอง", "Modello rapido personalizzato", "Własny szybki szablon", "قالب سريع مخصص", "Власний швидкий шаблон", "תבנית מהירה מותאמת", "Templat pantas tersuai") },
                                action = LaunchCardAction.ApplyWorkflow(tpl.localizedTemplatePrompt()),
                                shortcutItem = item
                            )
                        )
                    }
                    "slash", "skill" -> {
                        val lower = item.ref.lowercase()
                        usedSlashNames.add(lower)
                        val core = coreByName[lower]
                        val live = gatewayByName[lower]
                        when {
                            core != null -> cards.add(makeCoreCard(core, "pin_slash"))
                            live != null -> cards.add(makeDynamicSlashCard(live, "pin_slash"))
                            else -> {
                                val fallbackOpt = SlashCommandOption(
                                    name = lower,
                                    title = item.title ?: "/$lower",
                                    description = item.subtitle.orEmpty(),
                                    icon = "terminal",
                                    kind = if (item.kind == "slash") "system" else "skill"
                                )
                                cards.add(
                                    LaunchCardItem(
                                        id = "pin_slash_$lower",
                                        svgKey = item.svgKey ?: "slash_skill",
                                        tint = launchpadTintByName(item.tint ?: "teal"),
                                        title = item.title ?: "/$lower",
                                        subtitle = item.subtitle.orEmpty().ifBlank { t20(currentLang, "自定义斜杠指令", "自訂斜線指令", "Custom slash", "カスタムコマンド", "Özel slash komutu", "Lệnh gạch chéo tùy chỉnh", "사용자 지정 슬래시 명령", "Comando slash personalizado", "Своя slash-команда", "Comando slash personalizado", "Eigener Slash-Befehl", "Commande slash perso", "Perintah slash kustom", "คำสั่งสแลชกำหนดเอง", "Slash personalizzato", "Własne polecenie slash", "أمر شرطة مائل مخصص", "Власна slash-команда", "פקודת לוכסן מותאמת", "Perintah slash tersuai") },
                                        action = LaunchCardAction.SelectSlash(fallbackOpt),
                                        shortcutItem = item
                                    )
                                )
                            }
                        }
                    }
                    "prompt" -> {
                        val spec = LAUNCHPAD_ALL_PROMPT_POOL.firstOrNull { it.id == item.ref } ?: continue
                        usedPromptIds.add(spec.id)
                        cards.add(makePromptCard(spec, "pin_prompt"))
                    }
                }
            }
        }

        // 上排补齐（最多补至 2 格）：基于纯对话或代码工作区的随机提示词模板
        if (cards.size < 2) {
            val modePool = if (isPureChat) {
                LAUNCHPAD_PURE_CHAT_PROMPT_POOL
            } else {
                LAUNCHPAD_WORKSPACE_PROMPT_POOL.filter { !it.requiresDirtyFiles || uncommittedFileCount > 0 }
            }
            val filtered = modePool.filter { it.id !in usedPromptIds }
            for (spec in deterministicShuffle(filtered, shuffleSeed xor 0x7E4B21)) {
                if (cards.size >= 2) break
                if (usedPromptIds.add(spec.id)) {
                    cards.add(makePromptCard(spec, "auto_prompt"))
                }
            }
        }

        // 下排补齐（补满至 4 格）：随机系统核心斜杠（用户自选 2 项时，下排正好为 2 个随机斜杠）
        if (cards.size < 4) {
            val slashPoolRaw = availableCore.filter { it.name !in usedSlashNames }
            val slashPool = if (slashPoolRaw.size >= 2) slashPoolRaw else LAUNCHPAD_CORE_SLASH_POOL.filter { it.name !in usedSlashNames }
            for (spec in deterministicShuffle(slashPool, shuffleSeed xor 0x13579B)) {
                if (cards.size >= 4) break
                if (usedSlashNames.add(spec.name)) {
                    cards.add(makeCoreCard(spec, "auto_slash"))
                }
            }
        }
        cards.take(4)
    }

    // 状态二上半 2×2（4 张随机核心斜杠）
    val exploreSlashCards = remember(slashCommands, shuffleSeed, currentLang) {
        val availableCore = if (slashCommands.isNotEmpty()) {
            val hit = LAUNCHPAD_CORE_SLASH_POOL.filter { gatewayByName.containsKey(it.name) }
            if (hit.size >= 4) hit else LAUNCHPAD_CORE_SLASH_POOL
        } else {
            LAUNCHPAD_CORE_SLASH_POOL
        }
        deterministicShuffle(availableCore, shuffleSeed xor 0x5A3C91)
            .take(4)
            .map { makeCoreCard(it, "exp_slash") }
    }

    // 状态二下半 2×2（4 张按模式切换的提示词池）
    val explorePromptCards = remember(isPureChat, uncommittedFileCount, shuffleSeed, currentLang) {
        val pool = if (isPureChat) {
            LAUNCHPAD_PURE_CHAT_PROMPT_POOL
        } else {
            LAUNCHPAD_WORKSPACE_PROMPT_POOL.filter { !it.requiresDirtyFiles || uncommittedFileCount > 0 }
        }
        deterministicShuffle(pool, shuffleSeed xor 0x2F8B4D)
            .take(4)
            .map { makePromptCard(it, "exp_prompt") }
    }

    fun triggerCard(card: LaunchCardItem) {
        haptic.light()
        when (val act = card.action) {
            is LaunchCardAction.FillPrompt -> onFillPrompt(act.prompt)
            is LaunchCardAction.ApplyWorkflow -> (onSelectWorkflowTemplate ?: onFillPrompt)(act.prompt)
            is LaunchCardAction.SelectSlash -> {
                SlashUsageLocalStore.record(context, act.option.name)
                onSelectSlashCommand(act.option)
            }
        }
    }

    fun handleLongPressPin(item: LaunchpadShortcutItem) {
        scope.launch {
            if (LaunchpadShortcutsStore.isPinned(item.kind, item.ref)) {
                haptic.light()
                LaunchpadShortcutsStore.unpin(context, item.kind, item.ref)
                Toast.makeText(context, t20(currentLang, "已从 2×2 移除", "已從 2×2 移除", "Removed from 2×2", "2×2 から削除しました", "2×2'den kaldırıldı", "Đã gỡ khỏi 2×2", "2×2에서 제거됨", "Removido do 2×2", "Убрано из 2×2", "Quitado de 2×2", "Aus 2×2 entfernt", "Retiré de la grille 2×2", "Dihapus dari 2×2", "นำออกจาก 2×2 แล้ว", "Rimosso da 2×2", "Usunięto z 2×2", "تمت الإزالة من 2×2", "Видалено з 2×2", "הוסר מ-2×2", "Dibuang daripada 2×2"), Toast.LENGTH_SHORT).show()
                return@launch
            }
            when (LaunchpadShortcutsStore.pin(context, item)) {
                LaunchpadPinResult.ADDED -> {
                    haptic.medium()
                    val count = LaunchpadShortcutsStore.state.value.items.size
                    Toast.makeText(context, t20(currentLang, "已固定到新建页 2×2 ($count/4)", "已釘選至新增頁 2×2 ($count/4)", "Pinned to 2×2 ($count/4)", "2×2 に固定しました ($count/4)", "2×2'ye sabitlendi ($count/4)", "Đã ghim vào 2×2 ($count/4)", "2×2에 고정됨 ($count/4)", "Fixado no 2×2 ($count/4)", "Закреплено в 2×2 ($count/4)", "Fijado en 2×2 ($count/4)", "In 2×2 angepinnt ($count/4)", "Épinglé en 2×2 ($count/4)", "Disematkan ke 2×2 ($count/4)", "ปักหมุดใน 2×2 แล้ว ($count/4)", "Fissato in 2×2 ($count/4)", "Przypięto do 2×2 ($count/4)", "تم التثبيت في 2×2 ($count/4)", "Закріплено в 2×2 ($count/4)", "הוצמד ל-2×2 ($count/4)", "Disemat ke 2×2 ($count/4)"), Toast.LENGTH_SHORT).show()
                }
                LaunchpadPinResult.ALREADY_PINNED -> Unit
                LaunchpadPinResult.FULL -> {
                    haptic.medium()
                    pendingPinItem = item
                    showConfiguratorSheet = true
                }
            }
        }
    }

    Box(
        modifier = modifier
            .fillMaxSize()
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClick = {
                    if (!isWideHardwareMode && (isImeVisible || isInputFocused)) {
                        onDismissKeyboard()
                    }
                }
            ),
        contentAlignment = Alignment.TopCenter
    ) {
        Column(
            modifier = Modifier
                .widthIn(max = 540.dp)
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 18.dp, vertical = 16.dp)
        ) {
            // 顶部工作区选择栏：固定锚定偏上方位置与恒定高度，不随键盘折叠/展开移动或产生动效
            LaunchpadWorkspacePulseBar(
                isPureChat = isPureChat,
                isDraftConversation = isDraftConversation,
                workspaceDisplayName = workspaceDisplayName,
                gitBranch = gitBranch,
                uncommittedFileCount = uncommittedFileCount,
                currentLang = currentLang,
                onSwitchWorkspace = onSwitchWorkspace,
                onTapDirtyFiles = onTapDirtyFiles
            )

            Spacer(modifier = Modifier.height(22.dp))

            // 下方双态内容区：直接切换，无闪烁动效
            if (isShowingFocusState) {
                    // 状态一 · 速发聚焦态（舒展防误触间距）
                    Column(
                        modifier = Modifier.fillMaxWidth(),
                        verticalArrangement = Arrangement.spacedBy(14.dp)
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Text(
                                text = t20(currentLang, "快捷起手", "快捷起手", "Quick Start", "クイック起動", "Hızlı Başlat", "Bắt đầu nhanh", "빠른 시작", "Início Rápido", "Быстрый старт", "Inicio rápido", "Schnellstart", "Démarrage rapide", "Mulai Cepat", "เริ่มต้นด่วน", "Avvio rapido", "Szybki start", "بدء سريع", "Швидкий старт", "התחלה מהירה", "Mula Pantas"),
                                color = colors.textSecondary,
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.Medium,
                                modifier = Modifier.padding(start = 2.dp)
                            )
                            Spacer(modifier = Modifier.weight(1f))
                            if (isWideHardwareMode) {
                                WideModeTogglePill(
                                    isExplore = false,
                                    currentLang = currentLang,
                                    onToggle = { wideScreenExploreMode = true }
                                )
                            } else {
                                Row(
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .background(colors.surface.copy(alpha = 0.72f))
                                        .clickable {
                                            haptic.light()
                                            onDismissKeyboard()
                                        }
                                        .padding(horizontal = 10.dp, vertical = 6.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(3.dp)
                                ) {
                                    Text(
                                        text = t20(currentLang, "探索与配置", "探索與設定", "Explore & Edit", "探索と設定", "Keşfet ve Düzenle", "Khám phá & Sửa", "탐색 및 설정", "Explorar e Editar", "Обзор и настройка", "Explorar y editar", "Entdecken & Bearbeiten", "Explorer et éditer", "Jelajahi & Ubah", "สำรวจและตั้งค่า", "Esplora e modifica", "Przeglądaj i edytuj", "استكشاف وتخصيص", "Огляд і налаштування", "עיון ועריכה", "Teroka & Sunting"),
                                        color = colors.textSecondary,
                                        fontSize = 12.5.sp,
                                        fontWeight = FontWeight.Medium
                                    )
                                    Icon(
                                        imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                                        contentDescription = null,
                                        tint = colors.textSecondary,
                                        modifier = Modifier.size(14.dp)
                                    )
                                }
                            }
                        }

                        LaunchpadTwoColumnGrid(
                            cards = quickFocusCards,
                            allowLongPressPin = false,
                            pinnedIds = emptySet(),
                            onTap = ::triggerCard,
                            onLongPressPin = ::handleLongPressPin
                        )
                    }
                } else {
                    // 状态二 · 全屏探索与配置态
                    val pinnedIds = remember(shortcutState) { shortcutState.items.map { it.stableId() }.toSet() }
                    Column(
                        modifier = Modifier.fillMaxWidth(),
                        verticalArrangement = Arrangement.spacedBy(18.dp)
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Row(
                                modifier = Modifier
                                    .weight(1f)
                                    .clip(RoundedCornerShape(14.dp))
                                    .background(colors.surface)
                                    .border(0.9.dp, colors.accentIndigo.copy(alpha = 0.22f), RoundedCornerShape(14.dp))
                                    .clickable {
                                        haptic.light()
                                        pendingPinItem = null
                                        showConfiguratorSheet = true
                                    }
                                    .padding(horizontal = 13.dp, vertical = 11.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(9.dp)
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(26.dp)
                                        .clip(RoundedCornerShape(7.dp))
                                        .background(colors.accentIndigo.copy(alpha = 0.14f)),
                                    contentAlignment = Alignment.Center
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.GridView,
                                        contentDescription = null,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(14.dp)
                                    )
                                }
                                Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(1.5.dp)) {
                                    Text(
                                        text = t20(currentLang, "自定义 2×2 快捷指令", "自訂 2×2 快捷指令", "Customize 2×2 Shortcuts", "2×2 ショートカット設定", "2×2 Kısayolları Özelleştir", "Tùy chỉnh lối tắt 2×2", "2×2 단축키 설정", "Personalizar Atalhos 2×2", "Настроить ярлыки 2×2", "Personalizar accesos 2×2", "2×2-Kurzbefehle anpassen", "Personnaliser les raccourcis 2×2", "Sesuaikan Pintasan 2×2", "ปรับแต่งทางลัด 2×2", "Personalizza scorciatoie 2×2", "Dostosuj skróty 2×2", "تخصيص اختصارات 2×2", "Налаштувати ярлики 2×2", "התאמת קיצורי 2×2", "Suaikan Pintasan 2×2"),
                                        color = colors.textPrimary,
                                        fontSize = 13.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1
                                    )
                                    Text(
                                        text = if (shortcutState.customized) {
                                            t20(
                                                currentLang,
                                                "已固定 ${shortcutState.items.size}/4 项 · 长按下方卡片亦可一键添加",
                                                "已釘選 ${shortcutState.items.size}/4 項 · 長按下方卡片亦可一鍵新增",
                                                "${shortcutState.items.size}/4 pinned · Long-press cards below to pin",
                                                "${shortcutState.items.size}/4 固定済み · カード長押しで追加",
                                                "${shortcutState.items.size}/4 sabitlendi · Sabitlemek için karta uzun basın",
                                                "Đã ghim ${shortcutState.items.size}/4 · Nhấn giữ thẻ bên dưới để ghim",
                                                "${shortcutState.items.size}/4 고정됨 · 아래 카드를 길게 눌러 추가",
                                                "${shortcutState.items.size}/4 fixados · Segure um cartão abaixo para fixar",
                                                "Закреплено ${shortcutState.items.size}/4 · Удерживайте карточку ниже",
                                                "${shortcutState.items.size}/4 fijados · Mantén presionada una tarjeta",
                                                "${shortcutState.items.size}/4 angepinnt · Karte unten lang drücken",
                                                "${shortcutState.items.size}/4 épinglés · Appui long pour épingler",
                                                "${shortcutState.items.size}/4 disematkan · Tekan lama kartu untuk sematkan",
                                                "ปักหมุด ${shortcutState.items.size}/4 · กดค้างที่การ์ดด้านล่างเพื่อปักหมุด",
                                                "${shortcutState.items.size}/4 fissati · Tieni premuta una scheda per fissare",
                                                "Przypięto ${shortcutState.items.size}/4 · Przytrzymaj kartę poniżej, aby przypiąć",
                                                "مثبّت ${shortcutState.items.size}/4 · اضغط مطوّلاً على أي بطاقة أدناه للتثبيت",
                                                "Закріплено ${shortcutState.items.size}/4 · Утримуйте картку нижче",
                                                "הוצמדו ${shortcutState.items.size}/4 · לחיצה ארוכה על כרטיס להצמדה",
                                                "${shortcutState.items.size}/4 disemat · Tekan lama kad di bawah untuk semat"
                                            )
                                        } else {
                                            t20(
                                                currentLang,
                                                "当前为随机推荐 · 长按下方卡片可一键固定",
                                                "目前為隨機推薦 · 長按下方卡片可一鍵釘選",
                                                "Random discovery · Long-press any card below to pin",
                                                "ランダム表示中 · カード長押しで固定可能",
                                                "Rastgele keşif · Sabitlemek için karta uzun basın",
                                                "Gợi ý ngẫu nhiên · Nhấn giữ thẻ bất kỳ để ghim",
                                                "랜덤 추천 중 · 아래 카드를 길게 눌러 고정",
                                                "Sugestões aleatórias · Segure qualquer cartão para fixar",
                                                "Удерживайте карточку для закрепления",
                                                "Mantén presionada una tarjeta para fijar",
                                                "Zufall · Karte zum Anpinnen lang drücken",
                                                "Aléatoire · Appui long pour épingler",
                                                "Acak · Tekan lama kartu untuk sematkan",
                                                "สุ่มแนะนำ · กดค้างที่การ์ดเพื่อปักหมุด",
                                                "Casuale · Tieni premuta una scheda per fissarla",
                                                "Losowo · Przytrzymaj kartę, aby ją przypiąć",
                                                "اقتراحات عشوائية · اضغط مطوّلاً على أي بطاقة للتثبيت",
                                                "Випадково · Утримуйте картку для закріплення",
                                                "אקראי · לחיצה ארוכה על כרטיס להצמדה",
                                                "Rawak · Tekan lama mana-mana kad untuk semat"
                                            )
                                        },
                                        color = colors.textSecondary,
                                        fontSize = 11.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                                Icon(
                                    imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                                    contentDescription = null,
                                    tint = colors.textSecondary.copy(alpha = 0.7f),
                                    modifier = Modifier.size(16.dp)
                                )
                            }

                            if (isWideHardwareMode) {
                                WideModeTogglePill(
                                    isExplore = true,
                                    currentLang = currentLang,
                                    onToggle = { wideScreenExploreMode = false }
                                )
                            }
                        }

                        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text(
                                    text = t20(currentLang, "探索斜杠指令", "探索斜線指令", "Discover Slash Commands", "スラッシュコマンド探索", "Slash Komutlarını Keşfet", "Khám phá lệnh gạch chéo", "슬래시 명령 탐색", "Explorar Comandos Slash", "Обзор slash-команд", "Explorar comandos slash", "Slash-Befehle entdecken", "Commandes slash", "Jelajahi Perintah Slash", "สำรวจคำสั่งสแลช", "Scopri comandi slash", "Odkryj polecenia slash", "استكشف أوامر الشرطة المائلة", "Огляд slash-команд", "גילוי פקודות לוכסן", "Teroka Perintah Slash"),
                                    color = colors.textSecondary,
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.Medium,
                                    modifier = Modifier.padding(start = 2.dp)
                                )
                                Spacer(modifier = Modifier.weight(1f))
                                Row(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(8.dp))
                                        .clickable {
                                            haptic.light()
                                            shuffleSeed += 1
                                        }
                                        .padding(horizontal = 8.dp, vertical = 4.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    LaunchpadSvgIcon(svgKey = "shuffle_refresh", tint = colors.textSecondary, size = 12.5.dp)
                                    Text(
                                        text = t20(currentLang, "换一批", "換一批", "Shuffle", "入れ替え", "Karıştır", "Đổi gợi ý", "새로 고침", "Misturar", "Обновить", "Mezclar", "Mischen", "Mélanger", "Acak", "สุ่มใหม่", "Mescola", "Losuj", "تبديل", "Перемішати", "ערבוב", "Rawak"),
                                        color = colors.textSecondary,
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.Medium
                                    )
                                }
                            }

                            LaunchpadTwoColumnGrid(
                                cards = exploreSlashCards,
                                allowLongPressPin = true,
                                pinnedIds = pinnedIds,
                                onTap = ::triggerCard,
                                onLongPressPin = ::handleLongPressPin
                            )
                        }

                        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                            Text(
                                text = if (isPureChat) {
                                    t20(currentLang, "独立对话任务表达", "獨立對話任務表達", "Chat Prompt Ideas", "チャット向けプロンプト例", "Sohbet İstem Önerileri", "Gợi ý lệnh trò chuyện", "채팅 프롬프트 추천", "Ideias de Prompt para Chat", "Идеи промптов для чата", "Ideas de prompts para chat", "Chat-Prompt-Ideen", "Idées de prompts chat", "Ide Prompt Obrolan", "ไอเดียพรอมต์แชท", "Idee prompt per chat", "Pomysły na prompty czatu", "أفكار لمطالبات المحادثة", "Ідеї промптів для чату", "רעיונות לפרומפטים לשיחה", "Idea Prom Sembang")
                                } else {
                                    t20(currentLang, "代码工作区任务表达", "程式碼工作區任務表達", "Workspace Prompt Ideas", "開発ワークスペース向け例", "Çalışma Alanı İstem Önerileri", "Gợi ý lệnh không gian mã", "워크스페이스 프롬프트 추천", "Ideias de Prompt para Workspace", "Идеи для рабочей области", "Ideas para el espacio de trabajo", "Workspace-Prompt-Ideen", "Idées pour l'espace de travail", "Ide Prompt Workspace", "ไอเดียพรอมต์เวิร์กสเปซ", "Idee per lo spazio di lavoro", "Pomysły dla przestrzeni roboczej", "أفكار لمطالبات مساحة العمل", "Ідеї для робочого простору", "רעיונות לסביבת העבודה", "Idea Prom Ruang Kerja")
                                },
                                color = colors.textSecondary,
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.Medium,
                                modifier = Modifier.padding(start = 2.dp)
                            )

                            LaunchpadTwoColumnGrid(
                                cards = explorePromptCards,
                                allowLongPressPin = true,
                                pinnedIds = pinnedIds,
                                onTap = ::triggerCard,
                                onLongPressPin = ::handleLongPressPin
                            )
                        }
                    }
                }
        }
    }

    if (showConfiguratorSheet) {
        LaunchpadShortcutConfiguratorSheet(
            workflowTemplates = workflowTemplates,
            slashCommands = slashCommands,
            pendingPinItem = pendingPinItem,
            onDismiss = {
                showConfiguratorSheet = false
                pendingPinItem = null
            },
            onOpenWorkflowManager = onOpenWorkflowTemplates
        )
    }
}

@Composable
private fun WideModeTogglePill(
    isExplore: Boolean,
    currentLang: L10n.AppLang,
    onToggle: () -> Unit
) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = Modifier
            .clip(CircleShape)
            .background(colors.accentIndigo.copy(alpha = 0.13f))
            .clickable(onClick = onToggle)
            .padding(horizontal = 10.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp)
    ) {
        Icon(
            imageVector = if (isExplore) Icons.Default.Bolt else Icons.Default.Explore,
            contentDescription = null,
            tint = colors.accentIndigo,
            modifier = Modifier.size(13.dp)
        )
        Text(
            text = if (isExplore) t20(currentLang, "快捷 2×2", "快捷 2×2", "Quick 2×2", "2×2", "Hızlı 2×2", "Nhanh 2×2", "빠른 2×2", "Rápido 2×2", "Быстр. 2×2", "Rápido 2×2", "Schnell 2×2", "Rapide 2×2", "Cepat 2×2", "ด่วน 2×2", "Rapido 2×2", "Szybkie 2×2", "سريع 2×2", "Швидкі 2×2", "מהיר 2×2", "Pantas 2×2") else t20(currentLang, "探索与配置", "探索與設定", "Explore", "探索", "Keşfet", "Khám phá", "탐색", "Explorar", "Обзор", "Explorar", "Entdecken", "Explorer", "Jelajahi", "สำรวจ", "Esplora", "Przeglądaj", "استكشاف", "Огляд", "עיון", "Teroka"),
            color = colors.accentIndigo,
            fontSize = 12.sp,
            fontWeight = FontWeight.SemiBold
        )
    }
}

@Composable
private fun LaunchpadWorkspacePulseBar(
    isPureChat: Boolean,
    isDraftConversation: Boolean,
    workspaceDisplayName: String,
    gitBranch: String?,
    uncommittedFileCount: Int,
    currentLang: L10n.AppLang,
    onSwitchWorkspace: () -> Unit,
    onTapDirtyFiles: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val shape = RoundedCornerShape(14.dp)
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(46.dp)
            .clip(shape)
            .background(colors.surface)
            .border(0.7.dp, colors.border, shape)
            .padding(horizontal = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        if (isPureChat) {
            Icon(
                imageVector = Icons.Default.ChatBubble,
                contentDescription = null,
                tint = colors.accentIndigo,
                modifier = Modifier.size(15.dp)
            )
            Text(
                text = t20(currentLang, "独立对话 · 不关联代码工作区", "獨立對話 · 不關聯程式碼工作區", "Standalone chat · No workspace linked", "単独チャット · ワークスペース未連携", "Bağımsız sohbet · Çalışma alanı bağlı değil", "Trò chuyện độc lập · Không gắn workspace", "독립 대화 · 워크스페이스 미연결", "Conversa independente · Sem workspace vinculado", "Отдельный чат · Без рабочей области", "Chat independiente · Sin espacio vinculado", "Einzelchat · Kein Workspace verknüpft", "Chat autonome · Aucun workspace lié", "Obrolan mandiri · Tanpa workspace", "แชทอิสระ · ไม่ผูกเวิร์กสเปซ", "Chat autonoma · Nessun workspace collegato", "Niezależny czat · Bez powiązanego obszaru", "محادثة مستقلة · بدون مساحة عمل مرتبطة", "Окремий чат · Без робочого простору", "שיחה עצמאית · ללא סביבת עבודה מקושרת", "Sembang kendiri · Tiada ruang kerja dipautkan"),
                color = colors.textSecondary,
                fontSize = 13.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f)
            )
            if (isDraftConversation) {
                Text(
                    text = t20(currentLang, "选工作区", "選工作區", "Workspace", "選択", "Alan Seç", "Chọn vùng", "워크스페이스", "Workspace", "Область", "Espacio", "Workspace", "Espace", "Workspace", "เวิร์กสเปซ", "Spazio", "Obszar", "مساحة عمل", "Простір", "סביבת עבודה", "Ruang Kerja"),
                    color = colors.accentIndigo,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold,
                    modifier = Modifier
                        .clickable(onClick = onSwitchWorkspace)
                        .padding(horizontal = 6.dp, vertical = 4.dp)
                )
            }
        } else {
            Icon(
                imageVector = Icons.Default.Folder,
                contentDescription = null,
                tint = colors.accentIndigo,
                modifier = Modifier.size(15.dp)
            )
            Text(
                text = workspaceDisplayName,
                color = colors.textPrimary,
                fontSize = 13.5.sp,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f, fill = false)
            )
            if (!gitBranch.isNullOrBlank()) {
                Text(
                    text = gitBranch,
                    color = colors.textSecondary,
                    fontSize = 11.sp,
                    fontFamily = FontFamily.Monospace,
                    maxLines = 1,
                    modifier = Modifier
                        .clip(RoundedCornerShape(5.dp))
                        .background(colors.textPrimary.copy(alpha = 0.06f))
                        .padding(horizontal = 6.dp, vertical = 2.dp)
                )
            }
            if (uncommittedFileCount > 0) {
                Text(
                    text = t20(currentLang, "$uncommittedFileCount 改动", "$uncommittedFileCount 變更", "$uncommittedFileCount dirty", "$uncommittedFileCount 変更", "$uncommittedFileCount değiş.", "$uncommittedFileCount thay đổi", "변경 ${uncommittedFileCount}건", "$uncommittedFileCount alt.", "$uncommittedFileCount изм.", "$uncommittedFileCount camb.", "$uncommittedFileCount geänd.", if (uncommittedFileCount <= 1) "$uncommittedFileCount modif." else "$uncommittedFileCount modifs", "$uncommittedFileCount ubah", "$uncommittedFileCount แก้ไข", if (uncommittedFileCount == 1) "1 mod." else "$uncommittedFileCount mod.", "$uncommittedFileCount zm.", "$uncommittedFileCount تعديل", "$uncommittedFileCount змін", if (uncommittedFileCount == 1) "שינוי 1" else "$uncommittedFileCount שינויים", "$uncommittedFileCount ubahan"),
                    color = LP_AMBER,
                    fontSize = 11.sp,
                    fontWeight = FontWeight.SemiBold,
                    modifier = Modifier
                        .clip(RoundedCornerShape(5.dp))
                        .background(LP_AMBER.copy(alpha = 0.14f))
                        .clickable(onClick = onTapDirtyFiles)
                        .padding(horizontal = 6.dp, vertical = 2.dp)
                )
            } else if (!gitBranch.isNullOrBlank()) {
                Text(
                    text = t20(currentLang, "干净", "乾淨", "Clean", "クリーン", "Temiz", "Sạch", "깨끗함", "Limpo", "Чисто", "Limpio", "Sauber", "Propre", "Bersih", "สะอาด", "Pulito", "Czysto", "نظيف", "Чисто", "נקי", "Bersih"),
                    color = colors.textSecondary,
                    fontSize = 11.sp
                )
            }
            Spacer(modifier = Modifier.weight(1f))
            if (isDraftConversation) {
                Text(
                    text = t20(currentLang, "切换", "切換", "Switch", "切替", "Değiştir", "Đổi", "전환", "Trocar", "Сменить", "Cambiar", "Wechseln", "Changer", "Ganti", "สลับ", "Cambia", "Zmień", "تبديل", "Змінити", "החלפה", "Tukar"),
                    color = colors.accentIndigo,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold,
                    modifier = Modifier
                        .clickable(onClick = onSwitchWorkspace)
                        .padding(horizontal = 6.dp, vertical = 4.dp)
                )
            }
        }
    }
}

internal fun bidiSafeLaunchpadTitle(raw: String, isRtl: Boolean): String {
    if (!isRtl || !raw.startsWith("/")) return raw
    val spaceIdx = raw.indexOfFirst { it.isWhitespace() }
    return if (spaceIdx < 0) {
        "\u2066$raw\u2069"
    } else {
        "\u2066${raw.substring(0, spaceIdx)}\u2069${raw.substring(spaceIdx)}"
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun LaunchpadTwoColumnGrid(
    cards: List<LaunchCardItem>,
    allowLongPressPin: Boolean,
    pinnedIds: Set<String>,
    onTap: (LaunchCardItem) -> Unit,
    onLongPressPin: (LaunchpadShortcutItem) -> Unit
) {
    val colors = AntigravityTheme.colors
    val isRtl = LocalLayoutDirection.current == LayoutDirection.Rtl
    Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
        cards.chunked(2).forEach { rowCards ->
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                rowCards.forEach { card ->
                    val isPinned = allowLongPressPin && card.shortcutItem?.stableId()?.let { it in pinnedIds } == true
                    Column(
                        modifier = Modifier
                            .weight(1f)
                            .clip(RoundedCornerShape(14.dp))
                            .background(colors.surface)
                            .border(
                                width = 0.75.dp,
                                color = if (isPinned) colors.accentIndigo.copy(alpha = 0.35f) else colors.border,
                                shape = RoundedCornerShape(14.dp)
                            )
                            .combinedClickable(
                                onClick = { onTap(card) },
                                onLongClick = if (allowLongPressPin && card.shortcutItem != null) {
                                    { onLongPressPin(card.shortcutItem) }
                                } else null
                            )
                            .padding(horizontal = 13.dp, vertical = 13.5.dp),
                        verticalArrangement = Arrangement.spacedBy(6.5.dp)
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(7.dp)
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(22.dp)
                                    .clip(RoundedCornerShape(6.5.dp))
                                    .background(card.tint.copy(alpha = 0.13f)),
                                contentAlignment = Alignment.Center
                            ) {
                                LaunchpadSvgIcon(svgKey = card.svgKey, tint = card.tint, size = 13.5.dp)
                            }
                            Text(
                                text = bidiSafeLaunchpadTitle(card.title, isRtl),
                                color = colors.textPrimary,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f)
                            )
                            if (isPinned) {
                                Icon(
                                    imageVector = Icons.Default.PushPin,
                                    contentDescription = null,
                                    tint = colors.accentIndigo.copy(alpha = 0.85f),
                                    modifier = Modifier.size(11.dp)
                                )
                            }
                        }
                        Text(
                            text = card.subtitle,
                            color = colors.textSecondary,
                            fontSize = 11.5.sp,
                            lineHeight = 15.sp,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
                if (rowCards.size == 1) {
                    Spacer(modifier = Modifier.weight(1f))
                }
            }
        }
    }
}
