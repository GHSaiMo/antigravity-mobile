import SwiftUI
import Photos

// MARK: - Desktop-Parity Tool Summary & Formatting Helpers

enum DesktopToolLocale {
    case zhHans
    case zhHant
    case ja
    case tr
    case vi
    case ko
    case ptBR
    case ru
    case es
    case de
    case fr
    case id
    case th
    case it
    case pl
    case ar
    case uk
    case he
    case ms
    case en

    static var current: DesktopToolLocale {
        switch AppUILanguage.current {
        case .zhHans: return .zhHans
        case .zhHant: return .zhHant
        case .ja: return .ja
        case .tr: return .tr
        case .vi: return .vi
        case .ko: return .ko
        case .ptBR: return .ptBR
        case .ru: return .ru
        case .es: return .es
        case .de: return .de
        case .fr: return .fr
        case .id: return .id
        case .th: return .th
        case .it: return .it
        case .pl: return .pl
        case .ar: return .ar
        case .uk: return .uk
        case .he: return .he
        case .ms: return .ms
        case .en: return .en
        }
    }
}

enum DesktopToolSummaryFormatter {
    private static func ruPlural(_ count: Int, one: String, few: String, many: String) -> String {
        let absN = abs(count)
        let mod100 = absN % 100
        let mod10 = absN % 10
        if (11...14).contains(mod100) { return many }
        if mod10 == 1 { return one }
        if (2...4).contains(mod10) { return few }
        return many
    }

    private static func plPlural(_ count: Int, one: String, few: String, many: String) -> String {
        let absN = abs(count)
        if absN == 1 { return one }
        let mod100 = absN % 100
        let mod10 = absN % 10
        if (12...14).contains(mod100) { return many }
        if (2...4).contains(mod10) { return few }
        return many
    }

    private static func arPlural(
        _ count: Int,
        zero: String,
        one: String,
        two: String,
        few: String,
        many: String,
        other: String
    ) -> String {
        let absN = abs(count)
        if absN == 0 { return zero }
        if absN == 1 { return one }
        if absN == 2 { return two }
        let mod100 = absN % 100
        if (3...10).contains(mod100) { return few }
        if (11...99).contains(mod100) { return many }
        return other
    }

    static func formatSeconds(_ totalSecs: Int) -> String {
        let clamped = max(1, totalSecs)
        let m = clamped / 60
        let s = clamped % 60
        switch DesktopToolLocale.current {
        case .zhHans:
            if m > 0 {
                return s > 0 ? "\(m)分\(s)秒" : "\(m)分钟"
            }
            return "\(clamped)秒"
        case .zhHant:
            if m > 0 {
                return s > 0 ? "\(m)分\(s)秒" : "\(m)分鐘"
            }
            return "\(clamped)秒"
        case .ja:
            if m > 0 {
                return s > 0 ? "\(m)分\(s)秒" : "\(m)分"
            }
            return "\(clamped)秒"
        case .en, .ptBR, .es, .de, .fr, .it, .pl, .ar, .he, .ms:
            if m > 0 {
                return s > 0 ? "\(m)m \(s)s" : "\(m)m"
            }
            return "\(clamped)s"
        case .uk:
            if m > 0 {
                return s > 0 ? "\(m)хв \(s)с" : "\(m)хв"
            }
            return "\(clamped)с"
        case .id:
            if m > 0 {
                return s > 0 ? "\(m)m \(s)dtk" : "\(m)m"
            }
            return "\(clamped)dtk"
        case .th:
            if m > 0 {
                return s > 0 ? "\(m)น. \(s)วิ" : "\(m)น."
            }
            return "\(clamped)วิ"
        case .ru:
            if m > 0 {
                return s > 0 ? "\(m)м \(s)с" : "\(m)м"
            }
            return "\(clamped)с"
        case .tr:
            if m > 0 {
                return s > 0 ? "\(m)dk \(s)sn" : "\(m)dk"
            }
            return "\(clamped)sn"
        case .vi:
            if m > 0 {
                return s > 0 ? "\(m)p \(s)s" : "\(m)p"
            }
            return "\(clamped)s"
        case .ko:
            if m > 0 {
                return s > 0 ? "\(m)분 \(s)초" : "\(m)분"
            }
            return "\(clamped)초"
        }
    }

    static func shortThinkingDuration(_ raw: String?) -> String? {
        guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !trimmed.isEmpty else {
            return nil
        }
        // Proto3 duration like "14.231s" or "75.4s"
        if trimmed.hasSuffix("s"), !trimmed.hasSuffix("ms"), !trimmed.contains("m"), !trimmed.contains("h") {
            let numStr = String(trimmed.dropLast()).trimmingCharacters(in: .whitespaces)
            if let secsDouble = Double(numStr) {
                return formatSeconds(Int(secsDouble.rounded(.down)))
            }
        }
        // Pre-formatted duration like "1m 26s" or "2m"
        let parts = trimmed.split(separator: " ")
        if parts.count == 2, parts[0].hasSuffix("m"), parts[1].hasSuffix("s"),
           let m = Int(parts[0].dropLast()), let s = Int(parts[1].dropLast()) {
            return formatSeconds(m * 60 + s)
        }
        if parts.count == 1, parts[0].hasSuffix("m"), let m = Int(parts[0].dropLast()) {
            return formatSeconds(m * 60)
        }
        return trimmed
    }

    static func thinkingTitle(duration: String?, isRunning: Bool) -> String {
        let locale = DesktopToolLocale.current
        if isRunning {
            switch locale {
            case .zhHans: return "思考中..."
            case .zhHant: return "思考中..."
            case .ja: return "思考中..."
            case .tr: return "Düşünüyor..."
            case .vi: return "Đang suy luận..."
            case .ko: return "생각하는 중..."
            case .ptBR: return "Pensando..."
            case .ru: return "Размышляет..."
            case .es: return "Pensando..."
            case .de: return "Denkt nach..."
            case .fr: return "Réflexion..."
            case .id: return "Berpikir..."
            case .th: return "กำลังคิด..."
            case .it: return "Ragionamento..."
            case .pl: return "Myślenie..."
            case .ar: return "جارٍ التفكير..."
            case .uk: return "Міркує..."
            case .he: return "חושב..."
            case .ms: return "Berfikir..."
            case .en: return "Thinking..."
            }
        }
        if let dur = shortThinkingDuration(duration) {
            switch locale {
            case .zhHans: return "已思考 \(dur)"
            case .zhHant: return "已思考 \(dur)"
            case .ja: return "\(dur) 思考"
            case .tr: return "\(dur) düşündü"
            case .vi: return "Đã suy luận \(dur)"
            case .ko: return "\(dur) 동안 생각함"
            case .ptBR: return "Pensou por \(dur)"
            case .ru: return "Размышлял \(dur)"
            case .es: return "Pensó durante \(dur)"
            case .de: return "\(dur) nachgedacht"
            case .fr: return "Réflexion (\(dur))"
            case .id: return "Berpikir \(dur)"
            case .th: return "คิดอยู่ \(dur)"
            case .it: return "Ha ragionato per \(dur)"
            case .pl: return "Myślał przez \(dur)"
            case .ar: return "فكّر لمدة \(dur)"
            case .uk: return "Міркував \(dur)"
            case .he: return "חשב במשך \(dur)"
            case .ms: return "Berfikir selama \(dur)"
            case .en: return "Thought for \(dur)"
            }
        }
        switch locale {
        case .zhHans: return "思考过程"
        case .zhHant: return "思考過程"
        case .ja: return "思考プロセス"
        case .tr: return "Düşünme Süreci"
        case .vi: return "Quá trình suy luận"
        case .ko: return "사고 과정"
        case .ptBR: return "Processo de Pensamento"
        case .ru: return "Ход мыслей"
        case .es: return "Proceso de pensamiento"
        case .de: return "Gedankengang"
        case .fr: return "Raisonnement"
        case .id: return "Proses Berpikir"
        case .th: return "กระบวนการคิด"
        case .it: return "Ragionamento"
        case .pl: return "Proces myślowy"
        case .ar: return "عملية التفكير"
        case .uk: return "Хід думок"
        case .he: return "תהליך חשיבה"
        case .ms: return "Proses Pemikiran"
        case .en: return "Thought Process"
        }
    }

