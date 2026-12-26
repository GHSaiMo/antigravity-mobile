package com.antigravity.mobile.ui.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.ErrorOutline
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material.icons.filled.Translate
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.State
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInWindow
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.ThinkingBlockItem
import com.antigravity.mobile.data.model.ToolCallItem
import com.antigravity.mobile.data.model.ToolDetailItem
import com.antigravity.mobile.data.service.AIAssistCache
import com.antigravity.mobile.data.service.AIAssistTranslateItem
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.ToolLocalization
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONObject
import kotlin.math.floor

internal data class NormalizedToolDetail(
    val kind: String,
    val prefix: String,
    val title: String,
    val fileUri: String?,
    val fileName: String?,
    val startLine: Int?,
    val endLine: Int?,
    val command: String?
)

internal object DesktopToolFormatter {
    fun shortThinkingDuration(raw: String?): String? {
        val trimmed = raw?.trim().orEmpty()
        if (trimmed.isEmpty()) return null
        if (trimmed.endsWith("s") && !trimmed.endsWith("ms") && !trimmed.contains("m")) {
            val secsDouble = trimmed.dropLast(1).trim().toDoubleOrNull()
            if (secsDouble != null) {
                val totalSecs = maxOf(1, floor(secsDouble).toInt())
                return if (totalSecs >= 60) {
                    val m = totalSecs / 60
                    val s = totalSecs % 60
                    if (s > 0) "${m}m ${s}s" else "${m}m"
                } else {
                    "${totalSecs}s"
                }
            }
        }
        return trimmed
    }

    fun thinkingTitle(duration: String?, isRunning: Boolean, lang: L10n.AppLang = L10n.currentLang): String {
        if (isRunning) {
            return when (lang) {
                L10n.AppLang.ZH -> "思考中..."
                L10n.AppLang.ZH_HANT -> "思考中..."
                L10n.AppLang.JA -> "思考中..."
                L10n.AppLang.TR -> "Düşünüyor..."
                L10n.AppLang.VI -> "Đang suy nghĩ..."
                L10n.AppLang.KO -> "생각 중..."
                L10n.AppLang.PT_BR -> "Pensando..."
                L10n.AppLang.RU -> "Размышляю..."
                L10n.AppLang.ES -> "Pensando..."
                L10n.AppLang.DE -> "Denkt nach..."
                L10n.AppLang.FR -> "Réflexion..."
                L10n.AppLang.ID -> "Sedang berpikir..."
                L10n.AppLang.TH -> "กำลังคิด..."
                L10n.AppLang.IT -> "Ragionamento..."
                L10n.AppLang.PL -> "Myślenie..."
                L10n.AppLang.AR -> "جارٍ التفكير..."
                L10n.AppLang.UK -> "Міркування..."
                L10n.AppLang.HE -> "חושב..."
                L10n.AppLang.MS -> "Sedang berfikir..."
                L10n.AppLang.EN -> "Thinking..."
            }
        }
        val dur = shortThinkingDuration(duration)
        if (!dur.isNullOrBlank()) {
            return when (lang) {
                L10n.AppLang.ZH -> "已思考 $dur"
                L10n.AppLang.ZH_HANT -> "已思考 $dur"
                L10n.AppLang.JA -> "$dur 思考"
                L10n.AppLang.TR -> "$dur düşündü"
                L10n.AppLang.VI -> "Đã suy nghĩ $dur"
                L10n.AppLang.KO -> "$dur 동안 생각함"
                L10n.AppLang.PT_BR -> "Pensou por $dur"
                L10n.AppLang.RU -> "Размышлял $dur"
                L10n.AppLang.ES -> "Pensó durante $dur"
                L10n.AppLang.DE -> "$dur nachgedacht"
                L10n.AppLang.FR -> "Réfléchi pendant $dur"
                L10n.AppLang.ID -> "Berpikir selama $dur"
                L10n.AppLang.TH -> "ใช้เวลาคิด $dur"
                L10n.AppLang.IT -> "Ha riflettuto per $dur"
                L10n.AppLang.PL -> "Myślał przez $dur"
                L10n.AppLang.AR -> "فكّر لمدة $dur"
                L10n.AppLang.UK -> "Міркував $dur"
                L10n.AppLang.HE -> "חשב במשך $dur"
                L10n.AppLang.MS -> "Berfikir selama $dur"
                L10n.AppLang.EN -> "Thought for $dur"
            }
        }
        return when (lang) {
            L10n.AppLang.ZH -> "思考过程"
            L10n.AppLang.ZH_HANT -> "思考過程"
            L10n.AppLang.JA -> "思考プロセス"
            L10n.AppLang.TR -> "Düşünce Süreci"
            L10n.AppLang.VI -> "Quá trình suy luận"
            L10n.AppLang.KO -> "사고 과정"
            L10n.AppLang.PT_BR -> "Processo de Pensamento"
            L10n.AppLang.RU -> "Ход мыслей"
            L10n.AppLang.ES -> "Proceso de pensamiento"
            L10n.AppLang.DE -> "Denkprozess"
            L10n.AppLang.FR -> "Processus de réflexion"
            L10n.AppLang.ID -> "Proses Berpikir"
            L10n.AppLang.TH -> "กระบวนการคิด"
            L10n.AppLang.IT -> "Processo di ragionamento"
            L10n.AppLang.PL -> "Proces myślenia"
            L10n.AppLang.AR -> "عملية التفكير"
            L10n.AppLang.UK -> "Хід думок"
            L10n.AppLang.HE -> "תהליך חשיבה"
            L10n.AppLang.MS -> "Proses Pemikiran"
            L10n.AppLang.EN -> "Thought Process"
        }
    }

    fun localizedPrefix(raw: String?, lang: L10n.AppLang = L10n.currentLang): String {
        val p = raw?.trim().orEmpty()
        if (p.isEmpty() || lang == L10n.AppLang.EN) return p
        fun pick(zh: String, zhHant: String, ja: String, tr: String, vi: String, ko: String, ptBR: String, ru: String, es: String, de: String, fr: String, id: String, th: String, it: String, pl: String, ar: String, uk: String, he: String, ms: String): String = when (lang) {
            L10n.AppLang.ZH -> zh
            L10n.AppLang.ZH_HANT -> zhHant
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
            L10n.AppLang.EN -> p
        }
        return when (p.lowercase()) {
            "analyzed" -> pick("已分析", "已分析", "分析済み", "Analiz edildi", "Đã phân tích", "분석 완료", "Analisado", "Проанализировано", "Analizado", "Analysiert", "Analysé", "Dianalisis", "วิเคราะห์แล้ว", "Analizzato", "Przeanalizowano", "تم التحليل", "Проаналізовано", "נותח", "Dianalisis")
            "analyzing" -> pick("正在分析", "正在分析", "分析中", "Analiz ediliyor", "Đang phân tích", "분석 중", "Analisando", "Анализ", "Analizando", "Analysiere", "Analyse", "Menganalisis", "กำลังวิเคราะห์", "Analisi", "Analizowanie", "جارٍ التحليل", "Аналіз", "מנתח", "Menganalisis")
            "read" -> pick("已读取", "已讀取", "読み取り済み", "Okundu", "Đã đọc", "읽음", "Lido", "Прочитано", "Leído", "Gelesen", "Lu", "Dibaca", "อ่านแล้ว", "Letto", "Odczytano", "تمت القراءة", "Прочитано", "נקרא", "Dibaca")
            "reading" -> pick("正在读取", "正在讀取", "読み取り中", "Okunuyor", "Đang đọc", "읽는 중", "Lendo", "Чтение", "Leyendo", "Lese", "Lecture", "Membaca", "กำลังอ่าน", "Lettura", "Odczytywanie", "جارٍ القراءة", "Читання", "קורא", "Membaca")
            "edited" -> pick("已编辑", "已編輯", "編集済み", "Düzenlendi", "Đã sửa", "편집됨", "Editado", "Изменено", "Editado", "Bearbeitet", "Modifié", "Diedit", "แก้ไขแล้ว", "Modificato", "Zmodyfikowano", "تم التعديل", "Змінено", "נערך", "Disunting")
            "editing" -> pick("正在编辑", "正在編輯", "編集中", "Düzenleniyor", "Đang sửa", "편집 중", "Editando", "Редактирование", "Editando", "Bearbeite", "Modification", "Mengedit", "กำลังแก้ไข", "Modifica", "Edytowanie", "جارٍ التعديل", "Редагування", "עורך", "Menyunting")
            "created" -> pick("已创建", "已建立", "作成済み", "Oluşturuldu", "Đã tạo", "생성됨", "Criado", "Создано", "Creado", "Erstellt", "Créé", "Dibuat", "สร้างแล้ว", "Creato", "Utworzono", "تم الإنشاء", "Створено", "נוצר", "Dicipta")
            "creating" -> pick("正在创建", "正在建立", "作成中", "Oluşturuluyor", "Đang tạo", "생성 중", "Criando", "Создание", "Creando", "Erstelle", "Création", "Membuat", "กำลังสร้าง", "Creazione", "Tworzenie", "جارٍ الإنشاء", "Створення", "יוצר", "Mencipta")
            "deleted" -> pick("已删除", "已刪除", "削除済み", "Silindi", "Đã xóa", "삭제됨", "Excluído", "Удалено", "Eliminado", "Gelöscht", "Supprimé", "Dihapus", "ลบแล้ว", "Eliminato", "Usunięto", "تم الحذف", "Видалено", "נמחק", "Dipadam")
            "deleting" -> pick("正在删除", "正在刪除", "削除中", "Siliniyor", "Đang xóa", "삭제 중", "Excluindo", "Удаление", "Eliminando", "Lösche", "Suppression", "Menghapus", "กำลังลบ", "Eliminazione", "Usuwanie", "جارٍ الحذف", "Видалення", "מוחק", "Memadam")
            "ran" -> pick("已运行", "已執行", "実行済み", "Çalıştırıldı", "Đã chạy", "실행됨", "Executado", "Выполнено", "Ejecutado", "Ausgeführt", "Exécuté", "Dijalankan", "รันแล้ว", "Eseguito", "Uruchomiono", "تم التشغيل", "Виконано", "הורץ", "Dijalankan")
            "running" -> pick("正在运行", "正在執行", "実行中", "Çalıştırılıyor", "Đang chạy", "실행 중", "Executando", "Выполнение", "Ejecutando", "Läuft", "Exécution", "Menjalankan", "กำลังรัน", "Esecuzione", "Uruchamianie", "جارٍ التشغيل", "Виконання", "מריץ", "Menjalankan")
            "run" -> pick("运行", "執行", "実行", "Çalıştır", "Chạy", "실행", "Executar", "Запустить", "Ejecutar", "Ausführen", "Exécuter", "Jalankan", "รัน", "Esegui", "Uruchom", "تشغيل", "Запустити", "הרצה", "Jalankan")
            "searched" -> pick("已搜索", "已搜尋", "検索済み", "Arandı", "Đã tìm", "검색됨", "Pesquisado", "Найдено", "Buscado", "Gesucht", "Recherché", "Dicari", "ค้นหาแล้ว", "Cercato", "Wyszukano", "تم البحث", "Знайдено", "חופש", "Dicari")
            "searching" -> pick("正在搜索", "正在搜尋", "検索中", "Aranıyor", "Đang tìm", "검색 중", "Pesquisando", "Поиск", "Buscando", "Suche", "Recherche", "Mencari", "กำลังค้นหา", "Ricerca", "Wyszukiwanie", "جارٍ البحث", "Пошук", "מחפש", "Mencari")
            "listed" -> pick("已浏览", "已瀏覽", "一覧取得済み", "Listelendi", "Đã liệt kê", "조회됨", "Listado", "Просмотрено", "Listado", "Aufgelistet", "Listé", "Ditampilkan", "แสดงรายการแล้ว", "Elencato", "Wyświetlono", "تم العرض", "Переглянуто", "הוצג", "Disenaraikan")
            "listing" -> pick("正在浏览", "正在瀏覽", "一覧取得中", "Listeleniyor", "Đang liệt kê", "조회 중", "Listando", "Просмотр", "Listando", "Liste auf", "Listage", "Menampilkan", "กำลังแสดงรายการ", "Elenco", "Wyświetlanie", "جارٍ العرض", "Перегляд", "מציג", "Menyenaraikan")
            "rejected" -> pick("已拒绝", "已拒絕", "拒否済み", "Reddedildi", "Đã từ chối", "거부됨", "Recusado", "Отклонено", "Rechazado", "Abgelehnt", "Refusé", "Ditolak", "ปฏิเสธแล้ว", "Rifiutato", "Odrzucono", "تم الرفض", "Відхилено", "נדחה", "Ditolak")
            "canceled" -> pick("已取消", "已取消", "キャンセル済み", "İptal edildi", "Đã hủy", "취소됨", "Cancelado", "Отменено", "Cancelado", "Abgebrochen", "Annulé", "Dibatalkan", "ยกเลิกแล้ว", "Annullato", "Anulowano", "تم الإلغاء", "Скасовано", "בוטל", "Dibatalkan")
            "interrupted" -> pick("已中断", "已中斷", "中断", "Kesildi", "Đã gián đoạn", "중단됨", "Interrompido", "Прервано", "Interrumpido", "Unterbrochen", "Interrompu", "Terputus", "ถูกขัดจังหวะ", "Interrotto", "Przerwano", "تمت المقاطعة", "Перервано", "נקטע", "Tergendala")
            "errored" -> pick("执行出错", "執行錯誤", "エラー", "Hata oluştu", "Lỗi thực thi", "오류 발생", "Erro", "Ошибка", "Error", "Fehler", "Erreur", "Error", "ผิดพลาด", "Errore", "Błąd", "خطأ في التنفيذ", "Помилка", "שגיאה", "Ralat")
            "canceled edit to" -> pick("已取消编辑", "已取消編輯", "編集キャンセル", "Düzenleme iptal:", "Đã hủy sửa", "편집 취소", "Edição cancelada:", "Правка отменена:", "Edición cancelada:", "Bearbeitung abgebrochen:", "Modification annulée :", "Edit dibatalkan:", "ยกเลิกการแก้ไข:", "Modifica annullata:", "Anulowano edycję:", "أُلغي تعديل:", "Скасовано редагування:", "עריכה בוטלה:", "Suntingan dibatalkan:")
            "canceled creation of" -> pick("已取消创建", "已取消建立", "作成キャンセル", "Oluşturma iptal:", "Đã hủy tạo", "생성 취소", "Criação cancelada:", "Создание отменено:", "Creación cancelada:", "Erstellung abgebrochen:", "Création annulée :", "Pembuatan dibatalkan:", "ยกเลิกการสร้าง:", "Creazione annullata:", "Anulowano tworzenie:", "أُلغي إنشاء:", "Скасовано створення:", "יצירה בוטלה:", "Penciptaan dibatalkan:")
            "canceled deletion of" -> pick("已取消删除", "已取消刪除", "削除キャンセル", "Silme iptal:", "Đã hủy xóa", "삭제 취소", "Exclusão cancelada:", "Удаление отменено:", "Eliminación cancelada:", "Löschung abgebrochen:", "Suppression annulée :", "Penghapusan dibatalkan:", "ยกเลิกการลบ:", "Eliminazione annullata:", "Anulowano usunięcie:", "أُلغي حذف:", "Скасовано видалення:", "מחיקה בוטלה:", "Pemadaman dibatalkan:")
            else -> p
        }
    }

