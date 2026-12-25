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
internal fun AIAssistSubpageContent(
    status: com.antigravity.mobile.data.service.AIAssistStatusPayload,
    syncError: String?,
    isPaired: Boolean,
    onSyncError: (String?) -> Unit,
    onOpenEngineSettings: () -> Unit,
    onOpenDictationSettings: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()
    var showHooksDialog by remember { mutableStateOf(false) }
    var showAutoCompactDialog by remember { mutableStateOf(false) }
    var hooksCount by remember { mutableStateOf<Int?>(null) }
    LaunchedEffect(isPaired) {
        if (isPaired && !DemoGateway.isEnabled) {
            ApiClient.defaultInstance?.fetchLifecycleHooks()?.onSuccess { res ->
                hooksCount = res.hooks.size
            }
        }
    }
    val prefs = status.prefs

    fun applyPatch(optimistic: com.antigravity.mobile.data.service.AIAssistPrefsPayload, patch: kotlinx.serialization.json.JsonObject) {
        val prev = prefs
        com.antigravity.mobile.data.service.AIAssistCache.updatePrefs(optimistic)
        onSyncError(null)
        if (!isPaired) return
        scope.launch {
            val res = ApiClient.defaultInstance?.patchAIAssistPrefs(patch)
            if (res != null && res.isSuccess) {
                com.antigravity.mobile.data.service.AIAssistCache.update(res.getOrThrow())
            } else {
                com.antigravity.mobile.data.service.AIAssistCache.updatePrefs(prev)
                onSyncError(
                    when (L10n.currentLang) {
                        L10n.AppLang.EN -> "Sync failed. Check gateway connection."
                        L10n.AppLang.JA -> "同期に失敗しました。接続を確認してください。"
                        L10n.AppLang.TR -> "Eşitleme başarısız. Ağ geçidi bağlantısını kontrol edin."
                        L10n.AppLang.VI -> "Đồng bộ thất bại. Hãy kiểm tra kết nối Gateway."
                        L10n.AppLang.KO -> "동기화에 실패했어요. 게이트웨이 연결을 확인해 주세요."
                        L10n.AppLang.PT_BR -> "Falha ao sincronizar. Verifique a conexão com o gateway."
                        L10n.AppLang.RU -> "Ошибка синхронизации. Проверьте подключение к шлюзу."
                        L10n.AppLang.ES -> "Error al sincronizar. Verifica la conexión con el gateway."
                        L10n.AppLang.DE -> "Sync fehlgeschlagen. Gateway-Verbindung prüfen."
                        L10n.AppLang.FR -> "Échec de synchronisation. Vérifiez la connexion au gateway."
                        L10n.AppLang.ID -> "Sinkronisasi gagal. Periksa koneksi gateway."
                        L10n.AppLang.TH -> "ซิงก์ไม่สำเร็จ โปรดตรวจสอบการเชื่อมต่อเกตเวย์"
                        L10n.AppLang.IT -> "Sincronizzazione non riuscita. Verifica la connessione al gateway."
                        L10n.AppLang.PL -> "Synchronizacja nie powiodła się. Sprawdź połączenie z bramką."
                        L10n.AppLang.AR -> "فشلت المزامنة. تحقّق من الاتصال بالبوابة."
                        L10n.AppLang.UK -> "Помилка синхронізації. Перевірте підключення до шлюзу."
                        L10n.AppLang.HE -> "הסנכרון נכשל. בדוק את החיבור ל-Gateway."
                        L10n.AppLang.MS -> "Penyegerakan gagal. Semak sambungan get laluan."
                        L10n.AppLang.ZH_HANT -> "同步失敗，請檢查閘道連線"
                        L10n.AppLang.ZH -> "同步失败，请检查网关连接"
                    }
                )
            }
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        // Next-Prompt Suggestions section (visible for all languages including English)
        SettingsSection(
            title = when (L10n.currentLang) {
                L10n.AppLang.EN -> "Prompt Suggestions"
                L10n.AppLang.JA -> "プロンプト提案"
                L10n.AppLang.TR -> "İstem Önerileri"
                L10n.AppLang.VI -> "Gợi ý lệnh"
                L10n.AppLang.KO -> "프롬프트 제안"
                L10n.AppLang.PT_BR -> "Sugestões de Prompt"
                L10n.AppLang.RU -> "Подсказки промптов"
                L10n.AppLang.ES -> "Sugerencias de prompt"
                L10n.AppLang.DE -> "Prompt-Vorschläge"
                L10n.AppLang.FR -> "Suggestions de prompt"
                L10n.AppLang.ID -> "Saran Prompt"
                L10n.AppLang.TH -> "แนะนำพรอมต์"
                L10n.AppLang.IT -> "Suggerimenti prompt"
                L10n.AppLang.PL -> "Sugestie promptów"
                L10n.AppLang.AR -> "اقتراحات الأوامر"
                L10n.AppLang.UK -> "Підказки промптів"
                L10n.AppLang.HE -> "הצעות פרומפטים"
                L10n.AppLang.MS -> "Cadangan Prom"
                L10n.AppLang.ZH_HANT -> "提示詞建議"
                L10n.AppLang.ZH -> "提示词建议"
            },
            footer = when (L10n.currentLang) {
                L10n.AppLang.EN -> "Automatically hidden when approvals, Proceed/Continue buttons, or draft text are present."
                L10n.AppLang.JA -> "承認カード・続行ボタン表示中や下書き入力中は自動で非表示になります。"
                L10n.AppLang.TR -> "Onay kartları, Devam Et düğmeleri veya taslak metin varken otomatik olarak gizlenir."
                L10n.AppLang.VI -> "Tự động ẩn khi có thẻ phê duyệt, nút Tiếp tục hoặc văn bản nháp trong ô nhập."
                L10n.AppLang.KO -> "승인 카드, 계속 버튼 또는 입력 중인 초안이 있을 때 자동으로 숨겨져요."
                L10n.AppLang.PT_BR -> "Ocultado automaticamente quando há aprovações, botões Continuar ou rascunho digitado."
                L10n.AppLang.RU -> "Автоматически скрывается при наличии одобрений, кнопок «Продолжить» или набранного черновика."
                L10n.AppLang.ES -> "Se oculta automáticamente cuando hay aprobaciones, botones de Continuar o texto en borrador."
                L10n.AppLang.DE -> "Wird automatisch ausgeblendet, wenn Freigaben, Weiter-Buttons oder ein Entwurf vorhanden sind."
                L10n.AppLang.FR -> "Masqué automatiquement en présence d'approbations, de boutons Continuer ou d'un brouillon."
                L10n.AppLang.ID -> "Otomatis disembunyikan saat ada persetujuan, tombol Lanjutkan, atau draf teks."
                L10n.AppLang.TH -> "ซ่อนอัตโนมัติเมื่อมีการ์ดอนุมัติ ปุ่มดำเนินการต่อ หรือข้อความร่างในช่องพิมพ์"
                L10n.AppLang.IT -> "Nascosto automaticamente in presenza di approvazioni, pulsanti Continua o una bozza."
                L10n.AppLang.PL -> "Ukrywane automatycznie, gdy widoczne są zatwierdzenia, przyciski Kontynuuj lub wersja robocza."
                L10n.AppLang.AR -> "يُخفى تلقائياً عند وجود بطاقات موافقة أو أزرار المتابعة أو نص مسودة."
                L10n.AppLang.UK -> "Автоматично приховується за наявності схвалень, кнопок «Продовжити» або набраної чернетки."
                L10n.AppLang.HE -> "מוסתר אוטומטית כשיש אישורים, כפתורי המשך או טקסט טיוטה."
                L10n.AppLang.MS -> "Disembunyikan secara automatik apabila terdapat kelulusan, butang Teruskan atau teks draf."
                L10n.AppLang.ZH_HANT -> "存在審核卡片、Proceed/Continue 按鈕或輸入框已有草稿時自動隱藏，避免打擾。"
                L10n.AppLang.ZH -> "存在审批卡片、Proceed/Continue 按钮或输入框已有草稿时自动隐藏，避免打扰。"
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
                    title = when (L10n.currentLang) {
                        L10n.AppLang.EN -> "Next-Prompt Suggestions"
                        L10n.AppLang.JA -> "次のプロンプト提案"
                        L10n.AppLang.TR -> "Sonraki İstem Önerileri"
                        L10n.AppLang.VI -> "Gợi ý lệnh tiếp theo"
                        L10n.AppLang.KO -> "다음 프롬프트 제안"
                        L10n.AppLang.PT_BR -> "Sugestões de Próximo Prompt"
                        L10n.AppLang.RU -> "Подсказки следующего шага"
                        L10n.AppLang.ES -> "Sugerencias del siguiente prompt"
                        L10n.AppLang.DE -> "Folge-Prompt-Vorschläge"
                        L10n.AppLang.FR -> "Suggestions du prochain prompt"
                        L10n.AppLang.ID -> "Saran Prompt Berikutnya"
                        L10n.AppLang.TH -> "แนะนำพรอมต์ถัดไป"
                        L10n.AppLang.IT -> "Suggerimenti prossimo prompt"
                        L10n.AppLang.PL -> "Sugestie kolejnego promptu"
                        L10n.AppLang.AR -> "اقتراح الأمر التالي"
                        L10n.AppLang.UK -> "Підказки наступного кроку"
                        L10n.AppLang.HE -> "הצעות לפרומפט הבא"
                        L10n.AppLang.MS -> "Cadangan Prom Seterusnya"
                        L10n.AppLang.ZH_HANT -> "下一步提示詞建議"
                        L10n.AppLang.ZH -> "下一步提示词建议"
                    },
                    subtitle = when (L10n.currentLang) {
                        L10n.AppLang.EN -> "Predict 1 concise follow-up suggestion after each turn"
                        L10n.AppLang.JA -> "各ターンの完了後に次の指示を1件軽量予測します"
                        L10n.AppLang.TR -> "Her turdan sonra 1 kısa takip önerisi tahmin eder"
                        L10n.AppLang.VI -> "Dự đoán 1 gợi ý ngắn gọn sau mỗi lượt trả lời"
                        L10n.AppLang.KO -> "각 턴이 끝난 후 간결한 후속 제안 1건을 예측해요"
                        L10n.AppLang.PT_BR -> "Prevê 1 sugestão concisa de continuação após cada turno"
                        L10n.AppLang.RU -> "Предлагает 1 краткое продолжение после каждого ответа"
                        L10n.AppLang.ES -> "Predice 1 sugerencia breve de seguimiento tras cada turno"
                        L10n.AppLang.DE -> "Schlägt nach jeder Antwort 1 kurze Folgeaktion vor"
                        L10n.AppLang.FR -> "Propose 1 suggestion concise après chaque réponse"
                        L10n.AppLang.ID -> "Memprediksi 1 saran tindak lanjut singkat setelah tiap giliran"
                        L10n.AppLang.TH -> "คาดการณ์คำแนะนำต่อเนื่องแบบสั้น 1 รายการหลังจบแต่ละรอบ"
                        L10n.AppLang.IT -> "Prevede 1 breve suggerimento successivo dopo ogni risposta"
                        L10n.AppLang.PL -> "Przewiduje 1 zwięzłą podpowiedź po każdej odpowiedzi"
                        L10n.AppLang.AR -> "يقترح متابعة واحدة موجزة بعد كل رد"
                        L10n.AppLang.UK -> "Пропонує 1 стисле продовження після кожної відповіді"
                        L10n.AppLang.HE -> "חוזה הצעת המשך תמציתית אחת לאחר כל תגובה"
                        L10n.AppLang.MS -> "Meramalkan 1 cadangan susulan ringkas selepas setiap giliran"
                        L10n.AppLang.ZH_HANT -> "每輪回覆完成後輕量預測 1 條建議膠囊"
                        L10n.AppLang.ZH -> "每轮回复完成后轻量预测 1 条建议胶囊"
                    },
                    checked = prefs.nextPromptEnabled,
                    enabled = isPaired && status.available,
                    onCheckedChange = { enabled ->
                        haptic.light()
                        applyPatch(
                            prefs.copy(nextPromptEnabled = enabled),
                            buildJsonObject { put("nextPromptEnabled", enabled) }
                        )
                    }
                )
                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )
                val appContext = LocalContext.current
                val appPrefs = remember(appContext) { com.antigravity.mobile.data.service.PreferencesManager.shared(appContext) }
                val tapToSend by appPrefs.suggestedReplyTapToSendFlow.collectAsState()
                CompactSubpageToggleRow(
                    title = "轻点提示词直接发送".loc,
                    subtitle = "开启后轻点建议胶囊直接发送上屏；关闭时轻点填框、长按发送".loc,
                    checked = tapToSend,
                    enabled = true,
                    onCheckedChange = { enabled ->
                        haptic.light()
                        appPrefs.suggestedReplyTapToSend = enabled
                    }
                )
            }
        }

        // Long-Session Post-Compact Rehydration + Lifecycle Hooks section
        SettingsSection(
            title = when (L10n.currentLang) {
                L10n.AppLang.EN -> "Long-Session Continuity"
                L10n.AppLang.JA -> "長尺セッション保護"
                L10n.AppLang.TR -> "Uzun Oturum Sürekliliği"
                L10n.AppLang.VI -> "Duy trì ngữ cảnh phiên dài"
                L10n.AppLang.KO -> "긴 세션 연속성 유지"
                L10n.AppLang.PT_BR -> "Continuidade de Sessão Longa"
                L10n.AppLang.RU -> "Непрерывность длинных чатов"
                L10n.AppLang.ES -> "Continuidad de sesiones largas"
                L10n.AppLang.DE -> "Kontinuität langer Sitzungen"
                L10n.AppLang.FR -> "Continuité des longues sessions"
                L10n.AppLang.ID -> "Kontinuitas Sesi Panjang"
                L10n.AppLang.TH -> "ความต่อเนื่องของเซสชันยาว"
                L10n.AppLang.IT -> "Continuità sessioni lunghe"
                L10n.AppLang.PL -> "Ciągłość długich sesji"
                L10n.AppLang.AR -> "استمرارية الجلسات الطويلة"
                L10n.AppLang.UK -> "Безперервність довгих сесій"
                L10n.AppLang.HE -> "רציפות הפעלות ארוכות"
                L10n.AppLang.MS -> "Kesinambungan Sesi Panjang"
                L10n.AppLang.ZH_HANT -> "長對話防失憶"
                L10n.AppLang.ZH -> "长会话防失忆"
            },
            footer = when (L10n.currentLang) {
                L10n.AppLang.EN -> "Registers a local Antigravity PreInvocation hook in ~/.gemini/config/hooks.json. After /compact or auto-compaction, injects recent user turns and modified files once on the next turn."
                L10n.AppLang.JA -> "ローカルの ~/.gemini/config/hooks.json に PreInvocation フックを登録します。圧縮後の次ターンで直近の会話と変更ファイル要点を1回だけ自動復元します。"
                L10n.AppLang.TR -> "~/.gemini/config/hooks.json içinde yerel bir Antigravity PreInvocation kancası kaydeder. /compact veya otomatik sıkıştırma sonrasında, sonraki turda son kullanıcı mesajlarını ve değişen dosyaları bir kez geri yükler."
                L10n.AppLang.VI -> "Đăng ký hook PreInvocation cục bộ trong ~/.gemini/config/hooks.json. Sau /compact hoặc tự động nén, tự chèn lại các lượt gần nhất và tệp đã sửa một lần ở lượt kế tiếp."
                L10n.AppLang.KO -> "로컬 ~/.gemini/config/hooks.json에 Antigravity PreInvocation 훅을 등록해요. /compact 또는 자동 압축 후 다음 턴에 최근 요청과 수정된 파일을 1회 자동 재주입해요."
                L10n.AppLang.PT_BR -> "Registra um hook PreInvocation local em ~/.gemini/config/hooks.json. Após /compact ou compactação automática, reinjeta turnos recentes e arquivos alterados uma vez no próximo turno."
                L10n.AppLang.RU -> "Регистрирует локальный PreInvocation-хук в ~/.gemini/config/hooks.json. После /compact или автосжатия один раз подставляет последние запросы и изменённые файлы в следующий ход."
                L10n.AppLang.ES -> "Registra un hook PreInvocation local en ~/.gemini/config/hooks.json. Tras /compact o compactación automática, reinyecta los turnos recientes y archivos modificados una vez en el siguiente turno."
                L10n.AppLang.DE -> "Registriert einen lokalen PreInvocation-Hook in ~/.gemini/config/hooks.json. Nach /compact oder Auto-Komprimierung werden letzte Eingaben und geänderte Dateien einmalig im nächsten Zug eingefügt."
                L10n.AppLang.FR -> "Enregistre un hook local PreInvocation dans ~/.gemini/config/hooks.json. Après /compact ou compactage automatique, réinjecte une fois les derniers échanges et fichiers modifiés au tour suivant."
                L10n.AppLang.ID -> "Mendaftarkan hook PreInvocation lokal di ~/.gemini/config/hooks.json. Setelah /compact atau pemadatan otomatis, menyisipkan ulang giliran terbaru dan file yang diubah satu kali pada giliran berikutnya."
                L10n.AppLang.TH -> "ลงทะเบียน PreInvocation hook ในเครื่องที่ ~/.gemini/config/hooks.json หลัง /compact หรือบีบอัดอัตโนมัติ จะเติมบริบทล่าสุดและไฟล์ที่แก้ไขกลับเข้าไปหนึ่งครั้งในรอบถัดไป"
                L10n.AppLang.IT -> "Registra un hook locale PreInvocation in ~/.gemini/config/hooks.json. Dopo /compact o la compattazione automatica, reinserisce una volta i turni recenti e i file modificati al turno successivo."
                L10n.AppLang.PL -> "Rejestruje lokalny hook PreInvocation w ~/.gemini/config/hooks.json. Po /compact lub autokompakcji jednorazowo wstrzykuje ostatnie wypowiedzi i zmodyfikowane pliki w kolejnym kroku."
                L10n.AppLang.AR -> "يسجّل PreInvocation hook محلياً في ~/.gemini/config/hooks.json. بعد /compact أو الضغط التلقائي، يُعيد حقن أحدث الجولات والملفات المعدّلة مرة واحدة في الجولة التالية."
                L10n.AppLang.UK -> "Реєструє локальний PreInvocation-хук у ~/.gemini/config/hooks.json. Після /compact або автостиснення одноразово додає останні запити та змінені файли в наступному кроці."
                L10n.AppLang.HE -> "רושם PreInvocation hook מקומי ב-~/.gemini/config/hooks.json. לאחר /compact או דחיסה אוטומטית, מזריק פעם אחת את הפניות האחרונות והקבצים שנערכו בתור הבא."
                L10n.AppLang.MS -> "Mendaftarkan cangkuk PreInvocation tempatan dalam ~/.gemini/config/hooks.json. Selepas /compact atau pemadatan automatik, menyuntik semula giliran terkini dan fail yang diubah sekali pada giliran seterusnya."
                L10n.AppLang.ZH_HANT -> "在本機 ~/.gemini/config/hooks.json 註冊輕量原生 Hook；觸發 /compact 或自動壓縮後，下一次呼叫前自動回填近期需求、變更檔案與未完成項（僅注入一次，不額外消耗模型呼叫）。"
                L10n.AppLang.ZH -> "在本机 ~/.gemini/config/hooks.json 注册轻量原生 Hook；触发 /compact 或自动压缩后，下一次调用前自动回灌近期需求、改动文件与未完成项（仅注入一次，不额外消耗模型调用）。"
            }
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                val acSummary = run {
                    val mode = prefs.normalizedAutoCompactMode
                    if (mode == "off") {
                        "已关闭".loc
                    } else {
                        val modeLabel = if (mode == "notify") "仅推送提醒".loc else "自动压缩".loc
                        val pctStr = L10n.formatPercent(prefs.effectiveAutoCompactThresholdPercent.toDouble())
                        val tok = prefs.effectiveAutoCompactThresholdTokens
                        val threshold = if (tok > 0L) "$pctStr / ${tok / 1000L}K" else pctStr
                        val formattedThreshold = if (L10n.isRtl) "\u2066$threshold\u2069" else threshold
                        "$modeLabel · $formattedThreshold"
                    }
                }
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable(enabled = isPaired && !DemoGateway.isEnabled) {
                            haptic.light()
                            showAutoCompactDialog = true
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
                        Text(
                            text = "自动压缩上下文".loc,
                            color = colors.textPrimary,
                            fontSize = 14.5.sp,
                            fontWeight = FontWeight.Medium
                        )
                        Text(
                            text = "上下文达阈值或闲置缓存冷却后自动提醒或压缩，共享下方项目范围".loc,
                            color = colors.textMuted,
                            fontSize = 11.5.sp
                        )
                    }
                    Row(
                        modifier = Modifier.widthIn(max = 156.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Text(
                            text = acSummary,
                            color = colors.textSecondary,
                            fontSize = 13.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))
                CompactSubpageToggleRow(
                    title = when (L10n.currentLang) {
                        L10n.AppLang.EN -> "Auto-Rehydrate After Compact"
                        L10n.AppLang.JA -> "圧縮後にコンテキストを自動復元"
                        L10n.AppLang.TR -> "Sıkıştırma Sonrası Otomatik Geri Yükle"
                        L10n.AppLang.VI -> "Tự khôi phục sau khi nén"
                        L10n.AppLang.KO -> "압축 후 컨텍스트 자동 복원"
                        L10n.AppLang.PT_BR -> "Reidratar Após Compactação"
                        L10n.AppLang.RU -> "Автовосстановление после сжатия"
                        L10n.AppLang.ES -> "Rehidratar tras compactación"
                        L10n.AppLang.DE -> "Nach Komprimierung wiederherstellen"
                        L10n.AppLang.FR -> "Restaurer après compactage"
                        L10n.AppLang.ID -> "Pulihkan Otomatis Usai Pemadatan"
                        L10n.AppLang.TH -> "กู้คืนบริบทอัตโนมัติหลังบีบอัด"
                        L10n.AppLang.IT -> "Ripristina dopo compattazione"
                        L10n.AppLang.PL -> "Przywracaj po kompakcji"
                        L10n.AppLang.AR -> "استعادة السياق بعد الضغط"
                        L10n.AppLang.UK -> "Автовідновлення після стиснення"
                        L10n.AppLang.HE -> "שחזור הקשר לאחר דחיסה"
                        L10n.AppLang.MS -> "Pulihkan Konteks Selepas Pemadatan"
                        L10n.AppLang.ZH_HANT -> "壓縮後自動回填上下文"
                        L10n.AppLang.ZH -> "压缩后自动回灌上下文"
                    },
                    subtitle = when {
                        prefs.postCompactRehydrateEnabled && status.rehydrateHookInstalled -> when (L10n.currentLang) {
                            L10n.AppLang.EN -> "PreInvocation hook installed in hooks.json"
                            L10n.AppLang.JA -> "hooks.json に登録済み"
                            L10n.AppLang.TR -> "PreInvocation kancası hooks.json'da kurulu"
                            L10n.AppLang.VI -> "Đã cài hook PreInvocation trong hooks.json"
                            L10n.AppLang.KO -> "hooks.json에 PreInvocation 훅 설치됨"
                            L10n.AppLang.PT_BR -> "Hook PreInvocation instalado em hooks.json"
                            L10n.AppLang.RU -> "PreInvocation-хук установлен в hooks.json"
                            L10n.AppLang.ES -> "Hook PreInvocation instalado en hooks.json"
                            L10n.AppLang.DE -> "PreInvocation-Hook in hooks.json installiert"
                            L10n.AppLang.FR -> "Hook PreInvocation installé dans hooks.json"
                            L10n.AppLang.ID -> "Hook PreInvocation terpasang di hooks.json"
                            L10n.AppLang.TH -> "ติดตั้ง PreInvocation hook ใน hooks.json แล้ว"
                            L10n.AppLang.IT -> "Hook PreInvocation installato in hooks.json"
                            L10n.AppLang.PL -> "Hook PreInvocation zainstalowany w hooks.json"
                            L10n.AppLang.AR -> "تم تثبيت PreInvocation hook في hooks.json"
                            L10n.AppLang.UK -> "PreInvocation-хук встановлено у hooks.json"
                            L10n.AppLang.HE -> "PreInvocation hook מותקן ב-hooks.json"
                            L10n.AppLang.MS -> "Cangkuk PreInvocation dipasang dalam hooks.json"
                            L10n.AppLang.ZH_HANT -> "已在本機 hooks.json 註冊生效"
                            L10n.AppLang.ZH -> "已在本机 hooks.json 注册生效"
                        }
                        else -> when (L10n.currentLang) {
                            L10n.AppLang.EN -> "Preserve recent intent & edited files after compaction"
                            L10n.AppLang.JA -> "圧縮後の文脈欠落を防ぐネイティブフック"
                            L10n.AppLang.TR -> "Sıkıştırma sonrası son amacı ve düzenlenen dosyaları korur"
                            L10n.AppLang.VI -> "Giữ lại yêu cầu gần nhất & tệp đã sửa sau khi nén"
                            L10n.AppLang.KO -> "압축 후 최근 의도와 편집한 파일 요약 유지"
                            L10n.AppLang.PT_BR -> "Preserva intenção recente e arquivos editados após compactar"
                            L10n.AppLang.RU -> "Сохраняет недавнюю цель и изменённые файлы после сжатия"
                            L10n.AppLang.ES -> "Conserva la intención reciente y archivos editados tras compactar"
                            L10n.AppLang.DE -> "Bewahrt aktuelles Ziel & bearbeitete Dateien nach Komprimierung"
                            L10n.AppLang.FR -> "Conserve l'objectif récent et les fichiers modifiés après compactage"
                            L10n.AppLang.ID -> "Menjaga tujuan terakhir & file yang diubah setelah pemadatan"
                            L10n.AppLang.TH -> "รักษาบริบทล่าสุดและไฟล์ที่แก้ไขหลังการบีบอัด"
                            L10n.AppLang.IT -> "Conserva l'intento recente e i file modificati dopo la compattazione"
                            L10n.AppLang.PL -> "Zachowuje ostatni cel i edytowane pliki po kompakcji"
                            L10n.AppLang.AR -> "يحفظ الهدف الأخير والملفات المعدّلة بعد الضغط"
                            L10n.AppLang.UK -> "Зберігає останню мету та змінені файли після стиснення"
                            L10n.AppLang.HE -> "שומר את הכוונה האחרונה והקבצים שנערכו לאחר דחיסה"
                            L10n.AppLang.MS -> "Mengekalkan tujuan terkini & fail yang disunting selepas pemadatan"
                            L10n.AppLang.ZH_HANT -> "壓縮後保留近期上下文與編輯檔案要點"
                            L10n.AppLang.ZH -> "压缩后保留近期上下文与编辑文件要点"
                        }
                    },
                    checked = prefs.postCompactRehydrateEnabled,
                    enabled = isPaired,
                    onCheckedChange = { enabled ->
                        haptic.light()
                        applyPatch(
                            prefs.copy(postCompactRehydrateEnabled = enabled),
                            buildJsonObject { put("postCompactRehydrateEnabled", enabled) }
                        )
                    }
                )
                if (isPaired && !DemoGateway.isEnabled) {
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable {
                                haptic.light()
                                showHooksDialog = true
                            }
                            .padding(horizontal = 16.dp, vertical = 14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
                            Text(
                                text = "生命周期 Hooks".loc,
                                color = colors.textPrimary,
                                fontSize = 14.5.sp,
                                fontWeight = FontWeight.Medium
                            )
                            Text(
                                text = "全局、工作区与插件只读 Hooks · Fail-Open".loc,
                                color = colors.textMuted,
                                fontSize = 11.5.sp
                            )
                        }
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Text(
                                text = hooksCount?.let { "%d 项".loc(it) } ?: "查看".loc,
                                color = colors.textSecondary,
                                fontSize = 13.5.sp
                            )
                            Icon(
                                imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                contentDescription = null,
                                tint = colors.textMuted,
                                modifier = Modifier.size(18.dp)
                            )
                        }
                    }
                }
            }
        }
        if (showAutoCompactDialog) {
            AutoCompactSettingsDialog(
                prefs = prefs,
                onDismiss = { showAutoCompactDialog = false },
                onPatch = { optimistic, patch -> applyPatch(optimistic, patch) }
            )
        }

        // Primary Inference Engine Navigation Entry (drives Next-Prompt; Smart Translation follows by default)
        SettingsSection(
            title = when (L10n.currentLang) {
                L10n.AppLang.EN -> "Inference Engine"
                L10n.AppLang.JA -> "推論エンジン"
                L10n.AppLang.TR -> "Çıkarım Motoru"
                L10n.AppLang.VI -> "Công cụ suy luận"
                L10n.AppLang.KO -> "추론 엔진"
                L10n.AppLang.PT_BR -> "Motor de Inferência"
                L10n.AppLang.RU -> "Движок инференса"
                L10n.AppLang.ES -> "Motor de inferencia"
                L10n.AppLang.DE -> "Inferenz-Engine"
                L10n.AppLang.FR -> "Moteur d'inférence"
                L10n.AppLang.ID -> "Mesin Inferensi"
                L10n.AppLang.TH -> "เอนจินประมวลผล"
                L10n.AppLang.IT -> "Motore di inferenza"
                L10n.AppLang.PL -> "Silnik wnioskowania"
                L10n.AppLang.AR -> "محرك الاستدلال"
                L10n.AppLang.UK -> "Рушій інференсу"
                L10n.AppLang.HE -> "מנוע הסקה"
                L10n.AppLang.MS -> "Enjin Inferens"
                L10n.AppLang.ZH_HANT -> "推論引擎"
                L10n.AppLang.ZH -> "推理引擎"
            },
            footer = syncError ?: when {
                status.usingCustomEngine -> when (L10n.currentLang) {
                    L10n.AppLang.EN -> "Using your custom API engine (${status.modelName.ifBlank { "Custom" }}). Runs through your local gateway without consuming Antigravity quota."
                    L10n.AppLang.JA -> "独自の API エンジン（${status.modelName.ifBlank { "カスタム" }}）を使用中です。Antigravity のクォータを消費せずにローカルゲートウェイ経由で実行されます。"
                    L10n.AppLang.TR -> "Özel API motorunuz kullanılıyor (${status.modelName.ifBlank { "Özel" }}). Antigravity kotasını harcamadan yerel ağ geçidiniz üzerinden çalışır."
                    L10n.AppLang.VI -> "Đang dùng công cụ API tùy chỉnh (${status.modelName.ifBlank { "Tùy chỉnh" }}). Chạy qua Gateway cục bộ và không tiêu tốn hạn mức Antigravity."
                    L10n.AppLang.KO -> "사용자 지정 API 엔진(${status.modelName.ifBlank { "사용자 지정" }})을 사용 중이에요. Antigravity 할당량을 소비하지 않고 로컬 게이트웨이로 실행돼요."
                    L10n.AppLang.PT_BR -> "Usando sua API personalizada (${status.modelName.ifBlank { "Personalizada" }}). Executa pelo gateway local sem consumir cota do Antigravity."
                    L10n.AppLang.RU -> "Используется ваш API (${status.modelName.ifBlank { "Свой" }}). Работает через локальный шлюз без расхода квоты Antigravity."
                    L10n.AppLang.ES -> "Usando tu motor API personalizado (${status.modelName.ifBlank { "Personalizada" }}). Se ejecuta vía tu gateway local sin consumir cuota de Antigravity."
                    L10n.AppLang.DE -> "Eigene API aktiv (${status.modelName.ifBlank { "Eigene" }}). Läuft über dein lokales Gateway ohne Antigravity-Kontingent zu verbrauchen."
                    L10n.AppLang.FR -> "Votre API personnalisée est active (${status.modelName.ifBlank { "Personnalisée" }}). Exécutée via votre gateway local sans consommer de quota Antigravity."
                    L10n.AppLang.ID -> "Menggunakan mesin API kustom Anda (${status.modelName.ifBlank { "Kustom" }}). Berjalan lewat gateway lokal tanpa memakai kuota Antigravity."
                    L10n.AppLang.TH -> "กำลังใช้เอ็นจิน API กำหนดเอง (${status.modelName.ifBlank { "กำหนดเอง" }}) ทำงานผ่านเกตเวย์ในเครื่องโดยไม่ใช้โควตา Antigravity"
                    L10n.AppLang.IT -> "In uso il tuo motore API personalizzato (${status.modelName.ifBlank { "Personalizzata" }}). Funziona tramite il gateway locale senza consumare quota Antigravity."
                    L10n.AppLang.PL -> "Używany jest własny silnik API (${status.modelName.ifBlank { "Własne" }}). Działa przez lokalną bramkę bez zużywania limitu Antigravity."
                    L10n.AppLang.AR -> "يتم استخدام محرك API المخصّص لديك (${status.modelName.ifBlank { "مخصّص" }}). يعمل عبر البوابة المحلية دون استهلاك حصة Antigravity."
                    L10n.AppLang.UK -> "Використовується ваш власний API (${status.modelName.ifBlank { "Власний" }}). Працює через локальний шлюз без витрати квоти Antigravity."
                    L10n.AppLang.HE -> "נעשה שימוש במנוע ה-API המותאם שלך (${status.modelName.ifBlank { "מותאם" }}). פועל דרך ה-Gateway המקומי ללא צריכת מכסת Antigravity."
                    L10n.AppLang.MS -> "Menggunakan enjin API tersuai anda (${status.modelName.ifBlank { "Tersuai" }}). Dijalankan melalui get laluan tempatan tanpa menggunakan kuota Antigravity."
                    L10n.AppLang.ZH_HANT -> "目前已切換至自訂 API 通道（${status.modelName.ifBlank { "自訂引擎" }}），由本機閘道直連執行，不佔用 Antigravity 額度。"
                    L10n.AppLang.ZH -> "当前已切换至自有 API 通道（${status.modelName.ifBlank { "自定义引擎" }}），由本机网关直连执行，不占用 Antigravity 额度。"
                }
                !status.available -> when (L10n.currentLang) {
                    L10n.AppLang.EN -> "Tap above to configure your own API key to use AI Assist. Antigravity Built-in is never used unless explicitly selected."
                    L10n.AppLang.JA -> "上から独自の API キーを設定して AI アシストをご利用ください（手動選択しない限り内蔵 API は使用されません）。"
                    L10n.AppLang.TR -> "AI Yardım için yukarıdan kendi API anahtarınızı yapılandırın. Açıkça seçilmedikçe Antigravity Yerleşik kullanılmaz."
                    L10n.AppLang.VI -> "Chạm phía trên để cấu hình API Key riêng khi dùng Trợ lý AI."
                    L10n.AppLang.KO -> "위에서 직접 API 키를 설정해 AI 어시스트를 사용해 주세요."
                    L10n.AppLang.PT_BR -> "Toque acima para configurar sua API Key para o Assistente de IA."
                    L10n.AppLang.RU -> "Нажмите выше, чтобы настроить свой API-ключ для ИИ-ассистента."
                    L10n.AppLang.ES -> "Toca arriba para configurar tu propia API Key para el Asistente IA."
                    L10n.AppLang.DE -> "Tippe oben, um einen eigenen API-Schlüssel für den KI-Assistenten einzurichten."
                    L10n.AppLang.FR -> "Touchez ci-dessus pour configurer votre propre clé API pour l'Assistant IA."
                    L10n.AppLang.ID -> "Ketuk di atas untuk mengatur API key sendiri bagi Asisten AI."
                    L10n.AppLang.TH -> "แตะด้านบนเพื่อตั้งค่า API key ของคุณเองสำหรับผู้ช่วย AI"
                    L10n.AppLang.IT -> "Tocca sopra per configurare la tua API key per l'Assistente AI."
                    L10n.AppLang.PL -> "Stuknij powyżej, aby skonfigurować własny klucz API dla Asystenta AI."
                    L10n.AppLang.AR -> "اضغط أعلاه لإعداد مفتاح API الخاص بك لاستخدام مساعد AI."
                    L10n.AppLang.UK -> "Натисніть вище, щоб налаштувати власний API-ключ для ШІ-помічника."
                    L10n.AppLang.HE -> "הקש למעלה כדי להגדיר מפתח API משלך עבור עוזר AI."
                    L10n.AppLang.MS -> "Ketik di atas untuk mengkonfigurasi kunci API anda sendiri bagi Pembantu AI."
                    L10n.AppLang.ZH_HANT -> "請點進上方設定自訂 API Key 後使用智慧輔助（除非主動選擇 Antigravity 內建，否則不會使用內建介面）。"
                    L10n.AppLang.ZH -> "请点进上方配置自有 API Key 后使用智能辅助（除非主动选择 Antigravity 内置，否则不会使用内置接口）。"
                }
                else -> when (L10n.currentLang) {
                    L10n.AppLang.EN -> "Defaults to a custom OpenAI-compatible API engine (bring your own API key). You can also switch to Gemini, Anthropic, or Antigravity Built-in above."
                    L10n.AppLang.JA -> "既定では独自の OpenAI 互換 API エンジンを使用します（API キーを設定してください）。上から Gemini / Anthropic / Antigravity 内蔵にも切り替えられます。"
                    L10n.AppLang.TR -> "Varsayılan olarak özel OpenAI uyumlu API motoru kullanılır (kendi API anahtarınızı girin). Yukarıdan Gemini, Anthropic veya Antigravity Yerleşik seçeneğine de geçebilirsiniz."
                    L10n.AppLang.VI -> "Mặc định dùng API tương thích OpenAI tùy chỉnh (nhập API Key riêng). Bạn cũng có thể chuyển sang Gemini, Anthropic hoặc Tích hợp Antigravity ở trên."
                    L10n.AppLang.KO -> "기본값은 OpenAI 호환 사용자 지정 API 엔진이에요(직접 API 키 입력). 위에서 Gemini, Anthropic 또는 Antigravity 내장으로 전환할 수도 있어요."
                    L10n.AppLang.PT_BR -> "Usa por padrão uma API compatível com OpenAI (traga sua própria chave). Você também pode alternar para Gemini, Anthropic ou Integrado Antigravity acima."
                    L10n.AppLang.RU -> "По умолчанию используется свой OpenAI-совместимый API (укажите API-ключ). Выше можно переключиться на Gemini, Anthropic или встроенный Antigravity."
                    L10n.AppLang.ES -> "Usa por defecto una API compatible con OpenAI (con tu propia clave). También puedes cambiar a Gemini, Anthropic o Integrado de Antigravity arriba."
                    L10n.AppLang.DE -> "Standardmäßig wird eine eigene OpenAI-kompatible API genutzt (eigener API-Key). Oben kannst du auch zu Gemini, Anthropic oder Antigravity integriert wechseln."
                    L10n.AppLang.FR -> "Utilise par défaut une API compatible OpenAI (avec votre propre clé). Vous pouvez aussi choisir Gemini, Anthropic ou Antigravity intégré ci-dessus."
                    L10n.AppLang.ID -> "Secara default memakai mesin API kustom kompatibel OpenAI (dengan API key sendiri). Di atas Anda juga bisa beralih ke Gemini, Anthropic, atau Bawaan Antigravity."
                    L10n.AppLang.TH -> "ค่าเริ่มต้นใช้เอ็นจิน API ที่เข้ากันได้กับ OpenAI (ใช้ API key ของคุณเอง) และสามารถเปลี่ยนเป็น Gemini, Anthropic หรือ Antigravity ในตัวได้ที่ด้านบน"
                    L10n.AppLang.IT -> "Usa in modo predefinito un motore API compatibile OpenAI (con la tua API key). Sopra puoi anche passare a Gemini, Anthropic o Antigravity integrato."
                    L10n.AppLang.PL -> "Domyślnie używa własnego silnika API zgodnego z OpenAI (wymaga własnego klucza API). Powyżej możesz też przełączyć na Gemini, Anthropic lub wbudowany Antigravity."
                    L10n.AppLang.AR -> "يستخدم افتراضياً محرك API مخصّصاً متوافقاً مع OpenAI (أضف مفتاح API الخاص بك). يمكنك أيضاً التبديل إلى Gemini أو Anthropic أو المدمج في Antigravity أعلاه."
                    L10n.AppLang.UK -> "Типово використовується власний OpenAI-сумісний API (вкажіть свій API-ключ). Вище також можна перемкнутися на Gemini, Anthropic або вбудований Antigravity."
                    L10n.AppLang.HE -> "ברירת המחדל היא מנוע API מותאם תואם OpenAI (עם מפתח ה-API שלך). למעלה ניתן לעבור גם ל-Gemini,‏ Anthropic או Antigravity מובנה."
                    L10n.AppLang.MS -> "Secara lalai menggunakan enjin API tersuai serasi OpenAI (gunakan kunci API anda sendiri). Anda juga boleh bertukar ke Gemini, Anthropic atau Antigravity Terbina Dalam di atas."
                    L10n.AppLang.ZH_HANT -> "預設使用自訂 OpenAI 相容 API 通道（請設定自有 API Key）；也可點進上方切換 Gemini、Anthropic 或 Antigravity 內建通道。"
                    L10n.AppLang.ZH -> "默认使用自定义 OpenAI 兼容 API 通道（请配置自有 API Key）；也可点进上方切换 Gemini、Anthropic 或 Antigravity 内置通道。"
                }
            }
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
                        .clickable {
                            haptic.light()
                            onOpenEngineSettings()
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = when (L10n.currentLang) {
                            L10n.AppLang.EN -> "Inference Engine"
                            L10n.AppLang.JA -> "推論エンジン"
                            L10n.AppLang.TR -> "Çıkarım Motoru"
                            L10n.AppLang.VI -> "Công cụ suy luận"
                            L10n.AppLang.KO -> "추론 엔진"
                            L10n.AppLang.PT_BR -> "Motor de Inferência"
                            L10n.AppLang.RU -> "Движок инференса"
                            L10n.AppLang.ES -> "Motor de inferencia"
                            L10n.AppLang.DE -> "Inferenz-Engine"
                            L10n.AppLang.FR -> "Moteur d'inférence"
                            L10n.AppLang.ID -> "Mesin Inferensi"
                            L10n.AppLang.TH -> "เอนจินประมวลผล"
                            L10n.AppLang.IT -> "Motore di inferenza"
                            L10n.AppLang.PL -> "Silnik wnioskowania"
                            L10n.AppLang.AR -> "محرك الاستدلال"
                            L10n.AppLang.UK -> "Рушій інференсу"
                            L10n.AppLang.HE -> "מנוע הסקה"
                            L10n.AppLang.MS -> "Enjin Inferens"
                            L10n.AppLang.ZH_HANT -> "推論引擎"
                            L10n.AppLang.ZH -> "推理引擎"
                        },
                        color = colors.textPrimary,
                        fontSize = 14.5.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    Spacer(modifier = Modifier.width(12.dp))
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Text(
                            text = com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status),
                            color = if (status.usingCustomEngine) colors.accentIndigo else colors.textSecondary,
                            fontSize = 13.5.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.widthIn(max = 170.dp)
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }
            }
        }

        // Section 4: Voice Dictation Engine (optional custom OpenAI-compatible STT)
        SettingsSection(
            title = "语音识别".loc,
            footer = when {
                status.dictationUsingCustomEngine -> {
                    val display = status.dictationDisplayName.trim()
                        .ifEmpty { status.prefs.dictationModel.trim() }
                        .ifEmpty { status.prefs.dictationBaseUrl.trim() }
                        .ifEmpty { "自定义 OpenAI 兼容 STT".loc }
                    "当前语音听写已切换为自定义 STT（%s），音频仅发往所配地址，失败时直接报错不回退 Google。".loc(display)
                }
                status.prefs.isCustomDictationMode ->
                    "当前已选择自定义 STT，但尚未配置 Base URL；点进上方补全接口地址后生效。".loc
                else ->
                    "默认使用 Antigravity 原生语音听写；也可切换为本地 SenseVoice / Whisper 或任意 OpenAI 兼容 STT 接口。".loc
            }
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
                        .clickable {
                            haptic.light()
                            onOpenDictationSettings()
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "语音识别引擎".loc,
                        color = colors.textPrimary,
                        fontSize = 14.5.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    Spacer(modifier = Modifier.width(12.dp))
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Text(
                            text = com.antigravity.mobile.data.service.AIAssistCache.dictationSummaryLabel(status),
                            color = if (status.dictationUsingCustomEngine) colors.accentIndigo else colors.textSecondary,
                            fontSize = 13.5.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.widthIn(max = 170.dp)
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }
            }
        }

        Spacer(modifier = Modifier.height(16.dp))
    }

    if (showHooksDialog) {
        LifecycleHooksSettingsDialog(
            onCountUpdated = { c -> hooksCount = c },
            onDismiss = { showHooksDialog = false }
        )
    }
}

