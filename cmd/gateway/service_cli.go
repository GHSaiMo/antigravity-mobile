package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/service"
)

func runServiceCmd(args []string, opts globalCLIOptions) {
	if len(args) > 0 {
		subPeek := strings.ToLower(strings.TrimSpace(args[0]))
		if subPeek == "help" || subPeek == "-h" || subPeek == "--help" {
			runServiceHelp()
			return
		}
	}
	if profile := config.ActiveProfile(); profile != "" {
		msg := fmt.Sprintf("OS background service management does not support --profile (%q) yet; run profile gateways directly or manage the default service without --profile", profile)
		if opts.JSON {
			_ = writeCLIJSONError(os.Stdout, inferCommandName(append([]string{"service"}, args...)), cliErrInvalidArgs, msg, nil, nil)
		} else {
			fmt.Fprintf(os.Stderr, "❌ %s\n", msg)
		}
		os.Exit(1)
	}
	if len(args) == 0 {
		runServiceStatus(nil)
		return
	}

	sub := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]
	switch sub {
	case "install", "enable":
		runServiceInstall(rest)
	case "uninstall", "remove", "disable":
		runServiceUninstall(rest, opts)
	case "start":
		runServiceAction(sub, rest)
	case "stop":
		runServiceAction(sub, rest)
	case "restart":
		runServiceAction(sub, rest)
	case "status", "info":
		runServiceStatus(rest)
	case "logs", "log":
		runServiceLogs(rest)
	case "help", "-h", "--help":
		runServiceHelp()
	default:
		fmt.Fprint(os.Stderr, i18n.Sprintf20(
			"❌ 未知 service 子命令: %s\n\n",
			"❌ 未知 service 子指令: %s\n\n",
			"❌ Unknown service subcommand: %s\n\n",
			"❌ 不明な service サブコマンド: %s\n\n",
			"❌ Bilinmeyen service alt komutu: %s\n\n",
			"❌ Lệnh con service không xác định: %s\n\n",
			"❌ 알 수 없는 service 하위 명령: %s\n\n",
			"❌ Subcomando service desconhecido: %s\n\n",
			"❌ Неизвестная подкоманда service: %s\n\n",
			"❌ Subcomando de service desconocido: %s\n\n",
			"❌ Unbekannter service-Unterbefehl: %s\n\n",
			"❌ Sous-commande service inconnue : %s\n\n",
			"❌ Subperintah service tidak dikenal: %s\n\n",
			"❌ คำสั่งย่อย service ไม่รู้จัก: %s\n\n",
			"❌ Sottocomando service sconosciuto: %s\n\n",
			"❌ Nieznane podpolecenie service: %s\n\n",
			"❌ أمر فرعي غير معروف للخدمة: %s\n\n",
			"❌ Невідома підкоманда service: %s\n\n",
			"❌ פקודת משנה לא מוכרת עבור service: %s\n\n",
			"❌ Subperintah service tidak dikenali: %s\n\n",
			args[0],
		))
		runServiceHelp()
		os.Exit(1)
	}
}

func newServiceManagerOrExit() service.Manager {
	mgr, err := service.NewManager()
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf20(
			"❌ 当前系统不支持原生后台服务管理: %v\n",
			"❌ 目前系統不支援原生背景服務管理: %v\n",
			"❌ Native background service management is unavailable on this OS: %v\n",
			"❌ この OS ではネイティブバックグラウンドサービス管理を利用できません: %v\n",
			"❌ Bu işletim sisteminde yerel arka plan servis yönetimi kullanılamıyor: %v\n",
			"❌ Hệ điều hành này không hỗ trợ quản lý dịch vụ nền gốc: %v\n",
			"❌ 이 OS에서는 기본 백그라운드 서비스 관리를 지원하지 않습니다: %v\n",
			"❌ O gerenciamento nativo de serviço em segundo plano não está disponível neste SO: %v\n",
			"❌ Нативное управление фоновым демоном недоступно на этой ОС: %v\n",
			"❌ La gestión nativa de daemon en segundo plano no está disponible en este SO: %v\n",
			"❌ Native Hintergrund-Daemon-Verwaltung ist auf diesem OS nicht verfügbar: %v\n",
			"❌ La gestion native des services d'arrière-plan n'est pas disponible sur cet OS : %v\n",
			"❌ Manajemen layanan latar belakang asli tidak tersedia di OS ini: %v\n",
			"❌ ระบบปฏิบัติการนี้ไม่รองรับการจัดการบริการพื้นหลังแบบเนทีฟ: %v\n",
			"❌ La gestione nativa del servizio in background non è disponibile su questo sistema operativo: %v\n",
			"❌ Natywne zarządzanie usługą w tle nie jest dostępne w tym systemie operacyjnym: %v\n",
			"❌ إدارة الخدمة الخلفية الأصلية غير متوفرة على نظام التشغيل هذا: %v\n",
			"❌ Системне керування фоновою службою недоступне в цій ОС: %v\n",
			"❌ ניהול שירות רקע מובנה אינו זמין במערכת הפעלה זו: %v\n",
			"❌ Pengurusan perkhidmatan latar belakang natif tidak tersedia pada OS ini: %v\n",
			err,
		))
		os.Exit(1)
	}
	return mgr
}

func printServiceError(action string, err error) {
	if errors.Is(err, service.ErrNotInstalled) {
		fmt.Fprintln(os.Stderr, i18n.T20(
			"⚠️  尚未安装 Multigravity 后台自启服务。请先执行: mgy service install",
			"⚠️  尚未安裝 Multigravity 背景自動啟動服務。請先執行: mgy service install",
			"⚠️  Multigravity background service is not installed yet. Run: mgy service install",
			"⚠️  Multigravity バックグラウンドサービスは未登録です。先に実行してください: mgy service install",
			"⚠️  Multigravity arka plan servisi henüz kurulmadı. Önce çalıştırın: mgy service install",
			"⚠️  Dịch vụ nền Multigravity chưa được cài đặt. Chạy trước: mgy service install",
			"⚠️  Multigravity 백그라운드 서비스가 아직 설치되지 않았습니다. 먼저 실행하세요: mgy service install",
			"⚠️  O serviço em segundo plano do Multigravity ainda não está instalado. Execute: mgy service install",
			"⚠️  Фоновый демон Multigravity ещё не установлен. Сначала выполните: mgy service install",
			"⚠️  El daemon de Multigravity aún no está instalado. Ejecuta primero: mgy service install",
			"⚠️  Der Multigravity-Hintergrunddienst ist noch nicht installiert. Führe aus: mgy service install",
			"⚠️  Le service d'arrière-plan Multigravity n'est pas encore installé. Exécutez : mgy service install",
			"⚠️  Layanan latar belakang Multigravity belum terpasang. Jalankan: mgy service install",
			"⚠️  ยังไม่ได้ติดตั้งบริการพื้นหลัง Multigravity กรุณารัน: mgy service install",
			"⚠️  Il servizio in background di Multigravity non è ancora installato. Esegui: mgy service install",
			"⚠️  Usługa w tle Multigravity nie jest jeszcze zainstalowana. Uruchom: mgy service install",
			"⚠️  لم يتم تثبيت خدمة Multigravity الخلفية بعد. نفّذ: mgy service install",
			"⚠️  Фонову службу Multigravity ще не встановлено. Спочатку виконайте: mgy service install",
			"⚠️  שירות הרקע של Multigravity עדיין לא הותקן. הריצו: mgy service install",
			"⚠️  Perkhidmatan latar belakang Multigravity belum dipasang lagi. Jalankan: mgy service install",
		))
		os.Exit(1)
	}
	if errors.Is(err, service.ErrElevationRequired) {
		fmt.Fprintln(os.Stderr, i18n.T20(
			"❌ 权限不足：当前操作涉及已提权的 Windows 任务计划，需要「管理员权限」。",
			"❌ 權限不足：目前操作涉及已提權的 Windows 工作排程，需要「管理員權限」。",
			"❌ Administrator privileges required to modify or remove the elevated Windows scheduled task.",
			"❌ 権限不足：管理者権限で登録された Windows 自動起動タスクを操作するには管理者権限が必要です。",
			"❌ Yükseltilmiş Windows zamanlanmış görevini değiştirmek veya kaldırmak için Yönetici ayrıcalıkları gerekir.",
			"❌ Cần quyền Quản trị viên để sửa hoặc gỡ tác vụ định kỳ Windows đã nâng quyền.",
			"❌ 관리자 권한으로 등록된 Windows 예약 작업을 수정/삭제하려면 관리자 권한이 필요합니다.",
			"❌ Privilégios de Administrador são necessários para modificar ou remover a tarefa agendada elevada do Windows.",
			"❌ Требуются права администратора для изменения или удаления задачи Windows с повышенными правами.",
			"❌ Se requieren permisos de administrador para modificar o eliminar la tarea programada elevada de Windows.",
			"❌ Administratorrechte erforderlich, um die erhöhte geplante Windows-Aufgabe zu ändern oder zu entfernen.",
			"❌ Privilèges administrateur requis pour modifier ou supprimer la tâche planifiée Windows élevée.",
			"❌ Hak Administrator diperlukan untuk mengubah atau menghapus tugas terjadwal Windows yang ditingkatkan.",
			"❌ ต้องใช้สิทธิ์ผู้ดูแลระบบเพื่อแก้ไขหรือลบงานตามกำหนดเวลา Windows ที่มีสิทธิ์ยกระดับ",
			"❌ Privilegi di amministratore richiesti per modificare o rimuovere l'attività pianificata Windows elevata.",
			"❌ Wymagane są uprawnienia administratora, aby zmodyfikować lub usunąć podniesione zadanie harmonogramu Windows.",
			"❌ تلزم صلاحيات المسؤول لتعديل أو إزالة مهمة Windows المجدولة ذات الصلاحيات المرتفعة.",
			"❌ Потрібні права адміністратора, щоб змінити або видалити заплановане завдання Windows із підвищеними правами.",
			"❌ נדרשות הרשאות מנהל כדי לשנות או להסיר את המשימה המתוזמנת של Windows בעלת ההרשאות המוגברות.",
			"❌ Keistimewaan Pentadbir diperlukan untuk mengubah suai atau membuang tugas berjadual Windows berkeistimewaan tinggi.",
		))
		fmt.Fprintln(os.Stderr, i18n.T20(
			"💡 请右键「Windows 终端 / PowerShell」选择「以管理员身份运行」，或直接执行以下提权命令：",
			"💡 請右鍵「Windows 終端機 / PowerShell」選擇「以系統管理員身分執行」，或直接執行以下提權指令：",
			"💡 Open PowerShell as Administrator, or run this one-liner to elevate:",
			"💡 管理者として PowerShell を開くか、以下のコマンドで昇格実行してください：",
			"💡 PowerShell'i Yönetici olarak açın veya yükseltmek için şu tek satırlık komutu çalıştırın:",
			"💡 Mở PowerShell với quyền Quản trị viên, hoặc chạy lệnh sau để nâng quyền:",
			"💡 PowerShell을 관리자 권한으로 열거나 아래 명령을 실행하세요:",
			"💡 Abra o PowerShell como Administrador ou execute este comando para elevar:",
			"💡 Откройте PowerShell от имени администратора или выполните эту команду:",
			"💡 Abre PowerShell como administrador o ejecuta este comando para elevar permisos:",
			"💡 Öffne PowerShell als Administrator oder führe diesen Befehl aus:",
			"💡 Ouvrez PowerShell en tant qu'administrateur ou exécutez cette commande d'élévation :",
			"💡 Buka PowerShell sebagai Administrator, atau jalankan perintah satu baris ini:",
			"💡 เปิด PowerShell ในสิทธิ์ผู้ดูแลระบบ หรือรันคำสั่งยกระดับสิทธิ์ด้านล่างนี้:",
			"💡 Apri PowerShell come amministratore o esegui questo comando per elevare i privilegi:",
			"💡 Otwórz PowerShell jako administrator lub uruchom to polecenie z podniesionymi uprawnieniami:",
			"💡 افتح PowerShell كمسؤول، أو نفّذ هذا الأمر المختصر لرفع الصلاحيات:",
			"💡 Відкрийте PowerShell від імені адміністратора або виконайте цю команду для підвищення прав:",
			"💡 פתחו את PowerShell כמנהל, או הריצו פקודה זו בשורה אחת להעלאת הרשאות:",
			"💡 Buka PowerShell sebagai Pentadbir, atau jalankan perintah satu baris ini untuk menaikkan keistimewaan:",
		))
		fmt.Fprintf(os.Stderr, "   Start-Process powershell -Verb RunAs -ArgumentList \"-NoExit\",\"-Command\",\"mgy service %s\"\n", action)
		os.Exit(1)
	}
	fmt.Fprint(os.Stderr, i18n.Sprintf20(
		"❌ 执行 `mgy service %s` 失败: %v\n",
		"❌ 執行 `mgy service %s` 失敗: %v\n",
		"❌ Failed to run `mgy service %s`: %v\n",
		"❌ `mgy service %s` の実行に失敗しました: %v\n",
		"❌ `mgy service %s` çalıştırılamadı: %v\n",
		"❌ Chạy `mgy service %s` thất bại: %v\n",
		"❌ `mgy service %s` 실행 실패: %v\n",
		"❌ Falha ao executar `mgy service %s`: %v\n",
		"❌ Ошибка выполнения `mgy service %s`: %v\n",
		"❌ Error al ejecutar `mgy service %s`: %v\n",
		"❌ Fehler beim Ausführen von `mgy service %s`: %v\n",
		"❌ Échec de l'exécution de `mgy service %s` : %v\n",
		"❌ Gagal menjalankan `mgy service %s`: %v\n",
		"❌ รัน `mgy service %s` ไม่สำเร็จ: %v\n",
		"❌ Impossibile eseguire `mgy service %s`: %v\n",
		"❌ Nie udało się uruchomić `mgy service %s`: %v\n",
		"❌ فشل تنفيذ `mgy service %s`: %v\n",
		"❌ Не вдалося виконати `mgy service %s`: %v\n",
		"❌ הרצת `mgy service %s` נכשלה: %v\n",
		"❌ Gagal menjalankan `mgy service %s`: %v\n",
		action, err,
	))
	os.Exit(1)
}