    static func localizedPrefix(_ raw: String?) -> String {
        guard let p = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !p.isEmpty else {
            return ""
        }
        let locale = DesktopToolLocale.current
        if locale == .en { return p }
        switch p.lowercased() {
        case "analyzed":
            switch locale { case .zhHans: return "已分析"; case .zhHant: return "已分析"; case .ja: return "分析済み"; case .tr: return "İncelendi"; case .vi: return "Đã phân tích"; case .ko: return "분석됨"; case .ptBR: return "Analisado"; case .ru: return "Проанализировано"; case .es: return "Analizado"; case .de: return "Analysiert"; case .fr: return "Analysé"; case .id: return "Dianalisis"; case .th: return "วิเคราะห์แล้ว"; case .it: return "Analizzato"; case .pl: return "Przeanalizowano"; case .ar: return "تم التحليل"; case .uk: return "Проаналізовано"; case .he: return "נותח"; case .ms: return "Dianalisis"; case .en: return p }
        case "analyzing":
            switch locale { case .zhHans: return "正在分析"; case .zhHant: return "正在分析"; case .ja: return "分析中"; case .tr: return "İnceleniyor"; case .vi: return "Đang phân tích"; case .ko: return "분석 중"; case .ptBR: return "Analisando"; case .ru: return "Анализ"; case .es: return "Analizando"; case .de: return "Analysiere"; case .fr: return "Analyse"; case .id: return "Menganalisis"; case .th: return "กำลังวิเคราะห์"; case .it: return "Analisi"; case .pl: return "Analizowanie"; case .ar: return "جارٍ التحليل"; case .uk: return "Аналіз"; case .he: return "מנתח"; case .ms: return "Menganalisis"; case .en: return p }
        case "read":
            switch locale { case .zhHans: return "已读取"; case .zhHant: return "已讀取"; case .ja: return "読み取り済み"; case .tr: return "Okundu"; case .vi: return "Đã đọc"; case .ko: return "읽음"; case .ptBR: return "Lido"; case .ru: return "Прочитано"; case .es: return "Leído"; case .de: return "Gelesen"; case .fr: return "Lu"; case .id: return "Dibaca"; case .th: return "อ่านแล้ว"; case .it: return "Letto"; case .pl: return "Odczytano"; case .ar: return "تمت القراءة"; case .uk: return "Прочитано"; case .he: return "נקרא"; case .ms: return "Dibaca"; case .en: return p }
        case "reading":
            switch locale { case .zhHans: return "正在读取"; case .zhHant: return "正在讀取"; case .ja: return "読み取り中"; case .tr: return "Okunuyor"; case .vi: return "Đang đọc"; case .ko: return "읽는 중"; case .ptBR: return "Lendo"; case .ru: return "Чтение"; case .es: return "Leyendo"; case .de: return "Lese"; case .fr: return "Lecture"; case .id: return "Membaca"; case .th: return "กำลังอ่าน"; case .it: return "Lettura"; case .pl: return "Odczytywanie"; case .ar: return "جارٍ القراءة"; case .uk: return "Читання"; case .he: return "קורא"; case .ms: return "Membaca"; case .en: return p }
        case "edited":
            switch locale { case .zhHans: return "已编辑"; case .zhHant: return "已編輯"; case .ja: return "編集済み"; case .tr: return "Düzenlendi"; case .vi: return "Đã sửa"; case .ko: return "편집됨"; case .ptBR: return "Editado"; case .ru: return "Изменено"; case .es: return "Editado"; case .de: return "Bearbeitet"; case .fr: return "Modifié"; case .id: return "Diedit"; case .th: return "แก้ไขแล้ว"; case .it: return "Modificato"; case .pl: return "Zmieniono"; case .ar: return "تم التعديل"; case .uk: return "Змінено"; case .he: return "נערך"; case .ms: return "Disunting"; case .en: return p }
        case "editing":
            switch locale { case .zhHans: return "正在编辑"; case .zhHant: return "正在編輯"; case .ja: return "編集中"; case .tr: return "Düzenleniyor"; case .vi: return "Đang sửa"; case .ko: return "편집 중"; case .ptBR: return "Editando"; case .ru: return "Редактирование"; case .es: return "Editando"; case .de: return "Bearbeite"; case .fr: return "Modification"; case .id: return "Mengedit"; case .th: return "กำลังแก้ไข"; case .it: return "Modifica"; case .pl: return "Edytowanie"; case .ar: return "جارٍ التعديل"; case .uk: return "Редагування"; case .he: return "עורך"; case .ms: return "Menyunting"; case .en: return p }
        case "created":
            switch locale { case .zhHans: return "已创建"; case .zhHant: return "已建立"; case .ja: return "作成済み"; case .tr: return "Oluşturuldu"; case .vi: return "Đã tạo"; case .ko: return "생성됨"; case .ptBR: return "Criado"; case .ru: return "Создано"; case .es: return "Creado"; case .de: return "Erstellt"; case .fr: return "Créé"; case .id: return "Dibuat"; case .th: return "สร้างแล้ว"; case .it: return "Creato"; case .pl: return "Utworzono"; case .ar: return "تم الإنشاء"; case .uk: return "Створено"; case .he: return "נוצר"; case .ms: return "Dicipta"; case .en: return p }
        case "creating":
            switch locale { case .zhHans: return "正在创建"; case .zhHant: return "正在建立"; case .ja: return "作成中"; case .tr: return "Oluşturuluyor"; case .vi: return "Đang tạo"; case .ko: return "생성 중"; case .ptBR: return "Criando"; case .ru: return "Создание"; case .es: return "Creando"; case .de: return "Erstelle"; case .fr: return "Création"; case .id: return "Membuat"; case .th: return "กำลังสร้าง"; case .it: return "Creazione"; case .pl: return "Tworzenie"; case .ar: return "جارٍ الإنشاء"; case .uk: return "Створення"; case .he: return "יוצר"; case .ms: return "Mencipta"; case .en: return p }
        case "deleted":
            switch locale { case .zhHans: return "已删除"; case .zhHant: return "已刪除"; case .ja: return "削除済み"; case .tr: return "Silindi"; case .vi: return "Đã xóa"; case .ko: return "삭제됨"; case .ptBR: return "Excluído"; case .ru: return "Удалено"; case .es: return "Eliminado"; case .de: return "Gelöscht"; case .fr: return "Supprimé"; case .id: return "Dihapus"; case .th: return "ลบแล้ว"; case .it: return "Eliminato"; case .pl: return "Usunięto"; case .ar: return "تم الحذف"; case .uk: return "Видалено"; case .he: return "נמחק"; case .ms: return "Dipadamkan"; case .en: return p }
        case "deleting":
            switch locale { case .zhHans: return "正在删除"; case .zhHant: return "正在刪除"; case .ja: return "削除中"; case .tr: return "Siliniyor"; case .vi: return "Đang xóa"; case .ko: return "삭제 중"; case .ptBR: return "Excluindo"; case .ru: return "Удаление"; case .es: return "Eliminando"; case .de: return "Lösche"; case .fr: return "Suppression"; case .id: return "Menghapus"; case .th: return "กำลังลบ"; case .it: return "Eliminazione"; case .pl: return "Usuwanie"; case .ar: return "جارٍ الحذف"; case .uk: return "Видалення"; case .he: return "מוחק"; case .ms: return "Memadam"; case .en: return p }
        case "ran":
            switch locale { case .zhHans: return "已运行"; case .zhHant: return "已執行"; case .ja: return "実行済み"; case .tr: return "Çalıştırıldı"; case .vi: return "Đã chạy"; case .ko: return "실행됨"; case .ptBR: return "Executado"; case .ru: return "Выполнено"; case .es: return "Ejecutado"; case .de: return "Ausgeführt"; case .fr: return "Exécuté"; case .id: return "Dijalankan"; case .th: return "รันแล้ว"; case .it: return "Eseguito"; case .pl: return "Wykonano"; case .ar: return "تم التشغيل"; case .uk: return "Виконано"; case .he: return "הורץ"; case .ms: return "Dijalankan"; case .en: return p }
        case "running":
            switch locale { case .zhHans: return "正在运行"; case .zhHant: return "正在執行"; case .ja: return "実行中"; case .tr: return "Çalıştırılıyor"; case .vi: return "Đang chạy"; case .ko: return "실행 중"; case .ptBR: return "Executando"; case .ru: return "Выполнение"; case .es: return "Ejecutando"; case .de: return "Läuft"; case .fr: return "Exécution"; case .id: return "Menjalankan"; case .th: return "กำลังรัน"; case .it: return "Esecuzione"; case .pl: return "Wykonywanie"; case .ar: return "قيد التشغيل"; case .uk: return "Виконання"; case .he: return "מריץ"; case .ms: return "Menjalankan"; case .en: return p }
        case "run":
            switch locale { case .zhHans: return "运行"; case .zhHant: return "執行"; case .ja: return "実行"; case .tr: return "Çalıştır"; case .vi: return "Chạy"; case .ko: return "실행"; case .ptBR: return "Executar"; case .ru: return "Запуск"; case .es: return "Ejecutar"; case .de: return "Ausführen"; case .fr: return "Exécuter"; case .id: return "Jalankan"; case .th: return "รัน"; case .it: return "Esegui"; case .pl: return "Uruchom"; case .ar: return "تشغيل"; case .uk: return "Запуск"; case .he: return "הרץ"; case .ms: return "Jalankan"; case .en: return p }
        case "searched":
            switch locale { case .zhHans: return "已搜索"; case .zhHant: return "已搜尋"; case .ja: return "検索済み"; case .tr: return "Arandı"; case .vi: return "Đã tìm"; case .ko: return "검색됨"; case .ptBR: return "Pesquisado"; case .ru: return "Найдено"; case .es: return "Buscado"; case .de: return "Gesucht"; case .fr: return "Recherché"; case .id: return "Dicari"; case .th: return "ค้นหาแล้ว"; case .it: return "Cercato"; case .pl: return "Wyszukano"; case .ar: return "تم البحث"; case .uk: return "Знайдено"; case .he: return "נמצא"; case .ms: return "Dicari"; case .en: return p }
        case "searching":
            switch locale { case .zhHans: return "正在搜索"; case .zhHant: return "正在搜尋"; case .ja: return "検索中"; case .tr: return "Aranıyor"; case .vi: return "Đang tìm"; case .ko: return "검색 중"; case .ptBR: return "Pesquisando"; case .ru: return "Поиск"; case .es: return "Buscando"; case .de: return "Suche"; case .fr: return "Recherche"; case .id: return "Mencari"; case .th: return "กำลังค้นหา"; case .it: return "Ricerca"; case .pl: return "Wyszukiwanie"; case .ar: return "جارٍ البحث"; case .uk: return "Пошук"; case .he: return "מחפש"; case .ms: return "Mencari"; case .en: return p }
        case "listed":
            switch locale { case .zhHans: return "已浏览"; case .zhHant: return "已瀏覽"; case .ja: return "一覧取得済み"; case .tr: return "Listelendi"; case .vi: return "Đã liệt kê"; case .ko: return "목록 조회됨"; case .ptBR: return "Listado"; case .ru: return "Просмотрено"; case .es: return "Listado"; case .de: return "Aufgelistet"; case .fr: return "Listé"; case .id: return "Didaftar"; case .th: return "แสดงรายการแล้ว"; case .it: return "Elencato"; case .pl: return "Wypisano"; case .ar: return "تم السرد"; case .uk: return "Переглянуто"; case .he: return "הוצג"; case .ms: return "Disenaraikan"; case .en: return p }
        case "listing":
            switch locale { case .zhHans: return "正在浏览"; case .zhHant: return "正在瀏覽"; case .ja: return "一覧取得中"; case .tr: return "Listeleniyor"; case .vi: return "Đang liệt kê"; case .ko: return "목록 조회 중"; case .ptBR: return "Listando"; case .ru: return "Просмотр"; case .es: return "Listando"; case .de: return "Liste auf"; case .fr: return "Listage"; case .id: return "Mendaftar"; case .th: return "กำลังดูรายการ"; case .it: return "Elenco"; case .pl: return "Wypisywanie"; case .ar: return "جارٍ السرد"; case .uk: return "Перегляд"; case .he: return "מציג רשימה"; case .ms: return "Menyenaraikan"; case .en: return p }
        case "rejected":
            switch locale { case .zhHans: return "已拒绝"; case .zhHant: return "已拒絕"; case .ja: return "拒否済み"; case .tr: return "Reddedildi"; case .vi: return "Đã từ chối"; case .ko: return "거부됨"; case .ptBR: return "Rejeitado"; case .ru: return "Отклонено"; case .es: return "Rechazado"; case .de: return "Abgelehnt"; case .fr: return "Refusé"; case .id: return "Ditolak"; case .th: return "ปฏิเสธแล้ว"; case .it: return "Rifiutato"; case .pl: return "Odrzucono"; case .ar: return "تم الرفض"; case .uk: return "Відхилено"; case .he: return "נדחה"; case .ms: return "Ditolak"; case .en: return p }
        case "canceled":
            switch locale { case .zhHans: return "已取消"; case .zhHant: return "已取消"; case .ja: return "キャンセル済み"; case .tr: return "İptal edildi"; case .vi: return "Đã hủy"; case .ko: return "취소됨"; case .ptBR: return "Cancelado"; case .ru: return "Отменено"; case .es: return "Cancelado"; case .de: return "Abgebrochen"; case .fr: return "Annulé"; case .id: return "Dibatalkan"; case .th: return "ยกเลิกแล้ว"; case .it: return "Annullato"; case .pl: return "Anulowano"; case .ar: return "تم الإلغاء"; case .uk: return "Скасовано"; case .he: return "בוטל"; case .ms: return "Dibatalkan"; case .en: return p }
        case "interrupted":
            switch locale { case .zhHans: return "已中断"; case .zhHant: return "已中斷"; case .ja: return "中断"; case .tr: return "Kesildi"; case .vi: return "Bị gián đoạn"; case .ko: return "중단됨"; case .ptBR: return "Interrompido"; case .ru: return "Прервано"; case .es: return "Interrumpido"; case .de: return "Unterbrochen"; case .fr: return "Interrompu"; case .id: return "Terputus"; case .th: return "ถูกขัดจังหวะ"; case .it: return "Interrotto"; case .pl: return "Przerwano"; case .ar: return "تمت المقاطعة"; case .uk: return "Перервано"; case .he: return "נקטע"; case .ms: return "Terganggu"; case .en: return p }
        case "errored":
            switch locale { case .zhHans: return "执行出错"; case .zhHant: return "執行出錯"; case .ja: return "エラー"; case .tr: return "Hata"; case .vi: return "Lỗi"; case .ko: return "오류"; case .ptBR: return "Erro"; case .ru: return "Ошибка"; case .es: return "Error"; case .de: return "Fehler"; case .fr: return "Erreur"; case .id: return "Error"; case .th: return "ผิดพลาด"; case .it: return "Errore"; case .pl: return "Błąd"; case .ar: return "خطأ"; case .uk: return "Помилка"; case .he: return "שגיאה"; case .ms: return "Ralat"; case .en: return p }
        case "canceled edit to":
            switch locale { case .zhHans: return "已取消编辑"; case .zhHant: return "已取消編輯"; case .ja: return "編集キャンセル"; case .tr: return "Düzenleme iptal"; case .vi: return "Đã hủy sửa"; case .ko: return "편집 취소"; case .ptBR: return "Edição cancelada"; case .ru: return "Правка отменена"; case .es: return "Edición cancelada"; case .de: return "Bearbeitung abgebr."; case .fr: return "Modification annulée"; case .id: return "Edit dibatalkan"; case .th: return "ยกเลิกการแก้ไข"; case .it: return "Modifica annullata"; case .pl: return "Anulowano edycję"; case .ar: return "أُلغي تعديل"; case .uk: return "Правку скасовано"; case .he: return "העריכה בוטלה"; case .ms: return "Suntingan dibatalkan"; case .en: return p }
        case "canceled creation of":
            switch locale { case .zhHans: return "已取消创建"; case .zhHant: return "已取消建立"; case .ja: return "作成キャンセル"; case .tr: return "Oluşturma iptal"; case .vi: return "Đã hủy tạo"; case .ko: return "생성 취소"; case .ptBR: return "Criação cancelada"; case .ru: return "Создание отменено"; case .es: return "Creación cancelada"; case .de: return "Erstellung abgebr."; case .fr: return "Création annulée"; case .id: return "Pembuatan dibatalkan"; case .th: return "ยกเลิกการสร้าง"; case .it: return "Creazione annullata"; case .pl: return "Anulowano tworzenie"; case .ar: return "أُلغي إنشاء"; case .uk: return "Створення скасовано"; case .he: return "היצירה בוטלה"; case .ms: return "Penciptaan dibatalkan"; case .en: return p }
        case "canceled deletion of":
            switch locale { case .zhHans: return "已取消删除"; case .zhHant: return "已取消刪除"; case .ja: return "削除キャンセル"; case .tr: return "Silme iptal"; case .vi: return "Đã hủy xóa"; case .ko: return "삭제 취소"; case .ptBR: return "Exclusão cancelada"; case .ru: return "Удаление отменено"; case .es: return "Eliminación cancelada"; case .de: return "Löschen abgebr."; case .fr: return "Suppression annulée"; case .id: return "Penghapusan dibatalkan"; case .th: return "ยกเลิกการลบ"; case .it: return "Eliminazione annullata"; case .pl: return "Anulowano usuwanie"; case .ar: return "أُلغي حذف"; case .uk: return "Видалення скасовано"; case .he: return "המחיקה בוטלה"; case .ms: return "Pemadaman dibatalkan"; case .en: return p }
        default: return p
        }
    }

