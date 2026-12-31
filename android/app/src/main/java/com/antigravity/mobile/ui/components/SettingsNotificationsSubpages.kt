package com.antigravity.mobile.ui.components

import android.Manifest
import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.media.RingtoneManager
import android.net.Uri
import android.os.Build
import android.provider.Settings
import android.widget.Toast
import androidx.activity.compose.PredictiveBackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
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
import androidx.compose.runtime.saveable.rememberSaveable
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


internal fun t20Alerts(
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

internal fun alertPrefSyncFailedError(): String = t20Alerts(
    "同步失败，请检查网关连接",
    "同步失敗，請檢查閘道連線",
    "Sync failed. Check gateway connection.",
    "同期に失敗しました。接続を確認してください。",
    "Eşitleme başarısız. Ağ geçidi bağlantısını kontrol edin.",
    "Đồng bộ thất bại. Hãy kiểm tra kết nối Gateway.",
    "동기화에 실패했어요. 게이트웨이 연결을 확인해 주세요.",
    "Falha ao sincronizar. Verifique a conexão com o gateway.",
    "Ошибка синхронизации. Проверьте подключение к шлюзу.",
    "Error al sincronizar. Verifica la conexión con el gateway.",
    "Sync fehlgeschlagen. Gateway-Verbindung prüfen.",
    "Échec de synchronisation. Vérifiez la connexion au gateway.",
    "Sinkronisasi gagal. Periksa koneksi gateway.",
    "ซิงก์ไม่สำเร็จ โปรดตรวจสอบการเชื่อมต่อเกตเวย์",
    "Sincronizzazione non riuscita. Verifica la connessione al gateway.",
    "Synchronizacja nie powiodła się. Sprawdź połączenie z bramką.",
    "فشلت المزامنة. تحقّق من الاتصال بالبوابة.",
    "Помилка синхронізації. Перевірте підключення до шлюзу.",
    "הסנכרון נכשל. בדוק את החיבור ל-Gateway.",
    "Penyegerakan gagal. Semak sambungan get laluan."
)

internal fun alertPrefUnsupportedGatewayError(): String = t20Alerts(
    "当前网关版本暂不支持此选项，请升级网关",
    "目前閘道版本暫不支援此選項，請升級閘道",
    "This gateway version does not support this option yet. Please update mgy.",
    "現在のゲートウェイではこの項目に未対応です。mgy をアップデートしてください。",
    "Bu ağ geçidi sürümü bu seçeneği henüz desteklemiyor. Lütfen mgy sürümünü güncelleyin.",
    "Phiên bản Gateway hiện tại chưa hỗ trợ tùy chọn này. Vui lòng cập nhật mgy.",
    "현재 게이트웨이 버전은 이 옵션을 지원하지 않습니다. mgy를 업데이트해 주세요.",
    "Esta versão do gateway ainda não suporta esta opção. Atualize o mgy.",
    "Текущая версия шлюза не поддерживает эту опцию. Обновите mgy.",
    "Esta versión del gateway aún no admite esta opción. Actualiza mgy.",
    "Diese Gateway-Version unterstützt diese Option noch nicht. Bitte mgy aktualisieren.",
    "Cette version du gateway ne prend pas encore en charge cette option. Mettez à jour mgy.",
    "Versi gateway ini belum mendukung opsi ini. Harap perbarui mgy.",
    "เกตเวย์เวอร์ชันนี้ยังไม่รองรับตัวเลือกนี้ โปรดอัปเดต mgy",
    "Questa versione del gateway non supporta ancora questa opzione. Aggiorna mgy.",
    "Ta wersja bramki jeszcze nie obsługuje tej opcji. Zaktualizuj mgy.",
    "إصدار البوابة هذا لا يدعم هذا الخيار بعد. يرجى تحديث mgy.",
    "Поточна версія шлюзу ще не підтримує цю опцію. Оновіть mgy.",
    "גרסת ה-Gateway הזו עדיין לא תומכת באפשרות זו. אנא עדכן את mgy.",
    "Versi get laluan ini belum menyokong pilihan ini. Sila kemas kini mgy."
)

internal fun alertPrefUnsupportedDelayError(): String = t20Alerts(
    "当前网关版本暂不支持延时补推，请升级网关",
    "目前閘道版本暫不支援延時補推，請升級閘道",
    "This gateway version does not support delayed fallback pushes yet. Please update mgy.",
    "現在のゲートウェイは遅延再送に未対応です。mgy をアップデートしてください。",
    "Bu ağ geçidi sürümü gecikmeli bildirimi desteklemiyor. Lütfen mgy sürümünü güncelleyin.",
    "Phiên bản Gateway hiện tại chưa hỗ trợ gửi bù theo độ trễ. Vui lòng cập nhật mgy.",
    "현재 게이트웨이 버전은 지연 재알림을 지원하지 않습니다. mgy를 업데이트해 주세요.",
    "Esta versão do gateway ainda não suporta reenvio atrasado. Atualize o mgy.",
    "Текущая версия шлюза ещё не поддерживает отложенную досылку. Обновите mgy.",
    "Esta versión del gateway aún no admite reenvío diferido. Actualiza mgy.",
    "Diese Gateway-Version unterstützt noch kein verzögertes Nachsenden. Bitte mgy aktualisieren.",
    "Cette version du gateway ne prend pas encore en charge la relance différée. Mettez à jour mgy.",
    "Versi gateway ini belum mendukung notifikasi susulan tertunda. Harap perbarui mgy.",
    "เกตเวย์เวอร์ชันนี้ยังไม่รองรับการแจ้งเตือนซ้ำแบบหน่วงเวลา โปรดอัปเดต mgy",
    "Questa versione del gateway non supporta ancora le notifiche ritardate. Aggiorna mgy.",
    "Ta wersja bramki jeszcze nie obsługuje opóźnionych powiadomień. Zaktualizuj mgy.",
    "إصدار البوابة هذا لا يدعم الإشعارات الاحتياطية المؤجّلة بعد. يرجى تحديث mgy.",
    "Поточна версія шлюзу ще не підтримує відкладене надсилання. Оновіть mgy.",
    "גרסת ה-Gateway הזו עדיין לא תומכת בהתראות גיבוי מושהות. אנא עדכן את mgy.",
    "Versi get laluan ini belum menyokong pemberitahuan sandaran tertunda. Sila kemas kini mgy."
)

internal fun desktopIdleLabel20(seconds: Int): String {
    if (seconds >= 60 && seconds % 60 == 0) {
        val mins = seconds / 60
        return t20Alerts(
            "$mins 分钟", "$mins 分鐘", "$mins min", "${mins} 分", "$mins dk",
            "$mins phút", "${mins}분", "$mins min", "$mins мин", "$mins min",
            "$mins Min.", "$mins min", "$mins mnt", "$mins นาที",
            "$mins min", "$mins min",
            L10n.arPlural(mins, "0 دقيقة", "دقيقة واحدة", "دقيقتان", "$mins دقائق", "$mins دقيقة", "$mins دقيقة"),
            "$mins хв",
            L10n.hePlural(mins, "דקה אחת", "2 דקות", "$mins דקות"),
            "$mins min"
        )
    }
    return t20Alerts(
        "$seconds 秒", "$seconds 秒", "${seconds}s", "${seconds} 秒", "$seconds sn",
        "$seconds giây", "${seconds}초", "$seconds s", "$seconds с", "$seconds s",
        "$seconds Sek.", "$seconds s", "$seconds dtk", "$seconds วินาที",
        "$seconds s", "$seconds s",
        L10n.arPlural(seconds, "0 ثانية", "ثانية واحدة", "ثانيتان", "$seconds ثوانٍ", "$seconds ثانية", "$seconds ثانية"),
        "$seconds с",
        L10n.hePlural(seconds, "שנייה אחת", "2 שניות", "$seconds שניות"),
        "$seconds saat"
    )
}

internal fun desktopApprovalDelaySummary20(seconds: Int): String {
    if (seconds >= 60 && seconds % 60 == 0) {
        val mins = seconds / 60
        return t20Alerts(
            "$mins 分钟后补推", "$mins 分鐘後補推", "After $mins min", "${mins}分後に通知", "$mins dk sonra",
            "Bù sau $mins phút", "${mins}분 후 재알림", "Após $mins min", "Через $mins мин", "Tras $mins min",
            "Nach $mins Min.", "Après $mins min", "Susulan $mins mnt", "แจ้งซ้ำหลัง $mins นาที",
            "Dopo $mins min", "Po $mins min",
            L10n.arPlural(mins, "بعد 0 دقيقة", "بعد دقيقة واحدة", "بعد دقيقتين", "بعد $mins دقائق", "بعد $mins دقيقة", "بعد $mins دقيقة"),
            "Через $mins хв",
            "אחרי ${L10n.hePlural(mins, "דקה אחת", "2 דקות", "$mins דקות")}",
            "Selepas $mins min"
        )
    }
    return t20Alerts(
        "$seconds 秒后补推", "$seconds 秒後補推", "After ${seconds}s", "${seconds}秒後に通知", "$seconds sn sonra",
        "Bù sau $seconds giây", "${seconds}초 후 재알림", "Após $seconds s", "Через $seconds с", "Tras $seconds s",
        "Nach $seconds Sek.", "Après $seconds s", "Susulan $seconds dtk", "แจ้งซ้ำหลัง $seconds วินาที",
        "Dopo $seconds s", "Po $seconds s",
        L10n.arPlural(seconds, "بعد 0 ثانية", "بعد ثانية واحدة", "بعد ثانيتين", "بعد $seconds ثوانٍ", "بعد $seconds ثانية", "بعد $seconds ثانية"),
        "Через $seconds с",
        "אחרי ${L10n.hePlural(seconds, "שנייה אחת", "2 שניות", "$seconds שניות")}",
        "Selepas $seconds saat"
    )
}

@Composable
internal fun LiveActivitiesSubpageContent(
    prefs: PreferencesManager
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val localContext = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val isDemoMode = DemoGateway.isEnabled
    fun checkSystemNotificationGranted(): Boolean =
        com.antigravity.mobile.data.service.PushPermissionSyncPolicy.isSystemNotificationsEnabled(localContext)
    var isNotificationPermissionGranted by remember { mutableStateOf(checkSystemNotificationGranted()) }
    var canPostPromotedNotifications by remember {
        mutableStateOf(LiveUpdateSupport.canPostPromotedNotifications(localContext))
    }
    DisposableEffect(lifecycleOwner, localContext) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) {
                isNotificationPermissionGranted = checkSystemNotificationGranted()
                canPostPromotedNotifications = LiveUpdateSupport.canPostPromotedNotifications(localContext)
                com.antigravity.mobile.data.service.FcmTokenManager.syncPermissionStateIfChanged(
                    context = localContext,
                    prefs = prefs,
                    apiClient = ApiClient.defaultInstance
                )
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose { lifecycleOwner.lifecycle.removeObserver(observer) }
    }

    val enableLiveActivities by prefs.enableLiveActivitiesFlow.collectAsState()
    val summaryVisibility by prefs.liveActivitySummaryVisibilityFlow.collectAsState()
    val showStopButton by prefs.liveActivityShowStopButtonFlow.collectAsState()
    val showApprovalButtons by prefs.liveActivityShowApprovalButtonsFlow.collectAsState()

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        SettingsSection(
            title = "实时活动".loc,
            footer = "在灵动岛和锁屏上显示任务进展及后台命令。".loc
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
                        .padding(horizontal = 16.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "实时活动".loc,
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f).padding(end = 12.dp)
                    )
                    Switch(
                        checked = enableLiveActivities,
                        onCheckedChange = { enabled ->
                            haptic.light()
                            prefs.enableLiveActivities = enabled
                            if (!enabled) {
                                com.antigravity.mobile.data.service.LiveActivityNotificationManager
                                    .sharedInstanceOrNull()
                                    ?.cancelActivity()
                            }
                            com.antigravity.mobile.MultigravityApplication.appScope.launch {
                                ApiClient.defaultInstance?.syncPushPreferencesToAllGateways(prefs)
                            }
                        },
                        colors = SwitchDefaults.colors(
                            checkedThumbColor = Color.White,
                            checkedTrackColor = colors.accentIndigo
                        )
                    )
                }

                val livePrompt = com.antigravity.mobile.data.service.PushPermissionSyncPolicy
                    .resolveLiveActivitySystemSettingsPrompt(
                        isDemoMode = isDemoMode,
                        sdkInt = Build.VERSION.SDK_INT,
                        systemNotificationsEnabled = isNotificationPermissionGranted,
                        liveActivitiesEnabled = enableLiveActivities,
                        canPostPromoted = canPostPromotedNotifications
                    )
                if (livePrompt != com.antigravity.mobile.data.service.PushPermissionSyncPolicy.LiveActivitySettingsPrompt.NONE) {
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable {
                                if (livePrompt == com.antigravity.mobile.data.service.PushPermissionSyncPolicy.LiveActivitySettingsPrompt.NOTIFICATIONS_DISABLED) {
                                    val intent = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                                        Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).apply {
                                            putExtra(Settings.EXTRA_APP_PACKAGE, localContext.packageName)
                                        }
                                    } else {
                                        Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS).apply {
                                            setData(Uri.fromParts("package", localContext.packageName, null))
                                        }
                                    }
                                    if (localContext !is Activity) {
                                        intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                                    }
                                    runCatching { localContext.startActivity(intent) }
                                } else {
                                    LiveUpdateSupport.openPromotionSettings(localContext)
                                }
                            }
                            .padding(horizontal = 16.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.NotificationsActive,
                            contentDescription = "实时活动权限".loc,
                            tint = colors.accentIndigo,
                            modifier = Modifier.size(18.dp)
                        )
                        Text(
                            text = if (livePrompt == com.antigravity.mobile.data.service.PushPermissionSyncPolicy.LiveActivitySettingsPrompt.NOTIFICATIONS_DISABLED) {
                                "系统通知未开启，实时活动无法显示，点击前往系统设置开启".loc
                            } else {
                                "系统「实时活动」未开启，点击前往系统设置开启".loc
                            },
                            color = colors.accentIndigo,
                            fontSize = 13.sp,
                            modifier = Modifier.weight(1f)
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                }
            }
        }

        if (enableLiveActivities) {
            SettingsSection(
                title = t20Alerts(
                    "锁屏与通知摘要隐私",
                    "鎖定畫面與通知摘要隱私",
                    "Lock-Screen & Notification Privacy",
                    "ロック画面と通知のプライバシー",
                    "Kilit Ekranı ve Bildirim Gizliliği",
                    "Quyền riêng tư màn hình khóa & thông báo",
                    "잠금 화면 및 알림 개인정보 보호",
                    "Privacidade na Tela de Bloqueio e Notificações",
                    "Конфиденциальность уведомлений",
                    "Privacidad en pantalla de bloqueo",
                    "Sperrbildschirm- & Hinweis-Privatsphäre",
                    "Confidentialité des notifications",
                    "Privasi Layar Kunci & Notifikasi",
                    "ความเป็นส่วนตัวหน้าจอล็อกและการแจ้งเตือน",
                    "Privacy blocco schermo e notifiche",
                    "Prywatność ekranu blokady i powiadomień",
                    "خصوصية شاشة القفل والإشعارات",
                    "Приватність екрана блокування та сповіщень",
                    "פרטיות מסך הנעילה והתראות",
                    "Privasi Skrin Kunci & Pemberitahuan"
                ),
                footer = t20Alerts(
                    "控制实时活动与提醒横幅在锁屏及通知栏中是否隐藏会话标题与命令摘要。",
                    "控制即時動態與提醒橫幅在鎖定畫面及通知列中是否隱藏對話標題與命令摘要。",
                    "Control whether session titles and command snippets are redacted on the lock screen or in all notifications.",
                    "ロック画面や通知でセッション名・コマンド概要を隠すかどうかを設定します。",
                    "Oturum başlıklarının ve komut özetlerinin kilit ekranında veya tüm bildirimlerde gizlenip gizlenmeyeceğini kontrol edin.",
                    "Kiểm soát việc ẩn tiêu đề phiên và đoạn lệnh trên màn hình khóa hoặc toàn bộ thông báo.",
                    "잠금 화면이나 알림에서 세션 제목과 명령 요약을 숨길지 설정해요.",
                    "Controle se títulos de sessão e trechos de comando são ocultados na tela de bloqueio ou nas notificações.",
                    "Управляйте скрытием заголовков чатов и фрагментов команд на экране блокировки или во всех уведомлениях.",
                    "Controla si los títulos de sesión y fragmentos de comandos se ocultan en la pantalla de bloqueo o en todas las notificaciones.",
                    "Steuere, ob Sitzungstitel und Befehlsauszüge auf dem Sperrbildschirm oder in allen Hinweisen ausgeblendet werden.",
                    "Choisissez si les titres de session et extraits de commande sont masqués sur l'écran verrouillé ou dans toutes les notifications.",
                    "Atur apakah judul sesi dan cuplikan perintah disembunyikan di layar kunci atau di semua notifikasi.",
                    "กำหนดว่าจะซ่อนชื่อเซสชันและตัวอย่างคำสั่งบนหน้าจอล็อกหรือในการแจ้งเตือนทั้งหมดหรือไม่",
                    "Scegli se oscurare i titoli delle sessioni e gli estratti di comandi nella schermata di blocco o in tutte le notifiche.",
                    "Wybierz, czy tytuły sesji i fragmenty poleceń mają być ukrywane na ekranie blokady lub we wszystkich powiadomieniach.",
                    "تحكّم في إخفاء عناوين الجلسات ومقتطفات الأوامر على شاشة القفل أو في جميع الإشعارات.",
                    "Налаштуйте приховування назв сесій і фрагментів команд на екрані блокування або в усіх сповіщеннях.",
                    "שלוט אם כותרות הפעלות וקטעי פקודות יוסתרו במסך הנעילה או בכל ההתראות.",
                    "Kawal sama ada tajuk sesi dan coretan perintah disembunyikan pada skrin kunci atau dalam semua pemberitahuan."
                )
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                ) {
                    val privacyOptions = listOf(
                        Triple(
                            PreferencesManager.SUMMARY_VISIBILITY_ALWAYS,
                            t20Alerts("始终显示摘要", "始終顯示摘要", "Always Show Summary", "常に概要を表示", "Özeti Her Zaman Göster", "Luôn hiện tóm tắt", "항상 요약 표시", "Sempre Mostrar Resumo", "Всегда показывать сводку", "Mostrar resumen siempre", "Zusammenfassung immer zeigen", "Toujours afficher le résumé", "Selalu Tampilkan Ringkasan", "แสดงสรุปเสมอ", "Mostra sempre il riepilogo", "Zawsze pokazuj podsumowanie", "إظهار الملخّص دائماً", "Завжди показувати зведення", "הצג סיכום תמיד", "Sentiasa Papar Ringkasan"),
                            t20Alerts(
                                "锁屏与解锁状态均展示会话标题与步骤摘要",
                                "鎖定與解鎖皆顯示對話標題與步驟摘要",
                                "Show session title and step summary on lock screen",
                                "ロック画面でもタイトルと進捗を表示",
                                "Kilit ekranında oturum başlığını ve adım özetini göster",
                                "Hiển thị tiêu đề phiên và tóm tắt bước trên màn hình khóa",
                                "잠금 화면에서도 세션 제목과 단계 요약을 표시",
                                "Mostrar título da sessão e resumo da etapa na tela de bloqueio",
                                "Показывать название чата и сводку шага на экране блокировки",
                                "Mostrar título de sesión y resumen de paso en pantalla de bloqueo",
                                "Sitzungstitel und Schritt-Zusammenfassung auf Sperrbildschirm zeigen",
                                "Afficher le titre et le résumé sur l'écran verrouillé",
                                "Tampilkan judul sesi dan ringkasan langkah di layar kunci",
                                "แสดงชื่อเซสชันและสรุปขั้นตอนบนหน้าจอล็อก",
                                "Mostra titolo della sessione e riepilogo nella schermata di blocco",
                                "Pokazuj tytuł sesji i podsumowanie kroku na ekranie blokady",
                                "عرض عنوان الجلسة وملخّص الخطوة على شاشة القفل",
                                "Показувати назву сесії та зведення кроку на екрані блокування",
                                "הצגת כותרת הפעלה וסיכום שלב במסך הנעילה",
                                "Papar tajuk sesi dan ringkasan langkah pada skrin kunci"
                            )
                        ),
                        Triple(
                            PreferencesManager.SUMMARY_VISIBILITY_LOCK_SCREEN_HIDDEN,
                            t20Alerts("仅锁屏隐藏（推荐）", "僅鎖定畫面隱藏（推薦）", "Hide on Lock Screen (Recommended)", "ロック画面のみ非表示（推奨）", "Kilit Ekranında Gizle (Önerilen)", "Ẩn trên màn hình khóa (Khuyên dùng)", "잠금 화면에서만 숨기기 (권장)", "Ocultar na Tela de Bloqueio (Recomendado)", "Скрывать на экране блокировки (рек.)", "Ocultar en pantalla de bloqueo (rec.)", "Auf Sperrbildschirm ausblenden (empf.)", "Masquer sur écran verrouillé (rec.)", "Sembunyikan di Layar Kunci (Disarankan)", "ซ่อนเฉพาะหน้าจอล็อก (แนะนำ)", "Nascondi su blocco schermo (cons.)", "Ukryj na ekranie blokady (zalec.)", "إخفاء على شاشة القفل (موصى به)", "Приховувати на екрані блокування (рек.)", "הסתר במסך הנעילה (מומלץ)", "Sembunyi pada Skrin Kunci (Disyorkan)"),
                            t20Alerts(
                                "锁屏仅显示通用进度，解锁后展示完整详情",
                                "鎖定畫面僅顯示通用進度，解鎖後顯示完整詳情",
                                "Redact details while locked; reveal after unlocking",
                                "ロック時は汎用表示、解除後に詳細を表示",
                                "Kilitliyken ayrıntıları gizle; kilit açılınca tam içeriği göster",
                                "Ẩn chi tiết khi khóa máy; hiển thị đầy đủ sau khi mở khóa",
                                "잠금 시 일반 진행만 표시하고 잠금 해제 후 상세 표시",
                                "Ocultar detalhes enquanto bloqueado; exibir ao desbloquear",
                                "Скрывать детали при блокировке; показывать после разблокировки",
                                "Ocultar detalles con pantalla bloqueada; mostrar al desbloquear",
                                "Details im gesperrten Zustand verbergen; nach Entsperren anzeigen",
                                "Masquer les détails quand verrouillé ; afficher après déverrouillage",
                                "Sembunyikan detail saat terkunci; tampilkan setelah dibuka",
                                "ซ่อนรายละเอียดขณะล็อกหน้าจอ และแสดงเต็มหลังปลดล็อก",
                                "Oscura i dettagli a schermo bloccato; mostra dopo lo sblocco",
                                "Ukryj szczegóły przy blokadzie; pokaż po odblokowaniu",
                                "إخفاء التفاصيل أثناء القفل وإظهارها بعد فتح القفل",
                                "Приховувати деталі під час блокування та показувати після розблокування",
                                "הסתרת פרטים במצב נעול; חשיפה לאחר ביטול נעילה",
                                "Sembunyi butiran semasa dikunci; dedahkan selepas dibuka kunci"
                            )
                        ),
                        Triple(
                            PreferencesManager.SUMMARY_VISIBILITY_NEVER,
                            t20Alerts("始终隐藏摘要", "始終隱藏摘要", "Always Hide Summary", "常に概要を非表示", "Özeti Her Zaman Gizle", "Luôn ẩn tóm tắt", "항상 요약 숨기기", "Sempre Ocultar Resumo", "Всегда скрывать сводку", "Ocultar resumen siempre", "Zusammenfassung immer ausblenden", "Toujours masquer le résumé", "Selalu Sembunyikan Ringkasan", "ซ่อนสรุปเสมอ", "Nascondi sempre il riepilogo", "Zawsze ukrywaj podsumowanie", "إخفاء الملخّص دائماً", "Завжди приховувати зведення", "הסתר סיכום תמיד", "Sentiasa Sembunyi Ringkasan"),
                            t20Alerts(
                                "通知栏始终仅显示「Multigravity」与通用状态",
                                "通知列始終僅顯示「Multigravity」與通用狀態",
                                "Always mask title and snippet in notifications",
                                "通知欄でも常に汎用ステータスのみ表示",
                                "Bildirimlerde başlık ve özetleri her zaman gizle",
                                "Luôn ẩn tiêu đề và tóm tắt trong thông báo",
                                "알림에 항상 제목과 요약을 숨기고 일반 상태만 표시",
                                "Sempre ocultar títulos e trechos nas notificações",
                                "Всегда скрывать заголовки и фрагменты в уведомлениях",
                                "Ocultar siempre títulos y fragmentos en las notificaciones",
                                "Titel und Auszüge in Benachrichtigungen immer verbergen",
                                "Toujours masquer le titre et les extraits dans les notifications",
                                "Selalu sembunyikan judul dan cuplikan di notifikasi",
                                "ซ่อนชื่อและข้อความย่อในการแจ้งเตือนเสมอ",
                                "Oscura sempre titoli ed estratti nelle notifiche",
                                "Zawsze ukrywaj tytuły i fragmenty w powiadomieniach",
                                "إخفاء العنوان والمقتطف دائماً في الإشعارات",
                                "Завжди приховувати назви й фрагменти у сповіщеннях",
                                "הסתרה תמידית של כותרות וקטעים בהתראות",
                                "Sentiasa lindungi tajuk dan coretan dalam pemberitahuan"
                            )
                        )
                    )
                    privacyOptions.forEachIndexed { idx, (value, titleText, descText) ->
                        val selected = summaryVisibility == value
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable {
                                    haptic.light()
                                    prefs.liveActivitySummaryVisibility = value
                                    com.antigravity.mobile.data.service.LiveActivityNotificationManager
                                        .sharedInstanceOrNull()
                                        ?.refreshActiveActivitiesForDisplayPreference()
                                }
                                .padding(horizontal = 16.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(12.dp)
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = titleText,
                                    color = colors.textPrimary,
                                    fontSize = 15.sp,
                                    fontWeight = FontWeight.Medium
                                )
                                Text(
                                    text = descText,
                                    color = colors.textSecondary,
                                    fontSize = 12.sp,
                                    lineHeight = 16.sp
                                )
                            }
                            if (selected) {
                                Icon(
                                    imageVector = Icons.Default.Check,
                                    contentDescription = null,
                                    tint = colors.accentBlue,
                                    modifier = Modifier.size(18.dp)
                                )
                            }
                        }
                        if (idx < privacyOptions.lastIndex) {
                            HorizontalDivider(
                                color = colors.separator.copy(alpha = 0.35f),
                                thickness = 0.5.dp,
                                modifier = Modifier.padding(start = 16.dp)
                            )
                        }
                    }
                }
            }

            SettingsSection(
                title = "快捷操作按钮".loc,
                footer = "关闭后，实时活动通知与胶囊将不显示对应按钮也无法快捷操作，点击通知直接进入会话。".loc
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
                            .padding(horizontal = 16.dp, vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "显示停止按钮".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f).padding(end = 12.dp)
                        )
                        Switch(
                            checked = showStopButton,
                            onCheckedChange = { enabled ->
                                haptic.light()
                                prefs.liveActivityShowStopButton = enabled
                                com.antigravity.mobile.data.service.LiveActivityNotificationManager
                                    .sharedInstanceOrNull()
                                    ?.refreshActiveActivitiesForDisplayPreference()
                            },
                            colors = SwitchDefaults.colors(
                                checkedThumbColor = Color.White,
                                checkedTrackColor = colors.accentIndigo
                            )
                        )
                    }
                    HorizontalDivider(
                        color = colors.separator.copy(alpha = 0.35f),
                        thickness = 0.5.dp,
                        modifier = Modifier.padding(start = 16.dp)
                    )
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "显示审批按钮".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f).padding(end = 12.dp)
                        )
                        Switch(
                            checked = showApprovalButtons,
                            onCheckedChange = { enabled ->
                                haptic.light()
                                prefs.liveActivityShowApprovalButtons = enabled
                                com.antigravity.mobile.data.service.LiveActivityNotificationManager
                                    .sharedInstanceOrNull()
                                    ?.refreshActiveActivitiesForDisplayPreference()
                            },
                            colors = SwitchDefaults.colors(
                                checkedThumbColor = Color.White,
                                checkedTrackColor = colors.accentIndigo
                            )
                        )
                    }
                }
            }
        }
    }
}

