package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
)

var (
	postSwitchRescanMaxWait  = 8 * time.Second
	postSwitchRescanInterval = 300 * time.Millisecond
)

// rescanInspectorAfterSwitch resets scan backoff and retries ForceScan up to maxWait until
// the newly restarted language_server is discovered and healthy, returning immediately on the
// first healthy hit. This prevents post-switch FinalizeAccountSwitch from running against
// activePort == 0 when Antigravity needs a few extra seconds to finish binding HTTPS.
func rescanInspectorAfterSwitch(ctx context.Context, insp inspector.UpstreamDiscoverer, maxWait, pollInterval time.Duration) *inspector.InstanceInfo {
	if isNilUpstreamDiscoverer(insp) {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if maxWait <= 0 {
		maxWait = 8 * time.Second
	}
	if pollInterval <= 0 {
		pollInterval = 300 * time.Millisecond
	}
	deadline := time.Now().Add(maxWait)
	for {
		if br, ok := insp.(inspector.BackoffResetter); ok {
			br.ResetBackoff()
		}
		var info *inspector.InstanceInfo
		if fs, ok := insp.(inspector.ForceScanner); ok {
			info = fs.ForceScan()
		} else {
			info = insp.Scan()
		}
		if info != nil && info.IsHealthy && info.Port > 0 {
			return info
		}
		if cur := insp.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
			return cur
		}
		if time.Now().After(deadline) {
			return nil
		}
		wait := pollInterval
		if rem := time.Until(deadline); rem < wait {
			wait = rem
		}
		if wait <= 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
	}
}

// syncDualCLIProxyAfterSwitch clears scan backoff, triggers an immediate rescan, and synchronizes
// caches on the sibling CLI proxy in -dual mode using the same AccountEpoch.
func syncDualCLIProxyAfterSwitch(ctx context.Context, cliProxy *proxy.Proxy, cliInsp inspector.UpstreamDiscoverer, email string, epoch uint64, reason string) {
	if !isNilUpstreamDiscoverer(cliInsp) {
		if br, ok := cliInsp.(inspector.BackoffResetter); ok {
			br.ResetBackoff()
		}
		if fs, ok := cliInsp.(inspector.ForceScanner); ok {
			fs.ForceScan()
		} else {
			cliInsp.Scan()
		}
	}
	if cliProxy != nil {
		cliProxy.SyncSiblingAccountSwitch(ctx, email, epoch, reason)
	}
}

