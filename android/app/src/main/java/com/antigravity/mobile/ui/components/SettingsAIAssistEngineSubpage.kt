package com.antigravity.mobile.ui.components

import android.Manifest
import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.provider.Settings
import android.widget.Toast
import androidx.activity.compose.PredictiveBackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowLeft
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.automirrored.filled.NavigateNext
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.layout.layoutId
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.platform.LocalLifecycleOwner
import androidx.compose.ui.unit.LayoutDirection
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.ExternalPushChannel
import com.antigravity.mobile.data.model.HookEntrySummaryDto
import com.antigravity.mobile.data.model.HooksListResponseDto
import com.antigravity.mobile.data.model.ModelDefaults
import com.antigravity.mobile.data.model.ModelOption
import com.antigravity.mobile.data.model.ModelsResponse
import com.antigravity.mobile.data.service.AlertSoundCategory
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.AppReleaseInfo
import com.antigravity.mobile.data.service.AppUpdateInstaller
import com.antigravity.mobile.data.service.AppUpdateParser
import com.antigravity.mobile.data.service.AppUpdateState
import com.antigravity.mobile.data.service.ConnectionManager
import com.antigravity.mobile.data.service.DemoGateway
import com.antigravity.mobile.data.service.LiveUpdateSupport
import com.antigravity.mobile.data.service.PushChannelsDispatcher
import com.antigravity.mobile.data.service.PushChannelsFetchResult
import com.antigravity.mobile.data.service.DiagnosticHopResult
import com.antigravity.mobile.data.service.E2eeCrypto
import com.antigravity.mobile.data.service.ErrorDiagnostics
import com.antigravity.mobile.data.service.GatewayRouteKind
import com.antigravity.mobile.data.service.LinkHealth
import com.antigravity.mobile.data.service.LinkHealthState
import com.antigravity.mobile.data.service.LinkSnapshot
import com.antigravity.mobile.data.service.NotificationChannelManager
import com.antigravity.mobile.data.service.NotificationSoundOption
import com.antigravity.mobile.data.service.NotificationSoundPlayer
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.UpstreamLaunchCapability
import com.antigravity.mobile.data.service.UpstreamLaunchOutcome
import com.antigravity.mobile.data.service.clearAIAssistLogs
import com.antigravity.mobile.data.service.fetchAIAssistLogs
import com.antigravity.mobile.data.service.fetchDesktopUpdateStatus
import com.antigravity.mobile.data.service.fetchFileTransferLimits
import com.antigravity.mobile.data.service.fetchGatewaySelfUpdateStatus
import com.antigravity.mobile.data.service.fetchLifecycleHooks
import com.antigravity.mobile.data.service.fetchPermissionSettings
import com.antigravity.mobile.data.service.toggleLifecycleHook
import com.antigravity.mobile.data.service.updateFileTransferLimits
import com.antigravity.mobile.data.service.updatePermissionPreset
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.modelProviderAccent
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put


