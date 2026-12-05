package main

import (
	"context"
	"encoding/json"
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

func runUpdateCmd(args []string) {
	if len(args) > 0 {
		switch strings.ToLower(strings.TrimSpace(args[0])) {
		case "help", "-h", "--help":
			runUpdateHelp()
			return
		}
	}

	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = runUpdateHelp

	checkOnly := fs.Bool("check", false, i18n.T8(
		"仅检查是否有新版本，不下载替换",
		"僅檢查是否有新版本，不下載替換",
		"Check for a newer version without downloading or replacing",
		"新しいバージョンの有無のみ確認（ダウンロード・置換しない）",
		"İndirme veya değiştirme yapmadan yalnızca yeni sürümü denetle",
		"Chỉ kiểm tra phiên bản mới mà không tải xuống hoặc thay thế",
		"다운로드나 교체 없이 새 버전 여부만 확인",
		"Apenas verificar se há uma nova versão sem baixar ou substituir",
	))
	force := fs.Bool("force", false, i18n.T8(
		"即使已是最新版本也强制重新下载安装",
		"即使已是最新版本也強制重新下載安裝",
		"Force re-download and reinstall even if already up to date",
		"最新バージョンでも強制的に再ダウンロードしてインストール",
		"Güncel olsa bile yeniden indirmeye ve kurmaya zorla",
		"Bắt buộc tải xuống và cài đặt lại ngay cả khi đã là bản mới nhất",
		"최신 버전이어도 강제로 다시 다운로드하여 재설치",
		"Forçar novo download e reinstalação mesmo se já estiver atualizado",
	))
	targetVersion := fs.String("version", "", i18n.T8(
		"指定要安装或回滚的版本号 (例如 v1.2.0)",
		"指定要安裝或回復的版本號 (例如 v1.2.0)",
		"Install or roll back to a specific version (e.g. v1.2.0)",
		"インストールまたはロールバックするバージョンを指定（例: v1.2.0）",
		"Belirli bir sürümü kur veya o sürüme geri dön (örn. v1.2.0)",
		"Cài đặt hoặc quay về phiên bản cụ thể (ví dụ: v1.2.0)",
		"설치하거나 롤백할 특정 버전 지정 (예: v1.2.0)",
		"Instalar ou reverter para uma versão específica (ex.: v1.2.0)",
	))
	port := fs.Int("port", defaultPort(), i18n.T8(
		"用于探测本地网关是否正在运行的端口",
		"用於偵測本機閘道是否正在執行的連接埠",
		"Port used to probe whether the local gateway is running",
		"ローカルゲートウェイの稼働確認に使うポート",
		"Yerel Gateway'in çalışıp çalışmadığını denetlemek için kullanılan port",
		"Cổng dùng để kiểm tra Gateway cục bộ có đang chạy không",
		"로컬 게이트웨이 실행 여부를 확인할 포트",
		"Porta usada para verificar se o gateway local está em execução",
	))

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(1)
	}

	// Support optional positional argument: `mgy update check` or `mgy update v1.2.0`
	if fs.NArg() > 0 {
		arg := strings.TrimSpace(fs.Arg(0))
		switch strings.ToLower(arg) {
		case "check":
			*checkOnly = true
		case "help":
			runUpdateHelp()
			return
		default:
			if *targetVersion == "" {
				*targetVersion = arg
			}
		}
	}

	resolvedExec, _ := updater.ResolveExecutablePath("")
	homebrewManaged := updater.IsHomebrewManagedPath(resolvedExec)
	wingetManaged := updater.IsWinGetManagedPath(resolvedExec)
	if homebrewManaged && !*checkOnly && !*force {
		fmt.Print(formatHomebrewManagedNotice(resolvedExec))
		return
	}
	if wingetManaged && !*checkOnly && !*force {
		fmt.Print(formatWinGetManagedNotice(resolvedExec))
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()

	res, err := updater.Run(ctx, updater.Options{
		CurrentVersion: Version,
		TargetVersion:  *targetVersion,
		CheckOnly:      *checkOnly,
		Force:          *force,
		Out:            os.Stdout,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, i18n.T8("❌ 更新失败: %v\n", "❌ 更新失敗: %v\n", "❌ Update failed: %v\n", "❌ 更新に失敗しました: %v\n", "❌ Güncelleme başarısız: %v\n", "❌ Cập nhật thất bại: %v\n", "❌ 업데이트에 실패했어요: %v\n", "❌ Falha na atualização: %v\n"), err)
		if hint := formatUpdateNetworkHint(err, runtime.GOOS, config.DetectLocalProxy()); hint != "" {
			fmt.Fprintln(os.Stderr, hint)
		}
		os.Exit(1)
	}

	if *checkOnly {
		if res.UpToDate {
			fmt.Printf(i18n.T8("✅ 当前已是最新版本: v%s\n", "✅ 目前已是最新版本: v%s\n", "✅ Already up to date: v%s\n", "✅ すでに最新バージョンです: v%s\n", "✅ Zaten en güncel sürümde: v%s\n", "✅ Đã ở phiên bản mới nhất: v%s\n", "✅ 이미 최신 버전이에요: v%s\n", "✅ Já está na versão mais recente: v%s\n"), res.CurrentVersion)
		} else {
			fmt.Printf(i18n.T8("🆕 发现新版本: v%s (当前: v%s)\n", "🆕 發現新版本: v%s (目前: v%s)\n", "🆕 New version available: v%s (current: v%s)\n", "🆕 新しいバージョンが利用可能です: v%s（現在: v%s）\n", "🆕 Yeni sürüm mevcut: v%s (mevcut: v%s)\n", "🆕 Có phiên bản mới: v%s (hiện tại: v%s)\n", "🆕 새 버전이 있어요: v%s (현재: v%s)\n", "🆕 Nova versão disponível: v%s (atual: v%s)\n"), res.LatestVersion, res.CurrentVersion)
			fmt.Println(formatUpdateCheckUpgradeHintForManager(homebrewManaged, wingetManaged))
		}
		return
	}

	if !res.Updated && res.UpToDate {
		fmt.Printf(i18n.T8(
			"✅ 当前已是最新版本: v%s (如需强制覆盖，可执行 `mgy update -force`)\n",
			"✅ 目前已是最新版本: v%s (如需強制覆寫，可執行 `mgy update -force`)\n",
			"✅ Already up to date: v%s (run `mgy update -force` to reinstall)\n",
			"✅ すでに最新バージョンです: v%s（強制再インストールは `mgy update -force`）\n",
			"✅ Zaten en güncel sürümde: v%s (yeniden kurmak için `mgy update -force` çalıştırın)\n",
			"✅ Đã ở phiên bản mới nhất: v%s (chạy `mgy update -force` để cài đặt lại)\n",
			"✅ 이미 최신 버전이에요: v%s (강제 재설치는 `mgy update -force` 실행)\n",
			"✅ Já está na versão mais recente: v%s (execute `mgy update -force` para reinstalar)\n",
		), res.CurrentVersion)
		return
	}

	fmt.Printf(i18n.T8(
		"\n✅ Multigravity (mgy) 已成功更新: v%s -> v%s\n",
		"\n✅ Multigravity (mgy) 已成功更新: v%s -> v%s\n",
		"\n✅ Multigravity (mgy) updated: v%s -> v%s\n",
		"\n✅ Multigravity (mgy) を更新しました: v%s -> v%s\n",
		"\n✅ Multigravity (mgy) güncellendi: v%s -> v%s\n",
		"\n✅ Đã cập nhật Multigravity (mgy): v%s -> v%s\n",
		"\n✅ Multigravity (mgy)를 업데이트했어요: v%s -> v%s\n",
		"\n✅ Multigravity (mgy) atualizado: v%s -> v%s\n",
	), res.CurrentVersion, res.LatestVersion)
	fmt.Printf(i18n.T8("📁 可执行文件: %s\n", "📁 執行檔: %s\n", "📁 Binary: %s\n", "📁 実行ファイル: %s\n", "📁 İkili dosya: %s\n", "📁 Tệp thực thi: %s\n", "📁 실행 파일: %s\n", "📁 Binário: %s\n"), res.TargetPath)
	if res.ChecksumVerified {
		fmt.Println(i18n.T8(
			"🔒 校验状态:   SHA-256 校验通过 + 二进制自检通过",
			"🔒 驗證狀態:   SHA-256 驗證通過 + 執行檔自我檢查通過",
			"🔒 Verification: SHA-256 verified + binary self-check passed",
			"🔒 検証状態:   SHA-256 検証済み + バイナリ自己診断OK",
			"🔒 Doğrulama:  SHA-256 doğrulandı + ikili dosya testi geçti",
			"🔒 Xác minh:   Đã xác minh SHA-256 + tự kiểm tra tệp thực thi đạt",
			"🔒 검증 상태:   SHA-256 검증 통과 + 바이너리 자가 점검 통과",
			"🔒 Verificação: SHA-256 verificado + autoinspeção do binário aprovada",
		))
	} else {
		fmt.Println(i18n.T8(
			"🛡️  校验状态:   归档完整 + 二进制自检通过",
			"🛡️  驗證狀態:   封存檔完整 + 執行檔自我檢查通過",
			"🛡️  Verification: Archive intact + binary self-check passed",
			"🛡️  検証状態:   アーカイブ検証済み + バイナリ自己診断OK",
			"🛡️  Doğrulama:  Arşiv sağlam + ikili dosya testi geçti",
			"🛡️  Xác minh:   Gói nén nguyên vẹn + tự kiểm tra tệp thực thi đạt",
			"🛡️  검증 상태:   아카이브 무결성 확인 + 바이너리 자가 점검 통과",
			"🛡️  Verificação: Arquivo íntegro + autoinspeção do binário aprovada",
		))
	}

	if runningVer, ok := updater.ProbeRunningGatewayVersion(*port); ok {
		svcRestartHint := i18n.T8("请重启网关以使新版本生效", "請重新啟動閘道以套用新版本", "please restart the gateway to apply the new version", "新しいバージョンを有効にするためゲートウェイを再起動してください", "yeni sürümü uygulamak için lütfen Gateway'i yeniden başlatın", "vui lòng khởi động lại Gateway để áp dụng phiên bản mới", "새 버전을 적용하려면 게이트웨이를 재시작해 주세요", "reinicie o gateway para aplicar a nova versão")
		if service.IsInstalled(ctx) {
			svcRestartHint = i18n.T8("可执行 `mgy service restart` 重启后台服务使新版本生效", "可執行 `mgy service restart` 重新啟動背景服務以套用新版本", "run `mgy service restart` to restart the background service", "`mgy service restart` でバックグラウンドサービスを再起動してください", "arka plan servisini yeniden başlatmak için `mgy service restart` çalıştırın", "chạy `mgy service restart` để khởi động lại dịch vụ nền", "`mgy service restart`를 실행해 백그라운드 서비스를 재시작해 주세요", "execute `mgy service restart` para reiniciar o serviço em segundo plano")
		}
		if runningVer != "" {
			fmt.Printf(i18n.T8(
				"💡 提示: 检测到本地网关仍在运行 (v%s, 端口 %d)，%s。\n",
				"💡 提示: 偵測到本機閘道仍在執行 (v%s, 連接埠 %d)，%s。\n",
				"💡 Tip: Local gateway is still running (v%s, port %d); %s.\n",
				"💡 ヒント: ローカルゲートウェイが稼働中です (v%s, ポート %d)。%s。\n",
				"💡 İpucu: Yerel Gateway hâlâ çalışıyor (v%s, port %d); %s.\n",
				"💡 Mẹo: Gateway cục bộ vẫn đang chạy (v%s, cổng %d); %s.\n",
				"💡 팁: 로컬 게이트웨이가 계속 실행 중이에요 (v%s, 포트 %d). %s.\n",
				"💡 Dica: O gateway local ainda está em execução (v%s, porta %d); %s.\n",
			), updater.NormalizeVersion(runningVer), *port, svcRestartHint)
		} else {
			fmt.Printf(i18n.T8(
				"💡 提示: 检测到本地网关仍在运行 (端口 %d)，%s。\n",
				"💡 提示: 偵測到本機閘道仍在執行 (連接埠 %d)，%s。\n",
				"💡 Tip: Local gateway is still running (port %d); %s.\n",
				"💡 ヒント: ローカルゲートウェイが稼働中です (ポート %d)。%s。\n",
				"💡 İpucu: Yerel Gateway hâlâ çalışıyor (port %d); %s.\n",
				"💡 Mẹo: Gateway cục bộ vẫn đang chạy (cổng %d); %s.\n",
				"💡 팁: 로컬 게이트웨이가 계속 실행 중이에요 (포트 %d). %s.\n",
				"💡 Dica: O gateway local ainda está em execução (porta %d); %s.\n",
			), *port, svcRestartHint)
		}
	}

	maybePrintUpdateStarHint(
		os.Stdout,
		res,
		updater.RepoFromEnv(),
		isStdoutInteractiveTTY(),
		time.Now(),
		filepath.Join(config.GetDataDir(), cliHintsStateFilename),
		os.Getenv,
	)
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
		return i18n.T8(
			"🍺 检测到当前 mgy 由 Homebrew 管理，请执行 `brew upgrade mgy` 升级。",
			"🍺 偵測到目前 mgy 由 Homebrew 管理，請執行 `brew upgrade mgy` 升級。",
			"🍺 Detected Homebrew-managed mgy — run `brew upgrade mgy` to upgrade.",
			"🍺 Homebrew 管理の mgy を検出しました。`brew upgrade mgy` でアップグレードしてください。",
			"🍺 Homebrew tarafından yönetilen mgy algılandı — yükseltmek için `brew upgrade mgy` çalıştırın.",
			"🍺 Phát hiện mgy được quản lý bởi Homebrew — chạy `brew upgrade mgy` để nâng cấp.",
			"🍺 Homebrew로 관리되는 mgy가 감지되었어요 — `brew upgrade mgy`로 업그레이드해 주세요.",
			"🍺 Instalação do mgy via Homebrew detectada — execute `brew upgrade mgy` para atualizar.",
		)
	}
	if wingetManaged {
		return i18n.T8(
			"📦 检测到当前 mgy 由 WinGet 管理，请执行 `winget upgrade GHSaiMo.Multigravity` 升级。",
			"📦 偵測到目前 mgy 由 WinGet 管理，請執行 `winget upgrade GHSaiMo.Multigravity` 升級。",
			"📦 Detected WinGet-managed mgy — run `winget upgrade GHSaiMo.Multigravity` to upgrade.",
			"📦 WinGet 管理の mgy を検出しました。`winget upgrade GHSaiMo.Multigravity` でアップグレードしてください。",
			"📦 WinGet tarafından yönetilen mgy algılandı — yükseltmek için `winget upgrade GHSaiMo.Multigravity` çalıştırın.",
			"📦 Phát hiện mgy được quản lý bởi WinGet — chạy `winget upgrade GHSaiMo.Multigravity` để nâng cấp.",
			"📦 WinGet으로 관리되는 mgy가 감지되었어요 — `winget upgrade GHSaiMo.Multigravity`로 업그레이드해 주세요.",
			"📦 Instalação do mgy via WinGet detectada — execute `winget upgrade GHSaiMo.Multigravity` para atualizar.",
		)
	}
	return i18n.T8(
		"💡 执行 `mgy update` 即可一键升级。",
		"💡 執行 `mgy update` 即可一鍵升級。",
		"💡 Run `mgy update` to upgrade.",
		"💡 `mgy update` を実行してアップグレードできます。",
		"💡 Yükseltmek için `mgy update` çalıştırın.",
		"💡 Chạy `mgy update` để nâng cấp.",
		"💡 `mgy update`를 실행하면 바로 업그레이드할 수 있어요.",
		"💡 Execute `mgy update` para atualizar.",
	)
}

