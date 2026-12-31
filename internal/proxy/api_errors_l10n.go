package proxy

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strings"

	"antigravity-mobile/internal/i18n"
)

// l10n19 stores translations for the 19 non-zh-Hans supported UI languages in canonical order:
// 0:zh-Hant, 1:en, 2:ja, 3:tr, 4:vi, 5:ko, 6:pt-BR, 7:ru, 8:es, 9:de,
// 10:fr, 11:id, 12:th, 13:it, 14:pl, 15:ar, 16:uk, 17:he, 18:ms.
type l10n19 [19]string

func langIndex19(resolved string) int {
	switch resolved {
	case i18n.LangZhHant:
		return 0
	case i18n.LangEn:
		return 1
	case i18n.LangJa:
		return 2
	case i18n.LangTr:
		return 3
	case i18n.LangVi:
		return 4
	case i18n.LangKo:
		return 5
	case i18n.LangPtBR:
		return 6
	case i18n.LangRu:
		return 7
	case i18n.LangEs:
		return 8
	case i18n.LangDe:
		return 9
	case i18n.LangFr:
		return 10
	case i18n.LangId:
		return 11
	case i18n.LangTh:
		return 12
	case i18n.LangIt:
		return 13
	case i18n.LangPl:
		return 14
	case i18n.LangAr:
		return 15
	case i18n.LangUk:
		return 16
	case i18n.LangHe:
		return 17
	case i18n.LangMs:
		return 18
	default:
		return 1 // English fallback
	}
}

// langResponseWriter carries the resolved request UI language down to shared error writers
// (writeRPCError, writeJSONError, writeAttachmentError) while transparently forwarding
// Flush, Hijack, and Unwrap for SSE/WebSocket/ResponseController compatibility.
type langResponseWriter struct {
	http.ResponseWriter
	uiLang string
}

func wrapLangResponseWriter(w http.ResponseWriter, r *http.Request) http.ResponseWriter {
	if w == nil || r == nil {
		return w
	}
	if _, ok := w.(*langResponseWriter); ok {
		return w
	}
	return &langResponseWriter{
		ResponseWriter: w,
		uiLang:         resolveRequestUILang(r),
	}
}

func (w *langResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *langResponseWriter) Flush() {
	if fl, ok := w.ResponseWriter.(http.Flusher); ok {
		fl.Flush()
	}
}

func (w *langResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if hj, ok := w.ResponseWriter.(http.Hijacker); ok {
		return hj.Hijack()
	}
	return nil, nil, http.ErrNotSupported
}

func responseWriterUILang(w http.ResponseWriter) string {
	type unwrapper interface {
		Unwrap() http.ResponseWriter
	}
	cur := w
	for cur != nil {
		if lw, ok := cur.(*langResponseWriter); ok {
			return lw.uiLang
		}
		u, ok := cur.(unwrapper)
		if !ok {
			break
		}
		cur = u.Unwrap()
	}
	return ""
}

func containsHanRune(s string) bool {
	for _, r := range s {
		if r >= 0x4E00 && r <= 0x9FFF {
			return true
		}
	}
	return false
}

// LocalizeAPITextForLang translates gateway-emitted Simplified Chinese error, status, progress,
// and UI fallback strings into all 20 supported languages. Non-matching or non-Chinese strings
// are returned verbatim with near-zero overhead.
func LocalizeAPITextForLang(lang, msg string) string {
	if msg == "" {
		return msg
	}
	resolved := i18n.ResolveLang(lang)
	if resolved == i18n.LangZh || !containsHanRune(msg) {
		return msg
	}
	idx := langIndex19(resolved)
	if entry, ok := apiExactL10n[msg]; ok {
		if t := entry[idx]; t != "" {
			return t
		}
		return entry[1]
	}
	for _, rule := range apiPrefixL10n {
		if strings.HasPrefix(msg, rule.prefix) {
			arg := strings.TrimPrefix(msg, rule.prefix)
			if rule.localizeArg {
				arg = LocalizeAPITextForLang(resolved, arg)
			}
			tpl := rule.tpl[idx]
			if tpl == "" {
				tpl = rule.tpl[1]
			}
			return fmt.Sprintf(tpl, arg)
		}
	}
	for _, rule := range apiRegexL10n {
		if m := rule.re.FindStringSubmatch(msg); m != nil {
			args := make([]any, len(m)-1)
			for i := 1; i < len(m); i++ {
				v := m[i]
				if rule.localizeLast && i == len(m)-1 {
					v = LocalizeAPITextForLang(resolved, v)
				}
				args[i-1] = v
			}
			tpl := rule.tpl[idx]
			if tpl == "" {
				tpl = rule.tpl[1]
			}
			return fmt.Sprintf(tpl, args...)
		}
	}
	return msg
}

type apiPrefixRule struct {
	prefix      string
	localizeArg bool
	tpl         l10n19
}

type apiRegexRule struct {
	re           *regexp.Regexp
	localizeLast bool
	tpl          l10n19
}