@Composable
internal fun NotificationAlertsSubpageContent(
    prefs: PreferencesManager,
    alertPrefs: ApiClient.AlertPreferencesPayload,
    syncError: String?,
    isPaired: Boolean,
    pushChannels: List<ExternalPushChannel>,
    pushChannelsSupported: Boolean,
    pushChannelsLoadedOnce: Boolean,
    onToggle: (String, Boolean) -> Unit,
    onUpdateDesktopIdle: (Int) -> Unit,
    onOpenDesktopApprovalStrategy: () -> Unit,
    onUpdateQuietHours: (enabled: Boolean?, start: String?, end: String?, allow: String?) -> Unit,
    onOpenExternalPushChannels: () -> Unit,
    aiAssistPrefs: com.antigravity.mobile.data.service.AIAssistPrefsPayload = com.antigravity.mobile.data.service.AIAssistPrefsPayload(),
    onPatchAutoCompact: ((com.antigravity.mobile.data.service.AIAssistPrefsPayload, kotlinx.serialization.json.JsonObject) -> Unit)? = null
) {
    val context = LocalContext.current
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val stallMins = if (alertPrefs.stallMinutes > 0) alertPrefs.stallMinutes else 8
    val isDemo = DemoGateway.isEnabled
    val showDesktopMuteSection = isDemo || alertPrefs.supportsDesktopActiveMute
    val supportsDelayPicker = isDemo || alertPrefs.supportsDesktopApprovalDelay
    val isDesktopMuteHostUnsupported = !isDemo && !alertPrefs.isDesktopPresenceSupported
    val effectiveDesktopIdleSeconds = if (alertPrefs.desktopIdleSeconds > 0) alertPrefs.desktopIdleSeconds else 60
    val presetDesktopIdleSeconds = listOf(30, 60, 120, 300, 600)
    val desktopIdleOptions = remember(effectiveDesktopIdleSeconds) {
        if (presetDesktopIdleSeconds.contains(effectiveDesktopIdleSeconds)) {
            presetDesktopIdleSeconds
        } else {
            (presetDesktopIdleSeconds + effectiveDesktopIdleSeconds).sorted()
        }
    }
    var showDesktopIdleMenu by remember { mutableStateOf(false) }
    var showQuietAllowMenu by remember { mutableStateOf(false) }
    var showAutoCompactDialog by remember { mutableStateOf(false) }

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
    ): String = t20Alerts(zh, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms)

    val showTaskApprovalToggle = !isPaired || DemoGateway.isEnabled || alertPrefs.supportsTaskApproval
    val showSplitTaskErrorToggle = !isPaired || DemoGateway.isEnabled || alertPrefs.supportsTaskError

    val taskSectionFooter = if (showTaskApprovalToggle && !alertPrefs.taskApproval) {
        t20(
            "已关闭审批与提问提醒，Agent 等待授权或提问时不会推送通知，请留意会话进度避免长时间挂起。",
            "已關閉審核與提問提醒，Agent 等待授權或提問時不會推播通知，請留意對話進度避免長時間掛起。",
            "Approval and question alerts are off. You won't be notified when an agent waits for permission or input.",
            "承認と質問の通知はオフです。Agent が許可や入力を待っていても通知されないため、進行状況にご注意ください。",
            "Onay ve soru bildirimleri kapalı. Ajan izin veya yanıt beklerken bildirim gönderilmez.",
            "Đã tắt thông báo phê duyệt và câu hỏi. Bạn sẽ không nhận thông báo khi Agent chờ cấp quyền hoặc phản hồi.",
            "승인 및 질문 알림이 꺼져 있습니다. 에이전트가 권한이나 답변을 기다려도 푸시 알림이 오지 않습니다.",
            "Alertas de aprovação e perguntas estão desativados. Você não será notificado quando o agente aguardar permissão ou resposta.",
            "Уведомления об одобрениях и вопросах выключены. Вы не получите оповещение, когда агент ждёт подтверждения или ответа.",
            "Las alertas de aprobaciones y preguntas están desactivadas. No recibirás avisos cuando el agente espere permiso o respuesta.",
            "Freigabe- und Fragen-Benachrichtigungen sind aus. Du wirst nicht benachrichtigt, wenn der Agent auf Bestätigung oder Eingabe wartet.",
            "Les alertes d'approbation et de questions sont désactivées. Vous ne serez pas notifié lorsque l'agent attend une autorisation ou une réponse.",
            "Notifikasi persetujuan dan pertanyaan dimatikan. Anda tidak akan diberi tahu saat agen menunggu izin atau jawaban.",
            "ปิดการแจ้งเตือนการอนุมัติและคำถามแล้ว ระบบจะไม่แจ้งเตือนเมื่อเอเจนต์รอสิทธิ์หรือคำตอบ",
            "Gli avvisi di approvazione e domande sono disattivati. Non riceverai notifiche quando l'agente attende conferma o risposta.",
            "Powiadomienia o zatwierdzeniach i pytaniach są wyłączone. Nie otrzymasz alertu, gdy agent czeka na zgodę lub odpowiedź.",
            "تم إيقاف تنبيهات الموافقات والأسئلة. لن يصلك إشعار عندما ينتظر الوكيل الإذن أو الإجابة.",
            "Сповіщення про схвалення та питання вимкнено. Ви не отримаєте повідомлення, коли агент чекатиме на дозвіл або відповідь.",
            "התראות אישורים ושאלות כבויות. לא תקבל התראה כשהסוכן ממתין להרשאה או לתשובה.",
            "Amaran kelulusan dan soalan dimatikan. Anda tidak akan diberitahu apabila ejen menunggu kebenaran atau jawapan."
        )
    } else if (alertPrefs.desktopActiveMute && alertPrefs.desktopActiveMuteApprovals) {
        if (supportsDelayPicker && alertPrefs.desktopApprovalDelaySeconds > 0) {
            val summary = desktopApprovalDelaySummary20(alertPrefs.desktopApprovalDelaySeconds)
            t20(
                "已开启在席待审批延时补推（$summary），Antigravity 在前台时暂缓，超时未批或离席自动补推。",
                "已開啟在席待審核延時補推（$summary），Antigravity 在前景時暫緩，逾時未審或離席自動補推。",
                "Delayed approval fallback ($summary) is active: defers while Antigravity is in front and pushes on timeout or when you step away.",
                "在席時の承認遅延再送（$summary）が有効です。Antigravity 最前面時は保留し、タイムアウトや離席時に自動通知します。",
                "Gecikmeli onay bildirimi ($summary) açık: Antigravity öndeyken ertelenir, süre dolunca veya ayrılınca otomatik gönderilir.",
                "Đang bật gửi bù phê duyệt ($summary): tạm hoãn khi Antigravity ở nền trước, tự gửi bù khi quá giờ hoặc rời máy.",
                "승인 지연 재알림($summary)이 켜져 있습니다. Antigravity 전면 시 보류되며 시간 초과나 자리 비움 시 자동 전송됩니다.",
                "Reenvio atrasado de aprovações ($summary) ativo: adia com Antigravity em primeiro plano e notifica no tempo limite ou ao sair.",
                "Включена отложенная досылка одобрений ($summary): ждёт, пока Antigravity в фокусе, и отправляет по таймеру или при уходе.",
                "Reenvío diferido de aprobaciones ($summary) activo: pospone con Antigravity en primer plano y avisa al vencer o al ausentarte.",
                "Verzögertes Nachsenden für Freigaben ($summary) aktiv: pausiert mit Antigravity im Vordergrund und sendet bei Zeitablauf oder Abwesenheit.",
                "Relance différée des approbations ($summary) active : diffère si Antigravity est au premier plan et notifie après délai ou en absence.",
                "Notifikasi susulan persetujuan ($summary) aktif: tunda saat Antigravity di depan, kirim otomatis saat waktu habis atau pergi.",
                "เปิดการแจ้งเตือนอนุมัติซ้ำแบบหน่วงเวลา ($summary) อยู่ จะชะลอเมื่อ Antigravity อยู่ด้านหน้าและแจ้งเตือนเมื่อครบเวลาหรือลุกออกจากเครื่อง",
                "Notifica ritardata delle approvazioni attiva ($summary): sospende quando Antigravity è in primo piano e invia allo scadere o se ti allontani.",
                "Opóźnione powiadomienia o zatwierdzeniach ($summary) aktywne: wstrzymuje, gdy Antigravity jest na pierwszym planie, i wysyła po czasie lub po odejściu.",
                "الإشعار الاحتياطي المؤجّل للموافقات ($summary) مفعّل: يؤجّل التنبيه أثناء وجود Antigravity في المقدّمة ويرسله عند انتهاء المهلة أو مغادرتك.",
                "Увімкнено відкладене надсилання схвалень ($summary): чекає, поки Antigravity на передньому плані, і надсилає за таймером або коли ви відходите.",
                "התראת גיבוי מושהית לאישורים ($summary) פעילה: משהה כש-Antigravity בחזית ושולחת עם תום הזמן או כשאתה מתרחק.",
                "Pemberitahuan sandaran kelulusan tertunda ($summary) aktif: ditangguhkan semasa Antigravity di hadapan dan dihantar apabila tamat masa atau anda beredar."
            )
        } else {
            t20(
                "已开启「待审批也一起静默」，人在电脑前时审批与提问也会暂停推送，锁屏或离席后自动恢复。",
                "已開啟「待審核也一起靜音」，人在電腦前時審核與提問也會暫停推播，鎖定或離席後自動恢復。",
                "Approval muting is active: approvals and questions pause while you are at your desk and resume after locking or stepping away.",
                "「承認通知もミュート」がオンです。PC操作中は承認・質問の通知も一時停止し、ロックや離席で自動再開します。",
                "Onayları da sessize alma açık: bilgisayar başındayken onay ve sorular da duraklar, kilitte veya ayrılınca devam eder.",
                "Đã bật tắt tiếng cả phê duyệt: thông báo phê duyệt và câu hỏi sẽ tạm dừng khi bạn ngồi máy và tự bật lại khi khóa/rời máy.",
                "승인 알림 음소거가 켜져 있어 컴퓨터 사용 중에는 승인·질문 알림도 일시 중지되며 잠금·자리 비움 후 자동 재개돼요.",
                "Silenciamento de aprovações ativo: aprovações e perguntas pausam enquanto você está no PC e retornam ao bloquear ou sair.",
                "Заглушение одобрений включено: запросы и вопросы на паузе, пока вы за ПК, и вернутся после блокировки или ухода.",
                "El silencio de aprobaciones está activo: se pausan mientras estás en el equipo y se reanudan al bloquear o ausentarte.",
                "Freigabe-Stummschaltung aktiv: Anfragen pausieren am Desktop und setzen sich nach Sperren oder Abwesenheit fort.",
                "Mise en sourdine des approbations active : elles sont suspendues au bureau et reprennent au verrouillage ou en absence.",
                "Senyapkan persetujuan aktif: persetujuan & pertanyaan dijeda saat di komputer dan aktif kembali saat terkunci atau pergi.",
                "เปิดปิดเสียงคำขออนุมัติอยู่ การแจ้งเตือนคำขอและคำถามจะหยุดชั่วคราวขณะอยู่หน้าคอม และกลับมาเมื่อล็อกจอหรือไม่อยู่",
                "Silenziamento approvazioni attivo: approvazioni e domande restano in pausa alla scrivania e riprendono al blocco o in assenza.",
                "Wyciszanie zatwierdzeń aktywne: zatwierdzenia i pytania są wstrzymywane przy biurku i wznawiane po zablokowaniu lub odejściu.",
                "كتم الموافقات مفعّل: تتوقف إشعارات الموافقات والأسئلة مؤقتاً أثناء وجودك أمام الحاسوب وتُستأنف عند القفل أو المغادرة.",
                "Вимкнення звуку схвалень активне: запити й питання призупиняються за ПК і відновлюються після блокування або відсутності.",
                "השתקת אישורים פעילה: אישורים ושאלות מושהים כשאתה ליד המחשב וחוזרים לאחר נעילה או התרחקות.",
                "Redaman kelulusan aktif: kelulusan dan soalan dijeda semasa anda di komputer dan disambung semula apabila dikunci atau anda beredar."
            )
        }
    } else if (showTaskApprovalToggle && showSplitTaskErrorToggle) {
        t20(
            "可按需关闭「任务完成」，仅在需要审批、提问或任务失败时接收推送。",
            "可按需關閉「任務完成」，僅在需要審核、提問或任務失敗時接收推播。",
            "Turn off Task Completed to receive alerts only when approvals, questions, or errors need your attention.",
            "「タスク完了」をオフにすると、承認・質問・失敗時のみ通知を受け取れます。",
            "Yalnızca onay, soru veya hata durumlarında bildirim almak için Görev Tamamlandı seçeneğini kapatabilirsiniz.",
            "Tắt Hoàn tất tác vụ để chỉ nhận thông báo khi cần phê duyệt, trả lời câu hỏi hoặc có lỗi.",
            "'작업 완료'를 끄면 승인·질문 또는 오류 발생 시에만 푸시 알림을 받을 수 있습니다.",
            "Desative Tarefa Concluída para receber alertas apenas quando aprovações, perguntas ou erros exigirem sua atenção.",
            "Отключите «Задача завершена», чтобы получать уведомления только об одобрениях, вопросах и ошибках.",
            "Desactiva Tarea completada para recibir avisos solo cuando haya aprobaciones, preguntas o errores.",
            "Deaktiviere „Aufgabe abgeschlossen“, um nur bei Freigaben, Fragen oder Fehlern benachrichtigt zu werden.",
            "Désactivez Tâche terminée pour ne recevoir d'alertes qu'en cas d'approbation, de question ou d'erreur.",
            "Matikan Tugas Selesai untuk hanya menerima notifikasi saat ada persetujuan, pertanyaan, atau error.",
            "ปิด \"งานเสร็จสิ้น\" เพื่อรับการแจ้งเตือนเฉพาะเมื่อต้องอนุมัติ ตอบคำถาม หรือเกิดข้อผิดพลาด",
            "Disattiva Attività completata per ricevere avvisi solo in caso di approvazioni, domande o errori.",
            "Wyłącz Zadanie ukończone, aby otrzymywać powiadomienia tylko o zatwierdzeniach, pytaniach lub błędach.",
            "أوقف «اكتمال المهمة» لتلقّي التنبيهات فقط عند الموافقات أو الأسئلة أو الأخطاء.",
            "Вимкніть «Завдання завершено», щоб отримувати сповіщення лише про схвалення, питання або помилки.",
            "כבו את \"משימה הושלמה\" כדי לקבל התראות רק כשנדרש אישור, תשובה או כשמתרחשת שגיאה.",
            "Matikan Tugasan Selesai untuk menerima pemberitahuan hanya bagi kelulusan, soalan atau ralat."
        )
    } else {
        t20(
            "审批请求与 Agent 提问在通知开启时始终提醒，确保离席不漏批。",
            "審核請求與 Agent 提問在通知開啟時始終提醒，確保離席不漏審。",
            "Approval requests and agent questions always notify while notifications are enabled.",
            "承認リクエストと Agent からの質問は、通知がオンの間は常に通知されます。",
            "Bildirimler açıkken onay istekleri ve agent soruları her zaman bildirilir.",
            "Yêu cầu phê duyệt và câu hỏi từ Agent luôn được thông báo khi bật thông báo.",
            "알림이 켜져 있는 동안 승인 요청과 에이전트 질문은 항상 알림이 울립니다.",
            "Solicitações de aprovação e perguntas do agente sempre notificam enquanto as notificações estiverem ativas.",
            "Запросы на одобрение и вопросы агента всегда отправляют уведомления, пока уведомления включены.",
            "Las solicitudes de aprobación y preguntas del agente siempre notifican mientras las notificaciones estén activadas.",
            "Freigabeanfragen und Agenten-Fragen benachrichtigen immer, solange Benachrichtigungen aktiv sind.",
            "Les demandes d'approbation et questions de l'agent notifient toujours tant que les notifications sont activées.",
            "Permintaan persetujuan dan pertanyaan agen selalu memberi notifikasi saat notifikasi aktif.",
            "คำขออนุมัติและคำถามจากเอเจนต์จะแจ้งเตือนเสมอตราบใดที่เปิดการแจ้งเตือนไว้",
            "Le richieste di approvazione e le domande dell'agente inviano sempre notifiche quando sono attive.",
            "Prośby o zatwierdzenie i pytania agenta zawsze wysyłają powiadomienia, gdy są włączone.",
            "تُرسل طلبات الموافقة وأسئلة الوكيل إشعارات دائماً ما دامت الإشعارات مفعّلة.",
            "Запити на схвалення та питання агента завжди надсилають сповіщення, доки сповіщення увімкнено.",
            "בקשות אישור ושאלות סוכן תמיד מתריעות כל עוד ההתראות פעילות.",
            "Permintaan kelulusan dan soalan ejen sentiasa memberi pemberitahuan selagi pemberitahuan diaktifkan."
        )
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        SettingsSection(
            title = t20("任务与会话提醒", "任務與對話提醒", "Tasks & Sessions", "タスクとセッション", "Görevler ve Oturumlar", "Tác vụ & Phiên", "작업 및 세션", "Tarefas e Sessões", "Задачи и чаты", "Tareas y sesiones", "Aufgaben & Chats", "Tâches et sessions", "Tugas & Sesi", "งานและเซสชัน", "Attività e sessioni", "Zadania i sesje", "المهام والجلسات", "Завдання та сесії", "משימות והפעלות", "Tugasan & Sesi"),
            footer = taskSectionFooter
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                if (showTaskApprovalToggle) {
                    CompactSubpageToggleRow(
                        title = t20("审批与提问", "審核與提問", "Approvals & Questions", "承認と質問", "Onaylar ve Sorular", "Phê duyệt & Câu hỏi", "승인 및 질문", "Aprovações e Perguntas", "Одобрения и вопросы", "Aprobaciones y preguntas", "Freigaben & Fragen", "Approbations et questions", "Persetujuan & Pertanyaan", "การอนุมัติและคำถาม", "Approvazioni e domande", "Zatwierdzenia i pytania", "الموافقات والأسئلة", "Схвалення та питання", "אישורים ושאלות", "Kelulusan & Soalan"),
                        subtitle = t20(
                            "命令审批、方案确认或 Agent 提问时提醒",
                            "命令審核、方案確認或 Agent 提問時提醒",
                            "Notify on command approvals, plan reviews, or agent questions",
                            "コマンド承認、計画確認、または Agent からの質問時に通知",
                            "Komut onayları, plan incelemeleri veya ajan sorularında bildir",
                            "Thông báo khi cần phê duyệt lệnh, duyệt kế hoạch hoặc Agent đặt câu hỏi",
                            "명령 승인, 계획 확인 또는 에이전트 질문 시 알림",
                            "Notificar em aprovações de comando, revisões de plano ou perguntas do agente",
                            "Уведомлять о запросах на одобрение команд, планов и вопросах агента",
                            "Notificar en aprobaciones de comandos, revisión de planes o preguntas del agente",
                            "Bei Befehlsfreigaben, Planprüfungen oder Agenten-Fragen benachrichtigen",
                            "Notifier lors des approbations de commandes, validations de plan ou questions de l'agent",
                            "Beri tahu saat persetujuan perintah, tinjauan rencana, atau pertanyaan agen",
                            "แจ้งเตือนเมื่อต้องอนุมัติคำสั่ง ยืนยันแผน หรือเมื่อเอเจนต์ถามคำถาม",
                            "Avvisa per approvazioni comandi, revisioni piani o domande dell'agente",
                            "Powiadom o zatwierdzeniach poleceń, przeglądach planów i pytaniach agenta",
                            "التنبيه عند موافقات الأوامر أو مراجعة الخطط أو أسئلة الوكيل",
                            "Сповіщати про запити схвалення команд, планів і питання агента",
                            "התראה על אישורי פקודות, בדיקת תוכניות או שאלות מהסוכן",
                            "Beritahu untuk kelulusan arahan, semakan pelan atau soalan ejen"
                        ),
                        checked = alertPrefs.taskApproval,
                        enabled = true,
                        onCheckedChange = {
                            haptic.light()
                            onToggle("task_approval", it)
                        }
                    )
                    HorizontalDivider(
                        color = colors.separator.copy(alpha = 0.35f),
                        thickness = 0.5.dp,
                        modifier = Modifier.padding(start = 16.dp)
                    )
                }
                if (showSplitTaskErrorToggle) {
                    CompactSubpageToggleRow(
                        title = t20("任务完成", "任務完成", "Task Completed", "タスク完了", "Görev Tamamlandı", "Hoàn tất tác vụ", "작업 완료", "Tarefa Concluída", "Задача завершена", "Tarea completada", "Aufgabe abgeschlossen", "Tâche terminée", "Tugas Selesai", "งานเสร็จสิ้น", "Attività completata", "Zadanie ukończone", "اكتمال المهمة", "Завдання завершено", "משימה הושלמה", "Tugasan Selesai"),
                        subtitle = t20(
                            "任务正常执行完毕时提醒",
                            "任務正常執行完畢時提醒",
                            "Notify when a run finishes successfully",
                            "タスクが正常に完了したときに通知",
                            "Bir çalışma başarıyla tamamlandığında bildir",
                            "Thông báo khi tác vụ hoàn tất thành công",
                            "작업이 정상적으로 완료될 때 알림",
                            "Notificar quando uma execução terminar com sucesso",
                            "Уведомлять при успешном завершении задачи",
                            "Notificar cuando una ejecución termine correctamente",
                            "Benachrichtigen, wenn ein Lauf erfolgreich endet",
                            "Notifier lorsqu'une exécution se termine avec succès",
                            "Beri tahu saat tugas selesai dengan sukses",
                            "แจ้งเตือนเมื่องานเสร็จสมบูรณ์",
                            "Avvisa quando un'esecuzione termina correttamente",
                            "Powiadom, gdy przebieg zakończy się pomyślnie",
                            "التنبيه عند انتهاء التشغيل بنجاح",
                            "Сповіщати про успішне завершення запуску",
                            "התראה כאשר הרצה מסתיימת בהצלחה",
                            "Beritahu apabila tugasan selesai dengan jayanya"
                        ),
                        checked = alertPrefs.taskCompletion,
                        enabled = true,
                        onCheckedChange = {
                            haptic.light()
                            onToggle("task_completion", it)
                        }
                    )
                    HorizontalDivider(
                        color = colors.separator.copy(alpha = 0.35f),
                        thickness = 0.5.dp,
                        modifier = Modifier.padding(start = 16.dp)
                    )
                    CompactSubpageToggleRow(
                        title = t20("任务失败与异常", "任務失敗與異常", "Task Failed", "タスク失敗・エラー", "Görev Başarısız", "Tác vụ thất bại & lỗi", "작업 실패 및 오류", "Falha na Tarefa", "Сбой и ошибки задачи", "Fallo de tarea", "Aufgabe fehlgeschlagen", "Échec de tâche", "Tugas Gagal & Error", "งานล้มเหลวและข้อผิดพลาด", "Attività non riuscita", "Błąd zadania", "فشل المهمة والأخطاء", "Збій і помилки завдання", "כישלון ושגיאת משימה", "Tugasan Gagal & Ralat"),
                        subtitle = t20(
                            "任务执行失败或异常终止时提醒",
                            "任務執行失敗或異常終止時提醒",
                            "Notify when a run fails or stops with an error",
                            "タスクが失敗またはエラーで停止したときに通知",
                            "Bir çalışma başarısız olduğunda veya hatayla durduğunda bildir",
                            "Thông báo khi tác vụ thất bại hoặc dừng do lỗi",
                            "작업이 실패하거나 오류로 중단될 때 알림",
                            "Notificar quando uma execução falhar ou parar com erro",
                            "Уведомлять при сбое или аварийной остановке задачи",
                            "Notificar cuando una ejecución falle o se detenga con error",
                            "Benachrichtigen, wenn ein Lauf fehlschlägt oder mit Fehler stoppt",
                            "Notifier lorsqu'une exécution échoue ou s'arrête sur une erreur",
                            "Beri tahu saat tugas gagal atau berhenti karena error",
                            "แจ้งเตือนเมื่องานล้มเหลวหรือหยุดจากข้อผิดพลาด",
                            "Avvisa quando un'esecuzione fallisce o si arresta con un errore",
                            "Powiadom, gdy przebieg nie powiedzie się lub przerwie błędem",
                            "التنبيه عند فشل التشغيل أو توقّفه بسبب خطأ",
                            "Сповіщати про збій запуску або зупинку через помилку",
                            "התראה כאשר הרצה נכשלת או נעצרת עם שגיאה",
                            "Beritahu apabila tugasan gagal atau terhenti kerana ralat"
                        ),
                        checked = alertPrefs.taskError,
                        enabled = true,
                        onCheckedChange = {
                            haptic.light()
                            onToggle("task_error", it)
                        }
                    )
                } else {
                    CompactSubpageToggleRow(
                        title = t20("任务完成与失败", "任務完成與失敗", "Task Completed & Failed", "タスク完了・失敗", "Görev Tamamlandı / Başarısız", "Hoàn tất & Lỗi tác vụ", "작업 완료 및 실패", "Tarefa Concluída e Falha", "Завершение и сбои задач", "Tareas completadas y fallidas", "Abgeschlossen & Fehlgeschlagen", "Tâche terminée ou échouée", "Tugas Selesai & Gagal", "งานเสร็จสิ้นและล้มเหลว", "Attività completate o fallite", "Ukończone i nieudane zadania", "اكتمال المهام وفشلها", "Завершення та збої завдань", "השלמת משימות וכישלונות", "Tugasan Selesai & Gagal"),
                        subtitle = t20(
                            "任务执行完毕或异常终止时提醒",
                            "任務執行完畢或異常終止時提醒",
                            "Notify when a run finishes or stops with an error",
                            "タスク完了またはエラー停止時に通知",
                            "Bir çalışma bittiğinde veya hatayla durduğunda bildir",
                            "Thông báo khi tác vụ hoàn tất hoặc dừng do lỗi",
                            "작업이 완료되거나 오류로 중단될 때 알림",
                            "Notificar quando uma execução terminar ou parar com erro",
                            "Уведомлять при завершении или ошибке задачи",
                            "Notificar cuando una ejecución termine o falle con error",
                            "Benachrichtigen, wenn ein Lauf endet oder fehlschlägt",
                            "Notifier à la fin d'une tâche ou en cas d'erreur",
                            "Beri tahu saat tugas selesai atau berhenti karena error",
                            "แจ้งเตือนเมื่องานเสร็จสิ้นหรือหยุดจากข้อผิดพลาด",
                            "Avvisa al termine di un'esecuzione o in caso di errore",
                            "Powiadom, gdy przebieg zakończy się lub przerwie błędem",
                            "التنبيه عند انتهاء التشغيل أو توقّفه بسبب خطأ",
                            "Сповіщати про завершення запуску або зупинку через помилку",
                            "התראה כאשר הרצה מסתיימת או נעצרת עם שגיאה",
                            "Beritahu apabila tugasan selesai atau terhenti kerana ralat"
                        ),
                        checked = alertPrefs.taskCompletion,
                        enabled = true,
                        onCheckedChange = {
                            haptic.light()
                            onToggle("task_completion", it)
                        }
                    )
                }
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                CompactSubpageToggleRow(
                    title = t20("长任务疑似卡死", "長任務疑似卡住", "Stalled Long Task", "長時間タスクの停止検知", "Takılan Uzun Görev", "Tác vụ dài bị treo", "장시간 작업 지연 감지", "Tarefa Longa Travada", "Зависание долгой задачи", "Tarea larga detenida", "Stockende lange Aufgabe", "Tâche longue bloquée", "Tugas Panjang Macet", "งานยาวดูเหมือนค้าง", "Attività lunga bloccata", "Zawieszone długie zadanie", "توقّف مهمة طويلة", "Зависання довгого завдання", "משימה ארוכה תקועה", "Tugasan Panjang Tersekat"),
                    subtitle = t20(
                        "连续 $stallMins 分钟无新输出或步骤推进时提醒",
                        "連續 $stallMins 分鐘無新輸出或步驟推進時提醒",
                        "Notify after $stallMins min with no new output or step progress",
                        "$stallMins 分間新しい出力や進行がない場合に通知",
                        "$stallMins dk boyunca yeni çıktı veya adım ilerlemesi olmazsa bildir",
                        "Thông báo sau $stallMins phút không có đầu ra hoặc bước mới",
                        "${stallMins}분간 새 출력이나 진행이 없을 때 알림",
                        "Notificar após $stallMins min sem nova saída ou progresso",
                        "Уведомлять через $stallMins мин без нового вывода или прогресса",
                        "Notificar tras $stallMins min sin nueva salida ni progreso",
                        "Nach $stallMins Min. ohne neue Ausgabe oder Fortschritt melden",
                        "Notifier après $stallMins min sans nouvelle sortie ni progression",
                        "Beri tahu setelah $stallMins mnt tanpa output atau kemajuan baru",
                        "แจ้งเตือนเมื่อไม่มีผลลัพธ์หรือความคืบหน้าใหม่ครบ $stallMins นาที",
                        "Avvisa dopo $stallMins min senza nuovo output o avanzamento",
                        "Powiadom po $stallMins min bez nowego wyjścia ani postępu",
                        "التنبيه بعد ${L10n.arPlural(stallMins, "0 دقيقة", "دقيقة واحدة", "دقيقتين", "$stallMins دقائق", "$stallMins دقيقة", "$stallMins دقيقة")} دون مخرجات أو تقدّم جديد",
                        "Сповіщати через $stallMins хв без нового виводу чи прогресу",
                        "התראה לאחר ${L10n.hePlural(stallMins, "דקה אחת", "2 דקות", "$stallMins דקות")} ללא פלט או התקדמות חדשה",
                        "Beritahu selepas $stallMins min tanpa output atau kemajuan baharu"
                    ),
                    checked = alertPrefs.taskStall,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        onToggle("task_stall", it)
                    }
                )
                if (alertPrefs.isCacheMissLive) {
                    HorizontalDivider(
                        color = colors.separator.copy(alpha = 0.35f),
                        thickness = 0.5.dp,
                        modifier = Modifier.padding(start = 16.dp)
                    )
                    CompactSubpageToggleRow(
                        title = t20("缓存连续未命中", "快取連續未命中", "Repeated Cache Misses", "キャッシュ連続ミス", "Ardışık Önbellek Iskaları", "Trượt bộ đệm liên tiếp", "연속 캐시 미스", "Falhas Repetidas de Cache", "Повторные промахи кэша", "Fallos repetidos de caché", "Wiederholte Cache-Misses", "Défauts de cache répétés", "Cache Miss Berulang", "พลาดแคชต่อเนื่อง", "Mancati hit cache ripetuti", "Powtarzające się braki cache", "إخفاقات متكررة في التخزين المؤقت", "Повторні промахи кешу", "החמצות מטמון חוזרות", "Kegagalan Cache Berulang"),
                        subtitle = t20(
                            "长任务连续 3 步大上下文未命中缓存时提醒",
                            "長任務連續 3 步大上下文未命中快取時提醒",
                            "Notify after 3 consecutive large-context cache misses",
                            "大コンテキストで3ステップ連続キャッシュ未命中時に通知",
                            "Art arda 3 büyük bağlam önbellek ıskasında bildir",
                            "Thông báo sau 3 lần trượt bộ đệm ngữ cảnh lớn liên tiếp",
                            "큰 컨텍스트에서 3단계 연속 캐시 미스 시 알림",
                            "Notificar após 3 falhas consecutivas de cache em contexto grande",
                            "Уведомлять после 3 промахов кэша подряд при большом контексте",
                            "Notificar tras 3 fallos consecutivos de caché en contexto grande",
                            "Nach 3 Cache-Misses in Folge bei großem Kontext melden",
                            "Notifier après 3 défauts de cache consécutifs sur un grand contexte",
                            "Beri tahu setelah 3 cache miss beruntun pada konteks besar",
                            "แจ้งเตือนเมื่อพลาดแคช 3 ขั้นตอนติดกันในบริบทขนาดใหญ่",
                            "Avvisa dopo 3 mancati hit cache consecutivi su contesti ampi",
                            "Powiadom po 3 kolejnych brakach cache przy dużym kontekście",
                            "التنبيه بعد 3 إخفاقات متتالية في ذاكرة التخزين المؤقت بسياق كبير",
                            "Сповіщати після 3 промахів кешу поспіль за великого контексту",
                            "התראה לאחר 3 החמצות מטמון רצופות בהקשר גדול",
                            "Beritahu selepas 3 kegagalan cache berturut-turut pada konteks besar"
                        ),
                        checked = alertPrefs.cacheMiss,
                        enabled = true,
                        onCheckedChange = {
                            haptic.light()
                            onToggle("cache_miss", it)
                        }
                    )
                }
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                val autoCompactClickable = isPaired && !isDemo && onPatchAutoCompact != null
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .alpha(if (autoCompactClickable) 1f else 0.5f)
                        .clickable(enabled = autoCompactClickable) {
                            haptic.light()
                            showAutoCompactDialog = true
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Column(
                        modifier = Modifier.weight(1f).padding(end = 8.dp),
                        verticalArrangement = Arrangement.spacedBy(3.dp)
                    ) {
                        Text(
                            text = "上下文压缩建议".loc,
                            color = colors.textPrimary,
                            fontSize = 14.5.sp,
                            fontWeight = FontWeight.Medium
                        )
                        Text(
                            text = "上下文达阈值或闲置冷却时提醒，点击配置模式与阈值".loc,
                            color = colors.textMuted,
                            fontSize = 11.5.sp
                        )
                        Text(
                            text = formatAutoCompactSummary(aiAssistPrefs),
                            color = colors.accentIndigo,
                            fontSize = 12.5.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(18.dp)
                    )
                }
            }
        }

        SettingsSection(
            title = t20("额度与配额提醒", "額度與用量提醒", "Quota & Usage Alerts", "クォータと使用量", "Kota ve Kullanım Uyarıları", "Cảnh báo hạn mức & sử dụng", "할당량 및 사용량 알림", "Alertas de Cota e Uso", "Квота и расход", "Alertas de cuota y uso", "Kontingent & Verbrauch", "Alertes quota et usage", "Peringatan Kuota & Pakai", "แจ้งเตือนโควตาและการใช้", "Avvisi quota e utilizzo", "Alerty limitów i użycia", "تنبيهات الحصة والاستخدام", "Сповіщення про квоту та витрати", "התראות מכסה ושימוש", "Amaran Kuota & Penggunaan"),
            footer = syncError ?: if (!isPaired) {
                t20(
                    "配对网关后修改的开关将实时同步并生效。",
                    "配對閘道後修改的開關將即時同步並生效。",
                    "Pair with a gateway to sync alert settings live.",
                    "ペアリング後に設定がゲートウェイへ即時同期されます。",
                    "Uyarı ayarlarını canlı eşitlemek için bir ağ geçidiyle eşleştirin.",
                    "Ghép nối với Gateway để đồng bộ trực tiếp cài đặt cảnh báo.",
                    "게이트웨이와 페어링하면 알림 설정이 실시간 동기화돼요.",
                    "Pareie com um gateway para sincronizar os alertas em tempo real.",
                    "Подключите шлюз для синхронизации настроек уведомлений в реальном времени.",
                    "Vincula un gateway para sincronizar las alertas en tiempo real.",
                    "Mit einem Gateway koppeln, um Hinweistypen live zu synchronisieren.",
                    "Associez un gateway pour synchroniser les alertes en direct.",
                    "Pasangkan dengan gateway untuk menyinkronkan peringatan secara langsung.",
                    "จับคู่กับเกตเวย์เพื่อซิงก์การตั้งค่าการแจ้งเตือนแบบเรียลไทม์",
                    "Abbina un gateway per sincronizzare gli avvisi in tempo reale.",
                    "Sparuj z bramką, aby synchronizować ustawienia alertów na żywo.",
                    "اقرن ببوابة لمزامنة إعدادات التنبيهات فورياً.",
                    "Підключіть шлюз для синхронізації налаштувань сповіщень у реальному часі.",
                    "צמד ל-Gateway כדי לסנכרן את הגדרות ההתראות בזמן אמת.",
                    "Gandingkan dengan get laluan untuk menyegerakkan tetapan amaran secara langsung."
                )
            } else {
                t20(
                    "开关实时同步至本机网关并跨设备生效。",
                    "開關即時同步至本機閘道並跨裝置生效。",
                    "Toggles sync live to your local gateway across paired devices.",
                    "設定はローカルゲートウェイへ即時同期され、全端末に反映されます。",
                    "Anahtarlar yerel ağ geçidinize anlık eşitlenir ve tüm cihazlarda geçerli olur.",
                    "Công tắc đồng bộ trực tiếp tới Gateway cục bộ và áp dụng trên mọi thiết bị.",
                    "스위치는 로컬 게이트웨이에 실시간 동기화되어 모든 기기에 적용돼요.",
                    "As opções sincronizam ao vivo com seu gateway local em todos os dispositivos.",
                    "Переключатели синхронизируются с локальным шлюзом и действуют на всех устройствах.",
                    "Los interruptores se sincronizan en vivo con tu gateway local en todos los dispositivos.",
                    "Schalter werden live mit deinem lokalen Gateway auf allen Geräten synchronisiert.",
                    "Les réglages se synchronisent en direct sur votre gateway local et vos appareils.",
                    "Pengaturan disinkronkan langsung ke gateway lokal di semua perangkat terpasang.",
                    "สวิตช์จะซิงก์ไปยังเกตเวย์ในเครื่องและมีผลกับทุกอุปกรณ์ที่จับคู่ทันที",
                    "Le opzioni si sincronizzano in tempo reale sul gateway locale e su tutti i dispositivi abbinati.",
                    "Przełączniki synchronizują się na żywo z lokalną bramką na wszystkich sparowanych urządzeniach.",
                    "تتزامن المفاتيح فورياً مع البوابة المحلية عبر جميع الأجهزة المقترنة.",
                    "Перемикачі синхронізуються наживо з локальним шлюзом на всіх підключених пристроях.",
                    "המתגים מסתנכרנים בזמן אמת ל-Gateway המקומי בכל המכשירים המצומדים.",
                    "Suis disegerakkan secara langsung ke get laluan tempatan merentas semua peranti berganding."
                )
            }
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                CompactSubpageToggleRow(
                    title = t20("低额度预警", "低額度預警", "Low Quota Warning", "残量低下アラート", "Düşük Kota Uyarısı", "Cảnh báo hạn mức thấp", "할당량 부족 경고", "Aviso de Cota Baixa", "Низкая квота", "Aviso de cuota baja", "Niedriges Kontingent", "Alerte quota bas", "Peringatan Kuota Rendah", "เตือนโควตาใกล้หมด", "Avviso quota bassa", "Ostrzeżenie o niskim limicie", "تحذير انخفاض الحصة", "Попередження про низьку квоту", "אזהרת מכסה נמוכה", "Amaran Kuota Rendah"),
                    subtitle = t20(
                        "任一额度池降至 20% 或 5% 以下时提醒",
                        "任一額度池降至 20% 或 5% 以下時提醒",
                        "Notify when any quota bucket drops below 20% or 5%",
                        "いずれかのクォータ残量が 20% または 5% 未満で通知",
                        "Herhangi bir kota havuzu %20 veya %5 altına düştüğünde bildir",
                        "Thông báo khi bất kỳ hạn mức nào giảm dưới 20% hoặc 5%",
                        "할당량 풀이 20% 또는 5% 미만으로 떨어질 때 알림",
                        "Notificar quando qualquer cota cair abaixo de 20% ou 5%",
                        "Уведомлять при падении любой квоты ниже 20% или 5%",
                        "Notificar cuando cualquier cuota baje del 20% o 5%",
                        "Melden, wenn ein Kontingent unter 20% oder 5% fällt",
                        "Notifier quand un quota passe sous 20\u00A0% ou 5\u00A0%",
                        "Beri tahu saat kuota mana pun turun di bawah 20% atau 5%",
                        "แจ้งเตือนเมื่อโควตากลุ่มใดลดต่ำกว่า 20% หรือ 5%",
                        "Avvisa quando una quota scende sotto il 20% o il 5%",
                        "Powiadom, gdy dowolny limit spadnie poniżej 20% lub 5%",
                        "التنبيه عند انخفاض أي حصة إلى أقل من 20% أو 5%",
                        "Сповіщати, коли будь-яка квота падає нижче 20% або 5%",
                        "התראה כשמאגר מכסה כלשהו יורד מתחת ל-20% או 5%",
                        "Beritahu apabila mana-mana kumpulan kuota jatuh bawah 20% atau 5%"
                    ),
                    checked = alertPrefs.quotaLow,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        onToggle("quota_low", it)
                    }
                )
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                CompactSubpageToggleRow(
                    title = t20("额度提前重置提醒", "額度提前重設提醒", "Bonus Quota Reset", "クォータ早期リセット通知", "Erken Kota Yenileme", "Đặt lại hạn mức sớm", "할당량 조기 초기화 알림", "Renovação Antecipada de Cota", "Досрочный сброс квоты", "Reinicio anticipado de cuota", "Vorzeitiger Kontingent-Reset", "Réinitialisation anticipée", "Reset Kuota Lebih Awal", "เตือนรีเซ็ตโควตาก่อนกำหนด", "Ripristino anticipato quota", "Wcześniejszy reset limitu", "إعادة تعيين مبكّرة للحصة", "Дострокове оновлення квоти", "איפוס מכסה מוקדם", "Set Semula Kuota Awal"),
                    subtitle = t20(
                        "检测到官方非周期提前回满额度时提醒",
                        "偵測到官方非週期提前回滿額度時提醒",
                        "Notify when an unexpected early quota refill is detected",
                        "周期外の公式クォータ回復を検知した際に通知",
                        "Dönem dışı erken kota yenilenmesi algılandığında bildir",
                        "Thông báo khi phát hiện hạn mức được nạp đầy sớm ngoài chu kỳ",
                        "주기 외 조기 할당량 복원이 감지될 때 알림",
                        "Notificar ao detectar recarga antecipada inesperada da cota",
                        "Уведомлять при внеплановом досрочном пополнении квоты",
                        "Notificar al detectar una recarga anticipada inesperada de cuota",
                        "Melden, wenn eine unerwartete vorzeitige Auffüllung erkannt wird",
                        "Notifier lors d'un rechargement anticipé imprévu du quota",
                        "Beri tahu saat terdeteksi pengisian ulang kuota lebih awal",
                        "แจ้งเตือนเมื่อตรวจพบว่าโควตาถูกเติมเต็มก่อนรอบปกติ",
                        "Avvisa se viene rilevata una ricarica anticipata imprevista",
                        "Powiadom po wykryciu nieoczekiwanego wcześniejszego odnowienia limitu",
                        "التنبيه عند رصد إعادة تعبئة مبكّرة غير متوقّعة للحصة",
                        "Сповіщати при виявленні позапланового дострокового поповнення квоти",
                        "התראה בעת זיהוי מילוי מכסה מוקדם בלתי צפוי",
                        "Beritahu apabila isian semula kuota awal di luar jangkaan dikesan"
                    ),
                    checked = alertPrefs.quotaBonusReset,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        onToggle("quota_bonus_reset", it)
                    }
                )
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                CompactSubpageToggleRow(
                    title = t20("异常骤降与静默扣额", "異常驟降與靜默扣額", "Rapid Drop & Idle Drain", "急激な減少・アイドル消費", "Ani Düşüş ve Boşta Tüketim", "Giảm đột ngột & Hao ngầm", "급격한 감소 및 유휴 소진", "Queda Rápida e Consumo Ocioso", "Резкое падение и фоновый расход", "Caída rápida y consumo inactivo", "Starker Abfall & Leerlauf-Verbrauch", "Chute brusque et consommation au repos", "Penurunan Drastis & Pemakaian Senyap", "โควตาลดฮวบหรือหายขณะว่าง", "Calo rapido e consumo inattivo", "Nagły spadek i zużycie w spoczynku", "هبوط مفاجئ واستهلاك خامل", "Різке падіння та фонова витрата", "ירידה חדה וצריכה במנוחה", "Kejatuhan Mendadak & Penggunaan Melahu"),
                    subtitle = t20(
                        "短时骤降或无活跃会话却发生扣额时提醒",
                        "短時驟降或無活躍對話卻發生扣額時提醒",
                        "Notify on sudden quota drops or drain while idle",
                        "短時間の急減やアイドル中の消費を検知した際に通知",
                        "Ani kota düşüşünde veya boşta tüketim algılandığında bildir",
                        "Thông báo khi hạn mức tụt đột ngột hoặc hao hụt lúc nhàn rỗi",
                        "단시간 급감 또는 유휴 중 할당량 소진 감지 시 알림",
                        "Notificar quedas bruscas ou consumo de cota em ociosidade",
                        "Уведомлять о резком снижении квоты или расходе в простое",
                        "Notificar caídas bruscas de cuota o consumo en inactividad",
                        "Bei plötzlichem Abfall oder Verbrauch im Leerlauf melden",
                        "Notifier en cas de chute soudaine ou de consommation sans session active",
                        "Beri tahu saat kuota turun mendadak atau berkurang tanpa sesi aktif",
                        "แจ้งเตือนเมื่อโควตาลดรวดเร็วหรือถูกหักทั้งที่ไม่มีเซสชันทำงาน",
                        "Avvisa in caso di calo improvviso o consumo senza sessioni attive",
                        "Powiadom o nagłym spadku limitu lub zużyciu bez aktywnych sesji",
                        "التنبيه عند هبوط الحصة فجأة أو استنزافها دون جلسات نشطة",
                        "Сповіщати про раптове падіння квоти або витрату в простої",
                        "התראה על ירידה פתאומית במכסה או צריכה ללא הפעלה פעילה",
                        "Beritahu apabila kuota jatuh mendadak atau susut tanpa sesi aktif"
                    ),
                    checked = alertPrefs.quotaAnomaly,
                    enabled = true,
                    onCheckedChange = {
                        haptic.light()
                        onToggle("quota_anomaly", it)
                    }
                )
            }
        }

        if (showDesktopMuteSection) {
            val currentApprovalSummary = when {
                !alertPrefs.desktopActiveMuteApprovals -> t20(
                    "立即提醒", "立即提醒", "Notify Immediately", "すぐに通知", "Hemen Bildir",
                    "Báo ngay", "즉시 알림", "Notificar Agora", "Сразу", "Al instante",
                    "Sofort melden", "Alerter aussitôt", "Beri Tahu Segera", "แจ้งเตือนทันที",
                    "Avvisa subito", "Powiadom od razu", "إشعار فوري",
                    "Одразу", "התראה מיידית", "Beritahu Serta-merta"
                )
                alertPrefs.desktopApprovalDelaySeconds <= 0 -> t20(
                    "始终静默", "始終靜音", "Always Mute", "常にミュート", "Her Zaman Sessiz",
                    "Luôn tắt tiếng", "항상 음소거", "Sempre Silenciar", "Всегда тихо", "Siempre silenciar",
                    "Immer stumm", "Toujours muet", "Selalu Senyapkan", "ปิดเสียงเสมอ",
                    "Sempre silenzioso", "Zawsze wycisz", "كتم دائماً",
                    "Завжди тихо", "השתקה תמידית", "Sentiasa Redam"
                )
                else -> desktopApprovalDelaySummary20(alertPrefs.desktopApprovalDelaySeconds)
            }
            SettingsSection(
                title = t20(
                    "电脑在席静音", "電腦在席靜音", "Mute While at Desktop", "PC在席時のミュート", "Masaüstü Etkin Sessize Alma",
                    "Tắt tiếng khi dùng máy tính", "PC 사용 중 음소거", "Silenciar no Computador", "Тишина за ПК", "Silenciar al usar el PC",
                    "Am Desktop stummschalten", "Silence au bureau", "Senyapkan Saat di Komputer", "ปิดเสียงเมื่ออยู่หน้าคอม",
                    "Silenzia alla scrivania", "Wycisz przy komputerze", "كتم الإشعارات أمام الحاسوب",
                    "Тиша за комп’ютером", "השתקה ליד המחשב", "Redam Semasa di Desktop"
                ),
                footer = syncError ?: when {
                    isDesktopMuteHostUnsupported -> t20(
                        "当前宿主机不支持桌面活跃检测（如无头 Linux 服务器），开启后将自动保持正常推送。",
                        "目前宿主機不支援桌面活躍偵測（如無頭 Linux 伺服器），開啟後將自動保持正常推播。",
                        "This host does not support desktop activity detection (e.g. headless Linux). Notifications will continue normally.",
                        "このホストはデスクトップ活動検知に未対応（ヘッドレス Linux 等）のため、通常どおり通知されます。",
                        "Bu ana bilgisayar masaüstü etkinlik algılamayı desteklemiyor (ör. başlıksız Linux). Bildirimler normal şekilde sürer.",
                        "Máy chủ này chưa hỗ trợ phát hiện hoạt động máy tính (ví dụ Linux không giao diện). Thông báo vẫn hoạt động bình thường.",
                        "이 호스트는 데스크톱 활동 감지를 지원하지 않아(예: 헤드리스 Linux) 알림이 정상 전송됩니다.",
                        "Este host não suporta detecção de atividade na área de trabalho (ex.: Linux headless). As notificações continuam normalmente.",
                        "Этот хост не поддерживает определение активности рабочего стола (например, headless Linux). Уведомления продолжат приходить.",
                        "Este equipo no admite detección de actividad de escritorio (p. ej. Linux sin entorno gráfico). Las notificaciones seguirán con normalidad.",
                        "Dieser Host unterstützt keine Desktop-Aktivitätserkennung (z. B. Headless-Linux). Hinweise werden weiterhin normal gesendet.",
                        "Cet hôte ne prend pas en charge la détection d'activité du bureau (ex. Linux sans interface). Les alertes continuent normalement.",
                        "Host ini tidak mendukung deteksi aktivitas desktop (mis. Linux headless). Notifikasi akan tetap berjalan normal.",
                        "โฮสต์นี้ไม่รองรับการตรวจจับการใช้งานเดสก์ท็อป (เช่น Linux แบบไม่มีหน้าจอ) ระบบจะแจ้งเตือนตามปกติ",
                        "Questo host non supporta il rilevamento dell'attività desktop (es. Linux headless). Le notifiche proseguiranno normalmente.",
                        "Ten host nie obsługuje wykrywania aktywności pulpitu (np. Linux headless). Powiadomienia będą działać normalnie.",
                        "لا يدعم هذا المضيف رصد نشاط سطح المكتب (مثل Linux دون واجهة). ستستمر الإشعارات كالمعتاد.",
                        "Цей хост не підтримує визначення активності робочого столу (наприклад, headless Linux). Сповіщення працюватимуть як зазвичай.",
                        "מארח זה אינו תומך בזיהוי פעילות שולחן עבודה (כגון Linux ללא ממשק). ההתראות ימשיכו כרגיל.",
                        "Hos ini tidak menyokong pengesanan aktiviti desktop (cth. Linux headless). Pemberitahuan akan diteruskan seperti biasa."
                    )
                    supportsDelayPicker -> t20(
                        "电脑未锁屏且有键鼠操作时自动静默；待审批仅在 Antigravity 位于前台时暂缓，超时未批、切离窗口或锁屏将立即补推。",
                        "電腦未鎖定且有鍵鼠操作時自動靜音；待審核僅在 Antigravity 位於前景時暫緩，逾時未審、切換視窗或鎖定將立即補推。",
                        "Automatically mutes while unlocked with recent input. Approvals defer only when Antigravity is in front and fall back immediately on timeout, window switch, or lock.",
                        "ロック解除中でキーボード・マウス操作がある間は自動ミュート。承認通知は Antigravity が最前面の時のみ保留し、タイムアウト・切替・ロックで即座に通知します。",
                        "Kilit açık ve klavye/fare etkinken otomatik sessize alır. Onaylar yalnızca Antigravity öndeyken ertelenir; süre dolunca, geçişte veya kilitte hemen gönderilir.",
                        "Tự động tắt tiếng khi máy mở khóa và có thao tác phím/chuột. Phê duyệt chỉ hoãn khi Antigravity ở nền trước và gửi bù ngay khi quá giờ, chuyển cửa sổ hoặc khóa máy.",
                        "잠금 해제 및 키보드·마우스 활동 시 자동 음소거됩니다. 승인 알림은 Antigravity가 전면에 있을 때만 보류되며 시간 초과·창 전환·잠금 시 즉시 전송됩니다.",
                        "Silencia automaticamente com o PC desbloqueado e ativo. Aprovações só são adiadas com o Antigravity em primeiro plano e reenviadas ao vencer o tempo, trocar de janela ou bloquear.",
                        "Автоматически заглушает при активной работе за ПК. Одобрения откладываются только когда Antigravity в фокусе и досылаются по таймеру, при переключении окна или блокировке.",
                        "Silencia automáticamente con el equipo desbloqueado y activo. Las aprobaciones solo se posponen con Antigravity en primer plano y se envían al vencer, cambiar de ventana o bloquear.",
                        "Schaltet bei entsperrtem, aktivem Desktop stumm. Freigaben pausieren nur mit Antigravity im Vordergrund und werden bei Zeitablauf, Fensterwechsel oder Sperre sofort gesendet.",
                        "Coupe automatiquement les alertes sur poste actif. Les approbations ne sont différées que si Antigravity est au premier plan, puis relancées après délai, changement de fenêtre ou verrouillage.",
                        "Senyapkan otomatis saat layar terbuka dan ada aktivitas. Persetujuan hanya ditunda saat Antigravity di depan, dan segera dikirim saat waktu habis, pindah jendela, atau terkunci.",
                        "ปิดเสียงอัตโนมัติเมื่อไม่ได้ล็อกจอและมีการใช้งาน ส่วนคำขออนุมัติจะชะลอเฉพาะเมื่อ Antigravity อยู่ด้านหน้า และแจ้งเตือนทันทีเมื่อครบเวลา สลับหน้าต่าง หรือล็อกจอ",
                        "Silenzia automaticamente quando il computer è sbloccato e attivo. Le approvazioni vengono differite solo con Antigravity in primo piano e inviate subito allo scadere, al cambio finestra o al blocco.",
                        "Automatycznie wycisza przy odblokowanym i aktywnym komputerze. Zatwierdzenia są odraczane tylko, gdy Antigravity jest na pierwszym planie, i wysyłane natychmiast po czasie, zmianie okna lub blokadzie.",
                        "يكتم الإشعارات تلقائياً عند فتح القفل ووجود نشاط. تُؤجَّل الموافقات فقط أثناء وجود Antigravity في المقدّمة وتُرسَل فوراً عند انتهاء المهلة أو تبديل النافذة أو القفل.",
                        "Автоматично вимикає звук за активного розблокованого ПК. Схвалення відкладаються лише коли Antigravity на передньому плані й одразу надсилаються за таймером, зміною вікна чи блокуванням.",
                        "משתיק אוטומטית כשהמחשב פתוח ופעיל. אישורים מושהים רק כש-Antigravity בחזית ונשלחים מיידית עם תום הזמן, מעבר חלון או נעילה.",
                        "Meredam secara automatik apabila skrin tidak dikunci dan aktif. Kelulusan hanya ditangguhkan semasa Antigravity di hadapan dan dihantar serta-merta apabila tamat masa, bertukar tetingkap atau dikunci."
                    )
                    else -> t20(
                        "电脑未锁屏且最近有键鼠操作时自动静默；锁屏或离开超时后自动恢复。",
                        "電腦未鎖定且最近有鍵鼠操作時自動靜音；鎖定或離開逾時後自動恢復。",
                        "Mutes pushes while the desktop is unlocked and recently active; resumes when locked or idle.",
                        "ロック解除中で最近操作がある間は通知をミュートし、ロックや離席で自動再開します。",
                        "Masaüstü kilitli değilken ve yakın zamanda kullanım varken sessize alır; kilitlenince veya boşta kalınca devam eder.",
                        "Tự động tắt tiếng khi máy mở khóa và có thao tác gần đây; tự bật lại khi khóa hoặc rời máy.",
                        "컴퓨터 잠금이 해제되고 최근 활동이 있으면 자동 음소거되며 잠금 또는 자리 비움 시 자동 재개돼요.",
                        "Silencia notificações enquanto o PC estiver desbloqueado e ativo; retoma ao bloquear ou ficar ocioso.",
                        "Заглушает уведомления при активном разблокированном ПК; возобновляет при блокировке или простое.",
                        "Silencia avisos con el equipo desbloqueado y activo; se reanuda al bloquear o quedar inactivo.",
                        "Schaltet bei entsperrtem aktivem Desktop stumm; setzt sich nach Sperre oder Leerlauf fort.",
                        "Coupe les notifications sur ordinateur actif ; reprend au verrouillage ou après inactivité.",
                        "Senyapkan notifikasi saat desktop tidak terkunci dan aktif; lanjut otomatis saat terkunci atau menganggur.",
                        "ปิดเสียงเมื่อคอมไม่ล็อกและมีการใช้งานล่าสุด และกลับมาแจ้งเตือนเมื่อล็อกหรือปล่อยว่าง",
                        "Silenzia le notifiche quando il computer è sbloccato e attivo; riprende al blocco o in inattività.",
                        "Wycisza powiadomienia przy odblokowanym i aktywnym komputerze; wznawia po blokadzie lub bezczynności.",
                        "يكتم الإشعارات أثناء فتح قفل الحاسوب ونشاطه، ويستأنفها عند القفل أو الخمول.",
                        "Вимикає сповіщення за активного розблокованого ПК та відновлює їх після блокування чи простою.",
                        "משתיק התראות כשהמחשב פתוח ופעיל, ומחדש בעת נעילה או חוסר פעילות.",
                        "Meredam pemberitahuan semasa desktop tidak dikunci dan aktif; bersambung semula apabila dikunci atau melahu."
                    )
                }
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                ) {
                    CompactSubpageToggleRow(
                        title = t20(
                            "电脑活跃时静默手机推送", "電腦活躍時靜音手機推播", "Mute Push While Desktop Active", "PC作業中はスマホ通知をミュート", "Masaüstü Etkinken Bildirimleri Sessize Al",
                            "Tắt thông báo khi dùng máy tính", "PC 사용 중 모바일 알림 끄기", "Silenciar Push no PC Ativo", "Без уведомлений за ПК", "Silenciar móvil con PC activo",
                            "Handy-Push am Desktop stumm", "Couper les alertes au bureau", "Senyapkan Ponsel Saat PC Aktif", "ปิดแจ้งเตือนมือถือขณะใช้คอม",
                            "Silenzia notifiche se attivo al PC", "Wycisz push przy aktywnym PC", "كتم إشعارات الهاتف أثناء نشاط الحاسوب",
                            "Без push-сповіщень за ПК", "השתקת התראות כשהמחשב פעיל", "Redam Pemberitahuan Semasa PC Aktif"
                        ),
                        subtitle = t20(
                            "人在电脑前时暂停手机推送", "人在電腦前時暫停手機推播", "Pause mobile pushes while you are at your computer", "PC の前にいる間はスマホ通知を一時停止", "Bilgisayar başındayken telefon bildirimlerini duraklat",
                            "Tạm dừng thông báo điện thoại khi bạn đang ngồi máy", "컴퓨터 앞에 있을 때 휴대폰 알림을 일시 중지합니다", "Pausar notificações no celular enquanto usa o PC", "Приостанавливать пуши на телефон, пока вы за ПК", "Pausar notificaciones móviles mientras usas el PC",
                            "Mobile Hinweise pausieren, solange du am Computer bist", "Mettre en pause les alertes mobiles au bureau", "Jeda notifikasi ponsel saat Anda di depan komputer", "พักแจ้งเตือนมือถือชั่วคราวขณะใช้งานคอมพิวเตอร์",
                            "Metti in pausa le notifiche mobili mentre sei al computer", "Wstrzymaj powiadomienia na telefonie podczas pracy na komputerze", "إيقاف إشعارات الهاتف مؤقتاً أثناء وجودك أمام الحاسوب",
                            "Призупиняти сповіщення на телефон, поки ви за комп’ютером",
                            "השהיית התראות לנייד בזמן שאתה ליד המחשב",
                            "Jeda pemberitahuan mudah alih semasa anda di hadapan komputer"
                        ),
                        checked = alertPrefs.desktopActiveMute,
                        enabled = !(isDesktopMuteHostUnsupported && !alertPrefs.desktopActiveMute),
                        onCheckedChange = {
                            haptic.light()
                            onToggle("desktop_active_mute", it)
                        }
                    )
                    if (alertPrefs.desktopActiveMute) {
                        HorizontalDivider(
                            color = colors.separator.copy(alpha = 0.35f),
                            thickness = 0.5.dp,
                            modifier = Modifier.padding(start = 16.dp)
                        )
                        Box(modifier = Modifier.fillMaxWidth()) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable {
                                        haptic.light()
                                        showDesktopIdleMenu = true
                                    }
                                    .padding(horizontal = 16.dp, vertical = 14.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                Text(
                                    text = t20(
                                        "离开判定时长", "離開判定時長", "Away After", "離席判定時間", "Uzaklaşma Süresi",
                                        "Thời gian tính rời máy", "자리 비움 기준", "Ausente Após", "Считать отошедшим через", "Ausente tras",
                                        "Abwesend nach", "Absent après", "Dianggap Pergi Setelah", "ถือว่าไม่อยู่หลัง",
                                        "Assente dopo", "Nieobecny po", "اعتباري غائباً بعد",
                                        "Неактивність через", "לא זמין לאחר", "Dianggap Beredar Selepas"
                                    ),
                                    color = colors.textPrimary,
                                    fontSize = 15.sp,
                                    fontWeight = FontWeight.Medium,
                                    modifier = Modifier.weight(1f, fill = false)
                                )
                                Spacer(modifier = Modifier.width(12.dp))
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    Text(
                                        text = desktopIdleLabel20(effectiveDesktopIdleSeconds),
                                        color = colors.accentBlue,
                                        fontSize = 14.sp,
                                        fontWeight = FontWeight.Medium,
                                        softWrap = false
                                    )
                                    Icon(
                                        imageVector = Icons.Default.UnfoldMore,
                                        contentDescription = null,
                                        tint = colors.accentBlue,
                                        modifier = Modifier.size(16.dp)
                                    )
                                }
                            }
                            DropdownMenu(
                                expanded = showDesktopIdleMenu,
                                onDismissRequest = { showDesktopIdleMenu = false }
                            ) {
                                desktopIdleOptions.forEach { sec ->
                                    DropdownMenuItem(
                                        text = {
                                            Text(
                                                text = desktopIdleLabel20(sec),
                                                color = if (sec == effectiveDesktopIdleSeconds) colors.accentBlue else colors.textPrimary,
                                                fontWeight = if (sec == effectiveDesktopIdleSeconds) FontWeight.SemiBold else FontWeight.Normal
                                            )
                                        },
                                        onClick = {
                                            showDesktopIdleMenu = false
                                            haptic.light()
                                            onUpdateDesktopIdle(sec)
                                        }
                                    )
                                }
                            }
                        }
                        HorizontalDivider(
                            color = colors.separator.copy(alpha = 0.35f),
                            thickness = 0.5.dp,
                            modifier = Modifier.padding(start = 16.dp)
                        )
                        if (supportsDelayPicker) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable {
                                        haptic.light()
                                        onOpenDesktopApprovalStrategy()
                                    }
                                    .padding(horizontal = 16.dp, vertical = 12.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(12.dp)
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        text = t20(
                                            "在席待审批", "在席待審核", "Approvals While Active", "在席時の承認通知", "Etkin İken Onaylar",
                                            "Phê duyệt khi dùng máy", "자리 있을 때 승인 알림", "Aprovações no Computador", "Одобрения за ПК", "Aprobaciones al estar activo",
                                            "Freigaben am Desktop", "Approbations au bureau", "Persetujuan Saat Aktif", "การอนุมัติขณะอยู่หน้าคอม",
                                            "Approvazioni al desktop", "Zatwierdzenia przy komputerze", "الموافقات أثناء النشاط",
                                            "Схвалення за ПК", "אישורים בזמן פעילות", "Kelulusan Semasa Aktif"
                                        ),
                                        color = colors.textPrimary,
                                        fontSize = 15.sp,
                                        fontWeight = FontWeight.Medium
                                    )
                                    Text(
                                        text = t20(
                                            "仅 Antigravity 在前台时暂缓，切离或锁屏立即提醒",
                                            "僅 Antigravity 在前景時暫緩，切換或鎖定立即提醒",
                                            "Defer only while Antigravity is in front; notify immediately on switch or lock",
                                            "Antigravity が最前面の時のみ一時保留。切替やロック時は即通知",
                                            "Yalnızca Antigravity öndeyken ertele; geçişte veya kilitte hemen bildir",
                                            "Chỉ tạm hoãn khi Antigravity ở nền trước; chuyển cửa sổ hoặc khóa máy sẽ báo ngay",
                                            "Antigravity가 전면에 있을 때만 보류하며 전환·잠금 시 즉시 알림",
                                            "Adia apenas com o Antigravity em primeiro plano; notifica na hora ao alternar ou bloquear",
                                            "Откладывать только пока Antigravity на переднем плане; при переключении или блокировке — сразу",
                                            "Pospone solo con Antigravity en primer plano; avisa al instante al cambiar o bloquear",
                                            "Nur pausieren, wenn Antigravity im Vordergrund ist; bei Wechsel oder Sperre sofort melden",
                                            "Diffère uniquement si Antigravity est au premier plan ; alerte aussitôt sinon",
                                            "Tunda hanya saat Antigravity di depan; beri tahu segera saat beralih atau terkunci",
                                            "ชะลอเฉพาะเมื่อ Antigravity อยู่ด้านหน้า หากสลับหน้าต่างหรือล็อกจอจะแจ้งเตือนทันที",
                                            "Differisci solo se Antigravity è in primo piano; avvisa subito al cambio o blocco",
                                            "Odraczaj tylko, gdy Antigravity jest na pierwszym planie; powiadom od razu po zmianie lub blokadzie",
                                            "يؤجّل التنبيه فقط أثناء وجود Antigravity في المقدّمة ويُشعر فوراً عند التبديل أو القفل",
                                            "Відкладати лише поки Antigravity на передньому плані; при зміні вікна чи блокуванні — одразу",
                                            "משהה רק כש-Antigravity בחזית; מתריע מיידית במעבר חלון או נעילה",
                                            "Tangguhkan hanya semasa Antigravity di hadapan; beritahu segera apabila bertukar tetingkap atau dikunci"
                                        ),
                                        color = colors.textSecondary,
                                        fontSize = 12.sp,
                                        lineHeight = 16.sp
                                    )
                                }
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    Text(
                                        text = currentApprovalSummary,
                                        color = colors.textSecondary,
                                        fontSize = 14.sp,
                                        softWrap = false
                                    )
                                    Icon(
                                        imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                                        contentDescription = null,
                                        tint = colors.textMuted,
                                        modifier = Modifier.size(18.dp)
                                    )
                                }
                            }
                        } else {
                            CompactSubpageToggleRow(
                                title = t20(
                                    "待审批也一起静默", "待審核也一起靜音", "Also Mute Approvals", "承認通知もミュート", "Onayları da Sessize Al",
                                    "Tắt tiếng cả phê duyệt", "승인 알림도 함께 음소거", "Silenciar Aprovações Também", "Заглушать и одобрения", "Silenciar también aprobaciones",
                                    "Freigaben ebenfalls stumm", "Couper aussi les approbations", "Senyapkan Persetujuan Juga", "ปิดเสียงคำขออนุมัติด้วย",
                                    "Silenzia anche le approvazioni", "Wycisz także zatwierdzenia", "كتم الموافقات أيضاً",
                                    "Також вимикати схвалення", "השתקת אישורים גם כן", "Redam Kelulusan Juga"
                                ),
                                subtitle = t20(
                                    "开启后全部静默；关闭则仍会推送待审批提醒",
                                    "開啟後全部靜音；關閉則仍會推播待審核提醒",
                                    "Mute all pushes when on; keep approval alerts when off",
                                    "オンで全通知を停止、オフなら承認通知のみ継続",
                                    "Açıkken tümünü sessize alır; kapalıyken onay uyarıları sürer",
                                    "Bật để tắt tất cả; tắt thì vẫn báo yêu cầu phê duyệt",
                                    "켜면 모두 음소거되며 끄면 승인 알림은 계속 울립니다",
                                    "Silencia tudo quando ligado; mantém alertas de aprovação quando desligado",
                                    "Если включено — тишина для всего; если выключено — одобрения приходят",
                                    "Silencia todo al activarlo; desactivado mantiene avisos de aprobación",
                                    "Alle Hinweise stumm wenn aktiv; sonst bleiben Freigabe-Hinweise an",
                                    "Coupe tout si activé ; conserve les approbations si désactivé",
                                    "Senyapkan semua saat aktif; tetap kirim peringatan persetujuan saat mati",
                                    "เปิดเพื่อปิดเสียงทั้งหมด ปิดเพื่อรับแจ้งเตือนคำขออนุมัติตามปกติ",
                                    "Silenzia tutto se attivo; mantiene gli avvisi di approvazione se spento",
                                    "Wycisza wszystko po włączeniu; zachowuje alerty zatwierdzeń po wyłączeniu",
                                    "يكتم جميع الإشعارات عند التفعيل ويُبقي تنبيهات الموافقات عند الإيقاف",
                                    "Коли увімкнено — тиша для всього; коли вимкнено — схвалення надходять",
                                    "משתיק הכול כשפעיל; שומר על התראות אישורים כשכבוי",
                                    "Redam semua pemberitahuan apabila aktif; kekalkan amaran kelulusan apabila dinyahaktifkan"
                                ),
                                checked = alertPrefs.desktopActiveMuteApprovals,
                                enabled = true,
                                onCheckedChange = {
                                    haptic.light()
                                    onToggle("desktop_active_mute_approvals", it)
                                }
                            )
                        }
                    }
                }
            }
        }

        if (isDemo || alertPrefs.supportsQuietHours) {
            val qhStart = alertPrefs.quietHoursStart.ifBlank { "23:00" }
            val qhEnd = alertPrefs.quietHoursEnd.ifBlank { "08:00" }
            val qhAllow = when (alertPrefs.quietHoursAllow.trim().lowercase()) {
                "approvals" -> "approvals"
                "none" -> "none"
                else -> "high_risk_only"
            }
            fun openTimePicker(currentClock: String, fallbackH: Int, fallbackM: Int, onPicked: (String) -> Unit) {
                val parts = currentClock.split(":")
                val h = parts.getOrNull(0)?.toIntOrNull()?.coerceIn(0, 23) ?: fallbackH
                val m = parts.getOrNull(1)?.toIntOrNull()?.coerceIn(0, 59) ?: fallbackM
                val pickerTheme = if (colors.isDark) {
                    android.R.style.Theme_DeviceDefault_Dialog_Alert
                } else {
                    android.R.style.Theme_DeviceDefault_Light_Dialog_Alert
                }
                android.app.TimePickerDialog(
                    context,
                    pickerTheme,
                    { _, pickedH, pickedM ->
                        val formatted = String.format(java.util.Locale.US, "%02d:%02d", pickedH, pickedM)
                        onPicked(formatted)
                    },
                    h,
                    m,
                    true
                ).show()
            }
            val allowLabel: (String) -> String = { key ->
                when (key) {
                    "approvals" -> "放行所有待审批".loc
                    "none" -> "全部静默".loc
                    else -> "仅放行高危审批".loc
                }
            }
            SettingsSection(
                title = "夜间免打扰".loc,
                footer = "支持跨午夜时段（如 23:00 至 08:00）；自动按当前设备时区生效，审批消除等静默控制消息不受影响。".loc
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(colors.surface)
                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                ) {
                    CompactSubpageToggleRow(
                        title = "夜间免打扰时段".loc,
                        subtitle = "指定时段内静音推送（同时覆盖 App 与外部推送渠道）".loc,
                        checked = alertPrefs.quietHoursEnabled,
                        enabled = true,
                        onCheckedChange = { enabled ->
                            haptic.light()
                            onUpdateQuietHours(enabled, null, null, null)
                        }
                    )
                    if (alertPrefs.quietHoursEnabled) {
                        HorizontalDivider(
                            color = colors.separator.copy(alpha = 0.35f),
                            thickness = 0.5.dp,
                            modifier = Modifier.padding(start = 16.dp)
                        )
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable {
                                    haptic.light()
                                    openTimePicker(qhStart, 23, 0) { picked ->
                                        onUpdateQuietHours(null, picked, null, null)
                                    }
                                }
                                .padding(horizontal = 16.dp, vertical = 14.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = "开始时间".loc,
                                color = colors.textPrimary,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.Medium
                            )
                            Text(
                                text = if (L10n.isRtl) "\u2066$qhStart\u2069" else qhStart,
                                color = colors.accentBlue,
                                fontSize = 14.5.sp,
                                fontWeight = FontWeight.Medium
                            )
                        }
                        HorizontalDivider(
                            color = colors.separator.copy(alpha = 0.35f),
                            thickness = 0.5.dp,
                            modifier = Modifier.padding(start = 16.dp)
                        )
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable {
                                    haptic.light()
                                    openTimePicker(qhEnd, 8, 0) { picked ->
                                        onUpdateQuietHours(null, null, picked, null)
                                    }
                                }
                                .padding(horizontal = 16.dp, vertical = 14.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = "结束时间".loc,
                                color = colors.textPrimary,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.Medium
                            )
                            Text(
                                text = if (L10n.isRtl) "\u2066$qhEnd\u2069" else qhEnd,
                                color = colors.accentBlue,
                                fontSize = 14.5.sp,
                                fontWeight = FontWeight.Medium
                            )
                        }
                        HorizontalDivider(
                            color = colors.separator.copy(alpha = 0.35f),
                            thickness = 0.5.dp,
                            modifier = Modifier.padding(start = 16.dp)
                        )
                        Box(modifier = Modifier.fillMaxWidth()) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable {
                                        haptic.light()
                                        showQuietAllowMenu = true
                                    }
                                    .padding(horizontal = 16.dp, vertical = 14.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                Text(
                                    text = "免打扰期间放行".loc,
                                    color = colors.textPrimary,
                                    fontSize = 15.sp,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f)
                                )
                                Spacer(modifier = Modifier.width(12.dp))
                                Row(
                                    modifier = Modifier.widthIn(max = 175.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    Text(
                                        text = allowLabel(qhAllow),
                                        color = colors.accentBlue,
                                        fontSize = 14.sp,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 2,
                                        overflow = TextOverflow.Ellipsis,
                                        textAlign = TextAlign.End,
                                        modifier = Modifier.weight(1f, fill = false)
                                    )
                                    Icon(
                                        imageVector = Icons.Default.UnfoldMore,
                                        contentDescription = null,
                                        tint = colors.accentBlue,
                                        modifier = Modifier.size(16.dp)
                                    )
                                }
                            }
                            DropdownMenu(
                                expanded = showQuietAllowMenu,
                                onDismissRequest = { showQuietAllowMenu = false }
                            ) {
                                listOf("high_risk_only", "approvals", "none").forEach { key ->
                                    DropdownMenuItem(
                                        text = {
                                            Text(
                                                text = allowLabel(key),
                                                color = if (key == qhAllow) colors.accentBlue else colors.textPrimary,
                                                fontWeight = if (key == qhAllow) FontWeight.SemiBold else FontWeight.Normal
                                            )
                                        },
                                        onClick = {
                                            showQuietAllowMenu = false
                                            haptic.light()
                                            onUpdateQuietHours(null, null, null, key)
                                        }
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }

        ExternalPushChannelsEntrySection(
            channels = pushChannels,
            isSupported = pushChannelsSupported,
            loadedOnce = pushChannelsLoadedOnce,
            onClick = onOpenExternalPushChannels
        )
    }

    if (showAutoCompactDialog && onPatchAutoCompact != null) {
        AutoCompactSettingsDialog(
            prefs = aiAssistPrefs,
            onDismiss = { showAutoCompactDialog = false },
            onPatch = { optimistic, patch -> onPatchAutoCompact(optimistic, patch) }
        )
    }
}

@Composable
internal fun DesktopApprovalStrategySubpageContent(
    alertPrefs: ApiClient.AlertPreferencesPayload,
    syncError: String?,
    onSelectStrategy: (muteApprovals: Boolean, delaySeconds: Int?) -> Unit
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    data class StrategyOption(
        val muteApprovals: Boolean,
        val delaySeconds: Int?,
        val title: String,
        val subtitle: String,
        val isRecommended: Boolean = false
    )
    val presetDelays = listOf(15, 30, 60, 120, 300)
    val options = buildList {
        add(
            StrategyOption(
                muteApprovals = false,
                delaySeconds = null,
                title = t20Alerts(
                    "立即提醒", "立即提醒", "Notify Immediately", "すぐに通知", "Hemen Bildir",
                    "Báo ngay", "즉시 알림", "Notificar Agora", "Сразу", "Al instante",
                    "Sofort melden", "Alerter aussitôt", "Beri Tahu Segera", "แจ้งเตือนทันที",
                    "Avvisa subito", "Powiadom od razu", "إشعار فوري",
                    "Одразу", "התראה מיידית", "Beritahu Serta-merta"
                ),
                subtitle = t20Alerts(
                    "在电脑前也照常实时推送审批与提问，零延迟",
                    "在電腦前也照常即時推送審核與提問，零延遲",
                    "Always push approvals and agent questions right away, even at your desk",
                    "PC作業中でも承認リクエストと質問を遅延なく即時通知します",
                    "Bilgisayar başındayken bile onay ve soruları anında gönderir",
                    "Luôn đẩy ngay phê duyệt và câu hỏi từ Agent dù đang ngồi máy",
                    "컴퓨터 앞에 있어도 승인 요청과 질문을 지연 없이 즉시 보냅니다",
                    "Envia aprovações e perguntas na hora mesmo com você no computador",
                    "Всегда отправлять одобрения и вопросы сразу, даже если вы за ПК",
                    "Envía aprobaciones y preguntas al instante incluso frente al ordenador",
                    "Freigaben und Fragen auch am Desktop sofort senden",
                    "Envoie toujours les approbations et questions immédiatement, même au bureau",
                    "Selalu kirim persetujuan dan pertanyaan seketika meski di depan komputer",
                    "ส่งคำขออนุมัติและคำถามทันทีแม้กำลังใช้งานคอมพิวเตอร์อยู่",
                    "Invia sempre subito approvazioni e domande, anche alla scrivania",
                    "Zawsze wysyłaj zatwierdzenia i pytania od razu, nawet przy komputerze",
                    "إرسال الموافقات وأسئلة الوكيل فوراً دائماً حتى أثناء وجودك أمام الحاسوب",
                    "Завжди надсилати схвалення й питання одразу, навіть якщо ви за комп’ютером",
                    "שליחה מיידית תמיד של אישורים ושאלות סוכן, גם כשאתה ליד המחשב",
                    "Sentiasa hantar kelulusan dan soalan ejen serta-merta walaupun anda di hadapan komputer"
                )
            )
        )
        add(
            StrategyOption(
                muteApprovals = true,
                delaySeconds = 15,
                title = desktopApprovalDelaySummary20(15),
                subtitle = t20Alerts(
                    "适合盯着屏幕快速确认，15 秒未点即通知手机",
                    "適合盯著螢幕快速確認，15 秒未點即通知手機",
                    "Best for quick clicks while watching the screen; notifies mobile after 15s",
                    "画面を見ながら素早く承認する方向け。15秒未対応でスマホへ通知",
                    "Ekrana bakarken hızlı onay için ideal; 15 sn işlem yoksa telefona bildirir",
                    "Phù hợp thao tác nhanh trên màn hình; quá 15 giây chưa bấm sẽ báo điện thoại",
                    "화면을 보며 빠르게 승인할 때 적합하며 15초 미응답 시 휴대폰에 알립니다",
                    "Ideal para aprovações rápidas; avisa no celular se não responder em 15 s",
                    "Для быстрого подтверждения на экране; если не нажать за 15 с — придёт на телефон",
                    "Ideal para aprobar rápido en pantalla; avisa al móvil tras 15 s sin respuesta",
                    "Ideal für schnelles Bestätigen; meldet sich nach 15 Sek. am Handy",
                    "Idéal pour valider vite à l'écran ; alerte sur mobile après 15 s",
                    "Cocok untuk konfirmasi cepat di layar; notifikasi ke ponsel setelah 15 dtk",
                    "เหมาะกับการกดยืนยันเร็วบนหน้าจอ หากไม่กดภายใน 15 วินาทีจะแจ้งเตือนที่มือถือ",
                    "Ideale per conferme rapide a schermo; avvisa sul telefono dopo 15 s",
                    "Idealne do szybkiego zatwierdzania na ekranie; powiadamia telefon po 15 s",
                    "مثالي للتأكيد السريع أمام الشاشة؛ يُشعر الهاتف بعد 15 ثانية دون استجابة",
                    "Для швидкого підтвердження на екрані; якщо не натиснути за 15 с — прийде на телефон",
                    "מתאים לאישור מהיר מול המסך; מתריע לנייד לאחר 15 שניות ללא תגובה",
                    "Sesuai untuk pengesahan pantas di skrin; beritahu telefon selepas 15 saat"
                )
            )
        )
        add(
            StrategyOption(
                muteApprovals = true,
                delaySeconds = 30,
                title = desktopApprovalDelaySummary20(30),
                subtitle = t20Alerts(
                    "足够读完命令并点击允许，漏看半分钟内兜底提醒",
                    "足夠讀完指令並點擊允許，漏看半分鐘內兜底提醒",
                    "Enough time to review and approve on desktop; catches missed prompts within 30s",
                    "コマンド確認に十分な猶予を保ちつつ、見落としは30秒以内に通知",
                    "Komutu okuyup onaylamaya yeter; gözden kaçarsa 30 sn içinde telefona düşer",
                    "Đủ thời gian xem lệnh và bấm cho phép; nếu bỏ lỡ sẽ nhắc trong 30 giây",
                    "명령을 읽고 승인하기 충분하며 놓쳐도 30초 안에 휴대폰으로 알려줍니다",
                    "Tempo ideal para revisar e aprovar; alerta em 30 s se passar despercebido",
                    "Хватит времени прочитать команду; если пропустили — придёт через 30 с",
                    "Tiempo suficiente para revisar y aprobar; avisa en 30 s si se te pasa",
                    "Genug Zeit zum Prüfen und Freigeben; meldet übersehene Anfragen nach 30 Sek.",
                    "Laisse le temps de lire et valider ; rattrape les oublis sous 30 s",
                    "Cukup untuk membaca perintah dan menyetujui; pengingat cadangan dalam 30 dtk",
                    "มีเวลาพออ่านคำสั่งและกดอนุญาต หากพลาดจะแจ้งเตือนสำรองภายใน 30 วินาที",
                    "Tempo sufficiente per leggere e approvare; recupera gli avvisi persi in 30 s",
                    "Wystarczająco czasu na przeczytanie i akceptację; przypomni na telefonie po 30 s",
                    "وقت كافٍ للمراجعة والموافقة على الحاسوب مع تذكير احتياطي خلال 30 ثانية",
                    "Достатньо часу прочитати й схвалити команду; якщо пропустили — нагадає через 30 с",
                    "מספיק זמן לקרוא ולאשר במחשב; מתריע בתוך 30 שניות אם פספסת",
                    "Masa yang cukup untuk menyemak dan meluluskan di desktop; menangkap yang terlepas dalam 30 saat"
                ),
                isRecommended = true
            )
        )
        add(
            StrategyOption(
                muteApprovals = true,
                delaySeconds = 60,
                title = desktopApprovalDelaySummary20(60),
                subtitle = t20Alerts(
                    "适合细看代码改动或审阅长命令后再审批",
                    "適合細看程式碼改動或審閱長指令後再審核",
                    "Great if you prefer carefully reviewing diffs or long commands before approving",
                    "コード差分や長いコマンドをじっくり確認してから承認したい方向け",
                    "Kod farklarını veya uzun komutları dikkatle inceleyip onaylamak için ideal",
                    "Phù hợp khi cần xem kỹ thay đổi mã hoặc lệnh dài trước khi duyệt",
                    "코드 변경이나 긴 명령을 꼼꼼히 검토한 뒤 승인할 때 적합합니다",
                    "Bom para revisar diffs ou comandos longos com calma antes de aprovar",
                    "Подходит, если вы внимательно проверяете diff и длинные команды",
                    "Ideal si revisas diffs o comandos largos con calma antes de aprobar",
                    "Gut zum sorgfältigen Prüfen von Diffs oder langen Befehlen vor der Freigabe",
                    "Adapté si vous examinez attentivement les diffs ou commandes longues",
                    "Cocok bila suka meninjau perubahan kode atau perintah panjang sebelum menyetujui",
                    "เหมาะกับการตรวจดูโค้ดที่แก้หรือคำสั่งยาวๆ อย่างละเอียดก่อนอนุมัติ",
                    "Ottimo se preferisci rivedere con calma Diff o comandi lunghi prima di approvare",
                    "Świetne, gdy wolisz dokładnie sprawdzić Diff lub długie polecenia przed zatwierdzeniem",
                    "مناسب لمراجعة Diff أو الأوامر الطويلة بعناية قبل الموافقة",
                    "Зручно, якщо ви уважно перевіряєте diff або довгі команди перед схваленням",
                    "מצוין אם אתה מעדיף לבדוק בזהירות diff או פקודות ארוכות לפני אישור",
                    "Sesuai jika anda lebih suka menyemak diff atau perintah panjang dengan teliti sebelum meluluskan"
                )
            )
        )
        add(
            StrategyOption(
                muteApprovals = true,
                delaySeconds = 120,
                title = desktopApprovalDelaySummary20(120),
                subtitle = t20Alerts(
                    "允许短暂切去查资料，减少短时中断",
                    "允許短暫切換查資料，減少短時中斷",
                    "Reduces short interruptions while still catching unhandled prompts in 2 minutes",
                    "一時的な調査などでの細かい通知を抑え、2分未対応で通知します",
                    "Kısa kesintileri azaltır, 2 dakika içinde yanıtlanmazsa bildirir",
                    "Giảm gián đoạn ngắn, sau 2 phút chưa xử lý sẽ tự động nhắc",
                    "짧은 방해를 줄이고 2분간 미처리 시 휴대폰으로 알려줍니다",
                    "Reduz interrupções curtas e avisa após 2 minutos sem ação",
                    "Меньше лишних отвлечений; напомнит на телефон через 2 минуты",
                    "Reduce interrupciones breves y avisa tras 2 minutos sin respuesta",
                    "Weniger kurze Unterbrechungen; erinnert nach 2 Min. ohne Reaktion",
                    "Limite les interruptions brèves et relance après 2 minutes sans action",
                    "Kurangi gangguan singkat, tetap ingatkan setelah 2 menit belum ditangani",
                    "ลดการรบกวนช่วงสั้นๆ และแจ้งเตือนหากยังไม่จัดการภายใน 2 นาที",
                    "Riduce le brevi interruzioni e avvisa dopo 2 minuti senza risposta",
                    "Ogranicza krótkie rozproszenia i przypomina po 2 minutach bez reakcji",
                    "يقلّل المقاطعات القصيرة ويُنبّهك خلال دقيقتين إذا لم تُعالَج الطلبات",
                    "Менше зайвих відволікань; нагадає на телефон через 2 хвилини без відповіді",
                    "מפחית הפרעות קצרות ועדיין מתריע בתוך 2 דקות אם לא טופל",
                    "Mengurangkan gangguan singkat sambil tetap memberi peringatan dalam 2 minit jika belum diurus"
                )
            )
        )
        add(
            StrategyOption(
                muteApprovals = true,
                delaySeconds = 300,
                title = desktopApprovalDelaySummary20(300),
                subtitle = t20Alerts(
                    "深度专注模式，仅在长时间未处理时兜底提醒",
                    "深度專注模式，僅在長時間未處理時兜底提醒",
                    "Deep-focus mode; falls back to mobile only if left pending for 5 minutes",
                    "集中作業向け。5分間未対応のまま放置された場合のみ通知します",
                    "Derin odak modu; yalnızca 5 dakika boyunca beklemede kalırsa bildirir",
                    "Chế độ tập trung sâu, chỉ nhắc dự phòng khi chờ quá 5 phút",
                    "깊은 집중 모드로 5분 이상 미처리된 경우에만 휴대폰으로 알립니다",
                    "Modo foco profundo; só avisa no celular após 5 minutos pendente",
                    "Режим глубокого фокуса; пришлёт на телефон только через 5 минут ожидания",
                    "Modo concentración profunda; solo avisa al móvil tras 5 minutos pendiente",
                    "Fokusmodus; sendet erst nach 5 Min. ohne Bearbeitung ans Handy",
                    "Mode concentration : relance sur mobile uniquement après 5 min d'attente",
                    "Mode fokus penuh; kirim pengingat cadangan hanya jika tertunda 5 menit",
                    "โหมดโฟกัสขั้นสุด แจ้งเตือนสำรองเฉพาะเมื่อค้างไว้นานถึง 5 นาที",
                    "Modalità concentrazione profonda: avvisa sul telefono solo dopo 5 minuti di attesa",
                    "Tryb głębokiego skupienia: powiadamia telefon dopiero po 5 minutach oczekiwania",
                    "وضع التركيز العميق؛ يُشعر الهاتف فقط إذا بقي الطلب معلّقاً لمدة 5 دقائق",
                    "Режим глибокого фокусу; надішле на телефон лише через 5 хвилин очікування",
                    "מצב ריכוז עמוק; שולח לנייד רק אם ממתין 5 דקות",
                    "Mod fokus mendalam; menghantar peringatan ke telefon hanya jika tertangguh selama 5 minit"
                )
            )
        )
        if (alertPrefs.desktopActiveMuteApprovals &&
            alertPrefs.desktopApprovalDelaySeconds > 0 &&
            !presetDelays.contains(alertPrefs.desktopApprovalDelaySeconds)
        ) {
            add(
                StrategyOption(
                    muteApprovals = true,
                    delaySeconds = alertPrefs.desktopApprovalDelaySeconds,
                    title = desktopApprovalDelaySummary20(alertPrefs.desktopApprovalDelaySeconds),
                    subtitle = t20Alerts(
                        "来自宿主机自定义配置的延时补推间隔",
                        "來自宿主機自訂設定的延時補推間隔",
                        "Custom delayed fallback interval configured on the host gateway",
                        "ホストゲートウェイでカスタム設定された遅延再送間隔",
                        "Ana ağ geçidinde yapılandırılmış özel gecikmeli bildirim aralığı",
                        "Khoảng trễ gửi bù tùy chỉnh từ cấu hình máy chủ Gateway",
                        "호스트 게이트웨이에 사용자 지정된 지연 재알림 간격",
                        "Intervalo personalizado configurado no gateway do computador",
                        "Пользовательская задержка досылки из настроек шлюза",
                        "Intervalo personalizado configurado en el gateway del equipo",
                        "Benutzerdefinierte Verzögerung aus der Gateway-Konfiguration",
                        "Délai personnalisé configuré sur le gateway hôte",
                        "Jeda susulan kustom dari konfigurasi gateway host",
                        "ระยะเวลารอแจ้งเตือนซ้ำแบบกำหนดเองจากเกตเวย์โฮสต์",
                        "Intervallo ritardato personalizzato configurato sul gateway host",
                        "Własny czas opóźnienia skonfigurowany w bramce hosta",
                        "فاصل إشعار احتياطي مخصّص مُعدّ على البوابة المضيفة",
                        "Власна затримка надсилання з налаштувань шлюзу хоста",
                        "מרווח השהיה מותאם אישית שהוגדר ב-Gateway המארח",
                        "Selang masa tertunda tersuai yang dikonfigurasikan pada get laluan hos"
                    )
                )
            )
        }
        add(
            StrategyOption(
                muteApprovals = true,
                delaySeconds = 0,
                title = t20Alerts(
                    "始终静默（不补推）", "始終靜音（不補推）", "Always Mute (No Fallback)", "常にミュート（再送なし）", "Her Zaman Sessiz (Yedek Yok)",
                    "Luôn im lặng (Không gửi bù)", "항상 음소거 (지연 재전송 안 함)", "Sempre Silenciar (Sem Reenvio)", "Всегда тихо (без досылки)", "Siempre silenciar (sin reenvío)",
                    "Immer stumm (kein Nachsenden)", "Toujours muet (sans relance)", "Selalu Senyapkan (Tanpa Susulan)", "ปิดเสียงเสมอ (ไม่แจ้งเตือนซ้ำ)",
                    "Sempre silenzioso (senza ritardo)", "Zawsze wycisz (bez dosłania)", "كتم دائماً (دون إشعار احتياطي)",
                    "Завжди тихо (без досилання)", "השתקה תמידית (ללא גיבוי)", "Sentiasa Redam (Tiada Sandaran)"
                ),
                subtitle = t20Alerts(
                    "在席期间不补推审批，仅锁屏或离席后恢复提醒",
                    "在席期間不補推審核，僅鎖定或離席後恢復提醒",
                    "Never fall back to mobile while active; resumes only after locking or stepping away",
                    "在席中は承認通知を再送せず、ロックまたは離席後に通知を再開します",
                    "Masa başındayken yedek bildirim göndermez; kilitlenince veya ayrılınca açılır",
                    "Không gửi bù phê duyệt khi đang ngồi máy; chỉ bật lại khi khóa hoặc rời máy",
                    "자리 있을 때 지연 재알림을 보내지 않으며 잠금·자리 비움 후에만 재개합니다",
                    "Não reenvia aprovações enquanto ativo; retoma apenas ao bloquear ou se ausentar",
                    "Не досылать одобрения пока вы за ПК; возобновляется после блокировки или ухода",
                    "No reenvía aprobaciones mientras estás activo; se reanuda al bloquear o ausentarte",
                    "Kein Nachsenden am Desktop; erst nach Sperren oder Abwesenheit wieder aktiv",
                    "Aucune relance au bureau ; reprend uniquement au verrouillage ou en absence",
                    "Tanpa notifikasi susulan saat aktif; aktif kembali saat terkunci atau ditinggal",
                    "ไม่ส่งแจ้งเตือนซ้ำขณะใช้งานคอม จะกลับมาแจ้งเตือนเมื่อล็อกจอหรือไม่อยู่หน้าเครื่อง",
                    "Non invia notifiche mobili mentre sei attivo; riprende solo al blocco o in assenza",
                    "Nie dosyła powiadomień na telefon podczas pracy; wznawia dopiero po blokadzie lub odejściu",
                    "لا يرسل إشعاراً احتياطياً للهاتف أثناء النشاط، ويستأنف فقط بعد القفل أو المغادرة",
                    "Не надсилати на телефон під час роботи; відновлюється лише після блокування або відсутності",
                    "ללא גיבוי לנייד בזמן פעילות; מתחדש רק לאחר נעילה או התרחקות",
                    "Tiada penghantaran sandaran ke telefon semasa aktif; bersambung semula hanya selepas dikunci atau anda beredar"
                )
            )
        )
    }

    val recommendedLabel = t20Alerts(
        "推荐", "推薦", "Recommended", "推奨", "Önerilen",
        "Khuyên dùng", "권장", "Recomendado", "Рек.", "Rec.",
        "Empfohlen", "Recommandé", "Disarankan", "แนะนำ",
        "Consigliato", "Zalecane", "موصى به",
        "Рек.", "מומלץ", "Disyorkan"
    )

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        SettingsSection(
            title = t20Alerts(
                "延时补推间隔", "延時補推間隔", "Delayed Fallback Interval", "遅延再送の間隔", "Gecikmeli Bildirim Aralığı",
                "Khoảng trễ gửi bù", "지연 재알림 간격", "Intervalo de Reenvio", "Задержка досылки", "Intervalo de reenvío",
                "Verzögerung zum Nachsenden", "Délai avant relance", "Jeda Notifikasi Susulan", "ระยะเวลารอแจ้งเตือนซ้ำ",
                "Intervallo di notifica ritardata", "Opóźnienie powiadomienia zapasowego", "مهلة الإشعار الاحتياطي المؤجّل",
                "Затримка повторного сповіщення", "מרווח התראת גיבוי מושהית", "Selang Pemberitahuan Sandaran Tertunda"
            ),
            footer = syncError ?: t20Alerts(
                "仅在 Antigravity 位于桌面最前台时暂缓推送；若在电脑端完成审批则静默取消，若切离窗口、锁屏或离开电脑则立即补推，绝不漏批。",
                "僅在 Antigravity 位於桌面最前景時暫緩推送；若在電腦端完成審核則靜默取消，若切換視窗、鎖定或離開電腦則立即補推，絕不漏審。",
                "Defers only while Antigravity is the frontmost desktop window. Approving on desktop cancels silently; switching windows, locking, or stepping away pushes immediately.",
                "Antigravity が最前面ウィンドウにある間のみ保留します。PC側で処理すると静かにキャンセルされ、別アプリへの切替・ロック・離席時は即座にスマホへ通知されます。",
                "Yalnızca Antigravity en öndeyken erteler. Bilgisayarda onaylanırsa sessizce iptal edilir; pencere değiştirir, kilitler veya ayrılırsanız hemen bildirilir.",
                "Chỉ tạm hoãn khi Antigravity ở cửa sổ trên cùng. Xử lý trên máy tính sẽ tự hủy im lặng; chuyển cửa sổ, khóa hoặc rời máy sẽ gửi bù ngay.",
                "Antigravity가 최상단 창일 때만 보류합니다. PC에서 처리하면 조용히 취소되며 창 전환·잠금·자리 비움 시 즉시 휴대폰으로 보냅니다.",
                "Adia apenas com o Antigravity em primeiro plano. Aprovar no PC cancela em silêncio; trocar de janela, bloquear ou sair envia na hora.",
                "Откладывает только пока Antigravity активен на переднем плане. Одобрение на ПК тихо отменяет отправку; переключение окна, блокировка или уход сразу шлют уведомление.",
                "Pospone solo mientras Antigravity está en primer plano. Aprobar en el equipo cancela en silencio; cambiar de ventana, bloquear o ausentarte notifica al instante.",
                "Pausiert nur, solange Antigravity im Vordergrund ist. Freigabe am Desktop bricht still ab; Fensterwechsel, Sperren oder Abwesenheit senden sofort.",
                "Diffère uniquement tant qu'Antigravity est au premier plan. Valider sur l'ordinateur annule en silence ; changer de fenêtre, verrouiller ou partir alerte aussitôt.",
                "Hanya menunda saat Antigravity di jendela terdepan. Persetujuan di komputer otomatis membatalkan; pindah jendela, kunci layar, atau pergi akan mengirim segera.",
                "ชะลอเฉพาะเมื่อหน้าต่าง Antigravity อยู่ด้านหน้าสุด หากอนุมัติบนคอมจะยกเลิกเงียบๆ และจะแจ้งเตือนมือถือทันทีเมื่อสลับหน้าต่าง ล็อกจอ หรือลุกออกจากเครื่อง",
                "Sospende solo mentre Antigravity è la finestra desktop in primo piano. L'approvazione sul desktop annulla silenziosamente; cambiare finestra, bloccare o allontanarsi invia subito.",
                "Odracza tylko, gdy Antigravity jest aktywnym oknem na komputerze. Zatwierdzenie na komputerze anuluje po cichu; zmiana okna, blokada lub odejście wysyła powiadomienie natychmiast.",
                "يؤجّل التنبيه فقط أثناء كون Antigravity النافذة الأمامية. الموافقة على الحاسوب تلغي الإشعار بصمت؛ وتبديل النافذة أو القفل أو المغادرة يرسله فوراً.",
                "Відкладає лише поки Antigravity є активним вікном на комп’ютері. Схвалення на ПК тихо скасовує надсилання; зміна вікна, блокування чи відсутність одразу надсилають сповіщення.",
                "משהה רק כש-Antigravity הוא החלון הקדמי במחשב. אישור במחשב מבטל בשקט; מעבר חלון, נעילה או התרחקות שולחים התראה מיידית.",
                "Menangguhkan hanya semasa Antigravity ialah tetingkap desktop paling hadapan. Meluluskan di desktop membatalkan secara senyap; bertukar tetingkap, mengunci atau beredar akan menghantar pemberitahuan serta-merta."
            )
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                options.forEachIndexed { idx, opt ->
                    val selected = if (!opt.muteApprovals) {
                        !alertPrefs.desktopActiveMuteApprovals
                    } else {
                        alertPrefs.desktopActiveMuteApprovals &&
                            opt.delaySeconds != null &&
                            alertPrefs.desktopApprovalDelaySeconds == opt.delaySeconds
                    }
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable {
                                haptic.light()
                                onSelectStrategy(opt.muteApprovals, opt.delaySeconds)
                            }
                            .padding(horizontal = 16.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp)
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Text(
                                    text = opt.title,
                                    color = colors.textPrimary,
                                    fontSize = 15.sp,
                                    fontWeight = FontWeight.Medium
                                )
                                if (opt.isRecommended) {
                                    Box(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(999.dp))
                                            .background(colors.accentBlue.copy(alpha = 0.14f))
                                            .padding(horizontal = 6.dp, vertical = 2.dp)
                                    ) {
                                        Text(
                                            text = recommendedLabel,
                                            color = colors.accentBlue,
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.Medium
                                        )
                                    }
                                }
                            }
                            Text(
                                text = opt.subtitle,
                                color = colors.textSecondary,
                                fontSize = 12.sp,
                                lineHeight = 16.sp
                            )
                        }
                        if (selected) {
                            Icon(
                                imageVector = Icons.Default.Check,
                                contentDescription = null,
                                tint = colors.accentBlue,
                                modifier = Modifier.size(18.dp)
                            )
                        }
                    }
                    if (idx < options.lastIndex) {
                        HorizontalDivider(
                            color = colors.separator.copy(alpha = 0.35f),
                            thickness = 0.5.dp,
                            modifier = Modifier.padding(start = 16.dp)
                        )
                    }
                }
            }
        }
    }
}