@Composable
internal fun AIAssistEngineSubpageContent(
    status: com.antigravity.mobile.data.service.AIAssistStatusPayload,
    isPaired: Boolean,
    isTranslationTarget: Boolean = false,
    onGoToPrimaryEngine: (() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()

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
    ): String = when (L10n.currentLang) {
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

    val baseProviders = remember(status.providers, isTranslationTarget, L10n.currentLang) {
        com.antigravity.mobile.data.service.AIAssistCache.availableProviders(status, isTranslationTarget = isTranslationTarget)
    }
    val providers = remember(baseProviders, isTranslationTarget, L10n.currentLang) {
        if (isTranslationTarget) {
            listOf(
                com.antigravity.mobile.data.service.AIAssistProviderSpec(
                    id = "inherit",
                    name = t20("跟随智能辅助引擎", "跟隨智慧輔助引擎", "Follow AI Assist Engine", "AI アシストエンジンに追従", "AI Yardım Motorunu İzle", "Theo động cơ Trợ lý AI", "AI 어시스트 엔진 따르기", "Seguir Motor do Assistente de IA", "Как у ИИ-ассистента", "Seguir motor del asistente IA", "KI-Assistent-Engine übernehmen", "Suivre le moteur de l'assistant IA", "Ikuti Mesin Asisten AI", "ใช้ตามเอนจินผู้ช่วย AI", "Segui motore Assistente AI", "Jak silnik Asystenta AI", "متابعة محرك مساعد AI", "Як у ШІ-помічника", "עקוב אחר מנוע עוזר AI", "Ikut Enjin Pembantu AI"),
                    requiresApiKey = false,
                    usesModel = false,
                    usesBaseUrl = false,
                    acceptsApiKey = false
                )
            ) + baseProviders
        } else {
            baseProviders
        }
    }
    val savedMode = if (isTranslationTarget) {
        status.prefs.translateEngineMode.trim().lowercase(java.util.Locale.ROOT).ifEmpty { "inherit" }
    } else {
        status.prefs.engineMode.trim().lowercase(java.util.Locale.ROOT).ifEmpty { "openai" }
    }
    val savedBaseUrl = if (isTranslationTarget) status.prefs.translateCustomBaseUrl else status.prefs.customBaseUrl
    val savedModel = if (isTranslationTarget) status.prefs.translateCustomModel else status.prefs.customModel
    val savedProtocol = if (isTranslationTarget) status.prefs.translationProtocol.trim().lowercase(java.util.Locale.ROOT) else ""

    var draftMode by remember(isTranslationTarget) { mutableStateOf(savedMode) }
    var draftBaseUrl by remember(isTranslationTarget) { mutableStateOf(savedBaseUrl) }
    var draftModel by remember(isTranslationTarget) { mutableStateOf(savedModel) }
    var draftProtocol by remember(isTranslationTarget) { mutableStateOf(savedProtocol) }
    var draftAppId by remember(isTranslationTarget) { mutableStateOf("") }
    var draftApiKey by remember(isTranslationTarget) { mutableStateOf("") }
    var dirty by remember(isTranslationTarget) { mutableStateOf(false) }
    var showKeyPlaintext by remember { mutableStateOf(false) }

    var isBusy by remember { mutableStateOf(false) }
    var feedbackOk by remember { mutableStateOf<Boolean?>(null) }
    var feedbackMsg by remember { mutableStateOf<String?>(null) }
    var feedbackLatencyMs by remember { mutableLongStateOf(0L) }

    var remoteModels by remember { mutableStateOf<List<com.antigravity.mobile.data.service.AIAssistRemoteModelItem>>(emptyList()) }
    var remoteModelsSlotKey by remember { mutableStateOf("") }
    var isFetchingModels by remember { mutableStateOf(false) }
    var remoteModelsError by remember { mutableStateOf<String?>(null) }
    var showRemoteModelsDialog by remember { mutableStateOf(false) }
    var remoteModelSearch by remember { mutableStateOf("") }
    var fetchModelsJob by remember { mutableStateOf<Job?>(null) }

    DisposableEffect(Unit) {
        onDispose {
            fetchModelsJob?.cancel()
            fetchModelsJob = null
        }
    }

    LaunchedEffect(savedMode, savedBaseUrl, savedModel, savedProtocol, isTranslationTarget) {
        if (!dirty) {
            draftMode = savedMode
            draftBaseUrl = savedBaseUrl
            draftModel = savedModel
            draftProtocol = savedProtocol
        }
    }

    val currentProvider = remember(providers, draftMode) {
        providers.firstOrNull { it.id == draftMode }
            ?: providers.firstOrNull { it.id == "openai" }
            ?: providers.firstOrNull()
            ?: com.antigravity.mobile.data.service.AIAssistProviderSpec(id = "openai", name = "OpenAI-Compatible API", requiresApiKey = true)
    }
    val usesBaseUrl = currentProvider.effectiveUsesBaseUrl
    val usesModel = currentProvider.effectiveUsesModel
    val acceptsApiKey = currentProvider.effectiveAcceptsApiKey
    val requiresApiKey = currentProvider.effectiveRequiresApiKey
    val usesKeyPairCredentials = currentProvider.usesKeyPairCredentials
    val hasFormFields = usesBaseUrl || usesModel || acceptsApiKey

    val currentSlotKey = remember(draftMode, draftBaseUrl, providers, status.savedKeySlots) {
        com.antigravity.mobile.data.service.AIAssistCache.originSlotKey(draftMode, draftBaseUrl, providers, status.savedKeySlots)
    }
    val slotSavedMasked = remember(status, draftMode, draftBaseUrl, isTranslationTarget) {
        com.antigravity.mobile.data.service.AIAssistCache.savedMaskedKey(status, draftMode, draftBaseUrl, isTranslationTarget)
    }
    val hasCachedModelsForSlot = remoteModels.isNotEmpty() && remoteModelsSlotKey == currentSlotKey

    fun invalidateRemoteModelsAndFeedback() {
        fetchModelsJob?.cancel()
        fetchModelsJob = null
        isFetchingModels = false
        remoteModelsError = null
        feedbackOk = null
        feedbackMsg = null
        feedbackLatencyMs = 0L
    }

    fun selectProviderDraft(newMode: String) {
        if (newMode == draftMode) return
        haptic.light()
        dirty = true
        draftMode = newMode
        draftAppId = ""
        draftApiKey = ""
        showKeyPlaintext = false
        invalidateRemoteModelsAndFeedback()
        remoteModels = emptyList()
        remoteModelsSlotKey = ""
        if (newMode == "builtin" || newMode == "inherit") {
            draftBaseUrl = ""
            draftModel = ""
            draftProtocol = ""
        } else {
            val spec = providers.firstOrNull { it.id == newMode }
            val saved = com.antigravity.mobile.data.service.AIAssistCache.savedProfile(status, newMode, isTranslationTarget)
            draftBaseUrl = if (spec?.effectiveUsesBaseUrl == true) {
                saved?.baseUrl?.trim()?.ifEmpty { null }
                    ?: if (newMode == "deepl") "" else spec.defaultBaseUrl
            } else {
                ""
            }
            draftModel = if (spec?.effectiveUsesModel == true) {
                saved?.model?.trim()?.ifEmpty { null } ?: spec.defaultModel
            } else {
                ""
            }
            draftProtocol = if (newMode == "openai_mt") {
                saved?.protocol?.trim()?.lowercase(java.util.Locale.ROOT).orEmpty()
            } else {
                ""
            }
        }
    }

    fun buildEnginePatch(isTest: Boolean, overrideApiKey: String? = null): kotlinx.serialization.json.JsonObject {
        val trimmedUrl = draftBaseUrl.trim()
        val isClearingKey = overrideApiKey != null && overrideApiKey.isEmpty()
        var effectiveUrl = trimmedUrl
        if (isTranslationTarget && draftMode == "deepl" && isClearingKey && effectiveUrl.isEmpty()) {
            val activeUrl = if (!status.prefs.translateFollowsPrimary &&
                status.prefs.translateEngineMode.trim().equals("deepl", ignoreCase = true)
            ) {
                status.prefs.translateCustomBaseUrl.trim()
            } else {
                ""
            }
            effectiveUrl = activeUrl.ifEmpty {
                val slot = com.antigravity.mobile.data.service.AIAssistCache.clearKeySlotKey(status, "deepl", "")
                slot.substringAfter("|", "https://api.deepl.com").ifBlank { "https://api.deepl.com" }
            }
        }
        return buildJsonObject {
            if (isTranslationTarget) {
                put("translateEngineMode", if (draftMode == "inherit") "" else draftMode)
                if (usesBaseUrl) put("translateCustomBaseUrl", effectiveUrl)
                if (usesModel) put("translateCustomModel", draftModel.trim())
                if (draftMode == "openai_mt") {
                    put("translationProtocol", draftProtocol.trim().lowercase(java.util.Locale.ROOT).ifEmpty { "auto" })
                }
                if (acceptsApiKey) {
                    if (overrideApiKey != null) {
                        put("translateCustomApiKey", overrideApiKey)
                    } else if (usesKeyPairCredentials) {
                        val ak = draftAppId.trim()
                        val sk = draftApiKey.trim()
                        if (ak.isNotEmpty() && sk.isNotEmpty()) put("translateCustomApiKey", "$ak:$sk")
                    } else {
                        val k = draftApiKey.trim()
                        if (k.isNotEmpty()) put("translateCustomApiKey", k)
                    }
                }
                if (isTest) {
                    put("testConnection", true)
                    put("testTarget", "translate")
                }
            } else {
                put("engineMode", draftMode)
                put("customBaseUrl", trimmedUrl)
                put("customModel", draftModel.trim())
                if (overrideApiKey != null) {
                    put("customApiKey", overrideApiKey)
                } else {
                    val k = draftApiKey.trim()
                    if (k.isNotEmpty()) put("customApiKey", k)
                }
                if (isTest) {
                    put("testConnection", true)
                    put("testTarget", "assist")
                }
            }
        }
    }

    fun submitEnginePatch(
        patch: kotlinx.serialization.json.JsonObject,
        isTest: Boolean,
        isClearingKey: Boolean = false
    ) {
        if (!isPaired || isBusy) return
        if (isTranslationTarget && currentProvider.isTranslationOnly && !isClearingKey) {
            val missingUrl = usesBaseUrl && currentProvider.defaultBaseUrl.isBlank() && draftBaseUrl.trim().isEmpty()
            val missingModel = usesModel && currentProvider.defaultModel.isBlank() && draftModel.trim().isEmpty()
            val ak = draftAppId.trim()
            val sk = draftApiKey.trim()
            val pairPartialOrInvalid = usesKeyPairCredentials && (
                (ak.isNotEmpty() != sk.isNotEmpty()) ||
                    ak.any { it.isWhitespace() || it == ':' || it == '：' } ||
                    sk.any { it.isWhitespace() }
            )
            val hasKeyInput = if (usesKeyPairCredentials) (ak.isNotEmpty() && sk.isNotEmpty() && !pairPartialOrInvalid) else sk.isNotEmpty()
            val missingKey = requiresApiKey && !hasKeyInput &&
                com.antigravity.mobile.data.service.AIAssistCache.savedMaskedKey(
                    status,
                    draftMode,
                    draftBaseUrl,
                    isTranslationTarget,
                    useActiveFallback = false
                ) == null
            if (pairPartialOrInvalid || missingUrl || missingModel || missingKey) {
                feedbackOk = false
                feedbackLatencyMs = 0L
                val providerLabel = com.antigravity.mobile.data.service.AIAssistCache.localizedProviderName(currentProvider)
                feedbackMsg = if (pairPartialOrInvalid || (usesKeyPairCredentials && missingKey && !missingUrl && !missingModel)) {
                    val pairErr = t20(
                        "需要同时填写应用 ID 和应用密钥",
                        "需要同時填寫應用 ID 與應用密鑰",
                        "Both App ID and App Secret are required",
                        "アプリ ID とシークレットの両方が必要です",
                        "Hem Uygulama Kimliği hem de Gizli Anahtar gereklidir",
                        "Cần điền cả ID ứng dụng và Khóa bí mật",
                        "앱 ID와 앱 시크릿이 모두 필요합니다",
                        "ID do App e Segredo são obrigatórios",
                        "Требуются ID приложения и секретный ключ",
                        "Se requieren ID de aplicación y clave secreta",
                        "App-ID und App-Secret sind erforderlich",
                        "ID d'application et clé secrète requis",
                        "ID Aplikasi dan Kunci Rahasia wajib diisi",
                        "ต้องระบุทั้ง App ID และ App Secret",
                        "ID app e segreto app sono obbligatori",
                        "Wymagane są ID aplikacji i klucz tajny",
                        "يلزم إدخال معرّف التطبيق والمفتاح السري معًا",
                        "Потрібні ID застосунку та секретний ключ",
                        "נדרשים מזהה אפליקציה ומפתח סודי יחד",
                        "ID Aplikasi dan Rahsia Aplikasi diperlukan"
                    )
                    "$providerLabel · $pairErr"
                } else {
                    val fieldLabel = when {
                        missingUrl -> "Base URL"
                        missingModel -> "Model ID"
                        else -> "API Key"
                    }
                    "$providerLabel · $fieldLabel · ${"必填".loc}"
                }
                return
            }
        }
        if (isTranslationTarget && status.engineSchemaVersion < 2 && draftMode != "inherit") {
            feedbackOk = false
            feedbackLatencyMs = 0L
            feedbackMsg = t20(
                "当前宿主机网关版本较旧，暂不支持独立配置翻译通道；请先升级宿主机网关，或在「智能辅助」中配置主引擎。",
                "目前宿主機閘道版本較舊，暫不支援獨立設定翻譯通道；請先升級宿主機閘道，或在「智慧輔助」中設定主引擎。",
                "Your host gateway is on an older version and does not support an independent translation engine yet. Upgrade the gateway or configure the primary engine in AI Assist.",
                "ホストのゲートウェイが旧バージョンのため独立した翻訳チャネルに未対応です。ゲートウェイを更新するか、AI アシストでメインエンジンを設定してください。",
                "Ana bilgisayar ağ geçidi eski sürümde; ayrı çeviri motoru için ağ geçidini güncelleyin veya AI Yardım ana motorunu yapılandırın.",
                "Gateway máy chủ phiên bản cũ chưa hỗ trợ kênh dịch độc lập. Hãy cập nhật Gateway hoặc cấu hình động cơ chính ở Trợ lý AI.",
                "호스트 게이트웨이 버전이 낮아 독립 번역 채널을 지원하지 않아요. 게이트웨이를 업데이트하거나 AI 어시스트 기본 엔진을 설정하세요.",
                "O gateway do host está desatualizado para canal de tradução independente. Atualize o gateway ou configure o motor principal.",
                "Шлюз на хосте устарел и не поддерживает отдельный движок перевода. Обновите шлюз или настройте основной движок.",
                "El gateway del host es antiguo y aún no admite un canal de traducción independiente. Actualízalo o configura el motor principal.",
                "Das Host-Gateway ist zu alt für eine eigene Übersetzungs-Engine. Bitte aktualisiere es oder richte die Haupt-Engine ein.",
                "Votre Gateway hôte est trop ancien pour un moteur de traduction dédié. Mettez-le à jour ou configurez le moteur principal.",
                "Gateway host versi lama belum mendukung saluran terjemahan mandiri. Perbarui Gateway atau atur mesin utama di Asisten AI.",
                "เกตเวย์โฮสต์เป็นเวอร์ชันเก่า ยังไม่รองรับช่องทางแปลอิสระ โปรดอัปเดตเกตเวย์หรือตั้งค่าเอนจินหลักในผู้ช่วย AI",
                "Il Gateway host è obsoleto e non supporta ancora un motore di traduzione dedicato. Aggiornalo o configura il motore principale.",
                "Gateway hosta jest starszy i nie obsługuje osobnego silnika tłumaczenia. Zaktualizuj go lub skonfiguruj główny silnik.",
                "بوابة المضيف قديمة ولا تدعم قناة ترجمة مستقلة بعد. يرجى تحديثها أو تهيئة المحرك الرئيسي في مساعد AI.",
                "Шлюз хоста застарів і ще не підтримує окремий рушій перекладу. Оновіть його або налаштуйте основний рушій.",
                "ה-Gateway המארח בגרסה ישנה ואינו תומך עדיין בערוץ תרגום נפרד. עדכנו אותו או הגדירו את המנוע הראשי בעוזר AI.",
                "Gateway hos versi lama belum menyokong saluran terjemahan berasingan. Sila kemas kini atau konfigurasi enjin utama."
            )
            return
        }
        isBusy = true
        feedbackOk = null
        feedbackMsg = null
        feedbackLatencyMs = 0L
        scope.launch {
            val res = ApiClient.defaultInstance?.patchAIAssistPrefs(patch)
            isBusy = false
            if (res != null && res.isSuccess) {
                val updated = res.getOrThrow()
                com.antigravity.mobile.data.service.AIAssistCache.update(updated)
                draftAppId = ""
                draftApiKey = ""
                dirty = false
                draftMode = if (isTranslationTarget) {
                    updated.prefs.translateEngineMode.trim().lowercase(java.util.Locale.ROOT).ifEmpty { "inherit" }
                } else {
                    updated.prefs.engineMode.trim().lowercase(java.util.Locale.ROOT).ifEmpty { "openai" }
                }
                draftBaseUrl = if (isTranslationTarget) updated.prefs.translateCustomBaseUrl else updated.prefs.customBaseUrl
                draftModel = if (isTranslationTarget) updated.prefs.translateCustomModel else updated.prefs.customModel
                draftProtocol = if (isTranslationTarget) updated.prefs.translationProtocol.trim().lowercase(java.util.Locale.ROOT) else ""
                if (isTest && updated.testOk != null) {
                    feedbackOk = updated.testOk
                    feedbackLatencyMs = updated.testLatencyMs
                    feedbackMsg = updated.testMessage.ifBlank {
                        if (updated.testOk) t20("连接测试成功", "連線測試成功", "Connection verified", "接続テストに成功しました", "Bağlantı doğrulandı", "Kiểm tra kết nối thành công", "연결 테스트 성공", "Conexão verificada", "Соединение проверено", "Conexión verificada", "Verbindung erfolgreich", "Connexion vérifiée", "Koneksi terverifikasi", "ทดสอบการเชื่อมต่อสำเร็จ", "Connessione verificata", "Połączenie zweryfikowane", "تم التحقق من الاتصال", "З’єднання перевірено", "החיבור אומת", "Sambungan disahkan")
                        else t20("连接测试失败", "連線測試失敗", "Connection test failed", "接続テストに失敗しました", "Bağlantı testi başarısız", "Kiểm tra kết nối thất bại", "연결 테스트 실패", "Falha no teste de conexão", "Ошибка проверки соединения", "Error en la prueba de conexión", "Verbindungstest fehlgeschlagen", "Échec du test de connexion", "Tes koneksi gagal", "ทดสอบการเชื่อมต่อไม่สำเร็จ", "Test di connessione non riuscito", "Test połączenia nie powiódł się", "فشل اختبار الاتصال", "Помилка перевірки з’єднання", "בדיקת החיבור נכשלה", "Ujian sambungan gagal")
                    }
                } else {
                    feedbackOk = true
                    feedbackLatencyMs = 0L
                    feedbackMsg = t20("配置已保存到本机网关", "設定已儲存至本機閘道", "Saved to local gateway", "ローカルゲートウェイに保存しました", "Yerel ağ geçidine kaydedildi", "Đã lưu vào Gateway cục bộ", "로컬 게이트웨이에 저장됨", "Salvo no gateway local", "Сохранено на локальном шлюзе", "Guardado en el gateway local", "Im lokalen Gateway gespeichert", "Enregistré sur le gateway local", "Disimpan ke gateway lokal", "บันทึกไปยังเกตเวย์ในเครื่องแล้ว", "Salvato sul gateway locale", "Zapisano w lokalnej bramce", "تم الحفظ على البوابة المحلية", "Збережено на локальному шлюзі", "נשמר ב-Gateway המקומי", "Disimpan ke get laluan tempatan")
                }
            } else {
                feedbackOk = false
                feedbackLatencyMs = 0L
                feedbackMsg = res?.exceptionOrNull()?.message
                    ?: t20("保存失败，请检查网关连接", "儲存失敗，請檢查閘道連線", "Save failed. Check gateway connection.", "保存に失敗しました。ゲートウェイ接続を確認してください。", "Kaydetme başarısız. Ağ geçidi bağlantısını kontrol edin.", "Lưu thất bại. Hãy kiểm tra kết nối Gateway.", "저장 실패. 게이트웨이 연결을 확인해 주세요.", "Falha ao salvar. Verifique a conexão com o gateway.", "Ошибка сохранения. Проверьте подключение к шлюзу.", "Error al guardar. Verifica la conexión con el gateway.", "Speichern fehlgeschlagen. Gateway-Verbindung prüfen.", "Échec de l'enregistrement. Vérifiez la connexion au gateway.", "Gagal menyimpan. Periksa koneksi gateway.", "บันทึกไม่สำเร็จ โปรดตรวจสอบการเชื่อมต่อเกตเวย์", "Salvataggio non riuscito. Verifica la connessione al gateway.", "Nie udało się zapisać. Sprawdź połączenie z bramką.", "فشل الحفظ. تحقّق من الاتصال بالبوابة.", "Помилка збереження. Перевірте підключення до шлюзу.", "השמירה נכשלה. בדוק את החיבור ל-Gateway.", "Gagal menyimpan. Semak sambungan get laluan.")
            }
        }
    }

    fun triggerFetchRemoteModels(openPickerOnSuccess: Boolean) {
        if (!isPaired || draftMode == "builtin" || draftMode == "inherit" || !usesModel || !currentProvider.supportsModelFetch) return
        val targetSlot = currentSlotKey
        fetchModelsJob?.cancel()
        isFetchingModels = true
        remoteModelsError = null
        val keyInput = draftApiKey.trim().takeIf { it.isNotEmpty() }
        val modeSnap = draftMode
        val urlSnap = draftBaseUrl.trim()
        fetchModelsJob = scope.launch {
            val res = ApiClient.defaultInstance?.fetchAIAssistRemoteModels(
                engineMode = modeSnap,
                customBaseUrl = urlSnap,
                customApiKey = keyInput
            )
            if (modeSnap != draftMode || targetSlot != com.antigravity.mobile.data.service.AIAssistCache.originSlotKey(draftMode, draftBaseUrl, providers, status.savedKeySlots)) {
                return@launch
            }
            isFetchingModels = false
            if (res != null && res.isSuccess) {
                val data = res.getOrThrow()
                if (data.error.isNotBlank() && data.models.isEmpty()) {
                    remoteModelsError = data.error
                } else {
                    remoteModels = data.models
                    remoteModelsSlotKey = targetSlot
                    if (data.error.isNotBlank()) {
                        remoteModelsError = data.error
                    } else if (data.models.isEmpty()) {
                        remoteModelsError = t20("未获取到可用模型", "未取得可用模型", "No models returned", "利用可能なモデルが見つかりませんでした", "Kullanılabilir model döndürülmedi", "Không có mô hình nào được trả về", "사용 가능한 모델이 없어요", "Nenhum modelo retornado", "Модели не найдены", "No se devolvieron modelos", "Keine Modelle erhalten", "Aucun modèle renvoyé", "Tidak ada model yang dikembalikan", "ไม่พบโมเดลที่ใช้งานได้", "Nessun modello restituito", "Nie zwrócono żadnych modeli", "لم تُرجع أي نماذج", "Моделі не знайдено", "לא הוחזרו מודלים", "Tiada model dikembalikan")
                    } else if (openPickerOnSuccess) {
                        remoteModelSearch = ""
                        showRemoteModelsDialog = true
                    }
                }
            } else {
                remoteModelsError = res?.exceptionOrNull()?.message
                    ?: t20("拉取模型列表失败", "取得模型清單失敗", "Failed to fetch models", "モデル一覧の取得に失敗しました", "Model listesi alınamadı", "Không thể tải danh sách mô hình", "모델 목록을 불러오지 못했어요", "Falha ao buscar modelos", "Не удалось загрузить модели", "Error al obtener modelos", "Modelle konnten nicht geladen werden", "Échec du chargement des modèles", "Gagal memuat daftar model", "ดึงรายการโมเดลไม่สำเร็จ", "Impossibile caricare i modelli", "Nie udało się pobrać modeli", "تعذّر جلب النماذج", "Не вдалося отримати список моделей", "טעינת המודלים נכשלה", "Gagal mendapatkan senarai model")
            }
        }
    }

    val isCustomProviderDraft = draftMode != "builtin" && draftMode != "inherit"

    Column(modifier = Modifier.fillMaxSize()) {
        Column(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = 14.dp)
                .then(if (!isCustomProviderDraft) Modifier.navigationBarsPadding() else Modifier),
            verticalArrangement = Arrangement.spacedBy(18.dp)
        ) {
        // Section 1: Provider protocol selection (draft-only on tap, zero auto-POST)
        SettingsSection(
            title = t20("服务商协议", "服務商協定", "Provider Protocol", "プロバイダー方式", "Sağlayıcı Protokolü", "Giao thức nhà cung cấp", "공급자 프로토콜", "Protocolo do Provedor", "Протокол провайдера", "Protocolo del proveedor", "Anbieter-Protokoll", "Protocole du fournisseur", "Protokol Penyedia", "โปรโตคอลผู้ให้บริการ", "Protocollo provider", "Protokół dostawcy", "بروتوكول المزوّد", "Протокол провайдера", "פרוטוקול ספק", "Protokol Pembekal"),
            footer = t20(
                "切换服务商仅编辑草稿，不会自动覆盖网关配置；确认后点击下方按钮保存生效。",
                "切換服務商僅編輯草稿，不會自動覆蓋閘道設定；確認後點擊下方按鈕儲存生效。",
                "Switching providers only edits your local draft and never auto-saves. Tap Save below to apply.",
                "プロバイダーの切り替えは下書きのみを変更し、自動保存しません。下のボタンで保存してください。",
                "Sağlayıcı değiştirmek yalnızca yerel taslağı düzenler ve otomatik kaydetmez. Uygulamak için aşağıdan Kaydet'e dokunun.",
                "Chuyển nhà cung cấp chỉ sửa bản nháp cục bộ, không tự lưu. Chạm Lưu bên dưới để áp dụng.",
                "공급자 전환은 로컬 초안만 편집하며 자동 저장되지 않아요. 아래 저장 버튼을 눌러 적용해 주세요.",
                "Trocar de provedor edita apenas o rascunho local e não salva automaticamente. Toque em Salvar abaixo para aplicar.",
                "Выбор провайдера меняет только черновик без автосохранения. Нажмите «Сохранить» ниже для применения.",
                "Cambiar de proveedor solo edita tu borrador local y no guarda automáticamente. Toca Guardar abajo para aplicar.",
                "Der Anbieterwechsel ändert nur deinen lokalen Entwurf ohne automatisches Speichern. Unten auf Speichern tippen.",
                "Changer de fournisseur modifie uniquement le brouillon local sans enregistrer. Touchez Enregistrer ci-dessous pour appliquer.",
                "Mengganti penyedia hanya mengubah draf lokal tanpa menyimpan otomatis. Ketuk Simpan di bawah untuk menerapkan.",
                "การเปลี่ยนผู้ให้บริการจะแก้เฉพาะฉบับร่างในเครื่องโดยไม่บันทึกอัตโนมัติ แตะบันทึกด้านล่างเพื่อใช้งาน",
                "Cambiare provider modifica solo la bozza locale senza salvare automaticamente. Tocca Salva sotto per applicare.",
                "Zmiana dostawcy edytuje tylko lokalną wersję roboczą bez autozapisu. Stuknij Zapisz poniżej, aby zastosować.",
                "يعدّل تبديل المزوّد المسودة المحلية فقط دون حفظ تلقائي. اضغط «حفظ» أدناه للتطبيق.",
                "Зміна провайдера редагує лише локальну чернетку без автозбереження. Натисніть «Зберегти» нижче, щоб застосувати.",
                "החלפת ספק עורכת רק את הטיוטה המקומית ללא שמירה אוטומטית. הקש על שמירה למטה להחלה.",
                "Menukar pembekal hanya menyunting draf tempatan dan tidak disimpan automatik. Ketik Simpan di bawah untuk gunakan."
            )
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                val categoryTitles = mapOf(
                    "machine_free" to t20("免费机翻", "免費機翻", "Free Machine Translation", "無料機械翻訳", "Ücretsiz Makine Çevirisi", "Dịch máy miễn phí", "무료 기계 번역", "Tradução Automática Gratuita", "Бесплатный машинный перевод", "Traducción automática gratuita", "Kostenlose maschinelle Übersetzung", "Traduction automatique gratuite", "Terjemahan Mesin Gratis", "แปลภาษาด้วยเครื่องฟรี", "Traduzione automatica gratuita", "Darmowe tłumaczenie maszynowe", "ترجمة آلية مجانية", "Безкоштовний машинний переклад", "תרגום מכונה חינמי", "Terjemahan Mesin Percuma"),
                    "machine_api" to t20("机器翻译 API", "機器翻譯 API", "Machine Translation API", "機械翻訳 API", "Makine Çevirisi API", "API dịch máy", "기계 번역 API", "API de Tradução Automática", "API машинного перевода", "API de traducción automática", "API für maschinelle Übersetzung", "API de traduction automatique", "API Terjemahan Mesin", "API แปลภาษาด้วยเครื่อง", "API di traduzione automatica", "API tłumaczenia maszynowego", "API للترجمة الآلية", "API машинного перекладу", "API לתרגום מכונה", "API Terjemahan Mesin"),
                    "dedicated_mt" to t20("专用翻译模型", "專用翻譯模型", "Dedicated Translation Models", "専用翻訳モデル", "Özel Çeviri Modelleri", "Mô hình dịch chuyên dụng", "전용 번역 모델", "Modelos Dedicados de Tradução", "Специализированные модели перевода", "Modelos dedicados de traducción", "Dedizierte Übersetzungsmodelle", "Modèles de traduction dédiés", "Model Terjemahan Khusus", "โมเดลแปลภาษาเฉพาะทาง", "Modelli di traduzione dedicati", "Dedykowane modele tłumaczenia", "نماذج ترجمة مخصصة", "Спеціалізовані моделі перекладу", "מודלי תרגום ייעודיים", "Model Terjemahan Khusus"),
                    "llm" to t20("通用大模型", "通用大模型", "General LLMs", "汎用 LLM", "Genel Büyük Dil Modelleri", "Mô hình ngôn ngữ lớn", "범용 LLM", "LLMs Gerais", "Универсальные LLM", "LLM generales", "Allgemeine LLMs", "LLM généraux", "LLM Umum", "LLM ทั่วไป", "LLM generici", "Ogólne modele LLM", "نماذج لغوية عامة", "Універсальні LLM", "מודלי שפה כלליים", "LLM Umum")
                )
                val dedicatedMtTag = t20("专用翻译", "專用翻譯", "Dedicated MT", "専用翻訳", "Özel Çeviri", "Dịch chuyên dụng", "전용 번역", "MT dedicado", "Спец. перевод", "MT dedicado", "Dediziertes MT", "MT dédié", "MT khusus", "แปลเฉพาะทาง", "MT dedicato", "Dedykowane MT", "ترجمة مخصصة", "Спец. переклад", "MT ייעודי", "MT khusus")

                @Composable
                fun ProviderRow(spec: com.antigravity.mobile.data.service.AIAssistProviderSpec, showTopDivider: Boolean) {
                    val selected = draftMode == spec.id
                    if (showTopDivider) {
                        HorizontalDivider(
                            color = colors.separator.copy(alpha = 0.35f),
                            thickness = 0.5.dp,
                            modifier = Modifier.padding(start = 16.dp)
                        )
                    }
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable { selectProviderDraft(spec.id) }
                            .padding(horizontal = 16.dp, vertical = 13.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        val baseProviderName = com.antigravity.mobile.data.service.AIAssistCache.localizedProviderName(spec)
                        val providerLabel = if (spec.isTranslationOnly) {
                            val tag = when {
                                spec.effectiveCategory == "dedicated_mt" -> dedicatedMtTag
                                spec.effectiveAcceptsApiKey -> "机器翻译".loc
                                else -> "免费免密钥".loc
                            }
                            "$baseProviderName · $tag"
                        } else {
                            baseProviderName
                        }
                        Text(
                            text = providerLabel,
                            color = colors.textPrimary,
                            fontSize = 14.5.sp,
                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f).padding(end = 8.dp)
                        )
                        if (selected) {
                            Icon(
                                imageVector = Icons.Default.Check,
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(18.dp)
                            )
                        }
                    }
                }

                if (isTranslationTarget) {
                    val inheritSpec = providers.firstOrNull { it.id == "inherit" }
                    var hasRenderedRow = false
                    if (inheritSpec != null) {
                        ProviderRow(inheritSpec, showTopDivider = false)
                        hasRenderedRow = true
                    }
                    val categoryOrder = listOf("machine_free", "machine_api", "dedicated_mt", "llm")
                    val grouped = providers.filter { it.id != "inherit" }.groupBy { it.effectiveCategory }
                    val orderedKeys = categoryOrder.filter { grouped.containsKey(it) } +
                        grouped.keys.filter { it !in categoryOrder }
                    orderedKeys.forEach { catKey ->
                        val itemsInGroup = grouped[catKey].orEmpty()
                        if (itemsInGroup.isNotEmpty()) {
                            if (hasRenderedRow) {
                                HorizontalDivider(
                                    color = colors.separator.copy(alpha = 0.45f),
                                    thickness = 0.5.dp
                                )
                            }
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .background(colors.background.copy(alpha = 0.55f))
                                    .padding(horizontal = 16.dp, vertical = 6.dp)
                            ) {
                                Text(
                                    text = categoryTitles[catKey] ?: catKey,
                                    color = colors.textMuted,
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                            itemsInGroup.forEachIndexed { idx, spec ->
                                ProviderRow(spec, showTopDivider = idx > 0)
                            }
                            hasRenderedRow = true
                        }
                    }
                } else {
                    providers.forEachIndexed { idx, spec ->
                        ProviderRow(spec, showTopDivider = idx > 0)
                    }
                }
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = t20("当前生效模型", "目前生效模型", "Active Model", "有効なモデル", "Etkin Model", "Mô hình đang dùng", "활성 모델", "Modelo Ativo", "Активная модель", "Modelo activo", "Aktives Modell", "Modèle actif", "Model Aktif", "โมเดลที่ใช้งาน", "Modello attivo", "Aktywny model", "النموذج النشط", "Активна модель", "מודל פעיל", "Model Aktif"),
                        color = colors.textSecondary,
                        fontSize = 13.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false).padding(end = 10.dp)
                    )
                    Text(
                        text = if (isTranslationTarget) {
                            com.antigravity.mobile.data.service.AIAssistCache.translateEngineSummaryLabel(status, includeResolved = true)
                        } else {
                            com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)
                        },
                        color = colors.textPrimary,
                        fontSize = 13.sp,
                        lineHeight = 16.sp,
                        fontWeight = FontWeight.Medium,
                        textAlign = TextAlign.End,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.widthIn(max = 220.dp)
                    )
                }
            }
        }

        // Follow-primary notice & quick-jump button when Smart Translation follows an unconfigured primary engine
        if (isTranslationTarget && draftMode == "inherit") {
            val isPrimaryReady = status.available
            val tint = if (isPrimaryReady) colors.accentIndigo else colors.accentOrange
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(10.dp))
                    .background(tint.copy(alpha = if (colors.isDark) 0.14f else 0.10f))
                    .border(0.7.dp, tint.copy(alpha = 0.36f), RoundedCornerShape(10.dp))
                    .padding(horizontal = 12.dp, vertical = 10.dp),
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Info,
                    contentDescription = null,
                    tint = tint,
                    modifier = Modifier.padding(top = 1.dp).size(16.dp)
                )
                Text(
                    text = if (isPrimaryReady) {
                        t20(
                            "当前翻译跟随「智能辅助」主引擎运行，无需重复填写 API Key。",
                            "目前翻譯跟隨「智慧輔助」主引擎運作，無需重複填寫 API Key。",
                            "Translation is following the primary AI Assist engine — no duplicate API key needed.",
                            "翻訳は「AI アシスト」のメインエンジンに追従して動作します。",
                            "Çeviri ana AI Yardım motorunu izliyor; API anahtarını tekrar girmeniz gerekmez.",
                            "Dịch thuật đang theo động cơ chính của Trợ lý AI, không cần nhập lại API Key.",
                            "번역이 AI 어시스트 기본 엔진을 따르므로 API 키를 중복 입력할 필요가 없어요.",
                            "A tradução segue o motor principal do Assistente de IA, sem repetir a chave de API.",
                            "Перевод использует основной движок ИИ-ассистента — повторно вводить API-ключ не нужно.",
                            "La traducción sigue el motor principal del asistente IA sin duplicar la clave API.",
                            "Übersetzung nutzt die Haupt-KI-Engine — kein doppelter API-Key nötig.",
                            "La traduction suit le moteur principal de l'assistant IA sans ressaisir la clé API.",
                            "Terjemahan mengikuti mesin utama Asisten AI tanpa perlu mengisi ulang API Key.",
                            "การแปลกำลังใช้เอนจินหลักของผู้ช่วย AI ไม่ต้องกรอก API Key ซ้ำ",
                            "La traduzione segue il motore principale AI senza reinserire la chiave API.",
                            "Tłumaczenie korzysta z głównego silnika Asystenta AI bez powtarzania klucza API.",
                            "تتبع الترجمة المحرك الرئيسي لمساعد AI دون الحاجة لإعادة إدخال API Key.",
                            "Переклад використовує основний рушій ШІ-помічника без повторного введення API Key.",
                            "התרגום עוקב אחר המנוע הראשי של עוזר AI ללא הזנה כפולה של מפתח API.",
                            "Terjemahan mengikuti enjin utama Pembantu AI tanpa perlu mengisi semula API Key."
                        )
                    } else {
                        t20(
                            "当前翻译跟随「智能辅助」主引擎，但主引擎尚未配置。您可以直接前往配置主引擎，或在上方选择独立翻译服务商。",
                            "目前翻譯跟隨「智慧輔助」主引擎，但主引擎尚未設定。您可以直接前往設定主引擎，或在上方選擇獨立翻譯服務商。",
                            "Translation is set to follow the primary AI Assist engine, which is not configured yet. Configure it below or pick an independent provider above.",
                            "翻訳はメインの AI アシストエンジンに追従設定ですが未構成です。下から設定するか、上で専用プロバイダーを選択してください。",
                            "Çeviri henüz yapılandırılmamış ana AI Yardım motorunu izliyor. Aşağıdan ana motoru yapılandırın veya yukarıdan ayrı sağlayıcı seçin.",
                            "Dịch đang theo động cơ chính Trợ lý AI nhưng chưa cấu hình. Hãy cấu hình bên dưới hoặc chọn nhà cung cấp riêng ở trên.",
                            "번역이 기본 AI 어시스트 엔진을 따르지만 아직 미설정 상태예요. 아래에서 기본 엔진을 설정하거나 위에서 독립 제공업체를 선택하세요.",
                            "A tradução segue o motor principal de IA, que ainda não foi configurado. Configure-o abaixo ou escolha um provedor acima.",
                            "Перевод следует за основным движком ИИ-ассистента, но он ещё не настроен. Настройте его ниже или выберите отдельного провайдера выше.",
                            "La traducción sigue al motor principal de IA, aún sin configurar. Configúralo abajo o elige un proveedor independiente arriba.",
                            "Die Übersetzung folgt der noch nicht eingerichteten Haupt-KI-Engine. Richte sie unten ein oder wähle oben einen eigenen Anbieter.",
                            "La traduction suit le moteur principal IA, non encore configuré. Configurez-le ci-dessous ou choisissez un fournisseur dédié ci-dessus.",
                            "Terjemahan mengikuti mesin utama Asisten AI yang belum dikonfigurasi. Atur di bawah atau pilih penyedia mandiri di atas.",
                            "การแปลตั้งค่าให้ใช้ตามเอนจินหลักผู้ช่วย AI ซึ่งยังไม่ได้ตั้งค่า ตั้งค่าด้านล่างหรือเลือกผู้ให้บริการอิสระด้านบน",
                            "La traduzione segue il motore principale AI non ancora configurato. Configuralo sotto o scegli un provider dedicato sopra.",
                            "Tłumaczenie podąża za nieskonfigurowanym głównym silnikiem AI. Skonfiguruj go poniżej lub wybierz osobnego dostawcę powyżej.",
                            "تتبع الترجمة المحرك الرئيسي لمساعد AI غير المهيأ بعد. هيّئه أدناه أو اختر مزوّدًا مستقلاً أعلاه.",
                            "Переклад слідує за ненастроєним основним рушієм ШІ-помічника. Налаштуйте його нижче або виберіть окремого провайдера вище.",
                            "התרגום עוקב אחר המנוע הראשי של עוזר AI שטרם הוגדר. הגדירו אותו למטה או בחרו ספק נפרד למעלה.",
                            "Terjemahan mengikut enjin utama Pembantu AI yang belum dikonfigurasi. Konfigurasi di bawah atau pilih pembekal berasingan di atas."
                        )
                    },
                    color = colors.textPrimary,
                    fontSize = 12.sp,
                    lineHeight = 17.sp,
                    modifier = Modifier.weight(1f)
                )
            }
            if (!isPrimaryReady && onGoToPrimaryEngine != null) {
                Button(
                    onClick = {
                        haptic.light()
                        onGoToPrimaryEngine()
                    },
                    enabled = isPaired && !isBusy,
                    colors = ButtonDefaults.buttonColors(
                        containerColor = colors.accentIndigo,
                        contentColor = Color.White
                    ),
                    shape = RoundedCornerShape(12.dp),
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(46.dp)
                ) {
                    Text(
                        text = t20(
                            "前往配置智能辅助主引擎 →",
                            "前往設定智慧輔助主引擎 →",
                            "Configure Primary AI Assist Engine →",
                            "メイン AI エンジンを設定 →",
                            "Ana AI Motorunu Yapılandır →",
                            "Cấu hình động cơ chính Trợ lý AI →",
                            "AI 어시스트 기본 엔진 설정 →",
                            "Configurar Motor Principal de IA →",
                            "Настроить основной движок ИИ →",
                            "Configurar motor principal de IA →",
                            "Haupt-KI-Engine einrichten →",
                            "Configurer le moteur principal IA →",
                            "Atur Mesin Utama Asisten AI →",
                            "ไปตั้งค่าเอนจินหลักผู้ช่วย AI →",
                            "Configura motore principale AI →",
                            "Skonfiguruj główny silnik AI →",
                            "تهيئة المحرك الرئيسي لمساعد AI ←",
                            "Налаштувати основний рушій ШІ →",
                            "הגדרת המנוע הראשי של עוזר AI ←",
                            "Konfigurasi Enjin Utama Pembantu AI →"
                        ),
                        fontSize = 14.5.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }

        // Provider notice / DeepL Free-vs-Pro hint banner (built-in quota warning, free MT disclaimer, DeepL hint)
        val providerNoticeText = when {
            draftMode == "builtin" -> currentProvider.notice.trim().ifBlank {
                t20(
                    "说明：Antigravity 内置引擎通过本地 language_server 的 GetModelResponse RPC 调用轻量模型执行翻译/推理，会消耗少量 Antigravity 订阅额度。如果您担心额度或账号风控风险，建议选择 OpenAI 兼容、Gemini 或 Anthropic 等自定义推理/翻译引擎。",
                    "說明：Antigravity 內建引擎透過本機 language_server 的 GetModelResponse RPC 呼叫輕量模型執行翻譯／推論，會消耗少量 Antigravity 訂閱額度。如果您擔心額度或帳號風控風險，建議改選 OpenAI 相容、Gemini 或 Anthropic 等自訂推論／翻譯引擎。",
                    "Note: Antigravity Built-in calls a lightweight model via the local language_server GetModelResponse RPC and consumes a small amount of your Antigravity subscription quota. If you prefer to avoid quota usage or account risk, choose a custom OpenAI-compatible, Gemini, or Anthropic engine instead.",
                    "注意：Antigravity 内蔵エンジンはローカル language_server の GetModelResponse RPC を通じて軽量モデルを呼び出し、Antigravity サブスクリプション枠を少量消費します。枠消費やアカウント制限が気になる場合は、OpenAI 互換・Gemini・Anthropic などのカスタムエンジンをご利用ください。",
                    "Not: Antigravity Yerleşik motoru, çeviri/çıkarım için yerel language_server GetModelResponse RPC üzerinden hafif bir model çağırır ve Antigravity abonelik kotanızdan az miktarda tüketir. Kota veya hesap riskinden kaçınmak isterseniz OpenAI uyumlu, Gemini veya Anthropic gibi özel bir motor seçin.",
                    "Lưu ý: Công cụ Tích hợp Antigravity gọi mô hình nhẹ qua RPC GetModelResponse của language_server cục bộ và tiêu tốn một lượng nhỏ hạn mức gói Antigravity. Nếu muốn tránh tiêu hao hạn mức, hãy chọn công cụ API tùy chỉnh như OpenAI-compatible, Gemini hoặc Anthropic.",
                    "참고: Antigravity 내장 엔진은 로컬 language_server의 GetModelResponse RPC로 경량 모델을 호출하며 Antigravity 구독 할당량을 소량 소비해요. 할당량 소비를 피하려면 OpenAI 호환, Gemini 또는 Anthropic 사용자 지정 엔진을 선택해 주세요.",
                    "Nota: O motor Integrado Antigravity chama um modelo leve via RPC GetModelResponse do language_server local e consome uma pequena parte da sua cota Antigravity. Se preferir evitar consumo de cota, escolha um motor personalizado compatível com OpenAI, Gemini ou Anthropic.",
                    "Примечание: встроенный движок Antigravity вызывает лёгкую модель через локальный RPC GetModelResponse и расходует небольшую часть вашей квоты Antigravity. Чтобы не расходовать квоту, выберите свой OpenAI-совместимый движок, Gemini или Anthropic.",
                    "Nota: el motor integrado de Antigravity llama a un modelo ligero mediante el RPC local GetModelResponse y consume una pequeña parte de tu cuota de Antigravity. Si prefieres no consumir cuota, elige un motor personalizado compatible con OpenAI, Gemini o Anthropic.",
                    "Hinweis: Die integrierte Antigravity-Engine ruft ein leichtes Modell über den lokalen GetModelResponse-RPC auf und verbraucht etwas Antigravity-Kontingent. Wenn du das vermeiden möchtest, wähle stattdessen eine eigene OpenAI-kompatible, Gemini- oder Anthropic-Engine.",
                    "Remarque : le moteur intégré Antigravity appelle un modèle léger via le RPC local GetModelResponse de language_server et consomme une petite part de votre quota Antigravity. Pour éviter d'utiliser votre quota, choisissez plutôt un moteur personnalisé compatible OpenAI, Gemini ou Anthropic.",
                    "Catatan: Mesin Bawaan Antigravity memanggil model ringan melalui RPC GetModelResponse lokal dari language_server dan menggunakan sebagian kecil kuota langganan Antigravity Anda. Jika ingin menghindari pemakaian kuota, pilih mesin kustom yang kompatibel dengan OpenAI, Gemini, atau Anthropic.",
                    "หมายเหตุ: เอ็นจินในตัว Antigravity เรียกโมเดลขนาดเล็กผ่าน RPC GetModelResponse ของ language_server ในเครื่อง และใช้โควตาสมาชิก Antigravity เล็กน้อย หากไม่ต้องการใช้โควตา แนะนำให้เลือกเอ็นจินกำหนดเองแบบ OpenAI-compatible, Gemini หรือ Anthropic แทน",
                    "Nota: Antigravity integrato chiama un modello leggero tramite l'RPC locale GetModelResponse di language_server e consuma una piccola parte della quota del tuo abbonamento Antigravity. Se preferisci evitare consumi di quota, scegli un motore personalizzato compatibile con OpenAI, Gemini o Anthropic.",
                    "Uwaga: wbudowany silnik Antigravity wywołuje lekki model przez lokalne RPC GetModelResponse w language_server i zużywa niewielką część limitu subskrypcji Antigravity. Jeśli wolisz uniknąć zużycia limitu, wybierz własny silnik zgodny z OpenAI, Gemini lub Anthropic.",
                    "ملاحظة: يستدعي محرك Antigravity المدمج نموذجاً خفيفاً عبر GetModelResponse RPC المحلي في language_server ويستهلك قدراً بسيطاً من حصة اشتراك Antigravity. إذا فضّلت تجنّب استهلاك الحصة، اختر محركاً مخصّصاً متوافقاً مع OpenAI أو Gemini أو Anthropic.",
                    "Примітка: вбудований рушій Antigravity викликає легку модель через локальний RPC GetModelResponse у language_server і витрачає невелику частину квоти Antigravity. Якщо хочете уникнути витрати квоти, виберіть власний OpenAI-сумісний рушій, Gemini або Anthropic.",
                    "הערה: מנוע Antigravity המובנה קורא למודל קל דרך GetModelResponse RPC המקומי ב-language_server וצורך חלק קטן ממכסת Antigravity שלך. אם תעדיף להימנע מצריכת מכסה, בחר במנוע מותאם תואם OpenAI,‏ Gemini או Anthropic.",
                    "Nota: Enjin Terbina Dalam Antigravity memanggil model ringan melalui RPC GetModelResponse tempatan pada language_server dan menggunakan sedikit kuota langganan Antigravity anda. Jika anda mahu mengelakkan penggunaan kuota, pilih enjin tersuai serasi OpenAI, Gemini atau Anthropic."
                )
            }
            draftMode != "inherit" -> {
                val serverNotice = currentProvider.notice.trim()
                val deeplHint = if (draftMode == "deepl") {
                    "Base URL 留空时，密钥以 :fx 结尾使用 Free，否则使用 Pro。".loc
                } else {
                    ""
                }
                listOf(serverNotice, deeplHint).filter { it.isNotEmpty() }.joinToString(" ")
            }
            else -> ""
        }
        if (providerNoticeText.isNotEmpty()) {
            val noticeTint = if (draftMode == "youdao") {
                colors.accentIndigo
            } else if (draftMode == "builtin" || currentProvider.notice.isNotBlank()) {
                colors.accentOrange
            } else {
                colors.accentIndigo
            }
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(10.dp))
                    .background(noticeTint.copy(alpha = if (colors.isDark) 0.14f else 0.10f))
                    .border(0.7.dp, noticeTint.copy(alpha = 0.38f), RoundedCornerShape(10.dp))
                    .padding(horizontal = 12.dp, vertical = 10.dp),
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Info,
                    contentDescription = null,
                    tint = noticeTint,
                    modifier = Modifier.padding(top = 1.dp).size(16.dp)
                )
                Text(
                    text = providerNoticeText,
                    color = colors.textPrimary,
                    fontSize = 12.sp,
                    lineHeight = 17.sp,
                    modifier = Modifier.weight(1f)
                )
            }
        }

        // Explicit switch button when draft is builtin or inherit while a different mode is active
        val showSwitchToSimpleMode = if (isTranslationTarget) {
            (draftMode == "inherit" || draftMode == "builtin") && draftMode != savedMode
        } else {
            draftMode == "builtin" && savedMode != "builtin"
        }
        if (showSwitchToSimpleMode) {
            Button(
                onClick = {
                    haptic.light()
                    val patch = if (isTranslationTarget) {
                        buildJsonObject {
                            put("translateEngineMode", if (draftMode == "inherit") "" else draftMode)
                        }
                    } else {
                        buildJsonObject { put("engineMode", "builtin") }
                    }
                    submitEnginePatch(patch, isTest = false)
                },
                enabled = isPaired && !isBusy,
                colors = ButtonDefaults.buttonColors(
                    containerColor = colors.accentIndigo,
                    contentColor = Color.White
                ),
                shape = RoundedCornerShape(12.dp),
                modifier = Modifier
                    .fillMaxWidth()
                    .height(46.dp)
            ) {
                if (isBusy) {
                    CircularProgressIndicator(
                        color = Color.White,
                        strokeWidth = 2.dp,
                        modifier = Modifier.size(16.dp)
                    )
                    Spacer(modifier = Modifier.width(8.dp))
                }
                Text(
                    text = if (isTranslationTarget && draftMode == "inherit") {
                        t20("保存为跟随智能辅助引擎", "儲存為跟隨智慧輔助引擎", "Save & Follow AI Assist Engine", "AI アシストエンジン追従で保存", "AI Yardım Motorunu İzle Olarak Kaydet", "Lưu theo động cơ Trợ lý AI", "AI 어시스트 엔진 따르기로 저장", "Salvar e Seguir Assistente de IA", "Сохранить следование за ИИ-ассистентом", "Guardar y seguir al Asistente IA", "Als KI-Assistent-Folgemodus speichern", "Enregistrer le suivi de l'Assistant IA", "Simpan & Ikuti Mesin Asisten AI", "บันทึกให้ใช้ตามเอนจินผู้ช่วย AI", "Salva e segui Assistente AI", "Zapisz i użyj silnika Asystenta AI", "حفظ كمتابعة لمحرك مساعد AI", "Зберегти як «Як у ШІ-помічника»", "שמירה כמעקב אחר מנוע עוזר AI", "Simpan & Ikut Enjin Pembantu AI")
                    } else {
                        t20("切换为 Antigravity 内置通道", "切換為 Antigravity 內建通道", "Use Antigravity Built-in", "Antigravity 内蔵を使用する", "Antigravity Dahili Kullan", "Dùng Tích hợp Antigravity", "Antigravity 내장 사용", "Usar Integrado Antigravity", "Встроенный Antigravity", "Usar integrado de Antigravity", "Antigravity integriert nutzen", "Utiliser Antigravity intégré", "Gunakan Bawaan Antigravity", "ใช้ Antigravity ในตัว", "Usa Antigravity integrato", "Użyj wbudowanego Antigravity", "استخدام المدمج في Antigravity", "Вбудований Antigravity", "שימוש ב-Antigravity מובנה", "Guna Antigravity Terbina Dalam")
                    },
                    fontSize = 14.5.sp,
                    fontWeight = FontWeight.SemiBold
                )
            }
        }

        // Section 2: Custom / Machine Engine Configuration
        if (draftMode != "builtin" && draftMode != "inherit") {
            if (usesBaseUrl && currentProvider.endpointPresets.isNotEmpty()) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = t20("常用接口预设", "常用端點預設", "Endpoint Presets", "エンドポイントプリセット", "Uç Nokta Ön Ayarları", "Mẫu điểm cuối", "엔드포인트 프리셋", "Predefinições de Endpoint", "Пресеты эндпоинтов", "Preajustes de endpoint", "Endpoint-Vorlagen", "Préréglages d'endpoint", "Preset Endpoint", "พรีเซ็ตปลายทาง", "Preset endpoint", "Presety endpointów", "إعدادات نقاط النهاية الجاهزة", "Пресети ендпойнтів", "תבניות נקודות קצה", "Pratetap Titik Akhir"),
                        color = colors.textSecondary,
                        fontSize = 12.5.sp,
                        fontWeight = FontWeight.Medium,
                        modifier = Modifier.padding(horizontal = 4.dp)
                    )
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .horizontalScroll(rememberScrollState()),
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        currentProvider.endpointPresets.forEach { preset ->
                            val isActivePreset = draftBaseUrl.trim().equals(preset.baseUrl.trim(), ignoreCase = true)
                            Box(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(999.dp))
                                    .background(
                                        if (isActivePreset) colors.accentIndigo.copy(alpha = 0.16f)
                                        else colors.surface
                                    )
                                    .border(
                                        width = if (isActivePreset) 1.dp else 0.5.dp,
                                        color = if (isActivePreset) colors.accentIndigo else colors.border,
                                        shape = RoundedCornerShape(999.dp)
                                    )
                                    .clickable {
                                        haptic.light()
                                        dirty = true
                                        val slotSaved = com.antigravity.mobile.data.service.AIAssistCache.savedSlotProfile(
                                            status,
                                            draftMode,
                                            preset.baseUrl,
                                            isTranslationTarget
                                        )
                                        draftBaseUrl = slotSaved?.baseUrl?.trim()?.ifEmpty { null } ?: preset.baseUrl
                                        val restoredModel = slotSaved?.model?.trim()?.ifEmpty { null }
                                            ?: preset.defaultModel.trim().ifEmpty { null }
                                        if (restoredModel != null) {
                                            draftModel = restoredModel
                                        }
                                        if (draftMode == "openai_mt" && !slotSaved?.protocol.isNullOrBlank()) {
                                            draftProtocol = slotSaved!!.protocol.trim().lowercase(java.util.Locale.ROOT)
                                        }
                                        draftAppId = ""
                                        draftApiKey = ""
                                        invalidateRemoteModelsAndFeedback()
                                    }
                                    .padding(horizontal = 12.dp, vertical = 7.dp)
                            ) {
                                Text(
                                    text = preset.label.ifBlank { preset.id },
                                    color = if (isActivePreset) colors.accentIndigo else colors.textPrimary,
                                    fontSize = 12.5.sp,
                                    fontWeight = if (isActivePreset) FontWeight.SemiBold else FontWeight.Medium
                                )
                            }
                        }
                    }
                }
            }

            if (hasFormFields) {
            SettingsSection(
                title = t20("凭据与接口", "憑證與端點", "Credentials & Endpoint", "認証情報とエンドポイント", "Kimlik Bilgileri ve Uç Nokta", "Thông tin xác thực & Điểm cuối", "자격 증명 및 엔드포인트", "Credenciais e Endpoint", "Учётные данные и эндпоинт", "Credenciales y endpoint", "Zugangsdaten & Endpoint", "Identifiants et endpoint", "Kredensial & Endpoint", "ข้อมูลยืนยันและปลายทาง", "Credenziali ed endpoint", "Dane dostępowe i endpoint", "بيانات الاعتماد ونقطة النهاية", "Облікові дані та ендпойнт", "אישורים ונקודת קצה", "Kelayakan & Titik Akhir"),
                footer = if (acceptsApiKey) t20(
                    "API Key 仅保存在本机网关配置文件（~/.multigravity/ai_assist_prefs.json，权限 0600），按服务商与域名隔离存储且不回传明文；切换服务商或地址后需重新配置对应凭据。",
                    "API Key 僅儲存在本機閘道設定檔（~/.multigravity/ai_assist_prefs.json，權限 0600），依服務商與網域隔離儲存且不回傳明文；切換服務商或位址後需重新設定對應憑證。",
                    "API keys are stored only in your local gateway file (~/.multigravity/ai_assist_prefs.json, chmod 0600), isolated per provider & host, and never echoed in cleartext.",
                    "API キーはローカルゲートウェイの設定ファイル（~/.multigravity/ai_assist_prefs.json、権限 0600）にプロバイダー・ホスト別に分離保存され、平文では返却されません。",
                    "API anahtarları yalnızca yerel ağ geçidi dosyanızda (~/.multigravity/ai_assist_prefs.json, chmod 0600) sağlayıcı ve sunucu bazında izole saklanır; düz metin olarak geri döndürülmez.",
                    "API Key chỉ lưu trong tệp Gateway cục bộ (~/.multigravity/ai_assist_prefs.json, chmod 0600), tách riêng theo nhà cung cấp & máy chủ và không bao giờ trả về dạng văn bản thuần.",
                    "API 키는 로컬 게이트웨이 파일(~/.multigravity/ai_assist_prefs.json, 권한 0600)에만 공급자·호스트별로 분리 저장되며 평문으로 반환되지 않아요.",
                    "As chaves de API são armazenadas apenas no arquivo local do gateway (~/.multigravity/ai_assist_prefs.json, chmod 0600), isoladas por provedor e host, e nunca retornadas em texto simples.",
                    "API-ключи хранятся только локально на шлюзе (~/.multigravity/ai_assist_prefs.json, права 0600), изолированно по провайдеру и хосту, и никогда не возвращаются в открытом виде.",
                    "Las claves API se guardan solo en el archivo local del gateway (~/.multigravity/ai_assist_prefs.json, chmod 0600), aisladas por proveedor y host, sin devolverse en texto plano.",
                    "API-Keys werden nur lokal in deiner Gateway-Datei (~/.multigravity/ai_assist_prefs.json, chmod 0600) pro Anbieter & Host getrennt gespeichert und nie im Klartext zurückgegeben.",
                    "Les clés API sont enregistrées uniquement dans le fichier local du gateway (~/.multigravity/ai_assist_prefs.json, chmod 0600), isolées par fournisseur et hôte, sans jamais être renvoyées en clair.",
                    "API key hanya disimpan di file gateway lokal (~/.multigravity/ai_assist_prefs.json, chmod 0600), terpisah per penyedia & host, dan tidak pernah dikembalikan dalam teks biasa.",
                    "API key จะเก็บไว้เฉพาะในไฟล์เกตเวย์ในเครื่อง (~/.multigravity/ai_assist_prefs.json, chmod 0600) แยกตามผู้ให้บริการและโฮสต์ โดยไม่ส่งคืนเป็นข้อความธรรมดา",
                    "Le API key sono salvate solo nel file locale del gateway (~/.multigravity/ai_assist_prefs.json, chmod 0600), isolate per provider e host, e mai restituite in chiaro.",
                    "Klucze API są zapisywane wyłącznie w lokalnym pliku bramki (~/.multigravity/ai_assist_prefs.json, chmod 0600), osobno dla dostawcy i hosta, i nigdy nie są zwracane jawnym tekstem.",
                    "تُحفَظ مفاتيح API فقط في ملف البوابة المحلية (~/.multigravity/ai_assist_prefs.json بصلاحيات 0600) معزولةً حسب المزوّد والمضيف ولا تُعاد كنص صريح.",
                    "API-ключі зберігаються лише локально на шлюзі (~/.multigravity/ai_assist_prefs.json, права 0600), ізольовано за провайдером і хостом, і ніколи не повертаються у відкритому вигляді.",
                    "מפתחות API נשמרים רק בקובץ ה-Gateway המקומי (~/.multigravity/ai_assist_prefs.json, הרשאות 0600), מבודדים לפי ספק ומארח, ואינם מוחזרים לעולם כטקסט גלוי.",
                    "Kunci API hanya disimpan dalam fail get laluan tempatan (~/.multigravity/ai_assist_prefs.json, chmod 0600), diasingkan mengikut pembekal & hos, dan tidak pernah dipulangkan sebagai teks biasa."
                ) else null
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                        .padding(14.dp),
                    verticalArrangement = Arrangement.spacedBy(14.dp)
                ) {
                    // App ID (AppKey) field for dual-credential providers such as Youdao
                    if (acceptsApiKey && usesKeyPairCredentials) {
                        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                Text(
                                    text = "${t20("应用 ID (AppKey)", "應用 ID (AppKey)", "App ID (AppKey)", "アプリ ID (AppKey)", "Uygulama Kimliği (AppKey)", "ID ứng dụng (AppKey)", "앱 ID (AppKey)", "ID do App (AppKey)", "ID приложения (AppKey)", "ID de aplicación (AppKey)", "App-ID (AppKey)", "ID d'application (AppKey)", "ID Aplikasi (AppKey)", "รหัสแอป (AppKey)", "ID app (AppKey)", "ID aplikacji (AppKey)", "معرّف التطبيق (AppKey)", "ID застосунку (AppKey)", "מזהה אפליקציה (AppKey)", "ID Aplikasi (AppKey)")} · ${"必填".loc}",
                                    color = colors.textPrimary,
                                    fontSize = 13.5.sp,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f).padding(end = 8.dp)
                                )
                                Row(
                                    modifier = Modifier.widthIn(max = 170.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                ) {
                                    if (slotSavedMasked != null) {
                                        Text(
                                            text = t20("已保存 $slotSavedMasked", "已儲存 $slotSavedMasked", "Saved $slotSavedMasked", "保存済み $slotSavedMasked", "Kayıtlı $slotSavedMasked", "Đã lưu $slotSavedMasked", "저장됨 $slotSavedMasked", "Salva $slotSavedMasked", "Сохранён $slotSavedMasked", "Guardada $slotSavedMasked", "Gespeichert $slotSavedMasked", "Enregistrée $slotSavedMasked", "Tersimpan $slotSavedMasked", "บันทึกแล้ว $slotSavedMasked", "Salvata $slotSavedMasked", "Zapisano $slotSavedMasked", "محفوظ $slotSavedMasked", "Збережено $slotSavedMasked", "נשמר $slotSavedMasked", "Disimpan $slotSavedMasked"),
                                            color = colors.accentGreen,
                                            fontSize = 11.5.sp,
                                            fontWeight = FontWeight.Medium,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f, fill = false)
                                        )
                                        Text(
                                            text = t20("清除", "清除", "Clear", "消去", "Temizle", "Xóa", "지우기", "Limpar", "Очистить", "Borrar", "Löschen", "Effacer", "Hapus", "ล้าง", "Cancella", "Wyczyść", "مسح", "Очистити", "ניקוי", "Kosongkan"),
                                            color = colors.accentRed,
                                            fontSize = 11.5.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            maxLines = 1,
                                            softWrap = false,
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(6.dp))
                                                .clickable(enabled = isPaired && !isBusy) {
                                                    haptic.light()
                                                    draftAppId = ""
                                                    draftApiKey = ""
                                                    submitEnginePatch(
                                                        buildEnginePatch(isTest = false, overrideApiKey = ""),
                                                        isTest = false,
                                                        isClearingKey = true
                                                    )
                                                }
                                                .padding(horizontal = 4.dp, vertical = 2.dp)
                                        )
                                    } else {
                                        Text(
                                            text = t20("本域未保存", "此網域未儲存", "Not saved for host", "このホストは未保存", "Bu sunucu için kayıtlı değil", "Chưa lưu cho máy chủ này", "이 호스트에 미저장", "Não salva para este host", "Не сохранён для хоста", "No guardada para este host", "Für Host nicht gespeichert", "Non enregistrée pour cet hôte", "Belum tersimpan di host ini", "ยังไม่บันทึกสำหรับโฮสต์นี้", "Non salvata per l'host", "Nie zapisano dla hosta", "غير محفوظ لهذا المضيف", "Не збережено для хоста", "לא נשמר למארח זה", "Tidak disimpan untuk hos ini"),
                                            color = colors.textMuted,
                                            fontSize = 11.5.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                }
                            }

                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(9.dp))
                                    .background(colors.background)
                                    .border(0.5.dp, colors.border, RoundedCornerShape(9.dp))
                                    .padding(horizontal = 12.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Box(modifier = Modifier.weight(1f)) {
                                    if (draftAppId.isEmpty()) {
                                        val appIdHint = if (slotSavedMasked != null) {
                                            t20(
                                                "已保存在本机网关，留空仅在同域名复用",
                                                "已儲存在本機閘道，留空僅於同網域沿用",
                                                "Saved locally; leave blank for same host",
                                                "保存済み（同一ホストは空欄で再利用）",
                                                "Yerel kayıtlı; aynı sunucu için boş bırakın",
                                                "Đã lưu cục bộ; để trống để dùng lại cùng máy chủ",
                                                "로컬에 저장됨(동일 호스트는 비워 두면 재사용)",
                                                "Salva localmente; deixe vazio para o mesmo host",
                                                "Сохранён локально; оставьте пустым для этого хоста",
                                                "Guardada localmente; déjalo vacío para el mismo host",
                                                "Lokal gespeichert; für denselben Host leer lassen",
                                                "Enregistrée localement ; laisser vide pour le même hôte",
                                                "Tersimpan lokal; biarkan kosong untuk host yang sama",
                                                "บันทึกไว้ในเครื่องแล้ว เว้นว่างไว้เพื่อใช้กับโฮสต์เดิม",
                                                "Salvata in locale; lascia vuoto per lo stesso host",
                                                "Zapisano lokalnie; pozostaw puste dla tego samego hosta",
                                                "محفوظ محلياً؛ اتركه فارغاً لنفس المضيف",
                                                "Збережено локально; залиште порожнім для цього хоста",
                                                "נשמר מקומית; השאר ריק עבור אותו מארח",
                                                "Disimpan secara tempatan; biarkan kosong untuk hos yang sama"
                                            )
                                        } else {
                                            t20("例如 0a1b2c3d4e5f6789", "例如 0a1b2c3d4e5f6789", "e.g. 0a1b2c3d4e5f6789", "例: 0a1b2c3d4e5f6789", "örn. 0a1b2c3d4e5f6789", "VD: 0a1b2c3d4e5f6789", "예: 0a1b2c3d4e5f6789", "ex.: 0a1b2c3d4e5f6789", "напр., 0a1b2c3d4e5f6789", "p. ej., 0a1b2c3d4e5f6789", "z. B. 0a1b2c3d4e5f6789", "ex. 0a1b2c3d4e5f6789", "mis. 0a1b2c3d4e5f6789", "เช่น 0a1b2c3d4e5f6789", "es. 0a1b2c3d4e5f6789", "np. 0a1b2c3d4e5f6789", "مثال: 0a1b2c3d4e5f6789", "напр., 0a1b2c3d4e5f6789", "למשל 0a1b2c3d4e5f6789", "cth. 0a1b2c3d4e5f6789")
                                        }
                                        Text(
                                            text = appIdHint,
                                            color = colors.textMuted,
                                            fontSize = 13.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                    CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                                        BasicTextField(
                                            value = draftAppId,
                                            onValueChange = {
                                                dirty = true
                                                draftAppId = it
                                                feedbackOk = null
                                                feedbackMsg = null
                                            },
                                            singleLine = true,
                                            textStyle = TextStyle(
                                                color = colors.textPrimary,
                                                fontSize = 13.5.sp,
                                                fontFamily = FontFamily.Monospace
                                            ),
                                            cursorBrush = SolidColor(colors.accentIndigo),
                                            modifier = Modifier.fillMaxWidth()
                                        )
                                    }
                                }
                            }
                        }
                    }

                    // API Key / AppSecret field + per-origin status badge
                    if (acceptsApiKey) {
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = when {
                                    usesKeyPairCredentials -> "${t20("应用密钥 (AppSecret)", "應用密鑰 (AppSecret)", "App Secret (AppSecret)", "アプリシークレット (AppSecret)", "Uygulama Gizli Anahtarı (AppSecret)", "Khóa bí mật (AppSecret)", "앱 시크릿 (AppSecret)", "Segredo do App (AppSecret)", "Секретный ключ (AppSecret)", "Clave secreta (AppSecret)", "App-Secret (AppSecret)", "Clé secrète (AppSecret)", "Kunci Rahasia (AppSecret)", "คีย์ลับแอป (AppSecret)", "Segreto app (AppSecret)", "Klucz tajny (AppSecret)", "المفتاح السري (AppSecret)", "Секретний ключ (AppSecret)", "מפתח סודי (AppSecret)", "Rahsia Aplikasi (AppSecret)")} · ${"必填".loc}"
                                    currentProvider.isTranslationOnly -> "API Key · ${if (requiresApiKey) "必填".loc else "选填".loc}"
                                    else -> "API Key"
                                },
                                color = colors.textPrimary,
                                fontSize = 13.5.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f).padding(end = 8.dp)
                            )
                            if (!usesKeyPairCredentials) {
                            Row(
                                modifier = Modifier.widthIn(max = 170.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                if (slotSavedMasked != null) {
                                    Text(
                                        text = t20("已保存 $slotSavedMasked", "已儲存 $slotSavedMasked", "Saved $slotSavedMasked", "保存済み $slotSavedMasked", "Kayıtlı $slotSavedMasked", "Đã lưu $slotSavedMasked", "저장됨 $slotSavedMasked", "Salva $slotSavedMasked", "Сохранён $slotSavedMasked", "Guardada $slotSavedMasked", "Gespeichert $slotSavedMasked", "Enregistrée $slotSavedMasked", "Tersimpan $slotSavedMasked", "บันทึกแล้ว $slotSavedMasked", "Salvata $slotSavedMasked", "Zapisano $slotSavedMasked", "محفوظ $slotSavedMasked", "Збережено $slotSavedMasked", "נשמר $slotSavedMasked", "Disimpan $slotSavedMasked"),
                                        color = colors.accentGreen,
                                        fontSize = 11.5.sp,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f, fill = false)
                                    )
                                    Text(
                                        text = t20("清除", "清除", "Clear", "消去", "Temizle", "Xóa", "지우기", "Limpar", "Очистить", "Borrar", "Löschen", "Effacer", "Hapus", "ล้าง", "Cancella", "Wyczyść", "مسح", "Очистити", "ניקוי", "Kosongkan"),
                                        color = colors.accentRed,
                                        fontSize = 11.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1,
                                        softWrap = false,
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(6.dp))
                                            .clickable(enabled = isPaired && !isBusy) {
                                                haptic.light()
                                                submitEnginePatch(
                                                    buildEnginePatch(isTest = false, overrideApiKey = ""),
                                                    isTest = false,
                                                    isClearingKey = true
                                                )
                                            }
                                            .padding(horizontal = 4.dp, vertical = 2.dp)
                                    )
                                } else {
                                    Text(
                                        text = if (requiresApiKey) {
                                            t20("本域未保存", "此網域未儲存", "Not saved for host", "このホストは未保存", "Bu sunucu için kayıtlı değil", "Chưa lưu cho máy chủ này", "이 호스트에 미저장", "Não salva para este host", "Не сохранён для хоста", "No guardada para este host", "Für Host nicht gespeichert", "Non enregistrée pour cet hôte", "Belum tersimpan di host ini", "ยังไม่บันทึกสำหรับโฮสต์นี้", "Non salvata per l'host", "Nie zapisano dla hosta", "غير محفوظ لهذا المضيف", "Не збережено для хоста", "לא נשמר למארח זה", "Tidak disimpan untuk hos ini")
                                        } else {
                                            "选填".loc
                                        },
                                        color = colors.textMuted,
                                        fontSize = 11.5.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
                            }
                        }

                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(9.dp))
                                .background(colors.background)
                                .border(0.5.dp, colors.border, RoundedCornerShape(9.dp))
                                .padding(horizontal = 12.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Box(modifier = Modifier.weight(1f)) {
                                if (draftApiKey.isEmpty()) {
                                    val keyHint = when {
                                        slotSavedMasked != null -> t20(
                                            "已保存在本机网关，留空仅在同域名复用",
                                            "已儲存在本機閘道，留空僅於同網域沿用",
                                            "Saved locally; leave blank for same host",
                                            "保存済み（同一ホストは空欄で再利用）",
                                            "Yerel kayıtlı; aynı sunucu için boş bırakın",
                                            "Đã lưu cục bộ; để trống để dùng lại cùng máy chủ",
                                            "로컬에 저장됨(동일 호스트는 비워 두면 재사용)",
                                            "Salva localmente; deixe vazio para o mesmo host",
                                            "Сохранён локально; оставьте пустым для этого хоста",
                                            "Guardada localmente; déjalo vacío para el mismo host",
                                            "Lokal gespeichert; für denselben Host leer lassen",
                                            "Enregistrée localement ; laisser vide pour le même hôte",
                                            "Tersimpan lokal; biarkan kosong untuk host yang sama",
                                            "บันทึกไว้ในเครื่องแล้ว เว้นว่างไว้เพื่อใช้กับโฮสต์เดิม",
                                            "Salvata in locale; lascia vuoto per lo stesso host",
                                            "Zapisano lokalnie; pozostaw puste dla tego samego hosta",
                                            "محفوظ محلياً؛ اتركه فارغاً لنفس المضيف",
                                            "Збережено локально; залиште порожнім для цього хоста",
                                            "נשמר מקומית; השאר ריק עבור אותו מארח",
                                            "Disimpan secara tempatan; biarkan kosong untuk hos yang sama"
                                        )
                                        usesKeyPairCredentials -> t20(
                                            "输入应用密钥 (AppSecret)",
                                            "輸入應用密鑰 (AppSecret)",
                                            "Enter App Secret (AppSecret)",
                                            "アプリシークレットを入力 (AppSecret)",
                                            "Uygulama gizli anahtarını girin",
                                            "Nhập khóa bí mật (AppSecret)",
                                            "앱 시크릿 입력 (AppSecret)",
                                            "Digite o segredo do app",
                                            "Введите секретный ключ",
                                            "Ingresa la clave secreta",
                                            "App-Secret eingeben",
                                            "Saisir la clé secrète",
                                            "Masukkan kunci rahasia",
                                            "กรอก App Secret",
                                            "Inserisci il segreto app",
                                            "Wpisz klucz tajny",
                                            "أدخل المفتاح السري",
                                            "Введіть секретний ключ",
                                            "הזינו מפתח סודי",
                                            "Masukkan rahsia aplikasi"
                                        )
                                        !requiresApiKey -> currentProvider.keyPlaceholder.ifBlank {
                                            t20(
                                                "可选（本地服务通常无需 Key）",
                                                "選填（本機服務通常無需 Key）",
                                                "Optional for local endpoints",
                                                "任意（ローカルサービスでは通常不要）",
                                                "Yerel uç noktalar için isteğe bağlı",
                                                "Tùy chọn cho điểm cuối cục bộ",
                                                "로컬 엔드포인트에서는 선택 사항",
                                                "Opcional para endpoints locais",
                                                "Необязательно для локальных серверов",
                                                "Opcional para endpoints locales",
                                                "Optional für lokale Endpoints",
                                                "Optionnel pour les endpoints locaux",
                                                "Opsional untuk endpoint lokal",
                                                "ไม่บังคับสำหรับปลายทางในเครื่อง",
                                                "Opzionale per endpoint locali",
                                                "Opcjonalne dla lokalnych endpointów",
                                                "اختياري لنقاط النهاية المحلية",
                                                "Необов’язково для локальних ендпойнтів",
                                                "אופציונלי לנקודות קצה מקומיות",
                                                "Pilihan untuk titik akhir tempatan"
                                            )
                                        }
                                        else -> "\u2066${currentProvider.keyPlaceholder.ifBlank { "sk-..." }}\u2069"
                                    }
                                    Text(
                                        text = keyHint,
                                        color = colors.textMuted,
                                        fontSize = 13.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                                CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                                    BasicTextField(
                                        value = draftApiKey,
                                        onValueChange = {
                                            dirty = true
                                            draftApiKey = it
                                            feedbackMsg = null
                                            feedbackOk = null
                                        },
                                        singleLine = true,
                                        textStyle = TextStyle(
                                            color = colors.textPrimary,
                                            fontSize = 13.5.sp,
                                            fontFamily = FontFamily.Monospace
                                        ),
                                        cursorBrush = SolidColor(colors.accentIndigo),
                                        visualTransformation = if (showKeyPlaintext) VisualTransformation.None else PasswordVisualTransformation(),
                                        keyboardOptions = KeyboardOptions(
                                            autoCorrectEnabled = false,
                                            keyboardType = KeyboardType.Password
                                        ),
                                        modifier = Modifier.fillMaxWidth()
                                    )
                                }
                            }
                            Spacer(modifier = Modifier.width(8.dp))
                            Text(
                                text = if (showKeyPlaintext) t20("隐藏", "隱藏", "Hide", "隠す", "Gizle", "Ẩn", "숨기기", "Ocultar", "Скрыть", "Ocultar", "Verbergen", "Masquer", "Sembunyikan", "ซ่อน", "Nascondi", "Ukryj", "إخفاء", "Сховати", "הסתרה", "Sembunyi") else t20("显示", "顯示", "Show", "表示", "Göster", "Hiện", "표시", "Mostrar", "Показать", "Mostrar", "Zeigen", "Afficher", "Tampilkan", "แสดง", "Mostra", "Pokaż", "إظهار", "Показати", "הצגה", "Papar"),
                                color = colors.accentBlue,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.Medium,
                                modifier = Modifier
                                    .clip(RoundedCornerShape(6.dp))
                                    .clickable { showKeyPlaintext = !showKeyPlaintext }
                                    .padding(horizontal = 4.dp, vertical = 2.dp)
                            )
                        }
                    }
                    }

                    // Base URL field
                    if (usesBaseUrl) {
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(
                            text = if (currentProvider.isTranslationOnly && currentProvider.defaultBaseUrl.isBlank()) "Base URL · ${"必填".loc}" else "Base URL",
                            color = colors.textPrimary,
                            fontSize = 13.5.sp,
                            fontWeight = FontWeight.Medium
                        )
                        CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(9.dp))
                                    .background(colors.background)
                                    .border(0.5.dp, colors.border, RoundedCornerShape(9.dp))
                                    .padding(horizontal = 12.dp, vertical = 10.dp)
                            ) {
                                if (draftBaseUrl.isEmpty()) {
                                    Text(
                                        text = if (draftMode == "deepl") "Free / Pro" else currentProvider.defaultBaseUrl.ifBlank { "https://..." },
                                        color = colors.textMuted,
                                        fontSize = 13.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                                BasicTextField(
                                    value = draftBaseUrl,
                                    onValueChange = {
                                        dirty = true
                                        draftBaseUrl = it
                                        invalidateRemoteModelsAndFeedback()
                                    },
                                    singleLine = true,
                                    textStyle = TextStyle(
                                        color = colors.textPrimary,
                                        fontSize = 13.5.sp,
                                        fontFamily = FontFamily.Monospace
                                    ),
                                    cursorBrush = SolidColor(colors.accentIndigo),
                                    keyboardOptions = KeyboardOptions(
                                        autoCorrectEnabled = false,
                                        keyboardType = KeyboardType.Uri
                                    ),
                                    modifier = Modifier.fillMaxWidth()
                                )
                            }
                        }
                    }
                    }

                    // Model ID field + Remote /models picker + Recommended pills
                    if (usesModel) {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = if (isTranslationTarget && draftMode == "openai_mt") {
                                    "Model ID · ${"必填".loc}"
                                } else {
                                    t20("轻量模型 ID", "輕量模型 ID", "Lightweight Model ID", "軽量モデル ID", "Hafif Model ID", "ID mô hình nhẹ", "경량 모델 ID", "ID do Modelo Leve", "ID лёгкой модели", "ID de modelo ligero", "Leichtgewichts-Modell-ID", "ID du modèle léger", "ID Model Ringan", "ID โมเดลขนาดเล็ก", "ID modello leggero", "ID lekkiego modelu", "معرّف النموذج الخفيف", "ID легкої моделі", "מזהה מודל קל", "ID Model Ringan")
                                },
                                color = colors.textPrimary,
                                fontSize = 13.5.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                            )
                            if (currentProvider.supportsModelFetch) {
                                Row(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(999.dp))
                                        .background(colors.accentIndigo.copy(alpha = 0.12f))
                                        .clickable(enabled = isPaired && !isFetchingModels) {
                                            haptic.light()
                                            if (hasCachedModelsForSlot) {
                                                remoteModelSearch = ""
                                                showRemoteModelsDialog = true
                                            } else {
                                                triggerFetchRemoteModels(openPickerOnSuccess = true)
                                            }
                                        }
                                        .padding(horizontal = 10.dp, vertical = 5.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                                ) {
                                    if (isFetchingModels) {
                                        CircularProgressIndicator(
                                            color = colors.accentIndigo,
                                            strokeWidth = 1.8.dp,
                                            modifier = Modifier.size(12.dp)
                                        )
                                    }
                                    Text(
                                        text = when {
                                            isFetchingModels -> t20("拉取中...", "取得中...", "Fetching...", "取得中...", "Alınıyor...", "Đang tải...", "불러오는 중...", "Buscando...", "Загрузка...", "Obteniendo...", "Lädt...", "Chargement...", "Memuat...", "กำลังดึง...", "Caricamento...", "Pobieranie...", "جارٍ الجلب...", "Завантаження...", "טוען...", "Mendapatkan...")
                                            hasCachedModelsForSlot -> t20(
                                                "选择模型 (${remoteModels.size})",
                                                "選擇模型 (${remoteModels.size})",
                                                "Pick Model (${remoteModels.size})",
                                                "モデル選択 (${remoteModels.size})",
                                                "Model Seç (${remoteModels.size})",
                                                "Chọn mô hình (${remoteModels.size})",
                                                "모델 선택 (${remoteModels.size})",
                                                "Escolher Modelo (${remoteModels.size})",
                                                "Модели (${remoteModels.size})",
                                                "Elegir modelo (${remoteModels.size})",
                                                "Modell (${remoteModels.size})",
                                                "Modèles (${remoteModels.size})",
                                                "Pilih Model (${remoteModels.size})",
                                                "เลือกโมเดล (${remoteModels.size})",
                                                "Modelli (${remoteModels.size})",
                                                "Modele (${remoteModels.size})",
                                                "اختيار نموذج (${remoteModels.size})",
                                                "Моделі (${remoteModels.size})",
                                                "בחירת מודל (${remoteModels.size})",
                                                "Pilih Model (${remoteModels.size})"
                                            )
                                            else -> t20("拉取可用模型", "取得可用模型", "Fetch Models", "モデル一覧を取得", "Modelleri Getir", "Tải mô hình", "모델 불러오기", "Buscar Modelos", "Загрузить модели", "Obtener modelos", "Modelle laden", "Charger modèles", "Muat Model", "ดึงโมเดล", "Carica modelli", "Pobierz modele", "جلب النماذج", "Отримати моделі", "טעינת מודלים", "Dapatkan Model")
                                        },
                                        color = colors.accentIndigo,
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1,
                                        softWrap = false
                                    )
                                }
                            }
                        }

                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(9.dp))
                                .background(colors.background)
                                .border(0.5.dp, colors.border, RoundedCornerShape(9.dp))
                                .padding(horizontal = 12.dp, vertical = 10.dp)
                        ) {
                            if (draftModel.isEmpty()) {
                                Text(
                                    text = currentProvider.defaultModel.ifBlank { "model-id" },
                                    color = colors.textMuted,
                                    fontSize = 13.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                            BasicTextField(
                                value = draftModel,
                                onValueChange = {
                                    dirty = true
                                    draftModel = it
                                    feedbackMsg = null
                                    feedbackOk = null
                                },
                                singleLine = true,
                                textStyle = TextStyle(
                                    color = colors.textPrimary,
                                    fontSize = 13.5.sp,
                                    fontFamily = FontFamily.Monospace
                                ),
                                cursorBrush = SolidColor(colors.accentIndigo),
                                keyboardOptions = KeyboardOptions(autoCorrectEnabled = false),
                                modifier = Modifier.fillMaxWidth()
                            )
                        }

                        if (!remoteModelsError.isNullOrBlank()) {
                            Text(
                                text = remoteModelsError.orEmpty(),
                                color = colors.accentRed,
                                fontSize = 12.sp,
                                lineHeight = 16.sp
                            )
                        }

                        if (currentProvider.recommendedModels.isNotEmpty()) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .horizontalScroll(rememberScrollState()),
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                currentProvider.recommendedModels.forEach { rec ->
                                    val active = draftModel.trim() == rec
                                    Box(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(8.dp))
                                            .background(
                                                if (active) colors.accentIndigo.copy(alpha = 0.16f)
                                                else colors.background
                                            )
                                            .border(
                                                width = if (active) 1.dp else 0.5.dp,
                                                color = if (active) colors.accentIndigo else colors.border,
                                                shape = RoundedCornerShape(8.dp)
                                            )
                                            .clickable {
                                                haptic.light()
                                                dirty = true
                                                draftModel = rec
                                                feedbackMsg = null
                                                feedbackOk = null
                                            }
                                            .padding(horizontal = 9.dp, vertical = 5.dp)
                                    ) {
                                        Text(
                                            text = rec,
                                            color = if (active) colors.accentIndigo else colors.textSecondary,
                                            fontSize = 11.5.sp,
                                            fontFamily = FontFamily.Monospace
                                        )
                                    }
                                }
                            }
                        }
                    }
                    }

                    // Progressive Translation Protocol field (shown ONLY for openai_mt)
                    if (isTranslationTarget && draftMode == "openai_mt") {
                        val effectiveProto = when (draftProtocol.trim().lowercase(java.util.Locale.ROOT)) {
                            "minimal_prompt" -> "minimal_prompt"
                            "direct_mt" -> "direct_mt"
                            else -> ""
                        }
                        val protoOptions = listOf(
                            "" to t20("自动（按模型智能匹配）", "自動（依模型智慧匹配）", "Auto (match by model)", "自動（モデルに応じて判定）", "Otomatik (modele göre)", "Tự động (theo mô hình)", "자동 (모델별 자동 선택)", "Automático (por modelo)", "Авто (по модели)", "Automático (según modelo)", "Automatisch (je nach Modell)", "Automatique (selon le modèle)", "Otomatis (sesuai model)", "อัตโนมัติ (ตามโมเดล)", "Automatico (per modello)", "Automatycznie (wg modelu)", "تلقائي (حسب النموذج)", "Авто (за моделлю)", "אוטומטי (לפי מודל)", "Automatik (ikut model)"),
                            "minimal_prompt" to t20("极简指令（支持多语种）", "極簡指令（支援多語種）", "Minimal Prompt (multilingual)", "最小限プロンプト（多言語対応）", "Minimal İstem (çok dilli)", "Lệnh tối giản (đa ngôn ngữ)", "최소 프롬프트 (다국어 지원)", "Prompt Mínimo (multilíngue)", "Минимальный промпт (мультиязычный)", "Prompt mínimo (multilingüe)", "Minimal-Prompt (mehrsprachig)", "Prompt minimal (multilingue)", "Prompt Minimal (multibahasa)", "พรอมต์แบบย่อ (รองรับหลายภาษา)", "Prompt minimo (multilingue)", "Minimalny prompt (wielojęzyczny)", "توجيه مختصر (متعدد اللغات)", "Мінімальний промпт (багатомовний)", "הנחיה מינימלית (רב-לשוני)", "Prom Minimum (pelbagai bahasa)"),
                            "direct_mt" to t20("纯裸原文（固定语向代理）", "純裸原文（固定語向代理）", "Direct Bare Text (fixed-direction gateway)", "原文のみ直送り（固定言語ゲートウェイ）", "Doğrudan Ham Metin (sabit yönlü ağ geçidi)", "Văn bản gốc trực tiếp (cổng cố định hướng dịch)", "원문 직접 전송 (고정 언어 게이트웨이)", "Texto Puro Direto (gateway de direção fixa)", "Чистый текст (шлюз с фиксированным направлением)", "Texto puro directo (pasarela de dirección fija)", "Reiner Klartext (Gateway mit fester Sprachrichtung)", "Texte brut direct (passerelle à direction fixe)", "Teks Mentah Langsung (gateway arah tetap)", "ส่งข้อความต้นฉบับตรงๆ (เกตเวย์กำหนดภาษาตายตัว)", "Testo grezzo diretto (gateway a direzione fissa)", "Czysty tekst (bramka stałego kierunku)", "نص خام مباشر (بوابة اتجاه ثابت)", "Чистий текст (шлюз із фіксованим напрямком)", "טקסט גולמי ישיר (שער כיוון קבוע)", "Teks Mentah Terus (get laluan arah tetap)")
                        )
                        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Text(
                                text = t20("翻译协议", "翻譯協定", "Translation Protocol", "翻訳プロトコル", "Çeviri Protokolü", "Giao thức dịch", "번역 프로토콜", "Protocolo de Tradução", "Протокол перевода", "Protocolo de traducción", "Übersetzungsprotokoll", "Protocole de traduction", "Protokol Terjemahan", "โปรโตคอลการแปล", "Protocollo di traduzione", "Protokół tłumaczenia", "بروتوكول الترجمة", "Протокол перекладу", "פרוטוקול תרגום", "Protokol Terjemahan"),
                                color = colors.textPrimary,
                                fontSize = 13.5.sp,
                                fontWeight = FontWeight.Medium
                            )
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(9.dp))
                                    .background(colors.background)
                                    .border(0.5.dp, colors.border, RoundedCornerShape(9.dp))
                            ) {
                                protoOptions.forEachIndexed { idx, (value, label) ->
                                    val isSelectedProto = effectiveProto == value
                                    if (idx > 0) {
                                        HorizontalDivider(
                                            color = colors.separator.copy(alpha = 0.35f),
                                            thickness = 0.5.dp,
                                            modifier = Modifier.padding(start = 12.dp)
                                        )
                                    }
                                    Row(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .clickable(enabled = !isBusy) {
                                                haptic.light()
                                                dirty = true
                                                draftProtocol = value
                                                feedbackMsg = null
                                                feedbackOk = null
                                            }
                                            .padding(horizontal = 12.dp, vertical = 10.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.SpaceBetween
                                    ) {
                                        Text(
                                            text = label,
                                            color = if (isSelectedProto) colors.accentIndigo else colors.textPrimary,
                                            fontSize = 13.sp,
                                            fontWeight = if (isSelectedProto) FontWeight.SemiBold else FontWeight.Normal,
                                            maxLines = 2,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f).padding(end = 8.dp)
                                        )
                                        if (isSelectedProto) {
                                            Icon(
                                                imageVector = Icons.Default.Check,
                                                contentDescription = null,
                                                tint = colors.accentIndigo,
                                                modifier = Modifier.size(16.dp)
                                            )
                                        }
                                    }
                                }
                            }
                            Text(
                                text = t20(
                                    "「自动」对 hy-mt2-* 中英互译使用纯裸原文，其他模型与语种使用极简指令；均在本地保护代码块与占位符。",
                                    "「自動」對 hy-mt2-* 中英互譯使用純裸原文，其他模型與語種使用極簡指令；均會先在本機保護程式碼區塊與佔位符。",
                                    "Auto uses bare text for hy-mt2-* zh/en pairs and a single-line prompt for other models/languages; code and placeholders are always protected locally.",
                                    "「自動」は hy-mt2-* の中英翻訳に原文直送り、その他のモデル・言語に最小限プロンプトを使用します（コード・プレースホルダーは常にローカル保護）。",
                                    "Otomatik, hy-mt2-* zh/en çiftlerinde ham metin, diğer model ve dillerde tek satırlık istem kullanır; kodlar ve yer tutucular daima yerelde korunur.",
                                    "Tự động dùng văn bản gốc cho hy-mt2-* Anh/Trung và lệnh ngắn cho các mô hình/ngôn ngữ khác; mã và trình giữ chỗ luôn được bảo vệ cục bộ.",
                                    "자동은 hy-mt2-* 중·영 번역에 원문 전송을, 다른 모델·언어에는 최소 프롬프트를 사용하며 코드와 자리표시자는 항상 로컬에서 보호됩니다.",
                                    "Automático usa texto puro para hy-mt2-* zh/en e prompt mínimo nos demais modelos e idiomas; código e marcadores são sempre protegidos localmente.",
                                    "«Авто» отправляет чистый текст для hy-mt2-* (zh/en) и короткий промпт для остальных моделей и языков; код и плейсхолдеры всегда защищены локально.",
                                    "Automático usa texto puro para hy-mt2-* zh/en y prompt mínimo para otros modelos e idiomas; el código y los marcadores siempre se protegen localmente.",
                                    "Automatisch nutzt Klartext für hy-mt2-* (zh/en) und einen Minimal-Prompt für andere Modelle/Sprachen; Code und Platzhalter werden stets lokal geschützt.",
                                    "Automatique utilise le texte brut pour hy-mt2-* (zh/en) et un prompt minimal pour les autres modèles et langues ; code et espaces réservés sont toujours protégés localement.",
                                    "Otomatis memakai teks mentah untuk hy-mt2-* zh/en dan prompt minimal untuk model/bahasa lain; kode dan placeholder selalu dilindungi secara lokal.",
                                    "อัตโนมัติจะส่งข้อความตรงสำหรับ hy-mt2-* จีน/อังกฤษ และใช้พรอมต์สั้นสำหรับโมเดล/ภาษาอื่น โดยปกป้องโค้ดและตัวแทนข้อความในเครื่องเสมอ",
                                    "Automatico usa testo grezzo per hy-mt2-* zh/en e prompt minimo per altri modelli e lingue; codice e segnaposto sono sempre protetti localmente.",
                                    "Tryb auto wysyła czysty tekst dla hy-mt2-* (zh/en) i minimalny prompt dla innych modeli i języków; kod i znaczniki są zawsze chronione lokalnie.",
                                    "الوضع التلقائي يرسل نصًا خامًا لـ hy-mt2-* (الصينية/الإنجليزية) وتوجيهًا مختصرًا للبقية، مع حماية الشيفرة والعناصر النائبة محليًا دائمًا.",
                                    "«Авто» надсилає чистий текст для hy-mt2-* (zh/en) і короткий промпт для решти моделей та мов; код і заповнювачі завжди захищені локально.",
                                    "מצב אוטומטי שולח טקסט גולמי ל-hy-mt2-* (סינית/אנגלית) והנחיה מינימלית לשאר המודלים והשפות; קוד וממלאי מקום תמיד מוגנים מקומית.",
                                    "Automatik menggunakan teks mentah untuk hy-mt2-* zh/en dan prom minimum untuk model/bahasa lain; kod dan pemegang tempat sentiasa dilindungi setempat."
                                ),
                                color = colors.textMuted,
                                fontSize = 11.5.sp,
                                lineHeight = 16.sp
                            )
                        }
                    }
                }
            }
            }

            Spacer(modifier = Modifier.height(8.dp))
        } else {
            // Feedback Banner for built-in / inherit draft modes
            if (!feedbackMsg.isNullOrBlank()) {
                val isSuccess = feedbackOk == true
                val accent = if (isSuccess) colors.accentGreen else colors.accentRed
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(accent.copy(alpha = 0.12f))
                        .border(0.5.dp, accent.copy(alpha = 0.35f), RoundedCornerShape(10.dp))
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.Top,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Icon(
                        imageVector = if (isSuccess) Icons.Default.Check else Icons.Default.Close,
                        contentDescription = null,
                        tint = accent,
                        modifier = Modifier
                            .padding(top = 1.dp)
                            .size(16.dp)
                    )
                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text(
                            text = feedbackMsg.orEmpty(),
                            color = colors.textPrimary,
                            fontSize = 13.sp,
                            lineHeight = 18.sp
                        )
                        if (isSuccess && feedbackLatencyMs > 0L) {
                            Text(
                                text = L10n.formatLatencyMs(feedbackLatencyMs),
                                color = colors.textSecondary,
                                fontSize = 11.5.sp
                            )
                        }
                    }
                }
            }
            Spacer(modifier = Modifier.height(16.dp))
        }
        }

        // Pinned bottom CTA footer for custom API providers: always visible above system gesture/navigation bar
        if (isCustomProviderDraft) {
            HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.7f))
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(colors.background)
                    .navigationBarsPadding()
                    .padding(horizontal = 16.dp, vertical = 12.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                if (!feedbackMsg.isNullOrBlank()) {
                    val isSuccess = feedbackOk == true
                    val accent = if (isSuccess) colors.accentGreen else colors.accentRed
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(10.dp))
                            .background(accent.copy(alpha = 0.12f))
                            .border(0.5.dp, accent.copy(alpha = 0.35f), RoundedCornerShape(10.dp))
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.Top,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = if (isSuccess) Icons.Default.Check else Icons.Default.Close,
                            contentDescription = null,
                            tint = accent,
                            modifier = Modifier
                                .padding(top = 1.dp)
                                .size(16.dp)
                        )
                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text(
                                text = feedbackMsg.orEmpty(),
                                color = colors.textPrimary,
                                fontSize = 13.sp,
                                lineHeight = 18.sp
                            )
                            if (isSuccess && feedbackLatencyMs > 0L) {
                                Text(
                                    text = L10n.formatLatencyMs(feedbackLatencyMs),
                                    color = colors.textSecondary,
                                    fontSize = 11.5.sp
                                )
                            }
                        }
                    }
                }

                // Action Buttons: Save Only & Save & Test
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    OutlinedButton(
                        onClick = {
                            haptic.light()
                            submitEnginePatch(buildEnginePatch(isTest = false), isTest = false)
                        },
                        enabled = isPaired && !isBusy,
                        shape = RoundedCornerShape(12.dp),
                        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp),
                        modifier = Modifier
                            .weight(1f)
                            .heightIn(min = 46.dp)
                    ) {
                        Text(
                            text = t20("仅保存", "僅儲存", "Save", "保存のみ", "Kaydet", "Lưu", "저장", "Salvar", "Сохранить", "Guardar", "Speichern", "Enregistrer", "Simpan", "บันทึก", "Salva", "Zapisz", "حفظ", "Зберегти", "שמירה", "Simpan"),
                            color = colors.textPrimary,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            softWrap = false,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    Button(
                        onClick = {
                            haptic.light()
                            submitEnginePatch(buildEnginePatch(isTest = true), isTest = true)
                        },
                        enabled = isPaired && !isBusy,
                        colors = ButtonDefaults.buttonColors(
                            containerColor = colors.accentIndigo,
                            contentColor = Color.White
                        ),
                        shape = RoundedCornerShape(12.dp),
                        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp),
                        modifier = Modifier
                            .weight(1.35f)
                            .heightIn(min = 46.dp)
                    ) {
                        if (isBusy) {
                            CircularProgressIndicator(
                                color = Color.White,
                                strokeWidth = 2.dp,
                                modifier = Modifier.size(16.dp)
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                        }
                        Text(
                            text = t20("保存并测试", "儲存並測試", "Save & Test", "保存してテスト", "Kaydet ve Test Et", "Lưu & Kiểm tra", "저장 및 테스트", "Salvar e Testar", "Сохранить и тест", "Guardar y probar", "Speichern & Testen", "Enregistrer et tester", "Simpan & Tes", "บันทึกและทดสอบ", "Salva e testa", "Zapisz i testuj", "حفظ واختبار", "Зберегти й тест", "שמירה ובדיקה", "Simpan & Uji"),
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
            }
        }
    }

    // Searchable Remote /models Picker Dialog
    if (showRemoteModelsDialog) {
        val query = remoteModelSearch.trim().lowercase(java.util.Locale.ROOT)
        val filtered = remember(remoteModels, query) {
            if (query.isEmpty()) remoteModels
            else remoteModels.filter {
                it.id.lowercase(java.util.Locale.ROOT).contains(query) ||
                    it.name.lowercase(java.util.Locale.ROOT).contains(query)
            }
        }
        AlertDialog(
            onDismissRequest = { showRemoteModelsDialog = false },
            containerColor = colors.surface,
            title = {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = t20("选择可用模型", "選擇可用模型", "Select Model", "モデルを選択", "Model Seç", "Chọn mô hình", "모델 선택", "Selecionar Modelo", "Выберите модель", "Seleccionar modelo", "Modell auswählen", "Choisir un modèle", "Pilih Model", "เลือกโมเดล", "Seleziona modello", "Wybierz model", "اختيار نموذج", "Виберіть модель", "בחירת מודל", "Pilih Model"),
                        color = colors.textPrimary,
                        fontSize = 16.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                    IconButton(
                        onClick = {
                            haptic.light()
                            triggerFetchRemoteModels(openPickerOnSuccess = false)
                        },
                        enabled = !isFetchingModels,
                        modifier = Modifier.size(32.dp)
                    ) {
                        if (isFetchingModels) {
                            CircularProgressIndicator(
                                color = colors.accentIndigo,
                                strokeWidth = 2.dp,
                                modifier = Modifier.size(16.dp)
                            )
                        } else {
                            Icon(
                                imageVector = Icons.Default.Refresh,
                                contentDescription = t20("刷新", "重新整理", "Refresh", "更新", "Yenile", "Làm mới", "새로고침", "Atualizar", "Обновить", "Actualizar", "Aktualisieren", "Actualiser", "Muat ulang", "รีเฟรช", "Aggiorna", "Odśwież", "تحديث", "Оновити", "רענון", "Segar semula"),
                                tint = colors.accentBlue,
                                modifier = Modifier.size(18.dp)
                            )
                        }
                    }
                }
            },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(8.dp))
                            .background(colors.background)
                            .border(0.5.dp, colors.border, RoundedCornerShape(8.dp))
                            .padding(horizontal = 10.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Search,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp)
                        )
                        Box(modifier = Modifier.weight(1f)) {
                            if (remoteModelSearch.isEmpty()) {
                                Text(
                                    text = t20("搜索模型 ID...", "搜尋模型 ID...", "Search model ID...", "モデル ID を検索...", "Model ID ara...", "Tìm ID mô hình...", "모델 ID 검색...", "Buscar ID do modelo...", "Поиск ID модели...", "Buscar ID de modelo...", "Modell-ID suchen...", "Rechercher un ID de modèle...", "Cari ID model...", "ค้นหา ID โมเดล...", "Cerca ID modello...", "Szukaj ID modelu...", "ابحث في معرّف النموذج...", "Пошук ID моделі...", "חיפוש מזהה מודל...", "Cari ID model..."),
                                    color = colors.textMuted,
                                    fontSize = 13.sp
                                )
                            }
                            BasicTextField(
                                value = remoteModelSearch,
                                onValueChange = { remoteModelSearch = it },
                                singleLine = true,
                                textStyle = TextStyle(color = colors.textPrimary, fontSize = 13.sp),
                                cursorBrush = SolidColor(colors.accentIndigo),
                                modifier = Modifier.fillMaxWidth()
                            )
                        }
                    }
                    if (!remoteModelsError.isNullOrBlank()) {
                        Text(
                            text = remoteModelsError.orEmpty(),
                            color = colors.accentRed,
                            fontSize = 12.sp
                        )
                    }
                    if (filtered.isEmpty()) {
                        Text(
                            text = t20("无匹配模型", "無符合的模型", "No matching models", "一致するモデルがありません", "Eşleşen model yok", "Không có mô hình phù hợp", "일치하는 모델이 없어요", "Nenhum modelo encontrado", "Подходящих моделей нет", "Sin modelos coincidentes", "Keine passenden Modelle", "Aucun modèle correspondant", "Tidak ada model cocok", "ไม่พบโมเดลที่ตรงกัน", "Nessun modello corrispondente", "Brak pasujących modeli", "لا توجد نماذج مطابقة", "Немає відповідних моделей", "אין מודלים תואמים", "Tiada model yang sepadan"),
                            color = colors.textSecondary,
                            fontSize = 13.sp,
                            modifier = Modifier.padding(vertical = 16.dp)
                        )
                    } else {
                        LazyColumn(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(max = 300.dp)
                        ) {
                            items(filtered, key = { it.id }) { item ->
                                val isCurrent = draftModel.trim() == item.id
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clickable {
                                            haptic.light()
                                            dirty = true
                                            draftModel = item.id
                                            feedbackMsg = null
                                            feedbackOk = null
                                            showRemoteModelsDialog = false
                                        }
                                        .padding(vertical = 9.dp, horizontal = 4.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.SpaceBetween
                                ) {
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(
                                            text = item.id,
                                            color = if (isCurrent) colors.accentIndigo else colors.textPrimary,
                                            fontSize = 13.sp,
                                            fontFamily = FontFamily.Monospace,
                                            fontWeight = if (isCurrent) FontWeight.SemiBold else FontWeight.Normal,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                        if (item.name.isNotBlank() && item.name != item.id) {
                                            Text(
                                                text = item.name,
                                                color = colors.textSecondary,
                                                fontSize = 11.5.sp,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                        }
                                    }
                                    if (isCurrent) {
                                        Icon(
                                            imageVector = Icons.Default.Check,
                                            contentDescription = null,
                                            tint = colors.accentIndigo,
                                            modifier = Modifier.size(16.dp)
                                        )
                                    }
                                }
                                HorizontalDivider(color = colors.separator.copy(alpha = 0.25f), thickness = 0.5.dp)
                            }
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { showRemoteModelsDialog = false }) {
                    Text(
                        text = t20("关闭", "關閉", "Close", "閉じる", "Kapat", "Đóng", "닫기", "Fechar", "Закрыть", "Cerrar", "Schließen", "Fermer", "Tutup", "ปิด", "Chiudi", "Zamknij", "إغلاق", "Закрити", "סגירה", "Tutup"),
                        color = colors.accentBlue
                    )
                }
            }
        )
    }
}