var apiExactL10n = map[string]l10n19{
	// Attachments
	"电脑端收件箱已满": {
		"電腦端收件匣已滿", "Desktop inbox is full", "PC 側の受信トレイがいっぱいです", "Masaüstü gelen kutusu dolu",
		"Hộp thư đến máy tính đã đầy", "데스크톱 받은 파일함이 가득 찼습니다", "Caixa de entrada do desktop cheia", "Папка входящих на ПК переполнена",
		"La bandeja de entrada del escritorio está llena", "Desktop-Posteingang ist voll", "Boîte de réception du bureau pleine", "Kotak masuk desktop penuh",
		"กล่องขาเข้าบนเดสก์ท็อปเต็มแล้ว", "Casella in arrivo del desktop piena", "Skrzynka odbiorcza na komputerze jest pełna", "صندوق الوارد على سطح المكتب ممتلئ",
		"Тека вхідних на ПК заповнена", "תיבת הדואר הנכנס בשולחן העבודה מלאה", "Peti masuk desktop penuh",
	},
	"上传中断": {
		"上傳中斷", "Upload interrupted", "アップロードが中断されました", "Yükleme kesintiye uğradı",
		"Tải lên bị gián đoạn", "업로드가 중단되었습니다", "Envio interrompido", "Загрузка прервана",
		"Subida interrumpida", "Upload unterbrochen", "Téléversement interrompu", "Unggahan terputus",
		"การอัปโหลดถูกขัดจังหวะ", "Caricamento interrotto", "Przesyłanie zostało przerwane", "انقطع الرفع",
		"Завантаження перервано", "ההעלאה הופסקה", "Muat naik terganggu",
	},
	"文件为空": {
		"檔案為空", "File is empty", "ファイルが空です", "Dosya boş",
		"Tệp trống", "파일이 비어 있습니다", "O arquivo está vazio", "Файл пуст",
		"El archivo está vacío", "Datei ist leer", "Le fichier est vide", "File kosong",
		"ไฟล์ว่างเปล่า", "Il file è vuoto", "Plik jest pusty", "الملف فارغ",
		"Файл порожній", "הקובץ ריק", "Fail kosong",
	},

	// Files & workspace validation
	"无效的工作区路径": {
		"無效的工作區路徑", "Invalid workspace path", "無効なワークスペースパスです", "Geçersiz çalışma alanı yolu",
		"Đường dẫn không gian làm việc không hợp lệ", "잘못된 작업 영역 경로입니다", "Caminho de espaço de trabalho inválido", "Некорректный путь к рабочей области",
		"Ruta de espacio de trabajo no válida", "Ungültiger Arbeitsbereichspfad", "Chemin d'espace de travail invalide", "Jalur ruang kerja tidak valid",
		"เส้นทางพื้นที่ทำงานไม่ถูกต้อง", "Percorso dell'area di lavoro non valido", "Nieprawidłowa ścieżka obszaru roboczego", "مسار مساحة عمل غير صالح",
		"Некоректний шлях до робочої області", "נתיב סביבת עבודה לא תקין", "Laluan ruang kerja tidak sah",
	},
	"非法的工作区路径": {
		"非法的工作區路徑", "Disallowed workspace path", "許可されていないワークスペースパスです", "İzin verilmeyen çalışma alanı yolu",
		"Đường dẫn không gian làm việc không được phép", "허용되지 않은 작업 영역 경로입니다", "Caminho de espaço de trabalho não permitido", "Недопустимый путь к рабочей области",
		"Ruta de espacio de trabajo no permitida", "Unzulässiger Arbeitsbereichspfad", "Chemin d'espace de travail interdit", "Jalur ruang kerja tidak diizinkan",
		"เส้นทางพื้นที่ทำงานไม่ได้รับอนุญาต", "Percorso dell'area di lavoro non consentito", "Niedozwolona ścieżka obszaru roboczego", "مسار مساحة عمل غير مسموح به",
		"Неприпустимий шлях до робочої області", "נתיב סביבת עבודה אסור", "Laluan ruang kerja tidak dibenarkan",
	},
	"无法解析用户主目录": {
		"無法解析使用者主目錄", "Cannot resolve user home directory", "ユーザーのホームディレクトリを特定できません", "Kullanıcı ana dizini çözümlenemedi",
		"Không thể xác định thư mục chính của người dùng", "사용자 홈 디렉터리를 확인할 수 없습니다", "Não foi possível resolver o diretório inicial do usuário", "Не удалось определить домашнюю директорию пользователя",
		"No se pudo resolver el directorio personal del usuario", "Benutzer-Home-Verzeichnis konnte nicht ermittelt werden", "Impossible de résoudre le répertoire personnel", "Tidak dapat menentukan direktori beranda pengguna",
		"ไม่สามารถระบุโฟลเดอร์หลักของผู้ใช้ได้", "Impossibile risolvere la directory home dell'utente", "Nie można ustalić katalogu domowego użytkownika", "تعذر تحديد الدليل الرئيسي للمستخدم",
		"Не вдалося визначити домашній каталог користувача", "לא ניתן לאתר את תיקיית הבית של המשתמש", "Tidak dapat mengenal pasti direktori rumah pengguna",
	},
	"工作区路径必须为绝对路径": {
		"工作區路徑必須為絕對路徑", "Workspace path must be an absolute path", "ワークスペースパスは絶対パスである必要があります", "Çalışma alanı yolu mutlak yol olmalıdır",
		"Đường dẫn không gian làm việc phải là đường dẫn tuyệt đối", "작업 영역 경로는 절대 경로여야 합니다", "O caminho do espaço de trabalho deve ser absoluto", "Путь к рабочей области должен быть абсолютным",
		"La ruta del espacio de trabajo debe ser absoluta", "Der Arbeitsbereichspfad muss ein absoluter Pfad sein", "Le chemin de l'espace de travail doit être absolu", "Jalur ruang kerja harus berupa jalur absolut",
		"เส้นทางพื้นที่ทำงานต้องเป็นเส้นทางแบบเต็ม", "Il percorso dell'area di lavoro deve essere assoluto", "Ścieżka obszaru roboczego musi być bezwzględna", "يجب أن يكون مسار مساحة العمل مساراً مطلقاً",
		"Шлях до робочої області має бути абсолютним", "נתיב סביבת העבודה חייב להיות נתיב מוחלט", "Laluan ruang kerja mestilah laluan mutlak",
	},
	"不能将系统根目录作为工作区": {
		"不能將系統根目錄作為工作區", "Cannot use the system root directory as a workspace", "システムのルートディレクトリはワークスペースに指定できません", "Sistem kök dizini çalışma alanı olarak kullanılamaz",
		"Không thể dùng thư mục gốc hệ thống làm không gian làm việc", "시스템 루트 디렉터리는 작업 영역으로 사용할 수 없습니다", "Não é possível usar o diretório raiz do sistema como espaço de trabalho", "Нельзя использовать корневую директорию системы как рабочую область",
		"No se puede usar el directorio raíz del sistema como espacio de trabajo", "Das System-Stammverzeichnis kann nicht als Arbeitsbereich verwendet werden", "Impossible d'utiliser la racine du système comme espace de travail", "Tidak dapat menggunakan direktori akar sistem sebagai ruang kerja",
		"ไม่สามารถใช้ไดเรกทอรีรากของระบบเป็นพื้นที่ทำงานได้", "Impossibile usare la directory radice di sistema come area di lavoro", "Nie można użyć katalogu głównego systemu jako obszaru roboczego", "لا يمكن استخدام الدليل الجذري للنظام كمساحة عمل",
		"Не можна використовувати кореневий каталог системи як робочу область", "לא ניתן להשתמש בתיקיית השורש של המערכת כסביבת עבודה", "Tidak boleh menggunakan direktori akar sistem sebagai ruang kerja",
	},
	"工作区路径不在允许访问的目录范围内": {
		"工作區路徑不在允許存取的目錄範圍內", "Workspace path is outside allowed directories", "ワークスペースパスが許可されたディレクトリ範囲外です", "Çalışma alanı yolu izin verilen dizinlerin dışında",
		"Đường dẫn không gian làm việc nằm ngoài phạm vi thư mục được phép", "작업 영역 경로가 허용된 디렉터리 범위를 벗어났습니다", "O caminho do espaço de trabalho está fora dos diretórios permitidos", "Путь к рабочей области выходит за пределы разрешённых директорий",
		"La ruta del espacio de trabajo está fuera de los directorios permitidos", "Der Arbeitsbereichspfad liegt außerhalb der erlaubten Verzeichnisse", "Le chemin de l'espace de travail est hors des répertoires autorisés", "Jalur ruang kerja berada di luar direktori yang diizinkan",
		"เส้นทางพื้นที่ทำงานอยู่นอกขอบเขตโฟลเดอร์ที่อนุญาต", "Il percorso dell'area di lavoro è fuori dalle directory consentite", "Ścieżka obszaru roboczego znajduje się poza dozwolonymi katalogami", "مسار مساحة العمل خارج المجلدات المسموح بالوصول إليها",
		"Шлях до робочої області виходить за межі дозволених каталогів", "נתיב סביבת העבודה מחוץ לתיקיות המורשות", "Laluan ruang kerja di luar direktori yang dibenarkan",
	},
	"工作区路径不是目录": {
		"工作區路徑不是目錄", "Workspace path is not a directory", "ワークスペースパスはディレクトリではありません", "Çalışma alanı yolu bir dizin değil",
		"Đường dẫn không gian làm việc không phải là thư mục", "작업 영역 경로가 디렉터리가 아닙니다", "O caminho do espaço de trabalho não é um diretório", "Путь к рабочей области не является директорией",
		"La ruta del espacio de trabajo no es un directorio", "Der Arbeitsbereichspfad ist kein Verzeichnis", "Le chemin de l'espace de travail n'est pas un répertoire", "Jalur ruang kerja bukan direktori",
		"เส้นทางพื้นที่ทำงานไม่ใช่โฟลเดอร์", "Il percorso dell'area di lavoro non è una directory", "Ścieżka obszaru roboczego nie jest katalogiem", "مسار مساحة العمل ليس مجلداً",
		"Шлях до робочої області не є каталогом", "נתיב סביבת העבודה אינו תיקייה", "Laluan ruang kerja bukan direktori",
	},
	"工作区目录不存在": {
		"工作區目錄不存在", "Workspace directory does not exist", "ワークスペースディレクトリが存在しません", "Çalışma alanı dizini bulunamadı",
		"Thư mục không gian làm việc không tồn tại", "작업 영역 디렉터리가 존재하지 않습니다", "O diretório do espaço de trabalho não existe", "Директория рабочей области не существует",
		"El directorio del espacio de trabajo no existe", "Das Arbeitsbereichsverzeichnis existiert nicht", "Le répertoire de l'espace de travail n'existe pas", "Direktori ruang kerja tidak ada",
		"ไม่พบโฟลเดอร์พื้นที่ทำงาน", "La directory dell'area di lavoro non esiste", "Katalog obszaru roboczego nie istnieje", "مجلد مساحة العمل غير موجود",
		"Каталог робочої області не існує", "תיקיית סביבת העבודה אינה קיימת", "Direktori ruang kerja tidak wujud",
	},
	"拒绝操作符号链接目标": {
		"拒絕操作符號連結目標", "Refusing to operate on symbolic link target", "シンボリックリンク対象への操作は拒否されました", "Sembolik bağlantı hedefinde işlem reddedildi",
		"Từ chối thao tác trên mục tiêu liên kết tượng trưng", "심볼릭 링크 대상에 대한 작업이 거부되었습니다", "Recusado operar no destino de link simbólico", "Операция над целью символической ссылки отклонена",
		"Se rechazó operar sobre un destino de enlace simbólico", "Operation auf symbolischem Linkziel abgelehnt", "Opération refusée sur une cible de lien symbolique", "Menolak operasi pada target tautan simbolis",
		"ปฏิเสธการดำเนินการกับเป้าหมายลิงก์สัญลักษณ์", "Operazione rifiutata su destinazione collegamento simbolico", "Odmowa operacji na celu dowiązania symbolicznego", "تم رفض العملية على هدف الرابط الرمزي",
		"Відхилено операцію над ціллю символічного посилання", "הפעולה על יעד קישור סימבולי נדחתה", "Operasi pada sasaran pautan simbolik ditolak",
	},

	// Git actions
	"该会话的工作区不是 Git 仓库": {
		"此工作階段的工作區不是 Git 儲存庫", "This session's workspace is not a Git repository", "このセッションのワークスペースは Git リポジトリではありません", "Bu oturumun çalışma alanı bir Git deposu değil",
		"Không gian làm việc của phiên này không phải là kho Git", "이 세션의 작업 영역은 Git 저장소가 아닙니다", "O espaço de trabalho desta sessão não é um repositório Git", "Рабочая область этой сессии не является Git-репозиторием",
		"El espacio de trabajo de esta sesión no es un repositorio Git", "Der Arbeitsbereich dieser Sitzung ist kein Git-Repository", "L'espace de travail de cette session n'est pas un dépôt Git", "Ruang kerja sesi ini bukan repositori Git",
		"พื้นที่ทำงานของเซสชันนี้ไม่ใช่ที่เก็บ Git", "L'area di lavoro di questa sessione non è un repository Git", "Obszar roboczy tej sesji nie jest repozytorium Git", "مساحة عمل هذه الجلسة ليست مستودع Git",
		"Робоча область цієї сесії не є Git-репозиторієм", "סביבת העבודה של שיחה זו אינה מאגר Git", "Ruang kerja sesi ini bukan repositori Git",
	},
	"提交信息不能为空": {
		"提交訊息不可為空", "Commit message cannot be empty", "コミットメッセージを入力してください", "Commit mesajı boş olamaz",
		"Nội dung commit không được để trống", "커밋 메시지는 비워 둘 수 없습니다", "A mensagem de commit não pode ficar vazia", "Сообщение коммита не может быть пустым",
		"El mensaje de commit no puede estar vacío", "Die Commit-Nachricht darf nicht leer sein", "Le message de commit ne peut pas être vide", "Pesan commit tidak boleh kosong",
		"ข้อความคอมมิตต้องไม่ว่างเปล่า", "Il messaggio di commit non può essere vuoto", "Komunikat commita nie może być pusty", "لا يمكن أن تكون رسالة الالتزام فارغة",
		"Повідомлення коміту не може бути порожнім", "הודעת הקומיט לא יכולה להיות ריקה", "Mesej komit tidak boleh kosong",
	},
	"提交信息过长": {
		"提交訊息過長", "Commit message is too long", "コミットメッセージが長すぎます", "Commit mesajı çok uzun",
		"Nội dung commit quá dài", "커밋 메시지가 너무 깁니다", "A mensagem de commit é muito longa", "Сообщение коммита слишком длинное",
		"El mensaje de commit es demasiado largo", "Die Commit-Nachricht ist zu lang", "Le message de commit est trop long", "Pesan commit terlalu panjang",
		"ข้อความคอมมิตยาวเกินไป", "Il messaggio di commit è troppo lungo", "Komunikat commita jest za długi", "رسالة الالتزام طويلة جداً",
		"Повідомлення коміту занадто довге", "הודעת הקומיט ארוכה מדי", "Mesej komit terlalu panjang",
	},
	"没有可提交的改动": {
		"沒有可提交的變更", "No changes to commit", "コミット対象の変更がありません", "Commit edilecek değişiklik yok",
		"Không có thay đổi nào để commit", "커밋할 변경 사항이 없습니다", "Nenhuma alteração para fazer commit", "Нет изменений для коммита",
		"No hay cambios para hacer commit", "Keine Änderungen zum Committen vorhanden", "Aucune modification à committer", "Tidak ada perubahan untuk di-commit",
		"ไม่มีการเปลี่ยนแปลงสำหรับคอมมิต", "Nessuna modifica da committare", "Brak zmian do zatwierdzenia", "لا توجد تغييرات للالتزام بها",
		"Немає змін для коміту", "אין שינויים לביצוע קומיט", "Tiada perubahan untuk dikomit",
	},
	"当前处于游离 HEAD，无法推送": {
		"目前處於分離 HEAD 狀態，無法推送", "Detached HEAD state — cannot push", "現在 detached HEAD 状態のためプッシュできません", "Ayrılmış HEAD durumunda push yapılamaz",
		"Đang ở trạng thái detached HEAD, không thể đẩy lên", "분리된 HEAD 상태에서는 푸시할 수 없습니다", "HEAD desanexado — não é possível fazer push", "Отсоединённый HEAD — отправка (push) невозможна",
		"Estado HEAD desacoplado: no se puede hacer push", "Getrennter HEAD-Zustand — Push nicht möglich", "État HEAD détaché — impossible de pousser", "Status HEAD terlepas — tidak dapat push",
		"อยู่ในสถานะ detached HEAD ไม่สามารถพุชได้", "Stato HEAD scollegato: impossibile eseguire il push", "Stan odłączonego HEAD — nie można wypchnąć", "حالة HEAD منفصلة — تعذر الدفع",
		"Стан від'єднаного HEAD — неможливо виконати push", "מצב HEAD מנותק — לא ניתן לבצע push", "Keadaan HEAD terpisah — tidak dapat push",
	},
	"该会话没有关联的工作区（独立对话）": {
		"此工作階段沒有關聯的工作區（獨立對話）", "This session has no linked workspace (standalone chat)", "このセッションには関連ワークスペースがありません（単独チャット）", "Bu oturumun bağlı çalışma alanı yok (bağımsız sohbet)",
		"Phiên này không gắn với không gian làm việc nào (trò chuyện độc lập)", "이 세션에는 연결된 작업 영역이 없습니다 (독립 대화)", "Esta sessão não tem espaço de trabalho vinculado (conversa independente)", "Эта сессия не связана с рабочей областью (отдельный чат)",
		"Esta sesión no tiene un espacio de trabajo vinculado (chat independiente)", "Diese Sitzung hat keinen verknüpften Arbeitsbereich (Einzelchat)", "Cette session n'a aucun espace de travail lié (chat autonome)", "Sesi ini tidak memiliki ruang kerja tertaut (obrolan mandiri)",
		"เซสชันนี้ไม่ได้เชื่อมโยงกับพื้นที่ทำงาน (แชทอิสระ)", "Questa sessione non ha un'area di lavoro collegata (chat autonoma)", "Ta sesja nie ma powiązanego obszaru roboczego (niezależny czat)", "هذه الجلسة غير مرتبطة بمساحة عمل (محادثة مستقلة)",
		"Ця сесія не пов'язана з робочою областю (окремий чат)", "לשיחה זו אין סביבת עבודה מקושרת (שיחה עצמאית)", "Sesi ini tiada ruang kerja dipautkan (sembang kendiri)",
	},

	// Image validation
	"图片文件为空": {
		"圖片檔案為空", "Image file is empty", "画像ファイルが空です", "Görsel dosyası boş",
		"Tệp hình ảnh trống", "이미지 파일이 비어 있습니다", "O arquivo de imagem está vazio", "Файл изображения пуст",
		"El archivo de imagen está vacío", "Bilddatei ist leer", "Le fichier image est vide", "File gambar kosong",
		"ไฟล์รูปภาพว่างเปล่า", "Il file immagine è vuoto", "Plik obrazu jest pusty", "ملف الصورة فارغ",
		"Файл зображення порожній", "קובץ התמונה ריק", "Fail imej kosong",
	},
	"PNG 图片文件头已损坏，请重新选择": {
		"PNG 圖片檔頭已損毀，請重新選擇", "PNG image header is corrupted, please choose another image", "PNG 画像のヘッダーが破損しています。選び直してください", "PNG görsel başlığı bozuk, lütfen yeniden seçin",
		"Phần đầu tệp ảnh PNG bị hỏng, vui lòng chọn lại", "PNG 이미지 헤더가 손상되었습니다. 다시 선택해 주세요", "Cabeçalho da imagem PNG corrompido, escolha novamente", "Заголовок PNG-изображения повреждён, выберите файл заново",
		"La cabecera de la imagen PNG está dañada, vuelve a elegirla", "PNG-Bildheader ist beschädigt, bitte neu auswählen", "En-tête d'image PNG corrompu, veuillez réessayer", "Header gambar PNG rusak, silakan pilih ulang",
		"ส่วนหัวของไฟล์ภาพ PNG เสียหาย กรุณาเลือกใหม่", "Intestazione immagine PNG danneggiata, seleziona di nuovo", "Nagłówek obrazu PNG jest uszkodzony, wybierz ponownie", "ترويسة صورة PNG تالفة، يرجى إعادة الاختيار",
		"Заголовок PNG-зображення пошкоджено, виберіть інший файл", "כותרת תמונת ה-PNG פגומה, אנא בחר מחדש", "Pengepala imej PNG rosak, sila pilih semula",
	},
	"PNG 图片已截断或不完整（缺少 IEND 结束标记），请重新上传": {
		"PNG 圖片已截斷或不完整（缺少 IEND 結束標記），請重新上傳", "PNG image is truncated or incomplete (missing IEND marker), please upload again", "PNG 画像が途中で切れているか不完全です（IEND 終端なし）。再アップロードしてください", "PNG görseli kesilmiş veya eksik (IEND son işareti yok), lütfen yeniden yükleyin",
		"Ảnh PNG bị cắt cụt hoặc chưa đầy đủ (thiếu dấu kết thúc IEND), vui lòng tải lên lại", "PNG 이미지가 잘렸거나 불완전합니다(IEND 끝 마커 누락). 다시 업로드해 주세요", "Imagem PNG truncada ou incompleta (marcador IEND ausente), envie novamente", "PNG-изображение обрезано или неполно (нет маркера IEND), загрузите его повторно",
		"La imagen PNG está truncada o incompleta (falta el marcador IEND), vuelve a subirla", "PNG-Bild ist abgeschnitten oder unvollständig (IEND-Markierung fehlt), bitte erneut hochladen", "Image PNG tronquée ou incomplète (marqueur IEND manquant), veuillez réessayer", "Gambar PNG terpotong atau tidak lengkap (penanda IEND hilang), silakan unggah ulang",
		"ไฟล์ภาพ PNG ถูกตัดทอนหรือไม่สมบูรณ์ (ขาดเครื่องหมาย IEND) กรุณาอัปโหลดใหม่", "Immagine PNG troncata o incompleta (marcatore IEND mancante), ricarica il file", "Obraz PNG jest ucięty lub niekompletny (brak znacznika IEND), prześlij ponownie", "صورة PNG مقطوعة أو غير مكتملة (علامة IEND مفقودة)، يرجى إعادة الرفع",
		"PNG-зображення обрізане або неповне (відсутній маркер IEND), завантажте ще раз", "תמונת ה-PNG קטועה או לא שלמה (חסר סמן IEND), אנא העלה מחדש", "Imej PNG terpotong atau tidak lengkap (penanda IEND tiada), sila muat naik semula",
	},
	"JPEG 图片已损坏，请重新选择": {
		"JPEG 圖片已損毀，請重新選擇", "JPEG image is corrupted, please choose another image", "JPEG 画像が破損しています。選び直してください", "JPEG görseli bozuk, lütfen yeniden seçin",
		"Ảnh JPEG bị hỏng, vui lòng chọn lại", "JPEG 이미지가 손상되었습니다. 다시 선택해 주세요", "Imagem JPEG corrompida, escolha novamente", "JPEG-изображение повреждено, выберите файл заново",
		"La imagen JPEG está dañada, vuelve a elegirla", "JPEG-Bild ist beschädigt, bitte neu auswählen", "Image JPEG corrompue, veuillez réessayer", "Gambar JPEG rusak, silakan pilih ulang",
		"ไฟล์ภาพ JPEG เสียหาย กรุณาเลือกใหม่", "Immagine JPEG danneggiata, seleziona di nuovo", "Obraz JPEG jest uszkodzony, wybierz ponownie", "صورة JPEG تالفة، يرجى إعادة الاختيار",
		"JPEG-зображення пошкоджено, виберіть інший файл", "תמונת ה-JPEG פגומה, אנא בחר מחדש", "Imej JPEG rosak, sila pilih semula",
	},
	"JPEG 图片已截断或不完整（缺少 EOI 结束标记），请重新上传": {
		"JPEG 圖片已截斷或不完整（缺少 EOI 結束標記），請重新上傳", "JPEG image is truncated or incomplete (missing EOI marker), please upload again", "JPEG 画像が途中で切れているか不完全です（EOI 終端なし）。再アップロードしてください", "JPEG görseli kesilmiş veya eksik (EOI son işareti yok), lütfen yeniden yükleyin",
		"Ảnh JPEG bị cắt cụt hoặc chưa đầy đủ (thiếu dấu kết thúc EOI), vui lòng tải lên lại", "JPEG 이미지가 잘렸거나 불완전합니다(EOI 끝 마커 누락). 다시 업로드해 주세요", "Imagem JPEG truncada ou incompleta (marcador EOI ausente), envie novamente", "JPEG-изображение обрезано или неполно (нет маркера EOI), загрузите его повторно",
		"La imagen JPEG está truncada o incompleta (falta el marcador EOI), vuelve a subirla", "JPEG-Bild ist abgeschnitten oder unvollständig (EOI-Markierung fehlt), bitte erneut hochladen", "Image JPEG tronquée ou incomplète (marqueur EOI manquant), veuillez réessayer", "Gambar JPEG terpotong atau tidak lengkap (penanda EOI hilang), silakan unggah ulang",
		"ไฟล์ภาพ JPEG ถูกตัดทอนหรือไม่สมบูรณ์ (ขาดเครื่องหมาย EOI) กรุณาอัปโหลดใหม่", "Immagine JPEG troncata o incompleta (marcatore EOI mancante), ricarica il file", "Obraz JPEG jest ucięty lub niekompletny (brak znacznika EOI), prześlij ponownie", "صورة JPEG مقطوعة أو غير مكتملة (علامة EOI مفقودة)، يرجى إعادة الرفع",
		"JPEG-зображення обрізане або неповне (відсутній маркер EOI), завантажте ще раз", "תמונת ה-JPEG קטועה או לא שלמה (חסר סמן EOI), אנא העלה מחדש", "Imej JPEG terpotong atau tidak lengkap (penanda EOI tiada), sila muat naik semula",
	},
	"GIF 图片已损坏，请重新选择": {
		"GIF 圖片已損毀，請重新選擇", "GIF image is corrupted, please choose another image", "GIF 画像が破損しています。選び直してください", "GIF görseli bozuk, lütfen yeniden seçin",
		"Ảnh GIF bị hỏng, vui lòng chọn lại", "GIF 이미지가 손상되었습니다. 다시 선택해 주세요", "Imagem GIF corrompida, escolha novamente", "GIF-изображение повреждено, выберите файл заново",
		"La imagen GIF está dañada, vuelve a elegirla", "GIF-Bild ist beschädigt, bitte neu auswählen", "Image GIF corrompue, veuillez réessayer", "Gambar GIF rusak, silakan pilih ulang",
		"ไฟล์ภาพ GIF เสียหาย กรุณาเลือกใหม่", "Immagine GIF danneggiata, seleziona di nuovo", "Obraz GIF jest uszkodzony, wybierz ponownie", "صورة GIF تالفة، يرجى إعادة الاختيار",
		"GIF-зображення пошкоджено, виберіть інший файл", "תמונת ה-GIF פגומה, אנא בחר מחדש", "Imej GIF rosak, sila pilih semula",
	},
	"GIF 图片已截断或不完整，请重新上传": {
		"GIF 圖片已截斷或不完整，請重新上傳", "GIF image is truncated or incomplete, please upload again", "GIF 画像が不完全です。再アップロードしてください", "GIF görseli kesilmiş veya eksik, lütfen yeniden yükleyin",
		"Ảnh GIF bị cắt cụt hoặc chưa đầy đủ, vui lòng tải lên lại", "GIF 이미지가 잘렸거나 불완전합니다. 다시 업로드해 주세요", "Imagem GIF truncada ou incompleta, envie novamente", "GIF-изображение обрезано или неполно, загрузите его повторно",
		"La imagen GIF está truncada o incompleta, vuelve a subirla", "GIF-Bild ist abgeschnitten oder unvollständig, bitte erneut hochladen", "Image GIF tronquée ou incomplète, veuillez réessayer", "Gambar GIF terpotong atau tidak lengkap, silakan unggah ulang",
		"ไฟล์ภาพ GIF ถูกตัดทอนหรือไม่สมบูรณ์ กรุณาอัปโหลดใหม่", "Immagine GIF troncata o incompleta, ricarica il file", "Obraz GIF jest ucięty lub niekompletny, prześlij ponownie", "صورة GIF مقطوعة أو غير مكتملة، يرجى إعادة الرفع",
		"GIF-зображення обрізане або неповне, завантажте ще раз", "תמונת ה-GIF קטועה או לא שלמה, אנא העלה מחדש", "Imej GIF terpotong atau tidak lengkap, sila muat naik semula",
	},
	"WebP 图片已截断或不完整，请重新上传": {
		"WebP 圖片已截斷或不完整，請重新上傳", "WebP image is truncated or incomplete, please upload again", "WebP 画像が不完全です。再アップロードしてください", "WebP görseli kesilmiş veya eksik, lütfen yeniden yükleyin",
		"Ảnh WebP bị cắt cụt hoặc chưa đầy đủ, vui lòng tải lên lại", "WebP 이미지가 잘렸거나 불완전합니다. 다시 업로드해 주세요", "Imagem WebP truncada ou incompleta, envie novamente", "WebP-изображение обрезано или неполно, загрузите его повторно",
		"La imagen WebP está truncada o incompleta, vuelve a subirla", "WebP-Bild ist abgeschnitten oder unvollständig, bitte erneut hochladen", "Image WebP tronquée ou incomplète, veuillez réessayer", "Gambar WebP terpotong atau tidak lengkap, silakan unggah ulang",
		"ไฟล์ภาพ WebP ถูกตัดทอนหรือไม่สมบูรณ์ กรุณาอัปโหลดใหม่", "Immagine WebP troncata o incompleta, ricarica il file", "Obraz WebP jest ucięty lub niekompletny, prześlij ponownie", "صورة WebP مقطوعة أو غير مكتملة، يرجى إعادة الرفع",
		"WebP-зображення обрізане або неповне, завантажте ще раз", "תמונת ה-WebP קטועה או לא שלמה, אנא העלה מחדש", "Imej WebP terpotong atau tidak lengkap, sila muat naik semula",
	},
	"WebP 图片格式头已损坏，请重新选择": {
		"WebP 圖片格式檔頭已損毀，請重新選擇", "WebP image header is corrupted, please choose another image", "WebP 画像のヘッダーが破損しています。選び直してください", "WebP görsel başlığı bozuk, lütfen yeniden seçin",
		"Phần đầu định dạng ảnh WebP bị hỏng, vui lòng chọn lại", "WebP 이미지 헤더가 손상되었습니다. 다시 선택해 주세요", "Cabeçalho da imagem WebP corrompido, escolha novamente", "Заголовок WebP-изображения повреждён, выберите файл заново",
		"La cabecera de la imagen WebP está dañada, vuelve a elegirla", "WebP-Bildheader ist beschädigt, bitte neu auswählen", "En-tête d'image WebP corrompu, veuillez réessayer", "Header gambar WebP rusak, silakan pilih ulang",
		"ส่วนหัวของไฟล์ภาพ WebP เสียหาย กรุณาเลือกใหม่", "Intestazione immagine WebP danneggiata, seleziona di nuovo", "Nagłówek obrazu WebP jest uszkodzony, wybierz ponownie", "ترويسة صورة WebP تالفة، يرجى إعادة الاختيار",
		"Заголовок WebP-зображення пошкоджено, виберіть інший файл", "כותרת תמונת ה-WebP פגומה, אנא בחר מחדש", "Pengepala imej WebP rosak, sila pilih semula",
	},
	"BMP 图片已截断或不完整，请重新上传": {
		"BMP 圖片已截斷或不完整，請重新上傳", "BMP image is truncated or incomplete, please upload again", "BMP 画像が不完全です。再アップロードしてください", "BMP görseli kesilmiş veya eksik, lütfen yeniden yükleyin",
		"Ảnh BMP bị cắt cụt hoặc chưa đầy đủ, vui lòng tải lên lại", "BMP 이미지가 잘렸거나 불완전합니다. 다시 업로드해 주세요", "Imagem BMP truncada ou incompleta, envie novamente", "BMP-изображение обрезано или неполно, загрузите его повторно",
		"La imagen BMP está truncada o incompleta, vuelve a subirla", "BMP-Bild ist abgeschnitten oder unvollständig, bitte erneut hochladen", "Image BMP tronquée ou incomplète, veuillez réessayer", "Gambar BMP terpotong atau tidak lengkap, silakan unggah ulang",
		"ไฟล์ภาพ BMP ถูกตัดทอนหรือไม่สมบูรณ์ กรุณาอัปโหลดใหม่", "Immagine BMP troncata o incompleta, ricarica il file", "Obraz BMP jest ucięty lub niekompletny, prześlij ponownie", "صورة BMP مقطوعة أو غير مكتملة، يرجى إعادة الرفع",
		"BMP-зображення обрізане або неповне, завантажте ще раз", "תמונת ה-BMP קטועה או לא שלמה, אנא העלה מחדש", "Imej BMP terpotong atau tidak lengkap, sila muat naik semula",
	},
	"BMP 图片尺寸无效，请重新选择": {
		"BMP 圖片尺寸無效，請重新選擇", "BMP image dimensions are invalid, please choose another image", "BMP 画像のサイズが無効です。選び直してください", "BMP görsel boyutları geçersiz, lütfen yeniden seçin",
		"Kích thước ảnh BMP không hợp lệ, vui lòng chọn lại", "BMP 이미지 크기가 유효하지 않습니다. 다시 선택해 주세요", "Dimensões da imagem BMP inválidas, escolha novamente", "Некорректные размеры BMP-изображения, выберите файл заново",
		"Las dimensiones de la imagen BMP no son válidas, vuelve a elegirla", "BMP-Bildabmessungen sind ungültig, bitte neu auswählen", "Dimensions d'image BMP invalides, veuillez réessayer", "Dimensi gambar BMP tidak valid, silakan pilih ulang",
		"ขนาดไฟล์ภาพ BMP ไม่ถูกต้อง กรุณาเลือกใหม่", "Dimensioni immagine BMP non valide, seleziona di nuovo", "Nieprawidłowe wymiary obrazu BMP, wybierz ponownie", "أبعاد صورة BMP غير صالحة، يرجى إعادة الاختيار",
		"Некоректні розміри BMP-зображення, виберіть інший файл", "ממדי תמונת ה-BMP אינם תקינים, אנא בחר מחדש", "Dimensi imej BMP tidak sah, sila pilih semula",
	},
	"HEIC/AVIF 图片已截断或不完整，请重新上传": {
		"HEIC/AVIF 圖片已截斷或不完整，請重新上傳", "HEIC/AVIF image is truncated or incomplete, please upload again", "HEIC/AVIF 画像が不完全です。再アップロードしてください", "HEIC/AVIF görseli kesilmiş veya eksik, lütfen yeniden yükleyin",
		"Ảnh HEIC/AVIF bị cắt cụt hoặc chưa đầy đủ, vui lòng tải lên lại", "HEIC/AVIF 이미지가 잘렸거나 불완전합니다. 다시 업로드해 주세요", "Imagem HEIC/AVIF truncada ou incompleta, envie novamente", "Изображение HEIC/AVIF обрезано или неполно, загрузите его повторно",
		"La imagen HEIC/AVIF está truncada o incompleta, vuelve a subirla", "HEIC/AVIF-Bild ist abgeschnitten oder unvollständig, bitte erneut hochladen", "Image HEIC/AVIF tronquée ou incomplète, veuillez réessayer", "Gambar HEIC/AVIF terpotong atau tidak lengkap, silakan unggah ulang",
		"ไฟล์ภาพ HEIC/AVIF ถูกตัดทอนหรือไม่สมบูรณ์ กรุณาอัปโหลดใหม่", "Immagine HEIC/AVIF troncata o incompleta, ricarica il file", "Obraz HEIC/AVIF jest ucięty lub niekompletny, prześlij ponownie", "صورة HEIC/AVIF مقطوعة أو غير مكتملة، يرجى إعادة الرفع",
		"Зображення HEIC/AVIF обрізане або неповне, завантажте ще раз", "תמונת ה-HEIC/AVIF קטועה או לא שלמה, אנא העלה מחדש", "Imej HEIC/AVIF terpotong atau tidak lengkap, sila muat naik semula",
	},
	"图片文件已损坏或格式不受支持，请重新选择": {
		"圖片檔案已損毀或格式不受支援，請重新選擇", "Image file is corrupted or unsupported, please choose another image", "画像ファイルが破損しているか未対応の形式です。選び直してください", "Görsel dosyası bozuk veya desteklenmiyor, lütfen yeniden seçin",
		"Tệp hình ảnh bị hỏng hoặc định dạng không được hỗ trợ, vui lòng chọn lại", "이미지 파일이 손상되었거나 지원되지 않는 형식입니다. 다시 선택해 주세요", "Arquivo de imagem corrompido ou formato não suportado, escolha novamente", "Файл изображения повреждён или формат не поддерживается, выберите другой файл",
		"El archivo de imagen está dañado o el formato no es compatible, vuelve a elegirlo", "Bilddatei ist beschädigt oder nicht unterstützt, bitte neu auswählen", "Fichier image corrompu ou format non pris en charge, veuillez réessayer", "File gambar rusak atau format tidak didukung, silakan pilih ulang",
		"ไฟล์รูปภาพเสียหายหรือไม่รองรับรูปแบบนี้ กรุณาเลือกใหม่", "File immagine danneggiato o formato non supportato, seleziona di nuovo", "Plik obrazu jest uszkodzony lub nieobsługiwany, wybierz ponownie", "ملف الصورة تالف أو التنسيق غير مدعوم، يرجى إعادة الاختيار",
		"Файл зображення пошкоджено або формат не підтримується, виберіть інший файл", "קובץ התמונה פגום או שאינו נתמך, אנא בחר מחדש", "Fail imej rosak atau format tidak disokong, sila pilih semula",
	},
	"图片数据为空": {
		"圖片資料為空", "Image data is empty", "画像データが空です", "Görsel verisi boş",
		"Dữ liệu hình ảnh trống", "이미지 데이터가 비어 있습니다", "Os dados da imagem estão vazios", "Данные изображения пусты",
		"Los datos de la imagen están vacíos", "Bilddaten sind leer", "Les données d'image sont vides", "Data gambar kosong",
		"ข้อมูลรูปภาพว่างเปล่า", "I dati dell'immagine sono vuoti", "Dane obrazu są puste", "بيانات الصورة فارغة",
		"Дані зображення порожні", "נתוני התמונה ריקים", "Data imej kosong",
	},
	"图片 Base64 编码已损坏，请重新选择后发送": {
		"圖片 Base64 編碼已損毀，請重新選擇後傳送", "Image Base64 data is corrupted, please reselect and send again", "画像の Base64 データが破損しています。選び直して送信してください", "Görsel Base64 verisi bozuk, lütfen yeniden seçip gönderin",
		"Dữ liệu Base64 của ảnh bị hỏng, vui lòng chọn lại rồi gửi", "이미지 Base64 데이터가 손상되었습니다. 다시 선택하여 전송해 주세요", "Codificação Base64 da imagem corrompida, selecione novamente e envie", "Данные Base64 изображения повреждены, выберите файл заново и отправьте",
		"La codificación Base64 de la imagen está dañada, vuelve a seleccionarla y enviarla", "Base64-Daten des Bildes sind beschädigt, bitte neu auswählen und senden", "Encodage Base64 de l'image corrompu, veuillez la resélectionner", "Pengkodean Base64 gambar rusak, silakan pilih ulang lalu kirim",
		"ข้อมูล Base64 ของรูปภาพเสียหาย กรุณาเลือกใหม่แล้วส่งอีกครั้ง", "Codifica Base64 dell'immagine danneggiata, seleziona di nuovo e invia", "Kodowanie Base64 obrazu jest uszkodzone, wybierz ponownie i wyślij", "ترميز Base64 للصورة تالف، يرجى إعادة الاختيار والإرسال",
		"Кодування Base64 зображення пошкоджено, виберіть файл заново та надішліть", "קידוד ה-Base64 של התמונה פגום, אנא בחר מחדש ושלח", "Pengekodan Base64 imej rosak, sila pilih semula dan hantar",
	},
	"图片数据为空，请重新选择": {
		"圖片資料為空，請重新選擇", "Image data is empty, please choose another image", "画像データが空です。選び直してください", "Görsel verisi boş, lütfen yeniden seçin",
		"Dữ liệu hình ảnh trống, vui lòng chọn lại", "이미지 데이터가 비어 있습니다. 다시 선택해 주세요", "Dados da imagem vazios, escolha novamente", "Данные изображения пусты, выберите файл заново",
		"Los datos de la imagen están vacíos, vuelve a elegirla", "Bilddaten sind leer, bitte neu auswählen", "Données d'image vides, veuillez réessayer", "Data gambar kosong, silakan pilih ulang",
		"ข้อมูลรูปภาพว่างเปล่า กรุณาเลือกใหม่", "Dati dell'immagine vuoti, seleziona di nuovo", "Dane obrazu są puste, wybierz ponownie", "بيانات الصورة فارغة، يرجى إعادة الاختيار",
		"Дані зображення порожні, виберіть інший файл", "נתוני התמונה ריקים, אנא בחר מחדש", "Data imej kosong, sila pilih semula",
	},

	// Context / Fork / Workspace registration
	"会话引用": {
		"對話引用", "Session reference", "会話参照", "Oturum referansı",
		"Tham chiếu phiên", "세션 참조", "Referência de sessão", "Ссылка на сессию",
		"Referencia de sesión", "Sitzungsverweis", "Référence de session", "Referensi sesi",
		"การอ้างอิงเซสชัน", "Riferimento sessione", "Odniesienie do sesji", "مرجع الجلسة",
		"Посилання на сесію", "הפניית שיחה", "Rujukan sesi",
	},
	"历史会话": {
		"歷史對話", "Past session", "過去の会話", "Geçmiş oturum",
		"Phiên trước đây", "이전 세션", "Sessão anterior", "Прошлая сессия",
		"Sesión anterior", "Frühere Sitzung", "Session précédente", "Sesi sebelumnya",
		"เซสชันที่ผ่านมา", "Sessione precedente", "Poprzednia sesja", "جلسة سابقة",
		"Минула сесія", "שיחה קודמת", "Sesi terdahulu",
	},
	"无效的请求体": {
		"無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi",
		"Nội dung yêu cầu không hợp lệ", "잘못된 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса",
		"Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid",
		"เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح",
		"Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah",
	},
	"缺少 cascadeId": {
		"缺少 cascadeId", "Missing cascadeId", "cascadeId がありません", "cascadeId eksik",
		"Thiếu cascadeId", "cascadeId가 누락되었습니다", "cascadeId ausente", "Отсутствует cascadeId",
		"Falta cascadeId", "cascadeId fehlt", "cascadeId manquant", "cascadeId tidak ada",
		"ขาด cascadeId", "cascadeId mancante", "Brak cascadeId", "معامل cascadeId مفقود",
		"Відсутній cascadeId", "חסר cascadeId", "Tiada cascadeId",
	},
	"上游分叉响应解析失败": {
		"上游分岔回應解析失敗", "Failed to parse upstream fork response", "上流のフォーク応答の解析に失敗しました", "Üst akış çatallama yanıtı ayrıştırılamadı",
		"Không thể phân tích phản hồi phân nhánh từ máy chủ", "업스트림 분기 응답 파싱에 실패했습니다", "Falha ao analisar a resposta de ramificação do upstream", "Не удалось разобрать ответ ветвления от сервера",
		"Error al analizar la respuesta de bifurcación", "Upstream-Fork-Antwort konnte nicht analysiert werden", "Échec de l'analyse de la réponse de bifurcation", "Gagal mengurai respons percabangan upstream",
		"แยกวิเคราะห์การตอบกลับการแยกสาขาไม่สำเร็จ", "Impossibile analizzare la risposta di fork upstream", "Nie udało się sparsować odpowiedzi rozgałęzienia", "فشل تحليل استجابة التفريع",
		"Не вдалося розібрати відповідь розгалуження", "נכשל פענוח תגובת הפיצול מהשרת", "Gagal menghurai respons cabang hulu",
	},
	"缺少 repoUri": {
		"缺少 repoUri", "Missing repoUri", "repoUri がありません", "repoUri eksik",
		"Thiếu repoUri", "repoUri가 누락되었습니다", "repoUri ausente", "Отсутствует repoUri",
		"Falta repoUri", "repoUri fehlt", "repoUri manquant", "repoUri tidak ada",
		"ขาด repoUri", "repoUri mancante", "Brak repoUri", "معامل repoUri مفقود",
		"Відсутній repoUri", "חסר repoUri", "Tiada repoUri",
	},
	"无效的 worktree 名称": {
		"無效的 worktree 名稱", "Invalid worktree name", "無効な worktree 名です", "Geçersiz worktree adı",
		"Tên worktree không hợp lệ", "잘못된 worktree 이름입니다", "Nome de worktree inválido", "Некорректное имя worktree",
		"Nombre de worktree no válido", "Ungültiger Worktree-Name", "Nom de worktree invalide", "Nama worktree tidak valid",
		"ชื่อ worktree ไม่ถูกต้อง", "Nome worktree non valido", "Nieprawidłowa nazwa worktree", "اسم worktree غير صالح",
		"Некоректна назва worktree", "שם worktree לא תקין", "Nama worktree tidak sah",
	},
	"无效的基准分支名称": {
		"無效的基準分支名稱", "Invalid base branch name", "無効なベースブランチ名です", "Geçersiz temel dal adı",
		"Tên nhánh gốc không hợp lệ", "잘못된 기준 브랜치 이름입니다", "Nome de branch base inválido", "Некорректное имя базовой ветки",
		"Nombre de rama base no válido", "Ungültiger Basis-Branch-Name", "Nom de branche de base invalide", "Nama cabang dasar tidak valid",
		"ชื่อบรานช์พื้นฐานไม่ถูกต้อง", "Nome del branch di base non valido", "Nieprawidłowa nazwa gałęzi bazowej", "اسم الفرع الأساسي غير صالح",
		"Некоректна назва базової гілки", "שם ענף בסיס לא תקין", "Nama cabang asas tidak sah",
	},
	"无法解析该路径的 URI": {
		"無法解析此路徑的 URI", "Cannot parse path URI", "パスの URI を解析できません", "Yol URI'si ayrıştırılamadı",
		"Không thể phân tích URI của đường dẫn", "해당 경로의 URI를 파싱할 수 없습니다", "Não foi possível analisar o URI do caminho", "Не удалось разобрать URI пути",
		"No se pudo analizar el URI de la ruta", "Pfad-URI konnte nicht analysiert werden", "Impossible d'analyser l'URI du chemin", "Tidak dapat mengurai URI jalur",
		"ไม่สามารถแยกวิเคราะห์ URI ของเส้นทางได้", "Impossibile analizzare l'URI del percorso", "Nie można sparsować URI ścieżki", "تعذر تحليل URI المسار",
		"Не вдалося розібрати URI шляху", "לא ניתן לפענח את ה-URI של הנתיב", "Tidak dapat menghurai URI laluan",
	},
	"无效的文件夹名称": {
		"無效的資料夾名稱", "Invalid folder name", "無効なフォルダ名です", "Geçersiz klasör adı",
		"Tên thư mục không hợp lệ", "잘못된 폴더 이름입니다", "Nome de pasta inválido", "Некорректное имя папки",
		"Nombre de carpeta no válido", "Ungültiger Ordnername", "Nom de dossier invalide", "Nama folder tidak valid",
		"ชื่อโฟลเดอร์ไม่ถูกต้อง", "Nome cartella non valido", "Nieprawidłowa nazwa folderu", "اسم المجلد غير صالح",
		"Некоректна назва папки", "שם תיקייה לא תקין", "Nama folder tidak sah",
	},
	"请输入电脑本地路径": {
		"請輸入電腦本機路徑", "Please enter a local path on your computer", "PC のローカルパスを入力してください", "Lütfen bilgisayarda yerel bir yol girin",
		"Vui lòng nhập đường dẫn cục bộ trên máy tính", "컴퓨터의 로컬 경로를 입력해 주세요", "Digite um caminho local do computador", "Введите локальный путь на компьютере",
		"Introduce una ruta local del ordenador", "Bitte gib einen lokalen Pfad auf dem Computer ein", "Veuillez saisir un chemin local sur l'ordinateur", "Masukkan jalur lokal di komputer",
		"กรุณากรอกเส้นทางในเครื่องคอมพิวเตอร์", "Inserisci un percorso locale sul computer", "Wpisz lokalną ścieżkę na komputerze", "يرجى إدخال مسار محلي على الكمبيوتر",
		"Введіть локальний шлях на комп'ютері", "אנא הזן נתיב מקומי במחשב", "Sila masukkan laluan tempatan pada komputer",
	},
	"无法解析用户主目录 ~": {
		"無法解析使用者主目錄 ~", "Cannot resolve home directory ~", "ホームディレクトリ ~ を解決できません", "Ana dizin ~ çözümlenemedi",
		"Không thể phân giải thư mục chính ~", "사용자 홈 디렉터리 ~ 를 확인할 수 없습니다", "Não foi possível resolver o diretório inicial ~", "Не удалось раскрыть домашнюю директорию ~",
		"No se pudo resolver el directorio personal ~", "Home-Verzeichnis ~ konnte nicht aufgelöst werden", "Impossible de résoudre le répertoire personnel ~", "Tidak dapat mengurai direktori beranda ~",
		"ไม่สามารถระบุโฟลเดอร์หลัก ~ ได้", "Impossibile risolvere la directory home ~", "Nie można rozwiązać katalogu domowego ~", "تعذر تحديد الدليل الرئيسي ~",
		"Не вдалося визначити домашній каталог ~", "לא ניתן לפתור את תיקיית הבית ~", "Tidak dapat mengenal pasti direktori rumah ~",
	},
	"请输入绝对路径，例如 /Users/... 或 ~/...": {
		"請輸入絕對路徑，例如 /Users/... 或 ~/...", "Please enter an absolute path, e.g. /Users/... or ~/...", "絶対パスを入力してください（例: /Users/... または ~/...）", "Lütfen mutlak bir yol girin, ör. /Users/... veya ~/...",
		"Vui lòng nhập đường dẫn tuyệt đối, ví dụ /Users/... hoặc ~/...", "절대 경로를 입력해 주세요 (예: /Users/... 또는 ~/...)", "Digite um caminho absoluto, por exemplo /Users/... ou ~/...", "Введите абсолютный путь, например /Users/... или ~/...",
		"Introduce una ruta absoluta, p. ej. /Users/... o ~/...", "Bitte einen absoluten Pfad eingeben, z. B. /Users/... oder ~/...", "Veuillez saisir un chemin absolu, ex. /Users/... ou ~/...", "Masukkan jalur absolut, mis. /Users/... atau ~/...",
		"กรุณากรอกเส้นทางแบบเต็ม เช่น /Users/... หรือ ~/...", "Inserisci un percorso assoluto, es. /Users/... o ~/...", "Wpisz ścieżkę bezwzględną, np. /Users/... lub ~/...", "يرجى إدخال مسار مطلق، مثل /Users/... أو ~/...",
		"Введіть абсолютний шлях, наприклад /Users/... або ~/...", "אנא הזן נתיב מוחלט, לדוגמה /Users/... או ~/...", "Sila masukkan laluan mutlak, cth. /Users/... atau ~/...",
	},

	// Terminal, browser whitelist, audio dictation & TTS
	"缺少 terminalId": {
		"缺少 terminalId", "Missing terminalId", "terminalId がありません", "terminalId eksik",
		"Thiếu terminalId", "terminalId가 누락되었습니다", "terminalId ausente", "Отсутствует terminalId",
		"Falta terminalId", "terminalId fehlt", "terminalId manquant", "terminalId tidak ada",
		"ขาด terminalId", "terminalId mancante", "Brak terminalId", "معامل terminalId مفقود",
		"Відсутній terminalId", "חסר terminalId", "Tiada terminalId",
	},
	"缺少 recipient 或 content": {
		"缺少 recipient 或 content", "Missing recipient or content", "recipient または content がありません", "recipient veya content eksik",
		"Thiếu recipient hoặc content", "recipient 또는 content가 누락되었습니다", "recipient ou content ausente", "Отсутствует recipient или content",
		"Falta recipient o content", "recipient oder content fehlt", "recipient ou content manquant", "recipient atau content tidak ada",
		"ขาด recipient หรือ content", "recipient o content mancante", "Brak recipient lub content", "معامل recipient أو content مفقود",
		"Відсутній recipient або content", "חסר recipient או content", "Tiada recipient atau content",
	},
	"缺少 url": {
		"缺少 url", "Missing URL", "URL がありません", "URL eksik",
		"Thiếu URL", "URL이 누락되었습니다", "URL ausente", "Отсутствует URL",
		"Falta la URL", "URL fehlt", "URL manquante", "URL tidak ada",
		"ขาด URL", "URL mancante", "Brak adresu URL", "الرابط URL مفقود",
		"Відсутній URL", "חסרה כתובת URL", "URL tiada",
	},
	"url 过长": {
		"URL 過長", "URL is too long", "URL が長すぎます", "URL çok uzun",
		"URL quá dài", "URL이 너무 깁니다", "URL muito longa", "URL слишком длинный",
		"La URL es demasiado larga", "URL ist zu lang", "L'URL est trop longue", "URL terlalu panjang",
		"URL ยาวเกินไป", "L'URL è troppo lungo", "Adres URL jest za długi", "الرابط URL طويل جداً",
		"URL занадто довгий", "כתובת ה-URL ארוכה מדי", "URL terlalu panjang",
	},
	"url 包含非法控制字符或空白": {
		"URL 包含非法控制字元或空白", "URL contains invalid control characters or whitespace", "URL に不正な制御文字または空白が含まれています", "URL geçersiz kontrol karakterleri veya boşluk içeriyor",
		"URL chứa ký tự điều khiển hoặc khoảng trắng không hợp lệ", "URL에 잘못된 제어 문자 또는 공백이 포함되어 있습니다", "A URL contém caracteres de controle ou espaços inválidos", "URL содержит недопустимые управляющие символы или пробелы",
		"La URL contiene caracteres de control o espacios no válidos", "URL enthält ungültige Steuerzeichen oder Leerzeichen", "L'URL contient des caractères de contrôle ou espaces invalides", "URL berisi karakter kontrol atau spasi tidak valid",
		"URL มีอักขระควบคุมหรือช่องว่างที่ไม่ถูกต้อง", "L'URL contiene caratteri di controllo o spazi non validi", "URL zawiera niedozwolone znaki sterujące lub spacje", "يحتوي الرابط على أحرف تحكم أو مسافات غير صالحة",
		"URL містить неприпустимі керуючі символи або пробіли", "כתובת ה-URL מכילה תווי בקרה או רווחים לא חוקיים", "URL mengandungi aksara kawalan atau ruang kosong tidak sah",
	},
	"无效的 url": {
		"無效的 URL", "Invalid URL", "無効な URL です", "Geçersiz URL",
		"URL không hợp lệ", "잘못된 URL입니다", "URL inválida", "Некорректный URL",
		"URL no válida", "Ungültige URL", "URL invalide", "URL tidak valid",
		"URL ไม่ถูกต้อง", "URL non valido", "Nieprawidłowy adres URL", "رابط URL غير صالح",
		"Некоректний URL", "כתובת URL לא תקינה", "URL tidak sah",
	},
	"仅支持 http/https URL": {
		"僅支援 http/https URL", "Only http/https URLs are supported", "http/https URL のみ対応しています", "Yalnızca http/https URL'leri desteklenir",
		"Chỉ hỗ trợ URL http/https", "http/https URL만 지원됩니다", "Apenas URLs http/https são suportadas", "Поддерживаются только URL http/https",
		"Solo se admiten URL http/https", "Nur http/https-URLs werden unterstützt", "Seules les URL http/https sont prises en charge", "Hanya URL http/https yang didukung",
		"รองรับเฉพาะ URL แบบ http/https เท่านั้น", "Sono supportati solo URL http/https", "Obsługiwane są tylko adresy URL http/https", "يُدعم فقط روابط http/https",
		"Підтримуються лише URL http/https", "נתמכות רק כתובות http/https", "Hanya URL http/https disokong",
	},
	"url 不允许包含凭据": {
		"URL 不允許包含憑證", "URL must not contain embedded credentials", "URL に認証情報を含めることはできません", "URL kimlik bilgisi içeremez",
		"URL không được chứa thông tin xác thực", "URL에 인증 정보를 포함할 수 없습니다", "A URL não pode conter credenciais", "URL не может содержать учётные данные",
		"La URL no puede contener credenciales", "URL darf keine Zugangsdaten enthalten", "L'URL ne doit pas contenir d'identifiants", "URL tidak boleh berisi kredensial",
		"URL ต้องไม่มีข้อมูลรับรองฝังอยู่", "L'URL non può contenere credenziali", "URL nie może zawierać danych logowania", "لا يُسمح بتضمين بيانات الاعتماد في الرابط",
		"URL не може містити облікові дані", "כתובת ה-URL אינה יכולה להכיל פרטי הזדהות", "URL tidak dibenarkan mengandungi kelayakan",
	},
	"无效的主机名": {
		"無效的主機名稱", "Invalid hostname", "無効なホスト名です", "Geçersiz ana bilgisayar adı",
		"Tên máy chủ không hợp lệ", "잘못된 호스트 이름입니다", "Nome de host inválido", "Некорректное имя хоста",
		"Nombre de host no válido", "Ungültiger Hostname", "Nom d'hôte invalide", "Nama host tidak valid",
		"ชื่อโฮสต์ไม่ถูกต้อง", "Nome host non valido", "Nieprawidłowa nazwa hosta", "اسم مضيف غير صالح",
		"Некоректне ім'я хоста", "שם מארח לא תקין", "Nama hos tidak sah",
	},
	"无效的域名或 URL 格式": {
		"無效的網域或 URL 格式", "Invalid domain or URL format", "無効なドメインまたは URL 形式です", "Geçersiz alan adı veya URL biçimi",
		"Định dạng tên miền hoặc URL không hợp lệ", "잘못된 도메인 또는 URL 형식입니다", "Formato de domínio ou URL inválido", "Некорректный формат домена или URL",
		"Formato de dominio o URL no válido", "Ungültiges Domain- oder URL-Format", "Format de domaine ou d'URL invalide", "Format domain atau URL tidak valid",
		"รูปแบบโดเมนหรือ URL ไม่ถูกต้อง", "Formato dominio o URL non valido", "Nieprawidłowy format domeny lub URL", "تنسيق النطاق أو الرابط غير صالح",
		"Некоректний формат домену або URL", "פורמט דומיין או URL לא תקין", "Format domain atau URL tidak sah",
	},
	"无效的端口号": {
		"無效的連接埠號", "Invalid port number", "無効なポート番号です", "Geçersiz port numarası",
		"Số cổng không hợp lệ", "잘못된 포트 번호입니다", "Número de porta inválido", "Некорректный номер порта",
		"Número de puerto no válido", "Ungültige Portnummer", "Numéro de port invalide", "Nomor port tidak valid",
		"หมายเลขพอร์ตไม่ถูกต้อง", "Numero di porta non valido", "Nieprawidłowy numer portu", "رقم المنفذ غير صالح",
		"Некоректний номер порту", "מספר פורט לא תקין", "Nombor port tidak sah",
	},
	"上游听写流已断开": {
		"上游聽寫串流已中斷", "Upstream dictation stream disconnected", "上流の音声入力ストリームが切断されました", "Üst akış dikte akışı kesildi",
		"Luồng nhập giọng nói phía máy chủ đã ngắt", "업스트림 받아쓰기 스트림 연결이 끊어졌습니다", "Fluxo de ditado upstream desconectado", "Поток диктовки на сервере отключён",
		"El flujo de dictado se desconectó", "Upstream-Diktierstream getrennt", "Flux de dictée en amont déconnecté", "Aliran dikte upstream terputus",
		"สตรีมการพิมพ์ด้วยเสียงขาดการเชื่อมต่อ", "Flusso di dettatura upstream disconnesso", "Strumień dyktowania został rozłączony", "انقطع بث الإملاء الصوتي",
		"Потік диктування на сервері розірвано", "זרם ההכתבה מהשרת נותק", "Strim imlak hulu terputus",
	},
	"上游听写流已提前关闭": {
		"上游聽寫串流已提前關閉", "Upstream dictation stream closed early", "上流の音声入力ストリームが早期終了しました", "Üst akış dikte akışı erken kapandı",
		"Luồng nhập giọng nói đã đóng sớm", "업스트림 받아쓰기 스트림이 조기 종료되었습니다", "Fluxo de ditado encerrado prematuramente", "Поток диктовки закрылся преждевременно",
		"El flujo de dictado se cerró antes de tiempo", "Upstream-Diktierstream wurde vorzeitig geschlossen", "Flux de dictée fermé prématurément", "Aliran dikte ditutup lebih awal",
		"สตรีมการพิมพ์ด้วยเสียงปิดก่อนกำหนด", "Flusso di dettatura chiuso anticipatamente", "Strumień dyktowania zamknął się przedwcześnie", "أُغلق بث الإملاء الصوتي مبكراً",
		"Потік диктування закрився завчасно", "זרם ההכתבה נסגר מוקדם מהצפוי", "Strim imlak ditutup lebih awal",
	},
	"上游听写会话建立超时": {
		"上游聽寫工作階段建立逾時", "Timed out starting upstream dictation session", "音声入力セッションの確立がタイムアウトしました", "Dikte oturumu başlatılırken zaman aşımı oluştu",
		"Hết thời gian khởi tạo phiên nhập giọng nói", "받아쓰기 세션 시작 시간이 초과되었습니다", "Tempo esgotado ao iniciar a sessão de ditado", "Тайм-аут запуска сессии диктовки",
		"Tiempo agotado al iniciar la sesión de dictado", "Zeitüberschreitung beim Starten der Diktiersitzung", "Délai dépassé lors du démarrage de la dictée", "Waktu habis saat memulai sesi dikte",
		"หมดเวลาการเริ่มต้นเซสชันพิมพ์ด้วยเสียง", "Timeout durante l'avvio della sessione di dettatura", "Przekroczono limit czasu uruchamiania sesji dyktowania", "انتهت مهلة بدء جلسة الإملاء الصوتي",
		"Тайм-аут запуску сесії диктування", "תם הזמן הקצוב לפתיחת סשן הכתבה", "Masa tamat memulakan sesi imlak",
	},
	"缺少朗读文本": {
		"缺少朗讀文字", "Missing text to speak", "読み上げテキストがありません", "Seslendirilecek metin eksik",
		"Thiếu văn bản cần đọc", "읽을 텍스트가 누락되었습니다", "Texto para leitura ausente", "Отсутствует текст для озвучивания",
		"Falta el texto para leer", "Zu sprechender Text fehlt", "Texte à lire manquant", "Teks untuk dibacakan tidak ada",
		"ขาดข้อความสำหรับอ่านออกเสียง", "Testo da leggere mancante", "Brak tekstu do odczytania", "نص القراءة مفقود",
		"Відсутній текст для озвучування", "חסר טקסט להקראה", "Tiada teks untuk disebut",
	},
	"无效的语音名称": {
		"無效的語音名稱", "Invalid voice name", "無効な音声名です", "Geçersiz ses adı",
		"Tên giọng nói không hợp lệ", "잘못된 음성 이름입니다", "Nome de voz inválido", "Некорректное имя голоса",
		"Nombre de voz no válido", "Ungültiger Stimmenname", "Nom de voix invalide", "Nama suara tidak valid",
		"ชื่อเสียงไม่ถูกต้อง", "Nome voce non valido", "Nieprawidłowa nazwa głosu", "اسم الصوت غير صالح",
		"Некоректна назва голосу", "שם קול לא תקין", "Nama suara tidak sah",
	},
	"语音播报请求已取消": {
		"語音播報請求已取消", "Speech request cancelled", "音声読み上げリクエストがキャンセルされました", "Seslendirme isteği iptal edildi",
		"Yêu cầu đọc giọng nói đã bị hủy", "음성 안내 요청이 취소되었습니다", "Solicitação de fala cancelada", "Запрос озвучивания отменён",
		"Solicitud de lectura cancelada", "Sprachausgabeanfrage abgebrochen", "Demande de synthèse vocale annulée", "Permintaan suara dibatalkan",
		"คำขออ่านออกเสียงถูกยกเลิกแล้ว", "Richiesta di sintesi vocale annullata", "Żądanie syntezy mowy zostało anulowane", "تم إلغاء طلب القراءة الصوتية",
		"Запит озвучування скасовано", "בקשת ההקראה בוטלה", "Permintaan pertuturan dibatalkan",
	},
	"当前环境暂无可用语音播报引擎": {
		"目前環境暫無可用語音播報引擎", "No text-to-speech engine available in this environment", "この環境では利用可能な音声読み上げエンジンがありません", "Bu ortamda kullanılabilir sesli okuma motoru yok",
		"Môi trường hiện tại không có công cụ đọc giọng nói khả dụng", "현재 환경에서 사용 가능한 음성 합성 엔진이 없습니다", "Nenhum mecanismo de conversão de texto em fala disponível neste ambiente", "В текущей среде нет доступного движка синтеза речи",
		"No hay ningún motor de texto a voz disponible en este entorno", "In dieser Umgebung ist keine Sprachausgabe-Engine verfügbar", "Aucun moteur de synthèse vocale disponible dans cet environnement", "Tidak ada mesin text-to-speech yang tersedia di lingkungan ini",
		"ไม่มีเครื่องมืออ่านออกเสียงที่ใช้งานได้ในสภาพแวดล้อมนี้", "Nessun motore di sintesi vocale disponibile in questo ambiente", "Brak dostępnego silnika syntezy mowy w tym środowisku", "لا يوجد محرك تحويل النص إلى كلام متاح في هذه البيئة",
		"У поточному середовищі немає доступного рушія синтезу мовлення", "אין מנוע הקראת טקסט זמין בסביבה זו", "Tiada enjin teks-ke-pertuturan tersedia dalam persekitaran ini",
	},

	// Plugins & policies
	"插件安装失败": {
		"外掛程式安裝失敗", "Plugin installation failed", "プラグインのインストールに失敗しました", "Eklenti kurulumu başarısız oldu",
		"Cài đặt plugin thất bại", "플러그인 설치에 실패했습니다", "Falha ao instalar o plugin", "Не удалось установить плагин",
		"Error al instalar el complemento", "Plugin-Installation fehlgeschlagen", "Échec de l'installation du plugin", "Instalasi plugin gagal",
		"ติดตั้งปลั๊กอินไม่สำเร็จ", "Installazione plugin non riuscita", "Instalacja wtyczki nie powiodła się", "فشل تثبيت الإضافة",
		"Не вдалося встановити плагін", "התקנת התוסף נכשלה", "Pemasangan pemalam gagal",
	},
	"插件安装成功": {
		"外掛程式安裝成功", "Plugin installed successfully", "プラグインをインストールしました", "Eklenti başarıyla kuruldu",
		"Cài đặt plugin thành công", "플러그인이 설치되었습니다", "Plugin instalado com sucesso", "Плагин успешно установлен",
		"Complemento instalado correctamente", "Plugin erfolgreich installiert", "Plugin installé avec succès", "Plugin berhasil dipasang",
		"ติดตั้งปลั๊กอินสำเร็จแล้ว", "Plugin installato correttamente", "Wtyczka została zainstalowana", "تم تثبيت الإضافة بنجاح",
		"Плагін успішно встановлено", "התוסף הותקן בהצלחה", "Pemalam berjaya dipasang",
	},
	"缺少 apiKey 字段（传空字符串可清除已保存密钥）": {
		"缺少 apiKey 欄位（傳入空字串可清除已儲存金鑰）", "Missing apiKey field (pass an empty string to clear the saved key)", "apiKey フィールドがありません（空文字で保存済みキーを削除）", "apiKey alanı eksik (kayıtlı anahtarı silmek için boş dize gönderin)",
		"Thiếu trường apiKey (truyền chuỗi rỗng để xóa khóa đã lưu)", "apiKey 필드가 누락되었습니다 (빈 문자열을 전달하면 저장된 키가 삭제됩니다)", "Campo apiKey ausente (envie uma string vazia para limpar a chave salva)", "Отсутствует поле apiKey (передайте пустую строку, чтобы удалить сохранённый ключ)",
		"Falta el campo apiKey (pasa una cadena vacía para borrar la clave guardada)", "Feld apiKey fehlt (leeren String senden, um den gespeicherten Schlüssel zu löschen)", "Champ apiKey manquant (passez une chaîne vide pour effacer la clé enregistrée)", "Kolom apiKey tidak ada (kirim string kosong untuk menghapus kunci tersimpan)",
		"ขาดฟิลด์ apiKey (ส่งสตริงว่างเพื่อล้างคีย์ที่บันทึกไว้)", "Campo apiKey mancante (passa una stringa vuota per rimuovere la chiave salvata)", "Brak pola apiKey (przekaż pusty ciąg, aby usunąć zapisany klucz)", "حقل apiKey مفقود (مرّر نصاً فارغاً لمسح المفتاح المحفوظ)",
		"Відсутнє поле apiKey (передайте порожній рядок, щоб очистити збережений ключ)", "חסר שדה apiKey (שלח מחרוזת ריקה כדי למחוק את המפתח השמור)", "Medan apiKey tiada (hantar rentetan kosong untuk memadam kunci tersimpan)",
	},
	"插件功能已被管理员策略禁用": {
		"外掛功能已被管理員原則停用", "Plugins are disabled by administrator policy", "プラグイン機能は管理者ポリシーにより無効化されています", "Eklentiler yönetici politikasıyla devre dışı bırakıldı",
		"Tính năng plugin đã bị quản trị viên vô hiệu hóa", "관리자 정책에 의해 플러그인 기능이 비활성화되었습니다", "Os plugins foram desativados pela política do administrador", "Плагины отключены политикой администратора",
		"Los complementos están desactivados por la política del administrador", "Plugins sind durch Administratorrichtlinie deaktiviert", "Les plugins sont désactivés par la stratégie d'administration", "Plugin dinonaktifkan oleh kebijakan administrator",
		"ปลั๊กอินถูกปิดใช้งานตามนโยบายผู้ดูแลระบบ", "I plugin sono disabilitati dai criteri dell'amministratore", "Wtyczki są wyłączone przez politykę administratora", "تم تعطيل الإضافات بموجب سياسة المسؤول",
		"Плагіни вимкнено політикою адміністратора", "תוספים הושבתו על ידי מדיניות המנהל", "Pemalam dinyahdayakan oleh polisi pentadbir",
	},

	// Directory picker & GitHub clone
	"主目录 (~)": {
		"主目錄 (~)", "Home (~)", "ホーム (~)", "Ana Dizin (~)",
		"Thư mục chính (~)", "홈 (~)", "Início (~)", "Домашняя папка (~)",
		"Inicio (~)", "Benutzerordner (~)", "Dossier personnel (~)", "Beranda (~)",
		"หน้าแรก (~)", "Home (~)", "Katalog domowy (~)", "الدليل الرئيسي (~)",
		"Домашня тека (~)", "תיקיית הבית (~)", "Rumah (~)",
	},
	"已取消克隆": {
		"已取消複製", "Clone cancelled", "クローンをキャンセルしました", "Klonlama iptal edildi",
		"Đã hủy nhân bản", "복제가 취소되었습니다", "Clonagem cancelada", "Клонирование отменено",
		"Clonación cancelada", "Klonen abgebrochen", "Clonage annulé", "Kloning dibatalkan",
		"ยกเลิกการโคลนแล้ว", "Clonazione annullata", "Klonowanie anulowane", "تم إلغاء الاستنساخ",
		"Клонування скасовано", "השכפול בוטל", "Pengklonan dibatalkan",
	},
	"仓库已在 Antigravity 项目列表中": {
		"儲存庫已在 Antigravity 專案清單中", "Repository is already in your Antigravity projects", "リポジトリはすでに Antigravity プロジェクト一覧にあります", "Depo zaten Antigravity projelerinizde",
		"Kho lưu trữ đã có trong danh sách dự án Antigravity", "저장소가 이미 Antigravity 프로젝트 목록에 있습니다", "O repositório já está na lista de projetos do Antigravity", "Репозиторий уже есть в списке проектов Antigravity",
		"El repositorio ya está en la lista de proyectos de Antigravity", "Repository ist bereits in der Antigravity-Projektliste", "Le dépôt figure déjà dans vos projets Antigravity", "Repositori sudah ada di daftar proyek Antigravity",
		"ที่เก็บนี้อยู่ในรายการโปรเจกต์ Antigravity แล้ว", "Il repository è già nella lista dei progetti Antigravity", "Repozytorium jest już na liście projektów Antigravity", "المستودع موجود بالفعل في قائمة مشاريع Antigravity",
		"Репозиторій уже є у списку проєктів Antigravity", "המאגר כבר נמצא ברשימת הפרויקטים של Antigravity", "Repositori sudah berada dalam senarai projek Antigravity",
	},
	"克隆完成，已加入 Antigravity 项目列表": {
		"複製完成，已加入 Antigravity 專案清單", "Clone complete — added to Antigravity projects", "クローン完了・Antigravity プロジェクトに追加しました", "Klonlama tamamlandı, Antigravity projelerine eklendi",
		"Nhân bản hoàn tất, đã thêm vào dự án Antigravity", "복제 완료 · Antigravity 프로젝트 목록에 추가됨", "Clonagem concluída e adicionada aos projetos do Antigravity", "Клонирование завершено и добавлено в проекты Antigravity",
		"Clonación completada y añadida a los proyectos de Antigravity", "Klonen abgeschlossen und zu Antigravity-Projekten hinzugefügt", "Clonage terminé et ajouté aux projets Antigravity", "Kloning selesai, ditambahkan ke proyek Antigravity",
		"โคลนเสร็จสิ้นและเพิ่มเข้าโปรเจกต์ Antigravity แล้ว", "Clonazione completata e aggiunta ai progetti Antigravity", "Klonowanie zakończone, dodano do projektów Antigravity", "اكتمل الاستنساخ وأُضيف إلى مشاريع Antigravity",
		"Клонування завершено й додано до проєктів Antigravity", "השכפול הושלם ונוסף לפרויקטים של Antigravity", "Pengklonan selesai, ditambah ke projek Antigravity",
	},
	"请输入文件夹名称": {
		"請輸入資料夾名稱", "Please enter a folder name", "フォルダ名を入力してください", "Lütfen bir klasör adı girin",
		"Vui lòng nhập tên thư mục", "폴더 이름을 입력해 주세요", "Digite um nome de pasta", "Введите имя папки",
		"Introduce un nombre de carpeta", "Bitte gib einen Ordnernamen ein", "Veuillez saisir un nom de dossier", "Masukkan nama folder",
		"กรุณากรอกชื่อโฟลเดอร์", "Inserisci un nome per la cartella", "Wpisz nazwę folderu", "يرجى إدخال اسم المجلد",
		"Введіть назву папки", "אנא הזן שם תיקייה", "Sila masukkan nama folder",
	},
	"文件夹名称过长（最多 120 个字符）": {
		"資料夾名稱過長（最多 120 個字元）", "Folder name is too long (max 120 characters)", "フォルダ名が長すぎます（最大 120 文字）", "Klasör adı çok uzun (en fazla 120 karakter)",
		"Tên thư mục quá dài (tối đa 120 ký tự)", "폴더 이름이 너무 깁니다 (최대 120자)", "Nome da pasta muito longo (máximo 120 caracteres)", "Имя папки слишком длинное (макс. 120 символов)",
		"El nombre de la carpeta es demasiado largo (máx. 120 caracteres)", "Ordnername ist zu lang (max. 120 Zeichen)", "Nom du dossier trop long (120 caractères max)", "Nama folder terlalu panjang (maks. 120 karakter)",
		"ชื่อโฟลเดอร์ยาวเกินไป (สูงสุด 120 ตัวอักษร)", "Nome cartella troppo lungo (max 120 caratteri)", "Nazwa folderu jest za długa (maks. 120 znaków)", "اسم المجلد طويل جداً (الحد الأقصى 120 حرفاً)",
		"Назва папки занадто довга (макс. 120 символів)", "שם התיקייה ארוך מדי (עד 120 תווים)", "Nama folder terlalu panjang (maksimum 120 aksara)",
	},
	"非法的文件夹名称": {
		"非法的資料夾名稱", "Invalid folder name", "無効なフォルダ名です", "Geçersiz klasör adı",
		"Tên thư mục không hợp lệ", "허용되지 않은 폴더 이름입니다", "Nome de pasta inválido", "Недопустимое имя папки",
		"Nombre de carpeta no válido", "Unzulässiger Ordnername", "Nom de dossier non valide", "Nama folder tidak sah",
		"ชื่อโฟลเดอร์ไม่ถูกต้อง", "Nome cartella non valido", "Niedozwolona nazwa folderu", "اسم مجلد غير مسموح به",
		"Неприпустима назва папки", "שם תיקייה לא חוקי", "Nama folder tidak sah",
	},
	"文件夹名称不能以 '-' 开头": {
		"資料夾名稱不能以 '-' 開頭", "Folder name cannot start with '-'", "フォルダ名は '-' で始めることができません", "Klasör adı '-' ile başlayamaz",
		"Tên thư mục không được bắt đầu bằng '-'", "폴더 이름은 '-'로 시작할 수 없습니다", "O nome da pasta não pode começar com '-'", "Имя папки не может начинаться с '-'",
		"El nombre de la carpeta no puede empezar por '-'", "Ordnername darf nicht mit '-' beginnen", "Le nom du dossier ne peut pas commencer par '-'", "Nama folder tidak boleh diawali dengan '-'",
		"ชื่อโฟลเดอร์ต้องไม่ขึ้นต้นด้วย '-'", "Il nome della cartella non può iniziare con '-'", "Nazwa folderu nie może zaczynać się od '-'", "لا يمكن أن يبدأ اسم المجلد بـ '-'",
		"Назва папки не може починатися з '-'", "שם התיקייה אינו יכול להתחיל ב-'-'", "Nama folder tidak boleh bermula dengan '-'",
	},
	"文件夹名称不能包含路径分隔符或特殊字符": {
		"資料夾名稱不能包含路徑分隔符號或特殊字元", "Folder name cannot contain path separators or special characters", "フォルダ名にパス区切り文字や特殊文字は使えません", "Klasör adı yol ayırıcıları veya özel karakterler içeremez",
		"Tên thư mục không được chứa ký tự phân tách đường dẫn hoặc ký tự đặc biệt", "폴더 이름에는 경로 구분자나 특수 문자를 포함할 수 없습니다", "O nome da pasta não pode conter separadores de caminho ou caracteres especiais", "Имя папки не может содержать разделители пути или спецсимволы",
		"El nombre de la carpeta no puede contener separadores de ruta ni caracteres especiales", "Ordnername darf keine Pfadtrennzeichen oder Sonderzeichen enthalten", "Le nom du dossier ne peut pas contenir de séparateurs ou caractères spéciaux", "Nama folder tidak boleh berisi pemisah jalur atau karakter khusus",
		"ชื่อโฟลเดอร์ต้องไม่มีเครื่องหมายคั่นเส้นทางหรืออักขระพิเศษ", "Il nome della cartella non può contenere separatori di percorso o caratteri speciali", "Nazwa folderu nie może zawierać separatorów ścieżki ani znaków specjalnych", "لا يمكن أن يحتوي اسم المجلد على فواصل مسار أو رموز خاصة",
		"Назва папки не може містити роздільники шляху або спецсимволи", "שם התיקייה אינו יכול להכיל מפרידי נתיב או תווים מיוחדים", "Nama folder tidak boleh mengandungi pemisah laluan atau aksara khas",
	},
	"无法定位本机目录": {
		"無法定位本機目錄", "Cannot locate local directory", "ローカルディレクトリを特定できません", "Yerel dizin bulunamadı",
		"Không thể xác định thư mục cục bộ", "로컬 디렉터리를 찾을 수 없습니다", "Não foi possível localizar o diretório local", "Не удалось определить локальную директорию",
		"No se pudo localizar el directorio local", "Lokales Verzeichnis konnte nicht gefunden werden", "Impossible de localiser le répertoire local", "Tidak dapat menemukan direktori lokal",
		"ไม่สามารถระบุโฟลเดอร์ในเครื่องได้", "Impossibile individuare la directory locale", "Nie można zlokalizować katalogu lokalnego", "تعذر تحديد المجلد المحلي",
		"Не вдалося визначити локальний каталог", "לא ניתן לאתר תיקייה מקומית", "Tidak dapat mengenal pasti direktori tempatan",
	},
	"目标位置已存在同名文件": {
		"目標位置已存在同名檔案", "A file with the same name already exists at the destination", "指定先に同名のファイルがすでに存在します", "Hedefte aynı adlı bir dosya zaten var",
		"Đã tồn tại tệp cùng tên tại vị trí đích", "대상 위치에 같은 이름의 파일이 이미 있습니다", "Já existe um arquivo com o mesmo nome no destino", "В целевой папке уже существует файл с таким именем",
		"Ya existe un archivo con el mismo nombre en el destino", "Am Ziel existiert bereits eine gleichnamige Datei", "Un fichier du même nom existe déjà à la destination", "File dengan nama yang sama sudah ada di lokasi tujuan",
		"มีไฟล์ชื่อเดียวกันอยู่ที่ปลายทางแล้ว", "Esiste già un file con lo stesso nome nella destinazione", "W miejscu docelowym istnieje już plik o tej samej nazwie", "يوجد ملف بنفس الاسم في الوجهة بالفعل",
		"У цільовому розташуванні вже існує файл із такою назвою", "קובץ בעל אותו שם כבר קיים ביעד", "Fail dengan nama yang sama sudah wujud di destinasi",
	},
	"请输入有效的 GitHub 仓库地址（如 owner/repo 或 https://github.com/owner/repo）": {
		"請輸入有效的 GitHub 儲存庫網址（如 owner/repo 或 https://github.com/owner/repo）", "Please enter a valid GitHub repository (e.g. owner/repo or https://github.com/owner/repo)", "有効な GitHub リポジトリを入力してください（例: owner/repo または https://github.com/owner/repo）", "Geçerli bir GitHub deposu girin (ör. owner/repo veya https://github.com/owner/repo)",
		"Vui lòng nhập địa chỉ kho GitHub hợp lệ (vd: owner/repo hoặc https://github.com/owner/repo)", "유효한 GitHub 저장소 주소를 입력해 주세요 (예: owner/repo 또는 https://github.com/owner/repo)", "Digite um repositório GitHub válido (ex.: owner/repo ou https://github.com/owner/repo)", "Введите корректный адрес репозитория GitHub (например, owner/repo или https://github.com/owner/repo)",
		"Introduce un repositorio de GitHub válido (p. ej., owner/repo o https://github.com/owner/repo)", "Bitte ein gültiges GitHub-Repository eingeben (z. B. owner/repo oder https://github.com/owner/repo)", "Veuillez saisir un dépôt GitHub valide (ex. owner/repo ou https://github.com/owner/repo)", "Masukkan alamat repositori GitHub yang valid (mis. owner/repo atau https://github.com/owner/repo)",
		"กรุณากรอกที่อยู่ที่เก็บ GitHub ที่ถูกต้อง (เช่น owner/repo หรือ https://github.com/owner/repo)", "Inserisci un repository GitHub valido (es. owner/repo o https://github.com/owner/repo)", "Wpisz prawidłowy adres repozytorium GitHub (np. owner/repo lub https://github.com/owner/repo)", "يرجى إدخال عنوان مستودع GitHub صالح (مثل owner/repo أو https://github.com/owner/repo)",
		"Введіть коректну адресу репозиторію GitHub (наприклад, owner/repo або https://github.com/owner/repo)", "אנא הזן כתובת מאגר GitHub תקינה (לדוגמה owner/repo או https://github.com/owner/repo)", "Sila masukkan alamat repositori GitHub yang sah (cth. owner/repo atau https://github.com/owner/repo)",
	},
	"目标目录正在克隆中，请稍候完成后再试。": {
		"目標目錄正在複製中，請稍候完成後再試。", "Destination directory is already being cloned — please wait for it to finish.", "この保存先は現在クローン中です。完了後にお試しください。", "Hedef dizin şu anda klonlanıyor, lütfen tamamlanmasını bekleyin.",
		"Thư mục đích đang được nhân bản, vui lòng chờ hoàn tất rồi thử lại.", "대상 디렉터리가 이미 복제 중입니다. 완료 후 다시 시도해 주세요.", "O diretório de destino já está sendo clonado; aguarde concluir.", "Целевая папка уже клонируется — дождитесь завершения.",
		"El directorio de destino ya se está clonando; espera a que termine.", "Zielverzeichnis wird bereits geklont — bitte warten.", "Le dossier cible est déjà en cours de clonage, veuillez patienter.", "Direktori tujuan sedang dikloning, silakan tunggu hingga selesai.",
		"โฟลเดอร์ปลายทางกำลังถูกโคลนอยู่ กรุณารอให้เสร็จแล้วลองใหม่", "La directory di destinazione è già in fase di clonazione, attendi il completamento.", "Katalog docelowy jest już klonowany — poczekaj na zakończenie.", "جارٍ استنساخ المجلد المستهدف حالياً، يرجى الانتظار حتى الاكتمال.",
		"Цільовий каталог уже клонується — зачекайте завершення.", "תיקיית היעד כבר בתהליך שכפול, אנא המתן לסיום.", "Direktori sasaran sedang diklon, sila tunggu sehingga selesai.",
	},
	"已将本地已有仓库导入 Antigravity 项目列表": {
		"已將本機既有儲存庫匯入 Antigravity 專案清單", "Imported existing local repository into Antigravity projects", "既存のローカルリポジトリを Antigravity プロジェクトに取り込みました", "Mevcut yerel depo Antigravity projelerine aktarıldı",
		"Đã nhập kho lưu trữ cục bộ sẵn có vào danh sách dự án Antigravity", "기존 로컬 저장소를 Antigravity 프로젝트 목록으로 가져왔습니다", "Repositório local existente importado para os projetos do Antigravity", "Существующий локальный репозиторий добавлен в проекты Antigravity",
		"Repositorio local existente importado a los proyectos de Antigravity", "Vorhandenes lokales Repository in Antigravity-Projekte importiert", "Dépôt local existant importé dans les projets Antigravity", "Repositori lokal yang ada telah diimpor ke proyek Antigravity",
		"นำเข้าที่เก็บในเครื่องที่มีอยู่แล้วเข้าสู่รายการโปรเจกต์ Antigravity แล้ว", "Repository locale esistente importato nei progetti Antigravity", "Zaimportowano istniejące lokalne repozytorium do projektów Antigravity", "تم استيراد المستودع المحلي الموجود إلى مشاريع Antigravity",
		"Наявний локальний репозиторій імпортовано до проєктів Antigravity", "המאגר המקומי הקיים יובא לרשימת הפרויקטים של Antigravity", "Repositori tempatan sedia ada diimport ke senarai projek Antigravity",
	},
	"目标目录已存在该 GitHub 仓库，可直接导入项目列表，或更换文件夹名。": {
		"目標目錄已存在該 GitHub 儲存庫，可直接匯入專案清單，或更換資料夾名稱。", "This GitHub repository already exists at the destination — import it directly or choose a different folder name.", "この GitHub リポジトリは指定先にすでに存在します。そのまま取り込むか、別のフォルダ名を指定してください。", "Bu GitHub deposu hedefte zaten var; doğrudan içe aktarabilir veya klasör adını değiştirebilirsiniz.",
		"Kho GitHub này đã tồn tại ở thư mục đích — có thể nhập trực tiếp hoặc đổi tên thư mục.", "대상 디렉터리에 해당 GitHub 저장소가 이미 있습니다. 바로 가져오거나 폴더 이름을 변경해 주세요.", "Este repositório GitHub já existe no destino — importe diretamente ou altere o nome da pasta.", "Этот репозиторий GitHub уже есть в целевой папке — импортируйте его или выберите другое имя папки.",
		"Este repositorio de GitHub ya existe en el destino; impórtalo directamente o cambia el nombre de la carpeta.", "Dieses GitHub-Repository existiert bereits am Ziel — direkt importieren oder Ordnernamen ändern.", "Ce dépôt GitHub existe déjà à la destination — importez-le directement ou changez de nom de dossier.", "Repositori GitHub ini sudah ada di tujuan — impor langsung atau ganti nama folder.",
		"ที่เก็บ GitHub นี้มีอยู่แล้วที่ปลายทาง สามารถนำเข้าได้ทันทีหรือเปลี่ยนชื่อโฟลเดอร์", "Questo repository GitHub esiste già nella destinazione: importalo direttamente o cambia nome cartella.", "To repozytorium GitHub już istnieje w tym miejscu — zaimportuj je lub zmień nazwę folderu.", "مستودع GitHub هذا موجود بالفعل في الوجهة — يمكنك استيراده مباشرة أو تغيير اسم المجلد.",
		"Цей репозиторій GitHub уже існує в цільовій папці — імпортуйте його або змініть назву папки.", "מאגר GitHub זה כבר קיים ביעד — ניתן לייבא ישירות או לשנות את שם התיקייה.", "Repositori GitHub ini sudah wujud di destinasi — import terus atau tukar nama folder.",
	},
	"目标目录已存在且非空，请更换存放目录或修改文件夹名。": {
		"目標目錄已存在且非空，請更換存放目錄或修改資料夾名稱。", "Destination directory already exists and is not empty — choose another location or folder name.", "保存先ディレクトリはすでに存在し空ではありません。別の場所またはフォルダ名を指定してください。", "Hedef dizin zaten var ve boş değil; başka bir konum veya klasör adı seçin.",
		"Thư mục đích đã tồn tại và không trống — hãy chọn thư mục khác hoặc đổi tên.", "대상 디렉터리가 이미 존재하며 비어 있지 않습니다. 다른 위치나 폴더 이름을 선택해 주세요.", "O diretório de destino já existe e não está vazio — escolha outro local ou nome de pasta.", "Целевая папка уже существует и не пуста — выберите другое расположение или имя папки.",
		"El directorio de destino ya existe y no está vacío; elige otra ubicación o nombre de carpeta.", "Zielverzeichnis existiert bereits und ist nicht leer — bitte anderen Ort oder Ordnernamen wählen.", "Le dossier cible existe déjà et n'est pas vide — choisissez un autre emplacement ou nom.", "Direktori tujuan sudah ada dan tidak kosong — pilih lokasi atau nama folder lain.",
		"โฟลเดอร์ปลายทางมีอยู่แล้วและไม่ว่าง กรุณาเปลี่ยนตำแหน่งหรือชื่อโฟลเดอร์", "La directory di destinazione esiste già e non è vuota: scegli un'altra posizione o un altro nome.", "Katalog docelowy już istnieje i nie jest pusty — wybierz inną lokalizację lub nazwę folderu.", "المجلد المستهدف موجود بالفعل وليس فارغاً — اختر موقعاً آخر أو غيّر اسم المجلد.",
		"Цільовий каталог уже існує і не порожній — виберіть інше розташування або назву папки.", "תיקיית היעד כבר קיימת ואינה ריקה — בחר מיקום אחר או שנה את שם התיקייה.", "Direktori sasaran sudah wujud dan tidak kosong — pilih lokasi atau nama folder lain.",
	},
	"目标目录已存在且非空，请更换存放位置或修改文件夹名称。": {
		"目標目錄已存在且非空，請更換存放位置或修改資料夾名稱。", "Destination directory already exists and is not empty — choose another location or folder name.", "保存先ディレクトリはすでに存在し空ではありません。別の場所またはフォルダ名を指定してください。", "Hedef dizin zaten var ve boş değil; başka bir konum veya klasör adı seçin.",
		"Thư mục đích đã tồn tại và không trống — hãy chọn vị trí khác hoặc đổi tên thư mục.", "대상 디렉터리가 이미 존재하며 비어 있지 않습니다. 다른 위치나 폴더 이름을 선택해 주세요.", "O diretório de destino já existe e não está vazio — escolha outro local ou nome de pasta.", "Целевая папка уже существует и не пуста — выберите другое расположение или имя папки.",
		"El directorio de destino ya existe y no está vacío; elige otra ubicación o nombre de carpeta.", "Zielverzeichnis existiert bereits und ist nicht leer — bitte anderen Ort oder Ordnernamen wählen.", "Le dossier cible existe déjà et n'est pas vide — choisissez un autre emplacement ou nom.", "Direktori tujuan sudah ada dan tidak kosong — pilih lokasi atau nama folder lain.",
		"โฟลเดอร์ปลายทางมีอยู่แล้วและไม่ว่าง กรุณาเปลี่ยนตำแหน่งหรือชื่อโฟลเดอร์", "La directory di destinazione esiste già e non è vuota: scegli un'altra posizione o un altro nome.", "Katalog docelowy już istnieje i nie jest pusty — wybierz inną lokalizację lub nazwę folderu.", "المجلد المستهدف موجود بالفعل وليس فارغاً — اختر موقعاً آخر أو غيّر اسم المجلد.",
		"Цільовий каталог уже існує і не порожній — виберіть інше розташування або назву папки.", "תיקיית היעד כבר קיימת ואינה ריקה — בחר מיקום אחר או שנה את שם התיקייה.", "Direktori sasaran sudah wujud dan tidak kosong — pilih lokasi atau nama folder lain.",
	},
	"正在连接 GitHub 并准备克隆…": {
		"正在連線至 GitHub 並準備複製…", "Connecting to GitHub and preparing to clone…", "GitHub に接続してクローンを準備しています…", "GitHub'a bağlanılıyor ve klonlama hazırlanıyor…",
		"Đang kết nối GitHub và chuẩn bị nhân bản…", "GitHub에 연결하고 복제를 준비하는 중…", "Conectando ao GitHub e preparando a clonagem…", "Подключение к GitHub и подготовка к клонированию…",
		"Conectando con GitHub y preparando la clonación…", "Verbindung zu GitHub wird hergestellt…", "Connexion à GitHub et préparation du clonage…", "Menghubungkan ke GitHub dan menyiapkan kloning…",
		"กำลังเชื่อมต่อ GitHub และเตรียมโคลน…", "Connessione a GitHub e preparazione della clonazione…", "Łączenie z GitHub i przygotowywanie klonowania…", "جارٍ الاتصال بـ GitHub والتحضير للاستنساخ…",
		"Підключення до GitHub і підготовка до клонування…", "מתחבר ל-GitHub ומתכונן לשכפול…", "Menyambung ke GitHub dan menyediakan pengklonan…",
	},
	"当前并行克隆任务过多，请稍后再试": {
		"目前並行複製任務過多，請稍後再試", "Too many concurrent clone jobs — please try again later", "同時実行中のクローンタスクが多すぎます。しばらくしてから再試行してください", "Çok fazla eşzamanlı klonlama görevi var, lütfen daha sonra tekrar deneyin",
		"Có quá nhiều tác vụ nhân bản đồng thời, vui lòng thử lại sau", "동시 복제 작업이 너무 많습니다. 잠시 후 다시 시도해 주세요", "Muitas clonagens simultâneas — tente novamente mais tarde", "Слишком много одновременных задач клонирования — попробуйте позже",
		"Demasiadas tareas de clonación simultáneas; inténtalo más tarde", "Zu viele gleichzeitige Klon-Aufträge — bitte später erneut versuchen", "Trop de tâches de clonage simultanées — veuillez réessayer plus tard", "Terlalu banyak tugas kloning bersamaan, coba lagi nanti",
		"มีงานโคลนพร้อมกันมากเกินไป กรุณาลองใหม่ภายหลัง", "Troppe operazioni di clonazione simultanee, riprova più tardi", "Zbyt wiele jednoczesnych zadań klonowania — spróbuj później", "يوجد عدد كبير جداً من مهام الاستنساخ المتزامنة، يرجى المحاولة لاحقاً",
		"Занадто багато одночасних завдань клонування — спробуйте пізніше", "יותר מדי משימות שכפול במקביל — נסה שוב מאוחר יותר", "Terlalu banyak tugas pengklonan serentak, sila cuba lagi nanti",
	},
	"克隆请求已取消或超时": {
		"複製請求已取消或逾時", "Clone request cancelled or timed out", "クローンリクエストがキャンセルされたかタイムアウトしました", "Klonlama isteği iptal edildi veya zaman aşımına uğradı",
		"Yêu cầu nhân bản đã bị hủy hoặc hết thời gian", "복제 요청이 취소되었거나 시간이 초과되었습니다", "Solicitação de clonagem cancelada ou expirada", "Запрос клонирования отменён или истекло время ожидания",
		"Solicitud de clonación cancelada o expirada", "Klonanfrage abgebrochen oder Zeitüberschreitung", "Demande de clonage annulée ou expirée", "Permintaan kloning dibatalkan atau waktu habis",
		"คำขอโคลนถูกยกเลิกหรือหมดเวลา", "Richiesta di clonazione annullata o scaduta", "Żądanie klonowania zostało anulowane lub przekroczyło limit czasu", "تم إلغاء طلب الاستنساخ أو انتهت مهلته",
		"Запит клонування скасовано або час очікування вичерпано", "בקשת השכפול בוטלה או שפג הזמן הקצוב", "Permintaan pengklonan dibatalkan atau tamat masa",
	},
	"缺少 jobId 参数": {
		"缺少 jobId 參數", "Missing jobId parameter", "jobId パラメータがありません", "jobId parametresi eksik",
		"Thiếu tham số jobId", "jobId 매개변수가 누락되었습니다", "Parâmetro jobId ausente", "Отсутствует параметр jobId",
		"Falta el parámetro jobId", "Parameter jobId fehlt", "Paramètre jobId manquant", "Parameter jobId tidak ada",
		"ขาดพารามิเตอร์ jobId", "Parametro jobId mancante", "Brak parametru jobId", "معامل jobId مفقود",
		"Відсутній параметр jobId", "חסר פרמטר jobId", "Parameter jobId tiada",
	},
	"未找到对应的克隆任务（可能已过期或网关已重启）": {
		"找不到對應的複製任務（可能已過期或閘道已重新啟動）", "Clone job not found (it may have expired or the gateway restarted)", "対象のクローンタスクが見つかりません（期限切れまたはゲートウェイ再起動の可能性があります）", "Klonlama görevi bulunamadı (süresi dolmuş veya ağ geçidi yeniden başlatılmış olabilir)",
		"Không tìm thấy tác vụ nhân bản (có thể đã hết hạn hoặc cổng đã khởi động lại)", "해당 복제 작업을 찾을 수 없습니다 (만료되었거나 게이트웨이가 재시작됨)", "Tarefa de clonagem não encontrada (pode ter expirado ou o gateway reiniciou)", "Задача клонирования не найдена (возможно, срок истёк или шлюз перезапустился)",
		"No se encontró la tarea de clonación (puede haber expirado o el gateway se reinició)", "Klon-Auftrag nicht gefunden (möglicherweise abgelaufen oder Gateway neu gestartet)", "Tâche de clonage introuvable (expirée ou passerelle redémarrée)", "Tugas kloning tidak ditemukan (mungkin kedaluwarsa atau gateway dimulai ulang)",
		"ไม่พบงานโคลนดังกล่าว (อาจหมดอายุหรือเกตเวย์รีสตาร์ทแล้ว)", "Attività di clonazione non trovata (potrebbe essere scaduta o il gateway si è riavviato)", "Nie znaleziono zadania klonowania (mogło wygasnąć lub brama została uruchomiona ponownie)", "لم يتم العثور على مهمة الاستنساخ (قد تكون منتهية الصلاحية أو أعيد تشغيل البوابة)",
		"Завдання клонування не знайдено (можливо, термін минув або шлюз перезапустився)", "משימת השכפול לא נמצאה (ייתכן שפג תוקפה או שהשער הופעל מחדש)", "Tugas pengklonan tidak ditemui (mungkin tamat tempoh atau get laluan dimulakan semula)",
	},
	"未找到对应的克隆任务": {
		"找不到對應的複製任務", "Clone job not found", "対象のクローンタスクが見つかりません", "Klonlama görevi bulunamadı",
		"Không tìm thấy tác vụ nhân bản", "해당 복제 작업을 찾을 수 없습니다", "Tarefa de clonagem não encontrada", "Задача клонирования не найдена",
		"No se encontró la tarea de clonación", "Klon-Auftrag nicht gefunden", "Tâche de clonage introuvable", "Tugas kloning tidak ditemukan",
		"ไม่พบงานโคลนดังกล่าว", "Attività di clonazione non trovata", "Nie znaleziono zadania klonowania", "لم يتم العثور على مهمة الاستنساخ",
		"Завдання клонування не знайдено", "משימת השכפול לא נמצאה", "Tugas pengklonan tidak ditemui",
	},
	"克隆超时（超过 5 分钟），请检查网络连接或代理设置": {
		"複製逾時（超過 5 分鐘），請檢查網路連線或代理設定", "Clone timed out (over 5 minutes) — please check your network or proxy settings", "クローンがタイムアウトしました（5分超過）。ネットワークやプロキシ設定を確認してください", "Klonlama zaman aşımına uğradı (5 dakikayı aştı), lütfen ağ veya proxy ayarlarınızı kontrol edin",
		"Nhân bản quá thời gian (hơn 5 phút), vui lòng kiểm tra mạng hoặc proxy", "복제 시간이 초과되었습니다(5분 초과). 네트워크 또는 프록시 설정을 확인해 주세요", "Tempo limite da clonagem excedido (mais de 5 minutos) — verifique sua rede ou proxy", "Превышено время клонирования (> 5 минут) — проверьте сеть или настройки прокси",
		"Tiempo de clonación agotado (más de 5 minutos); revisa la red o el proxy", "Klon-Zeitüberschreitung (über 5 Minuten) — bitte Netzwerk- oder Proxy-Einstellungen prüfen", "Délai de clonage dépassé (plus de 5 minutes) — vérifiez votre réseau ou proxy", "Kloning kehabisan waktu (lebih dari 5 menit), periksa jaringan atau proxy Anda",
		"การโคลนหมดเวลา (เกิน 5 นาที) กรุณาตรวจสอบเครือข่ายหรือการตั้งค่าพร็อกซี", "Clonazione scaduta (oltre 5 minuti): controlla la rete o il proxy", "Przekroczono limit czasu klonowania (> 5 min) — sprawdź sieć lub proxy", "انتهت مهلة الاستنساخ (أكثر من 5 دقائق)، يرجى التحقق من الشبكة أو إعدادات البروكسي",
		"Перевищено час клонування (> 5 хвилин) — перевірте мережу або налаштування проксі", "תם הזמן הקצוב לשכפול (מעל 5 דקות) — בדוק את הרשת או הגדרות הפרוקסי", "Pengklonan tamat masa (melebihi 5 minit) — sila semak tetapan rangkaian atau proksi",
	},
	"本地 Git 无法拉取，正在尝试通过 Antigravity 凭据克隆…": {
		"本機 Git 無法拉取，正在嘗試透過 Antigravity 憑證複製…", "Local Git fetch failed, retrying via Antigravity credentials…", "ローカル Git で取得できないため、Antigravity の認証情報でクローンを試行しています…", "Yerel Git çekemedi, Antigravity kimlik bilgileriyle klonlama deneniyor…",
		"Git cục bộ không kéo được, đang thử nhân bản bằng thông tin xác thực Antigravity…", "로컬 Git 가져오기에 실패하여 Antigravity 자격 증명으로 복제를 시도하는 중…", "Falha no Git local; tentando clonar com as credenciais do Antigravity…", "Локальный Git не смог загрузить репозиторий, пробуем через учётные данные Antigravity…",
		"Git local falló; intentando clonar con las credenciales de Antigravity…", "Lokales Git fehlgeschlagen, versuche Klonen über Antigravity-Zugangsdaten…", "Échec de Git local, nouvelle tentative avec les identifiants Antigravity…", "Git lokal gagal, mencoba kloning dengan kredensial Antigravity…",
		"Git ในเครื่องดึงข้อมูลไม่สำเร็จ กำลังลองโคลนด้วยข้อมูลรับรองของ Antigravity…", "Git locale non riuscito, nuovo tentativo con le credenziali Antigravity…", "Lokalny Git zawiódł, ponawianie przez poświadczenia Antigravity…", "فشل Git المحلي، جارٍ إعادة المحاولة عبر بيانات اعتماد Antigravity…",
		"Локальний Git не зміг завантажити, спроба через облікові дані Antigravity…", "שליפת Git מקומית נכשלה, מנסה לשכפל עם פרטי ההתחברות של Antigravity…", "Git tempatan gagal, mencuba pengklonan melalui kelayakan Antigravity…",
	},
	"克隆完成，正在注册到 Antigravity 项目列表…": {
		"複製完成，正在註冊到 Antigravity 專案清單…", "Clone complete, registering in Antigravity projects…", "クローン完了、Antigravity プロジェクトへ登録しています…", "Klonlama tamamlandı, Antigravity projelerine kaydediliyor…",
		"Nhân bản hoàn tất, đang đăng ký vào danh sách dự án Antigravity…", "복제 완료 · Antigravity 프로젝트 목록에 등록하는 중…", "Clonagem concluída, registrando nos projetos do Antigravity…", "Клонирование завершено, регистрация в проектах Antigravity…",
		"Clonación completada, registrando en los proyectos de Antigravity…", "Klonen abgeschlossen, Registrierung in Antigravity-Projekten…", "Clonage terminé, enregistrement dans les projets Antigravity…", "Kloning selesai, mendaftarkan ke daftar proyek Antigravity…",
		"โคลนเสร็จสิ้น กำลังลงทะเบียนเข้าสู่รายการโปรเจกต์ Antigravity…", "Clonazione completata, registrazione nei progetti Antigravity…", "Klonowanie zakończone, rejestrowanie w projektach Antigravity…", "اكتمل الاستنساخ، جارٍ التسجيل في مشاريع Antigravity…",
		"Клонування завершено, реєстрація у проєктах Antigravity…", "השכפול הושלם, רושם ברשימת הפרויקטים של Antigravity…", "Pengklonan selesai, mendaftar ke senarai projek Antigravity…",
	},
	"已连接 GitHub，正在拉取仓库…": {
		"已連線至 GitHub，正在拉取儲存庫…", "Connected to GitHub, fetching repository…", "GitHub に接続しました。リポジトリを取得しています…", "GitHub'a bağlanıldı, depo indiriliyor…",
		"Đã kết nối GitHub, đang tải kho lưu trữ…", "GitHub에 연결됨 · 저장소를 가져오는 중…", "Conectado ao GitHub, baixando repositório…", "Подключено к GitHub, загрузка репозитория…",
		"Conectado a GitHub, descargando repositorio…", "Mit GitHub verbunden, Repository wird geladen…", "Connecté à GitHub, récupération du dépôt…", "Terhubung ke GitHub, mengambil repositori…",
		"เชื่อมต่อ GitHub แล้ว กำลังดึงข้อมูลที่เก็บ…", "Connesso a GitHub, scaricamento repository…", "Połączono z GitHub, pobieranie repozytorium…", "تم الاتصال بـ GitHub، جارٍ جلب المستودع…",
		"Підключено до GitHub, завантаження репозиторію…", "מחובר ל-GitHub, מושך את המאגר…", "Disambungkan ke GitHub, memuat turun repositori…",
	},
	"仓库需要鉴权（私有仓库或未配置 Git/SSH 凭据），请先在本机完成 GitHub 登录或改用已配置 SSH 的地址。": {
		"儲存庫需要驗證（私有儲存庫或未設定 Git/SSH 憑證），請先在本機完成 GitHub 登入或改用已設定 SSH 的網址。", "Repository requires authentication (private repo or missing Git/SSH credentials). Please sign in to GitHub on your computer or use an SSH URL.", "リポジトリの認証が必要です（非公開リポジトリまたは Git/SSH 認証未設定）。PC で GitHub にログインするか SSH URL を使用してください。", "Depo kimlik doğrulaması gerektiriyor (özel depo veya Git/SSH kimlik bilgisi eksik). Lütfen bilgisayarınızda GitHub'a giriş yapın veya SSH adresi kullanın.",
		"Kho lưu trữ yêu cầu xác thực (kho riêng tư hoặc chưa cấu hình Git/SSH). Vui lòng đăng nhập GitHub trên máy tính hoặc dùng địa chỉ SSH.", "저장소 인증이 필요합니다 (비공개 저장소이거나 Git/SSH 자격 증명이 없음). 컴퓨터에서 GitHub에 로그인하거나 SSH 주소를 사용해 주세요.", "O repositório exige autenticação (privado ou sem credenciais Git/SSH). Faça login no GitHub no computador ou use um endereço SSH.", "Репозиторий требует авторизации (приватный или нет учётных данных Git/SSH). Войдите в GitHub на компьютере или используйте SSH-адрес.",
		"El repositorio requiere autenticación (privado o sin credenciales Git/SSH). Inicia sesión en GitHub en tu ordenador o usa una URL SSH.", "Repository erfordert Authentifizierung (privat oder fehlende Git/SSH-Zugangsdaten). Bitte am Computer bei GitHub anmelden oder eine SSH-URL verwenden.", "Le dépôt nécessite une authentification (privé ou identifiants Git/SSH manquants). Connectez-vous à GitHub sur votre ordinateur ou utilisez une URL SSH.", "Repositori memerlukan autentikasi (privat atau kredensial Git/SSH belum diatur). Masuk ke GitHub di komputer Anda atau gunakan alamat SSH.",
		"ที่เก็บต้องมีการยืนยันตัวตน (ที่เก็บส่วนตัวหรือยังไม่ได้ตั้งค่า Git/SSH) กรุณาลงชื่อเข้าใช้ GitHub บนคอมพิวเตอร์หรือใช้ URL แบบ SSH", "Il repository richiede autenticazione (privato o credenziali Git/SSH mancanti). Accedi a GitHub sul computer o usa un indirizzo SSH.", "Repozytorium wymaga uwierzytelnienia (prywatne lub brak danych Git/SSH). Zaloguj się do GitHub na komputerze lub użyj adresu SSH.", "يتطلب المستودع مصادقة (مستودع خاص أو بيانات Git/SSH غير مهيأة). يرجى تسجيل الدخول إلى GitHub على الكمبيوتر أو استخدام عنوان SSH.",
		"Репозиторій потребує автентифікації (приватний або немає облікових даних Git/SSH). Увійдіть у GitHub на комп'ютері або використайте SSH-адресу.", "המאגר דורש אימות (מאגר פרטי או חוסר בפרטי Git/SSH). התחבר ל-GitHub במחשב או השתמש בכתובת SSH.", "Repositori memerlukan pengesahan (repositori peribadi atau tiada kelayakan Git/SSH). Sila log masuk GitHub di komputer anda atau guna alamat SSH.",
	},
	"未找到该 GitHub 仓库，请检查 owner/repo 是否拼写正确，或确认私有仓库访问权限。": {
		"找不到該 GitHub 儲存庫，請檢查 owner/repo 拼寫是否正確，或確認私有儲存庫存取權限。", "GitHub repository not found — check the owner/repo spelling or private repo access.", "GitHub リポジトリが見つかりません。owner/repo の綴りや非公開リポジトリのアクセス権を確認してください。", "GitHub deposu bulunamadı — owner/repo yazımını veya özel depo erişimini kontrol edin.",
		"Không tìm thấy kho GitHub này — hãy kiểm tra chính tả owner/repo hoặc quyền truy cập kho riêng tư.", "해당 GitHub 저장소를 찾을 수 없습니다. owner/repo 철자나 비공개 저장소 접근 권한을 확인해 주세요.", "Repositório GitHub não encontrado — verifique a grafia de owner/repo ou o acesso a repositórios privados.", "Репозиторий GitHub не найден — проверьте написание owner/repo или права доступа к приватному репозиторию.",
		"No se encontró el repositorio de GitHub; revisa owner/repo o los permisos del repositorio privado.", "GitHub-Repository nicht gefunden — Schreibweise von owner/repo oder Zugriffsrechte prüfen.", "Dépôt GitHub introuvable — vérifiez l'orthographe owner/repo ou les droits d'accès.", "Repositori GitHub tidak ditemukan — periksa ejaan owner/repo atau izin akses repositori privat.",
		"ไม่พบที่เก็บ GitHub นี้ กรุณาตรวจสอบตัวสะกด owner/repo หรือสิทธิ์เข้าถึงที่เก็บส่วนตัว", "Repository GitHub non trovato: verifica owner/repo o i permessi del repository privato.", "Nie znaleziono repozytorium GitHub — sprawdź pisownię owner/repo lub uprawnienia dostępu.", "لم يتم العثور على مستودع GitHub — تحقق من تهجئة owner/repo أو صلاحيات الوصول للمستودع الخاص.",
		"Репозиторій GitHub не знайдено — перевірте написання owner/repo або права доступу до приватного репозиторію.", "מאגר ה-GitHub לא נמצא — בדוק את האיות של owner/repo או הרשאות למאגר פרטי.", "Repositori GitHub tidak ditemui — semak ejaan owner/repo atau akses repositori peribadi.",
	},
	"无法连接 GitHub，请检查本机网络或代理配置后重试。": {
		"無法連線至 GitHub，請檢查本機網路或代理設定後重試。", "Cannot reach GitHub — please check your computer's network or proxy settings and try again.", "GitHub に接続できません。PC のネットワークまたはプロキシ設定を確認して再試行してください。", "GitHub'a bağlanılamadı — lütfen bilgisayarınızın ağ veya proxy ayarlarını kontrol edip tekrar deneyin.",
		"Không thể kết nối GitHub — vui lòng kiểm tra mạng hoặc cấu hình proxy trên máy tính rồi thử lại.", "GitHub에 연결할 수 없습니다. 컴퓨터의 네트워크 또는 프록시 설정을 확인 후 다시 시도해 주세요.", "Não foi possível conectar ao GitHub — verifique a rede ou proxy do computador e tente novamente.", "Не удалось подключиться к GitHub — проверьте сеть или настройки прокси на компьютере и повторите попытку.",
		"No se pudo conectar con GitHub; revisa la red o el proxy del ordenador e inténtalo de nuevo.", "Verbindung zu GitHub fehlgeschlagen — bitte Netzwerk- oder Proxy-Einstellungen am Computer prüfen.", "Impossible de joindre GitHub — vérifiez le réseau ou le proxy de l'ordinateur et réessayez.", "Tidak dapat terhubung ke GitHub — periksa jaringan atau pengaturan proxy komputer lalu coba lagi.",
		"ไม่สามารถเชื่อมต่อ GitHub ได้ กรุณาตรวจสอบเครือข่ายหรือพร็อกซีบนคอมพิวเตอร์แล้วลองใหม่", "Impossibile connettersi a GitHub: controlla la rete o il proxy del computer e riprova.", "Nie można połączyć się z GitHub — sprawdź sieć lub ustawienia proxy komputera i spróbuj ponownie.", "تعذر الاتصال بـ GitHub — يرجى التحقق من شبكة الكمبيوتر أو إعدادات البروكسي وإعادة المحاولة.",
		"Не вдалося підключитися до GitHub — перевірте мережу або проксі на комп'ютері та повторіть спробу.", "לא ניתן להתחבר ל-GitHub — בדוק את הרשת או הגדרות הפרוקסי במחשב ונסה שוב.", "Tidak dapat menyambung ke GitHub — sila semak tetapan rangkaian atau proksi komputer dan cuba lagi.",
	},
	"克隆失败，请稍后重试": {
		"複製失敗，請稍後再試", "Clone failed, please try again later", "クローンに失敗しました。しばらくしてから再試行してください", "Klonlama başarısız oldu, lütfen daha sonra tekrar deneyin",
		"Nhân bản thất bại, vui lòng thử lại sau", "복제에 실패했습니다. 잠시 후 다시 시도해 주세요", "Falha na clonagem, tente novamente mais tarde", "Не удалось клонировать, попробуйте позже",
		"Error al clonar, inténtalo más tarde", "Klonen fehlgeschlagen, bitte später erneut versuchen", "Échec du clonage, veuillez réessayer plus tard", "Kloning gagal, silakan coba lagi nanti",
		"การโคลนล้มเหลว กรุณาลองใหม่ภายหลัง", "Clonazione non riuscita, riprova più tardi", "Klonowanie nie powiodło się, spróbuj ponownie później", "فشل الاستنساخ، يرجى المحاولة لاحقاً",
		"Помилка клонування, спробуйте пізніше", "השכפול נכשל, אנא נסה שוב מאוחר יותר", "Pengklonan gagal, sila cuba lagi nanti",
	},

	// Swarm fallback title
	"蜂群协作": {
		"蜂群協作", "Swarm", "スウォーム", "Sürü İş Birliği",
		"Cộng tác Swarm", "Swarm 협업", "Colaboração Swarm", "Работа в рое (Swarm)",
		"Colaboración Swarm", "Swarm-Zusammenarbeit", "Collaboration Swarm", "Kolaborasi Swarm",
		"การทำงานร่วมกันแบบ Swarm", "Collaborazione Swarm", "Współpraca Swarm", "تعاون Swarm",
		"Співпраця Swarm", "שיתוף פעולה Swarm", "Kolaborasi Swarm",
	},

	// Cockpit / Power Tools hints & reasons
	"请安装 Cockpit Tools,并在网关里用 mgy cockpit 进行配置,即可享受备用账号切换等功能": {
		"請安裝 Cockpit Tools，並在閘道中執行 mgy cockpit 進行設定，即可使用備用帳號切換等功能", "Install Cockpit Tools and run `mgy cockpit` on the gateway to enable backup account switching", "Cockpit Tools をインストールし、ゲートウェイで `mgy cockpit` を設定すると予備アカウント切替などが利用できます", "Yedek hesap geçişini etkinleştirmek için Cockpit Tools'u kurun ve ağ geçidinde `mgy cockpit` ile yapılandırın",
		"Hãy cài Cockpit Tools và chạy `mgy cockpit` trên cổng để bật tính năng chuyển đổi tài khoản dự phòng", "Cockpit Tools를 설치하고 게이트웨이에서 `mgy cockpit`을 설정하면 백업 계정 전환 기능을 사용할 수 있습니다", "Instale o Cockpit Tools e configure com `mgy cockpit` no gateway para alternar contas de backup", "Установите Cockpit Tools и выполните `mgy cockpit` на шлюзе, чтобы включить переключение резервных аккаунтов",
		"Instala Cockpit Tools y ejecuta `mgy cockpit` en el gateway para habilitar el cambio de cuentas de respaldo", "Installiere Cockpit Tools und führe `mgy cockpit` am Gateway aus, um den Kontowechsel zu aktivieren", "Installez Cockpit Tools et exécutez `mgy cockpit` sur la passerelle pour activer le changement de compte", "Pasang Cockpit Tools dan jalankan `mgy cockpit` di gateway untuk mengaktifkan pergantian akun cadangan",
		"ติดตั้ง Cockpit Tools และตั้งค่าด้วย `mgy cockpit` บนเกตเวย์ เพื่อเปิดใช้งานการสลับบัญชีสำรอง", "Installa Cockpit Tools ed esegui `mgy cockpit` sul gateway per abilitare il cambio account di backup", "Zainstaluj Cockpit Tools i uruchom `mgy cockpit` na bramie, aby włączyć przełączanie kont zapasowych", "ثبّت Cockpit Tools وشغّل `mgy cockpit` على البوابة لتفعيل تبديل الحسابات الاحتياطية",
		"Встановіть Cockpit Tools і виконайте `mgy cockpit` на шлюзі, щоб увімкнути перемикання резервних акаунтів", "התקן את Cockpit Tools והרץ `mgy cockpit` בשער כדי להפעיל החלפת חשבונות גיבוי", "Pasang Cockpit Tools dan jalankan `mgy cockpit` pada get laluan untuk mengaktifkan pertukaran akaun sandaran",
	},
	"当前已配置 MGY_ACCOUNT_BACKEND=powertools，但未检测到 Power Tools 多账号数据（~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json），请先在 Antigravity 桌面端的 Power Tools 中登录并保存账号": {
		"目前已設定 MGY_ACCOUNT_BACKEND=powertools，但未偵測到 Power Tools 多帳號資料（~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json），請先在 Antigravity 桌面端的 Power Tools 中登入並儲存帳號", "MGY_ACCOUNT_BACKEND=powertools is set, but no Power Tools account data was found (~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json). Sign in and save accounts in Power Tools on desktop first.", "MGY_ACCOUNT_BACKEND=powertools が設定されていますが、Power Tools のアカウントデータ（~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json）が見つかりません。先にデスクトップ版の Power Tools でログインして保存してください。", "MGY_ACCOUNT_BACKEND=powertools ayarlı, ancak Power Tools hesap verisi (~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json) bulunamadı. Önce masaüstü Antigravity Power Tools'ta oturum açıp hesapları kaydedin.",
		"Đã cấu hình MGY_ACCOUNT_BACKEND=powertools nhưng không tìm thấy dữ liệu tài khoản Power Tools (~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json). Vui lòng đăng nhập và lưu tài khoản trong Power Tools trên máy tính trước.", "MGY_ACCOUNT_BACKEND=powertools가 설정되었지만 Power Tools 계정 데이터(~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json)를 찾을 수 없습니다. 데스크톱 Power Tools에서 먼저 로그인하여 저장해 주세요.", "MGY_ACCOUNT_BACKEND=powertools está configurado, mas não foram encontrados dados de contas do Power Tools (~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json). Faça login e salve as contas no Power Tools no desktop primeiro.", "Задан MGY_ACCOUNT_BACKEND=powertools, но данные аккаунтов Power Tools (~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json) не найдены. Сначала войдите и сохраните аккаунты в Power Tools на ПК.",
		"MGY_ACCOUNT_BACKEND=powertools está configurado, pero no se encontraron datos de cuentas de Power Tools (~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json). Inicia sesión y guarda cuentas en Power Tools en el escritorio primero.", "MGY_ACCOUNT_BACKEND=powertools ist gesetzt, aber keine Power-Tools-Kontodaten gefunden (~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json). Bitte zuerst in Power Tools am Desktop anmelden und Konten speichern.", "MGY_ACCOUNT_BACKEND=powertools est défini, mais aucune donnée Power Tools n'a été trouvée (~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json). Connectez-vous d'abord dans Power Tools sur le bureau.", "MGY_ACCOUNT_BACKEND=powertools diatur, tetapi data akun Power Tools (~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json) tidak ditemukan. Masuk dan simpan akun di Power Tools desktop terlebih dahulu.",
		"ตั้งค่า MGY_ACCOUNT_BACKEND=powertools แล้ว แต่ไม่พบข้อมูลบัญชี Power Tools (~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json) กรุณาเข้าสู่ระบบและบันทึกบัญชีใน Power Tools บนเดสก์ท็อปก่อน", "MGY_ACCOUNT_BACKEND=powertools è impostato, ma non sono stati trovati dati account di Power Tools (~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json). Accedi e salva gli account in Power Tools su desktop.", "Ustawiono MGY_ACCOUNT_BACKEND=powertools, ale nie znaleziono danych kont Power Tools (~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json). Najpierw zaloguj się i zapisz konta w Power Tools na komputerze.", "تم ضبط MGY_ACCOUNT_BACKEND=powertools، ولكن لم يتم العثور على بيانات حسابات Power Tools (~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json). سجّل الدخول واحفظ الحسابات في Power Tools على سطح المكتب أولاً.",
		"Налаштовано MGY_ACCOUNT_BACKEND=powertools, але дані акаунтів Power Tools (~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json) не знайдено. Спочатку увійдіть і збережіть акаунти в Power Tools на ПК.", "הוגדר MGY_ACCOUNT_BACKEND=powertools, אך לא נמצאו נתוני חשבונות Power Tools (~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json). התחבר ושמור חשבונות ב-Power Tools במחשב תחילה.", "MGY_ACCOUNT_BACKEND=powertools ditetapkan, tetapi tiada data akaun Power Tools ditemui (~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json). Sila log masuk dan simpan akaun dalam Power Tools di desktop dahulu.",
	},
	"未找到 Cockpit 配置文件 (~/.antigravity_cockpit/config.json)": {
		"找不到 Cockpit 設定檔 (~/.antigravity_cockpit/config.json)", "Cockpit config file not found (~/.antigravity_cockpit/config.json)", "Cockpit 設定ファイル (~/.antigravity_cockpit/config.json) が見つかりません", "Cockpit yapılandırma dosyası bulunamadı (~/.antigravity_cockpit/config.json)",
		"Không tìm thấy tệp cấu hình Cockpit (~/.antigravity_cockpit/config.json)", "Cockpit 설정 파일(~/.antigravity_cockpit/config.json)을 찾을 수 없습니다", "Arquivo de configuração do Cockpit não encontrado (~/.antigravity_cockpit/config.json)", "Файл конфигурации Cockpit не найден (~/.antigravity_cockpit/config.json)",
		"Archivo de configuración de Cockpit no encontrado (~/.antigravity_cockpit/config.json)", "Cockpit-Konfigurationsdatei nicht gefunden (~/.antigravity_cockpit/config.json)", "Fichier de configuration Cockpit introuvable (~/.antigravity_cockpit/config.json)", "File konfigurasi Cockpit tidak ditemukan (~/.antigravity_cockpit/config.json)",
		"ไม่พบไฟล์การตั้งค่า Cockpit (~/.antigravity_cockpit/config.json)", "File di configurazione Cockpit non trovato (~/.antigravity_cockpit/config.json)", "Nie znaleziono pliku konfiguracyjnego Cockpit (~/.antigravity_cockpit/config.json)", "لم يتم العثور على ملف إعداد Cockpit (~/.antigravity_cockpit/config.json)",
		"Файл конфігурації Cockpit не знайдено (~/.antigravity_cockpit/config.json)", "קובץ התצורה של Cockpit לא נמצא (~/.antigravity_cockpit/config.json)", "Fail konfigurasi Cockpit tidak ditemui (~/.antigravity_cockpit/config.json)",
	},
	"HTTP 报表服务未开启 (report_enabled: false)": {
		"HTTP 報表服務未開啟 (report_enabled: false)", "HTTP report service is disabled (report_enabled: false)", "HTTP レポートサービスが無効です (report_enabled: false)", "HTTP rapor servisi devre dışı (report_enabled: false)",
		"Dịch vụ báo cáo HTTP chưa được bật (report_enabled: false)", "HTTP 리포트 서비스가 꺼져 있습니다 (report_enabled: false)", "Serviço de relatório HTTP desativado (report_enabled: false)", "HTTP-служба отчётов отключена (report_enabled: false)",
		"El servicio de informes HTTP está desactivado (report_enabled: false)", "HTTP-Berichtsdienst ist deaktiviert (report_enabled: false)", "Le service de rapport HTTP est désactivé (report_enabled: false)", "Layanan laporan HTTP nonaktif (report_enabled: false)",
		"บริการรายงาน HTTP ปิดอยู่ (report_enabled: false)", "Servizio report HTTP disabilitato (report_enabled: false)", "Usługa raportów HTTP jest wyłączona (report_enabled: false)", "خدمة تقارير HTTP معطّلة (report_enabled: false)",
		"HTTP-служба звітів вимкнена (report_enabled: false)", "שירות דוחות ה-HTTP מושבת (report_enabled: false)", "Perkhidmatan laporan HTTP dinyahdayakan (report_enabled: false)",
	},
	"访问 Token 尚未配置 (处于默认占位符 'change-this-token')": {
		"存取 Token 尚未設定（仍為預設佔位符 'change-this-token'）", "Access token is not configured (still default placeholder 'change-this-token')", "アクセストークンが未設定です（デフォルト値 'change-this-token' のまま）", "Erişim jetonu yapılandırılmamış (varsayılan 'change-this-token' değerinde)",
		"Token truy cập chưa được cấu hình (vẫn là giá trị mặc định 'change-this-token')", "액세스 토큰이 설정되지 않았습니다 (기본값 'change-this-token')", "Token de acesso não configurado (ainda no padrão 'change-this-token')", "Токен доступа не настроен (осталось значение по умолчанию 'change-this-token')",
		"El token de acceso no está configurado (sigue con 'change-this-token')", "Zugriffstoken ist nicht konfiguriert (noch Standardwert 'change-this-token')", "Jeton d'accès non configuré (encore sur 'change-this-token')", "Token akses belum dikonfigurasi (masih default 'change-this-token')",
		"ยังไม่ได้ตั้งค่าโทเค็นการเข้าถึง (ยังเป็นค่าเริ่มต้น 'change-this-token')", "Token di accesso non configurato (ancora su 'change-this-token')", "Token dostępu nie jest skonfigurowany (nadal domyślny 'change-this-token')", "رمز الوصول غير مهيأ (لا يزال على القيمة الافتراضية 'change-this-token')",
		"Токен доступу не налаштовано (залишилося типове 'change-this-token')", "אסימון הגישה לא הוגדר (עדיין על ברירת המחדל 'change-this-token')", "Token akses belum dikonfigurasi (masih pemegang tempat 'change-this-token')",
	},
	"HTTP 401 Unauthorized (token 错误或无效)": {
		"HTTP 401 Unauthorized（Token 錯誤或無效）", "HTTP 401 Unauthorized (invalid token)", "HTTP 401 Unauthorized（トークンが無効です）", "HTTP 401 Unauthorized (geçersiz jeton)",
		"HTTP 401 Unauthorized (token sai hoặc không hợp lệ)", "HTTP 401 Unauthorized (토큰 오류 또는 무효)", "HTTP 401 Unauthorized (token inválido)", "HTTP 401 Unauthorized (неверный или недействительный токен)",
		"HTTP 401 Unauthorized (token inválido)", "HTTP 401 Unauthorized (ungültiges Token)", "HTTP 401 Unauthorized (jeton invalide)", "HTTP 401 Unauthorized (token tidak valid)",
		"HTTP 401 Unauthorized (โทเค็นไม่ถูกต้อง)", "HTTP 401 Unauthorized (token non valido)", "HTTP 401 Unauthorized (nieprawidłowy token)", "HTTP 401 Unauthorized (رمز غير صالح)",
		"HTTP 401 Unauthorized (неправильний або недійсний токен)", "HTTP 401 Unauthorized (אסימון שגוי או לא תקין)", "HTTP 401 Unauthorized (token tidak sah)",
	},

	// Native Memory & Rules validation / persistence errors
	"无效的 Native Memory scope 或路径": {
		"無效的 Native Memory scope 或路徑", "Invalid Native Memory scope or path", "無効な Native Memory スコープまたはパスです", "Geçersiz Native Memory kapsamı veya yolu",
		"Phạm vi hoặc đường dẫn Native Memory không hợp lệ", "유효하지 않은 Native Memory 범위 또는 경로입니다", "Escopo ou caminho do Native Memory inválido", "Недопустимая область или путь Native Memory",
		"Ámbito o ruta de Native Memory no válidos", "Ungültiger Native-Memory-Bereich oder -Pfad", "Portée ou chemin Native Memory invalide", "Cakupan atau jalur Native Memory tidak valid",
		"ขอบเขตหรือเส้นทาง Native Memory ไม่ถูกต้อง", "Ambito o percorso Native Memory non valido", "Nieprawidłowy zakres lub ścieżka Native Memory", "نطاق أو مسار Native Memory غير صالح",
		"Неприпустима область або шлях Native Memory", "טווח או נתיב Native Memory לא תקין", "Skop atau laluan Native Memory tidak sah",
	},
	"删除 Native Memory 失败": {
		"刪除 Native Memory 失敗", "Failed to delete Native Memory", "Native Memory の削除に失敗しました", "Native Memory silinemedi",
		"Xóa Native Memory thất bại", "Native Memory 삭제에 실패했습니다", "Falha ao excluir Native Memory", "Не удалось удалить Native Memory",
		"Error al eliminar Native Memory", "Löschen von Native Memory fehlgeschlagen", "Échec de la suppression de Native Memory", "Gagal menghapus Native Memory",
		"ลบ Native Memory ไม่สำเร็จ", "Impossibile eliminare Native Memory", "Nie udało się usunąć Native Memory", "فشل حذف Native Memory",
		"Не вдалося видалити Native Memory", "מחיקת Native Memory נכשלה", "Gagal memadam Native Memory",
	},
	"保存 Native Memory 失败": {
		"儲存 Native Memory 失敗", "Failed to save Native Memory", "Native Memory の保存に失敗しました", "Native Memory kaydedilemedi",
		"Lưu Native Memory thất bại", "Native Memory 저장에 실패했습니다", "Falha ao salvar Native Memory", "Не удалось сохранить Native Memory",
		"Error al guardar Native Memory", "Speichern von Native Memory fehlgeschlagen", "Échec de l'enregistrement de Native Memory", "Gagal menyimpan Native Memory",
		"บันทึก Native Memory ไม่สำเร็จ", "Impossibile salvare Native Memory", "Nie udało się zapisać Native Memory", "فشل حفظ Native Memory",
		"Не вдалося зберегти Native Memory", "שמירת Native Memory נכשלה", "Gagal menyimpan Native Memory",
	},
	"未指定工作区路径": {
		"未指定工作區路徑", "Workspace path is required", "ワークスペースパスが指定されていません", "Çalışma alanı yolu belirtilmedi",
		"Chưa chỉ định đường dẫn không gian làm việc", "작업 영역 경로가 지정되지 않았습니다", "Caminho do espaço de trabalho não especificado", "Путь к рабочей области не указан",
		"No se especificó la ruta del espacio de trabajo", "Arbeitsbereichspfad nicht angegeben", "Chemin de l'espace de travail non spécifié", "Jalur ruang kerja tidak ditentukan",
		"ไม่ได้ระบุเส้นทางพื้นที่ทำงาน", "Percorso dell'area di lavoro non specificato", "Nie podano ścieżki obszaru roboczego", "لم يتم تحديد مسار مساحة العمل",
		"Шлях до робочої області не вказано", "נתיב סביבת העבודה לא צוין", "Laluan ruang kerja tidak dinyatakan",
	},
	"路径不在允许的记忆与规则目录内": {
		"路徑不在允許的記憶與規則目錄內", "Path is outside the allowed memories and rules directories", "パスが許可されたメモリ・ルールディレクトリ外です", "Yol izin verilen bellek ve kural dizinlerinin dışında",
		"Đường dẫn nằm ngoài thư mục bộ nhớ và quy tắc được phép", "경로가 허용된 메모리 및 규칙 디렉터리 밖에 있습니다", "O caminho está fora dos diretórios de memórias e regras permitidos", "Путь находится вне разрешённых каталогов памяти и правил",
		"La ruta está fuera de los directorios de memorias y reglas permitidos", "Pfad liegt außerhalb der erlaubten Speicher- und Regelverzeichnisse", "Le chemin se trouve hors des répertoires de mémoires et de règles autorisés", "Jalur berada di luar direktori memori dan aturan yang diizinkan",
		"เส้นทางอยู่นอกโฟลเดอร์หน่วยความจำและกฎที่อนุญาต", "Il percorso è al di fuori delle directory consentite per memorie e regole", "Ścieżka znajduje się poza dozwolonymi katalogami pamięci i reguł", "المسار خارج مجلدات الذاكرة والقواعد المسموح بها",
		"Шлях виходить за межі дозволених каталогів пам'яті та правил", "הנתיב מחוץ לתיקיות הזיכרון והכללים המורשות", "Laluan berada di luar direktori memori dan peraturan yang dibenarkan",
	},
	"拒绝写入非法或符号链接路径": {
		"拒絕寫入非法或符號連結路徑", "Refusing to write to an invalid or symlink path", "不正なパスまたはシンボリックリンクへの書き込みを拒否しました", "Geçersiz veya sembolik bağlantı yoluna yazma reddedildi",
		"Từ chối ghi vào đường dẫn không hợp lệ hoặc liên kết tượng trưng", "유효하지 않거나 심볼릭 링크인 경로에 쓰기가 거부되었습니다", "Recusado gravar em caminho inválido ou link simbólico", "Отказ в записи в недопустимый путь или символическую ссылку",
		"Se rechazó escribir en una ruta no válida o un enlace simbólico", "Schreiben in ungültigen Pfad oder Symlink abgelehnt", "Écriture refusée vers un chemin invalide ou un lien symbolique", "Menolak menulis ke jalur tidak valid atau tautan simbolis",
		"ปฏิเสธการเขียนไปยังเส้นทางที่ไม่ถูกต้องหรือซิมลิงก์", "Scrittura rifiutata su percorso non valido o collegamento simbolico", "Odmowa zapisu do nieprawidłowej ścieżki lub dowiązania symbolicznego", "تم رفض الكتابة إلى مسار غير صالح أو رابط رمزي",
		"Відмова у записі до неприпустимого шляху або символічного посилання", "נדחתה כתיבה לנתיב לא חוקי או קישור סימבולי", "Menolak penulisan ke laluan tidak sah atau pautan simbolik",
	},
}

