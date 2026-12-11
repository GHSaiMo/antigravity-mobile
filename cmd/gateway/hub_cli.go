package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/hub"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/localtls"
)

type gatewayMode string

const (
	modeStandalone gatewayMode = "standalone"
	modeHub        gatewayMode = "hub"
	modeNode       gatewayMode = "node"
)

type hubLaunchConfig struct {
	Mode             gatewayMode
	Headless         bool
	HubName          string
	NodeName         string
	Secret           string
	JoinCode         string
	HubURL           string
	StaticNodes      []string
	DiscoveryPort    int
	DisableDiscovery bool
}

func runHubCmd(args []string) {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch strings.ToLower(args[0]) {
		case "status", "nodes", "ls", "list":
			runHubStatusCmd(args[1:], false)
			return
		case "scan", "discover":
			runHubStatusCmd(args[1:], true)
			return
		case "pair":
			runHubPairCmd(args[1:])
			return
		case "links":
			runHubLinksCmd(args[1:])
			return
		case "unlink":
			runHubUnlinkCmd(args[1:])
			return
		case "add":
			runHubAddCmd(args[1:])
			return
		case "remove", "rm", "del", "delete":
			runHubRemoveCmd(args[1:])
			return
		case "filter", "use", "switch":
			runHubFilterCmd(args[1:])
			return
		case "secret":
			runHubSecretCmd(args[1:])
			return
		case "help", "-h", "--help":
			printHubHelp()
			return
		case "run", "start":
			runGatewayServerWithMode(modeHub, args[1:])
			return
		}
	}
	runGatewayServerWithMode(modeHub, args)
}

func runNodeCmd(args []string) {
	if len(args) > 0 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help") {
		printHubHelp()
		return
	}
	runGatewayServerWithMode(modeNode, args)
}

