package main

import (
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
)

// cliInstancesData is the payload returned by `mgy instances --json`.
//
// It is a strictly local, read-only inventory: it never opens network connections, never reads
// admin_token or CSRF tokens, and never attaches to any upstream. That keeps it safe to run from
// any profile without weakening the per-profile fail-closed isolation.
type cliInstancesData struct {
	ObservedAt          string        `json:"observed_at"`
	ActiveProfile       string        `json:"active_profile"`
	GatewayProfilesRoot string        `json:"gateway_profiles_root"`
	ParaGravityRoot     string        `json:"paragravity_root"`
	Instances           []cliInstance `json:"instances"`
}

type cliInstance struct {
	Profile     string                 `json:"profile"` // "" for the default (primary) instance
	IsDefault   bool                   `json:"is_default"`
	Active      bool                   `json:"active"`  // targeted by this invocation's --profile / MGY_PROFILE
	Sources     []string               `json:"sources"` // "default" | "gateway" | "paragravity"
	Gateway     cliInstanceGateway     `json:"gateway"`
	Antigravity cliInstanceAntigravity `json:"antigravity"`
	// LauncherPath is the per-profile desktop launcher remote wake would open (macOS, named profiles
	// only): the profile's own MGY_DESKTOP_APP_PATH when it passes the strict checks, else the unique
	// bundle declaring MGYProfile=<profile>. "" when there is none.
	LauncherPath string   `json:"launcher_path"`
	Warnings     []string `json:"warnings"`
}

type cliInstanceGateway struct {
	DataDir       string `json:"data_dir"`
	Exists        bool   `json:"exists"`
	State         string `json:"state"` // "running" | "stopped"
	PID           int    `json:"pid"`
	Version       string `json:"version"`
	ListenHost    string `json:"listen_host"`
	ListenPort    int    `json:"listen_port"`    // live port while running, else 0
	PersistedPort int    `json:"persisted_port"` // <data_dir>/profile_port, 0 when absent
	DefaultPort   int    `json:"default_port"`   // deterministic default when nothing is persisted
}

type cliInstanceAntigravity struct {
	DataDir   string `json:"data_dir"`
	Source    string `json:"source"` // "env_file" | "paragravity" | "default" | "none"
	Exists    bool   `json:"exists"`
	State     string `json:"state"` // "running" | "stopped" | "unresolved"
	PID       int    `json:"pid"`
	LSVersion string `json:"ls_version"`
}

// Stable per-instance warning codes.
const (
	instWarnAGUnresolved = "antigravity_data_dir_unresolved"
	instWarnAGMissing    = "antigravity_data_dir_missing"
	// MGY_DESKTOP_APP_PATH in the profile's .env is set but strict mode would refuse it.
	instWarnLauncherRejected = "profile_launcher_rejected"
	// Several launchers declare this profile; remote wake stays disabled until one is chosen.
	instWarnLauncherAmbiguous = "profile_launcher_ambiguous"
)

type instancesDeps struct {
	stdout        io.Writer
	stderr        io.Writer
	now           func() time.Time
	activeProfile func() string
	probeLockHeld func(dataDir string) (held bool, exists bool)
	readRuntime   func(dataDir string) (*gatewayRuntimeMetadata, bool)
	probeDaemon   func(agDataDir string) inspector.DaemonDirStatus
	// Launcher lookup (nil discoverLaunchers disables it, as on non-macOS hosts).
	discoverLaunchers     func() map[string][]string
	checkExplicitLauncher func(path, profile string) inspector.ProfileLauncherResolution
}

func defaultInstancesDeps() instancesDeps {
	deps := instancesDeps{
		stdout:        os.Stdout,
		stderr:        os.Stderr,
		now:           time.Now,
		activeProfile: config.ActiveProfile,
		probeLockHeld: probeInstanceLockHeld,
		readRuntime:   readRuntimeMetadata,
		probeDaemon:   inspector.ProbeDaemonDir,
	}
	if inspector.ProfileLauncherDiscoverySupported() {
		deps.discoverLaunchers = inspector.DiscoverProfileLaunchers
		deps.checkExplicitLauncher = inspector.CheckExplicitProfileLauncher
	}
	return deps
}