    static func resultsBadge(_ count: Int) -> String {
        switch DesktopToolLocale.current {
        case .zhHans: return "\(count) 条结果"
        case .zhHant: return "\(count) 筆結果"
        case .ja: return "\(count) 件"
        case .tr: return "\(count) sonuç"
        case .vi: return "\(count) kết quả"
        case .ko: return "\(count)개 결과"
        case .ptBR: return count == 1 ? "1 resultado" : "\(count) resultados"
        case .ru: return "\(count) \(ruPlural(count, one: "результат", few: "результата", many: "результатов"))"
        case .es: return count == 1 ? "1 resultado" : "\(count) resultados"
        case .de: return count == 1 ? "1 Ergebnis" : "\(count) Ergebnisse"
        case .fr: return count <= 1 ? "\(count) résultat" : "\(count) résultats"
        case .id: return "\(count) hasil"
        case .th: return "\(count) ผลลัพธ์"
        case .it: return count == 1 ? "1 risultato" : "\(count) risultati"
        case .pl: return "\(count) \(plPlural(count, one: "wynik", few: "wyniki", many: "wyników"))"
        case .ar: return "\(count) \(arPlural(count, zero: "نتائج", one: "نتيجة", two: "نتيجتان", few: "نتائج", many: "نتيجة", other: "نتيجة"))"
        case .uk: return "\(count) \(ruPlural(count, one: "результат", few: "результати", many: "результатів"))"
        case .he: return count == 1 ? "תוצאה 1" : "\(count) תוצאות"
        case .ms: return "\(count) keputusan"
        case .en: return count == 1 ? "1 result" : "\(count) results"
        }
    }

    static func hiddenLinesText(_ count: Int) -> String {
        switch DesktopToolLocale.current {
        case .zhHans: return "…（上方已省略 \(count) 行）"
        case .zhHant: return "…（上方已省略 \(count) 行）"
        case .ja: return "…（上部の \(count) 行を省略）"
        case .tr: return "… (yukarıdaki \(count) satır gizlendi)"
        case .vi: return "… (đã ẩn \(count) dòng phía trên)"
        case .ko: return "… (위 \(count)줄 숨김)"
        case .ptBR: return "… (\(count) \(count == 1 ? "linha" : "linhas") acima ocultas)"
        case .ru: return "… (скрыто \(count) \(ruPlural(count, one: "строка", few: "строки", many: "строк")) выше)"
        case .es: return "… (\(count) \(count == 1 ? "línea oculta" : "líneas ocultas") arriba)"
        case .de: return "… (\(count) \(count == 1 ? "Zeile" : "Zeilen") oben ausgeblendet)"
        case .fr: return "… (\(count) \(count <= 1 ? "ligne masquée" : "lignes masquées") au-dessus)"
        case .id: return "… (\(count) baris di atas disembunyikan)"
        case .th: return "… (ซ่อนไว้ \(count) บรรทัดด้านบน)"
        case .it: return "… (\(count) \(count == 1 ? "riga nascosta" : "righe nascoste") sopra)"
        case .pl: return "… (ukryto \(count) \(plPlural(count, one: "wiersz", few: "wiersze", many: "wierszy")) powyżej)"
        case .ar: return "… (تم إخفاء \(count) \(arPlural(count, zero: "أسطر", one: "سطر", two: "سطرين", few: "أسطر", many: "سطرًا", other: "سطر")) أعلاه)"
        case .uk: return "… (приховано \(count) \(ruPlural(count, one: "рядок", few: "рядки", many: "рядків")) вище)"
        case .he: return "… (\(count == 1 ? "שורה 1 מוסתרת" : "\(count) שורות מוסתרות") למעלה)"
        case .ms: return "… (\(count) baris di atas disembunyikan)"
        case .en: return "… (\(count) \(count == 1 ? "line" : "lines") above hidden)"
        }
    }