@Composable
internal fun SmartTranslationSubpageContent(
    status: com.antigravity.mobile.data.service.AIAssistStatusPayload,
    syncError: String?,
    isPaired: Boolean,
    onSyncError: (String?) -> Unit,
    onOpenTranslateEngineSettings: () -> Unit,
    onOpenTranslationLogs: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()
    val localeKey = LocalConfiguration.current.locales.toLanguageTags()
    val devLang = remember(L10n.getLanguagePreference(), localeKey) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
    }
    val prefs = status.prefs
    val trEnabled = isPaired && status.effectiveTranslateAvailable

    val translationSectionHeader = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "智能翻译"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "智慧翻譯"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "スマート翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Akıllı Çeviri"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch thông minh"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "스마트 번역"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Tradução Inteligente"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Умный перевод"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traducción inteligente"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Smarte Übersetzung"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduction intelligente"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemahan Cerdas"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลอัจฉริยะ"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduzione intelligente"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Inteligentne tłumaczenie"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "الترجمة الذكية"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Розумний переклад"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום חכם"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemahan Pintar"
        else -> "Smart Translation"
    }
    val titleToggleLabel = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "会话标题翻译"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "對話標題翻譯"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "会話タイトルの翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Sohbet Başlığı Çevirisi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch tiêu đề trò chuyện"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "대화 제목 번역"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Tradução de Título da Conversa"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Перевод заголовков чатов"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traducción de títulos de chat"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Chat-Titel übersetzen"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduction des titres"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemah Judul Percakapan"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลชื่อการสนทนา"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduzione titoli chat"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczenie tytułów czatów"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة عناوين المحادثات"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Переклад заголовків чатів"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום כותרות שיחות"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemahan Tajuk Sembang"
        else -> "Conversation Title Translation"
    }
    val titleToggleSubtitle = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "新会话生成英文标题后自动翻译为简体中文并覆盖"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "新對話產生英文標題後自動翻譯為繁體中文並覆寫"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "新しい会話の英語タイトルを日本語に自動翻訳して上書き"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Yeni sohbetlerin İngilizce başlıklarını otomatik olarak Türkçeye çevirir"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Tự động dịch tiêu đề tiếng Anh của phiên mới sang tiếng Việt"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "새 대화의 영어 제목을 한국어로 자동 번역하여 덮어씁니다"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Traduz automaticamente títulos em inglês de novas conversas para português"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Автоперевод новых английских заголовков чатов на русский"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traduce automáticamente al español los títulos en inglés de nuevos chats"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Übersetzt neue englische Chat-Titel automatisch ins Deutsche"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduit automatiquement en français les nouveaux titres anglais"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Otomatis menerjemahkan judul bahasa Inggris obrolan baru ke Bahasa Indonesia"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลชื่อการสนทนาภาษาอังกฤษของแชทใหม่เป็นภาษาไทยอัตโนมัติ"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduce automaticamente in italiano i nuovi titoli in inglese"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Automatycznie tłumaczy angielskie tytuły nowych czatów na polski"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة العناوين الإنجليزية للمحادثات الجديدة تلقائياً إلى العربية"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Автопереклад нових англійських заголовків чатів українською"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום אוטומטי לעברית של כותרות באנגלית בשיחות חדשות"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemah automatik tajuk bahasa Inggeris sembang baharu ke Bahasa Melayu"
        else -> "Auto-translate new English titles into ${devLang.englishDisplayName}"
    }
    val chapterToggleLabel = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "导轨标题翻译"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "大綱標題翻譯"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "アウトライン見出しの翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Anahat Bölüm Çevirisi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch tiêu đề chương"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "개요 목차 번역"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Tradução de Capítulos do Índice"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Перевод разделов оглавления"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traducción de capítulos del índice"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Gliederungsabschnitte übersetzen"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduction du plan"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemah Bab Kerangka"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลหัวข้อโครงร่าง"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduzione capitoli struttura"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczenie rozdziałów spisu"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة فصول الفهرس"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Переклад розділів змісту"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום פרקי המתווה"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemahan Bab Rangka"
        else -> "Outline Chapter Translation"
    }
    val chapterToggleSubtitle = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "打开对话大纲时将英文章节标题翻译为简体中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "開啟對話大綱時將英文章節標題翻譯為繁體中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "会話アウトラインを開いた時に英語の見出しを日本語に翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Sohbet anahattı açıldığında İngilizce bölüm başlıklarını Türkçeye çevirir"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch tiêu đề chương tiếng Anh sang tiếng Việt khi mở mục lục"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "대화 개요를 열 때 영어 챕터 제목을 한국어로 번역해요"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Traduz títulos de capítulos em inglês para português ao abrir o índice"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Переводит английские названия разделов на русский при открытии оглавления"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traduce los títulos de capítulos en inglés al español al abrir el índice"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Übersetzt englische Kapiteltitel beim Öffnen der Gliederung ins Deutsche"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduit en français les titres de sections anglais à l'ouverture du plan"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Menerjemahkan judul bab bahasa Inggris ke Bahasa Indonesia saat membuka kerangka"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลหัวข้อบทภาษาอังกฤษเป็นภาษาไทยเมื่อเปิดโครงร่างการสนทนา"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduce in italiano i titoli dei capitoli in inglese aprendo la struttura"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczy angielskie tytuły rozdziałów na polski po otwarciu spisu"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة عناوين الفصول الإنجليزية إلى العربية عند فتح الفهرس"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Перекладає англійські заголовки розділів українською під час відкриття змісту"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום כותרות פרקים באנגלית לעברית בעת פתיחת המתווה"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemah tajuk bab bahasa Inggeris ke Bahasa Melayu apabila membuka rangka"
        else -> "Translate English chapter titles into ${devLang.englishDisplayName} when opening the outline"
    }
    val liveStatusToggleLabel = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "实时状态翻译"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "即時狀態翻譯"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "リアルタイム状況の翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Canlı Durum Çevirisi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch trạng thái trực tiếp"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "실시간 상태 번역"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Tradução de Status ao Vivo"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Перевод живого статуса"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traducción de estado en vivo"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Live-Status übersetzen"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduction du statut en direct"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemah Status Langsung"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลสถานะเรียลไทม์"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduzione stato in tempo reale"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczenie statusu na żywo"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة الحالة المباشرة"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Переклад живого статусу"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום סטטוס בזמן אמת"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemahan Status Langsung"
        else -> "Live Status Translation"
    }
    val liveStatusToggleSubtitle = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "将执行中的英文状态摘要与步骤清单翻译为简体中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "將執行中的英文狀態摘要與步驟清單翻譯為繁體中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "実行中の英語ステータスとステップ一覧を日本語に翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Çalışan İngilizce durum özetini ve adım listelerini Türkçeye çevirir"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch trạng thái đang chạy và danh sách bước tiếng Anh sang tiếng Việt"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "실행 중인 영어 상태 요약과 단계 목록을 한국어로 번역해요"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Traduz o status ao vivo e listas de etapas em inglês para português"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Переводит живой статус выполнения и список шагов на русский"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traduce el estado en vivo y las listas de pasos al español"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Übersetzt Live-Status und Schrittlisten ins Deutsche"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduit en français le statut en cours et la liste d'étapes"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Menerjemahkan status langsung dan daftar langkah ke Bahasa Indonesia"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลสรุปสถานะและรายการขั้นตอนที่กำลังทำงานเป็นภาษาไทย"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduce in italiano lo stato attivo e le checklist dei passaggi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczy bieżący status pracy i listy kroków na polski"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة حالة التنفيذ المباشرة وقوائم الخطوات إلى العربية"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Перекладає поточний статус виконання та списки кроків українською"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום סטטוס עבודה בזמן אמת ורשימות שלבים לעברית"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemah status kerja langsung dan senarai semak langkah ke Bahasa Melayu"
        else -> "Translate live working status and step checklists into ${devLang.englishDisplayName}"
    }
    val stepDetailToggleLabel = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "执行步骤翻译"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "執行步驟翻譯"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "実行ステップの翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Çalıştırma Adımı Çevirisi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch chi tiết bước chạy"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "실행 단계 번역"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Tradução de Etapas de Execução"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Перевод шагов выполнения"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traducción de pasos de ejecución"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Ausführungsschritte übersetzen"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduction des étapes"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemah Langkah Eksekusi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลขั้นตอนการทำงาน"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduzione passaggi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczenie kroków wykonania"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة خطوات التنفيذ"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Переклад кроків виконання"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום שלבי ביצוע"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemahan Langkah Pelaksanaan"
        else -> "Execution Step Translation"
    }
    val stepDetailToggleSubtitle = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "展开执行步骤与思考过程时将英文内容翻译为简体中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "展開執行步驟與思考過程時將英文內容翻譯為繁體中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "実行ステップや思考プロセスを展開した時に英語内容を日本語に翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Adımlar ve düşünce süreçleri açıldığında İngilizce detayları Türkçeye çevirir"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch nội dung tiếng Anh sang tiếng Việt khi mở rộng bước chạy và suy luận"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "실행 단계와 사고 과정을 펼칠 때 영어 내용을 한국어로 번역해요"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Traduz detalhes em inglês para português ao expandir etapas e pensamentos"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Переводит английские детали на русский при раскрытии шагов и размышлений"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traduce detalles en inglés al español al expandir pasos y razonamientos"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Übersetzt englische Details beim Aufklappen von Schritten & Gedanken ins Deutsche"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduit en français les détails anglais à l'ouverture des étapes et réflexions"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Menerjemahkan detail bahasa Inggris ke Bahasa Indonesia saat membuka langkah dan penalaran"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลเนื้อหาภาษาอังกฤษเป็นภาษาไทยเมื่อกางรายละเอียดขั้นตอนและกระบวนการคิด"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduce in italiano i dettagli in inglese aprendo passaggi e ragionamenti"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczy angielskie szczegóły na polski po rozwinięciu kroków i przemyśleń"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة التفاصيل الإنجليزية إلى العربية عند توسيع الخطوات والأفكار"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Перекладає англійські деталі українською під час розгортання кроків і міркувань"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום פרטים באנגלית לעברית בעת הרחבת שלבים ותהליכי חשיבה"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemah butiran bahasa Inggeris ke Bahasa Melayu apabila mengembangkan langkah dan pemikiran"
        else -> "Translate English details into ${devLang.englishDisplayName} when expanding steps and thoughts"
    }
    val swarmToggleLabel = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "蜂群界面翻译"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "蜂群介面翻譯"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "スウォーム画面の翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Swarm Arayüzü Çevirisi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch bảng Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "스웜 보드 번역"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Tradução do Quadro Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Перевод доски Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traducción del tablero Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Swarm-Board übersetzen"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduction du tableau Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemah Papan Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลบอร์ด Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduzione bacheca Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczenie tablicy Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة لوحة Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Переклад дошки Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום לוח Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemahan Papan Swarm"
        else -> "Swarm Board Translation"
    }
    val swarmToggleSubtitle = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "打开蜂群看板时将英文标题、目标、工作流主题、状态与协作板消息翻译为简体中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "開啟蜂群看板時將英文標題、目標、工作流主題、狀態與協作板訊息翻譯為繁體中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "スウォームボードの英語タイトル・目標・スレッド・状況・ボード投稿を日本語に翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Swarm panosundaki İngilizce başlıkları, hedefleri, akışları, durumları ve pano mesajlarını Türkçeye çevirir"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch tiêu đề, mục tiêu, luồng, trạng thái và bài đăng trên bảng Swarm sang tiếng Việt"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "스웜 보드의 영어 제목, 목표, 스레드, 상태 및 보드 게시물을 한국어로 번역해요"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Traduz títulos, objetivos, fluxos, status e postagens do quadro Swarm para português"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Переводит заголовки, цели, ветки, статусы и сообщения доски Swarm на русский"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traduce títulos, objetivos, hilos, estados y mensajes del tablero Swarm al español"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Übersetzt Titel, Ziele, Threads, Status und Beiträge des Swarm-Boards ins Deutsche"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduit en français les titres, objectifs, fils, statuts et messages du tableau Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Menerjemahkan judul, tujuan, utas, status, dan kiriman papan Swarm ke Bahasa Indonesia"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลชื่อ เป้าหมาย เธรด สถานะ และข้อความบนบอร์ด Swarm เป็นภาษาไทย"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduce in italiano titoli, obiettivi, thread, stati e post della bacheca Swarm"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczy tytuły, cele, wątki, statusy i wpisy tablicy Swarm na polski"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة عناوين Swarm والأهداف والموضوعات والحالات ومنشورات اللوحة إلى العربية"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Перекладає заголовки, цілі, гілки, статуси та дописи дошки Swarm українською"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום כותרות, יעדים, שרשורים, סטטוסים ופרסומי לוח Swarm לעברית"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemah tajuk, matlamat, bebenang, status dan hantaran papan Swarm ke Bahasa Melayu"
        else -> "Translate English swarm titles, goals, threads, statuses, and board posts into ${devLang.englishDisplayName}"
    }
    val voiceSummaryToggleLabel = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "通话摘要翻译"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "通話摘要翻譯"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "通話要約の翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Arama Özeti Çevirisi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch tóm tắt cuộc gọi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "통화 요약 번역"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Tradução do Resumo da Chamada"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Перевод сводки звонка"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traducción del resumen de llamada"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Anrufzusammenfassung übersetzen"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduction du résumé d'appel"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemahan Ringkasan Panggilan"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลสรุปการโทร"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduzione riepilogo chiamata"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczenie podsumowania rozmowy"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة ملخص المكالمة"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Переклад підсумку дзвінка"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום סיכום שיחה"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemahan Ringkasan Panggilan"
        else -> "Call Summary Translation"
    }
    val voiceSummaryToggleSubtitle = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "展开语音通话气泡时将英文通话摘要翻译为简体中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "展開語音通話氣泡時將英文通話摘要翻譯為繁體中文"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "音声通話バブルを展開した時に英語の通話要約を日本語に翻訳"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Sesli arama balonu genişletildiğinde İngilizce arama özetini Türkçeye çevirir"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch tóm tắt cuộc gọi thoại tiếng Anh sang tiếng Việt khi mở rộng bong bóng cuộc gọi"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "음성 통화 말풍선을 펼칠 때 영어 통화 요약을 한국어로 번역해요"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "Traduz o resumo em inglês da chamada de voz para português ao expandir o balão"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Переводит английскую сводку голосового звонка на русский при раскрытии карточки"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "Traduce al español el resumen en inglés de la llamada de voz al expandir la burbuja"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Übersetzt die englische Anrufzusammenfassung beim Aufklappen der Sprachblase ins Deutsche"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "Traduit en français le résumé anglais de l'appel vocal lors du dépliage de la bulle"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemahkan ringkasan panggilan suara bahasa Inggris ke Bahasa Indonesia saat membuka gelembung panggilan"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "แปลสรุปการโทรด้วยเสียงภาษาอังกฤษเป็นภาษาไทยเมื่อกดขยายการ์ดการโทร"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "Traduce in italiano il riepilogo in inglese della chiamata vocale quando espandi la bolla"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczy angielskie podsumowanie rozmowy głosowej na polski po rozwinięciu dymka"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "ترجمة ملخص المكالمة الصوتية الإنجليزي إلى العربية عند توسيع فقاعة المكالمة"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Перекладає англійський підсумок голосового дзвінка українською під час розгортання картки"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום סיכום השיחה הקולית באנגלית לעברית בעת הרחבת בועת השיחה"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemah ringkasan panggilan suara bahasa Inggeris ke Bahasa Melayu apabila mengembangkan gelembung panggilan"
        else -> "Translate English voice call summaries into ${devLang.englishDisplayName} when expanding a voice call bubble"
    }
    val translationSectionFooter = when (devLang.kind) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE -> "会话标题翻译仅覆盖开启后的新会话，不改动已有会话；其余翻译仅在客户端展示译文，不修改桌面端原始记录。"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE -> "對話標題翻譯僅覆寫開啟後的新對話，不改動既有對話；其餘翻譯僅在用戶端顯示譯文，不修改電腦端原始記錄。"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE -> "会話タイトル翻訳はオン後の新しい会話のみ上書き同期されます（既存会話は変更しません）。その他の翻訳は表示のみで、元の記録は保持されます。"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH -> "Başlık çevirisi yalnızca açıldıktan sonraki yeni sohbetleri günceller, mevcut sohbetlere dokunmaz. Diğer çeviriler yalnızca görüntüleme amaçlıdır."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE -> "Dịch tiêu đề chỉ áp dụng cho phiên mới từ khi bật, không thay đổi phiên cũ. Các bản dịch khác chỉ để hiển thị trên ứng dụng."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN -> "제목 번역은 활성화 이후 새 대화에만 적용되며 기존 대화는 변경하지 않아요. 기타 번역은 화면 표시 전용이에요."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR -> "A tradução de títulos atualiza apenas novas conversas sem alterar as existentes. As demais traduções são apenas para exibição."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN -> "Перевод заголовков применяется только к новым чатам без изменения существующих. Остальные переводы предназначены только для отображения."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH -> "La traducción de títulos actualiza solo los chats nuevos sin modificar los existentes. Las demás traducciones son solo para visualización."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN -> "Die Titelübersetzung gilt nur für neue Chats und ändert bestehende nicht. Alle anderen Übersetzungen dienen nur der Anzeige."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH -> "La traduction des titres s'applique uniquement aux nouvelles discussions sans modifier les existantes. Les autres traductions sont uniquement à l'affichage."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN -> "Terjemah judul hanya berlaku untuk percakapan baru tanpa mengubah yang sudah ada. Terjemahan lainnya hanya untuk tampilan."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI -> "การแปลชื่อแชทมีผลเฉพาะการสนทนาใหม่โดยไม่แก้ของเดิม ส่วนการแปลอื่นใช้เพื่อแสดงผลเท่านั้น"
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN -> "La traduzione dei titoli si applica solo alle nuove chat senza modificare quelle esistenti. Le altre traduzioni sono solo per la visualizzazione."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH -> "Tłumaczenie tytułów dotyczy tylko nowych czatów bez zmiany istniejących. Pozostałe tłumaczenia służą wyłącznie do wyświetlania."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC -> "تُطبَّق ترجمة العناوين على المحادثات الجديدة فقط دون تعديل السابقة. أما الترجمات الأخرى فللعرض فقط."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN -> "Переклад заголовків застосовується лише до нових чатів без зміни наявних. Інші переклади призначені лише для відображення."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW -> "תרגום כותרות חל רק על שיחות חדשות מבלי לשנות קיימות. שאר התרגומים הם לתצוגה בלבד."
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY -> "Terjemahan tajuk hanya mengemas kini sembang baharu tanpa mengubah sembang sedia ada. Terjemahan lain hanya untuk paparan."
        else -> "Title translation overwrites new conversations going forward without modifying existing ones. Other translations are display-only."
    }

    fun applyPatch(optimistic: com.antigravity.mobile.data.service.AIAssistPrefsPayload, patch: kotlinx.serialization.json.JsonObject) {
        val prev = prefs
        com.antigravity.mobile.data.service.AIAssistCache.updatePrefs(optimistic)
        onSyncError(null)
        if (!isPaired) return
        scope.launch {
            val res = ApiClient.defaultInstance?.patchAIAssistPrefs(patch)
            if (res != null && res.isSuccess) {
                com.antigravity.mobile.data.service.AIAssistCache.update(res.getOrThrow())
            } else {
                com.antigravity.mobile.data.service.AIAssistCache.updatePrefs(prev)
                onSyncError(
                    when (L10n.currentLang) {
                        L10n.AppLang.EN -> "Sync failed. Check gateway connection."
                        L10n.AppLang.JA -> "同期に失敗しました。接続を確認してください。"
                        L10n.AppLang.TR -> "Eşitleme başarısız. Ağ geçidi bağlantısını kontrol edin."
                        L10n.AppLang.VI -> "Đồng bộ thất bại. Hãy kiểm tra kết nối Gateway."
                        L10n.AppLang.KO -> "동기화에 실패했어요. 게이트웨이 연결을 확인해 주세요."
                        L10n.AppLang.PT_BR -> "Falha ao sincronizar. Verifique a conexão com o gateway."
                        L10n.AppLang.RU -> "Ошибка синхронизации. Проверьте подключение к шлюзу."
                        L10n.AppLang.ES -> "Error al sincronizar. Verifica la conexión con el gateway."
                        L10n.AppLang.DE -> "Sync fehlgeschlagen. Gateway-Verbindung prüfen."
                        L10n.AppLang.FR -> "Échec de synchronisation. Vérifiez la connexion au gateway."
                        L10n.AppLang.ID -> "Sinkronisasi gagal. Periksa koneksi gateway."
                        L10n.AppLang.TH -> "ซิงก์ไม่สำเร็จ โปรดตรวจสอบการเชื่อมต่อเกตเวย์"
                        L10n.AppLang.IT -> "Sincronizzazione non riuscita. Verifica la connessione al gateway."
                        L10n.AppLang.PL -> "Synchronizacja nie powiodła się. Sprawdź połączenie z bramką."
                        L10n.AppLang.AR -> "فشلت المزامنة. تحقّق من الاتصال بالبوابة."
                        L10n.AppLang.UK -> "Помилка синхронізації. Перевірте підключення до шлюзу."
                        L10n.AppLang.HE -> "הסנכרון נכשל. בדוק את החיבור ל-Gateway."
                        L10n.AppLang.MS -> "Penyegerakan gagal. Semak sambungan get laluan."
                        L10n.AppLang.ZH_HANT -> "同步失敗，請檢查閘道連線"
                        L10n.AppLang.ZH -> "同步失败，请检查网关连接"
                    }
                )
            }
        }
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
            title = translationSectionHeader,
            footer = translationSectionFooter
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                CompactSubpageToggleRow(
                    title = titleToggleLabel,
                    subtitle = titleToggleSubtitle,
                    checked = prefs.titleTranslateEnabled,
                    enabled = trEnabled,
                    onCheckedChange = { enabled ->
                        haptic.light()
                        val next = if (enabled && !devLang.isEnglish) {
                            prefs.copy(
                                titleTranslateEnabled = true,
                                titleTranslateLang = devLang.bcp47Tag,
                                titleTranslateLangName = devLang.englishDisplayName
                            )
                        } else {
                            prefs.copy(titleTranslateEnabled = enabled)
                        }
                        val patch = buildJsonObject {
                            put("titleTranslateEnabled", enabled)
                            if (enabled && !devLang.isEnglish) {
                                put("titleTranslateLang", devLang.bcp47Tag)
                                put("titleTranslateLangName", devLang.englishDisplayName)
                            }
                        }
                        applyPatch(next, patch)
                    }
                )

                HorizontalDivider(color = colors.separator.copy(alpha = 0.35f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))

                CompactSubpageToggleRow(
                    title = chapterToggleLabel,
                    subtitle = chapterToggleSubtitle,
                    checked = prefs.chapterTitleTranslateEnabled,
                    enabled = trEnabled,
                    onCheckedChange = { enabled ->
                        haptic.light()
                        val next = if (enabled && !devLang.isEnglish) {
                            prefs.copy(
                                chapterTitleTranslateEnabled = true,
                                titleTranslateLang = devLang.bcp47Tag,
                                titleTranslateLangName = devLang.englishDisplayName
                            )
                        } else {
                            prefs.copy(chapterTitleTranslateEnabled = enabled)
                        }
                        val patch = buildJsonObject {
                            put("chapterTitleTranslateEnabled", enabled)
                            if (enabled && !devLang.isEnglish) {
                                put("titleTranslateLang", devLang.bcp47Tag)
                                put("titleTranslateLangName", devLang.englishDisplayName)
                            }
                        }
                        applyPatch(next, patch)
                    }
                )

                HorizontalDivider(color = colors.separator.copy(alpha = 0.35f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))

                CompactSubpageToggleRow(
                    title = liveStatusToggleLabel,
                    subtitle = liveStatusToggleSubtitle,
                    checked = prefs.liveStatusTranslateEnabled,
                    enabled = trEnabled,
                    onCheckedChange = { enabled ->
                        haptic.light()
                        val next = if (enabled && !devLang.isEnglish) {
                            prefs.copy(
                                focusTranslateEnabled = true,
                                stepPlanTranslateEnabled = true,
                                titleTranslateLang = devLang.bcp47Tag,
                                titleTranslateLangName = devLang.englishDisplayName
                            )
                        } else {
                            prefs.copy(
                                focusTranslateEnabled = enabled,
                                stepPlanTranslateEnabled = enabled
                            )
                        }
                        val patch = buildJsonObject {
                            put("focusTranslateEnabled", enabled)
                            put("stepPlanTranslateEnabled", enabled)
                            if (enabled && !devLang.isEnglish) {
                                put("titleTranslateLang", devLang.bcp47Tag)
                                put("titleTranslateLangName", devLang.englishDisplayName)
                            }
                        }
                        applyPatch(next, patch)
                    }
                )

                HorizontalDivider(color = colors.separator.copy(alpha = 0.35f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))

                CompactSubpageToggleRow(
                    title = stepDetailToggleLabel,
                    subtitle = stepDetailToggleSubtitle,
                    checked = prefs.stepDetailTranslateEnabled,
                    enabled = trEnabled,
                    onCheckedChange = { enabled ->
                        haptic.light()
                        val next = if (enabled && !devLang.isEnglish) {
                            prefs.copy(
                                stepDetailTranslateEnabled = true,
                                titleTranslateLang = devLang.bcp47Tag,
                                titleTranslateLangName = devLang.englishDisplayName
                            )
                        } else {
                            prefs.copy(stepDetailTranslateEnabled = enabled)
                        }
                        val patch = buildJsonObject {
                            put("stepDetailTranslateEnabled", enabled)
                            if (enabled && !devLang.isEnglish) {
                                put("titleTranslateLang", devLang.bcp47Tag)
                                put("titleTranslateLangName", devLang.englishDisplayName)
                            }
                        }
                        applyPatch(next, patch)
                    }
                )

                HorizontalDivider(color = colors.separator.copy(alpha = 0.35f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))

                CompactSubpageToggleRow(
                    title = swarmToggleLabel,
                    subtitle = swarmToggleSubtitle,
                    checked = prefs.swarmTranslateEnabled,
                    enabled = trEnabled,
                    onCheckedChange = { enabled ->
                        haptic.light()
                        val next = if (enabled && !devLang.isEnglish) {
                            prefs.copy(
                                swarmTranslateEnabled = true,
                                titleTranslateLang = devLang.bcp47Tag,
                                titleTranslateLangName = devLang.englishDisplayName
                            )
                        } else {
                            prefs.copy(swarmTranslateEnabled = enabled)
                        }
                        val patch = buildJsonObject {
                            put("swarmTranslateEnabled", enabled)
                            if (enabled && !devLang.isEnglish) {
                                put("titleTranslateLang", devLang.bcp47Tag)
                                put("titleTranslateLangName", devLang.englishDisplayName)
                            }
                        }
                        applyPatch(next, patch)
                    }
                )

                HorizontalDivider(color = colors.separator.copy(alpha = 0.35f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))

                CompactSubpageToggleRow(
                    title = voiceSummaryToggleLabel,
                    subtitle = voiceSummaryToggleSubtitle,
                    checked = prefs.voiceSummaryTranslateEnabled,
                    enabled = trEnabled,
                    onCheckedChange = { enabled ->
                        haptic.light()
                        val next = if (enabled && !devLang.isEnglish) {
                            prefs.copy(
                                voiceSummaryTranslateEnabled = true,
                                titleTranslateLang = devLang.bcp47Tag,
                                titleTranslateLangName = devLang.englishDisplayName
                            )
                        } else {
                            prefs.copy(voiceSummaryTranslateEnabled = enabled)
                        }
                        val patch = buildJsonObject {
                            put("voiceSummaryTranslateEnabled", enabled)
                            if (enabled && !devLang.isEnglish) {
                                put("titleTranslateLang", devLang.bcp47Tag)
                                put("titleTranslateLangName", devLang.englishDisplayName)
                            }
                        }
                        applyPatch(next, patch)
                    }
                )
            }
        }

        // Translation Inference Channel + Diagnostic Logs section
        SettingsSection(
            title = when (L10n.currentLang) {
                L10n.AppLang.EN -> "Inference Channel"
                L10n.AppLang.JA -> "推論チャネル"
                L10n.AppLang.TR -> "Çıkarım Kanalı"
                L10n.AppLang.VI -> "Kênh suy luận"
                L10n.AppLang.KO -> "추론 채널"
                L10n.AppLang.PT_BR -> "Canal de Inferência"
                L10n.AppLang.RU -> "Канал инференса"
                L10n.AppLang.ES -> "Canal de inferencia"
                L10n.AppLang.DE -> "Inferenz-Kanal"
                L10n.AppLang.FR -> "Canal d'inférence"
                L10n.AppLang.ID -> "Saluran Inferensi"
                L10n.AppLang.TH -> "ช่องทางประมวลผล"
                L10n.AppLang.IT -> "Canale di inferenza"
                L10n.AppLang.PL -> "Kanał wnioskowania"
                L10n.AppLang.AR -> "قناة الاستدلال"
                L10n.AppLang.UK -> "Канал інференсу"
                L10n.AppLang.HE -> "ערוץ הסקה"
                L10n.AppLang.MS -> "Saluran Inferens"
                L10n.AppLang.ZH_HANT -> "推論通道"
                L10n.AppLang.ZH -> "推理通道"
            },
            footer = syncError ?: when {
                prefs.translateFollowsPrimary && status.available -> when (L10n.currentLang) {
                    L10n.AppLang.EN -> "Following the primary AI Assist engine (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Tap above to assign a dedicated translation model."
                    L10n.AppLang.JA -> "「AI アシスト」のメインエンジン（${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}）に追従中です。上から専用モデルを指定することもできます。"
                    L10n.AppLang.TR -> "Ana AI Yardım motorunu (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}) izliyor. Ayrı çeviri modeli için yukarı dokunun."
                    L10n.AppLang.VI -> "Đang theo công cụ chính Trợ lý AI (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Chạm phía trên để chọn mô hình dịch riêng."
                    L10n.AppLang.KO -> "AI 어시스트 기본 엔진(${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)})을 따르고 있어요. 위에서 전용 번역 모델을 지정할 수 있어요."
                    L10n.AppLang.PT_BR -> "Seguindo o motor principal de IA (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Toque acima para um modelo dedicado."
                    L10n.AppLang.RU -> "Используется основной движок ИИ (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Нажмите выше, чтобы выбрать отдельную модель."
                    L10n.AppLang.ES -> "Siguiendo el motor principal de IA (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Toca arriba para elegir un modelo propio."
                    L10n.AppLang.DE -> "Folgt der Haupt-KI-Engine (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Tippe oben für ein eigenes Modell."
                    L10n.AppLang.FR -> "Suit le moteur principal IA (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Touchez ci-dessus pour un modèle dédié."
                    L10n.AppLang.ID -> "Mengikuti mesin utama Asisten AI (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Ketuk di atas untuk model terjemahan khusus."
                    L10n.AppLang.TH -> "กำลังใช้ตามเอนจินหลักผู้ช่วย AI (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}) แตะด้านบนเพื่อกำหนดโมเดลเฉพาะได้"
                    L10n.AppLang.IT -> "Segue il motore principale AI (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Tocca sopra per un modello dedicato."
                    L10n.AppLang.PL -> "Korzysta z głównego silnika AI (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Stuknij powyżej, aby ustawić osobny model."
                    L10n.AppLang.AR -> "يتبع المحرك الرئيسي لمساعد AI (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). اضغط أعلاه لتخصيص نموذج ترجمة منفصل."
                    L10n.AppLang.UK -> "Використовує основний рушій ШІ (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Натисніть вище для окремої моделі."
                    L10n.AppLang.HE -> "עוקב אחר המנוע הראשי של עוזר AI (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). הקש למעלה למודל תרגום נפרד."
                    L10n.AppLang.MS -> "Mengikuti enjin utama Pembantu AI (${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}). Ketik di atas untuk model terjemahan khusus."
                    L10n.AppLang.ZH_HANT -> "目前跟隨「智慧輔助」主引擎（${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}），無需重複設定 API Key；亦可點進上方單獨指定翻譯模型。"
                    L10n.AppLang.ZH -> "当前跟随「智能辅助」主引擎（${com.antigravity.mobile.data.service.AIAssistCache.engineSummaryLabel(status)}），无需重复配置 API Key；也可点进上方单独指定翻译模型。"
                }
                prefs.translateFollowsPrimary && !status.available -> when (L10n.currentLang) {
                    L10n.AppLang.EN -> "Following the primary AI Assist engine, which is not configured yet. Tap above to configure it or choose a dedicated translation provider."
                    L10n.AppLang.JA -> "メインの AI アシストエンジンに追従中ですが未構成です。上から設定するか専用プロバイダーを選択してください。"
                    L10n.AppLang.TR -> "Ana AI Yardım motoru henüz yapılandırılmadı. Yapılandırmak veya ayrı bir çeviri kanalı seçmek için yukarı dokunun."
                    L10n.AppLang.VI -> "Công cụ chính Trợ lý AI chưa được cấu hình. Chạm phía trên để cấu hình hoặc chọn kênh dịch độc lập."
                    L10n.AppLang.KO -> "AI 어시스트 기본 엔진이 아직 미설정 상태예요. 위를 눌러 기본 엔진을 설정하거나 전용 번역 채널을 선택하세요."
                    L10n.AppLang.PT_BR -> "O motor principal de IA ainda não está configurado. Toque acima para configurá-lo ou escolher um canal dedicado."
                    L10n.AppLang.RU -> "Основной движок ИИ ещё не настроен. Нажмите выше, чтобы настроить его или выбрать отдельный канал."
                    L10n.AppLang.ES -> "El motor principal de IA aún no está configurado. Toca arriba para configurarlo o elegir un canal dedicado."
                    L10n.AppLang.DE -> "Die Haupt-KI-Engine ist noch nicht eingerichtet. Tippe oben, um sie einzurichten oder einen eigenen Kanal zu wählen."
                    L10n.AppLang.FR -> "Le moteur principal IA n'est pas encore configuré. Touchez ci-dessus pour le configurer ou choisir un canal dédié."
                    L10n.AppLang.ID -> "Mesin utama Asisten AI belum dikonfigurasi. Ketuk di atas untuk mengaturnya atau pilih kanal terjemahan mandiri."
                    L10n.AppLang.TH -> "เอนจินหลักผู้ช่วย AI ยังไม่ได้ตั้งค่า แตะด้านบนเพื่อไปตั้งค่าหรือเลือกช่องทางแปลอิสระ"
                    L10n.AppLang.IT -> "Il motore principale AI non è ancora configurato. Tocca sopra per configurarlo o scegliere un canale dedicato."
                    L10n.AppLang.PL -> "Główny silnik AI nie jest skonfigurowany. Stuknij powyżej, aby go skonfigurować lub wybrać osobny kanał."
                    L10n.AppLang.AR -> "المحرك الرئيسي لمساعد AI غير مهيأ بعد. اضغط أعلاه لتهيئته أو اختر قناة ترجمة مستقلة."
                    L10n.AppLang.UK -> "Основний рушій ШІ ще не налаштовано. Натисніть вище, щоб налаштувати його або вибрати окремий канал."
                    L10n.AppLang.HE -> "המנוע הראשי של עוזר AI טרם הוגדר. הקש למעלה כדי להגדיר אותו או לבחור ערוץ תרגום נפרד."
                    L10n.AppLang.MS -> "Enjin utama Pembantu AI belum dikonfigurasi. Ketik di atas untuk mengaturnya atau pilih saluran terjemahan berasingan."
                    L10n.AppLang.ZH_HANT -> "目前跟隨「智慧輔助」主引擎，但主引擎尚未設定；請點進上方前往設定主引擎，或直接選擇獨立翻譯通道。"
                    L10n.AppLang.ZH -> "当前跟随「智能辅助」主引擎，但主引擎尚未配置；请点进上方前往配置主引擎，或直接选择独立翻译通道。"
                }
                com.antigravity.mobile.data.service.AIAssistCache.activeMachineProviderName(status) != null -> {
                    val activeName = com.antigravity.mobile.data.service.AIAssistCache.activeMachineProviderName(status).orEmpty()
                    val trMode = prefs.translateEngineMode.trim().lowercase(java.util.Locale.ROOT)
                    val notice = status.providers.firstOrNull { it.id.equals(trMode, ignoreCase = true) }?.notice?.trim().orEmpty()
                    if (notice.isNotEmpty()) "$activeName · $notice" else activeName
                }
                !status.effectiveTranslateAvailable -> when (L10n.currentLang) {
                    L10n.AppLang.EN -> "Dedicated translation channel has no API key configured. Tap above to add credentials or follow AI Assist."
                    L10n.AppLang.JA -> "専用の翻訳チャネルに API キーが未設定です。上から設定するかメインエンジン追従に戻してください。"
                    L10n.AppLang.TR -> "Ayrı çeviri kanalında API anahtarı yok. Eklemek veya ana motoru izlemek için yukarı dokunun."
                    L10n.AppLang.VI -> "Kênh dịch độc lập chưa có API Key. Chạm phía trên để bổ sung hoặc chuyển sang theo Trợ lý AI."
                    L10n.AppLang.KO -> "전용 번역 채널에 API 키가 설정되지 않았어요. 위에서 입력하거나 AI 어시스트 따르기로 변경하세요."
                    L10n.AppLang.PT_BR -> "O canal dedicado de tradução não tem API Key. Toque acima para adicionar ou seguir o Assistente de IA."
                    L10n.AppLang.RU -> "Для отдельного канала перевода не задан API-ключ. Нажмите выше или выберите следование за ИИ-ассистентом."
                    L10n.AppLang.ES -> "El canal dedicado de traducción no tiene API Key. Toca arriba para añadirla o seguir al Asistente IA."
                    L10n.AppLang.DE -> "Für den eigenen Übersetzungskanal fehlt ein API-Key. Tippe oben zum Eintragen oder zum Folgen der Haupt-Engine."
                    L10n.AppLang.FR -> "Le canal de traduction dédié n'a pas de clé API. Touchez ci-dessus pour l'ajouter ou suivre l'Assistant IA."
                    L10n.AppLang.ID -> "Kanal terjemahan mandiri belum memiliki API Key. Ketuk di atas untuk menambahkan atau ikuti Asisten AI."
                    L10n.AppLang.TH -> "ช่องทางแปลอิสระยังไม่มี API Key แตะด้านบนเพื่อเพิ่มหรือสลับกลับไปใช้ตามผู้ช่วย AI"
                    L10n.AppLang.IT -> "Il canale di traduzione dedicato non ha una API Key. Tocca sopra per aggiungerla o seguire l'Assistente AI."
                    L10n.AppLang.PL -> "Osobny kanał tłumaczenia nie ma klucza API. Stuknij powyżej, aby go dodać lub użyć silnika Asystenta AI."
                    L10n.AppLang.AR -> "لا تحتوي قناة الترجمة المستقلة على API Key. اضغط أعلاه لإضافته أو لمتابعة مساعد AI."
                    L10n.AppLang.UK -> "Для окремого каналу перекладу не вказано API-ключ. Натисніть вище, щоб додати його або наслідувати ШІ-помічника."
                    L10n.AppLang.HE -> "לערוץ התרגום הנפרד לא הוגדר מפתח API. הקש למעלה להוספה או למעקב אחר עוזר AI."
                    L10n.AppLang.MS -> "Saluran terjemahan berasingan tiada API Key. Ketik di atas untuk menambah atau ikut Pembantu AI."
                    L10n.AppLang.ZH_HANT -> "目前獨立翻譯通道尚未設定有效 API Key，請點進上方補全憑證或切換為跟隨智慧輔助引擎。"
                    L10n.AppLang.ZH -> "当前独立翻译通道尚未配置有效 API Key，请点进上方补全凭据或切换为跟随智能辅助引擎。"
                }
                else -> when (L10n.currentLang) {
                    L10n.AppLang.EN -> "Smart Translation is using its own dedicated engine independently from AI Assist."
                    L10n.AppLang.JA -> "スマート翻訳は「AI アシスト」から独立した専用チャネルで動作中です。"
                    L10n.AppLang.TR -> "Akıllı Çeviri, AI Yardım'dan bağımsız kendi özel kanalını kullanıyor."
                    L10n.AppLang.VI -> "Dịch thông minh đang dùng kênh suy luận độc lập với Trợ lý AI."
                    L10n.AppLang.KO -> "스마트 번역이 AI 어시스트와 별도의 전용 채널을 사용 중이에요."
                    L10n.AppLang.PT_BR -> "A Tradução Inteligente está usando um canal dedicado independente."
                    L10n.AppLang.RU -> "Умный перевод использует отдельный выделенный канал независимо от ИИ-ассистента."
                    L10n.AppLang.ES -> "La Traducción inteligente usa un canal dedicado independiente del Asistente IA."
                    L10n.AppLang.DE -> "Smarte Übersetzung nutzt einen eigenen Kanal unabhängig vom KI-Assistenten."
                    L10n.AppLang.FR -> "La Traduction intelligente utilise son propre canal, indépendamment de l'Assistant IA."
                    L10n.AppLang.ID -> "Terjemahan Cerdas menggunakan kanal tersendiri yang terpisah dari Asisten AI."
                    L10n.AppLang.TH -> "การแปลอัจฉริยะกำลังใช้ช่องทางแยกอิสระจากผู้ช่วย AI"
                    L10n.AppLang.IT -> "La Traduzione intelligente usa un canale dedicato indipendente dall'Assistente AI."
                    L10n.AppLang.PL -> "Inteligentne tłumaczenie korzysta z własnego kanału niezależnie od Asystenta AI."
                    L10n.AppLang.AR -> "تستخدم الترجمة الذكية قناة مستقلة منفصلة عن مساعد AI."
                    L10n.AppLang.UK -> "Розумний переклад використовує власний канал незалежно від ШІ-помічника."
                    L10n.AppLang.HE -> "תרגום חכם משתמש בערוץ ייעודי נפרד מעוזר AI."
                    L10n.AppLang.MS -> "Terjemahan Pintar menggunakan saluran khusus berasingan daripada Pembantu AI."
                    L10n.AppLang.ZH_HANT -> "目前智慧翻譯已獨立指定推論通道，與「智慧輔助」主引擎互不影響。"
                    L10n.AppLang.ZH -> "当前智能翻译已独立指定推理通道，与「智能辅助」主引擎互不影响。"
                }
            }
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
                        .clickable {
                            haptic.light()
                            onOpenTranslateEngineSettings()
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = when (L10n.currentLang) {
                            L10n.AppLang.EN -> "Translation Engine"
                            L10n.AppLang.JA -> "翻訳エンジン"
                            L10n.AppLang.TR -> "Çeviri Motoru"
                            L10n.AppLang.VI -> "Công cụ dịch"
                            L10n.AppLang.KO -> "번역 엔진"
                            L10n.AppLang.PT_BR -> "Motor de Tradução"
                            L10n.AppLang.RU -> "Движок перевода"
                            L10n.AppLang.ES -> "Motor de traducción"
                            L10n.AppLang.DE -> "Übersetzungs-Engine"
                            L10n.AppLang.FR -> "Moteur de traduction"
                            L10n.AppLang.ID -> "Mesin Terjemahan"
                            L10n.AppLang.TH -> "เอ็นจินแปลภาษา"
                            L10n.AppLang.IT -> "Motore di traduzione"
                            L10n.AppLang.PL -> "Silnik tłumaczenia"
                            L10n.AppLang.AR -> "محرك الترجمة"
                            L10n.AppLang.UK -> "Рушій перекладу"
                            L10n.AppLang.HE -> "מנוע תרגום"
                            L10n.AppLang.MS -> "Enjin Terjemahan"
                            L10n.AppLang.ZH_HANT -> "翻譯推論通道"
                            L10n.AppLang.ZH -> "翻译推理通道"
                        },
                        color = colors.textPrimary,
                        fontSize = 14.5.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    Spacer(modifier = Modifier.width(12.dp))
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Text(
                            text = com.antigravity.mobile.data.service.AIAssistCache.translateEngineSummaryLabel(status),
                            color = if (!prefs.translateFollowsPrimary && (status.effectiveTranslateUsingCustomEngine || com.antigravity.mobile.data.service.AIAssistCache.activeMachineProviderName(status) != null)) colors.accentIndigo else colors.textSecondary,
                            fontSize = 13.5.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.widthIn(max = 170.dp)
                        )
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }
                HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp, modifier = Modifier.padding(start = 16.dp))
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable {
                            haptic.light()
                            onOpenTranslationLogs()
                        }
                        .padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = when (L10n.currentLang) {
                            L10n.AppLang.EN -> "Translation & Diagnostic Logs"
                            L10n.AppLang.JA -> "翻訳ログ・モジュール診断"
                            L10n.AppLang.TR -> "Çeviri ve Tanılama Günlükleri"
                            L10n.AppLang.VI -> "Nhật ký dịch & chẩn đoán"
                            L10n.AppLang.KO -> "번역 및 진단 로그"
                            L10n.AppLang.PT_BR -> "Logs de Tradução e Diagnóstico"
                            L10n.AppLang.RU -> "Логи перевода и диагностики"
                            L10n.AppLang.ES -> "Registros de traducción y diagnóstico"
                            L10n.AppLang.DE -> "Übersetzungs- & Diagnose-Logs"
                            L10n.AppLang.FR -> "Journaux de traduction et diagnostic"
                            L10n.AppLang.ID -> "Log Terjemahan & Diagnostik"
                            L10n.AppLang.TH -> "บันทึกการแปลและวินิจฉัย"
                            L10n.AppLang.IT -> "Log di traduzione e diagnostica"
                            L10n.AppLang.PL -> "Logi tłumaczeń i diagnostyki"
                            L10n.AppLang.AR -> "سجلات الترجمة والتشخيص"
                            L10n.AppLang.UK -> "Логи перекладу й діагностики"
                            L10n.AppLang.HE -> "יומני תרגום ואבחון"
                            L10n.AppLang.MS -> "Log Terjemahan & Diagnostik"
                            L10n.AppLang.ZH_HANT -> "翻譯日誌與模組診斷"
                            L10n.AppLang.ZH -> "翻译日志与模块诊断"
                        },
                        color = colors.textPrimary,
                        fontSize = 14.5.sp,
                        fontWeight = FontWeight.Medium,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(18.dp)
                    )
                }
            }
        }

        Spacer(modifier = Modifier.height(16.dp))
    }
}