    fun resultsBadge(count: Int, lang: L10n.AppLang = L10n.currentLang): String = when (lang) {
        L10n.AppLang.ZH -> "$count 条结果"
        L10n.AppLang.ZH_HANT -> "$count 筆結果"
        L10n.AppLang.JA -> "$count 件"
        L10n.AppLang.TR -> "$count sonuç"
        L10n.AppLang.VI -> "$count kết quả"
        L10n.AppLang.KO -> "${count}건"
        L10n.AppLang.PT_BR -> if (count == 1) "1 resultado" else "$count resultados"
        L10n.AppLang.RU -> "Результатов: $count"
        L10n.AppLang.ES -> if (count == 1) "1 resultado" else "$count resultados"
        L10n.AppLang.DE -> if (count == 1) "1 Ergebnis" else "$count Ergebnisse"
        L10n.AppLang.FR -> L10n.frPlural(count, "résultat", "résultats")
        L10n.AppLang.ID -> "$count hasil"
        L10n.AppLang.TH -> "$count ผลลัพธ์"
        L10n.AppLang.IT -> L10n.itPlural(count, "risultato", "risultati")
        L10n.AppLang.PL -> L10n.plPlural(count, "wynik", "wyniki", "wyników")
        L10n.AppLang.AR -> L10n.arPlural(count, "0 نتائج", "نتيجة واحدة", "نتيجتان", "$count نتائج", "$count نتيجة", "$count نتيجة")
        L10n.AppLang.UK -> L10n.ukPlural(count, "результат", "результати", "результатів")
        L10n.AppLang.HE -> L10n.hePlural(count, "תוצאה אחת", "2 תוצאות", "$count תוצאות")
        L10n.AppLang.MS -> "$count keputusan"
        L10n.AppLang.EN -> if (count == 1) "1 result" else "$count results"
    }

    fun hiddenLinesText(count: Int, lang: L10n.AppLang = L10n.currentLang): String = when (lang) {
        L10n.AppLang.ZH -> "…（上方已省略 $count 行）"
        L10n.AppLang.ZH_HANT -> "…（上方已省略 $count 行）"
        L10n.AppLang.JA -> "…（上部の $count 行を省略）"
        L10n.AppLang.TR -> "… (yukarıdaki $count satır gizlendi)"
        L10n.AppLang.VI -> "… (đã ẩn $count dòng phía trên)"
        L10n.AppLang.KO -> "… (위 ${count}줄 생략됨)"
        L10n.AppLang.PT_BR -> "… ($count ${if (count == 1) "linha oculta" else "linhas ocultas"} acima)"
        L10n.AppLang.RU -> "… (скрыто строк выше: $count)"
        L10n.AppLang.ES -> "… ($count ${if (count == 1) "línea oculta" else "líneas ocultas"} arriba)"
        L10n.AppLang.DE -> "… ($count ${if (count == 1) "Zeile" else "Zeilen"} oben ausgeblendet)"
        L10n.AppLang.FR -> "… (${L10n.frPlural(count, "ligne masquée", "lignes masquées")} au-dessus)"
        L10n.AppLang.ID -> "… ($count baris di atas disembunyikan)"
        L10n.AppLang.TH -> "… (ซ่อน $count บรรทัดด้านบน)"
        L10n.AppLang.IT -> "… (${L10n.itPlural(count, "riga nascosta", "righe nascoste")} sopra)"
        L10n.AppLang.PL -> "… (ukryto ${L10n.plPlural(count, "wiersz", "wiersze", "wierszy")} powyżej)"
        L10n.AppLang.AR -> "… (أُخفي ${L10n.arPlural(count, "0 أسطر", "سطر واحد", "سطران", "$count أسطر", "$count سطراً", "$count سطر")} أعلاه)"
        L10n.AppLang.UK -> "… (приховано ${L10n.ukPlural(count, "рядок", "рядки", "рядків")} вище)"
        L10n.AppLang.HE -> "… (הוסתרו ${L10n.hePlural(count, "שורה אחת", "2 שורות", "$count שורות")} למעלה)"
        L10n.AppLang.MS -> "… ($count baris di atas disembunyikan)"
        L10n.AppLang.EN -> "… ($count ${if (count == 1) "line" else "lines"} above hidden)"
    }

    fun lineRangeSuffix(start: Int?, end: Int?): String {
        val s = start ?: 0
        val e = end ?: 0
        return when {
            s > 0 && e > 0 && e != s -> "#L$s-$e"
            s > 0 -> "#L$s"
            e > 0 -> "#L1-$e"
            else -> ""
        }
    }

    fun resolvedKind(item: ToolDetailItem): String {
        item.kind?.takeIf { it.isNotBlank() }?.let { return it }
        val lower = item.name.lowercase()
        return when {
            lower in setOf("run_command", "shell_command", "command", "command_status") -> "terminal"
            lower in setOf("read_file", "view_file", "read_url_content") -> "read"
            lower in setOf(
                "edit_file", "write_file", "write_to_file",
                "replace_file_content", "multi_replace_file_content",
                "create_file", "delete_file", "code_action"
            ) -> "edit"
            lower in setOf("list_dir", "list_directory") -> "list"
            lower.contains("search") || lower.contains("grep") || lower.contains("find") -> "search"
            lower.startsWith("mcp_") || lower in setOf("call_mcp_tool", "mcp_tool") -> "mcp"
            else -> "other"
        }
    }

    fun normalize(item: ToolDetailItem): NormalizedToolDetail {
        val kind = resolvedKind(item)
        var prefix = item.prefix.orEmpty().trim()
        var title = item.title.orEmpty().trim()
        var fileUri = item.fileUri?.takeIf { it.isNotBlank() }
        var fileName = item.fileName?.takeIf { it.isNotBlank() }
        var startLine = item.startLine
        var endLine = item.endLine
        var command = item.command?.takeIf { it.isNotBlank() }

        val rawSummary = item.effectiveSummary.trim()
        if (rawSummary.startsWith("{")) {
            runCatching {
                val obj = JSONObject(rawSummary)
                if (fileName == null) {
                    val path = listOf("Path", "AbsolutePath", "TargetFile", "path", "DirectoryPath")
                        .firstNotNullOfOrNull { k -> obj.optString(k).takeIf { it.isNotBlank() } }
                    if (!path.isNullOrBlank()) {
                        fileUri = fileUri ?: if (path.startsWith("file://")) path else "file://$path"
                        fileName = path.removePrefix("file://").trimEnd('/', '\\').substringAfterLast('/').substringAfterLast('\\')
                    }
                }
                if (startLine == null) {
                    val s = obj.optInt("StartLine", 0)
                    if (s > 0) startLine = s
                }
                if (endLine == null) {
                    val e = obj.optInt("EndLine", 0)
                    if (e > 0) endLine = e
                }
                if (command == null) {
                    command = listOf("CommandLine", "commandLine", "command")
                        .firstNotNullOfOrNull { k -> obj.optString(k).takeIf { it.isNotBlank() } }
                }
                if (title.isEmpty()) {
                    title = listOf("toolSummary", "Query", "query", "Pattern")
                        .firstNotNullOfOrNull { k -> obj.optString(k).takeIf { it.isNotBlank() } }
                        .orEmpty()
                }
            }
        } else if (title.isEmpty() && fileName == null && command == null && rawSummary.isNotEmpty()) {
            if (kind == "terminal") {
                command = rawSummary
            } else {
                title = rawSummary
            }
        }

        if (prefix.isEmpty()) {
            val running = item.status.equals("running", ignoreCase = true)
            prefix = when (kind) {
                "read", "list" -> if (running) "Analyzing" else "Analyzed"
                "edit" -> if (running) "Editing" else "Edited"
                "terminal" -> if (running) "Running" else "Ran"
                "search" -> if (running) "Searching" else "Searched"
                else -> ""
            }
        }

        return NormalizedToolDetail(kind, prefix, title, fileUri, fileName, startLine, endLine, command)
    }