@Composable
internal fun NotificationSoundsSubpageContent(prefs: PreferencesManager) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()
    val soundPlayer = remember { NotificationSoundPlayer() }

    DisposableEffect(Unit) {
        onDispose { soundPlayer.stop() }
    }

    val completeSound by prefs.notificationCompleteSoundFlow.collectAsState()
    val actionSound by prefs.notificationActionSoundFlow.collectAsState()
    val errorSound by prefs.notificationErrorSoundFlow.collectAsState()
    val completeSystemUri by prefs.notificationCompleteSystemSoundUriFlow.collectAsState()
    val actionSystemUri by prefs.notificationActionSystemSoundUriFlow.collectAsState()
    val errorSystemUri by prefs.notificationErrorSystemSoundUriFlow.collectAsState()
    val completeSystemTitle by prefs.notificationCompleteSystemSoundTitleFlow.collectAsState()
    val actionSystemTitle by prefs.notificationActionSystemSoundTitleFlow.collectAsState()
    val errorSystemTitle by prefs.notificationErrorSystemSoundTitleFlow.collectAsState()
    var pendingPickerCategoryKey by rememberSaveable { mutableStateOf<String?>(null) }

    fun openSystemNotificationSettings() {
        NotificationChannelManager.syncSoundChannels(context, prefs)
        val appNotifIntent = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).apply {
                putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)
            }
        } else {
            Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS).apply {
                data = Uri.fromParts("package", context.packageName, null)
            }
        }
        try {
            context.startActivity(appNotifIntent)
        } catch (_: ActivityNotFoundException) {
            runCatching {
                context.startActivity(
                    Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS).apply {
                        data = Uri.fromParts("package", context.packageName, null)
                    }
                )
            }
        }
    }

    fun selectSound(category: AlertSoundCategory, soundId: String) {
        haptic.light()
        when (category) {
            AlertSoundCategory.COMPLETE -> prefs.notificationCompleteSound = soundId
            AlertSoundCategory.ACTION -> prefs.notificationActionSound = soundId
            AlertSoundCategory.ERROR -> prefs.notificationErrorSound = soundId
        }
        soundPlayer.preview(context, soundId)
        NotificationChannelManager.syncSoundChannels(context, prefs)
        scope.launch {
            ApiClient.defaultInstance?.syncPushPreferencesToAllGateways(prefs)
        }
    }

    val ringtonePickerLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.StartActivityForResult()
    ) { result ->
        val category = AlertSoundCategory.fromWireKey(pendingPickerCategoryKey)
        pendingPickerCategoryKey = null
        if (category == null || result.resultCode != Activity.RESULT_OK) return@rememberLauncherForActivityResult

        val pickedUri: Uri? = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            result.data?.getParcelableExtra(RingtoneManager.EXTRA_RINGTONE_PICKED_URI, Uri::class.java)
        } else {
            @Suppress("DEPRECATION")
            result.data?.getParcelableExtra(RingtoneManager.EXTRA_RINGTONE_PICKED_URI)
        }
        val defaultUri = RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION)
        when (NotificationSoundOption.classifyPickedRingtoneUri(pickedUri?.toString(), defaultUri?.toString())) {
            NotificationSoundOption.SOUND_SILENCE -> {
                selectSound(category, NotificationSoundOption.SOUND_SILENCE)
            }
            NotificationSoundOption.SOUND_DEFAULT -> {
                selectSound(category, NotificationSoundOption.SOUND_DEFAULT)
            }
            else -> {
                val uri = pickedUri ?: return@rememberLauncherForActivityResult
                runCatching {
                    context.contentResolver.takePersistableUriPermission(
                        uri,
                        Intent.FLAG_GRANT_READ_URI_PERMISSION
                    )
                }
                haptic.light()
                val resolvedTitle = NotificationSoundPlayer.resolveRingtoneTitle(context, uri)
                prefs.setSystemPickedNotificationSound(category, uri.toString(), resolvedTitle)
                soundPlayer.previewUri(context, uri)
                NotificationChannelManager.syncSoundChannels(context, prefs)
                scope.launch {
                    ApiClient.defaultInstance?.syncPushPreferencesToAllGateways(prefs)
                }
            }
        }
    }

    fun openSystemSoundPicker(category: AlertSoundCategory) {
        haptic.light()
        soundPlayer.stop()
        pendingPickerCategoryKey = category.wireKey
        val defaultUri = RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION)
        val currentSound = when (category) {
            AlertSoundCategory.COMPLETE -> completeSound
            AlertSoundCategory.ACTION -> actionSound
            AlertSoundCategory.ERROR -> errorSound
        }
        val currentSystemUri = when (category) {
            AlertSoundCategory.COMPLETE -> completeSystemUri
            AlertSoundCategory.ACTION -> actionSystemUri
            AlertSoundCategory.ERROR -> errorSystemUri
        }
        val existingUri: Uri? = when (currentSound) {
            NotificationSoundOption.SOUND_SYSTEM_PICKED ->
                currentSystemUri?.let { runCatching { Uri.parse(it) }.getOrNull() } ?: defaultUri
            NotificationSoundOption.SOUND_SILENCE -> null
            else -> defaultUri
        }
        val pickerIntent = Intent(RingtoneManager.ACTION_RINGTONE_PICKER).apply {
            putExtra(RingtoneManager.EXTRA_RINGTONE_TYPE, RingtoneManager.TYPE_NOTIFICATION)
            putExtra(RingtoneManager.EXTRA_RINGTONE_TITLE, "选择系统提示音".loc)
            putExtra(RingtoneManager.EXTRA_RINGTONE_SHOW_DEFAULT, true)
            putExtra(RingtoneManager.EXTRA_RINGTONE_SHOW_SILENT, true)
            putExtra(RingtoneManager.EXTRA_RINGTONE_DEFAULT_URI, defaultUri)
            putExtra(RingtoneManager.EXTRA_RINGTONE_EXISTING_URI, existingUri)
        }
        try {
            ringtonePickerLauncher.launch(pickerIntent)
        } catch (_: ActivityNotFoundException) {
            pendingPickerCategoryKey = null
            openSystemNotificationSettings()
        }
    }

    fun previewSystemSound(rawUri: String?) {
        haptic.light()
        val parsed = rawUri?.trim()?.takeIf { it.isNotEmpty() }?.let { runCatching { Uri.parse(it) }.getOrNull() }
            ?: RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION)
        soundPlayer.previewUri(context, parsed)
    }

    val isCustom = completeSound != PreferencesManager.DEFAULT_COMPLETE_SOUND ||
        actionSound != PreferencesManager.DEFAULT_ACTION_SOUND ||
        errorSound != PreferencesManager.DEFAULT_ERROR_SOUND

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        NotificationSoundSection(
            title = "任务完成".loc,
            footer = "AI 完成全部步骤时播放。点击任意选项可立即试听并自动同步至网关。".loc,
            options = NotificationSoundOption.completeOptions,
            selectedId = completeSound,
            systemSoundTitle = completeSystemTitle,
            onSelect = { selectSound(AlertSoundCategory.COMPLETE, it) },
            onPickSystemSound = { openSystemSoundPicker(AlertSoundCategory.COMPLETE) },
            onPreviewSystemSound = { previewSystemSound(completeSystemUri) }
        )

        NotificationSoundSection(
            title = "需要确认".loc,
            footer = "命令审批、文件权限或计划待确认时播放，建议使用辨识度较高的提醒音。".loc,
            options = NotificationSoundOption.actionOptions,
            selectedId = actionSound,
            systemSoundTitle = actionSystemTitle,
            onSelect = { selectSound(AlertSoundCategory.ACTION, it) },
            onPickSystemSound = { openSystemSoundPicker(AlertSoundCategory.ACTION) },
            onPreviewSystemSound = { previewSystemSound(actionSystemUri) }
        )

        NotificationSoundSection(
            title = "失败与异常".loc,
            footer = "任务执行失败、长时间卡顿或服务离线异常时播放。".loc,
            options = NotificationSoundOption.errorOptions,
            selectedId = errorSound,
            systemSoundTitle = errorSystemTitle,
            onSelect = { selectSound(AlertSoundCategory.ERROR, it) },
            onPickSystemSound = { openSystemSoundPicker(AlertSoundCategory.ERROR) },
            onPreviewSystemSound = { previewSystemSound(errorSystemUri) }
        )

        SettingsSection(
            footer = "也可在系统通知设置中按类别单独指定本地铃声或震动方式。".loc
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                    .clickable {
                        haptic.light()
                        openSystemNotificationSettings()
                    }
                    .padding(horizontal = 16.dp, vertical = 14.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Text(
                    text = "在系统通知设置中调整".loc,
                    color = colors.textPrimary,
                    fontSize = 15.sp
                )
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.OpenInNew,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(16.dp)
                )
            }
        }

        if (isCustom) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                    .clickable {
                        haptic.light()
                        prefs.resetNotificationSoundsToDefault()
                        soundPlayer.preview(context, PreferencesManager.DEFAULT_COMPLETE_SOUND)
                        NotificationChannelManager.syncSoundChannels(context, prefs)
                        scope.launch {
                            ApiClient.defaultInstance?.syncPushPreferencesToAllGateways(prefs)
                        }
                    }
                    .padding(horizontal = 16.dp, vertical = 14.dp),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = "恢复默认提示音".loc,
                    color = colors.accentIndigo,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.Medium
                )
            }
        }

        Spacer(modifier = Modifier.height(16.dp))
    }
}

