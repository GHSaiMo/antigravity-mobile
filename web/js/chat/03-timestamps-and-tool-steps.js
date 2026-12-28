function stepCompletedTimestampWeb(s) {
  return (s?.metadata?.completedAt || s?.completedAt || "").trim();
}

const MgyMessageTime = (() => {
  const FIVE_MIN_MS = 5 * 60 * 1000;
  const FALLBACK_MAX_DURATION_MS = 60 * 60 * 1000;
  const MAX_DURATION_MS = 24 * 60 * 60 * 1000;
  const _tr = (s) => (typeof t === "function" ? t(s) : s);
  const pad2 = (n) => String(n).padStart(2, "0");

  function parseDate(iso) {
    if (!iso || typeof iso !== "string") return null;
    const ms = Date.parse(iso.trim());
    if (!Number.isFinite(ms) || ms <= 0) return null;
    return new Date(ms);
  }

  function isSameDay(a, b) {
    return a.getFullYear() === b.getFullYear() &&
      a.getMonth() === b.getMonth() &&
      a.getDate() === b.getDate();
  }

  function isYesterday(d, now) {
    const y = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
    return isSameDay(d, y);
  }

  function formatHm(d) {
    return `${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
  }

  function formatHms(d) {
    return `${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`;
  }

  function formatMinuteContext(d, now = new Date()) {
    const hm = formatHm(d);
    if (isSameDay(d, now)) return hm;
    if (isYesterday(d, now)) return `${_tr("昨天")} ${hm}`;
    const mmdd = `${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
    if (d.getFullYear() === now.getFullYear()) return `${mmdd} ${hm}`;
    return `${d.getFullYear()}-${mmdd} ${hm}`;
  }

  function dividerLabel(currentIso, previousIso, now = new Date()) {
    const cur = parseDate(currentIso);
    if (!cur) return "";
    const prev = parseDate(previousIso);
    const isCrossDay = !prev || !isSameDay(cur, prev);
    if (isCrossDay || Math.abs(cur.getTime() - prev.getTime()) >= FIVE_MIN_MS) {
      if (isSameDay(cur, now)) {
        return formatHm(cur);
      }
      return formatMinuteContext(cur, now);
    }
    return "";
  }

  function outlineLabel(iso, now = new Date()) {
    const d = parseDate(iso);
    if (!d) return "";
    const hm = formatHm(d);
    if (isSameDay(d, now)) return hm;
    if (isYesterday(d, now)) return `${_tr("昨天")} ${hm}`;
    const mmdd = `${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
    if (d.getFullYear() === now.getFullYear()) return `${mmdd} ${hm}`;
    return `${d.getFullYear()}-${mmdd}`;
  }

  function railTimeLabel(iso) {
    const d = parseDate(iso);
    return d ? formatHms(d) : "";
  }

  function formatCompactDuration(ms) {
    if (!Number.isFinite(ms) || ms <= 0 || ms >= MAX_DURATION_MS) return "";
    if (ms < 1000) return "<1s";
    const totalSecs = Math.floor(ms / 1000);
    if (totalSecs < 60) return `${totalSecs}s`;
    const mins = Math.floor(totalSecs / 60);
    const secs = totalSecs % 60;
    if (mins < 60) return secs > 0 ? `${mins}m${secs}s` : `${mins}m`;
    const hrs = Math.floor(mins / 60);
    const remMins = mins % 60;
    return remMins > 0 ? `${hrs}h${remMins}m` : `${hrs}h`;
  }

  function durationLabel(ms) {
    const compact = formatCompactDuration(ms);
    if (!compact) return "";
    const tpl = _tr("用时 %s");
    return tpl.includes("%s") ? tpl.replace("%s", compact) : `${tpl} ${compact}`;
  }

  function resolveDurationMs(item, previousIso) {
    if (!item || item.type !== "agent") return null;
    const explicit = Number(item.durationMs || 0);
    if (Number.isFinite(explicit) && explicit > 0 && explicit < MAX_DURATION_MS) {
      return explicit;
    }
    const cur = parseDate(item.completedAt || item.timestamp);
    const prev = parseDate(previousIso);
    if (cur && prev) {
      const diff = cur.getTime() - prev.getTime();
      if (diff > 0 && diff <= FALLBACK_MAX_DURATION_MS) return diff;
    }
    return null;
  }

  function fullMenuHeader(iso, durationMs) {
    const d = parseDate(iso);
    if (!d) return "";
    const full = `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${formatHms(d)}`;
    const dur = durationLabel(durationMs);
    return dur ? `${full} · ${dur}` : full;
  }

  return {
    parseDate,
    dividerLabel,
    outlineLabel,
    railTimeLabel,
    formatCompactDuration,
    durationLabel,
    resolveDurationMs,
    fullMenuHeader,
  };
})();
if (typeof window !== "undefined") {
  window.MgyMessageTime = MgyMessageTime;
}

function formatElapsedDurationWeb(ms) {
  const secs = Math.max(0, Math.floor(ms / 1000));
  const h = Math.floor(secs / 3600);
  const m = Math.floor((secs % 3600) / 60);
  const s = secs % 60;
  if (h > 0) return `${h}h ${m}m ${s}s`;
  if (m > 0) return `${m}m ${s}s`;
  return `${s}s`;
}

let _focusElapsedIntervalId = null;
function syncFocusElapsedTimers() {
  const els = document.querySelectorAll(".focus-elapsed-timer[data-started-at]");
  if (!els.length) {
    if (_focusElapsedIntervalId) {
      clearInterval(_focusElapsedIntervalId);
      _focusElapsedIntervalId = null;
    }
    return;
  }
  const updateAll = () => {
    if (typeof document !== "undefined" && document.visibilityState === "hidden") return;
    const nodes = document.querySelectorAll(".focus-elapsed-timer[data-started-at]");
    if (!nodes.length) {
      if (_focusElapsedIntervalId) {
        clearInterval(_focusElapsedIntervalId);
        _focusElapsedIntervalId = null;
      }
      return;
    }
    const now = Date.now();
    nodes.forEach(el => {
      const ts = Number(el.getAttribute("data-started-at"));
      if (Number.isFinite(ts) && ts > 0) {
        el.textContent = formatElapsedDurationWeb(now - ts);
      }
    });
  };
  updateAll();
  if (!_focusElapsedIntervalId) {
    _focusElapsedIntervalId = setInterval(updateAll, 1000);
  }
}

function getDesktopUiLangWeb() {
  if (window.I18n?.isZhHant?.()) return "zh-Hant";
  if (window.I18n?.isZhHans?.()) return "zh";
  if (window.I18n?.isJa?.()) return "ja";
  if (window.I18n?.isTr?.()) return "tr";
  if (window.I18n?.isVi?.()) return "vi";
  if (window.I18n?.isKo?.()) return "ko";
  if (window.I18n?.isPtBR?.()) return "pt-BR";
  if (window.I18n?.isRu?.()) return "ru";
  if (window.I18n?.isEs?.()) return "es";
  if (window.I18n?.isDe?.()) return "de";
  if (window.I18n?.isFr?.()) return "fr";
  if (window.I18n?.isId?.()) return "id";
  if (window.I18n?.isTh?.()) return "th";
  if (window.I18n?.isIt?.()) return "it";
  if (window.I18n?.isPl?.()) return "pl";
  if (window.I18n?.isAr?.()) return "ar";
  if (window.I18n?.isUk?.()) return "uk";
  if (window.I18n?.isHe?.()) return "he";
  if (window.I18n?.isMs?.()) return "ms";
  return "en";
}

function plPluralWeb(n, one, few, many) {
  const abs = Math.abs(Math.floor(Number(n) || 0));
  if (abs === 1) return one;
  const mod10 = abs % 10;
  const mod100 = abs % 100;
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return few;
  return many;
}

function arPluralWeb(n, zero, one, two, few, many, other) {
  if (window.I18n && typeof window.I18n.arabicPlural === "function") {
    return window.I18n.arabicPlural(n, zero, one, two, few, many, other);
  }
  const abs = Math.abs(Math.floor(Number(n) || 0));
  if (abs === 0) return zero;
  if (abs === 1) return one;
  if (abs === 2) return two;
  const mod100 = abs % 100;
  if (mod100 >= 3 && mod100 <= 10) return few;
  if (mod100 >= 11 && mod100 <= 99) return many;
  return other;
}

function ukPluralWeb(n, one, few, many) {
  if (window.I18n && typeof window.I18n.ukrainianPlural === "function") {
    return window.I18n.ukrainianPlural(n, one, few, many);
  }
  const abs = Math.abs(Math.floor(Number(n) || 0));
  const mod10 = abs % 10;
  const mod100 = abs % 100;
  if (mod10 === 1 && mod100 !== 11) return one;
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return few;
  return many;
}

function hePluralWeb(n, one, two, other) {
  if (window.I18n && typeof window.I18n.hebrewPlural === "function") {
    return window.I18n.hebrewPlural(n, one, two, other);
  }
  const abs = Math.abs(Math.floor(Number(n) || 0));
  if (abs === 1) return one;
  if (abs === 2) return two;
  return other;
}

function shortThinkingDurationWeb(raw, lang) {
  const trimmed = String(raw || "").trim();
  if (!trimmed) return "";
  if (trimmed.endsWith("s") && !trimmed.endsWith("ms") && !trimmed.includes("m")) {
    const secs = Number(trimmed.slice(0, -1).trim());
    if (Number.isFinite(secs)) {
      const total = Math.max(1, Math.floor(secs));
      const isRu = lang === "ru";
      const isUk = lang === "uk";
      if (total >= 60) {
        const m = Math.floor(total / 60);
        const s = total % 60;
        if (isRu) return s > 0 ? `${m} мин ${s} с` : `${m} мин`;
        if (isUk) return s > 0 ? `${m} хв ${s} с` : `${m} хв`;
        return s > 0 ? `${m}m ${s}s` : `${m}m`;
      }
      return (isRu || isUk) ? `${total} с` : `${total}s`;
    }
  }
  return trimmed;
}

function formatThinkingTitleWeb(duration, isRunning) {
  const lang = getDesktopUiLangWeb();
  if (isRunning) {
    if (lang === "tr") return "Düşünüyor...";
    if (lang === "vi") return "Đang suy luận...";
    if (lang === "ko") return "생각 중...";
    if (lang === "pt-BR") return "Pensando...";
    if (lang === "ru") return "Думает...";
    if (lang === "es") return "Pensando...";
    if (lang === "de") return "Denkt nach...";
    if (lang === "fr") return "Réflexion...";
    if (lang === "id") return "Berpikir...";
    if (lang === "th") return "กำลังคิด...";
    if (lang === "it") return "Riflessione...";
    if (lang === "pl") return "Myślenie...";
    if (lang === "ar") return "جارٍ التفكير...";
    if (lang === "uk") return "Міркує...";
    if (lang === "he") return "חושב...";
    if (lang === "ms") return "Sedang berfikir...";
    return lang === "en" ? "Thinking..." : "思考中...";
  }
  const dur = shortThinkingDurationWeb(duration, lang);
  if (dur) {
    if (lang === "zh" || lang === "zh-Hant") return `已思考 ${dur}`;
    if (lang === "ja") return `${dur} 思考`;
    if (lang === "tr") return `${dur} düşündü`;
    if (lang === "vi") return `Đã suy luận ${dur}`;
    if (lang === "ko") return `${dur} 동안 생각함`;
    if (lang === "pt-BR") return `Pensou por ${dur}`;
    if (lang === "ru") return `Думал ${dur}`;
    if (lang === "es") return `Pensó durante ${dur}`;
    if (lang === "de") return `Dachte ${dur} nach`;
    if (lang === "fr") return `A réfléchi ${dur}`;
    if (lang === "id") return `Berpikir ${dur}`;
    if (lang === "th") return `คิดนาน ${dur}`;
    if (lang === "it") return `Ha riflettuto per ${dur}`;
    if (lang === "pl") return `Myślenie: ${dur}`;
    if (lang === "ar") return `فكّر لمدة ${dur}`;
    if (lang === "uk") return `Міркував ${dur}`;
    if (lang === "he") return `חשב במשך ${dur}`;
    if (lang === "ms") return `Berfikir selama ${dur}`;
    return `Thought for ${dur}`;
  }
  if (lang === "zh-Hant") return "思考過程";
  if (lang === "zh") return "思考过程";
  if (lang === "ja") return "思考プロセス";
  if (lang === "tr") return "Düşünce Süreci";
  if (lang === "vi") return "Quá trình suy luận";
  if (lang === "ko") return "사고 과정";
  if (lang === "pt-BR") return "Processo de raciocínio";
  if (lang === "ru") return "Ход размышлений";
  if (lang === "es") return "Proceso de pensamiento";
  if (lang === "de") return "Denkprozess";
  if (lang === "fr") return "Réflexion";
  if (lang === "id") return "Proses berpikir";
  if (lang === "th") return "กระบวนการคิด";
  if (lang === "it") return "Processo di pensiero";
  if (lang === "pl") return "Proces myślenia";
  if (lang === "ar") return "مسار التفكير";
  if (lang === "uk") return "Хід міркувань";
  if (lang === "he") return "תהליך חשיבה";
  if (lang === "ms") return "Proses Pemikiran";
  return "Thought Process";
}

function localizeDesktopPrefixWeb(raw) {
  const p = String(raw || "").trim();
  const lang = getDesktopUiLangWeb();
  if (!p || lang === "en") return p;
  const sel = (zhHans, zhHant, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms) => {
    if (lang === "zh-Hant") return zhHant;
    if (lang === "zh") return zhHans;
    if (lang === "ja") return ja;
    if (lang === "tr") return tr;
    if (lang === "vi") return vi;
    if (lang === "ko") return ko;
    if (lang === "pt-BR") return ptBR;
    if (lang === "ru") return ru;
    if (lang === "es") return es;
    if (lang === "de") return de;
    if (lang === "fr") return fr;
    if (lang === "id") return id;
    if (lang === "th") return th;
    if (lang === "it") return it;
    if (lang === "pl") return pl;
    if (lang === "ar") return ar;
    if (lang === "uk") return uk;
    if (lang === "he") return he;
    if (lang === "ms") return ms;
    return p;
  };
  switch (p.toLowerCase()) {
    case "analyzed": return sel("已分析", "已分析", "分析済み", "İncelendi", "Đã phân tích", "분석 완료", "Analisado", "Проанализировано", "Analizado", "Analysiert", "Analysé", "Dianalisis", "วิเคราะห์แล้ว", "Analizzato", "Przeanalizowano", "تم التحليل", "Проаналізовано", "נותח", "Dianalisis");
    case "analyzing": return sel("正在分析", "正在分析", "分析中", "İnceleniyor", "Đang phân tích", "분석 중", "Analisando", "Анализ", "Analizando", "Analysiert", "Analyse de", "Menganalisis", "กำลังวิเคราะห์", "Analisi di", "Analizowanie", "جارٍ التحليل", "Аналіз", "מנתח", "Menganalisis");
    case "read": return sel("已读取", "已讀取", "読み取り済み", "Okundu", "Đã đọc", "읽기 완료", "Lido", "Прочитано", "Leído", "Gelesen", "Lu", "Dibaca", "อ่านแล้ว", "Letto", "Odczytano", "تمت القراءة", "Прочитано", "נקרא", "Dibaca");
    case "reading": return sel("正在读取", "正在讀取", "読み取り中", "Okunuyor", "Đang đọc", "읽는 중", "Lendo", "Чтение", "Leyendo", "Liest", "Lecture de", "Membaca", "กำลังอ่าน", "Lettura di", "Odczytywanie", "جارٍ القراءة", "Читання", "קורא", "Membaca");
    case "edited": return sel("已编辑", "已編輯", "編集済み", "Düzenlendi", "Đã chỉnh sửa", "편집 완료", "Editado", "Изменено", "Editado", "Bearbeitet", "Modifié", "Diedit", "แก้ไขแล้ว", "Modificato", "Edytowano", "تم التعديل", "Змінено", "נערך", "Disunting");
    case "editing": return sel("正在编辑", "正在編輯", "編集中", "Düzenleniyor", "Đang chỉnh sửa", "편집 중", "Editando", "Редактирование", "Editando", "Bearbeitet", "Modification de", "Mengedit", "กำลังแก้ไข", "Modifica di", "Edytowanie", "جارٍ التعديل", "Редагування", "עורך", "Menyunting");
    case "created": return sel("已创建", "已建立", "作成済み", "Oluşturuldu", "Đã tạo", "생성 완료", "Criado", "Создано", "Creado", "Erstellt", "Créé", "Dibuat", "สร้างแล้ว", "Creato", "Utworzono", "تم الإنشاء", "Створено", "נוצר", "Dicipta");
    case "creating": return sel("正在创建", "正在建立", "作成中", "Oluşturuluyor", "Đang tạo", "생성 중", "Criando", "Создание", "Creando", "Erstellt", "Création de", "Membuat", "กำลังสร้าง", "Creazione di", "Tworzenie", "جارٍ الإنشاء", "Створення", "יוצר", "Mencipta");
    case "deleted": return sel("已删除", "已刪除", "削除済み", "Silindi", "Đã xóa", "삭제 완료", "Excluído", "Удалено", "Eliminado", "Gelöscht", "Supprimé", "Dihapus", "ลบแล้ว", "Eliminato", "Usunięto", "تم الحذف", "Видалено", "נמחק", "Dipadam");
    case "deleting": return sel("正在删除", "正在刪除", "削除中", "Siliniyor", "Đang xóa", "삭제 중", "Excluindo", "Удаление", "Eliminando", "Löscht", "Suppression de", "Menghapus", "กำลังลบ", "Eliminazione di", "Usuwanie", "جارٍ الحذف", "Видалення", "מוחק", "Memadam");
    case "ran": return sel("已运行", "已執行", "実行済み", "Çalıştırıldı", "Đã chạy", "실행 완료", "Executado", "Выполнено", "Ejecutado", "Ausgeführt", "Exécuté", "Dijalankan", "รันแล้ว", "Eseguito", "Uruchomiono", "تم التشغيل", "Виконано", "הורץ", "Dijalankan");
    case "running": return sel("正在运行", "正在執行", "実行中", "Çalıştırılıyor", "Đang chạy", "실행 중", "Executando", "Выполнение", "Ejecutando", "Wird ausgeführt", "Exécution de", "Menjalankan", "กำลังรัน", "Esecuzione di", "Uruchamianie", "جارٍ التشغيل", "Виконання", "מריץ", "Menjalankan");
    case "run": return sel("运行", "執行", "実行", "Çalıştır", "Chạy", "실행", "Executar", "Запуск", "Ejecutar", "Ausführen", "Exécuter", "Jalankan", "รัน", "Esegui", "Uruchom", "تشغيل", "Запуск", "הרץ", "Jalankan");
    case "searched": return sel("已搜索", "已搜尋", "検索済み", "Arandı", "Đã tìm kiếm", "검색 완료", "Pesquisado", "Найдено", "Buscado", "Gesucht", "Recherché", "Dicari", "ค้นหาแล้ว", "Cercato", "Wyszukano", "تم البحث", "Знайдено", "חיפש", "Dicari");
    case "searching": return sel("正在搜索", "正在搜尋", "検索中", "Aranıyor", "Đang tìm kiếm", "검색 중", "Pesquisando", "Поиск", "Buscando", "Sucht", "Recherche de", "Mencari", "กำลังค้นหา", "Ricerca di", "Wyszukiwanie", "جارٍ البحث", "Пошук", "מחפש", "Mencari");
    case "listed": return sel("已浏览", "已瀏覽", "一覧取得済み", "Listelendi", "Đã liệt kê", "목록 조회 완료", "Listado", "Просмотрено", "Listado", "Aufgelistet", "Listé", "Ditampilkan", "แสดงรายการแล้ว", "Elencato", "Wylistowano", "تم العرض", "Переглянуто", "הוצג", "Disenaraikan");
    case "listing": return sel("正在浏览", "正在瀏覽", "一覧取得中", "Listeleniyor", "Đang liệt kê", "목록 조회 중", "Listando", "Просмотр", "Listando", "Listet auf", "Listage de", "Menampilkan", "กำลังแสดงรายการ", "Elenco di", "Listowanie", "جارٍ العرض", "Перегляд", "מציג", "Menyenaraikan");
    case "rejected": return sel("已拒绝", "已拒絕", "拒否済み", "Reddedildi", "Đã từ chối", "거부됨", "Rejeitado", "Отклонено", "Rechazado", "Abgelehnt", "Refusé", "Ditolak", "ปฏิเสธแล้ว", "Rifiutato", "Odrzucono", "مرفوض", "Відхилено", "נדחה", "Ditolak");
    case "canceled": return sel("已取消", "已取消", "キャンセル済み", "İptal edildi", "Đã hủy", "취소됨", "Cancelado", "Отменено", "Cancelado", "Abgebrochen", "Annulé", "Dibatalkan", "ยกเลิกแล้ว", "Annullato", "Anulowano", "ملغى", "Скасовано", "בוטל", "Dibatalkan");
    case "interrupted": return sel("已中断", "已中斷", "中断", "Kesildi", "Đã gián đoạn", "중단됨", "Interrompido", "Прервано", "Interrumpido", "Unterbrochen", "Interrompu", "Terputus", "หยุดชะงัก", "Interrotto", "Przerwano", "تمت المقاطعة", "Перервано", "נקטע", "Terganggu");
    case "errored": return sel("执行出错", "執行出錯", "エラー", "Hata", "Lỗi", "오류", "Erro", "Ошибка", "Error", "Fehler", "Erreur", "Error", "ผิดพลาด", "Errore", "Błąd", "خطأ", "Помилка", "שגיאה", "Ralat");
    case "canceled edit to": return sel("已取消编辑", "已取消編輯", "編集キャンセル", "Düzenleme iptal", "Đã hủy chỉnh sửa", "편집 취소됨", "Edição cancelada de", "Отменена правка", "Edición cancelada de", "Bearbeitung abgebrochen:", "Modification annulée :", "Edit dibatalkan:", "ยกเลิกการแก้ไข", "Modifica annullata:", "Anulowano edycję:", "تم إلغاء تعديل:", "Скасовано редагування:", "בוטלה עריכה של:", "Suntingan dibatalkan:");
    case "canceled creation of": return sel("已取消创建", "已取消建立", "作成キャンセル", "Oluşturma iptal", "Đã hủy tạo", "생성 취소됨", "Criação cancelada de", "Отменено создание", "Creación cancelada de", "Erstellung abgebrochen:", "Création annulée :", "Pembuatan dibatalkan:", "ยกเลิกการสร้าง", "Creazione annullata:", "Anulowano tworzenie:", "تم إلغاء إنشاء:", "Скасовано створення:", "בוטלה יצירה של:", "Penciptaan dibatalkan:");
    case "canceled deletion of": return sel("已取消删除", "已取消刪除", "削除キャンセル", "Silme iptal", "Đã hủy xóa", "삭제 취소됨", "Exclusão cancelada de", "Отменено удаление", "Eliminación cancelada de", "Löschung abgebrochen:", "Suppression annulée :", "Penghapusan dibatalkan:", "ยกเลิกการลบ", "Eliminazione annullata:", "Anulowano usuwanie:", "تم إلغاء حذف:", "Скасовано видалення:", "בוטלה מחיקה של:", "Pemadaman dibatalkan:");
    default: return p;
  }
}

const GENERIC_CMD_NOISE_RE = /^(running|run|execute|executing)?\s*(a\s*)?(shell\s*|bash\s*|terminal\s*)?command(s)?$/i;

function isGenericCmdNoiseWeb(s) {
  const t = String(s || "").trim();
  return !t || GENERIC_CMD_NOISE_RE.test(t);
}

function basenameOfUriWeb(raw) {
  if (!raw) return "";
  let s = String(raw).trim().replace(/^"|"$/g, "");
  s = s.replace(/^file:\/\//i, "").split("#")[0].split("?")[0].replace(/[/\\]+$/, "");
  try { s = decodeURIComponent(s); } catch {}
  return s.split(/[/\\]/).pop() || s;
}

function normalizeFileUriWeb(raw) {
  if (!raw) return "";
  const s = String(raw).trim().replace(/^"|"$/g, "");
  if (!s) return "";
  if (/^file:\/\//i.test(s)) return s;
  if (s.startsWith("/")) return `file://${s}`;
  return s;
}

function lineRangeSuffixWeb(startLine, endLine) {
  const s = Number(startLine) || 0;
  const e = Number(endLine) || 0;
  if (s > 0 && e > 0 && e !== s) return `#L${s}-${e}`;
  if (s > 0) return `#L${s}`;
  if (e > 0) return `#L1-${e}`;
  return "";
}

function truncateTailOutputWeb(raw, existingAbove = 0, maxLines = 80, maxChars = 4096) {
  if (!raw) return { output: "", numLinesAbove: existingAbove };
  let lines = String(raw).replace(/\r\n/g, "\n").split("\n");
  let extra = 0;
  if (lines.length > maxLines) {
    extra = lines.length - maxLines;
    lines = lines.slice(extra);
  }
  let out = lines.join("\n");
  if (out.length > maxChars) {
    const cut = out.length - maxChars;
    const nl = out.indexOf("\n", cut);
    if (nl >= 0 && nl + 1 < out.length) {
      extra += (out.slice(0, nl + 1).match(/\n/g) || []).length;
      out = out.slice(nl + 1);
    } else {
      out = out.slice(cut);
    }
  }
  return { output: out, numLinesAbove: existingAbove + extra };
}

function parseStepArgsWeb(s) {
  const args = Object.create(null);
  const isBlockedProtoKey = (k) => k === "__proto__" || k === "constructor" || k === "prototype";
  if (s?.generic?.args && typeof s.generic.args === "object") {
    for (const [k, v] of Object.entries(s.generic.args)) {
      if (isBlockedProtoKey(k)) continue;
      if (typeof v === "string") {
        try { args[k] = JSON.parse(v); } catch { args[k] = v; }
      } else {
        args[k] = v;
      }
    }
  }
  const rawJson = s?.metadata?.toolCall?.argumentsJson || s?.toolCall?.argumentsJson || "";
  if (typeof rawJson === "string" && rawJson.trim().startsWith("{")) {
    try {
      const parsed = JSON.parse(rawJson);
      if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
        for (const [k, v] of Object.entries(parsed)) {
          if (isBlockedProtoKey(k)) continue;
          if (!(k in args)) args[k] = v;
        }
      }
    } catch {}
  }
  return args;
}

function argStrWeb(args, ...keys) {
  for (const k of keys) {
    const v = args?.[k];
    if (typeof v === "string" && v.trim()) return v.trim();
  }
  return "";
}

function argIntWeb(args, ...keys) {
  for (const k of keys) {
    const n = Number(args?.[k]);
    if (Number.isFinite(n) && n > 0) return Math.floor(n);
  }
  return 0;
}

const _parsedToolStepMemo = typeof WeakMap === "function" ? new WeakMap() : null;

function parseDesktopToolStepWeb(s, idx) {
  if (_parsedToolStepMemo && s && typeof s === "object") {
    const cached = _parsedToolStepMemo.get(s);
    if (cached && cached.idx === idx) {
      return cached.value;
    }
    const parsed = _parseDesktopToolStepWebUncached(s, idx);
    _parsedToolStepMemo.set(s, { idx, value: parsed });
    return parsed;
  }
  return _parseDesktopToolStepWebUncached(s, idx);
}

function _parseDesktopToolStepWebUncached(s, idx) {
  const type = s?.type || "";
  if (type === "CORTEX_STEP_TYPE_CHECKPOINT" || type === "CORTEX_STEP_TYPE_EPHEMERAL_MESSAGE") {
    return null;
  }
  const ri = s?.generic?.result?.stepRenderInfo || null;
  if (ri?.hidden) return null;

  const toolName = extractToolNameFromRawStep(s) || type.replace("CORTEX_STEP_TYPE_", "").toLowerCase();
  const lower = toolName.toLowerCase();
  const stRaw = s?.status || "";
  const isRunning = stRaw === "CORTEX_STEP_STATUS_RUNNING" || stRaw === "CORTEX_STEP_STATUS_PENDING" || stRaw === "CORTEX_STEP_STATUS_GENERATING";
  const status = s?.runCommand?.userRejected
    ? "rejected"
    : isRunning
      ? "running"
      : stRaw === "CORTEX_STEP_STATUS_WAITING"
        ? "waiting"
        : stRaw === "CORTEX_STEP_STATUS_CANCELED"
          ? "canceled"
          : stRaw === "CORTEX_STEP_STATUS_INTERRUPTED"
            ? "interrupted"
            : (stRaw === "CORTEX_STEP_STATUS_ERROR" || s?.error?.shortError || s?.errorMessage?.error?.shortError)
              ? "error"
              : "done";

  const args = parseStepArgsWeb(s);
  const metaAction = (s?.metadata?.toolAction || s?.toolCall?.toolAction || argStrWeb(args, "toolAction") || "").trim();
  const metaSummary = (s?.metadata?.toolSummary || s?.toolCall?.toolSummary || argStrWeb(args, "toolSummary") || "").trim();
  const metaLabel = isRunning ? (metaAction || metaSummary) : (metaSummary || metaAction);
  const errorText = (s?.errorMessage?.error?.userErrorMessage || s?.errorMessage?.error?.shortError || s?.error?.userErrorMessage || s?.error?.shortError || "").trim();

  const item = {
    stepIndex: idx,
    name: toolName,
    status,
    kind: "other",
    prefix: "",
    title: "",
    fileUri: "",
    fileName: "",
    startLine: 0,
    endLine: 0,
    additions: 0,
    deletions: 0,
    hasDiffStats: false,
    numResults: 0,
    command: "",
    cwd: "",
    output: "",
    numLinesAbove: 0,
    exitCode: null,
    markdown: "",
    errorText,
    isArtifact: false,
    raw: s
  };

  if (ri) {
    let prefix = String(ri.titlePrefix || "").trim();
    if (status === "rejected") prefix = "Rejected";
    else if (status === "canceled") prefix = "Canceled";
    else if (status === "interrupted") prefix = "Interrupted";
    else if (status === "done" && prefix.toLowerCase() === "running") prefix = "Ran";
    item.prefix = prefix;

    const textParts = [];
    let hasFileDiff = false;
    let hasFileRef = false;
    for (const tp of (ri.titleParts || [])) {
      if (tp.text && String(tp.text).trim()) textParts.push(String(tp.text).trim());
      if (tp.file?.uri) {
        hasFileRef = true;
        if (!item.fileUri) {
          item.fileUri = normalizeFileUriWeb(tp.file.uri);
          item.fileName = basenameOfUriWeb(tp.file.uri);
          item.startLine = Number(tp.file.startLine) || 0;
          item.endLine = Number(tp.file.endLine) || 0;
          item.isArtifact = /\/brain\/|\.gemini\/antigravity\/brain/i.test(item.fileUri);
        } else {
          textParts.push(basenameOfUriWeb(tp.file.uri) + lineRangeSuffixWeb(tp.file.startLine, tp.file.endLine));
        }
      }
      if (tp.fileDiff?.uri) {
        hasFileDiff = true;
        if (!item.fileUri) {
          item.fileUri = normalizeFileUriWeb(tp.fileDiff.uri);
          item.fileName = basenameOfUriWeb(tp.fileDiff.uri);
          item.isArtifact = /\/brain\/|\.gemini\/antigravity\/brain/i.test(item.fileUri);
        }
        if (tp.fileDiff.diffStats) {
          item.additions = Number(tp.fileDiff.diffStats.additions) || 0;
          item.deletions = Number(tp.fileDiff.diffStats.deletions) || 0;
          item.hasDiffStats = true;
        }
      }
      if (tp.badge?.label) textParts.push(String(tp.badge.label).trim());
    }
    item.title = textParts.length > 0 ? textParts.join(" ") : String(ri.title || "").trim();

    let hasTerminal = false;
    const mdParts = [];
    for (const cb of (ri.contentBlocks || [])) {
      if (cb.terminal) {
        hasTerminal = true;
        if (!item.command && cb.terminal.command) item.command = String(cb.terminal.command).trim();
        if (!item.cwd && cb.terminal.cwd) item.cwd = basenameOfUriWeb(cb.terminal.cwd);
        if (cb.terminal.exitCode !== undefined && cb.terminal.exitCode !== null) item.exitCode = Number(cb.terminal.exitCode);
        if (cb.terminal.output || cb.terminal.numLinesAbove) {
          const t = truncateTailOutputWeb(cb.terminal.output || "", Number(cb.terminal.numLinesAbove) || 0);
          item.output = t.output;
          item.numLinesAbove = t.numLinesAbove;
        }
      }
      if (cb.markdown && String(cb.markdown).trim()) mdParts.push(String(cb.markdown).trim());
    }
    if (mdParts.length > 0) item.markdown = mdParts.join("\n\n").slice(0, 4096);
    else if (ri.markdown && String(ri.markdown).trim()) item.markdown = String(ri.markdown).trim().slice(0, 4096);

    const agg = String(ri.aggregationKey || "").toLowerCase();
    if (hasFileDiff || agg === "edits" || ["edit_file", "write_file", "write_to_file", "replace_file_content", "multi_replace_file_content", "delete_file"].includes(lower)) {
      item.kind = "edit";
    } else if (hasTerminal || agg === "terminal" || lower === "run_command" || lower === "shell_command") {
      item.kind = "terminal";
      if (!item.command) item.command = (s?.runCommand?.commandLine || argStrWeb(args, "CommandLine", "commandLine", "command") || "").trim();
      if (!item.cwd) item.cwd = basenameOfUriWeb(s?.runCommand?.cwd || argStrWeb(args, "Cwd", "cwd"));
      if (isGenericCmdNoiseWeb(item.title)) item.title = isGenericCmdNoiseWeb(metaLabel) ? "" : metaLabel;
    } else if (agg === "folders" || lower === "list_dir" || lower === "list_directory") {
      item.kind = "list";
    } else if (hasFileRef || agg === "files" || lower === "read_file" || lower === "view_file") {
      item.kind = "read";
    } else if (/search|grep|find/i.test(lower)) {
      item.kind = "search";
    } else if (lower.startsWith("mcp_") || lower === "call_mcp_tool" || lower === "mcp_tool") {
      item.kind = "mcp";
    }
    if (!item.title && !item.fileName && !item.command && metaLabel) item.title = metaLabel;
    return item;
  }

  if (s?.runCommand || type === "CORTEX_STEP_TYPE_RUN_COMMAND" || ["run_command", "shell_command", "command", "command_status"].includes(lower)) {
    item.kind = "terminal";
    const rc = s?.runCommand || {};
    item.command = (rc.commandLine || rc.proposedCommandLine || argStrWeb(args, "CommandLine", "commandLine", "command") || s?.taskDetails?.description || "").trim();
    item.cwd = basenameOfUriWeb(rc.cwd || argStrWeb(args, "Cwd", "cwd"));
    if (rc.exitCode !== undefined && rc.exitCode !== null) item.exitCode = Number(rc.exitCode);
    const outObj = rc.combinedOutput || rc.stdoutOutput || rc.stderrOutput;
    const rawOut = outObj ? (outObj.full || outObj.truncated || "") : (rc.stdoutBuffer || rc.stderrBuffer || "");
    const rawAbove = outObj ? (Number(outObj.numLinesAbove) || 0) : (Number(rc.stdoutLinesAbove || rc.stderrLinesAbove) || 0);
    if (rawOut || rawAbove > 0) {
      const t = truncateTailOutputWeb(rawOut, rawAbove);
      item.output = t.output;
      item.numLinesAbove = t.numLinesAbove;
    }
    if (!isGenericCmdNoiseWeb(metaLabel)) item.title = metaLabel;
    item.prefix = status === "rejected" ? "Rejected"
      : status === "canceled" ? "Canceled"
      : status === "interrupted" ? "Interrupted"
      : status === "error" ? "Errored"
      : status === "waiting" ? "Run"
      : status === "running" ? "Running" : "Ran";
    if (item.title && item.title.toLowerCase().startsWith(item.prefix.toLowerCase() + " ")) {
      item.prefix = "";
    }
    return item;
  }

  if (s?.viewFile || type === "CORTEX_STEP_TYPE_VIEW_FILE" || lower === "view_file" || lower === "read_file") {
    item.kind = "read";
    item.prefix = isRunning ? "Analyzing" : "Analyzed";
    const rawPath = s?.viewFile?.absolutePathUri || argStrWeb(args, "Path", "AbsolutePath", "path", "absolutePathUri", "TargetFile");
    if (rawPath) {
      item.fileUri = normalizeFileUriWeb(rawPath);
      item.fileName = basenameOfUriWeb(rawPath);
      item.startLine = Number(s?.viewFile?.startLine) || argIntWeb(args, "StartLine", "start_line", "startLine");
      item.endLine = Number(s?.viewFile?.endLine) || argIntWeb(args, "EndLine", "end_line", "endLine");
      item.isArtifact = /\/brain\/|\.gemini\/antigravity\/brain/i.test(item.fileUri);
    } else if (metaLabel) {
      item.title = metaLabel;
    }
    return item;
  }

  if (s?.codeAction || type === "CORTEX_STEP_TYPE_CODE_ACTION" || ["edit_file", "write_file", "write_to_file", "replace_file_content", "multi_replace_file_content", "create_file", "delete_file"].includes(lower)) {
    item.kind = "edit";
    const ca = s?.codeAction || {};
    let isCreate = false;
    let isDelete = lower === "delete_file";
    let rawPath = ca.actionResult?.edit?.absoluteUri || ca.actionResult?.absoluteUri || "";
    if (ca.actionResult?.edit?.createFile) isCreate = true;
    if (ca.actionSpec?.deleteFile) {
      isDelete = true;
      rawPath = rawPath || ca.actionSpec.deleteFile.path?.absoluteUri || ca.actionSpec.deleteFile.path?.absoluteURI || "";
    } else if (ca.actionSpec?.createFile) {
      if (!ca.actionSpec.createFile.overwrite) isCreate = true;
      rawPath = rawPath || ca.actionSpec.createFile.path?.absoluteUri || ca.actionSpec.createFile.path?.absoluteURI || "";
    } else if (ca.actionSpec?.editFile) {
      rawPath = rawPath || ca.actionSpec.editFile.path?.absoluteUri || ca.actionSpec.editFile.path?.absoluteURI || "";
    }
    if (!rawPath) rawPath = argStrWeb(args, "Path", "TargetFile", "targetFile", "AbsolutePath", "path");
    if ((lower === "write_file" || lower === "write_to_file" || lower === "create_file") && !args.Overwrite && !args.overwrite) {
      isCreate = true;
    }
    item.prefix = isDelete ? (isRunning ? "Deleting" : "Deleted")
      : isCreate ? (isRunning ? "Creating" : "Created")
      : (isRunning ? "Editing" : "Edited");
    if (ca.diffStats) {
      item.additions = Number(ca.diffStats.additions) || 0;
      item.deletions = Number(ca.diffStats.deletions) || 0;
      item.hasDiffStats = true;
    }
    if (rawPath) {
      item.fileUri = normalizeFileUriWeb(rawPath);
      item.fileName = basenameOfUriWeb(rawPath);
      item.isArtifact = Boolean(ca.isArtifactFile) || /\/brain\/|\.gemini\/antigravity\/brain/i.test(item.fileUri);
    } else if (metaLabel) {
      item.title = metaLabel;
    }
    return item;
  }

  if (s?.listDirectory || type === "CORTEX_STEP_TYPE_LIST_DIRECTORY" || lower === "list_dir" || lower === "list_directory") {
    item.kind = "list";
    item.prefix = isRunning ? "Analyzing" : "Analyzed";
    const rawPath = s?.listDirectory?.directoryPathUri || argStrWeb(args, "DirectoryPath", "Path", "directoryPathUri", "path");
    if (rawPath) {
      item.fileUri = normalizeFileUriWeb(rawPath);
      item.fileName = basenameOfUriWeb(rawPath);
    } else if (metaLabel) {
      item.title = metaLabel;
    }
    return item;
  }

  if (s?.grepSearch || s?.codeSearch || s?.find || s?.searchWeb || /search|grep|find/i.test(lower)) {
    item.kind = "search";
    item.prefix = isRunning ? "Searching" : "Searched";
    if (s?.grepSearch) {
      item.title = (s.grepSearch.query || "").trim();
      item.numResults = Number(s.grepSearch.totalResults) || 0;
    } else if (s?.codeSearch) {
      item.title = (s.codeSearch.query || "").trim();
    } else if (s?.find) {
      item.title = (s.find.pattern || "").trim();
      item.numResults = Number(s.find.totalResults) || 0;
    } else if (s?.searchWeb) {
      const q = (s.searchWeb.query || "").trim();
      const d = (s.searchWeb.domain || "").trim();
      item.title = d && q ? `${d} for "${q}"` : q ? `web for "${q}"` : "";
    } else {
      item.title = argStrWeb(args, "Query", "query", "Pattern", "pattern") || metaLabel;
    }
    return item;
  }

  if (s?.mcpTool || type === "CORTEX_STEP_TYPE_MCP_TOOL" || lower === "call_mcp_tool" || lower === "mcp_tool") {
    item.kind = "mcp";
    item.prefix = (s?.mcpTool?.serverName || argStrWeb(args, "ServerName", "serverName") || "MCP").trim();
    item.title = (s?.mcpTool?.toolName || argStrWeb(args, "ToolName", "toolName") || metaLabel).trim();
    return item;
  }

  item.title = metaLabel || (s?.taskBoundary?.taskName || "").trim();
  return item;
}

function formatDesktopCompletedSummaryWeb(item) {
  const lang = getDesktopUiLangWeb();
  const steps = item?.steps || [];
  const toolSteps = steps.filter(s => s.kind !== "thinking");
  if (toolSteps.length === 0) {
    const thinkSteps = steps.filter(s => s.kind === "thinking");
    const lastDur = [...thinkSteps].reverse().find(s => s.duration)?.duration || item?.thinkingDuration || "";
    if (thinkSteps.length > 0 || (item?.thinking || "").trim()) {
      return formatThinkingTitleWeb(lastDur, false);
    }
    return (lang === "zh" || lang === "zh-Hant") ? "已完成"
      : (lang === "ja" ? "完了"
        : (lang === "tr" ? "Tamamlandı"
          : (lang === "vi" ? "Xong"
            : (lang === "ko" ? "완료"
              : (lang === "pt-BR" ? "Concluído"
                : (lang === "ru" ? "Готово"
                  : (lang === "es" ? "Listo"
                    : (lang === "de" ? "Fertig"
                      : (lang === "fr" ? "Terminé"
                        : (lang === "id" ? "Selesai"
                          : (lang === "th" ? "เสร็จสิ้น"
                            : (lang === "it" ? "Fatto"
                              : (lang === "pl" ? "Gotowe"
                                : (lang === "ar" ? "تم"
                                  : (lang === "uk" ? "Готово"
                                    : (lang === "he" ? "בוצע"
                                      : (lang === "ms" ? "Selesai" : "Done")))))))))))))))));
  }

  let exploredCount = 0;
  const exploredFiles = new Set();
  let exploredFileCount = 0;
  let exploredArtifactCount = 0;
  let terminalCount = 0;
  let editCount = 0;
  const editFiles = new Set();
  let editFileCount = 0;
  let editArtifactCount = 0;

  for (const s of toolSteps) {
    if (s.status === "error") continue;
    if (s.kind === "terminal") {
      terminalCount++;
    } else if (s.kind === "edit") {
      editCount++;
      const k = (s.fileUri || s.fileName || "").trim();
      if (k) {
        if (!editFiles.has(k)) {
          editFiles.add(k);
          if (s.isArtifact) editArtifactCount++; else editFileCount++;
        }
      } else {
        editFileCount++;
      }
    } else {
      exploredCount++;
      if (s.kind === "read" || s.kind === "list") {
        const k = (s.fileUri || s.fileName || "").trim();
        if (k && !exploredFiles.has(k)) {
          exploredFiles.add(k);
          if (s.isArtifact) exploredArtifactCount++; else exploredFileCount++;
        }
      }
    }
  }

  const noun = (files, arts) => {
    if (lang === "zh-Hant") return files > 0 ? "檔案" : (arts > 0 ? "文件" : "");
    if (lang === "zh") return files > 0 ? "文件" : (arts > 0 ? "文档" : "");
    if (lang === "ja") return files > 0 ? "ファイル" : (arts > 0 ? "ドキュメント" : "");
    if (lang === "tr") return files > 0 ? "dosya" : (arts > 0 ? "artifact" : "");
    if (lang === "vi") return files > 0 ? "tệp" : (arts > 0 ? "tài liệu" : "");
    if (lang === "ko") return files > 0 ? "파일" : (arts > 0 ? "문서" : "");
    if (lang === "pt-BR") {
      if (files > 0) return (files + arts) === 1 ? "arquivo" : "arquivos";
      if (arts > 0) return arts === 1 ? "artefato" : "artefatos";
      return "";
    }
    if (lang === "ru") {
      if (files > 0) return (files + arts) === 1 ? "файл" : "файлы";
      if (arts > 0) return arts === 1 ? "артефакт" : "артефакты";
      return "";
    }
    if (lang === "es") {
      if (files > 0) return (files + arts) === 1 ? "archivo" : "archivos";
      if (arts > 0) return arts === 1 ? "artefacto" : "artefactos";
      return "";
    }
    if (lang === "de") {
      if (files > 0) return (files + arts) === 1 ? "Datei" : "Dateien";
      if (arts > 0) return arts === 1 ? "Artefakt" : "Artefakte";
      return "";
    }
    if (lang === "fr") {
      if (files > 0) return (files + arts) === 1 ? "un fichier" : "des fichiers";
      if (arts > 0) return arts === 1 ? "un artefact" : "des artefacts";
      return "";
    }
    if (lang === "id") {
      if (files > 0) return "file";
      if (arts > 0) return "artefak";
      return "";
    }
    if (lang === "th") {
      if (files > 0) return "ไฟล์";
      if (arts > 0) return "อาร์ติแฟกต์";
      return "";
    }
    if (lang === "it") {
      if (files > 0) return (files + arts) === 1 ? "un file" : "file";
      if (arts > 0) return arts === 1 ? "un artefatto" : "artefatti";
      return "";
    }
    if (lang === "pl") {
      if (files > 0) return (files + arts) === 1 ? "plik" : "pliki";
      if (arts > 0) return arts === 1 ? "artefakt" : "artefakty";
      return "";
    }
    if (lang === "ar") {
      if (files > 0) return (files + arts) === 1 ? "ملفًا" : "ملفات";
      if (arts > 0) return arts === 1 ? "مستندًا" : "مستندات";
      return "";
    }
    if (lang === "uk") {
      if (files > 0) return (files + arts) === 1 ? "файл" : "файли";
      if (arts > 0) return arts === 1 ? "артефакт" : "артефакти";
      return "";
    }
    if (lang === "he") {
      if (files > 0) return (files + arts) === 1 ? "קובץ" : "קבצים";
      if (arts > 0) return arts === 1 ? "תוצר" : "תוצרים";
      return "";
    }
    if (lang === "ms") {
      if (files > 0) return "fail";
      if (arts > 0) return "artifak";
      return "";
    }
    if (files > 0) return (files + arts) === 1 ? "file" : "files";
    if (arts > 0) return arts === 1 ? "artifact" : "artifacts";
    return "";
  };

  const parts = [];
  if (exploredCount > 0) {
    const n = noun(exploredFileCount, exploredArtifactCount);
    if (lang === "zh-Hant") parts.push(n ? `已瀏覽${n}` : "已探索");
    else if (lang === "zh") parts.push(n ? `已浏览${n}` : "已探索");
    else if (lang === "ja") parts.push(n ? `${n}を調査` : "調査済み");
    else if (lang === "tr") parts.push(n ? (n === "dosya" ? "Dosya incelendi" : "Artifact incelendi") : "İncelendi");
    else if (lang === "vi") parts.push(n ? `Đã duyệt ${n}` : "Đã khám phá");
    else if (lang === "ko") parts.push(n ? `${n} 탐색` : "탐색 완료");
    else if (lang === "pt-BR") parts.push(n ? `Explorou ${n}` : "Explorado");
    else if (lang === "ru") parts.push(n ? `Изучил ${n}` : "Изучено");
    else if (lang === "es") parts.push(n ? `Exploró ${n}` : "Explorado");
    else if (lang === "de") parts.push(n ? `${n} untersucht` : "Untersucht");
    else if (lang === "fr") parts.push(n ? `A exploré ${n}` : "Exploré");
    else if (lang === "id") parts.push(n ? `Menjelajahi ${n}` : "Dijelajahi");
    else if (lang === "th") parts.push(n ? `สำรวจ${n}แล้ว` : "สำรวจแล้ว");
    else if (lang === "it") parts.push(n ? `Esplorato ${n}` : "Esplorato");
    else if (lang === "pl") parts.push(n ? `Przejrzano ${n}` : "Przejrzano");
    else if (lang === "ar") parts.push(n ? `استكشف ${n}` : "تم الاستكشاف");
    else if (lang === "uk") parts.push(n ? `Досліджено ${n}` : "Досліджено");
    else if (lang === "he") parts.push(n ? ((exploredFileCount + exploredArtifactCount) === 1 ? `נסרק ${n}` : `נסרקו ${n}`) : "נסרק");
    else if (lang === "ms") parts.push(n ? `Meneroka ${n}` : "Diteroka");
    else parts.push(n ? `Explored ${n}` : "Explored");
  }
  if (terminalCount > 0) {
    if (lang === "zh-Hant") parts.push(parts.length === 0 ? "已執行命令" : "執行命令");
    else if (lang === "zh") parts.push(parts.length === 0 ? "已运行命令" : "运行命令");
    else if (lang === "ja") parts.push("コマンドを実行");
    else if (lang === "tr") parts.push(parts.length === 0 ? "Komut çalıştırıldı" : "komut çalıştırıldı");
    else if (lang === "vi") parts.push(parts.length === 0 ? "Đã chạy lệnh" : "chạy lệnh");
    else if (lang === "ko") parts.push("명령 실행");
    else if (lang === "pt-BR") parts.push(`${parts.length === 0 ? "Executou" : "executou"} ${terminalCount === 1 ? "comando" : "comandos"}`);
    else if (lang === "ru") parts.push(`${parts.length === 0 ? "Выполнил" : "выполнил"} ${terminalCount === 1 ? "команду" : "команды"}`);
    else if (lang === "es") parts.push(`${parts.length === 0 ? "Ejecutó" : "ejecutó"} ${terminalCount === 1 ? "comando" : "comandos"}`);
    else if (lang === "de") parts.push(`${terminalCount === 1 ? "Befehl" : "Befehle"} ausgeführt`);
    else if (lang === "fr") parts.push(`${parts.length === 0 ? "A exécuté" : "a exécuté"} ${terminalCount === 1 ? "une commande" : "des commandes"}`);
    else if (lang === "id") parts.push(`${parts.length === 0 ? "Menjalankan" : "menjalankan"} perintah`);
    else if (lang === "th") parts.push("รันคำสั่งแล้ว");
    else if (lang === "it") parts.push(`${parts.length === 0 ? "Eseguito" : "eseguito"} ${terminalCount === 1 ? "un comando" : "comandi"}`);
    else if (lang === "pl") parts.push(`${parts.length === 0 ? "Uruchomiono" : "uruchomiono"} ${terminalCount === 1 ? "polecenie" : "polecenia"}`);
    else if (lang === "ar") parts.push(terminalCount === 1 ? "نفّذ أمرًا" : "نفّذ أوامر");
    else if (lang === "uk") parts.push(`${parts.length === 0 ? "Виконано" : "виконано"} ${terminalCount === 1 ? "команду" : "команди"}`);
    else if (lang === "he") parts.push(terminalCount === 1 ? "הורצה פקודה" : "הורצו פקודות");
    else if (lang === "ms") parts.push(`${parts.length === 0 ? "Menjalankan" : "menjalankan"} perintah`);
    else parts.push(`${parts.length === 0 ? "Ran" : "ran"} ${terminalCount === 1 ? "command" : "commands"}`);
  }
  if (editCount > 0) {
    const n = noun(editFileCount, editArtifactCount);
    if (lang === "zh-Hant") {
      const v = parts.length === 0 ? "已編輯" : "編輯";
      parts.push(n ? `${v}${n}` : `${v}檔案`);
    } else if (lang === "zh") {
      const v = parts.length === 0 ? "已编辑" : "编辑";
      parts.push(n ? `${v}${n}` : `${v}文件`);
    } else if (lang === "ja") {
      parts.push(n ? `${n}を編集` : "ファイルを編集");
    } else if (lang === "tr") {
      const cap = parts.length === 0;
      parts.push(n ? `${cap ? (n === "dosya" ? "Dosya" : "Artifact") : n} düzenlendi` : (cap ? "Dosya düzenlendi" : "dosya düzenlendi"));
    } else if (lang === "vi") {
      const v = parts.length === 0 ? "Đã sửa" : "sửa";
      parts.push(n ? `${v} ${n}` : `${v} tệp`);
    } else if (lang === "ko") {
      parts.push(n ? `${n} 편집` : "파일 편집");
    } else if (lang === "pt-BR") {
      const v = parts.length === 0 ? "Editou" : "editou";
      parts.push(n ? `${v} ${n}` : `${v} arquivos`);
    } else if (lang === "ru") {
      const v = parts.length === 0 ? "Изменил" : "изменил";
      parts.push(n ? `${v} ${n}` : `${v} файлы`);
    } else if (lang === "es") {
      const v = parts.length === 0 ? "Editó" : "editó";
      parts.push(n ? `${v} ${n}` : `${v} archivos`);
    } else if (lang === "de") {
      parts.push(n ? `${n} bearbeitet` : "Dateien bearbeitet");
    } else if (lang === "fr") {
      const v = parts.length === 0 ? "A modifié" : "a modifié";
      parts.push(n ? `${v} ${n}` : `${v} des fichiers`);
    } else if (lang === "id") {
      const v = parts.length === 0 ? "Mengedit" : "mengedit";
      parts.push(n ? `${v} ${n}` : `${v} file`);
    } else if (lang === "th") {
      parts.push(n ? `แก้ไข${n}แล้ว` : "แก้ไขไฟล์แล้ว");
    } else if (lang === "it") {
      const v = parts.length === 0 ? "Modificato" : "modificato";
      parts.push(n ? `${v} ${n}` : `${v} file`);
    } else if (lang === "pl") {
      const v = parts.length === 0 ? "Edytowano" : "edytowano";
      parts.push(n ? `${v} ${n}` : `${v} pliki`);
    } else if (lang === "ar") {
      parts.push(n ? `عدّل ${n}` : "عدّل ملفات");
    } else if (lang === "uk") {
      const v = parts.length === 0 ? "Змінено" : "змінено";
      parts.push(n ? `${v} ${n}` : `${v} файли`);
    } else if (lang === "he") {
      parts.push(n ? ((editFileCount + editArtifactCount) === 1 ? `נערך ${n}` : `נערכו ${n}`) : "נערכו קבצים");
    } else if (lang === "ms") {
      const v = parts.length === 0 ? "Menyunting" : "menyunting";
      parts.push(n ? `${v} ${n}` : `${v} fail`);
    } else {
      const v = parts.length === 0 ? "Edited" : "edited";
      parts.push(n ? `${v} ${n}` : `${v} files`);
    }
  }

  if (parts.length > 0) {
    return parts.join((lang === "zh" || lang === "zh-Hant") ? "、" : (lang === "ja" ? "・" : (lang === "ar" ? "، " : ", ")));
  }
  if (lang === "zh-Hant") return `已完成 ${toolSteps.length} 項操作`;
  if (lang === "zh") return `已完成 ${toolSteps.length} 项操作`;
  if (lang === "ja") return `${toolSteps.length} 件の操作を完了`;
  if (lang === "tr") return `${toolSteps.length} işlem tamamlandı`;
  if (lang === "vi") return `Đã hoàn thành ${toolSteps.length} thao tác`;
  if (lang === "ko") return `${toolSteps.length}개 작업 완료`;
  if (lang === "pt-BR") return toolSteps.length === 1 ? "1 ação concluída" : `${toolSteps.length} ações concluídas`;
  if (lang === "ru") return `Выполнено действий: ${toolSteps.length}`;
  if (lang === "es") return toolSteps.length === 1 ? "1 acción completada" : `${toolSteps.length} acciones completadas`;
  if (lang === "de") return toolSteps.length === 1 ? "1 Aktion abgeschlossen" : `${toolSteps.length} Aktionen abgeschlossen`;
  if (lang === "fr") return toolSteps.length === 1 ? "1 action effectuée" : `${toolSteps.length} actions effectuées`;
  if (lang === "id") return `${toolSteps.length} tindakan selesai`;
  if (lang === "th") return `ดำเนินการครบ ${toolSteps.length} รายการ`;
  if (lang === "it") return toolSteps.length === 1 ? "1 azione completata" : `${toolSteps.length} azioni completate`;
  if (lang === "pl") return `Ukończono ${toolSteps.length} ${plPluralWeb(toolSteps.length, "akcję", "akcje", "akcji")}`;
  if (lang === "ar") return arPluralWeb(toolSteps.length, "اكتمل 0 إجراء", "اكتمل إجراء واحد", "اكتمل إجراءان", `اكتملت ${toolSteps.length} إجراءات`, `اكتمل ${toolSteps.length} إجراءً`, `اكتمل ${toolSteps.length} إجراء`);
  if (lang === "uk") return `Виконано ${toolSteps.length} ${ukPluralWeb(toolSteps.length, "дію", "дії", "дій")}`;
  if (lang === "he") return hePluralWeb(toolSteps.length, "הושלמה פעולה 1", "הושלמו 2 פעולות", `הושלמו ${toolSteps.length} פעולות`);
  if (lang === "ms") return `${toolSteps.length} tindakan selesai`;
  return toolSteps.length === 1 ? "Completed 1 action" : `Completed ${toolSteps.length} actions`;
}

// In-memory store for lazy-hydrated collapsed <details> markdown (avoids duplicating multi-KB raw text
// inside data-raw-text/data-rendered-text DOM attributes and skips renderMarkdown on collapsed panels).
const lazyStepMarkdownStore = new Map();
const MAX_LAZY_STEP_MD_ENTRIES = 1200;

function setLazyStepMarkdown(key, rawText, renderedText = "") {
  if (!key) return;
  if (lazyStepMarkdownStore.has(key)) {
    lazyStepMarkdownStore.delete(key);
  }
  if (lazyStepMarkdownStore.size >= MAX_LAZY_STEP_MD_ENTRIES) {
    const oldest = lazyStepMarkdownStore.keys().next().value;
    if (oldest !== undefined) lazyStepMarkdownStore.delete(oldest);
  }
  lazyStepMarkdownStore.set(key, {
    raw: typeof rawText === "string" ? rawText : "",
    rendered: typeof renderedText === "string" ? renderedText : "",
  });
}

function getStepMarkdownRaw(bodyEl) {
  if (!bodyEl) return "";
  const key = bodyEl.getAttribute?.("data-lazy-md-key");
  if (key && lazyStepMarkdownStore.has(key)) {
    return lazyStepMarkdownStore.get(key).raw;
  }
  return bodyEl.dataset?.rawText ?? bodyEl.textContent ?? "";
}

// In-memory store for raw Markdown of rendered chat messages (user / agent),
// so single-message "Export MD" outputs exact original Markdown without DOM innerText loss or attribute bloat.
const messageRawMarkdownStore = new Map();
const MAX_MESSAGE_RAW_MD_ENTRIES = 1200;

function setMessageRawMarkdown(id, rawText) {
  if (!id) return;
  const text = typeof rawText === "string" ? rawText : "";
  if (messageRawMarkdownStore.has(id)) {
    messageRawMarkdownStore.delete(id);
  }
  if (messageRawMarkdownStore.size >= MAX_MESSAGE_RAW_MD_ENTRIES) {
    const oldest = messageRawMarkdownStore.keys().next().value;
    if (oldest !== undefined) messageRawMarkdownStore.delete(oldest);
  }
  messageRawMarkdownStore.set(id, text);
}

function clearChatMemoryCaches() {
  lazyStepMarkdownStore.clear();
  messageRawMarkdownStore.clear();
  if (typeof chatScrollBookmarks !== "undefined" && chatScrollBookmarks?.clear) chatScrollBookmarks.clear();
  if (typeof delta2FallbackCascades !== "undefined" && delta2FallbackCascades?.clear) delta2FallbackCascades.clear();
  if (typeof scheduledTaskCascadeMap !== "undefined" && scheduledTaskCascadeMap?.clear) scheduledTaskCascadeMap.clear();
  if (typeof voiceChatMessagesByCascade !== "undefined" && voiceChatMessagesByCascade?.clear) voiceChatMessagesByCascade.clear();
  if (typeof pendingOptimisticSendsByCascade !== "undefined") {
    for (const entry of pendingOptimisticSendsByCascade.values()) {
      revokeOptimisticEntryBlobUrls(entry);
    }
    if (pendingOptimisticSendsByCascade?.clear) pendingOptimisticSendsByCascade.clear();
  }
  if (typeof recentlyDeliveredUserMsgByCascade !== "undefined") {
    for (const entry of recentlyDeliveredUserMsgByCascade.values()) {
      if (entry?.timer) clearTimeout(entry.timer);
    }
    recentlyDeliveredUserMsgByCascade.clear();
  }
}
if (typeof window !== "undefined") {
  window.clearChatMemoryCaches = clearChatMemoryCaches;
}

function getMessageRawMarkdown(rowOrId) {
  const id = typeof rowOrId === "string"
    ? rowOrId
    : (rowOrId && typeof rowOrId.id === "string" ? rowOrId.id : "");
  if (id && messageRawMarkdownStore.has(id)) {
    return messageRawMarkdownStore.get(id);
  }
  return null;
}

if (typeof window !== "undefined") {
  window.setMessageRawMarkdown = setMessageRawMarkdown;
  window.getMessageRawMarkdown = getMessageRawMarkdown;
}

function hydrateLazyMarkdownIn(root) {
  if (!root || typeof root.querySelectorAll !== "function") return false;
  const targets = root.querySelectorAll('[data-lazy-md-key][data-md-hydrated="0"]');
  if (!targets || targets.length === 0) return false;
  let hydratedAny = false;
  for (let i = 0; i < targets.length; i++) {
    const el = targets[i];
    const key = el.getAttribute("data-lazy-md-key");
    const entry = key ? lazyStepMarkdownStore.get(key) : null;
    const textToRender = entry ? (entry.rendered || entry.raw) : (el.dataset?.renderedText ?? el.dataset?.rawText ?? "");
    el.setAttribute("data-md-hydrated", "1");
    if (textToRender) {
      el.innerHTML = typeof getCachedMarkdown === "function"
        ? getCachedMarkdown(textToRender)
        : (typeof renderMarkdown === "function" ? renderMarkdown(textToRender) : escapeHtml(textToRender));
      hydratedAny = true;
    }
  }
  if (hydratedAny) {
    if (typeof renderAllMermaidDiagrams === "function") {
      renderAllMermaidDiagrams(root);
    }
    window.MgyTableScroll?.sync?.(root);
    if (typeof window !== "undefined" && typeof window.ensureKatexLoaded === "function" &&
        !(window.katex && typeof window.katex.renderToString === "function") &&
        root.querySelector?.(".math-display-block:not(.katex-rendered), .math-inline:not(.katex-inline)")) {
      window.ensureKatexLoaded();
    }
  }
  return hydratedAny;
}
if (typeof window !== "undefined") {
  window.getStepMarkdownRaw = getStepMarkdownRaw;
  window.hydrateLazyMarkdownIn = hydrateLazyMarkdownIn;
}

const DESKTOP_STEP_CHEVRON_SVG = `<svg class="desktop-step-chevron" width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="9 6 15 12 9 18"></polyline></svg>`;
const DESKTOP_STEP_DOC_SVG = `<svg class="desktop-file-icon" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"></path><polyline points="14 2 14 8 20 8"></polyline></svg>`;
const DESKTOP_STEP_FOLDER_SVG = `<svg class="desktop-file-icon" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"></path></svg>`;
const DESKTOP_STEP_COPY_SVG = `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="9" y="9" width="13" height="13" rx="2" ry="2"></rect><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path></svg>`;

function buildDesktopTimelineRow(item, s, idx, hasTools, lang, forceHydrateOpen = false) {
  const itemIdPrefix = item?.id || "b";
  if (s.kind === "thinking") {
    const title = formatThinkingTitleWeb(s.duration, s.isRunning);
    const stepKey = `think-${s.stepIndex ?? idx}`;
    const trKey = `${itemIdPrefix}:${stepKey}`;
    const openAttr = !hasTools ? " open" : "";
    const shouldRenderNow = Boolean(openAttr || forceHydrateOpen);
    const shimmerCls = s.isRunning ? " is-running" : "";
    const rawThink = s.text || "";
    const trActive = Boolean(window.AIAssist?.isStepDetailTranslateActive?.()) && Boolean(window.AIAssist?.needsStepDetailTranslation?.(rawThink));
    const trRes = trActive
      ? window.AIAssist.renderTranslatedParagraphs("thought", rawThink, trKey)
      : { text: rawThink, hasTr: false, showingTr: false };
    const pillHtml = trActive ? window.AIAssist.buildPillHtml(escapeHtml(trKey), "thought", trRes.hasTr) : "";
    setLazyStepMarkdown(trKey, rawThink, trRes.text);
    const bodyHtml = shouldRenderNow
      ? (typeof getCachedMarkdown === "function" ? getCachedMarkdown(trRes.text) : renderMarkdown(trRes.text))
      : "";
    const stepFp = `t|${lang}|${title}|${s.isRunning ? 1 : 0}|${openAttr ? 1 : 0}|${rawThink.length}|${rawThink.slice(-24)}|${trRes.showingTr ? 1 : 0}|${trRes.text.length}`;
    return {
      stepKey,
      stepFp,
      html: `
        <details class="desktop-thinking-row" data-step-key="${escapeHtml(stepKey)}" data-step-fp="${escapeHtml(stepFp)}" data-tr-key="${escapeHtml(trKey)}" data-running="${s.isRunning ? "1" : "0"}"${openAttr}>
          <summary class="desktop-step-summary${shimmerCls}">
            <span class="desktop-step-text">${escapeHtml(title)}</span>
            ${DESKTOP_STEP_CHEVRON_SVG}
            ${pillHtml}
          </summary>
          <div class="desktop-thinking-body compact-markdown-body${trRes.showingTr ? " is-translated" : ""}" data-i18n-skip="1" data-lazy-md-key="${escapeHtml(trKey)}" data-md-hydrated="${shouldRenderNow ? "1" : "0"}">${bodyHtml}</div>
        </details>
      `,
    };
  }

  const prefix = localizeDesktopPrefixWeb(s.prefix);
  const isRunning = s.status === "running";
  const isError = s.status === "error" || (s.exitCode !== null && s.exitCode !== undefined && s.exitCode !== 0);
  const hasTerminal = Boolean(s.command || s.output || s.numLinesAbove > 0);
  const hasMarkdown = Boolean(s.markdown);
  const hasErrorBody = Boolean(s.errorText);
  const isExpandable = hasTerminal || hasMarkdown || hasErrorBody;
  const stepKey = `step-${s.stepIndex ?? idx}`;
  const trKey = `${itemIdPrefix}:${stepKey}`;

  let bodyParts = "";
  if (prefix) {
    bodyParts += `<span class="desktop-step-prefix">${escapeHtml(prefix)}</span>`;
  }
  if (s.fileName) {
    const refText = s.fileName + lineRangeSuffixWeb(s.startLine, s.endLine);
    const icon = s.kind === "list" ? DESKTOP_STEP_FOLDER_SVG : DESKTOP_STEP_DOC_SVG;
    if (!isExpandable && s.fileUri) {
      bodyParts += `<button type="button" class="desktop-file-link" data-action="open-desktop-file" data-uri="${escapeHtml(s.fileUri)}" data-title="${escapeHtml(s.fileName)}">${icon}<span>${escapeHtml(refText)}</span></button>`;
    } else {
      bodyParts += `<span class="desktop-file-pill">${icon}<span>${escapeHtml(refText)}</span></span>`;
    }
    if (s.hasDiffStats || s.additions > 0 || s.deletions > 0) {
      bodyParts += `<span class="desktop-diff-stats"><span class="desktop-diff-add">+${s.additions || 0}</span><span class="desktop-diff-del">-${s.deletions || 0}</span></span>`;
    }
  } else if (s.title) {
    const cachedTitle = window.AIAssist?.getCachedStepDetail?.("tool_title", s.title);
    bodyParts += `<span class="desktop-step-text desktop-translatable-title" data-i18n-skip="1" data-raw-title="${escapeHtml(s.title)}">${escapeHtml(cachedTitle || s.title)}</span>`;
  } else if (s.command) {
    bodyParts += `<span class="desktop-step-cmd-inline" data-i18n-skip="1">${escapeHtml(s.command)}</span>`;
  } else if (!prefix) {
    bodyParts += `<span class="desktop-step-text">${escapeHtml(formatToolName(s.name))}</span>`;
  }

  if (s.kind === "search" && s.numResults > 0) {
    const badge = lang === "zh-Hant"
      ? `${s.numResults} 筆結果`
      : (lang === "zh"
          ? `${s.numResults} 条结果`
          : (lang === "ja"
              ? `${s.numResults} 件`
              : (lang === "tr"
                  ? `${s.numResults} sonuç`
                  : (lang === "vi"
                      ? `${s.numResults} kết quả`
                      : (lang === "ko"
                          ? `${s.numResults}개 결과`
                          : (lang === "pt-BR"
                              ? (s.numResults === 1 ? "1 resultado" : `${s.numResults} resultados`)
                              : (lang === "ru"
                                  ? `результатов: ${s.numResults}`
                                  : (lang === "es"
                                      ? (s.numResults === 1 ? "1 resultado" : `${s.numResults} resultados`)
                                      : (lang === "de"
                                          ? (s.numResults === 1 ? "1 Ergebnis" : `${s.numResults} Ergebnisse`)
                                          : (lang === "fr"
                                              ? (s.numResults === 1 ? "1 résultat" : `${s.numResults} résultats`)
                                              : (lang === "id"
                                                  ? `${s.numResults} hasil`
                                                  : (lang === "th"
                                                      ? `${s.numResults} ผลลัพธ์`
                                                      : (lang === "it"
                                                          ? (s.numResults === 1 ? "1 risultato" : `${s.numResults} risultati`)
                                                          : (lang === "pl"
                                                              ? `${s.numResults} ${plPluralWeb(s.numResults, "wynik", "wyniki", "wyników")}`
                                                              : (lang === "ar"
                                                                  ? arPluralWeb(s.numResults, "0 نتائج", "نتيجة واحدة", "نتيجتان", `${s.numResults} نتائج`, `${s.numResults} نتيجة`, `${s.numResults} نتيجة`)
                                                                  : (lang === "uk"
                                                                      ? `${s.numResults} ${ukPluralWeb(s.numResults, "результат", "результати", "результатів")}`
                                                                      : (lang === "he"
                                                                          ? hePluralWeb(s.numResults, "תוצאה 1", "2 תוצאות", `${s.numResults} תוצאות`)
                                                                          : (lang === "ms"
                                                                              ? `${s.numResults} hasil`
                                                                              : (s.numResults === 1 ? "1 result" : `${s.numResults} results`)))))))))))))))))));
    bodyParts += `<span class="desktop-results-pill">${escapeHtml(badge)}</span>`;
  }
  if (isError) {
    bodyParts += `<span class="desktop-error-dot" aria-label="Error"></span>`;
  }

  const shimmerCls = isRunning ? " is-running" : "";
  const stepFp = `s|${lang}|${s.status}|${prefix}|${s.fileName || ""}|${s.startLine}|${s.endLine}|${s.additions}|${s.deletions}|${s.title || ""}|${s.numResults}|${s.command || ""}|${(s.output || "").length}|${(s.output || "").slice(-24)}|${s.numLinesAbove}|${s.exitCode ?? ""}|${(s.markdown || "").length}|${(s.markdown || "").slice(-24)}|${(s.errorText || "").length}`;

  if (!isExpandable) {
    return {
      stepKey,
      stepFp,
      html: `<div class="desktop-step-row${shimmerCls}" data-step-key="${escapeHtml(stepKey)}" data-step-fp="${escapeHtml(stepFp)}">${bodyParts}</div>`,
    };
  }

  let detailBlocks = "";
  if (hasTerminal) {
    const cwdPrefix = s.cwd ? `${escapeHtml(s.cwd)} $` : "$";
    const hiddenLine = s.numLinesAbove > 0
      ? `<div class="desktop-terminal-hidden">${escapeHtml(
          (lang === "zh" || lang === "zh-Hant") ? `…（上方已省略 ${s.numLinesAbove} 行）`
            : lang === "ja" ? `…（上部の ${s.numLinesAbove} 行を省略）`
            : lang === "tr" ? `… (yukarıdaki ${s.numLinesAbove} satır gizlendi)`
            : lang === "vi" ? `… (đã ẩn ${s.numLinesAbove} dòng phía trên)`
            : lang === "ko" ? `… (상단 ${s.numLinesAbove}줄 숨김)`
            : lang === "pt-BR" ? `… (${s.numLinesAbove} ${s.numLinesAbove === 1 ? "linha oculta" : "linhas ocultas"} acima)`
            : lang === "ru" ? `… (скрыто строк выше: ${s.numLinesAbove})`
            : lang === "es" ? `… (${s.numLinesAbove} ${s.numLinesAbove === 1 ? "línea oculta" : "líneas ocultas"} arriba)`
            : lang === "de" ? `… (${s.numLinesAbove} ${s.numLinesAbove === 1 ? "Zeile" : "Zeilen"} oben ausgeblendet)`
            : lang === "fr" ? `… (${s.numLinesAbove} ${s.numLinesAbove === 1 ? "ligne masquée" : "lignes masquées"} au-dessus)`
            : lang === "id" ? `… (${s.numLinesAbove} baris di atas disembunyikan)`
            : lang === "th" ? `… (ซ่อน ${s.numLinesAbove} บรรทัดด้านบน)`
            : lang === "it" ? `… (${s.numLinesAbove} ${s.numLinesAbove === 1 ? "riga nascosta" : "righe nascoste"} sopra)`
            : lang === "pl" ? `… (ukryto ${s.numLinesAbove} ${plPluralWeb(s.numLinesAbove, "wiersz", "wiersze", "wierszy")} powyżej)`
            : lang === "ar" ? `… (تم إخفاء ${arPluralWeb(s.numLinesAbove, "0 أسطر", "سطر واحد", "سطرين", `${s.numLinesAbove} أسطر`, `${s.numLinesAbove} سطرًا`, `${s.numLinesAbove} سطر`)} أعلاه)`
            : lang === "uk" ? `… (приховано ${s.numLinesAbove} ${ukPluralWeb(s.numLinesAbove, "рядок", "рядки", "рядків")} вище)`
            : lang === "he" ? `… (הוסתרו ${hePluralWeb(s.numLinesAbove, "שורה 1", "2 שורות", `${s.numLinesAbove} שורות`)} מעל)`
            : lang === "ms" ? `… (${s.numLinesAbove} baris di atas disembunyikan)`
            : `… (${s.numLinesAbove} ${s.numLinesAbove === 1 ? "line" : "lines"} above hidden)`
        )}</div>`
      : "";
    const cmdRow = s.command
      ? `
        <div class="desktop-terminal-cmd-row">
          <span class="desktop-terminal-prompt">${cwdPrefix}</span>
          <code class="desktop-terminal-cmd" data-i18n-skip="1">${escapeHtml(s.command)}</code>
          <button type="button" class="desktop-terminal-copy" data-action="copy-terminal-cmd" data-cmd="${escapeHtml(s.command)}" aria-label="Copy command">${DESKTOP_STEP_COPY_SVG}</button>
        </div>
      `
      : "";
    const outRow = (s.output || s.numLinesAbove > 0)
      ? `<pre class="desktop-terminal-output" data-i18n-skip="1">${hiddenLine}${escapeHtml(s.output || "")}</pre>`
      : "";
    detailBlocks += `<div class="desktop-terminal-card">${cmdRow}${outRow}</div>`;
  }
  if (hasMarkdown) {
    const rawMd = s.markdown || "";
    const mdTrActive = Boolean(window.AIAssist?.isStepDetailTranslateActive?.()) && Boolean(window.AIAssist?.needsStepDetailTranslation?.(rawMd));
    const mdRes = mdTrActive
      ? window.AIAssist.renderTranslatedParagraphs("tool_body", rawMd, trKey)
      : { text: rawMd, hasTr: false, showingTr: false };
    const mdBarHtml = mdTrActive
      ? `<div class="step-tr-bar">${window.AIAssist.buildPillHtml(escapeHtml(trKey), "tool_body", mdRes.hasTr)}</div>`
      : "";
    setLazyStepMarkdown(trKey, rawMd, mdRes.text);
    const mdBodyHtml = forceHydrateOpen
      ? (typeof getCachedMarkdown === "function" ? getCachedMarkdown(mdRes.text) : renderMarkdown(mdRes.text))
      : "";
    detailBlocks += `${mdBarHtml}<div class="desktop-step-markdown compact-markdown-body${mdRes.showingTr ? " is-translated" : ""}" data-i18n-skip="1" data-lazy-md-key="${escapeHtml(trKey)}" data-md-hydrated="${forceHydrateOpen ? "1" : "0"}">${mdBodyHtml}</div>`;
  }
  if (hasErrorBody) {
    detailBlocks += `<div class="desktop-step-error-box" data-i18n-skip="1">${escapeHtml(s.errorText)}</div>`;
  }

  return {
    stepKey,
    stepFp,
    html: `
      <details class="desktop-step-expandable" data-step-key="${escapeHtml(stepKey)}" data-step-fp="${escapeHtml(stepFp)}" data-tr-key="${escapeHtml(trKey)}">
        <summary class="desktop-step-summary${shimmerCls}">
          ${bodyParts}
          ${DESKTOP_STEP_CHEVRON_SVG}
        </summary>
        <div class="desktop-step-detail-body">
          ${detailBlocks}
        </div>
      </details>
    `,
  };
}

function buildDesktopTimelineHtml(item) {
  const lang = getDesktopUiLangWeb();
  const steps = item?.steps || [];
  const hasTools = steps.some(s => s.kind !== "thinking");
  const rows = steps.map((s, idx) => buildDesktopTimelineRow(item, s, idx, hasTools, lang, false).html).join("");
  return `<div class="desktop-step-timeline">${rows}</div>`;
}

function patchToolBatchEl(existingEl, item, isRunning, isLastItem) {
  if (!existingEl || !item || item.type !== "tools") return false;
  const isActive = isRunning && isLastItem;
  if (!isActive && window.CompactModePrefs?.shouldCollapseTools?.()) return false;

  const detailsRoot = existingEl.querySelector(isActive ? ":scope > details.focus-tool-row" : ":scope > details.tool-batch-accordion");
  const timelineEl = detailsRoot?.querySelector(":scope > .desktop-tool-expanded > .desktop-step-timeline");
  if (!detailsRoot || !timelineEl) return false;

  // 1. Update summary chrome in place without tearing down open state
  if (isActive) {
    const liveFocus = (item.focusText || "").trim() || (typeof t === "function" ? t("Working") : "Working");
    const focusEl = detailsRoot.querySelector(":scope > summary .focus-tool-text");
    if (focusEl && focusEl.textContent !== liveFocus) focusEl.textContent = liveFocus;
    const startMs = item.startedAt ? Date.parse(item.startedAt) : NaN;
    const timerEl = detailsRoot.querySelector(":scope > summary .focus-elapsed-timer");
    if (Number.isFinite(startMs) && timerEl && timerEl.getAttribute("data-started-at") !== String(startMs)) {
      timerEl.setAttribute("data-started-at", String(startMs));
      timerEl.textContent = formatElapsedDurationWeb(Date.now() - startMs);
    }
  } else {
    const summaryText = formatDesktopCompletedSummaryWeb(item);
    const sumEl = detailsRoot.querySelector(":scope > summary .tool-batch-completed-text");
    if (sumEl && sumEl.textContent !== summaryText) sumEl.textContent = summaryText;
  }

  // 2. Incrementally reconcile [data-step-key] rows inside .desktop-step-timeline
  const lang = getDesktopUiLangWeb();
  const steps = item.steps || [];
  const hasTools = steps.some(s => s.kind !== "thinking");
  const existingByKey = new Map();
  Array.from(timelineEl.children).forEach((child) => {
    const sk = child.getAttribute?.("data-step-key");
    if (sk) existingByKey.set(sk, child);
  });

  const nextKeys = new Set();
  for (let i = 0; i < steps.length; i++) {
    const s = steps[i];
    const stepKey = s.kind === "thinking" ? `think-${s.stepIndex ?? i}` : `step-${s.stepIndex ?? i}`;
    nextKeys.add(stepKey);
    const prevNode = existingByKey.get(stepKey);
    const wasStepOpen = Boolean(prevNode && prevNode.tagName === "DETAILS" && prevNode.open);
    const built = buildDesktopTimelineRow(item, s, i, hasTools, lang, wasStepOpen);
    if (prevNode) {
      if (prevNode.getAttribute("data-step-fp") !== built.stepFp) {
        const tmp = document.createElement("div");
        tmp.innerHTML = built.html.trim();
        const replacement = tmp.firstElementChild;
        if (replacement) {
          if (wasStepOpen && replacement.tagName === "DETAILS") replacement.open = true;
          prevNode.replaceWith(replacement);
          existingByKey.set(stepKey, replacement);
        }
      }
      const curNode = existingByKey.get(stepKey);
      const expectedAtI = timelineEl.children[i];
      if (curNode && expectedAtI !== curNode) {
        timelineEl.insertBefore(curNode, expectedAtI || null);
      }
    } else {
      const tmp = document.createElement("div");
      tmp.innerHTML = built.html.trim();
      const newNode = tmp.firstElementChild;
      if (newNode) {
        if (isRunning && existingByKey.size > 0) {
          newNode.classList.add("is-live-entering");
        }
        const expectedAtI = timelineEl.children[i];
        timelineEl.insertBefore(newNode, expectedAtI || null);
        existingByKey.set(stepKey, newNode);
      }
    }
  }

  Array.from(timelineEl.children).forEach((child) => {
    const sk = child.getAttribute?.("data-step-key");
    if (sk && !nextKeys.has(sk)) child.remove();
  });

  return true;
}