// classifyCockpitSwitchError maps an internal SwitchAccount failure into a safe HTTP status,
// machine-readable code, and localized user-facing message without leaking local paths, tokens,
// or unmasked account emails.
func classifyCockpitSwitchError(uiLang string, err error) (status int, code string, message string) {
	switch {
	case errors.Is(err, cockpit.ErrSwitchProfileIsolated):
		return http.StatusConflict, "COCKPIT_PROFILE_ISOLATED", i18n.T20For(
			uiLang,
			"当前处于独立分身模式，不支持远程切号；请直接在该分身的 Antigravity 窗口中登录或切换账号",
			"目前處於獨立分身模式，不支援遠端切換帳號；請直接在該分身的 Antigravity 視窗中登入或切換帳號",
			"Account switching is disabled in isolated profile mode. Sign in or switch accounts directly inside that profile's Antigravity window.",
			"独立プロファイルモードではリモートアカウント切替に対応していません。該当プロファイルの Antigravity ウィンドウ内で直接ログインまたは切り替えてください。",
			"Yalıtılmış profil modunda uzaktan hesap değiştirme devre dışıdır. Hesabınızı doğrudan o profilin Antigravity penceresinden değiştirin.",
			"Chế độ hồ sơ độc lập không hỗ trợ chuyển tài khoản từ xa. Hãy đăng nhập hoặc chuyển tài khoản trực tiếp trong cửa sổ Antigravity của hồ sơ đó.",
			"독립 프로필 모드에서는 원격 계정 전환을 지원하지 않습니다. 해당 프로필의 Antigravity 창에서 직접 로그인하거나 계정을 전환해 주세요.",
			"A troca remota de conta está desativada no modo de perfil isolado. Faça login ou troque de conta diretamente na janela do Antigravity desse perfil.",
			"Удалённое переключение аккаунтов отключено в режиме изолированного профиля. Войдите или переключите аккаунт прямо в окне Antigravity этого профиля.",
			"El cambio remoto de cuenta está desactivado en el modo de perfil aislado. Inicia sesión o cambia de cuenta directamente en la ventana de Antigravity de ese perfil.",
			"Der Remote-Kontowechsel ist im isolierten Profilmodus deaktiviert. Melde dich direkt im Antigravity-Fenster dieses Profils an oder wechsle dort das Konto.",
			"Le changement de compte à distance est désactivé en mode profil isolé. Connectez-vous ou changez de compte directement dans la fenêtre Antigravity de ce profil.",
			"Peralihan akun jarak jauh dinonaktifkan dalam mode profil terisolasi. Masuk atau ganti akun langsung di jendela Antigravity profil tersebut.",
			"ปิดใช้งานการสลับบัญชีระยะไกลในโหมดโปรไฟล์แยกอิสระ กรุณาลงชื่อเข้าใช้หรือสลับบัญชีโดยตรงในหน้าต่าง Antigravity ของโปรไฟล์นั้น",
			"Il cambio account da remoto è disabilitato in modalità profilo isolato. Accedi o cambia account direttamente nella finestra Antigravity di quel profilo.",
			"Zdalne przełączanie konta jest wyłączone w trybie izolowanego profilu. Zaloguj się lub przełącz konto bezpośrednio w oknie Antigravity tego profilu.",
			"تم تعطيل تبديل الحساب في وضع الملف الشخصي المعزول. سجّل الدخول أو بدّل الحساب مباشرة داخل نافذة Antigravity الخاصة بهذا الملف الشخصي.",
			"Віддалене перемикання облікового запису вимкнено в режимі ізольованого профілю. Увійдіть або перемкніть обліковий запис безпосередньо у вікні Antigravity цього профілю.",
			"החלפת חשבון מרחוק מושבתת במצב פרופיל מבודד. היכנס או החלף חשבון ישירות בתוך חלון Antigravity של אותו פרופיל.",
			"Penukaran akaun jarak jauh dinyahdayakan dalam mod profil terasing. Log masuk atau tukar akaun secara terus di dalam tetingkap Antigravity profil tersebut.",
		)

	case errors.Is(err, cockpit.ErrAccountBackendDisabled):
		return http.StatusConflict, "ACCOUNT_BACKEND_DISABLED", i18n.T20For(
			uiLang,
			"多账号切号联动已在网关端解绑停用（MGY_ACCOUNT_BACKEND=none）；如需重新启用，请在宿主机运行 mgy cockpit",
			"多帳號切號聯動已在閘道端解綁停用（MGY_ACCOUNT_BACKEND=none）；如需重新啟用，請在主機執行 mgy cockpit",
			"Multi-account integration is disabled on the gateway (MGY_ACCOUNT_BACKEND=none). Run `mgy cockpit` on the host to reconnect it.",
			"マルチアカウント連携はゲートウェイで無効化されています（MGY_ACCOUNT_BACKEND=none）。再有効化するにはホストで `mgy cockpit` を実行してください。",
			"Çoklu hesap entegrasyonu ağ geçidinde devre dışı (MGY_ACCOUNT_BACKEND=none). Yeniden bağlamak için ana bilgisayarda `mgy cockpit` çalıştırın.",
			"Tích hợp đa tài khoản đã tắt trên gateway (MGY_ACCOUNT_BACKEND=none). Chạy `mgy cockpit` trên máy chủ để kết nối lại.",
			"게이트웨이에서 다중 계정 연동이 비활성화되어 있습니다 (MGY_ACCOUNT_BACKEND=none). 다시 연결하려면 호스트에서 `mgy cockpit`을 실행하세요.",
			"A integração de múltiplas contas está desativada no gateway (MGY_ACCOUNT_BACKEND=none). Execute `mgy cockpit` no host para reconectar.",
			"Интеграция мультиаккаунтов отключена на шлюзе (MGY_ACCOUNT_BACKEND=none). Выполните `mgy cockpit` на хосте, чтобы подключить снова.",
			"La integración multicuenta está desactivada en la pasarela (MGY_ACCOUNT_BACKEND=none). Ejecuta `mgy cockpit` en el host para reconectarla.",
			"Die Multi-Konto-Integration ist am Gateway deaktiviert (MGY_ACCOUNT_BACKEND=none). Führe `mgy cockpit` auf dem Host aus, um sie wieder zu verbinden.",
			"L'intégration multi-comptes est désactivée sur la passerelle (MGY_ACCOUNT_BACKEND=none). Exécutez `mgy cockpit` sur l'hôte pour la reconnecter.",
			"Integrasi multi-akun dinonaktifkan di gateway (MGY_ACCOUNT_BACKEND=none). Jalankan `mgy cockpit` di host untuk menghubungkan kembali.",
			"การเชื่อมต่อหลายบัญชีถูกปิดใช้งานบนเกตเวย์แล้ว (MGY_ACCOUNT_BACKEND=none) เรียกใช้ `mgy cockpit` บนเครื่องโฮสต์เพื่อเชื่อมต่ออีกครั้ง",
			"L'integrazione multi-account è disabilitata sul gateway (MGY_ACCOUNT_BACKEND=none). Esegui `mgy cockpit` sull'host per ricollegarla.",
			"Integracja wielu kont jest wyłączona w bramie (MGY_ACCOUNT_BACKEND=none). Uruchom `mgy cockpit` na hoście, aby ją ponownie połączyć.",
			"تم تعطيل تكامل الحسابات المتعددة على البوابة (MGY_ACCOUNT_BACKEND=none). شغّل `mgy cockpit` على المضيف لإعادة الربط.",
			"Інтеграцію кількох облікових записів вимкнено на шлюзі (MGY_ACCOUNT_BACKEND=none). Запустіть `mgy cockpit` на хості, щоб підключити знову.",
			"שילוב ריבוי החשבונות מושבת בשער (MGY_ACCOUNT_BACKEND=none). הפעל `mgy cockpit` במחשב המארח כדי לחבר מחדש.",
			"Integrasi berbilang akaun dinyahdayakan pada get laluan (MGY_ACCOUNT_BACKEND=none). Jalankan `mgy cockpit` pada hos untuk menyambung semula.",
		)

	case errors.Is(err, cockpit.ErrAntigravityStillRunning):
		return http.StatusConflict, "DESKTOP_STILL_RUNNING", i18n.T20For(
			uiLang,
			"电脑端 Antigravity 进程未能退出，请先在电脑上完全退出 Antigravity（并检查是否以管理员权限运行）后重试",
			"電腦端 Antigravity 行程未能結束，請先在電腦上完全結束 Antigravity（並檢查是否以系統管理員權限執行）後重試",
			"Antigravity on your computer did not exit. Fully quit Antigravity on your computer (and check if it is running as Administrator) before retrying.",
			"PC 側の Antigravity プロセスを終了できませんでした。PC で Antigravity を完全に終了し（管理者権限で実行されていないか確認して）再試行してください。",
			"Bilgisayarınızdaki Antigravity işlemi kapatılamadı. Tekrar denemeden önce Antigravity'den tamamen çıkın (Yönetici olarak çalışmadığını kontrol edin).",
			"Không thể thoát tiến trình Antigravity trên máy tính. Hãy thoát hoàn toàn Antigravity (và kiểm tra xem có đang chạy với quyền Quản trị viên không) rồi thử lại.",
			"컴퓨터의 Antigravity 프로세스를 종료하지 못했습니다. Antigravity를 완전히 종료하고(관리자 권한 실행 여부 확인) 다시 시도해 주세요.",
			"Não foi possível encerrar o Antigravity no computador. Feche totalmente o Antigravity (e verifique se está rodando como Administrador) antes de tentar novamente.",
			"Не удалось завершить процесс Antigravity на компьютере. Полностью закройте Antigravity (и проверьте, не запущен ли он от имени администратора) и повторите попытку.",
			"Antigravity no se cerró en tu equipo. Cierra por completo Antigravity (y comprueba si se ejecuta como administrador) antes de reintentar.",
			"Antigravity konnte auf deinem Computer nicht beendet werden. Beende Antigravity vollständig (und prüfe, ob es als Administrator läuft) und versuche es erneut.",
			"Antigravity ne s'est pas fermé sur votre ordinateur. Quittez complètement Antigravity (et vérifiez s'il s'exécute en tant qu'administrateur) avant de réessayer.",
			"Antigravity di komputer Anda tidak tertutup. Tutup sepenuhnya Antigravity di komputer (dan periksa apakah dijalankan sebagai Administrator) sebelum mencoba lagi.",
			"Antigravity บนคอมพิวเตอร์ของคุณยังไม่ปิดตัวลง กรุณาปิด Antigravity ให้สมบูรณ์ (และตรวจสอบว่าไม่ได้รันในสิทธิ์ผู้ดูแลระบบ) แล้วลองอีกครั้ง",
			"Antigravity sul computer non si è chiuso. Esci completamente da Antigravity sul computer (e verifica se è in esecuzione come amministratore) prima di riprovare.",
			"Antigravity na komputerze nie zamknęło się. Zamknij całkowicie Antigravity na komputerze (i sprawdź, czy nie działa jako administrator), a następnie spróbuj ponownie.",
			"لم يخرج تطبيق Antigravity على حاسوبك. أغلق Antigravity بالكامل على حاسوبك (وتحقق مما إذا كان يعمل بصلاحيات المسؤول) ثم أعد المحاولة.",
			"Antigravity на вашому комп'ютері не завершив роботу. Повністю закрийте Antigravity на комп'ютері (і перевірте, чи не запущено його від імені адміністратора), а потім повторіть спробу.",
			"Antigravity במחשב שלך לא נסגר. צא לחלוטין מ-Antigravity במחשב (ובדוק אם הוא פועל כמנהל מערכת) לפני שתנסה שוב.",
			"Antigravity pada komputer anda tidak ditutup. Keluar sepenuhnya daripada Antigravity pada komputer anda (dan semak sama ada ia berjalan sebagai Pentadbir) sebelum mencuba lagi.",
		)

	case errors.Is(err, inspector.ErrDesktopNonInteractiveSession):
		return http.StatusConflict, "NON_INTERACTIVE_SESSION", i18n.T20For(
			uiLang,
			"Windows 后台服务当前处于非交互会话（Session 0），无法自动重启桌面端；请改用 mgy service install -logon-only 或在电脑上手动重启 Antigravity",
			"Windows 背景服務目前處於非互動工作階段（Session 0），無法自動重啟桌面端；請改用 mgy service install -logon-only 或在電腦上手動重啟 Antigravity",
			"The Windows background service is running in a non-interactive session (Session 0) and cannot relaunch desktop windows. Reinstall with `mgy service install -logon-only` or restart Antigravity manually on your computer.",
			"Windows バックグラウンドサービスが非対話セッション（Session 0）で動作しているため自動で再起動できません。`mgy service install -logon-only` で再設定するか、PC で手動再起動してください。",
			"Windows arka plan hizmeti etkileşimsiz oturumda (Session 0) çalıştığından masaüstünü yeniden başlatamıyor. `mgy service install -logon-only` ile yeniden kurun veya Antigravity'yi bilgisayarda manuel olarak yeniden başlatın.",
			"Dịch vụ nền Windows đang chạy ở phiên không tương tác (Session 0) nên không thể tự khởi động lại cửa sổ desktop. Hãy cài lại bằng `mgy service install -logon-only` hoặc tự khởi động lại Antigravity trên máy tính.",
			"Windows 백그라운드 서비스가 비대화형 세션(Session 0)에서 실행 중이라 데스크톱 앱을 자동으로 다시 시작할 수 없습니다. `mgy service install -logon-only`로 재설치하거나 컴퓨터에서 직접 다시 시작해 주세요.",
			"O serviço em segundo plano do Windows está em sessão não interativa (Session 0) e não pode reiniciar o desktop automaticamente. Reinstale com `mgy service install -logon-only` ou reinicie o Antigravity manualmente.",
			"Фоновая служба Windows работает в неинтерактивной сессии (Session 0) и не может перезапустить настольное окно. Переустановите с `mgy service install -logon-only` или перезапустите Antigravity вручную.",
			"El servicio en segundo plano de Windows se ejecuta en una sesión no interactiva (Session 0) y no puede relanzar ventanas de escritorio. Reinstala con `mgy service install -logon-only` o reinicia Antigravity manualmente.",
			"Der Windows-Hintergrunddienst läuft in einer nicht-interaktiven Sitzung (Session 0) und kann keine Desktop-Fenster neu starten. Mit `mgy service install -logon-only` neu installieren oder Antigravity manuell neu starten.",
			"Le service d'arrière-plan Windows s'exécute dans une session non interactive (Session 0) et ne peut pas relancer l'application de bureau. Réinstallez avec `mgy service install -logon-only` ou redémarrez Antigravity manuellement.",
			"Layanan latar belakang Windows berjalan di sesi non-interaktif (Session 0) dan tidak dapat meluncurkan ulang jendela desktop. Pasang ulang dengan `mgy service install -logon-only` atau mulai ulang Antigravity secara manual di komputer.",
			"บริการพื้นหลังของ Windows กำลังทำงานในเซสชันแบบไม่โต้ตอบ (Session 0) จึงไม่สามารถเปิดหน้าต่างเดสก์ท็อปใหม่ได้อัตโนมัติ กรุณาติดตั้งใหม่ด้วย `mgy service install -logon-only` หรือรีสตาร์ท Antigravity ด้วยตนเองบนคอมพิวเตอร์",
			"Il servizio in background di Windows è in esecuzione in una sessione non interattiva (Session 0) e non può riavviare le finestre desktop. Reinstalla con `mgy service install -logon-only` o riavvia Antigravity manualmente sul computer.",
			"Usługa w tle Windows działa w sesji nieinteraktywnej (Session 0) i nie może ponownie uruchomić okien pulpitu. Zainstaluj ponownie za pomocą `mgy service install -logon-only` lub uruchom ponownie Antigravity ręcznie na komputerze.",
			"تعمل خدمة Windows في الخلفية ضمن جلسة غير تفاعلية (Session 0) ولا يمكنها إعادة تشغيل نوافذ سطح المكتب. أعد التثبيت باستخدام `mgy service install -logon-only` أو أعد تشغيل Antigravity يدوياً على حاسوبك.",
			"Фонова служба Windows працює в неінтерактивному сеансі (Session 0) і не може повторно відкрити вікна застосунку. Перевстановіть службу за допомогою `mgy service install -logon-only` або перезапустіть Antigravity на комп'ютері вручну.",
			"שירות הרקע של Windows פועל בסשן לא אינטראקטיבי (Session 0) ואינו יכול להפעיל מחדש חלונות שולחן עבודה. התקן מחדש באמצעות `mgy service install -logon-only` או הפעל מחדש את Antigravity ידנית במחשב.",
			"Perkhidmatan latar belakang Windows sedang berjalan dalam sesi bukan interaktif (Session 0) dan tidak dapat melancarkan semula tetingkap desktop. Pasang semula dengan `mgy service install -logon-only` atau mulakan semula Antigravity secara manual pada komputer anda.",
		)

	case errors.Is(err, inspector.ErrDesktopGUISessionUnavailable):
		return http.StatusConflict, "GUI_SESSION_UNAVAILABLE", i18n.T20For(
			uiLang,
			"电脑当前缺少可用的图形桌面会话，无法自动重启 Antigravity；请先登录电脑桌面并手动重新打开 Antigravity",
			"電腦目前缺少可用的圖形桌面工作階段，無法自動重啟 Antigravity；請先登入電腦桌面並手動重新開啟 Antigravity",
			"No active graphical desktop session is available to relaunch Antigravity. Sign in on your computer desktop and reopen Antigravity manually.",
			"利用可能なグラフィカルデスクトップセッションがないため自動再起動できません。PC のデスクトップにログインして Antigravity を手動で開き直してください。",
			"Antigravity'yi yeniden başlatmak için etkin bir grafik masaüstü oturumu yok. Bilgisayarınızda masaüstüne giriş yapıp Antigravity'yi manuel olarak açın.",
			"Máy tính không có phiên đồ họa đang hoạt động để tự khởi động lại Antigravity. Hãy đăng nhập màn hình desktop và mở lại Antigravity thủ công.",
			"활성 그래픽 데스크톱 세션이 없어 Antigravity를 자동으로 다시 시작할 수 없습니다. 컴퓨터 데스크톱에 로그인한 뒤 수동으로 다시 열어 주세요.",
			"Não há sessão gráfica ativa para reiniciar o Antigravity automaticamente. Faça login na área de trabalho e reabra o Antigravity manualmente.",
			"Нет активной графической сессии для перезапуска Antigravity. Войдите в рабочий стол на компьютере и откройте Antigravity вручную.",
			"No hay una sesión gráfica activa para relanzar Antigravity. Inicia sesión en el escritorio de tu equipo y vuelve a abrir Antigravity manualmente.",
			"Keine aktive grafische Desktop-Sitzung zum Neustarten von Antigravity verfügbar. Melde dich am Desktop an und öffne Antigravity manuell.",
			"Aucune session graphique de bureau active n'est disponible pour relancer Antigravity. Connectez-vous au bureau de votre ordinateur et rouvrez Antigravity manuellement.",
			"Tidak ada sesi desktop grafis aktif untuk meluncurkan ulang Antigravity. Masuk ke desktop komputer Anda dan buka kembali Antigravity secara manual.",
			"ไม่พบเซสชันเดสก์ท็อปแบบกราฟิกที่ใช้งานอยู่สำหรับเปิด Antigravity ใหม่ กรุณาลงชื่อเข้าใช้หน้าจอเดสก์ท็อปและเปิด Antigravity ด้วยตนเอง",
			"Nessuna sessione desktop grafica attiva disponibile per riavviare Antigravity. Accedi al desktop del computer e riapri Antigravity manualmente.",
			"Brak aktywnej graficznej sesji pulpitu do ponownego uruchomienia Antigravity. Zaloguj się do pulpitu na komputerze i otwórz Antigravity ręcznie.",
			"لا توجد جلسة سطح مكتب رسومية نشطة لإعادة تشغيل Antigravity. سجّل الدخول إلى سطح مكتب حاسوبك وأعد فتح Antigravity يدوياً.",
			"Немає активного графічного сеансу робочого столу для перезапуску Antigravity. Увійдіть у робочий стіл на комп'ютері та відкрийте Antigravity вручну.",
			"אין סשן שולחן עבודה גרפי פעיל להפעלה מחדש של Antigravity. היכנס לשולחן העבודה במחשב ופתח מחדש את Antigravity ידנית.",
			"Tiada sesi desktop grafik aktif tersedia untuk melancarkan semula Antigravity. Log masuk ke desktop komputer anda dan buka semula Antigravity secara manual.",
		)

	case errors.Is(err, inspector.ErrDesktopAppNotFound):
		return http.StatusConflict, "DESKTOP_APP_NOT_FOUND", i18n.T20For(
			uiLang,
			"未在标准目录找到 Antigravity 桌面端，无法自动重启（可在 .env 中设置 MGY_DESKTOP_APP_PATH 指定安装路径，或手动重启桌面端）",
			"未在標準目錄找到 Antigravity 桌面端，無法自動重啟（可在 .env 中設定 MGY_DESKTOP_APP_PATH 指定安裝路徑，或手動重啟桌面端）",
			"Antigravity desktop app was not found in standard install paths (set MGY_DESKTOP_APP_PATH in .env or restart Antigravity manually).",
			"標準のインストール先で Antigravity デスクトップアプリが見つかりませんでした（.env の MGY_DESKTOP_APP_PATH を設定するか手動で再起動してください）。",
			"Antigravity masaüstü uygulaması standart yollarda bulunamadı (.env içinde MGY_DESKTOP_APP_PATH ayarlayın veya manuel olarak yeniden başlatın).",
			"Không tìm thấy Antigravity desktop ở thư mục cài đặt chuẩn (hãy đặt MGY_DESKTOP_APP_PATH trong .env hoặc tự khởi động lại).",
			"표준 설치 경로에서 Antigravity 데스크톱 앱을 찾지 못했습니다(.env에 MGY_DESKTOP_APP_PATH를 설정하거나 수동으로 다시 시작하세요).",
			"Aplicativo desktop Antigravity não encontrado nos caminhos padrão (defina MGY_DESKTOP_APP_PATH no .env ou reinicie manualmente).",
			"Настольное приложение Antigravity не найдено в стандартных путях (укажите MGY_DESKTOP_APP_PATH в .env или перезапустите вручную).",
			"No se encontró la app de escritorio Antigravity en las rutas estándar (define MGY_DESKTOP_APP_PATH en .env o reiníciala manualmente).",
			"Antigravity-Desktop-App wurde in den Standardpfaden nicht gefunden (MGY_DESKTOP_APP_PATH in .env setzen oder manuell neu starten).",
			"L'application de bureau Antigravity est introuvable dans les chemins d'installation standard (définissez MGY_DESKTOP_APP_PATH dans .env ou redémarrez Antigravity manuellement).",
			"Aplikasi desktop Antigravity tidak ditemukan di jalur pemasangan standar (atur MGY_DESKTOP_APP_PATH di .env atau mulai ulang Antigravity secara manual).",
			"ไม่พบแอปเดสก์ท็อป Antigravity ในเส้นทางติดตั้งมาตรฐาน (กำหนด MGY_DESKTOP_APP_PATH ใน .env หรือรีสตาร์ท Antigravity ด้วยตนเอง)",
			"App desktop Antigravity non trovata nei percorsi di installazione standard (imposta MGY_DESKTOP_APP_PATH in .env o riavvia Antigravity manualmente).",
			"Nie znaleziono aplikacji desktopowej Antigravity w standardowych ścieżkach instalacji (ustaw MGY_DESKTOP_APP_PATH w .env lub uruchom ponownie Antigravity ręcznie).",
			"لم يتم العثور على تطبيق سطح المكتب Antigravity في مسارات التثبيت القياسية (اضبط MGY_DESKTOP_APP_PATH في .env أو أعد تشغيل Antigravity يدوياً).",
			"Настільний застосунок Antigravity не знайдено у стандартних шляхах встановлення (вкажіть MGY_DESKTOP_APP_PATH у .env або перезапустіть Antigravity вручну).",
			"אפליקציית שולחן העבודה של Antigravity לא נמצאה בנתיבי ההתקנה הסטנדרטיים (הגדר MGY_DESKTOP_APP_PATH בקובץ .env או הפעל מחדש את Antigravity ידנית).",
			"Apl desktop Antigravity tidak ditemui di laluan pemasangan standard (tetapkan MGY_DESKTOP_APP_PATH dalam .env atau mulakan semula Antigravity secara manual).",
		)

	case errors.Is(err, inspector.ErrDesktopUnsupportedOS):
		return http.StatusConflict, "DESKTOP_UNSUPPORTED_OS", i18n.T20For(
			uiLang,
			"当前宿主机系统暂不支持自动重启 Antigravity 桌面端，请在电脑上手动重启桌面端",
			"目前主機系統暫不支援自動重啟 Antigravity 桌面端，請在電腦上手動重啟桌面端",
			"Automatic desktop relaunch is not supported on this host OS. Please restart Antigravity manually on your computer.",
			"このホスト OS では Antigravity デスクトップの自動再起動に対応していません。PC で手動再起動してください。",
			"Bu işletim sisteminde Antigravity masaüstünü otomatik yeniden başlatma desteklenmiyor. Lütfen bilgisayarda manuel olarak yeniden başlatın.",
			"Hệ điều hành máy chủ chưa hỗ trợ tự động khởi động lại Antigravity desktop. Vui lòng khởi động lại thủ công trên máy tính.",
			"현재 호스트 OS에서는 Antigravity 데스크톱 자동 재시작을 지원하지 않습니다. 컴퓨터에서 직접 다시 시작해 주세요.",
			"A reinicialização automática do desktop não é suportada neste sistema operacional. Reinicie o Antigravity manualmente no computador.",
			"Автоматический перезапуск настольного приложения не поддерживается в этой ОС. Перезапустите Antigravity вручную на компьютере.",
			"El reinicio automático de escritorio no es compatible con este sistema operativo. Reinicia Antigravity manualmente en tu equipo.",
			"Automatischer Desktop-Neustart wird auf diesem Betriebssystem nicht unterstützt. Bitte starte Antigravity manuell auf deinem Computer neu.",
			"Le redémarrage automatique de l'application de bureau n'est pas pris en charge sur ce système d'exploitation. Veuillez redémarrer Antigravity manuellement sur votre ordinateur.",
			"Peluncuran ulang desktop otomatis tidak didukung di OS host ini. Silakan mulai ulang Antigravity secara manual di komputer Anda.",
			"ระบบปฏิบัติการของเครื่องโฮสต์นี้ไม่รองรับการรีสตาร์ทแอปเดสก์ท็อปอัตโนมัติ กรุณารีสตาร์ท Antigravity ด้วยตนเองบนคอมพิวเตอร์",
			"Il riavvio automatico dell'app desktop non è supportato su questo sistema operativo host. Riavvia Antigravity manualmente sul computer.",
			"Automatyczne ponowne uruchamianie aplikacji desktopowej nie jest obsługiwane w tym systemie operacyjnym. Uruchom ponownie Antigravity ręcznie na komputerze.",
			"إعادة التشغيل التلقائي لسطح المكتب غير مدعومة على نظام التشغيل المضيف هذا. يرجى إعادة تشغيل Antigravity يدوياً على حاسوبك.",
			"Автоматичний перезапуск настільного застосунку не підтримується в цій ОС. Будь ласка, перезапустіть Antigravity на комп'ютері вручну.",
			"הפעלה מחדש אוטומטית של אפליקציית שולחן העבודה אינה נתמכת במערכת הפעלה זו. אנא הפעל מחדש את Antigravity ידנית במחשב.",
			"Pelancaran semula desktop automatik tidak disokong pada OS hos ini. Sila mulakan semula Antigravity secara manual pada komputer anda.",
		)

	case errors.Is(err, cockpit.ErrSwitchVerificationMismatch):
		return http.StatusConflict, "ACCOUNT_VERIFY_MISMATCH", i18n.T20For(
			uiLang,
			"重启后桌面端仍停留在原账号，请先在电脑上完全退出 Antigravity 及后台进程后再试",
			"重啟後桌面端仍停留在原帳號，請先在電腦上完全結束 Antigravity 及背景行程後再試",
			"After relaunch, Antigravity is still signed in to the previous account. Fully quit Antigravity and any background processes on your computer, then retry.",
			"再起動後もデスクトップが元のアカウントのままになっています。PC 側の Antigravity とバックグラウンドプロセスを完全に終了してから再試行してください。",
			"Yeniden başlatma sonrasında Antigravity hâlâ önceki hesapta oturum açık. Bilgisayarınızdaki Antigravity ve arka plan işlemlerini tamamen kapatıp tekrar deneyin.",
			"Sau khi khởi động lại, Antigravity vẫn đang đăng nhập tài khoản cũ. Hãy thoát hoàn toàn Antigravity và tiến trình nền trên máy tính rồi thử lại.",
			"재시작 후에도 데스크톱이 이전 계정으로 남아 있습니다. 컴퓨터에서 Antigravity와 백그라운드 프로세스를 완전히 종료한 뒤 다시 시도해 주세요.",
			"Após reiniciar, o Antigravity continua conectado à conta anterior. Encerre totalmente o Antigravity e os processos em segundo plano no computador e tente novamente.",
			"После перезапуска Antigravity всё ещё использует прежний аккаунт. Полностью закройте Antigravity и его фоновые процессы на компьютере, затем повторите.",
			"Tras reiniciar, Antigravity sigue conectado a la cuenta anterior. Cierra por completo Antigravity y los procesos en segundo plano en tu equipo y reintenta.",
			"Nach dem Neustart ist Antigravity noch beim vorherigen Konto angemeldet. Beende Antigravity und alle Hintergrundprozesse vollständig und versuche es erneut.",
			"Après le redémarrage, Antigravity reste connecté au compte précédent. Quittez complètement Antigravity et tous ses processus d'arrière-plan sur votre ordinateur, puis réessayez.",
			"Setelah dimulai ulang, Antigravity masih masuk ke akun sebelumnya. Tutup sepenuhnya Antigravity beserta proses latar belakangnya di komputer, lalu coba lagi.",
			"หลังรีสตาร์ทแล้ว Antigravity ยังคงลงชื่อเข้าใช้บัญชีเดิม กรุณาปิด Antigravity และโปรเซสพื้นหลังทั้งหมดบนคอมพิวเตอร์ให้สนิทแล้วลองอีกครั้ง",
			"Dopo il riavvio, Antigravity risulta ancora connesso all'account precedente. Esci completamente da Antigravity e da tutti i suoi processi in background sul computer, poi riprova.",
			"Po ponownym uruchomieniu Antigravity jest nadal zalogowane na poprzednie konto. Zamknij całkowicie Antigravity oraz wszystkie procesy w tle na komputerze, a następnie spróbuj ponownie.",
			"بعد إعادة التشغيل، لا يزال Antigravity مسجلاً الدخول بالحساب السابق. أغلق Antigravity وأي عمليات خلفية بالكامل على حاسوبك ثم أعد المحاولة.",
			"Після перезапуску Antigravity усе ще використовує попередній обліковий запис. Повністю закрийте Antigravity та всі фонові процеси на комп'ютері, а потім повторіть спробу.",
			"לאחר ההפעלה מחדש, Antigravity עדיין מחובר לחשבון הקודם. צא לחלוטין מ-Antigravity ומכל תהליכי הרקע במחשב שלך, ואז נסה שוב.",
			"Selepas dilancarkan semula, Antigravity masih log masuk ke akaun sebelumnya. Keluar sepenuhnya daripada Antigravity dan semua proses latar belakang pada komputer anda, kemudian cuba lagi.",
		)

	case errors.Is(err, cockpit.ErrSwitchReauthRequired):
		backendName := cockpit.ActiveAccountBackendDisplayName()
		return http.StatusConflict, "ACCOUNT_REAUTH_REQUIRED", strings.ReplaceAll(i18n.T20For(
			uiLang,
			"切号重启后电脑端 Antigravity 停留在登录页，需要在电脑上确认登录（或在 Cockpit Tools 中重新授权该账号）后重试",
			"切號重啟後電腦端 Antigravity 停留在登入頁，需要在電腦上確認登入（或在 Cockpit Tools 中重新授權該帳號）後重試",
			"Antigravity opened on the sign-in screen after switching accounts. Sign in on your computer (or re-authorize this account in Cockpit Tools) and retry.",
			"アカウント切替後の再起動で Antigravity がログイン画面のままになっています。PC でサインインを確認するか、Cockpit Tools で該当アカウントを再認証してから再試行してください。",
			"Hesap değiştirme sonrasında Antigravity oturum açma ekranında kaldı. Bilgisayarınızda oturum açmayı onaylayın (veya bu hesabı Cockpit Tools içinde yeniden yetkilendirin) ve tekrar deneyin.",
			"Sau khi chuyển tài khoản, Antigravity dừng ở màn hình đăng nhập. Hãy xác nhận đăng nhập trên máy tính (hoặc cấp quyền lại cho tài khoản này trong Cockpit Tools) rồi thử lại.",
			"계정 전환 후 재시작된 Antigravity가 로그인 화면에 머물러 있습니다. 컴퓨터에서 로그인을 완료하거나 Cockpit Tools에서 해당 계정을 다시 인증한 뒤 재시도해 주세요.",
			"O Antigravity abriu na tela de login após a troca de conta. Confirme o login no computador (ou reautorize esta conta no Cockpit Tools) e tente novamente.",
			"После переключения аккаунта Antigravity открылся на экране входа. Подтвердите вход на компьютере (или повторно авторизуйте этот аккаунт в Cockpit Tools) и повторите попытку.",
			"Antigravity se abrió en la pantalla de inicio de sesión tras cambiar de cuenta. Inicia sesión en tu equipo (o vuelve a autorizar esta cuenta en Cockpit Tools) y reintenta.",
			"Antigravity wurde nach dem Kontowechsel auf dem Anmeldebildschirm geöffnet. Melde dich auf deinem Computer an (oder autorisiere das Konto in Cockpit Tools erneut) und versuche es wieder.",
			"Antigravity s'est ouvert sur l'écran de connexion après le changement de compte. Connectez-vous sur votre ordinateur (ou réautorisez ce compte dans Cockpit Tools) puis réessayez.",
			"Antigravity terbuka di layar masuk setelah beralih akun. Konfirmasi masuk di komputer Anda (atau otorisasi ulang akun ini di Cockpit Tools) lalu coba lagi.",
			"Antigravity เปิดขึ้นที่หน้าลงชื่อเข้าใช้หลังจากสลับบัญชี กรุณายืนยันการลงชื่อเข้าใช้บนคอมพิวเตอร์ของคุณ (หรืออนุญาตบัญชีนี้ใหม่ใน Cockpit Tools) แล้วลองอีกครั้ง",
			"Antigravity si è aperto nella schermata di accesso dopo il cambio account. Conferma l'accesso sul computer (o riautorizza questo account in Cockpit Tools) e riprova.",
			"Po przełączeniu konta Antigravity otworzyło się na ekranie logowania. Potwierdź logowanie na komputerze (lub ponownie autoryzuj to konto w Cockpit Tools) i spróbuj ponownie.",
			"فُتح Antigravity على شاشة تسجيل الدخول بعد تبديل الحساب. سجّل الدخول على حاسوبك (أو أعد تفويض هذا الحساب في Cockpit Tools) ثم أعد المحاولة.",
			"Після перемикання облікового запису Antigravity відкрився на екрані входу. Підтвердьте вхід на комп'ютері (або повторно авторизуйте цей обліковий запис у Cockpit Tools) і повторіть спробу.",
			"Antigravity נפתח במסך ההתחברות לאחר החלפת החשבון. התחבר במחשב שלך (או אשר מחדש חשבון זה ב-Cockpit Tools) ונסה שוב.",
			"Antigravity dibuka pada skrin log masuk selepas menukar akaun. Sahkan log masuk pada komputer anda (atau beri kebenaran semula untuk akaun ini dalam Cockpit Tools) kemudian cuba lagi.",
		), "Cockpit Tools", backendName)

	case errors.Is(err, cockpit.ErrSwitchKeychainWriteFailed):
		return http.StatusInternalServerError, "KEYCHAIN_WRITE_FAILED", i18n.T20For(
			uiLang,
			"写入系统凭据库（Keychain / Windows 凭据管理器）失败，请确认电脑已解锁且网关具备当前用户权限后重试",
			"寫入系統憑證庫（Keychain / Windows 憑證管理員）失敗，請確認電腦已解鎖且閘道具備目前使用者權限後重試",
			"Failed to update the system credential store (Keychain / Windows Credential Manager). Ensure your computer is unlocked and retry.",
			"システム資格情報ストア（Keychain / Windows 資格情報マネージャー）の更新に失敗しました。PC のロック解除と権限を確認して再試行してください。",
			"Sistem kimlik bilgisi deposu (Keychain / Windows Kimlik Bilgisi Yöneticisi) güncellenemedi. Bilgisayarın kilidinin açık olduğunu doğrulayıp tekrar deneyin.",
			"Không thể ghi vào kho thông tin xác thực hệ thống (Keychain / Windows Credential Manager). Hãy đảm bảo máy tính đã mở khóa rồi thử lại.",
			"시스템 자격 증명 저장소(Keychain / Windows 자격 증명 관리자) 업데이트에 실패했습니다. 컴퓨터 잠금 해제 상태를 확인한 뒤 다시 시도해 주세요.",
			"Falha ao gravar no cofre de credenciais do sistema (Keychain / Gerenciador de Credenciais do Windows). Verifique se o computador está desbloqueado e tente novamente.",
			"Не удалось обновить системное хранилище учётных данных (Keychain / Диспетчер учётных данных Windows). Убедитесь, что компьютер разблокирован, и повторите.",
			"No se pudo actualizar el almacén de credenciales del sistema (Keychain / Administrador de credenciales de Windows). Asegúrate de que el equipo esté desbloqueado y reintenta.",
			"System-Anmeldeinformationsspeicher (Keychain / Windows-Anmeldeinformationsverwaltung) konnte nicht aktualisiert werden. Prüfe, ob der Computer entsperrt ist, und versuche es erneut.",
			"Impossible de mettre à jour le trousseau système (Keychain / Gestionnaire d'identifiants Windows). Assurez-vous que votre ordinateur est déverrouillé et réessayez.",
			"Gagal memperbarui penyimpanan kredensial sistem (Keychain / Windows Credential Manager). Pastikan komputer Anda tidak terkunci lalu coba lagi.",
			"อัปเดตคลังข้อมูลรับรองของระบบ (Keychain / Windows Credential Manager) ไม่สำเร็จ กรุณาตรวจสอบว่าคอมพิวเตอร์ปลดล็อกอยู่แล้วลองอีกครั้ง",
			"Impossibile aggiornare l'archivio credenziali di sistema (Keychain / Gestione credenziali di Windows). Assicurati che il computer sia sbloccato e riprova.",
			"Nie udało się zaktualizować systemowego magazynu poświadczeń (Keychain / Menedżer poświadczeń Windows). Upewnij się, że komputer jest odblokowany, i spróbuj ponownie.",
			"فشل تحديث مخزن بيانات اعتماد النظام (Keychain / Windows Credential Manager). تأكد من فتح قفل حاسوبك ثم أعد المحاولة.",
			"Не вдалося оновити системне сховище облікових даних (Keychain / Диспетчер облікових даних Windows). Переконайтеся, що комп'ютер розблоковано, і повторіть спробу.",
			"עדכון מאגר אישורי המערכת (Keychain / Windows Credential Manager) נכשל. ודא שהמחשב אינו נעול ונסה שוב.",
			"Gagal mengemas kini stor kelayakan sistem (Keychain / Windows Credential Manager). Pastikan komputer anda tidak berkunci dan cuba lagi.",
		)

	case errors.Is(err, cockpit.ErrSwitchPowerToolsUnavailable):
		return http.StatusConflict, "COCKPIT_REQUIRED", i18n.T20For(
			uiLang,
			"无法读取本地 Power Tools 账号数据，请先在 Antigravity 桌面端的 Power Tools 中登录并保存账号后再试",
			"無法讀取本機 Power Tools 帳號資料，請先在 Antigravity 桌面端的 Power Tools 中登入並儲存帳號後再試",
			"Cannot read local Power Tools account data. Sign in and save your accounts in Power Tools inside Antigravity Desktop, then retry.",
			"ローカルの Power Tools アカウントデータを読み取れません。Antigravity デスクトップの Power Tools でアカウントを保存してから再試行してください。",
			"Yerel Power Tools hesap verileri okunamadı. Antigravity masaüstündeki Power Tools içinde hesaplarınızı kaydedip tekrar deneyin.",
			"Không thể đọc dữ liệu tài khoản Power Tools cục bộ. Hãy đăng nhập và lưu tài khoản trong Power Tools trên Antigravity desktop rồi thử lại.",
			"로컬 Power Tools 계정 데이터를 읽을 수 없습니다. Antigravity 데스크톱의 Power Tools에서 계정을 로그인 및 저장한 뒤 다시 시도해 주세요.",
			"Não foi possível ler os dados locais do Power Tools. Faça login e salve suas contas no Power Tools no Antigravity desktop e tente novamente.",
			"Не удалось прочитать локальные данные аккаунтов Power Tools. Войдите и сохраните аккаунты в Power Tools в Antigravity, затем повторите.",
			"No se pueden leer los datos locales de cuentas de Power Tools. Inicia sesión y guarda tus cuentas en Power Tools en Antigravity y reintenta.",
			"Lokale Power Tools-Kontodaten konnten nicht gelesen werden. Melde dich in Power Tools in Antigravity an, speichere deine Konten und versuche es erneut.",
			"Impossible de lire les données locales de comptes Power Tools. Connectez-vous et enregistrez vos comptes dans Power Tools sur Antigravity, puis réessayez.",
			"Tidak dapat membaca data akun Power Tools lokal. Masuk dan simpan akun Anda di Power Tools pada Antigravity desktop lalu coba lagi.",
			"ไม่สามารถอ่านข้อมูลบัญชี Power Tools บนเครื่องได้ กรุณาลงชื่อเข้าใช้และบันทึกบัญชีใน Power Tools บนเดสก์ท็อปแล้วลองอีกครั้ง",
			"Impossibile leggere i dati locali degli account Power Tools. Accedi e salva gli account in Power Tools su Antigravity desktop, poi riprova.",
			"Nie można odczytać lokalnych danych kont Power Tools. Zaloguj się i zapisz konta w Power Tools w aplikacji Antigravity, a następnie spróbuj ponownie.",
			"تعذّر قراءة بيانات حسابات Power Tools المحلية. سجّل الدخول واحفظ حساباتك في Power Tools على سطح المكتب ثم أعد المحاولة.",
			"Не вдається прочитати локальні дані облікових записів Power Tools. Увійдіть і збережіть облікові записи в Power Tools у Antigravity, потім спробуйте знову.",
			"לא ניתן לקרוא את נתוני החשבונות המקומיים של Power Tools. היכנס ושמור את החשבונות שלך ב-Power Tools שב-Antigravity ונסה שוב.",
			"Tidak dapat membaca data akaun Power Tools tempatan. Log masuk dan simpan akaun anda dalam Power Tools pada Antigravity desktop kemudian cuba lagi.",
		)

	case errors.Is(err, cockpit.ErrSwitchPowerToolsPending):
		return http.StatusConflict, "SWITCH_FAILED", i18n.T20For(
			uiLang,
			"桌面端 Power Tools 正在执行账号切换，请稍候完成后再试",
			"桌面端 Power Tools 正在執行帳號切換，請稍候完成後再試",
			"Power Tools on your desktop is currently switching accounts. Please wait for it to finish and retry.",
			"デスクトップの Power Tools がアカウントを切替中です。完了するまで待ってから再試行してください。",
			"Masaüstündeki Power Tools şu anda hesap değiştiriyor. Lütfen tamamlanmasını bekleyip tekrar deneyin.",
			"Power Tools trên máy tính đang chuyển tài khoản. Vui lòng chờ hoàn tất rồi thử lại.",
			"데스크톱의 Power Tools가 현재 계정을 전환 중입니다. 완료된 후 다시 시도해 주세요.",
			"O Power Tools no desktop está trocando de conta no momento. Aguarde concluir e tente novamente.",
			"Power Tools на компьютере сейчас выполняет переключение аккаунта. Дождитесь завершения и повторите.",
			"Power Tools en tu equipo está cambiando de cuenta en este momento. Espera a que termine e inténtalo de nuevo.",
			"Power Tools auf deinem Computer wechselt gerade das Konto. Warte kurz ab und versuche es erneut.",
			"Power Tools sur votre ordinateur change actuellement de compte. Veuillez patienter puis réessayer.",
			"Power Tools di komputer Anda sedang mengalihkan akun. Harap tunggu hingga selesai lalu coba lagi.",
			"Power Tools บนคอมพิวเตอร์กำลังสลับบัญชีอยู่ กรุณารอให้เสร็จแล้วลองอีกครั้ง",
			"Power Tools sul computer sta già cambiando account. Attendi il completamento e riprova.",
			"Power Tools na komputerze właśnie przełącza konto. Poczekaj na zakończenie i spróbuj ponownie.",
			"يقوم Power Tools على حاسوبك بتبديل الحساب حالياً. يرجى الانتظار حتى يكتمل ثم المحاولة مجدداً.",
			"Power Tools на комп'ютері зараз перемикає обліковий запис. Зачекайте завершення та повторіть спробу.",
			"Power Tools במחשב שלך מחליף כעת חשבון. אנא המתן לסיום ונסה שוב.",
			"Power Tools pada komputer anda sedang menukar akaun. Sila tunggu sehingga selesai dan cuba lagi.",
		)

	case errors.Is(err, cockpit.ErrSwitchAccountDisabled):
		return http.StatusConflict, "SWITCH_FAILED", i18n.T20For(
			uiLang,
			"目标账号已在 Power Tools 中被禁用，请先在桌面端启用后再切换",
			"目標帳號已在 Power Tools 中被停用，請先在桌面端啟用後再切換",
			"The target account is disabled in Power Tools. Re-enable it on your desktop before switching.",
			"対象アカウントは Power Tools で無効化されています。デスクトップで有効にしてから切り替えてください。",
			"Hedef hesap Power Tools içinde devre dışı bırakılmış. Geçiş yapmadan önce masaüstünde yeniden etkinleştirin.",
			"Tài khoản đích đã bị vô hiệu hóa trong Power Tools. Hãy bật lại trên máy tính trước khi chuyển.",
			"대상 계정이 Power Tools에서 비활성화되어 있습니다. 데스크톱에서 다시 활성화한 뒤 전환해 주세요.",
			"A conta de destino está desativada no Power Tools. Reative-a no desktop antes de trocar.",
			"Целевой аккаунт отключён в Power Tools. Включите его на компьютере перед переключением.",
			"La cuenta de destino está desactivada en Power Tools. Vuelve a activarla en tu equipo antes de cambiar.",
			"Das Zielkonto ist in Power Tools deaktiviert. Aktiviere es zuerst auf deinem Computer.",
			"Le compte cible est désactivé dans Power Tools. Réactivez-le sur votre ordinateur avant de basculer.",
			"Akun tujuan dinonaktifkan di Power Tools. Aktifkan kembali di desktop sebelum beralih.",
			"บัญชีปลายทางถูกปิดใช้งานใน Power Tools กรุณาเปิดใช้งานอีกครั้งบนเดสก์ท็อปก่อนสลับ",
			"L'account di destinazione è disabilitato in Power Tools. Riabilitalo sul computer prima di cambiare.",
			"Docelowe konto jest wyłączone w Power Tools. Włącz je ponownie na komputerze przed przełączeniem.",
			"تم تعطيل الحساب المستهدف في Power Tools. أعد تفعيله على حاسوبك قبل التبديل.",
			"Цільовий обліковий запис вимкнено в Power Tools. Увімкніть його на комп'ютері перед перемиканням.",
			"חשבון היעד מושבת ב-Power Tools. הפעל אותו מחדש במחשב לפני ההחלפה.",
			"Akaun sasaran dinyahdayakan dalam Power Tools. Dayakan semula pada desktop sebelum menukar.",
		)

	case errors.Is(err, cockpit.ErrSwitchAccountQuarantined):
		return http.StatusConflict, "OAUTH_UNAVAILABLE", i18n.T20For(
			uiLang,
			"目标账号的本地凭据已被 Power Tools 隔离，请在桌面端重新登录该账号后再试",
			"目標帳號的本機憑證已被 Power Tools 隔離，請在桌面端重新登入該帳號後再試",
			"The target account's local credential is quarantined by Power Tools. Sign in to the account again on your desktop, then retry.",
			"対象アカウントのローカル資格情報は Power Tools により隔離されています。デスクトップで再ログインしてから再試行してください。",
			"Hedef hesabın yerel kimlik bilgisi Power Tools tarafından karantinaya alınmış. Masaüstünde hesaba yeniden giriş yapıp tekrar deneyin.",
			"Thông tin đăng nhập cục bộ của tài khoản đích đã bị Power Tools cách ly. Hãy đăng nhập lại trên máy tính rồi thử lại.",
			"대상 계정의 로컬 자격 증명이 Power Tools에 의해 격리되었습니다. 데스크톱에서 해당 계정에 다시 로그인한 뒤 시도해 주세요.",
			"A credencial local da conta foi colocada em quarentena pelo Power Tools. Faça login novamente no desktop e tente de novo.",
			"Локальные учётные данные аккаунта помещены Power Tools в карантин. Войдите в аккаунт заново на компьютере и повторите.",
			"La credencial local de la cuenta fue puesta en cuarentena por Power Tools. Vuelve a iniciar sesión en tu equipo y reintenta.",
			"Die lokalen Anmeldedaten des Zielkontos wurden von Power Tools isoliert. Melde das Konto auf dem Computer neu an und versuche es erneut.",
			"Les identifiants locaux du compte cible ont été mis en quarantaine par Power Tools. Reconnectez ce compte sur votre ordinateur puis réessayez.",
			"Kredensial lokal akun tujuan dikarantina oleh Power Tools. Masuk ulang ke akun tersebut di desktop lalu coba lagi.",
			"ข้อมูลรับรองในเครื่องของบัญชีปลายทางถูก Power Tools กักกันไว้ กรุณาลงชื่อเข้าใช้บัญชีนี้ใหม่บนเดสก์ท็อปแล้วลองอีกครั้ง",
			"Le credenziali locali dell'account sono state messe in quarantena da Power Tools. Accedi nuovamente sul computer e riprova.",
			"Lokalne poświadczenia konta zostały poddane kwarantannie przez Power Tools. Zaloguj się ponownie na komputerze i spróbuj ponownie.",
			"تم عزل بيانات الاعتماد المحلية للحساب المستهدف بواسطة Power Tools. أعد تسجيل الدخول إلى الحساب على حاسوبك ثم أعد المحاولة.",
			"Локальні облікові дані облікового запису ізольовано Power Tools. Увійдіть у нього знову на комп'ютері та повторіть спробу.",
			"האישורים המקומיים של חשבון היעד הושמו בהסגר על ידי Power Tools. היכנס שוב לחשבון במחשב ונסה שוב.",
			"Kelayakan tempatan akaun sasaran telah dikuarantin oleh Power Tools. Log masuk semula ke akaun tersebut pada desktop kemudian cuba lagi.",
		)

	case errors.Is(err, cockpit.ErrSwitchOAuthUnavailable):
		backendName := cockpit.ActiveAccountBackendDisplayName()
		return http.StatusConflict, "OAUTH_UNAVAILABLE", strings.ReplaceAll(i18n.T20For(
			uiLang,
			"未找到目标账号的有效登录凭据，请在 Cockpit Tools 中刷新或重新登录该账号后再试",
			"未找到目標帳號的有效登入憑證，請在 Cockpit Tools 中重新整理或重新登入該帳號後再試",
			"Valid OAuth credentials for the target account were not found. Refresh or sign in to the account again in Cockpit Tools, then retry.",
			"対象アカウントの有効な認証情報が見つかりませんでした。Cockpit Tools で該当アカウントを更新または再ログインしてから再試行してください。",
			"Hedef hesap için geçerli OAuth kimlik bilgileri bulunamadı. Cockpit Tools içinde hesabı yenileyip veya yeniden giriş yapıp tekrar deneyin.",
			"Không tìm thấy thông tin đăng nhập hợp lệ cho tài khoản đích. Hãy làm mới hoặc đăng nhập lại tài khoản trong Cockpit Tools rồi thử lại.",
			"대상 계정의 유효한 인증 정보를 찾지 못했습니다. Cockpit Tools에서 해당 계정을 새로고침하거나 다시 로그인한 뒤 시도해 주세요.",
			"Credenciais OAuth válidas para a conta selecionada não foram encontradas. Atualize ou faça login novamente no Cockpit Tools e tente de novo.",
			"Действительные OAuth-учётные данные для целевого аккаунта не найдены. Обновите или войдите в аккаунт заново в Cockpit Tools и повторите.",
			"No se encontraron credenciales OAuth válidas para la cuenta seleccionada. Actualiza o vuelve a iniciar sesión en Cockpit Tools y reintenta.",
			"Keine gültigen OAuth-Anmeldedaten für das Zielkonto gefunden. Aktualisiere oder melde das Konto in Cockpit Tools erneut an und versuche es wieder.",
			"Aucun identifiant OAuth valide n'a été trouvé pour le compte cible. Actualisez ou reconnectez ce compte dans Cockpit Tools, puis réessayez.",
			"Kredensial OAuth yang valid untuk akun tujuan tidak ditemukan. Segarkan atau masuk ulang ke akun tersebut di Cockpit Tools, lalu coba lagi.",
			"ไม่พบข้อมูลรับรอง OAuth ที่ใช้ได้สำหรับบัญชีปลายทาง กรุณารีเฟรชหรือลงชื่อเข้าใช้บัญชีนี้อีกครั้งใน Cockpit Tools แล้วลองใหม่",
			"Credenziali OAuth valide non trovate per l'account di destinazione. Aggiorna o accedi nuovamente all'account in Cockpit Tools, poi riprova.",
			"Nie znaleziono ważnych poświadczeń OAuth dla docelowego konta. Odśwież konto lub zaloguj się na nie ponownie w Cockpit Tools, a następnie spróbuj ponownie.",
			"لم يتم العثور على بيانات اعتماد OAuth صالحة للحساب المستهدف. حدّث الحساب أو أعد تسجيل الدخول إليه في Cockpit Tools ثم أعد المحاولة.",
			"Дійсні облікові дані OAuth для цільового облікового запису не знайдено. Оновіть запис або увійдіть у нього знову в Cockpit Tools і повторіть спробу.",
			"לא נמצאו אישורי OAuth תקפים עבור חשבון היעד. רענן או היכנס שוב לחשבון ב-Cockpit Tools ונסה שוב.",
			"Kelayakan OAuth yang sah untuk akaun sasaran tidak ditemui. Segar semula atau log masuk semula ke akaun tersebut dalam Cockpit Tools, kemudian cuba lagi.",
		), "Cockpit Tools", backendName)

	case errors.Is(err, cockpit.ErrSwitchCockpitWSUnavailable):
		return http.StatusConflict, "COCKPIT_WS_UNAVAILABLE", i18n.T20For(
			uiLang,
			"无法连接本地 Cockpit Tools 服务，请先在电脑上打开 Cockpit Tools 后重试",
			"無法連線本機 Cockpit Tools 服務，請先在電腦上開啟 Cockpit Tools 後重試",
			"Cannot connect to local Cockpit Tools service. Open Cockpit Tools on your computer and retry.",
			"ローカルの Cockpit Tools サービスに接続できません。PC で Cockpit Tools を開いてから再試行してください。",
			"Yerel Cockpit Tools hizmetine bağlanılamadı. Bilgisayarınızda Cockpit Tools'u açıp tekrar deneyin.",
			"Không thể kết nối tới dịch vụ Cockpit Tools cục bộ. Hãy mở Cockpit Tools trên máy tính rồi thử lại.",
			"로컬 Cockpit Tools 서비스에 연결할 수 없습니다. 컴퓨터에서 Cockpit Tools를 실행한 뒤 다시 시도해 주세요.",
			"Não foi possível conectar ao serviço local do Cockpit Tools. Abra o Cockpit Tools no computador e tente novamente.",
			"Не удалось подключиться к локальной службе Cockpit Tools. Откройте Cockpit Tools на компьютере и повторите.",
			"No se puede conectar al servicio local de Cockpit Tools. Abre Cockpit Tools en tu equipo y reintenta.",
			"Verbindung zum lokalen Cockpit Tools-Dienst fehlgeschlagen. Öffne Cockpit Tools auf deinem Computer und versuche es erneut.",
			"Impossible de se connecter au service local Cockpit Tools. Ouvrez Cockpit Tools sur votre ordinateur et réessayez.",
			"Tidak dapat terhubung ke layanan Cockpit Tools lokal. Buka Cockpit Tools di komputer Anda lalu coba lagi.",
			"ไม่สามารถเชื่อมต่อกับบริการ Cockpit Tools บนเครื่องได้ กรุณาเปิด Cockpit Tools บนคอมพิวเตอร์แล้วลองอีกครั้ง",
			"Impossibile connettersi al servizio locale Cockpit Tools. Apri Cockpit Tools sul computer e riprova.",
			"Nie można połączyć się z lokalną usługą Cockpit Tools. Otwórz Cockpit Tools na komputerze i spróbuj ponownie.",
			"تعذّر الاتصال بخدمة Cockpit Tools المحلية. افتح Cockpit Tools على حاسوبك ثم أعد المحاولة.",
			"Не вдається підключитися до локальної служби Cockpit Tools. Відкрийте Cockpit Tools на комп'ютері та повторіть спробу.",
			"לא ניתן להתחבר לשירות המקומי של Cockpit Tools. פתח את Cockpit Tools במחשב שלך ונסה שוב.",
			"Tidak dapat menyambung ke perkhidmatan Cockpit Tools tempatan. Buka Cockpit Tools pada komputer anda dan cuba lagi.",
		)

	case err != nil && strings.Contains(strings.ToUpper(err.Error()), "ACCOUNT_NOT_FOUND"):
		backendName := cockpit.ActiveAccountBackendDisplayName()
		return http.StatusConflict, "ACCOUNT_NOT_FOUND", strings.ReplaceAll(i18n.T20For(
			uiLang,
			"未在 Cockpit Tools 中找到目标账号，请先刷新配额列表后再试",
			"未在 Cockpit Tools 中找到目標帳號，請先重新整理配額列表後再試",
			"Target account was not found in Cockpit Tools. Refresh the quota list and try again.",
			"Cockpit Tools に対象アカウントが見つかりませんでした。クォータ一覧を更新してから再試行してください。",
			"Hedef hesap Cockpit Tools içinde bulunamadı. Kota listesini yenileyip tekrar deneyin.",
			"Không tìm thấy tài khoản đích trong Cockpit Tools. Hãy làm mới danh sách hạn mức rồi thử lại.",
			"Cockpit Tools에서 대상 계정을 찾지 못했습니다. 할당량 목록을 새로고침한 뒤 다시 시도해 주세요.",
			"A conta selecionada não foi encontrada no Cockpit Tools. Atualize a lista de cotas e tente novamente.",
			"Целевой аккаунт не найден в Cockpit Tools. Обновите список квот и попробуйте снова.",
			"No se encontró la cuenta seleccionada en Cockpit Tools. Actualiza la lista de cuotas e inténtalo de nuevo.",
			"Zielkonto wurde in Cockpit Tools nicht gefunden. Aktualisiere die Kontingentliste und versuche es erneut.",
			"Le compte cible est introuvable dans Cockpit Tools. Actualisez la liste des quotas et réessayez.",
			"Akun tujuan tidak ditemukan di Cockpit Tools. Segarkan daftar kuota lalu coba lagi.",
			"ไม่พบบัญชีปลายทางใน Cockpit Tools กรุณารีเฟรชรายการโควตาแล้วลองอีกครั้ง",
			"Account di destinazione non trovato in Cockpit Tools. Aggiorna l'elenco delle quote e riprova.",
			"Nie znaleziono docelowego konta w Cockpit Tools. Odśwież listę limitów i spróbuj ponownie.",
			"لم يتم العثور على الحساب المستهدف في Cockpit Tools. حدّث قائمة الحصص ثم أعد المحاولة.",
			"Цільовий обліковий запис не знайдено в Cockpit Tools. Оновіть список квот і спробуйте знову.",
			"חשבון היעד לא נמצא ב-Cockpit Tools. רענן את רשימת המכסות ונסה שוב.",
			"Akaun sasaran tidak ditemui dalam Cockpit Tools. Segar semula senarai kuota dan cuba lagi.",
		), "Cockpit Tools", backendName)

	default:
		return http.StatusInternalServerError, "SWITCH_FAILED", i18n.T20For(
			uiLang,
			"切换账号失败，请查看电脑端 mgy 网关日志排查原因",
			"切換帳號失敗，請檢視電腦端 mgy 閘道日誌排查原因",
			"Failed to switch account. Check the mgy gateway logs on your computer for details.",
			"アカウントの切替に失敗しました。PC 側の mgy ゲートウェイログをご確認ください。",
			"Hesap değiştirilemedi. Ayrıntılar için bilgisayarınızdaki mgy ağ geçidi günlüklerini kontrol edin.",
			"Chuyển tài khoản thất bại. Vui lòng kiểm tra nhật ký gateway mgy trên máy tính.",
			"계정 전환에 실패했습니다. 컴퓨터의 mgy 게이트웨이 로그를 확인해 주세요.",
			"Falha ao trocar de conta. Verifique os logs do gateway mgy no computador.",
			"Не удалось переключить аккаунт. Подробности смотрите в логах шлюза mgy на компьютере.",
			"No se pudo cambiar de cuenta. Revisa los registros del gateway mgy en tu equipo para ver los detalles.",
			"Kontowechsel fehlgeschlagen. Sieh in den mgy-Gateway-Logs auf deinem Computer nach Details.",
			"Échec du changement de compte. Consultez les journaux de la passerelle mgy sur votre ordinateur pour plus de détails.",
			"Gagal beralih akun. Periksa log gateway mgy di komputer Anda untuk detailnya.",
			"สลับบัญชีไม่สำเร็จ กรุณาตรวจสอบบันทึกของเกตเวย์ mgy บนคอมพิวเตอร์เพื่อดูรายละเอียด",
			"Cambio account non riuscito. Controlla i log del gateway mgy sul computer per i dettagli.",
			"Nie udało się przełączyć konta. Sprawdź logi bramy mgy na komputerze, aby poznać szczegóły.",
			"فشل تبديل الحساب. تحقق من سجلات بوابة mgy على حاسوبك لمزيد من التفاصيل.",
			"Не вдалося перемкнути обліковий запис. Перевірте журнали шлюзу mgy на комп'ютері, щоб дізнатися деталі.",
			"החלפת החשבון נכשלה. בדוק את יומני השער של mgy במחשב שלך לפרטים נוספים.",
			"Gagal menukar akaun. Semak log get laluan mgy pada komputer anda untuk butiran lanjut.",
		)
	}
}