var apiPrefixL10n = []apiPrefixRule{
	{
		prefix: "附件不存在或已过期: ",
		tpl: l10n19{
			"附件不存在或已過期: %s", "Attachment not found or expired: %s", "添付ファイルが存在しないか期限切れです: %s", "Ek bulunamadı veya süresi doldu: %s",
			"Tệp đính kèm không tồn tại hoặc đã hết hạn: %s", "첨부 파일이 없거나 만료되었습니다: %s", "Anexo não encontrado ou expirado: %s", "Вложение не найдено или устарело: %s",
			"Adjunto no encontrado o expirado: %s", "Anhang nicht gefunden oder abgelaufen: %s", "Pièce jointe introuvable ou expirée : %s", "Lampiran tidak ditemukan atau kedaluwarsa: %s",
			"ไม่พบไฟล์แนบหรือหมดอายุแล้ว: %s", "Allegato non trovato o scaduto: %s", "Załącznik nie istnieje lub wygasł: %s", "المرفق غير موجود أو منتهي الصلاحية: %s",
			"Вкладення не знайдено або термін минув: %s", "הקובץ המצורף לא נמצא או פג תוקפו: %s", "Lampiran tidak ditemui atau tamat tempoh: %s",
		},
	},
	{
		prefix: "非法路径: ",
		tpl: l10n19{
			"非法路徑: %s", "Invalid path: %s", "不正なパス: %s", "Geçersiz yol: %s",
			"Đường dẫn không hợp lệ: %s", "허용되지 않은 경로: %s", "Caminho inválido: %s", "Недопустимый путь: %s",
			"Ruta no válida: %s", "Ungültiger Pfad: %s", "Chemin invalide : %s", "Jalur tidak valid: %s",
			"เส้นทางไม่ถูกต้อง: %s", "Percorso non valido: %s", "Nieprawidłowa ścieżka: %s", "مسار غير صالح: %s",
			"Неприпустимий шлях: %s", "נתיב לא חוקי: %s", "Laluan tidak sah: %s",
		},
	},
	{
		prefix: "路径不在当前变更列表中: ",
		tpl: l10n19{
			"路徑不在目前變更清單中: %s", "Path is not in current changes: %s", "パスが現在の変更一覧にありません: %s", "Yol mevcut değişikliklerde yok: %s",
			"Đường dẫn không nằm trong danh sách thay đổi hiện tại: %s", "경로가 현재 변경 목록에 없습니다: %s", "Caminho não está nas alterações atuais: %s", "Путь отсутствует в текущем списке изменений: %s",
			"La ruta no está en los cambios actuales: %s", "Pfad ist nicht in den aktuellen Änderungen: %s", "Le chemin ne figure pas dans les modifications actuelles : %s", "Jalur tidak ada dalam daftar perubahan saat ini: %s",
			"เส้นทางไม่อยู่ในรายการเปลี่ยนแปลงปัจจุบัน: %s", "Il percorso non è nelle modifiche correnti: %s", "Ścieżka nie znajduje się na liście bieżących zmian: %s", "المسار ليس ضمن التغييرات الحالية: %s",
			"Шлях відсутній у поточному списку змін: %s", "הנתיב אינו ברשימת השינויים הנוכחית: %s", "Laluan tiada dalam senarai perubahan semasa: %s",
		},
	},
	{
		prefix: "存在未解决的冲突: ",
		tpl: l10n19{
			"存在未解決的衝突: %s", "Unresolved conflict: %s", "未解決の競合があります: %s", "Çözülmemiş çakışma var: %s",
			"Có xung đột chưa được giải quyết: %s", "해결되지 않은 충돌이 있습니다: %s", "Conflito não resolvido: %s", "Есть неразрешённый конфликт: %s",
			"Conflicto sin resolver: %s", "Ungelöster Konflikt: %s", "Conflit non résolu : %s", "Ada konflik yang belum terselesaikan: %s",
			"มีข้อขัดแย้งที่ยังไม่ได้แก้ไข: %s", "Conflitto non risolto: %s", "Nierozwiązany konflikt: %s", "يوجد تعارض غير محلول: %s",
			"Є невирішений конфлікт: %s", "קיימת התנגשות שלא נפתרה: %s", "Terdapat konflik yang belum diselesaikan: %s",
		},
	},
	{
		prefix: "非法的分支名称: ",
		tpl: l10n19{
			"非法的分支名稱: %s", "Invalid branch name: %s", "無効なブランチ名: %s", "Geçersiz dal adı: %s",
			"Tên nhánh không hợp lệ: %s", "잘못된 브랜치 이름: %s", "Nome de branch inválido: %s", "Недопустимое имя ветки: %s",
			"Nombre de rama no válido: %s", "Ungültiger Branch-Name: %s", "Nom de branche invalide : %s", "Nama cabang tidak valid: %s",
			"ชื่อบรานช์ไม่ถูกต้อง: %s", "Nome branch non valido: %s", "Nieprawidłowa nazwa gałęzi: %s", "اسم فرع غير صالح: %s",
			"Неприпустима назва гілки: %s", "שם ענף לא חוקי: %s", "Nama cabang tidak sah: %s",
		},
	},
	{
		prefix: "不支持的工作区地址: ",
		tpl: l10n19{
			"不支援的工作區位址: %s", "Unsupported workspace address: %s", "未対応のワークスペースアドレス: %s", "Desteklenmeyen çalışma alanı adresi: %s",
			"Địa chỉ không gian làm việc không được hỗ trợ: %s", "지원되지 않는 작업 영역 주소: %s", "Endereço de espaço de trabalho não suportado: %s", "Неподдерживаемый адрес рабочей области: %s",
			"Dirección de espacio de trabajo no compatible: %s", "Nicht unterstützte Arbeitsbereichsadresse: %s", "Adresse d'espace de travail non prise en charge : %s", "Alamat ruang kerja tidak didukung: %s",
			"ไม่รองรับที่อยู่พื้นที่ทำงาน: %s", "Indirizzo area di lavoro non supportato: %s", "Nieobsługiwany adres obszaru roboczego: %s", "عنوان مساحة عمل غير مدعوم: %s",
			"Непідтримувана адреса робочої області: %s", "כתובת סביבת עבודה לא נתמכת: %s", "Alamat ruang kerja tidak disokong: %s",
		},
	},
	{
		prefix: "查询会话工作区失败: ", localizeArg: true,
		tpl: l10n19{
			"查詢對話工作區失敗: %s", "Failed to query session workspace: %s", "セッションのワークスペース照会に失敗しました: %s", "Oturum çalışma alanı sorgulanamadı: %s",
			"Truy vấn không gian làm việc của phiên thất bại: %s", "세션 작업 영역 조회 실패: %s", "Falha ao consultar espaço de trabalho da sessão: %s", "Не удалось получить рабочую область сессии: %s",
			"Error al consultar el espacio de trabajo de la sesión: %s", "Arbeitsbereich der Sitzung konnte nicht abgefragt werden: %s", "Échec de la requête d'espace de travail : %s", "Gagal menanyakan ruang kerja sesi: %s",
			"ค้นหาพื้นที่ทำงานของเซสชันไม่สำเร็จ: %s", "Impossibile recuperare l'area di lavoro della sessione: %s", "Nie udało się pobrać obszaru roboczego sesji: %s", "فشل الاستعلام عن مساحة عمل الجلسة: %s",
			"Не вдалося отримати робочу область сесії: %s", "איתור סביבת העבודה של השיחה נכשל: %s", "Gagal menyemak ruang kerja sesi: %s",
		},
	},
	{
		prefix: "无法读取图片文件: ",
		tpl: l10n19{
			"無法讀取圖片檔案: %s", "Failed to read image file: %s", "画像ファイルを読み込めません: %s", "Görsel dosyası okunamadı: %s",
			"Không thể đọc tệp hình ảnh: %s", "이미지 파일을 읽을 수 없습니다: %s", "Não foi possível ler o arquivo de imagem: %s", "Не удалось прочитать файл изображения: %s",
			"No se pudo leer el archivo de imagen: %s", "Bilddatei konnte nicht gelesen werden: %s", "Impossible de lire le fichier image : %s", "Tidak dapat membaca file gambar: %s",
			"ไม่สามารถอ่านไฟล์รูปภาพได้: %s", "Impossibile leggere il file immagine: %s", "Nie można odczytać pliku obrazu: %s", "تعذر قراءة ملف الصورة: %s",
			"Не вдалося прочитати файл зображення: %s", "לא ניתן לקרוא את קובץ התמונה: %s", "Tidak dapat membaca fail imej: %s",
		},
	},
	{
		prefix: "图片文件读取不完整: ",
		tpl: l10n19{
			"圖片檔案讀取不完整: %s", "Incomplete image read: %s", "画像ファイルの読み込みが不完全です: %s", "Görsel dosyası eksik okundu: %s",
			"Đọc tệp hình ảnh không đầy đủ: %s", "이미지 파일을 완전히 읽지 못했습니다: %s", "Leitura incompleta do arquivo de imagem: %s", "Неполное чтение файла изображения: %s",
			"Lectura incompleta del archivo de imagen: %s", "Bilddatei unvollständig gelesen: %s", "Lecture incomplète du fichier image : %s", "Pembacaan file gambar tidak lengkap: %s",
			"อ่านไฟล์รูปภาพไม่สมบูรณ์: %s", "Lettura incompleta del file immagine: %s", "Niepełny odczyt pliku obrazu: %s", "قراءة غير مكتملة لملف الصورة: %s",
			"Неповне читання файлу зображення: %s", "קריאת קובץ התמונה לא הושלמה: %s", "Bacaan fail imej tidak lengkap: %s",
		},
	},
	{
		prefix: "无法校验图片尾部数据: ",
		tpl: l10n19{
			"無法校驗圖片尾部資料: %s", "Failed to verify image trailer: %s", "画像末尾データの検証に失敗しました: %s", "Görsel son verisi doğrulanamadı: %s",
			"Không thể xác minh dữ liệu cuối ảnh: %s", "이미지 끝 데이터를 확인할 수 없습니다: %s", "Não foi possível verificar o final da imagem: %s", "Не удалось проверить конец файла изображения: %s",
			"No se pudo verificar el final de la imagen: %s", "Bildende konnte nicht geprüft werden: %s", "Impossible de vérifier la fin de l'image : %s", "Tidak dapat memverifikasi akhir file gambar: %s",
			"ไม่สามารถตรวจสอบส่วนท้ายของรูปภาพได้: %s", "Impossibile verificare la parte finale dell'immagine: %s", "Nie można zweryfikować końca pliku obrazu: %s", "تعذر التحقق من نهاية بيانات الصورة: %s",
			"Не вдалося перевірити кінець файлу зображення: %s", "לא ניתן לאמת את סוף קובץ התמונה: %s", "Tidak dapat mengesahkan hujung data imej: %s",
		},
	},
	{
		prefix: "图片文件尾部读取失败: ",
		tpl: l10n19{
			"圖片檔案尾部讀取失敗: %s", "Failed to read image trailer: %s", "画像末尾の読み込みに失敗しました: %s", "Görsel sonu okunamadı: %s",
			"Đọc phần cuối tệp ảnh thất bại: %s", "이미지 끝 부분 읽기 실패: %s", "Falha ao ler o final da imagem: %s", "Ошибка чтения конца файла изображения: %s",
			"Error al leer el final de la imagen: %s", "Lesen des Bildendes fehlgeschlagen: %s", "Échec de la lecture de la fin de l'image : %s", "Gagal membaca bagian akhir file gambar: %s",
			"อ่านส่วนท้ายของไฟล์รูปภาพไม่สำเร็จ: %s", "Errore nella lettura finale dell'immagine: %s", "Błąd odczytu końca pliku obrazu: %s", "فشل قراءة نهاية ملف الصورة: %s",
			"Помилка читання кінця файлу зображення: %s", "קריאת סוף קובץ התמונה נכשלה: %s", "Gagal membaca hujung fail imej: %s",
		},
	},
	{
		prefix: "无法重置图片读取偏移: ",
		tpl: l10n19{
			"無法重設圖片讀取偏移: %s", "Failed to reset image read offset: %s", "画像読み込み位置のリセットに失敗しました: %s", "Görsel okuma konumu sıfırlanamadı: %s",
			"Không thể đặt lại vị trí đọc ảnh: %s", "이미지 읽기 위치 초기화 실패: %s", "Falha ao redefinir a posição de leitura da imagem: %s", "Не удалось сбросить позицию чтения изображения: %s",
			"No se pudo restablecer el desplazamiento de lectura de la imagen: %s", "Bild-Leseposition konnte nicht zurückgesetzt werden: %s", "Impossible de réinitialiser la position de lecture : %s", "Gagal mengatur ulang posisi baca gambar: %s",
			"ไม่สามารถรีเซ็ตตำแหน่งการอ่านรูปภาพได้: %s", "Impossibile reimpostare l'offset di lettura immagine: %s", "Nie można zresetować pozycji odczytu obrazu: %s", "تعذر إعادة ضبط موضع قراءة الصورة: %s",
			"Не вдалося скинути позицію читання зображення: %s", "איפוס מיקום קריאת התמונה נכשל: %s", "Gagal menetapkan semula ofset bacaan imej: %s",
		},
	},
	{
		prefix: "无法打开上传图片: ",
		tpl: l10n19{
			"無法開啟上傳圖片: %s", "Failed to open uploaded image: %s", "アップロード画像を開けません: %s", "Yüklenen görsel açılamadı: %s",
			"Không thể mở ảnh đã tải lên: %s", "업로드된 이미지를 열 수 없습니다: %s", "Não foi possível abrir a imagem enviada: %s", "Не удалось открыть загруженное изображение: %s",
			"No se pudo abrir la imagen subida: %s", "Hochgeladenes Bild konnte nicht geöffnet werden: %s", "Impossible d'ouvrir l'image téléversée : %s", "Tidak dapat membuka gambar yang diunggah: %s",
			"ไม่สามารถเปิดรูปภาพที่อัปโหลดได้: %s", "Impossibile aprire l'immagine caricata: %s", "Nie można otworzyć przesłanego obrazu: %s", "تعذر فتح الصورة المرفوعة: %s",
			"Не вдалося відкрити завантажене зображення: %s", "לא ניתן לפתוח את התמונה שהועלתה: %s", "Tidak dapat membuka imej yang dimuat naik: %s",
		},
	},
	{
		prefix: "无法读取图片元数据: ",
		tpl: l10n19{
			"無法讀取圖片中繼資料: %s", "Failed to read image metadata: %s", "画像のメタデータを読み込めません: %s", "Görsel meta verileri okunamadı: %s",
			"Không thể đọc siêu dữ liệu ảnh: %s", "이미지 메타데이터를 읽을 수 없습니다: %s", "Não foi possível ler os metadados da imagem: %s", "Не удалось прочитать метаданные изображения: %s",
			"No se pudieron leer los metadatos de la imagen: %s", "Bild-Metadaten konnten nicht gelesen werden: %s", "Impossible de lire les métadonnées de l'image : %s", "Tidak dapat membaca metadata gambar: %s",
			"ไม่สามารถอ่านเมตาดาตาของรูปภาพได้: %s", "Impossibile leggere i metadati dell'immagine: %s", "Nie można odczytać metadanych obrazu: %s", "تعذر قراءة البيانات الوصفية للصورة: %s",
			"Не вдалося прочитати метадані зображення: %s", "לא ניתן לקרוא את מטא-נתוני התמונה: %s", "Tidak dapat membaca metadata imej: %s",
		},
	},
	{
		prefix: "保存工作区配置失败: ",
		tpl: l10n19{
			"儲存工作區設定失敗: %s", "Failed to save workspace configuration: %s", "ワークスペース設定の保存に失敗しました: %s", "Çalışma alanı yapılandırması kaydedilemedi: %s",
			"Lưu cấu hình không gian làm việc thất bại: %s", "작업 영역 설정 저장 실패: %s", "Falha ao salvar configuração do espaço de trabalho: %s", "Не удалось сохранить конфигурацию рабочей области: %s",
			"Error al guardar la configuración del espacio de trabajo: %s", "Arbeitsbereichskonfiguration konnte nicht gespeichert werden: %s", "Échec de l'enregistrement de la configuration : %s", "Gagal menyimpan konfigurasi ruang kerja: %s",
			"บันทึกการตั้งค่าพื้นที่ทำงานไม่สำเร็จ: %s", "Impossibile salvare la configurazione dell'area di lavoro: %s", "Nie udało się zapisać konfiguracji obszaru roboczego: %s", "فشل حفظ إعدادات مساحة العمل: %s",
			"Не вдалося зберегти конфігурацію робочої області: %s", "שמירת הגדרות סביבת העבודה נכשלה: %s", "Gagal menyimpan konfigurasi ruang kerja: %s",
		},
	},
	{
		prefix: "本地路径不存在: ",
		tpl: l10n19{
			"本機路徑不存在: %s", "Local path does not exist: %s", "ローカルパスが存在しません: %s", "Yerel yol bulunamadı: %s",
			"Đường dẫn cục bộ không tồn tại: %s", "로컬 경로가 존재하지 않습니다: %s", "Caminho local não existe: %s", "Локальный путь не существует: %s",
			"La ruta local no existe: %s", "Lokaler Pfad existiert nicht: %s", "Le chemin local n'existe pas : %s", "Jalur lokal tidak ada: %s",
			"ไม่พบเส้นทางในเครื่อง: %s", "Il percorso locale non esiste: %s", "Lokalna ścieżka nie istnieje: %s", "المسار المحلي غير موجود: %s",
			"Локальний шлях не існує: %s", "הנתיב המקומי אינו קיים: %s", "Laluan tempatan tidak wujud: %s",
		},
	},
	{
		prefix: "无法访问该路径: ",
		tpl: l10n19{
			"無法存取該路徑: %s", "Cannot access path: %s", "このパスにアクセスできません: %s", "Bu yola erişilemiyor: %s",
			"Không thể truy cập đường dẫn: %s", "경로에 접근할 수 없습니다: %s", "Não é possível acessar o caminho: %s", "Нет доступа к пути: %s",
			"No se puede acceder a la ruta: %s", "Zugriff auf Pfad fehlgeschlagen: %s", "Impossible d'accéder au chemin : %s", "Tidak dapat mengakses jalur: %s",
			"ไม่สามารถเข้าถึงเส้นทางได้: %s", "Impossibile accedere al percorso: %s", "Brak dostępu do ścieżki: %s", "تعذر الوصول إلى المسار: %s",
			"Немає доступу до шляху: %s", "לא ניתן לגשת לנתיב: %s", "Tidak dapat mengakses laluan: %s",
		},
	},
	{
		prefix: "该路径不是文件夹: ",
		tpl: l10n19{
			"該路徑不是資料夾: %s", "Path is not a folder: %s", "このパスはフォルダではありません: %s", "Bu yol bir klasör değil: %s",
			"Đường dẫn không phải là thư mục: %s", "해당 경로는 폴더가 아닙니다: %s", "O caminho não é uma pasta: %s", "Этот путь не является папкой: %s",
			"La ruta no es una carpeta: %s", "Pfad ist kein Ordner: %s", "Ce chemin n'est pas un dossier : %s", "Jalur ini bukan folder: %s",
			"เส้นทางนี้ไม่ใช่โฟลเดอร์: %s", "Il percorso non è una cartella: %s", "Ta ścieżka nie jest folderem: %s", "هذا المسار ليس مجلداً: %s",
			"Цей шлях не є папкою: %s", "הנתיב אינו תיקייה: %s", "Laluan ini bukan folder: %s",
		},
	},
	{
		prefix: "拒绝删除越界目录: ",
		tpl: l10n19{
			"拒絕刪除越界目錄: %s", "Refusing to delete out-of-bounds directory: %s", "範囲外のディレクトリ削除を拒否しました: %s", "Sınır dışı dizin silme reddedildi: %s",
			"Từ chối xóa thư mục ngoài phạm vi cho phép: %s", "허용 범위를 벗어난 디렉터리 삭제가 거부되었습니다: %s", "Recusado excluir diretório fora dos limites: %s", "Отказ в удалении директории вне разрешённой области: %s",
			"Se rechazó eliminar un directorio fuera de los límites: %s", "Löschen eines Verzeichnisses außerhalb des erlaubten Bereichs abgelehnt: %s", "Suppression refusée pour un répertoire hors limites : %s", "Menolak menghapus direktori di luar batas: %s",
			"ปฏิเสธการลบโฟลเดอร์นอกขอบเขต: %s", "Rifiutata eliminazione directory fuori dai limiti: %s", "Odmowa usunięcia katalogu spoza dozwolonego zakresu: %s", "تم رفض حذف مجلد خارج النطاق المسموح: %s",
			"Відмова у видаленні каталогу за межами дозволеного: %s", "נדחתה מחיקת תיקייה מחוץ לתחום המורשה: %s", "Menolak pemadaman direktori di luar had: %s",
		},
	},
	{
		prefix: "无法读取目录: ",
		tpl: l10n19{
			"無法讀取目錄: %s", "Failed to read directory: %s", "ディレクトリを読み込めません: %s", "Dizin okunamadı: %s",
			"Không thể đọc thư mục: %s", "디렉터리를 읽을 수 없습니다: %s", "Não foi possível ler o diretório: %s", "Не удалось прочитать директорию: %s",
			"No se pudo leer el directorio: %s", "Verzeichnis konnte nicht gelesen werden: %s", "Impossible de lire le répertoire : %s", "Tidak dapat membaca direktori: %s",
			"ไม่สามารถอ่านโฟลเดอร์ได้: %s", "Impossibile leggere la directory: %s", "Nie można odczytać katalogu: %s", "تعذر قراءة المجلد: %s",
			"Не вдалося прочитати каталог: %s", "לא ניתן לקרוא את התיקייה: %s", "Tidak dapat membaca direktori: %s",
		},
	},
	{
		prefix: "无法检查目录状态: ",
		tpl: l10n19{
			"無法檢查目錄狀態: %s", "Failed to inspect directory status: %s", "ディレクトリの状態を確認できません: %s", "Dizin durumu kontrol edilemedi: %s",
			"Không thể kiểm tra trạng thái thư mục: %s", "디렉터리 상태를 확인할 수 없습니다: %s", "Não foi possível verificar o status do diretório: %s", "Не удалось проверить состояние директории: %s",
			"No se pudo comprobar el estado del directorio: %s", "Verzeichnisstatus konnte nicht geprüft werden: %s", "Impossible de vérifier l'état du répertoire : %s", "Gagal memeriksa status direktori: %s",
			"ไม่สามารถตรวจสอบสถานะโฟลเดอร์ได้: %s", "Impossibile verificare lo stato della directory: %s", "Nie można sprawdzić stanu katalogu: %s", "تعذر فحص حالة المجلد: %s",
			"Не вдалося перевірити стан каталогу: %s", "בדיקת מצב התיקייה נכשלה: %s", "Gagal menyemak status direktori: %s",
		},
	},
	{
		prefix: "创建目录失败: ",
		tpl: l10n19{
			"建立目錄失敗: %s", "Failed to create directory: %s", "ディレクトリの作成に失敗しました: %s", "Dizin oluşturulamadı: %s",
			"Tạo thư mục thất bại: %s", "디렉터리 생성 실패: %s", "Falha ao criar diretório: %s", "Не удалось создать директорию: %s",
			"Error al crear el directorio: %s", "Verzeichnis konnte nicht erstellt werden: %s", "Échec de la création du répertoire : %s", "Gagal membuat direktori: %s",
			"สร้างโฟลเดอร์ไม่สำเร็จ: %s", "Impossibile creare la directory: %s", "Nie udało się utworzyć katalogu: %s", "فشل إنشاء المجلد: %s",
			"Не вдалося створити каталог: %s", "יצירת התיקייה נכשלה: %s", "Gagal mencipta direktori: %s",
		},
	},
	{
		prefix: "目标位置已存在同名文件: ",
		tpl: l10n19{
			"目標位置已存在同名檔案: %s", "A file already exists at destination: %s", "指定先に同名のファイルが存在します: %s", "Hedefte aynı adlı dosya zaten var: %s",
			"Đã tồn tại tệp cùng tên tại đích: %s", "대상 위치에 같은 이름의 파일이 이미 있습니다: %s", "Já existe um arquivo no destino: %s", "В целевой папке уже существует файл: %s",
			"Ya existe un archivo en el destino: %s", "Am Ziel existiert bereits eine Datei: %s", "Un fichier existe déjà à la destination : %s", "File dengan nama sama sudah ada di tujuan: %s",
			"มีไฟล์ชื่อเดียวกันอยู่ที่ปลายทางแล้ว: %s", "Esiste già un file nella destinazione: %s", "W miejscu docelowym istnieje już plik: %s", "يوجد ملف بالفعل في الوجهة: %s",
			"У цільовому розташуванні вже існує файл: %s", "כבר קיים קובץ ביעד: %s", "Fail sudah wujud di destinasi: %s",
		},
	},
	{
		prefix: "无法创建临时克隆目录: ",
		tpl: l10n19{
			"無法建立暫存複製目錄: %s", "Failed to create temporary clone directory: %s", "一時クローンディレクトリを作成できません: %s", "Geçici klonlama dizini oluşturulamadı: %s",
			"Không thể tạo thư mục nhân bản tạm thời: %s", "임시 복제 디렉터리 생성 실패: %s", "Falha ao criar diretório temporário de clonagem: %s", "Не удалось создать временную папку клонирования: %s",
			"No se pudo crear el directorio temporal de clonación: %s", "Temporäres Klonverzeichnis konnte nicht erstellt werden: %s", "Impossible de créer le dossier temporaire de clonage : %s", "Gagal membuat direktori kloning sementara: %s",
			"สร้างโฟลเดอร์โคลนชั่วคราวไม่สำเร็จ: %s", "Impossibile creare la directory temporanea di clonazione: %s", "Nie można utworzyć tymczasowego katalogu klonowania: %s", "تعذر إنشاء مجلد الاستنساخ المؤقت: %s",
			"Не вдалося створити тимчасовий каталог клонування: %s", "לא ניתן ליצור תיקיית שכפול זמנית: %s", "Gagal mencipta direktori pengklonan sementara: %s",
		},
	},
	{
		prefix: "目标目录非空，无法覆盖: ",
		tpl: l10n19{
			"目標目錄非空，無法覆蓋: %s", "Destination directory is not empty and cannot be overwritten: %s", "保存先ディレクトリが空でないため上書きできません: %s", "Hedef dizin boş değil, üzerine yazılamaz: %s",
			"Thư mục đích không trống, không thể ghi đè: %s", "대상 디렉터리가 비어 있지 않아 덮어쓸 수 없습니다: %s", "Diretório de destino não está vazio e não pode ser sobrescrito: %s", "Целевая папка не пуста, перезапись невозможна: %s",
			"El directorio de destino no está vacío y no se puede sobrescribir: %s", "Zielverzeichnis ist nicht leer und kann nicht überschrieben werden: %s", "Le dossier cible n'est pas vide et ne peut être écrasé : %s", "Direktori tujuan tidak kosong dan tidak dapat ditimpa: %s",
			"โฟลเดอร์ปลายทางไม่ว่าง ไม่สามารถเขียนทับได้: %s", "La directory di destinazione non è vuota e non può essere sovrascritta: %s", "Katalog docelowy nie jest pusty i nie można go nadpisać: %s", "المجلد المستهدف ليس فارغاً ولا يمكن الكتابة فوقه: %s",
			"Цільовий каталог не порожній, перезапис неможливий: %s", "תיקיית היעד אינה ריקה ולא ניתן לדרוס אותה: %s", "Direktori sasaran tidak kosong dan tidak boleh ditulis ganti: %s",
		},
	},
	{
		prefix: "移动克隆目录至目标位置失败: ",
		tpl: l10n19{
			"移動複製目錄至目標位置失敗: %s", "Failed to move cloned directory to destination: %s", "クローン先ディレクトリの移動に失敗しました: %s", "Klonlanan dizin hedefe taşınamadı: %s",
			"Di chuyển thư mục đã nhân bản tới đích thất bại: %s", "복제된 디렉터리를 대상 위치로 이동하지 못했습니다: %s", "Falha ao mover diretório clonado para o destino: %s", "Не удалось переместить клонированную папку в целевое место: %s",
			"Error al mover el directorio clonado al destino: %s", "Verschieben des geklonten Verzeichnisses fehlgeschlagen: %s", "Échec du déplacement du dossier cloné : %s", "Gagal memindahkan direktori hasil kloning ke tujuan: %s",
			"ย้ายโฟลเดอร์ที่โคลนไปยังปลายทางไม่สำเร็จ: %s", "Impossibile spostare la directory clonata nella destinazione: %s", "Nie udało się przenieść sklonowanego katalogu do celu: %s", "فشل نقل المجلد المستنسخ إلى الوجهة: %s",
			"Не вдалося перемістити клонований каталог до цільового місця: %s", "העברת התיקייה המשוכפלת ליעד נכשלה: %s", "Gagal memindahkan direktori yang diklon ke destinasi: %s",
		},
	},
	{
		prefix: "克隆完成但未找到有效目录: ", localizeArg: true,
		tpl: l10n19{
			"複製完成但找不到有效目錄: %s", "Clone finished but no valid directory was found: %s", "クローンは完了しましたが有効なディレクトリが見つかりません: %s", "Klonlama bitti ancak geçerli dizin bulunamadı: %s",
			"Nhân bản hoàn tất nhưng không tìm thấy thư mục hợp lệ: %s", "복제가 완료되었지만 유효한 디렉터리를 찾지 못했습니다: %s", "Clonagem concluída, mas nenhum diretório válido foi encontrado: %s", "Клонирование завершено, но действительная папка не найдена: %s",
			"Clonación finalizada pero no se encontró un directorio válido: %s", "Klonen abgeschlossen, aber kein gültiges Verzeichnis gefunden: %s", "Clonage terminé mais aucun dossier valide trouvé : %s", "Kloning selesai tetapi direktori yang valid tidak ditemukan: %s",
			"โคลนเสร็จสิ้นแต่ไม่พบโฟลเดอร์ที่ใช้งานได้: %s", "Clonazione completata ma nessuna directory valida trovata: %s", "Klonowanie zakończone, ale nie znaleziono prawidłowego katalogu: %s", "اكتمل الاستنساخ ولكن لم يتم العثور على مجلد صالح: %s",
			"Клонування завершено, але дійсний каталог не знайдено: %s", "השכפול הסתיים אך לא נמצאה תיקייה תקינה: %s", "Pengklonan selesai tetapi tiada direktori sah ditemui: %s",
		},
	},
	{
		prefix: "克隆失败: ", localizeArg: true,
		tpl: l10n19{
			"複製失敗: %s", "Clone failed: %s", "クローン失敗: %s", "Klonlama başarısız: %s",
			"Nhân bản thất bại: %s", "복제 실패: %s", "Falha na clonagem: %s", "Ошибка клонирования: %s",
			"Error al clonar: %s", "Klonen fehlgeschlagen: %s", "Échec du clonage : %s", "Kloning gagal: %s",
			"โคลนไม่สำเร็จ: %s", "Clonazione non riuscita: %s", "Klonowanie nie powiodło się: %s", "فشل الاستنساخ: %s",
			"Помилка клонування: %s", "השכפול נכשל: %s", "Pengklonan gagal: %s",
		},
	},
}