    /// Mirrors Antigravity Desktop `KUc` + `D5b` completed tool-group header summary.
    static func completedSummary(
        count: Int,
        tools: [String],
        toolDetails: [ToolDetailItem]?,
        thinking: String?,
        thinkingDuration: String?,
        thinkingBlocks: [ThinkingBlockItem]?
    ) -> String {
        let locale = DesktopToolLocale.current
        let details = toolDetails ?? []

        // Thinking-only batch (no tool operations)
        let effectiveToolCount = max(details.count, max(count, tools.count))
        if effectiveToolCount == 0 {
            let bestDur = thinkingBlocks?.last(where: { !($0.duration ?? "").isEmpty })?.duration ?? thinkingDuration
            if !(thinking ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || !(thinkingBlocks?.isEmpty ?? true) {
                return thinkingTitle(duration: bestDur, isRunning: false)
            }
            switch locale {
            case .zhHans: return "已完成"
            case .zhHant: return "已完成"
            case .ja: return "完了"
            case .tr: return "Tamamlandı"
            case .vi: return "Hoàn tất"
            case .ko: return "완료"
            case .ptBR: return "Concluído"
            case .ru: return "Готово"
            case .es: return "Listo"
            case .de: return "Fertig"
            case .fr: return "Terminé"
            case .id: return "Selesai"
            case .th: return "เสร็จสิ้น"
            case .it: return "Fine"
            case .pl: return "Gotowe"
            case .ar: return "مكتمل"
            case .uk: return "Готово"
            case .he: return "הושלם"
            case .ms: return "Selesai"
            case .en: return "Done"
            }
        }

        // Classify items matching desktop mY / D5b: explored (other/read/list/search), terminal, edit
        var exploredCount = 0
        var exploredFileKeys = Set<String>()
        var exploredFileCount = 0
        var exploredArtifactCount = 0

        var terminalCount = 0

        var editCount = 0
        var editFileKeys = Set<String>()
        var editFileCount = 0
        var editArtifactCount = 0

        if !details.isEmpty {
            for item in details {
                let kind = resolvedKind(for: item)
                if item.status.lowercased() == "error" { continue }
                switch kind {
                case "terminal":
                    terminalCount += 1
                case "edit":
                    editCount += 1
                    let key = (item.fileUri ?? item.fileName ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                    if !key.isEmpty {
                        if editFileKeys.insert(key).inserted {
                            if item.isArtifact == true { editArtifactCount += 1 } else { editFileCount += 1 }
                        }
                    } else {
                        editFileCount += 1
                    }
                default:
                    exploredCount += 1
                    if kind == "read" || kind == "list" {
                        let key = (item.fileUri ?? item.fileName ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                        if !key.isEmpty {
                            if exploredFileKeys.insert(key).inserted {
                                if item.isArtifact == true { exploredArtifactCount += 1 } else { exploredFileCount += 1 }
                            }
                        }
                    }
                }
            }
        } else {
            for rawName in tools {
                let lower = rawName.lowercased()
                if lower.contains("command") || lower == "run_command" || lower == "shell_command" {
                    terminalCount += 1
                } else if lower.contains("edit") || lower.contains("write") || lower.contains("replace") || lower.contains("create_file") || lower.contains("delete_file") {
                    editCount += 1
                    editFileCount += 1
                } else {
                    exploredCount += 1
                    if lower.contains("file") || lower.contains("read") || lower.contains("view") || lower.contains("dir") {
                        exploredFileCount += 1
                    }
                }
            }
        }

        func targetNoun(files: Int, artifacts: Int) -> String {
            switch locale {
            case .zhHans:
                if files > 0 { return "文件" }
                if artifacts > 0 { return "文档" }
                return ""
            case .zhHant:
                if files > 0 { return "檔案" }
                if artifacts > 0 { return "文件" }
                return ""
            case .ja:
                if files > 0 { return "ファイル" }
                if artifacts > 0 { return "ドキュメント" }
                return ""
            case .tr:
                if files > 0 { return (files + artifacts) == 1 ? "dosya" : "dosyalar" }
                if artifacts > 0 { return artifacts == 1 ? "çıktı" : "çıktılar" }
                return ""
            case .vi:
                if files > 0 { return "tệp" }
                if artifacts > 0 { return "tài liệu" }
                return ""
            case .ko:
                if files > 0 { return "파일" }
                if artifacts > 0 { return "문서" }
                return ""
            case .ptBR:
                if files > 0 { return (files + artifacts) == 1 ? "arquivo" : "arquivos" }
                if artifacts > 0 { return artifacts == 1 ? "artefato" : "artefatos" }
                return ""
            case .ru:
                if files > 0 { return (files + artifacts) == 1 ? "файл" : "файлы" }
                if artifacts > 0 { return artifacts == 1 ? "артефакт" : "артефакты" }
                return ""
            case .es:
                if files > 0 { return (files + artifacts) == 1 ? "archivo" : "archivos" }
                if artifacts > 0 { return artifacts == 1 ? "artefacto" : "artefactos" }
                return ""
            case .de:
                if files > 0 { return (files + artifacts) == 1 ? "Datei" : "Dateien" }
                if artifacts > 0 { return artifacts == 1 ? "Artefakt" : "Artefakte" }
                return ""
            case .fr:
                if files > 0 { return (files + artifacts) == 1 ? "un fichier" : "des fichiers" }
                if artifacts > 0 { return artifacts == 1 ? "un artefact" : "des artefacts" }
                return ""
            case .id:
                if files > 0 { return "file" }
                if artifacts > 0 { return "artefak" }
                return ""
            case .th:
                if files > 0 { return "ไฟล์" }
                if artifacts > 0 { return "อาร์ติแฟกต์" }
                return ""
            case .it:
                if files > 0 { return (files + artifacts) == 1 ? "file" : "file" }
                if artifacts > 0 { return artifacts == 1 ? "artefatto" : "artefatti" }
                return ""
            case .pl:
                if files > 0 { return (files + artifacts) == 1 ? "plik" : "pliki" }
                if artifacts > 0 { return artifacts == 1 ? "artefakt" : "artefakty" }
                return ""
            case .ar:
                if files > 0 { return (files + artifacts) == 1 ? "ملفًا" : "ملفات" }
                if artifacts > 0 { return artifacts == 1 ? "مخرجًا" : "مخرجات" }
                return ""
            case .uk:
                if files > 0 { return (files + artifacts) == 1 ? "файл" : "файли" }
                if artifacts > 0 { return artifacts == 1 ? "артефакт" : "артефакти" }
                return ""
            case .he:
                if files > 0 { return (files + artifacts) == 1 ? "קובץ" : "קבצים" }
                if artifacts > 0 { return artifacts == 1 ? "תוצר" : "תוצרים" }
                return ""
            case .ms:
                if files > 0 { return "fail" }
                if artifacts > 0 { return "artifak" }
                return ""
            case .en:
                if files > 0 { return (files + artifacts) == 1 ? "file" : "files" }
                if artifacts > 0 { return artifacts == 1 ? "artifact" : "artifacts" }
                return ""
            }
        }

        var parts: [String] = []
        if exploredCount > 0 {
            let noun = targetNoun(files: exploredFileCount, artifacts: exploredArtifactCount)
            switch locale {
            case .zhHans:
                parts.append(noun.isEmpty ? "已探索" : "已浏览\(noun)")
            case .zhHant:
                parts.append(noun.isEmpty ? "已探索" : "已瀏覽\(noun)")
            case .ja:
                parts.append(noun.isEmpty ? "調査済み" : "\(noun)を調査")
            case .tr:
                parts.append(noun.isEmpty ? "İncelendi" : "\(noun.prefix(1).uppercased() + noun.dropFirst()) incelendi")
            case .vi:
                parts.append(noun.isEmpty ? "Đã khám phá" : "Đã xem \(noun)")
            case .ko:
                parts.append(noun.isEmpty ? "탐색함" : "\(noun) 탐색")
            case .ptBR:
                parts.append(noun.isEmpty ? "Explorado" : "Explorou \(noun)")
            case .ru:
                parts.append(noun.isEmpty ? "Изучил проект" : "Изучил \(noun)")
            case .es:
                parts.append(noun.isEmpty ? "Exploró" : "Exploró \(noun)")
            case .de:
                parts.append(noun.isEmpty ? "Untersucht" : "\(noun) untersucht")
            case .fr:
                parts.append(noun.isEmpty ? "Exploré" : "A exploré \(noun)")
            case .id:
                parts.append(noun.isEmpty ? "Menjelajahi" : "Menjelajahi \(noun)")
            case .th:
                parts.append(noun.isEmpty ? "สำรวจแล้ว" : "สำรวจ\(noun)")
            case .it:
                parts.append(noun.isEmpty ? "Esplorato" : "Esplorato \(noun)")
            case .pl:
                parts.append(noun.isEmpty ? "Przejrzano" : "Przejrzano \(noun)")
            case .ar:
                parts.append(noun.isEmpty ? "تم الاستكشاف" : "استكشف \(noun)")
            case .uk:
                parts.append(noun.isEmpty ? "Досліджено проєкт" : "Переглянуто \(noun)")
            case .he:
                parts.append(noun.isEmpty ? "נחקר" : "סקר \(noun)")
            case .ms:
                parts.append(noun.isEmpty ? "Meneroka" : "Meneroka \(noun)")
            case .en:
                parts.append(noun.isEmpty ? "Explored" : "Explored \(noun)")
            }
        }
        if terminalCount > 0 {
            switch locale {
            case .zhHans:
                parts.append(parts.isEmpty ? "已运行命令" : "运行命令")
            case .zhHant:
                parts.append(parts.isEmpty ? "已執行指令" : "執行指令")
            case .ja:
                parts.append("コマンドを実行")
            case .tr:
                let cmdLabel = terminalCount == 1 ? "komut" : "komutlar"
                parts.append(parts.isEmpty ? "\(cmdLabel.prefix(1).uppercased() + cmdLabel.dropFirst()) çalıştırıldı" : "\(cmdLabel) çalıştırıldı")
            case .vi:
                parts.append(parts.isEmpty ? "Đã chạy lệnh" : "chạy lệnh")
            case .ko:
                parts.append("명령 실행")
            case .ptBR:
                let verb = parts.isEmpty ? "Executou" : "executou"
                parts.append("\(verb) \(terminalCount == 1 ? "comando" : "comandos")")
            case .ru:
                let verb = parts.isEmpty ? "Выполнил" : "выполнил"
                parts.append("\(verb) \(terminalCount == 1 ? "команду" : "команды")")
            case .es:
                let verb = parts.isEmpty ? "Ejecutó" : "ejecutó"
                parts.append("\(verb) \(terminalCount == 1 ? "comando" : "comandos")")
            case .de:
                parts.append("\(terminalCount == 1 ? "Befehl" : "Befehle") ausgeführt")
            case .fr:
                let verb = parts.isEmpty ? "A exécuté" : "a exécuté"
                parts.append("\(verb) \(terminalCount == 1 ? "une commande" : "des commandes")")
            case .id:
                let verb = parts.isEmpty ? "Menjalankan" : "menjalankan"
                parts.append("\(verb) perintah")
            case .th:
                parts.append("รันคำสั่ง")
            case .it:
                let verb = parts.isEmpty ? "Eseguito" : "eseguito"
                parts.append("\(verb) \(terminalCount == 1 ? "comando" : "comandi")")
            case .pl:
                let verb = parts.isEmpty ? "Uruchomiono" : "uruchomiono"
                parts.append("\(verb) \(terminalCount == 1 ? "polecenie" : "polecenia")")
            case .ar:
                parts.append("نفّذ \(arPlural(terminalCount, zero: "أوامر", one: "أمرًا", two: "أمرين", few: "أوامر", many: "أمرًا", other: "أمر"))")
            case .uk:
                let verb = parts.isEmpty ? "Виконано" : "виконано"
                parts.append("\(verb) \(terminalCount == 1 ? "команду" : "команди")")
            case .he:
                parts.append("הריץ \(terminalCount == 1 ? "פקודה" : "פקודות")")
            case .ms:
                let verb = parts.isEmpty ? "Menjalankan" : "menjalankan"
                parts.append("\(verb) arahan")
            case .en:
                let verb = parts.isEmpty ? "Ran" : "ran"
                parts.append("\(verb) \(terminalCount == 1 ? "command" : "commands")")
            }
        }
        if editCount > 0 {
            let noun = targetNoun(files: editFileCount, artifacts: editArtifactCount)
            switch locale {
            case .zhHans:
                let verb = parts.isEmpty ? "已编辑" : "编辑"
                parts.append(noun.isEmpty ? "\(verb)文件" : "\(verb)\(noun)")
            case .zhHant:
                let verb = parts.isEmpty ? "已編輯" : "編輯"
                parts.append(noun.isEmpty ? "\(verb)檔案" : "\(verb)\(noun)")
            case .ja:
                parts.append(noun.isEmpty ? "ファイルを編集" : "\(noun)を編集")
            case .tr:
                let target = noun.isEmpty ? "dosyalar" : noun
                parts.append(parts.isEmpty ? "\(target.prefix(1).uppercased() + target.dropFirst()) düzenlendi" : "\(target) düzenlendi")
            case .vi:
                let verb = parts.isEmpty ? "Đã sửa" : "sửa"
                parts.append(noun.isEmpty ? "\(verb) tệp" : "\(verb) \(noun)")
            case .ko:
                parts.append(noun.isEmpty ? "파일 편집" : "\(noun) 편집")
            case .ptBR:
                let verb = parts.isEmpty ? "Editou" : "editou"
                parts.append(noun.isEmpty ? "\(verb) arquivos" : "\(verb) \(noun)")
            case .ru:
                let verb = parts.isEmpty ? "Изменил" : "изменил"
                parts.append(noun.isEmpty ? "\(verb) файлы" : "\(verb) \(noun)")
            case .es:
                let verb = parts.isEmpty ? "Editó" : "editó"
                parts.append(noun.isEmpty ? "\(verb) archivos" : "\(verb) \(noun)")
            case .de:
                parts.append(noun.isEmpty ? "Dateien bearbeitet" : "\(noun) bearbeitet")
            case .fr:
                let verb = parts.isEmpty ? "A modifié" : "a modifié"
                parts.append(noun.isEmpty ? "\(verb) des fichiers" : "\(verb) \(noun)")
            case .id:
                let verb = parts.isEmpty ? "Mengedit" : "mengedit"
                parts.append(noun.isEmpty ? "\(verb) file" : "\(verb) \(noun)")
            case .th:
                parts.append(noun.isEmpty ? "แก้ไขไฟล์" : "แก้ไข\(noun)")
            case .it:
                let verb = parts.isEmpty ? "Modificato" : "modificato"
                parts.append(noun.isEmpty ? "\(verb) file" : "\(verb) \(noun)")
            case .pl:
                let verb = parts.isEmpty ? "Edytowano" : "edytowano"
                parts.append(noun.isEmpty ? "\(verb) pliki" : "\(verb) \(noun)")
            case .ar:
                parts.append(noun.isEmpty ? "عدّل ملفات" : "عدّل \(noun)")
            case .uk:
                let verb = parts.isEmpty ? "Змінено" : "змінено"
                parts.append(noun.isEmpty ? "\(verb) файли" : "\(verb) \(noun)")
            case .he:
                parts.append(noun.isEmpty ? "ערך קבצים" : "ערך \(noun)")
            case .ms:
                let verb = parts.isEmpty ? "Menyunting" : "menyunting"
                parts.append(noun.isEmpty ? "\(verb) fail" : "\(verb) \(noun)")
            case .en:
                let verb = parts.isEmpty ? "Edited" : "edited"
                parts.append(noun.isEmpty ? "\(verb) files" : "\(verb) \(noun)")
            }
        }

        if !parts.isEmpty {
            switch locale {
            case .zhHans, .zhHant: return parts.joined(separator: "、")
            case .ja: return parts.joined(separator: "・")
            case .ar: return parts.joined(separator: "، ")
            case .en, .tr, .vi, .ko, .ptBR, .ru, .es, .de, .fr, .id, .th, .it, .pl, .uk, .he, .ms: return parts.joined(separator: ", ")
            }
        }

        switch locale {
        case .zhHans: return "已完成 \(effectiveToolCount) 项操作"
        case .zhHant: return "已完成 \(effectiveToolCount) 項操作"
        case .ja: return "\(effectiveToolCount) 件の操作を完了"
        case .tr: return "\(effectiveToolCount) işlem tamamlandı"
        case .vi: return "Đã hoàn tất \(effectiveToolCount) thao tác"
        case .ko: return "\(effectiveToolCount)개 작업 완료"
        case .ptBR: return effectiveToolCount == 1 ? "1 ação concluída" : "\(effectiveToolCount) ações concluídas"
        case .ru: return "Выполнено \(effectiveToolCount) \(ruPlural(effectiveToolCount, one: "действие", few: "действия", many: "действий"))"
        case .es: return effectiveToolCount == 1 ? "1 acción completada" : "\(effectiveToolCount) acciones completadas"
        case .de: return effectiveToolCount == 1 ? "1 Aktion abgeschlossen" : "\(effectiveToolCount) Aktionen abgeschlossen"
        case .fr: return effectiveToolCount <= 1 ? "\(effectiveToolCount) action terminée" : "\(effectiveToolCount) actions terminées"
        case .id: return "Menyelesaikan \(effectiveToolCount) tindakan"
        case .th: return "เสร็จสิ้น \(effectiveToolCount) รายการ"
        case .it: return effectiveToolCount == 1 ? "1 azione completata" : "\(effectiveToolCount) azioni completate"
        case .pl: return "Wykonano \(effectiveToolCount) \(plPlural(effectiveToolCount, one: "akcję", few: "akcje", many: "akcji"))"
        case .ar: return "اكتملت \(effectiveToolCount) \(arPlural(effectiveToolCount, zero: "إجراءات", one: "إجراء", two: "إجراءين", few: "إجراءات", many: "إجراءً", other: "إجراء"))"
        case .uk: return "Виконано \(effectiveToolCount) \(ruPlural(effectiveToolCount, one: "дію", few: "дії", many: "дій"))"
        case .he: return effectiveToolCount == 1 ? "הושלמה פעולה 1" : "הושלמו \(effectiveToolCount) פעולות"
        case .ms: return "Selesai \(effectiveToolCount) tindakan"
        case .en: return effectiveToolCount == 1 ? "Completed 1 action" : "Completed \(effectiveToolCount) actions"
        }
    }

    static func resolvedKind(for item: ToolDetailItem) -> String {
        if let k = item.kind, !k.isEmpty { return k }
        let lower = item.name.lowercased()
        if lower == "run_command" || lower == "shell_command" || lower == "command" || lower == "command_status" {
            return "terminal"
        }
        if lower == "read_file" || lower == "view_file" || lower == "read_url_content" {
            return "read"
        }
        if lower == "edit_file" || lower == "write_file" || lower == "write_to_file" ||
            lower == "replace_file_content" || lower == "multi_replace_file_content" ||
            lower == "create_file" || lower == "delete_file" || lower == "code_action" {
            return "edit"
        }
        if lower == "list_dir" || lower == "list_directory" {
            return "list"
        }
        if lower.contains("search") || lower.contains("grep") || lower.contains("find") {
            return "search"
        }
        if lower.hasPrefix("mcp_") || lower == "call_mcp_tool" || lower == "mcp_tool" {
            return "mcp"
        }
        return "other"
    }

    /// Client-side safety fallback for legacy cached `ToolDetailItem` payloads where `summary`
    /// contained raw JSON like `{"EndLine":650,"Path":"/Users/.../StreamPayload.kt"}`.
    static func normalizedLegacyFields(for item: ToolDetailItem) -> (
        kind: String,
        prefix: String,
        title: String,
        fileUri: String?,
        fileName: String?,
        startLine: Int?,
        endLine: Int?,
        command: String?
    ) {
        let kind = resolvedKind(for: item)
        var prefix = item.prefix ?? ""
        var title = item.title ?? ""
        var fileUri = item.fileUri
        var fileName = item.fileName
        var startLine = item.startLine
        var endLine = item.endLine
        var command = item.command

        let rawSummary = item.summary.trimmingCharacters(in: .whitespacesAndNewlines)
        if rawSummary.hasPrefix("{"),
           let data = rawSummary.data(using: .utf8),
           let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
            if fileName == nil, let p = (obj["Path"] ?? obj["AbsolutePath"] ?? obj["TargetFile"] ?? obj["path"] ?? obj["DirectoryPath"]) as? String, !p.isEmpty {
                let clean = p.hasPrefix("file://") ? p : "file://" + p
                fileUri = fileUri ?? clean
                fileName = URL(fileURLWithPath: p.replacingOccurrences(of: "file://", with: "")).lastPathComponent
            }
            if startLine == nil, let s = obj["StartLine"] as? Int, s > 0 { startLine = s }
            if endLine == nil, let e = obj["EndLine"] as? Int, e > 0 { endLine = e }
            if command == nil, let c = (obj["CommandLine"] ?? obj["commandLine"] ?? obj["command"]) as? String, !c.isEmpty {
                command = c
            }
            if title.isEmpty, let ts = (obj["toolSummary"] ?? obj["Query"] ?? obj["query"] ?? obj["Pattern"]) as? String, !ts.isEmpty {
                title = ts
            }
        } else if title.isEmpty && fileName == nil && command == nil && !rawSummary.isEmpty {
            if kind == "terminal" {
                command = rawSummary
            } else if !rawSummary.hasPrefix("{") {
                title = rawSummary
            }
        }

        if prefix.isEmpty {
            let running = item.status.lowercased() == "running"
            switch kind {
            case "read", "list": prefix = running ? "Analyzing" : "Analyzed"
            case "edit": prefix = running ? "Editing" : "Edited"
            case "terminal": prefix = running ? "Running" : "Ran"
            case "search": prefix = running ? "Searching" : "Searched"
            default: break
            }
        }
        return (kind, prefix, title, fileUri, fileName, startLine, endLine, command)
    }

    static func lineRangeSuffix(start: Int?, end: Int?) -> String {
        let s = start ?? 0
        let e = end ?? 0
        if s > 0 && e > 0 && e != s { return "#L\(s)-\(e)" }
        if s > 0 { return "#L\(s)" }
        if e > 0 { return "#L1-\(e)" }
        return ""
    }

    static func formatShowEarlierSteps(_ hiddenCount: Int) -> String {
        let n = max(1, hiddenCount)
        switch DesktopToolLocale.current {
        case .zhHans: return "显示更早 \(n) 项"
        case .zhHant: return "顯示更早 \(n) 項"
        case .ja: return "前の \(n) 件を表示"
        case .ko: return "이전 \(n)개 표시"
        case .tr: return "Önceki \(n) adımı göster"
        case .vi: return "Hiển thị \(n) bước trước"
        case .ptBR: return "Mostrar \(n) etapas anteriores"
        case .ru: return "Показать ещё \(n)"
        case .es: return "Mostrar \(n) pasos anteriores"
        case .de: return "\(n) frühere Schritte anzeigen"
        case .fr: return "Afficher \(n) étapes précédentes"
        case .id: return "Tampilkan \(n) langkah sebelumnya"
        case .th: return "แสดงก่อนหน้าอีก \(n) รายการ"
        case .it: return "Mostra \(n) passaggi precedenti"
        case .pl: return "Pokaż wcześniejsze (\(n))"
        case .ar: return "عرض \(n) خطوات سابقة"
        case .uk: return "Показати ще \(n)"
        case .he: return "הצג \(n) שלבים קודמים"
        case .ms: return "Tunjuk \(n) langkah terdahulu"
        case .en: return n == 1 ? "Show 1 earlier step" : "Show \(n) earlier steps"
        }
    }
}

// MARK: - Chronological Timeline Entry (Interleaved Thinking + Tools)

enum DesktopTimelineEntry: Identifiable {
    case thinking(id: String, stepIndex: Int, text: String, duration: String?, isRunning: Bool)
    case tool(id: String, stepIndex: Int, detail: ToolDetailItem)
    case fallbackTool(id: String, name: String)

    var id: String {
        switch self {
        case .thinking(let id, _, _, _, _): return id
        case .tool(let id, _, _): return id
        case .fallbackTool(let id, _): return id
        }
    }

    static func build(
        thinking: String?,
        thinkingDuration: String?,
        thinkingBlocks: [ThinkingBlockItem]?,
        toolDetails: [ToolDetailItem]?,
        fallbackTools: [String]
    ) -> [DesktopTimelineEntry] {
        var entries: [(order: Int, subOrder: Int, entry: DesktopTimelineEntry)] = []

        if let blocks = thinkingBlocks, !blocks.isEmpty {
            for (i, blk) in blocks.enumerated() {
                let text = blk.text.trimmingCharacters(in: .whitespacesAndNewlines)
                guard !text.isEmpty else { continue }
                let isRunning = (blk.status ?? "").lowercased() == "running"
                entries.append((
                    order: blk.stepIndex,
                    subOrder: i * 2,
                    entry: .thinking(
                        id: "think-\(blk.stepIndex)-\(i)",
                        stepIndex: blk.stepIndex,
                        text: text,
                        duration: blk.duration,
                        isRunning: isRunning
                    )
                ))
            }
        } else if let legacyThink = thinking?.trimmingCharacters(in: .whitespacesAndNewlines), !legacyThink.isEmpty {
            entries.append((
                order: -1,
                subOrder: 0,
                entry: .thinking(
                    id: "think-legacy",
                    stepIndex: -1,
                    text: legacyThink,
                    duration: thinkingDuration,
                    isRunning: false
                )
            ))
        }

        if let details = toolDetails, !details.isEmpty {
            for (i, detail) in details.enumerated() {
                let stepIdx = detail.stepIndex ?? (10_000 + i)
                entries.append((
                    order: stepIdx,
                    subOrder: i * 2 + 1,
                    entry: .tool(
                        id: "tool-\(stepIdx)-\(i)",
                        stepIndex: stepIdx,
                        detail: detail
                    )
                ))
            }
        } else if !fallbackTools.isEmpty {
            for (i, name) in fallbackTools.enumerated() {
                entries.append((
                    order: 10_000 + i,
                    subOrder: i * 2 + 1,
                    entry: .fallbackTool(id: "fb-\(i)", name: name)
                ))
            }
        }

        entries.sort { lhs, rhs in
            if lhs.order != rhs.order { return lhs.order < rhs.order }
            return lhs.subOrder < rhs.subOrder
        }
        return entries.map(\.entry)
    }
}

// MARK: - Shared Desktop-Parity Expanded Timeline List

/// Subtle fade + 6pt upward glide applied strictly once when a live row arrives during an active session.
/// Historical rows present on mount or prepended older rows pass `animate = false` so they never flash or replay.
struct LiveRowEntranceModifier: ViewModifier {
    let animate: Bool
    @State private var appeared: Bool

    init(animate: Bool) {
        self.animate = animate
        self._appeared = State(initialValue: !animate)
    }

    func body(content: Content) -> some View {
        content
            .opacity(appeared ? 1 : 0)
            .offset(y: appeared ? 0 : 6)
            .onAppear {
                guard animate, !appeared else { return }
                withAnimation(.easeOut(duration: 0.24)) {
                    appeared = true
                }
            }
    }
}

/// One-shot bottom-up spring entrance for a user message just submitted from the composer
/// or dispatched immediately from the queue. Anchored at `.bottomTrailing` with compositor-only
/// transforms (`opacity`, `scaleEffect`, `offset`) so it feels launched from the input bar
/// without cross-container coordinate drift during keyboard dismissal.
struct UserSendEntranceModifier: ViewModifier {
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    let animate: Bool
    let onConsume: () -> Void
    @State private var appeared: Bool

    init(animate: Bool, onConsume: @escaping () -> Void) {
        self.animate = animate
        self.onConsume = onConsume
        self._appeared = State(initialValue: !animate)
    }

    func body(content: Content) -> some View {
        let offsetY: CGFloat = (!appeared && !reduceMotion) ? 22 : 0
        let scale: CGFloat = (!appeared && !reduceMotion) ? 0.94 : 1.0
        content
            .opacity(appeared ? 1 : 0)
            .scaleEffect(scale, anchor: .bottomTrailing)
            .offset(y: offsetY)
            .onAppear {
                guard animate else {
                    if !appeared { appeared = true }
                    return
                }
                onConsume()
                guard !appeared else { return }
                if reduceMotion {
                    withAnimation(.easeOut(duration: 0.14)) {
                        appeared = true
                    }
                } else {
                    withAnimation(.spring(response: 0.28, dampingFraction: 0.86, blendDuration: 0)) {
                        appeared = true
                    }
                }
            }
            .onChange(of: animate) { _, shouldAnimate in
                if !shouldAnimate && !appeared {
                    appeared = true
                }
            }
    }
}

public struct DesktopToolTimelineListView: View {
    private static let initialVisibleEntries = 80
    private static let visibleStepIncrement = 80

    public let thinking: String?
    public let thinkingDuration: String?
    public let thinkingBlocks: [ThinkingBlockItem]?
    public let toolDetails: [ToolDetailItem]?
    public let fallbackTools: [String]
    public let isParentExpanded: Bool
    public let scrollAnchorID: String?

    @State private var initialEntryIds: Set<String>? = nil
    @State private var visibleEntryLimit: Int = DesktopToolTimelineListView.initialVisibleEntries
    @State private var translatedToolTitles: [String: String] = [:]
    @State private var inFlightToolTitles: Set<String> = []
    @State private var toolTranslateTask: Task<Void, Never>? = nil

    public init(
        thinking: String? = nil,
        thinkingDuration: String? = nil,
        thinkingBlocks: [ThinkingBlockItem]? = nil,
        toolDetails: [ToolDetailItem]? = nil,
        fallbackTools: [String] = [],
        isParentExpanded: Bool = true,
        scrollAnchorID: String? = nil
    ) {
        self.thinking = thinking
        self.thinkingDuration = thinkingDuration
        self.thinkingBlocks = thinkingBlocks
        self.toolDetails = toolDetails
        self.fallbackTools = fallbackTools
        self.isParentExpanded = isParentExpanded
        self.scrollAnchorID = scrollAnchorID
    }

    private var entries: [DesktopTimelineEntry] {
        DesktopTimelineEntry.build(
            thinking: thinking,
            thinkingDuration: thinkingDuration,
            thinkingBlocks: thinkingBlocks,
            toolDetails: toolDetails,
            fallbackTools: fallbackTools
        )
    }

    private func visibleSlice(of allEntries: [DesktopTimelineEntry]) -> ArraySlice<DesktopTimelineEntry> {
        if allEntries.count <= visibleEntryLimit {
            return allEntries[...]
        }
        return allEntries.suffix(visibleEntryLimit)
    }

    private var visibleToolDetails: [ToolDetailItem] {
        let allEntries = entries
        let slice = visibleSlice(of: allEntries)
        var out: [ToolDetailItem] = []
        out.reserveCapacity(slice.count)
        for entry in slice {
            if case .tool(_, _, let detail) = entry {
                out.append(detail)
            }
        }
        return out
    }

    private var isThinkingOnly: Bool {
        let hasTools = !(toolDetails?.isEmpty ?? true) || !fallbackTools.isEmpty
        return !hasTools
    }

    private var toolTitlesSignature: String {
        let details = visibleToolDetails
        guard !details.isEmpty else { return "" }
        return details.compactMap { item -> String? in
            let norm = DesktopToolSummaryFormatter.normalizedLegacyFields(for: item)
            guard norm.fileName == nil, !norm.title.isEmpty else { return nil }
            return norm.title
        }.joined(separator: "\u{1F}")
    }

    public var body: some View {
        let allEntries = entries
        let visibleEntries = visibleSlice(of: allEntries)
        let hiddenCount = max(0, allEntries.count - visibleEntries.count)

        VStack(alignment: .leading, spacing: 2) {
            if hiddenCount > 0 {
                Button {
                    let nextLimit = visibleEntryLimit + Self.visibleStepIncrement
                    let newlyRevealedStart = max(0, allEntries.count - nextLimit)
                    let prevStart = max(0, allEntries.count - visibleEntryLimit)
                    if newlyRevealedStart < prevStart {
                        let revealedIds = allEntries[newlyRevealedStart..<prevStart].map(\.id)
                        if initialEntryIds == nil {
                            initialEntryIds = Set(visibleEntries.map(\.id))
                        }
                        initialEntryIds?.formUnion(revealedIds)
                    }
                    visibleEntryLimit = nextLimit
                } label: {
                    HStack(spacing: 5) {
                        Image(systemName: "arrow.up.circle")
                            .font(.system(size: 11, weight: .medium))
                        Text(DesktopToolSummaryFormatter.formatShowEarlierSteps(hiddenCount))
                            .font(.system(size: 11.5, weight: .medium))
                    }
                    .foregroundColor(.secondary)
                    .padding(.horizontal, 10)
                    .padding(.vertical, 5)
                    .background(
                        Capsule()
                            .fill(Color.primary.opacity(0.06))
                    )
                }
                .buttonStyle(.plain)
                .padding(.vertical, 4)
            }

            ForEach(visibleEntries) { entry in
                let isLiveNewEntry = (initialEntryIds != nil) && !(initialEntryIds?.contains(entry.id) ?? true)
                Group {
                    switch entry {
                    case .thinking(let entryID, _, let text, let duration, let isRunning):
                        DesktopThinkingStepRowView(
                            text: text,
                            duration: duration,
                            isRunning: isRunning,
                            initiallyExpanded: isThinkingOnly,
                            isParentExpanded: isParentExpanded,
                            stickyID: "\(scrollAnchorID ?? "timeline")::\(entryID)",
                            scrollAnchorID: scrollAnchorID
                        )
                    case .tool(let entryID, _, let detail):
                        DesktopToolStepRowView(
                            detail: detail,
                            isParentExpanded: isParentExpanded,
                            translatedHeaderTitle: translatedTitle(for: detail),
                            stickyID: "\(scrollAnchorID ?? "timeline")::\(entryID)",
                            scrollAnchorID: scrollAnchorID
                        )
                    case .fallbackTool(_, let name):
                        HStack(spacing: 6) {
                            Text(ToolLocalization.localizedName(for: name))
                                .font(.system(size: 12.5))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                            Spacer(minLength: 0)
                        }
                        .padding(.vertical, 4)
                        .padding(.horizontal, 4)
                    }
                }
                .modifier(LiveRowEntranceModifier(animate: isLiveNewEntry))
            }
        }
        .padding(.leading, 12)
        .frame(maxWidth: .infinity, alignment: .topLeading)
        .onAppear {
            if initialEntryIds == nil {
                initialEntryIds = Set(visibleEntries.map(\.id))
            }
            triggerToolTitlesTranslationIfNeeded()
        }
        .onDisappear {
            toolTranslateTask?.cancel()
            toolTranslateTask = nil
        }
        .onChange(of: isParentExpanded) { _, expanded in
            if expanded {
                triggerToolTitlesTranslationIfNeeded()
            } else {
                toolTranslateTask?.cancel()
            }
        }
        .onChange(of: visibleEntryLimit) { _, _ in
            if isParentExpanded {
                triggerToolTitlesTranslationIfNeeded()
            }
        }
        .onChange(of: toolTitlesSignature) { _, _ in
            if isParentExpanded {
                triggerToolTitlesTranslationIfNeeded()
            }
        }
        .onChange(of: AIAssistManager.shared.prefs.stepDetailTranslateEnabled) { _, enabled in
            if enabled && isParentExpanded {
                triggerToolTitlesTranslationIfNeeded()
            } else if !enabled {
                toolTranslateTask?.cancel()
            }
        }
    }

    private func translatedTitle(for detail: ToolDetailItem) -> String? {
        let assist = AIAssistManager.shared
        guard assist.isStepDetailTranslateActive else { return nil }
        let norm = DesktopToolSummaryFormatter.normalizedLegacyFields(for: detail)
        guard norm.fileName == nil, !norm.title.isEmpty else { return nil }
        let key = norm.title.trimmingCharacters(in: .whitespacesAndNewlines)
        if let local = translatedToolTitles[key] {
            return local
        }
        return assist.cachedStepDetailTranslation(kind: "tool_title", text: key)
    }

    private func triggerToolTitlesTranslationIfNeeded() {
        let assist = AIAssistManager.shared
        let details = visibleToolDetails
        guard isParentExpanded,
              assist.isStepDetailTranslateActive,
              !details.isEmpty else {
            return
        }

        var uniqueTitles: [String] = []
        var seen = Set<String>()
        for item in details {
            let norm = DesktopToolSummaryFormatter.normalizedLegacyFields(for: item)
            guard norm.fileName == nil else { continue }
            let clean = norm.title.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !clean.isEmpty,
                  AIAssistManager.needsStepDetailTranslation(clean),
                  assist.cachedStepDetailTranslation(kind: "tool_title", text: clean) == nil,
                  translatedToolTitles[clean] == nil,
                  !inFlightToolTitles.contains(clean),
                  seen.insert(clean).inserted else {
                continue
            }
            uniqueTitles.append(clean)
        }
        guard !uniqueTitles.isEmpty else { return }

        toolTranslateTask?.cancel()
        toolTranslateTask = Task { @MainActor in
            // 轻微防抖 280ms 合并同一轮连续刷新的多个工具摘要，绝不取消已发出的 HTTP 请求
            try? await Task.sleep(nanoseconds: 280_000_000)
            guard !Task.isCancelled, isParentExpanded else { return }
            let toTranslate = uniqueTitles.filter {
                translatedToolTitles[$0] == nil &&
                !inFlightToolTitles.contains($0) &&
                assist.cachedStepDetailTranslation(kind: "tool_title", text: $0) == nil
            }
            guard !toTranslate.isEmpty else { return }
            inFlightToolTitles.formUnion(toTranslate)
            let batch = toTranslate.enumerated().map { idx, t in
                (id: "tt_\(idx)", kind: "tool_title", text: t)
            }
            Task { @MainActor in
                defer { inFlightToolTitles.subtract(toTranslate) }
                let map = await assist.translateStepDetailsOnDemand(
                    items: batch,
                    force: false,
                    sourceModule: "ios.tool_title_expand"
                )
                guard !map.isEmpty else { return }
                for (idx, orig) in toTranslate.enumerated() {
                    if let tr = map["tt_\(idx)"] {
                        translatedToolTitles[orig] = tr
                    }
                }
            }
        }
    }
}

// MARK: - Borderless Thinking Step Row (Matches Desktop `rTc`, with Lazy On-Expand Translation)

private struct DesktopThinkingStepRowView: View {
    let text: String
    let duration: String?
    let isRunning: Bool
    let isParentExpanded: Bool
    let stickyID: String
    let scrollAnchorID: String?
    @State private var isExpanded: Bool
    @State private var translatedByParagraph: [String: String] = [:]
    @State private var activeTranslateOps: Int = 0
    @State private var showOriginal: Bool = false
    @State private var sealedTasks: [UUID: Task<Void, Never>] = [:]
    @State private var inFlightSealed: Set<String> = []
    @State private var tailDebounceTask: Task<Void, Never>? = nil

    init(
        text: String,
        duration: String?,
        isRunning: Bool,
        initiallyExpanded: Bool = false,
        isParentExpanded: Bool = true,
        stickyID: String = UUID().uuidString,
        scrollAnchorID: String? = nil
    ) {
        self.text = text
        self.duration = duration
        self.isRunning = isRunning
        self.isParentExpanded = isParentExpanded
        self.stickyID = stickyID
        self.scrollAnchorID = scrollAnchorID
        self._isExpanded = State(initialValue: initiallyExpanded)
    }

    private var titleText: String {
        DesktopToolSummaryFormatter.thinkingTitle(duration: duration, isRunning: isRunning)
    }

    private var isTranslating: Bool {
        activeTranslateOps > 0
    }

    private var paragraphs: [String] {
        text.components(separatedBy: "\n\n")
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
    }

    /// Zero UI chrome when stepDetailTranslateEnabled is OFF, Demo Mode, unpaired, or English device.
    private var canOfferTranslation: Bool {
        let assist = AIAssistManager.shared
        return assist.isStepDetailTranslateActive
            && AIAssistManager.needsStepDetailTranslation(text)
    }

    private var hasAnyTranslation: Bool {
        let assist = AIAssistManager.shared
        guard assist.isStepDetailTranslateActive else { return false }
        return paragraphs.contains { p in
            translatedByParagraph[p] != nil || assist.cachedStepDetailTranslation(kind: "thought", text: p) != nil
        }
    }

    private var displayedText: String {
        let assist = AIAssistManager.shared
        guard assist.isStepDetailTranslateActive, !showOriginal else { return text }
        let parts = paragraphs
        guard !parts.isEmpty else { return text }
        var anyTranslated = false
        let mapped = parts.map { p -> String in
            if let tr = translatedByParagraph[p] ?? assist.cachedStepDetailTranslation(kind: "thought", text: p) {
                anyTranslated = true
                return tr
            }
            return p
        }
        return anyTranslated ? mapped.joined(separator: "\n\n") : text
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 6) {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    isExpanded.toggle()
                } label: {
                    HStack(spacing: 5) {
                        Text(titleText)
                            .font(.system(size: 12.5, weight: .regular))
                            .foregroundColor(.secondary)
                            .pulsingOpacity(isActive: isRunning, minOpacity: 0.55, period: 2.4)
                            .lineLimit(1)

                        AccordionChevronImage(isExpanded: isExpanded, size: 9.5, weight: .medium)
                            .foregroundColor(.secondary.opacity(0.65))
                            .animation(.snappy(duration: 0.22, extraBounce: 0), value: isExpanded)

                        Spacer(minLength: 0)
                    }
                    .padding(.vertical, 4)
                    .padding(.horizontal, 4)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)

                if isExpanded && canOfferTranslation {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        if hasAnyTranslation {
                            withAnimation(.easeInOut(duration: 0.16)) {
                                showOriginal.toggle()
                            }
                        } else if !isTranslating {
                            scheduleTranslation(forceManual: true, immediate: true)
                        }
                    } label: {
                        HStack(spacing: 3.5) {
                            if isTranslating {
                                ProgressView()
                                    .controlSize(.mini)
                                    .scaleEffect(0.72)
                                Text(String(localized: "翻译中"))
                                    .font(.system(size: 10.5, weight: .medium))
                            } else if hasAnyTranslation {
                                Image(systemName: "character.bubble.fill")
                                    .font(.system(size: 9.5))
                                Text(showOriginal ? String(localized: "看译文") : String(localized: "原文"))
                                    .font(.system(size: 10.5, weight: .medium))
                            } else {
                                Image(systemName: "character.bubble")
                                    .font(.system(size: 9.5))
                                Text(String(localized: "翻译"))
                                    .font(.system(size: 10.5, weight: .medium))
                            }
                        }
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .foregroundColor(hasAnyTranslation && !showOriginal ? .indigo : .secondary)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 2.5)
                        .background(
                            Capsule()
                                .fill(hasAnyTranslation && !showOriginal ? Color.indigo.opacity(0.12) : Color(uiColor: .tertiarySystemFill))
                        )
                    }
                    .buttonStyle(.plain)
                    .padding(.trailing, 4)
                }
            }

            AccordionRevealContainer(isExpanded: isExpanded, topSpacing: 2) {
                HStack(alignment: .top, spacing: 8) {
                    Rectangle()
                        .fill(Color.secondary.opacity(0.24))
                        .frame(width: 1.5)
                        .padding(.vertical, 2)

                    MarkdownContentView(content: displayedText, isStreaming: isRunning)
                        .environment(\.markdownFontScaleMultiplier, 0.82)
                        .environment(\.markdownBlockSpacing, 6)
                        .foregroundStyle(.secondary)
                        .textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .contextMenu {
                            if hasAnyTranslation {
                                Button {
                                    showOriginal.toggle()
                                } label: {
                                    Label(
                                        showOriginal ? String(localized: "查看译文") : String(localized: "查看原文"),
                                        systemImage: "character.bubble"
                                    )
                                }
                            }
                        }
                }
                .padding(.leading, 6)
                .padding(.trailing, 4)
                .padding(.bottom, 6)
            }
        }
        .chatStickyCollapsible(
            id: stickyID,
            title: titleText,
            scrollAnchorID: scrollAnchorID,
            depth: 1,
            isExpanded: isParentExpanded && isExpanded,
            onCollapse: {
                isExpanded = false
            }
        )
        .onAppear {
            if isParentExpanded && isExpanded {
                scheduleTranslation(forceManual: false, immediate: !isRunning)
            }
        }
        .onDisappear {
            cancelAllTranslationTasks()
        }
        .onChange(of: isExpanded) { _, expanded in
            if expanded && isParentExpanded {
                scheduleTranslation(forceManual: false, immediate: !isRunning)
            } else if !expanded {
                cancelAllTranslationTasks()
            }
        }
        .onChange(of: isParentExpanded) { _, parentExpanded in
            if parentExpanded && isExpanded {
                scheduleTranslation(forceManual: false, immediate: !isRunning)
            } else if !parentExpanded {
                cancelAllTranslationTasks()
            }
        }
        .onChange(of: isRunning) { wasRunning, nowRunning in
            // 思考流式输出刚结束时，将最后一段一次性补齐翻译
            if wasRunning && !nowRunning && isParentExpanded && isExpanded {
                scheduleTranslation(forceManual: false, immediate: true)
            }
        }
        .onChange(of: text) { _, _ in
            guard isParentExpanded && isExpanded else { return }
            // 流式过程中：已封口段落独立 Task 不被打断，末尾段独立 1.8s 防抖，彻底消除取消风暴
            scheduleTranslation(forceManual: false, immediate: !isRunning)
        }
        .onChange(of: AIAssistManager.shared.prefs.stepDetailTranslateEnabled) { _, enabled in
            if enabled && isParentExpanded && isExpanded {
                scheduleTranslation(forceManual: false, immediate: !isRunning)
            } else if !enabled {
                cancelAllTranslationTasks()
            }
        }
    }

    private func cancelAllTranslationTasks() {
        tailDebounceTask?.cancel()
        tailDebounceTask = nil
        for task in sealedTasks.values {
            task.cancel()
        }
        sealedTasks.removeAll()
        inFlightSealed.removeAll()
        activeTranslateOps = 0
    }

    private func launchSealedBatch(_ batch: [String], forceManual: Bool) {
        guard !batch.isEmpty else { return }
        let assist = AIAssistManager.shared
        let taskID = UUID()
        for p in batch {
            inFlightSealed.insert(p)
        }
        activeTranslateOps += 1
        sealedTasks[taskID] = Task { @MainActor in
            defer {
                for p in batch {
                    inFlightSealed.remove(p)
                }
                sealedTasks.removeValue(forKey: taskID)
                activeTranslateOps = max(0, activeTranslateOps - 1)
            }
            let items = batch.enumerated().map { idx, p in
                (id: "sp_\(idx)", kind: "thought", text: p)
            }
            let res = await assist.translateStepDetailsOnDemand(
                items: items,
                force: forceManual,
                sourceModule: forceManual ? "ios.thought_manual" : "ios.thought_expand"
            )
            guard !Task.isCancelled else { return }
            if !res.isEmpty {
                if forceManual { showOriginal = false }
                for (idx, p) in batch.enumerated() {
                    if let tr = res["sp_\(idx)"] {
                        translatedByParagraph[p] = tr
                    }
                }
            }
        }
    }

    private func scheduleTranslation(forceManual: Bool, immediate: Bool) {
        let assist = AIAssistManager.shared
        guard assist.isStepDetailTranslateActive else { return }

        let allParas = paragraphs
        guard !allParas.isEmpty else { return }

        // 1. 流式思考进行中：已遇到 `\n\n` 封口的段落独立发起翻译，绝不被后续流式 delta 取消打断。
        if isRunning && !forceManual {
            let sealedParas = Array(allParas.dropLast())
            let uncachedSealed = sealedParas.filter { p in
                AIAssistManager.needsStepDetailTranslation(p)
                    && translatedByParagraph[p] == nil
                    && !inFlightSealed.contains(p)
                    && assist.cachedStepDetailTranslation(kind: "thought", text: p) == nil
            }
            if !uncachedSealed.isEmpty {
                launchSealedBatch(uncachedSealed, forceManual: false)
            }

            // 仅对正在流式追加的末尾段落做独立的 2.8s 静默防抖，不影响已封口段落的在途请求
            tailDebounceTask?.cancel()
            tailDebounceTask = Task { @MainActor in
                try? await Task.sleep(nanoseconds: 2_800_000_000)
                guard !Task.isCancelled, isParentExpanded, isExpanded, assist.isStepDetailTranslateActive else { return }
                let latestParas = paragraphs
                let uncachedTail = latestParas.filter { p in
                    AIAssistManager.needsStepDetailTranslation(p)
                        && translatedByParagraph[p] == nil
                        && !inFlightSealed.contains(p)
                        && assist.cachedStepDetailTranslation(kind: "thought", text: p) == nil
                }
                guard !uncachedTail.isEmpty else { return }
                activeTranslateOps += 1
                defer { activeTranslateOps = max(0, activeTranslateOps - 1) }
                let items = uncachedTail.enumerated().map { idx, p in
                    (id: "tp_\(idx)", kind: "thought", text: p)
                }
                let res = await assist.translateStepDetailsOnDemand(
                    items: items,
                    force: false,
                    sourceModule: "ios.thought_expand"
                )
                guard !Task.isCancelled else { return }
                for (idx, p) in uncachedTail.enumerated() {
                    if let tr = res["tp_\(idx)"] {
                        translatedByParagraph[p] = tr
                    }
                }
            }
            return
        }

        // 2. 非流式或手动重试：取消残留尾部防抖，将尚未翻译的段落批量补齐
        tailDebounceTask?.cancel()
        tailDebounceTask = Task { @MainActor in
            if !immediate {
                try? await Task.sleep(nanoseconds: 250_000_000)
                guard !Task.isCancelled, isParentExpanded, isExpanded, assist.isStepDetailTranslateActive else { return }
            }
            let latestParas = paragraphs
            let uncached = latestParas.filter { p in
                AIAssistManager.needsStepDetailTranslation(p)
                    && translatedByParagraph[p] == nil
                    && !inFlightSealed.contains(p)
                    && assist.cachedStepDetailTranslation(kind: "thought", text: p) == nil
            }
            guard !uncached.isEmpty else { return }
            activeTranslateOps += 1
            defer { activeTranslateOps = max(0, activeTranslateOps - 1) }
            let items = uncached.enumerated().map { idx, p in
                (id: "p_\(idx)", kind: "thought", text: p)
            }
            let res = await assist.translateStepDetailsOnDemand(
                items: items,
                force: forceManual,
                sourceModule: forceManual ? "ios.thought_manual" : "ios.thought_expand"
            )
            guard !Task.isCancelled else { return }
            if !res.isEmpty {
                showOriginal = false
                for (idx, p) in uncached.enumerated() {
                    if let tr = res["p_\(idx)"] {
                        translatedByParagraph[p] = tr
                    }
                }
            }
        }
    }
}