    fun completedSummary(
        toolCount: Int,
        toolNames: List<String>,
        toolCalls: List<ToolCallItem>,
        toolDetails: List<ToolDetailItem>?,
        thinkingText: String?,
        thinkingDuration: String?,
        thinkingBlocks: List<ThinkingBlockItem>?,
        lang: L10n.AppLang = L10n.currentLang
    ): String {
        val details = toolDetails.orEmpty()
        val effectiveCount = maxOf(details.size, toolCount, toolNames.size, toolCalls.size)

        if (effectiveCount == 0) {
            val bestDur = thinkingBlocks?.lastOrNull { !it.duration.isNullOrBlank() }?.duration ?: thinkingDuration
            if (!thinkingText.isNullOrBlank() || !thinkingBlocks.isNullOrEmpty()) {
                return thinkingTitle(bestDur, isRunning = false, lang = lang)
            }
            return when (lang) {
                L10n.AppLang.ZH -> "已完成"
                L10n.AppLang.ZH_HANT -> "已完成"
                L10n.AppLang.JA -> "完了"
                L10n.AppLang.TR -> "Tamamlandı"
                L10n.AppLang.VI -> "Hoàn tất"
                L10n.AppLang.KO -> "완료"
                L10n.AppLang.PT_BR -> "Concluído"
                L10n.AppLang.RU -> "Готово"
                L10n.AppLang.ES -> "Listo"
                L10n.AppLang.DE -> "Fertig"
                L10n.AppLang.FR -> "Terminé"
                L10n.AppLang.ID -> "Selesai"
                L10n.AppLang.TH -> "เสร็จสิ้น"
                L10n.AppLang.IT -> "Completato"
                L10n.AppLang.PL -> "Gotowe"
                L10n.AppLang.AR -> "تم"
                L10n.AppLang.UK -> "Готово"
                L10n.AppLang.HE -> "הושלם"
                L10n.AppLang.MS -> "Selesai"
                L10n.AppLang.EN -> "Done"
            }
        }

        var exploredCount = 0
        val exploredFileKeys = mutableSetOf<String>()
        var exploredFileCount = 0
        var exploredArtifactCount = 0

        var terminalCount = 0

        var editCount = 0
        val editFileKeys = mutableSetOf<String>()
        var editFileCount = 0
        var editArtifactCount = 0

        if (details.isNotEmpty()) {
            for (item in details) {
                if (item.status.equals("error", ignoreCase = true)) continue
                val kind = resolvedKind(item)
                when (kind) {
                    "terminal" -> terminalCount++
                    "edit" -> {
                        editCount++
                        val key = (item.fileUri ?: item.fileName).orEmpty().trim()
                        if (key.isNotEmpty()) {
                            if (editFileKeys.add(key)) {
                                if (item.isArtifact == true) editArtifactCount++ else editFileCount++
                            }
                        } else {
                            editFileCount++
                        }
                    }
                    else -> {
                        exploredCount++
                        if (kind == "read" || kind == "list") {
                            val key = (item.fileUri ?: item.fileName).orEmpty().trim()
                            if (key.isNotEmpty() && exploredFileKeys.add(key)) {
                                if (item.isArtifact == true) exploredArtifactCount++ else exploredFileCount++
                            }
                        }
                    }
                }
            }
        } else {
            val names = if (toolNames.isNotEmpty()) toolNames else toolCalls.map { it.name.ifBlank { it.type } }
            for (raw in names) {
                val lower = raw.lowercase()
                when {
                    lower.contains("command") || lower == "run_command" || lower == "shell_command" -> terminalCount++
                    lower.contains("edit") || lower.contains("write") || lower.contains("replace") ||
                        lower.contains("create_file") || lower.contains("delete_file") -> {
                        editCount++; editFileCount++
                    }
                    else -> {
                        exploredCount++
                        if (lower.contains("file") || lower.contains("read") || lower.contains("view") || lower.contains("dir")) {
                            exploredFileCount++
                        }
                    }
                }
            }
        }

        fun targetNoun(files: Int, artifacts: Int): String = when (lang) {
            L10n.AppLang.ZH -> when {
                files > 0 -> "文件"
                artifacts > 0 -> "文档"
                else -> ""
            }
            L10n.AppLang.ZH_HANT -> when {
                files > 0 -> "檔案"
                artifacts > 0 -> "文件"
                else -> ""
            }
            L10n.AppLang.JA -> when {
                files > 0 -> "ファイル"
                artifacts > 0 -> "ドキュメント"
                else -> ""
            }
            L10n.AppLang.TR -> when {
                files > 0 -> if (files + artifacts == 1) "dosya" else "dosyalar"
                artifacts > 0 -> if (artifacts == 1) "çıktı" else "çıktılar"
                else -> ""
            }
            L10n.AppLang.VI -> when {
                files > 0 -> "tệp"
                artifacts > 0 -> "kết quả"
                else -> ""
            }
            L10n.AppLang.KO -> when {
                files > 0 -> "파일"
                artifacts > 0 -> "문서"
                else -> ""
            }
            L10n.AppLang.PT_BR -> when {
                files > 0 -> if (files + artifacts == 1) "arquivo" else "arquivos"
                artifacts > 0 -> if (artifacts == 1) "artefato" else "artefatos"
                else -> ""
            }
            L10n.AppLang.RU -> when {
                files > 0 -> if (files + artifacts == 1) "файл" else "файлы"
                artifacts > 0 -> if (artifacts == 1) "артефакт" else "артефакты"
                else -> ""
            }
            L10n.AppLang.ES -> when {
                files > 0 -> if (files + artifacts == 1) "archivo" else "archivos"
                artifacts > 0 -> if (artifacts == 1) "artefacto" else "artefactos"
                else -> ""
            }
            L10n.AppLang.DE -> when {
                files > 0 -> if (files + artifacts == 1) "Datei" else "Dateien"
                artifacts > 0 -> if (artifacts == 1) "Artefakt" else "Artefakte"
                else -> ""
            }
            L10n.AppLang.FR -> when {
                files > 0 -> if (files + artifacts == 1) "fichier" else "fichiers"
                artifacts > 0 -> if (artifacts == 1) "artefact" else "artefacts"
                else -> ""
            }
            L10n.AppLang.ID -> when {
                files > 0 -> "file"
                artifacts > 0 -> "artefak"
                else -> ""
            }
            L10n.AppLang.TH -> when {
                files > 0 -> "ไฟล์"
                artifacts > 0 -> "อาร์ติแฟกต์"
                else -> ""
            }
            L10n.AppLang.IT -> when {
                files > 0 -> "file"
                artifacts > 0 -> if (artifacts == 1) "artefatto" else "artefatti"
                else -> ""
            }
            L10n.AppLang.PL -> when {
                files > 0 -> if (files + artifacts == 1) "plik" else "pliki"
                artifacts > 0 -> if (artifacts == 1) "artefakt" else "artefakty"
                else -> ""
            }
            L10n.AppLang.AR -> when {
                files > 0 -> if (files + artifacts == 1) "ملفاً" else "ملفات"
                artifacts > 0 -> if (artifacts == 1) "ملفاً ناتجاً" else "مخرجات"
                else -> ""
            }
            L10n.AppLang.UK -> when {
                files > 0 -> if (files + artifacts == 1) "файл" else "файли"
                artifacts > 0 -> if (artifacts == 1) "артефакт" else "артефакти"
                else -> ""
            }
            L10n.AppLang.HE -> when {
                files > 0 -> if (files + artifacts == 1) "קובץ" else "קבצים"
                artifacts > 0 -> if (artifacts == 1) "ארטיפקט" else "ארטיפקטים"
                else -> ""
            }
            L10n.AppLang.MS -> when {
                files > 0 -> "fail"
                artifacts > 0 -> "artifak"
                else -> ""
            }
            L10n.AppLang.EN -> when {
                files > 0 -> if (files + artifacts == 1) "file" else "files"
                artifacts > 0 -> if (artifacts == 1) "artifact" else "artifacts"
                else -> ""
            }
        }

        val parts = mutableListOf<String>()
        if (exploredCount > 0) {
            val noun = targetNoun(exploredFileCount, exploredArtifactCount)
            parts.add(
                when (lang) {
                    L10n.AppLang.ZH -> if (noun.isEmpty()) "已探索" else "已浏览$noun"
                    L10n.AppLang.ZH_HANT -> if (noun.isEmpty()) "已探索" else "已瀏覽$noun"
                    L10n.AppLang.JA -> if (noun.isEmpty()) "調査済み" else "${noun}を調査"
                    L10n.AppLang.TR -> if (noun.isEmpty()) "İncelendi" else "$noun incelendi"
                    L10n.AppLang.VI -> if (noun.isEmpty()) "Đã khám phá" else "Đã xem $noun"
                    L10n.AppLang.KO -> if (noun.isEmpty()) "탐색함" else "$noun 탐색"
                    L10n.AppLang.PT_BR -> if (noun.isEmpty()) "Explorou" else "Explorou $noun"
                    L10n.AppLang.RU -> when {
                        noun.isEmpty() -> "Изучено"
                        exploredFileCount + exploredArtifactCount == 1 -> "Изучен $noun"
                        else -> "Изучены $noun"
                    }
                    L10n.AppLang.ES -> if (noun.isEmpty()) "Exploró" else "Exploró $noun"
                    L10n.AppLang.DE -> if (noun.isEmpty()) "Untersucht" else "$noun untersucht"
                    L10n.AppLang.FR -> if (noun.isEmpty()) "Exploré" else "Exploré $noun"
                    L10n.AppLang.ID -> if (noun.isEmpty()) "Menjelajahi" else "Menjelajahi $noun"
                    L10n.AppLang.TH -> if (noun.isEmpty()) "สำรวจแล้ว" else "สำรวจ$noun"
                    L10n.AppLang.IT -> if (noun.isEmpty()) "Esplorato" else "Esplorato $noun"
                    L10n.AppLang.PL -> if (noun.isEmpty()) "Przejrzano" else "Przejrzano $noun"
                    L10n.AppLang.AR -> if (noun.isEmpty()) "استكشف" else "استكشف $noun"
                    L10n.AppLang.UK -> if (noun.isEmpty()) "Переглянуто" else "Переглянуто $noun"
                    L10n.AppLang.HE -> if (noun.isEmpty()) "נחקר" else "נבדקו $noun"
                    L10n.AppLang.MS -> if (noun.isEmpty()) "Meneroka" else "Meneroka $noun"
                    L10n.AppLang.EN -> if (noun.isEmpty()) "Explored" else "Explored $noun"
                }
            )
        }
        if (terminalCount > 0) {
            parts.add(
                when (lang) {
                    L10n.AppLang.ZH -> if (parts.isEmpty()) "已运行命令" else "运行命令"
                    L10n.AppLang.ZH_HANT -> if (parts.isEmpty()) "已執行指令" else "執行指令"
                    L10n.AppLang.JA -> "コマンドを実行"
                    L10n.AppLang.TR -> if (terminalCount == 1) "komut çalıştırıldı" else "komutlar çalıştırıldı"
                    L10n.AppLang.VI -> if (parts.isEmpty()) "Đã chạy lệnh" else "chạy lệnh"
                    L10n.AppLang.KO -> "명령 실행"
                    L10n.AppLang.PT_BR -> "${if (parts.isEmpty()) "Executou" else "executou"} ${if (terminalCount == 1) "comando" else "comandos"}"
                    L10n.AppLang.RU -> if (terminalCount == 1) {
                        if (parts.isEmpty()) "Выполнена команда" else "выполнена команда"
                    } else {
                        if (parts.isEmpty()) "Выполнены команды" else "выполнены команды"
                    }
                    L10n.AppLang.ES -> "${if (parts.isEmpty()) "Ejecutó" else "ejecutó"} ${if (terminalCount == 1) "comando" else "comandos"}"
                    L10n.AppLang.DE -> if (terminalCount == 1) "Befehl ausgeführt" else "Befehle ausgeführt"
                    L10n.AppLang.FR -> "${if (parts.isEmpty()) "Exécuté" else "exécuté"} ${if (terminalCount == 1) "une commande" else "des commandes"}"
                    L10n.AppLang.ID -> if (parts.isEmpty()) "Menjalankan perintah" else "menjalankan perintah"
                    L10n.AppLang.TH -> "รันคำสั่งแล้ว"
                    L10n.AppLang.IT -> "${if (parts.isEmpty()) "Eseguito" else "eseguito"} ${if (terminalCount == 1) "comando" else "comandi"}"
                    L10n.AppLang.PL -> "${if (parts.isEmpty()) "Uruchomiono" else "uruchomiono"} ${if (terminalCount == 1) "polecenie" else "polecenia"}"
                    L10n.AppLang.AR -> "نفّذ ${if (terminalCount == 1) "أمراً" else "أوامر"}"
                    L10n.AppLang.UK -> "${if (parts.isEmpty()) "Виконано" else "виконано"} ${if (terminalCount == 1) "команду" else "команди"}"
                    L10n.AppLang.HE -> if (terminalCount == 1) "הורצה פקודה" else "הורצו פקודות"
                    L10n.AppLang.MS -> if (parts.isEmpty()) "Menjalankan perintah" else "menjalankan perintah"
                    L10n.AppLang.EN -> "${if (parts.isEmpty()) "Ran" else "ran"} ${if (terminalCount == 1) "command" else "commands"}"
                }
            )
        }
        if (editCount > 0) {
            val noun = targetNoun(editFileCount, editArtifactCount)
            parts.add(
                when (lang) {
                    L10n.AppLang.ZH -> {
                        val verb = if (parts.isEmpty()) "已编辑" else "编辑"
                        if (noun.isEmpty()) "${verb}文件" else "$verb$noun"
                    }
                    L10n.AppLang.ZH_HANT -> {
                        val verb = if (parts.isEmpty()) "已編輯" else "編輯"
                        if (noun.isEmpty()) "${verb}檔案" else "$verb$noun"
                    }
                    L10n.AppLang.JA -> if (noun.isEmpty()) "ファイルを編集" else "${noun}を編集"
                    L10n.AppLang.TR -> if (noun.isEmpty()) "dosyalar düzenlendi" else "$noun düzenlendi"
                    L10n.AppLang.VI -> {
                        val verb = if (parts.isEmpty()) "Đã sửa" else "sửa"
                        if (noun.isEmpty()) "$verb tệp" else "$verb $noun"
                    }
                    L10n.AppLang.KO -> if (noun.isEmpty()) "파일 편집" else "$noun 편집"
                    L10n.AppLang.PT_BR -> {
                        val verb = if (parts.isEmpty()) "Editou" else "editou"
                        if (noun.isEmpty()) "$verb arquivos" else "$verb $noun"
                    }
                    L10n.AppLang.RU -> {
                        val isSingleEdit = noun.isNotEmpty() && editFileCount + editArtifactCount == 1
                        val verb = if (isSingleEdit) {
                            if (parts.isEmpty()) "Изменён" else "изменён"
                        } else {
                            if (parts.isEmpty()) "Изменены" else "изменены"
                        }
                        if (noun.isEmpty()) "$verb файлы" else "$verb $noun"
                    }
                    L10n.AppLang.ES -> {
                        val verb = if (parts.isEmpty()) "Editó" else "editó"
                        if (noun.isEmpty()) "$verb archivos" else "$verb $noun"
                    }
                    L10n.AppLang.DE -> if (noun.isEmpty()) "Dateien bearbeitet" else "$noun bearbeitet"
                    L10n.AppLang.FR -> {
                        val verb = if (parts.isEmpty()) "Modifié" else "modifié"
                        if (noun.isEmpty()) "$verb des fichiers" else "$verb $noun"
                    }
                    L10n.AppLang.ID -> {
                        val verb = if (parts.isEmpty()) "Mengedit" else "mengedit"
                        if (noun.isEmpty()) "$verb file" else "$verb $noun"
                    }
                    L10n.AppLang.TH -> if (noun.isEmpty()) "แก้ไขไฟล์" else "แก้ไข$noun"
                    L10n.AppLang.IT -> {
                        val verb = if (parts.isEmpty()) "Modificato" else "modificato"
                        if (noun.isEmpty()) "$verb file" else "$verb $noun"
                    }
                    L10n.AppLang.PL -> {
                        val verb = if (parts.isEmpty()) "Zmodyfikowano" else "zmodyfikowano"
                        if (noun.isEmpty()) "$verb pliki" else "$verb $noun"
                    }
                    L10n.AppLang.AR -> if (noun.isEmpty()) "عدّل ملفات" else "عدّل $noun"
                    L10n.AppLang.UK -> {
                        val verb = if (parts.isEmpty()) "Змінено" else "змінено"
                        if (noun.isEmpty()) "$verb файли" else "$verb $noun"
                    }
                    L10n.AppLang.HE -> if (noun.isEmpty()) "נערכו קבצים" else if (editFileCount + editArtifactCount == 1) "נערך $noun" else "נערכו $noun"
                    L10n.AppLang.MS -> {
                        val verb = if (parts.isEmpty()) "Menyunting" else "menyunting"
                        if (noun.isEmpty()) "$verb fail" else "$verb $noun"
                    }
                    L10n.AppLang.EN -> {
                        val verb = if (parts.isEmpty()) "Edited" else "edited"
                        if (noun.isEmpty()) "$verb files" else "$verb $noun"
                    }
                }
            )
        }

        if (parts.isNotEmpty()) {
            val sep = when (lang) {
                L10n.AppLang.ZH -> "、"
                L10n.AppLang.ZH_HANT -> "、"
                L10n.AppLang.JA -> "・"
                L10n.AppLang.AR -> "، "
                L10n.AppLang.TR, L10n.AppLang.VI, L10n.AppLang.KO, L10n.AppLang.PT_BR, L10n.AppLang.RU, L10n.AppLang.ES, L10n.AppLang.DE, L10n.AppLang.FR, L10n.AppLang.ID, L10n.AppLang.TH, L10n.AppLang.IT, L10n.AppLang.PL, L10n.AppLang.UK, L10n.AppLang.HE, L10n.AppLang.MS, L10n.AppLang.EN -> ", "
            }
            val joined = parts.joinToString(sep)
            return if (lang == L10n.AppLang.TR) {
                joined.replaceFirstChar { it.uppercase(java.util.Locale.forLanguageTag("tr")) }
            } else {
                joined
            }
        }

        return when (lang) {
            L10n.AppLang.ZH -> "已完成 $effectiveCount 项操作"
            L10n.AppLang.ZH_HANT -> "已完成 $effectiveCount 項操作"
            L10n.AppLang.JA -> "$effectiveCount 件の操作を完了"
            L10n.AppLang.TR -> "$effectiveCount işlem tamamlandı"
            L10n.AppLang.VI -> "Đã hoàn thành $effectiveCount thao tác"
            L10n.AppLang.KO -> "${effectiveCount}개 작업 완료"
            L10n.AppLang.PT_BR -> if (effectiveCount == 1) "1 ação concluída" else "$effectiveCount ações concluídas"
            L10n.AppLang.RU -> "Выполнено действий: $effectiveCount"
            L10n.AppLang.ES -> if (effectiveCount == 1) "1 acción completada" else "$effectiveCount acciones completadas"
            L10n.AppLang.DE -> if (effectiveCount == 1) "1 Aktion abgeschlossen" else "$effectiveCount Aktionen abgeschlossen"
            L10n.AppLang.FR -> L10n.frPlural(effectiveCount, "action terminée", "actions terminées")
            L10n.AppLang.ID -> "$effectiveCount tindakan selesai"
            L10n.AppLang.TH -> "ทำเสร็จแล้ว $effectiveCount รายการ"
            L10n.AppLang.IT -> L10n.itPlural(effectiveCount, "azione completata", "azioni completate")
            L10n.AppLang.PL -> "Ukończono ${L10n.plPlural(effectiveCount, "działanie", "działania", "działań")}"
            L10n.AppLang.AR -> "اكتمل ${L10n.arPlural(effectiveCount, "0 إجراءات", "إجراء واحد", "إجراءان", "$effectiveCount إجراءات", "$effectiveCount إجراءً", "$effectiveCount إجراء")}"
            L10n.AppLang.UK -> "Виконано ${L10n.ukPlural(effectiveCount, "дію", "дії", "дій")}"
            L10n.AppLang.HE -> "הושלמו ${L10n.hePlural(effectiveCount, "פעולה אחת", "2 פעולות", "$effectiveCount פעולות")}"
            L10n.AppLang.MS -> "$effectiveCount tindakan selesai"
            L10n.AppLang.EN -> if (effectiveCount == 1) "Completed 1 action" else "Completed $effectiveCount actions"
        }
    }
}