var apiRegexL10n = []apiRegexRule{
	{
		re: regexp.MustCompile(`^当前通过中继连接，单文件上限 (\d+)MB（局域网直连最高支持 (\d+)MB）$`),
		tpl: l10n19{
			"目前透過中繼連線，單一檔案上限 %sMB（區域網路直連最高支援 %sMB）", "Connected via relay: max %sMB per file (up to %sMB on direct LAN)", "リレー経由接続のため 1 ファイル上限 %sMB（LAN 直結時は最大 %sMB）", "Röle üzerinden bağlı: dosya başına en fazla %sMB (doğrudan LAN'da %sMB)",
			"Đang kết nối qua relay: tối đa %sMB mỗi tệp (LAN trực tiếp tối đa %sMB)", "릴레이 연결 중: 파일당 최대 %sMB (로컬 LAN 직결 시 최대 %sMB)", "Conectado via relay: máx. %sMB por arquivo (até %sMB em LAN direta)", "Подключение через ретранслятор: лимит %s МБ на файл (в локальной сети до %s МБ)",
			"Conectado vía relay: máx. %sMB por archivo (hasta %sMB en LAN directa)", "Über Relay verbunden: max. %s MB pro Datei (bis zu %s MB im lokalen LAN)", "Connecté via relais : max %s Mo par fichier (jusqu'à %s Mo en LAN direct)", "Terhubung melalui relay: maks. %sMB per file (hingga %sMB via LAN langsung)",
			"เชื่อมต่อผ่านรีเลย์: สูงสุด %sMB ต่อไฟล์ (LAN โดยตรงสูงสุด %sMB)", "Connesso tramite relay: max %sMB per file (fino a %sMB su LAN diretta)", "Połączono przez przekaźnik: maks. %s MB na plik (do %s MB w sieci LAN)", "متصل عبر المرحّل: الحد الأقصى %s ميجابايت للملف (حتى %s ميجابايت عبر LAN المباشر)",
			"Підключення через ретранслятор: ліміт %s МБ на файл (у локальній мережі до %s МБ)", "מחובר דרך ממסר: עד %sMB לקובץ (עד %sMB בחיבור LAN ישיר)", "Disambungkan melalui geganti: maks. %sMB setiap fail (sehingga %sMB melalui LAN terus)",
		},
	},
	{
		re: regexp.MustCompile(`^文件超过 (\d+)MB 上限$`),
		tpl: l10n19{
			"檔案超過 %sMB 上限", "File exceeds %sMB limit", "ファイルが %sMB の上限を超えています", "Dosya %sMB sınırını aşıyor",
			"Tệp vượt quá giới hạn %sMB", "파일이 %sMB 제한을 초과했습니다", "Arquivo excede o limite de %sMB", "Файл превышает лимит %s МБ",
			"El archivo supera el límite de %sMB", "Datei überschreitet das Limit von %s MB", "Le fichier dépasse la limite de %s Mo", "File melebihi batas %sMB",
			"ไฟล์เกินขีดจำกัด %sMB", "Il file supera il limite di %sMB", "Plik przekracza limit %s MB", "الملف يتجاوز الحد الأقصى %s ميجابايت",
			"Файл перевищує ліміт %s МБ", "הקובץ חורג ממגבלת %sMB", "Fail melebihi had %sMB",
		},
	},
	{
		re: regexp.MustCompile(`^一条消息最多附带 (\d+) 个文件$`),
		tpl: l10n19{
			"一則訊息最多附加 %s 個檔案", "At most %s files can be attached per message", "1 件のメッセージに添付できるファイルは最大 %s 件です", "Mesaj başına en fazla %s dosya eklenebilir",
			"Mỗi tin nhắn chỉ đính kèm tối đa %s tệp", "메시지당 최대 %s개 파일까지 첨부할 수 있습니다", "Máximo de %s arquivos por mensagem", "К одному сообщению можно прикрепить не более %s файлов",
			"Como máximo %s archivos por mensaje", "Maximal %s Dateien pro Nachricht erlaubt", "Maximum %s fichiers par message", "Maksimal %s file per pesan",
			"แนบไฟล์ได้สูงสุด %s ไฟล์ต่อข้อความ", "Massimo %s file allegabili per messaggio", "Maksymalnie %s plików na wiadomość", "يمكن إرفاق %s ملفات كحد أقصى لكل رسالة",
			"До одного повідомлення можна прикріпити не більше %s файлів", "ניתן לצרף עד %s קבצים לכל הודעה", "Maksimum %s fail boleh dilampirkan bagi setiap mesej",
		},
	},
	{
		re: regexp.MustCompile(`^附件总大小超过 (\d+)MB$`),
		tpl: l10n19{
			"附件總大小超過 %sMB", "Total attachment size exceeds %sMB", "添付ファイルの合計サイズが %sMB を超えています", "Toplam ek boyutu %sMB sınırını aşıyor",
			"Tổng dung lượng tệp đính kèm vượt quá %sMB", "첨부 파일 총 크기가 %sMB를 초과했습니다", "Tamanho total dos anexos excede %sMB", "Общий размер вложений превышает %s МБ",
			"El tamaño total de los adjuntos supera los %sMB", "Gesamtgröße der Anhänge überschreitet %s MB", "La taille totale des pièces jointes dépasse %s Mo", "Total ukuran lampiran melebihi %sMB",
			"ขนาดไฟล์แนบรวมเกิน %sMB", "La dimensione totale degli allegati supera %sMB", "Łączny rozmiar załączników przekracza %s MB", "الحجم الإجمالي للمرفقات يتجاوز %s ميجابايت",
			"Загальний розмір вкладень перевищує %s МБ", "גודל הקבצים המצורפים הכולל חורג מ-%sMB", "Jumlah saiz lampiran melebihi %sMB",
		},
	},
	{
		re: regexp.MustCompile(`^git ([^\s]+) 超时（(.+)）$`),
		tpl: l10n19{
			"git %s 逾時（%s）", "git %s timed out (%s)", "git %s がタイムアウトしました（%s）", "git %s zaman aşımına uğradı (%s)",
			"git %s quá thời gian (%s)", "git %s 시간 초과 (%s)", "git %s excedeu o tempo limite (%s)", "Превышено время ожидания git %s (%s)",
			"git %s agotó el tiempo (%s)", "git %s Zeitüberschreitung (%s)", "git %s a expiré (%s)", "git %s kehabisan waktu (%s)",
			"git %s หมดเวลา (%s)", "git %s scaduto (%s)", "Przekroczono limit czasu git %s (%s)", "انتهت مهلة git %s (%s)",
			"Перевищено час очікування git %s (%s)", "פג הזמן הקצוב ל-git %s (%s)", "git %s tamat masa (%s)",
		},
	},
	{
		re: regexp.MustCompile(`^git ([^\s]+) 失败: (.+)$`),
		tpl: l10n19{
			"git %s 失敗: %s", "git %s failed: %s", "git %s 失敗: %s", "git %s başarısız: %s",
			"git %s thất bại: %s", "git %s 실패: %s", "git %s falhou: %s", "Ошибка git %s: %s",
			"Error en git %s: %s", "git %s fehlgeschlagen: %s", "Échec de git %s : %s", "git %s gagal: %s",
			"git %s ล้มเหลว: %s", "git %s non riuscito: %s", "Błąd git %s: %s", "فشل git %s: %s",
			"Помилка git %s: %s", "git %s נכשל: %s", "git %s gagal: %s",
		},
	},
	{
		re: regexp.MustCompile(`^browserUrlAllowlist 已达上限 \((\d+)\)$`),
		tpl: l10n19{
			"browserUrlAllowlist 已達上限 (%s)", "browserUrlAllowlist has reached its limit (%s)", "browserUrlAllowlist が上限 (%s) に達しました", "browserUrlAllowlist sınırına ulaştı (%s)",
			"browserUrlAllowlist đã đạt giới hạn (%s)", "browserUrlAllowlist가 최대 한도(%s)에 도달했습니다", "browserUrlAllowlist atingiu o limite (%s)", "Достигнут лимит browserUrlAllowlist (%s)",
			"browserUrlAllowlist alcanzó el límite (%s)", "browserUrlAllowlist hat das Limit (%s) erreicht", "browserUrlAllowlist a atteint sa limite (%s)", "browserUrlAllowlist telah mencapai batas (%s)",
			"browserUrlAllowlist ถึงขีดจำกัดแล้ว (%s)", "browserUrlAllowlist ha raggiunto il limite (%s)", "browserUrlAllowlist osiągnęło limit (%s)", "وصل browserUrlAllowlist إلى الحد الأقصى (%s)",
			"Досягнуто ліміту browserUrlAllowlist (%s)", "רשימת ההיתרים browserUrlAllowlist הגיעה למגבלה (%s)", "browserUrlAllowlist telah mencapai had (%s)",
		},
	},
	{
		re: regexp.MustCompile(`^已成功安装插件 (.+)，请继续执行。$`),
		tpl: l10n19{
			"已成功安裝外掛 %s，請繼續執行。", "Successfully installed plugin %s. Please continue.", "プラグイン %s をインストールしました。処理を続けてください。", "%s eklentisi başarıyla kuruldu. Lütfen devam edin.",
			"Đã cài đặt thành công plugin %s. Vui lòng tiếp tục.", "플러그인 %s 설치가 완료되었습니다. 계속 진행해 주세요.", "Plugin %s instalado com sucesso. Por favor, continue.", "Плагин %s успешно установлен. Пожалуйста, продолжите.",
			"Complemento %s instalado correctamente. Por favor, continúa.", "Plugin %s erfolgreich installiert. Bitte fortfahren.", "Plugin %s installé avec succès. Veuillez continuer.", "Plugin %s berhasil dipasang. Silakan lanjutkan.",
			"ติดตั้งปลั๊กอิน %s สำเร็จแล้ว กรุณาดำเนินการต่อ", "Plugin %s installato correttamente. Continua pure.", "Zainstalowano wtyczkę %s. Proszę kontynuować.", "تم تثبيت الإضافة %s بنجاح. يرجى المتابعة.",
			"Плагін %s успішно встановлено. Будь ласка, продовжуйте.", "התוסף %s הותקן בהצלחה. אנא המשך.", "Pemalam %s berjaya dipasang. Sila teruskan.",
		},
	},
	{
		re: regexp.MustCompile(`^无法创建父目录 (.+): (.+)$`),
		tpl: l10n19{
			"無法建立父目錄 %s: %s", "Failed to create parent directory %s: %s", "親ディレクトリ %s を作成できません: %s", "Üst dizin %s oluşturulamadı: %s",
			"Không thể tạo thư mục cha %s: %s", "상위 디렉터리 %s 생성 실패: %s", "Falha ao criar diretório pai %s: %s", "Не удалось создать родительскую папку %s: %s",
			"No se pudo crear el directorio padre %s: %s", "Übergeordnetes Verzeichnis %s konnte nicht erstellt werden: %s", "Impossible de créer le dossier parent %s : %s", "Gagal membuat direktori induk %s: %s",
			"สร้างโฟลเดอร์แม่ %s ไม่สำเร็จ: %s", "Impossibile creare la directory padre %s: %s", "Nie można utworzyć katalogu nadrzędnego %s: %s", "تعذر إنشاء المجلد الأب %s: %s",
			"Не вдалося створити батьківський каталог %s: %s", "לא ניתן ליצור תיקיית אב %s: %s", "Gagal mencipta direktori induk %s: %s",
		},
	},
	{
		re: regexp.MustCompile(`^仓库已克隆至 (.+)，但加入项目列表失败: (.+)$`), localizeLast: true,
		tpl: l10n19{
			"儲存庫已複製至 %s，但加入專案清單失敗: %s", "Cloned to %s, but failed to add to projects: %s", "%s にクローンしましたがプロジェクト一覧への追加に失敗しました: %s", "%s konumuna klonlandı ancak projelere eklenemedi: %s",
			"Đã nhân bản tới %s nhưng thêm vào danh sách dự án thất bại: %s", "%s에 복제되었으나 프로젝트 목록 추가에 실패했습니다: %s", "Clonado em %s, mas falhou ao adicionar aos projetos: %s", "Клонировано в %s, но не удалось добавить в список проектов: %s",
			"Clonado en %s, pero error al añadir a los proyectos: %s", "Nach %s geklont, aber Hinzufügen zur Projektliste fehlgeschlagen: %s", "Cloné dans %s, mais échec de l'ajout aux projets : %s", "Dikloning ke %s, tetapi gagal ditambahkan ke daftar proyek: %s",
			"โคลนไปยัง %s แล้ว แต่เพิ่มเข้าสู่รายการโปรเจกต์ไม่สำเร็จ: %s", "Clonato in %s, ma aggiunta ai progetti non riuscita: %s", "Sklonowano do %s, ale nie udało się dodać do projektów: %s", "تم الاستنساخ إلى %s ولكن فشلت الإضافة إلى قائمة المشاريع: %s",
			"Клоновано в %s, але не вдалося додати до списку проєктів: %s", "שוכפל אל %s אך ההוספה לרשימת הפרויקטים נכשלה: %s", "Diklon ke %s, tetapi gagal ditambah ke senarai projek: %s",
		},
	},
	{
		re: regexp.MustCompile(`^正在统计仓库对象 \((\d+)%\)…$`),
		tpl: l10n19{
			"正在統計儲存庫物件 (%s%%)…", "Counting objects (%s%%)…", "オブジェクトを計測中 (%s%%)…", "Nesneler sayılıyor (%s%%)…",
			"Đang đếm đối tượng (%s%%)…", "객체 계산 중 (%s%%)…", "Contando objetos (%s%%)…", "Подсчёт объектов (%s%%)…",
			"Contando objetos (%s%%)…", "Objekte werden gezählt (%s%%)…", "Comptage des objets (%s%%)…", "Menghitung objek (%s%%)…",
			"กำลังนับออบเจกต์ (%s%%)…", "Conteggio oggetti (%s%%)…", "Zliczanie obiektów (%s%%)…", "جارٍ عدّ الكائنات (%s%%)…",
			"Підрахунок об'єктів (%s%%)…", "סופר אובייקטים (%s%%)…", "Mengira objek (%s%%)…",
		},
	},
	{
		re: regexp.MustCompile(`^正在压缩传输对象 \((\d+)%\)…$`),
		tpl: l10n19{
			"正在壓縮傳輸物件 (%s%%)…", "Compressing objects (%s%%)…", "オブジェクトを圧縮中 (%s%%)…", "Nesneler sıkıştırılıyor (%s%%)…",
			"Đang nén đối tượng (%s%%)…", "객체 압축 중 (%s%%)…", "Compactando objetos (%s%%)…", "Сжатие объектов (%s%%)…",
			"Comprimiendo objetos (%s%%)…", "Objekte werden komprimiert (%s%%)…", "Compression des objets (%s%%)…", "Mengompresi objek (%s%%)…",
			"กำลังบีบอัดออบเจกต์ (%s%%)…", "Compressione oggetti (%s%%)…", "Kompresowanie obiektów (%s%%)…", "جارٍ ضغط الكائنات (%s%%)…",
			"Стиснення об'єктів (%s%%)…", "דוחס אובייקטים (%s%%)…", "Memampatkan objek (%s%%)…",
		},
	},
	{
		re: regexp.MustCompile(`^正在拉取仓库数据 \((\d+)%\)…$`),
		tpl: l10n19{
			"正在拉取儲存庫資料 (%s%%)…", "Receiving objects (%s%%)…", "オブジェクトを受信中 (%s%%)…", "Veriler alınıyor (%s%%)…",
			"Đang tải dữ liệu kho (%s%%)…", "저장소 데이터 수신 중 (%s%%)…", "Recebendo objetos (%s%%)…", "Загрузка данных репозитория (%s%%)…",
			"Recibiendo objetos (%s%%)…", "Repository-Daten werden empfangen (%s%%)…", "Réception des objets (%s%%)…", "Menerima data repositori (%s%%)…",
			"กำลังรับข้อมูลที่เก็บ (%s%%)…", "Ricezione oggetti (%s%%)…", "Pobieranie danych repozytorium (%s%%)…", "جارٍ استلام بيانات المستودع (%s%%)…",
			"Отримання даних репозиторію (%s%%)…", "מקבל נתוני מאגר (%s%%)…", "Menerima data repositori (%s%%)…",
		},
	},
	{
		re: regexp.MustCompile(`^正在解析提交差异 \((\d+)%\)…$`),
		tpl: l10n19{
			"正在解析提交差異 (%s%%)…", "Resolving deltas (%s%%)…", "差分を解決中 (%s%%)…", "Farklar çözümleniyor (%s%%)…",
			"Đang giải nén thay đổi (%s%%)…", "변경 사항 해석 중 (%s%%)…", "Resolvendo deltas (%s%%)…", "Обработка дельт (%s%%)…",
			"Resolviendo deltas (%s%%)…", "Deltas werden aufgelöst (%s%%)…", "Résolution des deltas (%s%%)…", "Mengurai delta (%s%%)…",
			"กำลังประมวลผลความแตกต่าง (%s%%)…", "Risoluzione delta (%s%%)…", "Przetwarzanie różnic (%s%%)…", "جارٍ معالجة الفروقات (%s%%)…",
			"Обробка дельт (%s%%)…", "מפענח הפרשים (%s%%)…", "Meleraikan delta (%s%%)…",
		},
	},
	{
		re: regexp.MustCompile(`^正在检出工作区文件 \((\d+)%\)…$`),
		tpl: l10n19{
			"正在檢出工作區檔案 (%s%%)…", "Checking out files (%s%%)…", "ファイルをチェックアウト中 (%s%%)…", "Dosyalar çıkarılıyor (%s%%)…",
			"Đang trích xuất tệp (%s%%)…", "파일 체크아웃 중 (%s%%)…", "Extraindo arquivos (%s%%)…", "Распаковка файлов (%s%%)…",
			"Extrayendo archivos (%s%%)…", "Dateien werden ausgecheckt (%s%%)…", "Extraction des fichiers (%s%%)…", "Mengeluarkan file (%s%%)…",
			"กำลังแตกไฟล์พื้นที่ทำงาน (%s%%)…", "Checkout dei file (%s%%)…", "Wypakowywanie plików (%s%%)…", "جارٍ استخراج الملفات (%s%%)…",
			"Розпакування файлів (%s%%)…", "שולף קבצים (%s%%)…", "Mengeluarkan fail (%s%%)…",
		},
	},
	{
		re: regexp.MustCompile(`^@([^\s]+) 请汇报当前进展与卡点$`),
		tpl: l10n19{
			"@%s 請回報目前進度與卡點", "@%s Please report your current progress and any blockers", "@%s 現在の進捗とブロッカーを報告してください", "@%s Lütfen mevcut ilerlemeni ve engelleri bildir",
			"@%s Vui lòng báo cáo tiến độ hiện tại và các điểm nghẽn", "@%s 현재 진행 상황과 막힌 부분을 보고해 주세요", "@%s Por favor, informe seu progresso atual e eventuais bloqueios", "@%s Пожалуйста, сообщи о текущем прогрессе и блокерах",
			"@%s Por favor, informa tu progreso actual y posibles bloqueos", "@%s Bitte berichte über deinen aktuellen Fortschritt und eventuelle Blocker", "@%s Merci de faire le point sur ton avancement et tes blocages", "@%s Harap laporkan progres saat ini dan kendala yang ada",
			"@%s กรุณารายงานความคืบหน้าและอุปสรรคปัจจุบัน", "@%s Riporta lo stato di avanzamento attuale e gli eventuali blocchi", "@%s Zgłoś proszę obecny postęp i ewentualne blokady", "@%s يرجى الإبلاغ عن التقدم الحالي وأي معوقات",
			"@%s Будь ласка, повідом про поточний прогрес і блокери", "@%s אנא דווח על ההתקדמות הנוכחית וחסמים אם ישנם", "@%s Sila laporkan kemajuan semasa dan sebarang halangan",
		},
	},
}