func runInstancesCmd(args []string, opts globalCLIOptions) {
	if code := executeInstancesCmd(args, opts, defaultInstancesDeps()); code != 0 {
		os.Exit(code)
	}
}

func executeInstancesCmd(args []string, opts globalCLIOptions, deps instancesDeps) int {
	if !opts.JSON && hasHelpArg(args) {
		printInstancesHelp(deps.stdout)
		return 0
	}
	fs := flag.NewFlagSet("instances", flag.ContinueOnError)
	if opts.JSON {
		fs.SetOutput(io.Discard)
	} else {
		fs.SetOutput(deps.stderr)
		fs.Usage = func() { printInstancesHelp(deps.stderr) }
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp && !opts.JSON {
			return 0
		}
		if opts.JSON {
			_ = writeCLIJSONError(deps.stdout, "instances", cliErrInvalidArgs, err.Error(), nil, nil)
		}
		return 1
	}
	if fs.NArg() > 0 {
		msg := fmt.Sprintf("unexpected arguments for instances: %s", strings.Join(fs.Args(), " "))
		if opts.JSON {
			_ = writeCLIJSONError(deps.stdout, "instances", cliErrInvalidArgs, msg, nil, nil)
		} else {
			_, _ = fmt.Fprintf(deps.stderr, "❌ %s\n", msg)
		}
		return 1
	}

	data := collectInstancesData(deps)
	if opts.JSON {
		if err := writeCLIJSONOK(deps.stdout, "instances", data); err != nil {
			return 1
		}
		return 0
	}
	printInstancesHuman(deps.stdout, data)
	return 0
}

func collectInstancesData(deps instancesDeps) cliInstancesData {
	now := time.Now
	if deps.now != nil {
		now = deps.now
	}
	active := ""
	if deps.activeProfile != nil {
		active = deps.activeProfile()
	}

	data := cliInstancesData{
		ObservedAt:          now().UTC().Format(time.RFC3339),
		ActiveProfile:       active,
		GatewayProfilesRoot: absCleanPath(config.GatewayProfilesRoot()),
		ParaGravityRoot:     absCleanPath(config.ParaGravityProfilesRoot()),
		Instances:           []cliInstance{},
	}

	data.Instances = append(data.Instances, collectInstance("", active, deps))

	gwSet := make(map[string]bool)
	for _, p := range config.ListGatewayProfiles() {
		gwSet[p] = true
	}
	pgSet := make(map[string]bool)
	for _, p := range config.ListParaGravityProfiles() {
		pgSet[p] = true
	}
	names := make([]string, 0, len(gwSet)+len(pgSet)+1)
	for p := range gwSet {
		names = append(names, p)
	}
	for p := range pgSet {
		if !gwSet[p] {
			names = append(names, p)
		}
	}
	// Always list the targeted profile, even before either side has created its directory.
	if active != "" && !gwSet[active] && !pgSet[active] {
		names = append(names, active)
	}
	sort.Strings(names)
	var launchers map[string][]string
	if deps.discoverLaunchers != nil && len(names) > 0 {
		launchers = deps.discoverLaunchers()
	}
	for _, p := range names {
		inst := collectInstance(p, active, deps)
		if deps.discoverLaunchers != nil {
			resolveInstanceLauncher(&inst, launchers, deps)
		}
		inst.Sources = []string{}
		if gwSet[p] {
			inst.Sources = append(inst.Sources, "gateway")
		}
		if pgSet[p] {
			inst.Sources = append(inst.Sources, "paragravity")
		}
		data.Instances = append(data.Instances, inst)
	}
	return data
}