private sealed class DesktopTimelineItem(val key: String, val order: Int, val subOrder: Int) {
    class Thinking(
        key: String,
        order: Int,
        subOrder: Int,
        val text: String,
        val duration: String?,
        val isRunning: Boolean
    ) : DesktopTimelineItem(key, order, subOrder)

    class Tool(
        key: String,
        order: Int,
        subOrder: Int,
        val detail: ToolDetailItem
    ) : DesktopTimelineItem(key, order, subOrder)

    class FallbackTool(
        key: String,
        order: Int,
        subOrder: Int,
        val name: String
    ) : DesktopTimelineItem(key, order, subOrder)
}

internal const val TIMELINE_INITIAL_VISIBLE_ENTRIES = 80
internal const val TIMELINE_VISIBLE_STEP_INCREMENT = 80

internal fun <T> progressiveTimelineWindow(entries: List<T>, visibleLimit: Int): Pair<List<T>, Int> {
    val safeLimit = maxOf(1, visibleLimit)
    if (entries.size <= safeLimit) {
        return entries to 0
    }
    val hidden = entries.size - safeLimit
    return entries.subList(hidden, entries.size) to hidden
}

@Composable
fun DesktopToolTimelineList(
    thinkingText: String? = null,
    thinkingDuration: String? = null,
    thinkingBlocks: List<ThinkingBlockItem>? = null,
    toolDetails: List<ToolDetailItem>? = null,
    toolCalls: List<ToolCallItem> = emptyList(),
    toolNames: List<String> = emptyList(),
    onFileClick: ((uri: String, title: String) -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val entries = remember(thinkingText, thinkingDuration, thinkingBlocks, toolDetails, toolCalls, toolNames) {
        val list = mutableListOf<DesktopTimelineItem>()
        val blocks = thinkingBlocks.orEmpty().filter { it.text.isNotBlank() }
        if (blocks.isNotEmpty()) {
            blocks.forEachIndexed { i, blk ->
                list.add(
                    DesktopTimelineItem.Thinking(
                        key = "think-${blk.stepIndex}-$i",
                        order = blk.stepIndex,
                        subOrder = i * 2,
                        text = blk.text.trim(),
                        duration = blk.duration,
                        isRunning = blk.status.equals("running", ignoreCase = true)
                    )
                )
            }
        } else if (!thinkingText.isNullOrBlank()) {
            list.add(
                DesktopTimelineItem.Thinking(
                    key = "think-legacy",
                    order = -1,
                    subOrder = 0,
                    text = thinkingText.trim(),
                    duration = thinkingDuration,
                    isRunning = false
                )
            )
        }

        val details = toolDetails.orEmpty()
        if (details.isNotEmpty()) {
            details.forEachIndexed { i, d ->
                val stepIdx = d.stepIndex ?: (10_000 + i)
                list.add(
                    DesktopTimelineItem.Tool(
                        key = "tool-$stepIdx-$i",
                        order = stepIdx,
                        subOrder = i * 2 + 1,
                        detail = d
                    )
                )
            }
        } else {
            val fallbackNames = if (toolCalls.isNotEmpty()) {
                toolCalls.map { it.name.ifBlank { it.type } }
            } else {
                toolNames
            }
            fallbackNames.forEachIndexed { i, rawName ->
                list.add(
                    DesktopTimelineItem.FallbackTool(
                        key = "fb-$i",
                        order = 10_000 + i,
                        subOrder = i * 2 + 1,
                        name = rawName
                    )
                )
            }
        }

        list.sortedWith(compareBy<DesktopTimelineItem> { it.order }.thenBy { it.subOrder })
    }

    val hasTools = !toolDetails.isNullOrEmpty() || toolCalls.isNotEmpty() || toolNames.isNotEmpty()
    val colors = AntigravityTheme.colors
    val aiAssistStatus by AIAssistCache.statusFlow.collectAsState()
    val stepDetailActive = AIAssistCache.isStepDetailTranslateActive(aiAssistStatus)
    val translatedToolTitles = remember { mutableStateMapOf<String, String>() }
    var visibleLimit by remember { mutableIntStateOf(TIMELINE_INITIAL_VISIBLE_ENTRIES) }
    val (visibleEntries, hiddenCount) = remember(entries, visibleLimit) {
        progressiveTimelineWindow(entries, visibleLimit)
    }
    val visibleToolDetails = remember(visibleEntries) {
        visibleEntries.mapNotNull { (it as? DesktopTimelineItem.Tool)?.detail }
    }

    val toolTitlesSignature = remember(visibleToolDetails) {
        visibleToolDetails.mapNotNull { item ->
            val norm = DesktopToolFormatter.normalize(item)
            if (!norm.fileName.isNullOrBlank() || norm.title.isBlank()) null else norm.title.trim()
        }.joinToString("\u001F")
    }

    LaunchedEffect(stepDetailActive, toolTitlesSignature) {
        if (!stepDetailActive || visibleToolDetails.isEmpty()) return@LaunchedEffect
        val unique = LinkedHashSet<String>()
        for (item in visibleToolDetails) {
            val norm = DesktopToolFormatter.normalize(item)
            if (!norm.fileName.isNullOrBlank()) continue
            val clean = norm.title.trim()
            if (clean.isEmpty() || !AIAssistCache.needsStepDetailTranslation(clean)) continue
            if (translatedToolTitles[clean] != null || AIAssistCache.cachedStepDetailTranslation("tool_title", clean) != null) {
                continue
            }
            unique.add(clean)
        }
        if (unique.isEmpty()) return@LaunchedEffect
        delay(280L)
        val ordered = unique.toList()
        val batch = ordered.mapIndexed { idx, title ->
            AIAssistTranslateItem(id = "tt_$idx", kind = "tool_title", text = title)
        }
        val res = AIAssistCache.translateStepDetailsOnDemand(batch, force = false)
        ordered.forEachIndexed { idx, orig ->
            res["tt_$idx"]?.let { translatedToolTitles[orig] = it }
        }
    }

    Column(
        modifier = modifier
            .fillMaxWidth()
            .padding(start = 12.dp),
        verticalArrangement = Arrangement.spacedBy(2.dp)
    ) {
        if (hiddenCount > 0) {
            val showEarlierLabel = stepDetailT20(
                zh = "显示更早 $hiddenCount 项",
                zhHant = "顯示更早 $hiddenCount 項",
                en = if (hiddenCount == 1) "Show 1 earlier step" else "Show $hiddenCount earlier steps",
                ja = "前の $hiddenCount 件を表示",
                tr = "Önceki $hiddenCount adımı göster",
                vi = "Hiển thị $hiddenCount bước trước",
                ko = "이전 ${hiddenCount}개 표시",
                ptBR = "Mostrar $hiddenCount etapas anteriores",
                ru = "Показать ещё $hiddenCount",
                es = "Mostrar $hiddenCount pasos anteriores",
                de = "$hiddenCount frühere Schritte anzeigen",
                fr = "Afficher $hiddenCount étapes précédentes",
                id = "Tampilkan $hiddenCount langkah sebelumnya",
                th = "แสดงก่อนหน้าอีก $hiddenCount รายการ",
                it = "Mostra $hiddenCount passaggi precedenti",
                pl = "Pokaż wcześniejsze ($hiddenCount)",
                ar = "عرض $hiddenCount خطوات سابقة",
                uk = "Показати ще $hiddenCount",
                he = "הצג $hiddenCount שלבים קודמים",
                ms = "Tunjuk $hiddenCount langkah terdahulu"
            )
            Row(
                modifier = Modifier
                    .padding(vertical = 4.dp)
                    .clip(CircleShape)
                    .background(colors.textSecondary.copy(alpha = 0.10f))
                    .clickable { visibleLimit += TIMELINE_VISIBLE_STEP_INCREMENT }
                    .padding(horizontal = 10.dp, vertical = 5.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.KeyboardArrowUp,
                    contentDescription = null,
                    tint = colors.textSecondary,
                    modifier = Modifier.size(14.dp)
                )
                Text(
                    text = showEarlierLabel,
                    color = colors.textSecondary,
                    fontSize = 11.5.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
        visibleEntries.forEach { entry ->
            when (entry) {
                is DesktopTimelineItem.Thinking -> DesktopThinkingStepRow(
                    text = entry.text,
                    duration = entry.duration,
                    isRunning = entry.isRunning,
                    initiallyExpanded = !hasTools
                )
                is DesktopTimelineItem.Tool -> {
                    val translatedTitle = if (stepDetailActive) {
                        val norm = DesktopToolFormatter.normalize(entry.detail)
                        if (norm.fileName.isNullOrBlank() && norm.title.isNotBlank()) {
                            val key = norm.title.trim()
                            translatedToolTitles[key] ?: AIAssistCache.cachedStepDetailTranslation("tool_title", key)
                        } else null
                    } else null
                    DesktopToolStepRow(
                        detail = entry.detail,
                        translatedHeaderTitle = translatedTitle,
                        onFileClick = onFileClick
                    )
                }
                is DesktopTimelineItem.FallbackTool -> {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 4.dp, vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = ToolLocalization.localizedName(entry.name.ifBlank { "tool_call" }),
                            color = colors.textSecondary,
                            fontSize = 12.5.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
            }
        }
    }
}

private fun stepDetailT20(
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

@Composable
private fun StepDetailTranslatePill(
    isTranslating: Boolean,
    hasTranslation: Boolean,
    showOriginal: Boolean,
    onClick: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val showingTranslated = hasTranslation && !showOriginal
    val tint = if (showingTranslated) colors.accentIndigo else colors.textSecondary
    val bg = if (showingTranslated) colors.accentIndigo.copy(alpha = 0.12f) else colors.textSecondary.copy(alpha = 0.10f)

    Row(
        modifier = Modifier
            .clip(CircleShape)
            .background(bg)
            .clickable(enabled = !isTranslating, onClick = onClick)
            .padding(horizontal = 7.dp, vertical = 2.5.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(3.5.dp)
    ) {
        if (isTranslating) {
            CircularProgressIndicator(
                modifier = Modifier.size(10.dp),
                strokeWidth = 1.4.dp,
                color = tint
            )
            Text(
                text = stepDetailT20("翻译中", "翻譯中", "Translating", "翻訳中", "Çevriliyor", "Đang dịch", "번역 중", "Traduzindo", "Перевод…", "Traduciendo", "Übersetzt…", "Traduction…", "Menerjemahkan…", "กำลังแปล…", "Traduzione…", "Tłumaczenie…", "جارٍ الترجمة…", "Переклад…", "מתרגם…", "Menterjemah…"),
                color = tint,
                fontSize = 10.5.sp,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
                softWrap = false
            )
        } else {
            Icon(
                imageVector = Icons.Default.Translate,
                contentDescription = null,
                tint = tint,
                modifier = Modifier.size(10.5.dp)
            )
            Text(
                text = when {
                    hasTranslation && showOriginal -> stepDetailT20("看译文", "看譯文", "Translated", "翻訳を見る", "Çeviri", "Bản dịch", "번역 보기", "Traduzido", "Перевод", "Traducido", "Übersetzt", "Traduit", "Terjemahan", "ดูคำแปล", "Tradotto", "Przekład", "الترجمة", "Переклад", "תרגום", "Terjemahan")
                    hasTranslation -> stepDetailT20("原文", "原文", "Original", "原文", "Orijinal", "Bản gốc", "원문", "Original", "Оригинал", "Original", "Original", "Original", "Asli", "ต้นฉบับ", "Originale", "Oryginał", "الأصل", "Оригінал", "מקור", "Asal")
                    else -> stepDetailT20("翻译", "翻譯", "Translate", "翻訳", "Çevir", "Dịch", "번역", "Traduzir", "Перевести", "Traducir", "Übersetzen", "Traduire", "Terjemahkan", "แปล", "Traduci", "Tłumacz", "ترجمة", "Перекласти", "תרגום", "Terjemah")
                },
                color = tint,
                fontSize = 10.5.sp,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
                softWrap = false
            )
        }
    }
}

@Composable
private fun DesktopThinkingStepRow(
    text: String,
    duration: String?,
    isRunning: Boolean,
    initiallyExpanded: Boolean
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val currentLang = L10n.currentLang
    val scope = rememberCoroutineScope()
    val aiAssistStatus by AIAssistCache.statusFlow.collectAsState()
    val stepDetailActive = AIAssistCache.isStepDetailTranslateActive(aiAssistStatus)

    var isExpanded by remember { mutableStateOf(initiallyExpanded) }
    var showOriginal by remember { mutableStateOf(false) }
    var activeTranslateOps by remember { mutableIntStateOf(0) }
    val translatedByParagraph = remember { mutableStateMapOf<String, String>() }
    val inFlightSealed = remember { mutableSetOf<String>() }

    val paragraphs = remember(text) {
        text.split("\n\n").map { it.trim() }.filter { it.isNotEmpty() }
    }
    val sealedParagraphs = remember(paragraphs, isRunning) {
        if (isRunning && paragraphs.size > 1) paragraphs.dropLast(1) else emptyList()
    }
    val sealedSignature = remember(sealedParagraphs) {
        sealedParagraphs.joinToString("\u001F")
    }

    // Split Task 1: translate sealed streaming paragraphs independently so tail deltas never cancel them.
    LaunchedEffect(isExpanded, stepDetailActive, sealedSignature) {
        if (!isExpanded || !stepDetailActive || !isRunning || sealedParagraphs.isEmpty()) return@LaunchedEffect
        val uncached = sealedParagraphs.filter { p ->
            AIAssistCache.needsStepDetailTranslation(p) &&
                translatedByParagraph[p] == null &&
                !inFlightSealed.contains(p) &&
                AIAssistCache.cachedStepDetailTranslation("thought", p) == null
        }
        if (uncached.isEmpty()) return@LaunchedEffect
        uncached.forEach { inFlightSealed.add(it) }
        activeTranslateOps++
        try {
            val batch = uncached.mapIndexed { idx, p -> AIAssistTranslateItem("sp_$idx", "thought", p) }
            val res = AIAssistCache.translateStepDetailsOnDemand(batch, force = false)
            uncached.forEachIndexed { idx, p ->
                res["sp_$idx"]?.let { translatedByParagraph[p] = it }
            }
        } finally {
            uncached.forEach { inFlightSealed.remove(it) }
            activeTranslateOps = (activeTranslateOps - 1).coerceAtLeast(0)
        }
    }

    // Split Task 2: debounce tail while streaming (2.8s), or translate immediately once finished/static.
    LaunchedEffect(isExpanded, stepDetailActive, isRunning, text) {
        if (!isExpanded || !stepDetailActive || paragraphs.isEmpty()) return@LaunchedEffect
        if (isRunning) {
            delay(2800L)
        }
        val uncached = paragraphs.filter { p ->
            AIAssistCache.needsStepDetailTranslation(p) &&
                translatedByParagraph[p] == null &&
                !inFlightSealed.contains(p) &&
                AIAssistCache.cachedStepDetailTranslation("thought", p) == null
        }
        if (uncached.isEmpty()) return@LaunchedEffect
        activeTranslateOps++
        try {
            val batch = uncached.mapIndexed { idx, p -> AIAssistTranslateItem("p_$idx", "thought", p) }
            val res = AIAssistCache.translateStepDetailsOnDemand(batch, force = false)
            uncached.forEachIndexed { idx, p ->
                res["p_$idx"]?.let { translatedByParagraph[p] = it }
            }
        } finally {
            activeTranslateOps = (activeTranslateOps - 1).coerceAtLeast(0)
        }
    }

    // Zero UI chrome when stepDetailTranslateEnabled is OFF
    val canOfferTranslation = stepDetailActive && AIAssistCache.needsStepDetailTranslation(text)
    val hasAnyTranslation = stepDetailActive && paragraphs.any { p ->
        translatedByParagraph[p] != null || AIAssistCache.cachedStepDetailTranslation("thought", p) != null
    }
    val displayedText = if (!stepDetailActive || showOriginal || paragraphs.isEmpty()) {
        text
    } else {
        var anyTr = false
        val mapped = paragraphs.map { p ->
            val tr = translatedByParagraph[p] ?: AIAssistCache.cachedStepDetailTranslation("thought", p)
            if (tr != null) {
                anyTr = true
                tr
            } else {
                p
            }
        }
        if (anyTr) mapped.joinToString("\n\n") else text
    }

    val thinkIsRtl = androidx.compose.ui.platform.LocalLayoutDirection.current == androidx.compose.ui.unit.LayoutDirection.Rtl
    val chevronAngle by animateFloatAsState(
        targetValue = if (isExpanded) (if (thinkIsRtl) -90f else 90f) else 0f,
        animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMedium),
        label = "desktopThinkChevron"
    )

    val textAlphaState: State<Float>? = if (isRunning) {
        val transition = rememberInfiniteTransition(label = "thinkBreath")
        transition.animateFloat(
            initialValue = 0.55f,
            targetValue = 1.0f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 1200, easing = FastOutSlowInEasing),
                repeatMode = RepeatMode.Reverse
            ),
            label = "thinkBreathAlpha"
        )
    } else {
        null
    }

    val title = remember(duration, isRunning, currentLang) {
        DesktopToolFormatter.thinkingTitle(duration, isRunning, currentLang)
    }
    val stickyTracker = LocalChatStickyCollapseTracker.current
    val stickyKey = remember { "think_${java.util.UUID.randomUUID()}" }
    val density = LocalDensity.current
    DisposableEffect(stickyTracker, stickyKey, isExpanded) {
        if (!isExpanded) stickyTracker?.remove(stickyKey)
        onDispose { stickyTracker?.remove(stickyKey) }
    }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .then(
                if (isExpanded && stickyTracker != null) {
                    Modifier.onGloballyPositioned { coords ->
                        val minY = coords.positionInWindow().y - stickyTracker.viewportTopY
                        val height = coords.size.height.toFloat()
                        stickyTracker.update(
                            id = stickyKey,
                            title = title,
                            depth = 1,
                            minY = minY,
                            height = height,
                            densityPx = density.density,
                            onCollapse = { isExpanded = false }
                        )
                    }
                } else Modifier
            )
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Row(
                modifier = Modifier
                    .weight(1f)
                    .clip(RoundedCornerShape(6.dp))
                    .clickable {
                        haptic.light()
                        isExpanded = !isExpanded
                    }
                    .padding(horizontal = 4.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(5.dp)
            ) {
                Text(
                    text = title,
                    color = colors.textSecondary,
                    fontSize = 12.5.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = if (textAlphaState != null) {
                        Modifier.graphicsLayer { alpha = textAlphaState.value }
                    } else {
                        Modifier
                    }
                )
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                    contentDescription = if (isExpanded) "Collapse" else "Expand",
                    tint = colors.textSecondary.copy(alpha = 0.65f),
                    modifier = Modifier
                        .size(13.dp)
                        .rotate(chevronAngle)
                )
            }

            if (isExpanded && canOfferTranslation) {
                StepDetailTranslatePill(
                    isTranslating = activeTranslateOps > 0,
                    hasTranslation = hasAnyTranslation,
                    showOriginal = showOriginal,
                    onClick = {
                        haptic.light()
                        if (hasAnyTranslation) {
                            showOriginal = !showOriginal
                        } else if (activeTranslateOps == 0) {
                            scope.launch {
                                val uncached = paragraphs.filter { p ->
                                    AIAssistCache.needsStepDetailTranslation(p) &&
                                        translatedByParagraph[p] == null &&
                                        AIAssistCache.cachedStepDetailTranslation("thought", p) == null
                                }
                                if (uncached.isEmpty()) return@launch
                                activeTranslateOps++
                                try {
                                    val batch = uncached.mapIndexed { idx, p -> AIAssistTranslateItem("m_$idx", "thought", p) }
                                    val res = AIAssistCache.translateStepDetailsOnDemand(batch, force = true)
                                    if (res.isNotEmpty()) showOriginal = false
                                    uncached.forEachIndexed { idx, p ->
                                        res["m_$idx"]?.let { translatedByParagraph[p] = it }
                                    }
                                } finally {
                                    activeTranslateOps = (activeTranslateOps - 1).coerceAtLeast(0)
                                }
                            }
                        }
                    }
                )
            }
        }

        AnimatedVisibility(
            visible = isExpanded,
            enter = expandVertically(
                animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMediumLow)
            ) + fadeIn(),
            exit = shrinkVertically(
                animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMediumLow)
            ) + fadeOut()
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(IntrinsicSize.Min)
                    .padding(start = 6.dp, end = 4.dp, top = 2.dp, bottom = 6.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Box(
                    modifier = Modifier
                        .width(1.5.dp)
                        .fillMaxHeight()
                        .background(
                            if (hasAnyTranslation && !showOriginal) colors.accentIndigo.copy(alpha = 0.45f)
                            else colors.textSecondary.copy(alpha = 0.24f)
                        )
                )
                val baseBodyScale = LocalMarkdownBodyScale.current
                val baseCodeScale = LocalMarkdownCodeScale.current
                CompositionLocalProvider(
                    LocalMarkdownBodyScale provides (baseBodyScale * 0.82f).coerceAtLeast(0.75f),
                    LocalMarkdownCodeScale provides (baseCodeScale * 0.86f).coerceAtLeast(0.75f)
                ) {
                    MarkdownContentView(
                        content = displayedText,
                        selectable = true,
                        blockSpacing = 6.dp,
                        modifier = Modifier.weight(1f)
                    )
                }
            }
        }
    }
}