func printHubHelp() {
	if i18n.IsZh() {
		fmt.Printf(`Multigravity Hub 多机聚合模式 (mgy hub / mgy node)

用法:
  mgy hub [参数]                            启动统一 Hub 网关（启动时自动扫描局域网 mgy 设备）
  mgy hub scan [-port N]                    主动扫描局域网中运行中的普通 mgy 与节点设备
  mgy hub pair <名称|IP|URL> [-code 6位码]  向局域网普通 mgy 发起二次配对码接入（首次需输入 6 位确认码）
  mgy hub status [-port N]                  查看 Hub 集群状态、加入码与所有已接入/待配对设备
  mgy hub nodes [-port N]                   同 status，列出已接入节点与局域网发现的待配对设备
  mgy hub add <url> [-name 名称]            手动添加静态局域网节点
  mgy hub remove <id|名称>                  从 Hub 移除指定节点
  mgy hub filter <all|local|节点>           切换移动端看到的节点视图（立即同步刷新）
  mgy hub secret                            查看集群共享密钥与免交互加入命令

  被接入主机管理 (在普通 mgy 机器上执行):
  mgy pair -hub [-port N]                   签发 6 位局域网 Hub 确认码（适合后台/tmux 运行场景）
  mgy hub links [-port N]                   查看已授权接入本机的 Hub 列表
  mgy hub unlink <hub_id|名称> [-port N]    吊销指定 Hub 对本机的接入授权

  mgy node [参数]                           以纯子节点模式启动 mgy 并接入 Hub（默认关闭自身公网隧道与二维码）

Hub 启动参数 (mgy hub):
  -headless                 无头模式（不要求本机运行 Antigravity，适合 NAS / 常驻主机）
  -name <名称>              Hub 显示名称（默认取本机主机名）
  -secret <密钥>            集群共享密钥（局域网同密钥 mgy node 自动免密加入，环境变量: MGY_HUB_SECRET）
  -nodes <列表>             逗号分隔静态节点列表，如 M1=http://192.168.50.12:58900,M2=http://192.168.50.13:58900
  -discovery-port <端口>    局域网 UDP 发现端口（默认: 58901）
  -no-discovery             关闭局域网 UDP 广播发现（环境变量: MGY_DISABLE_DISCOVERY=1）

Node 启动参数 (mgy node):
  -hub <URL>                Hub 局域网地址，如 http://192.168.50.10:58900（同密钥时可省略自动发现）
  -code <加入码>            Hub 启动看板打印的 6 位加入码
  -secret <密钥>            与 Hub 一致的集群共享密钥（环境变量: MGY_HUB_SECRET）
  -name <名称>              节点显示名称，会话与项目将自动标注为 [名称]（默认取主机名）
`)
		return
	}
	if i18n.IsZhHant() {
		fmt.Printf(`Multigravity Hub 多機聚合模式 (mgy hub / mgy node)

用法:
  mgy hub [參數]                            啟動統一 Hub 閘道（啟動時自動掃描區域網路 mgy 裝置）
  mgy hub scan [-port N]                    主動掃描區域網路中執行中的普通 mgy 與節點裝置
  mgy hub pair <名稱|IP|URL> [-code 6位碼]  向區域網路普通 mgy 發起二次配對碼連線（首次需輸入 6 位確認碼）
  mgy hub status [-port N]                  檢視 Hub 叢集狀態、加入碼與所有已連線/待配對裝置
  mgy hub nodes [-port N]                   同 status，列出已連線節點與區域網路發現的待配對裝置
  mgy hub add <url> [-name 名稱]            手動新增靜態區域網路節點
  mgy hub remove <id|名稱>                  從 Hub 移除指定節點
  mgy hub filter <all|local|節點>           切換行動端顯示的節點檢視（立即同步重新整理）
  mgy hub secret                            檢視叢集共享金鑰與免互動加入指令

  被連線主機管理 (在普通 mgy 機器上執行):
  mgy pair -hub [-port N]                   簽發 6 位區域網路 Hub 確認碼（適合背景/tmux 執行情境）
  mgy hub links [-port N]                   檢視已授權連線至本機的 Hub 清單
  mgy hub unlink <hub_id|名稱> [-port N]    撤銷指定 Hub 對本機的連線授權

  mgy node [參數]                           以純子節點模式啟動 mgy 並連線至 Hub（預設關閉自身公網通道與 QR Code）

Hub 啟動參數 (mgy hub):
  -headless                 無頭模式（不要求本機執行 Antigravity，適合 NAS / 常駐主機）
  -name <名稱>              Hub 顯示名稱（預設取本機主機名稱）
  -secret <金鑰>            叢集共享金鑰（區域網路同金鑰 mgy node 自動免密加入，環境變數: MGY_HUB_SECRET）
  -nodes <清單>             逗號分隔靜態節點清單，如 M1=http://192.168.50.12:58900,M2=http://192.168.50.13:58900
  -discovery-port <連接埠>  區域網路 UDP 探索連接埠（預設: 58901）
  -no-discovery             關閉區域網路 UDP 廣播探索（環境變數: MGY_DISABLE_DISCOVERY=1）

Node 啟動參數 (mgy node):
  -hub <URL>                Hub 區域網路位址，如 http://192.168.50.10:58900（同金鑰時可省略自動探索）
  -code <加入碼>            Hub 啟動看板列印的 6 位加入碼
  -secret <金鑰>            與 Hub 一致的叢集共享金鑰（環境變數: MGY_HUB_SECRET）
  -name <名稱>              節點顯示名稱，對話與專案將自動標註為 [名稱]（預設取主機名稱）
`)
		return
	}
	if i18n.IsJa() {
		fmt.Printf(`Multigravity Hub マルチホスト集約モード (mgy hub / mgy node)

使い方:
  mgy hub [フラグ]                          統合 Hub ゲートウェイを起動（起動時に LAN 内の mgy ホストを自動検出）
  mgy hub scan [-port N]                    LAN 内で稼働中の mgy ホストおよびノードをスキャン
  mgy hub pair <名前|IP|URL> [-code CODE]   検出した LAN 内 mgy ホストを 6 桁確認コードでペアリング
  mgy hub status [-port N]                  Hub 状態、参加コード、登録済みノード、LAN 検出結果を表示
  mgy hub nodes [-port N]                   status の別名
  mgy hub add <url> [-name NAME]            静的 LAN ノードを Hub に追加
  mgy hub remove <id|名前>                  指定ノードを Hub から削除
  mgy hub filter <all|local|ノード>         表示ノードフィルタを切り替え（クライアントへ即時反映）
  mgy hub secret                            クラスタ共有シークレットとノード参加コマンドを表示

  ホスト側 Hub 認可管理（通常の mgy マシンで実行）:
  mgy pair -hub [-port N]                   6 桁の Hub 確認コードを発行（バックグラウンド/tmux 向け）
  mgy hub links [-port N]                   このホストへの接続を認可された Hub 一覧を表示
  mgy hub unlink <hub_id|名前> [-port N]    指定 Hub の接続認可を取り消し

  mgy node [フラグ]                         専用 LAN ノードとして起動し Hub に参加
`)
		return
	}
	if i18n.IsTr() {
		fmt.Printf(`Multigravity Hub Çoklu Ana Bilgisayar Toplama Modu (mgy hub / mgy node)

Kullanım:
  mgy hub [bayraklar]                       Birleşik Hub Gateway başlat (açılışta yerel ağ mgy cihazlarını tarar)
  mgy hub scan [-port N]                    Yerel ağda çalışan mgy ana bilgisayarlarını ve düğümleri tara
  mgy hub pair <ad|IP|URL> [-code KOD]      Keşfedilen yerel ağ mgy cihazını 6 haneli onay koduyla eşleştir
  mgy hub status [-port N]                  Hub durumunu, katılım kodunu, düğümleri ve keşfedilen cihazları göster
  mgy hub nodes [-port N]                   status takma adı
  mgy hub add <url> [-name AD]              Hub'a statik yerel ağ düğümü ekle
  mgy hub remove <id|ad>                    Hub'dan belirtilen düğümü kaldır
  mgy hub filter <all|local|düğüm>          Aktif düğüm filtresini değiştir (istemcileri anında yeniler)
  mgy hub secret                            Küme gizli anahtarını ve tek satırlık düğüm katılım komutunu yazdır

  Ana Bilgisayar Tarafı Hub Yetkilendirmesi (normal mgy makinesinde çalıştırın):
  mgy pair -hub [-port N]                   6 haneli Hub onay kodu üret (arka plan/tmux oturumları için ideal)
  mgy hub links [-port N]                   Bu makineye bağlanma yetkisi olan Hub'ları listele
  mgy hub unlink <hub_id|ad> [-port N]      Bir Hub'ın bu makineye erişim yetkisini iptal et

  mgy node [bayraklar]                      mgy'yi özel yerel ağ düğümü olarak başlat ve bir Hub'a katıl

Hub Bayrakları (mgy hub):
  -headless                 Yerel Antigravity LS olmadan çalıştır (NAS / sürekli açık sunucu için ideal)
  -name <ad>                Hub görünen adı (varsayılan: ana bilgisayar adı)
  -secret <anahtar>         Otomatik yerel ağ katılımı için küme anahtarı (env: MGY_HUB_SECRET)
  -nodes <liste>            Virgülle ayrılmış statik düğümler, örn. M1=http://192.168.50.12:58900
  -discovery-port <port>    Yerel ağ UDP keşif portu (varsayılan: 58901)
  -no-discovery             UDP yerel ağ keşfini kapat (env: MGY_DISABLE_DISCOVERY=1)

Node Bayrakları (mgy node):
  -hub <url>                Hub yerel ağ URL'si, örn. http://192.168.50.10:58900 (anahtar eşleşirse otomatik bulunur)
  -code <katılım-kodu>      Hub açılış panosunda gösterilen 6 haneli katılım kodu
  -secret <anahtar>         Hub ile eşleşen paylaşılan küme anahtarı (env: MGY_HUB_SECRET)
  -name <ad>                Listelerde [ad] ön ekiyle gösterilen düğüm adı (varsayılan: ana bilgisayar adı)
`)
		return
	}
	if i18n.IsVi() {
		fmt.Printf(`Multigravity Hub — Chế độ gộp đa máy chủ (mgy hub / mgy node)

Cách dùng:
  mgy hub [tùy-chọn]                        Khởi chạy Gateway Hub hợp nhất (tự quét máy chủ mgy trong LAN khi khởi động)
  mgy hub scan [-port N]                    Chủ động quét LAN tìm máy chủ và nút mgy đang chạy
  mgy hub pair <tên|IP|URL> [-code MÃ]      Ghép nối máy chủ mgy trong LAN bằng mã xác nhận 6 ký tự
  mgy hub status [-port N]                  Hiển thị trạng thái Hub, mã tham gia, các nút và thiết bị phát hiện trong LAN
  mgy hub nodes [-port N]                   Bí danh của status
  mgy hub add <url> [-name TÊN]             Thêm nút LAN tĩnh vào Hub
  mgy hub remove <id|tên>                   Gỡ một nút khỏi Hub
  mgy hub filter <all|local|nút>            Chuyển bộ lọc nút đang xem (đồng bộ làm mới ngay cho thiết bị)
  mgy hub secret                            Hiển thị khóa bí mật cụm và lệnh tham gia nhanh cho nút

  Ủy quyền Hub phía máy chủ (chạy trên máy mgy thường):
  mgy pair -hub [-port N]                   Tạo mã xác nhận Hub 6 ký tự (phù hợp khi chạy nền / tmux)
  mgy hub links [-port N]                   Liệt kê các Hub được phép kết nối vào máy này
  mgy hub unlink <hub_id|tên> [-port N]     Thu hồi quyền truy cập của một Hub trên máy này

  mgy node [tùy-chọn]                       Chạy mgy ở chế độ nút LAN chuyên dụng và tham gia Hub
`)
		return
	}
	if i18n.IsKo() {
		fmt.Printf(`Multigravity Hub — 다중 호스트 통합 모드 (mgy hub / mgy node)

사용법:
  mgy hub [플래그]                          통합 Hub 게이트웨이 시작 (시작 시 LAN 내 mgy 호스트 자동 검색)
  mgy hub scan [-port N]                    LAN에서 실행 중인 mgy 호스트 및 노드 스캔
  mgy hub pair <이름|IP|URL> [-code 코드]   6자리 확인 코드로 검색된 LAN mgy 호스트 페어링
  mgy hub status [-port N]                  Hub 상태, 참여 코드, 등록된 노드 및 LAN 검색 결과 표시
  mgy hub nodes [-port N]                   status 별칭
  mgy hub add <url> [-name 이름]            정적 LAN 노드를 Hub에 추가
  mgy hub remove <id|이름>                  Hub에서 지정된 노드 제거
  mgy hub filter <all|local|노드>           활성 노드 필터 전환 (클라이언트 즉시 새로고침)
  mgy hub secret                            클러스터 공유 시크릿 및 노드 참여 명령 출력

  호스트 측 Hub 권한 관리 (일반 mgy 컴퓨터에서 실행):
  mgy pair -hub [-port N]                   6자리 Hub 확인 코드 발급 (백그라운드 / tmux 환경에 적합)
  mgy hub links [-port N]                   이 호스트에 접속이 허용된 Hub 목록 표시
  mgy hub unlink <hub_id|이름> [-port N]    이 호스트에서 지정된 Hub의 권한 해제

  mgy node [플래그]                         전용 LAN 노드로 mgy를 시작하여 Hub에 참여
`)
		return
	}
	if i18n.IsPtBR() {
		fmt.Printf(`Multigravity Hub — Agregação Multi-Host (mgy hub / mgy node)

Uso:
  mgy hub [opções]                          Iniciar o Gateway Hub unificado (escaneia hosts mgy na LAN ao iniciar)
  mgy hub scan [-port N]                    Escanear ativamente a LAN em busca de hosts e nós mgy ativos
  mgy hub pair <nome|IP|URL> [-code CÓD]    Parear um host mgy descoberto na LAN com código de 6 caracteres
  mgy hub status [-port N]                  Exibir status do Hub, código de entrada, nós e descobertas na LAN
  mgy hub nodes [-port N]                   Alias para status
  mgy hub add <url> [-name NOME]            Adicionar um nó LAN estático ao Hub
  mgy hub remove <id|nome>                  Remover um nó do Hub
  mgy hub filter <all|local|nó>             Alternar filtro de nós ativo (atualiza os clientes na hora)
  mgy hub secret                            Exibir segredo do cluster e comando de entrada de nó

  Autorização de Hub no host (executar em um computador mgy comum):
  mgy pair -hub [-port N]                   Emitir código de confirmação Hub de 6 caracteres (ideal para tmux/fundo)
  mgy hub links [-port N]                   Listar Hubs autorizados a conectar-se a este host
  mgy hub unlink <hub_id|nome> [-port N]    Revogar a autorização de um Hub neste host

  mgy node [opções]                         Iniciar mgy como nó LAN dedicado e ingressar em um Hub
`)
		return
	}
	if i18n.IsRu() {
		fmt.Printf(`Multigravity Hub — Объединение нескольких хостов (mgy hub / mgy node)

Использование:
  mgy hub [флаги]                           Запустить единый шлюз Hub (автосканирование LAN при старте)
  mgy hub scan [-port N]                    Просканировать LAN на запущенные хосты и узлы mgy
  mgy hub pair <имя|IP|URL> [-code КОД]     Сопрячь обнаруженный хост mgy по 6-значному коду подтверждения
  mgy hub status [-port N]                  Показать статус Hub, код подключения, узлы и найденные устройства
  mgy hub nodes [-port N]                   Псевдоним для status
  mgy hub add <url> [-name ИМЯ]             Добавить статический LAN-узел в Hub
  mgy hub remove <id|имя>                   Удалить узел из Hub
  mgy hub filter <all|local|узел>           Переключить фильтр узлов (мгновенно обновляет клиентов)
  mgy hub secret                            Показать секрет кластера и команду подключения узла

  Авторизация Hub на стороне хоста (выполняется на обычной машине mgy):
  mgy pair -hub [-port N]                   Выдать 6-значный код подтверждения Hub (для фона / tmux)
  mgy hub links [-port N]                   Показать Hub-ы, которым разрешён доступ к этому хосту
  mgy hub unlink <hub_id|имя> [-port N]     Отозвать доступ указанного Hub к этому хосту

  mgy node [флаги]                          Запустить mgy как выделенный LAN-узел и подключиться к Hub
`)
		return
	}
	if i18n.IsEs() {
		fmt.Printf(`Multigravity Hub — Agregación multihost (mgy hub / mgy node)

Uso:
  mgy hub [opciones]                        Iniciar Gateway Hub unificado (escanea hosts mgy en LAN al iniciar)
  mgy hub scan [-port N]                    Escanear la LAN en busca de hosts y nodos mgy activos
  mgy hub pair <nombre|IP|URL> [-code COD]  Vincular un host mgy en LAN con un código de 6 caracteres
  mgy hub status [-port N]                  Mostrar estado del Hub, código de unión, nodos y equipos detectados
  mgy hub nodes [-port N]                   Alias de status
  mgy hub add <url> [-name NOMBRE]          Agregar un nodo LAN estático al Hub
  mgy hub remove <id|nombre>                Eliminar un nodo del Hub
  mgy hub filter <all|local|nodo>           Cambiar el filtro activo de nodos (actualiza clientes al instante)
  mgy hub secret                            Mostrar secreto del clúster y comando de unión de nodos

  Autorización de Hub en el host (ejecutar en una computadora mgy normal):
  mgy pair -hub [-port N]                   Generar código de confirmación de 6 caracteres (ideal para tmux/fondo)
  mgy hub links [-port N]                   Listar Hubs autorizados en este host
  mgy hub unlink <hub_id|nombre> [-port N]  Revocar autorización de un Hub en este host

  mgy node [opciones]                       Iniciar mgy como nodo LAN dedicado y unirse a un Hub
`)
		return
	}
	if i18n.IsDe() {
		fmt.Printf(`Multigravity Hub — Multi-Host-Aggregation (mgy hub / mgy node)

Verwendung:
  mgy hub [Flags]                           Einheitliches Hub-Gateway starten (scannt LAN beim Start)
  mgy hub scan [-port N]                    LAN aktiv nach laufenden mgy-Hosts und Nodes scannen
  mgy hub pair <Name|IP|URL> [-code CODE]   Erkannten LAN-mgy-Host mit 6-stelligem Code koppeln
  mgy hub status [-port N]                  Hub-Status, Beitrittscode, Nodes und erkannte Geräte anzeigen
  mgy hub nodes [-port N]                   Alias für status
  mgy hub add <url> [-name NAME]            Statischen LAN-Node zum Hub hinzufügen
  mgy hub remove <id|Name>                  Node aus dem Hub entfernen
  mgy hub filter <all|local|Node>           Aktiven Node-Filter wechseln (aktualisiert Clients sofort)
  mgy hub secret                            Cluster-Secret und Node-Beitrittsbefehl ausgeben

  Host-seitige Hub-Freigabe (auf einem normalen mgy-Computer ausführen):
  mgy pair -hub [-port N]                   6-stelligen Hub-Bestätigungscode erzeugen (ideal für Hintergrund/tmux)
  mgy hub links [-port N]                   Freigegebene Hubs für diesen Host auflisten
  mgy hub unlink <hub_id|Name> [-port N]    Freigabe eines Hubs auf diesem Host widerrufen

  mgy node [Flags]                          mgy als dedizierten LAN-Node starten und einem Hub beitreten
`)
		return
	}
	if i18n.IsFr() {
		fmt.Printf(`Multigravity Hub — Agrégation multi-hôtes (mgy hub / mgy node)

Utilisation :
  mgy hub [options]                         Démarrer la passerelle Hub unifiée (scanne le LAN au démarrage)
  mgy hub scan [-port N]                    Scanner activement le LAN pour trouver les hôtes et nœuds mgy
  mgy hub pair <nom|IP|URL> [-code CODE]    Appairer un hôte mgy LAN avec un code de confirmation à 6 caractères
  mgy hub status [-port N]                  Afficher l'état du Hub, le code d'adhésion, les nœuds et découvertes
  mgy hub nodes [-port N]                   Alias de status
  mgy hub add <url> [-name NOM]             Ajouter un nœud LAN statique au Hub
  mgy hub remove <id|nom>                   Retirer un nœud du Hub
  mgy hub filter <all|local|nœud>           Changer le filtre de nœud actif (actualise les clients aussitôt)
  mgy hub secret                            Afficher le secret du cluster et la commande d'adhésion

  Autorisation Hub côté hôte (à exécuter sur un ordinateur mgy standard) :
  mgy pair -hub [-port N]                   Générer un code de confirmation Hub à 6 caractères (idéal pour tmux)
  mgy hub links [-port N]                   Lister les Hubs autorisés à se connecter à cet hôte
  mgy hub unlink <hub_id|nom> [-port N]     Révoquer l'autorisation d'un Hub sur cet hôte

  mgy node [options]                        Démarrer mgy en nœud LAN dédié et rejoindre un Hub
`)
		return
	}
	if i18n.IsId() {
		fmt.Printf(`Multigravity Hub — Agregasi Multi-Host (mgy hub / mgy node)

Penggunaan:
  mgy hub [opsi]                            Mulai gateway Hub terpadu (memindai host mgy LAN saat mulai)
  mgy hub scan [-port N]                    Pindai aktif LAN untuk host dan node mgy yang berjalan
  mgy hub pair <nama|IP|URL> [-code KODE]   Pasangkan host mgy LAN dengan kode konfirmasi 6 karakter
  mgy hub status [-port N]                  Tampilkan status Hub, kode gabung, node, dan temuan LAN
  mgy hub nodes [-port N]                   Alias untuk status
  mgy hub add <url> [-name NAMA]            Tambahkan node LAN statis ke Hub
  mgy hub remove <id|nama>                  Hapus node dari Hub
  mgy hub filter <all|local|node>           Ganti filter node aktif (langsung menyegarkan klien)
  mgy hub secret                            Cetak kunci rahasia klaster dan perintah gabung otomatis

  Otorisasi Hub di Sisi Host (jalankan di komputer mgy biasa):
  mgy pair -hub [-port N]                   Terbitkan kode konfirmasi Hub 6 karakter (cocok untuk latar belakang/tmux)
  mgy hub links [-port N]                   Daftar Hub yang diizinkan terhubung ke host ini
  mgy hub unlink <hub_id|nama> [-port N]    Cabut izin Hub pada host ini

  mgy node [opsi]                           Jalankan mgy sebagai node LAN khusus dan gabung ke Hub
`)
		return
	}
	if i18n.IsTh() {
		fmt.Printf(`Multigravity Hub — การรวมหลายโฮสต์ (mgy hub / mgy node)

วิธีใช้งาน:
  mgy hub [แฟล็ก]                           เริ่มเกตเวย์ Hub แบบรวม (สแกนเครื่อง mgy ใน LAN อัตโนมัติเมื่อเริ่ม)
  mgy hub scan [-port N]                    สแกน LAN เพื่อค้นหาเครื่อง mgy และโหนดที่กำลังทำงาน
  mgy hub pair <ชื่อ|IP|URL> [-code รหัส]    จับคู่เครื่อง mgy ใน LAN ด้วยรหัสยืนยัน 6 หลัก
  mgy hub status [-port N]                  แสดงสถานะ Hub รหัสเข้าร่วม โหนด และอุปกรณ์ที่พบใน LAN
  mgy hub nodes [-port N]                   ชื่อย่อของ status
  mgy hub add <url> [-name ชื่อ]            เพิ่มโหนด LAN แบบคงที่เข้าสู่ Hub
  mgy hub remove <id|ชื่อ>                  ลบโหนดออกจาก Hub
  mgy hub filter <all|local|โหนด>           สลับตัวกรองโหนดที่แสดง (รีเฟรชไคลเอนต์ทันที)
  mgy hub secret                            แสดงรหัสลับคลัสเตอร์และคำสั่งเข้าร่วมโหนด

  การอนุญาต Hub ฝั่งโฮสต์ (รันบนเครื่อง mgy ปกติ):
  mgy pair -hub [-port N]                   สร้างรหัสยืนยัน Hub 6 หลัก (เหมาะสำหรับรันพื้นหลัง/tmux)
  mgy hub links [-port N]                   แสดงรายการ Hub ที่ได้รับอนุญาตให้เชื่อมต่อเครื่องนี้
  mgy hub unlink <hub_id|ชื่อ> [-port N]    เพิกถอนสิทธิ์การเชื่อมต่อของ Hub บนเครื่องนี้

  mgy node [แฟล็ก]                          เริ่ม mgy เป็นโหนด LAN โดยเฉพาะและเข้าร่วม Hub
`)
		return
	}
	if i18n.IsIt() {
		fmt.Printf(`Multigravity Hub — Aggregazione multi-host (mgy hub / mgy node)

Uso:
  mgy hub [flag]                            Avvia il gateway Hub unificato (scansiona gli host mgy nella LAN all'avvio)
  mgy hub scan [-port N]                    Scansiona attivamente la LAN per host e nodi mgy attivi
  mgy hub pair <nome|IP|URL> [-code CODICE] Associa un host mgy scoperto nella LAN con codice di conferma a 6 caratteri
  mgy hub status [-port N]                  Mostra stato Hub, codice di accesso, nodi registrati e dispositivi LAN rilevati
  mgy hub nodes [-port N]                   Alias di status
  mgy hub add <url> [-name NOME]            Aggiungi un nodo LAN statico all'Hub
  mgy hub remove <id|nome>                  Rimuovi un nodo dall'Hub
  mgy hub filter <all|local|nodo>           Cambia filtro nodi attivo (aggiorna subito i client)
  mgy hub secret                            Stampa il segreto del cluster e il comando di connessione nodo

  Autorizzazione Hub lato host (da eseguire su un normale computer mgy):
  mgy pair -hub [-port N]                   Genera un codice di conferma Hub a 6 caratteri (ideale per background/tmux)
  mgy hub links [-port N]                   Elenca gli Hub autorizzati a connettersi a questo host
  mgy hub unlink <hub_id|nome> [-port N]    Revoca l'autorizzazione di un Hub su questo host

  mgy node [flag]                           Avvia mgy come nodo LAN dedicato e collegati a un Hub

Flag Hub (mgy hub):
  -headless                 Esegui senza Antigravity LS locale (ideale per NAS / host sempre attivo)
  -name <nome>              Nome visualizzato dell'Hub (predefinito: hostname)
  -secret <segreto>         Segreto del cluster per adesione automatica LAN dei nodi mgy (env: MGY_HUB_SECRET)
  -nodes <elenco>           Nodi statici separati da virgola, es. M1=http://192.168.50.12:58900
  -discovery-port <porta>   Porta UDP per scoperta LAN (predefinita: 58901)
  -no-discovery             Disabilita scoperta LAN UDP (env: MGY_DISABLE_DISCOVERY=1)

Flag Node (mgy node):
  -hub <url>                URL LAN dell'Hub, es. http://192.168.50.10:58900 (rilevato automaticamente se il segreto coincide)
  -code <codice-accesso>    Codice di accesso a 6 caratteri mostrato nel banner di avvio dell'Hub
  -secret <segreto>         Segreto condiviso del cluster corrispondente all'Hub (env: MGY_HUB_SECRET)
  -name <nome>              Nome visualizzato del nodo con prefisso [nome] negli elenchi (predefinito: hostname)
`)
		return
	}
	if i18n.IsPl() {
		fmt.Printf(`Multigravity Hub — Agregacja wielu hostów (mgy hub / mgy node)

Użycie:
  mgy hub [flagi]                           Uruchom ujednoliconą bramę Hub (skanuje hosty mgy w LAN przy starcie)
  mgy hub scan [-port N]                    Aktywnie skanuj LAN w poszukiwaniu działających hostów i węzłów mgy
  mgy hub pair <nazwa|IP|URL> [-code KOD]   Sparuj wykryty host mgy w LAN za pomocą 6-znakowego kodu potwierdzenia
  mgy hub status [-port N]                  Pokaż stan Hub, kod dołączania, zarejestrowane węzły i wykrycia LAN
  mgy hub nodes [-port N]                   Alias dla status
  mgy hub add <url> [-name NAZWA]           Dodaj statyczny węzeł LAN do Hub
  mgy hub remove <id|nazwa>                 Usuń węzeł z Hub
  mgy hub filter <all|local|węzeł>          Przełącz aktywny filtr węzłów (natychmiast odświeża klientów)
  mgy hub secret                            Wyświetl sekret klastra i polecenie dołączania węzła

  Autoryzacja Hub po stronie hosta (uruchamiane na zwykłej maszynie mgy):
  mgy pair -hub [-port N]                   Wygeneruj 6-znakowy kod potwierdzenia Hub (idealny dla tła/tmux)
  mgy hub links [-port N]                   Wyświetl Huby autoryzowane do łączenia z tym hostem
  mgy hub unlink <hub_id|nazwa> [-port N]   Cofnij autoryzację Hub na tym hoście

  mgy node [flagi]                          Uruchom mgy jako dedykowany węzeł LAN i dołącz do Hub

Flagi Hub (mgy hub):
  -headless                 Uruchom bez lokalnego Antigravity LS (idealne dla NAS / hostów stale włączonych)
  -name <nazwa>             Wyświetlana nazwa Hub (domyślnie: nazwa hosta)
  -secret <sekret>          Sekret klastra do automatycznego dołączania węzłów mgy w LAN (env: MGY_HUB_SECRET)
  -nodes <lista>            Statyczne węzły rozdzielone przecinkami, np. M1=http://192.168.50.12:58900
  -discovery-port <port>    Port wykrywania UDP w LAN (domyślnie: 58901)
  -no-discovery             Wyłącz wykrywanie UDP w LAN (env: MGY_DISABLE_DISCOVERY=1)

Flagi Node (mgy node):
  -hub <url>                Adres LAN Hub, np. http://192.168.50.10:58900 (wykrywany automatycznie przy zgodnym sekrecie)
  -code <kod-dołączania>    6-znakowy kod dołączania pokazany na banerze startowym Hub
  -secret <sekret>          Współdzielony sekret klastra zgodny z Hub (env: MGY_HUB_SECRET)
  -name <nazwa>             Wyświetlana nazwa węzła z prefiksem [nazwa] na listach (domyślnie: nazwa hosta)
`)
		return
	}
	if i18n.IsAr() {
		fmt.Printf(`Multigravity Hub — تجميع عدة مضيفين (mgy hub / mgy node)

الاستخدام:
  mgy hub [خيارات]                          تشغيل بوابة Hub الموحدة (يمسح مضيفي mgy على LAN تلقائياً عند البدء)
  mgy hub scan [-port N]                    مسح شبكة LAN للبحث عن مضيفي وعقد mgy النشطة
  mgy hub pair <اسم|IP|URL> [-code CODE]    إقران مضيف mgy مكتشف على LAN عبر رمز تأكيد من 6 أحرف
  mgy hub status [-port N]                  عرض حالة Hub ورمز الانضمام والعقد المسجلة واكتشافات LAN
  mgy hub nodes [-port N]                   اسم بديل للأمر status
  mgy hub add <url> [-name NAME]            إضافة عقدة LAN ثابتة إلى Hub
  mgy hub remove <id|اسم>                   إزالة عقدة من Hub
  mgy hub filter <all|local|عقدة>           تبديل مرشّح العقد النشط (يُحدّث العملاء فوراً)
  mgy hub secret                            عرض سر المجموعة وأمر انضمام العقدة

  تفويض Hub من جهة المضيف (يُنفّذ على جهاز mgy عادي):
  mgy pair -hub [-port N]                   إنشاء رمز تأكيد Hub من 6 أحرف (مناسب للخلفية/tmux)
  mgy hub links [-port N]                   عرض مراكز Hub المفوّضة للاتصال بهذا المضيف
  mgy hub unlink <hub_id|اسم> [-port N]     إلغاء تفويض Hub على هذا المضيف

  mgy node [خيارات]                         تشغيل mgy كعقدة LAN مخصصة والانضمام إلى Hub

خيارات Hub (mgy hub):
  -headless                 التشغيل دون Antigravity LS محلي (مثالي لأجهزة NAS / الخوادم الدائمة)
  -name <اسم>               اسم العرض لـ Hub (الافتراضي: اسم المضيف)
  -secret <سر>              سر المجموعة للانضمام التلقائي لعقد mgy على LAN (المتغير: MGY_HUB_SECRET)
  -nodes <قائمة>            عقد ثابتة مفصولة بفواصل، مثل M1=http://192.168.50.12:58900
  -discovery-port <منفذ>    منفذ اكتشاف UDP على LAN (الافتراضي: 58901)
  -no-discovery             تعطيل اكتشاف UDP على LAN (المتغير: MGY_DISABLE_DISCOVERY=1)

خيارات العقدة (mgy node):
  -hub <url>                عنوان Hub على LAN، مثل http://192.168.50.10:58900 (يُكتشف تلقائياً عند تطابق السر)
  -code <رمز-الانضمام>      رمز انضمام من 6 أحرف يظهر في لافتة بدء تشغيل Hub
  -secret <سر>              سر المجموعة المشترك المطابق لـ Hub (المتغير: MGY_HUB_SECRET)
  -name <اسم>               اسم العرض للعقدة كبادئة [اسم] في القوائم (الافتراضي: اسم المضيف)
`)
		return
	}
	if i18n.IsUk() {
		fmt.Printf(`Multigravity Hub — Об'єднання кількох хостів (mgy hub / mgy node)

Використання:
  mgy hub [параметри]                       Запустити єдиний шлюз Hub (автоматично сканує хости mgy у LAN під час запуску)
  mgy hub scan [-port N]                    Активно просканувати LAN для пошуку запущених хостів і вузлів mgy
  mgy hub pair <назва|IP|URL> [-code КОД]   Сполучити знайдений у LAN хост mgy за допомогою 6-символьного коду підтвердження
  mgy hub status [-port N]                  Показати стан Hub, код приєднання, зареєстровані вузли та знахідки в LAN
  mgy hub nodes [-port N]                   Псевдонім для status
  mgy hub add <url> [-name НАЗВА]           Додати статичний вузол LAN до Hub
  mgy hub remove <id|назва>                 Видалити вузол із Hub
  mgy hub filter <all|local|вузол>          Перемкнути активний фільтр вузлів (миттєво оновлює клієнти)
  mgy hub secret                            Показати секрет кластера та команду для приєднання вузла

  Авторизація Hub з боку хоста (виконується на звичайному пристрої mgy):
  mgy pair -hub [-port N]                   Створити 6-символьний код підтвердження Hub (зручно для фону/tmux)
  mgy hub links [-port N]                   Показати Hub, авторизовані для підключення до цього хоста
  mgy hub unlink <hub_id|назва> [-port N]   Відкликати авторизацію Hub на цьому хості

  mgy node [параметри]                      Запустити mgy як окремий вузол LAN і приєднатися до Hub

Параметри Hub (mgy hub):
  -headless                 Запуск без локального Antigravity LS (ідеально для NAS / постійно увімкнених хостів)
  -name <назва>             Відображувана назва Hub (за замовчуванням: ім'я хоста)
  -secret <секрет>          Секрет кластера для автоматичного приєднання вузлів mgy у LAN (env: MGY_HUB_SECRET)
  -nodes <список>           Статичні вузли через кому, напр. M1=http://192.168.50.12:58900
  -discovery-port <порт>    Порт виявлення UDP у LAN (за замовчуванням: 58901)
  -no-discovery             Вимкнути виявлення UDP у LAN (env: MGY_DISABLE_DISCOVERY=1)

Параметри вузла (mgy node):
  -hub <url>                LAN-адреса Hub, напр. http://192.168.50.10:58900 (автовиявлення за збігом секрету)
  -code <код-приєднання>    6-символьний код приєднання з банера запуску Hub
  -secret <секрет>          Спільний секрет кластера, що збігається з Hub (env: MGY_HUB_SECRET)
  -name <назва>             Відображувана назва вузла з префіксом [назва] у списках (за замовчуванням: ім'я хоста)
`)
		return
	}
	if i18n.IsHe() {
		fmt.Printf(`Multigravity Hub — איחוד מספר מארחים (mgy hub / mgy node)

שימוש:
  mgy hub [דגלים]                           הפעלת שער Hub מאוחד (סורק אוטומטית מארחי mgy ב-LAN בהפעלה)
  mgy hub scan [-port N]                    סריקה אקטיבית ב-LAN לאיתור מארחים וצמתים פעילים של mgy
  mgy hub pair <שם|IP|URL> [-code קוד]      צימוד מארח mgy שאותר ב-LAN באמצעות קוד אישור בן 6 תווים
  mgy hub status [-port N]                  הצגת מצב Hub, קוד הצטרפות, צמתים רשומים ומארחים שאותרו ב-LAN
  mgy hub nodes [-port N]                   כינוי עבור status
  mgy hub add <url> [-name שם]              הוספת צומת LAN סטטי אל Hub
  mgy hub remove <id|שם>                    הסרת צומת מ-Hub
  mgy hub filter <all|local|צומת>           החלפת מסנן הצמתים הפעיל (מרענן לקוחות מיד)
  mgy hub secret                            הצגת סוד האשכול ופקודת הצטרפות צומת בשורה אחת

  הרשאת Hub מצד המארח (להרצה במחשב mgy רגיל):
  mgy pair -hub [-port N]                   הנפקת קוד אישור Hub בן 6 תווים (אידיאלי לרקע/tmux)
  mgy hub links [-port N]                   הצגת מרכזי Hub המורשים להתחבר למארח זה
  mgy hub unlink <hub_id|שם> [-port N]      ביטול הרשאת Hub במארח זה

  mgy node [דגלים]                          הפעלת mgy כצומת LAN ייעודי והצטרפות אל Hub

דגלי Hub (mgy hub):
  -headless                 הפעלה ללא Antigravity LS מקומי (אידיאלי ל-NAS / שרתים פעילים תמיד)
  -name <שם>                שם תצוגה של Hub (ברירת מחדל: שם המארח)
  -secret <סוד>             סוד אשכול להצטרפות אוטומטית של צמתי mgy ב-LAN (env: MGY_HUB_SECRET)
  -nodes <רשימה>            צמתים סטטיים מופרדים בפסיק, למשל M1=http://192.168.50.12:58900
  -discovery-port <פורט>    פורט גילוי UDP ב-LAN (ברירת מחדל: 58901)
  -no-discovery             השבתת גילוי UDP ב-LAN (env: MGY_DISABLE_DISCOVERY=1)

דגלי צומת (mgy node):
  -hub <url>                כתובת LAN של Hub, למשל http://192.168.50.10:58900 (מתגלה אוטומטית כשהסוד תואם)
  -code <קוד-הצטרפות>       קוד הצטרפות בן 6 תווים המוצג בבאנר ההפעלה של Hub
  -secret <סוד>             סוד אשכול משותף התואם ל-Hub (env: MGY_HUB_SECRET)
  -name <שם>                שם תצוגה של הצומת כקידומת [שם] ברשימות (ברירת מחדל: שם המארח)
`)
		return
	}
	if i18n.IsMs() {
		fmt.Printf(`Multigravity Hub — Pengagregatan Berbilang Hos (mgy hub / mgy node)

Penggunaan:
  mgy hub [pilihan]                         Mulakan get laluan Hub bersepadu (mengimbas hos mgy LAN secara automatik semasa bermula)
  mgy hub scan [-port N]                    Imbas LAN secara aktif untuk hos dan nod mgy yang sedang berjalan
  mgy hub pair <nama|IP|URL> [-code KOD]    Padankan hos mgy LAN yang ditemui menggunakan kod pengesahan 6 aksara
  mgy hub status [-port N]                  Papar status Hub, kod penyertaan, nod berdaftar dan penemuan LAN
  mgy hub nodes [-port N]                   Alias bagi status
  mgy hub add <url> [-name NAMA]            Tambah nod LAN statik ke Hub
  mgy hub remove <id|nama>                  Alih keluar nod daripada Hub
  mgy hub filter <all|local|nod>            Tukar penapis nod aktif (menyegarkan klien serta-merta)
  mgy hub secret                            Papar rahsia kluster dan perintah penyertaan nod satu baris

  Kebenaran Hub di Pihak Hos (jalankan pada komputer mgy biasa):
  mgy pair -hub [-port N]                   Jana kod pengesahan Hub 6 aksara (sesuai untuk latar belakang/tmux)
  mgy hub links [-port N]                   Senaraikan Hub yang dibenarkan bersambung ke hos ini
  mgy hub unlink <hub_id|nama> [-port N]    Tarik balik kebenaran Hub pada hos ini

  mgy node [pilihan]                        Mulakan mgy sebagai nod LAN khusus dan sertai Hub

Pilihan Hub (mgy hub):
  -headless                 Jalankan tanpa Antigravity LS tempatan (sesuai untuk NAS / hos sentiasa hidup)
  -name <nama>              Nama paparan Hub (lalai: nama hos)
  -secret <rahsia>          Rahsia kluster untuk penyertaan automatik nod mgy LAN (env: MGY_HUB_SECRET)
  -nodes <senarai>          Nod statik dipisahkan koma, cth. M1=http://192.168.50.12:58900
  -discovery-port <port>    Port penemuan UDP LAN (lalai: 58901)
  -no-discovery             Lumpuhkan penemuan UDP LAN (env: MGY_DISABLE_DISCOVERY=1)

Pilihan Nod (mgy node):
  -hub <url>                URL LAN Hub, cth. http://192.168.50.10:58900 (ditemui secara automatik jika rahsia sepadan)
  -code <kod-sertai>        Kod penyertaan 6 aksara yang dipaparkan pada sepanduk permulaan Hub
  -secret <rahsia>          Rahsia kluster kongsi yang sepadan dengan Hub (env: MGY_HUB_SECRET)
  -name <nama>              Nama paparan nod berawalan [nama] dalam senarai (lalai: nama hos)
`)
		return
	}
	fmt.Printf(`Multigravity Hub Multi-Host Aggregation (mgy hub / mgy node)

Usage:
  mgy hub [flags]                           Start unified Hub gateway (auto-scans LAN mgy hosts on startup)
  mgy hub scan [-port N]                    Actively scan LAN for running mgy hosts and nodes
  mgy hub pair <name|IP|URL> [-code CODE]   Pair a discovered LAN mgy host using a 6-char confirmation code
  mgy hub status [-port N]                  Show Hub status, join code, registered nodes, and LAN discoveries
  mgy hub nodes [-port N]                   Alias for status
  mgy hub add <url> [-name NAME]            Add a static LAN node to the Hub
  mgy hub remove <id|name>                  Remove a node from the Hub
  mgy hub filter <all|local|node>           Switch active node filter (instantly pushes refresh)
  mgy hub secret                            Print cluster secret and one-line node join command

  Host-Side Hub Authorization (run on an ordinary mgy machine):
  mgy pair -hub [-port N]                   Issue a 6-char Hub confirmation code (ideal for background/tmux hosts)
  mgy hub links [-port N]                   List Hubs authorized to connect to this host
  mgy hub unlink <hub_id|name> [-port N]    Revoke a Hub's authorization on this host

  mgy node [flags]                          Start mgy as a dedicated LAN node and join a Hub

Hub Flags (mgy hub):
  -headless                 Run without local Antigravity LS (ideal for NAS / always-on host)
  -name <name>              Hub display name (default: hostname)
  -secret <secret>          Cluster secret for zero-touch LAN mgy node auto-join (env: MGY_HUB_SECRET)
  -nodes <list>             Comma-separated static nodes, e.g. M1=http://192.168.50.12:58900
  -discovery-port <port>    LAN UDP discovery port (default: 58901)
  -no-discovery             Disable UDP LAN discovery (env: MGY_DISABLE_DISCOVERY=1)

Node Flags (mgy node):
  -hub <url>                Hub LAN URL, e.g. http://192.168.50.10:58900 (auto-discovered if secret matches)
  -code <join-code>         6-char join code shown on Hub startup banner
  -secret <secret>          Shared cluster secret matching Hub (env: MGY_HUB_SECRET)
  -name <name>              Node display name prefixed as [name] in lists (default: hostname)
`)
}

