package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/service"
	"antigravity-mobile/internal/updater"
)

const (
	updateStarHintCooldown = 30 * 24 * time.Hour
	updateStarRepoURL      = "https://github.com/GHSaiMo/antigravity-mobile"
	firstPairTelegramURL   = "https://t.me/mgyapp"
	firstPairWeChatURL     = "https://multigravity.app/wechat"
	cliHintsStateFilename  = "cli_hints.json"
)

var cliHintsMu sync.Mutex

type cliHintsState struct {
	UpdateStarHintAt      time.Time `json:"update_star_hint_at,omitempty"`
	UpdateStarHintVersion string    `json:"update_star_hint_version,omitempty"`
	FirstPairHintAt       time.Time `json:"first_pair_hint_at,omitempty"`
}

type cliUpdateData struct {
	CheckOnly        bool   `json:"check_only"`
	CurrentVersion   string `json:"current_version"`
	LatestVersion    string `json:"latest_version"`
	Tag              string `json:"tag"`
	ReleaseTag       string `json:"release_tag"`
	Channel          string `json:"channel"`
	UpToDate         bool   `json:"up_to_date"`
	Updated          bool   `json:"updated"`
	InstallSource    string `json:"install_source"`
	UpgradeCommand   string `json:"upgrade_command,omitempty"`
	TargetPath       string `json:"target_path,omitempty"`
	AssetName        string `json:"asset_name,omitempty"`
	DownloadURL      string `json:"download_url,omitempty"`
	ChecksumVerified bool   `json:"checksum_verified"`
	GatewayRunning   bool   `json:"gateway_running"`
	RunningVersion   string `json:"running_version,omitempty"`
	ServiceInstalled bool   `json:"service_installed"`
	RestartRequired  bool   `json:"restart_required"`
}

type updateDeps struct {
	stdout              io.Writer
	stderr              io.Writer
	currentVersion      string
	defaultPortFunc     func() int
	resolveExecPath     func() (string, error)
	runUpdater          func(ctx context.Context, o updater.Options) (*updater.Result, error)
	probeRunningGateway func(ctx context.Context, port int, portExplicit bool) (runningVer string, running bool)
	isServiceInstalled  func(ctx context.Context) bool
	repoFromEnv         func() string
	isTTY               func() bool
	now                 func() time.Time
	getDataDir          func() string
	getenv              func(string) string
}

func defaultUpdateDeps() updateDeps {
	return updateDeps{
		stdout:          os.Stdout,
		stderr:          os.Stderr,
		currentVersion:  Version,
		defaultPortFunc: defaultPort,
		resolveExecPath: func() (string, error) { return updater.ResolveExecutablePath("") },
		runUpdater:      updater.Run,
		probeRunningGateway: func(ctx context.Context, port int, portExplicit bool) (string, bool) {
			disc := discoverLocalGateway(ctx, port, portExplicit, localDiscoveryDeps{
				httpClient:    newLocalStatusHTTPClient(1500 * time.Millisecond),
				controlHost:   localControlHost,
				getDataDir:    config.GetDataDir,
				readRuntime:   readRuntimeMetadata,
				readGatewayID: readLocalGatewayIDReadOnly,
				probeLockHeld: probeInstanceLockHeld,
				isDefaultDir:  isDefaultGatewayDataDir,
			})
			if disc.Probe.Target != nil {
				return disc.Probe.Version, true
			}
			if !portExplicit && disc.LockHeld {
				return "", true
			}
			return "", false
		},
		isServiceInstalled: service.IsInstalled,
		repoFromEnv:        updater.RepoFromEnv,
		isTTY:              isStdoutInteractiveTTY,
		now:                time.Now,
		getDataDir:         config.GetDataDir,
		getenv:             os.Getenv,
	}
}

func runUpdateCmd(args []string, opts globalCLIOptions) {
	code := executeUpdateCmd(args, opts, defaultUpdateDeps())
	if code != 0 {
		os.Exit(code)
	}
}