func runServiceInstall(args []string) {
	fs := flag.NewFlagSet("service install", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = runServiceHelp

	modeFlag := fs.String("mode", "run", i18n.T20("运行模式: run / hub / node", "執行模式: run / hub / node", "Gateway mode: run / hub / node", "動作モード: run / hub / node", "Gateway modu: run / hub / node", "Chế độ Gateway: run / hub / node", "게이트웨이 모드: run / hub / node", "Modo do gateway: run / hub / node", "Режим шлюза: run / hub / node", "Modo de Gateway: run / hub / node", "Gateway-Modus: run / hub / node", "Mode passerelle : run / hub / node", "Mode gateway: run / hub / node", "โหมดเกตเวย์: run / hub / node", "Modalità gateway: run / hub / node", "Tryb bramy: run / hub / node", "وضع البوابة: run / hub / node", "Режим шлюзу: run / hub / node", "מצב שער: run / hub / node", "Mod get laluan: run / hub / node"))
	portFlag := fs.Int("port", 0, i18n.T20("固定监听端口（默认 0，启动时动态读取 ~/.multigravity/.env）", "固定監聽連接埠（預設 0，啟動時動態讀取 ~/.multigravity/.env）", "Fixed listen port (default 0: read dynamically from ~/.multigravity/.env)", "固定待受ポート（既定 0: 起動時に ~/.multigravity/.env から動的読込）", "Sabit dinleme portu (varsayılan 0: ~/.multigravity/.env dosyasından dinamik okunur)", "Cổng lắng nghe cố định (mặc định 0: đọc động từ ~/.multigravity/.env)", "고정 수신 포트 (기본값 0: ~/.multigravity/.env에서 동적 로드)", "Porta fixa de escuta (padrão 0: lida de ~/.multigravity/.env)", "Фиксированный порт (0 — читать из ~/.multigravity/.env)", "Puerto fijo de escucha (0: leer de ~/.multigravity/.env)", "Fester Listen-Port (0: dynamisch aus ~/.multigravity/.env)", "Port d'écoute fixe (0 par défaut : lu dynamiquement depuis ~/.multigravity/.env)", "Port dengar tetap (bawaan 0: dibaca dinamis dari ~/.multigravity/.env)", "พอร์ตฟังคงที่ (ค่าเริ่มต้น 0: อ่านอัตโนมัติจาก ~/.multigravity/.env)", "Porta di ascolto fissa (predefinito 0: letta dinamicamente da ~/.multigravity/.env)", "Stały port nasłuchu (domyślnie 0: odczyt dynamiczny z ~/.multigravity/.env)", "منفذ استماع ثابت (الافتراضي 0: القراءة ديناميكياً من ~/.multigravity/.env)", "Фіксований порт прослуховування (за замовчуванням 0: динамічно з ~/.multigravity/.env)", "פורט האזנה קבוע (ברירת מחדל 0: נקרא דינמית מתוך ~/.multigravity/.env)", "Port dengar tetap (lalai 0: dibaca secara dinamik daripada ~/.multigravity/.env)"))
	hostFlag := fs.String("host", "", i18n.T20("固定监听地址（默认留空动态读取 .env）", "固定監聽位址（預設留空動態讀取 .env）", "Fixed bind host (default empty: read dynamically from .env)", "固定バインドアドレス（既定空欄: .env から動的読込）", "Sabit bağlanma adresi (boş bırakılırsa .env dosyasından dinamik okunur)", "Địa chỉ bind cố định (trống: đọc động từ .env)", "고정 바인드 주소 (비워두면 .env에서 동적 로드)", "Host fixo (vazio: lido de .env)", "Фиксированный хост (пусто — читать из .env)", "Host fijo (vacío: leer de .env)", "Fester Bind-Host (leer: dynamisch aus .env)", "Adresse d'écoute fixe (vide par défaut : lue depuis .env)", "Host ikat tetap (kosong: dibaca dinamis dari .env)", "แอดเดรสรับฟังคงที่ (เว้นว่างเพื่ออ่านอัตโนมัติจาก .env)", "Host di bind fisso (vuoto per leggere dinamicamente da .env)", "Stały adres nasłuchu (puste: odczyt dynamiczny z .env)", "مضيف ربط ثابت (الافتراضي فارغ: القراءة ديناميكياً من .env)", "Фіксована адреса прив'язки (порожньо за замовчуванням: динамічно з .env)", "מארח האזנה קבוע (ריק כברירת מחדל: נקרא דינמית מ-.env)", "Hos ikatan tetap (lalai kosong: dibaca secara dinamik daripada .env)"))
	ipv6Flag := fs.Bool("ipv6", false, i18n.T20("启用 IPv4/IPv6 双栈监听（默认留空由 .env MULTIGRAVITY_ENABLE_IPV6 决定）", "啟用 IPv4/IPv6 雙堆疊監聽（預設留空由 .env MULTIGRAVITY_ENABLE_IPV6 決定）", "Enable IPv4/IPv6 dual-stack listening (default omitted: read dynamically from .env MULTIGRAVITY_ENABLE_IPV6)", "IPv4/IPv6 デュアルスタック待受を有効化（既定は .env の MULTIGRAVITY_ENABLE_IPV6 に従う）", "IPv4/IPv6 çift yığın dinlemeyi etkinleştir (varsayılan: .env MULTIGRAVITY_ENABLE_IPV6)", "Bật lắng nghe song song IPv4/IPv6 (mặc định đọc từ .env MULTIGRAVITY_ENABLE_IPV6)", "IPv4/IPv6 듀얼 스택 수신 활성화 (기본: .env MULTIGRAVITY_ENABLE_IPV6)", "Ativar escuta dual-stack IPv4/IPv6 (padrão: .env MULTIGRAVITY_ENABLE_IPV6)", "Включить IPv4/IPv6 (по умолчанию из .env MULTIGRAVITY_ENABLE_IPV6)", "Activar escucha dual-stack IPv4/IPv6 (por defecto de .env MULTIGRAVITY_ENABLE_IPV6)", "IPv4/IPv6-Dual-Stack aktivieren (Standard: .env MULTIGRAVITY_ENABLE_IPV6)", "Activer l'écoute double pile IPv4/IPv6 (par défaut : .env MULTIGRAVITY_ENABLE_IPV6)", "Aktifkan dual-stack IPv4/IPv6 (bawaan dari .env MULTIGRAVITY_ENABLE_IPV6)", "เปิดรับฟังสองสแต็ก IPv4/IPv6 (ค่าเริ่มต้นอ่านจาก .env MULTIGRAVITY_ENABLE_IPV6)", "Abilita ascolto dual-stack IPv4/IPv6 (predefinito: da .env MULTIGRAVITY_ENABLE_IPV6)", "Włącz nasłuch dual-stack IPv4/IPv6 (domyślnie: z .env MULTIGRAVITY_ENABLE_IPV6)", "تفعيل الاستماع بالمكدس المزدوج IPv4/IPv6 (عند الترك فارغاً يُقرأ ديناميكياً من .env MULTIGRAVITY_ENABLE_IPV6)", "Увімкнути подвійний стек IPv4/IPv6 (за замовчуванням динамічно з .env MULTIGRAVITY_ENABLE_IPV6)", "הפעלת האזנה דו-ערוצית IPv4/IPv6 (ברירת מחדל: נקרא דינמית מ-.env MULTIGRAVITY_ENABLE_IPV6)", "Dayakan pendengaran dwi-tindanan IPv4/IPv6 (lalai diabaikan: dibaca secara dinamik daripada .env MULTIGRAVITY_ENABLE_IPV6)"))
	headlessFlag := fs.Bool("headless", false, i18n.T20("无头 Hub 模式（仅 -mode hub 时生效）", "無頭 Hub 模式（僅 -mode hub 時生效）", "Headless Hub mode (only for -mode hub)", "ヘッドレス Hub モード（-mode hub 時のみ有効）", "Headless Hub modu (yalnızca -mode hub ile)", "Chế độ Hub không giao diện (chỉ với -mode hub)", "헤드리스 Hub 모드 (-mode hub 전용)", "Modo Hub headless (apenas com -mode hub)", "Режим Headless Hub (только с -mode hub)", "Modo Hub headless (solo con -mode hub)", "Headless-Hub-Modus (nur mit -mode hub)", "Mode Hub sans interface (uniquement avec -mode hub)", "Mode Hub headless (hanya untuk -mode hub)", "โหมด Hub ไร้หน้าจอ (ใช้กับ -mode hub เท่านั้น)", "Modalità Hub headless (solo con -mode hub)", "Tryb Hub headless (tylko z -mode hub)", "وضع Hub بدون واجهة (فقط مع -mode hub)", "Режим Headless Hub (лише для -mode hub)", "מצב Hub ללא ממשק (רק עם -mode hub)", "Mod Hub headless (hanya untuk -mode hub)"))
	nameFlag := fs.String("name", "", i18n.T20("Hub 或 Node 显示名称", "Hub 或 Node 顯示名稱", "Hub or Node display name", "Hub または Node の表示名", "Hub veya Node görünen adı", "Tên hiển thị của Hub hoặc Node", "Hub 또는 Node 표시 이름", "Nome de exibição do Hub ou Node", "Отображаемое имя Hub или Node", "Nombre visible del Hub o Node", "Anzeigename für Hub oder Node", "Nom d'affichage du Hub ou du Node", "Nama tampilan Hub atau Node", "ชื่อที่แสดงของ Hub หรือ Node", "Nome visualizzato di Hub o Node", "Wyświetlana nazwa Hub lub Node", "اسم العرض لـ Hub أو Node", "Відображувана назва Hub або вузла", "שם תצוגה עבור Hub או צומת", "Nama paparan Hub atau Nod"))
	hubURLFlag := fs.String("hub", "", i18n.T20("Node 模式目标 Hub 地址", "Node 模式目標 Hub 位址", "Target Hub URL for node mode", "Node モード接続先 Hub URL", "Node modu için hedef Hub URL'si", "URL Hub đích cho chế độ node", "Node 모드 대상 Hub URL", "URL do Hub de destino no modo node", "URL целевого Hub для режима node", "URL del Hub destino para modo node", "Ziel-Hub-URL für den Node-Modus", "URL du Hub cible pour le mode node", "URL Hub tujuan untuk mode node", "URL ของ Hub ปลายทางสำหรับโหมด node", "URL Hub di destinazione per modalità node", "Docelowy URL Hub dla trybu node", "رابط Hub المستهدف لوضع node", "URL цільового Hub для режиму node", "כתובת URL של Hub היעד למצב node", "URL Hub sasaran untuk mod nod"))
	noDiscFlag := fs.Bool("no-discovery", false, i18n.T20("关闭局域网 UDP 自动发现", "關閉區域網路 UDP 自動探索", "Disable LAN UDP auto-discovery", "LAN UDP 自動検出を無効化", "Yerel ağ UDP otomatik keşfini kapat", "Tắt tự động tìm kiếm UDP trong LAN", "LAN UDP 자동 검색 비활성화", "Desativar descoberta automática UDP na LAN", "Отключить автообнаружение UDP в LAN", "Desactivar autodescubrimiento UDP en LAN", "LAN-UDP-Autoerkennung deaktivieren", "Désactiver la découverte automatique UDP sur le LAN", "Nonaktifkan penemuan otomatis UDP LAN", "ปิดการค้นหาอัตโนมัติผ่าน UDP ใน LAN", "Disabilita scoperta automatica UDP su LAN", "Wyłącz automatyczne wykrywanie UDP w LAN", "تعطيل الاكتشاف التلقائي لـ UDP عبر LAN", "Вимкнути автовиявлення UDP у LAN", "השבתת גילוי אוטומטי של UDP ב-LAN", "Lumpuhkan penemuan automatik UDP LAN"))
	logonOnlyFlag := fs.Bool("logon-only", false, i18n.T20("仅 Windows：改为登录后静默启动（Interactive + conhost --headless），而非开机前 S4U", "僅 Windows：改為登入後靜默啟動（Interactive + conhost --headless），而非開機前 S4U", "Windows only: run silently on user logon (Interactive + conhost --headless) instead of S4U boot trigger", "Windows 専用: ログオン時ヘッドレス起動（Interactive + conhost --headless）に切替", "Yalnızca Windows: S4U önyükleme yerine oturum açılışında sessiz çalıştır (Interactive + conhost --headless)", "Chỉ Windows: chạy ngầm khi đăng nhập (Interactive + conhost --headless) thay vì S4U", "Windows 전용: S4U 대신 로그온 시 백그라운드 실행 (Interactive + conhost --headless)", "Apenas Windows: iniciar silenciosamente no logon (Interactive + conhost --headless) em vez de S4U", "Только Windows: тихий запуск при входе (Interactive + conhost --headless) вместо S4U", "Solo Windows: iniciar en silencio al iniciar sesión (Interactive + conhost --headless) en lugar de S4U", "Nur Windows: still bei Anmeldung starten (Interactive + conhost --headless) statt S4U", "Windows uniquement : démarrer silencieusement à la connexion (Interactive + conhost --headless) au lieu de S4U", "Khusus Windows: jalankan senyap saat masuk (Interactive + conhost --headless) alih-alih S4U", "เฉพาะ Windows: เริ่มทำงานแบบเงียบเมื่อลงชื่อเข้าใช้ (Interactive + conhost --headless) แทน S4U", "Solo Windows: avvio silenzioso all'accesso utente (Interactive + conhost --headless) anziché trigger S4U", "Tylko Windows: cichy start przy logowaniu (Interactive + conhost --headless) zamiast wyzwalacza S4U", "لنظام Windows فقط: التشغيل بصمت عند تسجيل دخول المستخدم (Interactive + conhost --headless) بدلاً من مشغّل الإقلاع S4U", "Лише Windows: тихий запуск під час входу користувача (Interactive + conhost --headless) замість S4U", "Windows בלבד: הפעלה שקטה בכניסת משתמש (Interactive + conhost --headless) במקום טריגר אתחול S4U", "Windows sahaja: jalankan secara senyap semasa log masuk pengguna (Interactive + conhost --headless) dan bukannya pencetus but S4U"))
	noStartFlag := fs.Bool("no-start", false, i18n.T20("仅注册开机自启，不立即启动服务", "僅註冊開機自動啟動，不立即啟動服務", "Register auto-start without starting immediately", "自動起動の登録のみ行い即時起動しない", "Hemen başlatmadan yalnızca otomatik başlatmayı kaydet", "Chỉ đăng ký tự khởi động, không chạy ngay", "즉시 시작하지 않고 자동 시작만 등록", "Apenas registrar autoinício sem iniciar imediatamente", "Только зарегистрировать автозапуск без немедленного старта", "Registrar inicio automático sin iniciar de inmediato", "Nur Autostart registrieren, nicht sofort starten", "Enregistrer le démarrage automatique sans démarrer immédiatement", "Daftarkan mulai otomatis tanpa langsung menjalankan", "ลงทะเบียนเริ่มอัตโนมัติเท่านั้นโดยยังไม่เริ่มทำงานทันที", "Registra l'avvio automatico senza avviare subito", "Zarejestruj autostart bez natychmiastowego uruchamiania", "تسجيل التشغيل التلقائي دون البدء فوراً", "Лише зареєструвати автозапуск без негайного запуску", "רישום להפעלה אוטומטית ללא הפעלה מיידית", "Daftar mula automatik tanpa memulakan serta-merta"))
	binaryFlag := fs.String("binary", "", i18n.T20("自定义 mgy 可执行文件路径（默认自动识别当前二进制）", "自訂 mgy 執行檔路徑（預設自動識別目前執行檔）", "Custom path to mgy binary (defaults to current executable)", "カスタム mgy 実行ファイルパス（既定は現在のバイナリ）", "Özel mgy ikili dosya yolu (varsayılan: mevcut çalıştırılabilir dosya)", "Đường dẫn tệp thực thi mgy tùy chỉnh (mặc định là tệp hiện tại)", "사용자 지정 mgy 실행 파일 경로 (기본값: 현재 실행 파일)", "Caminho personalizado para o binário mgy (padrão: executável atual)", "Путь к исполняемому файлу mgy (по умолчанию текущий)", "Ruta personalizada del binario mgy (por defecto: ejecutable actual)", "Benutzerdefinierter Pfad zur mgy-Binärdatei (Standard: aktuelle Datei)", "Chemin personnalisé du binaire mgy (par défaut : exécutable actuel)", "Jalur khusus biner mgy (bawaan: file eksekusi saat ini)", "เส้นทางไฟล์ไบนารี mgy แบบกำหนดเอง (ค่าเริ่มต้น: ไฟล์ที่กำลังรันอยู่)", "Percorso personalizzato del binario mgy (predefinito: eseguibile corrente)", "Własna ścieżka pliku binarnego mgy (domyślnie bieżący plik wykonywalny)", "مسار مخصص لملف mgy التنفيذي (الافتراضي الملف التنفيذي الحالي)", "Власний шлях до виконуваного файлу mgy (за замовчуванням поточний)", "נתיב מותאם אישית לקובץ ההפעלה mgy (ברירת מחדל: קובץ ההפעלה הנוכחי)", "Laluan tersuai ke binari mgy (lalai: fail boleh laku semasa)"))

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(1)
	}

	binPath, err := service.ResolveBinaryPath(*binaryFlag)
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf20(
			"❌ 无法定位 mgy 可执行文件: %v\n",
			"❌ 無法定位 mgy 執行檔: %v\n",
			"❌ Failed to locate mgy binary: %v\n",
			"❌ mgy 実行ファイルを特定できませんでした: %v\n",
			"❌ mgy ikili dosyası bulunamadı: %v\n",
			"❌ Không tìm thấy tệp thực thi mgy: %v\n",
			"❌ mgy 실행 파일을 찾을 수 없습니다: %v\n",
			"❌ Falha ao localizar o binário mgy: %v\n",
			"❌ Не удалось найти исполняемый файл mgy: %v\n",
			"❌ No se pudo ubicar el binario mgy: %v\n",
			"❌ mgy-Binärdatei konnte nicht gefunden werden: %v\n",
			"❌ Impossible de localiser le binaire mgy : %v\n",
			"❌ Gagal menemukan biner mgy: %v\n",
			"❌ ไม่พบไฟล์ไบนารี mgy: %v\n",
			"❌ Impossibile trovare il binario mgy: %v\n",
			"❌ Nie udało się zlokalizować pliku binarnego mgy: %v\n",
			"❌ فشل تحديد موقع ملف mgy التنفيذي: %v\n",
			"❌ Не вдалося знайти виконуваний файл mgy: %v\n",
			"❌ איתור קובץ ההפעלה mgy נכשל: %v\n",
			"❌ Gagal mencari binari mgy: %v\n",
			err,
		))
		os.Exit(1)
	}

	mgr := newServiceManagerOrExit()
	dataDir := config.GetDataDir()
	cfg := service.InstallConfig{
		BinaryPath:       binPath,
		DataDir:          dataDir,
		LogPath:          service.DefaultLogPath(dataDir),
		Mode:             *modeFlag,
		Port:             *portFlag,
		Host:             strings.TrimSpace(*hostFlag),
		EnableIPv6:       *ipv6Flag,
		Headless:         *headlessFlag,
		Name:             strings.TrimSpace(*nameFlag),
		HubURL:           strings.TrimSpace(*hubURLFlag),
		NoDiscovery:      *noDiscFlag,
		WindowsLogonOnly: *logonOnlyFlag,
		NoStart:          *noStartFlag,
		ExplicitDataDir:  strings.TrimSpace(os.Getenv("MULTIGRAVITY_DATA_DIR")) != "",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	res, err := mgr.Install(ctx, cfg)
	if err != nil {
		printServiceError("install", err)
	}

	fmt.Println()
	fmt.Println(i18n.T20(
		"✅ Multigravity (mgy) 开机自动接管服务已安装就绪！",
		"✅ Multigravity (mgy) 開機自動接管服務已安裝就緒！",
		"✅ Multigravity (mgy) auto-start background service installed!",
		"✅ Multigravity (mgy) の自動起動バックグラウンドサービスを登録しました！",
		"✅ Multigravity (mgy) otomatik başlayan arka plan servisi kuruldu!",
		"✅ Đã cài đặt dịch vụ nền tự khởi động Multigravity (mgy)!",
		"✅ Multigravity (mgy) 자동 시작 백그라운드 서비스가 설치되었습니다!",
		"✅ Serviço em segundo plano Multigravity (mgy) instalado!",
		"✅ Фоновый демон Multigravity (mgy) с автозапуском установлен!",
		"✅ ¡Daemon de inicio automático Multigravity (mgy) instalado!",
		"✅ Multigravity (mgy) Autostart-Hintergrunddienst installiert!",
		"✅ Service d'arrière-plan à démarrage automatique Multigravity (mgy) installé !",
		"✅ Layanan latar belakang mulai otomatis Multigravity (mgy) terpasang!",
		"✅ ติดตั้งบริการพื้นหลังเริ่มอัตโนมัติ Multigravity (mgy) เรียบร้อยแล้ว!",
		"✅ Servizio in background con avvio automatico Multigravity (mgy) installato!",
		"✅ Zainstalowano usługę w tle z autostartem Multigravity (mgy)!",
		"✅ تم تثبيت خدمة Multigravity (mgy) الخلفية للتشغيل التلقائي!",
		"✅ Фонову службу Multigravity (mgy) з автозапуском встановлено!",
		"✅ שירות הרקע עם הפעלה אוטומטית של Multigravity (mgy) הותקן!",
		"✅ Perkhidmatan latar belakang mula automatik Multigravity (mgy) telah dipasang!",
	))
	fmt.Println("--------------------------------------------------")
	fmt.Printf("  %-14s %s\n", i18n.T20("托管引擎:", "託管引擎:", "Backend:", "バックエンド:", "Altyapı:", "Nền tảng:", "백엔드:", "Backend:", "Движок:", "Motor:", "Backend:", "Moteur :", "Backend:", "แบ็กเอนด์:", "Backend:", "Backend:", "الواجهة الخلفية:", "Рушій:", "תשתית:", "Bahagian belakang:"), res.Backend)
	fmt.Printf("  %-14s %s\n", i18n.T20("服务名称:", "服務名稱:", "Service:", "サービス名:", "Servis:", "Dịch vụ:", "서비스:", "Serviço:", "Демон:", "Daemon:", "Dienst:", "Service :", "Layanan:", "บริการ:", "Servizio:", "Usługa:", "الخدمة:", "Служба:", "שירות:", "Perkhidmatan:"), res.Name)
	fmt.Printf("  %-14s %s\n", i18n.T20("配置位置:", "設定位置:", "Config:", "設定先:", "Yapılandırma:", "Cấu hình:", "설정:", "Config:", "Конфиг:", "Config:", "Konfig:", "Config :", "Konfig:", "ไฟล์ตั้งค่า:", "Config:", "Konfiguracja:", "الإعدادات:", "Конфігурація:", "תצורה:", "Konfigurasi:"), res.ConfigPath)
	fmt.Printf("  %-14s %s\n", i18n.T20("执行程序:", "執行程式:", "Binary:", "バイナリ:", "İkili dosya:", "Tệp chạy:", "실행 파일:", "Binário:", "Бинарник:", "Binario:", "Binärdatei:", "Binaire :", "Biner:", "ไบนารี:", "Binario:", "Plik binarny:", "الملف التنفيذي:", "Виконуваний файл:", "קובץ הפעלה:", "Binari:"), res.BinaryPath)
	fmt.Printf("  %-14s %s\n", i18n.T20("启动参数:", "啟動參數:", "Args:", "引数:", "Argümanlar:", "Tham số:", "인수:", "Args:", "Аргументы:", "Args:", "Argumente:", "Arguments :", "Argumen:", "พารามิเตอร์:", "Argomenti:", "Argumenty:", "الوسائط:", "Аргументи:", "ארגומנטים:", "Argumen:"), strings.Join(res.Args, " "))
	fmt.Printf("  %-14s %s\n", i18n.T20("日志文件:", "日誌檔案:", "Log file:", "ログファイル:", "Günlük:", "Tệp log:", "로그 파일:", "Arquivo log:", "Лог-файл:", "Log:", "Logdatei:", "Journal :", "File log:", "ไฟล์บันทึก:", "File di log:", "Plik logu:", "ملف السجل:", "Файл журналу:", "קובץ יומן:", "Fail log:"), res.LogPath)
	if res.Note != "" {
		fmt.Printf("  %-14s %s\n", i18n.T20("提示:", "提示:", "Note:", "補足:", "Not:", "Ghi chú:", "참고:", "Nota:", "Примечание:", "Nota:", "Hinweis:", "Note :", "Catatan:", "หมายเหตุ:", "Nota:", "Uwaga:", "ملاحظة:", "Примітка:", "הערה:", "Nota:"), res.Note)
	}
	fmt.Println("--------------------------------------------------")

	if res.Started {
		probePort := *portFlag
		if probePort <= 0 {
			probePort = defaultPort()
		}
		healthy := waitForGatewayHealth(probePort, 3*time.Second)
		if healthy {
			fmt.Print(i18n.Sprintf20(
				"🚀 后台网关已启动并响应健康检查 (http://127.0.0.1:%d)\n",
				"🚀 背景閘道已啟動並回應健康檢查 (http://127.0.0.1:%d)\n",
				"🚀 Background gateway is running and healthy (http://127.0.0.1:%d)\n",
				"🚀 バックグラウンドゲートウェイが起動し正常応答しています (http://127.0.0.1:%d)\n",
				"🚀 Arka plan Gateway çalışıyor ve sağlıklı (http://127.0.0.1:%d)\n",
				"🚀 Gateway nền đang chạy và hoạt động tốt (http://127.0.0.1:%d)\n",
				"🚀 백그라운드 게이트웨이가 정상 실행 중입니다 (http://127.0.0.1:%d)\n",
				"🚀 Gateway em segundo plano ativo e saudável (http://127.0.0.1:%d)\n",
				"🚀 Фоновый шлюз запущен и отвечает на проверку (http://127.0.0.1:%d)\n",
				"🚀 El Gateway en segundo plano está activo y saludable (http://127.0.0.1:%d)\n",
				"🚀 Hintergrund-Gateway läuft und ist erreichbar (http://127.0.0.1:%d)\n",
				"🚀 La passerelle en arrière-plan est active et opérationnelle (http://127.0.0.1:%d)\n",
				"🚀 Gateway latar belakang berjalan dengan baik (http://127.0.0.1:%d)\n",
				"🚀 เกตเวย์พื้นหลังเริ่มทำงานและพร้อมใช้งานแล้ว (http://127.0.0.1:%d)\n",
				"🚀 Il gateway in background è attivo e operativo (http://127.0.0.1:%d)\n",
				"🚀 Brama w tle działa prawidłowo (http://127.0.0.1:%d)\n",
				"🚀 البوابة الخلفية قيد التشغيل وسليمة (http://127.0.0.1:%d)\n",
				"🚀 Фоновий шлюз працює стабільно (http://127.0.0.1:%d)\n",
				"🚀 שער הרקע פועל ותקין (http://127.0.0.1:%d)\n",
				"🚀 Get laluan latar belakang sedang berjalan dan sihat (http://127.0.0.1:%d)\n",
				probePort,
			))
			urlInfo := resolveCurrentGatewayAccessURLs(probePort)
			if pubURL, isPortal := urlInfo.PrimaryPublicURL(); pubURL != "" {
				if isPortal {
					fmt.Print(i18n.Sprintf20(
						"🌐 固定网页入口: %s (PC 桌面 / 手机 PWA 通用，切节点免重配)\n",
						"🌐 固定網頁入口: %s (PC 桌面 / 手機 PWA 通用，切節點免重配)\n",
						"🌐 Fixed Web URL: %s (PC Desktop & Mobile PWA, survives node switches)\n",
						"🌐 固定 Web URL: %s (PC デスクトップ / スマホ PWA 共用)\n",
						"🌐 Kalıcı Web URL: %s (PC Masaüstü ve Mobil PWA)\n",
						"🌐 URL Web cố định: %s (Dùng cho PC Desktop & Mobile PWA)\n",
						"🌐 고정 웹 주소: %s (PC 데스크톱 / 모바일 PWA 공용)\n",
						"🌐 URL Web fixa: %s (PC Desktop e Mobile PWA)\n",
						"🌐 Постоянный URL: %s (Desktop Web и Mobile PWA)\n",
						"🌐 URL web fija: %s (PC Desktop y PWA móvil)\n",
						"🌐 Feste Web-URL: %s (Desktop Web & Mobile PWA)\n",
						"🌐 URL Web fixe : %s (Desktop Web et PWA mobile)\n",
						"🌐 URL Web Tetap: %s (Desktop PC & PWA Seluler)\n",
						"🌐 ลิงก์เว็บถาวร: %s (ใช้ได้ทั้ง Desktop PC และ PWA มือถือ)\n",
						"🌐 URL Web fisso: %s (PC Desktop e PWA mobile, persiste al cambio nodo)\n",
						"🌐 Stały URL Web: %s (PC Desktop i mobilna PWA, działa mimo zmiany węzła)\n",
						"🌐 رابط الويب الثابت: %s (سطح المكتب وPWA للجوال، يستمر عبر تبديل العقد)\n",
						"🌐 Постійний веб-URL: %s (ПК Desktop і мобільний PWA, зберігається при зміні вузлів)\n",
						"🌐 כתובת אינטרנט קבועה: %s (דסקטופ ו-PWA לנייד, נשמרת בהחלפת צמתים)\n",
						"🌐 URL Web Tetap: %s (Desktop PC & PWA Mudah Alih, kekal apabila menukar nod)\n",
						pubURL,
					))
				} else {
					fmt.Print(i18n.Sprintf20(
						"🌐 网页访问入口: %s\n",
						"🌐 網頁存取入口: %s\n",
						"🌐 Web Access URL: %s\n",
						"🌐 Web アクセス URL: %s\n",
						"🌐 Web Erişim URL: %s\n",
						"🌐 Địa chỉ truy cập Web: %s\n",
						"🌐 웹 접속 주소: %s\n",
						"🌐 URL de acesso Web: %s\n",
						"🌐 Веб-адрес: %s\n",
						"🌐 URL de acceso web: %s\n",
						"🌐 Web-Zugriffs-URL: %s\n",
						"🌐 URL d'accès Web : %s\n",
						"🌐 URL Akses Web: %s\n",
						"🌐 ลิงก์เข้าใช้งานผ่านเว็บ: %s\n",
						"🌐 URL di accesso Web: %s\n",
						"🌐 Adres dostępu Web: %s\n",
						"🌐 رابط الوصول عبر الويب: %s\n",
						"🌐 Веб-адреса доступу: %s\n",
						"🌐 כתובת גישה לאינטרנט: %s\n",
						"🌐 URL Akses Web: %s\n",
						pubURL,
					))
				}
			} else if urlInfo.LANURL != "" {
				fmt.Print(i18n.Sprintf20(
					"🌐 局域网入口:   %s\n",
					"🌐 區域網路入口: %s\n",
					"🌐 LAN Web URL:  %s\n",
					"🌐 LAN Web URL:  %s\n",
					"🌐 Yerel Ağ URL: %s\n",
					"🌐 URL mạng LAN: %s\n",
					"🌐 LAN 웹 주소:  %s\n",
					"🌐 URL LAN:      %s\n",
					"🌐 LAN-адрес:    %s\n",
					"🌐 URL de LAN:   %s\n",
					"🌐 LAN-URL:      %s\n",
					"🌐 URL LAN :     %s\n",
					"🌐 URL LAN:      %s\n",
					"🌐 URL วง LAN:   %s\n",
					"🌐 URL LAN Web:  %s\n",
					"🌐 Adres LAN Web: %s\n",
					"🌐 رابط الويب على LAN:  %s\n",
					"🌐 LAN веб-адреса: %s\n",
					"🌐 כתובת אינטרנט ב-LAN: %s\n",
					"🌐 URL Web LAN:  %s\n",
					urlInfo.LANURL,
				))
			}
		} else {
			fmt.Println(i18n.T20(
				"⏳ 已触发后台启动，可稍后运行 `mgy service status` 或 `mgy service logs` 查看状态。",
				"⏳ 已觸發背景啟動，可稍後執行 `mgy service status` 或 `mgy service logs` 檢視狀態。",
				"⏳ Background start triggered; run `mgy service status` or `mgy service logs` to inspect.",
				"⏳ バックグラウンド起動を開始しました。`mgy service status` または `mgy service logs` で確認できます。",
				"⏳ Arka plan başlatması tetiklendi; incelemek için `mgy service status` veya `mgy service logs` çalıştırın.",
				"⏳ Đã kích hoạt chạy nền; chạy `mgy service status` hoặc `mgy service logs` để kiểm tra.",
				"⏳ 백그라운드 시작이 트리거되었습니다. `mgy service status` 또는 `mgy service logs`로 확인하세요.",
				"⏳ Início em segundo plano acionado; execute `mgy service status` ou `mgy service logs` para inspecionar.",
				"⏳ Запуск в фоне инициирован; проверьте через `mgy service status` или `mgy service logs`.",
				"⏳ Inicio en segundo plano activado; ejecuta `mgy service status` o `mgy service logs` para revisar.",
				"⏳ Hintergrundstart ausgelöst; prüfe den Status mit `mgy service status` oder `mgy service logs`.",
				"⏳ Démarrage en arrière-plan lancé ; exécutez `mgy service status` ou `mgy service logs` pour vérifier.",
				"⏳ Pemulaian latar belakang dipicu; jalankan `mgy service status` atau `mgy service logs` untuk memeriksa.",
				"⏳ สั่งเริ่มทำงานเบื้องหลังแล้ว รัน `mgy service status` หรือ `mgy service logs` เพื่อตรวจสอบ",
				"⏳ Avvio in background avviato; esegui `mgy service status` o `mgy service logs` per verificare.",
				"⏳ Uruchamianie w tle rozpoczęte; sprawdź przez `mgy service status` lub `mgy service logs`.",
				"⏳ تم بدء التشغيل في الخلفية؛ نفّذ `mgy service status` أو `mgy service logs` للفحص.",
				"⏳ Фоновий запуск розпочато; виконайте `mgy service status` або `mgy service logs` для перевірки.",
				"⏳ הפעלה ברקע הופעלה; הריצו `mgy service status` או `mgy service logs` לבדיקה.",
				"⏳ Permulaan latar belakang dicetuskan; jalankan `mgy service status` atau `mgy service logs` untuk menyemak.",
			))
		}
	}

	fmt.Println(i18n.T20(
		"💡 常用管理: `mgy url` 查网页链接 · `mgy pair` 获取配对码 · `mgy service status` 查状态 · `mgy service logs -f` 看日志 · `mgy service uninstall` 取消接管",
		"💡 常用管理: `mgy url` 查網頁連結 · `mgy pair` 取得配對碼 · `mgy service status` 查狀態 · `mgy service logs -f` 看日誌 · `mgy service uninstall` 取消接管",
		"💡 Quick tips: `mgy url` web URLs · `mgy pair` pair devices · `mgy service status` · `mgy service logs -f` · `mgy service uninstall` to remove",
		"💡 操作ヒント: `mgy url` URL 確認 · `mgy pair` ペアリング · `mgy service status` · `mgy service logs -f` · `mgy service uninstall` で解除",
		"💡 Hızlı ipuçları: web URL için `mgy url` · eşleştirme `mgy pair` · `mgy service status` · `mgy service logs -f` · kaldırma `mgy service uninstall`",
		"💡 Mẹo nhanh: xem URL `mgy url` · ghép nối `mgy pair` · `mgy service status` · `mgy service logs -f` · gỡ `mgy service uninstall`",
		"💡 빠른 팁: 웹 주소 `mgy url` · 기기 페어링 `mgy pair` · `mgy service status` · `mgy service logs -f` · 제거 `mgy service uninstall`",
		"💡 Dicas rápidas: `mgy url` ver URLs · `mgy pair` parear · `mgy service status` · `mgy service logs -f` · `mgy service uninstall` remover",
		"💡 Подсказка: `mgy url` веб-адреса · `mgy pair` сопряжение · `mgy service status` · `mgy service logs -f` · `mgy service uninstall` удалить",
		"💡 Consejos: `mgy url` ver URLs · `mgy pair` vincular · `mgy service status` · `mgy service logs -f` · `mgy service uninstall` quitar",
		"💡 Kurztipps: `mgy url` Web-URLs · `mgy pair` koppeln · `mgy service status` · `mgy service logs -f` · `mgy service uninstall` entfernen",
		"💡 Astuces : `mgy url` URLs Web · `mgy pair` appairer · `mgy service status` · `mgy service logs -f` · `mgy service uninstall` supprimer",
		"💡 Tip cepat: `mgy url` URL web · `mgy pair` pasangkan · `mgy service status` · `mgy service logs -f` · `mgy service uninstall` copot",
		"💡 เคล็ดลับ: `mgy url` ดูลิงก์เว็บ · `mgy pair` จับคู่ · `mgy service status` · `mgy service logs -f` · `mgy service uninstall` ถอนการติดตั้ง",
		"💡 Scorciatoie: `mgy url` URL web · `mgy pair` associa dispositivi · `mgy service status` · `mgy service logs -f` · `mgy service uninstall` rimuovi",
		"💡 Wskazówki: `mgy url` adresy Web · `mgy pair` sparuj · `mgy service status` · `mgy service logs -f` · `mgy service uninstall` usuń",
		"💡 تلميحات سريعة: `mgy url` روابط الويب · `mgy pair` إقران الأجهزة · `mgy service status` · `mgy service logs -f` · `mgy service uninstall` للإزالة",
		"💡 Швидкі підказки: `mgy url` веб-адреси · `mgy pair` сполучити пристрої · `mgy service status` · `mgy service logs -f` · `mgy service uninstall` видалити",
		"💡 טיפים מהירים: `mgy url` כתובות אינטרנט · `mgy pair` צימוד מכשירים · `mgy service status` · `mgy service logs -f` · `mgy service uninstall` להסרה",
		"💡 Petua pantas: `mgy url` URL web · `mgy pair` padankan peranti · `mgy service status` · `mgy service logs -f` · `mgy service uninstall` untuk nyahpasang",
	))
	fmt.Println()
}