func loadAdminTokenForCLI() string {
	tok := auth.GetAdminToken()
	if tok == "" {
		if path, _, err := auth.EnsureAdminToken(false); err == nil && path != "" {
			if b, err := os.ReadFile(path); err == nil {
				tok = strings.TrimSpace(string(b))
			}
		}
	}
	return tok
}

func hubAdminHTTPClient() *http.Client {
	return &http.Client{
		Timeout:   8 * time.Second,
		Transport: localtls.NewLoopbackTransport(),
	}
}

func runHubStatusCmd(args []string, forceScan bool) {
	name := "hub status"
	if forceScan {
		name = "hub scan"
	}
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), i18n.T20("Hub 监听端口", "Hub 監聽連接埠", "Hub port", "Hub ポート", "Hub portu", "Cổng Hub", "Hub 포트", "Porta do Hub", "Порт Hub", "Puerto del Hub", "Hub-Port", "Port du Hub", "Port Hub", "พอร์ต Hub", "Porta Hub", "Port Hub", "منفذ Hub", "Порт Hub", "פורט Hub", "Port Hub"))
	probeFlag := fs.Bool("probe", true, i18n.T20("实时探测节点健康状态", "即時偵測節點健康狀態", "Probe node health before printing", "出力前にノードの健全性を確認", "Yazdırmadan önce düğüm sağlığını denetle", "Kiểm tra trạng thái nút trước khi in", "출력 전 노드 상태 확인", "Verificar saúde dos nós antes de exibir", "Проверить состояние узлов перед выводом", "Comprobar salud de los nodos antes de imprimir", "Node-Zustand vor der Ausgabe prüfen", "Vérifier l'état des nœuds avant l'affichage", "Periksa kesehatan node sebelum menampilkan", "ตรวจสอบสถานะโหนดก่อนแสดงผล", "Verifica lo stato dei nodi prima della stampa", "Sprawdź kondycję węzłów przed wyświetleniem", "فحص سلامة العقد قبل الطباعة", "Перевірити стан вузлів перед виведенням", "בדיקת תקינות הצמתים לפני ההדפסה", "Semak kesihatan nod sebelum memaparkan"))
	scanFlag := fs.Bool("scan", forceScan, i18n.T20("主动发起局域网 UDP 发现扫描", "主動發起區域網路 UDP 探索掃描", "Actively broadcast LAN UDP discovery scan", "LAN UDP 自動検出スキャンを実行", "Yerel ağ UDP keşif taraması başlat", "Chủ động quét tìm kiếm UDP trong LAN", "LAN UDP 검색 스캔 실행", "Executar varredura UDP na LAN", "Выполнить UDP-сканирование LAN", "Ejecutar escaneo UDP de descubrimiento LAN", "LAN-UDP-Erkennungsscan aktiv ausführen", "Lancer activement une découverte UDP sur le LAN", "Siarkan pemindaian penemuan UDP LAN secara aktif", "ส่งสัญญาณสแกนค้นหาผ่าน UDP ใน LAN", "Esegui attivamente la scansione di scoperta UDP sulla LAN", "Aktywnie wyślij skanowanie wykrywania UDP w sieci LAN", "بث مسح اكتشاف UDP عبر LAN بشكل نشط", "Активно запустити UDP-сканування виявлення в LAN", "שידור פעיל של סריקת גילוי UDP ב-LAN", "Siarkan imbasan penemuan UDP LAN secara aktif"))
	_ = fs.Parse(args)

	params := url.Values{}
	if *probeFlag {
		params.Set("probe", "1")
	}
	if *scanFlag || forceScan {
		params.Set("scan", "1")
		fmt.Println(i18n.T20("🔍 正在扫描局域网内的 mgy 设备...", "🔍 正在掃描區域網路內的 mgy 裝置...", "🔍 Scanning LAN for running mgy hosts...", "🔍 LAN 内の mgy ホストをスキャン中...", "🔍 Yerel ağda çalışan mgy cihazları taranıyor...", "🔍 Đang quét các máy chạy mgy trong mạng LAN...", "🔍 LAN에서 실행 중인 mgy 호스트 검색 중...", "🔍 Escaneando a LAN em busca de hosts mgy...", "🔍 Сканирование LAN в поисках хостов mgy...", "🔍 Escaneando la LAN en busca de hosts mgy...", "🔍 Scanne LAN nach laufenden mgy-Hosts...", "🔍 Analyse du LAN à la recherche d'hôtes mgy actifs...", "🔍 Memindai LAN untuk mencari host mgy yang berjalan...", "🔍 กำลังสแกน LAN เพื่อค้นหาเครื่อง mgy ที่ทำงานอยู่...", "🔍 Scansione della LAN per host mgy attivi...", "🔍 Skanowanie sieci LAN w poszukiwaniu działających hostów mgy...", "🔍 جارٍ فحص شبكة LAN للبحث عن مضيفي mgy النشطين...", "🔍 Сканування LAN для пошуку запущених хостів mgy...", "🔍 סורק את ה-LAN לאיתור מארחי mgy פעילים...", "🔍 Mengimbas LAN untuk hos mgy yang sedang berjalan..."))
	}
	q := ""
	if enc := params.Encode(); enc != "" {
		q = "?" + enc
	}
	u := fmt.Sprintf("http://127.0.0.1:%d/gateway/hub/status%s", *portFlag, q)
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	if tok := loadAdminTokenForCLI(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := hubAdminHTTPClient().Do(req)
	if err != nil {
		// Offline fallback: read persisted ~/.multigravity/hub_nodes.json
		store, sErr := hub.NewStore(config.GetDataDir(), "")
		if sErr != nil {
			fmt.Fprintf(os.Stderr, i18n.T20("❌ 无法连接到运行中的 Hub (端口 %d): %v\n", "❌ 無法連線至執行中的 Hub (連接埠 %d): %v\n", "❌ Unable to connect to running Hub (port %d): %v\n", "❌ 稼働中の Hub に接続できません (ポート %d): %v\n", "❌ Çalışan Hub'a bağlanılamadı (port %d): %v\n", "❌ Không thể kết nối tới Hub đang chạy (cổng %d): %v\n", "❌ 실행 중인 Hub에 연결할 수 없습니다 (포트 %d): %v\n", "❌ Não foi possível conectar ao Hub em execução (porta %d): %v\n", "❌ Не удалось подключиться к работающему Hub (порт %d): %v\n", "❌ No se pudo conectar al Hub activo (puerto %d): %v\n", "❌ Verbindung zum laufenden Hub fehlgeschlagen (Port %d): %v\n", "❌ Impossible de se connecter au Hub actif (port %d) : %v\n", "❌ Tidak dapat terhubung ke Hub yang berjalan (port %d): %v\n", "❌ ไม่สามารถเชื่อมต่อ Hub ที่กำลังทำงานอยู่ได้ (พอร์ต %d): %v\n", "❌ Impossibile connettersi all'Hub attivo (porta %d): %v\n", "❌ Nie można połączyć się z działającym Hub (port %d): %v\n", "❌ تعذّر الاتصال بـ Hub قيد التشغيل (المنفذ %d): %v\n", "❌ Не вдалося підключитися до запущеного Hub (порт %d): %v\n", "❌ לא ניתן להתחבר ל-Hub הפעיל (פורט %d): %v\n", "❌ Tidak dapat bersambung ke Hub yang sedang berjalan (port %d): %v\n"), *portFlag, err)
			os.Exit(1)
		}
		nodes := store.ListNodes()
		if i18n.IsPl() {
			fmt.Printf("ℹ️  Hub nie działa na porcie %d (konfiguracja offline, %d %s)\n", *portFlag, len(nodes), i18n.PluralPl(len(nodes), "zapisany węzeł", "zapisane węzły", "zapisanych węzłów"))
		} else if i18n.IsAr() {
			fmt.Printf("ℹ️  لا يعمل Hub على المنفذ %d (إعداد غير متصل، %s)\n", *portFlag, i18n.PluralAr(len(nodes), "0 عقد محفوظة", "عقدة واحدة محفوظة", "عقدتان محفوظتان", fmt.Sprintf("%d عقد محفوظة", len(nodes)), fmt.Sprintf("%d عقدة محفوظة", len(nodes)), fmt.Sprintf("%d عقدة محفوظة", len(nodes))))
		} else if i18n.IsUk() {
			fmt.Printf("ℹ️  Hub не запущено на порту %d (офлайн-конфігурація, %d %s)\n", *portFlag, len(nodes), i18n.PluralUk(len(nodes), "збережений вузол", "збережені вузли", "збережених вузлів"))
		} else if i18n.IsHe() {
			fmt.Printf("ℹ️  Hub אינו פועל בפורט %d (תצורה לא מקוונת, %s)\n", *portFlag, i18n.PluralHe(len(nodes), "צומת שמור אחד", "2 צמתים שמורים", fmt.Sprintf("%d צמתים שמורים", len(nodes))))
		} else {
			fmt.Printf(i18n.T20("ℹ️  Hub 当前未在端口 %d 运行（离线配置，共 %d 个已保存节点）\n", "ℹ️  Hub 目前未在連接埠 %d 執行（離線設定，共 %d 個已儲存節點）\n", "ℹ️  Hub is not running on port %d (offline config, %d saved node(s))\n", "ℹ️  Hub はポート %d で稼働していません（オフライン設定: 保存済みノード %d 件）\n", "ℹ️  Hub şu anda %d portunda çalışmıyor (çevrimdışı yapılandırma, %d kayıtlı düğüm)\n", "ℹ️  Hub không chạy ở cổng %d (cấu hình ngoại tuyến, %d nút đã lưu)\n", "ℹ️  Hub가 포트 %d에서 실행 중이 아닙니다 (오프라인 설정, 저장된 노드 %d개)\n", "ℹ️  Hub não está em execução na porta %d (configuração offline, %d nó(s) salvo(s))\n", "ℹ️  Hub не запущен на порту %d (офлайн-конфигурация, сохранённых узлов: %d)\n", "ℹ️  El Hub no está activo en el puerto %d (configuración sin conexión, %d nodo(s) guardado(s))\n", "ℹ️  Hub läuft nicht auf Port %d (Offline-Konfiguration, %d gespeicherte Node(s))\n", "ℹ️  Le Hub ne fonctionne pas sur le port %d (config hors ligne, %d nœud(s) enregistré(s))\n", "ℹ️  Hub tidak berjalan di port %d (konfigurasi offline, %d node tersimpan)\n", "ℹ️  Hub ไม่ได้ทำงานบนพอร์ต %d (ค่าตั้งออฟไลน์ มีโหนดที่บันทึกไว้ %d โหนด)\n", "ℹ️  L'Hub non è in esecuzione sulla porta %d (configurazione offline, %d nodi salvati)\n", "ℹ️  Hub nie działa na porcie %d (konfiguracja offline, zapisane węzły: %d)\n", "ℹ️  لا يعمل Hub على المنفذ %d (إعداد غير متصل، %d عقد محفوظة)\n", "ℹ️  Hub не запущено на порту %d (офлайн-конфігурація, збережених вузлів: %d)\n", "ℹ️  Hub אינו פועל בפורט %d (תצורה לא מקוונת, %d צמתים שמורים)\n", "ℹ️  Hub tidak berjalan pada port %d (konfigurasi luar talian, %d nod disimpan)\n"), *portFlag, len(nodes))
		}
		for _, n := range nodes {
			fmt.Printf("  - %s (%s) -> %s\n", n.Name, n.ID, n.BaseURL)
		}
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, i18n.T20("❌ Hub 状态查询失败 (HTTP %d): %s\n", "❌ Hub 狀態查詢失敗 (HTTP %d): %s\n", "❌ Hub status query failed (HTTP %d): %s\n", "❌ Hub 状態の取得に失敗しました (HTTP %d): %s\n", "❌ Hub durum sorgusu başarısız (HTTP %d): %s\n", "❌ Truy vấn trạng thái Hub thất bại (HTTP %d): %s\n", "❌ Hub 상태 조회 실패 (HTTP %d): %s\n", "❌ Falha ao consultar status do Hub (HTTP %d): %s\n", "❌ Ошибка запроса статуса Hub (HTTP %d): %s\n", "❌ Error al consultar el estado del Hub (HTTP %d): %s\n", "❌ Hub-Statusabfrage fehlgeschlagen (HTTP %d): %s\n", "❌ Échec de la requête d'état du Hub (HTTP %d) : %s\n", "❌ Gagal memeriksa status Hub (HTTP %d): %s\n", "❌ สอบถามสถานะ Hub ไม่สำเร็จ (HTTP %d): %s\n", "❌ Interroga stato Hub non riuscita (HTTP %d): %s\n", "❌ Zapytanie o stan Hub nie powiodło się (HTTP %d): %s\n", "❌ فشل الاستعلام عن حالة Hub (HTTP %d): %s\n", "❌ Помилка запиту стану Hub (HTTP %d): %s\n", "❌ שאילתת מצב Hub נכשלה (HTTP %d): %s\n", "❌ Pertanyaan status Hub gagal (HTTP %d): %s\n"), resp.StatusCode, strings.TrimSpace(string(body)))
		os.Exit(1)
	}

	var st hub.HubStatusResponse
	if err := json.Unmarshal(body, &st); err != nil {
		fmt.Fprintf(os.Stderr, "❌ Invalid response: %v\n", err)
		os.Exit(1)
	}

	modeStr := "Local + LAN"
	if st.Headless {
		modeStr = "Headless"
	}
	fmt.Println("==========================================================================================")
	fmt.Printf("  Multigravity Hub | %s (%s) | Filter: %s | Join Code: %s\n", st.HubName, modeStr, st.ActiveFilter, st.JoinCode)
	fmt.Println("==========================================================================================")
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "NODE ID\tNAME\tSTATUS\tLS\tLATENCY\tURL")
	fmt.Fprintln(w, "-------\t----\t------\t--\t-------\t---")
	for _, n := range st.Nodes {
		status := "offline"
		if n.Online {
			status = "online"
		}
		ls := "down"
		if n.LSHealthy {
			ls = "healthy"
		}
		lat := "-"
		if n.Local {
			lat = "local"
		} else if n.Online {
			lat = fmt.Sprintf("%dms", n.LatencyMs)
		}
		uStr := n.BaseURL
		if n.Local {
			uStr = "(local)"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", n.ID, n.Name, status, ls, lat, uStr)
	}
	_ = w.Flush()

	if len(st.Discovered) > 0 {
		fmt.Println(i18n.T20("\n  局域网发现 (待二次确认码配对):", "\n  區域網路發現 (待二次確認碼配對):", "\n  LAN Discovered (awaiting confirmation code pairing):", "\n  LAN 検出済み（確認コードによるペアリング待ち）:", "\n  Yerel Ağda Bulunanlar (onay kodu eşleştirmesi bekleniyor):", "\n  Phát hiện trong LAN (chờ mã xác nhận ghép nối):", "\n  LAN에서 발견됨 (확인 코드 페어링 대기):", "\n  Descobertos na LAN (aguardando pareamento por código):", "\n  Найдено в LAN (ожидает сопряжения по коду подтверждения):", "\n  Detectados en LAN (esperando vinculación por código):", "\n  Im LAN gefunden (wartet auf Kopplung per Bestätigungscode):", "\n  Découverts sur le LAN (en attente d'appairage par code) :", "\n  Ditemukan di LAN (menunggu pemasangan kode konfirmasi):", "\n  พบใน LAN (รอจับคู่ด้วยรหัสยืนยัน):", "\n  Rilevati nella LAN (in attesa di associazione con codice di conferma):", "\n  Wykryte w sieci LAN (oczekują na parowanie kodem potwierdzenia):", "\n  مكتشف على LAN (بانتظار الإقران برمز التأكيد):", "\n  Виявлено в LAN (очікує сполучення за кодом підтвердження):", "\n  אותר ב-LAN (ממתין לצימוד באמצעות קוד אישור):", "\n  Ditemui di LAN (menunggu pemadanan kod pengesahan):"))
		for _, d := range st.Discovered {
			modeTag := d.Mode
			if modeTag == "" {
				modeTag = "mgy"
			}
			if d.RequiresPairCode || !d.HasSecretMatch {
				fmt.Printf("    • %s [%s | id=%s] -> %s  [pair: mgy hub pair %s]\n", d.Name, modeTag, d.NodeID, d.BaseURL, d.Name)
			} else {
				fmt.Printf("    • %s [%s | id=%s] -> %s  [approve: mgy hub add %s -name %s]\n", d.Name, modeTag, d.NodeID, d.BaseURL, d.BaseURL, d.Name)
			}
		}
	} else if *scanFlag || forceScan {
		fmt.Println(i18n.T20(
			"\n  未发现新的局域网 mgy 设备（请确认其他电脑已运行 mgy 且在同一局域网未开启 AP 隔离）。",
			"\n  未發現新的區域網路 mgy 裝置（請確認其他電腦已執行 mgy 且在同一區域網路未開啟 AP 隔離）。",
			"\n  No new LAN mgy hosts discovered (ensure other hosts run mgy on the same LAN without AP isolation).",
			"\n  新しい LAN mgy ホストは見つかりませんでした（同じ LAN 上で mgy が稼働し、AP アイソレーションが無効か確認してください）。",
			"\n  Yeni yerel ağ mgy cihazı bulunamadı (diğer bilgisayarların AP yalıtımı olmadan aynı yerel ağda mgy çalıştırdığından emin olun).",
			"\n  Không tìm thấy thiết bị mgy mới trong LAN (đảm bảo máy khác đang chạy mgy cùng mạng LAN và không bật cô lập AP).",
			"\n  새 LAN mgy 호스트를 찾지 못했습니다 (다른 컴퓨터에서 같은 LAN으로 mgy가 실행 중이고 AP 격리가 꺼져 있는지 확인하세요).",
			"\n  Nenhum novo host mgy descoberto na LAN (verifique se outros hosts rodam mgy na mesma LAN sem isolamento AP).",
			"\n  Новых хостов mgy в LAN не найдено (убедитесь, что mgy запущен на других ПК в той же сети без изоляции AP).",
			"\n  No se encontraron nuevos hosts mgy en LAN (verifica que otras computadoras ejecuten mgy en la misma red sin aislamiento AP).",
			"\n  Keine neuen LAN-mgy-Hosts gefunden (prüfe, ob mgy auf anderen Computern im selben LAN ohne AP-Isolation läuft).",
			"\n  Aucun nouvel hôte mgy détecté sur le LAN (vérifiez que mgy tourne sur le même réseau sans isolation AP).",
			"\n  Tidak ada host mgy LAN baru yang ditemukan (pastikan komputer lain menjalankan mgy di LAN yang sama tanpa isolasi AP).",
			"\n  ไม่พบเครื่อง mgy ใหม่ใน LAN (ตรวจสอบว่าเครื่องอื่นรัน mgy ในวง LAN เดียวกันและไม่ได้เปิด AP Isolation)",
			"\n  Nessun nuovo host mgy rilevato nella LAN (verifica che gli altri host eseguano mgy sulla stessa LAN senza isolamento AP).",
			"\n  Nie wykryto nowych hostów mgy w sieci LAN (upewnij się, że inne hosty uruchamiają mgy w tej samej sieci LAN bez izolacji AP).",
			"\n  لم يتم اكتشاف مضيفي mgy جدد على LAN (تأكد من تشغيل mgy على نفس شبكة LAN دون عزل نقاط الوصول).",
			"\n  Нових хостів mgy у LAN не виявлено (переконайтеся, що на інших пристроях у тій самій мережі запущено mgy без ізоляції AP).",
			"\n  לא אותרו מארחי mgy חדשים ב-LAN (ודאו ש-mgy פועל במחשבים אחרים באותה רשת LAN ללא בידוד AP).",
			"\n  Tiada hos mgy LAN baharu ditemui (pastikan hos lain menjalankan mgy pada LAN yang sama tanpa pengasingan AP).",
		))
	}
	fmt.Println("==========================================================================================")
}