@Composable
internal fun AIAssistLogsSubpageContent(
    isPaired: Boolean
) {
    val colors = AntigravityTheme.colors
    val scope = rememberCoroutineScope()
    var logsResponse by remember { mutableStateOf<com.antigravity.mobile.data.service.TranslationLogsResponse?>(null) }
    var isLoading by remember { mutableStateOf(false) }
    var statusFilter by remember { mutableStateOf("") }
    var errorMsg by remember { mutableStateOf<String?>(null) }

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

    fun reload() {
        if (!isPaired) return
        isLoading = true
        errorMsg = null
        scope.launch {
            val res = ApiClient.defaultInstance?.fetchAIAssistLogs(limit = 100, status = statusFilter)
            isLoading = false
            if (res != null && res.isSuccess) {
                logsResponse = res.getOrThrow()
            } else {
                errorMsg = res?.exceptionOrNull()?.message ?: t20("加载失败", "載入失敗", "Failed to load", "読み込み失敗", "Yüklenemedi", "Tải thất bại", "불러오기 실패", "Falha ao carregar", "Ошибка загрузки", "Error al cargar", "Laden fehlgeschlagen", "Échec du chargement", "Gagal memuat", "โหลดไม่สำเร็จ", "Caricamento non riuscito", "Nie udało się wczytać", "فشل التحميل", "Помилка завантаження", "הטעינה נכשלה", "Gagal dimuat")
            }
        }
    }

    LaunchedEffect(isPaired, statusFilter) { reload() }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(horizontal = 16.dp, vertical = 12.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                listOf(
                    "" to t20("全部", "全部", "All", "すべて", "Tümü", "Tất cả", "전체", "Todos", "Все", "Todos", "Alle", "Tous", "Semua", "ทั้งหมด", "Tutti", "Wszystkie", "الكل", "Усі", "הכול", "Semua"),
                    "error" to t20("仅错误", "僅錯誤", "Errors", "エラー", "Hatalar", "Lỗi", "오류", "Erros", "Ошибки", "Errores", "Fehler", "Erreurs", "Error", "ข้อผิดพลาด", "Errori", "Błędy", "الأخطاء", "Помилки", "שגיאות", "Ralat"),
                    "cache_hit" to t20("缓存命中", "快取命中", "Cache", "キャッシュ", "Önbellek", "Bộ đệm", "캐시", "Cache", "Кэш", "Caché", "Cache", "Cache", "Cache", "แคช", "Cache", "Cache", "الذاكرة المؤقتة", "Кеш", "מטמון", "Cache")
                ).forEach { (key, label) ->
                    val selected = statusFilter == key
                    Box(
                        modifier = Modifier
                            .clip(RoundedCornerShape(999.dp))
                            .background(if (selected) colors.accentIndigo else colors.surface)
                            .border(0.5.dp, if (selected) Color.Transparent else colors.border, RoundedCornerShape(999.dp))
                            .clickable { statusFilter = key }
                            .padding(horizontal = 10.dp, vertical = 5.dp)
                    ) {
                        Text(
                            text = label,
                            color = if (selected) Color.White else colors.textSecondary,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Medium
                        )
                    }
                }
            }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(
                    text = t20("刷新", "重新整理", "Refresh", "更新", "Yenile", "Làm mới", "새로고침", "Atualizar", "Обновить", "Actualizar", "Neu laden", "Actualiser", "Muat ulang", "รีเฟรช", "Aggiorna", "Odśwież", "تحديث", "Оновити", "רענון", "Segar semula"),
                    color = colors.accentBlue,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.Medium,
                    modifier = Modifier.clickable { reload() }.padding(4.dp)
                )
                Text(
                    text = t20("清空", "清空", "Clear", "消去", "Temizle", "Xóa", "비우기", "Limpar", "Очистить", "Limpiar", "Leeren", "Vider", "Bersihkan", "ล้าง", "Svuota", "Wyczyść", "مسح", "Очистити", "ניקוי", "Kosongkan"),
                    color = colors.accentRed,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.Medium,
                    modifier = Modifier.clickable {
                        scope.launch {
                            ApiClient.defaultInstance?.clearAIAssistLogs()
                            reload()
                        }
                    }.padding(4.dp)
                )
            }
        }

        if (isLoading && logsResponse == null) {
            Box(modifier = Modifier.fillMaxWidth().padding(24.dp), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(color = colors.accentIndigo, strokeWidth = 2.dp, modifier = Modifier.size(22.dp))
            }
        } else if (!errorMsg.isNullOrBlank()) {
            Text(text = errorMsg.orEmpty(), color = colors.accentRed, fontSize = 13.sp)
        } else {
            val entries = logsResponse?.entries.orEmpty()
            if (entries.isEmpty()) {
                Box(modifier = Modifier.fillMaxWidth().padding(28.dp), contentAlignment = Alignment.Center) {
                    Text(
                        text = t20("暂无翻译日志记录", "暫無翻譯日誌記錄", "No translation logs yet.", "翻訳ログはまだありません。", "Henüz çeviri günlüğü yok.", "Chưa có nhật ký dịch nào.", "아직 번역 로그가 없어요.", "Ainda não há logs de tradução.", "Логов перевода пока нет.", "Aún no hay registros de traducción.", "Noch keine Übersetzungs-Logs.", "Aucun journal de traduction pour l'instant.", "Belum ada log terjemahan.", "ยังไม่มีบันทึกการแปล", "Nessun log di traduzione disponibile.", "Brak logów tłumaczeń.", "لا توجد سجلات ترجمة بعد.", "Логів перекладу ще немає.", "אין עדיין יומני תרגום.", "Tiada log terjemahan lagi."),
                        color = colors.textSecondary,
                        fontSize = 13.5.sp
                    )
                }
            } else {
                LazyColumn(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    items(entries, key = { it.id.ifBlank { "${it.timestamp}-${it.module}-${it.durationMs}" } }) { entry ->
                        val stColor = when (entry.status) {
                            "error" -> colors.accentRed
                            "cache_hit" -> colors.accentBlue
                            else -> colors.accentGreen
                        }
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.surface)
                                .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                                .padding(12.dp),
                            verticalArrangement = Arrangement.spacedBy(5.dp)
                        ) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text(
                                    text = "${entry.module.ifBlank { entry.category }} · ${entry.client}",
                                    color = colors.textPrimary,
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f)
                                )
                                Text(
                                    text = "${entry.status} · ${entry.durationMs}ms",
                                    color = stColor,
                                    fontSize = 11.sp,
                                    fontFamily = FontFamily.Monospace
                                )
                            }
                            val logProvider = entry.provider.ifBlank { entry.engineMode }.trim()
                            val logModel = entry.model.trim()
                            val logEngine = if (logProvider.equals(logModel, ignoreCase = true)) {
                                logProvider
                            } else {
                                listOf(logProvider, logModel).filter { it.isNotEmpty() }.joinToString(" / ")
                            }
                            Text(
                                text = "${if (logEngine.isNotEmpty()) "$logEngine · " else ""}${entry.translated}/${entry.requested} (cache ${entry.cacheHits})",
                                color = colors.textSecondary,
                                fontSize = 11.5.sp,
                                fontFamily = FontFamily.Monospace
                            )
                            if (entry.error.isNotBlank()) {
                                Text(text = entry.error, color = colors.accentRed, fontSize = 11.5.sp)
                            }
                            entry.samples.take(2).forEach { smp ->
                                Text(
                                    text = "${smp.source} → ${smp.translated}",
                                    color = colors.textMuted,
                                    fontSize = 11.5.sp,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun AutoCompactChipRow(
    options: List<Pair<String, String>>,
    selectedKey: String,
    onSelect: (String) -> Unit
) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .horizontalScroll(rememberScrollState()),
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        options.forEach { (key, label) ->
            val selected = key == selectedKey
            Box(
                modifier = Modifier
                    .clip(RoundedCornerShape(10.dp))
                    .background(if (selected) colors.accentBlue.copy(alpha = 0.16f) else colors.surfaceVariant)
                    .border(
                        width = if (selected) 1.dp else 0.5.dp,
                        color = if (selected) colors.accentBlue else colors.border,
                        shape = RoundedCornerShape(10.dp)
                    )
                    .clickable { onSelect(key) }
                    .padding(horizontal = 12.dp, vertical = 7.dp)
            ) {
                Text(
                    text = label,
                    color = if (selected) colors.accentBlue else colors.textPrimary,
                    fontSize = 12.5.sp,
                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                    maxLines = 1
                )
            }
        }
    }
}