func checkCockpitCLIProfileIsolated(args []string) (bool, string) {
	if len(args) > 0 {
		sub := strings.ToLower(strings.TrimSpace(args[0]))
		if sub == "help" || sub == "-h" || sub == "--help" {
			return false, ""
		}
	}
	if !config.StrictAntigravityDataDirEnabled() {
		return false, ""
	}
	if profile := config.ActiveProfile(); profile != "" {
		return true, fmt.Sprintf("mgy cockpit manages machine-wide Cockpit Tools configuration and is disabled under --profile %q; configure Cockpit Tools on the default instance without --profile", profile)
	}
	return true, "mgy cockpit manages machine-wide Cockpit Tools configuration and is disabled under strict --antigravity-data-dir isolation; run without --antigravity-data-dir"
}

// classifyBankedResetClaimError converts a ClaimBankedQuotaReset failure into a clean HTTP status,
// machine-readable code, and localized user-safe error message across all 20 locales.
func classifyBankedResetClaimError(uiLang string, err error) (status int, code string, message string) {
	var claimErr *cockpit.BankedResetClaimError
	if errors.As(err, &claimErr) {
		c := strings.ToLower(strings.TrimSpace(claimErr.Code))
		switch {
		case c == "invalid_argument" || claimErr.StatusCode == http.StatusBadRequest:
			return http.StatusBadRequest, "INVALID_ARGUMENT", i18n.T20For(
				uiLang,
				"无效的备用重置请求。",
				"無效的備用重設請求。",
				"Invalid banked reset request.",
				"無効なストックリセット要求です。",
				"Geçersiz yedek sıfırlama isteği.",
				"Yêu cầu đặt lại dự phòng không hợp lệ.",
				"유효하지 않은 예비 초기화 요청입니다.",
				"Solicitação de redefinição reservada inválida.",
				"Некорректный запрос на использование накопленного сброса.",
				"Solicitud de restablecimiento guardado no válida.",
				"Ungültige Anfrage für gespeichertes Zurücksetzen.",
				"Demande de réinitialisation en réserve invalide.",
				"Permintaan reset cadangan tidak valid.",
				"คำขอใช้สิทธิ์รีเซ็ตสำรองไม่ถูกต้อง",
				"Richiesta di ripristino accumulato non valida.",
				"Nieprawidłowe żądanie użycia zapasowego resetu.",
				"طلب إعادة تعيين احتياطي غير صالح.",
				"Неприпустимий запит на використання накопиченого скидання.",
				"בקשת איפוס שמור אינה תקינה.",
				"Permintaan tetapan semula simpanan tidak sah.",
			)
		case c == "not_found" || claimErr.StatusCode == http.StatusNotFound:
			return http.StatusNotFound, "RESET_NOT_FOUND", i18n.T20For(
				uiLang,
				"未找到该备用重置机会，或已被使用。",
				"找不到該備用重設機會，或已被使用。",
				"Banked reset not found or already redeemed.",
				"ストックリセットが見つからないか、すでに使用済みです。",
				"Yedek sıfırlama bulunamadı veya zaten kullanıldı.",
				"Không tìm thấy lượt đặt lại dự phòng hoặc đã được sử dụng.",
				"예비 초기화 항목을 찾을 수 없거나 이미 사용되었습니다.",
				"Redefinição reservada não encontrada ou já resgatada.",
				"Накопленный сброс не найден или уже использован.",
				"Restablecimiento guardado no encontrado o ya canjeado.",
				"Gespeichertes Zurücksetzen nicht gefunden oder bereits eingelöst.",
				"Réinitialisation en réserve introuvable ou déjà utilisée.",
				"Reset cadangan tidak ditemukan atau sudah digunakan.",
				"ไม่พบสิทธิ์รีเซ็ตสำรองหรือถูกใช้ไปแล้ว",
				"Ripristino accumulato non trovato o già riscattato.",
				"Nie znaleziono zapasowego resetu lub został już wykorzystany.",
				"لم يتم العثور على إعادة التعيين الاحتياطية أو تم استخدامها بالفعل.",
				"Накопичене скидання не знайдено або вже використано.",
				"האיפוס השמור לא נמצא או כבר נוצל.",
				"Tetapan semula simpanan tidak ditemui atau telah ditebus.",
			)
		case c == "permission_denied" || claimErr.StatusCode == http.StatusForbidden:
			return http.StatusForbidden, "PERMISSION_DENIED", i18n.T20For(
				uiLang,
				"仅套餐管理员可以使用此备用重置机会。",
				"僅方案管理員可以使用此備用重設機會。",
				"Only the plan manager can redeem this banked reset.",
				"このストックリセットはプラン管理者のみ使用できます。",
				"Bu yedek sıfırlamayı yalnızca plan yöneticisi kullanabilir.",
				"Chỉ người quản lý gói mới có thể sử dụng lượt đặt lại dự phòng này.",
				"요금제 관리자만 이 예비 초기화를 사용할 수 있습니다.",
				"Apenas o administrador do plano pode resgatar esta redefinição reservada.",
				"Использовать этот накопленный сброс может только администратор плана.",
				"Solo el administrador del plan puede canjear este restablecimiento guardado.",
				"Nur der Plan-Administrator kann dieses gespeicherte Zurücksetzen einlösen.",
				"Seul le gestionnaire du forfait peut utiliser cette réinitialisation en réserve.",
				"Hanya pengelola paket yang dapat menggunakan reset cadangan ini.",
				"เฉพาะผู้จัดการแพ็กเกจเท่านั้นที่สามารถใช้สิทธิ์รีเซ็ตสำรองนี้ได้",
				"Solo il gestore del piano può riscattare questo ripristino accumulato.",
				"Tylko zarządca planu może wykorzystać ten zapasowy reset.",
				"يمكن لمدير الخطة فقط استخدام إعادة التعيين الاحتياطية هذه.",
				"Лише адміністратор тарифного плану може використати це накопичене скидання.",
				"רק מנהל התוכנית יכול לממש איפוס שמור זה.",
				"Hanya pengurus pelan boleh menebus tetapan semula simpanan ini.",
			)
		case c == "failed_precondition" || claimErr.StatusCode == http.StatusConflict:
			return http.StatusConflict, "NOT_CLAIMABLE", i18n.T20For(
				uiLang,
				"当前暂不可使用此备用重置机会。",
				"目前暫時無法使用此備用重設機會。",
				"This banked reset cannot be redeemed right now.",
				"現在このストックリセットは使用できません。",
				"Bu yedek sıfırlama şu anda kullanılamıyor.",
				"Hiện không thể sử dụng lượt đặt lại dự phòng này.",
				"현재 이 예비 초기화를 사용할 수 없습니다.",
				"Esta redefinição reservada não pode ser resgatada agora.",
				"Этот накопленный сброс сейчас нельзя использовать.",
				"Este restablecimiento guardado no se puede canjear en este momento.",
				"Dieses gespeicherte Zurücksetzen kann derzeit nicht eingelöst werden.",
				"Cette réinitialisation en réserve ne peut pas être utilisée pour le moment.",
				"Reset cadangan ini tidak dapat digunakan saat ini.",
				"ไม่สามารถใช้สิทธิ์รีเซ็ตสำรองนี้ได้ในขณะนี้",
				"Questo ripristino accumulato non può essere riscattato in questo momento.",
				"Tego zapasowego resetu nie można teraz wykorzystać.",
				"لا يمكن استخدام إعادة التعيين الاحتياطية هذه الآن.",
				"Це накопичене скидання зараз не можна використати.",
				"לא ניתן לממש את האיפוס השמור הזה כרגע.",
				"Tetapan semula simpanan ini tidak dapat ditebus buat masa ini.",
			)
		case c == "unimplemented" || claimErr.StatusCode == http.StatusNotImplemented:
			return http.StatusNotImplemented, "UNSUPPORTED_UPSTREAM", i18n.T20For(
				uiLang,
				"当前电脑端 Antigravity 版本暂不支持额度备用重置。",
				"目前電腦端 Antigravity 版本暫不支援額度備用重設。",
				"Current Antigravity desktop version does not support banked quota resets.",
				"現在の Antigravity デスクトップ版はクォータのストックリセットに対応していません。",
				"Mevcut Antigravity masaüstü sürümü yedek kota sıfırlamasını desteklemiyor.",
				"Phiên bản Antigravity máy tính hiện tại chưa hỗ trợ đặt lại hạn mức dự phòng.",
				"현재 Antigravity 데스크톱 버전은 예비 할당량 초기화를 지원하지 않습니다.",
				"A versão atual do Antigravity desktop não oferece suporte a redefinições de cota reservadas.",
				"Текущая версия Antigravity для ПК не поддерживает накопленный сброс квоты.",
				"La versión actual de Antigravity de escritorio no admite restablecimientos de cuota guardados.",
				"Die aktuelle Antigravity-Desktop-Version unterstützt keine gespeicherten Kontingent-Resets.",
				"La version actuelle d'Antigravity Desktop ne prend pas en charge les réinitialisations de quota en réserve.",
				"Versi Antigravity desktop saat ini tidak mendukung reset kuota cadangan.",
				"Antigravity เวอร์ชันเดสก์ท็อปปัจจุบันยังไม่รองรับการรีเซ็ตโควตาสำรอง",
				"La versione attuale di Antigravity desktop non supporta i ripristini di quota accumulati.",
				"Bieżąca wersja Antigravity na komputer nie obsługuje zapasowych resetów limitu.",
				"إصدار Antigravity الحالي على سطح المكتب لا يدعم إعادة تعيين الحصة الاحتياطية.",
				"Поточна версія Antigravity для ПК не підтримує накопичене скидання квоти.",
				"הגרסה הנוכחית של Antigravity למחשב אינה תומכת באיפוסי מכסה שמורים.",
				"Versi desktop Antigravity semasa tidak menyokong tetapan semula kuota simpanan.",
			)
		case c == "resource_exhausted" || claimErr.StatusCode == http.StatusTooManyRequests:
			return http.StatusTooManyRequests, "RATE_LIMITED", i18n.T20For(
				uiLang,
				"重置操作过于频繁，请稍后再试。",
				"重設操作過於頻繁，請稍後再試。",
				"Too many reset attempts. Please try again in a moment.",
				"リセット試行が多すぎます。しばらくしてからもう一度お試しください。",
				"Çok fazla sıfırlama denemesi yapıldı. Lütfen birazdan tekrar deneyin.",
				"Quá nhiều lần thử đặt lại. Vui lòng thử lại sau giây lát.",
				"초기화 시도가 너무 많습니다. 잠시 후 다시 시도해 주세요.",
				"Muitas tentativas de redefinição. Tente novamente em instantes.",
				"Слишком много попыток сброса. Повторите попытку позже.",
				"Demasiados intentos de restablecimiento. Inténtalo de nuevo en un momento.",
				"Zu viele Zurücksetzungsversuche. Bitte versuche es gleich noch einmal.",
				"Trop de tentatives de réinitialisation. Veuillez réessayer dans un instant.",
				"Terlalu banyak percobaan reset. Silakan coba lagi sebentar lagi.",
				"พยายามรีเซ็ตบ่อยเกินไป กรุณาลองใหม่ในอีกสักครู่",
				"Troppi tentativi di ripristino. Riprova tra un momento.",
				"Zbyt wiele prób resetu. Spróbuj ponownie za chwilę.",
				"محاولات إعادة تعيين كثيرة جداً. يرجى المحاولة مرة أخرى بعد قليل.",
				"Забагато спроб скидання. Спробуйте ще раз за мить.",
				"יותר מדי ניסיונות איפוס. נא לנסות שוב בעוד רגע.",
				"Terlalu banyak cubaan tetapan semula. Sila cuba lagi sebentar lagi.",
			)
		}
	}
	return http.StatusBadGateway, "CLAIM_FAILED", i18n.T20For(
		uiLang,
		"暂时无法重置额度，请稍后重试。",
		"暫時無法重設額度，請稍後重試。",
		"Could not reset quota right now. Please try again in a moment.",
		"現在クォータをリセットできません。しばらくしてからもう一度お試しください。",
		"Kota şu anda sıfırlanamadı. Lütfen birazdan tekrar deneyin.",
		"Hiện không thể đặt lại hạn mức. Vui lòng thử lại sau giây lát.",
		"지금 할당량을 초기화할 수 없습니다. 잠시 후 다시 시도해 주세요.",
		"Não foi possível redefinir a cota agora. Tente novamente em instantes.",
		"Не удалось сбросить квоту прямо сейчас. Повторите попытку позже.",
		"No se pudo restablecer la cuota ahora. Inténtalo de nuevo en un momento.",
		"Kontingent konnte derzeit nicht zurückgesetzt werden. Bitte versuche es gleich noch einmal.",
		"Impossible de réinitialiser le quota pour le moment. Veuillez réessayer dans un instant.",
		"Tidak dapat mereset kuota saat ini. Silakan coba lagi sebentar lagi.",
		"ไม่สามารถรีเซ็ตโควตาได้ในขณะนี้ กรุณาลองใหม่ในอีกสักครู่",
		"Impossibile ripristinare la quota in questo momento. Riprova tra un momento.",
		"Nie można teraz zresetować limitu. Spróbuj ponownie za chwilę.",
		"تعذّرت إعادة تعيين الحصة الآن. يرجى المحاولة مرة أخرى بعد قليل.",
		"Не вдалося скинути квоту зараз. Спробуйте ще раз за мить.",
		"לא ניתן לאפס את המכסה כרגע. נא לנסות שוב בעוד רגע.",
		"Tidak dapat menetapkan semula kuota buat masa ini. Sila cuba lagi sebentar lagi.",
	)
}