// resolveInstanceLauncher fills launcher_path the way a strict gateway for that profile would choose
// its launch target, reading MGY_DESKTOP_APP_PATH from the profile's own .env (never from this process).
func resolveInstanceLauncher(inst *cliInstance, launchers map[string][]string, deps instancesDeps) {
	if inst.Profile == "" {
		return
	}
	explicit := ""
	if inst.Gateway.DataDir != "" {
		explicit = strings.Trim(config.ReadEnvFileValue(filepath.Join(inst.Gateway.DataDir, ".env"), "MGY_DESKTOP_APP_PATH", "MULTIGRAVITY_DESKTOP_APP_PATH"), `"'`)
	}
	var res inspector.ProfileLauncherResolution
	if explicit != "" && deps.checkExplicitLauncher != nil {
		res = deps.checkExplicitLauncher(explicit, inst.Profile)
		if res.Path == "" {
			inst.Warnings = append(inst.Warnings, instWarnLauncherRejected)
		}
	} else {
		res = inspector.PickProfileLauncher(launchers[inst.Profile])
		if res.Problem == inspector.LauncherProblemAmbiguous {
			inst.Warnings = append(inst.Warnings, instWarnLauncherAmbiguous)
		}
	}
	inst.LauncherPath = res.Path
}

func collectInstance(profile, active string, deps instancesDeps) cliInstance {
	inst := cliInstance{
		Profile:   profile,
		IsDefault: profile == "",
		Active:    profile == active,
		Sources:   []string{"default"},
		Warnings:  []string{},
	}

	// Gateway side.
	gwDir := defaultGatewayDataDirPath()
	inst.Gateway.DefaultPort = 58900
	if profile != "" {
		if dir, err := config.GetProfileDataDir(profile); err == nil {
			gwDir = absCleanPath(dir)
		} else {
			gwDir = ""
		}
		inst.Gateway.DefaultPort = profileDefaultPort(profile)
		inst.Gateway.PersistedPort = config.ReadPersistedProfilePort(gwDir)
	}
	inst.Gateway.DataDir = gwDir
	inst.Gateway.State = "stopped"
	if gwDir != "" {
		if fi, err := os.Stat(gwDir); err == nil && fi.IsDir() {
			inst.Gateway.Exists = true
			held := false
			if deps.probeLockHeld != nil {
				held, _ = deps.probeLockHeld(gwDir)
			}
			if held {
				inst.Gateway.State = "running"
				if deps.readRuntime != nil {
					if meta, ok := deps.readRuntime(gwDir); ok && meta != nil {
						inst.Gateway.PID = meta.PID
						inst.Gateway.Version = strings.TrimSpace(meta.Version)
						inst.Gateway.ListenHost = strings.TrimSpace(meta.ListenHost)
						inst.Gateway.ListenPort = meta.ListenPort
					}
				}
			}
		}
	}

	// Antigravity side: the same precedence the gateway itself applies at startup for this instance
	// (profile .env first, then ParaGravity auto-binding), evaluated from files only so the result
	// does not depend on which profile this invocation happens to run under.
	agDir, source := "", "none"
	if gwDir != "" {
		if v := config.ReadEnvFileValue(filepath.Join(gwDir, ".env"), "MGY_ANTIGRAVITY_DATA_DIR", "MULTIGRAVITY_ANTIGRAVITY_DATA_DIR"); v != "" {
			agDir, source = filepath.Clean(expandHomePath(v)), "env_file"
		}
	}
	if agDir == "" {
		if profile != "" {
			if d := config.ResolveParaGravityAntigravityDataDir(profile); d != "" {
				agDir, source = d, "paragravity"
			}
		} else if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			agDir, source = filepath.Join(home, ".gemini", "antigravity"), "default"
		}
	}
	inst.Antigravity.Source = source
	if agDir == "" {
		inst.Antigravity.State = "unresolved"
		inst.Warnings = append(inst.Warnings, instWarnAGUnresolved)
		return inst
	}
	inst.Antigravity.DataDir = absCleanPath(agDir)
	inst.Antigravity.State = "stopped"
	if fi, err := os.Stat(inst.Antigravity.DataDir); err == nil && fi.IsDir() {
		inst.Antigravity.Exists = true
		if deps.probeDaemon != nil {
			if st := deps.probeDaemon(inst.Antigravity.DataDir); st.Running {
				inst.Antigravity.State = "running"
				inst.Antigravity.PID = st.PID
				inst.Antigravity.LSVersion = st.LSVersion
			}
		}
	} else if profile != "" || source == "env_file" {
		inst.Warnings = append(inst.Warnings, instWarnAGMissing)
	}
	return inst
}