@Composable
internal fun NotificationSoundSection(
    title: String,
    footer: String,
    options: List<NotificationSoundOption>,
    selectedId: String,
    systemSoundTitle: String?,
    onSelect: (String) -> Unit,
    onPickSystemSound: () -> Unit,
    onPreviewSystemSound: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val isSystemPicked = selectedId == NotificationSoundOption.SOUND_SYSTEM_PICKED
    SettingsSection(title = title, footer = footer) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .background(colors.surface)
                .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
        ) {
            options.forEach { option ->
                val isSelected = selectedId == option.id
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { onSelect(option.id) }
                        .padding(horizontal = 16.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    Column(
                        modifier = Modifier.weight(1f),
                        verticalArrangement = Arrangement.spacedBy(2.dp)
                    ) {
                        Text(
                            text = option.displayName,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = if (isSelected) FontWeight.Medium else FontWeight.Normal
                        )
                        Text(
                            text = option.subtitle,
                            color = colors.textSecondary,
                            fontSize = 12.sp,
                            lineHeight = 16.sp
                        )
                    }

                    if (!option.isSilent) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.VolumeUp,
                            contentDescription = null,
                            tint = if (isSelected) colors.accentIndigo else colors.textMuted.copy(alpha = 0.65f),
                            modifier = Modifier.size(16.dp)
                        )
                    }

                    Icon(
                        imageVector = Icons.Default.Check,
                        contentDescription = null,
                        tint = colors.accentIndigo,
                        modifier = Modifier
                            .size(18.dp)
                            .alpha(if (isSelected) 1f else 0f)
                    )
                }
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
            }

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clickable { onPickSystemSound() }
                    .padding(horizontal = 16.dp, vertical = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(2.dp)
                ) {
                    Text(
                        text = if (isSystemPicked) {
                            systemSoundTitle?.trim()?.takeIf { it.isNotEmpty() } ?: "系统提示音".loc
                        } else {
                            "选择系统提示音".loc
                        },
                        color = colors.textPrimary,
                        fontSize = 15.sp,
                        fontWeight = if (isSystemPicked) FontWeight.Medium else FontWeight.Normal,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                    Text(
                        text = if (isSystemPicked) {
                            "系统提示音 · 点击重新选择".loc
                        } else {
                            "从手机系统铃声库挑选其他提示音".loc
                        },
                        color = colors.textSecondary,
                        fontSize = 12.sp,
                        lineHeight = 16.sp
                    )
                }

                if (isSystemPicked) {
                    Box(
                        modifier = Modifier
                            .clip(CircleShape)
                            .clickable { onPreviewSystemSound() }
                            .padding(4.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.VolumeUp,
                            contentDescription = null,
                            tint = colors.accentIndigo,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                    Icon(
                        imageVector = Icons.Default.Check,
                        contentDescription = null,
                        tint = colors.accentIndigo,
                        modifier = Modifier.size(18.dp)
                    )
                } else {
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(18.dp)
                    )
                }
            }
        }
    }
}