func bankedResetUpstreamUnavailableMessage(uiLang string) string {
	return i18n.T20For(
		uiLang,
		"电脑端 Antigravity 服务暂不可用，请确认已启动后重试。",
		"電腦端 Antigravity 服務暫時無法使用，請確認已啟動後重試。",
		"Antigravity language server is unavailable.",
		"Antigravity 言語サーバーに接続できません。",
		"Antigravity dil sunucusu şu anda kullanılamıyor.",
		"Máy chủ ngôn ngữ Antigravity hiện không khả dụng.",
		"Antigravity 언어 서버를 사용할 수 없습니다.",
		"O servidor de linguagem do Antigravity não está disponível.",
		"Языковой сервер Antigravity недоступен.",
		"El servidor de lenguaje de Antigravity no está disponible.",
		"Der Antigravity-Sprachserver ist nicht verfügbar.",
		"Le serveur de langage Antigravity est indisponible.",
		"Server bahasa Antigravity tidak tersedia.",
		"เซิร์ฟเวอร์ภาษา Antigravity ไม่พร้อมใช้งาน",
		"Il server di linguaggio Antigravity non è disponibile.",
		"Serwer języka Antigravity jest niedostępny.",
		"خادم لغة Antigravity غير متاح حالياً.",
		"Мовний сервер Antigravity недоступний.",
		"שרת השפה של Antigravity אינו זמין.",
		"Pelayan bahasa Antigravity tidak tersedia.",
	)
}