func executeUpdateCmd(args []string, opts globalCLIOptions, deps updateDeps) int {
	if deps.stdout == nil {
		deps.stdout = os.Stdout
	}
	if deps.stderr == nil {
		deps.stderr = os.Stderr
	}
	curVer := strings.TrimSpace(deps.currentVersion)
	if curVer == "" {
		curVer = Version
	}

	if !opts.JSON && len(args) > 0 {
		switch strings.ToLower(strings.TrimSpace(args[0])) {
		case "help", "-h", "--help":
			runUpdateHelp()
			return 0
		}
	}

	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	if opts.JSON {
		fs.SetOutput(io.Discard)
	} else {
		fs.SetOutput(deps.stderr)
		fs.Usage = runUpdateHelp
	}

	checkOnly := fs.Bool("check", false, i18n.T20(
		"仅检查是否有新版本，不下载替换",
		"僅檢查是否有新版本，不下載替換",
		"Check for a newer version without downloading or replacing",
		"新しいバージョンの有無のみ確認（ダウンロード・置換しない）",
		"İndirme veya değiştirme yapmadan yalnızca yeni sürümü denetle",
		"Chỉ kiểm tra phiên bản mới mà không tải xuống hoặc thay thế",
		"다운로드나 교체 없이 새 버전 여부만 확인",
		"Apenas verificar se há uma nova versão sem baixar ou substituir",
		"Только проверить наличие новой версии без загрузки и замены",
		"Solo comprobar si hay una versión nueva sin descargar ni reemplazar",
		"Nur nach neuer Version suchen, ohne herunterzuladen oder zu ersetzen",
		"Vérifier uniquement s'il existe une nouvelle version sans télécharger ni remplacer",
		"Hanya periksa versi baru tanpa mengunduh atau mengganti",
		"ตรวจสอบเวอร์ชันใหม่เท่านั้นโดยไม่ดาวน์โหลดหรือแทนที่ไฟล์",
		"Controlla la presenza di una versione più recente senza scaricare né sostituire",
		"Sprawdź dostępność nowszej wersji bez pobierania ani podmiany",
		"التحقق من وجود إصدار أحدث دون التنزيل أو الاستبدال",
		"Лише перевірити наявність новішої версії без завантаження та заміни",
		"בדיקת גרסה חדשה יותר בלבד ללא הורדה או החלפה",
		"Semak versi lebih baharu sahaja tanpa memuat turun atau menggantikan",
	))
	force := fs.Bool("force", false, i18n.T20(
		"即使已是最新版本也强制重新下载安装",
		"即使已是最新版本也強制重新下載安裝",
		"Force re-download and reinstall even if already up to date",
		"最新バージョンでも強制的に再ダウンロードしてインストール",
		"Güncel olsa bile yeniden indirmeye ve kurmaya zorla",
		"Bắt buộc tải xuống và cài đặt lại ngay cả khi đã là bản mới nhất",
		"최신 버전이어도 강제로 다시 다운로드하여 재설치",
		"Forçar novo download e reinstalação mesmo se já estiver atualizado",
		"Принудительно скачать и переустановить, даже если версия актуальна",
		"Forzar nueva descarga y reinstalación aunque ya esté actualizado",
		"Erneuten Download und Neuinstallation erzwingen, auch wenn aktuell",
		"Forcer le retéléchargement et la réinstallation même si déjà à jour",
		"Paksa unduh ulang dan pasang ulang meskipun sudah versi terbaru",
		"บังคับดาวน์โหลดและติดตั้งซ้ำแม้จะเป็นเวอร์ชันล่าสุดแล้ว",
		"Forza il nuovo download e la reinstallazione anche se già aggiornato",
		"Wymuś ponowne pobranie i instalację nawet jeśli wersja jest aktualna",
		"فرض إعادة التنزيل وإعادة التثبيت حتى لو كان الإصدار محدثاً",
		"Примусово завантажити й перевстановити, навіть якщо вже актуально",
		"אילוץ הורדה והתקנה מחדש גם אם הגרסה כבר עדכנית",
		"Paksa muat turun semula dan pasang semula walaupun sudah terkini",
	))
	betaChannel := fs.Bool("beta", false, i18n.T20(
		"追踪常驻测试版通道 (Beta)；正式版更新时自动切回正式版",
		"追蹤常駐測試版通道 (Beta)；正式版更新時自動切回正式版",
		"Track the rolling Beta pre-release channel (auto-switches to Stable when newer)",
		"常設ベータチャンネルを追跡（より新しい安定版が出ると自動で安定版へ切替）",
		"Sürekli Beta ön sürüm kanalını izle (kararlı sürüm daha yeniyse otomatik geçer)",
		"Theo dõi kênh Beta thử nghiệm (tự chuyển về bản ổn định khi có bản mới hơn)",
		"상시 베타 프리릴리스 채널 추적 (안정판이 더 최신이면 자동으로 안정판 사용)",
		"Acompanhar o canal Beta contínuo (muda automaticamente para Estável quando mais recente)",
		"Использовать постоянный бета-канал (автопереход на стабильную при более новом релизе)",
		"Seguir el canal Beta continuo (cambia automáticamente a Estable si es más reciente)",
		"Fortlaufenden Beta-Kanal verfolgen (wechselt automatisch zu Stabil, falls neuer)",
		"Suivre le canal préversion Beta continu (bascule automatiquement vers Stable si plus récente)",
		"Ikuti saluran prarilis Beta berkelanjutan (otomatis beralih ke Stabil bila lebih baru)",
		"ติดตามช่องทาง Beta แบบต่อเนื่อง (สลับกลับเวอร์ชันเสถียรอัตโนมัติเมื่อมีรุ่นใหม่กว่า)",
		"Segui il canale pre-release Beta continuo (passa automaticamente a Stabile quando più recente)",
		"Śledź ciągły kanał wersji wstępnych Beta (automatycznie przełącza na wersję stabilną, gdy jest nowsza)",
		"تتبّع قناة Beta التجريبية المتجددة (تنتقل تلقائياً إلى Stable عندما يكون أحدث)",
		"Відстежувати постійний канал попереднього випуску Beta (автоматично перемикається на стабільний, коли той новіший)",
		"מעקב אחר ערוץ קדם-ההפצה המתגלגל Beta (עובר אוטומטית ל-Stable כשיוצאת גרסה חדשה יותר)",
		"Jejak saluran prakeluaran Beta berterusan (bertukar automatik ke Stabil apabila lebih baharu)",
	))
	targetVersion := fs.String("version", "", i18n.T20(
		"指定要安装或回滚的版本号 (例如 v1.2.0)",
		"指定要安裝或回復的版本號 (例如 v1.2.0)",
		"Install or roll back to a specific version (e.g. v1.2.0)",
		"インストールまたはロールバックするバージョンを指定（例: v1.2.0）",
		"Belirli bir sürümü kur veya o sürüme geri dön (örn. v1.2.0)",
		"Cài đặt hoặc quay về phiên bản cụ thể (ví dụ: v1.2.0)",
		"설치하거나 롤백할 특정 버전 지정 (예: v1.2.0)",
		"Instalar ou reverter para uma versão específica (ex.: v1.2.0)",
		"Установить или откатиться на указанную версию (напр. v1.2.0)",
		"Instalar o revertir a una versión específica (p. ej., v1.2.0)",
		"Bestimmte Version installieren oder zurücksetzen (z. B. v1.2.0)",
		"Installer ou revenir à une version spécifique (ex. v1.2.0)",
		"Pasang atau kembalikan ke versi tertentu (mis. v1.2.0)",
		"ติดตั้งหรือย้อนกลับไปยังเวอร์ชันที่ระบุ (เช่น v1.2.0)",
		"Installa o ripristina una versione specifica (es. v1.2.0)",
		"Zainstaluj lub przywróć określoną wersję (np. v1.2.0)",
		"تثبيت إصدار محدد أو الرجوع إليه (مثل v1.2.0)",
		"Встановити або відкотитися до певної версії (напр. v1.2.0)",
		"התקנה או חזרה לגרסה מסוימת (למשל v1.2.0)",
		"Pasang atau kembali ke versi tertentu (cth. v1.2.0)",
	))
	defaultP := 58900
	if deps.defaultPortFunc != nil {
		defaultP = deps.defaultPortFunc()
	}
	port := fs.Int("port", defaultP, i18n.T20(
		"用于探测本地网关是否正在运行的端口",
		"用於偵測本機閘道是否正在執行的連接埠",
		"Port used to probe whether the local gateway is running",
		"ローカルゲートウェイの稼働確認に使うポート",
		"Yerel Gateway'in çalışıp çalışmadığını denetlemek için kullanılan port",
		"Cổng dùng để kiểm tra Gateway cục bộ có đang chạy không",
		"로컬 게이트웨이 실행 여부를 확인할 포트",
		"Porta usada para verificar se o gateway local está em execução",
		"Порт для проверки работы локального шлюза",
		"Puerto usado para comprobar si el gateway local está en ejecución",
		"Port zur Prüfung, ob das lokale Gateway läuft",
		"Port utilisé pour vérifier si la passerelle locale est en cours d'exécution",
		"Port untuk memeriksa apakah gateway lokal sedang berjalan",
		"พอร์ตสำหรับตรวจสอบว่าเกตเวย์บนเครื่องกำลังทำงานอยู่หรือไม่",
		"Porta utilizzata per verificare se il gateway locale è in esecuzione",
		"Port używany do sprawdzenia, czy lokalna brama jest uruchomiona",
		"المنفذ المستخدم للتحقق مما إذا كانت البوابة المحلية قيد التشغيل",
		"Порт для перевірки, чи запущено локальний шлюз",
		"פורט המשמש לבדיקה האם השער המקומי פועל",
		"Port yang digunakan untuk menyemak sama ada get laluan tempatan sedang berjalan",
	))

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp && !opts.JSON {
			return 0
		}
		return emitUpdateError(opts, deps, cliErrInvalidArgs, err.Error(), nil)
	}
	if *port < 1 || *port > 65535 {
		return emitUpdateError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("invalid port %d (expected 1-65535)", *port), nil)
	}

	portExplicit := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "port" {
			portExplicit = true
		}
	})

	// Support optional positional arguments: `mgy update check`, `mgy update beta`, `mgy update beta check`, or `mgy update v1.2.0`
	for _, rawArg := range fs.Args() {
		arg := strings.TrimSpace(rawArg)
		if arg == "" {
			continue
		}
		switch strings.ToLower(arg) {
		case "check":
			*checkOnly = true
		case "beta":
			*betaChannel = true
		case "help":
			if opts.JSON {
				return emitUpdateError(opts, deps, cliErrInvalidArgs, "help is not supported with --json", nil)
			}
			runUpdateHelp()
			return 0
		default:
			if *targetVersion == "" {
				*targetVersion = arg
			} else if opts.JSON {
				return emitUpdateError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("unexpected argument for update: %s", arg), nil)
			}
		}
	}

	resolvedExec := ""
	if deps.resolveExecPath != nil {
		resolvedExec, _ = deps.resolveExecPath()
	}
	homebrewManaged := updater.IsHomebrewManagedPath(resolvedExec)
	wingetManaged := updater.IsWinGetManagedPath(resolvedExec)
	installSource := detectInstallSource(resolvedExec)
	trimmedTarget := strings.TrimSpace(*targetVersion)
	effectiveBeta := *betaChannel || strings.EqualFold(trimmedTarget, updater.BetaChannelTag)
	upgradeCmd := upgradeCommandForInstallSource(installSource, effectiveBeta)

	if (homebrewManaged || wingetManaged) && !*checkOnly && !*force {
		if opts.JSON {
			return emitUpdateError(
				opts,
				deps,
				cliErrPackageManaged,
				fmt.Sprintf("mgy is managed by %s; upgrade via `%s` (or pass --force to overwrite)", installSource, upgradeCmd),
				map[string]any{
					"install_source":  installSource,
					"binary_path":     resolvedExec,
					"upgrade_command": upgradeCmd,
				},
			)
		}
		if homebrewManaged {
			_, _ = fmt.Fprint(deps.stdout, formatHomebrewManagedNotice(resolvedExec))
		} else {
			_, _ = fmt.Fprint(deps.stdout, formatWinGetManagedNotice(resolvedExec))
		}
		return 0
	}

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()

	outWriter := deps.stdout
	if opts.JSON {
		outWriter = io.Discard
	}
	runFn := deps.runUpdater
	if runFn == nil {
		runFn = updater.Run
	}

	res, err := runFn(ctx, updater.Options{
		CurrentVersion: curVer,
		TargetVersion:  *targetVersion,
		Beta:           *betaChannel,
		CheckOnly:      *checkOnly,
		Force:          *force,
		Out:            outWriter,
	})
	if err != nil {
		if opts.JSON {
			errCode := classifyUpdateErrorCode(err)
			return emitUpdateError(opts, deps, errCode, err.Error(), map[string]any{
				"install_source": installSource,
			})
		}
		_, _ = fmt.Fprintf(deps.stderr, i18n.T20("❌ 更新失败: %v\n", "❌ 更新失敗: %v\n", "❌ Update failed: %v\n", "❌ 更新に失敗しました: %v\n", "❌ Güncelleme başarısız: %v\n", "❌ Cập nhật thất bại: %v\n", "❌ 업데이트에 실패했어요: %v\n", "❌ Falha na atualização: %v\n", "❌ Ошибка обновления: %v\n", "❌ Error al actualizar: %v\n", "❌ Update fehlgeschlagen: %v\n", "❌ Échec de la mise à jour : %v\n", "❌ Pembaruan gagal: %v\n", "❌ อัปเดตไม่สำเร็จ: %v\n", "❌ Aggiornamento non riuscito: %v\n", "❌ Aktualizacja nie powiodła się: %v\n", "❌ فشل التحديث: %v\n", "❌ Помилка оновлення: %v\n", "❌ העדכון נכשל: %v\n", "❌ Kemas kini gagal: %v\n"), err)
		if hint := formatUpdateNetworkHint(err, runtime.GOOS, config.DetectLocalProxy()); hint != "" {
			_, _ = fmt.Fprintln(deps.stderr, hint)
		}
		return 1
	}

	if opts.JSON {
		channel := "stable"
		if trimmedTarget != "" && !strings.EqualFold(trimmedTarget, updater.BetaChannelTag) {
			channel = "pinned"
		} else if effectiveBeta {
			channel = "beta"
		}

		var (
			gwRunning  bool
			runningVer string
			svcInst    bool
		)
		if res.Updated {
			if deps.probeRunningGateway != nil {
				runningVer, gwRunning = deps.probeRunningGateway(ctx, *port, portExplicit)
			}
			if deps.isServiceInstalled != nil {
				svcInst = deps.isServiceInstalled(ctx)
			}
		}

		targetPath := res.TargetPath
		if targetPath == "" {
			targetPath = resolvedExec
		}
		data := cliUpdateData{
			CheckOnly:        *checkOnly,
			CurrentVersion:   res.CurrentVersion,
			LatestVersion:    res.LatestVersion,
			Tag:              res.Tag,
			ReleaseTag:       res.ReleaseTag,
			Channel:          channel,
			UpToDate:         res.UpToDate,
			Updated:          res.Updated,
			InstallSource:    installSource,
			UpgradeCommand:   upgradeCmd,
			TargetPath:       targetPath,
			AssetName:        res.AssetName,
			DownloadURL:      res.DownloadURL,
			ChecksumVerified: res.ChecksumVerified,
			GatewayRunning:   gwRunning,
			RunningVersion:   updater.NormalizeVersion(runningVer),
			ServiceInstalled: svcInst,
			RestartRequired:  res.Updated && gwRunning,
		}
		if err := writeCLIJSONOK(deps.stdout, "update", data); err != nil {
			return 1
		}
		return 0
	}

	if *checkOnly {
		if res.UpToDate {
			_, _ = fmt.Fprintf(deps.stdout, i18n.T20("✅ 当前已是最新版本: v%s\n", "✅ 目前已是最新版本: v%s\n", "✅ Already up to date: v%s\n", "✅ すでに最新バージョンです: v%s\n", "✅ Zaten en güncel sürümde: v%s\n", "✅ Đã ở phiên bản mới nhất: v%s\n", "✅ 이미 최신 버전이에요: v%s\n", "✅ Já está na versão mais recente: v%s\n", "✅ Уже установлена последняя версия: v%s\n", "✅ Ya tienes la última versión: v%s\n", "✅ Bereits auf dem neuesten Stand: v%s\n", "✅ Déjà à jour : v%s\n", "✅ Sudah versi terbaru: v%s\n", "✅ เป็นเวอร์ชันล่าสุดอยู่แล้ว: v%s\n", "✅ Già aggiornato all'ultima versione: v%s\n", "✅ Masz już najnowszą wersję: v%s\n", "✅ لديك أحدث إصدار بالفعل: v%s\n", "✅ Вже встановлено останню версію: v%s\n", "✅ כבר מותקנת הגרסה העדכנית ביותר: v%s\n", "✅ Sudah versi terkini: v%s\n"), res.CurrentVersion)
		} else {
			_, _ = fmt.Fprintf(deps.stdout, i18n.T20("🆕 发现新版本: v%s (当前: v%s)\n", "🆕 發現新版本: v%s (目前: v%s)\n", "🆕 New version available: v%s (current: v%s)\n", "🆕 新しいバージョンが利用可能です: v%s（現在: v%s）\n", "🆕 Yeni sürüm mevcut: v%s (mevcut: v%s)\n", "🆕 Có phiên bản mới: v%s (hiện tại: v%s)\n", "🆕 새 버전이 있어요: v%s (현재: v%s)\n", "🆕 Nova versão disponível: v%s (atual: v%s)\n", "🆕 Доступна новая версия: v%s (текущая: v%s)\n", "🆕 Nueva versión disponible: v%s (actual: v%s)\n", "🆕 Neue Version verfügbar: v%s (aktuell: v%s)\n", "🆕 Nouvelle version disponible : v%s (actuelle : v%s)\n", "🆕 Versi baru tersedia: v%s (saat ini: v%s)\n", "🆕 พบเวอร์ชันใหม่: v%s (ปัจจุบัน: v%s)\n", "🆕 Nuova versione disponibile: v%s (attuale: v%s)\n", "🆕 Dostępna jest nowa wersja: v%s (bieżąca: v%s)\n", "🆕 يتوفر إصدار جديد: v%s (الحالي: v%s)\n", "🆕 Доступна нова версія: v%s (поточна: v%s)\n", "🆕 קיימת גרסה חדשה: v%s (נוכחית: v%s)\n", "🆕 Versi baharu tersedia: v%s (semasa: v%s)\n"), res.LatestVersion, res.CurrentVersion)
			if *betaChannel && res.ReleaseTag == updater.BetaChannelTag {
				_, _ = fmt.Fprintln(deps.stdout, i18n.T20(
					"💡 执行 `mgy update --beta` 即可安装最新测试版。",
					"💡 執行 `mgy update --beta` 即可安裝最新測試版。",
					"💡 Run `mgy update --beta` to install the latest beta build.",
					"💡 `mgy update --beta` で最新ベータ版をインストールできます。",
					"💡 En son beta sürümünü kurmak için `mgy update --beta` çalıştırın.",
					"💡 Chạy `mgy update --beta` để cài bản beta mới nhất.",
					"💡 `mgy update --beta`를 실행하면 최신 베타를 설치할 수 있어요.",
					"💡 Execute `mgy update --beta` para instalar a versão beta mais recente.",
					"💡 Выполните `mgy update --beta`, чтобы установить последнюю бета-сборку.",
					"💡 Ejecuta `mgy update --beta` para instalar la última versión beta.",
					"💡 Führe `mgy update --beta` aus, um die neueste Beta-Version zu installieren.",
					"💡 Exécutez `mgy update --beta` pour installer la dernière version bêta.",
					"💡 Jalankan `mgy update --beta` untuk memasang versi beta terbaru.",
					"💡 รัน `mgy update --beta` เพื่อติดตั้งรุ่นเบต้าล่าสุด",
					"💡 Esegui `mgy update --beta` per installare l'ultima build beta.",
					"💡 Uruchom `mgy update --beta`, aby zainstalować najnowszą kompilację beta.",
					"💡 نفّذ `mgy update --beta` لتثبيت أحدث نسخة تجريبية Beta.",
					"💡 Виконайте `mgy update --beta`, щоб встановити останню збірку Beta.",
					"💡 הרץ `mgy update --beta` כדי להתקין את גרסת ה-Beta העדכנית ביותר.",
					"💡 Jalankan `mgy update --beta` untuk memasang binaan beta terkini.",
				))
			} else {
				_, _ = fmt.Fprintln(deps.stdout, formatUpdateCheckUpgradeHintForManager(homebrewManaged, wingetManaged))
			}
		}
		return 0
	}

	if !res.Updated && res.UpToDate {
		_, _ = fmt.Fprintf(deps.stdout, i18n.T20(
			"✅ 当前已是最新版本: v%s (如需强制覆盖，可执行 `mgy update -force`)\n",
			"✅ 目前已是最新版本: v%s (如需強制覆寫，可執行 `mgy update -force`)\n",
			"✅ Already up to date: v%s (run `mgy update -force` to reinstall)\n",
			"✅ すでに最新バージョンです: v%s（強制再インストールは `mgy update -force`）\n",
			"✅ Zaten en güncel sürümde: v%s (yeniden kurmak için `mgy update -force` çalıştırın)\n",
			"✅ Đã ở phiên bản mới nhất: v%s (chạy `mgy update -force` để cài đặt lại)\n",
			"✅ 이미 최신 버전이에요: v%s (강제 재설치는 `mgy update -force` 실행)\n",
			"✅ Já está na versão mais recente: v%s (execute `mgy update -force` para reinstalar)\n",
			"✅ Уже установлена последняя версия: v%s (для переустановки выполните `mgy update -force`)\n",
			"✅ Ya tienes la última versión: v%s (ejecuta `mgy update -force` para reinstalar)\n",
			"✅ Bereits auf dem neuesten Stand: v%s (`mgy update -force` zum Neuinstallieren)\n",
			"✅ Déjà à jour : v%s (exécutez `mgy update -force` pour réinstaller)\n",
			"✅ Sudah versi terbaru: v%s (jalankan `mgy update -force` untuk memasang ulang)\n",
			"✅ เป็นเวอร์ชันล่าสุดอยู่แล้ว: v%s (รัน `mgy update -force` เพื่อติดตั้งซ้ำ)\n",
			"✅ Già aggiornato all'ultima versione: v%s (esegui `mgy update -force` per reinstallare)\n",
			"✅ Masz już najnowszą wersję: v%s (uruchom `mgy update -force`, aby zainstalować ponownie)\n",
			"✅ لديك أحدث إصدار بالفعل: v%s (نفّذ `mgy update -force` لإعادة التثبيت)\n",
			"✅ Вже встановлено останню версію: v%s (виконайте `mgy update -force` для перевстановлення)\n",
			"✅ כבר מותקנת הגרסה העדכנית ביותר: v%s (הרץ `mgy update -force` להתקנה מחדש)\n",
			"✅ Sudah versi terkini: v%s (jalankan `mgy update -force` untuk pasang semula)\n",
		), res.CurrentVersion)
		return 0
	}

	_, _ = fmt.Fprintf(deps.stdout, i18n.T20(
		"\n✅ Multigravity (mgy) 已成功更新: v%s -> v%s\n",
		"\n✅ Multigravity (mgy) 已成功更新: v%s -> v%s\n",
		"\n✅ Multigravity (mgy) updated: v%s -> v%s\n",
		"\n✅ Multigravity (mgy) を更新しました: v%s -> v%s\n",
		"\n✅ Multigravity (mgy) güncellendi: v%s -> v%s\n",
		"\n✅ Đã cập nhật Multigravity (mgy): v%s -> v%s\n",
		"\n✅ Multigravity (mgy)를 업데이트했어요: v%s -> v%s\n",
		"\n✅ Multigravity (mgy) atualizado: v%s -> v%s\n",
		"\n✅ Multigravity (mgy) обновлён: v%s -> v%s\n",
		"\n✅ Multigravity (mgy) actualizado: v%s -> v%s\n",
		"\n✅ Multigravity (mgy) aktualisiert: v%s -> v%s\n",
		"\n✅ Multigravity (mgy) mis à jour : v%s -> v%s\n",
		"\n✅ Multigravity (mgy) diperbarui: v%s -> v%s\n",
		"\n✅ อัปเดต Multigravity (mgy) เรียบร้อยแล้ว: v%s -> v%s\n",
		"\n✅ Multigravity (mgy) aggiornato: v%s -> v%s\n",
		"\n✅ Zaktualizowano Multigravity (mgy): v%s -> v%s\n",
		"\n✅ تم تحديث Multigravity (mgy): v%s -> v%s\n",
		"\n✅ Multigravity (mgy) оновлено: v%s -> v%s\n",
		"\n✅ Multigravity (mgy) עודכן: v%s -> v%s\n",
		"\n✅ Multigravity (mgy) dikemas kini: v%s -> v%s\n",
	), res.CurrentVersion, res.LatestVersion)
	_, _ = fmt.Fprintf(deps.stdout, i18n.T20("📁 可执行文件: %s\n", "📁 執行檔: %s\n", "📁 Binary: %s\n", "📁 実行ファイル: %s\n", "📁 İkili dosya: %s\n", "📁 Tệp thực thi: %s\n", "📁 실행 파일: %s\n", "📁 Binário: %s\n", "📁 Бинарный файл: %s\n", "📁 Binario: %s\n", "📁 Binärdatei: %s\n", "📁 Binaire : %s\n", "📁 Biner: %s\n", "📁 ไฟล์ไบนารี: %s\n", "📁 File binario: %s\n", "📁 Plik binarny: %s\n", "📁 الملف التنفيذي: %s\n", "📁 Виконуваний файл: %s\n", "📁 קובץ הרצה: %s\n", "📁 Fail perduaan: %s\n"), res.TargetPath)
	if res.ChecksumVerified {
		_, _ = fmt.Fprintln(deps.stdout, i18n.T20(
			"🔒 校验状态:   SHA-256 校验通过 + 二进制自检通过",
			"🔒 驗證狀態:   SHA-256 驗證通過 + 執行檔自我檢查通過",
			"🔒 Verification: SHA-256 verified + binary self-check passed",
			"🔒 検証状態:   SHA-256 検証済み + バイナリ自己診断OK",
			"🔒 Doğrulama:  SHA-256 doğrulandı + ikili dosya testi geçti",
			"🔒 Xác minh:   Đã xác minh SHA-256 + tự kiểm tra tệp thực thi đạt",
			"🔒 검증 상태:   SHA-256 검증 통과 + 바이너리 자가 점검 통과",
			"🔒 Verificação: SHA-256 verificado + autoinspeção do binário aprovada",
			"🔒 Проверка:   SHA-256 подтверждён + самопроверка пройдена",
			"🔒 Verificación: SHA-256 verificado + autocomprobación superada",
			"🔒 Prüfung:    SHA-256 verifiziert + Binär-Selbstprüfung bestanden",
			"🔒 Vérification : SHA-256 vérifié + autovérification du binaire réussie",
			"🔒 Verifikasi:  SHA-256 terverifikasi + uji mandiri biner lolos",
			"🔒 การตรวจสอบ: ผ่านการตรวจ SHA-256 และตรวจสอบไบนารีเรียบร้อย",
			"🔒 Verifica:     SHA-256 verificato + autocontrollo del binario superato",
			"🔒 Weryfikacja:  SHA-256 zweryfikowano + autotest pliku binarnego zaliczony",
			"🔒 التحقق: تم التحقق من SHA-256 + نجح الفحص الذاتي للملف التنفيذي",
			"🔒 Перевірка:  SHA-256 підтверджено + самоперевірку виконуваного файлу пройдено",
			"🔒 אימות:      SHA-256 אומת + הבדיקה העצמית של קובץ ההרצה עברה",
			"🔒 Pengesahan: SHA-256 disahkan + semakan kendiri perduaan lulus",
		))
	} else {
		_, _ = fmt.Fprintln(deps.stdout, i18n.T20(
			"🛡️  校验状态:   归档完整 + 二进制自检通过",
			"🛡️  驗證狀態:   封存檔完整 + 執行檔自我檢查通過",
			"🛡️  Verification: Archive intact + binary self-check passed",
			"🛡️  検証状態:   アーカイブ検証済み + バイナリ自己診断OK",
			"🛡️  Doğrulama:  Arşiv sağlam + ikili dosya testi geçti",
			"🛡️  Xác minh:   Gói nén nguyên vẹn + tự kiểm tra tệp thực thi đạt",
			"🛡️  검증 상태:   아카이브 무결성 확인 + 바이너리 자가 점검 통과",
			"🛡️  Verificação: Arquivo íntegro + autoinspeção do binário aprovada",
			"🛡️  Проверка:   Архив цел + самопроверка пройдена",
			"🛡️  Verificación: Archivo íntegro + autocomprobación superada",
			"🛡️  Prüfung:    Archiv intakt + Binär-Selbstprüfung bestanden",
			"🛡️  Vérification : Archive intègre + autovérification du binaire réussie",
			"🛡️  Verifikasi:  Arsip utuh + uji mandiri biner lolos",
			"🛡️  การตรวจสอบ: ไฟล์บีบอัดสมบูรณ์และตรวจสอบไบนารีผ่านแล้ว",
			"🛡️  Verifica:     Archivio integro + autocontrollo del binario superato",
			"🛡️  Weryfikacja:  Archiwum nienaruszone + autotest pliku binarnego zaliczony",
			"🛡️  التحقق: الأرشيف سليم + نجح الفحص الذاتي للملف التنفيذي",
			"🛡️  Перевірка:  Архів цілий + самоперевірку виконуваного файлу пройдено",
			"🛡️  אימות:      הארכיון תקין + הבדיקה העצמית של קובץ ההרצה עברה",
			"🛡️  Pengesahan: Arkib utuh + semakan kendiri perduaan lulus",
		))
	}

	var runningVer string
	var gwRunning bool
	if deps.probeRunningGateway != nil {
		runningVer, gwRunning = deps.probeRunningGateway(ctx, *port, portExplicit)
	}
	if gwRunning {
		svcRestartHint := i18n.T20("请重启网关以使新版本生效", "請重新啟動閘道以套用新版本", "please restart the gateway to apply the new version", "新しいバージョンを有効にするためゲートウェイを再起動してください", "yeni sürümü uygulamak için lütfen Gateway'i yeniden başlatın", "vui lòng khởi động lại Gateway để áp dụng phiên bản mới", "새 버전을 적용하려면 게이트웨이를 재시작해 주세요", "reinicie o gateway para aplicar a nova versão", "перезапустите шлюз, чтобы применить новую версию", "reinicia el gateway para aplicar la nueva versión", "starte das Gateway neu, um die neue Version anzuwenden", "veuillez redémarrer la passerelle pour appliquer la nouvelle version", "silakan mulai ulang gateway untuk menerapkan versi baru", "กรุณารีสตาร์ทเกตเวย์เพื่อใช้งานเวอร์ชันใหม่", "riavvia il gateway per applicare la nuova versione", "uruchom ponownie bramę, aby zastosować nową wersję", "يرجى إعادة تشغيل البوابة لتطبيق الإصدار الجديد", "перезапустіть шлюз, щоб застосувати нову версію", "אנא הפעל מחדש את השער כדי להחיל את הגרסה החדשה", "sila mulakan semula get laluan untuk menggunakan versi baharu")
		if deps.isServiceInstalled != nil && deps.isServiceInstalled(ctx) {
			svcRestartHint = i18n.T20("可执行 `mgy service restart` 重启后台服务使新版本生效", "可執行 `mgy service restart` 重新啟動背景服務以套用新版本", "run `mgy service restart` to restart the background service", "`mgy service restart` でバックグラウンドサービスを再起動してください", "arka plan servisini yeniden başlatmak için `mgy service restart` çalıştırın", "chạy `mgy service restart` để khởi động lại dịch vụ nền", "`mgy service restart`를 실행해 백그라운드 서비스를 재시작해 주세요", "execute `mgy service restart` para reiniciar o serviço em segundo plano", "выполните `mgy service restart` для перезапуска фоновой службы", "ejecuta `mgy service restart` para reiniciar el servicio en segundo plano", "führe `mgy service restart` aus, um den Hintergrunddienst neu zu starten", "exécutez `mgy service restart` pour redémarrer le service en arrière-plan", "jalankan `mgy service restart` untuk memulai ulang layanan latar belakang", "รัน `mgy service restart` เพื่อรีสตาร์ทบริการพื้นหลัง", "esegui `mgy service restart` per riavviare il servizio in background", "uruchom `mgy service restart`, aby ponownie uruchomić usługę w tle", "نفّذ `mgy service restart` لإعادة تشغيل الخدمة الخلفية", "виконайте `mgy service restart`, щоб перезапустити фонову службу", "הרץ `mgy service restart` כדי להפעיל מחדש את שירות הרקע", "jalankan `mgy service restart` untuk memulakan semula perkhidmatan latar belakang")
		}
		if runningVer != "" {
			_, _ = fmt.Fprintf(deps.stdout, i18n.T20(
				"💡 提示: 检测到本地网关仍在运行 (v%s, 端口 %d)，%s。\n",
				"💡 提示: 偵測到本機閘道仍在執行 (v%s, 連接埠 %d)，%s。\n",
				"💡 Tip: Local gateway is still running (v%s, port %d); %s.\n",
				"💡 ヒント: ローカルゲートウェイが稼働中です (v%s, ポート %d)。%s。\n",
				"💡 İpucu: Yerel Gateway hâlâ çalışıyor (v%s, port %d); %s.\n",
				"💡 Mẹo: Gateway cục bộ vẫn đang chạy (v%s, cổng %d); %s.\n",
				"💡 팁: 로컬 게이트웨이가 계속 실행 중이에요 (v%s, 포트 %d). %s.\n",
				"💡 Dica: O gateway local ainda está em execução (v%s, porta %d); %s.\n",
				"💡 Совет: локальный шлюз всё ещё запущен (v%s, порт %d); %s.\n",
				"💡 Consejo: el gateway local sigue en ejecución (v%s, puerto %d); %s.\n",
				"💡 Hinweis: Das lokale Gateway läuft noch (v%s, Port %d); %s.\n",
				"💡 Astuce : la passerelle locale est toujours active (v%s, port %d) ; %s.\n",
				"💡 Tip: Gateway lokal masih berjalan (v%s, port %d); %s.\n",
				"💡 เคล็ดลับ: เกตเวย์บนเครื่องยังทำงานอยู่ (v%s, พอร์ต %d) %s\n",
				"💡 Suggerimento: il gateway locale è ancora in esecuzione (v%s, porta %d); %s.\n",
				"💡 Wskazówka: lokalna brama nadal działa (v%s, port %d); %s.\n",
				"💡 تلميح: لا تزال البوابة المحلية قيد التشغيل (v%s، المنفذ %d)؛ %s.\n",
				"💡 Порада: локальний шлюз усе ще працює (v%s, порт %d); %s.\n",
				"💡 טיפ: השער המקומי עדיין פועל (v%s, פורט %d); %s.\n",
				"💡 Tip: Get laluan tempatan masih berjalan (v%s, port %d); %s.\n",
			), updater.NormalizeVersion(runningVer), *port, svcRestartHint)
		} else {
			_, _ = fmt.Fprintf(deps.stdout, i18n.T20(
				"💡 提示: 检测到本地网关仍在运行 (端口 %d)，%s。\n",
				"💡 提示: 偵測到本機閘道仍在執行 (連接埠 %d)，%s。\n",
				"💡 Tip: Local gateway is still running (port %d); %s.\n",
				"💡 ヒント: ローカルゲートウェイが稼働中です (ポート %d)。%s。\n",
				"💡 İpucu: Yerel Gateway hâlâ çalışıyor (port %d); %s.\n",
				"💡 Mẹo: Gateway cục bộ vẫn đang chạy (cổng %d); %s.\n",
				"💡 팁: 로컬 게이트웨이가 계속 실행 중이에요 (포트 %d). %s.\n",
				"💡 Dica: O gateway local ainda está em execução (porta %d); %s.\n",
				"💡 Совет: локальный шлюз всё ещё запущен (порт %d); %s.\n",
				"💡 Consejo: el gateway local sigue en ejecución (puerto %d); %s.\n",
				"💡 Hinweis: Das lokale Gateway läuft noch (Port %d); %s.\n",
				"💡 Astuce : la passerelle locale est toujours active (port %d) ; %s.\n",
				"💡 Tip: Gateway lokal masih berjalan (port %d); %s.\n",
				"💡 เคล็ดลับ: เกตเวย์บนเครื่องยังทำงานอยู่ (พอร์ต %d) %s\n",
				"💡 Suggerimento: il gateway locale è ancora in esecuzione (porta %d); %s.\n",
				"💡 Wskazówka: lokalna brama nadal działa (port %d); %s.\n",
				"💡 تلميح: لا تزال البوابة المحلية قيد التشغيل (المنفذ %d)؛ %s.\n",
				"💡 Порада: локальний шлюз усе ще працює (порт %d); %s.\n",
				"💡 טיפ: השער המקומי עדיין פועל (פורט %d); %s.\n",
				"💡 Tip: Get laluan tempatan masih berjalan (port %d); %s.\n",
			), *port, svcRestartHint)
		}
	}

	repo := updater.DefaultRepo
	if deps.repoFromEnv != nil {
		repo = deps.repoFromEnv()
	}
	isTTY := false
	if deps.isTTY != nil {
		isTTY = deps.isTTY()
	}
	nowFn := deps.now
	if nowFn == nil {
		nowFn = time.Now
	}
	dataDir := ""
	if deps.getDataDir != nil {
		dataDir = deps.getDataDir()
	}
	getenvFn := deps.getenv
	if getenvFn == nil {
		getenvFn = os.Getenv
	}
	maybePrintUpdateStarHint(
		deps.stdout,
		res,
		repo,
		isTTY,
		nowFn(),
		filepath.Join(dataDir, cliHintsStateFilename),
		getenvFn,
	)
	return 0
}

