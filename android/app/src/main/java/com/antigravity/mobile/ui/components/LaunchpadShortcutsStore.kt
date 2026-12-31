package com.antigravity.mobile.ui.components

import android.content.Context
import android.widget.Toast
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.NavigateBefore
import androidx.compose.material.icons.automirrored.filled.NavigateNext
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.AddCircleOutline
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Tune
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.LaunchpadShortcutItem
import com.antigravity.mobile.data.model.LaunchpadShortcutsResponse
import com.antigravity.mobile.data.model.SlashCommandOption
import com.antigravity.mobile.data.model.WorkflowTemplateRecord
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json

data class LaunchpadShortcutsState(
    val customized: Boolean = false,
    val items: List<LaunchpadShortcutItem> = emptyList()
)

enum class LaunchpadPinResult {
    ADDED,
    ALREADY_PINNED,
    FULL
}

/**
 * 新建对话 2×2 快捷指令本地缓存 + Go 网关 `/gateway/launchpad-shortcuts` 跨端同步仓库。
 */
object LaunchpadShortcutsStore {
    const val MAX_SLOTS = 4
    private const val PREF_NAME = "mgy_launchpad_shortcuts_v1"
    private const val KEY_PAYLOAD = "payload_json"

    private val json = Json { ignoreUnknownKeys = true; encodeDefaults = true }

    @Serializable
    private data class CachedPayload(
        val customized: Boolean = false,
        val items: List<LaunchpadShortcutItem> = emptyList()
    )

    private val _state = MutableStateFlow(LaunchpadShortcutsState())
    val state: StateFlow<LaunchpadShortcutsState> = _state.asStateFlow()

    @Volatile
    private var loadedFromDisk = false

    fun ensureLoaded(context: Context): LaunchpadShortcutsState {
        if (!loadedFromDisk) {
            synchronized(this) {
                if (!loadedFromDisk) {
                    val prefs = context.applicationContext.getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE)
                    val raw = prefs.getString(KEY_PAYLOAD, null)
                    if (!raw.isNullOrBlank()) {
                        runCatching { json.decodeFromString<CachedPayload>(raw) }.onSuccess { cached ->
                            val clean = cached.items.map { it.normalized() }.take(MAX_SLOTS)
                            _state.value = LaunchpadShortcutsState(
                                customized = cached.customized && clean.isNotEmpty(),
                                items = if (cached.customized && clean.isNotEmpty()) clean else emptyList()
                            )
                        }
                    }
                    loadedFromDisk = true
                }
            }
        }
        return _state.value
    }

    private fun saveCache(context: Context, next: LaunchpadShortcutsState) {
        val prefs = context.applicationContext.getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE)
        val encoded = json.encodeToString(CachedPayload(next.customized, next.items))
        prefs.edit().putString(KEY_PAYLOAD, encoded).apply()
    }

    private fun resolveApiClient(context: Context): ApiClient {
        return ApiClient.defaultInstance ?: ApiClient(
            context.applicationContext,
            PreferencesManager.shared(context.applicationContext)
        )
    }

    fun isPinned(kind: String, ref: String): Boolean {
        val targetId = LaunchpadShortcutItem(kind = kind, ref = ref).stableId()
        return _state.value.items.any { it.stableId() == targetId }
    }

    suspend fun refresh(context: Context) {
        ensureLoaded(context)
        resolveApiClient(context).fetchLaunchpadShortcuts().onSuccess { resp: LaunchpadShortcutsResponse ->
            val clean = resp.items.map { it.normalized() }.take(MAX_SLOTS)
            val effectiveCustom = resp.customized && clean.isNotEmpty()
            val next = LaunchpadShortcutsState(
                customized = effectiveCustom,
                items = if (effectiveCustom) clean else emptyList()
            )
            if (next != _state.value) {
                _state.value = next
                saveCache(context, next)
            }
        }
    }

    suspend fun applyAndSync(context: Context, raw: List<LaunchpadShortcutItem>, customized: Boolean) {
        val dedup = mutableListOf<LaunchpadShortcutItem>()
        val seen = mutableSetOf<String>()
        for (item in raw) {
            val norm = item.normalized()
            if (norm.ref.isBlank()) continue
            if (seen.add(norm.stableId())) {
                dedup.add(norm)
                if (dedup.size == MAX_SLOTS) break
            }
        }
        val effectiveCustom = customized && dedup.isNotEmpty()
        val next = LaunchpadShortcutsState(
            customized = effectiveCustom,
            items = if (effectiveCustom) dedup else emptyList()
        )
        _state.value = next
        saveCache(context, next)

        val api = resolveApiClient(context)
        val result = if (effectiveCustom) {
            api.saveLaunchpadShortcuts(next.items, true)
        } else {
            api.resetLaunchpadShortcuts()
        }
        result.onSuccess { resp ->
            val serverItems = resp.items.map { it.normalized() }.take(MAX_SLOTS)
            val serverCustom = resp.customized && serverItems.isNotEmpty()
            val synced = LaunchpadShortcutsState(
                customized = serverCustom,
                items = if (serverCustom) serverItems else emptyList()
            )
            if (synced != _state.value) {
                _state.value = synced
                saveCache(context, synced)
            }
        }
    }

    suspend fun pin(context: Context, item: LaunchpadShortcutItem): LaunchpadPinResult {
        ensureLoaded(context)
        val norm = item.normalized()
        val current = _state.value.items
        if (current.any { it.stableId() == norm.stableId() }) return LaunchpadPinResult.ALREADY_PINNED
        if (current.size >= MAX_SLOTS) return LaunchpadPinResult.FULL
        applyAndSync(context, current + norm, customized = true)
        return LaunchpadPinResult.ADDED
    }

    suspend fun unpin(context: Context, kind: String, ref: String) {
        ensureLoaded(context)
        val targetId = LaunchpadShortcutItem(kind = kind, ref = ref).stableId()
        val next = _state.value.items.filterNot { it.stableId() == targetId }
        applyAndSync(context, next, customized = next.isNotEmpty())
    }

    suspend fun removeAt(context: Context, index: Int) {
        ensureLoaded(context)
        val current = _state.value.items
        if (index !in current.indices) return
        val next = current.toMutableList().apply { removeAt(index) }
        applyAndSync(context, next, customized = next.isNotEmpty())
    }

    suspend fun replaceAt(context: Context, index: Int, item: LaunchpadShortcutItem) {
        ensureLoaded(context)
        val norm = item.normalized()
        val current = _state.value.items
        if (index !in current.indices) return
        val next = current.filterNot { it.stableId() == norm.stableId() }.toMutableList()
        val safeIdx = index.coerceIn(0, next.size)
        if (next.size >= MAX_SLOTS && safeIdx < next.size) {
            next[safeIdx] = norm
        } else if (next.size < MAX_SLOTS) {
            next.add(safeIdx, norm)
        }
        applyAndSync(context, next.take(MAX_SLOTS), customized = next.isNotEmpty())
    }

    suspend fun move(context: Context, fromIndex: Int, toIndex: Int) {
        ensureLoaded(context)
        val current = _state.value.items
        if (fromIndex !in current.indices || toIndex !in current.indices || fromIndex == toIndex) return
        val next = current.toMutableList()
        val moved = next.removeAt(fromIndex)
        next.add(toIndex, moved)
        applyAndSync(context, next, customized = true)
    }

    suspend fun resetToSmartDefaults(context: Context) {
        applyAndSync(context, emptyList(), customized = false)
    }
}