func formatHomebrewManagedNotice(targetPath string) string {
	return fmt.Sprintf(i18n.T8(
		"🍺 检测到当前 mgy 由 Homebrew 管理：\n   %s\n\n请使用 Homebrew 升级以避免破坏 Cellar 状态：\n   brew upgrade mgy\n\n提示：仅检查最新版本可执行 `mgy update -check`；如确需强行覆盖当前二进制可执行 `mgy update -force`。\n",
		"🍺 偵測到目前 mgy 由 Homebrew 管理：\n   %s\n\n請使用 Homebrew 升級以避免破壞 Cellar 狀態：\n   brew upgrade mgy\n\n提示：僅檢查最新版本可執行 `mgy update -check`；如確需強行覆寫目前執行檔可執行 `mgy update -force`。\n",
		"🍺 Detected Homebrew-managed mgy installation:\n   %s\n\nPlease upgrade via Homebrew to keep your Cellar consistent:\n   brew upgrade mgy\n\nTip: Run `mgy update -check` to check for updates, or `mgy update -force` to overwrite anyway.\n",
		"🍺 Homebrew で管理されている mgy を検出しました：\n   %s\n\nCellar の整合性を保つため、Homebrew でアップグレードしてください：\n   brew upgrade mgy\n\nヒント：更新確認のみは `mgy update -check`、強制上書きは `mgy update -force` を使用してください。\n",
		"🍺 Homebrew tarafından yönetilen mgy kurulumu algılandı:\n   %s\n\nCellar tutarlılığını korumak için lütfen Homebrew ile yükseltin:\n   brew upgrade mgy\n\nİpucu: Güncellemeleri denetlemek için `mgy update -check`, yine de üzerine yazmak için `mgy update -force` çalıştırın.\n",
		"🍺 Phát hiện bản cài mgy do Homebrew quản lý:\n   %s\n\nVui lòng nâng cấp qua Homebrew để giữ trạng thái Cellar nhất quán:\n   brew upgrade mgy\n\nMẹo: Chạy `mgy update -check` để kiểm tra bản cập nhật, hoặc `mgy update -force` để ghi đè.\n",
		"🍺 Homebrew로 관리되는 mgy 설치가 감지되었어요:\n   %s\n\nCellar 일관성을 유지하려면 Homebrew로 업그레이드해 주세요:\n   brew upgrade mgy\n\n팁: 업데이트 확인만 하려면 `mgy update -check`, 강제로 덮어쓰려면 `mgy update -force`를 실행하세요.\n",
		"🍺 Instalação do mgy gerenciada pelo Homebrew detectada:\n   %s\n\nAtualize pelo Homebrew para manter o Cellar consistente:\n   brew upgrade mgy\n\nDica: Execute `mgy update -check` para verificar atualizações ou `mgy update -force` para sobrescrever mesmo assim.\n",
	), targetPath)
}