func runHubPairCmd(args []string) {
	fs := flag.NewFlagSet("hub pair", flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), i18n.T20("Hub 监听端口", "Hub 監聽連接埠", "Hub port", "Hub ポート", "Hub portu", "Cổng Hub", "Hub 포트", "Porta do Hub", "Порт Hub", "Puerto del Hub", "Hub-Port", "Port du Hub", "Port Hub", "พอร์ต Hub", "Porta Hub", "Port Hub", "منفذ Hub", "Порт Hub", "פורט Hub", "Port Hub"))
	codeFlag := fs.String("code", "", i18n.T20("直接提交 6 位确认码（适合配合目标机 `mgy pair -hub` 非交互使用）", "直接提交 6 位確認碼（適合配合目標機 `mgy pair -hub` 非互動使用）", "Submit 6-char confirmation code directly (non-interactive)", "6桁の確認コードを直接送信（非対話）", "6 haneli onay kodunu doğrudan gönder (etkileşimsiz)", "Gửi trực tiếp mã xác nhận 6 ký tự (không tương tác)", "6자리 확인 코드 직접 제출 (비대화형)", "Enviar código de 6 caracteres diretamente (não interativo)", "Передать 6-значный код подтверждения напрямую (неинтерактивно)", "Enviar código de confirmación de 6 caracteres directamente (no interactivo)", "6-stelligen Bestätigungscode direkt übermitteln (nicht interaktiv)", "Soumettre directement le code de confirmation à 6 caractères (non interactif)", "Kirim kode konfirmasi 6 karakter secara langsung (non-interaktif)", "ส่งรหัสยืนยัน 6 หลักโดยตรง (แบบไม่โต้ตอบ)", "Invia direttamente il codice di conferma a 6 caratteri (non interattivo)", "Prześlij bezpośrednio 6-znakowy kod potwierdzenia (nieinteraktywnie)", "إرسال رمز التأكيد المكون من 6 أحرف مباشرة (بدون تفاعل)", "Надіслати 6-символьний код підтвердження напряму (неінтерактивно)", "שליחת קוד אישור בן 6 תווים ישירות (לא אינטראקטיבי)", "Hantar kod pengesahan 6 aksara secara terus (bukan interaktif)"))
	nameFlag := fs.String("name", "", i18n.T20("自定义该节点在 Hub 中的显示名称（可选）", "自訂該節點在 Hub 中的顯示名稱（選填）", "Optional custom display name for this node", "Hub 上のノード表示名（任意）", "Bu düğüm için isteğe bağlı özel görünen ad", "Tên hiển thị tùy chọn cho nút này trên Hub", "Hub에 표시할 노드 사용자 지정 이름 (선택)", "Nome de exibição opcional para este nó no Hub", "Необязательное отображаемое имя узла в Hub", "Nombre visible opcional para este nodo en el Hub", "Optionaler Anzeigename für diesen Node im Hub", "Nom d'affichage personnalisé facultatif pour ce nœud", "Nama tampilan khusus opsional untuk node ini", "ชื่อที่แสดงแบบกำหนดเองสำหรับโหนดนี้ (ไม่บังคับ)", "Nome visualizzato personalizzato facoltativo per questo nodo", "Opcjonalna własna nazwa wyświetlana dla tego węzła", "اسم عرض مخصص اختياري لهذه العقدة", "Необов'язкова відображувана назва цього вузла в Hub", "שם תצוגה מותאם אישית אופציונלי לצומת זה", "Nama paparan tersuai pilihan untuk nod ini"))
	_ = fs.Parse(args)

	target := strings.TrimSpace(fs.Arg(0))
	if target == "" {
		fmt.Fprintln(os.Stderr, i18n.T20(
			"用法: mgy hub pair <名称|节点ID|局域网IP|URL> [-code 6位确认码] [-name 显示名]",
			"用法: mgy hub pair <名稱|節點ID|區域網路IP|URL> [-code 6位確認碼] [-name 顯示名]",
			"Usage: mgy hub pair <name|node-id|lan-ip|url> [-code 6-char-code] [-name DISPLAY-NAME]",
			"使い方: mgy hub pair <名前|ノードID|LAN IP|URL> [-code 6桁コード] [-name 表示名]",
			"Kullanım: mgy hub pair <ad|düğüm-id|lan-ip|url> [-code 6-haneli-kod] [-name GÖRÜNEN-AD]",
			"Cách dùng: mgy hub pair <tên|node-id|ip-lan|url> [-code mã-6-ký-tự] [-name TÊN-HIỂN-THỊ]",
			"사용법: mgy hub pair <이름|노드ID|LAN-IP|URL> [-code 6자리코드] [-name 표시이름]",
			"Uso: mgy hub pair <nome|id-do-no|ip-lan|url> [-code codigo-6] [-name NOME]",
			"Использование: mgy hub pair <имя|id-узла|lan-ip|url> [-code 6-зн-код] [-name ИМЯ]",
			"Uso: mgy hub pair <nombre|id-nodo|ip-lan|url> [-code código-6] [-name NOMBRE]",
			"Verwendung: mgy hub pair <Name|Node-ID|LAN-IP|URL> [-code 6-stellig] [-name ANZEIGENAME]",
			"Utilisation : mgy hub pair <nom|id-nœud|ip-lan|url> [-code code-6-car] [-name NOM]",
			"Penggunaan: mgy hub pair <nama|id-node|ip-lan|url> [-code kode-6] [-name NAMA]",
			"วิธีใช้งาน: mgy hub pair <ชื่อ|รหัสโหนด|IP-LAN|URL> [-code รหัส-6-หลัก] [-name ชื่อที่แสดง]",
			"Uso: mgy hub pair <nome|id-nodo|ip-lan|url> [-code codice-6] [-name NOME]",
			"Użycie: mgy hub pair <nazwa|id-węzła|ip-lan|url> [-code kod-6-znakowy] [-name NAZWA]",
			"الاستخدام: mgy hub pair <name|node-id|lan-ip|url> [-code 6-char-code] [-name DISPLAY-NAME]",
			"Використання: mgy hub pair <назва|id-вузла|lan-ip|url> [-code 6-симв-код] [-name НАЗВА]",
			"שימוש: mgy hub pair <שם|id-צומת|lan-ip|url> [-code קוד-6-תווים] [-name שם-תצוגה]",
			"Penggunaan: mgy hub pair <nama|id-nod|ip-lan|url> [-code kod-6-aksara] [-name NAMA-PAPARAN]",
		))
		os.Exit(1)
	}

	adminTok := loadAdminTokenForCLI()
	client := hubAdminHTTPClient()

	// Fast path: user already obtained a 6-char code via `mgy pair -hub` on the target host.
	if presetCode := hub.NormalizePairCode(*codeFlag); presetCode != "" {
		cfg, _, err := confirmHubPairViaAPI(client, *portFlag, adminTok, hub.HubPairConfirmInput{
			Target: target,
			Code:   presetCode,
			Name:   strings.TrimSpace(*nameFlag),
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, i18n.T20("❌ 配对失败: %v\n", "❌ 配對失敗: %v\n", "❌ Pairing failed: %v\n", "❌ ペアリングに失敗しました: %v\n", "❌ Eşleştirme başarısız: %v\n", "❌ Ghép nối thất bại: %v\n", "❌ 페어링 실패: %v\n", "❌ Falha no pareamento: %v\n", "❌ Ошибка сопряжения: %v\n", "❌ Error de vinculación: %v\n", "❌ Kopplung fehlgeschlagen: %v\n", "❌ Échec de l'appairage : %v\n", "❌ Pemasangan gagal: %v\n", "❌ จับคู่ไม่สำเร็จ: %v\n", "❌ Associazione non riuscita: %v\n", "❌ Parowanie nie powiodło się: %v\n", "❌ فشل الإقران: %v\n", "❌ Помилка сполучення: %v\n", "❌ הצימוד נכשל: %v\n", "❌ Pemadanan gagal: %v\n"), err)
			os.Exit(1)
		}
		fmt.Printf(i18n.T20("✅ 已成功配对并接入节点 %s (%s) -> %s\n", "✅ 已成功配對並連線節點 %s (%s) -> %s\n", "✅ Paired and connected node %s (%s) -> %s\n", "✅ ノード %s (%s) とペアリングし接続しました -> %s\n", "✅ Düğüm eşleştirildi ve bağlandı: %s (%s) -> %s\n", "✅ Đã ghép nối và kết nối nút %s (%s) -> %s\n", "✅ 노드 %s (%s) 페어링 및 연결 완료 -> %s\n", "✅ Nó pareado e conectado: %s (%s) -> %s\n", "✅ Узел %s (%s) сопряжён и подключён -> %s\n", "✅ Nodo vinculado y conectado: %s (%s) -> %s\n", "✅ Node gekoppelt und verbunden: %s (%s) -> %s\n", "✅ Nœud appairé et connecté : %s (%s) -> %s\n", "✅ Node terpasang dan terhubung: %s (%s) -> %s\n", "✅ จับคู่และเชื่อมต่อโหนด %s (%s) สำเร็จ -> %s\n", "✅ Nodo associato e connesso %s (%s) -> %s\n", "✅ Sparowano i połączono węzeł %s (%s) -> %s\n", "✅ تم إقران وتوصيل العقدة %s (%s) -> %s\n", "✅ Вузол %s (%s) сполучено й підключено -> %s\n", "✅ הצומת %s (%s) צומד וחובר -> %s\n", "✅ Nod %s (%s) dipadankan dan disambungkan -> %s\n"), cfg.Name, cfg.ID, cfg.BaseURL)
		return
	}

	// Default interactive AirPlay-style flow: trigger a 6-char confirmation prompt on the target host's terminal.
	startBody, _ := json.Marshal(map[string]string{"target": target})
	startURL := fmt.Sprintf("http://127.0.0.1:%d/gateway/hub/pair/start", *portFlag)
	startReq, _ := http.NewRequest(http.MethodPost, startURL, bytes.NewReader(startBody))
	startReq.Header.Set("Content-Type", "application/json")
	if adminTok != "" {
		startReq.Header.Set("Authorization", "Bearer "+adminTok)
	}
	startResp, err := client.Do(startReq)
	if err != nil {
		fmt.Fprintf(os.Stderr, i18n.T20("❌ 无法连接到运行中的 Hub (端口 %d): %v\n", "❌ 無法連線至執行中的 Hub (連接埠 %d): %v\n", "❌ Unable to connect to running Hub (port %d): %v\n", "❌ 稼働中の Hub に接続できません (ポート %d): %v\n", "❌ Çalışan Hub'a bağlanılamadı (port %d): %v\n", "❌ Không thể kết nối tới Hub đang chạy (cổng %d): %v\n", "❌ 실행 중인 Hub에 연결할 수 없습니다 (포트 %d): %v\n", "❌ Não foi possível conectar ao Hub em execução (porta %d): %v\n", "❌ Не удалось подключиться к работающему Hub (порт %d): %v\n", "❌ No se pudo conectar al Hub activo (puerto %d): %v\n", "❌ Verbindung zum laufenden Hub fehlgeschlagen (Port %d): %v\n", "❌ Impossible de se connecter au Hub actif (port %d) : %v\n", "❌ Tidak dapat terhubung ke Hub yang berjalan (port %d): %v\n", "❌ ไม่สามารถเชื่อมต่อ Hub ที่กำลังทำงานอยู่ได้ (พอร์ต %d): %v\n", "❌ Impossibile connettersi all'Hub attivo (porta %d): %v\n", "❌ Nie można połączyć się z działającym Hub (port %d): %v\n", "❌ تعذّر الاتصال بـ Hub قيد التشغيل (المنفذ %d): %v\n", "❌ Не вдалося підключитися до запущеного Hub (порт %d): %v\n", "❌ לא ניתן להתחבר ל-Hub הפעיל (פורט %d): %v\n", "❌ Tidak dapat bersambung ke Hub yang sedang berjalan (port %d): %v\n"), *portFlag, err)
		os.Exit(1)
	}
	rawStart, _ := io.ReadAll(io.LimitReader(startResp.Body, 64*1024))
	startResp.Body.Close()
	if startResp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, i18n.T20("❌ 发起局域网配对请求失败 (HTTP %d): %s\n", "❌ 發起區域網路配對請求失敗 (HTTP %d): %s\n", "❌ Failed to start LAN pairing request (HTTP %d): %s\n", "❌ LAN ペアリング要求の開始に失敗しました (HTTP %d): %s\n", "❌ Yerel ağ eşleştirme isteği başlatılamadı (HTTP %d): %s\n", "❌ Khởi tạo yêu cầu ghép nối LAN thất bại (HTTP %d): %s\n", "❌ LAN 페어링 요청 시작 실패 (HTTP %d): %s\n", "❌ Falha ao iniciar pareamento LAN (HTTP %d): %s\n", "❌ Не удалось отправить запрос на сопряжение по LAN (HTTP %d): %s\n", "❌ No se pudo iniciar la vinculación LAN (HTTP %d): %s\n", "❌ LAN-Kopplungsanfrage fehlgeschlagen (HTTP %d): %s\n", "❌ Échec de la demande d'appairage LAN (HTTP %d) : %s\n", "❌ Gagal memulai permintaan pemasangan LAN (HTTP %d): %s\n", "❌ เริ่มคำขอจับคู่ผ่าน LAN ไม่สำเร็จ (HTTP %d): %s\n", "❌ Impossibile avviare la richiesta di associazione LAN (HTTP %d): %s\n", "❌ Nie udało się rozpocząć żądania parowania LAN (HTTP %d): %s\n", "❌ فشل بدء طلب إقران LAN (HTTP %d): %s\n", "❌ Не вдалося розпочати запит на сполучення в LAN (HTTP %d): %s\n", "❌ הפעלת בקשת צימוד ב-LAN נכשלה (HTTP %d): %s\n", "❌ Gagal memulakan permintaan pemadanan LAN (HTTP %d): %s\n"), startResp.StatusCode, extractJSONError(rawStart))
		os.Exit(1)
	}

	var started hub.HubPairStartResult
	if err := json.Unmarshal(rawStart, &started); err != nil {
		fmt.Fprintf(os.Stderr, "❌ Invalid response: %v\n", err)
		os.Exit(1)
	}

	displayTarget := started.NodeName
	if displayTarget == "" {
		displayTarget = target
	}
	fmt.Printf(i18n.T20(
		"🔐 已向 %s (%s) 发送接入请求（有效期 %d 秒）\n   请查看对方 mgy 终端显示的 6 位确认码（若对方在后台运行，可在对方执行 `mgy pair -hub` 获取）。\n",
		"🔐 已向 %s (%s) 傳送連線請求（有效期 %d 秒）\n   請檢視對方 mgy 終端機顯示的 6 位確認碼（若對方在背景執行，可在對方執行 `mgy pair -hub` 取得）。\n",
		"🔐 Pairing request sent to %s (%s) (valid %ds)\n   Check the 6-char confirmation code shown on the target mgy terminal (or run `mgy pair -hub` there if running in background).\n",
		"🔐 %s (%s) へペアリング要求を送信しました（有効 %d 秒）\n   接続先の mgy 端末に表示された 6 桁の確認コードを確認してください（バックグラウンド稼働時は `mgy pair -hub` で確認）。\n",
		"🔐 %s (%s) hedefine eşleştirme isteği gönderildi (%d sn geçerli)\n   Hedef mgy terminalinde gösterilen 6 haneli onay kodunu kontrol edin (arka planda çalışıyorsa hedefte `mgy pair -hub` çalıştırın).\n",
		"🔐 Đã gửi yêu cầu ghép nối tới %s (%s) (hiệu lực %d giây)\n   Kiểm tra mã xác nhận 6 ký tự trên terminal mgy đích (hoặc chạy `mgy pair -hub` tại đó nếu chạy nền).\n",
		"🔐 %s (%s)로 페어링 요청을 전송했습니다 (%d초 유효)\n   대상 mgy 터미널의 6자리 확인 코드를 확인하세요 (백그라운드 실행 시 대상에서 `mgy pair -hub` 실행).\n",
		"🔐 Pedido de pareamento enviado para %s (%s) (válido por %ds)\n   Verifique o código de 6 caracteres no terminal mgy de destino (ou execute `mgy pair -hub` lá se estiver em segundo plano).\n",
		"🔐 Запрос сопряжения отправлен на %s (%s) (действует %d с)\n   Посмотрите 6-значный код в терминале mgy на целевом ПК (или выполните там `mgy pair -hub`, если он работает в фоне).\n",
		"🔐 Solicitud de vinculación enviada a %s (%s) (válida %ds)\n   Revisa el código de confirmación de 6 caracteres en la terminal mgy destino (o ejecuta `mgy pair -hub` ahí si corre en segundo plano).\n",
		"🔐 Kopplungsanfrage an %s (%s) gesendet (%d Sek. gültig)\n   Prüfe den 6-stelligen Bestätigungscode im Ziel-mgy-Terminal (oder führe dort `mgy pair -hub` aus, falls im Hintergrund).\n",
		"🔐 Demande d'appairage envoyée à %s (%s) (valide %d s)\n   Consultez le code à 6 caractères affiché sur le terminal mgy cible (ou exécutez-y `mgy pair -hub` s'il tourne en arrière-plan).\n",
		"🔐 Permintaan pemasangan dikirim ke %s (%s) (berlaku %d dtk)\n   Periksa kode konfirmasi 6 karakter di terminal mgy tujuan (atau jalankan `mgy pair -hub` di sana jika berjalan di latar belakang).\n",
		"🔐 ส่งคำขอจับคู่ไปยัง %s (%s) แล้ว (ใช้ได้ %d วินาที)\n   ตรวจสอบรหัสยืนยัน 6 หลักที่แสดงในเทอร์มินัล mgy ปลายทาง (หรือรัน `mgy pair -hub` ที่เครื่องนั้นหากทำงานอยู่เบื้องหลัง)\n",
		"🔐 Richiesta di associazione inviata a %s (%s) (valida %d s)\n   Controlla il codice di conferma a 6 caratteri mostrato nel terminale mgy di destinazione (o esegui `mgy pair -hub` lì se in background).\n",
		"🔐 Wysłano żądanie parowania do %s (%s) (ważne %d s)\n   Sprawdź 6-znakowy kod potwierdzenia wyświetlony w docelowym terminalu mgy (lub uruchom tam `mgy pair -hub`, jeśli działa w tle).\n",
		"🔐 تم إرسال طلب الإقران إلى %s (%s) (صالح لمدة %ds)\n   تحقق من رمز التأكيد المكون من 6 أحرف الظاهر على طرفية mgy المستهدفة (أو نفّذ `mgy pair -hub` هناك إذا كان يعمل في الخلفية).\n",
		"🔐 Запит на сполучення надіслано на %s (%s) (діє %d с)\n   Перевірте 6-символьний код підтвердження в терміналі mgy на цільовому пристрої (або виконайте там `mgy pair -hub`, якщо він працює у фоновому режимі).\n",
		"🔐 בקשת צימוד נשלחה אל %s (%s) (תקפה למשך %d שניות)\n   בדקו את קוד האישור בן 6 התווים המוצג במסוף ה-mgy ביעד (או הריצו שם `mgy pair -hub` אם הוא פועל ברקע).\n",
		"🔐 Permintaan pemadanan dihantar ke %s (%s) (sah %d saat)\n   Semak kod pengesahan 6 aksara yang dipaparkan pada terminal mgy sasaran (atau jalankan `mgy pair -hub` di sana jika berjalan di latar belakang).\n",
	), displayTarget, started.BaseURL, started.ExpiresIn)

	reader := bufio.NewReader(os.Stdin)
	for attempt := 1; attempt <= 3; attempt++ {
		fmt.Print(i18n.T20("请输入 6 位确认码: ", "請輸入 6 位確認碼: ", "Enter 6-char confirmation code: ", "6 桁の確認コードを入力: ", "6 haneli onay kodunu girin: ", "Nhập mã xác nhận 6 ký tự: ", "6자리 확인 코드 입력: ", "Digite o código de 6 caracteres: ", "Введите 6-значный код подтверждения: ", "Ingresa el código de 6 caracteres: ", "6-stelligen Bestätigungscode eingeben: ", "Saisissez le code de confirmation à 6 caractères : ", "Masukkan kode konfirmasi 6 karakter: ", "กรอกรหัสยืนยัน 6 หลัก: ", "Inserisci codice di conferma a 6 caratteri: ", "Wprowadź 6-znakowy kod potwierdzenia: ", "أدخل رمز التأكيد المكون من 6 أحرف: ", "Введіть 6-символьний код підтвердження: ", "הזינו קוד אישור בן 6 תווים: ", "Masukkan kod pengesahan 6 aksara: "))
		line, readErr := reader.ReadString('\n')
		code := hub.NormalizePairCode(line)
		if code == "" {
			if readErr != nil {
				fmt.Fprintln(os.Stderr, i18n.T20("\n❌ 已取消配对。", "\n❌ 已取消配對。", "\n❌ Pairing cancelled.", "\n❌ ペアリングをキャンセルしました。", "\n❌ Eşleştirme iptal edildi.", "\n❌ Đã hủy ghép nối.", "\n❌ 페어링이 취소되었습니다.", "\n❌ Pareamento cancelado.", "\n❌ Сопряжение отменено.", "\n❌ Vinculación cancelada.", "\n❌ Kopplung abgebrochen.", "\n❌ Appairage annulé.", "\n❌ Pemasangan dibatalkan.", "\n❌ ยกเลิกการจับคู่แล้ว", "\n❌ Associazione annullata.", "\n❌ Parowanie anulowane.", "\n❌ تم إلغاء الإقران.", "\n❌ Сполучення скасовано.", "\n❌ הצימוד בוטל.", "\n❌ Pemadanan dibatalkan."))
				os.Exit(1)
			}
			continue
		}

		cfg, remaining, cErr := confirmHubPairViaAPI(client, *portFlag, adminTok, hub.HubPairConfirmInput{
			BaseURL:     started.BaseURL,
			ChallengeID: started.ChallengeID,
			Code:        code,
			Name:        strings.TrimSpace(*nameFlag),
		})
		if cErr == nil {
			fmt.Printf(i18n.T20("✅ 已成功配对并接入节点 %s (%s) -> %s\n", "✅ 已成功配對並連線節點 %s (%s) -> %s\n", "✅ Paired and connected node %s (%s) -> %s\n", "✅ ノード %s (%s) とペアリングし接続しました -> %s\n", "✅ Düğüm eşleştirildi ve bağlandı: %s (%s) -> %s\n", "✅ Đã ghép nối và kết nối nút %s (%s) -> %s\n", "✅ 노드 %s (%s) 페어링 및 연결 완료 -> %s\n", "✅ Nó pareado e conectado: %s (%s) -> %s\n", "✅ Узел %s (%s) сопряжён и подключён -> %s\n", "✅ Nodo vinculado y conectado: %s (%s) -> %s\n", "✅ Node gekoppelt und verbunden: %s (%s) -> %s\n", "✅ Nœud appairé et connecté : %s (%s) -> %s\n", "✅ Node terpasang dan terhubung: %s (%s) -> %s\n", "✅ จับคู่และเชื่อมต่อโหนด %s (%s) สำเร็จ -> %s\n", "✅ Nodo associato e connesso %s (%s) -> %s\n", "✅ Sparowano i połączono węzeł %s (%s) -> %s\n", "✅ تم إقران وتوصيل العقدة %s (%s) -> %s\n", "✅ Вузол %s (%s) сполучено й підключено -> %s\n", "✅ הצומת %s (%s) צומד וחובר -> %s\n", "✅ Nod %s (%s) dipadankan dan disambungkan -> %s\n"), cfg.Name, cfg.ID, cfg.BaseURL)
			return
		}
		if remaining > 0 {
			if i18n.IsPl() {
				fmt.Fprintf(os.Stderr, "⚠️  Nieprawidłowy kod potwierdzenia (%s).\n", i18n.PluralPl(remaining, "pozostała 1 próba", fmt.Sprintf("pozostały %d próby", remaining), fmt.Sprintf("pozostało %d prób", remaining)))
			} else if i18n.IsAr() {
				fmt.Fprintf(os.Stderr, "⚠️  رمز التأكيد غير صحيح (%s).\n", i18n.PluralAr(remaining, "لا توجد محاولات متبقية", "بقيت محاولة واحدة", "بقيت محاولتان", fmt.Sprintf("بقيت %d محاولات", remaining), fmt.Sprintf("بقيت %d محاولة", remaining), fmt.Sprintf("بقيت %d محاولة", remaining)))
			} else if i18n.IsUk() {
				fmt.Fprintf(os.Stderr, "⚠️  Неправильний код підтвердження (%s).\n", i18n.PluralUk(remaining, fmt.Sprintf("залишилася %d спроба", remaining), fmt.Sprintf("залишилися %d спроби", remaining), fmt.Sprintf("залишилося %d спроб", remaining)))
			} else if i18n.IsHe() {
				fmt.Fprintf(os.Stderr, "⚠️  קוד האישור שגוי (%s).\n", i18n.PluralHe(remaining, "נותר ניסיון אחד", "נותרו 2 ניסיונות", fmt.Sprintf("נותרו %d ניסיונות", remaining)))
			} else {
				fmt.Fprintf(os.Stderr, i18n.T20("⚠️  确认码不正确，还剩 %d 次机会。\n", "⚠️  確認碼不正確，還剩 %d 次機會。\n", "⚠️  Incorrect confirmation code (%d attempt(s) remaining).\n", "⚠️  確認コードが一致しません（残り %d 回）。\n", "⚠️  Onay kodu hatalı (%d deneme kaldı).\n", "⚠️  Mã xác nhận không đúng (còn %d lần thử).\n", "⚠️  확인 코드가 올바르지 않습니다 (%d회 남음).\n", "⚠️  Código de confirmação incorreto (%d tentativa(s) restante(s)).\n", "⚠️  Неверный код подтверждения (осталось попыток: %d).\n", "⚠️  Código de confirmación incorrecto (quedan %d intento(s)).\n", "⚠️  Falscher Bestätigungscode (noch %d Versuch(e)).\n", "⚠️  Code de confirmation incorrect (%d tentative(s) restante(s)).\n", "⚠️  Kode konfirmasi salah (tersisa %d percobaan).\n", "⚠️  รหัสยืนยันไม่ถูกต้อง (เหลืออีก %d ครั้ง)\n", "⚠️  Codice di conferma errato (%d tentativi rimasti).\n", "⚠️  Nieprawidłowy kod potwierdzenia (pozostało prób: %d).\n", "⚠️  رمز التأكيد غير صحيح (المحاولات المتبقية: %d).\n", "⚠️  Неправильний код підтвердження (залишилося спроб: %d).\n", "⚠️  קוד האישור שגוי (נותרו %d ניסיונות).\n", "⚠️  Kod pengesahan tidak betul (%d cubaan berbaki).\n"), remaining)
			}
			continue
		}
		fmt.Fprintf(os.Stderr, i18n.T20("❌ 配对失败: %v\n", "❌ 配對失敗: %v\n", "❌ Pairing failed: %v\n", "❌ ペアリングに失敗しました: %v\n", "❌ Eşleştirme başarısız: %v\n", "❌ Ghép nối thất bại: %v\n", "❌ 페어링 실패: %v\n", "❌ Falha no pareamento: %v\n", "❌ Ошибка сопряжения: %v\n", "❌ Error de vinculación: %v\n", "❌ Kopplung fehlgeschlagen: %v\n", "❌ Échec de l'appairage : %v\n", "❌ Pemasangan gagal: %v\n", "❌ จับคู่ไม่สำเร็จ: %v\n", "❌ Associazione non riuscita: %v\n", "❌ Parowanie nie powiodło się: %v\n", "❌ فشل الإقران: %v\n", "❌ Помилка сполучення: %v\n", "❌ הצימוד נכשל: %v\n", "❌ Pemadanan gagal: %v\n"), cErr)
		os.Exit(1)
	}
	os.Exit(1)
}