func upgradeCommandForInstallSource(installSource string, beta bool) string {
	switch installSource {
	case "homebrew":
		return "brew upgrade mgy"
	case "winget":
		return "winget upgrade GHSaiMo.Multigravity"
	default:
		if beta {
			return "mgy update --beta"
		}
		return "mgy update"
	}
}

func classifyUpdateErrorCode(err error) string {
	if err == nil {
		return cliErrInternalError
	}
	if errors.Is(err, updater.ErrInvalidVersion) {
		return cliErrInvalidArgs
	}
	if updater.IsBinaryLockedError(err) {
		return cliErrBinaryLocked
	}
	if errors.Is(err, updater.ErrPermissionDenied) || errors.Is(err, os.ErrPermission) || os.IsPermission(err) {
		return cliErrElevationRequired
	}
	if updater.IsNetworkError(err) {
		return cliErrNetworkError
	}
	return cliErrInternalError
}

func emitUpdateError(opts globalCLIOptions, deps updateDeps, code, msg string, details map[string]any) int {
	if opts.JSON {
		_ = writeCLIJSONError(deps.stdout, "update", code, msg, nil, details)
		return 1
	}
	_, _ = fmt.Fprintf(deps.stderr, "❌ %s\n", msg)
	return 1
}

func isStdoutInteractiveTTY() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func envFlagTruthy(getenv func(string) string, name string) bool {
	if getenv == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(getenv(name))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func isCLIHintEnvDisabled(getenv func(string) string) bool {
	return envFlagTruthy(getenv, "CI") ||
		envFlagTruthy(getenv, "MGY_NO_TIPS") ||
		envFlagTruthy(getenv, "MULTIGRAVITY_NO_TIPS")
}

func formatUpdateCheckUpgradeHint(homebrewManaged bool) string {
	return formatUpdateCheckUpgradeHintForManager(homebrewManaged, false)
}

func formatUpdateCheckUpgradeHintForManager(homebrewManaged, wingetManaged bool) string {
	if homebrewManaged {
		return i18n.T20(
			"🍺 检测到当前 mgy 由 Homebrew 管理，请执行 `brew upgrade mgy` 升级。",
			"🍺 偵測到目前 mgy 由 Homebrew 管理，請執行 `brew upgrade mgy` 升級。",
			"🍺 Detected Homebrew-managed mgy — run `brew upgrade mgy` to upgrade.",
			"🍺 Homebrew 管理の mgy を検出しました。`brew upgrade mgy` でアップグレードしてください。",
			"🍺 Homebrew tarafından yönetilen mgy algılandı — yükseltmek için `brew upgrade mgy` çalıştırın.",
			"🍺 Phát hiện mgy được quản lý bởi Homebrew — chạy `brew upgrade mgy` để nâng cấp.",
			"🍺 Homebrew로 관리되는 mgy가 감지되었어요 — `brew upgrade mgy`로 업그레이드해 주세요.",
			"🍺 Instalação do mgy via Homebrew detectada — execute `brew upgrade mgy` para atualizar.",
			"🍺 Обнаружен mgy под управлением Homebrew — выполните `brew upgrade mgy` для обновления.",
			"🍺 Se detectó mgy gestionado por Homebrew: ejecuta `brew upgrade mgy` para actualizar.",
			"🍺 Über Homebrew verwaltetes mgy erkannt — zum Aktualisieren `brew upgrade mgy` ausführen.",
			"🍺 Installation mgy gérée par Homebrew détectée — exécutez `brew upgrade mgy` pour mettre à jour.",
			"🍺 mgy yang dikelola Homebrew terdeteksi — jalankan `brew upgrade mgy` untuk memperbarui.",
			"🍺 ตรวจพบ mgy ที่จัดการโดย Homebrew — รัน `brew upgrade mgy` เพื่ออัปเกรด",
			"🍺 Rilevata installazione mgy gestita da Homebrew — esegui `brew upgrade mgy` per aggiornare.",
			"🍺 Wykryto instalację mgy zarządzaną przez Homebrew — uruchom `brew upgrade mgy`, aby zaktualizować.",
			"🍺 تم اكتشاف mgy مُدار عبر Homebrew — نفّذ `brew upgrade mgy` للترقية.",
			"🍺 Виявлено mgy під керуванням Homebrew — виконайте `brew upgrade mgy` для оновлення.",
			"🍺 זוהתה התקנת mgy המנוהלת דרך Homebrew — הרץ `brew upgrade mgy` לשדרוג.",
			"🍺 Pemasangan mgy yang diuruskan oleh Homebrew dikesan — jalankan `brew upgrade mgy` untuk menaik taraf.",
		)
	}
	if wingetManaged {
		return i18n.T20(
			"📦 检测到当前 mgy 由 WinGet 管理，请执行 `winget upgrade GHSaiMo.Multigravity` 升级。",
			"📦 偵測到目前 mgy 由 WinGet 管理，請執行 `winget upgrade GHSaiMo.Multigravity` 升級。",
			"📦 Detected WinGet-managed mgy — run `winget upgrade GHSaiMo.Multigravity` to upgrade.",
			"📦 WinGet 管理の mgy を検出しました。`winget upgrade GHSaiMo.Multigravity` でアップグレードしてください。",
			"📦 WinGet tarafından yönetilen mgy algılandı — yükseltmek için `winget upgrade GHSaiMo.Multigravity` çalıştırın.",
			"📦 Phát hiện mgy được quản lý bởi WinGet — chạy `winget upgrade GHSaiMo.Multigravity` để nâng cấp.",
			"📦 WinGet으로 관리되는 mgy가 감지되었어요 — `winget upgrade GHSaiMo.Multigravity`로 업그레이드해 주세요.",
			"📦 Instalação do mgy via WinGet detectada — execute `winget upgrade GHSaiMo.Multigravity` para atualizar.",
			"📦 Обнаружен mgy под управлением WinGet — выполните `winget upgrade GHSaiMo.Multigravity` для обновления.",
			"📦 Se detectó mgy gestionado por WinGet: ejecuta `winget upgrade GHSaiMo.Multigravity` para actualizar.",
			"📦 Über WinGet verwaltetes mgy erkannt — zum Aktualisieren `winget upgrade GHSaiMo.Multigravity` ausführen.",
			"📦 Installation mgy gérée par WinGet détectée — exécutez `winget upgrade GHSaiMo.Multigravity` pour mettre à jour.",
			"📦 mgy yang dikelola WinGet terdeteksi — jalankan `winget upgrade GHSaiMo.Multigravity` untuk memperbarui.",
			"📦 ตรวจพบ mgy ที่จัดการโดย WinGet — รัน `winget upgrade GHSaiMo.Multigravity` เพื่ออัปเกรด",
			"📦 Rilevata installazione mgy gestita da WinGet — esegui `winget upgrade GHSaiMo.Multigravity` per aggiornare.",
			"📦 Wykryto instalację mgy zarządzaną przez WinGet — uruchom `winget upgrade GHSaiMo.Multigravity`, aby zaktualizować.",
			"📦 تم اكتشاف mgy مُدار عبر WinGet — نفّذ `winget upgrade GHSaiMo.Multigravity` للترقية.",
			"📦 Виявлено mgy під керуванням WinGet — виконайте `winget upgrade GHSaiMo.Multigravity` для оновлення.",
			"📦 זוהתה התקנת mgy המנוהלת דרך WinGet — הרץ `winget upgrade GHSaiMo.Multigravity` לשדרוג.",
			"📦 Pemasangan mgy yang diuruskan oleh WinGet dikesan — jalankan `winget upgrade GHSaiMo.Multigravity` untuk menaik taraf.",
		)
	}
	return i18n.T20(
		"💡 执行 `mgy update` 即可一键升级。",
		"💡 執行 `mgy update` 即可一鍵升級。",
		"💡 Run `mgy update` to upgrade.",
		"💡 `mgy update` を実行してアップグレードできます。",
		"💡 Yükseltmek için `mgy update` çalıştırın.",
		"💡 Chạy `mgy update` để nâng cấp.",
		"💡 `mgy update`를 실행하면 바로 업그레이드할 수 있어요.",
		"💡 Execute `mgy update` para atualizar.",
		"💡 Выполните `mgy update` для обновления.",
		"💡 Ejecuta `mgy update` para actualizar.",
		"💡 Führe `mgy update` zum Aktualisieren aus.",
		"💡 Exécutez `mgy update` pour mettre à jour.",
		"💡 Jalankan `mgy update` untuk memperbarui.",
		"💡 รัน `mgy update` เพื่ออัปเกรดทันที",
		"💡 Esegui `mgy update` per aggiornare.",
		"💡 Uruchom `mgy update`, aby zaktualizować.",
		"💡 نفّذ `mgy update` للترقية.",
		"💡 Виконайте `mgy update`, щоб оновити.",
		"💡 הרץ `mgy update` כדי לשדרג.",
		"💡 Jalankan `mgy update` untuk menaik taraf.",
	)
}

func formatHomebrewManagedNotice(targetPath string) string {
	return fmt.Sprintf(i18n.T20(
		"🍺 检测到当前 mgy 由 Homebrew 管理：\n   %s\n\n请使用 Homebrew 升级以避免破坏 Cellar 状态：\n   brew upgrade mgy\n\n提示：仅检查最新版本可执行 `mgy update -check`；如确需强行覆盖当前二进制可执行 `mgy update -force`。\n",
		"🍺 偵測到目前 mgy 由 Homebrew 管理：\n   %s\n\n請使用 Homebrew 升級以避免破壞 Cellar 狀態：\n   brew upgrade mgy\n\n提示：僅檢查最新版本可執行 `mgy update -check`；如確需強行覆寫目前執行檔可執行 `mgy update -force`。\n",
		"🍺 Detected Homebrew-managed mgy installation:\n   %s\n\nPlease upgrade via Homebrew to keep your Cellar consistent:\n   brew upgrade mgy\n\nTip: Run `mgy update -check` to check for updates, or `mgy update -force` to overwrite anyway.\n",
		"🍺 Homebrew で管理されている mgy を検出しました：\n   %s\n\nCellar の整合性を保つため、Homebrew でアップグレードしてください：\n   brew upgrade mgy\n\nヒント：更新確認のみは `mgy update -check`、強制上書きは `mgy update -force` を使用してください。\n",
		"🍺 Homebrew tarafından yönetilen mgy kurulumu algılandı:\n   %s\n\nCellar tutarlılığını korumak için lütfen Homebrew ile yükseltin:\n   brew upgrade mgy\n\nİpucu: Güncellemeleri denetlemek için `mgy update -check`, yine de üzerine yazmak için `mgy update -force` çalıştırın.\n",
		"🍺 Phát hiện bản cài mgy do Homebrew quản lý:\n   %s\n\nVui lòng nâng cấp qua Homebrew để giữ trạng thái Cellar nhất quán:\n   brew upgrade mgy\n\nMẹo: Chạy `mgy update -check` để kiểm tra bản cập nhật, hoặc `mgy update -force` để ghi đè.\n",
		"🍺 Homebrew로 관리되는 mgy 설치가 감지되었어요:\n   %s\n\nCellar 일관성을 유지하려면 Homebrew로 업그레이드해 주세요:\n   brew upgrade mgy\n\n팁: 업데이트 확인만 하려면 `mgy update -check`, 강제로 덮어쓰려면 `mgy update -force`를 실행하세요.\n",
		"🍺 Instalação do mgy gerenciada pelo Homebrew detectada:\n   %s\n\nAtualize pelo Homebrew para manter o Cellar consistente:\n   brew upgrade mgy\n\nDica: Execute `mgy update -check` para verificar atualizações ou `mgy update -force` para sobrescrever mesmo assim.\n",
		"🍺 Обнаружена установка mgy под управлением Homebrew:\n   %s\n\nОбновите через Homebrew, чтобы сохранить целостность Cellar:\n   brew upgrade mgy\n\nСовет: `mgy update -check` только проверяет обновления, а `mgy update -force` принудительно перезапишет файл.\n",
		"🍺 Se detectó una instalación de mgy gestionada por Homebrew:\n   %s\n\nActualiza con Homebrew para mantener tu Cellar consistente:\n   brew upgrade mgy\n\nConsejo: ejecuta `mgy update -check` para comprobar actualizaciones o `mgy update -force` para sobrescribir.\n",
		"🍺 Homebrew-verwaltete mgy-Installation erkannt:\n   %s\n\nBitte über Homebrew aktualisieren, um den Cellar konsistent zu halten:\n   brew upgrade mgy\n\nTipp: `mgy update -check` prüft nur auf Updates, `mgy update -force` überschreibt trotzdem.\n",
		"🍺 Installation mgy gérée par Homebrew détectée :\n   %s\n\nVeuillez mettre à jour via Homebrew pour préserver la cohérence de Cellar :\n   brew upgrade mgy\n\nAstuce : exécutez `mgy update -check` pour vérifier les mises à jour, ou `mgy update -force` pour forcer le remplacement.\n",
		"🍺 Pemasangan mgy yang dikelola Homebrew terdeteksi:\n   %s\n\nHarap perbarui lewat Homebrew agar status Cellar tetap konsisten:\n   brew upgrade mgy\n\nTip: Jalankan `mgy update -check` untuk memeriksa pembaruan, atau `mgy update -force` untuk menimpa paksa.\n",
		"🍺 ตรวจพบการติดตั้ง mgy ที่จัดการโดย Homebrew:\n   %s\n\nกรุณาอัปเกรดผ่าน Homebrew เพื่อรักษาสถานะ Cellar ให้สมบูรณ์:\n   brew upgrade mgy\n\nเคล็ดลับ: รัน `mgy update -check` เพื่อตรวจสอบอัปเดตเท่านั้น หรือ `mgy update -force` เพื่อบังคับเขียนทับ\n",
		"🍺 Rilevata installazione mgy gestita da Homebrew:\n   %s\n\nAggiorna tramite Homebrew per mantenere coerente Cellar:\n   brew upgrade mgy\n\nSuggerimento: esegui `mgy update -check` per controllare gli aggiornamenti o `mgy update -force` per sovrascrivere comunque.\n",
		"🍺 Wykryto instalację mgy zarządzaną przez Homebrew:\n   %s\n\nZaktualizuj przez Homebrew, aby zachować spójność Cellar:\n   brew upgrade mgy\n\nWskazówka: uruchom `mgy update -check`, aby sprawdzić aktualizacje, lub `mgy update -force`, aby mimo to nadpisać.\n",
		"🍺 تم اكتشاف تثبيت mgy مُدار عبر Homebrew:\n   %s\n\nيرجى الترقية عبر Homebrew للحفاظ على اتساق Cellar:\n   brew upgrade mgy\n\nتلميح: نفّذ `mgy update -check` للتحقق من التحديثات، أو `mgy update -force` للكتابة فوقه على أي حال.\n",
		"🍺 Виявлено встановлення mgy під керуванням Homebrew:\n   %s\n\nОновіть через Homebrew, щоб зберегти цілісність Cellar:\n   brew upgrade mgy\n\nПорада: виконайте `mgy update -check` для перевірки оновлень або `mgy update -force`, щоб усе одно перезаписати.\n",
		"🍺 זוהתה התקנת mgy המנוהלת דרך Homebrew:\n   %s\n\nאנא שדרג דרך Homebrew כדי לשמור על עקביות ה-Cellar:\n   brew upgrade mgy\n\nטיפ: הרץ `mgy update -check` לבדיקת עדכונים, או `mgy update -force` כדי לדרוס בכל זאת.\n",
		"🍺 Pemasangan mgy yang diuruskan oleh Homebrew dikesan:\n   %s\n\nSila naik taraf melalui Homebrew untuk mengekalkan konsistensi Cellar:\n   brew upgrade mgy\n\nTip: Jalankan `mgy update -check` untuk menyemak kemas kini, atau `mgy update -force` untuk menimpa juga.\n",
	), targetPath)
}

func formatWinGetManagedNotice(targetPath string) string {
	return fmt.Sprintf(i18n.T20(
		"📦 检测到当前 mgy 由 WinGet 管理：\n   %s\n\n请使用 WinGet 升级以避免破坏包管理状态：\n   winget upgrade GHSaiMo.Multigravity\n\n提示：仅检查最新版本可执行 `mgy update -check`；如确需强行覆盖当前二进制可执行 `mgy update -force`。\n",
		"📦 偵測到目前 mgy 由 WinGet 管理：\n   %s\n\n請使用 WinGet 升級以避免破壞套件管理狀態：\n   winget upgrade GHSaiMo.Multigravity\n\n提示：僅檢查最新版本可執行 `mgy update -check`；如確需強行覆寫目前執行檔可執行 `mgy update -force`。\n",
		"📦 Detected WinGet-managed mgy installation:\n   %s\n\nPlease upgrade via WinGet to keep package state consistent:\n   winget upgrade GHSaiMo.Multigravity\n\nTip: Run `mgy update -check` to check for updates, or `mgy update -force` to overwrite anyway.\n",
		"📦 WinGet で管理されている mgy を検出しました：\n   %s\n\nパッケージ管理の整合性を保つため、WinGet でアップグレードしてください：\n   winget upgrade GHSaiMo.Multigravity\n\nヒント：更新確認のみは `mgy update -check`、強制上書きは `mgy update -force` を使用してください。\n",
		"📦 WinGet tarafından yönetilen mgy kurulumu algılandı:\n   %s\n\nPaket durumunu tutarlı tutmak için lütfen WinGet ile yükseltin:\n   winget upgrade GHSaiMo.Multigravity\n\nİpucu: Güncellemeleri denetlemek için `mgy update -check`, yine de üzerine yazmak için `mgy update -force` çalıştırın.\n",
		"📦 Phát hiện bản cài mgy do WinGet quản lý:\n   %s\n\nVui lòng nâng cấp qua WinGet để giữ trạng thái gói nhất quán:\n   winget upgrade GHSaiMo.Multigravity\n\nMẹo: Chạy `mgy update -check` để kiểm tra bản cập nhật, hoặc `mgy update -force` để ghi đè.\n",
		"📦 WinGet으로 관리되는 mgy 설치가 감지되었어요:\n   %s\n\n패키지 상태를 일관되게 유지하려면 WinGet으로 업그레이드해 주세요:\n   winget upgrade GHSaiMo.Multigravity\n\n팁: 업데이트 확인만 하려면 `mgy update -check`, 강제로 덮어쓰려면 `mgy update -force`를 실행하세요.\n",
		"📦 Instalação do mgy gerenciada pelo WinGet detectada:\n   %s\n\nAtualize pelo WinGet para manter o estado dos pacotes consistente:\n   winget upgrade GHSaiMo.Multigravity\n\nDica: Execute `mgy update -check` para verificar atualizações ou `mgy update -force` para sobrescrever mesmo assim.\n",
		"📦 Обнаружена установка mgy под управлением WinGet:\n   %s\n\nОбновите через WinGet, чтобы сохранить целостность пакетов:\n   winget upgrade GHSaiMo.Multigravity\n\nСовет: `mgy update -check` только проверяет обновления, а `mgy update -force` принудительно перезапишет файл.\n",
		"📦 Se detectó una instalación de mgy gestionada por WinGet:\n   %s\n\nActualiza con WinGet para mantener el estado de paquetes consistente:\n   winget upgrade GHSaiMo.Multigravity\n\nConsejo: ejecuta `mgy update -check` para comprobar actualizaciones o `mgy update -force` para sobrescribir.\n",
		"📦 WinGet-verwaltete mgy-Installation erkannt:\n   %s\n\nBitte über WinGet aktualisieren, um den Paketstatus konsistent zu halten:\n   winget upgrade GHSaiMo.Multigravity\n\nTipp: `mgy update -check` prüft nur auf Updates, `mgy update -force` überschreibt trotzdem.\n",
		"📦 Installation mgy gérée par WinGet détectée :\n   %s\n\nVeuillez mettre à jour via WinGet pour préserver la cohérence des paquets :\n   winget upgrade GHSaiMo.Multigravity\n\nAstuce : exécutez `mgy update -check` pour vérifier les mises à jour, ou `mgy update -force` pour forcer le remplacement.\n",
		"📦 Pemasangan mgy yang dikelola WinGet terdeteksi:\n   %s\n\nHarap perbarui lewat WinGet agar status paket tetap konsisten:\n   winget upgrade GHSaiMo.Multigravity\n\nTip: Jalankan `mgy update -check` untuk memeriksa pembaruan, atau `mgy update -force` untuk menimpa paksa.\n",
		"📦 ตรวจพบการติดตั้ง mgy ที่จัดการโดย WinGet:\n   %s\n\nกรุณาอัปเกรดผ่าน WinGet เพื่อรักษาสถานะแพ็กเกจให้สมบูรณ์:\n   winget upgrade GHSaiMo.Multigravity\n\nเคล็ดลับ: รัน `mgy update -check` เพื่อตรวจสอบอัปเดตเท่านั้น หรือ `mgy update -force` เพื่อบังคับเขียนทับ\n",
		"📦 Rilevata installazione mgy gestita da WinGet:\n   %s\n\nAggiorna tramite WinGet per mantenere coerente lo stato del pacchetto:\n   winget upgrade GHSaiMo.Multigravity\n\nSuggerimento: esegui `mgy update -check` per controllare gli aggiornamenti o `mgy update -force` per sovrascrivere comunque.\n",
		"📦 Wykryto instalację mgy zarządzaną przez WinGet:\n   %s\n\nZaktualizuj przez WinGet, aby zachować spójność pakietów:\n   winget upgrade GHSaiMo.Multigravity\n\nWskazówka: uruchom `mgy update -check`, aby sprawdzić aktualizacje, lub `mgy update -force`, aby mimo to nadpisać.\n",
		"📦 تم اكتشاف تثبيت mgy مُدار عبر WinGet:\n   %s\n\nيرجى الترقية عبر WinGet للحفاظ على اتساق حالة الحزم:\n   winget upgrade GHSaiMo.Multigravity\n\nتلميح: نفّذ `mgy update -check` للتحقق من التحديثات، أو `mgy update -force` للكتابة فوقه على أي حال.\n",
		"📦 Виявлено встановлення mgy під керуванням WinGet:\n   %s\n\nОновіть через WinGet, щоб зберегти цілісність стану пакетів:\n   winget upgrade GHSaiMo.Multigravity\n\nПорада: виконайте `mgy update -check` для перевірки оновлень або `mgy update -force`, щоб усе одно перезаписати.\n",
		"📦 זוהתה התקנת mgy המנוהלת דרך WinGet:\n   %s\n\nאנא שדרג דרך WinGet כדי לשמור על עקביות מצב החבילות:\n   winget upgrade GHSaiMo.Multigravity\n\nטיפ: הרץ `mgy update -check` לבדיקת עדכונים, או `mgy update -force` כדי לדרוס בכל זאת.\n",
		"📦 Pemasangan mgy yang diuruskan oleh WinGet dikesan:\n   %s\n\nSila naik taraf melalui WinGet untuk mengekalkan konsistensi status pakej:\n   winget upgrade GHSaiMo.Multigravity\n\nTip: Jalankan `mgy update -check` untuk menyemak kemas kini, atau `mgy update -force` untuk menimpa juga.\n",
	), targetPath)
}

func formatUpdateNetworkHint(err error, goos string, proxyURL *url.URL) string {
	if !updater.IsNetworkError(err) {
		return ""
	}
	if proxyURL != nil && strings.TrimSpace(proxyURL.Host) != "" {
		scheme := strings.TrimSpace(proxyURL.Scheme)
		if scheme == "" {
			scheme = "http"
		}
		// Omit any embedded credentials before printing to stderr.
		proxyDisplay := scheme + "://" + proxyURL.Host
		return fmt.Sprintf(i18n.T20(
			"💡 排查建议: 请检查网络与代理设置（当前已检测到代理 %s）；若处于规则模式，请确认 github.com / githubusercontent.com 走代理，或尝试开启 TUN、切换全局模式 / 更换节点后重试。",
			"💡 排查建議: 請檢查網路與代理設定（目前已偵測到代理 %s）；若處於規則模式，請確認 github.com / githubusercontent.com 走代理，或嘗試開啟 TUN、切換全域模式 / 更換節點後重試。",
			"💡 Tip: Check your network and proxy settings (detected %s). If using rule mode, ensure github.com and githubusercontent.com are proxied, or try enabling TUN / Global mode or switching nodes before retrying.",
			"💡 ヒント: ネットワークとプロキシ設定を確認してください（検出済み: %s）。ルールモードの場合は github.com / githubusercontent.com をプロキシ対象にするか、TUN・グローバルモードへの切替またはノード変更をお試しください。",
			"💡 İpucu: Ağ ve proxy ayarlarınızı kontrol edin (algılanan: %s). Kural modundaysanız github.com ve githubusercontent.com adreslerinin proxy'den geçtiğinden emin olun veya TUN / Global modu açıp tekrar deneyin.",
			"💡 Mẹo: Kiểm tra mạng và cài đặt proxy (đã phát hiện %s). Nếu dùng chế độ quy tắc, hãy đảm bảo github.com và githubusercontent.com đi qua proxy, hoặc thử bật TUN / chế độ Toàn cục hay đổi máy chủ rồi thử lại.",
			"💡 팁: 네트워크와 프록시 설정을 확인해 주세요 (감지됨: %s). 규칙 모드라면 github.com과 githubusercontent.com이 프록시를 통하도록 설정하거나 TUN / 글로벌 모드를 켜고 다시 시도해 보세요.",
			"💡 Dica: Verifique sua rede e configurações de proxy (detectado: %s). No modo de regras, garanta que github.com e githubusercontent.com passem pelo proxy, ou tente ativar TUN / modo Global ou trocar de servidor.",
			"💡 Совет: проверьте сеть и настройки прокси (обнаружен %s). В режиме правил убедитесь, что github.com и githubusercontent.com идут через прокси, либо включите TUN / Global режим и повторите.",
			"💡 Consejo: revisa tu red y configuración de proxy (detectado %s). En modo reglas, asegúrate de enrutar github.com y githubusercontent.com por proxy, o prueba activar TUN / modo Global y reintentar.",
			"💡 Tipp: Prüfe Netzwerk- und Proxy-Einstellungen (erkannt: %s). Stelle im Regelmodus sicher, dass github.com und githubusercontent.com über den Proxy laufen, oder aktiviere TUN / Global-Modus.",
			"💡 Astuce : vérifiez vos paramètres réseau et proxy (détecté : %s). En mode règles, assurez-vous que github.com et githubusercontent.com passent par le proxy, ou essayez le mode TUN / Global.",
			"💡 Tip: Periksa jaringan dan pengaturan proxy Anda (terdeteksi %s). Jika memakai mode aturan, pastikan github.com dan githubusercontent.com melewati proxy, atau coba aktifkan TUN / mode Global.",
			"💡 เคล็ดลับ: กรุณาตรวจสอบเครือข่ายและการตั้งค่าพร็อกซี (ตรวจพบ %s) หากใช้โหมดกฎ โปรดตรวจสอบให้ github.com และ githubusercontent.com ผ่านพร็อกซี หรือลองเปิด TUN / โหมด Global แล้วลองใหม่",
			"💡 Suggerimento: verifica la rete e le impostazioni proxy (rilevato %s). In modalità regole, assicurati che github.com e githubusercontent.com passino dal proxy, oppure prova la modalità TUN / Global o cambia nodo prima di riprovare.",
			"💡 Wskazówka: sprawdź ustawienia sieci i proxy (wykryto %s). W trybie reguł upewnij się, że github.com i githubusercontent.com przechodzą przez proxy, lub spróbuj włączyć tryb TUN / Global albo zmienić węzeł.",
			"💡 تلميح: تحقق من إعدادات الشبكة والوكيل (تم اكتشاف %s). عند استخدام وضع القواعد، تأكد من توجيه github.com وgithubusercontent.com، أو جرّب تفعيل TUN / الوضع الشامل أو تبديل العقد ثم أعد المحاولة.",
			"💡 Порада: перевірте налаштування мережі та проксі (виявлено %s). У режимі правил переконайтеся, що github.com і githubusercontent.com працюють через проксі, або спробуйте ввімкнути TUN / глобальний режим чи змінити вузол і повторіть спробу.",
			"💡 טיפ: בדוק את הגדרות הרשת והפרוקסי שלך (זוהה %s). במצב כללים, ודא ש-github.com ו-githubusercontent.com עוברים דרך הפרוקסי, או נסה להפעיל TUN / מצב גלובלי או להחליף צומת לפני שתנסה שוב.",
			"💡 Tip: Semak tetapan rangkaian dan proksi anda (dikesan %s). Jika menggunakan mod peraturan, pastikan github.com dan githubusercontent.com melalui proksi, atau cuba dayakan TUN / mod Global atau tukar nod sebelum mencuba lagi.",
		), proxyDisplay)
	}

	envExample := "HTTPS_PROXY=http://127.0.0.1:7890 mgy update"
	if strings.EqualFold(strings.TrimSpace(goos), "windows") {
		envExample = `$env:HTTPS_PROXY="http://127.0.0.1:7890"; mgy update`
	}
	return fmt.Sprintf(i18n.T20(
		"💡 排查建议: 请检查网络连接与代理设置（未检测到本地代理），可开启代理 / TUN 或全局模式，也可手动指定 HTTPS_PROXY（如 %s）后重试。",
		"💡 排查建議: 請檢查網路連線與代理設定（未偵測到本機代理），可開啟代理 / TUN 或全域模式，也可手動指定 HTTPS_PROXY（如 %s）後重試。",
		"💡 Tip: Check your network connection and proxy settings (no local proxy detected). Try enabling a proxy, TUN, or Global mode, or set HTTPS_PROXY (e.g. %s) and retry.",
		"💡 ヒント: ネットワーク接続とプロキシ設定を確認してください（ローカルプロキシ未検出）。プロキシ・TUN・グローバルモードを有効にするか、HTTPS_PROXY（例: %s）を指定して再試行してください。",
		"💡 İpucu: Ağ bağlantınızı ve proxy ayarlarınızı kontrol edin (yerel proxy algılanmadı). Proxy, TUN veya Global modu açın ya da HTTPS_PROXY (örn. %s) ayarlayıp tekrar deneyin.",
		"💡 Mẹo: Kiểm tra kết nối mạng và cài đặt proxy (không phát hiện proxy cục bộ). Thử bật proxy, TUN hoặc chế độ Toàn cục, hay đặt HTTPS_PROXY (ví dụ: %s) rồi thử lại.",
		"💡 팁: 네트워크 연결과 프록시 설정을 확인해 주세요 (로컬 프록시 미감지). 프록시, TUN 또는 글로벌 모드를 켜거나 HTTPS_PROXY(예: %s)를 지정한 뒤 다시 시도해 보세요.",
		"💡 Dica: Verifique sua conexão de rede e configurações de proxy (nenhum proxy local detectado). Tente ativar um proxy, TUN ou modo Global, ou defina HTTPS_PROXY (ex.: %s) e tente novamente.",
		"💡 Совет: проверьте подключение к сети и прокси (локальный прокси не найден). Включите прокси / TUN / Global или задайте HTTPS_PROXY (напр. %s) и повторите.",
		"💡 Consejo: revisa tu conexión y proxy (no se detectó proxy local). Prueba activar un proxy, TUN o modo Global, o define HTTPS_PROXY (p. ej., %s) y reintenta.",
		"💡 Tipp: Prüfe Netzwerkverbindung und Proxy (kein lokaler Proxy erkannt). Aktiviere einen Proxy, TUN oder Global-Modus oder setze HTTPS_PROXY (z. B. %s) und versuche es erneut.",
		"💡 Astuce : vérifiez votre connexion réseau et vos paramètres proxy (aucun proxy local détecté). Essayez d'activer un proxy, le mode TUN ou Global, ou définissez HTTPS_PROXY (ex. %s) puis réessayez.",
		"💡 Tip: Periksa koneksi jaringan dan pengaturan proxy Anda (tidak ada proxy lokal terdeteksi). Coba aktifkan proxy, TUN, atau mode Global, atau atur HTTPS_PROXY (mis. %s) lalu coba lagi.",
		"💡 เคล็ดลับ: กรุณาตรวจสอบการเชื่อมต่อเครือข่ายและพร็อกซี (ไม่พบพร็อกซีบนเครื่อง) ลองเปิดพร็อกซี TUN หรือโหมด Global หรือกำหนด HTTPS_PROXY (เช่น %s) แล้วลองใหม่",
		"💡 Suggerimento: verifica la connessione di rete e le impostazioni proxy (nessun proxy locale rilevato). Prova ad attivare un proxy, la modalità TUN o Global, oppure imposta HTTPS_PROXY (es. %s) e riprova.",
		"💡 Wskazówka: sprawdź połączenie sieciowe i ustawienia proxy (nie wykryto lokalnego proxy). Spróbuj włączyć proxy, tryb TUN lub Global, albo ustaw HTTPS_PROXY (np. %s) i spróbuj ponownie.",
		"💡 تلميح: تحقق من اتصال الشبكة وإعدادات الوكيل (لم يتم اكتشاف وكيل محلي). جرّب تفعيل وكيل أو TUN أو الوضع الشامل، أو اضبط HTTPS_PROXY (مثل %s) ثم أعد المحاولة.",
		"💡 Порада: перевірте підключення до мережі та налаштування проксі (локальний проксі не виявлено). Спробуйте ввімкнути проксі, TUN або глобальний режим, чи вкажіть HTTPS_PROXY (напр. %s) і повторіть спробу.",
		"💡 טיפ: בדוק את חיבור הרשת והגדרות הפרוקסי שלך (לא זוהה פרוקסי מקומי). נסה להפעיל פרוקסי, TUN או מצב גלובלי, או הגדר HTTPS_PROXY (למשל %s) ונסה שוב.",
		"💡 Tip: Semak sambungan rangkaian dan tetapan proksi anda (tiada proksi tempatan dikesan). Cuba dayakan proksi, TUN, atau mod Global, atau tetapkan HTTPS_PROXY (cth. %s) dan cuba lagi.",
	), envExample)
}

func formatUpdateStarHint() string {
	return "\n" + i18n.T20(
		"⭐ 觉得 Multigravity 好用？欢迎点个 Star 支持开源与免费中继：\n   "+updateStarRepoURL+"\n",
		"⭐ 覺得 Multigravity 好用？歡迎點個 Star 支持開源與免費中繼：\n   "+updateStarRepoURL+"\n",
		"⭐ Finding Multigravity useful? A GitHub star helps keep this MIT project & free relays going:\n   "+updateStarRepoURL+"\n",
		"⭐ Multigravity が役立っていますか？GitHub のスターが開発と無料リレー維持の励みになります：\n   "+updateStarRepoURL+"\n",
		"⭐ Multigravity işinize yarıyor mu? GitHub yıldızı bu MIT projesini ve ücretsiz Relay'leri destekler:\n   "+updateStarRepoURL+"\n",
		"⭐ Thấy Multigravity hữu ích? Một ngôi sao trên GitHub giúp duy trì dự án MIT & các relay miễn phí:\n   "+updateStarRepoURL+"\n",
		"⭐ Multigravity가 유용하셨나요? GitHub 스타는 이 MIT 프로젝트와 무료 릴레이 유지에 큰 힘이 돼요:\n   "+updateStarRepoURL+"\n",
		"⭐ Achou o Multigravity útil? Uma estrela no GitHub ajuda a manter este projeto MIT e os relays gratuitos:\n   "+updateStarRepoURL+"\n",
		"⭐ Нравится Multigravity? Звезда на GitHub помогает развивать проект и бесплатные релеи:\n   "+updateStarRepoURL+"\n",
		"⭐ ¿Te resulta útil Multigravity? Una estrella en GitHub ayuda a mantener este proyecto MIT y los relays gratuitos:\n   "+updateStarRepoURL+"\n",
		"⭐ Hilft dir Multigravity? Ein GitHub-Stern unterstützt dieses MIT-Projekt und die kostenlosen Relays:\n   "+updateStarRepoURL+"\n",
		"⭐ Multigravity vous est utile ? Une étoile sur GitHub soutient ce projet MIT et les relais gratuits :\n   "+updateStarRepoURL+"\n",
		"⭐ Merasa Multigravity bermanfaat? Bintang di GitHub membantu menjaga proyek MIT ini dan Relay gratis tetap berjalan:\n   "+updateStarRepoURL+"\n",
		"⭐ ชอบ Multigravity ไหม? กดดาวบน GitHub เพื่อสนับสนุนโปรเจกต์โอเพนซอร์ส MIT และ Relay ฟรี:\n   "+updateStarRepoURL+"\n",
		"⭐ Trovi utile Multigravity? Una stella su GitHub aiuta a sostenere questo progetto MIT e i Relay gratuiti:\n   "+updateStarRepoURL+"\n",
		"⭐ Multigravity jest dla Ciebie pomocne? Gwiazdka na GitHubie wspiera ten projekt MIT i darmowe serwery Relay:\n   "+updateStarRepoURL+"\n",
		"⭐ هل وجدت Multigravity مفيداً؟ نجمة على GitHub تساعد في استمرار هذا المشروع المفتوح وخوادم Relay المجانية:\n   "+updateStarRepoURL+"\n",
		"⭐ Вважаєте Multigravity корисним? Зірка на GitHub допомагає підтримувати цей MIT-проєкт і безкоштовні релеї:\n   "+updateStarRepoURL+"\n",
		"⭐ Multigravity שימושי עבורך? כוכב ב-GitHub עוזר לשמר את פרויקט ה-MIT הזה ואת שרתי ה-Relay החינמיים:\n   "+updateStarRepoURL+"\n",
		"⭐ Mendapati Multigravity berguna? Bintang di GitHub membantu mengekalkan projek MIT ini dan relay percuma terus berjalan:\n   "+updateStarRepoURL+"\n",
	)
}

func formatFirstPairCommunityHint() string {
	return "\n" + i18n.T20(
		"⭐ 首次配对成功！欢迎点 Star 支持开源，或加入交流群: "+updateStarRepoURL+" · 💬 "+firstPairWeChatURL+"\n",
		"⭐ 首次配對成功！歡迎點 Star 支持開源，或加入社群交流: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ First device paired! Star on GitHub or join @mgyapp: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ 初回ペアリング完了！GitHub スターや @mgyapp コミュニティもお気軽に: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ İlk cihaz eşleştirildi! GitHub'da yıldız verin veya @mgyapp topluluğuna katılın: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ Đã ghép nối thiết bị đầu tiên! Tặng sao trên GitHub hoặc tham gia @mgyapp: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ 첫 기기 페어링 완료! GitHub 스타나 @mgyapp 커뮤니티에도 함께해 보세요: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ Primeiro dispositivo pareado! Dê uma estrela no GitHub ou entre em @mgyapp: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ Первое устройство сопряжено! Поставьте звезду на GitHub или присоединяйтесь к @mgyapp: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ ¡Primer dispositivo vinculado! Danos una estrella en GitHub o únete a @mgyapp: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ Erstes Gerät gekoppelt! Gib uns einen Stern auf GitHub oder tritt @mgyapp bei: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ Premier appareil appairé ! Ajoutez une étoile sur GitHub ou rejoignez @mgyapp : "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ Perangkat pertama terpasang! Beri bintang di GitHub atau gabung @mgyapp: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ จับคู่อุปกรณ์เครื่องแรกสำเร็จแล้ว! กดดาวบน GitHub หรือเข้าร่วม @mgyapp: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ Primo dispositivo associato! Lascia una stella su GitHub o unisciti a @mgyapp: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ Sparowano pierwsze urządzenie! Zostaw gwiazdkę na GitHubie lub dołącz do @mgyapp: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ تم إقران أول جهاز! امنحنا نجمة على GitHub أو انضم إلى @mgyapp: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ Перший пристрій сполучено! Поставте зірку на GitHub або приєднуйтеся до @mgyapp: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ המכשיר הראשון צומד! תנו כוכב ב-GitHub או הצטרפו אל @mgyapp: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ Peranti pertama berjaya dipadankan! Berikan bintang di GitHub atau sertai @mgyapp: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
	)
}

func loadCLIHintsState(path string) cliHintsState {
	if strings.TrimSpace(path) == "" {
		return cliHintsState{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cliHintsState{}
	}
	var st cliHintsState
	if err := json.Unmarshal(data, &st); err != nil {
		return cliHintsState{}
	}
	return st
}

func saveCLIHintsState(path string, st cliHintsState) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".cli_hints.*.tmp")
	if err != nil {
		return os.WriteFile(path, data, 0600)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return os.WriteFile(path, data, 0600)
	}
	cleanup = false
	return nil
}