@Composable
private fun DesktopToolStepRow(
    detail: ToolDetailItem,
    translatedHeaderTitle: String? = null,
    onFileClick: ((uri: String, title: String) -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val currentLang = L10n.currentLang
    val scope = rememberCoroutineScope()
    val aiAssistStatus by AIAssistCache.statusFlow.collectAsState()
    val stepDetailActive = AIAssistCache.isStepDetailTranslateActive(aiAssistStatus)
    val norm = remember(detail) { DesktopToolFormatter.normalize(detail) }

    val isRunning = detail.status.equals("running", ignoreCase = true)
    val isError = detail.status.lowercase().let { it.contains("err") || it.contains("fail") } ||
        (detail.exitCode != null && detail.exitCode != 0)
    val hasTerminalCard = !norm.command.isNullOrBlank() ||
        !detail.output.isNullOrBlank() ||
        (detail.numLinesAbove ?: 0) > 0
    val trimmedMd = detail.markdown?.trim().orEmpty()
    val hasMarkdown = trimmedMd.isNotEmpty()
    val hasErrorBody = !detail.errorText.isNullOrBlank()
    val isExpandable = hasTerminalCard || hasMarkdown || hasErrorBody

    var isExpanded by remember(detail.stepIndex, detail.name) { mutableStateOf(false) }
    var showOriginalBody by remember(detail.stepIndex, detail.name) { mutableStateOf(false) }
    var isTranslatingBody by remember(detail.stepIndex, detail.name) { mutableStateOf(false) }
    val translatedBodyByParagraph = remember(detail.stepIndex, detail.name) { mutableStateMapOf<String, String>() }
    val mdParagraphs = remember(trimmedMd) {
        if (trimmedMd.isEmpty()) emptyList() else trimmedMd.split("\n\n").map { it.trim() }.filter { it.isNotEmpty() }
    }

    LaunchedEffect(isExpanded, stepDetailActive, isRunning, trimmedMd) {
        if (!isExpanded || !stepDetailActive || mdParagraphs.isEmpty()) return@LaunchedEffect
        val uncached = mdParagraphs.filter { p ->
            AIAssistCache.needsStepDetailTranslation(p) &&
                translatedBodyByParagraph[p] == null &&
                AIAssistCache.cachedStepDetailTranslation("tool_body", p) == null
        }
        if (uncached.isEmpty()) return@LaunchedEffect
        if (isRunning) {
            delay(1500L)
        }
        isTranslatingBody = true
        try {
            val batch = uncached.mapIndexed { idx, p -> AIAssistTranslateItem("md_$idx", "tool_body", p) }
            val res = AIAssistCache.translateStepDetailsOnDemand(batch, force = false)
            uncached.forEachIndexed { idx, p ->
                res["md_$idx"]?.let { translatedBodyByParagraph[p] = it }
            }
        } finally {
            isTranslatingBody = false
        }
    }
    val stepIsRtl = androidx.compose.ui.platform.LocalLayoutDirection.current == androidx.compose.ui.unit.LayoutDirection.Rtl
    val chevronAngle by animateFloatAsState(
        targetValue = if (isExpanded) (if (stepIsRtl) -90f else 90f) else 0f,
        animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMedium),
        label = "desktopStepChevron"
    )

    val textAlphaState: State<Float>? = if (isRunning) {
        val transition = rememberInfiniteTransition(label = "stepBreath")
        transition.animateFloat(
            initialValue = 0.55f,
            targetValue = 1.0f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 1200, easing = FastOutSlowInEasing),
                repeatMode = RepeatMode.Reverse
            ),
            label = "stepBreathAlpha"
        )
    } else {
        null
    }

    val prefixLabel = remember(norm.prefix, currentLang) {
        DesktopToolFormatter.localizedPrefix(norm.prefix, currentLang)
    }

    val canOpenFile = !isExpandable && !norm.fileUri.isNullOrBlank() && onFileClick != null
    val stickyTracker = LocalChatStickyCollapseTracker.current
    val stickyKey = remember(detail.stepIndex, detail.name) { "tool_${detail.stepIndex ?: 0}_${detail.name}_${System.identityHashCode(detail)}" }
    val stickyTitle = remember(prefixLabel, norm, translatedHeaderTitle, detail.name) {
        val main = when {
            !norm.fileName.isNullOrBlank() -> norm.fileName + DesktopToolFormatter.lineRangeSuffix(norm.startLine, norm.endLine)
            norm.title.isNotBlank() -> translatedHeaderTitle ?: norm.title
            !norm.command.isNullOrBlank() -> norm.command
            else -> detail.name
        }
        if (prefixLabel.isNotEmpty()) "$prefixLabel $main" else main
    }
    val density = LocalDensity.current
    DisposableEffect(stickyTracker, stickyKey, isExpanded, isExpandable) {
        if (!isExpanded || !isExpandable) stickyTracker?.remove(stickyKey)
        onDispose { stickyTracker?.remove(stickyKey) }
    }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .then(
                if (isExpanded && isExpandable && stickyTracker != null) {
                    Modifier.onGloballyPositioned { coords ->
                        val minY = coords.positionInWindow().y - stickyTracker.viewportTopY
                        val height = coords.size.height.toFloat()
                        stickyTracker.update(
                            id = stickyKey,
                            title = stickyTitle,
                            depth = 1,
                            minY = minY,
                            height = height,
                            densityPx = density.density,
                            onCollapse = { isExpanded = false }
                        )
                    }
                } else Modifier
            )
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(6.dp))
                .then(
                    when {
                        isExpandable -> Modifier.clickable {
                            haptic.light()
                            isExpanded = !isExpanded
                        }
                        canOpenFile -> Modifier.clickable {
                            haptic.light()
                            onFileClick?.invoke(norm.fileUri!!, norm.fileName ?: norm.fileUri)
                        }
                        else -> Modifier
                    }
                )
                .padding(horizontal = 4.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp)
        ) {
            val breathModifier = if (textAlphaState != null) {
                Modifier.graphicsLayer { alpha = textAlphaState.value }
            } else {
                Modifier
            }
            if (prefixLabel.isNotEmpty()) {
                Text(
                    text = prefixLabel,
                    color = colors.textSecondary,
                    fontSize = 12.5.sp,
                    maxLines = 1,
                    modifier = breathModifier
                )
            }

            if (!norm.fileName.isNullOrBlank()) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(3.5.dp),
                    modifier = Modifier.weight(1f, fill = false).then(breathModifier)
                ) {
                    Icon(
                        imageVector = if (norm.kind == "list") Icons.Default.Folder else Icons.Default.Description,
                        contentDescription = null,
                        tint = colors.textSecondary.copy(alpha = 0.85f),
                        modifier = Modifier.size(13.dp)
                    )
                    Text(
                        text = norm.fileName + DesktopToolFormatter.lineRangeSuffix(norm.startLine, norm.endLine),
                        color = colors.textSecondary,
                        fontSize = 12.5.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }

                if (detail.hasDiffStats == true || (detail.additions ?: 0) > 0 || (detail.deletions ?: 0) > 0) {
                    CompositionLocalProvider(
                        androidx.compose.ui.platform.LocalLayoutDirection provides androidx.compose.ui.unit.LayoutDirection.Ltr
                    ) {
                        Row(horizontalArrangement = Arrangement.spacedBy(3.dp)) {
                            Text(
                                text = "+${detail.additions ?: 0}",
                                color = Color(0xFF22C55E),
                                fontSize = 11.5.sp,
                                fontWeight = FontWeight.Medium,
                                fontFamily = FontFamily.Monospace
                            )
                            Text(
                                text = "-${detail.deletions ?: 0}",
                                color = Color(0xFFEF4444),
                                fontSize = 11.5.sp,
                                fontWeight = FontWeight.Medium,
                                fontFamily = FontFamily.Monospace
                            )
                        }
                    }
                }
            } else if (norm.title.isNotEmpty()) {
                Text(
                    text = translatedHeaderTitle ?: norm.title,
                    color = colors.textSecondary,
                    fontSize = 12.5.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false).then(breathModifier)
                )
            } else if (!norm.command.isNullOrBlank()) {
                Text(
                    text = norm.command,
                    color = colors.textSecondary,
                    fontSize = 11.5.sp,
                    fontFamily = FontFamily.Monospace,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false).then(breathModifier)
                )
            } else if (prefixLabel.isEmpty()) {
                Text(
                    text = ToolLocalization.localizedName(detail.name.ifBlank { "tool_call" }),
                    color = colors.textSecondary,
                    fontSize = 12.5.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false).then(breathModifier)
                )
            }

            if ((detail.numResults ?: 0) > 0 && norm.kind == "search") {
                Box(
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(colors.textSecondary.copy(alpha = 0.12f))
                        .padding(horizontal = 6.dp, vertical = 1.5.dp)
                ) {
                    Text(
                        text = DesktopToolFormatter.resultsBadge(detail.numResults ?: 0, currentLang),
                        color = colors.textSecondary,
                        fontSize = 10.5.sp
                    )
                }
            }

            if (isError) {
                Box(
                    modifier = Modifier
                        .size(6.dp)
                        .clip(CircleShape)
                        .background(colors.accentRed)
                )
            }

            if (isExpandable) {
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                    contentDescription = if (isExpanded) "Collapse" else "Expand",
                    tint = colors.textSecondary.copy(alpha = 0.65f),
                    modifier = Modifier
                        .size(13.dp)
                        .rotate(chevronAngle)
                )
            }
        }

        if (isExpandable) {
            AnimatedVisibility(
                visible = isExpanded,
                enter = expandVertically(
                    animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMediumLow)
                ) + fadeIn(),
                exit = shrinkVertically(
                    animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMediumLow)
                ) + fadeOut()
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = 4.dp, bottom = 4.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    if (hasTerminalCard) {
                        DesktopTerminalCard(
                            command = norm.command.orEmpty(),
                            cwd = detail.cwd,
                            output = detail.output,
                            numLinesAbove = detail.numLinesAbove ?: 0,
                            exitCode = detail.exitCode
                        )
                    }
                    if (trimmedMd.isNotEmpty()) {
                        val hasBodyTr = stepDetailActive && mdParagraphs.any { p ->
                            translatedBodyByParagraph[p] != null || AIAssistCache.cachedStepDetailTranslation("tool_body", p) != null
                        }
                        val resolvedMd = if (!stepDetailActive || showOriginalBody || mdParagraphs.isEmpty()) {
                            trimmedMd
                        } else {
                            var anyTr = false
                            val mapped = mdParagraphs.map { p ->
                                val tr = translatedBodyByParagraph[p] ?: AIAssistCache.cachedStepDetailTranslation("tool_body", p)
                                if (tr != null) {
                                    anyTr = true
                                    tr
                                } else {
                                    p
                                }
                            }
                            if (anyTr) mapped.joinToString("\n\n") else trimmedMd
                        }

                        Column(
                            modifier = Modifier.fillMaxWidth(),
                            verticalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            if (stepDetailActive && AIAssistCache.needsStepDetailTranslation(trimmedMd)) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.End
                                ) {
                                    StepDetailTranslatePill(
                                        isTranslating = isTranslatingBody,
                                        hasTranslation = hasBodyTr,
                                        showOriginal = showOriginalBody,
                                        onClick = {
                                            haptic.light()
                                            if (hasBodyTr) {
                                                showOriginalBody = !showOriginalBody
                                            } else if (!isTranslatingBody) {
                                                scope.launch {
                                                    val uncached = mdParagraphs.filter { p ->
                                                        AIAssistCache.needsStepDetailTranslation(p) &&
                                                            translatedBodyByParagraph[p] == null &&
                                                            AIAssistCache.cachedStepDetailTranslation("tool_body", p) == null
                                                    }
                                                    if (uncached.isEmpty()) return@launch
                                                    isTranslatingBody = true
                                                    try {
                                                        val batch = uncached.mapIndexed { idx, p ->
                                                            AIAssistTranslateItem("mdm_$idx", "tool_body", p)
                                                        }
                                                        val res = AIAssistCache.translateStepDetailsOnDemand(batch, force = true)
                                                        if (res.isNotEmpty()) showOriginalBody = false
                                                        uncached.forEachIndexed { idx, p ->
                                                            res["mdm_$idx"]?.let { translatedBodyByParagraph[p] = it }
                                                        }
                                                    } finally {
                                                        isTranslatingBody = false
                                                    }
                                                }
                                            }
                                        }
                                    )
                                }
                            }
                            val baseBodyScale = LocalMarkdownBodyScale.current
                            val baseCodeScale = LocalMarkdownCodeScale.current
                            CompositionLocalProvider(
                                LocalMarkdownBodyScale provides (baseBodyScale * 0.84f).coerceAtLeast(0.75f),
                                LocalMarkdownCodeScale provides (baseCodeScale * 0.86f).coerceAtLeast(0.75f)
                            ) {
                                MarkdownContentView(
                                    content = resolvedMd,
                                    onPlanClick = onFileClick,
                                    selectable = true,
                                    blockSpacing = 6.dp,
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(start = 8.dp, top = 2.dp, bottom = 2.dp)
                                )
                            }
                        }
                    }
                    detail.errorText?.trim()?.takeIf { it.isNotEmpty() }?.let { err ->
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .background(colors.accentRed.copy(alpha = 0.08f))
                                .padding(horizontal = 10.dp, vertical = 7.dp),
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                            verticalAlignment = Alignment.Top
                        ) {
                            Icon(
                                imageVector = Icons.Default.ErrorOutline,
                                contentDescription = "错误".loc,
                                tint = colors.accentRed,
                                modifier = Modifier
                                    .padding(top = 1.dp)
                                    .size(13.dp)
                            )
                            SelectionContainer(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = err,
                                    color = colors.accentRed,
                                    fontSize = 11.5.sp,
                                    lineHeight = 16.sp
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
private fun DesktopTerminalCard(
    command: String,
    cwd: String?,
    output: String?,
    numLinesAbove: Int,
    exitCode: Int?
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val clipboard = LocalClipboardManager.current
    val currentLang = L10n.currentLang
    var copied by remember { mutableStateOf(false) }

    LaunchedEffect(copied) {
        if (copied) {
            delay(1500L)
            copied = false
        }
    }

    val hasOutput = !output.isNullOrEmpty() || numLinesAbove > 0
    val isNonZeroExit = exitCode != null && exitCode != 0

    CompositionLocalProvider(androidx.compose.ui.platform.LocalLayoutDirection provides androidx.compose.ui.unit.LayoutDirection.Ltr) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(colors.surface.copy(alpha = if (colors.isDark) 0.85f else 0.94f))
            .border(0.8.dp, colors.border, RoundedCornerShape(10.dp))
    ) {
        if (command.isNotEmpty()) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 10.dp, vertical = 7.dp),
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Text(
                    text = if (!cwd.isNullOrBlank()) "$cwd $" else "$",
                    color = colors.textSecondary,
                    fontSize = 11.sp,
                    fontFamily = FontFamily.Monospace
                )
                SelectionContainer(modifier = Modifier.weight(1f)) {
                    Text(
                        text = command,
                        color = colors.textPrimary.copy(alpha = 0.9f),
                        fontSize = 11.5.sp,
                        lineHeight = 16.sp,
                        fontFamily = FontFamily.Monospace
                    )
                }
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Icon(
                        imageVector = if (copied) Icons.Default.Check else Icons.Default.ContentCopy,
                        contentDescription = "复制命令".loc,
                        tint = if (copied) colors.accentGreen else colors.textSecondary,
                        modifier = Modifier
                            .size(15.dp)
                            .clickable {
                                clipboard.setText(AnnotatedString(command))
                                haptic.light()
                                copied = true
                            }
                    )
                    if (isNonZeroExit) {
                        Icon(
                            imageVector = Icons.Default.ErrorOutline,
                            contentDescription = "Exit error",
                            tint = colors.accentRed,
                            modifier = Modifier.size(14.dp)
                        )
                    }
                }
            }
        }

        if (hasOutput) {
            if (command.isNotEmpty()) {
                HorizontalDivider(thickness = 0.6.dp, color = colors.border.copy(alpha = 0.6f))
            }
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(max = 200.dp)
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 10.dp, vertical = 7.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                if (numLinesAbove > 0) {
                    Text(
                        text = DesktopToolFormatter.hiddenLinesText(numLinesAbove, currentLang),
                        color = colors.textSecondary,
                        fontSize = 10.5.sp,
                        fontFamily = FontFamily.Monospace
                    )
                }
                if (!output.isNullOrEmpty()) {
                    SelectionContainer {
                        Text(
                            text = output,
                            color = colors.textPrimary.copy(alpha = 0.85f),
                            fontSize = 11.sp,
                            lineHeight = 15.sp,
                            fontFamily = FontFamily.Monospace
                        )
                    }
                }
            }
        }
    }
    }
}

