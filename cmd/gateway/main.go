package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"text/tabwriter"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/hub"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/localtls"
	"antigravity-mobile/internal/logx"
	"antigravity-mobile/internal/netutil"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/power"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/relay"
	"antigravity-mobile/internal/tunnel"
	"antigravity-mobile/internal/updater"
	"antigravity-mobile/web"
)

// Version represents the Multigravity Gateway release version.
var Version = "1.3.3"

// envDisabled reports whether an opt-out switch is explicitly turned off ("0", "false", "off", "no").
func envDisabled(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "0", "false", "off", "no":
		return true
	}
	return false
}

// extractLangFlag extracts --lang or -lang flag from the arguments slice and returns the value.
func extractLangFlag(args *[]string) string {
	var lang string
	filtered := make([]string, 0, len(*args))
	for i := 0; i < len(*args); i++ {
		arg := (*args)[i]
		if arg == "--lang" || arg == "-lang" {
			if i+1 < len(*args) {
				lang = (*args)[i+1]
				i++
				continue
			}
		} else if strings.HasPrefix(arg, "--lang=") {
			lang = strings.TrimPrefix(arg, "--lang=")
			continue
		} else if strings.HasPrefix(arg, "-lang=") {
			lang = strings.TrimPrefix(arg, "-lang=")
			continue
		}
		filtered = append(filtered, arg)
	}
	*args = filtered
	return lang
}

func normalizeTopLevelCommand(arg string) string {
	switch arg {
	case "version", "-v", "-version", "--version":
		return "version"
	case "help", "-h", "-help", "--help":
		return "help"
	default:
		return arg
	}
}

func main() {
	// Fast-path: Antigravity PreInvocation hook (`mgy rehydrate-hook`) must emit pure JSON on stdout
	// with zero console initialization or banner noise.
	if len(os.Args) >= 2 && os.Args[1] == "rehydrate-hook" {
		if err := proxy.RunRehydrateHook(os.Stdin, os.Stdout); err != nil {
			_, _ = io.WriteString(os.Stdout, "{}\n")
		}
		return
	}

	// 0. Pre-extract global CLI flags (--json, --data-dir, --lang) BEFORE loading .env so
	// --data-dir overrides MULTIGRAVITY_DATA_DIR prior to reading .env / admin_token / auth_store.
	args, cliOpts, globalFlagErr := extractGlobalCLIFlags(os.Args[1:])
	if cliOpts.JSON {
		silenceLogsForJSON()
	} else {
		// Initialize console output synchronization so concurrent logs don't tear terminal output
		auth.InitConsoleSync()
		logx.Init(log.Writer())
	}

	if globalFlagErr != nil {
		if cliOpts.JSON {
			_ = writeCLIJSONError(os.Stdout, inferCommandName(args), cliErrInvalidArgs, globalFlagErr.Error(), nil, nil)
		} else {
			fmt.Fprintf(os.Stderr, "❌ %v\n", globalFlagErr)
		}
		os.Exit(1)
	}

	if cliOpts.DataDir != "" {
		if _, err := applyGlobalDataDirOverride(cliOpts.DataDir); err != nil {
			if cliOpts.JSON {
				_ = writeCLIJSONError(os.Stdout, inferCommandName(args), cliErrInvalidArgs, err.Error(), nil, nil)
			} else {
				fmt.Fprintf(os.Stderr, "❌ %v\n", err)
			}
			os.Exit(1)
		}
	}

	// 0.1. Load .env configuration (respecting any --data-dir override applied above)
	config.LoadDotEnv()

	i18n.Init(cliOpts.Lang)

	if len(args) > 0 {
		cmd := normalizeTopLevelCommand(args[0])
		if cliOpts.JSON && !supportsJSONCommand(args) {
			errCmd, errMsg := unsupportedJSONCommandError(args[0])
			_ = writeCLIJSONError(os.Stdout, errCmd, cliErrInvalidArgs, errMsg, nil, nil)
			os.Exit(1)
		}

		switch cmd {
		case "status":
			runStatusCmd(args[1:], cliOpts)
			return
		case "stop":
			runStopCmd(args[1:], cliOpts)
			return
		case "pair":
			runPairCmd(args[1:])
			return
		case "url", "web":
			runURLCmd(args[1:])
			return
		case "cockpit":
			cockpit.RunCockpitCmd(args[1:])
			return
		case "cloudflare", "cf":
			tunnel.RunCloudflareCmd(args[1:])
			return
		case "lan":
			runLanCmd(args[1:])
			return
		case "list":
			runListCmd(args[1:])
			return
		case "clear":
			runClearCmd(args[1:])
			return
		case "update", "upgrade":
			runUpdateCmd(args[1:])
			return
		case "service", "daemon":
			runServiceCmd(args[1:], cliOpts)
			return
		case "version":
			runVersionCmd(args[1:], cliOpts)
			return
		case "help":
			runHelpCmd()
			return
		case "run":
			runGatewayServer(args[1:])
			return
		case "hub":
			runHubCmd(args[1:])
			return
		case "node":
			runNodeCmd(args[1:])
			return
		default:
			if strings.HasPrefix(args[0], "-") {
				runGatewayServer(args)
				return
			}
			fmt.Fprintf(os.Stderr, i18n.T14(
				"❌ 未知子命令: %s\n\n",
				"❌ 未知子指令: %s\n\n",
				"❌ Unknown subcommand: %s\n\n",
				"❌ 不明なサブコマンド: %s\n\n",
				"❌ Bilinmeyen alt komut: %s\n\n",
				"❌ Lệnh con không hợp lệ: %s\n\n",
				"❌ 알 수 없는 하위 명령어: %s\n\n",
				"❌ Subcomando desconhecido: %s\n\n",
				"❌ Неизвестная подкоманда: %s\n\n",
				"❌ Subcomando desconocido: %s\n\n",
				"❌ Unbekannter Unterbefehl: %s\n\n",
				"❌ Sous-commande inconnue : %s\n\n",
				"❌ Subperintah tidak dikenal: %s\n\n",
				"❌ คำสั่งย่อยไม่รู้จัก: %s\n\n",
			), args[0])
			runHelpCmd()
			os.Exit(1)
		}
	} else {
		if cliOpts.JSON {
			_ = writeCLIJSONError(os.Stdout, "run", cliErrInvalidArgs, `command "run" does not support --json (check capabilities via mgy version --json)`, nil, nil)
			os.Exit(1)
		}
		runGatewayServer(nil)
	}
}

func firstNonEmptyEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func defaultHost() string {
	return os.Getenv("MULTIGRAVITY_HOST")
}

func defaultPort() int {
	defaultPort := 58900
	envPort := os.Getenv("MULTIGRAVITY_PORT")
	if envPort != "" {
		if p, err := strconv.Atoi(envPort); err == nil && p > 0 {
			defaultPort = p
		}
	}
	return defaultPort
}

// resolveListenSpec determines the TCP network family and net.JoinHostPort address for the gateway listener.
// By default (enableIPv6 == false), non-IPv6 hosts strictly use "tcp4" to preserve the historical IPv4-only baseline.
// When enableIPv6 is true (or host is an explicit IPv6 literal such as "::", "::1", or an IPv6 address),
// it uses "tcp" (OS dual-stack for wildcard / IPv6 socket for explicit IPv6 literals) unless an explicit IPv4 literal was given.
func resolveListenSpec(host string, port int, enableIPv6 bool) (network, addr string, ipv6Active bool) {
	cleanHost := strings.Trim(strings.TrimSpace(host), "[]")
	addr = net.JoinHostPort(cleanHost, strconv.Itoa(port))

	if cleanHost != "" {
		if ip := net.ParseIP(cleanHost); ip != nil {
			if ip.To4() == nil {
				return "tcp", addr, true
			}
			return "tcp4", addr, false
		}
	}
	if enableIPv6 {
		return "tcp", addr, true
	}
	return "tcp4", addr, false
}

// localControlHost returns the loopback host used by CLI subcommands (`mgy pair`, `mgy list`, `mgy clear`)
// to contact the locally running gateway. Defaults to 127.0.0.1; switches to [::1] only when MULTIGRAVITY_HOST is IPv6 loopback.
func localControlHost() string {
	h := strings.Trim(strings.TrimSpace(defaultHost()), "[]")
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() && ip.To4() == nil {
		return "[" + ip.String() + "]"
	}
	return "127.0.0.1"
}

func runGatewayServer(args []string) {
	runGatewayServerWithMode(modeStandalone, args)
}

func runGatewayServerWithMode(mode gatewayMode, args []string) {
	if restartBinaryPath := runGatewayServerOnce(mode, args); restartBinaryPath != "" {
		performSelfRestart(restartBinaryPath)
	}
}

func runGatewayServerOnce(mode gatewayMode, args []string) string {
	// ==============================================================================
	// 启动项配置参数定义与中文说明
	// 1. host: 监听主机/IP 地址。默认 "" 监听本机所有 IPv4 接口；设为 127.0.0.1 则仅限本机访问
	defaultHost := defaultHost()

	// 2. port: 网关服务 HTTP/WebSocket 监听端口，默认 58900 (可通过 MULTIGRAVITY_PORT 环境变量覆盖)
	defaultPort := defaultPort()

	fsName := "mgy"
	if mode == modeHub {
		fsName = "mgy hub"
	} else if mode == modeNode {
		fsName = "mgy node"
	}
	fs := flag.NewFlagSet(fsName, flag.ExitOnError)
	host := fs.String("host", defaultHost, i18n.T14(
		"网关监听的主机/IP 地址（默认 \"\" 绑定所有 IPv4 网卡，配合 -ipv6 启用 IPv4/IPv6 双栈；设为 127.0.0.1 仅限本机访问）",
		"閘道監聽的主機/IP 位址（預設 \"\" 綁定所有 IPv4 網卡，配合 -ipv6 啟用 IPv4/IPv6 雙堆疊；設為 127.0.0.1 僅限本機存取）",
		"Gateway listening host/IP (default \"\" binds all IPv4 interfaces, or IPv4/IPv6 dual-stack with -ipv6; 127.0.0.1 for local only)",
		"ゲートウェイの待受ホスト/IP（既定 \"\" は全 IPv4 インターフェース、-ipv6 でデュアルスタック、127.0.0.1 でローカル限定）",
		"Gateway dinleme ana bilgisayarı/IP'si (varsayılan \"\" tüm IPv4 arayüzlerine bağlanır, -ipv6 ile çift yığın; yalnızca yerel için 127.0.0.1)",
		"Địa chỉ host/IP lắng nghe của Gateway (mặc định \"\" gắn tất cả giao diện IPv4, dùng -ipv6 cho dual-stack; 127.0.0.1 chỉ nội bộ)",
		"게이트웨이 수신 호스트/IP (기본값 \"\"은 모든 IPv4 인터페이스 바인딩, -ipv6로 듀얼 스택, 127.0.0.1은 로컬 전용)",
		"Host/IP de escuta do Gateway (padrão \"\" vincula todas as interfaces IPv4, ou dual-stack com -ipv6; 127.0.0.1 apenas local)",
		"Хост/IP прослушивания шлюза (по умолчанию \"\" — все IPv4-интерфейсы, с -ipv6 — dual-stack IPv4/IPv6; 127.0.0.1 — только локально)",
		"Host/IP de escucha del Gateway (por defecto \"\" enlaza todas las interfaces IPv4, o dual-stack con -ipv6; 127.0.0.1 solo local)",
		"Listen-Host/IP des Gateways (Standard \"\" bindet alle IPv4-Schnittstellen, mit -ipv6 IPv4/IPv6-Dual-Stack; 127.0.0.1 nur lokal)",
		"Hôte/IP d'écoute de la passerelle (par défaut \"\" : toutes les interfaces IPv4, ou double pile avec -ipv6 ; 127.0.0.1 en local uniquement)",
		"Host/IP dengar Gateway (bawaan \"\" mengikat semua antarmuka IPv4, atau dual-stack dengan -ipv6; 127.0.0.1 khusus lokal)",
		"โฮสต์/IP ที่เกตเวย์รับฟัง (ค่าเริ่มต้น \"\" รับฟังทุกอินเทอร์เฟซ IPv4 หรือสองสแต็กด้วย -ipv6; 127.0.0.1 เฉพาะในเครื่อง)",
	))
	port := fs.Int("port", defaultPort, i18n.T14(
		"网关 HTTP/WebSocket 监听端口（默认 58900）",
		"閘道 HTTP/WebSocket 監聽連接埠（預設 58900）",
		"Gateway HTTP/WebSocket listening port (default 58900)",
		"ゲートウェイの HTTP/WebSocket 待受ポート（既定 58900）",
		"Gateway HTTP/WebSocket dinleme portu (varsayılan 58900)",
		"Cổng lắng nghe HTTP/WebSocket của Gateway (mặc định 58900)",
		"게이트웨이 HTTP/WebSocket 수신 포트 (기본값 58900)",
		"Porta de escuta HTTP/WebSocket do Gateway (padrão 58900)",
		"Порт HTTP/WebSocket шлюза (по умолчанию 58900)",
		"Puerto de escucha HTTP/WebSocket del Gateway (por defecto 58900)",
		"HTTP/WebSocket-Port des Gateways (Standard 58900)",
		"Port d'écoute HTTP/WebSocket de la passerelle (par défaut : 58900)",
		"Port dengar HTTP/WebSocket Gateway (bawaan 58900)",
		"พอร์ตฟัง HTTP/WebSocket ของเกตเวย์ (ค่าเริ่มต้น 58900)",
	))
	enableIPv6 := fs.Bool("ipv6", config.GetEnableIPv6(), i18n.T14(
		"启用 IPv4/IPv6 双栈监听，支持 IPv6 局域网/Tailscale/DDNS 直连（默认关闭仅监听 IPv4，环境变量: MULTIGRAVITY_ENABLE_IPV6=1）",
		"啟用 IPv4/IPv6 雙堆疊監聽，支援 IPv6 區域網路/Tailscale/DDNS 直連（預設關閉僅監聽 IPv4，環境變數: MULTIGRAVITY_ENABLE_IPV6=1）",
		"Enable IPv4/IPv6 dual-stack listening for IPv6 LAN/Tailscale/DDNS direct access (default: false/IPv4-only, env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"IPv4/IPv6 デュアルスタック待受を有効化（既定: false/IPv4 のみ、環境変数: MULTIGRAVITY_ENABLE_IPV6=1）",
		"IPv6 LAN/Tailscale/DDNS doğrudan erişimi için IPv4/IPv6 çift yığın dinlemeyi etkinleştir (varsayılan: false/yalnızca IPv4, ortam değişkeni: MULTIGRAVITY_ENABLE_IPV6=1)",
		"Bật lắng nghe dual-stack IPv4/IPv6 cho kết nối trực tiếp LAN/Tailscale/DDNS IPv6 (mặc định: false/chỉ IPv4, biến môi trường: MULTIGRAVITY_ENABLE_IPV6=1)",
		"IPv6 LAN/Tailscale/DDNS 직접 접속을 위한 IPv4/IPv6 듀얼 스택 수신 활성화 (기본값: false/IPv4 전용, 환경 변수: MULTIGRAVITY_ENABLE_IPV6=1)",
		"Ativa escuta dual-stack IPv4/IPv6 para acesso direto via LAN/Tailscale/DDNS IPv6 (padrão: false/apenas IPv4, env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"Включить dual-stack IPv4/IPv6 для прямого доступа по IPv6 (LAN/Tailscale/DDNS; по умолчанию false — только IPv4, env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"Activar escucha dual-stack IPv4/IPv6 para acceso directo IPv6 por LAN/Tailscale/DDNS (por defecto: false/solo IPv4, env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"IPv4/IPv6-Dual-Stack-Listen für direkten IPv6-Zugriff via LAN/Tailscale/DDNS aktivieren (Standard: false/nur IPv4, Env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"Activer l'écoute double pile IPv4/IPv6 pour l'accès direct IPv6 via LAN/Tailscale/DDNS (par défaut : false/IPv4 uniquement, env : MULTIGRAVITY_ENABLE_IPV6=1)",
		"Aktifkan dual-stack IPv4/IPv6 untuk akses langsung IPv6 via LAN/Tailscale/DDNS (bawaan: false/hanya IPv4, env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"เปิดการรับฟังสองสแต็ก IPv4/IPv6 สำหรับการเชื่อมต่อ IPv6 โดยตรงผ่าน LAN/Tailscale/DDNS (ค่าเริ่มต้น: false/เฉพาะ IPv4, env: MULTIGRAVITY_ENABLE_IPV6=1)",
	))
	tlsCfg := config.GetTLSConfig()
	tlsCertFlag := fs.String("tls-cert", tlsCfg.CertFile, i18n.T14(
		"可选原生 HTTPS 证书文件路径 (PEM，与 -tls-key 配合在独立端口启用原生 TLS，环境变量: MGY_TLS_CERT)",
		"可選原生 HTTPS 憑證檔案路徑 (PEM，與 -tls-key 配合在獨立連接埠啟用原生 TLS，環境變數: MGY_TLS_CERT)",
		"Optional native HTTPS certificate file path (PEM, pair with -tls-key for native TLS, env: MGY_TLS_CERT)",
		"ネイティブ HTTPS 証明書ファイルパス (PEM、-tls-key と併用して専用ポートでネイティブ TLS を有効化、環境変数: MGY_TLS_CERT)",
		"İsteğe bağlı yerel HTTPS sertifika dosyası yolu (PEM, yerel TLS için -tls-key ile birlikte kullanılır, ortam değişkeni: MGY_TLS_CERT)",
		"Đường dẫn tệp chứng chỉ HTTPS gốc tùy chọn (PEM, kết hợp -tls-key để bật TLS trực tiếp, env: MGY_TLS_CERT)",
		"선택적 기본 HTTPS 인증서 파일 경로 (PEM, -tls-key와 함께 사용하여 자체 TLS 활성화, env: MGY_TLS_CERT)",
		"Caminho opcional do certificado HTTPS nativo (PEM, combine com -tls-key para TLS nativo, env: MGY_TLS_CERT)",
		"Путь к сертификату нативного HTTPS (PEM, вместе с -tls-key для нативного TLS, env: MGY_TLS_CERT)",
		"Ruta opcional del archivo de certificado HTTPS nativo (PEM, combinar con -tls-key para TLS nativo, env: MGY_TLS_CERT)",
		"Optionaler Pfad zur nativen HTTPS-Zertifikatsdatei (PEM, mit -tls-key für natives TLS, Env: MGY_TLS_CERT)",
		"Chemin facultatif du certificat HTTPS natif (PEM, à associer à -tls-key pour activer TLS natif, env : MGY_TLS_CERT)",
		"Jalur file sertifikat HTTPS asli opsional (PEM, padukan dengan -tls-key untuk TLS asli, env: MGY_TLS_CERT)",
		"เส้นทางไฟล์ใบรับรอง HTTPS เนทีฟ (PEM ใช้คู่กับ -tls-key เพื่อเปิด TLS เนทีฟ, env: MGY_TLS_CERT)",
	))
	tlsKeyFlag := fs.String("tls-key", tlsCfg.KeyFile, i18n.T14(
		"可选原生 HTTPS 私钥文件路径 (PEM，与 -tls-cert 配合，环境变量: MGY_TLS_KEY)",
		"可選原生 HTTPS 私鑰檔案路徑 (PEM，與 -tls-cert 配合，環境變數: MGY_TLS_KEY)",
		"Optional native HTTPS private key file path (PEM, pair with -tls-cert, env: MGY_TLS_KEY)",
		"ネイティブ HTTPS 秘密鍵ファイルパス (PEM、-tls-cert と併用、環境変数: MGY_TLS_KEY)",
		"İsteğe bağlı yerel HTTPS özel anahtar dosyası yolu (PEM, -tls-cert ile birlikte kullanılır, ortam değişkeni: MGY_TLS_KEY)",
		"Đường dẫn tệp khóa riêng HTTPS gốc tùy chọn (PEM, kết hợp -tls-cert, env: MGY_TLS_KEY)",
		"선택적 기본 HTTPS 개인 키 파일 경로 (PEM, -tls-cert와 함께 사용, env: MGY_TLS_KEY)",
		"Caminho opcional da chave privada HTTPS nativa (PEM, combine com -tls-cert, env: MGY_TLS_KEY)",
		"Путь к закрытому ключу нативного HTTPS (PEM, вместе с -tls-cert, env: MGY_TLS_KEY)",
		"Ruta opcional del archivo de clave privada HTTPS nativa (PEM, combinar con -tls-cert, env: MGY_TLS_KEY)",
		"Optionaler Pfad zur nativen HTTPS-Privatschlüsseldatei (PEM, mit -tls-cert, Env: MGY_TLS_KEY)",
		"Chemin facultatif de la clé privée HTTPS native (PEM, à associer à -tls-cert, env : MGY_TLS_KEY)",
		"Jalur file kunci privat HTTPS asli opsional (PEM, padukan dengan -tls-cert, env: MGY_TLS_KEY)",
		"เส้นทางไฟล์คีย์ส่วนตัว HTTPS เนทีฟ (PEM ใช้คู่กับ -tls-cert, env: MGY_TLS_KEY)",
	))
	tlsPortFlag := fs.Int("tls-port", tlsCfg.Port, i18n.T14(
		"可选原生 HTTPS 独立监听端口（默认 58943，仅在配置 -tls-cert 与 -tls-key 时启用，环境变量: MGY_TLS_PORT）",
		"可選原生 HTTPS 獨立監聽連接埠（預設 58943，僅在設定 -tls-cert 與 -tls-key 時啟用，環境變數: MGY_TLS_PORT）",
		"Optional dedicated native HTTPS listening port (default 58943, active only when -tls-cert and -tls-key are set, env: MGY_TLS_PORT)",
		"ネイティブ HTTPS 専用待受ポート（既定 58943、-tls-cert と -tls-key の設定時のみ有効、環境変数: MGY_TLS_PORT）",
		"İsteğe bağlı yerel HTTPS dinleme portu (varsayılan 58943, yalnızca -tls-cert ve -tls-key ayarlandığında etkin, ortam değişkeni: MGY_TLS_PORT)",
		"Cổng lắng nghe HTTPS gốc riêng tùy chọn (mặc định 58943, chỉ bật khi có -tls-cert và -tls-key, env: MGY_TLS_PORT)",
		"선택적 기본 HTTPS 전용 수신 포트 (기본값 58943, -tls-cert와 -tls-key 설정 시 활성화, env: MGY_TLS_PORT)",
		"Porta dedicada opcional para HTTPS nativo (padrão 58943, ativa apenas com -tls-cert e -tls-key, env: MGY_TLS_PORT)",
		"Отдельный порт для нативного HTTPS (по умолчанию 58943, активен при заданных -tls-cert и -tls-key, env: MGY_TLS_PORT)",
		"Puerto dedicado opcional para HTTPS nativo (por defecto 58943, activo solo con -tls-cert y -tls-key, env: MGY_TLS_PORT)",
		"Optionaler dedizierter Port für natives HTTPS (Standard 58943, nur aktiv mit -tls-cert und -tls-key, Env: MGY_TLS_PORT)",
		"Port dédié facultatif pour HTTPS natif (par défaut : 58943, actif uniquement avec -tls-cert et -tls-key, env : MGY_TLS_PORT)",
		"Port dengar khusus HTTPS asli opsional (bawaan 58943, aktif hanya bila -tls-cert dan -tls-key diatur, env: MGY_TLS_PORT)",
		"พอร์ตแยกเฉพาะสำหรับ HTTPS เนทีฟ (ค่าเริ่มต้น 58943 ใช้งานเมื่อกำหนด -tls-cert และ -tls-key, env: MGY_TLS_PORT)",
	))
	printQR := fs.Bool("qr", false, i18n.T14(
		"启动时是否输出配对二维码（默认: 未配对时自动输出，已配对时默认隐藏）",
		"啟動時是否輸出配對 QR Code（預設: 未配對時自動輸出，已配對時預設隱藏）",
		"Print pairing QR code on startup (default: auto for unpaired, hidden when paired)",
		"起動時にペアリング QR コードを出力（既定: 未ペアリング時は自動出力、ペアリング済み時は非表示）",
		"Başlangıçta eşleştirme QR kodunu yazdır (varsayılan: eşleşmemişken otomatik, eşleşmişken gizli)",
		"In mã QR ghép nối khi khởi động (mặc định: tự động khi chưa ghép nối, ẩn khi đã ghép nối)",
		"시작 시 페어링 QR 코드 출력 (기본값: 미페어링 시 자동 출력, 페어링 완료 시 숨김)",
		"Exibir QR code de pareamento ao iniciar (padrão: automático se não pareado, oculto se pareado)",
		"Выводить QR-код сопряжения при запуске (по умолчанию: авто без устройств, скрыт при наличии сопряжённых)",
		"Mostrar código QR de vinculación al iniciar (por defecto: automático sin dispositivos, oculto si ya hay vinculados)",
		"Kopplungs-QR-Code beim Start anzeigen (Standard: automatisch wenn ungekoppelt, sonst ausgeblendet)",
		"Afficher le QR code d'appairage au démarrage (par défaut : auto si non appairé, masqué sinon)",
		"Tampilkan kode QR pemasangan saat mulai (bawaan: otomatis jika belum terpasang, tersembunyi jika sudah)",
		"แสดงคิวอาร์โค้ดจับคู่เมื่อเริ่มทำงาน (ค่าเริ่มต้น: แสดงอัตโนมัติเมื่อยังไม่จับคู่ ซ่อนเมื่อจับคู่แล้ว)",
	))
	pollSec := fs.Int("poll", 5, i18n.T14(
		"探测本地 Antigravity 实例与健康检查的轮询间隔秒数（默认 5 秒）",
		"偵測本機 Antigravity 實例與健康檢查的輪詢間隔秒數（預設 5 秒）",
		"Polling interval in seconds for Antigravity health checks (default 5s)",
		"ローカル Antigravity インスタンス検知とヘルスチェックのポーリング間隔（秒、既定 5 秒）",
		"Antigravity durum kontrolleri için yoklama aralığı (saniye, varsayılan 5 sn)",
		"Chu kỳ kiểm tra trạng thái Antigravity tính bằng giây (mặc định 5 giây)",
		"로컬 Antigravity 인스턴스 감지 및 상태 확인 폴링 간격(초, 기본값 5초)",
		"Intervalo em segundos de verificação de saúde do Antigravity (padrão 5s)",
		"Интервал опроса локального Antigravity и проверки состояния в секундах (по умолчанию 5 с)",
		"Intervalo de sondeo en segundos para comprobar el estado de Antigravity (por defecto 5 s)",
		"Abfrageintervall in Sekunden für Antigravity-Statusprüfungen (Standard 5 s)",
		"Intervalle de sondage en secondes pour les contrôles d'état d'Antigravity (par défaut : 5 s)",
		"Interval pemeriksaan kesehatan Antigravity dalam detik (bawaan 5 dtk)",
		"ช่วงเวลาตรวจเช็กสถานะ Antigravity เป็นวินาที (ค่าเริ่มต้น 5 วินาที)",
	))
	ddnsHost := fs.String("ddns", os.Getenv("DDNS_HOST"), i18n.T14(
		"公网 DDNS 域名，用于生成扫码配对链接及外部直连",
		"公網 DDNS 網域，用於產生掃碼配對連結及外部直連",
		"Public DDNS hostname for pairing link and direct external access",
		"ペアリングリンクと外部直接アクセス用の公開 DDNS ホスト名",
		"Eşleştirme bağlantısı ve doğrudan dış erişim için genel DDNS alan adı",
		"Tên miền DDNS công khai cho liên kết ghép nối và truy cập trực tiếp bên ngoài",
		"페어링 링크 및 외부 직접 접속용 공개 DDNS 호스트명",
		"Domínio DDNS público para link de pareamento e acesso externo direto",
		"Публичный DDNS-домен для ссылки сопряжения и прямого внешнего доступа",
		"Nombre de host DDNS público para el enlace de vinculación y acceso externo directo",
		"Öffentlicher DDNS-Hostname für den Kopplungslink und direkten externen Zugriff",
		"Nom d'hôte DDNS public pour le lien d'appairage et l'accès externe direct",
		"Nama host DDNS publik untuk tautan pemasangan dan akses eksternal langsung",
		"ชื่อโฮสต์ DDNS สาธารณะสำหรับลิงก์จับคู่และการเชื่อมต่อตรงจากภายนอก",
	))
	trustLAN := fs.Bool("trust-lan", config.GetTrustLAN(), i18n.T14(
		"是否信任局域网访问（允许免配对直接使用，默认: 需配对码）",
		"是否信任區域網路存取（允許免配對直接使用，預設: 需配對碼）",
		"Trust LAN access without pairing code (default: false, pairing code required)",
		"ペアリングコードなしで LAN アクセスを信頼（既定: false、ペアリングコード必須）",
		"Eşleştirme kodu olmadan yerel ağ erişimine güven (varsayılan: false, eşleştirme kodu gerekir)",
		"Tin cậy truy cập LAN không cần mã ghép nối (mặc định: false, yêu cầu mã ghép nối)",
		"페어링 코드 없이 LAN 접속 신뢰 (기본값: false, 페어링 코드 필요)",
		"Confiar no acesso LAN sem código de pareamento (padrão: false, exige código)",
		"Доверять подключениям из локальной сети без кода сопряжения (по умолчанию: false, требуется код)",
		"Confiar en el acceso LAN sin código de vinculación (por defecto: false, requiere código)",
		"LAN-Zugriff ohne Kopplungscode vertrauen (Standard: false, Kopplungscode erforderlich)",
		"Faire confiance à l'accès LAN sans code d'appairage (par défaut : false, code requis)",
		"Percayai akses LAN tanpa kode pemasangan (bawaan: false, kode pemasangan diperlukan)",
		"เชื่อถือการเข้าถึงผ่าน LAN โดยไม่ต้องใช้รหัสจับคู่ (ค่าเริ่มต้น: false ต้องใช้รหัสจับคู่)",
	))
	preventSleepDefault := !envDisabled("MGY_PREVENT_SLEEP") && !envDisabled("MULTIGRAVITY_PREVENT_SLEEP")
	preventSleep := fs.Bool("prevent-sleep", preventSleepDefault, i18n.T14(
		"仅在有活跃 Antigravity 任务时自动阻止宿主机空闲休眠（默认开启，MGY_PREVENT_SLEEP=0 可关闭）",
		"僅在有活躍 Antigravity 任務時自動阻止主機閒置休眠（預設開啟，MGY_PREVENT_SLEEP=0 可關閉）",
		"Prevent host idle sleep only while Antigravity sessions are running (default: true, env: MGY_PREVENT_SLEEP=0 to disable)",
		"アクティブな Antigravity セッション実行中のみホストのスリープを防止（既定: true、MGY_PREVENT_SLEEP=0 で無効化）",
		"Yalnızca aktif Antigravity oturumları çalışırken bilgisayarın uyku moduna geçmesini engelle (varsayılan: true, kapatmak için MGY_PREVENT_SLEEP=0)",
		"Chỉ ngăn máy chủ ngủ khi có tác vụ Antigravity đang chạy (mặc định: true, đặt MGY_PREVENT_SLEEP=0 để tắt)",
		"활성 Antigravity 세션 실행 중에만 호스트 절전 방지 (기본값: true, MGY_PREVENT_SLEEP=0으로 비활성화)",
		"Evitar suspensão do host apenas enquanto houver sessões Antigravity ativas (padrão: true, MGY_PREVENT_SLEEP=0 para desativar)",
		"Запрещать сон хоста только при активных задачах Antigravity (по умолчанию: true, MGY_PREVENT_SLEEP=0 — отключить)",
		"Evitar la suspensión del equipo solo mientras haya sesiones activas de Antigravity (por defecto: true, MGY_PREVENT_SLEEP=0 para desactivar)",
		"Ruhezustand des Hosts nur während aktiver Antigravity-Sitzungen verhindern (Standard: true, MGY_PREVENT_SLEEP=0 zum Deaktivieren)",
		"Empêcher la mise en veille de l'hôte uniquement pendant les sessions Antigravity actives (par défaut : true, MGY_PREVENT_SLEEP=0 pour désactiver)",
		"Cegah mode tidur host hanya saat sesi Antigravity aktif berjalan (bawaan: true, MGY_PREVENT_SLEEP=0 untuk menonaktifkan)",
		"ป้องกันเครื่องโฮสต์เข้าสู่โหมดพักเครื่องเฉพาะขณะมีเซสชัน Antigravity ทำงานอยู่ (ค่าเริ่มต้น: true ตั้ง MGY_PREVENT_SLEEP=0 เพื่อปิด)",
	))
	langFlag := fs.String("lang", "", i18n.T14(
		"界面与终端语言 (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th，默认自适应系统)",
		"介面與終端機語言 (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th，預設自動偵測系統)",
		"Interface and terminal language (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th, defaults to system locale)",
		"表示およびターミナル言語 (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th、既定はシステムロケール自動検出)",
		"Arayüz ve terminal dili (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th, varsayılan olarak sistem dilini kullanır)",
		"Ngôn ngữ giao diện và terminal (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th, mặc định theo hệ thống)",
		"인터페이스 및 터미널 언어 (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th, 기본값: 시스템 로케일)",
		"Idioma da interface e do terminal (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th, padrão: idioma do sistema)",
		"Язык интерфейса и терминала (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th, по умолчанию язык системы)",
		"Idioma de la interfaz y el terminal (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th, por defecto el del sistema)",
		"Sprache für Oberfläche und Terminal (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th, Standard: Systemsprache)",
		"Langue de l'interface et du terminal (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th, par défaut : langue du système)",
		"Bahasa antarmuka dan terminal (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th, bawaan: bahasa sistem)",
		"ภาษาอินเทอร์เฟซและเทอร์มินัล (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th ค่าเริ่มต้นตามภาษาของระบบ)",
	))
	logFileFlag := fs.String("log-file", firstNonEmptyEnv("MULTIGRAVITY_LOG_FILE", "MGY_LOG_FILE"), i18n.T14(
		"将运行日志追加写入指定文件（自动按 10MB 轮转，适合后台服务模式）",
		"將執行日誌附加寫入指定檔案（自動按 10MB 輪替，適合背景服務模式）",
		"Append runtime logs to the specified file with automatic 10MB rotation (ideal for background service mode)",
		"実行ログを指定ファイルに追記し 10MB ごとに自動ローテーション（バックグラウンドサービス向け）",
		"Çalışma günlüklerini otomatik 10MB döndürme ile belirtilen dosyaya ekle (arka plan servis modu için idealdir)",
		"Ghi thêm nhật ký chạy vào tệp chỉ định với tự động xoay vòng 10MB (phù hợp chế độ dịch vụ nền)",
		"실행 로그를 지정 파일에 추가 기록하고 10MB마다 자동 로테이션 (백그라운드 서비스 모드에 적합)",
		"Acrescenta logs de execução ao arquivo especificado com rotação automática de 10MB (ideal para serviço em segundo plano)",
		"Дописывать логи работы в указанный файл с авторотацией по 10 МБ (удобно для фонового сервиса)",
		"Agregar los registros de ejecución al archivo indicado con rotación automática cada 10 MB (ideal para modo servicio)",
		"Laufzeit-Logs mit automatischer 10-MB-Rotation an die angegebene Datei anhängen (ideal für Hintergrunddienste)",
		"Ajouter les journaux d'exécution au fichier indiqué avec rotation automatique à 10 Mo (idéal en mode service)",
		"Tambahkan log runtime ke file yang ditentukan dengan rotasi otomatis 10MB (cocok untuk mode layanan latar belakang)",
		"เขียนบันทึกการทำงานต่อท้ายไฟล์ที่ระบุพร้อมหมุนเวียนอัตโนมัติทุก 10MB (เหมาะสำหรับโหมดบริการพื้นหลัง)",
	))
	cliFlag := fs.Bool("cli", config.GetAutoStartCLI(), i18n.T14(
		"自动托管启动 Antigravity CLI (agy --csrf_token=<随机UUID> remote-control serve)，环境变量: MGY_AUTO_START_CLI=1",
		"自動託管啟動 Antigravity CLI (agy --csrf_token=<隨機UUID> remote-control serve)，環境變數: MGY_AUTO_START_CLI=1",
		"Automatically launch and supervise Antigravity CLI (agy --csrf_token=<random-uuid> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"Antigravity CLI (agy --csrf_token=<ランダムUUID> remote-control serve) を自動起動・管理、環境変数: MGY_AUTO_START_CLI=1",
		"Antigravity CLI'yi otomatik başlat ve yönet (agy --csrf_token=<rastgele-uuid> remote-control serve, ortam değişkeni: MGY_AUTO_START_CLI=1)",
		"Tự động khởi chạy và giám sát Antigravity CLI (agy --csrf_token=<random-uuid> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"Antigravity CLI 자동 실행 및 관리 (agy --csrf_token=<랜덤UUID> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"Iniciar e supervisionar automaticamente o Antigravity CLI (agy --csrf_token=<uuid-aleatorio> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"Автоматически запускать и контролировать Antigravity CLI (agy --csrf_token=<случайный-UUID> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"Iniciar y supervisar automáticamente Antigravity CLI (agy --csrf_token=<UUID-aleatorio> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"Antigravity CLI automatisch starten und überwachen (agy --csrf_token=<zufällige-UUID> remote-control serve), Env: MGY_AUTO_START_CLI=1",
		"Lancer et superviser automatiquement Antigravity CLI (agy --csrf_token=<uuid-aléatoire> remote-control serve), env : MGY_AUTO_START_CLI=1",
		"Luncurkan dan awasi Antigravity CLI secara otomatis (agy --csrf_token=<uuid-acak> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"เปิดและดูแล Antigravity CLI อัตโนมัติ (agy --csrf_token=<random-uuid> remote-control serve), env: MGY_AUTO_START_CLI=1",
	))

	// Hub / Node cluster flags
	defaultHeadless := os.Getenv("MGY_HUB_HEADLESS") == "1" || strings.EqualFold(os.Getenv("MGY_HUB_HEADLESS"), "true")
	defaultDiscPort := hub.DefaultDiscoveryPort
	if v := strings.TrimSpace(os.Getenv("MGY_HUB_DISCOVERY_PORT")); v != "" {
		if dp, err := strconv.Atoi(v); err == nil && dp > 0 {
			defaultDiscPort = dp
		}
	}
	hubHeadless := fs.Bool("headless", defaultHeadless, i18n.T14(
		"无头 Hub 模式（不依赖本机 Antigravity 实例，适合 NAS/服务器）",
		"無頭 Hub 模式（不依賴本機 Antigravity 實例，適合 NAS/伺服器）",
		"Headless Hub mode (no local Antigravity LS required, ideal for NAS/server)",
		"ヘッドレス Hub モード（ローカル Antigravity 不要、NAS/サーバー向け）",
		"Headless Hub modu (yerel Antigravity örneği gerektirmez, NAS/sunucu için idealdir)",
		"Chế độ Hub không giao diện (không cần Antigravity cục bộ, phù hợp NAS/máy chủ)",
		"헤드리스 Hub 모드 (로컬 Antigravity 불필요, NAS/서버에 적합)",
		"Modo Hub headless (não requer Antigravity local, ideal para NAS/servidor)",
		"Режим Headless Hub (не требует локального Antigravity, подходит для NAS и серверов)",
		"Modo Hub headless (no requiere Antigravity local, ideal para NAS/servidor)",
		"Headless-Hub-Modus (kein lokales Antigravity erforderlich, ideal für NAS/Server)",
		"Mode Hub sans interface (sans Antigravity local requis, idéal pour NAS/serveur)",
		"Mode Hub headless (tanpa Antigravity lokal, cocok untuk NAS/server)",
		"โหมด Hub ไร้หน้าจอ (ไม่ต้องมี Antigravity บนเครื่อง เหมาะสำหรับ NAS/เซิร์ฟเวอร์)",
	))
	hubNameFlag := fs.String("name", firstNonEmptyEnv("MGY_NODE_NAME", "MGY_HUB_NAME"), i18n.T14(
		"Hub 或节点显示名称（用于会话/项目 [名称] 前缀）",
		"Hub 或節點顯示名稱（用於對話/專案 [名稱] 前綴）",
		"Hub or Node display name (used as [name] prefix in sessions/projects)",
		"Hub またはノードの表示名（セッション/プロジェクトの [名前] プレフィックスに使用）",
		"Hub veya düğüm görünen adı (oturum/proje [ad] öneki olarak kullanılır)",
		"Tên hiển thị của Hub hoặc node (dùng làm tiền tố [tên] cho phiên/dự án)",
		"Hub 또는 노드 표시 이름 (세션/프로젝트의 [이름] 접두사로 사용)",
		"Nome de exibição do Hub ou nó (usado como prefixo [nome] em sessões/projetos)",
		"Отображаемое имя Hub или узла (префикс [имя] для чатов и проектов)",
		"Nombre visible del Hub o nodo (usado como prefijo [nombre] en chats/proyectos)",
		"Anzeigename für Hub oder Node (wird als [Name]-Präfix in Chats/Projekten genutzt)",
		"Nom d'affichage du Hub ou du nœud (utilisé comme préfixe [nom] dans les sessions/projets)",
		"Nama tampilan Hub atau Node (digunakan sebagai awalan [nama] pada sesi/proyek)",
		"ชื่อที่แสดงของ Hub หรือโหนด (ใช้เป็นคำนำหน้า [ชื่อ] ในเซสชันและโปรเจกต์)",
	))
	hubSecretFlag := fs.String("secret", os.Getenv("MGY_HUB_SECRET"), i18n.T14(
		"Hub 集群共享密钥（局域网同密钥节点自动免密加入）",
		"Hub 叢集共享金鑰（區域網路同金鑰節點自動免密加入）",
		"Shared Hub cluster secret for zero-touch LAN auto-join",
		"LAN 自動参加用の Hub クラスター共有シークレット",
		"Yerel ağda otomatik katılım için paylaşılan Hub küme gizli anahtarı",
		"Khóa bí mật chung cụm Hub để các node LAN tự động tham gia",
		"LAN 자동 참여용 Hub 클러스터 공유 시크릿",
		"Segredo compartilhado do cluster Hub para entrada automática na LAN",
		"Общий секрет кластера Hub для автоподключения узлов в локальной сети",
		"Clave compartida del clúster Hub para unión automática en la LAN",
		"Gemeinsames Hub-Cluster-Secret für automatisches LAN-Beitreten",
		"Secret partagé du cluster Hub pour l'adhésion automatique sur le LAN",
		"Kunci rahasia klaster Hub bersama untuk bergabung otomatis di LAN",
		"รหัสลับคลัสเตอร์ Hub ร่วมกันเพื่อให้โหนดใน LAN เข้าร่วมอัตโนมัติ",
	))
	hubNodesFlag := fs.String("nodes", os.Getenv("MGY_HUB_NODES"), i18n.T14(
		"逗号分隔静态节点列表，如 M1=http://192.168.50.12:58900",
		"逗號分隔靜態節點清單，如 M1=http://192.168.50.12:58900",
		"Comma-separated static LAN nodes, e.g. M1=http://192.168.50.12:58900",
		"カンマ区切りの静的 LAN ノード一覧（例: M1=http://192.168.50.12:58900）",
		"Virgülle ayrılmış statik yerel ağ düğümleri, örn. M1=http://192.168.50.12:58900",
		"Danh sách node LAN tĩnh cách nhau bằng dấu phẩy, vd. M1=http://192.168.50.12:58900",
		"쉼표로 구분된 정적 LAN 노드 목록 (예: M1=http://192.168.50.12:58900)",
		"Lista de nós LAN estáticos separados por vírgula, ex.: M1=http://192.168.50.12:58900",
		"Список статических LAN-узлов через запятую, например M1=http://192.168.50.12:58900",
		"Lista de nodos LAN estáticos separados por comas, ej. M1=http://192.168.50.12:58900",
		"Kommagetrennte statische LAN-Nodes, z. B. M1=http://192.168.50.12:58900",
		"Liste de nœuds LAN statiques séparés par des virgules, ex. M1=http://192.168.50.12:58900",
		"Daftar node LAN statis dipisahkan koma, mis. M1=http://192.168.50.12:58900",
		"รายการโหนด LAN แบบคงที่คั่นด้วยจุลภาค เช่น M1=http://192.168.50.12:58900",
	))
	hubURLFlag := fs.String("hub", os.Getenv("MGY_HUB_URL"), i18n.T14(
		"目标 Hub 局域网地址，如 http://192.168.50.10:58900",
		"目標 Hub 區域網路位址，如 http://192.168.50.10:58900",
		"Target Hub LAN URL, e.g. http://192.168.50.10:58900",
		"接続先 Hub の LAN URL（例: http://192.168.50.10:58900）",
		"Hedef Hub yerel ağ adresi, örn. http://192.168.50.10:58900",
		"URL LAN của Hub đích, vd. http://192.168.50.10:58900",
		"대상 Hub LAN URL (예: http://192.168.50.10:58900)",
		"URL LAN do Hub de destino, ex.: http://192.168.50.10:58900",
		"Локальный URL целевого Hub, например http://192.168.50.10:58900",
		"URL LAN del Hub de destino, ej. http://192.168.50.10:58900",
		"LAN-URL des Ziel-Hubs, z. B. http://192.168.50.10:58900",
		"URL LAN du Hub cible, ex. http://192.168.50.10:58900",
		"URL LAN Hub tujuan, mis. http://192.168.50.10:58900",
		"URL LAN ของ Hub ปลายทาง เช่น http://192.168.50.10:58900",
	))
	hubCodeFlag := fs.String("code", os.Getenv("MGY_HUB_CODE"), i18n.T14(
		"加入 Hub 的 6 位加入码",
		"加入 Hub 的 6 位加入碼",
		"6-char Hub join code",
		"Hub 参加用の 6 文字参加コード",
		"Hub'a katılmak için 6 karakterli katılım kodu",
		"Mã tham gia Hub gồm 6 ký tự",
		"Hub 참여용 6자리 참여 코드",
		"Código de 6 caracteres para entrar no Hub",
		"6-значный код подключения к Hub",
		"Código de 6 caracteres para unirse al Hub",
		"6-stelliger Hub-Beitrittscode",
		"Code d'adhésion Hub à 6 caractères",
		"Kode gabung Hub 6 karakter",
		"รหัสเข้าร่วม Hub 6 หลัก",
	))
	discPortFlag := fs.Int("discovery-port", defaultDiscPort, i18n.T14(
		"局域网 UDP 发现端口（默认 58901）",
		"區域網路 UDP 探索連接埠（預設 58901）",
		"LAN UDP discovery port (default 58901)",
		"LAN UDP 自動検出ポート（既定 58901）",
		"Yerel ağ UDP keşif portu (varsayılan 58901)",
		"Cổng phát hiện UDP LAN (mặc định 58901)",
		"LAN UDP 검색 포트 (기본값 58901)",
		"Porta UDP de descoberta na LAN (padrão 58901)",
		"UDP-порт обнаружения в локальной сети (по умолчанию 58901)",
		"Puerto UDP de descubrimiento en LAN (por defecto 58901)",
		"LAN-UDP-Erkennungsport (Standard 58901)",
		"Port de découverte UDP sur le LAN (par défaut : 58901)",
		"Port penemuan UDP LAN (bawaan 58901)",
		"พอร์ตค้นหาผ่าน UDP ใน LAN (ค่าเริ่มต้น 58901)",
	))
	noDiscFlag := fs.Bool("no-discovery", false, i18n.T14(
		"关闭局域网 UDP 自动发现",
		"關閉區域網路 UDP 自動探索",
		"Disable LAN UDP auto-discovery",
		"LAN UDP 自動検出を無効化",
		"Yerel ağ UDP otomatik keşfini kapat",
		"Tắt tự động phát hiện UDP trên LAN",
		"LAN UDP 자동 검색 비활성화",
		"Desativar descoberta automática UDP na LAN",
		"Отключить автообнаружение по UDP в локальной сети",
		"Desactivar el autodescubrimiento UDP en LAN",
		"Automatische LAN-UDP-Erkennung deaktivieren",
		"Désactiver la découverte automatique UDP sur le LAN",
		"Nonaktifkan penemuan otomatis UDP LAN",
		"ปิดการค้นหาอัตโนมัติผ่าน UDP ใน LAN",
	))
	_ = fs.Parse(args)

	hubCfg := hubLaunchConfig{
		Mode:             mode,
		Headless:         mode == modeHub && *hubHeadless,
		HubName:          strings.TrimSpace(*hubNameFlag),
		NodeName:         strings.TrimSpace(*hubNameFlag),
		Secret:           strings.TrimSpace(*hubSecretFlag),
		JoinCode:         strings.TrimSpace(*hubCodeFlag),
		HubURL:           strings.TrimSpace(*hubURLFlag),
		DiscoveryPort:    *discPortFlag,
		DisableDiscovery: *noDiscFlag,
	}
	if strings.TrimSpace(*hubNodesFlag) != "" {
		hubCfg.StaticNodes = append(hubCfg.StaticNodes, strings.TrimSpace(*hubNodesFlag))
	}
	// If standalone mgy is explicitly launched with -hub / -code, enable node agent cleanly.
	if hubCfg.Mode == modeStandalone && (hubCfg.HubURL != "" || hubCfg.JoinCode != "") {
		hubCfg.Mode = modeNode
	}

	if *langFlag != "" {
		i18n.SetLang(*langFlag)
	}

	if logFilePath := strings.TrimSpace(*logFileFlag); logFilePath != "" {
		rotLog, logErr := logx.NewRotatingFileWriter(logFilePath, logx.DefaultLogMaxBytes)
		if logErr != nil {
			fmt.Fprintf(os.Stderr, "⚠️  Failed to open log file %s: %v\n", logFilePath, logErr)
		} else {
			defer rotLog.Close()
			logx.Init(io.MultiWriter(os.Stderr, rotLog))
		}
	}

	qrExplicitlySet := false
	cliExplicitlySet := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "qr":
			qrExplicitlySet = true
		case "cli":
			cliExplicitlySet = true
		}
	})
	if cliExplicitlySet && *cliFlag && firstNonEmptyEnv("MGY_PREFER_TARGET", "MULTIGRAVITY_PREFER_TARGET") == "" {
		_ = os.Setenv("MGY_PREFER_TARGET", "cli")
	}
	if envQR := os.Getenv("MULTIGRAVITY_QR"); envQR != "" && !qrExplicitlySet {
		if envQR == "1" || strings.ToLower(envQR) == "true" || strings.ToLower(envQR) == "yes" {
			*printQR = true
			qrExplicitlySet = true
		} else if envQR == "0" || strings.ToLower(envQR) == "false" || strings.ToLower(envQR) == "no" {
			*printQR = false
			qrExplicitlySet = true
		}
	}

	// Acquire a non-inheritable single-instance OS file lock for this data directory BEFORE
	// binding TCP listeners or touching admin_token, preventing duplicate gateways from competing
	// on credentials, SQLite stores, or tunnels. Released explicitly before performSelfRestart.
	activeDataDir := config.GetDataDir()
	instLock, lockErr := acquireInstanceLock(activeDataDir)
	if lockErr != nil {
		if errors.Is(lockErr, ErrInstanceAlreadyRunning) {
			detail := formatRunningInstanceDetail(activeDataDir)
			if detail != "" {
				log.Fatalf("❌ Another Multigravity gateway instance is already running for %s (%s). Use `mgy stop` or a separate `--data-dir`.", absCleanPath(activeDataDir), detail)
			}
			log.Fatalf("❌ Another Multigravity gateway instance is already running for %s. Use `mgy stop` or a separate `--data-dir`.", absCleanPath(activeDataDir))
		}
		log.Fatalf("❌ Failed to acquire gateway instance lock in %s: %v", absCleanPath(activeDataDir), lockErr)
	}
	defer func() {
		removeRuntimeMetadataIfOwned(activeDataDir, os.Getpid())
		_ = instLock.Release()
	}()

	// Bind the TCP listener BEFORE touching ~/.multigravity/admin_token or starting background workers,
	// so a duplicate `mgy` launch fails fast without mutating or rotating credentials owned by the running instance.
	// Defaults to IPv4-only ("tcp4"); opt-in `-ipv6` / MULTIGRAVITY_ENABLE_IPV6=1 (or explicit IPv6 -host) binds dual-stack ("tcp").
	listenNet, listenAddr, ipv6Active := resolveListenSpec(*host, *port, *enableIPv6)
	rawListener, err := net.Listen(listenNet, listenAddr)
	if err != nil {
		log.Fatalf("❌ Failed to bind server address %s (%s): %v", listenAddr, listenNet, err)
	}
	defer rawListener.Close()

	// Optional dedicated native HTTPS listener (when both -tls-cert and -tls-key are configured).
	// Kept on its own port (default 58943) so local CLI (`mgy pair/list/clear`), LAN HTTP, and tunnels remain untouched.
	tlsCertPath := strings.TrimSpace(*tlsCertFlag)
	tlsKeyPath := strings.TrimSpace(*tlsKeyFlag)
	var (
		rawTLSListener net.Listener
		nativeTLSConf  *tls.Config
		tlsListenAddr  string
	)
	if (tlsCertPath != "") != (tlsKeyPath != "") {
		log.Fatalf("❌ Both -tls-cert (MGY_TLS_CERT) and -tls-key (MGY_TLS_KEY) must be configured together")
	}
	if tlsCertPath != "" && tlsKeyPath != "" {
		if *tlsPortFlag <= 0 || *tlsPortFlag > 65535 {
			log.Fatalf("❌ Invalid -tls-port %d (must be 1..65535)", *tlsPortFlag)
		}
		if *tlsPortFlag == *port {
			log.Fatalf("❌ -tls-port (%d) must differ from HTTP -port (%d) so local CLI and LAN HTTP remain reachable", *tlsPortFlag, *port)
		}
		var tlsErr error
		nativeTLSConf, tlsErr = newReloadingTLSConfig(tlsCertPath, tlsKeyPath, tlsCertStatInterval)
		if tlsErr != nil {
			log.Fatalf("❌ Failed to initialize native TLS: %v", tlsErr)
		}
		var tlsNet string
		tlsNet, tlsListenAddr, _ = resolveListenSpec(*host, *tlsPortFlag, *enableIPv6)
		rawTLSListener, tlsErr = net.Listen(tlsNet, tlsListenAddr)
		if tlsErr != nil {
			log.Fatalf("❌ Failed to bind native TLS address %s (%s): %v", tlsListenAddr, tlsNet, tlsErr)
		}
		defer rawTLSListener.Close()
	}

	if _, _, err := auth.EnsureAdminToken(true); err != nil {
		log.Fatalf("❌ Failed to initialize MULTIGRAVITY_ADMIN_TOKEN: %v", err)
	}

	// 1. Initialize Inspector (skipped polling in headless Hub mode where no local LS runs)
	insp := inspector.NewInspector(time.Duration(*pollSec) * time.Second)
	var cliSup *inspector.CLISupervisor
	if !hubCfg.Headless {
		insp.Start()
		defer insp.Stop()
		if *cliFlag {
			preferCLI := strings.EqualFold(firstNonEmptyEnv("MGY_PREFER_TARGET", "MULTIGRAVITY_PREFER_TARGET"), "cli")
			cliSup = inspector.NewCLISupervisor(inspector.CLISupervisorConfig{
				BinaryPath: config.GetCLIBinaryPath(),
				PreferCLI:  preferCLI,
				Inspector:  insp,
			})
			insp.SetManagedCandidateProvider(cliSup.ManagedCandidate)
			cliSup.Start(context.Background())
			defer cliSup.Stop()
		}
	}

	// 2. Initialize Reverse Proxy & WebSocket handler
	p := proxy.NewProxy(insp)
	p.SetGatewayVersion(Version)
	actualListenPort := *port
	if tcpAddr, ok := rawListener.Addr().(*net.TCPAddr); ok && tcpAddr.Port > 0 {
		actualListenPort = tcpAddr.Port
	}
	p.SetGatewayListenPort(actualListenPort)
	actualTLSPort := 0
	if rawTLSListener != nil {
		tlsPort := *tlsPortFlag
		if tcpAddr, ok := rawTLSListener.Addr().(*net.TCPAddr); ok && tcpAddr.Port > 0 {
			tlsPort = tcpAddr.Port
		}
		actualTLSPort = tlsPort
		p.AddGatewayListenPort(tlsPort)
	}
	p.SetUpstreamLaunchConfig(proxy.UpstreamLaunchConfig{
		Headless:           hubCfg.Headless,
		CLISupervisor:      cliSup,
		DesktopProxyLoader: cockpit.LoadDesktopLaunchOptions,
	})
	restartCh := make(chan string, 1)
	p.SetSelfRestartFunc(func(binaryPath string) {
		select {
		case restartCh <- binaryPath:
		default:
		}
	}, detectSelfRestartMode(context.Background()))

	// 3. Initialize Auth Store & Pairing Manager
	authStorePath := os.Getenv("AUTH_STORE_PATH")
	authStore, err := auth.NewAuthStore(authStorePath)
	if err != nil {
		log.Fatalf("❌ Failed to initialize auth store: %v", err)
	}
	defer authStore.Close()

	netAddrs := auth.DetectNetworkAddresses()
	qrHost := netAddrs.LANIPv4
	if qrHost == "" {
		qrHost = "127.0.0.1"
	}
	if *host != "" && *host != "0.0.0.0" && *host != "::" && *host != "[::]" {
		qrHost = *host
	}
	var extraHosts []string
	if netAddrs.LANIPv4 != "" && netAddrs.LANIPv4 != qrHost {
		extraHosts = append(extraHosts, netAddrs.LANIPv4)
	}

	pairingMgr := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pairingMgr, qrHost, *port, false)
	defer authHandler.Close()
	authHandler.SetEndpoints(netAddrs.LANIPv4, *ddnsHost)
	if *host == "" || *host == "0.0.0.0" || *host == "::" || *host == "[::]" {
		authHandler.SetLANIPResolver(func() string {
			return auth.DetectNetworkAddresses().LANIPv4
		})
	}
	nativeTLSPort := 0
	if rawTLSListener != nil && *tlsPortFlag > 0 {
		nativeTLSPort = *tlsPortFlag
		authHandler.SetNativeTLSPort(nativeTLSPort)
	}
	authHandler.SetOnDevicePaired(func(_ auth.PairedDevice, _ int) {
		maybePrintFirstPairCommunityHint(
			os.Stdout,
			updater.RepoFromEnv(),
			isStdoutInteractiveTTY(),
			time.Now(),
			filepath.Join(config.GetDataDir(), cliHintsStateFilename),
			os.Getenv,
		)
	})

	gatewayName := config.DefaultGatewayName()
	if hubCfg.Mode == modeHub && hubCfg.HubName != "" {
		gatewayName = hubCfg.HubName
	} else if hubCfg.Mode == modeNode && hubCfg.NodeName != "" {
		gatewayName = hubCfg.NodeName
	}
	var gatewayID string
	if e2eeID, eErr := e2ee.LoadOrCreateIdentity(config.GetDataDir()); eErr != nil {
		slog.Warn(i18n.T14(
			"⚠️  初始化 E2EE 密钥失败，中继加密将不可用",
			"⚠️  初始化 E2EE 金鑰失敗，中繼加密將無法使用",
			"⚠️  Failed to initialize E2EE identity",
			"⚠️  E2EE 鍵の初期化に失敗しました（リレー暗号化は利用不可）",
			"⚠️  E2EE kimliği başlatılamadı, Relay şifrelemesi kullanılamayacak",
			"⚠️  Khởi tạo danh tính E2EE thất bại, mã hóa Relay sẽ không khả dụng",
			"⚠️  E2EE 키 초기화 실패, Relay 암호화를 사용할 수 없습니다",
			"⚠️  Falha ao inicializar identidade E2EE; criptografia Relay indisponível",
			"⚠️  Не удалось инициализировать ключи E2EE, шифрование Relay недоступно",
			"⚠️  No se pudo inicializar la identidad E2EE; el cifrado de Relay no estará disponible",
			"⚠️  E2EE-Identität konnte nicht initialisiert werden, Relay-Verschlüsselung nicht verfügbar",
			"⚠️  Échec de l'initialisation de l'identité E2EE ; le chiffrement Relay sera indisponible",
			"⚠️  Gagal menginisialisasi identitas E2EE; enkripsi Relay tidak tersedia",
			"⚠️  เริ่มต้นข้อมูลประจำตัว E2EE ไม่สำเร็จ การเข้ารหัส Relay จะไม่สามารถใช้งานได้",
		), "err", eErr)
		gatewayID = e2ee.LoadOrCreateFallbackGatewayID(config.GetDataDir())
	} else {
		auth.SetDefaultE2EEPubKey(e2eeID.PublicKeyB64())
		authHandler.SetE2EEIdentity(e2eeID)
		gatewayID = e2eeID.GatewayID()
	}
	authHandler.SetGatewayIdentity(gatewayID, gatewayName)
	p.SetGatewayIdentity(gatewayID, gatewayName)

	qrPort := *port
	qrSSL := false
	qrLANHost := netAddrs.LANIPv4
	qrDDNSParam := ""

	// 3.5. Prepare public tunnel configuration (fast disk cache read now; dispatch & transport init run async after port bind)
	tunnel.SetClientVersion(Version)
	cfCfg := config.GetCloudflareConfig()
	customRelayCfg := config.GetCustomRelayConfig()
	relayDisableWeb := config.GetRelayDisableWeb()
	forceE2EE := config.GetForceE2EE()
	strictReplay := config.GetStrictE2EEReplay()
	authHandler.SetForceE2EE(forceE2EE)

	if hubCfg.Mode == modeNode && os.Getenv("MGY_NODE_ENABLE_TUNNEL") != "1" {
		// In LAN node mode, the unified Hub owns public E2EE tunneling and mobile pairing.
		cfCfg.Enabled = false
		customRelayCfg = config.CustomRelayConfig{}
	}
	relayListener := relay.NewStreamListener()
	var (
		cfMu            sync.Mutex
		activeTunnel    tunnel.Provider
		secondaryTunnel tunnel.Provider
		cfDomain        string
		cfDomainMode    string
	)
	stopCFTunnel := func() {
		cfMu.Lock()
		tun1 := activeTunnel
		tun2 := secondaryTunnel
		activeTunnel = nil
		secondaryTunnel = nil
		cfMu.Unlock()
		if tun1 != nil {
			tun1.Stop()
		}
		if tun2 != nil {
			tun2.Stop()
		}
		_ = relayListener.Close()
	}
	defer stopCFTunnel()

	var (
		cachedCFRes    *tunnel.CFTunnelResult
		customRelayRes *tunnel.CFTunnelResult
	)
	if customRelayCfg.Enabled() {
		var cErr error
		customRelayRes, cErr = resolveCustomRelayResult(customRelayCfg)
		if cErr != nil {
			log.Fatalf("❌ Invalid MGY_CUSTOM_RELAY_* configuration: %v", cErr)
		}
		auth.RegisterRelayHost(customRelayRes.Subdomain)
		authHandler.SetCloudEndpoint(customRelayRes.URL, tunnel.ModeRelayV1)
		authHandler.SetPrimary(customRelayRes.Subdomain, 443, true)
		cfDomain = customRelayRes.URL
		cfDomainMode = tunnel.ModeRelayV1
		qrHost = customRelayRes.Subdomain
		qrPort = 443
		qrSSL = true
		extraHosts = nil
		if netAddrs.LANIPv4 != "" {
			extraHosts = append(extraHosts, netAddrs.LANIPv4)
		}
	} else if cfCfg.Enabled {
		if cfCfg.Token != "" {
			customCFInput := strings.TrimSpace(cfCfg.Domain)
			if customCFInput == "" {
				customCFInput = strings.TrimSpace(*ddnsHost)
			}
			customCFSub := ""
			customCFURL := ""
			customCFPort := 443
			if dHost, dPort, dSSL, dURL, ok := auth.ResolveCustomDomainEndpoint(customCFInput, 443, true, 0); ok && dSSL {
				customCFSub = dHost
				customCFURL = dURL
				customCFPort = dPort
			}
			cachedCFRes = &tunnel.CFTunnelResult{
				Success:   true,
				Mode:      tunnel.ModeCloudflare,
				Token:     cfCfg.Token,
				Subdomain: customCFSub,
				URL:       customCFURL,
			}
			if customCFSub != "" && customCFURL != "" {
				authHandler.SetCloudEndpoint(customCFURL, tunnel.ModeCloudflare)
				authHandler.SetPrimary(customCFSub, customCFPort, true)
				cfDomain = customCFURL
				cfDomainMode = tunnel.ModeCloudflare
				qrHost = customCFSub
				qrPort = customCFPort
				qrSSL = true
				extraHosts = nil
				if netAddrs.LANIPv4 != "" {
					extraHosts = append(extraHosts, netAddrs.LANIPv4)
				}
			}
		} else {
			cachedCFRes = tunnel.LoadCachedTunnelResult()
			if cachedCFRes != nil {
				// If legacy non-E2EE devices exist, ignore a relay_v1 cache entry for the primary slot
				// so legacy clients keep their Cloudflare URL during dual-track migration.
				if cachedCFRes.EffectiveMode() == tunnel.ModeRelayV1 && authStore.HasLegacyNonE2EEDevices() {
					cachedCFRes = nil
				}
			}
			if cachedCFRes != nil && strings.TrimSpace(cachedCFRes.Subdomain) != "" && strings.TrimSpace(cachedCFRes.URL) != "" {
				authHandler.SetCloudEndpoint(cachedCFRes.URL, cachedCFRes.EffectiveMode())
				authHandler.SetPrimary(cachedCFRes.Subdomain, 443, true)
				cfDomain = cachedCFRes.URL
				cfDomainMode = cachedCFRes.EffectiveMode()
				qrHost = cachedCFRes.Subdomain
				qrPort = 443
				qrSSL = true
				extraHosts = nil
				if netAddrs.LANIPv4 != "" {
					extraHosts = append(extraHosts, netAddrs.LANIPv4)
				}
			}
		}
	}
	if strings.TrimSpace(*ddnsHost) != "" {
		if dHost, dPort, dSSL, _, ok := auth.ResolveCustomDomainEndpoint(*ddnsHost, *port, false, nativeTLSPort); ok && dSSL {
			if cfDomain == "" && customRelayRes == nil {
				// Promote configured custom HTTPS domain (reverse proxy 443 or native TLS) to startup QR primary
				// while retaining LAN IPv4 so both same-Wi-Fi and cellular pairing succeed out of the box.
				qrHost = dHost
				qrPort = dPort
				qrSSL = true
				extraHosts = nil
				if netAddrs.LANIPv4 != "" && netAddrs.LANIPv4 != qrHost {
					extraHosts = append(extraHosts, netAddrs.LANIPv4)
				}
			} else if !strings.EqualFold(dHost, qrHost) {
				if dPort != 443 {
					qrDDNSParam = fmt.Sprintf("%s:%d", dHost, dPort)
				} else {
					qrDDNSParam = dHost
				}
			}
		}
	}

	// 4. Initialize Push Notification & Background Watcher
	notifCfg := config.GetNotificationConfig()
	watcherCtx, cancelWatcher := context.WithCancel(context.Background())
	proxy.StartInboxJanitor(watcherCtx.Done())
	defer cancelWatcher()

	// Start desktop focus watcher (annotations filesystem poller)
	if !hubCfg.Headless {
		go p.StartDesktopFocusWatcher(watcherCtx)
	}

	// Periodically cleanup expired pairing sessions
	go func() {
		ticker := time.NewTicker(2 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				pairingMgr.CleanupExpired()
			case <-watcherCtx.Done():
				return
			}
		}
	}()

	notif := notifier.NewNotifier(notifCfg)
	notif.SetGatewayIdentity(gatewayID, gatewayName)
	notif.SetUpstreamCLIChecker(p.IsCLIUpstream)
	alertPrefsStore := notifier.NewAlertPreferencesStore(filepath.Join(config.GetDataDir(), "notification_prefs.json"))
	notif.SetAlertPreferencesStore(alertPrefsStore)
	if cacheMode := notifier.CacheMissAlertMode(); cacheMode != notifier.CacheMissModeOff {
		cacheAuditStatePath := notifier.ResolveCacheMissAuditStatePath(config.GetDataDir())
		cacheAuditReportPath := notifier.ResolveCacheMissAuditReportPath(config.GetDataDir())
		cacheAuditor := notifier.NewCacheMissShadowAuditor(cacheAuditStatePath, cacheAuditReportPath)
		defer func() { _ = cacheAuditor.Close() }()
		notif.SetCacheMissAuditor(cacheAuditor)
		if err := cacheAuditor.EnsureReport(); err != nil {
			slog.Warn("[CacheMissShadow] Failed to initialize observation report", "path", cacheAuditReportPath, "err", err)
		} else if cacheMode == notifier.CacheMissModeShadow {
			slog.Info("[CacheMissShadow] 🕵️ 缓存连续未命中提醒已切入影子审计模式（仅后台审计并输出报告，不向用户推送）",
				"mode", cacheMode,
				"report", cacheAuditReportPath,
			)
		} else {
			slog.Info("[CacheMissShadow] 缓存连续未命中提醒已启用实推模式并同步审计",
				"mode", cacheMode,
				"report", cacheAuditReportPath,
			)
		}
	}
	p.SetDeviceIDResolver(func(r *http.Request) string {
		return resolvePairedStreamDeviceID(r, authStore)
	})
	p.SetDeviceValidator(func(deviceID string) bool {
		deviceID = strings.TrimSpace(deviceID)
		if deviceID == "" || deviceID == "admin-local" || strings.HasPrefix(deviceID, "lan-") {
			return true
		}
		return authStore.HasDevice(deviceID)
	})
	var pushStore *notifier.PushDeviceStore
	if ps, storeErr := notifier.NewPushDeviceStore(notifCfg.PushStorePath); storeErr != nil {
		slog.Warn(i18n.T14(
			"⚠️  初始化设备推送存储失败",
			"⚠️  初始化裝置推播儲存失敗",
			"⚠️  Failed to initialize device push storage",
			"⚠️  デバイスプッシュストレージの初期化に失敗しました",
			"⚠️  Cihaz bildirim deposu başlatılamadı",
			"⚠️  Khởi tạo bộ lưu trữ thông báo đẩy thiết bị thất bại",
			"⚠️  기기 푸시 저장소 초기화 실패",
			"⚠️  Falha ao inicializar armazenamento de push dos dispositivos",
			"⚠️  Не удалось инициализировать хранилище push-устройств",
			"⚠️  No se pudo inicializar el almacenamiento de notificaciones push",
			"⚠️  Push-Gerätespeicher konnte nicht initialisiert werden",
			"⚠️  Échec de l'initialisation du stockage de notifications push",
			"⚠️  Gagal menginisialisasi penyimpanan push perangkat",
			"⚠️  เริ่มต้นพื้นที่จัดเก็บการแจ้งเตือนแบบพุชของอุปกรณ์ไม่สำเร็จ",
		), "err", storeErr)
	} else {
		pushStore = ps
		notif.AttachPushStore(pushStore)
		if notifCfg.APNSEnabled {
			apnsClient := notifier.NewAPNsRelayClient(notifCfg.APNSRelayURL, pushStore)
			if notifCfg.APNSRelayAuthToken != "" {
				apnsClient.SetAuthToken(notifCfg.APNSRelayAuthToken)
			}
			notif.AttachAPNsClient(apnsClient, notifCfg.LiveActivityPushEnabled)
			if la := notif.LiveActivity(); la != nil {
				la.SetDetailsPreprocessor(func(ctx context.Context, details *proxy.TrajectoryDetails, fallbackLang string) {
					p.EnsureLiveTextTranslatedForLiveActivity(ctx, details, fallbackLang)
				})
				la.SetActiveStreamChecker(p.HasActiveDeviceStream)
			}
		}
	}
	webhookStore, wsErr := notifier.NewWebhookChannelStore(notifCfg.PushChannelsPath)
	if wsErr != nil {
		slog.Warn("[WebhookStore] Failed to initialize external push channels store", "path", notifCfg.PushChannelsPath, "err", wsErr)
		webhookStore, _ = notifier.NewWebhookChannelStore("")
	}
	webhookDispatcher := notifier.NewWebhookDispatcher(webhookStore, notifier.WebhookDispatcherOptions{
		GatewayPort: func() int { return actualListenPort },
		UpstreamLSPort: func() int {
			lsPort, _ := p.ActiveUpstream()
			return lsPort
		},
		ForbiddenLocalPorts: func() []int {
			ports := []int{actualListenPort, 18081}
			if actualTLSPort > 0 {
				ports = append(ports, actualTLSPort)
			}
			return ports
		},
	})
	notif.AttachWebhookDispatcher(webhookDispatcher)
	var e2eeHandlerRef atomic.Pointer[e2ee.Handler]
	var hubMgrRef atomic.Pointer[hub.Hub]
	disconnectDevice := func(deviceID string) {
		p.DisconnectDevice(deviceID)
		if eh := e2eeHandlerRef.Load(); eh != nil {
			eh.DisconnectDevice(deviceID)
		}
		if hm := hubMgrRef.Load(); hm != nil {
			hm.DisconnectDevice(deviceID)
		}
	}
	authStore.SetOnDeviceRemoved(func(deviceID string) {
		if pushStore != nil {
			pushStore.RemoveDevice(deviceID)
		}
		disconnectDevice(deviceID)
	})
	authStore.SetOnDeviceRotated(func(deviceID string) {
		disconnectDevice(deviceID)
	})
	authStore.SetOnClearAll(func() {
		if pushStore != nil {
			pushStore.ClearAll()
		}
		p.DisconnectAllWS()
		if eh := e2eeHandlerRef.Load(); eh != nil {
			eh.DisconnectAllWS()
		}
		if hm := hubMgrRef.Load(); hm != nil {
			hm.DisconnectAllWS()
		}
	})

	var powerGuard *power.Guard
	if *preventSleep {
		g := power.NewGuard(nil, power.DefaultReleaseGrace)
		if g.Available() {
			powerGuard = g
			powerGuard.WatchContext(watcherCtx)
			defer powerGuard.Close()
			slog.Info("[Power] 🔋 任务期自动防休眠已就绪（空闲 2m 自动释放，MGY_PREVENT_SLEEP=0 可关闭）", "backend", powerGuard.BackendName())
		}
	}

	// 4.5. Initialize Hub Manager (mgy hub) or Node Agent (mgy node / passive standalone mgy) before Watcher & Router setup
	var watcherMu sync.Mutex
	var watcher *notifier.Watcher
	ensureWatcherStarted := func() {
		if hubCfg.Headless {
			return
		}
		watcherMu.Lock()
		defer watcherMu.Unlock()
		if watcher != nil {
			return
		}
		p.SetNotificationSink(notif)
		w := notifier.NewWatcher(p, notif)
		if powerGuard != nil {
			w.SetOnActivityChange(powerGuard.SetActive)
		}
		w.Start(watcherCtx)
		watcher = w
	}

	lanAdvertiseURL := ""
	if netAddrs.LANIPv4 != "" {
		lanAdvertiseURL = fmt.Sprintf("http://%s", net.JoinHostPort(netAddrs.LANIPv4, strconv.Itoa(*port)))
	} else if h := strings.Trim(strings.TrimSpace(*host), "[]"); h != "" && h != "0.0.0.0" && h != "::" {
		lanAdvertiseURL = fmt.Sprintf("http://%s", net.JoinHostPort(h, strconv.Itoa(*port)))
	}

	listenLoopback := auth.IsListenAddrLoopback(*host)
	disableDiscovery := hubCfg.DisableDiscovery || envDisabled("MGY_DISCOVERY") || os.Getenv("MGY_DISABLE_DISCOVERY") == "1" || strings.EqualFold(os.Getenv("MGY_DISABLE_DISCOVERY"), "true")

	var hubMgr *hub.Hub
	var nodeAgent *hub.NodeAgent
	if hubCfg.Mode == modeHub {
		hm, hErr := hub.NewHub(hub.Options{
			HubID:            gatewayID,
			HubName:          gatewayName,
			Headless:         hubCfg.Headless,
			LocalPort:        *port,
			DataDir:          config.GetDataDir(),
			Secret:           hubCfg.Secret,
			StaticNodes:      hubCfg.StaticNodes,
			DiscoveryPort:    hubCfg.DiscoveryPort,
			DisableDiscovery: disableDiscovery,
			AdvertiseURL:     lanAdvertiseURL,
			Proxy:            p,
			Inspector:        insp,
			Notifier:         notif,
			DeviceIDResolver: func(r *http.Request) string {
				return resolvePairedStreamDeviceID(r, authStore)
			},
			DeviceValidator: func(deviceID string) bool {
				deviceID = strings.TrimSpace(deviceID)
				if deviceID == "" || deviceID == "admin-local" || strings.HasPrefix(deviceID, "lan-") {
					return true
				}
				return authStore.HasDevice(deviceID)
			},
		})
		if hErr != nil {
			log.Fatalf("❌ Failed to initialize Hub manager: %v", hErr)
		}
		hubMgr = hm
		hubMgrRef.Store(hubMgr)
		proxy.SetHubDraftChangeSink(hubMgr.BroadcastDraftEvent)
		proxy.SetHubConversationOrderChangeSink(hubMgr.BroadcastConversationOrderChanged)
		defer hubMgr.Stop()
	} else {
		passiveStandalone := hubCfg.Mode == modeStandalone
		na, nErr := hub.NewNodeAgent(hub.NodeAgentOptions{
			DataDir:           config.GetDataDir(),
			NodeName:          gatewayName,
			HTTPPort:          *port,
			AdvertiseBaseURL:  lanAdvertiseURL,
			Version:           Version,
			HubURL:            hubCfg.HubURL,
			HubSecret:         hubCfg.Secret,
			JoinCode:          hubCfg.JoinCode,
			DiscoveryPort:     hubCfg.DiscoveryPort,
			DisableDiscovery:  disableDiscovery,
			ListenLoopback:    listenLoopback,
			PassiveStandalone: passiveStandalone,
			IsLSHealthy: func() bool {
				cur := insp.Current()
				return cur != nil && cur.IsHealthy && cur.Port > 0
			},
			Notifier:         notif,
			OnRelayActivated: ensureWatcherStarted,
		})
		if nErr != nil {
			log.Fatalf("❌ Failed to initialize Node agent: %v", nErr)
		}
		nodeAgent = na
	}

	var pushSummary string
	if !hubCfg.Headless {
		notif.SetWebAlertSink(func(kind, cascadeID, title, body string) {
			enriched := p.EnrichAlert(kind, cascadeID, title, body)
			p.BroadcastAlertEventWithMeta(enriched)
			if hubMgr != nil {
				hubMgr.BroadcastAlertEventWithMeta(
					enriched.Kind,
					enriched.CascadeID,
					enriched.Title,
					enriched.Body,
					enriched.ConversationTitle,
					enriched.WorkspaceName,
					enriched.Summary,
					enriched.StepCount,
				)
			}
		})
	}
	if !hubCfg.Headless && (notif.IsEnabled() || notif.CanActivateDynamically()) {
		ensureWatcherStarted()

		var pushes []string
		if apns := notif.APNsClient(); apns != nil {
			if cnt := apns.Store().ActiveDeviceCount(); cnt > 0 {
				pushes = append(pushes, i18n.Sprintf14(
					"APNs 原生 (%d 台 iOS)",
					"APNs 原生 (%d 台 iOS)",
					"APNs Native (%d iOS device(s))",
					"APNs ネイティブ (%d 台の iOS)",
					"Yerel APNs (%d iOS cihazı)",
					"APNs gốc (%d thiết bị iOS)",
					"기본 APNs (iOS 기기 %d대)",
					"APNs nativo (%d dispositivo(s) iOS)",
					"Нативный APNs (iOS: %d)",
					"APNs nativo (%d dispositivo(s) iOS)",
					"Natives APNs (%d iOS-Gerät(e))",
					"APNs natif (%d appareil(s) iOS)",
					"APNs Asli (%d perangkat iOS)",
					"APNs เนทีฟ (อุปกรณ์ iOS %d เครื่อง)",
					cnt,
				))
			} else {
				pushes = append(pushes, i18n.T14(
					"APNs 原生 (等待 iOS 设备注册)",
					"APNs 原生 (等待 iOS 裝置註冊)",
					"APNs Native (Waiting for iOS device registration)",
					"APNs ネイティブ (iOS デバイス登録待ち)",
					"Yerel APNs (iOS cihaz kaydı bekleniyor)",
					"APNs gốc (Đang chờ thiết bị iOS đăng ký)",
					"기본 APNs (iOS 기기 등록 대기 중)",
					"APNs nativo (Aguardando registro de dispositivo iOS)",
					"Нативный APNs (ожидание регистрации iOS)",
					"APNs nativo (esperando registro de dispositivo iOS)",
					"Natives APNs (wartet auf iOS-Geräteregistrierung)",
					"APNs natif (en attente d'enregistrement d'appareil iOS)",
					"APNs Asli (Menunggu pendaftaran perangkat iOS)",
					"APNs เนทีฟ (กำลังรอการลงทะเบียนอุปกรณ์ iOS)",
				))
			}
		}
		if notifCfg.FCMEnabled {
			pushes = append(pushes, "FCM (Android)")
		}
		if wd := notif.WebhookDispatcher(); wd != nil {
			if cnt := wd.EnabledChannelCount(); cnt > 0 {
				pushes = append(pushes, i18n.Sprintf14(
					"外部推送 (%d 渠道)",
					"外部推播 (%d 渠道)",
					"External Push (%d channel(s))",
					"外部プッシュ (%d チャネル)",
					"Harici Bildirim (%d kanal)",
					"Đẩy bên ngoài (%d kênh)",
					"외부 푸시 (%d개 채널)",
					"Push externo (%d canal(is))",
					"Внешние каналы (%d)",
					"Push externo (%d canal(es))",
					"Externer Push (%d Kanal/Kanäle)",
					"Push externe (%d canal/canaux)",
					"Push Eksternal (%d kanal)",
					"การแจ้งเตือนภายนอก (%d ช่องทาง)",
					cnt,
				))
			}
		}
		if len(pushes) > 0 {
			pushSummary = strings.Join(pushes, " + ")
		}
	} else if !hubCfg.Headless && (powerGuard != nil || notif.IsCacheMissMonitoringActive()) {
		// Notifications disabled, still run lightweight watcher to drive sleep guard and/or shadow cache-miss audit.
		ensureWatcherStarted()
	}
	if hubCfg.Headless {
		// Headless Hub still uses notif to dispatch pushes relayed from LAN nodes.
		p.SetNotificationSink(notif)
	}
	if pushSummary == "" {
		if hubCfg.Mode == modeNode {
			pushSummary = i18n.T14(
				"转发至统一 Hub 推送",
				"轉發至統一 Hub 推播",
				"Relayed via Multigravity Hub",
				"統合 Hub 経由でプッシュ通知",
				"Multigravity Hub üzerinden iletilir",
				"Chuyển tiếp qua Multigravity Hub",
				"통합 Multigravity Hub로 전달",
				"Encaminhado via Multigravity Hub",
				"Пересылка через Multigravity Hub",
				"Reenviado vía Multigravity Hub",
				"Weitergeleitet über Multigravity Hub",
				"Relayé via Multigravity Hub",
				"Diteruskan melalui Multigravity Hub",
				"ส่งต่อผ่าน Multigravity Hub",
			)
		} else {
			pushSummary = i18n.T14(
				"未配置 (支持 APNs / FCM)",
				"未設定 (支援 APNs / FCM)",
				"Not configured (Supports APNs / FCM)",
				"未設定 (APNs / FCM 対応)",
				"Yapılandırılmadı (APNs / FCM destekler)",
				"Chưa cấu hình (Hỗ trợ APNs / FCM)",
				"미설정 (APNs / FCM 지원)",
				"Não configurado (Suporta APNs / FCM)",
				"Не настроено (поддерживает APNs / FCM)",
				"No configurado (compatible con APNs / FCM)",
				"Nicht konfiguriert (unterstützt APNs / FCM)",
				"Non configuré (compatible APNs / FCM)",
				"Belum dikonfigurasi (Mendukung APNs / FCM)",
				"ยังไม่ได้ตั้งค่า (รองรับ APNs / FCM)",
			)
		}
	}
	if notifCfg.PushRedact {
		pushSummary += i18n.T14(
			" [隐私脱敏]",
			" [隱私去識別化]",
			" [Redacted]",
			" [プライバシー保護]",
			" [Gizlilik Maskeli]",
			" [Ẩn riêng tư]",
			" [개인정보 가림]",
			" [Privacidade ocultada]",
			" [Скрытие данных]",
			" [Datos ocultos]",
			" [Geschwärzt]",
			" [Masqué]",
			" [Disamarkan]",
			" [ปกปิดข้อมูลส่วนตัว]",
		)
	}

	// 5. Web frontend handler
	webHandler := web.Handler()

	// Align Cockpit configuration to prevent switch failures (APP_PATH_NOT_FOUND).
	// Backup account quotas are intentionally NOT polled in the background by mgy:
	// - Active account always reads directly from the local Antigravity Language Server.
	// - Backup accounts refresh only on-demand via Cockpit Tools (lazy on quota-sheet open
	//   with 10-minute cooldown, or explicit manual refresh), while Cockpit Tools' own
	//   auto_refresh_minutes remains completely under user control (recommended: -1).
	if !hubCfg.Headless {
		if err := cockpit.EnsureCockpitAntigravityConfig(); err != nil {
			slog.Info("[Cockpit] Note: EnsureCockpitAntigravityConfig", "err", err)
		}
	}

	var quotaAlerter *cockpit.QuotaAlerterHandle
	// Multi-bucket quota guardian: 5 buckets low-quota, Gemini Weekly official early bonus-reset, and rapid-drop anomaly alerts.
	// Uses the exact same live quota-panel pipeline (FetchLiveQuota + BuildQuotaResponse) every 30s,
	// skipping non-live Cockpit fallback snapshots so stale disk cache never overwrites live baselines.
	if !hubCfg.Headless && notif != nil && !envDisabled("QUOTA_ALERT_ENABLED") {
		alertCfg := cockpit.QuotaAlertConfigFromEnv()
		alertCfg.StatePath = filepath.Join(config.GetDataDir(), "quota_alert_state.json")
		alertCfg.LiveEmail = func() string {
			email, _, _ := p.GetActiveUserStatus()
			return email
		}
		alertCfg.FetchQuota = func() (*cockpit.CockpitQuotaResponse, string, error) {
			resp, liveEmail, hasLive, err := fetchQuotaPanelSnapshot(p, false)
			if err != nil || !hasLive {
				return nil, "", err
			}
			return resp, liveEmail, nil
		}
		alertCfg.Notify = func(a cockpit.QuotaAlert) {
			if err := notif.NotifyQuotaAlertLocalized(a.Level, a.StateKey, a.Title, a.Body, a.Localize); err != nil {
				slog.Warn("[QuotaAlert] push failed", "err", err)
			}
		}
		alertCfg.OnSnapshot = func(q *cockpit.CockpitQuotaResponse, liveEmail string) {
			p.ObserveLiveAccountEmail(liveEmail)
			cockpit.EvaluateAutoSwitch(q, liveEmail, cockpit.AutoSwitchRuntime{
				IsBusy: func() bool {
					if watcher == nil {
						return false
					}
					_, idle := watcher.IdleSince()
					return !idle
				},
				SwitchAccount: func(accountID string) error {
					savedPermMode := p.CaptureGlobalPermissionForSwitch(watcherCtx)
					doneSwitch := p.BeginOwnedAccountSwitch()
					defer doneSwitch()
					if err := cockpit.SwitchAccount(accountID); err != nil {
						return err
					}
					if insp != nil {
						insp.ResetBackoff()
						insp.ForceScan()
					}
					p.FinalizeAccountSwitch(watcherCtx, accountID, "auto_switch", savedPermMode)
					return nil
				},
				Notify: alertCfg.Notify,
			})
		}
		quotaAlerter = cockpit.StartQuotaAlerter(watcherCtx, alertCfg)
	}

	// P1-5 Guardrail: Always preset TunnelEnabled from cfCfg.Enabled / customRelayCfg.Enabled (never from async cfTunnel != nil)
	// so loopback admin/AUTH_DISABLED protections remain strictly enforced while the tunnel initializes.
	authPolicy := auth.AuthPolicy{
		TunnelEnabled:  cfCfg.Enabled || customRelayCfg.Enabled(),
		ListenLoopback: listenLoopback,
		TrustLAN:       *trustLAN,
	}
	if hubMgr != nil {
		authPolicy.HubTokenValidator = hubMgr.ValidateHubAuthToken
	} else if nodeAgent != nil {
		authPolicy.HubTokenValidator = nodeAgent.ValidateHubRequestToken
	}
	authHandler.SetAuthPolicy(authPolicy)

	if auth.AuthDisabledRequested() && (authPolicy.TunnelEnabled || !authPolicy.ListenLoopback) {
		log.Fatalf("AUTH_DISABLED is not allowed when a tunnel is enabled or the gateway is not loopback-only")
	}

	// 6 & 7. Build combined Root Router with Middleware
	wsDialHost := "127.0.0.1"
	if h := strings.Trim(strings.TrimSpace(*host), "[]"); h != "" && h != "0.0.0.0" && h != "::" {
		wsDialHost = h
	}
	localWSAddr := net.JoinHostPort(wsDialHost, strconv.Itoa(*port))

	// When MGY_FORCE_E2EE=1 wraps the main HTTP server, bind an isolated loopback-only listener for
	// e2ee.HandleWS internal decrypted WS dialing so HandleWS's injected X-Forwarded-Proto header is
	// never rejected with 426 by ForceE2EE middleware.
	var (
		innerWSListener net.Listener
		innerWSServer   *http.Server
	)
	if forceE2EE {
		var lErr error
		innerWSListener, lErr = net.Listen("tcp4", "127.0.0.1:0")
		if lErr != nil {
			log.Fatalf("❌ Failed to bind internal E2EE WS loopback listener: %v", lErr)
		}
		defer innerWSListener.Close()
		localWSAddr = innerWSListener.Addr().String()
	}

	adminStopCh := make(chan struct{}, 1)
	router := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), webHandler, authPolicy, routerOptions{
		LocalWSAddr:     func() string { return localWSAddr },
		HubMgr:          hubMgr,
		NodeAgent:       nodeAgent,
		RelayDisableWeb: relayDisableWeb,
		StrictReplay:    strictReplay,
		QuotaAlerter:    quotaAlerter,
		GatewayID:       gatewayID,
		OnE2EEHandler: func(eh *e2ee.Handler) {
			e2eeHandlerRef.Store(eh)
		},
		OnAdminShutdown: func() {
			select {
			case adminStopCh <- struct{}{}:
			default:
			}
		},
	})

	mainHandler := router
	if forceE2EE {
		mainHandler = wrapForceE2EEHandler(router, relayDisableWeb)
	}

	server := &http.Server{
		Addr:    listenAddr,
		Handler: mainHandler,
		// SEC-6: ReadHeaderTimeout and MaxHeaderBytes prevent Slowloris & header memory amplification.
		ReadHeaderTimeout: 10 * time.Second,
		MaxHeaderBytes:    64 << 10,
		// ReadTimeout and WriteTimeout are intentionally 0 (disabled) to avoid cutting off
		// WebSocket and SSE long-lived connections. Non-streaming JSON handlers apply per-request
		// read deadlines via http.ResponseController.
		ReadTimeout:  0,
		WriteTimeout: 0,
		IdleTimeout:  120 * time.Second,
	}

	var (
		tlsServer   *http.Server
		tlsListener net.Listener
	)
	if rawTLSListener != nil && nativeTLSConf != nil {
		tlsServer = &http.Server{
			Addr:              tlsListenAddr,
			Handler:           mainHandler,
			ReadHeaderTimeout: 10 * time.Second,
			MaxHeaderBytes:    64 << 10,
			ReadTimeout:       0,
			WriteTimeout:      0,
			IdleTimeout:       120 * time.Second,
		}
		tlsListener = tls.NewListener(netutil.NewAdaptiveListener(rawTLSListener), nativeTLSConf)
		defer tlsListener.Close()
	}

	if innerWSListener != nil {
		innerWSServer = &http.Server{
			Handler:           router,
			ReadHeaderTimeout: 10 * time.Second,
			MaxHeaderBytes:    64 << 10,
			ReadTimeout:       0,
			WriteTimeout:      0,
			IdleTimeout:       120 * time.Second,
		}
	}

	// Dedicated in-process HTTP server for relay_v1 yamux streams: strictly enforces zero-knowledge E2EE
	// via RelayGuardMiddleware + unspoofable ConnContext tagging (never bypassable via HTTP headers).
	relayServer := &http.Server{
		Handler:           e2ee.RelayGuardMiddlewareWithOptions(router, e2ee.RelayGuardOptions{DisableWeb: relayDisableWeb}),
		ReadHeaderTimeout: 10 * time.Second,
		MaxHeaderBytes:    64 << 10,
		ReadTimeout:       0,
		WriteTimeout:      0,
		IdleTimeout:       120 * time.Second,
		ConnContext: func(ctx context.Context, _ net.Conn) context.Context {
			return e2ee.WithRelayTransport(ctx)
		},
	}

	// Wrap the early-bound TCP listener with AdaptiveListener to support transparent PROXY protocol v1/v2 extraction
	// while maintaining complete compatibility with local curl and direct LAN connections.
	listener := netutil.NewAdaptiveListener(rawListener)
	defer listener.Close()

	// Graceful shutdown channel
	stopCh := make(chan os.Signal, 1)
	signal.Notify(stopCh, os.Interrupt, syscall.SIGTERM)

	// Persist secret-free runtime discovery metadata (<dataDir>/runtime.json) once the listener is live
	// so `mgy status` and `mgy stop` automatically discover custom ports and loopback bind hosts.
	runtimeMode := "run"
	if hubCfg.Mode == modeHub {
		runtimeMode = "hub"
	} else if hubCfg.Mode == modeNode {
		runtimeMode = "node"
	}
	runtimeMeta := buildGatewayRuntimeMetadata(activeDataDir, gatewayID, runtimeMode, *host, actualListenPort, rawListener.Addr(), ipv6Active, time.Now())
	if metaErr := writeRuntimeMetadata(activeDataDir, runtimeMeta); metaErr != nil {
		slog.Warn("⚠️  Failed to write runtime discovery metadata", "err", metaErr)
	}

	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()
	if tlsServer != nil && tlsListener != nil {
		go func() {
			if err := tlsServer.Serve(tlsListener); err != nil && err != http.ErrServerClosed && err != net.ErrClosed {
				log.Fatalf("Native TLS server error: %v", err)
			}
		}()
	}
	if innerWSServer != nil {
		go func() {
			if err := innerWSServer.Serve(innerWSListener); err != nil && err != http.ErrServerClosed && err != net.ErrClosed {
				slog.Warn("[E2EE] Internal WS loopback server exited", "err", err)
			}
		}()
	}
	go func() {
		if err := relayServer.Serve(relayListener); err != nil && err != http.ErrServerClosed && err != net.ErrClosed {
			slog.Warn("[Relay] HTTP server exited", "err", err)
		}
	}()

	// Brief pause to allow initial upstream detection (give newly launched managed CLI a short warmup window)
	if cliSup != nil && !hubCfg.Headless {
		deadline := time.Now().Add(1500 * time.Millisecond)
		for time.Now().Before(deadline) {
			if cur := insp.Current(); cur != nil && cur.IsHealthy {
				break
			}
			st := cliSup.Status().State
			if st == inspector.CLISupervisorBinaryMissing || st == inspector.CLISupervisorStandby {
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
	} else {
		time.Sleep(100 * time.Millisecond)
	}

	// Start Hub discovery/probing or Node LAN responder & registration after listener is live
	var startupDiscovered []hub.DiscoveredNode
	if hubMgr != nil {
		hubMgr.Start(watcherCtx)
		if !disableDiscovery {
			scanCtx, scanCancel := context.WithTimeout(watcherCtx, 1500*time.Millisecond)
			startupDiscovered = hubMgr.ScanLAN(scanCtx, 1200*time.Millisecond)
			scanCancel()
		}
	}
	if nodeAgent != nil {
		nodeAgent.Start(watcherCtx)
	}

	var cliStatus *inspector.CLISupervisorStatus
	if cliSup != nil {
		st := cliSup.Status()
		cliStatus = &st
	}
	externalCLIConflictPIDs := insp.ExternalCLIMissingCSRFPIDs()
	upstreamDesc := formatUpstreamBannerDesc(hubCfg.Headless, insp.Current(), insp.LastFailureReason(), cliStatus)
	cliConflictNotice := formatCLIConflictBanner(hubCfg.Headless, insp.Current(), insp.LastFailureReason(), cliStatus, externalCLIConflictPIDs)

	lanDisplay := netAddrs.LANIPv4
	if lanDisplay == "" && qrHost != "127.0.0.1" && !strings.Contains(qrHost, ":") {
		lanDisplay = qrHost
	}
	lanURL := "-"
	if lanDisplay != "" {
		lanURL = fmt.Sprintf("http://%s:%d", lanDisplay, *port)
	}

	deviceCount := len(authStore.ListDevices())
	deviceDesc := i18n.T14("0 台", "0 台", "0 devices", "0 台", "0 cihaz", "0 thiết bị", "0대", "0 dispositivos", "0 устройств", "0 dispositivos", "0 Geräte", "0 appareil", "0 perangkat", "0 อุปกรณ์")
	if deviceCount > 0 {
		deviceDesc = i18n.Sprintf14("%d 台已配对", "%d 台已配對", "%d device(s) paired", "%d 台ペアリング済み", "%d cihaz eşleştirildi", "%d thiết bị đã ghép nối", "%d대 페어링됨", "%d dispositivo(s) pareado(s)", "сопряжено: %d", "%d dispositivo(s) vinculado(s)", "%d gekoppelt", "%d appareil(s) appairé(s)", "%d perangkat terpasang", "จับคู่แล้ว %d อุปกรณ์", deviceCount)
	}

	// 打印清爽紧凑的启动看板
	fmt.Println()
	fmt.Printf("  Multigravity (mgy) v%s\n", Version)
	fmt.Println("  --------------------------------------------------")
	fmt.Print(i18n.Sprintf14(
		"  ➜  本地访问:   http://127.0.0.1:%d (免配对)\n",
		"  ➜  本機存取:   http://127.0.0.1:%d (免配對)\n",
		"  ➜  Local:        http://127.0.0.1:%d (No pairing needed)\n",
		"  ➜  ローカル:     http://127.0.0.1:%d (ペアリング不要)\n",
		"  ➜  Yerel:        http://127.0.0.1:%d (Eşleştirme gerekmez)\n",
		"  ➜  Cục bộ:       http://127.0.0.1:%d (Không cần ghép nối)\n",
		"  ➜  로컬:         http://127.0.0.1:%d (페어링 불필요)\n",
		"  ➜  Local:        http://127.0.0.1:%d (Sem pareamento)\n",
		"  ➜  Локально:     http://127.0.0.1:%d (без сопряжения)\n",
		"  ➜  Local:        http://127.0.0.1:%d (Sin vinculación)\n",
		"  ➜  Lokal:        http://127.0.0.1:%d (Ohne Kopplung)\n",
		"  ➜  Local :       http://127.0.0.1:%d (Sans appairage)\n",
		"  ➜  Lokal:        http://127.0.0.1:%d (Tanpa pemasangan)\n",
		"  ➜  ในเครื่อง:     http://127.0.0.1:%d (ไม่ต้องจับคู่)\n",
		*port,
	))
	if lanURL != "-" {
		if authPolicy.TrustLAN {
			fmt.Print(i18n.Sprintf14(
				"  ➜  局域网络:   %s (已信任免配对)\n",
				"  ➜  區域網路:   %s (已信任免配對)\n",
				"  ➜  LAN:          %s (Trusted, no pairing needed)\n",
				"  ➜  LAN:          %s (信頼済み・ペアリング不要)\n",
				"  ➜  Yerel Ağ:     %s (Güvenilir, eşleştirme gerekmez)\n",
				"  ➜  Mạng LAN:     %s (Đáng tin cậy, không cần ghép nối)\n",
				"  ➜  LAN:          %s (신뢰됨, 페어링 불필요)\n",
				"  ➜  LAN:          %s (Confiável, sem pareamento)\n",
				"  ➜  LAN:          %s (доверенная сеть, без сопряжения)\n",
				"  ➜  LAN:          %s (De confianza, sin vinculación)\n",
				"  ➜  LAN:          %s (Vertrauenswürdig, ohne Kopplung)\n",
				"  ➜  LAN :         %s (De confiance, sans appairage)\n",
				"  ➜  LAN:          %s (Tepercaya, tanpa pemasangan)\n",
				"  ➜  LAN:          %s (เชื่อถือแล้ว ไม่ต้องจับคู่)\n",
				lanURL,
			))
		} else {
			fmt.Print(i18n.Sprintf14(
				"  ➜  局域网络:   %s (需配对码)\n",
				"  ➜  區域網路:   %s (需配對碼)\n",
				"  ➜  LAN:          %s (Pairing required)\n",
				"  ➜  LAN:          %s (ペアリング必須)\n",
				"  ➜  Yerel Ağ:     %s (Eşleştirme gerekir)\n",
				"  ➜  Mạng LAN:     %s (Cần ghép nối)\n",
				"  ➜  LAN:          %s (페어링 필요)\n",
				"  ➜  LAN:          %s (Pareamento obrigatório)\n",
				"  ➜  LAN:          %s (требуется сопряжение)\n",
				"  ➜  LAN:          %s (Requiere vinculación)\n",
				"  ➜  LAN:          %s (Kopplung erforderlich)\n",
				"  ➜  LAN :         %s (Appairage requis)\n",
				"  ➜  LAN:          %s (Perlu pemasangan)\n",
				"  ➜  LAN:          %s (ต้องจับคู่)\n",
				lanURL,
			))
		}
	}
	if ipv6Active {
		fmt.Print(i18n.Sprintf14(
			"  ➜  双栈监听:   IPv4 / IPv6 双栈已开启 (%s | 支持 Tailscale/DDNS 直连)\n",
			"  ➜  雙堆疊監聽: IPv4 / IPv6 雙堆疊已開啟 (%s | 支援 Tailscale/DDNS 直連)\n",
			"  ➜  Listen Stack: IPv4 / IPv6 dual-stack enabled (%s | Tailscale/proxy/DDNS direct ready)\n",
			"  ➜  待受スタック: IPv4 / IPv6 デュアルスタック有効 (%s | Tailscale/DDNS 直接接続対応)\n",
			"  ➜  Dinleme:      IPv4 / IPv6 çift yığın etkin (%s | Tailscale/DDNS doğrudan hazır)\n",
			"  ➜  Nghe kép:     Đã bật IPv4 / IPv6 dual-stack (%s | Sẵn sàng Tailscale/proxy/DDNS trực tiếp)\n",
			"  ➜  듀얼 스택:    IPv4 / IPv6 듀얼 스택 활성화 (%s | Tailscale/프록시/DDNS 직접 연결 지원)\n",
			"  ➜  Pilha dupla:  IPv4 / IPv6 ativado (%s | Pronto para Tailscale/proxy/DDNS direto)\n",
			"  ➜  Двойной стек: IPv4 / IPv6 включён (%s | готов для прямого доступа Tailscale/DDNS)\n",
			"  ➜  Doble pila:   IPv4 / IPv6 activado (%s | listo para acceso directo Tailscale/DDNS)\n",
			"  ➜  Dual-Stack:   IPv4 / IPv6 aktiv (%s | bereit für Tailscale/DDNS-Direktzugriff)\n",
			"  ➜  Double pile : IPv4 / IPv6 activé (%s | prêt pour accès direct Tailscale/DDNS)\n",
			"  ➜  Dual-Stack:   IPv4 / IPv6 aktif (%s | siap untuk akses langsung Tailscale/DDNS)\n",
			"  ➜  สองสแต็ก:     เปิดใช้งาน IPv4 / IPv6 แล้ว (%s | พร้อมเชื่อมต่อตรงผ่าน Tailscale/DDNS)\n",
			listenAddr,
		))
	}
	if tlsServer != nil {
		tlsDisplayHost := strings.TrimSpace(*ddnsHost)
		if tlsDisplayHost == "" {
			tlsDisplayHost = "<your-ddns-domain>"
		}
		cleanDisplayHost := strings.Trim(tlsDisplayHost, "[]")
		tlsDisplayURL := fmt.Sprintf("https://%s", net.JoinHostPort(cleanDisplayHost, strconv.Itoa(*tlsPortFlag)))
		if *tlsPortFlag == 443 {
			if strings.Contains(cleanDisplayHost, ":") {
				tlsDisplayURL = fmt.Sprintf("https://[%s]", cleanDisplayHost)
			} else {
				tlsDisplayURL = "https://" + cleanDisplayHost
			}
		}
		fmt.Print(i18n.Sprintf14(
			"  ➜  原生 HTTPS: %s (TLS 1.2+，证书自动热重载，监听 %s)\n",
			"  ➜  原生 HTTPS: %s (TLS 1.2+，憑證自動熱重新載入，監聽 %s)\n",
			"  ➜  Native HTTPS: %s (TLS 1.2+, auto-reload cert, listening on %s)\n",
			"  ➜  ネイティブ HTTPS: %s (TLS 1.2+、証明書自動リロード、待受 %s)\n",
			"  ➜  Yerel HTTPS:  %s (TLS 1.2+, sertifika otomatik yenilenir, dinlenen: %s)\n",
			"  ➜  HTTPS gốc:    %s (TLS 1.2+, tự nạp lại chứng chỉ, đang nghe %s)\n",
			"  ➜  기본 HTTPS:   %s (TLS 1.2+, 인증서 자동 리로드, 수신 %s)\n",
			"  ➜  HTTPS nativo: %s (TLS 1.2+, recarga automática de cert, ouvindo %s)\n",
			"  ➜  Нативный HTTPS: %s (TLS 1.2+, автоперезагрузка сертификата, порт %s)\n",
			"  ➜  HTTPS nativo: %s (TLS 1.2+, recarga automática de cert., escuchando en %s)\n",
			"  ➜  Natives HTTPS: %s (TLS 1.2+, automatisches Zertifikat-Reload, Port %s)\n",
			"  ➜  HTTPS natif : %s (TLS 1.2+, rechargement auto du certificat, écoute sur %s)\n",
			"  ➜  HTTPS Asli:   %s (TLS 1.2+, muat ulang sertifikat otomatis, mendengarkan %s)\n",
			"  ➜  HTTPS เนทีฟ:  %s (TLS 1.2+, รีโหลดใบรับรองอัตโนมัติ, รับฟังที่ %s)\n",
			tlsDisplayURL, tlsListenAddr,
		))
	}
	bannerShownPortalURL := ""
	if customRelayRes != nil {
		fmt.Print(i18n.Sprintf14(
			"  ➜  云端穿透:   自建 E2EE 中继已就绪 (%s | 跳过公共调度器)\n",
			"  ➜  雲端穿透:   自建 E2EE 中繼已就緒 (%s | 略過公共排程器)\n",
			"  ➜  Cloud Tunnel: Self-hosted E2EE relay active (%s | BYO-Relay)\n",
			"  ➜  クラウドトンネル: 自前 E2EE リレー稼働中 (%s | BYO-Relay)\n",
			"  ➜  Bulut Tüneli: Kendi E2EE Relay sunucunuz etkin (%s | BYO-Relay)\n",
			"  ➜  Cloud Tunnel: Relay E2EE tự lưu trữ đang hoạt động (%s | BYO-Relay)\n",
			"  ➜  클라우드 터널: 자체 호스팅 E2EE 릴레이 활성화 (%s | BYO-Relay)\n",
			"  ➜  Túnel na nuvem: Relay E2EE próprio ativo (%s | BYO-Relay)\n",
			"  ➜  Облачный туннель: собственный E2EE-релей активен (%s | BYO-Relay)\n",
			"  ➜  Túnel en la nube: relay E2EE propio activo (%s | BYO-Relay)\n",
			"  ➜  Cloud-Tunnel: Eigenes E2EE-Relay aktiv (%s | BYO-Relay)\n",
			"  ➜  Tunnel cloud : Relais E2EE auto-hébergé actif (%s | BYO-Relay)\n",
			"  ➜  Terowongan Cloud: Relay E2EE mandiri aktif (%s | BYO-Relay)\n",
			"  ➜  อุโมงค์คลาวด์: Relay E2EE แบบโฮสต์เองพร้อมใช้งาน (%s | BYO-Relay)\n",
			customRelayRes.URL,
		))
	} else if cfDomain != "" {
		if cfDomainMode == tunnel.ModeRelayV1 {
			fmt.Print(i18n.T14(
				"  ➜  云端穿透:   E2EE 端到端加密专属多池已就绪 (强制配对)\n",
				"  ➜  雲端穿透:   E2EE 端對端加密專屬多池已就緒 (強制配對)\n",
				"  ➜  Cloud Tunnel: E2EE exclusive multi-node relay active (Pairing required)\n",
				"  ➜  クラウドトンネル: E2EE 専用マルチノードリレー稼働中 (ペアリング必須)\n",
				"  ➜  Bulut Tüneli: E2EE çok düğümlü özel Relay etkin (Eşleştirme zorunlu)\n",
				"  ➜  Cloud Tunnel: Relay E2EE đa node riêng đang hoạt động (Cần ghép nối)\n",
				"  ➜  클라우드 터널: E2EE 전용 멀티노드 릴레이 활성화 (페어링 필수)\n",
				"  ➜  Túnel na nuvem: Relay E2EE multinó exclusivo ativo (Pareamento obrigatório)\n",
				"  ➜  Облачный туннель: выделенный E2EE-релей активен (требуется сопряжение)\n",
				"  ➜  Túnel en la nube: relay E2EE multinodo exclusivo activo (requiere vinculación)\n",
				"  ➜  Cloud-Tunnel: Dediziertes E2EE-Multinode-Relay aktiv (Kopplung erforderlich)\n",
				"  ➜  Tunnel cloud : Relais multi-nœuds E2EE dédié actif (Appairage requis)\n",
				"  ➜  Terowongan Cloud: Relay multinode E2EE khusus aktif (Perlu pemasangan)\n",
				"  ➜  อุโมงค์คลาวด์: Relay หลายโหนด E2EE เฉพาะพร้อมใช้งาน (ต้องจับคู่)\n",
			))
			if portalURL := tunnel.OfficialRelayPortalURL(cfCfg.WorkerURL, cfDomain); portalURL != "" {
				bannerShownPortalURL = portalURL
				fmt.Print(i18n.Sprintf14(
					"  ➜  专属公网:   %s (PC/手机浏览器直达，切节点免重配)\n",
					"  ➜  專屬公網:   %s (PC/手機瀏覽器直達，切節點免重配)\n",
					"  ➜  Public Web:   %s (PC/Mobile browser, survives node switches)\n",
					"  ➜  公開 Web:     %s (PC/スマホブラウザ直結、ノード切替時も再ペアリング不要)\n",
					"  ➜  Genel Web:    %s (PC/Mobil tarayıcı, düğüm değişiminde yeniden eşleştirme gerekmez)\n",
					"  ➜  Web công khai: %s (Trình duyệt PC/di động, giữ kết nối khi đổi node)\n",
					"  ➜  전용 웹:      %s (PC/모바일 브라우저 접속, 노드 전환 시 재페어링 불필요)\n",
					"  ➜  Web pública:  %s (Navegador PC/móvel, mantém ao trocar de nó)\n",
					"  ➜  Веб-доступ:   %s (браузер ПК/телефона, сохраняется при смене узла)\n",
					"  ➜  Web pública:  %s (navegador PC/móvil, persiste al cambiar de nodo)\n",
					"  ➜  Web-URL:      %s (PC-/Mobilbrowser, bleibt bei Knotenwechsel erhalten)\n",
					"  ➜  Web public :  %s (navigateur PC/mobile, persiste lors des changements de nœud)\n",
					"  ➜  Web Publik:   %s (browser PC/seluler, tetap aktif saat pindah node)\n",
					"  ➜  เว็บสาธารณะ:  %s (เบราว์เซอร์ PC/มือถือ ไม่ต้องจับคู่ใหม่เมื่อสลับโหนด)\n",
					portalURL,
				))
			}
		} else {
			fmt.Print(i18n.T14(
				"  ➜  云端穿透:   Cloudflare 专属域名已生成 (强制配对)\n",
				"  ➜  雲端穿透:   Cloudflare 專屬網域已產生 (強制配對)\n",
				"  ➜  Cloud Tunnel: Cloudflare exclusive HTTPS domain active (Pairing required)\n",
				"  ➜  クラウドトンネル: Cloudflare 専用 HTTPS ドメイン稼働中 (ペアリング必須)\n",
				"  ➜  Bulut Tüneli: Cloudflare özel HTTPS alan adı etkin (Eşleştirme zorunlu)\n",
				"  ➜  Cloud Tunnel: Tên miền HTTPS riêng của Cloudflare đang hoạt động (Cần ghép nối)\n",
				"  ➜  클라우드 터널: Cloudflare 전용 HTTPS 도메인 활성화 (페어링 필수)\n",
				"  ➜  Túnel na nuvem: Domínio HTTPS exclusivo da Cloudflare ativo (Pareamento obrigatório)\n",
				"  ➜  Облачный туннель: выделенный HTTPS-домен Cloudflare активен (требуется сопряжение)\n",
				"  ➜  Túnel en la nube: dominio HTTPS exclusivo de Cloudflare activo (requiere vinculación)\n",
				"  ➜  Cloud-Tunnel: Dedizierte Cloudflare-HTTPS-Domain aktiv (Kopplung erforderlich)\n",
				"  ➜  Tunnel cloud : Domaine HTTPS dédié Cloudflare actif (Appairage requis)\n",
				"  ➜  Terowongan Cloud: Domain HTTPS khusus Cloudflare aktif (Perlu pemasangan)\n",
				"  ➜  อุโมงค์คลาวด์: โดเมน HTTPS เฉพาะของ Cloudflare พร้อมใช้งาน (ต้องจับคู่)\n",
			))
		}
	} else if cfCfg.Enabled && cfCfg.Token != "" {
		fmt.Print(i18n.T14(
			"  ➜  云端穿透:   自定义 Cloudflare Tunnel Token 已启用（建议同时配置 DDNS_HOST=<你的域名> 或 CF_TUNNEL_DOMAIN 以自动写入配对二维码）\n",
			"  ➜  雲端穿透:   自訂 Cloudflare Tunnel Token 已啟用（建議同時設定 DDNS_HOST=<你的網域> 或 CF_TUNNEL_DOMAIN 以自動寫入配對 QR Code）\n",
			"  ➜  Cloud Tunnel: Custom Cloudflare Tunnel token active (set DDNS_HOST or CF_TUNNEL_DOMAIN so pairing QR includes your public domain)\n",
			"  ➜  クラウドトンネル: カスタム Cloudflare Tunnel Token 稼働中（ペアリング QR に公開ドメインを含めるには DDNS_HOST または CF_TUNNEL_DOMAIN を設定してください）\n",
			"  ➜  Bulut Tüneli: Özel Cloudflare Tunnel Token etkin (eşleştirme QR koduna genel alan adınızı eklemek için DDNS_HOST veya CF_TUNNEL_DOMAIN ayarlayın)\n",
			"  ➜  Cloud Tunnel: Token Cloudflare Tunnel tùy chỉnh đang hoạt động (hãy đặt DDNS_HOST hoặc CF_TUNNEL_DOMAIN để mã QR ghép nối có tên miền công khai)\n",
			"  ➜  클라우드 터널: 사용자 지정 Cloudflare Tunnel 토큰 활성화 (페어링 QR에 공개 도메인을 포함하려면 DDNS_HOST 또는 CF_TUNNEL_DOMAIN을 설정하세요)\n",
			"  ➜  Túnel na nuvem: Token personalizado do Cloudflare Tunnel ativo (defina DDNS_HOST ou CF_TUNNEL_DOMAIN para incluir seu domínio público no QR de pareamento)\n",
			"  ➜  Облачный туннель: активен токен Cloudflare Tunnel (задайте DDNS_HOST или CF_TUNNEL_DOMAIN для включения домена в QR-код)\n",
			"  ➜  Túnel en la nube: token personalizado de Cloudflare Tunnel activo (define DDNS_HOST o CF_TUNNEL_DOMAIN para incluir tu dominio en el QR)\n",
			"  ➜  Cloud-Tunnel: Eigener Cloudflare-Tunnel-Token aktiv (DDNS_HOST oder CF_TUNNEL_DOMAIN setzen, um die Domain im QR-Code einzubetten)\n",
			"  ➜  Tunnel cloud : Jeton Cloudflare Tunnel personnalisé actif (définissez DDNS_HOST ou CF_TUNNEL_DOMAIN pour l'inclure dans le QR code)\n",
			"  ➜  Terowongan Cloud: Token Cloudflare Tunnel kustom aktif (atur DDNS_HOST atau CF_TUNNEL_DOMAIN agar QR menyertakan domain publik Anda)\n",
			"  ➜  อุโมงค์คลาวด์: โทเค็น Cloudflare Tunnel แบบกำหนดเองทำงานอยู่ (ตั้งค่า DDNS_HOST หรือ CF_TUNNEL_DOMAIN เพื่อรวมโดเมนไว้ในคิวอาร์โค้ด)\n",
		))
	} else if cfCfg.Enabled {
		fmt.Print(i18n.T14(
			"  ➜  云端穿透:   云端专属隧道后台连接中... (强制配对)\n",
			"  ➜  雲端穿透:   雲端專屬通道背景連線中... (強制配對)\n",
			"  ➜  Cloud Tunnel: Cloud exclusive HTTPS tunnel connecting in background... (Pairing required)\n",
			"  ➜  クラウドトンネル: クラウド専用 HTTPS トンネルをバックグラウンド接続中... (ペアリング必須)\n",
			"  ➜  Bulut Tüneli: Özel HTTPS bulut tüneli arka planda bağlanıyor... (Eşleştirme zorunlu)\n",
			"  ➜  Cloud Tunnel: Đang kết nối đường hầm HTTPS riêng ở nền... (Cần ghép nối)\n",
			"  ➜  클라우드 터널: 클라우드 전용 HTTPS 터널을 백그라운드에서 연결 중... (페어링 필수)\n",
			"  ➜  Túnel na nuvem: Conectando túnel HTTPS exclusivo em segundo plano... (Pareamento obrigatório)\n",
			"  ➜  Облачный туннель: фоновое подключение HTTPS-туннеля... (требуется сопряжение)\n",
			"  ➜  Túnel en la nube: conectando túnel HTTPS exclusivo en segundo plano... (requiere vinculación)\n",
			"  ➜  Cloud-Tunnel: Exklusiver HTTPS-Tunnel verbindet im Hintergrund... (Kopplung erforderlich)\n",
			"  ➜  Tunnel cloud : Connexion du tunnel HTTPS dédié en arrière-plan... (Appairage requis)\n",
			"  ➜  Terowongan Cloud: Menghubungkan terowongan HTTPS khusus di latar belakang... (Perlu pemasangan)\n",
			"  ➜  อุโมงค์คลาวด์: กำลังเชื่อมต่ออุโมงค์ HTTPS เฉพาะอยู่เบื้องหลัง... (ต้องจับคู่)\n",
		))
	} else if *ddnsHost != "" {
		_, _, _, resolvedDDNSURL, ok := auth.ResolveCustomDomainEndpoint(*ddnsHost, *port, false, nativeTLSPort)
		if ok && resolvedDDNSURL != "" {
			fmt.Print(i18n.Sprintf14(
				"  ➜  自定义域名: %s (已写入配对二维码，强制配对)\n",
				"  ➜  自訂網域:   %s (已寫入配對 QR Code，強制配對)\n",
				"  ➜  Custom URL:   %s (Included in pairing QR, pairing required)\n",
				"  ➜  カスタムURL:  %s (ペアリング QR に反映済み・ペアリング必須)\n",
				"  ➜  Özel URL:     %s (Eşleştirme QR koduna eklendi, eşleştirme zorunlu)\n",
				"  ➜  URL tùy chỉnh: %s (Đã ghi vào mã QR ghép nối, cần ghép nối)\n",
				"  ➜  사용자 URL:   %s (페어링 QR에 포함됨, 페어링 필수)\n",
				"  ➜  URL personalizada: %s (Incluída no QR de pareamento, pareamento obrigatório)\n",
				"  ➜  Свой URL:     %s (добавлен в QR-код, требуется сопряжение)\n",
				"  ➜  URL propia:   %s (incluida en el QR, requiere vinculación)\n",
				"  ➜  Eigene URL:   %s (im Kopplungs-QR enthalten, Kopplung erforderlich)\n",
				"  ➜  URL perso :   %s (Incluse dans le QR code, appairage requis)\n",
				"  ➜  URL Kustom:   %s (Disertakan dalam QR pemasangan, perlu pemasangan)\n",
				"  ➜  URL กำหนดเอง: %s (รวมอยู่ในคิวอาร์โค้ดจับคู่แล้ว ต้องจับคู่)\n",
				resolvedDDNSURL,
			))
		} else {
			fmt.Print(i18n.T14(
				"  ➜  云端穿透:   DDNS 专属域名已配置 (强制配对)\n",
				"  ➜  雲端穿透:   DDNS 專屬網域已設定 (強制配對)\n",
				"  ➜  Cloud Tunnel: DDNS domain configured (Pairing required)\n",
				"  ➜  クラウドトンネル: DDNS ドメイン設定済み (ペアリング必須)\n",
				"  ➜  Bulut Tüneli: DDNS alan adı yapılandırıldı (Eşleştirme zorunlu)\n",
				"  ➜  Cloud Tunnel: Đã cấu hình tên miền DDNS (Cần ghép nối)\n",
				"  ➜  클라우드 터널: DDNS 도메인 설정됨 (페어링 필수)\n",
				"  ➜  Túnel na nuvem: Domínio DDNS configurado (Pareamento obrigatório)\n",
				"  ➜  Облачный туннель: домен DDNS настроен (требуется сопряжение)\n",
				"  ➜  Túnel en la nube: dominio DDNS configurado (requiere vinculación)\n",
				"  ➜  Cloud-Tunnel: DDNS-Domain konfiguriert (Kopplung erforderlich)\n",
				"  ➜  Tunnel cloud : Domaine DDNS configuré (Appairage requis)\n",
				"  ➜  Terowongan Cloud: Domain DDNS dikonfigurasi (Perlu pemasangan)\n",
				"  ➜  อุโมงค์คลาวด์: ตั้งค่าโดเมน DDNS แล้ว (ต้องจับคู่)\n",
			))
		}
	}
	var secFlags []string
	if forceE2EE {
		secFlags = append(secFlags, "FORCE_E2EE")
	}
	if relayDisableWeb {
		secFlags = append(secFlags, "RELAY_DISABLE_WEB")
	}
	if strictReplay {
		secFlags = append(secFlags, "STRICT_REPLAY")
	}
	secSuffix := ""
	if len(secFlags) > 0 {
		secSuffix = " [" + strings.Join(secFlags, ", ") + "]"
	}
	if authPolicy.TrustLAN {
		fmt.Print(i18n.Sprintf14(
			"  ➜  安全策略:   局域网已信任免密放行 (可通过 mgy lan 切换策略)%s\n",
			"  ➜  安全原則:   區域網路已信任免密放行 (可透過 mgy lan 切換原則)%s\n",
			"  ➜  Security:     LAN trusted without pairing (Switch policy via mgy lan)%s\n",
			"  ➜  セキュリティ: LAN ペアリング不要で信頼中 (mgy lan で切替可能)%s\n",
			"  ➜  Güvenlik:     Yerel ağ eşleştirmesiz güvenilir (mgy lan ile değiştirin)%s\n",
			"  ➜  Bảo mật:      Tin cậy LAN không cần ghép nối (Đổi chính sách qua mgy lan)%s\n",
			"  ➜  보안 정책:    LAN 페어링 없이 신뢰됨 (mgy lan으로 변경 가능)%s\n",
			"  ➜  Segurança:    LAN confiável sem pareamento (Altere via mgy lan)%s\n",
			"  ➜  Безопасность: доверенная LAN без сопряжения (изменить: mgy lan)%s\n",
			"  ➜  Seguridad:    LAN de confianza sin vinculación (cambiar con mgy lan)%s\n",
			"  ➜  Sicherheit:   LAN vertrauenswürdig ohne Kopplung (ändern via mgy lan)%s\n",
			"  ➜  Sécurité :    LAN de confiance sans appairage (modifier via mgy lan)%s\n",
			"  ➜  Keamanan:     LAN tepercaya tanpa pemasangan (ubah lewat mgy lan)%s\n",
			"  ➜  ความปลอดภัย:  เชื่อถือ LAN โดยไม่ต้องจับคู่ (เปลี่ยนด้วย mgy lan)%s\n",
			secSuffix,
		))
	} else {
		fmt.Print(i18n.Sprintf14(
			"  ➜  安全策略:   局域网标准安全配对 (可通过 mgy lan 切换策略)%s\n",
			"  ➜  安全原則:   區域網路標準安全配對 (可透過 mgy lan 切換原則)%s\n",
			"  ➜  Security:     LAN standard pairing (Switch policy via mgy lan)%s\n",
			"  ➜  セキュリティ: LAN 標準ペアリング認証 (mgy lan で切替可能)%s\n",
			"  ➜  Güvenlik:     Yerel ağ standart eşleştirme (mgy lan ile değiştirin)%s\n",
			"  ➜  Bảo mật:      Ghép nối chuẩn LAN (Đổi chính sách qua mgy lan)%s\n",
			"  ➜  보안 정책:    LAN 표준 페어링 인증 (mgy lan으로 변경 가능)%s\n",
			"  ➜  Segurança:    Pareamento padrão na LAN (Altere via mgy lan)%s\n",
			"  ➜  Безопасность: стандартное сопряжение в LAN (изменить: mgy lan)%s\n",
			"  ➜  Seguridad:    Vinculación estándar en LAN (cambiar con mgy lan)%s\n",
			"  ➜  Sicherheit:   Standard-Kopplung im LAN (ändern via mgy lan)%s\n",
			"  ➜  Sécurité :    Appairage standard LAN (modifier via mgy lan)%s\n",
			"  ➜  Keamanan:     Pemasangan standar LAN (ubah lewat mgy lan)%s\n",
			"  ➜  ความปลอดภัย:  การจับคู่มาตรฐาน LAN (เปลี่ยนด้วย mgy lan)%s\n",
			secSuffix,
		))
	}
	fmt.Print(i18n.Sprintf14(
		"  ➜  目标实例:   %s\n",
		"  ➜  目標實例:   %s\n",
		"  ➜  Core Engine:  %s\n",
		"  ➜  接続先:       %s\n",
		"  ➜  Ana Motor:    %s\n",
		"  ➜  Core Engine:  %s\n",
		"  ➜  코어 엔진:    %s\n",
		"  ➜  Motor Core:   %s\n",
		"  ➜  Ядро:         %s\n",
		"  ➜  Motor core:   %s\n",
		"  ➜  Core Engine:  %s\n",
		"  ➜  Moteur :      %s\n",
		"  ➜  Core Engine:  %s\n",
		"  ➜  เอ็นจินหลัก:   %s\n",
		upstreamDesc,
	))
	fmt.Print(i18n.Sprintf14(
		"  ➜  远程推送:   %s\n",
		"  ➜  遠端推播:   %s\n",
		"  ➜  Remote Push:  %s\n",
		"  ➜  リモート通知: %s\n",
		"  ➜  Bildirimler:  %s\n",
		"  ➜  Đẩy từ xa:    %s\n",
		"  ➜  원격 푸시:    %s\n",
		"  ➜  Push remoto:  %s\n",
		"  ➜  Push-канал:   %s\n",
		"  ➜  Push remoto:  %s\n",
		"  ➜  Remote-Push:  %s\n",
		"  ➜  Push distant : %s\n",
		"  ➜  Push Jarak Jauh: %s\n",
		"  ➜  พุชระยะไกล:   %s\n",
		pushSummary,
	))
	fmt.Print(i18n.Sprintf14(
		"  ➜  已配设备:   %s\n",
		"  ➜  已配裝置:   %s\n",
		"  ➜  Paired:       %s\n",
		"  ➜  ペア済端末:   %s\n",
		"  ➜  Eşleştirilen: %s\n",
		"  ➜  Đã ghép nối:  %s\n",
		"  ➜  페어링 기기:  %s\n",
		"  ➜  Pareados:     %s\n",
		"  ➜  Устройства:   %s\n",
		"  ➜  Vinculados:   %s\n",
		"  ➜  Gekoppelt:    %s\n",
		"  ➜  Appairés :    %s\n",
		"  ➜  Terpasang:    %s\n",
		"  ➜  จับคู่แล้ว:    %s\n",
		deviceDesc,
	))
	if hubMgr != nil {
		hubModeLabel := i18n.T14("本机 + 局域网多机聚合", "本機 + 區域網路多機聚合", "Local + LAN Multi-Node", "ローカル + LAN マルチノード集約", "Yerel + Yerel Ağ Çoklu Düğüm", "Cục bộ + Đa máy chủ LAN", "로컬 + LAN 멀티노드", "Local + Multinó na LAN", "Локально + мультиузловой LAN", "Local + multinodo en LAN", "Lokal + LAN-Multinode", "Local + multi-nœuds LAN", "Lokal + Multinode LAN", "ในเครื่อง + หลายโหนดใน LAN")
		if hubMgr.Headless() {
			hubModeLabel = i18n.T14("无头聚合 (Headless)", "無頭聚合 (Headless)", "Headless Aggregator", "ヘッドレス集約 (Headless)", "Headless Toplayıcı", "Tổng hợp Headless", "헤드리스 집계 (Headless)", "Agregador Headless", "Агрегатор без GUI (Headless)", "Agregador headless", "Headless-Aggregator", "Agrégateur sans interface (Headless)", "Agregator Headless", "ตัวรวมแบบไร้หน้าจอ (Headless)")
		}
		fmt.Print(i18n.Sprintf14(
			"  ➜  Hub 模式:   %s (已存节点: %d | 加入码: %s)\n",
			"  ➜  Hub 模式:   %s (已存節點: %d | 加入碼: %s)\n",
			"  ➜  Hub Mode:     %s (Nodes: %d | Join Code: %s)\n",
			"  ➜  Hub モード:   %s (登録ノード: %d | 参加コード: %s)\n",
			"  ➜  Hub Modu:     %s (Düğümler: %d | Katılım Kodu: %s)\n",
			"  ➜  Chế độ Hub:   %s (Node: %d | Mã tham gia: %s)\n",
			"  ➜  Hub 모드:     %s (노드: %d | 참여 코드: %s)\n",
			"  ➜  Modo Hub:     %s (Nós: %d | Código: %s)\n",
			"  ➜  Режим Hub:    %s (Узлы: %d | Код входа: %s)\n",
			"  ➜  Modo Hub:     %s (Nodos: %d | Código: %s)\n",
			"  ➜  Hub-Modus:    %s (Knoten: %d | Beitrittscode: %s)\n",
			"  ➜  Mode Hub :    %s (Nœuds : %d | Code : %s)\n",
			"  ➜  Mode Hub:     %s (Node: %d | Kode Gabung: %s)\n",
			"  ➜  โหมด Hub:     %s (โหนด: %d | รหัสเข้าร่วม: %s)\n",
			hubModeLabel, len(hubMgr.Store().ListNodes()), hubMgr.JoinCode(),
		))
		joinTarget := lanURL
		if joinTarget == "-" {
			joinTarget = fmt.Sprintf("http://127.0.0.1:%d", *port)
		}
		fmt.Print(i18n.Sprintf14(
			"  ➜  节点接入:   mgy node -hub %s -code %s\n",
			"  ➜  節點接入:   mgy node -hub %s -code %s\n",
			"  ➜  Join Node:    mgy node -hub %s -code %s\n",
			"  ➜  ノード参加:   mgy node -hub %s -code %s\n",
			"  ➜  Düğüm Katıl:  mgy node -hub %s -code %s\n",
			"  ➜  Thêm Node:    mgy node -hub %s -code %s\n",
			"  ➜  노드 연결:    mgy node -hub %s -code %s\n",
			"  ➜  Conectar nó:  mgy node -hub %s -code %s\n",
			"  ➜  Добавить узел: mgy node -hub %s -code %s\n",
			"  ➜  Unir nodo:    mgy node -hub %s -code %s\n",
			"  ➜  Knoten verbinden: mgy node -hub %s -code %s\n",
			"  ➜  Joindre nœud : mgy node -hub %s -code %s\n",
			"  ➜  Gabung Node:  mgy node -hub %s -code %s\n",
			"  ➜  เข้าร่วมโหนด:  mgy node -hub %s -code %s\n",
			joinTarget, hubMgr.JoinCode(),
		))
		if len(startupDiscovered) > 0 {
			fmt.Print(i18n.Sprintf14(
				"  ➜  局域网发现: 扫到 %d 台待配对 mgy 设备（需 6 位确认码）:\n",
				"  ➜  區域網路探索: 找到 %d 台待配對 mgy 裝置（需 6 位確認碼）:\n",
				"  ➜  LAN Scan:     Found %d mgy host(s) awaiting pairing code:\n",
				"  ➜  LAN 検出:     ペアリング待ちの mgy ホスト %d 台を検出:\n",
				"  ➜  Yerel Ağ Tarama: Eşleştirme kodu bekleyen %d mgy ana bilgisayarı bulundu:\n",
				"  ➜  Quét LAN:     Tìm thấy %d máy chủ mgy đang chờ mã ghép nối:\n",
				"  ➜  LAN 탐색:     페어링 코드를 기다리는 mgy 호스트 %d대 발견:\n",
				"  ➜  Busca LAN:    Encontrado(s) %d host(s) mgy aguardando código de pareamento:\n",
				"  ➜  Поиск в LAN:  Найдено хостов mgy, ожидающих код сопряжения: %d:\n",
				"  ➜  Escaneo LAN:  Se encontraron %d host(s) mgy esperando código de vinculación:\n",
				"  ➜  LAN-Scan:     %d mgy-Host(s) warten auf Kopplungscode:\n",
				"  ➜  Scan LAN :    %d hôte(s) mgy en attente de code d'appairage :\n",
				"  ➜  Pindai LAN:   Ditemukan %d host mgy menunggu kode pemasangan:\n",
				"  ➜  สแกน LAN:     พบเครื่อง mgy ที่รอการจับคู่ %d เครื่อง:\n",
				len(startupDiscovered),
			))
			for _, d := range startupDiscovered {
				fmt.Printf("       • %s (%s)  [mgy hub pair %s]\n", d.Name, d.BaseURL, d.Name)
			}
		} else if !disableDiscovery {
			fmt.Print(i18n.T14(
				"  ➜  局域网发现: 暂未发现新的局域网 mgy（其他电脑运行 mgy 后可执行 mgy hub scan 或 mgy hub pair <名称/IP>）\n",
				"  ➜  區域網路探索: 暫未發現新的區域網路 mgy（其他電腦執行 mgy 後可執行 mgy hub scan 或 mgy hub pair <名稱/IP>）\n",
				"  ➜  LAN Scan:     No new LAN mgy hosts yet (run `mgy hub scan` or `mgy hub pair <name|IP>` anytime)\n",
				"  ➜  LAN 検出:     新しい LAN mgy ホストは未検出（いつでも `mgy hub scan` / `mgy hub pair <名前|IP>` を実行可能）\n",
				"  ➜  Yerel Ağ Tarama: Henüz yeni LAN mgy ana bilgisayarı bulunamadı (istediğiniz zaman `mgy hub scan` veya `mgy hub pair <ad|IP>` çalıştırın)\n",
				"  ➜  Quét LAN:     Chưa tìm thấy máy chủ mgy mới nào trên LAN (chạy `mgy hub scan` hoặc `mgy hub pair <tên|IP>` bất kỳ lúc nào)\n",
				"  ➜  LAN 탐색:     새 LAN mgy 호스트가 아직 없어요 (언제든 `mgy hub scan` 또는 `mgy hub pair <이름|IP>` 실행 가능)\n",
				"  ➜  Busca LAN:    Nenhum novo host mgy na LAN ainda (execute `mgy hub scan` ou `mgy hub pair <nome|IP>` quando quiser)\n",
				"  ➜  Поиск в LAN:  Новые хосты mgy в LAN пока не найдены (`mgy hub scan` или `mgy hub pair <имя|IP>`)\n",
				"  ➜  Escaneo LAN:  Aún no hay nuevos hosts mgy en LAN (ejecuta `mgy hub scan` o `mgy hub pair <nombre|IP>`)\n",
				"  ➜  LAN-Scan:     Noch keine neuen mgy-Hosts im LAN (`mgy hub scan` oder `mgy hub pair <Name|IP>`)\n",
				"  ➜  Scan LAN :    Aucun nouvel hôte mgy détecté (`mgy hub scan` ou `mgy hub pair <nom|IP>` à tout moment)\n",
				"  ➜  Pindai LAN:   Belum ada host mgy LAN baru (jalankan `mgy hub scan` atau `mgy hub pair <nama|IP>` kapan saja)\n",
				"  ➜  สแกน LAN:     ยังไม่พบเครื่อง mgy ใหม่ใน LAN (รัน `mgy hub scan` หรือ `mgy hub pair <ชื่อ|IP>` ได้ตลอดเวลา)\n",
			))
		}
	} else if hubCfg.Mode == modeNode && nodeAgent != nil {
		hubTarget := nodeAgent.HubURL()
		if hubTarget == "" {
			hubTarget = i18n.T14("局域网自动发现中...", "區域網路自動探索中...", "LAN Auto-Discovering...", "LAN 自動検出中...", "Yerel ağda otomatik keşfediliyor...", "Đang tự động tìm trên LAN...", "LAN 자동 탐색 중...", "Descobrindo automaticamente na LAN...", "Автопоиск в LAN...", "Autodescubrimiento en LAN...", "Automatische LAN-Erkennung...", "Découverte LAN automatique...", "Menemukan otomatis di LAN...", "กำลังค้นหาอัตโนมัติใน LAN...")
		}
		fmt.Print(i18n.Sprintf14(
			"  ➜  节点模式:   %s (%s) -> Hub: %s\n",
			"  ➜  節點模式:   %s (%s) -> Hub: %s\n",
			"  ➜  Node Mode:    %s (%s) -> Hub: %s\n",
			"  ➜  ノードモード: %s (%s) -> Hub: %s\n",
			"  ➜  Düğüm Modu:   %s (%s) -> Hub: %s\n",
			"  ➜  Chế độ Node:  %s (%s) -> Hub: %s\n",
			"  ➜  노드 모드:    %s (%s) -> Hub: %s\n",
			"  ➜  Modo Nó:      %s (%s) -> Hub: %s\n",
			"  ➜  Режим узла:   %s (%s) -> Hub: %s\n",
			"  ➜  Modo nodo:    %s (%s) -> Hub: %s\n",
			"  ➜  Knotenmodus:  %s (%s) -> Hub: %s\n",
			"  ➜  Mode Nœud :   %s (%s) -> Hub : %s\n",
			"  ➜  Mode Node:    %s (%s) -> Hub: %s\n",
			"  ➜  โหมดโหนด:     %s (%s) -> Hub: %s\n",
			nodeAgent.NodeName(), nodeAgent.NodeID(), hubTarget,
		))
	} else if nodeAgent != nil && len(nodeAgent.ListHubLinks()) > 0 {
		links := nodeAgent.ListHubLinks()
		names := make([]string, 0, len(links))
		for _, lk := range links {
			names = append(names, lk.HubName)
		}
		fmt.Print(i18n.Sprintf14(
			"  ➜  已连 Hub:   %d 个 (%s | 可用 mgy hub links 管理)\n",
			"  ➜  已連 Hub:   %d 個 (%s | 可用 mgy hub links 管理)\n",
			"  ➜  Linked Hubs:  %d (%s | manage via mgy hub links)\n",
			"  ➜  接続済 Hub:   %d 件 (%s | mgy hub links で管理)\n",
			"  ➜  Bağlı Hub:    %d (%s | mgy hub links ile yönetin)\n",
			"  ➜  Hub đã nối:   %d (%s | quản lý qua mgy hub links)\n",
			"  ➜  연결된 Hub:   %d개 (%s | mgy hub links로 관리)\n",
			"  ➜  Hubs ligados: %d (%s | gerencie com mgy hub links)\n",
			"  ➜  Подкл. Hub:   %d (%s | управление: mgy hub links)\n",
			"  ➜  Hubs unidos:  %d (%s | gestionar con mgy hub links)\n",
			"  ➜  Verbundene Hubs: %d (%s | verwalten via mgy hub links)\n",
			"  ➜  Hubs liés :   %d (%s | gérer via mgy hub links)\n",
			"  ➜  Hub Terhubung: %d (%s | kelola lewat mgy hub links)\n",
			"  ➜  Hub ที่เชื่อม: %d (%s | จัดการด้วย mgy hub links)\n",
			len(links), strings.Join(names, ", "),
		))
	}
	fmt.Println("  --------------------------------------------------")
	if cliConflictNotice != "" {
		fmt.Print(cliConflictNotice)
	}

	shouldPrintQR := false
	if qrExplicitlySet {
		shouldPrintQR = *printQR
	} else if hubCfg.Mode == modeNode {
		// LAN nodes rely on the unified Hub for mobile QR pairing.
		shouldPrintQR = false
	} else {
		// 未显式指定 -qr 时：未配对设备自动打印二维码；已有配对设备则保持界面清爽
		shouldPrintQR = deviceCount == 0
	}

	initialQRHost := qrHost
	printedInitialQR := false
	if shouldPrintQR {
		if initialSession, err := pairingMgr.GenerateSession(5 * time.Minute); err == nil {
			if qrSSL && (*port != 58900 || qrDDNSParam != "") {
				uri := auth.GenerateMultiHostPairingURI(auth.MultiHostPairingParams{
					PrimaryHost: qrHost,
					Port:        qrPort,
					Code:        initialSession.Code,
					SSL:         qrSSL,
					LANHost:     qrLANHost,
					LANPort:     *port,
					DDNSHost:    qrDDNSParam,
				})
				auth.PrintRawPairingQRCode(initialSession.Code, uri)
			} else {
				auth.PrintPairingQRCode(qrHost, qrPort, initialSession.Code, qrSSL, extraHosts...)
			}
			printedInitialQR = true
		} else {
			slog.Warn(i18n.T14(
				"⚠️  无法生成初始配对二维码",
				"⚠️  無法產生初始配對 QR Code",
				"⚠️  Failed to generate initial pairing QR code",
				"⚠️  初期ペアリング QR コードの生成に失敗しました",
				"⚠️  Başlangıç eşleştirme QR kodu oluşturulamadı",
				"⚠️  Không thể tạo mã QR ghép nối ban đầu",
				"⚠️  초기 페어링 QR 코드를 생성하지 못했습니다",
				"⚠️  Falha ao gerar o QR code inicial de pareamento",
				"⚠️  Не удалось создать начальный QR-код сопряжения",
				"⚠️  No se pudo generar el código QR inicial de vinculación",
				"⚠️  Initialer Kopplungs-QR-Code konnte nicht erstellt werden",
				"⚠️  Échec de la génération du QR code d'appairage initial",
				"⚠️  Gagal membuat kode QR pemasangan awal",
				"⚠️  สร้างคิวอาร์โค้ดจับคู่เริ่มต้นไม่สำเร็จ",
			), "err", err)
		}
	} else if deviceCount > 0 {
		fmt.Println(i18n.T14(
			"  💡 提示: 执行 `mgy pair` 可随时申请新设备配对二维码。",
			"  💡 提示: 執行 `mgy pair` 可隨時申請新裝置配對 QR Code。",
			"  💡 Tip: Run `mgy pair` anytime to request a new device pairing QR code.",
			"  💡 ヒント: いつでも `mgy pair` で新しいデバイスのペアリング QR コードを発行できます。",
			"  💡 İpucu: Yeni bir cihaz eşleştirme QR kodu oluşturmak için istediğiniz zaman `mgy pair` çalıştırabilirsiniz.",
			"  💡 Mẹo: Chạy `mgy pair` bất cứ lúc nào để tạo mã QR ghép nối thiết bị mới.",
			"  💡 팁: 언제든지 `mgy pair`를 실행해 새 기기 페어링 QR 코드를 발급할 수 있습니다.",
			"  💡 Dica: Execute `mgy pair` a qualquer momento para gerar um novo QR code de pareamento.",
			"  💡 Совет: выполните `mgy pair` в любой момент, чтобы получить QR-код сопряжения для нового устройства.",
			"  💡 Consejo: ejecuta `mgy pair` en cualquier momento para generar un nuevo código QR de vinculación.",
			"  💡 Tipp: Führe jederzeit `mgy pair` aus, um einen neuen Kopplungs-QR-Code zu erzeugen.",
			"  💡 Astuce : exécutez `mgy pair` à tout moment pour générer un nouveau QR code d'appairage.",
			"  💡 Tip: Jalankan `mgy pair` kapan saja untuk meminta kode QR pemasangan perangkat baru.",
			"  💡 เคล็ดลับ: รัน `mgy pair` ได้ทุกเมื่อเพื่อขอคิวอาร์โค้ดจับคู่อุปกรณ์ใหม่",
		))
		fmt.Println()
	}

	// Start public tunnel asynchronously after local HTTP server is already bound and serving (P1-5).
	// Supports:
	//   - Case 0 (BYO-Relay via MGY_CUSTOM_RELAY_*): connects directly to the user's self-hosted mgy-relay
	//     without contacting dispatcher.jiuge.space, touching cf_tunnel.json, or downloading cloudflared.
	//   - Case A (brand-new install or all paired devices E2EE-ready): directly uses dispatcher choice
	//     (relay_v1 E2EE pool without downloading cloudflared, with automatic Cloudflare fallback if all VPS nodes fail).
	//   - Case B (legacy non-E2EE paired devices exist): Dual-Track migration — keeps legacy Cloudflare Tunnel alive
	//     for un-upgraded Apps while spinning up parallel E2EE relay_v1 for upgraded Apps; once all devices upgrade
	//     to E2EE, automatically retires legacy Cloudflare Tunnel after a 30s drain grace window.
	if customRelayRes != nil {
		go func(res *tunnel.CFTunnelResult) {
			prov, err := tunnel.NewProviderWithOptions(watcherCtx, res, &cfCfg, tunnel.ProviderOptions{
				RelayListener: relayListener,
				LocalAddr:     localWSAddr,
			})
			if err != nil {
				if watcherCtx.Err() == nil {
					slog.Warn(i18n.T14(
						"⚠️  自建 E2EE 中继引擎准备失败",
						"⚠️  自建 E2EE 中繼引擎準備失敗",
						"⚠️  Failed to prepare self-hosted E2EE relay",
						"⚠️  自前 E2EE リレーの準備に失敗しました",
						"⚠️  Kendi barındırılan E2EE Relay hazırlanamadı",
						"⚠️  Không thể chuẩn bị E2EE Relay tự lưu trữ",
						"⚠️  자체 호스팅 E2EE Relay 준비 실패",
						"⚠️  Falha ao preparar o E2EE Relay auto-hospedado",
						"⚠️  Не удалось подготовить собственный E2EE Relay",
						"⚠️  No se pudo preparar el Relay E2EE autohospedado",
						"⚠️  Selbst gehostetes E2EE-Relay konnte nicht vorbereitet werden",
						"⚠️  Échec de la préparation du relais E2EE auto-hébergé",
						"⚠️  Gagal menyiapkan Relay E2EE mandiri",
						"⚠️  เตรียม Relay E2EE แบบโฮสต์เองไม่สำเร็จ",
					), "err", err)
				}
				return
			}
			if err := prov.Start(watcherCtx); err != nil {
				slog.Warn(i18n.T14(
					"⚠️  启动自建 E2EE 中继连接失败",
					"⚠️  啟動自建 E2EE 中繼連線失敗",
					"⚠️  Failed to start self-hosted E2EE relay",
					"⚠️  自前 E2EE リレーの開始に失敗しました",
					"⚠️  Kendi barındırılan E2EE Relay başlatılamadı",
					"⚠️  Không thể khởi động kết nối E2EE Relay tự lưu trữ",
					"⚠️  자체 호스팅 E2EE Relay 시작 실패",
					"⚠️  Falha ao iniciar o E2EE Relay auto-hospedado",
					"⚠️  Не удалось запустить собственный E2EE Relay",
					"⚠️  No se pudo iniciar el Relay E2EE autohospedado",
					"⚠️  Selbst gehostetes E2EE-Relay konnte nicht gestartet werden",
					"⚠️  Échec du démarrage du relais E2EE auto-hébergé",
					"⚠️  Gagal memulai Relay E2EE mandiri",
					"⚠️  เริ่มการเชื่อมต่อ Relay E2EE แบบโฮสต์เองไม่สำเร็จ",
				), "endpoint", res.RelayEndpoint, "err", err)
				return
			}
			cfMu.Lock()
			if watcherCtx.Err() != nil {
				cfMu.Unlock()
				prov.Stop()
				return
			}
			activeTunnel = prov
			cfMu.Unlock()
			slog.Info("✅ [BYO-Relay] 自建 E2EE 中继隧道已连接", "endpoint", res.RelayEndpoint, "url", res.URL)
		}(customRelayRes)
	} else if cfCfg.Enabled {
		hadCachedDomain := cfDomain != ""
		lanExtra := netAddrs.LANIPv4
		go func(cfgCopy config.CloudflareConfig, preloaded *tunnel.CFTunnelResult) {
			var fallbackOnce sync.Once
			var retireCFOnce sync.Once
			var liveTunnelQROnce sync.Once
			var portalAnnounceMu sync.Mutex
			announcedPortalURL := bannerShownPortalURL

			announcePortalURLIfNew := func(subdomain string) {
				if watcherCtx.Err() != nil {
					return
				}
				portalURL := tunnel.OfficialRelayPortalURL(cfgCopy.WorkerURL, subdomain)
				if portalURL == "" {
					return
				}
				portalAnnounceMu.Lock()
				if announcedPortalURL == portalURL {
					portalAnnounceMu.Unlock()
					return
				}
				announcedPortalURL = portalURL
				portalAnnounceMu.Unlock()

				unlock := auth.ConsoleLock()
				fmt.Print(i18n.Sprintf14(
					"\n  🌐 已分配专属公网子域名: %s\n     PC/手机浏览器可直接访问工作台（切节点自动跟踪，免重新配对）\n\n",
					"\n  🌐 已分配專屬公網子網域: %s\n     PC/手機瀏覽器可直接存取工作台（切節點自動追蹤，免重新配對）\n\n",
					"\n  🌐 Dedicated public subdomain ready: %s\n     Open directly in PC/Mobile browser (auto-follows node switches, no re-pairing)\n\n",
					"\n  🌐 専用公開サブドメインが準備できました: %s\n     PC/スマホブラウザでそのまま開けます（ノード切替にも自動追従、再ペアリング不要）\n\n",
					"\n  🌐 Özel genel alt alan adı hazır: %s\n     PC/Mobil tarayıcıda doğrudan açın (düğüm değişimlerini otomatik izler, yeniden eşleştirme gerekmez)\n\n",
					"\n  🌐 Tên miền phụ công khai riêng đã sẵn sàng: %s\n     Mở trực tiếp trên trình duyệt PC/di động (tự theo dõi chuyển node, không cần ghép nối lại)\n\n",
					"\n  🌐 전용 공개 서브도메인 준비 완료: %s\n     PC/모바일 브라우저에서 바로 열기 가능 (노드 전환 자동 추적, 재페어링 불필요)\n\n",
					"\n  🌐 Subdomínio público dedicado pronto: %s\n     Abra direto no navegador do PC/celular (acompanha trocas de nó automaticamente, sem reparear)\n\n",
					"\n  🌐 Выделенный публичный поддомен готов: %s\n     Откройте в браузере на ПК или телефоне (автослежение за сменой узлов, без повторного сопряжения)\n\n",
					"\n  🌐 Subdominio público dedicado listo: %s\n     Ábrelo directo en el navegador de tu computadora o celular (sigue cambios de nodo sin volver a vincular)\n\n",
					"\n  🌐 Dedizierte öffentliche Subdomain bereit: %s\n     Direkt im PC- oder Mobilbrowser öffnen (folgt Node-Wechseln automatisch, kein erneutes Koppeln)\n\n",
					"\n  🌐 Sous-domaine public dédié prêt : %s\n     Ouvrez-le dans un navigateur PC/mobile (suit les changements de nœud sans réappairage)\n\n",
					"\n  🌐 Subdomain publik khusus siap: %s\n     Buka langsung di browser PC/seluler (otomatis mengikuti pergantian node, tanpa pasang ulang)\n\n",
					"\n  🌐 ซับโดเมนสาธารณะเฉพาะพร้อมใช้งานแล้ว: %s\n     เปิดในเบราว์เซอร์ PC/มือถือได้ทันที (ติดตามการสลับโหนดอัตโนมัติ ไม่ต้องจับคู่ใหม่)\n\n",
					portalURL,
				))
				unlock()
			}

			printLiveTunnelQRIfNeeded := func(subdomain string) {
				sub := strings.TrimSpace(subdomain)
				if sub == "" || !shouldPrintQR || watcherCtx.Err() != nil {
					return
				}
				if !qrExplicitlySet && len(authStore.ListDevices()) > 0 {
					return
				}
				// If startup already printed a cloud QR pointing to this exact same live node, avoid duplicating it.
				if printedInitialQR && hadCachedDomain && strings.EqualFold(sub, strings.TrimSpace(initialQRHost)) {
					return
				}
				liveTunnelQROnce.Do(func() {
					if sess, sErr := pairingMgr.GenerateSession(5 * time.Minute); sErr == nil {
						var extras []string
						if lanExtra != "" {
							extras = append(extras, lanExtra)
						}
						auth.PrintPairingQRCode(sub, 443, sess.Code, true, extras...)
					}
				})
			}

			makeRelayOpts := func(isDualTrack bool) tunnel.ProviderOptions {
				return tunnel.ProviderOptions{
					RelayListener: relayListener,
					LocalAddr:     localWSAddr,
					RefreshFunc: func(ctx context.Context) ([]relay.NodeConfig, error) {
						if cfgCopy.WorkerURL == "" {
							return nil, fmt.Errorf("worker url empty")
						}
						fresh, err := tunnel.RegisterOrFetchTunnelWithOptions(ctx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
							ClientVersion: Version,
							Capabilities:  []string{tunnel.ModeRelayV1},
							SkipCache:     true,
						})
						if err != nil {
							return nil, err
						}
						if len(fresh.RelayNodes) > 0 {
							if !isDualTrack && cfgCopy.Token == "" {
								_ = tunnel.UpdateCachedRelayPool(nil, fresh.RelayNodes, nil)
							}
							return fresh.RelayNodes, nil
						}
						if fresh.RelayEndpoint != "" && fresh.Token != "" && fresh.URL != "" {
							healthURL := strings.Replace(fresh.RelayEndpoint, "wss://", "https://", 1)
							healthURL = strings.Replace(healthURL, "ws://", "http://", 1)
							healthURL = strings.Replace(healthURL, "/_mgy_tunnel", "/healthz", 1)
							single := []relay.NodeConfig{{
								ID: "default", Region: fresh.Region, Priority: 10,
								Endpoint: fresh.RelayEndpoint, HealthURL: healthURL,
								Subdomain: fresh.Subdomain, URL: fresh.URL, Token: fresh.Token,
							}}
							if !isDualTrack && cfgCopy.Token == "" {
								_ = tunnel.UpdateCachedRelayPool(nil, single, nil)
							}
							return single, nil
						}
						return nil, fmt.Errorf("no relay nodes returned")
					},
					OnEndpointChanged: func(node relay.NodeConfig) {
						if isDualTrack && authHandler.DualTrackRelayURL() != "" {
							authHandler.SetDualTrackRelayURL(node.URL)
						} else {
							authHandler.SetCloudEndpoint(node.URL, tunnel.ModeRelayV1)
							authHandler.SetPrimary(node.Subdomain, 443, true)
							if !isDualTrack && cfgCopy.Token == "" {
								_ = tunnel.UpdateCachedRelayPool(&node, nil, nil)
							}
						}
					},
					OnConnected: func(node relay.NodeConfig) {
						if isDualTrack && authHandler.DualTrackRelayURL() != "" {
							authHandler.SetDualTrackRelayURL(node.URL)
						} else {
							// Tear down any active Cloudflare fallback tunnel once the primary E2EE relay pool recovers.
							cfMu.Lock()
							var staleCF tunnel.Provider
							if secondaryTunnel != nil && secondaryTunnel.Mode() == tunnel.ModeCloudflare {
								staleCF = secondaryTunnel
								secondaryTunnel = nil
							}
							cfMu.Unlock()
							if staleCF != nil {
								staleCF.Stop()
								slog.Info("✅ [RelayPool] 主 E2EE 中继节点池已恢复，已自动关闭 Cloudflare 兜底隧道")
							}
							authHandler.SetCloudEndpoint(node.URL, tunnel.ModeRelayV1)
							authHandler.SetPrimary(node.Subdomain, 443, true)
							if !isDualTrack && cfgCopy.Token == "" {
								_ = tunnel.UpdateCachedRelayPool(&node, nil, nil)
							}
							if portalURL := tunnel.OfficialRelayPortalURL(cfgCopy.WorkerURL, node.Subdomain); portalURL != "" {
								slog.Info("🌐 [RelayPool] E2EE 专属多池已连接", "node", node.ID, "portal_url", portalURL)
							}
							announcePortalURLIfNew(node.Subdomain)
							printLiveTunnelQRIfNeeded(node.Subdomain)
						}
					},
					OnAllFailed: func() {
						// Once running on the multi-VPS E2EE relay pool (which includes Cloudflare-proxied
						// E2EE fallback nodes), stay in relay_v1 and never re-provision Cloudflare Tunnels
						// unless explicitly opted-in via MGY_ALLOW_CF_FALLBACK=1.
						allowCFFallback := strings.EqualFold(strings.TrimSpace(os.Getenv("MGY_ALLOW_CF_FALLBACK")), "1") ||
							strings.EqualFold(strings.TrimSpace(os.Getenv("MGY_ALLOW_CF_FALLBACK")), "true")
						if !allowCFFallback || isDualTrack || cfgCopy.Token != "" || cfgCopy.WorkerURL == "" {
							slog.Warn("⚠️  [RelayPool] 当前所有中继节点暂时不可达，将持续自动退避重连 E2EE 节点池（不再回退 Cloudflare Tunnel）")
							return
						}
						fallbackOnce.Do(func() {
							slog.Warn("⚠️  [RelayPool] 所有中继节点持续不可用，正在自动回退至 Cloudflare 兜底隧道...")
							fbRes, fbErr := tunnel.RegisterOrFetchTunnelWithOptions(watcherCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
								ClientVersion: Version,
								Capabilities:  []string{tunnel.ModeCloudflare},
								SkipCache:     true,
							})
							if fbErr != nil || fbRes == nil || watcherCtx.Err() != nil {
								slog.Warn("⚠️  [Fallback] Cloudflare 兜底隧道注册失败", "err", fbErr)
								return
							}
							if fbRes.EffectiveMode() != tunnel.ModeCloudflare {
								slog.Warn("⚠️  [Fallback] 调度器返回的模式不是 cloudflare，拒绝构造兜底隧道", "mode", fbRes.EffectiveMode())
								return
							}
							fbProv, pErr := tunnel.NewProvider(watcherCtx, fbRes, &cfgCopy)
							if pErr != nil {
								slog.Warn("⚠️  [Fallback] Cloudflare 兜底隧道初始化失败", "err", pErr)
								return
							}
							if sErr := fbProv.Start(watcherCtx); sErr != nil {
								slog.Warn("⚠️  [Fallback] Cloudflare 兜底隧道启动失败", "err", sErr)
								return
							}
							cfMu.Lock()
							if watcherCtx.Err() != nil {
								cfMu.Unlock()
								fbProv.Stop()
								return
							}
							if secondaryTunnel != nil {
								secondaryTunnel.Stop()
							}
							secondaryTunnel = fbProv
							cfMu.Unlock()
							authHandler.SetCloudEndpoint(fbProv.PublicURL(), tunnel.ModeCloudflare)
							authHandler.SetPrimary(fbProv.Subdomain(), 443, true)
							slog.Info("✅ [Fallback] Cloudflare 兜底隧道已自动激活", "url", fbProv.PublicURL())
							printLiveTunnelQRIfNeeded(fbProv.Subdomain())
						})
					},
				}
			}

			hasLegacy := authStore.HasLegacyNonE2EEDevices()
			cfRes := preloaded
			if hasLegacy {
				// Case B: Dual-Track migration — keep existing legacy Cloudflare Tunnel running for un-upgraded
				// native mobile apps. If the dispatcher has sunset new CF tunnel provisioning (e.g. HTTP 410),
				// gracefully fall through to pure E2EE relay_v1 instead of leaving the gateway offline.
				if cfRes == nil {
					var err error
					cfRes, err = tunnel.RegisterOrFetchTunnelWithOptions(watcherCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
						ClientVersion: Version,
						Capabilities:  []string{tunnel.ModeCloudflare},
					})
					if err != nil {
						if watcherCtx.Err() == nil {
							slog.Warn("⚠️  [DualTrack] 旧版 Cloudflare 隧道不可用（可能已停发新隧道），自动切换至纯 E2EE 中继节点池", "err", err)
						}
						hasLegacy = false
						cfRes = nil
					}
				}
			}
			if !hasLegacy {
				// Case A: Pure modern startup (brand-new install, all mobile devices E2EE-ready, or CF sunset fallback).
				if cfRes == nil {
					var err error
					cfRes, err = tunnel.RegisterOrFetchTunnel(watcherCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode)
					if err != nil {
						if watcherCtx.Err() == nil {
							slog.Warn(i18n.T14(
								"⚠️  云端隧道注册失败",
								"⚠️  雲端通道註冊失敗",
								"⚠️  Cloud tunnel registration failed",
								"⚠️  クラウドトンネルの登録に失敗しました",
								"⚠️  Bulut tüneli kaydı başarısız",
								"⚠️  Đăng ký đường hầm đám mây thất bại",
								"⚠️  클라우드 터널 등록 실패",
								"⚠️  Falha no registro do túnel na nuvem",
								"⚠️  Не удалось зарегистрировать облачный туннель",
								"⚠️  Falló el registro del túnel en la nube",
								"⚠️  Cloud-Tunnel-Registrierung fehlgeschlagen",
								"⚠️  Échec de l'enregistrement du tunnel cloud",
								"⚠️  Pendaftaran terowongan cloud gagal",
								"⚠️  ลงทะเบียนอุโมงค์คลาวด์ไม่สำเร็จ",
							), "err", err)
						}
						return
					}
				} else if cfRes.EffectiveMode() == tunnel.ModeRelayV1 && cfgCopy.Token == "" && cfgCopy.WorkerURL != "" {
					// Refresh RELAY_POOL dynamically on boot so newly added VPS nodes take effect immediately.
					refreshCtx, cancelRefresh := context.WithTimeout(watcherCtx, 6*time.Second)
					freshRes, rErr := tunnel.RegisterOrFetchTunnelWithOptions(refreshCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
						ClientVersion: Version,
						Capabilities:  tunnel.SupportedCapabilities(),
						SkipCache:     true,
					})
					cancelRefresh()
					if rErr == nil && freshRes != nil && freshRes.EffectiveMode() == tunnel.ModeRelayV1 {
						cfRes = freshRes
					}
				} else if cfRes.EffectiveMode() == tunnel.ModeCloudflare && cfgCopy.Token == "" && cfgCopy.WorkerURL != "" {
					// All active mobile devices are already E2EE-ready, but local cf_tunnel.json still caches a legacy CF tunnel:
					// proactively upgrade to the E2EE relay pool (2 quick attempts before falling back to cached CF).
					for attempt := 0; attempt < 2 && watcherCtx.Err() == nil; attempt++ {
						refreshCtx, cancelRefresh := context.WithTimeout(watcherCtx, 8*time.Second)
						freshRes, rErr := tunnel.RegisterOrFetchTunnelWithOptions(refreshCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
							ClientVersion: Version,
							Capabilities:  tunnel.SupportedCapabilities(),
							SkipCache:     true,
						})
						cancelRefresh()
						if rErr == nil && freshRes != nil && freshRes.EffectiveMode() == tunnel.ModeRelayV1 {
							_ = tunnel.InvalidateTunnelCache()
							cfRes = freshRes
							break
						}
						if attempt == 0 {
							select {
							case <-watcherCtx.Done():
							case <-time.After(3 * time.Second):
							}
						}
					}
				}
			}

			if cfRes == nil || watcherCtx.Err() != nil {
				return
			}

			prov, err := tunnel.NewProviderWithOptions(watcherCtx, cfRes, &cfgCopy, makeRelayOpts(false))
			if err != nil {
				if watcherCtx.Err() == nil {
					slog.Warn(i18n.T14(
						"⚠️  穿透引擎准备失败",
						"⚠️  穿透引擎準備失敗",
						"⚠️  Failed to prepare tunnel engine",
						"⚠️  トンネルエンジンの準備に失敗しました",
						"⚠️  Tünel motoru hazırlanamadı",
						"⚠️  Không thể chuẩn bị engine đường hầm",
						"⚠️  터널 엔진 준비 실패",
						"⚠️  Falha ao preparar o motor de túnel",
						"⚠️  Не удалось подготовить движок туннеля",
						"⚠️  No se pudo preparar el motor de túnel",
						"⚠️  Tunnel-Engine konnte nicht vorbereitet werden",
						"⚠️  Échec de la préparation du moteur de tunnel",
						"⚠️  Gagal menyiapkan mesin terowongan",
						"⚠️  เตรียมเอ็นจินอุโมงค์ไม่สำเร็จ",
					), "mode", cfRes.EffectiveMode(), "err", err)
				}
				return
			}
			if err := prov.Start(watcherCtx); err != nil {
				slog.Warn(i18n.T14(
					"⚠️  启动公网穿透隧道失败",
					"⚠️  啟動公網穿透通道失敗",
					"⚠️  Failed to start public tunnel",
					"⚠️  公開トンネルの起動に失敗しました",
					"⚠️  Genel tünel başlatılamadı",
					"⚠️  Không thể khởi động đường hầm công khai",
					"⚠️  공개 터널 시작 실패",
					"⚠️  Falha ao iniciar o túnel público",
					"⚠️  Не удалось запустить публичный туннель",
					"⚠️  No se pudo iniciar el túnel público",
					"⚠️  Öffentlicher Tunnel konnte nicht gestartet werden",
					"⚠️  Échec du démarrage du tunnel public",
					"⚠️  Gagal memulai terowongan publik",
					"⚠️  เริ่มอุโมงค์สาธารณะไม่สำเร็จ",
				), "mode", prov.Mode(), "err", err)
				return
			}
			cfMu.Lock()
			if watcherCtx.Err() != nil {
				cfMu.Unlock()
				prov.Stop()
				return
			}
			activeTunnel = prov
			cfMu.Unlock()

			if pubURL := strings.TrimSpace(prov.PublicURL()); pubURL != "" {
				if sub := strings.TrimSpace(prov.Subdomain()); sub != "" {
					pubPort := 443
					if parsedPub, pErr := url.Parse(pubURL); pErr == nil && parsedPub.Port() != "" {
						if pNum, convErr := strconv.Atoi(parsedPub.Port()); convErr == nil && pNum > 0 {
							pubPort = pNum
						}
					}
					authHandler.SetCloudEndpoint(pubURL, prov.Mode())
					authHandler.SetPrimary(sub, pubPort, true)
				}
			}
			if poolProv, ok := prov.(*relay.PoolProvider); ok && cfgCopy.Token == "" {
				activeNode := poolProv.ActiveNode()
				_ = tunnel.UpdateCachedRelayPool(&activeNode, cfRes.RelayNodes, cfRes)
			}
			// For relay_v1, defer QR re-print until OnConnected fires so the scanned node actually has a live tunnel.
			if prov.Mode() != tunnel.ModeRelayV1 {
				printLiveTunnelQRIfNeeded(prov.Subdomain())
			}

			// If a transient boot-time network failure forced an E2EE-ready gateway to start with cached CF,
			// retry migrating to the E2EE relay pool in the background so legacy cloudflared retires without restart.
			if !hasLegacy && prov.Mode() == tunnel.ModeCloudflare && cfgCopy.Token == "" && cfgCopy.WorkerURL != "" {
				go func(oldCF tunnel.Provider) {
					backoffs := []time.Duration{30 * time.Second, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute}
					for attempt := 0; watcherCtx.Err() == nil; attempt++ {
						wait := backoffs[len(backoffs)-1]
						if attempt < len(backoffs) {
							wait = backoffs[attempt]
						}
						timer := time.NewTimer(wait)
						select {
						case <-watcherCtx.Done():
							timer.Stop()
							return
						case <-timer.C:
						}
						if authStore.HasLegacyNonE2EEDevices() || watcherCtx.Err() != nil {
							continue
						}
						refreshCtx, cancelRefresh := context.WithTimeout(watcherCtx, 10*time.Second)
						freshRes, rErr := tunnel.RegisterOrFetchTunnelWithOptions(refreshCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
							ClientVersion: Version,
							Capabilities:  tunnel.SupportedCapabilities(),
							SkipCache:     true,
						})
						cancelRefresh()
						if rErr != nil || freshRes == nil || freshRes.EffectiveMode() != tunnel.ModeRelayV1 {
							continue
						}
						relayProv, pErr := tunnel.NewProviderWithOptions(watcherCtx, freshRes, &cfgCopy, makeRelayOpts(false))
						if pErr != nil {
							continue
						}
						if sErr := relayProv.Start(watcherCtx); sErr != nil {
							continue
						}
						cfMu.Lock()
						if watcherCtx.Err() != nil || activeTunnel != oldCF {
							cfMu.Unlock()
							relayProv.Stop()
							return
						}
						activeTunnel = relayProv
						cfMu.Unlock()

						authHandler.SetCloudEndpoint(relayProv.PublicURL(), tunnel.ModeRelayV1)
						authHandler.SetPrimary(relayProv.Subdomain(), 443, true)
						_ = tunnel.InvalidateTunnelCache()
						if poolProv, ok := relayProv.(*relay.PoolProvider); ok {
							activeNode := poolProv.ActiveNode()
							_ = tunnel.UpdateCachedRelayPool(&activeNode, freshRes.RelayNodes, freshRes)
						}
						announcePortalURLIfNew(relayProv.Subdomain())
						slog.Info("✅ [RelayPool] 后台重试成功：已从缓存 Cloudflare Tunnel 自动迁移至 E2EE 中继节点池", "url", relayProv.PublicURL())

						drain := time.NewTimer(15 * time.Second)
						select {
						case <-watcherCtx.Done():
							drain.Stop()
						case <-drain.C:
						}
						oldCF.Stop()
						return
					}
				}(prov)
			}

			// Dual-Track Step 2: While legacy Cloudflare Tunnel serves older Apps, attempt to launch parallel
			// E2EE relay_v1 pool so upgraded Apps silently switch over without re-scanning QR codes.
			if hasLegacy && prov.Mode() == tunnel.ModeCloudflare && cfgCopy.Token == "" && cfgCopy.WorkerURL != "" && authHandler.E2EEIdentity() != nil {
				var relayRes *tunnel.CFTunnelResult
				var rErr error
				for attempt := 0; attempt < 3 && watcherCtx.Err() == nil; attempt++ {
					relayRes, rErr = tunnel.RegisterOrFetchTunnelWithOptions(watcherCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
						ClientVersion: Version,
						Capabilities:  []string{tunnel.ModeRelayV1},
						SkipCache:     true,
					})
					if rErr == nil && relayRes != nil && relayRes.EffectiveMode() == tunnel.ModeRelayV1 {
						break
					}
					if attempt < 2 {
						select {
						case <-watcherCtx.Done():
						case <-time.After(2 * time.Second):
						}
					}
				}
				if rErr != nil {
					slog.Warn("⚠️  [DualTrack] 获取并行 E2EE 中继节点池失败，暂保持 Cloudflare 隧道", "err", rErr)
				} else if relayRes != nil && relayRes.EffectiveMode() == tunnel.ModeRelayV1 && watcherCtx.Err() == nil {
					relayProv, pErr := tunnel.NewProviderWithOptions(watcherCtx, relayRes, &cfgCopy, makeRelayOpts(true))
					if pErr != nil {
						slog.Warn("⚠️  [DualTrack] 初始化并行 E2EE 中继引擎失败", "err", pErr)
					} else if sErr := relayProv.Start(watcherCtx); sErr != nil {
						slog.Warn("⚠️  [DualTrack] 启动并行 E2EE 中继隧道失败", "err", sErr)
					} else {
						cfMu.Lock()
						if watcherCtx.Err() != nil {
							cfMu.Unlock()
							relayProv.Stop()
							return
						}
						secondaryTunnel = relayProv
						cfMu.Unlock()

						authHandler.SetDualTrackRelayURL(relayProv.PublicURL())
						slog.Info("🚀 [DualTrack] 并行 E2EE 中继通道已就绪，旧版 App 继续走 Cloudflare，新版 App 自动无感切换",
							"relay_url", relayProv.PublicURL())
						announcePortalURLIfNew(relayProv.Subdomain())

						triggerRetireCF := func(reason string) {
							retireCFOnce.Do(func() {
								go func() {
									timer := time.NewTimer(30 * time.Second)
									defer timer.Stop()
									select {
									case <-watcherCtx.Done():
										return
									case <-timer.C:
									}
									if authStore.HasLegacyNonE2EEDevices() || watcherCtx.Err() != nil {
										return
									}
									cfMu.Lock()
									oldCF := activeTunnel
									newPrimary := secondaryTunnel
									if newPrimary != nil && newPrimary.Mode() == tunnel.ModeRelayV1 {
										activeTunnel = newPrimary
										secondaryTunnel = nil
									} else {
										oldCF = nil
									}
									cfMu.Unlock()
									if newPrimary != nil && oldCF != nil {
										authHandler.SetCloudEndpoint(newPrimary.PublicURL(), tunnel.ModeRelayV1)
										authHandler.SetPrimary(newPrimary.Subdomain(), 443, true)
										authHandler.SetDualTrackRelayURL("")
										oldCF.Stop()
										_ = tunnel.InvalidateTunnelCache()
										if poolProv, ok := newPrimary.(*relay.PoolProvider); ok && cfgCopy.Token == "" {
											activeNode := poolProv.ActiveNode()
											_ = tunnel.UpdateCachedRelayPool(&activeNode, relayRes.RelayNodes, relayRes)
										}
										slog.Info("✅ [DualTrack] 已平滑退役旧版 Cloudflare Tunnel，全面切换至 E2EE 中继节点池", "reason", reason)
									}
								}()
							})
						}

						authHandler.SetOnDeviceE2EEUpgraded(func(allUpgraded bool) {
							if !allUpgraded {
								return
							}
							triggerRetireCF("all_devices_e2ee_upgraded")
						})

						// Periodically check whether remaining legacy devices aged past LegacyNonE2EEActiveWindow
						// so long-running gateways also retire legacy Cloudflare Tunnels automatically without restart.
						go func() {
							ticker := time.NewTicker(6 * time.Hour)
							defer ticker.Stop()
							for {
								select {
								case <-watcherCtx.Done():
									return
								case <-ticker.C:
									if !authStore.HasLegacyNonE2EEDevices() {
										triggerRetireCF("legacy_devices_inactive_expired")
										return
									}
								}
							}
						}()
					}
				}
			}
		}(cfCfg, cachedCFRes)
	}

	// Non-blocking background check for newer gateway releases (rate-limited to once per 12h)
	updater.StartBackgroundUpdateCheck(watcherCtx, Version)

	var restartBinaryPath string
	select {
	case <-stopCh:
		slog.Info(i18n.T14(
			"🛑 网关正在安全停止...",
			"🛑 閘道正在安全停止...",
			"🛑 Gateway is gracefully shutting down...",
			"🛑 ゲートウェイを安全に停止しています...",
			"🛑 Gateway güvenli şekilde durduruluyor...",
			"🛑 Gateway đang dừng an toàn...",
			"🛑 게이트웨이를 안전하게 종료하는 중...",
			"🛑 Encerrando o Gateway com segurança...",
			"🛑 Шлюз корректно останавливается...",
			"🛑 El Gateway se está deteniendo de forma segura...",
			"🛑 Gateway wird sauber heruntergefahren...",
			"🛑 Arrêt progressif de la passerelle en cours...",
			"🛑 Menghentikan Gateway dengan aman...",
			"🛑 กำลังปิดเกตเวย์อย่างปลอดภัย...",
		))
	case <-adminStopCh:
		slog.Info(i18n.T14(
			"🛑 收到本机停止指令，网关正在安全停止...",
			"🛑 收到本機停止指令，閘道正在安全停止...",
			"🛑 Received local stop command, gracefully shutting down...",
			"🛑 ローカル停止要求を受信しました。ゲートウェイを安全に停止しています...",
			"🛑 Yerel durdurma komutu alındı, Gateway güvenli şekilde durduruluyor...",
			"🛑 Đã nhận lệnh dừng cục bộ, Gateway đang dừng an toàn...",
			"🛑 로컬 중지 명령을 수신하여 게이트웨이를 안전하게 종료하는 중...",
			"🛑 Comando local de parada recebido, encerrando o Gateway com segurança...",
			"🛑 Получена локальная команда остановки, шлюз корректно завершается...",
			"🛑 Comando local de parada recibido, deteniendo el Gateway de forma segura...",
			"🛑 Lokaler Stoppbefehl empfangen, Gateway wird sauber beendet...",
			"🛑 Commande d'arrêt local reçue, arrêt progressif de la passerelle...",
			"🛑 Perintah berhenti lokal diterima, menghentikan Gateway dengan aman...",
			"🛑 ได้รับคำสั่งหยุดจากเครื่องแล้ว กำลังปิดเกตเวย์อย่างปลอดภัย...",
		))
	case restartBinaryPath = <-restartCh:
		slog.Info(i18n.T14(
			"🔄 mgy 网关更新完成，正在优雅重启以加载新版本...",
			"🔄 mgy 閘道更新完成，正在優雅重啟以載入新版本...",
			"🔄 mgy gateway updated, gracefully restarting to load the new version...",
			"🔄 mgy ゲートウェイを更新しました。新バージョンを読み込むため再起動しています...",
			"🔄 mgy Gateway güncellendi, yeni sürümü yüklemek için yeniden başlatılıyor...",
			"🔄 Đã cập nhật mgy Gateway, đang khởi động lại an toàn để tải phiên bản mới...",
			"🔄 mgy 게이트웨이 업데이트 완료, 새 버전 로드를 위해 안전하게 재시작하는 중...",
			"🔄 Gateway mgy atualizado, reiniciando com segurança para carregar a nova versão...",
			"🔄 Шлюз mgy обновлён, плавный перезапуск для загрузки новой версии...",
			"🔄 Gateway mgy actualizado, reiniciando de forma segura para cargar la nueva versión...",
			"🔄 mgy-Gateway aktualisiert, starte sauber neu, um die neue Version zu laden...",
			"🔄 Passerelle mgy mise à jour, redémarrage en cours pour charger la nouvelle version...",
			"🔄 Gateway mgy diperbarui, memulai ulang dengan aman untuk memuat versi baru...",
			"🔄 อัปเดตเกตเวย์ mgy เสร็จสิ้น กำลังรีสตาร์ทอย่างนุ่มนวลเพื่อโหลดเวอร์ชันใหม่...",
		), "binary", restartBinaryPath)
	}

	// 1. Stop background watchers, inspector polling, and managed CLI subprocess first
	cancelWatcher()
	if hubMgr != nil {
		hubMgr.Stop()
	}
	insp.Stop()
	if cliSup != nil {
		cliSup.Stop()
	}
	stopCFTunnel()

	// 2. Gracefully close all tracked WebSocket connections so server.Shutdown can drain
	p.Shutdown()

	// 3. Shutdown HTTP servers with 10s timeout (hijacked WS conns already closed)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = relayServer.Shutdown(ctx)
	if innerWSServer != nil {
		_ = innerWSServer.Shutdown(ctx)
	}
	if tlsServer != nil {
		if err := tlsServer.Shutdown(ctx); err != nil {
			slog.Warn("Native TLS server shutdown error", "err", err)
		}
	}
	if err := server.Shutdown(ctx); err != nil {
		slog.Warn("Server shutdown error", "err", err)
	}
	// Note: runtime metadata removal and instLock.Release() run in the outermost defer registered
	// at the top of runGatewayServerOnce — strictly AFTER deferred authStore/cacheAuditor/listener
	// cleanup completes and strictly BEFORE runGatewayServerWithMode invokes performSelfRestart.
	slog.Info(i18n.T14(
		"✅ 网关已完全退出。",
		"✅ 閘道已完全退出。",
		"✅ Gateway stopped cleanly.",
		"✅ ゲートウェイを正常に終了しました。",
		"✅ Gateway güvenli şekilde durduruldu.",
		"✅ Gateway đã dừng hoàn toàn.",
		"✅ 게이트웨이가 정상적으로 종료되었습니다.",
		"✅ Gateway encerrado com sucesso.",
		"✅ Шлюз корректно остановлен.",
		"✅ Gateway detenido correctamente.",
		"✅ Gateway sauber beendet.",
		"✅ Passerelle arrêtée proprement.",
		"✅ Gateway berhenti dengan bersih.",
		"✅ หยุดเกตเวย์เรียบร้อยแล้ว",
	))
	return restartBinaryPath
}

func formatPIDList(pids []int) string {
	if len(pids) == 0 {
		return ""
	}
	parts := make([]string, 0, len(pids))
	for _, pid := range pids {
		if pid > 0 {
			parts = append(parts, strconv.Itoa(pid))
		}
	}
	return strings.Join(parts, ", ")
}

func mergeExternalConflictPIDs(cur *inspector.InstanceInfo, cliStatus *inspector.CLISupervisorStatus, extra []int) []int {
	seen := make(map[int]struct{})
	excludePID := 0
	if cur != nil && cur.IsHealthy && cur.PID > 0 {
		excludePID = cur.PID
	}
	managedPID := 0
	if cliStatus != nil && cliStatus.PID > 0 {
		managedPID = cliStatus.PID
	}
	addAll := func(in []int) {
		for _, pid := range in {
			if pid <= 0 || pid == excludePID || pid == managedPID {
				continue
			}
			seen[pid] = struct{}{}
		}
	}
	if cliStatus != nil {
		addAll(cliStatus.ExternalConflictPIDs)
	}
	addAll(extra)
	if len(seen) == 0 {
		return nil
	}
	out := make([]int, 0, len(seen))
	for pid := range seen {
		out = append(out, pid)
	}
	sort.Ints(out)
	return out
}

func formatUpstreamBannerDesc(headless bool, cur *inspector.InstanceInfo, reason string, cliStatus *inspector.CLISupervisorStatus) string {
	if headless {
		return i18n.T14(
			"无头 Hub 模式 (仅聚合局域网节点)",
			"無頭 Hub 模式 (僅聚合區域網路節點)",
			"Headless Hub mode (LAN nodes only)",
			"ヘッドレス Hub モード (LAN ノードのみ集約)",
			"Headless Hub modu (yalnızca yerel ağ düğümleri)",
			"Chế độ Hub không giao diện (chỉ tổng hợp node LAN)",
			"헤드리스 Hub 모드 (LAN 노드만 집계)",
			"Modo Hub headless (apenas nós LAN)",
			"Режим Headless Hub (только локальные узлы)",
			"Modo Hub headless (solo nodos LAN)",
			"Headless-Hub-Modus (nur LAN-Nodes)",
			"Mode Hub sans interface (nœuds LAN uniquement)",
			"Mode Hub headless (khusus node LAN)",
			"โหมด Hub ไร้หน้าจอ (รวมเฉพาะโหนดใน LAN)",
		)
	}
	if cur != nil && cur.IsHealthy {
		if cliStatus != nil && cliStatus.PID > 0 && cur.PID == cliStatus.PID {
			if conflictPIDs := mergeExternalConflictPIDs(cur, cliStatus, nil); len(conflictPIDs) > 0 {
				return i18n.Sprintf14(
					"已连接 (PID %d, 端口 %d, 托管 CLI | ⚠️ 外部存在无 Token agy PID %s，双进程可能分脑)",
					"已連線 (PID %d, 連接埠 %d, 託管 CLI | ⚠️ 外部存在無 Token agy PID %s，雙行程可能分腦)",
					"Connected (PID %d, Port %d, Managed CLI | ⚠️ external agy PID %s missing --csrf_token; split-brain risk)",
					"接続済み (PID %d, ポート %d, 管理 CLI | ⚠️ 外部に Token なし agy PID %s が存在・二重起動の競合リスク)",
					"Bağlandı (PID %d, Port %d, Yönetilen CLI | ⚠️ harici --csrf_token'siz agy PID %s var; çift süreç riski)",
					"Đã kết nối (PID %d, Cổng %d, CLI được quản lý | ⚠️ có agy ngoài PID %s thiếu --csrf_token; nguy cơ tách trạng thái)",
					"연결됨 (PID %d, 포트 %d, 관리 CLI | ⚠️ 외부 --csrf_token 없는 agy PID %s 감지; 이중 프로세스 충돌 위험)",
					"Conectado (PID %d, Porta %d, CLI gerenciado | ⚠️ agy externo PID %s sem --csrf_token; risco de dessincronização)",
					"Подключено (PID %d, порт %d, управляемый CLI | ⚠️ внешний agy PID %s без --csrf_token; риск рассинхронизации)",
					"Conectado (PID %d, puerto %d, CLI gestionado | ⚠️ agy externo PID %s sin --csrf_token; riesgo de desincronización)",
					"Verbunden (PID %d, Port %d, verwaltete CLI | ⚠️ externes agy PID %s ohne --csrf_token; Split-Brain-Risiko)",
					"Connecté (PID %d, port %d, CLI géré | ⚠️ agy externe PID %s sans --csrf_token ; risque de désynchronisation)",
					"Terhubung (PID %d, Port %d, CLI Terkelola | ⚠️ agy eksternal PID %s tanpa --csrf_token; risiko split-brain)",
					"เชื่อมต่อแล้ว (PID %d, พอร์ต %d, CLI ที่ดูแลอยู่ | ⚠️ พบ agy ภายนอก PID %s ไม่มี --csrf_token เสี่ยงสถานะขัดแย้ง)",
					cur.PID, cur.Port, formatPIDList(conflictPIDs),
				)
			}
			return i18n.Sprintf14(
				"已连接 (PID %d, 端口 %d, 托管 CLI)",
				"已連線 (PID %d, 連接埠 %d, 託管 CLI)",
				"Connected (PID %d, Port %d, Managed CLI)",
				"接続済み (PID %d, ポート %d, 管理 CLI)",
				"Bağlandı (PID %d, Port %d, Yönetilen CLI)",
				"Đã kết nối (PID %d, Cổng %d, CLI được quản lý)",
				"연결됨 (PID %d, 포트 %d, 관리 CLI)",
				"Conectado (PID %d, Porta %d, CLI gerenciado)",
				"Подключено (PID %d, порт %d, управляемый CLI)",
				"Conectado (PID %d, puerto %d, CLI gestionado)",
				"Verbunden (PID %d, Port %d, verwaltete CLI)",
				"Connecté (PID %d, port %d, CLI géré)",
				"Terhubung (PID %d, Port %d, CLI Terkelola)",
				"เชื่อมต่อแล้ว (PID %d, พอร์ต %d, CLI ที่ดูแลอยู่)",
				cur.PID, cur.Port,
			)
		}
		return i18n.Sprintf14(
			"已连接 (PID %d, 端口 %d)",
			"已連線 (PID %d, 連接埠 %d)",
			"Connected (PID %d, Port %d)",
			"接続済み (PID %d, ポート %d)",
			"Bağlandı (PID %d, Port %d)",
			"Đã kết nối (PID %d, Cổng %d)",
			"연결됨 (PID %d, 포트 %d)",
			"Conectado (PID %d, Porta %d)",
			"Подключено (PID %d, порт %d)",
			"Conectado (PID %d, puerto %d)",
			"Verbunden (PID %d, Port %d)",
			"Connecté (PID %d, port %d)",
			"Terhubung (PID %d, Port %d)",
			"เชื่อมต่อแล้ว (PID %d, พอร์ต %d)",
			cur.PID, cur.Port,
		)
	}
	if cliStatus != nil {
		switch cliStatus.State {
		case inspector.CLISupervisorBinaryMissing:
			return i18n.T14(
				"未找到 agy CLI（请先安装 agy 或在 .env 中设置 MGY_CLI_BINARY）",
				"未找到 agy CLI（請先安裝 agy 或在 .env 中設定 MGY_CLI_BINARY）",
				"agy CLI not found (install agy or set MGY_CLI_BINARY in .env)",
				"agy CLI が見つかりません（agy をインストールするか .env に MGY_CLI_BINARY を設定してください）",
				"agy CLI bulunamadı (agy'yi kurun veya .env içinde MGY_CLI_BINARY ayarlayın)",
				"Không tìm thấy agy CLI (hãy cài đặt agy hoặc đặt MGY_CLI_BINARY trong .env)",
				"agy CLI를 찾을 수 없습니다 (agy를 설치하거나 .env에 MGY_CLI_BINARY를 설정하세요)",
				"agy CLI não encontrado (instale o agy ou defina MGY_CLI_BINARY no .env)",
				"agy CLI не найден (установите agy или задайте MGY_CLI_BINARY в .env)",
				"No se encontró agy CLI (instala agy o define MGY_CLI_BINARY en .env)",
				"agy CLI nicht gefunden (installiere agy oder setze MGY_CLI_BINARY in .env)",
				"agy CLI introuvable (installez agy ou définissez MGY_CLI_BINARY dans .env)",
				"agy CLI tidak ditemukan (pasang agy atau atur MGY_CLI_BINARY di .env)",
				"ไม่พบ agy CLI (กรุณาติดตั้ง agy หรือกำหนด MGY_CLI_BINARY ใน .env)",
			)
		case inspector.CLISupervisorStarting, inspector.CLISupervisorRunning:
			if conflictPIDs := mergeExternalConflictPIDs(cur, cliStatus, nil); len(conflictPIDs) > 0 {
				return i18n.Sprintf14(
					"托管 Antigravity CLI (agy) 启动连接中... (⚠️ 检测到外部无 Token agy PID %s，双进程可能分脑)",
					"託管 Antigravity CLI (agy) 啟動連線中... (⚠️ 偵測到外部無 Token agy PID %s，雙行程可能分腦)",
					"Managed Antigravity CLI (agy) starting... (⚠️ external agy PID %s missing --csrf_token; split-brain risk)",
					"管理 Antigravity CLI (agy) を起動中... (⚠️ 外部に Token なし agy PID %s を検出・二重起動リスク)",
					"Yönetilen Antigravity CLI (agy) başlatılıyor... (⚠️ harici --csrf_token'siz agy PID %s algılandı; çift süreç riski)",
					"Đang khởi động Antigravity CLI (agy) được quản lý... (⚠️ phát hiện agy ngoài PID %s thiếu --csrf_token; nguy cơ tách trạng thái)",
					"관리 Antigravity CLI (agy) 시작 중... (⚠️ 외부 --csrf_token 없는 agy PID %s 감지; 이중 프로세스 충돌 위험)",
					"Iniciando Antigravity CLI (agy) gerenciado... (⚠️ agy externo PID %s sem --csrf_token; risco de dessincronização)",
					"Запуск управляемого Antigravity CLI (agy)... (⚠️ внешний agy PID %s без --csrf_token; риск рассинхронизации)",
					"Iniciando Antigravity CLI (agy) gestionado... (⚠️ agy externo PID %s sin --csrf_token; riesgo de desincronización)",
					"Verwaltete Antigravity CLI (agy) startet... (⚠️ externes agy PID %s ohne --csrf_token; Split-Brain-Risiko)",
					"Démarrage d'Antigravity CLI (agy) géré... (⚠️ agy externe PID %s sans --csrf_token ; risque de désynchronisation)",
					"Memulai Antigravity CLI (agy) terkelola... (⚠️ agy eksternal PID %s tanpa --csrf_token; risiko split-brain)",
					"กำลังเริ่ม Antigravity CLI (agy) ที่ดูแลอยู่... (⚠️ พบ agy ภายนอก PID %s ไม่มี --csrf_token เสี่ยงสถานะขัดแย้ง)",
					formatPIDList(conflictPIDs),
				)
			}
			return i18n.T14(
				"托管 Antigravity CLI (agy) 启动连接中...",
				"託管 Antigravity CLI (agy) 啟動連線中...",
				"Managed Antigravity CLI (agy) starting and connecting...",
				"管理 Antigravity CLI (agy) を起動・接続中...",
				"Yönetilen Antigravity CLI (agy) başlatılıyor ve bağlanıyor...",
				"Đang khởi động và kết nối Antigravity CLI (agy) được quản lý...",
				"관리 Antigravity CLI (agy) 시작 및 연결 중...",
				"Iniciando e conectando Antigravity CLI (agy) gerenciado...",
				"Запуск и подключение управляемого Antigravity CLI (agy)...",
				"Iniciando y conectando Antigravity CLI (agy) gestionado...",
				"Verwaltete Antigravity CLI (agy) wird gestartet und verbunden...",
				"Démarrage et connexion d'Antigravity CLI (agy) géré...",
				"Memulai dan menghubungkan Antigravity CLI (agy) terkelola...",
				"กำลังเริ่มและเชื่อมต่อ Antigravity CLI (agy) ที่ดูแลอยู่...",
			)
		}
	}
	switch reason {
	case inspector.ReasonCLIMissingCSRF:
		return i18n.T14(
			"检测到外部 agy 未生成 daemon 文件且缺少 --csrf_token（请二选一避免双开：先停旧 agy 再用 mgy -cli / MGY_AUTO_START_CLI=1，或外部带随机 --csrf_token 启动）",
			"偵測到外部 agy 未產生 daemon 檔案且缺少 --csrf_token（請二選一避免雙開：先停舊 agy 再用 mgy -cli / MGY_AUTO_START_CLI=1，或外部帶隨機 --csrf_token 啟動）",
			"External agy running without daemon files or --csrf_token (pick one: stop old agy before `mgy -cli` / MGY_AUTO_START_CLI=1, or start external agy with a random --csrf_token)",
			"外部 agy が daemon ファイルや --csrf_token なしで実行中です（旧 agy を停止後に `mgy -cli` / MGY_AUTO_START_CLI=1、または外部 agy をランダム --csrf_token 付きで起動）",
			"Harici agy daemon dosyaları veya --csrf_token olmadan çalışıyor (eski agy'yi durdurup `mgy -cli` / MGY_AUTO_START_CLI=1 kullanın veya rastgele --csrf_token ile başlatın)",
			"Phát hiện agy ngoài chạy thiếu tệp daemon hoặc --csrf_token (hãy dừng agy cũ trước khi dùng `mgy -cli` / MGY_AUTO_START_CLI=1, hoặc chạy agy ngoài kèm --csrf_token ngẫu nhiên)",
			"외부 agy가 daemon 파일 및 --csrf_token 없이 실행 중입니다 (기존 agy 종료 후 `mgy -cli` / MGY_AUTO_START_CLI=1 사용 또는 임의 --csrf_token으로 실행)",
			"agy externo rodando sem arquivos daemon ou --csrf_token (pare o agy antigo antes de usar `mgy -cli` / MGY_AUTO_START_CLI=1, ou inicie-o com --csrf_token aleatório)",
			"Обнаружен внешний agy без файлов демона и --csrf_token (выберите одно: остановите старый agy перед `mgy -cli` / MGY_AUTO_START_CLI=1 или запустите внешний agy со случайным --csrf_token)",
			"agy externo ejecutándose sin archivos daemon ni --csrf_token (elige una opción: detén el agy anterior antes de usar `mgy -cli` / MGY_AUTO_START_CLI=1 o inicia agy con un --csrf_token aleatorio)",
			"Externes agy läuft ohne Daemon-Dateien oder --csrf_token (wähle eins: stoppe das alte agy vor `mgy -cli` / MGY_AUTO_START_CLI=1 oder starte es mit zufälligem --csrf_token)",
			"Un agy externe s'exécute sans fichiers daemon ni --csrf_token (arrêtez-le avant `mgy -cli` / MGY_AUTO_START_CLI=1, ou lancez-le avec un --csrf_token aléatoire)",
			"agy eksternal berjalan tanpa file daemon atau --csrf_token (hentikan agy lama sebelum `mgy -cli` / MGY_AUTO_START_CLI=1, atau jalankan dengan --csrf_token acak)",
			"พบ agy ภายนอกทำงานโดยไม่มีไฟล์ daemon หรือ --csrf_token (หยุด agy เดิมก่อนใช้ `mgy -cli` / MGY_AUTO_START_CLI=1 หรือเริ่มด้วย --csrf_token แบบสุ่ม)",
		)
	case inspector.ReasonLSAccessDenied:
		return i18n.T14(
			"权限隔离：Antigravity 与 mgy 权限不一致（请统一使用普通权限运行）",
			"權限隔離：Antigravity 與 mgy 權限不一致（請統一使用一般權限執行）",
			"Privilege mismatch: Antigravity and mgy are running at different elevation levels",
			"権限の不一致: Antigravity と mgy が異なる権限レベルで実行されています",
			"Yetki uyuşmazlığı: Antigravity ve mgy farklı yetki düzeylerinde çalışıyor",
			"Lệch quyền thực thi: Antigravity và mgy đang chạy ở mức quyền khác nhau",
			"권한 불일치: Antigravity와 mgy가 서로 다른 권한 수준으로 실행 중입니다",
			"Divergência de privilégios: Antigravity e mgy estão rodando em níveis de permissão diferentes",
			"Несовпадение прав: Antigravity и mgy запущены с разными уровнями привилегий",
			"Conflicto de permisos: Antigravity y mgy se ejecutan con distintos niveles de privilegios",
			"Berechtigungskonflikt: Antigravity und mgy laufen mit unterschiedlichen Rechten",
			"Incohérence de privilèges : Antigravity et mgy s'exécutent à des niveaux d'élévation différents",
			"Ketidakcocokan hak akses: Antigravity dan mgy berjalan pada tingkat hak istimewa yang berbeda",
			"สิทธิ์ไม่ตรงกัน: Antigravity และ mgy ทำงานในระดับสิทธิ์ที่แตกต่างกัน",
		)
	}
	return i18n.T14(
		"等待 Antigravity 启动...",
		"等待 Antigravity 啟動...",
		"Waiting for Antigravity...",
		"Antigravity の起動を待機中...",
		"Antigravity bekleniyor...",
		"Đang chờ Antigravity...",
		"Antigravity 시작 대기 중...",
		"Aguardando o Antigravity...",
		"Ожидание запуска Antigravity...",
		"Esperando a Antigravity...",
		"Warte auf Antigravity...",
		"En attente d'Antigravity...",
		"Menunggu Antigravity...",
		"กำลังรอ Antigravity...",
	)
}

func formatCLIConflictBanner(headless bool, cur *inspector.InstanceInfo, reason string, cliStatus *inspector.CLISupervisorStatus, externalConflictPIDs []int) string {
	if headless {
		return ""
	}
	conflictPIDs := mergeExternalConflictPIDs(cur, cliStatus, externalConflictPIDs)
	isManagedActive := cliStatus != nil && (cliStatus.State == inspector.CLISupervisorRunning || cliStatus.State == inspector.CLISupervisorStarting)

	if isManagedActive && len(conflictPIDs) > 0 {
		extStr := formatPIDList(conflictPIDs)
		managedPIDStr := strconv.Itoa(cliStatus.PID)
		if cliStatus.PID <= 0 {
			managedPIDStr = "starting"
		}
		return i18n.Sprintf14(
			"  ⚠️  [双进程分脑警告] 检测到外部无 --csrf_token 的 agy (PID %s) 与 mgy 托管 agy (PID %s) 同时运行！\n"+
				"      两个进程共用 ~/.gemini/antigravity-cli/ 但内存状态隔离，可能导致手机端与官方 Remote Control 网页端会话不同步，并额外占用内存。\n"+
				"      请按需二选一（详见 docs/agy_cli_guide.md）：\n"+
				"        • 方案 A（mgy 唯一托管，最省事）：停掉外部旧 agy 服务（如 systemctl --user disable --now <service> 或 agy remote-control stop），仅保留 mgy 托管进程\n"+
				"        • 方案 B（外部独立托管，升级/重启 mgy 不断连）：由 systemd 等外部服务传入随机 --csrf_token 运行唯一 agy，并在 ~/.multigravity/.env 设为 MGY_PREFER_TARGET=cli 与 MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [雙行程分腦警告] 偵測到外部無 --csrf_token 的 agy (PID %s) 與 mgy 託管 agy (PID %s) 同時執行！\n"+
				"      兩個行程共用 ~/.gemini/antigravity-cli/ 但記憶體狀態隔離，可能導致手機端與官方 Remote Control 網頁端對話不同步，並額外佔用記憶體。\n"+
				"      請按需二選一（詳見 docs/agy_cli_guide_zh_hant.md）：\n"+
				"        • 方案 A（mgy 唯一託管，最省事）：停掉外部舊 agy 服務（如 systemctl --user disable --now <service> 或 agy remote-control stop），僅保留 mgy 託管行程\n"+
				"        • 方案 B（外部獨立託管，升級/重啟 mgy 不斷線）：由 systemd 等外部服務傳入隨機 --csrf_token 執行唯一 agy，並在 ~/.multigravity/.env 設為 MGY_PREFER_TARGET=cli 與 MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Split-Brain Warning] External agy without --csrf_token (PID %s) and mgy-managed agy (PID %s) are both running!\n"+
				"      Both processes share ~/.gemini/antigravity-cli/ on disk with separate in-memory state, causing mobile vs. official Remote Control web desync and extra RAM usage.\n"+
				"      Choose one ownership model (see docs/agy_cli_guide_en.md):\n"+
				"        • Option A (mgy-managed, simplest): stop the old external agy service (e.g. systemctl --user disable --now <service> or agy remote-control stop) and keep only mgy's managed process\n"+
				"        • Option B (externally managed, survives mgy upgrades/restarts): run a single agy with a random --csrf_token via systemd/service, and set MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 in ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [二重起動・状態競合の警告] --csrf_token なしの外部 agy (PID %s) と mgy 管理の agy (PID %s) が同時に稼働しています！\n"+
				"      2 つのプロセスが ~/.gemini/antigravity-cli/ を共有しつつメモリ状態が分離するため、モバイルと公式 Remote Control Web 間で同期ズレや余分なメモリ消費が発生します。\n"+
				"      運用方式をどちらか 1 つに統一してください（詳細: docs/agy_cli_guide_ja.md）：\n"+
				"        • 方式 A（mgy 単独管理・最も手軽）: 外部の旧 agy サービスを停止（例: systemctl --user disable --now <service> / agy remote-control stop）し、mgy 管理プロセスのみを残す\n"+
				"        • 方式 B（外部サービス単独管理・mgy 更新/再起動でも切断されない）: systemd 等からランダムな --csrf_token 付きで単一の agy を起動し、~/.multigravity/.env に MGY_PREFER_TARGET=cli と MGY_AUTO_START_CLI=0 を設定\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Çift Süreç Ayrışma Uyarısı] --csrf_token içermeyen harici agy (PID %s) ile mgy yönetimli agy (PID %s) aynı anda çalışıyor!\n"+
				"      İki süreç diskte ~/.gemini/antigravity-cli/ dizinini paylaşıp bellekte ayrı durum tutar; mobil ve resmi Remote Control web arasında senkronizasyon bozulabilir ve ek RAM tüketilir.\n"+
				"      Lütfen tek bir yönetim stratejisi seçin (bkz. docs/agy_cli_guide_tr.md):\n"+
				"        • Seçenek A (yalnızca mgy yönetimi, en kolay): eski harici agy servisini durdurun (örn. systemctl --user disable --now <service> veya agy remote-control stop) ve sadece mgy yönetimli süreci bırakın\n"+
				"        • Seçenek B (harici servis yönetimi, mgy güncelleme/yeniden başlatmada oturum kesilmez): systemd vb. ile rastgele --csrf_token vererek tek bir agy çalıştırın ve ~/.multigravity/.env içine MGY_PREFER_TARGET=cli ile MGY_AUTO_START_CLI=0 yazın\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Cảnh báo tách trạng thái] agy ngoài không có --csrf_token (PID %s) và agy do mgy quản lý (PID %s) đang cùng chạy!\n"+
				"      Cả hai dùng chung ~/.gemini/antigravity-cli/ nhưng tách bộ nhớ, dễ gây lệch phiên giữa di động và web Remote Control chính thức.\n"+
				"      Hãy chọn một mô hình quản lý (xem docs/agy_cli_guide_en.md):\n"+
				"        • Cách A (mgy quản lý duy nhất): dừng dịch vụ agy ngoài cũ (vd. systemctl --user disable --now <service> hoặc agy remote-control stop)\n"+
				"        • Cách B (quản lý bên ngoài): chạy một agy kèm --csrf_token ngẫu nhiên qua systemd và đặt MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 trong ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [이중 프로세스 충돌 경고] --csrf_token 없는 외부 agy (PID %s)와 mgy 관리 agy (PID %s)가 동시에 실행 중입니다!\n"+
				"      두 프로세스가 ~/.gemini/antigravity-cli/를 공유하지만 메모리 상태가 분리되어 모바일과 공식 웹 간 동기화 오류 및 추가 RAM 사용이 발생합니다.\n"+
				"      하나의 관리 방식을 선택하세요 (docs/agy_cli_guide_en.md 참조):\n"+
				"        • 방식 A (mgy 단독 관리): 기존 외부 agy 서비스를 중지하고(예: systemctl --user disable --now <service> 또는 agy remote-control stop) mgy 관리 프로세스만 유지\n"+
				"        • 방식 B (외부 서비스 관리): systemd 등에서 임의 --csrf_token으로 단일 agy를 실행하고 ~/.multigravity/.env에 MGY_PREFER_TARGET=cli 및 MGY_AUTO_START_CLI=0 설정\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Aviso de Split-Brain] Um agy externo sem --csrf_token (PID %s) e o agy gerenciado pelo mgy (PID %s) estão rodando ao mesmo tempo!\n"+
				"      Ambos compartilham ~/.gemini/antigravity-cli/ com estado separado em memória, causando dessincronização entre o celular e a web oficial Remote Control.\n"+
				"      Escolha um modelo de gerenciamento (veja docs/agy_cli_guide_en.md):\n"+
				"        • Opção A (gerenciado pelo mgy, mais simples): pare o serviço agy externo antigo (ex.: systemctl --user disable --now <service> ou agy remote-control stop)\n"+
				"        • Opção B (gerenciado externamente): rode um único agy com --csrf_token aleatório via systemd e defina MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 em ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Предупреждение о split-brain] Одновременно работают внешний agy без --csrf_token (PID %s) и управляемый mgy процесс agy (PID %s)!\n"+
				"      Оба процесса используют ~/.gemini/antigravity-cli/ с разным состоянием в памяти — это вызывает рассинхронизацию чатов и лишний расход ОЗУ.\n"+
				"      Выберите один режим управления (см. docs/agy_cli_guide_en.md):\n"+
				"        • Вариант A (управление через mgy, проще): остановите старый внешний сервис agy (например, systemctl --user disable --now <service> или agy remote-control stop)\n"+
				"        • Вариант B (внешний сервис, без обрыва при обновлении mgy): запустите один agy со случайным --csrf_token через systemd и задайте MGY_PREFER_TARGET=cli и MGY_AUTO_START_CLI=0 в ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Aviso de split-brain] Hay un agy externo sin --csrf_token (PID %s) y un agy gestionado por mgy (PID %s) ejecutándose a la vez.\n"+
				"      Ambos comparten ~/.gemini/antigravity-cli/ con estado separado en memoria, lo que puede desincronizar chats y consumir RAM extra.\n"+
				"      Elige un solo modo de gestión (ver docs/agy_cli_guide_en.md):\n"+
				"        • Opción A (gestionado por mgy, más simple): detén el servicio agy externo anterior (ej. systemctl --user disable --now <service> o agy remote-control stop)\n"+
				"        • Opción B (gestionado externamente, resiste reinicios de mgy): ejecuta un solo agy con --csrf_token aleatorio vía systemd y define MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 en ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Split-Brain-Warnung] Ein externes agy ohne --csrf_token (PID %s) und das von mgy verwaltete agy (PID %s) laufen gleichzeitig!\n"+
				"      Beide teilen ~/.gemini/antigravity-cli/ mit getrenntem Speicherzustand, was zu Desync zwischen Mobilgerät und Remote-Control-Web sowie Mehrverbrauch an RAM führt.\n"+
				"      Wähle genau ein Betriebsmodell (siehe docs/agy_cli_guide_en.md):\n"+
				"        • Option A (von mgy verwaltet, am einfachsten): stoppe den alten externen agy-Dienst (z. B. systemctl --user disable --now <service> oder agy remote-control stop)\n"+
				"        • Option B (extern verwaltet, überlebt mgy-Neustarts): starte ein einzelnes agy mit zufälligem --csrf_token per systemd und setze MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 in ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Avertissement de désynchronisation] Un agy externe sans --csrf_token (PID %s) et l'agy géré par mgy (PID %s) tournent simultanément !\n"+
				"      Ils partagent ~/.gemini/antigravity-cli/ avec un état mémoire séparé, ce qui peut désynchroniser les sessions et consommer davantage de RAM.\n"+
				"      Choisissez un seul modèle de gestion (voir docs/agy_cli_guide_en.md) :\n"+
				"        • Option A (géré par mgy, le plus simple) : arrêtez l'ancien service agy externe (ex. systemctl --user disable --now <service> ou agy remote-control stop)\n"+
				"        • Option B (géré en externe, survit aux redémarrages de mgy) : lancez un unique agy avec un --csrf_token aléatoire via systemd et définissez MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 dans ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Peringatan Split-Brain] agy eksternal tanpa --csrf_token (PID %s) dan agy yang dikelola mgy (PID %s) berjalan bersamaan!\n"+
				"      Keduanya berbagi ~/.gemini/antigravity-cli/ dengan status memori terpisah, yang dapat menyebabkan ketidakcocokan sesi dan pemakaian RAM berlebih.\n"+
				"      Pilih satu model pengelolaan (lihat docs/agy_cli_guide_en.md):\n"+
				"        • Opsi A (dikelola mgy, paling sederhana): hentikan layanan agy eksternal lama (mis. systemctl --user disable --now <service> atau agy remote-control stop)\n"+
				"        • Opsi B (dikelola eksternal, bertahan saat mgy dimulai ulang): jalankan satu agy dengan --csrf_token acak via systemd dan atur MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 di ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [คำเตือนโปรเซสซ้ำซ้อน] พบ agy ภายนอกที่ไม่มี --csrf_token (PID %s) และ agy ที่ mgy ดูแล (PID %s) ทำงานพร้อมกัน!\n"+
				"      ทั้งสองโปรเซสใช้ ~/.gemini/antigravity-cli/ ร่วมกันแต่แยกสถานะหน่วยความจำ อาจทำให้เซสชันไม่ตรงกันและเปลือง RAM เพิ่ม\n"+
				"      กรุณาเลือกรูปแบบการจัดการเพียงแบบเดียว (ดู docs/agy_cli_guide_en.md):\n"+
				"        • ตัวเลือก A (ให้ mgy ดูแลเพียงผู้เดียว ง่ายที่สุด): หยุดบริการ agy ภายนอกเดิม (เช่น systemctl --user disable --now <service> หรือ agy remote-control stop)\n"+
				"        • ตัวเลือก B (ดูแลภายนอก ไม่หลุดเมื่ออัปเดต/รีสตาร์ท mgy): รัน agy เพียงตัวเดียวพร้อม --csrf_token แบบสุ่มผ่าน systemd และตั้งค่า MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 ใน ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			extStr, managedPIDStr,
		)
	}

	if reason == inspector.ReasonCLIMissingCSRF {
		pidTag := ""
		if len(conflictPIDs) > 0 {
			pidTag = " (PID " + formatPIDList(conflictPIDs) + ")"
		}
		return i18n.Sprintf14(
			"  ⚠️  [Antigravity CLI 防双进程分脑引导] 检测到外部 agy%s 未传入 --csrf_token，mgy 无法直接复用。\n"+
				"      注意：若未停掉旧进程就直接开启 MGY_AUTO_START_CLI=1，mgy 会再拉起第 2 个 agy，导致手机端与官方网页端会话不同步。\n"+
				"      请按需二选一（详见 docs/agy_cli_guide.md）：\n"+
				"        • 方案 A（mgy 唯一托管，最省事）：先停掉外部旧 agy 服务，再配置 MGY_AUTO_START_CLI=1（或运行 mgy -cli）\n"+
				"        • 方案 B（外部独立托管，重启/升级 mgy 不断连）：由 systemd 等传入随机 --csrf_token 启动唯一 agy，并配置 MGY_PREFER_TARGET=cli 与 MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Antigravity CLI 防雙行程分腦引導] 偵測到外部 agy%s 未傳入 --csrf_token，mgy 無法直接複用。\n"+
				"      注意：若未停掉舊行程就直接開啟 MGY_AUTO_START_CLI=1，mgy 會再拉起第 2 個 agy，導致手機端與官方網頁端對話不同步。\n"+
				"      請按需二選一（詳見 docs/agy_cli_guide_zh_hant.md）：\n"+
				"        • 方案 A（mgy 唯一託管，最省事）：先停掉外部舊 agy 服務，再設定 MGY_AUTO_START_CLI=1（或執行 mgy -cli）\n"+
				"        • 方案 B（外部獨立託管，重啟/升級 mgy 不斷線）：由 systemd 等傳入隨機 --csrf_token 啟動唯一 agy，並設定 MGY_PREFER_TARGET=cli 與 MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Antigravity CLI Split-Brain Prevention] External agy%s is running without --csrf_token, so mgy cannot reuse it.\n"+
				"      Note: enabling MGY_AUTO_START_CLI=1 without stopping the old process will launch a 2nd agy and desync mobile vs. official web sessions.\n"+
				"      Choose one ownership model (see docs/agy_cli_guide_en.md):\n"+
				"        • Option A (mgy-managed, simplest): stop the old external agy service first, then enable MGY_AUTO_START_CLI=1 (or run `mgy -cli`)\n"+
				"        • Option B (externally managed, survives mgy upgrades/restarts): start a single external agy with a random --csrf_token (e.g. systemd) and set MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Antigravity CLI 二重起動防止ガイド] 外部 agy%s が --csrf_token なしで稼働しており、mgy から直接再利用できません。\n"+
				"      注意: 旧プロセスを止めずに MGY_AUTO_START_CLI=1 を有効にすると 2 つ目の agy が起動し、モバイルと公式 Web 間で同期ズレが発生します。\n"+
				"      運用方式をどちらか 1 つ選択してください（詳細: docs/agy_cli_guide_ja.md）：\n"+
				"        • 方式 A（mgy 単独管理・最も手軽）: まず外部の旧 agy サービスを停止してから MGY_AUTO_START_CLI=1（または `mgy -cli`）を使用\n"+
				"        • 方式 B（外部サービス単独管理・mgy 更新/再起動でも切断されない）: systemd 等でランダムな --csrf_token 付き単一 agy を起動し、MGY_PREFER_TARGET=cli と MGY_AUTO_START_CLI=0 を設定\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Antigravity CLI Çift Süreç Önleme Rehberi] Harici agy%s --csrf_token olmadan çalışıyor; mgy bunu doğrudan yeniden kullanamaz.\n"+
				"      Dikkat: eski süreci durdurmadan MGY_AUTO_START_CLI=1 açarsanız 2. bir agy başlatılır ve mobil ile resmi web oturumları senkronize olmaz.\n"+
				"      Lütfen bir yönetim modeli seçin (bkz. docs/agy_cli_guide_tr.md):\n"+
				"        • Seçenek A (yalnızca mgy yönetimi, en kolay): önce eski harici agy servisini durdurun, ardından MGY_AUTO_START_CLI=1 ayarlayın (veya `mgy -cli` çalıştırın)\n"+
				"        • Seçenek B (harici servis yönetimi, mgy güncelleme/yeniden başlatmada kesinti olmaz): systemd vb. ile rastgele --csrf_token vererek tek bir agy çalıştırın ve MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 ayarlayın\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Phòng tránh tách trạng thái Antigravity CLI] agy ngoài%s đang chạy không có --csrf_token nên mgy không thể dùng lại trực tiếp.\n"+
				"      Lưu ý: bật MGY_AUTO_START_CLI=1 khi chưa dừng tiến trình cũ sẽ mở thêm agy thứ 2 và gây lệch phiên.\n"+
				"      Hãy chọn một cách quản lý (xem docs/agy_cli_guide_en.md):\n"+
				"        • Cách A (mgy quản lý): dừng dịch vụ agy ngoài cũ trước, rồi đặt MGY_AUTO_START_CLI=1 (hoặc chạy `mgy -cli`)\n"+
				"        • Cách B (quản lý bên ngoài): chạy một agy kèm --csrf_token ngẫu nhiên qua systemd và đặt MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Antigravity CLI 이중 실행 방지 안내] 외부 agy%s가 --csrf_token 없이 실행 중이라 mgy가 재사용할 수 없습니다.\n"+
				"      주의: 기존 프로세스를 중지하지 않고 MGY_AUTO_START_CLI=1을 켜면 두 번째 agy가 실행되어 세션 동기화가 깨집니다.\n"+
				"      하나의 관리 방식을 선택하세요 (docs/agy_cli_guide_en.md 참조):\n"+
				"        • 방식 A (mgy 단독 관리): 기존 외부 agy 서비스를 중지한 뒤 MGY_AUTO_START_CLI=1 설정(또는 `mgy -cli` 실행)\n"+
				"        • 방식 B (외부 서비스 관리): systemd 등에서 임의 --csrf_token으로 단일 agy를 실행하고 MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 설정\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Prevenção de Split-Brain do Antigravity CLI] O agy externo%s está rodando sem --csrf_token, então o mgy não pode reutilizá-lo.\n"+
				"      Atenção: ativar MGY_AUTO_START_CLI=1 sem parar o processo antigo iniciará um 2º agy e dessincronizará as sessões.\n"+
				"      Escolha um modelo de gerenciamento (veja docs/agy_cli_guide_en.md):\n"+
				"        • Opção A (gerenciado pelo mgy): pare o serviço agy externo antigo primeiro e depois ative MGY_AUTO_START_CLI=1 (ou execute `mgy -cli`)\n"+
				"        • Opção B (gerenciado externamente): inicie um único agy com --csrf_token aleatório via systemd e defina MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Защита от split-brain Antigravity CLI] Внешний agy%s запущен без --csrf_token, поэтому mgy не может подключиться к нему напрямую.\n"+
				"      Внимание: включение MGY_AUTO_START_CLI=1 без остановки старого процесса запустит второй agy и нарушит синхронизацию чатов.\n"+
				"      Выберите один вариант (см. docs/agy_cli_guide_en.md):\n"+
				"        • Вариант A (управление через mgy): сначала остановите старый внешний сервис agy, затем задайте MGY_AUTO_START_CLI=1 (или запустите `mgy -cli`)\n"+
				"        • Вариант B (внешний сервис): запустите один agy со случайным --csrf_token через systemd и задайте MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Prevención de split-brain de Antigravity CLI] El agy externo%s se ejecuta sin --csrf_token, así que mgy no puede reutilizarlo.\n"+
				"      Nota: activar MGY_AUTO_START_CLI=1 sin detener el proceso anterior iniciará un segundo agy y desincronizará las sesiones.\n"+
				"      Elige un modo de gestión (ver docs/agy_cli_guide_en.md):\n"+
				"        • Opción A (gestionado por mgy): detén primero el servicio agy externo anterior y luego activa MGY_AUTO_START_CLI=1 (o ejecuta `mgy -cli`)\n"+
				"        • Opción B (gestionado externamente): inicia un único agy con --csrf_token aleatorio (ej. systemd) y define MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Antigravity CLI Split-Brain-Schutz] Das externe agy%s läuft ohne --csrf_token, daher kann mgy es nicht direkt wiederverwenden.\n"+
				"      Hinweis: Wenn du MGY_AUTO_START_CLI=1 ohne Stoppen des alten Prozesses aktivierst, startet ein zweites agy und sorgt für Desync.\n"+
				"      Wähle genau ein Betriebsmodell (siehe docs/agy_cli_guide_en.md):\n"+
				"        • Option A (von mgy verwaltet): stoppe zuerst den alten externen agy-Dienst und aktiviere dann MGY_AUTO_START_CLI=1 (oder starte `mgy -cli`)\n"+
				"        • Option B (extern verwaltet): starte ein einzelnes agy mit zufälligem --csrf_token (z. B. systemd) und setze MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Prévention de désynchronisation Antigravity CLI] Un agy externe%s tourne sans --csrf_token ; mgy ne peut pas le réutiliser directement.\n"+
				"      Remarque : activer MGY_AUTO_START_CLI=1 sans arrêter l'ancien processus lancera un 2e agy et désynchronisera les sessions.\n"+
				"      Choisissez un seul modèle de gestion (voir docs/agy_cli_guide_en.md) :\n"+
				"        • Option A (géré par mgy) : arrêtez d'abord l'ancien service agy externe, puis activez MGY_AUTO_START_CLI=1 (ou exécutez `mgy -cli`)\n"+
				"        • Option B (géré en externe) : lancez un unique agy avec un --csrf_token aléatoire (ex. systemd) et définissez MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Pencegahan Split-Brain Antigravity CLI] agy eksternal%s berjalan tanpa --csrf_token sehingga mgy tidak dapat menggunakannya kembali.\n"+
				"      Catatan: mengaktifkan MGY_AUTO_START_CLI=1 tanpa menghentikan proses lama akan menjalankan agy kedua dan membuat sesi tidak sinkron.\n"+
				"      Pilih satu model pengelolaan (lihat docs/agy_cli_guide_en.md):\n"+
				"        • Opsi A (dikelola mgy): hentikan layanan agy eksternal lama dulu, lalu aktifkan MGY_AUTO_START_CLI=1 (atau jalankan `mgy -cli`)\n"+
				"        • Opsi B (dikelola eksternal): jalankan satu agy eksternal dengan --csrf_token acak (mis. systemd) dan atur MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [การป้องกันโปรเซสซ้ำซ้อนของ Antigravity CLI] agy ภายนอก%s ทำงานโดยไม่มี --csrf_token ทำให้ mgy ไม่สามารถใช้งานร่วมได้โดยตรง\n"+
				"      หมายเหตุ: การเปิด MGY_AUTO_START_CLI=1 โดยไม่หยุดโปรเซสเดิมจะเปิด agy ตัวที่ 2 และทำให้เซสชันมือถือกับเว็บไม่ตรงกัน\n"+
				"      กรุณาเลือกรูปแบบการจัดการเพียงแบบเดียว (ดู docs/agy_cli_guide_en.md):\n"+
				"        • ตัวเลือก A (ให้ mgy ดูแล): หยุดบริการ agy ภายนอกเดิมก่อน แล้วเปิด MGY_AUTO_START_CLI=1 (หรือรัน `mgy -cli`)\n"+
				"        • ตัวเลือก B (ดูแลภายนอก): เริ่ม agy ภายนอกเพียงตัวเดียวพร้อม --csrf_token แบบสุ่ม (เช่น systemd) แล้วตั้งค่า MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			pidTag,
		)
	}
	return ""
}

func runHelpCmd() {
	if i18n.IsZh() {
		fmt.Printf(`Multigravity (mgy) %s - Antigravity 统一移动伴侣与远程网关

用法:
  mgy [子命令] [参数]

常用子命令:
  run (默认)        启动网关服务 (局域网直连 + Cloudflare 专属 HTTPS 隧道)
  hub               以统一 Hub 模式启动或管理多机集群 (支持 scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              以局域网节点模式启动 mgy 并接入 Hub (支持 -hub/-code/-secret/-name)
  pair              向正在运行的网关申请配对二维码/链接 (支持 -open / -png / -copy / -uri / -hub 6位Hub接入码)
  url (web)         查看或复制 PC 桌面工作台 / 手机 PWA 固定访问地址 (支持 -c / -open / -plain / -pwa / -desktop)
  cockpit           交互式配置 Cockpit 报表服务与安全 Token (支持 status/token/restart)
  cloudflare (cf)   交互式配置 Cloudflare 专属穿透隧道与域名 (支持 status/reset/enable)
  lan               交互式配置局域网安全配对策略 (支持 status/trust/pair)
  list              查看所有已配对授权的移动设备 (支持在线与离线查看)
  clear [all|id]    清除已配对的设备授权 (支持: mgy clear all 或 mgy clear <device-id>)
  service           安装与管理开机自动接管后台服务 (install/uninstall/start/stop/restart/status/logs)
  update            检查并一键更新 mgy 网关到最新正式版 (支持 -check/-force/-version)
  status            查看网关在线状态、上游连接、后台服务与端点概况 (支持 --json / --no-service)
  stop              优雅停止运行中的本地网关并防后台服务自动拉起 (支持 --json / --no-service)
  version           查看当前版本信息 (支持 --json)
  help              显示帮助信息

网关运行参数 (用于 mgy 或 mgy run):
  -port <端口号>          HTTP/WebSocket 监听端口 (默认: 58900, 环境变量: MULTIGRAVITY_PORT)
  -host <主机/IP>         监听地址 (默认: "" 全网卡 IPv4 监听, 配合 -ipv6 启用双栈; 设为 127.0.0.1 仅限本机)
  -ipv6                   启用 IPv4/IPv6 双栈监听，供 IPv6 DDNS/Tailscale 直连 (默认: false, 环境变量: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <证书路径>    可选原生 HTTPS 证书文件 PEM (与 -tls-key 配合启用独立 HTTPS 端口, 环境变量: MGY_TLS_CERT)
  -tls-key <私钥路径>     可选原生 HTTPS 私钥文件 PEM (支持 ACME 证书自动热重载, 环境变量: MGY_TLS_KEY)
  -tls-port <端口号>      原生 HTTPS 独立监听端口 (默认: 58943, 环境变量: MGY_TLS_PORT)
  -qr=<true|false>        启动时是否打印配对二维码 (默认: true)
  -poll <秒数>            Antigravity 实例轮询间隔 (默认: 5秒)
  -ddns <域名/IP>         公网 DDNS 域名或固定 IP 地址
  -trust-lan=<true|false> 是否信任局域网免配对访问 (默认: false, 环境变量: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>   仅在活跃任务期阻止宿主机空闲休眠 (默认: true, 环境变量: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th> 界面与终端语言 (默认: 自适应系统语言, 环境变量: MGY_LANG)
  -log-file <文件路径>    追加写入运行日志并自动按 10MB 轮转 (环境变量: MULTIGRAVITY_LOG_FILE)
  -cli                    自动托管启动 Antigravity CLI (agy --csrf_token=<随机UUID> remote-control serve, 环境变量: MGY_AUTO_START_CLI=1)
`, Version)
	} else if i18n.IsZhHant() {
		fmt.Printf(`Multigravity (mgy) %s - Antigravity 統一行動伴侶與遠端閘道

用法:
  mgy [子指令] [參數]

常用子指令:
  run (預設)        啟動閘道服務 (區域網路直連 + Cloudflare 專屬 HTTPS 通道)
  hub               以統一 Hub 模式啟動或管理多機叢集 (支援 scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              以區域網路節點模式啟動 mgy 並接入 Hub (支援 -hub/-code/-secret/-name)
  pair              向執行中的閘道申請配對 QR Code / 連結 (支援 -open / -png / -copy / -uri / -hub 6 位 Hub 接入碼)
  url (web)         檢視或複製 PC 桌面工作台 / 手機 PWA 固定存取位址 (支援 -c / -open / -plain / -pwa / -desktop)
  cockpit           互動式設定 Cockpit 報表服務與安全 Token (支援 status/token/restart)
  cloudflare (cf)   互動式設定 Cloudflare 專屬穿透通道與網域 (支援 status/reset/enable)
  lan               互動式設定區域網路安全配對原則 (支援 status/trust/pair)
  list              檢視所有已配對授權的行動裝置 (支援線上與離線檢視)
  clear [all|id]    清除已配對的裝置授權 (支援: mgy clear all 或 mgy clear <device-id>)
  service           安裝與管理開機自動接管背景服務 (install/uninstall/start/stop/restart/status/logs)
  update            檢查並一鍵更新 mgy 閘道至最新正式版 (支援 -check/-force/-version)
  status            檢視閘道線上狀態、上游連線、背景服務與端點概況 (支援 --json / --no-service)
  stop              優雅停止執行中的本機閘道並防背景服務自動拉起 (支援 --json / --no-service)
  version           檢視目前版本資訊 (支援 --json)
  help              顯示說明資訊

閘道執行參數 (用於 mgy 或 mgy run):
  -port <連接埠>              HTTP/WebSocket 監聽連接埠 (預設: 58900, 環境變數: MULTIGRAVITY_PORT)
  -host <主機/IP>             監聽位址 (預設: "" 全網卡 IPv4 監聽，配合 -ipv6 啟用雙堆疊；設為 127.0.0.1 僅限本機)
  -ipv6                       啟用 IPv4/IPv6 雙堆疊監聽，供 IPv6 DDNS/Tailscale 直連 (預設: false, 環境變數: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <憑證路徑>        可選原生 HTTPS 憑證檔案 PEM (與 -tls-key 配合啟用獨立 HTTPS 連接埠, 環境變數: MGY_TLS_CERT)
  -tls-key <私鑰路徑>         可選原生 HTTPS 私鑰檔案 PEM (支援 ACME 憑證自動熱重新載入, 環境變數: MGY_TLS_KEY)
  -tls-port <連接埠>          原生 HTTPS 獨立監聽連接埠 (預設: 58943, 環境變數: MGY_TLS_PORT)
  -qr=<true|false>            啟動時是否列印配對 QR Code (預設: true)
  -poll <秒數>                Antigravity 實例輪詢間隔 (預設: 5 秒)
  -ddns <網域/IP>             公網 DDNS 網域或固定 IP 位址
  -trust-lan=<true|false>     是否信任區域網路免配對存取 (預設: false, 環境變數: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>       僅在活躍任務期間防止主機閒置休眠 (預設: true, 環境變數: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th> 介面與終端機語言 (預設: 自動偵測系統語言, 環境變數: MGY_LANG)
  -log-file <檔案路徑>        附加寫入執行日誌並自動按 10MB 輪替 (環境變數: MULTIGRAVITY_LOG_FILE)
  -cli                        自動託管啟動 Antigravity CLI (agy --csrf_token=<隨機UUID> remote-control serve, 環境變數: MGY_AUTO_START_CLI=1)
`, Version)
	} else if i18n.IsJa() {
		fmt.Printf(`Multigravity (mgy) %s - Antigravity 統合モバイルゲートウェイ

使い方:
  mgy [サブコマンド] [オプション]

主なサブコマンド:
  run (既定)        ゲートウェイを起動 (LAN 直結 + Cloudflare 専用 HTTPS トンネル)
  hub               統合 Hub モードでマルチホストを管理 (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              LAN ノードとして起動し Hub に接続 (-hub/-code/-secret/-name)
  pair              ペアリング QR コード/リンクまたは 6 桁 Hub 確認コードを発行 (-open / -png / -copy / -uri / -hub)
  url (web)         PC デスクトップ / スマホ PWA の固定アクセス URL を表示・コピー (-c / -open / -plain / -pwa / -desktop)
  cockpit           Cockpit レポートサービスとトークンを設定 (status/token/restart)
  cloudflare (cf)   Cloudflare トンネルとドメインを設定 (status/reset/enable)
  lan               LAN ペアリングセキュリティポリシーを設定 (status/trust/pair)
  list              ペアリング済みモバイル端末一覧を表示 (オンライン・オフライン対応)
  clear [all|id]    ペアリング済み端末の認可を取り消し (mgy clear all / mgy clear <device-id>)
  service           自動起動バックグラウンドサービスを管理 (install/uninstall/start/stop/restart/status/logs)
  update            mgy ゲートウェイを最新リリースへ更新 (-check/-force/-version)
  status            ゲートウェイ状態・上流接続・サービス・エンドポイントを表示 (--json / --no-service 対応)
  stop              稼働中のローカルゲートウェイを安全に停止 (--json / --no-service 対応)
  version           現在のバージョンを表示 (--json 対応)
  help              このヘルプを表示

起動オプション (mgy / mgy run):
  -port <番号>                HTTP/WebSocket 待受ポート (既定: 58900, 環境変数: MULTIGRAVITY_PORT)
  -host <ホスト/IP>           待受アドレス (既定: "" 全 IPv4 インターフェース、-ipv6 でデュアルスタック; 127.0.0.1 でローカル限定)
  -ipv6                       IPv4/IPv6 デュアルスタック待受を有効化 (既定: false, 環境変数: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <証明書パス>      ネイティブ HTTPS PEM 証明書 (MGY_TLS_CERT)
  -tls-key <秘密鍵パス>       ネイティブ HTTPS PEM 秘密鍵 (ACME 自動リロード対応, MGY_TLS_KEY)
  -tls-port <番号>            ネイティブ HTTPS 専用ポート (既定: 58943, 環境変数: MGY_TLS_PORT)
  -qr=<true|false>            起動時にペアリング QR コードを表示 (既定: true)
  -poll <秒数>                Antigravity インスタンス監視間隔 (既定: 5秒)
  -ddns <ドメイン/IP>         公開 DDNS ドメインまたは固定 IP
  -trust-lan=<true|false>     LAN アクセスをペアリング不要で信頼 (既定: false, 環境変数: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>       タスク実行中のみホストのスリープを防止 (既定: true, 環境変数: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th> 表示およびターミナル言語 (既定: システムロケール自動検出, 環境変数: MGY_LANG)
  -log-file <ファイルパス>    実行ログを追記出力し 10MB ごとに自動ローテーション (環境変数: MULTIGRAVITY_LOG_FILE)
  -cli                        Antigravity CLI (agy --csrf_token=<ランダムUUID> remote-control serve) を自動起動・管理 (環境変数: MGY_AUTO_START_CLI=1)
`, Version)
	} else if i18n.IsTr() {
		fmt.Printf(`Multigravity (mgy) %s - Antigravity için Birleşik Mobil Gateway

Kullanım:
  mgy [alt komut] [bayraklar]

Temel Alt Komutlar:
  run (varsayılan)  Gateway servisini başlat (Doğrudan LAN + Cloudflare özel HTTPS tüneli)
  hub               Birleşik Hub çoklu ana bilgisayar kümesini başlat veya yönet (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              mgy'yi yerel ağ düğümü olarak başlat ve bir Hub'a katıl (-hub/-code/-secret/-name)
  pair              Yeni eşleştirme QR/bağlantısı veya 6 karakterli Hub onay kodu al (-open / -png / -copy / -uri / -hub)
  url (web)         Masaüstü Web / Mobil PWA erişim adreslerini görüntüle veya kopyala (-c / -open / -plain / -pwa / -desktop)
  cockpit           Cockpit rapor servisini ve Token ayarını etkileşimli yapılandır (status/token/restart)
  cloudflare (cf)   Cloudflare tünelini ve alan adını etkileşimli yapılandır (status/reset/enable)
  lan               Yerel ağ eşleştirme güvenlik politikasını etkileşimli yapılandır (status/trust/pair)
  list              Eşleştirilmiş ve yetkilendirilmiş tüm mobil cihazları listele (çevrimiçi ve çevrimdışı)
  clear [all|id]    Eşleştirilmiş cihaz yetkilerini iptal et (mgy clear all veya mgy clear <device-id>)
  service           Otomatik başlayan arka plan servisini kur ve yönet (install/uninstall/start/stop/restart/status/logs)
  update            mgy Gateway'i en son sürüme denetle ve güncelle (-check/-force/-version)
  status            Ağ geçidi durumunu, yukarı akış bağlantısını ve uç noktaları göster (--json / --no-service)
  stop              Çalışan yerel ağ geçidini güvenli şekilde durdur (--json / --no-service)
  version           Mevcut sürüm bilgisini göster (--json)
  help              Bu yardım mesajını göster

Gateway Başlatma Bayrakları (mgy veya mgy run için):
  -port <numara>              HTTP/WebSocket dinleme portu (varsayılan: 58900, ortam: MULTIGRAVITY_PORT)
  -host <ana bilgisayar/IP>   Dinleme adresi (varsayılan: "" tüm IPv4 arayüzleri, -ipv6 ile çift yığın; yalnızca yerel için 127.0.0.1)
  -ipv6                       IPv6 DDNS/Tailscale doğrudan erişimi için IPv4/IPv6 çift yığın dinlemeyi etkinleştir (varsayılan: false, ortam: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <sertifika-yolu>  İsteğe bağlı yerel HTTPS PEM sertifika dosyası (-tls-key ile özel HTTPS portu için, ortam: MGY_TLS_CERT)
  -tls-key <anahtar-yolu>     İsteğe bağlı yerel HTTPS PEM özel anahtar dosyası (ACME otomatik yenileme destekli, ortam: MGY_TLS_KEY)
  -tls-port <numara>          Özel yerel HTTPS dinleme portu (varsayılan: 58943, ortam: MGY_TLS_PORT)
  -qr=<true|false>            Başlangıçta eşleştirme QR kodunu yazdır (varsayılan: true)
  -poll <saniye>              Antigravity durum kontrolü yoklama aralığı (varsayılan: 5 sn)
  -ddns <alan-adı/IP>         Genel DDNS alan adı veya sabit IP adresi
  -trust-lan=<true|false>     Eşleştirme kodu olmadan yerel ağ erişimine güven (varsayılan: false, ortam: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>       Yalnızca görevler çalışırken bilgisayarın uyku moduna geçmesini engelle (varsayılan: true, ortam: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th> Arayüz ve terminal dili (varsayılan: sistem dilini otomatik algıla, ortam: MGY_LANG)
  -log-file <dosya-yolu>      Çalışma günlüklerini otomatik 10MB döndürme ile dosyaya ekle (ortam: MULTIGRAVITY_LOG_FILE)
  -cli                        Antigravity CLI'yi otomatik başlat ve yönet (agy --csrf_token=<rastgele-uuid> remote-control serve, ortam: MGY_AUTO_START_CLI=1)
`, Version)
	} else if i18n.IsVi() {
		fmt.Printf(`Multigravity (mgy) %s - Gateway di động hợp nhất cho Antigravity

Cách dùng:
  mgy [lệnh-con] [tùy-chọn]

Các lệnh con phổ biến:
  run (mặc định)    Khởi chạy dịch vụ Gateway (LAN trực tiếp + đường hầm HTTPS Cloudflare riêng)
  hub               Khởi chạy hoặc quản lý cụm Hub đa máy chủ (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Chạy mgy ở chế độ nút LAN và tham gia Hub (-hub/-code/-secret/-name)
  pair              Tạo mã QR/liên kết ghép nối mới hoặc mã xác nhận Hub 6 ký tự (-open / -png / -copy / -uri / -hub)
  url (web)         Xem hoặc sao chép địa chỉ truy cập cố định cho PC Desktop / Mobile PWA (-c / -open / -plain / -pwa / -desktop)
  cockpit           Cấu hình tương tác dịch vụ báo cáo Cockpit & token (status/token/restart)
  cloudflare (cf)   Cấu hình tương tác đường hầm & tên miền Cloudflare (status/reset/enable)
  lan               Cấu hình tương tác chính sách bảo mật ghép nối LAN (status/trust/pair)
  list              Liệt kê tất cả thiết bị di động đã ghép nối và được ủy quyền (trực tuyến & ngoại tuyến)
  clear [all|id]    Thu hồi quyền truy cập thiết bị đã ghép nối (mgy clear all hoặc mgy clear <device-id>)
  service           Cài đặt & quản lý dịch vụ nền tự khởi động gốc (install/uninstall/start/stop/restart/status/logs)
  update            Kiểm tra và cập nhật Gateway mgy lên phiên bản mới nhất (-check/-force/-version)
  status            Xem trạng thái gateway, kết nối Antigravity, dịch vụ nền và điểm cuối (--json / --no-service)
  stop              Dừng an toàn gateway cục bộ đang chạy (--json / --no-service)
  version           Hiển thị phiên bản hiện tại (--json)
  help              Hiển thị thông tin trợ giúp này

Tùy chọn khởi chạy Gateway (cho mgy hoặc mgy run):
  -port <số-cổng>             Cổng lắng nghe HTTP/WebSocket (mặc định: 58900, env: MULTIGRAVITY_PORT)
  -host <máy-chủ/IP>          Địa chỉ lắng nghe (mặc định: "" mọi giao diện IPv4, hoặc dual-stack với -ipv6; 127.0.0.1 chỉ cục bộ)
  -ipv6                       Bật lắng nghe dual-stack IPv4/IPv6 cho truy cập trực tiếp IPv6 DDNS/Tailscale (mặc định: false, env: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <đường-dẫn-cert>  Tệp chứng chỉ PEM HTTPS gốc tùy chọn (đi cùng -tls-key, env: MGY_TLS_CERT)
  -tls-key <đường-dẫn-khóa>   Tệp khóa riêng PEM HTTPS gốc tùy chọn (hỗ trợ tự nạp lại ACME, env: MGY_TLS_KEY)
  -tls-port <số-cổng>         Cổng riêng cho HTTPS gốc (mặc định: 58943, env: MGY_TLS_PORT)
  -qr=<true|false>            In mã QR ghép nối khi khởi động (mặc định: true)
  -poll <giây>                Chu kỳ kiểm tra trạng thái Antigravity (mặc định: 5 giây)
  -ddns <tên-miền/IP>         Tên miền DDNS công khai hoặc địa chỉ IP cố định
  -trust-lan=<true|false>     Tin cậy truy cập LAN không cần mã ghép nối (mặc định: false, env: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>       Chỉ ngăn máy chủ ngủ khi có tác vụ đang chạy (mặc định: true, env: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th> Ngôn ngữ giao diện và terminal (mặc định: tự nhận ngôn ngữ hệ thống, env: MGY_LANG)
  -log-file <đường-dẫn>       Ghi thêm nhật ký chạy với tự động xoay vòng 10MB (env: MULTIGRAVITY_LOG_FILE)
  -cli                        Tự khởi chạy & giám sát Antigravity CLI (agy --csrf_token=<uuid-ngẫu-nhiên> remote-control serve, env: MGY_AUTO_START_CLI=1)
`, Version)
	} else if i18n.IsKo() {
		fmt.Printf(`Multigravity (mgy) %s - Antigravity 통합 모바일 게이트웨이

사용법:
  mgy [하위 명령] [플래그]

주요 하위 명령:
  run (기본값)      게이트웨이 서비스 시작 (LAN 직접 연결 + Cloudflare 전용 HTTPS 터널)
  hub               다중 호스트 Hub 클러스터 시작 또는 관리 (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              mgy를 LAN 노드로 실행하여 Hub에 참여 (-hub/-code/-secret/-name)
  pair              새 페어링 QR/링크 또는 6자리 Hub 확인 코드 발급 (-open / -png / -copy / -uri / -hub)
  url (web)         PC 데스크톱 / 모바일 PWA 고정 접속 URL 조회 및 복사 (-c / -open / -plain / -pwa / -desktop)
  cockpit           Cockpit 리포트 서비스 및 토큰 대화형 설정 (status/token/restart)
  cloudflare (cf)   Cloudflare 터널 및 도메인 대화형 설정 (status/reset/enable)
  lan               LAN 페어링 보안 정책 대화형 설정 (status/trust/pair)
  list              페어링 및 승인된 모든 모바일 기기 목록 표시 (온라인 및 오프라인)
  clear [all|id]    페어링된 기기 인증 해제 (mgy clear all 또는 mgy clear <device-id>)
  service           자동 시작 백그라운드 서비스 설치 및 관리 (install/uninstall/start/stop/restart/status/logs)
  update            mgy 게이트웨이 최신 버전 확인 및 업데이트 (-check/-force/-version)
  status            게이트웨이 상태, 업스트림 연결, 백그라운드 서비스 및 엔드포인트 표시 (--json / --no-service)
  stop              실행 중인 로컬 게이트웨이를 안전하게 중지 (--json / --no-service)
  version           현재 버전 정보 표시 (--json)
  help              이 도움말 표시

게이트웨이 시작 플래그 (mgy 또는 mgy run):
  -port <번호>                HTTP/WebSocket 수신 포트 (기본값: 58900, env: MULTIGRAVITY_PORT)
  -host <호스트/IP>           수신 주소 (기본값: "" 전체 IPv4 인터페이스, -ipv6와 함께 듀얼 스택; 127.0.0.1은 로컬 전용)
  -ipv6                       IPv6 DDNS/Tailscale 직접 접속용 IPv4/IPv6 듀얼 스택 수신 활성화 (기본값: false, env: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <인증서-경로>     선택적 기본 HTTPS PEM 인증서 파일 (-tls-key와 함께 사용, env: MGY_TLS_CERT)
  -tls-key <키-경로>          선택적 기본 HTTPS PEM 개인 키 파일 (ACME 자동 리로드 지원, env: MGY_TLS_KEY)
  -tls-port <번호>            기본 HTTPS 전용 수신 포트 (기본값: 58943, env: MGY_TLS_PORT)
  -qr=<true|false>            시작 시 페어링 QR 코드 출력 (기본값: true)
  -poll <초>                  Antigravity 상태 확인 주기 (기본값: 5초)
  -ddns <도메인/IP>           공인 DDNS 도메인 또는 고정 IP 주소
  -trust-lan=<true|false>     페어링 코드 없이 LAN 접속 신뢰 (기본값: false, env: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>       활성 작업 중에만 호스트 절전 방지 (기본값: true, env: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th> UI 및 터미널 언어 (기본값: 시스템 언어 자동 감지, env: MGY_LANG)
  -log-file <파일-경로>       10MB 자동 순환으로 실행 로그 파일에 기록 (env: MULTIGRAVITY_LOG_FILE)
  -cli                        Antigravity CLI 자동 실행 및 관리 (agy --csrf_token=<무작위-UUID> remote-control serve, env: MGY_AUTO_START_CLI=1)
`, Version)
	} else if i18n.IsPtBR() {
		fmt.Printf(`Multigravity (mgy) %s - Gateway móvel unificado para Antigravity

Uso:
  mgy [subcomando] [opções]

Subcomandos comuns:
  run (padrão)      Iniciar o serviço Gateway (LAN direta + túnel HTTPS dedicado Cloudflare)
  hub               Iniciar ou gerenciar cluster Hub multi-host (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Iniciar mgy como nó LAN e ingressar em um Hub (-hub/-code/-secret/-name)
  pair              Gerar novo QR/link de pareamento ou código Hub de 6 caracteres (-open / -png / -copy / -uri / -hub)
  url (web)         Exibir ou copiar URLs fixas do Desktop Web / Mobile PWA (-c / -open / -plain / -pwa / -desktop)
  cockpit           Configurar interativamente o serviço Cockpit e token (status/token/restart)
  cloudflare (cf)   Configurar interativamente o túnel e domínio Cloudflare (status/reset/enable)
  lan               Configurar interativamente a política de pareamento LAN (status/trust/pair)
  list              Listar todos os dispositivos móveis pareados e autorizados (online e offline)
  clear [all|id]    Revogar credenciais de dispositivos pareados (mgy clear all ou mgy clear <device-id>)
  service           Instalar e gerenciar serviço nativo em segundo plano (install/uninstall/start/stop/restart/status/logs)
  update            Verificar e atualizar o Gateway mgy para a versão mais recente (-check/-force/-version)
  status            Exibir estado do gateway, conexão upstream, serviço e endpoints (--json / --no-service)
  stop              Parar o gateway local em execução com segurança (--json / --no-service)
  version           Exibir informações da versão atual (--json)
  help              Exibir esta mensagem de ajuda

Opções de inicialização do Gateway (para mgy ou mgy run):
  -port <número>              Porta de escuta HTTP/WebSocket (padrão: 58900, env: MULTIGRAVITY_PORT)
  -host <host/IP>             Endereço de escuta (padrão: "" todas as interfaces IPv4, ou dual-stack com -ipv6; 127.0.0.1 apenas local)
  -ipv6                       Ativar escuta dual-stack IPv4/IPv6 para acesso direto IPv6 DDNS/Tailscale (padrão: false, env: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <caminho-cert>    Arquivo PEM de certificado HTTPS nativo opcional (com -tls-key, env: MGY_TLS_CERT)
  -tls-key <caminho-chave>    Arquivo PEM de chave privada HTTPS nativa opcional (recarga automática ACME, env: MGY_TLS_KEY)
  -tls-port <número>          Porta dedicada para HTTPS nativo (padrão: 58943, env: MGY_TLS_PORT)
  -qr=<true|false>            Exibir QR code de pareamento ao iniciar (padrão: true)
  -poll <segundos>            Intervalo de verificação do Antigravity (padrão: 5 s)
  -ddns <domínio/IP>          Domínio DDNS público ou endereço IP fixo
  -trust-lan=<true|false>     Confiar no acesso LAN sem código de pareamento (padrão: false, env: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>       Evitar suspensão do host apenas durante tarefas ativas (padrão: true, env: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th> Idioma da interface e do terminal (padrão: idioma do sistema, env: MGY_LANG)
  -log-file <caminho>         Gravar logs de execução com rotação automática de 10 MB (env: MULTIGRAVITY_LOG_FILE)
  -cli                        Iniciar e supervisionar o Antigravity CLI automaticamente (agy --csrf_token=<uuid-aleatório> remote-control serve, env: MGY_AUTO_START_CLI=1)
`, Version)
	} else if i18n.IsRu() {
		fmt.Printf(`Multigravity (mgy) %s — Единый мобильный шлюз для Antigravity

Использование:
  mgy [подкоманда] [флаги]

Основные подкоманды:
  run (по умолч.)   Запустить шлюз (прямой LAN + выделенный HTTPS-туннель Cloudflare)
  hub               Запустить или управлять кластером Hub (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Запустить mgy в режиме узла LAN и подключиться к Hub (-hub/-code/-secret/-name)
  pair              Получить QR-код/ссылку сопряжения или 6-значный код Hub (-open / -png / -copy / -uri / -hub)
  url (web)         Показать или скопировать постоянные адреса Desktop Web / PWA (-c / -open / -plain / -pwa / -desktop)
  cockpit           Настроить службу отчётов Cockpit и токен (status/token/restart)
  cloudflare (cf)   Настроить туннель и домен Cloudflare (status/reset/enable)
  lan               Настроить политику безопасности LAN (status/trust/pair)
  list              Показать все сопряжённые устройства (онлайн и офлайн)
  clear [all|id]    Отозвать доступ сопряжённых устройств (mgy clear all или mgy clear <device-id>)
  service           Установить и управлять фоновым сервисом автозапуска (install/uninstall/start/stop/restart/status/logs)
  update            Проверить и обновить шлюз mgy до последней версии (-check/-force/-version)
  status            Показать состояние шлюза, Antigravity, службы и адресов (--json / --no-service)
  stop              Корректно остановить запущенный локальный шлюз (--json / --no-service)
  version           Показать текущую версию (--json)
  help              Показать эту справку

Флаги запуска шлюза (для mgy или mgy run):
  -port <номер>               Порт HTTP/WebSocket (по умолчанию: 58900, env: MULTIGRAVITY_PORT)
  -host <хост/IP>             Адрес прослушивания (по умолчанию: "" все IPv4, с -ipv6 — dual-stack; 127.0.0.1 только локально)
  -ipv6                       Включить dual-stack IPv4/IPv6 для прямого доступа IPv6 (по умолчанию: false, env: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <путь>            Опциональный PEM-сертификат нативного HTTPS (вместе с -tls-key, env: MGY_TLS_CERT)
  -tls-key <путь>             Опциональный закрытый ключ PEM нативного HTTPS (поддержка автоперезагрузки ACME, env: MGY_TLS_KEY)
  -tls-port <номер>           Отдельный порт нативного HTTPS (по умолчанию: 58943, env: MGY_TLS_PORT)
  -qr=<true|false>            Выводить QR-код сопряжения при запуске (по умолчанию: true)
  -poll <сек>                 Интервал проверки состояния Antigravity (по умолчанию: 5 с)
  -ddns <домен/IP>            Публичный DDNS-домен или статический IP
  -trust-lan=<true|false>     Доверять подключениям LAN без кода сопряжения (по умолчанию: false, env: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>       Запрещать сон хоста только при активных задачах (по умолчанию: true, env: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th> Язык интерфейса и терминала (по умолчанию: язык системы, env: MGY_LANG)
  -log-file <путь>            Дописывать логи в файл с авторотацией 10 МБ (env: MULTIGRAVITY_LOG_FILE)
  -cli                        Автозапуск и контроль Antigravity CLI (agy --csrf_token=<случайный-UUID> remote-control serve, env: MGY_AUTO_START_CLI=1)
`, Version)
	} else if i18n.IsEs() {
		fmt.Printf(`Multigravity (mgy) %s - Gateway móvil unificado para Antigravity

Uso:
  mgy [subcomando] [opciones]

Subcomandos principales:
  run (por defecto) Inicia el servicio Gateway (LAN directa + túnel HTTPS dedicado de Cloudflare)
  hub               Inicia o gestiona un clúster Hub multiequipo (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Inicia mgy como nodo LAN y se une a un Hub (-hub/-code/-secret/-name)
  pair              Solicita un nuevo QR/enlace de vinculación o código Hub de 6 caracteres (-open / -png / -copy / -uri / -hub)
  url (web)         Muestra o copia las URLs fijas de Desktop Web / PWA móvil (-c / -open / -plain / -pwa / -desktop)
  cockpit           Configura el servicio de reportes Cockpit y su token (status/token/restart)
  cloudflare (cf)   Configura el túnel y dominio de Cloudflare (status/reset/enable)
  lan               Configura la política de seguridad de vinculación LAN (status/trust/pair)
  list              Muestra todos los dispositivos vinculados y autorizados (en línea y sin conexión)
  clear [all|id]    Revoca las credenciales de dispositivos vinculados (mgy clear all o mgy clear <device-id>)
  service           Instala y gestiona el servicio de inicio automático en segundo plano (install/uninstall/start/stop/restart/status/logs)
  update            Comprueba y actualiza el Gateway mgy a la última versión (-check/-force/-version)
  status            Muestra el estado del gateway, conexión con Antigravity, servicio y endpoints (--json / --no-service)
  stop              Detiene de forma segura el gateway local en ejecución (--json / --no-service)
  version           Muestra la versión actual (--json)
  help              Muestra esta ayuda

Opciones de inicio del Gateway (para mgy o mgy run):
  -port <número>              Puerto de escucha HTTP/WebSocket (por defecto: 58900, env: MULTIGRAVITY_PORT)
  -host <host/IP>             Dirección de escucha (por defecto: "" todas las interfaces IPv4, o dual-stack con -ipv6; 127.0.0.1 solo local)
  -ipv6                       Activa escucha dual-stack IPv4/IPv6 para acceso directo IPv6 (por defecto: false, env: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <ruta-cert>       Archivo PEM de certificado HTTPS nativo opcional (junto con -tls-key, env: MGY_TLS_CERT)
  -tls-key <ruta-clave>       Archivo PEM de clave privada HTTPS nativa opcional (recarga automática ACME, env: MGY_TLS_KEY)
  -tls-port <número>          Puerto dedicado para HTTPS nativo (por defecto: 58943, env: MGY_TLS_PORT)
  -qr=<true|false>            Imprimir código QR de vinculación al iniciar (por defecto: true)
  -poll <segundos>            Intervalo de verificación de estado de Antigravity (por defecto: 5 s)
  -ddns <dominio/IP>          Dominio DDNS público o dirección IP fija
  -trust-lan=<true|false>     Confiar en el acceso LAN sin código de vinculación (por defecto: false, env: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>       Evitar suspensión del equipo solo con tareas activas (por defecto: true, env: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th> Idioma de la interfaz y el terminal (por defecto: idioma del sistema, env: MGY_LANG)
  -log-file <ruta-archivo>    Guardar registros en archivo con rotación automática de 10 MB (env: MULTIGRAVITY_LOG_FILE)
  -cli                        Iniciar y supervisar Antigravity CLI automáticamente (agy --csrf_token=<UUID-aleatorio> remote-control serve, env: MGY_AUTO_START_CLI=1)
`, Version)
	} else if i18n.IsDe() {
		fmt.Printf(`Multigravity (mgy) %s - Einheitliches Mobile-Gateway für Antigravity

Verwendung:
  mgy [Unterbefehl] [Flags]

Häufige Unterbefehle:
  run (Standard)    Gateway-Dienst starten (direktes LAN + dedizierter Cloudflare-HTTPS-Tunnel)
  hub               Multi-Host-Hub-Cluster starten oder verwalten (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              mgy als LAN-Node starten und einem Hub beitreten (-hub/-code/-secret/-name)
  pair              Neuen Kopplungs-QR/Link oder 6-stelligen Hub-Code anfordern (-open / -png / -copy / -uri / -hub)
  url (web)         Feste Zugriffs-URLs für Desktop Web / Mobile PWA anzeigen oder kopieren (-c / -open / -plain / -pwa / -desktop)
  cockpit           Cockpit-Berichtsdienst & Token interaktiv konfigurieren (status/token/restart)
  cloudflare (cf)   Cloudflare-Tunnel & Domain interaktiv konfigurieren (status/reset/enable)
  lan               LAN-Kopplungsrichtlinie interaktiv konfigurieren (status/trust/pair)
  list              Alle gekoppelten und autorisierten Mobilgeräte anzeigen (online & offline)
  clear [all|id]    Gekoppelte Geräteberechtigungen widerrufen (mgy clear all oder mgy clear <device-id>)
  service           Autostart-Hintergrunddienst installieren & verwalten (install/uninstall/start/stop/restart/status/logs)
  update            mgy-Gateway prüfen und auf die neueste Version aktualisieren (-check/-force/-version)
  status            Gateway-Status, Upstream-Verbindung, Dienst und Endpunkte anzeigen (--json / --no-service)
  stop              Laufendes lokales Gateway sauber stoppen (--json / --no-service)
  version           Aktuelle Version anzeigen (--json)
  help              Diese Hilfe anzeigen

Gateway-Startflags (für mgy oder mgy run):
  -port <Nummer>              HTTP/WebSocket-Port (Standard: 58900, Env: MULTIGRAVITY_PORT)
  -host <Host/IP>             Listen-Adresse (Standard: "" alle IPv4-Schnittstellen, mit -ipv6 Dual-Stack; 127.0.0.1 nur lokal)
  -ipv6                       IPv4/IPv6-Dual-Stack-Listen aktivieren (Standard: false, Env: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <Zertifikatpfad>  Optionale PEM-Zertifikatsdatei für natives HTTPS (mit -tls-key, Env: MGY_TLS_CERT)
  -tls-key <Schlüsselpfad>    Optionale PEM-Privatschlüsseldatei für natives HTTPS (ACME-Auto-Reload, Env: MGY_TLS_KEY)
  -tls-port <Nummer>          Dedizierter Port für natives HTTPS (Standard: 58943, Env: MGY_TLS_PORT)
  -qr=<true|false>            Kopplungs-QR-Code beim Start anzeigen (Standard: true)
  -poll <Sekunden>            Abfrageintervall für Antigravity-Statusprüfung (Standard: 5 s)
  -ddns <Domain/IP>           Öffentliche DDNS-Domain oder feste IP-Adresse
  -trust-lan=<true|false>     LAN-Zugriff ohne Kopplungscode vertrauen (Standard: false, Env: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>       Host-Ruhezustand nur bei laufenden Aufgaben verhindern (Standard: true, Env: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th> Sprache für Oberfläche und Terminal (Standard: Systemsprache, Env: MGY_LANG)
  -log-file <Dateipfad>       Laufzeit-Logs mit automatischer 10-MB-Rotation speichern (Env: MULTIGRAVITY_LOG_FILE)
  -cli                        Antigravity CLI automatisch starten & überwachen (agy --csrf_token=<zufällige-UUID> remote-control serve, Env: MGY_AUTO_START_CLI=1)
`, Version)
	} else if i18n.IsFr() {
		fmt.Printf(`Multigravity (mgy) %s - Passerelle mobile unifiée pour Antigravity

Utilisation :
  mgy [sous-commande] [options]

Sous-commandes courantes :
  run (par défaut)  Démarrer la passerelle (LAN direct + tunnel HTTPS dédié Cloudflare)
  hub               Démarrer ou gérer un cluster Hub multi-hôtes (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Démarrer mgy en nœud LAN et rejoindre un Hub (-hub/-code/-secret/-name)
  pair              Demander un nouveau QR/lien d'appairage ou code Hub à 6 caractères (-open / -png / -copy / -uri / -hub)
  url (web)         Afficher ou copier les URL fixes Desktop Web / PWA mobile (-c / -open / -plain / -pwa / -desktop)
  cockpit           Configurer de façon interactive le service Cockpit et le jeton (status/token/restart)
  cloudflare (cf)   Configurer de façon interactive le tunnel et domaine Cloudflare (status/reset/enable)
  lan               Configurer de façon interactive la politique d'appairage LAN (status/trust/pair)
  list              Lister tous les appareils mobiles appairés et autorisés (en ligne et hors ligne)
  clear [all|id]    Révoquer les identifiants des appareils appairés (mgy clear all ou mgy clear <device-id>)
  service           Installer et gérer le service d'arrière-plan natif (install/uninstall/start/stop/restart/status/logs)
  update            Vérifier et mettre à jour mgy vers la dernière version (-check/-force/-version)
  status            Afficher l'état de la passerelle, la connexion Antigravity, le service et les points d'accès (--json / --no-service)
  stop              Arrêter proprement la passerelle locale en cours d'exécution (--json / --no-service)
  version           Afficher la version actuelle (--json)
  help              Afficher cette aide

Options de démarrage de la passerelle (pour mgy ou mgy run) :
  -port <numéro>              Port d'écoute HTTP/WebSocket (par défaut : 58900, env : MULTIGRAVITY_PORT)
  -host <hôte/IP>             Adresse d'écoute (par défaut : "" toutes les interfaces IPv4, ou double pile avec -ipv6 ; 127.0.0.1 en local)
  -ipv6                       Activer l'écoute double pile IPv4/IPv6 pour l'accès direct IPv6 (par défaut : false, env : MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <chemin-cert>     Certificat PEM HTTPS natif facultatif (avec -tls-key, env : MGY_TLS_CERT)
  -tls-key <chemin-clé>       Clé privée PEM HTTPS native facultative (rechargement auto ACME, env : MGY_TLS_KEY)
  -tls-port <numéro>          Port dédié pour HTTPS natif (par défaut : 58943, env : MGY_TLS_PORT)
  -qr=<true|false>            Afficher le QR code d'appairage au démarrage (par défaut : true)
  -poll <secondes>            Intervalle de vérification d'état d'Antigravity (par défaut : 5 s)
  -ddns <domaine/IP>          Domaine DDNS public ou adresse IP fixe
  -trust-lan=<true|false>     Faire confiance à l'accès LAN sans code d'appairage (par défaut : false, env : MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>       Empêcher la mise en veille de l'hôte uniquement pendant les tâches actives (par défaut : true, env : MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th> Langue de l'interface et du terminal (par défaut : langue du système, env : MGY_LANG)
  -log-file <chemin>          Ajouter les journaux d'exécution avec rotation auto à 10 Mo (env : MULTIGRAVITY_LOG_FILE)
  -cli                        Lancer et superviser Antigravity CLI automatiquement (agy --csrf_token=<uuid-aléatoire> remote-control serve, env : MGY_AUTO_START_CLI=1)
`, Version)
	} else if i18n.IsId() {
		fmt.Printf(`Multigravity (mgy) %s - Gateway Seluler Terpadu untuk Antigravity

Penggunaan:
  mgy [subperintah] [opsi]

Subperintah Umum:
  run (bawaan)      Mulai layanan gateway (LAN langsung + terowongan HTTPS khusus Cloudflare)
  hub               Mulai atau kelola klaster Hub multi-host (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Mulai mgy sebagai node LAN dan gabung ke Hub (-hub/-code/-secret/-name)
  pair              Minta QR/tautan pemasangan baru atau kode konfirmasi Hub 6 karakter (-open / -png / -copy / -uri / -hub)
  url (web)         Lihat atau salin URL akses tetap Desktop Web / Mobile PWA (-c / -open / -plain / -pwa / -desktop)
  cockpit           Konfigurasi layanan laporan Cockpit & token secara interaktif (status/token/restart)
  cloudflare (cf)   Konfigurasi terowongan & domain Cloudflare secara interaktif (status/reset/enable)
  lan               Konfigurasi kebijakan keamanan pemasangan LAN secara interaktif (status/trust/pair)
  list              Tampilkan semua perangkat seluler yang terpasang dan diizinkan (online & offline)
  clear [all|id]    Cabut kredensial perangkat yang terpasang (mgy clear all atau mgy clear <device-id>)
  service           Pasang & kelola layanan latar belakang mulai otomatis asli (install/uninstall/start/stop/restart/status/logs)
  update            Periksa dan perbarui gateway mgy ke rilis terbaru (-check/-force/-version)
  status            Tampilkan status gateway, koneksi upstream, layanan, dan endpoint (--json / --no-service)
  stop              Hentikan gateway lokal yang sedang berjalan dengan aman (--json / --no-service)
  version           Tampilkan informasi versi saat ini (--json)
  help              Tampilkan pesan bantuan ini

Opsi Mulai Gateway (untuk mgy atau mgy run):
  -port <nomor>               Port dengar HTTP/WebSocket (bawaan: 58900, env: MULTIGRAVITY_PORT)
  -host <host/IP>             Alamat dengar (bawaan: "" semua antarmuka IPv4, atau dual-stack dengan -ipv6; 127.0.0.1 khusus lokal)
  -ipv6                       Aktifkan dual-stack IPv4/IPv6 untuk akses langsung IPv6 DDNS/Tailscale (bawaan: false, env: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <jalur-cert>      File sertifikat PEM HTTPS asli opsional (dengan -tls-key, env: MGY_TLS_CERT)
  -tls-key <jalur-kunci>      File kunci privat PEM HTTPS asli opsional (dukungan muat ulang ACME, env: MGY_TLS_KEY)
  -tls-port <nomor>           Port dengar khusus HTTPS asli (bawaan: 58943, env: MGY_TLS_PORT)
  -qr=<true|false>            Tampilkan kode QR pemasangan saat mulai (bawaan: true)
  -poll <detik>               Interval pemeriksaan kesehatan Antigravity (bawaan: 5 dtk)
  -ddns <domain/IP>           Domain DDNS publik atau alamat IP tetap
  -trust-lan=<true|false>     Percayai akses LAN tanpa kode pemasangan (bawaan: false, env: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>       Cegah tidur host hanya saat tugas berjalan (bawaan: true, env: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th> Bahasa antarmuka dan terminal (bawaan: deteksi bahasa sistem, env: MGY_LANG)
  -log-file <jalur-file>      Tambahkan log runtime dengan rotasi otomatis 10MB (env: MULTIGRAVITY_LOG_FILE)
  -cli                        Luncurkan & awasi Antigravity CLI otomatis (agy --csrf_token=<uuid-acak> remote-control serve, env: MGY_AUTO_START_CLI=1)
`, Version)
	} else if i18n.IsTh() {
		fmt.Printf(`Multigravity (mgy) %s - เกตเวย์มือถือแบบรวมสำหรับ Antigravity

วิธีใช้งาน:
  mgy [คำสั่งย่อย] [แฟล็ก]

คำสั่งย่อยทั่วไป:
  run (ค่าเริ่มต้น)  เริ่มบริการเกตเวย์ (เชื่อมต่อตรงผ่าน LAN + อุโมงค์ HTTPS เฉพาะ Cloudflare)
  hub               เริ่มหรือจัดการคลัสเตอร์ Hub หลายโฮสต์ (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              เริ่ม mgy เป็นโหนด LAN และเข้าร่วม Hub (-hub/-code/-secret/-name)
  pair              ขอคิวอาร์โค้ด/ลิงก์จับคู่ใหม่ หรือรหัสยืนยัน Hub 6 หลัก (-open / -png / -copy / -uri / -hub)
  url (web)         ดูหรือคัดลอกลิงก์ถาวรสำหรับ Desktop Web / PWA มือถือ (-c / -open / -plain / -pwa / -desktop)
  cockpit           ตั้งค่าบริการรายงาน Cockpit และโทเค็นแบบโต้ตอบ (status/token/restart)
  cloudflare (cf)   ตั้งค่าอุโมงค์และโดเมน Cloudflare แบบโต้ตอบ (status/reset/enable)
  lan               ตั้งค่านโยบายความปลอดภัยการจับคู่ LAN แบบโต้ตอบ (status/trust/pair)
  list              แสดงอุปกรณ์มือถือที่จับคู่และได้รับอนุญาตทั้งหมด (ออนไลน์และออฟไลน์)
  clear [all|id]    เพิกถอนสิทธิ์อุปกรณ์ที่จับคู่ไว้ (mgy clear all หรือ mgy clear <device-id>)
  service           ติดตั้งและจัดการบริการพื้นหลังเริ่มอัตโนมัติของระบบ (install/uninstall/start/stop/restart/status/logs)
  update            ตรวจสอบและอัปเดตเกตเวย์ mgy เป็นเวอร์ชันล่าสุด (-check/-force/-version)
  status            ดูสถานะเกตเวย์ การเชื่อมต่อ Antigravity บริการพื้นหลัง และเอนด์พอยต์ (--json / --no-service)
  stop              หยุดเกตเวย์บนเครื่องที่กำลังทำงานอยู่อย่างปลอดภัย (--json / --no-service)
  version           แสดงข้อมูลเวอร์ชันปัจจุบัน (--json)
  help              แสดงข้อความช่วยเหลือนี้

แฟล็กเริ่มการทำงานเกตเวย์ (สำหรับ mgy หรือ mgy run):
  -port <หมายเลข>             พอร์ตฟัง HTTP/WebSocket (ค่าเริ่มต้น: 58900, env: MULTIGRAVITY_PORT)
  -host <โฮสต์/IP>            แอดเดรสรับฟัง (ค่าเริ่มต้น: "" ทุกอินเทอร์เฟซ IPv4 หรือสองสแต็กด้วย -ipv6; 127.0.0.1 เฉพาะในเครื่อง)
  -ipv6                       เปิดการรับฟังสองสแต็ก IPv4/IPv6 สำหรับการเชื่อมต่อตรง IPv6 DDNS/Tailscale (ค่าเริ่มต้น: false, env: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <เส้นทางใบรับรอง> ไฟล์ใบรับรอง PEM HTTPS เนทีฟ (ใช้คู่กับ -tls-key, env: MGY_TLS_CERT)
  -tls-key <เส้นทางคีย์>      ไฟล์คีย์ส่วนตัว PEM HTTPS เนทีฟ (รองรับรีโหลด ACME อัตโนมัติ, env: MGY_TLS_KEY)
  -tls-port <หมายเลข>         พอร์ตเฉพาะสำหรับ HTTPS เนทีฟ (ค่าเริ่มต้น: 58943, env: MGY_TLS_PORT)
  -qr=<true|false>            แสดงคิวอาร์โค้ดจับคู่เมื่อเริ่มทำงาน (ค่าเริ่มต้น: true)
  -poll <วินาที>              ช่วงเวลาตรวจสอบสถานะ Antigravity (ค่าเริ่มต้น: 5 วินาที)
  -ddns <โดเมน/IP>            โดเมน DDNS สาธารณะหรือ IP คงที่
  -trust-lan=<true|false>     เชื่อถือการเข้าถึง LAN โดยไม่ต้องใช้รหัสจับคู่ (ค่าเริ่มต้น: false, env: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>       ป้องกันเครื่องโฮสต์พักเครื่องเฉพาะขณะมีงานทำงานอยู่ (ค่าเริ่มต้น: true, env: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th> ภาษาอินเทอร์เฟซและเทอร์มินัล (ค่าเริ่มต้น: ตามภาษาของระบบ, env: MGY_LANG)
  -log-file <เส้นทางไฟล์>      เขียนบันทึกการทำงานต่อท้ายไฟล์พร้อมหมุนเวียนทุก 10MB (env: MULTIGRAVITY_LOG_FILE)
  -cli                        เปิดและดูแล Antigravity CLI อัตโนมัติ (agy --csrf_token=<random-uuid> remote-control serve, env: MGY_AUTO_START_CLI=1)
`, Version)
	} else {
		fmt.Printf(`Multigravity (mgy) %s - Unified Mobile Gateway for Antigravity

Usage:
  mgy [subcommand] [flags]

Common Subcommands:
  run (default)     Start gateway service (Direct LAN + Cloudflare exclusive HTTPS tunnel)
  hub               Start or manage unified Hub multi-host cluster (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Start mgy as a LAN node and join a Hub (-hub/-code/-secret/-name)
  pair              Request a new pairing QR/link or 6-char Hub confirmation code (-open / -png / -copy / -uri / -hub)
  url (web)         Show or copy fixed Desktop Web / Mobile PWA access URLs (-c / -open / -plain / -pwa / -desktop)
  cockpit           Interactively configure Cockpit report service & token (supports status/token/restart)
  cloudflare (cf)   Interactively configure Cloudflare tunnel & domain (supports status/reset/enable)
  lan               Interactively configure LAN pairing security policy (supports status/trust/pair)
  list              List all paired and authorized mobile devices (online & offline)
  clear [all|id]    Revoke paired device credentials (supports: mgy clear all or mgy clear <device-id>)
  service           Install & manage native auto-start background service (install/uninstall/start/stop/restart/status/logs)
  update            Check and update mgy gateway to the latest release (supports -check/-force/-version)
  status            Inspect gateway health, upstream connection, service, and endpoints (--json / --no-service)
  stop              Gracefully stop the running local gateway (--json / --no-service)
  version           Show current version information (--json)
  help              Show this help message

Gateway Startup Flags (for mgy or mgy run):
  -port <number>              HTTP/WebSocket listening port (default: 58900, env: MULTIGRAVITY_PORT)
  -host <host/IP>             Listening address (default: "" binds all IPv4 interfaces, or dual-stack with -ipv6; 127.0.0.1 for local only)
  -ipv6                       Enable IPv4/IPv6 dual-stack listening for IPv6 proxy/DDNS/Tailscale direct access (default: false, env: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <cert-path>       Optional native HTTPS PEM cert file (pair with -tls-key for dedicated HTTPS port, env: MGY_TLS_CERT)
  -tls-key <key-path>         Optional native HTTPS PEM private key file (supports ACME auto-reload, env: MGY_TLS_KEY)
  -tls-port <number>          Dedicated native HTTPS listening port (default: 58943, env: MGY_TLS_PORT)
  -qr=<true|false>            Print pairing QR code on startup (default: true)
  -poll <seconds>             Antigravity instance health check polling interval (default: 5s)
  -ddns <domain/IP>           Public DDNS domain or fixed IP address
  -trust-lan=<true|false>     Trust LAN access without pairing code (default: false, env: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>       Prevent host idle sleep only while tasks run (default: true, env: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th> Interface and terminal language (default: auto-detect system locale, env: MGY_LANG)
  -log-file <file-path>       Append runtime logs with automatic 10MB rotation (env: MULTIGRAVITY_LOG_FILE)
  -cli                        Auto-launch & supervise Antigravity CLI (agy --csrf_token=<random-uuid> remote-control serve, env: MGY_AUTO_START_CLI=1)
`, Version)
	}
}

func runPairCmd(args []string) {
	fs := flag.NewFlagSet("pair", flag.ExitOnError)
	port := defaultPort()
	portFlag := fs.Int("port", port, i18n.T14(
		"网关端口", "閘道連接埠", "Gateway port", "ゲートウェイポート", "Gateway portu",
		"Cổng Gateway", "게이트웨이 포트", "Porta do Gateway", "Порт шлюза", "Puerto del Gateway", "Gateway-Port",
		"Port de la passerelle", "Port Gateway", "พอร์ตเกตเวย์",
	))
	copyFlag := fs.Bool("copy", false, i18n.T14(
		"将生成的配对链接复制到系统剪贴板",
		"將產生的配對連結複製到系統剪貼簿",
		"Copy the generated pairing URI to the system clipboard",
		"生成したペアリング URI をクリップボードにコピー",
		"Oluşturulan eşleştirme URI'sini sistem panosuna kopyala",
		"Sao chép URI ghép nối vừa tạo vào bảng nhớ tạm",
		"생성된 페어링 URI를 시스템 클립보드에 복사",
		"Copiar o URI de pareamento gerado para a área de transferência",
		"Скопировать сгенерированный URI сопряжения в буфер обмена",
		"Copiar el URI de vinculación generado al portapapeles",
		"Erzeugten Kopplungs-URI in die Zwischenablage kopieren",
		"Copier l'URI d'appairage générée dans le presse-papiers",
		"Salin URI pemasangan yang dihasilkan ke papan klip sistem",
		"คัดลอก URI จับคู่ที่สร้างขึ้นไปยังคลิปบอร์ดของระบบ",
	))
	copyShortFlag := fs.Bool("c", false, i18n.T14(
		"-copy 的简写", "-copy 的簡寫", "Shorthand for -copy", "-copy の省略形", "-copy kısaltması",
		"Viết tắt cho -copy", "-copy의 축약형", "Atalho para -copy", "Сокращение для -copy", "Abreviatura de -copy", "Kurzform für -copy",
		"Raccourci pour -copy", "Singkatan untuk -copy", "ตัวย่อของ -copy",
	))
	uriOnlyFlag := fs.Bool("uri", false, i18n.T14(
		"仅输出纯净单行配对 URI（不打印二维码）",
		"僅輸出純淨單行配對 URI（不列印 QR Code）",
		"Print only the raw single-line pairing URI without the QR code",
		"QR コードを出力せず 1 行のペアリング URI のみを表示",
		"QR kodu olmadan yalnızca tek satır eşleştirme URI'sini yazdır",
		"Chỉ in một dòng URI ghép nối thuần (không in mã QR)",
		"QR 코드 없이 한 줄 페어링 URI만 출력",
		"Imprimir apenas o URI de pareamento em linha única (sem QR code)",
		"Вывести только одну строку URI сопряжения без QR-кода",
		"Imprimir solo el URI de vinculación en una línea sin código QR",
		"Nur den einzeiligen Kopplungs-URI ohne QR-Code ausgeben",
		"Afficher uniquement l'URI d'appairage sur une ligne sans QR code",
		"Hanya cetak URI pemasangan satu baris tanpa kode QR",
		"แสดงเฉพาะ URI จับคู่บรรทัดเดียวโดยไม่แสดงคิวอาร์โค้ด",
	))
	openFlag := fs.Bool("open", false, i18n.T14(
		"在本地默认浏览器打开离线高清矢量配对二维码页（免疫终端字体与行高失真）",
		"在本機預設瀏覽器開啟離線高畫質向量配對 QR Code 頁（不受終端機字型與行高失真影響）",
		"Generate a local offline vector QR card and open it in the default browser",
		"オフライン高精細ベクター QR カードを生成して既定ブラウザで開く",
		"Yerel çevrimdışı vektör QR kartı oluştur ve varsayılan tarayıcıda aç",
		"Tạo thẻ QR vector ngoại tuyến và mở trong trình duyệt mặc định",
		"오프라인 벡터 QR 카드를 생성해 기본 브라우저에서 열기",
		"Gerar um cartão QR vetorial offline e abrir no navegador padrão",
		"Создать локальную офлайн-страницу с векторным QR-кодом и открыть в браузере",
		"Generar una tarjeta QR vectorial sin conexión y abrirla en el navegador predeterminado",
		"Lokale Offline-Vektor-QR-Karte erzeugen und im Standardbrowser öffnen",
		"Générer une carte QR vectorielle hors ligne et l'ouvrir dans le navigateur par défaut",
		"Buat kartu QR vektor offline lokal dan buka di browser bawaan",
		"สร้างการ์ด QR เวกเตอร์ออฟไลน์และเปิดในเบราว์เซอร์เริ่มต้น",
	))
	pngFlag := fs.String("png", "", i18n.T14(
		"将高清配对二维码保存为本地 PNG 图片文件（如 ~/.multigravity/pair-qr.png）",
		"將高畫質配對 QR Code 儲存為本機 PNG 圖片檔案（如 ~/.multigravity/pair-qr.png）",
		"Save a crisp pairing QR code PNG image to the specified local path",
		"高精細なペアリング QR コード PNG 画像を指定パスに保存",
		"Net bir eşleştirme QR kodu PNG görselini belirtilen yerel yola kaydet",
		"Lưu hình ảnh PNG mã QR ghép nối rõ nét vào đường dẫn chỉ định",
		"선명한 페어링 QR 코드 PNG 이미지를 지정 경로에 저장",
		"Salvar uma imagem PNG nítida do QR code de pareamento no caminho indicado",
		"Сохранить чёткий PNG с QR-кодом сопряжения по указанному пути",
		"Guardar una imagen PNG nítida del código QR de vinculación en la ruta indicada",
		"Scharfes PNG des Kopplungs-QR-Codes unter dem angegebenen Pfad speichern",
		"Enregistrer une image PNG nette du QR code d'appairage à l'emplacement indiqué",
		"Simpan gambar PNG kode QR pemasangan yang tajam ke jalur lokal yang ditentukan",
		"บันทึกภาพ PNG คิวอาร์โค้ดจับคู่ความคมชัดสูงไปยังเส้นทางที่ระบุ",
	))
	hubFlag := fs.Bool("hub", false, i18n.T14(
		"签发 6 位局域网 Hub 二次确认码（用于将本机接入 mgy hub）",
		"簽發 6 位區域網路 Hub 二次確認碼（用於將本機接入 mgy hub）",
		"Issue a 6-char LAN Hub confirmation code to pair this host with mgy hub",
		"このホストを mgy hub に接続するための 6 文字 LAN Hub 確認コードを発行",
		"Bu ana bilgisayarı mgy hub ile eşleştirmek için 6 karakterli LAN Hub onay kodu üret",
		"Cấp mã xác nhận LAN Hub 6 ký tự để ghép máy này vào mgy hub",
		"이 호스트를 mgy hub에 페어링하기 위한 6자리 LAN Hub 확인 코드 발급",
		"Emitir um código de confirmação LAN Hub de 6 caracteres para parear este host ao mgy hub",
		"Выдать 6-значный код подтверждения LAN Hub для подключения этого хоста к mgy hub",
		"Emitir un código de confirmación LAN Hub de 6 caracteres para vincular este equipo con mgy hub",
		"6-stelligen LAN-Hub-Bestätigungscode zum Koppeln dieses Hosts mit mgy hub ausstellen",
		"Générer un code de confirmation LAN Hub à 6 caractères pour appairer cet hôte avec mgy hub",
		"Terbitkan kode konfirmasi LAN Hub 6 karakter untuk memasangkan host ini ke mgy hub",
		"ออกรหัสยืนยัน LAN Hub 6 หลักเพื่อจับคู่เครื่องนี้กับ mgy hub",
	))
	_ = fs.Parse(args)

	targetPort := *portFlag
	shouldCopy := *copyFlag || *copyShortFlag
	uriOnly := *uriOnlyFlag
	shouldOpen := *openFlag
	pngPath := strings.TrimSpace(*pngFlag)

	adminToken := auth.GetAdminToken()
	if adminToken == "" {
		if path, _, err := auth.EnsureAdminToken(false); err == nil && path != "" {
			if b, err := os.ReadFile(path); err == nil {
				adminToken = strings.TrimSpace(string(b))
			}
		}
	}

	client := &http.Client{
		Timeout:   3 * time.Second,
		Transport: localtls.NewLoopbackTransport(), // SEC-AUDIT M-2: gate InsecureSkipVerify to loopback only
	}

	if *hubFlag {
		u := fmt.Sprintf("http://%s:%d/api/v1/hub/pair-code", localControlHost(), targetPort)
		req, err := http.NewRequest(http.MethodPost, u, nil)
		if err != nil {
			fmt.Fprint(os.Stderr, i18n.Sprintf14(
				"❌ 创建请求失败: %v\n",
				"❌ 建立請求失敗: %v\n",
				"❌ Failed to create request: %v\n",
				"❌ リクエストの作成に失敗しました: %v\n",
				"❌ İstek oluşturulamadı: %v\n",
				"❌ Tạo yêu cầu thất bại: %v\n",
				"❌ 요청 생성 실패: %v\n",
				"❌ Falha ao criar requisição: %v\n",
				"❌ Не удалось создать запрос: %v\n",
				"❌ No se pudo crear la solicitud: %v\n",
				"❌ Anfrage konnte nicht erstellt werden: %v\n",
				"❌ Échec de la création de la requête : %v\n",
				"❌ Gagal membuat permintaan: %v\n",
				"❌ สร้างคำขอไม่สำเร็จ: %v\n",
				err,
			))
			os.Exit(1)
		}
		if adminToken != "" {
			req.Header.Set("Authorization", "Bearer "+adminToken)
		}
		resp, err := client.Do(req)
		if err != nil {
			fmt.Fprint(os.Stderr, i18n.Sprintf14(
				"❌ 无法连接到网关 (端口 %d): %v\n",
				"❌ 無法連線到閘道 (連接埠 %d): %v\n",
				"❌ Unable to connect to gateway (port %d): %v\n",
				"❌ ゲートウェイ (ポート %d) に接続できません: %v\n",
				"❌ Gateway'e bağlanılamadı (port %d): %v\n",
				"❌ Không thể kết nối tới Gateway (cổng %d): %v\n",
				"❌ 게이트웨이에 연결할 수 없습니다 (포트 %d): %v\n",
				"❌ Não foi possível conectar ao Gateway (porta %d): %v\n",
				"❌ Не удалось подключиться к шлюзу (порт %d): %v\n",
				"❌ No se pudo conectar al Gateway (puerto %d): %v\n",
				"❌ Verbindung zum Gateway fehlgeschlagen (Port %d): %v\n",
				"❌ Impossible de se connecter à la passerelle (port %d) : %v\n",
				"❌ Tidak dapat terhubung ke gateway (port %d): %v\n",
				"❌ ไม่สามารถเชื่อมต่อเกตเวย์ได้ (พอร์ต %d): %v\n",
				targetPort, err,
			))
			fmt.Fprint(os.Stderr, i18n.T14(
				"   请确认网关是否已在运行 (启动命令: mgy 或 mgy run)\n",
				"   請確認閘道是否已在執行 (啟動指令: mgy 或 mgy run)\n",
				"   Please make sure the gateway is running (start with: mgy or mgy run)\n",
				"   ゲートウェイが起動しているか確認してください (起動コマンド: mgy または mgy run)\n",
				"   Lütfen Gateway'in çalıştığından emin olun (başlatma komutu: mgy veya mgy run)\n",
				"   Hãy đảm bảo Gateway đang chạy (khởi động bằng: mgy hoặc mgy run)\n",
				"   게이트웨이가 실행 중인지 확인하세요 (시작 명령: mgy 또는 mgy run)\n",
				"   Verifique se o Gateway está em execução (inicie com: mgy ou mgy run)\n",
				"   Убедитесь, что шлюз запущен (команда запуска: mgy или mgy run)\n",
				"   Asegúrate de que el Gateway esté en ejecución (inicia con: mgy o mgy run)\n",
				"   Stelle sicher, dass das Gateway läuft (Startbefehl: mgy oder mgy run)\n",
				"   Assurez-vous que la passerelle est en cours d'exécution (lancez avec : mgy ou mgy run)\n",
				"   Pastikan gateway sedang berjalan (mulai dengan: mgy atau mgy run)\n",
				"   กรุณาตรวจสอบว่าเกตเวย์กำลังทำงานอยู่ (เริ่มด้วย: mgy หรือ mgy run)\n",
			))
			os.Exit(1)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		if resp.StatusCode != http.StatusOK {
			fmt.Fprint(os.Stderr, i18n.Sprintf14(
				"❌ 签发 Hub 确认码失败 (HTTP %d): %s\n",
				"❌ 簽發 Hub 確認碼失敗 (HTTP %d): %s\n",
				"❌ Failed to issue Hub confirmation code (HTTP %d): %s\n",
				"❌ Hub 確認コードの発行に失敗しました (HTTP %d): %s\n",
				"❌ Hub onay kodu üretilemedi (HTTP %d): %s\n",
				"❌ Cấp mã xác nhận Hub thất bại (HTTP %d): %s\n",
				"❌ Hub 확인 코드 발급 실패 (HTTP %d): %s\n",
				"❌ Falha ao emitir código de confirmação do Hub (HTTP %d): %s\n",
				"❌ Не удалось выдать код подтверждения Hub (HTTP %d): %s\n",
				"❌ No se pudo emitir el código de confirmación del Hub (HTTP %d): %s\n",
				"❌ Hub-Bestätigungscode konnte nicht erstellt werden (HTTP %d): %s\n",
				"❌ Échec de la génération du code de confirmation Hub (HTTP %d) : %s\n",
				"❌ Gagal menerbitkan kode konfirmasi Hub (HTTP %d): %s\n",
				"❌ ออกรหัสยืนยัน Hub ไม่สำเร็จ (HTTP %d): %s\n",
				resp.StatusCode, strings.TrimSpace(string(body)),
			))
			os.Exit(1)
		}
		var codeResp hub.HubPairCodeResponse
		if err := json.Unmarshal(body, &codeResp); err != nil {
			fmt.Fprint(os.Stderr, i18n.Sprintf14(
				"❌ 解析返回失败: %v\n",
				"❌ 解析回應失敗: %v\n",
				"❌ Failed to parse response: %v\n",
				"❌ レスポンスの解析に失敗しました: %v\n",
				"❌ Yanıt ayrıştırılamadı: %v\n",
				"❌ Phân tích phản hồi thất bại: %v\n",
				"❌ 응답 파싱 실패: %v\n",
				"❌ Falha ao analisar resposta: %v\n",
				"❌ Не удалось разобрать ответ: %v\n",
				"❌ No se pudo analizar la respuesta: %v\n",
				"❌ Antwort konnte nicht geparst werden: %v\n",
				"❌ Échec de l'analyse de la réponse : %v\n",
				"❌ Gagal mengurai respons: %v\n",
				"❌ แปลงข้อมูลการตอบกลับไม่สำเร็จ: %v\n",
				err,
			))
			os.Exit(1)
		}
		target := codeResp.LANURL
		if target == "" {
			target = codeResp.NodeName
		}
		if uriOnly {
			fmt.Println(codeResp.Code)
		} else {
			fmt.Println()
			fmt.Println("  ==================================================================")
			fmt.Print(i18n.Sprintf14(
				"    🔐 Hub 局域网接入确认码 (%s)\n    确认码:  %s   (%d 秒内有效，限试 3 次)\n    在 Hub 端运行:  mgy hub pair %s -code %s\n",
				"    🔐 Hub 區域網路連線確認碼 (%s)\n    確認碼:  %s   (%d 秒內有效，限試 3 次)\n    在 Hub 端執行:  mgy hub pair %s -code %s\n",
				"    🔐 LAN Hub Confirmation Code (%s)\n    Code:  %s   (Valid %ds, max 3 tries)\n    Run on Hub:  mgy hub pair %s -code %s\n",
				"    🔐 LAN Hub 確認コード (%s)\n    コード:  %s   (%d 秒間有効・最大 3 回)\n    Hub 側で実行:  mgy hub pair %s -code %s\n",
				"    🔐 Yerel Ağ Hub Onay Kodu (%s)\n    Kod:  %s   (%d sn geçerli, en fazla 3 deneme)\n    Hub üzerinde çalıştırın:  mgy hub pair %s -code %s\n",
				"    🔐 Mã xác nhận LAN Hub (%s)\n    Mã:  %s   (Hiệu lực %d giây, tối đa 3 lần thử)\n    Chạy trên Hub:  mgy hub pair %s -code %s\n",
				"    🔐 LAN Hub 확인 코드 (%s)\n    코드:  %s   (%d초 유효, 최대 3회 시도)\n    Hub에서 실행:  mgy hub pair %s -code %s\n",
				"    🔐 Código de confirmação LAN Hub (%s)\n    Código:  %s   (Válido por %ds, máx. 3 tentativas)\n    Execute no Hub:  mgy hub pair %s -code %s\n",
				"    🔐 Код подтверждения LAN Hub (%s)\n    Код:  %s   (действует %d с, макс. 3 попытки)\n    Выполните на Hub:  mgy hub pair %s -code %s\n",
				"    🔐 Código de confirmación LAN Hub (%s)\n    Código:  %s   (válido %d s, máx. 3 intentos)\n    Ejecuta en el Hub:  mgy hub pair %s -code %s\n",
				"    🔐 LAN-Hub-Bestätigungscode (%s)\n    Code:  %s   (gültig %d s, max. 3 Versuche)\n    Auf dem Hub ausführen:  mgy hub pair %s -code %s\n",
				"    🔐 Code de confirmation LAN Hub (%s)\n    Code :  %s   (valide %d s, 3 essais max)\n    Exécuter sur le Hub :  mgy hub pair %s -code %s\n",
				"    🔐 Kode Konfirmasi LAN Hub (%s)\n    Kode:  %s   (berlaku %d dtk, maks. 3 percobaan)\n    Jalankan di Hub:  mgy hub pair %s -code %s\n",
				"    🔐 รหัสยืนยัน LAN Hub (%s)\n    รหัส:  %s   (ใช้ได้ %d วินาที ลองได้สูงสุด 3 ครั้ง)\n    รันบน Hub:  mgy hub pair %s -code %s\n",
				codeResp.NodeName, codeResp.FormattedCode, codeResp.ExpiresIn, target, codeResp.Code,
			))
			fmt.Println("  ==================================================================")
			fmt.Println()
		}
		if shouldCopy {
			if err := copyTextToClipboard(codeResp.Code); err != nil {
				fmt.Fprintf(os.Stderr, i18n.T14(
					"  ⚠️  未能写入剪贴板: %v\n",
					"  ⚠️  無法寫入剪貼簿: %v\n",
					"  ⚠️  Could not copy to clipboard: %v\n",
					"  ⚠️  クリップボードにコピーできませんでした: %v\n",
					"  ⚠️  Panoya kopyalanamadı: %v\n",
					"  ⚠️  Không thể sao chép vào bảng nhớ tạm: %v\n",
					"  ⚠️  클립보드에 복사하지 못했습니다: %v\n",
					"  ⚠️  Não foi possível copiar para a área de transferência: %v\n",
					"  ⚠️  Не удалось скопировать в буфер обмена: %v\n",
					"  ⚠️  No se pudo copiar al portapapeles: %v\n",
					"  ⚠️  Konnte nicht in die Zwischenablage kopieren: %v\n",
					"  ⚠️  Impossible de copier dans le presse-papiers : %v\n",
					"  ⚠️  Tidak dapat menyalin ke papan klip: %v\n",
					"  ⚠️  ไม่สามารถคัดลอกไปยังคลิปบอร์ดได้: %v\n",
				), err)
			} else {
				fmt.Fprint(os.Stdout, i18n.T14(
					"  ✅ Hub 确认码已复制到剪贴板。\n\n",
					"  ✅ Hub 確認碼已複製到剪貼簿。\n\n",
					"  ✅ Hub confirmation code copied to clipboard.\n\n",
					"  ✅ Hub 確認コードをクリップボードにコピーしました。\n\n",
					"  ✅ Hub onay kodu panoya kopyalandı.\n\n",
					"  ✅ Đã sao chép mã xác nhận Hub vào bảng nhớ tạm.\n\n",
					"  ✅ Hub 확인 코드를 클립보드에 복사했습니다.\n\n",
					"  ✅ Código de confirmação do Hub copiado para a área de transferência.\n\n",
					"  ✅ Код подтверждения Hub скопирован в буфер обмена.\n\n",
					"  ✅ Código de confirmación del Hub copiado al portapapeles.\n\n",
					"  ✅ Hub-Bestätigungscode in die Zwischenablage kopiert.\n\n",
					"  ✅ Code de confirmation Hub copié dans le presse-papiers.\n\n",
					"  ✅ Kode konfirmasi Hub disalin ke papan klip.\n\n",
					"  ✅ คัดลอกรหัสยืนยัน Hub ไปยังคลิปบอร์ดแล้ว\n\n",
				))
			}
		}
		return
	}

	u := fmt.Sprintf("http://%s:%d/api/v1/auth/session", localControlHost(), targetPort)
	req, err := http.NewRequest(http.MethodPost, u, nil)
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf14(
			"❌ 创建请求失败: %v\n",
			"❌ 建立請求失敗: %v\n",
			"❌ Failed to create request: %v\n",
			"❌ リクエストの作成に失敗しました: %v\n",
			"❌ İstek oluşturulamadı: %v\n",
			"❌ Tạo yêu cầu thất bại: %v\n",
			"❌ 요청 생성 실패: %v\n",
			"❌ Falha ao criar requisição: %v\n",
			"❌ Не удалось создать запрос: %v\n",
			"❌ No se pudo crear la solicitud: %v\n",
			"❌ Anfrage konnte nicht erstellt werden: %v\n",
			"❌ Échec de la création de la requête : %v\n",
			"❌ Gagal membuat permintaan: %v\n",
			"❌ สร้างคำขอไม่สำเร็จ: %v\n",
			err,
		))
		os.Exit(1)
	}
	if adminToken != "" {
		req.Header.Set("Authorization", "Bearer "+adminToken)
	}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf14(
			"❌ 无法连接到网关 (端口 %d): %v\n",
			"❌ 無法連線到閘道 (連接埠 %d): %v\n",
			"❌ Unable to connect to gateway (port %d): %v\n",
			"❌ ゲートウェイ (ポート %d) に接続できません: %v\n",
			"❌ Gateway'e bağlanılamadı (port %d): %v\n",
			"❌ Không thể kết nối tới Gateway (cổng %d): %v\n",
			"❌ 게이트웨이에 연결할 수 없습니다 (포트 %d): %v\n",
			"❌ Não foi possível conectar ao Gateway (porta %d): %v\n",
			"❌ Не удалось подключиться к шлюзу (порт %d): %v\n",
			"❌ No se pudo conectar al Gateway (puerto %d): %v\n",
			"❌ Verbindung zum Gateway fehlgeschlagen (Port %d): %v\n",
			"❌ Impossible de se connecter à la passerelle (port %d) : %v\n",
			"❌ Tidak dapat terhubung ke gateway (port %d): %v\n",
			"❌ ไม่สามารถเชื่อมต่อเกตเวย์ได้ (พอร์ต %d): %v\n",
			targetPort, err,
		))
		fmt.Fprint(os.Stderr, i18n.T14(
			"   请确认网关是否已在运行 (启动命令: mgy 或 mgy run)\n",
			"   請確認閘道是否已在執行 (啟動指令: mgy 或 mgy run)\n",
			"   Please make sure the gateway is running (start with: mgy or mgy run)\n",
			"   ゲートウェイが起動しているか確認してください (起動コマンド: mgy または mgy run)\n",
			"   Lütfen Gateway'in çalıştığından emin olun (başlatma komutu: mgy veya mgy run)\n",
			"   Hãy đảm bảo Gateway đang chạy (khởi động bằng: mgy hoặc mgy run)\n",
			"   게이트웨이가 실행 중인지 확인하세요 (시작 명령: mgy 또는 mgy run)\n",
			"   Verifique se o Gateway está em execução (inicie com: mgy ou mgy run)\n",
			"   Убедитесь, что шлюз запущен (команда запуска: mgy или mgy run)\n",
			"   Asegúrate de que el Gateway esté en ejecución (inicia con: mgy o mgy run)\n",
			"   Stelle sicher, dass das Gateway läuft (Startbefehl: mgy oder mgy run)\n",
			"   Assurez-vous que la passerelle est en cours d'exécution (lancez avec : mgy ou mgy run)\n",
			"   Pastikan gateway sedang berjalan (mulai dengan: mgy atau mgy run)\n",
			"   กรุณาตรวจสอบว่าเกตเวย์กำลังทำงานอยู่ (เริ่มด้วย: mgy หรือ mgy run)\n",
		))
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		fmt.Fprint(os.Stderr, i18n.Sprintf14(
			"❌ 网关拒绝签发配对码 (HTTP %d): %s\n",
			"❌ 閘道拒絕簽發配對碼 (HTTP %d): %s\n",
			"❌ Gateway refused to issue pairing code (HTTP %d): %s\n",
			"❌ ゲートウェイがペアリングコードの発行を拒否しました (HTTP %d): %s\n",
			"❌ Gateway eşleştirme kodu üretmeyi reddetti (HTTP %d): %s\n",
			"❌ Gateway từ chối cấp mã ghép nối (HTTP %d): %s\n",
			"❌ 게이트웨이가 페어링 코드 발급을 거부했습니다 (HTTP %d): %s\n",
			"❌ O Gateway recusou emitir o código de pareamento (HTTP %d): %s\n",
			"❌ Шлюз отклонил выдачу кода сопряжения (HTTP %d): %s\n",
			"❌ El Gateway rechazó emitir el código de vinculación (HTTP %d): %s\n",
			"❌ Gateway hat die Ausgabe des Kopplungscodes abgelehnt (HTTP %d): %s\n",
			"❌ La passerelle a refusé de générer un code d'appairage (HTTP %d) : %s\n",
			"❌ Gateway menolak menerbitkan kode pemasangan (HTTP %d): %s\n",
			"❌ เกตเวย์ปฏิเสธการออกรหัสจับคู่ (HTTP %d): %s\n",
			resp.StatusCode, strings.TrimSpace(string(body)),
		))
		if resp.StatusCode == http.StatusUnauthorized {
			fmt.Fprint(os.Stderr, i18n.T14(
				"   提示: 请确认管理员令牌已配置在环境变量 MULTIGRAVITY_ADMIN_TOKEN 或 ~/.multigravity/admin_token。\n",
				"   提示: 請確認管理員權杖已設定在環境變數 MULTIGRAVITY_ADMIN_TOKEN 或 ~/.multigravity/admin_token。\n",
				"   Tip: Please ensure admin token is configured in MULTIGRAVITY_ADMIN_TOKEN or ~/.multigravity/admin_token.\n",
				"   ヒント: MULTIGRAVITY_ADMIN_TOKEN または ~/.multigravity/admin_token に管理者トークンが設定されているか確認してください。\n",
				"   İpucu: Yönetici Token'ının MULTIGRAVITY_ADMIN_TOKEN ortam değişkeninde veya ~/.multigravity/admin_token dosyasında tanımlı olduğundan emin olun.\n",
				"   Mẹo: Hãy kiểm tra token quản trị trong MULTIGRAVITY_ADMIN_TOKEN hoặc ~/.multigravity/admin_token.\n",
				"   팁: MULTIGRAVITY_ADMIN_TOKEN 환경 변수 또는 ~/.multigravity/admin_token에 관리자 토큰이 설정되어 있는지 확인하세요.\n",
				"   Dica: Verifique se o token de administrador está em MULTIGRAVITY_ADMIN_TOKEN ou ~/.multigravity/admin_token.\n",
				"   Совет: проверьте токен администратора в MULTIGRAVITY_ADMIN_TOKEN или ~/.multigravity/admin_token.\n",
				"   Consejo: verifica que el token de administrador esté en MULTIGRAVITY_ADMIN_TOKEN o ~/.multigravity/admin_token.\n",
				"   Tipp: Prüfe, ob das Admin-Token in MULTIGRAVITY_ADMIN_TOKEN oder ~/.multigravity/admin_token gesetzt ist.\n",
				"   Astuce : vérifiez que le jeton d'administration est défini dans MULTIGRAVITY_ADMIN_TOKEN ou ~/.multigravity/admin_token.\n",
				"   Tip: Pastikan token admin sudah diatur di MULTIGRAVITY_ADMIN_TOKEN atau ~/.multigravity/admin_token.\n",
				"   เคล็ดลับ: กรุณาตรวจสอบว่าได้ตั้งค่าโทเค็นผู้ดูแลใน MULTIGRAVITY_ADMIN_TOKEN หรือ ~/.multigravity/admin_token แล้ว\n",
			))
		}
		os.Exit(1)
	}

	var sessionResp struct {
		Code      string    `json:"code"`
		URI       string    `json:"uri"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&sessionResp); err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf14(
			"❌ 解析网关返回失败: %v\n",
			"❌ 解析閘道回應失敗: %v\n",
			"❌ Failed to parse gateway response: %v\n",
			"❌ ゲートウェイ応答の解析に失敗しました: %v\n",
			"❌ Gateway yanıtı ayrıştırılamadı: %v\n",
			"❌ Phân tích phản hồi từ Gateway thất bại: %v\n",
			"❌ 게이트웨이 응답 파싱 실패: %v\n",
			"❌ Falha ao analisar resposta do Gateway: %v\n",
			"❌ Не удалось разобрать ответ шлюза: %v\n",
			"❌ No se pudo analizar la respuesta del Gateway: %v\n",
			"❌ Gateway-Antwort konnte nicht geparst werden: %v\n",
			"❌ Échec de l'analyse de la réponse de la passerelle : %v\n",
			"❌ Gagal mengurai respons gateway: %v\n",
			"❌ แปลงข้อมูลการตอบกลับจากเกตเวย์ไม่สำเร็จ: %v\n",
			err,
		))
		os.Exit(1)
	}

	outputPairingSessionWithOptions(os.Stdout, os.Stderr, pairingOutputOptions{
		Code:        sessionResp.Code,
		URI:         sessionResp.URI,
		ExpiresAt:   sessionResp.ExpiresAt,
		URIOnly:     uriOnly,
		CopyClip:    shouldCopy,
		OpenBrowser: shouldOpen,
		PNGPath:     pngPath,
		DataDir:     config.GetDataDir(),
		IsTTY:       isInteractiveFile(os.Stdout),
		CopyFn:      copyTextToClipboard,
		OpenFn:      openLocalFileInBrowser,
	})
}

func outputPairingSession(
	out io.Writer,
	errOut io.Writer,
	code string,
	uri string,
	uriOnly bool,
	copyClip bool,
	copyFn func(string) error,
) {
	outputPairingSessionWithOptions(out, errOut, pairingOutputOptions{
		Code:     code,
		URI:      uri,
		URIOnly:  uriOnly,
		CopyClip: copyClip,
		IsTTY:    out == os.Stdout && isInteractiveFile(os.Stdout),
		CopyFn:   copyFn,
	})
}

func runListCmd(args []string) {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	port := defaultPort()
	portFlag := fs.Int("port", port, i18n.T14(
		"网关端口", "閘道連接埠", "Gateway port", "ゲートウェイポート", "Gateway portu",
		"Cổng Gateway", "게이트웨이 포트", "Porta do Gateway", "Порт шлюза", "Puerto del Gateway", "Gateway-Port",
		"Port de la passerelle", "Port Gateway", "พอร์ตเกตเวย์",
	))
	_ = fs.Parse(args)

	targetPort := *portFlag
	adminToken := auth.GetAdminToken()
	if adminToken == "" {
		if path, _, err := auth.EnsureAdminToken(false); err == nil && path != "" {
			if b, err := os.ReadFile(path); err == nil {
				adminToken = strings.TrimSpace(string(b))
			}
		}
	}

	urlStr := fmt.Sprintf("http://%s:%d/api/v1/devices", localControlHost(), targetPort)

	var devices []auth.PairedDevice
	online := false
	mode := i18n.T14(
		"离线模式 (直接读取本地凭据)",
		"離線模式 (直接讀取本機憑證)",
		"Offline mode (direct read from local credentials)",
		"オフラインモード (ローカル資格情報を直接読込)",
		"Çevrimdışı mod (yerel kimlik bilgileri doğrudan okundu)",
		"Chế độ ngoại tuyến (đọc trực tiếp từ thông tin xác thực cục bộ)",
		"오프라인 모드 (로컬 자격 증명 직접 읽기)",
		"Modo offline (leitura direta das credenciais locais)",
		"Офлайн-режим (чтение локальных учётных данных)",
		"Modo sin conexión (lectura directa de credenciales locales)",
		"Offlinemodus (direktes Lesen lokaler Zugangsdaten)",
		"Mode hors ligne (lecture directe des identifiants locaux)",
		"Mode offline (membaca langsung kredensial lokal)",
		"โหมดออฟไลน์ (อ่านข้อมูลรับรองจากเครื่องโดยตรง)",
	)

	client := &http.Client{
		Timeout:   2 * time.Second,
		Transport: localtls.NewLoopbackTransport(), // SEC-AUDIT M-2: gate InsecureSkipVerify to loopback only
	}
	req, _ := http.NewRequest(http.MethodGet, urlStr, nil)
	if adminToken != "" {
		req.Header.Set("Authorization", "Bearer "+adminToken)
	}

	if resp, err := client.Do(req); err == nil {
		if resp.StatusCode == http.StatusOK {
			online = true
			mode = i18n.T14(
				"在线模式 (网关实时探测)",
				"線上模式 (閘道即時偵測)",
				"Online mode (connected to running gateway)",
				"オンラインモード (稼働中ゲートウェイに接続)",
				"Çevrimiçi mod (çalışan Gateway'e bağlı)",
				"Chế độ trực tuyến (đã kết nối Gateway đang chạy)",
				"온라인 모드 (실행 중인 게이트웨이에 연결됨)",
				"Modo online (conectado ao Gateway em execução)",
				"Онлайн-режим (подключено к работающему шлюзу)",
				"Modo en línea (conectado al Gateway en ejecución)",
				"Onlinemodus (mit laufendem Gateway verbunden)",
				"Mode en ligne (connecté à la passerelle active)",
				"Mode online (terhubung ke gateway yang berjalan)",
				"โหมดออนไลน์ (เชื่อมต่อกับเกตเวย์ที่ทำงานอยู่)",
			)
			_ = json.NewDecoder(resp.Body).Decode(&devices)
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}
	if !online {
		store, err := auth.NewAuthStore("")
		if err == nil {
			defer store.Close()
			devices = store.ListDevices()
		}
	}

	printDeviceTable(devices, mode)
}

func printDeviceTable(devices []auth.PairedDevice, mode string) {
	fmt.Println("========================================================================================================")
	if len(devices) == 0 {
		fmt.Print(i18n.Sprintf14(
			"ℹ️  当前暂无已配对设备 (%s)\n",
			"ℹ️  目前尚無已配對裝置 (%s)\n",
			"ℹ️  No paired devices found (%s)\n",
			"ℹ️  ペアリング済みデバイスはありません (%s)\n",
			"ℹ️  Eşleştirilmiş cihaz bulunamadı (%s)\n",
			"ℹ️  Chưa có thiết bị nào được ghép nối (%s)\n",
			"ℹ️  페어링된 기기가 없습니다 (%s)\n",
			"ℹ️  Nenhum dispositivo pareado encontrado (%s)\n",
			"ℹ️  Сопряжённых устройств нет (%s)\n",
			"ℹ️  No se encontraron dispositivos vinculados (%s)\n",
			"ℹ️  Keine gekoppelten Geräte gefunden (%s)\n",
			"ℹ️  Aucun appareil appairé trouvé (%s)\n",
			"ℹ️  Tidak ada perangkat terpasang (%s)\n",
			"ℹ️  ไม่พบอุปกรณ์ที่จับคู่ไว้ (%s)\n",
			mode,
		))
		fmt.Println(i18n.T14(
			"💡 提示: 执行 mgy pair 可生成配对二维码与扫码链接。",
			"💡 提示: 執行 mgy pair 可產生配對 QR Code 與掃碼連結。",
			"💡 Tip: Run 'mgy pair' to generate a pairing QR code and link.",
			"💡 ヒント: 'mgy pair' でペアリング QR コードとリンクを生成できます。",
			"💡 İpucu: Eşleştirme QR kodu ve bağlantısı oluşturmak için 'mgy pair' çalıştırın.",
			"💡 Mẹo: Chạy 'mgy pair' để tạo mã QR và liên kết ghép nối.",
			"💡 팁: 'mgy pair'를 실행해 페어링 QR 코드와 링크를 생성할 수 있습니다.",
			"💡 Dica: Execute 'mgy pair' para gerar um QR code e link de pareamento.",
			"💡 Совет: выполните 'mgy pair', чтобы создать QR-код и ссылку сопряжения.",
			"💡 Consejo: ejecuta 'mgy pair' para generar un código QR y enlace de vinculación.",
			"💡 Tipp: Führe 'mgy pair' aus, um einen Kopplungs-QR-Code und Link zu erzeugen.",
			"💡 Astuce : exécutez 'mgy pair' pour générer un QR code et un lien d'appairage.",
			"💡 Tip: Jalankan 'mgy pair' untuk membuat kode QR dan tautan pemasangan.",
			"💡 เคล็ดลับ: รัน 'mgy pair' เพื่อสร้างคิวอาร์โค้ดและลิงก์จับคู่",
		))
		fmt.Println("========================================================================================================")
		return
	}

	fmt.Print(i18n.Sprintf14(
		"📱 Multigravity 已配对设备列表 (共 %d 台 | %s)\n",
		"📱 Multigravity 已配對裝置清單 (共 %d 台 | %s)\n",
		"📱 Multigravity Paired Devices (%d total | %s)\n",
		"📱 Multigravity ペアリング済みデバイス一覧 (計 %d 台 | %s)\n",
		"📱 Multigravity Eşleştirilmiş Cihazlar (Toplam %d | %s)\n",
		"📱 Thiết bị đã ghép nối Multigravity (Tổng %d | %s)\n",
		"📱 Multigravity 페어링된 기기 목록 (총 %d대 | %s)\n",
		"📱 Dispositivos pareados no Multigravity (Total: %d | %s)\n",
		"📱 Сопряжённые устройства Multigravity (всего %d | %s)\n",
		"📱 Dispositivos vinculados de Multigravity (total: %d | %s)\n",
		"📱 Gekoppelte Multigravity-Geräte (gesamt %d | %s)\n",
		"📱 Appareils appairés Multigravity (%d au total | %s)\n",
		"📱 Perangkat Terpasang Multigravity (total %d | %s)\n",
		"📱 อุปกรณ์ที่จับคู่กับ Multigravity (ทั้งหมด %d เครื่อง | %s)\n",
		len(devices), mode,
	))
	fmt.Println("========================================================================================================")

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, i18n.T14(
		"设备 ID\t设备名称\t平台\t首次配对时间\t最后活跃时间\t最后 IP",
		"裝置 ID\t裝置名稱\t平台\t首次配對時間\t最後活躍時間\t最後 IP",
		"DEVICE ID\tDEVICE NAME\tPLATFORM\tFIRST PAIRED\tLAST ACTIVE\tLAST IP",
		"デバイス ID\tデバイス名\tプラットフォーム\t初回ペアリング\t最終アクティブ\t最終 IP",
		"CİHAZ ID\tCİHAZ ADI\tPLATFORM\tİLK EŞLEŞTİRME\tSON AKTİF\tSON IP",
		"ID THIẾT BỊ\tTÊN THIẾT BỊ\tNỀN TẢNG\tGHÉP NỐI LẦN ĐẦU\tHOẠT ĐỘNG CUỐI\tIP CUỐI",
		"기기 ID\t기기 이름\t플랫폼\t최초 페어링\t최근 활동\t최근 IP",
		"ID DO DISPOSITIVO\tNOME\tPLATAFORMA\tPRIMEIRO PAREAMENTO\tÚLTIMA ATIVIDADE\tÚLTIMO IP",
		"ID УСТРОЙСТВА\tИМЯ\tПЛАТФОРМА\tПЕРВОЕ СОПРЯЖЕНИЕ\tПОСЛЕДНЯЯ АКТИВНОСТЬ\tПОСЛЕДНИЙ IP",
		"ID DE DISPOSITIVO\tNOMBRE\tPLATAFORMA\tPRIMERA VINCULACIÓN\tÚLTIMA ACTIVIDAD\tÚLTIMA IP",
		"GERÄTE-ID\tGERÄTENAME\tPLATTFORM\tERSTE KOPPLUNG\tZULETZT AKTIV\tLETZTE IP",
		"ID APPAREIL\tNOM APPAREIL\tPLATEFORME\tPREMIER APPAIRAGE\tDERNIÈRE ACTIVITÉ\tDERNIÈRE IP",
		"ID PERANGKAT\tNAMA PERANGKAT\tPLATFORM\tTERPASANG PERTAMA\tAKTIF TERAKHIR\tIP TERAKHIR",
		"รหัสอุปกรณ์\tชื่ออุปกรณ์\tแพลตฟอร์ม\tจับคู่ครั้งแรก\tใช้งานล่าสุด\tIP ล่าสุด",
	))
	fmt.Fprintln(w, "-------\t-----------\t--------\t------------\t------------\t-------")
	for _, dev := range devices {
		created := "-"
		if !dev.CreatedAt.IsZero() {
			created = dev.CreatedAt.Format("2006-01-02 15:04:05")
		}
		lastSeen := "-"
		if !dev.LastSeenAt.IsZero() {
			lastSeen = dev.LastSeenAt.Format("2006-01-02 15:04:05")
		}
		lastIP := dev.LastSeenIP
		if lastIP == "" {
			lastIP = "-"
		}
		name := dev.DeviceName
		if name == "" {
			name = i18n.T14(
				"未知设备", "未知裝置", "Unknown Device", "不明なデバイス", "Bilinmeyen Cihaz",
				"Thiết bị không xác định", "알 수 없는 기기", "Dispositivo desconhecido", "Неизвестное устройство", "Dispositivo desconocido", "Unbekanntes Gerät",
				"Appareil inconnu", "Perangkat Tidak Dikenal", "อุปกรณ์ไม่ทราบชื่อ",
			)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", dev.DeviceID, name, dev.Platform, created, lastSeen, lastIP)
	}
	w.Flush()
	fmt.Println("========================================================================================================")
	fmt.Println(i18n.T14(
		"💡 提示: 执行 mgy clear all 可清空所有设备授权；执行 mgy pair 可生成新配对二维码。",
		"💡 提示: 執行 mgy clear all 可清空所有裝置授權；執行 mgy pair 可產生新配對 QR Code。",
		"💡 Tip: Run 'mgy clear all' to revoke all device credentials; run 'mgy pair' to generate a new QR code.",
		"💡 ヒント: 'mgy clear all' で全端末の認可を取り消し、'mgy pair' で新しい QR コードを発行できます。",
		"💡 İpucu: Tüm cihaz yetkilerini iptal etmek için 'mgy clear all', yeni QR kod oluşturmak için 'mgy pair' çalıştırın.",
		"💡 Mẹo: Chạy 'mgy clear all' để thu hồi tất cả ủy quyền thiết bị; chạy 'mgy pair' để tạo mã QR mới.",
		"💡 팁: 'mgy clear all'로 모든 기기 인증을 해제하고, 'mgy pair'로 새 QR 코드를 생성할 수 있습니다.",
		"💡 Dica: Execute 'mgy clear all' para revogar todos os dispositivos; execute 'mgy pair' para gerar um novo QR code.",
		"💡 Совет: выполните 'mgy clear all', чтобы отозвать доступ всех устройств, или 'mgy pair' для нового QR-кода.",
		"💡 Consejo: ejecuta 'mgy clear all' para revocar todos los dispositivos; ejecuta 'mgy pair' para generar un nuevo código QR.",
		"💡 Tipp: Führe 'mgy clear all' aus, um alle Geräteberechtigungen zu widerrufen, oder 'mgy pair' für einen neuen QR-Code.",
		"💡 Astuce : exécutez 'mgy clear all' pour révoquer tous les appareils ; exécutez 'mgy pair' pour générer un nouveau QR code.",
		"💡 Tip: Jalankan 'mgy clear all' untuk mencabut semua kredensial perangkat; jalankan 'mgy pair' untuk membuat kode QR baru.",
		"💡 เคล็ดลับ: รัน 'mgy clear all' เพื่อเพิกถอนสิทธิ์อุปกรณ์ทั้งหมด หรือรัน 'mgy pair' เพื่อสร้างคิวอาร์โค้ดใหม่",
	))
}

func runClearCmd(args []string) {
	target := "all"
	if len(args) > 0 && args[0] != "" {
		if args[0] == "all" && len(args) > 1 {
			target = args[1]
		} else {
			target = args[0]
		}
	}

	targetPort := defaultPort()
	adminToken := auth.GetAdminToken()
	if adminToken == "" {
		if path, _, err := auth.EnsureAdminToken(false); err == nil && path != "" {
			if b, err := os.ReadFile(path); err == nil {
				adminToken = strings.TrimSpace(string(b))
			}
		}
	}

	client := &http.Client{
		Timeout:   3 * time.Second,
		Transport: localtls.NewLoopbackTransport(), // SEC-AUDIT M-2: gate InsecureSkipVerify to loopback only
	}

	urlStr := fmt.Sprintf("http://%s:%d/api/v1/devices/%s", localControlHost(), targetPort, target)
	req, _ := http.NewRequest(http.MethodDelete, urlStr, nil)
	if adminToken != "" {
		req.Header.Set("Authorization", "Bearer "+adminToken)
	}

	if resp, err := client.Do(req); err == nil {
		status := resp.StatusCode
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		if status == http.StatusOK || status == http.StatusNoContent {
			if target == "all" {
				fmt.Println(i18n.T14(
					"✅ [在线网关] 已成功清除所有已配对设备授权。",
					"✅ [線上閘道] 已成功清除所有已配對裝置授權。",
					"✅ [Online Gateway] Successfully revoked all paired device authorizations.",
					"✅ [オンラインゲートウェイ] 全ペアリング済みデバイスの認可を取り消しました。",
					"✅ [Çevrimiçi Gateway] Tüm eşleştirilmiş cihaz yetkileri iptal edildi.",
					"✅ [Gateway trực tuyến] Đã thu hồi toàn bộ ủy quyền thiết bị đã ghép nối.",
					"✅ [온라인 게이트웨이] 모든 페어링된 기기의 인증을 해제했습니다.",
					"✅ [Gateway online] Todas as autorizações de dispositivos pareados foram revogadas.",
					"✅ [Онлайн-шлюз] Доступ всех сопряжённых устройств успешно отозван.",
					"✅ [Gateway en línea] Se revocaron todas las autorizaciones de dispositivos vinculados.",
					"✅ [Online-Gateway] Alle Berechtigungen gekoppelter Geräte wurden widerrufen.",
					"✅ [Passerelle en ligne] Toutes les autorisations d'appareils appairés ont été révoquées.",
					"✅ [Gateway Online] Semua otorisasi perangkat terpasang berhasil dicabut.",
					"✅ [เกตเวย์ออนไลน์] เพิกถอนสิทธิ์อุปกรณ์ที่จับคู่ทั้งหมดเรียบร้อยแล้ว",
				))
			} else {
				fmt.Print(i18n.Sprintf14(
					"✅ [在线网关] 已成功清除设备 [%s] 的授权。\n",
					"✅ [線上閘道] 已成功清除裝置 [%s] 的授權。\n",
					"✅ [Online Gateway] Successfully revoked authorization for device [%s].\n",
					"✅ [オンラインゲートウェイ] デバイス [%s] の認可を取り消しました。\n",
					"✅ [Çevrimiçi Gateway] [%s] cihazının yetkisi iptal edildi.\n",
					"✅ [Gateway trực tuyến] Đã thu hồi ủy quyền của thiết bị [%s].\n",
					"✅ [온라인 게이트웨이] 기기 [%s]의 인증을 해제했습니다.\n",
					"✅ [Gateway online] Autorização do dispositivo [%s] revogada com sucesso.\n",
					"✅ [Онлайн-шлюз] Доступ устройства [%s] успешно отозван.\n",
					"✅ [Gateway en línea] Se revocó la autorización del dispositivo [%s].\n",
					"✅ [Online-Gateway] Berechtigung für Gerät [%s] erfolgreich widerrufen.\n",
					"✅ [Passerelle en ligne] Autorisation révoquée pour l'appareil [%s].\n",
					"✅ [Gateway Online] Otorisasi untuk perangkat [%s] berhasil dicabut.\n",
					"✅ [เกตเวย์ออนไลน์] เพิกถอนสิทธิ์อุปกรณ์ [%s] เรียบร้อยแล้ว\n",
					target,
				))
			}
			return
		}
	}

	// Offline fallback
	store, err := auth.NewAuthStore("")
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf14(
			"❌ 无法打开设备凭据存储: %v\n",
			"❌ 無法開啟裝置憑證儲存: %v\n",
			"❌ Failed to open device credentials store: %v\n",
			"❌ デバイス資格情報ストアを開けませんでした: %v\n",
			"❌ Cihaz kimlik bilgisi deposu açılamadı: %v\n",
			"❌ Không thể mở kho thông tin xác thực thiết bị: %v\n",
			"❌ 기기 자격 증명 저장소를 열 수 없습니다: %v\n",
			"❌ Falha ao abrir o armazenamento de credenciais de dispositivos: %v\n",
			"❌ Не удалось открыть хранилище учётных данных устройств: %v\n",
			"❌ No se pudo abrir el almacén de credenciales de dispositivos: %v\n",
			"❌ Speicher für Geräte-Zugangsdaten konnte nicht geöffnet werden: %v\n",
			"❌ Impossible d'ouvrir le stockage d'identifiants d'appareils : %v\n",
			"❌ Gagal membuka penyimpanan kredensial perangkat: %v\n",
			"❌ ไม่สามารถเปิดคลังข้อมูลรับรองอุปกรณ์ได้: %v\n",
			err,
		))
		os.Exit(1)
	}
	defer store.Close()
	if target == "all" {
		count := len(store.ListDevices())
		store.ClearAll()
		fmt.Print(i18n.Sprintf14(
			"✅ [离线模式] 已清除全部 %d 台已配对设备授权。\n",
			"✅ [離線模式] 已清除全部 %d 台已配對裝置授權。\n",
			"✅ [Offline Mode] Revoked authorizations for all %d paired device(s).\n",
			"✅ [オフラインモード] 全 %d 台のペアリング済みデバイスの認可を取り消しました。\n",
			"✅ [Çevrimdışı Mod] Toplam %d eşleştirilmiş cihazın yetkisi iptal edildi.\n",
			"✅ [Chế độ ngoại tuyến] Đã thu hồi ủy quyền của tất cả %d thiết bị đã ghép nối.\n",
			"✅ [오프라인 모드] 총 %d대의 페어링된 기기 인증을 해제했습니다.\n",
			"✅ [Modo offline] Autorizações revogadas para todos os %d dispositivo(s) pareado(s).\n",
			"✅ [Офлайн-режим] Отозван доступ всех сопряжённых устройств (%d).\n",
			"✅ [Modo sin conexión] Se revocaron las autorizaciones de todos los %d dispositivo(s) vinculado(s).\n",
			"✅ [Offlinemodus] Berechtigungen für alle %d gekoppelten Geräte widerrufen.\n",
			"✅ [Mode hors ligne] Autorisations révoquées pour les %d appareil(s) appairé(s).\n",
			"✅ [Mode Offline] Otorisasi dicabut untuk semua %d perangkat terpasang.\n",
			"✅ [โหมดออฟไลน์] เพิกถอนสิทธิ์อุปกรณ์ที่จับคู่ทั้งหมด %d เครื่องเรียบร้อยแล้ว\n",
			count,
		))
	} else {
		if err := store.RemoveDevice(target); err == nil {
			fmt.Print(i18n.Sprintf14(
				"✅ [离线模式] 已成功清除设备 [%s] 的授权。\n",
				"✅ [離線模式] 已成功清除裝置 [%s] 的授權。\n",
				"✅ [Offline Mode] Successfully revoked authorization for device [%s].\n",
				"✅ [オフラインモード] デバイス [%s] の認可を取り消しました。\n",
				"✅ [Çevrimdışı Mod] [%s] cihazının yetkisi iptal edildi.\n",
				"✅ [Chế độ ngoại tuyến] Đã thu hồi ủy quyền của thiết bị [%s].\n",
				"✅ [오프라인 모드] 기기 [%s]의 인증을 해제했습니다.\n",
				"✅ [Modo offline] Autorização do dispositivo [%s] revogada com sucesso.\n",
				"✅ [Офлайн-режим] Доступ устройства [%s] успешно отозван.\n",
				"✅ [Modo sin conexión] Se revocó la autorización del dispositivo [%s].\n",
				"✅ [Offlinemodus] Berechtigung für Gerät [%s] erfolgreich widerrufen.\n",
				"✅ [Mode hors ligne] Autorisation révoquée pour l'appareil [%s].\n",
				"✅ [Mode Offline] Otorisasi untuk perangkat [%s] berhasil dicabut.\n",
				"✅ [โหมดออฟไลน์] เพิกถอนสิทธิ์อุปกรณ์ [%s] เรียบร้อยแล้ว\n",
				target,
			))
		} else {
			fmt.Print(i18n.Sprintf14(
				"⚠️  [离线模式] 清除设备失败: %v\n",
				"⚠️  [離線模式] 清除裝置失敗: %v\n",
				"⚠️  [Offline Mode] Failed to revoke device: %v\n",
				"⚠️  [オフラインモード] デバイスの認可取り消しに失敗しました: %v\n",
				"⚠️  [Çevrimdışı Mod] Cihaz yetkisi iptal edilemedi: %v\n",
				"⚠️  [Chế độ ngoại tuyến] Thu hồi thiết bị thất bại: %v\n",
				"⚠️  [오프라인 모드] 기기 인증 해제 실패: %v\n",
				"⚠️  [Modo offline] Falha ao revogar dispositivo: %v\n",
				"⚠️  [Офлайн-режим] Не удалось отозвать доступ устройства: %v\n",
				"⚠️  [Modo sin conexión] No se pudo revocar el dispositivo: %v\n",
				"⚠️  [Offlinemodus] Gerät konnte nicht widerrufen werden: %v\n",
				"⚠️  [Mode hors ligne] Échec de la révocation de l'appareil : %v\n",
				"⚠️  [Mode Offline] Gagal mencabut perangkat: %v\n",
				"⚠️  [โหมดออฟไลน์] เพิกถอนอุปกรณ์ไม่สำเร็จ: %v\n",
				err,
			))
		}
	}
}

// buildRouter constructs and wraps the HTTP routing mux with middleware.
func buildRouter(
	authStore *auth.AuthStore,
	authHandler *auth.AuthHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AuthPolicy,
) http.Handler {
	return buildRouterWithWSAddr(authStore, authHandler, p, insp, startTime, webHandler, authPolicy, nil)
}

func buildRouterWithWSAddr(
	authStore *auth.AuthStore,
	authHandler *auth.AuthHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AuthPolicy,
	localWSAddr func() string,
) http.Handler {
	return buildRouterWithHub(authStore, authHandler, p, insp, startTime, webHandler, authPolicy, localWSAddr, nil)
}

type routerOptions struct {
	LocalWSAddr     func() string
	HubMgr          *hub.Hub
	NodeAgent       *hub.NodeAgent
	RelayDisableWeb bool
	StrictReplay    bool
	QuotaAlerter    *cockpit.QuotaAlerterHandle
	GatewayID       string
	OnE2EEHandler   func(*e2ee.Handler)
	OnAdminShutdown func()
}

const liveQuotaCacheTTL = 2500 * time.Millisecond

type liveQuotaCacheKey struct {
	port  int
	token string
	epoch uint64
	gen   uint64
}

type liveQuotaCacheEntry struct {
	key            liveQuotaCacheKey
	acc            *cockpit.AccountQuota
	email          string
	upstreamProbed bool
	expiresAt      time.Time
}

type liveQuotaFlight struct {
	key            liveQuotaCacheKey
	done           chan struct{}
	acc            *cockpit.AccountQuota
	email          string
	upstreamProbed bool
}

type quotaPanelCacheEntry struct {
	key       liveQuotaCacheKey
	resp      *cockpit.CockpitQuotaResponse
	liveEmail string
	hasLive   bool
	expiresAt time.Time
}

type quotaPanelFlight struct {
	key       liveQuotaCacheKey
	done      chan struct{}
	resp      *cockpit.CockpitQuotaResponse
	liveEmail string
	hasLive   bool
	err       error
}

var (
	liveQuotaCacheMu   sync.Mutex
	liveQuotaCached    *liveQuotaCacheEntry
	liveQuotaInflight  *liveQuotaFlight
	quotaPanelCacheMu  sync.Mutex
	quotaPanelCached   *quotaPanelCacheEntry
	quotaPanelInflight *quotaPanelFlight
	liveQuotaFetcher   = cockpit.FetchLiveQuota
)

func cloneQuotaMetric(m *cockpit.QuotaMetric) *cockpit.QuotaMetric {
	if m == nil {
		return nil
	}
	cp := *m
	return &cp
}

func cloneAccountQuota(acc *cockpit.AccountQuota) *cockpit.AccountQuota {
	if acc == nil {
		return nil
	}
	cp := *acc
	cp.Claude5h = cloneQuotaMetric(acc.Claude5h)
	cp.ClaudeWeekly = cloneQuotaMetric(acc.ClaudeWeekly)
	cp.Gemini5h = cloneQuotaMetric(acc.Gemini5h)
	cp.GeminiWeekly = cloneQuotaMetric(acc.GeminiWeekly)
	cp.Gemini4Argon = cloneQuotaMetric(acc.Gemini4Argon)
	if len(acc.BankedResets) > 0 {
		cp.BankedResets = make([]cockpit.BankedQuotaReset, len(acc.BankedResets))
		for i, br := range acc.BankedResets {
			if len(br.BucketIDs) > 0 {
				br.BucketIDs = append([]string(nil), br.BucketIDs...)
			}
			cp.BankedResets[i] = br
		}
	}
	return &cp
}

func cloneQuotaResponse(resp *cockpit.CockpitQuotaResponse) *cockpit.CockpitQuotaResponse {
	if resp == nil {
		return nil
	}
	cp := *resp
	cp.CurrentAccount = cloneAccountQuota(resp.CurrentAccount)
	if len(resp.Accounts) > 0 {
		cp.Accounts = make([]cockpit.AccountQuota, len(resp.Accounts))
		for i := range resp.Accounts {
			cp.Accounts[i] = *cloneAccountQuota(&resp.Accounts[i])
		}
	}
	return &cp
}

// fetchLiveQuota reads the active account and its quota buckets directly from the local
// Antigravity language server with singleflight coalescing and a short TTL cache cleared
// automatically whenever cockpit.InvalidateQuotaCache() or BumpAccountEpoch() is called.
func fetchLiveQuota(p *proxy.Proxy, logWarn bool) (*cockpit.AccountQuota, string, bool) {
	if p == nil {
		return nil, "", false
	}
	port, token := p.ActiveUpstream()
	if port == 0 {
		return nil, "", false
	}

	key := liveQuotaCacheKey{
		port:  port,
		token: token,
		epoch: cockpit.CurrentAccountEpoch(),
		gen:   cockpit.QuotaCacheGeneration(),
	}
	now := time.Now()

	liveQuotaCacheMu.Lock()
	if liveQuotaCached != nil && liveQuotaCached.key == key && now.Before(liveQuotaCached.expiresAt) {
		acc := cloneAccountQuota(liveQuotaCached.acc)
		email := liveQuotaCached.email
		probed := liveQuotaCached.upstreamProbed
		liveQuotaCacheMu.Unlock()
		return acc, email, probed
	}
	if fl := liveQuotaInflight; fl != nil && fl.key == key {
		liveQuotaCacheMu.Unlock()
		<-fl.done
		return cloneAccountQuota(fl.acc), fl.email, fl.upstreamProbed
	}
	fl := &liveQuotaFlight{
		key:  key,
		done: make(chan struct{}),
	}
	liveQuotaInflight = fl
	fetcher := liveQuotaFetcher
	liveQuotaCacheMu.Unlock()

	var (
		acc            *cockpit.AccountQuota
		email          string
		upstreamProbed = true
	)
	defer func() {
		fl.acc = acc
		fl.email = email
		fl.upstreamProbed = upstreamProbed

		liveQuotaCacheMu.Lock()
		if liveQuotaInflight == fl {
			liveQuotaInflight = nil
		}
		if acc != nil &&
			cockpit.CurrentAccountEpoch() == key.epoch &&
			cockpit.QuotaCacheGeneration() == key.gen {
			liveQuotaCached = &liveQuotaCacheEntry{
				key:            key,
				acc:            cloneAccountQuota(acc),
				email:          email,
				upstreamProbed: upstreamProbed,
				expiresAt:      time.Now().Add(liveQuotaCacheTTL),
			}
		}
		liveQuotaCacheMu.Unlock()
		close(fl.done)
	}()

	fetched, err := fetcher(cockpit.LiveQuotaClient(), fmt.Sprintf("https://127.0.0.1:%d", port), token)
	if err != nil {
		if logWarn {
			slog.Warn("[Cockpit] live quota unavailable", "err", err)
		}
		return nil, "", true
	}
	acc = fetched
	email = fetched.Email
	return cloneAccountQuota(acc), email, true
}

// fetchQuotaPanelSnapshot builds the single-source-of-truth quota response used by
// /api/v1/cockpit/quotas, the quota guardian, and the threshold auto-switch engine,
// protected by singleflight + a short TTL cache invalidated by cockpit.InvalidateQuotaCache().
func fetchQuotaPanelSnapshot(p *proxy.Proxy, logWarn bool) (*cockpit.CockpitQuotaResponse, string, bool, error) {
	var port int
	var token string
	if p != nil {
		port, token = p.ActiveUpstream()
	}
	key := liveQuotaCacheKey{
		port:  port,
		token: token,
		epoch: cockpit.CurrentAccountEpoch(),
		gen:   cockpit.QuotaCacheGeneration(),
	}
	now := time.Now()

	quotaPanelCacheMu.Lock()
	if quotaPanelCached != nil && quotaPanelCached.key == key && now.Before(quotaPanelCached.expiresAt) {
		resp := cloneQuotaResponse(quotaPanelCached.resp)
		liveEmail := quotaPanelCached.liveEmail
		hasLive := quotaPanelCached.hasLive
		quotaPanelCacheMu.Unlock()
		return resp, liveEmail, hasLive, nil
	}
	if fl := quotaPanelInflight; fl != nil && fl.key == key {
		quotaPanelCacheMu.Unlock()
		<-fl.done
		return cloneQuotaResponse(fl.resp), fl.liveEmail, fl.hasLive, fl.err
	}
	fl := &quotaPanelFlight{
		key:  key,
		done: make(chan struct{}),
	}
	quotaPanelInflight = fl
	quotaPanelCacheMu.Unlock()

	var (
		resp      *cockpit.CockpitQuotaResponse
		liveEmail string
		hasLive   bool
		err       error
	)
	defer func() {
		fl.resp = resp
		fl.liveEmail = liveEmail
		fl.hasLive = hasLive
		fl.err = err

		quotaPanelCacheMu.Lock()
		if quotaPanelInflight == fl {
			quotaPanelInflight = nil
		}
		if err == nil && resp != nil &&
			cockpit.CurrentAccountEpoch() == key.epoch &&
			cockpit.QuotaCacheGeneration() == key.gen {
			quotaPanelCached = &quotaPanelCacheEntry{
				key:       key,
				resp:      cloneQuotaResponse(resp),
				liveEmail: liveEmail,
				hasLive:   hasLive,
				expiresAt: time.Now().Add(liveQuotaCacheTTL),
			}
		}
		quotaPanelCacheMu.Unlock()
		close(fl.done)
	}()

	live, email, upstreamProbed := fetchLiveQuota(p, logWarn)
	if email == "" && !upstreamProbed && p != nil {
		email, _, _ = p.GetActiveUserStatus()
	}
	built, buildErr := cockpit.BuildQuotaResponse(live, email)
	resp = built
	liveEmail = email
	hasLive = live != nil
	err = buildErr
	return cloneQuotaResponse(resp), liveEmail, hasLive, err
}

func resolveCustomRelayResult(cfg config.CustomRelayConfig) (*tunnel.CFTunnelResult, error) {
	if !cfg.Enabled() {
		return nil, fmt.Errorf("both MGY_CUSTOM_RELAY_ENDPOINT and MGY_CUSTOM_RELAY_TOKEN are required")
	}
	publicURL := strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/")
	subdomain := ""
	if publicURL != "" {
		parsed, err := url.Parse(publicURL)
		if err != nil || parsed.Hostname() == "" {
			return nil, fmt.Errorf("invalid MGY_CUSTOM_RELAY_PUBLIC_URL %q", cfg.PublicURL)
		}
		subdomain = strings.ToLower(strings.TrimSpace(parsed.Hostname()))
		publicURL = strings.TrimRight(parsed.String(), "/")
	} else {
		claims, err := relay.PeekTokenClaims(cfg.Token)
		if err != nil {
			return nil, fmt.Errorf("could not parse MGY_CUSTOM_RELAY_TOKEN (%w); set MGY_CUSTOM_RELAY_PUBLIC_URL explicitly", err)
		}
		subdomain = strings.ToLower(strings.TrimSpace(claims.Domain))
		if subdomain == "" {
			return nil, fmt.Errorf("token missing domain claim; set MGY_CUSTOM_RELAY_PUBLIC_URL explicitly")
		}
		publicURL = "https://" + subdomain
	}
	return &tunnel.CFTunnelResult{
		Success:       true,
		Mode:          tunnel.ModeRelayV1,
		RelayEndpoint: cfg.Endpoint,
		Subdomain:     subdomain,
		URL:           publicURL,
		Token:         cfg.Token,
		Region:        "custom",
	}, nil
}

func isTailscaleCGNATAddr(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		return false
	}
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	// RFC 6598 CGNAT 100.64.0.0/10 (used by Tailscale)
	return ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127
}

func wrapForceE2EEHandler(router http.Handler, disableWeb bool) http.Handler {
	guarded := e2ee.RelayGuardMiddlewareWithOptions(router, e2ee.RelayGuardOptions{DisableWeb: disableWeb})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requiresE2EE := auth.IsProxiedRequest(r) ||
			(!auth.IsLoopbackAddr(r.RemoteAddr) && !auth.IsPrivateLANAddr(r.RemoteAddr) && !isTailscaleCGNATAddr(r.RemoteAddr))
		if requiresE2EE {
			r = r.WithContext(e2ee.WithRelayTransport(r.Context()))
			guarded.ServeHTTP(w, r)
			return
		}
		router.ServeHTTP(w, r)
	})
}

func buildRouterWithHub(
	authStore *auth.AuthStore,
	authHandler *auth.AuthHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AuthPolicy,
	localWSAddr func() string,
	hubMgr *hub.Hub,
) http.Handler {
	return buildRouterWithOptions(authStore, authHandler, p, insp, startTime, webHandler, authPolicy, routerOptions{
		LocalWSAddr:     localWSAddr,
		HubMgr:          hubMgr,
		RelayDisableWeb: config.GetRelayDisableWeb(),
		StrictReplay:    config.GetStrictE2EEReplay(),
	})
}

func buildRouterWithOptions(
	authStore *auth.AuthStore,
	authHandler *auth.AuthHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AuthPolicy,
	opts routerOptions,
) http.Handler {
	localWSAddr := opts.LocalWSAddr
	hubMgr := opts.HubMgr
	relayDisableWeb := opts.RelayDisableWeb
	quotaAlerter := opts.QuotaAlerter

	rootMux := http.NewServeMux()

	// E2EE transport handler (zero-knowledge relay envelope termination)
	e2eeHandler := &e2ee.Handler{
		Identity: authHandler.E2EEIdentity(),
		LookupKey: func(deviceID string) ([]byte, bool) {
			return authStore.GetDeviceE2EEKey(deviceID)
		},
		LookupAEAD: authStore.GetDeviceE2EEAEAD,
		ValidateToken: func(rawToken string) (string, bool) {
			dev, ok := authStore.ValidateToken(rawToken)
			if !ok || dev == nil {
				return "", false
			}
			return dev.DeviceID, true
		},
		LocalWSAddr:    localWSAddr,
		PairDispatcher: authHandler.PairFromEncryptedPayload,
		StrictReplay:   opts.StrictReplay,
	}
	if opts.OnE2EEHandler != nil {
		opts.OnE2EEHandler(e2eeHandler)
	}

	// Auth & E2EE endpoints
	rootMux.HandleFunc("/api/v1/auth/pair", authHandler.HandlePair)
	rootMux.HandleFunc("/api/v1/auth/unpair", authHandler.HandleUnpair)
	rootMux.HandleFunc("/api/v1/auth/logout", authHandler.HandleLogout)
	rootMux.HandleFunc("/api/v1/auth/session", authHandler.HandleNewPairingSession)
	rootMux.HandleFunc("/api/v1/auth/endpoints", authHandler.HandleEndpoints)
	rootMux.HandleFunc("POST /api/v1/auth/e2ee/upgrade", authHandler.HandleE2EEUpgrade)
	rootMux.HandleFunc("POST /api/v1/auth/ws-ticket", authHandler.HandleWSTicket)
	rootMux.HandleFunc(adminShutdownEndpointPath, newAdminShutdownHandler(opts.OnAdminShutdown))
	rootMux.HandleFunc("/api/v1/e2ee/rpc", e2eeHandler.HandleRPC)
	rootMux.HandleFunc("/api/v1/e2ee/pair", e2eeHandler.HandleEncryptedPair)
	rootMux.HandleFunc("/api/v1/e2ee/ws", e2eeHandler.HandleWS)
	rootMux.HandleFunc("/api/v1/devices/", authHandler.HandleDevices)
	rootMux.HandleFunc("/api/v1/devices", authHandler.HandleDevices)

	// Mobile push token registration endpoint (supports iOS APNs Alert/LiveActivity & Android FCM)
	setJSONDeadline := func(w http.ResponseWriter) {
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(30 * time.Second))
	}

	rootMux.HandleFunc("POST /api/v1/device/push-token", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		var req struct {
			Platform              string `json:"platform"`
			TokenType             string `json:"token_type"` // "alert" | "live_activity_start" | "live_activity_update" | "preferences"
			Token                 string `json:"token"`
			FCMToken              string `json:"fcm_token"`
			DeviceToken           string `json:"device_token"`
			APNSEnv               string `json:"apns_env"` // "production" | "sandbox"
			CascadeID             string `json:"cascade_id"`
			DeviceID              string `json:"device_id"`
			NotificationsEnabled  *bool  `json:"notifications_enabled"`
			LiveActivitiesEnabled *bool  `json:"live_activities_enabled"`
			SoundComplete         string `json:"sound_complete"`
			SoundAction           string `json:"sound_action"`
			SoundError            string `json:"sound_error"`
			Lang                  string `json:"lang"`
			ShowGatewayLabel      *bool  `json:"show_gateway_label"`
			GatewayLabel          string `json:"gateway_label"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}

		authedDev, _ := auth.DeviceFromContext(r.Context())
		if authedDev != nil && strings.HasPrefix(authedDev.DeviceID, "lan-") {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: pairing required to register push tokens"})
			return
		}

		platform := strings.ToLower(strings.TrimSpace(req.Platform))
		tokenType := strings.ToLower(strings.TrimSpace(req.TokenType))
		pushToken := strings.TrimSpace(req.Token)
		if pushToken == "" {
			pushToken = strings.TrimSpace(req.FCMToken)
		}
		if pushToken == "" {
			pushToken = strings.TrimSpace(req.DeviceToken)
		}

		requestedID := strings.TrimSpace(req.DeviceID)
		deviceID := requestedID
		if authedDev != nil && authedDev.DeviceID != "" {
			if authedDev.DeviceID != "admin-local" {
				// LOW-01: Non-admin paired devices may only register/modify their own device_id.
				if requestedID != "" && requestedID != authedDev.DeviceID {
					writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: cannot modify another device's push token"})
					return
				}
				deviceID = authedDev.DeviceID
			} else if deviceID == "" {
				deviceID = authedDev.DeviceID
			}
		}

		// iOS APNs native push & Live Activity registration path
		if platform == "ios" || (platform != "android" && (tokenType == "alert" || tokenType == "live_activity_start" || tokenType == "live_activity_update" || tokenType == "preferences")) {
			if deviceID == "" {
				deviceID = "ios-default"
			}

			sink, _ := p.NotificationSink().(*notifier.Notifier)
			if sink == nil || sink.APNsClient() == nil {
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "apns relay is disabled on gateway"})
				return
			}
			store := sink.APNsClient().Store()
			if tokenType == "" {
				tokenType = "alert"
			}

			var err error
			switch tokenType {
			case "alert":
				err = store.UpsertAlertToken(deviceID, "ios", pushToken, req.APNSEnv, req.NotificationsEnabled, req.LiveActivitiesEnabled)
				if err == nil && (req.SoundComplete != "" || req.SoundAction != "" || req.SoundError != "") {
					err = store.UpdateSoundPreferences(deviceID, req.SoundComplete, req.SoundAction, req.SoundError)
				}
			case "live_activity_start":
				err = store.UpsertLiveActivityStartToken(deviceID, "ios", pushToken, req.APNSEnv, req.LiveActivitiesEnabled)
			case "live_activity_update":
				err = store.UpsertLiveActivityToken(deviceID, "ios", req.CascadeID, pushToken, req.APNSEnv)
			case "preferences":
				err = store.UpdatePreferences(deviceID, req.NotificationsEnabled, req.LiveActivitiesEnabled)
				if err == nil && (req.SoundComplete != "" || req.SoundAction != "" || req.SoundError != "") {
					err = store.UpdateSoundPreferences(deviceID, req.SoundComplete, req.SoundAction, req.SoundError)
				}
			default:
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported token_type"})
				return
			}
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if strings.TrimSpace(req.Lang) != "" {
				_ = store.UpdateLanguage(deviceID, req.Lang)
			}
			if req.ShowGatewayLabel != nil || strings.TrimSpace(req.GatewayLabel) != "" {
				_ = store.UpdateGatewayLabel(deviceID, req.ShowGatewayLabel, req.GatewayLabel)
			}

			slog.Info(fmt.Sprintf("[PushToken] 📱 Registered iOS %s token (%s)", tokenType, config.RedactFCMKey(pushToken)),
				"device_id", deviceID, "env", req.APNSEnv)
			writeJSON(w, http.StatusOK, map[string]any{
				"status":     "ok",
				"platform":   "ios",
				"token_type": tokenType,
				"device_id":  deviceID,
			})
			return
		}

		// Multi-device Android FCM registration & preferences path
		if tokenType != "preferences" && pushToken == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "token is required"})
			return
		}
		if deviceID == "" {
			deviceID = "android-default"
		}

		sink, ok := p.NotificationSink().(*notifier.Notifier)
		if !ok || sink == nil {
			cfg := config.GetNotificationConfig()
			if tokenType != "preferences" {
				cfg.FCMDeviceToken = pushToken
				cfg.FCMEnabled = true
				cfg.Enabled = true
			}
			newNotif := notifier.NewNotifier(cfg)
			gwID, gwName := p.GatewayIdentity()
			newNotif.SetGatewayIdentity(gwID, gwName)
			newNotif.SetUpstreamCLIChecker(p.IsCLIUpstream)
			p.SetNotificationSink(newNotif)
			sink = newNotif
		}
		fcmToken := pushToken
		if tokenType == "preferences" {
			fcmToken = ""
		}
		if err := sink.UpsertFCMDeviceWithSounds(
			deviceID,
			fcmToken,
			req.Lang,
			req.NotificationsEnabled,
			req.ShowGatewayLabel,
			req.GatewayLabel,
			req.SoundComplete,
			req.SoundAction,
			req.SoundError,
		); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		respPlatform := strings.TrimSpace(req.Platform)
		if respPlatform == "" {
			respPlatform = "android"
		}
		if tokenType == "preferences" {
			slog.Info("[PushToken] 🔔 Updated Android push preferences",
				"device_id", deviceID,
				"sound_complete", req.SoundComplete,
				"sound_action", req.SoundAction,
				"sound_error", req.SoundError,
			)
			writeJSON(w, http.StatusOK, map[string]string{
				"status":     "ok",
				"platform":   respPlatform,
				"token_type": "preferences",
				"device_id":  deviceID,
				"message":    "push preferences updated successfully",
			})
			return
		}

		slog.Info(fmt.Sprintf("[PushToken] 📱 Registered %s push token: %s", respPlatform, config.RedactFCMKey(pushToken)), "device_id", deviceID)
		writeJSON(w, http.StatusOK, map[string]string{
			"status":    "ok",
			"platform":  respPlatform,
			"device_id": deviceID,
			"message":   "push token registered successfully",
		})
	})

	// Smart notification alert preferences (task completion, stall, cache miss, quota alerts)
	rootMux.HandleFunc("GET /api/v1/push/preferences", func(w http.ResponseWriter, r *http.Request) {
		if sink, ok := p.NotificationSink().(*notifier.Notifier); ok && sink != nil {
			writeJSON(w, http.StatusOK, sink.AlertPreferencesWithCapabilities())
			return
		}
		writeJSON(w, http.StatusOK, notifier.DefaultAlertPreferences())
	})

	rootMux.HandleFunc("POST /api/v1/push/preferences", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		authedDev, _ := auth.DeviceFromContext(r.Context())
		if authedDev != nil && strings.HasPrefix(authedDev.DeviceID, "lan-") {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: pairing required to modify notification preferences"})
			return
		}
		var patch notifier.AlertPreferencesPatch
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&patch); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		sink, ok := p.NotificationSink().(*notifier.Notifier)
		if !ok || sink == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "notifier unavailable"})
			return
		}
		updated, err := sink.UpdateAlertPreferences(patch)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		supported := sink.DesktopPresenceSupported()
		fgSupported := sink.DesktopForegroundSupported()
		updated.DesktopPresenceSupported = &supported
		updated.DesktopForegroundSupported = &fgSupported
		slog.Info("[PushPrefs] Updated notification alert preferences",
			"task_completion", updated.TaskCompletion,
			"task_stall", updated.TaskStall,
			"cache_miss", updated.CacheMiss,
			"cache_miss_mode", updated.CacheMissMode,
			"quota_low", updated.QuotaLow,
			"quota_bonus_reset", updated.QuotaBonusReset,
			"quota_anomaly", updated.QuotaAnomaly,
			"desktop_active_mute", updated.DesktopActiveMute,
			"desktop_idle_seconds", updated.DesktopIdleSeconds,
			"desktop_active_mute_approvals", updated.DesktopActiveMuteApprovals,
			"desktop_approval_delay_seconds", updated.DesktopApprovalDelaySeconds,
			"desktop_presence_supported", supported,
			"desktop_foreground_supported", fgSupported,
		)
		writeJSON(w, http.StatusOK, updated)
	})

	// External push channels management (Bark / Feishu / DingTalk / Telegram / Generic Webhook)
	registerPushChannelRoutes(rootMux, authStore, p, setJSONDeadline)

	// Read-only background shadow audit summary for prompt cache miss monitoring
	rootMux.HandleFunc("GET /api/v1/audit/cache-miss", func(w http.ResponseWriter, r *http.Request) {
		if sink, ok := p.NotificationSink().(*notifier.Notifier); ok && sink != nil {
			if aud := sink.CacheMissAuditor(); aud != nil {
				writeJSON(w, http.StatusOK, aud.Summary())
				return
			}
		}
		writeJSON(w, http.StatusOK, notifier.CacheMissAuditSummary{Mode: notifier.CacheMissAlertMode()})
	})

	// Mobile push token removal endpoint (called when unpairing or disabling notifications/Live Activities)
	rootMux.HandleFunc("DELETE /api/v1/device/push-token", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		authedDev, _ := auth.DeviceFromContext(r.Context())
		if authedDev != nil && strings.HasPrefix(authedDev.DeviceID, "lan-") {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: pairing required to remove push tokens"})
			return
		}
		requestedID := strings.TrimSpace(r.URL.Query().Get("device_id"))
		deviceID := requestedID
		if authedDev != nil && authedDev.DeviceID != "" {
			if authedDev.DeviceID != "admin-local" {
				if requestedID != "" && requestedID != authedDev.DeviceID {
					writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: cannot remove another device's push token"})
					return
				}
				deviceID = authedDev.DeviceID
			} else if deviceID == "" {
				deviceID = authedDev.DeviceID
			}
		}
		if deviceID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "device_id is required"})
			return
		}
		tokenType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("token_type")))
		cascadeID := strings.TrimSpace(r.URL.Query().Get("cascade_id"))

		if sink, ok := p.NotificationSink().(*notifier.Notifier); ok && sink != nil {
			if store := sink.PushStore(); store != nil {
				switch tokenType {
				case "live_activity_update":
					if cascadeID != "" {
						store.RemoveLiveActivityToken(deviceID, cascadeID)
					}
				case "alert":
					store.ClearAlertToken(deviceID, "")
				case "fcm":
					store.ClearFCMToken(deviceID, "")
				case "live_activity_start":
					store.ClearLiveActivityStartToken(deviceID, "")
				default:
					store.RemoveDevice(deviceID)
				}
			}
		}

		writeJSON(w, http.StatusOK, map[string]string{
			"status":    "ok",
			"device_id": deviceID,
		})
	})

	// Cockpit endpoints (using the same live quota snapshot helpers as the quota guardian)
	rootMux.Handle("GET /api/v1/cockpit/quotas", web.GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		quotas, liveEmail, hasLive, err := fetchQuotaPanelSnapshot(p, true)
		if err != nil {
			slog.Warn("[Cockpit] GetQuotas failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load quotas"})
			return
		}
		if liveEmail != "" {
			p.ObserveLiveAccountEmail(liveEmail)
		}
		writeJSON(w, http.StatusOK, quotas)
		if hasLive && quotaAlerter != nil {
			go quotaAlerter.ObserveSnapshot(quotas, liveEmail)
		}
	})))
	rootMux.Handle("GET /api/v1/cockpit/tokens/history", web.GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		force := r.URL.Query().Get("force") == "true"
		history, err := cockpit.GetTokenHistory(force)
		if err != nil {
			slog.Warn("[Cockpit] GetTokenHistory failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load token history"})
			return
		}
		writeJSON(w, http.StatusOK, history)
	})))
	rootMux.Handle("POST /api/v1/cockpit/refresh", web.GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		mode := cockpit.ParseRefreshMode(r.URL.Query().Get("mode"))
		cockpit.InvalidateQuotaCache()
		live, liveEmail, upstreamProbed := fetchLiveQuota(p, true)
		if liveEmail == "" && !upstreamProbed {
			liveEmail, _, _ = p.GetActiveUserStatus()
		}

		var outcome cockpit.RefreshOutcome
		if cockpit.IsCockpitInstalled() {
			slog.Info("[Cockpit] Triggering backup quota refresh...", "mode", mode)
			_, outcome = cockpit.RefreshBackupQuotas(mode, liveEmail)
			if outcome.Err != nil {
				slog.Warn("[Cockpit] Backup quota refresh warning", "mode", mode, "status", outcome.Status, "err", outcome.Err)
			}
		} else {
			outcome.Status = cockpit.RefreshStatusNoBackups
		}

		quotas, err := cockpit.BuildQuotaResponse(live, liveEmail)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load quotas"})
			return
		}
		quotas.RefreshStatus = outcome.Status
		quotas.CooldownRemainingSec = outcome.CooldownRemainingSec
		slog.Info("[Cockpit] Quota refresh handled", "mode", mode, "status", outcome.Status, "cooldown_remaining_sec", outcome.CooldownRemainingSec)
		if liveEmail != "" {
			p.ObserveLiveAccountEmail(liveEmail)
		}
		if outcome.Status == cockpit.RefreshStatusRefreshed {
			p.BroadcastQuotaChanged(liveEmail, cockpit.CurrentAccountEpoch(), "manual_refresh")
		}
		writeJSON(w, http.StatusOK, quotas)
		if live != nil && quotaAlerter != nil {
			go quotaAlerter.ObserveSnapshot(quotas, liveEmail)
		}
	})))
	rootMux.HandleFunc("POST /api/v1/cockpit/switch", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		var req struct {
			AccountID string `json:"account_id"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil || strings.TrimSpace(req.AccountID) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "account_id is required"})
			return
		}
		targetID := strings.TrimSpace(req.AccountID)
		if !cockpit.IsSafeAccountIdentifier(targetID) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid account_id"})
			return
		}
		if !cockpit.IsCockpitInstalled() {
			writeJSON(w, http.StatusConflict, map[string]string{"error": cockpit.CockpitInstallHint, "code": "COCKPIT_REQUIRED"})
			return
		}
		savedPermMode := p.CaptureGlobalPermissionForSwitch(r.Context())
		doneSwitch := p.BeginOwnedAccountSwitch()
		defer doneSwitch()
		slog.Info(fmt.Sprintf("[Cockpit] Switching account to: %s (quit Antigravity first, then Cockpit inject+relaunch)", logx.MaskEmail(targetID)))
		if err := cockpit.SwitchAccount(targetID); err != nil {
			status, code, msg := classifyCockpitSwitchError(proxy.ResolveDesktopLang(r), err)
			slog.Warn("[Cockpit] SwitchAccount failed", "code", code, "err", err)
			writeJSON(w, status, map[string]string{"error": msg, "code": code})
			return
		}
		if insp != nil {
			if br, ok := insp.(inspector.BackoffResetter); ok {
				br.ResetBackoff()
			}
			if fs, ok := insp.(inspector.ForceScanner); ok {
				fs.ForceScan()
			} else {
				insp.Scan()
			}
		}
		switchedEmail, epoch := p.FinalizeAccountSwitch(r.Context(), targetID, "manual_switch", savedPermMode)
		slog.Info(fmt.Sprintf("[Cockpit] Account switched successfully to: %s (epoch=%d)", logx.MaskEmail(switchedEmail), epoch))
		writeJSON(w, http.StatusOK, map[string]any{
			"status":        "ok",
			"message":       "account switched successfully",
			"account_id":    targetID,
			"email":         switchedEmail,
			"account_epoch": epoch,
		})
	})
	rootMux.HandleFunc("GET /api/v1/cockpit/auto-switch", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		writeJSON(w, http.StatusOK, cockpit.GetAutoSwitchResponse())
	})
	rootMux.HandleFunc("POST /api/v1/cockpit/auto-switch", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		var patch cockpit.AutoSwitchConfigPatch
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&patch); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		resp, err := cockpit.UpdateAutoSwitchConfig(patch)
		if err != nil {
			slog.Warn("[AutoSwitch] failed to update config", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save auto-switch config"})
			return
		}
		writeJSON(w, http.StatusOK, resp)
	})

	// File / Artifact reading endpoint
	// Text previews (logs, source, JSON) compress well; images/PDF/video are skipped by GzipHandler.
	rootMux.Handle("GET /api/v1/files/content", web.GzipHandler(http.HandlerFunc(p.HandleFileContent)))
	rootMux.Handle("GET /api/v1/files/raw", web.GzipHandler(http.HandlerFunc(p.HandleFileRaw)))
	rootMux.Handle("GET /api/v1/files/wechat-chat", web.GzipHandler(http.HandlerFunc(p.HandleWeChatChatArchive)))
	rootMux.Handle("GET /api/v1/files/zip-entry", web.GzipHandler(http.HandlerFunc(p.HandleZipEntry)))
	// Chat file attachments (documents, archives, source files) uploaded from mobile clients
	rootMux.HandleFunc("POST /api/v1/attachments", p.HandleAttachmentUpload)
	rootMux.HandleFunc("GET /api/v1/attachments/", p.HandleAttachmentRead)
	rootMux.HandleFunc("HEAD /api/v1/attachments/", p.HandleAttachmentRead)

	// Proxy routes: APIs, WebSocket, Artifacts, Gateway status
	rootMux.Handle("/api/", web.GzipHandler(p))
	rootMux.Handle("GET /gateway/cascade/steps", web.GzipHandler(http.HandlerFunc(p.HandleCascadeSteps)))
	rootMux.Handle("/gateway/desktop-bundle.js", web.GzipHandler(http.HandlerFunc(p.HandleDesktopBundle)))
	// Standalone fallback for /gateway/hub/status (Hub mode intercepts this in hubMgr.WrapHandler before rootMux).
	rootMux.HandleFunc("GET /gateway/hub/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled": false,
			"mode":    "standalone",
			"nodes":   []any{},
		})
	})
	rootMux.Handle("/gateway/", web.GzipHandler(p))
	rootMux.Handle("/static/artifacts/", web.GzipHandler(p))
	rootMux.Handle("/connect-websocket", p)       // WebSocket: must NOT wrap with GzipHandler
	rootMux.Handle("/voice/ws", p)                // Voice WebSocket: binary Protobuf PCM stream, must NOT wrap with GzipHandler
	rootMux.Handle("/voice/", web.GzipHandler(p)) // Voice REST routes (/voice/chats, /voice/health, etc.)
	rootMux.Handle("/exa.language_server_pb.", web.GzipHandler(p))
	rootMux.Handle("/exa.language_server_pb.LanguageServerService/", web.GzipHandler(p))

	// Version, health and readiness probes
	rootMux.HandleFunc("GET /api/v1/version", func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]any{
			"version":  Version,
			"app_name": "Multigravity",
			"os":       runtime.GOOS,
		}
		// Advertise local_shutdown capability & gateway_id strictly to direct loopback probes
		// so remote, proxied, or E2EE relay callers observe zero extra surface.
		if auth.IsLoopbackAddr(r.RemoteAddr) && !auth.IsProxiedRequest(r) && !e2ee.IsRelayTransport(r.Context()) && !e2ee.IsE2EEDecrypted(r.Context()) {
			resp["local_shutdown"] = opts.OnAdminShutdown != nil
			if strings.TrimSpace(opts.GatewayID) != "" {
				resp["gateway_id"] = strings.TrimSpace(opts.GatewayID)
			}
		}
		writeJSON(w, http.StatusOK, resp)
	})
	rootMux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		pk := authHandler.E2EEPubKey()
		if e2ee.IsRelayTransport(r.Context()) && relayDisableWeb {
			if pk != "" {
				w.Header().Set(e2ee.HeaderE2EECaps, e2ee.SupportedCaps)
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"status":        "ok",
				"e2ee":          pk != "",
				"e2ee_required": true,
				"e2ee_caps":     e2ee.SupportedCapsList(),
			})
			return
		}
		resp := map[string]any{
			"status":   "ok",
			"version":  Version,
			"os":       runtime.GOOS,
			"platform": runtime.GOOS,
		}
		if pk != "" {
			w.Header().Set(e2ee.HeaderE2EECaps, e2ee.SupportedCaps)
			resp["e2ee"] = true
			resp["e2ee_pub"] = pk
			resp["e2ee_caps"] = e2ee.SupportedCapsList()
		}
		if e2ee.IsRelayTransport(r.Context()) {
			resp["e2ee_required"] = true
		}
		writeJSON(w, http.StatusOK, resp)
	})
	rootMux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		cur := insp.Current()
		isReady := cur != nil && cur.IsHealthy && cur.Port > 0
		status := "ready"
		httpCode := http.StatusOK
		if !isReady {
			status = "not_ready"
			httpCode = http.StatusServiceUnavailable
		}
		writeJSON(w, httpCode, map[string]any{
			"status":         status,
			"version":        Version,
			"os":             runtime.GOOS,
			"platform":       runtime.GOOS,
			"uptime_seconds": int(time.Since(startTime).Seconds()),
		})
	})

	// Desktop static assets (direct endpoints)
	rootMux.HandleFunc("GET /main.js", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /jetbox.css", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /compiled_tailwind.css", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /prism_bundle.js", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /diff_worker.js", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /audio_processor.js", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /icon.png", p.HandleDesktopStatic)
	rootMux.Handle("/symbols-icons/", http.HandlerFunc(p.HandleDesktopStatic))

	// Dedicated direct endpoints for Desktop and PWA
	desktopIndexGzipHandler := web.GzipHandler(http.HandlerFunc(p.HandleDesktopIndex))
	rootMux.HandleFunc("GET /desktop", func(w http.ResponseWriter, r *http.Request) {
		if e2ee.IsRelayTransport(r.Context()) && !e2ee.IsE2EEDecrypted(r.Context()) {
			serveDesktopRelayShellPage(w, r)
			return
		}
		if !authHandler.RequestAuthorized(r) {
			if e2ee.IsE2EEDecrypted(r.Context()) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			serveDesktopPairingPage(w, r)
			return
		}
		desktopIndexGzipHandler.ServeHTTP(w, r)
	})
	rootMux.HandleFunc("GET /pwa", webHandler.ServeHTTP)

	// Proactively redirect /onboarding to root to prevent web clients getting trapped
	rootMux.HandleFunc("GET /onboarding", func(w http.ResponseWriter, r *http.Request) {
		redirectURL := sanitizeLocalRedirect(r.URL.Query().Get("redirect"))
		http.Redirect(w, r, redirectURL, http.StatusTemporaryRedirect)
	})

	// Adaptive Web frontend:
	// - PC / Computers (Mac, Windows, Linux) -> Desktop Workbench
	// - iPhone or Tablet (iPad, Android, Mobile) -> Mobile PWA
	// - Explicit ?view=desktop or ?view=pwa / cookie override
	adaptiveWebHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		// ConnectRPC direct proto calls
		if strings.HasPrefix(path, "/exa.language_server_pb.") {
			web.GzipHandler(p).ServeHTTP(w, r)
			return
		}

		// Embedded web files for mobile PWA
		if path == "/style.css" || strings.HasPrefix(path, "/js/") || strings.HasPrefix(path, "/i18n/") || path == "/mermaid.min.js" ||
			path == "/manifest.json" || path == "/manifest-en.json" || path == "/manifest-ja.json" || path == "/manifest-zh-hant.json" || path == "/manifest-tr.json" || path == "/manifest-vi.json" || path == "/manifest-ko.json" || path == "/manifest-pt-br.json" || path == "/manifest-ru.json" || path == "/manifest-es.json" || path == "/manifest-de.json" || path == "/manifest-fr.json" || path == "/manifest-id.json" || path == "/manifest-th.json" || path == "/sw.js" || path == "/favicon.ico" || strings.HasPrefix(path, "/icons/") {
			webHandler.ServeHTTP(w, r)
			return
		}

		// Desktop static asset fallback
		if proxy.IsDesktopStaticPath(path) {
			web.GzipHandler(http.HandlerFunc(p.HandleDesktopStatic)).ServeHTTP(w, r)
			return
		}

		// Determine view mode (desktop vs pwa).
		// When connected to agy CLI without an explicit ?view= or cookie override, default PC
		// browsers to PWA so CLI-originated history conversations remain immediately visible.
		viewMode := determineViewModeForUpstream(r, p.IsCLIUpstream())
		qv := r.URL.Query().Get("view")
		if qv == "" {
			qv = r.URL.Query().Get("mode")
		}

		// Explicit ?view query parameter overrides viewMode and sets cookie
		if qv != "" {
			http.SetCookie(w, &http.Cookie{
				Name:     "agy_view_mode",
				Value:    viewMode,
				Path:     "/",
				MaxAge:   86400 * 365,
				SameSite: http.SameSiteLaxMode,
			})
		}

		if viewMode == "desktop" {
			if e2ee.IsRelayTransport(r.Context()) && !e2ee.IsE2EEDecrypted(r.Context()) {
				serveDesktopRelayShellPage(w, r)
				return
			}
			if !authHandler.RequestAuthorized(r) {
				if e2ee.IsE2EEDecrypted(r.Context()) {
					http.Error(w, "unauthorized", http.StatusUnauthorized)
					return
				}
				serveDesktopPairingPage(w, r)
				return
			}
			desktopIndexGzipHandler.ServeHTTP(w, r)
			return
		}

		// Mobile / tablet view
		webHandler.ServeHTTP(w, r)
	})

	rootMux.Handle("/", adaptiveWebHandler)

	// Inject managed cloud tunnel domain in response headers for authenticated client auto-discovery and healing
	var innerHandler http.Handler = rootMux
	if hubMgr != nil {
		innerHandler = hubMgr.WrapHandler(rootMux)
	} else if opts.NodeAgent != nil {
		innerHandler = opts.NodeAgent.WrapHandler(rootMux)
	}
	endpointHeadersMiddleware := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/auth/pair" && r.URL.Path != "/api/v1/e2ee/pair" && authHandler.RequestAuthorized(r) {
			if cloudURL := authHandler.CloudURLForRequest(r); cloudURL != "" {
				w.Header().Set("X-Antigravity-Cloud-URL", cloudURL)
			}
			if lanURL := authHandler.LANURL(); lanURL != "" {
				w.Header().Set("X-Antigravity-Lan-URL", lanURL)
			}
		}
		innerHandler.ServeHTTP(w, r)
	})

	// Wrap with security headers, authentication policy, and route/transport-aware body ceiling:
	// - Direct (non-relay) authenticated POST /api/v1/attachments: up to 200 MB (streamed to disk)
	// - Outer POST /api/v1/e2ee/rpc: 64 MiB + 64 KiB envelope headroom
	// - All other routes (and relay inner requests): 64 MiB default safety ceiling
	routeBodyLimit := func(r *http.Request) int64 {
		if r.Method == http.MethodPost {
			switch r.URL.Path {
			case "/api/v1/attachments":
				if !e2ee.IsRelayTransport(r.Context()) && !e2ee.IsE2EEDecrypted(r.Context()) {
					return proxy.DirectAttachmentRouteMaxBytes()
				}
				return e2ee.MaxRelayPayloadBytes
			case "/api/v1/e2ee/rpc":
				return e2ee.MaxEncryptedRPCBytes
			}
		}
		return 64 * 1024 * 1024
	}
	bodyLimitedHandler := auth.MaxBytesMiddlewareFunc(routeBodyLimit, endpointHeadersMiddleware)
	finalRouter := auth.SecurityHeadersMiddleware(auth.AuthMiddlewareWithPolicy(authStore, bodyLimitedHandler, authPolicy))
	e2eeHandler.InnerHandler = finalRouter
	return finalRouter
}

// sanitizeLocalRedirect restricts ?redirect= targets to safe local paths (SEC-06),
// preventing open redirects to external hosts or protocol-relative URLs.
func sanitizeLocalRedirect(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" || !strings.HasPrefix(u, "/") || strings.HasPrefix(u, "//") || strings.ContainsAny(u, "\\\r\n\t") {
		return "/"
	}
	if u == "/onboarding" || strings.HasPrefix(u, "/onboarding?") || strings.HasPrefix(u, "/onboarding/") {
		return "/"
	}
	return u
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		slog.Warn("[HTTP] Failed to encode JSON response", "err", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(status)
	w.Write(data)
}

// determineViewMode detects whether the client should receive the desktop workbench or mobile PWA.
// - Computers/PC (Mac, Windows, Linux) -> "desktop"
// - iPhone or Tablets (iPad, Android, Mobile, Tablet) -> "pwa"
// - Explicit ?view=desktop or ?view=pwa (or cookie) overrides default.
func determineViewMode(r *http.Request) string {
	return determineViewModeForUpstream(r, false)
}

// determineViewModeForUpstream extends determineViewMode with upstream-mode awareness:
// when connected to Antigravity CLI (`agy`), the official Desktop Workbench UI hides CLI-source
// history conversations, so default PC browsers on `/` land on PWA unless explicitly overridden
// via `?view=desktop` or the `agy_view_mode` cookie.
func determineViewModeForUpstream(r *http.Request, isCLIUpstream bool) string {
	// 1. Explicit query parameter (?view=desktop / ?view=pwa / ?view=mobile)
	qView := strings.ToLower(r.URL.Query().Get("view"))
	if qView == "" {
		qView = strings.ToLower(r.URL.Query().Get("mode"))
	}
	if qView == "desktop" || qView == "pc" {
		return "desktop"
	}
	if qView == "pwa" || qView == "mobile" || qView == "phone" || qView == "tablet" || qView == "ipad" {
		return "pwa"
	}

	// 2. Explicit cookie (agy_view_mode)
	if c, err := r.Cookie("agy_view_mode"); err == nil {
		val := strings.ToLower(c.Value)
		if val == "desktop" {
			return "desktop"
		}
		if val == "pwa" || val == "mobile" {
			return "pwa"
		}
	}

	// 3. User-Agent detection:
	// iPhone or Tablet (iPad, Android, Mobile, Tablet) -> PWA
	ua := strings.ToLower(r.UserAgent())
	isPhoneOrTablet := strings.Contains(ua, "iphone") || strings.Contains(ua, "ipod") ||
		strings.Contains(ua, "ipad") || strings.Contains(ua, "tablet") ||
		strings.Contains(ua, "android") || strings.Contains(ua, "mobile")

	if isPhoneOrTablet {
		return "pwa"
	}

	// 4. agy CLI upstream: default PC browsers to PWA so CLI history conversations are visible.
	if isCLIUpstream {
		return "pwa"
	}

	// Default to desktop for PC / Computer (Mac, Windows, Linux)
	return "desktop"
}

// resolvePairedStreamDeviceID extracts the real paired device_id for active WebSocket
// stream tracking (used to suppress redundant foreground Live Activity APNs pushes).
// Under TrustLAN or loopback access, AuthMiddleware injects synthetic IDs ("lan-<ip>"
// or "admin-local") without inspecting Bearer/Cookie/ticket credentials; resolve the
// real paired device_id first so LAN/Wi-Fi foreground suppression matches PushDeviceStore.
func resolvePairedStreamDeviceID(r *http.Request, store *auth.AuthStore) string {
	if r == nil {
		return ""
	}
	var ctxID string
	if dev, ok := auth.DeviceFromContext(r.Context()); ok && dev != nil {
		ctxID = strings.TrimSpace(dev.DeviceID)
		if ctxID != "" && ctxID != "admin-local" && !strings.HasPrefix(ctxID, "lan-") {
			return ctxID
		}
	}
	if store != nil {
		if tok := auth.ExtractToken(r); tok != "" {
			if dev, ok := store.ValidateToken(tok); ok && dev != nil && strings.TrimSpace(dev.DeviceID) != "" {
				return strings.TrimSpace(dev.DeviceID)
			}
		}
		if r.URL != nil {
			if ticket := strings.TrimSpace(r.URL.Query().Get("ticket")); ticket != "" {
				if dev, ok := store.ValidateWSTicket(ticket); ok && dev != nil && strings.TrimSpace(dev.DeviceID) != "" {
					return strings.TrimSpace(dev.DeviceID)
				}
			}
		}
	}
	return ctxID
}