type cliServiceUninstallData struct {
	Backend      string `json:"backend"`
	Name         string `json:"name"`
	Removed      bool   `json:"removed"`
	WasInstalled bool   `json:"was_installed"`
}

type serviceUninstallDeps struct {
	stdout     io.Writer
	stderr     io.Writer
	newManager func() (service.Manager, error)
}

func runServiceUninstall(args []string, opts globalCLIOptions) {
	code := executeServiceUninstall(args, opts, serviceUninstallDeps{
		stdout:     os.Stdout,
		stderr:     os.Stderr,
		newManager: service.NewManager,
	})
	if code != 0 {
		os.Exit(code)
	}
}

func executeServiceUninstall(args []string, opts globalCLIOptions, deps serviceUninstallDeps) int {
	if !opts.JSON && hasHelpArg(args) {
		runServiceHelp()
		return 0
	}
	if len(args) > 0 {
		msg := fmt.Sprintf("unexpected arguments for service uninstall: %s", strings.Join(args, " "))
		if opts.JSON {
			_ = writeCLIJSONError(deps.stdout, "service uninstall", cliErrInvalidArgs, msg, nil, nil)
		} else {
			_, _ = fmt.Fprintf(deps.stderr, "❌ %s\n", msg)
		}
		return 1
	}

	newMgr := deps.newManager
	if newMgr == nil {
		newMgr = service.NewManager
	}
	mgr, err := newMgr()
	if err != nil {
		if opts.JSON {
			_ = writeCLIJSONError(deps.stdout, "service uninstall", cliErrInternalError, err.Error(), nil, map[string]any{
				"backend": "unsupported",
			})
			return 1
		}
		fmt.Fprint(deps.stderr, i18n.Sprintf20(
			"❌ 当前系统不支持原生后台服务管理: %v\n",
			"❌ 目前系統不支援原生背景服務管理: %v\n",
			"❌ Native background service management is unavailable on this OS: %v\n",
			"❌ この OS ではネイティブバックグラウンドサービス管理を利用できません: %v\n",
			"❌ Bu işletim sisteminde yerel arka plan servis yönetimi kullanılamıyor: %v\n",
			"❌ Hệ điều hành này không hỗ trợ quản lý dịch vụ nền gốc: %v\n",
			"❌ 이 OS에서는 기본 백그라운드 서비스 관리를 지원하지 않습니다: %v\n",
			"❌ O gerenciamento nativo de serviço em segundo plano não está disponível neste SO: %v\n",
			"❌ Нативное управление фоновым демоном недоступно на этой ОС: %v\n",
			"❌ La gestión nativa de daemon en segundo plano no está disponible en este SO: %v\n",
			"❌ Native Hintergrund-Daemon-Verwaltung ist auf diesem OS nicht verfügbar: %v\n",
			"❌ La gestion native des services d'arrière-plan n'est pas disponible sur cet OS : %v\n",
			"❌ Manajemen layanan latar belakang asli tidak tersedia di OS ini: %v\n",
			"❌ ระบบปฏิบัติการนี้ไม่รองรับการจัดการบริการพื้นหลังแบบเนทีฟ: %v\n",
			"❌ La gestione nativa del servizio in background non è disponibile su questo sistema operativo: %v\n",
			"❌ Natywne zarządzanie usługą w tle nie jest dostępne w tym systemie operacyjnym: %v\n",
			"❌ إدارة الخدمة الخلفية الأصلية غير متوفرة على نظام التشغيل هذا: %v\n",
			"❌ Системне керування фоновою службою недоступне в цій ОС: %v\n",
			"❌ ניהול שירות רקע מובנה אינו זמין במערכת הפעלה זו: %v\n",
			"❌ Pengurusan perkhidmatan latar belakang natif tidak tersedia pada OS ini: %v\n",
			err,
		))
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	removed, err := mgr.Uninstall(ctx)
	if err != nil {
		if opts.JSON {
			errCode := cliErrInternalError
			if errors.Is(err, service.ErrElevationRequired) {
				errCode = cliErrElevationRequired
			}
			_ = writeCLIJSONError(deps.stdout, "service uninstall", errCode, err.Error(), nil, map[string]any{
				"backend": normalizeServiceBackend(mgr.BackendName()),
				"name":    mgr.ServiceName(),
			})
			return 1
		}
		printServiceError("uninstall", err)
		return 1
	}

	if opts.JSON {
		if err := writeCLIJSONOK(deps.stdout, "service uninstall", cliServiceUninstallData{
			Backend:      normalizeServiceBackend(mgr.BackendName()),
			Name:         mgr.ServiceName(),
			Removed:      removed,
			WasInstalled: removed,
		}); err != nil {
			return 1
		}
		return 0
	}

	if !removed {
		_, _ = fmt.Fprintln(deps.stdout, i18n.T20(
			"ℹ️  未检测到已安装的 Multigravity 后台自启服务，无需卸载。",
			"ℹ️  未偵測到已安裝的 Multigravity 背景自動啟動服務，無需解除安裝。",
			"ℹ️  Multigravity background service is not installed; nothing to remove.",
			"ℹ️  Multigravity バックグラウンドサービスは登録されていません。",
			"ℹ️  Multigravity arka plan servisi kurulu değil; kaldırılacak bir şey yok.",
			"ℹ️  Dịch vụ nền Multigravity chưa được cài đặt; không có gì để gỡ.",
			"ℹ️  Multigravity 백그라운드 서비스가 설치되어 있지 않습니다.",
			"ℹ️  O serviço em segundo plano do Multigravity não está instalado; nada a remover.",
			"ℹ️  Фоновый демон Multigravity не установлен; удалять нечего.",
			"ℹ️  El daemon de Multigravity no está instalado; no hay nada que quitar.",
			"ℹ️  Der Multigravity-Hintergrunddienst ist nicht installiert; nichts zu entfernen.",
			"ℹ️  Le service d'arrière-plan Multigravity n'est pas installé ; rien à supprimer.",
			"ℹ️  Layanan latar belakang Multigravity tidak terpasang; tidak ada yang perlu dihapus.",
			"ℹ️  ไม่ได้ติดตั้งบริการพื้นหลัง Multigravity ไว้ จึงไม่มีรายการให้ลบ",
			"ℹ️  Il servizio in background di Multigravity non è installato; nulla da rimuovere.",
			"ℹ️  Usługa w tle Multigravity nie jest zainstalowana; nie ma nic do usunięcia.",
			"ℹ️  خدمة Multigravity الخلفية غير مثبّتة؛ لا يوجد ما يُزال.",
			"ℹ️  Фонову службу Multigravity не встановлено; видаляти нічого.",
			"ℹ️  שירות הרקע של Multigravity אינו מותקן; אין מה להסיר.",
			"ℹ️  Perkhidmatan latar belakang Multigravity tidak dipasang; tiada apa-apa untuk dibuang.",
		))
		return 0
	}
	_, _ = fmt.Fprint(deps.stdout, i18n.Sprintf20(
		"✅ 已停止并移除后台自启服务 (%s: %s)\n",
		"✅ 已停止並移除背景自動啟動服務 (%s: %s)\n",
		"✅ Stopped and removed background service (%s: %s)\n",
		"✅ バックグラウンドサービスを停止・削除しました (%s: %s)\n",
		"✅ Arka plan servisi durduruldu ve kaldırıldı (%s: %s)\n",
		"✅ Đã dừng và gỡ dịch vụ nền (%s: %s)\n",
		"✅ 백그라운드 서비스를 중지하고 제거했습니다 (%s: %s)\n",
		"✅ Serviço em segundo plano parado e removido (%s: %s)\n",
		"✅ Фоновый демон остановлен и удалён (%s: %s)\n",
		"✅ Daemon en segundo plano detenido y eliminado (%s: %s)\n",
		"✅ Hintergrunddienst gestoppt und entfernt (%s: %s)\n",
		"✅ Service d'arrière-plan arrêté et supprimé (%s : %s)\n",
		"✅ Layanan latar belakang dihentikan dan dihapus (%s: %s)\n",
		"✅ หยุดและลบบริการพื้นหลังเรียบร้อยแล้ว (%s: %s)\n",
		"✅ Servizio in background arrestato e rimosso (%s: %s)\n",
		"✅ Zatrzymano i usunięto usługę w tle (%s: %s)\n",
		"✅ تم إيقاف وإزالة الخدمة الخلفية (%s: %s)\n",
		"✅ Фонову службу зупинено й видалено (%s: %s)\n",
		"✅ שירות הרקע נעצר והוסר (%s: %s)\n",
		"✅ Perkhidmatan latar belakang dihentikan dan dibuang (%s: %s)\n",
		mgr.BackendName(), mgr.ServiceName(),
	))
	return 0
}

func runServiceAction(action string, args []string) {
	if hasHelpArg(args) {
		runServiceHelp()
		return
	}
	mgr := newServiceManagerOrExit()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var err error
	switch action {
	case "start":
		err = mgr.Start(ctx)
	case "stop":
		err = mgr.Stop(ctx)
	case "restart":
		err = mgr.Restart(ctx)
	}
	if err != nil {
		printServiceError(action, err)
	}

	switch action {
	case "start":
		fmt.Println(i18n.T20("✅ 已启动 Multigravity 后台服务。", "✅ 已啟動 Multigravity 背景服務。", "✅ Started Multigravity background service.", "✅ Multigravity バックグラウンドサービスを起動しました。", "✅ Multigravity arka plan servisi başlatıldı.", "✅ Đã khởi động dịch vụ nền Multigravity.", "✅ Multigravity 백그라운드 서비스를 시작했습니다.", "✅ Serviço em segundo plano do Multigravity iniciado.", "✅ Фоновый демон Multigravity запущен.", "✅ Daemon de Multigravity iniciado.", "✅ Multigravity-Hintergrunddienst gestartet.", "✅ Service d'arrière-plan Multigravity démarré.", "✅ Layanan latar belakang Multigravity dimulai.", "✅ เริ่มบริการพื้นหลัง Multigravity แล้ว", "✅ Servizio in background di Multigravity avviato.", "✅ Uruchomiono usługę w tle Multigravity.", "✅ تم تشغيل خدمة Multigravity الخلفية.", "✅ Фонову службу Multigravity запущено.", "✅ שירות הרקע של Multigravity הופעל.", "✅ Perkhidmatan latar belakang Multigravity telah dimulakan."))
	case "stop":
		fmt.Println(i18n.T20("⏹️  已停止 Multigravity 后台服务。", "⏹️  已停止 Multigravity 背景服務。", "⏹️  Stopped Multigravity background service.", "⏹️  Multigravity バックグラウンドサービスを停止しました。", "⏹️  Multigravity arka plan servisi durduruldu.", "⏹️  Đã dừng dịch vụ nền Multigravity.", "⏹️  Multigravity 백그라운드 서비스를 중지했습니다.", "⏹️  Serviço em segundo plano do Multigravity parado.", "⏹️  Фоновый демон Multigravity остановлен.", "⏹️  Daemon de Multigravity detenido.", "⏹️  Multigravity-Hintergrunddienst gestoppt.", "⏹️  Service d'arrière-plan Multigravity arrêté.", "⏹️  Layanan latar belakang Multigravity dihentikan.", "⏹️  หยุดบริการพื้นหลัง Multigravity แล้ว", "⏹️  Servizio in background di Multigravity arrestato.", "⏹️  Zatrzymano usługę w tle Multigravity.", "⏹️  تم إيقاف خدمة Multigravity الخلفية.", "⏹️  Фонову службу Multigravity зупинено.", "⏹️  שירות הרקע של Multigravity נעצר.", "⏹️  Perkhidmatan latar belakang Multigravity telah dihentikan."))
	case "restart":
		fmt.Println(i18n.T20("🔄 已重启 Multigravity 后台服务。", "🔄 已重新啟動 Multigravity 背景服務。", "🔄 Restarted Multigravity background service.", "🔄 Multigravity バックグラウンドサービスを再起動しました。", "🔄 Multigravity arka plan servisi yeniden başlatıldı.", "🔄 Đã khởi động lại dịch vụ nền Multigravity.", "🔄 Multigravity 백그라운드 서비스를 재시작했습니다.", "🔄 Serviço em segundo plano do Multigravity reiniciado.", "🔄 Фоновый демон Multigravity перезапущен.", "🔄 Daemon de Multigravity reiniciado.", "🔄 Multigravity-Hintergrunddienst neu gestartet.", "🔄 Service d'arrière-plan Multigravity redémarré.", "🔄 Layanan latar belakang Multigravity dimulai ulang.", "🔄 รีสตาร์ทบริการพื้นหลัง Multigravity แล้ว", "🔄 Servizio in background di Multigravity riavviato.", "🔄 Ponownie uruchomiono usługę w tle Multigravity.", "🔄 تمت إعادة تشغيل خدمة Multigravity الخلفية.", "🔄 Фонову службу Multigravity перезапущено.", "🔄 שירות הרקע של Multigravity הופעל מחדש.", "🔄 Perkhidmatan latar belakang Multigravity telah dimulakan semula."))
	}
}

func runServiceStatus(args []string) {
	if hasHelpArg(args) {
		runServiceHelp()
		return
	}
	fs := flag.NewFlagSet("service status", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = runServiceHelp
	portFlag := fs.Int("port", defaultPort(), i18n.T20("健康检查探测端口", "健康檢查偵測連接埠", "Port for local health probe", "ヘルスチェック用ポート", "Yerel sağlık kontrolü portu", "Cổng kiểm tra sức khỏe cục bộ", "로컬 상태 확인 포트", "Porta para verificação de saúde local", "Порт локальной проверки", "Puerto para comprobación local", "Port für lokalen Health-Check", "Port pour le contrôle d'état local", "Port untuk pemeriksaan kesehatan lokal", "พอร์ตสำหรับตรวจสอบสถานะบนเครื่อง", "Porta per verifica di integrità locale", "Port do lokalnego sprawdzania stanu", "المنفذ لفحص السلامة المحلي", "Порт для локальної перевірки стану", "פורט לבדיקת תקינות מקומית", "Port untuk semakan kesihatan tempatan"))
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(1)
	}

	mgr := newServiceManagerOrExit()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	st, err := mgr.Status(ctx)
	if err != nil {
		printServiceError("status", err)
	}

	healthy, liveVer := service.ProbeHealth(*portFlag)

	fmt.Println()
	fmt.Println(i18n.T20(
		"🛡️  Multigravity (mgy) 后台自启服务状态",
		"🛡️  Multigravity (mgy) 背景自動啟動服務狀態",
		"🛡️  Multigravity (mgy) Background Service Status",
		"🛡️  Multigravity (mgy) バックグラウンドサービス状態",
		"🛡️  Multigravity (mgy) Arka Plan Servis Durumu",
		"🛡️  Trạng thái dịch vụ nền Multigravity (mgy)",
		"🛡️  Multigravity (mgy) 백그라운드 서비스 상태",
		"🛡️  Status do serviço em segundo plano Multigravity (mgy)",
		"🛡️  Статус фонового демона Multigravity (mgy)",
		"🛡️  Estado del daemon de Multigravity (mgy)",
		"🛡️  Multigravity (mgy) Hintergrunddienst-Status",
		"🛡️  État du service d'arrière-plan Multigravity (mgy)",
		"🛡️  Status Layanan Latar Belakang Multigravity (mgy)",
		"🛡️  สถานะบริการพื้นหลัง Multigravity (mgy)",
		"🛡️  Stato del servizio in background Multigravity (mgy)",
		"🛡️  Stan usługi w tle Multigravity (mgy)",
		"🛡️  حالة خدمة Multigravity (mgy) الخلفية",
		"🛡️  Стан фонової служби Multigravity (mgy)",
		"🛡️  מצב שירות הרקע של Multigravity (mgy)",
		"🛡️  Status Perkhidmatan Latar Belakang Multigravity (mgy)",
	))
	fmt.Println("--------------------------------------------------")
	fmt.Printf("  %-14s %s\n", i18n.T20("托管引擎:", "託管引擎:", "Backend:", "バックエンド:", "Altyapı:", "Nền tảng:", "백엔드:", "Backend:", "Движок:", "Motor:", "Backend:", "Moteur :", "Backend:", "แบ็กเอนด์:", "Backend:", "Backend:", "الواجهة الخلفية:", "Рушій:", "תשתית:", "Bahagian belakang:"), st.Backend)
	fmt.Printf("  %-14s %s\n", i18n.T20("服务名称:", "服務名稱:", "Service:", "サービス名:", "Servis:", "Dịch vụ:", "서비스:", "Serviço:", "Демон:", "Daemon:", "Dienst:", "Service :", "Layanan:", "บริการ:", "Servizio:", "Usługa:", "الخدمة:", "Служба:", "שירות:", "Perkhidmatan:"), st.Name)
	if st.Installed {
		fmt.Printf("  %-14s %s\n", i18n.T20("安装状态:", "安裝狀態:", "Installed:", "登録状態:", "Kurulum:", "Cài đặt:", "설치:", "Instalado:", "Установка:", "Instalado:", "Installiert:", "Installé :", "Terpasang:", "ติดตั้งแล้ว:", "Installato:", "Zainstalowano:", "التثبيت:", "Встановлено:", "מותקן:", "Dipasang:"), i18n.T20("✅ 已注册开机自启", "✅ 已註冊開機自動啟動", "✅ Installed (auto-start enabled)", "✅ 登録済み（自動起動有効）", "✅ Kurulu (otomatik başlatma etkin)", "✅ Đã cài (tự khởi động bật)", "✅ 설치됨 (자동 시작 활성)", "✅ Instalado (autoinício ativo)", "✅ Установлен (автозапуск вкл.)", "✅ Instalado (autoinicio activo)", "✅ Installiert (Autostart aktiv)", "✅ Installé (démarrage auto activé)", "✅ Terpasang (mulai otomatis aktif)", "✅ ติดตั้งแล้ว (เปิดเริ่มอัตโนมัติ)", "✅ Installato (avvio automatico attivo)", "✅ Zainstalowano (autostart włączony)", "✅ مثبّتة (التشغيل التلقائي مفعّل)", "✅ Встановлено (автозапуск увімкнено)", "✅ מותקן (הפעלה אוטומטית פעילה)", "✅ Dipasang (mula automatik didayakan)"))
	} else {
		fmt.Printf("  %-14s %s\n", i18n.T20("安装状态:", "安裝狀態:", "Installed:", "登録状態:", "Kurulum:", "Cài đặt:", "설치:", "Instalado:", "Установка:", "Instalado:", "Installiert:", "Installé :", "Terpasang:", "ติดตั้งแล้ว:", "Installato:", "Zainstalowano:", "التثبيت:", "Встановлено:", "מותקן:", "Dipasang:"), i18n.T20("⚪ 未安装", "⚪ 未安裝", "⚪ Not installed", "⚪ 未登録", "⚪ Kurulu değil", "⚪ Chưa cài", "⚪ 미설치", "⚪ Não instalado", "⚪ Не установлен", "⚪ No instalado", "⚪ Nicht installiert", "⚪ Non installé", "⚪ Belum terpasang", "⚪ ยังไม่ติดตั้ง", "⚪ Non installato", "⚪ Niezainstalowano", "⚪ غير مثبّتة", "⚪ Не встановлено", "⚪ לא מותקן", "⚪ Tidak dipasang"))
	}
	if st.Running {
		pidText := ""
		if st.PID > 0 {
			pidText = fmt.Sprintf(" (PID %d)", st.PID)
		}
		fmt.Printf("  %-14s %s%s\n", i18n.T20("运行状态:", "執行狀態:", "Running:", "稼働状態:", "Çalışma:", "Hoạt động:", "실행 상태:", "Execução:", "Состояние:", "Estado:", "Status:", "État :", "Berjalan:", "การทำงาน:", "Stato:", "Działanie:", "التشغيل:", "Стан:", "פועל:", "Berjalan:"), i18n.T20("🟢 运行中", "🟢 執行中", "🟢 Running", "🟢 実行中", "🟢 Çalışıyor", "🟢 Đang chạy", "🟢 실행 중", "🟢 Em execução", "🟢 Запущен", "🟢 En ejecución", "🟢 Läuft", "🟢 En cours", "🟢 Berjalan", "🟢 กำลังทำงาน", "🟢 In esecuzione", "🟢 Działa", "🟢 قيد التشغيل", "🟢 Працює", "🟢 פועל", "🟢 Berjalan"), pidText)
	} else {
		fmt.Printf("  %-14s %s (%s)\n", i18n.T20("运行状态:", "執行狀態:", "Running:", "稼働状態:", "Çalışma:", "Hoạt động:", "실행 상태:", "Execução:", "Состояние:", "Estado:", "Status:", "État :", "Berjalan:", "การทำงาน:", "Stato:", "Działanie:", "التشغيل:", "Стан:", "פועל:", "Berjalan:"), i18n.T20("🔴 未运行", "🔴 未執行", "🔴 Stopped", "🔴 停止中", "🔴 Durduruldu", "🔴 Đã dừng", "🔴 중지됨", "🔴 Parado", "🔴 Остановлен", "🔴 Detenido", "🔴 Gestoppt", "🔴 Arrêté", "🔴 Berhenti", "🔴 หยุดทำงาน", "🔴 Fermo", "🔴 Zatrzymano", "🔴 متوقفة", "🔴 Зупинено", "🔴 נעצר", "🔴 Dihentikan"), st.State)
	}
	if healthy {
		verText := ""
		if liveVer != "" {
			verText = " v" + strings.TrimPrefix(liveVer, "v")
		}
		fmt.Printf("  %-14s %s (127.0.0.1:%d%s)\n", i18n.T20("网关探活:", "閘道探活:", "Gateway:", "ゲートウェイ:", "Gateway:", "Gateway:", "게이트웨이:", "Gateway:", "Шлюз:", "Gateway:", "Gateway:", "Passerelle :", "Gateway:", "เกตเวย์:", "Gateway:", "Brama:", "البوابة:", "Шлюз:", "שער:", "Get laluan:"), i18n.T20("🟢 在线", "🟢 線上", "🟢 Healthy", "🟢 正常", "🟢 Sağlıklı", "🟢 Hoạt động tốt", "🟢 정상", "🟢 Saudável", "🟢 В сети", "🟢 Activo", "🟢 Erreichbar", "🟢 Opérationnelle", "🟢 Sehat", "🟢 ปกติ", "🟢 Operativo", "🟢 Sprawne", "🟢 سليمة", "🟢 Справний", "🟢 תקין", "🟢 Sihat"), *portFlag, verText)
	} else {
		fmt.Printf("  %-14s %s (127.0.0.1:%d)\n", i18n.T20("网关探活:", "閘道探活:", "Gateway:", "ゲートウェイ:", "Gateway:", "Gateway:", "게이트웨이:", "Gateway:", "Шлюз:", "Gateway:", "Gateway:", "Passerelle :", "Gateway:", "เกตเวย์:", "Gateway:", "Brama:", "البوابة:", "Шлюз:", "שער:", "Get laluan:"), i18n.T20("⚪ 未响应", "⚪ 未回應", "⚪ Unreachable", "⚪ 未応答", "⚪ Ulaşılamıyor", "⚪ Không phản hồi", "⚪ 응답 없음", "⚪ Inacessível", "⚪ Недоступен", "⚪ Sin respuesta", "⚪ Nicht erreichbar", "⚪ Injoignable", "⚪ Tidak terjangkau", "⚪ ไม่ตอบสนอง", "⚪ Irraggiungibile", "⚪ Nieosiągalna", "⚪ غير قابلة للوصول", "⚪ Недоступний", "⚪ לא נגיש", "⚪ Tidak dapat dicapai"), *portFlag)
	}
	urlInfo := resolveCurrentGatewayAccessURLs(*portFlag)
	if pubURL, isPortal := urlInfo.PrimaryPublicURL(); pubURL != "" {
		suffix := ""
		if isPortal {
			suffix = i18n.T20(
				" (PC 桌面 / 手机 PWA)",
				" (PC 桌面 / 手機 PWA)",
				" (PC Desktop & Mobile PWA)",
				" (PC / スマホ PWA)",
				" (PC Masaüstü / Mobil PWA)",
				" (PC Desktop / Mobile PWA)",
				" (PC 데스크톱 / 모바일 PWA)",
				" (PC Desktop / Mobile PWA)",
				" (Desktop / Mobile PWA)",
				" (Desktop / PWA móvil)",
				" (Desktop / Mobile PWA)",
				" (Desktop / PWA mobile)",
				" (Desktop / PWA Seluler)",
				" (Desktop / PWA มือถือ)",
				" (PC Desktop / PWA mobile)",
				" (PC Desktop / mobilna PWA)",
				" (سطح المكتب وPWA للجوال)",
				" (ПК Desktop і мобільний PWA)",
				" (דסקטופ ו-PWA לנייד)",
				" (Desktop PC & PWA Mudah Alih)",
			)
		}
		fmt.Printf("  %-14s %s%s\n", i18n.T20("网页入口:", "網頁入口:", "Web URL:", "Web URL:", "Web URL:", "URL Web:", "웹 주소:", "URL Web:", "Веб-URL:", "URL web:", "Web-URL:", "URL Web :", "URL Web:", "ลิงก์เว็บ:", "URL Web:", "URL Web:", "رابط الويب:", "Веб-URL:", "כתובת אינטרנט:", "URL Web:"), pubURL, suffix)
	}
	if urlInfo.LANURL != "" {
		fmt.Printf("  %-14s %s\n", i18n.T20("局域网络:", "區域網路:", "LAN URL:", "LAN URL:", "Yerel Ağ:", "Mạng LAN:", "LAN 주소:", "URL LAN:", "LAN-адрес:", "URL LAN:", "LAN-URL:", "URL LAN :", "URL LAN:", "URL LAN:", "URL LAN:", "URL LAN:", "رابط LAN:", "LAN URL:", "כתובת LAN:", "URL LAN:"), urlInfo.LANURL)
	}
	if st.Detail != "" {
		fmt.Printf("  %-14s %s\n", i18n.T20("策略详情:", "原則詳情:", "Policy:", "設定詳細:", "Politika:", "Chính sách:", "정책:", "Política:", "Политика:", "Política:", "Richtlinie:", "Politique :", "Kebijakan:", "นโยบาย:", "Criterio:", "Polityka:", "السياسة:", "Політика:", "מדיניות:", "Dasar:"), st.Detail)
	}
	if st.BinaryPath != "" {
		fmt.Printf("  %-14s %s\n", i18n.T20("执行程序:", "執行程式:", "Binary:", "バイナリ:", "İkili dosya:", "Tệp chạy:", "실행 파일:", "Binário:", "Бинарник:", "Binario:", "Binärdatei:", "Binaire :", "Biner:", "ไบนารี:", "Binario:", "Plik binarny:", "الملف التنفيذي:", "Виконуваний файл:", "קובץ הפעלה:", "Binari:"), st.BinaryPath)
	}
	fmt.Printf("  %-14s %s\n", i18n.T20("配置位置:", "設定位置:", "Config:", "設定先:", "Yapılandırma:", "Cấu hình:", "설정:", "Config:", "Конфиг:", "Config:", "Konfig:", "Config :", "Konfig:", "ไฟล์ตั้งค่า:", "Config:", "Konfiguracja:", "الإعدادات:", "Конфігурація:", "תצורה:", "Konfigurasi:"), st.ConfigPath)
	fmt.Printf("  %-14s %s\n", i18n.T20("日志文件:", "日誌檔案:", "Log file:", "ログファイル:", "Günlük:", "Tệp log:", "로그 파일:", "Arquivo log:", "Лог-файл:", "Log:", "Logdatei:", "Journal :", "File log:", "ไฟล์บันทึก:", "File di log:", "Plik logu:", "ملف السجل:", "Файл журналу:", "קובץ יומן:", "Fail log:"), st.LogPath)
	fmt.Println("--------------------------------------------------")
	if !st.Installed {
		if runtime.GOOS == "windows" {
			fmt.Println(i18n.T20(
				"💡 提示: 执行 `mgy service install` 即可免管理员开启无黑框后台自启（如需开机登录前 S4U 提前接管，请以管理员身份运行）。",
				"💡 提示: 執行 `mgy service install` 即可免管理員開啟無黑框背景自動啟動（如需開機登入前 S4U 提前接管，請以管理員身分執行）。",
				"💡 Tip: Run `mgy service install` to enable headless auto-start without Admin rights (run as Administrator for pre-logon S4U startup).",
				"💡 ヒント: 管理者権限なしで `mgy service install` を実行できます（ログオン前 S4U 起動には管理者実行が必要です）。",
				"💡 İpucu: Yönetici izni olmadan sessiz otomatik başlatmayı açmak için `mgy service install` çalıştırın (oturum öncesi S4U için Yönetici olarak çalıştırın).",
				"💡 Mẹo: Chạy `mgy service install` để bật tự khởi động ngầm không cần Admin (chạy với quyền Admin cho S4U trước đăng nhập).",
				"💡 팁: 관리자 권한 없이 `mgy service install`로 무창 자동 시작을 활성화할 수 있습니다 (로그온 전 S4U는 관리자 실행 필요).",
				"💡 Dica: Execute `mgy service install` para autoinício silencioso sem Admin (execute como Admin para S4U antes do logon).",
				"💡 Совет: выполните `mgy service install` для фонового автозапуска без прав администратора (для S4U до входа запустите от администратора).",
				"💡 Consejo: ejecuta `mgy service install` para inicio automático en segundo plano sin administrador (ejecuta como administrador para S4U).",
				"💡 Tipp: Führe `mgy service install` für lautlosen Autostart ohne Adminrechte aus (für S4U vor der Anmeldung als Admin starten).",
				"💡 Astuce : exécutez `mgy service install` pour un démarrage silencieux sans droits admin (en admin pour S4U avant connexion).",
				"💡 Tip: Jalankan `mgy service install` untuk mulai otomatis tanpa jendela dan tanpa hak Admin (jalankan sebagai Admin untuk S4U pra-masuk).",
				"💡 เคล็ดลับ: รัน `mgy service install` เพื่อเปิดเริ่มอัตโนมัติแบบไร้หน้าต่างโดยไม่ต้องใช้สิทธิ์แอดมิน (รันแบบแอดมินสำหรับ S4U ก่อนล็อกอิน)",
				"💡 Suggerimento: esegui `mgy service install` per attivare l'avvio automatico silenzioso senza privilegi di amministratore (esegui come amministratore per S4U pre-accesso).",
				"💡 Wskazówka: uruchom `mgy service install`, aby włączyć cichy autostart bez praw administratora (uruchom jako administrator dla S4U przed logowaniem).",
				"💡 تلميح: نفّذ `mgy service install` لتفعيل التشغيل التلقائي الخلفي بدون صلاحيات المسؤول (أو شغّله كمسؤول للتشغيل قبل تسجيل الدخول عبر S4U).",
				"💡 Підказка: виконайте `mgy service install`, щоб увімкнути тихий автозапуск без прав адміністратора (запустіть від імені адміністратора для S4U до входу).",
				"💡 טיפ: הריצו `mgy service install` להפעלת עלייה אוטומטית שקטה ללא הרשאות מנהל (הריצו כמנהל להפעלת S4U לפני כניסה).",
				"💡 Petua: Jalankan `mgy service install` untuk mendayakan mula automatik tanpa tetingkap tanpa hak Pentadbir (jalankan sebagai Pentadbir untuk permulaan S4U sebelum log masuk).",
			))
		} else {
			fmt.Println(i18n.T20(
				"💡 提示: 执行 `mgy service install` 即可注册开机自动接管后台守护服务。",
				"💡 提示: 執行 `mgy service install` 即可註冊開機自動接管背景守護服務。",
				"💡 Tip: Run `mgy service install` to register the native auto-start background daemon.",
				"💡 ヒント: `mgy service install` で自動起動バックグラウンドサービスを登録できます。",
				"💡 İpucu: Yerel otomatik başlayan arka plan servisini kaydetmek için `mgy service install` çalıştırın.",
				"💡 Mẹo: Chạy `mgy service install` để đăng ký dịch vụ nền tự khởi động gốc.",
				"💡 팁: `mgy service install`로 자동 시작 백그라운드 데몬을 등록하세요.",
				"💡 Dica: Execute `mgy service install` para registrar o daemon nativo de autoinício.",
				"💡 Совет: выполните `mgy service install`, чтобы зарегистрировать нативный фоновый демон с автозапуском.",
				"💡 Consejo: ejecuta `mgy service install` para registrar el daemon nativo de inicio automático.",
				"💡 Tipp: Führe `mgy service install` aus, um den nativen Autostart-Hintergrund-Daemon zu registrieren.",
				"💡 Astuce : exécutez `mgy service install` pour enregistrer le service d'arrière-plan natif.",
				"💡 Tip: Jalankan `mgy service install` untuk mendaftarkan layanan latar belakang otomatis asli.",
				"💡 เคล็ดลับ: รัน `mgy service install` เพื่อลงทะเบียนบริการพื้นหลังแบบเริ่มอัตโนมัติของระบบ",
				"💡 Suggerimento: esegui `mgy service install` per registrare il daemon nativo con avvio automatico.",
				"💡 Wskazówka: uruchom `mgy service install`, aby zarejestrować natywną usługę w tle z autostartem.",
				"💡 تلميح: نفّذ `mgy service install` لتسجيل خدمة الخلفية الأصلية للتشغيل التلقائي.",
				"💡 Підказка: виконайте `mgy service install`, щоб зареєструвати системну фонову службу з автозапуском.",
				"💡 טיפ: הריצו `mgy service install` כדי לרשום את שירות הרקע המובנה עם הפעלה אוטומטית.",
				"💡 Petua: Jalankan `mgy service install` untuk mendaftarkan perkhidmatan latar belakang mula automatik natif.",
			))
		}
	}
	fmt.Println()
}

func runServiceLogs(args []string) {
	if hasHelpArg(args) {
		runServiceHelp()
		return
	}
	fs := flag.NewFlagSet("service logs", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = runServiceHelp

	linesFlag := fs.Int("n", 80, i18n.T20("显示末尾日志行数", "顯示末尾日誌行數", "Number of trailing log lines to show", "表示する末尾ログ行数", "Gösterilecek son günlük satır sayısı", "Số dòng nhật ký cuối cần hiển thị", "표시할 끝 로그 줄 수", "Número de linhas finais de log a exibir", "Число последних строк лога", "Número de líneas finales del log", "Anzahl der letzten Logzeilen", "Nombre de dernières lignes de journal à afficher", "Jumlah baris log terakhir yang ditampilkan", "จำนวนบรรทัดท้ายสุดของบันทึกที่จะแสดง", "Numero di righe finali di log da mostrare", "Liczba ostatnich wierszy logu do wyświetlenia", "عدد أسطر السجل الأخيرة للعرض", "Кількість останніх рядків журналу для показу", "מספר שורות היומן האחרונות להצגה", "Bilangan baris log terakhir untuk dipaparkan"))
	followFlag := fs.Bool("f", false, i18n.T20("持续实时跟踪日志输出 (Ctrl+C 退出)", "持續即時追蹤日誌輸出 (Ctrl+C 結束)", "Follow live log output (Ctrl+C to exit)", "ログ出力をリアルタイム追従 (Ctrl+C で終了)", "Canlı günlük çıktısını takip et (çıkmak için Ctrl+C)", "Theo dõi log trực tiếp (Ctrl+C để thoát)", "실시간 로그 추적 (Ctrl+C로 종료)", "Acompanhar log ao vivo (Ctrl+C para sair)", "Отслеживать лог в реальном времени (Ctrl+C — выход)", "Seguir el log en vivo (Ctrl+C para salir)", "Log live verfolgen (Ctrl+C zum Beenden)", "Suivre les journaux en direct (Ctrl+C pour quitter)", "Ikuti log secara langsung (Ctrl+C untuk keluar)", "ติดตามบันทึกแบบเรียลไทม์ (กด Ctrl+C เพื่อออก)", "Segui i log in tempo reale (Ctrl+C per uscire)", "Śledź logi na żywo (Ctrl+C, aby wyjść)", "متابعة مخرجات السجل المباشرة (Ctrl+C للخروج)", "Стежити за журналом у реальному часі (Ctrl+C для виходу)", "מעקב אחר פלט היומן בזמן אמת (Ctrl+C ליציאה)", "Ikuti output log secara langsung (Ctrl+C untuk keluar)"))
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(1)
	}

	mgr := newServiceManagerOrExit()
	logPath := mgr.LogPath()
	if _, err := os.Stat(logPath); os.IsNotExist(err) {
		fmt.Fprint(os.Stderr, i18n.Sprintf20(
			"ℹ️  尚未找到服务日志文件: %s\n   请先启动后台服务（mgy service install / start）。\n",
			"ℹ️  尚未找到服務日誌檔案: %s\n   請先啟動背景服務（mgy service install / start）。\n",
			"ℹ️  Service log file not found yet: %s\n   Start the background service first (mgy service install / start).\n",
			"ℹ️  サービスログファイルがまだありません: %s\n   先にサービスを起動してください (mgy service install / start)。\n",
			"ℹ️  Servis günlük dosyası henüz bulunamadı: %s\n   Önce arka plan servisini başlatın (mgy service install / start).\n",
			"ℹ️  Chưa tìm thấy tệp log dịch vụ: %s\n   Hãy khởi động dịch vụ nền trước (mgy service install / start).\n",
			"ℹ️  서비스 로그 파일을 아직 찾을 수 없습니다: %s\n   먼저 백그라운드 서비스를 시작하세요 (mgy service install / start).\n",
			"ℹ️  Arquivo de log do serviço ainda não encontrado: %s\n   Inicie o serviço primeiro (mgy service install / start).\n",
			"ℹ️  Лог-файл демона ещё не найден: %s\n   Сначала запустите фоновый демон (mgy service install / start).\n",
			"ℹ️  Aún no se encontró el archivo de log del daemon: %s\n   Inicia el daemon primero (mgy service install / start).\n",
			"ℹ️  Dienst-Logdatei noch nicht gefunden: %s\n   Starte zuerst den Hintergrunddienst (mgy service install / start).\n",
			"ℹ️  Fichier journal du service introuvable : %s\n   Démarrez d'abord le service d'arrière-plan (mgy service install / start).\n",
			"ℹ️  File log layanan belum ditemukan: %s\n   Mulai layanan latar belakang terlebih dahulu (mgy service install / start).\n",
			"ℹ️  ยังไม่พบไฟล์บันทึกของบริการ: %s\n   กรุณาเริ่มบริการพื้นหลังก่อน (mgy service install / start)\n",
			"ℹ️  File di log del servizio non ancora trovato: %s\n   Avvia prima il servizio in background (mgy service install / start).\n",
			"ℹ️  Nie znaleziono jeszcze pliku logu usługi: %s\n   Najpierw uruchom usługę w tle (mgy service install / start).\n",
			"ℹ️  لم يتم العثور على ملف سجل الخدمة بعد: %s\n   شغّل الخدمة الخلفية أولاً (mgy service install / start).\n",
			"ℹ️  Файл журналу служби ще не знайдено: %s\n   Спочатку запустіть фонову службу (mgy service install / start).\n",
			"ℹ️  קובץ יומן השירות עדיין לא נמצא: %s\n   הפעילו תחילה את שירות הרקע (mgy service install / start).\n",
			"ℹ️  Fail log perkhidmatan belum ditemui lagi: %s\n   Mulakan perkhidmatan latar belakang dahulu (mgy service install / start).\n",
			logPath,
		))
		return
	}

	if *followFlag {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := service.FollowLogs(ctx, logPath, *linesFlag, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "❌ %v\n", err)
			os.Exit(1)
		}
		return
	}

	lines, err := service.TailLogs(logPath, *linesFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
	for _, line := range lines {
		fmt.Println(line)
	}
}

func waitForGatewayHealth(port int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ok, _ := service.ProbeHealth(port); ok {
			return true
		}
		time.Sleep(300 * time.Millisecond)
	}
	return false
}