func confirmHubPairViaAPI(client *http.Client, port int, adminTok string, in hub.HubPairConfirmInput) (hub.NodeConfig, int, error) {
	payload, _ := json.Marshal(in)
	u := fmt.Sprintf("http://127.0.0.1:%d/gateway/hub/pair/confirm", port)
	req, _ := http.NewRequest(http.MethodPost, u, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	if adminTok != "" {
		req.Header.Set("Authorization", "Bearer "+adminTok)
	}
	resp, err := client.Do(req)
	if err != nil {
		return hub.NodeConfig{}, 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		var errDoc struct {
			Error             string `json:"error"`
			AttemptsRemaining int    `json:"attempts_remaining"`
		}
		_ = json.Unmarshal(body, &errDoc)
		msg := errDoc.Error
		if msg == "" {
			msg = strings.TrimSpace(string(body))
		}
		return hub.NodeConfig{}, errDoc.AttemptsRemaining, fmt.Errorf("%s", msg)
	}
	var okDoc struct {
		Node hub.NodeConfig `json:"node"`
	}
	if err := json.Unmarshal(body, &okDoc); err != nil {
		return hub.NodeConfig{}, 0, err
	}
	return okDoc.Node, 0, nil
}

func extractJSONError(body []byte) string {
	var parsed struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &parsed) == nil && parsed.Error != "" {
		return parsed.Error
	}
	return strings.TrimSpace(string(body))
}