@Composable
fun ToolStepCollapseCard(
    toolCalls: List<ToolCallItem>,
    thinkingText: String? = null,
    thinkingDuration: String? = null,
    thinkingBlocks: List<ThinkingBlockItem>? = null,
    toolDetails: List<ToolDetailItem>? = null,
    toolNames: List<String> = emptyList(),
    toolCount: Int = 0,
    onFileClick: ((uri: String, title: String) -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val hasAny = toolCalls.isNotEmpty() ||
        !toolDetails.isNullOrEmpty() ||
        toolNames.isNotEmpty() ||
        toolCount > 0 ||
        !thinkingText.isNullOrBlank() ||
        !thinkingBlocks.isNullOrEmpty()
    if (!hasAny) return

    var isExpanded by remember { mutableStateOf(false) }
    val colors = AntigravityTheme.colors
    val currentLang = L10n.currentLang
    val haptic = rememberHaptic()

    val summaryText = remember(
        toolCount, toolNames, toolCalls, toolDetails, thinkingText, thinkingDuration, thinkingBlocks, currentLang
    ) {
        DesktopToolFormatter.completedSummary(
            toolCount = toolCount,
            toolNames = toolNames,
            toolCalls = toolCalls,
            toolDetails = toolDetails,
            thinkingText = thinkingText,
            thinkingDuration = thinkingDuration,
            thinkingBlocks = thinkingBlocks,
            lang = currentLang
        )
    }

    val batchIsRtl = androidx.compose.ui.platform.LocalLayoutDirection.current == androidx.compose.ui.unit.LayoutDirection.Rtl
    val chevronAngle by animateFloatAsState(
        targetValue = if (isExpanded) (if (batchIsRtl) -90f else 90f) else 0f,
        animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMedium),
        label = "completedToolChevron"
    )

    val stickyTracker = LocalChatStickyCollapseTracker.current
    val stickyKey = remember { "batch_${java.util.UUID.randomUUID()}" }
    val density = LocalDensity.current
    DisposableEffect(stickyTracker, stickyKey, isExpanded) {
        if (!isExpanded) stickyTracker?.remove(stickyKey)
        onDispose { stickyTracker?.remove(stickyKey) }
    }

    Column(
        modifier = modifier
            .fillMaxWidth()
            .then(
                if (isExpanded && stickyTracker != null) {
                    Modifier.onGloballyPositioned { coords ->
                        val minY = coords.positionInWindow().y - stickyTracker.viewportTopY
                        val height = coords.size.height.toFloat()
                        stickyTracker.update(
                            id = stickyKey,
                            title = summaryText,
                            depth = 0,
                            minY = minY,
                            height = height,
                            densityPx = density.density,
                            onCollapse = { isExpanded = false }
                        )
                    }
                } else Modifier
            ),
        verticalArrangement = Arrangement.spacedBy(4.dp)
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(8.dp))
                .clickable {
                    haptic.light()
                    isExpanded = !isExpanded
                }
                .padding(horizontal = 4.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Text(
                text = summaryText,
                color = colors.textSecondary,
                fontSize = 13.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f, fill = false)
            )
            Icon(
                imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                contentDescription = if (isExpanded) "Collapse" else "Expand",
                tint = colors.textSecondary.copy(alpha = 0.65f),
                modifier = Modifier
                    .size(14.dp)
                    .rotate(chevronAngle)
            )
        }

        AnimatedVisibility(
            visible = isExpanded,
            enter = expandVertically(
                animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMediumLow)
            ) + fadeIn(),
            exit = shrinkVertically(
                animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMediumLow)
            ) + fadeOut()
        ) {
            DesktopToolTimelineList(
                thinkingText = thinkingText,
                thinkingDuration = thinkingDuration,
                thinkingBlocks = thinkingBlocks,
                toolDetails = toolDetails,
                toolCalls = toolCalls,
                toolNames = toolNames,
                onFileClick = onFileClick
            )
        }
    }
}