func bankedResetQuotaReloadFailedMessage(uiLang string) string {
	return i18n.T20For(
		uiLang,
		"额度已重置，但刷新最新配额失败，请稍后手动刷新。",
		"額度已重設，但重新整理最新配額失敗，請稍後手動重新整理。",
		"Failed to load updated quotas.",
		"更新後のクォータ取得に失敗しました。",
		"Güncellenmiş kotalar yüklenemedi.",
		"Không thể tải hạn mức đã cập nhật.",
		"업데이트된 할당량을 불러오지 못했습니다.",
		"Falha ao carregar as cotas atualizadas.",
		"Не удалось загрузить обновлённые квоты.",
		"Error al cargar las cuotas actualizadas.",
		"Aktualisierte Kontingente konnten nicht geladen werden.",
		"Échec du chargement des quotas mis à jour.",
		"Gagal memuat kuota terbaru.",
		"โหลดโควตาที่อัปเดตไม่สำเร็จ",
		"Impossibile caricare le quote aggiornate.",
		"Nie udało się wczytać zaktualizowanych limitów.",
		"فشل تحميل الحصص المحدّثة.",
		"Не вдалося завантажити оновлені квоти.",
		"טעינת המכסות המעודכנות נכשלה.",
		"Gagal memuatkan kuota yang dikemas kini.",
	)
}

func runCockpitCmd(args []string, opts globalCLIOptions) {
	if blocked, msg := checkCockpitCLIProfileIsolated(args); blocked {
		if opts.JSON {
			_ = writeCLIJSONError(os.Stdout, inferCommandName(append([]string{"cockpit"}, args...)), cliErrInvalidArgs, msg, nil, nil)
		} else {
			fmt.Fprintf(os.Stderr, "❌ %s\n", msg)
		}
		os.Exit(1)
	}
	cockpit.RunCockpitCmd(args)
}