// MARK: - Borderless Desktop-Parity Tool Step Row (Matches Desktop `n4` + `q4` + `P7c`/`T7c`)

private struct DesktopToolStepRowView: View {
    @Environment(\.openURL) private var openURL
    let detail: ToolDetailItem
    var isParentExpanded: Bool = true
    var translatedHeaderTitle: String? = nil
    var stickyID: String = ""
    var scrollAnchorID: String? = nil
    @State private var isExpanded: Bool = false
    @State private var translatedBodyByParagraph: [String: String] = [:]
    @State private var isTranslatingBody: Bool = false
    @State private var showOriginalBody: Bool = false
    @State private var bodyTranslateTask: Task<Void, Never>? = nil

    private var norm: (
        kind: String,
        prefix: String,
        title: String,
        fileUri: String?,
        fileName: String?,
        startLine: Int?,
        endLine: Int?,
        command: String?
    ) {
        DesktopToolSummaryFormatter.normalizedLegacyFields(for: detail)
    }

    private var isRunning: Bool {
        detail.status.lowercased() == "running"
    }

    private var isError: Bool {
        let st = detail.status.lowercased()
        if st.contains("err") || st.contains("fail") { return true }
        if let ec = detail.exitCode, ec != 0 { return true }
        return false
    }

    private var hasTerminalCard: Bool {
        let cmd = norm.command?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let out = detail.output?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return !cmd.isEmpty || !out.isEmpty || (detail.numLinesAbove ?? 0) > 0
    }