func maybePrintUpdateStarHint(
	out io.Writer,
	res *updater.Result,
	repo string,
	isTTY bool,
	now time.Time,
	statePath string,
	getenv func(string) string,
) bool {
	if out == nil || res == nil || !res.Updated {
		return false
	}
	if updater.CompareVersions(res.LatestVersion, res.CurrentVersion) <= 0 {
		return false
	}
	if strings.TrimSpace(repo) != updater.DefaultRepo {
		return false
	}
	if !isTTY || isCLIHintEnvDisabled(getenv) {
		return false
	}

	cliHintsMu.Lock()
	defer cliHintsMu.Unlock()

	st := loadCLIHintsState(statePath)
	if !st.UpdateStarHintAt.IsZero() && now.Sub(st.UpdateStarHintAt) < updateStarHintCooldown {
		return false
	}

	if _, err := io.WriteString(out, formatUpdateStarHint()); err != nil {
		return false
	}

	st.UpdateStarHintAt = now.UTC()
	st.UpdateStarHintVersion = updater.NormalizeVersion(res.LatestVersion)
	_ = saveCLIHintsState(statePath, st)
	return true
}

func maybePrintFirstPairCommunityHint(
	out io.Writer,
	repo string,
	isTTY bool,
	now time.Time,
	statePath string,
	getenv func(string) string,
) bool {
	if out == nil {
		return false
	}
	if strings.TrimSpace(repo) != updater.DefaultRepo {
		return false
	}
	if !isTTY || isCLIHintEnvDisabled(getenv) {
		return false
	}

	cliHintsMu.Lock()
	defer cliHintsMu.Unlock()

	st := loadCLIHintsState(statePath)
	if !st.FirstPairHintAt.IsZero() {
		return false
	}

	if _, err := io.WriteString(out, formatFirstPairCommunityHint()); err != nil {
		return false
	}

	st.FirstPairHintAt = now.UTC()
	_ = saveCLIHintsState(statePath, st)
	return true
}