func runHubLinksCmd(args []string) {
	fs := flag.NewFlagSet("hub links", flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), i18n.T20("本机网关端口", "本機閘道連接埠", "Local gateway port", "ローカルゲートウェイポート", "Yerel Gateway portu", "Cổng Gateway cục bộ", "로컬 게이트웨이 포트", "Porta do gateway local", "Порт локального шлюза", "Puerto del Gateway local", "Lokaler Gateway-Port", "Port de la passerelle locale", "Port gateway lokal", "พอร์ตเกตเวย์บนเครื่อง", "Porta del gateway locale", "Port lokalnej bramy", "منفذ البوابة المحلية", "Порт локального шлюзу", "פורט השער המקומי", "Port get laluan tempatan"))
	_ = fs.Parse(args)

	u := fmt.Sprintf("http://127.0.0.1:%d/api/v1/hub/links", *portFlag)
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	if tok := loadAdminTokenForCLI(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := hubAdminHTTPClient().Do(req)
	if err != nil {
		// Offline fallback: read ~/.multigravity/hub_links.json
		links, lErr := hub.LoadHubLinks(config.GetDataDir())
		if lErr != nil {
			fmt.Fprintf(os.Stderr, "❌ %v\n", err)
			os.Exit(1)
		}
		if len(links) == 0 {
			fmt.Println(i18n.T20("ℹ️  [离线配置] 本机尚未授权任何 Hub 接入。", "ℹ️  [離線設定] 本機尚未授權任何 Hub 連線。", "ℹ️  [Offline] No Hubs are currently authorized on this host.", "ℹ️  [オフライン] 接続を許可された Hub はありません。", "ℹ️  [Çevrimdışı] Bu makinede yetkilendirilmiş Hub yok.", "ℹ️  [Ngoại tuyến] Chưa có Hub nào được cấp quyền trên máy này.", "ℹ️  [오프라인] 이 호스트에 허용된 Hub가 없습니다.", "ℹ️  [Offline] Nenhum Hub autorizado neste host.", "ℹ️  [Офлайн] На этом хосте пока нет авторизованных Hub.", "ℹ️  [Sin conexión] No hay Hubs autorizados en este host.", "ℹ️  [Offline] Auf diesem Host sind derzeit keine Hubs autorisiert.", "ℹ️  [Hors ligne] Aucun Hub n'est actuellement autorisé sur cet hôte.", "ℹ️  [Offline] Belum ada Hub yang diizinkan pada host ini.", "ℹ️  [ออฟไลน์] ยังไม่มี Hub ที่ได้รับอนุญาตบนเครื่องนี้", "ℹ️  [Offline] Nessun Hub è attualmente autorizzato su questo host.", "ℹ️  [Offline] Żaden Hub nie ma obecnie autoryzacji na tym hoście.", "ℹ️  [غير متصل] لا توجد مراكز Hub مفوّضة حالياً على هذا المضيف.", "ℹ️  [Офлайн] На цьому хості наразі немає авторизованих Hub.", "ℹ️  [לא מקוון] אין כרגע מרכזי Hub מורשים במארח זה.", "ℹ️  [Luar talian] Tiada Hub dibenarkan pada hos ini buat masa ini."))
			return
		}
		if i18n.IsPl() {
			fmt.Printf("ℹ️  [Offline] %d %s na tym hoście:\n", len(links), i18n.PluralPl(len(links), "autoryzowany Hub", "autoryzowane Huby", "autoryzowanych Hubów"))
		} else if i18n.IsAr() {
			fmt.Printf("ℹ️  [غير متصل] %s على هذا المضيف:\n", i18n.PluralAr(len(links), "0 مراكز Hub مفوّضة", "مركز Hub واحد مفوّض", "مركزا Hub مفوّضان", fmt.Sprintf("%d مراكز Hub مفوّضة", len(links)), fmt.Sprintf("%d مركز Hub مفوّضاً", len(links)), fmt.Sprintf("%d مركز Hub مفوّض", len(links))))
		} else if i18n.IsUk() {
			fmt.Printf("ℹ️  [Офлайн] %d %s на цьому хості:\n", len(links), i18n.PluralUk(len(links), "авторизований Hub", "авторизовані Hub", "авторизованих Hub"))
		} else if i18n.IsHe() {
			fmt.Printf("ℹ️  [לא מקוון] %s במארח זה:\n", i18n.PluralHe(len(links), "מרכז Hub מורשה אחד", "2 מרכזי Hub מורשים", fmt.Sprintf("%d מרכזי Hub מורשים", len(links))))
		} else {
			fmt.Printf(i18n.T20("ℹ️  [离线配置] 本机已授权 %d 个 Hub 接入:\n", "ℹ️  [離線設定] 本機已授權 %d 個 Hub 連線:\n", "ℹ️  [Offline] %d authorized Hub(s) on this host:\n", "ℹ️  [オフライン] 許可済み Hub (%d 件):\n", "ℹ️  [Çevrimdışı] Bu makinede %d yetkili Hub var:\n", "ℹ️  [Ngoại tuyến] Đã cấp quyền %d Hub trên máy này:\n", "ℹ️  [오프라인] 이 호스트에 허용된 Hub %d개:\n", "ℹ️  [Offline] %d Hub(s) autorizado(s) neste host:\n", "ℹ️  [Офлайн] Авторизовано Hub на этом хосте: %d:\n", "ℹ️  [Sin conexión] %d Hub(s) autorizado(s) en este host:\n", "ℹ️  [Offline] %d autorisierte(r) Hub(s) auf diesem Host:\n", "ℹ️  [Hors ligne] %d Hub(s) autorisé(s) sur cet hôte :\n", "ℹ️  [Offline] %d Hub diizinkan pada host ini:\n", "ℹ️  [ออฟไลน์] Hub ที่ได้รับอนุญาตบนเครื่องนี้ %d รายการ:\n", "ℹ️  [Offline] %d Hub autorizzati su questo host:\n", "ℹ️  [Offline] Autoryzowane Huby na tym hoście (%d):\n", "ℹ️  [غير متصل] عدد مراكز Hub المفوّضة على هذا المضيف: %d:\n", "ℹ️  [Офлайн] Авторизованих Hub на цьому хості: %d:\n", "ℹ️  [לא מקוון] %d מרכזי Hub מורשים במארח זה:\n", "ℹ️  [Luar talian] %d Hub dibenarkan pada hos ini:\n"), len(links))
		}
		printHubLinksTable(links)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "❌ HTTP %d: %s\n", resp.StatusCode, extractJSONError(body))
		os.Exit(1)
	}
	var out struct {
		NodeID   string            `json:"node_id"`
		NodeName string            `json:"node_name"`
		Links    []hub.HubLinkView `json:"links"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		fmt.Fprintf(os.Stderr, "❌ Invalid response: %v\n", err)
		os.Exit(1)
	}
	if len(out.Links) == 0 {
		fmt.Printf(i18n.T20("ℹ️  本机 (%s) 尚未授权任何局域网 Hub 接入。\n", "ℹ️  本機 (%s) 尚未授權任何區域網路 Hub 連線。\n", "ℹ️  Host (%s) has no authorized LAN Hubs.\n", "ℹ️  ホスト (%s) に許可された LAN Hub はありません。\n", "ℹ️  Ana bilgisayar (%s) için yetkili yerel ağ Hub'ı yok.\n", "ℹ️  Máy chủ (%s) chưa cấp quyền cho Hub LAN nào.\n", "ℹ️  호스트 (%s)에 허용된 LAN Hub가 없습니다.\n", "ℹ️  O host (%s) não tem Hubs LAN autorizados.\n", "ℹ️  На хосте (%s) нет авторизованных LAN Hub.\n", "ℹ️  El host (%s) no tiene Hubs LAN autorizados.\n", "ℹ️  Host (%s) hat keine autorisierten LAN-Hubs.\n", "ℹ️  L'hôte (%s) n'a aucun Hub LAN autorisé.\n", "ℹ️  Host (%s) belum memiliki Hub LAN yang diizinkan.\n", "ℹ️  เครื่องโฮสต์ (%s) ยังไม่มี Hub ใน LAN ที่ได้รับอนุญาต\n", "ℹ️  L'host (%s) non ha Hub LAN autorizzati.\n", "ℹ️  Host (%s) nie ma autoryzowanych Hubów LAN.\n", "ℹ️  لا يملك المضيف (%s) أي مراكز Hub مفوّضة على LAN.\n", "ℹ️  На хості (%s) немає авторизованих LAN Hub.\n", "ℹ️  למארח (%s) אין מרכזי Hub מורשים ב-LAN.\n", "ℹ️  Hos (%s) tidak mempunyai Hub LAN yang dibenarkan.\n"), out.NodeName)
		return
	}
	links := make([]hub.HubLink, 0, len(out.Links))
	for _, v := range out.Links {
		links = append(links, hub.HubLink{
			HubID:      v.HubID,
			HubName:    v.HubName,
			HubURL:     v.HubURL,
			PairedAt:   v.PairedAt,
			LastSeenAt: v.LastSeenAt,
		})
	}
	fmt.Printf(i18n.T20("本机 (%s / %s) 已授权接入的 Hub:\n", "本機 (%s / %s) 已授權連線的 Hub:\n", "Authorized Hubs for %s (%s):\n", "%s (%s) に許可された Hub:\n", "%s (%s) için yetkili Hub'lar:\n", "Các Hub được cấp quyền cho %s (%s):\n", "%s (%s)에 허용된 Hub:\n", "Hubs autorizados para %s (%s):\n", "Авторизованные Hub для %s (%s):\n", "Hubs autorizados para %s (%s):\n", "Autorisierte Hubs für %s (%s):\n", "Hubs autorisés pour %s (%s) :\n", "Hub yang diizinkan untuk %s (%s):\n", "Hub ที่ได้รับอนุญาตสำหรับ %s (%s):\n", "Hub autorizzati per %s (%s):\n", "Autoryzowane Huby dla %s (%s):\n", "مراكز Hub المفوّضة لـ %s (%s):\n", "Авторизовані Hub для %s (%s):\n", "מרכזי Hub מורשים עבור %s (%s):\n", "Hub yang dibenarkan untuk %s (%s):\n"), out.NodeName, out.NodeID)
	printHubLinksTable(links)
}

func printHubLinksTable(links []hub.HubLink) {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "HUB ID\tNAME\tHUB URL\tPAIRED AT")
	fmt.Fprintln(w, "------\t----\t-------\t---------")
	for _, lk := range links {
		hubURL := lk.HubURL
		if hubURL == "" {
			hubURL = "-"
		}
		paired := "-"
		if !lk.PairedAt.IsZero() {
			paired = lk.PairedAt.Local().Format("2006-01-02 15:04:05")
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", lk.HubID, lk.HubName, hubURL, paired)
	}
	_ = w.Flush()
}

func runHubUnlinkCmd(args []string) {
	fs := flag.NewFlagSet("hub unlink", flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), i18n.T20("本机网关端口", "本機閘道連接埠", "Local gateway port", "ローカルゲートウェイポート", "Yerel Gateway portu", "Cổng Gateway cục bộ", "로컬 게이트웨이 포트", "Porta do gateway local", "Порт локального шлюза", "Puerto del Gateway local", "Lokaler Gateway-Port", "Port de la passerelle locale", "Port gateway lokal", "พอร์ตเกตเวย์บนเครื่อง", "Porta del gateway locale", "Port lokalnej bramy", "منفذ البوابة المحلية", "Порт локального шлюзу", "פורט השער המקומי", "Port get laluan tempatan"))
	_ = fs.Parse(args)

	target := strings.TrimSpace(fs.Arg(0))
	if target == "" {
		fmt.Fprintln(os.Stderr, i18n.T20("用法: mgy hub unlink <hub_id|名称>", "用法: mgy hub unlink <hub_id|名稱>", "Usage: mgy hub unlink <hub-id-or-name>", "使い方: mgy hub unlink <hub_id|名前>", "Kullanım: mgy hub unlink <hub-id-veya-ad>", "Cách dùng: mgy hub unlink <hub-id-hoặc-tên>", "사용법: mgy hub unlink <hub-id-또는-이름>", "Uso: mgy hub unlink <hub-id-ou-nome>", "Использование: mgy hub unlink <hub-id-или-имя>", "Uso: mgy hub unlink <hub-id-o-nombre>", "Verwendung: mgy hub unlink <hub-id-oder-name>", "Utilisation : mgy hub unlink <hub-id-ou-nom>", "Penggunaan: mgy hub unlink <id-atau-nama-hub>", "วิธีใช้งาน: mgy hub unlink <รหัสหรือชื่อ-hub>", "Uso: mgy hub unlink <id-o-nome-hub>", "Użycie: mgy hub unlink <id-lub-nazwa-hub>", "الاستخدام: mgy hub unlink <hub-id-or-name>", "Використання: mgy hub unlink <hub-id-або-назва>", "שימוש: mgy hub unlink <id-או-שם-hub>", "Penggunaan: mgy hub unlink <id-atau-nama-hub>"))
		os.Exit(1)
	}

	u := fmt.Sprintf("http://127.0.0.1:%d/api/v1/hub/links/%s", *portFlag, url.PathEscape(target))
	req, _ := http.NewRequest(http.MethodDelete, u, nil)
	if tok := loadAdminTokenForCLI(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := hubAdminHTTPClient().Do(req)
	if err != nil {
		removed, ok, rErr := hub.RemoveHubLinkOffline(config.GetDataDir(), target)
		if rErr == nil && ok {
			fmt.Printf(i18n.T20("✅ [离线配置] 已吊销 Hub「%s」(%s) 的接入授权。\n", "✅ [離線設定] 已撤銷 Hub「%s」(%s) 的連線授權。\n", "✅ [Offline] Revoked authorization for Hub %q (%s).\n", "✅ [オフライン] Hub「%s」(%s) の接続許可を解除しました。\n", "✅ [Çevrimdışı] Hub %q (%s) yetkisi iptal edildi.\n", "✅ [Ngoại tuyến] Đã thu hồi quyền truy cập của Hub %q (%s).\n", "✅ [오프라인] Hub %q (%s) 권한을 해지했습니다.\n", "✅ [Offline] Autorização revogada para o Hub %q (%s).\n", "✅ [Офлайн] Доступ Hub %q (%s) отозван.\n", "✅ [Sin conexión] Autorización revocada para el Hub %q (%s).\n", "✅ [Offline] Freigabe für Hub %q (%s) widerrufen.\n", "✅ [Hors ligne] Autorisation révoquée pour le Hub %q (%s).\n", "✅ [Offline] Otorisasi dicabut untuk Hub %q (%s).\n", "✅ [ออฟไลน์] เพิกถอนสิทธิ์การเชื่อมต่อของ Hub %q (%s) แล้ว\n", "✅ [Offline] Autorizzazione revocata per l'Hub %q (%s).\n", "✅ [Offline] Cofnięto autoryzację Hub %q (%s).\n", "✅ [غير متصل] تم إلغاء تفويض Hub %q (%s).\n", "✅ [Офлайн] Авторизацію Hub %q (%s) відкликано.\n", "✅ [לא מקוון] ההרשאה עבור Hub %q (%s) בוטלה.\n", "✅ [Luar talian] Kebenaran bagi Hub %q (%s) ditarik balik.\n"), removed.HubName, removed.HubID)
			return
		}
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "❌ HTTP %d: %s\n", resp.StatusCode, extractJSONError(body))
		os.Exit(1)
	}
	fmt.Printf(i18n.T20("✅ 已吊销 Hub (%s) 对本机的接入授权（立即生效）。\n", "✅ 已撤銷 Hub (%s) 對本機的連線授權（立即生效）。\n", "✅ Revoked authorization for Hub (%s) immediately.\n", "✅ Hub (%s) の接続許可を直ちに解除しました。\n", "✅ Hub (%s) yetkisi hemen iptal edildi.\n", "✅ Đã thu hồi quyền truy cập của Hub (%s) ngay lập tức.\n", "✅ Hub (%s) 권한이 즉시 해지되었습니다.\n", "✅ Autorização do Hub (%s) revogada imediatamente.\n", "✅ Доступ Hub (%s) немедленно отозван.\n", "✅ Autorización del Hub (%s) revocada de inmediato.\n", "✅ Freigabe für Hub (%s) sofort widerrufen.\n", "✅ Autorisation révoquée immédiatement pour le Hub (%s).\n", "✅ Otorisasi untuk Hub (%s) langsung dicabut.\n", "✅ เพิกถอนสิทธิ์การเชื่อมต่อของ Hub (%s) ทันทีแล้ว\n", "✅ Autorizzazione revocata immediatamente per l'Hub (%s).\n", "✅ Natychmiast cofnięto autoryzację Hub (%s).\n", "✅ تم إلغاء تفويض Hub (%s) فوراً.\n", "✅ Авторизацію Hub (%s) негайно відкликано.\n", "✅ ההרשאה עבור Hub (%s) בוטלה מיד.\n", "✅ Kebenaran bagi Hub (%s) ditarik balik serta-merta.\n"), target)
}

func runHubAddCmd(args []string) {
	fs := flag.NewFlagSet("hub add", flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), "Hub port")
	nameFlag := fs.String("name", "", "Node display name")
	idFlag := fs.String("id", "", "Node ID")
	tokenFlag := fs.String("token", "", "Node auth token (optional if sharing Hub secret)")
	_ = fs.Parse(args)

	targetURL := strings.TrimSpace(fs.Arg(0))
	if targetURL == "" && *idFlag == "" {
		fmt.Fprintln(os.Stderr, i18n.T20("用法: mgy hub add <节点URL> [-name 名称] [-token 令牌]", "用法: mgy hub add <節點URL> [-name 名稱] [-token 權杖]", "Usage: mgy hub add <node-url> [-name NAME] [-token TOKEN]", "使い方: mgy hub add <ノードURL> [-name 名前] [-token トークン]", "Kullanım: mgy hub add <düğüm-url> [-name AD] [-token TOKEN]", "Cách dùng: mgy hub add <url-nút> [-name TÊN] [-token TOKEN]", "사용법: mgy hub add <노드-URL> [-name 이름] [-token 토큰]", "Uso: mgy hub add <url-do-no> [-name NOME] [-token TOKEN]", "Использование: mgy hub add <url-узла> [-name ИМЯ] [-token ТОКЕН]", "Uso: mgy hub add <url-nodo> [-name NOMBRE] [-token TOKEN]", "Verwendung: mgy hub add <Node-URL> [-name NAME] [-token TOKEN]", "Utilisation : mgy hub add <url-nœud> [-name NOM] [-token JETON]", "Penggunaan: mgy hub add <url-node> [-name NAMA] [-token TOKEN]", "วิธีใช้งาน: mgy hub add <URL-โหนด> [-name ชื่อ] [-token โทเค็น]", "Uso: mgy hub add <url-nodo> [-name NOME] [-token TOKEN]", "Użycie: mgy hub add <url-węzła> [-name NAZWA] [-token TOKEN]", "الاستخدام: mgy hub add <node-url> [-name NAME] [-token TOKEN]", "Використання: mgy hub add <url-вузла> [-name НАЗВА] [-token ТОКЕН]", "שימוש: mgy hub add <url-צומת> [-name שם] [-token אסימון]", "Penggunaan: mgy hub add <url-nod> [-name NAMA] [-token TOKEN]"))
		os.Exit(1)
	}

	payload, _ := json.Marshal(map[string]any{
		"id":    *idFlag,
		"name":  *nameFlag,
		"url":   targetURL,
		"token": *tokenFlag,
	})
	u := fmt.Sprintf("http://127.0.0.1:%d/gateway/hub/nodes", *portFlag)
	req, _ := http.NewRequest(http.MethodPost, u, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	if tok := loadAdminTokenForCLI(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := hubAdminHTTPClient().Do(req)
	if err != nil {
		// Offline fallback: write directly to hub_nodes.json
		store, sErr := hub.NewStore(config.GetDataDir(), "")
		if sErr != nil {
			fmt.Fprintf(os.Stderr, "❌ %v\n", err)
			os.Exit(1)
		}
		cfg, uErr := store.UpsertNode(hub.NodeConfig{
			ID:      *idFlag,
			Name:    *nameFlag,
			BaseURL: targetURL,
			Token:   *tokenFlag,
			Static:  true,
			Enabled: true,
		})
		if uErr != nil {
			fmt.Fprintf(os.Stderr, "❌ %v\n", uErr)
			os.Exit(1)
		}
		fmt.Printf(i18n.T20("✅ [离线配置] 已保存节点 %s (%s) -> %s\n", "✅ [離線設定] 已儲存節點 %s (%s) -> %s\n", "✅ [Offline] Saved node %s (%s) -> %s\n", "✅ [オフライン] ノード %s (%s) を保存しました -> %s\n", "✅ [Çevrimdışı] Düğüm kaydedildi: %s (%s) -> %s\n", "✅ [Ngoại tuyến] Đã lưu nút %s (%s) -> %s\n", "✅ [오프라인] 노드 저장 완료: %s (%s) -> %s\n", "✅ [Offline] Nó salvo: %s (%s) -> %s\n", "✅ [Офлайн] Узел сохранён: %s (%s) -> %s\n", "✅ [Sin conexión] Nodo guardado: %s (%s) -> %s\n", "✅ [Offline] Node gespeichert: %s (%s) -> %s\n", "✅ [Hors ligne] Nœud enregistré : %s (%s) -> %s\n", "✅ [Offline] Node disimpan: %s (%s) -> %s\n", "✅ [ออฟไลน์] บันทึกโหนด %s (%s) แล้ว -> %s\n", "✅ [Offline] Nodo salvato %s (%s) -> %s\n", "✅ [Offline] Zapisano węzeł %s (%s) -> %s\n", "✅ [غير متصل] تم حفظ العقدة %s (%s) -> %s\n", "✅ [Офлайн] Вузол збережено: %s (%s) -> %s\n", "✅ [לא מקוון] הצומת נשמר: %s (%s) -> %s\n", "✅ [Luar talian] Nod disimpan: %s (%s) -> %s\n"), cfg.Name, cfg.ID, cfg.BaseURL)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "❌ HTTP %d: %s\n", resp.StatusCode, strings.TrimSpace(string(body)))
		os.Exit(1)
	}
	fmt.Println(i18n.T20("✅ 已向 Hub 添加节点并触发探测。", "✅ 已向 Hub 新增節點並觸發偵測。", "✅ Node added to Hub and probed.", "✅ Hub にノードを追加し、ヘルスチェックを実行しました。", "✅ Düğüm Hub'a eklendi ve denetlendi.", "✅ Đã thêm nút vào Hub và kiểm tra kết nối.", "✅ Hub에 노드를 추가하고 상태를 확인했습니다.", "✅ Nó adicionado ao Hub e verificado.", "✅ Узел добавлен в Hub и проверен.", "✅ Nodo agregado al Hub y verificado.", "✅ Node zum Hub hinzugefügt und geprüft.", "✅ Nœud ajouté au Hub et vérifié.", "✅ Node ditambahkan ke Hub dan diperiksa.", "✅ เพิ่มโหนดเข้า Hub และตรวจสอบสถานะแล้ว", "✅ Nodo aggiunto all'Hub e verificato.", "✅ Dodano węzeł do Hub i sprawdzono połączenie.", "✅ تمت إضافة العقدة إلى Hub وفحص حالتها.", "✅ Вузол додано до Hub і перевірено.", "✅ הצומת נוסף ל-Hub ונבדק.", "✅ Nod ditambah ke Hub dan disemak."))
}

func runHubRemoveCmd(args []string) {
	fs := flag.NewFlagSet("hub remove", flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), "Hub port")
	_ = fs.Parse(args)

	target := strings.TrimSpace(fs.Arg(0))
	if target == "" {
		fmt.Fprintln(os.Stderr, i18n.T20("用法: mgy hub remove <节点ID或名称>", "用法: mgy hub remove <節點ID或名稱>", "Usage: mgy hub remove <node-id-or-name>", "使い方: mgy hub remove <ノードIDまたは名前>", "Kullanım: mgy hub remove <düğüm-id-veya-ad>", "Cách dùng: mgy hub remove <id-hoặc-tên-nút>", "사용법: mgy hub remove <노드-ID-또는-이름>", "Uso: mgy hub remove <id-ou-nome-do-no>", "Использование: mgy hub remove <id-или-имя-узла>", "Uso: mgy hub remove <id-o-nombre-nodo>", "Verwendung: mgy hub remove <Node-ID-oder-Name>", "Utilisation : mgy hub remove <id-ou-nom-nœud>", "Penggunaan: mgy hub remove <id-atau-nama-node>", "วิธีใช้งาน: mgy hub remove <รหัสหรือชื่อโหนด>", "Uso: mgy hub remove <id-o-nome-nodo>", "Użycie: mgy hub remove <id-lub-nazwa-węzła>", "الاستخدام: mgy hub remove <node-id-or-name>", "Використання: mgy hub remove <id-або-назва-вузла>", "שימוש: mgy hub remove <id-או-שם-צומת>", "Penggunaan: mgy hub remove <id-atau-nama-nod>"))
		os.Exit(1)
	}

	u := fmt.Sprintf("http://127.0.0.1:%d/gateway/hub/nodes/%s", *portFlag, url.PathEscape(target))
	req, _ := http.NewRequest(http.MethodDelete, u, nil)
	if tok := loadAdminTokenForCLI(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := hubAdminHTTPClient().Do(req)
	if err != nil {
		store, sErr := hub.NewStore(config.GetDataDir(), "")
		if sErr == nil && store.RemoveNode(target) {
			fmt.Printf(i18n.T20("✅ [离线配置] 已移除节点: %s\n", "✅ [離線設定] 已移除節點: %s\n", "✅ [Offline] Removed node: %s\n", "✅ [オフライン] ノードを削除しました: %s\n", "✅ [Çevrimdışı] Düğüm kaldırıldı: %s\n", "✅ [Ngoại tuyến] Đã xóa nút: %s\n", "✅ [오프라인] 노드 제거됨: %s\n", "✅ [Offline] Nó removido: %s\n", "✅ [Офлайн] Узел удалён: %s\n", "✅ [Sin conexión] Nodo eliminado: %s\n", "✅ [Offline] Node entfernt: %s\n", "✅ [Hors ligne] Nœud retiré : %s\n", "✅ [Offline] Node dihapus: %s\n", "✅ [ออฟไลน์] ลบโหนดแล้ว: %s\n", "✅ [Offline] Nodo rimosso: %s\n", "✅ [Offline] Usunięto węzeł: %s\n", "✅ [غير متصل] تمت إزالة العقدة: %s\n", "✅ [Офлайн] Вузол видалено: %s\n", "✅ [לא מקוון] הצומת הוסר: %s\n", "✅ [Luar talian] Nod dialih keluar: %s\n"), target)
			return
		}
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "❌ HTTP %d: %s\n", resp.StatusCode, strings.TrimSpace(string(body)))
		os.Exit(1)
	}
	fmt.Printf(i18n.T20("✅ 已从 Hub 移除节点: %s\n", "✅ 已從 Hub 移除節點: %s\n", "✅ Removed node from Hub: %s\n", "✅ Hub からノードを削除しました: %s\n", "✅ Düğüm Hub'dan kaldırıldı: %s\n", "✅ Đã xóa nút khỏi Hub: %s\n", "✅ Hub에서 노드 제거됨: %s\n", "✅ Nó removido do Hub: %s\n", "✅ Узел удалён из Hub: %s\n", "✅ Nodo eliminado del Hub: %s\n", "✅ Node aus dem Hub entfernt: %s\n", "✅ Nœud retiré du Hub : %s\n", "✅ Node dihapus dari Hub: %s\n", "✅ ลบโหนดออกจาก Hub แล้ว: %s\n", "✅ Nodo rimosso dall'Hub: %s\n", "✅ Usunięto węzeł z Hub: %s\n", "✅ تمت إزالة العقدة من Hub: %s\n", "✅ Вузол видалено з Hub: %s\n", "✅ הצומת הוסר מ-Hub: %s\n", "✅ Nod dialih keluar daripada Hub: %s\n"), target)
}

func runHubFilterCmd(args []string) {
	fs := flag.NewFlagSet("hub filter", flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), "Hub port")
	_ = fs.Parse(args)

	target := strings.TrimSpace(fs.Arg(0))
	if target == "" {
		// Show current filter
		u := fmt.Sprintf("http://127.0.0.1:%d/gateway/hub/filter", *portFlag)
		req, _ := http.NewRequest(http.MethodGet, u, nil)
		if tok := loadAdminTokenForCLI(); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		resp, err := hubAdminHTTPClient().Do(req)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		var out map[string]string
		_ = json.NewDecoder(resp.Body).Decode(&out)
		fmt.Printf("Active Hub Filter: %s\n", out["active_filter"])
		return
	}

	payload, _ := json.Marshal(map[string]string{"node_id": target})
	u := fmt.Sprintf("http://127.0.0.1:%d/gateway/hub/filter", *portFlag)
	req, _ := http.NewRequest(http.MethodPost, u, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	if tok := loadAdminTokenForCLI(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := hubAdminHTTPClient().Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "❌ HTTP %d: %s\n", resp.StatusCode, strings.TrimSpace(string(body)))
		os.Exit(1)
	}
	var out map[string]string
	_ = json.Unmarshal(body, &out)
	fmt.Printf(i18n.T20("✅ Hub 视图过滤已切换为: %s（已通知客户端刷新）\n", "✅ Hub 檢視篩選已切換為: %s（已通知用戶端重新整理）\n", "✅ Hub filter set to: %s (clients notified)\n", "✅ Hub フィルタを設定しました: %s（クライアントへ通知済み）\n", "✅ Hub filtresi ayarlandı: %s (istemcilere bildirildi)\n", "✅ Đã đặt bộ lọc Hub thành: %s (đã thông báo máy khách)\n", "✅ Hub 필터 설정됨: %s (클라이언트에 알림 전송)\n", "✅ Filtro do Hub definido para: %s (clientes notificados)\n", "✅ Фильтр Hub переключён на: %s (клиенты уведомлены)\n", "✅ Filtro del Hub cambiado a: %s (clientes notificados)\n", "✅ Hub-Filter gesetzt auf: %s (Clients benachrichtigt)\n", "✅ Filtre du Hub défini sur : %s (clients notifiés)\n", "✅ Filter Hub diatur ke: %s (klien diberitahu)\n", "✅ ตั้งค่าตัวกรอง Hub เป็น: %s แล้ว (แจ้งรีเฟรชไคลเอนต์แล้ว)\n", "✅ Filtro Hub impostato su: %s (client notificati)\n", "✅ Ustawiono filtr Hub na: %s (powiadomiono klientów)\n", "✅ تم ضبط تصفية Hub على: %s (تم إشعار العملاء)\n", "✅ Фільтр Hub змінено на: %s (клієнтів сповіщено)\n", "✅ מסנן Hub הוגדר אל: %s (הלקוחות עודכנו)\n", "✅ Penapis Hub ditetapkan kepada: %s (klien dimaklumkan)\n"), out["active_filter"])
}

func runHubSecretCmd(args []string) {
	store, err := hub.NewStore(config.GetDataDir(), "")
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
	secret := store.Secret()
	netAddrs := auth.DetectNetworkAddresses()
	lanIP := netAddrs.LANIPv4
	if lanIP == "" {
		lanIP = "<HUB_LAN_IP>"
	}
	fmt.Printf("Hub Cluster Secret: %s\n", secret)
	fmt.Printf("Node Auto-Join Cmd: mgy node -hub http://%s:%d -secret %s\n", lanIP, defaultPort(), secret)
}