func hasHelpArg(args []string) bool {
	for _, a := range args {
		switch strings.ToLower(strings.TrimSpace(a)) {
		case "-h", "--help", "help":
			return true
		}
	}
	return false
}

func runServiceHelp() {
	if i18n.IsZh() {
		fmt.Print(`🛡️  Multigravity (mgy) - 开机自动接管与后台守护服务管理

支持平台原生托管引擎:
  • Windows: 任务计划程序 / HKCU Run (普通用户免管理员自动降级无黑框登录自启；管理员默认 S4U 开机自启 + 崩溃自动拉起)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist，RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service，Restart=always)

用法:
  mgy service [子命令] [参数]

子命令:
  install [参数]    安装并立即启动开机自动接管后台服务 (别名: enable)
  uninstall         停止并彻底移除开机自启服务 (别名: remove / disable)
  start             启动已安装的后台服务
  stop              停止后台服务
  restart           重启后台服务 (更新 mgy 或修改 .env 后推荐使用)
  status            查看后台服务注册与实时探活状态 (默认子命令)
  logs [-n 80] [-f] 查看后台服务日志 (-f 实时跟踪)
  help              显示此帮助信息

install 可选参数:
  -mode <run|hub|node>  运行模式 (默认: run)
  -port <端口号>        固定监听端口 (默认留空动态读取 ~/.multigravity/.env)
  -host <主机/IP>       固定监听地址 (默认留空动态读取 .env)
  -ipv6                 启用 IPv4/IPv6 双栈监听 (默认动态读取 .env)
  -headless             无头 Hub 模式 (仅 -mode hub)
  -name <名称>          Hub / Node 显示名称
  -hub <URL>            Node 模式目标 Hub 地址
  -no-discovery         关闭局域网 UDP 自动发现
  -logon-only           仅 Windows：改为登录后静默启动 (Interactive + conhost --headless)
  -no-start             仅注册开机自启，不立即启动
  -binary <路径>        指定自定义 mgy 可执行文件路径

示例:
  mgy service install                      # 一键注册并启动常规后台网关
  mgy service install -mode hub -headless  # 在服务器/NAS 上注册无头 Hub 守护
  mgy service status                       # 查看守护与探活状态
  mgy service logs -f                      # 实时查看后台日志
  mgy service restart                      # 升级后重启后台服务
  mgy service uninstall                    # 取消开机自动接管
`)
	} else if i18n.IsZhHant() {
		fmt.Print(`🛡️  Multigravity (mgy) - 開機自動接管與背景守護服務管理

支援平台原生託管引擎:
  • Windows: 工作排程器 / HKCU Run (一般使用者免管理員自動降級無黑框登入自啟；管理員預設 S4U 開機自啟 + 異常自動重啟)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist，RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service，Restart=always)

用法:
  mgy service [子指令] [參數]

子指令:
  install [參數]    安裝並立即啟動開機自動接管背景服務 (別名: enable)
  uninstall         停止並徹底移除開機自動啟動服務 (別名: remove / disable)
  start             啟動已安裝的背景服務
  stop              停止背景服務
  restart           重新啟動背景服務 (更新 mgy 或修改 .env 後推薦使用)
  status            檢視背景服務註冊與即時探活狀態 (預設子指令)
  logs [-n 80] [-f] 檢視背景服務日誌 (-f 即時追蹤)
  help              顯示此說明資訊

install 可選參數:
  -mode <run|hub|node>  執行模式 (預設: run)
  -port <連接埠>        固定監聽連接埠 (預設留空動態讀取 ~/.multigravity/.env)
  -host <主機/IP>       固定監聽位址 (預設留空動態讀取 .env)
  -ipv6                 啟用 IPv4/IPv6 雙堆疊監聽 (預設動態讀取 .env)
  -headless             無頭 Hub 模式 (僅 -mode hub)
  -name <名稱>          Hub / Node 顯示名稱
  -hub <URL>            Node 模式目標 Hub 位址
  -no-discovery         關閉區域網路 UDP 自動探索
  -logon-only           僅 Windows：改為登入後靜默啟動 (Interactive + conhost --headless)
  -no-start             僅註冊開機自動啟動，不立即啟動
  -binary <路徑>        指定自訂 mgy 執行檔路徑

範例:
  mgy service install                      # 一鍵註冊並啟動常規背景閘道
  mgy service install -mode hub -headless  # 在伺服器/NAS 上註冊無頭 Hub 守護服務
  mgy service status                       # 檢視守護與探活狀態
  mgy service logs -f                      # 即時檢視背景日誌
  mgy service restart                      # 升級後重新啟動背景服務
  mgy service uninstall                    # 取消開機自動接管
`)
	} else if i18n.IsJa() {
		fmt.Print(`🛡️  Multigravity (mgy) - 自動起動バックグラウンドサービス管理

対応ネイティブバックエンド:
  • Windows: タスク スケジューラ / HKCU Run (一般ユーザーは管理者不要でヘッドレス自動起動；管理者は既定 S4U + 障害時自動再起動)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

使い方:
  mgy service [サブコマンド] [オプション]

サブコマンド:
  install [オプション]  自動起動サービスを登録して起動 (別名: enable)
  uninstall             自動起動サービスを停止・削除 (別名: remove / disable)
  start                 サービスを起動
  stop                  サービスを停止
  restart               サービスを再起動 (アップデートや .env 変更後に推奨)
  status                サービス状態とヘルスチェックを表示 (デフォルト)
  logs [-n 80] [-f]     サービスログを表示 (-f でリアルタイム追従)
  help                  このヘルプを表示

install オプション:
  -mode <run|hub|node>  動作モード (デフォルト: run)
  -port <番号>          待受ポートを固定 (既定では .env から動的読込)
  -host <ホスト/IP>     バインド先を固定 (既定では .env から動的読込)
  -ipv6                 IPv4/IPv6 デュアルスタック待受を有効化 (既定では .env から動的読込)
  -headless             ヘッドレス Hub モード (-mode hub 用)
  -name <名前>          Hub / Node 表示名
  -hub <URL>            Node モード接続先 Hub URL
  -no-discovery         LAN UDP 自動検出を無効化
  -logon-only           Windows 専用: ログオン時ヘッドレス起動 (Interactive) に切替
  -no-start             登録のみ行い即時起動しない
  -binary <パス>        任意の mgy バイナリを指定
`)
	} else if i18n.IsTr() {
		fmt.Print(`🛡️  Multigravity (mgy) - Yerel Otomatik Başlayan Arka Plan Servis Yöneticisi

Yerel işletim sistemi altyapıları:
  • Windows: Görev Zamanlayıcı / HKCU Run (standart kullanıcılar için yönetici izinsiz sessiz başlangıç; yönetici için S4U önyükleme + oturum açılışı)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

Kullanım:
  mgy service [alt-komut] [bayraklar]

Alt Komutlar:
  install [bayraklar]  Otomatik başlayan arka plan servisini kaydet ve başlat (takma ad: enable)
  uninstall            Arka plan servisini durdur ve kaldır (takma adlar: remove, disable)
  start                Kurulu arka plan servisini başlat
  stop                 Arka plan servisini durdur
  restart              Arka plan servisini yeniden başlat (güncelleme veya .env düzenlemesi sonrası önerilir)
  status               Servis kaydını ve canlı sağlık durumunu göster (varsayılan)
  logs [-n 80] [-f]    Servis günlüklerini göster (canlı takip için -f)
  help                 Bu yardım mesajını göster

Install Bayrakları:
  -mode <run|hub|node>  Gateway modu (varsayılan: run)
  -port <numara>        Sabit dinleme portu (varsayılan: ~/.multigravity/.env dosyasından dinamik yüklenir)
  -host <ana-bilgisayar/IP> Sabit bağlanma adresi (varsayılan: .env dosyasından dinamik yüklenir)
  -ipv6                 IPv4/IPv6 çift yığın dinlemeyi etkinleştir (varsayılan: .env dosyasından dinamik yüklenir)
  -headless             Headless Hub modu (-mode hub ile)
  -name <ad>            Hub veya Node görünen adı
  -hub <URL>            Hedef Hub URL'si (-mode node ile)
  -no-discovery         Yerel ağ UDP otomatik keşfini kapat
  -logon-only           Yalnızca Windows: oturum açılışında sessiz çalıştır (Interactive + conhost --headless)
  -no-start             Hemen başlatmadan yalnızca kaydet
  -binary <yol>         mgy çalıştırılabilir dosya yolunu geçersiz kıl

Örnekler:
  mgy service install
  mgy service install -mode hub -headless
  mgy service status
  mgy service logs -f
  mgy service restart
  mgy service uninstall
`)
	} else if i18n.IsVi() {
		fmt.Print(`🛡️  Multigravity (mgy) - Trình quản lý dịch vụ nền tự khởi động gốc

Hệ thống nền tảng gốc:
  • Windows: Task Scheduler / HKCU Run (tự khởi động ẩn khi đăng nhập không cần quyền Admin; S4U khi có quyền Admin)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

Cách dùng:
  mgy service [lệnh-con] [tùy-chọn]

Lệnh con:
  install [tùy-chọn] Đăng ký và khởi chạy dịch vụ nền tự khởi động (bí danh: enable)
  uninstall          Dừng và gỡ bỏ dịch vụ nền (bí danh: remove, disable)
  start              Khởi chạy dịch vụ nền đã cài đặt
  stop               Dừng dịch vụ nền
  restart            Khởi động lại dịch vụ nền (khuyên dùng sau khi cập nhật hoặc sửa .env)
  status             Hiển thị trạng thái đăng ký và kiểm tra hoạt động (mặc định)
  logs [-n 80] [-f]  Xem nhật ký dịch vụ (-f để theo dõi trực tiếp)
  help               Hiển thị thông tin trợ giúp này
`)
	} else if i18n.IsKo() {
		fmt.Print(`🛡️  Multigravity (mgy) - 네이티브 자동 시작 백그라운드 서비스 관리

네이티브 OS 백엔드:
  • Windows: 작업 스케줄러 / HKCU Run (일반 사용자는 관리자 권한 없이 백그라운드 로그인 자동 시작; 관리자 권한 시 S4U 부팅+로그인)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

사용법:
  mgy service [하위 명령] [플래그]

하위 명령:
  install [플래그]  자동 시작 백그라운드 서비스 등록 및 시작 (별칭: enable)
  uninstall         백그라운드 서비스 중지 및 제거 (별칭: remove, disable)
  start             설치된 백그라운드 서비스 시작
  stop              백그라운드 서비스 중지
  restart           백그라운드 서비스 재시작 (업데이트 또는 .env 수정 후 권장)
  status            서비스 등록 및 실시간 상태 표시 (기본값)
  logs [-n 80] [-f] 서비스 로그 표시 (-f로 실시간 추적)
  help              이 도움말 표시
`)
	} else if i18n.IsPtBR() {
		fmt.Print(`🛡️  Multigravity (mgy) - Gerenciador de serviço nativo em segundo plano

Backends nativos do sistema:
  • Windows: Agendador de Tarefas / HKCU Run (início silencioso no logon sem admin; S4U com privilégios de admin)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

Uso:
  mgy service [subcomando] [opções]

Subcomandos:
  install [opções]  Registrar e iniciar o serviço de inicialização automática (alias: enable)
  uninstall         Parar e remover o serviço em segundo plano (aliases: remove, disable)
  start             Iniciar o serviço instalado
  stop              Parar o serviço em segundo plano
  restart           Reiniciar o serviço (recomendado após atualizações ou edições no .env)
  status            Exibir registro e status em tempo real do serviço (padrão)
  logs [-n 80] [-f] Exibir logs do serviço (-f para acompanhar ao vivo)
  help              Exibir esta mensagem de ajuda
`)
	} else if i18n.IsRu() {
		fmt.Print(`🛡️  Multigravity (mgy) — Управление фоновым демоном с автозапуском

Нативные системные движки:
  • Windows: Планировщик заданий / HKCU Run (фоновый запуск при входе без прав администратора; S4U с правами администратора)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

Использование:
  mgy service [подкоманда] [флаги]

Подкоманды:
  install [флаги]   Установить и запустить фоновый демон с автозапуском (псевдоним: enable)
  uninstall         Остановить и удалить фоновый демон (псевдонимы: remove, disable)
  start             Запустить установленный демон
  stop              Остановить демон
  restart           Перезапустить демон (рекомендуется после обновления или правки .env)
  status            Показать статус регистрации и проверки шлюза (по умолчанию)
  logs [-n 80] [-f] Показать логи демона (-f — следить в реальном времени)
  help              Показать эту справку
`)
	} else if i18n.IsEs() {
		fmt.Print(`🛡️  Multigravity (mgy) - Gestión de daemon en segundo plano

Motores nativos del sistema:
  • Windows: Programador de tareas / HKCU Run (inicio silencioso sin administrador; S4U con permisos elevados)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

Uso:
  mgy service [subcomando] [opciones]

Subcomandos:
  install [opciones] Registrar e iniciar el daemon de inicio automático (alias: enable)
  uninstall          Detener y eliminar el daemon (alias: remove, disable)
  start              Iniciar el daemon instalado
  stop               Detener el daemon
  restart            Reiniciar el daemon (recomendado tras actualizar o editar .env)
  status             Mostrar registro y estado en vivo del Gateway (predeterminado)
  logs [-n 80] [-f]  Mostrar logs del daemon (-f para seguir en vivo)
  help               Mostrar esta ayuda
`)
	} else if i18n.IsDe() {
		fmt.Print(`🛡️  Multigravity (mgy) – Nativer Autostart-Hintergrunddienst

Native Betriebssystem-Backends:
  • Windows: Aufgabenplanung / HKCU Run (lautloser Start bei Anmeldung ohne Admin; S4U mit Adminrechten)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

Verwendung:
  mgy service [Unterbefehl] [Flags]

Unterbefehle:
  install [Flags]   Autostart-Hintergrunddienst registrieren und starten (Alias: enable)
  uninstall         Hintergrunddienst stoppen und entfernen (Aliase: remove, disable)
  start             Installierten Dienst starten
  stop              Dienst stoppen
  restart           Dienst neu starten (empfohlen nach Updates oder .env-Änderungen)
  status            Registrierung und Live-Status anzeigen (Standard)
  logs [-n 80] [-f] Dienst-Logs anzeigen (-f zum Live-Verfolgen)
  help              Diese Hilfe anzeigen
`)
	} else if i18n.IsFr() {
		fmt.Print(`🛡️  Multigravity (mgy) - Gestionnaire de service d'arrière-plan natif

Moteurs natifs du système :
  • Windows : Planificateur de tâches / HKCU Run (démarrage silencieux sans droits admin ; S4U avec droits admin)
  • macOS :   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux :   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

Utilisation :
  mgy service [sous-commande] [options]

Sous-commandes :
  install [options] Enregistrer et démarrer le service automatique (alias : enable)
  uninstall         Arrêter et supprimer le service (alias : remove, disable)
  start             Démarrer le service installé
  stop              Arrêter le service
  restart           Redémarrer le service (recommandé après mise à jour ou modification de .env)
  status            Afficher l'état d'enregistrement et la santé en direct (par défaut)
  logs [-n 80] [-f] Afficher les journaux du service (-f pour suivre en direct)
  help              Afficher cette aide
`)
	} else if i18n.IsId() {
		fmt.Print(`🛡️  Multigravity (mgy) - Pengelola Layanan Latar Belakang Otomatis Asli

Backend OS asli:
  • Windows: Task Scheduler / HKCU Run (mulai otomatis senyap tanpa hak Admin; S4U dengan hak Admin)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

Penggunaan:
  mgy service [subperintah] [opsi]

Subperintah:
  install [opsi]    Daftarkan dan mulai layanan latar belakang otomatis (alias: enable)
  uninstall         Hentikan dan hapus layanan latar belakang (alias: remove, disable)
  start             Mulai layanan latar belakang yang terpasang
  stop              Hentikan layanan latar belakang
  restart           Mulai ulang layanan latar belakang (disarankan setelah pembaruan atau ubah .env)
  status            Tampilkan registrasi layanan dan status kesehatan langsung (bawaan)
  logs [-n 80] [-f] Tampilkan log layanan (-f untuk mengikuti secara langsung)
  help              Tampilkan pesan bantuan ini
`)
	} else if i18n.IsTh() {
		fmt.Print(`🛡️  Multigravity (mgy) - ตัวจัดการบริการพื้นหลังเริ่มอัตโนมัติของระบบ

แบ็กเอนด์ระบบปฏิบัติการ:
  • Windows: Task Scheduler / HKCU Run (เริ่มอัตโนมัติแบบไร้หน้าต่างโดยไม่ต้องใช้สิทธิ์แอดมิน; S4U เมื่อมีสิทธิ์แอดมิน)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

วิธีใช้งาน:
  mgy service [คำสั่งย่อย] [แฟล็ก]

คำสั่งย่อย:
  install [แฟล็ก]   ลงทะเบียนและเริ่มบริการพื้นหลังอัตโนมัติ (ชื่อย่อ: enable)
  uninstall         หยุดและลบบริการพื้นหลัง (ชื่อย่อ: remove, disable)
  start             เริ่มบริการพื้นหลังที่ติดตั้งไว้
  stop              หยุดบริการพื้นหลัง
  restart           รีสตาร์ทบริการพื้นหลัง (แนะนำหลังอัปเดตหรือแก้ไข .env)
  status            แสดงสถานะการลงทะเบียนและการทำงานจริง (ค่าเริ่มต้น)
  logs [-n 80] [-f] แสดงบันทึกของบริการ (-f เพื่อติดตามแบบเรียลไทม์)
  help              แสดงข้อความช่วยเหลือนี้
`)
	} else if i18n.IsIt() {
		fmt.Print(`🛡️  Multigravity (mgy) - Gestore nativo del servizio in background con avvio automatico

Backend nativi del sistema operativo:
  • Windows: Utilità di pianificazione / HKCU Run (avvio silenzioso all'accesso senza privilegi admin; S4U con privilegi admin)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

Uso:
  mgy service [sottocomando] [flag]

Sottocomandi:
  install [flag]    Registra e avvia il servizio in background con avvio automatico (alias: enable)
  uninstall         Arresta e rimuovi il servizio in background (alias: remove, disable)
  start             Avvia il servizio in background installato
  stop              Arresta il servizio in background
  restart           Riavvia il servizio in background (consigliato dopo aggiornamenti o modifiche a .env)
  status            Mostra la registrazione e lo stato in tempo reale (predefinito)
  logs [-n 80] [-f] Mostra i log del servizio (-f per seguire in tempo reale)
  help              Mostra questo messaggio di aiuto
`)
	} else if i18n.IsPl() {
		fmt.Print(`🛡️  Multigravity (mgy) - Natywny menedżer usługi w tle z autostartem

Natywne backendy systemowe:
  • Windows: Harmonogram zadań / HKCU Run (cichy start przy logowaniu bez praw admina; S4U z prawami admina)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

Użycie:
  mgy service [podpolecenie] [flagi]

Podpolecenia:
  install [flagi]   Zarejestruj i uruchom usługę w tle z autostartem (alias: enable)
  uninstall         Zatrzymaj i usuń usługę w tle (aliasy: remove, disable)
  start             Uruchom zainstalowaną usługę w tle
  stop              Zatrzymaj usługę w tle
  restart           Uruchom ponownie usługę w tle (zalecane po aktualizacji lub edycji .env)
  status            Pokaż rejestrację usługi i stan działania na żywo (domyślnie)
  logs [-n 80] [-f] Pokaż logi usługi (-f śledzenie na żywo)
  help              Wyświetl tę pomoc
`)
	} else if i18n.IsAr() {
		fmt.Print(`🛡️  Multigravity (mgy) - مدير خدمة الخلفية الأصلية مع التشغيل التلقائي

الواجهات الخلفية الأصلية للنظام:
  • Windows: Task Scheduler / HKCU Run (تشغيل صامت عند تسجيل الدخول دون صلاحيات مسؤول؛ S4U عند الترقية)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

الاستخدام:
  mgy service [أمر فرعي] [خيارات]

الأوامر الفرعية:
  install [خيارات]  تسجيل وتشغيل خدمة الخلفية مع البدء التلقائي (بديل: enable)
  uninstall         إيقاف وإزالة خدمة الخلفية (بدائل: remove, disable)
  start             تشغيل خدمة الخلفية المثبّتة
  stop              إيقاف خدمة الخلفية
  restart           إعادة تشغيل خدمة الخلفية (موصى به بعد التحديثات أو تعديل .env)
  status            عرض تسجيل الخدمة وحالة التشغيل المباشرة (افتراضي)
  logs [-n 80] [-f] عرض سجلات الخدمة (-f للمتابعة المباشرة)
  help              عرض رسالة المساعدة هذه
`)
	} else if i18n.IsUk() {
		fmt.Print(`🛡️  Multigravity (mgy) — Системний менеджер фонової служби з автозапуском

Нативні системні рушії:
  • Windows: Планувальник завдань / HKCU Run (тихий запуск під час входу без прав адміністратора; S4U з правами адміністратора)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

Використання:
  mgy service [підкоманда] [параметри]

Підкоманди:
  install [параметри] Зареєструвати й запустити фонову службу з автозапуском (псевдонім: enable)
  uninstall           Зупинити й видалити фонову службу (псевдоніми: remove, disable)
  start               Запустити встановлену фонову службу
  stop                Зупинити фонову службу
  restart             Перезапустити фонову службу (рекомендовано після оновлення або змін у .env)
  status              Показати реєстрацію служби та поточний стан (за замовчуванням)
  logs [-n 80] [-f]   Показати журнал служби (-f — стежити в реальному часі)
  help                Показати цю довідку
`)
	} else if i18n.IsHe() {
		fmt.Print(`🛡️  Multigravity (mgy) — מנהל שירות רקע מובנה עם הפעלה אוטומטית

תשתיות מערכת מובנות:
  • Windows: מתזמן המשימות / HKCU Run (הפעלה שקטה בכניסה ללא הרשאות מנהל; S4U עם הרשאות מנהל)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

שימוש:
  mgy service [פקודת משנה] [דגלים]

פקודות משנה:
  install [דגלים]   רישום והפעלה של שירות הרקע עם הפעלה אוטומטית (כינוי: enable)
  uninstall         עצירה והסרה של שירות הרקע (כינויים: remove, disable)
  start             הפעלת שירות הרקע המותקן
  stop              עצירת שירות הרקע
  restart           הפעלה מחדש של שירות הרקע (מומלץ לאחר עדכונים או עריכת .env)
  status            הצגת רישום השירות ומצב התקינות בזמן אמת (ברירת מחדל)
  logs [-n 80] [-f] הצגת יומני השירות (-f למעקב בזמן אמת)
  help              הצגת הודעת עזרה זו
`)
	} else if i18n.IsMs() {
		fmt.Print(`🛡️  Multigravity (mgy) — Pengurus Perkhidmatan Latar Belakang Mula Automatik Natif

Bahagian belakang OS natif:
  • Windows: Task Scheduler / HKCU Run (mula automatik senyap semasa log masuk tanpa hak Pentadbir; S4U dengan hak Pentadbir)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

Penggunaan:
  mgy service [subperintah] [pilihan]

Subperintah:
  install [pilihan] Daftar dan mulakan perkhidmatan latar belakang mula automatik (alias: enable)
  uninstall         Hentikan dan nyahpasang perkhidmatan latar belakang (alias: remove, disable)
  start             Mulakan perkhidmatan latar belakang yang dipasang
  stop              Hentikan perkhidmatan latar belakang
  restart           Mulakan semula perkhidmatan latar belakang (disyorkan selepas kemas kini atau suntingan .env)
  status            Papar pendaftaran perkhidmatan dan status kesihatan langsung (lalai)
  logs [-n 80] [-f] Papar log perkhidmatan (-f untuk mengikuti secara langsung)
  help              Papar mesej bantuan ini
`)
	} else {
		fmt.Print(`🛡️  Multigravity (mgy) - Native Auto-Start Background Service Manager

Native OS backends:
  • Windows: Task Scheduler / HKCU Run (zero-admin headless logon fallback for standard users; S4U boot+logon when elevated)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

Usage:
  mgy service [subcommand] [flags]

Subcommands:
  install [flags]   Register and start the auto-start background service (alias: enable)
  uninstall         Stop and remove the background service (aliases: remove, disable)
  start             Start the installed background service
  stop              Stop the background service
  restart           Restart the background service (recommended after updates or .env edits)
  status            Show service registration and live health status (default)
  logs [-n 80] [-f] Show service logs (-f to follow live)
  help              Show this help message

Install Flags:
  -mode <run|hub|node>  Gateway mode (default: run)
  -port <number>        Fixed listen port (default: dynamically loaded from ~/.multigravity/.env)
  -host <host/IP>       Fixed bind host (default: dynamically loaded from .env)
  -ipv6                 Enable IPv4/IPv6 dual-stack listening (default: dynamically loaded from .env)
  -headless             Headless Hub mode (with -mode hub)
  -name <name>          Hub or Node display name
  -hub <URL>            Target Hub URL (with -mode node)
  -no-discovery         Disable LAN UDP auto-discovery
  -logon-only           Windows only: run silently on user logon (Interactive + conhost --headless)
  -no-start             Register without starting immediately
  -binary <path>        Override path to mgy executable

Examples:
  mgy service install
  mgy service install -mode hub -headless
  mgy service status
  mgy service logs -f
  mgy service restart
  mgy service uninstall
`)
	}
}