func runUpdateHelp() {
	fmt.Printf(i18n.T20(`Multigravity (mgy) %s - 检查并一键更新网关二进制

用法:
  mgy update [参数]

常用示例:
  mgy update                  检查并自动升级到最新正式版
  mgy update -beta            检查并安装常驻测试版通道 (Beta) 最新版本
  mgy update -check           仅检查是否有新版本，不执行下载替换
  mgy update -force           强制重新下载并覆盖当前版本
  mgy update -version v1.2.0  安装或回滚到指定版本

参数说明:
  -beta               追踪常驻 Beta 测试版通道
  -check              仅检查更新
  -force              强制重新安装
  -version <版本号>   指定目标版本 (如 v1.2.0 或 1.2.0)
  -port <端口号>      探测本机运行中网关的端口 (默认: %d)

环境变量:
  MULTIGRAVITY_REPO            自定义 GitHub 仓库 (默认: %s)
  MULTIGRAVITY_UPDATE_CHECK    设为 0/false 可关闭启动时的静默版本检查
`, `Multigravity (mgy) %s - 檢查並一鍵更新閘道執行檔

用法:
  mgy update [參數]

常用範例:
  mgy update                  檢查並自動升級至最新正式版
  mgy update -beta            檢查並安裝常駐測試版通道 (Beta) 最新版本
  mgy update -check           僅檢查是否有新版本，不執行下載替換
  mgy update -force           強制重新下載並覆寫目前版本
  mgy update -version v1.2.0  安裝或回復至指定版本

參數說明:
  -beta               追蹤常駐 Beta 測試版通道
  -check              僅檢查更新
  -force              強制重新安裝
  -version <版本號>   指定目標版本 (如 v1.2.0 或 1.2.0)
  -port <連接埠>      偵測本機執行中閘道的連接埠 (預設: %d)

環境變數:
  MULTIGRAVITY_REPO            自訂 GitHub 存放庫 (預設: %s)
  MULTIGRAVITY_UPDATE_CHECK    設為 0/false 可關閉啟動時的靜默版本檢查
`, `Multigravity (mgy) %s - Check and update the gateway binary

Usage:
  mgy update [flags]

Examples:
  mgy update                  Check and upgrade to the latest release
  mgy update -beta            Track and install the latest rolling Beta build
  mgy update -check           Check for updates without installing
  mgy update -force           Force re-download and reinstall
  mgy update -version v1.2.0  Install or roll back to a specific version

Flags:
  -beta               Track the rolling Beta pre-release channel
  -check              Check for updates only
  -force              Force reinstall
  -version <ver>      Target version (e.g. v1.2.0 or 1.2.0)
  -port <port>        Local gateway port to probe (default: %d)

Environment:
  MULTIGRAVITY_REPO            Custom GitHub repository (default: %s)
  MULTIGRAVITY_UPDATE_CHECK    Set to 0/false to disable startup update checks
`, `Multigravity (mgy) %s - ゲートウェイバイナリの確認と更新

使い方:
  mgy update [オプション]

使用例:
  mgy update                  最新リリースを確認して自動アップグレード
  mgy update -beta            常設ベータチャンネルの最新版を確認・インストール
  mgy update -check           更新の有無のみ確認（インストールしない）
  mgy update -force           強制的に再ダウンロードして上書き
  mgy update -version v1.2.0  指定バージョンへ更新またはロールバック

オプション:
  -beta               常設ベータチャンネルを追跡
  -check              更新確認のみ
  -force              強制再インストール
  -version <ver>      対象バージョン (例: v1.2.0 または 1.2.0)
  -port <port>        ローカルゲートウェイ確認ポート (既定: %d)

環境変数:
  MULTIGRAVITY_REPO            カスタム GitHub リポジトリ (既定: %s)
  MULTIGRAVITY_UPDATE_CHECK    0/false で起動時の更新チェックを無効化
`, `Multigravity (mgy) %s - Gateway ikili dosyasını denetle ve güncelle

Kullanım:
  mgy update [bayraklar]

Örnekler:
  mgy update                  En son sürümü denetle ve yükselt
  mgy update -beta            Sürekli Beta kanalındaki en son sürümü kur
  mgy update -check           Kurmadan yalnızca güncellemeleri denetle
  mgy update -force           Yeniden indirmeye ve kurmaya zorla
  mgy update -version v1.2.0  Belirli bir sürümü kur veya o sürüme geri dön

Bayraklar:
  -beta               Sürekli Beta ön sürüm kanalını izle
  -check              Yalnızca güncellemeleri denetle
  -force              Yeniden kurmaya zorla
  -version <sürüm>    Hedef sürüm (örn. v1.2.0 veya 1.2.0)
  -port <port>        Denetlenecek yerel Gateway portu (varsayılan: %d)

Ortam Değişkenleri:
  MULTIGRAVITY_REPO            Özel GitHub deposu (varsayılan: %s)
  MULTIGRAVITY_UPDATE_CHECK    Başlangıç güncelleme denetimini kapatmak için 0/false yapın
`, `Multigravity (mgy) %s - Kiểm tra và cập nhật tệp thực thi Gateway

Cách dùng:
  mgy update [cờ]

Ví dụ:
  mgy update                  Kiểm tra và nâng cấp lên bản phát hành mới nhất
  mgy update -beta            Theo dõi và cài đặt bản Beta mới nhất
  mgy update -check           Chỉ kiểm tra cập nhật mà không cài đặt
  mgy update -force           Bắt buộc tải lại và cài đặt lại
  mgy update -version v1.2.0  Cài đặt hoặc quay về phiên bản chỉ định

Cờ:
  -beta               Theo dõi kênh Beta thử nghiệm
  -check              Chỉ kiểm tra cập nhật
  -force              Bắt buộc cài đặt lại
  -version <ver>      Phiên bản đích (vd: v1.2.0 hoặc 1.2.0)
  -port <port>        Cổng Gateway cục bộ để kiểm tra (mặc định: %d)

Biến môi trường:
  MULTIGRAVITY_REPO            Kho lưu trữ GitHub tùy chỉnh (mặc định: %s)
  MULTIGRAVITY_UPDATE_CHECK    Đặt 0/false để tắt kiểm tra cập nhật khi khởi động
`, `Multigravity (mgy) %s - 게이트웨이 바이너리 확인 및 업데이트

사용법:
  mgy update [플래그]

사용 예:
  mgy update                  최신 릴리스를 확인하고 자동 업그레이드
  mgy update -beta            상시 베타 채널의 최신 빌드 확인 및 설치
  mgy update -check           설치 없이 업데이트 여부만 확인
  mgy update -force           강제로 다시 다운로드하여 재설치
  mgy update -version v1.2.0  지정한 버전으로 설치 또는 롤백

플래그:
  -beta               상시 베타 프리릴리스 채널 추적
  -check              업데이트 확인만 수행
  -force              강제 재설치
  -version <ver>      대상 버전 (예: v1.2.0 또는 1.2.0)
  -port <port>        확인할 로컬 게이트웨이 포트 (기본값: %d)

환경 변수:
  MULTIGRAVITY_REPO            사용자 지정 GitHub 저장소 (기본값: %s)
  MULTIGRAVITY_UPDATE_CHECK    0/false로 설정 시 시작 업데이트 확인 비활성화
`, `Multigravity (mgy) %s - Verificar e atualizar o binário do gateway

Uso:
  mgy update [opções]

Exemplos:
  mgy update                  Verificar e atualizar para a versão mais recente
  mgy update -beta            Acompanhar e instalar a versão Beta mais recente
  mgy update -check           Apenas verificar atualizações sem instalar
  mgy update -force           Forçar novo download e reinstalação
  mgy update -version v1.2.0  Instalar ou reverter para uma versão específica

Opções:
  -beta               Acompanhar o canal Beta contínuo
  -check              Apenas verificar atualizações
  -force              Forçar reinstalação
  -version <ver>      Versão de destino (ex.: v1.2.0 ou 1.2.0)
  -port <port>        Porta do gateway local para verificar (padrão: %d)

Variáveis de ambiente:
  MULTIGRAVITY_REPO            Repositório GitHub personalizado (padrão: %s)
  MULTIGRAVITY_UPDATE_CHECK    Defina como 0/false para desativar verificações ao iniciar
`, `Multigravity (mgy) %s - Проверка и обновление бинарного файла шлюза

Использование:
  mgy update [флаги]

Примеры:
  mgy update                  Проверить и обновиться до последнего релиза
  mgy update -beta            Установить последнюю сборку из бета-канала
  mgy update -check           Только проверить обновления без установки
  mgy update -force           Принудительно скачать и переустановить
  mgy update -version v1.2.0  Установить или откатиться на указанную версию

Флаги:
  -beta               Отслеживать постоянный бета-канал
  -check              Только проверка обновлений
  -force              Принудительная переустановка
  -version <версия>   Целевая версия (напр. v1.2.0 или 1.2.0)
  -port <порт>        Порт локального шлюза для проверки (по умолч.: %d)

Переменные окружения:
  MULTIGRAVITY_REPO            Пользовательский репозиторий GitHub (по умолч.: %s)
  MULTIGRAVITY_UPDATE_CHECK    Задайте 0/false для отключения проверки при запуске
`, `Multigravity (mgy) %s - Comprobar y actualizar el binario del gateway

Uso:
  mgy update [opciones]

Ejemplos:
  mgy update                  Comprobar y actualizar a la última versión
  mgy update -beta            Seguir e instalar la última compilación Beta
  mgy update -check           Comprobar actualizaciones sin instalar
  mgy update -force           Forzar nueva descarga y reinstalación
  mgy update -version v1.2.0  Instalar o revertir a una versión específica

Opciones:
  -beta               Seguir el canal Beta continuo
  -check              Solo comprobar actualizaciones
  -force              Forzar reinstalación
  -version <ver>      Versión objetivo (p. ej., v1.2.0 o 1.2.0)
  -port <puerto>      Puerto del gateway local a sondear (predet.: %d)

Variables de entorno:
  MULTIGRAVITY_REPO            Repositorio de GitHub personalizado (predet.: %s)
  MULTIGRAVITY_UPDATE_CHECK    Define 0/false para desactivar la comprobación al iniciar
`, `Multigravity (mgy) %s - Gateway-Binärdatei prüfen und aktualisieren

Verwendung:
  mgy update [Flags]

Beispiele:
  mgy update                  Auf neueste Version prüfen und aktualisieren
  mgy update -beta            Neueste Beta-Version aus dem Beta-Kanal installieren
  mgy update -check           Nur nach Updates suchen, ohne zu installieren
  mgy update -force           Erneuten Download und Neuinstallation erzwingen
  mgy update -version v1.2.0  Bestimmte Version installieren oder zurücksetzen

Flags:
  -beta               Fortlaufenden Beta-Kanal verfolgen
  -check              Nur auf Updates prüfen
  -force              Neuinstallation erzwingen
  -version <Ver.>     Zielversion (z. B. v1.2.0 oder 1.2.0)
  -port <Port>        Lokaler Gateway-Port zum Prüfen (Standard: %d)

Umgebungsvariablen:
  MULTIGRAVITY_REPO            Benutzerdefiniertes GitHub-Repository (Standard: %s)
  MULTIGRAVITY_UPDATE_CHECK    Auf 0/false setzen, um Update-Prüfung beim Start zu deaktivieren
`, `Multigravity (mgy) %s - Vérifier et mettre à jour le binaire de la passerelle

Utilisation :
  mgy update [options]

Exemples :
  mgy update                  Vérifier et mettre à jour vers la dernière version stable
  mgy update -beta            Suivre et installer la dernière version du canal Beta
  mgy update -check           Vérifier les mises à jour sans installer
  mgy update -force           Forcer le retéléchargement et la réinstallation
  mgy update -version v1.2.0  Installer ou revenir à une version spécifique

Options :
  -beta               Suivre le canal préversion Beta continu
  -check              Vérifier uniquement les mises à jour
  -force              Forcer la réinstallation
  -version <ver>      Version cible (ex. v1.2.0 ou 1.2.0)
  -port <port>        Port de la passerelle locale à sonder (par défaut : %d)

Variables d'environnement :
  MULTIGRAVITY_REPO            Dépôt GitHub personnalisé (par défaut : %s)
  MULTIGRAVITY_UPDATE_CHECK    Définir à 0/false pour désactiver la vérification au démarrage
`, `Multigravity (mgy) %s - Periksa dan perbarui biner gateway

Penggunaan:
  mgy update [opsi]

Contoh:
  mgy update                  Periksa dan tingkatkan ke rilis terbaru
  mgy update -beta            Ikuti dan pasang versi Beta terbaru
  mgy update -check           Periksa pembaruan tanpa memasang
  mgy update -force           Paksa unduh ulang dan pasang ulang
  mgy update -version v1.2.0  Pasang atau kembalikan ke versi tertentu

Opsi:
  -beta               Ikuti saluran prarilis Beta berkelanjutan
  -check              Hanya periksa pembaruan
  -force              Paksa pasang ulang
  -version <ver>      Versi target (mis. v1.2.0 atau 1.2.0)
  -port <port>        Port gateway lokal yang diperiksa (bawaan: %d)

Variabel Lingkungan:
  MULTIGRAVITY_REPO            Repositori GitHub kustom (bawaan: %s)
  MULTIGRAVITY_UPDATE_CHECK    Atur ke 0/false untuk menonaktifkan pemeriksaan saat mulai
`, `Multigravity (mgy) %s - ตรวจสอบและอัปเดตไฟล์ไบนารีเกตเวย์

วิธีใช้งาน:
  mgy update [แฟล็ก]

ตัวอย่าง:
  mgy update                  ตรวจสอบและอัปเกรดเป็นเวอร์ชันเสถียรล่าสุด
  mgy update -beta            ติดตามและติดตั้งเวอร์ชัน Beta ล่าสุด
  mgy update -check           ตรวจสอบอัปเดตเท่านั้นโดยไม่ติดตั้ง
  mgy update -force           บังคับดาวน์โหลดและติดตั้งซ้ำ
  mgy update -version v1.2.0  ติดตั้งหรือย้อนกลับไปยังเวอร์ชันที่ระบุ

แฟล็ก:
  -beta               ติดตามช่องทาง Beta แบบต่อเนื่อง
  -check              ตรวจสอบอัปเดตเท่านั้น
  -force              บังคับติดตั้งซ้ำ
  -version <ver>      เวอร์ชันเป้าหมาย (เช่น v1.2.0 หรือ 1.2.0)
  -port <port>        พอร์ตเกตเวย์บนเครื่องสำหรับตรวจสอบ (ค่าเริ่มต้น: %d)

ตัวแปรสภาพแวดล้อม:
  MULTIGRAVITY_REPO            รีโพซิทอรี GitHub แบบกำหนดเอง (ค่าเริ่มต้น: %s)
  MULTIGRAVITY_UPDATE_CHECK    ตั้งค่าเป็น 0/false เพื่อปิดการตรวจสอบอัปเดตเมื่อเริ่มต้น
`, `Multigravity (mgy) %s - Controlla e aggiorna il binario del gateway

Uso:
  mgy update [flag]

Esempi:
  mgy update                  Controlla e aggiorna all'ultima versione stabile
  mgy update -beta            Segui e installa l'ultima build Beta continua
  mgy update -check           Controlla gli aggiornamenti senza installare
  mgy update -force           Forza il nuovo download e la reinstallazione
  mgy update -version v1.2.0  Installa o ripristina una versione specifica

Flag:
  -beta               Segui il canale pre-release Beta continuo
  -check              Controlla solo gli aggiornamenti
  -force              Forza la reinstallazione
  -version <ver>      Versione di destinazione (es. v1.2.0 o 1.2.0)
  -port <porta>       Porta del gateway locale da verificare (predefinita: %d)

Variabili d'ambiente:
  MULTIGRAVITY_REPO            Repository GitHub personalizzato (predefinito: %s)
  MULTIGRAVITY_UPDATE_CHECK    Imposta 0/false per disattivare il controllo aggiornamenti all'avvio
`, `Multigravity (mgy) %s - Sprawdzanie i aktualizacja pliku binarnego bramy

Użycie:
  mgy update [flagi]

Przykłady:
  mgy update                  Sprawdź i zaktualizuj do najnowszej wersji stabilnej
  mgy update -beta            Śledź i zainstaluj najnowszą kompilację Beta
  mgy update -check           Tylko sprawdź aktualizacje bez instalacji
  mgy update -force           Wymuś ponowne pobranie i instalację
  mgy update -version v1.2.0  Zainstaluj lub przywróć określoną wersję

Flagi:
  -beta               Śledź ciągły kanał wersji wstępnych Beta
  -check              Tylko sprawdź aktualizacje
  -force              Wymuś ponowną instalację
  -version <wersja>   Docelowa wersja (np. v1.2.0 lub 1.2.0)
  -port <port>        Port lokalnej bramy do sprawdzenia (domyślnie: %d)

Zmienne środowiskowe:
  MULTIGRAVITY_REPO            Własne repozytorium GitHub (domyślnie: %s)
  MULTIGRAVITY_UPDATE_CHECK    Ustaw 0/false, aby wyłączyć sprawdzanie aktualizacji przy starcie
`, "Multigravity (mgy) %s - التحقق من تحديثات ملف البوابة التنفيذي وتحديثه\n\nالاستخدام:\n  mgy update [flags]\n\nأمثلة:\n  mgy update                  التحقق والترقية إلى أحدث إصدار\n  mgy update -beta            تتبّع وتثبيت أحدث إصدار Beta متجدد\n  mgy update -check           التحقق من التحديثات دون التثبيت\n  mgy update -force           فرض إعادة التنزيل وإعادة التثبيت\n  mgy update -version v1.2.0  تثبيت إصدار محدد أو الرجوع إليه\n\nالخيارات:\n  -beta               تتبّع قناة الإصدار التجريبي Beta المتجددة\n  -check              التحقق من التحديثات فقط\n  -force              فرض إعادة التثبيت\n  -version <ver>      الإصدار المستهدف (مثل v1.2.0 أو 1.2.0)\n  -port <port>        منفذ البوابة المحلية للفحص (الافتراضي: %d)\n\nمتغيرات البيئة:\n  MULTIGRAVITY_REPO            مستودع GitHub مخصص (الافتراضي: %s)\n  MULTIGRAVITY_UPDATE_CHECK    اضبطه على 0/false لتعطيل فحص التحديثات عند البدء\n", `Multigravity (mgy) %s - Перевірка й оновлення виконуваного файлу шлюзу

Використання:
  mgy update [прапорці]

Приклади:
  mgy update                  Перевірити й оновити до останнього релізу
  mgy update -beta            Відстежувати й встановити останню збірку Beta
  mgy update -check           Перевірити оновлення без встановлення
  mgy update -force           Примусово завантажити й перевстановити
  mgy update -version v1.2.0  Встановити або відкотитися до певної версії

Прапорці:
  -beta               Відстежувати постійний канал попереднього випуску Beta
  -check              Лише перевірити оновлення
  -force              Примусове перевстановлення
  -version <версія>   Цільова версія (напр. v1.2.0 або 1.2.0)
  -port <порт>        Порт локального шлюзу для перевірки (за замовч.: %d)

Змінні середовища:
  MULTIGRAVITY_REPO            Власний репозиторій GitHub (за замовч.: %s)
  MULTIGRAVITY_UPDATE_CHECK    Встановіть 0/false, щоб вимкнути перевірку оновлень під час запуску
`, `Multigravity (mgy) %s - בדיקה ועדכון של קובץ ההרצה של השער

שימוש:
  mgy update [דגלים]

דוגמאות:
  mgy update                  בדיקה ושדרוג לגרסה היציבה האחרונה
  mgy update -beta            מעקב והתקנה של גרסת ה-Beta המתגלגלת האחרונה
  mgy update -check           בדיקת עדכונים ללא התקנה
  mgy update -force           אילוץ הורדה והתקנה מחדש
  mgy update -version v1.2.0  התקנה או חזרה לגרסה מסוימת

דגלים:
  -beta               מעקב אחר ערוץ קדם-ההפצה המתגלגל Beta
  -check              בדיקת עדכונים בלבד
  -force              אילוץ התקנה מחדש
  -version <גרסה>     גרסת יעד (למשל v1.2.0 או 1.2.0)
  -port <פורט>        פורט השער המקומי לבדיקה (ברירת מחדל: %d)

משתני סביבה:
  MULTIGRAVITY_REPO            מאגר GitHub מותאם אישית (ברירת מחדל: %s)
  MULTIGRAVITY_UPDATE_CHECK    הגדר 0/false לביטול בדיקת עדכונים בהפעלה
`, `Multigravity (mgy) %s - Semak dan kemas kini fail perduaan get laluan

Penggunaan:
  mgy update [bendera]

Contoh:
  mgy update                  Semak dan naik taraf ke keluaran terkini
  mgy update -beta            Jejak dan pasang binaan Beta berterusan terkini
  mgy update -check           Semak kemas kini tanpa memasang
  mgy update -force           Paksa muat turun semula dan pasang semula
  mgy update -version v1.2.0  Pasang atau kembali ke versi tertentu

Bendera:
  -beta               Jejak saluran prakeluaran Beta berterusan
  -check              Semak kemas kini sahaja
  -force              Paksa pasang semula
  -version <versi>    Versi sasaran (cth. v1.2.0 atau 1.2.0)
  -port <port>        Port get laluan tempatan untuk disemak (lalai: %d)

Pemboleh Ubah Persekitaran:
  MULTIGRAVITY_REPO            Repositori GitHub tersuai (lalai: %s)
  MULTIGRAVITY_UPDATE_CHECK    Tetapkan kepada 0/false untuk menyahdayakan semakan kemas kini semasa permulaan
`), Version, defaultPort(), updater.DefaultRepo)
}