    private var hasMarkdownBody: Bool {
        !(detail.markdown?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true)
    }

    private var hasErrorBody: Bool {
        !(detail.errorText?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true)
    }

    private var isExpandable: Bool {
        hasTerminalCard || hasMarkdownBody || hasErrorBody
    }

    private var stickyTitleText: String {
        let n = norm
        let prefixLabel = DesktopToolSummaryFormatter.localizedPrefix(n.prefix)
        let main: String
        if let fileName = n.fileName, !fileName.isEmpty {
            main = fileName + DesktopToolSummaryFormatter.lineRangeSuffix(start: n.startLine, end: n.endLine)
        } else if !n.title.isEmpty {
            main = translatedHeaderTitle ?? n.title
        } else if let cmd = n.command, !cmd.isEmpty {
            main = cmd
        } else {
            main = ToolLocalization.localizedName(for: detail.name)
        }
        return prefixLabel.isEmpty ? main : "\(prefixLabel) \(main)"
    }

    private var openableFileURL: URL? {
        guard !isExpandable, let raw = norm.fileUri?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty else {
            return nil
        }
        if let u = URL(string: raw), u.scheme != nil {
            return u
        }
        if raw.hasPrefix("/") {
            return URL(fileURLWithPath: raw)
        }
        return nil
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if isExpandable {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    isExpanded.toggle()
                } label: {
                    headerLine
                }
                .buttonStyle(.plain)

                AccordionRevealContainer(isExpanded: isExpanded, topSpacing: 4) {
                    VStack(alignment: .leading, spacing: 6) {
                        if hasTerminalCard {
                            DesktopTerminalCardView(
                                command: norm.command ?? "",
                                cwd: detail.cwd,
                                output: detail.output,
                                numLinesAbove: detail.numLinesAbove ?? 0,
                                exitCode: detail.exitCode
                            )
                        }
                        if let md = detail.markdown?.trimmingCharacters(in: .whitespacesAndNewlines), !md.isEmpty {
                            let assist = AIAssistManager.shared
                            let mdParas = markdownParagraphs(md)
                            let hasBodyTr = assist.isStepDetailTranslateActive && mdParas.contains { p in
                                translatedBodyByParagraph[p] != nil || assist.cachedStepDetailTranslation(kind: "tool_body", text: p) != nil
                            }
                            let resolvedMd: String = {
                                guard assist.isStepDetailTranslateActive, !showOriginalBody, !mdParas.isEmpty else { return md }
                                var anyTr = false
                                let mapped = mdParas.map { p -> String in
                                    if let tr = translatedBodyByParagraph[p] ?? assist.cachedStepDetailTranslation(kind: "tool_body", text: p) {
                                        anyTr = true
                                        return tr
                                    }
                                    return p
                                }
                                return anyTr ? mapped.joined(separator: "\n\n") : md
                            }()

                            MarkdownContentView(content: resolvedMd)
                                .environment(\.markdownFontScaleMultiplier, 0.84)
                                .environment(\.markdownBlockSpacing, 6)
                                .foregroundStyle(.secondary)
                                .textSelection(.enabled)
                                .padding(.leading, 8)
                                .padding(.vertical, 4)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .contextMenu {
                                    if hasBodyTr {
                                        Button {
                                            showOriginalBody.toggle()
                                        } label: {
                                            Label(
                                                showOriginalBody ? String(localized: "查看译文") : String(localized: "查看原文"),
                                                systemImage: "character.bubble"
                                            )
                                        }
                                    }
                                }
                        }
                        if let err = detail.errorText?.trimmingCharacters(in: .whitespacesAndNewlines), !err.isEmpty {
                            HStack(alignment: .top, spacing: 6) {
                                Image(systemName: "exclamationmark.circle.fill")
                                    .font(.system(size: 12))
                                    .foregroundColor(.red)
                                    .padding(.top, 1)
                                Text(err)
                                    .font(.system(size: 11.5))
                                    .foregroundColor(.red.opacity(0.9))
                                    .fixedSize(horizontal: false, vertical: true)
                                    .textSelection(.enabled)
                            }
                            .padding(.horizontal, 10)
                            .padding(.vertical, 7)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(Color.red.opacity(0.08))
                            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                        }
                    }
                    .padding(.bottom, 4)
                }
            } else if let url = openableFileURL {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    openURL(url)
                } label: {
                    headerLine
                }
                .buttonStyle(.plain)
            } else {
                headerLine
            }
        }
        .chatStickyCollapsible(
            id: stickyID.isEmpty ? "tool-\(detail.stepIndex ?? 0)-\(detail.name)" : stickyID,
            title: stickyTitleText,
            scrollAnchorID: scrollAnchorID,
            depth: 1,
            isExpanded: isParentExpanded && isExpandable && isExpanded,
            onCollapse: {
                isExpanded = false
            }
        )
        .onAppear {
            if isExpanded, isParentExpanded, AIAssistManager.shared.isStepDetailTranslateActive,
               let md = detail.markdown?.trimmingCharacters(in: .whitespacesAndNewlines), !md.isEmpty {
                translateMarkdownBody(md, force: false)
            }
        }
        .onDisappear {
            bodyTranslateTask?.cancel()
            bodyTranslateTask = nil
            isTranslatingBody = false
        }
        .onChange(of: isExpanded) { _, expanded in
            if expanded, isParentExpanded, AIAssistManager.shared.isStepDetailTranslateActive,
               let md = detail.markdown?.trimmingCharacters(in: .whitespacesAndNewlines), !md.isEmpty {
                translateMarkdownBody(md, force: false)
            } else if !expanded {
                bodyTranslateTask?.cancel()
                bodyTranslateTask = nil
                isTranslatingBody = false
            }
        }
        .onChange(of: isParentExpanded) { _, parentExpanded in
            if parentExpanded, isExpanded, AIAssistManager.shared.isStepDetailTranslateActive,
               let md = detail.markdown?.trimmingCharacters(in: .whitespacesAndNewlines), !md.isEmpty {
                translateMarkdownBody(md, force: false)
            } else if !parentExpanded {
                bodyTranslateTask?.cancel()
                bodyTranslateTask = nil
                isTranslatingBody = false
            }
        }
        .onChange(of: detail.markdown) { _, newMd in
            guard isExpanded, isParentExpanded, AIAssistManager.shared.isStepDetailTranslateActive,
                  let md = newMd?.trimmingCharacters(in: .whitespacesAndNewlines), !md.isEmpty else {
                return
            }
            translateMarkdownBody(md, force: false)
        }
        .onChange(of: detail.status) { _, _ in
            guard !isRunning, isExpanded, isParentExpanded, AIAssistManager.shared.isStepDetailTranslateActive,
                  let md = detail.markdown?.trimmingCharacters(in: .whitespacesAndNewlines), !md.isEmpty else {
                return
            }
            translateMarkdownBody(md, force: false)
        }
        .onChange(of: AIAssistManager.shared.prefs.stepDetailTranslateEnabled) { _, enabled in
            if enabled, isExpanded, isParentExpanded,
               let md = detail.markdown?.trimmingCharacters(in: .whitespacesAndNewlines), !md.isEmpty {
                translateMarkdownBody(md, force: false)
            } else if !enabled {
                bodyTranslateTask?.cancel()
                bodyTranslateTask = nil
                isTranslatingBody = false
            }
        }
    }

    private func markdownParagraphs(_ md: String) -> [String] {
        md.components(separatedBy: "\n\n")
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
    }

    private func translateMarkdownBody(_ md: String, force: Bool) {
        let assist = AIAssistManager.shared
        guard assist.isStepDetailTranslateActive else { return }
        let parts = markdownParagraphs(md)
        let uncached = parts.filter { p in
            AIAssistManager.needsStepDetailTranslation(p)
                && translatedBodyByParagraph[p] == nil
                && assist.cachedStepDetailTranslation(kind: "tool_body", text: p) == nil
        }
        guard !uncached.isEmpty else { return }

        bodyTranslateTask?.cancel()
        let shouldDebounce = isRunning && !force
        if !shouldDebounce {
            isTranslatingBody = true
        }
        bodyTranslateTask = Task { @MainActor in
            if shouldDebounce {
                try? await Task.sleep(nanoseconds: 1_500_000_000)
                guard !Task.isCancelled, isExpanded, isParentExpanded, assist.isStepDetailTranslateActive else { return }
                isTranslatingBody = true
            }
            let items = uncached.enumerated().map { idx, p in
                (id: "md_\(idx)", kind: "tool_body", text: p)
            }
            let res = await assist.translateStepDetailsOnDemand(items: items, force: force)
            guard !Task.isCancelled else { return }
            isTranslatingBody = false
            if !res.isEmpty {
                showOriginalBody = false
                for (idx, p) in uncached.enumerated() {
                    if let tr = res["md_\(idx)"] {
                        translatedBodyByParagraph[p] = tr
                    }
                }
            }
        }
    }

    @ViewBuilder
    private var headerLine: some View {
        let n = norm
        let prefixLabel = DesktopToolSummaryFormatter.localizedPrefix(n.prefix)

        HStack(spacing: 5) {
            if !prefixLabel.isEmpty {
                Text(prefixLabel)
                    .font(.system(size: 12.5, weight: .regular))
                    .foregroundColor(.secondary)
                    .fixedSize()
            }

            if let fileName = n.fileName, !fileName.isEmpty {
                HStack(spacing: 3.5) {
                    Image(systemName: n.kind == "list" ? "folder" : "doc.text")
                        .font(.system(size: 11, weight: .regular))
                        .foregroundColor(.secondary.opacity(0.85))
                    Text(fileName + DesktopToolSummaryFormatter.lineRangeSuffix(start: n.startLine, end: n.endLine))
                        .font(.system(size: 12.5, weight: .medium))
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }

                if detail.hasDiffStats == true || (detail.additions ?? 0) > 0 || (detail.deletions ?? 0) > 0 {
                    HStack(spacing: 3) {
                        Text("+\(detail.additions ?? 0)")
                            .foregroundColor(Color(red: 0.16, green: 0.72, blue: 0.36))
                        Text("-\(detail.deletions ?? 0)")
                            .foregroundColor(Color(red: 0.90, green: 0.28, blue: 0.28))
                    }
                    .font(.system(size: 11.5, weight: .medium, design: .monospaced))
                    .fixedSize()
                    .environment(\.layoutDirection, .leftToRight)
                }
            } else if !n.title.isEmpty {
                Text(translatedHeaderTitle ?? n.title)
                    .font(.system(size: 12.5, weight: .regular))
                    .foregroundColor(.secondary)
                    .lineLimit(1)
                    .truncationMode(.tail)
            } else if let cmd = n.command, !cmd.isEmpty {
                Text(cmd)
                    .font(.system(size: 11.5, weight: .regular, design: .monospaced))
                    .foregroundColor(.secondary)
                    .lineLimit(1)
                    .truncationMode(.tail)
                    .environment(\.layoutDirection, .leftToRight)
            } else if prefixLabel.isEmpty {
                Text(ToolLocalization.localizedName(for: detail.name))
                    .font(.system(size: 12.5, weight: .regular))
                    .foregroundColor(.secondary)
                    .lineLimit(1)
            }

            if let results = detail.numResults, results > 0, n.kind == "search" {
                Text(DesktopToolSummaryFormatter.resultsBadge(results))
                    .font(.system(size: 10.5, weight: .regular))
                    .foregroundColor(.secondary)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 1.5)
                    .background(Color.secondary.opacity(0.12))
                    .clipShape(Capsule())
                    .fixedSize()
            }

            if isError {
                Circle()
                    .fill(Color.red)
                    .frame(width: 6, height: 6)
            }

            if isExpandable {
                AccordionChevronImage(isExpanded: isExpanded, size: 9.5, weight: .medium)
                    .foregroundColor(.secondary.opacity(0.65))
                    .animation(.snappy(duration: 0.22, extraBounce: 0), value: isExpanded)
            }

            Spacer(minLength: 0)
        }
        .pulsingOpacity(isActive: isRunning, minOpacity: 0.55, period: 2.4)
        .padding(.vertical, 4)
        .padding(.horizontal, 4)
        .contentShape(Rectangle())
    }
}