@Composable
internal fun VoiceDictationEngineSubpageContent(
    status: com.antigravity.mobile.data.service.AIAssistStatusPayload,
    isPaired: Boolean
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()

    fun t20(
        zh: String, zhHant: String, en: String, ja: String, tr: String, vi: String,
        ko: String, ptBR: String, ru: String, es: String, de: String, fr: String,
        id: String, th: String, it: String, pl: String, ar: String, uk: String,
        he: String, ms: String
    ): String = when (L10n.currentLang) {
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

    val savedMode = if (status.prefs.isCustomDictationMode) "openai_stt" else "builtin"
    val savedBaseUrl = status.prefs.dictationBaseUrl
    val savedModel = status.prefs.dictationModel
    val savedLanguage = status.prefs.dictationLanguage
    val savedPrompt = status.prefs.dictationPrompt
    val savedRefineEnabled = status.prefs.dictationRefineEnabled
    val savedRefineMode = if (status.prefs.isCustomDictationRefineMode) "custom" else ""
    val savedRefineBaseUrl = status.prefs.dictationRefineBaseUrl.ifBlank { "https://api.deepseek.com/v1" }
    val savedRefineModel = status.prefs.dictationRefineModel.ifBlank { "deepseek-chat" }

    var draftMode by remember { mutableStateOf(savedMode) }
    var draftBaseUrl by remember { mutableStateOf(savedBaseUrl) }
    var draftModel by remember { mutableStateOf(savedModel) }
    var draftLanguage by remember { mutableStateOf(savedLanguage) }
    var draftPrompt by remember { mutableStateOf(savedPrompt) }
    var draftApiKey by remember { mutableStateOf("") }
    var draftRefineEnabled by remember { mutableStateOf(savedRefineEnabled) }
    var draftRefineMode by remember { mutableStateOf(savedRefineMode) }
    var draftRefineBaseUrl by remember { mutableStateOf(savedRefineBaseUrl) }
    var draftRefineModel by remember { mutableStateOf(savedRefineModel) }
    var draftRefineApiKey by remember { mutableStateOf("") }
    var dirty by remember { mutableStateOf(false) }
    var showKeyPlaintext by remember { mutableStateOf(false) }
    var showRefineKeyPlaintext by remember { mutableStateOf(false) }

    var isBusy by remember { mutableStateOf(false) }
    var feedbackOk by remember { mutableStateOf<Boolean?>(null) }
    var feedbackMsg by remember { mutableStateOf<String?>(null) }
    var feedbackLatencyMs by remember { mutableLongStateOf(0L) }

    LaunchedEffect(
        savedMode, savedBaseUrl, savedModel, savedLanguage, savedPrompt,
        savedRefineEnabled, savedRefineMode, savedRefineBaseUrl, savedRefineModel
    ) {
        if (!dirty) {
            draftMode = savedMode
            draftBaseUrl = savedBaseUrl
            draftModel = savedModel
            draftLanguage = savedLanguage
            draftPrompt = savedPrompt
            draftRefineEnabled = savedRefineEnabled
            draftRefineMode = savedRefineMode
            draftRefineBaseUrl = savedRefineBaseUrl
            draftRefineModel = savedRefineModel
        }
    }

    val isCustomDraft = draftMode == "openai_stt"
    val isCustomRefineDraft = draftRefineMode == "custom"
    val languageDirty = draftLanguage.trim() != savedLanguage.trim()
    val showNativeLangSaveFooter = !isCustomDraft && !draftRefineEnabled && !status.prefs.isCustomDictationMode && languageDirty
    val showPinnedFooter = isCustomDraft || draftRefineEnabled || showNativeLangSaveFooter || !feedbackMsg.isNullOrBlank()
    val slotSavedMasked = remember(draftBaseUrl, status.savedKeySlots, status.dictationHasCustomApiKey, status.dictationMaskedApiKey, status.prefs.dictationBaseUrl) {
        com.antigravity.mobile.data.service.AIAssistCache.savedDictationMaskedKey(status, draftBaseUrl)
    }
    val keyOptional = remember(draftBaseUrl) {
        com.antigravity.mobile.data.service.AIAssistCache.isKeyOptionalSTTEndpoint(draftBaseUrl)
    }
    val refineSlotSavedMasked = remember(draftRefineBaseUrl, status.savedKeySlots, status.dictationRefineHasCustomApiKey, status.dictationRefineMaskedApiKey, status.prefs.dictationRefineBaseUrl) {
        com.antigravity.mobile.data.service.AIAssistCache.savedDictationRefineMaskedKey(status, draftRefineBaseUrl)
    }
    val refineKeyOptional = remember(draftRefineBaseUrl) {
        com.antigravity.mobile.data.service.AIAssistCache.isKeyOptionalSTTEndpoint(draftRefineBaseUrl)
    }

    fun buildPatch(
        isTest: Boolean,
        testTarget: String = "dictation",
        overrideApiKey: String? = null,
        overrideRefineApiKey: String? = null,
        overrideRefineEnabled: Boolean? = null
    ) = buildJsonObject {
        put("dictationEngineMode", if (isCustomDraft) "openai_stt" else "builtin")
        put("dictationLanguage", draftLanguage.trim())
        if (isCustomDraft) {
            put("dictationBaseUrl", draftBaseUrl.trim())
            put("dictationModel", draftModel.trim())
            val keyToSend = overrideApiKey ?: draftApiKey.trim().takeIf { it.isNotEmpty() }
            if (keyToSend != null) {
                put("dictationApiKey", keyToSend)
            }
        }
        put("dictationPrompt", draftPrompt.trim())
        val effectiveRefineEnabled = overrideRefineEnabled ?: draftRefineEnabled
        put("dictationRefineEnabled", effectiveRefineEnabled)
        put("dictationRefineEngineMode", if (isCustomRefineDraft) "custom" else "")
        if (isCustomRefineDraft) {
            put("dictationRefineBaseUrl", draftRefineBaseUrl.trim())
            put("dictationRefineModel", draftRefineModel.trim())
            val refineKeyToSend = overrideRefineApiKey ?: draftRefineApiKey.trim().takeIf { it.isNotEmpty() }
            if (refineKeyToSend != null) {
                put("dictationRefineApiKey", refineKeyToSend)
            }
        }
        if (isTest) {
            put("testConnection", true)
            put("testTarget", testTarget)
        }
    }

    fun submitDictationPatch(patch: kotlinx.serialization.json.JsonObject, isTest: Boolean) {
        if (!isPaired || isBusy) return
        if (isCustomDraft && draftBaseUrl.trim().isEmpty() && patch["dictationEngineMode"]?.toString()?.contains("openai_stt") == true) {
            feedbackOk = false
            feedbackLatencyMs = 0L
            feedbackMsg = "请先填写自定义 STT 的 Base URL".loc
            return
        }
        isBusy = true
        feedbackOk = null
        feedbackMsg = null
        feedbackLatencyMs = 0L
        scope.launch {
            val res = ApiClient.defaultInstance?.patchAIAssistPrefs(patch)
            isBusy = false
            if (res != null && res.isSuccess) {
                val updated = res.getOrThrow()
                com.antigravity.mobile.data.service.AIAssistCache.update(updated)
                draftApiKey = ""
                draftRefineApiKey = ""
                dirty = false
                draftMode = if (updated.prefs.isCustomDictationMode) "openai_stt" else "builtin"
                draftBaseUrl = updated.prefs.dictationBaseUrl
                draftModel = updated.prefs.dictationModel
                draftLanguage = updated.prefs.dictationLanguage
                draftPrompt = updated.prefs.dictationPrompt
                draftRefineEnabled = updated.prefs.dictationRefineEnabled
                draftRefineMode = if (updated.prefs.isCustomDictationRefineMode) "custom" else ""
                draftRefineBaseUrl = updated.prefs.dictationRefineBaseUrl.ifBlank { "https://api.deepseek.com/v1" }
                draftRefineModel = updated.prefs.dictationRefineModel.ifBlank { "deepseek-chat" }
                if (isTest && updated.testOk != null) {
                    feedbackOk = updated.testOk
                    feedbackLatencyMs = updated.testLatencyMs
                    feedbackMsg = updated.testMessage.ifBlank {
                        if (updated.testOk) t20("连接测试成功", "連線測試成功", "Connection verified", "接続テストに成功しました", "Bağlantı doğrulandı", "Kiểm tra kết nối thành công", "연결 테스트 성공", "Conexão verificada", "Соединение проверено", "Conexión verificada", "Verbindung erfolgreich", "Connexion vérifiée", "Koneksi terverifikasi", "ทดสอบการเชื่อมต่อสำเร็จ", "Connessione verificata", "Połączenie zweryfikowane", "تم التحقق من الاتصال", "З’єднання перевірено", "החיבור אומת", "Sambungan disahkan")
                        else t20("连接测试失败", "連線測試失敗", "Connection test failed", "接続テストに失敗しました", "Bağlantı testi başarısız", "Kiểm tra kết nối thất bại", "연결 테스트 실패", "Falha no teste de conexão", "Ошибка проверки соединения", "Error en la prueba de conexión", "Verbindungstest fehlgeschlagen", "Échec du test de connexion", "Tes koneksi gagal", "ทดสอบการเชื่อมต่อไม่สำเร็จ", "Test di connessione non riuscito", "Test połączenia nie powiódł się", "فشل اختبار الاتصال", "Помилка перевірки з’єднання", "בדיקת החיבור נכשלה", "Ujian sambungan gagal")
                    }
                } else {
                    feedbackOk = true
                    feedbackLatencyMs = 0L
                    feedbackMsg = t20("配置已保存到本机网关", "設定已儲存至本機閘道", "Saved to local gateway", "ローカルゲートウェイに保存しました", "Yerel ağ geçidine kaydedildi", "Đã lưu vào Gateway cục bộ", "로컬 게이트웨이에 저장됨", "Salvo no gateway local", "Сохранено на локальном шлюзе", "Guardado en el gateway local", "Im lokalen Gateway gespeichert", "Enregistré sur le gateway local", "Disimpan ke gateway lokal", "บันทึกไปยังเกตเวย์ในเครื่องแล้ว", "Salvato sul gateway locale", "Zapisano w lokalnej bramce", "تم الحفظ على البوابة المحلية", "Збережено на локальному шлюзі", "נשמר ב-Gateway המקומי", "Disimpan ke get laluan tempatan")
                }
            } else {
                feedbackOk = false
                feedbackLatencyMs = 0L
                feedbackMsg = res?.exceptionOrNull()?.message
                    ?: t20("保存失败，请检查网关连接", "儲存失敗，請檢查閘道連線", "Save failed. Check gateway connection.", "保存に失敗しました。ゲートウェイ接続を確認してください。", "Kaydetme başarısız. Ağ geçidi bağlantısını kontrol edin.", "Lưu thất bại. Hãy kiểm tra kết nối Gateway.", "저장 실패. 게이트웨이 연결을 확인해 주세요.", "Falha ao salvar. Verifique a conexão com o gateway.", "Ошибка сохранения. Проверьте подключение к шлюзу.", "Error al guardar. Verifica la conexión con el gateway.", "Speichern fehlgeschlagen. Gateway-Verbindung prüfen.", "Échec de l'enregistrement. Vérifiez la connexion au gateway.", "Gagal menyimpan. Periksa koneksi gateway.", "บันทึกไม่สำเร็จ โปรดตรวจสอบการเชื่อมต่อเกตเวย์", "Salvataggio non riuscito. Verifica la connessione al gateway.", "Nie udało się zapisać. Sprawdź połączenie z bramką.", "فشل الحفظ. تحقّق من الاتصال بالبوابة.", "Помилка збереження. Перевірте підключення до шлюзу.", "השמירה נכשלה. בדוק את החיבור ל-Gateway.", "Gagal menyimpan. Semak sambungan get laluan.")
            }
        }
    }

    Column(modifier = Modifier.fillMaxSize()) {
        Column(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = 14.dp)
                .then(if (!showPinnedFooter) Modifier.navigationBarsPadding() else Modifier),
            verticalArrangement = Arrangement.spacedBy(18.dp)
        ) {
            // Section 1: Channel selection
            SettingsSection(
                title = "识别通道".loc,
                footer = if (isCustomDraft || status.prefs.isCustomDictationMode) t20(
                    "切换服务商仅编辑草稿，不会自动覆盖网关配置；确认后点击下方按钮保存生效。",
                    "切換服務商僅編輯草稿，不會自動覆寫閘道設定；確認後點擊下方按鈕儲存生效。",
                    "Switching providers only edits your local draft and never auto-saves. Tap Save below to apply.",
                    "プロバイダーの切り替えは下書きのみを変更し、自動保存しません。下のボタンで保存してください。",
                    "Sağlayıcı değiştirmek yalnızca yerel taslağı düzenler ve otomatik kaydetmez. Uygulamak için aşağıdan Kaydet'e dokunun.",
                    "Chuyển nhà cung cấp chỉ sửa bản nháp cục bộ, không tự lưu. Chạm Lưu bên dưới để áp dụng.",
                    "공급자를 바꿔도 로컬 초안만 수정되며 자동 저장되지 않아요. 아래 저장 버튼을 눌러 적용하세요.",
                    "Trocar de provedor edita apenas o rascunho local e não salva automaticamente. Toque em Salvar abaixo para aplicar.",
                    "Смена провайдера меняет только локальный черновик. Нажмите «Сохранить» ниже для применения.",
                    "Cambiar de proveedor solo edita tu borrador local y no guarda automáticamente. Toca Guardar abajo para aplicar.",
                    "Ein Anbieterwechsel ändert nur deinen lokalen Entwurf und speichert nicht automatisch. Tippe unten auf Speichern.",
                    "Changer de fournisseur modifie uniquement votre brouillon local. Touchez Enregistrer ci-dessous pour appliquer.",
                    "Mengganti penyedia hanya mengedit draf lokal dan tidak menyimpan otomatis. Ketuk Simpan di bawah untuk menerapkan.",
                    "การสลับผู้ให้บริการจะแก้ไขเฉพาะฉบับร่างในเครื่อง แตะบันทึกด้านล่างเพื่อนำมาใช้งาน",
                    "Cambiare provider modifica solo la bozza locale e non salva automaticamente. Tocca Salva sotto per applicare.",
                    "Zmiana dostawcy edytuje tylko lokalny szkic i nie zapisuje automatycznie. Stuknij Zapisz poniżej, aby zastosować.",
                    "تبديل المزوّد يعدّل المسودة المحلية فقط ولا يحفظ تلقائياً. اضغط حفظ أدناه للتطبيق.",
                    "Зміна провайдера змінює лише локальну чернетку й не зберігається автоматично. Натисніть «Зберегти» нижче.",
                    "החלפת ספק עורכת רק את הטיוטה המקומית ואינה שומרת אוטומטית. הקש שמירה למטה להחלה.",
                    "Menukar pembekal hanya menyunting draf tempatan dan tidak menyimpan secara automatik. Ketik Simpan di bawah untuk menggunakan."
                ) else null
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                ) {
                    val modeOptions = listOf(
                        "builtin" to "Antigravity 原生（默认）".loc,
                        "openai_stt" to "自定义 OpenAI 兼容 STT".loc
                    )
                    modeOptions.forEachIndexed { idx, (modeId, label) ->
                        val isSelected = draftMode == modeId
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable(enabled = !isBusy) {
                                    if (draftMode == modeId) return@clickable
                                    haptic.light()
                                    dirty = true
                                    draftMode = modeId
                                    draftApiKey = ""
                                    feedbackMsg = null
                                    feedbackOk = null
                                    if (modeId == "openai_stt" && draftBaseUrl.isBlank()) {
                                        draftBaseUrl = status.prefs.dictationBaseUrl
                                        draftModel = status.prefs.dictationModel
                                        if (draftLanguage.isBlank()) {
                                            draftLanguage = status.prefs.dictationLanguage
                                        }
                                    }
                                }
                                .padding(horizontal = 16.dp, vertical = 14.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = label,
                                color = colors.textPrimary,
                                fontSize = 14.5.sp,
                                fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Normal,
                                modifier = Modifier.weight(1f)
                            )
                            if (isSelected) {
                                Icon(
                                    imageVector = Icons.Default.Check,
                                    contentDescription = null,
                                    tint = colors.accentIndigo,
                                    modifier = Modifier.size(18.dp)
                                )
                            }
                        }
                        if (idx == 0) {
                            HorizontalDivider(color = colors.separator.copy(alpha = 0.25f), thickness = 0.5.dp)
                        }
                    }

                    HorizontalDivider(color = colors.separator.copy(alpha = 0.25f), thickness = 0.5.dp)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "当前生效通道".loc,
                            color = colors.textSecondary,
                            fontSize = 13.5.sp
                        )
                        Spacer(modifier = Modifier.width(12.dp))
                        Text(
                            text = com.antigravity.mobile.data.service.AIAssistCache.dictationSummaryLabel(status),
                            color = if (status.dictationUsingCustomEngine) colors.accentIndigo else colors.textSecondary,
                            fontSize = 13.5.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.widthIn(max = 180.dp)
                        )
                    }
                }
            }

            // Shared Language Hint (applies to both Antigravity Native and Custom OpenAI-compatible STT)
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                    .padding(horizontal = 14.dp, vertical = 12.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Text(
                    text = "语言提示（可选）".loc,
                    color = colors.textPrimary,
                    fontSize = 13.5.sp,
                    fontWeight = FontWeight.Medium
                )
                CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(9.dp))
                            .background(colors.background)
                            .border(0.5.dp, colors.border, RoundedCornerShape(9.dp))
                            .padding(horizontal = 12.dp, vertical = 10.dp)
                    ) {
                        if (draftLanguage.isEmpty()) {
                            Text(
                                text = "留空自动检测，如 zh / en / ja".loc,
                                color = colors.textMuted,
                                fontSize = 13.sp
                            )
                        }
                        BasicTextField(
                            value = draftLanguage,
                            onValueChange = {
                                dirty = true
                                draftLanguage = it
                                feedbackMsg = null
                                feedbackOk = null
                            },
                            singleLine = true,
                            textStyle = TextStyle(
                                color = colors.textPrimary,
                                fontSize = 13.5.sp,
                                fontFamily = FontFamily.Monospace
                            ),
                            cursorBrush = SolidColor(colors.accentIndigo),
                            keyboardOptions = KeyboardOptions(autoCorrectEnabled = false),
                            modifier = Modifier.fillMaxWidth()
                        )
                    }
                }
            }

            if (!isCustomDraft) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.accentIndigo.copy(alpha = 0.08f))
                        .border(0.5.dp, colors.accentIndigo.copy(alpha = 0.22f), RoundedCornerShape(12.dp))
                        .padding(horizontal = 14.dp, vertical = 12.dp)
                ) {
                    Text(
                        text = "说明：Antigravity 原生语音听写通过本地上游语音通道实时转写，无需额外配置。若希望离线本地识别（如 SenseVoice / Whisper.cpp）或使用自有 STT 服务，可切换为自定义 OpenAI 兼容 STT。".loc,
                        color = colors.textSecondary,
                        fontSize = 12.5.sp,
                        lineHeight = 18.sp
                    )
                }

                if (status.prefs.isCustomDictationMode) {
                    Button(
                        onClick = {
                            haptic.light()
                            submitDictationPatch(
                                buildJsonObject {
                                    put("dictationEngineMode", "builtin")
                                    put("dictationLanguage", draftLanguage.trim())
                                },
                                isTest = false
                            )
                        },
                        enabled = isPaired && !isBusy,
                        colors = ButtonDefaults.buttonColors(
                            containerColor = colors.accentIndigo,
                            contentColor = Color.White
                        ),
                        shape = RoundedCornerShape(12.dp),
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = 46.dp)
                    ) {
                        Text(
                            text = "切换为 Antigravity 原生".loc,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                }
            } else {
                // Presets
                if (status.dictationPresets.isNotEmpty()) {
                    SettingsSection(
                        title = t20("常用接口预设", "常用介面預設", "Endpoint Presets", "プリセット", "Uç Nokta Ön Ayarları", "Mẫu điểm cuối", "엔드포인트 프리셋", "Predefinições", "Пресеты эндпоинтов", "Ajustes predefinidos", "Vorlagen", "Préréglages", "Preset Endpoint", "พรีเซ็ตปลายทาง", "Preset endpoint", "Gotowe ustawienia", "إعدادات جاهزة", "Пресети", "תבניות מוכנות", "Praset Titik Akhir")
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .horizontalScroll(rememberScrollState()),
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            status.dictationPresets.forEach { preset ->
                                val isActivePreset = draftBaseUrl.trim().equals(preset.baseUrl.trim(), ignoreCase = true)
                                Box(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(999.dp))
                                        .background(if (isActivePreset) colors.accentIndigo.copy(alpha = 0.16f) else colors.surface)
                                        .border(
                                            width = if (isActivePreset) 1.dp else 0.5.dp,
                                            color = if (isActivePreset) colors.accentIndigo else colors.border,
                                            shape = RoundedCornerShape(999.dp)
                                        )
                                        .clickable {
                                            haptic.light()
                                            dirty = true
                                            draftBaseUrl = preset.baseUrl
                                            draftModel = preset.defaultModel
                                            draftApiKey = ""
                                            feedbackMsg = null
                                            feedbackOk = null
                                        }
                                        .padding(horizontal = 12.dp, vertical = 7.dp)
                                ) {
                                    Text(
                                        text = preset.label.ifBlank { preset.id },
                                        color = if (isActivePreset) colors.accentIndigo else colors.textPrimary,
                                        fontSize = 12.5.sp,
                                        fontWeight = if (isActivePreset) FontWeight.SemiBold else FontWeight.Medium
                                    )
                                }
                            }
                        }
                    }
                }

                // Endpoint settings form
                SettingsSection(
                    title = "接口配置".loc,
                    footer = "自定义 STT 音频将直接以 WAV 格式发送到上方 Base URL（/v1/audio/transcriptions），失败时直接报错而不会回退到 Google 原生通道；本机或局域网服务可留空 API Key。".loc
                ) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.surface)
                            .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                            .padding(14.dp),
                        verticalArrangement = Arrangement.spacedBy(14.dp)
                    ) {
                        // Base URL
                        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Text(
                                text = "Base URL",
                                color = colors.textPrimary,
                                fontSize = 13.5.sp,
                                fontWeight = FontWeight.Medium
                            )
                            CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                                Box(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(9.dp))
                                        .background(colors.background)
                                        .border(0.5.dp, colors.border, RoundedCornerShape(9.dp))
                                        .padding(horizontal = 12.dp, vertical = 10.dp)
                                ) {
                                    if (draftBaseUrl.isEmpty()) {
                                        Text(
                                            text = "http://127.0.0.1:8000/v1",
                                            color = colors.textMuted,
                                            fontSize = 13.sp,
                                            fontFamily = FontFamily.Monospace
                                        )
                                    }
                                    BasicTextField(
                                        value = draftBaseUrl,
                                        onValueChange = {
                                            dirty = true
                                            draftBaseUrl = it
                                            feedbackMsg = null
                                            feedbackOk = null
                                        },
                                        singleLine = true,
                                        textStyle = TextStyle(
                                            color = colors.textPrimary,
                                            fontSize = 13.5.sp,
                                            fontFamily = FontFamily.Monospace
                                        ),
                                        cursorBrush = SolidColor(colors.accentIndigo),
                                        keyboardOptions = KeyboardOptions(
                                            autoCorrectEnabled = false,
                                            keyboardType = KeyboardType.Uri
                                        ),
                                        modifier = Modifier.fillMaxWidth()
                                    )
                                }
                            }
                        }

                        // Model ID (optional)
                        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Text(
                                text = "模型 ID（可选）".loc,
                                color = colors.textPrimary,
                                fontSize = 13.5.sp,
                                fontWeight = FontWeight.Medium
                            )
                            CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                                Box(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(9.dp))
                                        .background(colors.background)
                                        .border(0.5.dp, colors.border, RoundedCornerShape(9.dp))
                                        .padding(horizontal = 12.dp, vertical = 10.dp)
                                ) {
                                    if (draftModel.isEmpty()) {
                                        Text(
                                            text = "单模型服务可留空".loc,
                                            color = colors.textMuted,
                                            fontSize = 13.sp
                                        )
                                    }
                                    BasicTextField(
                                        value = draftModel,
                                        onValueChange = {
                                            dirty = true
                                            draftModel = it
                                            feedbackMsg = null
                                            feedbackOk = null
                                        },
                                        singleLine = true,
                                        textStyle = TextStyle(
                                            color = colors.textPrimary,
                                            fontSize = 13.5.sp,
                                            fontFamily = FontFamily.Monospace
                                        ),
                                        cursorBrush = SolidColor(colors.accentIndigo),
                                        keyboardOptions = KeyboardOptions(autoCorrectEnabled = false),
                                        modifier = Modifier.fillMaxWidth()
                                    )
                                }
                            }
                        }

                        // Hotwords / Prompt (optional)
                        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Text(
                                text = "热词与术语提示（Prompt，可选）".loc,
                                color = colors.textPrimary,
                                fontSize = 13.5.sp,
                                fontWeight = FontWeight.Medium
                            )
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(9.dp))
                                    .background(colors.background)
                                    .border(0.5.dp, colors.border, RoundedCornerShape(9.dp))
                                    .padding(horizontal = 12.dp, vertical = 10.dp)
                            ) {
                                if (draftPrompt.isEmpty()) {
                                    Text(
                                        text = "例如：Multigravity, Antigravity, SwiftUI, SenseVoice, DeepSeek".loc,
                                        color = colors.textMuted,
                                        fontSize = 13.sp
                                    )
                                }
                                BasicTextField(
                                    value = draftPrompt,
                                    onValueChange = {
                                        dirty = true
                                        draftPrompt = it
                                        feedbackMsg = null
                                        feedbackOk = null
                                    },
                                    minLines = 2,
                                    maxLines = 4,
                                    textStyle = TextStyle(
                                        color = colors.textPrimary,
                                        fontSize = 13.5.sp,
                                        lineHeight = 19.sp
                                    ),
                                    cursorBrush = SolidColor(colors.accentIndigo),
                                    keyboardOptions = KeyboardOptions(autoCorrectEnabled = false),
                                    modifier = Modifier.fillMaxWidth()
                                )
                            }
                        }

                        // API Key (optional for local/LAN)
                        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                Text(
                                    text = "API Key（可选）".loc,
                                    color = colors.textPrimary,
                                    fontSize = 13.5.sp,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 1,
                                    softWrap = false,
                                    modifier = Modifier.padding(end = 8.dp)
                                )
                                Row(
                                    modifier = Modifier.weight(1f, fill = false),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                ) {
                                    if (slotSavedMasked != null) {
                                        Text(
                                            text = t20("已保存 $slotSavedMasked", "已儲存 $slotSavedMasked", "Saved $slotSavedMasked", "保存済み $slotSavedMasked", "Kayıtlı $slotSavedMasked", "Đã lưu $slotSavedMasked", "저장됨 $slotSavedMasked", "Salva $slotSavedMasked", "Сохранён $slotSavedMasked", "Guardada $slotSavedMasked", "Gespeichert $slotSavedMasked", "Enregistrée $slotSavedMasked", "Tersimpan $slotSavedMasked", "บันทึกแล้ว $slotSavedMasked", "Salvata $slotSavedMasked", "Zapisano $slotSavedMasked", "محفوظ $slotSavedMasked", "Збережено $slotSavedMasked", "נשמר $slotSavedMasked", "Disimpan $slotSavedMasked"),
                                            color = colors.accentGreen,
                                            fontSize = 11.5.sp,
                                            fontWeight = FontWeight.Medium,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f, fill = false)
                                        )
                                        Text(
                                            text = "清除".loc,
                                            color = colors.accentRed,
                                            fontSize = 11.5.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            maxLines = 1,
                                            softWrap = false,
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(6.dp))
                                                .clickable(enabled = isPaired && !isBusy) {
                                                    haptic.light()
                                                    submitDictationPatch(buildPatch(isTest = false, overrideApiKey = ""), isTest = false)
                                                }
                                                .padding(horizontal = 4.dp, vertical = 2.dp)
                                        )
                                    } else {
                                        Text(
                                            text = if (keyOptional) "选填".loc else t20("本域未保存", "此網域未儲存", "Not saved for host", "このホストは未保存", "Bu sunucu için kayıtlı değil", "Chưa lưu cho máy chủ này", "이 호스트에 미저장", "Não salva para este host", "Не сохранён для хоста", "No guardada para este host", "Für Host nicht gespeichert", "Non enregistrée pour cet hôte", "Belum tersimpan di host ini", "ยังไม่บันทึกสำหรับโฮสต์นี้", "Non salvata per l'host", "Nie zapisano dla hosta", "غير محفوظ لهذا المضيف", "Не збережено для хоста", "לא נשמר למארח זה", "Tidak disimpan untuk hos ini"),
                                            color = colors.textMuted,
                                            fontSize = 11.5.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                }
                            }

                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(9.dp))
                                    .background(colors.background)
                                    .border(0.5.dp, colors.border, RoundedCornerShape(9.dp))
                                    .padding(horizontal = 12.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Box(modifier = Modifier.weight(1f)) {
                                    if (draftApiKey.isEmpty()) {
                                        val keyHint = when {
                                            slotSavedMasked != null -> t20(
                                                "已保存在本机网关，留空仅在同域名复用",
                                                "已儲存在本機閘道，留空僅於同網域沿用",
                                                "Saved locally; leave blank for same host",
                                                "保存済み（同一ホストは空欄で再利用）",
                                                "Yerel kayıtlı; aynı sunucu için boş bırakın",
                                                "Đã lưu cục bộ; để trống để dùng lại cùng máy chủ",
                                                "로컬에 저장됨(동일 호스트는 비워 두면 재사용)",
                                                "Salva localmente; deixe vazio para o mesmo host",
                                                "Сохранён локально; оставьте пустым для этого хоста",
                                                "Guardada localmente; déjalo vacío para el mismo host",
                                                "Lokal gespeichert; für denselben Host leer lassen",
                                                "Enregistrée localement ; laisser vide pour le même hôte",
                                                "Tersimpan lokal; biarkan kosong untuk host yang sama",
                                                "บันทึกไว้ในเครื่องแล้ว เว้นว่างไว้เพื่อใช้กับโฮสต์เดิม",
                                                "Salvata in locale; lascia vuoto per lo stesso host",
                                                "Zapisano lokalnie; pozostaw puste dla tego samego hosta",
                                                "محفوظ محلياً؛ اتركه فارغاً لنفس المضيف",
                                                "Збережено локально; залиште порожнім для цього хоста",
                                                "נשמר מקומית; השאר ריק עבור אותו מארח",
                                                "Disimpan secara tempatan; biarkan kosong untuk hos yang sama"
                                            )
                                            keyOptional -> "选填".loc
                                            else -> "\u2066sk-...\u2069"
                                        }
                                        Text(
                                            text = keyHint,
                                            color = colors.textMuted,
                                            fontSize = 13.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                    CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                                        BasicTextField(
                                            value = draftApiKey,
                                            onValueChange = {
                                                dirty = true
                                                draftApiKey = it
                                                feedbackMsg = null
                                                feedbackOk = null
                                            },
                                            singleLine = true,
                                            textStyle = TextStyle(
                                                color = colors.textPrimary,
                                                fontSize = 13.5.sp,
                                                fontFamily = FontFamily.Monospace
                                            ),
                                            cursorBrush = SolidColor(colors.accentIndigo),
                                            visualTransformation = if (showKeyPlaintext) VisualTransformation.None else PasswordVisualTransformation(),
                                            keyboardOptions = KeyboardOptions(
                                                autoCorrectEnabled = false,
                                                keyboardType = KeyboardType.Password
                                            ),
                                            modifier = Modifier.fillMaxWidth()
                                        )
                                    }
                                }
                                Spacer(modifier = Modifier.width(8.dp))
                                Text(
                                    text = if (showKeyPlaintext) t20("隐藏", "隱藏", "Hide", "隠す", "Gizle", "Ẩn", "숨기기", "Ocultar", "Скрыть", "Ocultar", "Verbergen", "Masquer", "Sembunyikan", "ซ่อน", "Nascondi", "Ukryj", "إخفاء", "Сховати", "הסתרה", "Sembunyi") else t20("显示", "顯示", "Show", "表示", "Göster", "Hiện", "표시", "Mostrar", "Показать", "Mostrar", "Zeigen", "Afficher", "Tampilkan", "แสดง", "Mostra", "Pokaż", "إظهار", "Показати", "הצגה", "Papar"),
                                    color = colors.accentBlue,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Medium,
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(6.dp))
                                        .clickable { showKeyPlaintext = !showKeyPlaintext }
                                        .padding(horizontal = 4.dp, vertical = 2.dp)
                                )
                            }
                        }
                    }
                }
            }

            // Section 4: Optional LLM Speech Polish (available for BOTH Antigravity native & Custom STT)
            SettingsSection(
                title = "LLM 口语精修（可选）".loc,
                footer = "原生听写与自定义 STT 均可使用。开启后，松手定稿时对整段语音统一精修一次（去口癖、补标点、按热词纠偏）；关闭时零额外延迟，超时或报错会自动无损回退原转写。".loc
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "启用极速口语精修".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium,
                            modifier = Modifier.weight(1f).padding(end = 12.dp)
                        )
                        Switch(
                            checked = draftRefineEnabled,
                            enabled = isPaired && !isBusy,
                            onCheckedChange = { enabled ->
                                haptic.light()
                                dirty = true
                                draftRefineEnabled = enabled
                                feedbackMsg = null
                                feedbackOk = null
                                if (!enabled) {
                                    submitDictationPatch(
                                        buildPatch(isTest = false, overrideRefineEnabled = false),
                                        isTest = false
                                    )
                                }
                            },
                            colors = SwitchDefaults.colors(
                                checkedThumbColor = Color.White,
                                checkedTrackColor = colors.accentIndigo
                            )
                        )
                    }

                    if (draftRefineEnabled) {
                        HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.6f))
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 14.dp, vertical = 12.dp),
                            verticalArrangement = Arrangement.spacedBy(12.dp)
                        ) {
                            if (!isCustomDraft) {
                                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                    Text(
                                        text = "热词与术语提示（Prompt，可选）".loc,
                                        color = colors.textPrimary,
                                        fontSize = 13.5.sp,
                                        fontWeight = FontWeight.Medium
                                    )
                                    Box(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .clip(RoundedCornerShape(9.dp))
                                            .background(colors.background)
                                            .border(0.5.dp, colors.border, RoundedCornerShape(9.dp))
                                            .padding(horizontal = 12.dp, vertical = 10.dp)
                                    ) {
                                        if (draftPrompt.isEmpty()) {
                                            Text(
                                                text = "例如：Multigravity, Antigravity, SwiftUI, SenseVoice, DeepSeek".loc,
                                                color = colors.textMuted,
                                                fontSize = 13.sp
                                            )
                                        }
                                        BasicTextField(
                                            value = draftPrompt,
                                            onValueChange = {
                                                dirty = true
                                                draftPrompt = it
                                                feedbackMsg = null
                                                feedbackOk = null
                                            },
                                            minLines = 2,
                                            maxLines = 4,
                                            textStyle = TextStyle(
                                                color = colors.textPrimary,
                                                fontSize = 13.5.sp,
                                                lineHeight = 19.sp
                                            ),
                                            cursorBrush = SolidColor(colors.accentIndigo),
                                            keyboardOptions = KeyboardOptions(autoCorrectEnabled = false),
                                            modifier = Modifier.fillMaxWidth()
                                        )
                                    }
                                }
                            }

                            // Refine model channel selector
                            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                Text(
                                    text = "精修模型通道".loc,
                                    color = colors.textPrimary,
                                    fontSize = 13.5.sp,
                                    fontWeight = FontWeight.Medium
                                )
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                ) {
                                    val channelChoices = listOf(
                                        "" to "复用 AI Assist".loc,
                                        "custom" to "独立模型".loc
                                    )
                                    channelChoices.forEach { (modeId, label) ->
                                        val selected = draftRefineMode == modeId
                                        Box(
                                            modifier = Modifier
                                                .weight(1f)
                                                .clip(RoundedCornerShape(9.dp))
                                                .background(if (selected) colors.accentIndigo.copy(alpha = 0.14f) else colors.background)
                                                .border(
                                                    width = if (selected) 1.dp else 0.5.dp,
                                                    color = if (selected) colors.accentIndigo else colors.border,
                                                    shape = RoundedCornerShape(9.dp)
                                                )
                                                .clickable(enabled = !isBusy) {
                                                    haptic.light()
                                                    dirty = true
                                                    draftRefineMode = modeId
                                                    if (modeId == "custom" && draftRefineBaseUrl.isBlank()) {
                                                        draftRefineBaseUrl = "https://api.deepseek.com/v1"
                                                        draftRefineModel = "deepseek-chat"
                                                    }
                                                    feedbackMsg = null
                                                    feedbackOk = null
                                                }
                                                .padding(horizontal = 10.dp, vertical = 9.dp),
                                            contentAlignment = Alignment.Center
                                        ) {
                                            Text(
                                                text = label,
                                                color = if (selected) colors.accentIndigo else colors.textSecondary,
                                                fontSize = 13.sp,
                                                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                        }
                                    }
                                }
                            }

                            if (!isCustomRefineDraft) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Text(
                                        text = "当前复用引擎".loc,
                                        color = colors.textSecondary,
                                        fontSize = 12.5.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                                    )
                                    Text(
                                        text = status.dictationRefineDisplayName.ifBlank {
                                            com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)
                                        },
                                        color = colors.accentIndigo,
                                        fontSize = 12.5.sp,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            } else {
                                val refinePresets = status.dictationRefinePresets.ifEmpty {
                                    listOf(
                                        com.antigravity.mobile.data.service.AIAssistEndpointPreset("deepseek-refine", "DeepSeek", "https://api.deepseek.com/v1", "deepseek-chat"),
                                        com.antigravity.mobile.data.service.AIAssistEndpointPreset("siliconflow-refine", "SiliconFlow", "https://api.siliconflow.cn/v1", "Qwen/Qwen2.5-7B-Instruct"),
                                        com.antigravity.mobile.data.service.AIAssistEndpointPreset("groq-refine", "Groq", "https://api.groq.com/openai/v1", "llama-3.1-8b-instant")
                                    )
                                }
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .horizontalScroll(rememberScrollState()),
                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                ) {
                                    refinePresets.forEach { preset ->
                                        val isSelected = draftRefineBaseUrl.trim().equals(preset.baseUrl.trim(), ignoreCase = true)
                                        Box(
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(999.dp))
                                                .background(if (isSelected) colors.accentIndigo else colors.accentIndigo.copy(alpha = 0.12f))
                                                .clickable(enabled = !isBusy) {
                                                    haptic.light()
                                                    dirty = true
                                                    draftRefineBaseUrl = preset.baseUrl
                                                    draftRefineModel = preset.defaultModel
                                                    draftRefineApiKey = ""
                                                    feedbackMsg = null
                                                    feedbackOk = null
                                                }
                                                .padding(horizontal = 12.dp, vertical = 6.dp)
                                        ) {
                                            Text(
                                                text = preset.label,
                                                color = if (isSelected) Color.White else colors.accentIndigo,
                                                fontSize = 12.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                maxLines = 1
                                            )
                                        }
                                    }
                                }

                                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                    Text(
                                        text = "精修 Base URL".loc,
                                        color = colors.textPrimary,
                                        fontSize = 13.5.sp,
                                        fontWeight = FontWeight.Medium
                                    )
                                    CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                                        Box(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .clip(RoundedCornerShape(9.dp))
                                                .background(colors.background)
                                                .border(0.5.dp, colors.border, RoundedCornerShape(9.dp))
                                                .padding(horizontal = 12.dp, vertical = 10.dp)
                                        ) {
                                            if (draftRefineBaseUrl.isEmpty()) {
                                                Text(
                                                    text = "https://api.deepseek.com/v1",
                                                    color = colors.textMuted,
                                                    fontSize = 13.sp,
                                                    fontFamily = FontFamily.Monospace
                                                )
                                            }
                                            BasicTextField(
                                                value = draftRefineBaseUrl,
                                                onValueChange = {
                                                    dirty = true
                                                    draftRefineBaseUrl = it
                                                    feedbackMsg = null
                                                    feedbackOk = null
                                                },
                                                singleLine = true,
                                                textStyle = TextStyle(
                                                    color = colors.textPrimary,
                                                    fontSize = 13.5.sp,
                                                    fontFamily = FontFamily.Monospace
                                                ),
                                                cursorBrush = SolidColor(colors.accentIndigo),
                                                keyboardOptions = KeyboardOptions(autoCorrectEnabled = false, keyboardType = KeyboardType.Uri),
                                                modifier = Modifier.fillMaxWidth()
                                            )
                                        }
                                    }
                                }

                                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                    Text(
                                        text = "精修模型 ID".loc,
                                        color = colors.textPrimary,
                                        fontSize = 13.5.sp,
                                        fontWeight = FontWeight.Medium
                                    )
                                    CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                                        Box(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .clip(RoundedCornerShape(9.dp))
                                                .background(colors.background)
                                                .border(0.5.dp, colors.border, RoundedCornerShape(9.dp))
                                                .padding(horizontal = 12.dp, vertical = 10.dp)
                                        ) {
                                            if (draftRefineModel.isEmpty()) {
                                                Text(
                                                    text = "deepseek-chat",
                                                    color = colors.textMuted,
                                                    fontSize = 13.sp,
                                                    fontFamily = FontFamily.Monospace
                                                )
                                            }
                                            BasicTextField(
                                                value = draftRefineModel,
                                                onValueChange = {
                                                    dirty = true
                                                    draftRefineModel = it
                                                    feedbackMsg = null
                                                    feedbackOk = null
                                                },
                                                singleLine = true,
                                                textStyle = TextStyle(
                                                    color = colors.textPrimary,
                                                    fontSize = 13.5.sp,
                                                    fontFamily = FontFamily.Monospace
                                                ),
                                                cursorBrush = SolidColor(colors.accentIndigo),
                                                keyboardOptions = KeyboardOptions(autoCorrectEnabled = false),
                                                modifier = Modifier.fillMaxWidth()
                                            )
                                        }
                                    }
                                }

                                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                    Row(
                                        modifier = Modifier.fillMaxWidth(),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.SpaceBetween
                                    ) {
                                        Text(
                                            text = "精修 API Key".loc,
                                            color = colors.textPrimary,
                                            fontSize = 13.5.sp,
                                            fontWeight = FontWeight.Medium,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                                        )
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                                        ) {
                                            if (refineSlotSavedMasked != null) {
                                                Text(
                                                    text = t20("已保存 $refineSlotSavedMasked", "已儲存 $refineSlotSavedMasked", "Saved $refineSlotSavedMasked", "保存済み $refineSlotSavedMasked", "Kayıtlı $refineSlotSavedMasked", "Đã lưu $refineSlotSavedMasked", "저장됨 $refineSlotSavedMasked", "Salva $refineSlotSavedMasked", "Сохранён $refineSlotSavedMasked", "Guardada $refineSlotSavedMasked", "Gespeichert $refineSlotSavedMasked", "Enregistrée $refineSlotSavedMasked", "Tersimpan $refineSlotSavedMasked", "บันทึกแล้ว $refineSlotSavedMasked", "Salvata $refineSlotSavedMasked", "Zapisano $refineSlotSavedMasked", "محفوظ $refineSlotSavedMasked", "Збережено $refineSlotSavedMasked", "נשמר $refineSlotSavedMasked", "Disimpan $refineSlotSavedMasked"),
                                                    color = colors.accentGreen,
                                                    fontSize = 11.5.sp,
                                                    fontWeight = FontWeight.Medium,
                                                    maxLines = 1,
                                                    overflow = TextOverflow.Ellipsis
                                                )
                                                Text(
                                                    text = "清除".loc,
                                                    color = colors.accentRed,
                                                    fontSize = 11.5.sp,
                                                    fontWeight = FontWeight.SemiBold,
                                                    modifier = Modifier
                                                        .clip(RoundedCornerShape(6.dp))
                                                        .clickable(enabled = isPaired && !isBusy) {
                                                            haptic.light()
                                                            submitDictationPatch(buildPatch(isTest = false, overrideRefineApiKey = ""), isTest = false)
                                                        }
                                                        .padding(horizontal = 4.dp, vertical = 2.dp)
                                                )
                                            } else {
                                                Text(
                                                    text = if (refineKeyOptional) "选填".loc else t20("本域未保存", "此網域未儲存", "Not saved for host", "このホストは未保存", "Bu sunucu için kayıtlı değil", "Chưa lưu cho máy chủ này", "이 호스트에 미저장", "Não salva para este host", "Не сохранён для хоста", "No guardada para este host", "Für Host nicht gespeichert", "Non enregistrée pour cet hôte", "Belum tersimpan di host ini", "ยังไม่บันทึกสำหรับโฮสต์นี้", "Non salvata per l'host", "Nie zapisano dla hosta", "غير محفوظ لهذا المضيف", "Не збережено для хоста", "לא נשמר למארח זה", "Tidak disimpan untuk hos ini"),
                                                    color = colors.textMuted,
                                                    fontSize = 11.5.sp
                                                )
                                            }
                                        }
                                    }

                                    Row(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .clip(RoundedCornerShape(9.dp))
                                            .background(colors.background)
                                            .border(0.5.dp, colors.border, RoundedCornerShape(9.dp))
                                            .padding(horizontal = 12.dp, vertical = 10.dp),
                                        verticalAlignment = Alignment.CenterVertically
                                    ) {
                                        Box(modifier = Modifier.weight(1f)) {
                                            if (draftRefineApiKey.isEmpty()) {
                                                Text(
                                                    text = if (refineKeyOptional) "选填".loc else "\u2066sk-...\u2069",
                                                    color = colors.textMuted,
                                                    fontSize = 13.sp
                                                )
                                            }
                                            CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
                                                BasicTextField(
                                                    value = draftRefineApiKey,
                                                    onValueChange = {
                                                        dirty = true
                                                        draftRefineApiKey = it
                                                        feedbackMsg = null
                                                        feedbackOk = null
                                                    },
                                                    singleLine = true,
                                                    textStyle = TextStyle(
                                                        color = colors.textPrimary,
                                                        fontSize = 13.5.sp,
                                                        fontFamily = FontFamily.Monospace
                                                    ),
                                                    cursorBrush = SolidColor(colors.accentIndigo),
                                                    visualTransformation = if (showRefineKeyPlaintext) VisualTransformation.None else PasswordVisualTransformation(),
                                                    keyboardOptions = KeyboardOptions(autoCorrectEnabled = false, keyboardType = KeyboardType.Password),
                                                    modifier = Modifier.fillMaxWidth()
                                                )
                                            }
                                        }
                                        Spacer(modifier = Modifier.width(8.dp))
                                        Text(
                                            text = if (showRefineKeyPlaintext) t20("隐藏", "隱藏", "Hide", "隠す", "Gizle", "Ẩn", "숨기기", "Ocultar", "Скрыть", "Ocultar", "Verbergen", "Masquer", "Sembunyikan", "ซ่อน", "Nascondi", "Ukryj", "إخفاء", "Сховати", "הסתרה", "Sembunyi") else t20("显示", "顯示", "Show", "表示", "Göster", "Hiện", "표시", "Mostrar", "Показать", "Mostrar", "Zeigen", "Afficher", "Tampilkan", "แสดง", "Mostra", "Pokaż", "إظهار", "Показати", "הצגה", "Papar"),
                                            color = colors.accentBlue,
                                            fontSize = 12.sp,
                                            fontWeight = FontWeight.Medium,
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(6.dp))
                                                .clickable { showRefineKeyPlaintext = !showRefineKeyPlaintext }
                                                .padding(horizontal = 4.dp, vertical = 2.dp)
                                        )
                                    }
                                }
                            }

                            OutlinedButton(
                                onClick = {
                                    haptic.light()
                                    submitDictationPatch(buildPatch(isTest = true, testTarget = "dictation_refine"), isTest = true)
                                },
                                enabled = isPaired && !isBusy,
                                shape = RoundedCornerShape(10.dp),
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .heightIn(min = 42.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Default.AutoAwesome,
                                    contentDescription = null,
                                    tint = colors.accentIndigo,
                                    modifier = Modifier.size(16.dp)
                                )
                                Spacer(modifier = Modifier.width(6.dp))
                                Text(
                                    text = "保存并测试口语精修".loc,
                                    color = colors.accentIndigo,
                                    fontSize = 13.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                    }
                }
            }

            // Section 5: Trailing punctuation policy (parity with iOS & Web)
            val trailingPunctEnabled = status.prefs.dictationTrailingPunctuation
            SettingsSection(
                title = "末尾标点".loc,
                footer = "默认关闭：自动去掉识别结果末尾的标点；若继续说话接续上一句，检测到前文末尾无标点时会自动补齐。".loc
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                        .padding(horizontal = 16.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "保留末尾标点".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Medium,
                        modifier = Modifier.weight(1f).padding(end = 12.dp)
                    )
                    Switch(
                        checked = trailingPunctEnabled,
                        enabled = isPaired && !isBusy,
                        onCheckedChange = { enabled ->
                            haptic.light()
                            scope.launch {
                                val res = ApiClient.defaultInstance?.patchAIAssistPrefs(
                                    buildJsonObject { put("dictationTrailingPunctuation", enabled) }
                                )
                                if (res != null && res.isSuccess) {
                                    com.antigravity.mobile.data.service.AIAssistCache.update(res.getOrThrow())
                                }
                            }
                        },
                        colors = SwitchDefaults.colors(
                            checkedThumbColor = Color.White,
                            checkedTrackColor = colors.accentIndigo
                        )
                    )
                }
            }

            Spacer(modifier = Modifier.height(16.dp))
        }

        // Pinned bottom CTA footer when Custom STT, LLM speech refinement, native language edit, or feedback is present
        if (showPinnedFooter) {
            HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.7f))
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(colors.background)
                    .navigationBarsPadding()
                    .padding(horizontal = 16.dp, vertical = 12.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                if (!feedbackMsg.isNullOrBlank()) {
                    val isSuccess = feedbackOk == true
                    val accent = if (isSuccess) colors.accentGreen else colors.accentRed
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(10.dp))
                            .background(accent.copy(alpha = 0.12f))
                            .border(0.5.dp, accent.copy(alpha = 0.35f), RoundedCornerShape(10.dp))
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.Top,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = if (isSuccess) Icons.Default.Check else Icons.Default.Close,
                            contentDescription = null,
                            tint = accent,
                            modifier = Modifier
                                .padding(top = 1.dp)
                                .size(16.dp)
                        )
                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text(
                                text = feedbackMsg.orEmpty(),
                                color = colors.textPrimary,
                                fontSize = 13.sp,
                                lineHeight = 18.sp
                            )
                            if (isSuccess && feedbackLatencyMs > 0L) {
                                Text(
                                    text = L10n.formatLatencyMs(feedbackLatencyMs),
                                    color = colors.textSecondary,
                                    fontSize = 11.5.sp
                                )
                            }
                        }
                    }
                }

                if (isCustomDraft || draftRefineEnabled) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        OutlinedButton(
                            onClick = {
                                haptic.light()
                                submitDictationPatch(buildPatch(isTest = false), isTest = false)
                            },
                            enabled = isPaired && !isBusy,
                            shape = RoundedCornerShape(12.dp),
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 8.dp),
                            modifier = Modifier
                                .weight(0.95f)
                                .heightIn(min = 46.dp)
                        ) {
                            Text(
                                text = t20("仅保存", "僅儲存", "Save", "保存のみ", "Kaydet", "Lưu", "저장", "Salvar", "Сохранить", "Guardar", "Speichern", "Enregistrer", "Simpan", "บันทึก", "Salva", "Zapisz", "حفظ", "Зберегти", "שמירה", "Simpan"),
                                color = colors.textPrimary,
                                fontSize = 13.5.sp,
                                lineHeight = 16.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                                textAlign = TextAlign.Center
                            )
                        }
                        Button(
                            onClick = {
                                haptic.light()
                                val target = if (isCustomDraft) "dictation" else "dictation_refine"
                                submitDictationPatch(buildPatch(isTest = true, testTarget = target), isTest = true)
                            },
                            enabled = isPaired && !isBusy,
                            colors = ButtonDefaults.buttonColors(
                                containerColor = colors.accentIndigo,
                                contentColor = Color.White
                            ),
                            shape = RoundedCornerShape(12.dp),
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 8.dp),
                            modifier = Modifier
                                .weight(1.45f)
                                .heightIn(min = 46.dp)
                        ) {
                            if (isBusy) {
                                CircularProgressIndicator(
                                    color = Color.White,
                                    strokeWidth = 2.dp,
                                    modifier = Modifier.size(16.dp)
                                )
                                Spacer(modifier = Modifier.width(8.dp))
                            }
                            Text(
                                text = if (isCustomDraft) "保存并测试 STT".loc else "保存并测试口语精修".loc,
                                fontSize = 13.5.sp,
                                lineHeight = 16.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                                textAlign = TextAlign.Center
                            )
                        }
                    }
                } else if (showNativeLangSaveFooter) {
                    Button(
                        onClick = {
                            haptic.light()
                            submitDictationPatch(buildPatch(isTest = false), isTest = false)
                        },
                        enabled = isPaired && !isBusy,
                        colors = ButtonDefaults.buttonColors(
                            containerColor = colors.accentIndigo,
                            contentColor = Color.White
                        ),
                        shape = RoundedCornerShape(12.dp),
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = 46.dp)
                    ) {
                        if (isBusy) {
                            CircularProgressIndicator(
                                color = Color.White,
                                strokeWidth = 2.dp,
                                modifier = Modifier.size(16.dp)
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                        }
                        Text(
                            text = t20("仅保存", "僅儲存", "Save", "保存のみ", "Kaydet", "Lưu", "저장", "Salvar", "Сохранить", "Guardar", "Speichern", "Enregistrer", "Simpan", "บันทึก", "Salva", "Zapisz", "حفظ", "Зберегти", "שמירה", "Simpan"),
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                }
            }
        }
    }
}

