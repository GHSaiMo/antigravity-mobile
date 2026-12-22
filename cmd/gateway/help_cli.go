package main

import (
	"fmt"

	"antigravity-mobile/internal/i18n"
)

func runHelpCmd() {
	if i18n.IsZh() {
		fmt.Printf(`Multigravity (mgy) %s - Antigravity 统一移动伴侣与远程网关

用法:
  mgy [子命令] [参数]

常用子命令:
  run (默认)        启动网关服务 (局域网直连 + Cloudflare 专属 HTTPS 隧道)
  hub               以统一 Hub 模式启动或管理多机集群 (支持 scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              以局域网节点模式启动 mgy 并接入 Hub (支持 -hub/-code/-secret/-name)
  pair              向正在运行的网关申请配对二维码/链接 (支持 -open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         查看或复制 PC 桌面工作台 / 手机 PWA 固定访问地址 (支持 -c / -open / -plain / -pwa / -desktop)
  cockpit           交互式配置 Cockpit 报表服务与安全 Token (支持 status/token/restart/remove)
  cloudflare (cf)   交互式配置 Cloudflare 专属穿透隧道与域名 (支持 status/reset/enable)
  lan               交互式配置局域网安全配对策略 (支持 status/trust/pair)
  list              查看所有已配对授权的移动设备 (支持在线与离线查看 / --json)
  clear [all|id]    清除已配对的设备授权 (支持: mgy clear all 或 mgy clear <device-id> / --json)
  service           安装与管理开机自动接管后台服务 (install/uninstall/start/stop/restart/status/logs)
  update            检查并一键更新 mgy 网关到最新正式版 (支持 -check/-force/-beta/-version/--json)
  status            查看网关在线状态、上游连接、后台服务与端点概况 (支持 --json / --no-service)
  instances         列出本机所有实例（默认 / --profile / ParaGravity 分身）的端口与运行状态 (支持 --json)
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
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> 界面与终端语言 (默认: 自适应系统语言, 环境变量: MGY_LANG)
  -log-file <文件路径>    追加写入运行日志并自动按 10MB 轮转 (环境变量: MULTIGRAVITY_LOG_FILE)
  -cli                    自动托管启动 Antigravity CLI (agy --csrf_token=<随机UUID> remote-control serve, 环境变量: MGY_AUTO_START_CLI=1)
  -dual                   单机同时连接 Antigravity 桌面客户端与 CLI (agy)，会话自动聚合且 CLI 带 [CLI] 前缀 (环境变量: MGY_DUAL_UPSTREAM=1)
  --profile <名称>        启用独立多实例隔离配置 (~/.multigravity/profiles/<名称>, 自动持久化独立端口与 <主机名> · <名称> 标识, 环境变量: MGY_PROFILE)
  --antigravity-data-dir <路径> 指定并严格钉死上游 Antigravity 数据目录 (支持 ParaGravity 目录或直指 .gemini/antigravity, 环境变量: MGY_ANTIGRAVITY_DATA_DIR)
  --host-name <显示名>    自定义手机端与推送通知中的主机显示名 (环境变量: MGY_GATEWAY_NAME)
`, Version)
	} else if i18n.IsZhHant() {
		fmt.Printf(`Multigravity (mgy) %s - Antigravity 統一行動伴侶與遠端閘道

用法:
  mgy [子指令] [參數]

常用子指令:
  run (預設)        啟動閘道服務 (區域網路直連 + Cloudflare 專屬 HTTPS 通道)
  hub               以統一 Hub 模式啟動或管理多機叢集 (支援 scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              以區域網路節點模式啟動 mgy 並接入 Hub (支援 -hub/-code/-secret/-name)
  pair              向執行中的閘道申請配對 QR Code / 連結 (支援 -open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         檢視或複製 PC 桌面工作台 / 手機 PWA 固定存取位址 (支援 -c / -open / -plain / -pwa / -desktop)
  cockpit           互動式設定 Cockpit 報表服務與安全 Token (支援 status/token/restart/remove)
  cloudflare (cf)   互動式設定 Cloudflare 專屬穿透通道與網域 (支援 status/reset/enable)
  lan               互動式設定區域網路安全配對原則 (支援 status/trust/pair)
  list              檢視所有已配對授權的行動裝置 (支援線上與離線檢視 / --json)
  clear [all|id]    清除已配對的裝置授權 (支援: mgy clear all 或 mgy clear <device-id> / --json)
  service           安裝與管理開機自動接管背景服務 (install/uninstall/start/stop/restart/status/logs)
  update            檢查並一鍵更新 mgy 閘道至最新正式版 (支援 -check/-force/-beta/-version/--json)
  status            檢視閘道線上狀態、上游連線、背景服務與端點概況 (支援 --json / --no-service)
  instances         列出本機所有實例（預設 / --profile / ParaGravity 分身）的連接埠與執行狀態 (支援 --json)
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
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> 介面與終端機語言 (預設: 自動偵測系統語言, 環境變數: MGY_LANG)
  -log-file <檔案路徑>        附加寫入執行日誌並自動按 10MB 輪替 (環境變數: MULTIGRAVITY_LOG_FILE)
  -cli                        自動託管啟動 Antigravity CLI (agy --csrf_token=<隨機UUID> remote-control serve, 環境變數: MGY_AUTO_START_CLI=1)
  -dual                       單機同時連線 Antigravity 桌面用戶端與 CLI (agy)，對話自動聚合且 CLI 帶 [CLI] 前綴 (環境變數: MGY_DUAL_UPSTREAM=1)
`, Version)
	} else if i18n.IsJa() {
		fmt.Printf(`Multigravity (mgy) %s - Antigravity 統合モバイルゲートウェイ

使い方:
  mgy [サブコマンド] [オプション]

主なサブコマンド:
  run (既定)        ゲートウェイを起動 (LAN 直結 + Cloudflare 専用 HTTPS トンネル)
  hub               統合 Hub モードでマルチホストを管理 (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              LAN ノードとして起動し Hub に接続 (-hub/-code/-secret/-name)
  pair              ペアリング QR コード/リンクまたは 6 桁 Hub 確認コードを発行 (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         PC デスクトップ / スマホ PWA の固定アクセス URL を表示・コピー (-c / -open / -plain / -pwa / -desktop)
  cockpit           Cockpit レポートサービスとトークンを設定 (status/token/restart/remove)
  cloudflare (cf)   Cloudflare トンネルとドメインを設定 (status/reset/enable)
  lan               LAN ペアリングセキュリティポリシーを設定 (status/trust/pair)
  list              ペアリング済みモバイル端末一覧を表示 (オンライン・オフライン / --json 対応)
  clear [all|id]    ペアリング済み端末の認可を取り消し (mgy clear all / mgy clear <device-id> / --json)
  service           自動起動バックグラウンドサービスを管理 (install/uninstall/start/stop/restart/status/logs)
  update            mgy ゲートウェイを最新リリースへ更新 (-check/-force/-beta/-version/--json)
  status            ゲートウェイ状態・上流接続・サービス・エンドポイントを表示 (--json / --no-service 対応)
  instances         ローカルの全インスタンス（既定 / --profile / ParaGravity）のポートと稼働状態を一覧表示 (--json 対応)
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
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> 表示およびターミナル言語 (既定: システムロケール自動検出, 環境変数: MGY_LANG)
  -log-file <ファイルパス>    実行ログを追記出力し 10MB ごとに自動ローテーション (環境変数: MULTIGRAVITY_LOG_FILE)
  -cli                        Antigravity CLI (agy --csrf_token=<ランダムUUID> remote-control serve) を自動起動・管理 (環境変数: MGY_AUTO_START_CLI=1)
  -dual                       1台で Antigravity デスクトップと CLI (agy) に同時接続（CLI 側は [CLI] 接頭辞付き、環境変数: MGY_DUAL_UPSTREAM=1)
`, Version)
	} else if i18n.IsTr() {
		fmt.Printf(`Multigravity (mgy) %s - Antigravity için Birleşik Mobil Gateway

Kullanım:
  mgy [alt komut] [bayraklar]

Temel Alt Komutlar:
  run (varsayılan)  Gateway servisini başlat (Doğrudan LAN + Cloudflare özel HTTPS tüneli)
  hub               Birleşik Hub çoklu ana bilgisayar kümesini başlat veya yönet (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              mgy'yi yerel ağ düğümü olarak başlat ve bir Hub'a katıl (-hub/-code/-secret/-name)
  pair              Yeni eşleştirme QR/bağlantısı veya 6 karakterli Hub onay kodu al (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         Masaüstü Web / Mobil PWA erişim adreslerini görüntüle veya kopyala (-c / -open / -plain / -pwa / -desktop)
  cockpit           Cockpit rapor servisini ve Token ayarını etkileşimli yapılandır (status/token/restart/remove)
  cloudflare (cf)   Cloudflare tünelini ve alan adını etkileşimli yapılandır (status/reset/enable)
  lan               Yerel ağ eşleştirme güvenlik politikasını etkileşimli yapılandır (status/trust/pair)
  list              Eşleştirilmiş ve yetkilendirilmiş tüm mobil cihazları listele (çevrimiçi ve çevrimdışı / --json)
  clear [all|id]    Eşleştirilmiş cihaz yetkilerini iptal et (mgy clear all veya mgy clear <device-id> / --json)
  service           Otomatik başlayan arka plan servisini kur ve yönet (install/uninstall/start/stop/restart/status/logs)
  update            mgy Gateway'i en son sürüme denetle ve güncelle (-check/-force/-beta/-version/--json)
  status            Ağ geçidi durumunu, yukarı akış bağlantısını ve uç noktaları göster (--json / --no-service)
  instances         Tüm yerel örnekleri (varsayılan / --profile / ParaGravity) port ve durumlarıyla listele (--json)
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
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> Arayüz ve terminal dili (varsayılan: sistem dilini otomatik algıla, ortam: MGY_LANG)
  -log-file <dosya-yolu>      Çalışma günlüklerini otomatik 10MB döndürme ile dosyaya ekle (ortam: MULTIGRAVITY_LOG_FILE)
  -cli                        Antigravity CLI'yi otomatik başlat ve yönet (agy --csrf_token=<rastgele-uuid> remote-control serve, ortam: MGY_AUTO_START_CLI=1)
  -dual                       Aynı makinede hem Antigravity Masaüstü hem CLI (agy) bağlan ([CLI] öneki ile, ortam: MGY_DUAL_UPSTREAM=1)
`, Version)
	} else if i18n.IsVi() {
		fmt.Printf(`Multigravity (mgy) %s - Gateway di động hợp nhất cho Antigravity

Cách dùng:
  mgy [lệnh-con] [tùy-chọn]

Các lệnh con phổ biến:
  run (mặc định)    Khởi chạy dịch vụ Gateway (LAN trực tiếp + đường hầm HTTPS Cloudflare riêng)
  hub               Khởi chạy hoặc quản lý cụm Hub đa máy chủ (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Chạy mgy ở chế độ nút LAN và tham gia Hub (-hub/-code/-secret/-name)
  pair              Tạo mã QR/liên kết ghép nối mới hoặc mã xác nhận Hub 6 ký tự (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         Xem hoặc sao chép địa chỉ truy cập cố định cho PC Desktop / Mobile PWA (-c / -open / -plain / -pwa / -desktop)
  cockpit           Cấu hình tương tác dịch vụ báo cáo Cockpit & token (status/token/restart/remove)
  cloudflare (cf)   Cấu hình tương tác đường hầm & tên miền Cloudflare (status/reset/enable)
  lan               Cấu hình tương tác chính sách bảo mật ghép nối LAN (status/trust/pair)
  list              Liệt kê tất cả thiết bị di động đã ghép nối và được ủy quyền (trực tuyến & ngoại tuyến / --json)
  clear [all|id]    Thu hồi quyền truy cập thiết bị đã ghép nối (mgy clear all hoặc mgy clear <device-id> / --json)
  service           Cài đặt & quản lý dịch vụ nền tự khởi động gốc (install/uninstall/start/stop/restart/status/logs)
  update            Kiểm tra và cập nhật Gateway mgy lên phiên bản mới nhất (-check/-force/-beta/-version/--json)
  status            Xem trạng thái gateway, kết nối Antigravity, dịch vụ nền và điểm cuối (--json / --no-service)
  instances         Liệt kê mọi phiên bản trên máy (mặc định / --profile / ParaGravity) cùng cổng và trạng thái (--json)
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
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> Ngôn ngữ giao diện và terminal (mặc định: tự nhận ngôn ngữ hệ thống, env: MGY_LANG)
  -log-file <đường-dẫn>       Ghi thêm nhật ký chạy với tự động xoay vòng 10MB (env: MULTIGRAVITY_LOG_FILE)
  -cli                        Tự khởi chạy & giám sát Antigravity CLI (agy --csrf_token=<uuid-ngẫu-nhiên> remote-control serve, env: MGY_AUTO_START_CLI=1)
  -dual                       Kết nối đồng thời Antigravity Desktop và CLI (agy) trên cùng một máy ([CLI], env: MGY_DUAL_UPSTREAM=1)
`, Version)
	} else if i18n.IsKo() {
		fmt.Printf(`Multigravity (mgy) %s - Antigravity 통합 모바일 게이트웨이

사용법:
  mgy [하위 명령] [플래그]

주요 하위 명령:
  run (기본값)      게이트웨이 서비스 시작 (LAN 직접 연결 + Cloudflare 전용 HTTPS 터널)
  hub               다중 호스트 Hub 클러스터 시작 또는 관리 (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              mgy를 LAN 노드로 실행하여 Hub에 참여 (-hub/-code/-secret/-name)
  pair              새 페어링 QR/링크 또는 6자리 Hub 확인 코드 발급 (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         PC 데스크톱 / 모바일 PWA 고정 접속 URL 조회 및 복사 (-c / -open / -plain / -pwa / -desktop)
  cockpit           Cockpit 리포트 서비스 및 토큰 대화형 설정 (status/token/restart/remove)
  cloudflare (cf)   Cloudflare 터널 및 도메인 대화형 설정 (status/reset/enable)
  lan               LAN 페어링 보안 정책 대화형 설정 (status/trust/pair)
  list              페어링 및 승인된 모든 모바일 기기 목록 표시 (온라인 및 오프라인 / --json)
  clear [all|id]    페어링된 기기 인증 해제 (mgy clear all 또는 mgy clear <device-id> / --json)
  service           자동 시작 백그라운드 서비스 설치 및 관리 (install/uninstall/start/stop/restart/status/logs)
  update            mgy 게이트웨이 최신 버전 확인 및 업데이트 (-check/-force/-beta/-version/--json)
  status            게이트웨이 상태, 업스트림 연결, 백그라운드 서비스 및 엔드포인트 표시 (--json / --no-service)
  instances         로컬 인스턴스(기본 / --profile / ParaGravity)의 포트와 실행 상태 목록 표시 (--json)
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
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> UI 및 터미널 언어 (기본값: 시스템 언어 자동 감지, env: MGY_LANG)
  -log-file <파일-경로>       10MB 자동 순환으로 실행 로그 파일에 기록 (env: MULTIGRAVITY_LOG_FILE)
  -cli                        Antigravity CLI 자동 실행 및 관리 (agy --csrf_token=<무작위-UUID> remote-control serve, env: MGY_AUTO_START_CLI=1)
  -dual                       한 기기에서 Antigravity 데스크톱과 CLI (agy)에 동시 연결 ([CLI] 접두사, env: MGY_DUAL_UPSTREAM=1)
`, Version)
	} else if i18n.IsPtBR() {
		fmt.Printf(`Multigravity (mgy) %s - Gateway móvel unificado para Antigravity

Uso:
  mgy [subcomando] [opções]

Subcomandos comuns:
  run (padrão)      Iniciar o serviço Gateway (LAN direta + túnel HTTPS dedicado Cloudflare)
  hub               Iniciar ou gerenciar cluster Hub multi-host (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Iniciar mgy como nó LAN e ingressar em um Hub (-hub/-code/-secret/-name)
  pair              Gerar novo QR/link de pareamento ou código Hub de 6 caracteres (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         Exibir ou copiar URLs fixas do Desktop Web / Mobile PWA (-c / -open / -plain / -pwa / -desktop)
  cockpit           Configurar interativamente o serviço Cockpit e token (status/token/restart/remove)
  cloudflare (cf)   Configurar interativamente o túnel e domínio Cloudflare (status/reset/enable)
  lan               Configurar interativamente a política de pareamento LAN (status/trust/pair)
  list              Listar todos os dispositivos móveis pareados e autorizados (online e offline / --json)
  clear [all|id]    Revogar credenciais de dispositivos pareados (mgy clear all ou mgy clear <device-id> / --json)
  service           Instalar e gerenciar serviço nativo em segundo plano (install/uninstall/start/stop/restart/status/logs)
  update            Verificar e atualizar o Gateway mgy para a versão mais recente (-check/-force/-beta/-version/--json)
  status            Exibir estado do gateway, conexão upstream, serviço e endpoints (--json / --no-service)
  instances         Listar instâncias locais (padrão / --profile / ParaGravity) com portas e estado (--json)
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
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> Idioma da interface e do terminal (padrão: idioma do sistema, env: MGY_LANG)
  -log-file <caminho>         Gravar logs de execução com rotação automática de 10 MB (env: MULTIGRAVITY_LOG_FILE)
  -cli                        Iniciar e supervisionar o Antigravity CLI automaticamente (agy --csrf_token=<uuid-aleatório> remote-control serve, env: MGY_AUTO_START_CLI=1)
  -dual                       Conectar simultaneamente ao Antigravity Desktop e CLI (agy) na mesma máquina ([CLI], env: MGY_DUAL_UPSTREAM=1)
`, Version)
	} else if i18n.IsRu() {
		fmt.Printf(`Multigravity (mgy) %s — Единый мобильный шлюз для Antigravity

Использование:
  mgy [подкоманда] [флаги]

Основные подкоманды:
  run (по умолч.)   Запустить шлюз (прямой LAN + выделенный HTTPS-туннель Cloudflare)
  hub               Запустить или управлять кластером Hub (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Запустить mgy в режиме узла LAN и подключиться к Hub (-hub/-code/-secret/-name)
  pair              Получить QR-код/ссылку сопряжения или 6-значный код Hub (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         Показать или скопировать постоянные адреса Desktop Web / PWA (-c / -open / -plain / -pwa / -desktop)
  cockpit           Настроить службу отчётов Cockpit и токен (status/token/restart/remove)
  cloudflare (cf)   Настроить туннель и домен Cloudflare (status/reset/enable)
  lan               Настроить политику безопасности LAN (status/trust/pair)
  list              Показать все сопряжённые устройства (онлайн и офлайн / --json)
  clear [all|id]    Отозвать доступ сопряжённых устройств (mgy clear all или mgy clear <device-id> / --json)
  service           Установить и управлять фоновым сервисом автозапуска (install/uninstall/start/stop/restart/status/logs)
  update            Проверить и обновить шлюз mgy до последней версии (-check/-force/-beta/-version/--json)
  status            Показать состояние шлюза, Antigravity, службы и адресов (--json / --no-service)
  instances         Список локальных экземпляров (по умолчанию / --profile / ParaGravity) с портами и состоянием (--json)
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
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> Язык интерфейса и терминала (по умолчанию: язык системы, env: MGY_LANG)
  -log-file <путь>            Дописывать логи в файл с авторотацией 10 МБ (env: MULTIGRAVITY_LOG_FILE)
  -cli                        Автозапуск и контроль Antigravity CLI (agy --csrf_token=<случайный-UUID> remote-control serve, env: MGY_AUTO_START_CLI=1)
  -dual                       Одновременное подключение к Antigravity Desktop и CLI (agy) на одном ПК ([CLI], env: MGY_DUAL_UPSTREAM=1)
`, Version)
	} else if i18n.IsEs() {
		fmt.Printf(`Multigravity (mgy) %s - Gateway móvil unificado para Antigravity

Uso:
  mgy [subcomando] [opciones]

Subcomandos principales:
  run (por defecto) Inicia el servicio Gateway (LAN directa + túnel HTTPS dedicado de Cloudflare)
  hub               Inicia o gestiona un clúster Hub multiequipo (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Inicia mgy como nodo LAN y se une a un Hub (-hub/-code/-secret/-name)
  pair              Solicita un nuevo QR/enlace de vinculación o código Hub de 6 caracteres (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         Muestra o copia las URLs fijas de Desktop Web / PWA móvil (-c / -open / -plain / -pwa / -desktop)
  cockpit           Configura el servicio de reportes Cockpit y su token (status/token/restart/remove)
  cloudflare (cf)   Configura el túnel y dominio de Cloudflare (status/reset/enable)
  lan               Configura la política de seguridad de vinculación LAN (status/trust/pair)
  list              Muestra todos los dispositivos vinculados y autorizados (en línea y sin conexión / --json)
  clear [all|id]    Revoca las credenciales de dispositivos vinculados (mgy clear all o mgy clear <device-id> / --json)
  service           Instala y gestiona el servicio de inicio automático en segundo plano (install/uninstall/start/stop/restart/status/logs)
  update            Comprueba y actualiza el Gateway mgy a la última versión (-check/-force/-beta/-version/--json)
  status            Muestra el estado del gateway, conexión con Antigravity, servicio y endpoints (--json / --no-service)
  instances         Lista las instancias locales (predeterminada / --profile / ParaGravity) con puertos y estado (--json)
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
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> Idioma de la interfaz y el terminal (por defecto: idioma del sistema, env: MGY_LANG)
  -log-file <ruta-archivo>    Guardar registros en archivo con rotación automática de 10 MB (env: MULTIGRAVITY_LOG_FILE)
  -cli                        Iniciar y supervisar Antigravity CLI automáticamente (agy --csrf_token=<UUID-aleatorio> remote-control serve, env: MGY_AUTO_START_CLI=1)
  -dual                       Conectar simultáneamente a Antigravity Desktop y CLI (agy) en un mismo equipo ([CLI], env: MGY_DUAL_UPSTREAM=1)
`, Version)
	} else if i18n.IsDe() {
		fmt.Printf(`Multigravity (mgy) %s - Einheitliches Mobile-Gateway für Antigravity

Verwendung:
  mgy [Unterbefehl] [Flags]

Häufige Unterbefehle:
  run (Standard)    Gateway-Dienst starten (direktes LAN + dedizierter Cloudflare-HTTPS-Tunnel)
  hub               Multi-Host-Hub-Cluster starten oder verwalten (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              mgy als LAN-Node starten und einem Hub beitreten (-hub/-code/-secret/-name)
  pair              Neuen Kopplungs-QR/Link oder 6-stelligen Hub-Code anfordern (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         Feste Zugriffs-URLs für Desktop Web / Mobile PWA anzeigen oder kopieren (-c / -open / -plain / -pwa / -desktop)
  cockpit           Cockpit-Berichtsdienst & Token interaktiv konfigurieren (status/token/restart/remove)
  cloudflare (cf)   Cloudflare-Tunnel & Domain interaktiv konfigurieren (status/reset/enable)
  lan               LAN-Kopplungsrichtlinie interaktiv konfigurieren (status/trust/pair)
  list              Alle gekoppelten und autorisierten Mobilgeräte anzeigen (online & offline / --json)
  clear [all|id]    Gekoppelte Geräteberechtigungen widerrufen (mgy clear all oder mgy clear <device-id> / --json)
  service           Autostart-Hintergrunddienst installieren & verwalten (install/uninstall/start/stop/restart/status/logs)
  update            mgy-Gateway prüfen und auf die neueste Version aktualisieren (-check/-force/-beta/-version/--json)
  status            Gateway-Status, Upstream-Verbindung, Dienst und Endpunkte anzeigen (--json / --no-service)
  instances         Lokale Instanzen (Standard / --profile / ParaGravity) mit Ports und Status auflisten (--json)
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
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> Sprache für Oberfläche und Terminal (Standard: Systemsprache, Env: MGY_LANG)
  -log-file <Dateipfad>       Laufzeit-Logs mit automatischer 10-MB-Rotation speichern (Env: MULTIGRAVITY_LOG_FILE)
  -cli                        Antigravity CLI automatisch starten & überwachen (agy --csrf_token=<zufällige-UUID> remote-control serve, Env: MGY_AUTO_START_CLI=1)
  -dual                       Gleichzeitig mit Antigravity Desktop und CLI (agy) auf einem Rechner verbinden ([CLI], Env: MGY_DUAL_UPSTREAM=1)
`, Version)
	} else if i18n.IsFr() {
		fmt.Printf(`Multigravity (mgy) %s - Passerelle mobile unifiée pour Antigravity

Utilisation :
  mgy [sous-commande] [options]

Sous-commandes courantes :
  run (par défaut)  Démarrer la passerelle (LAN direct + tunnel HTTPS dédié Cloudflare)
  hub               Démarrer ou gérer un cluster Hub multi-hôtes (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Démarrer mgy en nœud LAN et rejoindre un Hub (-hub/-code/-secret/-name)
  pair              Demander un nouveau QR/lien d'appairage ou code Hub à 6 caractères (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         Afficher ou copier les URL fixes Desktop Web / PWA mobile (-c / -open / -plain / -pwa / -desktop)
  cockpit           Configurer de façon interactive le service Cockpit et le jeton (status/token/restart/remove)
  cloudflare (cf)   Configurer de façon interactive le tunnel et domaine Cloudflare (status/reset/enable)
  lan               Configurer de façon interactive la politique d'appairage LAN (status/trust/pair)
  list              Lister tous les appareils mobiles appairés et autorisés (en ligne et hors ligne / --json)
  clear [all|id]    Révoquer les identifiants des appareils appairés (mgy clear all ou mgy clear <device-id> / --json)
  service           Installer et gérer le service d'arrière-plan natif (install/uninstall/start/stop/restart/status/logs)
  update            Vérifier et mettre à jour mgy vers la dernière version (-check/-force/-beta/-version/--json)
  status            Afficher l'état de la passerelle, la connexion Antigravity, le service et les points d'accès (--json / --no-service)
  instances         Lister les instances locales (par défaut / --profile / ParaGravity) avec ports et état (--json)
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
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> Langue de l'interface et du terminal (par défaut : langue du système, env : MGY_LANG)
  -log-file <chemin>          Ajouter les journaux d'exécution avec rotation auto à 10 Mo (env : MULTIGRAVITY_LOG_FILE)
  -cli                        Lancer et superviser Antigravity CLI automatiquement (agy --csrf_token=<uuid-aléatoire> remote-control serve, env : MGY_AUTO_START_CLI=1)
  -dual                       Connecter simultanément Antigravity Desktop et CLI (agy) sur la même machine ([CLI], env : MGY_DUAL_UPSTREAM=1)
`, Version)
	} else if i18n.IsId() {
		fmt.Printf(`Multigravity (mgy) %s - Gateway Seluler Terpadu untuk Antigravity

Penggunaan:
  mgy [subperintah] [opsi]

Subperintah Umum:
  run (bawaan)      Mulai layanan gateway (LAN langsung + terowongan HTTPS khusus Cloudflare)
  hub               Mulai atau kelola klaster Hub multi-host (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Mulai mgy sebagai node LAN dan gabung ke Hub (-hub/-code/-secret/-name)
  pair              Minta QR/tautan pemasangan baru atau kode konfirmasi Hub 6 karakter (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         Lihat atau salin URL akses tetap Desktop Web / Mobile PWA (-c / -open / -plain / -pwa / -desktop)
  cockpit           Konfigurasi layanan laporan Cockpit & token secara interaktif (status/token/restart/remove)
  cloudflare (cf)   Konfigurasi terowongan & domain Cloudflare secara interaktif (status/reset/enable)
  lan               Konfigurasi kebijakan keamanan pemasangan LAN secara interaktif (status/trust/pair)
  list              Tampilkan semua perangkat seluler yang terpasang dan diizinkan (online & offline / --json)
  clear [all|id]    Cabut kredensial perangkat yang terpasang (mgy clear all atau mgy clear <device-id> / --json)
  service           Pasang & kelola layanan latar belakang mulai otomatis asli (install/uninstall/start/stop/restart/status/logs)
  update            Periksa dan perbarui gateway mgy ke rilis terbaru (-check/-force/-beta/-version/--json)
  status            Tampilkan status gateway, koneksi upstream, layanan, dan endpoint (--json / --no-service)
  instances         Daftar instans lokal (default / --profile / ParaGravity) beserta port dan status (--json)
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
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> Bahasa antarmuka dan terminal (bawaan: deteksi bahasa sistem, env: MGY_LANG)
  -log-file <jalur-file>      Tambahkan log runtime dengan rotasi otomatis 10MB (env: MULTIGRAVITY_LOG_FILE)
  -cli                        Luncurkan & awasi Antigravity CLI otomatis (agy --csrf_token=<uuid-acak> remote-control serve, env: MGY_AUTO_START_CLI=1)
  -dual                       Hubungkan Antigravity Desktop dan CLI (agy) secara bersamaan di satu mesin ([CLI], env: MGY_DUAL_UPSTREAM=1)
`, Version)
	} else if i18n.IsTh() {
		fmt.Printf(`Multigravity (mgy) %s - เกตเวย์มือถือแบบรวมสำหรับ Antigravity

วิธีใช้งาน:
  mgy [คำสั่งย่อย] [แฟล็ก]

คำสั่งย่อยทั่วไป:
  run (ค่าเริ่มต้น)  เริ่มบริการเกตเวย์ (เชื่อมต่อตรงผ่าน LAN + อุโมงค์ HTTPS เฉพาะ Cloudflare)
  hub               เริ่มหรือจัดการคลัสเตอร์ Hub หลายโฮสต์ (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              เริ่ม mgy เป็นโหนด LAN และเข้าร่วม Hub (-hub/-code/-secret/-name)
  pair              ขอคิวอาร์โค้ด/ลิงก์จับคู่ใหม่ หรือรหัสยืนยัน Hub 6 หลัก (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         ดูหรือคัดลอกลิงก์ถาวรสำหรับ Desktop Web / PWA มือถือ (-c / -open / -plain / -pwa / -desktop)
  cockpit           ตั้งค่าบริการรายงาน Cockpit และโทเค็นแบบโต้ตอบ (status/token/restart/remove)
  cloudflare (cf)   ตั้งค่าอุโมงค์และโดเมน Cloudflare แบบโต้ตอบ (status/reset/enable)
  lan               ตั้งค่านโยบายความปลอดภัยการจับคู่ LAN แบบโต้ตอบ (status/trust/pair)
  list              แสดงอุปกรณ์มือถือที่จับคู่และได้รับอนุญาตทั้งหมด (ออนไลน์และออฟไลน์ / --json)
  clear [all|id]    เพิกถอนสิทธิ์อุปกรณ์ที่จับคู่ไว้ (mgy clear all หรือ mgy clear <device-id> / --json)
  service           ติดตั้งและจัดการบริการพื้นหลังเริ่มอัตโนมัติของระบบ (install/uninstall/start/stop/restart/status/logs)
  update            ตรวจสอบและอัปเดตเกตเวย์ mgy เป็นเวอร์ชันล่าสุด (-check/-force/-beta/-version/--json)
  status            ดูสถานะเกตเวย์ การเชื่อมต่อ Antigravity บริการพื้นหลัง และเอนด์พอยต์ (--json / --no-service)
  instances         แสดงอินสแตนซ์บนเครื่อง (ค่าเริ่มต้น / --profile / ParaGravity) พร้อมพอร์ตและสถานะ (--json)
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
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> ภาษาอินเทอร์เฟซและเทอร์มินัล (ค่าเริ่มต้น: ตามภาษาของระบบ, env: MGY_LANG)
  -log-file <เส้นทางไฟล์>      เขียนบันทึกการทำงานต่อท้ายไฟล์พร้อมหมุนเวียนทุก 10MB (env: MULTIGRAVITY_LOG_FILE)
  -cli                        เปิดและดูแล Antigravity CLI อัตโนมัติ (agy --csrf_token=<random-uuid> remote-control serve, env: MGY_AUTO_START_CLI=1)
  -dual                       เชื่อมต่อทั้ง Antigravity Desktop และ CLI (agy) พร้อมกันในเครื่องเดียว ([CLI], env: MGY_DUAL_UPSTREAM=1)
`, Version)
	} else if i18n.IsIt() {
		fmt.Printf(`Multigravity (mgy) %s - Gateway mobile unificato per Antigravity

Uso:
  mgy [sottocomando] [opzioni]

Sottocomandi principali:
  run (predefinito) Avvia il servizio gateway (LAN diretta + tunnel HTTPS dedicato Cloudflare)
  hub               Avvia o gestisce un cluster Hub multi-host (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Avvia mgy come nodo LAN e si unisce a un Hub (-hub/-code/-secret/-name)
  pair              Richiede un nuovo QR/link di associazione o un codice di conferma Hub a 6 caratteri (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         Mostra o copia gli URL fissi di Desktop Web / PWA mobile (-c / -open / -plain / -pwa / -desktop)
  cockpit           Configura in modo interattivo il servizio report Cockpit e il Token (status/token/restart/remove)
  cloudflare (cf)   Configura in modo interattivo il tunnel e il dominio Cloudflare (status/reset/enable)
  lan               Configura in modo interattivo la politica di sicurezza di associazione LAN (status/trust/pair)
  list              Elenca tutti i dispositivi mobili associati e autorizzati (online e offline / --json)
  clear [all|id]    Revoca le credenziali dei dispositivi associati (mgy clear all o mgy clear <device-id> / --json)
  service           Installa e gestisce il servizio in background nativo con avvio automatico (install/uninstall/start/stop/restart/status/logs)
  update            Verifica e aggiorna il gateway mgy all'ultima versione (-check/-force/-beta/-version/--json)
  status            Mostra stato del gateway, connessione upstream, servizio ed endpoint (--json / --no-service)
  instances         Elenca le istanze locali (predefinita / --profile / ParaGravity) con porte e stato (--json)
  stop              Arresta in modo sicuro il gateway locale in esecuzione (--json / --no-service)
  version           Mostra le informazioni sulla versione corrente (--json)
  help              Mostra questo messaggio di aiuto

Opzioni di avvio del gateway (per mgy o mgy run):
  -port <numero>               Porta di ascolto HTTP/WebSocket (predefinita: 58900, env: MULTIGRAVITY_PORT)
  -host <host/IP>              Indirizzo di ascolto (predefinito: "" tutte le interfacce IPv4, o dual-stack con -ipv6; 127.0.0.1 solo locale)
  -ipv6                        Attiva l'ascolto dual-stack IPv4/IPv6 per l'accesso diretto IPv6 DDNS/Tailscale (predefinito: false, env: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <percorso-cert>    File certificato PEM HTTPS nativo facoltativo (con -tls-key, env: MGY_TLS_CERT)
  -tls-key <percorso-chiave>   File chiave privata PEM HTTPS nativa facoltativa (ricarica automatica ACME, env: MGY_TLS_KEY)
  -tls-port <numero>           Porta dedicata per HTTPS nativo (predefinita: 58943, env: MGY_TLS_PORT)
  -qr=<true|false>             Stampa il codice QR di associazione all'avvio (predefinito: true)
  -poll <secondi>              Intervallo di controllo stato di Antigravity (predefinito: 5 s)
  -ddns <dominio/IP>           Dominio DDNS pubblico o indirizzo IP fisso
  -trust-lan=<true|false>      Considera affidabile l'accesso LAN senza codice di associazione (predefinito: false, env: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>        Impedisce la sospensione dell'host solo durante attività in corso (predefinito: true, env: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> Lingua di interfaccia e terminale (predefinita: lingua di sistema, env: MGY_LANG)
  -log-file <percorso-file>    Accoda i log di esecuzione con rotazione automatica a 10 MB (env: MULTIGRAVITY_LOG_FILE)
  -cli                         Avvia e supervisiona automaticamente Antigravity CLI (agy --csrf_token=<uuid-casuale> remote-control serve, env: MGY_AUTO_START_CLI=1)
  -dual                        Connette contemporaneamente Antigravity Desktop e CLI (agy) sulla stessa macchina ([CLI], env: MGY_DUAL_UPSTREAM=1)
  --profile <nome>             Avvia un profilo multi-istanza isolato (~/.multigravity/profiles/<nome>, porta persistente ed etichetta "<Host> · <nome>", env: MGY_PROFILE)
  --antigravity-data-dir <dir> Vincola il rilevamento upstream e i dati a una specifica directory di Antigravity (env: MGY_ANTIGRAVITY_DATA_DIR)
  --host-name <nome>           Personalizza il nome host visualizzato su mobile e nelle notifiche push (env: MGY_GATEWAY_NAME)
`, Version)
	} else if i18n.IsPl() {
		fmt.Printf(`Multigravity (mgy) %s - Zunifikowana brama mobilna dla Antigravity

Użycie:
  mgy [polecenie] [flagi]

Podstawowe polecenia:
  run (domyślne)    Uruchom usługę bramy (bezpośredni LAN + dedykowany tunel HTTPS Cloudflare)
  hub               Uruchom lub zarządzaj wielohostowym klastrem Hub (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Uruchom mgy jako węzeł LAN i dołącz do Huba (-hub/-code/-secret/-name)
  pair              Wygeneruj nowy kod QR/link parowania lub 6-znakowy kod potwierdzenia Hub (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         Wyświetl lub skopiuj stałe adresy URL dla Desktop Web / Mobile PWA (-c / -open / -plain / -pwa / -desktop)
  cockpit           Interaktywnie skonfiguruj usługę raportów Cockpit i Token (status/token/restart/remove)
  cloudflare (cf)   Interaktywnie skonfiguruj tunel i domenę Cloudflare (status/reset/enable)
  lan               Interaktywnie skonfiguruj politykę bezpieczeństwa parowania LAN (status/trust/pair)
  list              Wyświetl wszystkie sparowane i autoryzowane urządzenia mobilne (online i offline / --json)
  clear [all|id]    Cofnij uprawnienia sparowanych urządzeń (mgy clear all lub mgy clear <device-id> / --json)
  service           Zainstaluj i zarządzaj natywną usługą w tle z autostartem (install/uninstall/start/stop/restart/status/logs)
  update            Sprawdź i zaktualizuj bramę mgy do najnowszej wersji (-check/-force/-beta/-version/--json)
  status            Sprawdź stan bramy, połączenie upstream, usługę i punkty końcowe (--json / --no-service)
  instances         Wyświetl lokalne instancje (domyślna / --profile / ParaGravity) z portami i stanem (--json)
  stop              Bezpiecznie zatrzymaj działającą lokalną bramę (--json / --no-service)
  version           Wyświetl informacje o bieżącej wersji (--json)
  help              Wyświetl tę pomoc

Flagi uruchomienia bramy (dla mgy lub mgy run):
  -port <numer>                Port nasłuchu HTTP/WebSocket (domyślnie: 58900, env: MULTIGRAVITY_PORT)
  -host <host/IP>              Adres nasłuchu (domyślnie: "" wszystkie interfejsy IPv4 lub dual-stack z -ipv6; 127.0.0.1 tylko lokalnie)
  -ipv6                        Włącz nasłuch dual-stack IPv4/IPv6 dla bezpośredniego dostępu IPv6 DDNS/Tailscale (domyślnie: false, env: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <ścieżka-cert>     Opcjonalny plik certyfikatu PEM natywnego HTTPS (w parze z -tls-key, env: MGY_TLS_CERT)
  -tls-key <ścieżka-klucza>    Opcjonalny plik klucza prywatnego PEM natywnego HTTPS (auto-przeładowanie ACME, env: MGY_TLS_KEY)
  -tls-port <numer>            Dedykowany port natywnego HTTPS (domyślnie: 58943, env: MGY_TLS_PORT)
  -qr=<true|false>             Wyświetl kod QR parowania przy starcie (domyślnie: true)
  -poll <sekundy>              Interwał sprawdzania stanu Antigravity (domyślnie: 5 s)
  -ddns <domena/IP>            Publiczna domena DDNS lub stały adres IP
  -trust-lan=<true|false>      Ufaj połączeniom w sieci LAN bez kodu parowania (domyślnie: false, env: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>        Blokuj uśpienie hosta tylko podczas aktywnych zadań (domyślnie: true, env: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> Język interfejsu i terminala (domyślnie: język systemu, env: MGY_LANG)
  -log-file <ścieżka-pliku>    Dopisz logi działania z automatyczną rotacją co 10 MB (env: MULTIGRAVITY_LOG_FILE)
  -cli                         Automatycznie uruchom i nadzoruj Antigravity CLI (agy --csrf_token=<losowe-uuid> remote-control serve, env: MGY_AUTO_START_CLI=1)
  -dual                        Połącz jednocześnie z Antigravity Desktop i CLI (agy) na jednej maszynie ([CLI], env: MGY_DUAL_UPSTREAM=1)
  --profile <nazwa>            Uruchom izolowany profil wieloinstancyjny (~/.multigravity/profiles/<nazwa>, stały port i etykieta "<Host> · <nazwa>", env: MGY_PROFILE)
  --antigravity-data-dir <dir> Przypnij wykrywanie upstream i ścieżki danych do konkretnego katalogu Antigravity (env: MGY_ANTIGRAVITY_DATA_DIR)
  --host-name <nazwa>          Nadpisz wyświetlaną nazwę hosta w aplikacji mobilnej i powiadomieniach push (env: MGY_GATEWAY_NAME)
`, Version)
	} else if i18n.IsAr() {
		fmt.Printf(`Multigravity (mgy) %s - بوابة الجوال الموحّدة لـ Antigravity

الاستخدام:
  mgy [أمر فرعي] [خيارات]

الأوامر الفرعية الأساسية:
  run (افتراضي)     تشغيل خدمة البوابة (LAN مباشر + نفق HTTPS مخصص عبر Cloudflare)
  hub               تشغيل أو إدارة مجموعة Hub متعددة المضيفين (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              تشغيل mgy كعقدة LAN والانضمام إلى Hub (-hub/-code/-secret/-name)
  pair              إنشاء رمز QR أو رابط إقران جديد أو رمز تأكيد Hub من 6 أحرف (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         عرض أو نسخ الروابط الدائمة لـ Desktop Web و Mobile PWA (-c / -open / -plain / -pwa / -desktop)
  cockpit           إعداد خدمة تقارير Cockpit والـ Token تفاعلياً (status/token/restart/remove)
  cloudflare (cf)   إعداد نفق ونطاق Cloudflare تفاعلياً (status/reset/enable)
  lan               إعداد سياسة أمان الإقران عبر LAN تفاعلياً (status/trust/pair)
  list              عرض جميع أجهزة الجوال المقترنة والمفوّضة (متصلة وغير متصلة / --json)
  clear [all|id]    إلغاء تفويضات الأجهزة المقترنة (mgy clear all أو mgy clear <device-id> / --json)
  service           تثبيت وإدارة خدمة الخلفية الأصلية مع التشغيل التلقائي (install/uninstall/start/stop/restart/status/logs)
  update            التحقق من تحديثات بوابة mgy وتثبيتها (-check/-force/-beta/-version/--json)
  status            فحص حالة البوابة واتصال المنبع والخدمة ونقاط النهاية (--json / --no-service)
  instances         عرض مثيلات الجهاز المحلية (افتراضي / --profile / ParaGravity) مع المنافذ والحالة (--json)
  stop              إيقاف البوابة المحلية العاملة بأمان (--json / --no-service)
  version           عرض معلومات الإصدار الحالي (--json)
  help              عرض رسالة المساعدة هذه

خيارات تشغيل البوابة (لـ mgy أو mgy run):
  -port <رقم>                  منفذ الاستماع لـ HTTP/WebSocket (الافتراضي: 58900، المتغير: MULTIGRAVITY_PORT)
  -host <مضيف/IP>              عنوان الاستماع (الافتراضي: "" كل واجهات IPv4 أو مزدوج مع -ipv6؛ 127.0.0.1 محلي فقط)
  -ipv6                        تفعيل الاستماع المزدوج IPv4/IPv6 للوصول المباشر عبر IPv6 DDNS/Tailscale (الافتراضي: false، المتغير: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <مسار-الشهادة>     ملف شهادة PEM اختياري لـ HTTPS الأصلي (مع -tls-key، المتغير: MGY_TLS_CERT)
  -tls-key <مسار-المفتاح>      ملف المفتاح الخاص PEM اختياري لـ HTTPS الأصلي (إعادة تحميل ACME تلقائية، المتغير: MGY_TLS_KEY)
  -tls-port <رقم>              منفذ HTTPS الأصلي المخصص (الافتراضي: 58943، المتغير: MGY_TLS_PORT)
  -qr=<true|false>             عرض رمز QR للإقران عند البدء (الافتراضي: true)
  -poll <ثوانٍ>                الفاصل الزمني لفحص حالة Antigravity (الافتراضي: 5 ثوانٍ)
  -ddns <نطاق/IP>              نطاق DDNS عام أو عنوان IP ثابت
  -trust-lan=<true|false>      الوثوق باتصالات شبكة LAN دون رمز إقران (الافتراضي: false، المتغير: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>        منع سكون الجهاز المضيف فقط أثناء المهام النشطة (الافتراضي: true، المتغير: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> لغة الواجهة والطرفية (الافتراضي: لغة النظام، المتغير: MGY_LANG)
  -log-file <مسار-الملف>       إلحاق سجلات التشغيل مع تدوير تلقائي كل 10 MB (المتغير: MULTIGRAVITY_LOG_FILE)
  -cli                         تشغيل ومراقبة Antigravity CLI تلقائياً (agy --csrf_token=<uuid> remote-control serve، المتغير: MGY_AUTO_START_CLI=1)
  -dual                        الاتصال بكل من Antigravity Desktop و CLI (agy) معاً على جهاز واحد ([CLI]، المتغير: MGY_DUAL_UPSTREAM=1)
  --profile <اسم>              تشغيل ملف تعريف معزول متعدد المثيلات (~/.multigravity/profiles/<اسم>، المتغير: MGY_PROFILE)
  --antigravity-data-dir <dir> تثبيت اكتشاف المنبع ومسارات البيانات على مجلد Antigravity محدد (المتغير: MGY_ANTIGRAVITY_DATA_DIR)
  --host-name <اسم>            تخصيص اسم المضيف المعروض في تطبيق الجوال والإشعارات (المتغير: MGY_GATEWAY_NAME)
`, Version)
	} else if i18n.IsUk() {
		fmt.Printf(`Multigravity (mgy) %s — Єдиний мобільний шлюз для Antigravity

Використання:
  mgy [підкоманда] [параметри]

Основні підкоманди:
  run (за замовч.)  Запустити службу шлюзу (прямий LAN + виділений HTTPS-тунель Cloudflare)
  hub               Запустити або керувати багатохостовим кластером Hub (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Запустити mgy як вузол LAN і приєднатися до Hub (-hub/-code/-secret/-name)
  pair              Створити новий QR-код/посилання сполучення або 6-символьний код підтвердження Hub (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         Показати або скопіювати постійні адреси Desktop Web / Mobile PWA (-c / -open / -plain / -pwa / -desktop)
  cockpit           Інтерактивно налаштувати службу звітів Cockpit і токен (status/token/restart/remove)
  cloudflare (cf)   Інтерактивно налаштувати тунель і домен Cloudflare (status/reset/enable)
  lan               Інтерактивно налаштувати політику безпеки сполучення в LAN (status/trust/pair)
  list              Показати всі сполучені й авторизовані мобільні пристрої (онлайн і офлайн / --json)
  clear [all|id]    Відкликати облікові дані сполучених пристроїв (mgy clear all або mgy clear <device-id> / --json)
  service           Встановити й керувати системною фоновою службою з автозапуском (install/uninstall/start/stop/restart/status/logs)
  update            Перевірити та оновити шлюз mgy до останньої версії (-check/-force/-beta/-version/--json)
  status            Перевірити стан шлюзу, підключення upstream, служби та кінцевих точок (--json / --no-service)
  instances         Показати локальні екземпляри (за замовчуванням / --profile / ParaGravity) із портами та станом (--json)
  stop              Коректно зупинити запущений локальний шлюз (--json / --no-service)
  version           Показати інформацію про поточну версію (--json)
  help              Показати цю довідку

Параметри запуску шлюзу (для mgy або mgy run):
  -port <номер>                Порт прослуховування HTTP/WebSocket (за замовчуванням: 58900, env: MULTIGRAVITY_PORT)
  -host <хост/IP>              Адреса прослуховування (за замовчуванням: "" усі інтерфейси IPv4 або подвійний стек із -ipv6; 127.0.0.1 лише локально)
  -ipv6                        Увімкнути подвійний стек IPv4/IPv6 для прямого доступу IPv6 DDNS/Tailscale (за замовчуванням: false, env: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <шлях-до-cert>     Необов'язковий файл PEM-сертифіката нативного HTTPS (у парі з -tls-key, env: MGY_TLS_CERT)
  -tls-key <шлях-до-ключа>     Необов'язковий файл закритого PEM-ключа нативного HTTPS (автоперезавантаження ACME, env: MGY_TLS_KEY)
  -tls-port <номер>            Окремий порт нативного HTTPS (за замовчуванням: 58943, env: MGY_TLS_PORT)
  -qr=<true|false>             Виводити QR-код сполучення під час запуску (за замовчуванням: true)
  -poll <секунди>              Інтервал перевірки стану Antigravity (за замовчуванням: 5 с)
  -ddns <домен/IP>             Публічний домен DDNS або фіксована IP-адреса
  -trust-lan=<true|false>      Довіряти доступу в LAN без коду сполучення (за замовчуванням: false, env: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>        Запобігати переходу хоста в режим сну лише під час активних завдань (за замовчуванням: true, env: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> Мова інтерфейсу та термінала (за замовчуванням: мова системи, env: MGY_LANG)
  -log-file <шлях-до-файлу>    Дописувати журнал роботи з авторотацією кожні 10 МБ (env: MULTIGRAVITY_LOG_FILE)
  -cli                         Автоматично запускати й контролювати Antigravity CLI (agy --csrf_token=<uuid> remote-control serve, env: MGY_AUTO_START_CLI=1)
  -dual                        Одночасно підключатися до Antigravity Desktop і CLI (agy) на одному пристрої ([CLI], env: MGY_DUAL_UPSTREAM=1)
  --profile <назва>            Запустити ізольований профіль (~/.multigravity/profiles/<назва>, постійний порт і мітка "<Host> · <назва>", env: MGY_PROFILE)
  --antigravity-data-dir <dir> Прив'язати виявлення upstream і шляхи даних до конкретного каталогу Antigravity (env: MGY_ANTIGRAVITY_DATA_DIR)
  --host-name <назва>          Перевизначити відображувану назву хоста в мобільному застосунку та push-сповіщеннях (env: MGY_GATEWAY_NAME)
`, Version)
	} else if i18n.IsHe() {
		fmt.Printf(`Multigravity (mgy) %s — שער מובייל מאוחד עבור Antigravity

שימוש:
  mgy [פקודת משנה] [דגלים]

פקודות משנה נפוצות:
  run (ברירת מחדל)  הפעלת שירות השער (LAN ישיר + מנהרת HTTPS ייעודית של Cloudflare)
  hub               הפעלה או ניהול של אשכול Hub רב-מארחים (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              הפעלת mgy כצומת LAN והצטרפות אל Hub (-hub/-code/-secret/-name)
  pair              יצירת קוד QR/קישור צימוד חדש או קוד אישור Hub בן 6 תווים (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         הצגה או העתקה של כתובות קבועות עבור Desktop Web / Mobile PWA (-c / -open / -plain / -pwa / -desktop)
  cockpit           הגדרה אינטראקטיבית של שירות הדוחות ואסימון Cockpit (status/token/restart/remove)
  cloudflare (cf)   הגדרה אינטראקטיבית של מנהרה ודומיין Cloudflare (status/reset/enable)
  lan               הגדרה אינטראקטיבית של מדיניות אבטחת צימוד ב-LAN (status/trust/pair)
  list              הצגת כל מכשירי המובייל המצומדים והמורשים (מקוונים ולא מקוונים / --json)
  clear [all|id]    ביטול הרשאות של מכשירים מצומדים (mgy clear all או mgy clear <device-id> / --json)
  service           התקנה וניהול של שירות רקע מובנה עם הפעלה אוטומטית (install/uninstall/start/stop/restart/status/logs)
  update            בדיקה ועדכון של שער mgy לגרסה האחרונה (-check/-force/-beta/-version/--json)
  status            בדיקת תקינות השער, חיבור המקור, השירות ונקודות הקצה (--json / --no-service)
  instances         הצגת מופעים מקומיים (ברירת מחדל / --profile / ParaGravity) עם פורטים ומצב (--json)
  stop              עצירה מסודרת של השער המקומי הפעיל (--json / --no-service)
  version           הצגת פרטי הגרסה הנוכחית (--json)
  help              הצגת הודעת עזרה זו

דגלי הפעלה של השער (עבור mgy או mgy run):
  -port <מספר>                 פורט האזנת HTTP/WebSocket (ברירת מחדל: 58900, env: MULTIGRAVITY_PORT)
  -host <מארח/IP>              כתובת האזנה (ברירת מחדל: "" כל ממשקי IPv4 או דו-ערוצי עם -ipv6; 127.0.0.1 למקומי בלבד)
  -ipv6                        הפעלת האזנה דו-ערוצית IPv4/IPv6 לגישה ישירה ב-IPv6 דרך DDNS/Tailscale (ברירת מחדל: false, env: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <נתיב-אישור>       קובץ אישור PEM אופציונלי ל-HTTPS מובנה (בשילוב -tls-key, env: MGY_TLS_CERT)
  -tls-key <נתיב-מפתח>         קובץ מפתח פרטי PEM אופציונלי ל-HTTPS מובנה (טעינה אוטומטית של ACME, env: MGY_TLS_KEY)
  -tls-port <מספר>             פורט ייעודי ל-HTTPS מובנה (ברירת מחדל: 58943, env: MGY_TLS_PORT)
  -qr=<true|false>             הדפסת קוד QR לצימוד בהפעלה (ברירת מחדל: true)
  -poll <שניות>                מרווח בדיקת תקינות של Antigravity (ברירת מחדל: 5 שניות)
  -ddns <דומיין/IP>            דומיין DDNS ציבורי או כתובת IP קבועה
  -trust-lan=<true|false>      אמון בגישת LAN ללא קוד צימוד (ברירת מחדל: false, env: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>        מניעת שינה של המארח רק בזמן שמשימות פעילות (ברירת מחדל: true, env: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> שפת הממשק והמסוף (ברירת מחדל: זיהוי שפת המערכת, env: MGY_LANG)
  -log-file <נתיב-קובץ>        הוספת יומני ריצה עם רוטציה אוטומטית כל 10MB (env: MULTIGRAVITY_LOG_FILE)
  -cli                         הפעלה ופיקוח אוטומטיים על Antigravity CLI (agy --csrf_token=<uuid> remote-control serve, env: MGY_AUTO_START_CLI=1)
  -dual                        התחברות במקביל ל-Antigravity Desktop ול-CLI (agy) באותו מחשב ([CLI], env: MGY_DUAL_UPSTREAM=1)
  --profile <שם>               הרצת פרופיל מבודד מרובה מופעים (~/.multigravity/profiles/<שם>, פורט קבוע ותווית "<Host> · <שם>", env: MGY_PROFILE)
  --antigravity-data-dir <dir> הצמדת גילוי המקור ונתיבי הנתונים לתיקיית Antigravity מסוימת (env: MGY_ANTIGRAVITY_DATA_DIR)
  --host-name <שם>             עקיפת שם התצוגה של המארח באפליקציה ובהתראות Push (env: MGY_GATEWAY_NAME)
`, Version)
	} else if i18n.IsMs() {
		fmt.Printf(`Multigravity (mgy) %s — Get Laluan Mudah Alih Bersepadu untuk Antigravity

Penggunaan:
  mgy [subperintah] [pilihan]

Subperintah Biasa:
  run (lalai)       Mulakan perkhidmatan get laluan (LAN terus + terowong HTTPS khusus Cloudflare)
  hub               Mulakan atau urus kluster berbilang hos Hub bersepadu (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Mulakan mgy sebagai nod LAN dan sertai Hub (-hub/-code/-secret/-name)
  pair              Jana kod QR/pautan pemadanan baharu atau kod pengesahan Hub 6 aksara (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         Papar atau salin URL akses tetap Desktop Web / PWA Mudah Alih (-c / -open / -plain / -pwa / -desktop)
  cockpit           Konfigurasikan perkhidmatan laporan Cockpit & token secara interaktif (status/token/restart/remove)
  cloudflare (cf)   Konfigurasikan terowong & domain Cloudflare secara interaktif (status/reset/enable)
  lan               Konfigurasikan dasar keselamatan pemadanan LAN secara interaktif (status/trust/pair)
  list              Senaraikan semua peranti mudah alih yang dipadankan dan dibenarkan (dalam talian & luar talian / --json)
  clear [all|id]    Tarik balik kelayakan peranti dipadankan (mgy clear all atau mgy clear <device-id> / --json)
  service           Pasang & urus perkhidmatan latar belakang mula automatik natif (install/uninstall/start/stop/restart/status/logs)
  update            Semak dan kemas kini get laluan mgy ke keluaran terkini (-check/-force/-beta/-version/--json)
  status            Semak kesihatan get laluan, sambungan hulu, perkhidmatan dan titik akhir (--json / --no-service)
  instances         Senaraikan contoh tempatan (lalai / --profile / ParaGravity) dengan port dan status (--json)
  stop              Hentikan get laluan tempatan yang sedang berjalan dengan selamat (--json / --no-service)
  version           Papar maklumat versi semasa (--json)
  help              Papar mesej bantuan ini

Pilihan Permulaan Get Laluan (untuk mgy atau mgy run):
  -port <nombor>               Port pendengaran HTTP/WebSocket (lalai: 58900, env: MULTIGRAVITY_PORT)
  -host <hos/IP>               Alamat pendengaran (lalai: "" mengikat semua antara muka IPv4 atau dwi-tindanan dengan -ipv6; 127.0.0.1 tempatan sahaja)
  -ipv6                        Dayakan pendengaran dwi-tindanan IPv4/IPv6 untuk akses terus IPv6 DDNS/Tailscale (lalai: false, env: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <laluan-sijil>     Fail sijil PEM HTTPS natif pilihan (gandingkan dengan -tls-key, env: MGY_TLS_CERT)
  -tls-key <laluan-kunci>      Fail kunci peribadi PEM HTTPS natif pilihan (menyokong muat semula automatik ACME, env: MGY_TLS_KEY)
  -tls-port <nombor>           Port pendengaran HTTPS natif khusus (lalai: 58943, env: MGY_TLS_PORT)
  -qr=<true|false>             Papar kod QR pemadanan semasa bermula (lalai: true)
  -poll <saat>                 Selang tinjauan semakan kesihatan Antigravity (lalai: 5 saat)
  -ddns <domain/IP>            Domain DDNS awam atau alamat IP tetap
  -trust-lan=<true|false>      Percayai akses LAN tanpa kod pemadanan (lalai: false, env: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>        Halang mod tidur hos hanya semasa tugasan berjalan (lalai: true, env: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> Bahasa antara muka dan terminal (lalai: kesan bahasa sistem, env: MGY_LANG)
  -log-file <laluan-fail>      Tambah log masa jalan dengan putaran automatik 10MB (env: MULTIGRAVITY_LOG_FILE)
  -cli                         Lancar & pantau Antigravity CLI secara automatik (agy --csrf_token=<uuid> remote-control serve, env: MGY_AUTO_START_CLI=1)
  -dual                        Sambung ke Antigravity Desktop dan CLI (agy) serentak pada satu komputer ([CLI], env: MGY_DUAL_UPSTREAM=1)
  --profile <nama>             Jalankan profil berbilang contoh terasing (~/.multigravity/profiles/<nama>, port kekal & label "<Host> · <nama>", env: MGY_PROFILE)
  --antigravity-data-dir <dir> Tetapkan penemuan hulu & laluan data kepada folder data Antigravity tertentu (env: MGY_ANTIGRAVITY_DATA_DIR)
  --host-name <nama>           Ganti nama paparan hos dalam apl mudah alih & pemberitahuan tolak (env: MGY_GATEWAY_NAME)
`, Version)
	} else {
		fmt.Printf(`Multigravity (mgy) %s - Unified Mobile Gateway for Antigravity

Usage:
  mgy [subcommand] [flags]

Common Subcommands:
  run (default)     Start gateway service (Direct LAN + Cloudflare exclusive HTTPS tunnel)
  hub               Start or manage unified Hub multi-host cluster (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Start mgy as a LAN node and join a Hub (-hub/-code/-secret/-name)
  pair              Request a new pairing QR/link or 6-char Hub confirmation code (-open / -png / -copy / -uri / -hub / --wait-session / --json)
  url (web)         Show or copy fixed Desktop Web / Mobile PWA access URLs (-c / -open / -plain / -pwa / -desktop)
  cockpit           Interactively configure Cockpit report service & token (supports status/token/restart/remove)
  cloudflare (cf)   Interactively configure Cloudflare tunnel & domain (supports status/reset/enable)
  lan               Interactively configure LAN pairing security policy (supports status/trust/pair)
  list              List all paired and authorized mobile devices (online & offline / --json)
  clear [all|id]    Revoke paired device credentials (supports: mgy clear all or mgy clear <device-id> / --json)
  service           Install & manage native auto-start background service (install/uninstall/start/stop/restart/status/logs)
  update            Check and update mgy gateway to the latest release (supports -check/-force/-beta/-version/--json)
  status            Inspect gateway health, upstream connection, service, and endpoints (--json / --no-service)
  instances         List local instances (default / --profile / ParaGravity) with ports and state (--json)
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
  -lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms> Interface and terminal language (default: auto-detect system locale, env: MGY_LANG)
  -log-file <file-path>       Append runtime logs with automatic 10MB rotation (env: MULTIGRAVITY_LOG_FILE)
  -cli                        Auto-launch & supervise Antigravity CLI (agy --csrf_token=<random-uuid> remote-control serve, env: MGY_AUTO_START_CLI=1)
  -dual                       Connect to both Antigravity Desktop and CLI (agy) simultaneously on one machine (CLI prefixed [CLI], env: MGY_DUAL_UPSTREAM=1)
  --profile <name>            Run an isolated multi-instance profile (~/.multigravity/profiles/<name>, persisted port & "<Host> · <name>" label, env: MGY_PROFILE)
  --antigravity-data-dir <dir> Pin upstream discovery & data paths strictly to a specific Antigravity data dir (env: MGY_ANTIGRAVITY_DATA_DIR)
  --host-name <name>          Override the host display name in mobile Multi-Host switcher & push notifications (env: MGY_GATEWAY_NAME)
`, Version)
	}
}