// MARK: - Expandable Terminal Output Card (Matches Desktop `T7c`)

private struct DesktopTerminalCardView: View {
    let command: String
    let cwd: String?
    let output: String?
    let numLinesAbove: Int
    let exitCode: Int?
    @State private var copied: Bool = false

    private var hasOutput: Bool {
        !(output?.isEmpty ?? true) || numLinesAbove > 0
    }

    private var isNonZeroExit: Bool {
        if let ec = exitCode, ec != 0 { return true }
        return false
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if !command.isEmpty {
                HStack(alignment: .top, spacing: 6) {
                    Group {
                        if let dir = cwd, !dir.isEmpty {
                            Text("\(dir) $")
                        } else {
                            Text("$")
                        }
                    }
                    .font(.system(size: 11, design: .monospaced))
                    .foregroundColor(.secondary)
                    .fixedSize()

                    Text(command)
                        .font(.system(size: 11.5, design: .monospaced))
                        .foregroundColor(.primary.opacity(0.9))
                        .fixedSize(horizontal: false, vertical: true)
                        .textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .leading)

                    HStack(spacing: 6) {
                        Button {
                            UIPasteboard.general.string = command
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            copied = true
                            DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                                copied = false
                            }
                        } label: {
                            Image(systemName: copied ? "checkmark" : "doc.on.doc")
                                .font(.system(size: 11, weight: .medium))
                                .foregroundColor(copied ? .green : .secondary)
                                .frame(width: 22, height: 22)
                                .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)

                        if isNonZeroExit {
                            Image(systemName: "exclamationmark.circle.fill")
                                .font(.system(size: 12))
                                .foregroundColor(.red)
                        }
                    }
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 7)
            }

            if hasOutput {
                if !command.isEmpty {
                    Divider().opacity(0.6)
                }
                ScrollView(.vertical, showsIndicators: true) {
                    VStack(alignment: .leading, spacing: 4) {
                        if numLinesAbove > 0 {
                            Text(DesktopToolSummaryFormatter.hiddenLinesText(numLinesAbove))
                                .font(.system(size: 10.5, design: .monospaced))
                                .foregroundColor(.secondary)
                        }
                        if let out = output, !out.isEmpty {
                            Text(MarkdownContentView.attributedPlainTextWithWebLinks(out))
                                .font(.system(size: 11, design: .monospaced))
                                .foregroundColor(.primary.opacity(0.85))
                                .fixedSize(horizontal: false, vertical: true)
                                .textSelection(.enabled)
                                .frame(maxWidth: .infinity, alignment: .leading)
                        }
                    }
                    .padding(.horizontal, 10)
                    .padding(.vertical, 7)
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                .frame(maxHeight: 200)
            }
        }
        .background(Color(uiColor: .secondarySystemBackground).opacity(0.75))
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .strokeBorder(Color.primary.opacity(0.10), lineWidth: 0.8)
        )
        .environment(\.layoutDirection, .leftToRight)
    }
}