func printInstancesHelp(w io.Writer) {
	_, _ = fmt.Fprint(w, i18n.T20(
		"用法: mgy instances [--json]\n\n列出本机所有 Multigravity 实例（默认实例、~/.multigravity/profiles 与 ParaGravity 分身），显示各自网关端口、运行状态与绑定的 Antigravity 数据目录。只读本地文件，不联网，不读取令牌。\n",
		"用法: mgy instances [--json]\n\n列出本機所有 Multigravity 實例（預設實例、~/.multigravity/profiles 與 ParaGravity 分身），顯示各自閘道連接埠、執行狀態與綁定的 Antigravity 資料目錄。僅讀取本機檔案，不連網，不讀取權杖。\n",
		"Usage: mgy instances [--json]\n\nList every local Multigravity instance (default, ~/.multigravity/profiles, and ParaGravity profiles) with its gateway port, running state, and bound Antigravity data directory. Reads local files only: no network, no tokens.\n",
		"使い方: mgy instances [--json]\n\nこのマシンの Multigravity インスタンス（既定、~/.multigravity/profiles、ParaGravity プロファイル）を一覧表示し、ゲートウェイのポート、稼働状態、紐づく Antigravity データディレクトリを示します。ローカルファイルのみを読み取り、通信やトークンの読み取りは行いません。\n",
		"Kullanım: mgy instances [--json]\n\nYerel tüm Multigravity örneklerini (varsayılan, ~/.multigravity/profiles ve ParaGravity profilleri) ağ geçidi portu, çalışma durumu ve bağlı Antigravity veri dizini ile listeler. Yalnızca yerel dosyaları okur; ağ veya token kullanılmaz.\n",
		"Cách dùng: mgy instances [--json]\n\nLiệt kê mọi phiên bản Multigravity trên máy (mặc định, ~/.multigravity/profiles và hồ sơ ParaGravity) cùng cổng gateway, trạng thái chạy và thư mục dữ liệu Antigravity được gắn. Chỉ đọc tệp cục bộ, không dùng mạng, không đọc token.\n",
		"사용법: mgy instances [--json]\n\n이 기기의 모든 Multigravity 인스턴스(기본, ~/.multigravity/profiles, ParaGravity 프로필)를 게이트웨이 포트, 실행 상태, 연결된 Antigravity 데이터 디렉터리와 함께 표시합니다. 로컬 파일만 읽으며 네트워크나 토큰은 사용하지 않습니다.\n",
		"Uso: mgy instances [--json]\n\nLista todas as instâncias locais do Multigravity (padrão, ~/.multigravity/profiles e perfis ParaGravity) com porta do gateway, estado e diretório de dados do Antigravity vinculado. Lê apenas arquivos locais, sem rede e sem tokens.\n",
		"Использование: mgy instances [--json]\n\nПоказывает все локальные экземпляры Multigravity (по умолчанию, ~/.multigravity/profiles и профили ParaGravity): порт шлюза, состояние и привязанный каталог данных Antigravity. Читает только локальные файлы, без сети и токенов.\n",
		"Uso: mgy instances [--json]\n\nLista todas las instancias locales de Multigravity (predeterminada, ~/.multigravity/profiles y perfiles de ParaGravity) con el puerto del gateway, su estado y el directorio de datos de Antigravity vinculado. Solo lee archivos locales, sin red ni tokens.\n",
		"Verwendung: mgy instances [--json]\n\nListet alle lokalen Multigravity-Instanzen (Standard, ~/.multigravity/profiles und ParaGravity-Profile) mit Gateway-Port, Status und zugeordnetem Antigravity-Datenordner auf. Liest nur lokale Dateien, ohne Netzwerk und ohne Tokens.\n",
		"Utilisation : mgy instances [--json]\n\nListe toutes les instances Multigravity locales (par défaut, ~/.multigravity/profiles et profils ParaGravity) avec le port de la passerelle, leur état et le dossier de données Antigravity associé. Lit uniquement des fichiers locaux, sans réseau ni jetons.\n",
		"Penggunaan: mgy instances [--json]\n\nMenampilkan semua instans Multigravity lokal (default, ~/.multigravity/profiles, dan profil ParaGravity) beserta port gateway, status, dan direktori data Antigravity yang terhubung. Hanya membaca file lokal, tanpa jaringan dan token.\n",
		"การใช้งาน: mgy instances [--json]\n\nแสดงอินสแตนซ์ Multigravity ทั้งหมดบนเครื่อง (ค่าเริ่มต้น, ~/.multigravity/profiles และโปรไฟล์ ParaGravity) พร้อมพอร์ตเกตเวย์ สถานะ และโฟลเดอร์ข้อมูล Antigravity ที่ผูกไว้ อ่านเฉพาะไฟล์ในเครื่อง ไม่ใช้เครือข่ายหรือโทเค็น\n",
		"Uso: mgy instances [--json]\n\nElenca tutte le istanze locali di Multigravity (predefinita, ~/.multigravity/profiles e profili ParaGravity) con porta del gateway, stato di esecuzione e directory dati Antigravity associata. Legge solo file locali: nessuna rete, nessun Token.\n",
		"Użycie: mgy instances [--json]\n\nWyświetla wszystkie lokalne instancje Multigravity (domyślną, ~/.multigravity/profiles oraz profile ParaGravity) wraz z portem bramy, stanem działania i przypisanym katalogiem danych Antigravity. Odczytuje tylko pliki lokalne: bez sieci i bez Tokenów.\n",
		"الاستخدام: mgy instances [--json]\n\nعرض جميع نسخ Multigravity المحلية (الافتراضية و~/.multigravity/profiles وملفات ParaGravity) مع منفذ البوابة وحالة التشغيل ومجلد بيانات Antigravity المرتبط. يقرأ الملفات المحلية فقط: بلا شبكة وبلا Token.\n",
		"Використання: mgy instances [--json]\n\nПоказує всі локальні екземпляри Multigravity (типовий, ~/.multigravity/profiles і профілі ParaGravity) з портом шлюзу, станом роботи та прив'язаним каталогом даних Antigravity. Читає лише локальні файли: без мережі та без токенів.\n",
		"שימוש: mgy instances [--json]\n\nמציג את כל מופעי Multigravity המקומיים (ברירת מחדל, ~/.multigravity/profiles ופרופילי ParaGravity) עם פורט השער, מצב ההפעלה ותיקיית הנתונים המקושרת של Antigravity. קורא קבצים מקומיים בלבד: ללא רשת וללא טוקנים.\n",
		"Penggunaan: mgy instances [--json]\n\nMenyenaraikan semua tika Multigravity tempatan (lalai, ~/.multigravity/profiles dan profil ParaGravity) berserta port get laluan, status berjalan dan direktori data Antigravity yang dipautkan. Hanya membaca fail tempatan: tiada rangkaian, tiada token.\n",
	))
}