@Composable
private fun AutoCompactSettingsDialog(
    prefs: com.antigravity.mobile.data.service.AIAssistPrefsPayload,
    onDismiss: () -> Unit,
    onPatch: (com.antigravity.mobile.data.service.AIAssistPrefsPayload, kotlinx.serialization.json.JsonObject) -> Unit
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    var forceCustom by remember { mutableStateOf(false) }

    val mode = prefs.normalizedAutoCompactMode
    val pct = prefs.effectiveAutoCompactThresholdPercent
    val tok = prefs.effectiveAutoCompactThresholdTokens
    val settle = prefs.effectiveAutoCompactSettleSec
    val idleOn = prefs.autoCompactIdleEnabled
    val idleMins = prefs.effectiveAutoCompactIdleMinutes
    val idleTok = prefs.effectiveAutoCompactIdleMinTokens

    val activePreset = when {
        forceCustom -> "custom"
        pct == 60 && tok == 150000L -> "saver"
        pct == 75 && tok == 200000L -> "balanced"
        pct == 85 && tok == 350000L -> "long"
        else -> "custom"
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = colors.surface,
        title = {
            Text(
                text = "自动压缩上下文".loc,
                color = colors.textPrimary,
                fontSize = 16.sp,
                fontWeight = FontWeight.SemiBold
            )
        },
        text = {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                Text(text = "运行模式".loc, color = colors.textSecondary, fontSize = 12.sp, fontWeight = FontWeight.Medium)
                AutoCompactChipRow(
                    options = listOf(
                        "off" to "已关闭".loc,
                        "notify" to "仅推送提醒".loc,
                        "auto" to "自动压缩".loc
                    ),
                    selectedKey = mode,
                    onSelect = { nextMode ->
                        haptic.light()
                        onPatch(
                            prefs.copy(autoCompactMode = nextMode),
                            buildJsonObject { put("autoCompactMode", nextMode) }
                        )
                    }
                )

                if (mode != "off") {
                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    Text(text = "触发预设".loc, color = colors.textSecondary, fontSize = 12.sp, fontWeight = FontWeight.Medium)
                    AutoCompactChipRow(
                        options = listOf(
                            "saver" to "省额度 (60% / 150K)".loc,
                            "balanced" to "均衡推荐 (75% / 200K)".loc,
                            "long" to "长上下文 (85% / 350K)".loc,
                            "custom" to "自定义".loc
                        ),
                        selectedKey = activePreset,
                        onSelect = { preset ->
                            haptic.light()
                            when (preset) {
                                "saver" -> {
                                    forceCustom = false
                                    onPatch(
                                        prefs.copy(autoCompactThresholdPercent = 60, autoCompactThresholdTokens = 150000L),
                                        buildJsonObject { put("autoCompactThresholdPercent", 60); put("autoCompactThresholdTokens", 150000L) }
                                    )
                                }
                                "balanced" -> {
                                    forceCustom = false
                                    onPatch(
                                        prefs.copy(autoCompactThresholdPercent = 75, autoCompactThresholdTokens = 200000L),
                                        buildJsonObject { put("autoCompactThresholdPercent", 75); put("autoCompactThresholdTokens", 200000L) }
                                    )
                                }
                                "long" -> {
                                    forceCustom = false
                                    onPatch(
                                        prefs.copy(autoCompactThresholdPercent = 85, autoCompactThresholdTokens = 350000L),
                                        buildJsonObject { put("autoCompactThresholdPercent", 85); put("autoCompactThresholdTokens", 350000L) }
                                    )
                                }
                                else -> forceCustom = true
                            }
                        }
                    )

                    if (activePreset == "custom") {
                        Text(text = "占比上限".loc, color = colors.textSecondary, fontSize = 12.sp)
                        AutoCompactChipRow(
                            options = listOf(50, 55, 60, 65, 70, 75, 80, 85, 90).map { it.toString() to "$it%" },
                            selectedKey = pct.toString(),
                            onSelect = { raw ->
                                val v = raw.toIntOrNull() ?: return@AutoCompactChipRow
                                haptic.light()
                                onPatch(
                                    prefs.copy(autoCompactThresholdPercent = v),
                                    buildJsonObject { put("autoCompactThresholdPercent", v) }
                                )
                            }
                        )
                        Text(text = "Token 封顶".loc, color = colors.textSecondary, fontSize = 12.sp)
                        AutoCompactChipRow(
                            options = listOf(
                                "0" to "不限".loc,
                                "120000" to "120K",
                                "150000" to "150K",
                                "200000" to "200K",
                                "300000" to "300K",
                                "350000" to "350K",
                                "400000" to "400K",
                                "500000" to "500K"
                            ),
                            selectedKey = tok.toString(),
                            onSelect = { raw ->
                                val v = raw.toLongOrNull() ?: return@AutoCompactChipRow
                                haptic.light()
                                onPatch(
                                    prefs.copy(autoCompactThresholdTokens = v),
                                    buildJsonObject { put("autoCompactThresholdTokens", v) }
                                )
                            }
                        )
                    }

                    Text(text = "回合后静置等待".loc, color = colors.textSecondary, fontSize = 12.sp, fontWeight = FontWeight.Medium)
                    AutoCompactChipRow(
                        options = listOf(
                            "60" to "60 秒".loc,
                            "90" to "90 秒（推荐）".loc,
                            "180" to "180 秒".loc
                        ),
                        selectedKey = settle.toString(),
                        onSelect = { raw ->
                            val v = raw.toIntOrNull() ?: return@AutoCompactChipRow
                            haptic.light()
                            onPatch(
                                prefs.copy(autoCompactSettleSec = v),
                                buildJsonObject { put("autoCompactSettleSec", v) }
                            )
                        }
                    )

                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
                            Text(text = "闲置冷缓存预压缩".loc, color = colors.textPrimary, fontSize = 13.5.sp, fontWeight = FontWeight.Medium)
                            Text(text = "高上下文离开超过热缓存窗时预先压缩，省冷缓存重算".loc, color = colors.textMuted, fontSize = 11.sp)
                        }
                        Switch(
                            checked = idleOn,
                            onCheckedChange = { enabled ->
                                haptic.light()
                                onPatch(
                                    prefs.copy(autoCompactIdleEnabled = enabled),
                                    buildJsonObject { put("autoCompactIdleEnabled", enabled) }
                                )
                            }
                        )
                    }

                    if (idleOn) {
                        Text(text = "闲置时长".loc, color = colors.textSecondary, fontSize = 12.sp)
                        AutoCompactChipRow(
                            options = listOf(
                                "10" to "10 分钟".loc,
                                "15" to "15 分钟".loc,
                                "30" to "30 分钟".loc
                            ),
                            selectedKey = idleMins.toString(),
                            onSelect = { raw ->
                                val v = raw.toIntOrNull() ?: return@AutoCompactChipRow
                                haptic.light()
                                onPatch(
                                    prefs.copy(autoCompactIdleMinutes = v),
                                    buildJsonObject { put("autoCompactIdleMinutes", v) }
                                )
                            }
                        )
                        Text(text = "最低上下文".loc, color = colors.textSecondary, fontSize = 12.sp)
                        AutoCompactChipRow(
                            options = listOf("100000" to "100K", "120000" to "120K", "150000" to "150K"),
                            selectedKey = idleTok.toString(),
                            onSelect = { raw ->
                                val v = raw.toLongOrNull() ?: return@AutoCompactChipRow
                                haptic.light()
                                onPatch(
                                    prefs.copy(autoCompactIdleMinTokens = v),
                                    buildJsonObject { put("autoCompactIdleMinTokens", v) }
                                )
                            }
                        )
                    }

                    if (!prefs.postCompactRehydrateEnabled) {
                        Text(
                            text = "建议同时开启下方「压缩后自动回灌上下文」，压缩后自动保留目标与关键文件脉络。".loc,
                            color = colors.accentOrange,
                            fontSize = 11.5.sp
                        )
                    }
                }

                Text(
                    text = "开启后仅对新活跃会话生效；运行中、待审批或有排队消息时自动跳过，并共享「压缩后回灌」的生效范围。".loc,
                    color = colors.textMuted,
                    fontSize = 11.sp
                )
            }
        },
        confirmButton = {
            TextButton(onClick = onDismiss) {
                Text("完成".loc, color = colors.accentBlue, fontWeight = FontWeight.SemiBold)
            }
        }
    )
}