// MARK: - Completed Tool Group Accordion (Desktop-Aligned Borderless Header)

extension MessageBubbleView {
    struct NoTapAnimationButtonStyle: ButtonStyle {
        func makeBody(configuration: Configuration) -> some View {
            configuration.label
        }
    }

    public struct ToolBatchAccordionView: View {
        public let count: Int
        public let tools: [String]
        public let thinking: String?
        public let thinkingDuration: String?
        public let thinkingBlocks: [ThinkingBlockItem]?
        public let toolDetails: [ToolDetailItem]?
        public let scrollAnchorID: String?
        @State private var isExpanded: Bool = false

        public init(
            count: Int,
            tools: [String],
            thinking: String? = nil,
            thinkingDuration: String? = nil,
            thinkingBlocks: [ThinkingBlockItem]? = nil,
            toolDetails: [ToolDetailItem]? = nil,
            scrollAnchorID: String? = nil
        ) {
            self.count = count
            self.tools = tools
            self.thinking = thinking
            self.thinkingDuration = thinkingDuration
            self.thinkingBlocks = thinkingBlocks
            self.toolDetails = toolDetails
            self.scrollAnchorID = scrollAnchorID
        }

        private var resolvedTools: [String] {
            if !tools.isEmpty {
                return tools
            }
            let actualCount = max(count, 0)
            return actualCount > 0 ? (0..<actualCount).map { _ in "tool_call" } : []
        }

        private var summaryText: String {
            DesktopToolSummaryFormatter.completedSummary(
                count: count,
                tools: tools,
                toolDetails: toolDetails,
                thinking: thinking,
                thinkingDuration: thinkingDuration,
                thinkingBlocks: thinkingBlocks
            )
        }

        public var body: some View {
            VStack(alignment: .leading, spacing: 0) {
                Button(action: {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    isExpanded.toggle()
                }) {
                    HStack(spacing: 6) {
                        Text(summaryText)
                            .font(.system(size: 13, weight: .regular))
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                            .truncationMode(.tail)

                        AccordionChevronImage(isExpanded: isExpanded, size: 10, weight: .medium)
                            .foregroundColor(.secondary.opacity(0.65))
                            .animation(.snappy(duration: 0.22, extraBounce: 0), value: isExpanded)

                        Spacer(minLength: 0)
                    }
                    .padding(.horizontal, 4)
                    .padding(.vertical, 3)
                    .contentShape(Rectangle())
                }
                .buttonStyle(NoTapAnimationButtonStyle())
                .zIndex(2)

                AccordionRevealContainer(isExpanded: isExpanded, topSpacing: 4) {
                    DesktopToolTimelineListView(
                        thinking: thinking,
                        thinkingDuration: thinkingDuration,
                        thinkingBlocks: thinkingBlocks,
                        toolDetails: toolDetails,
                        fallbackTools: resolvedTools,
                        isParentExpanded: isExpanded,
                        scrollAnchorID: scrollAnchorID
                    )
                }
                .zIndex(1)
            }
            .frame(maxWidth: .infinity, alignment: .topLeading)
            .chatStickyCollapsible(
                id: "tool-batch-\(scrollAnchorID ?? summaryText)",
                title: summaryText,
                scrollAnchorID: scrollAnchorID,
                depth: 0,
                isExpanded: isExpanded,
                onCollapse: {
                    isExpanded = false
                }
            )
        }
    }
}