data class ChatStickyCollapseEntry(
    val id: String,
    val title: String,
    val depth: Int,
    val minY: Float,
    val onCollapse: () -> Unit
)

class ChatStickyCollapseState {
    var viewportTopY: Float by mutableFloatStateOf(0f)
    private val entries = LinkedHashMap<String, ChatStickyCollapseEntry>()
    var activeEntry: ChatStickyCollapseEntry? by mutableStateOf(null)
        private set

    fun update(
        id: String,
        title: String,
        depth: Int,
        minY: Float,
        height: Float,
        densityPx: Float,
        onCollapse: () -> Unit
    ) {
        val minHeightPx = 72f * densityPx
        val topThresholdPx = -8f * densityPx
        val bottomKeepPx = 56f * densityPx
        val shouldPin = height > minHeightPx && minY < topThresholdPx && (minY + height) > bottomKeepPx
        if (shouldPin) {
            entries[id] = ChatStickyCollapseEntry(id, title, depth, minY, onCollapse)
        } else if (entries.remove(id) == null) {
            return
        }
        recompute()
    }

    fun remove(id: String) {
        if (entries.remove(id) != null) {
            recompute()
        }
    }

    fun clear() {
        entries.clear()
        activeEntry = null
    }

    private fun recompute() {
        val next = entries.values.maxWithOrNull(compareBy<ChatStickyCollapseEntry> { it.depth }.thenBy { it.minY })
        if (activeEntry?.id != next?.id || activeEntry?.title != next?.title) {
            activeEntry = next
        }
    }
}