func instancesStateLabel(state string) string {
	switch state {
	case "running":
		return i18n.T20("🟢 运行中", "🟢 執行中", "🟢 running", "🟢 稼働中", "🟢 çalışıyor", "🟢 đang chạy", "🟢 실행 중", "🟢 em execução", "🟢 работает", "🟢 activo", "🟢 läuft", "🟢 actif", "🟢 berjalan", "🟢 กำลังทำงาน", "🟢 in esecuzione", "🟢 działa", "🟢 قيد التشغيل", "🟢 працює", "🟢 פועל", "🟢 berjalan")
	case "unresolved":
		return i18n.T20("🟡 未绑定", "🟡 未綁定", "🟡 unbound", "🟡 未設定", "🟡 bağlı değil", "🟡 chưa gắn", "🟡 미연결", "🟡 não vinculado", "🟡 не привязан", "🟡 sin vincular", "🟡 nicht gebunden", "🟡 non lié", "🟡 belum terhubung", "🟡 ยังไม่ผูก", "🟡 non associato", "🟡 nieprzypisany", "🟡 غير مرتبط", "🟡 не прив'язано", "🟡 לא מקושר", "🟡 tidak dipautkan")
	default:
		return i18n.T20("⚪ 未运行", "⚪ 未執行", "⚪ stopped", "⚪ 停止中", "⚪ durdu", "⚪ đã dừng", "⚪ 중지됨", "⚪ parado", "⚪ остановлен", "⚪ detenido", "⚪ gestoppt", "⚪ arrêté", "⚪ berhenti", "⚪ หยุดอยู่", "⚪ fermo", "⚪ zatrzymany", "⚪ متوقف", "⚪ зупинено", "⚪ נעצר", "⚪ dihentikan")
	}
}