private enum class ConfigPickerTab {
    WORKFLOW, SLASH, SKILL, PROMPT
}

private data class CandidateEntry(
    val shortcut: LaunchpadShortcutItem,
    val svgKey: String,
    val tint: Color,
    val title: String,
    val subtitle: String,
    val badge: String? = null
)

@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
fun LaunchpadShortcutConfiguratorSheet(
    workflowTemplates: List<WorkflowTemplateRecord>,
    slashCommands: List<SlashCommandOption>,
    pendingPinItem: LaunchpadShortcutItem?,
    onDismiss: () -> Unit,
    onOpenWorkflowManager: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()
    val currentLangCode by L10n.currentLangFlow.collectAsState()
    val currentLang = remember(currentLangCode) { L10n.currentLang }
    val storeState by LaunchpadShortcutsStore.state.collectAsState()

    var activeTab by remember { mutableStateOf(ConfigPickerTab.WORKFLOW) }
    var searchQuery by remember { mutableStateOf("") }
    var activePending by remember(pendingPinItem) { mutableStateOf(pendingPinItem) }

    LaunchedEffect(Unit) {
        LaunchpadShortcutsStore.refresh(context)
    }

    fun t20(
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
    ): String = when (currentLang) {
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

    fun resolveDisplay(item: LaunchpadShortcutItem): Triple<String, Color, Pair<String, String>> {
        val norm = item.normalized()
        return when (norm.kind) {
            "workflow" -> {
                val wf = workflowTemplates.firstOrNull { it.id == norm.ref }
                if (wf != null) {
                    val locSub = wf.localizedSubtitle()
                    Triple(
                        "wf:${WorkflowStyleCatalog.normalizeIconKey(wf.icon)}",
                        launchpadSafeTemplateTint(wf.color),
                        wf.localizedTitle() to locSub.ifBlank { t20("自定义 Workflow", "自訂 Workflow", "Custom Workflow", "カスタム Workflow", "Özel Workflow", "Workflow tùy chỉnh", "사용자 지정 Workflow", "Workflow personalizado", "Свой Workflow", "Workflow personalizado", "Eigener Workflow", "Workflow personnalisé", "Alur Kerja kustom", "เวิร์กโฟลว์กำหนดเอง", "Workflow personalizzato", "Własny Workflow", "Workflow مخصص", "Власний Workflow", "Workflow מותאם אישית", "Workflow tersuai") }
                    )
                } else {
                    val fallbackKey = if ((norm.svgKey ?: "").startsWith("wf:")) norm.svgKey!! else "wf:workflow"
                    Triple(
                        fallbackKey,
                        launchpadSafeTemplateTint(norm.tint ?: "indigo"),
                        (norm.title ?: norm.ref) to (norm.subtitle ?: t20("Workflow 模板", "Workflow 範本", "Workflow template", "Workflow テンプレート", "Workflow şablonu", "Mẫu Workflow", "Workflow 템플릿", "Modelo de Workflow", "Шаблон Workflow", "Plantilla de Workflow", "Workflow-Vorlage", "Modèle de workflow", "Templat Alur Kerja", "เทมเพลตเวิร์กโฟลว์", "Modello Workflow", "Szablon Workflow", "قالب Workflow", "Шаблон Workflow", "תבנית Workflow", "Templat Workflow"))
                    )
                }
            }
            "slash", "skill" -> {
                val core = LAUNCHPAD_CORE_SLASH_POOL.firstOrNull { it.name == norm.ref }
                if (core != null) {
                    Triple(
                        core.svgKey,
                        core.tint,
                        t20(core.titleZh, core.titleZhHant, core.titleEn, core.titleJa, core.titleTr, core.titleVi, core.titleKo, core.titlePtBR, core.titleRu, core.titleEs, core.titleDe, core.titleFr, core.titleId, core.titleTh, core.titleIt, core.titlePl, core.titleAr, core.titleUk, core.titleHe, core.titleMs) to
                            t20(core.subZh, core.subZhHant, core.subEn, core.subJa, core.subTr, core.subVi, core.subKo, core.subPtBR, core.subRu, core.subEs, core.subDe, core.subFr, core.subId, core.subTh, core.subIt, core.subPl, core.subAr, core.subUk, core.subHe, core.subMs)
                    )
                } else {
                    val live = slashCommands.firstOrNull { it.name.equals(norm.ref, ignoreCase = true) }
                    if (live != null) {
                        val sub = live.description.trim().ifEmpty { t20("已安装技能指令", "已安裝技能指令", "Installed skill", "スキルコマンド", "Yüklü Skill", "Kỹ năng đã cài", "설치된 스킬", "Skill instalada", "Установленный навык", "Skill instalada", "Installierter Skill", "Skill installé", "Skill terpasang", "สกิลที่ติดตั้งแล้ว", "Skill installata", "Zainstalowana umiejętność", "مهارة مثبّتة", "Встановлена навичка", "מיומנות מותקנת", "Kemahiran dipasang") }
                        Triple("slash_skill", LP_TEAL, "/${live.name}" to sub)
                    } else {
                        Triple(
                            norm.svgKey ?: "slash_skill",
                            launchpadTintByName(norm.tint ?: "teal"),
                            (norm.title ?: "/${norm.ref}") to (norm.subtitle ?: t20("斜杠 / 技能", "斜線 / 技能", "Slash / Skill", "コマンド", "Slash / Skill", "Slash / Kỹ năng", "슬래시 / 스킬", "Slash / Skill", "Slash / Навык", "Slash / Skill", "Slash / Skill", "Slash / Skill", "Slash / Skill", "สแลช / สกิล", "Slash / Skill", "Slash / Skill", "Slash / Skill", "Slash / Навичка", "Slash / מיומנות", "Slash / Kemahiran"))
                        )
                    }
                }
            }
            "prompt" -> {
                val spec = LAUNCHPAD_ALL_PROMPT_POOL.firstOrNull { it.id == norm.ref }
                if (spec != null) {
                    Triple(
                        spec.svgKey,
                        spec.tint,
                        t20(spec.titleZh, spec.titleZhHant, spec.titleEn, spec.titleJa, spec.titleTr, spec.titleVi, spec.titleKo, spec.titlePtBR, spec.titleRu, spec.titleEs, spec.titleDe, spec.titleFr, spec.titleId, spec.titleTh, spec.titleIt, spec.titlePl, spec.titleAr, spec.titleUk, spec.titleHe, spec.titleMs) to
                            t20(spec.subZh, spec.subZhHant, spec.subEn, spec.subJa, spec.subTr, spec.subVi, spec.subKo, spec.subPtBR, spec.subRu, spec.subEs, spec.subDe, spec.subFr, spec.subId, spec.subTh, spec.subIt, spec.subPl, spec.subAr, spec.subUk, spec.subHe, spec.subMs)
                    )
                } else {
                    Triple(
                        norm.svgKey ?: "prompt_draft",
                        launchpadTintByName(norm.tint ?: "blue"),
                        (norm.title ?: norm.ref) to (norm.subtitle ?: t20("场景提示词模板", "場景提示詞範本", "Prompt template", "テンプレート", "İstem şablonu", "Mẫu lệnh", "프롬프트 템플릿", "Modelo de prompt", "Шаблон промпта", "Plantilla de prompt", "Prompt-Vorlage", "Modèle de prompt", "Templat prompt", "เทมเพลตพรอมต์", "Modello di prompt", "Szablon promptu", "قالب مطالبة", "Шаблон промпта", "תבנית פרומפט", "Templat prom"))
                    )
                }
            }
            else -> Triple("slash_skill", LP_INDIGO, (norm.title ?: norm.ref) to (norm.subtitle ?: ""))
        }
    }

    fun toggleCandidate(item: LaunchpadShortcutItem) {
        scope.launch {
            if (LaunchpadShortcutsStore.isPinned(item.kind, item.ref)) {
                haptic.light()
                LaunchpadShortcutsStore.unpin(context, item.kind, item.ref)
            } else {
                when (LaunchpadShortcutsStore.pin(context, item)) {
                    LaunchpadPinResult.ADDED -> {
                        haptic.light()
                        val count = LaunchpadShortcutsStore.state.value.items.size
                        Toast.makeText(context, t20("已固定到 2×2 ($count/4)", "已釘選至 2×2 ($count/4)", "Pinned to 2×2 ($count/4)", "2×2 に固定 ($count/4)", "2×2'ye sabitlendi ($count/4)", "Đã ghim vào 2×2 ($count/4)", "2×2에 고정됨 ($count/4)", "Fixado no 2×2 ($count/4)", "Закреплено в 2×2 ($count/4)", "Fijado en 2×2 ($count/4)", "In 2×2 angepinnt ($count/4)", "Épinglé en 2×2 ($count/4)", "Disematkan ke 2×2 ($count/4)", "ปักหมุดใน 2×2 แล้ว ($count/4)", "Fissato in 2×2 ($count/4)", "Przypięto do 2×2 ($count/4)", "تم التثبيت في 2×2 ($count/4)", "Закріплено в 2×2 ($count/4)", "ננעץ ב-2×2 ($count/4)", "Disematkan ke 2×2 ($count/4)"), Toast.LENGTH_SHORT).show()
                    }
                    LaunchpadPinResult.ALREADY_PINNED -> Unit
                    LaunchpadPinResult.FULL -> {
                        haptic.medium()
                        Toast.makeText(context, t20("已选满 4 项，请先在上方移除一项", "已選滿 4 項，請先在上方移除一項", "4/4 slots full — remove one above first", "4枠が満枠です。上から1つ削除してください", "4/4 yuva dolu — önce yukarıdan birini kaldırın", "Đã đầy 4/4 ô — hãy gỡ bớt một mục phía trên trước", "4/4 슬롯이 가득 찼어요. 위에서 하나를 먼저 제거해 주세요", "4/4 espaços cheios — remova um acima primeiro", "Все 4 слота заняты — сначала удалите один выше", "4/4 espacios llenos — quita uno arriba primero", "Alle 4 Plätze belegt — entferne oben zuerst einen", "4/4 emplacements occupés — retirez-en un ci-dessus", "Slot 4/4 penuh — hapus salah satu di atas dulu", "ครบ 4/4 ช่องแล้ว — ลบรายการด้านบนออกก่อน", "4/4 slot occupati — rimuovine prima uno sopra", "Wszystkie 4 miejsca zajęte — najpierw usuń jedno powyżej", "الخانات 4/4 ممتلئة — أزل واحدة بالأعلى أولاً", "Усі 4 слоти зайняті — спершу приберіть один вище", "כל 4 המשבצות מלאות — הסר אחת למעלה קודם", "Slot 4/4 penuh — buang satu di atas dahulu"), Toast.LENGTH_SHORT).show()
                    }
                }
            }
        }
    }

    val localCounts by produceState(
        initialValue = SlashUsageLocalStore.peekCounts(),
        key1 = context
    ) {
        value = SlashUsageLocalStore.loadCounts(context)
    }
    val gatewayByName = remember(slashCommands) { slashCommands.associateBy { it.name.lowercase() } }
    val q = searchQuery.trim().lowercase()

    val candidates = remember(activeTab, q, workflowTemplates, slashCommands, currentLang, localCounts) {
        when (activeTab) {
            ConfigPickerTab.WORKFLOW -> workflowTemplates
                .filter {
                    q.isEmpty() ||
                        it.title.lowercase().contains(q) ||
                        it.subtitle.lowercase().contains(q) ||
                        it.localizedTitle().lowercase().contains(q) ||
                        it.localizedSubtitle().lowercase().contains(q)
                }
                .map { tpl ->
                    val wfIconKey = "wf:${WorkflowStyleCatalog.normalizeIconKey(tpl.icon)}"
                    val locTitle = tpl.localizedTitle()
                    val locSub = tpl.localizedSubtitle()
                    CandidateEntry(
                        shortcut = LaunchpadShortcutItem(
                            kind = "workflow",
                            ref = tpl.id,
                            title = tpl.title,
                            subtitle = tpl.subtitle,
                            svgKey = wfIconKey,
                            tint = launchpadSafeTintName(tpl.color)
                        ),
                        svgKey = wfIconKey,
                        tint = launchpadSafeTemplateTint(tpl.color),
                        title = locTitle,
                        subtitle = locSub.ifBlank { tpl.localizedTemplatePrompt() },
                        badge = if (tpl.inQuickMenu) t20("快选", "快選", "Quick", "クイック", "Hızlı", "Nhanh", "빠른 메뉴", "Rápido", "Быстр.", "Rápido", "Schnell", "Rapide", "Cepat", "ด่วน", "Rapido", "Szybkie", "سريع", "Швидко", "מהיר", "Pantas") else null
                    )
                }

            ConfigPickerTab.SLASH -> {
                val coreNames = LAUNCHPAD_CORE_SLASH_POOL.map { it.name }.toSet()
                val coreItems = LAUNCHPAD_CORE_SLASH_POOL
                    .filter { spec ->
                        q.isEmpty() || spec.name.contains(q) || spec.titleZh.lowercase().contains(q) ||
                            spec.titleZhHant.lowercase().contains(q) || spec.titleEn.lowercase().contains(q) ||
                            spec.titleTr.lowercase().contains(q) || spec.subTr.lowercase().contains(q) ||
                            spec.titleVi.lowercase().contains(q) || spec.subVi.lowercase().contains(q) ||
                            spec.titleKo.lowercase().contains(q) || spec.subKo.lowercase().contains(q) ||
                            spec.titlePtBR.lowercase().contains(q) || spec.subPtBR.lowercase().contains(q) ||
                            spec.titleRu.lowercase().contains(q) || spec.subRu.lowercase().contains(q) ||
                            spec.titleEs.lowercase().contains(q) || spec.subEs.lowercase().contains(q) ||
                            spec.titleDe.lowercase().contains(q) || spec.subDe.lowercase().contains(q) ||
                            spec.titleFr.lowercase().contains(q) || spec.subFr.lowercase().contains(q) ||
                            spec.titleId.lowercase().contains(q) || spec.subId.lowercase().contains(q) ||
                            spec.titleTh.lowercase().contains(q) || spec.subTh.lowercase().contains(q) ||
                            spec.titleIt.lowercase().contains(q) || spec.subIt.lowercase().contains(q) ||
                            spec.titlePl.lowercase().contains(q) || spec.subPl.lowercase().contains(q) ||
                            spec.titleAr.lowercase().contains(q) || spec.subAr.lowercase().contains(q) ||
                            spec.titleUk.lowercase().contains(q) || spec.subUk.lowercase().contains(q) ||
                            spec.titleHe.lowercase().contains(q) || spec.subHe.lowercase().contains(q) ||
                            spec.titleMs.lowercase().contains(q) || spec.subMs.lowercase().contains(q) ||
                            spec.subZh.lowercase().contains(q) || spec.subZhHant.lowercase().contains(q)
                    }
                    .map { spec ->
                        val count = maxOf(gatewayByName[spec.name]?.usageCount ?: 0, localCounts[spec.name] ?: 0)
                        val title = t20(spec.titleZh, spec.titleZhHant, spec.titleEn, spec.titleJa, spec.titleTr, spec.titleVi, spec.titleKo, spec.titlePtBR, spec.titleRu, spec.titleEs, spec.titleDe, spec.titleFr, spec.titleId, spec.titleTh, spec.titleIt, spec.titlePl, spec.titleAr, spec.titleUk, spec.titleHe, spec.titleMs)
                        val sub = t20(spec.subZh, spec.subZhHant, spec.subEn, spec.subJa, spec.subTr, spec.subVi, spec.subKo, spec.subPtBR, spec.subRu, spec.subEs, spec.subDe, spec.subFr, spec.subId, spec.subTh, spec.subIt, spec.subPl, spec.subAr, spec.subUk, spec.subHe, spec.subMs)
                        CandidateEntry(
                            shortcut = LaunchpadShortcutItem("slash", spec.name, title, sub, spec.svgKey, spec.tintName),
                            svgKey = spec.svgKey,
                            tint = spec.tint,
                            title = title,
                            subtitle = sub,
                            badge = if (count > 0) t20("用过 $count 次", "用過 $count 次", "${count}×", "${count}回", "${count}×", "${count}×", "${count}회", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×") else null
                        )
                    }
                val extraSystem = slashCommands
                    .filter { cmd ->
                        val lower = cmd.name.lowercase()
                        cmd.kind.equals("system", ignoreCase = true) && lower !in coreNames && lower !in LAUNCHPAD_MID_CHAT_EXCLUDED &&
                            (q.isEmpty() || lower.contains(q) || cmd.description.lowercase().contains(q))
                    }
                    .map { cmd ->
                        val count = maxOf(cmd.usageCount, localCounts[cmd.name.lowercase()] ?: 0)
                        CandidateEntry(
                            shortcut = LaunchpadShortcutItem("slash", cmd.name, "/${cmd.name}", cmd.description, "slash_skill", "blue"),
                            svgKey = "slash_skill",
                            tint = LP_BLUE,
                            title = "/${cmd.name}",
                            subtitle = cmd.description.ifBlank { t20("系统斜杠指令", "系統斜線指令", "System slash command", "システムコマンド", "Sistem slash komutu", "Lệnh hệ thống", "시스템 슬래시 명령", "Comando slash do sistema", "Системная slash-команда", "Comando slash del sistema", "System-Slash-Befehl", "Commande slash système", "Perintah slash sistem", "คำสั่งสแลชระบบ", "Comando slash di sistema", "Systemowe polecenie slash", "أمر شرطة مائل للنظام", "Системна slash-команда", "פקודת Slash של המערכת", "Perintah slash sistem") },
                            badge = if (count > 0) t20("用过 $count 次", "用過 $count 次", "${count}×", "${count}回", "${count}×", "${count}×", "${count}회", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×") else null
                        )
                    }
                coreItems + extraSystem
            }

            ConfigPickerTab.SKILL -> {
                val slashExcludedNames = LAUNCHPAD_CORE_SLASH_POOL.map { it.name }.toSet() + LAUNCHPAD_MID_CHAT_EXCLUDED
                slashCommands
                    .filter { cmd ->
                        val lower = cmd.name.lowercase()
                        !cmd.kind.equals("system", ignoreCase = true) && lower !in slashExcludedNames
                    }
                    .filter { cmd ->
                        q.isEmpty() || cmd.name.lowercase().contains(q) || cmd.title.lowercase().contains(q) || cmd.description.lowercase().contains(q)
                    }
                    .sortedWith(
                        compareByDescending<SlashCommandOption> { maxOf(it.usageCount, localCounts[it.name.lowercase()] ?: 0) }
                            .thenBy { it.name.lowercase() }
                    )
                    .map { cmd ->
                        val count = maxOf(cmd.usageCount, localCounts[cmd.name.lowercase()] ?: 0)
                        CandidateEntry(
                            shortcut = LaunchpadShortcutItem("skill", cmd.name, "/${cmd.name}", cmd.description, "slash_skill", "teal"),
                            svgKey = "slash_skill",
                            tint = LP_TEAL,
                            title = "/${cmd.name}",
                            subtitle = cmd.description.ifBlank { t20("已安装技能", "已安裝技能", "Installed skill", "スキル", "Yüklü Skill", "Kỹ năng đã cài", "설치된 스킬", "Skill instalada", "Установленный навык", "Skill instalada", "Installierter Skill", "Skill installé", "Skill terpasang", "สกิลที่ติดตั้งแล้ว", "Skill installata", "Zainstalowana umiejętność", "مهارة مثبّتة", "Встановлена навичка", "מיומנות מותקנת", "Kemahiran dipasang") },
                            badge = if (count > 0) t20("用过 $count 次", "用過 $count 次", "${count}×", "${count}回", "${count}×", "${count}×", "${count}회", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×", "${count}×") else null
                        )
                    }
            }

            ConfigPickerTab.PROMPT -> LAUNCHPAD_ALL_PROMPT_POOL
                .filter { spec ->
                    q.isEmpty() || spec.titleZh.lowercase().contains(q) || spec.titleZhHant.lowercase().contains(q) ||
                        spec.titleEn.lowercase().contains(q) || spec.titleTr.lowercase().contains(q) ||
                        spec.subTr.lowercase().contains(q) ||
                        spec.titleVi.lowercase().contains(q) || spec.subVi.lowercase().contains(q) ||
                        spec.titleKo.lowercase().contains(q) || spec.subKo.lowercase().contains(q) ||
                        spec.titlePtBR.lowercase().contains(q) || spec.subPtBR.lowercase().contains(q) ||
                        spec.titleRu.lowercase().contains(q) || spec.subRu.lowercase().contains(q) ||
                        spec.titleEs.lowercase().contains(q) || spec.subEs.lowercase().contains(q) ||
                        spec.titleDe.lowercase().contains(q) || spec.subDe.lowercase().contains(q) ||
                        spec.titleFr.lowercase().contains(q) || spec.subFr.lowercase().contains(q) ||
                        spec.titleId.lowercase().contains(q) || spec.subId.lowercase().contains(q) ||
                        spec.titleTh.lowercase().contains(q) || spec.subTh.lowercase().contains(q) ||
                        spec.titleIt.lowercase().contains(q) || spec.subIt.lowercase().contains(q) ||
                        spec.titlePl.lowercase().contains(q) || spec.subPl.lowercase().contains(q) ||
                        spec.titleAr.lowercase().contains(q) || spec.subAr.lowercase().contains(q) ||
                        spec.titleUk.lowercase().contains(q) || spec.subUk.lowercase().contains(q) ||
                        spec.titleHe.lowercase().contains(q) || spec.subHe.lowercase().contains(q) ||
                        spec.titleMs.lowercase().contains(q) || spec.subMs.lowercase().contains(q) ||
                        spec.subZh.lowercase().contains(q) || spec.subZhHant.lowercase().contains(q)
                }
                .map { spec ->
                    val title = t20(spec.titleZh, spec.titleZhHant, spec.titleEn, spec.titleJa, spec.titleTr, spec.titleVi, spec.titleKo, spec.titlePtBR, spec.titleRu, spec.titleEs, spec.titleDe, spec.titleFr, spec.titleId, spec.titleTh, spec.titleIt, spec.titlePl, spec.titleAr, spec.titleUk, spec.titleHe, spec.titleMs)
                    val sub = t20(spec.subZh, spec.subZhHant, spec.subEn, spec.subJa, spec.subTr, spec.subVi, spec.subKo, spec.subPtBR, spec.subRu, spec.subEs, spec.subDe, spec.subFr, spec.subId, spec.subTh, spec.subIt, spec.subPl, spec.subAr, spec.subUk, spec.subHe, spec.subMs)
                    val groupBadge = if (spec.id.startsWith("pure_")) t20("独立对话", "獨立對話", "Chat", "チャット", "Sohbet", "Trò chuyện", "채팅", "Chat", "Чат", "Chat", "Chat", "Chat", "Obrolan", "แชท", "Chat", "Czat", "محادثة", "Чат", "צ'אט", "Sembang") else t20("代码区", "程式碼區", "Code", "コード", "Kod", "Mã nguồn", "코드", "Código", "Код", "Código", "Code", "Code", "Kode", "โค้ด", "Codice", "Kod", "كود", "Код", "קוד", "Kod")
                    CandidateEntry(
                        shortcut = LaunchpadShortcutItem("prompt", spec.id, title, sub, spec.svgKey, spec.tintName),
                        svgKey = spec.svgKey,
                        tint = spec.tint,
                        title = title,
                        subtitle = sub,
                        badge = groupBadge
                    )
                }
        }
    }

    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = colors.background,
        dragHandle = { BottomSheetDefaults.DragHandle(color = colors.border) }
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .fillMaxHeight(0.88f)
                .padding(horizontal = 16.dp)
        ) {
            // Header
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text(
                    text = t20("自定义 2×2 快捷指令", "自訂 2×2 快捷指令", "Customize 2×2 Shortcuts", "2×2 ショートカット設定", "2×2 Kısayolları Özelleştir", "Tùy chỉnh lối tắt 2×2", "2×2 단축키 설정", "Personalizar Atalhos 2×2", "Настроить ярлыки 2×2", "Personalizar accesos 2×2", "2×2-Kurzbefehle anpassen", "Personnaliser les raccourcis 2×2", "Sesuaikan Pintasan 2×2", "ปรับแต่งทางลัด 2×2", "Personalizza scorciatoie 2×2", "Dostosuj skróty 2×2", "تخصيص اختصارات 2×2", "Налаштувати ярлики 2×2", "התאמת קיצורי 2×2", "Sesuaikan Pintasan 2×2"),
                    color = colors.textPrimary,
                    fontSize = 17.sp,
                    fontWeight = FontWeight.SemiBold,
                    modifier = Modifier.weight(1f)
                )
                TextButton(onClick = onDismiss) {
                    Text(t20("完成", "完成", "Done", "完了", "Bitti", "Xong", "완료", "Concluir", "Готово", "Listo", "Fertig", "Terminé", "Selesai", "เสร็จสิ้น", "Fine", "Gotowe", "تم", "Готово", "סיום", "Selesai"), color = colors.accentIndigo, fontWeight = FontWeight.SemiBold)
                }
            }

            Spacer(modifier = Modifier.height(6.dp))

            // Optional swap banner when triggered via long-press at 4/4 capacity
            activePending?.let { pending ->
                val (svgKey, tint, titleSub) = resolveDisplay(pending)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(13.dp))
                        .background(LP_AMBER.copy(alpha = 0.12f))
                        .border(1.dp, LP_AMBER.copy(alpha = 0.35f), RoundedCornerShape(13.dp))
                        .padding(11.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(26.dp)
                            .clip(RoundedCornerShape(7.dp))
                            .background(tint.copy(alpha = 0.16f)),
                        contentAlignment = Alignment.Center
                    ) {
                        LaunchpadSvgIcon(svgKey = svgKey, tint = tint, size = 14.dp)
                    }
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = t20("2×2 已满，点选下方槽位替换为：", "2×2 已滿，點選下方槽位取代為：", "2×2 full — tap a slot below to replace with:", "満枠です。下の枠をタップして置換：", "2×2 dolu — değiştirmek için alttaki bir yuvaya dokunun:", "2×2 đã đầy — chạm một ô bên dưới để thay bằng:", "2×2 가득 참 — 교체할 아래 슬롯을 탭하세요:", "2×2 cheio — toque em um espaço abaixo para substituir por:", "2×2 заполнено — нажмите слот ниже для замены:", "2×2 lleno — toca un espacio abajo para reemplazar con:", "2×2 voll — unten auf einen Platz tippen zum Ersetzen:", "Grille 2×2 pleine — touchez un emplacement à remplacer par :", "2×2 penuh — ketuk slot di bawah untuk mengganti dengan:", "2×2 เต็มแล้ว — แตะช่องด้านล่างเพื่อแทนที่ด้วย:", "Griglia 2×2 piena — tocca uno slot qui sotto da sostituire con:", "Siatka 2×2 pełna — wybierz miejsce poniżej do zastąpienia:", "شبكة 2×2 ممتلئة — اختر خانة أدناه لاستبدالها بـ:", "2×2 заповнено — натисніть слот нижче для заміни:", "2×2 מלא — הקש על משבצת למטה להחלפה ב:", "2×2 penuh — ketik slot di bawah untuk ganti dengan:"),
                            color = colors.textSecondary,
                            fontSize = 11.5.sp
                        )
                        Text(
                            text = bidiSafeLaunchpadTitle(titleSub.first, LocalLayoutDirection.current == LayoutDirection.Rtl),
                            color = colors.textPrimary,
                            fontSize = 13.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    Text(
                        text = t20("取消", "取消", "Cancel", "取消", "İptal", "Hủy", "취소", "Cancelar", "Отмена", "Cancelar", "Abbrechen", "Annuler", "Batal", "ยกเลิก", "Annulla", "Anuluj", "إلغاء", "Скасувати", "ביטול", "Batal"),
                        color = colors.textSecondary,
                        fontSize = 12.5.sp,
                        modifier = Modifier
                            .clickable { activePending = null }
                            .padding(horizontal = 6.dp, vertical = 4.dp)
                    )
                }
                Spacer(modifier = Modifier.height(10.dp))
            }

            // 2x2 Slot Preview Section
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text(
                    text = t20("当前已固定 (${storeState.items.size}/4)", "目前已釘選 (${storeState.items.size}/4)", "Pinned Slots (${storeState.items.size}/4)", "固定済み (${storeState.items.size}/4)", "Sabitli Yuvalar (${storeState.items.size}/4)", "Ô đã ghim (${storeState.items.size}/4)", "고정된 슬롯 (${storeState.items.size}/4)", "Espaços Fixados (${storeState.items.size}/4)", "Закреплено (${storeState.items.size}/4)", "Espacios fijados (${storeState.items.size}/4)", "Angepinnt (${storeState.items.size}/4)", "Épinglés (${storeState.items.size}/4)", "Slot Disematkan (${storeState.items.size}/4)", "ช่องที่ปักหมุด (${storeState.items.size}/4)", "Slot fissati (${storeState.items.size}/4)", "Przypięte (${storeState.items.size}/4)", "الخانات المثبّتة (${storeState.items.size}/4)", "Закріплено (${storeState.items.size}/4)", "משבצות נעוצות (${storeState.items.size}/4)", "Slot Disematkan (${storeState.items.size}/4)"),
                    color = colors.textPrimary,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold,
                    modifier = Modifier.weight(1f)
                )
                if (storeState.customized) {
                    Text(
                        text = t20("恢复智能推荐", "還原智慧推薦", "Smart Default", "おすすめに戻す", "Akıllı Varsayılan", "Mặc định thông minh", "스마트 기본값", "Padrão Inteligente", "Автоподбор", "Predeterminado", "Smart-Standard", "Défaut malin", "Default Cerdas", "ค่าเริ่มต้นอัจฉริยะ", "Predef. smart", "Domyślne smart", "الافتراضي الذكي", "Автопідбір", "ברירת מחדל חכמה", "Lalai Pintar"),
                        color = colors.accentIndigo,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium,
                        modifier = Modifier
                            .clickable {
                                haptic.light()
                                scope.launch { LaunchpadShortcutsStore.resetToSmartDefaults(context) }
                            }
                            .padding(horizontal = 4.dp, vertical = 2.dp)
                    )
                }
            }

            Spacer(modifier = Modifier.height(8.dp))

            val isSwapMode = activePending != null
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                for (row in 0..1) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        for (col in 0..1) {
                            val idx = row * 2 + col
                            if (idx < storeState.items.size) {
                                val item = storeState.items[idx]
                                val (svgKey, tint, titleSub) = resolveDisplay(item)
                                Column(
                                    modifier = Modifier
                                        .weight(1f)
                                        .clip(RoundedCornerShape(12.dp))
                                        .background(colors.surface)
                                        .border(
                                            width = if (isSwapMode) 1.2.dp else 0.7.dp,
                                            color = if (isSwapMode) LP_AMBER.copy(alpha = 0.6f) else colors.border,
                                            shape = RoundedCornerShape(12.dp)
                                        )
                                        .clickable(enabled = isSwapMode) {
                                            val pending = activePending ?: return@clickable
                                            haptic.medium()
                                            scope.launch {
                                                LaunchpadShortcutsStore.replaceAt(context, idx, pending)
                                                activePending = null
                                            }
                                        }
                                        .padding(horizontal = 10.dp, vertical = 9.dp),
                                    verticalArrangement = Arrangement.spacedBy(5.dp)
                                ) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                                    ) {
                                        Box(
                                            modifier = Modifier
                                                .size(20.dp)
                                                .clip(RoundedCornerShape(5.5.dp))
                                                .background(tint.copy(alpha = 0.14f)),
                                            contentAlignment = Alignment.Center
                                        ) {
                                            LaunchpadSvgIcon(svgKey = svgKey, tint = tint, size = 12.dp)
                                        }
                                        Text(
                                            text = bidiSafeLaunchpadTitle(titleSub.first, LocalLayoutDirection.current == LayoutDirection.Rtl),
                                            color = colors.textPrimary,
                                            fontSize = 12.5.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f)
                                        )
                                        if (!isSwapMode) {
                                            Icon(
                                                imageVector = Icons.Default.Close,
                                                contentDescription = null,
                                                tint = colors.textSecondary,
                                                modifier = Modifier
                                                    .size(15.dp)
                                                    .clickable {
                                                        haptic.light()
                                                        scope.launch { LaunchpadShortcutsStore.removeAt(context, idx) }
                                                    }
                                            )
                                        }
                                    }
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                                    ) {
                                        Text(
                                            text = if (isSwapMode) t20("点此替换", "點此取代", "Tap to replace", "タップで置換", "Değiştirmek için dokun", "Chạm để thay", "탭하여 교체", "Toque para substituir", "Нажмите для замены", "Toca para reemplazar", "Zum Ersetzen tippen", "Toucher pour remplacer", "Ketuk untuk ganti", "แตะเพื่อแทนที่", "Tocca per sostituire", "Stuknij, aby zamienić", "انقر للاستبدال", "Натисніть для заміни", "הקש להחלפה", "Ketik untuk ganti") else titleSub.second,
                                            color = if (isSwapMode) LP_AMBER else colors.textSecondary,
                                            fontSize = 10.5.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f)
                                        )
                                        if (!isSwapMode && storeState.items.size > 1) {
                                            if (idx > 0) {
                                                Icon(
                                                    imageVector = Icons.AutoMirrored.Filled.NavigateBefore,
                                                    contentDescription = null,
                                                    tint = colors.textSecondary,
                                                    modifier = Modifier
                                                        .size(16.dp)
                                                        .clip(CircleShape)
                                                        .background(colors.textPrimary.copy(alpha = 0.06f))
                                                        .clickable {
                                                            haptic.light()
                                                            scope.launch { LaunchpadShortcutsStore.move(context, idx, idx - 1) }
                                                        }
                                                )
                                            }
                                            if (idx < storeState.items.size - 1) {
                                                Icon(
                                                    imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                                                    contentDescription = null,
                                                    tint = colors.textSecondary,
                                                    modifier = Modifier
                                                        .size(16.dp)
                                                        .clip(CircleShape)
                                                        .background(colors.textPrimary.copy(alpha = 0.06f))
                                                        .clickable {
                                                            haptic.light()
                                                            scope.launch { LaunchpadShortcutsStore.move(context, idx, idx + 1) }
                                                        }
                                                )
                                            }
                                        }
                                    }
                                }
                            } else {
                                Column(
                                    modifier = Modifier
                                        .weight(1f)
                                        .heightIn(min = 58.dp)
                                        .clip(RoundedCornerShape(12.dp))
                                        .background(colors.surface.copy(alpha = 0.5f))
                                        .border(0.8.dp, colors.border.copy(alpha = 0.7f), RoundedCornerShape(12.dp))
                                        .padding(horizontal = 6.dp, vertical = 6.dp),
                                    horizontalAlignment = Alignment.CenterHorizontally,
                                    verticalArrangement = Arrangement.Center
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.Add,
                                        contentDescription = null,
                                        tint = colors.textSecondary.copy(alpha = 0.7f),
                                        modifier = Modifier.size(14.dp)
                                    )
                                    Text(
                                        text = t20("空位 ${idx + 1} · 自动补位", "空位 ${idx + 1} · 自動補位", "Slot ${idx + 1} · Auto", "枠 ${idx + 1} · 自動", "Yuva ${idx + 1} · Oto", "Ô ${idx + 1} · Tự động", "슬롯 ${idx + 1} · 자동", "Espaço ${idx + 1} · Auto", "Слот ${idx + 1} · Авто", "Espacio ${idx + 1} · Auto", "Platz ${idx + 1} · Auto", "Place ${idx + 1} · Auto", "Slot ${idx + 1} · Auto", "ช่อง ${idx + 1} · อัตโนมัติ", "Slot ${idx + 1} · Auto", "Miejsce ${idx + 1} · Auto", "خانة ${idx + 1} · تلقائي", "Слот ${idx + 1} · Авто", "משבצת ${idx + 1} · אוטומטי", "Slot ${idx + 1} · Auto"),
                                        color = colors.textSecondary,
                                        fontSize = 10.5.sp
                                    )
                                }
                            }
                        }
                    }
                }
            }

            Text(
                text = t20("未填满的空位将自动用场景模板与随机斜杠补齐，配置跨端同步。", "未填滿的空位將自動以場景範本與隨機斜線補齊，設定跨端同步。", "Unfilled slots auto-fill with prompt templates & random slash commands, synced across devices.", "空き枠はテンプレートとランダムなコマンドで自動補完され、全端末に同期されます。", "Boş yuvalar istem şablonları ve rastgele slash komutlarıyla otomatik doldurulur ve cihazlar arasında senkronize edilir.", "Các ô trống sẽ tự động điền mẫu lệnh và lệnh gạch chéo ngẫu nhiên, đồng bộ trên mọi thiết bị.", "빈 슬롯은 프롬프트 템플릿과 랜덤 슬래시 명령으로 자동 채워지며 기기 간 동기화돼요.", "Espaços vazios são preenchidos automaticamente com modelos e comandos slash, sincronizados entre dispositivos.", "Свободные слоты автоматически заполняются шаблонами и slash-командами с синхронизацией между устройствами.", "Los espacios vacíos se completan automáticamente con plantillas y comandos slash, sincronizados entre dispositivos.", "Freie Plätze werden automatisch mit Vorlagen & Slash-Befehlen gefüllt und geräteübergreifend synchronisiert.", "Les emplacements vides sont remplis automatiquement avec des modèles et commandes slash, synchronisés sur tous vos appareils.", "Slot kosong otomatis diisi templat prompt & perintah slash acak, dan disinkronkan antarperangkat.", "ช่องว่างจะเติมอัตโนมัติด้วยเทมเพลตพรอมต์และคำสั่งสแลชแบบสุ่ม พร้อมซิงก์ข้ามอุปกรณ์", "Gli slot liberi si riempiono automaticamente con modelli di prompt e comandi slash, sincronizzati tra i dispositivi.", "Wolne miejsca wypełniają się automatycznie szablonami promptów i poleceniami slash, synchronizowanymi między urządzeniami.", "تُملأ الخانات الفارغة تلقائياً بقوالب المطالبات وأوامر الشرطة المائلة مع مزامنتها عبر الأجهزة.", "Вільні слоти автоматично заповнюються шаблонами промптів і slash-командами із синхронізацією між пристроями.", "משבצות פנויות מתמלאות אוטומטית בתבניות פרומפט ופקודות Slash ומסונכרנות בין מכשירים.", "Slot kosong diisi secara automatik dengan templat prom & perintah slash rawak, disegerakkan merentas peranti."),
                color = colors.textSecondary,
                fontSize = 11.5.sp
            )

            Spacer(modifier = Modifier.height(10.dp))

            // 4-Tab Bar
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(10.dp))
                    .background(colors.surface)
                    .padding(3.dp),
                horizontalArrangement = Arrangement.spacedBy(3.dp)
            ) {
                val tabs = listOf(
                    ConfigPickerTab.WORKFLOW to "Workflow",
                    ConfigPickerTab.SLASH to t20("斜杠", "斜線", "Slash", "スラッシュ", "Slash", "Slash", "슬래시", "Slash", "Slash", "Slash", "Slash", "Slash", "Slash", "สแลช", "Slash", "Slash", "أوامر", "Slash", "Slash", "Slash"),
                    ConfigPickerTab.SKILL to t20("技能", "技能", "Skills", "スキル", "Skill", "Kỹ năng", "스킬", "Skills", "Навыки", "Skills", "Skills", "Skills", "Skill", "สกิล", "Skills", "Skills", "المهارات", "Навички", "מיומנויות", "Kemahiran"),
                    ConfigPickerTab.PROMPT to t20("模板", "範本", "Prompts", "テンプレート", "Şablon", "Mẫu lệnh", "프롬프트", "Modelos", "Промпты", "Prompts", "Prompts", "Prompts", "Prompt", "พรอมต์", "Prompt", "Prompty", "القوالب", "Промпти", "פרומפטים", "Prom")
                )
                tabs.forEach { (tab, label) ->
                    val selected = tab == activeTab
                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .clip(RoundedCornerShape(8.dp))
                            .background(if (selected) colors.accentIndigo.copy(alpha = 0.16f) else Color.Transparent)
                            .clickable { activeTab = tab }
                            .padding(vertical = 7.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        Text(
                            text = label,
                            color = if (selected) colors.accentIndigo else colors.textSecondary,
                            fontSize = 12.5.sp,
                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                            maxLines = 1
                        )
                    }
                }
            }

            Spacer(modifier = Modifier.height(8.dp))

            // Search Box
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(10.dp))
                    .background(colors.surface)
                    .border(0.7.dp, colors.border, RoundedCornerShape(10.dp))
                    .padding(horizontal = 11.dp, vertical = 9.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Search,
                    contentDescription = null,
                    tint = colors.textSecondary,
                    modifier = Modifier.size(16.dp)
                )
                Box(modifier = Modifier.weight(1f)) {
                    if (searchQuery.isEmpty()) {
                        Text(
                            text = t20("搜索指令、技能或模板...", "搜尋指令、技能或範本...", "Search commands, skills or prompts...", "検索...", "Komut, Skill veya şablon ara...", "Tìm lệnh, kỹ năng hoặc mẫu...", "명령, 스킬 또는 프롬프트 검색...", "Buscar comandos, skills ou modelos...", "Поиск команд, навыков и промптов...", "Buscar comandos, skills o prompts...", "Befehle, Skills oder Prompts suchen...", "Rechercher commandes, skills ou prompts...", "Cari perintah, skill, atau prompt...", "ค้นหาคำสั่ง สกิล หรือพรอมต์...", "Cerca comandi, skill o prompt...", "Szukaj poleceń, skillów lub promptów...", "ابحث في الأوامر أو المهارات أو القوالب...", "Пошук команд, навичок або промптів...", "חיפוש פקודות, מיומנויות או פרומפטים...", "Cari perintah, kemahiran atau prom..."),
                            color = colors.textSecondary,
                            fontSize = 13.5.sp
                        )
                    }
                    BasicTextField(
                        value = searchQuery,
                        onValueChange = { searchQuery = it },
                        singleLine = true,
                        textStyle = TextStyle(color = colors.textPrimary, fontSize = 13.5.sp),
                        cursorBrush = SolidColor(colors.accentIndigo),
                        modifier = Modifier.fillMaxWidth()
                    )
                }
                if (searchQuery.isNotEmpty()) {
                    Icon(
                        imageVector = Icons.Default.Close,
                        contentDescription = null,
                        tint = colors.textSecondary,
                        modifier = Modifier
                            .size(15.dp)
                            .clickable { searchQuery = "" }
                    )
                }
            }

            Spacer(modifier = Modifier.height(8.dp))

            // Candidate List
            LazyColumn(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.spacedBy(7.dp),
                contentPadding = PaddingValues(bottom = 24.dp)
            ) {
                items(candidates, key = { it.shortcut.stableId() }) { entry ->
                    val pinned = storeState.items.any { it.stableId() == entry.shortcut.stableId() }
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.surface)
                            .border(
                                width = 0.8.dp,
                                color = if (pinned) colors.accentIndigo.copy(alpha = 0.4f) else colors.border,
                                shape = RoundedCornerShape(12.dp)
                            )
                            .clickable { toggleCandidate(entry.shortcut) }
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Box(
                            modifier = Modifier
                                .size(30.dp)
                                .clip(RoundedCornerShape(8.dp))
                                .background(entry.tint.copy(alpha = 0.14f)),
                            contentAlignment = Alignment.Center
                        ) {
                            LaunchpadSvgIcon(svgKey = entry.svgKey, tint = entry.tint, size = 15.dp)
                        }
                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Text(
                                    text = bidiSafeLaunchpadTitle(entry.title, LocalLayoutDirection.current == LayoutDirection.Rtl),
                                    color = colors.textPrimary,
                                    fontSize = 13.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false)
                                )
                                entry.badge?.let { b ->
                                    Text(
                                        text = b,
                                        color = LP_TEAL,
                                        fontSize = 10.5.sp,
                                        fontWeight = FontWeight.Medium,
                                        modifier = Modifier
                                            .clip(CircleShape)
                                            .background(LP_TEAL.copy(alpha = 0.12f))
                                            .padding(horizontal = 6.dp, vertical = 1.dp)
                                    )
                                }
                            }
                            Text(
                                text = entry.subtitle,
                                color = colors.textSecondary,
                                fontSize = 11.5.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                        Icon(
                            imageVector = if (pinned) Icons.Default.CheckCircle else Icons.Default.AddCircleOutline,
                            contentDescription = null,
                            tint = if (pinned) colors.accentIndigo else colors.textSecondary.copy(alpha = 0.65f),
                            modifier = Modifier.size(20.dp)
                        )
                    }
                }

                if (activeTab == ConfigPickerTab.WORKFLOW) {
                    item(key = "manage_workflow_btn") {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.surface)
                                .clickable {
                                    onDismiss()
                                    onOpenWorkflowManager()
                                }
                                .padding(vertical = 12.dp),
                            horizontalArrangement = Arrangement.Center,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Icon(
                                imageVector = Icons.Default.Tune,
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(15.dp)
                            )
                            Spacer(modifier = Modifier.width(6.dp))
                            Text(
                                text = t20("新建或编辑 Workflow 模板", "新增或編輯 Workflow 範本", "Create or edit Workflow templates", "Workflow テンプレートを管理", "Workflow şablonu oluştur veya düzenle", "Tạo hoặc sửa mẫu Workflow", "Workflow 템플릿 생성 또는 편집", "Criar ou editar modelos de Workflow", "Создать или изменить шаблоны Workflow", "Crear o editar plantillas de Workflow", "Workflow-Vorlagen erstellen oder bearbeiten", "Créer ou modifier des modèles de workflow", "Buat atau edit templat Alur Kerja", "สร้างหรือแก้ไขเทมเพลตเวิร์กโฟลว์", "Crea o modifica modelli Workflow", "Utwórz lub edytuj szablony Workflow", "إنشاء أو تعديل قوالب Workflow", "Створити або редагувати шаблони Workflow", "יצירה או עריכה של תבניות Workflow", "Cipta atau sunting templat Workflow"),
                                color = colors.accentIndigo,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Medium
                            )
                        }
                    }
                }
            }
        }
    }
}