func formatWinGetManagedNotice(targetPath string) string {
	return fmt.Sprintf(i18n.T8(
		"📦 检测到当前 mgy 由 WinGet 管理：\n   %s\n\n请使用 WinGet 升级以避免破坏包管理状态：\n   winget upgrade GHSaiMo.Multigravity\n\n提示：仅检查最新版本可执行 `mgy update -check`；如确需强行覆盖当前二进制可执行 `mgy update -force`。\n",
		"📦 偵測到目前 mgy 由 WinGet 管理：\n   %s\n\n請使用 WinGet 升級以避免破壞套件管理狀態：\n   winget upgrade GHSaiMo.Multigravity\n\n提示：僅檢查最新版本可執行 `mgy update -check`；如確需強行覆寫目前執行檔可執行 `mgy update -force`。\n",
		"📦 Detected WinGet-managed mgy installation:\n   %s\n\nPlease upgrade via WinGet to keep package state consistent:\n   winget upgrade GHSaiMo.Multigravity\n\nTip: Run `mgy update -check` to check for updates, or `mgy update -force` to overwrite anyway.\n",
		"📦 WinGet で管理されている mgy を検出しました：\n   %s\n\nパッケージ管理の整合性を保つため、WinGet でアップグレードしてください：\n   winget upgrade GHSaiMo.Multigravity\n\nヒント：更新確認のみは `mgy update -check`、強制上書きは `mgy update -force` を使用してください。\n",
		"📦 WinGet tarafından yönetilen mgy kurulumu algılandı:\n   %s\n\nPaket durumunu tutarlı tutmak için lütfen WinGet ile yükseltin:\n   winget upgrade GHSaiMo.Multigravity\n\nİpucu: Güncellemeleri denetlemek için `mgy update -check`, yine de üzerine yazmak için `mgy update -force` çalıştırın.\n",
		"📦 Phát hiện bản cài mgy do WinGet quản lý:\n   %s\n\nVui lòng nâng cấp qua WinGet để giữ trạng thái gói nhất quán:\n   winget upgrade GHSaiMo.Multigravity\n\nMẹo: Chạy `mgy update -check` để kiểm tra bản cập nhật, hoặc `mgy update -force` để ghi đè.\n",
		"📦 WinGet으로 관리되는 mgy 설치가 감지되었어요:\n   %s\n\n패키지 상태를 일관되게 유지하려면 WinGet으로 업그레이드해 주세요:\n   winget upgrade GHSaiMo.Multigravity\n\n팁: 업데이트 확인만 하려면 `mgy update -check`, 강제로 덮어쓰려면 `mgy update -force`를 실행하세요.\n",
		"📦 Instalação do mgy gerenciada pelo WinGet detectada:\n   %s\n\nAtualize pelo WinGet para manter o estado dos pacotes consistente:\n   winget upgrade GHSaiMo.Multigravity\n\nDica: Execute `mgy update -check` para verificar atualizações ou `mgy update -force` para sobrescrever mesmo assim.\n",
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
		return fmt.Sprintf(i18n.T8(
			"💡 排查建议: 请检查网络与代理设置（当前已检测到代理 %s）；若处于规则模式，请确认 github.com / githubusercontent.com 走代理，或尝试开启 TUN、切换全局模式 / 更换节点后重试。",
			"💡 排查建議: 請檢查網路與代理設定（目前已偵測到代理 %s）；若處於規則模式，請確認 github.com / githubusercontent.com 走代理，或嘗試開啟 TUN、切換全域模式 / 更換節點後重試。",
			"💡 Tip: Check your network and proxy settings (detected %s). If using rule mode, ensure github.com and githubusercontent.com are proxied, or try enabling TUN / Global mode or switching nodes before retrying.",
			"💡 ヒント: ネットワークとプロキシ設定を確認してください（検出済み: %s）。ルールモードの場合は github.com / githubusercontent.com をプロキシ対象にするか、TUN・グローバルモードへの切替またはノード変更をお試しください。",
			"💡 İpucu: Ağ ve proxy ayarlarınızı kontrol edin (algılanan: %s). Kural modundaysanız github.com ve githubusercontent.com adreslerinin proxy'den geçtiğinden emin olun veya TUN / Global modu açıp tekrar deneyin.",
			"💡 Mẹo: Kiểm tra mạng và cài đặt proxy (đã phát hiện %s). Nếu dùng chế độ quy tắc, hãy đảm bảo github.com và githubusercontent.com đi qua proxy, hoặc thử bật TUN / chế độ Toàn cục hay đổi máy chủ rồi thử lại.",
			"💡 팁: 네트워크와 프록시 설정을 확인해 주세요 (감지됨: %s). 규칙 모드라면 github.com과 githubusercontent.com이 프록시를 통하도록 설정하거나 TUN / 글로벌 모드를 켜고 다시 시도해 보세요.",
			"💡 Dica: Verifique sua rede e configurações de proxy (detectado: %s). No modo de regras, garanta que github.com e githubusercontent.com passem pelo proxy, ou tente ativar TUN / modo Global ou trocar de servidor.",
		), proxyDisplay)
	}

	envExample := "HTTPS_PROXY=http://127.0.0.1:7890 mgy update"
	if strings.EqualFold(strings.TrimSpace(goos), "windows") {
		envExample = `$env:HTTPS_PROXY="http://127.0.0.1:7890"; mgy update`
	}
	return fmt.Sprintf(i18n.T8(
		"💡 排查建议: 请检查网络连接与代理设置（未检测到本地代理），可开启代理 / TUN 或全局模式，也可手动指定 HTTPS_PROXY（如 %s）后重试。",
		"💡 排查建議: 請檢查網路連線與代理設定（未偵測到本機代理），可開啟代理 / TUN 或全域模式，也可手動指定 HTTPS_PROXY（如 %s）後重試。",
		"💡 Tip: Check your network connection and proxy settings (no local proxy detected). Try enabling a proxy, TUN, or Global mode, or set HTTPS_PROXY (e.g. %s) and retry.",
		"💡 ヒント: ネットワーク接続とプロキシ設定を確認してください（ローカルプロキシ未検出）。プロキシ・TUN・グローバルモードを有効にするか、HTTPS_PROXY（例: %s）を指定して再試行してください。",
		"💡 İpucu: Ağ bağlantınızı ve proxy ayarlarınızı kontrol edin (yerel proxy algılanmadı). Proxy, TUN veya Global modu açın ya da HTTPS_PROXY (örn. %s) ayarlayıp tekrar deneyin.",
		"💡 Mẹo: Kiểm tra kết nối mạng và cài đặt proxy (không phát hiện proxy cục bộ). Thử bật proxy, TUN hoặc chế độ Toàn cục, hay đặt HTTPS_PROXY (ví dụ: %s) rồi thử lại.",
		"💡 팁: 네트워크 연결과 프록시 설정을 확인해 주세요 (로컬 프록시 미감지). 프록시, TUN 또는 글로벌 모드를 켜거나 HTTPS_PROXY(예: %s)를 지정한 뒤 다시 시도해 보세요.",
		"💡 Dica: Verifique sua conexão de rede e configurações de proxy (nenhum proxy local detectado). Tente ativar um proxy, TUN ou modo Global, ou defina HTTPS_PROXY (ex.: %s) e tente novamente.",
	), envExample)
}

func formatUpdateStarHint() string {
	return "\n" + i18n.T8(
		"⭐ 觉得 Multigravity 好用？欢迎点个 Star 支持开源与免费中继：\n   "+updateStarRepoURL+"\n",
		"⭐ 覺得 Multigravity 好用？歡迎點個 Star 支持開源與免費中繼：\n   "+updateStarRepoURL+"\n",
		"⭐ Finding Multigravity useful? A GitHub star helps keep this MIT project & free relays going:\n   "+updateStarRepoURL+"\n",
		"⭐ Multigravity が役立っていますか？GitHub のスターが開発と無料リレー維持の励みになります：\n   "+updateStarRepoURL+"\n",
		"⭐ Multigravity işinize yarıyor mu? GitHub yıldızı bu MIT projesini ve ücretsiz Relay'leri destekler:\n   "+updateStarRepoURL+"\n",
		"⭐ Thấy Multigravity hữu ích? Một ngôi sao trên GitHub giúp duy trì dự án MIT & các relay miễn phí:\n   "+updateStarRepoURL+"\n",
		"⭐ Multigravity가 유용하셨나요? GitHub 스타는 이 MIT 프로젝트와 무료 릴레이 유지에 큰 힘이 돼요:\n   "+updateStarRepoURL+"\n",
		"⭐ Achou o Multigravity útil? Uma estrela no GitHub ajuda a manter este projeto MIT e os relays gratuitos:\n   "+updateStarRepoURL+"\n",
	)
}

func formatFirstPairCommunityHint() string {
	return "\n" + i18n.T8(
		"⭐ 首次配对成功！欢迎点 Star 支持开源，或加入交流群: "+updateStarRepoURL+" · 💬 "+firstPairWeChatURL+"\n",
		"⭐ 首次配對成功！歡迎點 Star 支持開源，或加入社群交流: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ First device paired! Star on GitHub or join @mgyapp: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ 初回ペアリング完了！GitHub スターや @mgyapp コミュニティもお気軽に: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ İlk cihaz eşleştirildi! GitHub'da yıldız verin veya @mgyapp topluluğuna katılın: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ Đã ghép nối thiết bị đầu tiên! Tặng sao trên GitHub hoặc tham gia @mgyapp: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ 첫 기기 페어링 완료! GitHub 스타나 @mgyapp 커뮤니티에도 함께해 보세요: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
		"⭐ Primeiro dispositivo pareado! Dê uma estrela no GitHub ou entre em @mgyapp: "+updateStarRepoURL+" · 💬 "+firstPairTelegramURL+"\n",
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
	fmt.Printf(i18n.T8(`Multigravity (mgy) %s - 检查并一键更新网关二进制

用法:
  mgy update [参数]

常用示例:
  mgy update                  检查并自动升级到最新正式版
  mgy update -check           仅检查是否有新版本，不执行下载替换
  mgy update -force           强制重新下载并覆盖当前版本
  mgy update -version v1.2.0  安装或回滚到指定版本

参数说明:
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
  mgy update -check           僅檢查是否有新版本，不執行下載替換
  mgy update -force           強制重新下載並覆寫目前版本
  mgy update -version v1.2.0  安裝或回復至指定版本

參數說明:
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
  mgy update -check           Check for updates without installing
  mgy update -force           Force re-download and reinstall
  mgy update -version v1.2.0  Install or roll back to a specific version

Flags:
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
  mgy update -check           更新の有無のみ確認（インストールしない）
  mgy update -force           強制的に再ダウンロードして上書き
  mgy update -version v1.2.0  指定バージョンへ更新またはロールバック

オプション:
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
  mgy update -check           Kurmadan yalnızca güncellemeleri denetle
  mgy update -force           Yeniden indirmeye ve kurmaya zorla
  mgy update -version v1.2.0  Belirli bir sürümü kur veya o sürüme geri dön

Bayraklar:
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
  mgy update -check           Chỉ kiểm tra cập nhật mà không cài đặt
  mgy update -force           Bắt buộc tải lại và cài đặt lại
  mgy update -version v1.2.0  Cài đặt hoặc quay về phiên bản chỉ định

Cờ:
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
  mgy update -check           설치 없이 업데이트 여부만 확인
  mgy update -force           강제로 다시 다운로드하여 재설치
  mgy update -version v1.2.0  지정한 버전으로 설치 또는 롤백

플래그:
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
  mgy update -check           Apenas verificar atualizações sem instalar
  mgy update -force           Forçar novo download e reinstalação
  mgy update -version v1.2.0  Instalar ou reverter para uma versão específica

Opções:
  -check              Apenas verificar atualizações
  -force              Forçar reinstalação
  -version <ver>      Versão de destino (ex.: v1.2.0 ou 1.2.0)
  -port <port>        Porta do gateway local para verificar (padrão: %d)

Variáveis de ambiente:
  MULTIGRAVITY_REPO            Repositório GitHub personalizado (padrão: %s)
  MULTIGRAVITY_UPDATE_CHECK    Defina como 0/false para desativar verificações ao iniciar
`), Version, defaultPort(), updater.DefaultRepo)
}