val LocalChatStickyCollapseTracker = compositionLocalOf<ChatStickyCollapseState?> { null }

@Composable
fun ChatStickyCollapseBar(
    state: ChatStickyCollapseState,
    modifier: Modifier = Modifier
) {
    val entry = state.activeEntry
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    AnimatedVisibility(
        visible = entry != null,
        enter = fadeIn(),
        exit = fadeOut(),
        modifier = modifier
    ) {
        if (entry != null) {
            Surface(
                onClick = {
                    haptic.light()
                    state.remove(entry.id)
                    entry.onCollapse()
                },
                shape = CircleShape,
                color = colors.surface.copy(alpha = 0.95f),
                shadowElevation = 5.dp
            ) {
                Row(
                    modifier = Modifier
                        .border(0.8.dp, colors.border.copy(alpha = 0.85f), CircleShape)
                        .padding(horizontal = 12.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(7.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.KeyboardArrowUp,
                        contentDescription = null,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(14.dp)
                    )
                    Text(
                        text = entry.title,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium,
                        color = colors.textPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    Text(
                        text = "收起".loc,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.accentIndigo,
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(colors.accentIndigo.copy(alpha = 0.12f))
                            .padding(horizontal = 8.dp, vertical = 2.dp)
                    )
                }
            }
        }
    }
}