func instancesPortText(g cliInstanceGateway) string {
	if g.State == "running" && g.ListenPort > 0 {
		host := strings.Trim(strings.TrimSpace(g.ListenHost), "[]")
		if host == "" {
			return ":" + strconv.Itoa(g.ListenPort)
		}
		return net.JoinHostPort(host, strconv.Itoa(g.ListenPort))
	}
	if g.PersistedPort > 0 {
		return "(" + strconv.Itoa(g.PersistedPort) + ")"
	}
	return "(" + strconv.Itoa(g.DefaultPort) + ")"
}

func printInstancesHuman(w io.Writer, d cliInstancesData) {
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, i18n.T20(
		"🧭 Multigravity (mgy) 本机实例",
		"🧭 Multigravity (mgy) 本機實例",
		"🧭 Multigravity (mgy) Local Instances",
		"🧭 Multigravity (mgy) ローカルインスタンス",
		"🧭 Multigravity (mgy) Yerel Örnekler",
		"🧭 Phiên bản Multigravity (mgy) trên máy",
		"🧭 Multigravity (mgy) 로컬 인스턴스",
		"🧭 Instâncias locais do Multigravity (mgy)",
		"🧭 Локальные экземпляры Multigravity (mgy)",
		"🧭 Instancias locales de Multigravity (mgy)",
		"🧭 Lokale Multigravity (mgy)-Instanzen",
		"🧭 Instances locales Multigravity (mgy)",
		"🧭 Instans lokal Multigravity (mgy)",
		"🧭 อินสแตนซ์ Multigravity (mgy) บนเครื่อง",
		"🧭 Istanze locali Multigravity (mgy)",
		"🧭 Lokalne instancje Multigravity (mgy)",
		"🧭 نسخ Multigravity (mgy) المحلية",
		"🧭 Локальні екземпляри Multigravity (mgy)",
		"🧭 מופעי Multigravity (mgy) מקומיים",
		"🧭 Tika Tempatan Multigravity (mgy)",
	))
	_, _ = fmt.Fprintln(w, "--------------------------------------------------")
	for _, inst := range d.Instances {
		marker := " "
		if inst.Active {
			marker = "*"
		}
		name := inst.Profile
		if inst.IsDefault {
			name = "(default)"
		}
		_, _ = fmt.Fprintf(w, "%s %-16s gateway %-14s %-22s antigravity %s\n",
			marker, name,
			instancesStateLabel(inst.Gateway.State), instancesPortText(inst.Gateway),
			instancesStateLabel(inst.Antigravity.State),
		)
		if inst.Antigravity.DataDir != "" {
			_, _ = fmt.Fprintf(w, "    %s [%s]\n", inst.Antigravity.DataDir, inst.Antigravity.Source)
		}
		if inst.LauncherPath != "" {
			_, _ = fmt.Fprintf(w, "    launcher: %s\n", inst.LauncherPath)
		}
		for _, warn := range inst.Warnings {
			_, _ = fmt.Fprintf(w, "    ⚠️  %s\n", warn)
		}
	}
	_, _ = fmt.Fprintln(w, "--------------------------------------------------")
	_, _ = fmt.Fprintln(w)
}
